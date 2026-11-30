package kube

import (
	"context"
	"sort"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"

	"k8s-z/internal/model"
)

// Events lists events in a namespace, or across namespaces when namespace
// is empty.
func (c *Cluster) Events(ctx context.Context, namespace string, limit int64) ([]model.Event, error) {
	if limit <= 0 {
		limit = 500
	}
	lo := metav1.ListOptions{Limit: limit}
	list, err := c.Client.CoreV1().Events(namespace).List(ctx, lo)
	if err != nil {
		return nil, FriendlyError(err)
	}
	out := make([]model.Event, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, eventModel(&list.Items[i]))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out, nil
}

// EventsFor lists the events of one object.
func (c *Cluster) EventsFor(ctx context.Context, namespace, kind, name, uid string) ([]model.Event, error) {
	var selectors []string
	if uid != "" {
		selectors = append(selectors, "involvedObject.uid="+uid)
	} else {
		selectors = append(selectors, "involvedObject.kind="+kind, "involvedObject.name="+name)
		if namespace != "" {
			selectors = append(selectors, "involvedObject.namespace="+namespace)
		}
	}
	lo := metav1.ListOptions{
		FieldSelector: fields.AndSelectors(selectorsToSelectors(selectors)...).String(),
		Limit:         300,
	}
	list, err := c.Client.CoreV1().Events(namespace).List(ctx, lo)
	if err != nil {
		return nil, FriendlyError(err)
	}
	out := make([]model.Event, 0, len(list.Items))
	for i := range list.Items {
		out = append(out, eventModel(&list.Items[i]))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out, nil
}

func selectorsToSelectors(parts []string) []fields.Selector {
	out := make([]fields.Selector, 0, len(parts))
	for _, p := range parts {
		out = append(out, fields.OneTermEqualSelector(splitField(p)))
	}
	return out
}

func splitField(p string) (string, string) {
	for i := 0; i < len(p); i++ {
		if p[i] == '=' {
			return p[:i], p[i+1:]
		}
	}
	return p, ""
}

func eventModel(e *corev1.Event) model.Event {
	last := e.LastTimestamp.Time
	if e.EventTime.Time.After(last) {
		last = e.EventTime.Time
	}
	if e.Series != nil {
		if e.Series.LastObservedTime.Time.After(last) {
			last = e.Series.LastObservedTime.Time
		}
	}
	return model.Event{
		Type:      e.Type,
		Reason:    e.Reason,
		Message:   e.Message,
		Kind:      e.InvolvedObject.Kind,
		Name:      e.InvolvedObject.Name,
		Namespace: e.InvolvedObject.Namespace,
		Count:     e.Count,
		LastSeen:  last,
	}
}
