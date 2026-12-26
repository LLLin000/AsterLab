package shell

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/vault"
)

func TestAudit59_ShellNousActions_SyncLAN_Export_Pin_And_SegmentedTimer(t *testing.T) {
	vaultDir := t.TempDir()
	lanSyncCalls := 0
	krtModalCalls := 0
	var exportedFormats []string
	type pinCall struct{ kind, target, subTarget, label string }
	var pins []pinCall
	var removedPins []string

	s := &Shell{
		VaultPathInput: vaultDir,
		VaultFolders:   []string{"ProjA"},
		HomePins: []HomePinItem{
			{ID: "pin-1", Kind: vault.PinKindFile, Target: "ProjA/exp1.asterml"},
			{ID: "pin-2", Kind: vault.PinKindBox, Target: "pantry", SubTarget: "box-cryo-1"},
		},
		OnQuickLANSync: func() { lanSyncCalls++ },
		OnOpenKRTModal: func() { krtModalCalls++ },
		OnExportActiveDoc: func(format string) error {
			exportedFormats = append(exportedFormats, format)
			return nil
		},
		OnPinToHome: func(kind, target, subTarget, label string) {
			pins = append(pins, pinCall{kind, target, subTarget, label})
		},
		OnRemoveHomePin: func(pinID string) {
			removedPins = append(removedPins, pinID)
		},
	}
	dp := s.nousDocProvider()

	// 1. ui.sync_lan -> calls OnQuickLANSync
	if err := dp.OnAppAction("sync_lan", "sync_lan", nil); err != nil {
		t.Fatalf("sync_lan failed: %v", err)
	}
	if lanSyncCalls != 1 {
		t.Fatalf("expected OnQuickLANSync called once, got %d", lanSyncCalls)
	}

	// 2. ui.export -> supports krt, md, html, pdf, docx, and errors on unsupported format
	if err := dp.OnAppAction("export", "krt", nil); err != nil {
		t.Fatalf("export krt failed: %v", err)
	}
	if krtModalCalls != 1 {
		t.Fatalf("expected OnOpenKRTModal called once, got %d", krtModalCalls)
	}
	for _, fmtName := range []string{"md", "html", "pdf", "docx"} {
		if err := dp.OnAppAction("export", fmtName, map[string]any{"format": fmtName}); err != nil {
			t.Fatalf("export %s failed: %v", fmtName, err)
		}
	}
	if strings.Join(exportedFormats, ",") != "md,html,pdf,docx" {
		t.Fatalf("unexpected exported formats: %v", exportedFormats)
	}
	if err := dp.OnAppAction("export", "pptx", map[string]any{"format": "pptx"}); err == nil {
		t.Fatal("expected error for unsupported export format pptx")
	}

	// 3. ui.pin -> maps canonical vault/pantry/vivarium URIs + handles pinned:false unpin
	if err := dp.OnAppAction("pin", "vault://ProjA/exp1.asterml", map[string]any{"label": "Exp 1"}); err != nil {
		t.Fatalf("pin vault file: %v", err)
	}
	if err := dp.OnAppAction("pin", "vault://ProjA", nil); err != nil {
		t.Fatalf("pin vault folder: %v", err)
	}
	if err := dp.OnAppAction("pin", "pantry://box/box-cryo-1", nil); err != nil {
		t.Fatalf("pin box: %v", err)
	}
	if err := dp.OnAppAction("pin", "vivarium://cages", nil); err != nil {
		t.Fatalf("pin vivarium: %v", err)
	}
	if err := dp.OnAppAction("pin", "calendar://upcoming", map[string]any{"label": "近期日程"}); err != nil {
		t.Fatalf("pin uri: %v", err)
	}
	if len(pins) != 5 {
		t.Fatalf("expected 5 pins, got %+v", pins)
	}
	if pins[0].kind != vault.PinKindFile || pins[0].target != "ProjA/exp1.asterml" {
		t.Fatalf("unexpected file pin: %+v", pins[0])
	}
	if pins[1].kind != vault.PinKindFolder || pins[1].target != "ProjA" {
		t.Fatalf("unexpected folder pin: %+v", pins[1])
	}
	if pins[2].kind != vault.PinKindBox || pins[2].subTarget != "box-cryo-1" {
		t.Fatalf("unexpected box pin: %+v", pins[2])
	}
	if pins[3].kind != vault.PinKindTool || pins[3].target != "pantry" || pins[3].subTarget != "vivarium" {
		t.Fatalf("unexpected vivarium tool pin: %+v", pins[3])
	}
	if pins[4].kind != vault.PinKindURI || pins[4].target != "calendar://upcoming" {
		t.Fatalf("unexpected uri pin: %+v", pins[4])
	}

	// Unpin pinned:false -> calls OnRemoveHomePin("pin-1")
	if err := dp.OnAppAction("pin", "vault://ProjA/exp1.asterml", map[string]any{"pinned": false}); err != nil {
		t.Fatalf("unpin file failed: %v", err)
	}
	if len(removedPins) != 1 || removedPins[0] != "pin-1" {
		t.Fatalf("expected OnRemoveHomePin(pin-1), got %v", removedPins)
	}

	// 4. Segmented timer_plan via cb.OnAct("timer.start", ...) preserves ID, Title, Steps and reloads cleanly.
	cb := s.nousRootChatCallbacks()
	cb.OnAct("timer.start", "timer://wb-block", map[string]any{
		"title": "WB 封闭与一抗",
		"steps": []any{
			map[string]any{"title": "配制 5% BSA", "duration_min": 5.0, "mode": "hands_on"},
			map[string]any{"title": "室温封闭", "duration_min": 60.0, "mode": "incubation"},
		},
	})
	if s.BenchTimer.ID != "wb-block" || s.BenchTimer.Title != "WB 封闭与一抗" {
		t.Fatalf("expected BenchTimer ID/Title preserved, got id=%q title=%q", s.BenchTimer.ID, s.BenchTimer.Title)
	}
	if len(s.BenchTimer.Steps) != 2 || s.BenchTimer.TotalSec != 300 || s.BenchTimer.Steps[1].DurationSec != 3600 {
		t.Fatalf("expected 2 segmented steps with step 0 = 300s (not blended 3900s), got total=%d steps=%+v",
			s.BenchTimer.TotalSec, s.BenchTimer.Steps)
	}
	timers := dp.ActiveTimers()
	if len(timers) != 1 || timers[0].ID != "wb-block" || timers[0].Title != "WB 封闭与一抗" || len(timers[0].Steps) != 2 {
		t.Fatalf("ActiveTimers dropped metadata/steps: %+v", timers)
	}
	s2 := &Shell{VaultPathInput: vaultDir}
	s2.loadBenchTimerState()
	if s2.BenchTimer.ID != "wb-block" || s2.BenchTimer.Title != "WB 封闭与一抗" || len(s2.BenchTimer.Steps) != 2 {
		t.Fatalf("reloaded BenchTimer dropped metadata/steps: %+v", s2.BenchTimer)
	}
}
