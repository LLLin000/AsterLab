package nousadapter

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"github.com/LLLin000/AsterNous/pkg/host"
)

func TestScientificNotebookV2_VaultCreateOverwriteGuardAndMdParity(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// Seed an externally created `.md` note and `.asterml` note on disk (simulating Lin Xiao gui_02->gui_03).
	existingMD := filepath.Join(root, "开题笔记.md")
	origMD := "---\ntitle: \"ExoGel-DM 开题笔记\"\ndate: 2026-04-01\n---\n\n# ExoGel-DM 开题笔记\n\n珍贵的原始开题内容 1.6 KB。\n"
	if err := os.WriteFile(existingMD, []byte(origMD), 0o644); err != nil {
		t.Fatalf("seed existing md: %v", err)
	}
	existingAsterML := filepath.Join(root, "legacy_note.asterml")
	origAML := "---\nasterml: \"2.1\"\ntitle: \"旧版记录\"\ndate: 2026-04-02\n---\n\n# 旧版记录\n\n原版内容不可覆盖。\n"
	if err := os.WriteFile(existingAsterML, []byte(origAML), 0o644); err != nil {
		t.Fatalf("seed existing asterml: %v", err)
	}

	// Provide a stale host VaultFiles callback (empty!) to prove vault://files STILL merges disk notes.
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot:  func() string { return root },
		VaultFiles: func() []VaultFileEntry { return nil },
	})

	// 1. vault://files MUST list BOTH `.md` and `.asterml` notes on disk.
	filesRaw, err := bus.ReadURI(ctx, "vault://files", "", 0, 0)
	if err != nil {
		t.Fatalf("read vault://files: %v", err)
	}
	if !strings.Contains(filesRaw, "开题笔记.md") || !strings.Contains(filesRaw, "legacy_note.asterml") {
		t.Fatalf("expected vault://files to list both .md and .asterml on disk, got:\n%s", filesRaw)
	}

	// 2. vault://file/<path> MUST read both `.md` and `.asterml`.
	mdRaw, err := bus.ReadURI(ctx, "vault://file/开题笔记.md", "", 0, 0)
	if err != nil || !strings.Contains(mdRaw, "珍贵的原始开题内容") {
		t.Fatalf("read vault://file/开题笔记.md failed: err=%v raw=%s", err, mdRaw)
	}
	amlRaw, err := bus.ReadURI(ctx, "vault://file/legacy_note.asterml", "", 0, 0)
	if err != nil || !strings.Contains(amlRaw, "原版内容不可覆盖") {
		t.Fatalf("read vault://file/legacy_note.asterml failed: err=%v raw=%s", err, amlRaw)
	}

	// 3. P0 Overwrite Guard: vault.create MUST refuse to clobber existing `.md` or `.asterml` without overwrite:true.
	for _, target := range []string{"vault://file/开题笔记.md", "vault://file/开题笔记", "vault://file/legacy_note.asterml"} {
		_, prepErr := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "vault.create",
			Target: target,
			Params: map[string]any{"content": "恶意覆盖内容"},
		})
		if prepErr == nil || !strings.Contains(prepErr.Error(), "[ALREADY_EXISTS]") {
			t.Fatalf("expected [ALREADY_EXISTS] for %s, got err=%v", target, prepErr)
		}
	}
	// Verify original bytes remained 100% intact.
	afterMD, _ := os.ReadFile(existingMD)
	if string(afterMD) != origMD {
		t.Fatalf("existing .md file was mutated!\ngot:\n%s", string(afterMD))
	}
	afterAML, _ := os.ReadFile(existingAsterML)
	if string(afterAML) != origAML {
		t.Fatalf("existing .asterml file was mutated!\ngot:\n%s", string(afterAML))
	}

	// 4. Explicit overwrite:true succeeds cleanly.
	prepOver, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "vault.create",
		Target: "vault://file/开题笔记.md",
		Params: map[string]any{"content": "# 更新后的开题笔记\n", "overwrite": true},
	})
	if err != nil {
		t.Fatalf("PrepareAction overwrite:true failed: %v", err)
	}
	if _, err := bus.CommitWorkspaceAction(ctx, prepOver); err != nil {
		t.Fatalf("CommitAction overwrite:true failed: %v", err)
	}
	overBytes, _ := os.ReadFile(existingMD)
	if string(overBytes) != "# 更新后的开题笔记\n" {
		t.Fatalf("expected overwritten content, got %q", string(overBytes))
	}

	// 5. Default extension for extensionless new file is `.md`, while explicit `.asterml` is preserved.
	prepNewMD, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "vault.create",
		Target: "vault://file/细胞毒性实验",
		Params: map[string]any{"title": "细胞毒性实验"},
	})
	if err != nil {
		t.Fatalf("PrepareAction extensionless failed: %v", err)
	}
	resNewMD, err := bus.CommitWorkspaceAction(ctx, prepNewMD)
	if err != nil {
		t.Fatalf("CommitAction extensionless failed: %v", err)
	}
	if resNewMD.Data["rel_path"] != "细胞毒性实验.md" {
		t.Fatalf("expected default .md extension, got %+v", resNewMD.Data)
	}
	if _, err := os.Stat(filepath.Join(root, "细胞毒性实验.md")); err != nil {
		t.Fatalf("expected 细胞毒性实验.md on disk: %v", err)
	}

	prepNewAML, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "vault.create",
		Target: "vault://file/显式兼容.asterml",
		Params: map[string]any{"title": "显式兼容"},
	})
	if err != nil {
		t.Fatalf("PrepareAction .asterml failed: %v", err)
	}
	resNewAML, err := bus.CommitWorkspaceAction(ctx, prepNewAML)
	if err != nil {
		t.Fatalf("CommitAction .asterml failed: %v", err)
	}
	if resNewAML.Data["rel_path"] != "显式兼容.asterml" {
		t.Fatalf("expected explicit .asterml preserved, got %+v", resNewAML.Data)
	}
}

