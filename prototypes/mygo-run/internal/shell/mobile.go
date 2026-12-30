package shell

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/AsterUI/agent"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

const (
	mobileBreakpointWidth     = float32(680)
	mobilePullActionThresh    = float32(56)
	mobileDrawerWidthMax      = float32(320)
	mobileEdgeSwipeZoneWidth  = float32(18)
	mobileKeyboardInsetThresh = float32(120)
	mobileToolbarConfigFile   = "mobile_toolbar.json"
)

func mobileDockBottomMargin() float32 {
	if mobile.Current() == mobile.Material {
		return 12
	}
	return 8
}

// MobileToolbarActionSpec describes one customizable button in the mobile edit toolbar.
type MobileToolbarActionSpec struct {
	ID             string
	Group          string
	Label          string
	Icon           *ui.SVG
	Accent         bool
	DispatchAction string
}

// MobileToolbarConfig is the persisted JSON payload for mobile edit toolbar ordering and visibility.
type MobileToolbarConfig struct {
	MobileToolbarOrder  []string        `json:"mobileToolbarOrder,omitempty"`
	MobileToolbarHidden map[string]bool `json:"mobileToolbarHidden,omitempty"`
	PinnedFiles         []string        `json:"pinnedFiles,omitempty"`
}

type mobileExtraState struct {
	order                       []string
	hidden                      map[string]bool
	pinnedFiles                 map[string]bool
	pullWasReady                bool
	loadedVaultPath             string
	explicitConfig              bool
	calAgenda3Day               bool
	calAgendaInited             bool
	calAgendaExpanded           map[string]bool
	calModeInited               bool
	calStripPage                *ui.Signal[int]
	calStripInited              bool
	drawerX                     *ui.Signal[ui.Point]
	drawerDragging              *ui.Signal[bool]
	drawerShown                 *ui.Signal[ui.Point]
	lastSyncedDrawer            string
	revealClosingKind           string
	underlayCloseDrag           *ui.Signal[ui.Point]
	underlayDragging            *ui.Signal[bool]
	rightSwitcherOpen           bool
	lanAdvExpanded              bool
	mobileDrawerFilterTemplates bool
	mobileExplicitEditPaths     map[string]bool
	pullRefresh                 *ui.Signal[bool]
	mobileSettingsDetail        bool
	mobileSettingsLastOpen      bool
	mobileSciPadOpen            bool
	mobileSciPadTab             string
	swipeBackOffsets            map[string]*ui.Signal[ui.Point]
	swipeBackShown              map[string]*ui.Signal[ui.Point]
	swipeBackDragging           map[string]*ui.Signal[bool]
	editToolbarScroll           *ui.ScrollState
	dockHideAnim                *ui.Animated
	dockHideTarget              float32
	dockSwipeX                  *ui.Signal[ui.Point]
	nudges                      map[string]*ui.Animated
	intSigs                     map[string]*syncedSignal[int]
	strChoiceSigs               map[string]*syncedSignal[string]
	boolSigs                    map[string]*syncedSignal[bool]
	selectSigs                  map[string]any
	swipeStates                 map[string]*mobile.SwipeState
}

type syncedSignal[T comparable] struct {
	sig        *ui.Signal[T]
	lastSynced T
}

var (
	mobileExtraMu  sync.Mutex
	mobileExtraMap = map[*Shell]*mobileExtraState{}
)

func (s *Shell) mobileExtra() *mobileExtraState {
	mobileExtraMu.Lock()
	defer mobileExtraMu.Unlock()
	st, ok := mobileExtraMap[s]
	if !ok {
		st = &mobileExtraState{
			hidden:                  map[string]bool{},
			pinnedFiles:             map[string]bool{},
			mobileExplicitEditPaths: map[string]bool{},
			calAgenda3Day:           true,
			calStripPage:      ui.NewSignal(1),
			drawerX:           ui.NewSignal(ui.Point{}),
			drawerDragging:    ui.NewSignal(false),
			drawerShown:       ui.NewSignal(ui.Point{}),
			underlayCloseDrag: ui.NewSignal(ui.Point{}),
			underlayDragging:  ui.NewSignal(false),
			pullRefresh:       ui.NewSignal(false),
			swipeBackOffsets:  map[string]*ui.Signal[ui.Point]{},
			swipeBackShown:    map[string]*ui.Signal[ui.Point]{},
			swipeBackDragging: map[string]*ui.Signal[bool]{},
			editToolbarScroll: ui.NewScrollState(),
			dockSwipeX:        ui.NewSignal(ui.Point{}),
			nudges:            map[string]*ui.Animated{},
			intSigs:           map[string]*syncedSignal[int]{},
			strChoiceSigs:     map[string]*syncedSignal[string]{},
			boolSigs:          map[string]*syncedSignal[bool]{},
			selectSigs:        map[string]any{},
			swipeStates:       map[string]*mobile.SwipeState{},
		}
		mobileExtraMap[s] = st
	}
	return st
}

func syncPooledShellSignal[T comparable](m *map[string]*syncedSignal[T], key string, val T, onChange func(T)) *ui.Signal[T] {
	mobileExtraMu.Lock()
	if *m == nil {
		*m = map[string]*syncedSignal[T]{}
	}
	entry, ok := (*m)[key]
	if !ok {
		entry = &syncedSignal[T]{
			sig:        ui.NewSignal(val),
			lastSynced: val,
		}
		(*m)[key] = entry
	}
	syncPending := false
	if ok && val != entry.lastSynced {
		entry.lastSynced = val
		syncPending = entry.sig.Peek() != val
	} else if ok && entry.sig.Peek() != val {
		// External state may differ from signal if signal was updated elsewhere.
		syncPending = true
		entry.lastSynced = val
	}
	mobileExtraMu.Unlock()

	// Sync external value inside ui.Watch's apply callback (which runs outside the owned
	// render scope in MyGo's reactive runtime), preventing OwnedWrites warnings while
	// keeping immediate same-frame signal consistency.
	if syncPending || onChange != nil {
		if kit.SafeCurrentContext() != nil {
			initialized := false
			suppressSync := false
			ui.Watch(entry.sig.Get, func(cur, _ T) {
				if !initialized {
					initialized = true
					if syncPending && entry.sig.Peek() != val {
						suppressSync = true
						entry.sig.Set(val)
					}
					return
				}
				if suppressSync && cur == val {
					suppressSync = false
					return
				}
				suppressSync = false
				mobileExtraMu.Lock()
				entry.lastSynced = cur
				mobileExtraMu.Unlock()
				if onChange != nil {
					onChange(cur)
				}
			})
		}
	}
	return entry.sig
}

func (s *Shell) intSignal(key string, val int, onChange func(int)) *ui.Signal[int] {
	st := s.mobileExtra()
	return syncPooledShellSignal(&st.intSigs, key, val, onChange)
}

func (s *Shell) strChoiceSignal(key string, val string, onChange func(string)) *ui.Signal[string] {
	st := s.mobileExtra()
	return syncPooledShellSignal(&st.strChoiceSigs, key, val, onChange)
}

func (s *Shell) boolSignal(key string, val bool, onChange func(bool)) *ui.Signal[bool] {
	st := s.mobileExtra()
	return syncPooledShellSignal(&st.boolSigs, key, val, onChange)
}

// shellSharedPill mirrors craft.SharedPill with synchronous OnChange invocation in OnClick
// so ViewHost state updates happen deterministically within the same click frame.
func shellSharedPill[T comparable](
	tok theme.Tokens,
	selected *ui.Signal[T],
	options []craft.SharedPillOption[T],
	opts craft.SharedPillOptions,
	onChange func(T),
) ui.Element {
	pad := float32(tok.Spacing4)
	itemPadY := float32(tok.Spacing4)
	itemPadX := float32(tok.Spacing12)
	if opts.Compact {
		itemPadY = float32(tok.Spacing4) * 0.5
		itemPadX = float32(tok.Spacing8)
	}
	trackAttrs := []style.Attr{
		style.Direction(style.Horizontal),
		craft.RecessedWellStyle(tok.Tokens),
		style.Padding(pad),
		style.Radius(float32(tok.PillRadius)),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
	}
	if opts.FillWidth {
		trackAttrs = append(trackAttrs, style.Width(style.Fill))
	}
	track := ui.Row().Role(ui.RoleRadioGroup).BaseStyle(trackAttrs...)
	if opts.Label != "" {
		track.Label(opts.Label)
	}
	track.Children(func() {
		for _, opt := range options {
			opt := opt
			isSelected := func() bool {
				return selected != nil && selected.Get() == opt.Value
			}
			btnAttrs := []style.Attr{
				motion.TactilePress(),
				style.Padding(itemPadY, itemPadX),
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Disabled(style.Opacity(0.45)),
			}
			if !opt.Disabled {
				btnAttrs = append(btnAttrs, style.Hover(style.Background(tok.GhostHover)))
			}
			if opts.FillWidth {
				btnAttrs = append(btnAttrs, style.Grow(1), style.MinWidth(0))
			}
			btn := ui.ButtonBase().
				Role(ui.RoleRadio).
				Label(opt.Label).
				Checked(isSelected).
				Disabled(opt.Disabled).
				BaseStyle(btnAttrs...)
			btn.OnClick(func() {
				if opt.Disabled {
					return
				}
				if selected != nil {
					selected.Set(opt.Value)
				}
				if onChange != nil {
					onChange(opt.Value)
				}
			})
			btn.Children(func() {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
				).Children(func() {
					ui.Show(isSelected, func() {
						lensAnim := motion.SharedPillTransition(opts.MatchKey)
						if keyStr, ok := opts.MatchKey.(string); ok && keyStr != "" {
							lensAnim = theme.LiquidLens(keyStr)
						}
						ui.Box().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.Surface),
							style.BorderWidth(1),
							style.BorderColor(tok.Border),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient}),
							lensAnim,
						)
					})
				})
				fgColor := func() style.Color {
					if opt.Disabled {
						return tok.TextDisabled
					}
					if isSelected() {
						return tok.Text
					}
					return tok.TextMuted
				}
				fgWeight := func() style.Weight {
					if isSelected() {
						return style.Semibold
					}
					return style.Regular
				}
				ui.Row().Style(
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					if opt.Icon != nil {
						ui.Icon(opt.Icon).Style(
							style.Width(float32(tok.IconSm)),
							style.Height(float32(tok.IconSm)),
							style.TextColor(fgColor),
							style.NoShrink(true),
						)
					}
					ui.Text(opt.Label).Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(fgWeight),
						style.TextColor(fgColor),
						style.SingleLine(true),
					)
				})
			})
		}
	})
	return track
}

func (s *Shell) nudgeAnim(key string) *ui.Animated {
	st := s.mobileExtra()
	mobileExtraMu.Lock()
	defer mobileExtraMu.Unlock()
	if st.nudges == nil {
		st.nudges = map[string]*ui.Animated{}
	}
	anim, ok := st.nudges[key]
	if !ok || anim == nil {
		anim = theme.NewNudge()
		st.nudges[key] = anim
	}
	return anim
}

func (st *mobileExtraState) swipeBackSigs(key string) (*ui.Signal[ui.Point], *ui.Signal[ui.Point], *ui.Signal[bool]) {
	off, ok := st.swipeBackOffsets[key]
	if !ok {
		off = ui.NewSignal(ui.Point{})
		st.swipeBackOffsets[key] = off
	}
	shown, ok := st.swipeBackShown[key]
	if !ok {
		shown = ui.NewSignal(ui.Point{})
		st.swipeBackShown[key] = shown
	}
	drag, ok := st.swipeBackDragging[key]
	if !ok {
		drag = ui.NewSignal(false)
		st.swipeBackDragging[key] = drag
	}
	return off, shown, drag
}

func (st *mobileExtraState) swipeStateFor(key string) *mobile.SwipeState {
	if st.swipeStates == nil {
		st.swipeStates = map[string]*mobile.SwipeState{}
	}
	sw, ok := st.swipeStates[key]
	if !ok {
		sw = &mobile.SwipeState{}
		st.swipeStates[key] = sw
	}
	return sw
}

// DefaultMobileToolbarSpecs returns the canonical Obsidian-grade mobile edit toolbar actions.
func DefaultMobileToolbarSpecs() []MobileToolbarActionSpec {
	return []MobileToolbarActionSpec{
		// Scientific quick actions
		{ID: "at_entity", Group: "科研快捷", Label: "插入实体 @", Icon: lucide.AtSign()},
		{ID: "slash_module", Group: "科研快捷", Label: "插入模块 /", Icon: lucide.Slash()},
		{ID: "footnote", Group: "科研快捷", Label: "批注 [^]", Icon: lucide.MessageSquareQuote()},
		{ID: "nl_structure", Group: "科研快捷", Label: "自然语言转结构", Icon: lucide.Sparkles()},
		{ID: "camera_photo", Group: "科研快捷", Label: "现场拍照", Icon: lucide.Camera()},
		{ID: "timer", Group: "科研快捷", Label: "快捷计时", Icon: lucide.Timer(), DispatchAction: "open_timer"},
		{ID: "add_step", Group: "科研快捷", Label: "+步骤", Icon: lucide.ListPlus()},
		// Formatting & Structure
		{ID: "undo", Group: "排版与结构", Label: "撤销", Icon: lucide.Undo2()},
		{ID: "redo", Group: "排版与结构", Label: "重做", Icon: lucide.Redo2()},
		{ID: "heading", Group: "排版与结构", Label: "标题 H1–H3", Icon: lucide.Heading()},
		{ID: "bold", Group: "排版与结构", Label: "加粗", Icon: lucide.Bold()},
		{ID: "checklist", Group: "排版与结构", Label: "待办清单", Icon: lucide.ListChecks()},
		{ID: "bullet_list", Group: "排版与结构", Label: "无序列表", Icon: lucide.List()},
		{ID: "indent", Group: "排版与结构", Label: "增加缩进", Icon: lucide.ListIndentIncrease()},
		{ID: "outdent", Group: "排版与结构", Label: "减少缩进", Icon: lucide.ListIndentDecrease()},
		{ID: "move_block_up", Group: "排版与结构", Label: "上移块", Icon: lucide.ArrowUp()},
		{ID: "move_block_down", Group: "排版与结构", Label: "下移块", Icon: lucide.ArrowDown()},
		{ID: "fold_block", Group: "排版与结构", Label: "折叠块", Icon: lucide.FoldVertical()},
		// Mobile-native cursor/nav
		{ID: "cursor_left", Group: "光标与导航", Label: "光标左移", Icon: lucide.ChevronLeft()},
		{ID: "cursor_right", Group: "光标与导航", Label: "光标右移", Icon: lucide.ChevronRight()},
		{ID: "hide_keyboard", Group: "光标与导航", Label: "收起键盘", Icon: lucide.KeyboardOff()},
		{ID: "switch_nav", Group: "光标与导航", Label: "切换底部导航栏", Icon: lucide.LayoutGrid()},
	}
}

func normalizeToolbarActionID(id string) string {
	id = strings.TrimSpace(id)
	if id == "open_timer" {
		return "timer"
	}
	return id
}

func defaultToolbarSpecMap() map[string]MobileToolbarActionSpec {
	specs := DefaultMobileToolbarSpecs()
	m := make(map[string]MobileToolbarActionSpec, len(specs))
	for _, sp := range specs {
		m[sp.ID] = sp
	}
	return m
}

