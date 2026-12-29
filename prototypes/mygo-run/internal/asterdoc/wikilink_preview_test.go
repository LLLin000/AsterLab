package asterdoc

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// fakeWikiScheduler provides deterministic virtual-time scheduling for testing 220ms/260ms/80ms FSM timing.
type fakeWikiScheduler struct {
	mu     sync.Mutex
	now    time.Duration
	timers []*fakeWikiTimer
}

type fakeWikiTimer struct {
	sched    *fakeWikiScheduler
	fireAt   time.Duration
	fn       func()
	canceled bool
	fired    bool
}

func (ft *fakeWikiTimer) Stop() bool {
	ft.sched.mu.Lock()
	defer ft.sched.mu.Unlock()
	if ft.canceled || ft.fired {
		return false
	}
	ft.canceled = true
	return true
}

func (fs *fakeWikiScheduler) AfterFunc(d time.Duration, fn func()) WikiPreviewTimer {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	ft := &fakeWikiTimer{
		sched:  fs,
		fireAt: fs.now + d,
		fn:     fn,
	}
	fs.timers = append(fs.timers, ft)
	return ft
}

func (fs *fakeWikiScheduler) Advance(d time.Duration) {
	fs.mu.Lock()
	target := fs.now + d
	for {
		var next *fakeWikiTimer
		for _, t := range fs.timers {
			if t.canceled || t.fired || t.fireAt > target {
				continue
			}
			if next == nil || t.fireAt < next.fireAt {
				next = t
			}
		}
		if next == nil {
			fs.now = target
			fs.mu.Unlock()
			return
		}
		fs.now = next.fireAt
		next.fired = true
		fn := next.fn
		fs.mu.Unlock()
		fn()
		fs.mu.Lock()
	}
}

