package shell

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"

	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/agent"
	"github.com/egoist/mygo/ui"
)

type stubHarnessBridge struct {
	pantryItems   []runs.PantryItem
	pantryBoxes   []tools.PantryBox
	cages         []tools.VivariumCage
	galleryItems  []scicamera.GalleryItem
	selVivarium   []string
	selPantry     []string
	selGallery    []string
}

func (b *stubHarnessBridge) NotifyDomainMutated(...string)                             {}
func (b *stubHarnessBridge) HandleWorkspaceURI(string) error                           { return nil }
func (b *stubHarnessBridge) ListVivariumCages() ([]tools.VivariumCage, error)          { return b.cages, nil }
func (b *stubHarnessBridge) SaveVivariumCages([]tools.VivariumCage) error              { return nil }
func (b *stubHarnessBridge) UpsertVivariumCage(c tools.VivariumCage) (tools.VivariumCage, error) { return c, nil }
func (b *stubHarnessBridge) DeleteVivariumCage(string) error                           { return nil }
func (b *stubHarnessBridge) SplitVivariumCage(string, int, int) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (b *stubHarnessBridge) PlanGB14925BatchCages(tools.VivariumCage, int, bool) (vivarium.BatchCagePlan, []tools.VivariumCage, error) {
	return vivarium.BatchCagePlan{}, nil, nil
}
func (b *stubHarnessBridge) RecordVivariumWeigh(string, map[int]float64, float64, string) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (b *stubHarnessBridge) RecordVivariumAttrition(string, vivarium.AttritionRecord) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (b *stubHarnessBridge) ToggleVivariumMilestone(string, string) (string, bool, error) { return "", false, nil }
func (b *stubHarnessBridge) ShiftVivariumMilestones([]string, int) (int, error)          { return 0, nil }
func (b *stubHarnessBridge) ApplyVivariumTemplate([]string, vivarium.ScheduleTemplate, string) (int, error) {
	return 0, nil
}
func (b *stubHarnessBridge) HarvestVivariumToCryoBox([]string, map[string][]int, []string, string) ([]vivarium.HarvestCryoRef, error) {
	return nil, nil
}
func (b *stubHarnessBridge) SelectedVivariumCageIDs() []string { return b.selVivarium }
func (b *stubHarnessBridge) SelectVivariumCageIDs(ids []string) { b.selVivarium = ids }
func (b *stubHarnessBridge) ListPantry() (runs.PantryLedger, map[string]tools.PantryItemMeta, []tools.PantryBox, error) {
	return runs.PantryLedger{Items: b.pantryItems}, nil, b.pantryBoxes, nil
}
func (b *stubHarnessBridge) UpsertPantryItem(runs.PantryUpsert, *tools.PantryItemMeta) (runs.PantryItem, tools.PantryItemMeta, error) {
	return runs.PantryItem{}, tools.PantryItemMeta{}, nil
}
func (b *stubHarnessBridge) DeletePantryItem(string, *int64) error          { return nil }
func (b *stubHarnessBridge) DispensePantryItem(string, float64, string, string) error { return nil }
func (b *stubHarnessBridge) DiscardPantryItem(string, string) error         { return nil }
func (b *stubHarnessBridge) BatchRelocatePantry([]string, string, string) (int, error) { return 0, nil }
func (b *stubHarnessBridge) BatchDepletePantry([]string) (int, error)       { return 0, nil }
func (b *stubHarnessBridge) UpsertPantryBox(box tools.PantryBox) (tools.PantryBox, error) { return box, nil }
func (b *stubHarnessBridge) DeletePantryBox(string) error                   { return nil }
func (b *stubHarnessBridge) PlacePantryInBoxSlots(string, string, []string, bool) error { return nil }
func (b *stubHarnessBridge) MovePantryBoxSlot(string, string, string, string) error { return nil }
func (b *stubHarnessBridge) RemovePantryBoxSlots(string, string, []string) ([]string, error) {
	return nil, nil
}
func (b *stubHarnessBridge) SelectedPantryIDs() []string  { return b.selPantry }
func (b *stubHarnessBridge) SelectPantryIDs(ids []string) { b.selPantry = ids }
func (b *stubHarnessBridge) ExportPantry(tools.PantryExportScope, string, bool) (string, []byte, string, int, error) {
	return "", nil, "", 0, nil
}
func (b *stubHarnessBridge) TraceAnimalFromPantryItem(string) (vivarium.HarvestCryoRef, bool) {
	return vivarium.HarvestCryoRef{}, false
}
func (b *stubHarnessBridge) ListCalendarEvents() ([]schedule.Event, []nousadapter.CalendarExperimentEntry) {
	return nil, nil
}
func (b *stubHarnessBridge) RescheduleExperiment(string, string, string, bool) error { return nil }
func (b *stubHarnessBridge) ToggleCalendarEventDone(schedule.Event) (string, bool, error) {
	return "", false, nil
}
func (b *stubHarnessBridge) CreateExperimentOnDate(string, string, string) (string, error) { return "", nil }
func (b *stubHarnessBridge) ListGalleryPhotos(string) ([]scicamera.GalleryItem, error) {
	return b.galleryItems, nil
}
func (b *stubHarnessBridge) UpdateGalleryPhotoMeta(string, func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error) {
	return scicamera.PhotoMetadata{}, nil
}
func (b *stubHarnessBridge) LinkGalleryPhotoToDoc(string, string) (bool, error) { return false, nil }
func (b *stubHarnessBridge) PickGalleryStackBest(string) error                  { return nil }
func (b *stubHarnessBridge) RefreshGallery()                                    {}
func (b *stubHarnessBridge) SelectedGalleryIDs() []string                       { return b.selGallery }
func (b *stubHarnessBridge) ExtractKRT(string, string, string) (labio.KRTResult, error) {
	return labio.KRTResult{}, nil
}
func (b *stubHarnessBridge) SyncKRTToPantry([]labio.KRTRow) (int, error) { return 0, nil }
func (b *stubHarnessBridge) ExportKRT(string, string, string, string, bool) (string, []byte, string, int, int, error) {
	return "", nil, "", 0, 0, nil
}
func (b *stubHarnessBridge) ReadConfig() (map[string]any, error)               { return nil, nil }
func (b *stubHarnessBridge) UpdateConfig(map[string]any) (map[string]any, error) { return nil, nil }