func normalizeMobileToolbarOrder(order []string) []string {
	defaults := DefaultMobileToolbarSpecs()
	specMap := defaultToolbarSpecMap()
	seen := make(map[string]bool, len(defaults))
	out := make([]string, 0, len(defaults))
	for _, raw := range order {
		id := normalizeToolbarActionID(raw)
		if _, ok := specMap[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, sp := range defaults {
		if !seen[sp.ID] {
			seen[sp.ID] = true
			out = append(out, sp.ID)
		}
	}
	return out
}

func (s *Shell) ensureToolbarConfigLoaded() {
	st := s.mobileExtra()
	vaultRoot := strings.TrimSpace(s.VaultPathInput)
	if vaultRoot != "" && st.loadedVaultPath != vaultRoot && !st.explicitConfig {
		_ = s.LoadMobileToolbarConfig()
	}
}

func (s *Shell) mobileToolbarConfigPath() string {
	root := strings.TrimSpace(s.VaultPathInput)
	if root == "" {
		return ""
	}
	return filepath.Join(root, vault.SystemDirName, mobileToolbarConfigFile)
}

// SaveMobileToolbarConfig persists the shell's mobile toolbar order, hidden actions,
// and pinned file paths into `<VaultRoot>/.asterlab/mobile_toolbar.json`.
func (s *Shell) SaveMobileToolbarConfig() error {
	p := s.mobileToolbarConfigPath()
	if p == "" {
		return nil
	}
	st := s.mobileExtra()
	order := normalizeMobileToolbarOrder(st.order)
	hidden := map[string]bool{}
	for k, v := range st.hidden {
		if v {
			hidden[normalizeToolbarActionID(k)] = true
		}
	}
	var pinned []string
	for k, v := range st.pinnedFiles {
		if v && k != "" {
			pinned = append(pinned, k)
		}
	}
	sort.Strings(pinned)
	payload := MobileToolbarConfig{
		MobileToolbarOrder:  order,
		MobileToolbarHidden: hidden,
		PinnedFiles:         pinned,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(p, data, 0o644)
	}
	return nil
}

// LoadMobileToolbarConfig reloads mobile toolbar ordering, visibility, and pinned file state from disk.
func (s *Shell) LoadMobileToolbarConfig() error {
	p := s.mobileToolbarConfigPath()
	if p == "" {
		return nil
	}
	st := s.mobileExtra()
	st.loadedVaultPath = strings.TrimSpace(s.VaultPathInput)
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var payload MobileToolbarConfig
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	st.order = normalizeMobileToolbarOrder(payload.MobileToolbarOrder)
	st.hidden = map[string]bool{}
	for k, v := range payload.MobileToolbarHidden {
		if v {
			st.hidden[normalizeToolbarActionID(k)] = true
		}
	}
	st.pinnedFiles = map[string]bool{}
	for _, rel := range payload.PinnedFiles {
		if rel != "" {
			st.pinnedFiles[rel] = true
		}
	}
	return nil
}

// MobileToolbarOrder returns a copy of the ordered mobile toolbar action IDs.
func (s *Shell) MobileToolbarOrder() []string {
	s.ensureToolbarConfigLoaded()
	st := s.mobileExtra()
	return normalizeMobileToolbarOrder(st.order)
}

// SetMobileToolbarOrder updates the mobile edit toolbar order and persists it.
func (s *Shell) SetMobileToolbarOrder(order []string) {
	st := s.mobileExtra()
	st.order = normalizeMobileToolbarOrder(order)
	st.explicitConfig = true
	_ = s.SaveMobileToolbarConfig()
	s.notifySettingsChanged()
}

// MobileToolbarHidden returns a copy of the hidden action ID map.
func (s *Shell) MobileToolbarHidden() map[string]bool {
	s.ensureToolbarConfigLoaded()
	st := s.mobileExtra()
	out := make(map[string]bool, len(st.hidden))
	for k, v := range st.hidden {
		if v {
			out[k] = true
		}
	}
	return out
}

// SetMobileToolbarHidden replaces the hidden action map and persists it.
func (s *Shell) SetMobileToolbarHidden(hidden map[string]bool) {
	st := s.mobileExtra()
	st.hidden = map[string]bool{}
	for k, v := range hidden {
		if v {
			st.hidden[normalizeToolbarActionID(k)] = true
		}
	}
	st.explicitConfig = true
	_ = s.SaveMobileToolbarConfig()
	s.notifySettingsChanged()
}

// MobileToolbarOrderedSpecs returns all known toolbar actions in current customized order.
func (s *Shell) MobileToolbarOrderedSpecs() []MobileToolbarActionSpec {
	order := s.MobileToolbarOrder()
	specMap := defaultToolbarSpecMap()
	out := make([]MobileToolbarActionSpec, 0, len(order))
	for _, id := range order {
		if sp, ok := specMap[id]; ok {
			out = append(out, sp)
		}
	}
	return out
}

// IsMobileToolbarActionVisible reports whether an action ID is currently shown in the toolbar.
func (s *Shell) IsMobileToolbarActionVisible(id string) bool {
	s.ensureToolbarConfigLoaded()
	st := s.mobileExtra()
	return !st.hidden[normalizeToolbarActionID(id)]
}

// SetMobileToolbarActionVisible shows or hides a toolbar action and persists the change.
func (s *Shell) SetMobileToolbarActionVisible(id string, visible bool) {
	st := s.mobileExtra()
	norm := normalizeToolbarActionID(id)
	if st.hidden == nil {
		st.hidden = map[string]bool{}
	}
	if visible {
		delete(st.hidden, norm)
	} else {
		st.hidden[norm] = true
	}
	st.explicitConfig = true
	_ = s.SaveMobileToolbarConfig()
	s.notifySettingsChanged()
}

// MoveMobileToolbarAction moves an action up (delta < 0) or down (delta > 0) in toolbar order.
func (s *Shell) MoveMobileToolbarAction(id string, delta int) bool {
	if delta == 0 {
		return false
	}
	order := s.MobileToolbarOrder()
	norm := normalizeToolbarActionID(id)
	idx := -1
	for i, cur := range order {
		if cur == norm {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	target := idx + delta
	if target < 0 {
		target = 0
	}
	if target >= len(order) {
		target = len(order) - 1
	}
	if target == idx {
		return false
	}
	order[idx], order[target] = order[target], order[idx]
	s.SetMobileToolbarOrder(order)
	return true
}

// ResetMobileToolbarConfig restores the default action order and visibility.
func (s *Shell) ResetMobileToolbarConfig() {
	st := s.mobileExtra()
	st.order = normalizeMobileToolbarOrder(nil)
	st.hidden = map[string]bool{}
	st.explicitConfig = true
	_ = s.SaveMobileToolbarConfig()
	s.notifySettingsChanged()
}

// IsFilePinned reports whether a vault file is pinned in the mobile file tree.
func (s *Shell) IsFilePinned(relPath string) bool {
	s.ensureToolbarConfigLoaded()
	st := s.mobileExtra()
	return st.pinnedFiles[relPath]
}

// TogglePinFile toggles the pinned state for a vault file and persists it.
func (s *Shell) TogglePinFile(relPath string) bool {
	if relPath == "" {
		return false
	}
	st := s.mobileExtra()
	if st.pinnedFiles == nil {
		st.pinnedFiles = map[string]bool{}
	}
	next := !st.pinnedFiles[relPath]
	if next {
		st.pinnedFiles[relPath] = true
	} else {
		delete(st.pinnedFiles, relPath)
	}
	st.explicitConfig = true
	_ = s.SaveMobileToolbarConfig()
	return next
}

// HandleMobileBack dismisses one active mobile overlay/drawer/modal layer at a time,
// falling back to navigation history before returning false so the OS can background the app.
func (s *Shell) HandleMobileBack() bool {
	if s == nil {
		return false
	}
	if s.dismissActiveNousOverlay() {
		return true
	}
	if s.Layers.HasOpen() {
		return s.Layers.DismissTop()
	}
	switch {
	case s.PaletteOpen:
		s.PaletteOpen = false
		return true
	case s.GlobalSearchOpen:
		s.GlobalSearchOpen = false
		return true
	case s.MobileNousSheetOpen:
		s.MobileNousSheetOpen = false
		return true
	case s.MobileMaterialsOpen:
		s.MobileMaterialsOpen = false
		return true
	case s.MobileMenuSheetOpen:
		s.MobileMenuSheetOpen = false
		return true
	case s.VaultSettingsOpen:
		extra := s.mobileExtra()
		if extra.mobileSettingsDetail {
			extra.mobileSettingsDetail = false
			return true
		}
		s.VaultSettingsOpen = false
		extra.mobileSettingsLastOpen = false
		return true
	case s.newFolderDialogOpen:
		s.newFolderDialogOpen = false
		return true
	case s.VaultLauncherOpen:
		s.VaultLauncherOpen = false
		return true
	case s.FeedbackOpen:
		s.FeedbackOpen = false
		return true
	case s.WelcomeOpen:
		s.WelcomeOpen = false
		return true
	case s.TourOpen:
		s.TourOpen = false
		return true
	case s.DayPopoverOpen:
		s.DayPopoverOpen = false
		return true
	case s.MobileTabSwitcherOpen:
		s.MobileTabSwitcherOpen = false
		return true
	case s.mobileExtra().mobileSciPadOpen:
		s.mobileExtra().mobileSciPadOpen = false
		return true
	case s.MobileDrawer != "":
		s.closeMobileDrawer(s.mobileExtra())
		return true
	case s.CanBack():
		s.GoBack()
		return true
	default:
		return false
	}
}

// SetInitialMobilePrefs loads persisted mobile shell preferences without letting
// EnsureMobileDefaults overwrite explicitly saved false booleans back to true.
func (s *Shell) SetInitialMobilePrefs(pullAction string, autoHideDock, editToolbar bool) {
	if pullAction == "" {
		pullAction = "palette"
	}
	s.MobilePullAction = pullAction
	s.MobileAutoHideDock = autoHideDock
	s.MobileEditToolbar = editToolbar
	s.mobilePrefsInited = true
}

// EnsureMobileDefaults initializes Obsidian Mobile v2 shell defaults once without
// overriding explicit user preferences loaded from disk.
func (s *Shell) EnsureMobileDefaults() {
	if s.MobilePullAction == "" {
		s.MobilePullAction = "palette"
	}
	if !s.mobilePrefsInited {
		s.mobilePrefsInited = true
		if !s.MobileAutoHideDock {
			s.MobileAutoHideDock = true
		}
		if !s.MobileEditToolbar {
			s.MobileEditToolbar = true
		}
	}
}

// PeekMobileLayout reports mobile layout without subscribing the caller to
// the viewport size signal, avoiding unbound-read warnings inside view bodies.
func (s *Shell) PeekMobileLayout() bool {
	if s.ForceMobilePreview || runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	c := currentUIContext()
	if c == nil {
		return false
	}
	w := c.Size().Peek().Width
	return w > 0 && w < mobileBreakpointWidth
}

// IsMobileLayout reports whether AsterLab should adapt its workspace chrome to
// single-pane touch-friendly mobile ergonomics (narrow viewport < 680dp, mobile OS,
// or user-toggled mobile preview in Settings).
func (s *Shell) IsMobileLayout() bool {
	if s.ForceMobilePreview || runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	c := currentUIContext()
	if c == nil {
		return false
	}
	w := c.Size().Peek().Width
	return w > 0 && w < mobileBreakpointWidth
}

func (s *Shell) mobileDefaultOpenModeForPath(filePath string) ViewMode {
	if s == nil {
		return ModeLab
	}
	if filePath != "" && s.mobileExtra().mobileExplicitEditPaths[filePath] {
		return ModeEdit
	}
	return ModeLab
}

func (s *Shell) markMobileExplicitEditMode(filePath string, edit bool) {
	if s == nil || filePath == "" {
		return
	}
	extra := s.mobileExtra()
	if extra.mobileExplicitEditPaths == nil {
		extra.mobileExplicitEditPaths = map[string]bool{}
	}
	if edit {
		extra.mobileExplicitEditPaths[filePath] = true
	} else {
		delete(extra.mobileExplicitEditPaths, filePath)
	}
}

// openFileFromMobileSurface opens a file from a mobile drawer/tree/calendar/home entry
// in ModeLab unless the user explicitly toggled that file to Edit mode in this session.
// Even when a desktop-restored tab already existed in ModeEdit (or settings defaulted
// DefaultOpenMode to "edit"), this guarantees anti-accidental-touch ModeLab on Mobile.
func (s *Shell) openFileFromMobileSurface(filePath, title string) {
	s.EnsureTabs()
	mode := s.mobileDefaultOpenModeForPath(filePath)
	s.OpenFileInPane(s.ActivePaneID, filePath, title, mode, false)
	if pane := s.ActivePane(); pane != nil {
		for i := range pane.Tabs {
			if pane.Tabs[i].Kind == TabFile && pane.Tabs[i].FilePath == filePath {
				if mode == ModeLab && pane.Tabs[i].Mode == ModeEdit {
					pane.Tabs[i].Mode = ModeLab
					s.notifyTabChange(pane.Tabs[i])
				} else if mode == ModeEdit && pane.Tabs[i].Mode == ModeLab {
					pane.Tabs[i].Mode = ModeEdit
					s.notifyTabChange(pane.Tabs[i])
				}
				break
			}
		}
	}
}

// MobileContentScrollState returns the tracked ui.ScrollState for the currently
// active mobile tab so upward/downward scrolling can drive floating dock auto-hide
// and top pull-down Quick Action cleanly.
func (s *Shell) MobileContentScrollState() *ui.ScrollState {
	if s.mobileScrollStates == nil {
		s.mobileScrollStates = map[string]*ui.ScrollState{}
	}
	key := "default"
	if t := s.ActiveTab(); t != nil && t.ID != "" {
		key = t.ID
	}
	st, ok := s.mobileScrollStates[key]
	if !ok {
		st = ui.NewScrollState()
		s.mobileScrollStates[key] = st
	}
	return st
}

// MobileTopReserve returns top clearance below the floating iOS/Android Liquid Glass controls
// (left drawer orb + right mode/more pill) when Liquid Glass is active.
// MyGo's root already applies system status/cutout SafeArea padding via padInsets, so this excludes SafeArea.
func (s *Shell) MobileTopReserve() float32 {
	c := ui.Current()
	tok := peekTokens(c)
	if !tok.LiquidGlass {
		return 0
	}
	// Floating orb/pill sit at Top(4) with Height(40) = 44px; reserve 56px so headings never clip beneath them.
	return 56
}

// MobileBottomReserve returns the bottom clearance inside the root SafeArea needed so scrolled
// content clears the floating bottom capsule or expanded Scientific Panel cleanly without double-counting system bottom SafeArea.
func (s *Shell) MobileBottomReserve() float32 {
	if s.isMobileSciPadVisible(s.ActiveTab()) {
		return mobileSciPadReserve
	}
	return 48 + mobileDockBottomMargin() + 8
}

func (s *Shell) updateMobileScrollBehavior() {
	st := s.MobileContentScrollState()
	if s.mobileLastScrollY == nil {
		s.mobileLastScrollY = map[string]float32{}
	}
	key := "default"
	if t := s.ActiveTab(); t != nil && t.ID != "" {
		key = t.ID
	}
	prevY := s.mobileLastScrollY[key]
	curY := st.Y()
	dy := curY - prevY
	s.mobileLastScrollY[key] = curY

	if !s.MobileAutoHideDock || s.MobileDrawer != "" || s.MobileTabSwitcherOpen || s.MobileMaterialsOpen {
		if !s.MobileAutoHideDock {
			s.MobileDockHidden = false
		}
		return
	}
	if curY <= 12 || dy < -4 {
		s.MobileDockHidden = false
	} else if dy > 6 && curY > 36 {
		s.MobileDockHidden = true
	}
}

func (s *Shell) mobilePullActionLabel() string {
	switch s.MobilePullAction {
	case "new_exp":
		return "新建今日实验"
	case "calc":
		return "速算与计时器"
	case "tree":
		return "展开实验库"
	default:
		return "命令面板 / 快速切换"
	}
}

func (s *Shell) executeMobilePullAction() {
	switch s.MobilePullAction {
	case "new_exp":
		s.MobileDrawer = ""
		s.MobileTabSwitcherOpen = false
		s.MobileMaterialsOpen = false
		s.triggerVaultNewFile("")
	case "calc":
		s.MobileMaterialsOpen = false
		s.RightTab = 1
		s.MobileDrawer = "outline"
	case "tree":
		s.MobileMaterialsOpen = false
		s.MobileDrawer = "tree"
	default:
		s.MobileDrawer = ""
		s.MobileTabSwitcherOpen = false
		s.MobileMenuSheetOpen = false
		s.MobileMaterialsOpen = false
		s.PaletteMode = ""
		s.signalPool().String("palette-mode", &s.PaletteMode).Set("")
		s.resetExternalLookupState()
		s.PaletteOpen = true
		s.PaletteCursor = 0
	}
}

// HandleMobilePullRefresh wires native OS pull-to-refresh (iOS rubber band / Android overscroll)
// on top-level mobile scroll views to trigger the configured Quick Action.
func (s *Shell) HandleMobilePullRefresh(el ui.Element) {
	c := ui.Current()
	if s == nil || c == nil || !s.PeekMobileLayout() {
		return
	}
	extra := s.mobileExtra()
	el.PullToRefresh(extra.pullRefresh, func() {
		extra.pullRefresh.Set(false)
		mygo.Haptics.Success()
		s.executeMobilePullAction()
		s.Invalidate()
	})
}

// renderMobileSwipeBackContainer wraps a full-screen mobile page in ui.Overlay with
// native horizontal right-swipe-to-go-back physics.
func (s *Shell) renderMobileSwipeBackContainer(
	key string,
	tok theme.Tokens,
	onBack func(),
	content func(),
) {
	c := ui.Current()
	vw := c.Size().Peek().Width
	if vw <= 0 {
		vw = 402
	}
	offsetSig, shownSig, draggingSig := s.mobileExtra().swipeBackSigs(key)
	// Emit backdrop scrim BEFORE panel in Z-order so full-screen overlays keep full brightness.
	ui.Box().Key(key+"-scrim").Style(
		style.Position(style.Absolute),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Scrim),
		style.Opacity(func() float32 {
			return float32(1) - max(0, min(1, shownSig.Get().X/max(vw, 1)))
		}),
		theme.MobileOverlayFadeTransition(),
	).PassThrough(true)

	panel := ui.Column().Key(key).Style(
		style.Position(style.Absolute),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Canvas),
		style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 32, Spread: 0, Color: tok.ShadowColor}),
		theme.MobilePagePushTransition(),
	).Modal()
	if onBack != nil {
		panel.Draggable(offsetSig, ui.DraggableOptions{
			Axis:      style.Horizontal,
			Bounds:    &ui.Rect{X: 0, W: vw},
			Rigid:     true,
			Animation: theme.MotionPagePush,
			Snap:      ui.Nearest(ui.Point{}, ui.Point{X: vw}),
			Dragging:  draggingSig,
			Shown:     shownSig,
			OnSettle: func(at ui.Point) {
				if at.X > vw*0.45 {
					offsetSig.Set(ui.Point{})
					shownSig.Set(ui.Point{})
					mygo.Haptics.Light()
					onBack()
					s.Invalidate()
				} else if at.X != 0 {
					offsetSig.Set(ui.Point{})
				}
			},
		})
	}
	panel.Children(content)
}

