package labio_test

import (
	"testing"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
)

func TestImportSOPMarkdownProducesValidAsterML(t *testing.T) {
	mdSOP := `# HUVEC Cell Viability Assay SOP

## 1. Cell Seeding
Seed cells at 5000 cells/well in 100 uL medium.
Incubate at 37 °C for 24 h to allow attachment.
- [ ] Confirm cell confluency reaches 80% before treatment

## 2. Drug Treatment
Prepare working stock at 10 uM in DMSO.
Centrifuge stock tube at 12000 rpm for 30 s.
- [ ] Verify no precipitate is visible
`

	res, err := labio.ImportSOP([]byte(mdSOP), "huvec_sop.md")
	if err != nil {
		t.Fatalf("ImportSOP markdown failed: %v", err)
	}
	if res.SourceFormat != "md" || res.StepsCount != 2 {
		t.Fatalf("unexpected SOP result metadata: %+v", res)
	}
	if res.TimersCount < 2 || res.ParamsCount < 4 || res.ChecksCount != 2 {
		t.Fatalf("expected timers>=2 params>=4 checks=2, got %+v\nAsterML:\n%s", res, res.AsterML)
	}

	doc, err := asterdoc.Parse(res.AsterML)
	if err != nil {
		t.Fatalf("generated AsterML failed asterdoc.Parse: %v\n%s", err, res.AsterML)
	}
	if len(doc.Modules) < 3 {
		t.Fatalf("expected experiment + 2 steps, got %d modules", len(doc.Modules))
	}
}

func TestImportSOPPlainTextNumberedSteps(t *testing.T) {
	txtSOP := `Western Blot Blocking & Wash SOP

1. Block membrane with 5% w/v non-fat milk for 60 min at 25 °C.
2. Wash membrane three times with TBST for 10 min each.
3. Verify uniform membrane wetting before adding primary antibody (1 ug/mL).
`
	res, err := labio.ImportSOP([]byte(txtSOP), "wb_sop.txt", labio.SOPImportOptions{Title: "WB Blocking SOP"})
	if err != nil {
		t.Fatalf("ImportSOP txt failed: %v", err)
	}
	if res.SourceFormat != "txt" || res.Title != "WB Blocking SOP" || res.StepsCount != 3 {
		t.Fatalf("unexpected txt SOP result: %+v", res)
	}
	if res.TimersCount < 2 || res.ParamsCount < 2 || res.ChecksCount < 1 {
		t.Fatalf("expected timers>=2 params>=2 checks>=1, got %+v", res)
	}
	if _, err := asterdoc.Parse(res.AsterML); err != nil {
		t.Fatalf("txt SOP generated invalid AsterML: %v\n%s", err, res.AsterML)
	}
}

func TestImportSOPDocxProducesValidAsterML(t *testing.T) {
	docxBytes, err := labio.ExportDocx(labio.DocxDocument{
		Title: "RNA Extraction SOP",
		Sections: []labio.DocxSection{
			{
				Heading: "1. Lysis and Homogenization",
				Level:   1,
				Paragraphs: []labio.DocxPara{
					{Text: "Add 500 uL TRIzol reagent and incubate for 5 min at 25 °C."},
				},
				Tables: []labio.DocxTable{
					{
						Headers: []string{"Parameter", "Value", "Unit"},
						Rows: [][]string{
							{"Centrifuge RCF", "12000", "xg"},
							{"Spin Temperature", "4", "Cel"},
						},
					},
				},
				Bullets: []string{
					"[ ] Confirm complete phase separation before aspirating aqueous layer",
				},
			},
			{
				Heading: "2. Elution",
				Level:   1,
				Paragraphs: []labio.DocxPara{
					{Text: "Elute RNA in 30 uL RNase-free water and incubate 2 min."},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("ExportDocx fixture failed: %v", err)
	}

	res, err := labio.ImportSOP(docxBytes, "rna_extraction.docx")
	if err != nil {
		t.Fatalf("ImportSOP docx failed: %v", err)
	}
	if res.SourceFormat != "docx" || res.Title != "RNA Extraction SOP" || res.StepsCount != 2 {
		t.Fatalf("unexpected docx SOP result: %+v", res)
	}
	if res.TimersCount < 2 || res.ParamsCount < 4 || res.ChecksCount < 1 {
		t.Fatalf("expected timers>=2 params>=4 checks>=1, got %+v\n%s", res, res.AsterML)
	}
	if _, err := asterdoc.Parse(res.AsterML); err != nil {
		t.Fatalf("docx SOP generated invalid AsterML: %v\n%s", err, res.AsterML)
	}
}
