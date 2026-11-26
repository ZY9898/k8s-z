//go:build integration

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func TestLiveNodesView(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG is not set")
	}
	contexts, err := kube.InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := kube.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	profile := store.Profiles()[0]
	m := kube.NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	resources, _, err := c.Resources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{
		settings:     defaultSettings(),
		manager:      m,
		forwards:     kube.NewPortForwardManager(),
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
		currentID:    profile.ID,
		namespace:    "default",
		resources:    resources,
		allResources: resources,
		clusters:     []model.ClusterInfo{{Profile: profile, Status: c.Status()}},
		settingsPath: filepath.Join(t.TempDir(), "settings.json"),
		userData:     t.TempDir(),
	}
	var rt model.ResourceType
	for _, r := range resources {
		if r.Resource == "nodes" && r.Preferred {
			rt = r
			break
		}
	}
	if rt.Resource == "" {
		t.Skip("no deployments resource")
	}
	list, err := c.List(ctx, rt, kube.ListOptions{AllNamespaces: true, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	a.currentRT = rt
	a.list = list
	a.allRows = list.Rows
	a.rows = list.Rows
	a.router = ui.NewRouter("/r/_/v1/nodes")
	a.activePath = "/r/_/v1/nodes"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("Nodes") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "live-nodes.png")
	t.Logf("rows=%d texts=%d", len(a.rows), len(tt.Texts()))
}

func TestLiveOverviewView(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG is not set")
	}
	contexts, err := kube.InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := kube.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	profile := store.Profiles()[0]
	m := kube.NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{
		settings:     defaultSettings(),
		manager:      m,
		forwards:     kube.NewPortForwardManager(),
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
		currentID:    profile.ID,
		namespace:    "default",
		clusters:     []model.ClusterInfo{{Profile: profile, Status: c.Status()}},
		settingsPath: filepath.Join(t.TempDir(), "settings.json"),
		userData:     t.TempDir(),
	}
	a.router = ui.NewRouter("/overview")
	a.activePath = "/overview"
	a.loadOverview(c)
	deadline := time.Now().Add(10 * time.Second)
	for a.overviewLoading && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("overview: nodes=%d pods=%d deployments=%d warn=%q err=%q", a.overview.NodesTotal, len(a.overview.Pods), len(a.overview.Deployments), a.overviewErr, a.overview.Metrics.Message)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	saveTesterImage(t, tt, "live-overview.png")
}

func TestLivePodsUsageView(t *testing.T) {
	path := os.Getenv("K8S_Z_TEST_KUBECONFIG")
	if path == "" {
		t.Skip("K8S_Z_TEST_KUBECONFIG is not set")
	}
	contexts, err := kube.InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := kube.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{contexts[0].Context}); err != nil {
		t.Fatal(err)
	}
	profile := store.Profiles()[0]
	m := kube.NewManager(store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := m.Connect(ctx, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	resources, _, err := c.Resources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rt model.ResourceType
	for _, r := range resources {
		if r.Resource == "pods" && r.Preferred {
			rt = r
			break
		}
	}
	list, err := c.List(ctx, rt, kube.ListOptions{Namespace: "default", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	usages, err := c.PodUsages(ctx, "default")
	if err != nil {
		t.Logf("metrics: %v", err)
	}
	list = withPodUsageColumns(list)
	mergePodUsages(list, usages)
	a := &App{
		settings:     defaultSettings(),
		manager:      m,
		forwards:     kube.NewPortForwardManager(),
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
		currentID:    profile.ID,
		namespace:    "default",
		resources:    resources,
		allResources: resources,
		clusters:     []model.ClusterInfo{{Profile: profile, Status: c.Status()}},
		settingsPath: filepath.Join(t.TempDir(), "settings.json"),
		userData:     t.TempDir(),
	}
	a.currentRT = rt
	a.list = list
	a.allRows = list.Rows
	a.rebuildRows()
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("CPU") || !tt.HasText("内存") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "live-pods-usage.png")
}
