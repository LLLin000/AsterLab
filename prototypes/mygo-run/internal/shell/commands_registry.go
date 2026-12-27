package shell

import (
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/uikit/kit"
)

// PushToast enqueues a restrained non-blocking top-right dark pill notification
// onto MyGo's unified native toast viewport (components.Toasts / c.AddToast)
// while keeping s.Toasts populated for headless unit-test inspection.
// Safe to call from any goroutine: off-UI calls automatically marshal via c.Post.
func (s *Shell) PushToast(t kit.Toast) {
	if s == nil {
		return
	}
	if s.Toasts == nil {
		s.Toasts = kit.NewToastQueue()
	}
	if t.Tone == kit.ToastDanger && strings.TrimSpace(t.Message) == ErrInsertPendingApproval.Error() {
		t.Tone = kit.ToastInfo
	}
	if t.Duration <= 0 {
		t.Duration = 3500 * time.Millisecond
	}
	id := s.Toasts.Push(t)

	cur := currentUIContext()
	c := cur
	if c == nil {
		c = s.hostCtx
	}
	if c == nil {
		return
	}
	tone := "info"
	switch t.Tone {
	case kit.ToastSuccess:
		tone = "success"
	case kit.ToastWarning:
		tone = "warning"
	case kit.ToastDanger:
		tone = "error"
	}
	action := t.UndoLabel
	if action == "" && t.OnUndo != nil {
		action = "撤销"
	}
	var onAction func()
	if t.OnUndo != nil {
		fn := t.OnUndo
		onAction = func() {
			s.Toasts.Dismiss(id)
			fn()
			s.Invalidate()
		}
	}
	uiToast := ui.Toast{
		ID:       id,
		Title:    t.Message,
		Type:     tone,
		Timeout:  t.Duration,
		Action:   action,
		OnAction: onAction,
	}
	if cur != nil {
		c.AddToast(uiToast)
		return
	}
	c.Post(func() {
		c.AddToast(uiToast)
	})
}

func (s *Shell) activeCommandContext() kit.CommandContext {
	tab := s.ActiveTab()
	activePage := ""
	isFile := false
	modeLab := false
	modeSource := false
	if tab != nil {
		switch tab.Kind {
		case TabHome:
			activePage = "home"
		case TabCalendar:
			activePage = "calendar"
		case TabPantry, TabWorkbench:
			activePage = "pantry"
		case TabGallery:
			activePage = "gallery"
		case TabChat:
			activePage = "chat"
		case TabFile:
			activePage = "file"
			isFile = true
			modeLab = tab.Mode == ModeLab
			modeSource = tab.Mode == ModeSource
		}
	}
	return kit.CommandContext{
		ModalOpen:        s.Layers.HasOpen(),
		ActivePage:       activePage,
		IsFileTab:        isFile,
		ModeLab:          modeLab,
		ModeSource:       modeSource,
		TextInputFocused: false,
	}
}

