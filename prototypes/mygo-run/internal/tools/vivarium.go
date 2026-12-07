package tools

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/schedule"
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
	Status         string                     `json:"status"` // quarantine | active | in_study | breeding | archived
	ExperimentRef  string                     `json:"experimentRef,omitempty"`
	HealthNotes    string                     `json:"healthNotes,omitempty"`
	UpdatedAt      string                     `json:"updatedAt,omitempty"`
}

// TotalAnimals returns total headcount (male + female) in the cage.
func (c VivariumCage) TotalAnimals() int {
	m := max(0, c.MaleCount)
	f := max(0, c.FemaleCount)
	return m + f
}

// EnsureVivariumLoaded lazily loads saved cages from Callbacks.LoadVivarium.
func (w *Workspace) EnsureVivariumLoaded() {
	if w.vivariumLoaded {
		return
	}
	w.vivariumLoaded = true
	if w.Callbacks.LoadVivarium == nil {
		return
	}
	if cages, err := w.Callbacks.LoadVivarium(); err == nil && cages != nil {
		w.VivariumCages = cages
	}
}

func (w *Workspace) saveVivarium() error {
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

// SplitVivariumCage splits animals out of parentID into a new child cage using internal/vivarium rules.
func (w *Workspace) SplitVivariumCage(parentID string, splitMale, splitFemale int) (VivariumCage, bool) {
	w.EnsureVivariumLoaded()
	idx := w.findVivariumCageIdx(parentID)
	if idx < 0 {
		return VivariumCage{}, false
	}
	parent := w.VivariumCages[idx]
	childCode := fmt.Sprintf("%s-S%d", parent.CageCode, len(w.VivariumCages)+1)
	updIn, childIn, err := vivarium.ComputeSplit(parent.toEngineInput(), childCode, splitMale, splitFemale)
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
	child.MaleCount = childIn.MaleCount
	child.FemaleCount = childIn.FemaleCount
	child.Status = childIn.Status
	child.Milestones = nil
	w.VivariumCages = append(w.VivariumCages, child)
	_ = w.saveVivarium()

	if w.Callbacks.OnToast != nil {
		origParent := parent
		origParent.MaleCount += splitMale
		origParent.FemaleCount += splitFemale
		childID := child.ID
		w.Callbacks.OnToast(kit.Toast{
			Tone:      kit.ToastSuccess,
			Message:   fmt.Sprintf("已分笼新建 %s（%d♂/%d♀）", child.CageCode, splitMale, splitFemale),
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

func vivariumStatusInfo(status string) (string, components.BadgeTone) {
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

// OpenNewVivariumDialog opens the modal form to register a new animal cage card.
func (w *Workspace) OpenNewVivariumDialog() {
	w.EnsureVivariumLoaded()
	idx := len(w.VivariumCages) + 1
	w.vivariumEditingID = ""
	w.vivariumDialogErr = ""
	w.vivariumHoldDelReady = false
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
	w.VivariumDialogOpen = true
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
	w.vivariumDraft = copyCage
	w.vivariumMaleF = float64(copyCage.MaleCount)
	w.vivariumFemaleF = float64(copyCage.FemaleCount)
	w.vivariumWeightF = copyCage.WeightG
	w.VivariumDialogOpen = true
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
	w.vivariumDraft.WeightG = w.vivariumWeightF
	w.vivariumDraft.Genotype = strings.TrimSpace(w.vivariumDraft.Genotype)
	w.vivariumDraft.Room = strings.TrimSpace(w.vivariumDraft.Room)
	w.vivariumDraft.RackPos = strings.TrimSpace(w.vivariumDraft.RackPos)
	w.vivariumDraft.DOB = strings.TrimSpace(w.vivariumDraft.DOB)
	w.vivariumDraft.IACUCNo = strings.TrimSpace(w.vivariumDraft.IACUCNo)
	w.vivariumDraft.Vendor = strings.TrimSpace(w.vivariumDraft.Vendor)
	w.vivariumDraft.CertNo = strings.TrimSpace(w.vivariumDraft.CertNo)
	w.vivariumDraft.IDMethod = strings.TrimSpace(w.vivariumDraft.IDMethod)
	w.vivariumDraft.AnimalIDs = strings.TrimSpace(w.vivariumDraft.AnimalIDs)
	w.vivariumDraft.ExperimentRef = strings.TrimSpace(w.vivariumDraft.ExperimentRef)
	w.vivariumDraft.HealthNotes = strings.TrimSpace(w.vivariumDraft.HealthNotes)
	w.vivariumDraft.UpdatedAt = time.Now().Format("2006-01-02 15:04")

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
		w.vivariumDialogErr = err.Error()
		return false
	}
	w.vivariumDialogErr = ""
	w.VivariumDialogOpen = false
	return true
}

// OpenVivariumPeek opens the right-hand Linear/Twenty-style SidePeek live inspector
// for cg without losing context of the rack or table view.
func (w *Workspace) OpenVivariumPeek(cg VivariumCage) {
	w.EnsureVivariumLoaded()
	w.vivariumPeekID = cg.ID
	w.VivariumPeekOpen = true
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
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	spec, _ := labsticker.LookupAnimal(c.Species)
	hay := strings.ToLower(strings.Join([]string{
		c.CageCode, spec.Title, c.Strain, c.Genotype, c.Room, c.RackPos,
		c.IACUCNo, c.Vendor, c.CertNo, c.AnimalIDs, c.ExperimentRef, c.HealthNotes,
	}, " "))
	return strings.Contains(hay, q)
}

func vivariumMatchesFilterState(c VivariumCage, fs kit.FilterBarState) bool {
	if !vivariumMatchesFilter(c, fs.Query, "") {
		return false
	}
	if len(fs.Active) == 0 {
		return true
	}
	// Group active pills by FieldKey: OR within the same field, AND across fields.
	byField := map[string][]string{}
	for _, af := range fs.Active {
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileLayout {
		t := c.Theme()
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				kit.IconBox(tok, lucide.PawPrint(), tok.Accent)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("动物房").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d 笼 · %d 只/尾", totalCages, totalAnimals).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
				})
				if components.Button("+ 新建笼卡", components.ButtonPrimary).Shrink(0).Clicked() {
					w.OpenNewVivariumDialog()
				}
			})
			components.Tabs(&w.vivariumViewTab, components.TabsSegmented, "笼架视图", "动物台账")
		})
	} else {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			kit.SectionHeader(tok, lucide.PawPrint(), "动物房 · 笼卡与实验动物台账",
				fmt.Sprintf("%d 笼 · %d 只/尾", totalCages, totalAnimals), func() {
					components.Tabs(&w.vivariumViewTab, components.TabsSegmented, "笼架视图", "动物台账")
					if components.Button("+ 新建笼卡", components.ButtonPrimary).Clicked() {
						w.OpenNewVivariumDialog()
					}
				})
		})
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
	savedViews := []kit.SavedFilterView{
		{ID: "all", Label: fmt.Sprintf("全部 (%d)", totalCages)},
		{ID: "SPF", Label: fmt.Sprintf("SPF 屏障 (%d)", spfCages), Filters: []kit.ActiveFilter{{FieldKey: "grade", Value: "SPF"}}},
		{ID: "in_study", Label: fmt.Sprintf("实验中 (%d)", inStudyCages), Filters: []kit.ActiveFilter{{FieldKey: "status", Value: "in_study"}}},
		{ID: "qb", Label: fmt.Sprintf("检疫/繁育 (%d)", qbCages), Filters: []kit.ActiveFilter{{FieldKey: "status", Value: "quarantine"}, {FieldKey: "status", Value: "breeding"}}},
		{ID: "density", Label: fmt.Sprintf("密度预警 (%d)", densityAlerts), Filters: []kit.ActiveFilter{{FieldKey: "density", Value: "alert"}}},
	}
	// Keep legacy vivariumSearch synced on first non-empty assignment
	if w.vivariumSearch != "" && w.vivariumFilterState.Query == "" {
		w.vivariumFilterState.Query = w.vivariumSearch
	}
	kit.FilterBar("vivarium-filter-bar", tok, &w.vivariumFilterState, fields, savedViews, "搜笼号、品系、基因型、伦理批件或实验…")
	w.vivariumSearch = w.vivariumFilterState.Query

	var filtered []VivariumCage
	for _, cg := range w.VivariumCages {
		if vivariumMatchesFilterState(cg, w.vivariumFilterState) {
			filtered = append(filtered, cg)
		}
	}

	if len(filtered) == 0 {
		msg := "点击右上角「+ 新建笼卡」登记小鼠、大鼠、兔、比格犬等实验动物笼位与 IACUC 批件。"
		if totalCages > 0 {
			msg = "当前组合筛选条件下无匹配笼卡，可清空筛选条件查看全部。"
		}
		kit.EmptyState(tok, lucide.PawPrint(), "动物房暂无匹配笼卡", msg, "+ 新建笼卡", func() {
			w.OpenNewVivariumDialog()
		})
		return
	}

	if w.vivariumViewTab == 1 {
		if mobileLayout {
			renderMobileVivariumLedgerList(w, tok, filtered)
			return
		}
		renderVivariumTableView(w, tok, filtered)
		return
	}

	// Cage Card Rack View grouped by facility grade
	gradeOrder := []string{"SPF", "conventional", "isolator", "aquatic"}
	buckets := map[string][]VivariumCage{}
	for _, cg := range filtered {
		g := cg.FacilityGrade
		if g == "" {
			g = "SPF"
		}
		buckets[g] = append(buckets[g], cg)
	}

	now := time.Now()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileLayout {
		t := c.Theme()
		for _, g := range gradeOrder {
			list := buckets[g]
			if len(list) == 0 {
				continue
			}
			sort.SliceStable(list, func(i, j int) bool {
				return list[i].CageCode < list[j].CageCode
			})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("mb-viv-tier-"+g).Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					kit.IconBox(tok, lucide.Building(), tok.Accent)
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(vivariumGradeLabel(g)).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					components.Badge(fmt.Sprintf("%d 笼", len(list)), components.BadgeOptions{Tone: components.BadgeNeutral})
				})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
					for i, cg := range list {
						cg := cg
						if i > 0 {
							// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
						}
						renderMobileVivariumCageRow(w, tok, cg, now)
					}
				})
			})
		}
		return
	}
	for _, g := range gradeOrder {
		list := buckets[g]
		if len(list) == 0 {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].CageCode < list[j].CageCode
		})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		tierBox := ui.Column().Key("viv-tier-"+g).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
		kit.ApplyElevation(tierBox, tok, kit.ElevationCard)
		tierBox.Children(func() {
			kit.SectionHeader(tok, lucide.Building(), vivariumGradeLabel(g),
				fmt.Sprintf("%d 笼", len(list)), nil)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
				for _, cg := range list {
					cg := cg
					renderVivariumCageCard(w, tok, cg, now)
				}
			})
		})
	}
}

