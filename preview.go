package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/locales"
)

const (
	maxPreviewPhotoBytes    = 64 * 1024 * 1024
	minInlineWorkspaceWidth = 1000 // >= 668 table + 12 gap + 320 inline preview
	minInlineWindowHeight   = 680  // enough vertical space so preview pane is not clipped
)

// canFitInlinePreview reports whether the main window currently has enough space
// to display both the full plan table and the inline preview panel side-by-side.
func (a *app) canFitInlinePreview(c *ui.Context) bool {
	winW, winH := c.Size()
	availW := winW - 40 - 14 // right workspace horizontal padding + 14px seam handle
	if !a.sidebarCollapsed {
		availW -= 388 // expanded left settings sidebar
	}
	return availW >= minInlineWorkspaceWidth && winH >= minInlineWindowHeight
}

func (a *app) previewTargetPath(it organizer.PlanItem) string {
	if it.Status == organizer.StatusDone && it.DestFullPath != "" {
		if _, err := os.Stat(it.DestFullPath); err == nil {
			return it.DestFullPath
		}
	}
	return it.Source.LocalPath
}

func (a *app) previewWindowTitle() string {
	m := a.msgs(nil)
	if a.selectedRow >= 0 && a.selectedRow < len(a.filteredPlan) {
		return m.PreviewPopupTitle(a.filteredPlan[a.selectedRow].Source.OrigName)
	}
	return m.PreviewTitle()
}

func (a *app) clearPreviewMedia() {
	a.previewGen++
	a.previewPath = ""
	a.previewLoading = false
	a.previewErr = ""
	a.previewBitmap = nil
	if a.previewVideo != nil {
		a.previewVideo.Close()
		a.previewVideo = nil
	}
}

func (a *app) closePreviewWindowForDock() {
	if a.previewWin == nil {
		return
	}
	w := a.previewWin
	a.previewWin = nil
	a.previewWinTitle = ""
	a.closingPreviewForDock = true
	if a.win != nil {
		a.win.Update(func() {
			w.Destroy()
			a.closingPreviewForDock = false
		})
	} else {
		w.Destroy()
		a.closingPreviewForDock = false
	}
}

func (a *app) destroyPreviewWindow() {
	if a.previewWin != nil {
		a.closingPreviewForDock = true
		a.previewWin.Destroy()
		a.previewWin = nil
		a.previewWinTitle = ""
		a.closingPreviewForDock = false
	}
}

