package tools

import (
	"errors"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/egoist/mygo/ui"
)

func TestOpenTargetDeepLinksAndDraftPreservation(t *testing.T) {
	boxes := []PantryBox{
		{ID: "box-cryo-1", Name: "-80°C 质粒盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
		{ID: "box-ep-2", Name: "-20°C 酶盒", Kind: BoxEP50, ZoneKey: "-20", Rows: 5, Cols: 10},
	}
	cages := []VivariumCage{
		{ID: "cage-1", CageCode: "C-001", Strain: "C57BL/6J", MaleCount: 3, Status: "in_study"},
	}
	items := []runs.PantryItem{
		{ID: "reag-1", Name: "PBS 缓冲液", Location: "常温避光", Status: "unopened", Revision: 1},
	}

	w := New(Callbacks{
		ListPantry:      func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: items}, nil },
		LoadPantryBoxes: func() ([]PantryBox, error) { return boxes, nil },
		LoadVivarium:    func() ([]VivariumCage, error) { return cages, nil },
		LoadPantryMeta: func() (map[string]PantryItemMeta, error) {
			return map[string]PantryItemMeta{
				"reag-1": {BoxID: "box-cryo-1", BoxSlot: "B3"},
			}, nil
		},
	})

	// 1. Seed user drafts in BenchCalc, Plate Studio, Reagent form, Vivarium form, and Examples.
	w.BenchCalc.Mode = 1
	w.BenchCalc.DilName = "自定义测试工作液"
	w.BenchCalc.DilFinalVal = "42"
	w.SelectPlatePreset("plate-24")
	w.SelectPlateWells([]string{"A1", "A2"})
	if err := w.AnnotateSelectedWells("草稿分组"); err != nil {
		t.Fatalf("AnnotateSelectedWells: %v", err)
	}
	plateHist, ok := w.SaveCurrentPlateToHistory()
	if !ok {
		t.Fatal("expected SaveCurrentPlateToHistory ok")
	}
	w.PantryName = "未保存的试剂草稿"
	w.vivariumDraft.Strain = "BALB/c 草稿"
	w.ActiveSOPID = "sop-rt-qpcr"

	// 2. Deep-link to Cryo Box with explicit slot ("box:<id>@<slot>")
	if !w.OpenTarget(ToolPantry, "box:box-cryo-1@C4") {
		t.Fatalf("expected OpenTarget cryo box to succeed, err=%q", w.Error)
	}
	if w.Active != ToolPantry || w.pantryDomainTab != 0 || w.activeBoxID != "box-cryo-1" || w.selectedBoxSlot != "C4" {
		t.Fatalf("unexpected cryo box state: active=%v domain=%d box=%q slot=%q", w.Active, w.pantryDomainTab, w.activeBoxID, w.selectedBoxSlot)
	}

	// 3. Deep-link to bare boxID
	if !w.OpenTarget(ToolPantry, "box-ep-2") {
		t.Fatalf("expected bare boxID deep-link to succeed, err=%q", w.Error)
	}
	if w.activeBoxID != "box-ep-2" {
		t.Fatalf("expected activeBoxID=box-ep-2, got %q", w.activeBoxID)
	}

	// 4. Deep-link to Vivarium and specific cage
	if !w.OpenTarget(ToolPantry, SubTargetVivarium) {
		t.Fatalf("expected OpenTarget vivarium to succeed")
	}
	if w.Active != ToolPantry || w.pantryDomainTab != 1 || w.activeBoxID != "" {
		t.Fatalf("expected vivarium tab with cleared activeBoxID, got active=%v domain=%d box=%q", w.Active, w.pantryDomainTab, w.activeBoxID)
	}
	if !w.OpenTarget(ToolPantry, "vivarium:cage-1") {
		t.Fatalf("expected OpenTarget vivarium:cage-1 to succeed")
	}
	if !w.VivariumPeekOpen || w.vivariumPeekID != "cage-1" {
		t.Fatalf("expected cage-1 peek open, got open=%v id=%q", w.VivariumPeekOpen, w.vivariumPeekID)
	}

	// 5. Deep-link to Reagent Shelf and table sub-view
	if !w.OpenTarget(ToolPantry, SubTargetTable) {
		t.Fatalf("expected OpenTarget table to succeed")
	}
	if w.pantryDomainTab != 0 || w.pantryViewTab != 1 || w.activeBoxID != "" {
		t.Fatalf("unexpected reagent table state: domain=%d viewTab=%d box=%q", w.pantryDomainTab, w.pantryViewTab, w.activeBoxID)
	}
	if !w.OpenTarget(ToolPantry, SubTargetShelf) || w.pantryViewTab != 0 {
		t.Fatalf("expected OpenTarget shelf to set pantryViewTab=0")
	}

	// 6. Deep-link to Plate Studio preserving existing plate draft
	if !w.OpenTarget(ToolPlate, "") {
		t.Fatalf("expected OpenTarget(ToolPlate, \"\") to succeed")
	}
	if w.Active != ToolPlate || w.ActivePlatePreset != "plate-24" {
		t.Fatalf("expected Plate Studio draft preserved (plate-24), got active=%v preset=%q", w.Active, w.ActivePlatePreset)
	}
	if p := findPrimaryPlate(w.plateDoc); p == nil || p.Samples["A1"] != "草稿分组" {
		t.Fatalf("expected plate well draft preserved across switches, got %+v", p)
	}

	// 7. Deep-link to Bench Calc preserving existing draft, then switching calc sub-mode
	if !w.OpenTarget(ToolDilution, "") {
		t.Fatalf("expected OpenTarget(ToolDilution, \"\") to succeed")
	}
	if w.Active != ToolDilution || w.BenchCalc.Mode != 1 || w.BenchCalc.DilName != "自定义测试工作液" || w.BenchCalc.DilFinalVal != "42" {
		t.Fatalf("expected BenchCalc draft preserved, got mode=%d name=%q val=%q", w.BenchCalc.Mode, w.BenchCalc.DilName, w.BenchCalc.DilFinalVal)
	}
	if !w.OpenTarget(ToolDilution, "mastermix") || w.BenchCalc.Mode != 3 || w.BenchCalc.DilName != "自定义测试工作液" {
		t.Fatalf("expected mastermix mode switch while preserving dilution draft, got mode=%d name=%q", w.BenchCalc.Mode, w.BenchCalc.DilName)
	}

	// 8. Deep-link to Examples (ToolSOP, labeled 「参考示例」)
	if !w.OpenTarget(ToolSOP, "sop-inhibition-zone") {
		t.Fatalf("expected OpenTarget(ToolSOP, sop-inhibition-zone) to succeed")
	}
	if w.Active != ToolSOP || w.ActiveSOPID != "sop-inhibition-zone" {
		t.Fatalf("unexpected SOP state: active=%v sopID=%q", w.Active, w.ActiveSOPID)
	}
	// Verify UI renders 「参考示例」 label rather than legacy 「标准方案库」
	tt := ui.NewTester(func(c *ui.Context) { View(c, w) }, 1280, 820)
	tt.Frame()
	if !tt.HasText("参考示例") || tt.HasText("标准方案库") {
		t.Fatalf("expected ToolSOP labeled 参考示例 without 标准方案库, texts=%v", tt.Texts())
	}

	// 9. Deep-link to Plate history entry
	if !w.OpenTarget(ToolPlate, "history:"+plateHist.ID) {
		t.Fatalf("expected OpenTarget history load to succeed")
	}

	// 10. All non-overridden drafts remain intact after full tour
	if w.PantryName != "未保存的试剂草稿" || w.vivariumDraft.Strain != "BALB/c 草稿" || w.BenchCalc.DilFinalVal != "42" {
		t.Fatalf("drafts were unexpectedly wiped during OpenTarget routing: pantry=%q viv=%q calc=%q", w.PantryName, w.vivariumDraft.Strain, w.BenchCalc.DilFinalVal)
	}

	// 11. Deleted box & unknown tool fall back safely without panicking
	if w.OpenTarget(ToolPantry, "box:deleted-box-999") {
		t.Fatal("expected deleted box deep-link to return false and degrade safely")
	}
	if w.Active != ToolPantry || w.activeBoxID != "" || w.Error == "" {
		t.Fatalf("expected safe fallback to shelf on deleted box, active=%v box=%q err=%q", w.Active, w.activeBoxID, w.Error)
	}
	if w.OpenTarget(Tool("unknown-tool"), "") {
		t.Fatal("expected unknown tool deep-link to return false and degrade safely")
	}
	if w.Active != ToolPantry || w.pantryDomainTab != 0 || w.Error == "" {
		t.Fatalf("expected safe fallback to pantry root on unknown tool, active=%v domain=%d err=%q", w.Active, w.pantryDomainTab, w.Error)
	}
}

