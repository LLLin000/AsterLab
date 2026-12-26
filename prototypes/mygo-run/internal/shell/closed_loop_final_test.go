package shell

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
)

func writeTinyPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func TestClosedLoop_ShellMediaLightboxAndCheckedInsertAndTabSync(t *testing.T) {
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "exp1.asterml")
	if err := os.WriteFile(docPath, []byte("---\nasterml: \"2.1\"\ntitle: \"Exp 1\"\n---\n\n# Exp 1\n"), 0o644); err != nil {
		t.Fatalf("write exp1: %v", err)
	}
	pngPath := filepath.Join(vaultDir, "exports", "curve.png")
	writeTinyPNG(t, pngPath)

	s := &Shell{VaultPathInput: vaultDir}
	s.EnsureTabs()
	s.OpenFileInPane(s.ActivePaneID, "exp1.asterml", "Exp 1", ModeEdit, false)
	ctrl := s.ensureNous()
	cb := s.nousChatCallbacks(ctrl)

	// 1. OnOpenMediaArtifact opens image in native DarkroomLightbox, NEVER as a TabFile.
	if cb.OnOpenMediaArtifact == nil {
		t.Fatal("expected OnOpenMediaArtifact wired on nousChatCallbacks")
	}
	cb.OnOpenMediaArtifact(pngPath)
	if !s.IsNousMediaLightboxOpen() || s.NousMediaLightboxPath() != pngPath {
		t.Fatalf("expected native media lightbox open for %q, open=%v path=%q", pngPath, s.IsNousMediaLightboxOpen(), s.NousMediaLightboxPath())
	}
	for _, tab := range s.ActivePane().Tabs {
		if tab.FilePath == pngPath || filepath.Ext(tab.FilePath) == ".png" {
			t.Fatalf("media PNG must NEVER be opened as a file tab: %+v", tab)
		}
	}

	// 2. Design ↔ Run mode switch immediately syncs store.ModeLab via notifyTabChange -> SyncNousContext.
	if ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected ModeLab=false in Design mode")
	}
	s.SetActiveTabMode(ModeLab)
	if !ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected ModeLab=true immediately after SetActiveTabMode(ModeLab)")
	}

	// 3. OnInsertAsterMLChecked returns false when blocked by ModeLab, and true in Design mode!
	if cb.OnInsertAsterMLChecked == nil {
		t.Fatal("expected OnInsertAsterMLChecked wired on nousChatCallbacks")
	}
	if ok := cb.OnInsertAsterMLChecked("```asterlab\nkind: note\n```"); ok {
		t.Fatal("expected OnInsertAsterMLChecked to return false in ModeLab")
	}
	s.SetActiveTabMode(ModeEdit)
	if ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected ModeLab=false immediately after switching back to ModeEdit")
	}
	if ok := cb.OnInsertAsterMLChecked("```asterlab\nkind: note\nid: n-1\ntitle: \"测试\"\n```"); !ok {
		t.Fatal("expected OnInsertAsterMLChecked to return true in Design mode")
	}
}

