package kube

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"k8s-z/internal/model"
)

// Store keeps imported kubeconfig contexts under the app's user data
// directory. A copy of each context is written as its own kubeconfig, so
// that removing one cluster never touches another, and the metadata file
// holds no credentials.
type Store struct {
	mu       sync.RWMutex
	dir      string
	profiles map[string]model.Profile
	order    []string
}

// NewStore opens or creates the store in dir.
func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir, profiles: map[string]model.Profile{}}
	if err := os.MkdirAll(filepath.Join(dir, "kubeconfigs"), 0o700); err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(s.profilesPath()); err == nil {
		var list []model.Profile
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("读取集群列表: %w", err)
		}
		for _, p := range list {
			if p.ID == "" {
				continue
			}
			if _, err := os.Stat(p.File); err != nil {
				// Keep the profile visible with a broken file? No: a missing
				// file can only be fixed by importing again.
				continue
			}
			s.profiles[p.ID] = p
			s.order = append(s.order, p.ID)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// Dir returns the store's directory.
func (s *Store) Dir() string { return s.dir }

func (s *Store) profilesPath() string { return filepath.Join(s.dir, "clusters.json") }

// Profiles returns the imported clusters, most recently used first.
func (s *Store) Profiles() []model.Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Profile, 0, len(s.profiles))
	for _, id := range s.order {
		if p, ok := s.profiles[id]; ok {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].LastUsedAt.After(out[j].LastUsedAt)
	})
	return out
}

// Profile returns one profile.
func (s *Store) Profile(id string) (model.Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profiles[id]
	return p, ok
}

