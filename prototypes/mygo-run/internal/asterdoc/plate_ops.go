package asterdoc

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// PlateAnnotationResult describes the exact AsterML updates emitted by
// ApplyUnifiedPlateAnnotation so both direct-source hosts and Rust-Core
// command hosts can apply the mutation deterministically.
type PlateAnnotationResult struct {
	PlateProps           map[string]any
	NewGroupModule       map[string]any
	UpdateGroupTableID   string
	UpdateGroupTableStep string
	UpdateGroupTableRows []any
	PreferredColorBy     string
	PreferredFactorKey   string
	AppliedSummary       string
}

// ApplyUnifiedPlateAnnotation interprets a single researcher input string
// (plain treatment/sample/QC label, `样本:...`, `角色:...`, or orthogonal `维度:值` / gradient `浓度:100/2 uM`)
// over selectedWells and deterministically recomputes technical replicates.
func ApplyUnifiedPlateAnnotation(doc *Document, plate *Plate, wells []string, rawInput string) (PlateAnnotationResult, error) {
	if plate == nil {
		return PlateAnnotationResult{}, fmt.Errorf("未找到目标孔板模块")
	}
	trimmed := strings.TrimSpace(rawInput)
	if trimmed == "" {
		return PlateAnnotationResult{}, fmt.Errorf("请输入处理、基因或样本名称")
	}
	if len(wells) == 0 {
		return PlateAnnotationResult{}, fmt.Errorf("请先框选或点击要标注的孔位")
	}
	geometry, ok := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
	if !ok {
		return PlateAnnotationResult{}, fmt.Errorf("容器规格 %d 未注册", plate.Format)
	}
	topo := strings.TrimSpace(plate.Topology)
	if topo == "" {
		topo = "plate"
	}

	selected := make([]string, 0, len(wells))
	seenSel := map[string]bool{}
	for _, w := range wells {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw == "" || seenSel[nw] {
			continue
		}
		if !ValidPlateWell(nw, topo, geometry.Rows, geometry.Columns) {
			return PlateAnnotationResult{}, fmt.Errorf("孔位 %q 超出 %dx%d 范围", nw, geometry.Rows, geometry.Columns)
		}
		seenSel[nw] = true
		selected = append(selected, nw)
	}
	sort.Slice(selected, func(i, j int) bool {
		return wellLess(geometry, selected[i], selected[j])
	})

	outGroups := copyWellGroupsMap(plate.Groups)
	outSamples := copyStringMap(plate.Samples)
	outRoles := copyStringMap(plate.Roles)
	outFactors := copyNestedFactorMap(plate.Factors)

	var res PlateAnnotationResult

	ensureAssignedGroup := func(defaultLabel, inferredRole string) {
		var needGroup []string
		wellOwner := invertGroupsMap(outGroups)
		for _, w := range selected {
			if wellOwner[w] == "" {
				needGroup = append(needGroup, w)
			}
		}
		if len(needGroup) == 0 {
			return
		}
		gid := firstExistingGroupID(plate, doc)
		if gid == "" {
			gid = createGroupInResult(doc, defaultLabel, inferredRole, &res)
		}
		outGroups[gid] = appendSortedUnique(outGroups[gid], needGroup...)
	}

	prefix, rest, hasColon := splitAnnotationPrefix(trimmed)
	if hasColon {
		pLow := strings.ToLower(prefix)
		switch {
		case pLow == "样本" || pLow == "sample":
			tokens := splitAnnotationTokens(rest)
			if len(tokens) == 0 {
				return PlateAnnotationResult{}, fmt.Errorf("请填写样本名称")
			}
			ensureAssignedGroup("常规样本", "sample")
			for i, w := range selected {
				sid := tokens[0]
				if len(tokens) > 1 {
					sid = tokens[i%len(tokens)]
				}
				outSamples[w] = sid
			}
			res.PreferredColorBy = "sample"
			res.AppliedSummary = fmt.Sprintf("样本已标至 %d 孔", len(selected))

		case pLow == "角色" || pLow == "role":
			roleCode := canonicalRoleAlias(rest)
			if roleCode == "" {
				return PlateAnnotationResult{}, fmt.Errorf("未知孔角色 %q（支持 空白/NTC/标准品/阳性对照/阴性对照/常规样本）", rest)
			}
			ensureAssignedGroup(plateui.RoleLabel(roleCode), inferredGroupRoleForWellRole(roleCode))
			for _, w := range selected {
				if roleCode == "sample" {
					delete(outRoles, w)
				} else {
					outRoles[w] = roleCode
				}
			}
			res.PreferredColorBy = "role"
			res.AppliedSummary = fmt.Sprintf("孔角色 %s 已标至 %d 孔", plateui.RoleLabel(roleCode), len(selected))

		default:
			dim := strings.TrimSpace(prefix)
			if dim == "" {
				return PlateAnnotationResult{}, fmt.Errorf("叠加维度名不能为空")
			}
			ensureAssignedGroup("实验组", "treatment")
			if outFactors[dim] == nil {
				outFactors[dim] = map[string]string{}
			}
			valSpec := strings.TrimSpace(rest)
			if valSpec == "" {
				for _, w := range selected {
					delete(outFactors[dim], w)
				}
				if len(outFactors[dim]) == 0 {
					delete(outFactors, dim)
				}
			} else if gradVals, ok := expandGradientTokens(valSpec, len(selected)); ok {
				for i, w := range selected {
					outFactors[dim][w] = gradVals[i]
				}
			} else {
				tokens := splitAnnotationTokens(valSpec)
				for i, w := range selected {
					val := valSpec
					if len(tokens) > 1 {
						val = tokens[i%len(tokens)]
					}
					outFactors[dim][w] = val
				}
			}
			res.PreferredColorBy = "factor"
			res.PreferredFactorKey = dim
			res.AppliedSummary = fmt.Sprintf("已叠加 %s 到 %d 孔", dim, len(selected))
		}
	} else if gradVals, ok := expandGradientTokens(trimmed, len(selected)); ok {
		gid := resolveGroupMatch(doc, plate, trimmed)
		if gid == "" {
			gid = createGroupInResult(doc, trimmed, "treatment", &res)
		}
		if outFactors["梯度浓度"] == nil {
			outFactors["梯度浓度"] = map[string]string{}
		}
		for g, ws := range outGroups {
			outGroups[g] = removeWellsFromList(ws, selected)
		}
		outGroups[gid] = appendSortedUnique(outGroups[gid], selected...)
		for i, w := range selected {
			outSamples[w] = gradVals[i]
			outFactors["梯度浓度"][w] = gradVals[i]
			delete(outRoles, w)
		}
		res.PreferredColorBy = "group"
		res.AppliedSummary = fmt.Sprintf("已为 %d 孔生成梯度稀释（%s）", len(selected), trimmed)
	} else {
		qcRole := canonicalRoleAlias(trimmed)
		if qcRole == "sample" {
			qcRole = ""
		}
		gid := resolveGroupMatch(doc, plate, trimmed)
		var matchedGroup *GroupInfo
		if doc != nil && gid != "" {
			for _, g := range doc.GroupList() {
				if strings.EqualFold(g.ID, gid) {
					gg := g
					matchedGroup = &gg
					break
				}
			}
		}
		if gid == "" {
			gid = createGroupInResult(doc, trimmed, inferredGroupRoleForWellRole(qcRole), &res)
		}
		if qcRole == "" && doc != nil {
			for _, g := range doc.GroupList() {
				if g.ID == gid {
					switch strings.ToLower(strings.TrimSpace(g.Role)) {
					case "blank":
						qcRole = "blank"
					case "control", "vehicle":
						qcRole = "vehicle"
					case "positive_control", "negative_control", "standard", "ntc":
						qcRole = strings.ToLower(strings.TrimSpace(g.Role))
					case "treatment":
						qcRole = "sample"
					}
					break
				}
			}
		}
		for g, ws := range outGroups {
			outGroups[g] = removeWellsFromList(ws, selected)
		}
		outGroups[gid] = appendSortedUnique(outGroups[gid], selected...)
		if matchedGroup != nil {
			tech := matchedGroup.TechnicalRepeats
			if tech <= 0 {
				tech = 3
			}
			factorSigs := factorSignatureMap(outFactors)
			selectedSet := map[string]bool{}
			for _, w := range selected {
				selectedSet[w] = true
			}
			existingWells := []string{}
			for _, rawW := range outGroups[gid] {
				if nw := strings.ToUpper(strings.TrimSpace(rawW)); nw != "" && !selectedSet[nw] {
					existingWells = append(existingWells, nw)
				}
			}
			sort.Slice(existingWells, func(i, j int) bool { return wellLess(geometry, existingWells[i], existingWells[j]) })
			validSID := func(sid string) bool {
				return sid != "" && sid != gid && (matchedGroup.Name == "" || !strings.EqualFold(sid, matchedGroup.Name))
			}
			claimed := map[string]bool{}
			for _, ew := range existingWells {
				claimed[strings.TrimSpace(outSamples[ew])] = true
			}
			// Group selected wells by factor signature (uniform case is a single bucket).
			var sigOrder []string
			bySig := map[string][]string{}
			for _, w := range selected {
				sig := factorSigs[w]
				if _, ok := bySig[sig]; !ok {
					sigOrder = append(sigOrder, sig)
				}
				bySig[sig] = append(bySig[sig], w)
			}
			for _, sig := range sigOrder {
				sigWells := bySig[sig]
				idx := 0
				// Complete incomplete existing non-selected units for this factor signature.
				counts := map[string]int{}
				var unitOrder []string
				for _, ew := range existingWells {
					sid := strings.TrimSpace(outSamples[ew])
					if !validSID(sid) || factorSigs[ew] != sig {
						continue
					}
					if counts[sid] == 0 {
						unitOrder = append(unitOrder, sid)
					}
					counts[sid]++
				}
				for _, sid := range unitOrder {
					for counts[sid] < tech && idx < len(sigWells) {
						outSamples[sigWells[idx]] = sid
						counts[sid]++
						idx++
					}
				}
				// Allocate new canonical units, tech wells each.
				for idx < len(sigWells) {
					n := 1
					var cand string
					for {
						cand = fmt.Sprintf("%s-%d", gid, n)
						if !claimed[cand] {
							break
						}
						n++
					}
					claimed[cand] = true
					for k := 0; k < tech && idx < len(sigWells); k++ {
						outSamples[sigWells[idx]] = cand
						idx++
					}
				}
			}
		} else {
			for _, w := range selected {
				outSamples[w] = trimmed
			}
		}
		for _, w := range selected {
			if qcRole != "" {
				outRoles[w] = qcRole
			} else {
				delete(outRoles, w)
			}
		}
		res.PreferredColorBy = "group"
		res.AppliedSummary = fmt.Sprintf("已将 %d 孔标注为 %s（自动生成复孔）", len(selected), trimmed)
	}

	outReplicates := recomputePlateReplicates(geometry, outSamples, outFactors)
	res.PlateProps = map[string]any{
		"groups":     outGroups,
		"samples":    outSamples,
		"replicates": outReplicates,
		"roles":      outRoles,
		"factors":    outFactors,
	}
	return res, nil
}

