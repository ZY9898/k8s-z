package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
)

func (a *App) openImportDialog() {
	a.importOpen = true
	a.importStep = 0
	a.importErr = ""
	a.importPath = ""
	a.importItems = nil
	a.invalidate()
}

func (a *App) welcome(c *ui.Context, t *ui.Theme) {
	ui.Scroll(c.Key("welcome")).Fill().Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Center().Gap(t.Space(6)).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					iconEl(c, "k8sz").FontSize(44).TextColor(t.Accent)
					ui.Text(c, "K8s-Z").FontSize(34).Bold()
				})
				ui.Text(c, "一个为日常运维而生的 Kubernetes 桌面管理器").FontSize(16).TextColor(t.TextMuted).TextAlign(ui.Center)
				ui.Text(c, "导入 kubeconfig，浏览所有 API 资源，查看日志、进入容器终端、转发端口。").TextColor(t.TextMuted).TextAlign(ui.Center).MaxLines(2).Width(560)

				actionGroup(c, t, func() {
					primaryButton(c, "plus", "导入 kubeconfig", func() { a.openImportDialog() })
					if p := kube.DefaultPath(); p != "" {
						labeledButton(c, "folder", "使用默认配置", p, func() { a.inspectKubeconfig(p) })
					}
					labeledButton(c, "boxes", "查看演示", "不需要集群，浏览完整的界面与交互", func() { a.switchCluster("demo") })
				})

				if len(a.clusters) > 0 {
					ui.Column(c).Gap(t.Space(2)).Width(620).Children(func() {
						section(c, t, "最近的集群")
						for _, cl := range a.clusters {
							cl := cl
							card(c, t).Width(620).Children(func() {
								ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
									iconEl(c, "server").TextColor(t.Accent)
									ui.Column(c).Gap(4).Children(func() {
										ui.Text(c, a.clusterDisplay(cl)).Bold()
										ui.Text(c, cl.Server).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted)
									})
									ui.Spacer(c)
									statusBadge(c, t, stateLabel(cl.Status.State), statusTone(cl.Status.State))
									ui.Button(c, "打开").OnClick(func() { a.switchCluster(cl.ID) })
								})
							})
						}
					})
				}

				ui.Text(c, "支持原生 Kubernetes API、CRD 和动态资源发现 · 凭据仅保存在本机 Go 侧").FontSize(t.FontSize - 1).TextColor(t.TextMuted).TextAlign(ui.Center).MaxLines(2)
			})
		})
	})
}

func statusTone(state string) string {
	switch state {
	case "ok":
		return "success"
	case "connecting":
		return "warning"
	case "error":
		return "danger"
	default:
		return "muted"
	}
}

func (a *App) connectingPage(c *ui.Context, t *ui.Theme) {
	name := a.currentProfile().Name
	if name == "" {
		name = a.currentID
	}
	ui.Column(c).Fill().Center().Gap(t.Space(4)).Padding(t.Space(6)).Children(func() {
		ui.Spinner(c)
		ui.Text(c, "正在连接 "+name).FontSize(16).Bold()
		ui.Text(c, "读取 kubeconfig 并请求 API Server…").TextColor(t.TextMuted)
	})
}

func (a *App) connectionErrorPage(c *ui.Context, t *ui.Theme) {
	name := a.currentProfile().Name
	if name == "" {
		name = a.currentID
	}
	ui.Column(c).Fill().Center().Gap(t.Space(4)).Padding(t.Space(6)).Children(func() {
		iconEl(c, "triangle-alert").FontSize(36).TextColor(t.Danger)
		ui.Text(c, "无法连接 "+name).FontSize(18).Bold()
		ui.Text(c, a.connectErr).TextColor(t.Danger).TextAlign(ui.Center).MaxLines(4).Width(620).Selectable()
		if p := a.currentProfile(); p.Server != "" {
			ui.Text(c, p.Server).Font("monospace").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
		}
		actionGroup(c, t, func() {
			labeledButton(c, "refresh-cw", "重试", "重新连接", a.retryConnect)
			labeledButton(c, "plus", "导入其他集群", "导入 kubeconfig", func() { a.openImportDialog() })
			labeledButton(c, "settings", "集群设置", "打开设置", func() { a.router.Push("/settings") })
		})
	})
}

func (a *App) retryConnect() {
	if a.currentID == "" {
		return
	}
	a.connectErr = ""
	a.connecting = true
	a.invalidate()
	go a.connect(a.currentID)
}