var _ nousadapter.WorkspaceBridge = (*stubHarnessBridge)(nil)

func TestHarnessInfra_TabChatSharedSessionAndFocus(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s := &Shell{VaultPathInput: vaultDir, nousStaticOrb: true}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	mgr := s.NousSessionManager()
	if mgr == nil {
		t.Fatal("expected NousSessionManager to be initialized")
	}
	if !s.ActiveNousStore().HideSessionHeader {
		t.Fatal("expected HideSessionHeader=true on drawer sessions")
	}

	ms2 := mgr.NewSessionTab("免疫荧光方案")
	if ms2 == nil || ms2.Store == nil {
		t.Fatal("expected second ManagedSession created")
	}
	if !ms2.Store.HideSessionHeader {
		t.Fatal("expected HideSessionHeader=true propagated to new managed session")
	}

	// 1. Simulate an active running stream on ms2 and expand to TabChat.
	ms2.Store.BeginUserTurn("检查抗体稀释比例", "t-if-1")
	mgr.RefreshAttention(ms2.ID)
	if !ms2.Store.Streaming.Peek() {
		t.Fatal("expected ms2 streaming before expand")
	}

	cb := s.nousChatCallbacksForSession(ms2, true)
	if cb.OnExpandSessionTab == nil {
		t.Fatal("expected OnExpandSessionTab wired on desktop drawer callbacks")
	}
	cb.OnExpandSessionTab(ms2.ID)

	active := s.ActiveTab()
	if active == nil || active.Kind != TabChat || active.SessionID != ms2.ID {
		t.Fatalf("expected active TabChat for %q, got %+v", ms2.ID, active)
	}
	// Expanding MUST NOT interrupt the running stream!
	if !ms2.Store.Streaming.Peek() {
		t.Fatal("expanding to TabChat must not interrupt running stream")
	}

	// 2. Simulate a pending approval on ms3 and expand to TabChat without clearing approval.
	ms3 := mgr.NewSessionTab("细胞染色审批")
	ms3.Store.BeginUserTurn("更新实验方案", "t-if-2")
	ms3.Store.HydratePending(&asternous.ApprovalReq{
		InterruptID: "req-1",
		URI:         "vault://exp.asterml",
		DiffPreview: "更新一抗稀释比例 1:500",
	})
	mgr.RefreshAttention(ms3.ID)
	cb.OnExpandSessionTab(ms3.ID)
	if !ms3.Store.HasPendingApproval() {
		t.Fatal("expanding to TabChat must not clear pending approval")
	}
	if got := s.ActiveTab(); got == nil || got.Kind != TabChat || got.SessionID != ms3.ID {
		t.Fatalf("expected active TabChat for %q, got %+v", ms3.ID, got)
	}

	// Calling OpenChatTab again focuses existing TabChat instead of duplicating.
	s.OpenHomeTab()
	s.OpenChatTab(ms2.ID)
	pane := s.ActivePane()
	chatTabs := 0
	for _, tb := range pane.Tabs {
		if tb.Kind == TabChat && tb.SessionID == ms2.ID {
			chatTabs++
		}
	}
	if chatTabs != 1 {
		t.Fatalf("expected exactly 1 TabChat for session %q, got %d", ms2.ID, chatTabs)
	}

	// Verify headless render of both right drawer (with RenderSessionTabBar) and full-width TabChat.
	tt := ui.NewTester(func() {
		s.RightOpen = true
		s.RightTab = 3
		s.renderDockedAsterNousBody()
	}, 420, 720)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("免疫荧光方案") {
		t.Fatalf("expected session tab bar to render session title, texts=%v", tt.Texts())
	}

	ttChat := ui.NewTester(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		s.renderWorkspaceChatTab(tok, *s.ActiveTab())
	}, 820, 640)
	defer ttChat.Close()
	ttChat.Frame()
	if !ttChat.HasText("免疫荧光方案") {
		t.Fatalf("expected TabChat workspace view to render shared session title, texts=%v", ttChat.Texts())
	}
}

