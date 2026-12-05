package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"lumio/internal/converter"
	"lumio/internal/organizer"
	"lumio/internal/storage"
)

// Profile stores one named organization preset (e.g. Local Drive, Home NAS, Work RAW).
type Profile struct {
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	TargetDir        string                  `json:"targetDir"`
	Format           organizer.NameFormat    `json:"format"`
	DirTemplate      string                  `json:"dirTemplate,omitempty"`
	NameTemplate     string                  `json:"nameTemplate,omitempty"`
	Filter           *organizer.FilterConfig `json:"filter,omitempty"`
	Action           organizer.ActionMode    `json:"action"`
	SkipDuplicates   bool                    `json:"skipDuplicates"`
	PairLivePhotos   bool                    `json:"pairLivePhotos"`
	WriteEXIFTime    bool                    `json:"writeExifTime,omitempty"`
	ConvertHEICToJPG bool                    `json:"convertHeicToJpg,omitempty"`
	HEICQuality      int                     `json:"heicQuality,omitempty"`
	WebDAV           storage.WebDAVConfig    `json:"webdav,omitempty"`
}

func (p Profile) toOrganizerConfig() organizer.Config {
	f := organizer.DefaultFilterConfig()
	if p.Filter != nil {
		f = *p.Filter
	}
	dirTmpl := p.DirTemplate
	if dirTmpl == "" {
		dirTmpl = organizer.DefaultDirTemplate
	}
	nameTmpl := p.NameTemplate
	if nameTmpl == "" {
		nameTmpl = organizer.DefaultNameTemplate
	}
	fmtMode := p.Format
	if fmtMode != organizer.FormatDateSeq && fmtMode != organizer.FormatDateTimeSeq && fmtMode != organizer.FormatCustom {
		fmtMode = organizer.FormatDateTimeSeq
	}
	act := p.Action
	if act != organizer.ActionMove && act != organizer.ActionCopy {
		act = organizer.ActionCopy
	}
	return organizer.Config{
		TargetDir:        p.TargetDir,
		Format:           fmtMode,
		DirTemplate:      dirTmpl,
		NameTemplate:     nameTmpl,
		Filter:           f,
		Action:           act,
		SkipDuplicates:   p.SkipDuplicates,
		PairLivePhotos:   p.PairLivePhotos,
		WriteEXIFTime:    p.WriteEXIFTime,
		ConvertHEICToJPG: p.ConvertHEICToJPG,
		HEICQuality:      converter.ClampQuality(p.HEICQuality),
		WebDAV:           p.WebDAV,
	}
}

func profileFromConfig(id, name string, cfg organizer.Config) Profile {
	f := cfg.Filter
	return Profile{
		ID:               id,
		Name:             name,
		TargetDir:        cfg.TargetDir,
		Format:           cfg.Format,
		DirTemplate:      cfg.DirTemplate,
		NameTemplate:     cfg.NameTemplate,
		Filter:           &f,
		Action:           cfg.Action,
		SkipDuplicates:   cfg.SkipDuplicates,
		PairLivePhotos:   cfg.PairLivePhotos,
		WriteEXIFTime:    cfg.WriteEXIFTime,
		ConvertHEICToJPG: cfg.ConvertHEICToJPG,
		HEICQuality:      converter.ClampQuality(cfg.HEICQuality),
		WebDAV:           cfg.WebDAV,
	}
}

type persistedSettings struct {
	TargetDir        string                  `json:"targetDir"`
	Format           organizer.NameFormat    `json:"format"`
	DirTemplate      string                  `json:"dirTemplate,omitempty"`
	NameTemplate     string                  `json:"nameTemplate,omitempty"`
	Filter           *organizer.FilterConfig `json:"filter,omitempty"`
	Action           organizer.ActionMode    `json:"action"`
	SkipDuplicates   bool                    `json:"skipDuplicates"`
	PairLivePhotos   bool                    `json:"pairLivePhotos"`
	WriteEXIFTime    bool                    `json:"writeExifTime,omitempty"`
	ConvertHEICToJPG bool                    `json:"convertHeicToJpg,omitempty"`
	HEICQuality      int                     `json:"heicQuality,omitempty"`
	WebDAV           storage.WebDAVConfig    `json:"webdav,omitempty"`
	AutoOrganizeLAN  bool                    `json:"autoOrganizeLan"`
	ThemeMode        int                     `json:"themeMode"` // 0: system, 1: light, 2: dark
	Language         string                  `json:"language,omitempty"`
	ActiveProfileID      string                  `json:"activeProfileId,omitempty"`
	Profiles             []Profile               `json:"profiles,omitempty"`
	BuiltinPresetsSeeded bool                    `json:"builtinPresetsSeeded,omitempty"`
}

const (
	profileIDDefault   = "default"
	profileIDCompatJPG = "preset-compat-jpg"
	profileIDProCamera = "preset-pro-camera"
	profileIDHomeNAS   = "preset-nas-webdav"
)

