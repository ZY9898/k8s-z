package app

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) loadList(appendRows bool) {
	if a.currentRT.Resource == "" {
		return
	}
	if a.demo {
		a.loading = false
		a.loadingMore = false
		a.list = demoList(a.currentRT)
		a.allRows = a.list.Rows
		a.continueToken = ""
		a.lastRefresh = time.Now()
		a.listErr = nil
		a.podMetricsWarning = ""
		a.rebuildRows()
		a.invalidate()
		return
	}
	c := a.manager.Cached(a.currentID)
	if c == nil || c.Status().State != "ok" {
		a.listErr = fmt.Errorf("集群尚未连接")
		a.invalidate()
		return
	}
	rt := a.currentRT
	id := a.currentID
	gen := a.refreshGen
	a.refreshGen++
	if appendRows {
		a.loadingMore = true
	} else {
		a.loading = true
	}
	opts := ListOptionsFor(a.namespace, a.labelFilter, a.continueTokenIf(appendRows))
	a.listErr = nil
	a.listErrDetail = ""
	a.invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := c.List(ctx, rt, opts)
		podWarn := ""
		if err == nil && rt.Kind == "Pod" && len(res.Rows) > 0 {
			ns := ""
			if !opts.AllNamespaces {
				ns = opts.Namespace
			}
			usages, merr := c.PodUsages(ctx, ns)
			res = withPodUsageColumns(res)
			mergePodUsages(res, usages)
			if merr != nil {
				podWarn = "metrics-server 不可用，Pod CPU/内存显示为 —"
			}
		}
		a.update(func() {
			if a.currentID != id || gen != a.refreshGen-1 {
				return
			}
			a.loading = false
			a.loadingMore = false
			if err != nil {
				a.listErr = kube.FriendlyError(err)
				a.listErrDetail = kube.ErrorDetail(a.listErr)
				a.invalidate()
				return
			}
			a.list = res
			a.podMetricsWarning = podWarn
			if appendRows {
				a.allRows = append(a.allRows, res.Rows...)
			} else {
				a.allRows = res.Rows
			}
			a.continueToken = res.Continue
			a.totalLoaded = len(a.allRows)
			a.lastRefresh = time.Now()
			if res.Warning != "" {
				a.resourceWarn = res.Warning
			}
			a.rebuildRows()
			a.invalidate()
		})
	}()
}

func ListOptionsFor(namespace, labels, continueToken string) kube.ListOptions {
	return kube.ListOptions{
		Namespace:     namespace,
		AllNamespaces: namespace == "",
		LabelSelector: strings.TrimSpace(labels),
		Limit:         500,
		Continue:      continueToken,
	}
}

func (a *App) continueTokenIf(appendRows bool) string {
	if appendRows {
		return a.continueToken
	}
	return ""
}

func (a *App) loadMore() {
	if a.loading || a.loadingMore || a.continueToken == "" {
		return
	}
	a.loadList(true)
}

func (a *App) tableKey(rt model.ResourceType) string {
	return rt.Group + "/" + rt.Version + "/" + rt.Resource
}

func (a *App) getTableState(rt model.ResourceType) *tableUI {
	key := a.tableKey(rt)
	ts := a.tableStates[key]
	if ts == nil {
		ts = &tableUI{selected: -1}
		ts.list.Selected = &ts.selected
		ts.list.Sort = &ts.sort
		ts.list.RowHeight = 38
		ts.list.RoundRows = true
		ts.list.CellMenu = func(m *ui.Menu, row, col int) { a.cellMenu(m, row) }
		ts.list.EndReached = func(last int) { a.loadMore() }
		a.tableStates[key] = ts
	}
	return ts
}

