package labio

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestKRTClassifyFiveCategories(t *testing.T) {
	cases := []struct {
		name       string
		rawCat     string
		rrid       string
		sourceHint string
		want       KRTCategory
	}{
		{name: "Anti-CD31 Rabbit mAb", rrid: "RRID:AB_2315049", want: KRTAntibodies},
		{name: "GAPDH 一抗", want: KRTAntibodies},
		{name: "Goat anti-Rabbit IgG HRP", want: KRTAntibodies},
		{name: "DMSO", rawCat: "solvent", want: KRTChemicals},
		{name: "VEGF-A recombinant protein", want: KRTChemicals},
		{name: "CCK-8 Cell Counting Kit", want: KRTAssays},
		{name: "SYBR Green Mix (2×)", want: KRTAssays},
		{name: "Human IL-6 ELISA 试剂盒", want: KRTAssays},
		{name: "HUVEC", rrid: "RRID:CVCL_2959", want: KRTModels},
		{name: "HeLa 细胞株", want: KRTModels},
		{name: "GraphPad Prism 10", rrid: "RRID:SCR_002798", want: KRTSoftware},
		{name: "QuantStudio 5", sourceHint: "instrument", want: KRTSoftware},
	}
	for _, tc := range cases {
		got := ClassifyKRTCategory(tc.name, tc.rawCat, tc.rrid, tc.sourceHint)
		if got != tc.want {
			t.Errorf("ClassifyKRTCategory(%q, %q, %q, %q) = %q, want %q",
				tc.name, tc.rawCat, tc.rrid, tc.sourceHint, got, tc.want)
		}
	}
}

