package shell

import (
	"errors"
	"os"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestWave2B_WideDisplay32KDensityAndManualOverride(t *testing.T) {
	prevDensity := theme.ActiveDensity()
	defer theme.SetActiveDensity(prevDensity)

	// 3.2K @2x (1600x1000 DIP, 3200 physical px)
	d, z, wide := RecommendDensityForViewport(1600, 2.0)
	if !wide || d != theme.DensityComfortable || z != RecommendedWideDisplayZoom {
		t.Fatalf("3.2K @2x got (%s, %.2f, %v), want (%s, %.2f, true)", d, z, wide, theme.DensityComfortable, RecommendedWideDisplayZoom)
	}
	// 3.2K @1.5x (2133x1333 DIP)
	d, z, wide = RecommendDensityForViewport(2133, 1.5)
	if !wide || d != theme.DensityComfortable || z != RecommendedWideDisplayZoom {
		t.Fatalf("3.2K @1.5x got (%s, %.2f, %v), want (%s, %.2f, true)", d, z, wide, theme.DensityComfortable, RecommendedWideDisplayZoom)
	}
	// Standard 1440x900 @1x
	d, z, wide = RecommendDensityForViewport(1440, 1.0)
	if wide || d != theme.DensityDefault || z != 1.0 {
		t.Fatalf("1440 @1x got (%s, %.2f, %v), want (%s, 1.00, false)", d, z, wide, theme.DensityDefault)
	}

	// First launch on 3.2K auto-applies comfortable density (~1.08x).
	s := &Shell{}
	if !s.ApplyInitialViewportDensity(1600, 2.0) {
		t.Fatal("expected first-launch 3.2K recommendation to apply")
	}
	if s.Density != theme.DensityComfortable || s.EffectiveZoom() != RecommendedWideDisplayZoom {
		t.Fatalf("got density=%q zoom=%.2f", s.Density, s.EffectiveZoom())
	}

	// User manual override wins and clears auto-recommended zoom.
	s.SetDensityManual(theme.DensityCompact)
	if s.Density != theme.DensityCompact || !s.DensityUserOverride || s.EffectiveZoom() != 1.0 {
		t.Fatalf("manual override failed: density=%q override=%v zoom=%.2f", s.Density, s.DensityUserOverride, s.EffectiveZoom())
	}
	if s.ApplyInitialViewportDensity(2560, 2.0) {
		t.Fatal("auto recommendation must not override user manual choice")
	}
	if s.Density != theme.DensityCompact {
		t.Fatalf("density clobbered after manual override: %q", s.Density)
	}

	// Pre-populated settings density & text scale are strictly preserved.
	sPreset := &Shell{Density: theme.DensityDefault, TextScale: 1.25}
	if sPreset.ApplyInitialViewportDensity(2133, 1.5) {
		t.Fatal("expected pre-populated density to be preserved as user override")
	}
	if sPreset.Density != theme.DensityDefault || sPreset.EffectiveZoom() != 1.25 {
		t.Fatalf("preset clobbered: density=%q zoom=%.2f", sPreset.Density, sPreset.EffectiveZoom())
	}
}

func TestWave2B_TwoTierFeedbackRoutingAndNoTopRedBanner(t *testing.T) {
	cases := []struct {
		msg  string
		want ErrorFeedbackTier
	}{
		{"", FeedbackTierNone},
		{"保存暂时超时，请稍后重试", FeedbackTierToast},
		{"network hiccup while syncing", FeedbackTierToast},
		{"permission denied: /vault/exp.md", FeedbackTierBlocking},
		{"磁盘已满，无法保存", FeedbackTierBlocking},
		{"目标文件为只读状态", FeedbackTierBlocking},
		{"manifest rollback detected", FeedbackTierBlocking},
		{"当前实验笔记已封存锁定", FeedbackTierBlocking},
	}
	for _, tc := range cases {
		if got := ClassifyErrorFeedback(tc.msg); got != tc.want {
			t.Fatalf("ClassifyErrorFeedback(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}

	s := &Shell{}
	// Transient error routes to restrained top-right toast, not blocking modal.
	s.Error = "网络波动，自动保存将重试"
	s.SyncPendingShellError()
	if s.blockingErrorOpen || s.AnyModalOpen() {
		t.Fatal("transient error must not open blocking modal")
	}
	if s.Toasts == nil || len(s.Toasts.Items()) != 1 {
		t.Fatalf("expected 1 restrained toast, got %v", s.Toasts)
	}
	// Re-syncing identical string must not spam duplicate toasts.
	s.SyncPendingShellError()
	if len(s.Toasts.Items()) != 1 {
		t.Fatalf("expected deduped single toast, got %d", len(s.Toasts.Items()))
	}

	// Persistent blocking error opens calm neutral modal & blocks canvas/tooltips.
	s.Error = "permission denied: /vault/exp.md"
	s.SyncPendingShellError()
	if !s.blockingErrorOpen || !s.AnyModalOpen() || !s.hasTooltipBlockingOverlay() {
		t.Fatal("blocking error must open neutral modal and suppress canvas/tooltips")
	}
	if !strings.Contains(s.blockingErrorSummary, "权限") {
		t.Fatalf("expected Chinese permission summary, got %q", s.blockingErrorSummary)
	}
	if s.blockingErrorDetail != "permission denied: /vault/exp.md" {
		t.Fatalf("expected raw detail retained for collapsible panel, got %q", s.blockingErrorDetail)
	}

	s.ClearShellError()
	if s.Error != "" || s.blockingErrorOpen || s.AnyModalOpen() {
		t.Fatal("ClearShellError must clear error and close blocking modal")
	}

	// Render check: no top red "未保存 · " banner in workspace chrome.
	s2 := &Shell{Error: "保存暂时失败"}
	s2.EnsureTabs()
	tt := render(s2.page, 1280, 800)
	tt.Frame()
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "未保存 · ") {
			t.Fatalf("found forbidden top red s.Error banner text in workspace: %q", txt)
		}
	}
	if s2.Toasts == nil || s2.Toasts.Len() != 1 {
		t.Fatalf("expected transient s.Error routed to toast during render, got %v", s2.Toasts)
	}
}

func TestWave2B_ToastRightInsetAvoidsDrawerAndPrepPad(t *testing.T) {
	s := &Shell{}
	if got := s.ToastRightInset(); got != 0 {
		t.Fatalf("closed inset = %v, want 0", got)
	}
	s.RightOpen = true
	s.RightTab = 0
	if got := s.ToastRightInset(); got <= 300 {
		t.Fatalf("right outline drawer inset = %v, want > 300", got)
	}
	s.RightTab = 3 // AsterNous drawer (360px)
	nousInset := s.ToastRightInset()
	if nousInset <= 360 {
		t.Fatalf("right nous drawer inset = %v, want > 360", nousInset)
	}
	s.PrepPadOpen = true
	padInset := s.ToastRightInset()
	if padInset <= nousInset {
		t.Fatalf("prep pad inset = %v must exceed nous drawer inset %v", padInset, nousInset)
	}
}

func TestWave2B_SyncModalsBlockCanvasAndTooltips(t *testing.T) {
	s := &Shell{}
	if s.AnyModalOpen() || s.hasTooltipBlockingOverlay() {
		t.Fatal("expected clean initial state")
	}
	s.SyncConflictModalOpen = true
	if !s.AnyModalOpen() || !s.hasTooltipBlockingOverlay() {
		t.Fatal("SyncConflictModalOpen must block canvas and tooltips")
	}
	s.SyncConflictModalOpen = false
	s.SyncAlertModalOpen = true
	if !s.AnyModalOpen() || !s.hasTooltipBlockingOverlay() {
		t.Fatal("SyncAlertModalOpen must block canvas and tooltips")
	}
}

func TestWave2B_NousReadOnlyTargetRoutingAndFlushCheckpoint(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	expPath := "projA/exp1.md"
	expSrc := "---\ntitle: Exp1\n---\n# Exp1\n"
	if err := os.MkdirAll(v.AbsPath("projA/data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath(expPath), []byte(expSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath("projA/data/plate1.csv"), []byte("well,od\nA1,0.5\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Shell{
		VaultPathInput: dir,
		VaultFiles: []vault.FileEntry{
			{RelPath: "projA/data/plate1.csv", Title: "Plate 1", IsAsset: true},
			{RelPath: expPath, Title: "Exp 1", Date: "2026-12-30"},
			{RelPath: "projA/sealed.md", Title: "Sealed", Date: "2026-12-30"},
			{RelPath: "templates/pcr.md", Title: "PCR Tpl", IsTemplate: true},
			{RelPath: "projB/other.md", Title: "Other", Date: "2026-12-30"},
		},
		IsDocumentSealed: func(rel string) bool { return rel == "projA/sealed.md" },
	}
	s.EnsureTabs()

	// Hard-forbid routing AI insert into CSV, template, or sealed note.
	if err := s.RouteNousInsertToMarkdownNote("projA/data/plate1.csv", "```calc\n1+1\n```"); !errors.Is(err, ErrNousInsertReadOnlyTarget) {
		t.Fatalf("CSV target err = %v, want ErrNousInsertReadOnlyTarget", err)
	}
	if err := s.RouteNousInsertToMarkdownNote("templates/pcr.md", "```calc\n1+1\n```"); !errors.Is(err, nousadapter.ErrReadOnlyTemplateTarget) {
		t.Fatalf("template target err = %v, want ErrReadOnlyTemplateTarget", err)
	}
	if err := s.RouteNousInsertToMarkdownNote("projA/sealed.md", "```calc\n1+1\n```"); !errors.Is(err, nousadapter.ErrSealedDocumentTarget) {
		t.Fatalf("sealed target err = %v, want ErrSealedDocumentTarget", err)
	}

	// Same-project editable .md target selector excludes CSV/templates/sealed/other-project.
	cands := s.SuggestNousTargetMarkdownNotes("projA/data/plate1.csv")
	if len(cands) != 1 || cands[0].RelPath != expPath {
		t.Fatalf("unexpected target note candidates: %+v", cands)
	}

	// 1-click routing switches active tab to chosen .md note and invokes insert hook.
	inserted := ""
	s.OnNousInsertAsterML = func(aml string) error {
		inserted = aml
		return nil
	}
	if err := s.RouteNousInsertToMarkdownNote(expPath, "```calc\n2+2\n```"); err != nil {
		t.Fatalf("RouteNousInsertToMarkdownNote failed: %v", err)
	}
	if tab := s.ActiveTab(); tab == nil || tab.FilePath != expPath || tab.Mode != ModeEdit {
		t.Fatalf("expected active tab switched to %s in ModeEdit, got %+v", expPath, tab)
	}
	if inserted != "```calc\n2+2\n```" {
		t.Fatalf("expected inserted payload, got %q", inserted)
	}

	// Unsaved draft checkpoint via flushActiveNousDraftCheckpoint().
	store := vault.NewDocStore(v)
	ld, err := store.Open(expPath)
	if err != nil {
		t.Fatal(err)
	}
	ld.ApplyLiveProseFast(expSrc + "\nDraft line\n")
	s.SetNousLiveDocProvider(func() *vault.LiveDocument { return ld })
	if err := s.flushActiveNousDraftCheckpoint(); err != nil {
		t.Fatalf("flushActiveNousDraftCheckpoint failed: %v", err)
	}
	if ld.Dirty {
		t.Fatal("expected ld.Dirty=false after checkpoint flush")
	}
	raw, err := os.ReadFile(v.AbsPath(expPath))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Draft line") {
		t.Fatalf("expected flushed draft on disk, got:\n%s", string(raw))
	}
	if !ld.CanUndo() {
		t.Fatal("expected Undo snapshot preserved after draft checkpoint")
	}
}
