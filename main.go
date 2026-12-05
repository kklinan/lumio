package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"lumio/internal/converter"
	"lumio/internal/devices"
	"lumio/internal/lantransfer"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/internal/similarity"
	"lumio/locales"
)

type app struct {
	win *mygo.Window

	// Persistent configuration
	cfg             organizer.Config
	autoOrganizeLAN bool
	themeMode       int    // 0: system, 1: light, 2: dark
	language        string // "" = follow system, or canonical BCP 47 tag

	// UI navigation & selection states
	sourceTab   int // 0: 本地目录, 1: USB 手机直连, 2: 扫码无线传图
	formatIdx   int // 0: 年月日时分秒+序号, 1: 年月日+序号, 2: 自定义模板
	actionIdx   int // 0: 复制, 1: 移动
	filterTab   int // 0: 全部, 1: 照片, 2: 视频, 3: 实况配对, 4: 重复跳过, 5: 已完成
	searchQuery string

	// History & undo (v1.1 Epic 1)
	history          []organizer.BatchRecord
	lastBatchID      string
	showHistoryModal bool
	historyScroll    ui.ScrollState

	// Scan filters & multi-select (v1.1 Epics 3 & 4)
	showFilters bool
	minSizeStr  string
	checkedIDs  map[string]bool

	// Similar photo deduplication (v1.2 Epic 5)
	showSimilarModal bool
	similarScanning  bool
	similarScanned   bool
	similarSensIdx   int // 0: strict (<=4), 1: balanced (<=6), 2: loose (<=10)
	similarGroups    []similarity.SimilarGroup
	similarScroll    ui.ScrollState
	similarDone      int
	similarTotal     int

	// Batch capture time calibration (v1.2 Epic 7)
	showTimeModal   bool
	timeTargetIDs   []string
	timeMode        int // 0: offset, 1: fixed date/time
	timeOffsetHours string
	timeOffsetMins  string
	timeFixedStr    string

	// Race-free LAN preflight dedup index (v1.2 Epic 8)
	lanDedupMu       sync.RWMutex
	lanTargetDir     string
	lanSourcesBySize map[int64][]string

	// Multi-profile presets, WebDAV target, HEIC conversion, & stats dashboard (v2.0 Epics 10-12)
	profiles        []Profile
	activeProfileID string
	addingProfile   bool
	newProfileName  string
	targetModeIdx   int // 0: local folder, 1: WebDAV / NAS
	testingWebDAV   bool
	heicQualityStr  string
	showStatsModal  bool
	statsScroll     ui.ScrollState

	// Local, USB, and LAN sources
	localRoots     []string
	usbDevices     []devices.Device
	discoveringUSB bool
	usbDiagnostic  string

	lanServer     *lantransfer.Server
	selectedLANIP string
	qrBitmap      *ui.Bitmap
	qrURL         string
	lanRecvCount  int64
	lanRecvBytes  int64

	// Discovered items & computed organization plan
	sourceItems    []organizer.SourceItem
	planItems      []organizer.PlanItem
	filteredPlan   []organizer.PlanItem
	summary        organizer.Summary
	rebuildingPlan bool
	planGeneration int

	// Background job progress & status
	busy         bool
	cancelJob    context.CancelFunc
	progress     organizer.ProgressEvent
	statusBanner string
	statusIsErr  bool
	stagingDirs  []string

	// Persistent widget states
	leftScroll            ui.ScrollState
	previewScroll         ui.ScrollState
	previewWinScroll      ui.ScrollState
	previewModalScroll    ui.ScrollState
	previewInlineSplitPct float32
	previewWinSplitPct    float32
	previewModalSplitPct  float32
	tableState            ui.ListState
	selectedRow           int
	sidebarCollapsed      bool
	showPreview           bool
	previewPopupMode      bool
	previewModalOpen      bool
	previewWin            *mygo.Window
	previewWinTitle       string
	openingPreviewWin     bool
	closingPreviewForDock bool
	previewPath           string
	previewGen            int
	previewLoading        bool
	previewBitmap         *ui.Bitmap
	previewVideo          *ui.VideoPlayer
	previewErr            string
}

func newApp() *app {
	st := loadSettings()
	hist, _ := organizer.LoadHistory(historyFilePath())
	activeProf := st.Profiles[0]
	for _, p := range st.Profiles {
		if p.ID == st.ActiveProfileID {
			activeProf = p
			break
		}
	}
	a := &app{
		autoOrganizeLAN:       st.AutoOrganizeLAN,
		themeMode:             st.ThemeMode,
		language:              st.Language,
		profiles:              st.Profiles,
		activeProfileID:       activeProf.ID,
		history:               hist,
		checkedIDs:            make(map[string]bool),
		similarSensIdx:        1, // Balanced (<= 6)
		selectedRow:           -1,
		showPreview:           true,
		previewInlineSplitPct: 48,
		previewWinSplitPct:    64,
		previewModalSplitPct:  56,
	}
	a.applyProfileToUI(activeProf)
	a.usbDiagnostic = devices.DiagnosticSummaryIn(a.activeLocale(nil))
	return a
}

func (a *app) rebuildPlan() {
	if a.win != nil {
		a.rebuildPlanAsync()
	} else {
		a.rebuildPlanSync()
	}
}

func (a *app) applyTheme(c *ui.Context) {
	switch a.themeMode {
	case 1:
		t := ui.LightTheme().WithAccent(ui.Hex("#2563eb"))
		t.Radius = 8
		c.SetTheme(t)
	case 2:
		t := ui.DarkTheme().WithAccent(ui.Hex("#3b82f6"))
		t.Radius = 8
		c.SetTheme(t)
	default:
		t := *c.Theme().WithAccent(ui.Hex("#2563eb"))
		t.Radius = 8
		c.SetTheme(&t)
	}
}

func (a *app) view(c *ui.Context) {
	a.applyTheme(c)
	t := c.Theme()
	m := a.msgs(c)

	// Workspace keyboard quick-culling shortcuts (yields automatically while typing in inputs or modals).
	if !c.FocusTakesText() && !a.showHistoryModal && !a.showSimilarModal && !a.showTimeModal && !a.showStatsModal && len(a.filteredPlan) > 0 {
		if c.Shortcut(0, ui.KeySpace) {
			a.showPreview = !a.showPreview
			if !a.showPreview {
				a.previewPopupMode = false
				a.closePreviewWindowForDock()
				a.clearPreviewMedia()
			} else if a.selectedRow < 0 {
				a.selectedRow = 0
			}
		}
		if c.Shortcut(0, ui.KeyUp) {
			if a.selectedRow < 0 {
				a.selectedRow = 0
			} else {
				a.stepPreviewSelection(-1)
			}
		}
		if c.Shortcut(0, ui.KeyDown) {
			if a.selectedRow < 0 {
				a.selectedRow = 0
			} else {
				a.stepPreviewSelection(1)
			}
		}
		if !a.busy && (c.Shortcut(0, ui.KeyDelete) || c.Shortcut(0, ui.KeyBackspace)) {
			if a.selectedRow >= 0 && a.selectedRow < len(a.filteredPlan) {
				a.removePlanItem(a.filteredPlan[a.selectedRow])
			}
		}
	}

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.renderTopBar(c, t, m)
		ui.Divider(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			if !a.sidebarCollapsed {
				a.renderLeftSidebar(c, t, m)
			}
			a.renderSidebarDividerHandle(c, t, m)
			a.renderRightWorkspace(c, t, m)
		})
	})

	a.renderHistoryModal(c, t, m)
	a.renderSimilarModal(c, t, m)
	a.renderTimeModal(c, t, m)
	a.renderStatsModal(c, t, m)
	if a.win == nil {
		a.renderPreviewModal(c, t, m)
	}
}

