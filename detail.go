package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) selectRow(row model.Row) {
	if a.hasSelection && a.selectedRow.UID == row.UID {
		return
	}
	a.hasSelection = true
	a.selectedRow = row
	a.detailTab = 0
	a.summary = nil
	a.events = nil
	a.related = nil
	a.detailErr = nil
	a.yamlState = nil
	a.yamlBuffer = nil
	a.yamlOriginal = ""
	a.yamlEditing = false
	a.yamlErr = ""
	a.secretReveal = false
	a.stopSessions()
	a.loadDetail(row)
}

func (a *App) loadDetail(row model.Row) {
	if a.demo {
		summary, events, related := demoDetail(a.currentRT, row)
		a.detailLoading = false
		a.detailErr = nil
		a.summary = summary
		a.events = events
		a.related = related
		a.yamlOriginal = summary.YAML
		a.yamlBuffer = editor.NewBuffer(summary.YAML)
		a.yamlBuffer.SetLanguage(editor.LanguageFor("resource.yaml"))
		a.yamlState = &editor.State{Buffer: a.yamlBuffer, ReadOnly: true, LineNumbers: editor.LineNumbersOn, TabSize: 2}
		a.invalidate()
		return
	}
	c := a.manager.Cached(a.currentID)
	if c == nil || c.Client == nil || c.Status().State != "ok" {
		a.detailErr = fmt.Errorf("集群尚未连接")
		return
	}
	rt := a.currentRT
	id := a.currentID
	gen := a.detailGen
	a.detailGen++
	a.detailLoading = true
	a.detailErr = nil
	a.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		summary, err := c.Summary(ctx, rt, row.Namespace, row.Name)
		var events []model.Event
		var related []model.RelatedGroup
		if err == nil {
			events, _ = c.EventsFor(ctx, row.Namespace, rt.Kind, row.Name, row.UID)
			related = c.Related(ctx, rt, row.Namespace, row.Name)
		}
		a.update(func() {
			if a.currentID != id || gen != a.detailGen-1 {
				return
			}
			a.detailLoading = false
			if err != nil {
				a.detailErr = kube.FriendlyError(err)
				a.invalidate()
				return
			}
			a.summary = summary
			a.events = events
			a.related = related
			a.yamlOriginal = summary.YAML
			a.yamlBuffer = editor.NewBuffer(summary.YAML)
			a.yamlBuffer.SetLanguage(editor.LanguageFor("resource.yaml"))
			a.yamlState = &editor.State{Buffer: a.yamlBuffer, ReadOnly: true, LineNumbers: editor.LineNumbersOn, TabSize: 2}
			a.invalidate()
		})
	}()
}

func (a *App) inspector(c *ui.Context, t *ui.Theme) {
	if !a.hasSelection {
		return
	}
	row := a.selectedRow
	ui.Column(c).Fill().Background(t.Background).Border(1, t.Border).Children(func() {
		ui.Column(c).Gap(t.Space(1.5)).Padding(t.Space(3)).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				name, family := resourceIcon(a.currentRT.Kind, a.currentRT.Resource)
				iconEl(c, name).FontSize(20).TextColor(resourceColor(t, family))
				ui.Column(c).Gap(1).Grow(1).Children(func() {
					ui.Text(c, kindLabel(a.currentRT.Kind)).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
					ui.Text(c, row.Name).FontSize(15).Bold().Font("monospace").SingleLine().Selectable()
				})
				if row.Namespace != "" {
					badgeText(c, t, row.Namespace)
				}
				ui.Button(c, "").Children(func() { iconEl(c, "x") }).Label("关闭详情").Tooltip("关闭").OnClick(func() { a.requestCloseDetail() })
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				statusBadge(c, t, row.Status, row.Tone)
				if !row.CreatedAt.IsZero() {
					muted(c, t, "创建于 "+formatAge(row.CreatedAt)+"前")
				}
				ui.Spacer(c)
				a.inspectorActions(c, t, row)
			})
		})
		ui.Divider(c)
		labels := []string{"概览", "YAML", "事件", "关联"}
		if a.currentRT.Kind == "Pod" {
			labels = append(labels, "日志", "终端")
		}
		if a.detailTab >= len(labels) {
			a.detailTab = 0
		}
		if ui.Tabs(c, &a.detailTab, labels...).Changed() {
			switch a.detailTab {
			case 4:
				a.startLogsFor(row)
			case 5:
				a.startExecFor(row)
			}
		}
		content := func() {
			switch a.detailTab {
			case 0:
				a.detailOverview(c, t)
			case 1:
				a.yamlTab(c, t)
			case 2:
				a.detailEvents(c, t)
			case 3:
				a.detailRelated(c, t)
			case 4:
				a.logsTab(c, t)
			case 5:
				a.execTab(c, t)
			}
		}
		if a.detailTab == 1 || a.detailTab >= 4 {
			ui.Column(c).Grow(1).Padding(t.Space(3)).Children(content)
		} else {
			ui.Scroll(c.Key("inspector-scroll")).Grow(1).Children(func() {
				ui.Column(c).Gap(t.Space(3)).Padding(t.Space(3)).Children(content)
			})
		}
	})
}

