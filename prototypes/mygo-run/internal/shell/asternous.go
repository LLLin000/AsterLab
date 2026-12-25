package shell

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"weak"

	"asterlab-mygo-prototype/internal/nlengine"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"

	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/source"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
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

const (
	nousAPIKeySecretName = "asterlab.asternous.api_key"
	nousExaKeySecretName = "asterlab.asternous.exa_key"
)

type nousSelectionBinding struct {
	Selection string
	DocPath   string
}

var (
	nousLiveDocProviders       weakShellMap[func() *vault.LiveDocument]
	nousReagentLookupProviders weakShellMap[func() *source.ReagentLookupService]
	nousPendingSelection       weakShellMap[nousSelectionBinding]
	nousStoreGenSigs           weakShellMap[*ui.Signal[int]]

	nousSecretsMu       sync.Mutex
	nousSecretsFallback = map[string]string{}
)

func resetNousSecretsFallbackForTest() {
	nousSecretsMu.Lock()
	nousSecretsFallback = map[string]string{}
	nousSecretsMu.Unlock()
}

func storeNousSecret(key, value string) error {
	trimmed := strings.TrimSpace(value)
	nousSecretsMu.Lock()
	if nousSecretsFallback == nil {
		nousSecretsFallback = map[string]string{}
	}
	if trimmed == "" {
		delete(nousSecretsFallback, key)
	} else {
		nousSecretsFallback[key] = trimmed
	}
	nousSecretsMu.Unlock()

	if testing.Testing() {
		return nil
	}
	if trimmed == "" {
		err := mygo.Secrets.Delete(key)
		if errors.Is(err, mygo.ErrSecretNotFound) || errors.Is(err, errors.ErrUnsupported) {
			return nil
		}
		return err
	}
	err := mygo.Secrets.Set(key, []byte(trimmed))
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}

func loadNousSecret(key string) string {
	nousSecretsMu.Lock()
	memVal, hasMem := nousSecretsFallback[key]
	nousSecretsMu.Unlock()
	if hasMem {
		return memVal
	}
	if testing.Testing() {
		return ""
	}
	raw, err := mygo.Secrets.Get(key)
	if err != nil {
		return ""
	}
	val := strings.TrimSpace(string(raw))
	if val != "" {
		nousSecretsMu.Lock()
		if nousSecretsFallback == nil {
			nousSecretsFallback = map[string]string{}
		}
		nousSecretsFallback[key] = val
		nousSecretsMu.Unlock()
	}
	return val
}

func resolveNousStartupAPIKey() string {
	for _, envName := range []string{"ASTERNOUS_API_KEY", "ASTERNOUS_LIVE_API_KEY"} {
		if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
			return v
		}
	}
	return loadNousSecret(nousAPIKeySecretName)
}

func resolveNousStartupExaKey() string {
	if v := strings.TrimSpace(os.Getenv("EXA_API_KEY")); v != "" {
		return v
	}
	return loadNousSecret(nousExaKeySecretName)
}

func hydrateNousSecrets(store *nousui.ChatStore) {
	if store == nil {
		return
	}
	if key := resolveNousStartupAPIKey(); key != "" {
		store.SetAPIKey(key)
	}
	if exa := resolveNousStartupExaKey(); exa != "" {
		store.SetExaKey(exa)
	}
}

// SetNousLiveDocProvider wires the active document's *vault.LiveDocument accessor
// so AsterNous commits participate directly in the human 100-step undo/redo ring.
func (s *Shell) SetNousLiveDocProvider(fn func() *vault.LiveDocument) {
	nousLiveDocProviders.set(s, fn)
}

func (s *Shell) nousLiveDocProvider() func() *vault.LiveDocument {
	fn, _ := nousLiveDocProviders.get(s)
	return fn
}

// SetNousReagentLookupProvider wires the shared *source.ReagentLookupService
// accessor so AsterNous Harness sessions reuse the host app's Vault cache,
// per-host rate limiter, and offline mode toggle.
func (s *Shell) SetNousReagentLookupProvider(fn func() *source.ReagentLookupService) {
	nousReagentLookupProviders.set(s, fn)
}

func (s *Shell) nousReagentLookup() *source.ReagentLookupService {
	fn, _ := nousReagentLookupProviders.get(s)
	if fn == nil {
		return nil
	}
	return fn()
}

// SyncNousReagentLookup pushes a freshly created or updated shared
// ReagentLookupService into the live AsterNous controller if one exists.
func (s *Shell) SyncNousReagentLookup(svc *source.ReagentLookupService) {
	if s == nil || s.nousCtrl == nil {
		return
	}
	s.nousCtrl.SetReagentLookup(svc)
}

