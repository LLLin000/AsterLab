package vivarium

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"asterlab-mygo-prototype/internal/schedule"
)

// MilestoneKind identifies animal colony experiment/welfare calendar milestones.
type MilestoneKind string

const (
	MilestoneDosing  MilestoneKind = "dosing"
	MilestoneWeigh   MilestoneKind = "weigh"
	MilestoneHarvest MilestoneKind = "harvest"
	MilestoneWean    MilestoneKind = "wean"
	MilestoneCheck   MilestoneKind = "check"
)

// Milestone records one scheduled operation or sample-collection date bound to an animal cage.
type Milestone struct {
	ID      string        `json:"id"`
	Kind    MilestoneKind `json:"kind"`
	DateYMD string        `json:"dateYMD"`
	Title   string        `json:"title,omitempty"`
	Note    string        `json:"note,omitempty"`
	Done    bool          `json:"done,omitempty"`
	DoneAt  string        `json:"doneAt,omitempty"`
}

// WeightPoint records one dated average/individual body-weight check in grams.
type WeightPoint struct {
	Date    string  `json:"date"`
	WeightG float64 `json:"weightG"`
	Note    string  `json:"note,omitempty"`
}

// CageInput is a UI-free snapshot of an animal housing unit for compliance & schedule computation.
type CageInput struct {
	ID             string
	CageCode       string
	Species        string
	Strain         string
	Genotype       string
	Room           string
	RackPos        string
	DOB            string
	ArrivedOn      string
	QuarantineDays int
	IACUCNo        string
	IACUCExpiresOn string
	Status         string
	ExperimentRef  string
	MaleCount      int
	FemaleCount    int
	WeightG        float64
	WeightHistory  []WeightPoint
	Milestones     []Milestone
}

// WelfareReport summarizes GB 14925 stocking density and weight-loss humane endpoint alerts.
type WelfareReport struct {
	DensityWarning string
	WeightDropPct  float64
	WeightAlert    string
	HumaneEndpoint bool
}

// MilestoneKindLabel returns a concise Chinese label for a milestone type.
func MilestoneKindLabel(k MilestoneKind) string {
	switch k {
	case MilestoneDosing:
		return "造模/给药"
	case MilestoneWeigh:
		return "计划称重"
	case MilestoneHarvest:
		return "收样取材"
	case MilestoneWean:
		return "分笼断奶"
	case MilestoneCheck:
		return "福利巡检"
	default:
		return "实验节点"
	}
}

// TotalAnimals returns total headcount (male + female) clipped to non-negative ints.
func (c CageInput) TotalAnimals() int {
	m := c.MaleCount
	if m < 0 {
		m = 0
	}
	f := c.FemaleCount
	if f < 0 {
		f = 0
	}
	return m + f
}

// DensityLimitForSpecies returns reference single-cage headcount cap under GB 14925-2023.
func DensityLimitForSpecies(species string) int {
	switch species {
	case "mouse_white", "mouse_black", "mouse_nude":
		return 5
	case "rat":
		return 3
	case "rabbit", "beagle":
		return 1
	case "guinea_pig":
		return 2
	case "zebrafish":
		return 20
	default:
		return 5
	}
}

// DefaultGenotypeForSpecies returns the scientifically accurate default genotype for a
// newly registered animal model (never labeling athymic nude mice BALB/c-nu as WT).
func DefaultGenotypeForSpecies(species string) string {
	switch strings.TrimSpace(strings.ToLower(species)) {
	case "mouse_nude":
		return "Foxn1^nu/nu"
	case "mouse_black", "mouse_white", "rat", "rabbit", "guinea_pig", "beagle", "zebrafish":
		return "WT"
	default:
		return ""
	}
}

// AssessWelfare computes GB 14925 stocking density alerts plus body-weight decline
// humane-endpoint triggers (>=15% watch, >=20% humane endpoint review).
func AssessWelfare(c CageInput) WelfareReport {
	var rep WelfareReport
	if c.Status != "archived" {
		total := c.TotalAnimals()
		limit := DensityLimitForSpecies(c.Species)
		if total > limit {
			rep.DensityWarning = fmt.Sprintf("超密度 %d/限%d", total, limit)
		}
	}

	var peak float64
	for _, pt := range c.WeightHistory {
		if pt.WeightG > peak {
			peak = pt.WeightG
		}
	}
	cur := c.WeightG
	if cur <= 0 && len(c.WeightHistory) > 0 {
		cur = c.WeightHistory[len(c.WeightHistory)-1].WeightG
	}
	if peak > 0 && cur > 0 && cur < peak {
		drop := (peak - cur) / peak * 100.0
		rep.WeightDropPct = drop
		if drop >= 20.0 {
			rep.HumaneEndpoint = true
			rep.WeightAlert = fmt.Sprintf("体重较峰值 %.1f g 下降 %.1f%%（≥20%% 触发人道终点复核）", peak, drop)
		} else if drop >= 15.0 {
			rep.WeightAlert = fmt.Sprintf("体重较峰值 %.1f g 下降 %.1f%%（≥15%% 需加强福利监测）", peak, drop)
		}
	}
	return rep
}

