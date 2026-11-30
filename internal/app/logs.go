package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func (a *App) startLogsFor(row model.Row) {
	if a.currentRT.Kind != "Pod" {
		return
	}
	if a.demo {
		a.closeLog()
		a.detailTab = 4
		a.log = &logPanel{Pod: row.Name, Namespace: row.Namespace, Err: "演示模式不连接真实集群；导入 kubeconfig 后可查看实时日志。"}
		a.invalidate()
		return
	}
	if a.log != nil && a.log.Pod == row.Name && a.log.Namespace == row.Namespace && a.log.Started {
		a.detailTab = 4
		return
	}
	a.closeLog()
	a.detailTab = 4
	p := &logPanel{
		Pod:        row.Name,
		Namespace:  row.Namespace,
		Follow:     true,
		Timestamps: true,
		TailLines:  int64(a.settings.LogTailLines),
	}
	a.log = p
	a.invalidate()
	go func() {
		c := a.manager.Cached(a.currentID)
		if c == nil {
			a.update(func() { p.Err = "集群尚未连接"; a.invalidate() })
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		containers, init, err := c.LogContainers(ctx, row.Namespace, row.Name)
		a.update(func() {
			if a.log != p {
				return
			}
			if err != nil {
				p.Err = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			p.Containers = containers
			p.InitContainers = init
			if len(containers) > 0 {
				p.Container = containers[0]
			} else if len(init) > 0 {
				p.Container = init[0]
			}
			a.restartLog()
		})
	}()
}

func (a *App) restartLog() {
	p := a.log
	if p == nil || p.Pod == "" {
		return
	}
	if p.Term != nil {
		_ = p.Term.Close()
		p.Term = nil
	}
	if p.Session != nil {
		_ = p.Session.Close()
		p.Session = nil
	}
	if p.Cancel != nil {
		p.Cancel()
		p.Cancel = nil
	}
	if p.Container == "" {
		if len(p.Containers) > 0 {
			p.Container = p.Containers[0]
		} else if len(p.InitContainers) > 0 {
			p.Container = p.InitContainers[0]
		}
	}
	if p.Container == "" {
		p.Err = "Pod 没有可用的容器"
		return
	}
	c := a.manager.Cached(a.currentID)
	if c == nil {
		p.Err = "集群尚未连接"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.Cancel = cancel
	p.Busy = true
	p.Err = ""
	opts := model.LogOptions{
		Container:  p.Container,
		Previous:   p.Previous,
		Follow:     p.Follow,
		Timestamps: p.Timestamps,
		TailLines:  p.TailLines,
	}
	session, err := kube.NewLogSession(ctx, c, p.Namespace, p.Pod, opts)
	if err != nil {
		p.Busy = false
		p.Err = kube.FriendlyError(err).Error()
		return
	}
	term, err := terminal.New(terminal.Options{
		Conn:          session,
		NoExitMessage: true,
		NoBlink:       true,
		Scrollback:    20 << 20,
	})
	if err != nil {
		_ = session.Close()
		p.Busy = false
		p.Err = kube.FriendlyError(err).Error()
		return
	}
	p.Session = session
	p.Term = term
	p.Started = true
	p.Busy = false
	go func() {
		<-term.Done()
		err := session.Err()
		if err == nil {
			return
		}
		a.update(func() {
			if a.log != p {
				return
			}
			p.Err = kube.FriendlyError(err).Error()
			a.invalidate()
		})
	}()
	a.invalidate()
}

func (a *App) closeLog() {
	p := a.log
	if p == nil {
		return
	}
	if p.Term != nil {
		_ = p.Term.Close()
	}
	if p.Session != nil {
		_ = p.Session.Close()
	}
	if p.Cancel != nil {
		p.Cancel()
	}
	a.log = nil
}

func (a *App) startExecFor(row model.Row) {
	if a.currentRT.Kind != "Pod" {
		return
	}
	if a.demo {
		a.closeExec()
		a.detailTab = 5
		a.exec = &execPanel{Pod: row.Name, Namespace: row.Namespace, Err: "演示模式不连接真实集群；导入 kubeconfig 后可进入容器终端。"}
		a.invalidate()
		return
	}
	if a.exec != nil && a.exec.Pod == row.Name && a.exec.Namespace == row.Namespace && a.exec.Started {
		a.detailTab = 5
		return
	}
	a.closeExec()
	a.detailTab = 5
	p := &execPanel{
		Pod:       row.Name,
		Namespace: row.Namespace,
		Command:   "/bin/sh",
	}
	a.exec = p
	a.invalidate()
	go func() {
		c := a.manager.Cached(a.currentID)
		if c == nil {
			a.update(func() { p.Err = "集群尚未连接"; a.invalidate() })
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		containers, _, err := c.LogContainers(ctx, row.Namespace, row.Name)
		a.update(func() {
			if a.exec != p {
				return
			}
			if err != nil {
				p.Err = kube.FriendlyError(err).Error()
				a.invalidate()
				return
			}
			p.Containers = containers
			if len(containers) > 0 {
				p.Container = containers[0]
			}
			a.restartExec()
		})
	}()
}

func (a *App) restartExec() {
	p := a.exec
	if p == nil || p.Pod == "" {
		return
	}
	if p.Term != nil {
		_ = p.Term.Close()
		p.Term = nil
	}
	if p.Session != nil {
		_ = p.Session.Close()
		p.Session = nil
	}
	if p.Cancel != nil {
		p.Cancel()
		p.Cancel = nil
	}
	if p.Container == "" && len(p.Containers) > 0 {
		p.Container = p.Containers[0]
	}
	if p.Command == "" {
		p.Command = "/bin/sh"
	}
	c := a.manager.Cached(a.currentID)
	if c == nil {
		p.Err = "集群尚未连接"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.Cancel = cancel
	p.Busy = true
	p.Err = ""
	command := strings.Fields(p.Command)
	if len(command) == 0 {
		command = []string{"/bin/sh"}
	}
	session, err := kube.NewExecSession(ctx, c, p.Namespace, p.Pod, p.Container, command)
	if err != nil {
		p.Busy = false
		p.Err = kube.FriendlyError(err).Error()
		return
	}
	term, err := terminal.New(terminal.Options{
		Conn:          session,
		NoExitMessage: true,
		Scrollback:    10 << 20,
	})
	if err != nil {
		_ = session.Close()
		p.Busy = false
		p.Err = kube.FriendlyError(err).Error()
		return
	}
	p.Session = session
	p.Term = term
	p.Started = true
	p.Busy = false
	go func() {
		<-term.Done()
		err := session.Err()
		if err == nil {
			return
		}
		a.update(func() {
			if a.exec != p {
				return
			}
			p.Err = kube.FriendlyError(err).Error()
			a.invalidate()
		})
	}()
	a.invalidate()
}

func (a *App) closeExec() {
	p := a.exec
	if p == nil {
		return
	}
	if p.Term != nil {
		_ = p.Term.Close()
	}
	if p.Session != nil {
		_ = p.Session.Close()
	}
	if p.Cancel != nil {
		p.Cancel()
	}
	a.exec = nil
}

func (a *App) logsTab(c *ui.Context, t *ui.Theme) {
	p := a.log
	if p == nil {
		emptyState(c, t, "scroll-text", "还没有打开日志", "选择容器后开始读取日志流。", "查看日志", func() { a.startLogsFor(a.selectedRow) })
		return
	}
	restart := false
	ui.Column(c).Gap(t.Space(3)).Fill().Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			containers := p.Containers
			if len(containers) == 0 {
				containers = p.InitContainers
			}
			if len(containers) > 0 {
				if ui.Select(c, &p.Container, containers).Label("容器").Width(140).Changed() {
					restart = true
				}
			}
			ui.Spacer(c)
			smallIconButton(c, "refresh-cw", "重连", "重新打开日志", func() { a.restartLog() })
			smallIconButton(c, "download", "导出日志", "导出当前缓冲", func() { a.exportLog(p) })
			smallIconButton(c, "x", "关闭日志", "关闭", func() { a.closeLog() })
		})
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if ui.Checkbox(c, &p.Follow, "跟随").Changed() {
				restart = true
			}
			if ui.Checkbox(c, &p.Timestamps, "时间").Changed() {
				restart = true
			}
			if ui.Checkbox(c, &p.Previous, "上次").Changed() {
				restart = true
			}
			ui.Spacer(c)
			tail := fmt.Sprint(p.TailLines)
			tails := []string{"100", "500", "1000", "2000", "5000"}
			if ui.Select(c, &tail, tails).Label("尾部行数").Width(100).Changed() {
				if n, err := strconv.ParseInt(tail, 10, 64); err == nil {
					p.TailLines = n
					restart = true
				}
			}
		})
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if ui.SearchField(c, &p.Search).Placeholder("在日志中搜索").Label("搜索日志").Width(300).Changed() {
				if p.Term != nil {
					if p.Search == "" {
						p.Term.EndSearch()
					} else {
						p.Term.Search(p.Search)
					}
				}
			}
			if p.Term != nil && p.Search != "" {
				iconButton(c, "chevron-left", "上一个匹配", "上一个", func() { p.Term.SearchPrevious() })
				iconButton(c, "chevron-right", "下一个匹配", "下一个", func() { p.Term.SearchNext() })
				status := p.Term.SearchStatus()
				if status.Total > 0 {
					badgeText(c, t, fmt.Sprintf("%d/%d", status.Selected, status.Total))
				}
			}
			ui.Spacer(c)
			if p.Busy {
				ui.Spinner(c)
			}
		})

		if p.Err != "" {
			inlineError(c, t, fmt.Errorf("%s", p.Err), "", nil)
		}
		if p.Term != nil {
			terminal.View(c, p.Term).Fill().Border(1, t.Border).Radius(t.Radius)
		} else if p.Err != "" {
			emptyState(c, t, "scroll-text", "日志不可用", p.Err, "", nil)
		} else {
			spinnerRow(c, "正在打开日志流…")
		}
	})
	if restart {
		a.restartLog()
	}
}