func (s *Shell) activeNousPendingSelection() string {
	if s == nil {
		return ""
	}
	binding, ok := nousPendingSelection.get(s)
	if !ok || strings.TrimSpace(binding.Selection) == "" {
		return ""
	}
	if binding.DocPath != "" {
		curPath := s.nousDocProviderPath()
		if curPath != "" && curPath != binding.DocPath {
			return ""
		}
	}
	return binding.Selection
}

func (s *Shell) clearNousPendingSelection() {
	if s == nil {
		return
	}
	prev, _ := nousPendingSelection.get(s)
	nousPendingSelection.set(s, nousSelectionBinding{})
	if prev.Selection != "" {
		s.Invalidate()
	}
}

func formatNousSelectionDraft(selection string) string {
	trimmed := strings.TrimSpace(selection)
	if trimmed == "" {
		return ""
	}
	return "请帮我修改" + trimmed + "："
}

// BindNousSelection pre-binds a focused component/block description for the next
// AsterNous turn (e.g. triggered from the Inspector's "让 AI 修改" action),
// pre-populates the composer draft idempotently, and optionally opens the docked
// AsterNous drawer tab.
func (s *Shell) BindNousSelection(selection string, openDrawer bool) {
	if s == nil {
		return
	}
	trimmed := strings.TrimSpace(selection)
	if trimmed == "" {
		s.clearNousPendingSelection()
		return
	}
	nousPendingSelection.set(s, nousSelectionBinding{
		Selection: trimmed,
		DocPath:   s.nousDocProviderPath(),
	})
	store := s.ensureNousStore()
	draft := formatNousSelectionDraft(trimmed)
	curInput := strings.TrimSpace(store.Input.Peek())
	switch {
	case curInput == "", curInput == draft, curInput == trimmed, strings.HasPrefix(curInput, "请帮我修改"):
		store.SetComposerDraft(draft)
	case !strings.Contains(curInput, trimmed):
		store.SetComposerDraft(draft + "\n" + curInput)
	}
	if s.nousCtrl != nil {
		s.nousCtrl.SyncContext()
	}
	if openDrawer {
		s.RightOpen = true
		s.RightTab = 3
		s.ensureNousDockedSettings().Set(false)
		s.ensureNousOpen().Set(false)
		s.Invalidate()
	}
}

// resetNousForVault closes and drops the cached AsterNous controller/store and
// any pending selection when switching Vaults so AI never points at the old Vault.
func (s *Shell) resetNousForVault() {
	if s == nil {
		return
	}
	if s.nousCtrl != nil {
		_ = s.nousCtrl.Close()
		s.nousCtrl = nil
	}
	s.nousStore = nil
	nousPendingSelection.set(s, nousSelectionBinding{})
	if s.nousDockedSettings != nil {
		s.nousDockedSettings.Set(false)
	}
	if s.nousOpen != nil {
		s.nousOpen.Set(false)
	}
	if sig, ok := nousStoreGenSigs.get(s); ok && sig != nil {
		sig.Set(sig.Peek() + 1)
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
			if pending := s.activeNousPendingSelection(); pending != "" {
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
		OnTimerAction: func(action, _ string, seconds int, _ string) error {
			apply := func() {
				bt := &s.BenchTimer
				bt.Initialized = true
				switch action {
				case "start":
					if seconds > 0 {
						bt.TotalSec = seconds
						bt.RemainingSec = seconds
					} else if bt.RemainingSec <= 0 {
						bt.TotalSec = 15 * 60
						bt.RemainingSec = bt.TotalSec
					}
					bt.Running = true
				case "pause", "stop":
					bt.Running = false
				case "resume":
					if bt.RemainingSec > 0 {
						bt.Running = true
					}
				case "reset":
					bt.Running = false
					if seconds > 0 {
						bt.TotalSec = seconds
					}
					bt.RemainingSec = bt.TotalSec
				}
				s.saveBenchTimerState()
				s.Invalidate()
			}
			if s.hostCtx != nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
			return nil
		},
		OnAppAction: func(action, target string, _ map[string]any) error {
			t := strings.ToLower(strings.TrimSpace(target))
			apply := func() {
				switch action {
				case "navigate", "open":
					switch t {
					case "home":
						s.OpenHomeTab()
					case "calendar", "schedule":
						s.OpenCalendarTab()
					case "pantry", "reagents", "vivarium":
						s.OpenPantryTab()
					case "gallery", "images":
						s.OpenGalleryTab()
					case "krt":
						if s.OnOpenKRTModal != nil {
							s.OnOpenKRTModal()
						}
					}
				case "mode":
					if tab := s.ActiveTab(); tab != nil {
						if t == "run" || t == "lab" {
							tab.Mode = ModeLab
						} else if t == "design" || t == "edit" {
							tab.Mode = ModeEdit
						}
					}
				case "export":
					if t == "krt" && s.OnOpenKRTModal != nil {
						s.OnOpenKRTModal()
					}
				}
				s.Invalidate()
			}
			if s.hostCtx != nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
			return nil
		},
		OnWorkspaceMutated: func(scheme, _ string) {
			apply := func() {
				s.Invalidate()
			}
			if s.hostCtx != nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
		},
	}
}

func (s *Shell) nousDocProviderPath() string { return s.nousDocProvider().Path() }

func (s *Shell) ensureNousStoreGenSig() *ui.Signal[int] {
	if sig, ok := nousStoreGenSigs.get(s); ok && sig != nil {
		return sig
	}
	sig := ui.NewSignal(0)
	nousStoreGenSigs.set(s, sig)
	return sig
}

// ensureNousStoreRef creates the lightweight Signal-backed ChatStore without
// spinning up LiveController, and wires root-level overlay mounting flags.
func (s *Shell) ensureNousStoreRef() *nousui.ChatStore {
	if s.nousStore == nil {
		s.nousStore = nousui.NewChatStore()
	}
	s.nousStore.RootOverlayMounted = true
	s.nousStore.OnRequestCloseHostSettings = s.CloseSettings
	return s.nousStore
}

func (s *Shell) ensureNousStore() *nousui.ChatStore {
	s.ensureNous()
	return s.nousStore
}

// ensureNous lazily creates the AsterNous store/controller pair.
func (s *Shell) ensureNous() *nousadapter.LiveController {
	s.ensureNousStoreRef()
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
				ACIMode:       asternous.ACINLRouter,
				Advisor:       s.nousAdvisor,
				ReagentLookup: s.nousReagentLookup(),
			},
		)
		s.nousCtrl.SetOnTurnSent(s.clearNousPendingSelection)
		if c := currentUIContext(); c != nil {
			store := s.nousStore
			c.Post(func() {
				hydrateNousSecrets(store)
			})
		} else if s.hostCtx != nil {
			store := s.nousStore
			s.hostCtx.Post(func() {
				hydrateNousSecrets(store)
			})
		} else {
			hydrateNousSecrets(s.nousStore)
		}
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

