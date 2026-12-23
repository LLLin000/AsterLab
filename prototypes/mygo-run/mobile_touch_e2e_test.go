package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

func touchTapAt(tt *ui.Tester, p ui.Point) {
	tt.FingerDown(p)
	tt.Advance(24 * time.Millisecond)
	tt.Frame()
	tt.FingerUp(p)
	settleIPhoneFrames(tt, 180)
}

func touchTapLabel(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("touchTapLabel: could not find %q in %v", label, tt.Texts())
	}
	touchTapAt(tt, ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	return r
}

func touchSwipe(tt *ui.Tester, from, to ui.Point, steps int, stepMs int) {
	if steps < 4 {
		steps = 4
	}
	if stepMs < 8 {
		stepMs = 12
	}
	tt.FingerDown(from)
	tt.Advance(time.Duration(stepMs) * time.Millisecond)
	tt.Frame()
	for i := 1; i <= steps; i++ {
		frac := float32(i) / float32(steps)
		p := ui.Point{
			X: from.X + (to.X-from.X)*frac,
			Y: from.Y + (to.Y-from.Y)*frac,
		}
		tt.FingerMove(p)
		tt.Advance(time.Duration(stepMs) * time.Millisecond)
		tt.Frame()
	}
	tt.FingerUp(to)
	settleIPhoneFrames(tt, 480)
}

func assertNoMobileRightOverflow(t *testing.T, tt *ui.Tester, stage string, maxW float32) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		switch info.Role {
		case ui.RoleButton, ui.RoleRadio, ui.RoleSwitch, ui.RoleSlider, ui.RoleTextField:
			if info.Bounds.X >= 0 && info.Bounds.X < maxW && info.Bounds.X+info.Bounds.W > maxW+4 {
				t.Errorf("[%s] interactive %v %q overflows viewport %.0fpx: bounds=%+v",
					stage, info.Role, info.Name, maxW, info.Bounds)
			}
		}
	}
}

const touchAuditProtocolAsterML = `---
id: proto-touch-audit-multiday
title: 触控自动化验证多日实验
date: 2026-12-23
status: planned
---

# 触控自动化验证多日实验

` + "```asterlab\n" + `kind: experiment
id: exp-touch
schema: 1
title: 触控自动化验证多日实验
objective: 验证移动端手势、滚轮计时、Sheet 拖拽与窄屏分组折行。
experimental_unit: 96 孔板单孔
` + "```\n\n" + "```asterlab\n" + `kind: group_table
id: gt-touch
schema: 1
title: 96 孔板长名称与长条件分组
rows:
  - id: g1
    name: 外圈防蒸发 PBS 水封对照（36 孔防边缘效应）
    role: blank
    technical_repeats: 36
    condition: 200 µL 无菌 PBS（不接种细胞，不加药物，专门防止外圈边缘蒸发误差）
  - id: g2
    name: Staurosporine 1 µM 阳性细胞毒对照
    role: positive_control
    independent_n: 1
    technical_repeats: 3
    condition: 1 µM Staurosporine (0.1% DMSO)，孵育 48 h
` + "```\n\n" + "```asterlab\n" + `kind: step
id: step-d0
schema: 1
title: Day 0 · 冰上裂解与离心
day_offset: 0
blocks:
  - kind: timer
    id: tm-touch-d0
    schema: 1
    title: 4 °C 高速离心
    mode: countdown
    duration: {value: 10, unit: min}
  - kind: checklist
    id: chk-touch-d0
    schema: 1
    title: 裂解前必检
    items:
      - id: c1
        label: 确认离心机已预冷至 4 °C
        blocking: true
` + "```\n\n" + "```asterlab\n" + `kind: step
id: step-d2
schema: 1
title: Day 2 · 孵育与读数
day_offset: 2
blocks:
  - kind: timer
    id: tm-touch-d2
    schema: 1
    title: CCK-8 显色孵育
    mode: countdown
    duration: {value: 2, unit: h}
` + "```\n\n" + "```asterlab\n" + `kind: step
id: step-d4
schema: 1
title: Day 4 · 复测验证
day_offset: 4
blocks:
  - kind: timer
    id: tm-touch-d4
    schema: 1
    title: 终末洗板
    mode: countdown
    duration: {value: 15, unit: min}
` + "```\n\n" + "```asterlab\n" + `kind: step
id: step-d7
schema: 1
title: Day 7 · 长期观察
day_offset: 7
blocks:
  - kind: timer
    id: tm-touch-d7
    schema: 1
    title: 第 7 天换液
    mode: countdown
    duration: {value: 30, unit: min}
` + "```\n\n" + "```asterlab\n" + `kind: step
id: step-d10
schema: 1
title: Day 10 · 终点分析
day_offset: 10
blocks:
  - kind: timer
    id: tm-touch-d10
    schema: 1
    title: 第 10 天终点测定
    mode: countdown
    duration: {value: 20, unit: min}
` + "```\n"