func (s *Shell) renderMobileWorkbench(tok theme.Tokens) {
	c := ui.Current()
	s.EnsureTabs()
	s.EnsureMobileDefaults()
	if ex := s.mobileExtra(); !ex.calModeInited {
		ex.calModeInited = true
		if s.CalendarMode == 0 {
			s.CalendarMode = 1
		}
	}
	s.ensureToolbarConfigLoaded()
	tok = s.SyncThemeLook()
	scrollSt := s.MobileContentScrollState()
	ui.Watch(scrollSt.Y, func(curY, _ float32) {
		prevHidden := s.MobileDockHidden
		s.updateMobileScrollBehavior()
		if s.MobileDockHidden != prevHidden {
			s.Invalidate()
		}
	})

	ui.Shortcut(0, ui.KeyEscape, func() {
		if s.HandleMobileBack() {
			s.Invalidate()
		}
	})

	// MyGo's runtime padInsets already pads the window root for OS SafeArea bars/cutouts/IME.
	// Only add sidebar.HeaderHeight when a desktop window is narrowed into mobile preview.
	var topInset float32
	if s.window != nil {
		topInset = kit.SidebarHeaderHeight()
	}
	activeTab := s.ActiveTab()
	activePane := s.findPane(s.ActivePaneID)
	if activePane == nil {
		activePane = s.firstLeaf(s.RootPane)
	}
	vw := c.Size().Peek().Width
	sheetMaxW := mobileDrawerWidthMax
	if vw > 0 && vw*0.84 < sheetMaxW {
		sheetMaxW = vw * 0.84
	}
	if sheetMaxW < 240 {
		sheetMaxW = 240
	}

	if s.MobilePullOffset >= mobilePullActionThresh {
		s.MobilePullOffset = 0
		s.executeMobilePullAction()
	}
	extra := s.mobileExtra()

	rootBox := ui.Box().Key("mobile-workbench-root").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(topInset, 0, 0, 0))
	c.Root().Style(style.Background(tok.Canvas))
	theme.PaintCanvasBackground(rootBox, tok)
	rootBox.Children(func() {
		if s.MobileDrawer != extra.lastSyncedDrawer {
			if s.MobileDrawer == "" && extra.lastSyncedDrawer != "" {
				extra.revealClosingKind = extra.lastSyncedDrawer
			} else if s.MobileDrawer != "" {
				extra.revealClosingKind = ""
			}
			var targetX float32
			switch s.MobileDrawer {
			case "tree":
				targetX = sheetMaxW
			case "outline":
				targetX = -sheetMaxW
			}
			extra.drawerX = ui.NewSignal(ui.Point{X: targetX})
			extra.lastSyncedDrawer = s.MobileDrawer
			extra.underlayCloseDrag = ui.NewSignal(ui.Point{})
			if s.MobileDrawer != "outline" {
				extra.rightSwitcherOpen = false
			}
		}
		if curX := extra.drawerX.Peek().X; curX > sheetMaxW {
			extra.drawerX = ui.NewSignal(ui.Point{X: sheetMaxW})
		} else if curX < -sheetMaxW {
			extra.drawerX = ui.NewSignal(ui.Point{X: -sheetMaxW})
		}

		modalBlocking := s.MobileTabSwitcherOpen || s.MobileMenuSheetOpen || s.MobileMaterialsOpen || s.AnyModalOpen()

		drawerViewport := ui.Box().Key("mb-drawer-viewport").Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip))
		drawerViewport.Children(func() {
			// Layer 0 (Underlay, z=0): Left & Right drawers sit underneath the main workspace panel
			// like Obsidian Mobile; dragging the main stage reveals them 1:1 without mounting overlays.
			ui.Show(func() bool {
				return s.MobileDrawer == "tree" || extra.drawerX.Get().X > 1 || extra.revealClosingKind == "tree"
			}, func() {
				s.renderMobileLeftUnderlay(tok, extra, sheetMaxW, modalBlocking)
			})
			ui.Show(func() bool {
				showLeft := s.MobileDrawer == "tree" || extra.drawerX.Get().X > 1 || extra.revealClosingKind == "tree"
				return !showLeft && (s.MobileDrawer == "outline" || extra.drawerX.Get().X < -1 || extra.revealClosingKind == "outline")
			}, func() {
				s.renderMobileRightUnderlay(tok, extra, sheetMaxW, activeTab, modalBlocking)
			})

			// Layer 1 (Main Workspace Stage, z=1): ONE persistent Draggable container across open/close/drag
			// so finger momentum and spring settle never stutter or drop frames.
			drawerProg := motion.NewUnifiedProgress(float32(math.Abs(float64(extra.drawerX.Peek().X))) / max(1, sheetMaxW))
			stageWrap := ui.Box().Key("mb-main-stage").Style(
				style.Position(style.Absolute),
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Background(tok.Canvas),
				style.Radius(drawerProg.CornerRadius(0, float32(tok.PanelRadius))),
				style.Overflow(style.Clip),
			)
			theme.ApplySheetBackdropDepth(stageWrap, s.MobileMenuSheetOpen || s.MobileTabSwitcherOpen || s.MobileMaterialsOpen)
			if s.MobileDrawer != "" || math.Abs(float64(extra.drawerX.Peek().X)) > 1 {
				stageWrap.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 24, Spread: 0, Color: tok.ShadowColor.Alpha(drawerProg.ScrimAlpha(1.0))}))
			}
			if !modalBlocking {
				dragAnim := theme.MotionDrawer
				if extra.underlayDragging.Peek() {
					dragAnim = ui.Animation{Duration: time.Millisecond}
				}
				stageBounds := &ui.Rect{X: -sheetMaxW, W: 2 * sheetMaxW}
				stageSnap := ui.Nearest(ui.Point{X: -sheetMaxW}, ui.Point{}, ui.Point{X: sheetMaxW})
				switch s.MobileDrawer {
				case "tree":
					stageBounds = &ui.Rect{X: 0, W: sheetMaxW}
					stageSnap = ui.Nearest(ui.Point{}, ui.Point{X: sheetMaxW})
				case "outline":
					stageBounds = &ui.Rect{X: -sheetMaxW, W: sheetMaxW}
					stageSnap = ui.Nearest(ui.Point{X: -sheetMaxW}, ui.Point{})
				}
				stageWrap.Draggable(extra.drawerX, ui.DraggableOptions{
					Axis:      style.Horizontal,
					Bounds:    stageBounds,
					Rigid:     true,
					Animation: dragAnim,
					Snap:      stageSnap,
					Dragging:  extra.drawerDragging,
					Shown:     extra.drawerShown,
					OnSettle: func(at ui.Point) {
						if extra.underlayDragging.Peek() {
							return
						}
						nextDrawer := ""
						switch {
						case at.X > sheetMaxW*0.5:
							nextDrawer = "tree"
							if at.X != sheetMaxW {
								extra.drawerX.Set(ui.Point{X: sheetMaxW})
							}
						case at.X < -sheetMaxW*0.5:
							nextDrawer = "outline"
							if at.X != -sheetMaxW {
								extra.drawerX.Set(ui.Point{X: -sheetMaxW})
							}
						default:
							if at.X != 0 {
								extra.drawerX.Set(ui.Point{})
							}
						}
						if nextDrawer != s.MobileDrawer {
							if nextDrawer == "" && s.MobileDrawer != "" {
								extra.revealClosingKind = s.MobileDrawer
							} else if nextDrawer != "" {
								extra.revealClosingKind = ""
							}
							s.MobileDrawer = nextDrawer
							extra.lastSyncedDrawer = nextDrawer
							if nextDrawer != "outline" {
								extra.rightSwitcherOpen = false
							}
							mygo.Haptics.Light()
							s.Invalidate()
						}
						if extra.revealClosingKind != "" && math.Abs(float64(at.X)) <= 1 {
							extra.revealClosingKind = ""
							s.Invalidate()
						}
					},
				})
			}

			stageWrap.Children(func() {
				isReviewMode := activeTab != nil && activeTab.Kind == TabFile && activeTab.Mode == ModeReview
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					if !tok.LiquidGlass && !isReviewMode {
						s.renderMobileDockedTopChrome(tok, activeTab)
					}

					stageBody := ui.Box().Key("mb-body-stage").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
					stageBody.Children(func() {
						// 1A. Primary Tab Content (extendUnderBottom preserved: NO hard .Clip() on bottom edge)
						contentLayer := ui.Box().Key("mb-content-layer").Style(style.Width(style.Fill), style.Height(style.Fill))
						if !s.MobileDockHidden && !isReviewMode {
							// Deeper 13% feather zone so scrolled text dissolves gently above the floating capsule dock
							motion.EdgeFadeYWith(contentLayer, false, true, 0.13)
						}
						contentLayer.Children(func() {
							if activeTab != nil {
								switch activeTab.Kind {
								case TabHome:
									s.homeView()
								case TabCalendar:
									s.calendarHomeView()
								case TabPantry, TabWorkbench:
									if s.RenderPantryContent != nil {
										s.RenderPantryContent()
									} else if s.Content != nil {
										s.Content()
									}
								case TabGallery:
									if s.RenderGalleryContent != nil {
										s.RenderGalleryContent()
									} else if s.OnOpenLabGallery != nil {
										s.OnOpenLabGallery()
									}
								case TabChat:
									s.renderWorkspaceChatTab(tok, *activeTab)
								default:
									if isReviewMode {
										s.renderMobileReviewShell(tok, activePane, activeTab)
									} else if s.RenderTabContent != nil && activePane != nil {
										s.RenderTabContent(activePane, *activeTab)
									} else if s.Content != nil {
										s.Content()
									} else {
										s.renderEmptyTabFallback(tok, true)
									}
								}
							} else {
								s.renderEmptyTabFallback(tok, true)
							}
						})

						// 1B. Floating Obsidian iOS 26 Top Bar (Open center, left circular orb + right twin-icon pill)
						if tok.LiquidGlass && !isReviewMode {
							topBar := ui.Box().Key("mb-top-bar-static").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0)).PassThrough(true)
							topBar.Children(func() {
								s.renderMobileGlassTopBar(tok, activeTab)
							})
						}

						// 1C. Centered Compact Icon-Only Liquid Glass Bottom Capsule
						dockStatic := ui.Box().Key("mb-dock-static").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true)
						dockStatic.Children(func() {
							s.renderMobileFloatingBottomBar(tok, activePane, activeTab)
						})

						// 1D. Precision Vernier Scrub Rail (Cut 3B)
						vernierHost := ui.Box().Key("mb-vernier-rail-host").Style(
							style.Position(style.Absolute),
							style.Left(0),
							style.Right(0),
							style.Bottom(s.MobileBottomReserve()),
						).PassThrough(true)
						vernierHost.Children(func() {
							interact.VernierScrubRail(tok.Tokens, asterdoc.SharedInteractController(), interact.DragHooks[float64]{})
						})
					})
				})

				// Tap peeking main workspace strip to dismiss open drawer; dragging anywhere on it slides stageWrap smoothly.
				if s.MobileDrawer != "" {
					peekW := max(float32(0), vw-sheetMaxW)
					veilAttrs := []style.Attr{
						style.Position(style.Absolute),
						style.Top(0),
						style.Bottom(0),
						style.Background(tok.Scrim),
						style.Opacity(0.55),
					}
					if peekW > 0 {
						veilAttrs = append(veilAttrs, style.Width(peekW))
						if s.MobileDrawer == "outline" {
							veilAttrs = append(veilAttrs, style.Right(0))
						} else {
							veilAttrs = append(veilAttrs, style.Left(0))
						}
					} else {
						veilAttrs = append(veilAttrs, style.Width(style.Fill))
					}
					veil := ui.ButtonBase().Key("mb-stage-veil").Style(veilAttrs...).Label("关闭侧边栏")
					veil.OnClick(func() {
						s.closeMobileDrawer(extra)
						s.Invalidate()
					})
				}
			})
		})

		// 3. Obsidian-style Tab Switcher Card Overview
		if s.MobileTabSwitcherOpen {
			s.renderMobileTabSwitcherOverlay(tok, activePane, activeTab)
		}

		// 4. Obsidian iOS Ribbon Quick Options Bottom Sheet (≡ button) & AsterNous / Materials Sheets
		s.renderMobileRibbonMenuSheet(tok)
		s.renderMobileNousSheet(tok)
		if s.MobileMaterialsOpen && s.RenderMobileMaterials != nil {
			s.renderMobileMaterialsSheet(tok)
		}
	})

	s.renderCommandPalette()
	s.renderGlobalSearchModal()
	s.renderVaultDialogs()
	s.renderSyncModals(tok)
	s.renderFeedbackDialog()
	s.renderWelcomeDialog()
	s.renderSpotlightTour(tok)
	if s.RenderOverlays != nil {
		s.RenderOverlays()
	}
	components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
	components.Toasts()
}

