package manuscript

import (
	"errors"
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// ErrRevisionConflict is returned by OnPatchModule when a write transaction's
// BaseRevision no longer matches the authoritative backend/document revision.
var ErrRevisionConflict = errors.New("文档版本冲突：底层源文档已更新，已保留当前预览草稿，请刷新后重试")

// ModulePatchCommand describes a patch-only optimistic-concurrency transaction
// targeting specific fields of a single module without replacing whole stale module objects.
type ModulePatchCommand struct {
	DocumentID   string
	ModuleID     string
	BaseRevision uint64
	Patches      map[string]any
}

// State holds the reactive presentation state for manuscript.View(state).
// It consumes read-only asterdoc.Document + asterdoc.SciGraph and never
// writes or duplicates AsterML data.
type State struct {
	DocumentID      string
	Revision        uint64
	Doc             *asterdoc.Document
	Graph           *asterdoc.SciGraph
	Composed        *ManuscriptDoc
	Focus           *FocusController
	Registry        *ProjectionRegistry
	MobileMode       *ui.Signal[string] // "read" | "execute"
	ExecStepIdx      *ui.Signal[int]
	MobileBgExpanded *ui.Signal[bool]
	Checks           map[string]*ui.Signal[bool]
	PlateState      *plateui.InteractionState
	CalcParams      map[string]asterviz.DilutionParams
	CalcRevision    *ui.Signal[int]
	ProjectionPrefs asterviz.UserProjectionPrefs
	CalcDrafts      map[string]map[string]any
	WriteError      *ui.Signal[string]
	IsRunLocked     bool
	OnPatchModule   func(cmd ModulePatchCommand) error
	OnUpdateModule  func(moduleID string, props map[string]any) error
	OnAssignWells   func(plateID string, wells []string, groupID string) error
}

// NewState initializes a manuscript presentation State for a read-only Document + SciGraph.
func NewState(doc *asterdoc.Document, graph *asterdoc.SciGraph) *State {
	if doc != nil && graph == nil {
		graph = asterdoc.BuildSciGraph(doc)
	}
	var docID string
	var rev uint64
	if doc != nil {
		fm, _, _ := asterdoc.ScanFrontmatter(doc.Source)
		docID = strings.TrimSpace(fm.ID)
		rev = 1
	}
	fc := NewFocusController()
	fc.BindSciGraph(doc, graph)
	st := &State{
		DocumentID:   docID,
		Revision:     rev,
		Doc:          doc,
		Graph:        graph,
		Composed:     Compose(doc, graph),
		Focus:        fc,
		Registry:     NewDefaultRegistry(),
		MobileMode:       ui.NewSignal("read"),
		ExecStepIdx:      ui.NewSignal(0),
		MobileBgExpanded: ui.NewSignal(false),
		Checks:           map[string]*ui.Signal[bool]{},
		PlateState:   &plateui.InteractionState{},
		CalcParams:   map[string]asterviz.DilutionParams{},
		CalcRevision: ui.NewSignal(0),
		ProjectionPrefs: asterviz.UserProjectionPrefs{
			PinnedFamily:  map[string]asterviz.VisualFamily{},
			PinnedDensity: map[string]asterviz.DensityLevel{},
		},
		CalcDrafts: map[string]map[string]any{},
		WriteError: ui.NewSignal(""),
	}
	InstallAsterVizBridge(st.Registry, st)
	return st
}

// SetModuleDensity pins a user-chosen 4-tier density for moduleID and triggers re-render.
func (st *State) SetModuleDensity(moduleID string, density asterviz.DensityLevel) {
	if st == nil || !asterviz.IsValidDensity(density) {
		return
	}
	if st.ProjectionPrefs.PinnedDensity == nil {
		st.ProjectionPrefs.PinnedDensity = map[string]asterviz.DensityLevel{}
	}
	if moduleID != "" {
		st.ProjectionPrefs.PinnedDensity[moduleID] = density
	} else {
		st.ProjectionPrefs.DefaultDensity = density
	}
	if st.CalcRevision != nil {
		st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
	}
}

// SetDefaultDensity sets the global fallback density preference on st.
func (st *State) SetDefaultDensity(density asterviz.DensityLevel) {
	if st == nil || !asterviz.IsValidDensity(density) {
		return
	}
	st.ProjectionPrefs.DefaultDensity = density
	if st.CalcRevision != nil {
		st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
	}
}

// CloneProjectionPrefs returns a deep copy of st.ProjectionPrefs for persistence across edits/tabs.
func (st *State) CloneProjectionPrefs() asterviz.UserProjectionPrefs {
	if st == nil {
		return asterviz.UserProjectionPrefs{}
	}
	out := asterviz.UserProjectionPrefs{
		DefaultFamily:  st.ProjectionPrefs.DefaultFamily,
		DefaultDensity: st.ProjectionPrefs.DefaultDensity,
		PinnedFamily:   map[string]asterviz.VisualFamily{},
		PinnedDensity:  map[string]asterviz.DensityLevel{},
	}
	for k, v := range st.ProjectionPrefs.PinnedFamily {
		out.PinnedFamily[k] = v
	}
	for k, v := range st.ProjectionPrefs.PinnedDensity {
		out.PinnedDensity[k] = v
	}
	return out
}

// RestoreProjectionPrefs applies a previously cloned UserProjectionPrefs onto st.
func (st *State) RestoreProjectionPrefs(prefs asterviz.UserProjectionPrefs) {
	if st == nil {
		return
	}
	st.ProjectionPrefs.DefaultFamily = prefs.DefaultFamily
	st.ProjectionPrefs.DefaultDensity = prefs.DefaultDensity
	st.ProjectionPrefs.PinnedFamily = map[string]asterviz.VisualFamily{}
	for k, v := range prefs.PinnedFamily {
		st.ProjectionPrefs.PinnedFamily[k] = v
	}
	st.ProjectionPrefs.PinnedDensity = map[string]asterviz.DensityLevel{}
	for k, v := range prefs.PinnedDensity {
		st.ProjectionPrefs.PinnedDensity[k] = v
	}
}

// SetCalcDraft stores an uncommitted preview draft for moduleID without mutating st.Doc.
func (st *State) SetCalcDraft(moduleID string, props map[string]any) {
	if st == nil || moduleID == "" {
		return
	}
	if st.CalcDrafts == nil {
		st.CalcDrafts = map[string]map[string]any{}
	}
	cp := make(map[string]any, len(props))
	for k, v := range props {
		cp[k] = v
	}
	st.CalcDrafts[moduleID] = cp
	if st.WriteError != nil {
		st.WriteError.Set("")
	}
	if st.CalcRevision != nil {
		st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
	}
}

// CancelCalcDraft discards any pending uncommitted preview draft for moduleID.
func (st *State) CancelCalcDraft(moduleID string) {
	if st == nil || moduleID == "" {
		return
	}
	if st.CalcDrafts != nil {
		delete(st.CalcDrafts, moduleID)
	}
	if st.WriteError != nil {
		st.WriteError.Set("")
	}
	if st.CalcRevision != nil {
		st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
	}
}

// CancelAllDrafts discards all uncommitted preview drafts on st (e.g. on tab/doc switch).
func (st *State) CancelAllDrafts() {
	if st == nil {
		return
	}
	if len(st.CalcDrafts) > 0 {
		st.CalcDrafts = map[string]map[string]any{}
	}
	if st.WriteError != nil {
		st.WriteError.Set("")
	}
}

// ValidateCalcDraft checks pending patch properties against asterdoc scientific rules
// (such as target <= stock and non-negative quantities) before persisting to the backend.
func (st *State) ValidateCalcDraft(moduleID string) error {
	if st == nil || st.Doc == nil || moduleID == "" {
		return nil
	}
	props := st.CalcDrafts[moduleID]
	if len(props) == 0 {
		return nil
	}
	var origData map[string]any
	for _, m := range st.Doc.Modules {
		if m.ID == moduleID {
			origData = m.Data
			break
		}
	}
	merged := make(map[string]any, len(origData)+len(props))
	for k, v := range origData {
		merged[k] = v
	}
	for k, v := range props {
		merged[k] = v
	}
	probeDoc := &asterdoc.Document{
		Modules: []asterdoc.Module{{
			Kind: "calculator",
			ID:   moduleID,
			Data: merged,
		}},
	}
	for _, d := range asterdoc.DiagnoseDocument(probeDoc, nil) {
		if d.Severity == asterdoc.SeverityBlocking {
			return fmt.Errorf("%s: %s", d.Code, d.Summary)
		}
	}
	return nil
}

// CommitCalcDraft commits the pending patch draft for moduleID via st.OnPatchModule
// (falling back to legacy st.OnUpdateModule when OnPatchModule is nil).
// On validation block, revision conflict or error, the draft stays open and the error is surfaced in st.WriteError.
func (st *State) CommitCalcDraft(moduleID string) error {
	if st == nil || moduleID == "" {
		return nil
	}
	if st.IsRunLocked {
		err := fmt.Errorf("当前实验已锁定执行快照（plan_snapshot），禁止写回方案参数")
		if st.WriteError != nil {
			st.WriteError.Set(err.Error())
		}
		return err
	}
	props := st.CalcDrafts[moduleID]
	if len(props) == 0 {
		return nil
	}
	if err := st.ValidateCalcDraft(moduleID); err != nil {
		if st.WriteError != nil {
			st.WriteError.Set(err.Error())
		}
		return err
	}
	patches := clonePatchMap(props)
	if len(patches) == 0 {
		return nil
	}

	prevRev := st.Revision
	if st.OnPatchModule != nil {
		docID := st.DocumentID
		if docID == "" && st.Doc != nil {
			fm, _, _ := asterdoc.ScanFrontmatter(st.Doc.Source)
			docID = strings.TrimSpace(fm.ID)
		}
		cmd := ModulePatchCommand{
			DocumentID:   docID,
			ModuleID:     moduleID,
			BaseRevision: st.Revision,
			Patches:      patches,
		}
		if err := st.OnPatchModule(cmd); err != nil {
			if st.WriteError != nil {
				st.WriteError.Set(err.Error())
			}
			return err
		}
		if st.Revision == prevRev {
			st.Revision++
		}
	} else if st.OnUpdateModule != nil {
		if err := st.OnUpdateModule(moduleID, patches); err != nil {
			if st.WriteError != nil {
				st.WriteError.Set(err.Error())
			}
			return err
		}
		st.Revision++
	}

	delete(st.CalcDrafts, moduleID)
	if st.WriteError != nil {
		st.WriteError.Set("")
	}
	if st.CalcRevision != nil {
		st.CalcRevision.Set(st.CalcRevision.Peek() + 1)
	}
	return nil
}

func clonePatchMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		// Patch-only guard: never replace module identity/type/schema fields.
		if k == "id" || k == "kind" || k == "schema" {
			continue
		}
		out[k] = clonePatchValue(v)
	}
	return out
}

func clonePatchValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		cp := make(map[string]any, len(tv))
		for k, val := range tv {
			cp[k] = clonePatchValue(val)
		}
		return cp
	case []any:
		cp := make([]any, len(tv))
		for i, item := range tv {
			cp[i] = clonePatchValue(item)
		}
		return cp
	default:
		return v
	}
}

func (st *State) checkSignal(key string, initial bool) *ui.Signal[bool] {
	if st.Checks == nil {
		st.Checks = map[string]*ui.Signal[bool]{}
	}
	if sig, ok := st.Checks[key]; ok {
		return sig
	}
	sig := ui.NewSignal(initial)
	st.Checks[key] = sig
	return sig
}

// View renders the Scientific Manuscript Presentation Layer using MyGo 1.0 + AsterUI Signals.
func View(st *State) {
	if st == nil {
		return
	}
	if st.Composed == nil && st.Doc != nil {
		st.Composed = Compose(st.Doc, st.Graph)
	}
	if st.Focus == nil {
		st.Focus = NewFocusController()
	}
	if len(st.Focus.Edges) == 0 && (st.Doc != nil || st.Graph != nil) {
		st.Focus.BindSciGraph(st.Doc, st.Graph)
	}
	if st.CalcParams == nil {
		st.CalcParams = map[string]asterviz.DilutionParams{}
	}
	if st.CalcRevision == nil {
		st.CalcRevision = ui.NewSignal(0)
	}
	if st.WriteError == nil {
		st.WriteError = ui.NewSignal("")
	}
	if st.CalcDrafts == nil {
		st.CalcDrafts = map[string]map[string]any{}
	}
	if st.Registry == nil {
		st.Registry = NewDefaultRegistry()
		InstallAsterVizBridge(st.Registry, st)
	}
	if st.MobileMode == nil {
		st.MobileMode = ui.NewSignal("read")
	}
	if st.ExecStepIdx == nil {
		st.ExecStepIdx = ui.NewSignal(0)
	}
	if st.PlateState == nil {
		st.PlateState = &plateui.InteractionState{}
	}

	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	dark := c.Theme() != nil && c.Theme().Dark
	winSize := c.Size()

	doc := st.Composed
	if doc == nil {
		return
	}

	ui.Box().Key("ms-root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Canvas),
	).Children(func() {
		// Main scrolling manuscript canvas (scroll position preserved across Operate open/close)
		scroll := ui.ScrollView().Key("ms-scroll").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
		)
		scroll.OnScroll(func(ev ui.ScrollEvent) bool {
			st.Focus.ScrollOffset.Set(st.Focus.ScrollOffset.Peek() + ev.DY)
			return false
		})
		scroll.Children(func() {
			ui.Dynamic(func() {
				if st.CalcRevision != nil {
					_ = st.CalcRevision.Get()
				}
				vw := winSize.Get().Width
				lctx := NewLayoutContext(tok, dark, vw)
				pctx := ProjectionContext{
					Layout:        lctx,
					Doc:           doc,
					Focus:         st.Focus,
					PlateState:    st.PlateState,
					OnAssignWells: st.OnAssignWells,
					OnSetDensity:  st.SetModuleDensity,
					IsRunLocked:   st.IsRunLocked,
					WriteError:    st.WriteError,
				}

				if lctx.Mobile && st.MobileMode.Get() == "execute" {
					renderMobileExecutionView(pctx, st, doc)
					return
				}

				maxW := float32(tok.Spacing48) * 20 // 960px
				if doc.AlignAxis == AxisNone {
					maxW = float32(tok.Spacing48) * 16 // 768px comfortable linear measure
				}

				outerPad := float32(tok.Spacing16)
				if lctx.Mobile {
					outerPad = float32(tok.Spacing8)
				}

				ui.Row().Style(
					style.Width(style.Fill),
					style.Justify(style.Center),
					style.Padding(outerPad),
				).Children(func() {
					var paper ui.Element
					if lctx.Mobile {
						paper = ui.Column().Key("ms-paper").Style(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing16), float32(tok.Spacing12)),
							style.Background(tok.Surface),
							style.Radius(float32(tok.PanelRadius)),
							style.Gap(float32(tok.Spacing16)),
						)
					} else {
						paper = ui.Column().Key("ms-paper").Style(
							style.Width(style.Fill),
							style.MaxWidth(maxW),
							style.Padding(float32(tok.Spacing24), float32(tok.Spacing32)),
							style.Background(tok.Surface),
							style.Radius(float32(tok.PanelRadius)),
							style.Gap(float32(tok.Spacing24)),
						)
					}
					paper.Children(func() {
						renderEditorialHeader(lctx, doc)
						if st.WriteError != nil {
							ui.Dynamic(func() {
								errMsg := st.WriteError.Get()
								if errMsg == "" || st.Focus.OperateModule.Get() != "" {
									return
								}
								ui.Row().Style(
									style.Width(style.Fill),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.Danger.Alpha(0.12)),
									style.BorderWidth(1),
									style.BorderColor(tok.Danger),
								).Children(func() {
									ui.Text(errMsg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.Grow(1), style.MinWidth(0))
								})
							})
						}
						for _, band := range doc.Bands {
							switch band.Kind {
							case BandDesignIndex:
								renderDesignIndexBand(lctx, doc, st.Focus)
							case BandStep, BandParallelBranch, BandLinearProse:
								if band.Step != nil {
									renderStepBand(pctx, st, *band.Step)
								}
							case BandAlignedResults:
								renderAlignedResultsBand(pctx, doc)
							}
						}
						if strings.TrimSpace(doc.Conclusion) != "" {
							RenderMarginNote(tok, doc.Conclusion, false)
						}
					})
				})
			})
		})

		// Floating polymorphic ContextLens (zero-reflow: absolute positioned, hides when unfocused)
		ui.Dynamic(func() {
			vw := winSize.Get().Width
			lctx := NewLayoutContext(tok, dark, vw)
			RenderContextLens(lctx, doc, st.Focus)
		})

		// Controlled Operate overlay/drawer preserving main reading scroll position
		ui.Dynamic(func() {
			opID := st.Focus.OperateModule.Get()
			if opID == "" {
				return
			}
			vw := winSize.Get().Width
			lctx := NewLayoutContext(tok, dark, vw)
			pctx := ProjectionContext{
				Layout:        lctx,
				Doc:           doc,
				Focus:         st.Focus,
				PlateState:    st.PlateState,
				OnAssignWells: st.OnAssignWells,
				OnSetDensity:  st.SetModuleDensity,
				IsRunLocked:   st.IsRunLocked,
				WriteError:    st.WriteError,
			}
			renderOperateOverlay(pctx, st, doc, opID)
		})
	})
}