func (a *App) rebuildRows() {
	if a.list == nil {
		a.rows = nil
		return
	}
	q := strings.ToLower(strings.TrimSpace(a.filter))
	status := a.statusFilter
	out := make([]model.Row, 0, len(a.allRows))
	for _, row := range a.allRows {
		if status == "正常" && row.Tone != "success" {
			continue
		}
		if status == "警告" && row.Tone != "warning" {
			continue
		}
		if status == "异常" && row.Tone != "danger" {
			continue
		}
		if q != "" {
			hay := strings.ToLower(row.Name + " " + row.Namespace + " " + row.Status + " " + strings.Join(row.Cells, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, row)
	}
	ts := a.getTableState(a.currentRT)
	if ts.sort.Column != "" {
		idx := a.columnIndex(ts.sort.Column)
		sort.SliceStable(out, func(i, j int) bool {
			less := a.lessRow(out[i], out[j], idx, ts.sort.Column)
			if ts.sort.Descending {
				return !less
			}
			return less
		})
	} else {
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Name == out[j].Name {
				return out[i].Namespace < out[j].Namespace
			}
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
	}
	a.rows = out
}

func (a *App) columnIndex(id string) int {
	if a.list == nil {
		return -1
	}
	for i, col := range a.list.Columns {
		if col.ID == id {
			return i
		}
	}
	return -1
}

func (a *App) lessRow(a1, a2 model.Row, idx int, colID string) bool {
	if colID == "cpu" {
		return a1.CPU < a2.CPU
	}
	if colID == "memory" {
		return a1.Memory < a2.Memory
	}
	if idx < 0 {
		if colID == "age" {
			return a1.CreatedAt.Before(a2.CreatedAt)
		}
		return strings.ToLower(a1.Name) < strings.ToLower(a2.Name)
	}
	col := a.list.Columns[idx]
	switch col.Kind {
	case "age":
		return a1.CreatedAt.Before(a2.CreatedAt)
	case "name":
		return strings.ToLower(a1.Name) < strings.ToLower(a2.Name)
	case "namespace":
		return a1.Namespace < a2.Namespace
	}
	v1, v2 := "", ""
	if idx < len(a1.Cells) {
		v1 = a1.Cells[idx]
	}
	if idx < len(a2.Cells) {
		v2 = a2.Cells[idx]
	}
	if n1, err := strconv.ParseFloat(v1, 64); err == nil {
		if n2, err := strconv.ParseFloat(v2, 64); err == nil {
			return n1 < n2
		}
	}
	return strings.ToLower(v1) < strings.ToLower(v2)
}

func (a *App) resourcePage(c *ui.Context, t *ui.Theme, r *ui.Route) {
	pageBody(c, t, func() { a.resourcePageBody(c, t, r) })
}

func (a *App) resourcePageBody(c *ui.Context, t *ui.Theme, r *ui.Route) {
	group := r.Param("group")
	if group == "_" {
		group = ""
	}
	rt, ok := a.resolveResource(group, r.Param("version"), r.Param("resource"))
	if !ok {
		errorBlock(c, t, fmt.Errorf("资源类型不可用或集群尚未加载完成"), "如果是 CRD，请稍候或刷新 Discovery。", func() { a.loadResources(a.manager.Cached(a.currentID)) })
		return
	}
	a.currentRT = rt
	pageHeader(c, t, resourceTitle(rt), a.listSubtitle(), func() {
		if canCreateResource(rt) {
			primaryButton(c, "plus", "创建资源", func() { a.openCreate(rt) })
		}
		labeledButton(c, "refresh-cw", "刷新", "刷新列表", func() { a.loadList(false) })
		ui.MenuButton(c, "更多", func(m *ui.Menu) {
			if m.Item("显示扩展列").Checked(a.settings.ShowAllColumns).Chosen() {
				a.settings.ShowAllColumns = !a.settings.ShowAllColumns
				a.saveSettings()
			}
			if m.Item("仅显示异常").Checked(a.statusFilter == "异常").Chosen() {
				if a.statusFilter == "异常" {
					a.statusFilter = "全部"
				} else {
					a.statusFilter = "异常"
				}
				a.rebuildRows()
			}
			m.Separator()
			if m.Item("API 资源").Chosen() {
				a.router.Push("/api-resources")
			}
		})
	})

	toolbarCard(c, t).Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if ui.SearchField(c, &a.filter).Placeholder("按名称、状态或标签过滤").Label("过滤资源").Width(200).Changed() {
				a.rebuildRows()
			}
			if ui.TextInput(c, &a.labelFilter).Placeholder("app=nginx").Label("标签选择器").Width(120).Submitted() {
				a.loadList(false)
			}
			if ui.Button(c, "应用标签").Clicked() {
				a.loadList(false)
			}
			opts := []string{"全部", "正常", "警告", "异常"}
			if ui.Select(c, &a.statusFilter, opts).Label("状态").Width(96).Changed() {
				a.rebuildRows()
			}
			ui.Spacer(c)
			if a.loading || a.loadingMore {
				ui.Spinner(c)
			}
		})
	})
	if a.resourceWarn != "" {
		inlineWarning(c, t, a.resourceWarn)
	}
	if a.currentRT.Kind == "Pod" && a.podMetricsWarning != "" {
		inlineWarning(c, t, a.podMetricsWarning)
	}
	if a.listErr != nil {
		inlineError(c, t, a.listErr, a.listErrDetail, func() { a.loadList(false) })
	}
	if a.listErr != nil && len(a.rows) == 0 {
		return
	}
	if a.loading && len(a.rows) == 0 {
		spinnerRow(c, "读取 "+resourceTitle(rt)+"…")
		return
	}
	if len(a.rows) == 0 && a.listErr == nil {
		action := "创建资源"
		var fn func()
		if canCreateResource(rt) {
			fn = func() { a.openCreate(rt) }
		} else {
			action = ""
		}
		emptyState(c, t, "box", "没有 "+resourceTitle(rt), emptyDescription(rt, a.namespace), action, fn)
		return
	}
	ts := a.getTableState(rt)
	ts.list.Key = func(i int) any {
		if i < 0 || i >= len(a.rows) {
			return i
		}
		return a.rows[i].UID
	}
	ts.list.Label = func(i int) string {
		if i < 0 || i >= len(a.rows) {
			return ""
		}
		return a.rows[i].Name
	}
	if a.hasSelection {
		ts.selected = -1
		for i, row := range a.rows {
			if row.UID == a.selectedRow.UID {
				ts.selected = i
				break
			}
		}
	} else {
		ts.selected = -1
	}

	cols, indexes := a.tableColumns()
	if len(cols) == 0 {
		errorBlock(c, t, fmt.Errorf("服务端没有返回列定义"), "", func() { a.loadList(false) })
		return
	}
	dataCard(c, t).Grow(1).Gap(t.Space(4)).Children(func() {
		table := ui.Table(c, &ts.list, cols, len(a.rows), func(rowIndex, colIndex int) {
			if rowIndex < 0 || rowIndex >= len(a.rows) || colIndex < 0 || colIndex >= len(indexes) {
				return
			}
			a.tableCell(c, t, a.rows[rowIndex], indexes[colIndex])
		})
		table.Grow(1).ScrollbarAxes(true, true)
		if table.Changed() {
			key := a.tableKey(rt)
			if !reflect.DeepEqual(a.settings.TableLayouts[key], ts.list.Columns) {
				a.settings.TableLayouts[key] = ts.list.Columns
				a.saveSettings()
			}
		}
		if ts.sort != ts.appliedSort {
			ts.appliedSort = ts.sort
			a.rebuildRows()
			a.invalidate()
		}
		if ts.selected >= 0 && ts.selected < len(a.rows) {
			chosen := a.rows[ts.selected]
			if chosen.UID != a.selectedRow.UID || !a.hasSelection {
				a.selectRow(chosen)
			}
		} else if a.hasSelection && ts.selected < 0 {
			a.clearDetail()
		}
		if table.Submitted() {
			if ts.selected >= 0 && ts.selected < len(a.rows) {
				a.selectRow(a.rows[ts.selected])
			}
		}

		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			muted(c, t, fmt.Sprintf("已加载 %d 条", len(a.rows)))
			if a.continueToken != "" {
				ui.Button(c, "加载更多").OnClick(func() { a.loadMore() })
			} else {
				muted(c, t, "· 已显示全部")
			}
			ui.Spacer(c)
			if a.list != nil && a.list.ResourceVersion != "" {
				badgeText(c, t, "rv "+a.list.ResourceVersion)
			}
		})
	})
}

