package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

type vivariumAdapter struct {
	a *adapter
}

func (v *vivariumAdapter) Scheme() string { return "vivarium" }

func (v *vivariumAdapter) Actions() []string {
	return []string{
		"vivarium.create",
		"vivarium.update",
		"vivarium.delete",
		"vivarium.split",
		"vivarium.plan_batch",
		"vivarium.weigh",
		"vivarium.attrition",
		"vivarium.apply_template",
		"vivarium.shift_milestones",
		"vivarium.toggle_milestone",
		"vivarium.assign_experiment",
		"vivarium.harvest_to_cryobox",
	}
}

func (v *vivariumAdapter) listCages() ([]tools.VivariumCage, error) {
	if v.a.p.Bridge != nil {
		return v.a.p.Bridge.ListVivariumCages()
	}
	st, err := loadCanonicalPantryStore(v.a.p.vaultRoot())
	if err != nil {
		return nil, err
	}
	return st.Vivarium, nil
}

func (v *vivariumAdapter) listCagesReadOnly() ([]tools.VivariumCage, error) {
	if v.a.p.Bridge != nil {
		return v.a.p.Bridge.ListVivariumCages()
	}
	st, err := loadCanonicalPantryStoreReadOnly(v.a.p.vaultRoot())
	if err != nil {
		return nil, err
	}
	return st.Vivarium, nil
}

func (v *vivariumAdapter) saveCages(cages []tools.VivariumCage) error {
	if v.a.p.Bridge != nil {
		return v.a.p.Bridge.SaveVivariumCages(cages)
	}
	st, err := loadCanonicalPantryStoreReadOnly(v.a.p.vaultRoot())
	if err != nil {
		return err
	}
	st.Vivarium = append([]tools.VivariumCage(nil), cages...)
	return saveCanonicalPantryStore(v.a.p.vaultRoot(), st)
}

func (v *vivariumAdapter) selectedIDs() []string {
	if v.a.p.Bridge != nil {
		return v.a.p.Bridge.SelectedVivariumCageIDs()
	}
	return v.a.headlessSelectedVivariumIDs()
}

func findCageByIDOrCode(cages []tools.VivariumCage, idOrCode string) (int, tools.VivariumCage, bool) {
	want := strings.TrimSpace(idOrCode)
	if want == "" {
		return -1, tools.VivariumCage{}, false
	}
	for i, cg := range cages {
		if cg.ID == want {
			return i, cg, true
		}
	}
	for i, cg := range cages {
		if strings.EqualFold(strings.TrimSpace(cg.CageCode), want) {
			return i, cg, true
		}
	}
	return -1, tools.VivariumCage{}, false
}

func vivariumCageEngineInput(c tools.VivariumCage) vivarium.CageInput {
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

const (
	supportedVivariumFilters    = "strain, species, status, group, grade, facility_grade, sex, age_wk, age_weeks, room, rack_pos, genotype, iacuc_no, experiment_ref, cage_code, weight_g, count, male_count, female_count, alert"
	supportedVivariumSortFields = "id, cage_code, code, strain, group, weight_g, weight, count, total_animals, room, status, age_wk, age_weeks, grade, facility_grade"
	vivariumFilterExamples      = "grade=SPF, sex=M|F, group=GPV, age_wk=8-10, sort=age_wk:asc"
)

type vivariumCageView struct {
	tools.VivariumCage
	AgeWk *float64 `json:"age_wk,omitempty"`
}

func cageAgeWeeks(c tools.VivariumCage, now time.Time) (float64, bool) {
	rawDOB := strings.TrimSpace(c.DOB)
	if rawDOB == "" {
		return 0, false
	}
	dob, err := vivarium.ParseYMD(rawDOB)
	if err != nil {
		return 0, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, dob.Location())
	days := today.Sub(dob).Hours() / 24.0
	if days < 0 {
		days = 0
	}
	return math.Round((days/7.0)*10) / 10, true
}

func toVivariumCageView(c tools.VivariumCage, now time.Time) vivariumCageView {
	view := vivariumCageView{VivariumCage: c}
	if wk, ok := cageAgeWeeks(c, now); ok {
		view.AgeWk = &wk
	}
	return view
}

func toVivariumCageViews(cages []tools.VivariumCage, now time.Time) []vivariumCageView {
	out := make([]vivariumCageView, len(cages))
	for i, cg := range cages {
		out[i] = toVivariumCageView(cg, now)
	}
	return out
}

func cageHasAlert(c tools.VivariumCage) bool {
	rep := tools.VivariumWelfareReport(c)
	return rep.DensityWarning != "" || rep.WeightAlert != "" || rep.HumaneEndpoint
}

func validateVivariumFiltersAndSort(u host.ParsedURI) error {
	for k := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "strain", "species", "status", "group", "treatment_group", "cohort",
			"grade", "facility_grade", "sex",
			"age_wk", "age_weeks", "age", "room", "rack_pos", "rack", "genotype",
			"iacuc_no", "iacuc", "experiment_ref", "experiment", "cage_code", "code",
			"weight_g", "weight", "count", "total_animals", "total",
			"male_count", "males", "female_count", "females", "alert", "alerts":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported vivarium filter %q | hint: supported filters are %s (e.g. %s)", k, supportedVivariumFilters, vivariumFilterExamples)
		}
	}
	for _, sp := range u.Sort {
		switch strings.ToLower(strings.TrimSpace(sp.Field)) {
		case "", "id", "cage_code", "code", "strain", "group", "weight_g", "weight",
			"count", "total_animals", "room", "status", "age_wk", "age_weeks", "age",
			"grade", "facility_grade":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported vivarium sort field %q | hint: supported sort fields are %s (e.g. sort=age_wk:asc, sort=weight_g:desc)", sp.Field, supportedVivariumSortFields)
		}
	}
	return nil
}

func cageMatchesSexToken(c tools.VivariumCage, tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "m", "male", "males", "雄", "♂":
		return c.MaleCount > 0
	case "f", "female", "females", "雌", "♀":
		return c.FemaleCount > 0
	case "mixed", "both", "m+f", "mf":
		return c.MaleCount > 0 && c.FemaleCount > 0
	default:
		return false
	}
}

func matchSexGroup(c tools.VivariumCage, terms []host.FilterTerm) bool {
	if len(terms) == 0 {
		return true
	}
	hasPos := false
	posMatched := false
	for _, t := range terms {
		neg := t.Negated || t.Op == host.FilterOpNotEq
		hit := cageMatchesSexToken(c, t.Value)
		if neg {
			if hit {
				return false
			}
		} else {
			hasPos = true
			if hit {
				posMatched = true
			}
		}
	}
	return !hasPos || posMatched
}

func matchSexFilter(c tools.VivariumCage, expr host.FilterExpr) bool {
	if expr.IsEmpty() {
		if strings.TrimSpace(expr.Raw) == "" {
			return true
		}
		return cageMatchesSexToken(c, expr.Raw)
	}
	if len(expr.Groups) > 0 {
		for _, g := range expr.Groups {
			if !matchSexGroup(c, g.Terms) {
				return false
			}
		}
		return true
	}
	return matchSexGroup(c, expr.Terms)
}