// QuarantineEndDate computes arrivedOn + quarantineDays when both are valid.
func QuarantineEndDate(arrivedOn string, quarantineDays int) string {
	if quarantineDays <= 0 {
		return ""
	}
	arr, err := parseYMD(arrivedOn)
	if err != nil {
		return ""
	}
	return arr.AddDate(0, 0, quarantineDays).Format("2006-01-02")
}

// NextRackPosition computes a non-conflicting rack/slot coordinate derived from basePos,
// skipping parent's basePos and every coordinate in occupied (case-insensitive).
func NextRackPosition(basePos string, occupied []string) string {
	used := make(map[string]bool, len(occupied)+1)
	norm := func(v string) string { return strings.ToUpper(strings.TrimSpace(v)) }
	for _, pos := range occupied {
		if k := norm(pos); k != "" {
			used[k] = true
		}
	}
	base := strings.TrimSpace(basePos)
	if base != "" {
		used[norm(base)] = true
	}

	// Empty rack position: allocate A1, A2, ...
	if base == "" {
		for n := 1; ; n++ {
			cand := fmt.Sprintf("A%d", n)
			if !used[norm(cand)] {
				return cand
			}
		}
	}

	// Parse trailing integer suffix (e.g. "R2-B4" -> prefix="R2-B", num=4; "A1" -> prefix="A", num=1).
	end := len(base)
	start := end
	for start > 0 && base[start-1] >= '0' && base[start-1] <= '9' {
		start--
	}
	if start < end {
		prefix := base[:start]
		numStr := base[start:end]
		if n, err := strconv.Atoi(numStr); err == nil {
			width := len(numStr)
			for next := n + 1; ; next++ {
				var cand string
				if width > 1 && strings.HasPrefix(numStr, "0") {
					cand = fmt.Sprintf("%s%0*d", prefix, width, next)
				} else {
					cand = fmt.Sprintf("%s%d", prefix, next)
				}
				if !used[norm(cand)] {
					return cand
				}
			}
		}
	}

	// Generic suffix fallback: base-2, base-3, ...
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !used[norm(cand)] {
			return cand
		}
	}
}

// ComputeSplit splits splitMale/splitFemale animals from parent into a new child cage
// inheriting strain, genotype, DOB, arrival date, facility location, IACUC metadata,
// and upcoming incomplete milestones, while assigning a non-conflicting rack coordinate.
func ComputeSplit(parent CageInput, newCageCode string, splitMale, splitFemale int) (CageInput, CageInput, error) {
	return ComputeSplitWithOccupied(parent, newCageCode, splitMale, splitFemale, []string{parent.RackPos}, time.Now())
}

var lastVivSplitIDNano atomic.Int64

// nextVivariumSplitID generates a strictly monotonic `viv-<nano>` identifier so
// rapid consecutive splits within the same Windows clock tick never collide.
func nextVivariumSplitID(now time.Time) string {
	ns := now.UnixNano()
	if ns <= 0 {
		ns = time.Now().UnixNano()
	}
	for {
		prev := lastVivSplitIDNano.Load()
		next := ns
		if next <= prev {
			next = prev + 1
		}
		if lastVivSplitIDNano.CompareAndSwap(prev, next) {
			return fmt.Sprintf("viv-%d", next)
		}
	}
}

// ComputeSplitWithOccupied behaves like ComputeSplit while avoiding all coordinates in occupied
// and filtering upcoming milestones against now (when non-zero).
func ComputeSplitWithOccupied(parent CageInput, newCageCode string, splitMale, splitFemale int, occupied []string, now time.Time) (CageInput, CageInput, error) {
	if splitMale < 0 || splitFemale < 0 || splitMale+splitFemale <= 0 {
		return CageInput{}, CageInput{}, fmt.Errorf("分笼数量须大于 0")
	}
	if splitMale > parent.MaleCount || splitFemale > parent.FemaleCount {
		return CageInput{}, CageInput{}, fmt.Errorf("分笼数量超出当前笼存栏 (%d♂/%d♀)", parent.MaleCount, parent.FemaleCount)
	}
	remainingTotal := (parent.MaleCount - splitMale) + (parent.FemaleCount - splitFemale)
	if remainingTotal <= 0 {
		return CageInput{}, CageInput{}, fmt.Errorf("原笼须至少保留 1 只实验动物")
	}
	code := strings.TrimSpace(newCageCode)
	if code == "" {
		code = strings.TrimSpace(parent.CageCode) + "-S"
	}

	updParent := parent
	updParent.MaleCount -= splitMale
	updParent.FemaleCount -= splitFemale

	child := parent
	child.ID = nextVivariumSplitID(now)
	child.CageCode = code
	child.MaleCount = splitMale
	child.FemaleCount = splitFemale
	child.Status = "active"
	allOccupied := make([]string, 0, len(occupied)+1)
	allOccupied = append(allOccupied, occupied...)
	allOccupied = append(allOccupied, parent.RackPos)
	child.RackPos = NextRackPosition(parent.RackPos, allOccupied)

	var todayDay time.Time
	hasNow := !now.IsZero()
	if hasNow {
		todayDay = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	}
	if len(parent.Milestones) > 0 {
		copied := make([]Milestone, 0, len(parent.Milestones))
		for _, ms := range parent.Milestones {
			if ms.Done {
				continue
			}
			if hasNow {
				if d, err := parseYMD(ms.DateYMD); err == nil && d.Before(todayDay) {
					continue
				}
			}
			msCopy := ms
			msCopy.ID = fmt.Sprintf("%s-s%d", ms.ID, len(copied)+1)
			msCopy.Done = false
			msCopy.DoneAt = ""
			copied = append(copied, msCopy)
		}
		if len(copied) > 0 {
			child.Milestones = copied
		} else {
			child.Milestones = nil
		}
	} else {
		child.Milestones = nil
	}
	if len(parent.WeightHistory) > 0 {
		child.WeightHistory = append([]WeightPoint(nil), parent.WeightHistory...)
	}
	return updParent, child, nil
}

