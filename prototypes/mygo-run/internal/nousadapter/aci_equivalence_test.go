package nousadapter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterNous/pkg/aci"
)

func TestHumanAIEquivalenceGuardrailsViaNousAdapter(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	docPath := filepath.Join(vault, "equiv.asterml")
	src := `---
asterml: "2.1"
kind: experiment
id: exp-equiv
title: Human AI Equivalence
---

` + "```" + `asterlab
kind: group_table
id: gt-1
schema: 1
title: Groups
rows:
  - {id: ctrl, name: Ctrl, role: control, independent_n: 1, technical_repeats: 3}
  - {id: blank, name: Blank, role: blank, independent_n: 1, technical_repeats: 1}
` + "```" + `

` + "```" + `asterlab
kind: plate
id: plate-1
schema: 1
title: Equiv Plate
format: 24
pinned_wells: [B2]
groups:
  ctrl: [A1, A2, A3]
  blank: [B2]
roles:
  B2: blank
excluded_wells: [A2]
` + "```" + `

` + "```" + `asterlab
kind: data_table
id: dt-1
schema: 1
title: Readout
container_ref: plate-1
columns:
  - {key: well, label: Well, value_kind: text}
  - {key: od, label: OD, value_kind: number}
rows:
  - {well: A1, od: 1.0}
` + "```" + `
`
	if err := os.WriteFile(docPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	curSrc := src
	modeLab := false
	committedCount := 0
	p := DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { return curSrc },
		VaultRoot: func() string { return vault },
		ModeLab:   func() bool { return modeLab },
		OnCommitted: func(next string) {
			committedCount++
			curSrc = next
		},
	}

	svc := NewACIService(p, "equiv-sess", nil)

	// 1. Recorded-data lock must block AI plate reassignment identically to UI.
	lockResp := svc.AssignSamples(ctx, aci.AssignSamplesReq{
		PlateID: "plate-1", GroupID: "ctrl", Wells: []string{"A4"},
	})
	if lockResp.OK || lockResp.Status != aci.StatusBlocked || lockResp.Error.Code != "LOCKED_RECORDED_DATA" {
		t.Fatalf("expected LOCKED_RECORDED_DATA via nousadapter, got %+v", lockResp)
	}

	// 2. Chat draft seeding via nousadapter does NOT write formal .asterml.
	seedResp := svc.CalculateSeeding(ctx, aci.CalculateSeedingReq{
		Title:              "Equiv Seeding",
		PlateID:            "plate-1",
		TargetScope:        "cell_seeded_wells",
		TargetCellsPerWell: 5000,
		VolumePerWellUL:    100,
		OveragePct:         10,
		SquareCounts:       []int{45, 45, 45, 45},
		DilutionFactor:     2,
	})
	if !seedResp.OK || seedResp.Status != aci.StatusDraft || committedCount != 0 {
		t.Fatalf("expected draft without commit, got %+v (committed=%d)", seedResp, committedCount)
	}

	// 3. Explicit user confirmation commits through HarnessGate & fires OnCommitted.
	commitResp := svc.CommitDraftWidget(ctx, seedResp.DraftWidget.DraftID, "")
	if !commitResp.OK || commitResp.Status != aci.StatusCommitted || committedCount != 1 {
		t.Fatalf("expected CommitDraftWidget -> OnCommitted, got %+v (committed=%d)", commitResp, committedCount)
	}
	if !strings.Contains(curSrc, "mode: seeding") {
		t.Fatalf("committed source missing seeding calculator:\n%s", curSrc)
	}

	// 4. ModeLab shields structural inserts via nousadapter.
	modeLab = true
	blkResp := svc.InsertComponent(ctx, aci.InsertComponentReq{Kind: "plate", Title: "ShouldBlock"})
	if blkResp.OK || blkResp.Status != aci.StatusBlocked || blkResp.Error.Code != "MODE_BLOCKED" {
		t.Fatalf("expected MODE_BLOCKED in ModeLab, got %+v", blkResp)
	}
}

