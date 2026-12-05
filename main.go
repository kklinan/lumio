package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"lumio/internal/devices"
	"lumio/internal/lantransfer"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
)

type app struct {
	win *mygo.Window

	// Persistent configuration
	cfg             organizer.Config
	autoOrganizeLAN bool
	themeMode       int // 0: 跟随系统, 1: 浅色, 2: 深色

	// UI navigation & selection states
	sourceTab   int // 0: 本地目录, 1: USB 手机直连, 2: 扫码无线传图
	formatIdx   int // 0: 年月日时分秒+序号, 1: 年月日+序号
	actionIdx   int // 0: 复制, 1: 移动
	filterTab   int // 0: 全部, 1: 照片, 2: 视频, 3: 实况配对, 4: 重复跳过, 5: 已完成
	searchQuery string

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
	leftScroll  ui.ScrollState
	tableState  ui.ListState
	selectedRow int
}

func newApp() *app {
	st := loadSettings()
	fmtIdx := 0
	if st.Format == organizer.FormatDateSeq {
		fmtIdx = 1
	}
	actIdx := 0
	if st.Action == organizer.ActionMove {
		actIdx = 1
	}
	return &app{
		cfg: organizer.Config{
			TargetDir:      st.TargetDir,
			Format:         st.Format,
			Action:         st.Action,
			SkipDuplicates: st.SkipDuplicates,
			PairLivePhotos: st.PairLivePhotos,
		},
		autoOrganizeLAN: st.AutoOrganizeLAN,
		themeMode:       st.ThemeMode,
		formatIdx:       fmtIdx,
		actionIdx:       actIdx,
		selectedRow:     -1,
		usbDiagnostic:   devices.DiagnosticSummary(),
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

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.renderTopBar(c, t)
		ui.Divider(c)
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			a.renderLeftSidebar(c, t)
			ui.Divider(c)
			a.renderRightWorkspace(c, t)
		})
	})
}

func (a *app) renderTopBar(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Padding(12, 20).Gap(12).Background(t.Surface.Alpha(0.55)).Children(func() {
		ui.Box(c).Size(34, 34).Radius(9).Background(t.Accent).Center().Children(func() {
			ui.Icon(c, iconCamera).FontSize(18).TextColor(t.AccentText)
		})
		ui.Column(c).Gap(2).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "Lumio 相册整理").FontSize(16).Bold()
				ui.Badge(c, "iOS & Android")
			})
			ui.Text(c, "按拍摄日期归档至 年/月 目录 · 按创建时间自动排序重命名").FontSize(12).TextColor(t.TextMuted)
		})

		ui.Spacer(c)

		if strings.TrimSpace(a.cfg.TargetDir) != "" {
			if ui.Button(c, "打开目标目录").OnClick(func() {
				_ = os.MkdirAll(a.cfg.TargetDir, 0o755)
				if a.win != nil {
					_ = mygo.Shell.OpenPath(a.cfg.TargetDir)
				}
			}).Hovered() {
				// handled by Button
			}
		}

		prevTheme := a.themeMode
		ui.Segmented(c.Key("theme_seg"), &a.themeMode, "自动", "浅色", "深色").Label("外观主题")
		if a.themeMode != prevTheme {
			a.persistConfig()
		}
	})
}

func (a *app) renderLeftSidebar(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Width(372).Shrink(0).AlignItems(ui.Stretch).Background(t.Surface.Alpha(0.3)).Children(func() {
		ui.Scroll(c.Key("left_scroll")).TrackScroll(&a.leftScroll).Grow(1).Padding(16).Gap(14).Children(func() {
			a.renderSourceCard(c, t)
			a.renderTargetCard(c, t)
			a.renderNamingCard(c, t)
		})

		ui.Divider(c)
		a.renderBottomCTA(c, t)
	})
}

func (a *app) renderSourceCard(c *ui.Context, t *ui.Theme) {
	sectionCard(c, t, "1. 选择相册来源", func() {
		prevTab := a.sourceTab
		ui.Segmented(c.Key("src_tab"), &a.sourceTab, "本地目录", "USB 手机", "扫码快传").FillEqually().Label("相册来源")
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
			a.renderLocalSourceTab(c, t)
		case 1:
			a.renderUSBSourceTab(c, t)
		case 2:
			a.renderLANSourceTab(c, t)
		}
	})
}