// AppendPlateAnnotation overlays an additional tag onto existing well labels
// (e.g. `WT` + `GAPDH` -> `WT · GAPDH`) without requiring `dim:val` colon
// syntax, updating structural groups, orthogonal factors and replicates cleanly.
func AppendPlateAnnotation(doc *Document, plate *Plate, wells []string, extraTag string) (PlateAnnotationResult, error) {
	if plate == nil {
		return PlateAnnotationResult{}, fmt.Errorf("未找到目标孔板模块")
	}
	extra := strings.TrimSpace(extraTag)
	if extra == "" {
		return PlateAnnotationResult{}, fmt.Errorf("请输入要追加叠加的标签名称")
	}
	if prefix, _, hasColon := splitAnnotationPrefix(extra); hasColon && prefix != "" {
		return ApplyUnifiedPlateAnnotation(doc, plate, wells, extra)
	}
	geometry, ok := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
	if !ok {
		return PlateAnnotationResult{}, fmt.Errorf("容器规格 %d 未注册", plate.Format)
	}
	topo := strings.TrimSpace(plate.Topology)
	if topo == "" {
		topo = "plate"
	}
	var selected []string
	seenSel := map[string]bool{}
	for _, w := range wells {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw == "" || seenSel[nw] {
			continue
		}
		if !ValidPlateWell(nw, topo, geometry.Rows, geometry.Columns) {
			return PlateAnnotationResult{}, fmt.Errorf("孔位 %q 超出 %dx%d 范围", nw, geometry.Rows, geometry.Columns)
		}
		seenSel[nw] = true
		selected = append(selected, nw)
	}
	if len(selected) == 0 {
		return PlateAnnotationResult{}, fmt.Errorf("请先框选或点击要叠加标注的孔位")
	}
	sort.Slice(selected, func(i, j int) bool {
		return wellLess(geometry, selected[i], selected[j])
	})

	outGroups := copyWellGroupsMap(plate.Groups)
	outSamples := copyStringMap(plate.Samples)
	outRoles := copyStringMap(plate.Roles)
	outFactors := copyNestedFactorMap(plate.Factors)
	wellOwner := invertGroupsMap(outGroups)
	groupLabels := PlateGroupLabelMap(doc)

	gradVals, isGrad := expandGradientTokens(extra, len(selected))
	if outFactors["追加标签"] == nil {
		outFactors["追加标签"] = map[string]string{}
	}

	var res PlateAnnotationResult
	createdGroups := map[string]string{}
	for i, w := range selected {
		tag := extra
		if isGrad {
			tag = gradVals[i]
		}
		existing := strings.TrimSpace(outSamples[w])
		if existing == "" {
			if ownerGID := wellOwner[w]; ownerGID != "" {
				existing = firstNonEmpty(groupLabels[ownerGID], ownerGID)
			}
		}
		combined := tag
		if existing != "" {
			already := false
			for _, part := range strings.Split(existing, "·") {
				if strings.EqualFold(strings.TrimSpace(part), tag) {
					already = true
					break
				}
			}
			if already {
				combined = existing
			} else {
				combined = existing + " · " + tag
			}
		}
		outSamples[w] = combined
		if prev := strings.TrimSpace(outFactors["追加标签"][w]); prev == "" {
			outFactors["追加标签"][w] = tag
		} else if !strings.Contains(strings.ToLower(prev), strings.ToLower(tag)) {
			outFactors["追加标签"][w] = prev + " · " + tag
		}

		// Ensure each distinct combined label owns its own color group cleanly.
		gid := createdGroups[combined]
		if gid == "" {
			gid = resolveGroupMatch(doc, plate, combined)
		}
		if gid == "" {
			role := "treatment"
			if wellOwner[w] != "" && existing == "" {
				gid = wellOwner[w]
			} else {
				gid = createGroupInResultWithSeed(doc, &res, createdGroups, combined, role)
				createdGroups[combined] = gid
			}
		}
		for g, ws := range outGroups {
			outGroups[g] = removeWellsFromList(ws, []string{w})
		}
		outGroups[gid] = appendSortedUnique(outGroups[gid], w)
	}

	outReplicates := recomputePlateReplicates(geometry, outSamples, outFactors)
	res.PreferredColorBy = "group"
	res.AppliedSummary = fmt.Sprintf("已在 %d 孔追加标签「%s」", len(selected), extra)
	res.PlateProps = map[string]any{
		"groups":     outGroups,
		"samples":    outSamples,
		"replicates": outReplicates,
		"roles":      outRoles,
		"factors":    outFactors,
	}
	return res, nil
}

func createGroupInResultWithSeed(doc *Document, res *PlateAnnotationResult, extraCreated map[string]string, name, role string) string {
	used := map[string]bool{}
	if doc != nil {
		for _, g := range doc.GroupList() {
			used[g.ID] = true
		}
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			used[m.ID] = true
		}
	}
	for _, gid := range extraCreated {
		used[gid] = true
	}
	for _, r := range res.UpdateGroupTableRows {
		if rm, ok := r.(map[string]any); ok {
			if id, _ := rm["id"].(string); id != "" {
				used[id] = true
			}
		}
	}
	base := "g-" + sanitizeIDFrag(name)
	gid := base
	for n := 2; used[gid]; n++ {
		gid = fmt.Sprintf("%s-%d", base, n)
	}
	if doc != nil {
		for _, m := range doc.Modules {
			if m.Kind == "group_table" {
				var rows []any
				if res.UpdateGroupTableID == m.ID && len(res.UpdateGroupTableRows) > 0 {
					rows = append(rows, res.UpdateGroupTableRows...)
				} else {
					rows = append(rows, rawAnySlice(m.Data["rows"])...)
				}
				rows = append(rows, map[string]any{"id": gid, "name": name, "role": role})
				res.UpdateGroupTableID = m.ID
				res.UpdateGroupTableRows = rows
				return gid
			}
			if m.Kind == "step" {
				for _, bm := range mapSlice(m.Data["blocks"]) {
					if textValue(bm, "kind") == "group_table" {
						bid := textValue(bm, "id")
						var rows []any
						if res.UpdateGroupTableID == bid && len(res.UpdateGroupTableRows) > 0 {
							rows = append(rows, res.UpdateGroupTableRows...)
						} else {
							rows = append(rows, rawAnySlice(bm["rows"])...)
						}
						rows = append(rows, map[string]any{"id": gid, "name": name, "role": role})
						res.UpdateGroupTableID = bid
						res.UpdateGroupTableStep = m.ID
						res.UpdateGroupTableRows = rows
						return gid
					}
				}
			}
		}
	}
	res.NewGroupModule = map[string]any{"kind": "group", "id": gid, "schema": 1, "name": name, "role": role}
	return gid
}

func (v *View) applyUnifiedPlateInput(plate *Plate, ownerStepID string, wells []string, rawInput string) error {
	if plate == nil {
		return nil
	}
	res, err := ApplyUnifiedPlateAnnotation(v.Doc, plate, wells, rawInput)
	if err != nil {
		return err
	}
	return v.commitPlateAnnotationResult(plate, ownerStepID, res)
}

func (v *View) appendPlateInput(plate *Plate, ownerStepID string, wells []string, extraTag string) error {
	if plate == nil {
		return nil
	}
	res, err := AppendPlateAnnotation(v.Doc, plate, wells, extraTag)
	if err != nil {
		return err
	}
	return v.commitPlateAnnotationResult(plate, ownerStepID, res)
}

func (v *View) commitPlateAnnotationResult(plate *Plate, ownerStepID string, res PlateAnnotationResult) error {
	if v.plateColorBy == nil {
		v.plateColorBy = map[string]string{}
	}
	if v.plateFactorKey == nil {
		v.plateFactorKey = map[string]string{}
	}
	if res.PreferredColorBy != "" {
		v.plateColorBy[plate.ID] = res.PreferredColorBy
	}
	if res.PreferredFactorKey != "" {
		v.plateFactorKey[plate.ID] = res.PreferredFactorKey
	}

	// Host with Rust Core callbacks (Design UI)
	if v.OnChange == nil {
		if res.UpdateGroupTableID != "" {
			if res.UpdateGroupTableStep != "" && v.OnUpdateStepBlock != nil {
				v.OnUpdateStepBlock(res.UpdateGroupTableStep, res.UpdateGroupTableID, map[string]any{"rows": res.UpdateGroupTableRows})
			} else if v.OnUpdateModule != nil {
				v.OnUpdateModule(res.UpdateGroupTableID, map[string]any{"rows": res.UpdateGroupTableRows})
			}
		} else if res.NewGroupModule != nil && v.OnAddModule != nil {
			v.OnAddModule(res.NewGroupModule)
		}
		return v.applyPlateProps(plate.ID, ownerStepID, res.PlateProps)
	}

	// Direct-source host (tests, Notebook asterdoc editor)
	if v.Doc != nil && v.Can(PermDocumentEdit) {
		if res.UpdateGroupTableID != "" {
			if res.UpdateGroupTableStep != "" {
				if err := v.updateStepBlockInDoc(res.UpdateGroupTableStep, res.UpdateGroupTableID, map[string]any{"rows": res.UpdateGroupTableRows}); err != nil {
					return err
				}
			} else if _, err := v.Doc.UpdateModule(res.UpdateGroupTableID, map[string]any{"rows": res.UpdateGroupTableRows}); err != nil {
				return err
			}
		} else if res.NewGroupModule != nil {
			if err := insertModuleInDocBeforeSteps(v.Doc, res.NewGroupModule); err != nil {
				return err
			}
		}
		if err := v.applyPlateProps(plate.ID, ownerStepID, res.PlateProps); err != nil {
			return err
		}
		if v.OnChange != nil {
			v.OnChange(v.Doc.Source)
		}
	}
	return nil
}

func (v *View) renderPlateFloatingBar(

	plate *Plate,
	ownerStepID string,
	selected []string,
	setSelected func([]string),
	inOverlay bool,
	zoom float32,
	closeOverlay func(),
) {
	c := ui.Current()
	th := ui.Untrack(c.Theme)
	tok := theme.GetTokens(th)
	canEdit := v.Can(PermDocumentEdit) && !v.ReadOnly
	groups := plate.GroupNames()
	groupLabels := make(map[string]string, len(groups))
	if v.Doc != nil {
		for _, g := range v.Doc.GroupList() {
			if g.Name != "" {
				groupLabels[g.ID] = g.Name
			}
		}
	}

	if v.plateInputDrafts == nil {
		v.plateInputDrafts = map[string]*string{}
	}
	draft := v.plateInputDrafts[plate.ID]
	if draft == nil {
		empty := ""
		draft = &empty
		v.plateInputDrafts[plate.ID] = draft
	}
	if v.SelectedGroup == "" && len(groups) > 0 {
		v.SelectedGroup = groups[0]
	}

	applyText := func() {
		if len(selected) == 0 {
			v.PlateSampleError = "请先框选或点击要标注的孔位"
			return
		}
		if err := v.applyUnifiedPlateInput(plate, ownerStepID, selected, *draft); err != nil {
			v.PlateSampleError = err.Error()
			return
		}
		v.PlateSampleError = ""
		*draft = ""
		setSelected(nil)
	}
	appendText := func() {
		if len(selected) == 0 {
			v.PlateSampleError = "请先选择要叠加标签的孔位"
			return
		}
		if err := v.appendPlateInput(plate, ownerStepID, selected, *draft); err != nil {
			v.PlateSampleError = err.Error()
			return
		}
		v.PlateSampleError = ""
		*draft = ""
		setSelected(nil)
	}
	assignQuickGroup := func(gid string) {
		if len(selected) == 0 || gid == "" {
			return
		}
		if v.OnAssignWells != nil && ownerStepID == "" {
			v.OnAssignWells(plate.ID, gid, append([]string(nil), selected...))
		} else {
			if err := v.applyUnifiedPlateInput(plate, ownerStepID, selected, gid); err != nil {
				v.PlateSampleError = err.Error()
				return
			}
		}
		v.PlateSampleError = ""
		setSelected(nil)
	}
	clearSelected := func() {
		if len(selected) == 0 {
			return
		}
		if v.OnClearWells != nil && ownerStepID == "" {
			v.OnClearWells(plate.ID, append([]string(nil), selected...))
		} else {
			_ = v.assign(selected, "")
		}
		v.PlateSampleError = ""
		setSelected(nil)
	}

	if v.UnifiedLive {
		v.renderUnifiedPlateFloatingBar(plate, ownerStepID, selected, setSelected, inOverlay, zoom, closeOverlay)
		return
	}

	boxAttrs := []style.Attr{
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		style.Gap(float32(tok.Spacing8)),
		theme.FloatingBarTransition(),
	}
	if !inOverlay {
		boxAttrs = append(boxAttrs, style.Background(tok.Elevated))
	}
	box := ui.Column().Key("pl-classic-bar:" + plate.ID).Style(boxAttrs...)
	kit.ApplyElevation(box, tok, kit.ElevationFloating)
	draftSig := stringSignalFromPtr(v, "pl-draft:"+plate.ID, draft)
	box.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			if len(selected) > 0 {
				ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.BorderSelected), style.Align(style.Center)).Children(func() {
					ui.Textf("已选 %d 孔", len(selected)).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Accent), style.SingleLine(true)).ContentTransition(ui.ContentTransition{Numeric: true})
				})
				ui.Text(summarizeWellRange(selected)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			} else {
				inlineBadge("框选孔位后标注")
			}

			if canEdit {
				ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4)).Children(func() {
					tb := components.TextBox(draftSig, components.TextBoxOptions{
						Placeholder: "输入处理、样本、引物或梯度（如 WT、GAPDH、100/2 uM、NTC）",
					})
					tb.Style(style.Width(style.Fill))
					tb.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == 0 && len(selected) > 0 && strings.TrimSpace(*draft) != "" {
							applyText()
							v.invalidate()
							return true
						}
						return false
					})
				})
				canApply := func() bool {
					return len(selected) == 0 || strings.TrimSpace(draftSig.Get()) == ""
				}
				components.Button("标注", components.ButtonPrimary).
					Disabled(canApply).
					OnClick(func() {
						applyText()
						v.invalidate()
					})
				appendBtn := components.Button("+ 追加标签", components.ButtonSecondary).
					Disabled(canApply).
					OnClick(func() {
						appendText()
						v.invalidate()
					})
				components.Tooltip(appendBtn, "在所选孔已有标签后叠加新标签（例如先标 WT，再选列追加 GAPDH）")
				components.Button("清空", components.ButtonGhost).
					Disabled(len(selected) == 0).
					OnClick(func() {
						clearSelected()
						v.invalidate()
					})
				if v.hasPinnedInSelection(plate, selected) {
					components.Button("取消锁定", components.ButtonGhost).
						Key("pl-classic-unpin-btn:" + plate.ID).
						Label("取消锁定").
						OnClick(func() {
							if err := v.unpinWellsViaDocEngine(plate, selected); err != nil {
								v.PlateSampleError = err.Error()
								v.invalidate()
								return
							}
							v.PlateSampleError = ""
							setSelected(nil)
							v.invalidate()
						})
				}
			}

			if !inOverlay && canEdit && len(selected) > 0 {
				compactIconButton(lucide.X(), "取消选区").OnClick(func() {
					setSelected(nil)
					v.invalidate()
				})
			}

			if inOverlay {
				ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.Border))
				compactIconButton(lucide.ZoomOut(), "缩小孔板").OnClick(func() {
					if zoom > 0.6 {
						v.PlateZoom = zoom - 0.1
						v.invalidate()
					}
				})
				ui.Textf("%.0f%%", zoom*100).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).ContentTransition(ui.ContentTransition{Numeric: true})
				compactIconButton(lucide.ZoomIn(), "放大").OnClick(func() {
					if zoom < 1.6 {
						v.PlateZoom = zoom + 0.1
						v.invalidate()
					}
				})
				compactIconButton(lucide.RotateCcw(), "重置缩放").OnClick(func() {
					v.PlateZoom = 1
					v.invalidate()
				})
				compactIconButton(lucide.X(), "关闭放大孔板").OnClick(func() {
					if closeOverlay != nil {
						closeOverlay()
						v.invalidate()
					}
				})
			}
		})

		if canEdit && len(groups) > 0 {
			idxMap := plateGroupPaletteMap(v.Doc, plate)
			dark := th != nil && th.Dark
			mobileLayout := isMobilePlateLayout(v)
			renderGroupChips := func() {
				if !mobileLayout {
					ui.Text("已有分组快选：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
				for _, gid := range groups {
					gid := gid
					lbl := firstNonEmpty(groupLabels[gid], gid)
					chipAttrs := []style.Attr{
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.Border),
					}
					if mobileLayout {
						chipAttrs = append(chipAttrs, style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)))
					}
					chip := ui.ButtonBase().Style(chipAttrs...).
						Label("归入分组 " + lbl)
					chip.Children(func() {
						ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
						})
					})
					chip.OnClick(func() {
						v.SelectedGroup = gid
						if len(selected) > 0 {
							mygo.Haptics.Success()
							assignQuickGroup(gid)
						}
						v.invalidate()
					})
				}
			}
			if mobileLayout {
				grpScrollSt := v.ensureGFMTableScroll("pl-cls-grp:" + plate.ID)
				grpScroll := ui.ScrollView().Scrollbars(false).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Key("pl-cls-grp-scroll:" + plate.ID).TrackScroll(grpScrollSt)
				ui.Effect(func() {
					theme.ApplyEdgeFadeX(grpScroll, tok, grpScrollSt.X() > 2, grpScrollSt.MaxX() > 2 && grpScrollSt.X() < grpScrollSt.MaxX()-2)
				})
				grpScroll.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(renderGroupChips)
				})
			} else {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(renderGroupChips)
			}
		}

		if v.PlateSampleError != "" {
			ui.Text(v.PlateSampleError).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
		}
	})
}

