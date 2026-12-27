package tools

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

// vivariumSprint2State holds all Sprint 2 UI state keyed by *Workspace
// so internal/tools/tools.go does not need to be modified.
type vivariumSprint2State struct {
	batchTotalCount int
	moreFieldsOpen  bool

	selectedCageIDs  map[string]bool
	tplMenuOpen      bool
	tplSelectedIdx   int
	tplStartDate     string
	customOffsets    []vivarium.ScheduleMilestoneOffset
	customOffsetDays string
	customOffsetName string
	customOffsetKind vivarium.MilestoneKind

	attritionOpen     bool
	attritionCause    vivarium.AttritionCause
	attritionAnimalID string
	attritionSex      string
	attritionDate     string
	attritionNote     string

	weighOpen          bool
	weighCageID        string
	weighAnimalIdx     int
	weighInputStr      string
	weighGavageFactor  float64
	weighCustomMode    bool
	weighCustomMLPerKg string
	weighDraftByCage   map[string]map[int]float64
	weighErr           string
	milestoneErr       string

	harvestOpen          bool
	harvestCageIDs       []string
	harvestAnimalSel     map[string]map[int]bool
	harvestTissues       []string
	harvestAddingTissue  bool
	harvestCustomTissue  string
	harvestTargetBoxID   string
	harvestLastRef       *vivarium.HarvestCryoRef
	harvestLastSummary   string
}

func newVivariumSprint2State() *vivariumSprint2State {
	today := time.Now().Format("2006-01-02")
	return &vivariumSprint2State{
		selectedCageIDs:    map[string]bool{},
		tplStartDate:       today,
		customOffsetDays:   "3",
		customOffsetKind:   vivarium.MilestoneWeigh,
		customOffsets:      append([]vivarium.ScheduleMilestoneOffset(nil), vivarium.BuiltinScheduleTemplates()[2].Offsets...),
		attritionCause:     vivarium.AttritionNatural,
		attritionSex:       "M",
		attritionDate:      today,
		weighAnimalIdx:     1,
		weighGavageFactor:  0.1,
		weighCustomMLPerKg: "10",
		weighDraftByCage:   map[string]map[int]float64{},
		harvestAnimalSel:   map[string]map[int]bool{},
		harvestTissues:     []string{"海马", "皮层", "血清"},
	}
}

var (
	vivS2Mu    sync.Mutex
	vivS2Store = map[*Workspace]*vivariumSprint2State{}
)

func (w *Workspace) vivS2() *vivariumSprint2State {
	vivS2Mu.Lock()
	defer vivS2Mu.Unlock()
	st := vivS2Store[w]
	if st == nil {
		st = newVivariumSprint2State()
		vivS2Store[w] = st
	}
	return st
}

// --- 1. GB 14925-2023 Batch Cage Creation & Copy Previous Cage ---

// CopyPrevVivariumCageParams copies housing, strain, IACUC, DOB, vendor and
// quarantine settings from the most recent cage into the open New Cage draft,
// while assigning the next non-conflicting CageCode and RackPos.
func (w *Workspace) CopyPrevVivariumCageParams() bool {
	w.EnsureVivariumLoaded()
	if len(w.VivariumCages) == 0 {
		return false
	}
	prev := w.VivariumCages[len(w.VivariumCages)-1]
	occupiedRacks := make([]string, 0, len(w.VivariumCages))
	occupiedCodes := make([]string, 0, len(w.VivariumCages))
	for _, cg := range w.VivariumCages {
		occupiedRacks = append(occupiedRacks, cg.RackPos)
		occupiedCodes = append(occupiedCodes, cg.CageCode)
	}
	plan, err := vivarium.PlanGB14925BatchCagesWithCodes(prev.toEngineInput(), max(1, prev.TotalAnimals()), occupiedRacks, occupiedCodes)
	nextCode := fmt.Sprintf("C-%02d", len(w.VivariumCages)+1)
	nextRack := vivarium.NextRackPosition(prev.RackPos, occupiedRacks)
	if err == nil && len(plan.Cages) > 0 {
		nextCode = plan.Cages[0].CageCode
		nextRack = plan.Cages[0].RackPos
	}

	w.vivariumDraft = VivariumCage{
		CageCode:       nextCode,
		Species:        prev.Species,
		Strain:         prev.Strain,
		Genotype:       prev.Genotype,
		MaleCount:      prev.MaleCount,
		FemaleCount:    prev.FemaleCount,
		FacilityGrade:  prev.FacilityGrade,
		Room:           prev.Room,
		RackPos:        nextRack,
		DOB:            prev.DOB,
		ArrivedOn:      prev.ArrivedOn,
		QuarantineDays: prev.QuarantineDays,
		WeightG:        prev.WeightG,
		IACUCNo:        prev.IACUCNo,
		IACUCExpiresOn: prev.IACUCExpiresOn,
		Vendor:         prev.Vendor,
		CertNo:         prev.CertNo,
		IDMethod:       prev.IDMethod,
		Status:         prev.Status,
		ExperimentRef:  prev.ExperimentRef,
	}
	w.vivariumMaleF = float64(prev.MaleCount)
	w.vivariumFemaleF = float64(prev.FemaleCount)
	w.vivariumWeightF = roundToTenth(prev.WeightG)
	if w.vivariumWeightF > 0 {
		w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", w.vivariumWeightF)
	}
	w.vivariumQDaysStr = strconv.Itoa(prev.QuarantineDays)
	w.vivS2().batchTotalCount = max(0, prev.TotalAnimals())
	w.Invalidate()
	return true
}

func (w *Workspace) previewBatchPlan() (vivarium.BatchCagePlan, bool) {
	st := w.vivS2()
	if w.vivariumEditingID != "" || st.batchTotalCount <= 0 {
		return vivarium.BatchCagePlan{}, false
	}
	tpl := w.vivariumDraft
	tpl.MaleCount = max(0, int(w.vivariumMaleF+0.5))
	tpl.FemaleCount = max(0, int(w.vivariumFemaleF+0.5))
	tpl.WeightG = roundToTenth(w.vivariumWeightF)
	if tpl.Species == "" {
		tpl.Species = labsticker.SuggestAnimalID(tpl.Strain)
	}
	occupiedRacks := make([]string, 0, len(w.VivariumCages))
	occupiedCodes := make([]string, 0, len(w.VivariumCages))
	for _, cg := range w.VivariumCages {
		if strings.TrimSpace(cg.RackPos) != "" {
			occupiedRacks = append(occupiedRacks, cg.RackPos)
		}
		if strings.TrimSpace(cg.CageCode) != "" {
			occupiedCodes = append(occupiedCodes, cg.CageCode)
		}
	}
	plan, err := vivarium.PlanGB14925BatchCagesWithCodes(tpl.toEngineInput(), st.batchTotalCount, occupiedRacks, occupiedCodes)
	if err != nil {
		return vivarium.BatchCagePlan{}, false
	}
	return plan, true
}

// SaveVivariumBatchDraft commits a GB 14925-2023 auto-split batch into w.VivariumCages.
func (w *Workspace) SaveVivariumBatchDraft() bool {
	w.EnsureVivariumLoaded()
	w.vivariumDraft.Strain = strings.TrimSpace(w.vivariumDraft.Strain)
	if w.vivariumDraft.Strain == "" {
		w.vivariumDialogErr = "请输入品系名称（如 C57BL/6J、SD 大鼠）"
		return false
	}
	plan, ok := w.previewBatchPlan()
	if !ok || len(plan.Cages) == 0 {
		return w.SaveVivariumDraft()
	}
	prevCages := append([]VivariumCage(nil), w.VivariumCages...)
	nowStr := time.Now().Format("2006-01-02 15:04")
	base := w.vivariumDraft
	base.Species = labsticker.AnimalSpeciesID(firstNonEmptyStr(string(base.Species), string(labsticker.SuggestAnimalID(base.Strain))))
	base.WeightG = roundToTenth(w.vivariumWeightF)
	base.UpdatedAt = nowStr

	for _, cgIn := range plan.Cages {
		cg := base
		cg.ID = cgIn.ID
		cg.CageCode = cgIn.CageCode
		cg.RackPos = cgIn.RackPos
		cg.MaleCount = cgIn.MaleCount
		cg.FemaleCount = cgIn.FemaleCount
		cg.Status = cgIn.Status
		if len(cgIn.Milestones) > 0 {
			cg.Milestones = append([]vivarium.Milestone(nil), cgIn.Milestones...)
		}
		if len(base.WeightHistory) > 0 {
			cg.WeightHistory = append([]WeightEntry(nil), base.WeightHistory...)
		}
		w.VivariumCages = append(w.VivariumCages, cg)
	}
	if err := w.saveVivarium(); err != nil {
		w.VivariumCages = prevCages
		w.vivariumDialogErr = err.Error()
		return false
	}
	w.vivS2().batchTotalCount = 0
	w.vivariumDialogErr = ""
	w.setVivariumDirtyConfirm(false)
	w.vivariumInitialSnapshot = ""
	w.VivariumDialogOpen = false
	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: fmt.Sprintf("已按 GB 14925-2023 生成 %d 笼（%d 只 · %d 超密度）", plan.CageCount, plan.TotalCount, plan.Overcrowded),
		})
	}
	return true
}

func (w *Workspace) vivariumPrimarySaveLabel() string {
	if plan, ok := w.previewBatchPlan(); ok && plan.CageCount >= 2 {
		return fmt.Sprintf("一键生成 %d 笼", plan.CageCount)
	}
	return "保存笼卡"
}

func (w *Workspace) commitVivariumDialogPrimary() bool {
	if plan, ok := w.previewBatchPlan(); ok && plan.CageCount >= 2 {
		return w.SaveVivariumBatchDraft()
	}
	if st := w.vivS2(); w.vivariumEditingID == "" && st.batchTotalCount > 0 {
		if plan, ok := w.previewBatchPlan(); ok && len(plan.Cages) == 1 {
			w.vivariumMaleF = float64(plan.Cages[0].MaleCount)
			w.vivariumFemaleF = float64(plan.Cages[0].FemaleCount)
		}
	}
	ok := w.SaveVivariumDraft()
	if ok {
		w.vivS2().batchTotalCount = 0
	}
	return ok
}