func TestClosedLoop_BenchTimerSegmentedStepsRenderAndAdvance(t *testing.T) {
	vaultDir := t.TempDir()
	s := &Shell{VaultPathInput: vaultDir}
	s.ensureRightDrawerDefaults()
	s.BenchTimer.Title = "WB 封闭与一抗"
	s.BenchTimer.Steps = []BenchTimerStep{
		{Title: "加封闭液", DurationSec: 300, Mode: "hands_on"},
		{Title: "室温封闭", DurationSec: 3600, Mode: "incubation", Temp: "RT"},
		{Title: "洗膜", DurationSec: 600, Mode: "hands_on"},
	}
	s.SelectBenchTimerStep(0)

	if s.BenchTimer.ActiveStepIdx != 0 || s.BenchTimer.TotalSec != 300 || s.BenchTimer.RemainingSec != 300 {
		t.Fatalf("unexpected step 0 timer state: %+v", s.BenchTimer)
	}

	// Render the right drawer BenchTimer and verify segmented pills & hands_on/incubation badges exist.
	tt := ui.NewTester(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		s.renderDrawerBenchTimer(tok)
	}, 360, 640)
	defer tt.Close()

	texts := tt.Texts()
	hasHandsOn, hasIncubation, hasTitle := false, false, false
	for _, txt := range texts {
		if txt == "操作" {
			hasHandsOn = true
		}
		if txt == "孵育·RT" {
			hasIncubation = true
		}
		if txt == "WB 封闭与一抗" {
			hasTitle = true
		}
	}
	if !hasHandsOn || !hasIncubation || !hasTitle {
		t.Fatalf("expected segmented BenchTimer steps with 操作 / 孵育·RT / plan title, got texts=%v", texts)
	}

	// Advancing moves to step 1 (3600s incubation) without blending durations.
	if !s.AdvanceBenchTimerStep() {
		t.Fatal("expected AdvanceBenchTimerStep to advance from 0 -> 1")
	}
	if s.BenchTimer.ActiveStepIdx != 1 || s.BenchTimer.TotalSec != 3600 || s.BenchTimer.RemainingSec != 3600 || s.BenchTimer.Running {
		t.Fatalf("unexpected step 1 state after advance: %+v", s.BenchTimer)
	}
	if !s.AdvanceBenchTimerStep() {
		t.Fatal("expected AdvanceBenchTimerStep to advance from 1 -> 2")
	}
	if s.BenchTimer.ActiveStepIdx != 2 || s.BenchTimer.TotalSec != 600 {
		t.Fatalf("unexpected step 2 state: %+v", s.BenchTimer)
	}
	if s.AdvanceBenchTimerStep() {
		t.Fatal("expected final AdvanceBenchTimerStep to return false (all segments finished)")
	}
}

func TestClosedLoop_NousStoreVaultRootSyncBeforeControllerAndOnUpdate(t *testing.T) {
	vaultA := t.TempDir()
	vaultB := t.TempDir()

	s := &Shell{VaultPathInput: "  " + vaultA + "  "}
	store := s.ensureNousStoreRef()
	if s.nousCtrl != nil {
		t.Fatal("expected ensureNousStoreRef not to initialize LiveController")
	}
	if store.VaultRoot != vaultA {
		t.Fatalf("expected store.VaultRoot=%q before LiveController creation, got %q", vaultA, store.VaultRoot)
	}

	// Updating VaultPathInput and calling SyncNousContext must refresh VaultRoot even before controller init.
	s.VaultPathInput = " " + vaultB + " "
	s.SyncNousContext()
	if store.VaultRoot != vaultB {
		t.Fatalf("expected store.VaultRoot=%q after SyncNousContext, got %q", vaultB, store.VaultRoot)
	}

	// ResetWorkspaceForVault + ensureNous must also bind the active VaultPathInput onto the fresh store.
	s.ResetWorkspaceForVault()
	s.VaultPathInput = vaultA
	ctrl := s.ensureNous()
	if ctrl.Store.VaultRoot != vaultA {
		t.Fatalf("expected ctrl.Store.VaultRoot=%q after ResetWorkspaceForVault + ensureNous, got %q", vaultA, ctrl.Store.VaultRoot)
	}
}