func (v *View) renderUnifiedPlateFloatingBar(

	plate *Plate,
	ownerStepID string,
	selected []string,
	setSelected func([]string),
	inOverlay bool,
	zoom float32,
	closeOverlay func(),
) {
	c := ui.Current()
	th := ui.Untrack(c.Theme)
	tok := theme.GetTokens(th)
	canEdit := v.Can(PermDocumentEdit) && !v.ReadOnly
	colorBy := v.plateColorBy[plate.ID]
	if colorBy == "" {
		colorBy = "group"
	}
	activeLayer := "分组"
	isLayerMode := colorBy == "factor" && v.plateFactorKey[plate.ID] != ""
	if isLayerMode {
		activeLayer = v.plateFactorKey[plate.ID]
	}

	if v.plateInputDrafts == nil {
		v.plateInputDrafts = map[string]*string{}
	}
	draft := v.plateInputDrafts[plate.ID]
	if draft == nil {
		empty := ""
		draft = &empty
		v.plateInputDrafts[plate.ID] = draft
	}
	startDraft := v.ensureWidgetDraft("pl_s:"+plate.ID, "100")
	unitDraft := v.ensureWidgetDraft("pl_u:"+plate.ID, "uM")
	factorDraft := v.ensureWidgetDraft("pl_f:"+plate.ID, "2")
	opDraft := v.ensureWidgetDraft("pl_op:"+plate.ID, "/")
	dirDraft := v.ensureWidgetDraft("pl_dir:"+plate.ID, "row")

	writeLayerValues := func(layerName string, values map[string]string) {
		wellGroups := plate.WellGroups()
		nextLayers := copyNestedFactorMap(plate.Layers)
		if nextLayers[layerName] == nil {
			nextLayers[layerName] = map[string]string{}
		}
		for w, val := range values {
			if strings.TrimSpace(val) == "" {
				delete(nextLayers[layerName], w)
			} else {
				nextLayers[layerName][w] = val
			}
		}
		patch := map[string]any{"layers": nextLayers}
		// Only mirror into factors for wells already bound to a group, because
		// validatePlate rejects factors on ungrouped wells (blank-plate gradients live in layers).
		if len(wellGroups) > 0 {
			nextFactors := copyNestedFactorMap(plate.Factors)
			if nextFactors[layerName] == nil {
				nextFactors[layerName] = map[string]string{}
			}
			wroteFactor := false
			for w, val := range values {
				if _, ok := wellGroups[w]; !ok {
					continue
				}
				wroteFactor = true
				if strings.TrimSpace(val) == "" {
					delete(nextFactors[layerName], w)
				} else {
					nextFactors[layerName][w] = val
				}
			}
			if wroteFactor || len(plate.Factors) > 0 {
				patch["factors"] = nextFactors
			}
		}
		v.emitAnyModuleEdit(plate.ID, patch)
		v.plateColorBy[plate.ID] = "factor"
		v.plateFactorKey[plate.ID] = layerName
	}

	applySingleOrList := func() {
		raw := strings.TrimSpace(*draft)
		if len(selected) == 0 || raw == "" {
			return
		}
		// Auto-detect comma/semicolon-separated sequential fill when multiple wells are selected.
		if len(selected) > 1 && strings.ContainsAny(raw, ",，;；") {
			tokens := splitAnnotationTokens(raw)
			if len(tokens) == 0 {
				return
			}
			geom, _ := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
			sorted := sortWellsByDir(geom, selected, *dirDraft)
			if isLayerMode {
				vals := map[string]string{}
				for i, w := range sorted {
					vals[w] = tokens[i%len(tokens)]
				}
				writeLayerValues(activeLayer, vals)
			} else {
				for i, w := range sorted {
					_ = v.applyUnifiedPlateInput(plate, ownerStepID, []string{w}, tokens[i%len(tokens)])
				}
			}
			v.PlateSampleError = ""
			*draft = ""
			setSelected(nil)
			return
		}
		if isLayerMode {
			vals := map[string]string{}
			for _, w := range selected {
				vals[w] = raw
			}
			writeLayerValues(activeLayer, vals)
			v.PlateSampleError = ""
			*draft = ""
			setSelected(nil)
			return
		}
		if err := v.applyUnifiedPlateInput(plate, ownerStepID, selected, raw); err != nil {
			v.PlateSampleError = err.Error()
			return
		}
		v.PlateSampleError = ""
		*draft = ""
		setSelected(nil)
	}

	nudgeAnim := v.ensurePlateNudge(plate.ID)

	applySerial := func() {
		if len(selected) == 0 {
			return
		}
		geom, _ := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
		sorted := sortWellsByDir(geom, selected, *dirDraft)
		startVal, err1 := strconv.ParseFloat(strings.TrimSpace(*startDraft), 64)
		facVal, err2 := strconv.ParseFloat(strings.TrimSpace(*factorDraft), 64)
		if err1 != nil || err2 != nil || startVal <= 0 || facVal <= 0 {
			theme.TriggerNudge(nudgeAnim)
			v.PlateSampleError = "起始值与倍比需为正数"
			return
		}
		layerTarget := activeLayer
		if !isLayerMode {
			layerTarget = "浓度梯度"
		}
		minR, maxR, minC, maxC := 999, -1, 999, -1
		for _, w := range sorted {
			if r, col, ok := wellRowColParsed(w); ok {
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if col < minC {
					minC = col
				}
				if col > maxC {
					maxC = col
				}
			}
		}
		vals := map[string]string{}
		for idx, w := range sorted {
			step := idx
			if r, col, ok := wellRowColParsed(w); ok && maxR >= 0 && maxC >= 0 {
				if *dirDraft == "col" {
					if maxR > minR {
						step = r - minR
					} else {
						step = col - minC
					}
				} else {
					if maxC > minC {
						step = col - minC
					} else {
						step = r - minR
					}
				}
			}
			cur := startVal
			if *opDraft == "*" {
				cur = startVal * math.Pow(facVal, float64(step))
			} else {
				cur = startVal / math.Pow(facVal, float64(step))
			}
			lbl := formatNumber(round4(cur))
			if strings.TrimSpace(*unitDraft) != "" {
				lbl += " " + strings.TrimSpace(*unitDraft)
			}
			vals[w] = lbl
		}
		writeLayerValues(layerTarget, vals)
		v.PlateSampleError = ""
		setSelected(nil)
	}

	serialOpen := v.ensureWidgetBool("pl_serial_open:" + plate.ID)
	serialOpenSig := boolSignalFromPtr(v, "pl_serial_open:"+plate.ID, serialOpen)

	mobileBar := isMobilePlateLayout(v)
	barPadH := float32(tok.Spacing8)
	barGap := float32(tok.Spacing8)
	if mobileBar {
		barPadH = float32(tok.Spacing4)
		barGap = float32(tok.Spacing4)
	}
	barAttrs := []style.Attr{
		style.Width(style.Fill),
		style.Wrap(true),
		style.MinHeight(float32(tok.Spacing32) + float32(tok.Spacing4)),
		style.Padding(float32(tok.Spacing4), barPadH),
		style.Radius(float32(tok.ControlRadius)),
		style.Align(style.Center),
		style.Gap(barGap),
		theme.FloatingBarTransition(),
		theme.NudgePose(nudgeAnim),
	}
	if inOverlay {
		barAttrs = append(barAttrs, style.Background(tok.Elevated))
	} else {
		barAttrs = append(barAttrs,
			style.Background(tok.Fill1),
			style.BorderWidth(1),
			style.BorderColor(tok.Line1),
		)
	}
	draftSig := stringSignalFromPtr(v, "pl-draft:"+plate.ID, draft)
	startSig := stringSignalFromPtr(v, "pl-s:"+plate.ID, startDraft)
	unitSig := stringSignalFromPtr(v, "pl-u:"+plate.ID, unitDraft)

	selText := fmt.Sprintf("已选 %d 孔", len(selected))
	if len(selected) == 1 {
		selText = fmt.Sprintf("已选 %s", selected[0])
	}

	outer := ui.Column().Key("pl-float-bar:"+plate.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
	if inOverlay {
		kit.ApplyElevation(outer, tok, kit.ElevationFloating)
	}
	outer.Children(func() {
		bar := ui.Row().Style(barAttrs...)
		bar.Children(func() {
			// Left: quiet tabular selection text (no loud pill bubble).
			ui.Text(selText).
				Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Accent),
					style.SingleLine(true),
					style.NoShrink(true),
				).
				ContentTransition(ui.ContentTransition{Numeric: true})

			// Middle: single-line direct fill input (auto-detects comma-separated list vs uniform fill).
			if canEdit {
				ph := "输入值回车，或点击下方图例着色"
				if isLayerMode {
					ph = "输入图层值，逗号分隔逐孔填"
				}
				minInputW := float32(tok.Spacing48) * 4
				if mobileBar {
					minInputW = float32(tok.Spacing48) * 2
				} else if inOverlay {
					minInputW = float32(tok.Spacing48) * 6
				}
				ui.Box().Style(style.Grow(1), style.Basis(minInputW), style.MinWidth(minInputW)).Children(func() {
					tb := components.TextBox(draftSig, components.TextBoxOptions{Placeholder: ph})
					tb.Style(style.Width(style.Fill))
					tb.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == 0 && strings.TrimSpace(*draft) != "" {
							applySingleOrList()
							v.invalidate()
							return true
						}
						return false
					})
				})
				components.Button("应用", components.ButtonGhost).
					Disabled(func() bool { return strings.TrimSpace(draftSig.Get()) == "" }).
					Style(style.NoShrink(true), style.SingleLine(true)).
					OnClick(func() {
						if strings.TrimSpace(*draft) != "" {
							applySingleOrList()
							v.invalidate()
						}
					})
			} else {
				ui.Spacer()
			}

			// Right: progressive-disclosure Unpin action for pinned wells, serial dilution popover, overflow menu, optional overlay zoom, close.
			if canEdit && v.hasPinnedInSelection(plate, selected) {
				components.Button("取消锁定", components.ButtonGhost).
					Key("pl-unpin-btn:"+plate.ID).
					Label("取消锁定").
					Style(style.NoShrink(true), style.SingleLine(true)).
					OnClick(func() {
						if err := v.unpinWellsViaDocEngine(plate, selected); err != nil {
							v.PlateSampleError = err.Error()
							v.invalidate()
							return
						}
						v.PlateSampleError = ""
						setSelected(nil)
						v.invalidate()
					})
			}
			if len(selected) >= 2 && canEdit {
				serialBtn := components.Button("梯度", components.ButtonGhost).
					Key("pl-serial-btn:"+plate.ID).
					Label("梯度稀释").
					Style(style.NoShrink(true), style.SingleLine(true)).
					OnClick(func() {
						*serialOpen = !*serialOpen
						serialOpenSig.Set(*serialOpen)
						v.invalidate()
					})
				components.Popover(serialBtn, serialOpenSig, func(panel ui.Element) {
					panel.Style(style.Width(float32(tok.Spacing48)*6), style.MaxWidth(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("起始").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48))).Children(func() {
								components.TextBox(startSig, components.TextBoxOptions{}).Style(style.Width(style.Fill))
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48)*1.3), style.NoShrink(true)).Children(func() {
								components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位"}).Style(style.Width(style.Fill))
							})
						})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							for _, preset := range []struct {
								lbl string
								op  string
								fac string
							}{
								{"÷2", "/", "2"},
								{"÷3", "/", "3"},
								{"÷3.162", "/", "3.162"},
								{"÷10", "/", "10"},
								{"×2", "*", "2"},
							} {
								preset := preset
								stBtn := components.ButtonGhost
								if *opDraft == preset.op && *factorDraft == preset.fac {
									stBtn = components.ButtonSecondary
								}
								components.Button(preset.lbl, stBtn).OnClick(func() {
									*opDraft = preset.op
									*factorDraft = preset.fac
									v.invalidate()
								})
							}
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("倍数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							facSig := stringSignalFromPtr(v, "pl-f:"+plate.ID, factorDraft)
							ui.Box().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48))).Children(func() {
								components.TextBox(facSig, components.TextBoxOptions{Placeholder: "自定义 >1"}).Style(style.Width(style.Fill))
							})
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							renderRecessedDirectionTabs(tok, plate.ID+":serial", dirDraft)
							ui.Spacer()
							components.Button("生成梯度", components.ButtonPrimary).OnClick(func() {
								applySerial()
								*serialOpen = false
								serialOpenSig.Set(false)
								v.invalidate()
							})
						})
					})
				})
			}

			if canEdit && len(selected) > 0 {
				pbsActive := HasOuterRingPBS(plate)
				geom, _ := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)
				ringCount := len(edgePlateWells(geom))
				pbsLabel := "▢ 外圈 PBS"
				if pbsActive && ringCount > 0 {
					pbsLabel = fmt.Sprintf("▢ 外圈 PBS (%d)", ringCount)
				}
				pbsBtn := components.Button(pbsLabel, map[bool]components.ButtonVariant{true: components.ButtonPrimary, false: components.ButtonGhost}[pbsActive]).
					Key("pl-pbs-btn:"+plate.ID).
					Label("外圈 PBS").
					Style(style.NoShrink(true), style.SingleLine(true)).
					OnClick(func() {
						patch, _ := ApplyOuterRingPBS(plate, !pbsActive)
						v.emitAnyModuleEdit(plate.ID, patch)
						v.PlateSampleError = ""
						v.invalidate()
					})
				components.Tooltip(pbsBtn, "一键将外圈孔位设为防蒸发 PBS 屏障（÷3.162 半对数等比可用「梯度」）")

				exclBtn := components.Button("⊘ 标污染孔", components.ButtonGhost).
					Key("pl-excl-btn:"+plate.ID).
					Label("标污染孔").
					Style(style.NoShrink(true), style.SingleLine(true)).
					OnClick(func() {
						v.togglePlateExcludedWells(plate, selected)
						setSelected(nil)
						v.invalidate()
					})
				components.Tooltip(exclBtn, "标记/取消污染或气泡孔（保留原始读数，同步 data_table 与导出）")

				moreBtn := compactIconButton(lucide.Ellipsis(), "更多孔位操作", components.ButtonGhost).Key("pl-more-btn:" + plate.ID)
				kit.PopoverMenuButton(moreBtn, func(m *ui.Menu) {
					m.Item("设为空白 (PBS)").OnClick(func() {
						_ = v.applyUnifiedPlateInput(plate, ownerStepID, selected, "空白")
						setSelected(nil)
						v.invalidate()
					})
					m.Item("锁定 / 解锁孔位").OnClick(func() {
						v.togglePlatePinnedWells(plate, selected)
						setSelected(nil)
						v.invalidate()
					})
					m.Item("标记 / 取消异常孔").OnClick(func() {
						v.togglePlateExcludedWells(plate, selected)
						setSelected(nil)
						v.invalidate()
					})
					m.Separator()
					m.Item("清空所选孔位").Danger().OnClick(func() {
						if v.OnClearWells != nil && ownerStepID == "" {
							v.OnClearWells(plate.ID, append([]string(nil), selected...))
						} else {
							_ = v.assign(selected, "")
						}
						v.PlateSampleError = ""
						setSelected(nil)
						v.invalidate()
					})
				})
			}

			if inOverlay {
				compactIconButton(lucide.ZoomOut(), "缩小").OnClick(func() {
					if zoom > 0.6 {
						v.PlateZoom = zoom - 0.1
						v.invalidate()
					}
				})
				ui.Textf("%.0f%%", zoom*100).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).ContentTransition(ui.ContentTransition{Numeric: true})
				compactIconButton(lucide.ZoomIn(), "放大").OnClick(func() {
					if zoom < 1.6 {
						v.PlateZoom = zoom + 0.1
						v.invalidate()
					}
				})
				compactIconButton(lucide.X(), "关闭放大").OnClick(func() {
					if closeOverlay != nil {
						closeOverlay()
						v.invalidate()
					}
				})
			} else {
				compactIconButton(lucide.X(), "取消选区").OnClick(func() {
					setSelected(nil)
					v.invalidate()
				})
			}
		})

		if v.PlateSampleError != "" {
			ui.Text(v.PlateSampleError).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
		}
	})
}

