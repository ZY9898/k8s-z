package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) openDelete(row model.Row) {
	a.deleteTarget = row
	a.deleteInput = ""
	a.deleteErr = ""
	a.deleteBusy = false
	a.deleteOpen = true
	a.invalidate()
}

func (a *App) deleteModal(c *ui.Context, t *ui.Theme) {
	if !a.deleteOpen {
		return
	}
	row := a.deleteTarget
	needName := a.currentRT.Kind == "Namespace"
	ui.Modal(c, &a.deleteOpen, func() {
		ui.Column(c).Width(480).Padding(t.Space(6)).Gap(t.Space(4)).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				iconEl(c, "trash-2").TextColor(t.Danger)
				ui.Text(c, "删除 "+kindLabel(a.currentRT.Kind)).FontSize(17).Bold()
			})
			ui.Text(c, row.Name).Font("monospace").Bold().Selectable()
			ui.Text(c, "此操作无法撤销。"+deleteImpact(a.currentRT.Kind)).TextColor(t.TextMuted)
			if needName {
				ui.Text(c, "请输入资源名称以确认：").TextColor(t.Danger).FontSize(t.FontSize - 1)
				ui.TextInput(c, &a.deleteInput).Placeholder(row.Name).AutoFocus()
			}
			if a.deleteErr != "" {
				inlineError(c, t, fmt.Errorf("%s", a.deleteErr), "", nil)
			}
			ui.Row(c).Gap(t.Space(3)).Justify(ui.End).Children(func() {
				ui.Button(c, "取消").OnClick(func() { a.deleteOpen = false })
				del := ui.Button(c, "").Children(func() {
					ui.Text(c, "删除")
				}).Background(t.Danger).TextColor(ui.RGB(255, 255, 255))
				if needName && a.deleteInput != row.Name {
					del = del.Disabled(true)
				}
				if a.deleteBusy {
					del = del.Disabled(true)
				}
				del = del.OnClick(func() { a.performDelete() })
				if a.deleteBusy {
					ui.Spinner(c)
				}
			})
		})
	})
}

func deleteImpact(kind string) string {
	switch kind {
	case "Namespace":
		return "命名空间中的所有资源都会被删除。"
	case "Node":
		return "这会从集群移除 Node 对象；通常应使用 cordon/drain，而不是直接删除。"
	case "CustomResourceDefinition":
		return "删除 CRD 会同时删除该类型的所有自定义资源。"
	case "PersistentVolumeClaim":
		return "底层存储是否会保留取决于 StorageClass 的回收策略。"
	default:
		return ""
	}
}

func (a *App) performDelete() {
	if a.demo {
		a.deleteOpen = false
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	row := a.deleteTarget
	if row.Name == "" {
		return
	}
	if a.currentRT.Kind == "Namespace" && a.deleteInput != row.Name {
		a.deleteErr = "名称不匹配"
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		a.deleteErr = "集群尚未连接"
		return
	}
	a.deleteBusy = true
	a.deleteErr = ""
	rt := a.currentRT
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := cluster.Delete(ctx, rt, row.Namespace, row.Name, model.DeleteOptions{Propagation: "Background"})
		a.update(func() {
			a.deleteBusy = false
			if err != nil {
				a.deleteErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.deleteOpen = false
			a.clearDetail()
			if rt.Kind == "Namespace" {
				if a.namespace == row.Name {
					a.namespace = "default"
					a.nsSelect = "default"
					a.settings.Namespaces[a.currentID] = "default"
					a.saveSettings()
				}
				a.loadNamespaces(cluster)
			}
			a.loadList(false)
			a.loadOverview(nil)
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已删除 " + kindLabel(rt.Kind) + "/" + row.Name})
			a.invalidate()
		})
	}()
}

func (a *App) openScale(row model.Row) {
	a.scaleTarget = row
	a.scaleValue = float64(objectReplicas(row, 1))
	a.scaleErr = ""
	a.scaleBusy = false
	a.scaleOpen = true
	a.invalidate()
}

func (a *App) scaleModal(c *ui.Context, t *ui.Theme) {
	if !a.scaleOpen {
		return
	}
	row := a.scaleTarget
	ui.Modal(c, &a.scaleOpen, func() {
		ui.Column(c).Width(420).Padding(t.Space(6)).Gap(t.Space(4)).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				iconEl(c, "trending-up").TextColor(t.Accent)
				ui.Text(c, "调整副本数").FontSize(17).Bold()
			})
			ui.Text(c, row.Name).Font("monospace").Bold().Selectable()
			ui.Text(c, "Deployment 的 HPA 如果正在管理副本数，手动修改可能被覆盖。").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			ui.Field(c, "副本数", func() {
				ui.NumberInput(c, &a.scaleValue, 0, 1000, 1).AutoFocus()
			}).Gap(t.Space(2))
			if a.scaleErr != "" {
				inlineError(c, t, fmt.Errorf("%s", a.scaleErr), "", nil)
			}
			ui.Row(c).Gap(t.Space(3)).Justify(ui.End).Children(func() {
				ui.Button(c, "取消").OnClick(func() { a.scaleOpen = false })
				primaryButton(c, "check", "应用", func() { a.performScale() })
				if a.scaleBusy {
					ui.Spinner(c)
				}
			})
		})
	})
}