// ProjectCalendarEvents converts animal cages into read-only schedule.Event items
// covering arrival, quarantine clearance, scheduled weigh/dosing/harvest milestones, and IACUC expiry.
func ProjectCalendarEvents(cages []CageInput, today time.Time) []schedule.Event {
	todayDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	out := make([]schedule.Event, 0, len(cages)*3)

	for _, cg := range cages {
		loc := strings.TrimSpace(strings.TrimSpace(cg.Room) + " " + strings.TrimSpace(cg.RackPos))
		subParts := []string{cg.Strain}
		if loc != "" {
			subParts = append(subParts, loc)
		}
		sub := strings.Join(subParts, " · ")

		if arr, err := parseYMD(cg.ArrivedOn); err == nil {
			out = append(out, schedule.Event{
				ID:          "viv-arr-" + cg.ID,
				Domain:      schedule.DomainVivarium,
				Kind:        schedule.KindAnimalArrival,
				DateYMD:     arr.Format("2006-01-02"),
				Title:       fmt.Sprintf("动物入栏 · %s", cg.CageCode),
				Subtitle:    sub,
				Severity:    schedule.SeveritySuccess,
				SourceID:    cg.ID,
				SourceType:  "cage",
				ActionLabel: "打开笼卡",
			})
		}
		if qEnd := QuarantineEndDate(cg.ArrivedOn, cg.QuarantineDays); qEnd != "" {
			qDate, _ := parseYMD(qEnd)
			done := !qDate.After(todayDay) && cg.Status != "quarantine"
			out = append(out, schedule.Event{
				ID:          "viv-quar-" + cg.ID,
				Domain:      schedule.DomainVivarium,
				Kind:        schedule.KindQuarantineEnd,
				DateYMD:     qEnd,
				Title:       fmt.Sprintf("检疫解封 · %s", cg.CageCode),
				Subtitle:    sub,
				Severity:    schedule.SeveritySuccess,
				SourceID:    cg.ID,
				SourceType:  "cage",
				Done:        done,
				ActionLabel: "核查笼卡",
			})
		}
		if iacucExp, err := parseYMD(cg.IACUCExpiresOn); err == nil {
			days := int(iacucExp.Sub(todayDay).Hours() / 24)
			sev := schedule.SeverityInfo
			if days <= 0 {
				sev = schedule.SeverityDanger
			} else if days <= 30 {
				sev = schedule.SeverityWarning
			}
			out = append(out, schedule.Event{
				ID:          "viv-iacuc-" + cg.ID,
				Domain:      schedule.DomainVivarium,
				Kind:        schedule.KindIACUCExpiry,
				DateYMD:     iacucExp.Format("2006-01-02"),
				Title:       fmt.Sprintf("伦理到期 · %s", cg.CageCode),
				Subtitle:    strings.TrimSpace(cg.IACUCNo + " · " + sub),
				Severity:    sev,
				SourceID:    cg.ID,
				SourceType:  "cage",
				ActionLabel: "续期复核",
			})
		}

		for _, ms := range cg.Milestones {
			d, err := parseYMD(ms.DateYMD)
			if err != nil {
				continue
			}
			kind := schedule.KindAnimalWeigh
			sev := schedule.SeverityInfo
			switch ms.Kind {
			case MilestoneHarvest:
				kind = schedule.KindAnimalHarvest
				sev = schedule.SeverityWarning
				if !ms.Done && !d.After(todayDay) {
					sev = schedule.SeverityDanger
				}
			case MilestoneDosing:
				kind = schedule.KindAnimalDosing
				sev = schedule.SeverityInfo
			case MilestoneWean, MilestoneCheck:
				kind = schedule.KindAnimalWeigh
				sev = schedule.SeverityInfo
			}
			title := strings.TrimSpace(ms.Title)
			if title == "" {
				title = MilestoneKindLabel(ms.Kind)
			}
			out = append(out, schedule.Event{
				ID:          "viv-ms-" + cg.ID + "-" + ms.ID,
				Domain:      schedule.DomainVivarium,
				Kind:        kind,
				DateYMD:     d.Format("2006-01-02"),
				Title:       fmt.Sprintf("%s · %s", title, cg.CageCode),
				Subtitle:    sub,
				Severity:    sev,
				SourceID:    cg.ID,
				SourceType:  "cage",
				MilestoneID: ms.ID,
				Done:        ms.Done,
				ActionLabel: "打开笼卡",
			})
		}
	}
	return out
}

