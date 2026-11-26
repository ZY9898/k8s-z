package kube

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"

	"k8s-z/internal/model"
)

// PortForwardManager keeps the active forwards of the app.
type PortForwardManager struct {
	mu       sync.Mutex
	items    map[string]*forwardItem
	onChange func()
}

type forwardItem struct {
	info   model.PortForward
	stopCh chan struct{}
	once   sync.Once
}

// NewPortForwardManager creates an empty manager.
func NewPortForwardManager() *PortForwardManager {
	return &PortForwardManager{items: map[string]*forwardItem{}}
}

// SetOnChange sets a callback run after a forward's state changes. It is
// called from the goroutine that changed it.
func (m *PortForwardManager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// Start opens a forward to a pod or the pod behind a service.
func (m *PortForwardManager) Start(ctx context.Context, c *Cluster, opts model.PortForwardOptions) (model.PortForward, error) {
	ns := opts.Namespace
	if ns == "" {
		ns = c.Profile.Namespace
	}
	if ns == "" {
		ns = "default"
	}
	pod := opts.Pod
	if pod == "" && opts.Service != "" {
		var err error
		pod, err = c.podForService(ctx, ns, opts.Service)
		if err != nil {
			return model.PortForward{}, err
		}
	}
	if pod == "" {
		return model.PortForward{}, &Error{Message: "请选择 Pod 或 Service"}
	}
	if opts.RemotePort <= 0 {
		return model.PortForward{}, &Error{Message: "目标端口必须大于 0"}
	}
	address := opts.Address
	if address == "" {
		address = "127.0.0.1"
	}
	local := opts.LocalPort
	if local <= 0 {
		var err error
		local, err = freePort(address)
		if err != nil {
			return model.PortForward{}, FriendlyError(err)
		}
	}

	hostURL, err := url.Parse(c.Config.Host)
	if err != nil {
		return model.PortForward{}, FriendlyError(err)
	}
	path := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/portforward", url.PathEscape(ns), url.PathEscape(pod))
	serverURL := url.URL{Scheme: hostURL.Scheme, Host: hostURL.Host, Path: path}
	roundTripper, upgrader, err := spdy.RoundTripperFor(c.Config)
	if err != nil {
		return model.PortForward{}, FriendlyError(err)
	}
	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: roundTripper}, http.MethodPost, &serverURL)
	stopCh := make(chan struct{})
	readyCh := make(chan struct{})
	fw, err := portforward.NewOnAddresses(
		dialer,
		[]string{address},
		[]string{fmt.Sprintf("%d:%d", local, opts.RemotePort)},
		stopCh,
		readyCh,
		io.Discard,
		io.Discard,
	)
	if err != nil {
		return model.PortForward{}, FriendlyError(err)
	}
	item := &forwardItem{
		info: model.PortForward{
			ID:         randomID(),
			ClusterID:  c.Profile.ID,
			Namespace:  ns,
			Pod:        pod,
			Service:    opts.Service,
			LocalPort:  local,
			RemotePort: opts.RemotePort,
			State:      "starting",
			StartedAt:  time.Now(),
		},
		stopCh: stopCh,
	}
	m.mu.Lock()
	m.items[item.info.ID] = item
	m.mu.Unlock()

	errCh := make(chan error, 1)
	go func() {
		errCh <- fw.ForwardPorts()
	}()
	select {
	case <-readyCh:
		item.info.LocalPort = local
		if ports, err := fw.GetPorts(); err == nil && len(ports) > 0 {
			item.info.LocalPort = int(ports[0].Local)
		}
		m.update(item.info.ID, func(info *model.PortForward) {
			info.State = "active"
			info.LocalPort = item.info.LocalPort
		})
	case err := <-errCh:
		m.update(item.info.ID, func(info *model.PortForward) {
			info.State = "error"
			info.Error = FriendlyError(err).Error()
		})
		return item.info, FriendlyError(err)
	case <-time.After(15 * time.Second):
		close(stopCh)
		err := fmt.Errorf("端口转发启动超时")
		m.update(item.info.ID, func(info *model.PortForward) {
			info.State = "error"
			info.Error = err.Error()
		})
		return item.info, FriendlyError(err)
	case <-ctx.Done():
		close(stopCh)
		m.update(item.info.ID, func(info *model.PortForward) {
			info.State = "stopped"
		})
		return item.info, FriendlyError(ctx.Err())
	}

	go func() {
		err := <-errCh
		m.update(item.info.ID, func(info *model.PortForward) {
			if err != nil {
				info.State = "error"
				info.Error = FriendlyError(err).Error()
			} else {
				info.State = "stopped"
			}
		})
	}()
	m.mu.Lock()
	out := m.items[item.info.ID].info
	m.mu.Unlock()
	return out, nil
}

func (m *PortForwardManager) update(id string, fn func(*model.PortForward)) {
	m.mu.Lock()
	item := m.items[id]
	var changed func()
	if item != nil {
		fn(&item.info)
		changed = m.onChange
	}
	m.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// List returns the active forwards, optionally for one cluster.
func (m *PortForwardManager) List(clusterID string) []model.PortForward {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.PortForward, 0, len(m.items))
	for _, item := range m.items {
		if clusterID == "" || item.info.ClusterID == clusterID {
			out = append(out, item.info)
		}
	}
	return out
}

// Stop closes one forward.
func (m *PortForwardManager) Stop(id string) {
	m.mu.Lock()
	item := m.items[id]
	m.mu.Unlock()
	if item == nil {
		return
	}
	item.once.Do(func() { close(item.stopCh) })
	m.update(id, func(info *model.PortForward) { info.State = "stopped" })
	m.mu.Lock()
	delete(m.items, id)
	changed := m.onChange
	m.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// StopAll closes every forward, as the window closes.
func (m *PortForwardManager) StopAll() {
	m.mu.Lock()
	items := make([]*forwardItem, 0, len(m.items))
	for _, item := range m.items {
		items = append(items, item)
	}
	m.items = map[string]*forwardItem{}
	m.mu.Unlock()
	for _, item := range items {
		item.once.Do(func() { close(item.stopCh) })
	}
}

func (c *Cluster) podForService(ctx context.Context, namespace, service string) (string, error) {
	svc, err := c.Client.CoreV1().Services(namespace).Get(ctx, service, metav1.GetOptions{})
	if err != nil {
		return "", FriendlyError(err)
	}
	if len(svc.Spec.Selector) == 0 {
		return "", &Error{Message: "Service 没有 selector，无法定位 Pod"}
	}
	parts := make([]string, 0, len(svc.Spec.Selector))
	for k, v := range svc.Spec.Selector {
		parts = append(parts, k+"="+v)
	}
	pods, err := c.Client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: strings.Join(parts, ",")})
	if err != nil {
		return "", FriendlyError(err)
	}
	for _, p := range pods.Items {
		if p.Status.Phase == "Running" {
			return p.Name, nil
		}
	}
	if len(pods.Items) > 0 {
		return pods.Items[0].Name, nil
	}
	return "", &Error{Message: "Service 没有可用的 Pod"}
}

func freePort(address string) (int, error) {
	ln, err := net.Listen("tcp", address+":0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func randomID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