func TestWave1CreatePlateEquivalenceAndEdgePBSIsolation(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	docPath := filepath.Join(vault, "wave1-plate.asterml")
	curSrc := "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-w1-eq\ntitle: Wave 1 Plate Equivalence\n---\n\n#@ 1. Setup {#s1}\n\nReady.\n"
	if err := os.WriteFile(docPath, []byte(curSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	p := DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { return curSrc },
		VaultRoot: func() string { return vault },
		OnCommitted: func(next string) {
			curSrc = next
		},
	}
	svc := NewACIService(p, "w1-eq", nil)

	resp := svc.CreatePlate(ctx, aci.CreatePlateReq{
		Title:     "96-Well Viability Plate",
		Format:    96,
		EdgeBlank: true,
		Groups: []aci.PlateGroupInput{
			{Name: "Vehicle", Role: "vehicle", IndependentN: 4, TechnicalRepeats: 3},
			{Name: "LowDose", Role: "treatment", IndependentN: 4, TechnicalRepeats: 3},
			{Name: "HighDose", Role: "treatment", IndependentN: 4, TechnicalRepeats: 3},
		},
	})
	if !resp.OK || resp.Status != aci.StatusCommitted {
		t.Fatalf("create_plate failed: %+v", resp)
	}

	doc, err := asterdoc.Parse(curSrc)
	if err != nil {
		t.Fatalf("asterdoc.Parse failed: %v\n%s", err, curSrc)
	}
	// Must have ONLY 3 groups (NO phantom blank group for PBS edge guard!).
	groups := doc.GroupList()
	if len(groups) != 3 {
		t.Fatalf("expected exact 3 experimental groups (no fake edge_pbs blank group), got %d: %+v", len(groups), groups)
	}
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.ID), "edge") || strings.EqualFold(g.Role, "blank") {
			t.Fatalf("unexpected fake edge blank group in group_table: %+v", g)
		}
	}

	// Verify Wave-1 per-well samples, replicates, and edge_pbs roles.
	var plateID string
	for _, m := range doc.Modules {
		if m.Kind == "plate" {
			plateID = m.ID
			break
		}
	}
	ins := svc.InspectObject(ctx, aci.InspectObjectReq{ObjectID: plateID})
	if !ins.OK {
		t.Fatalf("inspect_object failed: %+v", ins)
	}
	resMap := ins.Result.(map[string]any)
	dataMap := resMap["data"].(map[string]any)
	samplesMap, _ := dataMap["samples"].(map[string]any)
	repsMap, _ := dataMap["replicates"].(map[string]any)
	rolesMap, _ := dataMap["roles"].(map[string]any)

	if len(samplesMap) != 36 || len(repsMap) != 36 {
		t.Fatalf("expected 36 per-well sample & replicate entries, got samples=%d reps=%d\n%s", len(samplesMap), len(repsMap), curSrc)
	}
	uniqueSamples := map[string]int{}
	for _, sid := range samplesMap {
		uniqueSamples[sid.(string)]++
	}
	if len(uniqueSamples) != 12 {
		t.Fatalf("expected 12 independent biological SampleIDs (4 per group), got %d: %v", len(uniqueSamples), uniqueSamples)
	}
	edgeGuardCount, sampleRoleCount := 0, 0
	var states []asterdoc.PlateWellState
	groupsRaw, _ := dataMap["groups"].(map[string]any)
	wellGroup := map[string]string{}
	for gid, rawWs := range groupsRaw {
		if arr, ok := rawWs.([]any); ok {
			for _, w := range arr {
				wellGroup[strings.ToUpper(w.(string))] = gid
			}
		}
	}
	if len(groupsRaw) != 3 {
		t.Fatalf("expected 3 experimental groups in plate.groups (edge wells ungrouped), got %d: %v", len(groupsRaw), groupsRaw)
	}
	for w, r := range rolesMap {
		rs := r.(string)
		gid := wellGroup[w]
		if rs == "edge_pbs" && gid == "" {
			edgeGuardCount++
		} else if rs == "sample" && gid != "" {
			sampleRoleCount++
		}
		states = append(states, asterdoc.PlateWellState{Well: w, GroupID: gid, Role: rs})
	}
	if edgeGuardCount != 36 || sampleRoleCount != 36 {
		t.Fatalf("expected 36 ungrouped outer edge-guard wells and 36 inner sample wells, got edge=%d sample=%d", edgeGuardCount, sampleRoleCount)
	}

	// ScopeCellSeededWells resolves the exact 36 inner wells (excluding outer edge-guard wells).
	seeded, err := asterdoc.ResolveOperationTargetWells(states, asterdoc.OperationTargetRef{ContainerID: plateID, Scope: asterdoc.ScopeCellSeededWells})
	if err != nil || len(seeded) != 36 {
		t.Fatalf("ScopeCellSeededWells want 36 wells, got %d (err=%v)", len(seeded), err)
	}

	// Zero SCI-01 / SCI-UNIT / blocking diagnostics!
	diags := asterdoc.DiagnoseDocument(doc, asterdoc.BuildSciGraph(doc))
	for _, d := range diags {
		if d.Code == "SCI-01" || strings.HasPrefix(d.Code, "SCI-UNIT") || d.Severity == asterdoc.SeverityBlocking {
			t.Fatalf("unexpected scientific diagnostic on create_plate output: %+v\n%s", d, curSrc)
		}
	}
}
