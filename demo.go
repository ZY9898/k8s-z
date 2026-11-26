package main

import (
	"encoding/json"

	"fmt"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"time"

	"sigs.k8s.io/yaml"

	"k8s-z/internal/model"
)

func dr(group, version, resource, kind string, namespaced bool) model.ResourceType {
	apiVersion := version
	if group != "" {
		apiVersion = group + "/" + version
	}
	return model.ResourceType{
		Group: group, Version: version, Resource: resource, Kind: kind,
		Namespaced: namespaced, Preferred: true,
		APIVersion: apiVersion, GroupPretty: splitGroup(group),
		Verbs: []string{"get", "list", "create", "update", "patch", "delete"},
	}
}

func demoResources() []model.ResourceType {
	return []model.ResourceType{
		dr("", "v1", "pods", "Pod", true),
		dr("apps", "v1", "deployments", "Deployment", true),
		dr("apps", "v1", "statefulsets", "StatefulSet", true),
		dr("apps", "v1", "daemonsets", "DaemonSet", true),
		dr("apps", "v1", "replicasets", "ReplicaSet", true),
		dr("batch", "v1", "jobs", "Job", true),
		dr("batch", "v1", "cronjobs", "CronJob", true),
		dr("", "v1", "configmaps", "ConfigMap", true),
		dr("", "v1", "secrets", "Secret", true),
		dr("autoscaling", "v2", "horizontalpodautoscalers", "HorizontalPodAutoscaler", true),
		dr("policy", "v1", "poddisruptionbudgets", "PodDisruptionBudget", true),
		dr("", "v1", "resourcequotas", "ResourceQuota", true),
		dr("", "v1", "limitranges", "LimitRange", true),
		dr("", "v1", "services", "Service", true),
		dr("networking.k8s.io", "v1", "ingresses", "Ingress", true),
		dr("discovery.k8s.io", "v1", "endpointslices", "EndpointSlice", true),
		dr("networking.k8s.io", "v1", "networkpolicies", "NetworkPolicy", true),
		dr("", "v1", "persistentvolumeclaims", "PersistentVolumeClaim", true),
		dr("", "v1", "persistentvolumes", "PersistentVolume", false),
		dr("storage.k8s.io", "v1", "storageclasses", "StorageClass", false),
		dr("", "v1", "serviceaccounts", "ServiceAccount", true),
		dr("rbac.authorization.k8s.io", "v1", "roles", "Role", true),
		dr("rbac.authorization.k8s.io", "v1", "rolebindings", "RoleBinding", true),
		dr("rbac.authorization.k8s.io", "v1", "clusterroles", "ClusterRole", false),
		dr("rbac.authorization.k8s.io", "v1", "clusterrolebindings", "ClusterRoleBinding", false),
		dr("", "v1", "nodes", "Node", false),
		dr("", "v1", "namespaces", "Namespace", false),
		dr("apiextensions.k8s.io", "v1", "customresourcedefinitions", "CustomResourceDefinition", false),
		dr("demo.example.com", "v1", "widgets", "Widget", true),
	}
}

