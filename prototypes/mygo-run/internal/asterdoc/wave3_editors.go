package asterdoc

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
)

type cachedAllocState struct {
	sig   string
	state *vizui.AllocationMatrixBlockState
}

type cachedSlideRackState struct {
	sig   string
	state *vizui.SlideRackBlockState
}

type cachedTimelineState struct {
	sig   string
	state *vizui.ProportionalTimelineState
}

type cachedImageCompareState struct {
	sig   string
	state *vizui.ImageCompareBlockState
}

func viewModeToVizMode(m Mode) string {
	switch m {
	case ModeRun:
		return "run"
	case ModeDesign:
		return "design"
	default:
		return "reading"
	}
}

func stripModuleMetaKeys(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k == "kind" || k == "id" || k == "schema" {
			continue
		}
		out[k] = v
	}
	return out
}

func (v *View) storeExternalBlob(filename string, data []byte) (ExternalAttachmentRef, error) {
	if v == nil {
		return ExternalAttachmentRef{}, fmt.Errorf("view unavailable")
	}
	if v.OnStoreExternalAttachment != nil {
		return v.OnStoreExternalAttachment(filename, data)
	}
	if v.ExternalAttachmentStore != nil {
		return v.ExternalAttachmentStore.StoreExternalAttachment(data, filename, "application/octet-stream")
	}
	return ExternalAttachmentRef{}, fmt.Errorf("未配置外部附件存储")
}

func (v *View) readExternalBlob(ref ExternalAttachmentRef) ([]byte, error) {
	if v == nil {
		return nil, fmt.Errorf("view unavailable")
	}
	if v.OnReadExternalAttachment != nil {
		return v.OnReadExternalAttachment(ref)
	}
	if v.ExternalAttachmentStore != nil {
		return v.ExternalAttachmentStore.ReadAndVerifyExternalAttachment(ref)
	}
	return nil, fmt.Errorf("未配置外部附件读取器")
}

