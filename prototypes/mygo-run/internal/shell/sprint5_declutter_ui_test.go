package shell

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestSprint5SettingsLANDeclutterAndAdvancedDisclosure(t *testing.T) {
	s := &Shell{
		TodayDate:         "2026-12-24",
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "sync"},
		SyncSettings: SyncSettings{
			Provider:            SyncProviderLAN,
			LANHostRunning:      true,
			LANHostAddr:         "https://192.168.1.42:8443",
			LANPairingCode:      "355249",
			LANPairingQRMatrix:  sampleQRMatrix(25),
			LANPairingExpiresAt: "13:05",
			LANTLSFingerprint:   "abcdef0123456789fedcba9876543210",
			LANAdapterCandidates: []LANAdapterOption{
				{Name: "WLAN", IP: "192.168.1.42", Preferred: true},
				{Name: "VirtualBox", IP: "192.168.56.1", Preferred: false},
			},
		},
	}

	tt := renderThemeViewport(s.RenderSplitView, false, 1280, 800)
	tt.Frame()
	advanceMobileFrames(tt, 200*time.Millisecond)

	// Filler tagline removed.
	if tt.HasText("0 账号 · 局域网加密直连 · 私钥不出设备") {
		t.Fatalf("filler tagline must be removed; texts=%q", tt.Texts())
	}
	// No duplicate "Beta" inside cloud sync title ("云同步（Beta）" + "Beta" pill).
	if tt.HasText("云同步（Beta）") {
		t.Fatalf("duplicate Beta label in 云同步（Beta） must be simplified to 云同步 + single Beta pill")
	}
	if !tt.HasText("云同步") || !tt.HasText("Beta") {
		t.Fatalf("expected 云同步 + single Beta pill; texts=%q", tt.Texts())
	}

	// Minimal pairing card shows code + compact 刷新.
	for _, want := range []string{"6 位配对码", "355 249", "刷新", "高级连接信息"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on clean LAN card; texts=%q", want, tt.Texts())
		}
	}

	// Technical details MUST be hidden under collapsed 高级连接信息 by default.
	for _, hidden := range []string{"https://192.168.1.42:8443", "SHA-256: abcdef01…543210", "复制地址", "网卡"} {
		if tt.HasText(hidden) {
			t.Fatalf("expected %q collapsed by default under 高级连接信息; texts=%q", hidden, tt.Texts())
		}
	}

	// Expanding 高级连接信息 reveals address, copy button, NIC selector, and SHA-256 fingerprint.
	if !scrollSettingsUntilFound(tt, "高级连接信息", 1280, 800) {
		t.Fatalf("could not find 高级连接信息")
	}
	if err := tt.Click("高级连接信息"); err != nil {
		t.Fatalf("click 高级连接信息: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"https://192.168.1.42:8443", "SHA-256: abcdef01…543210", "复制地址", "网卡"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q visible after expanding 高级连接信息; texts=%q", want, tt.Texts())
		}
	}
}

func TestSprint5SettingsTemplateFolderSetting(t *testing.T) {
	var seeded int
	var setFolder string
	s := &Shell{
		TodayDate:         "2026-12-24",
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "vault"},
		TemplateFolder:    "templates",
		OnSetTemplateFolder: func(folderRel string) {
			setFolder = folderRel
		},
		OnSeedDefaultTemplates: func() {
			seeded++
		},
	}

	tt := renderThemeViewport(s.RenderSplitView, false, 1280, 800)
	tt.Frame()
	advanceMobileFrames(tt, 200*time.Millisecond)

	if !scrollSettingsUntilFound(tt, "模板文件夹位置", 1280, 800) {
		t.Fatalf("expected 模板文件夹位置 setting row under 文件与库; texts=%q", tt.Texts())
	}
	if !scrollSettingsUntilFound(tt, "导入常用模板", 1280, 800) {
		t.Fatalf("expected 导入常用模板 action button; texts=%q", tt.Texts())
	}
	if err := tt.Click("导入常用模板"); err != nil {
		t.Fatalf("click 导入常用模板: %v", err)
	}
	tt.Frame()
	if seeded != 1 {
		t.Fatalf("expected OnSeedDefaultTemplates called once, got %d", seeded)
	}
	_ = setFolder
}