func renderEditorialHeader(ctx LayoutContext, doc *ManuscriptDoc) {
	tok := ctx.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		if doc.Eyebrow != "" {
			ui.Text(doc.Eyebrow).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		ui.Text(doc.Title).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		if doc.Subtitle != "" {
			ui.Text(doc.Subtitle).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
		}
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
}

func renderDesignIndexBand(ctx LayoutContext, doc *ManuscriptDoc, fc *FocusController) {
	tok := ctx.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(doc.AlignLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			ui.Show(func() bool { return fc.Focus.Get() != "" }, func() {
				clr := ui.ButtonBase().Key("ms-clr-focus").Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("清除聚焦")
				clr.Children(func() {
					ui.Text("清除聚焦").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
				})
				clr.OnClick(func() {
					fc.ClearFocus()
				})
			})
		})

		items := make([]func(), 0, len(doc.AxisItems))
		for _, item := range doc.AxisItems {
			item := item
			items = append(items, func() {
				baseCol := plateui.GroupColorIndexed(item.ID, doc.AxisIndex, ctx.Dark)
				btn := ui.ButtonBase().Key("ms-idx:"+item.ID).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), 0),
				).Label(item.Label)
				btn.Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(func() style.Color {
							if fc.IsDimmed(item.ID) {
								return baseCol.Alpha(0.28)
							}
							return baseCol
						}))
						ui.Text(item.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(func() style.Color {
							if fc.IsDimmed(item.ID) {
								return tok.TextMuted.Alpha(0.45)
							}
							return tok.Text
						}))
						if item.Sublabel != "" {
							ui.Text(item.Sublabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(func() style.Color {
								if fc.IsDimmed(item.ID) {
									return tok.TextMuted.Alpha(0.35)
								}
								return tok.TextMuted
							}))
						}
					})
				})
				btn.OnClick(func() {
					fc.ToggleFocus(item.ID)
				})
			})
		}
		RenderSeries(ctx, items)

		if len(doc.FactorCols) > 0 && !ctx.Mobile {
			renderFactorMatrixStrip(ctx, doc, fc)
		}

		if doc.DesignFootnote != "" {
			ui.Text(doc.DesignFootnote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})
}

