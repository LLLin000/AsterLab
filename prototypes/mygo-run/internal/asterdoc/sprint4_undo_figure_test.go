package asterdoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSprint4FigurePasteWritesOnceAndClearsStaleSVG(t *testing.T) {
	baseDir := t.TempDir()
	srcDir := t.TempDir()
	imgBytes := []byte("\x89PNG\r\n\x1a\nfake-raster-payload-42")
	picked := filepath.Join(srcDir, "microscopy.png")
	if err := os.WriteFile(picked, imgBytes, 0o644); err != nil {
		t.Fatalf("write picked png: %v", err)
	}

	importCalls := 0
	var importedBytes []byte
	v := &View{
		BaseDir: baseDir,
		OnImportAssetBytes: func(data []byte, origName string) (string, error) {
			importCalls++
			importedBytes = append([]byte(nil), data...)
			assetsDir := filepath.Join(baseDir, "assets")
			if err := os.MkdirAll(assetsDir, 0o755); err != nil {
				return "", err
			}
			destName := "microscopy_deadbeef.png"
			if err := os.WriteFile(filepath.Join(assetsDir, destName), data, 0o644); err != nil {
				return "", err
			}
			return "./assets/" + destName, nil
		},
	}

	props, ok := v.importFigureFileProps(picked)
	if !ok {
		t.Fatalf("expected importFigureFileProps to succeed")
	}
	if importCalls != 1 {
		t.Fatalf("expected OnImportAssetBytes called once, got %d", importCalls)
	}
	if string(importedBytes) != string(imgBytes) {
		t.Fatalf("imported bytes mismatch")
	}
	if gotSrc := props["src"]; gotSrc != "./assets/microscopy_deadbeef.png" {
		t.Fatalf("unexpected src: %v", gotSrc)
	}
	svgVal, hasSVG := props["svg"]
	if !hasSVG || svgVal != "" {
		t.Fatalf("expected raster paste to explicitly clear svg to \"\", got has=%v val=%q", hasSVG, svgVal)
	}

	// Verify ONLY ONE file exists in <baseDir>/assets (no duplicate copy from portableFigureAssetSrc!).
	entries, err := os.ReadDir(filepath.Join(baseDir, "assets"))
	if err != nil {
		t.Fatalf("readdir assets: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("expected exactly 1 asset file on disk (single write), got %d: %v", len(entries), names)
	}

	// Round-trip into an AsterML figure@1 module that previously had a stale SVG.
	docSrc := "---\ntitle: FigureTest\n---\n\n```asterlab\nkind: figure\nid: fig-1\nschema: 1\ntitle: 显微图\nsvg: \"<svg viewBox=\\\"0 0 100 100\\\"><rect width=\\\"100\\\" height=\\\"100\\\"/></svg>\"\n```\n"
	doc, err := Parse(docSrc)
	if err != nil {
		t.Fatalf("Parse initial doc: %v", err)
	}
	updatedSrc, err := doc.UpdateModule("fig-1", props)
	if err != nil {
		t.Fatalf("UpdateModule fig-1: %v", err)
	}
	reloaded, err := Parse(updatedSrc)
	if err != nil {
		t.Fatalf("Parse reloaded doc: %v", err)
	}
	var fig *Module
	for i := range reloaded.Modules {
		if reloaded.Modules[i].ID == "fig-1" {
			fig = &reloaded.Modules[i]
			break
		}
	}
	if fig == nil {
		t.Fatalf("fig-1 missing after reload")
	}
	if got := textValue(fig.Data, "src"); got != "./assets/microscopy_deadbeef.png" {
		t.Fatalf("reloaded src mismatch: got %q", got)
	}
	if got := textValue(fig.Data, "svg"); got != "" {
		t.Fatalf("reloaded svg must be empty after raster paste, got %q", got)
	}
	if !isPlaceholderSVG(textValue(fig.Data, "svg")) {
		t.Fatalf("expected empty svg to be treated as placeholder")
	}
	if !isPlaceholderSVG("<svg viewBox=\"0 0 100 100\"></svg>") {
		t.Fatalf("expected empty <svg></svg> to be treated as placeholder")
	}
	if isPlaceholderSVG("<svg viewBox=\"0 0 100 100\"><circle cx=\"50\" cy=\"50\" r=\"20\"/></svg>") {
		t.Fatalf("expected non-empty SVG to NOT be treated as placeholder")
	}
}

func TestSprint4FigureSVGImportKeepsSVGAndPortableAvoidsSelfRewrite(t *testing.T) {
	baseDir := t.TempDir()
	assetsDir := filepath.Join(baseDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	existing := filepath.Join(assetsDir, "already_here.png")
	if err := os.WriteFile(existing, []byte("png"), 0o644); err != nil {
		t.Fatalf("write existing: %v", err)
	}
	if got := portableFigureAssetSrc(baseDir, existing); got != "./assets/already_here.png" {
		t.Fatalf("expected ./assets/already_here.png, got %q", got)
	}

	svgPath := filepath.Join(t.TempDir(), "diagram.svg")
	rawSVG := `<svg viewBox="0 0 40 40"><rect width="40" height="40"/></svg>`
	if err := os.WriteFile(svgPath, []byte(rawSVG), 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
	}
	v := &View{BaseDir: baseDir}
	props, ok := v.importFigureFileProps(svgPath)
	if !ok {
		t.Fatalf("expected SVG import to succeed")
	}
	if got := props["svg"]; !strings.Contains(got.(string), "<rect") {
		t.Fatalf("expected SVG source preserved, got %q", got)
	}
}

func TestSprint4AtMentionTriggerProseAndChecklistLines(t *testing.T) {
	cases := []struct {
		text       string
		cursor     int
		wantOK     bool
		wantBraces bool
		wantAt     int
	}{
		{"@", 1, true, false, 0},
		{"@PBS", 4, true, false, 0},
		{"- [ ] @", len("- [ ] @"), true, false, len("- [ ] ")},
		{"- [ ] @PBS", len("- [ ] @PBS"), true, false, len("- [ ] ")},
		{"- [ ]@PBS", len("- [ ]@PBS"), true, false, len("- [ ]")},
		{"- [x] @PBS", len("- [x] @PBS"), true, false, len("- [x] ")},
		{"加入@PBS", len("加入@PBS"), true, false, len("加入")},
		{"清洗。@PBS", len("清洗。@PBS"), true, false, len("清洗。")},
		{"缓冲液+@PBS", len("缓冲液+@PBS"), true, false, len("缓冲液+")},
		{"(@PBS", 5, true, false, 1},
		{"•@PBS", len("•@PBS"), true, false, len("•")},
		{"#@ 主步骤", len("#@ 主步骤"), false, false, 0},
		{"test@example.com", len("test@example.com"), false, false, 0},
		{"user123@lab.org", len("user123@lab.org"), false, false, 0},
	}
	for _, tc := range cases {
		at, braces, ok := findRelationAtTrigger(tc.text, tc.cursor)
		if ok != tc.wantOK || braces != tc.wantBraces || (ok && at != tc.wantAt) {
			t.Errorf("findRelationAtTrigger(%q, %d) = (at=%d, braces=%v, ok=%v), want (at=%d, braces=%v, ok=%v)",
				tc.text, tc.cursor, at, braces, ok, tc.wantAt, tc.wantBraces, tc.wantOK)
		}
	}
}