func matchCageFilters(c tools.VivariumCage, u host.ParsedURI, now time.Time) bool {
	if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
		hay := strings.ToLower(strings.Join([]string{
			c.ID, c.CageCode, string(c.Species), c.Strain, c.Genotype, c.Group, c.FacilityGrade,
			c.Room, c.RackPos, c.IACUCNo, c.ExperimentRef, c.Status, c.HealthNotes,
		}, " "))
		if !strings.Contains(hay, q) {
			return false
		}
	}
	for k, expr := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "strain":
			if !matchStringFilterFast(c.Strain, expr) {
				return false
			}
		case "species":
			if !matchStringFilterFast(string(c.Species), expr) {
				return false
			}
		case "status":
			if !matchStringFilterFast(c.Status, expr) {
				return false
			}
		case "group", "treatment_group", "cohort":
			if !matchStringFilterFast(c.Group, expr) {
				return false
			}
		case "grade", "facility_grade":
			if !matchStringFilterFast(c.FacilityGrade, expr) {
				return false
			}
		case "sex":
			if !matchSexFilter(c, expr) {
				return false
			}
		case "age_wk", "age_weeks", "age":
			wk, ok := cageAgeWeeks(c, now)
			if !ok || !host.MatchFloatFilter(wk, expr) {
				return false
			}
		case "room":
			if !matchStringFilterFast(c.Room, expr) {
				return false
			}
		case "rack_pos", "rack":
			if !matchStringFilterFast(c.RackPos, expr) {
				return false
			}
		case "genotype":
			if !matchStringFilterFast(c.Genotype, expr) {
				return false
			}
		case "iacuc_no", "iacuc":
			if !matchStringFilterFast(c.IACUCNo, expr) {
				return false
			}
		case "experiment_ref", "experiment":
			if !matchStringFilterFast(c.ExperimentRef, expr) {
				return false
			}
		case "cage_code", "code":
			if !matchStringFilterFast(c.CageCode, expr) {
				return false
			}
		case "weight_g", "weight":
			if !host.MatchFloatFilter(c.WeightG, expr) {
				return false
			}
		case "count", "total_animals", "total":
			if !host.MatchFloatFilter(float64(c.TotalAnimals()), expr) {
				return false
			}
		case "male_count", "males":
			if !host.MatchFloatFilter(float64(c.MaleCount), expr) {
				return false
			}
		case "female_count", "females":
			if !host.MatchFloatFilter(float64(c.FemaleCount), expr) {
				return false
			}
		case "alert", "alerts":
			if !host.MatchFilter(cageHasAlert(c), expr) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (v *vivariumAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	cages, err := v.listCagesReadOnly()
	if err != nil {
		return nil, err
	}
	now := time.Now()

	switch u.Selector {
	case host.SelectorSelection:
		selIDs := v.selectedIDs()
		selSet := make(map[string]bool, len(selIDs))
		for _, id := range selIDs {
			selSet[id] = true
		}
		matched := make([]tools.VivariumCage, 0, len(selIDs))
		for _, cg := range cages {
			if selSet[cg.ID] {
				matched = append(matched, cg)
			}
		}
		return map[string]any{
			"engine":       "asterlab-live",
			"selector":     "selection",
			"selected_ids": selIDs,
			"total":        len(matched),
			"cages":        toVivariumCageViews(matched, now),
		}, nil

	case host.SelectorSingle:
		_, cg, ok := findCageByIDOrCode(cages, u.ID)
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", u.ID)
		}
		return map[string]any{
			"engine":  "asterlab-live",
			"cage":    toVivariumCageView(cg, now),
			"welfare": tools.VivariumWelfareReport(cg),
		}, nil

	case host.SelectorSubResource:
		_, cg, ok := findCageByIDOrCode(cages, u.ID)
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", u.ID)
		}
		switch u.SubResource {
		case "animals":
			total := cg.TotalAnimals()
			want := map[int]bool{}
			for _, tok := range u.SubSlice {
				if n, err := strconv.Atoi(strings.TrimPrefix(tok, "#")); err == nil && n > 0 {
					want[n] = true
				}
			}
			byIdx := map[int]vivarium.IndividualWeight{}
			for _, iw := range cg.IndividualWeights {
				byIdx[iw.AnimalIndex] = iw
			}
			animals := make([]map[string]any, 0, total)
			for idx := 1; idx <= total; idx++ {
				if len(want) > 0 && !want[idx] {
					continue
				}
				entry := map[string]any{
					"animal_index": idx,
					"animal_id":    fmt.Sprintf("#%d", idx),
				}
				if iw, ok := byIdx[idx]; ok {
					entry["baseline_g"] = iw.BaselineG
					entry["current_g"] = iw.CurrentG
					entry["updated_at"] = iw.UpdatedAt
				}
				animals = append(animals, entry)
			}
			return map[string]any{"cage_id": cg.ID, "cage_code": cg.CageCode, "animals": animals}, nil
		case "milestones":
			return map[string]any{"cage_id": cg.ID, "cage_code": cg.CageCode, "milestones": cg.Milestones}, nil
		case "weights":
			return map[string]any{
				"cage_id":            cg.ID,
				"cage_code":          cg.CageCode,
				"weight_g":           cg.WeightG,
				"weight_history":     cg.WeightHistory,
				"individual_weights": cg.IndividualWeights,
			}, nil
		case "welfare":
			return map[string]any{"cage_id": cg.ID, "cage_code": cg.CageCode, "welfare": tools.VivariumWelfareReport(cg)}, nil
		case "harvests":
			return map[string]any{"cage_id": cg.ID, "cage_code": cg.CageCode, "harvest_refs": cg.HarvestRefs}, nil
		case "attritions":
			return map[string]any{"cage_id": cg.ID, "cage_code": cg.CageCode, "attritions": cg.Attritions}, nil
		default:
			return nil, fmt.Errorf("[INVALID_URI] unsupported vivarium sub-resource %q", u.SubResource)
		}

	case host.SelectorMultiID:
		matched := make([]tools.VivariumCage, 0, len(u.IDs))
		for _, id := range u.IDs {
			if _, cg, ok := findCageByIDOrCode(cages, id); ok {
				matched = append(matched, cg)
			}
		}
		return map[string]any{
			"engine": "asterlab-live",
			"total":  len(matched),
			"cages":  toVivariumCageViews(matched, now),
		}, nil

	default:
		if err := validateVivariumFiltersAndSort(u); err != nil {
			return nil, err
		}
		initCap := len(cages)
		if (len(u.Filters) > 0 || strings.TrimSpace(u.Query) != "") && initCap > 64 {
			initCap = 64
		}
		filtered := make([]tools.VivariumCage, 0, initCap)
		for _, cg := range cages {
			if matchCageFilters(cg, u, now) {
				filtered = append(filtered, cg)
			}
		}
		sortBySpecs(filtered, u.Sort, func(a, b tools.VivariumCage, field string) int {
			switch field {
			case "cage_code", "code":
				return strings.Compare(a.CageCode, b.CageCode)
			case "strain":
				return strings.Compare(a.Strain, b.Strain)
			case "group":
				return strings.Compare(a.Group, b.Group)
			case "weight_g", "weight":
				return cmpFloat(a.WeightG, b.WeightG)
			case "count", "total_animals":
				return cmpInt(a.TotalAnimals(), b.TotalAnimals())
			case "room":
				return strings.Compare(a.Room, b.Room)
			case "status":
				return strings.Compare(a.Status, b.Status)
			case "grade", "facility_grade":
				return strings.Compare(a.FacilityGrade, b.FacilityGrade)
			case "age_wk", "age_weeks", "age":
				aw, aok := cageAgeWeeks(a, now)
				bw, bok := cageAgeWeeks(b, now)
				if !aok && !bok {
					return strings.Compare(a.ID, b.ID)
				}
				if !aok {
					return 1
				}
				if !bok {
					return -1
				}
				return cmpFloat(aw, bw)
			default:
				return strings.Compare(a.ID, b.ID)
			}
		})
		if u.CountOnly {
			res := map[string]any{"engine": "asterlab-live", "total": len(filtered)}
			if u.GroupBy != "" {
				res["groups"] = groupCounts(filtered, func(c tools.VivariumCage) string { return vivariumGroupKey(c, u.GroupBy) })
			}
			return res, nil
		}
		paged := paginateSlice(filtered, u.Offset, u.Limit)
		out := map[string]any{
			"engine": "asterlab-live",
			"total":  len(filtered),
			"cages":  toVivariumCageViews(paged, now),
		}
		if u.GroupBy != "" {
			out["groups"] = groupCounts(filtered, func(c tools.VivariumCage) string { return vivariumGroupKey(c, u.GroupBy) })
		}
		return out, nil
	}
}

