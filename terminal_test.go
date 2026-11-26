package main

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type fakeTermConn struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (c *fakeTermConn) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *fakeTermConn) Write(p []byte) (int, error) { return c.w.Write(p) }
func (c *fakeTermConn) Close() error {
	_ = c.r.Close()
	return c.w.Close()
}
func (c *fakeTermConn) Resize(cols, rows int) error      { return nil }
func (c *fakeTermConn) UseTheme(t *terminal.Theme) error { return nil }

func TestTerminalLogConn(t *testing.T) {
	r, w := io.Pipe()
	conn := &fakeTermConn{r: r, w: w}
	term, err := terminal.New(terminal.Options{Conn: conn, NoExitMessage: true, NoBlink: true})
	if err != nil {
		t.Skipf("terminal unavailable: %v", err)
	}
	defer term.Close()
	tt := ui.NewTester(func(c *ui.Context) {
		terminal.View(c, term).Fill()
	}, 500, 300)
	tt.Frame()
	_, _ = w.Write([]byte("\x1b[32mhello\x1b[0m world\r\n"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if strings.Contains(term.Text(), "hello world") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(term.Text(), "hello world") {
		t.Fatalf("terminal text = %q", term.Text())
	}
}
