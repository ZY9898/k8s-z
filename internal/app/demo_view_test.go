package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"
)

func demoTestApp(t *testing.T) *App {
	t.Helper()
	a := &App{
		settings:     defaultSettings(),
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
		demo:         true,
		currentID:    "demo",
		namespace:    "",
		resources:    demoResources(),
		allResources: demoResources(),
		clusters: []model.ClusterInfo{{
			Profile: model.Profile{ID: "demo", Name: "演示集群", Context: "demo", Server: "demo://local"},
			Status:  model.ConnectionStatus{State: "ok", Version: "v1.36.0", LatencyMS: 8},
		}},
	}
	store, err := kube.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.manager = kube.NewManager(store)
	a.forwards = kube.NewPortForwardManager()
	a.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	a.userData = t.TempDir()
	a.themeChoice = themeChoice(a.settings.Theme)
	a.refreshValue = float64(a.settings.RefreshSeconds)
	a.logTailValue = float64(a.settings.LogTailLines)
	return a
}

func saveTesterImage(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := os.MkdirAll("/tmp/opencode", 0o755); err != nil {
		return
	}
	f, err := os.Create("/tmp/opencode/" + name)
	if err != nil {
		return
	}
	defer f.Close()
	_ = png.Encode(f, tt.Image())
}