// RenderVivariumPreviewCards renders read-only Vivarium cage cards (for Storybook / edge demos).
func RenderVivariumPreviewCards(tok theme.Tokens, cages []VivariumCage, now time.Time) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
		for _, cg := range cages {
			cg := cg
			renderVivariumCageCard(nil, tok, cg, now)
		}
	})
}

func renderVivariumCageCard(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time) {
	spec, hasSpec := labsticker.LookupAnimal(cg.Species)
	unit := "只"
	if hasSpec && spec.DefaultUnit != "" {
		unit = spec.DefaultUnit
	}
	statusTxt, statusTone := vivariumStatusInfo(cg.Status)
	densityWarn := VivariumDensityWarning(cg)
	ageLabel := VivariumAgeLabel(cg.DOB, now)

	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 6.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.ButtonBase().Key("viv-card-"+cg.ID).
		Label("编辑笼卡 "+cg.CageCode+" "+cg.Strain).
		Style(style.Width(float32(tok.Spacing48)*6.2), style.Padding(float32(tok.Spacing12), float32(tok.Spacing12)))
	kit.ApplyElevation(card, tok, kit.ElevationCard)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if card.Hovered() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		card.Border(1, tok.BorderStrong)
	}
	theme.ApplyTactilePress(card)
	kit.ApplyFocusRing(card, tok)

	card.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// Header: Cage code + Strain + Status badge
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cg.Strain).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Badge(statusTxt, components.BadgeOptions{Tone: statusTone})
			})

			// Body: Animal vector sticker + census / genotype / age / weight
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				stickerBox := ui.Column().Style(style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Justify(style.Center))
				stickerBox.Children(func() {
					labsticker.RenderAnimalSticker(cg.Species, 42)
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
					census := fmt.Sprintf("♂ %d · ♀ %d（共 %d %s）", cg.MaleCount, cg.FemaleCount, cg.TotalAnimals(), unit)
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(census).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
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
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			})

			// Footer compliance badges: IACUC + GB 14925 density warning
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				if cg.IACUCNo != "" {
					components.Badge("IACUC "+cg.IACUCNo, components.BadgeOptions{Tone: components.BadgeNeutral})
				} else {
					components.Badge("待补伦理批件", components.BadgeOptions{Tone: components.BadgeWarning})
				}
				if densityWarn != "" {
					components.Badge(densityWarn, components.BadgeOptions{Tone: components.BadgeDanger})
				}
				if cg.ExperimentRef != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(cg.ExperimentRef).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				}
			})
		})
	})

	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if w != nil && card.Clicked() {
		w.OpenVivariumPeek(cg)
	}
	if w != nil {
		kit.ContextMenu(card, func(m *kit.Menu) {
			if m.Item("右侧滑出快速检查 (SidePeek)").Chosen() {
				w.OpenVivariumPeek(cg)
			}
			if m.Item("完整弹窗编辑档案…").Chosen() {
				w.OpenEditVivariumDialog(cg)
			}
			if m.Item("标记为实验中").Chosen() {
				if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
					w.VivariumCages[idx].Status = "in_study"
					_ = w.saveVivarium()
				}
			}
			m.Separator()
			if m.Item("删除笼卡").Chosen() {
				w.deleteVivariumCage(cg.ID)
			}
		})
	}
}

