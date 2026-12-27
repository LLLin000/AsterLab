package tools

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/search"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
)

// WeightEntry records a dated body-weight measurement for ARRIVE 2.0 & welfare tracking.
type WeightEntry struct {
	Date    string  `json:"date"`
	WeightG float64 `json:"weightG"`
	Note    string  `json:"note,omitempty"`
}

// VivariumCage models one animal housing cage / aquarium unit backed by
// IACUC compliance, ARRIVE 2.0 genetic/census fields, and GB 14925-2023 density rules.
type VivariumCage struct {
	ID             string                     `json:"id"`
	CageCode       string                     `json:"cageCode"`
	Species        labsticker.AnimalSpeciesID `json:"species"`
	Strain         string                     `json:"strain"`
	Genotype       string                     `json:"genotype,omitempty"`
	MaleCount      int                        `json:"maleCount"`
	FemaleCount    int                        `json:"femaleCount"`
	FacilityGrade  string                     `json:"facilityGrade"` // SPF | conventional | isolator | aquatic
	Room           string                     `json:"room"`
	RackPos        string                     `json:"rackPos"`
	DOB            string                     `json:"dob,omitempty"`
	ArrivedOn      string                     `json:"arrivedOn,omitempty"`
	QuarantineDays int                        `json:"quarantineDays,omitempty"`
	WeightG        float64                    `json:"weightG,omitempty"`
	WeightHistory  []WeightEntry              `json:"weightHistory,omitempty"`
	IACUCNo        string                     `json:"iacucNo,omitempty"`
	IACUCExpiresOn string                     `json:"iacucExpiresOn,omitempty"`
	Milestones     []vivarium.Milestone       `json:"milestones,omitempty"`
	Vendor         string                     `json:"vendor,omitempty"`
	CertNo         string                     `json:"certNo,omitempty"`
	IDMethod       string                     `json:"idMethod,omitempty"`
	AnimalIDs      string                     `json:"animalIds,omitempty"`
	Status            string                      `json:"status"` // quarantine | active | in_study | breeding | archived
	ExperimentRef     string                      `json:"experimentRef,omitempty"`
	Group             string                      `json:"group,omitempty"`
	MaxCapacity       int                         `json:"maxCapacity,omitempty"`
	HealthNotes       string                      `json:"healthNotes,omitempty"`
	UpdatedAt         string                      `json:"updatedAt,omitempty"`
	IndividualWeights []vivarium.IndividualWeight `json:"individualWeights,omitempty"`
	HarvestRefs       []vivarium.HarvestCryoRef   `json:"harvestRefs,omitempty"`
	Attritions        []vivarium.AttritionRecord  `json:"attritions,omitempty"`
}

// TotalAnimals returns total headcount (male + female) in the cage.
func (c VivariumCage) TotalAnimals() int {
	m := max(0, c.MaleCount)
	f := max(0, c.FemaleCount)
	return m + f
}

// CageOccupancyCapacity returns the visual capacity denominator for a cage's occupancy bar
// so a 5-mouse cage at 4 mice shows 80% occupied rather than falsely remaining 100% full.
func (c VivariumCage) CageOccupancyCapacity() int {
	total := c.TotalAnimals()
	capN := c.MaxCapacity
	if capN <= 0 {
		capN = vivarium.DensityLimitForSpecies(string(c.Species))
	}
	if capN < 5 && (c.Species == "" || strings.HasPrefix(string(c.Species), "mouse")) {
		capN = 5
	}
	if capN <= 0 {
		capN = 5
	}
	if total > capN {
		capN = total
	}
	return capN
}

// EnsureVivariumLoaded lazily loads saved cages from Callbacks.LoadVivarium.
// It does not lock vivariumLoaded when no loader is configured or when loading fails,
// so mounting/reopening a Vault always loads persisted cages cleanly.
func (w *Workspace) EnsureVivariumLoaded() {
	if w.vivariumLoaded {
		return
	}
	if w.Callbacks.LoadVivarium == nil {
		return
	}
	cages, err := w.Callbacks.LoadVivarium()
	if err != nil {
		return
	}
	w.vivariumLoaded = true
	if cages != nil {
		w.VivariumCages = append([]VivariumCage(nil), cages...)
	} else {
		w.VivariumCages = nil
	}
}

func (w *Workspace) saveVivarium() error {
	// Guard against overwriting persisted cages from an unloaded empty workspace.
	if w.Callbacks.LoadVivarium != nil && !w.vivariumLoaded {
		w.EnsureVivariumLoaded()
		if !w.vivariumLoaded {
			return fmt.Errorf("动物房台账尚未载入，已阻止覆盖保存")
		}
	}
	var err error
	if w.Callbacks.SaveVivarium != nil {
		err = w.Callbacks.SaveVivarium(w.VivariumCages)
	}
	if err == nil && w.Callbacks.OnScheduleChanged != nil {
		w.Callbacks.OnScheduleChanged()
	}
	return err
}

func (c VivariumCage) toEngineInput() vivarium.CageInput {
	pts := make([]vivarium.WeightPoint, 0, len(c.WeightHistory))
	for _, wp := range c.WeightHistory {
		pts = append(pts, vivarium.WeightPoint{Date: wp.Date, WeightG: wp.WeightG, Note: wp.Note})
	}
	return vivarium.CageInput{
		ID:             c.ID,
		CageCode:       c.CageCode,
		Species:        string(c.Species),
		Strain:         c.Strain,
		Genotype:       c.Genotype,
		Room:           c.Room,
		RackPos:        c.RackPos,
		DOB:            c.DOB,
		ArrivedOn:      c.ArrivedOn,
		QuarantineDays: c.QuarantineDays,
		IACUCNo:        c.IACUCNo,
		IACUCExpiresOn: c.IACUCExpiresOn,
		Status:         c.Status,
		ExperimentRef:  c.ExperimentRef,
		MaleCount:      c.MaleCount,
		FemaleCount:    c.FemaleCount,
		WeightG:        c.WeightG,
		WeightHistory:  pts,
		Milestones:     c.Milestones,
	}
}

// VivariumWelfareReport computes GB 14925 stocking density + weight-loss humane endpoint alerts.
func VivariumWelfareReport(c VivariumCage) vivarium.WelfareReport {
	return vivarium.AssessWelfare(c.toEngineInput())
}

// OpenVivariumCageByID switches Pantry to the animal facility domain and opens SidePeek for cage id.
func (w *Workspace) OpenVivariumCageByID(id string) bool {
	w.pantryDomainTab = 1
	w.EnsureVivariumLoaded()
	for _, cg := range w.VivariumCages {
		if cg.ID == id {
			w.OpenVivariumPeek(cg)
			return true
		}
	}
	return false
}

// OpenNewVivariumDialogOnDate opens the new animal cage registration modal pre-filled with ArrivedOn=dateYMD.
func (w *Workspace) OpenNewVivariumDialogOnDate(dateYMD string) {
	w.pantryDomainTab = 1
	w.OpenNewVivariumDialog()
	if strings.TrimSpace(dateYMD) != "" {
		w.vivariumDraft.ArrivedOn = dateYMD
		w.vivariumDraft.QuarantineDays = 7
	}
}

// ToggleVivariumMilestoneDone flips milestone completion state, persists to disk, and returns its title.
func (w *Workspace) ToggleVivariumMilestoneDone(cageID, milestoneID string) (string, bool) {
	w.EnsureVivariumLoaded()
	for i := range w.VivariumCages {
		if w.VivariumCages[i].ID != cageID {
			continue
		}
		for j := range w.VivariumCages[i].Milestones {
			ms := &w.VivariumCages[i].Milestones[j]
			if ms.ID == milestoneID {
				ms.Done = !ms.Done
				if ms.Done {
					ms.DoneAt = time.Now().Format("2006-01-02")
				} else {
					ms.DoneAt = ""
				}
				_ = w.saveVivarium()
				return fmt.Sprintf("%s · %s", w.VivariumCages[i].CageCode, firstNonEmptyStr(ms.Title, vivarium.MilestoneKindLabel(ms.Kind))), ms.Done
			}
		}
	}
	return "", false
}

// SplitVivariumCage splits animals out of parentID into a new child cage using internal/vivarium rules,
// preserving upcoming milestones and assigning a facility-wide non-conflicting rack coordinate.
func (w *Workspace) SplitVivariumCage(parentID string, splitMale, splitFemale int) (VivariumCage, bool) {
	w.EnsureVivariumLoaded()
	idx := w.findVivariumCageIdx(parentID)
	if idx < 0 {
		return VivariumCage{}, false
	}
	parent := w.VivariumCages[idx]
	occupied := make([]string, 0, len(w.VivariumCages))
	for _, cg := range w.VivariumCages {
		if strings.TrimSpace(cg.RackPos) != "" {
			occupied = append(occupied, cg.RackPos)
		}
	}
	childCode := fmt.Sprintf("%s-S%d", parent.CageCode, len(w.VivariumCages)+1)
	updIn, childIn, err := vivarium.ComputeSplitWithOccupied(parent.toEngineInput(), childCode, splitMale, splitFemale, occupied, time.Now())
	if err != nil {
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		}
		return VivariumCage{}, false
	}
	parent.MaleCount = updIn.MaleCount
	parent.FemaleCount = updIn.FemaleCount
	w.VivariumCages[idx] = parent

	child := parent
	child.ID = childIn.ID
	child.CageCode = childIn.CageCode
	child.RackPos = childIn.RackPos
	child.MaleCount = childIn.MaleCount
	child.FemaleCount = childIn.FemaleCount
	child.Status = childIn.Status
	if len(childIn.Milestones) > 0 {
		child.Milestones = append([]vivarium.Milestone(nil), childIn.Milestones...)
	} else {
		child.Milestones = nil
	}
	if len(parent.WeightHistory) > 0 {
		child.WeightHistory = append([]WeightEntry(nil), parent.WeightHistory...)
	}
	w.VivariumCages = append(w.VivariumCages, child)
	w.vivariumSplitOpen = false
	_ = w.saveVivarium()

	if w.Callbacks.OnToast != nil {
		origParent := parent
		origParent.MaleCount += splitMale
		origParent.FemaleCount += splitFemale
		childID := child.ID
		w.Callbacks.OnToast(kit.Toast{
			Tone:      kit.ToastSuccess,
			Message:   fmt.Sprintf("已分笼新建 %s · %s（%d♂/%d♀）", child.CageCode, child.RackPos, splitMale, splitFemale),
			UndoLabel: "撤销分笼",
			OnUndo: func() {
				if pIdx := w.findVivariumCageIdx(origParent.ID); pIdx >= 0 {
					w.VivariumCages[pIdx].MaleCount = origParent.MaleCount
					w.VivariumCages[pIdx].FemaleCount = origParent.FemaleCount
				}
				if cIdx := w.findVivariumCageIdx(childID); cIdx >= 0 {
					w.VivariumCages = append(w.VivariumCages[:cIdx], w.VivariumCages[cIdx+1:]...)
				}
				_ = w.saveVivarium()
			},
		})
	}
	return child, true
}

// ProjectVivariumCalendarEvents projects animal arrival, quarantine clearance, milestones,
// and IACUC expiration alerts into shared Calendar Event projections.
func (w *Workspace) ProjectVivariumCalendarEvents(today time.Time) []schedule.Event {
	w.EnsureVivariumLoaded()
	inputs := make([]vivarium.CageInput, 0, len(w.VivariumCages))
	for _, cg := range w.VivariumCages {
		inputs = append(inputs, cg.toEngineInput())
	}
	return vivarium.ProjectCalendarEvents(inputs, today)
}

// VivariumAgeLabel computes live biological age (weeks or days) from YYYY-MM-DD DOB.
func VivariumAgeLabel(dob string, now time.Time) string {
	dob = strings.TrimSpace(dob)
	if dob == "" {
		return "—"
	}
	parsed, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return dob
	}
	days := int(now.Sub(parsed).Hours() / 24)
	if days < 0 {
		return "0 日龄"
	}
	if days < 21 {
		return fmt.Sprintf("%d 日龄", days)
	}
	return fmt.Sprintf("%.1f 周龄", float64(days)/7.0)
}

// VivariumDensityWarning checks GB 14925-2023 recommended single-cage occupancy thresholds.
func VivariumDensityWarning(c VivariumCage) string {
	return VivariumWelfareReport(c).DensityWarning
}

func vivariumGradeLabel(grade string) string {
	switch strings.TrimSpace(grade) {
	case "conventional":
		return "普通实验环境"
	case "isolator":
		return "隔离器无菌区"
	case "aquatic":
		return "水生动物循环系统"
	default:
		return "SPF 屏障环境"
	}
}

func vivariumStatusInfo(status string) (string, components.BadgeVariant) {
	switch strings.TrimSpace(status) {
	case "quarantine":
		return "检疫适应", components.BadgeWarning
	case "in_study":
		return "实验中", components.BadgeAccent
	case "breeding":
		return "繁育配对", components.BadgeSuccess
	case "archived":
		return "已终末归档", components.BadgeNeutral
	default:
		return "正常在养", components.BadgeSuccess
	}
}

func vivariumCageStatusInfo(cg VivariumCage) (string, components.BadgeVariant) {
	if cg.Status == "archived" && cg.TotalAnimals() == 0 {
		return "空笼已归档", components.BadgeNeutral
	}
	return vivariumStatusInfo(cg.Status)
}

func vivariumStatusGlyph(tok theme.Tokens, status, label string) {
	state := geo.StatusDone
	fg := tok.TextMuted
	switch strings.TrimSpace(status) {
	case "quarantine":
		state = geo.StatusBlocked
		fg = tok.WarningText
	case "in_study":
		state = geo.StatusActive
		fg = tok.Accent
	case "breeding":
		state = geo.StatusDone
		fg = tok.Success
	case "archived":
		state = geo.StatusExcluded
		fg = tok.TextMuted
	default:
		state = geo.StatusDone
		fg = tok.Success
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
		opts := []geo.StatusOption{geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(label)}
		if state == geo.StatusDone {
			opts = append(opts, geo.WithSignalDone())
		}
		geo.StatusGlyph(tok.Tokens, state, opts...)
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
	})
}

func formatVivariumIACUC(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToUpper(v), "IACUC") {
		return v
	}
	return "IACUC " + v
}

func isDarkVivariumTheme(tok theme.Tokens) bool {
	return float64(tok.Canvas.R)*0.299+float64(tok.Canvas.G)*0.587+float64(tok.Canvas.B)*0.114 < 0.45
}

func renderVivariumAnimalSticker(tok theme.Tokens, species labsticker.AnimalSpeciesID, size float32) {
	if isDarkVivariumTheme(tok) && species == labsticker.AnimalMouseBlack {
		pad := float32(tok.Spacing4)
		ui.Box().Style(
			style.Padding(pad),
			style.Radius(float32(tok.PillRadius)),
			style.Background(tok.Elevated),
			style.BorderWidth(1),
			style.BorderColor(tok.Line2),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.NoShrink(true),
		).Children(func() {
			labsticker.RenderAnimalSticker(species, size)
		})
		return
	}
	labsticker.RenderAnimalSticker(species, size)
}

func vivariumSexRatioBar(tok theme.Tokens, cg VivariumCage, height, width float32) {
	total := cg.TotalAnimals()
	if total <= 0 {
		return
	}
	capN := cg.CageOccupancyCapacity()
	mFrac := float32(max(0, cg.MaleCount)) / float32(capN)
	fFrac := float32(max(0, cg.FemaleCount)) / float32(capN)
	mCol := tok.InfoText
	fCol := tok.TextMuted.Alpha(0.35)
	if VivariumDensityWarning(cg) != "" {
		mCol = tok.Danger
		fCol = tok.Danger.Alpha(0.35)
	}
	opts := []geo.RatioOption{
		geo.WithRatioHeight(height),
		geo.WithRatioLabel(fmt.Sprintf("%s 存栏 %d/%d（%d♂/%d♀）", cg.CageCode, total, capN, cg.MaleCount, cg.FemaleCount)),
	}
	if width > 0 {
		opts = append(opts, geo.WithRatioWidth(width))
	}
	geo.RatioBar(tok.Tokens, []geo.RatioSegment{
		{Fraction: mFrac, Color: mCol, Label: "雄性"},
		{Fraction: fFrac, Color: fCol, Label: "雌性"},
	}, opts...)
}