// saveNousSettings persists write-only secrets via cross-platform mygo.Secrets
// (deleting them when cleared), applies updated model/provider/key settings to
// the live AsterNous session immediately, and reports status via toast.
func (s *Shell) saveNousSettings(st nousui.SettingsState) {
	if s == nil {
		return
	}
	ctrl := s.ensureNous()
	store := s.ensureNousStore()

	apiKey := strings.TrimSpace(store.APIKey())
	exaKey := strings.TrimSpace(store.ExaKey())
	if err := storeNousSecret(nousAPIKeySecretName, apiKey); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: fmt.Sprintf("保存模型密钥失败：%v", err)})
		s.Invalidate()
		return
	}
	if err := storeNousSecret(nousExaKeySecretName, exaKey); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: fmt.Sprintf("保存 Exa 密钥失败：%v", err)})
		s.Invalidate()
		return
	}

	cur := store.Settings.Peek()
	st.APIKeySet = apiKey != ""
	if st.APIKeySet {
		st.APIKeyMasked = cur.APIKeyMasked
	} else {
		st.APIKeyMasked = ""
	}
	st.ExaKeySet = exaKey != ""
	if st.ExaKeySet {
		st.ExaKeyMasked = cur.ExaKeyMasked
	} else {
		st.ExaKeyMasked = ""
	}

	err := ctrl.SaveSettings(st)
	s.notifySettingsChanged()
	s.Invalidate()
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		return
	}
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "AsterNous 助手配置已保存"})
}

func (s *Shell) nousSaveSettings(_ *nousadapter.LiveController) func(nousui.SettingsState) {
	return s.saveNousSettings
}

func (s *Shell) nousChatCallbacks(ctrl *nousadapter.LiveController) nousui.ChatCallbacks {
	return nousui.ChatCallbacks{
		OnSend: func(prompt string) {
			ctrl.Send(prompt)
			s.clearNousPendingSelection()
		},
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
	ui.DynamicOn(inSettings.Get, func(active bool) {
		icon := lucide.Settings()
		label := "科研助手设置"
		if active {
			icon = lucide.MessageSquare()
			label = "返回对话"
		}
		btn := components.IconButton(icon, label, components.ButtonGhost).OnClick(func() {
			inSettings.Set(!inSettings.Peek())
			s.Invalidate()
		})
		theme.ApplyTactilePress(btn)
	})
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
	c := ui.Current()
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })

	ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(40),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
			style.Padding(0, float32(tok.Spacing12)),
			style.Background(tok.Surface),
		).Children(func() {
			ui.Text(func() string {
				if inSettings.Get() {
					return "科研助手设置"
				}
				return "AsterNous"
			}).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
				style.Grow(1),
			).TooltipTruncated()
			s.renderNousSettingsToggleBtn(tok)
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Show(func() bool { return !inSettings.Get() }, func() {
			if pending := s.activeNousPendingSelection(); pending != "" {
				s.renderNousPendingSelectionBar(tok, pending)
			}
		})
		s.renderDockedAsterNousBody()
	})
}