func (a *app) openPreviewWindow() {
	if a.previewWin != nil || a.win == nil {
		return
	}
	title := a.previewWindowTitle()
	a.previewWinTitle = title
	pw := mygo.NewWindow(mygo.WindowOptions{
		Parent:    a.win,
		Title:     title,
		Width:     560,
		Height:    640,
		MinWidth:  420,
		MinHeight: 460,
		StateKey:  "lumio-preview",
		Content:   ui.View(a.previewWindowView),
	})
	pw.OnClosed(func() {
		wasDocking := a.closingPreviewForDock
		a.previewWin = nil
		a.previewWinTitle = ""
		if !wasDocking {
			a.showPreview = false
			a.previewPopupMode = false
			a.clearPreviewMedia()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	})
	a.previewWin = pw
}

// syncPreviewPresentation decides whether preview renders inline or in the single
// reusable popup preview window/dialog, keeping the same popup when switching files.
func (a *app) syncPreviewPresentation(canFitInline bool) {
	if a.win == nil && a.previewPopupMode && !a.previewModalOpen {
		// User dismissed the headless modal via Escape or backdrop click.
		a.showPreview = false
		a.previewPopupMode = false
		a.clearPreviewMedia()
		return
	}

	hasSelection := a.selectedRow >= 0 && a.selectedRow < len(a.filteredPlan)
	wantPopup := a.showPreview && !canFitInline && hasSelection && !a.showHistoryModal && !a.showSimilarModal && !a.showTimeModal && !a.showStatsModal
	a.previewPopupMode = wantPopup

	if a.win == nil {
		// Headless Tester mode uses a single reusable in-window modal when wantPopup is true.
		a.previewModalOpen = wantPopup
		return
	}

	if wantPopup {
		if a.previewWin == nil && !a.openingPreviewWin {
			a.openingPreviewWin = true
			a.win.Update(func() {
				a.openingPreviewWin = false
				if !a.previewPopupMode || a.previewWin != nil {
					return
				}
				a.openPreviewWindow()
			})
		} else if a.previewWin != nil {
			title := a.previewWindowTitle()
			if title != a.previewWinTitle {
				a.previewWinTitle = title
				a.previewWin.SetTitle(title)
			}
			a.previewWin.Invalidate()
		}
		return
	}

	if a.previewWin != nil && !a.closingPreviewForDock {
		a.closePreviewWindowForDock()
	}
}

func (a *app) stepPreviewSelection(delta int) {
	if len(a.filteredPlan) == 0 {
		return
	}
	next := a.selectedRow + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.filteredPlan) {
		next = len(a.filteredPlan) - 1
	}
	if next == a.selectedRow {
		return
	}
	a.selectedRow = next
	a.syncPreviewSelection()
	if a.previewWin != nil {
		title := a.previewWindowTitle()
		a.previewWinTitle = title
		a.previewWin.SetTitle(title)
		a.previewWin.Invalidate()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) syncPreviewSelection() {
	if !a.showPreview || a.selectedRow < 0 || a.selectedRow >= len(a.filteredPlan) {
		if a.previewPath != "" || a.previewBitmap != nil || a.previewVideo != nil || a.previewLoading {
			a.clearPreviewMedia()
		}
		return
	}

	it := a.filteredPlan[a.selectedRow]
	target := a.previewTargetPath(it)
	if target == a.previewPath {
		return
	}

	a.clearPreviewMedia()
	a.previewPath = target
	if target == "" {
		return
	}

	if it.Source.Kind == metadata.MediaVideo {
		if a.win == nil {
			// Headless test mode: do not start OS media framework decoders.
			return
		}
		p, err := video.Open(target)
		if err != nil {
			a.previewErr = err.Error()
			return
		}
		p.SetLoop(true).SetMuted(true)
		a.previewVideo = p
		return
	}

	gen := a.previewGen
	ext := strings.ToLower(filepath.Ext(target))
	a.previewLoading = true

	go func(loadGen int, path, extLower string) {
		bmp, err := decodePhotoPreview(path, extLower)
		a.updateUI(func() {
			if a.previewGen != loadGen {
				return
			}
			a.previewLoading = false
			if err != nil {
				a.previewErr = err.Error()
				return
			}
			a.previewBitmap = bmp
		})
	}(gen, target, ext)
}

func decodePhotoPreview(path, extLower string) (*ui.Bitmap, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() <= 0 || info.Size() > maxPreviewPhotoBytes {
		return nil, fmt.Errorf("file too large for preview")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bmp, decErr := ui.DecodeBitmap(data); decErr == nil && bmp != nil {
		return bmp, nil
	}

	// On macOS, use built-in sips to transcode HEIC/HEIF/TIFF/RAW into a preview JPEG.
	if runtime.GOOS == "darwin" {
		if jpgData, convErr := renderMacOSSIPSPreview(path); convErr == nil {
			if bmp, decErr := ui.DecodeBitmap(jpgData); decErr == nil && bmp != nil {
				return bmp, nil
			}
		}
	} else if runtime.GOOS == "linux" {
		if jpgData, convErr := renderLinuxPreview(path, extLower); convErr == nil {
			if bmp, decErr := ui.DecodeBitmap(jpgData); decErr == nil && bmp != nil {
				return bmp, nil
			}
		}
	}

	return nil, fmt.Errorf("unsupported preview format: %s", extLower)
}

func renderLinuxPreview(srcPath, extLower string) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "lumio-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "preview.jpg")
	if extLower == ".heic" || extLower == ".heif" || extLower == ".avif" {
		if bin, err := exec.LookPath("heif-convert"); err == nil {
			if exec.Command(bin, "-q", "85", srcPath, outPath).Run() == nil {
				return os.ReadFile(outPath)
			}
		}
	}
	for _, binName := range []string{"magick", "convert"} {
		if bin, err := exec.LookPath(binName); err == nil {
			if exec.Command(bin, srcPath+"[0]", "-auto-orient", "-thumbnail", "1200x1200>", outPath).Run() == nil {
				return os.ReadFile(outPath)
			}
		}
	}
	return nil, fmt.Errorf("no linux preview converter available")
}

func renderMacOSSIPSPreview(srcPath string) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "lumio-preview-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "preview.jpg")
	cmd := exec.Command("/usr/bin/sips", "-s", "format", "jpeg", "-Z", "1200", srcPath, "--out", outPath)
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return os.ReadFile(outPath)
}