// ensureCommandRegistry keeps the single-source VS Code/Zed-style CommandRegistry synchronized
// with hotkeys, command palette entries, and `when` context rules.
func (s *Shell) ensureCommandRegistry() *kit.CommandRegistry {
	if s == nil {
		return nil
	}
	if s.Commands == nil {
		s.Commands = kit.NewCommandRegistry()
	}
	s.Commands.SetOverrides(s.Hotkeys)

	specs := []kit.CommandSpec{
		{
			ID: "vault.new_exp", Title: "新建实验", Subtitle: "新建空白实验笔记（不自动排期）",
			Category: "导航", DefaultShortcut: "Ctrl+N", Icon: lucide.Plus(),
			Run: func() { s.triggerCreateBlankExperiment() },
		},
		{
			ID: "nav.home", Title: "回到主页", Subtitle: "查看今日议程、固定入口与台面工具",
			Category: "导航", Icon: lucide.House(),
			Run: func() { s.OpenHomeTab() },
		},
		{
			ID: "nav.global_search", Title: "全库全文搜索", Subtitle: "跨所有实验笔记、步骤、配方与试剂编号全文检索",
			Category: "导航", DefaultShortcut: "Ctrl+Shift+F", Icon: lucide.Search(),
			Run: func() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			},
		},
		{
			ID: "nav.right_drawer", Title: "打开 / 收起右侧步骤大纲与速算抽屉", Subtitle: "查看当前实验步骤大纲、动物房检查器或稀释速算器",
			Category: "工作区", DefaultShortcut: "Ctrl+Shift+R", Icon: lucide.PanelRight(),
			Run: func() { s.ToggleRightDrawer() },
		},
		{
			ID: "pane.split_right", Title: "向右分屏打开当前标签页", Subtitle: "并排对照两份实验、同一实验的不同区域或储藏室",
			Category: "工作区", DefaultShortcut: "Ctrl+\\", Icon: lucide.Columns2(),
			Run: func() { s.ToggleSplit() },
		},
		{
			ID: "nav.calendar", Title: "切换到实验日程", Subtitle: "查看月/周实验安排与排期",
			Category: "导航", DefaultShortcut: "Ctrl+1", Icon: lucide.CalendarDays(),
			Run: func() { s.OpenCalendarTab() },
		},
		{
			ID: "nav.pantry", Title: "打开储藏室与动物房", Subtitle: "管理冰箱货架、冻存盒孔位、试剂库存与实验动物笼卡",
			Category: "导航", Icon: lucide.FlaskConical(),
			Run: func() { s.OpenPantryTab() },
		},
		{
			ID: "doc.toggle_mode", Title: "切换编辑 / 实验操作模式", Subtitle: "在结构编辑与实时实验记录态间无损切换",
			Category: "编辑器", DefaultShortcut: "Ctrl+E", Icon: lucide.FlaskConical(),
			When: func(ctx kit.CommandContext) bool {
				return ctx.IsFileTab && !ctx.ModalOpen && s.CanToggleNoteMode(s.ActiveTab())
			},
			Run: func() {
				s.ToggleActiveNoteMode()
			},
		},
		{
			ID: "app.settings", Title: "打开设置", Subtitle: "配置外观主题、界面密度、快捷键与更新",
			Category: "系统", DefaultShortcut: "Ctrl+,", Icon: lucide.Settings(),
			Run: func() { s.VaultSettingsOpen = true },
		},
	}
	for _, sp := range specs {
		s.Commands.Register(sp)
	}
	return s.Commands
}

func (s *Shell) isDeleteFolderDialogOpen() bool {
	if s == nil {
		return false
	}
	folderDeleteMu.Lock()
	defer folderDeleteMu.Unlock()
	st, ok := folderDeleteStates[s]
	return ok && st != nil && st.open
}

func (s *Shell) registerShellOverlays() {
	if s == nil {
		return
	}
	s.Layers.BeginFrame()
	s.Layers.Register("welcome", s.WelcomeOpen, func() { s.WelcomeOpen = false })
	s.Layers.Register("vault-launcher", s.VaultLauncherOpen, func() { s.VaultLauncherOpen = false })
	s.Layers.Register("feedback", s.FeedbackOpen, func() { s.FeedbackOpen = false })
	s.Layers.Register("vault-settings", s.VaultSettingsOpen, func() { s.VaultSettingsOpen = false })
	s.Layers.Register("global-search", s.GlobalSearchOpen, func() { s.GlobalSearchOpen = false })
	s.Layers.Register("command-palette", s.PaletteOpen, func() { s.PaletteOpen = false })
	s.Layers.Register("new-folder-dialog", s.newFolderDialogOpen, func() {
		s.newFolderDialogOpen = false
		if s.pool != nil {
			s.pool.Bool("vault-new-folder-open", &s.newFolderDialogOpen).Set(false)
		}
	})
	s.Layers.Register("delete-folder-dialog", s.isDeleteFolderDialogOpen(), func() {
		s.cancelPendingDeleteFolder()
	})
	s.Layers.Register("spotlight-tour", s.TourOpen, func() {
		s.TourOpen = false
		s.syncTourRightDrawer()
	})
}
