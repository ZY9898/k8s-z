package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"k8s-z/internal/model"
)

func writeTestKubeconfig(t *testing.T, server string) string {
	t.Helper()
	cfg := clientcmdapi.NewConfig()
	cfg.APIVersion = "v1"
	cfg.Kind = "Config"
	cfg.Clusters["test"] = &clientcmdapi.Cluster{Server: server, InsecureSkipTLSVerify: true}
	cfg.AuthInfos["test"] = &clientcmdapi.AuthInfo{Token: "test-token"}
	cfg.Contexts["test"] = &clientcmdapi.Context{Cluster: "test", AuthInfo: "test", Namespace: "default"}
	cfg.CurrentContext = "test"
	path := filepath.Join(t.TempDir(), "config")
	if err := clientcmd.WriteToFile(*cfg, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStoreImport(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := writeTestKubeconfig(t, "https://127.0.0.1:6443")
	contexts, err := InspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts) != 1 || contexts[0].Context != "test" || contexts[0].AuthType != "Token" {
		t.Fatalf("contexts = %+v", contexts)
	}
	profiles, err := store.ImportContexts(path, []string{"test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].ID == "" {
		t.Fatalf("profiles = %+v", profiles)
	}
	info, err := os.Stat(profiles[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("kubeconfig mode = %o, want 600", info.Mode().Perm())
	}
	if got := store.Profiles(); len(got) != 1 || got[0].Context != "test" {
		t.Fatalf("profiles = %+v", got)
	}
	if err := store.Remove(profiles[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(store.Profiles()) != 0 {
		t.Fatal("profile was not removed")
	}
}

func TestListUsesTableAPI(t *testing.T) {
	rowObj, _ := json.Marshal(map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "web-1", "namespace": "default", "uid": "uid-1", "creationTimestamp": "2026-01-01T00:00:00Z"},
	})
	table := metav1.Table{
		TypeMeta: metav1.TypeMeta{APIVersion: "meta.k8s.io/v1", Kind: "Table"},
		ColumnDefinitions: []metav1.TableColumnDefinition{
			{Name: "Name", Type: "string", Format: "name"},
			{Name: "Ready", Type: "string"},
			{Name: "Status", Type: "string"},
			{Name: "Age", Type: "string"},
		},
		Rows: []metav1.TableRow{{
			Cells:  []any{"web-1", "1/1", "Running", "2d"},
			Object: runtime.RawExtension{Raw: rowObj},
		}},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" && r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing bearer token: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/version":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"major":"1","minor":"36","gitVersion":"v1.36.0","gitCommit":"x","gitTreeState":"clean","buildDate":"2026-01-01T00:00:00Z","goVersion":"go1.27","compiler":"gc","platform":"linux/amd64"}`)
		case "/api":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"kind":"APIVersions","apiVersion":"v1","versions":["v1"],"serverAddressByClientCIDRs":[]}`)
		case "/apis":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"kind":"APIGroupList","apiVersion":"v1","groups":[]}`)
		case "/api/v1":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"kind":"APIResourceList","apiVersion":"v1","groupVersion":"v1","resources":[{"name":"pods","singularName":"pod","namespaced":true,"kind":"Pod","verbs":["get","list"]}]}`)
		case "/api/v1/namespaces/default/pods":
			if r.Header.Get("Accept") == "" {
				t.Error("missing Accept header")
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(table)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	playbook := writeTestKubeconfig(t, server.URL)
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(playbook, []string{"test"}); err != nil {
		t.Fatal(err)
	}
	profiles := store.Profiles()
	m := NewManager(store)
	c, err := m.Connect(context.Background(), profiles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	rt := model.ResourceType{Group: "", Version: "v1", Resource: "pods", Kind: "Pod", Namespaced: true, Preferred: true}
	list, err := c.List(context.Background(), rt, ListOptions{Namespace: "default", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Rows) != 1 || list.Rows[0].Name != "web-1" || list.Rows[0].Status != "Running" || list.Rows[0].Tone != "success" {
		t.Fatalf("rows = %+v", list.Rows)
	}
}

func TestForbiddenMapping(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"major":"1","minor":"36","gitVersion":"v1.36.0","gitCommit":"x","gitTreeState":"clean","buildDate":"2026-01-01T00:00:00Z","goVersion":"go1.27","compiler":"gc","platform":"linux/amd64"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","message":"pods is forbidden: User cannot list","reason":"Forbidden","code":403}`)
	}))
	defer server.Close()
	path := writeTestKubeconfig(t, server.URL)
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportContexts(path, []string{"test"}); err != nil {
		t.Fatal(err)
	}
	p := store.Profiles()[0]
	m := NewManager(store)
	c, err := m.Connect(context.Background(), p.ID)
	if err != nil {
		t.Fatal(err)
	}
	rt := model.ResourceType{Group: "", Version: "v1", Resource: "pods", Kind: "Pod", Namespaced: true}
	_, err = c.List(context.Background(), rt, ListOptions{Namespace: "default"})
	if err == nil {
		t.Fatal("expected forbidden error")
	}
	if _, ok := err.(*Error); !ok {
		t.Fatalf("error type = %T, want *Error", err)
	}
}