// renderVivariumBatchSplitSection embeds the Board 03 Panel B GB 14925 batch stepper,
// copy-previous-cage button, and live cage-pill preview right inside New Cage dialog.
func renderVivariumBatchSplitSection(w *Workspace, tok theme.Tokens, mobile bool) {
	if w.vivariumEditingID != "" {
		return
	}
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	st := w.vivS2()
	limit := vivarium.DensityLimitForSpecies(string(w.vivariumDraft.Species))
	curTotal := st.batchTotalCount
	if curTotal <= 0 {
		curTotal = max(0, int(w.vivariumMaleF+0.5)+int(w.vivariumFemaleF+0.5))
	}
	stepH := float32(tok.ButtonHeight)
	if mobile {
		stepH = t.Space(11)
	}

	ui.Column().Key("viv-batch-section").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("按总只数自动拆笼（GB 14925-2023）").
				Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			if len(w.VivariumCages) > 0 {
				copyBtn := components.Button("复制上一笼参数", components.ButtonSecondary).Key("viv-copy-prev").Style(style.MinHeight(stepH), style.NoShrink(true)).OnClick(func() {
					w.CopyPrevVivariumCageParams()
				})
				_ = copyBtn
			}
		})

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// Summary chip: strain / sex / weight
			ui.Column().Style(
				style.Grow(1),
				style.MinWidth(float32(tok.Spacing48)*2.8),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.RecessedWell),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				ui.Text("品系 · 均重 · 上限").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				spec, hasSpec := labsticker.LookupAnimal(w.vivariumDraft.Species)
				unit := "只"
				if hasSpec && spec.DefaultUnit != "" {
					unit = spec.DefaultUnit
				}
				wtFmt := "%.0fg"
				if w.vivariumWeightF > 0 && w.vivariumWeightF < 10 {
					wtFmt = "%.1fg"
				}
				wtTxt := fmt.Sprintf(wtFmt, w.vivariumWeightF)
				ui.Textf("%s · %s · 限%d%s/笼", firstNonEmptyStr(w.vivariumDraft.Strain, "未填"), wtTxt, limit, unit).
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
			})

			// Stepper card: 总只数（批量步进）
			ui.Row().Key("viv-batch-stepper").Style(
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Canvas),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderStrong),
			).Children(func() {
				components.Button("−", components.ButtonGhost).Key("viv-batch-dec").Style(style.MinHeight(stepH), style.NoShrink(true)).OnClick(func() {
					next := max(1, curTotal-1)
					st.batchTotalCount = next
					w.Invalidate()
				})
				ui.Column().Style(style.Align(style.Center), style.MinWidth(float32(tok.Spacing48)*1.5)).Children(func() {
					spec, hasSpec := labsticker.LookupAnimal(w.vivariumDraft.Species)
					unit := "只"
					if hasSpec && spec.DefaultUnit != "" {
						unit = spec.DefaultUnit
					}
					ui.Text("总数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Textf("%d %s", curTotal, unit).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
				})
				components.Button("+", components.ButtonGhost).Key("viv-batch-inc").Style(style.MinHeight(stepH), style.NoShrink(true)).OnClick(func() {
					st.batchTotalCount = curTotal + 1
					w.Invalidate()
				})
				components.Button("+10", components.ButtonSecondary).Key("viv-batch-inc10").Style(style.MinHeight(stepH), style.NoShrink(true)).OnClick(func() {
					st.batchTotalCount = curTotal + 10
					w.Invalidate()
				})
			})
		})

		// Live geometric cage-pill preview strip
		if plan, ok := w.previewBatchPlan(); ok && plan.CageCount >= 1 {
			ui.Column().Key("viv-batch-preview").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.RecessedWell),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("GB 14925-2023 合规上限 %d 只/笼 → 自动生成 %d 笼（复用全部批号/DOB）", plan.DensityLimit, plan.CageCount).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
					badgeVariant := components.BadgeSuccess
					badgeTxt := fmt.Sprintf("%d 超密度", plan.Overcrowded)
					if plan.Overcrowded > 0 {
						badgeVariant = components.BadgeDanger
					}
					components.Badge(badgeTxt, badgeVariant)
				})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
					maxShow := 12
					if mobile {
						maxShow = 8
					}
					showN := min(len(plan.Cages), maxShow)
					for i := 0; i < showN; i++ {
						cg := plan.Cages[i]
						renderBatchCagePill(tok, fmt.Sprintf("%s · %d", cg.CageCode, cg.TotalAnimals()))
					}
					if len(plan.Cages) > showN {
						last := plan.Cages[len(plan.Cages)-1]
						rem := len(plan.Cages) - showN - 1
						if rem > 0 {
							renderBatchCagePill(tok, fmt.Sprintf("+%d 笼… %s · %d", rem, last.CageCode, last.TotalAnimals()))
						} else {
							renderBatchCagePill(tok, fmt.Sprintf("%s · %d", last.CageCode, last.TotalAnimals()))
						}
					}
				})
			})
		}
	})
}

func renderBatchCagePill(tok theme.Tokens, label string) {
	ui.Box().Style(
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
	).Children(func() {
		ui.Text(label).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontFeatures("tnum"),
			style.TextColor(tok.Text),
			style.SingleLine(true),
		)
	})
}

// --- 2. Multi-Cage Selection, Schedule Templates, Delay Shift (+1d) & Attrition ---

func (w *Workspace) isVivariumCageSelected(id string) bool {
	return w.vivS2().selectedCageIDs[id]
}

func (w *Workspace) toggleVivariumCageSelection(id string) {
	st := w.vivS2()
	if st.selectedCageIDs[id] {
		delete(st.selectedCageIDs, id)
	} else {
		st.selectedCageIDs[id] = true
	}
	if len(st.selectedCageIDs) == 0 {
		st.tplMenuOpen = false
	}
	w.notifySelectionChanged()
	w.Invalidate()
}

// ToggleVivariumCageSelection toggles live selection for cage id in the Vivarium UI.
func (w *Workspace) ToggleVivariumCageSelection(id string) {
	if w == nil || strings.TrimSpace(id) == "" {
		return
	}
	w.toggleVivariumCageSelection(strings.TrimSpace(id))
}

func (w *Workspace) clearVivariumSelection() {
	st := w.vivS2()
	st.selectedCageIDs = map[string]bool{}
	st.tplMenuOpen = false
	w.notifySelectionChanged()
	w.Invalidate()
}

// ClearVivariumSelection clears all selected cages in the Vivarium UI.
func (w *Workspace) ClearVivariumSelection() {
	if w == nil {
		return
	}
	w.clearVivariumSelection()
}

// SelectVivariumCageIDs replaces the live GUI Vivarium cage selection set.
func (w *Workspace) SelectVivariumCageIDs(ids []string) {
	if w == nil {
		return
	}
	st := w.vivS2()
	next := make(map[string]bool, len(ids))
	for _, id := range ids {
		if t := strings.TrimSpace(id); t != "" {
			next[t] = true
		}
	}
	st.selectedCageIDs = next
	if len(st.selectedCageIDs) == 0 {
		st.tplMenuOpen = false
	}
	w.notifySelectionChanged()
	w.Invalidate()
}

func (w *Workspace) selectedVivariumCageIDs() []string {
	st := w.vivS2()
	var ids []string
	for _, cg := range w.VivariumCages {
		if st.selectedCageIDs[cg.ID] {
			ids = append(ids, cg.ID)
		}
	}
	return ids
}

// SelectedVivariumCageIDs returns the currently selected cage IDs in the live Vivarium UI.
func (w *Workspace) SelectedVivariumCageIDs() []string {
	if w == nil {
		return nil
	}
	w.EnsureVivariumLoaded()
	return w.selectedVivariumCageIDs()
}

func (w *Workspace) selectedVivariumRangeLabel() string {
	ids := w.selectedVivariumCageIDs()
	if len(ids) == 0 {
		return ""
	}
	var codes []string
	for _, id := range ids {
		if idx := w.findVivariumCageIdx(id); idx >= 0 {
			codes = append(codes, w.VivariumCages[idx].CageCode)
		}
	}
	if len(codes) == 1 {
		return codes[0]
	}
	return fmt.Sprintf("%s ~ %s", codes[0], codes[len(codes)-1])
}

// ApplyScheduleTemplateToSelected applies tpl starting on startDateYMD to all selected cages.
func (w *Workspace) ApplyScheduleTemplateToSelected(tpl vivarium.ScheduleTemplate, startDateYMD string) error {
	w.EnsureVivariumLoaded()
	ids := w.selectedVivariumCageIDs()
	if len(ids) == 0 {
		return fmt.Errorf("请先勾选至少 1 个笼位")
	}
	selected := make([]vivarium.CageInput, 0, len(ids))
	for _, id := range ids {
		if idx := w.findVivariumCageIdx(id); idx >= 0 {
			selected = append(selected, w.VivariumCages[idx].toEngineInput())
		}
	}
	updated, err := vivarium.ApplyScheduleTemplate(selected, tpl, startDateYMD)
	if err != nil {
		return err
	}
	for i, id := range ids {
		if idx := w.findVivariumCageIdx(id); idx >= 0 {
			w.VivariumCages[idx].Milestones = updated[i].Milestones
		}
	}
	if err := w.saveVivarium(); err != nil {
		return err
	}
	w.vivS2().tplMenuOpen = false
	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: fmt.Sprintf("已为 %d 笼套用「%s」（起始 %s）", len(ids), tpl.Name, startDateYMD),
		})
	}
	w.Invalidate()
	return nil
}

// ShiftSelectedVivariumMilestones shifts every incomplete milestone on selected cages by deltaDays.
func (w *Workspace) ShiftSelectedVivariumMilestones(deltaDays int) error {
	w.EnsureVivariumLoaded()
	ids := w.selectedVivariumCageIDs()
	if len(ids) == 0 {
		return fmt.Errorf("请先勾选至少 1 个笼位")
	}
	prevSnapshots := make([][]vivarium.Milestone, len(ids))
	selected := make([]vivarium.CageInput, 0, len(ids))
	for i, id := range ids {
		if idx := w.findVivariumCageIdx(id); idx >= 0 {
			prevSnapshots[i] = append([]vivarium.Milestone(nil), w.VivariumCages[idx].Milestones...)
			selected = append(selected, w.VivariumCages[idx].toEngineInput())
		}
	}
	updated, err := vivarium.ShiftCageMilestones(selected, deltaDays)
	if err != nil {
		return err
	}
	shiftedCount := 0
	for i := range updated {
		for j := range updated[i].Milestones {
			if j < len(prevSnapshots[i]) && updated[i].Milestones[j].DateYMD != prevSnapshots[i][j].DateYMD {
				shiftedCount++
			}
		}
	}
	if shiftedCount == 0 {
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{
				Tone:    kit.ToastInfo,
				Message: "所选笼卡暂无待办日程，未顺延",
			})
		}
		w.Invalidate()
		return nil
	}
	for i, id := range ids {
		if idx := w.findVivariumCageIdx(id); idx >= 0 {
			w.VivariumCages[idx].Milestones = updated[i].Milestones
		}
	}
	if err := w.saveVivarium(); err != nil {
		return err
	}
	if w.Callbacks.OnToast != nil {
		sign := "+"
		if deltaDays < 0 {
			sign = ""
		}
		idsCopy := append([]string(nil), ids...)
		w.Callbacks.OnToast(kit.Toast{
			Tone:      kit.ToastSuccess,
			Message:   fmt.Sprintf("已将 %d 笼 %d 个待办节点整体顺延 %s%dd", len(ids), shiftedCount, sign, deltaDays),
			UndoLabel: "撤销顺延",
			OnUndo: func() {
				for i, id := range idsCopy {
					if idx := w.findVivariumCageIdx(id); idx >= 0 {
						w.VivariumCages[idx].Milestones = prevSnapshots[i]
					}
				}
				_ = w.saveVivarium()
				w.Invalidate()
			},
		})
	}
	w.Invalidate()
	return nil
}