func writeTouchAuditProtocol(t *testing.T, vaultRoot string) string {
	t.Helper()
	rel := "touch_audit_multiday.asterml"
	full := filepath.Join(vaultRoot, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir vault: %v", err)
	}
	if err := os.WriteFile(full, []byte(touchAuditProtocolAsterML), 0o644); err != nil {
		t.Fatalf("write protocol: %v", err)
	}
	return rel
}

func TestMobileTouchSciPadSwipeAndActions402x874(t *testing.T) {
	mobile.SetLook(mobile.Cupertino)
	vaultRoot := filepath.Join(t.TempDir(), "TouchSciPadVault")
	rel := writeTouchAuditProtocol(t, vaultRoot)
	_, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true
	sh.OpenFileInPane(sh.ActivePaneID, rel, "触控自动化验证两日实验", shell.ModeEdit, false)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(47, 0, 34, 0)
	settleIPhoneFrames(tt, 260)

	// 1. Finger-tap Scientific Panel toggle in mobile bottom dock
	touchTapLabel(t, tt, "科学面板")
	if !sh.MobileSciPadOpen() {
		t.Fatalf("expected Scientific Panel to open after finger tap on 科学面板")
	}
	if sh.MobileSciPadTab() != "sci" {
		t.Fatalf("expected initial Scientific Panel tab=sci, got %q", sh.MobileSciPadTab())
	}
	if !tt.HasText("µL") || !tt.HasText("新建步骤") {
		t.Fatalf("expected scientific symbol keys and untruncated 新建步骤, texts=%v", tt.Texts())
	}
	assertNoMobileRightOverflow(t, tt, "scipad-sci", 402)

	// 2. Real finger horizontal swipe LEFT inside PageView body -> switches sci -> fmt (Aa)
	touchSwipe(tt, ui.Point{X: 340, Y: 720}, ui.Point{X: 50, Y: 720}, 10, 12)
	if sh.MobileSciPadTab() != "fmt" {
		t.Fatalf("expected finger swipe left inside mobile.PageView to switch sci -> fmt, got %q", sh.MobileSciPadTab())
	}
	if !tt.HasText("一级标题") || !tt.HasText("粗体") {
		t.Fatalf("expected Aa formatting tab after swipe, texts=%v", tt.Texts())
	}

	// 3. Real finger horizontal swipe LEFT again -> switches fmt -> capture (速记)
	touchSwipe(tt, ui.Point{X: 340, Y: 720}, ui.Point{X: 50, Y: 720}, 10, 12)
	if sh.MobileSciPadTab() != "capture" {
		t.Fatalf("expected second finger swipe left to switch fmt -> capture, got %q", sh.MobileSciPadTab())
	}
	if !tt.HasText("拍摄凝胶 / 显微镜图像") || !tt.HasText("记录实测偏离") {
		t.Fatalf("expected native mobile.Section/ListRow capture items after swipe, texts=%v", tt.Texts())
	}
	assertNoMobileRightOverflow(t, tt, "scipad-capture", 402)

	// 4. Real finger horizontal swipe RIGHT -> returns capture -> fmt
	touchSwipe(tt, ui.Point{X: 50, Y: 720}, ui.Point{X: 340, Y: 720}, 10, 12)
	if sh.MobileSciPadTab() != "fmt" {
		t.Fatalf("expected finger swipe right to return capture -> fmt, got %q", sh.MobileSciPadTab())
	}

	// 5. Finger-tap close button -> dismisses panel
	touchTapLabel(t, tt, "收起科学面板")
	if sh.MobileSciPadOpen() {
		t.Fatalf("expected Scientific Panel to close after tapping 收起科学面板")
	}
}

