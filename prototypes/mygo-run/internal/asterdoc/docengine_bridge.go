package asterdoc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

var (
	sharedInteractMu   sync.Mutex
	sharedInteractCtrl *interact.SessionController
)

// SharedInteractController returns the process-wide interact.SessionController
// shared between asterdoc geometric handles and the mobile VernierScrubRail overlay.
func SharedInteractController() *interact.SessionController {
	sharedInteractMu.Lock()
	defer sharedInteractMu.Unlock()
	if sharedInteractCtrl == nil {
		sharedInteractCtrl = interact.NewSessionController()
	}
	return sharedInteractCtrl
}

// DocEngine returns a lazily initialized, source-synced *docengine.Engine handle
// backed by v.Doc.Source. It avoids reparsing unless the markdown source changes.
func (v *View) DocEngine() *docengine.Engine {
	if v == nil || v.Doc == nil {
		return nil
	}
	src := v.Doc.Source
	if strings.TrimSpace(src) == "" {
		return nil
	}
	if v.docEng != nil && v.docEngSource == src {
		return v.docEng
	}
	if v.docEng != nil {
		if err := v.docEng.SyncExternalSource(src); err == nil {
			v.docEngSource = src
			return v.docEng
		}
		return v.docEng
	}
	eng, err := docengine.New(src)
	if err != nil {
		return nil
	}
	v.docEng = eng
	v.docEngSource = src
	return v.docEng
}

// SyncDocEngineSource reconciles an external or host Undo/Redo markdown source
// update into v.docEng while preserving the *docengine.Engine instance so
// v.Doc, v.docEng, EvalSnapshot, and WellProvenance stay in atomic lockstep.
func (v *View) SyncDocEngineSource(source string) {
	if v == nil {
		return
	}
	if strings.TrimSpace(source) == "" {
		v.docEng = nil
		v.docEngSource = ""
		return
	}
	if v.docEng == nil {
		if eng, err := docengine.New(source); err == nil {
			v.docEng = eng
			v.docEngSource = source
			if d := eng.Document(); d != nil {
				if v.Doc != nil {
					*v.Doc = *d
				} else {
					cp := *d
					v.Doc = &cp
				}
			}
		}
		return
	}
	if err := v.docEng.SyncExternalSource(source); err == nil {
		v.docEngSource = source
		if d := v.docEng.Document(); d != nil {
			if v.Doc != nil {
				*v.Doc = *d
			} else {
				cp := *d
				v.Doc = &cp
			}
		}
		return
	}
	v.docEngSource = source
}

// SciGraph returns the live SciGraph from docengine when available, falling back
// to the memoized CachedBuildSciGraph cache.
func (v *View) SciGraph() *SciGraph {
	if v == nil || v.Doc == nil {
		return nil
	}
	if eng := v.DocEngine(); eng != nil {
		if snap := eng.Snapshot(); snap != nil && snap.Graph != nil {
			return snap.Graph
		}
	}
	return CachedBuildSciGraph(v.Doc)
}

func (v *View) docEngineMode() string {
	if v == nil {
		return "design"
	}
	switch v.Mode {
	case ModeRun:
		return "run"
	case ModeReview:
		return "review"
	case ModeNotebook:
		return "notebook"
	default:
		return "design"
	}
}

func (v *View) syncSourceFromDocEngine(nextSrc string, nextDoc *Document) {
	if v == nil || nextSrc == "" {
		return
	}
	v.docEngSource = nextSrc
	if nextDoc == nil {
		if parsed, err := Parse(nextSrc); err == nil {
			nextDoc = parsed
		}
	}
	if nextDoc != nil {
		if v.Doc != nil {
			*v.Doc = *nextDoc
		} else {
			cp := *nextDoc
			v.Doc = &cp
		}
	}
	if v.OnChange != nil {
		v.OnChange(nextSrc)
	}
}

// ApplySemanticTx applies typed semantic commands through the live docengine.Engine,
// syncs the materialized .asterml source back into *View, and emits a single OnChange
// commit so host Undo history stays clean and single-step.
func (v *View) ApplySemanticTx(req docengine.TxRequest) (*docengine.TxResult, error) {
	eng := v.DocEngine()
	if eng == nil {
		return nil, fmt.Errorf("docengine is unavailable for current document")
	}
	if req.ExpectRev == 0 {
		req.ExpectRev = eng.Rev()
	}
	if strings.TrimSpace(req.Author) == "" {
		req.Author = "human"
	}
	if strings.TrimSpace(req.Mode) == "" {
		req.Mode = v.docEngineMode()
	}
	res, err := eng.ApplyTx(req)
	if err != nil {
		return res, err
	}
	if res != nil && res.Applied && !res.DryRun && res.Source != "" {
		v.syncSourceFromDocEngine(res.Source, eng.Document())
		v.invalidate()
	}
	return res, nil
}

