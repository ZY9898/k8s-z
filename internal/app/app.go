package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"k8s.io/client-go/rest"
	"k8s.io/klog/v2"

	"k8s-z/internal/kube"
	"k8s-z/internal/model"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// App is the window's state. The view reads it; handlers and background
// jobs change it through Window.Update.
type App struct {
	win          *mygo.Window
	manager      *kube.Manager
	forwards     *kube.PortForwardManager
	router       *ui.Router
	settings     Settings
	splitFirst   float32
	settingsPath string
	userData     string

	clusters   []model.ClusterInfo
	currentID  string
	demo       bool
	connecting bool
	connectErr string
	namespaces []string
	namespace  string

	resources    []model.ResourceType
	allResources []model.ResourceType
	resourceWarn string
	resourcesAt  time.Time

	currentRT         model.ResourceType
	list              *model.ResourceList
	allRows           []model.Row
	rows              []model.Row
	filter            string
	labelFilter       string
	statusFilter      string
	loading           bool
	loadingMore       bool
	listErr           error
	podMetricsWarning string
	listErrDetail     string
	lastRefresh       time.Time
	refreshGen        int
	continueToken     string
	totalLoaded       int

	eventRows     []model.Row
	allEventRows  []model.Row
	eventTable    *tableUI
	eventsLoading bool
	eventsErr     string
	eventsWarning string
	eventsGen     int
	eventType     string
	eventFilter   string

	apiTable  *tableUI
	apiFilter string

	selectedRow  model.Row
	hasSelection bool
	tableStates  map[string]*tableUI

	overview        overviewData
	overviewLoading bool
	overviewErr     string
	metricSamples   []metricSample

	detailTab     int
	detailLoading bool
	detailErr     error
	summary       *model.ResourceSummary
	events        []model.Event
	related       []model.RelatedGroup

	yamlState    *editor.State
	yamlBuffer   *editor.Buffer
	yamlOriginal string
	yamlEditing  bool
	yamlBusy     bool
	yamlErr      string
	secretReveal bool
	diffOpen     bool
	diffState    *editor.DiffState

	log  *logPanel
	exec *execPanel

	removeClusterID   string
	removeClusterOpen bool
	confirmOpen       bool
	confirmTitle      string
	confirmMessage    string
	confirmAction     func()
	themeChoice       string
	refreshValue      float64
	logTailValue      float64

	createRT           model.ResourceType
	createTemplate     string
	createTemplateName string
	createBuffer       *editor.Buffer
	createState        *editor.State
	createErr          string
	createBusy         bool

	pfOpen    bool
	pfTarget  model.Row
	pfService bool
	pfLocal   float64
	pfRemote  float64
	pfBusy    bool
	pfErr     string

	importOpen  bool
	importStep  int
	importPath  string
	importItems []importItem
	importBusy  bool
	importErr   string

	deleteOpen   bool
	deleteTarget model.Row
	deleteInput  string
	deleteBusy   bool
	deleteErr    string

	scaleOpen   bool
	scaleTarget model.Row
	scaleValue  float64
	scaleBusy   bool
	scaleErr    string

	commandOpen  bool
	commandAll   []commandItem
	paletteList  ui.ListState
	paletteSel   int
	commandQuery string
	commandItems []commandItem

	activePath     string
	pendingToasts  []ui.Toast
	crdSectionOpen bool
	clusterSelect  string
	nsSelect       string
	detailGen      int
	closed         atomic.Bool
}

type overviewData struct {
	Metrics      model.ClusterMetrics
	Nodes        []model.Row
	Pods         []model.Row
	Deployments  []model.Row
	Warnings     []model.Event
	NodesReady   int
	NodesTotal   int
	PodsRunning  int
	PodsPending  int
	PodsFailed   int
	DeploysReady int
	DeploysTotal int
	Namespaces   int
	Error        string
}

type metricSample struct {
	At  time.Time
	CPU int64
	Mem int64
}