func TestSprint5HomeNoDuplicateTodayLabelNoOverdueTodayAndDesktopVivarium(t *testing.T) {
	s := &Shell{
		TodayDate: "2026-12-24",
		HomeDate:  "2026-12-24",
		Experiments: []ExperimentItem{
			{ID: "e-today-run", FilePath: "exp/today.asterml", Title: "今日进行中实验", Date: "2026-12-24", Stage: StageInProgress},
			{ID: "e-old-run", FilePath: "exp/old.asterml", Title: "昨日逾期实验", Date: "2026-12-23", Stage: StageInProgress},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			OverdueIncomplete: []vault.AgendaEntry{
				{RelPath: "exp/today.asterml", DocTitle: "今日进行中实验", DocDate: "2026-12-24", Stage: string(StageInProgress)},
			},
			TodayActions: []vault.AgendaEntry{
				{RelPath: "exp/planned.asterml", DocTitle: "未开始批1", DocDate: "2026-12-24", Stage: string(StageDraft)},
				{RelPath: "exp/today.asterml", DocTitle: "今日进行中实验", DocDate: "2026-12-24", Stage: string(StageInProgress)},
			},
		},
	}

	// Verify resolveHomeAgenda excludes today's DocDate from OverdueIncomplete.
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local)
	ag := s.resolveHomeAgenda(now, now)
	for _, ov := range ag.OverdueIncomplete {
		if ov.DocDate >= "2026-12-24" {
			t.Fatalf("today's in_progress item must NOT appear in OverdueIncomplete: %+v", ov)
		}
	}

	// Verify selectHomeResumeCandidate avoids duplicate 今日待办/今日待办 and prefers active over draft.
	todayOnlyAg := vault.DayAgendaProjection{
		TargetDate: "2026-12-24",
		DateActions: []vault.AgendaEntry{
			{RelPath: "exp/planned.asterml", DocTitle: "未开始批1", DocDate: "2026-12-24", Stage: string(StageDraft)},
			{RelPath: "exp/today.asterml", DocTitle: "今日进行中实验", DocDate: "2026-12-24", Stage: string(StageInProgress)},
		},
	}
	cand := selectHomeResumeCandidate(todayOnlyAg, todayOnlyAg, nil)
	if cand == nil {
		t.Fatalf("expected resume candidate")
	}
	if cand.Title != "今日进行中实验" {
		t.Fatalf("expected resume candidate to prefer in_progress over draft, got %+v", cand)
	}
	if cand.Meta == cand.Badge && cand.Badge != "" {
		t.Fatalf("duplicate Badge/Meta text detected: %+v", cand)
	}

	// Verify Desktop Home exposes 动物房 directly on toolbar in a single row.
	var wbTool, wbSub string
	s.OnOpenWorkbench = func(toolID, subTarget string) {
		wbTool, wbSub = toolID, subTarget
	}
	tt := render(s.RenderSplitView, 1360, 880)
	tt.Frame()
	tt.Frame()

	if !tt.HasText("动物房") {
		t.Fatalf("expected 动物房 quick-tool button directly on Desktop Home toolbar; texts=%q", tt.Texts())
	}
	plateBox, okP := tt.Find("孔板")
	vivBox, okV := tt.Find("动物房")
	if !okP || !okV || plateBox.Y != vivBox.Y {
		t.Fatalf("expected Desktop Home tool tiles on one horizontal row: plate=%+v(%v) viv=%+v(%v)", plateBox, okP, vivBox, okV)
	}
	if err := tt.Click("动物房"); err != nil {
		t.Fatalf("click desktop home 动物房: %v", err)
	}
	if wbTool != "pantry" || wbSub != "vivarium" {
		t.Fatalf("expected pantry:vivarium, got %s:%s", wbTool, wbSub)
	}
}

func TestSprint5RightDrawerTypoFixed(t *testing.T) {
	s := &Shell{
		TodayDate: "2026-12-24",
		RightOpen: true,
		RightTab:  1,
	}
	tt := render(s.RenderSplitView, 1280, 800)
	tt.Frame()

	if tt.HasText("配置总体积 (V₂)") || tt.HasText("配置总体积") {
		t.Fatalf("typo 配置总体积 must be fixed to 配制总体积; texts=%q", tt.Texts())
	}
	if !tt.HasText("配制总体积 (V₂)") {
		t.Fatalf("expected 配制总体积 (V₂) in dilution calc; texts=%q", tt.Texts())
	}

	// Switch to 摩尔称量 tab and verify typo fixed there too.
	if err := tt.Click("摩尔称量"); err != nil {
		t.Fatalf("click 摩尔称量: %v", err)
	}
	tt.Frame()
	if tt.HasText("配置总体积") {
		t.Fatalf("typo 配置总体积 still present in molar tab; texts=%q", tt.Texts())
	}
	if !tt.HasText("配制总体积") {
		t.Fatalf("expected 配制总体积 in molar calc; texts=%q", tt.Texts())
	}
}