func TestKRTExtractDedupLotMergeAndARRIVE(t *testing.T) {
	doc1 := KRTDocInput{
		Name:    "Exp1_WB.asterml",
		RelPath: "wb/Exp1_WB.asterml",
		Source: `---
title: Exp1 WB
software: GraphPad Prism 10
---
引用抗体 @pantry.PN-0001 与小鼠笼卡 @cage.SPF-M101。
使用 ImageJ 定量条带灰度。

` + "```asterlab" + `
kind: material
id: mat-ab1
name: Anti-CD31 Rabbit mAb
vendor: Abcam
catalog_no: ab28364
rrid: RRID:AB_726362
lot_no: "2401"
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-1
title: SYBR 配液
components:
  - name: SYBR Green Mix (2×)
    stock_percent: 100
    target_percent: 50
` + "```" + `
`,
	}

	doc2 := KRTDocInput{
		Name:    "Exp2_IHC.asterml",
		RelPath: "ihc/Exp2_IHC.asterml",
		Source: `引用小鼠 @cage.SPF-M102。

` + "```asterlab" + `
kind: material
id: mat-ab2
name: Anti-CD31 Antibody
catalog_no: ab28364
lot_no: "2604"
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-1
title: 共聚焦显微成像
instrument: Zeiss LSM 980
` + "```" + `

` + "```asterlab" + `
kind: material
id: mat-chem
name: DMSO
` + "```" + `
`,
	}

	pantry := []KRTPantrySnapshot{
		{
			ID:          "p-1",
			LabelCode:   "PN-0001",
			Name:        "Goat anti-Rabbit IgG HRP",
			Vendor:      "CST",
			CatalogNo:   "#7074",
			RRID:        "RRID:AB_2099233",
			LotNo:       "L101",
			StorageTemp: "-20°C",
		},
		{
			ID:        "p-unused",
			LabelCode: "PN-9999",
			Name:      "Unused Buffer",
			Vendor:    "Sigma",
			CatalogNo: "S9999",
		},
	}

	cages := []KRTCageSnapshot{
		{
			Code:           "SPF-M101",
			Species:        "mouse",
			Strain:         "C57BL/6J",
			Genotype:       "WT",
			MaleCount:      6,
			FemaleCount:    6,
			AgeWeeks:       "8",
			Vendor:         "维通利华",
			CatalogNo:      "SCXK(京)2021-0006",
			EthicsApproval: "IACUC-2026-014",
			RemovedCount:   1,
			RemovalReasons: "死亡",
		},
		{
			Code:           "SPF-M102",
			Species:        "mouse",
			Strain:         "C57BL/6J",
			Genotype:       "WT",
			MaleCount:      6,
			FemaleCount:    6,
			AgeWeeks:       "8",
			Vendor:         "维通利华",
			CatalogNo:      "SCXK(京)2021-0006",
			EthicsApproval: "IACUC-2026-014",
			RemovedCount:   1,
			RemovalReasons: "离群剔除",
		},
		{
			Code:    "UNREF-99",
			Species: "rat",
			Strain:  "SD",
			Count:   4,
		},
	}

	res := ExtractKRT(KRTExtractInput{
		Docs:   []KRTDocInput{doc1, doc2},
		Pantry: pantry,
		Cages:  cages,
	})

	if res.DocCount != 2 {
		t.Fatalf("DocCount = %d, want 2", res.DocCount)
	}

	findByName := func(sub string) *KRTRow {
		for i := range res.Rows {
			if strings.Contains(res.Rows[i].Name, sub) {
				return &res.Rows[i]
			}
		}
		return nil
	}

	// 1. Unused pantry item & unreferenced cage must not leak in.
	if findByName("Unused Buffer") != nil {
		t.Fatalf("unused pantry item should not be extracted when docs are provided")
	}
	if findByName("SD") != nil {
		t.Fatalf("unreferenced cage should not be extracted when docs reference cages")
	}

	// 2. Anti-CD31 deduplicated across 2 docs with merged lots.
	cd31 := findByName("Anti-CD31")
	if cd31 == nil {
		t.Fatalf("expected Anti-CD31 row, got %+v", res.Rows)
	}
	if cd31.Category != KRTAntibodies {
		t.Fatalf("Anti-CD31 category = %q, want Antibodies", cd31.Category)
	}
	if cd31.LotNo != "Lot#2401, #2604" {
		t.Fatalf("Anti-CD31 LotNo = %q, want %q", cd31.LotNo, "Lot#2401, #2604")
	}
	if len(cd31.SourceDocs) != 2 {
		t.Fatalf("Anti-CD31 SourceDocs = %v, want 2 docs", cd31.SourceDocs)
	}

	// 3. Pantry ref resolved with PantryID preserved.
	secAb := findByName("Goat anti-Rabbit IgG HRP")
	if secAb == nil || secAb.PantryID != "p-1" || secAb.Vendor != "CST" || secAb.RRID != "RRID:AB_2099233" {
		t.Fatalf("pantry-linked secondary antibody mismatch: %+v", secAb)
	}

	// 4. Animal strain aggregated with n=24, sex, ethics, ARRIVE 2.0 removals.
	mouse := findByName("C57BL/6J")
	if mouse == nil {
		t.Fatalf("expected aggregated C57BL/6J row")
	}
	if mouse.Category != KRTModels {
		t.Fatalf("mouse category = %q, want Experimental Models", mouse.Category)
	}
	for _, want := range []string{"n=24", "雄12/雌12", "8 周", "IACUC-2026-014", "ARRIVE 2.0 减员: 2", "死亡", "离群剔除"} {
		if !strings.Contains(mouse.Notes, want) {
			t.Fatalf("mouse Notes %q missing %q", mouse.Notes, want)
		}
	}

	// 5. Missing fields never fabricated.
	dmso := findByName("DMSO")
	if dmso == nil {
		t.Fatalf("expected DMSO row")
	}
	if dmso.Vendor != "" || dmso.CatalogNo != "" || len(dmso.Missing) != 2 {
		t.Fatalf("DMSO should preserve empty fields and report 2 missing, got %+v", dmso)
	}
	sybr := findByName("SYBR Green Mix")
	if sybr == nil || sybr.Category != KRTAssays {
		t.Fatalf("expected SYBR Green Mix as Commercial Assays, got %+v", sybr)
	}

	// 6. Instruments / software captured.
	if findByName("GraphPad Prism 10") == nil || findByName("Zeiss LSM 980") == nil || findByName("ImageJ") == nil {
		t.Fatalf("expected software & instrument rows, got %+v", res.Rows)
	}

	// 7. MissingCount equals sum of row Missing slices.
	sumMissing := 0
	for _, r := range res.Rows {
		sumMissing += len(r.Missing)
	}
	if res.MissingCount != sumMissing || res.MissingCount == 0 {
		t.Fatalf("MissingCount = %d, sumMissing = %d", res.MissingCount, sumMissing)
	}
}