func roundToTenth(v float64) float64 {
	return math.Round(v*10.0) / 10.0
}

// DefaultWeightGForSpecies returns a sensible baseline adult body weight (g)
// for a newly created cage card of the given species.
func DefaultWeightGForSpecies(id labsticker.AnimalSpeciesID) float64 {
	switch id {
	case labsticker.AnimalRat:
		return 200.0
	case labsticker.AnimalMouseWhite, labsticker.AnimalMouseBlack, labsticker.AnimalMouseNude:
		return 20.0
	case labsticker.AnimalRabbit:
		return 2000.0
	case labsticker.AnimalGuineaPig:
		return 350.0
	case labsticker.AnimalBeagle:
		return 10000.0
	case labsticker.AnimalZebrafish:
		return 0.5
	default:
		return 20.0
	}
}

// SelectVivariumDraftSpecies switches species in the cage dialog and adjusts
// default headcount and baseline weight on new cages so species like Rat
// immediately comply with GB 14925-2023 and never inherit mouse weight.
// DefaultGenotypeForSpecies returns the default genotype label for a newly registered animal species.
func DefaultGenotypeForSpecies(id labsticker.AnimalSpeciesID) string {
	return vivarium.DefaultGenotypeForSpecies(string(id))
}

func (w *Workspace) SelectVivariumDraftSpecies(sp labsticker.AnimalSpec) {
	prevDefaultGeno := DefaultGenotypeForSpecies(w.vivariumDraft.Species)
	w.vivariumDraft.Species = sp.ID
	if strings.TrimSpace(w.vivariumDraft.FacilityGrade) == "" || w.vivariumEditingID == "" {
		w.vivariumDraft.FacilityGrade = sp.DefaultGrade
	}
	if w.vivariumEditingID == "" {
		w.vivariumDraft.Strain = strings.Split(sp.CommonStrains, " · ")[0]
		curGeno := strings.TrimSpace(w.vivariumDraft.Genotype)
		if curGeno == "" || curGeno == "WT" || curGeno == prevDefaultGeno {
			w.vivariumDraft.Genotype = DefaultGenotypeForSpecies(sp.ID)
		}
		defW := DefaultWeightGForSpecies(sp.ID)
		w.vivariumWeightF = defW
		w.vivariumDraft.WeightG = defW
		w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", defW)
		limit := vivarium.DensityLimitForSpecies(string(sp.ID))
		curMale := max(0, int(w.vivariumMaleF+0.5))
		curFemale := max(0, int(w.vivariumFemaleF+0.5))
		if curMale+curFemale > limit {
			if curFemale == 0 {
				curMale = limit
			} else if curMale == 0 {
				curFemale = limit
			} else {
				curMale = min(curMale, limit)
				curFemale = max(0, limit-curMale)
			}
			w.vivariumMaleF = float64(curMale)
			w.vivariumFemaleF = float64(curFemale)
			w.vivariumDraft.MaleCount = curMale
			w.vivariumDraft.FemaleCount = curFemale
		}
	}
}

func (w *Workspace) vivariumFormSnapshot() string {
	return strings.Join([]string{
		w.vivariumDraft.CageCode,
		string(w.vivariumDraft.Species),
		w.vivariumDraft.Strain,
		w.vivariumDraft.Genotype,
		strconv.Itoa(int(w.vivariumMaleF + 0.5)),
		strconv.Itoa(int(w.vivariumFemaleF + 0.5)),
		strconv.FormatFloat(roundToTenth(w.vivariumWeightF), 'f', 1, 64),
		w.vivariumDraft.FacilityGrade,
		w.vivariumDraft.Room,
		w.vivariumDraft.RackPos,
		w.vivariumDraft.DOB,
		w.vivariumDraft.ArrivedOn,
		strconv.Itoa(w.vivariumDraft.QuarantineDays),
		w.vivariumDraft.IACUCNo,
		w.vivariumDraft.IACUCExpiresOn,
		w.vivariumDraft.Vendor,
		w.vivariumDraft.AnimalIDs,
		w.vivariumDraft.Status,
		w.vivariumDraft.ExperimentRef,
		w.vivariumDraft.HealthNotes,
	}, "\x00")
}

func (w *Workspace) captureVivariumFormSnapshot() {
	w.vivariumInitialSnapshot = w.vivariumFormSnapshot()
}

// IsVivariumFormDirty reports whether the open cage dialog has unsaved user edits.
func (w *Workspace) IsVivariumFormDirty() bool {
	if !w.VivariumDialogOpen {
		return false
	}
	return w.vivariumInitialSnapshot != "" && w.vivariumFormSnapshot() != w.vivariumInitialSnapshot
}

// RequestCloseVivariumDialog closes the cage dialog cleanly when untouched, or shows
// the dirty-form confirmation guard when unsaved edits exist.
func (w *Workspace) RequestCloseVivariumDialog() bool {
	if w.IsVivariumFormDirty() {
		w.setVivariumDirtyConfirm(true)
		return false
	}
	w.VivariumDialogOpen = false
	w.setVivariumDirtyConfirm(false)
	w.vivariumDialogErr = ""
	w.Invalidate()
	return true
}

// ForceCloseVivariumDialog discards unsaved edits and closes the cage dialog.
func (w *Workspace) ForceCloseVivariumDialog() {
	w.VivariumDialogOpen = false
	w.setVivariumDirtyConfirm(false)
	w.vivariumDialogErr = ""
	w.vivariumInitialSnapshot = ""
	w.Invalidate()
}

// OpenNewVivariumDialog opens the modal form to register a new animal cage card.
func (w *Workspace) OpenNewVivariumDialog() {
	w.EnsureVivariumLoaded()
	idx := len(w.VivariumCages) + 1
	w.vivariumEditingID = ""
	w.vivariumDialogErr = ""
	w.vivariumHoldDelReady = false
	w.setVivariumDirtyConfirm(false)
	w.vivariumNeedInitialFocus = true
	w.vivariumDraft = VivariumCage{
		CageCode:      fmt.Sprintf("C-%02d", idx),
		Species:       labsticker.AnimalMouseBlack,
		Strain:        "C57BL/6J",
		Genotype:      "WT",
		MaleCount:     4,
		FemaleCount:   0,
		FacilityGrade: "SPF",
		Room:          "SPF-01 房",
		Status:        "active",
		IDMethod:      "剪耳标",
	}
	w.vivariumMaleF = float64(w.vivariumDraft.MaleCount)
	w.vivariumFemaleF = float64(w.vivariumDraft.FemaleCount)
	w.vivariumWeightF = 20.0
	w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", w.vivariumWeightF)
	w.vivariumQDaysStr = strconv.Itoa(w.vivariumDraft.QuarantineDays)
	w.vivS2().batchTotalCount = 0
	w.vivS2().moreFieldsOpen = false
	w.VivariumDialogOpen = true
	w.captureVivariumFormSnapshot()
	w.Invalidate()
}

// OpenEditVivariumDialog loads an existing cage card into the editor dialog.
func (w *Workspace) OpenEditVivariumDialog(c VivariumCage) {
	w.EnsureVivariumLoaded()
	copyCage := c
	if len(c.WeightHistory) > 0 {
		copyCage.WeightHistory = append([]WeightEntry(nil), c.WeightHistory...)
	}
	w.vivariumEditingID = c.ID
	w.vivariumDialogErr = ""
	w.vivariumHoldDelReady = false
	w.setVivariumDirtyConfirm(false)
	w.vivariumNeedInitialFocus = true
	w.vivariumDraft = copyCage
	w.vivariumMaleF = float64(copyCage.MaleCount)
	w.vivariumFemaleF = float64(copyCage.FemaleCount)
	w.vivariumWeightF = roundToTenth(copyCage.WeightG)
	if w.vivariumWeightF > 0 {
		w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", w.vivariumWeightF)
	} else {
		w.vivariumMobileWeightStr = ""
	}
	w.vivariumQDaysStr = strconv.Itoa(copyCage.QuarantineDays)
	w.vivS2().moreFieldsOpen = strings.TrimSpace(copyCage.IACUCNo) != "" ||
		strings.TrimSpace(copyCage.DOB) != "" ||
		strings.TrimSpace(copyCage.Vendor) != "" ||
		strings.TrimSpace(copyCage.ExperimentRef) != "" ||
		strings.TrimSpace(copyCage.HealthNotes) != "" ||
		strings.TrimSpace(copyCage.ArrivedOn) != "" ||
		strings.TrimSpace(copyCage.IACUCExpiresOn) != ""
	w.VivariumDialogOpen = true
	w.captureVivariumFormSnapshot()
	w.Invalidate()
}

// SaveVivariumDraft validates and persists the current cage card draft.
func (w *Workspace) SaveVivariumDraft() bool {
	w.EnsureVivariumLoaded()
	w.vivariumDraft.CageCode = strings.TrimSpace(w.vivariumDraft.CageCode)
	w.vivariumDraft.Strain = strings.TrimSpace(w.vivariumDraft.Strain)
	if w.vivariumDraft.CageCode == "" {
		w.vivariumDialogErr = "请输入笼位编号（如 C-01）"
		return false
	}
	if w.vivariumDraft.Strain == "" {
		w.vivariumDialogErr = "请输入品系名称（如 C57BL/6J、SD 大鼠）"
		return false
	}
	if w.vivariumDraft.Species == "" {
		w.vivariumDraft.Species = labsticker.SuggestAnimalID(w.vivariumDraft.Strain)
	}
	w.vivariumDraft.MaleCount = max(0, int(w.vivariumMaleF+0.5))
	w.vivariumDraft.FemaleCount = max(0, int(w.vivariumFemaleF+0.5))
	if w.vivariumEditingID == "" && w.vivariumDraft.MaleCount+w.vivariumDraft.FemaleCount <= 0 {
		w.vivariumDialogErr = "新建笼卡动物总数须大于 0（不能创建 0♂/0♀ 空笼）"
		return false
	}
	w.vivariumDraft.WeightG = roundToTenth(w.vivariumWeightF)
	w.vivariumDraft.Genotype = strings.TrimSpace(w.vivariumDraft.Genotype)
	w.vivariumDraft.Room = strings.TrimSpace(w.vivariumDraft.Room)
	w.vivariumDraft.RackPos = strings.TrimSpace(w.vivariumDraft.RackPos)
	w.vivariumDraft.DOB = strings.TrimSpace(w.vivariumDraft.DOB)
	w.vivariumDraft.ArrivedOn = strings.TrimSpace(w.vivariumDraft.ArrivedOn)
	w.vivariumDraft.IACUCExpiresOn = strings.TrimSpace(w.vivariumDraft.IACUCExpiresOn)
	if w.vivariumDraft.DOB != "" {
		if _, err := vivarium.ParseYMD(w.vivariumDraft.DOB); err != nil {
			w.vivariumDialogErr = "出生日期格式无效：" + err.Error()
			return false
		}
	}
	if w.vivariumDraft.ArrivedOn != "" {
		if _, err := vivarium.ParseYMD(w.vivariumDraft.ArrivedOn); err != nil {
			w.vivariumDialogErr = "入栏日期格式无效：" + err.Error()
			return false
		}
	}
	if w.vivariumDraft.IACUCExpiresOn != "" {
		if _, err := vivarium.ParseYMD(w.vivariumDraft.IACUCExpiresOn); err != nil {
			w.vivariumDialogErr = "伦理批件到期日格式无效：" + err.Error()
			return false
		}
	}
	w.vivariumDraft.IACUCNo = strings.TrimSpace(w.vivariumDraft.IACUCNo)
	w.vivariumDraft.Vendor = strings.TrimSpace(w.vivariumDraft.Vendor)
	w.vivariumDraft.CertNo = strings.TrimSpace(w.vivariumDraft.CertNo)
	w.vivariumDraft.IDMethod = strings.TrimSpace(w.vivariumDraft.IDMethod)
	w.vivariumDraft.AnimalIDs = strings.TrimSpace(w.vivariumDraft.AnimalIDs)
	w.vivariumDraft.ExperimentRef = strings.TrimSpace(w.vivariumDraft.ExperimentRef)
	w.vivariumDraft.Group = strings.TrimSpace(w.vivariumDraft.Group)
	w.vivariumDraft.HealthNotes = strings.TrimSpace(w.vivariumDraft.HealthNotes)
	w.vivariumDraft.UpdatedAt = time.Now().Format("2006-01-02 15:04")

	prevCages := append([]VivariumCage(nil), w.VivariumCages...)
	if w.vivariumEditingID == "" {
		w.vivariumDraft.ID = fmt.Sprintf("viv-%d", time.Now().UnixNano())
		w.VivariumCages = append(w.VivariumCages, w.vivariumDraft)
	} else {
		replaced := false
		for i := range w.VivariumCages {
			if w.VivariumCages[i].ID == w.vivariumEditingID {
				w.vivariumDraft.ID = w.vivariumEditingID
				w.VivariumCages[i] = w.vivariumDraft
				replaced = true
				break
			}
		}
		if !replaced {
			w.vivariumDraft.ID = w.vivariumEditingID
			w.VivariumCages = append(w.VivariumCages, w.vivariumDraft)
		}
	}

	if err := w.saveVivarium(); err != nil {
		w.VivariumCages = prevCages
		w.vivariumDialogErr = err.Error()
		return false
	}
	w.vivariumDialogErr = ""
	w.setVivariumDirtyConfirm(false)
	w.vivariumInitialSnapshot = ""
	w.VivariumDialogOpen = false
	return true
}

// OpenVivariumPeek opens the right-hand Linear/Twenty-style SidePeek live inspector
// for cg without losing context of the rack or table view.
func (w *Workspace) OpenVivariumPeek(cg VivariumCage) {
	w.EnsureVivariumLoaded()
	w.vivariumPeekID = cg.ID
	w.vivariumSplitOpen = false
	w.vivariumSplitMale = 0
	w.vivariumSplitFemale = 0
	if cg.MaleCount > 1 {
		w.vivariumSplitMale = 1
	} else if cg.FemaleCount > 1 {
		w.vivariumSplitFemale = 1
	} else if cg.MaleCount == 1 && cg.FemaleCount == 1 {
		w.vivariumSplitFemale = 1
	}
	if cg.WeightG > 0 {
		w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", roundToTenth(cg.WeightG))
	} else {
		w.vivariumMobileWeightStr = ""
	}
	w.VivariumPeekOpen = true
	w.Invalidate()
}

func (w *Workspace) findVivariumCageIdx(id string) int {
	for i := range w.VivariumCages {
		if w.VivariumCages[i].ID == id {
			return i
		}
	}
	return -1
}