func renderFactorMatrixStrip(ctx LayoutContext, doc *ManuscriptDoc, fc *FocusController) {
	tok := ctx.Tokens
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), 0),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
			ui.Text("实验因素矩阵").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(2), style.MinWidth(0))
			for _, fCol := range doc.FactorCols {
				ui.Text(fCol).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			}
			ui.Text("独立 n").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		for _, item := range doc.AxisItems {
			item := item
			baseCol := plateui.GroupColorIndexed(item.ID, doc.AxisIndex, ctx.Dark)
			rowBtn := ui.ButtonBase().Key("ms-fmat:"+item.ID).Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), 0),
			).Label(item.Label)
			rowBtn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Grow(2), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing4)), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(func() style.Color {
							if fc.IsDimmed(item.ID) {
								return baseCol.Alpha(0.28)
							}
							return baseCol
						}))
						ui.Text(item.Label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(func() style.Color {
							if fc.IsDimmed(item.ID) {
								return tok.TextMuted.Alpha(0.45)
							}
							return tok.Text
						}))
					})
					for _, fCol := range doc.FactorCols {
						val := "−"
						if item.Factors != nil && strings.TrimSpace(item.Factors[fCol]) != "" {
							val = item.Factors[fCol]
						}
						valCol := tok.TextMuted
						if val != "−" && val != "-" {
							valCol = tok.Text
						}
						ui.Text(val).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(valCol), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
					}
					nTxt := "n 待确认"
					if item.PlannedN > 0 {
						nTxt = fmt.Sprintf("n = %d", item.PlannedN)
						if item.TechRepeats > 0 {
							nTxt += fmt.Sprintf(" (×%d)", item.TechRepeats)
						}
					}
					ui.Text(nTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
				})
			})
			rowBtn.OnClick(func() {
				fc.ToggleFocus(item.ID)
			})
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
	})
}