func vivariumGroupKey(c tools.VivariumCage, field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "strain":
		return c.Strain
	case "species":
		return string(c.Species)
	case "group", "treatment_group", "cohort":
		return c.Group
	case "room":
		return c.Room
	case "status":
		return c.Status
	case "experiment_ref", "experiment":
		return c.ExperimentRef
	default:
		return c.Status
	}
}

func (v *vivariumAdapter) targetCageIDs(u host.ParsedURI, params map[string]any) []string {
	switch u.Selector {
	case host.SelectorSelection:
		return v.selectedIDs()
	case host.SelectorMultiID:
		return append([]string(nil), u.IDs...)
	case host.SelectorSingle, host.SelectorSubResource:
		if u.ID != "" {
			return []string{u.ID}
		}
	}
	if ids := stringSliceField(params, "cage_ids", "ids"); len(ids) > 0 {
		return ids
	}
	if id := strField(params, "cage_id", "id", "cage_code"); id != "" {
		return []string{id}
	}
	return nil
}

func applyVivariumParams(cg *tools.VivariumCage, params map[string]any) {
	if s := strField(params, "cage_code", "cageCode"); s != "" {
		cg.CageCode = s
	}
	if s := strField(params, "species"); s != "" {
		cg.Species = labsticker.AnimalSpeciesID(s)
	}
	if s := strField(params, "strain"); s != "" {
		cg.Strain = s
	}
	if s := strField(params, "genotype"); s != "" {
		cg.Genotype = s
	}
	if n, ok := intField(params, "male_count", "maleCount", "males"); ok {
		cg.MaleCount = n
	}
	if n, ok := intField(params, "female_count", "femaleCount", "females"); ok {
		cg.FemaleCount = n
	}
	if s := strField(params, "facility_grade", "facilityGrade", "grade"); s != "" {
		cg.FacilityGrade = s
	}
	if s := strField(params, "room", "location"); s != "" {
		cg.Room = s
	}
	if s := strField(params, "rack_pos", "rackPos"); s != "" {
		cg.RackPos = s
	}
	if s := strField(params, "dob"); s != "" {
		cg.DOB = s
	} else if wk, ok := floatField(params, "age_wk", "age_weeks"); ok && wk >= 0 && strings.TrimSpace(cg.DOB) == "" {
		cg.DOB = time.Now().AddDate(0, 0, -int(math.Round(wk*7))).Format("2006-01-02")
	}
	if s := strField(params, "arrived_on", "arrivedOn"); s != "" {
		cg.ArrivedOn = s
	}
	if n, ok := intField(params, "quarantine_days", "quarantineDays"); ok {
		cg.QuarantineDays = n
	}
	if f, ok := floatField(params, "weight_g", "weightG"); ok && f > 0 {
		cg.WeightG = f
	}
	if s := strField(params, "iacuc_no", "iacucNo"); s != "" {
		cg.IACUCNo = s
	}
	if s := strField(params, "iacuc_expires_on", "iacucExpiresOn"); s != "" {
		cg.IACUCExpiresOn = s
	}
	if s := strField(params, "vendor"); s != "" {
		cg.Vendor = s
	}
	if s := strField(params, "cert_no", "certNo"); s != "" {
		cg.CertNo = s
	}
	if s := strField(params, "id_method", "idMethod"); s != "" {
		cg.IDMethod = s
	}
	if s := strField(params, "animal_ids", "animalIds"); s != "" {
		cg.AnimalIDs = s
	}
	if s := strField(params, "status"); s != "" {
		cg.Status = s
	}
	if s := strField(params, "experiment_ref", "experimentRef"); s != "" {
		cg.ExperimentRef = s
	}
	if s := strField(params, "group", "treatment_group", "cohort"); s != "" {
		cg.Group = s
	}
	if s := strField(params, "health_notes", "healthNotes", "notes"); s != "" {
		cg.HealthNotes = s
	}
}

func attritionCauseLabelCN(cause string) string {
	raw := strings.TrimSpace(cause)
	switch strings.ToLower(raw) {
	case "euthanasia_humane_endpoint", "euthanasia", "humane_endpoint", "humane":
		return "人道终点安乐死"
	case "found_dead", "natural", "natural_death":
		return "笼内自然死亡"
	case "experimental_endpoint", "sacrifice", "terminal", "harvest":
		return "实验终点取材"
	case "fighting_injury", "fighting", "injury":
		return "打斗受伤剔除"
	case "illness", "sick", "disease", "health_issue":
		return "健康异常剔除"
	case "escape", "missing":
		return "逃逸/遗失"
	case "transfer":
		return "转出"
	case "other":
		return "其他原因"
	case "":
		return "减员登记"
	default:
		for _, r := range raw {
			if r >= 0x4E00 && r <= 0x9FFF {
				return raw
			}
		}
		return "其他原因"
	}
}