func (a *app) languageButtonLabel(m locales.Messages) string {
	if a.language == "" {
		return m.LangAuto()
	}
	return locales.Autonym(a.language)
}

func (a *app) renderTopBar(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Row(c).Padding(12, 20).Gap(10).Background(t.Surface.Alpha(0.55)).Children(func() {
		ui.Box(c).Size(34, 34).Radius(9).Background(t.Accent).Center().Children(func() {
			ui.Icon(c, iconCamera).FontSize(18).TextColor(t.AccentText)
		})
		ui.Column(c).Gap(2).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.TopTitle()).FontSize(16).Bold()
				ui.Badge(c, "iOS & Android")
			})
			ui.Text(c, m.TopSubtitle()).FontSize(12).TextColor(t.TextMuted)
		})

		ui.Spacer(c)

		if a.sidebarCollapsed && !a.busy {
			pendingCount := 0
			for _, it := range a.planItems {
				if it.Status == organizer.StatusPending {
					pendingCount++
				}
			}
			hasTarget := a.cfg.WebDAV.Active() || (!a.cfg.WebDAV.Enabled && strings.TrimSpace(a.cfg.TargetDir) != "")
			datesValid := organizer.ValidateFilterDates(a.cfg.Filter) == organizer.FilterDateOK
			if pendingCount > 0 && hasTarget && datesValid && !a.rebuildingPlan {
				ui.PrimaryButton(c.Key("top_organize_btn"), m.CtaStartCount(pendingCount)).OnClick(a.startOrganize)
			}
		}

		if !a.cfg.WebDAV.Enabled && strings.TrimSpace(a.cfg.TargetDir) != "" {
			ui.Button(c, m.TopOpenTarget()).OnClick(func() {
				_ = os.MkdirAll(a.cfg.TargetDir, 0o755)
				if a.win != nil {
					_ = mygo.Shell.OpenPath(a.cfg.TargetDir)
				}
			})
		}

		ui.Button(c.Key("top_stats_btn"), m.TopStats()).OnClick(func() {
			a.showStatsModal = true
		})

		ui.Button(c.Key("top_history_btn"), m.TopHistory()).OnClick(func() {
			a.showHistoryModal = true
		})

		ui.PopoverMenuButton(c.Key("lang_menu"), a.languageButtonLabel(m), func(menu *ui.Menu) {
			if menu.Item(m.LangAuto()).Radio(a.language == "").Chosen() {
				a.setLanguage("")
			}
			menu.Separator()
			for _, lang := range locales.SupportedLanguages {
				opt := lang
				if menu.Item(opt.Autonym).Radio(a.language == opt.Tag).Chosen() {
					a.setLanguage(opt.Tag)
				}
			}
		}).Label(m.LangSelectorLabel())

		prevTheme := a.themeMode
		ui.Segmented(c.Key("theme_seg"), &a.themeMode, m.TopThemeAuto(), m.TopThemeLight(), m.TopThemeDark()).Label(m.TopThemeLabel())
		if a.themeMode != prevTheme {
			a.persistConfig()
			if a.previewWin != nil {
				a.previewWin.Invalidate()
			}
		}
	})
}

func (a *app) renderLeftSidebar(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c).Width(388).Shrink(0).AlignItems(ui.Stretch).Background(t.Surface.Alpha(0.3)).Children(func() {
		ui.Scroll(c.Key("left_scroll")).TrackScroll(&a.leftScroll).Grow(1).Padding(16).Gap(14).Children(func() {
			a.renderProfileBar(c, t, m)
			a.renderSourceCard(c, t, m)
			a.renderTargetCard(c, t, m)
			a.renderNamingCard(c, t, m)
			a.renderFilterCard(c, t, m)
		})

		ui.Divider(c)
		a.renderBottomCTA(c, t, m)
	})
}

func (a *app) renderSidebarDividerHandle(c *ui.Context, t *ui.Theme, m locales.Messages) {
	label := m.TopHideSidebar()
	if a.sidebarCollapsed {
		label = m.TopShowSidebar()
	}

	strip := ui.Box(c.Key("sidebar_divider_handle")).
		Width(14).
		Shrink(0).
		FillHeight().
		Focusable().
		Cursor(ui.CursorPointer).
		Role(ui.RoleButton).
		Label(label).
		Tooltip(label).
		OnClick(func() {
			a.sidebarCollapsed = !a.sidebarCollapsed
		})

	hovered := strip.Hovered() || strip.Focused()
	pressed := strip.Pressed()
	showHandle := hovered || pressed
	collapsed := a.sidebarCollapsed

	lineColor := t.Border
	pillBg := t.Surface
	pillBorder := t.Border
	triColor := t.Text
	if hovered {
		lineColor = t.Accent.Alpha(0.55)
		pillBorder = t.Accent.Alpha(0.7)
		triColor = t.Accent
	}
	if pressed {
		pillBg = t.Accent.Alpha(0.18)
	}

	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W*0.5
		cy := r.Y + r.H*0.5

		// Subtle 1px divider line along the full seam height.
		p.Line(cx, r.Y, cx, r.Y+r.H, 1, lineColor)

		if !showHandle {
			return
		}

		// Sleek pill handle centered vertically on the seam, revealed on hover/move.
		const pillW float32 = 14
		const pillH float32 = 54
		pill := ui.Rect{X: cx - pillW*0.5, Y: cy - pillH*0.5, W: pillW, H: pillH}
		p.Fill(pill, pillBg, 7)
		p.Stroke(pill, pillBorder, 7, 1)

		// Crisp triangle: ◀ points left to hide settings, ▶ points right to expand settings.
		var tri ui.Path
		const halfH float32 = 5.5
		const halfW float32 = 3.5
		if collapsed {
			tri.MoveTo(cx-halfW+0.5, cy-halfH).
				LineTo(cx+halfW+0.5, cy).
				LineTo(cx-halfW+0.5, cy+halfH).
				Close()
		} else {
			tri.MoveTo(cx+halfW-0.5, cy-halfH).
				LineTo(cx-halfW-0.5, cy).
				LineTo(cx+halfW-0.5, cy+halfH).
				Close()
		}
		p.FillPath(&tri, triColor)
	})
}

func (a *app) renderSourceCard(c *ui.Context, t *ui.Theme, m locales.Messages) {
	sectionCard(c, t, m.SourceSectionTitle(), func() {
		prevTab := a.sourceTab
		ui.Segmented(c.Key("src_tab"), &a.sourceTab, m.SourceTabLocal(), m.SourceTabUSB(), m.SourceTabLAN()).FillEqually().Label(m.SourceTabLabel())
		if a.sourceTab != prevTab {
			switch a.sourceTab {
			case 1:
				if len(a.usbDevices) == 0 {
					a.refreshUSBDevices()
				}
			case 2:
				a.ensureLANServer()
			}
		}

		switch a.sourceTab {
		case 0:
			a.renderLocalSourceTab(c, t, m)
		case 1:
			a.renderUSBSourceTab(c, t, m)
		case 2:
			a.renderLANSourceTab(c, t, m)
		}
	})
}