type importItem struct {
	Info     model.ContextInfo
	Selected bool
}

type commandItem struct {
	Label  string
	Hint   string
	Icon   string
	Action func()
}

type tableUI struct {
	list        ui.ListState
	selected    int
	sort        ui.SortOrder
	appliedSort ui.SortOrder
}

type logPanel struct {
	Pod            string
	Namespace      string
	Container      string
	Containers     []string
	InitContainers []string
	Previous       bool
	Follow         bool
	Timestamps     bool
	TailLines      int64
	Search         string
	Term           *terminal.Terminal
	Session        *kube.LogSession
	Err            string
	Started        bool
	Busy           bool
	Cancel         context.CancelFunc
}

type execPanel struct {
	Pod        string
	Namespace  string
	Container  string
	Containers []string
	Command    string
	Term       *terminal.Terminal
	Session    *kube.ExecSession
	Err        string
	Started    bool
	Busy       bool
	Cancel     context.CancelFunc
}

// Run starts the desktop application.
func Run() {
	// client-go and its API discovery log warnings to stderr by default.
	// The app reports actionable failures in its own UI instead.
	klog.SetOutput(io.Discard)
	rest.SetDefaultWarningHandler(rest.NoWarnings{})
	// Keep dev runs and packaged builds on the same user data directory.
	mygo.App.SetName("K8s-Z")
	userData, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(userData, 0o700); err != nil {
		log.Fatal(err)
	}
	store, err := kube.NewStore(userData)
	if err != nil {
		log.Fatal(err)
	}
	settingsPath := filepath.Join(userData, "settings.json")
	settings := loadSettings(settingsPath)
	a := &App{
		manager:      kube.NewManager(store),
		forwards:     kube.NewPortForwardManager(),
		settings:     settings,
		settingsPath: settingsPath,
		userData:     userData,
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
		themeChoice:  themeChoice(settings.Theme),
		refreshValue: float64(settings.RefreshSeconds),
		logTailValue: float64(settings.LogTailLines),
	}
	a.forwards.SetOnChange(a.invalidate)
	a.router = ui.NewRouter("/welcome")
	a.loadClusters()

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { a.shutdown() })
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
		}
	})

	mygo.App.WhenReady(func() {
		a.setupMenu()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:          "K8s-Z",
			Width:          1440,
			Height:         900,
			MinWidth:       1100,
			MinHeight:      720,
			StateKey:       "main",
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 56,
			Content:        ui.View(a.view),
		})
		a.win.OnClosed(func() { a.shutdown() })
		a.bootstrap()
		a.startRefreshLoop()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *App) shutdown() {
	a.closed.Store(true)
	a.stopSessions()
	a.forwards.StopAll()
	_ = saveSettings(a.settingsPath, a.settings)
}

func (a *App) setupMenu() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "导入 kubeconfig…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { go a.openImportDialog() }},
			{Label: "创建资源…", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.router.Push("/create") }},
			mygo.Separator(),
			{Label: "刷新", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { a.refreshCurrent() }},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			{Label: "命令面板", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) { a.openPalette() }},
			{Label: "设置", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.router.Push("/settings") }},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "关于 K8s-Z", Click: func(*mygo.MenuItem, *mygo.Window) { go a.showAbout() }},
		}},
	})
	mygo.App.SetMenu(menu)
}

func (a *App) showAbout() {
	mygo.Dialog.Message(mygo.MessageOptions{
		Type:    mygo.MessageInfo,
		Title:   "K8s-Z",
		Message: "Kubernetes 管理桌面端",
		Detail:  "MyGo 原生 UI · client-go\n版本 " + mygo.App.Version(),
	})
}

