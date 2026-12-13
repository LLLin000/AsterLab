package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestExportAsterLabNousScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_NOUS_EXPORT_SHOTS")
	if outDir == "" {
		t.Skip("ASTERLAB_NOUS_EXPORT_SHOTS not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	shots := []struct {
		name     string
		right    bool
		rightTab int
		dark     bool
	}{
		{"asterlab_v4_rail_collapsed_light.png", false, 0, false},
		{"asterlab_v4_rail_outline_light.png", true, 0, false},
		{"asterlab_v4_rail_nous_docked_light.png", true, 3, false},
		{"asterlab_v4_rail_collapsed_dark.png", false, 0, true},
	}

	for _, tc := range shots {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s := &Shell{
				VaultPathInput: t.TempDir(),
				Page:           Design,
				RightOpen:      tc.right,
				RightTab:       tc.rightTab,
				nousStaticOrb:  true,
				Tabs: []WorkspaceTab{{
					ID: "tab-if", Title: "IF 实验", Kind: TabFile, Mode: ModeEdit,
					FilePath: "exp-if.asterml",
				}},
				ActiveTabID: "tab-if",
			}
			nousui.SeedDemoTranscript(s.ensureNousStore())
			s.ensureNousOpen().Set(false)

			tt := ui.NewTesterWith(func() {
				s.RenderSplitView()
			}, 1280, 800, ui.TesterOptions{Dark: tc.dark})
			if tc.dark {
				theme.SetActiveLook(theme.PresetObsidian, false)
			} else {
				theme.SetActiveLook(theme.PresetPaper, false)
			}
			tt.Advance(300 * time.Millisecond)

			img := tt.Image()
			if img == nil {
				t.Fatalf("nil image for %s", tc.name)
			}
			dest := filepath.Join(outDir, tc.name)
			f, err := os.Create(dest)
			if err != nil {
				t.Fatalf("create %s: %v", dest, err)
			}
			if err := png.Encode(f, img); err != nil {
				_ = f.Close()
				t.Fatalf("encode %s: %v", dest, err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close %s: %v", dest, err)
			}
		})
	}
}