func (a *app) renderLocalSourceTab(c *ui.Context, t *ui.Theme, m locales.Messages) {
	dropZone := ui.Column(c.Key("drop_zone")).Padding(14).Gap(6).Radius(8).Center().
		Border(1, t.Border).BorderStyle(ui.BorderDashed).Background(t.Background.Alpha(0.6))
	if dropZone.FileDragOver() {
		dropZone.Border(2, t.Accent).Background(t.Accent.Alpha(0.08))
	}
	if dropped := dropZone.DroppedFiles(); len(dropped) > 0 && !a.busy {
		a.addLocalPaths(dropped)
	}
	dropZone.Children(func() {
		ui.Icon(c, iconFolder).FontSize(22).TextColor(t.Accent)
		ui.Text(c, m.LocalDropTitle()).FontSize(12).Bold()
		ui.Text(c, m.LocalDropFormats()).FontSize(11).TextColor(t.TextMuted)
	})

	ui.Row(c).Gap(8).Children(func() {
		ui.Button(c, m.LocalPickFolder()).Grow(1).Disabled(a.busy).OnClick(a.pickSourceDirectory)
		ui.Button(c, m.LocalPickFiles()).Grow(1).Disabled(a.busy).OnClick(a.pickSourceFiles)
		if len(a.sourceItems) > 0 {
			ui.Button(c, m.LocalClear()).Disabled(a.busy).OnClick(a.clearItems)
		}
	})

	if len(a.localRoots) > 0 {
		ui.Column(c).Gap(4).Padding(8, 10).Radius(6).Background(t.Background).Border(1, t.Border).Children(func() {
			ui.Text(c, m.LocalAddedRoots(len(a.localRoots))).FontSize(11).TextColor(t.TextMuted)
			limit := min(len(a.localRoots), 3)
			for i := 0; i < limit; i++ {
				ui.Text(c, a.localRoots[i]).FontSize(11).SingleLine()
			}
			if len(a.localRoots) > 3 {
				ui.Text(c, m.LocalMoreRoots(len(a.localRoots)-3)).FontSize(11).TextColor(t.TextMuted)
			}
		})
	}
}

func (a *app) renderUSBSourceTab(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Row(c).Gap(8).Children(func() {
		ui.Row(c).Gap(6).Grow(1).Children(func() {
			ui.Icon(c, iconSmartphone).FontSize(15).TextColor(t.Accent)
			if a.discoveringUSB {
				ui.Text(c, m.UsbScanning()).FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, m.UsbFoundCount(len(a.usbDevices))).FontSize(12).Bold()
			}
		})
		ui.Button(c, m.UsbRefresh()).Disabled(a.discoveringUSB || a.busy).OnClick(a.refreshUSBDevices)
	})

	if len(a.usbDevices) == 0 {
		ui.Column(c).Gap(6).Padding(10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
			ui.Text(c, m.UsbEmptyTitle()).FontSize(12).Bold()
			ui.Text(c, m.UsbEmptyGuide()).FontSize(11).TextColor(t.TextMuted)
		})
	} else {
		for _, dev := range a.usbDevices {
			d := dev
			ui.Column(c.Key(d.ID)).Gap(6).Padding(10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					ui.Badge(c, string(d.Platform))
					ui.Text(c, d.Name).FontSize(12).Bold().Grow(1).SingleLine()
				})
				ui.Text(c, d.StatusHint).FontSize(11).TextColor(t.TextMuted)
				if d.Platform == devices.PlatformIOS {
					ui.Text(c, m.DevNoDeleteIOS()).FontSize(10.5).TextColor(t.TextMuted)
				}
				ui.Row(c).Gap(8).Children(func() {
					if d.Ready {
						ui.PrimaryButton(c, m.UsbReadAlbum()).Grow(1).Disabled(a.busy).OnClick(func() {
							a.scanUSBDevice(d)
						})
					} else {
						ui.Button(c, m.UsbSwitchToLAN()).Grow(1).OnClick(func() {
							a.sourceTab = 2
							a.ensureLANServer()
						})
					}
				})
			})
		}
	}

	if a.usbDiagnostic != "" {
		ui.Text(c, a.usbDiagnostic).FontSize(10.5).TextColor(t.TextMuted)
	}
}

func (a *app) renderLANSourceTab(c *ui.Context, t *ui.Theme, m locales.Messages) {
	if a.lanServer == nil {
		ui.Column(c).Gap(8).Center().Padding(12).Children(func() {
			ui.Text(c, m.LanIntro()).FontSize(12).TextColor(t.TextMuted)
			ui.PrimaryButton(c, m.LanStartServer()).OnClick(a.ensureLANServer)
		})
		return
	}

	ips := a.lanServer.IPs()
	if len(ips) > 1 {
		curIP := a.lanServer.SelectedIP()
		if ui.Select(c.Key("lan_ip_sel"), &curIP, ips).Label(m.LanIPLabel()).Changed() {
			a.lanServer.SetSelectedIP(curIP)
			a.refreshQRBitmap()
		}
	}

	ui.Column(c).Center().Gap(8).Padding(12).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
		if a.qrBitmap != nil {
			ui.Image(c, a.qrBitmap).Size(156, 156).Radius(6)
		}
		ui.Text(c, m.LanScanPrompt()).FontSize(12).Bold()
		urlStr := a.lanServer.URL()
		ui.Text(c, urlStr).FontSize(11).TextColor(t.Accent).SingleLine()

		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, m.LanCopyLink()).Clicked() {
				toastMsg := m.LanCopiedToast()
				c.WriteClipboardThen(urlStr, func(err error) {
					if err == nil {
						c.Toast(toastMsg)
					}
				})
			}
			ui.Button(c, m.LanRefreshIP()).OnClick(func() {
				a.lanServer.RefreshIPs()
				a.refreshQRBitmap()
			})
			ui.Button(c, m.LanStopServer()).OnClick(a.stopLANServer)
		})
	})

	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, m.LanAutoOrganize()).FontSize(12).Grow(1)
		if ui.Switch(c.Key("auto_lan_sw"), &a.autoOrganizeLAN).Label(m.LanAutoOrganize()).Changed() {
			a.persistConfig()
		}
	})

	if a.lanRecvCount > 0 {
		ui.Text(c, m.LanReceivedStats(int(a.lanRecvCount), formatBytes(a.lanRecvBytes))).
			FontSize(11).TextColor(t.Success)
	}
}