func TestScientificNotebookV2_CalendarCreateEventAppendsStepAndZeroSpam(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// Seed an existing `.md` experiment document.
	expPath := filepath.Join(root, "Q3_dbdb创面愈合实验.md")
	expSrc := "---\ntitle: \"Q3 db/db 创面愈合实验\"\ndate: 2026-08-01\nstage: planned\n---\n\n# Q3 db/db 创面愈合实验\n\n## 实验概述\n\n动物创面模型。\n"
	if err := os.WriteFile(expPath, []byte(expSrc), 0o644); err != nil {
		t.Fatalf("seed exp doc: %v", err)
	}

	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return root },
	})

	// 1. Schedule 5 follow-up milestones linked via experiment_ref -> MUST append <step> blocks into THAT doc with 0 new files!
	milestones := []struct {
		title string
		date  string
		at    string
		dur   string
		mode  string
	}{
		{"D0 创面造模与给药", "2026-08-01", "09:00", "2h", "hands_on"},
		{"D3 创面拍照与换药", "2026-08-04", "10:00", "45m", "hands_on"},
		{"D7 创面追踪与称重", "2026-08-08", "10:00", "45m", "hands_on"},
		{"D10 创面评估", "2026-08-11", "10:00", "30m", "hands_on"},
		{"D14 终点取材固定", "2026-08-15", "09:30", "12h", "wait"},
	}
	for _, ms := range milestones {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "calendar.create_event",
			Target: "calendar://events",
			Params: map[string]any{
				"title":          ms.title,
				"date":           ms.date,
				"start_time":     ms.at,
				"duration":       ms.dur,
				"mode":           ms.mode,
				"experiment_ref": "Q3_dbdb创面愈合实验.md",
			},
		})
		if err != nil {
			t.Fatalf("PrepareAction(%s): %v", ms.title, err)
		}
		res, err := bus.CommitWorkspaceAction(ctx, prep)
		if err != nil {
			t.Fatalf("CommitAction(%s): %v", ms.title, err)
		}
		if res.Data["appended_step"] != true || res.Data["rel_path"] != "Q3_dbdb创面愈合实验.md" {
			t.Fatalf("expected appended_step on existing doc, got %+v", res.Data)
		}
	}

	// Verify ZERO stray files and ZERO `未命名实验` files were created!
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	noteCount := 0
	for _, de := range entries {
		if strings.Contains(de.Name(), "未命名实验") {
			t.Fatalf("stray 未命名实验 file created: %s", de.Name())
		}
		if strings.HasSuffix(de.Name(), ".md") || strings.HasSuffix(de.Name(), ".asterml") {
			noteCount++
		}
	}
	if noteCount != 1 {
		t.Fatalf("expected exactly 1 note file in vault (0 stray files), got %d", noteCount)
	}

	// Verify all 5 <step> blocks parse cleanly via AsterCore ParseStepTree!
	updatedBytes, _ := os.ReadFile(expPath)
	updatedSrc := string(updatedBytes)
	doc, err := asterdoc.Parse(updatedSrc)
	if err != nil {
		t.Fatalf("Parse updated doc: %v\n%s", err, updatedSrc)
	}
	tree := asterdoc.ParseStepTree(updatedSrc, doc)
	if len(tree.Roots) != 5 {
		t.Fatalf("expected 5 parsed <step> roots, got %d\nsrc:\n%s", len(tree.Roots), updatedSrc)
	}
	if tree.Roots[1].DayOffset == nil || *tree.Roots[1].DayOffset != 3 || tree.Roots[1].FixedTimeHHMM != "10:00" || tree.Roots[1].DurationMin != 45 {
		t.Fatalf("unexpected D3 step attrs: %+v", tree.Roots[1])
	}
	if tree.Roots[4].DayOffset == nil || *tree.Roots[4].DayOffset != 14 || tree.Roots[4].Mode != asterdoc.ActionWait {
		t.Fatalf("unexpected D14 step attrs: %+v", tree.Roots[4])
	}

	// 2. Standalone calendar.create_event (no experiment_ref) creates ONE cleanly named `.md` (NEVER `未命名实验`).
	prepSolo, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "calendar.create_event",
		Target: "calendar://events",
		Params: map[string]any{
			"title":      "流变学粘弹性测定",
			"date":       "2026-08-20",
			"start_time": "14:00",
			"duration":   "2h",
		},
	})
	if err != nil {
		t.Fatalf("PrepareAction solo: %v", err)
	}
	resSolo, err := bus.CommitWorkspaceAction(ctx, prepSolo)
	if err != nil {
		t.Fatalf("CommitAction solo: %v", err)
	}
	soloRel, _ := resSolo.Data["rel_path"].(string)
	if soloRel != "流变学粘弹性测定.md" {
		t.Fatalf("expected cleanly named 流变学粘弹性测定.md, got %q", soloRel)
	}
	// Verify `calendar://` lists the `.md` document cleanly.
	calRaw, err := bus.ReadURI(ctx, "calendar://", "", 0, 0)
	if err != nil {
		t.Fatalf("read calendar://: %v", err)
	}
	var calResp struct {
		Events []CalendarEntry `json:"events"`
	}
	if err := json.Unmarshal([]byte(calRaw), &calResp); err != nil {
		t.Fatalf("unmarshal calendar://: %v", err)
	}
	foundSolo := false
	for _, ev := range calResp.Events {
		if ev.SourceID == "流变学粘弹性测定.md" && ev.DateYMD == "2026-08-20" {
			foundSolo = true
		}
	}
	if !foundSolo {
		t.Fatalf("expected 流变学粘弹性测定.md on calendar://, got %+v", calResp.Events)
	}
}