// RecordVivariumAttrition appends a structured ARRIVE 2.0 attrition entry and decrements headcount.
func (w *Workspace) RecordVivariumAttrition(cageID string, rec vivarium.AttritionRecord) bool {
	w.EnsureVivariumLoaded()
	idx := w.findVivariumCageIdx(cageID)
	if idx < 0 {
		return false
	}
	cg := &w.VivariumCages[idx]
	if cg.TotalAnimals() <= 0 {
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{
				Tone:    kit.ToastWarning,
				Message: "该笼存栏已为 0，无法继续登记减员",
			})
		}
		w.Invalidate()
		return false
	}
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("att-%d", time.Now().UnixNano())
	}
	if strings.TrimSpace(rec.DateYMD) == "" {
		rec.DateYMD = time.Now().Format("2006-01-02")
	}
	rec.CreatedAt = time.Now().Format("2006-01-02 15:04")
	cg.Attritions = append(cg.Attritions, rec)
	if rec.Sex == "F" && cg.FemaleCount > 0 {
		cg.FemaleCount--
	} else if rec.Sex == "M" && cg.MaleCount > 0 {
		cg.MaleCount--
	} else if cg.MaleCount > 0 {
		cg.MaleCount--
	} else if cg.FemaleCount > 0 {
		cg.FemaleCount--
	}
	archivedNow := false
	if cg.TotalAnimals() == 0 {
		cg.Status = "archived"
		archivedNow = true
	}
	cg.UpdatedAt = rec.CreatedAt
	_ = w.saveVivarium()
	if w.Callbacks.OnToast != nil {
		msg := fmt.Sprintf("%s 已记录%s（%s）", cg.CageCode, vivarium.AttritionCauseLabel(rec.Cause), firstNonEmptyStr(rec.AnimalID, "1 只"))
		if archivedNow {
			msg += " · 空笼已归档"
		}
		w.Callbacks.OnToast(kit.Toast{
			Tone:    kit.ToastInfo,
			Message: msg,
		})
	}
	w.Invalidate()
	return true
}

func renderVivariumSelectToggle(w *Workspace, tok theme.Tokens, cg VivariumCage) {
	sel := w.isVivariumCageSelected(cg.ID)
	btn := ui.ButtonBase().Key("viv-sel-" + cg.ID).Label("选择笼卡 " + cg.CageCode).
		Style(
			style.Width(float32(tok.IconBoxSize)),
			style.Height(float32(tok.IconBoxSize)),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Radius(float32(tok.ControlRadius)),
			style.NoShrink(true),
			style.Cursor(style.CursorPointer),
		)
	if sel {
		btn.Style(style.Background(tok.Text), style.BorderWidth(1), style.BorderColor(tok.Text))
	} else {
		btn.Style(style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderStrong))
	}
	btn.Children(func() {
		if sel {
			ui.Icon(lucide.Check()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Canvas))
		}
	})
	btn.OnClick(func() {
		w.toggleVivariumCageSelection(cg.ID)
	})
}

func renderVivariumBulkFloatingBar(w *Workspace, tok theme.Tokens) {
	st := w.vivS2()
	ids := w.selectedVivariumCageIDs()
	if len(ids) == 0 {
		return
	}
	mobile := isMobileToolsLayout()
	t := ui.Current().Theme()
	btnH := float32(tok.ButtonHeight)
	if mobile {
		btnH = t.Space(11)
	}
	templates := vivarium.BuiltinScheduleTemplates()
	if st.tplSelectedIdx < 0 || st.tplSelectedIdx >= len(templates) {
		st.tplSelectedIdx = 0
	}

	ui.Column().Key("viv-bulk-bar-wrap").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// Dark Leica 90/10 high-contrast contextual floating bar
		ui.Row().Key("viv-bulk-bar").Style(
			style.Width(style.Fill),
			style.Wrap(true),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Text),
		).Children(func() {
			rangeLbl := w.selectedVivariumRangeLabel()
			summary := fmt.Sprintf("台账已选 %d 笼", len(ids))
			if rangeLbl != "" {
				summary += " (" + rangeLbl + ")"
			}
			ui.Text(summary).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Bold),
				style.TextColor(tok.Canvas),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
				style.Grow(1),
				style.MinWidth(0),
			)

			renderDarkBarAction(tok, "viv-bulk-tpl", "套用体内日程 ▾", btnH, func() {
				st.tplMenuOpen = !st.tplMenuOpen
				w.Invalidate()
			})
			renderDarkBarAction(tok, "viv-bulk-shift", "整体顺延 +1d", btnH, func() {
				if err := w.ShiftSelectedVivariumMilestones(1); err != nil && w.Callbacks.OnToast != nil {
					w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				}
			})
			renderDarkBarAction(tok, "viv-bulk-harvest", "取材入 -80°C 盒", btnH, func() {
				w.OpenVivariumHarvestSheet(ids)
			})
			ui.ButtonBase().Key("viv-bulk-clear").Label("取消多选").
				Style(
					style.MinWidth(float32(tok.Spacing32)),
					style.MinHeight(btnH),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Canvas.Alpha(0.14)),
				).
				OnClick(func() {
					w.clearVivariumSelection()
				}).
				Children(func() {
					ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Canvas))
				})
		})

		// Inline editable template picker when expanded
		if st.tplMenuOpen {
			ui.Column().Key("viv-tpl-panel").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing12)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderStrong),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("选择体内日程模板（批量写入所选笼位并同步日历）").
						Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.6)).Children(func() {
						guardTextInputIME(components.TextBox(w.pool().String("viv-tpl-start", &st.tplStartDate), components.TextBoxOptions{Placeholder: "D0 YYYY-MM-DD"})).Key("viv-tpl-start")
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
					for i, tpl := range templates {
						i, tpl := i, tpl
						active := st.tplSelectedIdx == i
						bg, fg, bd := tok.RecessedWell, tok.Text, tok.Border
						if active {
							bg, fg, bd = tok.Text, tok.Canvas, tok.Text
						}
						btn := ui.ButtonBase().Key("viv-tpl-opt-"+tpl.ID).Label(tpl.Name).
							Style(
								style.MinHeight(btnH),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(bg),
								style.BorderWidth(1),
								style.BorderColor(bd),
							).
							OnClick(func() {
								st.tplSelectedIdx = i
								w.Invalidate()
							})
						btn.Children(func() {
							ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text(tpl.Name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
								subCol := tok.TextMuted
								if active {
									subCol = tok.Canvas.Alpha(0.78)
								}
								ui.Text(tpl.Summary).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(subCol), style.SingleLine(true))
							})
						})
					}
				})

				chosenTpl := templates[st.tplSelectedIdx]
				if chosenTpl.ID == "custom" {
					chosenTpl.Offsets = st.customOffsets
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.4)).Children(func() {
							guardTextInputIME(components.TextBox(w.pool().String("viv-custom-day", &st.customOffsetDays), components.TextBoxOptions{Placeholder: "D天"})).Key("viv-custom-day")
						})
						ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.4)).Children(func() {
							guardTextInputIME(components.TextBox(w.pool().String("viv-custom-name", &st.customOffsetName), components.TextBoxOptions{Placeholder: "如 D5 血常规/称重"})).Key("viv-custom-name")
						})
						components.Button("+ 添加偏移", components.ButtonSecondary).OnClick(func() {
							day, err := strconv.Atoi(strings.TrimSpace(st.customOffsetDays))
							if err != nil {
								day = 0
							}
							title := strings.TrimSpace(st.customOffsetName)
							if title == "" {
								title = fmt.Sprintf("D%d %s", day, vivarium.MilestoneKindLabel(st.customOffsetKind))
							}
							st.customOffsets = append(st.customOffsets, vivarium.ScheduleMilestoneOffset{
								DayOffset: day,
								Kind:      st.customOffsetKind,
								Title:     title,
							})
							st.customOffsetName = ""
							w.Invalidate()
						})
					})
				}

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("收起", components.ButtonGhost).OnClick(func() {
						st.tplMenuOpen = false
						w.Invalidate()
					})
					components.Button(fmt.Sprintf("套用「%s」到 %d 笼", chosenTpl.Name, len(ids)), components.ButtonPrimary).Key("viv-tpl-apply").OnClick(func() {
						if err := w.ApplyScheduleTemplateToSelected(chosenTpl, strings.TrimSpace(st.tplStartDate)); err != nil && w.Callbacks.OnToast != nil {
							w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
						}
					})
				})
			})
		}
	})
}

func renderDarkBarAction(tok theme.Tokens, key, label string, minH float32, onClick func()) {
	ui.ButtonBase().Key(key).Label(label).
		Style(
			style.MinHeight(minH),
			style.Padding(0, float32(tok.Spacing12)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Canvas.Alpha(0.16)),
			style.BorderWidth(1),
			style.BorderColor(tok.Canvas.Alpha(0.26)),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.NoShrink(true),
			style.Cursor(style.CursorPointer),
		).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Canvas),
				style.SingleLine(true),
			)
		})
}

