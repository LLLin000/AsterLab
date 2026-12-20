package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"weak"

	"asterlab-mygo-prototype/internal/nlengine"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"

	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// weakShellMap attaches optional extension hooks/state to *Shell instances
// without altering Shell struct layout or retaining dead shells in tests.
type weakShellMap[T any] struct {
	mu sync.RWMutex
	m  map[weak.Pointer[Shell]]T
}

func (w *weakShellMap[T]) get(s *Shell) (T, bool) {
	var zero T
	if s == nil {
		return zero, false
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.m == nil {
		return zero, false
	}
	v, ok := w.m[weak.Make(s)]
	return v, ok
}

func (w *weakShellMap[T]) set(s *Shell, val T) {
	if s == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.m == nil {
		w.m = make(map[weak.Pointer[Shell]]T)
	}
	for k := range w.m {
		if k.Value() == nil {
			delete(w.m, k)
		}
	}
	w.m[weak.Make(s)] = val
}

var (
	nousLiveDocProviders weakShellMap[func() *vault.LiveDocument]
	nousPendingSelection weakShellMap[string]
)

// SetNousLiveDocProvider wires the active document's *vault.LiveDocument accessor
// so AsterNous commits participate directly in the human 100-step undo/redo ring.
func (s *Shell) SetNousLiveDocProvider(fn func() *vault.LiveDocument) {
	nousLiveDocProviders.set(s, fn)
}

func (s *Shell) nousLiveDocProvider() func() *vault.LiveDocument {
	fn, _ := nousLiveDocProviders.get(s)
	return fn
}

// BindNousSelection pre-binds a focused component/block description for the next
// AsterNous turn (e.g. triggered from the Inspector's "让 AI 修改" action) and
// optionally opens the docked AsterNous drawer tab.
func (s *Shell) BindNousSelection(selection string, openDrawer bool) {
	if s == nil {
		return
	}
	nousPendingSelection.set(s, selection)
	if openDrawer {
		s.RightOpen = true
		s.RightTab = 3
		s.ensureNousOpen().Set(false)
		s.Invalidate()
	}
}

// nousDocProvider builds the live accessor over the active document. All
// closures re-read shell state per call, so the cached controller/host stay
// valid across tab switches and vault changes.
func (s *Shell) nousDocProvider() nousadapter.DocProvider {
	return nousadapter.DocProvider{
		Path: func() string {
			tab := s.ActiveTab()
			rel := ""
			if tab != nil {
				rel = tab.FilePath
			}
			if rel == "" {
				rel = s.CurrentDocRelPath
			}
			if rel == "" || filepath.IsAbs(rel) {
				return rel
			}
			if root := s.VaultPathInput; root != "" {
				return filepath.Join(root, rel)
			}
			return rel
		},
		Source: func() string {
			if s.NousDocSource != nil {
				return s.NousDocSource()
			}
			p := s.nousDocProviderPath()
			if p == "" {
				return ""
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return ""
			}
			return string(b)
		},
		Dirty: func() bool { return s.NousDocDirty != nil && s.NousDocDirty() },
		ModeLab: func() bool {
			tab := s.ActiveTab()
			return tab != nil && tab.Mode == ModeLab
		},
		VaultRoot: func() string { return s.VaultPathInput },
		LiveDoc: func() *vault.LiveDocument {
			if s == nil || s.ActiveTab() == nil {
				return nil
			}
			fn := s.nousLiveDocProvider()
			if fn == nil {
				return nil
			}
			return fn()
		},
		OnCommitted: func(newSource string) {
			if s.OnNousCommitted != nil {
				s.OnNousCommitted(newSource)
			}
			s.Invalidate()
		},
		OnInsertAsterML: s.OnNousInsertAsterML,
		ActiveSelection: func() string {
			if pending, ok := nousPendingSelection.get(s); ok && pending != "" {
				return pending
			}
			if s.NousActiveSelection != nil {
				return s.NousActiveSelection()
			}
			return ""
		},
		CalendarEvents: func() []nousadapter.CalendarEntry {
			out := make([]nousadapter.CalendarEntry, 0, len(s.CalendarEvents))
			for _, ev := range s.CalendarEvents {
				out = append(out, nousadapter.CalendarEntry{
					ID:         ev.ID,
					Domain:     string(ev.Domain),
					Kind:       string(ev.Kind),
					DateYMD:    ev.DateYMD,
					Title:      ev.Title,
					Subtitle:   ev.Subtitle,
					Severity:   string(ev.Severity),
					SourceID:   ev.SourceID,
					SourceType: ev.SourceType,
					Done:       ev.Done,
				})
			}
			return out
		},
		PantryItems: func() []nousadapter.PantryEntry {
			out := make([]nousadapter.PantryEntry, 0, len(s.PantryItems))
			for _, it := range s.PantryItems {
				out = append(out, nousadapter.PantryEntry{
					ID:            it.ID,
					Name:          it.Name,
					Location:      it.Location,
					Status:        it.Status,
					ExpiresOn:     it.ExpiresOn,
					LotNumber:     it.LotNumber,
					CatalogNumber: it.CatalogNumber,
				})
			}
			return out
		},
		MatchedReagents: func() []nousadapter.PantryEntry {
			out := make([]nousadapter.PantryEntry, 0, len(s.CurrentMatchedReagents))
			for _, it := range s.CurrentMatchedReagents {
				out = append(out, nousadapter.PantryEntry{
					ID:        it.ID,
					Name:      it.Name,
					Location:  it.Location,
					Status:    it.Status,
					ExpiresOn: it.ExpiresOn,
				})
			}
			return out
		},
		ActiveTimers: func() []nousadapter.TimerEntry {
			out := make([]nousadapter.TimerEntry, 0, len(s.ActiveTimers)+len(s.VaultTimers)+1)
			for _, t := range s.ActiveTimers {
				rem := 0
				if t.RemainingS != nil {
					rem = int(*t.RemainingS)
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "run",
					ID:           t.TimerID,
					Title:        fmt.Sprintf("%s (%s)", t.RunTitle, t.TaskKey),
					Status:       t.Status,
					Mode:         t.Mode,
					ElapsedSec:   int(t.ElapsedS),
					RemainingSec: rem,
				})
			}
			for _, t := range s.VaultTimers {
				rem := t.PlannedSec - t.ElapsedSec
				if rem < 0 {
					rem = 0
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "vault",
					ID:           t.TimerID,
					Title:        fmt.Sprintf("%s · %s", t.DocTitle, t.Title),
					Status:       t.Status,
					Mode:         t.Mode,
					ElapsedSec:   t.ElapsedSec,
					RemainingSec: rem,
					RelPath:      t.RelPath,
				})
			}
			if s.BenchTimer.Initialized && (s.BenchTimer.Running || s.BenchTimer.RemainingSec > 0) {
				status := "paused"
				if s.BenchTimer.Running {
					status = "running"
				}
				out = append(out, nousadapter.TimerEntry{
					Source:       "bench",
					ID:           "bench-timer",
					Title:        "Bench Countdown",
					Status:       status,
					Mode:         "countdown",
					ElapsedSec:   s.BenchTimer.TotalSec - s.BenchTimer.RemainingSec,
					RemainingSec: s.BenchTimer.RemainingSec,
				})
			}
			return out
		},
		VaultFiles: func() []nousadapter.VaultFileEntry {
			out := make([]nousadapter.VaultFileEntry, 0, len(s.VaultFiles))
			for _, f := range s.VaultFiles {
				if f.IsTemplate || f.IsAsset {
					continue
				}
				title := f.Title
				if title == "" {
					title = f.Name
				}
				out = append(out, nousadapter.VaultFileEntry{
					RelPath: f.RelPath,
					Title:   title,
					Folder:  f.Folder,
					Date:    f.Date,
				})
			}
			return out
		},
	}
}

