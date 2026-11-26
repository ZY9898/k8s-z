package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"k8s-z/internal/model"
)

func (a *App) applyTheme(c *ui.Context) *ui.Theme {
	var t *ui.Theme
	switch a.settings.Theme {
	case "light":
		t = ui.LightTheme()
	case "dark":
		t = ui.DarkTheme()
	default:
		t = c.Theme()
	}
	t = t.WithAccent(ui.RGB(0x32, 0x6c, 0xe5))
	t.Spacing = 4
	t.Radius = 10
	t.FontSize = 13
	c.SetTheme(t)
	return t
}

func card(c *ui.Context, t *ui.Theme) ui.Element {
	return ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Padding(t.Space(4))
}

func muted(c *ui.Context, t *ui.Theme, s string) ui.Element {
	return ui.Text(c, s).TextColor(t.TextMuted)
}

func mono(c *ui.Context, t *ui.Theme, s string) ui.Element {
	return ui.Text(c, s).Font("monospace").FontSize(t.FontSize - 1)
}

func title(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(20).Bold()
}

func section(c *ui.Context, t *ui.Theme, s string) ui.Element {
	return ui.Text(c, s).FontSize(t.FontSize - 1).Bold().TextColor(t.TextMuted)
}

func percent(a, b int64) float32 {
	if b <= 0 {
		return 0
	}
	return float32(float64(a) / float64(b) * 100)
}

func formatBytes(v int64) string {
	const (
		ki = 1024
		mi = ki * 1024
		gi = mi * 1024
		ti = gi * 1024
	)
	switch {
	case v >= ti:
		return fmt.Sprintf("%.1f TiB", float64(v)/float64(ti))
	case v >= gi:
		return fmt.Sprintf("%.1f GiB", float64(v)/float64(gi))
	case v >= mi:
		return fmt.Sprintf("%.0f MiB", float64(v)/float64(mi))
	case v >= ki:
		return fmt.Sprintf("%.0f KiB", float64(v)/float64(ki))
	default:
		return fmt.Sprintf("%d B", v)
	}
}

func formatCPU(nano int64) string {
	milli := float64(nano) / 1e6
	if milli >= 1000 {
		return fmt.Sprintf("%.2f cores", milli/1000)
	}
	return fmt.Sprintf("%.0f m", milli)
}

func formatAge(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func formatRelative(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return formatAge(t) + "前"
}

func kindLabel(kind string) string {
	labels := map[string]string{
		"Pod":                      "Pod",
		"Deployment":               "Deployment",
		"StatefulSet":              "StatefulSet",
		"DaemonSet":                "DaemonSet",
		"ReplicaSet":               "ReplicaSet",
		"Job":                      "Job",
		"CronJob":                  "CronJob",
		"ConfigMap":                "ConfigMap",
		"Secret":                   "Secret",
		"Service":                  "Service",
		"Ingress":                  "Ingress",
		"EndpointSlice":            "EndpointSlice",
		"NetworkPolicy":            "NetworkPolicy",
		"PersistentVolume":         "PersistentVolume",
		"PersistentVolumeClaim":    "PersistentVolumeClaim",
		"StorageClass":             "StorageClass",
		"ServiceAccount":           "ServiceAccount",
		"Role":                     "Role",
		"RoleBinding":              "RoleBinding",
		"ClusterRole":              "ClusterRole",
		"ClusterRoleBinding":       "ClusterRoleBinding",
		"Node":                     "Node",
		"Namespace":                "Namespace",
		"Event":                    "Event",
		"CustomResourceDefinition": "CRD",
		"HorizontalPodAutoscaler":  "HPA",
		"PodDisruptionBudget":      "PDB",
	}
	if v, ok := labels[kind]; ok {
		return v
	}
	return kind
}

func resourceTitle(rt model.ResourceType) string {
	labels := map[string]string{
		"pods":                      "Pods",
		"deployments":               "Deployments",
		"statefulsets":              "StatefulSets",
		"daemonsets":                "DaemonSets",
		"replicasets":               "ReplicaSets",
		"jobs":                      "Jobs",
		"cronjobs":                  "CronJobs",
		"configmaps":                "ConfigMaps",
		"secrets":                   "Secrets",
		"horizontalpodautoscalers":  "HorizontalPodAutoscalers",
		"poddisruptionbudgets":      "PodDisruptionBudgets",
		"services":                  "Services",
		"ingresses":                 "Ingresses",
		"endpointslices":            "EndpointSlices",
		"networkpolicies":           "NetworkPolicies",
		"persistentvolumes":         "PersistentVolumes",
		"persistentvolumeclaims":    "PersistentVolumeClaims",
		"storageclasses":            "StorageClasses",
		"serviceaccounts":           "ServiceAccounts",
		"roles":                     "Roles",
		"rolebindings":              "RoleBindings",
		"clusterroles":              "ClusterRoles",
		"clusterrolebindings":       "ClusterRoleBindings",
		"nodes":                     "Nodes",
		"namespaces":                "Namespaces",
		"customresourcedefinitions": "CustomResourceDefinitions",
	}
	if v, ok := labels[rt.Resource]; ok {
		return v
	}
	return rt.Kind
}

func shortResource(rt model.ResourceType) string {
	switch rt.Resource {
	case "pods":
		return "Pod"
	case "deployments":
		return "Deployment"
	case "statefulsets":
		return "StatefulSet"
	case "daemonsets":
		return "DaemonSet"
	case "replicasets":
		return "ReplicaSet"
	case "jobs":
		return "Job"
	case "cronjobs":
		return "CronJob"
	case "configmaps":
		return "ConfigMap"
	case "secrets":
		return "Secret"
	case "services":
		return "Service"
	case "ingresses":
		return "Ingress"
	case "nodes":
		return "Node"
	case "namespaces":
		return "Namespace"
	case "events":
		return "Event"
	}
	return rt.Kind
}

func splitGroup(group string) string {
	if group == "" {
		return "core"
	}
	return group
}

func compactList(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + fmt.Sprintf(" +%d", len(items)-max)
}