func TestWikiLinkHoverPreview_TimingAndNoStealFocus(t *testing.T) {
	sched := &fakeWikiScheduler{}
	var pendingFinish func(WikiPreviewData)

	ctrl := NewWikiPreviewController(WikiPreviewControllerOptions{
		AfterFunc: sched.AfterFunc,
		LoadPreviewAsync: func(target, heading string, done func(WikiPreviewData)) {
			pendingFinish = done
		},
	})

	editorVal := ui.NewSignal("正在编写实验记录 [[HUVEC 培养 SOP]]")
	openedTarget := ""
	splitTarget := ""

	tt := ui.NewTester(func() {
		tok := theme.LightTokens()
		ui.Box().Style(style.Width(960), style.Height(720), style.Padding(float32(tok.Spacing16))).Children(func() {
			ui.TextInput(editorVal).Label("main-editor").Style(
				style.Width(420),
				style.Height(40),
				style.Background(tok.Surface),
			)
			RenderWikiPreviewCard(tok, ctrl, ui.Size{Width: 960, Height: 720}, WikiPreviewCallbacks{
				OnOpen: func(target, heading string) {
					openedTarget = target
				},
				OnOpenSplit: func(target, heading string) {
					splitTarget = target
				},
			})
		})
	}, 960, 720)

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked reads: %v", untracked)
	}

	// Focus main editor input first and confirm it holds focus.
	if err := tt.Click("main-editor"); err != nil {
		t.Fatalf("Click main-editor: %v", err)
	}
	if !tt.Focused("main-editor") {
		t.Fatal("expected main-editor to hold initial focus")
	}

	anchor := ui.Rect{X: 120, Y: 48, W: 110, H: 20}

	// 1. Plain hover WITHOUT Ctrl/Cmd must NEVER open preview card (Iron Rule 9).
	ctrl.OnLinkHover("HUVEC 培养 SOP", "", anchor, false)
	sched.Advance(500 * time.Millisecond)
	tt.Frame()
	if _, foundCard := tt.Find("双链预览卡片"); ctrl.Snapshot().State != WikiPreviewIdle || foundCard {
		t.Fatalf("plain hover without Ctrl must not open preview card: state=%d foundCard=%t", ctrl.Snapshot().State, foundCard)
	}

	// 2. Ctrl+Hover shorter than 220ms must NOT flicker open.
	ctrl.OnLinkHover("HUVEC 培养 SOP", "", anchor, true)
	sched.Advance(150 * time.Millisecond)
	ctrl.OnLinkLeave()
	sched.Advance(200 * time.Millisecond)
	tt.Frame()
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatalf("leaving before 220ms dwell must stay Idle, got %d", ctrl.Snapshot().State)
	}

	// 3. Ctrl+Hover for 220ms opens card; >80ms async load shows skeleton then replaces smoothly.
	ctrl.OnLinkHover("HUVEC 培养 SOP", "", anchor, true)
	sched.Advance(WikiPreviewDwellDelay)
	tt.Frame()
	if ctrl.Snapshot().State != WikiPreviewOpen || !ctrl.Snapshot().Loading {
		t.Fatalf("expected Open+Loading after 220ms dwell, got %+v", ctrl.Snapshot())
	}
	// Before 80ms: no skeleton yet.
	sched.Advance(50 * time.Millisecond)
	tt.Frame()
	if ctrl.Snapshot().ShowSkeleton {
		t.Fatal("skeleton must not show before 80ms")
	}
	// At 80ms: skeleton appears.
	sched.Advance(35 * time.Millisecond)
	tt.Frame()
	if !ctrl.Snapshot().ShowSkeleton {
		t.Fatal("expected skeleton after 80ms slow cold load")
	}
	if _, ok := tt.Find("预览加载骨架"); !ok {
		t.Fatal("missing skeleton element in rendered card")
	}

	// Async cold load completes.
	if pendingFinish == nil {
		t.Fatal("expected async loader callback")
	}
	pendingFinish(WikiPreviewData{
		Exists:       true,
		Title:        "HUVEC 培养 SOP",
		RelPath:      "血管内皮课题",
		Date:         "2026-12-20",
		Status:       "已归档",
		MarkdownBody: "### 关键参数\n- 培养基：ECM + 5% FBS + 1% ECGS\n- 传代比例：1:3",
		AnchorOffset: -1,
	})
	tt.Advance(250 * time.Millisecond)

	if !tt.HasText("HUVEC 培养 SOP") || !tt.HasText("培养基：ECM + 5% FBS + 1% ECGS") {
		t.Fatalf("rendered preview card missing content: %v", tt.Texts())
	}
	// Verify card geometry: width 360px, height <= 320px.
	cardRect, ok := tt.Find("双链预览卡片")
	if !ok {
		t.Fatal("missing rendered 双链预览卡片")
	}
	if math.Abs(float64(cardRect.W-WikiPreviewWidth)) > 0.5 || cardRect.H > WikiPreviewMaxHeight+1 {
		t.Fatalf("preview card rect = %gx%g, want width=%g (±0.5) height<=%g", cardRect.W, cardRect.H, WikiPreviewWidth, WikiPreviewMaxHeight)
	}
	// Editor focus MUST NOT be stolen!
	if !tt.Focused("main-editor") {
		t.Fatal("opening preview card stole editor focus from main-editor")
	}

	// 4. Pointer leaves link -> 260ms grace -> enters card -> stays Open even when Ctrl is released!
	ctrl.OnLinkLeave()
	sched.Advance(120 * time.Millisecond)
	if ctrl.Snapshot().State != WikiPreviewGrace {
		t.Fatalf("expected Grace state during 260ms window, got %d", ctrl.Snapshot().State)
	}
	ctrl.OnCardEnter()
	sched.Advance(300 * time.Millisecond)
	if ctrl.Snapshot().State != WikiPreviewOpen {
		t.Fatalf("entering card must cancel grace and keep Open, got %d", ctrl.Snapshot().State)
	}
	// Release Ctrl while hovering inside card -> MUST stay open for one-handed scrolling!
	ctrl.OnModifierChange(false)
	tt.Frame()
	if ctrl.Snapshot().State != WikiPreviewOpen {
		t.Fatalf("releasing Ctrl while hovering card must keep card Open, got %d", ctrl.Snapshot().State)
	}

	// 5. Clicking "分屏打开" fires callback, closes card, and preserves editor focus (KeepFocus).
	if err := tt.Click("分屏打开"); err != nil {
		t.Fatalf("Click 分屏打开: %v", err)
	}
	tt.Frame()
	if splitTarget != "HUVEC 培养 SOP" || openedTarget != "" {
		t.Fatalf("splitTarget=%q openedTarget=%q", splitTarget, openedTarget)
	}
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatalf("card should dismiss after 分屏打开, got %d", ctrl.Snapshot().State)
	}
	if !tt.Focused("main-editor") {
		t.Fatal("KeepFocus button stole editor focus from main-editor")
	}

	// Move pointer off the previous card position so subsequent reopenFromCache simulates
	// hovering the link without the pointer already parked inside the card rect.
	tt.MoveTo(ui.Point{X: 10, Y: 10})

	// 6. Hot cache re-open + verify Grace expiry, Esc, Typing, Scroll, and Blur instant dismissal.
	reopenFromCache := func() {
		pendingFinish = nil
		ctrl.OnLinkHover("HUVEC 培养 SOP", "", anchor, true)
		sched.Advance(WikiPreviewDwellDelay)
		tt.Frame()
		if ctrl.Snapshot().State != WikiPreviewOpen || ctrl.Snapshot().Loading {
			t.Fatalf("expected instant cached Open, got %+v", ctrl.Snapshot())
		}
		if pendingFinish != nil {
			t.Fatal("hot cache hit must not trigger async loader again")
		}
	}

	reopenFromCache()
	ctrl.OnLinkLeave()
	sched.Advance(WikiPreviewGraceDelay)
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatalf("expected Grace expiry after 260ms, got %d", ctrl.Snapshot().State)
	}

	reopenFromCache()
	ctrl.OnEscape()
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatal("OnEscape must immediately dismiss card")
	}

	reopenFromCache()
	ctrl.OnEditorTyping()
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatal("OnEditorTyping must immediately dismiss card")
	}

	reopenFromCache()
	ctrl.OnEditorScroll()
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatal("OnEditorScroll must immediately dismiss card")
	}

	reopenFromCache()
	ctrl.OnBlur()
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatal("OnBlur must immediately dismiss card")
	}

	// 7. Releasing Ctrl while NOT hovering card dismisses immediately.
	reopenFromCache()
	ctrl.OnModifierChange(false)
	if ctrl.Snapshot().State != WikiPreviewIdle {
		t.Fatal("releasing Ctrl outside card must dismiss immediately")
	}

	// 8. Anti-recursion: controller marked IsPreviewSurface ignores Ctrl+Hover.
	nested := NewWikiPreviewController(WikiPreviewControllerOptions{
		AfterFunc:        sched.AfterFunc,
		IsPreviewSurface: true,
	})
	nested.OnLinkHover("Other Note", "", anchor, true)
	sched.Advance(500 * time.Millisecond)
	if nested.Snapshot().State != WikiPreviewIdle {
		t.Fatal("IsPreviewSurface controller must never open a 2nd-level recursive preview card")
	}
}

