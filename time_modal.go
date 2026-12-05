package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"lumio/locales"
)

func (a *app) openTimeAdjustModal(ids []string) {
	if a.busy || len(ids) == 0 {
		return
	}
	a.timeTargetIDs = append([]string(nil), ids...)
	a.timeMode = 0
	a.timeOffsetHours = "0"
	a.timeOffsetMins = "0"
	if firstTime, ok := a.firstTargetCaptureTime(); ok {
		a.timeFixedStr = firstTime.In(time.Local).Format("2006-01-02 15:04:05")
	} else {
		a.timeFixedStr = time.Now().Format("2006-01-02 15:04:05")
	}
	a.showTimeModal = true
}

func (a *app) firstTargetCaptureTime() (time.Time, bool) {
	if len(a.timeTargetIDs) == 0 {
		return time.Time{}, false
	}
	target := a.timeTargetIDs[0]
	for _, s := range a.sourceItems {
		if s.ID == target {
			return s.CaptureTime, true
		}
	}
	return time.Time{}, false
}

func (a *app) hasAnyAdjustedTarget() bool {
	if len(a.timeTargetIDs) == 0 {
		return false
	}
	set := make(map[string]bool, len(a.timeTargetIDs))
	for _, id := range a.timeTargetIDs {
		set[id] = true
	}
	for _, s := range a.sourceItems {
		if set[s.ID] && !s.OrigCaptureTime.IsZero() {
			return true
		}
	}
	return false
}

func (a *app) parseTimeAdjustment() (delta time.Duration, fixed time.Time, valid bool) {
	if a.timeMode == 1 {
		parsed, err := time.ParseInLocation("2006-01-02 15:04:05", strings.TrimSpace(a.timeFixedStr), time.Local)
		if err != nil {
			return 0, time.Time{}, false
		}
		return 0, parsed, true
	}
	hStr := strings.TrimSpace(a.timeOffsetHours)
	mStr := strings.TrimSpace(a.timeOffsetMins)
	var h, mins int
	var err error
	if hStr != "" {
		h, err = strconv.Atoi(hStr)
		if err != nil {
			return 0, time.Time{}, false
		}
	}
	if mStr != "" {
		mins, err = strconv.Atoi(mStr)
		if err != nil {
			return 0, time.Time{}, false
		}
	}
	d := time.Duration(h)*time.Hour + time.Duration(mins)*time.Minute
	if d == 0 {
		return 0, time.Time{}, false
	}
	return d, time.Time{}, true
}

func (a *app) applyTimeAdjustment() {
	if a.busy || len(a.timeTargetIDs) == 0 {
		return
	}
	delta, fixed, valid := a.parseTimeAdjustment()
	if !valid {
		return
	}
	set := make(map[string]bool, len(a.timeTargetIDs))
	for _, id := range a.timeTargetIDs {
		set[id] = true
	}
	updated := 0
	for i := range a.sourceItems {
		s := &a.sourceItems[i]
		if !set[s.ID] {
			continue
		}
		if s.OrigCaptureTime.IsZero() {
			s.OrigCaptureTime = s.CaptureTime
		}
		if a.timeMode == 1 {
			s.CaptureTime = fixed
		} else {
			s.CaptureTime = s.CaptureTime.Add(delta)
		}
		s.TimeAdjusted = true
		s.TimeSource = "校准时间"
		updated++
	}
	a.persistConfig()
	a.showTimeModal = false
	if updated > 0 {
		a.rebuildPlan()
		a.statusIsErr = false
		a.statusBanner = a.msgs(nil).BannerTimeAdjusted(updated)
	}
}

func (a *app) resetTimeAdjustment() {
	if a.busy || len(a.timeTargetIDs) == 0 {
		return
	}
	set := make(map[string]bool, len(a.timeTargetIDs))
	for _, id := range a.timeTargetIDs {
		set[id] = true
	}
	restored := 0
	for i := range a.sourceItems {
		s := &a.sourceItems[i]
		if !set[s.ID] || s.OrigCaptureTime.IsZero() {
			continue
		}
		s.CaptureTime = s.OrigCaptureTime
		s.OrigCaptureTime = time.Time{}
		s.TimeAdjusted = false
		s.TimeSource = "EXIF"
		restored++
	}
	a.showTimeModal = false
	if restored > 0 {
		a.rebuildPlan()
		a.statusIsErr = false
		a.statusBanner = a.msgs(nil).BannerTimeReset(restored)
	}
}

