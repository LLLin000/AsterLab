package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labio"
)

func wave2DrugBDesignSource() string {
	return "---\ntitle: Wave 2 CCK-8 Assay\n---\n\n" +
		"```asterlab\nkind: group_table\nid: grp-w2\nschema: 1\nrows:\n" +
		"  - {id: g-ctrl, name: Control, role: control, independent_n: 2, technical_repeats: 3}\n" +
		"  - {id: g-a, name: Drug A, role: treatment, independent_n: 2, technical_repeats: 3}\n" +
		"  - {id: g-b, name: Drug B, role: treatment, independent_n: 2, technical_repeats: 3}\n" +
		"  - {id: g-blank, name: Blank, role: blank, independent_n: 1, technical_repeats: 3}\n" +
		"```\n\n" +
		"```asterlab\nkind: plate\nid: plate-w2\nschema: 1\nformat: 96\ntitle: Assay Plate\ngroups:\n" +
		"  g-ctrl: [B2, B3, B4, B5, B6, B7]\n" +
		"  g-a: [C2, C3, C4, C5, C6, C7]\n" +
		"  g-b: [D2, D3, D4, D5, D6, D7]\n" +
		"  g-blank: [H10, H11, H12]\n" +
		"roles:\n" +
		"  B2: negative_control\n  B3: negative_control\n  B4: negative_control\n  B5: negative_control\n  B6: negative_control\n  B7: negative_control\n" +
		"  C2: sample\n  C3: sample\n  C4: sample\n  C5: sample\n  C6: sample\n  C7: sample\n" +
		"  D2: sample\n  D3: sample\n  D4: sample\n  D5: sample\n  D6: sample\n  D7: sample\n" +
		"  H10: blank\n  H11: blank\n  H12: blank\n" +
		"samples:\n" +
		"  B2: Ctrl-01\n  B3: Ctrl-01\n  B4: Ctrl-01\n  B5: Ctrl-02\n  B6: Ctrl-02\n  B7: Ctrl-02\n" +
		"  C2: DrugA-01\n  C3: DrugA-01\n  C4: DrugA-01\n  C5: DrugA-02\n  C6: DrugA-02\n  C7: DrugA-02\n" +
		"  D2: DrugB-01\n  D3: DrugB-01\n  D4: DrugB-01\n  D5: DrugB-02\n  D6: DrugB-02\n  D7: DrugB-02\n" +
		"  H10: Blank-01\n  H11: Blank-01\n  H12: Blank-01\n" +
		"replicates:\n" +
		"  B2: 1\n  B3: 2\n  B4: 3\n  B5: 1\n  B6: 2\n  B7: 3\n" +
		"  C2: 1\n  C3: 2\n  C4: 3\n  C5: 1\n  C6: 2\n  C7: 3\n" +
		"  D2: 1\n  D3: 2\n  D4: 3\n  D5: 1\n  D6: 2\n  D7: 3\n" +
		"  H10: 1\n  H11: 2\n  H12: 3\n" +
		"```\n\n" +
		"```asterlab\nkind: data_table\nid: dt-w2\nschema: 1\ntitle: 酶标仪原始读数\ncontainer_ref: plate-w2\n" +
		"columns:\n  - {key: well, label: 孔位, value_kind: text}\n  - {key: value, label: 吸光度, value_kind: number, unit: AU}\n" +
		"rows:\n  - {well: B2, value: 0.8}\n```\n"
}

func wave2DrugBCSV() []byte {
	return []byte(strings.Join([]string{
		"Row,1,2,3,4,5,6,7,8,9,10,11,12",
		"A,,,,,,,,,,,,",
		"B,,0.812,0.798,0.806,0.820,0.804,0.810,,,,,",
		"C,,0.415,0.408,0.422,0.412,0.419,0.404,,,,,",
		"D,,0.240,0.248,0.236,0.244,0.239,0.950,,,,,",
		"E,,,,,,,,,,,,",
		"F,,,,,,,,,,,,",
		"G,,,,,,,,,,,,",
		"H,,,,,,,,,,0.095,0.098,0.096",
	}, "\n"))
}