func (v *vivariumAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	cages, err := v.listCagesReadOnly()
	if err != nil {
		return nil, err
	}
	payload := cloneMap(params)
	if u.Raw != "" {
		payload["_target_uri"] = u.Raw
	}
	ids := v.targetCageIDs(u, params)
	if len(ids) > 0 {
		payload["_cage_ids"] = ids
	}
	if len(u.SubSlice) > 0 {
		payload["_sub_slice"] = append([]string(nil), u.SubSlice...)
	}

	var oldStr, newStr, summary string
	autoApprove := false

	switch action {
	case "vivarium.create":
		cg := tools.VivariumCage{
			ID:     strField(params, "id"),
			Status: "active",
		}
		if cg.ID == "" && len(ids) > 0 {
			cg.ID = ids[0]
		}
		applyVivariumParams(&cg, params)
		if cg.Strain == "" && cg.CageCode == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.create requires strain or cage_code")
		}
		if cg.Strain == "" {
			cg.Strain = cg.CageCode
		}
		if cg.Species == "" {
			cg.Species = labsticker.SuggestAnimalID(cg.Strain)
		}
		nb, _ := json.MarshalIndent(cg, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Create vivarium cage %s (%s)", firstNonEmptyStr(cg.CageCode, cg.ID, cg.Strain), cg.Strain)

	case "vivarium.update":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.update requires target cage id")
		}
		_, cur, ok := findCageByIDOrCode(cages, ids[0])
		if ok {
			ob, _ := json.MarshalIndent(cur, "", "  ")
			oldStr = string(ob) + "\n"
		} else {
			// Upsert fallback for legacy edit(vivarium://cage/<id>) compatibility.
			cur = tools.VivariumCage{ID: ids[0], Status: "active"}
		}
		next := cur
		applyVivariumParams(&next, params)
		if next.Strain == "" {
			next.Strain = firstNonEmptyStr(next.CageCode, next.ID)
		}
		nb, _ := json.MarshalIndent(next, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Update vivarium cage %s", firstNonEmptyStr(next.CageCode, next.ID))

	case "vivarium.delete":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.delete requires target cage id")
		}
		_, cur, ok := findCageByIDOrCode(cages, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
		}
		cageLabel := firstNonEmptyStr(cur.CageCode, cur.ID)
		summary = fmt.Sprintf("删除动物笼位「%s」（%s，共 %d 只）", cageLabel, firstNonEmptyStr(cur.Strain, "未命名品系"), cur.TotalAnimals())
		loc := strings.TrimSpace(strings.Join([]string{cur.Room, cur.RackPos}, " "))
		if loc == "" {
			loc = "未指定位置"
		}
		preview := fmt.Sprintf("将永久删除动物笼位「%s」（删除后无法恢复）\n品系：%s · 在笼：%d 雄 / %d 雌（共 %d 只）\n位置：%s",
			cageLabel, firstNonEmptyStr(cur.Strain, "未指定"), cur.MaleCount, cur.FemaleCount, cur.TotalAnimals(), loc)
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     preview,
			AutoApprove:     false,
			RequireApproval: true,
			Payload:         payload,
		}, nil

	case "vivarium.split":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.split requires source cage id")
		}
		_, cur, ok := findCageByIDOrCode(cages, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
		}
		splitM, _ := intField(params, "male_count", "split_male", "males")
		splitF, _ := intField(params, "female_count", "split_female", "females")
		if splitM <= 0 && splitF <= 0 {
			if len(u.SubSlice) > 0 {
				splitM = min(len(u.SubSlice), cur.MaleCount)
				splitF = len(u.SubSlice) - splitM
			} else if cur.MaleCount > 1 {
				splitM = cur.MaleCount / 2
			} else if cur.FemaleCount > 1 {
				splitF = cur.FemaleCount / 2
			} else {
				return nil, fmt.Errorf("[INVALID_ARGS] vivarium.split requires positive male_count or female_count")
			}
		}
		payload["_split_male"] = splitM
		payload["_split_female"] = splitF
		summary = fmt.Sprintf("Split %dM/%dF from cage %s", splitM, splitF, firstNonEmptyStr(cur.CageCode, cur.ID))
		newStr = summary + "\n"

	case "vivarium.plan_batch":
		tpl := tools.VivariumCage{Status: "active"}
		applyVivariumParams(&tpl, params)
		totalMales, _ := intField(params, "total_males", "male_count")
		totalFemales, _ := intField(params, "total_females", "female_count")
		totalCount, _ := intField(params, "total_count", "count")
		if totalCount <= 0 {
			totalCount = totalMales + totalFemales
		}
		if totalCount <= 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.plan_batch requires total_count or total_males/total_females")
		}
		if tpl.Strain == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.plan_batch requires strain")
		}
		if tpl.Species == "" {
			tpl.Species = labsticker.SuggestAnimalID(tpl.Strain)
		}
		tpl.MaleCount = totalMales
		tpl.FemaleCount = totalFemales
		occupiedRacks := make([]string, 0, len(cages))
		occupiedCodes := make([]string, 0, len(cages))
		for _, cg := range cages {
			if cg.RackPos != "" {
				occupiedRacks = append(occupiedRacks, cg.RackPos)
			}
			if cg.CageCode != "" {
				occupiedCodes = append(occupiedCodes, cg.CageCode)
			}
		}
		plan, pErr := vivarium.PlanGB14925BatchCagesWithCodes(vivariumCageEngineInput(tpl), totalCount, occupiedRacks, occupiedCodes)
		if pErr != nil {
			return nil, fmt.Errorf("[INVALID_ARGS] %w", pErr)
		}
		payload["_total_count"] = totalCount
		nb, _ := json.MarshalIndent(plan, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("GB 14925 batch plan: %d cages for %d %s", plan.CageCount, plan.TotalCount, tpl.Strain)

	case "vivarium.weigh":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.weigh requires target cage id")
		}
		_, cur, ok := findCageByIDOrCode(cages, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
		}
		summary = fmt.Sprintf("Record weights for cage %s", firstNonEmptyStr(cur.CageCode, cur.ID))
		nb, _ := json.MarshalIndent(params, "", "  ")
		newStr = string(nb) + "\n"

	case "vivarium.attrition":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.attrition requires target cage id")
		}
		_, cur, ok := findCageByIDOrCode(cages, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
		}
		animalIDs := stringSliceField(params, "animal_ids", "animal_id")
		effCount := 1
		if c, hasC := intField(params, "count"); hasC && c > 0 {
			effCount = c
		} else if len(animalIDs) > 0 {
			effCount = len(animalIDs)
		}
		cageLabel := firstNonEmptyStr(cur.CageCode, cur.ID)
		reasonCN := attritionCauseLabelCN(firstNonEmptyStr(strField(params, "cause", "reason"), string(vivarium.AttritionNatural)))
		summary = fmt.Sprintf("登记笼位「%s」动物减员 %d 只（%s）", cageLabel, effCount, reasonCN)
		lines := []string{
			fmt.Sprintf("将在动物笼位「%s」（%s）登记减员记录，并扣减在笼动物数（当前 %d 只 → 剩余 %d 只）",
				cageLabel, firstNonEmptyStr(cur.Strain, "未指定"), cur.TotalAnimals(), max(0, cur.TotalAnimals()-effCount)),
			fmt.Sprintf("减员数量：%d 只 · 原因：%s", effCount, reasonCN),
		}
		if len(animalIDs) > 0 {
			lines = append(lines, "个体编号："+strings.Join(animalIDs, "、"))
		}
		if note := strField(params, "notes", "note"); note != "" {
			lines = append(lines, "备注："+note)
		}
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     strings.Join(lines, "\n"),
			AutoApprove:     false,
			RequireApproval: true,
			Payload:         payload,
		}, nil

	case "vivarium.apply_template":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.apply_template requires target cage id(s)")
		}
		tpl, tErr := resolveVivariumTemplate(strField(params, "template", "name"))
		if tErr != nil {
			return nil, tErr
		}
		summary = fmt.Sprintf("Apply schedule template %q to %d cage(s)", tpl.Name, len(ids))
		newStr = summary + "\n"

	case "vivarium.shift_milestones":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.shift_milestones requires target cage id(s)")
		}
		delta, ok := intField(params, "delta_days", "days")
		if !ok || delta == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.shift_milestones requires non-zero delta_days")
		}
		summary = fmt.Sprintf("Shift milestones by %+dd on %d cage(s)", delta, len(ids))
		newStr = summary + "\n"

	case "vivarium.toggle_milestone":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.toggle_milestone requires target cage id")
		}
		autoApprove = true
		summary = fmt.Sprintf("Toggle milestone on cage %s", ids[0])
		newStr = summary + "\n"

	case "vivarium.assign_experiment":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.assign_experiment requires target cage id(s)")
		}
		ref := strField(params, "experiment_ref", "experiment", "doc")
		if ref == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.assign_experiment requires experiment_ref")
		}
		summary = fmt.Sprintf("Assign %d cage(s) to experiment %s", len(ids), ref)
		newStr = summary + "\n"

	case "vivarium.harvest_to_cryobox":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] vivarium.harvest_to_cryobox requires target cage id(s)")
		}
		tissues := stringSliceField(params, "tissues", "tissue")
		if len(tissues) == 0 {
			tissues = []string{"组织样本"}
		}
		payload["_tissues"] = tissues
		summary = fmt.Sprintf("Harvest %v from %d cage(s) into cryobox", tissues, len(ids))
		newStr = summary + "\n"

	default:
		return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported vivarium action %q", action)
	}

	diff := tx.UnifiedDiff(oldStr, newStr, ".asterlab/pantry.jsonl")
	if strings.TrimSpace(diff) == "" {
		diff = summary
	}
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: diff,
		AutoApprove: autoApprove,
		Payload:     payload,
	}, nil
}