func (a *app) renderLocalSourceTab(c *ui.Context, t *ui.Theme) {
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
		ui.Text(c, "拖拽照片/视频或相册文件夹到此处").FontSize(12).Bold()
		ui.Text(c, "支持 JPG / HEIC / PNG / RAW / MP4 / MOV 等格式").FontSize(11).TextColor(t.TextMuted)
	})

	ui.Row(c).Gap(8).Children(func() {
		ui.Button(c, "选择文件夹").Grow(1).Disabled(a.busy).OnClick(a.pickSourceDirectory)
		ui.Button(c, "选择文件").Grow(1).Disabled(a.busy).OnClick(a.pickSourceFiles)
		if len(a.sourceItems) > 0 {
			ui.Button(c, "清空").Disabled(a.busy).OnClick(a.clearItems)
		}
	})

	if len(a.localRoots) > 0 {
		ui.Column(c).Gap(4).Padding(8, 10).Radius(6).Background(t.Background).Border(1, t.Border).Children(func() {
			ui.Textf(c, "已添加 %d 个来源路径：", len(a.localRoots)).FontSize(11).TextColor(t.TextMuted)
			limit := min(len(a.localRoots), 3)
			for i := 0; i < limit; i++ {
				ui.Text(c, a.localRoots[i]).FontSize(11).SingleLine()
			}
			if len(a.localRoots) > 3 {
				ui.Textf(c, "… 及其他 %d 个路径", len(a.localRoots)-3).FontSize(11).TextColor(t.TextMuted)
			}
		})
	}
}

func (a *app) renderUSBSourceTab(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(8).Children(func() {
		ui.Row(c).Gap(6).Grow(1).Children(func() {
			ui.Icon(c, iconSmartphone).FontSize(15).TextColor(t.Accent)
			if a.discoveringUSB {
				ui.Text(c, "正在扫描 USB 设备…").FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Textf(c, "已发现 %d 台设备", len(a.usbDevices)).FontSize(12).Bold()
			}
		})
		ui.Button(c, "刷新设备").Disabled(a.discoveringUSB || a.busy).OnClick(a.refreshUSBDevices)
	})

	if len(a.usbDevices) == 0 {
		ui.Column(c).Gap(6).Padding(10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
			ui.Text(c, "暂未检测到连接的苹果或安卓手机").FontSize(12).Bold()
			ui.Text(c, "• iPhone：插入 USB 数据线并在手机上点击「信任此电脑」\n• Android：连接 USB 选择「文件传输(MTP)」或开启「USB 调试」\n• 免数据线：也可点击上方「扫码快传」无线导入原图").
				FontSize(11).TextColor(t.TextMuted)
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
				ui.Row(c).Gap(8).Children(func() {
					if d.Ready {
						ui.PrimaryButton(c, "读取手机相册").Grow(1).Disabled(a.busy).OnClick(func() {
							a.scanUSBDevice(d)
						})
					} else {
						ui.Button(c, "切换到扫码快传").Grow(1).OnClick(func() {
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

func (a *app) renderLANSourceTab(c *ui.Context, t *ui.Theme) {
	if a.lanServer == nil {
		ui.Column(c).Gap(8).Center().Padding(12).Children(func() {
			ui.Text(c, "通过同一局域网 Wi-Fi 扫码上传苹果/安卓相册原图").FontSize(12).TextColor(t.TextMuted)
			ui.PrimaryButton(c, "启动局域网扫码服务").OnClick(a.ensureLANServer)
		})
		return
	}

	ips := a.lanServer.IPs()
	if len(ips) > 1 {
		curIP := a.lanServer.SelectedIP()
		if ui.Select(c.Key("lan_ip_sel"), &curIP, ips).Label("本机网卡地址").Changed() {
			a.lanServer.SetSelectedIP(curIP)
			a.refreshQRBitmap()
		}
	}

	ui.Column(c).Center().Gap(8).Padding(12).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
		if a.qrBitmap != nil {
			ui.Image(c, a.qrBitmap).Size(156, 156).Radius(6)
		}
		ui.Text(c, "使用 iPhone 相机或安卓浏览器扫码上传").FontSize(12).Bold()
		urlStr := a.lanServer.URL()
		ui.Text(c, urlStr).FontSize(11).TextColor(t.Accent).SingleLine()

		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "复制链接").Clicked() {
				c.WriteClipboardThen(urlStr, func(err error) {
					if err == nil {
						c.Toast("上传链接已复制到剪贴板")
					}
				})
			}
			ui.Button(c, "刷新网卡").OnClick(func() {
				a.lanServer.RefreshIPs()
				a.refreshQRBitmap()
			})
			ui.Button(c, "关闭服务").OnClick(a.stopLANServer)
		})
	})

	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, "手机上传后立即自动整理归档").FontSize(12).Grow(1)
		if ui.Switch(c.Key("auto_lan_sw"), &a.autoOrganizeLAN).Label("手机上传后立即自动整理归档").Changed() {
			a.persistConfig()
		}
	})

	if a.lanRecvCount > 0 {
		ui.Textf(c, "本次已无线接收 %d 个文件（%s）", a.lanRecvCount, formatBytes(a.lanRecvBytes)).
			FontSize(11).TextColor(t.Success)
	}
}