func TestClosedLoop_UIModeActionSyncsModeLabImmediately(t *testing.T) {
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "exp-mode.asterml")
	if err := os.WriteFile(docPath, []byte("---\nasterml: \"2.1\"\ntitle: \"Mode Test\"\n---\n\n# Mode Test\n"), 0o644); err != nil {
		t.Fatalf("write exp-mode: %v", err)
	}

	var activatedModes []ViewMode
	s := &Shell{
		VaultPathInput: vaultDir,
		OnActivateTab: func(tab WorkspaceTab) {
			activatedModes = append(activatedModes, tab.Mode)
		},
	}
	s.EnsureTabs()
	s.OpenFileInPane(s.ActivePaneID, "exp-mode.asterml", "Mode Test", ModeEdit, false)
	ctrl := s.ensureNous()
	dp := s.nousDocProvider()
	cb := s.nousChatCallbacks(ctrl)

	if ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected initial ModeLab=false in ModeEdit")
	}

	// 1. Direct OnAppAction("mode", "run") must route through SetActiveTabMode -> SyncNousContext.
	if err := dp.OnAppAction("mode", "run", nil); err != nil {
		t.Fatalf("OnAppAction mode run: %v", err)
	}
	if s.ActiveTab().Mode != ModeLab {
		t.Fatalf("expected active tab ModeLab, got %v", s.ActiveTab().Mode)
	}
	if !ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected store.ModeLab=true immediately after OnAppAction(mode, run)")
	}
	if len(activatedModes) == 0 || activatedModes[len(activatedModes)-1] != ModeLab {
		t.Fatalf("expected OnActivateTab to fire with ModeLab via SetActiveTabMode, got %v", activatedModes)
	}

	// 2. Direct OnAppAction("mode", "ui://mode/design") must switch back to ModeEdit and clear ModeLab.
	if err := dp.OnAppAction("mode", "ui://mode/design", nil); err != nil {
		t.Fatalf("OnAppAction mode ui://mode/design: %v", err)
	}
	if s.ActiveTab().Mode != ModeEdit {
		t.Fatalf("expected active tab ModeEdit, got %v", s.ActiveTab().Mode)
	}
	if ctrl.Store.ModeLab.Peek() {
		t.Fatal("expected store.ModeLab=false immediately after OnAppAction(mode, ui://mode/design)")
	}

	// 3. Full chat OnAct("ui.set_mode", ...) path updates store.ModeLab in both directions.
	cb.OnAct("ui.set_mode", "ui://state", map[string]any{"mode": "run"})
	if !ctrl.Store.ModeLab.Peek() || s.ActiveTab().Mode != ModeLab {
		t.Fatalf("expected OnAct ui.set_mode run to sync ModeLab=true, tabMode=%v storeModeLab=%v", s.ActiveTab().Mode, ctrl.Store.ModeLab.Peek())
	}
	cb.OnAct("ui.set_mode", "ui://mode/design", nil)
	if ctrl.Store.ModeLab.Peek() || s.ActiveTab().Mode != ModeEdit {
		t.Fatalf("expected OnAct ui.set_mode ui://mode/design to sync ModeLab=false, tabMode=%v storeModeLab=%v", s.ActiveTab().Mode, ctrl.Store.ModeLab.Peek())
	}
}

func TestClosedLoop_NonSegmentedTimerStartClearsStaleSteps(t *testing.T) {
	vaultDir := t.TempDir()
	s := &Shell{VaultPathInput: vaultDir}

	planSteps := []nousadapter.TimerPlanStep{
		{Title: "加封闭液", DurationSec: 300, Mode: "hands_on"},
		{Title: "室温封闭", DurationSec: 1800, Mode: "incubation", Temp: "RT"},
		{Title: "洗膜", DurationSec: 600, Mode: "hands_on"},
	}
	s.applyBenchTimerPlanAction("start", "bench-timer", 0, "WB 封闭计划", planSteps)
	if len(s.BenchTimer.Steps) != 3 || s.BenchTimer.ActiveStepIdx != 0 || s.BenchTimer.TotalSec != 300 {
		t.Fatalf("expected 3-step segmented bench timer, got %+v", s.BenchTimer)
	}
	s.SelectBenchTimerStep(1)
	if s.BenchTimer.ActiveStepIdx != 1 {
		t.Fatalf("expected ActiveStepIdx=1, got %d", s.BenchTimer.ActiveStepIdx)
	}

	// Pause and resume without passing steps must preserve the active segmented plan.
	s.applyBenchTimerPlanAction("pause", "bench-timer", 0, "", nil)
	s.applyBenchTimerPlanAction("resume", "bench-timer", 0, "", nil)
	if len(s.BenchTimer.Steps) != 3 || s.BenchTimer.ActiveStepIdx != 1 {
		t.Fatalf("expected pause/resume to preserve segmented steps, got steps=%d idx=%d", len(s.BenchTimer.Steps), s.BenchTimer.ActiveStepIdx)
	}

	// Starting a plain non-segmented countdown timer (len(steps)==0) must clear stale Steps and ActiveStepIdx.
	s.applyBenchTimerPlanAction("start", "bench-timer", 900, "普通倒计时", nil)
	if s.BenchTimer.Steps != nil || len(s.BenchTimer.Steps) != 0 {
		t.Fatalf("expected stale BenchTimer.Steps cleared on non-segmented timer.start, got %+v", s.BenchTimer.Steps)
	}
	if s.BenchTimer.ActiveStepIdx != 0 {
		t.Fatalf("expected BenchTimer.ActiveStepIdx=0 after non-segmented timer.start, got %d", s.BenchTimer.ActiveStepIdx)
	}
	if !s.BenchTimer.Running || s.BenchTimer.TotalSec != 900 || s.BenchTimer.RemainingSec != 900 {
		t.Fatalf("expected running 900s plain countdown, got %+v", s.BenchTimer)
	}
}