func (a *App) inspectKubeconfig(path string) {
	if path == "" {
		return
	}
	a.importOpen = true
	a.importStep = 0
	a.importBusy = true
	a.importErr = ""
	a.importPath = path
	a.invalidate()
	go func() {
		contexts, err := kube.InspectFile(path)
		a.update(func() {
			a.importBusy = false
			if err != nil {
				a.importErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.importItems = make([]importItem, 0, len(contexts))
			for _, ci := range contexts {
				item := importItem{Info: ci, Selected: ci.Current}
				a.importItems = append(a.importItems, item)
			}
			any := false
			for _, it := range a.importItems {
				if it.Selected {
					any = true
					break
				}
			}
			if !any && len(a.importItems) > 0 {
				a.importItems[0].Selected = true
			}
			a.importStep = 1
			a.invalidate()
		})
	}()
}

func (a *App) pickKubeconfig() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "选择 kubeconfig",
			Filters: []mygo.FileFilter{
				{Name: "kubeconfig", Extensions: []string{"yaml", "yml", "config", "kubeconfig"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if err != nil {
			a.update(func() { a.importErr = kube.FriendlyError(err).Error(); a.invalidate() })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.inspectKubeconfig(paths[0])
	}()
}

func (a *App) importSelected() {
	var names []string
	for _, it := range a.importItems {
		if it.Selected {
			names = append(names, it.Info.Context)
		}
	}
	if len(names) == 0 {
		a.importErr = "请选择至少一个 context"
		return
	}
	a.importBusy = true
	a.importErr = ""
	path := a.importPath
	go func() {
		profiles, err := a.manager.Store().ImportContexts(path, names)
		a.update(func() {
			a.importBusy = false
			if err != nil {
				a.importErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.loadClusters()
			a.importOpen = false
			a.invalidate()
			if len(profiles) > 0 {
				a.switchCluster(profiles[0].ID)
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已导入 " + fmt.Sprint(len(profiles)) + " 个集群"})
			}
		})
	}()
}

func (a *App) importModal(c *ui.Context, t *ui.Theme) {
	ui.Modal(c, &a.importOpen, func() {
		ui.Column(c).Width(720).MaxHeightPercent(82).Padding(t.Space(6)).Gap(t.Space(6)).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				iconEl(c, "plus").TextColor(t.Accent)
				ui.Text(c, "导入 kubeconfig").FontSize(18).Bold()
				ui.Spacer(c)
				ui.Button(c, "").Children(func() { iconEl(c, "x") }).Label("关闭").OnClick(func() { a.importOpen = false })
			})
			if a.importBusy {
				spinnerRow(c, "正在读取 kubeconfig…")
			}
			if a.importErr != "" {
				ui.Row(c).Gap(t.Space(2)).Padding(t.Space(2)).Radius(t.Radius).Background(t.Danger.Alpha(0.1)).Border(1, t.Danger.Alpha(0.3)).Children(func() {
					iconEl(c, "triangle-alert").TextColor(t.Danger)
					ui.Text(c, a.importErr).TextColor(t.Danger).Grow(1)
				})
			}
			switch a.importStep {
			case 0:
				ui.Text(c, "选择一个 kubeconfig 文件，或使用当前用户的默认配置。").TextColor(t.TextMuted)
				ui.Row(c).Gap(8).Children(func() {
					primaryButton(c, "folder", "选择文件", func() { a.pickKubeconfig() })
					labeledButton(c, "file-text", "使用默认配置", kube.DefaultPath(), func() {
						p := kube.DefaultPath()
						if p == "" {
							a.importErr = "没有找到 ~/.kube/config 或 KUBECONFIG"
							return
						}
						a.inspectKubeconfig(p)
					})
				})
				if a.importPath != "" {
					ui.Text(c, a.importPath).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted).Selectable()
				}
				ui.Text(c, "凭据会被复制到本应用的用户数据目录（0600），不会显示在界面上。").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			case 1:
				ui.Text(c, a.importPath).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted).Selectable()
				ui.Row(c).Gap(t.Space(3)).Children(func() {
					labeledButton(c, "check", "全选", "", func() {
						for i := range a.importItems {
							a.importItems[i].Selected = true
						}
					})
					labeledButton(c, "x", "全不选", "", func() {
						for i := range a.importItems {
							a.importItems[i].Selected = false
						}
					})
				})
				ui.Scroll(c.Key("import-contexts")).Height(300).Children(func() {
					ui.Column(c).Gap(t.Space(2)).Children(func() {
						for i := range a.importItems {
							i := i
							it := &a.importItems[i]
							row := ui.Column(c).Gap(t.Space(2)).Padding(t.Space(4)).Radius(t.Radius).Border(1, t.Border).Background(t.Surface)
							row.Children(func() {
								ui.Checkbox(c, &it.Selected, it.Info.Context)
								ui.Row(c).Gap(t.Space(2)).PaddingStart(t.Space(6)).Children(func() {
									ui.Text(c, it.Info.Server).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted)
									ui.Spacer(c)
									badgeText(c, t, it.Info.AuthType)
									if it.Info.Current {
										statusBadge(c, t, "current", "info")
									}
								})
								for _, w := range it.Info.Warnings {
									ui.Text(c, w).FontSize(t.FontSize - 2).TextColor(t.Warning).PaddingStart(t.Space(6))
								}
							})
						}
					})
				})
				ui.Row(c).Gap(t.Space(3)).Justify(ui.End).Children(func() {
					ui.Button(c, "返回").OnClick(func() { a.importStep = 0 })
					ui.Button(c, "取消").OnClick(func() { a.importOpen = false })
					primaryButton(c, "plus", "导入所选 context", func() { a.importSelected() })
				})
			}
		})
	})
}

func (a *App) clusterSummaryText() string {
	if a.currentID == "" {
		return "未选择集群"
	}
	if cl := a.clusterInfo(a.currentID); cl != nil {
		parts := []string{cl.Name}
		if cl.Status.Version != "" {
			parts = append(parts, cl.Status.Version)
		}
		return strings.Join(parts, " · ")
	}
	return a.currentID
}