func renderVivariumTableView(w *Workspace, tok theme.Tokens, filtered []VivariumCage) {
	now := time.Now()
	cols := []ui.TableColumn{
		{ID: "code", Title: "笼号", Width: 88},
		{ID: "strain", Title: "物种与品系", MinWidth: 160},
		{ID: "geno", Title: "基因型", Width: 140},
		{ID: "census", Title: "存栏", Width: 92, Align: style.End},
		{ID: "age", Title: "周龄", Width: 84, Align: style.End},
		{ID: "weight", Title: "体重 (可拖)", Width: 114, Align: style.End},
		{ID: "loc", Title: "设施/位置", Width: 140},
		{ID: "iacuc", Title: "伦理批件", Width: 128},
		{ID: "status", Title: "状态 (点切)", Width: 112},
	}
	components.Table(nil, cols, func() {
		for _, cg := range filtered {
			cg := cg
			spec, _ := labsticker.LookupAnimal(cg.Species)
			components.TableRow(cg.ID, cg.CageCode+" "+cg.Strain, false, func(col int) {
				switch col {
				case 0:
					btn := ui.ButtonBase().Key("viv-row-"+cg.ID).Label("查看笼卡 "+cg.CageCode).
						Style(style.Width(style.Fill), style.Justify(style.Start)).OnClick(func() {
						w.OpenVivariumPeek(cg)
					})
					btn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
					})
				case 1:
					lbl := cg.Strain
					if spec.Title != "" {
						lbl = spec.Title + " · " + cg.Strain
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(lbl).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				case 2:
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(firstNonEmptyStr(cg.Genotype, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				case 3:
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d♂/%d♀", cg.MaleCount, cg.FemaleCount).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true))
				case 4:
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(VivariumAgeLabel(cg.DOB, now)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
				case 5:
					if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
						sc := kit.ScrubNumber("viv-tbl-wt-"+cg.ID, tok, &w.VivariumCages[idx].WeightG, kit.ScrubOptions{
							Unit: "g", Min: 0.1, Max: 25000, Step: 0.2, Decimals: 1, Width: 96,
						})
						if sc.Committed {
							_ = w.saveVivarium()
						}
					}
				case 6:
					loc := firstNonEmptyStr(strings.TrimSpace(cg.Room+" "+cg.RackPos), vivariumGradeLabel(cg.FacilityGrade))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				case 7:
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(firstNonEmptyStr(cg.IACUCNo, "—")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				case 8:
					txt, tone := vivariumStatusInfo(cg.Status)
					stBtn := ui.ButtonBase().Key("viv-tbl-st-" + cg.ID).Label("切换状态 " + txt)
					stBtn.Children(func() {
						components.Badge(txt, components.BadgeOptions{Tone: tone})
					})
					// TODO(mygo 1.0): this handler changes w.VivariumCages[idx].Status, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					stBtn.OnClick(func() {
						if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
							w.VivariumCages[idx].Status = vivariumNextStatus(w.VivariumCages[idx].Status)
							_ = w.saveVivarium()
						}
					})
				}
			})
		}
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
	statusTxt, statusTone := vivariumStatusInfo(cg.Status)
	welfare := VivariumWelfareReport(*cg)
	densityWarn := welfare.DensityWarning

	mobileLayout := isMobileToolsLayout()
	kit.SidePeek("vivarium-sidepeek", tok, &w.VivariumPeekOpen, kit.SidePeekOptions{
		Title:    fmt.Sprintf("%s · %s", cg.CageCode, cg.Strain),
		Subtitle: fmt.Sprintf("%s · %s · %s", spec.Title, vivariumGradeLabel(cg.FacilityGrade), firstNonEmptyStr(cg.Room, "未分配房间")),
		Icon:     lucide.PawPrint(),
		HeaderActions: func() {
			kit.Badge(statusTxt, components.BadgeOptions{Tone: statusTone})
			editLbl := "完整弹窗编辑"
			if mobileLayout {
				editLbl = "编辑"
			}
			if components.Button(editLbl, components.ButtonSecondary).Shrink(0).Clicked() {
				snap := *cg
				w.VivariumPeekOpen = false
				w.OpenEditVivariumDialog(snap)
			}
		},
		Footer: func() {
			ui.Box().Key("viv-peek-del-" + cg.ID).Children(func() {
				h := components.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", components.HoldToConfirmOptions{
					ConfirmedLabel: "已删除",
					Duration:       800 * time.Millisecond,
					Tone:           components.HoldDanger,
				})
				if h.Changed() {
					w.vivariumHoldDelReady = false
					w.deleteVivariumCage(cg.ID)
				}
			})
			ui.Spacer()
			if components.Button("关闭", components.ButtonSecondary).Clicked() {
				w.VivariumPeekOpen = false
			}
			if components.Button("保存更新", components.ButtonPrimary).Clicked() {
				cg.UpdatedAt = time.Now().Format("2006-01-02 15:04")
				_ = w.saveVivarium()
				if w.Callbacks.OnToast != nil {
					w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("笼卡 %s 已保存", cg.CageCode)})
				}
			}
		},
	}, func() {
		// Species sticker + IACUC & Density summary
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			labsticker.RenderAnimalSticker(cg.Species, 46)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("IACUC：%s · 基因型：%s", firstNonEmptyStr(cg.IACUCNo, "待补"), firstNonEmptyStr(cg.Genotype, "WT")).
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("位置：%s %s · 周龄：%s · 标号：%s",
					firstNonEmptyStr(cg.Room, "—"), cg.RackPos, VivariumAgeLabel(cg.DOB, time.Now()), firstNonEmptyStr(cg.AnimalIDs, "—")).
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			})
		})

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
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("实时存栏与称重微调（左右拖拽数值 · 松手自动存盘）").
			Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
		maleF := float64(cg.MaleCount)
		femaleF := float64(cg.FemaleCount)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			if sc := kit.ScrubNumber("peek-male-"+cg.ID, tok, &maleF, kit.ScrubOptions{
				Label: "雄性 ♂", Unit: "只", Min: 0, Max: 99, Step: 1, Decimals: 0, Width: 138,
			}); sc.Changed || sc.Committed {
				cg.MaleCount = max(0, int(maleF+0.5))
				if sc.Committed {
					_ = w.saveVivarium()
				}
			}
			if sc := kit.ScrubNumber("peek-female-"+cg.ID, tok, &femaleF, kit.ScrubOptions{
				Label: "雌性 ♀", Unit: "只", Min: 0, Max: 99, Step: 1, Decimals: 0, Width: 138,
			}); sc.Changed || sc.Committed {
				cg.FemaleCount = max(0, int(femaleF+0.5))
				if sc.Committed {
					_ = w.saveVivarium()
				}
			}
			if sc := kit.ScrubNumber("peek-wt-"+cg.ID, tok, &cg.WeightG, kit.ScrubOptions{
				Label: "均重", Unit: "g", Min: 0.1, Max: 25000, Step: 0.2, Decimals: 1, Width: 150,
			}); sc.Committed {
				_ = w.saveVivarium()
			}
		})

		// Quick actions: log weight today + cycle status
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			if components.Button("+ 记录今日称重", components.ButtonSecondary).Clicked() && cg.WeightG > 0 {
				cg.WeightHistory = append(cg.WeightHistory, WeightEntry{
					Date:    time.Now().Format("2006-01-02"),
					WeightG: cg.WeightG,
				})
				_ = w.saveVivarium()
				if w.Callbacks.OnToast != nil {
					w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已记录 %s 今日称重 %.1f g", cg.CageCode, cg.WeightG)})
				}
			}
			if components.Button("切换状态 ("+statusTxt+")", components.ButtonGhost).Clicked() {
				cg.Status = vivariumNextStatus(cg.Status)
				_ = w.saveVivarium()
			}
			if cg.TotalAnimals() >= 2 {
				splitM, splitF := 0, 0
				if cg.MaleCount > 1 {
					splitM = 1
				} else if cg.FemaleCount > 1 {
					splitF = 1
				} else if cg.MaleCount == 1 && cg.FemaleCount == 1 {
					splitF = 1
				}
				if splitM+splitF > 0 && components.Button(fmt.Sprintf("分笼拆出 %d 只", splitM+splitF), components.ButtonSecondary).Clicked() {
					_, _ = w.SplitVivariumCage(cg.ID, splitM, splitF)
				}
			}
		})

		// Scheduled Vivarium Milestones (Harvest / Weigh / Dosing -> synced directly to Calendar)
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.CalendarClock()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("实验与收样节点（同步至日历）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if cg.ArrivedOn != "" {
					kit.Badge("入栏 "+cg.ArrivedOn, components.BadgeOptions{Tone: components.BadgeNeutral})
				}
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("peek-ms-"+ms.ID).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					chkIco := lucide.Circle()
					chkCol := tok.TextMuted
					if ms.Done {
						chkIco = lucide.CircleCheck()
						chkCol = tok.Success
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					chkBtn := ui.ButtonBase().Label("完成节点 " + lbl).Style(style.Padding(float32(tok.Spacing4) * 0.5))
					chkBtn.Children(func() {
						// TODO(mygo 1.0): .TextColor(chkCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(chkIco).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(chkCol))
					})
					chkBtn.OnClick(func() {
						_, _ = w.ToggleVivariumMilestoneDone(cg.ID, ms.ID)
					})
					kit.Badge(kindLbl, components.BadgeOptions{Tone: tone})
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(ms.DateYMD).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if mobileLayout {
				t := c.Theme()
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						if components.Button(msKinds[w.vivariumMsKindIdx].label, components.ButtonGhost).Shrink(0).Clicked() {
							w.vivariumMsKindIdx = (w.vivariumMsKindIdx + 1) % len(msKinds)
						}
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							components.TextBox(&w.vivariumMsDateDraft, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
						})
					})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							components.TextBox(&w.vivariumMsTitleDraft, components.TextBoxOptions{}).Placeholder("如 处死取瘤/血清…").FillWidth()
						})
						if components.Button("+ 加节点", components.ButtonSecondary).Shrink(0).Clicked() {
							chosen := msKinds[w.vivariumMsKindIdx]
							title := strings.TrimSpace(w.vivariumMsTitleDraft)
							if title == "" {
								title = chosen.label
							}
							cg.Milestones = append(cg.Milestones, vivarium.Milestone{
								ID:      fmt.Sprintf("ms-%d", time.Now().UnixNano()),
								Kind:    chosen.kind,
								DateYMD: strings.TrimSpace(w.vivariumMsDateDraft),
								Title:   title,
							})
							w.vivariumMsTitleDraft = ""
							_ = w.saveVivarium()
							if w.Callbacks.OnToast != nil {
								w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已添加 %s（%s）并同步日历", title, strings.TrimSpace(w.vivariumMsDateDraft))})
							}
						}
					})
				})
			} else {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					if components.Button(msKinds[w.vivariumMsKindIdx].label, components.ButtonGhost).Clicked() {
						w.vivariumMsKindIdx = (w.vivariumMsKindIdx + 1) % len(msKinds)
					}
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.3)).Children(func() {
						components.TextBox(&w.vivariumMsDateDraft, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
					})
					// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
						components.TextBox(&w.vivariumMsTitleDraft, components.TextBoxOptions{}).Placeholder("如 处死取瘤/血清…")
					})
					if components.Button("+ 加节点", components.ButtonSecondary).Clicked() {
						chosen := msKinds[w.vivariumMsKindIdx]
						title := strings.TrimSpace(w.vivariumMsTitleDraft)
						if title == "" {
							title = chosen.label
						}
						cg.Milestones = append(cg.Milestones, vivarium.Milestone{
							ID:      fmt.Sprintf("ms-%d", time.Now().UnixNano()),
							Kind:    chosen.kind,
							DateYMD: strings.TrimSpace(w.vivariumMsDateDraft),
							Title:   title,
						})
						w.vivariumMsTitleDraft = ""
						_ = w.saveVivarium()
						if w.Callbacks.OnToast != nil {
							w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已添加 %s（%s）并同步日历", title, strings.TrimSpace(w.vivariumMsDateDraft))})
						}
					}
				})
			}
		})

		// Weight history trace
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cg.WeightHistory) > 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(4)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("近期体征称重记录（共 %d 条）", len(cg.WeightHistory)).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				start := max(0, len(cg.WeightHistory)-4)
				for i := len(cg.WeightHistory) - 1; i >= start; i-- {
					we := cg.WeightHistory[i]
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

		// Inline experiment & welfare notes
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("关联实验课题").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			components.TextBox(&cg.ExperimentRef, components.TextBoxOptions{}).Placeholder("关联 .asterml 实验或实验分组")
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("动物福利与健康观察（精神/被毛/人道终点）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			components.TextBox(&cg.HealthNotes, components.TextBoxOptions{Multiline: true}).Placeholder("每日观察记录…")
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

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("动物房 · 实时合规概览").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Spacer()
			components.Badge(fmt.Sprintf("%d 笼 / %d 只", totalCages, totalAnimals), components.BadgeOptions{Tone: components.BadgeAccent})
		})
		if alertCages > 0 {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger,
				fmt.Sprintf("%d 笼超出 GB 14925 推荐密度，请核查分笼。", alertCages), "", nil)
		}
		if activeCage != nil {
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				labsticker.RenderAnimalSticker(activeCage.Species, 28)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%s · %s", activeCage.CageCode, activeCage.Strain).
						Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("IACUC %s · %.1f g", firstNonEmptyStr(activeCage.IACUCNo, "待补"), activeCage.WeightG).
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

func renderVivariumDialog(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !w.VivariumDialogOpen {
		ui.Box().Key("vivarium-dlg").Children(func() {
			components.Dialog(&w.VivariumDialogOpen, components.DialogOptions{Label: "实验动物笼卡"}, nil)
		})
		return
	}
	open := w.VivariumDialogOpen
	t := c.Theme()
	title := "新建动物笼卡"
	if w.vivariumEditingID != "" {
		title = "编辑笼卡 · " + firstNonEmptyStr(w.vivariumDraft.CageCode, w.vivariumDraft.Strain)
	}

	ui.Box().Key("vivarium-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: title}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 16.5).MaxHeight(float32(tok.Spacing48) * 15.5).Padding(0).Gap(0).Clip()
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				// Top dialog header
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.PawPrint()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					if warn := VivariumDensityWarning(VivariumCage{
						Species:     w.vivariumDraft.Species,
						MaleCount:   int(w.vivariumMaleF + 0.5),
						FemaleCount: int(w.vivariumFemaleF + 0.5),
						Status:      w.vivariumDraft.Status,
					}); warn != "" {
						components.Badge("GB 14925 "+warn, components.BadgeOptions{Tone: components.BadgeWarning})
					}
					if components.IconButton(lucide.X(), "关闭", components.IconButtonPlain).Clicked() {
						open = false
					}
				})
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

				ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
						if w.vivariumDialogErr != "" {
							kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, w.vivariumDialogErr, "", nil)
						}

						// 1. Visual 8-species selector
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("实验动物物种载体").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
								for _, sp := range labsticker.AllAnimals() {
									sp := sp
									sel := w.vivariumDraft.Species == sp.ID
									// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									tile := ui.ButtonBase().Key("viv-sp-"+string(sp.ID)).
										Label(sp.Title).
										Style(style.Width(float32(tok.Spacing48)*3.7), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle))
									if sel {
										// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
										// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
										tile.Background(tok.AccentSoftBg).Border(1.5, tok.Accent)
									}
									theme.ApplyTactilePress(tile)
									tile.Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											labsticker.RenderAnimalSticker(sp.ID, 30)
											ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(sp.CommonStrains).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
											})
										})
									})
									// TODO(mygo 1.0): this handler changes w.vivariumDraft.Species, w.vivariumDraft.FacilityGrade, w.vivariumDraft.Strain, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
									tile.OnClick(func() {
										w.vivariumDraft.Species = sp.ID
										if strings.TrimSpace(w.vivariumDraft.FacilityGrade) == "" || w.vivariumEditingID == "" {
											w.vivariumDraft.FacilityGrade = sp.DefaultGrade
										}
										if w.vivariumEditingID == "" {
											w.vivariumDraft.Strain = strings.Split(sp.CommonStrains, " · ")[0]
										}
									})
								}
							})
						})

						// 2. Identification, Strain, Genotype & Census
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row1 := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.0), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("笼号 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.CageCode, components.TextBoxOptions{}).Placeholder("如 C-01 / IVC-A2")
							})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("品系 / 背景 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.Strain, components.TextBoxOptions{}).Placeholder("C57BL/6J / SD 大鼠 / 新西兰白兔")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("基因型").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.Genotype, components.TextBoxOptions{}).Placeholder("WT / Het / KO")
							})
						})
						_ = row1

						// 3. Sex census & body weight with NumberInput + weight log append
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.1), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("雄性 ♂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(&w.vivariumMaleF, 0, 100, 1, components.NumberInputOptions{LeadingText: "♂"}).Label("雄性数量")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.1), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("雌性 ♀").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(&w.vivariumFemaleF, 0, 100, 1, components.NumberInputOptions{LeadingText: "♀"}).Label("雌性数量")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("当前均重 (g)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.NumberInput(&w.vivariumWeightF, 0, 25000, 0.5, components.NumberInputOptions{LeadingText: "g"}).Label("体重")
							})
							if components.Button("+ 记录今日称重", components.ButtonSecondary).Clicked() {
								today := time.Now().Format("2006-01-02")
								w.vivariumDraft.WeightHistory = append(w.vivariumDraft.WeightHistory, WeightEntry{
									Date:    today,
									WeightG: w.vivariumWeightF,
								})
							}
						})

						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(w.vivariumDraft.WeightHistory) > 0 {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("体重曲线记录：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								start := max(0, len(w.vivariumDraft.WeightHistory)-4)
								for _, we := range w.vivariumDraft.WeightHistory[start:] {
									components.Badge(fmt.Sprintf("%s: %.1fg", we.Date, we.WeightG), components.BadgeOptions{Tone: components.BadgeNeutral})
								}
							})
						}

						// 4. Housing location, DOB (live age), IACUC & status
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("出生日期 (DOB)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.DOB, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if age := VivariumAgeLabel(w.vivariumDraft.DOB, time.Now()); age != "—" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("当前："+age).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
								}
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.3), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("设施等级").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								sel := components.Select(&w.vivariumDraft.FacilityGrade)
								sel.Trigger.FillWidth().Children(func() {
									components.Text(vivariumGradeLabel(w.vivariumDraft.FacilityGrade)).SingleLine()
								})
								sel.Popup(func(ui.Element) {
									for _, g := range []string{"SPF", "conventional", "isolator", "aquatic"} {
										g := g
										sel.Item(g).Children(func() {
											components.Text(vivariumGradeLabel(g)).SingleLine()
										})
									}
								})
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.8), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("房间号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.Room, components.TextBoxOptions{}).Placeholder("SPF-01 房")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.6), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("笼架坐标").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.RackPos, components.TextBoxOptions{}).Placeholder("R2-B4")
							})
						})

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.8), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("伦理批件号 (IACUC)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.IACUCNo, components.TextBoxOptions{}).Placeholder("如 IACUC-2026-0412")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*3.4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("个体标记方式与编号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.AnimalIDs, components.TextBoxOptions{}).Placeholder("剪耳/耳标 #01–#04")
							})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("动物状态").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								stSel := components.Select(&w.vivariumDraft.Status)
								stSel.Trigger.FillWidth().Children(func() {
									lbl, _ := vivariumStatusInfo(w.vivariumDraft.Status)
									components.Text(lbl).SingleLine()
								})
								stSel.Popup(func(ui.Element) {
									for _, sCode := range []string{"quarantine", "active", "in_study", "breeding", "archived"} {
										sCode := sCode
										lbl, _ := vivariumStatusInfo(sCode)
										stSel.Item(sCode).Children(func() {
											components.Text(lbl).SingleLine()
										})
									}
								})
							})
						})

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("供应商 / 合格证号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.Vendor, components.TextBoxOptions{}).Placeholder("如 维通利华 / SCXK(京)2021-0006")
							})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("关联实验课题").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.ExperimentRef, components.TextBoxOptions{}).Placeholder("如 HAMA 水凝胶创面愈合实验")
							})
						})

						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.0), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("购入入栏日 (ArrivedOn)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.ArrivedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
							})
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(float32(tok.Spacing48)*2.6), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("检疫适应期 (天)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								qF := float64(w.vivariumDraft.QuarantineDays)
								if sc := kit.ScrubNumber("viv-dlg-qdays", tok, &qF, kit.ScrubOptions{
									Unit: "天", Min: 0, Max: 30, Step: 1, Decimals: 0,
								}); sc.Changed || sc.Committed {
									w.vivariumDraft.QuarantineDays = max(0, int(qF+0.5))
								}
							})
							// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.0), style.Gap(4)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("伦理批件到期日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								components.TextBox(&w.vivariumDraft.IACUCExpiresOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
							})
						})

						ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("动物福利与健康观察（精神/被毛/体重异常/人道终点）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							components.TextBox(&w.vivariumDraft.HealthNotes, components.TextBoxOptions{Multiline: true}).
								Placeholder("记录采食饮水、手术恢复、肿瘤负荷或丰容环境观察…")
						})
					})
				})

				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.vivariumEditingID != "" {
						ui.Box().Key("viv-del-" + w.vivariumEditingID).Children(func() {
							h := components.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", components.HoldToConfirmOptions{
								ConfirmedLabel: "已删除",
								Duration:       900 * time.Millisecond,
								Tone:           components.HoldDanger,
							})
							if h.Changed() {
								w.deleteVivariumCage(w.vivariumEditingID)
								open = false
							}
						})
					}
					ui.Spacer()
					if components.Button("取消", components.ButtonGhost).Clicked() {
						open = false
					}
					if components.Button("保存笼卡", components.ButtonPrimary).Clicked() {
						if w.SaveVivariumDraft() {
							open = false
						}
					}
				})
			})
		})
	})
	w.VivariumDialogOpen = open
}

