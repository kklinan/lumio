package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"lumio/internal/devices"
	"lumio/internal/lantransfer"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/internal/qrcode"
	"lumio/locales"
)

func (a *app) updateUI(fn func()) {
	if a.win != nil {
		a.win.Update(func() {
			fn()
			if a.previewWin != nil {
				a.previewWin.Invalidate()
			}
		})
	} else {
		fn()
	}
}

func (a *app) activeLocale(c *ui.Context) string {
	if a.language != "" {
		return a.language
	}
	if c != nil {
		if loc := c.Locale(); loc != "" {
			return loc
		}
	}
	return i18n.Locale()
}

func (a *app) msgs(c *ui.Context) locales.Messages {
	return locales.In(a.activeLocale(c))
}

func (a *app) setLanguage(tag string) {
	if tag != "" {
		if norm := i18n.Normalize(tag); norm != "" {
			tag = norm
		}
	}
	if a.language == tag {
		return
	}
	a.language = tag
	a.persistConfig()
	if a.win != nil {
		mygo.App.SetLocale(tag)
		a.win.SetTitle(a.msgs(nil).AppWindowTitle())
	}
	if a.previewWin != nil {
		title := a.previewWindowTitle()
		a.previewWinTitle = title
		a.previewWin.SetTitle(title)
		a.previewWin.Invalidate()
	}
	a.usbDiagnostic = devices.DiagnosticSummaryIn(a.activeLocale(nil))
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
		Language:        a.language,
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
			m := a.msgs(nil)
			hay := strings.ToLower(it.Source.OrigName + " " + it.DestRelPath + " " + it.Source.TimeSource + " " + localizeTimeSource(m, it.Source.TimeSource))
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
	m := a.msgs(nil)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       m.DialogPickSrcDirTitle(),
			ButtonLabel: m.DialogPickSrcDirBtn(),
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
	m := a.msgs(nil)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       m.DialogPickSrcFilesTitle(),
			ButtonLabel: m.DialogPickSrcFilesBtn(),
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{
					Name:       m.DialogFilterMedia(),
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
	m := a.msgs(nil)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            a.win,
			Title:             m.DialogPickTargetTitle(),
			ButtonLabel:       m.DialogPickTargetBtn(),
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
			Phase:       a.msgs(nil).ProgressScanFolder(),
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
			m := a.msgs(nil)
			if err != nil && !errors.IsCanceled(err) {
				a.statusBanner = m.BannerScanError(err.Error())
				a.statusIsErr = true
				return
			}
			added := a.mergeSourceItems(items)
			a.statusIsErr = false
			a.statusBanner = m.BannerScanDone(added, len(a.sourceItems))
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
	a.clearPreviewMedia()
	a.cleanupStagingDirs()
	a.localRoots = nil
	a.sourceItems = nil
	a.planItems = nil
	a.filteredPlan = nil
	a.summary = organizer.Summary{}
	a.selectedRow = -1
	a.statusBanner = a.msgs(nil).BannerCleared()
	a.statusIsErr = false
}

func (a *app) removePlanItem(item organizer.PlanItem) {
	if a.busy {
		return
	}
	a.removeSourceByID(item.Source.ID, item.Source.DeleteStaged)
	a.statusIsErr = false
	a.statusBanner = a.msgs(nil).BannerItemRemoved(item.Source.OrigName)
}

func (a *app) removeSourceByID(id string, removeStaged bool) {
	kept := make([]organizer.SourceItem, 0, len(a.sourceItems))
	for _, s := range a.sourceItems {
		if s.ID == id {
			if removeStaged && s.LocalPath != "" {
				_ = os.Remove(s.LocalPath)
			}
			continue
		}
		kept = append(kept, s)
	}
	a.sourceItems = kept
	a.clearPreviewMedia()
	if a.win != nil {
		a.rebuildPlanAsync()
	} else {
		a.rebuildPlanSync()
	}
}

func (a *app) confirmDeleteArchivedItem(item organizer.PlanItem) {
	if a.busy || item.DestFullPath == "" {
		return
	}
	if a.win == nil {
		a.deleteArchivedItem(item)
		return
	}
	m := a.msgs(nil)
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.win,
			Type:               mygo.MessageWarning,
			Title:              m.ConfirmDeleteArchivedTitle(),
			Message:            m.ConfirmDeleteArchivedMsg(item.DestName),
			Detail:             m.ConfirmDeleteArchivedDetail(),
			Buttons:            []string{m.ConfirmCancelBtn(), m.ConfirmDeleteBtn()},
			DefaultButton:      0,
			CancelButton:       0,
			DestructiveButtons: []int{1},
		})
		if err != nil || res.Button != 1 {
			return
		}
		a.updateUI(func() {
			a.deleteArchivedItem(item)
		})
	}()
}

