package kube

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s-z/internal/model"
)

// Metrics returns current cluster usage. Metrics are optional: a cluster
// without metrics-server still works, with Available false.
func (c *Cluster) Metrics(ctx context.Context) model.ClusterMetrics {
	out := model.ClusterMetrics{}
	if c.MetricsClient == nil {
		out.Message = "metrics-server 未安装或不可用"
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	nodes, err := c.Client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		out.Message = FriendlyError(err).Error()
		return out
	}
	out.Nodes = len(nodes.Items)
	for _, n := range nodes.Items {
		out.CPUCapacity += n.Status.Allocatable.Cpu().MilliValue() * 1_000_000
		out.MemoryCapacity += n.Status.Allocatable.Memory().Value()
		out.PodCapacity += n.Status.Allocatable.Pods().Value()
		for _, cond := range n.Status.Conditions {
			if cond.Type == "Ready" && cond.Status == "True" {
				out.NodesReady++
				break
			}
		}
	}
	nm, err := c.MetricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		out.Message = FriendlyError(err).Error()
		return out
	}
	for _, n := range nm.Items {
		out.CPUUsage += n.Usage.Cpu().MilliValue() * 1_000_000
		out.MemoryUsage += n.Usage.Memory().Value()
	}
	pods, err := c.Client.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err == nil {
		out.Pods = len(pods.Items)
	}
	ns, err := c.Client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err == nil {
		out.Namespaces = len(ns.Items)
	}
	out.Available = true
	return out
}

// NodeMetrics returns usage per node.
func (c *Cluster) NodeMetrics(ctx context.Context) ([]model.NodeMetric, error) {
	if c.MetricsClient == nil {
		return nil, &Error{Message: "metrics-server 未安装或不可用"}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	nm, err := c.MetricsClient.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, FriendlyError(err)
	}
	out := make([]model.NodeMetric, 0, len(nm.Items))
	for _, n := range nm.Items {
		out = append(out, model.NodeMetric{
			Name:        n.Name,
			CPUUsage:    n.Usage.Cpu().MilliValue() * 1_000_000,
			MemoryUsage: n.Usage.Memory().Value(),
		})
	}
	return out, nil
}

// PodUsages returns current pod usage keyed by namespace/name. An empty
// namespace lists all namespaces the caller may read. Metrics are optional:
// the caller can still render the pod table without them.
func (c *Cluster) PodUsages(ctx context.Context, namespace string) (map[string]model.PodUsage, error) {
	if c.MetricsClient == nil {
		return nil, &Error{Message: "metrics-server 未安装或不可用"}
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	list, err := c.MetricsClient.MetricsV1beta1().PodMetricses(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, FriendlyError(err)
	}
	out := make(map[string]model.PodUsage, len(list.Items))
	for _, p := range list.Items {
		var cpu, mem int64
		for _, container := range p.Containers {
			if q, ok := container.Usage["cpu"]; ok {
				cpu += q.MilliValue() * 1_000_000
			}
			if q, ok := container.Usage["memory"]; ok {
				mem += q.Value()
			}
		}
		out[p.Namespace+"/"+p.Name] = model.PodUsage{Namespace: p.Namespace, Name: p.Name, CPU: cpu, Memory: mem}
	}
	return out, nil
}