func renderMobileVivariumCageRow(w *Workspace, tok theme.Tokens, cg VivariumCage, now time.Time) {
	c := ui.Current()
	t := c.Theme()
	spec, hasSpec := labsticker.LookupAnimal(cg.Species)
	unit := "只"
	if hasSpec && spec.DefaultUnit != "" {
		unit = spec.DefaultUnit
	}
	statusTxt, statusTone := vivariumStatusInfo(cg.Status)
	densityWarn := VivariumDensityWarning(cg)
	ageLabel := VivariumAgeLabel(cg.DOB, now)

	// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
			labsticker.RenderAnimalSticker(cg.Species, 36)
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(cg.Strain).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					components.Badge(statusTxt, components.BadgeOptions{Tone: statusTone})
				})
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
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if densityWarn != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("⚠ "+densityWarn).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.ChevronRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
		})
	})
	if w != nil {
		kit.ContextMenu(row, func(m *kit.Menu) {
			if m.Item("查看笼卡详情").Chosen() {
				w.OpenVivariumPeek(cg)
			}
			if m.Item("编辑笼卡").Chosen() {
				w.OpenEditVivariumDialog(cg)
			}
			if m.Item("标记为实验中").Chosen() {
				if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
					w.VivariumCages[idx].Status = "in_study"
					_ = w.saveVivarium()
				}
			}
			m.Separator()
			if m.Item("删除笼卡").Chosen() {
				w.deleteVivariumCage(cg.ID)
			}
		})
	}
}

