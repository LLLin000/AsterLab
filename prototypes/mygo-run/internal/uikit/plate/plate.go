package plate

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/LLLin000/AsterCore/vizui"
)

type WellState struct {
	Group     string
	SampleID  string
	Replicate int
	Timepoint string
	Role      string
	Factors   map[string]string
	Ambiguous bool
}

// TouchMode selects how touch/pointer interaction behaves inside the mobile plate sheet.
type TouchMode uint8

const (
	TouchModeTap    TouchMode = iota // 点选
	TouchModeBrush                   // 涂抹框选
	TouchModeRowCol                  // 按行·按列快选
)

// InteractionState persists pointer drag-marquee and hover state across frames
// for interactive inline, overlay, and tool plates.
type InteractionState struct {
	pointerDown     bool
	pointerStart    ui.Point
	dragStart       ui.Point
	dragLast        ui.Point
	dragging        bool
	additive        bool
	suppressClick   bool
	baseSelected    []string
	hoverWell       string
	stickyHoverWell string

	TouchMode       TouchMode
	TouchModeSig    *ui.Signal[TouchMode]
	RowColAxis      string // ""|"row"|"col"
	MobileSheetOpen bool
	ZoomState       *ui.Signal[mobile.Zoom]
	MobileSheetSig  *ui.Signal[bool]
	brushDragDummy  *ui.Signal[ui.Point]

	panDown     bool
	panDragging bool
	panStart    ui.Point
	panLast     ui.Point
	panMaxX     float32
	panMaxY     float32
	panVpW      float32
	panVpH      float32

	// Sprint 2 geometric toolbar & mobile cell-room dosing checklist state
	OuterRingPBS        bool
	DilutionFactor      float64
	DilutionPopoverOpen bool
	DilutionPopoverSig  *ui.Signal[bool]
	DilutionCustomDraft string
	DilutionCustomSig   *ui.Signal[string]
	DosingChecklist     DosingChecklistState
	DosingModeSig       *ui.Signal[bool]
	DosingRev           *ui.Signal[int]

	// XC-2026-005 / G-005F-4 pointer sovereignty & OOB release safety
	Arbiter       *vizui.GestureArbiter
	dragBlockID   string
	dragRestoreFn func()

	// D-005F-2 neutral confirmation guard for shrinking occupied plates
	PendingShrink    *ShrinkConfirmState
	PendingShrinkSig *ui.Signal[*ShrinkConfirmState]
}

// ShrinkConfirmState holds a pending neutral confirmation prompt when shrinking a plate
// format (e.g. 96 → 24) would prune occupied, sample, pinned, excluded, or recorded-data wells.
type ShrinkConfirmState struct {
	TargetFormat  int
	TargetRows    int
	TargetCols    int
	Summary       string // e.g. "E1–H12 共 24 孔已有分组/读数"
	AffectedCount int
	OnConfirm     func(targetFormat int)
	OnCancel      func()
}

// EnsureArbiter returns the GestureArbiter attached to s, lazily creating one if unset.
func (s *InteractionState) EnsureArbiter() *vizui.GestureArbiter {
	if s.Arbiter == nil {
		s.Arbiter = vizui.NewGestureArbiter()
	}
	return s.Arbiter
}

// resetDragState clears active gesture flags and releases any arbiter lease WITHOUT
// rolling back selection (used before starting a fresh PointerPress).
func (s *InteractionState) resetDragState() {
	if s == nil {
		return
	}
	s.dragRestoreFn = nil
	s.pointerDown = false
	s.dragging = false
	s.panDown = false
	s.panDragging = false
	s.suppressClick = false
	s.baseSelected = nil
	blockID := s.dragBlockID
	s.dragBlockID = ""
	if s.Arbiter != nil && (blockID == "" || s.Arbiter.ActiveBlockID() == blockID) {
		s.Arbiter.Release(blockID)
	}
}

// CancelActiveDrag atomically aborts any active brush, marquee, or pan gesture,
// guaranteeing pointerDown/dragging/panDown/panDragging can never remain stuck.
func (s *InteractionState) CancelActiveDrag() {
	if s == nil {
		return
	}
	hadDrag := s.dragging
	restore := s.dragRestoreFn
	s.resetDragState()
	if hadDrag && restore != nil {
		restore()
	}
}

// HandleOutOfBoundsPointer forwards a window-level or outer-container pointer move,
// release, or cancel event to the active plate gesture lease so dragging outside the
// plate frame always clamps coordinates and releases pointerDown cleanly (G-005F-4).
func (s *InteractionState) HandleOutOfBoundsPointer(ev ui.PointerEvent) bool {
	if s == nil {
		return false
	}
	if ev.Kind == ui.PointerCancel {
		if s.Arbiter != nil && s.Arbiter.ActiveOwner() == vizui.OwnerInnerGesture {
			s.Arbiter.CancelAll("pointer_cancel")
		}
		s.CancelActiveDrag()
		return true
	}
	if s.Arbiter != nil && s.Arbiter.ActiveOwner() == vizui.OwnerInnerGesture {
		switch ev.Kind {
		case ui.PointerMove:
			_, handled := s.Arbiter.HandleOutOfBoundsMove(ev)
			return handled
		case ui.PointerRelease:
			handled := s.Arbiter.HandleRelease(ev, s.dragBlockID)
			s.pointerDown = false
			s.dragging = false
			s.panDown = false
			s.panDragging = false
			s.baseSelected = nil
			s.dragRestoreFn = nil
			s.dragBlockID = ""
			return handled
		}
	}
	if ev.Kind == ui.PointerRelease && (s.pointerDown || s.dragging || s.panDown || s.panDragging) {
		s.pointerDown = false
		s.dragging = false
		s.panDown = false
		s.panDragging = false
		s.suppressClick = true
		s.baseSelected = nil
		s.dragRestoreFn = nil
		s.dragBlockID = ""
		return true
	}
	return false
}

// EnsurePendingShrink returns the reactive signal tracking any pending plate shrink prompt.
func (s *InteractionState) EnsurePendingShrink() *ui.Signal[*ShrinkConfirmState] {
	if s.PendingShrinkSig == nil {
		s.PendingShrinkSig = ui.NewSignal(s.PendingShrink)
	}
	return s.PendingShrinkSig
}

// RequestShrinkConfirm displays a neutral shrink confirmation prompt without modifying the plate.
func (s *InteractionState) RequestShrinkConfirm(prompt *ShrinkConfirmState) {
	if s == nil {
		return
	}
	s.PendingShrink = prompt
	s.EnsurePendingShrink().Set(prompt)
}

// CancelPendingShrink dismisses the shrink confirmation prompt safely (default no-op).
func (s *InteractionState) CancelPendingShrink() {
	if s == nil {
		return
	}
	p := s.PendingShrink
	if p == nil && s.PendingShrinkSig != nil {
		p = s.PendingShrinkSig.Peek()
	}
	s.PendingShrink = nil
	if s.PendingShrinkSig != nil {
		s.PendingShrinkSig.Set(nil)
	}
	if p != nil && p.OnCancel != nil {
		p.OnCancel()
	}
}

// IsDragging reports whether a pointer drag or press is currently active.
func (s *InteractionState) IsDragging() bool {
	return s != nil && (s.pointerDown || s.dragging)
}

// SerialDilutionPresetFactors lists the standard serial dilution ratios exposed
// in the compact geometric toolbar (2-fold, 3-fold, half-log √10≈3.162, 10-fold).
var SerialDilutionPresetFactors = []float64{2, 3, 3.162, 10}

// FormatDilutionFactor formats a serial dilution factor for compact toolbar pills
// (e.g. 2 -> "÷2", 3.162 -> "÷3.162", 10 -> "÷10").
func FormatDilutionFactor(factor float64) string {
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return "÷2"
	}
	if math.Abs(factor-math.Round(factor)) < 1e-6 {
		return fmt.Sprintf("÷%.0f", math.Round(factor))
	}
	return "÷" + strconv.FormatFloat(factor, 'f', -1, 64)
}

// ComputeSerialDilution computes step concentrations start / factor^i for i in 0..steps-1.
// Factor must be strictly greater than 1 and start strictly positive.
func ComputeSerialDilution(start, factor float64, steps int) ([]float64, error) {
	if start <= 0 || math.IsNaN(start) || math.IsInf(start, 0) {
		return nil, fmt.Errorf("起始浓度需为正数")
	}
	if factor <= 1 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return nil, fmt.Errorf("稀释倍数需大于 1")
	}
	if steps <= 0 {
		return nil, fmt.Errorf("稀释步数需为正整数")
	}
	out := make([]float64, steps)
	for i := 0; i < steps; i++ {
		out[i] = start / math.Pow(factor, float64(i))
	}
	return out, nil
}

// OuterRingWellIDs returns all perimeter well IDs in row-major order for any rows×cols grid.
// For a 96-well plate (8×12), this yields exactly 36 border wells (leaving 60 inner wells).
func OuterRingWellIDs(rows, cols int) []string {
	if rows <= 0 || cols <= 0 {
		return nil
	}
	out := make([]string, 0, 2*rows+2*cols)
	for r := 0; r < rows; r++ {
		for col := 0; col < cols; col++ {
			if r == 0 || r == rows-1 || col == 0 || col == cols-1 {
				out = append(out, wellID(r, col))
			}
		}
	}
	return out
}

// IsOuterRingWell reports whether id lies on the perimeter of a rows×cols plate.
func IsOuterRingWell(id string, rows, cols int) bool {
	r, col, ok := wellPosition(id, rows, cols)
	if !ok {
		return false
	}
	return r == 0 || r == rows-1 || col == 0 || col == cols-1
}

// IsPBSBarrierWell reports whether a well is an evaporation-barrier PBS ring well.
func IsPBSBarrierWell(w WellState, role string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" {
		r = strings.ToLower(strings.TrimSpace(w.Role))
	}
	if r == "edge_pbs" || r == "pbs_barrier" || r == "pbs" {
		return true
	}
	if r == "blank" && strings.EqualFold(strings.TrimSpace(w.SampleID), "PBS") {
		return true
	}
	if w.Factors != nil {
		if strings.EqualFold(strings.TrimSpace(w.Factors["barrier"]), "PBS") ||
			strings.EqualFold(strings.TrimSpace(w.Factors["防蒸发"]), "PBS") {
			return true
		}
	}
	return false
}

// ApplyOuterRingPBS toggles perimeter wells as PBS evaporation barriers without
// touching inner wells. Returns a new cloned map.
func ApplyOuterRingPBS(wells map[string]WellState, rows, cols int, enable bool) map[string]WellState {
	out := make(map[string]WellState, len(wells)+2*rows+2*cols)
	for k, w := range wells {
		nw := w
		if w.Factors != nil {
			nf := make(map[string]string, len(w.Factors))
			for fk, fv := range w.Factors {
				nf[fk] = fv
			}
			nw.Factors = nf
		}
		out[strings.ToUpper(strings.TrimSpace(k))] = nw
	}
	for _, id := range OuterRingWellIDs(rows, cols) {
		if enable {
			prev := out[id]
			nf := prev.Factors
			if nf == nil {
				nf = map[string]string{}
			}
			nf["barrier"] = "PBS"
			out[id] = WellState{
				Group:     "",
				SampleID:  "PBS",
				Role:      "pbs_barrier",
				Factors:   nf,
				Timepoint: prev.Timepoint,
			}
		} else {
			if cur, exists := out[id]; exists && IsPBSBarrierWell(cur, cur.Role) {
				delete(cur.Factors, "barrier")
				if len(cur.Factors) == 0 && cur.Group == "" {
					delete(out, id)
				} else {
					cur.Role = ""
					if strings.EqualFold(strings.TrimSpace(cur.SampleID), "PBS") {
						cur.SampleID = ""
					}
					out[id] = cur
				}
			}
		}
	}
	return out
}

// HasOuterRingPBS reports whether every perimeter well is currently marked as a PBS barrier.
func HasOuterRingPBS(wells map[string]WellState, roles map[string]string, rows, cols int) bool {
	ring := OuterRingWellIDs(rows, cols)
	if len(ring) == 0 {
		return false
	}
	for _, id := range ring {
		w := wells[id]
		role := effectiveRole(w, id, roles)
		if !IsPBSBarrierWell(w, role) {
			return false
		}
	}
	return true
}

// DosingChecklistState tracks sequential cell-room well dosing progress in mobile sheet mode.
type DosingChecklistState struct {
	Active      bool
	Dosed       map[string]bool
	CurrentWell string
}

// ActiveWells returns row-major non-PBS wells eligible for dosing on a rows×cols plate.
func (d *DosingChecklistState) ActiveWells(rows, cols int, wells map[string]WellState, roles map[string]string, outerPBS bool) []string {
	out := make([]string, 0, rows*cols)
	for r := 0; r < rows; r++ {
		for col := 0; col < cols; col++ {
			id := wellID(r, col)
			if outerPBS && IsOuterRingWell(id, rows, cols) {
				continue
			}
			w := wells[id]
			role := effectiveRole(w, id, roles)
			if IsPBSBarrierWell(w, role) {
				continue
			}
			if strings.TrimSpace(w.Group) == "" && strings.TrimSpace(role) == "" {
				continue
			}
			out = append(out, id)
		}
	}
	return out
}

func (d *DosingChecklistState) ensureMap() {
	if d.Dosed == nil {
		d.Dosed = map[string]bool{}
	}
}

// EnsureCurrent guarantees CurrentWell points to a valid entry in active.
func (d *DosingChecklistState) EnsureCurrent(active []string) string {
	if len(active) == 0 {
		d.CurrentWell = ""
		return ""
	}
	cur := strings.ToUpper(strings.TrimSpace(d.CurrentWell))
	for _, id := range active {
		if id == cur {
			d.CurrentWell = cur
			return cur
		}
	}
	for _, id := range active {
		if !d.Dosed[id] {
			d.CurrentWell = id
			return id
		}
	}
	d.CurrentWell = active[0]
	return d.CurrentWell
}

// PrevTarget returns the previous well ID before CurrentWell (or empty if at start).
func (d *DosingChecklistState) PrevTarget(active []string) string {
	cur := d.EnsureCurrent(active)
	for i, id := range active {
		if id == cur && i > 0 {
			return active[i-1]
		}
	}
	return ""
}

