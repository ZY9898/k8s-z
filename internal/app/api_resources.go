package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"k8s-z/internal/model"
)

func (a *App) apiResourcesPage(c *ui.Context, t *ui.Theme) {
	pageBody(c, t, func() { a.apiResourcesPageBody(c, t) })
}

func (a *App) apiResourcesPageBody(c *ui.Context, t *ui.Theme) {
	pageHeader(c, t, "API 资源", "集群提供的全部 API 组、版本和资源，包括 CRD。", func() {
		labeledButton(c, "refresh-cw", "刷新 Discovery", "重新发现 API 资源", func() {
			c := a.manager.Cached(a.currentID)
			if c != nil {
				go func() {
					_ = c.RefreshDiscovery(context.Background())
					a.update(func() { a.loadResources(c) })
				}()
			}
		})
	})
	if len(a.allResources) == 0 {
		spinnerRow(c, "正在发现 API 资源…")
		return
	}
	toolbarCard(c, t).Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			ui.SearchField(c, &a.apiFilter).Placeholder("过滤 group、kind 或 resource").Label("过滤 API 资源").Width(360)
			ui.Spacer(c)
			muted(c, t, fmt.Sprintf("%d 个资源", len(a.allResources)))
			if len(a.allResources) > 0 {
				ui.Spacer(c)
				badgeText(c, t, "双击行打开")
			}
		})
	})
	rows := a.filteredAPIResources()
	if len(rows) == 0 {
		emptyState(c, t, "braces", "没有匹配的 API 资源", "换一个关键字，或刷新 Discovery。", "", nil)
		return
	}
	if a.apiTable == nil {
		a.apiTable = &tableUI{selected: -1}
		a.apiTable.list.Selected = &a.apiTable.selected
		a.apiTable.list.RowHeight = 48
		a.apiTable.list.RoundRows = true
	}
	cols := []ui.TableColumn{
		{Title: "Group", ID: "group", Width: 260},
		{Title: "Version", ID: "version", Width: 90},
		{Title: "Kind", ID: "kind", Width: 200},
		{Title: "Resource", ID: "resource", Width: 230},
		{Title: "范围", ID: "scope", Width: 90},
		{Title: "操作", ID: "open", Width: 88, Fixed: true},
	}
	visible := rows
	dataCard(c, t).Grow(1).Children(func() {
		table := ui.Table(c, &a.apiTable.list, cols, len(visible), func(rowIndex, colIndex int) {
			if rowIndex < 0 || rowIndex >= len(visible) {
				return
			}
			rt := visible[rowIndex]
			switch colIndex {
			case 0:
				group := rt.Group
				if group == "" {
					group = "core"
				}
				ui.Text(c, group).Font("monospace").FontSize(t.FontSize - 1).SingleLine()
			case 1:
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, rt.Version).Font("monospace").FontSize(t.FontSize - 1)
					if rt.Preferred {
						statusBadge(c, t, "preferred", "info")
					}
				})
			case 2:
				ui.Text(c, rt.Kind).Bold().SingleLine()
			case 3:
				ui.Text(c, rt.Resource).Font("monospace").FontSize(t.FontSize - 1)
			case 4:
				if rt.Namespaced {
					ui.Text(c, "命名空间").TextColor(t.TextMuted)
				} else {
					ui.Text(c, "集群").TextColor(t.TextMuted)
				}
			case 5:
				ui.Button(c, "打开").OnClick(func() { a.openResourceType(rt) })
			}
		}).Grow(1)
		table.Changed()
		if a.apiTable.selected >= 0 && a.apiTable.selected < len(visible) {
			// A click selects; a double click or Enter opens.
		}
		if table.Submitted() && a.apiTable.selected >= 0 && a.apiTable.selected < len(visible) {
			a.openResourceType(visible[a.apiTable.selected])
		}
	})
}

func (a *App) openResourceType(rt model.ResourceType) {
	a.currentRT = rt
	a.hasSelection = false
	a.selectedRow = model.Row{}
	a.router.Push(a.resourcePath(rt))
}

func (a *App) filteredAPIResources() []model.ResourceType {
	q := strings.ToLower(strings.TrimSpace(a.apiFilter))
	out := make([]model.ResourceType, 0, len(a.allResources))
	for _, rt := range a.allResources {
		if q != "" {
			hay := strings.ToLower(rt.Group + " " + rt.Version + " " + rt.Kind + " " + rt.Resource + " " + strings.Join(rt.ShortNames, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, rt)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Version < out[j].Version
	})
	return out
}