// ParseYMD parses a strict YYYY-MM-DD date string (or ISO timestamp prefix with valid time).
func ParseYMD(raw string) (time.Time, error) {
	return parseYMD(raw)
}

// SpeciesMaxWeightG returns a conservative physiological upper bound in grams
// to catch gross decimal/typo entry errors during continuous weighing.
func SpeciesMaxWeightG(species string) float64 {
	switch strings.TrimSpace(species) {
	case "mouse_white", "mouse_black", "mouse_nude":
		return 100
	case "rat":
		return 1200
	case "guinea_pig":
		return 2000
	case "rabbit":
		return 8000
	case "beagle":
		return 25000
	case "zebrafish":
		return 10
	default:
		return 50000
	}
}

func parseYMD(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if len(s) > 10 && s[10] == 'T' {
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			if _, err2 := time.Parse("2006-01-02T15:04:05", s); err2 != nil {
				if _, err3 := time.Parse("2006-01-02T15:04", s); err3 != nil {
					return time.Time{}, fmt.Errorf("无效日期格式 %q（需要 YYYY-MM-DD）", raw)
				}
			}
		}
		s = s[:10]
	} else if len(s) != 10 {
		return time.Time{}, fmt.Errorf("无效日期格式 %q（需要 YYYY-MM-DD）", raw)
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("无效日期格式 %q（需要 YYYY-MM-DD）", raw)
	}
	return t, nil
}

// --- Sprint 2: GB 14925 Batch Planning, Schedule Templates, Delay Shift,
// Individual Weighing / Gavage Calculation, Attrition & Cryo Box Allocation ---

// BatchCagePlan summarizes a GB 14925-2023 compliant multi-cage auto-split plan.
type BatchCagePlan struct {
	DensityLimit int         `json:"densityLimit"`
	TotalCount   int         `json:"totalCount"`
	CageCount    int         `json:"cageCount"`
	Overcrowded  int         `json:"overcrowded"`
	Cages        []CageInput `json:"cages"`
}

// PlanGB14925BatchCages splits totalCount animals into sequential non-conflicting
// cages that never exceed the GB 14925-2023 density cap for template.Species.
// All template compliance/provenance fields (IACUC, DOB, strain, room, milestones)
// are inherited by every generated cage.
func PlanGB14925BatchCages(template CageInput, totalCount int, occupied []string) (BatchCagePlan, error) {
	return PlanGB14925BatchCagesWithCodes(template, totalCount, occupied, nil)
}