// NextTarget returns the next well ID after CurrentWell (preferring non-excluded wells).
func (d *DosingChecklistState) NextTarget(active []string, excluded map[string]bool) string {
	cur := d.EnsureCurrent(active)
	idx := -1
	for i, id := range active {
		if id == cur {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ""
	}
	for i := idx + 1; i < len(active); i++ {
		if !excluded[active[i]] {
			return active[i]
		}
	}
	if idx+1 < len(active) {
		return active[idx+1]
	}
	return ""
}

// ConfirmCurrent marks the current well dosed and advances CurrentWell to the next active well.
func (d *DosingChecklistState) ConfirmCurrent(active []string, excluded map[string]bool) (confirmed, next string) {
	d.ensureMap()
	cur := d.EnsureCurrent(active)
	if cur == "" {
		return "", ""
	}
	d.Dosed[cur] = true
	next = d.NextTarget(active, excluded)
	if next != "" {
		d.CurrentWell = next
	}
	return cur, next
}

// Step moves CurrentWell by delta (-1 or +1) within active wells.
func (d *DosingChecklistState) Step(active []string, delta int) string {
	cur := d.EnsureCurrent(active)
	if cur == "" || len(active) == 0 {
		return ""
	}
	for i, id := range active {
		if id == cur {
			ni := i + delta
			if ni < 0 {
				ni = 0
			} else if ni >= len(active) {
				ni = len(active) - 1
			}
			d.CurrentWell = active[ni]
			return d.CurrentWell
		}
	}
	return cur
}

// DosedCount returns the number of dosed wells among active.
func (d *DosingChecklistState) DosedCount(active []string) int {
	if len(d.Dosed) == 0 {
		return 0
	}
	n := 0
	for _, id := range active {
		if d.Dosed[id] {
			n++
		}
	}
	return n
}

func (s *InteractionState) effectiveDilutionFactor(propFactor float64) float64 {
	if propFactor > 1 {
		return propFactor
	}
	if s.DilutionFactor > 1 {
		return s.DilutionFactor
	}
	return 2
}

func (s *InteractionState) ensureDilutionPopover() *ui.Signal[bool] {
	if s.DilutionPopoverSig == nil {
		s.DilutionPopoverSig = ui.NewSignal(s.DilutionPopoverOpen)
	}
	return s.DilutionPopoverSig
}

func (s *InteractionState) ensureDilutionCustomDraft() *ui.Signal[string] {
	if s.DilutionCustomSig == nil {
		s.DilutionCustomSig = ui.NewSignal(s.DilutionCustomDraft)
	}
	return s.DilutionCustomSig
}

func (s *InteractionState) ensureDosingMode(propDefault bool) *ui.Signal[bool] {
	if s.DosingModeSig == nil {
		if propDefault {
			s.DosingChecklist.Active = true
		}
		s.DosingModeSig = ui.NewSignal(s.DosingChecklist.Active)
	}
	return s.DosingModeSig
}

func (s *InteractionState) ensureDosingRev() *ui.Signal[int] {
	if s.DosingRev == nil {
		s.DosingRev = ui.NewSignal(0)
	}
	return s.DosingRev
}

func (s *InteractionState) EnsureZoom() *ui.Signal[mobile.Zoom] {
	if s.ZoomState == nil {
		s.ZoomState = ui.NewSignal(mobile.Zoom{Scale: 1})
	}
	return s.ZoomState
}

func (s *InteractionState) panClamp(z mobile.Zoom) mobile.Zoom {
	if z.Scale <= 0 {
		z.Scale = 1
	}
	mx, my := s.panMaxX, s.panMaxY
	if mx <= 0 && my <= 0 && z.Scale > 1 {
		if s.panVpW > 0 {
			mx = s.panVpW * (z.Scale - 1) / 2
		}
		if s.panVpH > 0 {
			my = s.panVpH * (z.Scale - 1) / 2
		}
	}
	if z.X < -mx {
		z.X = -mx
	} else if z.X > mx {
		z.X = mx
	}
	if z.Y < -my {
		z.Y = -my
	} else if z.Y > my {
		z.Y = my
	}
	return z
}

func (s *InteractionState) ResetZoom() {
	s.panDown = false
	s.panDragging = false
	s.EnsureZoom().Set(mobile.Zoom{Scale: 1})
}

func (s *InteractionState) EnsureTouchMode() *ui.Signal[TouchMode] {
	if s.TouchModeSig == nil || s.TouchModeSig.Peek() != s.TouchMode {
		s.TouchModeSig = ui.NewSignal(s.TouchMode)
	}
	return s.TouchModeSig
}

func (s *InteractionState) EnsureSheetOpen() *ui.Signal[bool] {
	if s.MobileSheetSig == nil {
		s.MobileSheetSig = ui.NewSignal(s.MobileSheetOpen)
	}
	return s.MobileSheetSig
}

// WellCategoryCounts strictly separates sample wells, optical blank wells, and
// outer-ring evaporation-barrier edge_pbs wells (D-005F-4 / G-005F-1).
// Never conflates edge_pbs with optical blank.
type WellCategoryCounts struct {
	Assigned int // Sample + Blank + EdgePBS (never > rows*cols)
	Sample   int // occupied wells excluding blank and edge_pbs
	Blank    int // optical blank wells ONLY (role == "blank", excluding PBS barrier)
	EdgePBS  int // outer-ring PBS evaporation-barrier wells ONLY
}

// CountWellCategories counts unique in-bounds wells strictly split into sample,
// optical blank, and edge_pbs evaporation barriers.
func CountWellCategories(wells map[string]WellState, roles map[string]string, rows, cols int, outerRingPBS bool) WellCategoryCounts {
	var counts WellCategoryCounts
	if rows <= 0 || cols <= 0 {
		return counts
	}
	for r := 0; r < rows; r++ {
		for col := 0; col < cols; col++ {
			id := wellID(r, col)
			ws, inWells := wells[id]
			role := effectiveRole(ws, id, roles)
			isPBS := (outerRingPBS && IsOuterRingWell(id, rows, cols)) || IsPBSBarrierWell(ws, role)
			if isPBS {
				counts.EdgePBS++
				counts.Assigned++
				continue
			}
			if role == "blank" {
				counts.Blank++
				counts.Assigned++
				continue
			}
			if inWells || role != "" {
				counts.Sample++
				counts.Assigned++
			}
		}
	}
	return counts
}

// FormatWellSummaryText formats a concise researcher-facing summary strictly separating
// sample wells, optical blank wells, and outer-ring PBS barrier wells.
func FormatWellSummaryText(c WellCategoryCounts, total int) string {
	if c.Blank == 0 && c.EdgePBS == 0 {
		return fmt.Sprintf("%d / %d 孔已分配", c.Assigned, total)
	}
	if c.Blank == 0 && c.EdgePBS > 0 {
		return fmt.Sprintf("%d / %d 孔已分配 · %d 孔 PBS 外圈封闭", c.Assigned, total, c.EdgePBS)
	}
	parts := []string{fmt.Sprintf("含样本 %d", c.Sample)}
	if c.Blank > 0 {
		parts = append(parts, fmt.Sprintf("空白对照 %d", c.Blank))
	}
	if c.EdgePBS > 0 {
		parts = append(parts, fmt.Sprintf("外圈 PBS %d", c.EdgePBS))
	}
	return fmt.Sprintf("%s（共 %d / %d 孔）", strings.Join(parts, " · "), c.Assigned, total)
}

// EvaluateShrinkPrompt inspects out-of-bounds wells for a proposed plate format shrink
// and builds a neutral ShrinkConfirmState if any occupied/blank/sample wells would be lost.
// Pure edge_pbs-only perimeter wells do not trigger the prompt because they recompute cleanly.
func EvaluateShrinkPrompt(wells map[string]WellState, roles map[string]string, fromRows, fromCols, targetFormat, targetRows, targetCols int, onConfirm func(int), onCancel func()) *ShrinkConfirmState {
	if targetRows <= 0 || targetCols <= 0 {
		return nil
	}
	if targetRows >= fromRows && targetCols >= fromCols && fromRows*fromCols <= targetRows*targetCols {
		return nil
	}
	affectedMap := map[string]bool{}
	hasSample := false
	hasGroup := false
	collect := func(id string, ws WellState, role string) {
		r, col, ok := wellPosition(id, fromRows, fromCols)
		if !ok {
			return
		}
		if r < targetRows && col < targetCols {
			return
		}
		if IsPBSBarrierWell(ws, role) {
			return
		}
		if ws.Group != "" || (role != "" && !IsPBSBarrierWell(ws, role)) {
			hasGroup = true
			affectedMap[strings.ToUpper(strings.TrimSpace(id))] = true
		}
		if strings.TrimSpace(ws.SampleID) != "" {
			hasSample = true
			affectedMap[strings.ToUpper(strings.TrimSpace(id))] = true
		}
	}
	for id, ws := range wells {
		collect(id, ws, effectiveRole(ws, id, roles))
	}
	for id, role := range roles {
		if _, seen := wells[id]; !seen {
			collect(id, WellState{}, role)
		}
	}
	if len(affectedMap) == 0 {
		return nil
	}
	affected := make([]string, 0, len(affectedMap))
	for id := range affectedMap {
		affected = append(affected, id)
	}
	sort.Slice(affected, func(i, j int) bool {
		r1, c1, ok1 := wellPosition(affected[i], fromRows, fromCols)
		r2, c2, ok2 := wellPosition(affected[j], fromRows, fromCols)
		if ok1 && ok2 {
			if r1 != r2 {
				return r1 < r2
			}
			return c1 < c2
		}
		return affected[i] < affected[j]
	})
	rangeTxt := affected[0]
	if len(affected) > 1 {
		rangeTxt = affected[0] + "–" + affected[len(affected)-1]
	}
	cats := "分组/读数"
	if hasGroup && !hasSample {
		cats = "分组"
	} else if !hasGroup && hasSample {
		cats = "样本"
	} else if hasGroup && hasSample {
		cats = "分组/样本"
	}
	return &ShrinkConfirmState{
		TargetFormat:  targetFormat,
		TargetRows:    targetRows,
		TargetCols:    targetCols,
		AffectedCount: len(affected),
		Summary:       fmt.Sprintf("%s 共 %d 孔已有%s", rangeTxt, len(affected), cats),
		OnConfirm:     onConfirm,
		OnCancel:      onCancel,
	}
}

// CountAssignedWellsIncludingPBS counts unique in-bounds wells on a rows×cols grid
// that are either present in wells or marked as PBS evaporation-barrier wells (via
// outerRingPBS, roles, or well factors). It never exceeds rows*cols even if callers
// pass stale out-of-bounds well keys from a prior larger plate format.
func CountAssignedWellsIncludingPBS(wells map[string]WellState, roles map[string]string, rows, cols int, outerRingPBS bool) (assigned, pbs int) {
	c := CountWellCategories(wells, roles, rows, cols, outerRingPBS)
	return c.Assigned, c.EdgePBS
}

type DilutionColumn struct {
	ColIndex int
	Header   string
	SubLabel string
	Alpha    float32
}

type DilutionOverlay struct {
	Columns       []DilutionColumn
	TransferLabel string
	ActiveRows    int
}

type Props struct {
	Wells            map[string]WellState
	SelectedIDs      []string
	OnSelect         func(wellIDs []string)
	Interactive      bool
	Rows             int
	Cols             int
	Topology         string
	Roles            map[string]string
	ColorBy          string // "group" | "sample" | "factor" | "replicate" | "role"
	FactorKey        string
	Blind            bool
	GroupIndex       map[string]int
	GroupLabels      map[string]string
	ExcludedIDs      map[string]bool
	PinnedIDs        map[string]bool
	HideFooter       bool
	HideLegend       bool
	Zoom             float32
	State            *InteractionState
	DilutionFlow     *DilutionOverlay
	MobileCompact    bool
	CompactEmbedded  bool
	FullscreenSheet  bool
	OnOpenFullscreen func()
	TouchMode        *TouchMode
	OnAssignGroup    func(groupID string, wellIDs []string)
	OnClearWells     func(wellIDs []string)
	ExtraLegend      []LegendItem
	OnLegendClick    func(label string)
	ContextMenu      func(m *craft.Menu)

	// Sprint 2 Geometric Toolbar & Mobile Cell-Room Dosing Checklist
	ShowGeometricToolbar   bool
	OuterRingPBS           bool
	OnToggleOuterRingPBS   func(enabled bool)
	DilutionFactor         float64
	OnDilutionFactorChange func(factor float64)
	OnToggleExclude        func(wellIDs []string)
	DosingMode             bool
	DosedWells             map[string]bool
	OnDosedChange          func(dosed map[string]bool)
	OnExcludeWell          func(wellID string)
	PendingShrink          *ShrinkConfirmState
}

const (
	defaultRows = 8
	defaultCols = 12
)

// supportedPlateSizes are the geometries AsterLab renders: 4, 6, 12, 24, 48, 96
// and 384 wells as rows×cols. Unsupported dimensions fall back to 96 wells.
var supportedPlateSizes = [...]struct{ Wells, Rows, Cols int }{
	{4, 2, 2},
	{6, 2, 3},
	{12, 3, 4},
	{24, 4, 6},
	{48, 6, 8},
	{96, 8, 12},
	{384, 16, 24},
}

func wellGrid(rows, cols int) bool {
	for _, size := range supportedPlateSizes {
		if size.Rows == rows && size.Cols == cols {
			return true
		}
	}
	return false
}

func rowLabel(row int) string {
	if row < 26 {
		return string(rune('A' + row))
	}
	return fmt.Sprintf("A%c", rune('A'+row-26))
}

func wellID(row, col int) string {
	return fmt.Sprintf("%s%d", rowLabel(row), col+1)
}

func wellPosition(id string, rows, cols int) (int, int, bool) {
	id = strings.ToUpper(strings.TrimSpace(id))
	row, i := 0, 0
	for i < len(id) && id[i] >= 'A' && id[i] <= 'Z' {
		row = row*26 + int(id[i]-'A'+1)
		i++
	}
	if i == 0 || i == len(id) {
		return 0, 0, false
	}
	row--
	col, err := strconv.Atoi(id[i:])
	if err != nil || col < 1 {
		return 0, 0, false
	}
	col--
	return row, col, row >= 0 && row < rows && col >= 0 && col < cols
}

func GroupColor(group string, dark bool) style.Color {
	return GroupColorIndexed(group, nil, dark)
}

// GroupColorIndexed returns a deterministic semantic color for a group,
// preferring sequential CategoricalPalette indexing when groupIndex is supplied
// so adjacent groups never collide.
func GroupColorIndexed(group string, groupIndex map[string]int, dark bool) style.Color {
	g := strings.ToLower(strings.TrimSpace(group))
	t := theme.GetTokens(theme.Palette(dark))
	switch {
	case g == "":
		return style.Color{}
	case g == "c1":
		return t.Accent
	case g == "c2":
		return t.Success
	case g == "c3":
		return t.Warning
	case g == "c4":
		return t.Danger
	case g == "c5":
		return t.AccentHover
	}
	if groupIndex != nil {
		if idx, ok := groupIndex[strings.TrimSpace(group)]; ok && idx >= 0 {
			pal := theme.CategoricalPalette(dark)
			return pal[idx%len(pal)]
		}
	}
	switch {
	case strings.Contains(g, "nc"), strings.Contains(g, "空白"), strings.Contains(g, "blank"), strings.Contains(g, "对照"), strings.Contains(g, "control"):
		return t.BorderStrong
	case strings.Contains(g, "pc"), strings.Contains(g, "阳性"), strings.Contains(g, "positive"):
		return t.WarningBg
	default:
		return theme.CategoricalColor("group:"+g, dark)
	}
}

// AdaptiveMetrics returns responsive well/lane pixel dimensions and gap based
// on total well count, container topology, and zoom factor.
func AdaptiveMetrics(rows, cols int, topology string, zoom float32) (cellW, cellH, gap float32) {
	if zoom <= 0 {
		zoom = 1
	}
	gapScale := float32(1)
	if zoom < 1 {
		gapScale = zoom
	}
	scaleGap := func(base float32) float32 {
		g := base * gapScale
		if g < 2 {
			g = 2
		}
		return g
	}
	if topology == "rack_1d" {
		cellW, cellH, gap = 40*zoom, 58*zoom, scaleGap(6)
		if cols > 12 {
			cellW = (560*zoom - float32(cols-1)*gap) / float32(cols)
			if cellW < 18*zoom {
				cellW = 18 * zoom
			}
		}
		return cellW, cellH, gap
	}
	total := rows * cols
	if strings.EqualFold(topology, "dish") && total > 4 {
		switch {
		case total <= 12:
			return 58 * zoom, 58 * zoom, scaleGap(10)
		case total <= 24:
			return 48 * zoom, 48 * zoom, scaleGap(8)
		}
	}
	switch {
	case total <= 4:
		cellW, cellH, gap = 56*zoom, 56*zoom, scaleGap(10)
	case total <= 6:
		cellW, cellH, gap = 48*zoom, 48*zoom, scaleGap(8)
	case total <= 12:
		cellW, cellH, gap = 42*zoom, 42*zoom, scaleGap(8)
	case total <= 24:
		cellW, cellH, gap = 36*zoom, 36*zoom, scaleGap(6)
	case total <= 48:
		cellW, cellH, gap = 28*zoom, 28*zoom, scaleGap(5)
	case total <= 96:
		cellW, cellH, gap = 26*zoom, 26*zoom, scaleGap(4)
	default:
		cellW, cellH, gap = 17*zoom, 17*zoom, scaleGap(3)
	}
	return cellW, cellH, gap
}

// ResolveDimensions normalizes plate/dish/rack row & column counts.
func ResolveDimensions(props Props) (rows, cols int) {
	rows, cols = props.Rows, props.Cols
	if rows == 0 {
		rows = defaultRows
	}
	if cols == 0 {
		cols = defaultCols
	}
	isCustomTopology := props.Topology != "" && props.Topology != "plate"
	if !isCustomTopology && !wellGrid(rows, cols) {
		rows, cols = defaultRows, defaultCols
	}
	if rows < 1 || rows > 16 || cols < 1 || cols > 24 {
		rows, cols = defaultRows, defaultCols
	}
	return rows, cols
}

// LegendItem describes one category swatch rendered below a plate grid or export.
type LegendItem struct {
	Label string
	Color style.Color
	Count int
}

// ComputeLegend returns the sorted legend entries shared across interactive views,
// read-only summaries, and SVG/PNG exports. Numeric factor layers sort high-to-low
// with monotonic sequential ramp swatches instead of unordered string hashes.
func ComputeLegend(props Props, dark bool) []LegendItem {
	t := theme.GetTokens(theme.Palette(dark))
	counts := make(map[string]int)
	colors := make(map[string]style.Color)
	order := make([]string, 0)
	scale := buildFactorColorScale(props, dark, t)
	for id, well := range props.Wells {
		if well.Ambiguous {
			continue
		}
		role := effectiveRole(well, id, props.Roles)
		lbl, col := wellLegendCategoryWithScale(props, well, role, dark, t, scale)
		if lbl == "" {
			continue
		}
		if _, seen := counts[lbl]; !seen {
			order = append(order, lbl)
			colors[lbl] = col
		}
		counts[lbl]++
	}
	if scale != nil && scale.isNumeric {
		sort.Slice(order, func(i, j int) bool {
			vi, oki := parseNumericFactorValue(order[i])
			vj, okj := parseNumericFactorValue(order[j])
			if oki && okj {
				if vi != vj {
					return vi > vj
				}
				return order[i] < order[j]
			}
			if oki != okj {
				return oki
			}
			return order[i] < order[j]
		})
	} else {
		sort.Strings(order)
	}
	out := make([]LegendItem, 0, len(order))
	for _, lbl := range order {
		out = append(out, LegendItem{Label: lbl, Color: colors[lbl], Count: counts[lbl]})
	}
	return out
}

type factorColorScale struct {
	isNumeric bool
	colors    map[string]style.Color
}

func parseNumericFactorValue(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	end := 0
	for end < len(s) {
		ch := s[end]
		if (ch >= '0' && ch <= '9') || ch == '.' || (end == 0 && (ch == '+' || ch == '-')) {
			end++
			continue
		}
		break
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(s[:end], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	rest := strings.TrimSpace(s[end:])
	if rest != "" {
		for _, r := range rest {
			if unicode.IsDigit(r) && !strings.ContainsAny(rest, "uUmMnNpPkKgGLl%") {
				return 0, false
			}
		}
	}
	return v, true
}

func buildFactorColorScale(props Props, dark bool, t theme.Tokens) *factorColorScale {
	if !strings.EqualFold(strings.TrimSpace(props.ColorBy), "factor") || props.FactorKey == "" {
		return nil
	}
	seen := map[string]bool{}
	var vals []string
	var numVals []float64
	for _, well := range props.Wells {
		if well.Factors == nil {
			continue
		}
		v := strings.TrimSpace(well.Factors[props.FactorKey])
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		vals = append(vals, v)
		if num, ok := parseNumericFactorValue(v); ok && num > 0 {
			numVals = append(numVals, num)
		}
	}
	if len(vals) == 0 {
		return nil
	}
	colors := make(map[string]style.Color, len(vals))
	isNumeric := len(numVals) >= 2
	if isNumeric {
		minV, maxV := numVals[0], numVals[0]
		for _, nv := range numVals[1:] {
			if nv < minV {
				minV = nv
			}
			if nv > maxV {
				maxV = nv
			}
		}
		useLog := minV > 0 && maxV/minV >= 8
		for _, v := range vals {
			nv, ok := parseNumericFactorValue(v)
			if !ok || nv <= 0 {
				colors[v] = t.BorderStrong
				continue
			}
			norm := 0.5
			if maxV > minV {
				if useLog {
					norm = (math.Log10(nv) - math.Log10(minV)) / (math.Log10(maxV) - math.Log10(minV))
				} else {
					norm = (nv - minV) / (maxV - minV)
				}
			}
			colors[v] = theme.GradientRampColor(norm, dark)
		}
		return &factorColorScale{isNumeric: true, colors: colors}
	}
	sort.Strings(vals)
	pal := theme.CategoricalPalette(dark)
	for i, v := range vals {
		if len(pal) > 0 {
			colors[v] = pal[i%len(pal)]
		} else {
			colors[v] = theme.CategoricalColor(props.FactorKey+":"+v, dark)
		}
	}
	return &factorColorScale{isNumeric: false, colors: colors}
}

// WellsInRectCells returns every well/lane ID overlapping rect in row-major order.
func WellsInRectCells(rows, cols int, cellW, cellH, gap float32, rect ui.Rect) []string {
	var selected []string
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			cellRect := ui.Rect{
				X: float32(col) * (cellW + gap),
				Y: float32(row) * (cellH + gap),
				W: cellW,
				H: cellH,
			}
			if cellRect.X <= rect.X+rect.W && cellRect.X+cellRect.W >= rect.X &&
				cellRect.Y <= rect.Y+rect.H && cellRect.Y+cellRect.H >= rect.Y {
				selected = append(selected, wellID(row, col))
			}
		}
	}
	return selected
}

func selectedSet(props Props) map[string]bool {
	out := make(map[string]bool, len(props.SelectedIDs))
	for _, id := range props.SelectedIDs {
		out[id] = true
	}
	return out
}

func nextSelection(selected map[string]bool, id string, additive bool) map[string]bool {
	next := make(map[string]bool, len(selected)+1)
	if additive {
		for selectedID := range selected {
			next[selectedID] = true
		}
	} else if len(selected) == 1 && selected[id] {
		return next
	}
	if additive && next[id] {
		delete(next, id)
	} else {
		next[id] = true
	}
	return next
}

func isNarrowPlateViewport() bool {
	c := ui.Current()
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	w := c.Size().Peek().Width
	return w > 0 && w < 680
}

var insideMobilePlateSheet bool

func shouldRenderCompactMobileCard(props Props, rows, cols int, mini bool) bool {
	if props.FullscreenSheet || props.HideFooter || mini || insideMobilePlateSheet {
		return false
	}
	// Avoid nested modal-on-modal when an already-expanded plate overlay renders zoomed.
	if props.Zoom > 1.01 {
		return false
	}
	if props.Topology == "rack_1d" {
		return false
	}
	if cols < 6 && rows*cols < 24 {
		return false
	}
	return props.MobileCompact || isNarrowPlateViewport()
}

type mobilePlateStateKey struct {
	rows, cols int
	topology   string
}

var mobilePlateFallbackStates = map[mobilePlateStateKey]*InteractionState{}

func plateGeometryLabel(rows, cols int, topology string) string {
	switch strings.TrimSpace(topology) {
	case "dish":
		return fmt.Sprintf("%d 区培养皿 · %d×%d", rows*cols, rows, cols)
	case "rack_1d":
		return fmt.Sprintf("%d 联管 / 泳道", rows*cols)
	case "cohort":
		return fmt.Sprintf("%d×%d 队列", rows, cols)
	default:
		return fmt.Sprintf("%d 孔板 · %d×%d", rows*cols, rows, cols)
	}
}

// ComputeFullscreenFitZoom returns a zoom factor so the entire plate fits cleanly
// inside a mobile sheet viewport at 1x Zoomable scale before two-finger pinching.
func ComputeFullscreenFitZoom(viewportW float32, rows, cols int, topology string, t theme.Tokens) float32 {
	if viewportW <= 0 {
		return 1
	}
	cellW, _, gap := AdaptiveMetrics(rows, cols, topology, 1)
	naturalW := float32(t.Spacing24) + float32(cols)*cellW + float32(max(0, cols-1))*gap + float32(t.Spacing24)
	availW := viewportW - float32(t.Spacing32)
	if availW <= 0 || naturalW <= 0 {
		return 1
	}
	if naturalW <= availW {
		return 1
	}
	z := availW / naturalW
	if z < 0.55 {
		z = 0.55
	}
	return z
}

// View renders the plate. Drag-rectangle selection is not implemented:
// MyGo exposes no pointer-coordinate API for a marquee without a separate model.
// Click selects one well; clicking it again clears it. Shift+click toggles a well in the selection.

func View(props Props) {
	c := ui.Current()
	th := ui.Untrack(c.Theme)
	t := theme.GetTokens(th)
	dark := th != nil && th.Dark
	var lastHoverWell string

	rows, cols := ResolveDimensions(props)
	isDish := strings.EqualFold(props.Topology, "dish")
	isDishMatrix := isDish && rows*cols > 4
	isSingleDish := isDish && !isDishMatrix
	cellW, cellH, gap := AdaptiveMetrics(rows, cols, props.Topology, props.Zoom)
	mini := !props.Interactive && props.Zoom > 0 && props.Zoom < 0.75
	selected := selectedSet(props)
	legend := ComputeLegend(props, dark)

	if shouldRenderCompactMobileCard(props, rows, cols, mini) {
		st := props.State
		if st == nil {
			key := mobilePlateStateKey{rows, cols, props.Topology}
			st = mobilePlateFallbackStates[key]
			if st == nil {
				st = &InteractionState{}
				mobilePlateFallbackStates[key] = st
			}
		}
		renderCompactMobileCard(props, rows, cols, legend, selected, st, t)
		if props.OnOpenFullscreen == nil {
			renderMobilePlateSheet(props, rows, cols, legend, st, t, dark)
		}
		return
	}
	labelSize := float32(t.TextMeta)
	leftLabel := float32(t.Spacing24)
	topLabel := float32(t.Spacing16)
	dilHeaderH := float32(0)
	if !props.Interactive && props.DilutionFlow != nil && len(props.DilutionFlow.Columns) > 0 {
		dilHeaderH = float32(t.Spacing32) + float32(t.Spacing8)
	}
	dishPad := float32(0)
	footerPad := float32(t.Spacing32)
	if isSingleDish {
		dishPad = float32(t.Spacing24)
	}
	if mini {
		if labelSize = labelSize * (0.7 + 0.3*props.Zoom); labelSize < 9 {
			labelSize = 9
		}
		if leftLabel = float32(t.Spacing24) * (0.65 + 0.35*props.Zoom); leftLabel < 15 {
			leftLabel = 15
		}
		if topLabel = float32(t.Spacing16) * (0.65 + 0.35*props.Zoom); topLabel < 11 {
			topLabel = 11
		}
		if isSingleDish {
			dishPad = float32(t.Spacing24) * (0.55 + 0.45*props.Zoom)
			if dishPad < 20 {
				dishPad = 20
			}
		}
		footerPad = float32(t.Spacing8)
	}
	gridW := float32(cols)*cellW + float32(cols-1)*gap
	gridH := float32(rows)*cellH + float32(rows-1)*gap
	width := leftLabel + gridW + dishPad*2 + float32(t.Spacing4)
	height := dilHeaderH + topLabel + gridH + dishPad*2 + footerPad
	legendCounts := make(map[string]int, len(legend)+len(props.ExtraLegend))
	legendColors := make(map[string]style.Color, len(legend)+len(props.ExtraLegend))
	legendOrder := make([]string, 0, len(legend)+len(props.ExtraLegend))
	seenLegend := make(map[string]bool, len(legend)+len(props.ExtraLegend))
	for _, item := range props.ExtraLegend {
		lbl := strings.TrimSpace(item.Label)
		if lbl == "" || seenLegend[lbl] {
			continue
		}
		seenLegend[lbl] = true
		legendOrder = append(legendOrder, lbl)
		legendColors[lbl] = item.Color
		legendCounts[lbl] = item.Count
	}
	for _, item := range legend {
		if !seenLegend[item.Label] {
			seenLegend[item.Label] = true
			legendOrder = append(legendOrder, item.Label)
		}
		legendColors[item.Label] = item.Color
		legendCounts[item.Label] = item.Count
	}

	wellRadius := func() float32 {
		if props.Topology == "rack_1d" {
			return float32(t.ControlRadius) * 2
		}
		if props.Topology == "cohort" {
			return float32(t.ControlRadius)
		}
		return cellW / 2
	}

	drawDishRim := func(p *ui.Painter, gx0, gy0 float32) {
		if !isSingleDish {
			return
		}
		cx := gx0 + gridW/2
		cy := gy0 + gridH/2
		rOuter := gridW
		if gridH > rOuter {
			rOuter = gridH
		}
		rimScale := float32(0.72)
		rimPad := float32(t.Spacing8)
		if mini {
			rimScale = 0.65
			rimPad = float32(t.Spacing4)
		}
		rOuter = rOuter*rimScale + rimPad
		outerRect := ui.Rect{X: cx - rOuter, Y: cy - rOuter, W: rOuter * 2, H: rOuter * 2}
		p.Fill(outerRect, t.Elevated.Alpha(.65), rOuter)
		p.Border(outerRect, t.BorderStrong, 1.5, rOuter)
		innerR := rOuter - rimPad
		if innerR > 8 {
			innerRect := ui.Rect{X: cx - innerR, Y: cy - innerR, W: innerR * 2, H: innerR * 2}
			p.Border(innerRect, t.Border, 1, innerR)
		}
		if rows == 2 && cols == 2 {
			p.Line(cx-rOuter+float32(t.Spacing8), cy, cx+rOuter-float32(t.Spacing8), cy, 1, t.BorderStrong.Alpha(.55))
			p.Line(cx, cy-rOuter+float32(t.Spacing8), cx, cy+rOuter-float32(t.Spacing8), 1, t.BorderStrong.Alpha(.55))
		}
	}

	// TODO(mygo 1.0): .Gap(float32(t.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(t.Spacing8)), style.Align(style.Center)).Children(func() {
		if props.Interactive {
			st := props.State
			if st == nil {
				st = &InteractionState{}
			}
			if st.suppressClick && !st.panDragging && !st.dragging && !st.panDown && !st.pointerDown {
				st.suppressClick = false
			}
			st.hoverWell = ""

			vpW := c.Size().Peek().Width
			mobileViewport := vpW > 0 && vpW < 680
			touchActive := props.FullscreenSheet || props.TouchMode != nil || mobileViewport
			activeMode := st.TouchMode
			if props.TouchMode != nil {
				activeMode = *props.TouchMode
			}

			// D-005F-2: Neutral confirmation guard when shrinking would prune occupied/recorded-data wells.
			// Defaults to safe cancel (retaining original plate) unless explicitly confirmed.
			pendingShrinkSig := st.EnsurePendingShrink()
			ui.Dynamic(func() {
				pending := props.PendingShrink
				if pending == nil {
					pending = pendingShrinkSig.Get()
				}
				if pending == nil {
					return
				}
				ui.Column().Key("plate-shrink-confirm-guard").Style(
					style.Width(style.Fill),
					style.Padding(float32(t.Spacing12)),
					style.Radius(float32(t.PanelRadius)),
					style.Background(t.Elevated),
					style.BorderWidth(1),
					style.BorderColor(t.BorderStrong),
					style.Gap(float32(t.Spacing8)),
				).Children(func() {
					ui.Textf("确认缩小规格至 %d 孔？", pending.TargetFormat).Style(
						style.FontSize(float32(t.TextData)),
						style.FontWeight(style.Semibold),
						style.TextColor(t.Text),
					)
					summary := strings.TrimSpace(pending.Summary)
					if summary == "" && pending.AffectedCount > 0 {
						summary = fmt.Sprintf("共有 %d 个越界孔位已有分组或读数", pending.AffectedCount)
					}
					if summary != "" {
						ui.Text(summary).Style(
							style.FontSize(float32(t.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(t.TextMuted),
						)
					}
					ui.Text("默认保留原孔板不做裁剪；确认后将裁剪越界孔位，可通过撤销恢复").Style(
						style.FontSize(float32(t.TextMeta)),
						style.TextColor(t.TextMuted),
					)
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Justify(style.End), style.Gap(float32(t.Spacing8))).Children(func() {
						cancelBtn := ui.ButtonBase().Key("plate-shrink-cancel").
							Label("取消（保留原板）").
							Style(
								style.Padding(float32(t.Spacing4), float32(t.Spacing12)),
								style.Radius(float32(t.ControlRadius)),
								style.Background(t.Accent),
								style.Cursor(style.CursorPointer),
							).Children(func() {
							ui.Text("取消（保留原板）").Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(t.Canvas))
						})
						cancelBtn.OnClick(func() {
							st.CancelPendingShrink()
						})
						confirmBtn := ui.ButtonBase().Key("plate-shrink-confirm").
							Label("确认裁剪并切换").
							Style(
								style.Padding(float32(t.Spacing4), float32(t.Spacing12)),
								style.Radius(float32(t.ControlRadius)),
								style.Background(t.Fill2),
								style.BorderWidth(1),
								style.BorderColor(t.Border),
								style.Cursor(style.CursorPointer),
							).Children(func() {
							ui.Text("确认裁剪并切换").Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(t.Text))
						})
						confirmBtn.OnClick(func() {
							targetFmt := pending.TargetFormat
							fn := pending.OnConfirm
							st.PendingShrink = nil
							pendingShrinkSig.Set(nil)
							if fn != nil {
								fn(targetFmt)
							}
						})
					})
				})
			})

			// Sprint 2 Geometric Toolbar (compact monochrome Leica 90/10 controls)
			showGeoBar := props.ShowGeometricToolbar || props.OnToggleOuterRingPBS != nil || props.OnDilutionFactorChange != nil || props.OnToggleExclude != nil
			if showGeoBar && !props.FullscreenSheet {
				renderGeometricPlateToolbar(props, rows, cols, st, t, dark)
			}

			// Sprint 2.5 Mobile Pan vs Brush mode toggle pill (defaults to 平移 so drags never marquee-select accidentally).
			if mobileViewport && !props.FullscreenSheet {
				ui.Row().Key("plate-mobile-mode-row").Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Align(style.Center),
					style.Gap(float32(t.Spacing8)),
				).Children(func() {
					RenderPanBrushToggle(st, t)
					ui.Spacer()
					ui.Text(func() string {
						if st.EnsureTouchMode().Get() == TouchModeBrush {
							return "拖拽框选多孔"
						}
						return "拖拽平移 · 点选单孔"
					}).Style(style.FontSize(float32(t.TextMeta)), style.TextColor(t.TextMuted), style.SingleLine(true))
				})
			}

			// UI-02: Place color legend cleanly in the top-right above the plate/dish so it never overlaps the dish rim.
			// Legend-as-Palette: when wells are selected and OnLegendClick is wired, each legend item becomes a direct-paint chip.
			if len(legendOrder) > 0 && !props.FullscreenSheet && !props.HideLegend {
				clickableLegend := props.OnLegendClick != nil && len(props.SelectedIDs) > 0
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Justify(style.End), style.Gap(float32(t.Spacing8)), style.Align(style.Center)).Children(func() {
					for _, label := range legendOrder {
						label := label
						dispLbl := formatPlateSuperLabel(label)
						if clickableLegend {
							btn := ui.ButtonBase().Key("leg-"+label).
								Label("分配分组："+dispLbl).
								Style(
									style.Padding(float32(t.Spacing4)*0.5, float32(t.Spacing8)),
									style.Radius(float32(t.ControlRadius)),
									style.Cursor(style.CursorPointer),
									style.Hover(style.Background(t.Fill2)),
									style.Pressed(style.Background(t.Fill3)),
									style.Align(style.Center),
									theme.AccordionTransition(),
								)
							btn.Children(func() {
								ui.Row().Style(style.Gap(float32(t.Spacing4)), style.Align(style.Center)).Children(func() {
									ui.Box().Style(style.Width(float32(t.Spacing8)), style.Height(float32(t.Spacing8)), style.Radius(float32(t.ControlRadius)), style.Background(legendColors[label]))
									ui.Textf("%s (%d)", dispLbl, legendCounts[label]).Style(style.FontSize(labelSize), style.TextColor(t.Text), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
								})
							})
							btn.OnClick(func() {
								props.OnLegendClick(label)
							})
						} else {
							ui.Row().Key("leg-"+label).Style(style.Gap(float32(t.Spacing4)), style.Align(style.Center), theme.AccordionTransition()).Children(func() {
								ui.Box().Style(style.Width(float32(t.Spacing8)), style.Height(float32(t.Spacing8)), style.Radius(float32(t.ControlRadius)), style.Background(legendColors[label]))
								ui.Textf("%s (%d)", dispLbl, legendCounts[label]).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
							})
						}
					}
				})
			}

			// Compute exact padding around single dish rim so the outer circle never spills over bottom text (UI-02).
			dishPadH := dishPad
			dishPadV := dishPad
			if isSingleDish {
				rOuter := gridW
				if gridH > rOuter {
					rOuter = gridH
				}
				rimScale := float32(0.72)
				rimPad := float32(t.Spacing8)
				if mini {
					rimScale = 0.65
					rimPad = float32(t.Spacing4)
				}
				rOuter = rOuter*rimScale + rimPad
				needH := rOuter - gridW/2 + float32(t.Spacing8)
				needV := rOuter - gridH/2 + float32(t.Spacing8)
				if needH > dishPadH {
					dishPadH = needH
				}
				if needV > dishPadV {
					dishPadV = needV
				}
			}

			notify := func(ids []string) {
				sort.Strings(ids)
				if props.OnSelect != nil {
					props.OnSelect(ids)
				}
			}
			mergeSelect := func(ids []string, additive bool) {
				seen := map[string]bool{}
				out := make([]string, 0, len(props.SelectedIDs)+len(ids))
				if additive {
					for _, id := range props.SelectedIDs {
						if !seen[id] {
							seen[id] = true
							out = append(out, id)
						}
					}
				}
				for _, id := range ids {
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
				notify(out)
			}
			toggleBatchSelection := func(ids []string) {
				allSelected := len(ids) > 0
				for _, id := range ids {
					if !selected[id] {
						allSelected = false
						break
					}
				}
				next := make(map[string]bool, len(selected)+len(ids))
				for id := range selected {
					next[id] = true
				}
				if allSelected {
					for _, id := range ids {
						delete(next, id)
					}
				} else {
					for _, id := range ids {
						next[id] = true
					}
				}
				out := make([]string, 0, len(next))
				for id := range next {
					out = append(out, id)
				}
				notify(out)
			}
			rowWellIDs := func(rIdx int) []string {
				ids := make([]string, 0, cols)
				for cc := 0; cc < cols; cc++ {
					ids = append(ids, wellID(rIdx, cc))
				}
				return ids
			}
			colWellIDs := func(cIdx int) []string {
				ids := make([]string, 0, rows)
				for rr := 0; rr < rows; rr++ {
					ids = append(ids, wellID(rr, cIdx))
				}
				return ids
			}
			applyMarquee := func() {
				x0, y0 := st.dragStart.X, st.dragStart.Y
				x1, y1 := st.dragLast.X, st.dragLast.Y
				if x0 > x1 {
					x0, x1 = x1, x0
				}
				if y0 > y1 {
					y0, y1 = y1, y0
				}
				hit := WellsInRectCells(rows, cols, cellW, cellH, gap, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
				seen := map[string]bool{}
				out := make([]string, 0, len(st.baseSelected)+len(hit))
				if st.additive {
					for _, id := range st.baseSelected {
						if !seen[id] {
							seen[id] = true
							out = append(out, id)
						}
					}
				}
				for _, id := range hit {
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
				notify(out)
			}

			buildInteractiveGrid := func() {
				gridBox := ui.Column().Style(style.Align(style.Center), style.Padding(dishPadV, dishPadH, dishPadV+float32(t.Spacing12), dishPadH)).Children(func() {
					// TODO(mygo 1.0): .Gap(gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .Gap(gap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Width(leftLabel), style.Height(topLabel))
							for col := 0; col < cols; col++ {
								cIdx := col
								hdrBtn := ui.ButtonBase().Style(style.Width(cellW), style.Height(topLabel)).
									Label(fmt.Sprintf("选择第 %d 列", cIdx+1))
								hdrBtn.Children(func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Textf("%d", cIdx+1).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.SingleLine(true))
									})
								})
								hdrBtn.OnPointer(func(ev ui.PointerEvent) {
									if touchActive && activeMode != TouchModeBrush {
										handleZoomPanPointer(st, ev)
									}
								})
								hdrBtn.OnClick(func() {
									if st.dragging || st.suppressClick {
										st.suppressClick = false
										return
									}
									ids := colWellIDs(cIdx)
									if touchActive {
										toggleBatchSelection(ids)
										mygo.Haptics.Selection()
									} else {
										mergeSelect(ids, ui.Current().Modifiers()&(ui.Shift|ui.Cmd) != 0)
									}
								})
							}
						})
						for row := 0; row < rows; row++ {
							rIdx := row
							ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
								rBtn := ui.ButtonBase().Style(style.Width(leftLabel), style.Height(cellH)).
									Label("选择第 " + rowLabel(rIdx) + " 行")
								rBtn.Children(func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Text(rowLabel(rIdx)).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.SingleLine(true))
									})
								})
								rBtn.OnPointer(func(ev ui.PointerEvent) {
									if touchActive && activeMode != TouchModeBrush {
										handleZoomPanPointer(st, ev)
									}
								})
								rBtn.OnClick(func() {
									if st.dragging || st.suppressClick {
										st.suppressClick = false
										return
									}
									ids := rowWellIDs(rIdx)
									if touchActive {
										toggleBatchSelection(ids)
										mygo.Haptics.Selection()
									} else {
										mergeSelect(ids, ui.Current().Modifiers()&(ui.Shift|ui.Cmd) != 0)
									}
								})
								for col := 0; col < cols; col++ {
									cIdx := col
									id := wellID(rIdx, cIdx)
									well, assigned := props.Wells[id]
									role := effectiveRole(well, id, props.Roles)
									isPBS := (props.OuterRingPBS || st.OuterRingPBS) && IsOuterRingWell(id, rows, cols) || IsPBSBarrierWell(well, role)
									isExcluded := props.ExcludedIDs[id]
									fill := WellFillColor(props, well, assigned, role, dark, t)
									strokeCol := t.Border
									var strokeW float32 = 1
									if isPBS && !isExcluded {
										fill = t.Canvas
										strokeCol = t.BorderSubtle
									} else if assigned && (len(well.Factors) > 0 || well.SampleID != "") && !props.Blind {
										strokeCol = fill.Mix(t.Text, 0.28)
									}
									if isExcluded {
										fill = t.Danger.Alpha(0.06)
										strokeCol, strokeW = t.Danger, 1.5
									}
									if selected[id] {
										strokeCol, strokeW = t.Accent, 2
										if dark {
											strokeCol = t.Accent.Mix(t.Text, 0.35)
											strokeW = 2.5
										}
									}
									ink := contrastInkForFill(fill, assigned && !isPBS && !isExcluded, t)
									badge := ""
									if !isExcluded && !isPBS {
										if well.Ambiguous {
											badge = "!"
										} else if !props.Blind && assigned {
											badge = wellGlyphAdaptive(props, well, role, cellW)
										} else if rb := roleShort(role); rb != "" {
											badge = rb
										}
									}
									hoverAttrs := style.Hover(style.Of())
									if selected[id] {
										hoverAttrs = style.Hover(style.Scale(1.04))
									}
									btn := ui.ButtonBase().Key(id).Style(
										style.Width(cellW),
										style.Height(cellH),
										style.Radius(wellRadius()),
										style.Background(fill),
										style.BorderWidth(strokeW),
										style.BorderColor(strokeCol),
										style.Pressed(style.Scale(0.93)),
										hoverAttrs,
										ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Pose: true, Colors: true}),
									).Label("孔 " + id)
									if !assigned && !isPBS && !isExcluded {
										theme.ApplyRecessedWell(btn, t)
									}
									if isPBS && !isExcluded {
										btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
											drawPBSBarrierOverlay(p, r, t)
										})
									}
									if isDishMatrix && cellW >= 24 {
										innerRimCol := strokeCol.Alpha(0.45)
										btn.Draw(func(p *ui.Painter, r ui.Rect) {
											inset := float32(3.5)
											if r.W > inset*2+8 {
												ir := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: r.W - inset*2, H: r.H - inset*2}
												p.Border(ir, innerRimCol, 1, ir.W/2)
											}
										})
									}
									showBadge := badge != "" && (len([]rune(badge)) == 1 || wellGlyphFitsCircle(badge, func() float32 {
										fp := float32(t.TextMeta) * 0.72
										if cellW >= 40 {
											fp = float32(t.TextMeta) * 0.86
										}
										return fp
									}(), cellW))
									badgeFontPx := float32(t.TextMeta) * 0.72
									if cellW >= 40 {
										badgeFontPx = float32(t.TextMeta) * 0.86
									} else if len([]rune(badge)) == 1 {
										badgeFontPx = float32(t.TextMeta) * 0.84
									}
									if !showBadge && badge != "" && cellW >= 36 && isNumericTokenOnly(badge) {
										if fp, ok := fitNumericBadgeFont(badge, cellW, badgeFontPx, 9); ok {
											badgeFontPx = fp
											showBadge = true
										}
									}
									if showBadge || (selected[id] && cellW >= 32) {
										fontPx := badgeFontPx
										btn.Children(func() {
											ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(1)).Children(func() {
												if showBadge {
													ui.Text(badge).Style(style.FontSize(fontPx), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true))
												}
												if !props.Blind && assigned && well.Replicate > 0 && cellW >= 38 && props.ColorBy != "replicate" {
													ui.Textf("#%d", well.Replicate).Style(style.FontSize(float32(t.TextMeta)*0.64), style.TextColor(ink.Alpha(.82)), style.SingleLine(true))
												}
											})
										})
									}
									if props.ExcludedIDs[id] {
										btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
											drawExcludedWellOverlay(p, r, t)
										})
									} else if props.PinnedIDs[id] {
										btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
											p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, t.Text.Alpha(0.75), 1.5, r.W*0.5)
											dotR := float32(2.5)
											p.Fill(ui.Rect{X: r.X + r.W - dotR*2 - 1, Y: r.Y + 1, W: dotR * 2, H: dotR * 2}, t.Text, dotR)
										})
									}
									btn.OnHover(func(in bool) {
										if in {
											st.hoverWell = id
										} else if st.hoverWell == id {
											st.hoverWell = ""
										}
									})
									clampGridPt := func(pt ui.Point) ui.Point {
										maxX := float32(cols)*cellW + float32(max(0, cols-1))*gap
										maxY := float32(rows)*cellH + float32(max(0, rows-1))*gap
										if pt.X < 0 {
											pt.X = 0
										} else if pt.X > maxX {
											pt.X = maxX
										}
										if pt.Y < 0 {
											pt.Y = 0
										} else if pt.Y > maxY {
											pt.Y = maxY
										}
										return pt
									}
									cellPt := func(x, y float32) ui.Point {
										return clampGridPt(ui.Point{
											X: float32(cIdx)*(cellW+gap) + x,
											Y: float32(rIdx)*(cellH+gap) + y,
										})
									}
									handleBrushPointer := func(event ui.PointerEvent) {
										if event.Kind == ui.PointerPress {
											st.resetDragState()
											st.suppressClick = false
										}
										mode := activeMode
										if props.TouchMode != nil {
											mode = *props.TouchMode
										}
										touch := touchActive || event.Pointer == ui.PointerTouch
										if touch && mode != TouchModeBrush {
											// Single-finger pan when zoomed in Tap/RowCol mode (wells never swallow drags).
											handleZoomPanPointer(st, event)
											return
										}
										brushExclusive := touch && mode == TouchModeBrush
										if event.Kind == ui.PointerPress && event.Button != 0 {
											return
										}
										maxX := float32(cols)*cellW + float32(max(0, cols-1))*gap
										maxY := float32(rows)*cellH + float32(max(0, rows-1))*gap
										gridBounds := ui.Rect{X: 0, Y: 0, W: maxX, H: maxY}
										arb := st.EnsureArbiter()
										dragKey := fmt.Sprintf("uikit-plate-%dx%d", rows, cols)
										switch event.Kind {
										case ui.PointerPress:
											pt := cellPt(event.X, event.Y)
											st.suppressClick = false
											st.pointerDown = true
											st.pointerStart = ui.Point{X: event.X, Y: event.Y}
											st.dragStart, st.dragLast = pt, pt
											st.dragging = false
											st.additive = touch || event.Mods&(ui.Shift|ui.Cmd) != 0
											st.baseSelected = append(st.baseSelected[:0], props.SelectedIDs...)
											savedBase := append([]string(nil), st.baseSelected...)
											st.dragBlockID = dragKey
											st.dragRestoreFn = func() {
												notify(append([]string(nil), savedBase...))
											}
											arb.TryAcquireInner(
												dragKey,
												vizui.InnerGestureMarquee,
												pt.X, pt.Y,
												gridBounds,
												func() {
													st.CancelActiveDrag()
												},
												func(fwd ui.PointerEvent) {
													if !st.pointerDown {
														return
													}
													clamped := clampGridPt(ui.Point{X: fwd.X, Y: fwd.Y})
													switch fwd.Kind {
													case ui.PointerMove:
														st.dragging = true
														st.dragLast = clamped
														applyMarquee()
													case ui.PointerRelease:
														st.pointerDown = false
														if st.dragging {
															st.dragLast = clamped
															applyMarquee()
															if touch {
																mygo.Haptics.Selection()
															}
															st.suppressClick = true
														}
														st.dragging = false
														st.baseSelected = nil
														st.dragRestoreFn = nil
														st.dragBlockID = ""
													case ui.PointerCancel:
														st.CancelActiveDrag()
													}
												},
											)
										case ui.PointerMove:
											if !st.pointerDown {
												return
											}
											dx, dy := event.X-st.pointerStart.X, event.Y-st.pointerStart.Y
											if !st.dragging {
												if dx > -3 && dx < 3 && dy > -3 && dy < 3 {
													return
												}
												st.dragging = true
											}
											pt := cellPt(event.X, event.Y)
											st.dragLast = pt
											arb.UpdateMove(ui.PointerEvent{Kind: ui.PointerMove, X: pt.X, Y: pt.Y})
											applyMarquee()
										case ui.PointerRelease, ui.PointerCancel:
											canceled := event.Kind == ui.PointerCancel
											if !st.pointerDown {
												if canceled {
													st.CancelActiveDrag()
												}
												return
											}
											st.pointerDown = false
											if !st.dragging {
												st.baseSelected = nil
												st.dragRestoreFn = nil
												st.dragBlockID = ""
												arb.Release(dragKey)
												if brushExclusive && !canceled {
													mygo.Haptics.Selection()
													next := nextSelection(selected, id, true)
													out := make([]string, 0, len(next))
													for k := range next {
														out = append(out, k)
													}
													notify(out)
												}
												return
											}
											if canceled {
												restore := st.dragRestoreFn
												st.dragging = false
												st.suppressClick = true
												st.baseSelected = nil
												st.dragRestoreFn = nil
												st.dragBlockID = ""
												arb.CancelAll("pointer_cancel")
												if restore != nil {
													restore()
												}
											} else {
												st.dragLast = cellPt(event.X, event.Y)
												applyMarquee()
												if touch {
													mygo.Haptics.Selection()
												}
												st.dragging = false
												st.suppressClick = true
												st.baseSelected = nil
												st.dragRestoreFn = nil
												st.dragBlockID = ""
												arb.Release(dragKey)
											}
										}
									}
									btn.OnPointer(handleBrushPointer)
									if props.ContextMenu != nil {
										craft.ContextMenu(t.Tokens, btn, props.ContextMenu)
									}
									btn.OnPointerMove(func(x, y float32) {
										if !st.pointerDown {
											return
										}
										handleBrushPointer(ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y})
									})
									btn.OnClick(func() {
										if st.dragging || st.suppressClick {
											st.suppressClick = false
											return
										}
										mode := activeMode
										if props.TouchMode != nil {
											mode = *props.TouchMode
										}
										if touchActive {
											mygo.Haptics.Selection()
											switch mode {
											case TouchModeRowCol:
												if st.RowColAxis == "col" {
													toggleBatchSelection(colWellIDs(cIdx))
												} else {
													toggleBatchSelection(rowWellIDs(rIdx))
												}
											default:
												next := nextSelection(selected, id, true)
												out := make([]string, 0, len(next))
												for k := range next {
													out = append(out, k)
												}
												notify(out)
											}
										} else {
											next := nextSelection(selected, id, ui.Current().Modifiers()&(ui.Shift|ui.Cmd) != 0)
											out := make([]string, 0, len(next))
											for k := range next {
												out = append(out, k)
											}
											notify(out)
										}
									})
								}
							})
						}
					})
				})
				if isSingleDish {
					gridBox.Draw(func(p *ui.Painter, r ui.Rect) {
						drawDishRim(p, r.X+dishPadH+leftLabel+gap, r.Y+dishPadV+topLabel+gap)
					})
				}
				gridBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if !st.dragging {
						return
					}
					ox := r.X + dishPadH + leftLabel + gap
					oy := r.Y + dishPadV + topLabel + gap
					x0, y0 := ox+st.dragStart.X, oy+st.dragStart.Y
					x1, y1 := ox+st.dragLast.X, oy+st.dragLast.Y
					if x0 > x1 {
						x0, x1 = x1, x0
					}
					if y0 > y1 {
						y0, y1 = y1, y0
					}
					mr := ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
					p.Fill(mr, t.Accent.Alpha(.14), 2)
					p.Border(mr, t.Accent, 1, 2)
				})

				gridBox.OnPointer(func(ev ui.PointerEvent) {
					if !st.pointerDown && !st.dragging && ev.Kind != ui.PointerCancel {
						return
					}
					if ev.Kind == ui.PointerMove || ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel {
						relEv := ev
						relEv.X = ev.X - (dishPadH + leftLabel + gap)
						relEv.Y = ev.Y - (dishPadV + topLabel + gap)
						st.HandleOutOfBoundsPointer(relEv)
					}
				})
				gridBox.OnHover(func(in bool) {
					if in && st.hoverWell != "" {
						st.stickyHoverWell = st.hoverWell
					} else if !in {
						st.stickyHoverWell = ""
					}
				})
			}
			if props.FullscreenSheet {
				buildInteractiveGrid()
			} else {
				gridScrollSt := ui.NewScrollState()
				gridScroll := ui.ScrollView().Key(fmt.Sprintf("plate-grid-scroll-%dx%d", rows, cols)).
					Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).
					TrackScroll(gridScrollSt)
				ui.Untrack(func() struct{} {
					theme.ApplyEdgeFadeX(gridScroll, t, gridScrollSt.X() > 2, gridScrollSt.MaxX() > 2 && gridScrollSt.X() < gridScrollSt.MaxX()-2)
					return struct{}{}
				})
				gridScroll.Children(func() {
					ui.Row().Style(style.MinWidth(style.Fill), style.Justify(style.Center), style.Padding(0, 0, float32(t.Spacing8), 0)).Children(buildInteractiveGrid)
				})
			}

			// UI-02: Single concise bottom status/hover bar strictly below the dish rim.
			if !props.HideFooter {
				catCounts := CountWellCategories(props.Wells, props.Roles, rows, cols, props.OuterRingPBS || st.OuterRingPBS)
				assignedCount := catCounts.Assigned
				allocText := FormatWellSummaryText(catCounts, rows*cols)
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.MinHeight(float32(t.Spacing24)), style.Padding(0, float32(t.Spacing8)), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
					ui.Text(allocText).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
					hoverText, hoverColor := "", t.TextMuted
					if st.stickyHoverWell != "" {
						hoverText, hoverColor = formatPlateSuperLabel(wellHoverSummary(props, st.stickyHoverWell)), t.Text
					} else if assignedCount == 0 {
						if touchActive && activeMode != TouchModeBrush {
							hoverText = "拖拽平移 · 点选单孔"
						} else {
							hoverText = "点击或拖拽框选"
						}
					}
					if hoverText != "" {
						ui.Box().Style(style.Width(1), style.Height(float32(t.Spacing12)), style.Background(t.Border))
						ui.Text(hoverText).Style(style.FontSize(labelSize), style.TextColor(hoverColor), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					}
				})
			}
			return
		}

		dilByCol := map[int]DilutionColumn{}
		if props.DilutionFlow != nil {
			for _, dc := range props.DilutionFlow.Columns {
				dilByCol[dc.ColIndex] = dc
			}
		}
		dilActiveRows := 0
		if props.DilutionFlow != nil {
			dilActiveRows = props.DilutionFlow.ActiveRows
			if dilActiveRows <= 0 {
				dilActiveRows = rows
			}
		}

		drawPlateText := func(p *ui.Painter, x, y float32, str string, sz float32, col style.Color) {
			p.Text(p.ShapeText(str, style.FontSize(sz), 0), x, y, col)
		}
		buildReadOnlyCanvas := func() {
			canvas := ui.Box().Style(style.Width(width), style.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
				gx0 := r.X + leftLabel + dishPad
				gy0 := r.Y + dilHeaderH + topLabel + dishPad
				drawDishRim(p, gx0, gy0)
				if dilHeaderH > 0 && props.DilutionFlow != nil && len(props.DilutionFlow.Columns) > 0 {
					minCol, maxCol := cols, -1
					for colIdx := range dilByCol {
						if colIdx >= 0 && colIdx < cols {
							if colIdx < minCol {
								minCol = colIdx
							}
							if colIdx > maxCol {
								maxCol = colIdx
							}
						}
					}
					if props.DilutionFlow.TransferLabel != "" && minCol <= maxCol {
						spanX0 := gx0 + float32(minCol)*(cellW+gap)
						spanX1 := gx0 + float32(maxCol)*(cellW+gap) + cellW
						banner := fmt.Sprintf("排枪逐列混匀移液 %s →", props.DilutionFlow.TransferLabel)
						bfSize := labelSize - 1
						if bfSize < 9.5 {
							bfSize = 9.5
						}
						bw := estimatedBadgeWidth(banner, bfSize)
						bx := spanX0 + (spanX1-spanX0-bw)/2
						if bx < gx0 {
							bx = gx0
						}
						drawPlateText(p, bx, r.Y+dishPad+1, banner, bfSize, t.Accent)
					}
					hdrY := r.Y + dishPad + float32(t.Spacing16) + 2
					for col := 0; col < cols; col++ {
						dc, ok := dilByCol[col]
						if !ok || dc.Header == "" {
							continue
						}
						hf := labelSize - 1.5
						if hf < 8.5 {
							hf = 8.5
						}
						hw := estimatedBadgeWidth(dc.Header, hf)
						maxAllow := cellW + gap - 1
						if hw > maxAllow && hw > 0 {
							hf *= maxAllow / hw
							if hf < 7.5 {
								hf = 7.5
							}
							hw = estimatedBadgeWidth(dc.Header, hf)
						}
						cx := gx0 + float32(col)*(cellW+gap) + (cellW-hw)/2
						colInk := t.Text
						if col == minCol {
							colInk = t.Accent
						}
						drawPlateText(p, cx, hdrY, dc.Header, hf, colInk)
						if _, hasNext := dilByCol[col+1]; hasNext && col+1 < cols {
							ax0 := gx0 + float32(col)*(cellW+gap) + cellW + 0.5
							ax1 := gx0 + float32(col+1)*(cellW+gap) - 0.5
							ay := gy0 + float32(dilActiveRows)*(cellH+gap)/2 - gap/2
							if ax1 > ax0+1 {
								arrow := &ui.Path{}
								arrow.MoveTo(ax0, ay)
								arrow.LineTo(ax1, ay)
								arrow.MoveTo(ax1-2.2, ay-2.0)
								arrow.LineTo(ax1, ay)
								arrow.LineTo(ax1-2.2, ay+2.0)
								p.StrokePath(arrow, 1.3, t.Accent.Alpha(0.85))
							}
						}
					}
				}
				for col := 0; col < cols; col++ {
					cx := gx0 + float32(col)*(cellW+gap) + cellW/2 - float32(t.Spacing4)*0.8
					drawPlateText(p, cx, r.Y+dilHeaderH+dishPad+float32(t.Spacing4)*0.4, fmt.Sprintf("%d", col+1), labelSize, t.TextMuted)
				}
				for row := 0; row < rows; row++ {
					ry := gy0 + float32(row)*(cellH+gap) + (cellH-labelSize)*0.42
					drawPlateText(p, r.X+dishPad+float32(t.Spacing4), ry, rowLabel(row), labelSize, t.TextMuted)
					for col := 0; col < cols; col++ {
						id := wellID(row, col)
						x := gx0 + float32(col)*(cellW+gap)
						y := gy0 + float32(row)*(cellH+gap)
						wr := ui.Rect{X: x, Y: y, W: cellW, H: cellH}
						well, assigned := props.Wells[id]
						role := effectiveRole(well, id, props.Roles)
						isPBS := props.OuterRingPBS && IsOuterRingWell(id, rows, cols) || IsPBSBarrierWell(well, role)
						isExcluded := props.ExcludedIDs[id]
						fill := WellFillColor(props, well, assigned, role, dark, t)
						if isPBS && !isExcluded {
							fill = t.Canvas
						} else if isExcluded {
							fill = t.Danger.Alpha(0.06)
						} else if assigned {
							if dc, ok := dilByCol[col]; ok && row < dilActiveRows && dc.Alpha > 0 {
								targetHue := fill
								if targetHue == t.Canvas || targetHue == t.Elevated {
									targetHue = t.Accent
								}
								fill = t.Elevated.Mix(targetHue, dc.Alpha)
							}
						}
						radius := wellRadius()
						p.Fill(wr, fill, radius)
						strokeCol := t.Border
						strokeWidth := float32(1)
						if isDishMatrix {
							strokeCol = t.BorderStrong
							strokeWidth = 1.5
						}
						if isPBS && !isExcluded {
							strokeCol = t.BorderSubtle
						} else if isExcluded {
							strokeCol = t.Danger
							strokeWidth = 1.5
						} else if assigned && (len(well.Factors) > 0 || well.SampleID != "") && !props.Blind {
							strokeCol = fill.Mix(t.Text, 0.28)
						}
						p.Border(wr, strokeCol, strokeWidth, radius)
						if isPBS && !isExcluded {
							drawPBSBarrierOverlay(p, wr, t)
						}
						if isDishMatrix && cellW >= 24 {
							inset := float32(3.5)
							innerRect := ui.Rect{X: x + inset, Y: y + inset, W: cellW - inset*2, H: cellH - inset*2}
							p.Border(innerRect, strokeCol.Alpha(0.42), 1, innerRect.W/2)
						}
						ink := contrastInkForFill(fill, assigned && !isPBS && !isExcluded, t)
						if !props.Blind && assigned && !isPBS && !isExcluded && well.SampleID != "" && len(well.Factors) > 0 && well.Replicate > 0 && cellW >= 20 {
							inner := ui.Rect{X: x + 2.5, Y: y + 2.5, W: cellW - 5, H: cellH - 5}
							innerR := radius - 2.5
							if innerR < 2 {
								innerR = 2
							}
							p.Border(inner, ink.Alpha(.38), 1, innerR)
						}
						if isExcluded {
							drawExcludedWellOverlay(p, wr, t)
						} else if isPBS {
							// Clean monochrome dashed ring + center dot drawn above
						} else if well.Ambiguous {
							fontPx := labelSize * 0.9
							drawPlateText(p, x+(cellW-fontPx*0.4)/2, y+(cellH-fontPx)*0.44, "!", fontPx, ink)
						} else if !props.Blind && assigned {
							badge := wellGlyphAdaptive(props, well, role, cellW)
							fontPx := labelSize * 0.72
							if cellW >= 40 {
								fontPx = labelSize * 0.88
							} else if len([]rune(badge)) == 1 {
								fontPx = labelSize * 0.84
							}
							if badge != "" && (len([]rune(badge)) == 1 || wellGlyphFitsCircle(badge, fontPx, cellW)) {
								glyphW := estimatedBadgeWidth(badge, fontPx)
								if maxW := cellW - 6; glyphW > maxW && maxW > 4 {
									fontPx *= maxW / glyphW
									if fontPx < 7.5 {
										fontPx = 7.5
									}
									glyphW = estimatedBadgeWidth(badge, fontPx)
								}
								tx := x + (cellW-glyphW)/2
								ty := y + (cellH-fontPx)*0.42
								if tx < x+2 {
									tx = x + 2
								}
								drawPlateText(p, tx, ty, badge, fontPx, ink)
							}
						} else if roleBadge := roleShort(role); roleBadge != "" {
							fontPx := labelSize * 0.78
							if len([]rune(roleBadge)) == 1 || wellGlyphFitsCircle(roleBadge, fontPx, cellW) {
								gw := estimatedBadgeWidth(roleBadge, fontPx)
								drawPlateText(p, x+(cellW-gw)/2, y+(cellH-fontPx)*0.44, roleBadge, fontPx, t.Text)
							}
						}
						if selected[id] {
							selCol := t.Accent
							selW := float32(2)
							if dark {
								selCol = t.Accent.Mix(t.Text, 0.35)
								selW = 2.5
							}
							p.Border(wr, selCol, selW, radius)
						}
					}
				}
				if !mini {
					hudY := gy0 + gridH + dishPad + float32(t.Spacing8)
					if lastHoverWell != "" {
						drawPlateText(p, r.X+leftLabel, hudY+float32(t.Spacing12), wellHoverSummary(props, lastHoverWell), labelSize, t.Text)
					} else if len(props.Wells) == 0 {
						drawPlateText(p, r.X+leftLabel, hudY+float32(t.Spacing12), "尚无计划孔位分配", labelSize, t.TextMuted)
					}
				}
			})
			if !mini {
				canvas.HitTest(func(x, y float32, r ui.Rect) bool {
					lastHoverWell = ""
					gx := x - (r.X + leftLabel + dishPad)
					gy := y - (r.Y + dilHeaderH + topLabel + dishPad)
					if gx < 0 || gy < 0 {
						return false
					}
					col := int(gx / (cellW + gap))
					row := int(gy / (cellH + gap))
					if col < 0 || col >= cols || row < 0 || row >= rows {
						return false
					}
					cx := gx - float32(col)*(cellW+gap)
					cy := gy - float32(row)*(cellH+gap)
					if cx > cellW || cy > cellH {
						return false
					}
					lastHoverWell = wellID(row, col)
					return true
				})
			}
		}
		if mini {
			buildReadOnlyCanvas()
		} else {
			roScrollSt := ui.NewScrollState()
			roScroll := ui.ScrollView().Key(fmt.Sprintf("plate-ro-scroll-%dx%d", rows, cols)).
				Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0)).
				TrackScroll(roScrollSt)
			ui.Untrack(func() struct{} {
				theme.ApplyEdgeFadeX(roScroll, t, roScrollSt.X() > 2, roScrollSt.MaxX() > 2 && roScrollSt.X() < roScrollSt.MaxX()-2)
				return struct{}{}
			})
			roScroll.Children(func() {
				ui.Row().Style(style.MinWidth(style.Fill), style.Justify(style.Center), style.Padding(0, 0, float32(t.Spacing8), 0)).Children(buildReadOnlyCanvas)
			})
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(legendOrder) > 0 && !props.HideLegend {
			// TODO(mygo 1.0): .Gap(float32(t.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Wrap(true), style.Gap(float32(t.Spacing8)), style.Align(style.Center)).Children(func() {
				for _, label := range legendOrder {
					// TODO(mygo 1.0): .Gap(float32(t.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Gap(float32(t.Spacing4)), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .Radius(float32(t.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(legendColors[label]) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(t.Spacing8)), style.Height(float32(t.Spacing8)), style.Radius(float32(t.ControlRadius)), style.Background(legendColors[label]))
						// TODO(mygo 1.0): .FontSize(labelSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%s %d", label, legendCounts[label]).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
					})
				}
			})
		}
		if !mini && !props.HideFooter {
			roCounts := CountWellCategories(props.Wells, props.Roles, rows, cols, props.OuterRingPBS)
			roText := FormatWellSummaryText(roCounts, rows*cols) + " · 悬停查看分组与样本明细"
			ui.Text(roText).
				Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.FontFeatures("tnum")).
				ContentTransition(theme.NumericRoll(false))
		}
	})
}

