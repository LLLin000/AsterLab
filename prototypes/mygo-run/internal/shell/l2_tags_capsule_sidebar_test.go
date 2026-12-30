package shell

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestL2_FS019_SidebarMountsTagsCapsuleWithoutClipping(t *testing.T) {
	sh := &Shell{
		VaultFiles: []vault.FileEntry{
			{RelPath: "Proj/ExpA.md", Title: "ExpA"},
			{RelPath: "Proj/ExpB.md", Title: "ExpB"},
		},
		VaultTagsByPath: map[string][]string{
			"Proj/ExpA.md": {"GelMA", "骨组织/支架"},
			"Proj/ExpB.md": {"GelMA", "细胞培养"},
		},
	}

	const sidebarW float32 = 240
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(style.Width(sidebarW), style.Height(600), style.Background(tok.Surface)).Children(func() {
			sh.renderFileTreePane(tok)
		})
	}, sidebarW, 600)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Collapsed capsule must be mounted when tags exist (zero 4th column).
	if !tt.HasText("标签 4") {
		t.Fatalf("expected collapsed tags capsule '标签 4' in left sidebar, got %q", tt.Texts())
	}
	if tt.HasText("#GelMA") {
		t.Fatalf("expected tag chips hidden while capsule is collapsed")
	}
	capRect, ok := tt.Find("标签 4")
	if !ok {
		t.Fatalf("expected tags capsule button labeled '标签 4' in left sidebar")
	}
	if capRect.X+capRect.W > sidebarW+0.5 {
		t.Fatalf("sidebar-tags-capsule clipped horizontally: rect=%+v sidebarW=%.1f", capRect, sidebarW)
	}

	// Expanding must show wrapped tag chips inside the 240px sidebar without horizontal clipping.
	if err := tt.Click("标签 4"); err != nil {
		t.Fatalf("click tags capsule: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("#GelMA") || !tt.HasText("#骨组织/支架") {
		t.Fatalf("expected expanded tag chips in sidebar drawer, got %q", tt.Texts())
	}
	for _, lbl := range []string{"#GelMA", "#骨组织/支架", "#细胞培养"} {
		rect, ok := tt.Find(lbl)
		if !ok {
			t.Fatalf("expected tag chip %s", lbl)
		}
		if rect.X+rect.W > sidebarW+0.5 {
			t.Fatalf("tag chip %s clipped horizontally: rect=%+v sidebarW=%.1f", lbl, rect, sidebarW)
		}
	}

	// Clicking a tag chip must filter the sidebar tree via TreeFilterQuery.
	if err := tt.Click("#GelMA"); err != nil {
		t.Fatalf("click #GelMA chip: %v", err)
	}
	tt.Frame()
	if sh.TreeFilterQuery != "#GelMA" || sh.TagsCapsule.ActiveTag != "GelMA" {
		t.Fatalf("expected TreeFilterQuery=#GelMA and ActiveTag=GelMA, got query=%q active=%q", sh.TreeFilterQuery, sh.TagsCapsule.ActiveTag)
	}
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("click clear filter button: %v", err)
	}
	tt.Frame()
	if sh.TreeFilterQuery != "" || sh.TagsCapsule.ActiveTag != "" {
		t.Fatalf("expected clear button to reset filter and active tag, got query=%q active=%q", sh.TreeFilterQuery, sh.TagsCapsule.ActiveTag)
	}
}