func TestKRTRenderMarkdownCSVAndDOCX(t *testing.T) {
	rows := []KRTRow{
		{
			Category:   KRTAntibodies,
			Name:       "Anti-CD31 Rabbit mAb",
			Vendor:     "Abcam",
			CatalogNo:  "ab28364",
			RRID:       "RRID:AB_726362",
			LotNo:      "Lot#2401, #2604",
			Notes:      "1:1000 WB",
			SourceDocs: []string{"Exp1.asterml", "Exp2.asterml"},
		},
		{
			Category: KRTChemicals,
			Name:     "DMSO",
		},
		{
			Category: KRTModels,
			Name:     "C57BL/6J 小鼠 (WT)",
			Vendor:   "维通利华",
			Notes:    "n=24; 伦理: IACUC-2026-014",
		},
	}
	ComputeKRTMissing(rows)

	// Markdown
	md := RenderKRTMarkdown(rows)
	for _, want := range []string{
		"# Key Resources Table",
		"## Antibodies",
		"## Chemicals & Reagents",
		"## Experimental Models",
		"Anti-CD31 Rabbit mAb",
		"ab28364 / RRID:AB_726362",
		"Lot#2401, #2604",
		"[待补]",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("Markdown missing %q:\n%s", want, md)
		}
	}

	// CSV with UTF-8 BOM
	csvBytes := RenderKRTCSV(rows)
	if !bytes.HasPrefix(csvBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("CSV missing UTF-8 BOM prefix")
	}
	cr := csv.NewReader(bytes.NewReader(csvBytes[3:]))
	recs, err := cr.ReadAll()
	if err != nil {
		t.Fatalf("CSV parse error: %v", err)
	}
	if len(recs) != 4 {
		t.Fatalf("CSV rows = %d, want 4 (header + 3 rows)", len(recs))
	}
	if recs[2][1] != "DMSO" || recs[2][8] != "vendor; catalogNo/rrid" {
		t.Fatalf("unexpected DMSO CSV row: %v", recs[2])
	}

	// DOCX zip & valid XML verification + three-line table borders
	docxBytes, err := RenderKRTWordDOCX("论文材料表", rows)
	if err != nil {
		t.Fatalf("RenderKRTWordDOCX error: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("invalid DOCX zip: %v", err)
	}
	required := map[string]bool{
		"[Content_Types].xml":         false,
		"_rels/.rels":                 false,
		"word/_rels/document.xml.rels": false,
		"word/styles.xml":             false,
		"word/document.xml":           false,
	}
	var docXML string
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		dec := xml.NewDecoder(bytes.NewReader(raw))
		for {
			_, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("invalid XML in %s: %v", f.Name, err)
			}
		}
		if _, ok := required[f.Name]; ok {
			required[f.Name] = true
		}
		if f.Name == "word/document.xml" {
			docXML = string(raw)
		}
	}
	for name, seen := range required {
		if !seen {
			t.Fatalf("DOCX missing required entry %s", name)
		}
	}
	for _, want := range []string{
		`w:tblHeader`,
		`w:orient="landscape"`,
		`w:sz="12"`,
		`w:insideV w:val="none"`,
		"Anti-CD31 Rabbit mAb",
		"C57BL/6J 小鼠 (WT)",
		"[待补]",
	} {
		if !strings.Contains(docXML, want) {
			t.Fatalf("word/document.xml missing %q", want)
		}
	}
}