func TestDemoOverview(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/overview")
	a.activePath = "/overview"
	a.overview = demoOverview()
	a.metricSamples = demoMetricSamples()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("概览") {
		t.Fatalf("no overview title: %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-overview.png")
}

func TestDemoDeployments(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/apps/v1/deployments")
	a.activePath = "/r/apps/v1/deployments"
	a.currentRT = dr("apps", "v1", "deployments", "Deployment", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("Deployments") {
		t.Fatalf("no deployments title: %q", tt.Texts())
	}
	if !tt.HasText("web") {
		t.Fatalf("no web row: %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-deployments.png")
}

func TestDemoPodsWithInspector(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary = summary
	a.events = events
	a.related = related
	a.yamlOriginal = summary.YAML
	a.yamlBuffer = editorNew(summary.YAML)
	a.yamlState = editorState(a.yamlBuffer)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("Pods") {
		t.Fatalf("no pods title: %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-pods.png")
}

func editorNew(s string) *editor.Buffer { return editor.NewBuffer(s) }
func editorState(b *editor.Buffer) *editor.State {
	return &editor.State{Buffer: b, ReadOnly: true, LineNumbers: editor.LineNumbersOn, TabSize: 2}
}

func TestDemoSettings(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/settings")
	a.activePath = "/settings"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("设置") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-settings.png")
}

func TestDemoEvents(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/events")
	a.activePath = "/events"
	a.allEventRows = demoEvents()
	a.rebuildEvents()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("事件") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-events.png")
}

func TestDemoDarkOverview(t *testing.T) {
	a := demoTestApp(t)
	a.settings.Theme = "dark"
	a.router = ui.NewRouter("/overview")
	a.activePath = "/overview"
	a.overview = demoOverview()
	a.metricSamples = demoMetricSamples()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.SetDark(true)
	tt.Frame()
	saveTesterImage(t, tt, "demo-overview-dark.png")
}

func TestDemoCreate(t *testing.T) {
	a := demoTestApp(t)
	a.createRT = dr("apps", "v1", "deployments", "Deployment", true)
	a.createTemplate = defaultTemplate(a.createRT)
	a.createBuffer = editor.NewBuffer(a.createTemplate)
	a.createState = &editor.State{Buffer: a.createBuffer, LineNumbers: editor.LineNumbersOn, TabSize: 2}
	a.createTemplateName = "Deployment"
	a.router = ui.NewRouter("/create")
	a.activePath = "/create"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("创建资源") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-create.png")
}

func TestDemoImportModal(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/welcome")
	a.activePath = "/welcome"
	a.importOpen = true
	a.importStep = 1
	a.importPath = "/home/tom/.kube/config"
	a.importItems = []importItem{
		{Info: model.ContextInfo{Context: "prod", Server: "https://10.0.0.1:6443", AuthType: "Token", Namespace: "default", Current: true}, Selected: true},
		{Info: model.ContextInfo{Context: "staging", Server: "https://10.0.0.2:6443", AuthType: "Exec 插件", Warnings: []string{"凭据由外部命令提供: aws"}}, Selected: false},
	}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("导入 kubeconfig") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-import.png")
}

func TestDemoFlow(t *testing.T) {
	a := demoTestApp(t)
	a.clusters = nil
	a.currentID = ""
	a.demo = false
	a.resources = nil
	a.allResources = nil
	a.router = ui.NewRouter("/welcome")
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("查看演示"); err != nil {
		t.Fatalf("click demo: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("概览") || !tt.HasText("演示集群") {
		t.Fatalf("demo overview texts = %q", tt.Texts())
	}
	if err := tt.Click("Pods"); err != nil {
		t.Fatalf("click pods: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("web-7d9f8c6b5-x2k9p") {
		t.Fatalf("pods texts = %q", tt.Texts())
	}
	if err := tt.Click("web-7d9f8c6b5-x2k9p"); err != nil {
		t.Fatalf("click pod: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	t.Logf("state: rows=%d list=%v demo=%v rt=%s sel=%v pending=%v", len(a.rows), a.list != nil, a.demo, a.currentRT.Resource, a.hasSelection, tt.FramePending())
	if !tt.HasText("YAML") || !tt.HasText("容器") {
		t.Fatalf("inspector texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-flow-inspector.png")
}

func TestDemoLogsTab(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary, a.events, a.related = summary, events, related
	a.detailTab = 4
	a.log = &logPanel{Pod: row.Name, Namespace: row.Namespace, Follow: true, Timestamps: true, TailLines: 500, Err: "演示模式不连接真实集群；导入 kubeconfig 后可查看实时日志。"}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("日志不可用") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-logs-tab.png")
}

func TestDemoExecTab(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary, a.events, a.related = summary, events, related
	a.detailTab = 5
	a.exec = &execPanel{Pod: row.Name, Namespace: row.Namespace, Err: "演示模式不连接真实集群；导入 kubeconfig 后可进入容器终端。"}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("终端不可用") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-exec-tab.png")
}

func TestDemoFilter(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/apps/v1/deployments")
	a.activePath = "/r/apps/v1/deployments"
	a.currentRT = dr("apps", "v1", "deployments", "Deployment", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if len(a.rows) != 3 {
		t.Fatalf("rows = %d", len(a.rows))
	}
	if err := tt.Click("过滤资源"); err != nil {
		t.Fatal(err)
	}
	tt.Type("worker")
	tt.Frame()
	if len(a.rows) != 1 || a.rows[0].Name != "worker" {
		t.Fatalf("filtered rows = %+v", a.rows)
	}
}

func TestDemoPalette(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/overview")
	a.activePath = "/overview"
	a.overview = demoOverview()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("命令面板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.commandOpen || !tt.HasText("刷新当前页面") {
		t.Fatalf("palette texts = %q", tt.Texts())
	}
	tt.Type("事件")
	tt.Frame()
	if len(a.commandItems) == 0 {
		t.Fatal("no filtered commands")
	}
}

func TestDemoNarrowInspector(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary, a.events, a.related = summary, events, related
	a.yamlOriginal = summary.YAML
	a.yamlBuffer = editorNew(summary.YAML)
	a.yamlState = editorState(a.yamlBuffer)
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Pod") || !tt.HasText("概览") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-narrow-inspector.png")
}

func TestDemoThemeSwitch(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/settings")
	a.activePath = "/settings"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.settings.Theme != "dark" {
		t.Fatalf("theme = %q, want dark; texts=%q", a.settings.Theme, tt.Texts())
	}
}

func TestDemoDiffModal(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary, a.events, a.related = summary, events, related
	a.detailTab = 1
	a.yamlOriginal = summary.YAML
	a.yamlBuffer = editorNew(summary.YAML)
	a.yamlState = editorState(a.yamlBuffer)
	a.showDiff()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("YAML 差异") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-diff.png")
}

func TestDemoDeleteModal(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	a.openDelete(a.rows[0])
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("删除 Pod") || !tt.HasText("此操作无法撤销。") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-delete.png")
}

func TestDemoYAMLTab(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/r/_/v1/pods")
	a.activePath = "/r/_/v1/pods"
	a.currentRT = dr("", "v1", "pods", "Pod", true)
	a.list = demoList(a.currentRT)
	a.allRows = a.list.Rows
	a.rebuildRows()
	row := a.rows[0]
	a.hasSelection = true
	a.selectedRow = row
	summary, events, related := demoDetail(a.currentRT, row)
	a.summary, a.events, a.related = summary, events, related
	a.detailTab = 1
	a.yamlOriginal = summary.YAML
	a.yamlBuffer = editorNew(summary.YAML)
	a.yamlState = editorState(a.yamlBuffer)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("编辑") || !tt.HasText("差异") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-yaml-tab.png")
}

func TestDemoAPIResources(t *testing.T) {
	a := demoTestApp(t)
	a.router = ui.NewRouter("/api-resources")
	a.activePath = "/api-resources"
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("API 资源") || !tt.HasText("打开") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saveTesterImage(t, tt, "demo-api-resources.png")
}
