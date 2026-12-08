package asterdoc

import (
	"strings"
	"testing"
)

func TestBiologicalUnitsVsTechnicalWells(t *testing.T) {
	src := `---
asterml: "2.1"
title: BiologicalUnit vs TechWells
---

` + "```asterlab" + `
id: gt-bio
kind: group_table
schema: 1
title: 分组设计
rows:
  - id: g_ctrl
    name: 对照组
    role: control
    independent_n: 3
    technical_repeats: 4
  - id: g_treat
    name: 给药组
    role: treatment
    independent_n: 3
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-bio
kind: plate
schema: 1
format: 48
groups:
  g_ctrl: [A1, A2, A3, A4, B1, B2, B3, B4, C1, C2, C3, C4]
  g_treat: [D1, D2, D3, D4, D5, D6, E1, E2, E3, E4, E5, E6, F1]
roles:
  F1: blank
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	g := BuildSciGraph(doc)
	if g == nil {
		t.Fatal("BuildSciGraph returned nil")
	}

	ctrlBios := make([]BiologicalUnit, 0)
	treatBios := make([]BiologicalUnit, 0)
	for _, bu := range g.BiologicalUnits {
		switch bu.GroupID {
		case "g_ctrl":
			ctrlBios = append(ctrlBios, bu)
		case "g_treat":
			treatBios = append(treatBios, bu)
		}
	}

	if len(ctrlBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_ctrl (n=3), got %d", len(ctrlBios))
	}
	if len(treatBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_treat (n=3), got %d", len(treatBios))
	}

	for i, bu := range ctrlBios {
		if bu.BioRepIndex != i+1 {
			t.Errorf("ctrl bio unit %d: BioRepIndex=%d, want %d", i, bu.BioRepIndex, i+1)
		}
		if len(bu.TechWells) != 4 {
			t.Fatalf("ctrl bio unit %d: len(TechWells)=%d, want 4 (%v)", i, len(bu.TechWells), bu.TechWells)
		}
		for tIdx, tw := range bu.TechWells {
			if !strings.HasPrefix(tw, "plate-bio:") {
				t.Errorf("TechWell %q missing plateID:wellID prefix", tw)
			}
			wellID := strings.TrimPrefix(tw, "plate-bio:")
			u, ok := g.UnitForWell("plate-bio", wellID)
			if !ok {
				t.Fatalf("UnitForWell(plate-bio, %s) not found", wellID)
			}
			if u.BiologicalUnitID != bu.ID {
				t.Errorf("well %s BiologicalUnitID=%q, want %q", wellID, u.BiologicalUnitID, bu.ID)
			}
			if u.TechRepIndex != tIdx+1 {
				t.Errorf("well %s TechRepIndex=%d, want %d", wellID, u.TechRepIndex, tIdx+1)
			}
			if u.RepIndex != i*4+tIdx+1 {
				t.Errorf("well %s backward-compat RepIndex=%d, want %d", wellID, u.RepIndex, i*4+tIdx+1)
			}
		}
	}

	// Blank well F1 must not belong to any BiologicalUnit.
	blankUnit, ok := g.UnitForWell("plate-bio", "F1")
	if !ok {
		t.Fatal("UnitForWell(plate-bio, F1) not found")
	}
	if !blankUnit.Blank || blankUnit.BiologicalUnitID != "" || blankUnit.TechRepIndex != 0 {
		t.Errorf("blank well F1 should not be assigned to a BiologicalUnit: %+v", blankUnit)
	}
}

func TestDistinctContainersSharingGroupIDRemainDistinct(t *testing.T) {
	src := `---
asterml: "2.1"
title: Multi-container shared group
---

` + "```asterlab" + `
id: gt-shared
kind: group_table
schema: 1
title: 分组
rows:
  - id: g_shared
    name: 共享处理组
    role: treatment
    independent_n: 3
    technical_repeats: 4
` + "```" + `

` + "```asterlab" + `
id: plate-1
kind: plate
schema: 1
format: 12
groups:
  g_shared: [A1, A2, A3, A4, B1, B2]
` + "```" + `

` + "```asterlab" + `
id: plate-2
kind: plate
schema: 1
format: 12
groups:
  g_shared: [A1, A2, A3, A4, B1, B2]
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	g := BuildSciGraph(doc)
	if len(g.Containers) != 2 {
		t.Fatalf("expected 2 distinct containers, got %d", len(g.Containers))
	}
	if g.Containers[0].ID != "plate-1" || g.Containers[1].ID != "plate-2" {
		t.Fatalf("container IDs = [%s, %s], want [plate-1, plate-2]", g.Containers[0].ID, g.Containers[1].ID)
	}
	if g.Containers[0].SampleWells != 6 || g.Containers[1].SampleWells != 6 {
		t.Fatalf("container SampleWells = [%d, %d], want [6, 6]", g.Containers[0].SampleWells, g.Containers[1].SampleWells)
	}

	u1, ok1 := g.UnitForWell("plate-1", "A1")
	u2, ok2 := g.UnitForWell("plate-2", "A1")
	if !ok1 || !ok2 {
		t.Fatalf("expected both plate-1:A1 and plate-2:A1 units to exist")
	}
	if u1.PlateID == u2.PlateID {
		t.Fatalf("distinct containers collapsed into same PlateID %q", u1.PlateID)
	}

	var sharedBios []BiologicalUnit
	for _, bu := range g.BiologicalUnits {
		if bu.GroupID == "g_shared" {
			sharedBios = append(sharedBios, bu)
		}
	}
	if len(sharedBios) != 3 {
		t.Fatalf("expected 3 BiologicalUnits for g_shared across 2 plates, got %d", len(sharedBios))
	}
	totalTech := 0
	for _, bu := range sharedBios {
		totalTech += len(bu.TechWells)
		if len(bu.TechWells) != 4 {
			t.Errorf("bio unit %s has %d tech wells, want 4", bu.ID, len(bu.TechWells))
		}
	}
	if totalTech != 12 {
		t.Errorf("total tech wells = %d, want 12", totalTech)
	}
}
