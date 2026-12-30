package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

type sepAuthoringTelemetry struct {
	t           *testing.T
	clicks      int
	types       int
	keys        int
	scrolls     int
	focusEvents []string
	frictions   []string
	clickLog    []string
}

func newSEPTelemetry(t *testing.T) *sepAuthoringTelemetry {
	t.Helper()
	return &sepAuthoringTelemetry{t: t}
}

func (tm *sepAuthoringTelemetry) click(tt *ui.Tester, target string) error {
	tm.t.Helper()
	r, found := tt.Find(target)
	err := tt.Click(target)
	tt.Frame()
	if err != nil {
		var overlaps []string
		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		for _, ai := range tt.AccessAll() {
			if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
				continue
			}
			b := ai.Bounds
			if cx >= b.X && cx <= b.X+b.W && cy >= b.Y && cy <= b.Y+b.H {
				overlaps = append(overlaps, fmt.Sprintf("%s(%v,%.1f,%.1f,%.1fx%.1f)", ai.Name, ai.Role, b.X, b.Y, b.W, b.H))
			}
		}
		tm.clickLog = append(tm.clickLog, fmt.Sprintf("FAIL click(%q) found=%v rect=(%.1f,%.1f %.1fx%.1f) overlaps=%v err=%v", target, found, r.X, r.Y, r.W, r.H, overlaps, err))
		return err
	}
	tm.clicks++
	tm.clickLog = append(tm.clickLog, fmt.Sprintf("#%d click(%q) rect=(%.1f,%.1f %.1fx%.1f)", tm.clicks, target, r.X, r.Y, r.W, r.H))
	return nil
}

func (tm *sepAuthoringTelemetry) typeText(tt *ui.Tester, text string) {
	tm.types++
	tt.Type(text)
	tt.Frame()
}

func (tm *sepAuthoringTelemetry) keyPress(tt *ui.Tester, mods ui.Modifiers, key ui.Key, desc string) {
	tm.keys++
	tt.Key(mods, key)
	tt.Frame()
	tm.recordFocus(tt, "after-key:"+desc)
}

func (tm *sepAuthoringTelemetry) recordFocus(tt *ui.Tester, stage string) {
	active, noIM := tt.TextInputActive()
	caret, hasCaret := tt.TextCaret()
	tm.focusEvents = append(tm.focusEvents, fmt.Sprintf("%s: textInputActive=%v noIM=%v hasCaret=%v caret=(%.1f,%.1f %.1fx%.1f)",
		stage, active, noIM, hasCaret, caret.X, caret.Y, caret.W, caret.H))
}

func (tm *sepAuthoringTelemetry) friction(msg string) {
	tm.frictions = append(tm.frictions, msg)
}

func (tm *sepAuthoringTelemetry) flush(name string) {
	tm.t.Logf("[%s] TELEMETRY clicks=%d types=%d keys=%d scrolls=%d", name, tm.clicks, tm.types, tm.keys, tm.scrolls)
	for _, c := range tm.clickLog {
		tm.t.Logf("[%s]   click: %s", name, c)
	}
	for _, f := range tm.focusEvents {
		tm.t.Logf("[%s]   focus: %s", name, f)
	}
	if len(tm.frictions) == 0 {
		tm.t.Logf("[%s]   frictions: none", name)
	} else {
		for i, fr := range tm.frictions {
			tm.t.Logf("[%s]   friction[%d]: %s", name, i+1, fr)
		}
	}
}

// scrollUntilVisible scrolls the active manuscript/document viewport until target is found within the visible height.
func scrollUntilVisible(tt *ui.Tester, tm *sepAuthoringTelemetry, target string, viewW, viewH float32) bool {
	pt := ui.Point{X: viewW * 0.5, Y: viewH * 0.5}
	for step := 0; step < 16; step++ {
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= viewH-10 {
			return true
		}
		tt.Scroll(pt, 0, -240)
		tt.Frame()
		tm.scrolls++
	}
	return false
}