func (a *App) view(c *ui.Context) {
	t := a.applyTheme(c)
	a.syncRoute()
	if !a.anyOverlay() {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.hasSelection {
				a.requestCloseDetail()
			}
		})
	}
	ui.Column(c).Fill().Background(t.Background).LineHeight(1.5).Children(func() {
		a.titleBar(c, t)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			if a.hasClusters() {
				a.sidebar(c, t)
			}
			a.main(c, t)
		})
		a.overlays(c, t)
		if len(a.pendingToasts) > 0 {
			for _, toast := range a.pendingToasts {
				c.AddToast(toast)
			}
			a.pendingToasts = nil
		}
	})
}

func (a *App) hasClusters() bool { return len(a.clusters) > 0 }

func (a *App) anyOverlay() bool {
	return a.importOpen || a.deleteOpen || a.scaleOpen || a.pfOpen || a.diffOpen || a.commandOpen || a.removeClusterOpen || a.confirmOpen
}

func (a *App) askConfirm(title, message string, fn func()) {
	a.confirmTitle = title
	a.confirmMessage = message
	a.confirmAction = fn
	a.confirmOpen = true
	a.invalidate()
}

func (a *App) invalidate() {
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *App) main(c *ui.Context, t *ui.Theme) {
	if !a.hasClusters() {
		ui.Column(c).Fill().Padding(t.Space(6)).Children(func() {
			a.router.View(c, func(r *ui.Route) {
				r.Title("K8s-Z")
				a.welcome(c, t)
			})
		})
		return
	}
	if a.connecting {
		cached := a.manager.Cached(a.currentID)
		if cached == nil || cached.Status().State != "ok" {
			a.connectingPage(c, t)
			return
		}
	}
	if a.connectErr != "" && a.router.Path() != "/settings" && a.router.Path() != "/welcome" {
		a.connectionErrorPage(c, t)
		return
	}
	content := func() {
		ui.Column(c).Grow(1).Padding(t.Space(6)).Children(func() {
			a.router.View(c, func(r *ui.Route) {
				switch {
				case r.Match("/overview"):
					r.Title("概览")
					a.overviewPage(c, t)
				case r.Match("/r/{group}/{version}/{resource}"):
					a.resourcePage(c, t, r)
				case r.Match("/events"):
					r.Title("事件")
					a.eventsPage(c, t)
				case r.Match("/api-resources"):
					r.Title("API 资源")
					a.apiResourcesPage(c, t)
				case r.Match("/forwards"):
					r.Title("端口转发")
					a.forwardsPage(c, t)
				case r.Match("/settings"):
					r.Title("设置")
					a.settingsPage(c, t)
				case r.Match("/create"):
					r.Title("创建资源")
					a.createPage(c, t)
				case r.Match("/welcome"):
					r.Title("欢迎")
					a.welcome(c, t)
				default:
					r.Title("概览")
					a.overviewPage(c, t)
				}
			})
		})
	}
	if a.hasSelection {
		width, _ := c.Size()
		total := width - a.settings.SidebarWidth
		if total < 1200 {
			// A narrow window gets the inspector as a full page rather than
			// squeezing the table and its filters into an unreadable strip.
			ui.Column(c).Fill().Padding(t.Space(6)).Children(func() { a.inspector(c, t) })
			return
		}
		a.splitFirst = total - a.settings.InspectorWidth
		if a.splitFirst < 560 {
			a.splitFirst = 560
		}
		if a.splitFirst > total-360 {
			a.splitFirst = total - 360
		}
		ui.Split(c, &a.splitFirst, content, func() {
			a.inspector(c, t)
		}).Fill()
	} else {
		content()
	}
}

