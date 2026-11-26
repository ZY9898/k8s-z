# K8s-Z

一个用 [MyGo](https://mygo.run/zh/docs) 原生 UI 编写的 Kubernetes 桌面管理器。界面由 Go 直接绘制，不使用 WebView、Electron 或前端构建链。

## 功能

- **集群接入**：导入 kubeconfig，支持一个文件中的多个 context、多集群切换、连接测试、重新导入和移除。kubeconfig 副本保存在用户数据目录，权限 `0600`。
- **概览**：集群版本、延迟、节点/命名空间、Pod 与 Deployment 健康、Warning 事件、CPU/内存使用率；metrics-server 不可用时自动降级。
- **通用资源浏览器**：基于 Discovery + Dynamic Client + Table API。所有 API 资源（含 CRD）都能列出、搜索、按标签过滤、排序、查看详情、编辑 YAML 和删除。常用资源有定制列和操作。
- **工作负载**：Pod 列表的 CPU/内存消耗列（来自 metrics-server，不可用时降级为 `—`）、日志、exec 终端、删除、驱逐、端口转发；Deployment/StatefulSet/ReplicaSet 的扩缩容和滚动重启；CronJob 触发、暂停/恢复；Job/CronJob 浏览。
- **配置、网络、存储、RBAC**：ConfigMap、Secret、HPA、PDB、Quota、LimitRange；Service、Ingress、EndpointSlice、NetworkPolicy；PV/PVC/StorageClass；ServiceAccount、Role/Binding、ClusterRole/Binding。
- **集群操作**：Node cordon/uncordon、taint 与详情；Namespace 管理；事件流；CRD 和 API 资源浏览。
- **YAML**：只读查看、编辑、服务端 apply、dry-run 校验、差异对比、复制和导出；支持多文档 YAML。
- **桌面体验**：自定义标题栏、侧边栏、右侧 Inspector、命令面板（`Cmd/Ctrl+K`）、`Esc` 关闭详情、明暗主题跟随系统、Toast、危险操作确认、演示模式。
- **原生终端/日志**：使用 MyGo `plugins/terminal`（Ghostty 的 libghostty-vt）渲染 ANSI 日志和交互式 exec 会话，支持搜索、复制、滚动回看和导出。

## 环境

- Go 1.27+
- Linux：GTK 3（MyGo 原生 UI 的依赖）
- 可选：metrics-server（指标）、对 Pod 的 `get/logs/exec/portforward` RBAC 权限

当前项目固定 MyGo `v0.10.0`，不需要 Bun、npm 或 WebView。

## 开发

```bash
# 当前环境的 GOROOT 指向了不存在的 /opt/go，若你的 shell 也如此：
env -u GOROOT go tool mygo dev

# 或先修正 shell：
export GOROOT=/usr/local/go
go tool mygo dev
```

也可以使用 `make dev`。`go tool mygo` 来自 `go.mod` 的 tool 指令。编辑 `.go` 文件后 MyGo 会重新构建并重启应用。

## 构建

```bash
env -u GOROOT go tool mygo build   # 或 make build
```

Linux 产物在 `build/linux-amd64/`，包含可执行文件、桌面入口、`.deb`、`.rpm` 和 `.tar.gz`。

## 测试

```bash
env -u GOROOT go test ./...
env -u GOROOT CGO_ENABLED=0 go test ./...
env -u GOROOT go tool mygo vet .
```

UI 测试使用 `ui.NewTester`，不打开窗口，覆盖欢迎页、演示模式、资源表、过滤、Inspector、日志/终端空态、设置和命令面板。截图测试会写入 `/tmp/opencode/*.png`。

真实集群联调（可选）：

```bash
K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  env -u GOROOT go test -tags integration ./internal/kube -run TestLiveCluster -v

K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  env -u GOROOT go test -tags integration ./internal/kube -run TestLiveLogsExec -v \
  K8S_Z_TEST_POD=some-pod
```

真实测试只读取 kubeconfig 并做只读查询；`TestLiveLogsExec` 需要你指定一个已存在的 Pod。

## 安全

- kubeconfig 只在 Go 侧读取；界面不会收到 token、client key 或原始 kubeconfig 内容。
- 导入时每个 context 会写成独立的 kubeconfig 副本，路径在 `<userData>/kubeconfigs/`，权限 `0600`。
- 删除集群只删除应用自己的副本，不修改原始 kubeconfig。
- Secret 默认不展开；YAML 编辑和 apply 由用户显式触发。
- 所有资源操作都受 API Server 的 RBAC 约束；没有权限时会显示可读错误，而不是静默失败。

用户数据目录（Linux）：

```
~/.config/K8s-Z/
├── clusters.json          # 集群元数据，不含 token
├── kubeconfigs/*.yaml     # 每个 context 的副本，0600
├── settings.json
└── window-state.json      # MyGo 保存的窗口位置
```

## 目录

```
main / app.go              应用生命周期、窗口、导航、刷新调度
welcome.go, overview.go    欢迎与概览
resource_page.go           资源表、过滤、排序、右键操作
detail.go, yaml_page.go    详情 Inspector、YAML、差异
logs.go                    Pod 日志与 exec 终端
events_page.go            事件流
settings_page.go           设置与集群管理
widgets.go, theme.go       共享视觉与状态组件
icons.go                   内嵌 Lucide SVG
internal/kube              kubeconfig、Discovery、Table API、YAML、
                           日志、exec、端口转发、metrics、RBAC
internal/model             数据模型
assets/icons               Lucide 图标（ISC License）
```

## 当前边界

首版聚焦核心闭环。以下功能保留到下一阶段：

- Helm release 管理
- Node drain
- Deployment rollout 历史/undo、镜像更新
- Prometheus 历史指标
- 中英文双语
- macOS/Windows 的实机验证（代码保持跨平台，但当前只在 Linux 实机运行验证）

日志、exec 和端口转发最终需要真实 kubelet 与对应 RBAC 权限；没有 Pod 或网络不可达时，界面会显示明确错误。

## 第三方

- [MyGo](https://github.com/egoist/mygo) — MIT
- [client-go](https://github.com/kubernetes/client-go) — Apache-2.0
- [Lucide](https://lucide.dev) 图标 — ISC，见 `assets/icons/LICENSE`
- libghostty-vt（由 MyGo terminal 插件在构建/运行时提供）