func TestWikiLinkHoverPreview_States(t *testing.T) {
	// ParseWikiLinkTarget parsing check.
	tgt, hdg, alias := ParseWikiLinkTarget("[[HUVEC 培养 SOP#关键参数|HUVEC SOP]]")
	if tgt != "HUVEC 培养 SOP" || hdg != "关键参数" || alias != "HUVEC SOP" {
		t.Fatalf("ParseWikiLinkTarget = (%q, %q, %q)", tgt, hdg, alias)
	}

	// ExtractWikiPreviewExcerpt: frontmatter strip + #heading anchor + 4KB UTF-8 safe truncation.
	longMD := "---\ntitle: HUVEC 培养 SOP\ndate: 2026-12-20\nstatus: 已归档\n---\n\n# 概述\n常规说明\n\n### 关键参数\n- 培养基：ECM + 5% FBS\n- 传代：1:3\n<step id=\"s1\" title=\"消化传代\" duration=\"5m\">\n胰酶消化\n</step>\n" +
		strings.Repeat("中文实验记录重复内容用于验证四千字节截断不会破坏多字节字符边界。\n", 120)

	fmTitle, fmDate, fmStatus := ParseWikiFrontmatterMeta(longMD)
	if fmTitle != "HUVEC 培养 SOP" || fmDate != "2026-12-20" || fmStatus != "已归档" {
		t.Fatalf("frontmatter = (%q, %q, %q)", fmTitle, fmDate, fmStatus)
	}

	anchoredExcerpt, anchorLine := ExtractWikiPreviewExcerpt(longMD, "关键参数", WikiPreviewMaxBytes)
	if anchorLine < 0 {
		t.Fatalf("expected anchorLine >= 0 for #关键参数, got %d", anchorLine)
	}
	if !utf8.ValidString(anchoredExcerpt) {
		t.Fatal("truncated excerpt is not valid UTF-8")
	}
	if len(anchoredExcerpt) > WikiPreviewMaxBytes+len("\n…") {
		t.Fatalf("excerpt exceeded 4KB cap: len=%d", len(anchoredExcerpt))
	}
	excerptLines := strings.Split(anchoredExcerpt, "\n")
	if anchorLine >= len(excerptLines) || !strings.Contains(excerptLines[anchorLine], "关键参数") {
		t.Fatalf("anchorLine %d does not point to 关键参数: %q", anchorLine, excerptLines)
	}

	// Render all 4 visual states (anchored normal, broken link, empty note, error) in light & dark themes.
	states := []struct {
		name     string
		target   string
		heading  string
		data     WikiPreviewData
		mustHave []string
	}{
		{
			name:    "anchored_normal",
			target:  "HUVEC 培养 SOP",
			heading: "关键参数",
			data: WikiPreviewData{
				Exists:       true,
				Title:        "HUVEC 培养 SOP",
				RelPath:      "血管内皮课题",
				Date:         "2026-12-20",
				Status:       "已归档",
				MarkdownBody: anchoredExcerpt,
				AnchorOffset: anchorLine,
			},
			mustHave: []string{"HUVEC 培养 SOP", "关键参数", "培养基：ECM + 5% FBS", "消化传代 · 5m"},
		},
		{
			name:   "broken_link",
			target: "尚未建立的方案",
			data: WikiPreviewData{
				Exists:       false,
				Title:        "尚未建立的方案",
				AnchorOffset: -1,
			},
			mustHave: []string{"尚未建立的方案", "笔记尚未创建", "创建并打开"},
		},
		{
			name:   "empty_note",
			target: "空白草稿",
			data: WikiPreviewData{
				Exists:       true,
				Title:        "空白草稿",
				MarkdownBody: "   \n  ",
				AnchorOffset: -1,
			},
			mustHave: []string{"空白草稿", "空白笔记"},
		},
		{
			name:   "error_state",
			target: "缺失文件",
			data: WikiPreviewData{
				Exists:       false,
				Title:        "缺失文件",
				ErrText:      "文件已被外部删除或无读取权限",
				AnchorOffset: -1,
			},
			mustHave: []string{"文件已被外部删除或无读取权限", "刷新索引"},
		},
	}

	for _, st := range states {
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			t.Run(st.name+"/"+mode, func(t *testing.T) {
				sched := &fakeWikiScheduler{}
				createdTarget := ""
				refreshedTarget := ""

				ctrl := NewWikiPreviewController(WikiPreviewControllerOptions{
					AfterFunc: sched.AfterFunc,
					LoadPreviewAsync: func(target, heading string, done func(WikiPreviewData)) {
						done(st.data)
					},
				})
				ctrl.OnLinkHover(st.target, st.heading, ui.Rect{X: 40, Y: 40, W: 100, H: 20}, true)
				sched.Advance(WikiPreviewDwellDelay)

				tt := ui.NewTesterWith(func() {
					tok := theme.LightTokens()
					if dark {
						tok = theme.DarkTokens()
					}
					ui.Box().Style(style.Width(800), style.Height(600)).Children(func() {
						RenderWikiPreviewCard(tok, ctrl, ui.Size{Width: 800, Height: 600}, WikiPreviewCallbacks{
							OnCreateNote:   func(target string) { createdTarget = target },
							OnRefreshIndex: func(target, heading string) { refreshedTarget = target },
						})
					})
				}, 800, 600, ui.TesterOptions{Dark: dark})

				if untracked := tt.Untracked(); len(untracked) > 0 {
					t.Fatalf("unexpected untracked reads: %v", untracked)
				}
				for _, want := range st.mustHave {
					if !tt.HasText(want) {
						t.Errorf("missing expected text %q in %v", want, tt.Texts())
					}
				}
				if st.name == "anchored_normal" {
					if _, ok := tt.Find("锚点高亮标题"); !ok {
						t.Errorf("expected anchored heading highlight bar")
					}
				}
				if st.name == "broken_link" {
					if err := tt.Click("创建并打开"); err != nil {
						t.Fatalf("Click 创建并打开: %v", err)
					}
					if createdTarget != st.target {
						t.Fatalf("createdTarget = %q, want %q", createdTarget, st.target)
					}
				}
				if st.name == "error_state" {
					if err := tt.Click("刷新索引"); err != nil {
						t.Fatalf("Click 刷新索引: %v", err)
					}
					if refreshedTarget != st.target {
						t.Fatalf("refreshedTarget = %q, want %q", refreshedTarget, st.target)
					}
				}
			})
		}
	}
}