func demoList(rt model.ResourceType) *model.ResourceList {
	cols := []model.Column{{ID: "name", Title: "Name", Width: 300, Sortable: true, Kind: "name"}}
	if rt.Namespaced {
		cols = append(cols, model.Column{ID: "namespace", Title: "Namespace", Width: 130, Sortable: true, Kind: "namespace"})
	}
	switch rt.Resource {
	case "pods":
		cols = append(cols,
			model.Column{ID: "ready", Title: "Ready", Width: 80, Sortable: true, Kind: "status"},
			model.Column{ID: "status", Title: "Status", Width: 140, Sortable: true, Kind: "status"},
			model.Column{ID: "cpu", Title: "CPU", Width: 90, Sortable: true, Align: "end"},
			model.Column{ID: "memory", Title: "内存", Width: 100, Sortable: true, Align: "end"},
			model.Column{ID: "restarts", Title: "Restarts", Width: 80, Sortable: true, Align: "end"},
			model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"},
			model.Column{ID: "ip", Title: "IP", Width: 120, Sortable: true, Priority: 1},
			model.Column{ID: "node", Title: "Node", Width: 150, Sortable: true, Priority: 1},
		)
	case "deployments", "statefulsets", "daemonsets", "replicasets":
		cols = append(cols,
			model.Column{ID: "ready", Title: "Ready", Width: 100, Sortable: true, Kind: "status"},
			model.Column{ID: "updated", Title: "Up-to-date", Width: 100, Sortable: true, Align: "end"},
			model.Column{ID: "available", Title: "Available", Width: 100, Sortable: true, Align: "end"},
			model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"},
		)
	case "services":
		cols = append(cols,
			model.Column{ID: "type", Title: "Type", Width: 110, Sortable: true},
			model.Column{ID: "clusterip", Title: "Cluster-IP", Width: 140, Sortable: true},
			model.Column{ID: "ports", Title: "Ports", Width: 120, Sortable: true},
			model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"},
		)
	case "nodes":
		cols = append(cols,
			model.Column{ID: "status", Title: "Status", Width: 110, Sortable: true, Kind: "status"},
			model.Column{ID: "roles", Title: "Roles", Width: 180, Sortable: true},
			model.Column{ID: "version", Title: "Version", Width: 120, Sortable: true},
			model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"},
		)
	case "namespaces":
		cols = append(cols,
			model.Column{ID: "status", Title: "Status", Width: 120, Sortable: true, Kind: "status"},
			model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"},
		)
	case "configmaps":
		cols = append(cols, model.Column{ID: "data", Title: "Data", Width: 80, Sortable: true, Align: "end"}, model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"})
	case "secrets":
		cols = append(cols, model.Column{ID: "type", Title: "Type", Width: 150, Sortable: true}, model.Column{ID: "data", Title: "Data", Width: 80, Sortable: true, Align: "end"}, model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"})
	case "jobs", "cronjobs":
		cols = append(cols, model.Column{ID: "status", Title: "Status", Width: 130, Sortable: true, Kind: "status"}, model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"})
	default:
		cols = append(cols, model.Column{ID: "status", Title: "Status", Width: 140, Sortable: true, Kind: "status"}, model.Column{ID: "age", Title: "Age", Width: 80, Sortable: true, Kind: "age"})
	}
	out := &model.ResourceList{Type: rt, Columns: cols}
	if rt.Resource == "pods" {
		for _, p := range demoPods() {
			out.Rows = append(out.Rows, p)
		}
	} else {
		for _, r := range demoGenericRows(rt) {
			out.Rows = append(out.Rows, r)
		}
	}
	return out
}

func podObject(name, ns, status, ready string, restarts int, node, ip, image string) map[string]any {
	return map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{
			"name": name, "namespace": ns, "uid": "demo-" + name,
			"creationTimestamp": time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339),
			"labels":            map[string]any{"app": name, "demo": "true"},
		},
		"spec": map[string]any{
			"nodeName": node, "serviceAccountName": "default", "restartPolicy": "Always",
			"containers": []any{map[string]any{"name": "app", "image": image, "ports": []any{map[string]any{"containerPort": int64(8080)}}}},
		},
		"status": map[string]any{
			"phase": status, "podIP": ip, "qosClass": "Burstable",
			"conditions": []any{
				map[string]any{"type": "Ready", "status": ready, "reason": "ContainersReady", "message": "容器已就绪"},
			},
			"containerStatuses": []any{map[string]any{"name": "app", "ready": ready == "True", "restartCount": int64(restarts), "state": map[string]any{"running": map[string]any{"startedAt": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}}}},
		},
	}
}

func demoPods() []model.Row {
	type p struct {
		name, ns, ready, status, node, ip, image string
		restarts                                 int
		tone                                     string
	}
	list := []p{
		{"web-7d9f8c6b5-x2k9p", "default", "2/2", "Running", "worker-1", "10.244.1.21", "ghcr.io/example/web:1.8.2", 0, "success"},
		{"web-7d9f8c6b5-q7m4n", "default", "2/2", "Running", "worker-2", "10.244.2.18", "ghcr.io/example/web:1.8.2", 0, "success"},
		{"api-5f6d7c9b8-h4s2t", "default", "1/1", "Running", "worker-1", "10.244.1.33", "ghcr.io/example/api:2.3.0", 0, "success"},
		{"api-5f6d7c9b8-v8n6r", "default", "1/1", "Running", "worker-2", "10.244.2.22", "ghcr.io/example/api:2.3.0", 0, "success"},
		{"worker-6b8c9d7f5-k2j8h", "default", "0/1", "CrashLoopBackOff", "worker-3", "10.244.3.11", "ghcr.io/example/worker:0.9.1", 7, "danger"},
		{"pending-job-8c7d6f5-x9q2l", "batch", "0/1", "Pending", "", "<none>", "busybox:1.36", 0, "warning"},
		{"report-6f7d8c9b5-p3s9w", "batch", "0/1", "Completed", "worker-1", "10.244.1.48", "ghcr.io/example/report:1.0", 0, "success"},
	}
	rows := make([]model.Row, 0, len(list))
	now := time.Now()
	for i, x := range list {
		ready := "False"
		if x.tone == "success" {
			ready = "True"
		}
		obj := podObject(x.name, x.ns, x.status, ready, x.restarts, x.node, x.ip, x.image)
		raw, _ := json.Marshal(obj)
		cpu := int64(8_000_000 + i*11_000_000)
		mem := int64(64_000_000 + int64(i)*48_000_000)
		rows = append(rows, model.Row{
			UID: "demo-" + x.name, Name: x.name, Namespace: x.ns,
			CreatedAt: now.Add(-time.Duration(i+1) * 37 * time.Minute),
			Cells:     []string{x.name, x.ns, x.ready, x.status, formatCPU(cpu), formatBytes(mem), fmt.Sprint(x.restarts), formatAge(now.Add(-time.Duration(i+1) * 37 * time.Minute)), x.ip, x.node},
			Status:    x.status, Tone: x.tone, CPU: cpu, Memory: mem, HasUsage: true,
			Object: raw,
		})
	}
	return rows
}

func demoGenericRows(rt model.ResourceType) []model.Row {
	now := time.Now()
	mk := func(name, ns, status, tone string, cells ...string) model.Row {
		obj := map[string]any{
			"apiVersion": rt.APIVersion, "kind": rt.Kind,
			"metadata": map[string]any{"name": name, "namespace": ns, "uid": "demo-" + rt.Resource + "-" + name, "creationTimestamp": now.Add(-4 * time.Hour).UTC().Format(time.RFC3339)},
		}
		raw, _ := json.Marshal(obj)
		return model.Row{UID: "demo-" + rt.Resource + "-" + name, Name: name, Namespace: ns, CreatedAt: now.Add(-4 * time.Hour), Cells: cells, Status: status, Tone: tone, Object: raw}
	}
	switch rt.Resource {
	case "deployments":
		return []model.Row{
			mk("web", "default", "3/3", "success", "web", "default", "3/3", "3", "3", "4h"),
			mk("api", "default", "2/2", "success", "api", "default", "2/2", "2", "2", "3h"),
			mk("worker", "default", "1/2", "warning", "worker", "default", "1/2", "2", "1", "2h"),
		}
	case "statefulsets":
		return []model.Row{mk("postgres", "default", "1/1", "success", "postgres", "default", "1/1", "1", "1", "8h")}
	case "daemonsets":
		return []model.Row{mk("node-agent", "kube-system", "3/3", "success", "node-agent", "kube-system", "3/3", "3", "3", "12h")}
	case "replicasets":
		return []model.Row{mk("web-7d9f8c6b5", "default", "2/2", "success", "web-7d9f8c6b5", "default", "2/2", "2", "2", "4h")}
	case "jobs":
		return []model.Row{mk("report-1712", "batch", "Complete", "success", "report-1712", "batch", "Complete", "4h")}
	case "cronjobs":
		return []model.Row{mk("nightly-report", "batch", "Active", "success", "nightly-report", "batch", "Active", "10h")}
	case "configmaps":
		return []model.Row{mk("web-config", "default", "", "muted", "web-config", "default", "4", "4h"), mk("kube-root-ca.crt", "default", "", "muted", "kube-root-ca.crt", "default", "1", "12d")}
	case "secrets":
		return []model.Row{mk("web-tls", "default", "", "muted", "web-tls", "default", "kubernetes.io/tls", "2", "5h")}
	case "services":
		return []model.Row{
			mk("kubernetes", "default", "", "muted", "kubernetes", "default", "ClusterIP", "10.96.0.1", "443/TCP", "12d"),
			mk("web", "default", "", "muted", "web", "default", "ClusterIP", "10.96.12.40", "80/TCP", "4h"),
		}
	case "nodes":
		return []model.Row{
			mk("control-plane", "", "Ready", "success", "control-plane", "Ready", "control-plane", "v1.36.0", "12d"),
			mk("worker-1", "", "Ready", "success", "worker-1", "Ready", "<none>", "v1.36.0", "12d"),
			mk("worker-2", "", "NotReady", "danger", "worker-2", "NotReady", "<none>", "v1.36.0", "12d"),
		}
	case "namespaces":
		return []model.Row{
			mk("default", "", "Active", "success", "default", "Active", "12d"),
			mk("kube-system", "", "Active", "success", "kube-system", "Active", "12d"),
			mk("batch", "", "Active", "success", "batch", "Active", "4h"),
			mk("staging", "", "Terminating", "warning", "staging", "Terminating", "1h"),
		}
	case "horizontalpodautoscalers":
		return []model.Row{mk("web", "default", "", "muted", "web", "default", "2 / 10", "4h")}
	case "poddisruptionbudgets":
		return []model.Row{mk("web-pdb", "default", "1", "success", "web-pdb", "default", "1", "4h")}
	case "persistentvolumeclaims":
		return []model.Row{mk("data-postgres-0", "default", "Bound", "success", "data-postgres-0", "default", "Bound", "8h")}
	case "persistentvolumes":
		return []model.Row{mk("pvc-demo", "", "Bound", "success", "pvc-demo", "Bound", "Retain", "8h")}
	case "storageclasses":
		return []model.Row{mk("standard", "", "", "muted", "standard", "standard", "8h")}
	case "serviceaccounts":
		return []model.Row{mk("default", "default", "", "muted", "default", "default", "12d")}
	case "roles":
		return []model.Row{mk("pod-reader", "default", "", "muted", "pod-reader", "default", "pod-reader", "5h")}
	case "rolebindings":
		return []model.Row{mk("pod-reader", "default", "", "muted", "pod-reader", "default", "Role/pod-reader", "5h")}
	case "clusterroles":
		return []model.Row{mk("cluster-admin", "", "", "muted", "cluster-admin", "cluster-admin", "12d")}
	case "clusterrolebindings":
		return []model.Row{mk("cluster-admin", "", "", "muted", "cluster-admin", "ClusterRole/cluster-admin", "12d")}
	case "ingresses":
		return []model.Row{mk("web", "default", "", "muted", "web", "default", "nginx", "80", "4h")}
	case "networkpolicies":
		return []model.Row{mk("deny-all", "default", "", "muted", "deny-all", "default", "3", "2h")}
	case "customresourcedefinitions":
		return []model.Row{mk("widgets.demo.example.com", "", "Established", "success", "widgets.demo.example.com", "demo.example.com", "Widget", "v1", "3h")}
	case "widgets":
		return []model.Row{mk("hello", "default", "Ready", "success", "hello", "default", "Ready", "2h")}
	default:
		return []model.Row{}
	}
}

func demoOverview() overviewData {
	pods := demoList(dr("", "v1", "pods", "Pod", true)).Rows
	deploys := demoList(dr("apps", "v1", "deployments", "Deployment", true)).Rows
	nodes := demoList(dr("", "v1", "nodes", "Node", false)).Rows
	var warnings []model.Event
	for _, e := range demoAllEvents() {
		if e.Type == "Warning" {
			warnings = append(warnings, e)
		}
	}
	return overviewData{
		Metrics: model.ClusterMetrics{
			Available: true, CPUUsage: 3_400_000_000, CPUCapacity: 12_000_000_000,
			MemoryUsage: 8_600_000_000, MemoryCapacity: 32_000_000_000,
			Nodes: 3, NodesReady: 2, Pods: len(pods), Namespaces: 4,
		},
		Nodes: nodes, Pods: pods, Deployments: deploys, Warnings: warnings,
		NodesReady: 2, NodesTotal: 3, PodsRunning: 5, PodsPending: 1, PodsFailed: 1,
		DeploysReady: 2, DeploysTotal: 3, Namespaces: 4,
	}
}

func demoMetricSamples() []metricSample {
	out := make([]metricSample, 0, 24)
	now := time.Now()
	for i := 0; i < 24; i++ {
		out = append(out, metricSample{
			At:  now.Add(-time.Duration(23-i) * time.Minute),
			CPU: 2_600_000_000 + int64(i%6)*180_000_000,
			Mem: 7_800_000_000 + int64(i%5)*220_000_000,
		})
	}
	return out
}

func demoEvents() []model.Row {
	var out []model.Row
	for i, e := range demoAllEvents() {
		tone := "info"
		if e.Type == "Warning" {
			tone = "warning"
		}
		obj := e.Kind + "/" + e.Name
		if e.Namespace != "" {
			obj = e.Namespace + " · " + obj
		}
		out = append(out, model.Row{
			UID: fmt.Sprintf("demo-event-%d", i), Name: e.Reason, Namespace: e.Namespace,
			CreatedAt: e.LastSeen, Status: e.Type, Tone: tone,
			Cells: []string{e.Type, e.Reason, obj, e.Message, fmt.Sprint(e.Count), formatAge(e.LastSeen)},
		})
	}
	return out
}

func demoAllEvents() []model.Event {
	now := time.Now()
	return []model.Event{
		{Type: "Warning", Reason: "BackOff", Message: "Back-off restarting failed container app in pod worker-6b8c9d7f5-k2j8h", Kind: "Pod", Name: "worker-6b8c9d7f5-k2j8h", Namespace: "default", Count: 12, LastSeen: now.Add(-2 * time.Minute)},
		{Type: "Warning", Reason: "FailedScheduling", Message: "0/3 nodes are available: 2 Insufficient cpu, 1 node(s) had untolerated taint.", Kind: "Pod", Name: "pending-job-8c7d6f5-x9q2l", Namespace: "batch", Count: 4, LastSeen: now.Add(-6 * time.Minute)},
		{Type: "Warning", Reason: "NodeNotReady", Message: "Node worker-2 status is now: NodeNotReady", Kind: "Node", Name: "worker-2", Count: 1, LastSeen: now.Add(-18 * time.Minute)},
		{Type: "Normal", Reason: "Pulled", Message: "Successfully pulled image ghcr.io/example/api:2.3.0", Kind: "Pod", Name: "api-5f6d7c9b8-h4s2t", Namespace: "default", Count: 1, LastSeen: now.Add(-42 * time.Minute)},
		{Type: "Normal", Reason: "ScalingReplicaSet", Message: "Scaled up replica set web-7d9f8c6b5 to 2", Kind: "Deployment", Name: "web", Namespace: "default", Count: 1, LastSeen: now.Add(-1 * time.Hour)},
	}
}

func demoDetail(rt model.ResourceType, row model.Row) (*model.ResourceSummary, []model.Event, []model.RelatedGroup) {
	obj := objectMap(row)
	if obj == nil {
		obj = map[string]any{"apiVersion": rt.APIVersion, "kind": rt.Kind, "metadata": map[string]any{"name": row.Name, "namespace": row.Namespace}}
	}
	yamlData, _ := yaml.Marshal(obj)
	s := &model.ResourceSummary{
		APIVersion: rt.APIVersion, Kind: rt.Kind, Name: row.Name, Namespace: row.Namespace,
		UID: row.UID, CreatedAt: row.CreatedAt, YAML: string(yamlData),
		Labels:      map[string]string{"app": row.Name, "demo": "true"},
		Annotations: map[string]string{"k8s-z/demo": "true"},
	}
	if rt.Kind == "Pod" {
		nodeName, _, _ := unstructured.NestedString(obj, "spec", "nodeName")
		podIP, _, _ := unstructured.NestedString(obj, "status", "podIP")
		s.Fields = []model.Field{
			{Label: "节点", Value: nodeName},
			{Label: "Pod IP", Value: podIP, Mono: true},
			{Label: "QoS", Value: "Burstable"},
			{Label: "重启策略", Value: "Always"},
		}
		s.Containers = []model.Container{{Name: "app", Image: "ghcr.io/example/web:1.8.2", Ready: row.Tone == "success", Restarts: 0, State: "running"}}
		s.Conditions = []model.Condition{{Type: "Ready", Status: "True", Reason: "ContainersReady", Message: "容器已就绪", Time: row.CreatedAt.Add(2 * time.Minute)}}
	}
	var events []model.Event
	for _, e := range demoAllEvents() {
		if e.Name == row.Name {
			events = append(events, e)
		}
	}
	related := []model.RelatedGroup{}
	if rt.Kind == "Pod" {
		related = append(related, model.RelatedGroup{Title: "所有者", Rows: []model.Row{{Name: "web-7d9f8c6b5", Namespace: row.Namespace, Status: "ReplicaSet", Tone: "info"}}})
	}
	return s, events, related
}

func rowCell(r model.Row, i int) string {
	if i >= 0 && i < len(r.Cells) {
		return r.Cells[i]
	}
	return ""
}
