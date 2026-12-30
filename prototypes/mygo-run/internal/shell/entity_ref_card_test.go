package shell

import (
	"errors"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labops"
)

func TestXC004_ParseEntityRefsAndExclusions(t *testing.T) {
	line := `加入 [@PBS](asterlab://pantry?code=R-001) 和 @R-002 以及 @cage.C-101；忽略 \@R-999、` + "`@R-888`" + `、user@example.com、https://a.org/@lab 与 [@plate:A1]{role=readout}`
	refs := ParseEntityRefs(line, 3)
	if len(refs) != 3 {
		t.Fatalf("expected exactly 3 valid refs, got %d: %+v", len(refs), refs)
	}
	if refs[0].Kind != EntityReagent || refs[0].CodeOrID != "R-001" {
		t.Fatalf("unexpected ref[0]: %+v", refs[0])
	}
	if refs[1].Kind != EntityCage || refs[1].CodeOrID != "C-101" {
		t.Fatalf("unexpected ref[1]: %+v", refs[1])
	}
	if refs[2].Kind != EntityReagent || refs[2].CodeOrID != "R-002" {
		t.Fatalf("unexpected ref[2]: %+v", refs[2])
	}

	traceRefs := ParseEntityRefs("@trace cage=C-101 animal=#1 tissue=肝 box=box-80 slot=A1", 0)
	if len(traceRefs) != 1 || traceRefs[0].Kind != EntityTrace || traceRefs[0].TraceKV["slot"] != "A1" {
		t.Fatalf("unexpected trace ref: %+v", traceRefs)
	}
}

func TestXC004_HoverCardQuickDispenseAutoFillAnd5sUndo(t *testing.T) {
	line := "一抗 @Ab-GFP 按 1:1000 稀释配制 5 mL 室温等待"
	card := BuildReagentHoverCard(ReagentCardInput{
		EntityID: "id-ab-gfp-immutable", LabelCode: "Ab-GFP", Name: "pantry://Anti-GFP",
		Location: "-20°C A1", LotNo: "LOT26A", RemainingQty: 20, Unit: "mL", StatusBadge: "在库",
	}, line, "exp/wb-01.md", false)

	if card.DwellMS != EntityHoverDwellMS || card.GraceMS != EntityHoverGraceMS {
		t.Fatalf("hover timing mismatch: dwell=%d grace=%d", card.DwellMS, card.GraceMS)
	}
	if !card.AutoFilledFromLine || card.DispenseQty != 5 || card.DispenseUnit != "mL" {
		t.Fatalf("expected same-line dilution volume auto-fill 5 mL, got %+v", card)
	}
	if strings.Contains(card.DisplayName, "pantry://") {
		t.Fatalf("internal URI leaked into DisplayName: %q", card.DisplayName)
	}

	ledger := labops.NewReversalLedger(labops.NewProjectionBus())
	t0 := time.Date(2026, 12, 30, 14, 0, 0, 0, time.Local)
	tx, tok, err := QuickDispenseAction(card, ledger, "alice", t0)
	if err != nil {
		t.Fatalf("QuickDispenseAction failed: %v", err)
	}
	if tx.ItemID != "id-ab-gfp-immutable" || tx.Delta != -5 || tx.ExperimentRef != "exp/wb-01.md" {
		t.Fatalf("unexpected dispense tx: %+v", tx)
	}
	if ledger.Balance("id-ab-gfp-immutable", 20) != 15 {
		t.Fatalf("expected remaining 15 mL")
	}
	if _, err := ledger.Undo(tok, t0.Add(2*time.Second)); err != nil {
		t.Fatalf("expected 5s undo to succeed: %v", err)
	}
	if ledger.Balance("id-ab-gfp-immutable", 20) != 20 {
		t.Fatalf("expected balance restored to 20 mL after undo")
	}

	// Sealed / read-only doc must block quick dispense.
	roCard := BuildReagentHoverCard(ReagentCardInput{EntityID: "id-1", LabelCode: "R-1", Unit: "mL"}, "", "exp/sealed.md", true)
	if roCard.CanQuickDispense {
		t.Fatalf("read-only card must hide quick dispense")
	}
	if _, _, err := QuickDispenseAction(roCard, ledger, "alice", t0); !errors.Is(err, ErrQuickDispenseBlocked) {
		t.Fatalf("expected ErrQuickDispenseBlocked, got %v", err)
	}

	// @cage hover card model.
	cage := BuildCageHoverCard(CageCardInput{
		EntityID: "cage-uuid-1", CageCode: "C-101", Group: "Treat",
		Strain: "C57BL/6J", ActiveCount: 4, MaxPerCage: 5, LatestWeight: 23.4, WelfareBadge: "正常",
	}, "exp/viv.md")
	if cage.Kind != EntityCage || !cage.CanOpenDetail || !strings.Contains(cage.Subtitle, "4/5") {
		t.Fatalf("unexpected cage hover card: %+v", cage)
	}
}

func TestXC004_RenamePropagationPreviewSkipsSealedAndNoSilentRewrite(t *testing.T) {
	origEditable := "使用 @R-001 配液，勿改 ` @R-001 ` 与 \\@R-001\n```md\n@R-001\n```"
	origSealed := "封存实验记录：@R-001"
	docs := []RenameSourceDoc{
		{RelPath: "exp/editable.md", Title: "可编辑实验", Content: origEditable, IsSealed: false},
		{RelPath: "exp/sealed.md", Title: "已封存实验", Content: origSealed, IsSealed: true},
	}

	preview := BuildRenamePropagationPreview(EntityReagent, "imm-id-1", "R-001", "R-101", docs)
	if !preview.RequiresConfirm || len(preview.EditableDocs) != 1 || len(preview.SealedSkipped) != 1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if preview.TotalReplacements != 1 {
		t.Fatalf("expected exactly 1 unescaped non-code replacement, got %d", preview.TotalReplacements)
	}
	if preview.SealedSkipped[0].Selected {
		t.Fatalf("sealed doc must never be selected for rewrite")
	}
	// Preview MUST NOT mutate caller's doc contents.
	if docs[0].Content != origEditable || docs[1].Content != origSealed {
		t.Fatalf("preview mutated source docs")
	}

	// Applying confirmed rename updates only the active mention and blocks sealed doc.
	updated, cnt, err := ApplyConfirmedRenameToContent(origEditable, "R-001", "R-101", EntityReagent, false)
	if err != nil || cnt != 1 || !strings.Contains(updated, "使用 @R-101") || !strings.Contains(updated, "` @R-001 `") || !strings.Contains(updated, "\\@R-001") {
		t.Fatalf("unexpected confirmed rename output: cnt=%d err=%v out=%q", cnt, err, updated)
	}
	if _, _, err := ApplyConfirmedRenameToContent(origSealed, "R-001", "R-101", EntityReagent, true); !errors.Is(err, ErrRenameSealedDocBlocked) {
		t.Fatalf("expected ErrRenameSealedDocBlocked, got %v", err)
	}
}