func TestWikiLinkHoverPreview_LRUCacheAndInvalidation(t *testing.T) {
	cache := NewWikiPreviewCache(WikiPreviewCacheCap)
	for i := 0; i < WikiPreviewCacheCap; i++ {
		cache.Put(fmt.Sprintf("note-%02d", i), "", WikiPreviewData{
			Exists:       true,
			Title:        fmt.Sprintf("Note %02d", i),
			MarkdownBody: "Body",
			ModTimeUnix:  1000,
			ContentHash:  42,
		})
	}
	if cache.Len() != WikiPreviewCacheCap {
		t.Fatalf("cache.Len() = %d, want %d", cache.Len(), WikiPreviewCacheCap)
	}

	// Touch note-00 so it becomes most recently used; inserting note-64 should evict note-01 instead.
	if _, ok := cache.Get("note-00", "", 1000, 42); !ok {
		t.Fatal("expected hot hit for note-00")
	}
	cache.Put("note-64", "", WikiPreviewData{Exists: true, Title: "Note 64", ModTimeUnix: 1000})
	if cache.Len() != WikiPreviewCacheCap {
		t.Fatalf("cache.Len() after eviction = %d, want %d", cache.Len(), WikiPreviewCacheCap)
	}
	if _, ok := cache.Get("note-01", "", 1000, 42); ok {
		t.Fatal("expected LRU entry note-01 to be evicted")
	}
	if _, ok := cache.Get("note-00", "", 1000, 42); !ok {
		t.Fatal("expected recently touched note-00 to stay in cache")
	}

	// mtime / hash change must auto-invalidate stale entry.
	if _, ok := cache.Get("note-00", "", 2000, 42); ok {
		t.Fatal("expected mtime change to invalidate cached entry")
	}
	cache.Put("note-00", "sec1", WikiPreviewData{Exists: true, Title: "Note 00", ModTimeUnix: 2000, ContentHash: 99})
	if _, ok := cache.Get("note-00", "sec1", 2000, 100); ok {
		t.Fatal("expected contentHash change to invalidate cached entry")
	}

	// Target-level Invalidate clears all headings for that note.
	cache.Put("sop", "", WikiPreviewData{Exists: true, Title: "SOP"})
	cache.Put("sop", "步骤", WikiPreviewData{Exists: true, Title: "SOP"})
	cache.Invalidate("sop")
	if _, ok := cache.Get("sop", "", 0, 0); ok {
		t.Fatal("Invalidate must clear root heading entry")
	}
	if _, ok := cache.Get("sop", "步骤", 0, 0); ok {
		t.Fatal("Invalidate must clear anchored heading entry")
	}
}