func TestHarnessInfra_OrbUnreadAndAttentionPropagation(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s := &Shell{VaultPathInput: vaultDir, nousStaticOrb: true}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	mgr := s.NousSessionManager()
	msDefault := mgr.GetSession("default")
	msBG := mgr.NewSessionTab("后台分析任务")

	// Switch drawer back to default; msBG runs in background.
	mgr.OpenOrActivateSession(msDefault.ID)
	s.RightOpen = false

	if got := s.nousOrbState(); got != agent.OrbIdle {
		t.Fatalf("expected OrbIdle when all sessions idle and drawer closed, got %v", got)
	}

	// Background session starts working -> OrbThinking.
	msBG.Store.BeginUserTurn("运行背景统计", "t-bg-1")
	mgr.RefreshAttention(msBG.ID)
	if got := s.nousOrbState(); got != agent.OrbThinking {
		t.Fatalf("expected OrbThinking while background session streaming, got %v", got)
	}

	// Background session requests approval -> OrbApproval overrides OrbThinking.
	msBG.Store.HydratePending(&asternous.ApprovalReq{
		InterruptID: "appr-bg",
		URI:         "vivarium://cage/c1",
		DiffPreview: "修改笼位里程碑",
	})
	mgr.RefreshAttention(msBG.ID)
	if got := s.nousOrbState(); got != agent.OrbApproval {
		t.Fatalf("expected OrbApproval when background session waits for approval, got %v", got)
	}

	// Clear approval & finish stream while still inactive -> Unread -> OrbUnread!
	msBG.Store.ClearApproval("appr-bg")
	msBG.Store.Streaming.Set(true)
	mgr.RefreshAttention(msBG.ID)
	msBG.Store.Streaming.Set(false)
	mgr.RefreshAttention(msBG.ID)
	if !msBG.Unread {
		t.Fatal("expected inactive session finishing work to become Unread")
	}
	if got := s.nousOrbState(); got != agent.OrbUnread {
		t.Fatalf("expected OrbUnread when background session has unread reply, got %v", got)
	}

	// Opening TabChat for msBG marks it read and clears OrbUnread.
	s.OpenChatTab(msBG.ID)
	if msBG.Unread {
		t.Fatal("expected OpenChatTab to mark session read")
	}
	if got := s.nousOrbState(); got != agent.OrbOpen {
		t.Fatalf("expected OrbOpen while TabChat is active and idle, got %v", got)
	}

	// Switching away to Home with drawer closed returns to OrbIdle.
	s.OpenHomeTab()
	if got := s.nousOrbState(); got != agent.OrbIdle {
		t.Fatalf("expected OrbIdle after returning to Home with no unread sessions, got %v", got)
	}
}

