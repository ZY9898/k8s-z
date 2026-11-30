package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// Settings is the app's small, non-secret preference file.
type Settings struct {
	Theme              string                    `json:"theme"` // system, light, dark
	RefreshSeconds     int                       `json:"refreshSeconds"`
	LogTailLines       int                       `json:"logTailLines"`
	ShowAllColumns     bool                      `json:"showAllColumns"`
	ConfirmDestructive bool                      `json:"confirmDestructive"`
	SidebarWidth       float32                   `json:"sidebarWidth"`
	InspectorWidth     float32                   `json:"inspectorWidth"`
	LastCluster        string                    `json:"lastCluster"`
	Namespaces         map[string]string         `json:"namespaces"`
	TableLayouts       map[string]ui.TableLayout `json:"tableLayouts"`
}

func defaultSettings() Settings {
	return Settings{
		Theme:              "system",
		RefreshSeconds:     15,
		LogTailLines:       500,
		ShowAllColumns:     false,
		ConfirmDestructive: true,
		SidebarWidth:       232,
		InspectorWidth:     480,
		Namespaces:         map[string]string{},
		TableLayouts:       map[string]ui.TableLayout{},
	}
}

func loadSettings(path string) Settings {
	s := defaultSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	if s.RefreshSeconds < 0 {
		s.RefreshSeconds = 0
	}
	if s.LogTailLines <= 0 {
		s.LogTailLines = 500
	}
	if s.SidebarWidth <= 0 {
		s.SidebarWidth = 232
	}
	if s.InspectorWidth <= 0 || s.InspectorWidth > 560 {
		s.InspectorWidth = 480
	}
	if s.Namespaces == nil {
		s.Namespaces = map[string]string{}
	}
	if s.TableLayouts == nil {
		s.TableLayouts = map[string]ui.TableLayout{}
	}
	return s
}

func saveSettings(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