func (a *App) listSubtitle() string {
	parts := []string{}
	if a.namespace == "" {
		parts = append(parts, "全部命名空间")
	} else {
		parts = append(parts, "命名空间 "+a.namespace)
	}
	if a.currentRT.Namespaced == false {
		parts = []string{"集群级资源"}
	}
	if a.filter != "" {
		parts = append(parts, "过滤: "+a.filter)
	}
	return strings.Join(parts, " · ")
}

func (a *App) tableColumns() ([]ui.TableColumn, []int) {
	if a.list == nil {
		return nil, nil
	}
	cols := make([]ui.TableColumn, 0, len(a.list.Columns))
	idx := make([]int, 0, len(a.list.Columns))
	for i, col := range a.list.Columns {
		if !a.settings.ShowAllColumns && col.Priority > 0 {
			continue
		}
		align := ui.Start
		switch col.Align {
		case "center":
			align = ui.Center
		case "end":
			align = ui.End
		}
		width := col.Width
		switch col.Kind {
		case "name":
			width = 220
		case "namespace":
			width = 110
		case "ready":
			width = 80
		case "status":
			width = 110
		case "age":
			width = 65
		default:
			switch col.ID {
			case "restarts":
				width = 82
			default:
				if width > 125 {
					width = 125
				}
			}
		}
		if a.currentRT.Kind == "Pod" {
			switch col.ID {
			case "name":
				width = 176
			case "namespace":
				width = 96
			case "ready":
				width = 56
			case "status":
				width = 120
			case "cpu":
				width = 72
			case "memory":
				width = 88
			case "restarts":
				width = 80
			case "age":
				width = 56
			}
		}
		if width <= 0 {
			width = 120
		}
		title := col.Title
		if a.currentRT.Kind == "Pod" && col.ID == "namespace" {
			title = "命名空间"
		}
		cols = append(cols, ui.TableColumn{
			Title:    title,
			ID:       col.ID,
			Width:    width,
			Align:    align,
			Sortable: col.Sortable,
			MinWidth: 70,
		})
		idx = append(idx, i)
	}
	return cols, idx
}