func renderRecessedDirectionTabs(tok theme.Tokens, keyPrefix string, dirDraft *string) {
	dirSig := ui.NewSignal(*dirDraft)
	ui.Watch(dirSig.Get, func(cur, _ string) {
		*dirDraft = cur
	})
	track := ui.Row().Key("pl-dir-track:"+keyPrefix).Style(style.Height(float32(tok.Spacing24)), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.RecessedWell), style.BorderWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5))
	theme.ApplyRecessedWell(track, tok)
	segRad := tok.InnerControlRadius(tok.Spacing4 / 2)
	track.Children(func() {
		for _, opt := range []struct {
			key, lbl string
		}{{"row", "按行"}, {"col", "按列"}} {
			opt := opt
			isAct := func() bool {
				cur := dirSig.Get()
				return cur == opt.key || (opt.key == "row" && cur != "col")
			}
			seg := ui.ButtonBase().Key("pl-dir-"+keyPrefix+"-"+opt.key).
				Style(
					style.Height(float32(tok.Spacing24)-float32(tok.Spacing4)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(segRad),
					style.Align(style.Center),
					style.When(isAct, style.Background(tok.Surface)),
					style.When(func() bool { return !isAct() }, style.Hover(style.Background(tok.GhostHover))),
				).Label(opt.lbl)
			theme.ApplyTactilePress(seg)
			seg.Children(func() {
				ui.Text(opt.lbl).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(func() style.Color {
						if isAct() {
							return tok.Text
						}
						return tok.TextMuted
					}),
					style.SingleLine(true),
				)
			})
			seg.OnClick(func() {
				*dirDraft = opt.key
				dirSig.Set(opt.key)
			})
		}
	})
}

func sortWellsByDir(geom Geometry, wells []string, dir string) []string {
	out := append([]string(nil), wells...)
	sort.Slice(out, func(i, j int) bool {
		ri, ci, ok1 := wellRowColParsed(out[i])
		rj, cj, ok2 := wellRowColParsed(out[j])
		if !ok1 || !ok2 {
			return out[i] < out[j]
		}
		if dir == "col" {
			if ci != cj {
				return ci < cj
			}
			return ri < rj
		}
		if ri != rj {
			return ri < rj
		}
		return ci < cj
	})
	_ = geom
	return out
}

func wellRowColParsed(well string) (int, int, bool) {
	w := strings.ToUpper(strings.TrimSpace(well))
	if len(w) < 2 {
		return 0, 0, false
	}
	row := int(w[0] - 'A')
	col, err := strconv.Atoi(w[1:])
	if err != nil {
		return 0, 0, false
	}
	return row, col - 1, true
}

func invertPlateSelection(geom Geometry, selected []string) []string {
	selMap := map[string]bool{}
	for _, w := range selected {
		selMap[strings.ToUpper(w)] = true
	}
	var out []string
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			id := fmt.Sprintf("%c%d", 'A'+r, col+1)
			if !selMap[id] {
				out = append(out, id)
			}
		}
	}
	return out
}

func edgePlateWells(geom Geometry) []string {
	return plateui.OuterRingWellIDs(geom.Rows, geom.Columns)
}

func isPBSRoleOrSample(role, sample string) bool {
	r := strings.ToLower(strings.TrimSpace(role))
	s := strings.ToUpper(strings.TrimSpace(sample))
	return r == "edge_pbs" || r == "pbs_barrier" || r == "pbs" || (r == "blank" && s == "PBS")
}