func renderStepBand(ctx ProjectionContext, st *State, step ComposedStep) {
	tok := ctx.Layout.Tokens
	renderNarrative := func() {
		if step.Number != "" || step.Title != "" {
			// Large light-gray step numeral + title (rhythm without full-width divider lines)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				if step.Number != "" {
					ui.Text(step.Number).Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.NoShrink(true),
					)
				}
				if step.Title != "" || step.Subtitle != "" {
					ui.Column().Style(style.MinWidth(0)).Children(func() {
						if step.Title != "" {
							ui.Text(step.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						}
						if step.Subtitle != "" {
							ui.Text(step.Subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					})
				}
			})
		}

		for _, chk := range step.Checks {
			chk := chk
			sig := st.checkSignal(chk.Key, chk.Checked)
			btn := ui.ButtonBase().Key("ms-chk:"+chk.Key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0)).Label(chk.Text)
			btn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.DynamicOn(sig.Get, func(checked bool) {
						stGlyph := geo.StatusPlanned
						if checked {
							stGlyph = geo.StatusDone
						}
						geo.StatusGlyph(tok.Tokens, stGlyph, geo.WithStatusSize(13), geo.WithStatusLabel(chk.Text))
					})
					ui.Text(chk.Text).Style(style.FontSize(float32(tok.TextData)), style.TextColor(func() style.Color {
						if sig.Get() {
							return tok.TextMuted
						}
						return tok.Text
					}), style.Grow(1), style.MinWidth(0))
				})
			})
			btn.OnClick(func() {
				sig.Set(!sig.Peek())
			})
		}

		for _, para := range step.Paragraphs {
			renderInlineParagraph(ctx.Layout, para)
		}

		if step.PrimaryObject != nil && len(step.MarginNotes) > 0 {
			for _, mn := range step.MarginNotes {
				RenderMarginNote(tok, mn.Text, mn.IsWarn)
			}
		}
	}

	if step.PrimaryObject != nil {
		primaryMode, branchModes := resolveStepModuleModes(step, st.ProjectionPrefs, ctx.Layout.Mobile)
		RenderAside(ctx.Layout, renderNarrative, func() {
			st.Registry.Render(ctx, *step.PrimaryObject, primaryMode)
			for i, branch := range step.ParallelObjects {
				st.Registry.Render(ctx, branch, branchModes[i])
			}
		})
		return
	}

	hasMargin := len(step.MarginNotes) > 0
	RenderMargin(ctx.Layout, hasMargin, renderNarrative, func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, mn := range step.MarginNotes {
				RenderMarginNote(tok, mn.Text, mn.IsWarn)
			}
		})
	})
}

func renderInlineParagraph(ctx LayoutContext, segs []InlineSegment) {
	tok := ctx.Tokens
	if len(segs) == 1 && (segs[0].Kind == "" || segs[0].Kind == "plain") {
		ui.Text(segs[0].Text).Style(
			style.Width(style.Fill),
			style.FontSize(float32(tok.TextProse)),
			style.TextColor(tok.Text),
		)
		return
	}
	RenderInline(ctx, func() {
		for _, s := range segs {
			switch s.Kind {
			case "", "plain":
				ui.Text(s.Text).Style(
					style.FontSize(float32(tok.TextProse)),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
				)
			case "bold":
				ui.Text(s.Text).Style(
					style.FontSize(float32(tok.TextProse)),
					style.FontWeight(style.Bold),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
				)
			case "italic":
				ui.Text(s.Text).Style(
					style.FontSize(float32(tok.TextProse)),
					style.Italic(true),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
				)
			case "code":
				ui.Text(s.Text).Style(
					style.FontSize(float32(tok.TextData)),
					style.TextColor(tok.Text),
					style.Background(tok.CodeBg),
					style.Padding(0, float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
				)
			case "editable":
				ui.Column().Style(style.Align(style.Center)).Children(func() {
					ui.Text(s.Text).Style(style.FontSize(float32(tok.TextProse)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.55)))
				})
			case "calc":
				ui.Text(s.Text).Style(style.FontSize(float32(tok.TextProse)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			case "timer":
				ui.Text(s.Text).Style(style.FontSize(float32(tok.TextProse)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
			case "sample_ref", "well_ref":
				ui.Text(s.Text).Style(style.FontSize(float32(tok.TextProse)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			}
		}
	})
}

func renderAlignedResultsBand(ctx ProjectionContext, doc *ManuscriptDoc) {
	tok := ctx.Layout.Tokens
	fc := stFocus(ctx)
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(doc.AlignedTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Spacer()
			ui.Show(func() bool { return fc != nil && fc.Focus.Get() != "" }, func() {
				clr := ui.ButtonBase().Key("ms-clr-res").Style(style.Padding(0, float32(tok.Spacing8))).Label("清除聚焦")
				clr.Children(func() {
					ui.Text("清除聚焦").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
				})
				clr.OnClick(func() {
					fc.ClearFocus()
				})
			})
		})

		if !ctx.Layout.Mobile {
			hdrItems := make([]func(), 0, len(doc.AxisItems))
			for _, item := range doc.AxisItems {
				item := item
				hdrItems = append(hdrItems, func() {
					baseCol := plateui.GroupColorIndexed(item.ID, doc.AxisIndex, ctx.Layout.Dark)
					btn := ui.ButtonBase().Key("ms-ax:"+item.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0)).Label(item.Label)
					btn.Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing4)/2), style.Background(func() style.Color {
								if fc != nil && fc.IsDimmed(item.ID) {
									return baseCol.Alpha(0.25)
								}
								return baseCol
							}))
							ui.Text(item.Label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(func() style.Color {
								if fc != nil && fc.IsDimmed(item.ID) {
									return tok.TextMuted.Alpha(0.45)
								}
								return tok.Text
							}))
						})
					})
					btn.OnClick(func() {
						if fc != nil {
							fc.ToggleFocus(item.ID)
						}
					})
				})
			}
			RenderSeries(ctx.Layout, hdrItems)
		}

		for _, panel := range doc.AlignedPanels {
			panel := panel
			RenderFigure(ctx.Layout, panel.Label, panel.Caption, func() {
				cellItems := make([]func(), 0, len(panel.Cells))
				for _, cell := range panel.Cells {
					cell := cell
					cellItems = append(cellItems, func() {
						renderAlignedCell(ctx, doc, panel, cell)
					})
				}
				if panel.Kind == "bar_quant" && !ctx.Layout.Mobile && panel.DataMax > 0 {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
						renderQuantYAxis(tok, panel.DataMax, panel.Unit)
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							RenderSeries(ctx.Layout, cellItems)
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
						})
					})
				} else {
					RenderSeries(ctx.Layout, cellItems)
				}
			})
		}
	})
}