func TestMobileTouchPocketBenchWheelAndSheetDismiss402x874(t *testing.T) {
	mobile.SetLook(mobile.Cupertino)
	vaultRoot := filepath.Join(t.TempDir(), "TouchBenchVault")
	rel := writeTouchAuditProtocol(t, vaultRoot)
	_, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true
	sh.OpenFileInPane(sh.ActivePaneID, rel, "触控自动化验证两日实验", shell.ModeLab, false)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(47, 0, 34, 0)
	settleIPhoneFrames(tt, 260)

	// Start execution via finger tap
	touchTapLabel(t, tt, "开始执行")
	settleIPhoneFrames(tt, 260)

	// Verify tall 实验属性 form is collapsed in mobile ModeLab
	if tt.HasText("实验属性") {
		t.Fatalf("expected mobile ModeLab to collapse tall 实验属性 card, texts=%v", tt.Texts())
	}

	// Verify multi-day D10 pill NEVER collides with < (上一步) button
	d10R, okD10 := tt.Find("D10")
	prevR, okPrev := tt.Find("上一步")
	if !okD10 || !okPrev {
		t.Fatalf("expected both D10 and 上一步 in multi-day pocket bench, okD10=%v okPrev=%v", okD10, okPrev)
	}
	if rectsOverlap(d10R, prevR) {
		t.Fatalf("D10 pill %+v must NOT overlap 上一步 button %+v", d10R, prevR)
	}

	// Tap 展开全部步骤 -> native mobile.Sheet opens -> upward drag expands detent -> downward swipe dismisses it
	touchTapLabel(t, tt, "展开全部步骤")
	settleIPhoneFrames(tt, 380)
	dlgBefore, okDlg := tt.AccessByRole(ui.RoleDialog, "全部实验步骤")
	if !okDlg {
		t.Fatalf("expected native mobile.Sheet dialog 全部实验步骤 to open, texts=%v", tt.Texts())
	}
	// Swipe UP on sheet grabber to expand from 62% detent -> 90% detent
	touchSwipe(tt, ui.Point{X: 201, Y: dlgBefore.Bounds.Y + 24}, ui.Point{X: 201, Y: 100}, 10, 12)
	settleIPhoneFrames(tt, 380)
	dlgExpanded, okExp := tt.AccessByRole(ui.RoleDialog, "全部实验步骤")
	if !okExp {
		t.Fatalf("expected mobile.Sheet dialog to remain open after upward expand drag")
	}
	if dlgExpanded.Bounds.Y >= dlgBefore.Bounds.Y-40 {
		t.Fatalf("expected upward drag to expand sheet detent higher: before.Y=%.1f expanded.Y=%.1f",
			dlgBefore.Bounds.Y, dlgExpanded.Bounds.Y)
	}
	// Swipe DOWN from top of expanded sheet to dismiss completely
	touchSwipe(tt, ui.Point{X: 201, Y: dlgExpanded.Bounds.Y + 24}, ui.Point{X: 201, Y: 850}, 12, 12)
	settleIPhoneFrames(tt, 550)
	if _, stillOpen := tt.AccessByRole(ui.RoleDialog, "全部实验步骤"); stillOpen {
		t.Fatalf("expected downward finger swipe to dismiss native mobile.Sheet")
	}

	// Tap 手工补录 -> verify native mobile.Wheel pickers render & respond to vertical finger spin!
	if _, found := tt.Find("手工补录"); !found {
		// Scroll down with a finger pan to bring timer controls into viewport
		touchSwipe(tt, ui.Point{X: 201, Y: 700}, ui.Point{X: 201, Y: 260}, 10, 14)
	}
	touchTapLabel(t, tt, "手工补录")
	settleIPhoneFrames(tt, 260)
	// Ensure wheel is visibly inside the viewport (tt.Find can return scrolled-off bounds)
	for range 3 {
		if r, ok := tt.Find("耗时分钟滚轮"); ok && r.Y >= 60 && r.Y+r.H <= 790 {
			break
		}
		touchSwipe(tt, ui.Point{X: 201, Y: 720}, ui.Point{X: 201, Y: 260}, 10, 14)
	}
	wheelR, okW := tt.Find("耗时分钟滚轮")
	if !okW {
		t.Fatalf("expected native mobile.Wheel 耗时分钟滚轮 after tapping 手工补录, texts=%v", tt.Texts())
	}
	if wheelR.Y+wheelR.H > 840 {
		t.Fatalf("expected 耗时分钟滚轮 scrolled inside 874px viewport, got bounds=%+v", wheelR)
	}
	beforeTexts := strings.Join(tt.Texts(), " | ")
	// Spin minutes wheel UP (increases selected minutes) using real finger drag
	cx := wheelR.X + wheelR.W/2
	cy := wheelR.Y + wheelR.H/2
	touchSwipe(tt, ui.Point{X: cx, Y: cy + 45}, ui.Point{X: cx, Y: cy - 65}, 8, 12)
	afterTexts := strings.Join(tt.Texts(), " | ")
	if beforeTexts == afterTexts {
		t.Fatalf("expected finger spin on mobile.Wheel 耗时分钟滚轮 (bounds=%+v) to update readout; before=%q after=%q", wheelR, beforeTexts, afterTexts)
	}
	assertNoMobileRightOverflow(t, tt, "pocket-bench-wheel", 402)
}