func (a *app) renderProfileBar(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c).Padding(7, 10).Gap(4).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			ui.Text(c, m.ProfileLabel()).FontSize(11.5).Bold().TextColor(t.TextMuted)
			ui.PopoverMenuButton(c.Key("profile_menu"), a.activeProfileName(m), func(menu *ui.Menu) {
				for _, prof := range a.profiles {
					p := prof
					if menu.Item(a.profileDisplayName(p, m)).Radio(p.ID == a.activeProfileID).Chosen() {
						a.switchProfile(p.ID)
					}
				}
			}).Label(m.ProfileLabel()).Grow(1)

			ui.Button(c.Key("profile_add_btn"), m.ProfileNewBtn()).Disabled(a.busy).OnClick(func() {
				a.addingProfile = !a.addingProfile
			})
			if len(a.profiles) > 1 {
				ui.Button(c.Key("profile_del_btn"), m.ProfileDeleteBtn()).Disabled(a.busy).OnClick(a.deleteActiveProfile)
			}
		})

		ui.Text(c, a.activeProfileSummary(m)).FontSize(10.5).TextColor(t.Accent).SingleLine()

		if a.addingProfile {
			ui.Row(c).Gap(6).Children(func() {
				ui.TextInput(c.Key("profile_new_input"), &a.newProfileName).
					Placeholder(m.ProfileNewPlaceholder()).
					Label(m.ProfileLabel()).
					Grow(1)
				ui.PrimaryButton(c.Key("profile_save_btn"), m.ProfileSaveBtn()).
					Disabled(strings.TrimSpace(a.newProfileName) == "").
					OnClick(func() {
						a.createProfile(a.newProfileName)
					})
			})
		}
	})
}

func (a *app) renderTargetCard(c *ui.Context, t *ui.Theme, m locales.Messages) {
	sectionCard(c, t, m.TargetSectionTitle(), func() {
		prevMode := a.targetModeIdx
		ui.Segmented(c.Key("target_mode_seg"), &a.targetModeIdx, m.TargetModeLocal(), m.TargetModeWebDAV()).
			FillEqually().Label(m.TargetSectionTitle())
		if a.targetModeIdx != prevMode {
			a.cfg.WebDAV.Enabled = a.targetModeIdx == 1
			a.persistConfig()
			a.rebuildPlan()
		}

		if a.targetModeIdx == 0 {
			ui.Row(c).Gap(8).Children(func() {
				if ui.TextInput(c.Key("target_dir_input"), &a.cfg.TargetDir).
					Placeholder(m.TargetPlaceholder()).
					Label(m.TargetInputLabel()).
					Disabled(a.busy).
					Grow(1).Changed() {
					a.persistConfig()
					a.rebuildPlan()
				}
				ui.Button(c, m.TargetBrowse()).Disabled(a.busy).OnClick(a.pickTargetDirectory)
			})
			ui.Text(c, m.TargetHint()).FontSize(11).TextColor(t.TextMuted)
			return
		}

		// WebDAV / NAS remote destination configuration
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, m.WebdavURLLabel()).FontSize(11).TextColor(t.TextMuted)
			if ui.TextInput(c.Key("webdav_url_in"), &a.cfg.WebDAV.BaseURL).
				Placeholder(m.WebdavURLPlaceholder()).
				Label(m.WebdavURLLabel()).
				Disabled(a.busy).Changed() {
				a.persistConfig()
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Gap(3).Grow(1).Children(func() {
					ui.Text(c, m.WebdavUserLabel()).FontSize(10.5).TextColor(t.TextMuted)
					if ui.TextInput(c.Key("webdav_user_in"), &a.cfg.WebDAV.Username).
						Label(m.WebdavUserLabel()).
						Disabled(a.busy).Changed() {
						a.persistConfig()
					}
				})
				ui.Column(c).Gap(3).Grow(1).Children(func() {
					ui.Text(c, m.WebdavPassLabel()).FontSize(10.5).TextColor(t.TextMuted)
					if ui.TextInput(c.Key("webdav_pass_in"), &a.cfg.WebDAV.Password).
						Password().
						Label(m.WebdavPassLabel()).
						Disabled(a.busy).Changed() {
						a.persistConfig()
					}
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Gap(3).Grow(1).Children(func() {
					ui.Text(c, m.WebdavSubPathLabel()).FontSize(10.5).TextColor(t.TextMuted)
					if ui.TextInput(c.Key("webdav_sub_in"), &a.cfg.WebDAV.SubPath).
						Placeholder(m.WebdavSubPathPlaceholder()).
						Label(m.WebdavSubPathLabel()).
						Disabled(a.busy).Changed() {
						a.persistConfig()
					}
				})
				testLbl := m.WebdavTestBtn()
				if a.testingWebDAV {
					testLbl = m.WebdavTesting()
				}
				ui.Button(c.Key("webdav_test_btn"), testLbl).Disabled(a.busy || a.testingWebDAV).OnClick(a.testWebDAVConnection)
			})
		})
	})
}

func (a *app) renderNamingCard(c *ui.Context, t *ui.Theme, m locales.Messages) {
	sectionCard(c, t, m.NamingSectionTitle(), func() {
		ui.Text(c, m.NamingFormatHeading()).FontSize(12).Bold()

		prevFmt := a.formatIdx
		ui.Column(c).Gap(6).Children(func() {
			a.renderFormatOption(c, t, 0,
				m.NamingDateTimeTitle(),
				m.NamingDateTimeDesc(),
			)
			a.renderFormatOption(c, t, 1,
				m.NamingDateTitle(),
				m.NamingDateDesc(),
			)
			a.renderFormatOption(c, t, 2,
				m.NamingCustomTitle(),
				m.NamingCustomDesc(),
			)
		})
		if a.formatIdx != prevFmt {
			switch a.formatIdx {
			case 1:
				a.cfg.Format = organizer.FormatDateSeq
			case 2:
				a.cfg.Format = organizer.FormatCustom
				if strings.TrimSpace(a.cfg.DirTemplate) == "" {
					a.cfg.DirTemplate = organizer.DefaultDirTemplate
				}
				if strings.TrimSpace(a.cfg.NameTemplate) == "" {
					a.cfg.NameTemplate = organizer.DefaultNameTemplate
				}
			default:
				a.cfg.Format = organizer.FormatDateTimeSeq
			}
			a.persistConfig()
			a.rebuildPlan()
		}

		if a.formatIdx == 2 {
			ui.Column(c).Gap(6).Padding(9, 10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Text(c, m.NamingDirTmplLabel()).FontSize(11).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("dir_tmpl_input"), &a.cfg.DirTemplate).
					Placeholder(organizer.DefaultDirTemplate).
					Label(m.NamingDirTmplLabel()).
					Disabled(a.busy).Changed() {
					a.persistConfig()
					a.rebuildPlan()
				}

				ui.Text(c, m.NamingNameTmplLabel()).FontSize(11).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("name_tmpl_input"), &a.cfg.NameTemplate).
					Placeholder(organizer.DefaultNameTemplate).
					Label(m.NamingNameTmplLabel()).
					Disabled(a.busy).Changed() {
					a.persistConfig()
					a.rebuildPlan()
				}

				ui.Text(c, m.NamingVarsHint()).FontSize(10.5).TextColor(t.TextMuted)
				ui.Row(c).Wrap().Gap(4).Children(func() {
					for _, token := range organizer.TemplateVariables {
						tok := token
						ui.Button(c.Key("var_"+tok), tok).Disabled(a.busy).OnClick(func() {
							a.cfg.NameTemplate += tok
							a.persistConfig()
							a.rebuildPlan()
						})
					}
				})

				if err := organizer.ValidateTemplates(a.cfg.DirTemplate, a.cfg.NameTemplate); err != nil {
					ui.Text(c, m.NamingTmplInvalid(err.Error())).FontSize(11).TextColor(t.Danger)
				} else {
					sampleNow := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
					ui.Text(c, m.NamingTmplPreview(organizer.FormatSamplePath(a.cfg, sampleNow, 1))).
						FontSize(11).TextColor(t.Accent).SingleLine()
				}
			})
		}

		ui.Divider(c)

		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, m.NamingActionLabel()).FontSize(12).Grow(1)
			prevAct := a.actionIdx
			ui.Segmented(c.Key("act_seg"), &a.actionIdx, m.NamingActionCopy(), m.NamingActionMove()).Label(m.NamingActionLabel())
			if a.actionIdx != prevAct {
				if a.actionIdx == 1 {
					a.cfg.Action = organizer.ActionMove
				} else {
					a.cfg.Action = organizer.ActionCopy
				}
				a.persistConfig()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, m.NamingDedupTitle()).FontSize(12)
				ui.Text(c, m.NamingDedupDesc()).FontSize(10.5).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("dedup_sw"), &a.cfg.SkipDuplicates).Label(m.NamingDedupTitle()).Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlanAsync()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, m.NamingLiveTitle()).FontSize(12)
				ui.Text(c, m.NamingLiveDesc()).FontSize(10.5).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("live_sw"), &a.cfg.PairLivePhotos).Label(m.NamingLiveTitle()).Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlanAsync()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, m.NamingHeicTitle()).FontSize(12)
				if backend := converter.BackendName(); backend != "" {
					ui.Text(c, m.NamingHeicDesc(backend)).FontSize(10.5).TextColor(t.TextMuted)
				} else {
					ui.Text(c, m.NamingHeicUnavailable()).FontSize(10.5).TextColor(t.TextMuted)
				}
			})
			if ui.Switch(c.Key("heic_jpg_sw"), &a.cfg.ConvertHEICToJPG).
				Label(m.NamingHeicTitle()).
				Disabled(a.busy || !converter.Available()).Changed() {
				a.persistConfig()
				a.rebuildPlan()
			}
		})
		if a.cfg.ConvertHEICToJPG {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.NamingHeicQuality()).FontSize(11).TextColor(t.TextMuted).Grow(1)
				if ui.TextInput(c.Key("heic_qual_in"), &a.heicQualityStr).
					Placeholder("92").
					Label(m.NamingHeicQuality()).
					Width(72).
					Disabled(a.busy).Changed() {
					q, err := strconv.Atoi(strings.TrimSpace(a.heicQualityStr))
					if err != nil {
						q = converter.DefaultJPEGQuality
					}
					a.cfg.HEICQuality = converter.ClampQuality(q)
					a.persistConfig()
				}
			})
		}

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, m.NamingDeleteDeviceTitle()).FontSize(12)
				ui.Text(c, m.NamingDeleteDeviceDesc()).FontSize(10.5).TextColor(t.TextMuted)
			})
			ui.Switch(c.Key("del_dev_sw"), &a.cfg.DeleteDeviceOriginals).Label(m.NamingDeleteDeviceTitle()).Disabled(a.busy)
		})
	})
}