// PrunePlateForDimensions prunes any well IDs outside the new rows×cols grid
// across groups, samples, replicates, roles, factors, layers, excluded_wells,
// and pinned_wells. If outer-ring PBS was active on p prior to the switch, it
// clears old barrier markers from interior wells and cleanly recomputes the new
// perimeter PBS ring (e.g. 16 wells on 24-well, 36 on 96-well, 76 on 384-well)
// so the total well count never exceeds rows*cols.
func PrunePlateForDimensions(p *Plate, topo string, rows, cols int) map[string]any {
	if p == nil || rows <= 0 || cols <= 0 {
		return nil
	}
	normTopo := normalizePlateTopology(topo)
	wasOuterPBS := HasOuterRingPBS(p)
	valid := func(w string) bool {
		return ValidPlateWell(w, normTopo, rows, cols)
	}

	groups := map[string][]string{}
	assigned := map[string]bool{}
	for gid, list := range p.Groups {
		var kept []string
		for _, raw := range list {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if valid(w) && !assigned[w] {
				kept = append(kept, w)
				assigned[w] = true
			}
		}
		if len(kept) > 0 {
			sort.Strings(kept)
			groups[gid] = kept
		}
	}

	samples := map[string]string{}
	for raw, sid := range p.Samples {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if assigned[w] && strings.TrimSpace(sid) != "" {
			samples[w] = sid
		}
	}

	replicates := map[string]int{}
	for raw, rep := range p.Replicates {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if assigned[w] && samples[w] != "" && rep >= 1 {
			replicates[w] = rep
		}
	}

	roles := map[string]string{}
	for raw, rv := range p.Roles {
		w := strings.ToUpper(strings.TrimSpace(raw))
		if valid(w) && strings.TrimSpace(rv) != "" {
			roles[w] = rv
		}
	}

	factors := map[string]map[string]string{}
	for dim, fm := range p.Factors {
		sub := map[string]string{}
		for raw, val := range fm {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if assigned[w] && strings.TrimSpace(val) != "" {
				sub[w] = val
			}
		}
		if len(sub) > 0 {
			factors[dim] = sub
		}
	}

	layers := map[string]map[string]string{}
	for lName, lm := range p.Layers {
		sub := map[string]string{}
		for raw, val := range lm {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if valid(w) && strings.TrimSpace(val) != "" {
				sub[w] = val
			}
		}
		if len(sub) > 0 {
			layers[lName] = sub
		}
	}

	pruneList := func(in []string) []string {
		seen := map[string]bool{}
		var out []string
		for _, raw := range in {
			w := strings.ToUpper(strings.TrimSpace(raw))
			if valid(w) && !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
		sort.Strings(out)
		return out
	}
	excludedWells := pruneList(p.ExcludedWells)
	pinnedWells := pruneList(p.PinnedWells)

	if wasOuterPBS && normTopo == "plate" {
		newRing := plateui.OuterRingWellIDs(rows, cols)
		newRingSet := make(map[string]bool, len(newRing))
		for _, w := range newRing {
			newRingSet[w] = true
		}
		// Clear stale PBS markers that are now interior wells (e.g. switching 96→384).
		for w, r := range roles {
			if !newRingSet[w] && isPBSRoleOrSample(r, samples[w]) {
				delete(roles, w)
			}
		}
		if pbsLayer := layers["防蒸发"]; pbsLayer != nil {
			for w, val := range pbsLayer {
				if !newRingSet[w] && strings.EqualFold(strings.TrimSpace(val), "PBS") {
					delete(pbsLayer, w)
				}
			}
			if len(pbsLayer) == 0 {
				delete(layers, "防蒸发")
			}
		}
		// Remove perimeter wells from groups/samples/replicates/factors so AsterCore validatePlate passes.
		for gid, list := range groups {
			kept := removeWellsFromList(list, newRing)
			if len(kept) > 0 {
				groups[gid] = kept
			} else {
				delete(groups, gid)
			}
		}
		if layers["防蒸发"] == nil {
			layers["防蒸发"] = map[string]string{}
		}
		for _, w := range newRing {
			roles[w] = "edge_pbs"
			delete(samples, w)
			delete(replicates, w)
			for dim, fm := range factors {
				delete(fm, w)
				if len(fm) == 0 {
					delete(factors, dim)
				}
			}
			layers["防蒸发"][w] = "PBS"
		}
	}

	return map[string]any{
		"groups":         groups,
		"samples":        samples,
		"replicates":     replicates,
		"roles":          roles,
		"factors":        factors,
		"layers":         layers,
		"excluded_wells": excludedWells,
		"pinned_wells":   pinnedWells,
	}
}

// PlateShrinkImpact re-exports AsterCore's structured plate shrink impact summary (D-005F-2 / G-005F-6).
type PlateShrinkImpact = coreasterdoc.PlateShrinkImpact

// ComputePlateShrinkImpact computes out-of-bounds affected wells when shrinking p to targetRows×targetCols.
func ComputePlateShrinkImpact(p *Plate, targetRows, targetCols int) PlateShrinkImpact {
	return coreasterdoc.ComputePlateShrinkImpact(p, targetRows, targetCols)
}

// ComputePlateShrinkImpactInDoc computes out-of-bounds affected wells including linked data_table/attachment records.
func ComputePlateShrinkImpactInDoc(doc *Document, p *Plate, targetRows, targetCols int) PlateShrinkImpact {
	return coreasterdoc.ComputePlateShrinkImpactInDoc(doc, p, targetRows, targetCols)
}

// PlateFormatShrinkError is returned by ApplyPlateFormatSwitchChecked when shrinking a plate
// would prune occupied, pinned, excluded, or recorded-data wells without explicit confirmation.
type PlateFormatShrinkError struct {
	Impact PlateShrinkImpact
}

func (e *PlateFormatShrinkError) Error() string {
	if e == nil {
		return "缩容将裁剪已有数据的孔位，默认已取消"
	}
	if strings.TrimSpace(e.Impact.Summary) != "" {
		return fmt.Sprintf("缩容确认：%s，默认已取消；请显式确认后再裁剪", e.Impact.Summary)
	}
	return "缩容将裁剪已有孔位数据，默认已取消；请显式确认后再裁剪"
}

func resolvePlateFormatDims(topo string, nextFmt int) (int, int) {
	normTopo := normalizePlateTopology(topo)
	switch normTopo {
	case "dish":
		return dishDimsForFormat(nextFmt)
	case "rack_1d":
		return 1, nextFmt
	default:
		if g, ok := geometryFor(nextFmt); ok {
			return g.Rows, g.Columns
		}
		return 8, 12
	}
}

// BuildPlateFormatSwitchPatch builds the complete AsterML patch for switching
// plate dimensions/format (e.g. 96→24 or 96→384), pruning out-of-bounds wells
// across all maps/lists and recomputing outer-ring PBS when it was active.
func BuildPlateFormatSwitchPatch(p *Plate, topo string, nextFmt int) map[string]any {
	normTopo := normalizePlateTopology(topo)
	nextRows, nextCols := resolvePlateFormatDims(normTopo, nextFmt)
	patch := PrunePlateForDimensions(p, normTopo, nextRows, nextCols)
	if patch == nil {
		patch = map[string]any{}
	}
	patch["format"] = nextFmt
	patch["rows"] = nextRows
	patch["columns"] = nextCols
	if p != nil && (p.Title == fmt.Sprintf("%d 孔板布局", p.Format) || p.Title == fmt.Sprintf("%d 孔板", p.Format)) {
		patch["title"] = fmt.Sprintf("%d 孔板布局", nextFmt)
	}
	return patch
}

// ApplyPlateFormatSwitchChecked safely guards format shrinking (D-005F-2 / G-005F-6):
// when confirmed is false and shrinking would prune any occupied, sample, pinned, excluded,
// or recorded-data wells, it returns (nil, &impact, &PlateFormatShrinkError{Impact: impact})
// without mutating p. Pass confirmed=true only after explicit user confirmation.
func ApplyPlateFormatSwitchChecked(doc *Document, p *Plate, nextFmt int, confirmed bool) (map[string]any, *PlateShrinkImpact, error) {
	if p == nil {
		return nil, nil, fmt.Errorf("未找到目标孔板模块")
	}
	nextRows, nextCols := resolvePlateFormatDims(p.Topology, nextFmt)
	impact := coreasterdoc.ComputePlateShrinkImpactInDoc(doc, p, nextRows, nextCols)
	if !confirmed && impact.RequiresConfirmation() {
		return nil, &impact, &PlateFormatShrinkError{Impact: impact}
	}
	patch, err := ApplyPlateFormatSwitch(p, nextFmt)
	if err != nil {
		return nil, &impact, err
	}
	return patch, &impact, nil
}

// ApplyPlateFormatSwitchConfirmed is a convenience wrapper over ApplyPlateFormatSwitchChecked when doc is nil.
func ApplyPlateFormatSwitchConfirmed(p *Plate, nextFmt int, confirmed bool) (map[string]any, *PlateShrinkImpact, error) {
	return ApplyPlateFormatSwitchChecked(nil, p, nextFmt, confirmed)
}

// ApplyPlateFormatSwitch applies BuildPlateFormatSwitchPatch onto p in-place
// and returns the emitted patch map. For user-initiated format switches where
// shrinking could discard data, prefer ApplyPlateFormatSwitchChecked.
func ApplyPlateFormatSwitch(p *Plate, nextFmt int) (map[string]any, error) {
	if p == nil {
		return nil, fmt.Errorf("未找到目标孔板模块")
	}
	patch := BuildPlateFormatSwitchPatch(p, p.Topology, nextFmt)
	if nextRows, ok := patch["rows"].(int); ok {
		p.Rows = nextRows
	}
	if nextCols, ok := patch["columns"].(int); ok {
		p.Columns = nextCols
	}
	p.Format = nextFmt
	if g, ok := patch["groups"].(map[string][]string); ok {
		p.Groups = g
	}
	if s, ok := patch["samples"].(map[string]string); ok {
		p.Samples = s
	}
	if r, ok := patch["replicates"].(map[string]int); ok {
		p.Replicates = r
	}
	if rl, ok := patch["roles"].(map[string]string); ok {
		p.Roles = rl
	}
	if f, ok := patch["factors"].(map[string]map[string]string); ok {
		p.Factors = f
	}
	if l, ok := patch["layers"].(map[string]map[string]string); ok {
		p.Layers = l
	}
	if ex, ok := patch["excluded_wells"].([]string); ok {
		p.ExcludedWells = ex
	}
	if pn, ok := patch["pinned_wells"].([]string); ok {
		p.PinnedWells = pn
	}
	if title, ok := patch["title"].(string); ok {
		p.Title = title
	}
	return patch, nil
}

// HasOuterRingPBS reports whether all perimeter wells of p are marked as PBS evaporation barriers.
func HasOuterRingPBS(p *Plate) bool {
	if p == nil {
		return false
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok {
		return false
	}
	ring := plateui.OuterRingWellIDs(geom.Rows, geom.Columns)
	if len(ring) == 0 {
		return false
	}
	for _, w := range ring {
		role := strings.ToLower(strings.TrimSpace(p.Roles[w]))
		sample := strings.ToUpper(strings.TrimSpace(p.Samples[w]))
		if role == "edge_pbs" || role == "pbs_barrier" || role == "pbs" || (role == "blank" && sample == "PBS") {
			continue
		}
		if p.Layers != nil && strings.EqualFold(strings.TrimSpace(p.Layers["防蒸发"][w]), "PBS") {
			continue
		}
		return false
	}
	return true
}

// ApplyOuterRingPBS computes the AsterML patch toggling all perimeter wells of p
// as PBS evaporation-barrier wells (36 wells on a 96-well plate, leaving 60 inner
// wells untouched). Uses AsterCore's canonical "edge_pbs" role and avoids putting
// ungrouped entries into samples/replicates so ValidatePlate always persists cleanly.
func ApplyOuterRingPBS(p *Plate, enable bool) (patch map[string]any, affected []string) {
	if p == nil {
		return nil, nil
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok {
		return nil, nil
	}
	ring := plateui.OuterRingWellIDs(geom.Rows, geom.Columns)
	outGroups := copyWellGroupsMap(p.Groups)
	outSamples := copyStringMap(p.Samples)
	outRoles := copyStringMap(p.Roles)
	outLayers := copyNestedFactorMap(p.Layers)
	outReplicates := map[string]int{}
	for k, v := range p.Replicates {
		outReplicates[k] = v
	}
	outFactors := copyNestedFactorMap(p.Factors)

	if enable {
		if outLayers["防蒸发"] == nil {
			outLayers["防蒸发"] = map[string]string{}
		}
		for g, ws := range outGroups {
			outGroups[g] = removeWellsFromList(ws, ring)
		}
		for _, w := range ring {
			// Canonical AsterCore role accepted by validatePlate, SciGraph, Readiness, and vizui.
			outRoles[w] = "edge_pbs"
			// Ungrouped barrier wells must not live in samples/replicates/factors or validatePlate rejects the edit.
			delete(outSamples, w)
			delete(outReplicates, w)
			for dim, fm := range outFactors {
				delete(fm, w)
				if len(fm) == 0 {
					delete(outFactors, dim)
				}
			}
			outLayers["防蒸发"][w] = "PBS"
		}
	} else {
		for _, w := range ring {
			role := strings.ToLower(strings.TrimSpace(outRoles[w]))
			if role == "edge_pbs" || role == "pbs_barrier" || role == "pbs" || (role == "blank" && strings.EqualFold(strings.TrimSpace(outSamples[w]), "PBS")) {
				delete(outRoles, w)
				if strings.EqualFold(strings.TrimSpace(outSamples[w]), "PBS") {
					delete(outSamples, w)
				}
			}
			if outLayers["防蒸发"] != nil {
				delete(outLayers["防蒸发"], w)
			}
		}
		if outLayers["防蒸发"] != nil && len(outLayers["防蒸发"]) == 0 {
			delete(outLayers, "防蒸发")
		}
	}

	patch = map[string]any{
		"groups":     outGroups,
		"samples":    outSamples,
		"replicates": outReplicates,
		"roles":      outRoles,
		"factors":    outFactors,
		"layers":     outLayers,
	}
	return patch, ring
}

// ApplySerialDilutionToPlate computes serial dilution concentrations using any
// custom factor > 1 (e.g. 2, 3, 3.162 half-log, 10) across selected wells and
// emits a patch updating plate.Layers (and mirroring into Factors for grouped wells).
func ApplySerialDilutionToPlate(p *Plate, selected []string, startVal, factor float64, unit, dir, op, layerName string) (patch map[string]any, values map[string]string, err error) {
	if p == nil {
		return nil, nil, fmt.Errorf("未找到目标孔板模块")
	}
	if len(selected) == 0 {
		return nil, nil, fmt.Errorf("请先选择需要生成浓度梯度的孔位")
	}
	if startVal <= 0 || math.IsNaN(startVal) || math.IsInf(startVal, 0) {
		return nil, nil, fmt.Errorf("起始浓度需为正数")
	}
	if op == "" {
		op = "/"
	}
	if op == "/" && (factor <= 1 || math.IsNaN(factor) || math.IsInf(factor, 0)) {
		return nil, nil, fmt.Errorf("稀释倍数需大于 1")
	}
	if factor <= 0 || math.IsNaN(factor) || math.IsInf(factor, 0) {
		return nil, nil, fmt.Errorf("倍比需为正数")
	}
	if strings.TrimSpace(layerName) == "" {
		layerName = "浓度梯度"
	}
	geom, _ := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	sorted := sortWellsByDir(geom, selected, dir)
	minR, maxR, minC, maxC := 999, -1, 999, -1
	for _, w := range sorted {
		if r, col, ok := wellRowColParsed(w); ok {
			if r < minR {
				minR = r
			}
			if r > maxR {
				maxR = r
			}
			if col < minC {
				minC = col
			}
			if col > maxC {
				maxC = col
			}
		}
	}
	maxStep := 0
	steps := make([]int, len(sorted))
	for idx, w := range sorted {
		step := idx
		if r, col, ok := wellRowColParsed(w); ok && maxR >= 0 && maxC >= 0 {
			if dir == "col" {
				if maxR > minR {
					step = r - minR
				} else {
					step = col - minC
				}
			} else {
				if maxC > minC {
					step = col - minC
				} else {
					step = r - minR
				}
			}
		}
		steps[idx] = step
		if step > maxStep {
			maxStep = step
		}
	}

	var concs []float64
	if op == "*" {
		concs = make([]float64, maxStep+1)
		for i := 0; i <= maxStep; i++ {
			concs[i] = startVal * math.Pow(factor, float64(i))
		}
	} else {
		concs, err = plateui.ComputeSerialDilution(startVal, factor, maxStep+1)
		if err != nil {
			return nil, nil, err
		}
	}

	values = make(map[string]string, len(sorted))
	uTrim := strings.TrimSpace(unit)
	for idx, w := range sorted {
		cur := concs[steps[idx]]
		lbl := formatNumber(round4(cur))
		if uTrim != "" {
			lbl += " " + uTrim
		}
		values[w] = lbl
	}

	wellGroups := p.WellGroups()
	nextLayers := copyNestedFactorMap(p.Layers)
	if nextLayers[layerName] == nil {
		nextLayers[layerName] = map[string]string{}
	}
	for w, val := range values {
		nextLayers[layerName][w] = val
	}
	patch = map[string]any{"layers": nextLayers}
	if len(wellGroups) > 0 {
		nextFactors := copyNestedFactorMap(p.Factors)
		if nextFactors[layerName] == nil {
			nextFactors[layerName] = map[string]string{}
		}
		wroteFactor := false
		for w, val := range values {
			if _, ok := wellGroups[w]; ok {
				nextFactors[layerName][w] = val
				wroteFactor = true
			}
		}
		if wroteFactor || len(p.Factors) > 0 {
			patch["factors"] = nextFactors
		}
	}
	return patch, values, nil
}

// ToggleExcludedWellsPatch computes the next sorted excluded_wells list without
// deleting any underlying raw well metadata or readings.
func ToggleExcludedWellsPatch(p *Plate, selected []string) (nextExcluded []string, added bool) {
	if p == nil || len(selected) == 0 {
		return nil, false
	}
	cur := map[string]bool{}
	for _, ew := range p.ExcludedWells {
		if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
			cur[uw] = true
		}
	}
	allExcluded := true
	for _, w := range selected {
		if !cur[strings.ToUpper(strings.TrimSpace(w))] {
			allExcluded = false
			break
		}
	}
	for _, w := range selected {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			continue
		}
		if allExcluded {
			delete(cur, uw)
		} else {
			cur[uw] = true
		}
	}
	for w := range cur {
		nextExcluded = append(nextExcluded, w)
	}
	sort.Strings(nextExcluded)
	return nextExcluded, !allExcluded
}

func (v *View) copyPlateWellAnnotations(p *Plate, selected []string) {
	sharedWellClipboard = nil
	if len(selected) == 0 {
		return
	}
	wellOwner := invertGroupsMap(p.Groups)
	activeLayer := v.plateFactorKey[p.ID]
	minR, minC := 1<<30, 1<<30
	type parsedWell struct {
		w string
		r int
		c int
	}
	var parsed []parsedWell
	for _, w := range selected {
		r, col, ok := wellRowColParsed(w)
		if !ok {
			continue
		}
		if r < minR {
			minR = r
		}
		if col < minC {
			minC = col
		}
		parsed = append(parsed, parsedWell{w: w, r: r, c: col})
	}
	for _, pw := range parsed {
		cell := wellClipboardCell{
			dRow:    pw.r - minR,
			dCol:    pw.c - minC,
			group:   wellOwner[pw.w],
			sample:  p.Samples[pw.w],
			role:    p.Roles[pw.w],
			factors: copyStringMap(p.WellFactors(pw.w)),
		}
		if v.plateColorBy[p.ID] == "factor" && activeLayer != "" {
			if lv := p.Layers[activeLayer][pw.w]; lv != "" {
				if cell.factors == nil {
					cell.factors = map[string]string{}
				}
				cell.factors[activeLayer] = lv
			}
		}
		sharedWellClipboard = append(sharedWellClipboard, cell)
	}
}

func (v *View) pastePlateWellAnnotations(p *Plate, ownerStepID string, target []string) {
	if len(sharedWellClipboard) == 0 || len(target) == 0 {
		return
	}
	activeLayer := v.plateFactorKey[p.ID]
	if v.plateColorBy[p.ID] == "factor" && activeLayer != "" {
		nextLayers := copyNestedFactorMap(p.Layers)
		if nextLayers[activeLayer] == nil {
			nextLayers[activeLayer] = map[string]string{}
		}
		for i, w := range target {
			cell := sharedWellClipboard[i%len(sharedWellClipboard)]
			if val := cell.factors[activeLayer]; val != "" {
				nextLayers[activeLayer][w] = val
			}
		}
		v.emitAnyModuleEdit(p.ID, map[string]any{"layers": nextLayers})
		return
	}
	for i, w := range target {
		cell := sharedWellClipboard[i%len(sharedWellClipboard)]
		if cell.group != "" {
			_ = v.applyUnifiedPlateInput(p, ownerStepID, []string{w}, cell.group)
		} else if cell.sample != "" {
			_ = v.applyUnifiedPlateInput(p, ownerStepID, []string{w}, cell.sample)
		}
	}
}

func (v *View) togglePlatePinnedWells(p *Plate, selected []string) {
	if p == nil || len(selected) == 0 {
		return
	}
	if v.StepID == "" && v.OnUpdateStepBlock == nil && v.OnUpdateModule == nil && v.Can(PermDocumentEdit) && v.DocEngine() != nil {
		if _, err := v.ApplySemanticTx(docengine.TxRequest{
			Author:    "human",
			Mode:      v.docEngineMode(),
			PinPolicy: docengine.PolicySkipPinned,
			Commands: []docengine.TxCommand{
				docengine.TogglePinnedWellsCmd{
					PlateID: p.ID,
					Wells:   append([]string(nil), selected...),
				},
			},
		}); err == nil {
			return
		} else {
			var sealErr *docengine.ErrSealedDesign
			var modeErr *docengine.ErrModeLabShield
			if errors.As(err, &sealErr) || errors.As(err, &modeErr) {
				v.PlateSampleError = err.Error()
				v.invalidate()
				return
			}
		}
	}
	cur := map[string]bool{}
	for _, pw := range p.PinnedWells {
		if uw := strings.ToUpper(strings.TrimSpace(pw)); uw != "" {
			cur[uw] = true
		}
	}
	allPinned := true
	for _, w := range selected {
		if !cur[strings.ToUpper(strings.TrimSpace(w))] {
			allPinned = false
			break
		}
	}
	for _, w := range selected {
		uw := strings.ToUpper(strings.TrimSpace(w))
		if uw == "" {
			continue
		}
		if allPinned {
			delete(cur, uw)
		} else {
			cur[uw] = true
		}
	}
	var out []string
	for w := range cur {
		out = append(out, w)
	}
	sort.Strings(out)
	v.emitAnyModuleEdit(p.ID, map[string]any{"pinned_wells": out})
}

func (v *View) togglePlateExcludedWells(p *Plate, selected []string) {
	if len(selected) == 0 {
		return
	}
	cur := map[string]bool{}
	for _, ew := range p.ExcludedWells {
		cur[strings.ToUpper(ew)] = true
	}
	allExcluded := true
	for _, w := range selected {
		if !cur[strings.ToUpper(w)] {
			allExcluded = false
			break
		}
	}
	for _, w := range selected {
		uw := strings.ToUpper(w)
		if allExcluded {
			delete(cur, uw)
		} else {
			cur[uw] = true
		}
	}
	var out []string
	for w := range cur {
		out = append(out, w)
	}
	sort.Strings(out)
	v.emitAnyModuleEdit(p.ID, map[string]any{"excluded_wells": out})
}

func formatPlateAsCSV(p *Plate, geom Geometry) string {
	wellGroups := p.WellGroups()
	var b strings.Builder
	b.WriteString("Well,Group,Sample,Role\n")
	for r := 0; r < geom.Rows; r++ {
		for col := 0; col < geom.Columns; col++ {
			w := fmt.Sprintf("%c%d", 'A'+r, col+1)
			g := wellGroups[w]
			s := p.Samples[w]
			rl := p.Roles[w]
			if g != "" || s != "" || rl != "" {
				b.WriteString(fmt.Sprintf("%s,%s,%s,%s\n", w, g, s, rl))
			}
		}
	}
	return b.String()
}

func summarizeWellRange(wells []string) string {
	if len(wells) == 0 {
		return ""
	}
	if len(wells) == 1 {
		return wells[0]
	}
	if len(wells) <= 3 {
		return strings.Join(wells, ", ")
	}
	return fmt.Sprintf("%s … %s", wells[0], wells[len(wells)-1])
}

// PlateGroupPaletteMap returns deterministic sequential CategoricalPalette
// indices for every group declared in doc or assigned in plate.
func PlateGroupPaletteMap(doc *Document, plate *Plate) map[string]int {
	return plateGroupPaletteMap(doc, plate)
}

// PlateGroupLabelMap maps canonical group IDs declared in doc to their display names.
func PlateGroupLabelMap(doc *Document) map[string]string {
	out := map[string]string{}
	if doc == nil {
		return out
	}
	for _, g := range doc.GroupList() {
		if g.ID != "" && strings.TrimSpace(g.Name) != "" {
			out[g.ID] = strings.TrimSpace(g.Name)
		}
	}
	return out
}

func plateGroupPaletteMap(doc *Document, plate *Plate) map[string]int {
	out := map[string]int{}
	idx := 0
	if doc != nil {
		for _, g := range doc.GroupList() {
			if g.ID != "" {
				if _, seen := out[g.ID]; !seen {
					out[g.ID] = idx
					idx++
				}
			}
		}
	}
	if plate != nil {
		for _, g := range plate.GroupNames() {
			if g != "" {
				if _, seen := out[g]; !seen {
					out[g] = idx
					idx++
				}
			}
		}
	}
	return out
}

func splitAnnotationPrefix(s string) (prefix, rest string, ok bool) {
	idxASCII := strings.IndexByte(s, ':')
	idxWide := strings.IndexRune(s, '：')
	idx := -1
	sepLen := 1
	switch {
	case idxASCII >= 0 && (idxWide < 0 || idxASCII < idxWide):
		idx = idxASCII
	case idxWide >= 0:
		idx = idxWide
		sepLen = len("：")
	}
	if idx <= 0 {
		return "", s, false
	}
	p := strings.TrimSpace(s[:idx])
	r := strings.TrimSpace(s[idx+sepLen:])
	if p == "" {
		return "", s, false
	}
	return p, r, true
}

func splitAnnotationTokens(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r'
	})
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func canonicalRoleAlias(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sample", "常规", "常规样本":
		return "sample"
	case "blank", "空白", "空白对照":
		return "blank"
	case "ntc", "无模板阴参", "无模板", "无模板对照":
		return "ntc"
	case "std", "standard", "标准品":
		return "standard"
	case "positive_control", "positive", "pc", "阳性", "阳性对照", "阳参":
		return "positive_control"
	case "negative_control", "negative", "nc", "阴性", "阴性对照", "阴参":
		return "negative_control"
	case "vehicle", "溶剂", "溶剂对照":
		return "vehicle"
	default:
		return ""
	}
}

