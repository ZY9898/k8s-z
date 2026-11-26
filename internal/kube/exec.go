package kube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"

	"k8s-z/internal/model"
)

// ExecSession is a bidirectional stream for the terminal widget, backed by
// the Kubernetes exec subresource.
type ExecSession struct {
	ctx    context.Context
	cancel context.CancelFunc

	stdinR  *io.PipeReader
	stdinW  *io.PipeWriter
	stdoutR *io.PipeReader
	stdoutW *io.PipeWriter

	sizes chan remotecommand.TerminalSize
	done  chan struct{}
	once  sync.Once

	errMu sync.Mutex
	err   error
}

// NewExecSession starts an exec stream. The caller owns Close.
func NewExecSession(ctx context.Context, c *Cluster, namespace, pod, container string, command []string) (*ExecSession, error) {
	if container == "" {
		podObj, err := c.Client.CoreV1().Pods(namespace).Get(ctx, pod, metav1.GetOptions{})
		if err != nil {
			return nil, FriendlyError(err)
		}
		if len(podObj.Spec.Containers) == 0 {
			return nil, &Error{Message: "Pod 没有可用的容器"}
		}
		container = podObj.Spec.Containers[0].Name
	}
	if len(command) == 0 {
		command = []string{"/bin/sh"}
	}
	req := c.Client.CoreV1().RESTClient().Post().
		Resource("pods").
		Namespace(namespace).
		Name(pod).
		SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: container,
			Command:   command,
			Stdin:     true,
			Stdout:    true,
			Stderr:    true,
			TTY:       true,
		}, scheme.ParameterCodec)
	exec, err := remotecommand.NewSPDYExecutor(c.Config, http.MethodPost, req.URL())
	if err != nil {
		return nil, FriendlyError(fmt.Errorf("创建 exec 连接: %w", err))
	}
	ctx, cancel := context.WithCancel(ctx)
	sinR, sinW := io.Pipe()
	soutR, soutW := io.Pipe()
	s := &ExecSession{
		ctx:     ctx,
		cancel:  cancel,
		stdinR:  sinR,
		stdinW:  sinW,
		stdoutR: soutR,
		stdoutW: soutW,
		sizes:   make(chan remotecommand.TerminalSize, 1),
		done:    make(chan struct{}),
	}
	go func() {
		err := exec.StreamWithContext(ctx, remotecommand.StreamOptions{
			Stdin:             sinR,
			Stdout:            soutW,
			Stderr:            soutW,
			Tty:               true,
			TerminalSizeQueue: s,
		})
		s.setErr(err)
		_ = soutW.CloseWithError(err)
		_ = sinR.CloseWithError(err)
		close(s.done)
	}()
	return s, nil
}

func (s *ExecSession) Read(p []byte) (int, error)  { return s.stdoutR.Read(p) }
func (s *ExecSession) Write(p []byte) (int, error) { return s.stdinW.Write(p) }

// Close ends the session and waits briefly for the transport to unwind.
func (s *ExecSession) Close() error {
	s.once.Do(func() {
		s.cancel()
		_ = s.stdinW.Close()
		_ = s.stdoutW.Close()
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
		}
		_ = s.stdoutR.Close()
	})
	return nil
}

// Resize tells the remote process the terminal's new size.
func (s *ExecSession) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	size := remotecommand.TerminalSize{Width: uint16(cols), Height: uint16(rows)}
	select {
	case <-s.done:
		return nil
	default:
	}
	select {
	case s.sizes <- size:
	default:
		select {
		case <-s.sizes:
		default:
		}
		select {
		case s.sizes <- size:
		default:
		}
	}
	return nil
}

// Next implements remotecommand.TerminalSizeQueue.
func (s *ExecSession) Next() *remotecommand.TerminalSize {
	select {
	case size := <-s.sizes:
		return &size
	case <-s.done:
		return nil
	case <-s.ctx.Done():
		return nil
	}
}

// UseTheme lets the terminal tell the remote side its colors. The exec
// subresource has no use for them, so this is a no-op.
func (s *ExecSession) UseTheme(theme *terminal.Theme) error { return nil }

// Err returns the transport error, if any. A canceled session reports nil.
func (s *ExecSession) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.err != nil && (s.ctx.Err() != nil || s.err == context.Canceled) {
		return nil
	}
	return s.err
}

func (s *ExecSession) setErr(err error) {
	s.errMu.Lock()
	s.err = err
	s.errMu.Unlock()
}

// LogSession is a read-only stream for the terminal widget, backed by the
// pod log subresource. ANSI color, scrollback, selection and search are
// handled by the terminal.
type LogSession struct {
	ctx    context.Context
	cancel context.CancelFunc
	pr     *io.PipeReader
	pw     *io.PipeWriter

	once  sync.Once
	errMu sync.Mutex
	err   error
}

// NewLogSession starts a log stream.
func NewLogSession(ctx context.Context, c *Cluster, namespace, pod string, opts model.LogOptions) (*LogSession, error) {
	ctx, cancel := context.WithCancel(ctx)
	pr, pw := io.Pipe()
	s := &LogSession{ctx: ctx, cancel: cancel, pr: pr, pw: pw}
	go func() {
		err := c.StreamLogs(ctx, namespace, pod, opts, pw)
		s.errMu.Lock()
		s.err = err
		s.errMu.Unlock()
		_ = pw.CloseWithError(err)
	}()
	return s, nil
}

func (s *LogSession) Read(p []byte) (int, error)  { return s.pr.Read(p) }
func (s *LogSession) Write(p []byte) (int, error) { return len(p), nil }

func (s *LogSession) Close() error {
	s.once.Do(func() {
		s.cancel()
		_ = s.pr.Close()
		_ = s.pw.Close()
	})
	return nil
}

func (s *LogSession) Resize(cols, rows int) error          { return nil }
func (s *LogSession) UseTheme(theme *terminal.Theme) error { return nil }

// Err returns the stream error, if any. Canceled streams report nil.
func (s *LogSession) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.err != nil && s.ctx.Err() != nil {
		return nil
	}
	return s.err
}