func (w *Workspace) deleteVivariumCage(id string) {
	w.EnsureVivariumLoaded()
	idx := w.findVivariumCageIdx(id)
	if idx < 0 {
		w.VivariumDialogOpen = false
		w.VivariumPeekOpen = false
		return
	}
	deleted := w.VivariumCages[idx]
	cp := deleted
	if len(deleted.WeightHistory) > 0 {
		cp.WeightHistory = append([]WeightEntry(nil), deleted.WeightHistory...)
	}
	w.lastDeletedCage = &cp
	w.lastDeletedCageIdx = idx

	next := make([]VivariumCage, 0, len(w.VivariumCages)-1)
	next = append(next, w.VivariumCages[:idx]...)
	next = append(next, w.VivariumCages[idx+1:]...)
	w.VivariumCages = next
	_ = w.saveVivarium()
	w.VivariumDialogOpen = false
	if w.vivariumPeekID == id {
		w.VivariumPeekOpen = false
		w.vivariumPeekID = ""
	}
	if w.Callbacks.OnToast != nil {
		restoreCage := cp
		restoreIdx := idx
		w.Callbacks.OnToast(kit.Toast{
			Tone:      kit.ToastInfo,
			Message:   fmt.Sprintf("已移除笼卡 %s（%s）", cp.CageCode, cp.Strain),
			UndoLabel: "撤销",
			OnUndo: func() {
				w.EnsureVivariumLoaded()
				if w.findVivariumCageIdx(restoreCage.ID) >= 0 {
					return
				}
				if restoreIdx < 0 || restoreIdx > len(w.VivariumCages) {
					restoreIdx = len(w.VivariumCages)
				}
				w.VivariumCages = append(w.VivariumCages[:restoreIdx], append([]VivariumCage{restoreCage}, w.VivariumCages[restoreIdx:]...)...)
				_ = w.saveVivarium()
			},
		})
	}
}

func vivariumMatchesFilter(c VivariumCage, query, filter string) bool {
	switch filter {
	case "SPF":
		if c.FacilityGrade != "SPF" && c.FacilityGrade != "" {
			return false
		}
	case "in_study":
		if c.Status != "in_study" {
			return false
		}
	case "quarantine_breeding":
		if c.Status != "quarantine" && c.Status != "breeding" {
			return false
		}
	case "density_alert":
		if VivariumDensityWarning(c) == "" {
			return false
		}
	}
	pq := search.ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return true
	}
	spec, _ := labsticker.LookupAnimal(c.Species)
	hay := strings.Join([]string{
		c.CageCode, spec.Title, c.Strain, c.Genotype, c.Group, c.Room, c.RackPos,
		c.IACUCNo, c.Vendor, c.CertNo, c.AnimalIDs, c.ExperimentRef, c.HealthNotes,
	}, " ")
	_, ok := search.FuzzyMatchPrepared(search.GetPreparedFuzzyText(hay), pq)
	return ok
}

func vivariumFilterSnapshotKey(fs *kit.FilterBarState) string {
	if fs == nil {
		return ""
	}
	q := ""
	if fs.Query != nil {
		q = fs.Query.Get()
	}
	savedID := ""
	if fs.SavedViewID != nil {
		savedID = fs.SavedViewID.Get()
	}
	var parts []string
	if fs.Active != nil {
		for _, af := range fs.Active.Get() {
			parts = append(parts, af.FieldKey+"="+af.Value)
		}
	}
	sort.Strings(parts)
	return q + "\x00" + savedID + "\x00" + strings.Join(parts, "\x01")
}

func vivariumMatchesFilterSnapshot(c VivariumCage, q string, active []kit.ActiveFilter) bool {
	if !vivariumMatchesFilter(c, q, "") {
		return false
	}
	if len(active) == 0 {
		return true
	}
	// Group active pills by FieldKey: OR within the same field, AND across fields.
	byField := map[string][]string{}
	for _, af := range active {
		byField[af.FieldKey] = append(byField[af.FieldKey], af.Value)
	}
	for fk, vals := range byField {
		matched := false
		for _, v := range vals {
			switch fk {
			case "grade":
				g := c.FacilityGrade
				if g == "" {
					g = "SPF"
				}
				if g == v {
					matched = true
				}
			case "status":
				if c.Status == v {
					matched = true
				}
			case "species":
				if string(c.Species) == v {
					matched = true
				}
			case "density":
				warn := VivariumDensityWarning(c)
				if (v == "alert" && warn != "") || (v == "ok" && warn == "") {
					matched = true
				}
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func vivariumMatchesFilterState(c VivariumCage, fs *kit.FilterBarState) bool {
	if fs == nil {
		return true
	}
	q := ""
	if fs.Query != nil {
		q = fs.Query.Peek()
	}
	var active []kit.ActiveFilter
	if fs.Active != nil {
		active = fs.Active.Peek()
	}
	return vivariumMatchesFilterSnapshot(c, q, active)
}

func vivariumNextStatus(cur string) string {
	order := []string{"active", "in_study", "breeding", "quarantine", "archived"}
	for i, s := range order {
		if s == cur {
			return order[(i+1)%len(order)]
		}
	}
	return "in_study"
}

func renderVivariumView(w *Workspace, tok theme.Tokens) {
	renderVivariumViewBody(w, tok, true)
}

func renderVivariumViewBody(w *Workspace, tok theme.Tokens, includeDesktopHeader bool) {
	c := ui.Current()
	w.EnsureVivariumLoaded()

	// Aggregate stats
	totalCages := len(w.VivariumCages)
	totalAnimals := 0
	spfCages := 0
	inStudyCages := 0
	qbCages := 0
	densityAlerts := 0
	for _, cg := range w.VivariumCages {
		if cg.Status != "archived" {
			totalAnimals += cg.TotalAnimals()
		}
		if cg.FacilityGrade == "SPF" || cg.FacilityGrade == "" {
			spfCages++
		}
		if cg.Status == "in_study" {
			inStudyCages++
		}
		if cg.Status == "quarantine" || cg.Status == "breeding" {
			qbCages++
		}
		if VivariumDensityWarning(cg) != "" {
			densityAlerts++
		}
	}

	mobileLayout := isMobileToolsLayout()
	if mobileLayout {
		t := ui.Untrack(c.Theme)
		tapH := max(float32(tok.Spacing48-tok.Spacing4), t.Space(11))
		ui.Column().Key("viv-mobile-header").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(t.Space(2))).Children(func() {
			ui.Row().Key("viv-mobile-header-r1").Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				renderToolsLensTabs(tok, "viv-view-lens", w.vivariumViewTab, []string{"笼架视图", "动物台账"}, false, func(cur int) {
					if cur != w.vivariumViewTab {
						w.vivariumViewTab = cur
						w.Invalidate()
					}
				})
				ui.Spacer()
				ui.Textf("%d 笼 · %d 只/尾", totalCages, totalAnimals).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
			})
			if totalCages > 0 {
				ui.Row().Key("viv-mobile-header-r2").Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					components.Button("连续称重", components.ButtonSecondary).Key("viv-open-weigh-mb").Label("连续称重").
						Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(tapH)).OnClick(func() {
						w.OpenVivariumWeighSheet("")
					})
					components.Button("+ 新建笼卡", components.ButtonPrimary).Key("viv-new-cage-mb").Label("+ 新建笼卡").
						Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(tapH)).OnClick(func() {
						w.OpenNewVivariumDialog()
						w.Invalidate()
					})
				})
			}
		})
	} else if includeDesktopHeader {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderToolsLensTabs(tok, "viv-view-lens", w.vivariumViewTab, []string{"笼架视图", "动物台账"}, false, func(cur int) {
				if cur != w.vivariumViewTab {
					w.vivariumViewTab = cur
					w.Invalidate()
				}
			})
			ui.Textf("%d 笼 · %d 只/尾", totalCages, totalAnimals).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
			ui.Spacer()
			if totalCages > 0 {
				components.Button("连续称重", components.ButtonSecondary).Key("viv-open-weigh").Style(style.NoShrink(true)).OnClick(func() {
					w.OpenVivariumWeighSheet("")
				})
				components.Button("+ 新建笼卡", components.ButtonPrimary).Style(style.NoShrink(true)).OnClick(func() {
					w.OpenNewVivariumDialog()
					w.Invalidate()
				})
			}
		})
	}
	renderVivariumBulkFloatingBar(w, tok)

	if totalCages == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing32), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			kit.IconBox(tok, lucide.PawPrint(), tok.TextMuted)
			ui.Text("暂无笼卡").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			components.Button("+ 新建笼卡", components.ButtonPrimary).OnClick(func() {
				w.OpenNewVivariumDialog()
				w.Invalidate()
			})
		})
		return
	}

	// Twenty/Plane-style composable FilterBar with Saved Quick Views + multi-condition pills
	speciesOpts := make([]kit.FilterOption, 0, len(labsticker.AllAnimals()))
	for _, sp := range labsticker.AllAnimals() {
		speciesOpts = append(speciesOpts, kit.FilterOption{Value: string(sp.ID), Label: sp.Title})
	}
	fields := []kit.FilterField{
		{
			Key: "grade", Label: "设施等级",
			Options: []kit.FilterOption{
				{Value: "SPF", Label: "SPF 屏障"},
				{Value: "conventional", Label: "普通级"},
				{Value: "isolator", Label: "无菌隔离器"},
				{Value: "aquatic", Label: "水生循环系统"},
			},
		},
		{
			Key: "status", Label: "动物状态",
			Options: []kit.FilterOption{
				{Value: "in_study", Label: "实验中"},
				{Value: "active", Label: "正常在养"},
				{Value: "breeding", Label: "繁育配对"},
				{Value: "quarantine", Label: "检疫隔离"},
				{Value: "archived", Label: "已结题/归档"},
			},
		},
		{Key: "species", Label: "物种", Options: speciesOpts},
		{
			Key: "density", Label: "密度合规",
			Options: []kit.FilterOption{
				{Value: "alert", Label: "超密度预警"},
				{Value: "ok", Label: "密度正常"},
			},
		},
	}
	// Keep legacy vivariumSearch synced on first non-empty assignment
	if w.vivariumFilterState == nil {
		w.vivariumFilterState = craft.NewFilterBarState()
		if w.vivariumSearch != "" {
			w.vivariumFilterState.Query = ui.NewSignal(w.vivariumSearch)
		}
	}
	type vivSavedViewItem struct {
		view  kit.SavedFilterView
		count int
	}
	allSavedViews := []vivSavedViewItem{
		{kit.SavedFilterView{ID: "all", Label: fmt.Sprintf("全部 (%d)", totalCages)}, totalCages},
		{kit.SavedFilterView{ID: "SPF", Label: fmt.Sprintf("SPF 屏障 (%d)", spfCages), Filters: []kit.ActiveFilter{{FieldKey: "grade", Value: "SPF"}}}, spfCages},
		{kit.SavedFilterView{ID: "in_study", Label: fmt.Sprintf("实验中 (%d)", inStudyCages), Filters: []kit.ActiveFilter{{FieldKey: "status", Value: "in_study"}}}, inStudyCages},
		{kit.SavedFilterView{ID: "qb", Label: fmt.Sprintf("检疫/繁育 (%d)", qbCages), Filters: []kit.ActiveFilter{{FieldKey: "status", Value: "quarantine"}, {FieldKey: "status", Value: "breeding"}}}, qbCages},
		{kit.SavedFilterView{ID: "density", Label: fmt.Sprintf("密度预警 (%d)", densityAlerts), Filters: []kit.ActiveFilter{{FieldKey: "density", Value: "alert"}}}, densityAlerts},
	}
	curSavedID := ""
	if w.vivariumFilterState != nil && w.vivariumFilterState.SavedViewID != nil {
		curSavedID = w.vivariumFilterState.SavedViewID.Peek()
	}
	savedViews := make([]kit.SavedFilterView, 0, len(allSavedViews))
	for _, sv := range allSavedViews {
		if mobileLayout && sv.view.ID != "all" && sv.count == 0 && curSavedID != sv.view.ID {
			continue
		}
		savedViews = append(savedViews, sv.view)
	}
	renderVivariumFilterBar(tok, w.vivariumFilterState, fields, savedViews, "搜笼号、品系、基因型、伦理批件或实验…")

	// Reactive results region: updates immediately on query, saved quick-view chips, or +筛选 pills
	// without rebuilding/unfocusing the search field or issuing a coarse full-window Invalidate().
	const vivariumPageSize = 12
	pageRev := ui.NewSignal(w.vivariumPage)
	showAllSig := ui.NewSignal(w.vivariumShowAll)
	type vivResultsKey struct {
		filter  string
		page    int
		showAll bool
	}
	ui.DynamicOn(func() vivResultsKey {
		fk := vivariumFilterSnapshotKey(w.vivariumFilterState)
		return vivResultsKey{
			filter:  fk,
			page:    pageRev.Get(),
			showAll: showAllSig.Get(),
		}
	}, func(rk vivResultsKey) {
		if w.vivariumLastFiltKey != rk.filter {
			w.vivariumLastFiltKey = rk.filter
			w.vivariumPage = 0
			rk.page = 0
		}
		query := ""
		var activeFilters []kit.ActiveFilter
		if w.vivariumFilterState != nil {
			if w.vivariumFilterState.Query != nil {
				query = w.vivariumFilterState.Query.Peek()
			}
			if w.vivariumFilterState.Active != nil {
				activeFilters = w.vivariumFilterState.Active.Peek()
			}
		}
		w.vivariumSearch = query

		var filtered []VivariumCage
		for _, cg := range w.VivariumCages {
			if vivariumMatchesFilterSnapshot(cg, query, activeFilters) {
				filtered = append(filtered, cg)
			}
		}

		if len(filtered) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing24), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("无匹配笼卡").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
				components.Button("清空筛选", components.ButtonSecondary).OnClick(func() {
					w.vivariumFilterState.Query.Set("")
					w.vivariumFilterState.ClearFilters()
				})
			})
			return
		}

		if w.vivariumViewTab == 1 {
			if mobileLayout {
				pageList, pageIdx, totalPages, startIdx, endIdx := paginateSlice(filtered, rk.page, vivariumPageSize, rk.showAll)
				w.vivariumPage = pageIdx
				renderMobileVivariumLedgerList(w, tok, pageList)
				renderVivariumPagerBar(w, tok, len(filtered), startIdx, endIdx, pageIdx, totalPages, rk.showAll, pageRev, showAllSig)
				return
			}
			renderVivariumTableView(w, tok, filtered)
			return
		}

		// Stable order before pagination so paging across facility grades never jumps
		gradeRank := map[string]int{"SPF": 0, "conventional": 1, "isolator": 2, "aquatic": 3}
		sort.SliceStable(filtered, func(i, j int) bool {
			gi, gj := filtered[i].FacilityGrade, filtered[j].FacilityGrade
			if gi == "" {
				gi = "SPF"
			}
			if gj == "" {
				gj = "SPF"
			}
			if gradeRank[gi] != gradeRank[gj] {
				return gradeRank[gi] < gradeRank[gj]
			}
			return filtered[i].CageCode < filtered[j].CageCode
		})

		pageList, pageIdx, totalPages, startIdx, endIdx := paginateSlice(filtered, rk.page, vivariumPageSize, rk.showAll)
		w.vivariumPage = pageIdx

		// Cage Card Rack View grouped by facility grade
		gradeOrder := []string{"SPF", "conventional", "isolator", "aquatic"}
		totalByGrade := map[string]int{}
		for _, cg := range filtered {
			g := cg.FacilityGrade
			if g == "" {
				g = "SPF"
			}
			totalByGrade[g]++
		}
		buckets := map[string][]VivariumCage{}
		for _, cg := range pageList {
			g := cg.FacilityGrade
			if g == "" {
				g = "SPF"
			}
			buckets[g] = append(buckets[g], cg)
		}

		now := time.Now()
		if mobileLayout {
			t := ui.Untrack(c.Theme)
			for _, g := range gradeOrder {
				list := buckets[g]
				if len(list) == 0 {
					continue
				}
				ui.Column().Key("mb-viv-tier-"+g).Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						kit.IconBox(tok, lucide.Building(), tok.Accent)
						ui.Text(vivariumGradeLabel(g)).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						components.Badge(fmt.Sprintf("%d 笼", totalByGrade[g]), components.BadgeNeutral)
					})
					ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
						for i, cg := range list {
							cg := cg
							if i > 0 {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
							}
							renderMobileVivariumCageRow(w, tok, cg, now)
						}
					})
				})
			}
			renderVivariumPagerBar(w, tok, len(filtered), startIdx, endIdx, pageIdx, totalPages, rk.showAll, pageRev, showAllSig)
			return
		}
		for _, g := range gradeOrder {
			list := buckets[g]
			if len(list) == 0 {
				continue
			}
			tierBox := ui.Column().Key("viv-tier-"+g).Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing12)))
			tierSize := tierBox.Size()
			tierBox.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.IconBox(tok, lucide.Building(), tok.Accent)
					ui.Text(vivariumGradeLabel(g)).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					components.Badge(fmt.Sprintf("%d 笼", totalByGrade[g]), components.BadgeNeutral)
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				ui.DynamicOn(func() int {
					cw := tierSize.Get().Width
					if cw <= 0 {
						cw = c.Size().Get().Width
					}
					if cw > 0 && cw < 600 {
						return 1
					}
					if cw > 0 && cw < 920 {
						return 2
					}
					return 3
				}, func(cols int) {
					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing12))).Children(func() {
						for start := 0; start < len(list); start += cols {
							end := min(start+cols, len(list))
							ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing12)), style.Align(style.Stretch)).Children(func() {
								for _, cg := range list[start:end] {
									cg := cg
									renderVivariumCageCardSized(w, tok, cg, now, cols == 1)
								}
								for pad := end - start; pad < cols; pad++ {
									ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
								}
							})
						}
					})
				})
			})
		}
		renderVivariumPagerBar(w, tok, len(filtered), startIdx, endIdx, pageIdx, totalPages, rk.showAll, pageRev, showAllSig)
	})
}

