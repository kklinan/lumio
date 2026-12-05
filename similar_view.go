package main

import (
	"context"
	"fmt"
	"os"

	"github.com/egoist/mygo/ui"
	"lumio/internal/metadata"
	"lumio/internal/organizer"
	"lumio/internal/similarity"
	"lumio/locales"
)

func (a *app) similarThreshold() int {
	switch a.similarSensIdx {
	case 0:
		return 4 // Strict
	case 2:
		return 10 // Loose
	default:
		return 6 // Balanced
	}
}

func (a *app) scanSimilarPhotos() {
	if a.busy || a.similarScanning {
		return
	}
	candidates := make([]similarity.PhotoCandidate, 0, len(a.sourceItems))
	for _, s := range a.sourceItems {
		if s.Kind != metadata.MediaPhoto || s.LocalPath == "" {
			continue
		}
		candidates = append(candidates, similarity.PhotoCandidate{
			ID:         s.ID,
			Name:       s.OrigName,
			Path:       s.LocalPath,
			Size:       s.Size,
			TimeSource: s.TimeSource,
			OrigExt:    s.OrigExt,
		})
	}
	maxDist := a.similarThreshold()

	if a.win == nil {
		groups, _ := similarity.FindSimilarGroups(context.Background(), candidates, maxDist, nil)
		a.similarGroups = groups
		a.similarScanned = true
		a.similarScanning = false
		return
	}

	a.similarScanning = true
	a.similarScanned = false
	a.similarDone = 0
	a.similarTotal = len(candidates)

	go func(cands []similarity.PhotoCandidate, dist int) {
		groups, _ := similarity.FindSimilarGroups(context.Background(), cands, dist, func(done, total int, _ string) {
			a.updateUI(func() {
				a.similarDone = done
				a.similarTotal = total
			})
		})
		a.updateUI(func() {
			a.similarScanning = false
			a.similarScanned = true
			a.similarGroups = groups
		})
	}(candidates, maxDist)
}

func (a *app) similarSuggestedDuplicateCount() int {
	n := 0
	for _, g := range a.similarGroups {
		for _, it := range g.Items {
			if !it.RecommendedKeep {
				n++
			}
		}
	}
	return n
}

func (a *app) removeSimilarSuggested() {
	if a.busy || a.similarScanning {
		return
	}
	removeSet := map[string]bool{}
	for _, g := range a.similarGroups {
		for _, it := range g.Items {
			if !it.RecommendedKeep {
				removeSet[it.Photo.Candidate.ID] = true
			}
		}
	}
	if len(removeSet) == 0 {
		return
	}
	kept := make([]organizer.SourceItem, 0, len(a.sourceItems))
	removed := 0
	for _, s := range a.sourceItems {
		if removeSet[s.ID] {
			if s.DeleteStaged && s.LocalPath != "" {
				_ = os.Remove(s.LocalPath)
			}
			delete(a.checkedIDs, s.ID)
			removed++
			continue
		}
		kept = append(kept, s)
	}
	a.sourceItems = kept
	a.similarGroups = nil
	a.clearPreviewMedia()
	a.rebuildPlan()
	a.statusIsErr = false
	a.statusBanner = a.msgs(nil).BannerSimilarRemoved(removed)
}

func (a *app) removeSingleSimilarItem(id string) {
	if a.busy || a.similarScanning || id == "" {
		return
	}
	kept := make([]organizer.SourceItem, 0, len(a.sourceItems))
	removed := false
	for _, s := range a.sourceItems {
		if s.ID == id {
			if s.DeleteStaged && s.LocalPath != "" {
				_ = os.Remove(s.LocalPath)
			}
			delete(a.checkedIDs, s.ID)
			removed = true
			continue
		}
		kept = append(kept, s)
	}
	if !removed {
		return
	}
	a.sourceItems = kept

	// Prune the removed item from similarGroups and drop groups with < 2 items.
	nextGroups := make([]similarity.SimilarGroup, 0, len(a.similarGroups))
	for _, g := range a.similarGroups {
		items := make([]similarity.SimilarItem, 0, len(g.Items))
		for _, it := range g.Items {
			if it.Photo.Candidate.ID != id {
				items = append(items, it)
			}
		}
		if len(items) >= 2 {
			items[0].RecommendedKeep = true
			for i := 1; i < len(items); i++ {
				items[i].RecommendedKeep = false
			}
			g.Items = items
			g.ID = len(nextGroups) + 1
			nextGroups = append(nextGroups, g)
		}
	}
	a.similarGroups = nextGroups
	a.clearPreviewMedia()
	a.rebuildPlan()
}

