package kube

import (
	"context"
	"sync"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type rbacEntry struct {
	allowed bool
	at      time.Time
}

type rbacCache struct {
	mu sync.Mutex
	m  map[string]rbacEntry
}

func newRBACCache() *rbacCache { return &rbacCache{m: map[string]rbacEntry{}} }

// CanI asks the API server whether the current credentials may perform
// verb on resource. Results are cached for 30 seconds.
func (c *Cluster) CanI(ctx context.Context, verb, group, resource, namespace, name string) bool {
	key := verb + "|" + group + "|" + resource + "|" + namespace + "|" + name
	c.rbac.mu.Lock()
	if e, ok := c.rbac.m[key]; ok && time.Since(e.at) < 30*time.Second {
		c.rbac.mu.Unlock()
		return e.allowed
	}
	c.rbac.mu.Unlock()

	review := &authorizationv1.SelfSubjectAccessReview{
		Spec: authorizationv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				Namespace: namespace,
				Verb:      verb,
				Group:     group,
				Resource:  resource,
				Name:      name,
			},
		},
	}
	res, err := c.Client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
	allowed := err == nil && res.Status.Allowed
	c.rbac.mu.Lock()
	c.rbac.m[key] = rbacEntry{allowed: allowed, at: time.Now()}
	c.rbac.mu.Unlock()
	return allowed
}