func (s *Shell) renderMobileGlassTopBar(tok theme.Tokens, activeTab *WorkspaceTab) {
	// Soft atmospheric top scroll feather so scrolled headings melt gently at top edge
	ui.Box().Key("mb-top-scroll-edge").Style(
		style.Position(style.Absolute),
		style.Top(0),
		style.Left(0),
		style.Right(0),
		style.Height(56),
		ui.GradientFill(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: tok.Canvas, At: 0},
				{Color: tok.Canvas.Alpha(0), At: 1},
			},
		}),
	).PassThrough(true)

	// Left: Standalone 40x40 circular Liquid Glass sidebar button (matches Obsidian iOS)
	leftOrb := ui.ButtonBase().Key("mb-top-sidebar").Style(
		style.Position(style.Absolute),
		style.Top(float32(tok.Spacing4)),
		style.Left(14),
		style.Width(40),
		style.Height(40),
		style.Radius(float32(tok.PillRadius)),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Label("打开实验库抽屉")
	theme.ApplyCapsuleGlass(leftOrb, tok, true)
	theme.ApplyMobileTouchPress(leftOrb)
	leftOrb.Children(func() {
		ui.Icon(lucide.PanelLeft()).Style(style.Width(18), style.Height(18), style.TextColor(tok.Text))
	})
	leftOrb.OnClick(func() {
		if s.MobileDrawer == "tree" {
			s.MobileDrawer = ""
		} else {
			s.MobileDrawer = "tree"
		}
		s.Invalidate()
	})

	if s.PendingSyncConflictCount() > 0 && !s.SyncConflictModalOpen {
		ui.Row().Key("mb-top-conflict-pill-wrap").Style(
			style.Position(style.Absolute),
			style.Top(float32(tok.Spacing4)),
			style.Left(62),
			style.Right(102),
			style.Height(40),
			style.Align(style.Center),
			style.Justify(style.Center),
		).PassThrough(true).Children(func() {
			s.RenderSyncConflictStatusPill(tok)
		})
	}

	// Right: Clean twin-icon merged Liquid Glass pill (Zero nested boxes!)
	rightPill := ui.Row().Key("mb-top-right-pill").Style(style.Position(style.Absolute), style.Top(float32(tok.Spacing4)), style.Right(14), style.Height(40), style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Align(style.Center), style.Gap(2))
	theme.ApplyCapsuleGlass(rightPill, tok, false)
	rightPill.Children(func() {
		pillIcon := func(key string, icon *ui.SVG, label string, active bool, onClick func()) ui.Element {
			btn := ui.ButtonBase().Key("mb-tr-"+key).Style(
				style.Width(36),
				style.Height(36),
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
			).Label(label)
			theme.ApplyMobileTouchPress(btn)
			fg := tok.Text
			if active {
				fg = tok.Accent
			}
			btn.Children(func() {
				ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(fg))
			})
			btn.OnClick(func() {
				onClick()
				s.Invalidate()
			})
			return btn
		}

		hasMountedDoc := activeTab != nil && activeTab.Kind == TabFile && (activeTab.Mode == ModeReview || s.RenderTabContent != nil || s.Content != nil)
		if hasMountedDoc {
			if activeTab.Mode == ModeEdit {
				pillIcon("mode-lab", lucide.FlaskConical(), "切换到实验模式（防误触）", false, func() {
					s.MobileDockForceNav = false
					s.markMobileExplicitEditMode(activeTab.FilePath, false)
					s.SetActiveTabMode(ModeLab)
				})
			} else {
				pillIcon("mode-edit", lucide.PenLine(), "切换到编辑态", false, func() {
					s.MobileDockForceNav = false
					s.markMobileExplicitEditMode(activeTab.FilePath, true)
					s.SetActiveTabMode(ModeEdit)
				})
			}
			moreB := ui.ButtonBase().Key("mb-tr-more").Style(
				style.Width(36),
				style.Height(36),
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
			).Label("文档与更多操作")
			theme.ApplyMobileTouchPress(moreB)
			moreB.Children(func() {
				ui.Icon(lucide.Ellipsis()).Style(style.Width(18), style.Height(18), style.TextColor(tok.Text))
			})
			s.attachMobileDocMenu(moreB, activeTab)
		} else {
			pillIcon("calc", lucide.Calculator(), "速算与计时器", s.MobileDrawer == "outline", func() {
				s.RightTab = 1
				if s.MobileDrawer == "outline" {
					s.MobileDrawer = ""
				} else {
					s.MobileDrawer = "outline"
				}
			})
			pillIcon("search", lucide.Search(), "快速打开", false, func() {
				s.PaletteMode = ""
				s.signalPool().String("palette-mode", &s.PaletteMode).Set("")
				s.resetExternalLookupState()
				s.PaletteOpen = true
				s.PaletteCursor = 0
			})
		}
	})
}

func (s *Shell) attachMobileDocMenu(trigger ui.Element, activeTab *WorkspaceTab) {
	s.shellMenuButton(trigger, func(m *shellMenu) {
		m.Item("步骤大纲与速算").OnClick(func() {
			s.MobileDrawer = "outline"
		})
		m.Item("快速打开命令").OnClick(func() {
			s.PaletteMode = "commands"
			s.signalPool().String("palette-mode", &s.PaletteMode).Set("commands")
			s.resetExternalLookupState()
			s.PaletteOpen = true
			s.PaletteCursor = 0
		})
		m.Separator()
		msLbl := "科学手稿视图"
		if activeTab.Mode == ModeManuscript {
			msLbl = "返回可视化编辑"
		}
		m.Item(msLbl).OnClick(func() {
			if activeTab.Mode == ModeManuscript {
				s.SetActiveTabMode(ModeEdit)
			} else {
				s.SetActiveTabMode(ModeManuscript)
			}
		})
		srcLbl := "查看笔记源码"
		if activeTab.Mode == ModeSource {
			srcLbl = "返回可视化编辑"
		}
		m.Item(srcLbl).OnClick(func() {
			if s.OnMobileDocToolbarAction != nil {
				s.OnMobileDocToolbarAction(*activeTab, "source_mode")
			} else if activeTab.Mode == ModeSource {
				s.SetActiveTabMode(ModeEdit)
			} else {
				s.SetActiveTabMode(ModeSource)
			}
		})
		if s.OnMobileDocToolbarAction != nil {
			m.Item("复制笔记原文").OnClick(func() {
				s.OnMobileDocToolbarAction(*activeTab, "copy_source")
			})
			m.Item("导出 PDF…").OnClick(func() {
				s.OnMobileDocToolbarAction(*activeTab, "export_pdf")
			})
			m.Item("另存为模板").OnClick(func() {
				s.OnMobileDocToolbarAction(*activeTab, "save_template")
			})
			m.Item("创建实验副本").OnClick(func() {
				s.OnMobileDocToolbarAction(*activeTab, "duplicate")
			})
			m.Separator()
			m.Item("移入回收站").OnClick(func() {
				s.OnMobileDocToolbarAction(*activeTab, "delete")
			})
		}
	})
}

func (s *Shell) renderMobileDockedTopChrome(tok theme.Tokens, activeTab *WorkspaceTab) {
	title := "实验日程"
	if activeTab != nil && activeTab.Title != "" {
		title = activeTab.Title
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(46), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Background(tok.Surface), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		components.IconButton(lucide.PanelLeft(), "打开实验库抽屉", components.ButtonGhost).OnClick(func() {
			if s.MobileDrawer == "tree" {
				s.MobileDrawer = ""
			} else {
				s.MobileDrawer = "tree"
			}
			s.Invalidate()
		})

		ui.Text(title).Style(
			style.FontSize(float32(tok.TextBody)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.Text),
			style.SingleLine(true),
			style.Ellipsis("…"),
			style.Grow(1),
			style.MinWidth(0),
		)

		hasMountedDoc := activeTab != nil && activeTab.Kind == TabFile && (activeTab.Mode == ModeReview || s.RenderTabContent != nil || s.Content != nil)
		if hasMountedDoc {
			if activeTab.Mode == ModeEdit {
				components.IconButton(lucide.FlaskConical(), "切换到实验模式（防误触）", components.ButtonGhost).OnClick(func() {
					s.MobileDockForceNav = false
					s.markMobileExplicitEditMode(activeTab.FilePath, false)
					s.SetActiveTabMode(ModeLab)
					s.Invalidate()
				})
			} else {
				components.IconButton(lucide.PenLine(), "切换到编辑态", components.ButtonGhost).OnClick(func() {
					s.MobileDockForceNav = false
					s.markMobileExplicitEditMode(activeTab.FilePath, true)
					s.SetActiveTabMode(ModeEdit)
					s.Invalidate()
				})
			}
			moreBtn := components.IconButton(lucide.Ellipsis(), "文档与更多操作", components.ButtonGhost)
			s.attachMobileDocMenu(moreBtn, activeTab)
		} else {
			components.IconButton(lucide.Search(), "快速打开 (Ctrl+O) · 命令 (Ctrl+P)", components.ButtonGhost).OnClick(func() {
				s.PaletteMode = "commands"
				s.signalPool().String("palette-mode", &s.PaletteMode).Set("commands")
				s.resetExternalLookupState()
				s.PaletteOpen = true
				s.PaletteCursor = 0
				s.Invalidate()
			})
		}
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
}

func (s *Shell) renderMobileRibbonMenuSheet(tok theme.Tokens) {
	c := ui.Current()
	bottomSafe := c.SafeArea().Peek().Bottom
	openSig := s.signalPool().Bool("mb-menu-sheet-open", &s.MobileMenuSheetOpen)
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents:    []float32{0.78, 0.92},
		Background: tok.Canvas,
		Label:      "功能菜单",
	}, func() {
		type ribbonAction struct {
			key   string
			icon  *ui.SVG
			label string
			run   func()
		}
		quickTiles := []ribbonAction{
			{key: "new-exp", icon: lucide.FilePlus(), label: "新建实验", run: func() { s.triggerVaultNewFile("") }},
			{key: "quick-switcher", icon: lucide.FileSearch(), label: "快速切换", run: func() { s.PaletteMode = ""; s.signalPool().String("palette-mode", &s.PaletteMode).Set(""); s.PaletteOpen = true; s.PaletteCursor = 0; s.resetExternalLookupState() }},
			{key: "global-search", icon: lucide.Search(), label: "全局搜索", run: func() { s.GlobalSearchOpen = true; s.refreshGlobalSearch() }},
			{key: "asternous", icon: lucide.Sparkles(), label: "AsterNous", run: func() {
				s.MobileNousSheetOpen = true
				s.markActiveNousSessionRead()
			}},
		}
		workspaceItems := []ribbonAction{
			{key: "home", icon: lucide.House(), label: "回到主页", run: func() { s.OpenHomeTab() }},
			{key: "calendar", icon: lucide.Calendar(), label: "实验日程", run: func() { s.OpenCalendarTab() }},
			{key: "pantry", icon: lucide.Package(), label: "储藏室与动物房", run: func() { s.OpenPantryTab() }},
			{key: "lab-gallery", icon: lucide.Images(), label: "科研图库", run: func() {
				if s.OnOpenLabGallery != nil {
					s.OnOpenLabGallery()
				}
			}},
			{key: "outline-calc", icon: lucide.Calculator(), label: "大纲与速算", run: func() { s.RightTab = 1; s.MobileDrawer = "outline" }},
		}
		systemItems := []ribbonAction{
			{key: "vault-switcher", icon: lucide.FolderKanban(), label: "切换实验库", run: func() { s.VaultLauncherOpen = true }},
			{key: "palette", icon: lucide.Terminal(), label: "命令面板", run: func() { s.PaletteMode = "commands"; s.PaletteOpen = true; s.PaletteCursor = 0 }},
			{key: "settings", icon: lucide.Settings(), label: "同步与设置", run: func() { s.VaultSettingsOpen = true }},
			{key: "feedback", icon: lucide.LifeBuoy(), label: "反馈与诊断", run: func() { s.FeedbackOpen = true }},
		}

		runAction := func(item ribbonAction) {
			mygo.Haptics.Selection()
			s.MobileMenuSheetOpen = false
			s.MobileMaterialsOpen = false
			openSig.Set(false)
			item.run()
			s.Invalidate()
		}

		renderGroup := func(header string, items []ribbonAction) {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(header).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.TextMuted),
					style.Padding(0, float32(tok.Spacing4)),
				)
				grpCard := ui.Column().Style(
					style.Width(style.Fill),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
					style.Overflow(style.Clip),
				)
				if tok.Dark {
					theme.ApplyTopLitBorder(grpCard, tok, 1)
				}
				grpCard.Children(func() {
					for i, item := range items {
						item := item
						if i > 0 {
							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing48))).Children(func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							})
						}
						row := ui.ButtonBase().Key("mb-ribbon-"+item.key).Style(
							motion.TactileRowPress(),
							style.Width(style.Fill),
							style.MinHeight(float32(tok.Spacing48)),
							style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
							style.Justify(style.Start),
							style.Background(tok.Surface),
							style.Hover(style.Background(tok.GhostHover)),
							style.Pressed(style.Background(tok.GhostActive)),
						).Label(item.label).OnClick(func() { runAction(item) })
						row.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
								kit.IconBox(tok, item.icon, tok.TextMuted)
								ui.Text(item.label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
								ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							})
						})
					}
				})
			})
		}

		scroll := ui.ScrollView().Key("mb-ribbon-sheet-scroll").Scrollbars(false).AlwaysBounce().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		theme.ApplyEdgeFadeY(scroll, tok, false, true)
		scroll.Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing24)+bottomSafe, float32(tok.Spacing16)),
				style.Gap(float32(tok.Spacing16)),
			).Children(func() {
				// Top 4-Tile Quick Strip
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, tile := range quickTiles {
						tile := tile
						btn := ui.ButtonBase().Key("mb-ribbon-"+tile.key).Label(tile.label).Style(
							motion.TactilePress(),
							style.Position(style.Relative),
							style.Grow(1),
							style.MinWidth(0),
							style.Height(float32(tok.Spacing48)+float32(tok.Spacing16)),
							style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
							style.Radius(float32(tok.PanelRadius)),
							style.Background(tok.Surface),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
							style.Hover(style.Background(tok.GhostHover)),
							style.Pressed(style.Background(tok.GhostActive)),
							style.Align(style.Center),
							style.Justify(style.Center),
						).OnClick(func() { runAction(tile) })
						if tok.Dark {
							theme.ApplyTopLitBorder(btn, tok, 1)
						}
						btn.Children(func() {
							ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								kit.IconBox(tok, tile.icon, tok.Accent)
								ui.Text(tile.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							})
							if tile.key == "asternous" {
								ui.DynamicOn(s.nousOrbState, func(orbState agent.OrbState) {
									var dotCol style.Color
									switch orbState {
									case agent.OrbApproval, agent.OrbUnread:
										dotCol = tok.Warning
									case agent.OrbThinking:
										dotCol = tok.Accent
									default:
										return
									}
									ui.Box().Key("mb-nous-attention-dot").IgnoreInput(true).Style(
										style.Position(style.Absolute),
										style.Top(float32(tok.Spacing8)),
										style.Right(float32(tok.Spacing8)),
										style.Width(float32(tok.Spacing8)),
										style.Height(float32(tok.Spacing8)),
										style.Radius(float32(tok.PillRadius)),
										style.Background(dotCol),
										style.BorderWidth(1),
										style.BorderColor(tok.Surface),
									)
								})
							}
						})
					}
				})

				renderGroup("工作区", workspaceItems)
				renderGroup("库与系统", systemItems)
			})
		})
	})
}

func (s *Shell) renderEmptyTabFallback(tok theme.Tokens, isMobile bool) {
	ui.Column().Key("empty-tab-fallback").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Padding(float32(tok.Spacing24)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Gap(float32(tok.Spacing16)),
	).Children(func() {
		wellSz := float32(tok.Spacing48) + float32(tok.Spacing8)
		well := ui.Box().Style(
			style.Width(wellSz),
			style.Height(wellSz),
			style.Radius(float32(tok.PillRadius)),
			style.Align(style.Center),
			style.Justify(style.Center),
		)
		theme.ApplyRecessedWell(well, tok)
		well.Children(func() {
			ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.TextMuted))
		})
		ui.Column().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("尚未打开实验").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Text("新建一份实验，或从实验库选择已有记录").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.TextAlign(style.Center))
		})
		ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Button("新建实验", components.ButtonPrimary).Key("empty-tab-new").OnClick(func() {
				s.triggerVaultNewFile("")
				s.Invalidate()
			})
			components.Button("打开实验库", components.ButtonGhost).Key("empty-tab-vault").OnClick(func() {
				if isMobile {
					s.MobileDrawer = "tree"
				} else {
					s.openVaultLauncher()
				}
				s.Invalidate()
			})
		})
	})
}