func (a *app) deleteArchivedItem(item organizer.PlanItem) {
	if a.busy || item.DestFullPath == "" {
		return
	}
	a.clearPreviewMedia()
	if err := trashFileSafe(item.DestFullPath, a.win != nil); err != nil {
		a.statusIsErr = true
		a.statusBanner = a.msgs(nil).BannerDeleteFailed(err.Error())
		return
	}
	a.removeSourceByID(item.Source.ID, item.Source.DeleteStaged)
	a.statusIsErr = false
	a.statusBanner = a.msgs(nil).BannerFileTrashed(item.DestName)
}

func (a *app) confirmTrashLocalItem(item organizer.PlanItem) {
	if a.busy || !canTrashLocalSource(item.Source) {
		return
	}
	if a.win == nil {
		a.trashLocalItem(item)
		return
	}
	m := a.msgs(nil)
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.win,
			Type:               mygo.MessageWarning,
			Title:              m.ConfirmTrashLocalTitle(),
			Message:            m.ConfirmTrashLocalMsg(item.Source.OrigName),
			Detail:             m.ConfirmTrashLocalDetail(),
			Buttons:            []string{m.ConfirmCancelBtn(), m.ConfirmDeleteBtn()},
			DefaultButton:      0,
			CancelButton:       0,
			DestructiveButtons: []int{1},
		})
		if err != nil || res.Button != 1 {
			return
		}
		a.updateUI(func() {
			a.trashLocalItem(item)
		})
	}()
}

func (a *app) trashLocalItem(item organizer.PlanItem) {
	if a.busy || !canTrashLocalSource(item.Source) {
		return
	}
	a.clearPreviewMedia()
	if err := trashFileSafe(item.Source.LocalPath, a.win != nil); err != nil {
		a.statusIsErr = true
		a.statusBanner = a.msgs(nil).BannerDeleteFailed(err.Error())
		return
	}
	a.removeSourceByID(item.Source.ID, false)
	a.statusIsErr = false
	a.statusBanner = a.msgs(nil).BannerFileTrashed(item.Source.OrigName)
}