// BeginGeometricDrag opens a 60fps ephemeral DragSession against the live docengine.Engine.
func (v *View) BeginGeometricDrag(targetNodeID string) (*docengine.DragSession, error) {
	eng := v.DocEngine()
	if eng == nil {
		return nil, fmt.Errorf("docengine is unavailable for current document")
	}
	return eng.BeginDrag(targetNodeID, eng.Rev())
}

// WellProvenance reads live EvalSnapshot.Provenance from docengine for the given
// plate, well coordinate, and layer. When layer is empty, it returns the most
// salient provenance entry for the well (preferring Pinned && DivergesFrom).
func (v *View) WellProvenance(plateID, well, layer string) (CellProvenance, bool) {
	eng := v.DocEngine()
	if eng == nil {
		return CellProvenance{}, false
	}
	snap := eng.Snapshot()
	if snap == nil || len(snap.Provenance) == 0 {
		return CellProvenance{}, false
	}
	pid := strings.TrimSpace(plateID)
	uw := strings.ToUpper(strings.TrimSpace(well))
	if pid == "" || uw == "" {
		return CellProvenance{}, false
	}
	ul := strings.ToLower(strings.TrimSpace(layer))
	if ul != "" {
		key := pid + ":" + uw + ":" + ul
		prov, ok := snap.Provenance[key]
		return prov, ok
	}
	prefix := pid + ":" + uw + ":"
	var best CellProvenance
	found := false
	score := func(p CellProvenance) int {
		if p.Pinned && p.DivergesFrom {
			return 4
		}
		if p.Pinned {
			return 3
		}
		if p.SourceKind == "override" {
			return 2
		}
		if p.SourceKind == "derived" {
			return 1
		}
		return 0
	}
	for k, p := range snap.Provenance {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		if !found || score(p) > score(best) {
			best = p
			found = true
		}
	}
	return best, found
}

type pinnedWellEntry struct {
	Well       string
	Layer      string
	Provenance CellProvenance
}

func (v *View) platePinnedProvenance(plate *Plate) (pinned map[string]bool, diverging map[string]bool, entries []pinnedWellEntry) {
	pinned = map[string]bool{}
	diverging = map[string]bool{}
	if plate == nil {
		return pinned, diverging, nil
	}
	for _, pw := range plate.PinnedWells {
		if uw := strings.ToUpper(strings.TrimSpace(pw)); uw != "" {
			pinned[uw] = true
		}
	}
	eng := v.DocEngine()
	if eng == nil {
		return pinned, diverging, nil
	}
	snap := eng.Snapshot()
	if snap == nil || len(snap.Provenance) == 0 {
		return pinned, diverging, nil
	}
	prefix := strings.TrimSpace(plate.ID) + ":"
	for k, p := range snap.Provenance {
		if !strings.HasPrefix(k, prefix) || !p.Pinned {
			continue
		}
		rest := strings.TrimPrefix(k, prefix)
		parts := strings.SplitN(rest, ":", 2)
		if len(parts) != 2 {
			continue
		}
		uw := strings.ToUpper(strings.TrimSpace(parts[0]))
		layer := strings.TrimSpace(parts[1])
		pinned[uw] = true
		if p.DivergesFrom {
			diverging[uw] = true
		}
		entries = append(entries, pinnedWellEntry{Well: uw, Layer: layer, Provenance: p})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Well != entries[j].Well {
			return entries[i].Well < entries[j].Well
		}
		return entries[i].Layer < entries[j].Layer
	})
	return pinned, diverging, entries
}

func (v *View) unpinWellsViaDocEngine(plate *Plate, wells []string) error {
	if plate == nil || len(wells) == 0 {
		return nil
	}
	seen := map[string]bool{}
	cmds := make([]docengine.TxCommand, 0, len(wells))
	for _, w := range wells {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" || seen[uw] {
			continue
		}
		seen[uw] = true
		cmds = append(cmds, docengine.UnpinOverrideCmd{
			PlateID: plate.ID,
			Well:    uw,
			Layer:   "",
		})
	}
	if len(cmds) == 0 {
		return nil
	}
	_, err := v.ApplySemanticTx(docengine.TxRequest{
		Author:    "human",
		Mode:      v.docEngineMode(),
		PinPolicy: docengine.PolicySkipPinned,
		Commands:  cmds,
	})
	return err
}

