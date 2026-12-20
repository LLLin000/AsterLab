package shell

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestVaultLauncherDialogOpenAndCloseWithoutPanic(t *testing.T) {
	s := &Shell{
		TodayDate:             "2026-11-24",
		SelectedDate:          "2026-11-24",
		VaultPathInput:        `D:\L\AsterLab`,
		VaultLauncherOpen:     true,
		VaultLauncherName:     "MyLab",
		VaultLauncherParent:   `D:\`,
		VaultLauncherSeedDemo: true,
		RecentVaults: []RecentVaultEntry{
			{Name: "AsterLab", Path: `D:\L\AsterLab`, Active: true},
		},
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.renderVaultLauncherDialog()
		})
	}, 1280, 820)

	for i := 0; i < 6; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}
	if !tt.HasText("新建本地实验库") || !tt.HasText("打开已有文件夹…") {
		t.Fatalf("expected Vault Launcher cards, got texts: %q", tt.Texts())
	}

	// Close launcher via Escape / state toggle and tick through exit animation
	s.VaultLauncherOpen = false
	for i := 0; i < 12; i++ {
		tt.Frame()
		tt.Advance(30 * time.Millisecond)
	}
}

func TestVaultLauncherCloseDismissOnceAndSandboxDoesNotDismiss(t *testing.T) {
	// 1. Clicking the X close button must fire OnDismissVaultLauncher exactly once.
	dismissCount := 0
	s := &Shell{
		TodayDate:             "2026-11-24",
		SelectedDate:          "2026-11-24",
		VaultPathInput:        `D:\L\AsterLab`,
		VaultLauncherOpen:     true,
		VaultLauncherName:     "MyLab",
		VaultLauncherParent:   `D:\`,
		VaultLauncherSeedDemo: true,
		OnDismissVaultLauncher: func() {
			dismissCount++
		},
	}

	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s.renderVaultLauncherDialog()
		})
	}, 1280, 820)
	for i := 0; i < 4; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}

	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭: %v", err)
	}
	for i := 0; i < 6; i++ {
		tt.Frame()
		tt.Advance(40 * time.Millisecond)
	}
	if s.VaultLauncherOpen {
		t.Fatalf("expected VaultLauncherOpen=false after clicking close button")
	}
	if dismissCount != 1 {
		t.Fatalf("expected OnDismissVaultLauncher to fire exactly 1 time on close, got %d", dismissCount)
	}

	// 2. Clicking "进入临时体验库" must invoke OnOpenSandboxVault and NEVER fire OnDismissVaultLauncher.
	sandboxCount := 0
	dismissCount = 0
	s2 := &Shell{
		TodayDate:             "2026-11-24",
		SelectedDate:          "2026-11-24",
		VaultPathInput:        `D:\L\AsterLab`,
		VaultLauncherOpen:     true,
		VaultLauncherName:     "MyLab",
		VaultLauncherParent:   `D:\`,
		VaultLauncherSeedDemo: true,
		OnOpenSandboxVault: func() {
			sandboxCount++
		},
		OnDismissVaultLauncher: func() {
			dismissCount++
		},
	}

	tt2 := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			s2.renderVaultLauncherDialog()
		})
	}, 1280, 820)
	for i := 0; i < 4; i++ {
		tt2.Frame()
		tt2.Advance(40 * time.Millisecond)
	}

	if err := tt2.Click("进入临时体验库"); err != nil {
		t.Fatalf("click 进入临时体验库: %v", err)
	}
	for i := 0; i < 6; i++ {
		tt2.Frame()
		tt2.Advance(40 * time.Millisecond)
	}
	if s2.VaultLauncherOpen {
		t.Fatalf("expected VaultLauncherOpen=false after clicking sandbox button")
	}
	if sandboxCount != 1 {
		t.Fatalf("expected OnOpenSandboxVault to fire 1 time, got %d", sandboxCount)
	}
	if dismissCount != 0 {
		t.Fatalf("expected OnDismissVaultLauncher NOT to fire when entering sandbox vault, got %d", dismissCount)
	}
}