func (a *app) renderFormatOption(c *ui.Context, t *ui.Theme, idx int, title, subtitle string) {
	selected := a.formatIdx == idx
	borderCol := t.Border
	bgCol := t.Background
	if selected {
		borderCol = t.Accent
		bgCol = t.Accent.Alpha(0.09)
	}
	card := ui.Column(c.Key(fmt.Sprintf("fmt_opt_%d", idx))).Padding(9, 11).Gap(3).Radius(8).
		Background(bgCol).Border(1.5, borderCol).Cursor(ui.CursorPointer)
	if !a.busy && card.Clicked() {
		a.formatIdx = idx
	}
	card.Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			indicator := "○"
			if selected {
				indicator = "●"
			}
			ui.Text(c, indicator).FontSize(12).TextColor(t.Accent).Bold()
			ui.Text(c, title).FontSize(12.5).Bold()
		})
		ui.Text(c, subtitle).FontSize(11).TextColor(t.TextMuted)
	})
}

func (a *app) renderBottomCTA(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c).Padding(14, 16).Gap(8).Background(t.Surface.Alpha(0.5)).Children(func() {
		if a.busy {
			ui.Row(c).Gap(8).Children(func() {
				ui.Spinner(c)
				ui.Text(c, a.progress.Phase).FontSize(12).Bold().Grow(1).SingleLine()
				if a.cancelJob != nil {
					ui.Button(c, m.CtaCancel()).OnClick(func() {
						if a.cancelJob != nil {
							a.cancelJob()
						}
					})
				}
			})
			return
		}

		pendingCount := 0
		for _, it := range a.planItems {
			if it.Status == organizer.StatusPending {
				pendingCount++
			}
		}

		btnLabel := m.CtaStartIdle()
		if pendingCount > 0 {
			btnLabel = m.CtaStartCount(pendingCount)
		}
		tmplValid := a.cfg.Format != organizer.FormatCustom ||
			organizer.ValidateTemplates(a.cfg.DirTemplate, a.cfg.NameTemplate) == nil
		hasTarget := a.cfg.WebDAV.Active() || (!a.cfg.WebDAV.Enabled && strings.TrimSpace(a.cfg.TargetDir) != "")
		datesValid := organizer.ValidateFilterDates(a.cfg.Filter) == organizer.FilterDateOK
		canStart := pendingCount > 0 && hasTarget && datesValid && !a.rebuildingPlan && tmplValid
		ui.PrimaryButton(c.Key("start_organize_btn"), btnLabel).
			Height(38).
			Disabled(!canStart).
			OnClick(a.startOrganize)
	})
}

func (a *app) renderFilterCard(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c).Padding(11, 14).Gap(8).Radius(10).Background(t.Surface).Border(1, t.Border).Children(func() {
		active := a.activeFilterCount()
		toggleLabel := m.FilterSectionToggleShow()
		if a.showFilters {
			toggleLabel = m.FilterSectionToggleHide()
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Button(c.Key("toggle_filters_btn"), toggleLabel).OnClick(func() {
				a.showFilters = !a.showFilters
			})
			if active > 0 {
				ui.Badge(c, m.FilterActiveBadge(active))
			}
			ui.Spacer(c)
			if a.showFilters && a.hasNonDefaultFilters() {
				ui.Button(c.Key("reset_filters_btn"), m.FilterReset()).Disabled(a.busy).OnClick(a.resetFilters)
			}
		})

		if !a.showFilters {
			return
		}

		ui.Divider(c)

		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, m.FilterSkipBundles()).FontSize(11.5).Grow(1)
			if ui.Switch(c.Key("flt_bundles_sw"), &a.cfg.Filter.SkipMacOSBundles).Label(m.FilterSkipBundles()).Disabled(a.busy).Changed() {
				a.persistConfig()
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, m.FilterExcludeTIFF()).FontSize(11.5).Grow(1)
			if ui.Switch(c.Key("flt_tiff_sw"), &a.cfg.Filter.ExcludeTIFF).Label(m.FilterExcludeTIFF()).Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlan()
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, m.FilterExcludeGIF()).FontSize(11.5).Grow(1)
			if ui.Switch(c.Key("flt_gif_sw"), &a.cfg.Filter.ExcludeGIF).Label(m.FilterExcludeGIF()).Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlan()
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, m.FilterSkipScreenshots()).FontSize(11.5).Grow(1)
			if ui.Switch(c.Key("flt_screen_sw"), &a.cfg.Filter.SkipScreenshots).Label(m.FilterSkipScreenshots()).Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlan()
			}
		})

		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, m.FilterMinSizeKB()).FontSize(11).TextColor(t.TextMuted)
			if ui.TextInput(c.Key("flt_min_size"), &a.minSizeStr).
				Placeholder("0").
				Label(m.FilterMinSizeKB()).
				Disabled(a.busy).Changed() {
				v, err := strconv.ParseInt(strings.TrimSpace(a.minSizeStr), 10, 64)
				if err != nil || v < 0 {
					v = 0
				}
				a.cfg.Filter.MinSizeKB = v
				a.persistConfig()
				a.rebuildPlan()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, m.FilterDateFrom()).FontSize(10.5).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("flt_date_from"), &a.cfg.Filter.DateFrom).
					Placeholder("2026-01-01").
					Label(m.FilterDateFrom()).
					Disabled(a.busy).Changed() {
					a.persistConfig()
					a.rebuildPlan()
				}
			})
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, m.FilterDateTo()).FontSize(10.5).TextColor(t.TextMuted)
				if ui.TextInput(c.Key("flt_date_to"), &a.cfg.Filter.DateTo).
					Placeholder("2026-12-31").
					Label(m.FilterDateTo()).
					Disabled(a.busy).Changed() {
					a.persistConfig()
					a.rebuildPlan()
				}
			})
		})

		if dateErr := a.filterDateErrorText(m); dateErr != "" {
			ui.Text(c, dateErr).FontSize(11).TextColor(t.Danger)
		}
	})
}