func (a *App) titleBar(c *ui.Context, t *ui.Theme) {
	bar := c.TitleBar()
	height := bar.Height
	if height < 56 {
		height = 56
	}
	ui.Row(c).Height(height).Background(t.Surface).Padding(0, bar.Right+24, 0, bar.Left+24).DragWindow().AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			iconEl(c, "k8sz").FontSize(22).TextColor(t.Accent)
			ui.Text(c, "K8s-Z").FontSize(15).Bold()
		})
		if a.hasClusters() {
			if a.router.CanGoBack() {
				ui.Button(c, "").Children(func() { iconEl(c, "arrow-left") }).Label("后退").Tooltip("后退").OnClick(func() { a.router.Back() })
			}
			if a.router.CanGoForward() {
				ui.Button(c, "").Children(func() { iconEl(c, "arrow-right") }).Label("前进").Tooltip("前进").OnClick(func() { a.router.Forward() })
			}
		}
		ui.Spacer(c)
		if a.hasClusters() {
			a.clusterPicker(c, t)
			a.namespacePicker(c, t)
		}
		ui.Button(c, "").Children(func() { iconEl(c, "search") }).Label("命令面板").Tooltip("命令面板 (Cmd/Ctrl+K)").OnClick(func() { a.openPalette() })
		ui.Button(c, "").Children(func() { iconEl(c, "refresh-cw") }).Label("刷新").Tooltip("刷新").OnClick(func() { a.refreshCurrent() })
		ui.Button(c, "").Children(func() { iconEl(c, "settings") }).Label("设置").Tooltip("设置").OnClick(func() { a.router.Push("/settings") })
	})
	ui.Divider(c)
}

func (a *App) clusterPicker(c *ui.Context, t *ui.Theme) {
	if len(a.clusters) == 0 {
		return
	}
	names, current := a.clusterChoices()
	if a.clusterSelect == "" || !containsString(names, a.clusterSelect) {
		a.clusterSelect = current
	}
	ui.Select(c, &a.clusterSelect, names).Label("集群").Width(192).Changed()
	if a.clusterSelect != current {
		for _, cl := range a.clusters {
			if a.clusterDisplay(cl) == a.clusterSelect {
				a.switchCluster(cl.ID)
				break
			}
		}
	}
	state := "unknown"
	if cl := a.clusterInfo(a.currentID); cl != nil {
		state = cl.Status.State
	}
	a.statusDot(c, t, state)
}

func (a *App) clusterChoices() ([]string, string) {
	names := make([]string, 0, len(a.clusters))
	current := ""
	for _, cl := range a.clusters {
		name := a.clusterDisplay(cl)
		names = append(names, name)
		if cl.ID == a.currentID {
			current = name
		}
	}
	if current == "" && len(names) > 0 {
		current = names[0]
	}
	return names, current
}