func renderMobileVivariumLedgerList(w *Workspace, tok theme.Tokens, filtered []VivariumCage) {
	c := ui.Current()
	t := c.Theme()
	now := time.Now()
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
		for i, cg := range filtered {
			cg := cg
			if i > 0 {
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			}
			spec, _ := labsticker.LookupAnimal(cg.Species)
			statusTxt, statusTone := vivariumStatusInfo(cg.Status)
			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("mb-viv-tbl-"+cg.ID).Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				infoBtn := ui.ButtonBase().Key("mb-viv-tbl-open-"+cg.ID).
					Label("查看笼卡 "+cg.CageCode).
					Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).
					OnClick(func() {
						mygo.Haptics.Selection()
						w.OpenVivariumPeek(cg)
					})
				infoBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(cg.CageCode).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
							lbl := cg.Strain
							if spec.Title != "" {
								lbl = spec.Title + " · " + cg.Strain
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						})
						sub := fmt.Sprintf("%d♂/%d♀ · %s", cg.MaleCount, cg.FemaleCount, VivariumAgeLabel(cg.DOB, now))
						if cg.WeightG > 0 {
							sub += fmt.Sprintf(" · %.1fg", cg.WeightG)
						}
						if cg.IACUCNo != "" {
							sub += " · " + cg.IACUCNo
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
				})
				stBtn := ui.ButtonBase().Key("mb-viv-tbl-st-" + cg.ID).Label("切换状态 " + statusTxt).Style(style.NoShrink(true))
				stBtn.Children(func() {
					components.Badge(statusTxt, components.BadgeOptions{Tone: statusTone})
				})
				// TODO(mygo 1.0): this handler changes w.VivariumCages[idx].Status, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				stBtn.OnClick(func() {
					if idx := w.findVivariumCageIdx(cg.ID); idx >= 0 {
						w.VivariumCages[idx].Status = vivariumNextStatus(w.VivariumCages[idx].Status)
						_ = w.saveVivarium()
					}
				})
			})
		}
	})
}

