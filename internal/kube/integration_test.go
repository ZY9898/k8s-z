//go:build integration

package kube

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"k8s-z/internal/model"
)

// TestLiveCluster is opt-in: set K8S_Z_TEST_KUBECONFIG to a kubeconfig file.
// It never reads or prints credentials.
func TestLiveCluster(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG is not set")
	}
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts) == 0 {
		t.Fatal("no contexts")
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	p := store.Profiles()[0]
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("connected: %s %s", p.Server, c.Status().Version)

	resources, warn, err := c.Resources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if warn != "" {
		t.Logf("discovery warning: %s", warn)
	}
	t.Logf("resources: %d", len(resources))

	if rt, err := c.ResourceByKind(ctx, "Pod"); err == nil {
		if _, err := c.RESTMapping(ctx, GVK(rt)); err != nil {
			t.Errorf("pod REST mapping: %v", err)
		}
	}
	if rt, err := c.ResourceByKind(ctx, "Deployment"); err == nil {
		if _, err := c.RESTMapping(ctx, GVK(rt)); err != nil {
			t.Errorf("deployment REST mapping: %v", err)
		}
	}
	nodes, err := c.ResourceByKind(ctx, "Node")
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.List(ctx, nodes, ListOptions{AllNamespaces: true, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("nodes: %d", len(list.Rows))
	if len(list.Rows) == 0 {
		t.Error("no nodes")
	}

	ns, err := c.ResourceByKind(ctx, "Namespace")
	if err != nil {
		t.Fatal(err)
	}
	nsl, err := c.List(ctx, ns, ListOptions{AllNamespaces: true, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("namespaces: %d", len(nsl.Rows))

	pods, err := c.ResourceByKind(ctx, "Pod")
	if err == nil {
		pl, err := c.List(ctx, pods, ListOptions{Namespace: "default", Limit: 20})
		if err != nil {
			t.Logf("pods list: %v", err)
		} else {
			t.Logf("pods in default: %d", len(pl.Rows))
			if len(pl.Rows) > 0 {
				row := pl.Rows[0]
				s, err := c.Summary(ctx, pods, row.Namespace, row.Name)
				if err != nil {
					t.Errorf("summary: %v", err)
				} else if s.YAML == "" {
					t.Error("empty YAML")
				}
				events, err := c.EventsFor(ctx, row.Namespace, pods.Kind, row.Name, row.UID)
				if err != nil {
					t.Logf("events: %v", err)
				} else {
					t.Logf("events for pod: %d", len(events))
				}
			}
		}
	}
	_ = model.ResourceType{}
}

func TestLiveLogsExec(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	pod := os.Getenv("K8S_Z_TEST_POD")
	if path == "" || pod == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG and K8S_Z_TEST_POD are not set")
	}
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, store.Profiles()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	namespace := os.Getenv("K8S_Z_TEST_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}
	logs, err := c.FetchLogs(ctx, namespace, pod, model.LogOptions{TailLines: 5})
	if err != nil {
		t.Fatalf("fetch logs: %v", err)
	}
	if logs == "" {
		t.Log("no logs yet")
	} else {
		t.Logf("logs: %q", logs)
	}
	session, err := NewLogSession(ctx, c, namespace, pod, model.LogOptions{TailLines: 5, Follow: true})
	if err != nil {
		t.Fatalf("log session: %v", err)
	}
	buf := make([]byte, 128)
	n, _ := session.Read(buf)
	t.Logf("stream: %q", string(buf[:n]))
	_ = session.Close()
	container := os.Getenv("K8S_Z_TEST_CONTAINER")
	if container == "" {
		container = pod
	}
	exec, err := NewExecSession(ctx, c, namespace, pod, container, []string{"/bin/sh", "-c", "echo native-exec-ok"})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	defer exec.Close()
	_ = exec.Resize(80, 24)
	done := make(chan string, 1)
	go func() {
		var out []byte
		b := make([]byte, 256)
		for {
			n, err := exec.Read(b)
			out = append(out, b[:n]...)
			if err != nil {
				done <- string(out)
				return
			}
			if len(out) > 4096 {
				done <- string(out)
				return
			}
		}
	}()
	select {
	case out := <-done:
		t.Logf("exec output: %q err=%v", out, exec.Err())
	case <-time.After(10 * time.Second):
		t.Logf("exec read timed out err=%v", exec.Err())
	}
}

func TestLivePortForward(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	pod := os.Getenv("K8S_Z_TEST_POD")
	if path == "" || pod == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG and K8S_Z_TEST_POD are not set")
	}
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, store.Profiles()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	pm := NewPortForwardManager()
	info, err := pm.Start(ctx, c, model.PortForwardOptions{Namespace: "default", Pod: pod, RemotePort: 8080})
	if err != nil {
		if strings.Contains(err.Error(), "forbidden") {
			t.Skipf("the test service account cannot port-forward: %v", err)
		}
		t.Fatalf("start: %v", err)
	}
	if info.LocalPort == 0 {
		t.Fatal("local port was not chosen")
	}
	t.Logf("forward %d -> %d", info.LocalPort, info.RemotePort)
	pm.Stop(info.ID)
	pm.StopAll()
}

func TestLiveApplyDryRun(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG is not set")
	}
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, store.Profiles()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: k8s-z-dry-run
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: k8s-z-dry-run
  template:
    metadata:
      labels:
        app: k8s-z-dry-run
    spec:
      containers:
        - name: app
          image: nginx:1.27
`
	res, err := c.Apply(ctx, manifest, model.ApplyOptions{DefaultNamespace: "default", DryRun: true})
	if err != nil {
		if strings.Contains(err.Error(), "forbidden") {
			t.Skipf("the test service account cannot apply: %v", err)
		}
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Action != "validated" {
		t.Fatalf("result = %+v", res)
	}
}

func TestLivePodUsages(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	pod := os.Getenv("K8S_Z_TEST_POD")
	if path == "" || pod == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG and K8S_Z_TEST_POD are not set")
	}
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, store.Profiles()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	usages, err := c.PodUsages(ctx, "default")
	if err != nil {
		t.Fatalf("pod usages: %v", err)
	}
	u, ok := usages["default/"+pod]
	if !ok {
		t.Fatalf("no usage for %s: %+v", pod, usages)
	}
	t.Logf("pod usage cpu=%d nano mem=%d bytes", u.CPU, u.Memory)
}