func (a *App) clusterDisplay(cl model.ClusterInfo) string {
	name := cl.Name
	if name == "" {
		name = cl.Context
	}
	same := 0
	for _, other := range a.clusters {
		otherName := other.Name
		if otherName == "" {
			otherName = other.Context
		}
		if otherName == name {
			same++
		}
	}
	if same > 1 {
		return name + " · " + cl.Context
	}
	return name
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func (a *App) namespacePicker(c *ui.Context, t *ui.Theme) {
	names := []string{"全部命名空间"}
	if a.namespace != "" {
		names = append(names, a.namespace)
	}
	for _, ns := range a.namespaces {
		if ns != a.namespace {
			names = append(names, ns)
		}
	}
	if a.nsSelect == "" || !containsString(names, a.nsSelect) {
		a.nsSelect = a.namespaceChoice()
	}
	ui.Select(c, &a.nsSelect, names).Label("命名空间").Width(168).Changed()
	if a.nsSelect != a.namespaceChoice() {
		if a.nsSelect == "全部命名空间" {
			a.namespace = ""
		} else {
			a.namespace = a.nsSelect
		}
		if a.currentID != "" {
			a.settings.Namespaces[a.currentID] = a.namespace
			a.saveSettings()
		}
		a.clearList()
		a.reloadCurrent()
	}
}

func (a *App) namespaceChoice() string {
	if a.namespace == "" {
		return "全部命名空间"
	}
	return a.namespace
}

func (a *App) statusDot(c *ui.Context, t *ui.Theme, state string) {
	color := t.TextMuted
	switch state {
	case "ok":
		color = t.Success
	case "connecting":
		color = t.Warning
	case "error":
		color = t.Danger
	}
	ui.Box(c).Size(8, 8).Radius(4).Background(color).Tooltip("连接状态: " + stateLabel(state))
}

func stateLabel(state string) string {
	switch state {
	case "ok":
		return "已连接"
	case "connecting":
		return "连接中"
	case "error":
		return "连接失败"
	default:
		return "未连接"
	}
}

func (a *App) sidebar(c *ui.Context, t *ui.Theme) {
	page := a.router.Path()
	ui.Sidebar(c, &page, func() {
		ui.SidebarSection(c, "集群", nil, func() {
			ui.SidebarItem(c, "/overview", icon("layout-dashboard"), "概览")
			ui.SidebarItem(c, "/events", icon("activity"), "事件")
			fw := ui.SidebarItem(c, "/forwards", icon("network"), "端口转发")
			if n := len(a.forwards.List(a.currentID)); n > 0 {
				fw.Children(func() { ui.Badge(c, fmt.Sprint(n)) })
			}
		})
		ui.SidebarSection(c, "工作负载", nil, func() {
			a.sidebarResource(c, "pods", "Pods")
			a.sidebarResource(c, "deployments", "Deployments")
			a.sidebarResource(c, "statefulsets", "StatefulSets")
			a.sidebarResource(c, "daemonsets", "DaemonSets")
			a.sidebarResource(c, "replicasets", "ReplicaSets")
			a.sidebarResource(c, "jobs", "Jobs")
			a.sidebarResource(c, "cronjobs", "CronJobs")
		})
		ui.SidebarSection(c, "配置", nil, func() {
			a.sidebarResource(c, "configmaps", "ConfigMaps")
			a.sidebarResource(c, "secrets", "Secrets")
			a.sidebarResource(c, "horizontalpodautoscalers", "HPA")
			a.sidebarResource(c, "poddisruptionbudgets", "PDB")
			a.sidebarResource(c, "resourcequotas", "ResourceQuotas")
			a.sidebarResource(c, "limitranges", "LimitRanges")
		})
		ui.SidebarSection(c, "网络", nil, func() {
			a.sidebarResource(c, "services", "Services")
			a.sidebarResource(c, "ingresses", "Ingresses")
			a.sidebarResource(c, "endpointslices", "EndpointSlices")
			a.sidebarResource(c, "networkpolicies", "NetworkPolicies")
		})
		ui.SidebarSection(c, "存储", nil, func() {
			a.sidebarResource(c, "persistentvolumeclaims", "PVCs")
			a.sidebarResource(c, "persistentvolumes", "PVs")
			a.sidebarResource(c, "storageclasses", "StorageClasses")
		})
		ui.SidebarSection(c, "访问控制", nil, func() {
			a.sidebarResource(c, "serviceaccounts", "ServiceAccounts")
			a.sidebarResource(c, "roles", "Roles")
			a.sidebarResource(c, "rolebindings", "RoleBindings")
			a.sidebarResource(c, "clusterroles", "ClusterRoles")
			a.sidebarResource(c, "clusterrolebindings", "ClusterRoleBindings")
		})
		ui.SidebarSection(c, "集群", nil, func() {
			a.sidebarResource(c, "nodes", "Nodes")
			a.sidebarResource(c, "namespaces", "Namespaces")
			a.sidebarResource(c, "customresourcedefinitions", "CRDs")
			ui.SidebarItem(c, "/api-resources", icon("braces"), "API 资源")
		})
		ui.SidebarSection(c, "自定义资源", &a.crdSectionOpen, func() {
			a.sidebarCustomResources(c)
		})
		ui.SidebarSection(c, "应用", nil, func() {
			ui.SidebarItem(c, "/settings", icon("settings"), "设置")
		})
	}).Width(a.settings.SidebarWidth).Padding(t.Space(4)).Changed()
	if page != a.router.Path() {
		a.router.Push(page)
	}
	ui.Divider(c)
}

func (a *App) sidebarResource(c *ui.Context, resource, label string) {
	rt, ok := a.findResource(resource)
	if !ok {
		return
	}
	name, _ := resourceIcon(rt.Kind, rt.Resource)
	ui.SidebarItem(c, a.resourcePath(rt), icon(name), label)
}

func (a *App) sidebarCustomResources(c *ui.Context) {
	for _, rt := range a.allResources {
		if rt.Preferred && !isBuiltinResource(rt.Resource) {
			ui.SidebarItem(c, a.resourcePath(rt), icon("puzzle"), kindLabel(rt.Kind))
		}
	}
}

func isBuiltinResource(resource string) bool {
	switch resource {
	case "pods", "deployments", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs",
		"configmaps", "secrets", "horizontalpodautoscalers", "poddisruptionbudgets", "resourcequotas", "limitranges",
		"services", "ingresses", "endpointslices", "networkpolicies", "persistentvolumes", "persistentvolumeclaims",
		"storageclasses", "serviceaccounts", "roles", "rolebindings", "clusterroles", "clusterrolebindings",
		"nodes", "namespaces", "events", "customresourcedefinitions":
		return true
	}
	return false
}

func (a *App) resourcePath(rt model.ResourceType) string {
	group := rt.Group
	if group == "" {
		group = "_"
	}
	return fmt.Sprintf("/r/%s/%s/%s", group, rt.Version, rt.Resource)
}

func (a *App) findResource(resource string) (model.ResourceType, bool) {
	for _, rt := range a.resources {
		if rt.Resource == resource {
			return rt, true
		}
	}
	return model.ResourceType{}, false
}

func (a *App) filterResource(resource string) model.ResourceType {
	rt, ok := a.findResource(resource)
	if ok {
		return rt
	}
	for _, r := range a.resources {
		if strings.EqualFold(r.Kind, resource) {
			return r
		}
	}
	return model.ResourceType{Group: "", Version: "v1", Resource: resource, Namespaced: true}
}

func (a *App) bootstrap() {
	a.loadClusters()
	if len(a.clusters) == 0 {
		a.router.Replace("/welcome")
		return
	}
	id := a.settings.LastCluster
	if _, ok := a.manager.Profile(id); !ok {
		id = a.clusters[0].ID
	}
	a.switchCluster(id)
}

func (a *App) loadClusters() {
	profiles := a.manager.Profiles()
	out := make([]model.ClusterInfo, 0, len(profiles))
	for _, p := range profiles {
		info := model.ClusterInfo{Profile: p, Status: model.ConnectionStatus{State: "unknown"}}
		if c := a.manager.Cached(p.ID); c != nil {
			info.Status = c.Status()
		}
		out = append(out, info)
	}
	if a.demo {
		out = append([]model.ClusterInfo{{Profile: model.Profile{ID: "demo", Name: "演示集群", Context: "demo", Server: "demo://local", AuthType: "演示"}, Status: model.ConnectionStatus{State: "ok", Version: "v1.36.0"}}}, out...)
	}
	a.clusters = out
}

func (a *App) clusterInfo(id string) *model.ClusterInfo {
	for i := range a.clusters {
		if a.clusters[i].ID == id {
			return &a.clusters[i]
		}
	}
	return nil
}

func (a *App) currentProfile() model.Profile {
	if info := a.clusterInfo(a.currentID); info != nil {
		return info.Profile
	}
	if p, ok := a.manager.Profile(a.currentID); ok {
		return p
	}
	return model.Profile{}
}

func (a *App) switchCluster(id string) {
	if id == "" {
		return
	}
	if id == "demo" {
		a.demo = true
		a.currentID = id
		a.settings.LastCluster = ""
		a.clusterSelect = ""
		a.nsSelect = ""
		a.namespace = ""
		a.nsSelect = "全部命名空间"
		a.connectErr = ""
		a.connecting = false
		a.clearList()
		a.clearDetail()
		a.allResources = demoResources()
		a.resources = demoResources()
		a.overview = demoOverview()
		a.metricSamples = demoMetricSamples()
		a.overviewLoading = false
		a.overviewErr = ""
		a.allEventRows = demoEvents()
		a.rebuildEvents()
		a.eventsLoading = false
		a.eventsErr = ""
		a.eventsWarning = ""
		a.loadClusters()
		a.router.Replace("/overview")
		a.invalidate()
		a.loadOverview(nil)
		return
	}
	if id == a.currentID {
		if c := a.manager.Cached(id); c != nil && c.Status().State == "ok" {
			return
		}
	}
	a.demo = false
	a.stopSessions()
	a.currentID = id
	a.settings.LastCluster = id
	a.clusterSelect = ""
	a.nsSelect = ""
	if ns, ok := a.settings.Namespaces[id]; ok {
		a.namespace = ns
	} else {
		if p, ok := a.manager.Profile(id); ok && p.Namespace != "" {
			a.namespace = p.Namespace
		} else {
			a.namespace = "default"
		}
	}
	a.saveSettings()
	a.connectErr = ""
	a.connecting = true
	a.clearList()
	a.clearDetail()
	a.overview = overviewData{}
	a.metricSamples = nil
	a.overviewLoading = false
	a.overviewErr = ""
	a.allEventRows = nil
	a.eventRows = nil
	a.eventsLoading = false
	a.eventsErr = ""
	a.eventsWarning = ""
	a.router.Replace("/overview")
	a.invalidate()
	go a.connect(id)
}

func (a *App) connect(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := a.manager.Connect(ctx, id)
	a.update(func() {
		a.loadClusters()
		a.connecting = false
		if err != nil {
			a.connectErr = kube.FriendlyError(err).Error()
			a.invalidate()
			return
		}
		a.connectErr = ""
		a.namespace = a.namespaceFor(id)
		go a.afterConnect(c)
		a.invalidate()
	})
}

func (a *App) afterConnect(c *kube.Cluster) {
	a.loadNamespaces(c)
	a.loadResources(c)
	a.loadOverview(c)
}

func (a *App) loadNamespaces(c *kube.Cluster) {
	if c == nil || c.Client == nil || c.Status().State != "ok" {
		return
	}
	id := c.Profile.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ns, err := c.Client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
		if err != nil {
			return
		}
		names := make([]string, 0, len(ns.Items))
		for _, n := range ns.Items {
			names = append(names, n.Name)
		}
		sort.Strings(names)
		a.update(func() {
			if a.currentID != id {
				return
			}
			a.namespaces = names
			a.invalidate()
		})
	}()
}