func renderQuantYAxis(tok theme.Tokens, dataMax float64, unit string) {
	maxStr := fmt.Sprintf("%.2f", dataMax)
	midStr := fmt.Sprintf("%.2f", dataMax/2.0)
	if unit != "" {
		maxStr += " " + unit
	}
	ui.Column().Style(
		style.Height(float32(tok.Spacing48)*2+float32(tok.Spacing24)),
		style.Justify(style.SpaceBetween),
		style.Align(style.End),
		style.Padding(0, float32(tok.Spacing4), 0, 0),
		style.NoShrink(true),
	).Children(func() {
		ui.Text(maxStr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		ui.Text(midStr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		ui.Text("0").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
	})
}

func renderAlignedCell(ctx ProjectionContext, doc *ManuscriptDoc, panel AlignedPanel, cell AlignedCell) {
	tok := ctx.Layout.Tokens
	fc := stFocus(ctx)
	baseCol := plateui.GroupColorIndexed(cell.AxisID, doc.AxisIndex, ctx.Layout.Dark)
	isDim := func() bool {
		return fc != nil && fc.IsDimmed(cell.AxisID)
	}
	cellCol := func() style.Color {
		if isDim() {
			return baseCol.Alpha(0.22)
		}
		return baseCol
	}

	switch panel.Kind {
	case "bar_quant":
		if cell.Missing || cell.Excluded {
			markerTxt := "缺失"
			if cell.Excluded {
				markerTxt = "已排除"
			}
			ui.Column().Style(
				style.Width(style.Fill),
				style.Height(float32(tok.Spacing48)*2+float32(tok.Spacing24)),
				style.Justify(style.End),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Text(markerTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning), style.FontWeight(style.Bold))
				ui.Box().Style(
					style.Width(float32(tok.Spacing48)),
					style.Height(float32(tok.Spacing16)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Canvas),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderStrong),
				)
			})
			break
		}
		barH := float32(tok.Spacing48)*2*float32(cell.Value) + float32(tok.Spacing8)
		if barH > float32(tok.Spacing48)*2 {
			barH = float32(tok.Spacing48) * 2
		}
		barBtn := ui.ButtonBase().Key("ms-bar:"+panel.ID+":"+cell.AxisID).Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing48)*2+float32(tok.Spacing24)),
		).Label(cell.ValueText)
		barBtn.Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Justify(style.End),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Text(cell.ValueText).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(func() style.Color {
					if isDim() {
						return tok.TextMuted.Alpha(0.45)
					}
					return tok.Text
				}), style.FontFeatures("tnum"))
				if len(cell.ReplicateValues) > 1 {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						for range cell.ReplicateValues {
							ui.Box().Style(style.Width(float32(tok.Spacing4)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(cellCol))
						}
					})
				}
				ui.Box().Style(style.Width(float32(tok.Spacing48)), style.Height(barH), style.Radius(float32(tok.ControlRadius)), style.Background(cellCol))
			})
		})
		barBtn.OnClick(func() {
			if fc != nil {
				fc.ToggleFocus(cell.AxisID)
			}
		})

	case "image_series":
		h := float32(tok.Spacing48) + float32(tok.Spacing24)
		if cell.Aspect == "wide" {
			h = float32(tok.Spacing48)
		} else if cell.Aspect == "tall" {
			h = float32(tok.Spacing48)*2 - float32(tok.Spacing12)
		}
		ui.Column().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2+float32(tok.Spacing16)), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Height(h),
				style.Padding(float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Justify(style.End),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				if cell.BandWeight > 0 {
					ui.Box().Style(style.Width(float32(tok.Spacing16)*float32(cell.BandWeight)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(func() style.Color {
						if isDim() {
							return tok.TextMuted.Alpha(0.25)
						}
						return tok.Text
					}))
					ui.Box().Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.TextMuted.Alpha(0.55)))
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
						for i := 0; i < 4; i++ {
							bCol := tok.BorderSubtle
							if i < cell.LiveN {
								bCol = tok.Success.Alpha(0.75)
							}
							if isDim() {
								bCol = bCol.Alpha(0.25)
							}
							ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing8)+float32(i)*float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bCol))
						}
						for i := 0; i < 4; i++ {
							bCol := tok.BorderSubtle
							if i < cell.DeadN {
								bCol = tok.Danger.Alpha(0.75)
							}
							if isDim() {
								bCol = bCol.Alpha(0.25)
							}
							ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing8)+float32(i)*float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bCol))
						}
					})
				}
			})
		})
		if cell.SubText != "" {
			ui.Text(cell.SubText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		}
		if cell.SourceLabel != "" {
			ui.Text(cell.SourceLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted.Alpha(0.75)))
		}

	case "plate_glyphs":
		switch panel.Topology {
		case "dish":
			ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
				cnt := len(cell.WellIDs)
				if cnt < 1 {
					cnt = 1
				}
				for i := 0; i < cnt && i < 6; i++ {
					ui.Box().Style(
						style.Width(float32(tok.Spacing12)),
						style.Height(float32(tok.Spacing12)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(cellCol),
					)
				}
			})
		case "rack_1d":
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(
					style.Width(style.Fill),
					style.Height(float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(cellCol),
				)
			})
		default:
			rows := panel.PlateRows
			if rows < cell.PlateRow+1 {
				rows = cell.PlateRow + 1
			}
			if rows < 4 {
				rows = 4
			}
			if rows > 8 {
				rows = 8
			}
			cols := 6
			if cell.PlateCol1+1 > cols {
				cols = cell.PlateCol1 + 1
			}
			if cols > 12 {
				cols = 12
			}
			ui.Column().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing24)), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
				for r := 0; r < rows; r++ {
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
						for c := 0; c < cols; c++ {
							col := tok.BorderSubtle
							if r == cell.PlateRow && c >= cell.PlateCol0 && c <= cell.PlateCol1 {
								col = cellCol()
							}
							ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(col))
						}
					})
				}
			})
		}
		if cell.SubText != "" {
			ui.Text(cell.SubText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		}
	}

	if ctx.Layout.Mobile {
		ui.Text(doc.AxisLabels[cell.AxisID]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	}
}