// PlanGB14925BatchCagesWithCodes works like PlanGB14925BatchCages while also skipping
// any cage code listed in occupiedCodes (case-insensitive).
func PlanGB14925BatchCagesWithCodes(template CageInput, totalCount int, occupiedRacks, occupiedCodes []string) (BatchCagePlan, error) {
	if totalCount <= 0 {
		return BatchCagePlan{}, fmt.Errorf("总只数须大于 0")
	}
	limit := DensityLimitForSpecies(template.Species)
	if limit <= 0 {
		limit = 5
	}
	cageCount := (totalCount + limit - 1) / limit

	// Track occupied rack positions and cage codes.
	usedRacks := make([]string, 0, len(occupiedRacks)+cageCount)
	usedRackSet := make(map[string]bool, len(occupiedRacks)+cageCount)
	for _, r := range occupiedRacks {
		norm := strings.ToUpper(strings.TrimSpace(r))
		if norm != "" && !usedRackSet[norm] {
			usedRackSet[norm] = true
			usedRacks = append(usedRacks, strings.TrimSpace(r))
		}
	}
	usedCodeSet := make(map[string]bool, len(occupiedCodes)+cageCount)
	for _, c := range occupiedCodes {
		if norm := strings.ToUpper(strings.TrimSpace(c)); norm != "" {
			usedCodeSet[norm] = true
		}
	}

	// Determine sex allocation preference from template.
	maleRem := totalCount
	femaleRem := 0
	tplTotal := template.TotalAnimals()
	if tplTotal > 0 {
		if template.MaleCount <= 0 && template.FemaleCount > 0 {
			maleRem = 0
			femaleRem = totalCount
		} else if template.MaleCount > 0 && template.FemaleCount > 0 {
			maleRem = (totalCount*template.MaleCount + tplTotal/2) / tplTotal
			if maleRem > totalCount {
				maleRem = totalCount
			}
			femaleRem = totalCount - maleRem
		}
	}

	codePrefix, codeStart, codeWidth := splitTrailingInt(strings.TrimSpace(template.CageCode))
	if strings.TrimSpace(template.CageCode) == "" {
		codePrefix, codeStart, codeWidth = "C-", 101, 3
	}
	nextCode := func() string {
		if codeWidth > 0 {
			for {
				var cand string
				if codeWidth > 1 {
					cand = fmt.Sprintf("%s%0*d", codePrefix, codeWidth, codeStart)
				} else {
					cand = fmt.Sprintf("%s%d", codePrefix, codeStart)
				}
				codeStart++
				if !usedCodeSet[strings.ToUpper(cand)] {
					usedCodeSet[strings.ToUpper(cand)] = true
					return cand
				}
			}
		}
		base := strings.TrimSpace(template.CageCode)
		for n := 1; ; n++ {
			cand := fmt.Sprintf("%s-%d", base, n)
			if !usedCodeSet[strings.ToUpper(cand)] {
				usedCodeSet[strings.ToUpper(cand)] = true
				return cand
			}
		}
	}

	baseRack := strings.TrimSpace(template.RackPos)
	nextRack := func(idx int) string {
		if idx == 0 && baseRack != "" && !usedRackSet[strings.ToUpper(baseRack)] {
			usedRackSet[strings.ToUpper(baseRack)] = true
			usedRacks = append(usedRacks, baseRack)
			return baseRack
		}
		cand := NextRackPosition(baseRack, usedRacks)
		usedRackSet[strings.ToUpper(cand)] = true
		usedRacks = append(usedRacks, cand)
		baseRack = cand
		return cand
	}

	cages := make([]CageInput, 0, cageCount)
	rem := totalCount
	nowNano := time.Now().UnixNano()
	for i := 0; i < cageCount; i++ {
		take := limit
		if rem < take {
			take = rem
		}
		rem -= take

		m := take
		if maleRem < m {
			m = maleRem
		}
		maleRem -= m
		f := take - m
		if f > femaleRem {
			f = femaleRem
		}
		femaleRem -= f
		if m+f < take {
			m += take - (m + f)
		}

		cg := template
		cg.ID = fmt.Sprintf("viv-%d-%03d", nowNano, i+1)
		cg.CageCode = nextCode()
		cg.RackPos = nextRack(i)
		cg.MaleCount = m
		cg.FemaleCount = f
		if cg.Status == "" {
			cg.Status = "active"
		}
		if len(template.WeightHistory) > 0 {
			cg.WeightHistory = append([]WeightPoint(nil), template.WeightHistory...)
		}
		if len(template.Milestones) > 0 {
			cg.Milestones = make([]Milestone, len(template.Milestones))
			for j, ms := range template.Milestones {
				msCopy := ms
				msCopy.ID = fmt.Sprintf("%s-b%d", ms.ID, i+1)
				cg.Milestones[j] = msCopy
			}
		}
		cages = append(cages, cg)
	}

	over := 0
	for _, cg := range cages {
		if cg.TotalAnimals() > limit {
			over++
		}
	}
	return BatchCagePlan{
		DensityLimit: limit,
		TotalCount:   totalCount,
		CageCount:    len(cages),
		Overcrowded:  over,
		Cages:        cages,
	}, nil
}

func splitTrailingInt(s string) (prefix string, num int, width int) {
	end := len(s)
	start := end
	for start > 0 && s[start-1] >= '0' && s[start-1] <= '9' {
		start--
	}
	if start == end {
		return s, 0, 0
	}
	n, err := strconv.Atoi(s[start:end])
	if err != nil {
		return s, 0, 0
	}
	return s[:start], n, end - start
}

// ScheduleMilestoneOffset defines one milestone relative to a template's D0 start date.
type ScheduleMilestoneOffset struct {
	DayOffset int           `json:"dayOffset"`
	Kind      MilestoneKind `json:"kind"`
	Title     string        `json:"title"`
	Note      string        `json:"note,omitempty"`
}

// ScheduleTemplate is a reusable in-vivo experiment milestone preset.
type ScheduleTemplate struct {
	ID      string                    `json:"id"`
	Name    string                    `json:"name"`
	Summary string                    `json:"summary"`
	Offsets []ScheduleMilestoneOffset `json:"offsets"`
}