func TestToolWritebackTargetPreviewConfirmAndFailureRetry(t *testing.T) {
	var committed []WritebackPreview
	var toasts []kit.Toast
	failOnce := true

	w := New(Callbacks{
		ListWritebackTargets: func() []WritebackDocOption {
			return []WritebackDocOption{
				{
					RelPath: "ProjA/exp-1.asterml",
					Title:   "细胞活力实验 1",
					Steps:   []WritebackStepOption{{ID: "step-01", Title: "01 配液"}},
				},
				{
					RelPath: "ProjB/exp-2.asterml",
					Title:   "抑菌圈测定 2",
					Steps:   []WritebackStepOption{{ID: "step-02", Title: "02 排板"}},
				},
			}
		},
		WritebackToTarget: func(target ToolWritebackTarget, preview WritebackPreview) error {
			if failOnce {
				failOnce = false
				return errors.New("simulated save error")
			}
			committed = append(committed, preview)
			return nil
		},
		OnToast: func(toast kit.Toast) {
			toasts = append(toasts, toast)
		},
	})

	// Case 1: Explicit target bound while Workbench is active (never relies on active tab)
	w.OpenTarget(ToolPlate, "plate-12")
	w.SelectPlateWells([]string{"A1", "A2"})
	if err := w.AnnotateSelectedWells("处理组"); err != nil {
		t.Fatal(err)
	}
	w.SetWritebackTarget(ToolWritebackTarget{
		DocumentPath: "ProjA/exp-1.asterml",
		StepID:       "step-01",
		AnchorID:     "plate-plan",
		Mode:         WritebackModeUpdate,
	})
	w.handoff()
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil {
		t.Fatalf("expected preview/confirm dialog open instead of immediate write")
	}
	if len(committed) != 0 {
		t.Fatalf("must not write before explicit confirm")
	}
	if !strings.Contains(w.PendingWriteback.Summary, "ProjA/exp-1.asterml") || w.PendingWriteback.Target.AnchorID != "plate-plan" {
		t.Fatalf("unexpected preview summary/target: %+v", w.PendingWriteback)
	}

	// Simulate write failure -> pending preview is retained, no success toast emitted!
	if err := w.ConfirmWriteback(); err == nil {
		t.Fatal("expected first ConfirmWriteback to return simulated failure")
	}
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil || w.WritebackErr == "" || len(toasts) != 0 {
		t.Fatalf("failed writeback must keep pending preview and emit no success toast: open=%v err=%q toasts=%v", w.WritebackConfirmOpen, w.WritebackErr, toasts)
	}

	// Retry succeeds and clears pending state
	if err := w.ConfirmWriteback(); err != nil {
		t.Fatalf("retry ConfirmWriteback failed: %v", err)
	}
	if w.WritebackConfirmOpen || w.PendingWriteback != nil || len(committed) != 1 || len(toasts) != 1 {
		t.Fatalf("expected clean commit after retry: open=%v committed=%d toasts=%d", w.WritebackConfirmOpen, len(committed), len(toasts))
	}
	if committed[0].Target.DocumentPath != "ProjA/exp-1.asterml" || committed[0].Target.Mode != WritebackModeUpdate {
		t.Fatalf("unexpected committed target: %+v", committed[0].Target)
	}

	// Case 2: Standalone mode (no DocumentPath) requires explicit document selection before confirm
	w.ClearWritebackTarget()
	w.OpenTarget(ToolDilution, "molar")
	block := map[string]any{"kind": "param_table", "id": "blk-calc-1", "schema": 1, "title": "万古霉素母液"}
	w.insertBlockToDesign(block)
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil {
		t.Fatal("expected BenchCalc insert to open confirmation preview when WritebackToTarget is configured")
	}
	if err := w.ConfirmWriteback(); err == nil {
		t.Fatal("expected ConfirmWriteback to reject empty DocumentPath")
	}
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil {
		t.Fatal("expected PendingWriteback retained when DocumentPath missing")
	}

	// Render UI dialog and pick target document + step + confirm via UI clicks
	tt := ui.NewTester(func(c *ui.Context) { View(c, w) }, 1280, 820)
	tt.Frame()
	if !tt.HasText("确认回写到实验文档") || !tt.HasText("抑菌圈测定 2") {
		t.Fatalf("expected writeback confirmation dialog with target doc picker, texts=%v", tt.Texts())
	}
	if err := tt.Click("抑菌圈测定 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认写入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(committed) != 2 {
		t.Fatalf("expected 2nd commit after UI doc selection and confirm, got %d", len(committed))
	}
	if committed[1].Target.DocumentPath != "ProjB/exp-2.asterml" || committed[1].Target.StepID != "step-02" || committed[1].Target.Mode != WritebackModeInsert {
		t.Fatalf("unexpected UI-selected writeback target: %+v", committed[1].Target)
	}

	// Case 3: CancelWriteback aborts cleanly
	w.insertBlockToDesign(block)
	if !w.WritebackConfirmOpen {
		t.Fatal("expected confirmation open")
	}
	w.CancelWriteback()
	if w.WritebackConfirmOpen || w.PendingWriteback != nil || len(committed) != 2 {
		t.Fatalf("CancelWriteback should clear pending without committing")
	}
}