func (a *App) performScale() {
	if a.demo {
		a.scaleOpen = false
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	row := a.scaleTarget
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		a.scaleErr = "集群尚未连接"
		return
	}
	a.scaleBusy = true
	a.scaleErr = ""
	rt := a.currentRT
	replicas := int32(a.scaleValue)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := cluster.Scale(ctx, rt, row.Namespace, row.Name, replicas)
		a.update(func() {
			a.scaleBusy = false
			if err != nil {
				a.scaleErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.scaleOpen = false
			a.loadList(false)
			a.reloadDetailIfSelected(row)
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: fmt.Sprintf("已将 %s 调整为 %d 个副本", row.Name, replicas)})
			a.invalidate()
		})
	}()
}

func (a *App) reloadDetailIfSelected(row model.Row) {
	if a.hasSelection && a.selectedRow.UID == row.UID {
		a.loadDetail(row)
	}
}

func (a *App) restart(row model.Row) {
	if a.demo {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		return
	}
	if a.settings.ConfirmDestructive {
		a.askConfirm("滚动重启 "+kindLabel(a.currentRT.Kind)+"？", row.Name+" 的 Pod 会被逐个替换。", func() { a.doRestart(row) })
		return
	}
	a.doRestart(row)
}

func (a *App) doRestart(row model.Row) {
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		return
	}
	rt := a.currentRT
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := cluster.Restart(ctx, rt, row.Namespace, row.Name)
		a.update(func() {
			if err != nil {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "重启失败", Description: kube.FriendlyError(err).Error()})
			} else {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已触发滚动重启", Description: row.Name})
				a.loadList(false)
				a.reloadDetailIfSelected(row)
			}
			a.invalidate()
		})
	}()
}

func (a *App) doEvict(row model.Row) {
	if a.demo {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := cluster.EvictPod(ctx, row.Namespace, row.Name)
		a.update(func() {
			if err != nil {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "驱逐失败", Description: kube.FriendlyError(err).Error()})
			} else {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已发送驱逐请求", Description: row.Name})
				a.loadList(false)
				if a.hasSelection && a.selectedRow.UID == row.UID {
					a.clearDetail()
				}
			}
			a.invalidate()
		})
	}()
}

func (a *App) toggleCronJob(row model.Row) {
	if a.demo {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		return
	}
	suspend := objectBool(row, "spec", "suspend")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := cluster.SuspendCronJob(ctx, row.Namespace, row.Name, !suspend)
		a.update(func() {
			if err != nil {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "操作失败", Description: kube.FriendlyError(err).Error()})
			} else {
				msg := "已恢复 CronJob"
				if !suspend {
					msg = "已暂停 CronJob"
				}
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: msg, Description: row.Name})
				a.loadList(false)
				a.reloadDetailIfSelected(row)
			}
			a.invalidate()
		})
	}()
}