func (w *Workspace) renderMobileVivariumPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("mb-viv-dlg-root").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if components.Button(c.Key("mb-viv-dlg-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
				w.VivariumDialogOpen = false
				w.vivariumDialogErr = ""
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if components.Button(c.Key("mb-viv-dlg-save"), "保存笼卡", components.ButtonPrimary).Shrink(0).Clicked() {
				if w.SaveVivariumDraft() {
					w.VivariumDialogOpen = false
				}
			}
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		ui.ScrollView().Key("mb-viv-dlg-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				if w.vivariumDialogErr != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, w.vivariumDialogErr, "", nil)
				}
				if warn := VivariumDensityWarning(VivariumCage{
					Species:     w.vivariumDraft.Species,
					MaleCount:   int(w.vivariumMaleF + 0.5),
					FemaleCount: int(w.vivariumFemaleF + 0.5),
					Status:      w.vivariumDraft.Status,
				}); warn != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "GB 14925 "+warn, "", nil)
				}

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("实验动物物种").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					animals := labsticker.AllAnimals()
					const cols = 2
					for i := 0; i < len(animals); i += cols {
						end := min(i+cols, len(animals))
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							for _, sp := range animals[i:end] {
								sp := sp
								sel := w.vivariumDraft.Species == sp.ID
								bg, bd := tok.Surface, tok.Border
								if sel {
									bg, bd = tok.AccentSoftBg, tok.Accent
								}
								// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								tile := ui.ButtonBase().Key("mb-viv-sp-"+string(sp.ID)).
									Label(sp.Title).
									Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd))
								theme.ApplyTactilePress(tile)
								tile.Children(func() {
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
										labsticker.RenderAnimalSticker(sp.ID, 28)
										ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(sp.CommonStrains).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										})
									})
								})
								// TODO(mygo 1.0): this handler changes w.vivariumDraft.Species, w.vivariumDraft.FacilityGrade, w.vivariumDraft.Strain, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								tile.OnClick(func() {
									w.vivariumDraft.Species = sp.ID
									if strings.TrimSpace(w.vivariumDraft.FacilityGrade) == "" || w.vivariumEditingID == "" {
										w.vivariumDraft.FacilityGrade = sp.DefaultGrade
									}
									if w.vivariumEditingID == "" {
										w.vivariumDraft.Strain = strings.Split(sp.CommonStrains, " · ")[0]
									}
								})
							}
						})
					}
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("笼号 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.CageCode, components.TextBoxOptions{}).Placeholder("如 C-01").FillWidth()
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("基因型").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.Genotype, components.TextBoxOptions{}).Placeholder("WT / KO").FillWidth()
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("品系 / 背景 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.TextBox(&w.vivariumDraft.Strain, components.TextBoxOptions{}).Placeholder("C57BL/6J / SD 大鼠").FillWidth()
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("雄性 ♂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.NumberInput(&w.vivariumMaleF, 0, 100, 1, components.NumberInputOptions{LeadingText: "♂"}).Label("雄性数量")
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("雌性 ♀").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.NumberInput(&w.vivariumFemaleF, 0, 100, 1, components.NumberInputOptions{LeadingText: "♀"}).Label("雌性数量")
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("当前均重 (g)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.NumberInput(&w.vivariumWeightF, 0, 25000, 0.5, components.NumberInputOptions{LeadingText: "g"}).Label("体重")
					})
					if components.Button("+ 记录今日称重", components.ButtonSecondary).Shrink(0).Clicked() {
						today := time.Now().Format("2006-01-02")
						w.vivariumDraft.WeightHistory = append(w.vivariumDraft.WeightHistory, WeightEntry{
							Date:    today,
							WeightG: w.vivariumWeightF,
						})
					}
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("出生日期 (DOB)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.DOB, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("设施等级").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						sel := components.Select(&w.vivariumDraft.FacilityGrade)
						sel.Trigger.FillWidth().Children(func() {
							components.Text(vivariumGradeLabel(w.vivariumDraft.FacilityGrade)).SingleLine().Ellipsis("…")
						})
						sel.Popup(func(ui.Element) {
							for _, g := range []string{"SPF", "conventional", "isolator", "aquatic"} {
								g := g
								sel.Item(g).Children(func() {
									components.Text(vivariumGradeLabel(g)).SingleLine()
								})
							}
						})
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("房间号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.Room, components.TextBoxOptions{}).Placeholder("SPF-01 房").FillWidth()
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("笼架坐标").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.RackPos, components.TextBoxOptions{}).Placeholder("R2-B4").FillWidth()
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("伦理批件 (IACUC)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.IACUCNo, components.TextBoxOptions{}).Placeholder("IACUC-2026-0412").FillWidth()
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("动物状态").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						stSel := components.Select(&w.vivariumDraft.Status)
						stSel.Trigger.FillWidth().Children(func() {
							lbl, _ := vivariumStatusInfo(w.vivariumDraft.Status)
							components.Text(lbl).SingleLine().Ellipsis("…")
						})
						stSel.Popup(func(ui.Element) {
							for _, sCode := range []string{"quarantine", "active", "in_study", "breeding", "archived"} {
								sCode := sCode
								lbl, _ := vivariumStatusInfo(sCode)
								stSel.Item(sCode).Children(func() {
									components.Text(lbl).SingleLine()
								})
							}
						})
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("个体标记与关联实验").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.TextBox(&w.vivariumDraft.AnimalIDs, components.TextBoxOptions{}).Placeholder("剪耳/耳标 #01–#04").FillWidth()
					components.TextBox(&w.vivariumDraft.ExperimentRef, components.TextBoxOptions{}).Placeholder("关联实验课题").FillWidth()
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("入栏日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.ArrivedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("批件到期日").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.vivariumDraft.IACUCExpiresOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("动物福利与健康观察").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.TextBox(&w.vivariumDraft.HealthNotes, components.TextBoxOptions{Multiline: true}).
						Placeholder("采食饮水、手术恢复或人道终点观察…").FillWidth()
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.vivariumEditingID != "" {
					ui.Box().Key("mb-viv-del-" + w.vivariumEditingID).Children(func() {
						h := components.HoldToConfirm(&w.vivariumHoldDelReady, "长按删除笼卡", components.HoldToConfirmOptions{
							ConfirmedLabel: "已删除",
							Duration:       900 * time.Millisecond,
							Tone:           components.HoldDanger,
						})
						if h.Changed() {
							w.deleteVivariumCage(w.vivariumEditingID)
							w.VivariumDialogOpen = false
						}
					})
				}
			})
		})
	})
}
