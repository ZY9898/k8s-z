# K8s-Z

**A native desktop Kubernetes client written in Go.** The interface is drawn directly by Go with [MyGo](https://mygo.run) — no WebView, no Electron, and no frontend build chain.

[English](README.md) | [简体中文](README.zh-CN.md)

[![Go](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![UI](https://img.shields.io/badge/UI-MyGo%20native-6C47FF)](https://mygo.run)

![K8s-Z overview](docs/screenshots/overview.png)

## Why K8s-Z

Most Kubernetes desktop clients are web applications wrapped in a browser. K8s-Z takes a different route: a native window, native text rendering, native input, and a Go process that talks to the API server directly. It aims to be a fast, focused everyday client rather than a full dashboard platform.

- **Native by default** — MyGo's immediate-mode UI, GTK 3 on Linux, no Chromium.
- **Generic resource support** — discovery + dynamic client + the Kubernetes Table API means CRDs work without code changes.
- **Safe defaults** — kubeconfig credentials never enter the UI layer, imported copies are `0600`, destructive actions ask for confirmation.
- **Demo mode** — explore the complete interface without a cluster.

## Features

| Area | What you get |
| --- | --- |
| **Clusters** | Import kubeconfig files, pick from multiple contexts, switch between clusters, test connections, re-import or remove clusters. |
| **Overview** | Server version and latency, node/namespace counts, Pod and Deployment health, recent warning events, CPU/memory usage, and CPU trend. Degrades cleanly when metrics-server is unavailable. |
| **Resource browser** | Browse every API resource, including CRDs. Search, filter by label, sort, inspect, edit YAML, and delete. Common resources get tailored columns and actions. |
| **Workloads** | Pod CPU/memory usage, logs, interactive exec, delete, evict, and port forwarding. Scale and rolling-restart Deployments, StatefulSets, and ReplicaSets. Trigger or suspend CronJobs. |
| **Config, network, storage, RBAC** | ConfigMaps, Secrets, HPAs, PDBs, ResourceQuotas, LimitRanges, Services, Ingresses, EndpointSlices, NetworkPolicies, PVs, PVCs, StorageClasses, ServiceAccounts, Roles, and bindings. |
| **Cluster operations** | Node cordon/uncordon, taints and details, namespace management, event browser, CRD and API resource discovery. |
| **YAML** | Read-only view, editing, server-side apply, dry-run validation, diff, copy, and export. Multi-document YAML is supported. |
| **Desktop experience** | Custom title bar, sidebar, right-hand inspector, command palette (`Cmd/Ctrl+K`), `Esc` to close details, system/light/dark themes, toasts, confirmation dialogs, and demo mode. |
| **Native terminal** | Logs and exec sessions are rendered by MyGo's `plugins/terminal` (Ghostty's libghostty-vt), with ANSI colors, search, copy, scrollback, and export. |

<p align="center">
  <img src="docs/screenshots/pods.png" alt="Pod list and inspector" width="49%">
  <img src="docs/screenshots/overview-dark.png" alt="Dark theme" width="49%">
</p>

> The application UI is currently in Chinese. The README is bilingual; UI internationalization is on the roadmap.

## Requirements

- **Go 1.27+**
- **Linux**: GTK 3 runtime libraries (required by MyGo's native UI)
- **Kubernetes**: any recent cluster. Optional: metrics-server for usage data, and RBAC permissions for `get`, `list`, `logs`, `exec`, and `portforward`.

MyGo `v0.10.0` is pinned in `go.mod`. Bun, npm, and a WebView runtime are **not** required.

## Getting started

### Run from source

```bash
# Clone the repository first, then:
cd k8s-z

make dev
# or: go tool mygo dev
```

MyGo watches `.go` files and rebuilds/restarts the app automatically.

If your shell has a broken `GOROOT`, clear it for the command:

```bash
env -u GOROOT make dev
```

### Build a package

```bash
make build
# or: go tool mygo build
```

Linux artifacts are written to `build/linux-amd64/`: the executable, desktop entry, `.deb`, `.rpm`, and `.tar.gz`. Run the binary with `./build/linux-amd64/k8s-z`.

## Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| `Cmd/Ctrl+K` | Command palette |
| `Cmd/Ctrl+O` | Import kubeconfig |
| `Cmd/Ctrl+N` | Create a resource from YAML |
| `Cmd/Ctrl+R` | Refresh the current page |
| `Cmd/Ctrl+,` | Open settings |
| `Esc` | Close the current detail/inspector panel |

## Data and security

- Kubeconfig files are read **only in the Go layer**. The UI never receives tokens, client keys, or raw kubeconfig contents.
- Each imported context is saved as a separate kubeconfig copy under `~/.config/K8s-Z/kubeconfigs/`, with mode `0600`.
- Removing a cluster deletes only the app's own copy; the original kubeconfig is never modified.
- Secret values are collapsed by default. YAML editing and apply are always explicit user actions.
- Every operation is subject to the API server's RBAC rules. Missing permissions produce readable errors instead of silent failures.

User data on Linux:

```text
~/.config/K8s-Z/
├── clusters.json          # cluster metadata, no credentials
├── kubeconfigs/*.yaml     # one copy per imported context, 0600
├── settings.json          # preferences
└── window-state.json      # window position and size (managed by MyGo)
```

## Project layout

```text
cmd/k8s-z/                  Application entry point
internal/app/               Native UI and application state
  app.go                    Lifecycle, windows, routing, refresh loop
  welcome.go                Welcome and kubeconfig import flow
  overview.go               Cluster overview and usage charts
  resource_page.go          Resource tables, filtering, sorting, context actions
  detail.go                 Inspector: overview, YAML, events, related resources
  yaml_page.go              YAML editing, apply, diff, export
  logs.go                   Pod logs and interactive exec
  events_page.go            Cluster event stream
  api_resources.go          API resource browser
  settings_page.go          Settings and cluster management
  actions.go                Mutations, delete/scale dialogs, port forwarding
  palette.go                Command palette
  overlays.go               Modal and dialog composition
  widgets.go, theme.go      Shared visual components and theming
  icons.go                  Embedded Lucide SVG icons
  demo.go                   Demo cluster data
  settings.go               Preference persistence
  assets/icons/             Lucide icons (ISC License)
internal/kube/              Kubernetes client layer
  config.go                 kubeconfig inspection, import, and storage
  discovery.go              API discovery and resource lookup
  table.go                  Table API and generic list fallback
  resource.go               CRUD, YAML apply, scale, restart, related objects
  logs.go, exec.go          Log streams, exec sessions, terminal plumbing
  portforward.go            Port-forward manager
  metrics.go                metrics-server integration
  events.go                 Event queries
  manager.go                Connection manager and client lifetimes
  errors.go                 User-facing error mapping
internal/model/             Shared data types between the client and UI
resources/icon.png          Application icon used by MyGo packaging
docs/screenshots/           README screenshots
mygo.json                   MyGo application manifest
Makefile                    Common development tasks
```

## Architecture

- **UI** — Built with MyGo's immediate-mode `ui` package. Each page is a pure view over `App` state; user actions mutate state through `Window.Update`.
- **Data access** — `internal/kube` wraps client-go. Resource lists prefer the Table API so server-defined columns and CRD printer columns are preserved; it falls back to generic JSON listing when a server does not support tables.
- **Concurrency** — Kubernetes calls and discovery run off the UI thread. Results are published through `Window.Update`, and generation counters discard responses that belong to a cluster, namespace, or selection the user has already left.
- **Lifecycle** — Log and exec sessions are tied to the selected detail panel and are closed when it closes. Active port forwards are stopped when the application exits.

## Development

### Tests

```bash
make test          # go test ./...
make race          # go test -race ./...
make vet           # go vet + MyGo UI checks
```

UI tests use `ui.NewTester`; they do not open a window. They cover the welcome page, demo mode, resource tables, filtering, the inspector, log/terminal empty states, settings, and the command palette. Screenshot output is written to `/tmp/opencode/*.png`.

### Integration tests (optional)

These tests are read-only unless explicitly noted, and require a kubeconfig:

```bash
K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  go test -tags integration ./internal/kube -run TestLiveCluster -v

K8S_Z_TEST_KUBECONFIG=/path/to/kubeconfig \
  K8S_Z_TEST_POD=some-pod \
  go test -tags integration ./internal/kube -run TestLiveLogsExec -v
```

`TestLiveApplyDryRun` performs a server-side dry-run; `TestLivePortForward` opens a local port. Both skip if the current account lacks permission.

### UI conventions

- Spacing follows a 4px grid, preferring multiples of 8: `4 / 8 / 12 / 16 / 24 / 32`.
- Main content padding: 24px. Card/panel padding: 16px. Modal padding: 24px.
- Section gap: 24px. Form field gap: 16px. Label-to-control gap: 8px. Button group gap: 12px.
- Related controls are grouped in a bordered or tinted container instead of floating on the main background.
- Global line height is 1.5× the font size. System text scaling is respected.

## Current limitations

The first release focuses on the core workflow. Planned for later:

- Helm release management
- Node drain
- Deployment rollout history/undo and image updates
- Prometheus-backed historical metrics
- UI internationalization (Chinese/English)
- Real-device verification on macOS and Windows (the code is cross-platform, but only Linux has been verified)

Logs, exec, and port forwarding require a reachable kubelet and the corresponding RBAC permissions. When a Pod or network path is unavailable, the UI shows a specific error.

## Contributing

Issues and pull requests are welcome. Before opening a PR:

1. Run `gofmt -w ./cmd ./internal`.
2. Run `make test` and `make vet`.
3. Keep commits focused and describe user-visible changes.
4. Add or update tests when behavior changes.

For bug reports, include the Kubernetes version, the operation that failed, and the error text shown in the UI. Never paste credentials or private kubeconfig contents.

## License

Copyright 2026 The K8s-Z Authors.

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for third-party attributions.

## Acknowledgements

- [MyGo](https://github.com/egoist/mygo) — MIT License
- [Kubernetes client-go](https://github.com/kubernetes/client-go) — Apache License 2.0
- [Lucide](https://lucide.dev) icons — ISC License, see `internal/app/assets/icons/LICENSE`
- libghostty-vt, provided by MyGo's terminal plugin

Kubernetes is a registered trademark of The Linux Foundation. K8s-Z is not affiliated with or endorsed by the Kubernetes project.