func (a *App) tableCell(c *ui.Context, t *ui.Theme, row model.Row, colIndex int) {
	col := a.list.Columns[colIndex]
	cell := ""
	if colIndex < len(row.Cells) {
		cell = row.Cells[colIndex]
	}
	switch col.Kind {
	case "name":
		name, family := resourceIcon(a.currentRT.Kind, a.currentRT.Resource)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			iconEl(c, name).TextColor(resourceColor(t, family)).FontSize(t.FontSize + 1)
			ui.Text(c, row.Name).Font("monospace").FontSize(t.FontSize - 1).SingleLine()
		})
	case "namespace":
		if row.Namespace == "" {
			ui.Text(c, "—").TextColor(t.TextMuted)
		} else {
			ui.Text(c, row.Namespace).TextColor(t.TextMuted).SingleLine()
		}
	case "status":
		if strings.EqualFold(col.Title, "Ready") {
			statusBadge(c, t, cell, row.Tone)
		} else if row.Status != "" {
			statusBadge(c, t, row.Status, row.Tone)
		} else {
			statusBadge(c, t, cell, row.Tone)
		}
	case "age":
		ui.Text(c, formatAge(row.CreatedAt)).Font("monospace").FontSize(t.FontSize - 1).TextColor(t.TextMuted)
	default:
		switch col.ID {
		case "cpu", "memory":
			if !row.HasUsage {
				ui.Text(c, "—").TextColor(t.TextMuted)
			} else if col.ID == "cpu" {
				ui.Text(c, formatCPU(row.CPU)).Font("monospace").FontSize(t.FontSize - 1).TextAlign(ui.End).FillWidth()
			} else {
				ui.Text(c, formatBytes(row.Memory)).Font("monospace").FontSize(t.FontSize - 1).TextAlign(ui.End).FillWidth()
			}
		default:
			if cell == "" {
				ui.Text(c, "—").TextColor(t.TextMuted)
			} else {
				ui.Text(c, cell).SingleLine()
			}
		}
	}
}