func inferredGroupRoleForWellRole(wellRole string) string {
	switch wellRole {
	case "blank", "ntc", "negative_control", "vehicle":
		return "control"
	case "positive_control", "standard":
		return "comparator"
	default:
		return "treatment"
	}
}

func expandGradientTokens(spec string, count int) ([]string, bool) {
	if count <= 1 {
		return nil, false
	}
	s := strings.TrimSpace(spec)
	opIdx := strings.IndexAny(s, "/*")
	if opIdx <= 0 {
		return nil, false
	}
	op := s[opIdx]
	left := strings.TrimSpace(s[:opIdx])
	rightFields := strings.Fields(strings.TrimSpace(s[opIdx+1:]))
	if len(rightFields) == 0 {
		return nil, false
	}
	startVal, err1 := strconv.ParseFloat(left, 64)
	factorVal, err2 := strconv.ParseFloat(rightFields[0], 64)
	if err1 != nil || err2 != nil || startVal <= 0 || factorVal <= 0 || math.IsNaN(startVal) || math.IsInf(startVal, 0) {
		return nil, false
	}
	unit := strings.Join(rightFields[1:], " ")
	out := make([]string, count)
	cur := startVal
	for i := 0; i < count; i++ {
		txt := formatNumber(round4(cur))
		if unit != "" {
			txt += " " + unit
		}
		out[i] = txt
		if op == '/' {
			cur /= factorVal
		} else {
			cur *= factorVal
		}
	}
	return out, true
}