func (v *View) hasPinnedInSelection(plate *Plate, selected []string) bool {
	if plate == nil || len(selected) == 0 {
		return false
	}
	pinnedSet, _, _ := v.platePinnedProvenance(plate)
	for _, w := range selected {
		if pinnedSet[strings.ToUpper(strings.TrimSpace(w))] {
			return true
		}
	}
	return false
}

func (v *View) ensureInteractController() *interact.SessionController {
	if v == nil {
		return SharedInteractController()
	}
	if v.interactCtrl == nil {
		v.interactCtrl = SharedInteractController()
	}
	return v.interactCtrl
}

func (v *View) ensureClusterCountSignal(key string, init interact.ClusterCount) *ui.Signal[interact.ClusterCount] {
	if v.clusterCountSigs == nil {
		v.clusterCountSigs = map[string]*ui.Signal[interact.ClusterCount]{}
	}
	sig := v.clusterCountSigs[key]
	if sig == nil || sig.Peek() != init {
		sig = ui.NewSignal(init)
		v.clusterCountSigs[key] = sig
	}
	return sig
}

func (v *View) isPlateGradientBrushOpen(plateID string) bool {
	if v == nil || v.plateGradientMode == nil {
		return false
	}
	return v.plateGradientMode[plateID]
}

func (v *View) togglePlateGradientBrush(plateID string) {
	if v == nil {
		return
	}
	if v.plateGradientMode == nil {
		v.plateGradientMode = map[string]bool{}
	}
	v.plateGradientMode[plateID] = !v.plateGradientMode[plateID]
	v.invalidate()
}

func (v *View) renderPinnedProvenanceStrip(tok theme.Tokens, plate *Plate, entries []pinnedWellEntry, canEdit bool) {
	if len(entries) == 0 {
		return
	}
	ui.Row().
		Key("pl-prov-strip:"+plate.ID).
		Style(
			style.Width(style.Fill),
			style.Wrap(true),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
			style.Padding(float32(tok.Spacing4), 0),
		).
		Children(func() {
			ui.Text("锁定溯源").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
			for _, ent := range entries {
				ent := ent
				dotColor := tok.Accent
				if ent.Provenance.DivergesFrom {
					dotColor = tok.Warning
				}
				tip := fmt.Sprintf("%s · %s", ent.Well, ent.Provenance.EffectiveVal)
				if ent.Provenance.DivergesFrom && ent.Provenance.RuleValue != "" {
					tip = fmt.Sprintf("%s · 当前 %s（规则 %s）", ent.Well, ent.Provenance.EffectiveVal, ent.Provenance.RuleValue)
				}
				chip := ui.Row().
					Key("pl-prov-chip:"+plate.ID+":"+ent.Well+":"+ent.Layer).
					Style(
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing4)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Fill1),
					).
					Tooltip(tip)
				chip.Children(func() {
					ui.Box().Style(
						style.Width(float32(tok.Spacing4)),
						style.Height(float32(tok.Spacing4)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(dotColor),
						style.NoShrink(true),
					)
					ui.Text(ent.Well).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontFeatures("tnum"),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
					if canEdit {
						btn := ui.ButtonBase().
							Key("pl-prov-unpin:"+plate.ID+":"+ent.Well+":"+ent.Layer).
							Label("取消锁定 " + ent.Well).
							Style(style.Padding(0)).
							OnClick(func() {
								if err := v.unpinWellsViaDocEngine(plate, []string{ent.Well}); err != nil {
									v.PlateSampleError = err.Error()
									v.invalidate()
								}
							})
						btn.Children(func() {
							kit.IconBox(tok, lucide.X(), tok.TextMuted)
						})
					}
				})
			}
		})
}

