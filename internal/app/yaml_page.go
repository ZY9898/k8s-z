package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) yamlTab(c *ui.Context, t *ui.Theme) {
	if a.detailLoading {
		spinnerRow(c, "读取 YAML…")
		return
	}
	if a.detailErr != nil {
		inlineError(c, t, a.detailErr, "", func() { a.loadDetail(a.selectedRow) })
		return
	}
	if a.yamlState == nil || a.yamlBuffer == nil {
		spinnerRow(c, "准备编辑器…")
		return
	}
	ui.Column(c).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if a.yamlEditing {
				statusBadge(c, t, "未保存", "warning")
				labeledButton(c, "save", "保存", "服务端 apply", func() { a.applyEditedYAML() })
				ui.Button(c, "取消编辑").OnClick(func() {
					a.yamlBuffer.Reset(a.yamlOriginal)
					a.yamlState.ReadOnly = true
					a.yamlEditing = false
					a.yamlErr = ""
				})
			} else {
				labeledButton(c, "pencil", "编辑", "编辑 YAML", func() {
					a.yamlEditing = true
					a.yamlState.ReadOnly = false
				})
				labeledButton(c, "rotate-cw", "重置", "恢复服务端内容", func() {
					a.yamlBuffer.Reset(a.yamlOriginal)
					a.yamlErr = ""
				})
			}
			ui.Spacer(c)
			labeledButton(c, "git-branch", "差异", "查看改动", func() { a.showDiff() })
			iconButton(c, "copy", "复制 YAML", "复制", func() {
				mygo.Clipboard.WriteText(a.yamlBuffer.String())
				toastOK(c, "YAML 已复制")
			})
			iconButton(c, "download", "导出 YAML", "导出", func() { a.exportYAML(a.yamlBuffer.String(), a.selectedRow.Name+".yaml") })
			if a.yamlBusy {
				ui.Spinner(c)
			}
		})
		if a.yamlErr != "" {
			inlineError(c, t, fmt.Errorf("%s", a.yamlErr), "", nil)
		}
		ed := editor.View(c, a.yamlState)
		_, hh := c.Size()
		h := hh - 360
		if h < 240 {
			h = 240
		}
		if h > 560 {
			h = 560
		}
		ed.Grow(1).Height(h).Border(1, t.Border).Radius(t.Radius)
	})
}

func (a *App) showDiff() {
	if a.yamlBuffer == nil {
		return
	}
	a.diffState = &editor.DiffState{
		Old:    editor.NewBuffer(a.yamlOriginal),
		New:    editor.NewBuffer(a.yamlBuffer.String()),
		Layout: editor.DiffSplit,
	}
	a.diffOpen = true
	a.invalidate()
}

func (a *App) diffModal(c *ui.Context, t *ui.Theme) {
	if !a.diffOpen || a.diffState == nil {
		return
	}
	cw, ch := c.Size()
	w, h := float32(1100), float32(700)
	if cw-100 < w {
		w = cw - 100
	}
	if ch-100 < h {
		h = ch - 100
	}
	ui.Modal(c, &a.diffOpen, func() {
		ui.Column(c).Width(w).Height(h).Padding(t.Space(6)).Gap(t.Space(4)).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "YAML 差异").FontSize(16).Bold()
				ui.Spacer(c)
				ui.Button(c, "").Children(func() { iconEl(c, "x") }).Label("关闭").OnClick(func() { a.diffOpen = false })
			})
			editor.DiffView(c, a.diffState).Fill()
		})
	})
}