// previewWindowView renders the reusable standalone popup preview window.
func (a *app) previewWindowView(c *ui.Context) {
	a.applyTheme(c)
	t := c.Theme()
	m := a.msgs(c)

	c.OnShortcut(0, ui.KeyEscape, func() {
		if a.previewWin != nil {
			a.previewWin.Close()
		}
	})
	c.OnShortcut(0, ui.KeyLeft, func() { a.stepPreviewSelection(-1) })
	c.OnShortcut(0, ui.KeyRight, func() { a.stepPreviewSelection(1) })

	ui.Column(c).Fill().Background(t.Background).Children(func() {
		a.renderPreviewBody(c, t, m, &a.previewWinScroll, &a.previewWinSplitPct, 64, func() {
			if a.previewWin != nil {
				a.previewWin.Close()
			}
		})
	})
}

// renderPreviewModal renders the reusable in-window popup preview when running headless (ui.NewTester).
func (a *app) renderPreviewModal(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Modal(c.Key("preview_modal"), &a.previewModalOpen, func() {
		ui.Column(c).Width(520).Height(560).Children(func() {
			a.renderPreviewBody(c, t, m, &a.previewModalScroll, &a.previewModalSplitPct, 56, func() {
				a.showPreview = false
				a.previewPopupMode = false
				a.previewModalOpen = false
				a.clearPreviewMedia()
			})
		})
	})
}

func (a *app) renderPreviewPane(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Column(c.Key("preview_pane")).Width(320).Shrink(0).Radius(10).Clip().
		Border(1, t.Border).Background(t.Surface.Alpha(0.45)).Children(func() {
		a.renderPreviewBody(c, t, m, &a.previewScroll, &a.previewInlineSplitPct, 48, func() {
			a.showPreview = false
			a.clearPreviewMedia()
		})
	})
}