func (a *App) namespaceFor(id string) string {
	if ns, ok := a.settings.Namespaces[id]; ok {
		return ns
	}
	if p, ok := a.manager.Profile(id); ok && p.Namespace != "" {
		return p.Namespace
	}
	return "default"
}

func (a *App) loadResources(c *kube.Cluster) {
	if a.demo {
		a.allResources = demoResources()
		a.resources = demoResources()
		a.invalidate()
		return
	}
	if c == nil || c.Client == nil || c.Status().State != "ok" {
		return
	}
	id := c.Profile.ID
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	all, warn, err := c.Resources(ctx)
	a.update(func() {
		if a.currentID != id {
			return
		}
		if err != nil {
			a.resourceWarn = kube.FriendlyError(err).Error()
			a.invalidate()
			return
		}
		a.allResources = all
		preferred := make([]model.ResourceType, 0, len(all))
		for _, rt := range all {
			if rt.Preferred {
				preferred = append(preferred, rt)
			}
		}
		a.resources = preferred
		a.resourceWarn = warn
		a.resourcesAt = time.Now()
		a.invalidate()
		a.reloadCurrent()
	})
}

func (a *App) syncRoute() {
	path := a.router.Path()
	if path == a.activePath {
		return
	}
	a.activePath = path
	a.handleRoute(path)
}