func estimatedBadgeWidth(badge string, fontPx float32) float32 {
	var units float32
	for _, r := range badge {
		if r > 0x7f {
			units += 1.0
		} else {
			units += 0.56
		}
	}
	return units * fontPx
}

func wellHoverSummary(props Props, id string) string {
	well, assigned := props.Wells[id]
	role := effectiveRole(well, id, props.Roles)
	parts := []string{id}
	switch {
	case !assigned:
		parts = append(parts, "未分配")
	case well.Ambiguous:
		parts = append(parts, "分配冲突", well.Timepoint)
	case props.Blind:
		parts = append(parts, "盲态编号")
		if well.Replicate > 0 {
			parts = append(parts, fmt.Sprintf("复孔 #%d", well.Replicate))
		}
		if well.Timepoint != "" {
			parts = append(parts, well.Timepoint)
		}
	default:
		if well.Group != "" {
			if gl := strings.TrimSpace(props.GroupLabels[well.Group]); gl != "" {
				parts = append(parts, gl)
			} else {
				parts = append(parts, well.Group)
			}
		}
		if well.SampleID != "" {
			parts = append(parts, "样本 "+well.SampleID)
		}
		if len(well.Factors) > 0 {
			fdims := make([]string, 0, len(well.Factors))
			for dk := range well.Factors {
				fdims = append(fdims, dk)
			}
			sort.Strings(fdims)
			for _, dk := range fdims {
				parts = append(parts, dk+"="+well.Factors[dk])
			}
		}
		if well.Replicate > 0 {
			parts = append(parts, fmt.Sprintf("复孔 #%d", well.Replicate))
		}
		if rl := RoleLabel(role); rl != "" && role != "" && role != "sample" {
			parts = append(parts, rl)
		}
		if well.Timepoint != "" {
			parts = append(parts, well.Timepoint)
		}
	}
	if props.ExcludedIDs[id] {
		parts = append(parts, "已剔除孔")
	}
	return strings.Join(parts, " · ")
}

