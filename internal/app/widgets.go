package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
)

func statusBadge(c *ui.Context, t *ui.Theme, text, tone string) ui.Element {
	if text == "" {
		text = "—"
	}
	color := toneColor(t, tone)
	return ui.Badge(c, text).Background(color.Alpha(0.14)).TextColor(color)
}

func iconButton(c *ui.Context, iconName, label, tip string, fn func()) ui.Element {
	b := ui.Button(c, "").Children(func() {
		iconEl(c, iconName)
	}).Label(label).Tooltip(tip)
	if fn != nil {
		b.OnClick(fn)
	}
	return b
}

func smallIconButton(c *ui.Context, iconName, label, tip string, fn func()) ui.Element {
	b := ui.Button(c, "").Width(32).Height(32).Padding(0).Children(func() {
		iconEl(c, iconName)
	}).Label(label).Tooltip(tip)
	if fn != nil {
		b.OnClick(fn)
	}
	return b
}

func labeledButton(c *ui.Context, iconName, label, tip string, fn func()) ui.Element {
	b := ui.Button(c, "").Children(func() {
		iconEl(c, iconName)
		ui.Text(c, label)
	}).Label(label).Tooltip(tip)
	if fn != nil {
		b.OnClick(fn)
	}
	return b
}

func primaryButton(c *ui.Context, iconName, label string, fn func()) ui.Element {
	b := ui.PrimaryButton(c, "").Children(func() {
		iconEl(c, iconName)
		ui.Text(c, label)
	}).Label(label)
	if fn != nil {
		b.OnClick(fn)
	}
	return b
}

func toastOK(c *ui.Context, title string) {
	c.AddToast(ui.Toast{Type: "success", Title: title, Timeout: 3 * time.Second})
}

func spinnerRow(c *ui.Context, text string) ui.Element {
	return ui.Row(c).Gap(c.Theme().Space(2)).AlignItems(ui.Center).Children(func() {
		ui.Spinner(c)
		muted(c, c.Theme(), text)
	})
}

func emptyState(c *ui.Context, t *ui.Theme, iconName, titleText, desc, actionLabel string, action func()) {
	ui.Column(c).Fill().Center().Padding(t.Space(6)).Children(func() {
		ui.Column(c).WidthPercent(90).MaxWidth(440).Gap(t.Space(4)).Padding(t.Space(4)).AlignItems(ui.Center).
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			iconEl(c, iconName).FontSize(38).TextColor(t.TextMuted)
			ui.Text(c, titleText).FontSize(16).Bold()
			if desc != "" {
				ui.Text(c, desc).TextColor(t.TextMuted).TextAlign(ui.Center).MaxLines(3).Width(360)
			}
			if actionLabel != "" && action != nil {
				primaryButton(c, "plus", actionLabel, action)
			}
		})
	})
}

func errorBlock(c *ui.Context, t *ui.Theme, err error, detail string, retry func()) {
	ui.Column(c).Fill().Center().Padding(t.Space(6)).Children(func() {
		ui.Column(c).WidthPercent(90).MaxWidth(600).Gap(t.Space(4)).Padding(t.Space(4)).AlignItems(ui.Center).
			Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Children(func() {
			iconEl(c, "triangle-alert").FontSize(32).TextColor(t.Danger)
			ui.Text(c, errorText(err)).FontSize(15).Bold().TextAlign(ui.Center).Width(520)
			if detail != "" {
				ui.Text(c, detail).TextColor(t.TextMuted).FontSize(t.FontSize - 1).MaxLines(4).Width(520).Selectable()
			}
			ui.Row(c).Gap(t.Space(3)).Children(func() {
				if retry != nil {
					labeledButton(c, "refresh-cw", "重试", "重新连接", retry)
				}
				labeledButton(c, "copy", "复制错误", "复制错误详情", func() {
					mygo.Clipboard.WriteText(errorText(err) + "\n" + detail)
					toastOK(c, "错误详情已复制")
				})
			})
		})
	})
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return kube.FriendlyError(err).Error()
}

func kvRow(c *ui.Context, t *ui.Theme, label, value string, monoValue bool) {
	if value == "" {
		value = "—"
	}
	ui.Row(c).Gap(t.Space(4)).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).TextColor(t.TextMuted).Width(112).Shrink(0)
		v := ui.Text(c, value).Selectable().Grow(1)
		if monoValue {
			v.Font("monospace").FontSize(t.FontSize - 1)
		}
	})
}

func toolbarCard(c *ui.Context, t *ui.Theme) ui.Element {
	return ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Padding(t.Space(4)).LineHeight(1.5)
}

func dataCard(c *ui.Context, t *ui.Theme) ui.Element {
	return ui.Column(c).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Padding(t.Space(4)).LineHeight(1.5)
}

func actionGroup(c *ui.Context, t *ui.Theme, fn func()) ui.Element {
	return ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Padding(t.Space(2)).Background(t.Surface).Border(1, t.Border).Radius(t.Radius).LineHeight(1.5).Children(fn)
}

func pageBody(c *ui.Context, t *ui.Theme, fn func()) ui.Element {
	return ui.Column(c).Fill().Gap(t.Space(6)).Children(fn)
}

func pageHeader(c *ui.Context, t *ui.Theme, titleText, subtitle string, actions func()) {
	ui.Row(c).AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, titleText).FontSize(20).Bold()
			if subtitle != "" {
				ui.Text(c, subtitle).TextColor(t.TextMuted).FontSize(t.FontSize - 1)
			}
		})
		ui.Spacer(c)
		if actions != nil {
			actionGroup(c, t, actions)
		}
	})
}

func badgeText(c *ui.Context, t *ui.Theme, text string) ui.Element {
	return ui.Text(c, text).Font("monospace").FontSize(t.FontSize - 2).TextColor(t.TextMuted)
}