func (a *App) applyEditedYAML() {
	if a.demo {
		a.yamlErr = "演示模式不会修改演示数据；导入 kubeconfig 后可 apply。"
		return
	}
	if a.yamlBuffer == nil {
		return
	}
	data := a.yamlBuffer.String()
	if strings.TrimSpace(data) == "" {
		a.yamlErr = "YAML 不能为空"
		return
	}
	c := a.manager.Cached(a.currentID)
	if c == nil {
		a.yamlErr = "集群尚未连接"
		return
	}
	a.yamlBusy = true
	a.yamlErr = ""
	gen := a.detailGen
	a.invalidate()
	rt := a.currentRT
	row := a.selectedRow
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := c.Apply(ctx, data, model.ApplyOptions{DefaultNamespace: row.Namespace})
		a.update(func() {
			a.yamlBusy = false
			if err != nil {
				a.yamlErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.yamlOriginal = data
			a.yamlEditing = false
			a.yamlState.ReadOnly = true
			if gen == a.detailGen-1 {
				a.loadDetail(row)
			}
			a.loadList(false)
			a.invalidate()
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已应用 " + rt.Kind + "/" + row.Name})
		})
	}()
}

func (a *App) exportYAML(data, name string) {
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出 YAML",
			DefaultPath: name,
			Filters:     []mygo.FileFilter{{Name: "YAML", Extensions: []string{"yaml", "yml"}}},
		})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			a.update(func() {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "导出失败", Description: err.Error()})
			})
			return
		}
		a.update(func() {
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已导出", Description: path})
		})
	}()
}

func (a *App) openCreate(rt model.ResourceType) {
	a.createRT = rt
	a.createTemplate = templateForNamespace(defaultTemplate(rt), a.namespace)
	a.createBuffer = editor.NewBuffer(a.createTemplate)
	a.createBuffer.SetLanguage(editor.LanguageFor("resource.yaml"))
	a.createState = &editor.State{Buffer: a.createBuffer, LineNumbers: editor.LineNumbersOn, TabSize: 2}
	a.createErr = ""
	a.createBusy = false
	a.router.Push("/create")
}

func (a *App) createPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.createPageBody(c, t) })
}

func (a *App) createPageBody(c *ui.Context, t *ui.Theme) {
	if a.createState == nil || a.createBuffer == nil {
		a.openCreate(a.currentRT)
	}
	pageHeader(c, t, "创建资源", "从 YAML 创建或应用资源；支持多文档和 server-side apply。", func() {
		primaryButton(c, "check", "应用", func() { a.applyCreate() })
		labeledButton(c, "check", "验证", "dry-run 校验", func() { a.validateCreate() })
		ui.Button(c, "取消").OnClick(func() { a.router.Back() })
	})
	toolbarCard(c, t).Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			templates := templateNames()
			if a.createTemplateName == "" {
				a.createTemplateName = templates[0]
			}
			if ui.Select(c, &a.createTemplateName, templates).Label("模板").Width(180).Changed() {
				a.useTemplate(a.createTemplateName)
			}
			ui.Spacer(c)
			if a.createBusy {
				ui.Spinner(c)
			}
			badgeText(c, t, "Cmd/Ctrl+Enter 应用")
		})
	})
	if a.createErr != "" {
		inlineError(c, t, fmt.Errorf("%s", a.createErr), "", nil)
	}
	dataCard(c, t).Grow(1).Children(func() {
		editor.View(c, a.createState).Fill()
	})
}

func templateForNamespace(tmpl, namespace string) string {
	if namespace == "" || namespace == "全部命名空间" {
		return tmpl
	}
	return strings.ReplaceAll(tmpl, "namespace: default", "namespace: "+namespace)
}