func (a *app) renderSimilarModal(c *ui.Context, t *ui.Theme, m locales.Messages) {
	ui.Modal(c.Key("similar_modal"), &a.showSimilarModal, func() {
		ui.Column(c).Width(620).Height(500).Padding(16).Gap(10).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.SimilarTitle()).FontSize(15).Bold().Grow(1)
				ui.Button(c.Key("similar_close_btn"), m.BannerClose()).OnClick(func() {
					a.showSimilarModal = false
				})
			})

			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, m.SimilarSensitivity()).FontSize(12).TextColor(t.TextMuted)
				ui.Segmented(c.Key("similar_sens_seg"), &a.similarSensIdx,
					m.SimilarStrict(), m.SimilarBalanced(), m.SimilarLoose(),
				).Label(m.SimilarSensitivity())
				ui.Spacer(c)
				ui.PrimaryButton(c.Key("similar_scan_btn"), m.SimilarScanBtn()).
					Disabled(a.busy || a.similarScanning).
					OnClick(a.scanSimilarPhotos)
			})

			if dupCount := a.similarSuggestedDuplicateCount(); dupCount > 0 && !a.similarScanning {
				ui.Row(c).Gap(8).Padding(8, 10).Radius(8).Background(t.Accent.Alpha(0.08)).Border(1, t.Accent.Alpha(0.28)).Children(func() {
					ui.Text(c, m.SimilarFoundSummary(len(a.similarGroups), dupCount)).FontSize(12).Bold().Grow(1)
					ui.Button(c.Key("similar_remove_all_btn"), m.SimilarRemoveAllBtn(dupCount)).
						Disabled(a.busy).
						OnClick(a.removeSimilarSuggested)
				})
			}

			ui.Divider(c)

			if a.similarScanning {
				ui.Column(c).Grow(1).Center().Gap(8).Padding(20).Children(func() {
					ui.Spinner(c)
					ui.Text(c, m.SimilarScanning()).FontSize(12.5).Bold()
					if a.similarTotal > 0 {
						ui.Textf(c, "%d / %d", a.similarDone, a.similarTotal).FontSize(11.5).TextColor(t.TextMuted)
					}
				})
				return
			}

			if !a.similarScanned {
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Text(c, m.SimilarEmpty()).FontSize(12.5).TextColor(t.TextMuted)
				})
				return
			}

			if len(a.similarGroups) == 0 {
				ui.Column(c).Grow(1).Center().Padding(24).Children(func() {
					ui.Text(c, m.SimilarNoMatches()).FontSize(12.5).TextColor(t.TextMuted)
				})
				return
			}

			ui.Scroll(c.Key("similar_scroll")).TrackScroll(&a.similarScroll).Grow(1).Gap(10).Children(func() {
				for _, grp := range a.similarGroups {
					g := grp
					ui.Column(c.Key(fmt.Sprintf("sim_grp_%d", g.ID))).Padding(10, 12).Gap(6).Radius(8).
						Background(t.Surface).Border(1, t.Border).Children(func() {
						ui.Text(c, m.SimilarGroupHeader(g.ID, len(g.Items))).FontSize(12).Bold()
						for _, item := range g.Items {
							it := item
							id := it.Photo.Candidate.ID
							ui.Row(c.Key("sim_it_"+id)).Gap(8).Padding(6, 8).Radius(6).
								Background(t.Background).Border(1, t.Border).Children(func() {
								if it.RecommendedKeep {
									ui.Badge(c, m.SimilarKeepBadge())
								} else {
									ui.Badge(c, m.SimilarDupBadge())
								}
								ui.Column(c).Gap(2).Grow(1).Children(func() {
									ui.Text(c, it.Photo.Candidate.Name).FontSize(12).Bold().SingleLine()
									meta := fmt.Sprintf("%dx%d · %s · %s",
										it.Photo.Width, it.Photo.Height,
										formatBytes(it.Photo.Candidate.Size),
										localizeTimeSource(m, it.Photo.Candidate.TimeSource),
									)
									ui.Text(c, meta).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
								})
								ui.Button(c.Key("sim_rm_"+id), m.PreviewActionRemove()).
									Disabled(a.busy).
									OnClick(func() {
										a.removeSingleSimilarItem(id)
									})
							})
						}
					})
				}
			})
		})
	})
}
