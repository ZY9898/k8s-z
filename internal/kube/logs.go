package kube

import (
	"context"
	"fmt"
	"io"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s-z/internal/model"
)

// LogContainers returns a pod's containers and init containers.
func (c *Cluster) LogContainers(ctx context.Context, namespace, pod string) ([]string, []string, error) {
	p, err := c.Client.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
	if err != nil {
		return nil, nil, FriendlyError(err)
	}
	var containers, init []string
	for _, ct := range p.Spec.Containers {
		containers = append(containers, ct.Name)
	}
	for _, ct := range p.Spec.InitContainers {
		init = append(init, ct.Name)
	}
	return containers, init, nil
}

// StreamLogs writes a pod's log stream to w. The caller closes the context
// to stop following.
func (c *Cluster) StreamLogs(ctx context.Context, namespace, pod string, opts model.LogOptions, w io.Writer) error {
	o := &corev1.PodLogOptions{
		Container:  opts.Container,
		Follow:     opts.Follow,
		Previous:   opts.Previous,
		Timestamps: opts.Timestamps,
	}
	if opts.TailLines > 0 {
		n := opts.TailLines
		o.TailLines = &n
	}
	if opts.SinceSeconds > 0 {
		n := opts.SinceSeconds
		o.SinceSeconds = &n
	}
	stream, err := c.Client.CoreV1().Pods(namespace).GetLogs(pod, o).Stream(ctx)
	if err != nil {
		return FriendlyError(fmt.Errorf("打开日志流: %w", err))
	}
	defer stream.Close()
	_, err = io.Copy(w, stream)
	if err != nil && ctx.Err() == nil {
		return FriendlyError(fmt.Errorf("读取日志: %w", err))
	}
	return nil
}

// FetchLogs returns a bounded log snapshot for export.
func (c *Cluster) FetchLogs(ctx context.Context, namespace, pod string, opts model.LogOptions) (string, error) {
	if opts.TailLines <= 0 {
		opts.TailLines = 5000
	}
	var buf bufferWriter
	err := c.StreamLogs(ctx, namespace, pod, opts, &buf)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

type bufferWriter []byte

func (b *bufferWriter) Write(p []byte) (int, error) {
	*b = append(*b, p...)
	return len(p), nil
}