func (a *app) renderPreviewBody(
	c *ui.Context,
	t *ui.Theme,
	m locales.Messages,
	scrollState *ui.ScrollState,
	splitPct *float32,
	defaultSplitPct float32,
	onClose func(),
) {
	// Header with navigation & close button
	ui.Row(c).Padding(10, 12).Gap(6).Children(func() {
		ui.Text(c, m.PreviewTitle()).FontSize(12.5).Bold().Grow(1).SingleLine()
		if len(a.filteredPlan) > 1 && a.selectedRow >= 0 && a.selectedRow < len(a.filteredPlan) {
			ui.Textf(c, "%d / %d", a.selectedRow+1, len(a.filteredPlan)).FontSize(11).TextColor(t.TextMuted)
			ui.Button(c.Key("preview_prev_btn"), m.PreviewPrev()).Disabled(a.selectedRow <= 0).OnClick(func() {
				a.stepPreviewSelection(-1)
			})
			ui.Button(c.Key("preview_next_btn"), m.PreviewNext()).Disabled(a.selectedRow >= len(a.filteredPlan)-1).OnClick(func() {
				a.stepPreviewSelection(1)
			})
		}
		ui.Button(c.Key("preview_close_btn"), m.BannerClose()).OnClick(onClose)
	})
	ui.Divider(c)

	if a.selectedRow < 0 || a.selectedRow >= len(a.filteredPlan) {
		ui.Column(c).Grow(1).Center().Padding(20).Gap(10).Children(func() {
			ui.Icon(c, iconCamera).FontSize(28).TextColor(t.TextMuted)
			ui.Text(c, m.PreviewEmptyHint()).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}

	it := a.filteredPlan[a.selectedRow]
	targetPath := a.previewTargetPath(it)

	if *splitPct <= 0 {
		*splitPct = defaultSplitPct
	}

	// Vertically resizable split: drag the divider between the media area (top)
	// and file metadata/actions (bottom), or double-click to reset.
	ui.SplitVerticalPercent(c.Key("preview_media_split"), splitPct, func() {
		ui.Column(c).Fill().Padding(12, 12, 8, 12).Gap(8).Children(func() {
			// Media canvas scales to fill the resized top pane.
			ui.Column(c).Grow(1).MinHeight(80).Radius(8).Clip().Center().
				Background(t.Background).Border(1, t.Border).Children(func() {
				switch {
				case a.previewLoading:
					ui.Row(c).Gap(8).Center().Children(func() {
						ui.Spinner(c)
						ui.Text(c, m.PreviewLoading()).FontSize(12).TextColor(t.TextMuted)
					})
				case a.previewBitmap != nil:
					ui.Image(c, a.previewBitmap).Fill().Fit(ui.Contain).Radius(6)
				case a.previewVideo != nil:
					ui.Video(c, a.previewVideo).Fill().Fit(ui.Contain).Radius(6)
				default:
					ui.Column(c).Center().Padding(14).Gap(8).Children(func() {
						ui.Icon(c, iconCamera).FontSize(24).TextColor(t.TextMuted)
						ui.Text(c, m.PreviewUnsupported(it.Source.OrigExt)).FontSize(11.5).TextColor(t.TextMuted)
						if targetPath != "" {
							ui.Button(c.Key("preview_open_fallback"), m.PreviewOpenExternal()).OnClick(func() {
								if a.win != nil {
									_ = mygo.Shell.OpenPath(targetPath)
								}
							})
						}
					})
				}
			})

			// Video controls docked cleanly beneath the video inside the top pane.
			if p := a.previewVideo; p != nil {
				ui.Row(c).Gap(8).Shrink(0).Children(func() {
					playLabel := m.PreviewPlay()
					if p.Playing() {
						playLabel = m.PreviewPause()
					}
					ui.Button(c.Key("preview_play_btn"), playLabel).Grow(1).OnClick(func() {
						if p.Playing() {
							p.Pause()
						} else {
							p.Play()
						}
					})
					muteLabel := m.PreviewMute()
					if p.Muted() {
						muteLabel = m.PreviewUnmute()
					}
					ui.Button(c.Key("preview_mute_btn"), muteLabel).Grow(1).OnClick(func() {
						p.SetMuted(!p.Muted())
					})
				})
			}
		})
	}, func() {
		ui.Scroll(c.Key("preview_scroll")).TrackScroll(scrollState).Fill().Padding(8, 12, 12, 12).Gap(8).Children(func() {
			// File details
			ui.Column(c).Gap(6).Padding(10).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
				previewMetaRow(c, t, m.PreviewMetaOrig(), it.Source.OrigName)
				previewMetaRow(c, t, m.PreviewMetaDest(), it.DestRelPath)
				previewMetaRow(c, t, m.PreviewMetaTime(),
					fmt.Sprintf("%s (%s)", it.Source.CaptureTime.Format("2006-01-02 15:04:05"), localizeTimeSource(m, it.Source.TimeSource)),
				)
				previewMetaRow(c, t, m.PreviewMetaSize(), fmt.Sprintf("%s · %s", formatBytes(it.Source.Size), localizeStatus(m, it.Status)))
				if it.Source.CameraLabel != "" {
					previewMetaRow(c, t, m.PreviewMetaCamera(), it.Source.CameraLabel)
				}
				if it.Source.DisplaySource != "" {
					previewMetaRow(c, t, m.PreviewMetaSource(), it.Source.DisplaySource)
				}
			})

			if strings.EqualFold(it.Source.DevicePlatform, "iOS") {
				ui.Text(c, m.DevNoDeleteIOS()).FontSize(11).TextColor(t.TextMuted)
			}

			// Quick actions
			ui.Column(c).Gap(6).Children(func() {
				if it.Source.MotionPhoto && targetPath != "" {
					ui.PrimaryButton(c.Key("preview_motion_btn"), m.PreviewExtractMotion()).OnClick(func() {
						a.extractAndPlayMotionPhoto(it)
					})
				}
				if targetPath != "" {
					ui.Button(c.Key("preview_open_btn"), m.PreviewOpenExternal()).OnClick(func() {
						if a.win != nil {
							_ = mygo.Shell.OpenPath(targetPath)
						}
					})
				}

				ui.Row(c).Gap(8).Children(func() {
					ui.Button(c.Key("preview_remove_btn"), m.PreviewActionRemove()).Grow(1).Disabled(a.busy).OnClick(func() {
						a.removePlanItem(it)
					})
					if it.Status == organizer.StatusDone && it.DestFullPath != "" {
						ui.Button(c.Key("preview_del_dest_btn"), m.PreviewActionDeleteDest()).Grow(1).Disabled(a.busy).OnClick(func() {
							a.confirmDeleteArchivedItem(it)
						})
					} else if canTrashLocalSource(it.Source) {
						ui.Button(c.Key("preview_trash_src_btn"), m.PreviewActionTrashSrc()).Grow(1).Disabled(a.busy).OnClick(func() {
							a.confirmTrashLocalItem(it)
						})
					}
				})
			})
		})
	}).SplitReset(defaultSplitPct).Grow(1)
}