func TestSEPUnassistedAuthoring_BlankToManuscriptPBS(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "SEPVaultBlank")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	entry, err := a.vault.CreateExperiment("", "空白PBS实验", "2026-12-08", releaseBlankTemplateDoc)
	if err != nil {
		t.Fatalf("CreateExperiment blank: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	sh.OpenFileInPane(sh.ActivePaneID, entry.RelPath, entry.Title, shell.ModeEdit, true)

	tm := newSEPTelemetry(t)
	defer tm.flush("BlankToManuscriptPBS")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	// Verify genuinely blank initial state.
	ld0, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open initial: %v", err)
	}
	if ld0.Parsed != nil && len(ld0.Parsed.Modules) != 0 {
		t.Fatalf("expected 0 modules in blank doc, got %d", len(ld0.Parsed.Modules))
	}
	if tab := sh.ActiveTab(); tab == nil || tab.Mode != shell.ModeEdit {
		t.Fatalf("expected ModeEdit on open, got %+v", tab)
	}

	// 1. Click live prose editor & verify focus + caret.
	if err := tm.click(tt, "科学笔记正文"); err != nil {
		t.Fatalf("click live prose editor: %v", err)
	}
	tm.recordFocus(tt, "after-click-prose")
	if active, _ := tt.TextInputActive(); !active {
		tm.friction("TextInputActive() was false immediately after clicking 科学笔记正文")
	}

	// 2. Type protocol text.
	tm.typeText(tt, "10x PBS dilution plan")
	tm.recordFocus(tt, "after-type-prose")

	ldTyped, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open after typing: %v", err)
	}
	if !strings.Contains(ldTyped.Source, "10x PBS dilution plan") {
		t.Fatalf("typed protocol text did not persist to LiveDocument: %q", ldTyped.Source)
	}

	// 3. Newline + invoke `/` Slash menu via real keyboard, select scientific component via keyboard.
	tm.keyPress(tt, 0, ui.KeyEnter, "Enter-before-slash")
	if activeAfterEnter, _ := tt.TextInputActive(); !activeAfterEnter {
		tt.Frame()
		tm.recordFocus(tt, "after-enter-settle-frame")
		if activeAfterSettle, _ := tt.TextInputActive(); !activeAfterSettle {
			tm.friction("DEFECT: pressing Enter inside live prose editor drops focus & caret (live_markdown.go:2262 calls blurPark.Focus on newline count change and rebuiltFocused->edEl.Focus() fails to restore TextInputActive); requires re-clicking prose editor to continue typing")
			// Recover focus via real user pointer click on line 2 of the prose editor so remaining unassisted GUI steps can be exercised.
			if r, ok := tt.Find("科学笔记正文"); ok {
				pt := ui.Point{X: r.X + 8, Y: r.Y + r.H - 6}
				tt.ClickAt(pt)
				tt.Frame()
				tm.clicks++
				tm.clickLog = append(tm.clickLog, fmt.Sprintf("#%d clickAt(%.1f,%.1f) [recover focus on line 2 of 科学笔记正文]", tm.clicks, pt.X, pt.Y))
				tm.recordFocus(tt, "after-reclick-prose-line2")
			}
		}
	}
	tm.typeText(tt, "/")
	if tt.FrameRequested() {
		tt.Frame()
	}
	tm.recordFocus(tt, "after-type-slash")

	if !tt.HasText("插入科研组件") {
		tm.friction("DEFECT: typing lone '/' in live prose editor did NOT open Slash menu (live_markdown.go:2259 ui.Watch updates entry.syncedText before line 1996 calls triggerPopupAtCursor, and MyGo afterTyping only triggers OnCompletion on word chars / '.:>'); continuing by typing 'calc' to trigger OnCompletion")
		tm.typeText(tt, "calc")
		if tt.FrameRequested() {
			tt.Frame()
		}
		tm.recordFocus(tt, "after-type-calc")
		if !tt.HasText("插入科研组件") {
			tm.friction("DEFECT: typing '/calc' also failed to open Slash menu via OnCompletion; falling back to toolbar button '插入科学组件 / 步骤 / 图片 (/)'")
			if err := tm.click(tt, "插入科学组件 / 步骤 / 图片 (/)"); err != nil {
				t.Fatalf("fallback click toolbar '+': %v", err)
			}
			tt.Frame()
			if !tt.HasText("插入科研组件") {
				t.Fatalf("expected Slash menu to open on '/', '/calc', or toolbar '+', texts=%q", tt.Texts())
			}
		}
	} else {
		// Filter to calculator (`/calc`) when lone '/' opened the menu directly.
		tm.typeText(tt, "calc")
	}

	// Press Enter to insert the filtered scientific component (`计算器`).
	tm.keyPress(tt, 0, ui.KeyEnter, "Enter-insert-calc")
	if tt.FrameRequested() {
		tt.Frame()
	}
	ldCheckAfterEnter, _ := a.docStore.Open(entry.RelPath)
	if ldCheckAfterEnter.Parsed == nil || len(ldCheckAfterEnter.Parsed.Modules) == 0 {
		tm.friction("DEFECT: keyboard Slash completion Enter inserted sentinel into editor buffer (caret jumped to x=746.6) but neither ui.Watch(st.Version) nor renderLiveMarkdownSegmentFull executed extractSlashSentinel (live_markdown.go:1998 vs 2252); trying toolbar '+' button")
		// Check if clicking toolbar '+' and selecting '计算器' works.
		if err := tm.click(tt, "插入科学组件 / 步骤 / 图片 (/)"); err == nil {
			tt.Frame()
			if err2 := tm.click(tt, "计算器"); err2 == nil {
				tt.Frame()
			} else {
				tm.keyPress(tt, 0, ui.KeyDown, "Down-to-calc")
				tm.keyPress(tt, 0, ui.KeyDown, "Down-to-calc-2")
				tm.keyPress(tt, 0, ui.KeyEnter, "Enter-toolbar-calc")
			}
			tt.Frame()
		}
	}

	ldAfterSlash, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open after slash insert: %v", err)
	}
	modCountAfterSlash := 0
	if ldAfterSlash.Parsed != nil {
		modCountAfterSlash = len(ldAfterSlash.Parsed.Modules)
	}
	if modCountAfterSlash == 0 {
		tm.friction("BLOCKER: Slash menu component insertion is impossible in live_markdown.go without fixing upstream editor sync: keyboard Enter leaves sentinel in buffer while ui.Watch overwrites entry.syncedText without calling extractSlashSentinel/v.invalidate(); toolbar '+' path skips ui.Watch via toolbarSlashActive=true and also never calls v.invalidate().")
		t.Errorf("BLOCKER: expected module inserted via Slash menu, got 0 modules (source=%q)", ldAfterSlash.Source)
	} else {
		t.Logf("Inserted modules after Slash: %d (%s)", modCountAfterSlash, ldAfterSlash.Parsed.Modules[0].Kind)
	}

	// 4. Switch to "手稿" (ModeManuscript) via More menu and verify manuscript.View renders.
	if err := tm.click(tt, "更多文档操作"); err != nil {
		t.Fatalf("open more menu for manuscript: %v", err)
	}
	tt.Frame()
	if err := tm.click(tt, "出版 / 手稿预览"); err != nil {
		t.Fatalf("click 出版 / 手稿预览: %v", err)
	}
	tt.Frame()
	if tab := sh.ActiveTab(); tab == nil || tab.Mode != shell.ModeManuscript {
		t.Fatalf("expected ModeManuscript after clicking 手稿, got %+v", tab)
	}
	if !tt.HasText("空白PBS实验") {
		t.Fatalf("expected manuscript.View to render document title '空白PBS实验', texts=%q", tt.Texts())
	}
	// Verify top-level prose ("10x PBS dilution plan") outside #@ step ALSO renders faithfully in Manuscript mode.
	if !tt.HasText("10x PBS dilution plan") {
		t.Fatalf("expected top-level prose '10x PBS dilution plan' to render in ModeManuscript, texts=%q", tt.Texts())
	}

	// 5. Switch back to "编辑" and trigger Undo (Ctrl+Z).
	if err := tm.click(tt, "返回编辑"); err != nil {
		t.Fatalf("click 返回编辑: %v", err)
	}
	tm.recordFocus(tt, "after-switch-edit")

	ldBeforeUndo, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open before Ctrl+Z: %v", err)
	}
	srcBeforeUndo := ldBeforeUndo.Source
	modCountBeforeUndo := 0
	if ldBeforeUndo.Parsed != nil {
		modCountBeforeUndo = len(ldBeforeUndo.Parsed.Modules)
	}
	if modCountBeforeUndo > modCountAfterSlash {
		tm.friction(fmt.Sprintf("DEFECT (delayed Slash execution): pending toolbar Slash sentinel executed ONLY upon switching Manuscript -> Edit (%d -> %d modules) instead of when '计算器' was clicked", modCountAfterSlash, modCountBeforeUndo))
	}

	tm.keyPress(tt, ui.Cmd, ui.KeyZ, "Ctrl+Z-undo")
	ldAfterUndo, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("docStore.Open after Ctrl+Z: %v", err)
	}
	if ldAfterUndo.Source == srcBeforeUndo {
		active, _ := tt.TextInputActive()
		tm.friction(fmt.Sprintf("Ctrl+Z in ModeEdit after switching from ModeManuscript did NOT mutate LiveDocument (textInputActive=%v, canUndo=%v)", active, ldAfterUndo.CanUndo()))
		t.Errorf("expected Ctrl+Z to undo last edit")
	} else {
		modCountAfterUndo := 0
		if ldAfterUndo.Parsed != nil {
			modCountAfterUndo = len(ldAfterUndo.Parsed.Modules)
		}
		t.Logf("Undo via Ctrl+Z succeeded: modules %d -> %d", modCountBeforeUndo, modCountAfterUndo)
	}

	// 6. Switch to "实验" (ModeLab) and record an observation via real GUI.
	if err := tm.click(tt, "实验执行模式 · 防误触 (Ctrl+E)"); err != nil {
		t.Fatalf("click 实验: %v", err)
	}
	tm.recordFocus(tt, "after-switch-lab")
	if tab := sh.ActiveTab(); tab == nil || tab.Mode != shell.ModeLab {
		t.Fatalf("expected ModeLab after clicking 实验, got %+v", tab)
	}

	obsText := "PBS buffer pH 7.4 verified at 25C"
	obsRecorded := false
	// Prefer "+ 观察" if a #@ step exists; otherwise use the always-ready ModeLab blank tail slot ("实验空白补记区").
	if _, ok := tt.Find("+ 观察"); ok {
		if err := tm.click(tt, "+ 观察"); err == nil {
			if err := tm.click(tt, "记录当前步骤现场观察或偏离（自动继承步骤与时间）…"); err == nil {
				tm.typeText(tt, obsText)
				if err := tm.click(tt, "记录"); err == nil {
					obsRecorded = true
				}
			}
		}
	}
	if !obsRecorded {
		if _, ok := tt.Find("实验空白补记区"); ok {
			if err := tm.click(tt, "实验空白补记区"); err != nil {
				t.Fatalf("click 实验空白补记区: %v", err)
			}
			tm.recordFocus(tt, "lab-tail-focused")
			tm.typeText(tt, obsText)
			if _, hasSaveBtn := tt.Find("写入实验记录"); hasSaveBtn {
				if err := tm.click(tt, "写入实验记录"); err != nil {
					t.Fatalf("click 写入实验记录: %v", err)
				}
				obsRecorded = true
			} else {
				tm.friction("DEFECT: '写入实验记录' button did not appear after typing into '实验空白补记区' because view.go:1331 updates *draft without calling v.invalidate(); attempting blur commit by clicking '科学笔记正文'")
				if err := tm.click(tt, "科学笔记正文"); err == nil {
					tm.recordFocus(tt, "after-blur-lab-tail")
					obsRecorded = true
				}
			}
		}
	}
	if !obsRecorded {
		tm.friction("Neither '+ 观察' nor '实验空白补记区' was accessible in ModeLab")
		t.Fatalf("could not find observation input in ModeLab, texts=%q", tt.Texts())
	}

	// 7. Save / reopen from disk in a completely fresh Vault/DocStore instance and verify full persistence!
	diskBytes, err := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	if err != nil {
		t.Fatalf("os.ReadFile persisted asterml: %v", err)
	}
	diskSrc := string(diskBytes)
	if !strings.Contains(diskSrc, "10x PBS dilution plan") {
		t.Fatalf("disk .md missing typed protocol text '10x PBS dilution plan':\n%s", diskSrc)
	}
	if !strings.Contains(diskSrc, obsText) {
		tm.friction("BLOCKER: ModeLab '实验空白补记区' observation did not persist to disk: view.go:1331 updates *draft without v.invalidate() so '写入实验记录' never renders, and clicking read-only prose to blur does not trigger v.invalidate() for live_markdown.go:2040 onBlur")
		t.Errorf("BLOCKER: disk .md missing ModeLab observation %q:\n%s", obsText, diskSrc)
	}

	reopenedVault, err := vault.Open(vaultRoot)
	if err != nil {
		t.Fatalf("reopen vault.Open: %v", err)
	}
	reopenedDS := vault.NewDocStore(reopenedVault)
	reopenedLD, err := reopenedDS.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("reopenedDS.Open: %v", err)
	}
	if reopenedLD.ParseErr != nil || reopenedLD.Parsed == nil {
		t.Fatalf("reopened document failed parse: %v", reopenedLD.ParseErr)
	}
	if !strings.Contains(reopenedLD.Source, "10x PBS dilution plan") {
		t.Fatalf("reopened DocStore missing persisted protocol text '10x PBS dilution plan':\n%s", reopenedLD.Source)
	}
}