func (s *Shell) nousDocProviderPath() string { return s.nousDocProvider().Path() }

func (s *Shell) ensureNousStore() *nousui.ChatStore {
	s.ensureNous()
	return s.nousStore
}

// ensureNous lazily creates the AsterNous store/controller pair.
func (s *Shell) ensureNous() *nousadapter.LiveController {
	if s.nousStore == nil {
		s.nousStore = nousui.NewChatStore()
	}
	if s.nousCtrl == nil {
		postFn := func(fn func()) {
			if fn == nil {
				return
			}
			if s.hostCtx != nil {
				s.hostCtx.Post(fn)
				return
			}
			fn()
		}
		if s.nousAdvisor == nil {
			s.nousAdvisor = nlengine.OpenDefaultSemanticAdvisor()
		}
		s.nousCtrl = nousadapter.NewLiveControllerWithOptions(
			s.nousDocProvider(),
			s.nousStore,
			postFn,
			nousadapter.LiveControllerOptions{
				ACIMode: asternous.ACINLRouter,
				Advisor: s.nousAdvisor,
			},
		)
	}
	return s.nousCtrl
}

func (s *Shell) ensureNousOpen() *ui.Signal[bool] {
	if s.nousOpen == nil {
		s.nousOpen = ui.NewSignal(false)
	}
	return s.nousOpen
}