func TestSprint5CalendarFiltersRoutineUndatedReagentsAndTruncatesResumePill(t *testing.T) {
	evs := []schedule.Event{
		{
			ID:      "reagent-buy-ordinary",
			Domain:  schedule.DomainReagent,
			Kind:    schedule.KindReagentPurchase,
			DateYMD: "2026-12-24",
			Title:   "购入 · 普通 PBS 缓冲液",
		},
		{
			ID:      "reagent-open-ordinary",
			Domain:  schedule.DomainReagent,
			Kind:    schedule.KindReagentOpened,
			DateYMD: "2026-12-24",
			Title:   "开封 · 普通 PBS 缓冲液",
		},
		{
			ID:      "reagent-exp-real",
			Domain:  schedule.DomainReagent,
			Kind:    schedule.KindReagentExpirySoon,
			DateYMD: "2026-12-24",
			Title:   "临期 (3天) · 血清批次 A",
		},
		{
			ID:       "reagent-buy-harv-1",
			Domain:   schedule.DomainReagent,
			Kind:     schedule.KindReagentPurchase,
			DateYMD:  "2026-12-24",
			Title:    "购入 · C-01 #1 · 海马",
			SourceID: "harv-1",
		},
	}
	filtered := filterCalendarDisplayEvents(evs)
	if len(filtered) != 2 {
		t.Fatalf("expected only explicit expiry + harvest cryo events kept, got %+v", filtered)
	}
	for _, ev := range filtered {
		if strings.Contains(ev.Title, "普通 PBS") {
			t.Fatalf("routine undated reagent event must be filtered out: %+v", ev)
		}
	}

	// Mobile calendar resume pill must stay strictly inside 402px viewport card width.
	s := &Shell{
		TodayDate:          "2026-12-24",
		SelectedDate:       "2026-12-24",
		CalendarCursor:     "2026-12-24",
		ForceMobilePreview: true,
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{RelPath: "exp/unstarted.asterml", DocTitle: "批1", Stage: string(StageDraft)},
				{RelPath: "exp/long.asterml", DocTitle: "超长名称正在进行的细胞毒性筛选与流式检测实验记录", Stage: string(StageInProgress)},
			},
		},
	}
	tt := ui.NewTesterWith(func() {
		s.withHost(func() {
			tok := theme.GetTokens(ui.Current().Theme())
			s.renderTodayAgendaStrip(tok)
		})
	}, 402, 874, ui.TesterOptions{})
	tt.Frame()
	if tt.HasText("继续运行：批1") {
		t.Fatalf("resume CTA must target running/in_progress experiment, not unstarted 批1")
	}
	btnRect, ok := tt.Find("继续运行：超长名称正在进行的细胞毒性筛选与流式检测实验记录")
	if !ok {
		t.Fatalf("expected running resume button; texts=%q", tt.Texts())
	}
	if btnRect.X+btnRect.W > 402.5 {
		t.Fatalf("mobile calendar resume button overflows right viewport edge: rect=%+v", btnRect)
	}
}

func TestSprint5TabsOverflowHelperAndMobileTopReserve(t *testing.T) {
	pane := &PaneNode{
		ID: "pane-root",
		Tabs: []WorkspaceTab{
			{ID: "home", Kind: TabHome, Title: "主页", Pinned: true},
			{ID: "t1", Kind: TabFile, Title: "Exp 1"},
			{ID: "t2", Kind: TabFile, Title: "Exp 2"},
			{ID: "t3", Kind: TabFile, Title: "Exp 3"},
			{ID: "t4", Kind: TabFile, Title: "Exp 4"},
		},
	}
	if ShouldShowTabOverflow(pane) {
		t.Fatalf("expected no overflow at exactly 5 tabs")
	}
	pane.Tabs = append(pane.Tabs, WorkspaceTab{ID: "t5", Kind: TabFile, Title: "Exp 5"})
	if !ShouldShowTabOverflow(pane) {
		t.Fatalf("expected overflow at 6 tabs (>5)")
	}
	if got := len(OverflowTabsList(pane)); got != 6 {
		t.Fatalf("expected 6 tabs in overflow list, got %d", got)
	}

	s := &Shell{ForceMobilePreview: true}
	var reserve float32
	tt := ui.NewTesterWith(func() {
		s.withHost(func() {
			reserve = s.MobileTopReserve()
		})
	}, 402, 874, ui.TesterOptions{})
	tt.Frame()
	if reserve > 0 && reserve < 56 {
		t.Fatalf("expected MobileTopReserve >= 56 when LiquidGlass is active, got %.1f", reserve)
	}
}
