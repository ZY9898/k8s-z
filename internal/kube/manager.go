package kube

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"

	"k8s-z/internal/model"
)

// Manager owns the imported clusters and their lazily created clients.
type Manager struct {
	store *Store

	mu       sync.RWMutex
	clusters map[string]*Cluster
}

// Cluster holds the clients of one connected cluster.
type Cluster struct {
	Profile model.Profile

	Config        *rest.Config
	HTTP          *http.Client
	Client        kubernetes.Interface
	Dynamic       dynamic.Interface
	Discovery     discovery.DiscoveryInterface
	MetricsClient metricsclient.Interface
	Mapper        meta.RESTMapper

	mu               sync.RWMutex
	resources        []model.ResourceType
	resourcesAt      time.Time
	discoveryWarning string
	status           model.ConnectionStatus
	rbac             *rbacCache
}

// NewManager creates a manager over store.
func NewManager(store *Store) *Manager {
	return &Manager{store: store, clusters: map[string]*Cluster{}}
}

// Store returns the kubeconfig store.
func (m *Manager) Store() *Store { return m.store }

// Profiles returns the imported profiles.
func (m *Manager) Profiles() []model.Profile { return m.store.Profiles() }

// Profile returns one profile.
func (m *Manager) Profile(id string) (model.Profile, bool) { return m.store.Profile(id) }

// Remove forgets a cluster and deletes its stored kubeconfig.
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	delete(m.clusters, id)
	m.mu.Unlock()
	return m.store.Remove(id)
}

// Connect returns a connected cluster, creating its clients if needed.
func (m *Manager) Connect(ctx context.Context, id string) (*Cluster, error) {
	m.mu.RLock()
	c := m.clusters[id]
	m.mu.RUnlock()
	if c != nil && c.Discovery != nil {
		if err := c.check(ctx); err != nil {
			return c, err
		}
		m.store.Touch(id)
		return c, nil
	}
	if c != nil {
		m.Invalidate(id)
	}

	p, ok := m.store.Profile(id)
	if !ok {
		return nil, FriendlyError(fmt.Errorf("集群不存在，请重新导入 kubeconfig"))
	}
	c, err := openCluster(ctx, p)
	if err != nil {
		m.setFailed(p, err)
		return nil, err
	}
	m.mu.Lock()
	if existing := m.clusters[id]; existing != nil {
		c = existing
	} else {
		m.clusters[id] = c
	}
	m.mu.Unlock()
	m.store.Touch(id)
	return c, nil
}

// Cached returns a connected cluster without touching the network.
func (m *Manager) Cached(id string) *Cluster {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.clusters[id]
}

// SetLastUsed records that a profile was selected.
func (m *Manager) SetLastUsed(id string) { m.store.Touch(id) }

// Invalidate forgets a cached connection, so the next Connect reads the
// kubeconfig again.
func (m *Manager) Invalidate(id string) {
	m.mu.Lock()
	delete(m.clusters, id)
	m.mu.Unlock()
}

func (m *Manager) setFailed(p model.Profile, err error) {
	c := &Cluster{Profile: p}
	c.setStatus(func(s *model.ConnectionStatus) {
		s.State = "error"
		s.Error = FriendlyError(err).Error()
		s.CheckedAt = time.Now()
	})
	m.mu.Lock()
	m.clusters[p.ID] = c
	m.mu.Unlock()
}

func openCluster(ctx context.Context, p model.Profile) (*Cluster, error) {
	start := time.Now()
	loading := &clientcmd.ClientConfigLoadingRules{ExplicitPath: p.File}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: p.Context}
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loading, overrides)
	cfg, err := cc.ClientConfig()
	if err != nil {
		return nil, FriendlyError(err)
	}
	cfg.QPS = 80
	cfg.Burst = 160
	cfg.UserAgent = "k8s-z/0.1.0"
	cfg.Timeout = 0
	if cfg.Proxy == nil {
		cfg.Proxy = http.ProxyFromEnvironment
	}
	httpClient, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, FriendlyError(fmt.Errorf("创建 HTTP 客户端: %w", err))
	}
	client, err := kubernetes.NewForConfigAndClient(cfg, httpClient)
	if err != nil {
		return nil, FriendlyError(err)
	}
	dyn, err := dynamic.NewForConfigAndClient(cfg, httpClient)
	if err != nil {
		return nil, FriendlyError(err)
	}
	disc, err := discovery.NewDiscoveryClientForConfigAndClient(cfg, httpClient)
	if err != nil {
		return nil, FriendlyError(err)
	}
	metrics, _ := metricsclient.NewForConfigAndClient(cfg, httpClient)

	c := &Cluster{
		Profile:       p,
		Config:        cfg,
		HTTP:          httpClient,
		Client:        client,
		Dynamic:       dyn,
		Discovery:     disc,
		MetricsClient: metrics,
		rbac:          newRBACCache(),
	}
	c.setStatus(func(s *model.ConnectionStatus) {
		s.State = "connecting"
		s.CheckedAt = start
	})
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// check verifies the API server and refreshes discovery.
func (c *Cluster) check(ctx context.Context) error {
	start := time.Now()
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	v, err := c.Discovery.ServerVersion()
	if err != nil {
		c.setStatus(func(s *model.ConnectionStatus) {
			s.State = "error"
			s.Error = FriendlyError(err).Error()
			s.CheckedAt = time.Now()
		})
		return FriendlyError(err)
	}
	latency := time.Since(start).Milliseconds()
	// Discovery may be partially broken (an aggregated API down); that is
	// still a usable cluster, so keep the connection and show the warning.
	_ = c.refreshResources(checkCtx)
	c.setStatus(func(s *model.ConnectionStatus) {
		s.State = "ok"
		s.Version = v.GitVersion
		s.LatencyMS = latency
		s.Error = ""
		s.CheckedAt = time.Now()
	})
	return nil
}