func (a *App) exportLog(p *logPanel) {
	if p == nil || p.Term == nil {
		return
	}
	data := p.Term.Text()
	name := p.Pod + "-" + p.Container + ".log"
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出日志",
			DefaultPath: name,
			Filters:     []mygo.FileFilter{{Name: "日志", Extensions: []string{"log", "txt"}}},
		})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			a.update(func() {
				a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "error", Title: "导出失败", Description: err.Error()})
			})
			return
		}
		a.update(func() {
			a.pendingToasts = append(a.pendingToasts, ui.Toast{Type: "success", Title: "日志已导出", Description: path})
		})
	}()
}

func (a *App) execTab(c *ui.Context, t *ui.Theme) {
	p := a.exec
	if p == nil {
		emptyState(c, t, "terminal", "还没有打开终端", "选择一个容器，打开交互式 shell。", "打开终端", func() { a.startExecFor(a.selectedRow) })
		return
	}
	restart := false
	ui.Column(c).Gap(t.Space(3)).Fill().Children(func() {
		ui.Row(c).Gap(t.Space(3)).AlignItems(ui.Center).Children(func() {
			if len(p.Containers) > 0 {
				if ui.Select(c, &p.Container, p.Containers).Label("容器").Width(150).Changed() {
					restart = true
				}
			}
			shells := []string{"/bin/sh", "/bin/bash", "/bin/ash", "/usr/bin/env bash"}
			if ui.Select(c, &p.Command, shells).Label("Shell").Width(150).Changed() {
				restart = true
			}
			ui.Spacer(c)
			labeledButton(c, "refresh-cw", "重连", "重新打开终端", func() { a.restartExec() })
			smallIconButton(c, "x", "关闭终端", "关闭", func() { a.closeExec() })
			if p.Busy {
				ui.Spinner(c)
			}
		})
		if p.Err != "" {
			inlineError(c, t, fmt.Errorf("%s", p.Err), "", nil)
		}
		if p.Term != nil {
			terminal.View(c, p.Term).Fill().AutoFocus().Border(1, t.Border).Radius(t.Radius)
		} else if p.Err != "" {
			emptyState(c, t, "terminal", "终端不可用", p.Err, "", nil)
		} else {
			spinnerRow(c, "正在启动终端…")
		}
	})
	if restart {
		a.restartExec()
	}
}