// BuiltinScheduleTemplates returns the built-in editable in-vivo schedule presets.
func BuiltinScheduleTemplates() []ScheduleTemplate {
	return []ScheduleTemplate{
		{
			ID:      "7d-dosing",
			Name:    "7天给药造模",
			Summary: "D0造模 / D1-6给药 / D2·4·6称重 / D7取材",
			Offsets: []ScheduleMilestoneOffset{
				{DayOffset: 0, Kind: MilestoneDosing, Title: "D0 造模"},
				{DayOffset: 1, Kind: MilestoneDosing, Title: "D1 给药"},
				{DayOffset: 2, Kind: MilestoneDosing, Title: "D2 给药"},
				{DayOffset: 2, Kind: MilestoneWeigh, Title: "D2 称重"},
				{DayOffset: 3, Kind: MilestoneDosing, Title: "D3 给药"},
				{DayOffset: 4, Kind: MilestoneDosing, Title: "D4 给药"},
				{DayOffset: 4, Kind: MilestoneWeigh, Title: "D4 称重"},
				{DayOffset: 5, Kind: MilestoneDosing, Title: "D5 给药"},
				{DayOffset: 6, Kind: MilestoneDosing, Title: "D6 给药"},
				{DayOffset: 6, Kind: MilestoneWeigh, Title: "D6 称重"},
				{DayOffset: 7, Kind: MilestoneHarvest, Title: "D7 终末取材"},
			},
		},
		{
			ID:      "14d-tumor",
			Name:    "14天肿瘤监测",
			Summary: "D0接种 / D3·7·10·14称重测瘤 / D14取材",
			Offsets: []ScheduleMilestoneOffset{
				{DayOffset: 0, Kind: MilestoneDosing, Title: "D0 肿瘤接种"},
				{DayOffset: 3, Kind: MilestoneWeigh, Title: "D3 称重测瘤"},
				{DayOffset: 7, Kind: MilestoneWeigh, Title: "D7 称重测瘤"},
				{DayOffset: 10, Kind: MilestoneWeigh, Title: "D10 称重测瘤"},
				{DayOffset: 14, Kind: MilestoneWeigh, Title: "D14 称重测瘤"},
				{DayOffset: 14, Kind: MilestoneHarvest, Title: "D14 终末取材"},
			},
		},
		{
			ID:      "custom",
			Name:    "自定义偏移",
			Summary: "自定义 D0 起始日与节点偏移天数",
			Offsets: []ScheduleMilestoneOffset{
				{DayOffset: 0, Kind: MilestoneDosing, Title: "D0 造模/给药"},
				{DayOffset: 3, Kind: MilestoneWeigh, Title: "D3 称重"},
				{DayOffset: 7, Kind: MilestoneHarvest, Title: "D7 终末取材"},
			},
		},
	}
}

// ApplyScheduleTemplate stamps tpl's milestone offsets relative to startDateYMD onto
// a copy of every cage in cages, returning the updated slice without mutating the input.
func ApplyScheduleTemplate(cages []CageInput, tpl ScheduleTemplate, startDateYMD string) ([]CageInput, error) {
	start, err := parseYMD(startDateYMD)
	if err != nil {
		return nil, fmt.Errorf("无效起始日期 %q（需要 YYYY-MM-DD）", startDateYMD)
	}
	if len(tpl.Offsets) == 0 {
		return nil, fmt.Errorf("日程模板至少需要 1 个节点")
	}
	tplID := strings.TrimSpace(tpl.ID)
	if tplID == "" {
		tplID = "tpl"
	}
	out := make([]CageInput, len(cages))
	stamp := time.Now().UnixNano()
	for i, cg := range cages {
		cp := cg
		if len(cg.Milestones) > 0 {
			cp.Milestones = append([]Milestone(nil), cg.Milestones...)
		}
		for j, off := range tpl.Offsets {
			dt := start.AddDate(0, 0, off.DayOffset).Format("2006-01-02")
			title := strings.TrimSpace(off.Title)
			if title == "" {
				title = fmt.Sprintf("D%d %s", off.DayOffset, MilestoneKindLabel(off.Kind))
			}
			cp.Milestones = append(cp.Milestones, Milestone{
				ID:      fmt.Sprintf("ms-%s-%d-%d-%d", tplID, stamp, i, j),
				Kind:    off.Kind,
				DateYMD: dt,
				Title:   title,
				Note:    strings.TrimSpace(off.Note),
			})
		}
		out[i] = cp
	}
	return out, nil
}

// ShiftCageMilestones shifts every incomplete milestone with a valid YYYY-MM-DD date
// across all supplied cages by deltaDays (positive delays, negative advances).
func ShiftCageMilestones(cages []CageInput, deltaDays int) ([]CageInput, error) {
	if deltaDays == 0 {
		out := make([]CageInput, len(cages))
		for i, cg := range cages {
			cp := cg
			if len(cg.Milestones) > 0 {
				cp.Milestones = append([]Milestone(nil), cg.Milestones...)
			}
			out[i] = cp
		}
		return out, nil
	}
	out := make([]CageInput, len(cages))
	for i, cg := range cages {
		cp := cg
		if len(cg.Milestones) > 0 {
			cp.Milestones = make([]Milestone, len(cg.Milestones))
			for j, ms := range cg.Milestones {
				msCopy := ms
				if !msCopy.Done {
					d, err := parseYMD(msCopy.DateYMD)
					if err != nil {
						return nil, fmt.Errorf("笼位 %s 节点 %q 日期无效: %q", cg.CageCode, msCopy.Title, msCopy.DateYMD)
					}
					msCopy.DateYMD = d.AddDate(0, 0, deltaDays).Format("2006-01-02")
				}
				cp.Milestones[j] = msCopy
			}
		}
		out[i] = cp
	}
	return out, nil
}

// AttritionCause classifies structured animal removal / attrition reasons for ARRIVE 2.0 reporting.
type AttritionCause string

const (
	AttritionNatural    AttritionCause = "natural_death"
	AttritionEuthanasia AttritionCause = "euthanasia"
	AttritionOutlier    AttritionCause = "outlier"
)