func TestHarnessInfra_QueryReferencesAllDomains(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	dob8w := time.Now().AddDate(0, 0, -56).Format("2006-01-02")
	bridge := &stubHarnessBridge{
		pantryItems: []runs.PantryItem{
			{ID: "p-pbs", Name: "PBS 缓冲液 (10×)", Location: "室温 4号架", LabelCode: "C0221A"},
		},
		pantryBoxes: []tools.PantryBox{
			{ID: "box-80a", Name: "-80°C 抗体冻存盒 A", ZoneKey: "-80", ShelfPos: "冰箱2层", Rows: 9, Cols: 9},
		},
		cages: []tools.VivariumCage{
			{ID: "cage-07", CageCode: "M-07", Strain: "C57BL/6J", MaleCount: 5, FemaleCount: 0, DOB: dob8w, Room: "SPF-2", RackPos: "A3"},
		},
		galleryItems: []scicamera.GalleryItem{
			{
				LabPhotoID: "LP-2026-009",
				Meta: scicamera.PhotoMetadata{
					Experiment: scicamera.ExperimentInfo{
						CapturedAt: "2026-12-25T10:00:00Z",
						Bucket:     scicamera.BucketDarkroom,
						SampleKey:  "β-Actin WB",
						Channel:    "Western Blot",
					},
				},
			},
		},
	}

	s := &Shell{
		VaultPathInput: vaultDir,
		VaultFiles: []vault.FileEntry{
			{RelPath: "experiments/cck8_assay.asterml", Title: "CCK-8 细胞增殖测定", Date: "2026-12-25"},
		},
		CalendarEvents: []schedule.Event{
			{ID: "ev-weigh-1", DateYMD: "2026-12-26", Title: "小鼠每周称重", Subtitle: "M-07 笼位"},
		},
		OutlineSteps: []OutlineItem{
			{ID: "step-seed", Title: "铺板接种 96 孔板", IsStep: true, Number: "1"},
		},
		NousDocSource: func() string {
			return "```asterlab-plate\nplate_id: plate-cck8-1\nformat: 96\n```\n"
		},
	}
	s.EnsureTabs()
	s.SetNousWorkspaceBridge(bridge)
	t.Cleanup(s.CloseNous)

	cb := s.nousChatCallbacksForSession(nil, true)
	if cb.OnQueryReferences == nil {
		t.Fatal("expected OnQueryReferences wired on ChatCallbacks")
	}

	checkScope := func(scope, query, wantURIPrefix, wantSubSubstr string) {
		t.Helper()
		cands := cb.OnQueryReferences(scope, query)
		if len(cands) == 0 {
			t.Fatalf("scope=%q query=%q returned 0 candidates", scope, query)
		}
		found := false
		for _, c := range cands {
			if strings.HasPrefix(c.URI, wantURIPrefix) {
				if wantSubSubstr == "" || strings.Contains(c.Subtitle, wantSubSubstr) {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("scope=%q query=%q missing URI prefix %q (subtitle %q), got %+v", scope, query, wantURIPrefix, wantSubSubstr, cands)
		}
	}

	checkScope("vault", "cck8", "vault://experiments/cck8_assay.asterml", "")
	checkScope("file", "cck8", "vault://experiments/cck8_assay.asterml", "")
	checkScope("pantry", "PBS", "pantry://item/p-pbs", "")
	checkScope("pantry", "冻存盒", "pantry://box/box-80a", "9×9")
	checkScope("vivarium", "C57", "vivarium://cage/cage-07", "C57BL/6J")
	checkScope("cage", "M-07", "vivarium://cage/cage-07", "5♂")
	checkScope("cage", "M-07", "vivarium://cage/cage-07", "8周龄")
	checkScope("cal", "称重", "calendar://event/ev-weigh-1", "2026-12-26")
	checkScope("calendar", "称重", "calendar://event/ev-weigh-1", "")
	checkScope("gallery", "Actin", "gallery://photo/LP-2026-009", "暗房")
	checkScope("photo", "LP-2026", "gallery://photo/LP-2026-009", "")
	checkScope("run", "", "run://active", "")
	checkScope("run", "step-seed", "run://active/step/step-seed", "")
	checkScope("run", "plate-cck8-1", "run://active/plate/plate-cck8-1", "")
	checkScope("krt", "", "krt://table", "")

	// Global empty scope returns grouped matches across domains, cleanly capped.
	global := cb.OnQueryReferences("", "")
	if len(global) < 5 || len(global) > 18 {
		t.Fatalf("expected global @ query to return 5..18 grouped candidates, got %d (%+v)", len(global), global)
	}
	kinds := map[string]bool{}
	for _, c := range global {
		kinds[c.Kind] = true
	}
	for _, wantKind := range []string{"vault", "pantry", "vivarium", "calendar", "gallery", "run", "krt"} {
		if !kinds[wantKind] {
			t.Fatalf("expected global @ results to include domain %q, got kinds=%v", wantKind, kinds)
		}
	}
}

func TestHarnessInfra_ActivePageContextProjectionAndGallerySelection(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	bridge := &stubHarnessBridge{
		selVivarium: []string{"cage-01", "cage-02"},
		selPantry:   []string{"item-fbs"},
		selGallery:  []string{"LP-2026-042"},
	}

	krtOpen := false
	s := &Shell{
		VaultPathInput: vaultDir,
		SelectedDate:   "2026-12-26",
		OutlineSteps: []OutlineItem{
			{ID: "s1", Title: "加药处理 24h", IsStep: true, Active: true},
		},
		IsKRTModalOpen: func() bool { return krtOpen },
	}
	s.EnsureTabs()
	s.SetNousWorkspaceBridge(bridge)
	t.Cleanup(s.CloseNous)

	store := s.ensureNousStore()

	// 1. Home
	s.OpenHomeTab()
	s.SyncNousContext()
	if got := store.ActivePageContext.Peek(); got.PageKind != "home" {
		t.Fatalf("expected home PageKind, got %+v", got)
	}

	// 2. Editor (ModeEdit) -> Run (ModeLab) with FocusStep
	s.OpenFileInPane(s.ActivePaneID, "exp/wb.asterml", "Western Blot", ModeEdit, false)
	s.SyncNousContext()
	got := store.ActivePageContext.Peek()
	if got.PageKind != "editor" || got.ModeLab || got.FocusStep != "加药处理 24h" {
		t.Fatalf("unexpected editor ActivePageContext: %+v", got)
	}
	s.SetActiveTabMode(ModeLab)
	got = store.ActivePageContext.Peek()
	if got.PageKind != "run" || !got.ModeLab {
		t.Fatalf("unexpected run ActivePageContext: %+v", got)
	}

	// 3. Pantry selection
	s.OpenPantryTab()
	s.ActiveWorkbenchSubTarget = tools.SubTargetShelf
	s.SyncNousContext()
	got = store.ActivePageContext.Peek()
	if got.PageKind != "pantry" || len(got.SelectedURIs) != 1 || got.SelectedURIs[0] != "pantry://item/item-fbs" {
		t.Fatalf("unexpected pantry ActivePageContext: %+v", got)
	}

	// 4. Vivarium selection
	s.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetVivarium)
	s.SyncNousContext()
	got = store.ActivePageContext.Peek()
	if got.PageKind != "vivarium" || len(got.SelectedURIs) != 2 || got.SelectedURIs[0] != "vivarium://cage/cage-01" {
		t.Fatalf("unexpected vivarium ActivePageContext: %+v", got)
	}

	// 5. Calendar
	s.OpenCalendarTab()
	s.SyncNousContext()
	got = store.ActivePageContext.Peek()
	if got.PageKind != "calendar" || got.SelectedSummary != "2026-12-26" {
		t.Fatalf("unexpected calendar ActivePageContext: %+v", got)
	}

	// 6. Gallery with live SelectedGalleryIDs
	s.OpenGalleryTab()
	s.SyncNousContext()
	got = store.ActivePageContext.Peek()
	if got.PageKind != "gallery" || len(got.SelectedURIs) != 1 || got.SelectedURIs[0] != "gallery://photo/LP-2026-042" {
		t.Fatalf("unexpected gallery ActivePageContext: %+v", got)
	}

	// 7. KRT modal & Settings overrides
	krtOpen = true
	s.SyncNousContext()
	if got := store.ActivePageContext.Peek(); got.PageKind != "krt" {
		t.Fatalf("expected krt PageKind when KRT modal open, got %+v", got)
	}
	krtOpen = false
	s.VaultSettingsOpen = true
	s.SyncNousContext()
	if got := store.ActivePageContext.Peek(); got.PageKind != "settings" {
		t.Fatalf("expected settings PageKind when settings open, got %+v", got)
	}
}

func TestHarnessInfra_OnAttachExportAndDraftPersistence(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	// Create sample PNG + CSV files for OnAttach.
	pngPath := filepath.Join(vaultDir, "gel.png")
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	img.Set(0, 0, color.RGBA{R: 20, G: 40, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(pngPath, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	csvPath := filepath.Join(vaultDir, "od450.csv")
	if err := os.WriteFile(csvPath, []byte("well,od450\nA1,0.42\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	s1 := &Shell{
		VaultPathInput: vaultDir,
		OnPickNousAttachments: func() ([]string, error) {
			return []string{pngPath, csvPath}, nil
		},
	}
	s1.EnsureTabs()

	store1 := s1.ensureNousStore()
	cb := s1.nousChatCallbacksForSession(nil, true)

	// 1. OnAttach stages both files onto ChatStore.
	if cb.OnAttach == nil {
		t.Fatal("expected OnAttach wired on ChatCallbacks")
	}
	cb.OnAttach()
	atts := store1.Attachments.Peek()
	if len(atts) != 2 {
		t.Fatalf("expected 2 attachments staged via OnAttach, got %d", len(atts))
	}
	if atts[0].Kind != "image" || atts[0].Width != 8 || atts[0].Height != 6 {
		t.Fatalf("expected decoded image attachment 8x6, got %+v", atts[0])
	}
	if atts[1].Kind != "file" || atts[1].Name != "od450.csv" {
		t.Fatalf("expected CSV file attachment, got %+v", atts[1])
	}

	// 2. OnExportMarkdown writes <vault>/exports/chat-*.md and emits calm success toast.
	if cb.OnExportMarkdown == nil {
		t.Fatal("expected OnExportMarkdown wired on ChatCallbacks")
	}
	mdSample := "# 实验讨论记录\n\n- IC50 = 12.4 nM\n"
	cb.OnExportMarkdown(mdSample)
	matches, err := filepath.Glob(filepath.Join(vaultDir, "exports", "chat-*.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected 1 exported chat markdown file under exports/, got matches=%v err=%v", matches, err)
	}
	exportedBytes, err := os.ReadFile(matches[0])
	if err != nil || !strings.Contains(string(exportedBytes), "IC50 = 12.4 nM") {
		t.Fatalf("unexpected exported markdown content: %q err=%v", string(exportedBytes), err)
	}
	if s1.Toasts == nil || s1.Toasts.Len() == 0 {
		t.Fatal("expected calm toast after OnExportMarkdown")
	}
	lastToast := s1.Toasts.Items()[s1.Toasts.Len()-1]
	if lastToast.Tone != kit.ToastSuccess || !strings.Contains(lastToast.Message, filepath.Base(matches[0])) {
		t.Fatalf("expected ToastSuccess mentioning filename %q, got %+v", filepath.Base(matches[0]), lastToast)
	}

	// 3. DraftStoragePath persists unsent draft under <vault>/.asterlab/nous_drafts.json across restart.
	wantDraftPath := filepath.Join(vaultDir, ".asterlab", "nous_drafts.json")
	if store1.DraftStoragePath != wantDraftPath {
		t.Fatalf("expected DraftStoragePath=%q, got %q", wantDraftPath, store1.DraftStoragePath)
	}
	store1.SetComposerDraft("未发送的细胞传代比例草稿 1:4")
	s1.CloseNous()

	if _, err := os.Stat(wantDraftPath); err != nil {
		t.Fatalf("expected draft file %s written on CloseNous: %v", wantDraftPath, err)
	}

	// Simulate app restart with a fresh Shell on the same vault.
	s2 := &Shell{VaultPathInput: vaultDir}
	s2.EnsureTabs()
	t.Cleanup(s2.CloseNous)

	store2 := s2.ensureNousStore()
	if got := store2.Input.Peek(); got != "未发送的细胞传代比例草稿 1:4" {
		t.Fatalf("expected unsent draft restored after restart, got %q", got)
	}

	// Verify /export slash command invokes OnExportMarkdown cleanly.
	var slashExported string
	slashCB := nousui.ChatCallbacks{
		OnExportMarkdown: func(md string) { slashExported = md },
	}
	store2.BeginUserTurn("测试导出斜杠命令", "t-exp-1")
	if !nousui.ExecuteSlashCommand(store2, slashCB, "/export") || !strings.Contains(slashExported, "测试导出斜杠命令") {
		t.Fatalf("expected /export slash command to call OnExportMarkdown, got %q", slashExported)
	}
}

func TestHarnessInfra_TabChatRootOverlayAndEscapeCoherence(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s := &Shell{VaultPathInput: vaultDir, nousStaticOrb: true}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	mgr := s.NousSessionManager()
	msA := mgr.NewSessionTab("免疫沉淀 TabChat")
	msB := mgr.NewSessionTab("右侧抽屉活跃会话")

	// Session A lives in full-width TabChat while Session B is active in the right drawer.
	s.OpenChatTab(msA.ID)
	mgr.OpenOrActivateSession(msB.ID)
	if tab := s.ActiveTab(); tab == nil || tab.Kind != TabChat || tab.SessionID != msA.ID {
		t.Fatalf("expected TabChat active for session A (%q), got %+v", msA.ID, tab)
	}
	if s.ActiveNousStore() != msB.Store {
		t.Fatalf("expected drawer ActiveNousStore to be session B, got %p vs %p", s.ActiveNousStore(), msB.Store)
	}

	tt := ui.NewTester(func() {
		s.renderNousRootOverlays()
	}, 960, 680)
	defer tt.Close()
	tt.Frame()

	if s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=false initially")
	}
	if tt.HasText("选择模型") || tt.HasText("会话") {
		t.Fatalf("expected no overlay rendered initially, texts=%v", tt.Texts())
	}

	// 1. Opening OverlayModel on TabChat Session A MUST render visibly via renderNousRootOverlays
	//    and flip AnyModalOpen()=true even while Session B is active in the drawer.
	msA.Store.OpenOverlay(nousui.OverlayModel)
	tt.Frame()
	if !s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=true while Session A OverlayModel is open")
	}
	if !tt.HasText("选择模型") {
		t.Fatalf("expected Session A OverlayModel rendered via renderNousRootOverlays, texts=%v", tt.Texts())
	}

	// Pressing Escape (without clicking inside the sheet) must close Session A's overlay
	// and release AnyModalOpen() cleanly.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := msA.Store.Overlay.Peek(); got != nousui.OverlayNone {
		t.Fatalf("expected Escape to close Session A OverlayModel, got %q", got)
	}
	if s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=false after closing Session A OverlayModel")
	}
	if tt.HasText("选择模型") {
		t.Fatalf("expected OverlayModel unmounted after Escape, texts=%v", tt.Texts())
	}

	// 2. Opening OverlaySessions on TabChat Session A must also render visibly and stay coherent.
	msA.Store.OpenOverlay(nousui.OverlaySessions)
	tt.Frame()
	if !s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=true while Session A OverlaySessions is open")
	}
	if !tt.HasText("会话") {
		t.Fatalf("expected Session A OverlaySessions rendered via renderNousRootOverlays, texts=%v", tt.Texts())
	}

	// 3. If Session B also has an overlay open simultaneously, focused TabChat Session A wins first;
	//    pressing Escape once closes Session A and immediately reveals Session B's overlay;
	//    pressing Escape a second time closes Session B and clears AnyModalOpen().
	msB.Store.OpenOverlay(nousui.OverlayModel)
	tt.Frame()
	if !tt.HasText("会话") {
		t.Fatalf("expected focused TabChat Session A overlay prioritized over drawer Session B, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if msA.Store.Overlay.Peek() != nousui.OverlayNone {
		t.Fatalf("expected first Escape to close Session A overlay, got %q", msA.Store.Overlay.Peek())
	}
	if !s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=true while Session B OverlayModel remains open")
	}
	if !tt.HasText("选择模型") {
		t.Fatalf("expected Session B OverlayModel revealed after Session A closed, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if msB.Store.Overlay.Peek() != nousui.OverlayNone {
		t.Fatalf("expected second Escape to close Session B overlay, got %q", msB.Store.Overlay.Peek())
	}
	if s.AnyModalOpen() {
		t.Fatal("expected AnyModalOpen()=false after all session overlays closed")
	}

	// 4. Mobile Back / Escape must dismiss a non-active session's root overlay before closing sheets.
	s.MobileNousSheetOpen = true
	msA.Store.OpenOverlay(nousui.OverlayModel)
	if !s.HandleMobileBack() {
		t.Fatal("expected HandleMobileBack to consume open Session A overlay")
	}
	if msA.Store.Overlay.Peek() != nousui.OverlayNone {
		t.Fatalf("expected HandleMobileBack to close Session A overlay, got %q", msA.Store.Overlay.Peek())
	}
	if !s.MobileNousSheetOpen {
		t.Fatal("expected HandleMobileBack to leave MobileNousSheetOpen intact on first back press")
	}
}

func TestHarnessInfra_TabChatPreservesLastScientificPageContext(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	bridge := &stubHarnessBridge{
		selVivarium: []string{"cage-01"},
	}

	s := &Shell{
		VaultPathInput: vaultDir,
		nousStaticOrb:  true,
		OutlineSteps: []OutlineItem{
			{ID: "s1", Title: "加药处理 24h", IsStep: true, Active: true},
		},
	}
	s.EnsureTabs()
	s.SetNousWorkspaceBridge(bridge)
	t.Cleanup(s.CloseNous)

	mgr := s.NousSessionManager()
	ms := mgr.NewSessionTab("Ki-67 免疫荧光配液")

	// 1. Opening TabChat before visiting any scientific page returns an empty
	//    ActivePageContext instead of echoing the chat tab's own title.
	s.OpenChatTab(ms.ID)
	if got := s.BuildActivePageContext(); !got.IsZero() {
		t.Fatalf("expected zero ActivePageContext when TabChat opened with no prior scientific page, got %+v", got)
	}
	if got := ms.Store.ActivePageContext.Peek(); !got.IsZero() {
		t.Fatalf("expected zero store ActivePageContext on fresh TabChat, got %+v", got)
	}

	// 2. Open a scientific document, then switch to TabChat -> Context Pill preserves
	//    the scientific document (CCK8-增殖检测.asterml), never the chat title.
	s.OpenFileInPane(s.ActivePaneID, "exp/cck8.asterml", "CCK8-增殖检测.asterml", ModeEdit, false)
	if got := s.BuildActivePageContext(); got.PageKind != "editor" || got.PageTitle != "CCK8-增殖检测.asterml" {
		t.Fatalf("expected editor ActivePageContext for CCK8 doc, got %+v", got)
	}
	s.OpenChatTab(ms.ID)
	got := s.BuildActivePageContext()
	if got.PageKind != "editor" || got.PageTitle != "CCK8-增殖检测.asterml" || got.FocusStep != "加药处理 24h" {
		t.Fatalf("expected TabChat to preserve CCK8 document ActivePageContext, got %+v", got)
	}
	if storeCtx := ms.Store.ActivePageContext.Peek(); storeCtx.PageKind != "editor" || storeCtx.PageTitle != "CCK8-增殖检测.asterml" {
		t.Fatalf("expected TabChat store ActivePageContext to preserve CCK8 doc, got %+v", storeCtx)
	}

	// Verify headless render of TabChat shows the preserved document pill and not a self-referential pill.
	ttChat := ui.NewTester(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		s.renderWorkspaceChatTab(tok, *s.ActiveTab())
	}, 820, 640)
	defer ttChat.Close()
	ttChat.Frame()
	if !ttChat.HasText("CCK8-增殖检测.asterml") {
		t.Fatalf("expected TabChat Context Pill to render preserved scientific doc title, texts=%v", ttChat.Texts())
	}

	// 3. Switch to Vivarium (动物房), then back to TabChat -> preserves Vivarium + cage selection.
	s.OpenWorkbench(string(tools.ToolPantry), tools.SubTargetVivarium)
	s.OpenChatTab(ms.ID)
	got = s.BuildActivePageContext()
	if got.PageKind != "vivarium" || got.PageTitle != "动物房" || len(got.SelectedURIs) != 1 || got.SelectedURIs[0] != "vivarium://cage/cage-01" {
		t.Fatalf("expected TabChat to preserve Vivarium ActivePageContext, got %+v", got)
	}

	// 4. Opening/closing Settings must not clobber lastScientificPageCtx.
	s.VaultSettingsOpen = true
	if settingsCtx := s.BuildActivePageContext(); settingsCtx.PageKind != "settings" {
		t.Fatalf("expected settings PageKind while settings open, got %+v", settingsCtx)
	}
	s.VaultSettingsOpen = false
	if afterSettings := s.BuildActivePageContext(); afterSettings.PageKind != "vivarium" || afterSettings.PageTitle != "动物房" {
		t.Fatalf("expected TabChat to retain Vivarium after closing settings, got %+v", afterSettings)
	}

	// 5. Vault reset clears lastScientificPageCtx so stale docs never leak across vaults.
	s.ResetWorkspaceForVault()
	mgr2 := s.NousSessionManager()
	ms2 := mgr2.NewSessionTab("新 Vault 对话")
	s.OpenChatTab(ms2.ID)
	if afterReset := s.BuildActivePageContext(); !afterReset.IsZero() {
		t.Fatalf("expected ResetWorkspaceForVault to clear lastScientificPageCtx, got %+v", afterReset)
	}
}

