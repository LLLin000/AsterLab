package labio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestExportExperimentXLSXRoundTripViaParseXLSX(t *testing.T) {
	vpu1 := 10.0
	tot1 := 120.0
	vpu2 := 1.0
	tot2 := 12.0

	exp := ExperimentXLSXData{
		Title: "20261216 CCK-8 & BCA Experiment <v2>",
		Metadata: []XLSXMetaRow{
			{Key: "Experiment ID", Value: "exp-20261216-001", Note: "Primary screen"},
			{Key: "Operator", Value: "Lin", Note: "Passage P4"},
		},
		Groups: []XLSXGroupRow{
			{
				ID:           "grp-ctrl",
				Name:         "Control (0.1% DMSO)",
				Role:         "control",
				Condition:    "Vehicle",
				IndependentN: 3,
				TechRepeats:  3,
				Factors:      map[string]string{"Drug": "DMSO", "Time": "24h"},
			},
			{
				ID:           "grp-drug",
				Name:         "Drug 10 uM",
				Role:         "treatment",
				Condition:    "10 uM",
				IndependentN: 3,
				TechRepeats:  3,
				Factors:      map[string]string{"Drug": "CompoundA", "Time": "24h"},
			},
		},
		Plates: []XLSXPlateLayout{
			{
				Title:  "96-Well CCK-8 Plate",
				Format: 96,
				Cells: []XLSXPlateCell{
					{Coord: "A1", Group: "Control", SampleID: "S1", Role: "control", Replicate: 1},
					{Coord: "A2", Group: "Control", SampleID: "S1", Role: "control", Replicate: 2},
					{Coord: "B1", Group: "Drug 10 uM", SampleID: "S2", Role: "sample", Replicate: 1, Excluded: true},
				},
			},
		},
		Recipes: []XLSXRecipe{
			{
				Title:       "Reaction MasterMix",
				Mode:        "group_mastermix",
				SampleCount: 10,
				ExcessPct:   20,
				Summary:     "10 reactions + 20% excess = 12x",
				Items: []XLSXRecipeItem{
					{Name: "2x Buffer", Role: "buffer", VolumePerUnit: &vpu1, TotalVolume: &tot1, Unit: "uL"},
					{Name: "Enzyme", Role: "reagent", VolumePerUnit: &vpu2, TotalVolume: &tot2, Unit: "uL", Note: "Keep on ice"},
				},
			},
		},
		RawTables: []XLSXDataTable{
			{
				Headers: []string{"Well", "Group", "OD450", "Excluded"},
				Rows: [][]string{
					{"A1", "Control", "0.912", "false"},
					{"A2", "Control", "0.905", "false"},
					{"B1", "Drug 10 uM", "0.451", "true"},
				},
			},
		},
		AnalyzedTables: []XLSXDataTable{
			{
				Headers: []string{"Group", "Mean OD450", "Viability (%)"},
				Rows: [][]string{
					{"Control", "0.9085", "100.0"},
					{"Drug 10 uM", "0.451", "49.64"},
				},
			},
		},
	}

	xlsxBytes, err := ExportExperimentXLSX(exp)
	if err != nil {
		t.Fatalf("ExportExperimentXLSX failed: %v", err)
	}

	// Verify ZIP + strict XML well-formedness across every entry.
	zr, err := zip.NewReader(bytes.NewReader(xlsxBytes), int64(len(xlsxBytes)))
	if err != nil {
		t.Fatalf("invalid xlsx zip: %v", err)
	}
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(bytes.NewReader(raw))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("malformed XML in %s: %v\n%s", f.Name, err, string(raw))
			}
		}
	}

	// Round-trip every sheet using existing ParseTabularData / parseXLSX.
	metaTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Metadata"})
	if err != nil {
		t.Fatalf("parse Metadata sheet: %v", err)
	}
	if metaTbl.Sheet != "Metadata" || metaTbl.Rows[1][1] != "20261216 CCK-8 & BCA Experiment <v2>" {
		t.Fatalf("Metadata round-trip mismatch: %+v", metaTbl.Rows)
	}

	grpTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Groups"})
	if err != nil {
		t.Fatalf("parse Groups sheet: %v", err)
	}
	if len(grpTbl.Rows) != 3 || grpTbl.Rows[1][1] != "Control (0.1% DMSO)" || grpTbl.Rows[1][4] != "3" {
		t.Fatalf("Groups round-trip mismatch: %+v", grpTbl.Rows)
	}

	plateTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Plate Layout"})
	if err != nil {
		t.Fatalf("parse Plate Layout sheet: %v", err)
	}
	if len(plateTbl.Rows) < 10 || plateTbl.Rows[2][0] != "A" || !strings.Contains(plateTbl.Rows[2][1], "Control") {
		t.Fatalf("Plate Layout round-trip mismatch: %+v", plateTbl.Rows[:4])
	}

	recTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Calculator Recipes"})
	if err != nil {
		t.Fatalf("parse Calculator Recipes sheet: %v", err)
	}
	if len(recTbl.Rows) != 3 || recTbl.Rows[1][2] != "2x Buffer" || recTbl.Rows[1][7] != "120" {
		t.Fatalf("Recipes round-trip mismatch: %+v", recTbl.Rows)
	}

	rawTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Raw Data"})
	if err != nil {
		t.Fatalf("parse Raw Data sheet: %v", err)
	}
	if len(rawTbl.Rows) != 4 || rawTbl.Rows[1][0] != "A1" || rawTbl.Rows[1][2] != "0.912" {
		t.Fatalf("Raw Data round-trip mismatch: %+v", rawTbl.Rows)
	}

	anaTbl, err := ParseTabularData(xlsxBytes, TabularOptions{Format: "xlsx", SheetName: "Analyzed Results"})
	if err != nil {
		t.Fatalf("parse Analyzed Results sheet: %v", err)
	}
	if len(anaTbl.Rows) != 3 || anaTbl.Rows[2][0] != "Drug 10 uM" || anaTbl.Rows[2][2] != "49.64" {
		t.Fatalf("Analyzed Results round-trip mismatch: %+v", anaTbl.Rows)
	}
}