func (a *App) inspectorActions(c *ui.Context, t *ui.Theme, row model.Row) {
	kind := a.currentRT.Kind
	if kind == "Pod" {
		labeledButton(c, "scroll-text", "日志", "查看日志", func() { a.startLogsFor(row); a.detailTab = 4 })
	}
	if kind == "Service" {
		labeledButton(c, "network", "转发", "端口转发", func() { a.openPortForward(row) })
	}
	ui.MenuButton(c, "操作", func(m *ui.Menu) {
		if kind == "Pod" {
			if m.Item("进入容器终端").Chosen() {
				a.startExecFor(row)
				a.detailTab = 5
			}
			if m.Item("端口转发…").Chosen() {
				a.openPortForward(row)
			}
			if m.Item("驱逐 Pod").Chosen() {
				a.askConfirm("驱逐 Pod？", row.Name+" 会被 API Server 的 Eviction API 终止，受 PDB 约束。", func() { a.doEvict(row) })
			}
			m.Separator()
		}
		if kind == "Deployment" || kind == "StatefulSet" || kind == "ReplicaSet" {
			if m.Item("扩缩容…").Chosen() {
				a.openScale(row)
			}
		}
		if kind == "Deployment" || kind == "StatefulSet" || kind == "DaemonSet" {
			if m.Item("滚动重启").Chosen() {
				a.restart(row)
			}
			m.Separator()
		}
		if kind == "CronJob" {
			if m.Item("立即触发").Chosen() {
				a.triggerCronJob(row)
			}
			if m.Item("暂停/恢复").Chosen() {
				a.toggleCronJob(row)
			}
			m.Separator()
		}
		if kind == "Node" {
			if m.Item("禁止调度 / 恢复调度").Chosen() {
				a.toggleCordon(row)
			}
			m.Separator()
		}
		if m.Item("编辑 YAML").Chosen() {
			a.detailTab = 1
		}
		if m.Item("复制名称").Chosen() {
			mygo.Clipboard.WriteText(row.Name)
		}
		if m.Item("复制命名空间").Chosen() && row.Namespace != "" {
			mygo.Clipboard.WriteText(row.Namespace)
		}
		m.Separator()
		if m.Item("删除").Danger().Chosen() {
			a.openDelete(row)
		}
	})
}

func (a *App) detailOverview(c *ui.Context, t *ui.Theme) {
	if a.detailLoading {
		spinnerRow(c, "读取资源详情…")
		return
	}
	if a.detailErr != nil {
		inlineError(c, t, a.detailErr, "", func() { a.loadDetail(a.selectedRow) })
		return
	}
	if a.summary == nil {
		return
	}
	s := a.summary
	ui.Column(c).Gap(t.Space(1.5)).Children(func() {
		section(c, t, "元数据")
		kvRow(c, t, "API Version", s.APIVersion, true)
		kvRow(c, t, "Kind", s.Kind, false)
		if s.Namespace != "" {
			kvRow(c, t, "Namespace", s.Namespace, true)
		}
		kvRow(c, t, "UID", s.UID, true)
		kvRow(c, t, "创建时间", formatTime(s.CreatedAt), false)
		kvRow(c, t, "所有者", ownerText(s.Owner), false)
	})
	if len(s.Fields) > 0 {
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			section(c, t, "状态与配置")
			for _, f := range s.Fields {
				kvRow(c, t, f.Label, f.Value, f.Mono)
			}
		})
	}
	if len(s.Containers) > 0 {
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			section(c, t, "容器")
			for _, ct := range s.Containers {
				ct := ct
				card(c, t).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, ct.Name).Bold().Font("monospace").SingleLine()
							if ct.Init {
								statusBadge(c, t, "init", "info")
							}
							tone := "warning"
							status := ct.State
							if ct.Ready {
								tone = "success"
								status = "Ready"
							} else if status == "" {
								status = "NotReady"
							}
							statusBadge(c, t, status, tone)
							ui.Spacer(c)
							ui.Text(c, fmt.Sprintf("重启 %d", ct.Restarts)).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
						})
						ui.Text(c, ct.Image).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted).SingleLine().Selectable()
						if ct.Reason != "" {
							ui.Text(c, ct.Reason).FontSize(t.FontSize - 2).TextColor(t.Warning)
						}
					})
				})
			}
		})
	}
	if len(s.Conditions) > 0 {
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			section(c, t, "Conditions")
			for _, cond := range s.Conditions {
				tone := "muted"
				switch cond.Status {
				case "True":
					tone = "success"
				case "False":
					tone = "danger"
				case "Unknown":
					tone = "warning"
				}
				ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
					ui.Text(c, cond.Type).Bold().Width(130).Shrink(0)
					statusBadge(c, t, cond.Status, tone)
					ui.Column(c).Gap(2).Grow(1).Children(func() {
						if cond.Reason != "" {
							ui.Text(c, cond.Reason).FontSize(t.FontSize - 1)
						}
						if cond.Message != "" {
							ui.Text(c, cond.Message).FontSize(t.FontSize - 2).TextColor(t.TextMuted).MaxLines(3).Selectable()
						}
					})
					if !cond.Time.IsZero() {
						ui.Text(c, formatAge(cond.Time)).FontSize(t.FontSize - 2).TextColor(t.TextMuted)
					}
				})
			}
		})
	}
	if len(s.SecretData) > 0 {
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			ui.Row(c).Children(func() {
				section(c, t, "Secret 数据")
				ui.Spacer(c)
				ui.Switch(c, &a.secretReveal)
				ui.Text(c, "显示明文").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			})
			keys := make([]string, 0, len(s.SecretData))
			for k := range s.SecretData {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				value := "••••••••"
				if a.secretReveal {
					value = s.SecretData[k]
				}
				kvRow(c, t, k, value, true)
			}
		})
	}
	if len(s.Labels) > 0 || len(s.Annotations) > 0 {
		ui.Column(c).Gap(t.Space(1.5)).Children(func() {
			section(c, t, "标签与注解")
			if len(s.Labels) > 0 {
				kvRow(c, t, "Labels", mapText(s.Labels), true)
			}
			if len(s.Annotations) > 0 {
				kvRow(c, t, "Annotations", fmt.Sprintf("%d 个", len(s.Annotations)), false)
			}
		})
	}
}