func resolveGroupMatch(doc *Document, plate *Plate, label string) string {
	target := strings.TrimSpace(label)
	if target == "" {
		return ""
	}
	if doc != nil {
		for _, g := range doc.GroupList() {
			if strings.EqualFold(g.ID, target) || strings.EqualFold(g.Name, target) {
				return g.ID
			}
		}
	}
	if plate != nil {
		for _, gid := range plate.GroupNames() {
			if strings.EqualFold(gid, target) {
				return gid
			}
		}
	}
	return ""
}

func firstExistingGroupID(plate *Plate, doc *Document) string {
	if plate != nil {
		if names := plate.GroupNames(); len(names) > 0 {
			return names[0]
		}
	}
	if doc != nil {
		if list := doc.GroupList(); len(list) > 0 {
			return list[0].ID
		}
	}
	return ""
}

func createGroupInResult(doc *Document, name, role string, res *PlateAnnotationResult) string {
	if role == "" {
		role = "treatment"
	}
	used := map[string]bool{}
	if doc != nil {
		for _, g := range doc.GroupList() {
			used[g.ID] = true
		}
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			used[m.ID] = true
		}
	}
	base := "g-" + sanitizeIDFrag(name)
	gid := base
	for n := 2; used[gid]; n++ {
		gid = fmt.Sprintf("%s-%d", base, n)
	}
	// Prefer appending into an existing group_table@1 when present
	if doc != nil {
		for _, m := range doc.Modules {
			if m.Kind == "group_table" {
				rows := append([]any{}, rawAnySlice(m.Data["rows"])...)
				rows = append(rows, map[string]any{"id": gid, "name": name, "role": role})
				res.UpdateGroupTableID = m.ID
				res.UpdateGroupTableRows = rows
				return gid
			}
			if m.Kind == "step" {
				for _, bm := range mapSlice(m.Data["blocks"]) {
					if textValue(bm, "kind") == "group_table" {
						rows := append([]any{}, rawAnySlice(bm["rows"])...)
						rows = append(rows, map[string]any{"id": gid, "name": name, "role": role})
						res.UpdateGroupTableID = textValue(bm, "id")
						res.UpdateGroupTableStep = m.ID
						res.UpdateGroupTableRows = rows
						return gid
					}
				}
			}
		}
	}
	res.NewGroupModule = map[string]any{
		"kind": "group", "id": gid, "schema": 1, "name": name, "role": role,
	}
	return gid
}

func rawAnySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func recomputePlateReplicates(geometry Geometry, samples map[string]string, factors map[string]map[string]string) map[string]int {
	wells := make([]string, 0, len(samples))
	for w, sid := range samples {
		if strings.TrimSpace(sid) != "" {
			wells = append(wells, strings.ToUpper(strings.TrimSpace(w)))
		}
	}
	sort.Slice(wells, func(i, j int) bool {
		return wellLess(geometry, wells[i], wells[j])
	})
	factorSigs := factorSignatureMap(factors)
	counts := map[string]int{}
	out := make(map[string]int, len(wells))
	for _, w := range wells {
		key := strings.TrimSpace(samples[w]) + "\x00" + factorSigs[w]
		counts[key]++
		out[w] = counts[key]
	}
	return out
}

func copyWellGroupsMap(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, ws := range in {
		out[k] = append([]string(nil), ws...)
	}
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyNestedFactorMap(in map[string]map[string]string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(in))
	for dim, m := range in {
		sub := make(map[string]string, len(m))
		for k, v := range m {
			sub[k] = v
		}
		out[dim] = sub
	}
	return out
}

func invertGroupsMap(groups map[string][]string) map[string]string {
	out := map[string]string{}
	for g, ws := range groups {
		for _, w := range ws {
			out[strings.ToUpper(strings.TrimSpace(w))] = g
		}
	}
	return out
}

func removeWellsFromList(list, drop []string) []string {
	dropSet := make(map[string]bool, len(drop))
	for _, d := range drop {
		dropSet[d] = true
	}
	out := make([]string, 0, len(list))
	for _, w := range list {
		if !dropSet[strings.ToUpper(strings.TrimSpace(w))] {
			out = append(out, w)
		}
	}
	return out
}

func appendSortedUnique(list []string, add ...string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list)+len(add))
	for _, w := range list {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw != "" && !seen[nw] {
			seen[nw] = true
			out = append(out, nw)
		}
	}
	for _, w := range add {
		nw := strings.ToUpper(strings.TrimSpace(w))
		if nw != "" && !seen[nw] {
			seen[nw] = true
			out = append(out, nw)
		}
	}
	sort.Strings(out)
	return out
}

func (v *View) updateStepBlockInDoc(stepID, blockID string, props map[string]any) error {
	if v.Doc == nil {
		return fmt.Errorf("missing document")
	}
	for i := range v.Doc.Modules {
		m := v.Doc.Modules[i]
		if m.Kind != "step" || m.ID != stepID {
			continue
		}
		var data map[string]any
		if err := yaml.Unmarshal([]byte(m.Body), &data); err != nil {
			return err
		}
		seq, _ := data["blocks"].([]any)
		for bi := range seq {
			bm, _ := seq[bi].(map[string]any)
			if textValue(bm, "id") == blockID {
				for k, pv := range props {
					if k != "id" && k != "kind" && k != "schema" {
						bm[k] = pv
					}
				}
				seq[bi] = bm
				break
			}
		}
		data["blocks"] = seq
		raw, err := yaml.Marshal(data)
		if err != nil {
			return err
		}
		nextSrc := v.Doc.Source[:m.Start] + string(raw) + v.Doc.Source[m.End:]
		nextDoc, err := Parse(nextSrc)
		if err != nil {
			return err
		}
		v.Doc.Source = nextSrc
		v.Doc.Modules = nextDoc.Modules
		return nil
	}
	return fmt.Errorf("step %q not found", stepID)
}

func insertModuleInDocBeforeSteps(doc *Document, mod map[string]any) error {
	raw, err := yaml.Marshal(mod)
	if err != nil {
		return err
	}
	fence := "\n```asterlab\n" + string(raw) + "```\n"
	insertPos := len(doc.Source)
	for _, m := range doc.Modules {
		if m.Kind == "step" || m.Kind == "workflow" {
			idx := strings.LastIndex(doc.Source[:m.Start], "```asterlab")
			if idx >= 0 {
				insertPos = idx
				break
			}
		}
	}
	nextSrc := doc.Source[:insertPos] + fence + doc.Source[insertPos:]
	nextDoc, err := Parse(nextSrc)
	if err != nil {
		return err
	}
	doc.Source = nextSrc
	doc.Modules = nextDoc.Modules
	return nil
}

func isMobilePlateLayout(v *View) bool {
	c := ui.Current()
	if v != nil && v.MobileCompact {
		return true
	}
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	if c != nil {
		w := c.Size().Peek().Width
		return w > 0 && w < 680
	}
	return false
}