// AttritionCauseLabel returns the concise Chinese label for an attrition cause.
func AttritionCauseLabel(c AttritionCause) string {
	switch c {
	case AttritionNatural:
		return "自然死亡"
	case AttritionEuthanasia:
		return "安乐死"
	case AttritionOutlier:
		return "离群剔除"
	default:
		return "移除记录"
	}
}

// AttritionRecord preserves structured removal metadata for ARRIVE 2.0 sample flow accounting.
type AttritionRecord struct {
	ID        string         `json:"id"`
	AnimalID  string         `json:"animalId,omitempty"`
	Cause     AttritionCause `json:"cause"`
	DateYMD   string         `json:"dateYMD"`
	Sex       string         `json:"sex,omitempty"` // "M" | "F"
	Note      string         `json:"note,omitempty"`
	CreatedAt string         `json:"createdAt,omitempty"`
}

// IndividualWeight tracks one animal's D0 baseline and latest body weight inside a cage.
type IndividualWeight struct {
	AnimalIndex int     `json:"animalIndex"` // 1-based (#1, #2, ...)
	AnimalID    string  `json:"animalId,omitempty"`
	BaselineG   float64 `json:"baselineG,omitempty"`
	CurrentG    float64 `json:"currentG,omitempty"`
	UpdatedAt   string  `json:"updatedAt,omitempty"`
}

// CalcGavageVolumeML computes gavage volume in mL from body weight (g) and an explicit
// user-selected dosing factor in mL per 10g body weight (e.g. 0.1 or 0.2 mL/10g).
func CalcGavageVolumeML(weightG, mlPer10g float64) float64 {
	if weightG <= 0 || mlPer10g <= 0 {
		return 0
	}
	return (weightG / 10.0) * mlPer10g
}

// CalcGavageFactorFromMLPerKg converts an explicit mL/kg factor to mL/10g.
func CalcGavageFactorFromMLPerKg(mlPerKg float64) float64 {
	if mlPerKg <= 0 {
		return 0
	}
	return mlPerKg / 100.0
}

// IndividualWeightLossPct computes percentage drop from baselineG to currentG and flags
// whether it reaches the >= 20% humane-endpoint threshold.
func IndividualWeightLossPct(baselineG, currentG float64) (dropPct float64, humaneAlert bool) {
	if baselineG <= 0 || currentG <= 0 || currentG >= baselineG {
		return 0, false
	}
	dropPct = (baselineG - currentG) / baselineG * 100.0
	return dropPct, dropPct >= 20.0
}

// WeightDeltaPct returns signed percent change from baselineG to currentG (+gain / -loss).
func WeightDeltaPct(baselineG, currentG float64) float64 {
	if baselineG <= 0 || currentG <= 0 {
		return 0
	}
	return (currentG - baselineG) / baselineG * 100.0
}

// CryoBoxSpec is a UI-free snapshot of a freezer box's dimensions and label.
type CryoBoxSpec struct {
	ID   string
	Name string
	Rows int
	Cols int
}

// ExistingSlotItem marks an already occupied coordinate inside a freezer box.
type ExistingSlotItem struct {
	BoxID string
	Slot  string
}

// HarvestCryoRef records a bidirectional link between an animal/tissue and its cryo box slot.
type HarvestCryoRef struct {
	SourceCageID   string `json:"sourceCageId"`
	SourceCageCode string `json:"sourceCageCode"`
	SourceAnimalID string `json:"sourceAnimalId"`
	AnimalIndex    int    `json:"animalIndex"`
	TissueType     string `json:"tissueType"`
	BoxID          string `json:"boxId"`
	BoxName        string `json:"boxName"`
	BoxSlot        string `json:"boxSlot"`
	ItemID         string `json:"itemId,omitempty"`
	ItemName       string `json:"itemName,omitempty"`
	HarvestedOn    string `json:"harvestedOn,omitempty"`
}

func formatCryoSlot(row, col int) string {
	return fmt.Sprintf("%c%d", 'A'+row, col+1)
}

func normalizeCryoSlot(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) < 2 || s[0] < 'A' || s[0] > 'Z' {
		return s
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil || n <= 0 {
		return s
	}
	return fmt.Sprintf("%c%d", s[0], n)
}

