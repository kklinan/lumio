package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"lumio/internal/organizer"
)

type persistedSettings struct {
	TargetDir       string               `json:"targetDir"`
	Format          organizer.NameFormat `json:"format"`
	Action          organizer.ActionMode `json:"action"`
	SkipDuplicates  bool                 `json:"skipDuplicates"`
	PairLivePhotos  bool                 `json:"pairLivePhotos"`
	AutoOrganizeLAN bool                 `json:"autoOrganizeLan"`
	ThemeMode       int                  `json:"themeMode"` // 0: system, 1: light, 2: dark
	Language        string               `json:"language,omitempty"`
}

func defaultSettings() persistedSettings {
	var defaultTarget string
	if pics, err := mygo.App.Path(mygo.PathPictures); err == nil && pics != "" {
		defaultTarget = filepath.Join(pics, "LumioOrganized")
	}
	return persistedSettings{
		TargetDir:       defaultTarget,
		Format:          organizer.FormatDateTimeSeq,
		Action:          organizer.ActionCopy,
		SkipDuplicates:  true,
		PairLivePhotos:  true,
		AutoOrganizeLAN: false,
		ThemeMode:       0,
		Language:        "",
	}
}

var settingsPathOverride string

func settingsFilePath() string {
	if settingsPathOverride != "" {
		return settingsPathOverride
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "lumio-settings.json")
}

func loadSettings() persistedSettings {
	def := defaultSettings()
	p := settingsFilePath()
	if p == "" {
		return def
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return def
	}
	var loaded persistedSettings
	if err := json.Unmarshal(data, &loaded); err != nil {
		return def
	}
	if loaded.Format != organizer.FormatDateSeq && loaded.Format != organizer.FormatDateTimeSeq {
		loaded.Format = def.Format
	}
	if loaded.Action != organizer.ActionMove && loaded.Action != organizer.ActionCopy {
		loaded.Action = def.Action
	}
	if loaded.TargetDir == "" {
		loaded.TargetDir = def.TargetDir
	}
	return loaded
}

func saveSettings(s persistedSettings) {
	p := settingsFilePath()
	if p == "" {
		return
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, data, 0o644)
}