func (a *app) renderTargetCard(c *ui.Context, t *ui.Theme) {
	sectionCard(c, t, "2. 目标输出目录", func() {
		ui.Row(c).Gap(8).Children(func() {
			if ui.TextInput(c.Key("target_dir_input"), &a.cfg.TargetDir).
				Placeholder("选择或输入整理后的相册保存根目录").
				Label("目标目录").
				Disabled(a.busy).
				Grow(1).Changed() {
				a.persistConfig()
				a.rebuildPlanAsync()
			}
			ui.Button(c, "浏览…").Disabled(a.busy).OnClick(a.pickTargetDirectory)
		})
		ui.Text(c, "将在该目录下自动创建「年目录 / 月目录」（如 2026/01、2026/11）").FontSize(11).TextColor(t.TextMuted)
	})
}

func (a *app) renderNamingCard(c *ui.Context, t *ui.Theme) {
	sectionCard(c, t, "3. 文件命名格式与规则", func() {
		ui.Text(c, "文件名称格式（按月目录内创建时间排序）：").FontSize(12).Bold()

		prevFmt := a.formatIdx
		ui.Column(c).Gap(6).Children(func() {
			a.renderFormatOption(c, t, 0,
				"年月日时分秒 + 序号",
				"示例：2026/11/20261126094101001.jpg（同秒从 001 递增）",
			)
			a.renderFormatOption(c, t, 1,
				"年月日 + 序号",
				"示例：2026/11/20261126001.jpg（同日按时间从 001 递增）",
			)
		})
		if a.formatIdx != prevFmt {
			if a.formatIdx == 1 {
				a.cfg.Format = organizer.FormatDateSeq
			} else {
				a.cfg.Format = organizer.FormatDateTimeSeq
			}
			a.persistConfig()
			a.rebuildPlanAsync()
		}

		ui.Divider(c)

		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "文件操作方式").FontSize(12).Grow(1)
			prevAct := a.actionIdx
			ui.Segmented(c.Key("act_seg"), &a.actionIdx, "复制保留原件", "移动源文件").Label("文件操作方式")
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
				ui.Text(c, "跳过重复照片和视频").FontSize(12)
				ui.Text(c, "对比目标月份目录 SHA-256，避免重复归档").FontSize(10.5).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("dedup_sw"), &a.cfg.SkipDuplicates).Label("跳过重复照片和视频").Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlanAsync()
			}
		})

		ui.Row(c).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, "苹果实况照片配对 (Live Photo)").FontSize(12)
				ui.Text(c, "同组 HEIC 与 MOV 保持相同编号前缀").FontSize(10.5).TextColor(t.TextMuted)
			})
			if ui.Switch(c.Key("live_sw"), &a.cfg.PairLivePhotos).Label("苹果实况照片配对").Disabled(a.busy).Changed() {
				a.persistConfig()
				a.rebuildPlanAsync()
			}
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