// AllocateHarvestCryoSlots assigns empty coordinates (preferring a contiguous row-major run)
// in box for len(animalIndices) * len(tissues) harvested tubes without overwriting occupied slots.
func AllocateHarvestCryoSlots(
	cage CageInput,
	animalIndices []int,
	tissues []string,
	box CryoBoxSpec,
	existingItems []ExistingSlotItem,
) ([]HarvestCryoRef, error) {
	if box.Rows <= 0 || box.Cols <= 0 {
		return nil, fmt.Errorf("目标冻存盒尺寸无效")
	}
	cleanTissues := make([]string, 0, len(tissues))
	seenTissue := make(map[string]bool, len(tissues))
	for _, t := range tissues {
		tt := strings.TrimSpace(t)
		if tt != "" && !seenTissue[tt] {
			seenTissue[tt] = true
			cleanTissues = append(cleanTissues, tt)
		}
	}
	if len(animalIndices) == 0 || len(cleanTissues) == 0 {
		return nil, fmt.Errorf("请至少选择 1 只动物和 1 种取材组织")
	}

	needed := len(animalIndices) * len(cleanTissues)
	occupied := make(map[string]bool, len(existingItems))
	for _, ex := range existingItems {
		if ex.BoxID == "" || ex.BoxID == box.ID {
			if norm := normalizeCryoSlot(ex.Slot); norm != "" {
				occupied[norm] = true
			}
		}
	}

	totalSlots := box.Rows * box.Cols
	allSlots := make([]string, 0, totalSlots)
	for r := 0; r < box.Rows; r++ {
		for c := 0; c < box.Cols; c++ {
			allSlots = append(allSlots, formatCryoSlot(r, c))
		}
	}

	// Prefer the first contiguous run of `needed` empty slots in row-major order.
	chosen := make([]string, 0, needed)
	run := make([]string, 0, needed)
	for _, sl := range allSlots {
		if !occupied[sl] {
			run = append(run, sl)
			if len(run) == needed {
				chosen = append(chosen, run...)
				break
			}
		} else {
			run = run[:0]
		}
	}
	// Fallback: first `needed` free slots in row-major order if fragmented.
	if len(chosen) < needed {
		chosen = chosen[:0]
		for _, sl := range allSlots {
			if !occupied[sl] {
				chosen = append(chosen, sl)
				if len(chosen) == needed {
					break
				}
			}
		}
	}
	if len(chosen) < needed {
		return nil, fmt.Errorf("目标盒空位不足（需 %d 孔，仅剩 %d 孔）", needed, len(chosen))
	}

	today := time.Now().Format("2006-01-02")
	refs := make([]HarvestCryoRef, 0, needed)
	idx := 0
	for _, aIdx := range animalIndices {
		animalID := fmt.Sprintf("#%d", aIdx)
		for _, tissue := range cleanTissues {
			slot := chosen[idx]
			idx++
			itemName := fmt.Sprintf("%s %s · %s", cage.CageCode, animalID, tissue)
			refs = append(refs, HarvestCryoRef{
				SourceCageID:   cage.ID,
				SourceCageCode: cage.CageCode,
				SourceAnimalID: animalID,
				AnimalIndex:    aIdx,
				TissueType:     tissue,
				BoxID:          box.ID,
				BoxName:        box.Name,
				BoxSlot:        slot,
				ItemName:       itemName,
				HarvestedOn:    today,
			})
		}
	}
	return refs, nil
}

// FormatSlotRange renders contiguous slot lists like ["A1",...,"A9"] as "A1–A9".
func FormatSlotRange(slots []string) string {
	if len(slots) == 0 {
		return ""
	}
	if len(slots) == 1 {
		return slots[0]
	}
	if len(slots) == 2 {
		return slots[0] + ", " + slots[1]
	}
	return slots[0] + "–" + slots[len(slots)-1]
}

// FormatTraceLine encodes a HarvestCryoRef as a machine-readable single-line tag
// suitable for persisting inside reagent notes without altering core Pantry schemas.
func FormatTraceLine(ref HarvestCryoRef) string {
	return fmt.Sprintf("@trace cage=%s|code=%s|animal=%s|tissue=%s|box=%s|boxName=%s|slot=%s|date=%s",
		strings.TrimSpace(ref.SourceCageID),
		strings.TrimSpace(ref.SourceCageCode),
		strings.TrimSpace(ref.SourceAnimalID),
		strings.TrimSpace(ref.TissueType),
		strings.TrimSpace(ref.BoxID),
		strings.TrimSpace(ref.BoxName),
		strings.TrimSpace(ref.BoxSlot),
		strings.TrimSpace(ref.HarvestedOn),
	)
}

// ParseTraceLine parses a single @trace line emitted by FormatTraceLine.
func ParseTraceLine(text string) (HarvestCryoRef, bool) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "@trace ") {
			continue
		}
		kv := strings.TrimPrefix(line, "@trace ")
		var ref HarvestCryoRef
		for _, part := range strings.Split(kv, "|") {
			k, v, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			switch strings.TrimSpace(k) {
			case "cage":
				ref.SourceCageID = v
			case "code":
				ref.SourceCageCode = v
			case "animal":
				ref.SourceAnimalID = v
				if strings.HasPrefix(v, "#") {
					if n, err := strconv.Atoi(strings.TrimPrefix(v, "#")); err == nil {
						ref.AnimalIndex = n
					}
				}
			case "tissue":
				ref.TissueType = v
			case "box":
				ref.BoxID = v
			case "boxName":
				ref.BoxName = v
			case "slot":
				ref.BoxSlot = v
			case "date":
				ref.HarvestedOn = v
			}
		}
		if ref.SourceCageID != "" && ref.BoxSlot != "" {
			return ref, true
		}
	}
	return HarvestCryoRef{}, false
}
