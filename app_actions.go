package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"lumio/internal/devices"
	"lumio/internal/lantransfer"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/internal/qrcode"
)

func (a *app) updateUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

func (a *app) persistConfig() {
	saveSettings(persistedSettings{
		TargetDir:       a.cfg.TargetDir,
		Format:          a.cfg.Format,
		Action:          a.cfg.Action,
		SkipDuplicates:  a.cfg.SkipDuplicates,
		PairLivePhotos:  a.cfg.PairLivePhotos,
		AutoOrganizeLAN: a.autoOrganizeLAN,
		ThemeMode:       a.themeMode,
	})
}

func (a *app) rebuildPlanAsync() {
	if a.busy {
		return
	}
	itemsCopy := slices.Clone(a.sourceItems)
	cfgCopy := a.cfg
	if len(itemsCopy) == 0 {
		a.planItems = nil
		a.filteredPlan = nil
		a.summary = organizer.Summary{}
		return
	}

	a.rebuildingPlan = true
	seq := a.planGeneration + 1
	a.planGeneration = seq

	go func(gen int, src []organizer.SourceItem, cfg organizer.Config) {
		plan, sum := organizer.BuildPlan(src, cfg)
		a.updateUI(func() {
			if a.planGeneration != gen {
				return
			}
			a.rebuildingPlan = false
			a.planItems = plan
			a.summary = sum
			a.applyFilters()
		})
	}(seq, itemsCopy, cfgCopy)
}

// rebuildPlanSync computes the plan immediately on the current goroutine (useful in tests and small updates).
func (a *app) rebuildPlanSync() {
	plan, sum := organizer.BuildPlan(a.sourceItems, a.cfg)
	a.planItems = plan
	a.summary = sum
	a.applyFilters()
}