func trashFileSafe(path string, useNativeTrash bool) error {
	if useNativeTrash {
		if err := mygo.Shell.TrashItem(path); err == nil {
			return nil
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (a *app) refreshUSBDevices() {
	if a.discoveringUSB {
		return
	}
	a.discoveringUSB = true
	loc := a.activeLocale(nil)
	a.usbDiagnostic = devices.DiagnosticSummaryIn(loc)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		devs := devices.Discover(ctx)
		diag := devices.DiagnosticSummaryIn(loc)
		a.updateUI(func() {
			a.discoveringUSB = false
			a.usbDevices = devs
			a.usbDiagnostic = diag
			m := a.msgs(nil)
			if len(devs) == 0 {
				a.statusBanner = m.BannerUSBNone()
				a.statusIsErr = false
			} else {
				a.statusBanner = m.BannerUSBFound(len(devs))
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
		Phase:       a.msgs(nil).ProgressConnectPhone(),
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
			m := a.msgs(nil)
			if stageDir != "" {
				a.stagingDirs = append(a.stagingDirs, stageDir)
			}
			if err != nil {
				if errors.IsCanceled(err) {
					a.statusBanner = m.BannerUSBCanceled()
					a.statusIsErr = false
				} else {
					a.statusBanner = err.Error()
					a.statusIsErr = true
				}
				return
			}
			if len(items) == 0 {
				a.statusBanner = m.BannerUSBEmpty(dev.Name)
				a.statusIsErr = false
				return
			}
			added := a.mergeSourceItems(items)
			a.statusIsErr = false
			a.statusBanner = m.BannerUSBDone(dev.Name, added)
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
			a.statusBanner = a.msgs(nil).BannerLANReceived(item.OrigName, item.CaptureTime.Format("2006-01-02 15:04:05"))
			if a.autoOrganizeLAN && !a.busy && strings.TrimSpace(a.cfg.TargetDir) != "" {
				a.rebuildPlanSync()
				a.startOrganize()
			} else {
				a.rebuildPlanAsync()
			}
		})
	})
	if err != nil {
		a.statusBanner = a.msgs(nil).BannerLANStartError(err.Error())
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
	m := a.msgs(nil)
	if strings.TrimSpace(a.cfg.TargetDir) == "" {
		a.statusBanner = m.BannerNoTargetDir()
		a.statusIsErr = true
		return
	}

	// Ensure plan matches latest config right before executing.
	planSnapshot, _ := organizer.BuildPlan(a.sourceItems, a.cfg)
	pending := 0
	deletableDeviceCount := 0
	for _, it := range planSnapshot {
		if it.Status == organizer.StatusPending {
			pending++
			if it.Source.CanDeleteDeviceOriginal() {
				deletableDeviceCount++
			}
		}
	}
	if pending == 0 {
		a.planItems = planSnapshot
		a.applyFilters()
		a.statusBanner = m.BannerAllUpToDate()
		a.statusIsErr = false
		return
	}

	if a.cfg.DeleteDeviceOriginals && deletableDeviceCount > 0 && a.win != nil {
		go func() {
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent:             a.win,
				Type:               mygo.MessageWarning,
				Title:              m.ConfirmDeleteDeviceTitle(),
				Message:            m.ConfirmDeleteDeviceMsg(deletableDeviceCount),
				Detail:             m.ConfirmDeleteDeviceDetail(),
				Buttons:            []string{m.ConfirmCancelBtn(), m.ConfirmDeleteBtn()},
				DefaultButton:      0,
				CancelButton:       0,
				DestructiveButtons: []int{1},
			})
			if err != nil || res.Button != 1 {
				return
			}
			a.updateUI(func() {
				a.executeOrganize(planSnapshot, pending, true)
			})
		}()
		return
	}

	a.executeOrganize(planSnapshot, pending, a.cfg.DeleteDeviceOriginals && deletableDeviceCount > 0)
}

func (a *app) executeOrganize(planSnapshot []organizer.PlanItem, pending int, deleteDeviceOriginals bool) {
	if a.busy {
		return
	}
	m := a.msgs(nil)
	ctx, cancel := context.WithCancel(context.Background())
	a.busy = true
	a.cancelJob = cancel
	a.persistConfig()
	cfgCopy := a.cfg
	a.progress = organizer.ProgressEvent{
		Phase: m.ProgressPrepareDirs(),
		Total: pending,
	}

	go func() {
		defer cancel()
		updatedPlan, postSum, err := organizer.Execute(ctx, planSnapshot, cfgCopy, func(ev organizer.ProgressEvent) {
			a.updateUI(func() {
				a.progress = ev
			})
		})

		deviceDeleted := 0
		if err == nil && deleteDeviceOriginals {
			var toDelete []organizer.SourceItem
			for _, it := range updatedPlan {
				if it.Status == organizer.StatusDone && it.Source.CanDeleteDeviceOriginal() {
					toDelete = append(toDelete, it.Source)
				}
			}
			if len(toDelete) > 0 {
				deviceDeleted, _ = devices.DeleteDeviceOriginals(ctx, toDelete, func(ev organizer.ProgressEvent) {
					a.updateUI(func() {
						a.progress = ev
					})
				})
			}
		}

		// Summarize LAN-uploaded files that were organized for the mobile receipt.
		lanDone, lanDup := 0, 0
		var minDate, maxDate string
		for _, it := range updatedPlan {
			if !strings.HasPrefix(it.Source.ID, "lan:") {
				continue
			}
			switch it.Status {
			case organizer.StatusDone:
				lanDone++
				d := it.Source.CaptureTime.In(time.Local).Format("2006-01-02")
				if minDate == "" || d < minDate {
					minDate = d
				}
				if maxDate == "" || d > maxDate {
					maxDate = d
				}
			case organizer.StatusDuplicate:
				lanDup++
			}
		}

		a.updateUI(func() {
			a.busy = false
			a.cancelJob = nil
			a.planItems = updatedPlan
			a.summary = postSum
			a.applyFilters()
			a.clearPreviewMedia()

			if a.lanServer != nil && (lanDone > 0 || lanDup > 0) {
				a.lanServer.RecordOrganized(lanDone, lanDup, minDate, maxDate)
			}

			// Sync local paths of moved/deleted items so subsequent re-plans don't reference moved-away paths.
			byID := make(map[string]organizer.PlanItem, len(updatedPlan))
			for _, p := range updatedPlan {
				byID[p.Source.ID] = p
			}
			remaining := make([]organizer.SourceItem, 0, len(a.sourceItems))
			for _, src := range a.sourceItems {
				if p, ok := byID[src.ID]; ok && p.Status == organizer.StatusDone {
					if src.DeleteStaged || cfgCopy.Action == organizer.ActionMove || (deleteDeviceOriginals && src.CanDeleteDeviceOriginal()) {
						src.LocalPath = p.DestFullPath
						src.DeleteStaged = false
						src.ReadOnlySrc = false
						src.DeviceRemotePath = ""
						src.DeviceTransport = ""
					}
				}
				remaining = append(remaining, src)
			}
			a.sourceItems = remaining

			mDone := a.msgs(nil)
			if err != nil {
				if errors.IsCanceled(err) {
					a.statusBanner = mDone.BannerOrganizeCanceled(postSum.Completed)
					a.statusIsErr = false
				} else {
					a.statusBanner = mDone.BannerOrganizeError(err.Error())
					a.statusIsErr = true
				}
				return
			}
			a.statusIsErr = postSum.Failed > 0
			elapsedStr := postSum.Elapsed.Round(10 * time.Millisecond).String()
			if deviceDeleted > 0 {
				a.statusBanner = mDone.BannerOrganizeDoneDeleted(
					postSum.Completed,
					postSum.YearMonths,
					postSum.Duplicates,
					deviceDeleted,
					elapsedStr,
				)
			} else {
				a.statusBanner = mDone.BannerOrganizeDone(
					postSum.Completed,
					postSum.YearMonths,
					postSum.Duplicates,
					elapsedStr,
				)
			}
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