func (a *app) renderRightWorkspace(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c).Grow(1).Padding(16, 20).Gap(12).AlignItems(ui.Stretch).Children(func() {
		a.renderSummaryRow(c, t, m)

		if a.busy {
			a.renderProgressCard(c, t)
		} else if a.statusBanner != "" {
			a.renderStatusBanner(c, t, m)
		}

		a.renderTableToolbar(c, t, m)
		if len(a.filteredPlan) > 0 {
			a.renderBatchBar(c, t, m)
		}

		if len(a.sourceItems) == 0 {
			a.syncPreviewPresentation(true)
			a.renderEmptyWorkspace(c, t, m)
		} else {
			canFitInline := a.canFitInlinePreview(c)
			a.syncPreviewSelection()
			a.syncPreviewPresentation(canFitInline)
			ui.Row(c).Grow(1).Gap(12).AlignItems(ui.Stretch).Children(func() {
				a.renderPlanTable(c, t, m)
				if a.showPreview && canFitInline {
					a.renderPreviewPane(c, t, m)
				}
			})
		}
	})
}

func (a *app) renderSummaryRow(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
		statCard(c, t, m.SummaryTotalTitle(),
			m.SummaryTotalValue(a.summary.Total),
			m.SummaryTotalSub(a.summary.Photos, a.summary.Videos, formatBytes(a.summary.TotalBytes)),
			t.Accent,
		)
		statCard(c, t, m.SummaryMonthsTitle(),
			m.SummaryMonthsValue(a.summary.YearMonths),
			m.SummaryMonthsSub(a.summary.LivePairs),
			t.Text,
		)
		statCard(c, t, m.SummaryPlannedTitle(),
			fmt.Sprintf("%d / %d", a.summary.Planned-a.summary.Completed, a.summary.Duplicates),
			m.SummaryPlannedSub(),
			t.Warning,
		)
		statCard(c, t, m.SummaryDoneTitle(),
			m.SummaryDoneValue(a.summary.Completed),
			failureSummaryText(m, a.summary.Failed),
			t.Success,
		)
	})
}

func failureSummaryText(m locales.Messages, failed int) string {
	if failed > 0 {
		return m.SummaryDoneSubFailed(failed)
	}
	return m.SummaryDoneSubOK()
}

func (a *app) renderProgressCard(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Padding(12, 14).Gap(6).Radius(8).Background(t.Surface).Border(1, t.Accent.Alpha(0.45)).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, a.progress.Phase).FontSize(12.5).Bold().Grow(1)
			if a.progress.Total > 0 {
				ui.Textf(c, "%d / %d", a.progress.Current, a.progress.Total).FontSize(12).TextColor(t.TextMuted)
			}
		})
		pct := -1.0
		if a.progress.BytesTotal > 0 {
			pct = float64(a.progress.BytesDone) / float64(a.progress.BytesTotal)
		} else if a.progress.Total > 0 {
			pct = float64(a.progress.Current) / float64(a.progress.Total)
		}
		ui.Progress(c, pct).Label(a.progress.Phase)
		if a.progress.CurrentFile != "" {
			ui.Text(c, a.progress.CurrentFile).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

func (a *app) renderStatusBanner(c *ui.Context, t *ui.Theme, m locales.Messages) {
	accent := t.Success
	if a.statusIsErr {
		accent = t.Danger
	}
	ui.Row(c).Padding(9, 12).Gap(8).Radius(8).Background(accent.Alpha(0.1)).Border(1, accent.Alpha(0.35)).Children(func() {
		ui.Icon(c, iconCheckCircle).FontSize(15).TextColor(accent)
		ui.Text(c, a.statusBanner).FontSize(12).Grow(1)
		if !a.statusIsErr && a.lastBatchID != "" {
			if rec, ok := a.findBatchByID(a.lastBatchID); ok && !rec.Undone && rec.ReversibleCount() > 0 {
				ui.Button(c.Key("banner_undo_btn"), m.BannerUndoBtn()).Disabled(a.busy).OnClick(func() {
					a.confirmUndoBatch(rec)
				})
			}
		}
		if ui.Button(c, m.BannerClose()).Clicked() {
			a.statusBanner = ""
		}
	})
}

func (a *app) renderHistoryModal(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Modal(c.Key("history_modal"), &a.showHistoryModal, func() {
		ui.Column(c).Width(560).Height(460).Padding(16).Gap(10).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.HistoryTitle()).FontSize(15).Bold().Grow(1)
				ui.Button(c.Key("history_close_btn"), m.BannerClose()).OnClick(func() {
					a.showHistoryModal = false
				})
			})
			ui.Text(c, m.HistoryNonReversibleNote()).FontSize(11).TextColor(t.TextMuted)
			ui.Divider(c)

			if len(a.history) == 0 {
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Text(c, m.HistoryEmpty()).FontSize(12.5).TextColor(t.TextMuted)
				})
				return
			}

			ui.Scroll(c.Key("history_scroll")).TrackScroll(&a.historyScroll).Grow(1).Gap(8).Children(func() {
				for _, rec := range a.history {
					batch := rec
					actLabel := m.NamingActionCopy()
					if batch.Action == organizer.ActionMove {
						actLabel = m.NamingActionMove()
					}
					ui.Column(c.Key("hist_"+batch.ID)).Padding(10, 12).Gap(5).Radius(8).
						Background(t.Surface).Border(1, t.Border).Children(func() {
						ui.Row(c).Gap(8).Children(func() {
							ui.Text(c, batch.CreatedAt.In(time.Local).Format("2006-01-02 15:04:05")).FontSize(12.5).Bold().Grow(1)
							if batch.Undone {
								ui.Badge(c, m.HistoryUndoneBadge())
							} else if batch.ReversibleCount() == 0 {
								ui.Badge(c, m.HistoryNonReversible())
							} else {
								ui.Button(c.Key("undo_"+batch.ID), m.HistoryUndoBtn()).Disabled(a.busy).OnClick(func() {
									a.confirmUndoBatch(batch)
								})
							}
						})
						ui.Text(c, m.HistoryBatchMeta(batch.Completed, batch.Duplicates, actLabel)).FontSize(11.5).TextColor(t.Text)
						ui.Text(c, batch.TargetDir).FontSize(11).TextColor(t.TextMuted).SingleLine()
					})
				}
			})
		})
	})
}

