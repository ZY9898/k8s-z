package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) openPalette() {
	a.commandAll = a.buildCommands()
	a.commandQuery = ""
	a.commandItems = a.commandAll
	a.paletteSel = 0
	if a.paletteList.Selected == nil {
		a.paletteList.Selected = &a.paletteSel
	}
	a.paletteList.RowHeight = 42
	a.paletteList.RoundRows = true
	a.commandOpen = true
	a.invalidate()
}

func (a *App) buildCommands() []commandItem {
	var out []commandItem
	add := func(label, hint, icon string, action func()) {
		out = append(out, commandItem{Label: label, Hint: hint, Icon: icon, Action: action})
	}
	add("概览", "集群健康与最近事件", "layout-dashboard", func() { a.router.Push("/overview") })
	add("事件", "集群事件流", "activity", func() { a.router.Push("/events") })
	add("端口转发", "查看活动转发", "network", func() { a.router.Push("/forwards") })
	add("API 资源", "浏览所有 API 组和 CRD", "braces", func() { a.router.Push("/api-resources") })
	add("创建资源", "从 YAML 创建", "plus", func() { a.router.Push("/create") })
	add("导入 kubeconfig", "添加集群", "folder", func() { a.openImportDialog() })
	add("刷新当前页面", "重新读取数据", "refresh-cw", func() { a.refreshCurrent() })
	add("设置", "外观、刷新和本地数据", "settings", func() { a.router.Push("/settings") })

	for _, cl := range a.clusters {
		cl := cl
		add("切换集群: "+a.clusterDisplay(cl), cl.Server, "server", func() { a.switchCluster(cl.ID) })
	}
	for _, rt := range a.resources {
		rt := rt
		add(resourceTitle(rt), rt.Group+"/"+rt.Version, "box", func() {
			a.currentRT = rt
			a.router.Push(a.resourcePath(rt))
		})
	}
	if a.hasSelection {
		row := a.selectedRow
		add("编辑 "+row.Name+" 的 YAML", "打开 Inspector 的 YAML 标签", "file-code-2", func() {
			a.selectRow(row)
			a.detailTab = 1
		})
		add("删除 "+row.Name, "删除当前资源", "trash-2", func() { a.openDelete(row) })
		if a.currentRT.Kind == "Pod" {
			add("查看 "+row.Name+" 的日志", "打开日志流", "scroll-text", func() { a.startLogsFor(row); a.detailTab = 4 })
			add("进入 "+row.Name+" 的终端", "exec shell", "terminal", func() { a.startExecFor(row); a.detailTab = 5 })
		}
	}
	return out
}

func (a *App) filterCommands() {
	q := strings.ToLower(strings.TrimSpace(a.commandQuery))
	if q == "" {
		a.commandItems = a.commandAll
	} else {
		out := make([]commandItem, 0, len(a.commandAll))
		for _, it := range a.commandAll {
			if strings.Contains(strings.ToLower(it.Label+" "+it.Hint), q) {
				out = append(out, it)
			}
		}
		a.commandItems = out
	}
	a.paletteSel = 0
	a.paletteList.Choose(0)
	a.invalidate()
}

func (a *App) runCommand(i int) {
	if i < 0 || i >= len(a.commandItems) {
		return
	}
	cmd := a.commandItems[i]
	a.commandOpen = false
	if cmd.Action != nil {
		cmd.Action()
	}
	a.invalidate()
}

func (a *App) commandPalette(c *ui.Context, t *ui.Theme) {
	if !a.commandOpen {
		return
	}
	ui.Modal(c, &a.commandOpen, func() {
		ui.Column(c).Width(620).MaxHeightPercent(72).Background(t.Background).Radius(t.Radius+4).Border(1, t.Border).LineHeight(1.5).Padding(t.Space(6)).Gap(t.Space(4)).Children(func() {
			search := ui.SearchField(c, &a.commandQuery).Placeholder("输入命令、资源或集群…").Label("命令面板").AutoFocus()
			search.OnChange(func() { a.filterCommands() })
			if search.Submitted() {
				a.runCommand(a.paletteSel)
				return
			}
			items := a.commandItems
			if len(items) == 0 {
				ui.Text(c, "没有匹配的命令").TextColor(t.TextMuted).Padding(t.Space(4))
				return
			}
			list := ui.List(c, &a.paletteList, len(items), func(i int) {
				if i < 0 || i >= len(items) {
					return
				}
				it := items[i]
				ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Padding(t.Space(2), t.Space(2)).Radius(t.Radius).OnClick(func() {
					a.runCommand(i)
				}).Children(func() {
					iconEl(c, it.Icon).TextColor(t.TextMuted)
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						ui.Text(c, it.Label).Bold().SingleLine()
						if it.Hint != "" {
							ui.Text(c, it.Hint).FontSize(t.FontSize - 2).TextColor(t.TextMuted).SingleLine()
						}
					})
				})
			}).Grow(1)
			list.Changed()
			if list.Submitted() {
				a.runCommand(a.paletteSel)
			}
			ui.Row(c).Gap(t.Space(3)).Children(func() {
				muted(c, t, "↑↓ 选择 · Enter 执行 · Esc 关闭")
				ui.Spacer(c)
				badgeText(c, t, "Cmd/Ctrl+K")
			})
		})
	})
}