func renderVivariumSidePeekSprint2(w *Workspace, tok theme.Tokens, cg *VivariumCage) {
	st := w.vivS2()
	isEmpty := cg.TotalAnimals() <= 0
	// Quick launch buttons: Glove Continuous Weighing + Terminal Harvest to Cryo Box
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
		weighBtn := components.Button("连续个体称重", components.ButtonSecondary).Key("viv-peek-weigh").OnClick(func() {
			if !isEmpty {
				w.OpenVivariumWeighSheet(cg.ID)
			}
		})
		harvestBtn := components.Button("终末取材入冻存盒", components.ButtonSecondary).Key("viv-peek-harvest").OnClick(func() {
			if !isEmpty {
				w.OpenVivariumHarvestSheet([]string{cg.ID})
			}
		})
		attrBtn := components.Button("记录减员 (ARRIVE 2.0)", components.ButtonGhost).Key("viv-peek-attrition-toggle").OnClick(func() {
			if !isEmpty {
				st.attritionOpen = !st.attritionOpen
				w.Invalidate()
			}
		})
		if isEmpty {
			weighBtn.Disabled(true)
			harvestBtn.Disabled(true)
			attrBtn.Disabled(true)
		}
		if isMobileToolsLayout() {
			mh := ui.Untrack(ui.Current().Theme).Space(11)
			weighBtn.Style(style.MinHeight(mh))
			harvestBtn.Style(style.MinHeight(mh))
			attrBtn.Style(style.MinHeight(mh))
		}
	})

	// Structured Attrition Form
	if st.attritionOpen {
		ui.Column().Key("viv-attrition-panel").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.RecessedWell),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("结构化减员记录（保留用于 ARRIVE 2.0 样本流）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
				for _, cause := range []vivarium.AttritionCause{vivarium.AttritionNatural, vivarium.AttritionEuthanasia, vivarium.AttritionOutlier} {
					cause := cause
					active := st.attritionCause == cause
					bg, fg := tok.Surface, tok.Text
					if active {
						bg, fg = tok.Text, tok.Canvas
					}
					ui.ButtonBase().Key("viv-att-cause-"+string(cause)).Label(vivarium.AttritionCauseLabel(cause)).
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(tok.Border)).
						OnClick(func() {
							st.attritionCause = cause
							w.Invalidate()
						}).
						Children(func() {
							ui.Text(vivarium.AttritionCauseLabel(cause)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(fg), style.SingleLine(true))
						})
				}
			})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.8)).Children(func() {
					guardTextInputIME(components.TextBox(w.pool().String("viv-att-animal", &st.attritionAnimalID), components.TextBoxOptions{Placeholder: "个体如 #2"})).Key("viv-att-animal")
				})
				ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.4)).Children(func() {
					guardTextInputIME(components.TextBox(w.pool().String("viv-att-date", &st.attritionDate), components.TextBoxOptions{Placeholder: "YYYY-MM-DD"})).Key("viv-att-date")
				})
				components.Button(func() string {
					if st.attritionSex == "F" {
						return "♀ 雌"
					}
					return "♂ 雄"
				}(), components.ButtonSecondary).OnClick(func() {
					if st.attritionSex == "F" {
						st.attritionSex = "M"
					} else {
						st.attritionSex = "F"
					}
					w.Invalidate()
				})
			})
			guardTextInputIME(components.TextBox(w.pool().String("viv-att-note", &st.attritionNote), components.TextBoxOptions{Placeholder: "备注原因（如达人道终点、异常离群）"})).Key("viv-att-note")
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
				components.Button("取消", components.ButtonGhost).OnClick(func() {
					st.attritionOpen = false
					w.Invalidate()
				})
				components.Button("确认记录减员", components.ButtonPrimary).Key("viv-att-save").OnClick(func() {
					if !w.allowQuickAction("viv-att-save:" + cg.ID) {
						return
					}
					if w.RecordVivariumAttrition(cg.ID, vivarium.AttritionRecord{
						AnimalID: strings.TrimSpace(st.attritionAnimalID),
						Cause:    st.attritionCause,
						DateYMD:  strings.TrimSpace(st.attritionDate),
						Sex:      st.attritionSex,
						Note:     strings.TrimSpace(st.attritionNote),
					}) {
						st.attritionOpen = false
						st.attritionAnimalID = ""
						st.attritionNote = ""
					}
				})
			})
		})
	}

	// Recorded ARRIVE 2.0 attrition summary
	if len(cg.Attritions) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Textf("减员流水（ARRIVE 2.0 · %d 条）", len(cg.Attritions)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			for _, rec := range cg.Attritions {
				ui.Textf("%s · %s %s %s", rec.DateYMD, vivarium.AttritionCauseLabel(rec.Cause), firstNonEmptyStr(rec.AnimalID, "—"), rec.Note).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
			}
		})
	}

	// Bidirectional Traceability refs: @cage.C-101 #1 <-> -80°C 盒#4 · A1
	if len(cg.HarvestRefs) > 0 {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Column().Key("viv-trace-refs").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Textf("终末取材冻存盒双向溯源（共 %d 管）", len(cg.HarvestRefs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			maxShow := min(6, len(cg.HarvestRefs))
			for i := 0; i < maxShow; i++ {
				ref := cg.HarvestRefs[i]
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("@cage.%s %s (%s) ↔ %s · %s", ref.SourceCageCode, ref.SourceAnimalID, ref.TissueType, ref.BoxName, ref.BoxSlot).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					components.Button("跳转", components.ButtonGhost).OnClick(func() {
						w.VivariumPeekOpen = false
						w.pantryDomainTab = 0
						w.OpenPantryBox(ref.BoxID, ref.BoxSlot)
						w.Invalidate()
					})
				})
			}
			if len(cg.HarvestRefs) > maxShow {
				ui.Textf("另有 %d 管溯源记录存于本笼档案", len(cg.HarvestRefs)-maxShow).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		})
	}
}

// --- 3. Mobile Glove-Friendly Continuous Individual Weighing + Gavage Calculator (Screen M1) ---

func (w *Workspace) nextWeighableCageIdx(fromIdx int) int {
	for i := fromIdx + 1; i < len(w.VivariumCages); i++ {
		if w.VivariumCages[i].TotalAnimals() > 0 {
			return i
		}
	}
	return -1
}

// CloseVivariumWeighSheet flushes any in-progress typed weight into draft state before closing.
func (w *Workspace) CloseVivariumWeighSheet() {
	st := w.vivS2()
	_ = st.commitCurrentAnimalToDraft(w)
	st.weighErr = ""
	st.weighOpen = false
	w.Invalidate()
}

// OpenVivariumWeighSheet opens Screen M1 for cageID (or the first non-empty cage if empty).
func (w *Workspace) OpenVivariumWeighSheet(cageID string) {
	w.EnsureVivariumLoaded()
	if len(w.VivariumCages) == 0 {
		return
	}
	targetID := cageID
	if targetID != "" {
		if idx := w.findVivariumCageIdx(targetID); idx >= 0 && w.VivariumCages[idx].TotalAnimals() <= 0 {
			return
		}
	}
	if targetID == "" || w.findVivariumCageIdx(targetID) < 0 {
		if first := w.nextWeighableCageIdx(-1); first >= 0 {
			targetID = w.VivariumCages[first].ID
		} else {
			return
		}
	}
	st := w.vivS2()
	st.weighOpen = true
	st.weighCageID = targetID
	st.weighAnimalIdx = 1
	st.loadWeighInputForCurrent(w)
	w.Invalidate()
}

func (st *vivariumSprint2State) loadWeighInputForCurrent(w *Workspace) {
	idx := w.findVivariumCageIdx(st.weighCageID)
	if idx < 0 {
		st.weighInputStr = ""
		return
	}
	cg := w.VivariumCages[idx]
	if dm := st.weighDraftByCage[cg.ID]; dm != nil {
		if v, ok := dm[st.weighAnimalIdx]; ok && v > 0 {
			st.weighInputStr = fmt.Sprintf("%.1f", v)
			return
		}
	}
	for _, iw := range cg.IndividualWeights {
		if iw.AnimalIndex == st.weighAnimalIdx && iw.CurrentG > 0 {
			st.weighInputStr = fmt.Sprintf("%.1f", iw.CurrentG)
			return
		}
	}
	st.weighInputStr = ""
}

func (st *vivariumSprint2State) validateCurrentWeighInput(w *Workspace) (val float64, maxW float64, ok bool, errMsg string) {
	raw := strings.TrimSpace(st.weighInputStr)
	if raw == "" {
		return 0, 0, true, ""
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		return 0, 0, true, ""
	}
	idx := w.findVivariumCageIdx(st.weighCageID)
	if idx >= 0 {
		maxW = vivarium.SpeciesMaxWeightG(string(w.VivariumCages[idx].Species))
		if maxW > 0 && v > maxW {
			return v, maxW, false, fmt.Sprintf("输入体重 %.1f g 超出物种生理上限（%.0f g），无法保存，请核对输入", v, maxW)
		}
	}
	return v, maxW, true, ""
}

func (st *vivariumSprint2State) commitCurrentAnimalToDraft(w *Workspace) bool {
	v, _, ok, errMsg := st.validateCurrentWeighInput(w)
	if !ok {
		st.weighErr = errMsg
		return false
	}
	st.weighErr = ""
	if v <= 0 {
		return true
	}
	if st.weighDraftByCage[st.weighCageID] == nil {
		st.weighDraftByCage[st.weighCageID] = map[int]float64{}
	}
	st.weighDraftByCage[st.weighCageID][st.weighAnimalIdx] = roundToTenth(v)
	return true
}

func (w *Workspace) currentWeighFactorMLPer10g() float64 {
	st := w.vivS2()
	if st.weighCustomMode {
		if v, err := strconv.ParseFloat(strings.TrimSpace(st.weighCustomMLPerKg), 64); err == nil && v > 0 {
			return vivarium.CalcGavageFactorFromMLPerKg(v)
		}
	}
	if st.weighGavageFactor <= 0 {
		return 0.1
	}
	return st.weighGavageFactor
}

func (w *Workspace) saveCurrentWeighCage(advanceNext bool) bool {
	w.EnsureVivariumLoaded()
	st := w.vivS2()
	if !st.commitCurrentAnimalToDraft(w) {
		w.Invalidate()
		return false
	}
	idx := w.findVivariumCageIdx(st.weighCageID)
	if idx < 0 {
		return false
	}
	cg := &w.VivariumCages[idx]
	maxW := vivarium.SpeciesMaxWeightG(string(cg.Species))
	dm := st.weighDraftByCage[cg.ID]
	for aIdx, wt := range dm {
		if maxW > 0 && wt > maxW {
			st.weighAnimalIdx = aIdx
			st.weighInputStr = fmt.Sprintf("%.1f", wt)
			st.weighErr = fmt.Sprintf("个体 #%d 体重 %.1f g 超出物种生理上限（%.0f g），无法保存，请核对输入", aIdx, wt, maxW)
			w.Invalidate()
			return false
		}
	}
	st.weighErr = ""
	nowStr := time.Now().Format("2006-01-02 15:04")
	today := time.Now().Format("2006-01-02")

	// Merge draft weights into IndividualWeights while preserving D0 baseline.
	byIdx := map[int]vivarium.IndividualWeight{}
	for _, iw := range cg.IndividualWeights {
		byIdx[iw.AnimalIndex] = iw
	}
	for aIdx, wt := range dm {
		iw := byIdx[aIdx]
		iw.AnimalIndex = aIdx
		iw.AnimalID = fmt.Sprintf("#%d", aIdx)
		if iw.BaselineG <= 0 {
			if cg.WeightG > 0 {
				iw.BaselineG = cg.WeightG
			} else {
				iw.BaselineG = wt
			}
		}
		iw.CurrentG = wt
		iw.UpdatedAt = nowStr
		byIdx[aIdx] = iw
	}

	keys := make([]int, 0, len(byIdx))
	for k := range byIdx {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var sum float64
	var cnt int
	merged := make([]vivarium.IndividualWeight, 0, len(keys))
	for _, k := range keys {
		iw := byIdx[k]
		merged = append(merged, iw)
		if iw.CurrentG > 0 {
			sum += iw.CurrentG
			cnt++
		}
	}
	cg.IndividualWeights = merged
	if cnt > 0 {
		avg := roundToTenth(sum / float64(cnt))
		cg.WeightG = avg
		note := fmt.Sprintf("个体连续称重(%d只)", cnt)
		updatedToday := false
		for i := range cg.WeightHistory {
			if cg.WeightHistory[i].Date == today {
				cg.WeightHistory[i].WeightG = avg
				cg.WeightHistory[i].Note = note
				updatedToday = true
				break
			}
		}
		if !updatedToday {
			cg.WeightHistory = append(cg.WeightHistory, WeightEntry{Date: today, WeightG: avg, Note: note})
		}
	}
	cg.UpdatedAt = nowStr
	_ = w.saveVivarium()

	if nextIdx := w.nextWeighableCageIdx(idx); advanceNext && nextIdx >= 0 {
		nextCage := w.VivariumCages[nextIdx]
		st.weighCageID = nextCage.ID
		st.weighAnimalIdx = 1
		st.loadWeighInputForCurrent(w)
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已保存 %s 称重，进入 %s", cg.CageCode, nextCage.CageCode)})
		}
	} else {
		st.weighOpen = false
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已保存 %s 称重（%d 只）", cg.CageCode, cnt)})
		}
	}
	w.Invalidate()
	return true
}

