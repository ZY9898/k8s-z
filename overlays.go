package main

import (
	"github.com/egoist/mygo/ui"
)

func (a *App) overlays(c *ui.Context, t *ui.Theme) {
	a.importModal(c, t)
	a.deleteModal(c, t)
	a.scaleModal(c, t)
	a.portForwardModal(c, t)
	a.diffModal(c, t)
	a.commandPalette(c, t)
	if ui.AlertDialog(c, &a.removeClusterOpen, "移除集群？", "只删除本应用保存的 kubeconfig 副本，不会修改原始文件。", "取消", "移除") == 1 {
		a.removeCluster(a.removeClusterID)
	}
	if a.confirmOpen {
		switch ui.AlertDialog(c, &a.confirmOpen, a.confirmTitle, a.confirmMessage, "取消", "继续") {
		case 1:
			fn := a.confirmAction
			a.confirmAction = nil
			if fn != nil {
				fn()
			}
		case ui.AlertDismissed:
			a.confirmAction = nil
		}
	}
}
