package app

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) loadOverview(c *kube.Cluster) {
	if c == nil {
		c = a.manager.Cached(a.currentID)
	}
	if c == nil || c.Client == nil || c.Status().State != "ok" {
		return
	}
	a.overviewLoading = true
	a.overviewErr = ""
	gen := a.refreshGen
	a.refreshGen++
	listNS := a.namespace
	defaultNS := a.currentProfile().Namespace
	if defaultNS == "" {
		defaultNS = "default"
	}
	id := a.currentID
	a.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var data overviewData
		var firstErr error
		warning := ""
		data.Metrics = c.Metrics(ctx)
		nodes, err := c.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
		if err != nil {
			firstErr = err
		} else {
			data.NodesTotal = len(nodes.Items)
			for _, n := range nodes.Items {
				ready := false
				for _, cond := range n.Status.Conditions {
					if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
						ready = true
						break
					}
				}
				tone := "success"
				status := "Ready"
				if !ready {
					tone = "danger"
					status = "NotReady"
				} else if n.Spec.Unschedulable {
					tone = "warning"
					status = "SchedulingDisabled"
				}
				if ready {
					data.NodesReady++
				}
				data.Nodes = append(data.Nodes, model.Row{Name: n.Name, Status: status, Tone: tone, CreatedAt: n.CreationTimestamp.Time})
			}
			sort.SliceStable(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
		}
		pods, err := c.Client.CoreV1().Pods(listNS).List(ctx, metav1.ListOptions{})
		if err != nil && listNS == "" {
			pods, err = c.Client.CoreV1().Pods(defaultNS).List(ctx, metav1.ListOptions{})
			if err == nil {
				warning = "当前账号无权读取全部命名空间，工作负载统计仅显示 " + defaultNS
			}
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			for _, p := range pods.Items {
				switch p.Status.Phase {
				case corev1.PodRunning:
					data.PodsRunning++
				case corev1.PodPending:
					data.PodsPending++
				case corev1.PodFailed:
					data.PodsFailed++
				}
				tone := "success"
				status := string(p.Status.Phase)
				switch p.Status.Phase {
				case corev1.PodPending:
					tone = "warning"
				case corev1.PodFailed:
					tone = "danger"
				}
				data.Pods = append(data.Pods, model.Row{Name: p.Name, Namespace: p.Namespace, Status: status, Tone: tone, CreatedAt: p.CreationTimestamp.Time})
			}
		}
		deploys, err := c.Client.AppsV1().Deployments(listNS).List(ctx, metav1.ListOptions{})
		if err != nil && listNS == "" {
			deploys, err = c.Client.AppsV1().Deployments(defaultNS).List(ctx, metav1.ListOptions{})
			if err == nil && warning == "" {
				warning = "当前账号无权读取全部命名空间，工作负载统计仅显示 " + defaultNS
			}
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			for _, d := range deploys.Items {
				desired := int32(1)
				if d.Spec.Replicas != nil {
					desired = *d.Spec.Replicas
				}
				ready := d.Status.AvailableReplicas
				tone := "success"
				status := fmt.Sprintf("%d/%d", ready, desired)
				if ready < desired {
					tone = "warning"
				}
				data.DeploysTotal++
				if ready >= desired && desired > 0 {
					data.DeploysReady++
				}
				data.Deployments = append(data.Deployments, model.Row{Name: d.Name, Namespace: d.Namespace, Status: status, Tone: tone, CreatedAt: d.CreationTimestamp.Time})
			}
			sort.SliceStable(data.Deployments, func(i, j int) bool {
				if data.Deployments[i].Tone == data.Deployments[j].Tone {
					return data.Deployments[i].Name < data.Deployments[j].Name
				}
				return toneRank(data.Deployments[i].Tone) < toneRank(data.Deployments[j].Tone)
			})
		}
		eventsNS := listNS
		events, evErr := c.Events(ctx, eventsNS, 300)
		if evErr != nil && eventsNS == "" {
			events, evErr = c.Events(ctx, defaultNS, 300)
		}
		if evErr == nil {
			for _, e := range events {
				if e.Type == "Warning" {
					data.Warnings = append(data.Warnings, e)
					if len(data.Warnings) >= 12 {
						break
					}
				}
			}
		}
		if ns, err := c.Client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{}); err == nil {
			data.Namespaces = len(ns.Items)
		}
		if firstErr != nil {
			data.Error = kube.FriendlyError(firstErr).Error()
		} else if warning != "" {
			data.Error = warning
		}
		a.update(func() {
			if a.currentID != id || gen != a.refreshGen-1 {
				return
			}
			a.overview = data
			a.overviewLoading = false
			a.overviewErr = data.Error
			a.lastRefresh = time.Now()
			if data.Metrics.Available {
				a.metricSamples = append(a.metricSamples, metricSample{At: time.Now(), CPU: data.Metrics.CPUUsage, Mem: data.Metrics.MemoryUsage})
				if len(a.metricSamples) > 32 {
					a.metricSamples = a.metricSamples[len(a.metricSamples)-32:]
				}
			}
			a.invalidate()
		})
	}()
}