func renderVivariumWeighOverlay(w *Workspace, tok theme.Tokens) {
	st := w.vivS2()
	if !st.weighOpen {
		return
	}
	idx := w.findVivariumCageIdx(st.weighCageID)
	if idx < 0 {
		st.weighOpen = false
		return
	}
	cg := w.VivariumCages[idx]
	totalN := max(1, cg.TotalAnimals())
	if st.weighAnimalIdx < 1 || st.weighAnimalIdx > totalN {
		st.weighAnimalIdx = 1
	}

	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left

	// Resolve D0 baseline and current readout for active animal.
	baseline := cg.WeightG
	savedMap := map[int]vivarium.IndividualWeight{}
	for _, iw := range cg.IndividualWeights {
		savedMap[iw.AnimalIndex] = iw
	}
	if iw, ok := savedMap[st.weighAnimalIdx]; ok && iw.BaselineG > 0 {
		baseline = iw.BaselineG
	}
	curWeight, _ := strconv.ParseFloat(strings.TrimSpace(st.weighInputStr), 64)
	maxWeight := vivarium.SpeciesMaxWeightG(string(cg.Species))
	overMaxWeight := curWeight > 0 && curWeight > maxWeight
	factor := w.currentWeighFactorMLPer10g()
	gavageML := 0.0
	if !overMaxWeight {
		gavageML = vivarium.CalcGavageVolumeML(curWeight, factor)
	}
	dropPct, humaneAlert := vivarium.IndividualWeightLossPct(baseline, curWeight)
	if overMaxWeight {
		humaneAlert = false
	}
	deltaPct := vivarium.WeightDeltaPct(baseline, curWeight)

	// Glove-friendly sizes (>= 52px keypad keys, >= 48px primary actions).
	keyH := max(float32(52), t.Space(13))
	actH := max(float32(48), t.Space(12))

	nextCageLabel := "保存并完成"
	nextWeighIdx := w.nextWeighableCageIdx(idx)
	hasNextCage := nextWeighIdx >= 0
	if hasNextCage {
		nextCageLabel = fmt.Sprintf("保存并进 %s →", w.VivariumCages[nextWeighIdx].CageCode)
	}
	nextAnimalIdx := st.weighAnimalIdx + 1
	if nextAnimalIdx > totalN {
		nextAnimalIdx = 1
	}

	applyWeighKey := func(k string) {
		mygo.Haptics.Selection()
		st.weighErr = ""
		switch k {
		case "⌫":
			if len(st.weighInputStr) > 0 {
				st.weighInputStr = st.weighInputStr[:len(st.weighInputStr)-1]
			}
		case ".":
			if !strings.Contains(st.weighInputStr, ".") {
				if st.weighInputStr == "" {
					st.weighInputStr = "0."
				} else {
					st.weighInputStr += "."
				}
			}
		default:
			if len(st.weighInputStr) < 7 {
				st.weighInputStr += k
			}
		}
		w.Invalidate()
	}

	commitAndAdvanceWeigh := func() {
		if st.weighAnimalIdx < totalN {
			if !st.commitCurrentAnimalToDraft(w) {
				w.Invalidate()
				return
			}
			nxt := st.weighAnimalIdx + 1
			if nxt > totalN {
				nxt = 1
			}
			st.weighAnimalIdx = nxt
			st.loadWeighInputForCurrent(w)
			w.Invalidate()
			return
		}
		w.saveCurrentWeighCage(hasNextCage)
	}

	ui.Overlay(func() {
		sheet := ui.Column().Key("viv-weigh-sheet").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(tok.Canvas),
		).Modal().OverlayShortcut(0, ui.KeyEscape, w.CloseVivariumWeighSheet)
		if !st.weighCustomMode {
			// Bind physical desktop keyboard keys (0-9, ., Backspace, Enter) at overlay level
			// so bench PC users can type weights directly without header buttons stealing Enter.
			digitKeys := []struct {
				key ui.Key
				ch  string
			}{
				{ui.Key0, "0"}, {ui.Key1, "1"}, {ui.Key2, "2"}, {ui.Key3, "3"}, {ui.Key4, "4"},
				{ui.Key5, "5"}, {ui.Key6, "6"}, {ui.Key7, "7"}, {ui.Key8, "8"}, {ui.Key9, "9"},
				{ui.KeyPeriod, "."}, {ui.KeyBackspace, "⌫"}, {ui.KeyDelete, "⌫"},
			}
			for _, dk := range digitKeys {
				dk := dk
				sheet.OverlayShortcut(0, dk.key, func() {
					applyWeighKey(dk.ch)
				})
			}
			sheet.OverlayShortcut(0, ui.KeyEnter, func() {
				commitAndAdvanceWeigh()
			})
		}
		sheet.Children(func() {
			// Header
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe),
				style.MinHeight(t.Space(12)+topSafe),
				style.Align(style.Center),
				style.Gap(t.Space(2)),
				style.Background(tok.Surface),
			).Children(func() {
				components.Button("← 动物房", components.ButtonGhost).Key("viv-weigh-close").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
					w.CloseVivariumWeighSheet()
				})
				ui.Textf("%s · %s", cg.CageCode, cg.Strain).
					Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Box().Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(tok.RecessedWell),
					style.NoShrink(true),
				).Children(func() {
					ui.Textf("%d / %d 笼", idx+1, len(w.VivariumCages)).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.Column().Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.Basis(0),
				style.MinHeight(0),
				style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(3)+bottomSafe, t.Space(4)+leftSafe),
				style.Gap(t.Space(3)),
			).Children(func() {
				// Fit standard 5-mouse SPF cages neatly onto 1 row (never stranding #5 alone on row 2).
				pillCols := 4
				if totalN == 5 {
					pillCols = 5
				} else if totalN > 0 && totalN < 4 {
					pillCols = totalN
				}
				dm := st.weighDraftByCage[cg.ID]
				ui.Column().Key("viv-weigh-pills").Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					for rowStart := 1; rowStart <= totalN; rowStart += pillCols {
						rowEnd := min(rowStart+pillCols-1, totalN)
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							for a := rowStart; a <= rowEnd; a++ {
								a := a
								active := a == st.weighAnimalIdx
								val := 0.0
								if dm != nil && dm[a] > 0 {
									val = dm[a]
								} else if iw, ok := savedMap[a]; ok && iw.CurrentG > 0 {
									val = iw.CurrentG
								}
								subTxt := "待测"
								titleTxt := fmt.Sprintf("#%d", a)
								if active {
									subTxt = "称重中"
									if st.weighInputStr != "" {
										subTxt = st.weighInputStr + " g"
									}
								} else if val > 0 {
									titleTxt = fmt.Sprintf("#%d ✓", a)
									subTxt = fmt.Sprintf("%.1f g", val)
								}
								bg, fg, subCol, bd := tok.Surface, tok.Text, tok.TextMuted, tok.Border
								if active {
									bg, fg, subCol, bd = tok.Text, tok.Canvas, tok.Canvas.Alpha(0.8), tok.Text
								}
								pill := ui.ButtonBase().Key(fmt.Sprintf("viv-weigh-pill-%d", a)).Label(fmt.Sprintf("个体 #%d", a)).
									Style(
										style.Grow(1),
										style.Basis(0),
										style.MinWidth(0),
										style.MinHeight(t.Space(12)),
										style.Padding(t.Space(1), t.Space(2)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(bg),
										style.BorderWidth(1),
										style.BorderColor(bd),
										style.Align(style.Center),
										style.Justify(style.Center),
									).
									OnClick(func() {
										if !st.commitCurrentAnimalToDraft(w) {
											w.Invalidate()
											return
										}
										st.weighAnimalIdx = a
										st.loadWeighInputForCurrent(w)
										w.Invalidate()
									})
								pill.Children(func() {
									ui.Column().Style(style.Align(style.Center)).Children(func() {
										ui.Text(titleTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
										ui.Text(subTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(subCol), style.SingleLine(true))
									})
								})
							}
							for pad := rowEnd - rowStart + 1; pad < pillCols; pad++ {
								ui.Box().Style(
									style.Grow(1),
									style.Basis(0),
									style.MinWidth(0),
									style.Padding(t.Space(1), t.Space(2)),
									style.BorderWidth(1),
									style.BorderColor(style.Transparent),
								)
							}
						})
					}
				})

				// Center split readout card: Weight (g) + Live Gavage Volume (mL)
				cardBorder := tok.Border
				if humaneAlert || overMaxWeight || st.weighErr != "" {
					cardBorder = tok.Danger
				}
				if st.weighErr != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, st.weighErr, "", nil)
				} else if overMaxWeight {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger,
						fmt.Sprintf("超出物种生理上限（%.0f g），请核对输入", maxWeight), "", nil)
				}
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(t.Space(3)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(cardBorder),
					style.Gap(t.Space(3)),
					style.Align(style.Center),
				).Children(func() {
					// Left: Weight readout (razor-clean: number + live delta only when triggered)
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Textf("个体 #%d", st.weighAnimalIdx).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						displayW := st.weighInputStr
						if displayW == "" {
							displayW = "0.0"
						}
						wtCol := tok.Text
						if humaneAlert || overMaxWeight {
							wtCol = tok.DangerText
						}
						ui.Text(displayW+" g").Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(wtCol), style.FontFeatures("tnum"), style.SingleLine(true))
						if overMaxWeight {
							ui.Text("超出物种生理上限").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.DangerText))
						} else if baseline > 0 && curWeight > 0 {
							if humaneAlert {
								ui.Textf("较 D0 -%.1f%% · 达人道终点", dropPct).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.DangerText), style.FontFeatures("tnum"))
							} else {
								sign := "+"
								if deltaPct < 0 {
									sign = ""
								}
								ui.Textf("较 D0 %s%.1f%%", sign, deltaPct).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
							}
						}
					})

					// Right: Selectable Gavage Calculator card (compact toggle, zero filler copy)
					factorLabel := fmt.Sprintf("%.2g mL/10g", factor)
					if st.weighCustomMode {
						factorLabel = fmt.Sprintf("%s mL/kg", st.weighCustomMLPerKg)
					}
					ui.ButtonBase().Key("viv-gavage-factor-btn").Label("切换灌胃剂量系数").
						Style(
							style.Grow(1),
							style.Basis(0),
							style.MinWidth(0),
							style.MinHeight(t.Space(16)),
							style.Padding(t.Space(2), t.Space(3)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.RecessedWell),
							style.BorderWidth(1),
							style.BorderColor(tok.Border),
							style.Justify(style.Center),
						).
						OnClick(func() {
							if !st.weighCustomMode && math.Abs(st.weighGavageFactor-0.1) < 0.001 {
								st.weighGavageFactor = 0.2
							} else if !st.weighCustomMode && math.Abs(st.weighGavageFactor-0.2) < 0.001 {
								st.weighCustomMode = true
							} else {
								st.weighCustomMode = false
								st.weighGavageFactor = 0.1
							}
							w.Invalidate()
						}).
						Children(func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(t.Space(1))).Children(func() {
									ui.Textf("灌胃量 · %s", factorLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									ui.Icon(lucide.ChevronDown()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
								})
								gavText := fmt.Sprintf("%.2f mL", gavageML)
								gavCol := tok.Text
								if overMaxWeight {
									gavText = "—"
									gavCol = tok.DangerText
								}
								ui.Text(gavText).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(gavCol), style.FontFeatures("tnum"), style.SingleLine(true))
							})
						})
				})

				if st.weighCustomMode {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Text("系数 (mL/kg):").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							mlkgBox := components.TextBox(w.pool().String("viv-custom-mlkg", &st.weighCustomMLPerKg), components.TextBoxOptions{Placeholder: "如 10 (=0.1 mL/10g)"})
							mlkgBox.Key("viv-custom-mlkg")
							guardTextInputIME(mlkgBox)
							mlkgBox.OnChange(func() {
								if ui.Untrack(mlkgBox.Composing) {
									return
								}
								w.Invalidate()
							})
						})
					})
				}

				// Compact baseline strip; warning pill appears ONLY when >=20% drop actually triggers
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(t.Space(2))).Children(func() {
					ui.Box().Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.RecessedWell),
					).Children(func() {
						if baseline > 0 {
							ui.Textf("D0 基线 %.1f g", baseline).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true))
						} else {
							ui.Text("D0 基线 · 本次建档").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						}
					})
					if humaneAlert {
						ui.Box().Key("viv-weigh-humane-alert").Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.DangerBg),
						).Children(func() {
							ui.Textf("降幅 -%.1f%% · 达人道终点", dropPct).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.DangerText), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					}
				})

				// Mini Weight Trend Sparkline filling the middle area cleanly
				renderWeighTrendSparkline(tok, cg, st.weighAnimalIdx, baseline, curWeight, overMaxWeight, humaneAlert, dm, savedMap, totalN)

				// Oversized glove-friendly numeric keypad (>= 52px tall keys)
				rows := [][]string{
					{"1", "2", "3"},
					{"4", "5", "6"},
					{"7", "8", "9"},
					{".", "0", "⌫"},
				}
				ui.Column().Key("viv-weigh-keypad").Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					for _, row := range rows {
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							for _, k := range row {
								k := k
								bg := tok.Surface
								if k == "." || k == "⌫" {
									bg = tok.RecessedWell
								}
								btn := ui.ButtonBase().Key("viv-key-"+k).Label("按键 "+k).
									Style(
										style.Grow(1),
										style.Basis(0),
										style.MinHeight(keyH),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(bg),
										style.BorderWidth(1),
										style.BorderColor(tok.Border),
										style.Align(style.Center),
										style.Justify(style.Center),
									).
									OnClick(func() {
										applyWeighKey(k)
									})
								theme.ApplyTactilePress(btn)
								btn.Children(func() {
									if k == "⌫" {
										ui.Icon(lucide.Delete()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.Text))
									} else {
										ui.Text(k).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
									}
								})
							}
						})
					}
				})

				// Bottom full-width action buttons (>= 48px tall)
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.ButtonBase().Key("viv-weigh-next-animal").Label(fmt.Sprintf("下一只 #%d", nextAnimalIdx)).
						Style(
							style.Grow(1),
							style.Basis(0),
							style.MinHeight(actH),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Surface),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderStrong),
							style.Align(style.Center),
							style.Justify(style.Center),
						).
						OnClick(func() {
							if !st.commitCurrentAnimalToDraft(w) {
								w.Invalidate()
								return
							}
							st.weighAnimalIdx = nextAnimalIdx
							st.loadWeighInputForCurrent(w)
							w.Invalidate()
						}).
						Children(func() {
							ui.Textf("下一只 #%d", nextAnimalIdx).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
						})

					ui.ButtonBase().Key("viv-weigh-save-next").Label(nextCageLabel).
						Style(
							style.Grow(2),
							style.Basis(0),
							style.MinHeight(actH),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Text),
							style.Align(style.Center),
							style.Justify(style.Center),
						).
						OnClick(func() {
							w.saveCurrentWeighCage(hasNextCage)
						}).
						Children(func() {
							ui.Text(nextCageLabel).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Canvas), style.SingleLine(true))
						})
				})
			})
		})
	})
}