func (s *Shell) renderMobileFloatingBottomBar(
	tok theme.Tokens,
	activePane *PaneNode,
	activeTab *WorkspaceTab,
) {
	if s.isMobileSciPadVisible(activeTab) {
		s.renderMobileSciPad(tok, activeTab)
		return
	}
	c := ui.Current()
	extra := s.mobileExtra()
	safeBottom := c.SafeArea().Peek().Bottom
	keyboardOpen := safeBottom > mobileKeyboardInsetThresh || s.MobileKeyboardOpen
	editingBar := s.MobileEditToolbar &&
		activeTab != nil &&
		activeTab.Kind == TabFile &&
		activeTab.Mode == ModeEdit &&
		!s.MobileDockForceNav &&
		keyboardOpen

	targetHide := float32(0)
	if s.MobileDockHidden && !editingBar {
		targetHide = 1
	}
	if extra.dockHideAnim == nil {
		extra.dockHideAnim = ui.NewAnimated(targetHide, theme.MotionInline)
		extra.dockHideTarget = targetHide
	} else if extra.dockHideTarget != targetHide {
		extra.dockHideTarget = targetHide
		extra.dockHideAnim.Animate(targetHide, theme.MotionInline)
	}
	hideT := extra.dockHideAnim.Peek()

	if safeBottom > mobileKeyboardInsetThresh && !editingBar {
		return
	}
	bottomMargin := mobileDockBottomMargin()
	if hideT > 0.85 {
		pill := ui.ButtonBase().Key("mb-dock-reveal").Style(style.Position(style.Absolute), style.Left(120), style.Right(120), style.Bottom(4), style.Height(18), style.Align(style.Center), style.Justify(style.Center)).Label("显示导航栏")
		theme.ApplyMobileTouchPress(pill)
		pill.Children(func() {
			ui.Box().Style(style.Width(42), style.Height(4), style.Radius(float32(tok.PillRadius)), style.Background(tok.TextDisabled))
		})
		pill.OnClick(func() {
			s.MobileDockHidden = false
			s.Invalidate()
		})
	}

	tabCount := 1
	if activePane != nil && len(activePane.Tabs) > 0 {
		tabCount = len(activePane.Tabs)
	}

	// Centered compact floating capsule positioned by platform HIG/M3 spacing above root SafeArea.
	// Keep mounted while translated offscreen so glass pipelines are not torn down mid-scroll.
	vw := c.Size().Peek().Width
	maxCapsuleW := float32(360)
	if vw > 48 {
		maxCapsuleW = vw - 32
	}
	hasAnyTimer := len(s.ActiveTimers) > 0 || len(s.VaultTimers) > 0 || s.BenchTimer.Running
	if hasAnyTimer && !editingBar {
		s.renderMobileMiniTimerCapsule(tok, bottomMargin, maxCapsuleW, hideT)
	}
	if extra.dockSwipeX == nil {
		extra.dockSwipeX = ui.NewSignal(ui.Point{})
	}
	swipeWrap := ui.Row().Key("mb-dock-wrap").Style(style.Position(style.Absolute), style.Left(16), style.Right(16), style.Bottom(bottomMargin), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true)
	swipeWrap.Children(func() {
		dockSwipe := ui.Row().Key("mb-dock-swipe-host").Style(style.Align(style.Center), style.Justify(style.Center))
		if hideT <= 0.85 && !editingBar {
			dockSwipe.Draggable(extra.dockSwipeX, ui.DraggableOptions{
				Axis:      style.Horizontal,
				Bounds:    &ui.Rect{X: -64, W: 128},
				Snap:      func(ui.Point) ui.Point { return ui.Point{} },
				Animation: theme.MotionSnappy,
				OnDragEnd: func(_ ui.Point) {
					pt := extra.dockSwipeX.Peek()
					extra.dockSwipeX.Set(ui.Point{})
					s.handleMobileDockSwipe(pt.X, pt.Y)
				},
			})
		}
		dockSwipe.Children(func() {
			capPadX := float32(tok.Spacing12)
			capGap := float32(tok.Spacing4)
			if !editingBar && s.isMobileDocTab(activeTab) {
				capPadX = float32(tok.Spacing8)
				capGap = float32(tok.Spacing4) * 0.5
			}
			capsule := ui.Row().Key("mb-dock-capsule").Style(
				style.Height(48),
				style.MaxWidth(maxCapsuleW),
				style.Radius(float32(tok.PillRadius)),
				style.Padding(0, capPadX),
				style.Align(style.Center),
				style.Gap(capGap),
				style.Overflow(style.Clip),
				style.Opacity(func() float32 { return 1 - extra.dockHideAnim.Get()*0.92 }),
				style.Y(func() float32 { return extra.dockHideAnim.Get() * 78 }),
			)

			if hideT > 0.85 {
				capsule.PassThrough(true)
			}
			theme.ApplyCapsuleGlass(capsule, tok, false)
			capsule.Children(func() {
				if editingBar {
					ui.Row().Key("mb-dock-edit-inner").Style(style.Align(style.Center), style.Gap(4), theme.MobileDockCrossfadeTransition()).Children(func() {
						s.renderMobileEditToolbarCapsule(tok, maxCapsuleW-24, activeTab)
					})
					return
				}
				ui.Row().Key("mb-dock-nav-inner").Style(style.Align(style.Center), style.Gap(capGap), theme.MobileDockCrossfadeTransition()).Children(func() {
					s.renderMobileNavDockItems(tok, activeTab, tabCount)
				})
			})
		})
	})
}

func (s *Shell) renderMobileMiniTimerCapsule(tok theme.Tokens, bottomMargin, maxCapsuleW, hideT float32) {
	timers := orderedTimers(s.ActiveTimers)
	extraCount := len(s.VaultTimers)
	if s.BenchTimer.Running {
		extraCount++
	}
	if len(timers) == 0 && extraCount == 0 {
		return
	}
	primaryName := ""
	primaryClock := ""
	totalCount := len(timers) + extraCount
	var onTap func()
	switch {
	case len(timers) > 0:
		primary := timers[0]
		primaryName = compactTimerName(primary.RunTitle, 16)
		primaryClock = formatCompactTimerMMSS(primary)
		onTap = func() {
			if s.OnTimerSelect != nil {
				s.OnTimerSelect(primary.RunID)
				s.Invalidate()
			} else {
				s.RightTab = 1
				s.MobileDrawer = "outline"
				s.Invalidate()
			}
		}
	case len(s.VaultTimers) > 0:
		vt := s.VaultTimers[0]
		primaryName = compactTimerName(firstNonEmptyStr(vt.Title, vt.DocTitle), 16)
		primaryClock = formatVaultTimerClock(vt, time.Now())
		onTap = func() {
			if s.OnOpenIntent != nil {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: vt.RelPath,
					Title:    firstNonEmptyStr(vt.DocTitle, vt.RelPath),
					StepID:   vt.StepID,
					Mode:     OpenModeLab,
				})
			} else {
				s.RightTab = 1
				s.MobileDrawer = "outline"
			}
			s.Invalidate()
		}
	default:
		primaryName = compactTimerName(firstNonEmptyStr(s.BenchTimer.Title, "倒计时"), 16)
		rem := s.BenchTimer.RemainingSec
		if !s.BenchTimer.StartedAt.IsZero() {
			rem = s.BenchTimer.BaseRemSec - int(time.Since(s.BenchTimer.StartedAt).Seconds())
		}
		if rem < 0 {
			rem = 0
		}
		h, m, sec := rem/3600, (rem%3600)/60, rem%60
		if h > 0 {
			primaryClock = fmt.Sprintf("%d:%02d:%02d", h, m, sec)
		} else {
			primaryClock = fmt.Sprintf("%02d:%02d", m, sec)
		}
		onTap = func() {
			s.RightTab = 1
			s.MobileDrawer = "outline"
			s.Invalidate()
		}
	}
	bg := tok.Text
	fg := tok.Surface
	dot := tok.Surface
	if tok.Dark {
		bg = tok.Elevated
		fg = tok.Text
		dot = tok.Accent
	}
	capsuleBottom := bottomMargin + 48 + float32(tok.Spacing8)
	if hideT > 0.85 {
		capsuleBottom = bottomMargin + float32(tok.Spacing16) + float32(tok.Spacing8)
	}
	ui.Row().Key("mb-timer-capsule-wrap").Style(
		style.Position(style.Absolute),
		style.Left(float32(tok.Spacing16)),
		style.Right(float32(tok.Spacing16)),
		style.Bottom(capsuleBottom),
		style.Align(style.Center),
		style.Justify(style.Center),
	).PassThrough(true).Children(func() {
		pillAttrs := []style.Attr{
			style.Height(float32(tok.Spacing24) + float32(tok.Spacing4)),
			style.MaxWidth(maxCapsuleW),
			style.Padding(0, float32(tok.Spacing12)),
			style.Radius(float32(tok.PillRadius)),
			style.Background(bg),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Gap(float32(tok.Spacing8)),
			style.Shadow(style.BoxShadow{Y: 2, Blur: 10, Color: tok.ShadowAmbient}),
		}
		if tok.Dark {
			pillAttrs = append(pillAttrs, style.BorderWidth(1), style.BorderColor(tok.Line2))
		}
		pill := ui.ButtonBase().Key("mb-timer-capsule").Style(pillAttrs...).Label("跳转到运行中计时器")
		theme.ApplyMobileTouchPress(pill)
		pill.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(dot), style.NoShrink(true))
				ui.Text(primaryName).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(fg),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
				ui.Text(primaryClock).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Semibold),
					style.TextColor(fg),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.NoShrink(true),
				)
				if totalCount > 1 {
					ui.Textf("+%d", totalCount-1).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(fg.Alpha(0.75)),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.NoShrink(true),
					)
				}
			})
		})
		pill.OnClick(onTap)
	})
}

func (s *Shell) handleMobileDockSwipe(dx, dy float32) bool {
	absX := float32(math.Abs(float64(dx)))
	absY := float32(math.Abs(float64(dy)))
	if absX <= 36 || absX <= absY*1.4 {
		return false
	}
	delta := 1
	if dx > 0 {
		delta = -1
	}
	s.cycleMobileDockTab(delta)
	return true
}

func (s *Shell) cycleMobileDockTab(delta int) {
	s.EnsureTabs()
	pane := s.findPane(s.ActivePaneID)
	if pane == nil || len(pane.Tabs) <= 1 {
		return
	}
	// Prioritize open experiment/file tabs when 2+ are open so swiping feels like
	// switching between active lab notebooks instead of hitting static home/calendar tabs.
	var fileIdxs []int
	curFilePos := -1
	for i, t := range pane.Tabs {
		if t.Kind == TabFile {
			if t.ID == pane.ActiveTabID {
				curFilePos = len(fileIdxs)
			}
			fileIdxs = append(fileIdxs, i)
		}
	}
	if len(fileIdxs) >= 2 {
		var targetPos int
		if curFilePos < 0 {
			if delta > 0 {
				targetPos = 0
			} else {
				targetPos = len(fileIdxs) - 1
			}
		} else {
			n := len(fileIdxs)
			targetPos = ((curFilePos + delta) % n + n) % n
		}
		target := pane.Tabs[fileIdxs[targetPos]]
		s.SwitchTabInPane(pane.ID, target.ID, true)
		mygo.Haptics.Selection()
		s.Invalidate()
		return
	}
	s.CycleTabInActivePane(delta)
	mygo.Haptics.Selection()
}

func (s *Shell) renderMobileNavDockItems(tok theme.Tokens, activeTab *WorkspaceTab, tabCount int) {
	navBtn := func(key, label string, enabled, active bool, custom func(fg style.Color), onClick func()) {
		bg := style.Transparent
		if active {
			bg = tok.SelectedRow
		}
		b := ui.ButtonBase().Key("mb-nav-"+key).Style(
			style.Width(40),
			style.Height(40),
			style.Radius(float32(tok.PillRadius)),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(bg),
			style.When(enabled, style.Hover(style.Background(tok.GhostHover))),
		).Disabled(!enabled).Label(label)
		theme.ApplyMobileTouchPress(b)
		fg := tok.Text
		if !enabled {
			fg = tok.TextDisabled
		} else if active {
			fg = tok.Accent
		}
		b.Children(func() {
			custom(fg)
		})
		b.OnClick(func() {
			if enabled {
				onClick()
				s.Invalidate()
			}
		})
	}

	// 1. Back (<)
	navBtn("back", "后退", s.CanBack(), false, func(fg style.Color) {
		ui.Icon(lucide.ChevronLeft()).Style(style.Width(20), style.Height(20), style.TextColor(fg))
	}, func() { s.GoBack() })

	// 2. Forward (>)
	navBtn("fwd", "前进", s.CanForward(), false, func(fg style.Color) {
		ui.Icon(lucide.ChevronRight()).Style(style.Width(20), style.Height(20), style.TextColor(fg))
	}, func() { s.GoForward() })

	// 3. Search / Quick Switcher (🔍)
	navBtn("search", "搜索", true, s.PaletteOpen, func(fg style.Color) {
		ui.Icon(lucide.Search()).Style(style.Width(19), style.Height(19), style.TextColor(fg))
	}, func() {
		s.MobileDrawer = ""
		s.MobileTabSwitcherOpen = false
		s.MobileMaterialsOpen = false
		s.PaletteMode = ""
		s.signalPool().String("palette-mode", &s.PaletteMode).Set("")
		s.resetExternalLookupState()
		s.PaletteOpen = true
		s.PaletteCursor = 0
	})

	// 4. New Experiment (+)
	navBtn("new", "新建", true, false, func(fg style.Color) {
		ui.Icon(lucide.Plus()).Style(style.Width(21), style.Height(21), style.TextColor(fg))
	}, func() {
		s.MobileDrawer = ""
		s.MobileTabSwitcherOpen = false
		s.MobileMaterialsOpen = false
		s.MobileDockForceNav = false
		s.triggerVaultNewFile("")
	})

	// 5. Scientific Pad toggle (shown on editable / lab document tabs)
	if s.isMobileDocTab(activeTab) {
		sciOpen := s.MobileSciPadOpen()
		navBtn("sci-pad", "科学面板", true, sciOpen, func(fg style.Color) {
			ui.Icon(lucide.SlidersHorizontal()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(fg))
		}, func() {
			s.MobileDrawer = ""
			s.MobileTabSwitcherOpen = false
			s.MobileMenuSheetOpen = false
			s.MobileMaterialsOpen = false
			s.SetMobileSciPadOpen(!sciOpen)
		})

		matOpen := s.MobileMaterialsOpen
		matCount := 0
		if s.MobileMaterialsCount != nil {
			matCount = s.MobileMaterialsCount()
		}
		navBtn("materials", "材料表", true, matOpen, func(fg style.Color) {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Children(func() {
				ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(fg))
				if matCount > 0 {
					countFg := tok.TextMuted
					if matOpen {
						countFg = tok.Accent
					}
					ui.Box().IgnoreInput(true).Style(
						style.Position(style.Absolute),
						style.Top(float32(tok.Spacing4)*0.5),
						style.Right(float32(tok.Spacing4)*0.5),
					).Children(func() {
						ui.Text(fmt.Sprintf("%d", matCount)).Key("mb-nav-materials-count").
							ContentTransition(theme.NumericRoll(false)).
							Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Semibold),
								style.TextColor(countFg),
								style.FontFeatures("tnum"),
								style.SingleLine(true),
							)
					})
				}
			})
		}, func() {
			s.MobileDrawer = ""
			s.MobileTabSwitcherOpen = false
			s.MobileMenuSheetOpen = false
			s.SetMobileSciPadOpen(false)
			s.MobileMaterialsOpen = !matOpen
			if s.MobileMaterialsOpen {
				s.MobileDockHidden = false
			}
		})
	}

	// 6. Tab Counter Box ([N]) - faithful to Obsidian iOS Tab Switcher glyph!
	navBtn("tabs", "标签", true, s.MobileTabSwitcherOpen, func(fg style.Color) {
		ui.Box().Style(style.Width(20), style.Height(20), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1.6), style.BorderColor(fg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Text(fmt.Sprintf("%d", tabCount)).Key("mb-nav-tab-count").
				ContentTransition(theme.NumericRoll(false)).
				Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
		})
	}, func() {
		s.MobileDrawer = ""
		s.MobileMaterialsOpen = false
		s.MobileTabSwitcherOpen = !s.MobileTabSwitcherOpen
	})

	// 7. Ribbon Quick Options Sheet (≡) - matches Obsidian iOS bottom quick actions menu
	navBtn("menu", "功能菜单", true, s.MobileMenuSheetOpen, func(fg style.Color) {
		ui.Icon(lucide.Menu()).Style(style.Width(20), style.Height(20), style.TextColor(fg))
	}, func() {
		s.MobileDrawer = ""
		s.MobileTabSwitcherOpen = false
		s.MobileMaterialsOpen = false
		s.MobileMenuSheetOpen = !s.MobileMenuSheetOpen
	})
}