func (v *vivariumAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	ids := stringSliceField(params, "_cage_ids")
	if len(ids) == 0 {
		if id := strField(params, "cage_id", "id"); id != "" {
			ids = []string{id}
		}
	}

	switch prepared.Action {
	case "vivarium.create", "vivarium.update":
		cages, err := v.listCagesReadOnly()
		if err != nil {
			return nil, err
		}
		var cg tools.VivariumCage
		if len(ids) > 0 {
			if _, existing, ok := findCageByIDOrCode(cages, ids[0]); ok {
				cg = cloneVivariumCage(existing)
			} else {
				cg.ID = ids[0]
			}
		}
		applyVivariumParams(&cg, params)
		if cg.Strain == "" {
			cg.Strain = firstNonEmptyStr(cg.CageCode, cg.ID)
		}
		if cg.Species == "" {
			cg.Species = labsticker.SuggestAnimalID(cg.Strain)
		}
		if cg.Status == "" {
			cg.Status = "active"
		}
		var saved tools.VivariumCage
		if v.a.p.Bridge != nil {
			saved, err = v.a.p.Bridge.UpsertVivariumCage(cg)
			if err != nil {
				return nil, err
			}
		} else {
			now := time.Now()
			cg.UpdatedAt = now.Format("2006-01-02 15:04")
			_, _, found := findCageByIDOrCode(cages, cg.ID)
			if !found {
				if cg.ID == "" {
					cg.ID = fmt.Sprintf("cage-%d", now.UnixNano())
				}
				if cg.CageCode == "" {
					cg.CageCode = fmt.Sprintf("C-%02d", len(cages)+1)
				}
				if cg.RackPos == "" {
					occ := make([]string, 0, len(cages))
					for _, c := range cages {
						occ = append(occ, c.RackPos)
					}
					cg.RackPos = vivarium.NextRackPosition("", occ)
				}
			}
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{cg},
			}); err != nil {
				return nil, err
			}
			saved = cg
		}
		v.a.notifyWorkspaceMutated("vivarium", saved.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Saved cage %s", firstNonEmptyStr(saved.CageCode, saved.ID)),
			AffectedIDs: []string{saved.ID},
			Data:        map[string]any{"cage": saved},
		}, nil

	case "vivarium.delete":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing cage id")
		}
		cages, err := v.listCagesReadOnly()
		if err != nil {
			return nil, err
		}
		idx, cur, ok := findCageByIDOrCode(cages, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
		}
		hardDel, _ := boolField(params, "hard_delete")
		if v.a.p.Bridge != nil && hardDel {
			if err := v.a.p.Bridge.DeleteVivariumCage(cur.ID); err != nil {
				return nil, err
			}
		} else if hardDel {
			nextCages := make([]tools.VivariumCage, 0, len(cages)-1)
			nextCages = append(nextCages, cages[:idx]...)
			nextCages = append(nextCages, cages[idx+1:]...)
			if err := v.saveCages(nextCages); err != nil {
				return nil, err
			}
		} else {
			archived := cloneVivariumCage(cur)
			archived.Status = "archived"
			archived.UpdatedAt = time.Now().Format("2006-01-02 15:04")
			if v.a.p.Bridge != nil {
				if _, err := v.a.p.Bridge.UpsertVivariumCage(archived); err != nil {
					return nil, err
				}
			} else if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{archived},
			}); err != nil {
				return nil, err
			}
		}
		v.a.notifyWorkspaceMutated("vivarium", cur.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Archived/deleted cage %s", firstNonEmptyStr(cur.CageCode, cur.ID)),
			AffectedIDs: []string{cur.ID},
		}, nil

	case "vivarium.split":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing parent cage id")
		}
		splitM, _ := intField(params, "_split_male", "male_count", "split_male")
		splitF, _ := intField(params, "_split_female", "female_count", "split_female")
		overrideGroup := strField(params, "group", "treatment_group", "cohort")
		var child tools.VivariumCage
		if v.a.p.Bridge != nil {
			var err error
			child, err = v.a.p.Bridge.SplitVivariumCage(ids[0], splitM, splitF)
			if err != nil {
				return nil, err
			}
			if overrideGroup != "" && child.Group != overrideGroup {
				child.Group = overrideGroup
				if updated, uErr := v.a.p.Bridge.UpsertVivariumCage(child); uErr == nil {
					child = updated
				}
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			_, parentOrig, ok := findCageByIDOrCode(cages, ids[0])
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
			}
			occ := make([]string, 0, len(cages))
			for _, cg := range cages {
				if cg.RackPos != "" {
					occ = append(occ, cg.RackPos)
				}
			}
			childCode := strField(params, "new_cage_code")
			if childCode == "" {
				childCode = fmt.Sprintf("%s-S%d", firstNonEmptyStr(parentOrig.CageCode, parentOrig.ID), len(cages)+1)
			}
			updIn, childIn, sErr := vivarium.ComputeSplitWithOccupied(vivariumCageEngineInput(parentOrig), childCode, splitM, splitF, occ, time.Now())
			if sErr != nil {
				return nil, sErr
			}
			parent := cloneVivariumCage(parentOrig)
			parent.MaleCount = updIn.MaleCount
			parent.FemaleCount = updIn.FemaleCount
			child = cloneVivariumCage(parentOrig)
			child.ID = childIn.ID
			child.CageCode = childIn.CageCode
			child.RackPos = firstNonEmptyStr(strField(params, "rack_pos"), childIn.RackPos)
			if rm := strField(params, "room"); rm != "" {
				child.Room = rm
			}
			if overrideGroup != "" {
				child.Group = overrideGroup
			}
			child.MaleCount = childIn.MaleCount
			child.FemaleCount = childIn.FemaleCount
			child.Status = childIn.Status
			child.Milestones = append([]vivarium.Milestone(nil), childIn.Milestones...)
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{parent, child},
			}); err != nil {
				return nil, err
			}
		}
		v.a.notifyWorkspaceMutated("vivarium", child.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Split new cage %s (%dM/%dF)", child.CageCode, child.MaleCount, child.FemaleCount),
			AffectedIDs: []string{ids[0], child.ID},
			Data:        map[string]any{"child_cage": child},
		}, nil

	case "vivarium.plan_batch":
		tpl := tools.VivariumCage{Status: "active"}
		applyVivariumParams(&tpl, params)
		totalMales, _ := intField(params, "total_males", "male_count")
		totalFemales, _ := intField(params, "total_females", "female_count")
		totalCount, _ := intField(params, "_total_count", "total_count", "count")
		if totalCount <= 0 {
			totalCount = totalMales + totalFemales
		}
		tpl.MaleCount = totalMales
		tpl.FemaleCount = totalFemales
		if tpl.Species == "" {
			tpl.Species = labsticker.SuggestAnimalID(tpl.Strain)
		}
		var created []tools.VivariumCage
		var plan vivarium.BatchCagePlan
		var err error
		if v.a.p.Bridge != nil {
			plan, created, err = v.a.p.Bridge.PlanGB14925BatchCages(tpl, totalCount, true)
			if err != nil {
				return nil, err
			}
		} else {
			cages, lErr := v.listCagesReadOnly()
			if lErr != nil {
				return nil, lErr
			}
			occRacks, occCodes := make([]string, 0, len(cages)), make([]string, 0, len(cages))
			for _, cg := range cages {
				occRacks = append(occRacks, cg.RackPos)
				occCodes = append(occCodes, cg.CageCode)
			}
			plan, err = vivarium.PlanGB14925BatchCagesWithCodes(vivariumCageEngineInput(tpl), totalCount, occRacks, occCodes)
			if err != nil {
				return nil, err
			}
			nowStr := time.Now().Format("2006-01-02 15:04")
			for _, cgIn := range plan.Cages {
				cg := tpl
				cg.ID = cgIn.ID
				cg.CageCode = cgIn.CageCode
				cg.RackPos = cgIn.RackPos
				cg.MaleCount = cgIn.MaleCount
				cg.FemaleCount = cgIn.FemaleCount
				cg.Status = cgIn.Status
				cg.UpdatedAt = nowStr
				created = append(created, cg)
			}
			if len(created) <= 16 {
				if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
					UpsertCages: created,
				}); err != nil {
					return nil, err
				}
			} else {
				nextCages := append(append([]tools.VivariumCage(nil), cages...), created...)
				if err := v.saveCages(nextCages); err != nil {
					return nil, err
				}
			}
		}
		aff := make([]string, 0, len(created))
		for _, cg := range created {
			aff = append(aff, cg.ID)
		}
		v.a.notifyWorkspaceMutated("vivarium", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Created %d GB 14925 cages (%d animals)", len(created), plan.TotalCount),
			AffectedIDs: aff,
			Data:        map[string]any{"plan": plan, "cages": created},
		}, nil

	case "vivarium.weigh":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing cage id")
		}
		weightsMap := map[int]float64{}
		if rawW, ok := params["weights"].(map[string]any); ok {
			for k, val := range rawW {
				idxStr := strings.TrimPrefix(strings.TrimSpace(k), "#")
				aIdx, err := strconv.Atoi(idxStr)
				if err != nil || aIdx <= 0 {
					continue
				}
				if f, ok := floatField(map[string]any{"v": val}, "v"); ok && f > 0 {
					weightsMap[aIdx] = f
				}
			}
		}
		avgW, _ := floatField(params, "weight_g", "avg_weight_g")
		note := strField(params, "notes", "note")
		var updated tools.VivariumCage
		if v.a.p.Bridge != nil {
			var err error
			updated, err = v.a.p.Bridge.RecordVivariumWeigh(ids[0], weightsMap, avgW, note)
			if err != nil {
				return nil, err
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			_, cgOrig, ok := findCageByIDOrCode(cages, ids[0])
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
			}
			cg := cloneVivariumCage(cgOrig)
			today := firstNonEmptyStr(strField(params, "date"), time.Now().Format("2006-01-02"))
			nowStr := time.Now().Format("2006-01-02 15:04")
			if len(weightsMap) > 0 {
				byIdx := map[int]vivarium.IndividualWeight{}
				for _, iw := range cg.IndividualWeights {
					byIdx[iw.AnimalIndex] = iw
				}
				for aIdx, wt := range weightsMap {
					iw := byIdx[aIdx]
					iw.AnimalIndex = aIdx
					iw.AnimalID = fmt.Sprintf("#%d", aIdx)
					if iw.BaselineG <= 0 {
						iw.BaselineG = wt
					}
					iw.CurrentG = math.Round(wt*10) / 10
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
				cg.IndividualWeights = nil
				for _, k := range keys {
					cg.IndividualWeights = append(cg.IndividualWeights, byIdx[k])
					sum += byIdx[k].CurrentG
					cnt++
				}
				if avgW <= 0 && cnt > 0 {
					avgW = math.Round((sum/float64(cnt))*10) / 10
				}
			}
			if avgW <= 0 {
				return nil, fmt.Errorf("[INVALID_ARGS] vivarium.weigh requires weight_g or weights")
			}
			cg.WeightG = math.Round(avgW*10) / 10
			cg.WeightHistory = append(cg.WeightHistory, tools.WeightEntry{Date: today, WeightG: cg.WeightG, Note: note})
			cg.UpdatedAt = nowStr
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{cg},
			}); err != nil {
				return nil, err
			}
			updated = cg
		}
		v.a.notifyWorkspaceMutated("vivarium", updated.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Recorded weight %.1fg for %s", updated.WeightG, updated.CageCode),
			AffectedIDs: []string{updated.ID},
			Data:        map[string]any{"cage": updated, "welfare": tools.VivariumWelfareReport(updated)},
		}, nil

	case "vivarium.attrition":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing cage id")
		}
		cause := vivarium.AttritionCause(firstNonEmptyStr(strField(params, "cause", "reason"), string(vivarium.AttritionNatural)))
		dateYMD := firstNonEmptyStr(strField(params, "date", "date_ymd"), time.Now().Format("2006-01-02"))
		sex := strings.ToUpper(strField(params, "sex"))
		note := strField(params, "notes", "note")
		animalIDs := stringSliceField(params, "animal_ids", "animal_id")
		effCount := 1
		if c, hasC := intField(params, "count"); hasC {
			if c <= 0 {
				return nil, fmt.Errorf("[INVALID_ARGS] vivarium.attrition count must be positive")
			}
			effCount = c
		} else if len(animalIDs) > 0 {
			effCount = len(animalIDs)
		}
		records := make([]vivarium.AttritionRecord, effCount)
		baseNano := time.Now().UnixNano()
		nowStamp := time.Now().Format("2006-01-02 15:04")
		for i := 0; i < effCount; i++ {
			aid := ""
			if i < len(animalIDs) {
				aid = animalIDs[i]
			} else if len(animalIDs) == 1 && effCount == 1 {
				aid = animalIDs[0]
			}
			records[i] = vivarium.AttritionRecord{
				ID:        fmt.Sprintf("att-%d-%d", baseNano, i),
				DateYMD:   dateYMD,
				Cause:     cause,
				Sex:       sex,
				AnimalID:  aid,
				Note:      note,
				CreatedAt: nowStamp,
			}
		}
		var updated tools.VivariumCage
		if v.a.p.Bridge != nil {
			for _, rec := range records {
				var err error
				updated, err = v.a.p.Bridge.RecordVivariumAttrition(ids[0], rec)
				if err != nil {
					return nil, err
				}
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			_, cgOrig, ok := findCageByIDOrCode(cages, ids[0])
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
			}
			cg := cloneVivariumCage(cgOrig)
			if cg.TotalAnimals() < effCount {
				return nil, fmt.Errorf("[INVALID_STATE] cage %s only has %d animal(s), cannot record attrition of %d", cg.CageCode, cg.TotalAnimals(), effCount)
			}
			for _, rec := range records {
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
			}
			if cg.TotalAnimals() == 0 {
				cg.Status = "archived"
			}
			cg.UpdatedAt = nowStamp
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{cg},
			}); err != nil {
				return nil, err
			}
			updated = cg
		}
		v.a.notifyWorkspaceMutated("vivarium", updated.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Recorded attrition of %d on %s (remaining %d)", effCount, updated.CageCode, updated.TotalAnimals()),
			AffectedIDs: []string{updated.ID},
			Data:        map[string]any{"cage": updated, "attrition_count": effCount},
		}, nil

	case "vivarium.apply_template":
		tpl, tErr := resolveVivariumTemplate(strField(params, "template", "name"))
		if tErr != nil {
			return nil, tErr
		}
		startDate := firstNonEmptyStr(strField(params, "start_date", "date"), time.Now().Format("2006-01-02"))
		var count int
		if v.a.p.Bridge != nil {
			var err error
			count, err = v.a.p.Bridge.ApplyVivariumTemplate(ids, tpl, startDate)
			if err != nil {
				return nil, err
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			var idxs []int
			var ins []vivarium.CageInput
			for _, id := range ids {
				if i, cg, ok := findCageByIDOrCode(cages, id); ok {
					idxs = append(idxs, i)
					ins = append(ins, vivariumCageEngineInput(cg))
				}
			}
			if len(ins) == 0 {
				return nil, fmt.Errorf("[NOT_FOUND] no matching cages")
			}
			upd, err := vivarium.ApplyScheduleTemplate(ins, tpl, startDate)
			if err != nil {
				return nil, err
			}
			changed := make([]tools.VivariumCage, 0, len(idxs))
			for k, ci := range idxs {
				cg := cloneVivariumCage(cages[ci])
				cg.Milestones = upd[k].Milestones
				changed = append(changed, cg)
			}
			if len(changed) <= 16 {
				if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{UpsertCages: changed}); err != nil {
					return nil, err
				}
			} else {
				nextCages := append([]tools.VivariumCage(nil), cages...)
				for k, ci := range idxs {
					nextCages[ci] = changed[k]
				}
				if err := v.saveCages(nextCages); err != nil {
					return nil, err
				}
			}
			count = len(idxs)
		}
		v.a.notifyWorkspaceMutated("vivarium", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Applied template %q to %d cage(s)", tpl.Name, count),
			AffectedIDs: ids,
		}, nil

	case "vivarium.shift_milestones":
		delta, _ := intField(params, "delta_days", "days")
		var shifted int
		if v.a.p.Bridge != nil {
			var err error
			shifted, err = v.a.p.Bridge.ShiftVivariumMilestones(ids, delta)
			if err != nil {
				return nil, err
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			var idxs []int
			var ins []vivarium.CageInput
			for _, id := range ids {
				if i, cg, ok := findCageByIDOrCode(cages, id); ok {
					idxs = append(idxs, i)
					ins = append(ins, vivariumCageEngineInput(cg))
				}
			}
			upd, err := vivarium.ShiftCageMilestones(ins, delta)
			if err != nil {
				return nil, err
			}
			changed := make([]tools.VivariumCage, 0, len(idxs))
			for k, ci := range idxs {
				for j := range upd[k].Milestones {
					if j < len(cages[ci].Milestones) && upd[k].Milestones[j].DateYMD != cages[ci].Milestones[j].DateYMD {
						shifted++
					}
				}
				cg := cloneVivariumCage(cages[ci])
				cg.Milestones = upd[k].Milestones
				changed = append(changed, cg)
			}
			if len(changed) <= 16 {
				if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{UpsertCages: changed}); err != nil {
					return nil, err
				}
			} else {
				nextCages := append([]tools.VivariumCage(nil), cages...)
				for k, ci := range idxs {
					nextCages[ci] = changed[k]
				}
				if err := v.saveCages(nextCages); err != nil {
					return nil, err
				}
			}
		}
		v.a.notifyWorkspaceMutated("vivarium", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Shifted %d milestone(s) by %+dd", shifted, delta),
			AffectedIDs: ids,
			Data:        map[string]any{"shifted": shifted},
		}, nil

	case "vivarium.toggle_milestone":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing cage id")
		}
		msID := strField(params, "milestone_id", "id")
		msTitle := strField(params, "title")
		var label string
		var done bool
		if v.a.p.Bridge != nil && msID != "" {
			var err error
			label, done, err = v.a.p.Bridge.ToggleVivariumMilestone(ids[0], msID)
			if err != nil {
				return nil, err
			}
		} else {
			cages, err := v.listCagesReadOnly()
			if err != nil {
				return nil, err
			}
			_, cgOrig, ok := findCageByIDOrCode(cages, ids[0])
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", ids[0])
			}
			cg := cloneVivariumCage(cgOrig)
			found := false
			for j := range cg.Milestones {
				ms := &cg.Milestones[j]
				if (msID != "" && ms.ID == msID) || (msID == "" && msTitle != "" && strings.EqualFold(ms.Title, msTitle)) {
					if explicit, has := boolField(params, "done"); has {
						ms.Done = explicit
					} else {
						ms.Done = !ms.Done
					}
					if ms.Done {
						ms.DoneAt = time.Now().Format("2006-01-02")
					} else {
						ms.DoneAt = ""
					}
					label = firstNonEmptyStr(ms.Title, ms.ID)
					done = ms.Done
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("[NOT_FOUND] milestone %q not found on cage %s", firstNonEmptyStr(msID, msTitle), ids[0])
			}
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertCages: []tools.VivariumCage{cg},
			}); err != nil {
				return nil, err
			}
		}
		v.a.notifyWorkspaceMutated("vivarium", ids[0])
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Milestone %q done=%v", label, done),
			AffectedIDs: []string{ids[0]},
			Data:        map[string]any{"title": label, "done": done},
		}, nil

	case "vivarium.assign_experiment":
		ref := strField(params, "experiment_ref", "experiment", "doc")
		status := strField(params, "status")
		cages, err := v.listCagesReadOnly()
		if err != nil {
			return nil, err
		}
		var aff []string
		var changed []tools.VivariumCage
		var changedIdxs []int
		nowStr := time.Now().Format("2006-01-02 15:04")
		for _, id := range ids {
			if idx, cgOrig, ok := findCageByIDOrCode(cages, id); ok {
				cg := cloneVivariumCage(cgOrig)
				cg.ExperimentRef = ref
				if status != "" {
					cg.Status = status
				} else if cg.Status == "active" {
					cg.Status = "in_study"
				}
				cg.UpdatedAt = nowStr
				aff = append(aff, cg.ID)
				changed = append(changed, cg)
				changedIdxs = append(changedIdxs, idx)
			}
		}
		if len(aff) == 0 {
			return nil, fmt.Errorf("[NOT_FOUND] no matching cages found")
		}
		if v.a.p.Bridge == nil && len(changed) <= 16 {
			if err := appendCanonicalPantryDelta(v.a.p.vaultRoot(), canonicalPantryDelta{UpsertCages: changed}); err != nil {
				return nil, err
			}
		} else {
			nextCages := append([]tools.VivariumCage(nil), cages...)
			for k, idx := range changedIdxs {
				nextCages[idx] = changed[k]
			}
			if err := v.saveCages(nextCages); err != nil {
				return nil, err
			}
		}
		v.a.notifyWorkspaceMutated("vivarium", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Assigned %d cage(s) to %s", len(aff), ref),
			AffectedIDs: aff,
		}, nil

	case "vivarium.harvest_to_cryobox":
		tissues := stringSliceField(params, "_tissues", "tissues", "tissue")
		if len(tissues) == 0 {
			tissues = []string{"组织样本"}
		}
		boxID := strField(params, "box_id", "boxId")
		animalMap := map[string][]int{}
		if sub := stringSliceField(params, "_sub_slice"); len(sub) > 0 && len(ids) > 0 {
			var idxs []int
			for _, s := range sub {
				if n, err := strconv.Atoi(strings.TrimPrefix(s, "#")); err == nil && n > 0 {
					idxs = append(idxs, n)
				}
			}
			if len(idxs) > 0 {
				animalMap[ids[0]] = idxs
			}
		}
		var refs []vivarium.HarvestCryoRef
		if v.a.p.Bridge != nil {
			var err error
			refs, err = v.a.p.Bridge.HarvestVivariumToCryoBox(ids, animalMap, tissues, boxID)
			if err != nil {
				return nil, err
			}
		} else {
			var err error
			refs, err = v.headlessHarvestToCryoBox(ids, animalMap, tissues, boxID)
			if err != nil {
				return nil, err
			}
		}
		aff := make([]string, 0, len(refs))
		for _, r := range refs {
			aff = append(aff, r.ItemID)
		}
		v.a.notifyWorkspaceMutated("vivarium", strings.Join(ids, ","))
		v.a.notifyWorkspaceMutated("pantry", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Harvested %d tube(s) into cryobox", len(refs)),
			AffectedIDs: aff,
			Data:        map[string]any{"harvest_refs": refs},
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported vivarium action %q", prepared.Action)
}