func TestWikiLinkHoverPreview_FourEdgeFlipAndMobileSheet(t *testing.T) {
	// Default: 6px below anchor when bottom space >= 340px.
	ptNormal := ComputeWikiPreviewPlacement(ui.Rect{X: 100, Y: 100, W: 80, H: 20}, ui.Size{Width: 1440, Height: 900}, WikiPreviewWidth, WikiPreviewMaxHeight)
	if ptNormal.X != 100 || ptNormal.Y != 126 {
		t.Fatalf("normal placement = %+v, want (100, 126)", ptNormal)
	}

	// Near bottom edge (bottom space < 340px): flips above anchor.
	ptFlipUp := ComputeWikiPreviewPlacement(ui.Rect{X: 100, Y: 650, W: 80, H: 20}, ui.Size{Width: 1440, Height: 900}, WikiPreviewWidth, WikiPreviewMaxHeight)
	if ptFlipUp.Y >= 650 {
		t.Fatalf("expected card to flip above anchor Y=650, got Y=%g", ptFlipUp.Y)
	}

	// Near right edge: clamps X inside viewport.
	ptRight := ComputeWikiPreviewPlacement(ui.Rect{X: 850, Y: 100, W: 80, H: 20}, ui.Size{Width: 960, Height: 720}, WikiPreviewWidth, WikiPreviewMaxHeight)
	if ptRight.X+WikiPreviewWidth > 960 {
		t.Fatalf("card clipped past right viewport edge: X=%g", ptRight.X)
	}

	// Mobile sheet rendering at 402x874.
	openSig := ui.NewSignal(true)
	opened := ""
	tt := ui.NewTester(func() {
		tok := theme.LightTokens()
		ui.Box().Style(style.Width(402), style.Height(874)).Children(func() {
			RenderWikiPreviewMobileSheet(tok, openSig, "HUVEC 培养 SOP", "关键参数", WikiPreviewData{
				Exists:       true,
				Title:        "HUVEC 培养 SOP",
				MarkdownBody: "### 关键参数\n- 传代比例：1:3",
				AnchorOffset: 0,
			}, WikiPreviewCallbacks{
				OnOpen: func(target, heading string) { opened = target },
			})
		})
	}, 402, 874)

	tt.Advance(400 * time.Millisecond)
	if !tt.HasText("HUVEC 培养 SOP") || !tt.HasText("传代比例：1:3") {
		t.Fatalf("mobile preview sheet missing content: %v", tt.Texts())
	}
	if err := tt.Click("打开"); err != nil {
		t.Fatalf("mobile sheet Click 打开: %v", err)
	}
	if opened != "HUVEC 培养 SOP" || openSig.Peek() {
		t.Fatalf("expected mobile sheet Open to navigate and close: opened=%q open=%t", opened, openSig.Peek())
	}
}
