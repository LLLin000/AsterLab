package shell

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// ConflictDiffLine represents one line in a localized conflict diff hunk (XC-2026-011 G-XC11-3).
type ConflictDiffLine struct {
	LineNo int
	Kind   string // "context" | "removed" | "added"
	Text   string
}

// ConflictDiffHunk captures the first differing window between local and remote previews
// with 1-based line numbers so tail differences stay visible even when head lines match.
type ConflictDiffHunk struct {
	FirstDiffLine int
	TotalHunks    int
	LocalLines    []ConflictDiffLine
	RemoteLines   []ConflictDiffLine
	Truncated     bool
}

func splitPreviewLines(s string) []string {
	norm := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if norm == "" {
		return nil
	}
	return strings.Split(norm, "\n")
}

// extractConflictDiffHunk locates the first real differing line between localText and remoteText
// and returns a bounded context window (up to maxLines) for side-by-side/stacked rendering.
func extractConflictDiffHunk(localText, remoteText string, maxLines int) ConflictDiffHunk {
	if maxLines <= 0 {
		maxLines = 8
	}
	localLines := splitPreviewLines(localText)
	remoteLines := splitPreviewLines(remoteText)
	maxLen := len(localLines)
	if len(remoteLines) > maxLen {
		maxLen = len(remoteLines)
	}
	if maxLen == 0 {
		return ConflictDiffHunk{}
	}

	firstDiff := -1
	totalHunks := 0
	inDiff := false
	for i := 0; i < maxLen; i++ {
		var l, r string
		if i < len(localLines) {
			l = localLines[i]
		}
		if i < len(remoteLines) {
			r = remoteLines[i]
		}
		same := i < len(localLines) && i < len(remoteLines) && l == r
		if !same {
			if firstDiff < 0 {
				firstDiff = i
			}
			if !inDiff {
				totalHunks++
				inDiff = true
			}
		} else {
			inDiff = false
		}
	}
	if firstDiff < 0 {
		return ConflictDiffHunk{}
	}

	ctxBefore := 1
	if maxLines >= 6 {
		ctxBefore = 2
	}
	start := max(0, firstDiff-ctxBefore)
	end := min(maxLen, start+maxLines)
	truncated := end < maxLen

	hunk := ConflictDiffHunk{
		FirstDiffLine: firstDiff + 1,
		TotalHunks:    totalHunks,
		Truncated:     truncated,
	}
	for i := start; i < end; i++ {
		hasL := i < len(localLines)
		hasR := i < len(remoteLines)
		var lText, rText string
		if hasL {
			lText = localLines[i]
		}
		if hasR {
			rText = remoteLines[i]
		}
		same := hasL && hasR && lText == rText
		if hasL {
			kind := "context"
			if !same {
				kind = "removed"
			}
			hunk.LocalLines = append(hunk.LocalLines, ConflictDiffLine{LineNo: i + 1, Kind: kind, Text: lText})
		}
		if hasR {
			kind := "context"
			if !same {
				kind = "added"
			}
			hunk.RemoteLines = append(hunk.RemoteLines, ConflictDiffLine{LineNo: i + 1, Kind: kind, Text: rText})
		}
	}
	return hunk
}

func renderConflictDiffBlock(tok theme.Tokens, lines []ConflictDiffLine, fallbackText string, emptyMatch bool) {
	if len(lines) == 0 {
		ui.Text(fallbackText).Style(
			style.FontSize(float32(tok.TextData)),
			style.TextColor(tok.Text),
		)
		if emptyMatch {
			ui.Text("前段摘要一致，差异可能位于后续正文或元数据").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
		}
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		for _, ln := range lines {
			rowBg := tok.Surface
			marker := " "
			markerColor := tok.TextMuted
			textColor := tok.Text
			switch ln.Kind {
			case "removed":
				rowBg = tok.DangerBg
				marker = "-"
				markerColor = tok.DangerText
			case "added":
				rowBg = tok.SuccessBg
				marker = "+"
				markerColor = tok.SuccessText
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Start),
				style.Gap(float32(tok.Spacing8)),
				style.Padding(0, float32(tok.Spacing4)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(rowBg),
			).Children(func() {
				ui.Text(fmt.Sprintf("%3d", ln.LineNo)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontFeatures("tnum"),
					style.TextColor(tok.TextMuted),
					style.NoShrink(true),
				)
				ui.Text(marker).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(markerColor),
					style.NoShrink(true),
				)
				ui.Text(ln.Text).Style(
					style.FontSize(float32(tok.TextData)),
					style.TextColor(textColor),
					style.Grow(1),
					style.MinWidth(0),
				)
			})
		}
	})
}