func effectiveRole(well WellState, id string, roles map[string]string) string {
	if well.Role != "" {
		return strings.ToLower(strings.TrimSpace(well.Role))
	}
	if roles != nil {
		return strings.ToLower(strings.TrimSpace(roles[id]))
	}
	return ""
}

// RoleLabel returns the researcher-facing Chinese label for a well role (zero raw English enums).
func RoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "sample", "treatment":
		return "常规样本"
	case "blank":
		return "空白对照"
	case "edge_pbs", "pbs_barrier", "pbs":
		return "外圈 PBS"
	case "ntc":
		return "无模板对照"
	case "standard":
		return "标准品"
	case "positive_control":
		return "阳性对照"
	case "negative_control":
		return "阴性对照"
	case "vehicle", "control":
		return "溶剂对照"
	case "":
		return ""
	default:
		return "未指定角色"
	}
}

// WellFillColor computes the circle fill color according to active ColorBy mode.
func WellFillColor(props Props, well WellState, assigned bool, role string, dark bool, t theme.Tokens) style.Color {
	if !assigned {
		return t.Canvas
	}
	if well.Ambiguous {
		return t.Warning
	}
	if props.Blind {
		return t.BorderStrong
	}
	scale := buildFactorColorScale(props, dark, t)
	switch strings.ToLower(strings.TrimSpace(props.ColorBy)) {
	case "sample":
		if strings.TrimSpace(well.SampleID) != "" {
			return theme.CategoricalColor("sample:"+well.SampleID, dark)
		}
		return t.Elevated
	case "factor":
		if props.FactorKey != "" && well.Factors != nil {
			if val := strings.TrimSpace(well.Factors[props.FactorKey]); val != "" {
				if scale != nil {
					if c, ok := scale.colors[val]; ok {
						return c
					}
				}
				return theme.CategoricalColor(props.FactorKey+":"+val, dark)
			}
		}
		return t.Elevated
	case "replicate":
		if well.Replicate > 0 {
			palette := theme.CategoricalPalette(dark)
			return palette[(well.Replicate-1)%len(palette)]
		}
		return t.Elevated
	case "role":
		r := role
		if r == "" {
			r = "sample"
		}
		return theme.WellRoleColor(r, dark)
	default:
		return GroupColorIndexed(well.Group, props.GroupIndex, dark)
	}
}