func (s *Shell) renderMobileEditToolbarCapsule(tok theme.Tokens, innerW float32, activeTab *WorkspaceTab) {
	showSwitchNav := s.IsMobileToolbarActionVisible("switch_nav")
	scrollMaxW := innerW
	if showSwitchNav && innerW > float32(tok.Spacing48) {
		avail := innerW - float32(tok.Spacing48) - float32(tok.Spacing4)
		// Align scroll viewport width to full 40dp button strides so the next icon never peeks as a 3px dot.
		stride := float32(36 + tok.Spacing4)
		fit := float32(int(avail/stride)) * stride
		if fit >= stride*3 {
			scrollMaxW = fit + float32(tok.Spacing4)
		} else {
			scrollMaxW = avail
		}
	}
	editScrollSt := s.mobileExtra().editToolbarScroll
	editScroll := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.MaxWidth(scrollMaxW), style.Height(40)).Key("mb-edit-tb-scroll").
		Scrollbars(false).ScrollSnap(style.SnapProximity).TrackScroll(editScrollSt)
	editFade := ui.NewMemoFunc(func() edgeFadeState {
		x := editScrollSt.X()
		maxX := editScrollSt.MaxX()
		return edgeFadeState{left: x > 2, right: maxX > 2 && x < maxX-2}
	}, nil)
	ui.Effect(func() {
		f := editFade.Get()
		theme.ApplyEdgeFadeX(editScroll, tok, f.left, f.right)
	})
	editScroll.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			s.renderMobileEditToolbarItems(tok, activeTab)
		})
	})
	if showSwitchNav {
		ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
		s.renderMobileToolbarButton(tok, activeTab, MobileToolbarActionSpec{
			ID: "switch_nav", Label: "切换底部导航栏", Icon: lucide.LayoutGrid(),
		})
	}
}

func (s *Shell) renderMobileToolbarButton(tok theme.Tokens, activeTab *WorkspaceTab, spec MobileToolbarActionSpec) {
	b := ui.ButtonBase().Key("mb-ed-"+spec.ID).Style(
		style.Width(36),
		style.Height(36),
		style.Radius(float32(tok.PillRadius)),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.SnapAlign(style.Start),
		style.Hover(style.Background(tok.GhostHover)),
	).Label(spec.Label)
	theme.ApplyMobileTouchPress(b)
	fg := tok.Text
	if spec.Accent {
		fg = tok.Accent
	}
	b.Children(func() {
		ui.Icon(spec.Icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(fg))
	})
	b.OnClick(func() {
		mygo.Haptics.Selection()
		s.dispatchMobileToolbarAction(activeTab, spec)
		s.Invalidate()
	})
}

func (s *Shell) dispatchMobileToolbarAction(activeTab *WorkspaceTab, spec MobileToolbarActionSpec) {
	c := ui.Current()
	act := spec.DispatchAction
	if act == "" {
		act = spec.ID
	}
	switch spec.ID {
	case "switch_nav":
		s.MobileDockForceNav = true
		return
	case "hide_keyboard":
		if c != nil {
			c.Root().Focus(ui.FocusOptions{PreventScroll: true})
		}
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, act)
		}
		return
	case "undo":
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, act)
		} else if s.OnUndo != nil {
			s.OnUndo()
		}
		return
	case "redo":
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, act)
		} else if s.OnRedo != nil {
			s.OnRedo()
		}
		return
	case "timer":
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, act)
		} else {
			s.RightTab = 1
			s.MobileDrawer = "outline"
		}
		return
	default:
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, act)
		}
	}
}

func (s *Shell) renderMobileEditToolbarItems(tok theme.Tokens, activeTab *WorkspaceTab) {
	specs := s.MobileToolbarOrderedSpecs()
	prevGroup := ""
	renderedAny := false
	for _, spec := range specs {
		if spec.ID == "switch_nav" {
			continue
		}
		if !s.IsMobileToolbarActionVisible(spec.ID) {
			continue
		}
		if renderedAny && prevGroup != "" && spec.Group != prevGroup {
			ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
		}
		s.renderMobileToolbarButton(tok, activeTab, spec)
		prevGroup = spec.Group
		renderedAny = true
	}
}

func (s *Shell) closeMobileDrawer(extra *mobileExtraState) {
	if s.MobileDrawer != "" {
		extra.revealClosingKind = s.MobileDrawer
	}
	s.MobileDrawer = ""
	s.MobileDrawerProgress = 0
	s.MobileSwipeKind = ""
	extra.lastSyncedDrawer = ""
	extra.drawerX.Set(ui.Point{})
	extra.underlayCloseDrag.Set(ui.Point{})
	extra.rightSwitcherOpen = false
}

func (s *Shell) renderMobileLeftUnderlay(
	tok theme.Tokens,
	extra *mobileExtraState,
	sheetMaxW float32,
	modalBlocking bool,
) {
	c := ui.Current()
	t := peekTheme(c)

	underlay := ui.Column().Key("mb-underlay-left").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Width(sheetMaxW), style.Background(tok.Surface), style.BorderWidth(0, 1, 0, 0), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip))
	if s.MobileDrawer == "tree" && !modalBlocking {
		var downX float32
		var tracking bool
		underlay.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				downX = ev.Window.X
				tracking = true
			case ui.PointerMove:
				if tracking && s.MobileDrawer == "tree" {
					dx := ev.Window.X - downX
					if dx < -12 {
						rawNext := sheetMaxW + dx
						if rawNext < 0 {
							// Soft Origami/iOS rubber-band resistance past close boundary
							rawNext = motion.RubberBand(rawNext, sheetMaxW*0.35, motion.RubberBandCoeff)
						}
						extra.drawerX.Set(ui.Point{X: rawNext})
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if tracking && s.MobileDrawer == "tree" {
					dx := ev.Window.X - downX
					curX := sheetMaxW + dx
					if motion.SnapDetent(curX, 0, []float32{0, sheetMaxW}, motion.DecelFast) == 0 {
						s.closeMobileDrawer(extra)
						mygo.Haptics.Light()
						s.Invalidate()
					} else if dx < -12 {
						extra.drawerX.Set(ui.Point{X: sheetMaxW})
					}
				}
				tracking = false
			}
		})
	}

	underlay.Children(func() {
		leftProg := motion.NewUnifiedProgress(extra.drawerX.Peek().X / max(1, sheetMaxW))
		inner := ui.Column().Key("mb-underlay-left-inner").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Translate(leftProg.ParallaxOffset(22), 0),
		)
		inner.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3), t.Space(2), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				ui.Icon(lucide.FolderOpen()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
				ui.Text("实验库").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				components.IconButton(lucide.X(), "关闭实验库抽屉", components.ButtonGhost).Key("mb-left-close").Style(style.MinWidth(t.Space(11)), style.MinHeight(t.Space(11)), style.NoShrink(true)).OnClick(func() {
					s.closeMobileDrawer(extra)
					s.Invalidate()
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip), style.Padding(t.Space(1), t.Space(2), 0, t.Space(2))).Children(func() {
				s.renderMobileFileTreeScrollBody(tok)
			})
			s.renderMobileDrawerBottomIsland(tok, "tree")
		})
	})
}

func (s *Shell) renderMobileRightUnderlay(
	tok theme.Tokens,
	extra *mobileExtraState,
	sheetMaxW float32,
	activeTab *WorkspaceTab,
	modalBlocking bool,
) {
	c := ui.Current()
	t := peekTheme(c)
	s.ensureRightDrawerDefaults()
	ctx := s.activeDrawerContext()
	specs := s.drawerTabSpecsForContext(ctx)
	var activeSpec rightDrawerTabSpec
	if s.RightTab == RightTabPlugin {
		if ent, ok := s.activePluginSidebar(); ok {
			ico := ent.Provider.SidebarIcon()
			if ico == nil {
				ico = lucide.Puzzle()
			}
			title := firstNonEmptyStr(ent.Provider.SidebarTitle(), ent.Manifest.Name)
			activeSpec = rightDrawerTabSpec{short: title, title: title, icon: ico}
		} else {
			s.RightTab = 0
		}
	}
	if s.RightTab == RightTabCalendar {
		activeSpec = rightDrawerTabSpec{short: "实时日程", title: "实时日程", icon: lucide.CalendarClock()}
	} else if s.RightTab != RightTabPlugin {
		if s.RightTab < 0 || s.RightTab >= len(specs) {
			s.RightTab = 0
		}
		activeSpec = specs[s.RightTab]
	}

	underlay := ui.Column().Key("mb-underlay-right").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(sheetMaxW), style.Background(tok.Surface), style.BorderWidth(0, 0, 0, 1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip))

	underlay.Children(func() {
		rightProg := motion.NewUnifiedProgress(-extra.drawerX.Peek().X / max(1, sheetMaxW))
		inner := ui.Column().Key("mb-underlay-right-inner").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Translate(-rightProg.ParallaxOffset(22), 0),
		)
		inner.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3), t.Space(2), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				ui.Icon(activeSpec.icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
				ui.Text(activeSpec.title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if s.RightTab == RightTabCalendar {
					s.renderRightCalendarModeToggle(tok)
				}
				components.IconButton(lucide.X(), "关闭右侧抽屉", components.ButtonGhost).Key("mb-right-close").OnClick(func() {
					s.closeMobileDrawer(extra)
					s.Invalidate()
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// Content area + floating Obsidian upward panel-switcher popup anchored cleanly above the bottom pill.
			bodyWrap := ui.Box().Key("mb-right-body-wrap").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip))
			if s.MobileDrawer == "outline" && !modalBlocking {
				bodyWrap.Draggable(extra.underlayCloseDrag, ui.DraggableOptions{
					Axis:      style.Horizontal,
					Bounds:    &ui.Rect{X: 0, W: sheetMaxW},
					Rigid:     true,
					Animation: ui.Animation{Duration: time.Millisecond},
					Dragging:  extra.underlayDragging,
					OnDragEnd: func(vel ui.Point) {
						dragX := extra.underlayCloseDrag.Peek().X
						// Exact WWDC 2018 momentum projection to snap open/close naturally on flicks
						if motion.SnapDetent(dragX, vel.X, []float32{0, sheetMaxW}, motion.DecelFast) >= sheetMaxW*0.5 {
							s.closeMobileDrawer(extra)
							mygo.Haptics.Light()
							s.Invalidate()
						} else {
							extra.underlayCloseDrag.Set(ui.Point{})
							extra.drawerX.Set(ui.Point{X: -sheetMaxW})
						}
					},
				})
			}
			bodyWrap.Children(func() {
				s.rightDrawerBodyOnly(tok)
				if extra.rightSwitcherOpen {
					dismiss := ui.ButtonBase().Key("mb-right-switcher-dismiss").Style(
						style.Position(style.Absolute),
						style.Width(style.Fill),
						style.Height(style.Fill),
						style.Background(tok.Scrim),
						style.Opacity(0.65),
						theme.MobileOverlayFadeTransition(),
					).Label("收起面板切换菜单")
					dismiss.OnClick(func() {
						extra.rightSwitcherOpen = false
						s.Invalidate()
					})
					menuCard := ui.Column().Key("mb-right-switcher-menu").Style(
						style.Position(style.Absolute),
						style.Left(float32(tok.Spacing12)),
						style.Right(float32(tok.Spacing12)),
						style.Bottom(float32(tok.Spacing8)),
						style.Padding(float32(tok.Spacing8)),
						style.Gap(float32(tok.Spacing4)),
						theme.AnchoredPopoverTransition(),
					)
					kit.ApplyElevation(menuCard, tok, kit.ElevationFloating)
					menuCard.Children(func() {
						for idx, sp := range specs {
							idx, sp := idx, sp
							selected := s.RightTab == idx
							rowBg := style.Transparent
							fg := tok.Text
							if selected {
								rowBg = tok.SelectedRow
							}
							rowBtn := ui.ButtonBase().Key(fmt.Sprintf("mb-right-opt-%d-%d", ctx, idx)).
								Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(rowBg), style.Justify(style.Start)).
								Label(sp.title)
							theme.ApplyTactilePress(rowBtn)
							rowBtn.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Icon(sp.icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(fg))
									ui.Text(sp.title).Style(
										style.FontSize(float32(tok.TextBody)),
										style.FontWeight(style.Medium),
										style.TextColor(fg),
										style.SingleLine(true),
										style.Ellipsis("…"),
										style.Grow(1),
										style.MinWidth(0),
									)
									if selected {
										ui.Icon(lucide.Check()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
									}
								})
							})
							rowBtn.OnClick(func() {
								mygo.Haptics.Selection()
								s.RightTab = idx
								extra.rightSwitcherOpen = false
								s.Invalidate()
							})
						}
						if s.PluginRegistry != nil {
							for _, ent := range s.PluginRegistry.EnabledSidebarProviders() {
								ent := ent
								selected := s.RightTab == RightTabPlugin && s.ActiveRightPluginID == ent.ID
								rowBg := style.Transparent
								fg := tok.Text
								if selected {
									rowBg = tok.SelectedRow
								}
								ico := ent.Provider.SidebarIcon()
								if ico == nil {
									ico = lucide.Puzzle()
								}
								title := firstNonEmptyStr(ent.Provider.SidebarTitle(), ent.Manifest.Name)
								rowBtn := ui.ButtonBase().Key("mb-right-opt-plugin-"+ent.ID).
									Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing32)+float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing8)), style.Background(rowBg), style.Justify(style.Start)).
									Label(title)
								theme.ApplyTactilePress(rowBtn)
								rowBtn.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Icon(ico).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(fg))
										ui.Text(title).Style(
											style.FontSize(float32(tok.TextBody)),
											style.FontWeight(style.Medium),
											style.TextColor(fg),
											style.SingleLine(true),
											style.Ellipsis("…"),
											style.Grow(1),
											style.MinWidth(0),
										)
										if selected {
											ui.Icon(lucide.Check()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
										}
									})
								})
								rowBtn.OnClick(func() {
									mygo.Haptics.Selection()
									s.RightTab = RightTabPlugin
									s.ActiveRightPluginID = ent.ID
									extra.rightSwitcherOpen = false
									s.Invalidate()
								})
							}
						}
					})
				}
			})

			s.renderMobileRightDrawerBottomIsland(tok, extra, activeSpec, activeTab)
		})
	})
}

func (s *Shell) renderMobileRightDrawerBottomIsland(
	tok theme.Tokens,
	extra *mobileExtraState,
	activeSpec rightDrawerTabSpec,
	activeTab *WorkspaceTab,
) {
	docTitle := "实验日程"
	docMeta := fmt.Sprintf("%d 项实验", len(s.Experiments))
	if activeTab != nil {
		if strings.TrimSpace(activeTab.Title) != "" {
			docTitle = activeTab.Title
		}
		if activeTab.Kind == TabFile {
			docMeta = fmt.Sprintf("%d 个步骤 · %d 项关联", len(s.OutlineSteps), len(s.CurrentRelatedDocs)+len(s.CurrentBacklinks))
		} else if isWorkbenchTabKind(activeTab.Kind) {
			docMeta = fmt.Sprintf("%d 项试剂耗材", len(s.PantryItems))
		}
	}

	bottomSafe := ui.Current().SafeArea().Peek().Bottom
	ui.Column().Key("mb-right-drawer-island").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16)+bottomSafe, float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
		pillBtn := ui.ButtonBase().Key("mb-right-mode-pill").Style(style.Width(style.Fill), style.Height(float32(tok.Spacing32)+float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Padding(0, float32(tok.Spacing16)), style.Background(tok.Elevated)).
			Label("切换右侧面板 " + activeSpec.title)
		theme.ApplyTactilePress(pillBtn)
		pillBtn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(activeSpec.icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
				ui.Text(activeSpec.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.Icon(lucide.ChevronsUpDown()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			})
		})
		pillBtn.OnClick(func() {
			mygo.Haptics.Selection()
			extra.rightSwitcherOpen = !extra.rightSwitcherOpen
			s.Invalidate()
		})

		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(docTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(docMeta).ContentTransition(theme.NumericRoll(false)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
			})
			s.renderMobileDrawerSyncIndicator(tok)
		})
	})
}