func (s *Shell) captureModalFocusAnchor(layerID string) {
	if s == nil || layerID == "" {
		return
	}
	anchor := FocusAnchor{Element: s.fallbackFocusEl}
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile {
		anchor.EditorTabID = tab.ID
	}
	s.layerArbiter().CaptureFocus(layerID, anchor)
}

func formatByteSizeCompact(n int64) string {
	switch {
	case n <= 0:
		return "0 B"
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// PendingSyncConflictCount returns the number of unresolved sync conflicts awaiting user choice.
func (s *Shell) PendingSyncConflictCount() int {
	if s == nil {
		return 0
	}
	return len(s.SyncConflicts)
}

// RenderSyncConflictStatusPill renders a quiet, non-alarmist recall pill
// ("◐ 同步冲突 (N)") whenever unresolved conflicts remain and the modal is closed
// (XC-2026-011 G-XC11-1). Clicking reopens OpenSyncConflictModal(0).
func (s *Shell) RenderSyncConflictStatusPill(tok theme.Tokens) {
	n := s.PendingSyncConflictCount()
	if n <= 0 || s.SyncConflictModalOpen {
		return
	}
	label := fmt.Sprintf("◐ 同步冲突 (%d)", n)
	btn := ui.ButtonBase().Key("sync-conflict-recall-pill").Label(label).Style(
		style.Padding(0, float32(tok.Spacing8)),
		style.Radius(float32(tok.PillRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Hover(style.Background(tok.GhostHover)),
		style.Align(style.Center),
		style.NoShrink(true),
	).OnClick(func() {
		s.OpenSyncConflictModal(0)
	})
	btn.Children(func() {
		ui.Text(label).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontFeatures("tnum"),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
			style.NoShrink(true),
		)
	})
}

func (s *Shell) OpenSyncConflictModal(idx int) {
	if len(s.SyncConflicts) == 0 {
		s.SyncConflictModalOpen = false
		return
	}
	if idx < 0 || idx >= len(s.SyncConflicts) {
		idx = 0
	}
	s.SyncConflictActiveIdx = idx
	s.SyncConflictModalOpen = true
	s.Invalidate()
}

func (s *Shell) OpenSyncAlertModal(title, message string, bullets []string, detail, kind string, canRepair, canRetry bool) {
	s.SyncAlertTitle = strings.TrimSpace(title)
	s.SyncAlertMessage = strings.TrimSpace(message)
	s.SyncAlertBullets = append([]string(nil), bullets...)
	s.SyncAlertDetail = strings.TrimSpace(detail)
	s.SyncAlertKind = strings.TrimSpace(kind)
	s.SyncAlertCanRepair = canRepair
	s.SyncAlertCanRetry = canRetry
	s.syncAlertDetailExpanded = false
	s.SyncAlertModalOpen = true
	s.Invalidate()
}

func (s *Shell) renderSyncModals(tok theme.Tokens) {
	s.renderSyncConflictModal(tok)
	s.renderSyncAlertModal(tok)
}

func (s *Shell) renderSyncConflictModal(tok theme.Tokens) {
	if len(s.SyncConflicts) == 0 {
		s.SyncConflictModalOpen = false
		s.SyncConflictActiveIdx = 0
		return
	}
	if s.SyncConflictActiveIdx < 0 || s.SyncConflictActiveIdx >= len(s.SyncConflicts) {
		s.SyncConflictActiveIdx = 0
	}
	c := ui.Current()
	isMobile := s.PeekMobileLayout()
	sz := c.Size().Peek()
	stacked := isMobile || (sz.Width > 0 && sz.Width < 680)
	panelW := float32(tok.Spacing48) * 14
	if sz.Width > 0 && sz.Width-float32(tok.Spacing32) < panelW {
		panelW = max(float32(tok.Spacing48)*6, sz.Width-float32(tok.Spacing32))
	}
	maxH := float32(tok.Spacing48) * 13
	if isMobile && sz.Height > 0 {
		maxH = max(float32(tok.Spacing48)*8, sz.Height-float32(tok.Spacing48)*2)
	} else if sz.Height > 0 && sz.Height-float32(tok.Spacing48) < maxH {
		maxH = max(float32(tok.Spacing48)*7, sz.Height-float32(tok.Spacing48))
	}

	openSig := s.signalPool().Bool("sync-conflict-modal-open", &s.SyncConflictModalOpen)
	if !s.SyncConflictModalOpen {
		s.layerArbiter().Register(LayerSpec{ID: "sync-conflict-modal"}, false)
		return
	}

	dismissConflictModal := func() {
		s.SyncConflictModalOpen = false
		openSig.Set(false)
		s.layerArbiter().RestoreFocusFor("sync-conflict-modal", kit.SafeCurrentContext())
		s.Invalidate()
	}
	s.captureModalFocusAnchor("sync-conflict-modal")
	s.Layers.Register("sync-conflict-modal", true, dismissConflictModal)
	s.layerArbiter().Register(LayerSpec{
		ID:            "sync-conflict-modal",
		Tier:          TierModalNested,
		BlocksTooltip: true,
		BlocksCanvas:  true,
		OnDismiss: func() bool {
			dismissConflictModal()
			return true
		},
	}, true)

	btnMinH := float32(0)
	if isMobile {
		btnMinH = float32(tok.Spacing48)
	}
	styleActionBtn := func(el ui.Element) ui.Element {
		if btnMinH > 0 {
			el.Style(style.MinHeight(btnMinH))
		}
		return el
	}

	modalPad := float32(tok.Spacing20)
	modalGap := float32(tok.Spacing16)
	if isMobile {
		modalPad = float32(tok.Spacing16)
		modalGap = float32(tok.Spacing12)
	}

	ui.Box().Key("sync-conflict-modal-root").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Key("sync-conflict-modal").Label("同步冲突处理").Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.MaxHeight(maxH),
				style.Padding(modalPad),
				style.Gap(modalGap),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				theme.LiquidDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyEscape, func() {
				if _, ok := s.layerArbiter().UnwindTopOnEsc(false); !ok {
					dismissConflictModal()
				}
			})

			cf := s.SyncConflicts[s.SyncConflictActiveIdx]
			docTitle := firstNonEmptyStr(strings.TrimSpace(cf.Title), strings.TrimSuffix(filepath.Base(cf.RelPath), filepath.Ext(cf.RelPath)), cf.RelPath)
			localLabel := firstNonEmptyStr(strings.TrimSpace(cf.LocalDeviceLabel), "当前设备")
			remoteLabel := firstNonEmptyStr(strings.TrimSpace(cf.RemoteDeviceLabel), "对端设备")
			localTime := firstNonEmptyStr(strings.TrimSpace(cf.LocalModTime), strings.TrimSpace(cf.DetectedAt), "未知时间")
			remoteTime := firstNonEmptyStr(strings.TrimSpace(cf.RemoteModTime), strings.TrimSpace(cf.DetectedAt), "未知时间")
			localPreview := firstNonEmptyStr(strings.TrimSpace(cf.LocalPreview), "暂无文本摘要")
			remotePreview := firstNonEmptyStr(strings.TrimSpace(cf.RemotePreview), "暂无文本摘要")
			diffHunk := extractConflictDiffHunk(localPreview, remotePreview, 8)

			panel.Children(func() {
				// Header
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
					kit.IconBox(tok, lucide.GitCompareArrows(), tok.TextMuted)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("同步冲突处理").Style(
							style.FontSize(float32(tok.TextSection)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
						)
						ui.Text("文档在两台设备上分别做了修改，请选择保留版本").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
						)
					})
					components.IconButton(lucide.X(), "关闭", components.ButtonGhost).OnClick(func() {
						dismissConflictModal()
					})
				})

				// Multi-conflict stepper pills
				if len(s.SyncConflicts) > 1 {
					ui.ScrollView().Scrollbars(false).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.NoShrink(true)).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							for i, item := range s.SyncConflicts {
								i := i
								item := item
								active := i == s.SyncConflictActiveIdx
								bg := tok.Elevated
								fg := tok.TextMuted
								borderCol := tok.BorderSubtle
								if active {
									bg = tok.SelectedRow
									fg = tok.Text
									borderCol = tok.Border
								}
								label := firstNonEmptyStr(strings.TrimSpace(item.Title), filepath.Base(item.RelPath))
								pill := ui.ButtonBase().Key(fmt.Sprintf("sync-conflict-tab-%d", i)).Label(label).Style(
									style.MinHeight(float32(tok.Spacing32)),
									style.Padding(0, float32(tok.Spacing12)),
									style.Radius(float32(tok.PillRadius)),
									style.Background(bg),
									style.BorderWidth(1),
									style.BorderColor(borderCol),
									style.Align(style.Center),
									style.NoShrink(true),
								).OnClick(func() {
									s.SyncConflictActiveIdx = i
									s.Invalidate()
								})
								pill.Children(func() {
									ui.Text(fmt.Sprintf("%d. %s", i+1, label)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(style.Medium),
										style.TextColor(fg),
										style.SingleLine(true),
									)
								})
							}
						})
					})
				}

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				// Scrollable comparison body
				ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(docTitle).Style(
								style.FontSize(float32(tok.TextBody)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
							)
							ui.Text(cf.RelPath).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
								style.Ellipsis("…"),
							)
						})

						renderVersionCard := func(key, heading, device, modTime string, sizeBytes int64, preview string, diffLines []ConflictDiffLine) {
							card := ui.Column().Key(key).Style(
								style.MinWidth(0),
								style.Padding(float32(tok.Spacing12)),
								style.Gap(float32(tok.Spacing8)),
								style.Radius(float32(tok.PanelRadius)),
								style.Background(tok.Elevated),
								style.BorderWidth(1),
								style.BorderColor(tok.BorderSubtle),
							)
							if !stacked {
								card.Style(style.Grow(1), style.Basis(0))
							} else {
								card.Style(style.Width(style.Fill))
							}
							card.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(heading).Style(
										style.FontSize(float32(tok.TextBody)),
										style.FontWeight(style.Semibold),
										style.TextColor(tok.Text),
									)
									kit.Badge(device, components.BadgeNeutral)
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								ui.Text("最后修改："+modTime).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.FontFeatures("tnum"),
								)
								if sizeBytes > 0 {
									ui.Text("大小："+formatByteSizeCompact(sizeBytes)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
										style.FontFeatures("tnum"),
									)
								}
								if diffHunk.FirstDiffLine > 0 {
									ui.Text(fmt.Sprintf("首个差异：第 %d 行（共 %d 处）", diffHunk.FirstDiffLine, diffHunk.TotalHunks)).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
										style.FontFeatures("tnum"),
									)
								}
								ui.Box().Style(
									style.Width(style.Fill),
									style.Padding(float32(tok.Spacing8)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.Surface),
									style.BorderWidth(1),
									style.BorderColor(tok.HairlineDivider),
								).Children(func() {
									renderConflictDiffBlock(tok, diffLines, preview, diffHunk.FirstDiffLine == 0 && strings.TrimSpace(preview) != "" && localPreview == remotePreview)
								})
							})
						}

						if stacked {
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
								renderVersionCard("sync-conflict-card-local", "本机版本", localLabel, localTime, cf.LocalSizeBytes, localPreview, diffHunk.LocalLines)
								renderVersionCard("sync-conflict-card-remote", "对端版本", remoteLabel, remoteTime, cf.RemoteSizeBytes, remotePreview, diffHunk.RemoteLines)
							})
						} else {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
								renderVersionCard("sync-conflict-card-local", "本机版本", localLabel, localTime, cf.LocalSizeBytes, localPreview, diffHunk.LocalLines)
								renderVersionCard("sync-conflict-card-remote", "对端版本", remoteLabel, remoteTime, cf.RemoteSizeBytes, remotePreview, diffHunk.RemoteLines)
							})
						}
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				resolveAndAdvance := func(choice string) {
					rel := cf.RelPath
					conf := cf.ConflictPath
					if s.OnResolveSyncConflict != nil {
						s.OnResolveSyncConflict(rel, conf, choice)
					}
					if len(s.SyncConflicts) <= 1 {
						dismissConflictModal()
						return
					} else if s.SyncConflictActiveIdx >= len(s.SyncConflicts)-1 {
						s.SyncConflictActiveIdx = max(0, len(s.SyncConflicts)-2)
					}
					s.Invalidate()
				}

				if stacked {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						styleActionBtn(components.Button("采用本机版本", components.ButtonPrimary).Key("sync-conflict-btn-local").Style(style.Width(style.Fill)).OnClick(func() {
							resolveAndAdvance("local")
						}))
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							styleActionBtn(components.Button("采用对端版本", components.ButtonSecondary).Key("sync-conflict-btn-remote").Style(style.Grow(1)).OnClick(func() {
								resolveAndAdvance("remote")
							}))
							styleActionBtn(components.Button("两份都保留", components.ButtonSecondary).Key("sync-conflict-btn-both").Style(style.Grow(1)).OnClick(func() {
								resolveAndAdvance("both")
							}))
						})
						styleActionBtn(components.Button("稍后处理", components.ButtonGhost).Key("sync-conflict-btn-later").Style(style.Width(style.Fill)).OnClick(func() {
							dismissConflictModal()
						}))
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
						styleActionBtn(components.Button("稍后处理", components.ButtonGhost).Key("sync-conflict-btn-later").OnClick(func() {
							dismissConflictModal()
						}))
						ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							styleActionBtn(components.Button("两份都保留", components.ButtonSecondary).Key("sync-conflict-btn-both").OnClick(func() {
								resolveAndAdvance("both")
							}))
							styleActionBtn(components.Button("采用对端版本", components.ButtonSecondary).Key("sync-conflict-btn-remote").OnClick(func() {
								resolveAndAdvance("remote")
							}))
							styleActionBtn(components.Button("采用本机版本", components.ButtonPrimary).Key("sync-conflict-btn-local").OnClick(func() {
								resolveAndAdvance("local")
							}))
						})
					})
				}
			})
		})
	})
}