func paginateSlice[T any](items []T, page, pageSize int, showAll bool) (slice []T, clampedPage, totalPages, startIdx, endIdx int) {
	n := len(items)
	if n == 0 || showAll || pageSize <= 0 || n <= pageSize {
		return items, 0, 1, 0, n
	}
	totalPages = (n + pageSize - 1) / pageSize
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	startIdx = page * pageSize
	endIdx = min(n, startIdx+pageSize)
	return items[startIdx:endIdx], page, totalPages, startIdx, endIdx
}

func renderVivariumPagerBar(w *Workspace, tok theme.Tokens, total, startIdx, endIdx, pageIdx, totalPages int, showAll bool, pageSig *ui.Signal[int], showAllSig *ui.Signal[bool]) {
	const threshold = 12
	if total <= threshold {
		return
	}
	ui.Row().Key("viv-pager").Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Padding(float32(tok.Spacing8), 0),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Textf("显示 %d–%d / 共 %d 笼", startIdx+1, endIdx, total).
			Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			if !showAll && totalPages > 1 {
				prevBtn := components.Button("上一页", components.ButtonSecondary).Key("viv-page-prev").OnClick(func() {
					if pageIdx > 0 {
						w.vivariumPage = pageIdx - 1
						pageSig.Set(w.vivariumPage)
					}
				})
				if pageIdx <= 0 {
					prevBtn.Disabled(true)
				}
				ui.Textf("第 %d / %d 页", pageIdx+1, totalPages).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Padding(0, float32(tok.Spacing8)), style.SingleLine(true))
				nextBtn := components.Button("下一页", components.ButtonSecondary).Key("viv-page-next").OnClick(func() {
					if pageIdx+1 < totalPages {
						w.vivariumPage = pageIdx + 1
						pageSig.Set(w.vivariumPage)
					}
				})
				if pageIdx+1 >= totalPages {
					nextBtn.Disabled(true)
				}
			}
			toggleLbl := "显示全部"
			if showAll {
				toggleLbl = "分页显示"
			}
			components.Button(toggleLbl, components.ButtonGhost).Key("viv-page-toggle-all").OnClick(func() {
				w.vivariumShowAll = !w.vivariumShowAll
				if !w.vivariumShowAll {
					w.vivariumPage = 0
					pageSig.Set(0)
				}
				showAllSig.Set(w.vivariumShowAll)
			})
		})
	})
}

// RenderVivariumPreviewCards renders read-only Vivarium cage cards (for Storybook / edge demos).
func RenderVivariumPreviewCards(tok theme.Tokens, cages []VivariumCage, now time.Time) {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
		for _, cg := range cages {
			cg := cg
			renderVivariumCageCard(nil, tok, cg, now)
		}
	})
}

func renderVivariumCageCard(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time) {
	renderVivariumCageCardWithStyle(w, tok, cg, now, []style.Attr{
		style.Grow(1),
		style.MinWidth(float32(tok.Spacing48) * 5.8),
		style.MaxWidth(float32(tok.Spacing48) * 7.5),
	})
}

func renderVivariumCageCardSized(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time, fullWidth bool) {
	if fullWidth {
		renderVivariumCageCardWithStyle(w, tok, cg, now, []style.Attr{
			style.Width(style.Fill),
			style.MinWidth(0),
		})
		return
	}
	renderVivariumCageCardWithStyle(w, tok, cg, now, []style.Attr{
		style.Grow(1),
		style.Basis(0),
		style.MinWidth(0),
	})
}

func renderVivariumCageCardWithStyle(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time, sizeAttrs []style.Attr) {
	spec, hasSpec := labsticker.LookupAnimal(cg.Species)
	unit := "只"
	if hasSpec && spec.DefaultUnit != "" {
		unit = spec.DefaultUnit
	}
	statusTxt, _ := vivariumCageStatusInfo(cg)
	densityWarn := VivariumDensityWarning(cg)
	ageLabel := VivariumAgeLabel(cg.DOB, now)

	cardAttrs := append([]style.Attr(nil), sizeAttrs...)
	cardAttrs = append(cardAttrs,
		style.Padding(float32(tok.Spacing12), float32(tok.Spacing12)),
		style.Hover(style.BorderWidth(1), style.BorderColor(tok.BorderStrong)),
	)
	card := ui.ButtonBase().Key("viv-card-"+cg.ID).
		Label("编辑笼卡 "+cg.CageCode+" "+cg.Strain).
		Style(cardAttrs...)
	theme.ApplyLiquidCard(card, tok)
	kit.ApplyFocusRing(card, tok)

	card.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
			// Header line 1: Multi-select checkbox + CageCode + Strain (flex ellipsis) + Status glyph (NoShrink, never clips)
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if w != nil {
					renderVivariumSelectToggle(w, tok, cg)
				}
				ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
				ui.Text(cg.Strain).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
				vivariumStatusGlyph(tok, cg.Status, statusTxt)
			})
			// Header line 2 (optional): Experimental group badge on its own row so Strain is never hidden and status badge never clips
			if grp := strings.TrimSpace(cg.Group); grp != "" {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center)).Children(func() {
					ui.Row().Key("viv-card-grp-"+cg.ID).Style(
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.AccentSoftBg),
						style.Align(style.Center),
						style.MinWidth(0),
						style.MaxWidth(style.Fill),
						style.Overflow(style.Clip),
					).Children(func() {
						ui.Text(grp).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).TooltipTruncated()
					})
				})
			}

			// Body: Animal vector sticker + census / genotype / age / weight
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				stickerBox := ui.Column().Style(style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.RecessedWell), style.Align(style.Center), style.Justify(style.Center))
				stickerBox.Children(func() {
					renderVivariumAnimalSticker(tok, cg.Species, 42)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
					census := fmt.Sprintf("♂ %d · ♀ %d（共 %d %s）", cg.MaleCount, cg.FemaleCount, cg.TotalAnimals(), unit)
					ui.Text(census).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
					if cg.TotalAnimals() > 0 {
						vivariumSexRatioBar(tok, cg, float32(tok.Spacing4)*1.25, 0)
					}
					metaParts := []string{}
					if cg.Genotype != "" {
						metaParts = append(metaParts, "基因型 "+cg.Genotype)
					}
					if ageLabel != "—" {
						metaParts = append(metaParts, ageLabel)
					}
					if cg.WeightG > 0 {
						metaParts = append(metaParts, fmt.Sprintf("%.1f g", cg.WeightG))
					}
					if len(metaParts) > 0 {
						ui.Text(strings.Join(metaParts, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
					}
					loc := strings.TrimSpace(cg.Room)
					if cg.RackPos != "" {
						if loc != "" {
							loc += " · " + cg.RackPos
						} else {
							loc = cg.RackPos
						}
					}
					if loc == "" {
						loc = vivariumGradeLabel(cg.FacilityGrade)
					}
					ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			})

			// Footer compliance badges: IACUC + GB 14925 density warning
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				if cg.IACUCNo != "" {
					components.Badge(formatVivariumIACUC(cg.IACUCNo), components.BadgeNeutral)
				} else {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, geo.StatusBlocked, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("待补伦理批件"))
						ui.Text("待补伦理批件").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.WarningText), style.SingleLine(true))
					})
				}
				if densityWarn != "" {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, geo.StatusDanger, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(densityWarn))
						ui.Text(densityWarn).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.DangerText), style.SingleLine(true))
					})
				}
				if cg.ExperimentRef != "" {
					ui.Text(cg.ExperimentRef).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				}
			})
		})
	})

	if w != nil {
		card.OnClick(func() {
			w.OpenVivariumPeek(cg)
			w.Invalidate()
		})
		attachVivariumCageContextMenu(card, tok, w, cg)
	}
}

// OpenVivariumSplit opens the SidePeek inspector for cg with the split-cage panel expanded.
func (w *Workspace) OpenVivariumSplit(cg VivariumCage) {
	w.OpenVivariumPeek(cg)
	if cg.TotalAnimals() >= 2 {
		w.vivariumSplitOpen = true
	}
	w.Invalidate()
}

func formatVivariumCageMention(cg VivariumCage) string {
	code := strings.TrimSpace(firstNonEmptyStr(cg.CageCode, cg.ID))
	if code == "" {
		return ""
	}
	return "@cage." + code
}

func attachVivariumCageContextMenu(el ui.Element, tok theme.Tokens, w *Workspace, cg VivariumCage) {
	if w == nil || !el.Valid() {
		return
	}
	c := ui.Current()
	cageID := cg.ID
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		cur := cg
		if idx := w.findVivariumCageIdx(cageID); idx >= 0 {
			cur = w.VivariumCages[idx]
		}
		isEmpty := cur.TotalAnimals() <= 0
		canSplit := cur.TotalAnimals() >= 2

		m.Item("快速查看").Icon(lucide.Eye()).OnClick(func() {
			w.OpenVivariumPeek(cur)
			w.Invalidate()
		})
		m.Item("编辑笼卡").Icon(lucide.Pencil()).OnClick(func() {
			w.OpenEditVivariumDialog(cur)
			w.Invalidate()
		})
		m.Separator()
		m.Item("连续称重").Icon(lucide.Scale()).Disabled(isEmpty).OnClick(func() {
			w.OpenVivariumWeighSheet(cur.ID)
		})
		m.Item("拆笼 / 分笼").Icon(lucide.Split()).Disabled(!canSplit).OnClick(func() {
			w.OpenVivariumSplit(cur)
		})
		m.Item("终末取材入 -80°C").Icon(lucide.Snowflake()).Disabled(isEmpty).OnClick(func() {
			w.OpenVivariumHarvestSheet([]string{cur.ID})
		})
		m.Item("复制笼号").Icon(lucide.Copy()).OnClick(func() {
			if ref := formatVivariumCageMention(cur); ref != "" {
				writeToolsClipboard(c, ref)
				w.emitToolsToast(kit.ToastSuccess, "已复制笼号 "+ref)
				w.Invalidate()
			}
		})
		m.Separator()
		if cur.Status == "in_study" {
			m.Item("恢复正常在养").Icon(lucide.Check()).OnClick(func() {
				if idx := w.findVivariumCageIdx(cur.ID); idx >= 0 {
					w.VivariumCages[idx].Status = "active"
					_ = w.saveVivarium()
					w.emitToolsToast(kit.ToastSuccess, "已将 "+cur.CageCode+" 恢复为正常在养")
				}
				w.Invalidate()
			})
		} else {
			m.Item("标记为实验中").Icon(lucide.Play()).OnClick(func() {
				if idx := w.findVivariumCageIdx(cur.ID); idx >= 0 {
					w.VivariumCages[idx].Status = "in_study"
					_ = w.saveVivarium()
					w.emitToolsToast(kit.ToastSuccess, "已将 "+cur.CageCode+" 标记为实验中")
				}
				w.Invalidate()
			})
		}
		m.Item("删除笼卡").Icon(lucide.Trash()).Danger().OnClick(func() {
			w.deleteVivariumCage(cur.ID)
			w.Invalidate()
		})
	})
}

func renderVivariumTableView(w *Workspace, tok theme.Tokens, filtered []VivariumCage) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	now := time.Now()
	cols := []ui.TableColumn{
		{ID: "sel", Title: "", Width: 32},
		{ID: "code", Title: "笼号", Width: 140},
		{ID: "strain", Title: "物种与品系", MinWidth: 132},
		{ID: "geno", Title: "基因型", Width: 64},
		{ID: "census", Title: "存栏", Width: 92, Align: style.End},
		{ID: "age", Title: "周龄", Width: 52, Align: style.End},
		{ID: "weight", Title: "体重", Width: 148, Align: style.End},
		{ID: "loc", Title: "设施/位置", Width: 96},
		{ID: "iacuc", Title: "伦理批件", Width: 160},
		{ID: "status", Title: "状态", Width: 72},
	}
	ui.ScrollView().Key("viv-table-scroll-x").Style(style.Width(style.Fill), style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.MinWidth(988)).Children(func() {
			components.Table(filtered, func(cg VivariumCage) string { return cg.ID }, cols, func(cg VivariumCage, col int) {
				spec, _ := labsticker.LookupAnimal(cg.Species)
				cellJustify := style.Start
				if col == 0 {
					cellJustify = style.Center
				} else if col >= 0 && col < len(cols) && cols[col].Align == style.End {
					cellJustify = style.End
				}
				cellWrap := ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Justify(cellJustify))
				cellWrap.Children(func() {
					switch col {
					case 0:
						renderVivariumSelectToggle(w, tok, cg)
					case 1:
						btn := ui.ButtonBase().Key("viv-row-"+cg.ID).Label("查看笼卡 "+cg.CageCode).
							Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).OnClick(func() {
							w.OpenVivariumPeek(cg)
							w.Invalidate()
						})
						btn.Children(func() {
							ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					case 2:
						lbl := cg.Strain
						if spec.Title != "" {
							lbl = spec.Title + " · " + cg.Strain
						}
						ui.Text(lbl).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					case 3:
						ui.Text(firstNonEmptyStr(cg.Genotype, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					case 4:
						ui.Row().Style(style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
							if cg.TotalAnimals() > 0 {
								vivariumSexRatioBar(tok, cg, float32(tok.Spacing4), float32(tok.Spacing24))
							}
							ui.Textf("%d♂/%d♀", cg.MaleCount, cg.FemaleCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true))
						})
					case 5:
						ui.Text(VivariumAgeLabel(cg.DOB, now)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
					case 6:
						if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
							cageID := cg.ID
							ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Justify(style.End)).Children(func() {
								kit.ScrubNumber("viv-tbl-wt-"+cageID, tok, &w.VivariumCages[idx].WeightG, kit.ScrubOptions{
									Unit: "g", Min: 0.1, Max: 25000, Step: 0.1, Decimals: 1, Width: float32(tok.Spacing48)*2 + float32(tok.Spacing8),
									OnCommit: func(_, to float64) {
										if i := w.findVivariumCageIdx(cageID); i >= 0 {
											w.VivariumCages[i].WeightG = roundToTenth(to)
											_ = w.saveVivarium()
											w.Invalidate()
										}
									},
								})
							})
						}
					case 7:
						loc := firstNonEmptyStr(strings.TrimSpace(cg.Room+" "+cg.RackPos), vivariumGradeLabel(cg.FacilityGrade))
						ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					case 8:
						ui.Text(firstNonEmptyStr(cg.IACUCNo, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					case 9:
						txt, _ := vivariumCageStatusInfo(cg)
						stBtn := ui.ButtonBase().Key("viv-tbl-st-" + cg.ID).Label("切换状态 " + txt)
						stBtn.Children(func() {
							vivariumStatusGlyph(tok, cg.Status, txt)
						})
						stBtn.OnClick(func() {
							if !w.allowQuickAction("viv-tbl-st:" + cg.ID) {
								return
							}
							if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
								w.VivariumCages[idx].Status = vivariumNextStatus(w.VivariumCages[idx].Status)
								_ = w.saveVivarium()
								w.Invalidate()
							}
						})
					}
				})
				attachVivariumCageContextMenu(cellWrap, tok, w, cg)
			}).RowHeight(t.Space(9))
		})
	})
}