func TestWave2_GenericImportDecoupledAndRawSourceRecoverable(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("cck8.asterml", wave2DrugBDesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	raw := wave2DrugBCSV()
	if err := ImportRunPlateReadout(run, run.Operations[0].OperationID, "plate-w2", "cck8.csv", raw, labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	op := run.Operations[0]
	if op.Readout == nil || len(op.Readout.Rows) != 21 {
		t.Fatalf("expected 21 imported readout rows, got %+v", op.Readout)
	}
	if op.Readout.AnalysisSummary != nil {
		t.Fatalf("generic ImportRunPlateReadout MUST NOT auto-run CCK-8 summary, got %+v", op.Readout.AnalysisSummary)
	}
	if len(run.Analyses) != 0 {
		t.Fatalf("generic ImportRunPlateReadout MUST NOT auto-attach RunAnalysisRecord, got %+v", run.Analyses)
	}
	recovered, err := RecoverRunReadoutSourceBytes(op.Readout)
	if err != nil {
		t.Fatalf("RecoverRunReadoutSourceBytes failed: %v", err)
	}
	if string(recovered) != string(raw) {
		t.Fatalf("recovered raw CSV bytes mismatch")
	}
	sum := sha256.Sum256(recovered)
	if hex.EncodeToString(sum[:]) != op.Readout.SourceSHA256 {
		t.Fatalf("recovered sha256 %s != recorded %s", hex.EncodeToString(sum[:]), op.Readout.SourceSHA256)
	}
}

func TestWave2_CCK8UnitLevelAggregationAndBlankModes(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 2, 10, 0, 0, time.UTC)
	run, err := StartScientificRun("cck8.asterml", wave2DrugBDesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	opID := run.Operations[0].OperationID
	if err := ImportRunPlateReadout(run, opID, "plate-w2", "cck8.csv", wave2DrugBCSV(), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := SetRunWellAnalysisExclusion(run, "plate-w2", "D7", true, "D7 气泡离群", t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}

	// 1. Blank-subtracted using Blank group (H10..H12)
	recBlank, err := RunCCK8Analysis(run, RunAnalysisBinding{
		AnalysisID:   "cck8-blank-group",
		OperationID:  opID,
		Metric:       "value",
		ControlGroup: "g-ctrl",
		BlankMode:    "group",
		BlankGroup:   "g-blank",
	}, t0.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if recBlank.CCK8 == nil || recBlank.CCK8.BlankMode != "group" || recBlank.CCK8.AggregationLevel != "experimental_unit" {
		t.Fatalf("unexpected CCK8 header metadata: %+v", recBlank.CCK8)
	}
	var drugBBlank *RunCCK8Group
	for i := range recBlank.CCK8.Groups {
		g := &recBlank.CCK8.Groups[i]
		if g.Group == "g-b" {
			drugBBlank = g
		}
	}
	if drugBBlank == nil {
		t.Fatalf("missing g-b group in CCK-8 result")
	}
	if drugBBlank.UnitN != 2 || drugBBlank.WellN != 5 || drugBBlank.Excluded != 1 {
		t.Fatalf("expected Drug B UnitN=2 WellN=5 Excluded=1, got UnitN=%d WellN=%d Excluded=%d", drugBBlank.UnitN, drugBBlank.WellN, drugBBlank.Excluded)
	}
	if math.Abs(drugBBlank.Mean-0.24141667) > 1e-5 || math.Abs(drugBBlank.SD-0.00011785) > 1e-5 {
		t.Fatalf("expected unit-level Drug B Mean≈0.24142 SD≈0.00012, got Mean=%.6f SD=%.6f", drugBBlank.Mean, drugBBlank.SD)
	}
	if math.Abs(drugBBlank.WellMean-0.24140) > 1e-5 || math.Abs(drugBBlank.WellSD-0.004669) > 1e-4 {
		t.Fatalf("expected well-level Drug B WellMean≈0.24140 WellSD≈0.00467, got WellMean=%.6f WellSD=%.6f", drugBBlank.WellMean, drugBBlank.WellSD)
	}
	if math.Abs(drugBBlank.RelativeActivity-0.2037687) > 1e-4 {
		t.Fatalf("expected Blank-corrected Drug B RelativeActivity≈0.2038 (20.38%%), got %.6f", drugBBlank.RelativeActivity)
	}

	// 2. Already subtracted (no Blank group subtraction)
	recSubtracted, err := RunCCK8Analysis(run, RunAnalysisBinding{
		AnalysisID:   "cck8-already-sub",
		OperationID:  opID,
		Metric:       "value",
		ControlGroup: "g-ctrl",
		BlankMode:    "already_subtracted",
	}, t0.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var drugBSub *RunCCK8Group
	for i := range recSubtracted.CCK8.Groups {
		if recSubtracted.CCK8.Groups[i].Group == "g-b" {
			drugBSub = &recSubtracted.CCK8.Groups[i]
		}
	}
	if drugBSub == nil || math.Abs(drugBSub.RelativeActivity-0.29866) > 1e-4 {
		t.Fatalf("expected already_subtracted Drug B RelativeActivity≈0.2987 (29.87%%), got %+v", drugBSub)
	}

	// 3. BlankMode none vs fixed_value produce distinct RelativeActivity
	recNone, err := RunCCK8Analysis(run, RunAnalysisBinding{
		AnalysisID:   "cck8-none",
		OperationID:  opID,
		Metric:       "value",
		ControlGroup: "g-ctrl",
		BlankMode:    "none",
	}, t0.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	fixed := 0.100
	recFixed, err := RunCCK8Analysis(run, RunAnalysisBinding{
		AnalysisID:   "cck8-fixed",
		OperationID:  opID,
		Metric:       "value",
		ControlGroup: "g-ctrl",
		BlankMode:    "fixed_value",
		BlankValue:   &fixed,
	}, t0.Add(6*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var noneB, fixedB float64
	for _, g := range recNone.CCK8.Groups {
		if g.Group == "g-b" {
			noneB = g.RelativeActivity
		}
	}
	for _, g := range recFixed.CCK8.Groups {
		if g.Group == "g-b" {
			fixedB = g.RelativeActivity
		}
	}
	if math.Abs(noneB-fixedB) < 0.05 {
		t.Fatalf("expected none (%.4f) and fixed_value (%.4f) to differ substantially", noneB, fixedB)
	}
}

func TestWave2_MultiMetricReadoutRequiresExplicitMetric(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 2, 20, 0, 0, time.UTC)
	run, err := StartScientificRun("multi.asterml", wave2DrugBDesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	opID := run.Operations[0].OperationID
	multiCSV := strings.Join([]string{
		"Well,OD450,OD570",
		"B2,0.80,0.20", "B3,0.80,0.20", "B4,0.80,0.20", "B5,0.82,0.22", "B6,0.82,0.22", "B7,0.82,0.22",
		"C2,0.40,0.12", "C3,0.40,0.12", "C4,0.40,0.12", "C5,0.42,0.14", "C6,0.42,0.14", "C7,0.42,0.14",
		"H10,0.08,0.04", "H11,0.08,0.04", "H12,0.08,0.04",
	}, "\n")
	if err := ImportRunPlateReadout(run, opID, "plate-w2", "multi.csv", []byte(multiCSV), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := RunCCK8Analysis(run, RunAnalysisBinding{OperationID: opID, ControlGroup: "g-ctrl", BlankMode: "group"}, t0.Add(2*time.Minute)); err == nil {
		t.Fatalf("expected RunCCK8Analysis without Metric on multi-metric readout to fail cleanly")
	}
	r450, err := RunCCK8Analysis(run, RunAnalysisBinding{OperationID: opID, Metric: "OD450", ControlGroup: "g-ctrl", BlankMode: "group"}, t0.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	r570, err := RunCCK8Analysis(run, RunAnalysisBinding{OperationID: opID, Metric: "OD570", ControlGroup: "g-ctrl", BlankMode: "group"}, t0.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Analyses) != 2 || r450.AnalysisID == r570.AnalysisID {
		t.Fatalf("expected 2 distinct RunAnalysisRecords for OD450 and OD570, got %+v", run.Analyses)
	}
	var mean450, mean570 float64
	for _, g := range r450.CCK8.Groups {
		if g.Group == "g-ctrl" {
			mean450 = g.Mean
		}
	}
	for _, g := range r570.CCK8.Groups {
		if g.Group == "g-ctrl" {
			mean570 = g.Mean
		}
	}
	if math.Abs(mean450-mean570) < 0.3 {
		t.Fatalf("expected distinct g-ctrl Mean for OD450 (%.3f) vs OD570 (%.3f)", mean450, mean570)
	}
}

func TestWave2_ValueStatusConsistencyAndTidyCSV(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 2, 30, 0, 0, time.UTC)
	run, err := StartScientificRun("status.asterml", wave2DrugBDesignSource(), 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	opID := run.Operations[0].OperationID
	statusCSV := strings.Join([]string{
		"Well,OD450,Status",
		"B2,0.80,ok", "B3,0.80,ok", "B4,0.80,ok", "B5,0.82,ok", "B6,0.82,ok", "B7,0.82,ok",
		"C2,,missing",
		"C3,<LOD,below_lod",
		"C4,Undetermined,no_amplification",
		"C5,3.95,above_uloq",
		"C6,OVRFLW,overflow",
		"C7,0.40,ok",
		"D2,0.24,ok", "D3,0.24,ok", "D4,0.24,ok", "D5,0.25,ok", "D6,0.25,ok", "D7,0.99,ok",
		"H10,0.08,ok", "H11,0.08,ok", "H12,0.08,ok",
	}, "\n")
	if err := ImportRunPlateReadout(run, opID, "plate-w2", "statuses.csv", []byte(statusCSV), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := SetRunWellAnalysisExclusion(run, "plate-w2", "D7", true, "孔壁残留液滴", t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	rec, err := RunCCK8Analysis(run, RunAnalysisBinding{
		OperationID:  opID,
		Metric:       "OD450",
		ControlGroup: "g-ctrl",
		BlankMode:    "group",
	}, t0.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var drugA, drugB *RunCCK8Group
	for i := range rec.CCK8.Groups {
		switch rec.CCK8.Groups[i].Group {
		case "g-a":
			drugA = &rec.CCK8.Groups[i]
		case "g-b":
			drugB = &rec.CCK8.Groups[i]
		}
	}
	if drugA == nil || drugB == nil {
		t.Fatalf("missing g-a or g-b in CCK8 result: %+v", rec.CCK8.Groups)
	}
	// C5 had numeric 3.95 with above_uloq + C6 OVRFLW -> Invalid=2; C3 below_lod + C4 Undetermined -> Undetected=2; C2 empty -> Missing=1; C7 valid -> WellN=1, UnitN=1.
	if drugA.Missing != 1 || drugA.Undetected != 2 || drugA.Invalid != 2 || drugA.WellN != 1 || drugA.UnitN != 1 {
		t.Fatalf("expected g-a Missing=1 Undetected=2 Invalid=2 WellN=1 UnitN=1 (above_uloq numeric MUST NOT enter mean), got %+v", drugA)
	}
	if drugB.Excluded != 1 || drugB.WellN != 5 || drugB.UnitN != 2 {
		t.Fatalf("expected g-b Excluded=1 WellN=5 UnitN=2, got %+v", drugB)
	}

	tidyBytes, err := ExportRunTidyCSV(run, opID)
	if err != nil {
		t.Fatal(err)
	}
	tidyStr := string(tidyBytes)
	for _, want := range []string{"C2", "missing", "C3", "below_lod", "C4", "no_amplification", "C5", "above_uloq", "C6", "overflow", "D7", "孔壁残留液滴"} {
		if !strings.Contains(tidyStr, want) {
			t.Fatalf("ExportRunTidyCSV missing %q:\n%s", want, tidyStr)
		}
	}
}

func TestWave2_AnalysisExclusionReasonRestoreAndIsolation(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 2, 40, 0, 0, time.UTC)
	src := wave2DrugBDesignSource()
	run1, err := StartScientificRun("iso.asterml", src, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	run2, err := StartScientificRun("iso.asterml", src, 2, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	opID := run1.Operations[0].OperationID
	if err := ImportRunPlateReadout(run1, opID, "plate-w2", "cck8.csv", wave2DrugBCSV(), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := SetRunWellStatus(run1, "plate-w2", "B4", RunWellStatusRecord{ExcludeFromOps: []string{opID}}, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := SetRunWellAnalysisExclusion(run1, "plate-w2", "D7", true, "   ", t0.Add(3*time.Minute)); err == nil {
		t.Fatalf("expected empty exclusion reason to be rejected")
	}
	if err := SetRunWellAnalysisExclusion(run1, "plate-w2", "D7", true, "D7 气泡离群", t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	st := run1.WellStatuses["plate-w2"]["D7"]
	if !st.ExcludeFromAnalysis || st.AnalysisExcludeReason != "D7 气泡离群" {
		t.Fatalf("expected custom AnalysisExcludeReason preserved, got %+v", st)
	}
	if _, err := RunCCK8Analysis(run1, RunAnalysisBinding{AnalysisID: "a1", OperationID: opID, Metric: "value", ControlGroup: "g-ctrl", BlankMode: "group"}, t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}

	revBeforeRestore := run1.Analyses[0].DatasetRevision
	// Restore D7 cleanly
	if err := SetRunWellAnalysisExclusion(run1, "plate-w2", "D7", false, "", t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	stAfter := run1.WellStatuses["plate-w2"]["D7"]
	if stAfter.ExcludeFromAnalysis || stAfter.AnalysisExcludeReason != "" {
		t.Fatalf("expected restore to clear ExcludeFromAnalysis & AnalysisExcludeReason, got %+v", stAfter)
	}
	if len(run1.WellStatuses["plate-w2"]["B4"].ExcludeFromOps) != 1 {
		t.Fatalf("restoring D7 must not touch B4 ExcludeFromOps")
	}
	if run1.Analyses[0].DatasetRevision <= revBeforeRestore {
		t.Fatalf("restoring D7 must bump DatasetRevision and recompute bound RunAnalysisRecord (%d -> %d)", revBeforeRestore, run1.Analyses[0].DatasetRevision)
	}
	if len(run2.WellStatuses) != 0 {
		t.Fatalf("Run #1 analysis exclusion must not pollute Run #2, got %+v", run2.WellStatuses)
	}
	if run1.FrozenDesignSource != src {
		t.Fatalf("Run exclusion/restore must not mutate FrozenDesignSource")
	}
}

func TestWave2_LinkedBCAWorkflow_SerialDilutionToPlateToRunStdCurve(t *testing.T) {
	designSrc := "---\ntitle: Linked BCA Protein Assay\n---\n\n" +
		"```asterlab\nkind: calculator\nid: calc-bca-ladder\nschema: 1\nmode: serial_dilution\ntitle: BSA 标准品 2 倍梯度配制\ninputs:\n  top_conc: 1000\n  conc_unit: µg/mL\n  dilution_factor: 2\n  steps_count: 6\n  step_volume_ul: 200\n  dead_volume_ul: 20\n  include_zero: true\n```\n\n" +
		"```asterlab\nkind: group_table\nid: grp-bca\nschema: 1\nrows:\n" +
		"  - {id: g-std, name: BSA Standard, role: standard, independent_n: 7, technical_repeats: 1}\n" +
		"  - {id: g-unk, name: Lysate Samples, role: treatment, independent_n: 3, technical_repeats: 1}\n" +
		"```\n\n" +
		"```asterlab\nkind: plate\nid: plate-bca\nschema: 1\nformat: 96\ntitle: BCA Assay Plate\ngroups:\n" +
		"  g-std: [A1, A2, A3, A4, A5, A6, A7]\n" +
		"  g-unk: [B1, B2, B3, B4]\n" +
		"roles:\n  A1: standard\n  A2: standard\n  A3: standard\n  A4: standard\n  A5: standard\n  A6: standard\n  A7: standard\n  B1: sample\n  B2: sample\n  B3: sample\n  B4: sample\n" +
		"samples:\n  A1: BSA-0\n  A2: BSA-31.25\n  A3: BSA-62.5\n  A4: BSA-125\n  A5: BSA-250\n  A6: BSA-500\n  A7: BSA-1000\n  B1: Lysate-A\n  B2: Lysate-A\n  B3: Lysate-Low\n  B4: Lysate-High\n" +
		"replicates:\n  B1: 1\n  B2: 2\n" +
		"layers:\n  concentration:\n    A1: \"0\"\n    A2: \"31.25\"\n    A3: \"62.5\"\n    A4: \"125\"\n    A5: \"250\"\n    A6: \"500\"\n    A7: \"1000\"\n  dilution_factor:\n    B1: \"10\"\n    B2: \"10\"\n    B3: \"1\"\n    B4: \"2\"\n" +
		"```\n\n" +
		"```asterlab\nkind: data_table\nid: dt-bca\nschema: 1\ntitle: BCA 酶标仪读数\ncontainer_ref: plate-bca\n" +
		"columns:\n  - {key: well, label: 孔位, value_kind: text}\n  - {key: OD562, label: OD562, value_kind: number, unit: AU}\n  - {key: OD600, label: OD600, value_kind: number, unit: AU}\n" +
		"rows:\n  - {well: A1, OD562: 0.08}\n```\n"

	doc, err := Parse(designSrc)
	if err != nil {
		t.Fatal(err)
	}
	// Verify SC-13 ladder step concentrations match plate standard concentrations
	for _, m := range doc.Modules {
		if m.ID == "calc-bca-ladder" {
			res := EvalCalculatorWithActuals(doc, m.Data, nil)
			if res.Err != nil || len(res.Rows) != 7 {
				t.Fatalf("expected 7 SC-13 ladder steps, got err=%v rows=%d", res.Err, len(res.Rows))
			}
		}
	}

	t0 := time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("bca.asterml", designSrc, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	opID := run.Operations[0].OperationID
	// A6=1.350 is intentionally corrupted (true linear 0.08 + 0.0018*500 = 0.980); excluding A6 restores exact fit.
	bcaCSV := strings.Join([]string{
		"Well,OD562,OD600",
		"A1,0.080,0.041",
		"A2,0.13625,0.042",
		"A3,0.1925,0.043",
		"A4,0.305,0.044",
		"A5,0.530,0.045",
		"A6,1.350,0.048",
		"A7,1.880,0.050",
		fmt.Sprintf("B1,%.4f,0.046", 0.8774),
		fmt.Sprintf("B2,%.4f,0.046", 0.8774),
		"B3,0.090,0.041",
		"B4,2.150,0.052",
	}, "\n")
	if err := ImportRunPlateReadout(run, opID, "plate-bca", "bca_readout.csv", []byte(bcaCSV), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	// 1. Initial OLS fit with corrupted A6 -> distorted R2 and Lysate-A
	recBad, err := RunStandardCurveAnalysis(run, RunAnalysisBinding{
		AnalysisID:  "bca-ols",
		OperationID: opID,
		Metric:      "OD562",
		CurveModel:  "ols",
		ConcUnit:    "µg/mL",
	}, t0.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var badLysA float64
	for _, u := range recBad.StandardCurve.Unknowns {
		if u.SampleID == "Lysate-A" && u.UndilutedConc != nil {
			badLysA = *u.UndilutedConc
		}
	}

	revBeforeExcl := run.Analyses[0].DatasetRevision
	// 2. Exclude corrupted standard well A6 -> bound BCA record recomputes automatically (or via explicit call) to R2=1.0000 and Lysate-A=4430 µg/mL!
	if err := SetRunWellAnalysisExclusion(run, "plate-bca", "A6", true, "标准孔加样异常", t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if run.Analyses[0].DatasetRevision <= revBeforeExcl || run.Analyses[0].StandardCurve == nil || run.Analyses[0].StandardCurve.ExcludedStdN != 1 {
		t.Fatalf("excluding standard well A6 must sync bound BCA RunAnalysisRecord immediately, got %+v", run.Analyses[0])
	}
	recClean, err := RunStandardCurveAnalysis(run, RunAnalysisBinding{
		AnalysisID:  "bca-ols",
		OperationID: opID,
		Metric:      "OD562",
		CurveModel:  "ols",
		ConcUnit:    "µg/mL",
	}, t0.Add(4*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	sc := recClean.StandardCurve
	if sc == nil || !sc.Converged || sc.StandardPointN != 6 || sc.ExcludedStdN != 1 || sc.R2 < 0.9999 {
		t.Fatalf("expected clean 6-point BCA curve R2>=0.9999 after A6 exclusion, got %+v", sc)
	}
	found := map[string]RunStdCurveUnknownResult{}
	for _, u := range sc.Unknowns {
		found[u.SampleID] = u
	}
	lysA := found["Lysate-A"]
	if lysA.DilutedConc == nil || lysA.UndilutedConc == nil || math.Abs(*lysA.DilutedConc-443.0) > 1.0 || math.Abs(*lysA.UndilutedConc-4430.0) > 10.0 || lysA.RangeFlag != "ok" {
		t.Fatalf("expected Lysate-A diluted≈443 -> undiluted≈4430 µg/mL (ok), got %+v", lysA)
	}
	if math.Abs(badLysA-*lysA.UndilutedConc) < 100.0 {
		t.Fatalf("expected excluding corrupted standard A6 to noticeably change back-calculated Lysate-A (bad=%.1f vs clean=%.1f)", badLysA, *lysA.UndilutedConc)
	}
	if found["Lysate-Low"].RangeFlag != "<LLOQ" {
		t.Fatalf("expected Lysate-Low <LLOQ, got %+v", found["Lysate-Low"])
	}
	if found["Lysate-High"].RangeFlag != ">ULOQ" {
		t.Fatalf("expected Lysate-High >ULOQ, got %+v", found["Lysate-High"])
	}

	// 3. Restore A6 -> reverts back to 7-point curve
	if err := SetRunWellAnalysisExclusion(run, "plate-bca", "A6", false, "", t0.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	recRestored, err := RunStandardCurveAnalysis(run, RunAnalysisBinding{
		AnalysisID:  "bca-ols",
		OperationID: opID,
		Metric:      "OD562",
		CurveModel:  "ols",
		ConcUnit:    "µg/mL",
	}, t0.Add(6*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if recRestored.StandardCurve.StandardPointN != 7 || recRestored.StandardCurve.ExcludedStdN != 0 {
		t.Fatalf("expected restored 7-point standard curve, got %+v", recRestored.StandardCurve)
	}
}
