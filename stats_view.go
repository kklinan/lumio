package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/locales"
)

type statsBarRow struct {
	Label string
	Count int
	Bytes int64
}

type albumStats struct {
	TotalCount int
	TotalBytes int64
	DupCount   int
	DupBytes   int64
	TypeRows   []statsBarRow
	MonthRows  []statsBarRow
	CameraRows []statsBarRow
}

func computeAlbumStats(plan []organizer.PlanItem, m locales.Messages) albumStats {
	var st albumStats
	if len(plan) == 0 {
		return st
	}

	var stdPhotoCnt, rawCnt, vidCnt, sideCnt int
	var stdPhotoBytes, rawBytes, vidBytes, sideBytes int64
	months := map[string]*statsBarRow{}
	cameras := map[string]*statsBarRow{}

	for _, it := range plan {
		sz := it.Source.Size
		st.TotalCount++
		st.TotalBytes += sz
		if it.Status == organizer.StatusDuplicate {
			st.DupCount++
			st.DupBytes += sz
		}

		switch it.Source.Kind {
		case metadata.MediaVideo:
			vidCnt++
			vidBytes += sz
		case metadata.MediaSidecar:
			sideCnt++
			sideBytes += sz
		default:
			if metadata.IsRAWExtension(it.Source.OrigName) {
				rawCnt++
				rawBytes += sz
			} else {
				stdPhotoCnt++
				stdPhotoBytes += sz
			}
		}

		ymKey := it.YearDir + "/" + it.MonthDir
		if ymKey == "/" {
			ymKey = it.Source.CaptureTime.Format("2006/01")
		}
		mr := months[ymKey]
		if mr == nil {
			mr = &statsBarRow{Label: ymKey}
			months[ymKey] = mr
		}
		mr.Count++
		mr.Bytes += sz

		camName := strings.TrimSpace(it.Source.CameraLabel)
		if camName == "" {
			camName = m.StatsCameraUnknown()
		}
		cr := cameras[camName]
		if cr == nil {
			cr = &statsBarRow{Label: camName}
			cameras[camName] = cr
		}
		cr.Count++
		cr.Bytes += sz
	}

	if stdPhotoCnt > 0 {
		st.TypeRows = append(st.TypeRows, statsBarRow{Label: m.StatsTypePhotos(), Count: stdPhotoCnt, Bytes: stdPhotoBytes})
	}
	if rawCnt > 0 {
		st.TypeRows = append(st.TypeRows, statsBarRow{Label: m.StatsTypeRAW(), Count: rawCnt, Bytes: rawBytes})
	}
	if vidCnt > 0 {
		st.TypeRows = append(st.TypeRows, statsBarRow{Label: m.StatsTypeVideos(), Count: vidCnt, Bytes: vidBytes})
	}
	if sideCnt > 0 {
		st.TypeRows = append(st.TypeRows, statsBarRow{Label: m.StatsTypeSidecars(), Count: sideCnt, Bytes: sideBytes})
	}

	for _, mr := range months {
		st.MonthRows = append(st.MonthRows, *mr)
	}
	slices.SortFunc(st.MonthRows, func(a, b statsBarRow) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(b.Label, a.Label)
	})
	if len(st.MonthRows) > 8 {
		st.MonthRows = st.MonthRows[:8]
	}

	for _, cr := range cameras {
		st.CameraRows = append(st.CameraRows, *cr)
	}
	slices.SortFunc(st.CameraRows, func(a, b statsBarRow) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Label, b.Label)
	})
	if len(st.CameraRows) > 8 {
		st.CameraRows = st.CameraRows[:8]
	}

	return st
}

func (a *app) renderStatsModal(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Modal(c.Key("stats_modal"), &a.showStatsModal, func() {
		ui.Column(c).Width(620).Height(520).Padding(16).Gap(12).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.StatsTitle()).FontSize(15).Bold().Grow(1)
				ui.Button(c.Key("stats_close_btn"), m.BannerClose()).OnClick(func() {
					a.showStatsModal = false
				})
			})
			ui.Divider(c)

			if len(a.planItems) == 0 {
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Text(c, m.StatsEmpty()).FontSize(12.5).TextColor(t.TextMuted)
				})
				return
			}

			st := computeAlbumStats(a.planItems, m)

			ui.Row(c).Gap(10).Children(func() {
				statCard(c, t, m.SummaryTotalTitle(),
					m.SummaryTotalValue(st.TotalCount),
					formatBytes(st.TotalBytes),
					t.Accent,
				)
				statCard(c, t, m.StatsDupSavingsTitle(),
					formatBytes(st.DupBytes),
					m.StatsDupSavingsSub(st.DupCount),
					t.Warning,
				)
			})

			ui.Scroll(c.Key("stats_scroll")).TrackScroll(&a.statsScroll).Grow(1).Gap(12).Children(func() {
				renderStatsBarSection(c, t, m.StatsByType(), st.TypeRows, st.TotalCount, t.Accent)
				renderStatsBarSection(c, t, m.StatsByMonth(), st.MonthRows, st.TotalCount, t.Success)
				renderStatsBarSection(c, t, m.StatsByCamera(), st.CameraRows, st.TotalCount, t.Warning)
			})
		})
	})
}

func renderStatsBarSection(c *ui.Context, t *ui.Theme, title string, rows []statsBarRow, total int, barColor ui.Color) {
	if len(rows) == 0 {
		return
	}
	maxCnt := 1
	for _, r := range rows {
		if r.Count > maxCnt {
			maxCnt = r.Count
		}
	}
	ui.Column(c).Padding(11, 13).Gap(7).Radius(8).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, title).FontSize(12.5).Bold()
		for i, r := range rows {
			row := r
			frac := float32(row.Count) / float32(maxCnt)
			pct := 0
			if total > 0 {
				pct = (row.Count * 100) / total
			}
			ui.Column(c.Key(fmt.Sprintf("%s_%d", title, i))).Gap(3).Children(func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.Text(c, row.Label).FontSize(11.5).Grow(1).SingleLine()
					ui.Textf(c, "%d (%d%%) · %s", row.Count, pct, formatBytes(row.Bytes)).
						FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
				ui.Box(c).Height(6).FillWidth().Draw(func(p *ui.Painter, rect ui.Rect) {
					p.Fill(rect, t.Border.Alpha(0.45), 3)
					fillW := rect.W * frac
					if fillW < 4 && row.Count > 0 {
						fillW = 4
					}
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: fillW, H: rect.H}, barColor, 3)
				})
			})
		}
	})
}