func wellLegendCategory(props Props, well WellState, role string, dark bool, t theme.Tokens) (string, style.Color) {
	return wellLegendCategoryWithScale(props, well, role, dark, t, buildFactorColorScale(props, dark, t))
}

func wellLegendCategoryWithScale(props Props, well WellState, role string, dark bool, t theme.Tokens, scale *factorColorScale) (string, style.Color) {
	if props.Blind {
		return "盲态孔位", t.BorderStrong
	}
	switch strings.ToLower(strings.TrimSpace(props.ColorBy)) {
	case "sample":
		if s := strings.TrimSpace(well.SampleID); s != "" {
			return s, theme.CategoricalColor("sample:"+s, dark)
		}
		return "未标样本", t.Elevated
	case "factor":
		if props.FactorKey != "" && well.Factors != nil {
			if v := strings.TrimSpace(well.Factors[props.FactorKey]); v != "" {
				if scale != nil {
					if c, ok := scale.colors[v]; ok {
						return v, c
					}
				}
				return v, theme.CategoricalColor(props.FactorKey+":"+v, dark)
			}
		}
		return "未标因子", t.Elevated
	case "replicate":
		if well.Replicate > 0 {
			palette := theme.CategoricalPalette(dark)
			return fmt.Sprintf("复孔 #%d", well.Replicate), palette[(well.Replicate-1)%len(palette)]
		}
		return "未标复孔", t.Elevated
	case "role":
		r := role
		if r == "" {
			r = "sample"
		}
		return RoleLabel(r), theme.WellRoleColor(r, dark)
	default:
		if well.Group == "" {
			return "", style.Color{}
		}
		display := well.Group
		if gl := strings.TrimSpace(props.GroupLabels[well.Group]); gl != "" {
			display = gl
		}
		return display, GroupColorIndexed(well.Group, props.GroupIndex, dark)
	}
}

func wellGlyph(props Props, well WellState, role string) string {
	return wellGlyphAdaptive(props, well, role, 26)
}

func wellGlyphFitsCircle(glyph string, fontPx, cellW float32) bool {
	if strings.TrimSpace(glyph) == "" || cellW <= 0 {
		return false
	}
	return estimatedBadgeWidth(glyph, fontPx)*1.05 <= cellW*0.72
}

func isNumericTokenOnly(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	dots := 0
	digits := 0
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.':
			dots++
			if dots > 1 || i == len(s)-1 {
				return false
			}
		case i == 0 && (r == '+' || r == '-'):
		default:
			return false
		}
	}
	return digits > 0
}

func extractNumericConcentration(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	end := 0
	dots := 0
	digits := 0
	for end < len(s) {
		ch := s[end]
		if ch >= '0' && ch <= '9' {
			digits++
			end++
			continue
		}
		if ch == '.' && dots == 0 {
			dots++
			end++
			continue
		}
		if end == 0 && (ch == '+' || ch == '-') {
			end++
			continue
		}
		break
	}
	if digits == 0 {
		return "", false
	}
	token := strings.TrimSuffix(s[:end], ".")
	if token == "" || token == "+" || token == "-" {
		return "", false
	}
	if !isNumericTokenOnly(token) {
		return "", false
	}
	return token, true
}

func fitNumericBadgeFont(badge string, cellW, maxFont, minFont float32) (float32, bool) {
	if cellW <= 0 || strings.TrimSpace(badge) == "" {
		return 0, false
	}
	maxAllow := cellW * 0.80
	est := estimatedBadgeWidth(badge, maxFont)
	if est <= maxAllow {
		return maxFont, true
	}
	if est <= 0 {
		return 0, false
	}
	scaled := maxFont * (maxAllow / est)
	if scaled < minFont {
		return 0, false
	}
	return scaled, true
}

func wellGlyphAdaptive(props Props, well WellState, role string, cellW float32) string {
	normRole := strings.ToLower(strings.TrimSpace(role))
	if normRole == "blank" {
		return "B"
	}
	maxRunes := 3
	baseFont := float32(12) * 0.72
	if cellW >= 44 {
		maxRunes = 7
		baseFont = float32(12) * 0.82
	} else if cellW >= 38 {
		maxRunes = 6
		baseFont = float32(12) * 0.86
	}
	fitOrEmpty := func(cand string) string {
		if cand == "" {
			return ""
		}
		if len([]rune(cand)) == 1 || wellGlyphFitsCircle(cand, baseFont, cellW) {
			return cand
		}
		return ""
	}
	// Preserve full numeric concentration tokens (e.g. "12.5", "0.78") instead of slicing to "12." / "0.7".
	fitFactorOrTag := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return ""
		}
		if numTok, ok := extractNumericConcentration(raw); ok {
			if len([]rune(raw)) <= maxRunes && wellGlyphFitsCircle(raw, baseFont, cellW) {
				return raw
			}
			if wellGlyphFitsCircle(numTok, baseFont, cellW) {
				return numTok
			}
			if cellW >= 36 {
				if _, fits := fitNumericBadgeFont(numTok, cellW, baseFont, 9); fits {
					return numTok
				}
			}
			// Never fall through to compactTag and slice "12.5" -> "12." or "0.78" -> "0.7".
			return ""
		}
		return fitOrEmpty(compactTag(raw, maxRunes))
	}
	// Do not stamp control role glyphs over colored wells that already belong to a group;
	// keep ungrouped controls (e.g. "NC") and explicit NTC/Standard markers cleanly legible.
	if well.Group == "" || normRole == "ntc" || normRole == "standard" {
		if rs := roleShort(normRole); rs != "" {
			return fitOrEmpty(rs)
		}
	}
	switch strings.ToLower(strings.TrimSpace(props.ColorBy)) {
	case "replicate":
		if well.Replicate > 0 {
			return fmt.Sprintf("#%d", well.Replicate)
		}
	case "sample":
		if s := strings.TrimSpace(well.SampleID); s != "" {
			return fitFactorOrTag(s)
		}
	case "factor":
		if props.FactorKey != "" && well.Factors != nil {
			if v := strings.TrimSpace(well.Factors[props.FactorKey]); v != "" {
				return fitFactorOrTag(v)
			}
		}
	default:
		if cellW >= 38 {
			if s := strings.TrimSpace(well.SampleID); s != "" {
				return fitFactorOrTag(s)
			}
			if well.Group != "" {
				lbl := well.Group
				if gl := strings.TrimSpace(props.GroupLabels[well.Group]); gl != "" {
					lbl = gl
				}
				return fitOrEmpty(compactTag(strings.TrimPrefix(lbl, "g-"), maxRunes))
			}
		}
		if well.Replicate > 0 {
			return fmt.Sprintf("%d", well.Replicate)
		}
	}
	return ""
}

func compactTag(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"cDNA-", "sample-", "Std-"} {
		if strings.HasPrefix(s, prefix) && len(s) > len(prefix) {
			s = strings.TrimPrefix(s, prefix)
			break
		}
	}
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	// Preserve trailing identifier (e.g. "Donor-1" -> "Don-1" instead of "Donor-")
	if maxRunes >= 4 {
		last := rs[len(rs)-1]
		if unicode.IsDigit(last) {
			// Find contiguous trailing digits (and optional short separator like '-').
			tailStart := len(rs) - 1
			for tailStart > 0 && unicode.IsDigit(rs[tailStart-1]) {
				tailStart--
			}
			tail := rs[tailStart:]
			if len(tail) <= 2 && maxRunes-len(tail)-1 >= 2 {
				return string(rs[:maxRunes-len(tail)-1]) + "·" + string(tail)
			}
		}
	}
	return string(rs[:maxRunes])
}

func contrastInkForFill(fill style.Color, assigned bool, t theme.Tokens) style.Color {
	if !assigned || fill.A == 0 {
		return t.Text
	}
	lum := (0.299*float64(fill.R) + 0.587*float64(fill.G) + 0.114*float64(fill.B)) / 255.0
	if lum > 0.54 {
		return theme.TokensFor(theme.PresetPaper, false, false).Text
	}
	return theme.TokensFor(theme.PresetPaper, true, false).Text
}

func roleShort(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "blank":
		return "B"
	case "positive_control":
		return "+"
	case "negative_control":
		return "NC"
	case "standard":
		return "S"
	case "vehicle":
		return "V"
	case "ntc":
		return "N"
	default:
		return ""
	}
}

// formatPlateSuperLabel prettifies scientific powers (10^-3 -> 10⁻³) and UCUM Cel -> °C
// inside plate legend/hover labels without importing asterdoc.
func formatPlateSuperLabel(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, " Cel", " °C")
	if !strings.Contains(s, "^") {
		return s
	}
	var out strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '^' && i+1 < len(rs) {
			j := i + 1
			if rs[j] == '{' {
				end := j + 1
				for end < len(rs) && rs[end] != '}' {
					end++
				}
				if end < len(rs) {
					if sup, ok := plateToSup(string(rs[j+1 : end])); ok {
						out.WriteString(sup)
						i = end
						continue
					}
				}
			}
			end := j
			if end < len(rs) && (rs[end] == '-' || rs[end] == '+') {
				end++
			}
			for end < len(rs) && unicode.IsDigit(rs[end]) {
				end++
			}
			if end > j {
				if sup, ok := plateToSup(string(rs[j:end])); ok {
					out.WriteString(sup)
					i = end - 1
					continue
				}
			}
		}
		out.WriteRune(rs[i])
	}
	return out.String()
}

func plateToSup(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '0':
			b.WriteRune('⁰')
		case '1':
			b.WriteRune('¹')
		case '2':
			b.WriteRune('²')
		case '3':
			b.WriteRune('³')
		case '4':
			b.WriteRune('⁴')
		case '5':
			b.WriteRune('⁵')
		case '6':
			b.WriteRune('⁶')
		case '7':
			b.WriteRune('⁷')
		case '8':
			b.WriteRune('⁸')
		case '9':
			b.WriteRune('⁹')
		case '-':
			b.WriteRune('⁻')
		case '+':
			b.WriteRune('⁺')
		default:
			return "", false
		}
	}
	return b.String(), true
}

