package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestL2_Plate96And384RenderVisuallyLFAndCRLF(t *testing.T) {
	baseStandalone := `---
title: 384孔板与冻存核验
stage: planned
---

` + "```asterlab" + `
kind: plate
id: plate-384
schema: 1
title: 384 孔活死染色筛板
format: 384
topology: plate
groups:
  g-ctrl: [B2, B3, B4, B5]
  g-treat: [C2, C3, C4, C5]
roles:
  A1: blank
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-96
schema: 1
title: 96 孔验证板
format: 96
topology: plate
groups:
  g-ctrl: [A1, A2, A3]
  g-treat: [B1, B2, B3]
roles:
  A4: blank
` + "```" + `
`
	basePaired := `---
title: 配对孔板核验
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: gt-main
schema: 1
title: 实验分组
rows:
  - {id: g-ctrl, name: 对照组, role: control}
  - {id: g-treat, name: 给药组, role: treatment}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-384
schema: 1
title: 384 孔活死染色筛板
format: 384
topology: plate
groups:
  g-ctrl: [B2, B3, B4, B5]
  g-treat: [C2, C3, C4, C5]
roles:
  A1: blank
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-96
schema: 1
title: 96 孔验证板
format: 96
topology: plate
groups:
  g-ctrl: [A1, A2, A3]
  g-treat: [B1, B2, B3]
roles:
  A4: blank
` + "```" + `
`

	cases := []struct {
		name           string
		src            string
		expectBlockErr bool
	}{
		{name: "standalone-lf", src: baseStandalone, expectBlockErr: false},
		{name: "standalone-crlf", src: strings.ReplaceAll(baseStandalone, "\n", "\r\n"), expectBlockErr: false},
		{name: "paired-lf", src: basePaired, expectBlockErr: false},
		{name: "paired-crlf", src: strings.ReplaceAll(basePaired, "\n", "\r\n"), expectBlockErr: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, blkErrs := ParseResilient(tc.src)
			if doc == nil {
				t.Fatalf("ParseResilient returned nil doc")
			}
			if got := hasBlockLevelParseError(blkErrs); got != tc.expectBlockErr {
				t.Fatalf("hasBlockLevelParseError=%v want=%v (errs=%+v)", got, tc.expectBlockErr, blkErrs)
			}

			v := &View{
				Doc:         doc,
				Registry:    BuiltinRegistry(),
				Mode:        ModeDesign,
				UnifiedLive: true,
				Allowed:     map[string]bool{PermDocumentEdit: true},
				OnChange:    func(string) {},
			}
			tt := ui.NewTester(func() { v.Render() }, 1280, 900)
			defer tt.Close()
			tt.Frame()
			tt.Frame()

			entry := v.liveEditors["prose-flow:root:1"]
			if entry == nil || entry.state == nil {
				t.Fatalf("expected unified live editor prose-flow:root:1")
			}
			mods := scanInlineAsterlabModules(entry.state.Buffer.String(), v.Doc, entry.docOffset)
			wantMinMods := 2
			if len(mods) < wantMinMods {
				t.Fatalf("expected at least %d inline asterlab modules, got %d (docOffset=%d)", wantMinMods, len(mods), entry.docOffset)
			}
			if !tt.HasText("384 孔活死染色筛板") {
				t.Fatalf("expected 384-well plate card title to render visually")
			}
			if !tt.HasText("96 孔验证板") {
				t.Fatalf("expected 96-well plate card title to render visually")
			}
			if tt.HasText("kind: plate") {
				t.Fatalf("expected raw fenced YAML 'kind: plate' to be collapsed into visual card")
			}
			if tt.HasText("待语法闭合") {
				t.Fatalf("expected zero '待语法闭合' pill for valid plate blocks")
			}
		})
	}
}