func renderVivariumSidePeek(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	if !w.VivariumPeekOpen || w.vivariumPeekID == "" {
		return
	}
	idx := w.findVivariumCageIdx(w.vivariumPeekID)
	if idx < 0 {
		w.VivariumPeekOpen = false
		return
	}
	cg := &w.VivariumCages[idx]
	spec, _ := labsticker.LookupAnimal(cg.Species)
	statusTxt, statusTone := vivariumCageStatusInfo(*cg)
	welfare := VivariumWelfareReport(*cg)
	densityWarn := welfare.DensityWarning

	mobileLayout := isMobileToolsLayout()
	kit.SidePeek("vivarium-sidepeek", tok, &w.VivariumPeekOpen, kit.SidePeekOptions{
		Title:    fmt.Sprintf("%s · %s", cg.CageCode, cg.Strain),
		Subtitle: fmt.Sprintf("%s · %s · %s", spec.Title, vivariumGradeLabel(cg.FacilityGrade), firstNonEmptyStr(cg.Room, "未分配房间")),
		Icon:     lucide.PawPrint(),
		HeaderActions: func() {
			kit.Badge(statusTxt, statusTone)
			editLbl := "完整弹窗编辑"
			if mobileLayout {
				editLbl = "编辑"
			}
			editBtn := components.Button(editLbl, components.ButtonSecondary).Style(style.NoShrink(true)).OnClick(func() {
				snap := *cg
				w.VivariumPeekOpen = false
				w.OpenEditVivariumDialog(snap)
				w.Invalidate()
			})
			if mobileLayout {
				editBtn.Style(style.MinHeight(ui.Untrack(c.Theme).Space(11)))
			}
		},
		Footer: func() {
			ui.Box().Key("viv-peek-del-" + cg.ID).Children(func() {
				kit.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", kit.HoldToConfirmOptions{
					Duration: 800 * time.Millisecond,
					Tone:     kit.HoldDanger,
					OnConfirm: func() {
						w.vivariumHoldDelReady = false
						w.deleteVivariumCage(cg.ID)
						w.Invalidate()
					},
				})
			})
			ui.Spacer()
			if !mobileLayout {
				components.Button("关闭", components.ButtonSecondary).OnClick(func() {
					w.VivariumPeekOpen = false
					w.Invalidate()
				})
			}
			saveBtn := components.Button("保存更新", components.ButtonPrimary).OnClick(func() {
				cg.UpdatedAt = time.Now().Format("2006-01-02 15:04")
				_ = w.saveVivarium()
				if w.Callbacks.OnToast != nil {
					w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("笼卡 %s 已保存", cg.CageCode)})
				}
				w.Invalidate()
			})
			if mobileLayout {
				saveBtn.Style(style.MinHeight(ui.Untrack(c.Theme).Space(11)))
			}
		},
	}, func() {
		// Species sticker + IACUC & Density summary (flat hairline-separated section)
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			renderVivariumAnimalSticker(tok, cg.Species, 46)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
				iacucLbl := formatVivariumIACUC(cg.IACUCNo)
				if iacucLbl == "" {
					iacucLbl = "IACUC 待补"
				}
				genoLbl := firstNonEmptyStr(cg.Genotype, DefaultGenotypeForSpecies(cg.Species), "—")
				ui.Textf("%s · 基因型：%s", iacucLbl, genoLbl).
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				ui.Textf("位置：%s %s · 周龄：%s · 标号：%s",
					firstNonEmptyStr(cg.Room, "—"), cg.RackPos, VivariumAgeLabel(cg.DOB, time.Now()), firstNonEmptyStr(cg.AnimalIDs, "—")).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		if densityWarn != "" {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger,
				"GB 14925-2023 合规预警："+densityWarn+"（当前合计 "+fmt.Sprintf("%d 只/尾", cg.TotalAnimals())+"）", "", nil)
		}
		if welfare.WeightAlert != "" {
			tone := kit.BannerWarning
			if welfare.HumaneEndpoint {
				tone = kit.BannerDanger
			}
			kit.InlineBanner(tok, lucide.Activity(), tone, "福利体征监测："+welfare.WeightAlert, "", nil)
		}

		// Live ScrubNumber Census & Body Weight Controls
		ui.Text("存栏与称重").
			Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
		maleF := float64(cg.MaleCount)
		femaleF := float64(cg.FemaleCount)
		cageID := cg.ID
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			kit.ScrubNumber("peek-male-"+cageID, tok, &maleF, kit.ScrubOptions{
				Label: "雄性 ♂", Unit: "只", Min: 0, Max: 99, Step: 1, Decimals: 0, Width: 138,
				OnCommit: func(_, to float64) {
					if i := w.findVivariumCageIdx(cageID); i >= 0 {
						w.VivariumCages[i].MaleCount = max(0, int(to+0.5))
						_ = w.saveVivarium()
						w.Invalidate()
					}
				},
			})
			kit.ScrubNumber("peek-female-"+cageID, tok, &femaleF, kit.ScrubOptions{
				Label: "雌性 ♀", Unit: "只", Min: 0, Max: 99, Step: 1, Decimals: 0, Width: 138,
				OnCommit: func(_, to float64) {
					if i := w.findVivariumCageIdx(cageID); i >= 0 {
						w.VivariumCages[i].FemaleCount = max(0, int(to+0.5))
						_ = w.saveVivarium()
						w.Invalidate()
					}
				},
			})
			if mobileLayout {
				t := ui.Untrack(c.Theme)
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("均重 (g)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Button("-0.1", components.ButtonSecondary).Key("mb-peek-wt-minus").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							next := max(0.0, roundToTenth(cg.WeightG-0.1))
							cg.WeightG = next
							w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", next)
							_ = w.saveVivarium()
							w.Invalidate()
						})
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							wSig := w.pool().String("mb-peek-wt-input-"+cageID, &w.vivariumMobileWeightStr)
							wtEl := components.TextBox(wSig, components.TextBoxOptions{Placeholder: "如 18.3"})
							wtEl.Key("mb-peek-wt-input-"+cageID).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
							guardTextInputIME(wtEl)
							wtEl.OnChange(func() {
								if ui.Untrack(wtEl.Composing) {
									return
								}
								raw := strings.TrimSpace(wSig.Peek())
								w.vivariumMobileWeightStr = raw
								if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 && v <= 25000 {
									cg.WeightG = roundToTenth(v)
									_ = w.saveVivarium()
								}
							})
						})
						components.Button("+0.1", components.ButtonSecondary).Key("mb-peek-wt-plus").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							next := min(25000.0, roundToTenth(cg.WeightG+0.1))
							cg.WeightG = next
							w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", next)
							_ = w.saveVivarium()
							w.Invalidate()
						})
					})
				})
			} else {
				kit.ScrubNumber("peek-wt-"+cageID, tok, &cg.WeightG, kit.ScrubOptions{
					Label: "均重", Unit: "g", Min: 0.1, Max: 25000, Step: 0.1, Decimals: 1, Width: 150,
					OnCommit: func(_, to float64) {
						if i := w.findVivariumCageIdx(cageID); i >= 0 {
							w.VivariumCages[i].WeightG = roundToTenth(to)
							_ = w.saveVivarium()
							w.Invalidate()
						}
					},
				})
			}
		})

		// Quick actions: log weight today + cycle status
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			logWtBtn := components.Button("+ 记录今日称重", components.ButtonSecondary).Key("viv-peek-log-wt").OnClick(func() {
				if !w.allowQuickAction("viv-peek-log-wt:" + cg.ID) {
					return
				}
				if cg.WeightG > 0 {
					today := time.Now().Format("2006-01-02")
					updated := false
					for i := range cg.WeightHistory {
						if cg.WeightHistory[i].Date == today {
							cg.WeightHistory[i].WeightG = cg.WeightG
							updated = true
							break
						}
					}
					if !updated {
						cg.WeightHistory = append(cg.WeightHistory, WeightEntry{
							Date:    today,
							WeightG: cg.WeightG,
						})
					}
					_ = w.saveVivarium()
					if w.Callbacks.OnToast != nil {
						w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已记录 %s 今日称重 %.1f g", cg.CageCode, cg.WeightG)})
					}
					w.Invalidate()
				}
			})
			statusBtn := components.Button("切换状态 ("+statusTxt+")", components.ButtonGhost).Key("viv-peek-status").OnClick(func() {
				if !w.allowQuickAction("viv-peek-status:" + cg.ID) {
					return
				}
				cg.Status = vivariumNextStatus(cg.Status)
				_ = w.saveVivarium()
				w.Invalidate()
			})
			if mobileLayout {
				mh := ui.Untrack(c.Theme).Space(11)
				logWtBtn.Style(style.MinHeight(mh))
				statusBtn.Style(style.MinHeight(mh))
			}
			if cg.TotalAnimals() >= 2 {
				splitBtn := components.Button("分笼拆出…", components.ButtonSecondary).Key("viv-split-toggle").OnClick(func() {
					w.vivariumSplitOpen = !w.vivariumSplitOpen
					if w.vivariumSplitOpen && w.vivariumSplitMale+w.vivariumSplitFemale == 0 {
						if cg.MaleCount > 1 {
							w.vivariumSplitMale = 1
						} else if cg.FemaleCount > 1 {
							w.vivariumSplitFemale = 1
						} else if cg.MaleCount == 1 && cg.FemaleCount == 1 {
							w.vivariumSplitFemale = 1
						}
					}
					w.Invalidate()
				})
				if mobileLayout {
					splitBtn.Style(style.MinHeight(ui.Untrack(c.Theme).Space(11)))
				}
			}
		})
		if w.vivariumSplitOpen && cg.TotalAnimals() >= 2 {
			t := ui.Untrack(c.Theme)
			touchH := float32(tok.Spacing32)
			if mobileLayout {
				touchH = t.Space(11)
			}
			// Clamp split counts so parent always keeps at least 1 animal.
			if w.vivariumSplitMale > cg.MaleCount {
				w.vivariumSplitMale = cg.MaleCount
			}
			if w.vivariumSplitFemale > cg.FemaleCount {
				w.vivariumSplitFemale = cg.FemaleCount
			}
			totalSplit := w.vivariumSplitMale + w.vivariumSplitFemale
			canConfirm := totalSplit > 0 && (cg.TotalAnimals()-totalSplit) >= 1
			ui.Column().Key("viv-split-panel").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.RecessedWell), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("选择拆出数量（自动分配空闲笼位并保留后续节点）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("♂").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
						components.Button("-", components.ButtonSecondary).Key("viv-split-m-dec").Style(style.MinHeight(touchH)).OnClick(func() {
							if w.vivariumSplitMale > 0 {
								w.vivariumSplitMale--
								w.Invalidate()
							}
						})
						ui.Textf("%d", w.vivariumSplitMale).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
						components.Button("+", components.ButtonSecondary).Key("viv-split-m-inc").Style(style.MinHeight(touchH)).OnClick(func() {
							if w.vivariumSplitMale < cg.MaleCount && (cg.TotalAnimals()-(w.vivariumSplitMale+w.vivariumSplitFemale)) > 1 {
								w.vivariumSplitMale++
								w.Invalidate()
							}
						})
					})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("♀").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
						components.Button("-", components.ButtonSecondary).Key("viv-split-f-dec").Style(style.MinHeight(touchH)).OnClick(func() {
							if w.vivariumSplitFemale > 0 {
								w.vivariumSplitFemale--
								w.Invalidate()
							}
						})
						ui.Textf("%d", w.vivariumSplitFemale).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
						components.Button("+", components.ButtonSecondary).Key("viv-split-f-inc").Style(style.MinHeight(touchH)).OnClick(func() {
							if w.vivariumSplitFemale < cg.FemaleCount && (cg.TotalAnimals()-(w.vivariumSplitMale+w.vivariumSplitFemale)) > 1 {
								w.vivariumSplitFemale++
								w.Invalidate()
							}
						})
					})
					ui.Spacer()
					confirmBtn := components.Button(fmt.Sprintf("确认拆出 %d 只", totalSplit), components.ButtonPrimary).Key("viv-split-confirm").Style(style.MinHeight(touchH)).OnClick(func() {
						if !w.allowQuickAction("viv-split-confirm:" + cg.ID) {
							return
						}
						if canConfirm {
							_, _ = w.SplitVivariumCage(cg.ID, w.vivariumSplitMale, w.vivariumSplitFemale)
							w.Invalidate()
						}
					})
					if !canConfirm {
						confirmBtn.Disabled(true)
					}
				})
			})
		}

		// Scheduled Vivarium Milestones (Harvest / Weigh / Dosing -> synced directly to Calendar)
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Icon(lucide.CalendarClock()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
				ui.Text("实验与收样节点（同步至日历）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if cg.ArrivedOn != "" {
					kit.Badge("入栏 "+cg.ArrivedOn, components.BadgeNeutral)
				}
			})
			for mIdx := range cg.Milestones {
				ms := &cg.Milestones[mIdx]
				kindLbl := vivarium.MilestoneKindLabel(ms.Kind)
				tone := components.BadgeAccent
				if ms.Kind == vivarium.MilestoneHarvest {
					tone = components.BadgeWarning
				}
				if ms.Done {
					tone = components.BadgeSuccess
				}
				lbl := firstNonEmptyStr(ms.Title, kindLbl)
				ui.Row().Key("peek-ms-"+ms.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					chkIco := lucide.Circle()
					chkCol := tok.TextMuted
					if ms.Done {
						chkIco = lucide.CircleCheck()
						chkCol = tok.Success
					}
					chkBtn := ui.ButtonBase().Label("完成节点 " + lbl).Style(style.Padding(float32(tok.Spacing4) * 0.5))
					chkBtn.Children(func() {
						ui.Icon(chkIco).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(chkCol))
					})
					chkBtn.OnClick(func() {
						if !w.allowQuickAction("viv-ms-toggle:" + cg.ID + ":" + ms.ID) {
							return
						}
						_, _ = w.ToggleVivariumMilestoneDone(cg.ID, ms.ID)
						w.Invalidate()
					})
					kit.Badge(kindLbl, tone)
					ui.Text(ms.DateYMD).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.NoShrink(true))
					ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
			}

			// Quick add milestone row
			msKinds := []struct {
				kind  vivarium.MilestoneKind
				label string
			}{
				{vivarium.MilestoneHarvest, "收样取材"},
				{vivarium.MilestoneWeigh, "计划称重"},
				{vivarium.MilestoneDosing, "造模给药"},
			}
			if w.vivariumMsKindIdx < 0 || w.vivariumMsKindIdx >= len(msKinds) {
				w.vivariumMsKindIdx = 0
			}
			if strings.TrimSpace(w.vivariumMsDateDraft) == "" {
				w.vivariumMsDateDraft = time.Now().AddDate(0, 0, 3).Format("2006-01-02")
			}
			if mobileLayout {
				t := ui.Untrack(c.Theme)
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Button(msKinds[w.vivariumMsKindIdx].label, components.ButtonGhost).Key("mb-viv-ms-kind").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							w.vivariumMsKindIdx = (w.vivariumMsKindIdx + 1) % len(msKinds)
							w.Invalidate()
						})
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							bindVivariumTextBox(w, "viv-ms-date", "mb-viv-ms-date", &w.vivariumMsDateDraft, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
						})
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							bindVivariumTextBox(w, "viv-ms-title", "mb-viv-ms-title", &w.vivariumMsTitleDraft, components.TextBoxOptions{Placeholder: "如 处死取瘤/血清…"}).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
						})
						components.Button("+ 加节点", components.ButtonSecondary).Key("mb-viv-ms-add").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							if !w.allowQuickAction("viv-ms-add:" + cg.ID) {
								return
							}
							chosen := msKinds[w.vivariumMsKindIdx]
							_ = w.AddVivariumMilestone(cg.ID, chosen.kind, w.vivariumMsDateDraft, w.vivariumMsTitleDraft, chosen.label)
							w.Invalidate()
						})
					})
				})
			} else {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					components.Button(msKinds[w.vivariumMsKindIdx].label, components.ButtonGhost).Key("viv-ms-kind").OnClick(func() {
						w.vivariumMsKindIdx = (w.vivariumMsKindIdx + 1) % len(msKinds)
						w.Invalidate()
					})
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.3)).Children(func() {
						bindVivariumTextBox(w, "viv-ms-date", "viv-ms-date", &w.vivariumMsDateDraft, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"})
					})
					ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
						bindVivariumTextBox(w, "viv-ms-title", "viv-ms-title", &w.vivariumMsTitleDraft, components.TextBoxOptions{Placeholder: "如 处死取瘤/血清…"})
					})
					components.Button("+ 加节点", components.ButtonSecondary).Key("viv-ms-add").OnClick(func() {
						if !w.allowQuickAction("viv-ms-add:" + cg.ID) {
							return
						}
						chosen := msKinds[w.vivariumMsKindIdx]
						_ = w.AddVivariumMilestone(cg.ID, chosen.kind, w.vivariumMsDateDraft, w.vivariumMsTitleDraft, chosen.label)
						w.Invalidate()
					})
				})
			}
			if msErr := strings.TrimSpace(w.vivS2().milestoneErr); msErr != "" {
				ui.Row().Key("viv-ms-err").Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.DangerBg),
					style.Align(style.Center),
				).Children(func() {
					ui.Text(msErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
				})
			}
		})

		// Weight history trace
		if len(cg.WeightHistory) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Textf("近期体征称重记录（共 %d 条）", len(cg.WeightHistory)).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				start := max(0, len(cg.WeightHistory)-4)
				for i := len(cg.WeightHistory) - 1; i >= start; i-- {
					we := cg.WeightHistory[i]
					ui.Textf("%s  ·  %.1f g", we.Date, we.WeightG).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				}
			})
		}

		// Linked experiments referencing this cage (@cage.<CageCode>)
		if w.Callbacks.LinkedDocsForCage != nil {
			linked := w.Callbacks.LinkedDocsForCage(cg.CageCode, cg.ID)
			renderLinkedExperimentsCard(tok, "viv-linked-"+cg.ID, linked, func(relPath, docTitle string) {
				w.VivariumPeekOpen = false
				if w.Callbacks.OnOpenLinkedDoc != nil {
					w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
				}
			})
		}

		// Sprint 2: Continuous Individual Weighing, Terminal Harvest Cryo Traceability & ARRIVE Attrition
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		renderVivariumSidePeekSprint2(w, tok, cg)

		// Inline experiment & welfare notes
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("关联实验课题").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			bindVivariumTextBox(w, "viv-peek-exp-"+cg.ID, "viv-peek-exp-"+cg.ID, &cg.ExperimentRef, components.TextBoxOptions{Placeholder: "关联实验笔记或实验分组"})
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("动物福利与健康观察（精神/被毛/人道终点）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			peekNotesEl := components.TextArea(w.pool().String("viv-peek-notes-"+cg.ID, &cg.HealthNotes)).Placeholder("每日观察记录…")
			peekNotesEl.Key("viv-peek-notes-" + cg.ID)
			guardTextAreaIME(peekNotesEl)
		})
	})
}