func (v *View) renderPlateMatrixBrush(tok theme.Tokens, plate *Plate, geom Geometry, pinnedSet, excludedSet map[string]bool, idxMap map[string]int, lblMap map[string]string, dark bool) {
	if !v.isPlateGradientBrushOpen(plate.ID) {
		return
	}
	startDraft := v.ensureWidgetDraft("pl_s:"+plate.ID, "100")
	unitDraft := v.ensureWidgetDraft("pl_u:"+plate.ID, "uM")
	factorDraft := v.ensureWidgetDraft("pl_f:"+plate.ID, "2")
	topVal, err := strconv.ParseFloat(strings.TrimSpace(*startDraft), 64)
	if err != nil || topVal <= 0 {
		topVal = 100
	}
	factor, err := strconv.ParseFloat(strings.TrimSpace(*factorDraft), 64)
	if err != nil || factor <= 1 {
		factor = 2
	}
	unit := strings.TrimSpace(*unitDraft)
	if unit == "" {
		unit = "uM"
	}
	layer := "concentration"
	if v.plateColorBy[plate.ID] == "factor" && strings.TrimSpace(v.plateFactorKey[plate.ID]) != "" {
		layer = strings.TrimSpace(v.plateFactorKey[plate.ID])
	}

	cellSize := float32(tok.Spacing24)
	cellGap := float32(tok.Spacing4)
	if geom.Columns > 12 {
		cellSize = float32(tok.Spacing12) + float32(tok.Spacing4)*0.5
		cellGap = float32(tok.Spacing4) * 0.5
	} else if geom.Columns <= 6 {
		cellSize = float32(tok.Spacing32)
		cellGap = float32(tok.Spacing4)
	}
	gridPad := float32(tok.Spacing8)
	totalW := gridPad*2 + float32(geom.Columns)*cellSize + float32(max(0, geom.Columns-1))*cellGap
	totalH := gridPad*2 + float32(geom.Rows)*cellSize + float32(max(0, geom.Rows-1))*cellGap

	wellGroups := plate.WellGroups()
	var dragSess *docengine.DragSession

	renderBrushCanvas := func() {
		ui.Row().Style(style.Align(style.End), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
			// Row coordinate labels (A..H) aligned to the MatrixBrush grid bottom.
			ui.Column().Style(style.Height(totalH), style.Padding(gridPad, 0), style.Gap(cellGap), style.Align(style.End), style.NoShrink(true)).Children(func() {
				for r := 0; r < geom.Rows; r++ {
					ui.Box().Style(style.Height(cellSize), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text(string(rune('A' + r%26))).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
				}
			})

			ui.Column().Style(style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				// Column coordinate labels (1..12).
				ui.Row().Style(style.Width(totalW), style.Padding(0, gridPad), style.Gap(cellGap), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					for col := 0; col < geom.Columns; col++ {
						ui.Box().Style(style.Width(cellSize), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Text(strconv.Itoa(col+1)).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontFeatures("tnum"),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						})
					}
				})

				// Interactive MatrixBrush with bottom-anchored pixel-aligned group color overlay.
				ui.Box().Style(style.NoShrink(true)).Children(func() {
					interact.MatrixBrush(
						tok.Tokens,
						geom.Rows,
						geom.Columns,
						interact.WithMatrixLabel("梯度拖拽 "+plate.ID),
						interact.WithMatrixMode(interact.BrushModeGradient),
						interact.WithMatrixGradient(topVal, factor, false, unit),
						interact.WithMatrixCellMetrics(cellSize, cellGap),
						interact.WithMatrixPinnedWells(pinnedSet),
						interact.WithMatrixExcludedWells(excludedSet),
						interact.WithMatrixController(v.ensureInteractController()),
						interact.WithMatrixGradientHooks(interact.DragHooks[interact.MatrixGradientIntent]{
							OnBegin: func(_ interact.MatrixGradientIntent) {
								if sess, sErr := v.BeginGeometricDrag("plate:" + plate.ID); sErr == nil {
									dragSess = sess
								}
							},
							OnCancel: func(_ interact.MatrixGradientIntent) {
								if dragSess != nil {
									dragSess.Cancel()
									dragSess = nil
								}
							},
							OnCommit: func(_, final interact.MatrixGradientIntent) {
								if dragSess != nil {
									dragSess.Cancel()
									dragSess = nil
								}
								if len(final.Wells) == 0 {
									return
								}
								opID := fmt.Sprintf("grad-%s-%s", strings.ToLower(final.OriginWell), strings.ToLower(final.EndWell))
								tv := final.TopVal
								if tv <= 0 {
									tv = topVal
								}
								fac := final.Factor
								if fac <= 1 {
									fac = factor
								}
								op := FillOp{
									ID:       opID,
									Kind:     "serial_dilution",
									Layer:    layer,
									Wells:    append([]string(nil), final.Wells...),
									TopVal:   &QuantityVal{Value: tv, Unit: unit},
									Factor:   fac,
									Include0: final.IncludeZero,
								}
								res, txErr := v.ApplySemanticTx(docengine.TxRequest{
									Author:    "human",
									Mode:      v.docEngineMode(),
									PinPolicy: docengine.PolicySkipPinned,
									Commands: []docengine.TxCommand{
										docengine.ApplyPlateFillOpCmd{
											PlateID: plate.ID,
											Op:      op,
										},
									},
								})
								if txErr != nil {
									v.PlateSampleError = txErr.Error()
									v.invalidate()
									return
								}
								v.PlateSampleError = ""
								if res != nil && len(res.SkippedPinned) > 0 {
									v.PlateSampleError = fmt.Sprintf("已保留 %d 个锁定孔位：%s", len(res.SkippedPinned), strings.Join(res.SkippedPinned, ", "))
								}
								if v.plateColorBy == nil {
									v.plateColorBy = map[string]string{}
								}
								if v.plateFactorKey == nil {
									v.plateFactorKey = map[string]string{}
								}
								v.plateColorBy[plate.ID] = "factor"
								v.plateFactorKey[plate.ID] = layer
								v.invalidate()
							},
						}),
					)

					// Pixel-aligned overlay sharing exact group well colors, excluded hatches, and pinned dots.
					ui.Box().
						IgnoreInput(true).
						Style(
							style.Position(style.Absolute),
							style.Left(0),
							style.Bottom(0),
							style.Width(totalW),
							style.Height(totalH),
						).
						Draw(func(p *ui.Painter, rect ui.Rect) {
							step := cellSize + cellGap
							rad := cellSize * 0.42
							for r := 0; r < geom.Rows; r++ {
								for col := 0; col < geom.Columns; col++ {
									wid := fmt.Sprintf("%c%d", rune('A'+r%26), col+1)
									cx := rect.X + gridPad + float32(col)*step + cellSize/2
									cy := rect.Y + gridPad + float32(r)*step + cellSize/2
									if excludedSet[wid] {
										// Mask MatrixBrush's grey excluded circle/slash and render crisp danger ⊘.
										outer := ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}
										p.Fill(outer, tok.Canvas, rad)
										p.Fill(outer, tok.Danger.Alpha(0.10), rad)
										p.Border(outer, tok.Danger, 1.4, rad)
										if rad >= 7.0 {
											ir := rad * 0.56
											p.Border(ui.Rect{X: cx - ir, Y: cy - ir, W: ir * 2, H: ir * 2}, tok.Danger, 1.2, ir)
											d := ir * 0.72
											slash := &ui.Path{}
											slash.MoveTo(cx-d, cy+d)
											slash.LineTo(cx+d, cy-d)
											p.StrokePath(slash, 1.2, tok.Danger)
										} else {
											d := rad * 0.62
											slash := &ui.Path{}
											slash.MoveTo(cx-d, cy+d)
											slash.LineTo(cx+d, cy-d)
											p.StrokePath(slash, 1.3, tok.Danger)
										}
									} else if gid := wellGroups[wid]; gid != "" {
										gc := plateui.GroupColorIndexed(gid, idxMap, dark)
										ring := &ui.Path{}
										ring.Circle(cx, cy, rad)
										p.FillPath(ring, gc.Alpha(0.28))
										p.StrokePath(ring, 1.2, gc.Alpha(0.85))
									}
									if pinnedSet[wid] {
										dot := &ui.Path{}
										dot.Circle(cx+rad*0.65, cy-rad*0.65, 2.2)
										p.FillPath(dot, tok.Accent)
									}
								}
							}
						})
				})
			})
		})
	}

	ui.Column().
		Key("pl-matrix-brush:"+plate.ID).
		Style(
			style.Width(style.Fill),
			style.Gap(float32(tok.Spacing8)),
			style.Padding(float32(tok.Spacing8)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Fill1),
		).
		Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("拖选起始孔 → 终止孔生成梯度稀释").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
				components.Button("完成", components.ButtonGhost).
					Key("pl-matrix-brush-done:" + plate.ID).
					OnClick(func() {
						v.togglePlateGradientBrush(plate.ID)
					})
			})
			if v.MobileCompact || geom.Columns > 12 {
				ui.ScrollView().Style(style.Width(style.Fill)).Children(func() {
					renderBrushCanvas()
				})
			} else {
				renderBrushCanvas()
			}
			// Shared group legend strip matching plateui.View.
			if len(plate.Groups) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, gid := range plate.GroupNames() {
						lbl := firstNonEmpty(lblMap[gid], gid)
						gc := plateui.GroupColorIndexed(gid, idxMap, dark)
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
							ui.Box().Style(
								style.Width(float32(tok.Spacing8)),
								style.Height(float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(gc),
								style.NoShrink(true),
							)
							ui.Text(fmt.Sprintf("%s · %d", lbl, len(plate.Groups[gid]))).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontFeatures("tnum"),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						})
					}
				})
			}
		})
}

