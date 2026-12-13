package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterNous/pkg/control"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/agent"
	"github.com/egoist/mygo/ui"
)

// seedNousDemoTranscript mirrors AsterNous/ui/cmd demo seeding (upstream has
// no exported SeedDemoTranscript helper).
func seedNousDemoTranscript(store *nousui.ChatStore) {
	asst := store.BeginUserTurn("Design 4-group IF staining (3 replicates/group, 100 uL/well, 20% overage) and update replicates to 4.", "demo-1")
	store.ApplyEvent(control.HarnessEvent{
		Kind:   control.EventThinkingDelta,
		TurnID: "demo-1",
		Text:   "Inspect active AsterML document first, then run quantity-aware calc and propose an atomic edit.",
	})
	store.ApplyEvent(control.HarnessEvent{Kind: control.EventToolStarted, TurnID: "demo-1", ToolName: "read"})
	store.ApplyEvent(control.HarnessEvent{Kind: control.EventToolResult, TurnID: "demo-1", ToolName: "read"})
	store.ApplyEvent(control.HarnessEvent{Kind: control.EventToolStarted, TurnID: "demo-1", ToolName: "calc"})
	store.ApplyEvent(control.HarnessEvent{Kind: control.EventToolResult, TurnID: "demo-1", ToolName: "calc"})
	store.ApplyEvent(control.HarnessEvent{
		Kind:   control.EventTextDelta,
		TurnID: "demo-1",
		Text: "### Reagent Prep Summary\n\n" +
			"- **Groups**: 4 groups × 4 replicates = **16 wells**\n" +
			"- **Net volume**: `16 × 100 uL = 1.60 mL`\n" +
			"- **With 20% overage**: $$V_{prep} = 1.60\\text{ mL} \\times 1.2 = 1.92\\text{ mL}$$\n\n" +
			"Please review and approve the proposed document update below.",
	})
	asst.Citations.Set([]agent.CitationItem{
		{ID: "c1", Label: "asterml://current/objects", URI: "asterml://current/objects"},
		{ID: "c2", Label: "skill://experimental-design", URI: "skill://experimental-design"},
	})
	store.ApplyEvent(control.HarnessEvent{
		Kind:        control.EventApprovalRequired,
		TurnID:      "demo-1",
		InterruptID: "demo-int-1",
		DiffPreview: "--- exp-if.asterml\n+++ exp-if.asterml\n@@ -12,1 +12,1 @@\n-replicates: 3\n+replicates: 4\n",
	})
	store.Usage.Set(agent.UsageSnapshot{
		InputTokens:  1840,
		CachedTokens: 1420,
		OutputTokens: 195,
		ToolSteps:    2,
		MaxToolSteps: 24,
	})
	store.Trace.Set(nousui.TraceSnapshot{
		TotalTurns:   1,
		ToolCalls:    2,
		ToolErrors:   0,
		CacheHitRate: 0.772,
	})
}

func exportPNG(t *testing.T, outDir, name string, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	tt.Frame()
	f, err := os.Create(filepath.Join(outDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExportAsterLabNousScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_NOUS_EXPORT_SHOTS")
	if outDir == "" {
		t.Skip("ASTERLAB_NOUS_EXPORT_SHOTS not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	drawerShell := &Shell{
		RightOpen:   true,
		RightTab:    3,
		Tabs:        []WorkspaceTab{{ID: "file-1", Kind: TabFile, Title: "IF 实验", FilePath: "exp.asterml"}},
		ActiveTabID: "file-1",
	}
	seedNousDemoTranscript(drawerShell.ensureNousStore())
	// page() alone does not mount the desktop right drawer; RenderSplitView does.
	tt1 := ui.NewTesterWith(drawerShell.RenderSplitView, 1280, 800, ui.TesterOptions{Dark: false})
	exportPNG(t, outDir, "asterlab_desktop_nous_drawer_light.png", tt1)

	settingsShell := &Shell{
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "asternous"},
	}
	tt2 := ui.NewTesterWith(settingsShell.page, 1280, 800, ui.TesterOptions{Dark: false})
	exportPNG(t, outDir, "asterlab_desktop_nous_settings_light.png", tt2)
}
