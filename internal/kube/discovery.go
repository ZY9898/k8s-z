package kube

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"k8s-z/internal/model"
)

const resourceCacheTTL = 5 * time.Minute

// Resources returns the cluster's API resources, preferring the served
// preferred version of each group. The warning is set when discovery was
// partially unavailable.
func (c *Cluster) Resources(ctx context.Context) ([]model.ResourceType, string, error) {
	c.mu.RLock()
	list := append([]model.ResourceType(nil), c.resources...)
	at := c.resourcesAt
	warning := c.discoveryWarning
	c.mu.RUnlock()
	if len(list) == 0 || time.Since(at) > resourceCacheTTL {
		if err := c.refreshResources(ctx); err != nil {
			if len(list) > 0 {
				return list, warning, nil
			}
			return nil, warning, err
		}
		c.mu.RLock()
		list = append([]model.ResourceType(nil), c.resources...)
		warning = c.discoveryWarning
		c.mu.RUnlock()
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Group != list[j].Group {
			return list[i].Group < list[j].Group
		}
		if list[i].Kind != list[j].Kind {
			return list[i].Kind < list[j].Kind
		}
		return list[i].Version < list[j].Version
	})
	return list, warning, nil
}

// PreferredResources returns only the preferred version of each resource
// kind, which is what navigation and the generic browser use.
func (c *Cluster) PreferredResources(ctx context.Context) ([]model.ResourceType, string, error) {
	all, warning, err := c.Resources(ctx)
	if err != nil {
		return nil, warning, err
	}
	seen := map[string]bool{}
	out := make([]model.ResourceType, 0, len(all))
	for _, r := range all {
		key := r.Group + "/" + r.Resource
		if !r.Preferred || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out, warning, nil
}

// Resource finds a resource by group, version and name. An empty version
// picks the preferred version.
func (c *Cluster) Resource(ctx context.Context, group, version, resource string) (model.ResourceType, error) {
	all, _, err := c.Resources(ctx)
	if err != nil {
		return model.ResourceType{}, err
	}
	for _, r := range all {
		if r.Group != group || r.Resource != resource {
			continue
		}
		if version == "" || r.Version == version {
			if version == "" && !r.Preferred {
				continue
			}
			return r, nil
		}
	}
	// Discovery might be stale after a CRD was created.
	if err := c.RefreshDiscovery(ctx); err == nil {
		all, _, _ = c.Resources(ctx)
		for _, r := range all {
			if r.Group == group && r.Resource == resource && (version == "" || r.Version == version) {
				return r, nil
			}
		}
	}
	return model.ResourceType{}, fmt.Errorf("集群没有提供资源 %s/%s", group, resource)
}

// ResourceByKind finds a preferred resource by kind, such as Pod or
// Deployment.
func (c *Cluster) ResourceByKind(ctx context.Context, kind string) (model.ResourceType, error) {
	all, _, err := c.PreferredResources(ctx)
	if err != nil {
		return model.ResourceType{}, err
	}
	for _, r := range all {
		if strings.EqualFold(r.Kind, kind) {
			return r, nil
		}
	}
	return model.ResourceType{}, fmt.Errorf("未知资源类型 %s", kind)
}

// GVR returns the resource's GroupVersionResource.
func GVR(r model.ResourceType) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: r.Group, Version: r.Version, Resource: r.Resource}
}

// GVK returns the resource's GroupVersionKind.
func GVK(r model.ResourceType) schema.GroupVersionKind {
	return schema.GroupVersionKind{Group: r.Group, Version: r.Version, Kind: r.Kind}
}

// RESTMapping maps a kind using the cluster's discovery, refreshing once
// when discovery does not know it yet.
func (c *Cluster) RESTMapping(ctx context.Context, gvk schema.GroupVersionKind) (*meta.RESTMapping, error) {
	mapper, err := c.RESTMapper(ctx)
	if err != nil {
		return nil, err
	}
	m, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
	if err == nil {
		return m, nil
	}
	if err := c.RefreshDiscovery(ctx); err != nil {
		return nil, err
	}
	mapper, err = c.RESTMapper(ctx)
	if err != nil {
		return nil, err
	}
	return mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
}