func (a *App) cellMenu(m *ui.Menu, rowIndex int) {
	if rowIndex < 0 || rowIndex >= len(a.rows) {
		return
	}
	row := a.rows[rowIndex]
	if m.Item("查看详情").Chosen() {
		a.selectRow(row)
	}
	if m.Item("编辑 YAML").Chosen() {
		a.selectRow(row)
		a.detailTab = 1
	}
	m.Separator()
	kind := a.currentRT.Kind
	if kind == "Pod" {
		if m.Item("查看日志").Chosen() {
			a.selectRow(row)
			a.startLogsFor(row)
		}
		if m.Item("打开终端").Chosen() {
			a.selectRow(row)
			a.startExecFor(row)
		}
		if m.Item("端口转发").Chosen() {
			a.openPortForward(row)
		}
		if m.Item("驱逐 Pod").Chosen() {
			a.askConfirm("驱逐 Pod？", row.Name+" 会被 API Server 的 Eviction API 终止，受 PDB 约束。", func() { a.doEvict(row) })
		}
		m.Separator()
	}
	if kind == "Service" {
		if m.Item("端口转发…").Chosen() {
			a.openPortForward(row)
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
		if m.Item("触发一次").Chosen() {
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
	if m.Item("复制名称").Chosen() {
		mygo.Clipboard.WriteText(row.Name)
	}
	if m.Item("删除").Danger().Chosen() {
		a.openDelete(row)
	}
}

func withPodUsageColumns(res *model.ResourceList) *model.ResourceList {
	if res == nil {
		return res
	}
	for _, c := range res.Columns {
		if c.ID == "cpu" || c.ID == "memory" {
			return res
		}
	}
	insertAt := len(res.Columns)
	for i, c := range res.Columns {
		if c.ID == "restarts" || c.ID == "age" {
			insertAt = i
			break
		}
	}
	added := []model.Column{
		{ID: "cpu", Title: "CPU", Width: 90, Sortable: true, Align: "end"},
		{ID: "memory", Title: "内存", Width: 100, Sortable: true, Align: "end"},
	}
	cols := make([]model.Column, 0, len(res.Columns)+len(added))
	cols = append(cols, res.Columns[:insertAt]...)
	cols = append(cols, added...)
	cols = append(cols, res.Columns[insertAt:]...)
	res.Columns = cols
	for i := range res.Rows {
		old := res.Rows[i].Cells
		for len(old) < insertAt {
			old = append(old, "")
		}
		cells := make([]string, 0, len(old)+2)
		cells = append(cells, old[:insertAt]...)
		cells = append(cells, "", "")
		cells = append(cells, old[insertAt:]...)
		res.Rows[i].Cells = cells
	}
	return res
}

func mergePodUsages(res *model.ResourceList, usages map[string]model.PodUsage) {
	if res == nil {
		return
	}
	for i := range res.Rows {
		row := &res.Rows[i]
		if u, ok := usages[row.Namespace+"/"+row.Name]; ok {
			row.CPU = u.CPU
			row.Memory = u.Memory
			row.HasUsage = true
		}
	}
}

func canCreateResource(rt model.ResourceType) bool {
	switch rt.Kind {
	case "Node", "Event", "EndpointSlice", "CustomResourceDefinition":
		return false
	}
	return true
}

func emptyDescription(rt model.ResourceType, namespace string) string {
	if rt.Namespaced {
		if namespace == "" {
			return "当前视图中没有 " + rt.Kind + "。可以切换命名空间，或从 YAML 创建一个。"
		}
		return "命名空间 " + namespace + " 中没有 " + rt.Kind + "。"
	}
	return "集群中没有 " + rt.Kind + "，或当前账号没有查看权限。"
}

func inlineWarning(c *ui.Context, t *ui.Theme, text string) {
	ui.Row(c).Gap(t.Space(2)).Padding(t.Space(2)).Radius(t.Radius).Background(t.Warning.Alpha(0.1)).Border(1, t.Warning.Alpha(0.3)).Children(func() {
		iconEl(c, "triangle-alert").TextColor(t.Warning)
		ui.Text(c, text).FontSize(t.FontSize - 1).TextColor(t.Warning).Grow(1).MaxLines(2)
	})
}

func inlineError(c *ui.Context, t *ui.Theme, err error, detail string, retry func()) {
	ui.Row(c).Gap(t.Space(2)).Padding(t.Space(2)).Radius(t.Radius).Background(t.Danger.Alpha(0.1)).Border(1, t.Danger.Alpha(0.3)).Children(func() {
		iconEl(c, "triangle-alert").TextColor(t.Danger)
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			ui.Text(c, errorText(err)).TextColor(t.Danger).FontSize(t.FontSize - 1)
			if detail != "" {
				ui.Text(c, detail).TextColor(t.TextMuted).FontSize(t.FontSize - 2).MaxLines(2).Selectable()
			}
		})
		if retry != nil {
			ui.Button(c, "重试").OnClick(retry)
		}
	})
}