func (a *app) renderTimeModal(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Modal(c.Key("time_modal"), &a.showTimeModal, func() {
		ui.Column(c).Width(480).Padding(16).Gap(12).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.TimeModalTitle()).FontSize(15).Bold().Grow(1)
				ui.Button(c.Key("time_close_btn"), m.BannerClose()).OnClick(func() {
					a.showTimeModal = false
				})
			})
			ui.Text(c, m.TimeTargetCount(len(a.timeTargetIDs))).FontSize(12).TextColor(t.TextMuted)

			ui.Segmented(c.Key("time_mode_seg"), &a.timeMode, m.TimeModeOffset(), m.TimeModeFixed()).
				FillEqually().Label(m.TimeModalTitle())

			if a.timeMode == 0 {
				ui.Row(c).Wrap().Gap(6).Children(func() {
					for _, h := range []int{-12, -8, -1, 1, 8, 12} {
						hrs := h
						lbl := fmt.Sprintf("%+dh", hrs)
						ui.Button(c.Key("tz_"+lbl), lbl).OnClick(func() {
							a.timeOffsetHours = strconv.Itoa(hrs)
							a.timeOffsetMins = "0"
						})
					}
				})
				ui.Row(c).Gap(10).Children(func() {
					ui.Column(c).Gap(3).Grow(1).Children(func() {
						ui.Text(c, m.TimeOffsetHoursLabel()).FontSize(11).TextColor(t.TextMuted)
						ui.TextInput(c.Key("time_off_h"), &a.timeOffsetHours).Placeholder("0").Label(m.TimeOffsetHoursLabel())
					})
					ui.Column(c).Gap(3).Grow(1).Children(func() {
						ui.Text(c, m.TimeOffsetMinsLabel()).FontSize(11).TextColor(t.TextMuted)
						ui.TextInput(c.Key("time_off_m"), &a.timeOffsetMins).Placeholder("0").Label(m.TimeOffsetMinsLabel())
					})
				})
			} else {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, m.TimeFixedLabel()).FontSize(11).TextColor(t.TextMuted)
					ui.TextInput(c.Key("time_fixed_in"), &a.timeFixedStr).
						Placeholder("2026-11-26 09:41:01").
						Label(m.TimeFixedLabel())
				})
			}

			delta, fixed, valid := a.parseTimeAdjustment()
			if sampleT, ok := a.firstTargetCaptureTime(); ok {
				if valid {
					after := fixed
					if a.timeMode == 0 {
						after = sampleT.Add(delta)
					}
					ui.Text(c, m.TimePreviewLabel(
						sampleT.In(time.Local).Format("2006-01-02 15:04:05"),
						after.In(time.Local).Format("2006-01-02 15:04:05"),
					)).FontSize(12).Bold().TextColor(t.Accent)
				} else {
					ui.Text(c, m.TimeInvalidInput()).FontSize(11.5).TextColor(t.Danger)
				}
			}

			ui.Divider(c)

			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Gap(2).Grow(1).Children(func() {
					ui.Text(c, m.TimeWriteExifTitle()).FontSize(12)
					ui.Text(c, m.TimeWriteExifDesc()).FontSize(10.5).TextColor(t.TextMuted)
				})
				if ui.Switch(c.Key("time_write_exif_sw"), &a.cfg.WriteEXIFTime).Label(m.TimeWriteExifTitle()).Changed() {
					a.persistConfig()
				}
			})

			ui.Row(c).Gap(8).Children(func() {
				if a.hasAnyAdjustedTarget() {
					ui.Button(c.Key("time_reset_btn"), m.TimeResetBtn()).OnClick(a.resetTimeAdjustment)
				}
				ui.Spacer(c)
				ui.Button(c.Key("time_cancel_btn"), m.ConfirmCancelBtn()).OnClick(func() {
					a.showTimeModal = false
				})
				ui.PrimaryButton(c.Key("time_apply_btn"), m.TimeApplyBtn()).Disabled(!valid).OnClick(a.applyTimeAdjustment)
			})
		})
	})
}