func (v *vivariumAdapter) headlessHarvestToCryoBox(cageIDs []string, animalMap map[string][]int, tissues []string, targetBoxID string) ([]vivarium.HarvestCryoRef, error) {
	st, err := loadCanonicalPantryStore(v.a.p.vaultRoot())
	if err != nil {
		return nil, err
	}
	var box tools.PantryBox
	hasBox := false
	for _, bx := range st.Boxes {
		if targetBoxID != "" && bx.ID == targetBoxID {
			box = bx
			hasBox = true
			break
		}
	}
	if !hasBox && targetBoxID == "" {
		for _, bx := range st.Boxes {
			if bx.ZoneKey == "-80" || bx.ZoneKey == "-196" {
				box = bx
				hasBox = true
				break
			}
		}
	}
	if !hasBox {
		spec := tools.LookupPantryBoxSpec(tools.BoxCryo9x9)
		box = tools.PantryBox{
			ID:      fmt.Sprintf("box-%d", time.Now().UnixNano()%1000000),
			Name:    "动物取材冻存盒",
			Kind:    tools.BoxCryo9x9,
			ZoneKey: "-80",
			Rows:    spec.DefaultRows,
			Cols:    spec.DefaultCols,
		}
		st.Boxes = append(st.Boxes, box)
	}
	var occ []vivarium.ExistingSlotItem
	for _, m := range st.Meta {
		if m.BoxID != box.ID {
			continue
		}
		for _, sl := range tools.ItemBoxSlots(m) {
			occ = append(occ, vivarium.ExistingSlotItem{BoxID: box.ID, Slot: sl})
		}
	}
	boxSpec := vivarium.CryoBoxSpec{ID: box.ID, Name: box.Name, Rows: box.Rows, Cols: box.Cols}
	var allRefs []vivarium.HarvestCryoRef
	for _, cid := range cageIDs {
		idx, cg, ok := findCageByIDOrCode(st.Vivarium, cid)
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] vivarium cage %q not found", cid)
		}
		aIdxs := animalMap[cg.ID]
		if len(aIdxs) == 0 {
			aIdxs = animalMap[cid]
		}
		if len(aIdxs) == 0 {
			n := max(1, cg.TotalAnimals())
			aIdxs = make([]int, n)
			for i := 0; i < n; i++ {
				aIdxs[i] = i + 1
			}
		}
		refs, aErr := vivarium.AllocateHarvestCryoSlots(vivariumCageEngineInput(cg), aIdxs, tissues, boxSpec, occ)
		if aErr != nil {
			return nil, aErr
		}
		nowRFC := time.Now().UTC().Format(time.RFC3339)
		for i := range refs {
			r := &refs[i]
			itemID := fmt.Sprintf("pantry-%d-%d", time.Now().UnixMilli(), len(st.Items)+1)
			r.ItemID = itemID
			loc := tools.FormatBoxLocation(box.ZoneKey, box.Name, r.BoxSlot)
			st.Items = append(st.Items, derivePantryItemStatus(runs.PantryItem{
				ID:          itemID,
				LabelCode:   nextCanonicalLabelCode(st.Items),
				Name:        r.ItemName,
				Location:    loc,
				PurchasedOn: r.HarvestedOn,
				Revision:    1,
				CreatedAt:   nowRFC,
				UpdatedAt:   nowRFC,
			}, time.Now()))
			st.Meta[itemID] = tools.PantryItemMeta{
				ItemType:     "biosample",
				SampleKind:   "tissue",
				VesselID:     labsticker.VesselCryovial2,
				BoxID:        box.ID,
				BoxSlot:      r.BoxSlot,
				BoxSlots:     []string{r.BoxSlot},
				FrozenOn:     r.HarvestedOn,
				RemainingQty: 1,
				QtyUnit:      "管",
				Notes:        fmt.Sprintf("%s\n来源 @cage.%s %s · %s", vivarium.FormatTraceLine(*r), r.SourceCageCode, r.SourceAnimalID, r.TissueType),
			}
			st.Vivarium[idx].HarvestRefs = append(st.Vivarium[idx].HarvestRefs, *r)
			occ = append(occ, vivarium.ExistingSlotItem{BoxID: box.ID, Slot: r.BoxSlot})
			allRefs = append(allRefs, *r)
		}
	}
	if err := saveCanonicalPantryStore(v.a.p.vaultRoot(), st); err != nil {
		return nil, err
	}
	return allRefs, nil
}

