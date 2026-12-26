package nousadapter

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

const runLoopFixtureAsterML = `---
asterml: "2.1"
title: "ELISA 闭环验证"
date: "2026-12-26"
stage: "in_progress"
---

# ELISA 闭环验证

` + "```asterlab" + `
kind: group_table
id: gt-assay
schema: 1
rows:
  - {id: ctrl, name: Control, role: control}
  - {id: treat, name: Treatment, role: treatment}
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-assay
schema: 1
title: "加样与检测"
blocks:
  - kind: checklist
    id: chk-assay
    schema: 1
    title: "加样核对"
    items:
      - {id: it-1, label: "确认标准品倍比稀释", done: false}
      - {id: it-2, label: "核对微孔板无气泡", done: false}
  - kind: param_table
    id: pt-assay
    schema: 1
    title: "反应参数"
    rows:
      - {key: temp, label: "孵育温度", value: 37, unit: "Cel", record_actual: true}
      - {key: od_wavelength, label: "检测波长", value: 450, unit: "nm", record_actual: true}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: pl-assay
schema: 1
title: "96孔板"
format: 96
groups:
  ctrl: [A1, A2, A3]
  treat: [B1, B2, B3]
` + "```" + `
`

func newClosedLoopTestHost(t *testing.T, docRel, docSrc string, modeLab bool) (*host.Host, *vault.LiveDocument, string) {
	t.Helper()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	var ld *vault.LiveDocument
	docAbs := ""
	if docRel != "" {
		docAbs = filepath.Join(root, filepath.FromSlash(docRel))
		if err := os.MkdirAll(filepath.Dir(docAbs), 0o755); err != nil {
			t.Fatalf("mkdir doc dir: %v", err)
		}
		if err := os.WriteFile(docAbs, []byte(docSrc), 0o644); err != nil {
			t.Fatalf("write doc: %v", err)
		}
		ds := vault.NewDocStore(v)
		ld, err = ds.Open(docRel)
		if err != nil {
			t.Fatalf("docStore.Open: %v", err)
		}
	}
	h := NewHost(DocProvider{
		VaultRoot: func() string { return root },
		Path:      func() string { return docAbs },
		Source: func() string {
			if ld != nil {
				return ld.Source
			}
			return ""
		},
		LiveDoc: func() *vault.LiveDocument { return ld },
		ModeLab: func() bool { return modeLab },
	})
	return h, ld, root
}

func runAct(t *testing.T, h *host.Host, action, target string, params map[string]any) (*host.WorkspaceEditPrepared, *host.WorkspaceEditResult) {
	t.Helper()
	ah := h.Workspace.(host.WorkspaceActionHost)
	ctx := context.Background()
	prep, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: action,
		Target: target,
		Params: params,
	})
	if err != nil {
		t.Fatalf("PrepareWorkspaceAction(%s, %s) failed: %v", action, target, err)
	}
	res, err := ah.CommitWorkspaceAction(ctx, prep)
	if err != nil {
		t.Fatalf("CommitWorkspaceAction(%s, %s) failed: %v", action, target, err)
	}
	return prep, res
}