// RenderVivariumInspector draws a compact Rerun-style vivarium & active-cage summary inside
// Shell's Right Companion Drawer when inspecting Pantry / Vivarium.
func (w *Workspace) RenderVivariumInspector(tok theme.Tokens) {
	w.EnsureVivariumLoaded()
	totalCages := len(w.VivariumCages)
	totalAnimals := 0
	alertCages := 0
	var activeCage *VivariumCage
	for i := range w.VivariumCages {
		cg := &w.VivariumCages[i]
		if cg.Status != "archived" {
			totalAnimals += cg.TotalAnimals()
		}
		if VivariumDensityWarning(*cg) != "" {
			alertCages++
		}
		if cg.ID == w.vivariumPeekID {
			activeCage = cg
		}
	}

	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("动物房 · 实时合规概览").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Spacer()
			components.Badge(fmt.Sprintf("%d 笼 / %d 只", totalCages, totalAnimals), components.BadgeAccent)
		})
		if alertCages > 0 {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger,
				fmt.Sprintf("%d 笼超出 GB 14925 推荐密度，请核查分笼。", alertCages), "", nil)
		}
		if activeCage != nil {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				renderVivariumAnimalSticker(tok, activeCage.Species, 28)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Textf("%s · %s", activeCage.CageCode, activeCage.Strain).
						Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					iacucTxt := formatVivariumIACUC(activeCage.IACUCNo)
					if iacucTxt == "" {
						iacucTxt = "IACUC 待补"
					}
					ui.Textf("%s · %.1f g", iacucTxt, activeCage.WeightG).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			})
			if w.Callbacks.LinkedDocsForCage != nil {
				linked := w.Callbacks.LinkedDocsForCage(activeCage.CageCode, activeCage.ID)
				renderLinkedExperimentsCard(tok, "viv-insp-linked-"+activeCage.ID, linked, func(relPath, docTitle string) {
					if w.Callbacks.OnOpenLinkedDoc != nil {
						w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
					}
				})
			}
		}
	})
}

// AddVivariumMilestone validates dateRaw as YYYY-MM-DD and appends a calendar-synced milestone to cageID.
func (w *Workspace) AddVivariumMilestone(cageID string, kind vivarium.MilestoneKind, dateRaw, titleRaw, defaultLabel string) error {
	w.EnsureVivariumLoaded()
	st := w.vivS2()
	dateStr := strings.TrimSpace(dateRaw)
	if len(dateStr) != 10 {
		st.milestoneErr = "日期格式须为 YYYY-MM-DD（如 2026-12-31）"
		return fmt.Errorf("%s", st.milestoneErr)
	}
	if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		st.milestoneErr = "日期无效，请输入真实存在的 YYYY-MM-DD 日期"
		return fmt.Errorf("%s", st.milestoneErr)
	}
	idx := w.findVivariumCageIdx(cageID)
	if idx < 0 {
		st.milestoneErr = "未找到对应动物笼卡"
		return fmt.Errorf("%s", st.milestoneErr)
	}
	cg := &w.VivariumCages[idx]
	title := strings.TrimSpace(titleRaw)
	if title == "" {
		title = firstNonEmptyStr(defaultLabel, vivarium.MilestoneKindLabel(kind))
	}
	st.milestoneErr = ""
	cg.Milestones = append(cg.Milestones, vivarium.Milestone{
		ID:      fmt.Sprintf("ms-%d", time.Now().UnixNano()),
		Kind:    kind,
		DateYMD: dateStr,
		Title:   title,
	})
	w.vivariumMsTitleDraft = ""
	_ = w.saveVivarium()
	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已添加 %s（%s）并同步日历", title, dateStr)})
	}
	return nil
}

func bindVivariumTextBox(w *Workspace, poolKey, elKey string, ptr *string, opts components.TextBoxOptions) *ui.TextInputElement {
	sig := w.pool().String(poolKey, ptr)
	el := components.TextBox(sig, opts)
	el.Key(elKey)
	guardTextInputIME(el)
	el.OnChange(func() {
		if ui.Untrack(el.Composing) {
			return
		}
		if ptr != nil {
			*ptr = sig.Peek()
		}
	})
	return el
}

