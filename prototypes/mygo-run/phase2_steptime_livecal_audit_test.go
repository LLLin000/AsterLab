package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func savePhase2Shot(t *testing.T, name string, tt *ui.Tester) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("PHASE2_SHOT_DIR"))
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create shot %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode shot %s: %v", name, err)
	}
}

func TestPhase2_StepTimeKBAndLiveRightCalendarAudit(t *testing.T) {
	todayYMD := time.Now().Format("2006-01-02")

	vaultRoot := filepath.Join(t.TempDir(), "Phase2LiveCalVault")
	projDir := filepath.Join(vaultRoot, "GelMA_抗菌水凝胶")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Companion experiment booked right inside the active doc's 2h incubation window (10:15–10:45)
	companionRel := "GelMA_抗菌水凝胶/小鼠创面称重与换药.md"
	companionSrc := `---
title: 小鼠创面称重与换药
scheduled_date: "` + todayYMD + `"
start_time: "10:15"
stage: "in_progress"
---

<step id="c1">
### 逐笼称重与换药
- [ ] 小鼠逐只称重、创面拍照并更换水凝胶敷料，预计操作 30 min
</step>
`
	if err := os.WriteFile(filepath.Join(vaultRoot, companionRel), []byte(companionSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Primary active experiment exercising ZERO double-entry prose timing, hard negatives,
	// mixed hands-on + incubation split, overnight wait, and follow-up offset guard.
	mainRel := "GelMA_抗菌水凝胶/GelMA_抗菌与细胞相容性实验.md"
	mainSrc := `---
title: GelMA 抗菌与细胞相容性实验
scheduled_date: "` + todayYMD + `"
start_time: "09:00"
stage: "in_progress"
---

## 实验目的

评估 405 nm 光交联 GelMA 水凝胶对 MRSA 生物膜的清除与 L929 细胞相容性。

<step id="s1">
### 细胞准备与 5% BSA 封闭

取培养 48 h 后的细胞上清弃去，加 5% BSA 室温摇床封闭 30 min。

- [ ] PBST 摇洗 3×5 min
> 注意：封闭勿超 1 h，剩余抗体 4°C 保存 7 天
</step>

<step id="s2">
### GelMA 光交联与加药孵育

- [ ] 405 nm 蓝光手持照射光交联 30 s
- [ ] 逐孔加药操作 15 min，随后置于 37°C 孵育 2 h
</step>

<step id="s3">
### 一抗过夜孵育

- [ ] 一抗 4°C 摇床孵育过夜
</step>

<step id="s4">
### 随访取材记录

- [ ] 给药后 24 h 处死小鼠收集创面组织
</step>
`
	if err := os.WriteFile(filepath.Join(vaultRoot, mainRel), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify model metadata is compiled in cleanly
	meta := coreasterdoc.StepTimeKBMetadata()
	if meta.ModelVersion == "" || meta.WeightBytes <= 0 {
		t.Fatalf("unexpected StepTimeKBMetadata: %+v", meta)
	}

	// Initialize full wired app shell
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.TodayDate = todayYMD
	sh.SelectedDate = todayYMD
	a.openVaultFileInActivePane(mainRel, "GelMA 抗菌与细胞相容性实验")
	sh.OpenRightCalendarDrawer()

	// 1. Desktop 1600x1000 @2x (single window, realistic theme switching Light <-> Dark)
	isDark := false
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		if isDark {
			c.SetTheme(theme.DarkTheme())
		} else {
			c.SetTheme(theme.LightTheme())
		}
		sh.RenderSplitView()
	}, 1600, 1000, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()

	// Verify live keystroke-fresh LiveDocSchedule populated with exact step-time-kb inference
	if sh.LiveDocSchedule == nil {
		t.Fatal("expected LiveDocSchedule populated on open document")
	}
	if sh.RightTab != shell.RightTabCalendar || sh.RightCalendarMode != shell.RightCalDay {
		t.Fatalf("expected RightTabCalendar in default Day mode, got tab=%d mode=%d", sh.RightTab, sh.RightCalendarMode)
	}
	// s1: 30m wait + 15m wash (48h history, 1h caution, 7d storage ALL ignored!)
	// s2: 30s UV + 15m hands-on + 2h wait
	// Total HandsOn = 900 + 930 = 1830s (30m30s); Total Wait = 1800 + 7200 = 9000s (2h30m)
	if sh.LiveDocSchedule.HandsOnSec != 1830 || sh.LiveDocSchedule.WaitSec != 9000 {
		t.Fatalf("unexpected LiveDocSchedule handsOn=%ds wait=%ds (want 1830s / 9000s), steps=%+v",
			sh.LiveDocSchedule.HandsOnSec, sh.LiveDocSchedule.WaitSec, sh.LiveDocSchedule.DaySteps)
	}
	if !sh.LiveDocSchedule.Overnight {
		t.Fatalf("expected LiveDocSchedule.Overnight=true from s3")
	}
	if len(sh.LiveDocSchedule.DaySteps) != 4 {
		t.Fatalf("expected 4 live DaySteps, got %d", len(sh.LiveDocSchedule.DaySteps))
	}
	if sh.LiveDocSchedule.DaySteps[3].HasDuration {
		t.Fatalf("s4 follow-up offset 24h must NOT fabricate step duration: %+v", sh.LiveDocSchedule.DaySteps[3])
	}

	hasText := func(tester *ui.Tester, needle string) bool {
		for _, txt := range tester.Texts() {
			if strings.Contains(txt, needle) {
				return true
			}
		}
		return false
	}
	if !hasText(tt, "实时日程") || !hasText(tt, "GelMA 光交联与加药孵育") || !hasText(tt, "逐笼称重与换药") {
		t.Fatalf("expected live right-sidebar Day calendar to show active steps and companion experiment, texts=%v", tt.Texts())
	}
	if hasText(tt, "人工操作") {
		t.Fatalf("untimed step s4 should stay quiet (no default 人工操作 pill when unfocused), texts=%v", tt.Texts())
	}
	if len(tt.Untracked()) != 0 {
		t.Fatalf("expected 0 untracked reactive reads in desktop light Day view, got %v", tt.Untracked())
	}
	savePhase2Shot(t, "01_editor_live_day_calendar_light.png", tt)

	// 2. Switch to Dark mode cleanly on the same window
	isDark = true
	tt.SetDark(true)
	sh.Invalidate()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if len(tt.Untracked()) != 0 {
		t.Fatalf("expected 0 untracked reactive reads in desktop dark Day view, got %v", tt.Untracked())
	}
	savePhase2Shot(t, "02_editor_live_day_calendar_dark.png", tt)

	// Switch back to Light mode cleanly before testing live prose edit + popover
	isDark = false
	tt.SetDark(false)
	sh.Invalidate()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	// 3. Simulate LIVE editing of step prose (`30 min` -> `1 h`) and confirm real-time sidebar sync!
	ld, err := a.docStore.Open(mainRel)
	if err != nil || ld == nil {
		t.Fatalf("docStore.Open failed: %v", err)
	}
	edited := strings.Replace(ld.Source, "室温摇床封闭 30 min", "室温摇床封闭 1 h", 1)
	if err := a.commitDocumentEdit(mainRel, edited, true); err != nil {
		t.Fatalf("commitDocumentEdit failed: %v", err)
	}
	ldAfter, err := a.docStore.Open(mainRel)
	if err != nil || ldAfter == nil {
		t.Fatalf("docStore.Open after edit failed: %v", err)
	}
	a.syncActiveDocCompanionState(mainRel, ldAfter.Source, ldAfter.Parsed)
	tt.Frame()
	tt.Frame()

	// WaitSec should jump instantaneously from 9000s (2h30m) to 10800s (3h)!
	if sh.LiveDocSchedule.WaitSec != 10800 {
		t.Fatalf("expected live prose edit to update WaitSec to 10800s (3h), got %ds", sh.LiveDocSchedule.WaitSec)
	}

	// Open the step schedule micro-popover on s1 to visually audit `接上步 / 次日 / - D0 +` stepper
	for _, lv := range a.liveViews {
		if lv != nil && lv.Doc != nil && strings.Contains(lv.Doc.Source, "室温摇床封闭 1 h") {
			lv.OpenStepSchedulePopover("s1", false)
			break
		}
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !hasText(tt, "接上步") || !hasText(tt, "次日") || hasText(tt, "D14") {
		t.Fatalf("expected sequential 接上步 / 次日 stepper and ZERO hardcoded D14, texts=%v", tt.Texts())
	}
	savePhase2Shot(t, "03_editor_live_after_typing_sync_light.png", tt)

	// Close popover and let close transition finish cleanly before switching calendar modes
	for _, lv := range a.liveViews {
		if lv != nil {
			lv.CloseStepSchedulePopover("")
		}
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	// 4. Click `周视图` button directly on the live UI in Light mode
	tt.Click("周视图")
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if sh.RightCalendarMode != shell.RightCalWeek {
		t.Fatalf("clicking 周视图 did not switch RightCalendarMode to Week, got %d", sh.RightCalendarMode)
	}
	if !hasText(tt, "–") {
		t.Fatalf("expected Week date range header after clicking 周视图, texts=%v", tt.Texts())
	}
	savePhase2Shot(t, "04_right_sidebar_week_view_light.png", tt)

	// 5. Switch to Dark mode and click `月视图` button directly on the live UI
	isDark = true
	tt.SetDark(true)
	sh.Invalidate()
	tt.Frame()
	tt.Click("月视图")
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if sh.RightCalendarMode != shell.RightCalMonth {
		t.Fatalf("clicking 月视图 did not switch RightCalendarMode to Month, got %d", sh.RightCalendarMode)
	}
	if !hasText(tt, "2026年") {
		t.Fatalf("expected Month header '2026年 ...' after clicking 月视图, texts=%v", tt.Texts())
	}
	savePhase2Shot(t, "05_right_sidebar_month_view_dark.png", tt)

	// 6. Mobile `402x874` @2x Right-Sidebar Live Day Calendar audit
	tt.Close()
	sh.RightCalendarMode = shell.RightCalDay
	sh.MobileDrawer = "outline"
	sh.RightTab = shell.RightTabCalendar
	sh.Invalidate()
	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	defer ttMob.Close()
	ttMob.SetScale(2)
	ttMob.Frame()
	ttMob.Frame()
	if !hasText(ttMob, "日视图") || !hasText(ttMob, "周视图") || !hasText(ttMob, "月视图") {
		t.Fatalf("expected mobile right calendar drawer header to expose 日/周/月 toggle, texts=%v", ttMob.Texts())
	}
	if len(ttMob.Untracked()) != 0 {
		t.Fatalf("expected 0 untracked reactive reads in mobile Day view, got %v", ttMob.Untracked())
	}
	savePhase2Shot(t, "06_mobile_right_calendar_day_light.png", ttMob)
}