func TestClosedLoop_RunActionsAndReadParity(t *testing.T) {
	h, ld, _ := newClosedLoopTestHost(t, "elisa.asterml", runLoopFixtureAsterML, true)
	ctx := context.Background()

	// 1. read("run://active") exposes checklist (done+checked), param_tables (module_id+key), and plates (plate_id).
	rawRun, err := h.Workspace.ReadWorkspace("run://active", "", 0, 0)
	if err != nil {
		t.Fatalf("read run://active: %v", err)
	}
	var runData map[string]any
	if err := json.Unmarshal([]byte(rawRun), &runData); err != nil {
		t.Fatalf("unmarshal run://active: %v", err)
	}
	if !strings.Contains(rawRun, `"pt-assay"`) || !strings.Contains(rawRun, `"temp"`) {
		t.Fatalf("run://active missing param_table module_id/key: %s", rawRun)
	}
	if !strings.Contains(rawRun, `"pl-assay"`) {
		t.Fatalf("run://active missing plate_id: %s", rawRun)
	}

	// 2. run.check using step_id + item_index + checked:true resolves checklist & item_id and sets done:true.
	_, resCheck := runAct(t, h, "run.check", "run://active", map[string]any{
		"step_id":    "step-assay",
		"item_index": 1,
		"checked":    true,
	})
	if !resCheck.OK {
		t.Fatalf("run.check not OK: %+v", resCheck)
	}
	rawRunAfterCheck, _ := h.Workspace.ReadWorkspace("run://active", "", 0, 0)
	var afterCheck struct {
		Checklist []struct {
			ID      string `json:"id"`
			Done    bool   `json:"done"`
			Checked bool   `json:"checked"`
		} `json:"checklist"`
	}
	if err := json.Unmarshal([]byte(rawRunAfterCheck), &afterCheck); err != nil {
		t.Fatalf("unmarshal checklist: %v", err)
	}
	foundIt2Done := false
	for _, it := range afterCheck.Checklist {
		if it.ID == "it-2" && it.Done && it.Checked {
			foundIt2Done = true
		}
	}
	if !foundIt2Done {
		t.Fatalf("expected it-2 done=true & checked=true in run://active, got: %s", rawRunAfterCheck)
	}

	// 3. run.actual using module_id + param + actual_value + unit persists actual on disk.
	_, resAct := runAct(t, h, "run.actual", "run://active", map[string]any{
		"module_id":    "pt-assay",
		"param":        "temp",
		"actual_value": 37.2,
		"unit":         "°C",
	})
	if !resAct.OK {
		t.Fatalf("run.actual not OK: %+v", resAct)
	}
	rawRunAfterAct, _ := h.Workspace.ReadWorkspace("run://active", "", 0, 0)
	if !strings.Contains(rawRunAfterAct, `37.2`) {
		t.Fatalf("expected actual 37.2 in run://active, got: %s", rawRunAfterAct)
	}

	// 4. run.exclude_wells OMITTING `excluded` MUST default excluded=true (and persist B2, B3)!
	_, resExcl := runAct(t, h, "run.exclude_wells", "run://active", map[string]any{
		"plate_id": "pl-assay",
		"wells":    []any{"B2", "B3"},
		"reason":   "气泡干扰",
	})
	if !resExcl.OK {
		t.Fatalf("run.exclude_wells not OK: %+v", resExcl)
	}
	if resExcl.Data["excluded"] != true {
		t.Fatalf("expected run.exclude_wells default excluded=true, got %+v", resExcl.Data)
	}
	rawRunAfterExcl, _ := h.Workspace.ReadWorkspace("run://active", "", 0, 0)
	if !strings.Contains(rawRunAfterExcl, `"B2"`) || !strings.Contains(rawRunAfterExcl, `"B3"`) {
		t.Fatalf("expected B2/B3 in excluded_wells, got: %s", rawRunAfterExcl)
	}

	// Explicitly passing excluded:false restores B2 while keeping B3 excluded.
	runAct(t, h, "run.exclude_wells", "run://active", map[string]any{
		"plate_id": "pl-assay",
		"wells":    []any{"B2"},
		"excluded": false,
	})
	rawRunAfterRestore, _ := h.Workspace.ReadWorkspace("run://active", "", 0, 0)
	var afterRestore struct {
		Plates []struct {
			PlateID       string   `json:"plate_id"`
			ExcludedWells []string `json:"excluded_wells"`
		} `json:"plates"`
	}
	if err := json.Unmarshal([]byte(rawRunAfterRestore), &afterRestore); err != nil {
		t.Fatalf("unmarshal plates: %v", err)
	}
	if len(afterRestore.Plates) != 1 || len(afterRestore.Plates[0].ExcludedWells) != 1 || afterRestore.Plates[0].ExcludedWells[0] != "B3" {
		t.Fatalf("expected only [B3] excluded after restoring B2, got %+v", afterRestore.Plates)
	}

	// 5. run.unblind respects unsaved draft protection (tx.ErrUnsavedDraft) and writes safely when clean.
	ld.Source = ld.Source + "\nunsaved human typing\n"
	ld.Dirty = true
	ah := h.Workspace.(host.WorkspaceActionHost)
	unblindPrep, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "run.unblind",
		Target: "run://active",
		Params: map[string]any{"operator": "张博士", "reason": "统计复盘"},
	})
	if err != nil {
		t.Fatalf("prepare run.unblind: %v", err)
	}
	if _, err := ah.CommitWorkspaceAction(ctx, unblindPrep); !errors.Is(err, tx.ErrUnsavedDraft) {
		t.Fatalf("expected tx.ErrUnsavedDraft when ld.Dirty=true, got: %v", err)
	}

	// Clean buffer -> unblind succeeds and appends [AUDIT] via LiveDocument.
	if _, err := ld.ReloadIfExternalChanged(); err != nil {
		t.Fatalf("reload: %v", err)
	}
	rawDisk, _ := os.ReadFile(ld.AbsPath)
	ld.Source = string(rawDisk)
	ld.Dirty = false
	resUnblind, err := ah.CommitWorkspaceAction(ctx, unblindPrep)
	if err != nil || !resUnblind.OK {
		t.Fatalf("commit run.unblind when clean failed: res=%+v err=%v", resUnblind, err)
	}
	if !strings.Contains(ld.Source, "> [AUDIT] UNBLINDED") {
		t.Fatalf("expected audit trail in LiveDocument after run.unblind")
	}
}

