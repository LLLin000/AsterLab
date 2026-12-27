package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func writeTinyVaultPNG(t *testing.T, absPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	f, err := os.Create(absPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestWave2Calendar3ZoomWiringAndRealMdDiskPersistence(t *testing.T) {
	root := t.TempDir()
	sh := &shell.Shell{}
	a := &app{shell: sh}
	a.tools = a.newToolsWorkspace()
	if err := a.initVaultWorkspace(root); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireHomeAndWorkbenchCallbacks()

	// Seed a real `.md` multi-day experiment with `<step>` blocks (NO start_time yet, NO step duration yet).
	mdSrc := `---
title: "ExoGel 创面愈合评估"
date: 2026-08-01
duration: 14d
stage: planned
---

# ExoGel 创面愈合评估

<step id="s1" day="0" at="09:00" duration="30m" mode="hands_on">
### 造模与给药
给药并拍照记录。
</step>

<step id="s2" day="0" at="10:30" mode="hands_on">
### 37°C 孵育观察
观察水凝胶成胶状态。
</step>
`
	entry, err := a.vault.CreateNote("ExoGel-DM", "ExoGel 创面愈合评估", "2026-08-01", mdSrc)
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	// Verify ExperimentItem populated with Duration, EndDateYMD, SpanDays, StartTimeSet, DaySteps!
	var found *shell.ExperimentItem
	for i := range sh.Experiments {
		if sh.Experiments[i].FilePath == entry.RelPath && !sh.Experiments[i].IsDerivedStep {
			found = &sh.Experiments[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected .md experiment in sh.Experiments, got %+v", sh.Experiments)
	}
	if found.Duration != "14d" || found.EndDateYMD != "2026-08-15" || found.SpanDays < 15 {
		t.Fatalf("expected 14d span -> EndDateYMD=2026-08-15, got duration=%q end=%q span=%d", found.Duration, found.EndDateYMD, found.SpanDays)
	}
	if len(found.DaySteps) != 2 {
		t.Fatalf("expected 2 DaySteps projected from <step> tags, got %+v", found.DaySteps)
	}
	if !found.DaySteps[0].HasDuration || found.DaySteps[0].DurationMin != 30 {
		t.Fatalf("expected s1 HasDuration=true DurationMin=30, got %+v", found.DaySteps[0])
	}
	if found.DaySteps[1].HasDuration {
		t.Fatalf("expected s2 HasDuration=false (zero duration fabrication), got %+v", found.DaySteps[1])
	}

	// 1. Fire OnCalendarSetStartTime -> writes frontmatter start_time atomically to disk.
	sh.OnCalendarSetStartTime(entry.RelPath, "2026-08-02", "09:30")
	raw1, _ := os.ReadFile(entry.AbsPath)
	if !strings.Contains(string(raw1), "start_time:") || !strings.Contains(string(raw1), "09:30") || !strings.Contains(string(raw1), "2026-08-02") {
		t.Fatalf("OnCalendarSetStartTime did not persist to disk:\n%s", string(raw1))
	}

	// 2. Fire OnCalendarStepUpdateDuration -> writes duration="45m" onto <step id="s2">.
	sh.OnCalendarStepUpdateDuration(entry.RelPath, "s2", 45)
	raw2, _ := os.ReadFile(entry.AbsPath)
	if !strings.Contains(string(raw2), `duration="45m"`) {
		t.Fatalf("OnCalendarStepUpdateDuration did not persist duration=45m:\n%s", string(raw2))
	}

	// 3. Fire OnCalendarStepUpdateAt -> writes at="11:15" onto <step id="s2">.
	sh.OnCalendarStepUpdateAt(entry.RelPath, "s2", "11:15")
	raw3, _ := os.ReadFile(entry.AbsPath)
	if !strings.Contains(string(raw3), `at="11:15"`) {
		t.Fatalf("OnCalendarStepUpdateAt did not persist at=11:15:\n%s", string(raw3))
	}

	// 4. Fire OnCalendarStepToggleMode -> writes mode="wait" onto <step id="s2">.
	sh.OnCalendarStepToggleMode(entry.RelPath, "s2", "wait")
	raw4, _ := os.ReadFile(entry.AbsPath)
	if !strings.Contains(string(raw4), `mode="wait"`) {
		t.Fatalf("OnCalendarStepToggleMode did not persist mode=wait:\n%s", string(raw4))
	}

	// 5. Fire OnCalendarOpenStep -> opens document tab focused on step s2.
	sh.OnCalendarOpenStep(entry.RelPath, "s2")
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath != entry.RelPath || a.selectedStepForDoc(entry.RelPath) != "s2" {
		t.Fatalf("OnCalendarOpenStep did not open tab focused on s2: tab=%+v sel=%q", tab, a.selectedStepForDoc(entry.RelPath))
	}
}

func TestWave2LiveExternalSyncRespectsDirtyBufferAndAggregatesGalleryAndCSVTab(t *testing.T) {
	root := t.TempDir()
	sh := &shell.Shell{}
	a := &app{shell: sh}
	a.tools = a.newToolsWorkspace()
	if err := a.initVaultWorkspace(root); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireHomeAndWorkbenchCallbacks()

	// Create and open a note with an unsaved dirty draft.
	note, err := a.vault.CreateNote("ExoGel-DM", "notes", "", "# My Unsaved Draft\n")
	if err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()
	a.syncVaultDiskChangesNow()

	ld, err := a.docStore.Open(note.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	ld.ApplySourceDraft("# Unsaved typing MUST survive watcher!")
	if !ld.IsDirty() {
		t.Fatal("expected dirty LiveDocument")
	}

	// Externally drop a PNG into ExoGel-DM/data/Fig1/Fig1.png, a CSV into ExoGel-DM/data/od.csv,
	// AND modify notes.md externally on disk.
	writeTinyVaultPNG(t, a.vault.AbsPath("ExoGel-DM/data/Fig1/Fig1.png"))
	csvAbs := a.vault.AbsPath("ExoGel-DM/data/od.csv")
	if err := os.WriteFile(csvAbs, []byte("Well,OD450\nA1,0.52\nB1,0.61\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note.AbsPath, []byte("# External overwrite\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(note.AbsPath, future, future)

	// Trigger live disk sync -> discovers CSV & PNG AND leaves dirty buffer untouched!
	if !a.syncVaultDiskChangesNow() {
		t.Fatalf("expected syncVaultDiskChangesNow to detect externally added CSV/PNG")
	}
	if !strings.Contains(ld.Source, "Unsaved typing MUST survive") {
		t.Fatalf("dirty open buffer was overwritten by external sync! got %q", ld.Source)
	}

	// Global gallery automatically sees ExoGel-DM/data/Fig1/Fig1.png with Project="ExoGel-DM", SubFolder="Fig1"!
	galItems := a.scanVaultGallery()
	foundFig1 := false
	for _, it := range galItems {
		if it.RelPath == "ExoGel-DM/data/Fig1/Fig1.png" && it.Project == "ExoGel-DM" && it.SubFolder == "Fig1" {
			foundFig1 = true
			break
		}
	}
	if !foundFig1 {
		t.Fatalf("expected ExoGel-DM/data/Fig1/Fig1.png auto-aggregated into global gallery, got %+v", galItems)
	}

	// Opening ExoGel-DM/data/od.csv in a TabFile renders the lightweight read-only CSV preview!
	sh.OpenFileInPane(sh.ActivePaneID, "ExoGel-DM/data/od.csv", "od.csv", shell.ModeEdit, false)
	activeTab := sh.ActiveTab()
	if activeTab == nil || activeTab.FilePath != "ExoGel-DM/data/od.csv" {
		t.Fatalf("expected CSV tab opened, got %+v", activeTab)
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderVaultTabContent(sh.ActivePane(), *activeTab)
	}, 960, 640, ui.TesterOptions{})
	tt.Frame()
	for _, want := range []string{"od.csv", "2 行 × 2 列", "用系统软件打开"} {
		if !tt.HasText(want) {
			t.Fatalf("CSV tab preview missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected '发给 AsterNous 分析' tucked in CSV right-click context menu, not on header")
	}
}