const biofilmCCK8ProtocolAsterML = `---
id: exp-biofilm-cck8
project: biofilm-viability
title: Biofilm & CCK-8 联合评价方案
subtitle: 金黄色葡萄球菌生物膜（CV 96孔板）与 L929 细胞相容性（CCK-8）
scheduled_date: 2026-12-08
stage: planned
---

# Biofilm & CCK-8 联合评价方案

` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
title: 实验分组
rows:
  - id: hama
    name: HAMA
    role: control
    condition: 载体对照
    independent_n: 3
  - id: van
    name: Van
    role: treatment
    condition: 单药
    independent_n: 3
  - id: lys
    name: Lys
    role: treatment
    condition: 单药
    independent_n: 3
  - id: vl
    name: Van + Lys
    role: synergy
    condition: 联合处理组
    independent_n: 3
` + "```" + `

#@ 样本制备与孔板布局 {#prep}
- [ ] 制备金黄色葡萄球菌悬液（OD600 = 0.1 AU）并接种 96 孔板（100 µL/孔）
- 于 37 °C 静置成膜 ⏱ 48 h

` + "```asterlab" + `
kind: plate
id: plate-cv
schema: 1
title: A · CV & CCK-8 96 孔板（B2–E5）
format: 96
topology: plate
rows: 8
columns: 12
groups:
  hama: [B2, B3, B4, B5]
  van: [C2, C3, C4, C5]
  lys: [D2, D3, D4, D5]
  vl: [E2, E3, E4, E5]