func TestClosedLoop_PantryDispenseUnitValidationAndPartialDiscard(t *testing.T) {
	h, _, _ := newClosedLoopTestHost(t, "", "", false)
	ctx := context.Background()
	ah := h.Workspace.(host.WorkspaceActionHost)

	runAct(t, h, "pantry.upsert", "pantry://items", map[string]any{
		"id":            "pbs-1",
		"name":          "PBS 缓冲液",
		"remaining_qty": 10.0,
		"qty_unit":      "mL",
	})

	// Incompatible unit (50 mg from mL) MUST be rejected with [UNIT_MISMATCH] + hint.
	prepBad, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "pantry.dispense",
		Target: "pantry://item/pbs-1",
		Params: map[string]any{"qty": 50, "unit": "mg"},
	})
	if err != nil {
		t.Fatalf("prepare dispense: %v", err)
	}
	if _, err := ah.CommitWorkspaceAction(ctx, prepBad); err == nil || !strings.Contains(err.Error(), "[UNIT_MISMATCH]") || !strings.Contains(err.Error(), "hint:") {
		t.Fatalf("expected [UNIT_MISMATCH] with hint for 50 mg from mL, got: %v", err)
	}

	// Compatible cross-unit dispense (500 uL from 10 mL) succeeds and returns remaining_qty=9.5, qty_unit="mL".
	_, resDisp := runAct(t, h, "pantry.dispense", "pantry://item/pbs-1", map[string]any{
		"qty":  500,
		"unit": "uL",
	})
	if resDisp.Data == nil || resDisp.Data["remaining_qty"] != 9.5 || resDisp.Data["qty_unit"] != "mL" {
		t.Fatalf("expected Data remaining_qty=9.5 qty_unit=mL, got %+v", resDisp.Data)
	}

	// Partial discard (qty: 2.5 mL) leaves 7.0 mL and does NOT mark exhausted.
	runAct(t, h, "pantry.discard", "pantry://item/pbs-1", map[string]any{
		"qty":    2.5,
		"unit":   "mL",
		"reason": "污染分装管",
	})
	rawItem, err := h.Workspace.ReadWorkspace("pantry://item/pbs-1", "", 0, 0)
	if err != nil {
		t.Fatalf("read pantry://item/pbs-1: %v", err)
	}
	var got struct {
		Item struct {
			RemainingQty float64 `json:"remaining_qty"`
			Exhausted    bool    `json:"exhausted"`
		} `json:"item"`
	}
	if err := json.Unmarshal([]byte(rawItem), &got); err != nil {
		t.Fatalf("unmarshal pantry item: %v", err)
	}
	if got.Item.RemainingQty != 7.0 || got.Item.Exhausted {
		t.Fatalf("expected remaining_qty=7.0 exhausted=false after partial discard, got %+v", got.Item)
	}
}

