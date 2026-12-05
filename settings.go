package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"lumio/internal/organizer"
)

type persistedSettings struct {
	TargetDir       string                  `json:"targetDir"`
	Format          organizer.NameFormat    `json:"format"`
	DirTemplate     string                  `json:"dirTemplate,omitempty"`
	NameTemplate    string                  `json:"nameTemplate,omitempty"`
	Filter          *organizer.FilterConfig `json:"filter,omitempty"`
	Action          organizer.ActionMode    `json:"action"`
	SkipDuplicates  bool                    `json:"skipDuplicates"`
	PairLivePhotos  bool                    `json:"pairLivePhotos"`
	WriteEXIFTime   bool                    `json:"writeExifTime,omitempty"`
	AutoOrganizeLAN bool                    `json:"autoOrganizeLan"`
	ThemeMode       int                     `json:"themeMode"` // 0: system, 1: light, 2: dark
	Language        string                  `json:"language,omitempty"`
}

func defaultSettings() persistedSettings {
	var defaultTarget string
	if pics, err := mygo.App.Path(mygo.PathPictures); err == nil && pics != "" {
		defaultTarget = filepath.Join(pics, "LumioOrganized")
	}
	defFilter := organizer.DefaultFilterConfig()
	return persistedSettings{
		TargetDir:       defaultTarget,
		Format:          organizer.FormatDateTimeSeq,
		DirTemplate:     organizer.DefaultDirTemplate,
		NameTemplate:    organizer.DefaultNameTemplate,
		Filter:          &defFilter,
		Action:          organizer.ActionCopy,
		SkipDuplicates:  true,
		PairLivePhotos:  true,
		AutoOrganizeLAN: false,
		ThemeMode:       0,
		Language:        "",
	}
}

var (
	settingsPathOverride string
	historyPathOverride  string
)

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

func historyFilePath() string {
	if historyPathOverride != "" {
		return historyPathOverride
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "history", "batches.json")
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
	if loaded.Format != organizer.FormatDateSeq &&
		loaded.Format != organizer.FormatDateTimeSeq &&
		loaded.Format != organizer.FormatCustom {
		loaded.Format = def.Format
	}
	if loaded.DirTemplate == "" {
		loaded.DirTemplate = def.DirTemplate
	}
	if loaded.NameTemplate == "" {
		loaded.NameTemplate = def.NameTemplate
	}
	if loaded.Filter == nil {
		f := organizer.DefaultFilterConfig()
		loaded.Filter = &f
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