// renderWeighTrendSparkline draws a sleek, zero-clutter GPU weight-trend card
// inside the mobile weighing view between the readout card and keypad.
func renderWeighTrendSparkline(
	tok theme.Tokens,
	cg VivariumCage,
	animalIdx int,
	baseline, curWeight float64,
	overMaxWeight, humaneAlert bool,
	draftMap map[int]float64,
	savedMap map[int]vivarium.IndividualWeight,
	totalN int,
) {
	measured := 0
	for a := 1; a <= totalN; a++ {
		if draftMap != nil && draftMap[a] > 0 {
			measured++
		} else if iw, ok := savedMap[a]; ok && iw.CurrentG > 0 {
			measured++
		} else if a == animalIdx && curWeight > 0 && !overMaxWeight {
			measured++
		}
	}

	type sparkPt struct {
		label string
		val   float64
		live  bool
	}
	var pts []sparkPt
	for _, we := range cg.WeightHistory {
		if we.WeightG > 0 {
			lbl := we.Date
			if len(lbl) >= 10 {
				lbl = lbl[5:]
			}
			pts = append(pts, sparkPt{label: lbl, val: we.WeightG})
		}
	}
	if len(pts) == 0 && baseline > 0 {
		pts = append(pts, sparkPt{label: "D0", val: baseline})
	}
	if curWeight > 0 && !overMaxWeight {
		pts = append(pts, sparkPt{label: "本次", val: curWeight, live: true})
	}

	t := ui.Untrack(ui.Current().Theme)
	ui.Column().Key("viv-weigh-sparkline").Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.Basis(0),
		style.MinHeight(float32(tok.Spacing48)*2.0),
		style.Padding(t.Space(3)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(t.Space(2)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(t.Space(2))).Children(func() {
			ui.Textf("体重趋势 · #%d", animalIdx).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
			summary := fmt.Sprintf("本笼已测 %d/%d", measured, totalN)
			if baseline > 0 && curWeight > 0 && !overMaxWeight {
				deltaG := curWeight - baseline
				sign := "+"
				if deltaG < 0 {
					sign = ""
				}
				summary = fmt.Sprintf("%s%.1f g · 已测 %d/%d", sign, deltaG, measured, totalN)
			}
			ui.Text(summary).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})

		lineCol := tok.InfoText
		if humaneAlert {
			lineCol = tok.Danger
		}
		gridCol := tok.BorderSubtle
		baseCol := tok.BorderStrong.Alpha(0.7)
		warnCol := tok.Danger.Alpha(0.45)
		dotBg := tok.Surface
		lblCol := tok.TextMuted

		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(float32(tok.Spacing48)*1.1)).Draw(func(p *ui.Painter, r ui.Rect) {
			padL := float32(tok.Spacing4)
			padR := float32(tok.Spacing24) + float32(tok.Spacing8)
			padT := float32(tok.Spacing8)
			padB := float32(tok.Spacing16)
			plotW := max(float32(16), r.W-padL-padR)
			plotH := max(float32(16), r.H-padT-padB)
			x0 := r.X + padL
			y0 := r.Y + padT

			// Subtle frame hairlines
			p.Line(x0, y0, x0+plotW, y0, 1, gridCol)
			p.Line(x0, y0+plotH, x0+plotW, y0+plotH, 1, gridCol)

			if len(pts) == 0 {
				p.Line(x0, y0+plotH*0.5, x0+plotW, y0+plotH*0.5, 1, baseCol)
				return
			}

			minV, maxV := pts[0].val, pts[0].val
			for _, pt := range pts {
				if pt.val < minV {
					minV = pt.val
				}
				if pt.val > maxV {
					maxV = pt.val
				}
			}
			if baseline > 0 {
				if baseline < minV {
					minV = baseline
				}
				if baseline > maxV {
					maxV = baseline
				}
				thresh := baseline * 0.8
				if humaneAlert || minV <= baseline*0.88 {
					if thresh < minV {
						minV = thresh
					}
				}
			}
			span := maxV - minV
			if span < 0.5 {
				span = max(1.0, maxV*0.16)
				minV -= span * 0.5
				maxV += span * 0.5
			} else {
				pad := span * 0.18
				minV -= pad
				maxV += pad
			}
			toY := func(v float64) float32 {
				norm := (v - minV) / (maxV - minV)
				if norm < 0 {
					norm = 0
				} else if norm > 1 {
					norm = 1
				}
				return y0 + plotH - float32(norm)*plotH
			}

			// D0 baseline reference hairline
			if baseline > 0 {
				by := toY(baseline)
				p.Line(x0, by, x0+plotW, by, 1, baseCol)
				p.Text(p.ShapeText("D0", style.FontSize(float32(tok.TextMeta)-2), 0), x0+plotW+float32(tok.Spacing4), by-5, lblCol)
				thresh := baseline * 0.8
				if thresh >= minV && thresh <= maxV {
					ty := toY(thresh)
					p.Line(x0, ty, x0+plotW, ty, 1, warnCol)
					p.Text(p.ShapeText("-20%", style.FontSize(float32(tok.TextMeta)-2), 0), x0+plotW+float32(tok.Spacing4), ty-5, warnCol)
				}
			}

			// Smooth diagonal polyline via ui.Path + crisp point markers
			if len(pts) > 1 {
				spark := &ui.Path{}
				for i, pt := range pts {
					px := x0 + plotW*float32(i)/float32(len(pts)-1)
					py := toY(pt.val)
					if i == 0 {
						spark.MoveTo(px, py)
					} else {
						spark.LineTo(px, py)
					}
				}
				p.StrokePath(spark, 2, lineCol)
			}
			for i, pt := range pts {
				var px float32
				if len(pts) == 1 {
					px = x0 + plotW*0.5
				} else {
					px = x0 + plotW*float32(i)/float32(len(pts)-1)
				}
				py := toY(pt.val)
				dotR := float32(3.5)
				if pt.live || i == len(pts)-1 {
					dotR = 5.0
				}
				p.Fill(ui.Rect{X: px - dotR - 1.5, Y: py - dotR - 1.5, W: (dotR + 1.5) * 2, H: (dotR + 1.5) * 2}, dotBg, dotR+1.5)
				p.Fill(ui.Rect{X: px - dotR, Y: py - dotR, W: dotR * 2, H: dotR * 2}, lineCol, dotR)
			}

			// Minimal X-axis first/last labels
			firstLbl := pts[0].label
			lastLbl := pts[len(pts)-1].label
			p.Text(p.ShapeText(firstLbl, style.FontSize(float32(tok.TextMeta)-2), 0), x0, y0+plotH+3, lblCol)
			if len(pts) > 1 && lastLbl != firstLbl {
				p.Text(p.ShapeText(lastLbl, style.FontSize(float32(tok.TextMeta)-2), 0), max(x0+float32(tok.Spacing32), x0+plotW-float32(tok.Spacing24)), y0+plotH+3, lblCol)
			}
		})
	})
}