// RenderMobilePlateStudio renders a mobile-compact inline summary card for plate
// (geometry + group color bar + well counts + 「全屏排板 / 读数」) paired with a
// fullscreen Zoomable bottom Sheet with 3-mode touch selection and thumb-friendly
// group assignment bar that commits changes via ApplyUnifiedPlateAnnotation.
func (v *View) RenderMobilePlateStudio(plate *Plate, ownerStepID string, open *bool) {
	c := ui.Current()
	if v == nil || plate == nil || open == nil {
		return
	}
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	geometry, _ := geometryForPlate(plate.Format, plate.Topology, plate.Rows, plate.Columns)

	if v.plateColorBy == nil {
		v.plateColorBy = map[string]string{}
	}
	if v.plateFactorKey == nil {
		v.plateFactorKey = map[string]string{}
	}
	if v.plateStates == nil {
		v.plateStates = map[string]*plateui.InteractionState{}
	}
	if v.plateSelections == nil {
		v.plateSelections = map[string][]string{}
	}
	if v.plateInputDrafts == nil {
		v.plateInputDrafts = map[string]*string{}
	}

	st := v.plateStates[plate.ID]
	if st == nil {
		st = &plateui.InteractionState{}
		v.plateStates[plate.ID] = st
	}
	colorBy := v.plateColorBy[plate.ID]
	if colorBy == "" {
		colorBy = "group"
	}
	factorKey := v.plateFactorKey[plate.ID]

	excludedSet := map[string]bool{}
	for _, ew := range plate.ExcludedWells {
		excludedSet[strings.ToUpper(strings.TrimSpace(ew))] = true
	}
	wells := map[string]plateui.WellState{}
	for well, group := range plate.WellGroups() {
		fMap := copyStringMap(plate.WellFactors(well))
		for lName, lVals := range plate.Layers {
			if lv := strings.TrimSpace(lVals[well]); lv != "" {
				fMap[lName] = lv
			}
		}
		roleVal := plate.Roles[well]
		if excludedSet[strings.ToUpper(well)] && roleVal == "" {
			roleVal = "blank"
		}
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  plate.Samples[well],
			Replicate: plate.Replicates[well],
			Role:      roleVal,
			Factors:   fMap,
		}
	}
	for lName, lVals := range plate.Layers {
		for well, lv := range lVals {
			if strings.TrimSpace(lv) == "" {
				continue
			}
			ws := wells[well]
			if ws.Factors == nil {
				ws.Factors = map[string]string{}
			}
			ws.Factors[lName] = lv
			wells[well] = ws
		}
	}

	selected := v.plateSelections[plate.ID]
	idxMap := plateGroupPaletteMap(v.Doc, plate)
	lblMap := PlateGroupLabelMap(v.Doc)
	canEdit := v.Can(PermDocumentEdit) && !v.ReadOnly

	baseProps := plateui.Props{
		Wells:       wells,
		Rows:        geometry.Rows,
		Cols:        geometry.Columns,
		Topology:    plate.Topology,
		Roles:       plate.Roles,
		Interactive: canEdit || (v.LabMode && !v.ReadOnly),
		SelectedIDs: selected,
		OnSelect: func(ids []string) {
			v.plateSelections[plate.ID] = ids
			v.invalidate()
		},
		ColorBy:     colorBy,
		FactorKey:   factorKey,
		GroupIndex:  idxMap,
		GroupLabels: lblMap,
		ExcludedIDs: excludedSet,
		State:       st,
	}

	inlineProps := baseProps
	inlineProps.MobileCompact = true
	inlineProps.OnOpenFullscreen = func() {
		st.ResetZoom()
		*open = true
		v.invalidate()
	}
	plateui.View(inlineProps)

	title := strings.TrimSpace(plate.Title)
	if title == "" {
		title = fmt.Sprintf("%d 孔板", plate.Format)
	}

	openSig := boolSignalFromPtr(v, "pl-mob-sheet-open:"+plate.ID, open)
	dismiss := func() {
		*open = false
		openSig.Set(false)
		v.invalidate()
	}
	ui.Show(openSig.Get, func() {
		ui.Overlay(func() {
			scrim := ui.Box().Key("pl-mob-studio-scrim:"+plate.ID).Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Background(tok.Scrim),
			).Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).OnClick(dismiss)
			scrim.Children(func() {
				panel := ui.Column().Key("pl-mob-studio-panel:"+plate.ID).Style(
					style.Position(style.Absolute),
					style.Left(0), style.Right(0), style.Bottom(0),
					style.Height(style.Percent(94)),
					style.Background(tok.Canvas),
					style.Radius(float32(tok.PanelRadius)),
					style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: float32(tok.Spacing16), Color: tok.ShadowAmbient}),
				).Role(ui.RoleDialog).Label(title).OnClick(func() {})
				panel.Children(func() {
					sz := c.Size().Peek()
					vw := sz.Width
					bottomSafe := c.SafeArea().Peek().Bottom
					ui.Box().Style(
						style.Width(float32(tok.Spacing32)+float32(tok.Spacing4)),
						style.Height(float32(tok.Spacing4)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.TextMuted.Alpha(0.35)),
						style.AlignSelf(style.Center),
						style.NoShrink(true),
						style.Margin(float32(tok.Spacing8), 0, float32(tok.Spacing4), 0),
					)
					fitZoom := plateui.ComputeFullscreenFitZoom(vw, geometry.Rows, geometry.Columns, plate.Topology, tok)
					maxZoom := float32(4)
					if geometry.Rows*geometry.Columns > 96 {
						maxZoom = 6
					}
					zoomSig := st.EnsureZoom()

					draft := v.plateInputDrafts[plate.ID]
					if draft == nil {
						empty := ""
						draft = &empty
						v.plateInputDrafts[plate.ID] = draft
					}
					draftSig := stringSignalFromPtr(v, "pl-mob-draft:"+plate.ID, draft)

					ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(float32(tok.Spacing12), float32(tok.Spacing12), float32(tok.Spacing12)+bottomSafe, float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
						// Header
						ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
								assignedCount, _ := plateui.CountAssignedWellsIncludingPBS(wells, plate.Roles, geometry.Rows, geometry.Columns, false)
								sub := fmt.Sprintf("已排 %d / %d 孔 · 已选 %d 孔", assignedCount, geometry.Rows*geometry.Columns, len(selected))
								ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true)).ContentTransition(ui.ContentTransition{Numeric: true})
							})
							compactIconButton(lucide.ZoomOut(), "缩小孔板").OnClick(func() {
								cur := zoomSig.Peek()
								if cur.Scale <= 0 {
									cur.Scale = 1
								}
								cur.Scale = max(1, cur.Scale-0.5)
								zoomSig.Set(cur)
							})
							ui.DynamicOn(func() float32 { return zoomSig.Get().Scale }, func(sc float32) {
								if sc <= 0 {
									sc = 1
								}
								ui.Textf("%.0f%%", sc*100).
									Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							})
							compactIconButton(lucide.ZoomIn(), "放大孔板").OnClick(func() {
								cur := zoomSig.Peek()
								if cur.Scale <= 0 {
									cur.Scale = 1
								}
								cur.Scale = min(maxZoom, cur.Scale+0.5)
								zoomSig.Set(cur)
							})
							components.Button("重置", components.ButtonGhost).OnClick(func() {
								st.ResetZoom()
							})
							components.Button("完成", components.ButtonPrimary).Style(style.MinHeight(float32(tok.ButtonHeight))).OnClick(func() {
								mygo.Haptics.Light()
								*open = false
								openSig.Set(false)
								v.invalidate()
							})
						})

						// Pinch-zoomable grid
						zoomBox := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip))
						zoomBox.Children(func() {
							mobile.Zoomable(zoomSig, mobile.ZoomOptions{
								Min:       1,
								Max:       maxZoom,
								DoubleTap: 2.2,
							}, func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing8))).Children(func() {
									sheetProps := baseProps
									sheetProps.FullscreenSheet = true
									sheetProps.MobileCompact = false
									sheetProps.Zoom = fitZoom
									sheetProps.TouchMode = &st.TouchMode
									plateui.View(sheetProps)
								})
							}).Style(style.Width(style.Fill), style.Height(style.Fill))
						})

						// Bottom 3-mode touch selector
						plateui.RenderTouchModeSelector(st, func() {
							v.plateSelections[plate.ID] = nil
							v.invalidate()
						})

						// Thumb-friendly group assignment & quick annotation bar
						if canEdit {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									components.TextBox(draftSig, components.TextBoxOptions{
										Placeholder: "输入分组/样本（如 WT、Vehicle、100/2 uM）",
									}).Style(style.Width(style.Fill))
								})
								components.Button("标注", components.ButtonPrimary).
									Style(style.MinHeight(float32(tok.Spacing48))).
									Disabled(func() bool {
										return len(selected) == 0 || strings.TrimSpace(draftSig.Get()) == ""
									}).
									OnClick(func() {
										if err := v.applyUnifiedPlateInput(plate, ownerStepID, selected, *draft); err != nil {
											v.PlateSampleError = err.Error()
										} else {
											mygo.Haptics.Success()
											v.PlateSampleError = ""
											*draft = ""
											draftSig.Set("")
											v.plateSelections[plate.ID] = nil
										}
										v.invalidate()
									})
							})

							var groups []string
							seenGrp := map[string]bool{}
							if v.Doc != nil {
								for _, g := range v.Doc.GroupList() {
									if g.ID != "" && !seenGrp[g.ID] {
										seenGrp[g.ID] = true
										groups = append(groups, g.ID)
									}
								}
							}
							for _, gid := range plate.GroupNames() {
								if gid != "" && !seenGrp[gid] {
									seenGrp[gid] = true
									groups = append(groups, gid)
								}
							}
							grpScrollSt := v.ensureGFMTableScroll("pl-mob-grp:" + plate.ID)
							grpScroll := ui.ScrollView().Scrollbars(false).Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Key("pl-mob-grp-scroll:" + plate.ID).TrackScroll(grpScrollSt)
							ui.Effect(func() {
								theme.ApplyEdgeFadeX(grpScroll, tok, grpScrollSt.X() > 2, grpScrollSt.MaxX() > 2 && grpScrollSt.X() < grpScrollSt.MaxX()-2)
							})
							grpScroll.Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									for _, gid := range groups {
										gid := gid
										lbl := firstNonEmpty(lblMap[gid], gid)
										chip := ui.ButtonBase().Key("studio-sheet-grp-"+gid).Label("归入分组 "+lbl).
											Style(style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border)).
											OnClick(func() {
												curSel := v.plateSelections[plate.ID]
												if len(curSel) == 0 {
													v.PlateSampleError = "请先点选或涂抹要标注的孔位"
													v.invalidate()
													return
												}
												if err := v.applyUnifiedPlateInput(plate, ownerStepID, curSel, gid); err != nil {
													v.PlateSampleError = err.Error()
													v.invalidate()
													return
												}
												mygo.Haptics.Success()
												v.PlateSampleError = ""
												v.plateSelections[plate.ID] = nil
												v.invalidate()
											})
										chip.Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												ui.Box().
													Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)))
												ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
											})
										})
									}
									components.Button("空白(PBS)", components.ButtonSecondary).Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
										curSel := v.plateSelections[plate.ID]
										if len(curSel) > 0 {
											mygo.Haptics.Success()
											_ = v.applyUnifiedPlateInput(plate, ownerStepID, curSel, "空白")
											v.plateSelections[plate.ID] = nil
											v.invalidate()
										}
									})
									if len(selected) > 0 {
										components.Button("清空所选", components.ButtonGhost).Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
											curSel := v.plateSelections[plate.ID]
											mygo.Haptics.Light()
											if v.OnClearWells != nil && ownerStepID == "" {
												v.OnClearWells(plate.ID, append([]string(nil), curSel...))
											} else {
												_ = v.assign(curSel, "")
											}
											v.plateSelections[plate.ID] = nil
											v.invalidate()
										})
									}
								})
							})
						}

						if v.PlateSampleError != "" {
							ui.Text(v.PlateSampleError).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
						}
					})
				})
			})
		})
	})
}

// PlateKeyState tracks the active keyboard cursor and Shift-selection anchor for
// deterministic pure-keyboard navigation on 96/384-well plates.
type PlateKeyState struct {
	Active        bool
	CursorRow     int // 0-based row index (A=0)
	CursorCol     int // 0-based column index (1=0)
	AnchorRow     int
	AnchorCol     int
	HasAnchor     bool
	SelectedWells []string
}

func formatPlateWellCoord(row, col int) string {
	if row < 0 {
		row = 0
	}
	if col < 0 {
		col = 0
	}
	return fmt.Sprintf("%c%d", 'A'+row, col+1)
}

func plateGroupOrderForKeyboard(doc *Document, pl *Plate) []string {
	var order []string
	seen := map[string]bool{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		order = append(order, id)
	}
	if doc != nil {
		for _, g := range doc.GroupList() {
			add(g.ID)
		}
	}
	if pl != nil {
		for _, gid := range pl.GroupNames() {
			add(gid)
		}
	}
	return order
}

func clampIntRange(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func selectPlateRectangle(rows, cols, r0, c0, r1, c1 int) []string {
	if rows <= 0 || cols <= 0 {
		return nil
	}
	r0 = clampIntRange(r0, 0, rows-1)
	r1 = clampIntRange(r1, 0, rows-1)
	c0 = clampIntRange(c0, 0, cols-1)
	c1 = clampIntRange(c1, 0, cols-1)
	if r0 > r1 {
		r0, r1 = r1, r0
	}
	if c0 > c1 {
		c0, c1 = c1, c0
	}
	out := make([]string, 0, (r1-r0+1)*(c1-c0+1))
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			out = append(out, formatPlateWellCoord(r, c))
		}
	}
	return out
}

// ApplyPlateKeyAction applies a single pure-keyboard action ("up", "down",
// "left", "right", "space", or digits "1"-"9") to a plate and PlateKeyState.
// It returns mutated=true when the plate's group assignments or excluded wells changed.
func ApplyPlateKeyAction(pl *Plate, state *PlateKeyState, key string, shift bool, groupOrder []string) (mutated bool) {
	if pl == nil || state == nil {
		return false
	}
	geom, ok := geometryForPlate(pl.Format, pl.Topology, pl.Rows, pl.Columns)
	if !ok || geom.Rows <= 0 || geom.Columns <= 0 {
		return false
	}
	rows, cols := geom.Rows, geom.Columns

	syncCursorFromSelection := func() {
		if !state.Active {
			if len(state.SelectedWells) > 0 {
				if r, col1, ok := parseWellCoord(strings.ToUpper(strings.TrimSpace(state.SelectedWells[0]))); ok {
					state.CursorRow = clampIntRange(r, 0, rows-1)
					state.CursorCol = clampIntRange(col1-1, 0, cols-1)
					state.AnchorRow = state.CursorRow
					state.AnchorCol = state.CursorCol
					state.HasAnchor = true
					state.Active = true
					return
				}
			}
			state.CursorRow = 0
			state.CursorCol = 0
			state.AnchorRow = 0
			state.AnchorCol = 0
			state.HasAnchor = true
			state.Active = true
			return
		}
		state.CursorRow = clampIntRange(state.CursorRow, 0, rows-1)
		state.CursorCol = clampIntRange(state.CursorCol, 0, cols-1)
		if !state.HasAnchor {
			state.AnchorRow = state.CursorRow
			state.AnchorCol = state.CursorCol
			state.HasAnchor = true
		}
	}

	k := strings.ToLower(strings.TrimSpace(key))
	dr, dc := 0, 0
	isArrow := false
	switch k {
	case "up", "arrowup":
		dr, isArrow = -1, true
	case "down", "arrowdown":
		dr, isArrow = 1, true
	case "left", "arrowleft":
		dc, isArrow = -1, true
	case "right", "arrowright":
		dc, isArrow = 1, true
	}
	if isArrow {
		wasInactive := !state.Active && len(state.SelectedWells) == 0
		syncCursorFromSelection()
		if shift {
			if !state.HasAnchor {
				state.AnchorRow = state.CursorRow
				state.AnchorCol = state.CursorCol
				state.HasAnchor = true
			}
			state.CursorRow = clampIntRange(state.CursorRow+dr, 0, rows-1)
			state.CursorCol = clampIntRange(state.CursorCol+dc, 0, cols-1)
			state.SelectedWells = selectPlateRectangle(rows, cols, state.AnchorRow, state.AnchorCol, state.CursorRow, state.CursorCol)
			return false
		}
		if !wasInactive {
			state.CursorRow = clampIntRange(state.CursorRow+dr, 0, rows-1)
			state.CursorCol = clampIntRange(state.CursorCol+dc, 0, cols-1)
		}
		state.AnchorRow = state.CursorRow
		state.AnchorCol = state.CursorCol
		state.HasAnchor = true
		state.SelectedWells = []string{formatPlateWellCoord(state.CursorRow, state.CursorCol)}
		return false
	}

	if k == "space" || key == " " {
		if len(state.SelectedWells) == 0 {
			return false
		}
		cur := map[string]bool{}
		for _, ew := range pl.ExcludedWells {
			if uw := strings.ToUpper(strings.TrimSpace(ew)); uw != "" {
				cur[uw] = true
			}
		}
		allExcluded := true
		for _, w := range state.SelectedWells {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw != "" && !cur[uw] {
				allExcluded = false
				break
			}
		}
		for _, w := range state.SelectedWells {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw == "" {
				continue
			}
			if allExcluded {
				delete(cur, uw)
			} else {
				cur[uw] = true
			}
		}
		var out []string
		for w := range cur {
			out = append(out, w)
		}
		sort.Strings(out)
		pl.ExcludedWells = out
		return true
	}

	if len(k) == 1 && k[0] >= '1' && k[0] <= '9' {
		idx := int(k[0] - '1')
		if idx < 0 || idx >= len(groupOrder) || len(state.SelectedWells) == 0 {
			return false
		}
		targetGroup := strings.TrimSpace(groupOrder[idx])
		if targetGroup == "" {
			return false
		}
		sel := make([]string, 0, len(state.SelectedWells))
		seenSel := map[string]bool{}
		for _, w := range state.SelectedWells {
			uw := strings.ToUpper(strings.TrimSpace(w))
			if uw != "" && !seenSel[uw] {
				seenSel[uw] = true
				sel = append(sel, uw)
			}
		}
		if len(sel) == 0 {
			return false
		}
		if pl.Groups == nil {
			pl.Groups = map[string][]string{}
		}
		for gid, ws := range pl.Groups {
			pl.Groups[gid] = removeWellsFromList(ws, sel)
			if len(pl.Groups[gid]) == 0 && gid != targetGroup {
				delete(pl.Groups, gid)
			}
		}
		pl.Groups[targetGroup] = appendSortedUnique(pl.Groups[targetGroup], sel...)
		return true
	}

	return false
}