func (a *app) applyFilters() {
	query := strings.ToLower(strings.TrimSpace(a.searchQuery))
	filtered := make([]organizer.PlanItem, 0, len(a.planItems))
	for _, it := range a.planItems {
		switch a.filterTab {
		case 1: // 照片
			if it.Source.Kind != metadata.MediaPhoto {
				continue
			}
		case 2: // 视频
			if it.Source.Kind != metadata.MediaVideo {
				continue
			}
		case 3: // 实况配对
			if !it.PairedLive {
				continue
			}
		case 4: // 重复跳过
			if it.Status != organizer.StatusDuplicate {
				continue
			}
		case 5: // 已完成
			if it.Status != organizer.StatusDone {
				continue
			}
		}
		if query != "" {
			hay := strings.ToLower(it.Source.OrigName + " " + it.DestRelPath + " " + it.Source.TimeSource)
			if !strings.Contains(hay, query) {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	a.filteredPlan = filtered
	if a.selectedRow >= len(a.filteredPlan) {
		a.selectedRow = -1
	}
}

func (a *app) pickSourceDirectory() {
	if a.busy {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择要整理的相册源文件夹",
			ButtonLabel: "添加文件夹",
			Directory:   true,
			Multiple:    true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.addLocalPaths(paths)
	}()
}

func (a *app) pickSourceFiles() {
	if a.busy {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择照片与视频文件",
			ButtonLabel: "添加文件",
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{
					Name:       "照片与视频",
					MIMETypes:  []string{"image/*", "video/*"},
					Extensions: []string{"jpg", "jpeg", "heic", "heif", "png", "webp", "dng", "cr2", "cr3", "nef", "arw", "mp4", "mov", "m4v", "3gp", "avi", "mkv"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.addLocalPaths(paths)
	}()
}

func (a *app) pickTargetDirectory() {
	if a.busy {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            a.win,
			Title:             "选择整理后的目标目录（将在其下创建 年/月 目录）",
			ButtonLabel:       "选择目标目录",
			DefaultPath:       a.cfg.TargetDir,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.updateUI(func() {
			a.cfg.TargetDir = chosen
			a.persistConfig()
			a.rebuildPlanAsync()
		})
	}()
}

func (a *app) addLocalPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updateUI(func() {
		if a.busy {
			cancel()
			return
		}
		a.busy = true
		a.cancelJob = cancel
		a.statusBanner = ""
		for _, p := range paths {
			if !slices.Contains(a.localRoots, p) {
				a.localRoots = append(a.localRoots, p)
			}
		}
		a.progress = organizer.ProgressEvent{
			Phase:       "正在扫描文件夹中的照片与视频",
			CurrentFile: filepath.Base(paths[0]),
		}
	})

	go func() {
		defer cancel()
		items, err := organizer.ScanLocalPaths(ctx, paths, a.cfg.TargetDir, func(ev organizer.ProgressEvent) {
			a.updateUI(func() {
				a.progress = ev
			})
		})
		a.updateUI(func() {
			a.busy = false
			a.cancelJob = nil
			if err != nil && !errors.IsCanceled(err) {
				a.statusBanner = "扫描出错: " + err.Error()
				a.statusIsErr = true
				return
			}
			added := a.mergeSourceItems(items)
			a.statusIsErr = false
			a.statusBanner = fmt.Sprintf("扫描完成：新增 %d 个媒体文件（当前共 %d 项）", added, len(a.sourceItems))
			a.rebuildPlanAsync()
		})
	}()
}

func (a *app) mergeSourceItems(incoming []organizer.SourceItem) int {
	existing := make(map[string]bool, len(a.sourceItems))
	for _, it := range a.sourceItems {
		existing[it.ID] = true
	}
	added := 0
	for _, it := range incoming {
		if !existing[it.ID] {
			existing[it.ID] = true
			a.sourceItems = append(a.sourceItems, it)
			added++
		}
	}
	return added
}

func (a *app) clearItems() {
	if a.busy {
		return
	}
	a.cleanupStagingDirs()
	a.localRoots = nil
	a.sourceItems = nil
	a.planItems = nil
	a.filteredPlan = nil
	a.summary = organizer.Summary{}
	a.selectedRow = -1
	a.statusBanner = "已清空待整理列表"
	a.statusIsErr = false
}

func (a *app) refreshUSBDevices() {
	if a.discoveringUSB {
		return
	}
	a.discoveringUSB = true
	a.usbDiagnostic = devices.DiagnosticSummary()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		devs := devices.Discover(ctx)
		diag := devices.DiagnosticSummary()
		a.updateUI(func() {
			a.discoveringUSB = false
			a.usbDevices = devs
			a.usbDiagnostic = diag
			if len(devs) == 0 {
				a.statusBanner = "未检测到已连接的手机或相机存储卷，请确认 USB 数据线连接并开启文件传输/信任此电脑，或使用「扫码无线传图」"
				a.statusIsErr = false
			} else {
				a.statusBanner = fmt.Sprintf("检测到 %d 台连接设备", len(devs))
				a.statusIsErr = false
			}
		})
	}()
}

func (a *app) scanUSBDevice(dev devices.Device) {
	if a.busy {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.busy = true
	a.cancelJob = cancel
	a.statusIsErr = false
	a.statusBanner = ""
	a.progress = organizer.ProgressEvent{
		Phase:       "正在连接手机并读取相册元数据",
		CurrentFile: dev.Name,
	}

	stageBase := a.stagingParentDir()
	go func() {
		defer cancel()
		items, stageDir, err := devices.ScanAndStage(ctx, dev, stageBase, func(ev organizer.ProgressEvent) {
			a.updateUI(func() {
				a.progress = ev
			})
		})
		a.updateUI(func() {
			a.busy = false
			a.cancelJob = nil
			if stageDir != "" {
				a.stagingDirs = append(a.stagingDirs, stageDir)
			}
			if err != nil {
				if errors.IsCanceled(err) {
					a.statusBanner = "已取消读取手机相册"
					a.statusIsErr = false
				} else {
					a.statusBanner = err.Error()
					a.statusIsErr = true
				}
				return
			}
			if len(items) == 0 {
				a.statusBanner = fmt.Sprintf("在 %s 中未发现可导入的照片或视频", dev.Name)
				a.statusIsErr = false
				return
			}
			added := a.mergeSourceItems(items)
			a.statusIsErr = false
			a.statusBanner = fmt.Sprintf("已从 %s 读取 %d 个相册文件，并提取真实拍摄日期", dev.Name, added)
			a.rebuildPlanAsync()
		})
	}()
}

func (a *app) ensureLANServer() {
	if a.lanServer != nil {
		a.lanServer.RefreshIPs()
		a.refreshQRBitmap()
		return
	}
	srv, err := lantransfer.NewServer(a.stagingParentDir(), func(item organizer.SourceItem) {
		a.updateUI(func() {
			a.mergeSourceItems([]organizer.SourceItem{item})
			a.lanRecvCount, a.lanRecvBytes = a.lanServer.Stats()
			a.statusIsErr = false
			a.statusBanner = fmt.Sprintf("收到手机无线上传: %s (%s)", item.OrigName, item.CaptureTime.Format("2006-01-02 15:04:05"))
			if a.autoOrganizeLAN && !a.busy && strings.TrimSpace(a.cfg.TargetDir) != "" {
				a.rebuildPlanSync()
				a.startOrganize()
			} else {
				a.rebuildPlanAsync()
			}
		})
	})
	if err != nil {
		a.statusBanner = "启动局域网传图服务失败: " + err.Error()
		a.statusIsErr = true
		return
	}
	a.lanServer = srv
	a.stagingDirs = append(a.stagingDirs, srv.StageDir())
	a.selectedLANIP = srv.SelectedIP()
	a.refreshQRBitmap()
}

func (a *app) stopLANServer() {
	if a.lanServer == nil {
		return
	}
	_ = a.lanServer.Close()
	a.lanServer = nil
	a.qrBitmap = nil
	a.qrURL = ""
}

func (a *app) refreshQRBitmap() {
	if a.lanServer == nil {
		return
	}
	u := a.lanServer.URL()
	if u == a.qrURL && a.qrBitmap != nil {
		return
	}
	img, err := qrcode.RenderImage(u, 3)
	if err != nil {
		return
	}
	bmp := ui.NewBitmap(img)
	bmp.Pixelated()
	a.qrBitmap = bmp
	a.qrURL = u
}

func (a *app) startOrganize() {
	if a.busy || len(a.planItems) == 0 {
		return
	}
	if strings.TrimSpace(a.cfg.TargetDir) == "" {
		a.statusBanner = "请先选择目标输出目录"
		a.statusIsErr = true
		return
	}

	// Ensure plan matches latest config right before executing.
	planSnapshot, _ := organizer.BuildPlan(a.sourceItems, a.cfg)
	pending := 0
	for _, it := range planSnapshot {
		if it.Status == organizer.StatusPending {
			pending++
		}
	}
	if pending == 0 {
		a.planItems = planSnapshot
		a.applyFilters()
		a.statusBanner = "所有文件均已整理或为重复文件，无需重复写入"
		a.statusIsErr = false
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.busy = true
	a.cancelJob = cancel
	a.persistConfig()
	cfgCopy := a.cfg
	a.progress = organizer.ProgressEvent{
		Phase: "正在创建 年/月 目录并写入文件",
		Total: pending,
	}

	go func() {
		defer cancel()
		updatedPlan, postSum, err := organizer.Execute(ctx, planSnapshot, cfgCopy, func(ev organizer.ProgressEvent) {
			a.updateUI(func() {
				a.progress = ev
			})
		})
		a.updateUI(func() {
			a.busy = false
			a.cancelJob = nil
			a.planItems = updatedPlan
			a.summary = postSum
			a.applyFilters()

			// Sync local paths of moved items so subsequent re-plans don't reference moved-away paths.
			byID := make(map[string]organizer.PlanItem, len(updatedPlan))
			for _, p := range updatedPlan {
				byID[p.Source.ID] = p
			}
			remaining := make([]organizer.SourceItem, 0, len(a.sourceItems))
			for _, src := range a.sourceItems {
				if p, ok := byID[src.ID]; ok && p.Status == organizer.StatusDone {
					if src.DeleteStaged || cfgCopy.Action == organizer.ActionMove {
						src.LocalPath = p.DestFullPath
						src.DeleteStaged = false
						src.ReadOnlySrc = false
					}
				}
				remaining = append(remaining, src)
			}
			a.sourceItems = remaining

			if err != nil {
				if errors.IsCanceled(err) {
					a.statusBanner = fmt.Sprintf("已中止整理（已完成 %d 项）", postSum.Completed)
					a.statusIsErr = false
				} else {
					a.statusBanner = "整理出错: " + err.Error()
					a.statusIsErr = true
				}
				return
			}
			a.statusIsErr = postSum.Failed > 0
			a.statusBanner = fmt.Sprintf(
				"整理完成！成功归档 %d 个文件至 %d 个年月目录（跳过重复 %d 项，耗时 %s）",
				postSum.Completed,
				postSum.YearMonths,
				postSum.Duplicates,
				postSum.Elapsed.Round(10*time.Millisecond),
			)
		})
	}()
}

func (a *app) stagingParentDir() string {
	if t := strings.TrimSpace(a.cfg.TargetDir); t != "" {
		if err := os.MkdirAll(t, 0o755); err == nil {
			return t
		}
	}
	if cacheDir, err := mygo.App.Path(mygo.PathCache); err == nil && cacheDir != "" {
		return cacheDir
	}
	return os.TempDir()
}

func (a *app) cleanupStagingDirs() {
	for _, d := range a.stagingDirs {
		if d != "" && strings.Contains(filepath.Base(d), ".lumio-") {
			_ = os.RemoveAll(d)
		}
	}
	a.stagingDirs = nil
}

type cancelCheck struct{}

var errors = cancelCheck{}

func (cancelCheck) IsCanceled(err error) bool {
	return err == context.Canceled || strings.Contains(err.Error(), "context canceled")
}
