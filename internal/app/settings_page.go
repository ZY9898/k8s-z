package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func themeChoice(theme string) string {
	switch theme {
	case "light":
		return "浅色"
	case "dark":
		return "深色"
	default:
		return "跟随系统"
	}
}

func themeValue(choice string) string {
	switch choice {
	case "浅色":
		return "light"
	case "深色":
		return "dark"
	default:
		return "system"
	}
}

func (a *App) settingsPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.settingsPageBody(c, t) })
}

func (a *App) settingsPageBody(c *ui.Context, t *ui.Theme) {
	if a.themeChoice == "" {
		a.themeChoice = themeChoice(a.settings.Theme)
	}
	if a.refreshValue == 0 && a.settings.RefreshSeconds > 0 {
		a.refreshValue = float64(a.settings.RefreshSeconds)
	}
	if a.logTailValue == 0 && a.settings.LogTailLines > 0 {
		a.logTailValue = float64(a.settings.LogTailLines)
	}
	pageHeader(c, t, "设置", "外观、刷新、日志和本地数据。", func() {
		labeledButton(c, "plus", "导入 kubeconfig", "添加集群", func() { a.openImportDialog() })
	})
	ui.Scroll(c.Key("settings")).Fill().Children(func() {
		ui.Column(c).Gap(t.Space(6)).Children(func() {
			card(c, t).Children(func() {
				ui.Column(c).Gap(t.Space(2)).Children(func() {
					section(c, t, "外观")
					ui.Text(c, "主题").TextColor(t.TextMuted)
					themes := []string{"跟随系统", "浅色", "深色"}
					if ui.Select(c, &a.themeChoice, themes).Width(180).Changed() {
						a.settings.Theme = themeValue(a.themeChoice)
						a.saveSettings()
						a.invalidate()
					}
					ui.Text(c, "主题切换立即生效；深色模式下的状态颜色会自动适配。").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
				})
			})
			card(c, t).Children(func() {
				ui.Column(c).Gap(t.Space(2)).Children(func() {
					section(c, t, "刷新与日志")
					ui.Form(c, func() {
						ui.Field(c, "自动刷新间隔（秒）", func() {
							ui.NumberInput(c, &a.refreshValue, 0, 300, 5)
						}).Description("0 表示关闭自动刷新。").Gap(t.Space(2))
						ui.Field(c, "日志默认尾部行数", func() {
							ui.NumberInput(c, &a.logTailValue, 50, 10000, 100)
						}).Gap(t.Space(2))
						ui.Field(c, "扩展列", func() {
							if ui.Switch(c, &a.settings.ShowAllColumns).Changed() {
								a.saveSettings()
								a.rebuildRows()
							}
						}).Description("显示 Table API 返回的扩展列。").Gap(t.Space(2))
						ui.Field(c, "危险操作确认", func() {
							if ui.Switch(c, &a.settings.ConfirmDestructive).Changed() {
								a.saveSettings()
							}
						}).Description("删除、重启等操作前确认。").Gap(t.Space(2))
					}).Gap(t.Space(4))
					ui.Row(c).Justify(ui.End).Children(func() {
						if ui.Button(c, "保存刷新设置").Width(180).Clicked() {
							a.settings.RefreshSeconds = int(a.refreshValue)
							a.settings.LogTailLines = int(a.logTailValue)
							a.saveSettings()
							a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "设置已保存"})
						}
					})
				})
			})
			card(c, t).Children(func() {
				ui.Column(c).Gap(t.Space(2)).Children(func() {
					ui.Row(c).Children(func() {
						section(c, t, "集群")
						ui.Spacer(c)
						ui.Button(c, "导入").OnClick(func() { a.openImportDialog() })
					})
					if len(a.clusters) == 0 {
						ui.Text(c, "还没有导入集群。").TextColor(t.TextMuted)
					}
					for _, cl := range a.clusters {
						cl := cl
						ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Padding(t.Space(2), 0).Children(func() {
							iconEl(c, "server").TextColor(t.Accent)
							ui.Column(c).Gap(4).Grow(1).Children(func() {
								ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
									ui.Text(c, a.clusterDisplay(cl)).Bold()
									if cl.ID == a.currentID {
										statusBadge(c, t, "当前", "info")
									}
									statusBadge(c, t, stateLabel(cl.Status.State), statusTone(cl.Status.State))
								})
								ui.Text(c, cl.Server).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted).Selectable()
								ui.Text(c, "Context: "+cl.Context+" · 认证: "+cl.AuthType).FontSize(t.FontSize - 2).TextColor(t.TextMuted)
							})
							if cl.ID != a.currentID {
								ui.Button(c, "连接").OnClick(func() { a.switchCluster(cl.ID) })
							}
							ui.Button(c, "移除").OnClick(func() {
								a.removeClusterID = cl.ID
								a.removeClusterOpen = true
							})
						})
						if cl.ID != a.clusters[len(a.clusters)-1].ID {
							ui.Divider(c)
						}
					}
				})
			})
			card(c, t).Children(func() {
				ui.Column(c).Gap(t.Space(2)).Children(func() {
					section(c, t, "本地数据")
					kvRow(c, t, "用户数据", a.userData, true)
					ui.Row(c).Gap(t.Space(3)).Children(func() {
						labeledButton(c, "folder", "打开数据目录", a.userData, func() { _ = mygo.Shell.OpenPath(a.userData) })
						labeledButton(c, "refresh-cw", "重置窗口位置", "清除保存的窗口大小", func() {
							_ = mygo.App.ClearWindowStates()
							a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "窗口状态已重置", Description: "下次启动窗口将使用默认大小。"})
						})
					})
					ui.Text(c, "kubeconfig 副本保存在 kubeconfigs/ 下，权限为 0600；前端和日志中不会出现 token。").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
				})
			})
			card(c, t).Children(func() {
				ui.Column(c).Gap(t.Space(2)).Children(func() {
					section(c, t, "关于")
					kvRow(c, t, "应用", "K8s-Z "+mygo.App.Version(), false)
					kvRow(c, t, "框架", "MyGo 原生 UI", false)
					kvRow(c, t, "Kubernetes 客户端", "client-go v0.36.5", true)
					ui.Text(c, "MIT License · Kubernetes 是 Linux Foundation 的注册商标").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
				})
			})
		})
	})
}

func (a *App) removeCluster(id string) {
	if id == "" {
		return
	}
	current := id == a.currentID
	if err := a.manager.Remove(id); err != nil {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "移除失败", Description: kube.FriendlyError(err).Error()})
		return
	}
	a.loadClusters()
	if current {
		a.stopSessions()
		a.currentID = ""
		a.hasSelection = false
		a.selectedRow = model.Row{}
		a.clearList()
		a.clearDetail()
		if len(a.clusters) > 0 {
			a.switchCluster(a.clusters[0].ID)
		} else {
			a.router.Replace("/welcome")
		}
	}
	a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "集群已移除"})
	a.invalidate()
}