func (a *App) triggerCronJob(row model.Row) {
	if a.demo {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		name, err := cluster.TriggerCronJob(ctx, row.Namespace, row.Name)
		a.update(func() {
			if err != nil {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "触发失败", Description: kube.FriendlyError(err).Error()})
			} else {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "已创建 Job", Description: name})
				if rt, ok := a.findResource("jobs"); ok {
					a.router.Push(a.resourcePath(rt))
				}
			}
			a.invalidate()
		})
	}()
}

func (a *App) toggleCordon(row model.Row) {
	if a.demo {
		a.pendingToasts = append(a.pendingToasts, ui.Toast{Title: "演示模式", Description: "不会修改演示数据。"})
		a.invalidate()
		return
	}
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		return
	}
	unsched := objectBool(row, "spec", "unschedulable")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := cluster.Cordon(ctx, row.Name, !unsched)
		a.update(func() {
			if err != nil {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "操作失败", Description: kube.FriendlyError(err).Error()})
			} else {
				msg := "节点已恢复调度"
				if !unsched {
					msg = "节点已禁止调度"
				}
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: msg, Description: row.Name})
				a.loadList(false)
				a.reloadDetailIfSelected(row)
			}
			a.invalidate()
		})
	}()
}

func (a *App) openPortForward(row model.Row) {
	a.pfTarget = row
	a.pfService = a.currentRT.Kind == "Service"
	a.pfLocal = 0
	a.pfRemote = float64(a.objectRemotePort(row))
	a.pfErr = ""
	a.pfBusy = false
	a.pfOpen = true
	a.invalidate()
}

func (a *App) portForwardModal(c *ui.Context, t *ui.Theme) {
	if !a.pfOpen {
		return
	}
	row := a.pfTarget
	ui.Modal(c, &a.pfOpen, func() {
		ui.Column(c).Width(460).Padding(t.Space(6)).Gap(t.Space(4)).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				iconEl(c, "network").TextColor(t.Accent)
				ui.Text(c, "端口转发").FontSize(17).Bold()
			})
			ui.Text(c, row.Name).Font("monospace").Bold().Selectable()
			ui.Text(c, "本地 127.0.0.1 → Kubernetes 资源。转发在应用关闭前保持活动。").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			ui.Form(c, func() {
				ui.Field(c, "本地端口", func() {
					ui.NumberInput(c, &a.pfLocal, 0, 65535, 1)
				}).Description("0 表示自动选择可用端口").Gap(t.Space(2))
				ui.Field(c, "目标端口", func() {
					ui.NumberInput(c, &a.pfRemote, 1, 65535, 1)
				}).Gap(t.Space(2))
			}).Gap(t.Space(4))
			if a.pfErr != "" {
				inlineError(c, t, fmt.Errorf("%s", a.pfErr), "", nil)
			}
			ui.Row(c).Gap(t.Space(3)).Justify(ui.End).Children(func() {
				ui.Button(c, "取消").OnClick(func() { a.pfOpen = false })
				primaryButton(c, "play", "开始转发", func() { a.performPortForward() })
				if a.pfBusy {
					ui.Spinner(c)
				}
			})
		})
	})
}

func (a *App) performPortForward() {
	if a.demo {
		a.pfErr = "演示模式不连接真实集群；导入 kubeconfig 后可创建端口转发。"
		return
	}
	row := a.pfTarget
	cluster := a.manager.Cached(a.currentID)
	if cluster == nil {
		a.pfErr = "集群尚未连接"
		return
	}
	a.pfBusy = true
	a.pfErr = ""
	opts := model.PortForwardOptions{
		Namespace:  row.Namespace,
		RemotePort: int(a.pfRemote),
		LocalPort:  int(a.pfLocal),
	}
	if a.pfService {
		opts.Service = row.Name
	} else {
		opts.Pod = row.Name
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		info, err := a.forwards.Start(ctx, cluster, opts)
		a.update(func() {
			a.pfBusy = false
			if err != nil {
				a.pfErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.pfOpen = false
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "端口转发已启动", Description: fmt.Sprintf("127.0.0.1:%d → %s:%d", info.LocalPort, info.Pod, info.RemotePort)})
			a.invalidate()
		})
	}()
}