func (s *Shell) renderNousPendingSelectionBar(tok theme.Tokens, pending string) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.InfoBg),
		style.BorderWidth(0, 0, 1, 0),
		style.BorderColor(tok.HairlineDivider),
	).Children(func() {
		geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(12), geo.WithStatusColor(tok.InfoText), geo.WithStatusLabel("已绑定上下文"))
		kit.IconBox(tok, lucide.Sparkles(), tok.InfoText)
		ui.Text(pending).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.InfoText),
			style.Grow(1),
			style.MinWidth(0),
			style.SingleLine(true),
			style.Ellipsis("…"),
		)
		components.IconButton(lucide.X(), "清除选中上下文", components.ButtonGhost).OnClick(func() {
			s.clearNousPendingSelection()
		})
	})
}

func (s *Shell) nousRootChatCallbacks() nousui.ChatCallbacks {
	return nousui.ChatCallbacks{
		OnSend: func(prompt string) {
			s.ensureNous().Send(prompt)
			s.clearNousPendingSelection()
		},
		OnSteer: func(prompt string) {
			s.ensureNous().Steer(prompt)
		},
		OnStop: func() {
			if s.nousCtrl != nil {
				s.nousCtrl.Cancel()
			}
		},
		OnApprove: func(id string, ok bool) {
			if s.nousCtrl != nil {
				s.nousCtrl.Approve(id, ok)
			}
		},
		OnSelectModel: func(modelID string) {
			ctrl := s.ensureNous()
			st := nousui.ApplyModelPreset(s.ensureNousStore().Settings.Peek(), modelID)
			_ = ctrl.SaveSettings(st)
		},
		OnNewSession: func() {
			s.ensureNous().NewSession()
		},
		OnSwitchSession: func(id string) {
			_ = s.ensureNous().SwitchSession(id)
		},
		OnInsertAsterML: func(aml string) {
			if err := s.ensureNous().InsertAsterML(aml); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
			}
		},
		StaticOrb: s.nousStaticOrb,
	}
}

// renderNousRootOverlays mounts the single standalone Tern-OMP overlay layer
// (/login, /logout, /model, /sessions, /skills, /mcp, /usage) at the root
// window layer for both desktop and mobile layouts.
func (s *Shell) renderNousRootOverlays() {
	if s == nil {
		return
	}
	genSig := s.ensureNousStoreGenSig()
	ui.DynamicOn(func() int {
		return genSig.Get()
	}, func(_ int) {
		store := s.ensureNousStoreRef()
		isMob := s.PeekMobileLayout()
		if store.MobilePreview != nil && store.MobilePreview.Peek() != isMob {
			mp := store.MobilePreview
			if c := ui.Current(); c != nil {
				c.Post(func() {
					if mp.Peek() != isMob {
						mp.Set(isMob)
					}
				})
			} else {
				mp.Set(isMob)
			}
		}
		nousui.RenderRootOverlays(store, s.nousRootChatCallbacks())
	})
}

func (s *Shell) renderFloatingAsterNous() {
	if s.RightOpen && (s.RightTab == 3 || s.RightTab == RightTabInspector) {
		return
	}
	// Desktop always provides the docked AsterNous button in the right rail;
	// suppress the duplicate floating bottom-right orb at rest so it never
	// occludes charts, tables, or scrollbars. Only show when explicitly opened.
	openSig := s.ensureNousOpen()
	shouldShow := func() bool {
		return openSig.Get()
	}
	ui.DynamicOn(shouldShow, func(show bool) {
		if !show {
			return
		}
		ctrl := s.ensureNous()
		docLabel := ""
		if tab := s.ActiveTab(); tab != nil && tab.Title != "" {
			docLabel = tab.Title
		}
		nousui.RenderFloatingAssistant(s.ensureNousStore(), nousui.FloatingOptions{
			Open:        openSig,
			DocLabel:    docLabel,
			StaticOrb:   s.nousStaticOrb,
			RightOffset: 58,
			OnSave:      s.nousSaveSettings(ctrl),
			Callbacks:   s.nousChatCallbacks(ctrl),
		})
	})
}