func (s *Shell) renderMobileDrawerBottomIsland(tok theme.Tokens, activeMode string) {
	expCnt, tplCnt := 0, 0
	for _, f := range s.VaultFiles {
		if f.IsTemplate {
			tplCnt++
		} else if !f.IsAsset {
			expCnt++
		}
	}
	if expCnt == 0 && len(s.Experiments) > 0 {
		expCnt = len(s.Experiments)
	}

	bottomSafe := ui.Current().SafeArea().Peek().Bottom
	ui.Column().Key("mb-drawer-island").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16)+bottomSafe, float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
		// Tier 1: Quiet centered icon-only action toolbar (New, Folder, Calendar, Pantry, Collapse)
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceEvenly), style.Align(style.Center)).Children(func() {
			miniAction := func(icon *ui.SVG, label string, onClick func()) {
				b := ui.ButtonBase().Style(style.Width(36), style.Height(36), style.Radius(float32(tok.PillRadius)), style.Align(style.Center), style.Justify(style.Center)).Label(label)
				theme.ApplyTactilePress(b)
				b.Children(func() {
					ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(tok.Text))
				})
				b.OnClick(func() {
					onClick()
					s.Invalidate()
				})
			}
			miniAction(lucide.SquarePen(), "新建实验", func() {
				s.MobileDrawer = ""
				s.triggerVaultNewFile("")
			})
			miniAction(lucide.FolderPlus(), "新建文件夹", func() {
				s.startNewFolderPrompt("")
			})
			miniAction(lucide.CalendarDays(), "日程主页", func() {
				s.MobileDrawer = ""
				s.OpenCalendarTab()
			})
			miniAction(lucide.Package(), "储藏室", func() {
				s.MobileDrawer = ""
				s.OpenPantryTab()
			})
			collapseIcon, collapseLabel := s.collapseAllFolderButtonMeta(false)
			miniAction(collapseIcon, collapseLabel, func() {
				s.toggleAllVaultFolders()
			})
		})

		// Tier 2: Pill view filter switcher inside Left Drawer (实验列表 ↕ / 仅看模板 ↕ — NEVER jumps to right drawer!)
		extra := s.mobileExtra()
		modeIcon := lucide.Folder()
		modeText := "实验列表"
		if extra.mobileDrawerFilterTemplates {
			modeIcon = lucide.BookOpen()
			modeText = "仅看模板"
		}
		if activeMode == "outline" {
			modeIcon = lucide.ListTree()
			modeText = "步骤与速算"
		}
		pillSwitch := ui.ButtonBase().Key("mb-drawer-mode-pill").Style(style.Width(style.Fill), style.MinHeight(peekTheme(ui.Current()).Space(11)), style.Radius(float32(tok.ControlRadius)), style.Padding(0, float32(tok.Spacing12)), style.Background(tok.Elevated)).Label(modeText)
		theme.ApplyTactilePress(pillSwitch)
		pillSwitch.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(modeIcon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
				ui.Text(modeText).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.Icon(lucide.ChevronsUpDown()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			})
		})
		pillSwitch.OnClick(func() {
			mygo.Haptics.Selection()
			if activeMode == "tree" {
				extra.mobileDrawerFilterTemplates = !extra.mobileDrawerFilterTemplates
			} else {
				s.MobileDrawer = "tree"
			}
			s.Invalidate()
		})

		// Tier 3: Clickable Vault Manager trigger (Vault title/stats on left) + Sync status pill + Settings Gear!
		vaultTitle := "AsterLab"
		if vp := strings.TrimSpace(s.VaultPathInput); vp != "" {
			if base := filepath.Base(vp); base != "" && base != "." && base != "/" && base != `\` {
				vaultTitle = base
			}
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			vaultBtn := ui.ButtonBase().Key("mb-drawer-vault-mgr").Style(style.Grow(1), style.MinWidth(0), style.Radius(float32(tok.ControlRadius)), style.Padding(float32(tok.Spacing4)), style.Justify(style.Start)).Label("管理实验库 " + vaultTitle)
			theme.ApplyTactilePress(vaultBtn)
			vaultBtn.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(vaultTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
						ui.Icon(lucide.ChevronDown()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
					})
					ui.Text(fmt.Sprintf("%d 份笔记 · %d 模板", expCnt, tplCnt)).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			})
			vaultBtn.OnClick(func() {
				mygo.Haptics.Selection()
				s.closeMobileDrawer(extra)
				s.openVaultLauncher()
				s.Invalidate()
			})

			s.renderMobileDrawerSyncIndicator(tok)

			gearBtn := ui.ButtonBase().Key("mb-drawer-settings").Style(
				style.Width(float32(tok.Spacing32)+float32(tok.Spacing8)),
				style.Height(float32(tok.Spacing32)+float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Label("打开设置")
			theme.ApplyCapsuleGlass(gearBtn, tok, true)
			theme.ApplyTactilePress(gearBtn)
			gearBtn.Children(func() {
				ui.Icon(lucide.Settings()).Style(style.Width(18), style.Height(18), style.TextColor(tok.Text))
			})
			gearBtn.OnClick(func() {
				s.MobileDrawer = ""
				s.SettingsView.Category = ""
				s.SettingsView.Query = ""
				extra := s.mobileExtra()
				extra.mobileSettingsLastOpen = false
				extra.mobileSettingsDetail = false
				s.VaultSettingsOpen = true
				s.Invalidate()
			})
		})
	})
}

func (s *Shell) renderMobileDrawerSyncIndicator(tok theme.Tokens) {
	gState := geo.StatusPlanned
	bgColor := tok.Elevated
	borderColor := tok.BorderSubtle
	textColor := tok.TextMuted
	label := "未同步"
	hasConflict := len(s.SyncConflicts) > 0
	lanConnected := strings.TrimSpace(s.SyncSettings.LANConnectedHost) != ""
	syncConfigured := s.SyncSettings.Enabled || lanConnected || s.SyncSettings.LANHostRunning

	switch {
	case hasConflict:
		gState = geo.StatusOverdue
		bgColor = tok.Elevated
		borderColor = tok.BorderSubtle
		textColor = tok.Text
		label = fmt.Sprintf("待处理 %d", len(s.SyncConflicts))
	case s.SyncState.Status == "error":
		gState = geo.StatusBlocked
		bgColor = tok.Elevated
		borderColor = tok.BorderSubtle
		textColor = tok.Text
		label = "同步异常"
	case s.SyncState.Status == "syncing":
		gState = geo.StatusActive
		bgColor = tok.Elevated
		borderColor = tok.BorderSubtle
		textColor = tok.Text
		label = "同步中"
	case syncConfigured:
		bgColor = tok.Elevated
		borderColor = tok.BorderSubtle
		textColor = tok.TextMuted
		if s.SyncState.PendingCount > 0 {
			gState = geo.StatusOverdue
			label = fmt.Sprintf("待同步 %d", s.SyncState.PendingCount)
		} else {
			gState = geo.StatusDone
			label = "已同步"
		}
	}

	t := peekTheme(ui.Current())
	syncPill := ui.ButtonBase().Key("mb-drawer-sync-status").
		Style(style.MinHeight(t.Space(11)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bgColor), style.BorderWidth(1), style.BorderColor(borderColor), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).
		Label("同步状态 " + label)
	theme.ApplyTactilePress(syncPill)
	syncPill.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			geo.StatusGlyph(tok.Tokens, gState, geo.WithStatusSize(11), geo.WithStatusLabel(label))
			ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(textColor), style.SingleLine(true), style.FontFeatures("tnum"))
		})
	})
	syncPill.OnClick(func() {
		mygo.Haptics.Selection()
		if hasConflict {
			s.closeMobileDrawer(s.mobileExtra())
			s.OpenSyncConflictModal(0)
		} else if !syncConfigured || s.SyncState.Status == "error" {
			s.closeMobileDrawer(s.mobileExtra())
			s.SettingsView.Category = "sync"
			s.VaultSettingsOpen = true
		} else if lanConnected && s.OnSyncLANNow != nil {
			s.OnSyncLANNow()
		} else if s.OnTriggerSyncNow != nil {
			s.OnTriggerSyncNow()
		} else {
			s.closeMobileDrawer(s.mobileExtra())
			s.SettingsView.Category = "sync"
			s.VaultSettingsOpen = true
		}
		s.Invalidate()
	})
}

func (s *Shell) renderMobileFileTreeScrollBody(tok theme.Tokens) {
	if s.folderOpen == nil {
		s.folderOpen = map[string]bool{}
	}
	s.ensureToolbarConfigLoaded()

	treeBottomPad := max(float32(tok.Spacing48)*2+float32(tok.Spacing16), s.MobileBottomReserve()+float32(tok.Spacing48))
	scrollArea := ui.ScrollView().AlwaysBounce().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
	scrollArea.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4), treeBottomPad, float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4))).Children(func() {
			if s.VaultTree == nil || len(s.VaultTree.Children) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("暂无实验文件").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.Button("新建实验", components.ButtonGhost).OnClick(func() {
						s.MobileDrawer = ""
						s.triggerVaultNewFile("")
						s.Invalidate()
					})
				})
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				s.renderMobileTreeChildren(tok, s.VaultTree.Children, 0)
			})
		})
	})
}

func (s *Shell) renderMobileTreeChildren(tok theme.Tokens, children []*vault.TreeNode, depth int) {
	filterTemplates := s.mobileExtra().mobileDrawerFilterTemplates
	var nodeHasTemplate func(n *vault.TreeNode) bool
	nodeHasTemplate = func(n *vault.TreeNode) bool {
		if n == nil {
			return false
		}
		if !n.IsDir {
			return n.Entry != nil && n.Entry.IsTemplate
		}
		for _, ch := range n.Children {
			if nodeHasTemplate(ch) {
				return true
			}
		}
		return false
	}

	var dirs, pinnedFiles, otherFiles []*vault.TreeNode
	for _, ch := range children {
		if ch == nil {
			continue
		}
		if filterTemplates && !nodeHasTemplate(ch) {
			continue
		}
		if ch.IsDir {
			dirs = append(dirs, ch)
		} else if s.IsFilePinned(ch.RelPath) {
			pinnedFiles = append(pinnedFiles, ch)
		} else {
			otherFiles = append(otherFiles, ch)
		}
	}
	for _, node := range pinnedFiles {
		s.renderMobileTreeNode(tok, node, depth)
	}
	for _, node := range dirs {
		s.renderMobileTreeNode(tok, node, depth)
	}
	for _, node := range otherFiles {
		s.renderMobileTreeNode(tok, node, depth)
	}
}

func (s *Shell) renderMobileTreeNode(tok theme.Tokens, node *vault.TreeNode, depth int) {
	if node == nil {
		return
	}
	if node.IsDir {
		if _, seen := s.folderOpen[node.RelPath]; !seen {
			s.folderOpen[node.RelPath] = node.Name != vault.AssetsDirName
		}
		open := s.folderOpen[node.RelPath]
		selected := s.SelectedTreePath == node.RelPath
		if s.renamingRelPath == node.RelPath {
			s.renderInlineTreeRename(tok, node.RelPath, node.Name)
			return
		}
		icon := lucide.Folder()
		if open {
			icon = lucide.FolderOpen()
		}
		if node.Name == vault.TemplatesDirName {
			icon = lucide.BookOpen()
		} else if node.Name == vault.AssetsDirName {
			icon = lucide.Paperclip()
		}
		row := ui.ButtonBase().Key("mb-tree-dir:"+node.RelPath).Label(node.Name).
			Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(float32(tok.Spacing32+tok.Spacing8)), style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)), style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)), style.TextColor(tok.Text))
		if selected {
			row.Style(style.Background(tok.SelectedRow))
		}
		theme.ApplyTactilePress(row)
		row.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				renderTreeIndentGuides(tok, depth)
				chev := lucide.ChevronRight()
				if open {
					chev = lucide.ChevronDown()
				}
				ui.Box().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
				})
				ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
				dispName := node.Name
				if node.IsSystem {
					switch strings.ToLower(node.Name) {
					case "templates":
						dispName = "实验模板"
					case "assets":
						dispName = "图片与附件"
					}
				}
				ui.Text(dispName).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				)
			})
		})
		row.OnClick(func() {
			s.SelectedTreePath = node.RelPath
			s.folderOpen[node.RelPath] = !open
			s.Invalidate()
		})
		kit.ContextMenu(row, tok, func(m *kit.Menu) {
			m.Item("在此文件夹新建实验").OnClick(func() {
				s.MobileDrawer = ""
				s.triggerVaultNewFile(node.RelPath)
				s.Invalidate()
			})
			m.Item("新建子文件夹").OnClick(func() {
				s.startNewFolderPrompt(node.RelPath)
				s.Invalidate()
			})
			m.Separator()
			m.Item("重命名").Disabled(node.IsSystem).OnClick(func() {
				s.renamingRelPath = node.RelPath
				s.renameDraft = node.Name
				s.Invalidate()
			})
			m.Item("删除").Disabled(node.IsSystem).OnClick(func() {
				if s.OnVaultDelete != nil {
					s.OnVaultDelete(node.RelPath)
				}
				s.Invalidate()
			})
		})
		if open && len(node.Children) > 0 {
			ui.Column().Key("mb-tree-dir-body:"+node.RelPath).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.25)).Children(func() {
				s.renderMobileTreeChildren(tok, node.Children, depth+1)
			})
		}
		return
	}

	if s.renamingRelPath == node.RelPath {
		s.renderInlineTreeRename(tok, node.RelPath, node.Name)
		return
	}
	entry := node.Entry
	isTemplate := entry != nil && entry.IsTemplate
	isAsset := entry != nil && entry.IsAsset
	activeTab := s.ActiveTab()
	selected := s.isTreeRowSelected(node.RelPath, false, activeTab)
	pinned := s.IsFilePinned(node.RelPath)

	icon := iconForTreeNode(node)
	shortDate := ""
	if entry != nil && !isTemplate && len(entry.Date) >= 10 {
		shortDate = entry.Date[5:10]
	}

	pinLbl := "置顶"
	if pinned {
		pinLbl = "取消置顶"
	}
	pinColor := tok.Accent
	dupColor := tok.Success
	var leading []mobile.SwipeAction
	var trailing []mobile.SwipeAction
	if !isAsset {
		leading = append(leading, mobile.SwipeAction{
			Label: pinLbl,
			Color: pinColor,
			OnTap: func() {
				s.TogglePinFile(node.RelPath)
				mygo.Haptics.Selection()
				s.Invalidate()
			},
		})
		if s.OnVaultDuplicate != nil {
			trailing = append(trailing, mobile.SwipeAction{
				Label: "副本",
				Color: dupColor,
				OnTap: func() {
					s.OnVaultDuplicate(node.RelPath, "")
					mygo.Haptics.Light()
					s.Invalidate()
				},
			})
		}
	}
	if s.OnVaultDelete != nil {
		trailing = append(trailing, mobile.SwipeAction{
			Label:       "删除",
			Destructive: true,
			OnTap: func() {
				s.OnVaultDelete(node.RelPath)
				mygo.Haptics.Warning()
				s.Invalidate()
			},
		})
	}

	mobile.SwipeRow(s.mobileExtra().swipeStateFor("mb-swipe-"+node.RelPath), mobile.SwipeOptions{
		Leading:  leading,
		Trailing: trailing,
	}, func() {
		rowBg := tok.Surface
		if selected {
			rowBg = tok.SelectedRow
		}
		displayTitle := node.Name
		if entry != nil && !isAsset && strings.TrimSpace(entry.Title) != "" {
			displayTitle = strings.TrimSpace(entry.Title)
		}
		row := ui.ButtonBase().Key("mb-tree-file:"+node.RelPath).Label(displayTitle).
			Style(style.Width(style.Fill), style.MinWidth(0), style.MinHeight(float32(tok.Spacing32+tok.Spacing8)), style.Justify(style.Start), style.Radius(float32(tok.ControlRadius)), style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)), style.Background(rowBg), style.TextColor(tok.Text))
		theme.ApplyTactilePress(row)
		row.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				renderTreeIndentGuides(tok, depth)
				ui.Box().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					if pinned {
						ui.Icon(lucide.Pin()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
					}
				})
				icoCol := tok.TextMuted
				if selected {
					icoCol = tok.Text
				}
				ui.Icon(icon).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(icoCol), style.NoShrink(true))
				nameStyle := []style.Attr{
					style.FontSize(float32(tok.TextData)),
					style.TextColor(tok.Text),
				}
				if selected {
					nameStyle = append(nameStyle, style.FontWeight(style.Semibold))
				}
				nameEl := renderSinglePassFilename(displayTitle, isAsset, 0, nameStyle...)
				nameEl.Style(style.Grow(1), style.MinWidth(0))
				if shortDate != "" {
					ui.Text(shortDate).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
				}
			})
		})
		row.OnClick(func() {
			s.SelectedTreePath = node.RelPath
			if entry != nil && !isAsset {
				s.openFileFromMobileSurface(entry.RelPath, entry.Title)
				s.closeMobileDrawer(s.mobileExtra())
			} else if isAsset && s.OnRevealInExplorer != nil {
				s.OnRevealInExplorer(node.RelPath)
			}
			s.Invalidate()
		})
		kit.ContextMenu(row, tok, func(m *kit.Menu) {
			if entry != nil && !isAsset {
				m.Item("打开").OnClick(func() {
					s.openFileFromMobileSurface(entry.RelPath, entry.Title)
					s.MobileDrawer = ""
					s.Invalidate()
				})
				m.Item(pinLbl).OnClick(func() {
					s.TogglePinFile(node.RelPath)
					s.Invalidate()
				})
				m.Item("创建副本").OnClick(func() {
					if s.OnVaultDuplicate != nil {
						s.OnVaultDuplicate(entry.RelPath, "")
					}
					s.Invalidate()
				})
				if !isTemplate {
					m.Item("另存为模板").OnClick(func() {
						if s.OnVaultSaveTemplate != nil {
							s.OnVaultSaveTemplate(entry.RelPath)
						}
						s.Invalidate()
					})
				}
				m.Separator()
			}
			m.Item("重命名").OnClick(func() {
				s.renamingRelPath = node.RelPath
				s.renameDraft = node.Name
				s.renameSelectedRel = ""
				s.Invalidate()
			})
			m.Item("删除").OnClick(func() {
				if s.OnVaultDelete != nil {
					s.OnVaultDelete(node.RelPath)
				}
				s.Invalidate()
			})
		})
	})
}

func (s *Shell) renderMobileTabSwitcherOverlay(tok theme.Tokens, activePane *PaneNode, activeTab *WorkspaceTab) {
	c := ui.Current()
	if activePane == nil {
		s.MobileTabSwitcherOpen = false
		return
	}
	ui.Overlay(func() {
		sa := c.SafeArea().Peek()
		safeTop, safeRight, safeBottom, safeLeft := sa.Top, sa.Right, sa.Bottom, sa.Left
		overlay := ui.Column().Key("mb-tab-switcher").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(float32(tok.Spacing16)+safeTop, float32(tok.Spacing16)+safeRight, float32(tok.Spacing16)+safeBottom, float32(tok.Spacing16)+safeLeft),
			style.Gap(float32(tok.Spacing12)),
			theme.MobileTabOverviewTransition(),
		).Modal()
		overlay.OverlayShortcut(0, ui.KeyEscape, func() {
			s.MobileTabSwitcherOpen = false
			s.Invalidate()
		})
		theme.ApplyPanelGlass(overlay, tok, 0.35)
		overlay.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(fmt.Sprintf("标签页概览 (%d)", len(activePane.Tabs))).
					Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				components.Button("+ 新建笔记", components.ButtonGhost).OnClick(func() {
					s.MobileTabSwitcherOpen = false
					s.triggerVaultNewFile("")
					s.Invalidate()
				})
				components.Button("完成", components.ButtonPrimary).OnClick(func() {
					s.MobileTabSwitcherOpen = false
					s.Invalidate()
				})
			})

			ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(0, 0, float32(tok.Spacing24), 0)).Children(func() {
					for idx := 0; idx < len(activePane.Tabs); idx += 2 {
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							for j := 0; j < 2; j++ {
								pos := idx + j
								if pos >= len(activePane.Tabs) {
									ui.Box().Style(style.Grow(1), style.MinWidth(0))
									continue
								}
								t := activePane.Tabs[pos]
								isActive := activeTab != nil && activeTab.ID == t.ID
								cardBg := tok.Surface
								cardBorder := tok.BorderSubtle
								if isActive {
									cardBg = tok.SelectedRow
									cardBorder = tok.InfoText
								}

								card := ui.ButtonBase().Key("mb-ts-"+t.ID).Style(style.Grow(1), style.MinWidth(0), style.Height(96), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.DialogRadius)), style.Background(cardBg), style.BorderWidth(1), style.BorderColor(cardBorder)).
									Label(t.Title)
								if isActive {
									if tok.Dark {
										card.Style(style.Shadow(
											style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
											style.BoxShadow{Y: 2, Blur: 8, Color: tok.ShadowAmbient},
										))
									} else {
										card.Style(style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: tok.ShadowAmbient}))
									}
								} else {
									kit.ApplyElevation(card, tok, kit.ElevationCard)
								}
								theme.ApplyTactilePress(card)
								closedCard := false
								card.Children(func() {
									ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											var ico *ui.SVG
											switch t.Kind {
											case TabHome:
												ico = lucide.House()
											case TabCalendar:
												ico = lucide.CalendarDays()
											case TabPantry:
												ico = lucide.Package()
											case TabWorkbench:
												ico = lucide.Wrench()
											case TabGallery:
												ico = lucide.Images()
											case TabChat:
												ico = lucide.Sparkles()
											default:
												ico = s.iconForFilePath(t.FilePath)
											}
											ui.Icon(ico).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
											ui.Spacer()
											if isActive {
												ui.Box().Style(
													style.Width(6), style.Height(6),
													style.Radius(float32(tok.PillRadius)),
													style.Background(tok.Accent),
												)
											}
											if !t.Pinned && t.Kind != TabHome && len(activePane.Tabs) > 1 {
												xBtn := components.IconButton(lucide.X(), "关闭标签页", components.ButtonGhost)
												xBtn.OnClick(func() {
													closedCard = true
													s.CloseTabInPane(activePane.ID, t.ID)
													s.Invalidate()
												})
											}
										})
										ui.Text(firstNonEmptyStr(t.Title, "未命名")).
											Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										sub := "实验日程"
										switch t.Kind {
										case TabHome:
											sub = "今日议程与工作入口"
										case TabPantry:
											sub = "试剂耗材储藏室"
										case TabWorkbench:
											sub = "科研工作台与工具"
										case TabGallery:
											sub = "实验暗房与科研图库"
										case TabChat:
											sub = "AsterNous 科研对话"
										case TabExternalFile:
											sub = "外部笔记 · " + filepath.Base(t.FilePath)
										case TabFile:
											modeLbl := "编辑态"
											if t.Mode == ModeRead {
												modeLbl = "阅读态"
											} else if t.Mode == ModeSource {
												modeLbl = "源码态"
											} else if t.Mode == ModeReview {
												modeLbl = "回顾态"
											} else if t.Mode == ModeManuscript {
												modeLbl = "手稿态"
											}
											dir := filepath.ToSlash(filepath.Dir(t.FilePath))
											if dir == "" || dir == "." {
												dir = "根目录"
											}
											sub = fmt.Sprintf("%s · %s", dir, modeLbl)
										}
										ui.Text(sub).Style(
											style.FontSize(float32(tok.TextMeta)),
											style.TextColor(tok.TextMuted),
											style.SingleLine(true),
											style.Ellipsis("…"),
										)
									})
								})
								card.OnClick(func() {
									if !closedCard {
										s.SwitchTabInPane(activePane.ID, t.ID, true)
										s.MobileTabSwitcherOpen = false
										s.Invalidate()
									}
								})
							}
						})
					}
				})
			})
		})
	})
}

func (s *Shell) renderMobileReviewShell(tok theme.Tokens, activePane *PaneNode, activeTab *WorkspaceTab) {
	c := ui.Current()
	t := peekTheme(c)

	ui.Column().Key("mb-review-shell").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Children(func() {
		// Crisp mobile top header bar: 返回 | 实验回顾 | 更多
		ui.Row().Key("mb-review-header").Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing48)),
			style.Padding(0, float32(tok.Spacing8)),
			style.Background(tok.Surface),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			backBtn := ui.ButtonBase().Key("mb-review-back").Style(
				style.Height(float32(tok.Spacing32)+float32(tok.Spacing4)),
				style.Padding(0, float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
			).Label("返回")
			theme.ApplyMobileTouchPress(backBtn)
			backBtn.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
					ui.Text("返回").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.SingleLine(true))
				})
			})
			backBtn.OnClick(func() {
				mygo.Haptics.Selection()
				s.MobileDockForceNav = false
				s.SetActiveTabMode(ModeLab)
				s.Invalidate()
			})

			ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
				ui.Text("实验回顾").Style(
					style.FontSize(float32(tok.TextSection)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
			})

			moreBtn := ui.ButtonBase().Key("mb-review-more").Style(
				style.Width(float32(tok.Spacing32)+float32(tok.Spacing4)),
				style.Height(float32(tok.Spacing32)+float32(tok.Spacing4)),
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
			).Label("回顾操作")
			theme.ApplyMobileTouchPress(moreBtn)
			moreBtn.Children(func() {
				ui.Icon(lucide.Ellipsis()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
			})
			if activeTab != nil {
				s.attachMobileDocMenu(moreBtn, activeTab)
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		reviewBody := ui.Box().Key("mb-review-body").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		if !s.MobileDockHidden {
			theme.ApplyEdgeFadeY(reviewBody, tok, false, true)
		}
		reviewBottomPad := max(float32(tok.Spacing48)*2+float32(tok.Spacing16), s.MobileBottomReserve()+float32(tok.Spacing48))
		reviewBody.Children(func() {
			if s.RenderTabContent != nil && activePane != nil && activeTab != nil {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 0, s.MobileBottomReserve(), 0)).Children(func() {
					s.RenderTabContent(activePane, *activeTab)
				})
				return
			}
			if s.Content != nil {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 0, s.MobileBottomReserve(), 0)).Children(func() {
					s.Content()
				})
				return
			}

			// Calm 3-layer review cards fallback when hosted standalone without RenderTabContent.
			docTitle := "实验记录"
			if activeTab != nil && strings.TrimSpace(activeTab.Title) != "" {
				docTitle = activeTab.Title
			}
			scrollSt := s.MobileContentScrollState()
			sc := ui.ScrollView().Key("mb-review-scroll").AlwaysBounce().
				Style(style.Width(style.Fill), style.Height(style.Fill)).
				TrackScroll(scrollSt).
				ScrollbarInsets(style.Pad(0, 0, s.MobileBottomReserve(), 0))
			sc.Children(func() {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(t.Space(3), t.Space(3), reviewBottomPad, t.Space(3)),
					style.Gap(t.Space(3)),
				).Children(func() {
					// Layer 1: Plan vs Actual snapshot status summary (flat hairline section).
					summaryCard := ui.Column().Key("mb-rev-layer-summary").Style(
						style.Width(style.Fill),
						style.Padding(t.Space(3), 0),
						style.Gap(t.Space(2)),
					)
					summaryCard.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ClipboardCheck(), tok.Accent)
							ui.Text(docTitle).Style(
								style.FontSize(float32(tok.TextSection)),
								style.FontWeight(style.Semibold),
								style.TextColor(tok.Text),
								style.Grow(1),
								style.MinWidth(0),
								style.SingleLine(true),
								style.Ellipsis("…"),
							)
							ui.Text("计划 vs 实际").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.NoShrink(true))
						})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(4))).Children(func() {
							ui.Column().Style(style.Gap(t.Space(1))).Children(func() {
								ui.Text("步骤总数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ui.Text(fmt.Sprintf("%d 步", len(s.OutlineSteps))).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
							})
							ui.Column().Style(style.Gap(t.Space(1))).Children(func() {
								ui.Text("关联记录").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ui.Text(fmt.Sprintf("%d 项", len(s.CurrentRelatedDocs)+len(s.CurrentBacklinks))).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
							})
							ui.Column().Style(style.Gap(t.Space(1))).Children(func() {
								ui.Text("核对提示").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ui.Text(fmt.Sprintf("%d 条", len(s.CurrentDiagnostics))).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
							})
						})
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

					// Layer 2: Step-by-step execution alignment.
					stepsCard := ui.Column().Key("mb-rev-layer-steps").Style(
						style.Width(style.Fill),
						style.Padding(t.Space(3), 0),
						style.Gap(t.Space(2)),
					)
					stepsCard.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ListChecks(), tok.TextMuted)
							ui.Text("步骤执行对照").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						})
						if len(s.OutlineSteps) == 0 {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
								ui.Text("暂无可对照的实验步骤").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
								components.Button("返回实验模式", components.ButtonGhost).OnClick(func() {
									s.SetActiveTabMode(ModeLab)
									s.Invalidate()
								})
							})
						} else {
							for i, st := range s.OutlineSteps {
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(1), 0)).Children(func() {
									ui.Text(st.Title).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
									if st.Meta != "" {
										ui.Text(st.Meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
									}
								})
							}
						}
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

					// Layer 3: Quality & cross-reference verification.
					diagCard := ui.Column().Key("mb-rev-layer-diag").Style(
						style.Width(style.Fill),
						style.Padding(t.Space(3), 0),
						style.Gap(t.Space(2)),
					)
					diagCard.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							kit.IconBox(tok, lucide.ShieldCheck(), tok.TextMuted)
							ui.Text("质量与关联核对").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						})
						if len(s.CurrentDiagnostics) == 0 {
							ui.Text("所有核对项与参数约束均正常").Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
						} else {
							for i, d := range s.CurrentDiagnostics {
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								dotCol := tok.TextMuted
								gState := geo.StatusPlanned
								lbl := "提示"
								if d.Severity == "blocking" {
									dotCol = tok.Danger
									gState = geo.StatusDanger
									lbl = "需修正"
								} else if d.Severity == "needs_confirmation" {
									dotCol = tok.Warning
									gState = geo.StatusOverdue
									lbl = "待确认"
								}
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(1), 0)).Children(func() {
									geo.StatusGlyph(tok.Tokens, gState, geo.WithStatusSize(12), geo.WithStatusLabel(lbl))
									ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(dotCol), style.NoShrink(true))
									ui.Text(d.Message).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								})
							}
						}
					})
				})
			})
		})
	})
}

func (s *Shell) renderMobileNousSheet(tok theme.Tokens) {
	openSig := s.signalPool().Bool("mb-nous-sheet-open", &s.MobileNousSheetOpen)
	// Use a single 0.92 detent (rest offset = 0%) so mobile.Sheet does not size
	// the body to a taller max detent and translate the bottom composer below
	// the viewport on initial open.
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents:    []float32{0.92},
		Background: tok.Surface,
		Label:      "AsterNous 科研助手",
	}, func() {
		ui.Box().Key("mb-nous-sheet-body").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			s.renderDockedAsterNous()
		})
	})
}

func (s *Shell) renderMobileMaterialsSheet(tok theme.Tokens) {
	c := ui.Current()
	sa := c.SafeArea().Peek()
	vh := c.Size().Peek().Height
	sheetBottom := sa.Bottom + s.MobileBottomReserve() + float32(tok.Spacing8)
	sheetH := float32(520)
	if vh > 0 {
		sheetH = vh * 0.68
		maxAvail := vh - sa.Top - sheetBottom - float32(tok.Spacing12)
		if maxAvail > 0 && sheetH > maxAvail {
			sheetH = maxAvail
		}
		if sheetH < 320 && maxAvail >= 320 {
			sheetH = 320
		}
	}
	backdropAlpha := float32(0.28)
	if tok.Dark {
		backdropAlpha = 0.68
	}

	ui.Overlay(func() {
		ui.Box().Key("mb-materials-layer").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
		).Modal().Children(func() {
			backdrop := ui.ButtonBase().Key("mb-materials-backdrop").Style(
				style.Position(style.Absolute),
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Background(tok.Scrim),
				style.Opacity(backdropAlpha),
				style.Enter(style.Opacity(0)),
				style.Exit(style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Opacity: true}),
			).Label("收起材料与配液")
			backdrop.OnClick(func() {
				mygo.Haptics.Light()
				s.MobileMaterialsOpen = false
				s.Invalidate()
			})

			sheet := ui.Column().Key("mb-materials-sheet").Style(
				style.Position(style.Absolute),
				style.Left(float32(tok.Spacing8)),
				style.Right(float32(tok.Spacing8)),
				style.Bottom(sheetBottom),
				style.Height(sheetH),
				style.Enter(style.TranslatePercent(0, 12), style.Opacity(0)),
				style.Exit(style.TranslatePercent(0, 12), style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true}),
			)
			sheet.Children(func() {
				s.RenderMobileMaterials(tok)
			})
		})
	})
}