func (a *App) handleRoute(path string) {
	if strings.HasPrefix(path, "/r/") {
		parts := strings.Split(strings.TrimPrefix(path, "/r/"), "/")
		if len(parts) >= 3 {
			group := parts[0]
			if group == "_" {
				group = ""
			}
			rt, ok := a.resolveResource(group, parts[1], parts[2])
			if !ok {
				a.listErr = kube.FriendlyError(fmt.Errorf("资源类型不可用: %s", parts[2]))
				a.listErrDetail = ""
				return
			}
			if a.tableKey(a.currentRT) != a.tableKey(rt) {
				a.clearList()
				a.clearDetail()
				a.currentRT = rt
			}
			a.loadList(false)
			return
		}
	}
	a.clearDetail()
	switch {
	case path == "/overview":
		a.loadOverview(nil)
	case path == "/events":
		a.loadEvents()
	case path == "/welcome":
		a.clearList()
	case path == "/settings", path == "/api-resources", path == "/forwards", path == "/create":
		a.clearList()
	}
}

func (a *App) resolveResource(group, version, resource string) (model.ResourceType, bool) {
	for _, rt := range a.resources {
		if rt.Group == group && rt.Version == version && rt.Resource == resource {
			return rt, true
		}
	}
	for _, rt := range a.allResources {
		if rt.Group == group && rt.Version == version && rt.Resource == resource {
			return rt, true
		}
	}
	return model.ResourceType{}, false
}