// RenderCompactSummaryCard renders a mobile-friendly summary card with plate geometry,
// a proportional group color bar, well counts, and a full-width action button.
func RenderCompactSummaryCard(

	props Props,
	rows, cols int,
	legend []LegendItem,
	selected map[string]bool,
	onOpen func(),
) {
	c := ui.Current()
	th := ui.Untrack(c.Theme)
	t := theme.GetTokens(th)
	dark := th != nil && th.Dark
	totalWells := rows * cols
	catCounts := CountWellCategories(props.Wells, props.Roles, rows, cols, props.OuterRingPBS)
	assignedWells, pbsCount := catCounts.Assigned, catCounts.EdgePBS
	geomLabel := plateGeometryLabel(rows, cols, props.Topology)

	outerAttrs := []style.Attr{style.Width(style.Fill), style.Gap(float32(t.Spacing12))}
	if !props.CompactEmbedded {
		outerAttrs = append(outerAttrs, style.Padding(float32(t.Spacing12)), style.Radius(float32(t.PanelRadius)), style.Background(t.Elevated), style.BorderWidth(1), style.BorderColor(t.Border))
	}
	ui.Column().Style(outerAttrs...).Children(func() {
		if !props.CompactEmbedded || len(selected) > 0 || pbsCount > 0 || catCounts.Blank > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
				if !props.CompactEmbedded {
					components.Badge(geomLabel, components.BadgeAccent)
					if catCounts.Blank == 0 && pbsCount == 0 {
						ui.Textf("已排 %d / %d 孔", assignedWells, totalWells).
							Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
							ContentTransition(theme.NumericRoll(false))
					} else if catCounts.Blank == 0 && pbsCount > 0 {
						ui.Textf("已排 %d / %d 孔 · %d 孔 PBS 外圈封闭", assignedWells, totalWells, pbsCount).
							Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
							ContentTransition(theme.NumericRoll(false))
					} else if catCounts.Blank > 0 && pbsCount == 0 {
						ui.Textf("已排 %d / %d 孔 · 空白对照 %d", assignedWells, totalWells, catCounts.Blank).
							Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
							ContentTransition(theme.NumericRoll(false))
					} else {
						ui.Textf("已排 %d / %d 孔 · %s", assignedWells, totalWells, FormatWellSummaryText(catCounts, totalWells)).
							Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
							ContentTransition(theme.NumericRoll(false))
					}
				} else if catCounts.Blank == 0 && pbsCount > 0 {
					ui.Textf("%d 孔 PBS 外圈封闭", pbsCount).
						Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
						ContentTransition(theme.NumericRoll(false))
				} else if pbsCount > 0 || catCounts.Blank > 0 {
					ui.Text(FormatWellSummaryText(catCounts, totalWells)).
						Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted)).
						ContentTransition(theme.NumericRoll(false))
				}
				_ = assignedWells
				if len(selected) > 0 {
					ui.Row().Style(style.Padding(float32(t.Spacing4)*0.5, float32(t.Spacing8)), style.Radius(float32(t.PillRadius)), style.Background(t.AccentSoftBg), style.BorderWidth(1), style.BorderColor(t.BorderSelected), style.Align(style.Center)).Children(func() {
						ui.Textf("已选 %d 孔", len(selected)).
							Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(t.Accent), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
					})
				}
			})
		}

		// Real compact 2D spatial plate preview shared with AsterCore/vizui
		wellGroups := map[string]string{}
		grpColors := map[string]style.Color{}
		seenGrp := map[string]bool{}
		var grpOrder []string
		for coord, ws := range props.Wells {
			nc := strings.ToUpper(strings.TrimSpace(coord))
			if _, _, ok := wellPosition(nc, rows, cols); !ok {
				continue
			}
			if ws.Group != "" {
				wellGroups[nc] = ws.Group
				if !seenGrp[ws.Group] {
					seenGrp[ws.Group] = true
					grpOrder = append(grpOrder, ws.Group)
					grpColors[ws.Group] = GroupColorIndexed(ws.Group, props.GroupIndex, dark)
				}
			}
		}
		sort.Strings(grpOrder)
		miniWrap := ui.Box().Key("plate-mini-preview-wrap").Style(style.Width(style.Fill))
		miniWrap.Children(func() {
			vizui.RenderCompactPlateCanvas(t.Tokens, vizui.CompactPlateSpec{
				Rows:        rows,
				Cols:        cols,
				WellGroup:   wellGroups,
				WellRole:    props.Roles,
				Pinned:      props.PinnedIDs,
				Excluded:    props.ExcludedIDs,
				GroupColors: grpColors,
				GroupOrder:  grpOrder,
				GroupLabels: props.GroupLabels,
				// Outer PBS summary is rendered once in the card header above (no duplicate).
				LegendSummary: "",
			})
		})
		if pbsCount > 0 || len(props.ExcludedIDs) > 0 {
			canvasH := float32(rows)*float32(t.Spacing16) + float32(t.Spacing24)
			if canvasH < float32(t.Spacing48)*2.2 {
				canvasH = float32(t.Spacing48) * 2.2
			}
			if canvasH > float32(t.Spacing48)*4.0 {
				canvasH = float32(t.Spacing48) * 4.0
			}
			miniWrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
				padL := float32(t.Spacing20)
				padT := float32(t.Spacing16)
				padR := float32(t.Spacing8)
				padB := float32(t.Spacing8)
				innerW := r.W - padL - padR
				innerH := canvasH - padT - padB
				if innerW <= 0 || innerH <= 0 {
					return
				}
				cellW := innerW / float32(cols)
				cellH := innerH / float32(rows)
				wellR := cellW * 0.34
				if cellH*0.34 < wellR {
					wellR = cellH * 0.34
				}
				if wellR < 3.0 {
					wellR = 3.0
				}
				for rw := 0; rw < rows; rw++ {
					for col := 0; col < cols; col++ {
						id := wellID(rw, col)
						cx := r.X + padL + (float32(col)+0.5)*cellW
						cy := r.Y + padT + (float32(rw)+0.5)*cellH
						wr := ui.Rect{X: cx - wellR, Y: cy - wellR, W: wellR * 2, H: wellR * 2}
						if props.ExcludedIDs[id] {
							// Paint a crisp danger ring (with slash when large enough, or solid danger dot on dense 384-well mini grids)
							// so excluded wells never collapse into a squished "|" or "—" smudge.
							p.Fill(wr, t.Canvas, wellR)
							p.Fill(wr, t.Danger.Alpha(0.16), wellR)
							p.Border(wr, t.Danger, 1.25, wellR)
							if wellR >= 4.5 {
								d := wellR * 0.56
								slash := &ui.Path{}
								slash.MoveTo(cx-d, cy+d)
								slash.LineTo(cx+d, cy-d)
								p.StrokePath(slash, 1.2, t.Danger)
							} else {
								dotR := float32(1.4)
								p.Fill(ui.Rect{X: cx - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, t.Danger, dotR)
							}
							continue
						}
						ws := props.Wells[id]
						role := effectiveRole(ws, id, props.Roles)
						if !((props.OuterRingPBS && IsOuterRingWell(id, rows, cols)) || IsPBSBarrierWell(ws, role)) {
							continue
						}
						p.Fill(wr, t.Canvas, wellR)
						drawPBSBarrierOverlay(p, wr, t)
					}
				}
			})
		}
		if len(legend) == 0 && pbsCount == 0 {
			ui.Text("尚无孔位分组，打开全屏排板开始点选或涂抹标注").
				Style(style.FontSize(float32(t.TextMeta)), style.TextColor(t.TextMuted))
		}

		components.Button("全屏排板 / 读数", components.ButtonPrimary).
			Style(style.Width(style.Fill), style.MinHeight(float32(t.Spacing48))).
			OnClick(func() {
				mygo.Haptics.Selection()
				if onOpen != nil {
					onOpen()
				}
			})
	})
}

func renderCompactMobileCard(

	props Props,
	rows, cols int,
	legend []LegendItem,
	selected map[string]bool,
	st *InteractionState,
	t theme.Tokens,
) {
	_ = t
	RenderCompactSummaryCard(props, rows, cols, legend, selected, func() {
		if props.OnOpenFullscreen != nil {
			props.OnOpenFullscreen()
		} else if st != nil {
			st.ResetZoom()
			st.MobileSheetOpen = true
			st.EnsureSheetOpen().Set(true)
		}
	})
}

// RenderPanBrushToggle renders a compact Leica 90/10 mode toggle pill ("平移 | 框选")
// defaulting to 平移 (TouchModeTap) so single-finger drags on zoomed mobile plates pan
// instead of accidentally marquee-selecting wells. Taps still select single wells.
func RenderPanBrushToggle(st *InteractionState, t theme.Tokens) {
	if st == nil {
		return
	}
	tmSig := st.EnsureTouchMode()
	track := ui.Row().Key("plate-pan-brush-toggle").Style(
		style.Padding(float32(t.Spacing4)*0.5),
		style.Radius(float32(t.ControlRadius)),
		style.Background(t.RecessedWell),
		style.BorderWidth(1),
		style.BorderColor(t.BorderSubtle),
		style.Align(style.Center),
		style.Gap(float32(t.Spacing4)*0.5),
		style.NoShrink(true),
	)
	theme.ApplyRecessedWell(track, t)
	track.Children(func() {
		for _, opt := range []struct {
			mode  TouchMode
			label string
		}{
			{TouchModeTap, "平移"},
			{TouchModeBrush, "框选"},
		} {
			opt := opt
			isActive := func() bool {
				cur := tmSig.Get()
				if opt.mode == TouchModeTap {
					return cur != TouchModeBrush
				}
				return cur == TouchModeBrush
			}
			btn := ui.ButtonBase().Key("plate-mode-"+opt.label).Label(opt.label).
				Style(
					style.Height(float32(t.Spacing24)+float32(t.Spacing4)),
					style.Padding(0, float32(t.Spacing8)),
					style.Radius(float32(t.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.NoShrink(true),
					style.Background(func() style.Color {
						if isActive() {
							return t.Text
						}
						return style.Transparent
					}),
				).OnClick(func() {
				st.TouchMode = opt.mode
				tmSig.Set(opt.mode)
				mygo.Haptics.Selection()
			})
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Text(opt.label).Style(
					style.FontSize(float32(t.TextMeta)),
					style.FontWeight(style.Medium),
					style.SingleLine(true),
					style.TextColor(func() style.Color {
						if isActive() {
							return t.Canvas
						}
						return t.TextMuted
					}),
				)
			})
		}
	})
}

// RenderTouchModeSelector renders the bottom 3-mode touch selection bar
// (点选 / 涂抹框选 / 按行·按列快选) and optional row/column axis pill.
func RenderTouchModeSelector(st *InteractionState, onClear func()) {
	c := ui.Current()
	if st == nil {
		return
	}
	t := theme.GetTokens(ui.Untrack(c.Theme))
	tmSig := st.EnsureTouchMode()
	modes := []struct {
		mode  TouchMode
		label string
	}{
		{TouchModeTap, "点选"},
		{TouchModeBrush, "涂抹框选"},
		{TouchModeRowCol, "按行·按列快选"},
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(t.Spacing8))).Children(func() {
		modeTrack := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(t.Spacing4)), style.Radius(float32(t.PanelRadius)), style.Background(t.Elevated), style.BorderWidth(1), style.BorderColor(t.Border), style.Gap(float32(t.Spacing4)))
		theme.ApplyRecessedWell(modeTrack, t)
		modeTrack.Children(func() {
			for _, m := range modes {
				m := m
				btn := ui.ButtonBase().Key("touch-mode-"+m.label).Label(m.label).
					Style(
						style.Grow(1), style.MinWidth(float32(t.Spacing48)),
						style.MinHeight(float32(t.Spacing32)+float32(t.Spacing8)),
						style.Padding(float32(t.Spacing4), float32(t.Spacing4)),
						style.Radius(float32(t.ControlRadius)),
						style.BorderWidth(1),
						style.Align(style.Center), style.Justify(style.Center),
						style.Background(func() style.Color {
							if tmSig.Get() == m.mode {
								return t.AccentSoftBg
							}
							return style.Transparent
						}),
						style.BorderColor(func() style.Color {
							if tmSig.Get() == m.mode {
								return t.Accent
							}
							return style.Transparent
						}),
					).OnClick(func() {
					st.TouchMode = m.mode
					tmSig.Set(m.mode)
					mygo.Haptics.Selection()
				})
				theme.ApplyTactilePress(btn)
				btn.Children(func() {
					ui.Text(m.label).Style(
						style.FontSize(float32(t.TextMeta)),
						style.TextColor(func() style.Color {
							if tmSig.Get() == m.mode {
								return t.Accent
							}
							return t.TextMuted
						}),
						style.SingleLine(true),
					)
				})
			}
		})

		ui.Show(func() bool { return tmSig.Get() == TouchModeRowCol }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
				ui.Text("点击孔位快选方向：").Style(style.FontSize(float32(t.TextMeta)), style.TextColor(t.TextMuted))
				for _, ax := range []struct {
					key, lbl string
				}{
					{"row", "整行"},
					{"col", "整列"},
				} {
					ax := ax
					isCur := (st.RowColAxis == "col") == (ax.key == "col")
					variant := components.ButtonGhost
					if isCur {
						variant = components.ButtonSecondary
					}
					components.Button(ax.lbl, variant).OnClick(func() {
						st.RowColAxis = ax.key
						mygo.Haptics.Selection()
					})
				}
				ui.Spacer()
				if onClear != nil {
					components.Button("清空选区", components.ButtonGhost).OnClick(func() {
						onClear()
						mygo.Haptics.Light()
					})
				}
			})
		})
	})
}

func handleZoomPanPointer(st *InteractionState, ev ui.PointerEvent) {
	if st == nil {
		return
	}
	zSig := st.EnsureZoom()
	z := zSig.Peek()
	if z.Scale <= 1.01 && st.panMaxX <= 1 && st.panMaxY <= 1 {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		st.panDown = true
		st.panDragging = false
		st.panStart = ev.Window
		st.panLast = ev.Window
	case ui.PointerMove:
		if !st.panDown {
			return
		}
		totalDx := ev.Window.X - st.panStart.X
		totalDy := ev.Window.Y - st.panStart.Y
		if !st.panDragging {
			if totalDx > -5 && totalDx < 5 && totalDy > -5 && totalDy < 5 {
				return
			}
			st.panDragging = true
			st.suppressClick = true
		}
		dx := ev.Window.X - st.panLast.X
		dy := ev.Window.Y - st.panLast.Y
		st.panLast = ev.Window
		z.X += dx
		z.Y += dy
		z = st.panClamp(z)
		zSig.Set(z)
	case ui.PointerRelease, ui.PointerCancel:
		if !st.panDown {
			return
		}
		wasDragging := st.panDragging
		st.panDown = false
		st.panDragging = false
		if wasDragging || ev.Kind == ui.PointerCancel {
			st.suppressClick = true
		}
	}
}