func (s *Shell) ensureNousDockedSettings() *ui.Signal[bool] {
	if s.nousDockedSettings == nil {
		s.nousDockedSettings = ui.NewSignal(false)
	}
	return s.nousDockedSettings
}

func (s *Shell) nousSaveSettings(ctrl *nousadapter.LiveController) func(nousui.SettingsState) {
	return func(st nousui.SettingsState) {
		if err := ctrl.SaveSettings(st); err != nil {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			return
		}
		s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "AsterNous 助手配置已保存"})
	}
}

func (s *Shell) nousChatCallbacks(ctrl *nousadapter.LiveController) nousui.ChatCallbacks {
	return nousui.ChatCallbacks{
		OnSend:    ctrl.Send,
		OnSteer:   ctrl.Steer,
		OnStop:    ctrl.Cancel,
		OnApprove: ctrl.Approve,
		OnSelectModel: func(modelID string) {
			st := nousui.ApplyModelPreset(s.ensureNousStore().Settings.Peek(), modelID)
			_ = ctrl.SaveSettings(st)
		},
		OnNewSession: ctrl.NewSession,
		OnSwitchSession: func(id string) {
			_ = ctrl.SwitchSession(id)
		},
		OnInsertAsterML: func(aml string) {
			if err := ctrl.InsertAsterML(aml); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
			}
		},
		StaticOrb: s.nousStaticOrb,
	}
}

func (s *Shell) renderNousSettingsToggleBtn(tok theme.Tokens) {
	inSettings := s.ensureNousDockedSettings()
	icon := lucide.Settings()
	label := "科研助手设置"
	if inSettings.Get() {
		icon = lucide.MessageSquare()
		label = "返回对话"
	}
	btn := components.IconButton(icon, label, components.ButtonGhost).OnClick(func() {
		inSettings.Set(!inSettings.Peek())
	})
	theme.ApplyTactilePress(btn)
}

func (s *Shell) renderDockedAsterNousBody() {
	ctrl := s.ensureNous()
	store := s.ensureNousStore()
	inSettings := s.ensureNousDockedSettings()

	ui.Box().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.Show(inSettings, func() {
			nousui.RenderSettings(store, true, s.nousSaveSettings(ctrl))
		}, func() {
			nousui.RenderChat(store, s.nousChatCallbacks(ctrl))
		})
	})
}

func (s *Shell) renderDockedAsterNous() {
	inSettings := s.ensureNousDockedSettings()
	tok := theme.GetTokens(ui.Current().Theme())

	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(40),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Padding(0, float32(tok.Spacing12)),
			style.Background(tok.Surface),
		).Children(func() {
			title := "AsterNous"
			if inSettings.Get() {
				title = "科研助手设置"
			}
			ui.Text(title).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
			)
			s.renderNousSettingsToggleBtn(tok)
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		s.renderDockedAsterNousBody()
	})
}

func (s *Shell) renderFloatingAsterNous() {
	if s.RightOpen && s.RightTab == 3 {
		return
	}
	if c := ui.Current(); c != nil && !s.ensureNousOpen().Get() {
		sz := c.Size().Peek()
		if (sz.Width > 0 && sz.Width < 1100) || (sz.Height > 0 && sz.Height < 680) {
			return
		}
	}
	ctrl := s.ensureNous()
	docLabel := ""
	if tab := s.ActiveTab(); tab != nil && tab.Title != "" {
		docLabel = tab.Title
	}
	nousui.RenderFloatingAssistant(s.ensureNousStore(), nousui.FloatingOptions{
		Open:        s.ensureNousOpen(),
		DocLabel:    docLabel,
		StaticOrb:   s.nousStaticOrb,
		RightOffset: 58,
		OnSave:      s.nousSaveSettings(ctrl),
		Callbacks:   s.nousChatCallbacks(ctrl),
	})
}