func renderVivariumDialog(w *Workspace, tok theme.Tokens) {
	renderVivariumWeighOverlay(w, tok)
	renderVivariumHarvestOverlay(w, tok)
	c := ui.Current()
	if isMobileToolsLayout() {
		if !w.VivariumDialogOpen {
			return
		}
		title := "新建动物笼卡"
		if w.vivariumEditingID != "" {
			title = "编辑笼卡 · " + firstNonEmptyStr(w.vivariumDraft.CageCode, w.vivariumDraft.Strain)
		}
		ui.Overlay(func() {
			w.renderMobileVivariumPage(tok, title)
		})
		return
	}
	openSig := w.pool().Bool("vivarium-dlg-open", nil)
	if !w.VivariumDialogOpen {
		if openSig.Peek() {
			c.Post(func() {
				if !w.VivariumDialogOpen && openSig.Peek() {
					openSig.Set(false)
				}
			})
		}
		ui.Box().Key("vivarium-dlg").Children(func() {
			components.Dialog(openSig, func(ui.Element) {})
		})
		return
	}
	if !openSig.Peek() {
		c.Post(func() {
			if w.VivariumDialogOpen && !openSig.Peek() {
				openSig.Set(true)
			}
		})
	}
	dirtySig := w.vivariumDirtyConfirmSignal()
	var cageCodeEl *ui.TextInputElement
	// Esc / backdrop dismissal guard: unbacked openSig ensures kit/reactive.go
	// never clears w.VivariumDialogOpen before this watch runs.
	guardInit := false
	ui.Watch(openSig.Get, func(cur, prev bool) {
		if !guardInit {
			guardInit = true
			return
		}
		if prev && !cur && w.VivariumDialogOpen {
			if dirtySig.Peek() {
				// Second Escape cancels the dirty confirmation banner and returns focus to primary input.
				w.setVivariumDirtyConfirm(false)
				openSig.Set(true)
				if cageCodeEl != nil {
					c.Post(func() {
						if cageCodeEl != nil && cageCodeEl.Valid() {
							cageCodeEl.Focus(ui.FocusOptions{PreventScroll: true})
						}
					})
				}
				return
			}
			if w.IsVivariumFormDirty() {
				w.setVivariumDirtyConfirm(true)
				openSig.Set(true)
			} else {
				w.VivariumDialogOpen = false
				w.setVivariumDirtyConfirm(false)
				w.vivariumDialogErr = ""
				w.Invalidate()
			}
		}
	})
	t := ui.Untrack(c.Theme)
	title := "新建动物笼卡"
	if w.vivariumEditingID != "" {
		title = "编辑笼卡 · " + firstNonEmptyStr(w.vivariumDraft.CageCode, w.vivariumDraft.Strain)
	}
	maleSig := w.pool().Float("viv-male", &w.vivariumMaleF)
	femaleSig := w.pool().Float("viv-female", &w.vivariumFemaleF)
	weightSig := w.pool().Float("viv-weight", &w.vivariumWeightF)

	ui.Box().Key("vivarium-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			vw := ui.Untrack(func() float32 { return c.Size().Peek().Width })
			vh := ui.Untrack(func() float32 { return c.Size().Peek().Height })
			dlgW := float32(tok.Spacing48) * 16.5
			if vw > 0 {
				dlgW = min(dlgW, max(float32(tok.Spacing48)*8, vw-float32(tok.Spacing32)))
			}
			dlgMaxH := float32(tok.Spacing48) * 15.5
			if vh > 0 {
				dlgMaxH = min(dlgMaxH, max(float32(tok.Spacing48)*8, vh-float32(tok.Spacing32)))
			}
			panel.Label(title).Style(
				style.Width(dlgW),
				style.MaxWidth(dlgW),
				style.MaxHeight(dlgMaxH),
				style.Padding(0),
				style.Gap(0),
				style.Overflow(style.Clip),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				// Top dialog header
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.PawPrint()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					ui.DynamicOn(func() string {
						return VivariumDensityWarning(VivariumCage{
							Species:     w.vivariumDraft.Species,
							MaleCount:   int(maleSig.Get() + 0.5),
							FemaleCount: int(femaleSig.Get() + 0.5),
							Status:      w.vivariumDraft.Status,
						})
					}, func(warn string) {
						if warn != "" {
							components.Badge("GB 14925 "+warn, components.BadgeWarning)
						}
					})
					components.IconButton(lucide.X(), "关闭", components.ButtonGhost).Key("viv-dlg-x").OnClick(func() {
						if w.RequestCloseVivariumDialog() {
							openSig.Set(false)
						}
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

				ui.ScrollView().Key("viv-dlg-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
						if w.vivariumDialogErr != "" {
							kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, w.vivariumDialogErr, "", nil)
						}

						// 0. Sprint 2: GB 14925-2023 Batch Auto-Split & Copy Previous Cage
						renderVivariumBatchSplitSection(w, tok, false)

						// 1. Visual 8-species selector
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("实验动物物种载体").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
								for _, sp := range labsticker.AllAnimals() {
									sp := sp
									sel := w.vivariumDraft.Species == sp.ID
									tile := ui.ButtonBase().Key("viv-sp-"+string(sp.ID)).
										Label(sp.Title).
										Style(style.Width(float32(tok.Spacing48)*3.7), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle))
									if sel {
										tile.Style(style.Background(tok.AccentSoftBg), style.BorderWidth(1.5), style.BorderColor(tok.Accent))
									}
									theme.ApplyTactilePress(tile)
									tile.Children(func() {
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											renderVivariumAnimalSticker(tok, sp.ID, 30)
											ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
												ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
												ui.Text(sp.CommonStrains).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
											})
										})
									})
									tile.OnClick(func() {
										w.SelectVivariumDraftSpecies(sp)
										w.Invalidate()
									})
								}
							})
						})

						// 2. Core fields: Cage code, Strain, Room & RackPos
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("笼号 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								cageCodeEl = bindVivariumTextBox(w, "viv-cage-code", "viv-cage-code", &w.vivariumDraft.CageCode, components.TextBoxOptions{Placeholder: "如 C-01 / IVC-A2"})
								if w.vivariumNeedInitialFocus {
									w.vivariumNeedInitialFocus = false
									cageCodeEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
								}
							})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.8), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("品系 / 背景 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-strain", "viv-strain", &w.vivariumDraft.Strain, components.TextBoxOptions{Placeholder: "C57BL/6J / SD 大鼠 / 新西兰白兔"})
							})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("房间号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-room", "viv-room", &w.vivariumDraft.Room, components.TextBoxOptions{Placeholder: "SPF-01 房"})
							})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.4), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("笼架坐标").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-rackpos", "viv-rackpos", &w.vivariumDraft.RackPos, components.TextBoxOptions{Placeholder: "R2-B4"})
							})
						})

						// 3. Sex census & body weight with NumberInput + weight log append
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.1), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("雄性 ♂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(maleSig, 0, 100, 1).Key("viv-male").Label("雄性数量")
							})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.1), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("雌性 ♀").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(femaleSig, 0, 100, 1).Key("viv-female").Label("雌性数量")
							})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("当前均重 (g)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(weightSig, 0, 25000, 0.1).Key("viv-weight").Label("体重")
							})
							components.Button("+ 记录今日称重", components.ButtonSecondary).Key("viv-dlg-log-wt").OnClick(func() {
								if !w.allowQuickAction("viv-dlg-log-wt:" + w.vivariumEditingID) {
									return
								}
								today := time.Now().Format("2006-01-02")
								w.vivariumDraft.WeightHistory = append(w.vivariumDraft.WeightHistory, WeightEntry{
									Date:    today,
									WeightG: w.vivariumWeightF,
								})
								w.Invalidate()
							})
						})

						if len(w.vivariumDraft.WeightHistory) > 0 {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
								ui.Text("体重曲线记录：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								start := max(0, len(w.vivariumDraft.WeightHistory)-4)
								for _, we := range w.vivariumDraft.WeightHistory[start:] {
									components.Badge(fmt.Sprintf("%s: %.1fg", we.Date, we.WeightG), components.BadgeNeutral)
								}
							})
						}

						// Secondary compliance fields folded under default-collapsed disclosure
						moreOpen := w.vivS2().moreFieldsOpen
						moreIcon := lucide.ChevronRight()
						if moreOpen {
							moreIcon = lucide.ChevronDown()
						}
						ui.ButtonBase().Key("viv-more-fields-toggle").Label("更多字段").
							Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Align(style.Center), style.Justify(style.Start), style.Gap(float32(tok.Spacing4))).
							OnClick(func() {
								w.vivS2().moreFieldsOpen = !w.vivS2().moreFieldsOpen
								w.Invalidate()
							}).
							Children(func() {
								ui.Icon(moreIcon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								ui.Text("更多字段").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
							})

						if moreOpen {
							ui.Column().Key("viv-more-fields-panel").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
									ui.Column().Style(style.Width(float32(tok.Spacing48)*3.2), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("基因型").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-genotype", "viv-genotype", &w.vivariumDraft.Genotype, components.TextBoxOptions{Placeholder: "WT / Het / KO"})
									})
									ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("出生日期 (DOB)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										dobSig := w.pool().String("viv-dob", &w.vivariumDraft.DOB)
										dobEl := components.TextBox(dobSig, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"})
										dobEl.Key("viv-dob")
										guardTextInputIME(dobEl)
										dobEl.OnChange(func() {
											if ui.Untrack(dobEl.Composing) {
												return
											}
											w.vivariumDraft.DOB = dobSig.Peek()
										})
										ui.DynamicOn(dobSig.Get, func(dob string) {
											if age := VivariumAgeLabel(dob, time.Now()); age != "—" {
												ui.Text("当前："+age).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
											}
										})
									})
									ui.Column().Style(style.Width(float32(tok.Spacing48)*3.3), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("设施等级").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										gradeOpts := make([]components.SelectOption[string], 0, 4)
										for _, g := range []string{"SPF", "conventional", "isolator", "aquatic"} {
											gradeOpts = append(gradeOpts, components.SelectOption[string]{Value: g, Label: vivariumGradeLabel(g)})
										}
										components.Select(w.pool().String("viv-grade", &w.vivariumDraft.FacilityGrade), gradeOpts, "设施等级").Key("viv-grade").Style(style.Width(style.Fill))
									})
								})

								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
									ui.Column().Style(style.Width(float32(tok.Spacing48)*3.8), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("伦理批件号 (IACUC)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-iacuc", "viv-iacuc", &w.vivariumDraft.IACUCNo, components.TextBoxOptions{Placeholder: "如 IACUC-2026-0412"})
									})
									ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("个体标记方式与编号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-animal-ids", "viv-animal-ids", &w.vivariumDraft.AnimalIDs, components.TextBoxOptions{Placeholder: "剪耳/耳标 #01–#04"})
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("动物状态").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										stCodes := []string{"quarantine", "active", "in_study", "breeding", "archived"}
										stOpts := make([]components.SelectOption[string], 0, len(stCodes))
										for _, sCode := range stCodes {
											lbl, _ := vivariumStatusInfo(sCode)
											stOpts = append(stOpts, components.SelectOption[string]{Value: sCode, Label: lbl})
										}
										components.Select(w.pool().String("viv-status", &w.vivariumDraft.Status), stOpts, "动物状态").Key("viv-status").Style(style.Width(style.Fill))
									})
								})

								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
									ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("供应商 / 合格证号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-vendor", "viv-vendor", &w.vivariumDraft.Vendor, components.TextBoxOptions{Placeholder: "如 维通利华 / SCXK(京)2021-0006"})
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("关联实验课题").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-expref", "viv-expref", &w.vivariumDraft.ExperimentRef, components.TextBoxOptions{Placeholder: "如 HAMA 水凝胶创面愈合实验"})
									})
								})

								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
									ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.0), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("入栏日期").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-arrived", "viv-arrived", &w.vivariumDraft.ArrivedOn, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"})
									})
									ui.Column().Style(style.Width(float32(tok.Spacing48)*2.6), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("检疫适应期 (天)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										qF := float64(w.vivariumDraft.QuarantineDays)
										kit.ScrubNumber("viv-dlg-qdays", tok, &qF, kit.ScrubOptions{
											Unit: "天", Min: 0, Max: 30, Step: 1, Decimals: 0,
											OnCommit: func(_, to float64) {
												w.vivariumDraft.QuarantineDays = max(0, int(to+0.5))
												w.Invalidate()
											},
										})
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.0), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Text("伦理批件到期日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
										bindVivariumTextBox(w, "viv-iacuc-exp", "viv-iacuc-exp", &w.vivariumDraft.IACUCExpiresOn, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"})
									})
								})

								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("动物福利与健康观察（精神/被毛/体重异常/人道终点）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									notesSig := w.pool().String("viv-health-notes", &w.vivariumDraft.HealthNotes)
									notesEl := components.TextArea(notesSig).
										Placeholder("记录采食饮水、手术恢复、肿瘤负荷或丰容环境观察…")
									notesEl.Key("viv-health-notes")
									guardTextAreaIME(notesEl)
								})
							})
						}
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				ui.Show(dirtySig.Get, func() {
					ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.NoShrink(true)).Children(func() {
						ui.Row().Key("viv-dirty-guard").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("笼卡表单有未保存修改，确定放弃吗？").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.WarningText), style.Grow(1), style.MinWidth(0))
							discardBtn := components.Button("放弃修改", components.ButtonGhost).Key("viv-dirty-discard").OnClick(func() {
								w.ForceCloseVivariumDialog()
								openSig.Set(false)
							})
							discardBtn.AutoFocus(ui.FocusOptions{FocusVisible: true, PreventScroll: true})
							components.Button("继续编辑", components.ButtonSecondary).Key("viv-dirty-keep").OnClick(func() {
								w.setVivariumDirtyConfirm(false)
								if cageCodeEl != nil && cageCodeEl.Valid() {
									cageCodeEl.Focus(ui.FocusOptions{PreventScroll: true})
								}
							})
						})
					})
				})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					if w.vivariumEditingID != "" {
						ui.Box().Key("viv-del-" + w.vivariumEditingID).Children(func() {
							kit.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", kit.HoldToConfirmOptions{
								Duration: 900 * time.Millisecond,
								Tone:     kit.HoldDanger,
								OnConfirm: func() {
									w.vivariumHoldDelReady = false
									w.deleteVivariumCage(w.vivariumEditingID)
									w.ForceCloseVivariumDialog()
									openSig.Set(false)
								},
							})
						})
					}
					ui.Spacer()
					components.Button("取消", components.ButtonGhost).Key("viv-dlg-cancel").OnClick(func() {
						if w.RequestCloseVivariumDialog() {
							openSig.Set(false)
						}
					})
					components.Button(w.vivariumPrimarySaveLabel(), components.ButtonPrimary).Key("viv-dlg-save").OnClick(func() {
						if w.commitVivariumDialogPrimary() {
							openSig.Set(false)
						}
						w.Invalidate()
					})
				})
			})
		})
	})
}

func renderMobileVivariumCageRow(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	spec, hasSpec := labsticker.LookupAnimal(cg.Species)
	unit := "只"
	if hasSpec && spec.DefaultUnit != "" {
		unit = spec.DefaultUnit
	}
	statusTxt, _ := vivariumCageStatusInfo(cg)
	densityWarn := VivariumDensityWarning(cg)
	ageLabel := VivariumAgeLabel(cg.DOB, now)

	row := ui.ButtonBase().Key("mb-viv-row-"+cg.ID).
		Label("查看笼卡 "+cg.CageCode+" "+cg.Strain).
		Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(3), t.Space(3)), style.Background(tok.Surface), style.Justify(style.Start)).
		OnClick(func() {
			mygo.Haptics.Selection()
			if w != nil {
				w.OpenVivariumPeek(cg)
			}
		})
	theme.ApplyTactilePress(row)
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
			if w != nil {
				renderVivariumSelectToggle(w, tok, cg)
			}
			renderVivariumAnimalSticker(tok, cg.Species, 36)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					ui.Text(cg.Strain).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
					vivariumStatusGlyph(tok, cg.Status, statusTxt)
				})
				if grp := strings.TrimSpace(cg.Group); grp != "" {
					ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center)).Children(func() {
						ui.Row().Key("mb-viv-grp-"+cg.ID).Style(
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.AccentSoftBg),
							style.Align(style.Center),
							style.MinWidth(0),
							style.MaxWidth(style.Fill),
							style.Overflow(style.Clip),
						).Children(func() {
							ui.Text(grp).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).TooltipTruncated()
						})
					})
				}
				meta := fmt.Sprintf("♂%d ♀%d (%d%s)", cg.MaleCount, cg.FemaleCount, cg.TotalAnimals(), unit)
				if ageLabel != "—" {
					meta += " · " + ageLabel
				}
				if cg.WeightG > 0 {
					meta += fmt.Sprintf(" · %.1fg", cg.WeightG)
				}
				if loc := strings.TrimSpace(cg.Room + " " + cg.RackPos); loc != "" {
					meta += " · " + loc
				}
				ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				if cg.TotalAnimals() > 0 {
					vivariumSexRatioBar(tok, cg, float32(tok.Spacing4), 0)
				}
				if densityWarn != "" {
					ui.Text("⚠ "+densityWarn).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
			ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
		})
	})
	if w != nil {
		attachVivariumCageContextMenu(row, tok, w, cg)
	}
}

func renderMobileVivariumLedgerList(w *Workspace, tok theme.Tokens, filtered []VivariumCage) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	now := time.Now()
	ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
		for i, cg := range filtered {
			cg := cg
			if i > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			}
			spec, _ := labsticker.LookupAnimal(cg.Species)
			statusTxt, _ := vivariumCageStatusInfo(cg)
			rowEl := ui.Row().Key("mb-viv-tbl-"+cg.ID).Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2)))
			rowEl.Children(func() {
				renderVivariumSelectToggle(w, tok, cg)
				infoBtn := ui.ButtonBase().Key("mb-viv-tbl-open-"+cg.ID).
					Label("查看笼卡 "+cg.CageCode).
					Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).
					OnClick(func() {
						mygo.Haptics.Selection()
						w.OpenVivariumPeek(cg)
					})
				infoBtn.Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
							lbl := cg.Strain
							if spec.Title != "" {
								lbl = spec.Title + " · " + cg.Strain
							}
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						})
						sub := fmt.Sprintf("%d♂/%d♀ · %s", cg.MaleCount, cg.FemaleCount, VivariumAgeLabel(cg.DOB, now))
						if cg.WeightG > 0 {
							sub += fmt.Sprintf(" · %.1fg", cg.WeightG)
						}
						if cg.IACUCNo != "" {
							sub += " · " + cg.IACUCNo
						}
						ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
				})
				stBtn := ui.ButtonBase().Key("mb-viv-tbl-st-" + cg.ID).Label("切换状态 " + statusTxt).Style(style.MinHeight(t.Space(11)), style.Padding(0, float32(tok.Spacing8)), style.NoShrink(true))
				stBtn.Children(func() {
					vivariumStatusGlyph(tok, cg.Status, statusTxt)
				})
				stBtn.OnClick(func() {
					if !w.allowQuickAction("mb-viv-tbl-st:" + cg.ID) {
						return
					}
					if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
						w.VivariumCages[idx].Status = vivariumNextStatus(w.VivariumCages[idx].Status)
						_ = w.saveVivarium()
						w.Invalidate()
					}
				})
			})
			if w != nil {
				attachVivariumCageContextMenu(rowEl, tok, w, cg)
			}
		}
	})
}