func renderZoomableStickyPlate(
	props Props,
	rows, cols int,
	st *InteractionState,
	t theme.Tokens,
	dark bool,
	zoomSig *ui.Signal[mobile.Zoom],
	fitZoom, maxZoom, estVpW, estVpH float32,
) {
	leftLabel := float32(t.Spacing24)
	topLabel := float32(t.Spacing24)
	labelSize := float32(t.TextMeta)
	pad := float32(t.Spacing8)

	zoomBox := ui.Box().Key("plate-sticky-zoombox").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Basis(0),
		style.MinHeight(0),
		style.Radius(float32(t.PanelRadius)),
		style.Background(t.Canvas),
		style.BorderWidth(1),
		style.BorderColor(t.Border),
		style.Overflow(style.Clip),
	)

	computeViewport := func() (innerW, innerH float32) {
		b := zoomBox.Bounds()
		w, h := b.W, b.H
		if w <= 1 {
			w = estVpW
		}
		if h <= 1 {
			h = estVpH
		}
		innerW = w - leftLabel
		innerH = h - topLabel
		if innerW < 1 {
			innerW = 1
		}
		if innerH < 1 {
			innerH = 1
		}
		return innerW, innerH
	}

	selected := selectedSet(props)
	notify := func(ids []string) {
		sort.Strings(ids)
		if props.OnSelect != nil {
			props.OnSelect(ids)
		}
	}
	toggleBatchSelection := func(ids []string) {
		allSelected := len(ids) > 0
		for _, id := range ids {
			if !selected[id] {
				allSelected = false
				break
			}
		}
		next := make(map[string]bool, len(selected)+len(ids))
		for id := range selected {
			next[id] = true
		}
		if allSelected {
			for _, id := range ids {
				delete(next, id)
			}
		} else {
			for _, id := range ids {
				next[id] = true
			}
		}
		out := make([]string, 0, len(next))
		for id := range next {
			out = append(out, id)
		}
		notify(out)
	}
	rowWellIDs := func(rIdx int) []string {
		ids := make([]string, 0, cols)
		for cc := 0; cc < cols; cc++ {
			ids = append(ids, wellID(rIdx, cc))
		}
		return ids
	}
	colWellIDs := func(cIdx int) []string {
		ids := make([]string, 0, rows)
		for rr := 0; rr < rows; rr++ {
			ids = append(ids, wellID(rr, cIdx))
		}
		return ids
	}

	zoomBox.Children(func() {
		dosingActiveSig := st.ensureDosingMode(props.DosingMode)
		dosingRevSig := st.ensureDosingRev()
		if props.DosedWells != nil {
			st.DosingChecklist.Dosed = props.DosedWells
		}

		type zoomDosingKey struct {
			scale  float32
			dosing bool
			rev    int
		}
		ui.DynamicOn(func() zoomDosingKey {
			sc := zoomSig.Get().Scale
			if sc <= 0 {
				sc = 1
			}
			return zoomDosingKey{
				scale:  sc,
				dosing: dosingActiveSig.Get(),
				rev:    dosingRevSig.Get(),
			}
		}, func(k zoomDosingKey) {
			curScale := k.scale
			if curScale < 1 {
				curScale = 1
			}
			if curScale > maxZoom {
				curScale = maxZoom
			}
			effZoom := fitZoom * curScale
			cellW, cellH, gap := AdaptiveMetrics(rows, cols, props.Topology, effZoom)
			gridW := float32(cols)*cellW + float32(max(0, cols-1))*gap
			gridH := float32(rows)*cellH + float32(max(0, rows-1))*gap
			contentW := gridW + pad*2
			contentH := gridH + pad*2

			syncPanBounds := func() (innerW, innerH float32) {
				innerW, innerH = computeViewport()
				st.panVpW = innerW
				st.panVpH = innerH
				st.panMaxX = max(0, (contentW-innerW)/2)
				st.panMaxY = max(0, (contentH-innerH)/2)
				return innerW, innerH
			}
			syncPanBounds()

			panOffsetXY := func() (ox, oy float32) {
				innerW, innerH := syncPanBounds()
				z := zoomSig.Get()
				cx := max(-st.panMaxX, min(z.X, st.panMaxX))
				cy := max(-st.panMaxY, min(z.Y, st.panMaxY))
				ox = (innerW-contentW)/2 + cx + pad
				// Keep row A snugly beneath the sticky 1..12 column header strip when
				// the plate fits vertically, avoiding an excess blank gap on phones.
				if contentH <= innerH {
					oy = pad + cy
				} else {
					oy = (innerH-contentH)/2 + cy + pad
				}
				return ox, oy
			}

			applyMarquee := func() {
				x0, y0 := st.dragStart.X, st.dragStart.Y
				x1, y1 := st.dragLast.X, st.dragLast.Y
				if x0 > x1 {
					x0, x1 = x1, x0
				}
				if y0 > y1 {
					y0, y1 = y1, y0
				}
				hit := WellsInRectCells(rows, cols, cellW, cellH, gap, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
				seen := map[string]bool{}
				out := make([]string, 0, len(st.baseSelected)+len(hit))
				if st.additive {
					for _, id := range st.baseSelected {
						if !seen[id] {
							seen[id] = true
							out = append(out, id)
						}
					}
				}
				for _, id := range hit {
					if !seen[id] {
						seen[id] = true
						out = append(out, id)
					}
				}
				notify(out)
			}

			wellRadius := func() float32 {
				if props.Topology == "rack_1d" {
					return float32(t.ControlRadius) * 2
				}
				if props.Topology == "cohort" {
					return float32(t.ControlRadius)
				}
				return cellW / 2
			}

			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				// Top sticky column-header strip (1..cols) locked to Y=0, pans strictly in X.
				ui.Row().Key("plate-sticky-col-bar").Style(
					style.Width(style.Fill),
					style.Height(topLabel),
					style.NoShrink(true),
					style.Background(t.Canvas),
					style.BorderWidth(0, 0, 1, 0),
					style.BorderColor(t.BorderSubtle),
				).Children(func() {
					ui.Box().Key("plate-sticky-corner").Style(
						style.Width(leftLabel),
						style.Height(topLabel),
						style.NoShrink(true),
						style.Background(t.Canvas),
						style.BorderWidth(0, 1, 0, 0),
						style.BorderColor(t.BorderSubtle),
					)
					colClip := ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(topLabel), style.Overflow(style.Clip))
					colClip.Children(func() {
						ui.Row().Style(
							style.Gap(gap),
							style.Align(style.Center),
							style.Height(topLabel),
							style.Dynamic(func() style.Attr {
								ox, _ := panOffsetXY()
								return style.Translate(ox, 0)
							}),
						).Children(func() {
							for col := 0; col < cols; col++ {
								cIdx := col
								hdrBtn := ui.ButtonBase().Key(fmt.Sprintf("sticky-col-%d", cIdx+1)).
									Style(style.Width(cellW), style.Height(topLabel), style.NoShrink(true)).
									Label(fmt.Sprintf("选择第 %d 列", cIdx+1))
								hdrBtn.Children(func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Textf("%d", cIdx+1).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.SingleLine(true))
									})
								})
								hdrBtn.OnPointer(func(ev ui.PointerEvent) {
									if st.TouchMode != TouchModeBrush {
										handleZoomPanPointer(st, ev)
									}
								})
								hdrBtn.OnClick(func() {
									if st.dragging || st.suppressClick {
										st.suppressClick = false
										return
									}
									toggleBatchSelection(colWellIDs(cIdx))
									mygo.Haptics.Selection()
								})
							}
						})
					})
				})

				// Bottom area: sticky row-label gutter (A..H) + pannable/pinchable well matrix.
				ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					rowClip := ui.Box().Key("plate-sticky-row-bar").Style(
						style.Width(leftLabel),
						style.Height(style.Fill),
						style.NoShrink(true),
						style.Background(t.Canvas),
						style.BorderWidth(0, 1, 0, 0),
						style.BorderColor(t.BorderSubtle),
						style.Overflow(style.Clip),
					)
					rowClip.Children(func() {
						ui.Column().Style(
							style.Gap(gap),
							style.Width(leftLabel),
							style.Dynamic(func() style.Attr {
								_, oy := panOffsetXY()
								return style.Translate(0, oy)
							}),
						).Children(func() {
							for row := 0; row < rows; row++ {
								rIdx := row
								rBtn := ui.ButtonBase().Key("sticky-row-"+rowLabel(rIdx)).
									Style(style.Width(leftLabel), style.Height(cellH), style.NoShrink(true)).
									Label("选择第 " + rowLabel(rIdx) + " 行")
								rBtn.Children(func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
										ui.Text(rowLabel(rIdx)).Style(style.FontSize(labelSize), style.TextColor(t.TextMuted), style.SingleLine(true))
									})
								})
								rBtn.OnPointer(func(ev ui.PointerEvent) {
									if st.TouchMode != TouchModeBrush {
										handleZoomPanPointer(st, ev)
									}
								})
								rBtn.OnClick(func() {
									if st.dragging || st.suppressClick {
										st.suppressClick = false
										return
									}
									toggleBatchSelection(rowWellIDs(rIdx))
									mygo.Haptics.Selection()
								})
							}
						})
					})

					gridViewport := ui.Box().Key("plate-sticky-well-vp").Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Height(style.Fill),
						style.Overflow(style.Clip),
					)
					if curScale > 1.01 && st.panMaxY > 1 {
						// Claim vertical drags while zoomed so mobile.Sheet does not steal pan gestures.
						gridViewport.DragAxis(style.Vertical)
					}
					gridViewport.OnPinch(func(p ui.Pinch) {
						syncPanBounds()
						v := zoomSig.Peek()
						if v.Scale == 0 {
							v.Scale = 1
						}
						k := max(1, min(v.Scale*p.Scale, maxZoom)) / v.Scale
						cx, cy := p.X-st.panVpW/2, p.Y-st.panVpH/2
						v.X = cx - (cx-v.X)*k
						v.Y = cy - (cy-v.Y)*k
						v.Scale *= k
						zoomSig.Set(st.panClamp(v))
					})
					gridViewport.OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
							v := zoomSig.Peek()
							if v.Scale > 1.01 {
								st.ResetZoom()
							} else {
								v.Scale = min(maxZoom, 2.0)
								v.X = 0
								v.Y = 0
								zoomSig.Set(v)
							}
							return
						}
						if st.TouchMode != TouchModeBrush {
							if ev.Kind == ui.PointerCancel || ev.Kind == ui.PointerRelease {
								if st.pointerDown || st.dragging {
									st.HandleOutOfBoundsPointer(ev)
								}
							}
							handleZoomPanPointer(st, ev)
						} else if (ev.Kind == ui.PointerMove || ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel) && (st.pointerDown || st.dragging) {
							st.HandleOutOfBoundsPointer(ev)
						}
					})
					gridViewport.Children(func() {
						gridContent := ui.Column().Style(
							style.Gap(gap),
							style.Dynamic(func() style.Attr {
								ox, oy := panOffsetXY()
								return style.Translate(ox, oy)
							}),
						)
						gridContent.DrawOver(func(p *ui.Painter, r ui.Rect) {
							if !st.dragging {
								return
							}
							x0, y0 := r.X+st.dragStart.X, r.Y+st.dragStart.Y
							x1, y1 := r.X+st.dragLast.X, r.Y+st.dragLast.Y
							if x0 > x1 {
								x0, x1 = x1, x0
							}
							if y0 > y1 {
								y0, y1 = y1, y0
							}
							mr := ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
							p.Fill(mr, t.Accent.Alpha(.14), 2)
							p.Border(mr, t.Accent, 1, 2)
						})
						gridContent.Children(func() {
							for row := 0; row < rows; row++ {
								rIdx := row
								ui.Row().Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
									for col := 0; col < cols; col++ {
										cIdx := col
										id := wellID(rIdx, cIdx)
										well, assigned := props.Wells[id]
										role := effectiveRole(well, id, props.Roles)
										isPBS := (props.OuterRingPBS || st.OuterRingPBS) && IsOuterRingWell(id, rows, cols) || IsPBSBarrierWell(well, role)
										isExcluded := props.ExcludedIDs[id]
										dosingOn := dosingActiveSig.Peek()
										isDosed := dosingOn && st.DosingChecklist.Dosed[id]
										isCursor := dosingOn && st.DosingChecklist.CurrentWell == id
										fill := WellFillColor(props, well, assigned, role, dark, t)
										strokeCol := t.Border
										var strokeW float32 = 1
										if isPBS && !isExcluded {
											fill = t.Canvas
											strokeCol = t.BorderSubtle
										} else if isExcluded {
											fill = t.Danger.Alpha(0.06)
											strokeCol, strokeW = t.Danger, 1.5
										} else if isCursor {
											fill = t.Text
											strokeCol, strokeW = t.Text, 2
										} else if isDosed {
											fill = t.Success.Alpha(0.10)
											strokeCol, strokeW = t.Success, 1.2
										} else if assigned && (len(well.Factors) > 0 || well.SampleID != "") && !props.Blind {
											strokeCol = fill.Mix(t.Text, 0.28)
										}
										if selected[id] && !isCursor {
											strokeCol, strokeW = t.Accent, 2
											if dark {
												strokeCol = t.Accent.Mix(t.Text, 0.35)
												strokeW = 2.5
											}
										}
										ink := contrastInkForFill(fill, assigned && !isPBS && !isExcluded && !isDosed && !isCursor, t)
										if isCursor {
											ink = t.Canvas
										} else if isDosed {
											ink = t.Text
										}
										badge := ""
										if !isExcluded && !isPBS {
											if well.Ambiguous {
												badge = "!"
											} else if !props.Blind && assigned {
												badge = wellGlyphAdaptive(props, well, role, cellW)
											} else if rb := roleShort(role); rb != "" {
												badge = rb
											}
										}
										wellA11y := "孔 " + id
										if isCursor {
											wellA11y = "孔 " + id + " 当前"
										} else if isDosed {
											wellA11y = "孔 " + id + " ✓"
										} else if isExcluded {
											wellA11y = "孔 " + id + " ⊘"
										}
										btn := ui.ButtonBase().Key(id).Style(
											style.Width(cellW),
											style.Height(cellH),
											style.NoShrink(true),
											style.Radius(wellRadius()),
											style.Background(fill),
											style.BorderWidth(strokeW),
											style.BorderColor(strokeCol),
											style.Pressed(style.Scale(0.93)),
											ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Pose: true, Colors: true}),
										).Label(wellA11y)
										if !assigned && !isPBS && !isExcluded && !isDosed && !isCursor {
											theme.ApplyRecessedWell(btn, t)
										}
										if isPBS && !isExcluded {
											btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
												drawPBSBarrierOverlay(p, r, t)
											})
										}
										badgeFontPx := float32(t.TextMeta) * 0.72
										if cellW >= 40 {
											badgeFontPx = float32(t.TextMeta) * 0.82
										} else if len([]rune(badge)) == 1 {
											badgeFontPx = float32(t.TextMeta) * 0.84
										}
										showBadge := badge != "" && (len([]rune(badge)) == 1 || wellGlyphFitsCircle(badge, badgeFontPx, cellW))
										if !showBadge && badge != "" && cellW >= 36 && isNumericTokenOnly(badge) {
											if fp, ok := fitNumericBadgeFont(badge, cellW, badgeFontPx, 9); ok {
												badgeFontPx = fp
												showBadge = true
											}
										}
										if showBadge || isDosed || isCursor || (selected[id] && cellW >= 32) {
											fontPx := badgeFontPx
											btn.Children(func() {
												ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(1)).Children(func() {
													if isCursor {
														if showBadge {
															ui.Text(badge).Style(style.FontSize(fontPx), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true))
														}
														ui.Text(id).Style(style.FontSize(float32(t.TextMeta)*0.64), style.TextColor(ink.Alpha(.9)), style.SingleLine(true))
													} else if isDosed {
														if showBadge {
															ui.Text(badge).Style(style.FontSize(fontPx), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true))
														}
														ui.Text("✓").Style(style.FontSize(float32(t.TextMeta)*0.78), style.FontWeight(style.Bold), style.TextColor(t.Success), style.SingleLine(true))
													} else {
														if showBadge {
															ui.Text(badge).Style(style.FontSize(fontPx), style.FontWeight(style.Bold), style.TextColor(ink), style.SingleLine(true))
														}
														if !props.Blind && assigned && well.Replicate > 0 && cellW >= 42 && props.ColorBy != "replicate" && !isNumericTokenOnly(badge) {
															ui.Textf("#%d", well.Replicate).Style(style.FontSize(float32(t.TextMeta)*0.64), style.TextColor(ink.Alpha(.82)), style.SingleLine(true))
														}
													}
												})
											})
										}
										if props.ExcludedIDs[id] {
											btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
												drawExcludedWellOverlay(p, r, t)
											})
										} else if props.PinnedIDs[id] {
											btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
												p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, t.Text.Alpha(0.75), 1.5, r.W*0.5)
												dotR := float32(2.5)
												p.Fill(ui.Rect{X: r.X + r.W - dotR*2 - 1, Y: r.Y + 1, W: dotR * 2, H: dotR * 2}, t.Text, dotR)
											})
										}
										cellPt := func(x, y float32) ui.Point {
											return ui.Point{
												X: float32(cIdx)*(cellW+gap) + x,
												Y: float32(rIdx)*(cellH+gap) + y,
											}
										}
										handleWellPointer := func(event ui.PointerEvent) {
											if event.Kind == ui.PointerPress {
												st.resetDragState()
												st.suppressClick = false
											}
											mode := st.TouchMode
											if props.TouchMode != nil {
												mode = *props.TouchMode
											}
											if mode != TouchModeBrush {
												handleZoomPanPointer(st, event)
												return
											}
											if event.Kind == ui.PointerPress && event.Button != 0 {
												return
											}
											dragKey := fmt.Sprintf("uikit-plate-sheet-%dx%d", rows, cols)
											arb := st.EnsureArbiter()
											maxX := float32(cols)*cellW + float32(max(0, cols-1))*gap
											maxY := float32(rows)*cellH + float32(max(0, rows-1))*gap
											clampPt := func(pt ui.Point) ui.Point {
												if pt.X < 0 {
													pt.X = 0
												} else if pt.X > maxX {
													pt.X = maxX
												}
												if pt.Y < 0 {
													pt.Y = 0
												} else if pt.Y > maxY {
													pt.Y = maxY
												}
												return pt
											}
											switch event.Kind {
											case ui.PointerPress:
												pt := clampPt(cellPt(event.X, event.Y))
												st.suppressClick = false
												st.pointerDown = true
												st.pointerStart = ui.Point{X: event.X, Y: event.Y}
												st.dragStart, st.dragLast = pt, pt
												st.dragging = false
												st.additive = true
												st.baseSelected = append(st.baseSelected[:0], props.SelectedIDs...)
												savedBase := append([]string(nil), st.baseSelected...)
												st.dragBlockID = dragKey
												st.dragRestoreFn = func() {
													notify(append([]string(nil), savedBase...))
												}
												arb.TryAcquireInner(
													dragKey,
													vizui.InnerGestureMarquee,
													pt.X, pt.Y,
													ui.Rect{X: 0, Y: 0, W: maxX, H: maxY},
													func() { st.CancelActiveDrag() },
													func(fwd ui.PointerEvent) {
														if !st.pointerDown {
															return
														}
														clamped := clampPt(ui.Point{X: fwd.X, Y: fwd.Y})
														switch fwd.Kind {
														case ui.PointerMove:
															st.dragging = true
															st.dragLast = clamped
															applyMarquee()
														case ui.PointerRelease:
															st.pointerDown = false
															if st.dragging {
																st.dragLast = clamped
																applyMarquee()
																mygo.Haptics.Selection()
																st.suppressClick = true
															}
															st.dragging = false
															st.baseSelected = nil
															st.dragRestoreFn = nil
															st.dragBlockID = ""
														case ui.PointerCancel:
															st.CancelActiveDrag()
														}
													},
												)
											case ui.PointerMove:
												if !st.pointerDown {
													return
												}
												dx, dy := event.X-st.pointerStart.X, event.Y-st.pointerStart.Y
												if !st.dragging {
													if dx > -3 && dx < 3 && dy > -3 && dy < 3 {
														return
													}
													st.dragging = true
												}
												pt := clampPt(cellPt(event.X, event.Y))
												st.dragLast = pt
												arb.UpdateMove(ui.PointerEvent{Kind: ui.PointerMove, X: pt.X, Y: pt.Y})
												applyMarquee()
											case ui.PointerRelease, ui.PointerCancel:
												canceled := event.Kind == ui.PointerCancel
												if !st.pointerDown {
													if canceled {
														st.CancelActiveDrag()
													}
													return
												}
												st.pointerDown = false
												if !st.dragging {
													st.baseSelected = nil
													st.dragRestoreFn = nil
													st.dragBlockID = ""
													arb.Release(dragKey)
													if !canceled {
														mygo.Haptics.Selection()
														next := nextSelection(selected, id, true)
														out := make([]string, 0, len(next))
														for k := range next {
															out = append(out, k)
														}
														notify(out)
													}
													return
												}
												if canceled {
													restore := st.dragRestoreFn
													st.dragging = false
													st.suppressClick = true
													st.baseSelected = nil
													st.dragRestoreFn = nil
													st.dragBlockID = ""
													arb.CancelAll("pointer_cancel")
													if restore != nil {
														restore()
													}
												} else {
													st.dragLast = clampPt(cellPt(event.X, event.Y))
													applyMarquee()
													mygo.Haptics.Selection()
													st.dragging = false
													st.suppressClick = true
													st.baseSelected = nil
													st.dragRestoreFn = nil
													st.dragBlockID = ""
													arb.Release(dragKey)
												}
											}
										}
										btn.OnPointer(handleWellPointer)
										btn.OnPointerMove(func(x, y float32) {
											if !st.pointerDown {
												return
											}
											handleWellPointer(ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y})
										})
										btn.OnClick(func() {
											if st.dragging || st.suppressClick || st.panDragging {
												st.suppressClick = false
												return
											}
											if dosingActiveSig.Peek() {
												if !isPBS && !isExcluded {
													st.DosingChecklist.CurrentWell = id
													dosingRevSig.Update(func(n int) int { return n + 1 })
													mygo.Haptics.Selection()
												}
												return
											}
											mode := st.TouchMode
											if props.TouchMode != nil {
												mode = *props.TouchMode
											}
											mygo.Haptics.Selection()
											switch mode {
											case TouchModeRowCol:
												if st.RowColAxis == "col" {
													toggleBatchSelection(colWellIDs(cIdx))
												} else {
													toggleBatchSelection(rowWellIDs(rIdx))
												}
											default:
												next := nextSelection(selected, id, true)
												out := make([]string, 0, len(next))
												for k := range next {
													out = append(out, k)
												}
												notify(out)
											}
										})
									}
								})
							}
						})
					})
				})
			})
		})
	})
}