func (v *View) renderAllocationMatrix(tok theme.Tokens, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	parsed, err := coreasterdoc.ParseAllocationMatrix(data)
	if err != nil {
		v.moduleError(err)
		return
	}
	sig := fmt.Sprintf("t=%s|a=%d|s=%d|c=%d|%v", parsed.Title, len(parsed.Assays), len(parsed.Samples), len(parsed.Controls), data["rows"])
	if v.vizAllocStates == nil {
		v.vizAllocStates = map[string]*cachedAllocState{}
	}
	cached := v.vizAllocStates[moduleID]
	if cached == nil {
		st := vizui.NewAllocationMatrixBlockState(moduleID, parsed)
		cached = &cachedAllocState{sig: sig, state: st}
		v.vizAllocStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = parsed
		cached.state.Title = parsed.Title
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Title = parsed.Title
	st.Mode = viewModeToVizMode(v.Mode)
	st.ReadOnly = v.ReadOnly || (v.Mode == ModeDesign && !editableDesign)
	st.Embedded = v.StepID != ""
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	st.SyncDiffNotice = ""
	if v.Doc != nil {
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			if m.Kind == "plate" && m.Plate != nil && coreasterdoc.IsSlideRackPlate(localPlateToCorePlate(m.Plate)) {
				if m.Plate.Layers != nil && m.Plate.Layers["allocation_ref"]["1"] == moduleID {
					if existingRack, ok := coreasterdoc.ParseSlideRackFromPlate(localPlateToCorePlate(m.Plate)); ok {
						diff := coreasterdoc.DiffSlideRackAgainstAllocation(st.Model, existingRack, 1, "independent")
						if diff.Changed {
							st.SyncDiffNotice = diff.Summary
						}
					}
					break
				}
			}
		}
	}
	st.OnChange = func() {
		serialized := coreasterdoc.SerializeAllocationMatrix(moduleID, st.Model.Title, st.Model)
		patch := stripModuleMetaKeys(serialized)
		cached.sig = fmt.Sprintf("t=%s|a=%d|s=%d|c=%d|%v", st.Model.Title, len(st.Model.Assays), len(st.Model.Samples), len(st.Model.Controls), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	st.OnSyncSlide = func(model coreasterdoc.AllocationMatrixModel) {
		v.syncSlideRackFromAllocation(moduleID, model)
	}
	mobile := isMobileAsterdocViewport(v)
	if st.Embedded {
		vizui.RenderAllocationMatrixContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderAllocationMatrixBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) syncSlideRackFromAllocation(allocID string, model coreasterdoc.AllocationMatrixModel) {
	v.syncSlideRackToPlate(allocID, model, "")
}

func (v *View) syncSlideRackToPlate(allocID string, model coreasterdoc.AllocationMatrixModel, targetPlateID string) {
	if v == nil || v.Doc == nil {
		return
	}
	rack := coreasterdoc.GenerateSlideRackFromAllocation(model, 1, "independent")
	rack.AllocationRef = allocID
	flat, _ := flattenModules(v.Doc.Modules)
	var existing *Plate
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil && coreasterdoc.IsSlideRackPlate(localPlateToCorePlate(m.Plate)) {
			if targetPlateID != "" && m.Plate.ID == targetPlateID {
				existing = m.Plate
				break
			}
			if existing == nil {
				existing = m.Plate
			}
			if targetPlateID == "" && m.Plate.Layers != nil && m.Plate.Layers["allocation_ref"]["1"] == allocID {
				existing = m.Plate
				break
			}
		}
	}
	if existing != nil {
		existingOwner := findModuleOwnerStepID(v.Doc, existing.ID)
		built := coreasterdoc.BuildPlateFromSlideRack(existing.ID, firstNonEmpty(existing.Title, "玻片与染色架布局"), rack)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		if existingOwner != "" && v.OnUpdateStepBlock != nil {
			v.OnUpdateStepBlock(existingOwner, existing.ID, patch)
			v.invalidate()
			return
		}
		v.emitAnyModuleEdit(existing.ID, patch)
		return
	}
	newID := nextUniqueBlockID(v.Doc, "slide-rack")
	built := coreasterdoc.BuildPlateFromSlideRack(newID, "玻片与染色架布局", rack)
	filterCorePlateGroupsToDoc(v.Doc, built)
	blk := corePlateToLocalMap(built)
	if v.StepID != "" && v.OnInsertStepBlock != nil {
		v.OnInsertStepBlock(v.StepID, -1, blk)
		v.invalidate()
		return
	}
	if v.OnAddModule != nil {
		v.OnAddModule(blk)
		v.invalidate()
		return
	}
	if v.OnChange != nil {
		if nextSrc, _, err := InsertTopLevelModuleInSource(v.Doc.Source, -1, blk); err == nil {
			v.OnChange(nextSrc)
			v.invalidate()
		}
	}
}

func (v *View) renderSlideRack(p *Plate) {
	if v == nil || p == nil {
		return
	}
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	coreP := localPlateToCorePlate(p)
	model, ok := coreasterdoc.ParseSlideRackFromPlate(coreP)
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|p=%d|r=%d|vol=%.2f|%v|%v", model.Title, len(model.Panels), len(model.Regions), model.DefaultVolumePerRegionUL, p.Groups, p.Layers)
	if v.vizSlideRackStates == nil {
		v.vizSlideRackStates = map[string]*cachedSlideRackState{}
	}
	cached := v.vizSlideRackStates[p.ID]
	if cached == nil {
		st := vizui.NewSlideRackBlockState(p.ID, model)
		cached = &cachedSlideRackState{sig: sig, state: st}
		v.vizSlideRackStates[p.ID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.state.Title = model.Title
		cached.sig = sig
	}
	st := cached.state
	st.ID = p.ID
	st.Title = model.Title
	st.Mode = viewModeToVizMode(v.Mode)
	st.ReadOnly = v.ReadOnly || (v.Mode == ModeDesign && !editableDesign)
	st.Embedded = v.StepID != ""
	if mod := findModuleByID(v.Doc, p.ID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	st.OnChange = func() {
		built := coreasterdoc.BuildPlateFromSlideRack(p.ID, st.Model.Title, st.Model)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		// Ensure cleared optional keys override previous YAML keys.
		for _, optKey := range []string{"excluded_wells", "samples", "roles", "layers", "groups"} {
			if _, exists := patch[optKey]; !exists {
				patch[optKey] = nil
			}
		}
		cached.sig = fmt.Sprintf("t=%s|p=%d|r=%d|vol=%.2f|%v|%v", st.Model.Title, len(st.Model.Panels), len(st.Model.Regions), st.Model.DefaultVolumePerRegionUL, patch["groups"], patch["layers"])
		v.emitModuleSelfEdit(p.ID, patch)
	}
	st.OnSyncAlloc = nil
	if v.Doc != nil {
		refAllocID := ""
		if p.Layers != nil && p.Layers["allocation_ref"] != nil {
			refAllocID = strings.TrimSpace(p.Layers["allocation_ref"]["1"])
		}
		var matchedAlloc *Module
		flat, _ := flattenModules(v.Doc.Modules)
		for i := range flat {
			m := &flat[i]
			if m.Kind == "data_table" && coreasterdoc.IsAllocationMatrixModule(m.Data) {
				if refAllocID != "" && m.ID == refAllocID {
					matchedAlloc = m
					break
				}
				if matchedAlloc == nil {
					matchedAlloc = m
				}
			}
		}
		if matchedAlloc != nil {
			allocID := matchedAlloc.ID
			allocData := matchedAlloc.Data
			st.OnSyncAlloc = func() {
				if allocModel, pErr := coreasterdoc.ParseAllocationMatrix(allocData); pErr == nil {
					v.syncSlideRackToPlate(allocID, allocModel, p.ID)
				}
			}
		}
	}
	mobile := isMobileAsterdocViewport(v)
	if st.Embedded {
		vizui.RenderSlideRackContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderSlideRackBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) renderProportionalTimeline(tok theme.Tokens, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	now := time.Now()
	model := coreasterdoc.ParseProportionalTimelineFromTimer(data, now)
	sig := fmt.Sprintf("t=%s|n=%d|%v", model.Title, len(model.Intervals), data["phases"])
	if v.vizTimelineStates == nil {
		v.vizTimelineStates = map[string]*cachedTimelineState{}
	}
	cached := v.vizTimelineStates[moduleID]
	if cached == nil {
		st := vizui.NewProportionalTimelineState(moduleID, model)
		cached = &cachedTimelineState{sig: sig, state: st}
		v.vizTimelineStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.state.Title = model.Title
		coreasterdoc.ComputeTimelineMetrics(&cached.state.Model, now)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Title = model.Title
	st.Mode = viewModeToVizMode(v.Mode)
	st.ReadOnly = v.ReadOnly || (v.Mode == ModeDesign && !editableDesign)
	st.Embedded = v.StepID != ""
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	if v.Mode == ModeRun && v.OnTimerAction != nil {
		st.OnChange = nil
	} else {
		st.OnChange = func() {
			serialized := coreasterdoc.SerializeProportionalTimelineToTimer(moduleID, st.Model.Title, st.Model)
			patch := stripModuleMetaKeys(serialized)
			cached.sig = fmt.Sprintf("t=%s|n=%d|%v", st.Model.Title, len(st.Model.Intervals), patch["phases"])
			v.emitModuleSelfEdit(moduleID, patch)
		}
	}
	if v.OnTimerAction != nil {
		st.OnRunAction = func(intervalID, action string, manualActualMin *float64) {
			cmd := action + ":" + intervalID
			if manualActualMin != nil {
				cmd = fmt.Sprintf("%s:%s:%g", action, intervalID, *manualActualMin)
			}
			v.OnTimerAction(v.StepID, moduleID, cmd)
		}
	} else {
		st.OnRunAction = nil
	}
	mobile := isMobileAsterdocViewport(v)
	if st.Embedded {
		vizui.RenderProportionalTimelineContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderProportionalTimelineBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) renderImageCompare(tok theme.Tokens, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	model, ok := coreasterdoc.ParseImageCompareFromAttachment(data)
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|c=%d|ch=%d|s=%d|%v", model.Title, len(model.Conditions), len(model.Channels), len(model.Slots), data["files"])
	if v.vizImageCompareStates == nil {
		v.vizImageCompareStates = map[string]*cachedImageCompareState{}
	}
	cached := v.vizImageCompareStates[moduleID]
	if cached == nil {
		st := vizui.NewImageCompareBlockState(moduleID, model)
		cached = &cachedImageCompareState{sig: sig, state: st}
		v.vizImageCompareStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.state.Title = model.Title
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Title = model.Title
	st.Mode = viewModeToVizMode(v.Mode)
	st.ReadOnly = v.ReadOnly || (v.Mode == ModeDesign && !editableDesign)
	st.Embedded = v.StepID != ""
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		st.Density = ReadModuleDensityDirective(mod.Body)
	}
	st.LoadImage = func(assetPath string) ui.ImageSource {
		p := strings.TrimSpace(assetPath)
		if p == "" {
			return nil
		}
		if v.imgCache != nil {
			if img, hit := v.imgCache[p]; hit {
				return img
			}
		}
		// Prefer verified external blob store when SHA-256 metadata is present on the slot.
		if v.OnReadExternalAttachment != nil || v.ExternalAttachmentStore != nil {
			var wantSHA string
			for _, sl := range st.Model.Slots {
				if sl.AssetPath == p && sl.SHA256 != "" {
					wantSHA = sl.SHA256
					break
				}
			}
			if raw, rErr := v.readExternalBlob(ExternalAttachmentRef{AssetPath: p, SHA256: wantSHA}); rErr == nil && len(raw) > 0 {
				if img, dErr := ui.DecodeImage(raw); dErr == nil {
					if v.imgCache == nil {
						v.imgCache = map[string]ui.ImageSource{}
					}
					v.imgCache[p] = img
					return img
				}
			}
		}
		abs := resolveFigurePath(v.BaseDir, p)
		if abs != "" {
			if _, statErr := os.Stat(abs); statErr == nil {
				img, _ := v.cachedImageFile(abs)
				return img
			}
		}
		if !filepath.IsAbs(p) && v.BaseDir != "" {
			alt := filepath.Join(v.BaseDir, filepath.FromSlash(strings.TrimPrefix(p, "./")))
			if img, _ := v.cachedImageFile(alt); img != nil {
				return img
			}
		}
		return nil
	}
	st.OnPickImport = func(slotID string) {
		if v.OnPickAttachmentForWell != nil {
			v.OnPickAttachmentForWell(v.StepID, moduleID, slotID)
			return
		}
		if v.OnPickAttachmentFile != nil {
			v.OnPickAttachmentFile(v.StepID, moduleID)
			return
		}
		if v.OnLinkAsset != nil {
			v.OnLinkAsset(v.StepID, moduleID, slotID)
		}
	}
	st.OnChange = func() {
		serialized := coreasterdoc.SerializeImageCompareToAttachment(moduleID, st.Model.Title, st.Model)
		patch := stripModuleMetaKeys(serialized)
		cached.sig = fmt.Sprintf("t=%s|c=%d|ch=%d|s=%d|%v", st.Model.Title, len(st.Model.Conditions), len(st.Model.Channels), len(st.Model.Slots), patch["files"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	mobile := isMobileAsterdocViewport(v)
	if st.Embedded {
		vizui.RenderImageCompareContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderImageCompareBlock(tok.Tokens, st, mobile)
	}
}

func uniqueSortedLayerValues(p *Plate, layerKey string) []string {
	if p == nil || p.Layers == nil {
		return nil
	}
	lm := p.Layers[layerKey]
	if len(lm) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, raw := range lm {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !seen[part] {
				seen[part] = true
				out = append(out, part)
			}
		}
	}
	sort.Strings(out)
	return out
}

func findModuleOwnerStepID(doc *Document, moduleID string) string {
	if doc == nil || moduleID == "" {
		return ""
	}
	for _, m := range doc.Modules {
		if m.Kind == "step" {
			for _, bm := range mapSlice(m.Data["blocks"]) {
				if textValue(bm, "id") == moduleID {
					return m.ID
				}
			}
		}
	}
	return ""
}