func (a *App) reloadCurrent() {
	a.refreshCurrent()
}

func (a *App) refreshCurrent() {
	if a.currentID == "" {
		return
	}
	switch a.router.Path() {
	case "/overview":
		a.loadOverview(nil)
	case "/events":
		a.loadEvents()
	default:
		if strings.HasPrefix(a.router.Path(), "/r/") {
			a.loadList(false)
		}
	}
}

func (a *App) startRefreshLoop() {
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if a.closed.Load() {
				return
			}
			a.update(func() {
				if a.closed.Load() || a.settings.RefreshSeconds <= 0 {
					return
				}
				if time.Since(a.lastRefresh) < time.Duration(a.settings.RefreshSeconds)*time.Second {
					return
				}
				a.refreshCurrent()
			})
		}
	}()
}

func (a *App) saveSettings() {
	_ = saveSettings(a.settingsPath, a.settings)
}

func (a *App) clearList() {
	a.refreshGen++
	a.list = nil
	a.allRows = nil
	a.rows = nil
	a.loading = false
	a.listErr = nil
	a.listErrDetail = ""
	a.podMetricsWarning = ""
	a.continueToken = ""
	a.totalLoaded = 0
}

func (a *App) requestCloseDetail() {
	if a.yamlEditing && a.yamlBuffer != nil && a.yamlBuffer.String() != a.yamlOriginal {
		a.askConfirm("放弃未保存的 YAML 修改？", "详情面板中的修改还没有 apply。", func() { a.clearDetail() })
		return
	}
	a.clearDetail()
	a.invalidate()
}

func (a *App) clearDetail() {
	a.detailGen++
	a.hasSelection = false
	a.selectedRow = model.Row{}
	a.summary = nil
	a.events = nil
	a.related = nil
	a.detailErr = nil
	a.detailLoading = false
	a.yamlState = nil
	a.yamlBuffer = nil
	a.yamlOriginal = ""
	a.yamlEditing = false
	a.yamlErr = ""
	a.diffOpen = false
	a.diffState = nil
	a.detailTab = 0
	a.stopSessions()
}

func (a *App) stopSessions() {
	if a.log != nil {
		if a.log.Term != nil {
			_ = a.log.Term.Close()
		}
		if a.log.Session != nil {
			_ = a.log.Session.Close()
		}
		a.log = nil
	}
	if a.exec != nil {
		if a.exec.Term != nil {
			_ = a.exec.Term.Close()
		}
		if a.exec.Session != nil {
			_ = a.exec.Session.Close()
		}
		a.exec = nil
	}
}
