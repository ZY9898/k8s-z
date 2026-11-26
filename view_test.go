package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWelcomeView(t *testing.T) {
	a := &App{
		settings:     defaultSettings(),
		tableStates:  map[string]*tableUI{},
		statusFilter: "全部",
		eventType:    "全部",
	}
	a.router = ui.NewRouter("/welcome")
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if !tt.HasText("K8s-Z") {
		t.Fatalf("welcome view has no title: %q", tt.Texts())
	}
	if !tt.HasText("导入 kubeconfig") {
		t.Fatalf("welcome view has no import action: %q", tt.Texts())
	}
	f, err := os.Create("/tmp/opencode/welcome.png")
	if err == nil {
		defer f.Close()
		_ = png.Encode(f, tt.Image())
	}
}