func (s *Shell) renderSyncAlertModal(tok theme.Tokens) {
	if !s.SyncAlertModalOpen {
		s.layerArbiter().Register(LayerSpec{ID: "sync-alert-modal"}, false)
		return
	}
	c := ui.Current()
	isMobile := s.PeekMobileLayout()
	sz := c.Size().Peek()
	panelW := float32(tok.Spacing48) * 10
	if sz.Width > 0 && sz.Width-float32(tok.Spacing32) < panelW {
		panelW = max(float32(tok.Spacing48)*6, sz.Width-float32(tok.Spacing32))
	}
	openSig := s.signalPool().Bool("sync-alert-modal-open", &s.SyncAlertModalOpen)
	dismissAlertModal := func() {
		s.SyncAlertModalOpen = false
		openSig.Set(false)
		s.layerArbiter().RestoreFocusFor("sync-alert-modal", kit.SafeCurrentContext())
		s.Invalidate()
	}
	s.captureModalFocusAnchor("sync-alert-modal")
	s.Layers.Register("sync-alert-modal", true, dismissAlertModal)
	s.layerArbiter().Register(LayerSpec{
		ID:            "sync-alert-modal",
		Tier:          TierModalNested,
		BlocksTooltip: true,
		BlocksCanvas:  true,
		OnDismiss: func() bool {
			dismissAlertModal()
			return true
		},
	}, true)
	title := firstNonEmptyStr(strings.TrimSpace(s.SyncAlertTitle), "同步提示")
	message := firstNonEmptyStr(strings.TrimSpace(s.SyncAlertMessage), "本次同步未完成，本地数据完好无损。")
	btnMinH := float32(0)
	if isMobile {
		btnMinH = float32(tok.Spacing48)
	}
	styleActionBtn := func(el ui.Element) ui.Element {
		if btnMinH > 0 {
			el.Style(style.MinHeight(btnMinH))
		}
		return el
	}

	ui.Box().Key("sync-alert-modal-root").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Key("sync-alert-modal").Label(title).Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.Padding(float32(tok.Spacing20)),
				style.Gap(float32(tok.Spacing16)),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				theme.LiquidDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnShortcut(0, ui.KeyEscape, func() {
				if _, ok := s.layerArbiter().UnwindTopOnEsc(false); !ok {
					dismissAlertModal()
				}
			})

			panel.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
					kit.IconBox(tok, lucide.ShieldAlert(), tok.TextMuted)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(title).Style(
							style.FontSize(float32(tok.TextSection)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
						)
						ui.Text(message).Style(
							style.FontSize(float32(tok.TextBody)),
							style.TextColor(tok.TextMuted),
						)
					})
				})

				if len(s.SyncAlertBullets) > 0 {
					ui.Column().Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing12)),
						style.Gap(float32(tok.Spacing8)),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Elevated),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderSubtle),
					).Children(func() {
						for i, b := range s.SyncAlertBullets {
							if i > 0 {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							}
							ui.Text("• "+b).Style(
								style.FontSize(float32(tok.TextData)),
								style.TextColor(tok.Text),
							)
						}
					})
				}

				if strings.TrimSpace(s.SyncAlertDetail) != "" {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						chev := lucide.ChevronRight()
						if s.syncAlertDetailExpanded {
							chev = lucide.ChevronDown()
						}
						ui.ButtonBase().Key("sync-alert-detail-toggle").Label("技术详情").Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Justify(style.Start),
							style.Gap(float32(tok.Spacing4)),
						).OnClick(func() {
							s.syncAlertDetailExpanded = !s.syncAlertDetailExpanded
							s.Invalidate()
						}).Children(func() {
							ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
							ui.Text("技术详情").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
						if s.syncAlertDetailExpanded {
							ui.Box().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Elevated),
								style.BorderWidth(1),
								style.BorderColor(tok.HairlineDivider),
							).Children(func() {
								ui.Text(s.SyncAlertDetail).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
								)
							})
						}
					})
				}

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					if s.SyncAlertCanRepair {
						styleActionBtn(components.Button("重新配对", components.ButtonSecondary).Key("sync-alert-btn-repair").OnClick(func() {
							dismissAlertModal()
							s.SettingsView.Category = "sync"
							s.VaultSettingsOpen = true
							s.Invalidate()
						}))
					}
					if s.SyncAlertCanRetry {
						styleActionBtn(components.Button("重试", components.ButtonSecondary).Key("sync-alert-btn-retry").OnClick(func() {
							dismissAlertModal()
							if strings.TrimSpace(s.SyncSettings.LANConnectedHost) != "" && s.OnSyncLANNow != nil {
								s.OnSyncLANNow()
							} else if s.OnTriggerSyncNow != nil {
								s.OnTriggerSyncNow()
							}
							s.Invalidate()
						}))
					}
					styleActionBtn(components.Button("知道了", components.ButtonPrimary).Key("sync-alert-btn-ok").OnClick(func() {
						dismissAlertModal()
					}))
				})
			})
		})
	})
}