func ownerText(owners []model.OwnerRef) string {
	if len(owners) == 0 {
		return ""
	}
	parts := make([]string, 0, len(owners))
	for _, o := range owners {
		parts = append(parts, o.Kind+"/"+o.Name)
	}
	return strings.Join(parts, ", ")
}

func mapText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, "\n")
}

func (a *App) detailEvents(c *ui.Context, t *ui.Theme) {
	if a.detailLoading {
		spinnerRow(c, "读取事件…")
		return
	}
	if len(a.events) == 0 {
		emptyState(c, t, "activity", "没有事件", "这个对象暂时没有关联的 Kubernetes 事件。", "", nil)
		return
	}
	ui.Column(c).Gap(t.Space(1.5)).Children(func() {
		for _, e := range a.events {
			tone := "info"
			if e.Type == "Warning" {
				tone = "warning"
			}
			ui.Column(c).Gap(3).Padding(t.Space(1.5), 0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					statusBadge(c, t, e.Type, tone)
					ui.Text(c, e.Reason).Bold()
					ui.Spacer(c)
					if e.Count > 1 {
						badgeText(c, t, fmt.Sprintf("x%d", e.Count))
					}
					ui.Text(c, formatAge(e.LastSeen)).FontSize(t.FontSize - 2).TextColor(t.TextMuted)
				})
				ui.Text(c, e.Message).FontSize(t.FontSize - 1).TextColor(t.TextMuted).MaxLines(4).Selectable()
			})
			ui.Divider(c)
		}
	})
}

func (a *App) detailRelated(c *ui.Context, t *ui.Theme) {
	if a.detailLoading {
		spinnerRow(c, "查找关联资源…")
		return
	}
	if len(a.related) == 0 {
		emptyState(c, t, "link", "没有关联资源", "当前对象没有发现所有者或常见的子资源。", "", nil)
		return
	}
	for _, group := range a.related {
		ui.Column(c).Gap(t.Space(1)).Children(func() {
			ui.Row(c).Children(func() {
				section(c, t, group.Title)
				ui.Spacer(c)
				if group.Type.Resource != "" {
					ui.Button(c, "打开列表").OnClick(func() { a.router.Push(a.resourcePath(group.Type)) })
				}
			})
			if group.Error != "" {
				ui.Text(c, group.Error).FontSize(t.FontSize - 1).TextColor(t.Danger).MaxLines(2)
			}
			for _, row := range group.Rows {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					statusBadge(c, t, row.Status, row.Tone)
					ui.Text(c, row.Name).Font("monospace").FontSize(t.FontSize - 1).SingleLine().Grow(1)
					if row.Namespace != "" {
						badgeText(c, t, row.Namespace)
					}
				})
			}
		})
	}
}