func previewMetaRow(c *ui.Context, t *ui.Theme, label, val string) {
	ui.Column(c).Gap(1).Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(t.TextMuted)
		ui.Text(c, val).FontSize(11.5).SingleLine()
	})
}

func canTrashLocalSource(src organizer.SourceItem) bool {
	if src.LocalPath == "" || src.DeleteStaged {
		return false
	}
	if strings.EqualFold(src.DevicePlatform, "iOS") {
		return false
	}
	return src.DeviceTransport == "" || src.DeviceTransport == "Mounted"
}

func (a *app) extractAndPlayMotionPhoto(it organizer.PlanItem) {
	srcPath := a.previewTargetPath(it)
	if srcPath == "" {
		return
	}
	m := a.msgs(nil)
	outDir := filepath.Join(a.stagingParentDir(), fmt.Sprintf(".lumio-motion-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		a.statusIsErr = true
		a.statusBanner = m.BannerMotionFailed(err.Error())
		return
	}
	stem := strings.TrimSuffix(it.Source.OrigName, filepath.Ext(it.Source.OrigName))
	mp4Name := stem + "_motion.mp4"
	mp4Path := filepath.Join(outDir, mp4Name)
	if err := metadata.ExtractMotionPhotoVideo(srcPath, mp4Path); err != nil {
		_ = os.RemoveAll(outDir)
		a.statusIsErr = true
		a.statusBanner = m.BannerMotionFailed(err.Error())
		return
	}
	a.stagingDirs = append(a.stagingDirs, outDir)
	a.statusIsErr = false
	a.statusBanner = m.BannerMotionExtracted(mp4Name)

	if a.win != nil {
		if a.previewVideo != nil {
			a.previewVideo.Close()
			a.previewVideo = nil
		}
		if p, err := video.Open(mp4Path); err == nil {
			a.previewBitmap = nil
			p.SetLoop(true).SetMuted(false)
			p.Play()
			a.previewVideo = p
			return
		}
		_ = mygo.Shell.OpenPath(mp4Path)
	}
}