func (a *App) useTemplate(name string) {
	kind := strings.TrimSuffix(name, " 模板")
	switch name {
	case "Pod":
		a.createRT = model.ResourceType{Group: "", Version: "v1", Resource: "pods", Namespaced: true, Kind: "Pod"}
	case "Deployment":
		a.createRT = model.ResourceType{Group: "apps", Version: "v1", Resource: "deployments", Namespaced: true, Kind: "Deployment"}
	case "StatefulSet":
		a.createRT = model.ResourceType{Group: "apps", Version: "v1", Resource: "statefulsets", Namespaced: true, Kind: "StatefulSet"}
	case "Service":
		a.createRT = model.ResourceType{Group: "", Version: "v1", Resource: "services", Namespaced: true, Kind: "Service"}
	case "ConfigMap":
		a.createRT = model.ResourceType{Group: "", Version: "v1", Resource: "configmaps", Namespaced: true, Kind: "ConfigMap"}
	case "Secret":
		a.createRT = model.ResourceType{Group: "", Version: "v1", Resource: "secrets", Namespaced: true, Kind: "Secret"}
	case "Namespace":
		a.createRT = model.ResourceType{Group: "", Version: "v1", Resource: "namespaces", Namespaced: false, Kind: "Namespace"}
	default:
		_ = kind
	}
	a.createTemplate = templateForNamespace(defaultTemplate(a.createRT), a.namespace)
	a.createBuffer.Reset(a.createTemplate)
	a.createState.ReadOnly = false
	a.createErr = ""
}

func (a *App) applyCreate() {
	a.applyCreateWithDryRun(false)
}

func (a *App) validateCreate() {
	a.applyCreateWithDryRun(true)
}

func (a *App) applyCreateWithDryRun(dryRun bool) {
	if a.demo {
		a.createErr = "演示模式不会连接真实集群；导入 kubeconfig 后可创建资源。"
		return
	}
	if a.createBuffer == nil {
		return
	}
	data := a.createBuffer.String()
	if strings.TrimSpace(data) == "" {
		a.createErr = "YAML 不能为空"
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		a.createErr = "集群尚未连接"
		return
	}
	a.createBusy = true
	a.createErr = ""
	ns := a.namespace
	a.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := cluster.Apply(ctx, data, model.ApplyOptions{DefaultNamespace: ns, DryRun: dryRun, Force: false})
		a.update(func() {
			a.createBusy = false
			if err != nil {
				a.createErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			if dryRun {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "验证通过", Description: fmt.Sprintf("%d 个资源", len(res))})
				a.invalidate()
				return
			}
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已应用", Description: fmt.Sprintf("%d 个资源", len(res))})
			if len(res) == 1 {
				for _, r := range a.resources {
					if r.Kind == res[0].Kind {
						a.currentRT = r
						a.router.Replace(a.resourcePath(r))
						break
					}
				}
			}
			a.loadList(false)
			a.invalidate()
		})
	}()
}

func defaultTemplate(rt model.ResourceType) string {
	ns := "default"
	switch rt.Kind {
	case "Pod":
		return fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata:
  name: example
  namespace: %s
  labels:
    app: example
spec:
  containers:
    - name: app
      image: nginx:1.27
      ports:
        - containerPort: 80
`, ns)
	case "Deployment":
		return fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: example
  namespace: %s
  labels:
    app: example
spec:
  replicas: 2
  selector:
    matchLabels:
      app: example
  template:
    metadata:
      labels:
        app: example
    spec:
      containers:
        - name: app
          image: nginx:1.27
          ports:
            - containerPort: 80
`, ns)
	case "StatefulSet":
		return fmt.Sprintf(`apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: example
  namespace: %s
spec:
  serviceName: example
  replicas: 1
  selector:
    matchLabels:
      app: example
  template:
    metadata:
      labels:
        app: example
    spec:
      containers:
        - name: app
          image: nginx:1.27
`, ns)
	case "Service":
		return fmt.Sprintf(`apiVersion: v1
kind: Service
metadata:
  name: example
  namespace: %s
spec:
  selector:
    app: example
  ports:
    - port: 80
      targetPort: 80
`, ns)
	case "ConfigMap":
		return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: example
  namespace: %s
data:
  key: value
`, ns)
	case "Secret":
		return fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: example
  namespace: %s
type: Opaque
stringData:
  username: admin
  password: change-me
`, ns)
	case "Namespace":
		return `apiVersion: v1
kind: Namespace
metadata:
  name: example
`
	default:
		return fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: example
  namespace: %s
data:
  key: value
`, ns)
	}
}

func templateNames() []string {
	return []string{"Deployment", "Pod", "Service", "ConfigMap", "Secret", "StatefulSet", "Namespace"}
}
