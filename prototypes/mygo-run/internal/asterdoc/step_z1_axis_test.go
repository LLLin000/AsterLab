package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestZ1StepHeaderTypographyAndDepths(t *testing.T) {
	tok := theme.LightTokens()
	src := strings.Join([]string{
		"#@ 1. 主步骤",
		"##@ 子步骤",
		"###@ 孙步骤",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	_, repls, _ := ComputeLivePreviewDecorations(src, -1, false, nil, tok, doc, 0, false, nil, nil)
	got := map[string]bool{}
	for _, r := range repls {
		if strings.Contains(r.Label, "STEP") {
			t.Fatalf("unexpected STEP prefix in Z1 replacement: %+v", r)
		}
		got[r.Label] = true
	}
	for _, want := range []string{"1.", "1.1", "1.1.1"} {
		if !got[want] {
			t.Fatalf("missing Z1 marker %q in replacements: %+v", want, repls)
		}
	}
}

func TestZ1StepHeaderPillsHiddenByDefaultAndShownWhenScheduledOrHovered(t *testing.T) {
	src := strings.Join([]string{
		"#@ 1. 默认步骤",
		"",
		"正文内容。",
		"",
		"#@ 2. 跨天步骤 {day_offset=1 at=09:00}",
		"",
		"第二天执行。",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) < 2 {
		t.Fatalf("expected 2 root steps, got %d", len(tree.Roots))
	}
	if got := FormatStepDayBadge(tree.Roots[0]); got != "D0" {
		t.Fatalf("FormatStepDayBadge(default) = %q, want D0", got)
	}
	if got := FormatStepDayBadge(tree.Roots[1]); got != "D1 · 09:00" {
		t.Fatalf("FormatStepDayBadge(scheduled) = %q, want D1 · 09:00", got)
	}

	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 720)
	tt.Frame()

	// Default D0 step should hide D0 / D+ / timer when not hovered.
	if tt.HasText("D0") || tt.HasText("D+") {
		t.Fatalf("expected unhovered default D0 step to hide D0/D+, texts=%v", tt.Texts())
	}
	// Scheduled step should always show its compact D1 · 09:00 badge.
	if !tt.HasText("D1 · 09:00") {
		t.Fatalf("expected scheduled step to display D1 · 09:00, texts=%v", tt.Texts())
	}
	// Hovering the default step reveals the D+ ghost control.
	v.hoveredStepID = tree.Roots[0].ID
	v.invalidate()
	tt.Frame()
	if !tt.HasText("D+") {
		t.Fatalf("expected hovered default step to show D+ ghost control, texts=%v", tt.Texts())
	}
}