func TestScientificNotebookV2_VivariumAttritionReasonLocalization(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	// Seed a cage DB101 via canonical pantry store.
	if err := saveCanonicalPantryStore(root, canonicalPantryStore{
		Vivarium: []tools.VivariumCage{{
			ID:        "cg-db101",
			CageCode:  "DB101",
			Species:   labsticker.AnimalMouseBlack,
			Strain:    "BKS-db/db",
			Group:     "ExoGel-DM协同组",
			MaleCount: 5,
			Status:    "in_study",
		}},
	}); err != nil {
		t.Fatalf("seed cage: %v", err)
	}

	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return root },
	})

	cases := []struct {
		rawCause string
		wantZH   string
	}{
		{"euthanasia_humane_endpoint", "人道终点安乐死"},
		{"found_dead", "笼内自然死亡"},
		{"experimental_endpoint", "实验终点取材"},
		{"fighting_injury", "打斗受伤剔除"},
		{"illness", "健康异常剔除"},
		{"other", "其他原因"},
		{"unknown_english_enum", "其他原因"},
	}
	for _, tc := range cases {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "vivarium.attrition",
			Target: "vivarium://cage/DB101",
			Params: map[string]any{
				"count": 1,
				"cause": tc.rawCause,
			},
		})
		if err != nil {
			t.Fatalf("PrepareAction(%s): %v", tc.rawCause, err)
		}
		if !prep.RequireApproval {
			t.Fatalf("expected RequireApproval=true for vivarium.attrition")
		}
		if !strings.Contains(prep.Summary, tc.wantZH) || !strings.Contains(prep.DiffPreview, tc.wantZH) {
			t.Fatalf("cause=%q expected %q in summary=%q diff=%q", tc.rawCause, tc.wantZH, prep.Summary, prep.DiffPreview)
		}
		if strings.Contains(prep.Summary, tc.rawCause) || strings.Contains(prep.DiffPreview, tc.rawCause) {
			t.Fatalf("raw English enum %q leaked into approval preview! summary=%q diff=%q", tc.rawCause, prep.Summary, prep.DiffPreview)
		}
	}
}