func renderMobileExecutionView(ctx ProjectionContext, st *State, doc *ManuscriptDoc) {
	tok := ctx.Layout.Tokens
	if len(doc.Steps) == 0 {
		return
	}
	idx := st.ExecStepIdx.Get()
	if idx < 0 || idx >= len(doc.Steps) {
		idx = 0
	}
	step := doc.Steps[idx]

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing16)),
		style.Background(tok.Surface),
		style.Radius(float32(tok.PanelRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing16)),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(fmt.Sprintf("%s / %s", step.Number, doc.Title)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			ui.Text(step.Title).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				for i := range doc.Steps {
					barCol := tok.BorderSubtle
					if i <= idx {
						barCol = tok.Accent
					}
					ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(barCol))
				}
			})
		})

		// Safety redline MarginNotes (IsWarn) are ALWAYS visible above collapsible background prose on mobile.
		for _, mn := range step.MarginNotes {
			if mn.IsWarn {
				RenderMarginNote(tok, mn.Text, true)
			}
		}

		if step.PrimaryObject != nil {
			primaryMode, branchModes := resolveStepModuleModes(step, st.ProjectionPrefs, true)
			st.Registry.Render(ctx, *step.PrimaryObject, primaryMode)
			for i, branch := range step.ParallelObjects {
				st.Registry.Render(ctx, branch, branchModes[i])
			}
		}

		for _, chk := range step.Checks {
			chk := chk
			sig := st.checkSignal(chk.Key, chk.Checked)
			btn := ui.ButtonBase().Key("ms-echk:"+chk.Key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0)).Label(chk.Text)
			btn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.DynamicOn(sig.Get, func(checked bool) {
						stGlyph := geo.StatusPlanned
						if checked {
							stGlyph = geo.StatusDone
						}
						geo.StatusGlyph(tok.Tokens, stGlyph, geo.WithStatusSize(14), geo.WithStatusLabel(chk.Text))
					})
					ui.Text(chk.Text).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				})
			})
			btn.OnClick(func() {
				sig.Set(!sig.Peek())
			})
		}

		// Non-critical background prose & informational notes collapse cleanly to keep mobile step-first.
		hasBgNotes := len(step.Paragraphs) > 0
		if !hasBgNotes {
			for _, mn := range step.MarginNotes {
				if !mn.IsWarn {
					hasBgNotes = true
					break
				}
			}
		}
		if hasBgNotes {
			bgToggle := ui.ButtonBase().Key("ms-mbg:"+step.ID).Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
			).Label("背景说明")
			bgToggle.Children(func() {
				ui.Text(func() string {
					if st.MobileBgExpanded != nil && st.MobileBgExpanded.Get() {
						return "收起背景说明"
					}
					return "展开背景说明"
				}).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			bgToggle.OnClick(func() {
				if st.MobileBgExpanded != nil {
					st.MobileBgExpanded.Set(!st.MobileBgExpanded.Peek())
				}
			})
			ui.Show(func() bool { return st.MobileBgExpanded != nil && st.MobileBgExpanded.Get() }, func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, p := range step.Paragraphs {
						renderInlineParagraph(ctx.Layout, p)
					}
					for _, mn := range step.MarginNotes {
						if !mn.IsWarn {
							RenderMarginNote(tok, mn.Text, false)
						}
					}
				})
			})
		}

		nextLabel := "下一步骤"
		if idx == len(doc.Steps)-1 {
			nextLabel = "返回第 1 步"
		}
		cta := ui.ButtonBase().Key("ms-next").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Accent),
		).Label(nextLabel)
		cta.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
				ui.Text(nextLabel).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText))
			})
		})
		cta.OnClick(func() {
			st.ExecStepIdx.Set((idx + 1) % len(doc.Steps))
		})
	})
}