func (w *Workspace) renderMobileVivariumPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left
	dirtySig := w.vivariumDirtyConfirmSignal()
	var cageCodeEl *ui.TextInputElement
	maleSig := w.pool().Float("viv-male", &w.vivariumMaleF)
	femaleSig := w.pool().Float("viv-female", &w.vivariumFemaleF)
	ui.Column().Key("mb-viv-dlg-root").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if dirtySig.Peek() {
				w.setVivariumDirtyConfirm(false)
				if cageCodeEl != nil && cageCodeEl.Valid() {
					cageCodeEl.Focus(ui.FocusOptions{PreventScroll: true})
				}
				return
			}
			_ = w.RequestCloseVivariumDialog()
		})
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			components.Button("取消", components.ButtonGhost).Key("mb-viv-dlg-cancel").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
				_ = w.RequestCloseVivariumDialog()
			})
			ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			saveLbl := w.vivariumPrimarySaveLabel()
			components.Button(saveLbl, components.ButtonPrimary).Key("mb-viv-dlg-save").Label(saveLbl).Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
				if w.commitVivariumDialogPrimary() {
					w.VivariumDialogOpen = false
				}
				w.Invalidate()
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		ui.Show(dirtySig.Get, func() {
			ui.Row().Key("mb-viv-dirty-guard").Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.Background(tok.WarningBg), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				ui.Text("笼卡表单有未保存修改，确定放弃吗？").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.WarningText), style.Grow(1), style.MinWidth(0))
				discardBtn := components.Button("放弃修改", components.ButtonGhost).Key("mb-viv-dirty-discard").Style(style.MinHeight(t.Space(11))).OnClick(func() {
					w.ForceCloseVivariumDialog()
				})
				discardBtn.AutoFocus(ui.FocusOptions{FocusVisible: true, PreventScroll: true})
				components.Button("继续编辑", components.ButtonSecondary).Key("mb-viv-dirty-keep").Style(style.MinHeight(t.Space(11))).OnClick(func() {
					w.setVivariumDirtyConfirm(false)
					if cageCodeEl != nil && cageCodeEl.Valid() {
						cageCodeEl.Focus(ui.FocusOptions{PreventScroll: true})
					}
				})
			})
		})

		ui.ScrollView().Key("mb-viv-dlg-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				if w.vivariumDialogErr != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, w.vivariumDialogErr, "", nil)
				}
				ui.DynamicOn(func() string {
					return VivariumDensityWarning(VivariumCage{
						Species:     w.vivariumDraft.Species,
						MaleCount:   int(maleSig.Get() + 0.5),
						FemaleCount: int(femaleSig.Get() + 0.5),
						Status:      w.vivariumDraft.Status,
					})
				}, func(warn string) {
					if warn != "" {
						kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "GB 14925 "+warn, "", nil)
					}
				})

				renderVivariumBatchSplitSection(w, tok, true)

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Text("实验动物物种").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					animals := labsticker.AllAnimals()
					const cols = 2
					for i := 0; i < len(animals); i += cols {
						end := min(i+cols, len(animals))
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							for _, sp := range animals[i:end] {
								sp := sp
								sel := w.vivariumDraft.Species == sp.ID
								bg, bd := tok.Surface, tok.Border
								if sel {
									bg, bd = tok.AccentSoftBg, tok.Accent
								}
								tile := ui.ButtonBase().Key("mb-viv-sp-"+string(sp.ID)).
									Label(sp.Title).
									Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(t.Space(11)), style.Padding(t.Space(2), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd))
								theme.ApplyTactilePress(tile)
								tile.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
										renderVivariumAnimalSticker(tok, sp.ID, 28)
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											ui.Text(sp.CommonStrains).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										})
									})
								})
								tile.OnClick(func() {
									w.SelectVivariumDraftSpecies(sp)
									w.Invalidate()
								})
							}
						})
					}
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("笼号 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						cageCodeEl = bindVivariumTextBox(w, "viv-cage-code", "mb-viv-cage-code", &w.vivariumDraft.CageCode, components.TextBoxOptions{Placeholder: "如 C-01"})
						cageCodeEl.Style(style.Width(style.Fill))
						if w.vivariumNeedInitialFocus {
							w.vivariumNeedInitialFocus = false
							cageCodeEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
						}
					})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("品系 / 背景 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						bindVivariumTextBox(w, "viv-strain", "mb-viv-strain", &w.vivariumDraft.Strain, components.TextBoxOptions{Placeholder: "C57BL/6J / SD 大鼠"}).Style(style.Width(style.Fill))
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("房间号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						bindVivariumTextBox(w, "viv-room", "mb-viv-room", &w.vivariumDraft.Room, components.TextBoxOptions{Placeholder: "SPF-01 房"}).Style(style.Width(style.Fill))
					})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("笼架坐标").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						bindVivariumTextBox(w, "viv-rackpos", "mb-viv-rackpos", &w.vivariumDraft.RackPos, components.TextBoxOptions{Placeholder: "R2-B4"}).Style(style.Width(style.Fill))
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("雄性 ♂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.NumberInput(maleSig, 0, 100, 1).Key("mb-viv-male").Label("雄性数量")
					})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("雌性 ♀").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.NumberInput(femaleSig, 0, 100, 1).Key("mb-viv-female").Label("雌性数量")
					})
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Text("当前均重 (g · 精确到 0.1 g)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Button("-0.1", components.ButtonSecondary).Key("mb-viv-wt-minus").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							w.vivariumWeightF = max(0.0, roundToTenth(w.vivariumWeightF-0.1))
							w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", w.vivariumWeightF)
							w.Invalidate()
						})
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							wSig := w.pool().String("mb-viv-weight-text", &w.vivariumMobileWeightStr)
							wtEl := components.TextBox(wSig, components.TextBoxOptions{Placeholder: "如 18.3"})
							wtEl.Key("mb-viv-weight-text").Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
							guardTextInputIME(wtEl)
							wtEl.OnChange(func() {
								if ui.Untrack(wtEl.Composing) {
									return
								}
								raw := strings.TrimSpace(wSig.Peek())
								w.vivariumMobileWeightStr = raw
								if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 && v <= 25000 {
									w.vivariumWeightF = roundToTenth(v)
								}
							})
						})
						components.Button("+0.1", components.ButtonSecondary).Key("mb-viv-wt-plus").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							w.vivariumWeightF = min(25000.0, roundToTenth(w.vivariumWeightF+0.1))
							w.vivariumMobileWeightStr = fmt.Sprintf("%.1f", w.vivariumWeightF)
							w.Invalidate()
						})
						components.Button("+ 记录称重", components.ButtonSecondary).Key("mb-viv-wt-log").Style(style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
							if !w.allowQuickAction("mb-viv-wt-log:" + w.vivariumEditingID) {
								return
							}
							today := time.Now().Format("2006-01-02")
							w.vivariumDraft.WeightHistory = append(w.vivariumDraft.WeightHistory, WeightEntry{
								Date:    today,
								WeightG: roundToTenth(w.vivariumWeightF),
							})
							w.Invalidate()
						})
					})
				})

				mbMoreOpen := w.vivS2().moreFieldsOpen
				mbMoreIcon := lucide.ChevronRight()
				if mbMoreOpen {
					mbMoreIcon = lucide.ChevronDown()
				}
				ui.ButtonBase().Key("mb-viv-more-fields-toggle").Label("更多字段").
					Style(style.Width(style.Fill), style.MinHeight(t.Space(11)), style.Align(style.Center), style.Justify(style.Start), style.Gap(t.Space(1))).
					OnClick(func() {
						w.vivS2().moreFieldsOpen = !w.vivS2().moreFieldsOpen
						w.Invalidate()
					}).
					Children(func() {
						ui.Icon(mbMoreIcon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
						ui.Text("更多字段").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					})

				if mbMoreOpen {
					ui.Column().Key("mb-viv-more-fields-panel").Style(style.Width(style.Fill), style.Gap(t.Space(3))).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							ui.Text("基因型").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindVivariumTextBox(w, "viv-genotype", "mb-viv-genotype", &w.vivariumDraft.Genotype, components.TextBoxOptions{Placeholder: "WT / KO"}).Style(style.Width(style.Fill))
						})

						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("出生日期 (DOB)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-dob", "mb-viv-dob", &w.vivariumDraft.DOB, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill))
							})
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("设施等级").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								gradeOpts := make([]components.SelectOption[string], 0, 4)
								for _, g := range []string{"SPF", "conventional", "isolator", "aquatic"} {
									gradeOpts = append(gradeOpts, components.SelectOption[string]{Value: g, Label: vivariumGradeLabel(g)})
								}
								components.Select(w.pool().String("viv-grade", &w.vivariumDraft.FacilityGrade), gradeOpts, "设施等级").Key("mb-viv-grade").Style(style.Width(style.Fill))
							})
						})

						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("伦理批件 (IACUC)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-iacuc", "mb-viv-iacuc", &w.vivariumDraft.IACUCNo, components.TextBoxOptions{Placeholder: "IACUC-2026-0412"}).Style(style.Width(style.Fill))
							})
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("动物状态").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								stCodes := []string{"quarantine", "active", "in_study", "breeding", "archived"}
								stOpts := make([]components.SelectOption[string], 0, len(stCodes))
								for _, sCode := range stCodes {
									lbl, _ := vivariumStatusInfo(sCode)
									stOpts = append(stOpts, components.SelectOption[string]{Value: sCode, Label: lbl})
								}
								components.Select(w.pool().String("viv-status", &w.vivariumDraft.Status), stOpts, "动物状态").Key("mb-viv-status").Style(style.Width(style.Fill))
							})
						})

						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							ui.Text("个体标记与关联实验").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindVivariumTextBox(w, "viv-animal-ids", "mb-viv-animal-ids", &w.vivariumDraft.AnimalIDs, components.TextBoxOptions{Placeholder: "剪耳/耳标 #01–#04"}).Style(style.Width(style.Fill))
							bindVivariumTextBox(w, "viv-expref", "mb-viv-expref", &w.vivariumDraft.ExperimentRef, components.TextBoxOptions{Placeholder: "关联实验课题"}).Style(style.Width(style.Fill))
						})

						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("供应商 / 合格证号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-vendor", "mb-viv-vendor", &w.vivariumDraft.Vendor, components.TextBoxOptions{Placeholder: "如 维通利华 / SCXK"}).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
							})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.3), style.Gap(t.Space(1))).Children(func() {
								ui.Text("检疫适应期 (天)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								qSig := w.pool().String("mb-viv-qdays", &w.vivariumQDaysStr)
								qEl := components.TextBox(qSig, components.TextBoxOptions{Placeholder: "如 7"})
								qEl.Key("mb-viv-qdays").Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
								guardTextInputIME(qEl)
								qEl.OnChange(func() {
									if ui.Untrack(qEl.Composing) {
										return
									}
									raw := strings.TrimSpace(qSig.Peek())
									w.vivariumQDaysStr = raw
									if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 90 {
										w.vivariumDraft.QuarantineDays = n
									}
								})
							})
						})

						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("入栏日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-arrived", "mb-viv-arrived", &w.vivariumDraft.ArrivedOn, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
							})
							ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
								ui.Text("批件到期日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								bindVivariumTextBox(w, "viv-iacuc-exp", "mb-viv-iacuc-exp", &w.vivariumDraft.IACUCExpiresOn, components.TextBoxOptions{Placeholder: "YYYY-MM-DD"}).Style(style.Width(style.Fill), style.MinHeight(t.Space(11)))
							})
						})

						ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
							ui.Text("动物福利与健康观察").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							notesEl := components.TextArea(w.pool().String("viv-health-notes", &w.vivariumDraft.HealthNotes)).
								Placeholder("采食饮水、手术恢复或人道终点观察…")
							notesEl.Key("mb-viv-health-notes").Style(style.Width(style.Fill))
							guardTextAreaIME(notesEl)
						})
					})
				}

				if w.vivariumEditingID != "" {
					ui.Box().Key("mb-viv-del-" + w.vivariumEditingID).Children(func() {
						kit.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", kit.HoldToConfirmOptions{
							Duration: 900 * time.Millisecond,
							Tone:     kit.HoldDanger,
							OnConfirm: func() {
								w.vivariumHoldDelReady = false
								w.deleteVivariumCage(w.vivariumEditingID)
								w.VivariumDialogOpen = false
								w.Invalidate()
							},
						})
					})
				}
			})
		})
	})
}

func resolveVivariumFilterLabels(fields []kit.FilterField, af kit.ActiveFilter) (string, string) {
	fLbl := af.FieldKey
	oLbl := af.Value
	for _, fd := range fields {
		if fd.Key != af.FieldKey {
			continue
		}
		fLbl = fd.Label
		for _, opt := range fd.Options {
			if opt.Value == af.Value {
				oLbl = opt.Label
				break
			}
		}
		break
	}
	return fLbl, oLbl
}

// renderVivariumFilterBar renders the Vivarium search and multi-condition filter bar
// without the duplicate outer magnifying-glass icon next to ui.SearchField.
func renderVivariumFilterBar(tok theme.Tokens, st *kit.FilterBarState, fields []kit.FilterField, savedViews []kit.SavedFilterView, searchPlaceholder string) {
	if st == nil {
		st = craft.NewFilterBarState()
	}
	c := ui.Current()
	hasAnyFilter := func() bool {
		return len(st.Active.Get()) > 0 || st.Query.Get() != ""
	}

	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
		// Row 1: Fluid SearchField (no duplicate outer Search icon) + +筛选 + 清空筛选
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			sf := ui.SearchField(st.Query).
				Placeholder(searchPlaceholder)
			guardTextInputIME(sf)
			inp := sf.
				Key("vivarium-search").
				Label(searchPlaceholder)
			inp.Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Width(style.Fill),
				style.MinHeight(float32(tok.InputHeight)),
				style.Radius(float32(tok.ControlRadius)),
				style.FontSize(float32(tok.TextData)),
				style.Background(tok.Surface),
				style.BorderColor(tok.Border),
				style.TextColor(tok.Text),
			)

			if len(fields) > 0 {
				addBtn := components.Button("+ 筛选", components.ButtonSecondary).Style(style.NoShrink(true)).OnClick(func() {
					next := !st.PickerOpen.Peek()
					st.PickerOpen.Set(next)
					if next && st.PickerField.Peek() == "" {
						st.PickerField.Set(fields[0].Key)
					}
				})
				ui.PopoverBase(addBtn, st.PickerOpen, func(panel ui.Element) {
					kit.ApplyElevation(panel, tok, kit.ElevationFloating)
					panel.Style(
						theme.AnchoredPopoverTransition(),
						style.Dynamic(func() style.Attr {
							vw := c.Size().Get().Width
							popW := float32(tok.Spacing48) * 6.8
							if vw > 0 && popW > vw-float32(tok.Spacing32) {
								popW = max(float32(tok.Spacing48)*5, vw-float32(tok.Spacing32))
							}
							return style.Width(popW)
						}),
						style.Padding(float32(tok.Spacing8)),
						style.Gap(float32(tok.Spacing8)),
					)

					ui.Text("组合条件筛选").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Bold),
						style.TextColor(tok.TextMuted),
					)
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
						for _, fd := range fields {
							fd := fd
							isCur := func() bool { return st.PickerField.Get() == fd.Key }
							ui.ButtonBase().Label(fd.Label).OnClick(func() {
								st.PickerField.Set(fd.Key)
							}).Style(
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Hover(style.Background(tok.GhostHover)),
								style.When(isCur, style.Background(tok.SelectedRow), style.BorderWidth(1), style.BorderColor(tok.Border)),
							).Children(func() {
								ui.Text(fd.Label).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(func() style.Color {
										if isCur() {
											return tok.Text
										}
										return tok.TextMuted
									}),
									style.SingleLine(true),
								)
							})
						}
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
					ui.DynamicOn(st.PickerField.Get, func(activeFieldKey string) {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							for _, fd := range fields {
								if fd.Key != activeFieldKey {
									continue
								}
								for _, opt := range fd.Options {
									opt := opt
									on := func() bool { return st.HasFilter(fd.Key, opt.Value) }
									kit.ListItem("viv-filter-"+fd.Key+"-"+opt.Value, tok, kit.ListItemOptions{
										Title:        opt.Label,
										SelectedWhen: on,
										StartSlot: func() {
											ui.Icon(func() *ui.SVG {
												if on() {
													return lucide.CircleCheck()
												}
												return lucide.Circle()
											}).Style(
												style.Width(float32(tok.IconSm)),
												style.Height(float32(tok.IconSm)),
												style.TextColor(func() style.Color {
													if on() {
														return tok.Accent
													}
													return tok.TextMuted
												}),
											)
										},
										OnClick: func() {
											st.ToggleFilter(fd.Key, opt.Value)
										},
									})
								}
							}
						})
					})
				})
			}

			ui.Show(hasAnyFilter, func() {
				components.Button("清空筛选", components.ButtonGhost).Style(style.NoShrink(true)).OnClick(func() {
					st.Query.Set("")
					st.ClearFilters()
				})
			})
		})

		// Row 2: Wrapping saved quick views (never overflow or clip; >=44px touch targets on mobile)
		if len(savedViews) > 0 {
			chipMinH := float32(tok.Spacing32)
			if isMobileToolsLayout() {
				chipMinH = ui.Untrack(c.Theme).Space(11)
			}
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				for _, sv := range savedViews {
					sv := sv
					active := func() bool {
						curID := st.SavedViewID.Get()
						return curID == sv.ID || (curID == "" && len(sv.Filters) == 0 && len(st.Active.Get()) == 0)
					}
					ui.ButtonBase().Label(sv.Label).OnClick(func() {
						st.ApplySavedView(sv)
					}).Style(
						style.MinHeight(chipMinH),
						style.Padding(0, float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.NoShrink(true),
						style.Cursor(style.CursorPointer),
						style.Background(func() style.Color {
							if active() {
								return tok.SelectedRow
							}
							return tok.RecessedWell
						}),
						style.Hover(style.Background(tok.GhostHover)),
					).Children(func() {
						ui.Text(sv.Label).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.FontWeight(func() style.Weight {
								if active() {
									return style.Semibold
								}
								return style.Regular
							}),
							style.TextColor(func() style.Color {
								if active() {
									return tok.Text
								}
								return tok.TextMuted
							}),
							style.SingleLine(true),
						)
					})
				}
			})
		}

		// Row 3: Active filter chips
		ui.Show(func() bool { return len(st.Active.Get()) > 0 }, func() {
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("已启用条件：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.For(st.Active, func(f kit.ActiveFilter) string {
					return f.FieldKey + "=" + f.Value
				}, func(f kit.ActiveFilter) {
					fLbl, oLbl := resolveVivariumFilterLabels(fields, f)
					ui.ButtonBase().
						Label(fmt.Sprintf("%s: %s", fLbl, oLbl)).
						OnClick(func() { st.ToggleFilter(f.FieldKey, f.Value) }).
						Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.AccentSoftBg),
							style.BorderWidth(1),
							style.BorderColor(tok.BorderSelected),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing4)),
						).Children(func() {
						ui.Text(fLbl+":").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						ui.Text(oLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
						ui.Icon(lucide.X()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted))
					})
				})
			})
		})
	})
}