// DefaultPath returns the first existing kubeconfig from KUBECONFIG or
// ~/.kube/config.
func DefaultPath() string {
	if env := os.Getenv("KUBECONFIG"); env != "" {
		for _, p := range filepath.SplitList(env) {
			if p == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(home, ".kube", "config")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// InspectFile parses path and describes its contexts without importing
// anything.
func InspectFile(path string) ([]model.ContextInfo, error) {
	cfg, err := loadKubeconfig(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]model.ContextInfo, 0, len(names))
	for _, name := range names {
		ctx := cfg.Contexts[name]
		if ctx == nil {
			continue
		}
		info := model.ContextInfo{
			Context:   name,
			Cluster:   ctx.Cluster,
			User:      ctx.AuthInfo,
			Namespace: ctx.Namespace,
			Current:   name == cfg.CurrentContext,
		}
		if c := cfg.Clusters[ctx.Cluster]; c != nil {
			info.Server = c.Server
			if c.InsecureSkipTLSVerify {
				info.Warnings = append(info.Warnings, "已关闭 TLS 证书校验")
			}
			if c.ProxyURL != "" {
				info.Warnings = append(info.Warnings, "使用 kubeconfig 代理: "+c.ProxyURL)
			}
		} else {
			info.Warnings = append(info.Warnings, "缺少集群配置: "+ctx.Cluster)
		}
		if u := cfg.AuthInfos[ctx.AuthInfo]; u != nil {
			info.AuthType = authType(u)
			if u.Exec != nil {
				info.Warnings = append(info.Warnings, "凭据由外部命令提供: "+u.Exec.Command)
			}
			if u.TokenFile != "" {
				info.Warnings = append(info.Warnings, "token 来自文件: "+u.TokenFile)
			}
		} else {
			info.AuthType = "匿名"
			info.Warnings = append(info.Warnings, "缺少用户凭据: "+ctx.AuthInfo)
		}
		out = append(out, info)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("kubeconfig 中没有 context")
	}
	return out, nil
}

func loadKubeconfig(path string) (*clientcmdapi.Config, error) {
	if path == "" {
		return nil, fmt.Errorf("未选择 kubeconfig 文件")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("打开 kubeconfig: %w", err)
	}
	cfg, err := clientcmd.LoadFromFile(path)
	if err != nil {
		return nil, fmt.Errorf("解析 kubeconfig: %w", err)
	}
	if err := clientcmd.ResolveLocalPaths(cfg); err != nil {
		return nil, fmt.Errorf("解析 kubeconfig 路径: %w", err)
	}
	return cfg, nil
}

func authType(u *clientcmdapi.AuthInfo) string {
	switch {
	case u.Exec != nil:
		return "Exec 插件"
	case u.AuthProvider != nil:
		if u.AuthProvider.Name != "" {
			return "Auth provider: " + u.AuthProvider.Name
		}
		return "Auth provider"
	case u.Token != "" || u.TokenFile != "":
		return "Token"
	case u.ClientCertificate != "" || u.ClientCertificateData != nil:
		return "客户端证书"
	case u.Username != "" || u.Password != "":
		return "用户名密码"
	case u.Impersonate != "":
		return "模拟用户"
	default:
		return "未配置"
	}
}

// ImportContexts copies the selected contexts from path into the store.
func (s *Store) ImportContexts(path string, names []string) ([]model.Profile, error) {
	cfg, err := loadKubeconfig(path)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("请选择至少一个 context")
	}
	now := time.Now()
	var imported []model.Profile
	for _, name := range names {
		ctx := cfg.Contexts[name]
		if ctx == nil {
			return nil, fmt.Errorf("context 不存在: %s", name)
		}
		cluster := cfg.Clusters[ctx.Cluster]
		user := cfg.AuthInfos[ctx.AuthInfo]
		if cluster == nil {
			return nil, fmt.Errorf("context %s 缺少集群 %s", name, ctx.Cluster)
		}
		id := profileID(name, cluster.Server, ctx.AuthInfo)
		mini := clientcmdapi.NewConfig()
		mini.APIVersion = "v1"
		mini.Kind = "Config"
		mini.Clusters[ctx.Cluster] = cluster.DeepCopy()
		if user != nil {
			mini.AuthInfos[ctx.AuthInfo] = user.DeepCopy()
		}
		mini.Contexts[name] = ctx.DeepCopy()
		mini.CurrentContext = name
		file := filepath.Join(s.dir, "kubeconfigs", id+".yaml")
		if err := writeKubeconfig(file, mini); err != nil {
			return nil, fmt.Errorf("保存 kubeconfig: %w", err)
		}
		display := name
		if cluster.Server != "" {
			display = name
		}
		auth := "未配置"
		if user != nil {
			auth = authType(user)
		}
		ns := ctx.Namespace
		if ns == "" {
			ns = "default"
		}
		p := model.Profile{
			ID:         id,
			Name:       display,
			Context:    name,
			Cluster:    ctx.Cluster,
			User:       ctx.AuthInfo,
			Server:     cluster.Server,
			Namespace:  ns,
			File:       file,
			AuthType:   auth,
			CreatedAt:  now,
			LastUsedAt: now,
		}
		s.mu.Lock()
		if old, ok := s.profiles[id]; ok {
			p.CreatedAt = old.CreatedAt
			// Replace the ID in the order, keeping its position.
			for i, existing := range s.order {
				if existing == id {
					s.order[i] = id
					break
				}
			}
			if !contains(s.order, id) {
				s.order = append(s.order, id)
			}
		} else {
			s.order = append(s.order, id)
		}
		s.profiles[id] = p
		s.mu.Unlock()
		imported = append(imported, p)
	}
	if err := s.save(); err != nil {
		return nil, err
	}
	return imported, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func profileID(context, server, user string) string {
	h := sha256.Sum256([]byte(context + "\x00" + server + "\x00" + user))
	return hex.EncodeToString(h[:6])
}

func writeKubeconfig(path string, cfg *clientcmdapi.Config) error {
	data, err := clientcmd.Write(*cfg)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Remove deletes a profile and its copied kubeconfig.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	p, ok := s.profiles[id]
	if ok {
		delete(s.profiles, id)
		for i, existing := range s.order {
			if existing == id {
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
	}
	s.mu.Unlock()
	if !ok {
		return nil
	}
	if err := os.Remove(p.File); err != nil && !os.IsNotExist(err) {
		return err
	}
	return s.save()
}

// Touch records that a profile was used.
func (s *Store) Touch(id string) {
	s.mu.Lock()
	p, ok := s.profiles[id]
	if ok {
		p.LastUsedAt = time.Now()
		s.profiles[id] = p
	}
	s.mu.Unlock()
	if ok {
		_ = s.save()
	}
}

func (s *Store) save() error {
	s.mu.RLock()
	list := make([]model.Profile, 0, len(s.profiles))
	for _, id := range s.order {
		if p, ok := s.profiles[id]; ok {
			list = append(list, p)
		}
	}
	s.mu.RUnlock()
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.profilesPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.profilesPath())
}

// SanitizeName makes a profile display name from a context, removing
// whitespace that would make a menu row awkward.
func SanitizeName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "未命名集群"
	}
	return s
}