func renderOperateOverlay(ctx ProjectionContext, st *State, doc *ManuscriptDoc, moduleID string) {
	tok := ctx.Layout.Tokens
	var target *ModuleRef
	for i := range doc.Steps {
		if doc.Steps[i].PrimaryObject != nil && doc.Steps[i].PrimaryObject.ID == moduleID {
			target = doc.Steps[i].PrimaryObject
			break
		}
		for j := range doc.Steps[i].ParallelObjects {
			if doc.Steps[i].ParallelObjects[j].ID == moduleID {
				target = &doc.Steps[i].ParallelObjects[j]
				break
			}
		}
	}
	if target == nil {
		return
	}

	ui.Overlay(func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			st.CancelCalcDraft(moduleID)
			ctx.Focus.CloseOperate()
		})
		ui.Box().Key("ms-op-backdrop").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(tok.Scrim),
			style.Justify(style.Center),
			style.Align(style.Center),
			style.Padding(float32(tok.Spacing24)),
		).Children(func() {
				drawerPad := float32(tok.Spacing24)
				if ctx.Layout.Mobile {
					drawerPad = float32(tok.Spacing12)
				}
				ui.Column().Key("ms-op-drawer").Style(
					style.Width(style.Fill),
					style.MaxWidth(float32(tok.Spacing48)*16),
					style.MaxHeight(float32(tok.Spacing48)*16),
					style.Padding(drawerPad),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderStrong),
					style.Radius(float32(tok.DialogRadius)),
					style.Gap(float32(tok.Spacing12)),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Text("参数与操作 · "+target.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						ui.Spacer()
						cls := ui.ButtonBase().Key("ms-op-close").Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Elevated),
						).Label("完成")
						cls.Children(func() {
							ui.Text("完成").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						})
						cls.OnClick(func() {
							st.CancelCalcDraft(moduleID)
							ctx.Focus.CloseOperate()
						})
					})

					if st.WriteError != nil {
						ui.DynamicOn(st.WriteError.Get, func(errMsg string) {
							if errMsg == "" {
								return
							}
							ui.Row().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.Danger.Alpha(0.12)),
								style.BorderWidth(1),
								style.BorderColor(tok.Danger),
							).Children(func() {
								ui.Text(errMsg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger), style.Grow(1), style.MinWidth(0))
							})
						})
					}

					ui.ScrollView().Key("ms-op-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
						reg := st.Registry
						if reg == nil {
							reg = NewDefaultRegistry()
							InstallAsterVizBridge(reg, st)
						}
						reg.Render(ctx, *target, ModeOperate)
					})
				})
		})
	})
}

func stFocus(ctx ProjectionContext) *FocusController {
	return ctx.Focus
}

const maxSimultaneousBodyHeavy = 1

func isHeavyProjectionKind(kind string) bool {
	switch kind {
	case "plate", "calculator", "data_table", "figure", "group_table", "sample":
		return true
	default:
		return false
	}
}

// resolveStepModuleModes enforces the multi-module visual budget per step:
// at most maxSimultaneousBodyHeavy unpinned heavy modules render in ModeBody;
// secondary heavy modules gracefully degrade to ModeCompact (first overflow) or
// ModeMicro (subsequent overflows) unless explicitly pinned in UserProjectionPrefs.
func resolveStepModuleModes(step ComposedStep, prefs asterviz.UserProjectionPrefs, mobile bool) (ProjectionMode, []ProjectionMode) {
	heavyBodyUsed := 0
	demotedHeavy := 0

	pick := func(mod ModuleRef) ProjectionMode {
		heavy := isHeavyProjectionKind(mod.Kind)
		if mod.ID != "" && prefs.PinnedDensity != nil {
			if pinned, ok := prefs.PinnedDensity[mod.ID]; ok && asterviz.IsValidDensity(pinned) {
				switch pinned {
				case asterviz.DensityMicro:
					return ModeMicro
				case asterviz.DensityCompact:
					return ModeCompact
				case asterviz.DensityBody, asterviz.DensityOperate:
					if heavy {
						heavyBodyUsed++
					}
					return ModeBody
				}
			}
		}
		if !heavy {
			return ModeBody
		}
		if heavyBodyUsed < maxSimultaneousBodyHeavy {
			heavyBodyUsed++
			return ModeBody
		}
		demotedHeavy++
		if mobile || demotedHeavy > 1 {
			return ModeMicro
		}
		return ModeCompact
	}

	var primaryMode ProjectionMode
	if step.PrimaryObject != nil {
		primaryMode = pick(*step.PrimaryObject)
	}
	branchModes := make([]ProjectionMode, len(step.ParallelObjects))
	for i, branch := range step.ParallelObjects {
		branchModes[i] = pick(branch)
	}
	return primaryMode, branchModes
}