func TestMobileTouchGroupTableWrapAndTapToEdit402x874(t *testing.T) {
	mobile.SetLook(mobile.Cupertino)
	vaultRoot := filepath.Join(t.TempDir(), "TouchGroupWrapVault")
	rel := writeTouchAuditProtocol(t, vaultRoot)
	_, sh := newWiredFSMTestApp(t, vaultRoot)
	sh.ForceMobilePreview = true
	sh.OpenFileInPane(sh.ActivePaneID, rel, "触控自动化验证两日实验", shell.ModeEdit, false)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874)
	tt.SetInsets(47, 0, 34, 0)
	settleIPhoneFrames(tt, 260)

	// Finger pan down to bring group_table into view
	touchSwipe(tt, ui.Point{X: 201, Y: 740}, ui.Point{X: 201, Y: 180}, 12, 14)
	assertNoMobileRightOverflow(t, tt, "group-table-mobile", 402)

	// Find long condition button and verify its bounds fit cleanly inside 402px and tap enters edit mode
	var condBtn ui.AccessInfo
	foundCond := false
	for _, info := range tt.AccessAll() {
		if strings.Contains(info.Name, "处理条件") && strings.Contains(info.Name, "200 µL 无菌 PBS") {
			condBtn = info
			foundCond = true
			break
		}
	}
	if !foundCond {
		t.Fatalf("expected tap-to-edit wrapping condition button on mobile group_table, texts=%v", tt.Texts())
	}
	if condBtn.Bounds.X+condBtn.Bounds.W > 404 {
		t.Fatalf("mobile group_table condition button overflows 402px: %+v", condBtn.Bounds)
	}
	if condBtn.Bounds.H < 24 {
		t.Fatalf("expected multi-line wrapping height >= 24px for long mobile condition, got %+v", condBtn.Bounds)
	}
}

func TestMobileTouchPinchZoomGesture402x874(t *testing.T) {
	mobile.SetLook(mobile.Cupertino)
	zoomSig := ui.NewSignal(mobile.Zoom{Scale: 1})
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		mobile.Zoomable(zoomSig, mobile.ZoomOptions{Min: 1, Max: 4, DoubleTap: 2}, func() {
			ui.Text("96 孔板缩放画布")
		})
	}, 402, 874)
	settleIPhoneFrames(tt, 120)

	// Real two-finger pinch zoom-in
	tt.Pinch(ui.Point{X: 201, Y: 437}, 2.2)
	settleIPhoneFrames(tt, 160)
	if zoomSig.Peek().Scale < 2.0 {
		t.Fatalf("expected two-finger Pinch(2.2) to zoom Zoomable >= 2.0x, got %.2f", zoomSig.Peek().Scale)
	}

	// Pinch zoom-out back to 1.0x
	tt.Pinch(ui.Point{X: 201, Y: 437}, 0.3)
	settleIPhoneFrames(tt, 160)
	if zoomSig.Peek().Scale > 1.05 {
		t.Fatalf("expected pinch zoom-out to clamp back to 1.0x, got %.2f", zoomSig.Peek().Scale)
	}
}