func TestToolWritebackTargetHashReloadAndClearSemantics(t *testing.T) {
	liveHashes := map[string]string{
		"ProjA/exp-1.asterml": "sha256:hash-a-v1",
		"ProjB/exp-2.asterml": "sha256:hash-b-v1",
	}
	failConflict := true
	w := New(Callbacks{
		ListWritebackTargets: func() []WritebackDocOption {
			return []WritebackDocOption{
				{RelPath: "ProjA/exp-1.asterml", Title: "实验 A", DocHash: liveHashes["ProjA/exp-1.asterml"], Steps: []WritebackStepOption{{ID: "step-1", Title: "01"}}},
				{RelPath: "ProjB/exp-2.asterml", Title: "实验 B", DocHash: liveHashes["ProjB/exp-2.asterml"], Steps: []WritebackStepOption{{ID: "step-2", Title: "02"}}},
			}
		},
		LookupWritebackDocHash: func(docPath string) string {
			return liveHashes[docPath]
		},
		WritebackToTarget: func(target ToolWritebackTarget, preview WritebackPreview) error {
			if failConflict {
				return errors.New("文档已被并发修改，请重新加载目标状态后重试")
			}
			if target.ExpectedDocHash != liveHashes[target.DocumentPath] {
				return errors.New("hash mismatch")
			}
			return nil
		},
	})

	w.SetWritebackTarget(ToolWritebackTarget{
		DocumentPath:    "ProjA/exp-1.asterml",
		StepID:          "step-1",
		AnchorID:        "blk-1",
		Mode:            WritebackModeUpdate,
		ExpectedDocHash: "sha256:hash-a-v1",
		TargetKind:      "plate",
		TargetSchema:    1,
	})
	if _, err := w.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}

	// Simulate concurrent edit on A and failed ConfirmWriteback -> PendingWriteback retained & error surfaced.
	liveHashes["ProjA/exp-1.asterml"] = "sha256:hash-a-v2"
	if err := w.ConfirmWriteback(); err == nil {
		t.Fatal("expected concurrent conflict error")
	}
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil || w.WritebackErr == "" {
		t.Fatalf("expected pending writeback retained on conflict error")
	}

	// UI dialog shows "重新加载目标" button; clicking it refreshes ExpectedDocHash and clears error.
	tt := ui.NewTester(func(c *ui.Context) { View(c, w) }, 1280, 820)
	tt.Frame()
	if !tt.HasText("重新加载目标") {
		t.Fatalf("expected reload target button in confirm dialog on error, texts=%v", tt.Texts())
	}
	if err := tt.Click("重新加载目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.PendingWriteback.Target.ExpectedDocHash != "sha256:hash-a-v2" || w.WritebackErr != "" {
		t.Fatalf("expected hash reloaded to v2 and error cleared, got target=%+v err=%q", w.PendingWriteback.Target, w.WritebackErr)
	}

	failConflict = false
	if err := w.ConfirmWriteback(); err != nil {
		t.Fatalf("retry after reload failed: %v", err)
	}

	// Switching target doc clears old TargetKind/TargetSchema and loads new doc hash.
	w.SetWritebackTarget(ToolWritebackTarget{
		DocumentPath:    "ProjA/exp-1.asterml",
		StepID:          "step-1",
		AnchorID:        "blk-1",
		Mode:            WritebackModeUpdate,
		ExpectedDocHash: "sha256:hash-a-v2",
		TargetKind:      "plate",
		TargetSchema:    1,
	})
	w.SelectWritebackTargetDoc("ProjB/exp-2.asterml", "step-2", "", WritebackModeInsert)
	if w.WritebackTarget.ExpectedDocHash != "sha256:hash-b-v1" || w.WritebackTarget.TargetKind != "" || w.WritebackTarget.TargetSchema != 0 {
		t.Fatalf("expected doc switch to refresh hash and clear stale kind/schema, got %+v", w.WritebackTarget)
	}

	// ClearWritebackTarget wipes both WritebackTarget and PendingWriteback.
	if _, err := w.PreparePlateWriteback(); err != nil {
		t.Fatal(err)
	}
	w.ClearWritebackTarget()
	if w.HasExplicitWritebackTarget() || w.PendingWriteback != nil || w.WritebackConfirmOpen {
		t.Fatalf("expected ClearWritebackTarget to wipe target and pending preview")
	}
}