func (a *app) renderBottomCTA(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Padding(14, 16).Gap(8).Background(t.Surface.Alpha(0.5)).Children(func() {
		if a.busy {
			ui.Row(c).Gap(8).Children(func() {
				ui.Spinner(c)
				ui.Text(c, a.progress.Phase).FontSize(12).Bold().Grow(1).SingleLine()
				if a.cancelJob != nil {
					ui.Button(c, "取消任务").OnClick(func() {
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

		btnLabel := "开始按拍摄日期整理"
		if pendingCount > 0 {
			btnLabel = fmt.Sprintf("开始整理归档 (%d 个文件)", pendingCount)
		}
		canStart := pendingCount > 0 && strings.TrimSpace(a.cfg.TargetDir) != "" && !a.rebuildingPlan
		ui.PrimaryButton(c.Key("start_organize_btn"), btnLabel).
			Height(38).
			Disabled(!canStart).
			OnClick(a.startOrganize)
	})
}

func (a *app) renderRightWorkspace(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Grow(1).Padding(16, 20).Gap(12).AlignItems(ui.Stretch).Children(func() {
		a.renderSummaryRow(c, t)

		if a.busy {
			a.renderProgressCard(c, t)
		} else if a.statusBanner != "" {
			a.renderStatusBanner(c, t)
		}

		a.renderTableToolbar(c, t)

		if len(a.sourceItems) == 0 {
			a.renderEmptyWorkspace(c, t)
		} else {
			a.renderPlanTable(c, t)
		}
	})
}

func (a *app) renderSummaryRow(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
		statCard(c, t, "待处理媒体总数",
			fmt.Sprintf("%d 项", a.summary.Total),
			fmt.Sprintf("照片 %d · 视频 %d · 共 %s", a.summary.Photos, a.summary.Videos, formatBytes(a.summary.TotalBytes)),
			t.Accent,
		)
		statCard(c, t, "目标 年/月 目录",
			fmt.Sprintf("%d 个月份", a.summary.YearMonths),
			fmt.Sprintf("实况照片配对 %d 组", a.summary.LivePairs),
			t.Text,
		)
		statCard(c, t, "计划写入 / 重复跳过",
			fmt.Sprintf("%d / %d", a.summary.Planned-a.summary.Completed, a.summary.Duplicates),
			"基于 SHA-256 校验自动去重",
			t.Warning,
		)
		statCard(c, t, "已完成归档",
			fmt.Sprintf("%d 项", a.summary.Completed),
			 failureSummaryText(a.summary.Failed),
			t.Success,
		)
	})
}

func failureSummaryText(failed int) string {
	if failed > 0 {
		return fmt.Sprintf("失败 %d 项（请检查权限或磁盘空间）", failed)
	}
	return "按拍摄时间精确排序命名"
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

func (a *app) renderStatusBanner(c *ui.Context, t *ui.Theme) {
	accent := t.Success
	if a.statusIsErr {
		accent = t.Danger
	}
	ui.Row(c).Padding(9, 12).Gap(8).Radius(8).Background(accent.Alpha(0.1)).Border(1, accent.Alpha(0.35)).Children(func() {
		ui.Icon(c, iconCheckCircle).FontSize(15).TextColor(accent)
		ui.Text(c, a.statusBanner).FontSize(12).Grow(1)
		if ui.Button(c, "关闭").Clicked() {
			a.statusBanner = ""
		}
	})
}

func (a *app) renderTableToolbar(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(10).Children(func() {
		prevFilter := a.filterTab
		ui.Segmented(c.Key("filter_seg"), &a.filterTab,
			"全部", "照片", "视频", "实况配对", "重复跳过", "已完成",
		).Label("筛选预览列表")
		if a.filterTab != prevFilter {
			a.applyFilters()
		}

		ui.Spacer(c)

		if ui.SearchField(c.Key("plan_search"), &a.searchQuery).
			Placeholder("搜索原文件名 / 新文件名 / 时间来源…").
			Label("搜索文件").
			Width(240).Changed() {
			a.applyFilters()
		}
	})
}

func (a *app) renderEmptyWorkspace(c *ui.Context, t *ui.Theme) {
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
		ui.Text(c, "拖入相册文件夹，或连接 iPhone / Android 手机开始整理").FontSize(16).Bold()
		sampleNow := time.Date(2026, 11, 26, 9, 41, 1, 0, time.Local)
		ui.Textf(c,
			"当前规则预览：<目标目录>/2026/11/%s.jpg",
			organizer.FormatSample(a.cfg.Format, sampleNow, 1),
		).FontSize(12.5).TextColor(t.TextMuted)

		ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Children(func() {
			ui.PrimaryButton(c, "选择本地相册目录").OnClick(a.pickSourceDirectory)
			ui.Button(c, "检测 USB 手机").OnClick(func() {
				a.sourceTab = 1
				a.refreshUSBDevices()
			})
			ui.Button(c, "手机扫码无线传图").OnClick(func() {
				a.sourceTab = 2
				a.ensureLANServer()
			})
		})
	})
}

func (a *app) renderPlanTable(c *ui.Context, t *ui.Theme) {
	cols := []ui.TableColumn{
		{ID: "kind", Title: "类型", Width: 66, Fixed: true},
		{ID: "orig", Title: "原文件名称", Width: 175},
		{ID: "time", Title: "拍摄/创建时间", Width: 205},
		{ID: "dest", Title: "整理后目标路径（年/月/新文件名）", Width: 0},
		{ID: "size", Title: "大小", Width: 86, Align: ui.End},
		{ID: "status", Title: "状态", Width: 86, Align: ui.Center},
	}

	rows := a.filteredPlan
	a.tableState.Key = func(i int) any {
		if i >= 0 && i < len(rows) {
			return rows[i].Source.ID
		}
		return i
	}
	a.tableState.Selected = &a.selectedRow
	a.tableState.CellMenu = func(m *ui.Menu, row, _ int) {
		if row < 0 || row >= len(rows) {
			return
		}
		it := rows[row]
		if it.Status == organizer.StatusDone && it.DestFullPath != "" {
			if m.Item("在文件管理器中显示归档文件").Chosen() && a.win != nil {
				mygo.Shell.ShowItemInFolder(it.DestFullPath)
			}
		}
		if it.Source.LocalPath != "" {
			if m.Item("在文件管理器中显示原文件").Chosen() && a.win != nil {
				mygo.Shell.ShowItemInFolder(it.Source.LocalPath)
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
				label := "照片"
				if it.PairedLive && it.Source.Kind == metadata.MediaVideo {
					label = "实况视频"
				} else if it.PairedLive {
					label = "实况照片"
				} else if it.Source.Kind == metadata.MediaVideo {
					label = "视频"
				}
				ui.Text(c, label).FontSize(11.5).TextColor(muted).SingleLine()
			case 1:
				ui.Text(c, it.Source.OrigName).FontSize(12).TextColor(normal).SingleLine()
			case 2:
				ts := fmt.Sprintf("%s (%s)", it.Source.CaptureTime.Format("2006-01-02 15:04:05"), it.Source.TimeSource)
				ui.Text(c, ts).FontSize(11.5).TextColor(muted).SingleLine()
			case 3:
				ui.Text(c, it.DestRelPath).FontSize(12).Bold().TextColor(normal).SingleLine()
			case 4:
				ui.Text(c, formatBytes(it.Source.Size)).FontSize(11.5).TextColor(muted).SingleLine()
			case 5:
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
				ui.Text(c, string(it.Status)).FontSize(11.5).Bold().TextColor(stColor).SingleLine()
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
	mygo.App.SetVersion("1.0.0")

	a := newApp()

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		if a.cancelJob != nil {
			a.cancelJob()
		}
		a.stopLANServer()
		a.cleanupStagingDirs()
	})

	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Lumio — 苹果与安卓手机相册整理工具",
			Width:     1140,
			Height:    750,
			MinWidth:  900,
			MinHeight: 600,
			StateKey:  "lumio-main",
			Content:   ui.View(a.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