func (a *app) renderBatchBar(c *ui.Context, t *ui.Theme, m locales.Messages) {
	checked := a.checkedFilteredItems()
	checkedCount := len(checked)
	trashable := 0
	for _, it := range checked {
		if canTrashLocalSource(it.Source) {
			trashable++
		}
	}

	ui.Row(c).Gap(8).Children(func() {
		ui.Button(c.Key("batch_sel_all"), m.BatchSelectAll()).Disabled(a.busy).OnClick(a.selectAllFiltered)
		ui.Button(c.Key("batch_sel_inv"), m.BatchInvertSel()).Disabled(a.busy).OnClick(a.invertSelection)
		if checkedCount > 0 {
			ui.Button(c.Key("batch_sel_clear"), m.BatchClearSel()).Disabled(a.busy).OnClick(a.clearSelection)
			ui.Badge(c, m.BatchSelectedCount(checkedCount))
			ui.Spacer(c)
			ui.Button(c.Key("batch_time_btn"), m.TimeAdjustBtn()).Disabled(a.busy).OnClick(func() {
				ids := make([]string, 0, len(checked))
				for _, it := range checked {
					ids = append(ids, it.Source.ID)
				}
				a.openTimeAdjustModal(ids)
			})
			ui.Button(c.Key("batch_remove_btn"), m.BatchRemoveBtn()).Disabled(a.busy).OnClick(a.batchRemoveChecked)
			if trashable > 0 {
				ui.Button(c.Key("batch_trash_btn"), m.BatchTrashBtn()).Disabled(a.busy).OnClick(a.confirmBatchTrashChecked)
			}
		} else {
			ui.Spacer(c)
			ui.Text(c, m.ShortcutHint()).FontSize(11).TextColor(t.TextMuted).SingleLine()
		}
	})
}

func (a *app) renderTableToolbar(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Row(c).Gap(10).Children(func() {
		prevFilter := a.filterTab
		ui.Segmented(c.Key("filter_seg"), &a.filterTab,
			m.FilterAll(), m.FilterPhotos(), m.FilterVideos(), m.FilterLive(), m.FilterDuplicates(), m.FilterDone(),
		).Label(m.FilterLabel())
		if a.filterTab != prevFilter {
			a.applyFilters()
		}

		ui.Spacer(c)

		if ui.SearchField(c.Key("plan_search"), &a.searchQuery).
			Placeholder(m.SearchPlaceholder()).
			Label(m.SearchLabel()).
			Width(220).Changed() {
			a.applyFilters()
		}

		if len(a.sourceItems) >= 2 {
			ui.Button(c.Key("find_similar_btn"), m.SimilarBtn()).Disabled(a.busy).OnClick(func() {
				a.showSimilarModal = true
			})
		}

		previewBtnLabel := m.PreviewToggleShow()
		if a.showPreview {
			previewBtnLabel = m.PreviewToggleHide()
		}
		ui.Button(c.Key("toggle_preview_btn"), previewBtnLabel).OnClick(func() {
			a.showPreview = !a.showPreview
			if !a.showPreview {
				a.previewPopupMode = false
				a.closePreviewWindowForDock()
				a.clearPreviewMedia()
			} else if a.selectedRow < 0 && len(a.filteredPlan) > 0 {
				a.selectedRow = 0
			}
		})
	})
}

func (a *app) renderEmptyWorkspace(c *ui.Context, t *ui.Theme, m locales.Messages) {
	emptyZone := ui.Column(c.Key("empty_drop")).Grow(1).Center().Gap(12).Padding(32).
		Radius(12).Border(1, t.Border).BorderStyle(ui.BorderDashed).Background(t.Surface.Alpha(0.25))
	if emptyZone.FileDragOver() {
		emptyZone.Border(2, t.Accent).Background(t.Accent.Alpha(0.08))
	}
	if dropped := emptyZone.DroppedFiles(); len(dropped) > 0 && !a.busy {
		a.addLocalPaths(dropped)
	}
	emptyZone.Children(func() {
		ui.Box(c).Size(54, 54).Radius(16).Background(t.Accent.Alpha(0.12)).Center().Children(func() {
			ui.Icon(c, iconSparkles).FontSize(26).TextColor(t.Accent)
		})
		ui.Text(c, m.EmptyTitle()).FontSize(16).Bold()
		sampleNow := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
		ui.Text(c, m.NamingTmplPreview(organizer.FormatSamplePath(a.cfg, sampleNow, 1))).
			FontSize(12.5).TextColor(t.TextMuted)

		ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Children(func() {
			ui.PrimaryButton(c, m.EmptyBtnLocal()).OnClick(a.pickSourceDirectory)
			ui.Button(c, m.EmptyBtnUSB()).OnClick(func() {
				a.sourceTab = 1
				a.refreshUSBDevices()
			})
			ui.Button(c, m.EmptyBtnLAN()).OnClick(func() {
				a.sourceTab = 2
				a.ensureLANServer()
			})
		})
	})
}

