# K8s-Z

**用 Go 编写的原生 Kubernetes 桌面客户端。** 界面由 [MyGo](https://mygo.run) 直接绘制，不使用 WebView、Electron 或前端构建链。

[English](README.md) | [简体中文](README.zh-CN.md)

[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![UI](https://img.shields.io/badge/UI-MyGo%20native-6C47FF)](https://mygo.run)

![K8s-Z 概览](docs/screenshots/overview.png)

## 为什么选择 K8s-Z

大多数 Kubernetes 桌面客户端是用浏览器内核包装的 Web 应用。K8s-Z 走了另一条路：原生窗口、原生文字渲染、原生输入，由 Go 进程直接与 API Server 通信。它希望成为一个快速、专注的日常客户端，而不是大而全的仪表盘平台。

- **原生优先** — MyGo 即时模式 UI，Linux 上使用 GTK 3，没有 Chromium。
- **通用资源支持** — Discovery + Dynamic Client + Kubernetes Table API，CRD 无需改代码即可浏览。
- **安全默认值** — kubeconfig 凭据不会进入 UI 层，导入副本权限为 `0600`，危险操作需要确认。
- **演示模式** — 不需要集群即可浏览完整界面。

## 功能

| 模块 | 能力 |
| --- | --- |
| **集群** | 导入 kubeconfig，选择文件中的多个 context，多集群切换，连接测试，重新导入或移除集群。 |
| **概览** | 版本与延迟、节点/命名空间数量、Pod 与 Deployment 健康、最近 Warning 事件、CPU/内存使用率和 CPU 趋势。metrics-server 不可用时自动降级。 |
| **资源浏览器** | 浏览所有 API 资源（含 CRD），支持搜索、标签过滤、排序、详情、编辑 YAML 和删除。常用资源有定制列和操作。 |
| **工作负载** | Pod 的 CPU/内存消耗、日志、交互式 exec、删除、驱逐、端口转发；Deployment/StatefulSet/ReplicaSet 扩缩容与滚动重启；CronJob 触发、暂停/恢复。 |
| **配置、网络、存储、RBAC** | ConfigMap、Secret、HPA、PDB、ResourceQuota、LimitRange；Service、Ingress、EndpointSlice、NetworkPolicy；PV、PVC、StorageClass；ServiceAccount、Role/Binding、ClusterRole/Binding。 |
| **集群操作** | Node cordon/uncordon、taint 与详情，Namespace 管理，事件浏览，CRD 与 API 资源发现。 |
| **YAML** | 只读查看、编辑、服务端 apply、dry-run 校验、差异对比、复制和导出，支持多文档 YAML。 |
| **桌面体验** | 自定义标题栏、侧边栏、右侧 Inspector、命令面板（`Cmd/Ctrl+K`）、`Esc` 关闭详情、明暗主题跟随系统、Toast、危险操作确认、演示模式。 |
| **原生终端** | 日志和 exec 会话由 MyGo `plugins/terminal`（Ghostty 的 libghostty-vt）渲染，支持 ANSI 颜色、搜索、复制、滚动回看和导出。 |

<p align="center">
  <img src="docs/screenshots/pods.png" alt="Pod 列表与 Inspector" width="49%">
  <img src="docs/screenshots/overview-dark.png" alt="暗色主题" width="49%">
</p>

> 当前应用界面为中文；README 提供中英双语。界面国际化在后续计划中。

## 环境要求

- **Go 1.27+**
- **Linux**：GTK 3 运行库（MyGo 原生 UI 依赖）
- **Kubernetes**：任意较新的集群。可选：metrics-server 提供指标数据；账号需要 `get`、`list`、`logs`、`exec`、`portforward` 等 RBAC 权限。

项目固定 MyGo `v0.10.0`，不需要 Bun、npm 或 WebView 运行时。

## 快速开始

### 从源码运行

```bash
# 先克隆仓库，然后：
cd k8s-z

make dev
# 或者：go tool mygo dev
```

MyGo 会监听 `.go` 文件，自动重新构建并重启应用。

如果 shell 中的 `GOROOT` 无效，可以临时清除：

```bash
env -u GOROOT make dev
```

### 构建安装包

```bash
make build
# 或者：go tool mygo build
```

Linux 产物位于 `build/linux-amd64/`：可执行文件、桌面入口、`.deb`、`.rpm` 和 `.tar.gz`。可直接运行 `./build/linux-amd64/k8s-z`。

## 快捷键

| 快捷键 | 功能 |
| --- | --- |
| `Cmd/Ctrl+K` | 命令面板 |
| `Cmd/Ctrl+O` | 导入 kubeconfig |
| `Cmd/Ctrl+N` | 从 YAML 创建资源 |
| `Cmd/Ctrl+R` | 刷新当前页面 |
| `Cmd/Ctrl+,` | 打开设置 |
| `Esc` | 关闭详情/Inspector 面板 |

## 数据与安全

- kubeconfig 只在 Go 层读取。界面不会收到 token、client key 或原始 kubeconfig 内容。
- 导入时每个 context 写成独立的 kubeconfig 副本，路径为 `~/.config/K8s-Z/kubeconfigs/`，权限 `0600`。
- 移除集群只删除应用自己的副本，不会修改原始 kubeconfig。
- Secret 默认不展开。YAML 编辑和 apply 必须由用户显式触发。
- 所有操作都受 API Server 的 RBAC 约束；没有权限时会显示可读错误，而不是静默失败。

Linux 用户数据目录：

```text
~/.config/K8s-Z/
├── clusters.json          # 集群元数据，不含凭据
├── kubeconfigs/*.yaml     # 每个导入 context 的副本，0600
├── settings.json          # 偏好设置
└── window-state.json      # 窗口位置与大小（由 MyGo 管理）
```

## 目录结构

```text
cmd/k8s-z/                  程序入口
internal/app/               原生 UI 与应用状态
  app.go                    生命周期、窗口、路由、刷新循环
  welcome.go                欢迎页与 kubeconfig 导入流程
  overview.go               集群概览与趋势图
  resource_page.go          资源表、过滤、排序、右键操作
  detail.go                 Inspector：概览、YAML、事件、关联资源
  yaml_page.go              YAML 编辑、apply、diff、导出
  logs.go                   Pod 日志与交互式 exec
  events_page.go            集群事件流
  api_resources.go          API 资源浏览器
  settings_page.go          设置与集群管理
  actions.go                资源变更、删除/扩缩容弹窗、端口转发
  palette.go                命令面板
  overlays.go               弹窗与对话框组合
  widgets.go, theme.go      共享视觉组件与主题
  icons.go                  内嵌 Lucide SVG 图标
  demo.go                   演示集群数据
  settings.go               偏好设置持久化
  assets/icons/             Lucide 图标（ISC License）
internal/kube/              Kubernetes 客户端层
  config.go                 kubeconfig 检查、导入与存储
  discovery.go              API 发现与资源查找
  table.go                  Table API 与通用列表降级
  resource.go               CRUD、YAML apply、扩缩容、重启、关联对象
  logs.go, exec.go          日志流、exec 会话与终端桥接
  portforward.go            端口转发管理
  metrics.go                metrics-server 集成
  events.go                 事件查询
  manager.go                连接管理与客户端生命周期
  errors.go                 面向用户的错误映射
internal/model/             客户端与 UI 共享的数据类型
resources/icon.png          MyGo 打包使用的应用图标
docs/screenshots/           README 截图
mygo.json                   MyGo 应用清单
Makefile                   常用开发命令
```

## 架构说明

- **UI** — 使用 MyGo 的即时模式 `ui` 包。每个页面都是 `App` 状态的纯视图；用户操作通过 `Window.Update` 修改状态。
- **数据访问** — `internal/kube` 封装 client-go。资源列表优先使用 Table API，保留服务端定义的列和 CRD printer columns；服务端不支持 Table 时降级为通用 JSON 列表。
- **并发** — Kubernetes 请求和 Discovery 在 UI 线程之外执行，结果通过 `Window.Update` 发布；generation 计数用于丢弃用户已经离开的集群、命名空间或选择所产生的过期响应。
- **生命周期** — 日志和 exec 会话绑定当前详情面板，面板关闭时一并关闭；应用退出时停止所有端口转发。

## 开发

### 测试

```bash
make test          # go test ./...
make race          # go test -race ./...
make vet           # go vet + MyGo UI 检查
```

UI 测试使用 `ui.NewTester`，不会打开窗口，覆盖欢迎页、演示模式、资源表、过滤、Inspector、日志/终端空态、设置和命令面板。截图输出到 `/tmp/opencode/*.png`。

### 真实集群联调（可选）

以下测试默认只读（除非单独说明），需要 kubeconfig：

```bash
K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  go test -tags integration ./internal/kube -run TestLiveCluster -v

K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  K8S_Z_TEST_POD=some-pod \
  go test -tags integration ./internal/kube -run TestLiveLogsExec -v
```

`TestLiveApplyDryRun` 使用服务端 dry-run；`TestLivePortForward` 会打开本地端口。权限不足时测试会跳过。

### UI 规范

- 空间基于 4px 增量，优先 8px：`4 / 8 / 12 / 16 / 24 / 32`。
- 主内容区四周留白 24px；卡片与独立面板内边距 16px；Modal 内边距 24px。
- 区块间距 24px；表单项之间 16px；Label 与输入控件之间 8px；同组按钮间距 12px。
- 关联控件放在带 1px 边框或浅色底色的分组容器内，避免直接平铺在主背景上。
- 全局文本行高为字号的 1.5 倍；保留桌面文字缩放，不覆盖系统字号。

## 当前边界

首版聚焦核心闭环，以下功能保留到下一阶段：

- Helm release 管理
- Node drain
- Deployment rollout 历史/undo、镜像更新
- Prometheus 历史指标
- 界面中英文国际化
- macOS/Windows 实机验证（代码保持跨平台，但当前只在 Linux 实机运行验证）

日志、exec 和端口转发最终需要真实 kubelet 与对应 RBAC 权限；Pod 不存在或网络不可达时，界面会显示明确错误。

## 参与贡献

欢迎提交 Issue 和 Pull Request。提交 PR 前请：

1. 运行 `gofmt -w ./cmd ./internal`。
2. 运行 `make test` 和 `make vet`。
3. 保持提交聚焦，并说明用户可见的变化。
4. 行为变化时补充或更新测试。

报告问题时，请附上 Kubernetes 版本、失败的操作和界面中的错误文本。请勿粘贴凭据或私有 kubeconfig 内容。

## 许可证

Copyright 2026 The K8s-Z Authors.

基于 [Apache License 2.0](LICENSE) 开源。第三方归属见 [NOTICE](NOTICE)。

## 致谢

- [MyGo](https://github.com/egoist/mygo) — MIT License
- [Kubernetes client-go](https://github.com/kubernetes/client-go) — Apache License 2.0
- [Lucide](https://lucide.dev) 图标 — ISC License，见 `internal/app/assets/icons/LICENSE`
- libghostty-vt，由 MyGo terminal 插件提供

Kubernetes 是 The Linux Foundation 的注册商标。K8s-Z 与 Kubernetes 项目无隶属或背书关系。