// --- 4. Terminal Tissue Harvest -> -80°C Cryo Box Bidirectional Traceability (Screen M3 & Panel B) ---

// OpenVivariumHarvestSheet opens Screen M3 for one or more cages.
func (w *Workspace) OpenVivariumHarvestSheet(cageIDs []string) {
	w.EnsureVivariumLoaded()
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	if len(cageIDs) == 0 && len(w.VivariumCages) > 0 {
		cageIDs = []string{w.VivariumCages[0].ID}
	}
	if len(cageIDs) == 0 {
		return
	}
	st := w.vivS2()
	st.harvestOpen = true
	st.harvestCageIDs = append([]string(nil), cageIDs...)
	st.harvestAnimalSel = map[string]map[int]bool{}
	for _, id := range cageIDs {
		idx := w.findVivariumCageIdx(id)
		if idx < 0 {
			continue
		}
		cg := w.VivariumCages[idx]
		n := max(1, cg.TotalAnimals())
		sel := map[int]bool{}
		for a := 1; a <= n; a++ {
			sel[a] = true
		}
		st.harvestAnimalSel[id] = sel
	}
	if st.harvestTargetBoxID == "" || !w.hasBoxID(st.harvestTargetBoxID) {
		st.harvestTargetBoxID = w.defaultHarvestCryoBoxID()
	}
	w.Invalidate()
}

func isLN2CryoBox(b PantryBox) bool {
	z := strings.ToLower(strings.TrimSpace(b.ZoneKey))
	n := strings.ToLower(strings.TrimSpace(b.Name))
	return strings.Contains(z, "196") || strings.Contains(n, "196") || strings.Contains(n, "液氮") || strings.Contains(z, "ln2")
}

func isMinus80CryoBox(b PantryBox) bool {
	if isLN2CryoBox(b) {
		return false
	}
	z := strings.ToLower(strings.TrimSpace(b.ZoneKey))
	n := strings.ToLower(strings.TrimSpace(b.Name))
	return z == "-80" || strings.HasPrefix(z, "-80") || strings.Contains(n, "-80")
}

func (w *Workspace) defaultHarvestCryoBoxID() string {
	for _, b := range w.PantryBoxes {
		if isMinus80CryoBox(b) {
			return b.ID
		}
	}
	for _, b := range w.PantryBoxes {
		if !isLN2CryoBox(b) {
			return b.ID
		}
	}
	if len(w.PantryBoxes) > 0 {
		return w.PantryBoxes[0].ID
	}
	return ""
}

func (w *Workspace) hasBoxID(id string) bool {
	for _, b := range w.PantryBoxes {
		if b.ID == id {
			return true
		}
	}
	return false
}

func (w *Workspace) harvestTargetBox() (PantryBox, bool) {
	st := w.vivS2()
	if st.harvestTargetBoxID != "" {
		if b, ok := w.FindPantryBox(st.harvestTargetBoxID); ok {
			return b, true
		}
	}
	if defID := w.defaultHarvestCryoBoxID(); defID != "" {
		if b, ok := w.FindPantryBox(defID); ok {
			return b, true
		}
	}
	// Virtual default 9x9 box preview when no -80°C box exists yet.
	return PantryBox{
		ID:      "box-cryo-default",
		Name:    "-80°C 盒#4",
		Kind:    BoxCryo9x9,
		ZoneKey: "-80",
		Rows:    9,
		Cols:    9,
	}, false
}

func (w *Workspace) existingOccupiedSlotsForBox(boxID string) []vivarium.ExistingSlotItem {
	var out []vivarium.ExistingSlotItem
	for _, it := range w.Pantry.Items {
		meta := w.PantryMeta[it.ID]
		if meta.BoxID != boxID {
			continue
		}
		for _, sl := range ItemBoxSlots(meta) {
			out = append(out, vivarium.ExistingSlotItem{BoxID: boxID, Slot: sl})
		}
	}
	return out
}

func (w *Workspace) previewHarvestAllocations() ([]vivarium.HarvestCryoRef, PantryBox, error) {
	st := w.vivS2()
	box, _ := w.harvestTargetBox()
	existing := w.existingOccupiedSlotsForBox(box.ID)
	spec := vivarium.CryoBoxSpec{ID: box.ID, Name: box.Name, Rows: box.Rows, Cols: box.Cols}
	var allRefs []vivarium.HarvestCryoRef
	for _, id := range st.harvestCageIDs {
		idx := w.findVivariumCageIdx(id)
		if idx < 0 {
			continue
		}
		cg := w.VivariumCages[idx]
		selMap := st.harvestAnimalSel[id]
		var animals []int
		for a, on := range selMap {
			if on {
				animals = append(animals, a)
			}
		}
		sort.Ints(animals)
		if len(animals) == 0 {
			continue
		}
		refs, err := vivarium.AllocateHarvestCryoSlots(cg.toEngineInput(), animals, st.harvestTissues, spec, existing)
		if err != nil {
			return nil, box, err
		}
		for _, r := range refs {
			allRefs = append(allRefs, r)
			existing = append(existing, vivarium.ExistingSlotItem{BoxID: box.ID, Slot: r.BoxSlot})
		}
	}
	if len(allRefs) == 0 {
		return nil, box, fmt.Errorf("请至少勾选 1 只动物和 1 种取材组织")
	}
	return allRefs, box, nil
}

// CommitHarvestToCryoBox writes harvested tubes into w.Pantry.Items / w.PantryMeta
// and stores bidirectional cage <-> box/slot references on both records.
func (w *Workspace) CommitHarvestToCryoBox() ([]vivarium.HarvestCryoRef, error) {
	w.EnsureVivariumLoaded()
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	refs, box, err := w.previewHarvestAllocations()
	if err != nil {
		return nil, err
	}
	// Persist default -80°C box if it was only virtual.
	if !w.hasBoxID(box.ID) {
		w.PantryBoxes = append(w.PantryBoxes, box)
		_ = w.savePantryBoxes()
		w.vivS2().harvestTargetBoxID = box.ID
	}

	nowNano := time.Now().UnixNano()
	for i := range refs {
		ref := &refs[i]
		loc := FormatBoxLocation(box.ZoneKey, box.Name, ref.BoxSlot)
		var itemID string
		if w.Callbacks.UpsertPantry != nil {
			saved, uErr := w.Callbacks.UpsertPantry(runs.PantryUpsert{
				Name:        ref.ItemName,
				Location:    loc,
				PurchasedOn: ref.HarvestedOn,
			})
			if uErr != nil {
				return nil, uErr
			}
			itemID = saved.ID
			found := false
			for j := range w.Pantry.Items {
				if w.Pantry.Items[j].ID == saved.ID {
					w.Pantry.Items[j] = saved
					found = true
					break
				}
			}
			if !found {
				w.Pantry.Items = append(w.Pantry.Items, saved)
			}
		} else {
			itemID = fmt.Sprintf("harv-%d-%03d", nowNano, i+1)
			w.Pantry.Items = append(w.Pantry.Items, runs.PantryItem{
				ID:          itemID,
				LabelCode:   fmt.Sprintf("T-%s-%s", ref.SourceCageCode, ref.BoxSlot),
				Name:        ref.ItemName,
				Location:    loc,
				PurchasedOn: ref.HarvestedOn,
				Status:      "unopened",
			})
		}
		ref.ItemID = itemID

		traceLine := vivarium.FormatTraceLine(*ref)
		meta := w.PantryMeta[itemID]
		meta.ItemType = "biosample"
		meta.SampleKind = "tissue"
		meta.VesselID = labsticker.VesselCryovial2
		meta.BoxID = box.ID
		meta.BoxSlot = ref.BoxSlot
		meta.BoxSlots = []string{ref.BoxSlot}
		meta.FrozenOn = ref.HarvestedOn
		meta.RemainingQty = 1
		meta.QtyUnit = "管"
		meta.Notes = fmt.Sprintf("%s\n来源 @cage.%s %s · %s", traceLine, ref.SourceCageCode, ref.SourceAnimalID, ref.TissueType)
		w.PantryMeta[itemID] = meta

		if cIdx := w.findVivariumCageIdx(ref.SourceCageID); cIdx >= 0 {
			w.VivariumCages[cIdx].HarvestRefs = append(w.VivariumCages[cIdx].HarvestRefs, *ref)
			w.VivariumCages[cIdx].UpdatedAt = time.Now().Format("2006-01-02 15:04")
		}
	}

	_ = w.savePantryMeta()
	_ = w.saveVivarium()

	slots := make([]string, len(refs))
	for i, r := range refs {
		slots[i] = r.BoxSlot
	}
	st := w.vivS2()
	st.harvestOpen = false
	first := refs[0]
	st.harvestLastRef = &first
	st.harvestLastSummary = fmt.Sprintf("@cage.%s %s（%s） → %s · %s", first.SourceCageCode, first.SourceAnimalID, strings.Join(st.harvestTissues, "·"), box.Name, vivarium.FormatSlotRange(slots))

	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: fmt.Sprintf("已写入 %d 管至 %s（%s）并建立双向溯源", len(refs), box.Name, vivarium.FormatSlotRange(slots)),
		})
	}
	w.Invalidate()
	return refs, nil
}