func renderMobilePlateSheet(

	props Props,
	rows, cols int,
	legend []LegendItem,
	st *InteractionState,
	t theme.Tokens,
	dark bool,
) {
	c := ui.Current()
	if st == nil || insideMobilePlateSheet {
		return
	}
	zoomSig := st.EnsureZoom()
	openSig := st.EnsureSheetOpen()
	dismiss := func() {
		st.MobileSheetOpen = false
		openSig.Set(false)
	}
	ui.Show(openSig.Get, func() {
		ui.Overlay(func() {
			scrim := ui.Box().Key("plate-mobile-sheet-scrim").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Background(t.Scrim),
			).Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).OnClick(dismiss)
			scrim.Children(func() {
				panel := ui.Column().Key("plate-mobile-sheet-panel").Style(
					style.Position(style.Absolute),
					style.Left(0), style.Right(0), style.Bottom(0),
					style.Height(style.Percent(94)),
					style.Background(t.Canvas),
					style.Radius(float32(t.PanelRadius)),
					style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: float32(t.Spacing16), Color: t.ShadowAmbient}),
				).Role(ui.RoleDialog).Label("全屏孔板排板").OnClick(func() {})
				panel.Children(func() {
					prevInside := insideMobilePlateSheet
					insideMobilePlateSheet = true
					defer func() { insideMobilePlateSheet = prevInside }()

					sz := c.Size().Peek()
					vw, winH := sz.Width, sz.Height
					ins := c.SafeArea().Peek()
					bottomSafe := ins.Bottom
					sheetBodyH := winH*0.94 - float32(t.Spacing24) - bottomSafe
					if sheetBodyH < float32(t.Spacing48)*6 {
						sheetBodyH = float32(t.Spacing48) * 6
					}
					ui.Box().Style(
						style.Width(float32(t.Spacing32)+float32(t.Spacing4)),
						style.Height(float32(t.Spacing4)),
						style.Radius(float32(t.PillRadius)),
						style.Background(t.TextMuted.Alpha(0.35)),
						style.AlignSelf(style.Center),
						style.NoShrink(true),
						style.Margin(float32(t.Spacing8), 0, float32(t.Spacing4), 0),
					)
					fitZoom := ComputeFullscreenFitZoom(vw, rows, cols, props.Topology, t)
					maxZoom := float32(4)
					if rows*cols > 96 {
						maxZoom = 6
					}

					ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(float32(t.Spacing12), float32(t.Spacing12), float32(t.Spacing12)+bottomSafe, float32(t.Spacing12)), style.Gap(float32(t.Spacing8))).Children(func() {
						// Header Row 1: Geometry title + well count + Done CTA (never clipped on narrow phones)
						ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(t.Spacing4)*0.5)).Children(func() {
								ui.Text(plateGeometryLabel(rows, cols, props.Topology)).
									Style(style.FontSize(float32(t.TextSection)), style.FontWeight(style.Bold), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"))
								sub := fmt.Sprintf("已排 %d / %d 孔 · 已选 %d 孔", func() int {
									n, _ := CountAssignedWellsIncludingPBS(props.Wells, props.Roles, rows, cols, props.OuterRingPBS || st.OuterRingPBS)
									return n
								}(), rows*cols, len(props.SelectedIDs))
								ui.Text(sub).Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…")).ContentTransition(theme.NumericRoll(false))
							})
							components.Button("完成", components.ButtonPrimary).
								Style(style.MinHeight(float32(t.Spacing32) + float32(t.Spacing8))).
								OnClick(func() {
									mygo.Haptics.Light()
									st.MobileSheetOpen = false
									st.EnsureSheetOpen().Set(false)
								})
						})
						// Header Row 2: Dedicated thumb-friendly Zoom & Pan/Brush Bar [- | 100% | + | 重置 | 平移/框选 | 逐孔防呆打卡]
						zoomTrack := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(t.Spacing4)), style.Padding(float32(t.Spacing4), float32(t.Spacing4)), style.Radius(float32(t.ControlRadius)), style.Background(t.Elevated), style.BorderWidth(1), style.BorderColor(t.BorderSubtle))
						theme.ApplyRecessedWell(zoomTrack, t)
						zoomTrack.Children(func() {
							zoomBtnH := float32(t.Spacing32) + float32(t.Spacing4)
							zoomOutBtn := ui.ButtonBase().Key("plate-zoom-out").Style(style.Width(zoomBtnH), style.Height(zoomBtnH), style.Radius(float32(t.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).Label("缩小孔板")
							zoomOutBtn.Children(func() {
								ui.Icon(lucide.ZoomOut()).Style(style.Width(float32(t.IconMd)), style.Height(float32(t.IconMd)), style.TextColor(t.Text))
							})
							zoomOutBtn.OnClick(func() {
								z := zoomSig.Peek()
								z.Scale = max(1, z.Scale-0.5)
								zoomSig.Set(st.panClamp(z))
							})
							ui.DynamicOn(func() float32 { return zoomSig.Get().Scale }, func(sc float32) {
								if sc <= 0 {
									sc = 1
								}
								ui.Textf("%.0f%%", sc*100).
									Style(style.FontSize(float32(t.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(t.Text), style.MinWidth(float32(t.Spacing48)), style.Align(style.Center), style.Justify(style.Center))
							})

							zoomInBtn := ui.ButtonBase().Key("plate-zoom-in").Style(style.Width(zoomBtnH), style.Height(zoomBtnH), style.Radius(float32(t.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).Label("放大孔板")
							zoomInBtn.Children(func() {
								ui.Icon(lucide.ZoomIn()).Style(style.Width(float32(t.IconMd)), style.Height(float32(t.IconMd)), style.TextColor(t.Text))
							})
							zoomInBtn.OnClick(func() {
								z := zoomSig.Peek()
								z.Scale = min(maxZoom, z.Scale+0.5)
								zoomSig.Set(st.panClamp(z))
							})
							components.Button("重置", components.ButtonGhost).
								Style(style.MinHeight(zoomBtnH)).
								OnClick(func() {
									st.ResetZoom()
								})

							RenderPanBrushToggle(st, t)

							dosingModeSig := st.ensureDosingMode(props.DosingMode)
							dosingBtn := ui.ButtonBase().Key("plate-dosing-toggle").Label("逐孔防呆打卡").
								Style(
									style.MinHeight(zoomBtnH),
									style.Padding(0, float32(t.Spacing8)),
									style.Radius(float32(t.ControlRadius)),
									style.BorderWidth(1),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.Background(func() style.Color {
										if dosingModeSig.Get() {
											return t.Text
										}
										return style.Transparent
									}),
									style.BorderColor(func() style.Color {
										if dosingModeSig.Get() {
											return t.Text
										}
										return t.Border
									}),
								).OnClick(func() {
								next := !dosingModeSig.Peek()
								st.DosingChecklist.Active = next
								dosingModeSig.Set(next)
								if next {
									active := st.DosingChecklist.ActiveWells(rows, cols, props.Wells, props.Roles, props.OuterRingPBS || st.OuterRingPBS)
									st.DosingChecklist.EnsureCurrent(active)
								}
								st.ensureDosingRev().Update(func(n int) int { return n + 1 })
								mygo.Haptics.Selection()
							})
							dosingBtn.Children(func() {
								ui.Text("逐孔防呆打卡").Style(
									style.FontSize(float32(t.TextMeta)),
									style.FontWeight(style.Medium),
									style.SingleLine(true),
									style.TextColor(func() style.Color {
										if dosingModeSig.Get() {
											return t.Canvas
										}
										return t.Text
									}),
								)
							})
						})

						// Sticky-header, sticky-gutter, real-vector pinch-zoomable & single-finger pannable plate canvas
						estVpW := max(1, vw-float32(t.Spacing12)*2)
						estVpH := max(float32(t.Spacing48)*4, sheetBodyH-float32(t.Spacing48)*4)
						renderZoomableStickyPlate(props, rows, cols, st, t, dark, zoomSig, fitZoom, maxZoom, estVpW, estVpH)

						// Screen M2 Cell-Room Dosing Checklist Bar vs 3-mode touch selector
						dosingModeSig := st.ensureDosingMode(props.DosingMode)
						dosingRevSig := st.ensureDosingRev()
						ui.Dynamic(func() {
							_ = dosingRevSig.Get()
							if dosingModeSig.Get() {
								if props.DosedWells != nil {
									st.DosingChecklist.Dosed = props.DosedWells
								}
								activeWells := st.DosingChecklist.ActiveWells(rows, cols, props.Wells, props.Roles, props.OuterRingPBS || st.OuterRingPBS)
								cur := st.DosingChecklist.EnsureCurrent(activeWells)
								prevW := st.DosingChecklist.PrevTarget(activeWells)
								nextW := st.DosingChecklist.NextTarget(activeWells, props.ExcludedIDs)
								dosedCnt := st.DosingChecklist.DosedCount(activeWells)
								fac := st.effectiveDilutionFactor(props.DilutionFactor)
								focusMeta := cur
								if w, ok := props.Wells[cur]; ok {
									if s := strings.TrimSpace(w.SampleID); s != "" {
										focusMeta += " · " + s
									} else if g := strings.TrimSpace(props.GroupLabels[w.Group]); g != "" {
										focusMeta += " · " + g
									}
								}

								ui.Column().Key("plate-dosing-strip").Style(
									style.Width(style.Fill),
									style.NoShrink(true),
									style.Gap(float32(t.Spacing8)),
								).Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
										ui.Textf("当前聚焦：%s", focusMeta).
											Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
										ui.Textf("已加 %d / %d 孔 · %s", dosedCnt, len(activeWells), FormatDilutionFactor(fac)).
											Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted), style.SingleLine(true), style.NoShrink(true))
										if cur != "" {
											exclBtn := ui.ButtonBase().Key("dosing-excl-btn").Label("标异常").
												Style(
													style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
													style.Radius(float32(t.ControlRadius)),
													style.BorderWidth(1),
													style.BorderColor(t.Danger),
													style.Background(t.Danger.Alpha(0.06)),
													style.NoShrink(true),
												).OnClick(func() {
												if props.OnExcludeWell != nil {
													props.OnExcludeWell(cur)
												} else if props.OnToggleExclude != nil {
													props.OnToggleExclude([]string{cur})
												}
												exclCopy := map[string]bool{}
												for k, v := range props.ExcludedIDs {
													exclCopy[k] = v
												}
												exclCopy[cur] = true
												if nx := st.DosingChecklist.NextTarget(activeWells, exclCopy); nx != "" {
													st.DosingChecklist.CurrentWell = nx
												}
												dosingRevSig.Update(func(n int) int { return n + 1 })
												mygo.Haptics.Light()
											})
											exclBtn.Children(func() {
												ui.Text("⊘ 标异常").Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(t.Danger), style.SingleLine(true))
											})
										}
									})

									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
										prevLbl := "← 上一孔"
										if prevW != "" {
											prevLbl = "← " + prevW
										}
										prevBtn := ui.ButtonBase().Key("dosing-prev-btn").Label("上一孔").
											Style(
												style.MinHeight(float32(t.Spacing48)),
												style.Padding(0, float32(t.Spacing12)),
												style.Radius(float32(t.ControlRadius)),
												style.BorderWidth(1),
												style.BorderColor(t.Border),
												style.Background(t.Surface),
												style.Align(style.Center),
												style.Justify(style.Center),
												style.NoShrink(true),
											).OnClick(func() {
											st.DosingChecklist.Step(activeWells, -1)
											dosingRevSig.Update(func(n int) int { return n + 1 })
											mygo.Haptics.Selection()
										})
										prevBtn.Children(func() {
											ui.Text(prevLbl).Style(style.FontSize(float32(t.TextData)), style.FontWeight(style.Medium), style.TextColor(t.Text), style.FontFeatures("tnum"), style.SingleLine(true))
										})

										ctaLbl := "全部已加药"
										if cur != "" && nextW != "" {
											ctaLbl = fmt.Sprintf("确认 %s 已加药 → %s", cur, nextW)
										} else if cur != "" {
											ctaLbl = fmt.Sprintf("确认 %s 已加药", cur)
										}
										confirmBtn := ui.ButtonBase().Key("dosing-confirm-btn").Label("确认已加药").
											Style(
												style.Grow(1),
												style.Basis(0),
												style.MinWidth(0),
												style.MinHeight(float32(t.Spacing48)),
												style.Padding(0, float32(t.Spacing12)),
												style.Radius(float32(t.ControlRadius)),
												style.Background(t.Text),
												style.Align(style.Center),
												style.Justify(style.Center),
											).OnClick(func() {
											st.DosingChecklist.ConfirmCurrent(activeWells, props.ExcludedIDs)
											if props.OnDosedChange != nil {
												cp := make(map[string]bool, len(st.DosingChecklist.Dosed))
												for k, v := range st.DosingChecklist.Dosed {
													cp[k] = v
												}
												props.OnDosedChange(cp)
											}
											dosingRevSig.Update(func(n int) int { return n + 1 })
											mygo.Haptics.Success()
										})
										confirmBtn.Children(func() {
											ui.Text(ctaLbl).Style(style.FontSize(float32(t.TextData)), style.FontWeight(style.Semibold), style.TextColor(t.Canvas), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
										})
									})
								})
								return
							}

							// 3-mode touch selector
							RenderTouchModeSelector(st, func() {
								if props.OnSelect != nil {
									props.OnSelect(nil)
								}
							})
						})

						// Thumb-friendly wrapping group assignment bar (strictly bounded within viewport width; zero right-edge overflow)
						if props.Interactive {
							seenGrp := map[string]bool{}
							var groupIDs []string
							for gid := range props.GroupLabels {
								if gid != "" && !seenGrp[gid] {
									seenGrp[gid] = true
									groupIDs = append(groupIDs, gid)
								}
							}
							for _, w := range props.Wells {
								if w.Group != "" && !seenGrp[w.Group] {
									seenGrp[w.Group] = true
									groupIDs = append(groupIDs, w.Group)
								}
							}
							sort.Strings(groupIDs)

							renderGroupBar := func() {
								ui.Row().Key("pl-sheet-grp-bar").Style(
									style.Width(style.Fill),
									style.Wrap(true),
									style.NoShrink(true),
									style.Align(style.Center),
									style.Gap(float32(t.Spacing8)),
								).Children(func() {
									for _, gid := range groupIDs {
										gid := gid
										lbl := gid
										if gl := strings.TrimSpace(props.GroupLabels[gid]); gl != "" {
											lbl = gl
										}
										col := GroupColorIndexed(gid, props.GroupIndex, dark)
										chip := ui.ButtonBase().Key("sheet-grp-"+gid).Label("归入分组 "+lbl).
											Style(
												style.MinHeight(float32(t.Spacing32)+float32(t.Spacing8)),
												style.MaxWidth(style.Fill),
												style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
												style.Radius(float32(t.ControlRadius)),
												style.Background(t.Surface),
												style.BorderWidth(1),
												style.BorderColor(t.Border),
											).
											OnClick(func() {
												if len(props.SelectedIDs) > 0 && props.OnAssignGroup != nil {
													mygo.Haptics.Success()
													props.OnAssignGroup(gid, append([]string(nil), props.SelectedIDs...))
												}
											})
										chip.Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(t.Spacing4)), style.MaxWidth(style.Fill)).Children(func() {
												ui.Box().Style(style.Width(float32(t.Spacing12)), style.Height(float32(t.Spacing12)), style.NoShrink(true), style.Radius(float32(t.ControlRadius)), style.Background(col))
												ui.Text(lbl).Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Bold), style.TextColor(t.Text), style.SingleLine(true), style.Ellipsis("…"))
											})
										})
									}
									if len(props.SelectedIDs) > 0 {
										if props.OnClearWells != nil {
											components.Button("清空所选", components.ButtonSecondary).
												Style(style.MinHeight(float32(t.Spacing32) + float32(t.Spacing8))).
												OnClick(func() {
													mygo.Haptics.Light()
													props.OnClearWells(append([]string(nil), props.SelectedIDs...))
												})
										}
										components.Button("取消选区", components.ButtonGhost).
											Style(style.MinHeight(float32(t.Spacing32) + float32(t.Spacing8))).
											OnClick(func() {
												if props.OnSelect != nil {
													props.OnSelect(nil)
												}
											})
									}
								})
							}
							if len(groupIDs) > 6 {
								ui.ScrollView().Key("pl-sheet-grp-vscroll").Style(
									style.Direction(style.Vertical),
									style.Overflow(style.Scroll),
									style.Width(style.Fill),
									style.MaxHeight(float32(t.Spacing48)*2),
								).Children(renderGroupBar)
							} else {
								renderGroupBar()
							}
						}
					})
				})
			})
		})
	})
}

// drawPBSBarrierOverlay renders a clean monochrome evaporation-barrier PBS well:
// a subtle dashed ring and a centered pinpoint dot (never loud color fill).
func drawPBSBarrierOverlay(p *ui.Painter, r ui.Rect, t theme.Tokens) {
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5
	rad := r.W * 0.42
	if h := r.H * 0.42; h < rad {
		rad = h
	}
	if rad > 2 {
		ring := &ui.Path{}
		const segs = 12
		for i := 0; i < segs; i++ {
			a0 := float64(i) * (2 * math.Pi / segs)
			a1 := (float64(i) + 0.48) * (2 * math.Pi / segs)
			x0 := cx + float32(math.Cos(a0))*rad
			y0 := cy + float32(math.Sin(a0))*rad
			x1 := cx + float32(math.Cos(a1))*rad
			y1 := cy + float32(math.Sin(a1))*rad
			ring.MoveTo(x0, y0)
			ring.LineTo(x1, y1)
		}
		strokeCol := t.BorderStrong.Alpha(0.55)
		strokeW := float32(1)
		if t.Dark {
			strokeCol = t.TextMuted.Alpha(0.85)
			strokeW = 1.25
		}
		p.StrokePath(ring, strokeW, strokeCol)
	}
	dotR := float32(1.6)
	dotCol := t.TextMuted.Alpha(0.65)
	if t.Dark {
		dotCol = t.Text.Alpha(0.78)
	}
	p.Fill(ui.Rect{X: cx - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, dotCol, dotR)
}

// drawExcludedWellOverlay renders a crisp monochrome-danger ⊘ (circle + diagonal slash)
// for contaminated/bubble wells while leaving well metadata intact in data storage.
func drawExcludedWellOverlay(p *ui.Painter, r ui.Rect, t theme.Tokens) {
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5
	rad := r.W * 0.24
	if h := r.H * 0.24; h < rad {
		rad = h
	}
	if rad < 3 {
		rad = 3
	}
	p.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, t.Danger, 1.4, rad)
	d := rad * 0.72
	slash := &ui.Path{}
	slash.MoveTo(cx-d, cy+d)
	slash.LineTo(cx+d, cy-d)
	p.StrokePath(slash, 1.4, t.Danger)
}

// renderGeometricPlateToolbar renders the compact Leica 90/10 geometric plate toolbar
// matching Board 02 Panel B: [▢ 外圈 PBS] [浓度梯 ÷3.162 ▾] [⊘ 标污染孔] ... [60 有效孔 + 36 PBS].
func renderGeometricPlateToolbar(props Props, rows, cols int, st *InteractionState, t theme.Tokens, dark bool) {
	_ = dark
	ringIDs := OuterRingWellIDs(rows, cols)
	ringCount := len(ringIDs)
	total := rows * cols
	innerCount := total - ringCount
	pbsActive := props.OuterRingPBS || st.OuterRingPBS || HasOuterRingPBS(props.Wells, props.Roles, rows, cols)
	effFactor := st.effectiveDilutionFactor(props.DilutionFactor)
	hasSelection := len(props.SelectedIDs) > 0
	allSelectedExcluded := hasSelection
	if hasSelection {
		for _, id := range props.SelectedIDs {
			if !props.ExcludedIDs[id] {
				allSelectedExcluded = false
				break
			}
		}
	}

	popSig := st.ensureDilutionPopover()
	customSig := st.ensureDilutionCustomDraft()

	ui.Row().Key("plate-geo-toolbar").Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(t.Spacing8)),
	).Children(func() {
		// 1. 1-Click Outer Ring PBS Seal
		pbsBG := t.Surface
		pbsFG := t.Text
		pbsBorder := t.Border
		if pbsActive {
			pbsBG = t.Text
			pbsFG = t.Canvas
			pbsBorder = t.Text
		}
		pbsBtn := ui.ButtonBase().Key("plate-geo-pbs").Label("外圈 PBS").
			Style(
				style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
				style.Radius(float32(t.ControlRadius)),
				style.Background(pbsBG),
				style.BorderWidth(1),
				style.BorderColor(pbsBorder),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
			).OnClick(func() {
			next := !pbsActive
			st.OuterRingPBS = next
			if props.OnToggleOuterRingPBS != nil {
				props.OnToggleOuterRingPBS(next)
			}
			mygo.Haptics.Selection()
		})
		pbsBtn.Children(func() {
			ui.Text("▢ 外圈 PBS").Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(pbsFG), style.SingleLine(true))
		})

		// 2. Custom Serial Dilution Factor Pill Selector
		facBtn := ui.ButtonBase().Key("plate-geo-dilution").Label("浓度梯稀释倍数").
			Style(
				style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
				style.Radius(float32(t.ControlRadius)),
				style.Background(t.Surface),
				style.BorderWidth(1),
				style.BorderColor(t.Border),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
			).OnClick(func() {
			next := !popSig.Peek()
			st.DilutionPopoverOpen = next
			popSig.Set(next)
		})
		facBtn.Children(func() {
			ui.Textf("浓度梯 %s ▾", FormatDilutionFactor(effFactor)).Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(t.Text), style.FontFeatures("tnum"), style.SingleLine(true))
		})
		components.Popover(facBtn, popSig, func(panel ui.Element) {
			panel.Key("plate-geo-dilution-popover").Style(
				style.Width(float32(t.Spacing48)*5),
				style.Padding(float32(t.Spacing12)),
				style.Gap(float32(t.Spacing8)),
			).Children(func() {
				ui.Text("梯度稀释倍数").Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(t.Text))
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(t.Spacing4))).Children(func() {
					for _, preset := range SerialDilutionPresetFactors {
						preset := preset
						lbl := FormatDilutionFactor(preset)
						isCur := math.Abs(effFactor-preset) < 1e-4
						bg := t.Surface
						fg := t.Text
						bc := t.Border
						if isCur {
							bg = t.Text
							fg = t.Canvas
							bc = t.Text
						}
						pBtn := ui.ButtonBase().Key("dil-preset-"+lbl).Label(lbl).
							Style(
								style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
								style.Radius(float32(t.ControlRadius)),
								style.Background(bg),
								style.BorderWidth(1),
								style.BorderColor(bc),
							).OnClick(func() {
							st.DilutionFactor = preset
							st.DilutionPopoverOpen = false
							popSig.Set(false)
							if props.OnDilutionFactorChange != nil {
								props.OnDilutionFactorChange(preset)
							}
						})
						pBtn.Children(func() {
							ui.Text(lbl).Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true))
						})
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(t.Spacing8))).Children(func() {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						tb := components.TextBox(customSig, components.TextBoxOptions{Placeholder: "自定义 >1"})
						tb.Style(style.Width(style.Fill))
					})
					components.Button("自定义", components.ButtonSecondary).OnClick(func() {
						raw := strings.TrimSpace(strings.TrimPrefix(customSig.Peek(), "÷"))
						if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 1 && !math.IsNaN(v) && !math.IsInf(v, 0) {
							st.DilutionFactor = v
							st.DilutionCustomDraft = raw
							st.DilutionPopoverOpen = false
							popSig.Set(false)
							if props.OnDilutionFactorChange != nil {
								props.OnDilutionFactorChange(v)
							}
						}
					})
				})
			})
		})

		// 3. Contaminated / Bubble Well Exclusion Toggle
		exclLbl := "⊘ 标污染孔"
		if allSelectedExcluded && hasSelection {
			exclLbl = "⊘ 取消污染"
		}
		exclBG := t.Surface
		exclFG := t.Danger
		exclBC := t.Danger.Alpha(0.55)
		if !hasSelection {
			exclFG = t.TextMuted
			exclBC = t.Border
		} else if allSelectedExcluded {
			exclBG = t.Danger.Alpha(0.10)
			exclBC = t.Danger
		}
		exclBtn := ui.ButtonBase().Key("plate-geo-exclude").Label("标污染孔").
			Disabled(!hasSelection).
			Style(
				style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
				style.Radius(float32(t.ControlRadius)),
				style.Background(exclBG),
				style.BorderWidth(1),
				style.BorderColor(exclBC),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.NoShrink(true),
			).OnClick(func() {
			if hasSelection && props.OnToggleExclude != nil {
				props.OnToggleExclude(append([]string(nil), props.SelectedIDs...))
			}
		})
		exclBtn.Children(func() {
			ui.Text(exclLbl).Style(style.FontSize(float32(t.TextMeta)), style.FontWeight(style.Medium), style.TextColor(exclFG), style.SingleLine(true))
		})

		ui.Spacer()

		// Right-hand clean tabular summary (e.g. "60 有效孔 + 36 PBS" or selected well range)
		summaryText := fmt.Sprintf("%d 孔", total)
		if pbsActive {
			summaryText = fmt.Sprintf("%d 有效孔 + %d PBS", innerCount, ringCount)
		} else if hasSelection {
			sorted := append([]string(nil), props.SelectedIDs...)
			sort.Strings(sorted)
			if len(sorted) == 1 {
				summaryText = sorted[0]
			} else {
				summaryText = fmt.Sprintf("%s–%s", sorted[0], sorted[len(sorted)-1])
			}
		}
		ui.Box().Style(
			style.Padding(float32(t.Spacing4), float32(t.Spacing8)),
			style.Radius(float32(t.ControlRadius)),
			style.Background(t.Elevated),
			style.BorderWidth(1),
			style.BorderColor(t.BorderSubtle),
			style.NoShrink(true),
		).Children(func() {
			ui.Text(summaryText).Style(style.FontSize(float32(t.TextMeta)), style.FontFeatures("tnum"), style.TextColor(t.TextMuted), style.SingleLine(true))
		})
	})
}