func TestClosedLoop_VivariumCanonicalURIAndUnknownFilterRejectionAll5Domains(t *testing.T) {
	h, _, _ := newClosedLoopTestHost(t, "", "", false)

	now := time.Now()
	dob9Wk := now.AddDate(0, 0, -63).Format("2006-01-02")  // 9.0 wk
	dob8Wk := now.AddDate(0, 0, -56).Format("2006-01-02")  // 8.0 wk
	dob12Wk := now.AddDate(0, 0, -84).Format("2006-01-02") // 12.0 wk

	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-9w", "cage_code": "C-09", "strain": "C57BL/6J", "grade": "SPF",
		"male_count": 4, "female_count": 0, "dob": dob9Wk,
	})
	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-8w", "cage_code": "C-08", "strain": "C57BL/6J", "grade": "SPF",
		"male_count": 5, "female_count": 0, "dob": dob8Wk,
	})
	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-fem", "cage_code": "C-F1", "strain": "C57BL/6J", "grade": "SPF",
		"male_count": 0, "female_count": 4, "dob": dob9Wk,
	})
	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-conv", "cage_code": "C-CV", "strain": "C57BL/6J", "grade": "conventional",
		"male_count": 4, "female_count": 0, "dob": dob9Wk,
	})
	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-old", "cage_code": "C-12", "strain": "C57BL/6J", "grade": "SPF",
		"male_count": 4, "female_count": 0, "dob": dob12Wk,
	})

	// Canonical help://uris query MUST work 100% end-to-end!
	raw, err := h.Workspace.ReadWorkspace("vivarium://cages?grade=SPF&sex=M&age_wk=8-10&sort=age_wk:asc&limit=30", "", 0, 0)
	if err != nil {
		t.Fatalf("canonical vivarium query failed: %v", err)
	}
	var resp struct {
		Total int `json:"total"`
		Cages []struct {
			ID    string   `json:"id"`
			AgeWk *float64 `json:"age_wk"`
		} `json:"cages"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal vivarium resp: %v", err)
	}
	if resp.Total != 2 || len(resp.Cages) != 2 {
		t.Fatalf("expected exactly 2 matching SPF male 8-10wk cages, got total=%d raw=%s", resp.Total, raw)
	}
	if resp.Cages[0].ID != "cg-8w" || resp.Cages[1].ID != "cg-9w" {
		t.Fatalf("expected ascending age_wk sort [cg-8w, cg-9w], got [%s, %s]", resp.Cages[0].ID, resp.Cages[1].ID)
	}
	if resp.Cages[0].AgeWk == nil || *resp.Cages[0].AgeWk != 8.0 || resp.Cages[1].AgeWk == nil || *resp.Cages[1].AgeWk != 9.0 {
		t.Fatalf("expected computed age_wk in JSON output, got %+v", resp.Cages)
	}

	// Unknown filters MUST be rejected with [INVALID_FILTER] across ALL 5 domain adapters!
	badURIs := []string{
		"vivarium://cages?nonexistent_key=foo",
		"vivarium://cages?sort=nonexistent_sort:asc",
		"pantry://items?nonexistent_key=foo",
		"pantry://boxes?nonexistent_key=foo",
		"calendar://events?nonexistent_key=foo",
		"gallery://photos?nonexistent_key=foo",
		"krt://rows?nonexistent_key=foo",
	}
	for _, u := range badURIs {
		out, err := h.Workspace.ReadWorkspace(u, "", 0, 0)
		if err == nil || !strings.Contains(err.Error(), "[INVALID_FILTER]") {
			t.Fatalf("URI %q expected [INVALID_FILTER], got err=%v out=%s", u, err, out)
		}
		if u == "vivarium://cages?nonexistent_key=foo" {
			for _, want := range []string{"grade=SPF", "sex=M|F", "age_wk=8-10", "sort=age_wk:asc"} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("vivarium [INVALID_FILTER] hint missing %q: %v", want, err)
				}
			}
		}
		if u == "vivarium://cages?sort=nonexistent_sort:asc" && !strings.Contains(err.Error(), "sort=age_wk:asc") {
			t.Fatalf("vivarium sort [INVALID_FILTER] hint missing sort example: %v", err)
		}
	}
}

func TestClosedLoop_ForceApprovalCleanChinesePreviews(t *testing.T) {
	h, _, _ := newClosedLoopTestHost(t, "study.asterml", runLoopFixtureAsterML, false)
	ctx := context.Background()
	ah := h.Workspace.(host.WorkspaceActionHost)

	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-del", "cage_code": "C-DEL", "strain": "BALB/c", "male_count": 3, "room": "SPF-1", "rack_pos": "B2",
	})
	runAct(t, h, "pantry.upsert", "pantry://items", map[string]any{
		"id": "reag-del", "name": "兔抗 GAPDH 抗体", "location": "-20℃ A层", "remaining_qty": 100, "qty_unit": "uL",
	})
	runAct(t, h, "pantry.box_upsert", "pantry://boxes", map[string]any{
		"id": "box-del", "name": "冻存盒-A1", "zone_key": "-80",
	})

	cases := []struct {
		action string
		target string
		params map[string]any
	}{
		{"vivarium.delete", "vivarium://cage/cg-del", nil},
		{"vivarium.attrition", "vivarium://cage/cg-del", map[string]any{"count": 2, "cause": "euthanasia", "animal_ids": []any{"#1", "#2"}}},
		{"pantry.delete", "pantry://item/reag-del", nil},
		{"pantry.box_delete", "pantry://box/box-del", nil},
		{"vault.seal", "vault://study.asterml", map[string]any{"signer": "林研究员"}},
		{"vault.delete", "vault://study.asterml", nil},
		{"run.unblind", "run://active", map[string]any{"operator": "林研究员", "reason": "统计复核"}},
	}

	forbidden := []string{".asterlab/pantry.jsonl", "IRREVERSIBLE:", `"cageCode"`, `"maleCount"`, `"labelCode"`, "vault.delete", "Delete "}
	for _, tc := range cases {
		prep, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: tc.action,
			Target: tc.target,
			Params: tc.params,
		})
		if err != nil {
			t.Fatalf("PrepareWorkspaceAction(%s): %v", tc.action, err)
		}
		if !prep.RequireApproval {
			t.Fatalf("%s expected RequireApproval=true", tc.action)
		}
		combined := prep.Summary + "\n" + prep.DiffPreview
		for _, bad := range forbidden {
			if strings.Contains(combined, bad) {
				t.Fatalf("%s preview leaked forbidden token %q:\n%s", tc.action, bad, combined)
			}
		}
		if strings.TrimSpace(prep.DiffPreview) == "" {
			t.Fatalf("%s DiffPreview should not be empty", tc.action)
		}
	}
}

func TestClosedLoop_AdapterDriftsCalendarGalleryKRTUIAndCfg(t *testing.T) {
	h, _, root := newClosedLoopTestHost(t, "wb_demo.asterml", runLoopFixtureAsterML, false)
	ctx := context.Background()
	ah := h.Workspace.(host.WorkspaceActionHost)

	// 1. vivarium.apply_template MUST reject unknown template (NEVER fall back to tpls[0]!).
	runAct(t, h, "vivarium.create", "vivarium://cages", map[string]any{
		"id": "cg-t", "cage_code": "C-T1", "strain": "C57BL/6J", "male_count": 4,
	})
	if _, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "vivarium.apply_template",
		Target: "vivarium://cage/cg-t",
		Params: map[string]any{"template": "nonexistent-template-xyz"},
	}); err == nil || !strings.Contains(err.Error(), "[NOT_FOUND]") || !strings.Contains(err.Error(), "14d-tumor") {
		t.Fatalf("expected [NOT_FOUND] listing available templates, got: %v", err)
	}

	// 2. vivarium.attrition supports count + animal_ids array.
	_, resAtt := runAct(t, h, "vivarium.attrition", "vivarium://cage/cg-t", map[string]any{
		"count":      2,
		"animal_ids": []any{"#1", "#2"},
		"cause":      "sacrifice",
	})
	if resAtt.Data["attrition_count"] != 2 {
		t.Fatalf("expected attrition_count=2, got %+v", resAtt.Data)
	}
	rawCg, _ := h.Workspace.ReadWorkspace("vivarium://cage/cg-t", "", 0, 0)
	var cgResp struct {
		Cage struct {
			MaleCount int `json:"maleCount"`
		} `json:"cage"`
	}
	if err := json.Unmarshal([]byte(rawCg), &cgResp); err != nil || cgResp.Cage.MaleCount != 2 {
		t.Fatalf("expected maleCount reduced from 4 to 2, err=%v got: %s", err, rawCg)
	}

	// 3. calendar.reschedule resolves calendar://event/<id> without .asterml suffix.
	runAct(t, h, "calendar.reschedule", "calendar://event/wb_demo", map[string]any{
		"new_date": "2027-01-15",
	})
	rawExp, _ := os.ReadFile(filepath.Join(root, "wb_demo.asterml"))
	if !strings.Contains(string(rawExp), "2027-01-15") {
		t.Fatalf("expected wb_demo.asterml rescheduled to 2027-01-15, got:\n%s", string(rawExp))
	}

	// calendar.create_event honors domain/kind/experiment_ref/notes.
	_, resCalCreate := runAct(t, h, "calendar.create_event", "calendar://events", map[string]any{
		"title":          "荧光显微成像",
		"date":           "2027-01-20",
		"domain":         "imaging",
		"kind":           "confocal",
		"experiment_ref": "wb_demo.asterml",
		"notes":          "使用 40x 油镜",
	})
	if resCalCreate.Data["domain"] != "imaging" || resCalCreate.Data["notes"] != "使用 40x 油镜" {
		t.Fatalf("calendar.create_event dropped metadata: %+v", resCalCreate.Data)
	}

	// 4. gallery.update supports channel/scale_bar/rating + gallery://photos emits snake_case JSON + ui://state emits selected_gallery_ids.
	assetsDir := filepath.Join(root, "assets")
	_ = os.MkdirAll(assetsDir, 0o755)
	photoID := "20261226_IF_SMP_001"
	_ = os.WriteFile(filepath.Join(assetsDir, photoID+".jpg"), []byte("stub-jpg"), 0o644)
	_ = scicamera.WriteSidecarJSON(filepath.Join(assetsDir, photoID+".asterphoto.json"), scicamera.PhotoMetadata{
		LabPhotoID: photoID,
		Experiment: scicamera.ExperimentInfo{Bucket: scicamera.BucketDarkroom, CapturedAt: "2026-12-26T00:00:00Z"},
	})
	runAct(t, h, "gallery.update", "gallery://photo/"+photoID, map[string]any{
		"channel":   "DAPI-GFP",
		"scale_bar": "50 µm",
		"rating":    5,
	})
	rawGal, err := h.Workspace.ReadWorkspace("gallery://photos?channel=DAPI-GFP&rating>=4", "", 0, 0)
	if err != nil {
		t.Fatalf("gallery://photos read: %v", err)
	}
	var galResp struct {
		Photos []struct {
			LabPhotoID string `json:"lab_photo_id"`
			Meta       struct {
				Experiment struct {
					ScaleBar string `json:"scale_bar"`
					Channel  string `json:"channel"`
					Rating   int    `json:"rating"`
				} `json:"experiment"`
			} `json:"meta"`
		} `json:"photos"`
	}
	if err := json.Unmarshal([]byte(rawGal), &galResp); err != nil || len(galResp.Photos) != 1 || galResp.Photos[0].LabPhotoID != photoID || galResp.Photos[0].Meta.Experiment.ScaleBar != "50 µm" {
		t.Fatalf("expected snake_case lab_photo_id and scale_bar in gallery JSON, err=%v got: %s", err, rawGal)
	}
	runAct(t, h, "ui.select", "gallery://photos/"+photoID, map[string]any{"mode": "replace"})
	rawUI, err := h.Workspace.ReadWorkspace("ui://state", "", 0, 0)
	var uiResp struct {
		SelectedGalleryIDs []string `json:"selected_gallery_ids"`
	}
	if err != nil || json.Unmarshal([]byte(rawUI), &uiResp) != nil || len(uiResp.SelectedGalleryIDs) != 1 || uiResp.SelectedGalleryIDs[0] != photoID {
		t.Fatalf("expected selected_gallery_ids=[%s] in ui://state, got err=%v raw=%s", photoID, err, rawUI)
	}

	// 5. cfg.set error hint lists valid keys.
	if _, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "cfg.set",
		Target: "cfg://settings",
		Params: map[string]any{"key": "bogus_setting", "value": true},
	}); err == nil || !strings.Contains(err.Error(), "hint: valid keys are") || !strings.Contains(err.Error(), "theme_preset") {
		t.Fatalf("expected cfg.set hint listing valid keys, got: %v", err)
	}
}