func toneRank(tone string) int {
	switch tone {
	case "danger":
		return 0
	case "warning":
		return 1
	case "success":
		return 2
	default:
		return 3
	}
}

func (a *App) overviewPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.overviewPageBody(c, t) })
}

func (a *App) overviewPageBody(c *ui.Context, t *ui.Theme) {
	profile := a.currentProfile()
	subtitle := a.clusterSummaryText()
	if a.namespace == "" {
		subtitle += " · 全部命名空间"
	} else {
		subtitle += " · 命名空间 " + a.namespace
	}
	if profile.Server != "" {
		subtitle += " · " + profile.Server
	}
	pageHeader(c, t, "概览", subtitle, func() {
		labeledButton(c, "refresh-cw", "刷新", "刷新概览", func() { a.loadOverview(nil) })
		labeledButton(c, "plus", "创建资源", "从 YAML 创建", func() { a.router.Push("/create") })
	})
	if a.overviewErr != "" && a.overview.NodesTotal == 0 && a.overview.Metrics.Nodes == 0 {
		errorBlock(c, t, fmt.Errorf("%s", a.overviewErr), "", func() { a.loadOverview(nil) })
		return
	}
	if a.overviewErr != "" && a.overview.NodesTotal > 0 {
		inlineWarning(c, t, a.overviewErr)
	}
	ui.Scroll(c.Key("overview-scroll")).Fill().Children(func() {
		ui.Column(c).Gap(t.Space(6)).Children(func() {
			if a.overviewLoading && a.overview.NodesTotal == 0 {
				spinnerRow(c, "读取集群状态…")
			}
			ui.Row(c).Gap(t.Space(4)).AlignItems(ui.Stretch).Children(func() {
				statCard(c, t, "server", "连接状态", stateLabel(a.clusterStatus()), a.clusterStatusDetail(), t.Accent)
				statCard(c, t, "boxes", "工作负载", fmt.Sprintf("%d 个 Pod", a.overview.PodsRunning+a.overview.PodsPending+a.overview.PodsFailed), fmt.Sprintf("%d 运行 · %d 等待 · %d 失败", a.overview.PodsRunning, a.overview.PodsPending, a.overview.PodsFailed), t.Success)
				statCard(c, t, "layers", "Deployments", fmt.Sprintf("%d / %d 就绪", a.overview.DeploysReady, a.overview.DeploysTotal), fmt.Sprintf("%d 个 Namespace", a.overview.Namespaces), t.Accent)
				statCard(c, t, "server", "节点", fmt.Sprintf("%d / %d Ready", a.overview.NodesReady, a.overview.NodesTotal), "集群节点状态", t.Warning)
			})

			ui.Row(c).Gap(t.Space(4)).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Grow(1).Gap(t.Space(4)).Children(func() {
					usageCard(c, t, "CPU 使用率", a.overview.Metrics.CPUUsage, a.overview.Metrics.CPUCapacity, formatCPU)
					usageCard(c, t, "内存使用率", a.overview.Metrics.MemoryUsage, a.overview.Metrics.MemoryCapacity, formatBytes)
					if !a.overview.Metrics.Available && a.overview.Metrics.Message != "" {
						ui.Text(c, "metrics-server: "+a.overview.Metrics.Message).FontSize(t.FontSize-1).TextColor(t.TextMuted).Padding(t.Space(1), 0)
					}
					a.usageChart(c, t)
				})
				ui.Column(c).Grow(1).Children(func() {
					a.healthCard(c, t)
				})
			})

			ui.Row(c).Gap(t.Space(4)).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Grow(1).Children(func() { a.nodeCard(c, t) })
				ui.Column(c).Grow(1).Children(func() { a.warningCard(c, t) })
			})
		})
	})
}

func (a *App) clusterStatus() string {
	if cl := a.clusterInfo(a.currentID); cl != nil {
		return cl.Status.State
	}
	return "unknown"
}

func (a *App) clusterStatusDetail() string {
	if cl := a.clusterInfo(a.currentID); cl != nil {
		if cl.Status.Version != "" {
			return fmt.Sprintf("%s · %dms", cl.Status.Version, cl.Status.LatencyMS)
		}
	}
	return "等待连接"
}

func statCard(c *ui.Context, t *ui.Theme, iconName, label, value, sub string, color ui.Color) {
	card(c, t).Grow(1).Children(func() {
		ui.Column(c).Gap(t.Space(2)).Children(func() {
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				iconEl(c, iconName).TextColor(color)
				ui.Text(c, label).TextColor(t.TextMuted)
			})
			ui.Text(c, value).FontSize(22).Bold()
			ui.Text(c, sub).FontSize(t.FontSize - 1).TextColor(t.TextMuted).MaxLines(1)
		})
	})
}

func usageCard(c *ui.Context, t *ui.Theme, label string, used, total int64, format func(int64) string) {
	card(c, t).Children(func() {
		ui.Row(c).Children(func() {
			ui.Text(c, label).Bold()
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%s / %s", format(used), format(total))).Font("monospace").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
		})
		ui.Meter(c, float64(percent(used, total)), 0, 100, &ui.MeterLevels{Warning: 75, Critical: 90}).Label(label).Margin(t.Space(2), 0, 0, 0)
	})
}