func (a *App) forwardsPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.forwardsPageBody(c, t) })
}

func (a *App) forwardsPageBody(c *ui.Context, t *ui.Theme) {
	list := a.forwards.List(a.currentID)
	pageHeader(c, t, "端口转发", "监听 127.0.0.1；关闭应用时全部停止。", func() {
		labeledButton(c, "refresh-cw", "刷新", "刷新列表", func() { a.invalidate() })
	})
	if len(list) == 0 {
		emptyState(c, t, "network", "没有活动的端口转发", "在 Pod 或 Service 的右键菜单或详情面板中创建端口转发。", "打开 Pods", func() {
			if rt, ok := a.findResource("pods"); ok {
				a.router.Push(a.resourcePath(rt))
			}
		})
		return
	}
	ui.Scroll(c.Key("forwards")).Fill().Children(func() {
		ui.Column(c).Gap(t.Space(4)).Children(func() {
			for _, f := range list {
				f := f
				card(c, t).Children(func() {
					ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
						iconEl(c, "network").TextColor(t.Accent)
						ui.Column(c).Gap(4).Grow(1).Children(func() {
							ui.Text(c, fmt.Sprintf("127.0.0.1:%d → %s:%d", f.LocalPort, f.Pod, f.RemotePort)).Font("monospace").Bold().Selectable()
							ui.Text(c, f.Namespace+" · "+f.Pod).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
						})
						statusBadge(c, t, f.State, map[string]string{"active": "success", "starting": "warning", "error": "danger", "stopped": "muted"}[f.State])
						iconButton(c, "copy", "复制地址", "复制", func() {
							mygo.Clipboard.WriteText(fmt.Sprintf("127.0.0.1:%d", f.LocalPort))
						})
						ui.Button(c, "停止").OnClick(func() {
							a.forwards.Stop(f.ID)
							a.invalidate()
						})
					})
				})
			}
		})
	})
}

func objectMap(row model.Row) map[string]any {
	if len(row.Object) == 0 {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(row.Object, &m)
	return m
}

func objectReplicas(row model.Row, def int32) int32 {
	obj := &unstructured.Unstructured{Object: objectMap(row)}
	if n, ok, _ := unstructured.NestedInt64(obj.Object, "spec", "replicas"); ok {
		return int32(n)
	}
	return def
}

func objectBool(row model.Row, fields ...string) bool {
	obj := &unstructured.Unstructured{Object: objectMap(row)}
	v, _, _ := unstructured.NestedBool(obj.Object, fields...)
	return v
}

func (a *App) objectRemotePort(row model.Row) int {
	obj := &unstructured.Unstructured{Object: objectMap(row)}
	var ports []any
	switch a.currentRT.Kind {
	case "Service":
		ports, _, _ = unstructured.NestedSlice(obj.Object, "spec", "ports")
	case "Pod", "Deployment", "StatefulSet", "DaemonSet":
		containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
		if a.currentRT.Kind == "Pod" {
			containers, _, _ = unstructured.NestedSlice(obj.Object, "spec", "containers")
		}
		if len(containers) > 0 {
			if c, ok := containers[0].(map[string]any); ok {
				ports, _, _ = unstructured.NestedSlice(c, "ports")
			}
		}
	}
	if len(ports) > 0 {
		if p, ok := ports[0].(map[string]any); ok {
			if v, ok := p["port"].(int64); ok {
				return int(v)
			}
			if v, ok := p["containerPort"].(int64); ok {
				return int(v)
			}
			if v, ok := p["targetPort"].(int64); ok {
				return int(v)
			}
		}
	}
	return 80
}