func resolveVivariumTemplate(name string) (vivarium.ScheduleTemplate, error) {
	tpls := vivarium.BuiltinScheduleTemplates()
	want := strings.ToLower(strings.TrimSpace(name))
	if want != "" {
		// 1. Exact ID or exact Name match first.
		for _, t := range tpls {
			if strings.EqualFold(t.ID, want) || strings.EqualFold(t.Name, want) {
				return t, nil
			}
		}
		// 2. Unambiguous single substring match on ID or Name (e.g. "tumor" -> "14d-tumor").
		var matches []vivarium.ScheduleTemplate
		for _, t := range tpls {
			if strings.Contains(strings.ToLower(t.ID), want) || strings.Contains(strings.ToLower(t.Name), want) {
				matches = append(matches, t)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			mNames := make([]string, len(matches))
			for i, t := range matches {
				mNames[i] = fmt.Sprintf("%s (%s)", t.ID, t.Name)
			}
			return vivarium.ScheduleTemplate{}, fmt.Errorf("[AMBIGUOUS] vivarium schedule template %q matched multiple templates (%s) | hint: specify exact template ID", name, strings.Join(mNames, ", "))
		}
	}
	avail := make([]string, 0, len(tpls))
	for _, t := range tpls {
		avail = append(avail, fmt.Sprintf("%s (%s)", t.ID, t.Name))
	}
	return vivarium.ScheduleTemplate{}, fmt.Errorf("[NOT_FOUND] vivarium schedule template %q not found | hint: available templates are %s", name, strings.Join(avail, ", "))
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