// TraceAnimalFromPantryItem resolves the originating cage/animal/tissue record from a cryo tube itemID.
func (w *Workspace) TraceAnimalFromPantryItem(itemID string) (vivarium.HarvestCryoRef, bool) {
	w.EnsurePantryMetaLoaded()
	if meta, ok := w.PantryMeta[itemID]; ok {
		if ref, ok := vivarium.ParseTraceLine(meta.Notes); ok {
			ref.ItemID = itemID
			return ref, true
		}
	}
	w.EnsureVivariumLoaded()
	for _, cg := range w.VivariumCages {
		for _, ref := range cg.HarvestRefs {
			if ref.ItemID == itemID {
				return ref, true
			}
		}
	}
	return vivarium.HarvestCryoRef{}, false
}

func renderVivariumHarvestOverlay(w *Workspace, tok theme.Tokens) {
	st := w.vivS2()
	if !st.harvestOpen {
		return
	}
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left

	refs, box, allocErr := w.previewHarvestAllocations()
	previewSlots := map[string]string{}
	slotList := make([]string, 0, len(refs))
	for _, r := range refs {
		previewSlots[r.BoxSlot] = r.BoxSlot
		slotList = append(slotList, r.BoxSlot)
	}
	occupiedSlots := map[string]bool{}
	for _, ex := range w.existingOccupiedSlotsForBox(box.ID) {
		occupiedSlots[ex.Slot] = true
	}

	backLabel := "← 返回"
	if len(st.harvestCageIDs) > 0 {
		if idx := w.findVivariumCageIdx(st.harvestCageIDs[0]); idx >= 0 {
			backLabel = "← " + w.VivariumCages[idx].CageCode
		}
	}
	actH := max(float32(48), t.Space(12))
	presetTissues := []string{"海马", "皮层", "血清", "肝脏"}

	ui.Overlay(func() {
		ui.Column().Key("viv-harvest-sheet").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(tok.Canvas),
		).Modal().Children(func() {
			ui.Shortcut(0, ui.KeyEscape, func() {
				st.harvestOpen = false
				w.Invalidate()
			})
			// Header
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe),
				style.MinHeight(t.Space(12)+topSafe),
				style.Align(style.Center),
				style.Gap(t.Space(2)),
				style.Background(tok.Surface),
			).Children(func() {
				components.Button(backLabel, components.ButtonGhost).Key("viv-harv-close").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
					st.harvestOpen = false
					w.Invalidate()
				})
				ui.Text("终末取材入冻存盒").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
				ui.Box().Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(tok.RecessedWell),
					style.NoShrink(true),
				).Children(func() {
					ui.Textf("%d 管", len(refs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true))
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe),
					style.Gap(t.Space(3)),
				).Children(func() {
					// Source summary
					var srcParts []string
					for _, id := range st.harvestCageIDs {
						if idx := w.findVivariumCageIdx(id); idx >= 0 {
							cg := w.VivariumCages[idx]
							var nums []string
							for a, on := range st.harvestAnimalSel[id] {
								if on {
									nums = append(nums, fmt.Sprintf("#%d", a))
								}
							}
							sort.Strings(nums)
							srcParts = append(srcParts, fmt.Sprintf("%s（%s）", cg.CageCode, strings.Join(nums, ", ")))
						}
					}
					ui.Text("来源："+strings.Join(srcParts, " · ")+" · 勾选取材组织自动顺序排孔").
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

					// Tissue toggle chips
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
						allTissues := append([]string(nil), presetTissues...)
						for _, tName := range st.harvestTissues {
							found := false
							for _, p := range allTissues {
								if p == tName {
									found = true
									break
								}
							}
							if !found {
								allTissues = append(allTissues, tName)
							}
						}
						for _, tName := range allTissues {
							tName := tName
							active := false
							for _, cur := range st.harvestTissues {
								if cur == tName {
									active = true
									break
								}
							}
							bg, fg, bd := tok.Surface, tok.Text, tok.Border
							label := tName
							if active {
								bg, fg, bd = tok.Text, tok.Canvas, tok.Text
								label = tName + " ✓"
							}
							ui.ButtonBase().Key("viv-harv-tissue-"+tName).Label(label).
								Style(
									style.MinHeight(t.Space(11)),
									style.Padding(0, float32(tok.Spacing12)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(bg),
									style.BorderWidth(1),
									style.BorderColor(bd),
									style.Align(style.Center),
									style.Justify(style.Center),
								).
								OnClick(func() {
									if active {
										next := make([]string, 0, len(st.harvestTissues))
										for _, cur := range st.harvestTissues {
											if cur != tName {
												next = append(next, cur)
											}
										}
										st.harvestTissues = next
									} else {
										st.harvestTissues = append(st.harvestTissues, tName)
									}
									w.Invalidate()
								}).
								Children(func() {
									ui.Text(label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(fg), style.SingleLine(true))
								})
						}
						ui.ButtonBase().Key("viv-harv-tissue-add").Label("+ 自定义").
							Style(
								style.MinHeight(t.Space(11)),
								style.Padding(0, float32(tok.Spacing12)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.RecessedWell),
								style.BorderWidth(1),
								style.BorderColor(tok.Border),
								style.Align(style.Center),
								style.Justify(style.Center),
							).
							OnClick(func() {
								st.harvestAddingTissue = !st.harvestAddingTissue
								w.Invalidate()
							}).
							Children(func() {
								ui.Text("+ 自定义").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.SingleLine(true))
							})
					})

					if st.harvestAddingTissue {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								guardTextInputIME(components.TextBox(w.pool().String("viv-harv-custom-t", &st.harvestCustomTissue), components.TextBoxOptions{Placeholder: "输入组织名（如 脾脏、肾脏）"})).Key("viv-harv-custom-t").Style(style.MinHeight(t.Space(11)))
							})
							components.Button("添加", components.ButtonPrimary).Style(style.MinHeight(t.Space(11))).OnClick(func() {
								nm := strings.TrimSpace(st.harvestCustomTissue)
								if nm != "" {
									st.harvestTissues = append(st.harvestTissues, nm)
									st.harvestCustomTissue = ""
									st.harvestAddingTissue = false
									w.Invalidate()
								}
							})
						})
					}

					// Target box selector + slot range hint
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(t.Space(2))).Children(func() {
						ui.Textf("目标盒：%s（%d×%d）", box.Name, box.Rows, box.Cols).
							Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						if len(slotList) > 0 {
							ui.Text("自动排入 "+vivarium.FormatSlotRange(slotList)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						}
					})
					if len(w.PantryBoxes) > 1 {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
							for _, b := range w.PantryBoxes {
								b := b
								active := b.ID == box.ID
								bg, fg := tok.RecessedWell, tok.TextMuted
								if active {
									bg, fg = tok.Text, tok.Canvas
								}
								ui.ButtonBase().Key("viv-harv-box-"+b.ID).Label(b.Name).
									Style(style.MinHeight(t.Space(11)), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).
									OnClick(func() {
										st.harvestTargetBoxID = b.ID
										w.Invalidate()
									}).
									Children(func() {
										ui.Text(b.Name).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true))
									})
							}
						})
					}

					if allocErr != nil {
						kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, allocErr.Error(), "", nil)
					}

					// Clean 9x9 geometric slot grid (Screen M3)
					ui.Column().Key("viv-harv-grid").Style(
						style.Width(style.Fill),
						style.Padding(t.Space(2)),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.Border),
						style.Gap(t.Space(1)),
					).Children(func() {
						for r := 0; r < box.Rows; r++ {
							ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
								for col := 0; col < box.Cols; col++ {
									sl := FormatBoxSlot(r, col)
									isAlloc := previewSlots[sl] != ""
									isOcc := occupiedSlots[sl]
									bg := tok.Canvas
									bd := tok.BorderSubtle
									if isOcc {
										bg = tok.Fill3
										bd = tok.Border
									}
									if isAlloc {
										bg = tok.Text
										bd = tok.Text
									}
									cell := ui.Box().Style(
										style.Grow(1),
										style.Basis(0),
										style.MinHeight(t.Space(8)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(bg),
										style.BorderWidth(1),
										style.BorderColor(bd),
										style.Align(style.Center),
										style.Justify(style.Center),
									)
									if isAlloc {
										cell.Children(func() {
											ui.Text(sl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Canvas), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									}
								}
							})
						}
					})

					// Bidirectional trace preview strip (Board 03 Panel B style)
					if len(refs) > 0 {
						ui.Row().Style(
							style.Width(style.Fill),
							style.Padding(t.Space(2), t.Space(3)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.RecessedWell),
							style.Align(style.Center),
							style.Gap(t.Space(2)),
						).Children(func() {
							geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("双向溯源"))
							ui.Textf("@cage.%s · %s ↔ %s · %s", refs[0].SourceCageCode, strings.Join(st.harvestTissues, "·"), box.Name, vivarium.FormatSlotRange(slotList)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						})
					}
				})
			})

			// Bottom full-width commit CTA (>= 48px)
			ui.Box().Style(
				style.Width(style.Fill),
				style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(3)+bottomSafe, t.Space(4)+leftSafe),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
			).Children(func() {
				needed := 0
				for _, cid := range st.harvestCageIDs {
					for _, on := range st.harvestAnimalSel[cid] {
						if on {
							needed += len(st.harvestTissues)
						}
					}
				}
				freeSlots := max(0, box.Rows*box.Cols-len(occupiedSlots))
				ctaLbl := fmt.Sprintf("写入 %d 管并建立笼号双向溯源", len(refs))
				if allocErr != nil && needed > freeSlots {
					ctaLbl = fmt.Sprintf("空位不足（需 %d / 剩 %d）", needed, freeSlots)
				}
				btn := ui.ButtonBase().Key("viv-harv-commit").Label(ctaLbl).
					Style(
						style.Width(style.Fill),
						style.MinHeight(actH),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Text),
						style.Align(style.Center),
						style.Justify(style.Center),
					)
				if allocErr != nil || len(refs) == 0 {
					btn.Disabled(true)
				}
				btn.OnClick(func() {
					if _, err := w.CommitHarvestToCryoBox(); err != nil && w.Callbacks.OnToast != nil {
						w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
					}
				})
				btn.Children(func() {
					ui.Text(ctaLbl).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Canvas), style.SingleLine(true))
				})
			})
		})
	})
}