func TestHarnessInfra_MobileNousSheetComposerVisibleOnInitialOpen(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	const (
		phoneW = float32(390)
		phoneH = float32(844)
	)

	s := &Shell{
		VaultPathInput:      vaultDir,
		nousStaticOrb:       true,
		MobileNousSheetOpen: false,
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	tt := ui.NewTester(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		s.renderMobileNousSheet(tok)
	}, phoneW, phoneH)
	defer tt.Close()
	tt.Frame()

	// Open the mobile AsterNous sheet and let the open timer + spring settle.
	s.MobileNousSheetOpen = true
	s.signalPool().Bool("mb-nous-sheet-open", &s.MobileNousSheetOpen).Set(true)
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	for i := 0; i < 40 && tt.Animating(); i++ {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}

	composer, ok := tt.AccessNamed("实验指令输入")
	if !ok {
		t.Fatalf("expected composer input '实验指令输入' in mobile AsterNous sheet, texts=%v", tt.Texts())
	}
	b := composer.Bounds
	if b.H <= 0 || b.W <= 0 {
		t.Fatalf("expected non-empty composer bounds, got %+v", b)
	}
	if b.Y < 0 || b.Y+b.H > phoneH {
		t.Fatalf("expected mobile AsterNous composer fully visible within viewport [0, %.0f] on initial open without dragging, got bounds %+v (bottom=%.1f)", phoneH, b, b.Y+b.H)
	}
}