func builtinExtraProfiles(defaultTarget string) []Profile {
	compatFilter := organizer.DefaultFilterConfig()
	compatFilter.SkipScreenshots = true
	compatFilter.ExcludeGIF = true

	proFilter := organizer.DefaultFilterConfig()
	nasFilter := organizer.DefaultFilterConfig()

	return []Profile{
		{
			ID:               profileIDCompatJPG,
			Name:             "Shareable JPG",
			TargetDir:        defaultTarget,
			Format:           organizer.FormatDateSeq,
			DirTemplate:      organizer.DefaultDirTemplate,
			NameTemplate:     organizer.DefaultNameTemplate,
			Filter:           &compatFilter,
			Action:           organizer.ActionCopy,
			SkipDuplicates:   true,
			PairLivePhotos:   true,
			ConvertHEICToJPG: converter.Available(),
			HEICQuality:      92,
		},
		{
			ID:             profileIDProCamera,
			Name:           "Camera & Day",
			TargetDir:      defaultTarget,
			Format:         organizer.FormatCustom,
			DirTemplate:    "{YYYY}/{YYYY}-{MM}-{DD}/{camera}",
			NameTemplate:   "{YYYY}{MM}{DD}_{orig}_{seq}",
			Filter:         &proFilter,
			Action:         organizer.ActionCopy,
			SkipDuplicates: true,
			PairLivePhotos: true,
			HEICQuality:    converter.DefaultJPEGQuality,
		},
		{
			ID:             profileIDHomeNAS,
			Name:           "Home NAS",
			TargetDir:      defaultTarget,
			Format:         organizer.FormatDateTimeSeq,
			DirTemplate:    organizer.DefaultDirTemplate,
			NameTemplate:   organizer.DefaultNameTemplate,
			Filter:         &nasFilter,
			Action:         organizer.ActionCopy,
			SkipDuplicates: true,
			PairLivePhotos: true,
			HEICQuality:    converter.DefaultJPEGQuality,
			WebDAV: storage.WebDAVConfig{
				Enabled: true,
				SubPath: "Photos/Lumio",
			},
		},
	}
}

func defaultSettings() persistedSettings {
	var defaultTarget string
	if pics, err := mygo.App.Path(mygo.PathPictures); err == nil && pics != "" {
		defaultTarget = filepath.Join(pics, "LumioOrganized")
	}
	defFilter := organizer.DefaultFilterConfig()
	defProf := Profile{
		ID:             profileIDDefault,
		Name:           "Default",
		TargetDir:      defaultTarget,
		Format:         organizer.FormatDateTimeSeq,
		DirTemplate:    organizer.DefaultDirTemplate,
		NameTemplate:   organizer.DefaultNameTemplate,
		Filter:         &defFilter,
		Action:         organizer.ActionCopy,
		SkipDuplicates: true,
		PairLivePhotos: true,
		HEICQuality:    converter.DefaultJPEGQuality,
	}
	profiles := append([]Profile{defProf}, builtinExtraProfiles(defaultTarget)...)
	return persistedSettings{
		TargetDir:            defaultTarget,
		Format:               organizer.FormatDateTimeSeq,
		DirTemplate:          organizer.DefaultDirTemplate,
		NameTemplate:         organizer.DefaultNameTemplate,
		Filter:               &defFilter,
		Action:               organizer.ActionCopy,
		SkipDuplicates:       true,
		PairLivePhotos:       true,
		HEICQuality:          converter.DefaultJPEGQuality,
		AutoOrganizeLAN:      false,
		ThemeMode:            0,
		Language:             "",
		ActiveProfileID:      profileIDDefault,
		Profiles:             profiles,
		BuiltinPresetsSeeded: true,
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
	loaded.HEICQuality = converter.ClampQuality(loaded.HEICQuality)

	if len(loaded.Profiles) == 0 {
		fCopy := *loaded.Filter
		loaded.Profiles = []Profile{
			{
				ID:               profileIDDefault,
				Name:             "Default",
				TargetDir:        loaded.TargetDir,
				Format:           loaded.Format,
				DirTemplate:      loaded.DirTemplate,
				NameTemplate:     loaded.NameTemplate,
				Filter:           &fCopy,
				Action:           loaded.Action,
				SkipDuplicates:   loaded.SkipDuplicates,
				PairLivePhotos:   loaded.PairLivePhotos,
				WriteEXIFTime:    loaded.WriteEXIFTime,
				ConvertHEICToJPG: loaded.ConvertHEICToJPG,
				HEICQuality:      loaded.HEICQuality,
				WebDAV:           loaded.WebDAV,
			},
		}
		loaded.ActiveProfileID = profileIDDefault
	}
	if !loaded.BuiltinPresetsSeeded {
		existingIDs := make(map[string]bool, len(loaded.Profiles))
		for _, p := range loaded.Profiles {
			existingIDs[p.ID] = true
		}
		for _, extra := range builtinExtraProfiles(loaded.TargetDir) {
			if !existingIDs[extra.ID] {
				loaded.Profiles = append(loaded.Profiles, extra)
			}
		}
		loaded.BuiltinPresetsSeeded = true
	}
	foundActive := false
	for i := range loaded.Profiles {
		if loaded.Profiles[i].Filter == nil {
			f := organizer.DefaultFilterConfig()
			loaded.Profiles[i].Filter = &f
		}
		loaded.Profiles[i].HEICQuality = converter.ClampQuality(loaded.Profiles[i].HEICQuality)
		if loaded.Profiles[i].ID == loaded.ActiveProfileID {
			foundActive = true
		}
	}
	if !foundActive {
		loaded.ActiveProfileID = loaded.Profiles[0].ID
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
