package main

import (
	"embed"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icons/*.svg
var iconFiles embed.FS

var (
	iconOnce  sync.Once
	iconCache map[string]*ui.SVG
)

func icon(name string) *ui.SVG {
	iconOnce.Do(func() {
		iconCache = map[string]*ui.SVG{}
		entries, _ := iconFiles.ReadDir("assets/icons")
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
				continue
			}
			data, err := iconFiles.ReadFile("assets/icons/" + e.Name())
			if err != nil {
				continue
			}
			i := strings.Index(string(data), "<svg")
			if i < 0 {
				continue
			}
			data = data[i:]
			iconCache[strings.TrimSuffix(e.Name(), ".svg")] = ui.MustParseSVG(data)
		}
	})
	if svg := iconCache[name]; svg != nil {
		return svg
	}
	return iconCache["box"]
}

func iconEl(c *ui.Context, name string) ui.Element {
	return ui.Icon(c, icon(name))
}

// resourceIcon chooses the icon and color family of a resource.
func resourceIcon(kind, resource string) (string, string) {
	switch strings.ToLower(kind) {
	case "pod":
		return "box", "blue"
	case "deployment":
		return "layers", "violet"
	case "statefulset":
		return "database", "teal"
	case "daemonset":
		return "server", "orange"
	case "replicaset":
		return "boxes", "violet"
	case "job":
		return "play", "green"
	case "cronjob":
		return "clock", "green"
	case "configmap":
		return "file-text", "slate"
	case "secret":
		return "lock", "amber"
	case "horizontalpodautoscaler":
		return "trending-up", "blue"
	case "poddisruptionbudget":
		return "shield", "rose"
	case "service":
		return "network", "cyan"
	case "ingress":
		return "globe", "cyan"
	case "endpointslice", "endpoints":
		return "git-branch", "cyan"
	case "networkpolicy":
		return "shield", "rose"
	case "persistentvolume":
		return "database", "amber"
	case "persistentvolumeclaim":
		return "hard-drive", "amber"
	case "storageclass":
		return "layers", "amber"
	case "serviceaccount":
		return "user", "slate"
	case "role", "clusterrole":
		return "key", "rose"
	case "rolebinding", "clusterrolebinding":
		return "link", "rose"
	case "node":
		return "server", "green"
	case "namespace":
		return "folder", "blue"
	case "event":
		return "activity", "orange"
	case "customresourcedefinition":
		return "puzzle", "violet"
	}
	switch resource {
	case "pods":
		return "box", "blue"
	case "deployments":
		return "layers", "violet"
	case "services":
		return "network", "cyan"
	case "nodes":
		return "server", "green"
	case "namespaces":
		return "folder", "blue"
	case "events":
		return "activity", "orange"
	}
	return "box", "slate"
}

// resourceColor maps the icon color family to a theme color.
func resourceColor(t *ui.Theme, family string) ui.Color {
	switch family {
	case "blue":
		return t.Accent
	case "violet":
		return ui.RGB(139, 92, 246)
	case "teal":
		return ui.RGB(20, 184, 166)
	case "orange":
		return ui.RGB(249, 115, 22)
	case "green":
		return t.Success
	case "amber":
		return ui.RGB(245, 158, 11)
	case "rose":
		return ui.RGB(244, 63, 94)
	case "cyan":
		return ui.RGB(6, 182, 212)
	case "slate":
		return t.TextMuted
	default:
		return t.TextMuted
	}
}

func toneColor(t *ui.Theme, tone string) ui.Color {
	switch tone {
	case "success":
		return t.Success
	case "warning":
		return t.Warning
	case "danger":
		return t.Danger
	case "info":
		return t.Accent
	default:
		return t.TextMuted
	}
}