func (a *app) renderPlanTable(c *ui.Context, t *ui.Theme, m locales.Messages) {
	cols := []ui.TableColumn{
		{ID: "sel", Title: m.ColSelect(), Width: 36, Fixed: true, Align: ui.Center},
		{ID: "kind", Title: m.ColKind(), Width: 84, Fixed: true},
		{ID: "orig", Title: m.ColOrig(), Width: 175},
		{ID: "time", Title: m.ColTime(), Width: 215},
		{ID: "dest", Title: m.ColDest(), Width: 0},
		{ID: "size", Title: m.ColSize(), Width: 86, Align: ui.End},
		{ID: "status", Title: m.ColStatus(), Width: 98, Align: ui.Center},
	}

	rows := a.filteredPlan
	a.tableState.Key = func(i int) any {
		if i >= 0 && i < len(rows) {
			return rows[i].Source.ID
		}
		return i
	}
	a.tableState.Selected = &a.selectedRow
	a.tableState.CellMenu = func(menu *ui.Menu, row, _ int) {
		if row < 0 || row >= len(rows) {
			return
		}
		it := rows[row]
		if it.Status == organizer.StatusDone && it.DestFullPath != "" {
			if menu.Item(m.MenuRevealDest()).Chosen() && a.win != nil {
				mygo.Shell.ShowItemInFolder(it.DestFullPath)
			}
		}
		if it.Source.LocalPath != "" {
			if menu.Item(m.MenuRevealSrc()).Chosen() && a.win != nil {
				mygo.Shell.ShowItemInFolder(it.Source.LocalPath)
			}
		}
		menu.Separator()
		if menu.Item(m.MenuAdjustTime()).Disabled(a.busy).Chosen() {
			a.openTimeAdjustModal([]string{it.Source.ID})
		}
		if menu.Item(m.MenuRemoveFromList()).Disabled(a.busy).Chosen() {
			a.removePlanItem(it)
		}
		if it.Status == organizer.StatusDone && it.DestFullPath != "" {
			if menu.Item(m.MenuDeleteArchived()).Disabled(a.busy).Chosen() {
				a.confirmDeleteArchivedItem(it)
			}
		} else if canTrashLocalSource(it.Source) {
			if menu.Item(m.MenuTrashLocal()).Disabled(a.busy).Chosen() {
				a.confirmTrashLocalItem(it)
			}
		}
	}

	ui.Column(c).Grow(1).Radius(10).Clip().Border(1, t.Border).Background(t.Background).Children(func() {
		tbl := ui.Table(c.Key("plan_table"), &a.tableState, cols, len(rows), func(row, col int) {
			if row < 0 || row >= len(rows) {
				return
			}
			it := rows[row]
			selected := row == a.selectedRow
			muted := t.TextMuted
			normal := t.Text
			if selected {
				muted = t.AccentText.Alpha(0.85)
				normal = t.AccentText
			}

			switch col {
			case 0:
				checked := a.isChecked(it.Source.ID)
				id := it.Source.ID
				borderCol := t.Border
				if selected {
					borderCol = t.AccentText.Alpha(0.8)
				}
				fillCol := t.Accent
				checkCol := t.AccentText
				if selected && checked {
					fillCol = t.AccentText
					checkCol = t.Accent
				}
				ui.Box(c.Key("chk_"+id)).
					Size(16, 16).
					Radius(4).
					Role(ui.RoleCheckBox).
					Checked(checked).
					Label(it.Source.OrigName).
					Cursor(ui.CursorPointer).
					OnClick(func() {
						a.toggleCheck(id)
					}).
					Draw(func(p *ui.Painter, r ui.Rect) {
						if checked {
							p.Fill(r, fillCol, 4)
							p.Line(r.X+3.5, r.Y+8.2, r.X+6.8, r.Y+11.5, 1.8, checkCol)
							p.Line(r.X+6.8, r.Y+11.5, r.X+12.5, r.Y+4.8, 1.8, checkCol)
						} else {
							p.Stroke(r, borderCol, 4, 1.2)
						}
					})
			case 1:
				label := m.KindPhoto()
				switch {
				case it.Source.Kind == metadata.MediaSidecar:
					label = m.KindSidecar()
				case it.Source.MotionPhoto:
					label = m.KindMotionPhoto()
				case it.CompanionKind == "raw_jpg":
					label = m.KindRawPair()
				case it.PairedLive && it.Source.Kind == metadata.MediaVideo:
					label = m.KindLiveVideo()
				case it.PairedLive && it.CompanionKind == "live":
					label = m.KindLivePhoto()
				case it.Source.Kind == metadata.MediaVideo:
					label = m.KindVideo()
				}
				ui.Text(c, label).FontSize(11.5).TextColor(muted).SingleLine()
			case 2:
				ui.Text(c, it.Source.OrigName).FontSize(12).TextColor(normal).SingleLine()
			case 3:
				ts := fmt.Sprintf("%s (%s)", it.Source.CaptureTime.Format("2006-01-02 15:04:05"), localizeTimeSource(m, it.Source.TimeSource))
				ui.Text(c, ts).FontSize(11.5).TextColor(muted).SingleLine()
			case 4:
				ui.Text(c, it.DestRelPath).FontSize(12).Bold().TextColor(normal).SingleLine()
			case 5:
				ui.Text(c, formatBytes(it.Source.Size)).FontSize(11.5).TextColor(muted).SingleLine()
			case 6:
				stColor := normal
				if !selected {
					switch it.Status {
					case organizer.StatusDone:
						stColor = t.Success
					case organizer.StatusDuplicate:
						stColor = t.Warning
					case organizer.StatusFailed:
						stColor = t.Danger
					default:
						stColor = t.Accent
					}
				}
				ui.Text(c, localizeStatus(m, it.Status)).FontSize(11.5).Bold().TextColor(stColor).SingleLine()
			}
		}).Grow(1).KeepScrollbars(true)

		if tbl.Submitted() && a.selectedRow >= 0 && a.selectedRow < len(rows) && a.win != nil {
			it := rows[a.selectedRow]
			if it.Status == organizer.StatusDone && it.DestFullPath != "" {
				mygo.Shell.ShowItemInFolder(it.DestFullPath)
			} else if it.Source.LocalPath != "" {
				mygo.Shell.ShowItemInFolder(it.Source.LocalPath)
			}
		}
	})
}

func localizeStatus(m locales.Messages, st organizer.ItemStatus) string {
	switch st {
	case organizer.StatusDone:
		return m.StatusDone()
	case organizer.StatusDuplicate:
		return m.StatusDuplicate()
	case organizer.StatusFailed:
		return m.StatusFailed()
	default:
		return m.StatusPending()
	}
}

func localizeTimeSource(m locales.Messages, src string) string {
	switch src {
	case "文件名时间":
		return m.TimeSourceFilename()
	case "设备文件时间":
		return m.TimeSourceDevice()
	case "文件创建时间":
		return m.TimeSourceCreated()
	case "文件修改时间":
		return m.TimeSourceModified()
	case "校准时间":
		return m.TimeSourceAdjusted()
	default:
		return src
	}
}

func sectionCard(c *ui.Context, t *ui.Theme, title string, body func()) {
	ui.Column(c).Padding(13, 14).Gap(10).Radius(10).
		Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, title).FontSize(13).Bold()
		body()
	})
}

func statCard(c *ui.Context, t *ui.Theme, label, val, sub string, valColor ui.Color) {
	ui.Column(c).Grow(1).Basis(0).Padding(11, 14).Gap(4).Radius(10).
		Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, val).FontSize(19).Bold().TextColor(valColor).SingleLine()
		ui.Text(c, sub).FontSize(11).TextColor(t.TextMuted).SingleLine()
	})
}

func formatBytes(b int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func main() {
	mygo.App.SetName("Lumio")
	mygo.App.SetVersion("2.0.0")

	a := newApp()

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		if a.cancelJob != nil {
			a.cancelJob()
		}
		a.destroyPreviewWindow()
		a.clearPreviewMedia()
		a.stopLANServer()
		a.cleanupStagingDirs()
	})

	mygo.App.WhenReady(func() {
		if a.language != "" {
			mygo.App.SetLocale(a.language)
		} else if chosen := mygo.App.ChosenLocale(); chosen != "" {
			a.language = chosen
		}
		a.usbDiagnostic = devices.DiagnosticSummaryIn(a.activeLocale(nil))
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     a.msgs(nil).AppWindowTitle(),
			Width:     1240,
			Height:    760,
			MinWidth:  960,
			MinHeight: 600,
			StateKey:  "lumio-main",
			Content:   ui.View(a.view),
		})
		mygo.App.OnLocaleChanged(func(_ string) {
			a.updateUI(func() {
				a.usbDiagnostic = devices.DiagnosticSummaryIn(a.activeLocale(nil))
				if a.win != nil {
					a.win.SetTitle(a.msgs(nil).AppWindowTitle())
				}
				if a.previewWin != nil {
					title := a.previewWindowTitle()
					a.previewWinTitle = title
					a.previewWin.SetTitle(title)
				}
			})
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