func (v *View) renderEditableGroupDotMatrix(tok theme.Tokens, moduleID string, rows []map[string]any, idx int, gid, role string, indN, techR int, dotColor style.Color) {
	if techR <= 0 || strings.EqualFold(strings.TrimSpace(role), "blank") {
		return
	}
	unresolvedN := indN <= 0
	initClusters := indN
	if unresolvedN {
		initClusters = 1
	}
	dotRole := geoRoleForGroup(role)
	if unresolvedN {
		dotRole = geo.DotBlank
	}
	sig := v.ensureClusterCountSignal(
		fmt.Sprintf("gt-cluster:%s:%d:%s", moduleID, idx, gid),
		interact.ClusterCount{Clusters: initClusters, PerCluster: techR},
	)
	var dragSess *docengine.DragSession
	buildRowsPatch := func(c interact.ClusterCount) []map[string]any {
		next := cloneRowsSlice(rows)
		if idx >= 0 && idx < len(next) {
			next[idx]["independent_n"] = c.Clusters
			next[idx]["technical_repeats"] = c.PerCluster
		}
		return next
	}
	renderHandle := func() {
		interact.ClusterHandle(
			tok.Tokens,
			sig,
			interact.WithClusterLabel(fmt.Sprintf("组别 %d 重复结构", idx+1)),
			interact.WithClusterRole(dotRole),
			interact.WithClusterBounds(1, 6, 1, 9),
			interact.WithClusterController(v.ensureInteractController()),
			interact.WithClusterHooks(interact.DragHooks[interact.ClusterCount]{
				OnBegin: func(_ interact.ClusterCount) {
					if v.OnUpdateStepBlock == nil && v.OnUpdateModule == nil && v.Can(PermDocumentEdit) {
						if sess, err := v.BeginGeometricDrag("group:" + gid); err == nil {
							dragSess = sess
						}
					}
				},
				OnPreview: func(cur interact.ClusterCount) {
					if dragSess != nil && idx >= 0 && idx < len(rows) {
						_, _ = dragSess.Preview(docengine.UpdateModuleCmd{
							ModuleID: moduleID,
							Patch:    map[string]any{"rows": buildRowsPatch(cur)},
						})
					}
				},
				OnCancel: func(_ interact.ClusterCount) {
					if dragSess != nil {
						dragSess.Cancel()
						dragSess = nil
					}
				},
				OnCommit: func(_, final interact.ClusterCount) {
					if idx < 0 || idx >= len(rows) {
						if dragSess != nil {
							dragSess.Cancel()
							dragSess = nil
						}
						return
					}
					next := buildRowsPatch(final)
					if dragSess != nil {
						sess := dragSess
						dragSess = nil
						_, _ = sess.Preview(docengine.UpdateModuleCmd{
							ModuleID: moduleID,
							Patch:    map[string]any{"rows": next},
						})
						if res, txErr := sess.Commit("human", v.docEngineMode()); txErr == nil && res != nil && res.Applied && res.Source != "" {
							v.syncSourceFromDocEngine(res.Source, v.DocEngine().Document())
							v.invalidate()
							return
						}
					}
					if v.OnUpdateStepBlock == nil && v.OnUpdateModule == nil && v.Can(PermDocumentEdit) {
						if _, txErr := v.ApplySemanticTx(docengine.TxRequest{
							Author:    "human",
							Mode:      v.docEngineMode(),
							PinPolicy: docengine.PolicySkipPinned,
							Commands: []docengine.TxCommand{
								docengine.UpdateModuleCmd{
									ModuleID: moduleID,
									Patch:    map[string]any{"rows": next},
								},
							},
						}); txErr == nil {
							return
						}
					}
					v.emitAnyModuleEdit(moduleID, map[string]any{"rows": next})
					v.invalidate()
				},
			}),
		)
	}
	if unresolvedN {
		ui.Row().
			Key(fmt.Sprintf("gt-cluster-neutral:%s:%d:%s", moduleID, idx, gid)).
			Style(
				style.Align(style.Center),
				style.MaxWidth(style.Fill),
			).
			Tooltip("未设独立样本 n；拖拽或填写 n 列补充").
			Children(func() {
				renderHandle()
			})
		return
	}
	renderHandle()
}
