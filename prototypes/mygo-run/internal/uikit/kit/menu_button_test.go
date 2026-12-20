package kit

import (
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPopoverMenuButtonRenderAndInvokeLightDark(t *testing.T) {
	for _, dark := range []bool{false, true} {
		chosen := ""

		tt := ui.NewTesterWith(func() {
			c := ui.Current()
			if dark {
				c.SetTheme(theme.DarkTheme())
			} else {
				c.SetTheme(theme.LightTheme())
			}
			tok := theme.GetTokens(c.Theme())
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(float32(tok.Spacing16)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				btn := components.IconButton(lucide.Ellipsis(), "更多操作", components.ButtonGhost)
				PopoverMenuButton(btn, func(m *ui.Menu) {
					m.Item("导出 PDF").OnClick(func() { chosen = "pdf" })
					m.Separator()
					m.Submenu("更多格式", func(sub *ui.Menu) {
						sub.Item("导出 CSV").OnClick(func() { chosen = "csv" })
					})
					m.Item("删除").Danger().OnClick(func() { chosen = "delete" })
				})
			})
		}, 480, 320, ui.TesterOptions{Dark: dark})

		tt.Frame()
		if tt.HasText("导出 PDF") {
			t.Fatalf("dark=%t menu should start closed", dark)
		}

		// Click trigger to open popup menu.
		if err := tt.Click("更多操作"); err != nil {
			t.Fatalf("dark=%t click menu trigger: %v", dark, err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if !tt.HasText("导出 PDF") || !tt.HasText("更多格式") {
			t.Fatalf("dark=%t expected menu items after click, texts=%v", dark, tt.Texts())
		}

		// Click menu item and confirm callback runs and menu closes.
		if err := tt.Click("导出 PDF"); err != nil {
			t.Fatalf("dark=%t click menu item: %v", dark, err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if chosen != "pdf" {
			t.Fatalf("dark=%t chosen = %q, want %q", dark, chosen, "pdf")
		}
		if tt.HasText("导出 PDF") {
			t.Fatalf("dark=%t menu should dismiss after item click", dark)
		}

		// Re-open after theme flip and invoke submenu item cleanly.
		tt.SetDark(!dark)
		tt.Frame()
		if err := tt.Click("更多操作"); err != nil {
			t.Fatalf("dark=%t reopen menu after theme flip: %v", dark, err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if err := tt.Hover("更多格式"); err != nil {
			t.Fatalf("dark=%t hover submenu: %v", dark, err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if err := tt.Click("导出 CSV"); err != nil {
			t.Fatalf("dark=%t click submenu item: %v", dark, err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		if chosen != "csv" {
			t.Fatalf("dark=%t chosen after submenu click = %q, want %q", dark, chosen, "csv")
		}
		if tt.Image() == nil {
			t.Fatalf("dark=%t nil image after render", dark)
		}
	}
}

func TestPopoverMenuButtonNilAndInvalidGuards(t *testing.T) {
	var zero ui.Element
	if got := PopoverMenuButton(zero, func(m *ui.Menu) {}); got.Valid() {
		t.Fatal("expected invalid trigger to remain invalid")
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		btn := components.Button("noop", components.ButtonGhost)
		PopoverMenuButton(btn, nil)
	}, 240, 120)
	tt.Frame()
	if !tt.HasText("noop") {
		t.Fatalf("expected button with nil builder to render cleanly, texts=%v", tt.Texts())
	}
}
