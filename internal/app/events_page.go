package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) loadEvents() {
	c := a.manager.Cached(a.currentID)
	if c == nil || c.Client == nil || c.Status().State != "ok" {
		return
	}
	a.eventsLoading = true
	a.eventsErr = ""
	a.eventsWarning = ""
	ns := a.namespace
	id := a.currentID
	gen := a.eventsGen
	a.eventsGen++
	defaultNS := a.currentProfile().Namespace
	if defaultNS == "" {
		defaultNS = "default"
	}
	a.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		events, err := c.Events(ctx, ns, 600)
		warning := ""
		if err != nil && ns == "" {
			events, err = c.Events(ctx, defaultNS, 600)
			if err == nil {
				warning = "当前账号无权读取全部命名空间，已显示 " + defaultNS + " 的事件"
			}
		}
		a.update(func() {
			if a.currentID != id || gen != a.eventsGen-1 {
				return
			}
			a.eventsLoading = false
			a.eventsWarning = warning
			if err != nil {
				a.eventsErr = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			a.allEventRows = nil
			for _, e := range events {
				tone := "info"
				if e.Type == "Warning" {
					tone = "warning"
				}
				obj := e.Kind + "/" + e.Name
				if e.Namespace != "" {
					obj = e.Namespace + " · " + obj
				}
				count := ""
				if e.Count > 1 {
					count = fmt.Sprint(e.Count)
				}
				a.allEventRows = append(a.allEventRows, model.Row{
					UID:       e.Namespace + "/" + e.Name + "/" + e.Reason + "/" + fmt.Sprint(e.LastSeen.UnixNano()),
					Name:      e.Reason,
					Namespace: e.Namespace,
					CreatedAt: e.LastSeen,
					Status:    e.Type,
					Tone:      tone,
					Cells:     []string{e.Type, e.Reason, obj, e.Message, count, formatAge(e.LastSeen)},
				})
			}
			a.lastRefresh = time.Now()
			a.rebuildEvents()
			a.invalidate()
		})
	}()
}

func (a *App) rebuildEvents() {
	q := strings.ToLower(strings.TrimSpace(a.eventFilter))
	out := make([]model.Row, 0, len(a.allEventRows))
	for _, row := range a.allEventRows {
		if a.eventType == "Warning" && row.Status != "Warning" {
			continue
		}
		if a.eventType == "Normal" && row.Status != "Normal" {
			continue
		}
		if q != "" {
			hay := strings.ToLower(strings.Join(row.Cells, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, row)
	}
	a.eventRows = out
}

func (a *App) eventsPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.eventsPageBody(c, t) })
}

func (a *App) eventsPageBody(c *ui.Context, t *ui.Theme) {
	subtitle := "集群范围的事件流，按最近发生时间排序。"
	if a.namespace != "" {
		subtitle = "命名空间 " + a.namespace + " 的事件，按最近发生时间排序。"
	}
	pageHeader(c, t, "事件", subtitle, func() {
		labeledButton(c, "refresh-cw", "刷新", "重新读取事件", func() { a.loadEvents() })
	})
	toolbarCard(c, t).Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if ui.SearchField(c, &a.eventFilter).Placeholder("过滤原因、对象或消息").Label("过滤事件").Width(336).Changed() {
				a.rebuildEvents()
			}
			opts := []string{"全部", "Warning", "Normal"}
			if ui.Select(c, &a.eventType, opts).Label("类型").Width(128).Changed() {
				a.rebuildEvents()
			}
			ui.Spacer(c)
			if a.eventsLoading {
				ui.Spinner(c)
			}
			if !a.lastRefresh.IsZero() {
				muted(c, t, "更新于 "+formatAge(a.lastRefresh)+"前")
			}
		})
	})
	if a.eventsWarning != "" {
		inlineWarning(c, t, a.eventsWarning)
	}
	if a.eventsErr != "" {
		inlineError(c, t, fmt.Errorf("%s", a.eventsErr), "", func() { a.loadEvents() })
	}
	if a.eventsLoading && len(a.eventRows) == 0 {
		spinnerRow(c, "读取事件…")
		return
	}
	if len(a.eventRows) == 0 {
		emptyState(c, t, "check", "没有事件", "当前过滤条件下没有事件。Kubernetes 事件只保留一段时间。", "", nil)
		return
	}
	if a.eventTable == nil {
		a.eventTable = &tableUI{selected: -1}
		a.eventTable.list.RowHeight = 48
		a.eventTable.list.RoundRows = true
	}
	cols := []ui.TableColumn{
		{Title: "类型", ID: "type", Width: 90, Fixed: true},
		{Title: "原因", ID: "reason", Width: 180},
		{Title: "对象", ID: "object", Width: 240},
		{Title: "消息", ID: "message", Width: 0},
		{Title: "次数", ID: "count", Width: 60, Align: ui.End},
		{Title: "最近", ID: "age", Width: 90, Align: ui.End},
	}
	rows := a.eventRows
	dataCard(c, t).Grow(1).Gap(t.Space(4)).Children(func() {
		ui.Table(c, &a.eventTable.list, cols, len(rows), func(rowIndex, colIndex int) {
			if rowIndex < 0 || rowIndex >= len(rows) {
				return
			}
			row := rows[rowIndex]
			switch colIndex {
			case 0:
				statusBadge(c, t, row.Status, row.Tone)
			case 1:
				ui.Text(c, row.Cells[1]).Bold().SingleLine()
			case 2:
				ui.Text(c, row.Cells[2]).Font("monospace").FontSize(t.FontSize - 1).SingleLine()
			case 3:
				ui.Text(c, row.Cells[3]).FontSize(t.FontSize - 1).MaxLines(2).Selectable()
			case 4:
				ui.Text(c, row.Cells[4]).Font("monospace").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			case 5:
				ui.Text(c, formatAge(row.CreatedAt)).Font("monospace").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
			}
		}).Grow(1)
		ui.Row(c).Children(func() {
			muted(c, t, fmt.Sprintf("显示 %d 条事件", len(rows)))
		})
	})
}