` + "```" + `

#@ 配液与处理 {#treat}
- 按实验条件核对各组浸提工作液，避光作用 ⏱ 8 h

` + "```asterlab" + `
kind: calculator
id: calc-dil
schema: 1
title: 各组工作液配方
mode: formula
rows:
  - key: vol_hama
    label: 空白凝胶浸提液
    value: 4.32
    unit: mL
  - key: vol_van
    label: Van 20 µg/mL 母液
    value: 21.6
    unit: µL
  - key: vol_lys
    label: Lys 50 µg/mL 母液
    value: 43.2
    unit: µL
` + "```" + `

#@ CCK-8 与结晶紫定量读数 {#readout}
- 每孔加入 10 µL CCK-8 试剂，37 °C 孵育 ⏱ 2 h 后测定 OD450 / OD590

` + "```asterlab" + `
kind: data_table
id: dt-cck8
schema: 1
title: B · CCK-8 OD450 细胞活力
columns:
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: OD450
    value_kind: number
    unit: AU
rows:
  - group: hama
    value: 1.120
    unit: AU
  - group: van
    value: 1.045
    unit: AU
  - group: lys
    value: 1.080
    unit: AU
  - group: vl
    value: 1.015
    unit: AU
` + "```" + `
`

func TestSEPUnassistedAuthoring_InteractiveDensityAndOperateRoundTrip(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "SEPVaultBiofilmCCK8")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	entry, err := a.vault.CreateExperiment("Biofilm", "Biofilm & CCK-8 联合评价方案", "2026-12-08", biofilmCCK8ProtocolAsterML)
	if err != nil {
		t.Fatalf("CreateExperiment biofilm+cck8: %v", err)
	}
	a.refreshVaultTreeAndCalendar()
	sh.OpenFileInPane(sh.ActivePaneID, entry.RelPath, entry.Title, shell.ModeManuscript, true)

	tm := newSEPTelemetry(t)
	defer tm.flush("InteractiveDensityAndOperateRoundTrip")

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	if tab := sh.ActiveTab(); tab == nil || tab.Mode != shell.ModeManuscript {
		t.Fatalf("expected ModeManuscript, got %+v", tab)
	}
	if !tt.HasText("Biofilm & CCK-8 联合评价方案") {
		t.Fatalf("expected Biofilm & CCK-8 title in ModeManuscript, texts=%q", tt.Texts())
	}

	// 1. Test Plate Operate overlay ("编辑孔板").
	if !scrollUntilVisible(tt, tm, "编辑孔板", 1360, 900) {
		t.Fatalf("编辑孔板 button not visible in ModeManuscript")
	}
	if err := tm.click(tt, "编辑孔板"); err != nil {
		t.Fatalf("click 编辑孔板: %v", err)
	}
	if !tt.HasText("参数与操作 · A · CV & CCK-8 96 孔板（B2–E5）") {
		t.Fatalf("expected plate Operate overlay header, texts=%q", tt.Texts())
	}
	if err := tm.click(tt, "完成"); err != nil {
		t.Fatalf("close plate Operate overlay: %v", err)
	}
	if tt.HasText("参数与操作 · A · CV & CCK-8 96 孔板（B2–E5）") {
		t.Fatalf("plate Operate overlay remained stuck open after clicking 完成")
	}

	// 2. Scroll to calculator density controls ("微缩", "紧凑", "正文", "调参").
	if !scrollUntilVisible(tt, tm, "微缩", 1360, 900) {
		t.Fatalf("calculator density switcher ('微缩') not visible in ModeManuscript")
	}
	if !tt.HasText("4.32 mL") {
		t.Fatalf("expected verbatim 4.32 mL before density changes")
	}

	// Click "微缩" -> verify DensityMicro renders and note whether "紧凑" stays directly reachable.
	if err := tm.click(tt, "微缩"); err != nil {
		t.Fatalf("click 微缩: %v", err)
	}
	if !tt.HasText("展开") {
		t.Fatalf("expected '展开' trigger in DensityMicro")
	}
	if _, directCompact := tt.Find("紧凑"); !directCompact {
		tm.friction("In DensityMicro, density switcher pills ('紧凑'/'正文') are hidden and replaced by a single '展开' trigger, requiring an extra click ('展开') before selecting '紧凑'")
		if err := tm.click(tt, "展开"); err != nil {
			t.Fatalf("click 展开 to exit DensityMicro: %v", err)
		}
	}

	// Click "紧凑" -> verify DensityCompact renders.
	if err := tm.click(tt, "紧凑"); err != nil {
		t.Fatalf("click 紧凑: %v", err)
	}
	if tt.HasText("组分 / 参数") {
		t.Fatalf("expected DensityCompact to hide table column header '组分 / 参数'")
	}
	if !tt.HasText("4.32 mL") {
		t.Fatalf("expected DensityCompact to retain value '4.32 mL'")
	}

	// Click "正文" -> verify DensityBody renders full formula table.
	if err := tm.click(tt, "正文"); err != nil {
		t.Fatalf("click 正文: %v", err)
	}
	if !tt.HasText("组分 / 参数") || !tt.HasText("4.32 mL") {
		t.Fatalf("expected DensityBody to restore full formula table header and 4.32 mL")
	}

	// 3. Click "调参" to open calculator Operate overlay.
	if err := tm.click(tt, "调参"); err != nil {
		t.Fatalf("click 调参: %v", err)
	}
	if !tt.HasText("参数与操作 · 各组工作液配方") || !tt.HasText("配液规模") || !tt.HasText("应用到方案") {
		t.Fatalf("expected calculator Operate overlay with 配液规模 and 应用到方案, texts=%q", tt.Texts())
	}

	// Interact with scale preset ("2× 倍增") -> preview updates without mutating disk yet.
	if err := tm.click(tt, "2× 倍增"); err != nil {
		t.Fatalf("click 2× 倍增: %v", err)
	}
	if !tt.HasText("8.64 mL") {
		t.Fatalf("expected live preview '8.64 mL' after clicking 2× 倍增")
	}
	diskBeforeApply, err := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(diskBeforeApply), "8.64") {
		t.Fatalf("scale preset preview mutated disk before clicking 应用到方案")
	}

	// Click "应用到方案" -> commits patch to disk.
	if err := tm.click(tt, "应用到方案"); err != nil {
		t.Fatalf("click 应用到方案: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	tt.Frame()

	// Close Operate overlay (if still open after 应用到方案 committed and refreshed state).
	if tt.HasText("参数与操作 · 各组工作液配方") {
		if err := tm.click(tt, "完成"); err != nil {
			t.Fatalf("click 完成 to close calculator Operate overlay: %v", err)
		}
	}
	if tt.HasText("参数与操作 · 各组工作液配方") {
		t.Fatalf("calculator Operate overlay remained stuck open")
	}

	// 4. Reload from disk in a brand-new Vault + Shell + Tester and verify persistence & zero stuck state.
	diskAfterApply, err := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(diskAfterApply), "8.64") {
		t.Fatalf("disk .md missing persisted 8.64 after 应用到方案:\n%s", string(diskAfterApply))
	}

	a2, sh2 := newWiredFSMTestApp(t, vaultRoot)
	sh2.OpenFileInPane(sh2.ActivePaneID, entry.RelPath, entry.Title, shell.ModeManuscript, true)
	tt2 := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh2.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt2.Frame()

	if !scrollUntilVisible(tt2, tm, "8.64 mL", 1360, 900) {
		t.Fatalf("reloaded ModeManuscript did not render persisted 8.64 mL, texts=%q", tt2.Texts())
	}

	// Verify zero caret loss or stuck state when switching back to Edit mode and focusing prose.
	if err := tm.click(tt2, "返回编辑"); err != nil {
		t.Fatalf("click 返回编辑 after reload: %v", err)
	}
	if err := tm.click(tt2, "科学笔记正文"); err != nil {
		t.Fatalf("click 科学笔记正文 after reload: %v", err)
	}
	tm.recordFocus(tt2, "reloaded-edit-prose")
	if active, _ := tt2.TextInputActive(); !active {
		tm.friction("TextInputActive() was false when clicking 科学笔记正文 after ModeManuscript reload")
	}
	if _, hasCaret := tt2.TextCaret(); !hasCaret {
		tm.friction("TextCaret() reported no caret after clicking 科学笔记正文 in ModeEdit")
	}

	// Sanity check reloaded DocStore parsed value (Vault suffixes module IDs on CreateExperiment).
	ldReload, err := a2.docStore.Open(entry.RelPath)
	if err != nil || ldReload.Parsed == nil {
		t.Fatalf("reloaded docStore.Open failed: %v", err)
	}
	calcID := findFirstKindID(ldReload.Parsed, "calculator")
	calcMod := findSEHModule(ldReload.Parsed, calcID)
	if calcMod == nil {
		var ids []string
		for _, m := range ldReload.Parsed.Modules {
			ids = append(ids, fmt.Sprintf("%s(%s)", m.ID, m.Kind))
		}
		t.Fatalf("calculator module missing on reload; modules=%v\nsource:\n%s", ids, ldReload.Source)
	}
	proj := asterdoc.BuildCalcProjectionData(ldReload.Parsed, calcMod, nil)
	if len(proj.Rows) == 0 || proj.Rows[0].Amount != 8.64 {
		t.Fatalf("expected persisted calc-dil row[0]=8.64 after disk reload, got %+v", proj.Rows)
	}
}