// Status returns the last connection status.
func (c *Cluster) Status() model.ConnectionStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (c *Cluster) setStatus(fn func(*model.ConnectionStatus)) {
	c.mu.Lock()
	fn(&c.status)
	c.mu.Unlock()
}

// RefreshDiscovery forces a discovery refresh.
func (c *Cluster) RefreshDiscovery(ctx context.Context) error {
	c.mu.Lock()
	c.resourcesAt = time.Time{}
	c.mu.Unlock()
	return c.refreshResources(ctx)
}

// DiscoveryWarning returns a non-fatal discovery error.
func (c *Cluster) DiscoveryWarning() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.discoveryWarning
}

// RESTMapper returns the cached REST mapper, refreshing it if needed.
func (c *Cluster) RESTMapper(ctx context.Context) (meta.RESTMapper, error) {
	c.mu.RLock()
	mapper := c.Mapper
	c.mu.RUnlock()
	if mapper != nil {
		return mapper, nil
	}
	if err := c.refreshResources(ctx); err != nil {
		return nil, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Mapper, nil
}

func (c *Cluster) refreshResources(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	groups, resources, err := c.Discovery.ServerGroupsAndResources()
	warning := ""
	if err != nil {
		warning = FriendlyError(err).Error()
	}
	if len(resources) == 0 && err != nil {
		return FriendlyError(err)
	}
	preferred := map[string]string{"": "v1"}
	for _, g := range groups {
		preferred[g.Name] = g.PreferredVersion.Version
	}
	groupIndex := map[string]*restmapper.APIGroupResources{}
	groupResources := make([]*restmapper.APIGroupResources, 0, len(groups)+1)
	for _, g := range groups {
		gr := &restmapper.APIGroupResources{Group: *g, VersionedResources: map[string][]metav1.APIResource{}}
		groupIndex[g.Name] = gr
		groupResources = append(groupResources, gr)
	}
	seen := map[string]bool{}
	list := make([]model.ResourceType, 0, len(resources))
	for _, rl := range resources {
		gv, err := schema.ParseGroupVersion(rl.GroupVersion)
		if err != nil {
			continue
		}
		if gr := groupIndex[gv.Group]; gr != nil {
			gr.VersionedResources[gv.Version] = rl.APIResources
		}
		for _, r := range rl.APIResources {
			if strings.Contains(r.Name, "/") || !hasVerb(r.Verbs, "list") {
				continue
			}
			key := gv.Group + "/" + gv.Version + "/" + r.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			list = append(list, model.ResourceType{
				Group:       gv.Group,
				Version:     gv.Version,
				Resource:    r.Name,
				Kind:        r.Kind,
				Verbs:       r.Verbs,
				ShortNames:  r.ShortNames,
				Categories:  r.Categories,
				Namespaced:  r.Namespaced,
				Preferred:   preferred[gv.Group] == gv.Version,
				APIVersion:  rl.GroupVersion,
				GroupPretty: groupPretty(gv.Group),
			})
		}
	}
	mapper := restmapper.NewDiscoveryRESTMapper(groupResources)
	c.mu.Lock()
	c.resources = list
	c.resourcesAt = time.Now()
	c.discoveryWarning = warning
	c.Mapper = mapper
	c.mu.Unlock()
	return nil
}

func hasVerb(verbs []string, verb string) bool {
	for _, v := range verbs {
		if v == verb {
			return true
		}
	}
	return false
}

func groupPretty(g string) string {
	if g == "" {
		return "core"
	}
	return g
}