func (a *App) usageChart(c *ui.Context, t *ui.Theme) {
	if len(a.metricSamples) < 2 {
		ui.Text(c, "指标趋势将在采集到更多样本后显示").FontSize(t.FontSize-1).TextColor(t.TextMuted).Padding(t.Space(2), 0)
		return
	}
	samples := a.metricSamples
	from := samples[0].At
	to := samples[len(samples)-1].At
	if to.Sub(from) < time.Second {
		to = from.Add(time.Second)
	}
	x := chart.NewTime(from, to)
	maxCPU := float64(1)
	for _, s := range samples {
		if v := float64(s.CPU); v > maxCPU {
			maxCPU = v
		}
	}
	y := chart.NewLinear(0, maxCPU).Nice(3)
	y.Format = func(v float64) string { return formatCPU(int64(v)) }
	card(c, t).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Children(func() {
			ui.Text(c, "CPU 趋势").Bold()
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("最近 %d 个样本", len(samples))).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
		})
		chart.Plot(c, chart.Axes{Left: y.Ticks(3), Bottom: x.Ticks(4)}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range y.Ticks(3) {
					yy := chart.Y(r, tick.At)
					p.Line(r.X, yy, r.X+r.W, yy, 1, t.Border.Alpha(0.55))
				}
				prevX, prevY := float32(0), float32(0)
				for i, s := range samples {
					px := chart.X(r, x.At(s.At))
					py := chart.Y(r, y.At(float64(s.CPU)))
					if i > 0 {
						p.Line(prevX, prevY, px, py, 2, t.Accent)
					}
					prevX, prevY = px, py
				}
			})
		}).Height(120).Gap(t.Space(2)).Label("CPU 趋势")
	})
}

func (a *App) healthCard(c *ui.Context, t *ui.Theme) {
	card(c, t).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Children(func() {
			ui.Text(c, "工作负载健康").Bold()
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d 个 Deployment", a.overview.DeploysTotal)).FontSize(t.FontSize - 1).TextColor(t.TextMuted)
		})
		if len(a.overview.Deployments) == 0 {
			ui.Text(c, "没有 Deployment").TextColor(t.TextMuted).Padding(t.Space(2), 0)
			return
		}
		count := 0
		for _, d := range a.overview.Deployments {
			if count >= 7 {
				break
			}
			if d.Tone == "success" {
				continue
			}
			count++
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				statusBadge(c, t, d.Status, d.Tone)
				ui.Text(c, d.Name).Font("monospace").SingleLine().Grow(1)
				ui.Text(c, d.Namespace).TextColor(t.TextMuted).FontSize(t.FontSize - 2)
			})
		}
		if count == 0 {
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				iconEl(c, "check").TextColor(t.Success)
				ui.Text(c, "所有 Deployment 均处于就绪状态").TextColor(t.TextMuted)
			})
		}
		ui.Spacer(c)
	})
}

func (a *App) nodeCard(c *ui.Context, t *ui.Theme) {
	card(c, t).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Children(func() {
			ui.Text(c, "节点").Bold()
			ui.Spacer(c)
			ui.Button(c, "查看全部").OnClick(func() { a.router.Push(a.resourcePath(a.filterResource("nodes"))) })
		})
		if len(a.overview.Nodes) == 0 {
			ui.Text(c, "没有节点数据").TextColor(t.TextMuted).Padding(t.Space(2), 0)
			return
		}
		for i, n := range a.overview.Nodes {
			if i >= 6 {
				break
			}
			ui.Row(c).Gap(t.Space(2)).AlignItems(ui.Center).Children(func() {
				statusBadge(c, t, n.Status, n.Tone)
				ui.Text(c, n.Name).Font("monospace").SingleLine().Grow(1)
			})
		}
	})
}

func (a *App) warningCard(c *ui.Context, t *ui.Theme) {
	card(c, t).Gap(t.Space(2)).Children(func() {
		ui.Row(c).Children(func() {
			ui.Text(c, "最近 Warning 事件").Bold()
			ui.Spacer(c)
			ui.Button(c, "查看事件").OnClick(func() { a.router.Push("/events") })
		})
		if len(a.overview.Warnings) == 0 {
			ui.Row(c).Gap(t.Space(2)).Children(func() {
				iconEl(c, "check").TextColor(t.Success)
				ui.Text(c, "没有 Warning 事件").TextColor(t.TextMuted)
			})
			return
		}
		for i, e := range a.overview.Warnings {
			if i >= 6 {
				break
			}
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				iconEl(c, "triangle-alert").TextColor(t.Warning).FontSize(t.FontSize)
				ui.Column(c).Gap(4).Grow(1).Children(func() {
					ui.Text(c, e.Reason).Bold().SingleLine()
					ui.Text(c, e.Message).TextColor(t.TextMuted).FontSize(t.FontSize - 1).MaxLines(2)
				})
				ui.Text(c, formatAge(e.LastSeen)).FontSize(t.FontSize - 2).TextColor(t.TextMuted)
			})
		}
	})
}
