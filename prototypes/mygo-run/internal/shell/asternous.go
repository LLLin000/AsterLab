package shell

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"asterlab-mygo-prototype/internal/nlengine"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"

	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/source"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/agent"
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

type nousZoomSVGState struct {
	open     bool
	source   string
	lightbox kit.DarkroomLightboxState
}

type nousMediaLightboxState struct {
	open        bool
	filePath    string
	title       string
	formatBadge string
	isSVG       bool
	svgSource   string
	img         ui.ImageSource
	loadErr     string
	lightbox    kit.DarkroomLightboxState
}

var (
	nousLiveDocProviders          weakShellMap[func() *vault.LiveDocument]
	nousReagentLookupProviders    weakShellMap[func() *source.ReagentLookupService]
	nousWorkspaceURIHandlers      weakShellMap[func(uri string) error]
	nousOpenMediaArtifactHandlers weakShellMap[func(path string) error]
	nousZoomSVGHandlers           weakShellMap[func(svgSource string)]
	nousWorkspaceMutatedHandlers  weakShellMap[func(scheme, id string)]
	nousWorkspaceBridges          weakShellMap[nousadapter.WorkspaceBridge]
	nousZoomSVGStates             weakShellMap[*nousZoomSVGState]
	nousMediaLightboxStates       weakShellMap[*nousMediaLightboxState]
	nousPendingSelection          weakShellMap[nousSelectionBinding]
	nousStoreGenSigs              weakShellMap[*ui.Signal[int]]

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

// SetNousWorkspaceURIHandler registers the host URI router invoked when users
// click citations/links (pantry://, vivarium://, calendar://, vault://, krt://,
// gallery://, doi://, https://) inside AsterNous chat or app actions.
func (s *Shell) SetNousWorkspaceURIHandler(fn func(uri string) error) {
	nousWorkspaceURIHandlers.set(s, fn)
}

// HandleWorkspaceURI dispatches a workspace or external citation URI through
// the registered host handler, falling back to built-in shell views when unset.
func (s *Shell) HandleWorkspaceURI(uri string) error {
	if s == nil {
		return nil
	}
	raw := strings.TrimSpace(uri)
	if raw == "" {
		return nil
	}
	if fn, ok := nousWorkspaceURIHandlers.get(s); ok && fn != nil {
		return fn(raw)
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "vivarium://"):
		s.OpenWorkbench("pantry", "vivarium")
		s.Invalidate()
		return nil
	case strings.HasPrefix(lower, "pantry://"):
		s.OpenPantryTab()
		s.Invalidate()
		return nil
	case strings.HasPrefix(lower, "calendar://"):
		s.OpenCalendarTab()
		s.Invalidate()
		return nil
	case strings.HasPrefix(lower, "gallery://"):
		s.OpenGalleryTab()
		s.Invalidate()
		return nil
	case strings.HasPrefix(lower, "krt://"):
		if s.OnOpenKRTModal != nil {
			s.OnOpenKRTModal()
			s.Invalidate()
		}
		return nil
	default:
		return fmt.Errorf("未配置工作区链接处理器：%s", raw)
	}
}

// SetNousZoomSVGHandler registers an optional host handler for zooming SVG
// figures rendered inside AsterNous chat fences.
func (s *Shell) SetNousZoomSVGHandler(fn func(svgSource string)) {
	nousZoomSVGHandlers.set(s, fn)
}

func (s *Shell) ensureNousZoomSVGState() *nousZoomSVGState {
	if st, ok := nousZoomSVGStates.get(s); ok && st != nil {
		return st
	}
	st := &nousZoomSVGState{
		lightbox: kit.DarkroomLightboxState{Zoom: 1.0},
	}
	nousZoomSVGStates.set(s, st)
	return st
}

// OpenNousZoomSVG opens the built-in darkroom lightbox overlay for an SVG
// diagram emitted in AsterNous chat.
func (s *Shell) OpenNousZoomSVG(svgSource string) {
	if s == nil || strings.TrimSpace(svgSource) == "" {
		return
	}
	st := s.ensureNousZoomSVGState()
	st.source = svgSource
	st.lightbox = kit.DarkroomLightboxState{Zoom: 1.0}
	st.open = true
	s.Invalidate()
}

// CloseNousZoomSVG dismisses the built-in chat SVG zoom lightbox.
func (s *Shell) CloseNousZoomSVG() {
	if s == nil {
		return
	}
	if st, ok := nousZoomSVGStates.get(s); ok && st != nil {
		st.open = false
		st.source = ""
		s.Invalidate()
	}
}

// SyncNousContext immediately pushes the active tab's file path and ModeLab
// state to the live AsterNous controller so tab switches and Design↔Run toggles
// never leave ModeLab or activeDocURI stale.
func (s *Shell) SyncNousContext() {
	if s == nil {
		return
	}
	if s.nousStore != nil {
		s.nousStore.VaultRoot = strings.TrimSpace(s.VaultPathInput)
	}
	if s.nousCtrl == nil {
		return
	}
	s.nousCtrl.SyncContext()
}

// IsMediaArtifactPath classifies a path/URI by file extension into raster/SVG
// image media vs external document/table media (never opened as .asterml).
func IsMediaArtifactPath(raw string) (ext string, isImage bool, isMedia bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false, false
	}
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	ext = strings.ToLower(filepath.Ext(trimmed))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg":
		return ext, true, true
	case ".pdf", ".html", ".htm", ".csv", ".tsv":
		return ext, false, true
	default:
		return ext, false, false
	}
}

// SetNousOpenMediaArtifactHandler registers the host handler invoked when users
// click eval chart/media artifacts inside AsterNous chat strips.
func (s *Shell) SetNousOpenMediaArtifactHandler(fn func(path string) error) {
	nousOpenMediaArtifactHandlers.set(s, fn)
}

func (s *Shell) ensureNousMediaLightboxState() *nousMediaLightboxState {
	if st, ok := nousMediaLightboxStates.get(s); ok && st != nil {
		return st
	}
	st := &nousMediaLightboxState{
		lightbox: kit.DarkroomLightboxState{Zoom: 1.0},
	}
	nousMediaLightboxStates.set(s, st)
	return st
}

// OpenNousMediaLightbox opens a local image artifact (.png/.jpg/.jpeg/.webp/.gif/.svg)
// inside AsterLab's native DarkroomLightbox overlay without ever opening it in the .asterml editor.
func (s *Shell) OpenNousMediaLightbox(absPath string) error {
	if s == nil {
		return nil
	}
	p := strings.TrimSpace(absPath)
	if p == "" {
		return fmt.Errorf("媒体文件路径为空")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("无法读取媒体文件 %s：%w", filepath.Base(p), err)
	}
	ext := strings.ToLower(filepath.Ext(p))
	st := s.ensureNousMediaLightboxState()
	st.filePath = p
	st.title = filepath.Base(p)
	st.formatBadge = strings.ToUpper(strings.TrimPrefix(ext, "."))
	st.lightbox = kit.DarkroomLightboxState{Zoom: 1.0}
	st.loadErr = ""
	st.img = nil
	st.svgSource = ""
	if ext == ".svg" {
		st.isSVG = true
		st.svgSource = string(raw)
	} else {
		st.isSVG = false
		img, dErr := ui.DecodeImage(raw)
		if dErr != nil {
			st.loadErr = dErr.Error()
		} else {
			st.img = img
		}
	}
	st.open = true
	s.Invalidate()
	return nil
}

// CloseNousMediaLightbox closes the built-in media artifact lightbox.
func (s *Shell) CloseNousMediaLightbox() {
	if s == nil {
		return
	}
	if st, ok := nousMediaLightboxStates.get(s); ok && st != nil {
		st.open = false
		st.filePath = ""
		st.svgSource = ""
		st.img = nil
		st.loadErr = ""
		s.Invalidate()
	}
}

// IsNousMediaLightboxOpen reports whether the native media artifact lightbox is currently open.
func (s *Shell) IsNousMediaLightboxOpen() bool {
	if s == nil {
		return false
	}
	st, ok := nousMediaLightboxStates.get(s)
	return ok && st != nil && st.open
}

// NousMediaLightboxPath returns the file path currently shown in the native media lightbox.
func (s *Shell) NousMediaLightboxPath() string {
	if s == nil {
		return ""
	}
	st, ok := nousMediaLightboxStates.get(s)
	if !ok || st == nil || !st.open {
		return ""
	}
	return st.filePath
}

// SetNousWorkspaceMutatedHandler registers the host callback invoked after
// AsterNous commits a domain mutation so real stores and views refresh cleanly.
func (s *Shell) SetNousWorkspaceMutatedHandler(fn func(scheme, id string)) {
	nousWorkspaceMutatedHandlers.set(s, fn)
}

// SetNousWorkspaceBridge wires the live AsterLab WorkspaceBridge into
// nousadapter.DocProvider so every DomainAdapter operates directly on real
// AsterLab stores and live GUI selections.
func (s *Shell) SetNousWorkspaceBridge(bridge nousadapter.WorkspaceBridge) {
	nousWorkspaceBridges.set(s, bridge)
}

func (s *Shell) nousWorkspaceBridge() nousadapter.WorkspaceBridge {
	b, _ := nousWorkspaceBridges.get(s)
	return b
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
				rem := s.BenchTimer.RemainingSec
				if s.BenchTimer.Running {
					status = "running"
					if !s.BenchTimer.StartedAt.IsZero() {
						rem = s.BenchTimer.BaseRemSec - int(time.Since(s.BenchTimer.StartedAt).Seconds())
						if rem < 0 {
							rem = 0
						}
					}
				}
				elapsed := s.BenchTimer.TotalSec - rem
				if elapsed < 0 {
					elapsed = 0
				}
				tmID := strings.TrimSpace(s.BenchTimer.ID)
				if tmID == "" {
					tmID = "bench-timer"
				}
				tmTitle := strings.TrimSpace(s.BenchTimer.Title)
				if tmTitle == "" {
					tmTitle = "Bench Countdown"
				}
				var planSteps []nousadapter.TimerPlanStep
				if len(s.BenchTimer.Steps) > 0 {
					planSteps = make([]nousadapter.TimerPlanStep, len(s.BenchTimer.Steps))
					for i, st := range s.BenchTimer.Steps {
						planSteps[i] = nousadapter.TimerPlanStep{
							Title:       st.Title,
							DurationSec: st.DurationSec,
							Mode:        st.Mode,
							Temp:        st.Temp,
						}
					}
				}
				out = append(out, nousadapter.TimerEntry{
					Source:        "bench",
					ID:            tmID,
					Title:         tmTitle,
					Status:        status,
					Mode:          "countdown",
					ElapsedSec:    elapsed,
					RemainingSec:  rem,
					Steps:         planSteps,
					ActiveStepIdx: s.BenchTimer.ActiveStepIdx,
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
		OnTimerAction: func(action, id string, seconds int, title string) error {
			apply := func() {
				s.applyBenchTimerPlanAction(action, id, seconds, title, nil)
			}
			if s.hostCtx != nil && currentUIContext() == nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
			return nil
		},
		OnTimerPlanAction: func(action, id string, seconds int, title string, steps []nousadapter.TimerPlanStep) error {
			copied := append([]nousadapter.TimerPlanStep(nil), steps...)
			apply := func() {
				s.applyBenchTimerPlanAction(action, id, seconds, title, copied)
			}
			if s.hostCtx != nil && currentUIContext() == nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
			return nil
		},
		OnAppAction: func(action, target string, props map[string]any) error {
			act := strings.ToLower(strings.TrimSpace(action))
			rawTarget := strings.TrimSpace(target)
			t := strings.ToLower(rawTarget)
			if err := s.validateNousAppAction(act, rawTarget, t, props); err != nil {
				return err
			}
			if s.hostCtx != nil && currentUIContext() == nil {
				s.hostCtx.Post(func() {
					if err := s.applyNousAppAction(act, rawTarget, t, props); err != nil {
						s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
						s.Invalidate()
					}
				})
				return nil
			}
			return s.applyNousAppAction(act, rawTarget, t, props)
		},
		OnWorkspaceMutated: func(scheme, id string) {
			if fn, ok := nousWorkspaceMutatedHandlers.get(s); ok && fn != nil {
				fn(scheme, id)
				return
			}
			apply := func() {
				s.Invalidate()
			}
			if s.hostCtx != nil {
				s.hostCtx.Post(apply)
			} else {
				apply()
			}
		},
		Bridge: s.nousWorkspaceBridge(),
	}
}

func (s *Shell) applyBenchTimerAction(action string, seconds int) {
	s.applyBenchTimerPlanAction(action, "", seconds, "", nil)
}

func (s *Shell) applyBenchTimerPlanAction(action, id string, seconds int, title string, steps []nousadapter.TimerPlanStep) {
	if s == nil {
		return
	}
	bt := &s.BenchTimer
	bt.Initialized = true
	now := time.Now()
	if trimmedID := strings.TrimSpace(id); trimmedID != "" {
		bt.ID = trimmedID
	} else if bt.ID == "" {
		bt.ID = "bench-timer"
	}
	if trimmedTitle := strings.TrimSpace(title); trimmedTitle != "" && trimmedTitle != "Bench Countdown" {
		bt.Title = trimmedTitle
	} else if bt.Title == "" && trimmedTitle != "" {
		bt.Title = trimmedTitle
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if len(steps) > 0 {
		converted := make([]BenchTimerStep, len(steps))
		for i, st := range steps {
			converted[i] = BenchTimerStep{
				Title:       st.Title,
				DurationSec: st.DurationSec,
				Mode:        st.Mode,
				Temp:        st.Temp,
			}
		}
		bt.Steps = converted
		bt.ActiveStepIdx = 0
		if seconds <= 0 && converted[0].DurationSec > 0 {
			seconds = converted[0].DurationSec
		}
	} else if act == "start" || (act == "reset" && seconds > 0) {
		bt.Steps = nil
		bt.ActiveStepIdx = 0
	}
	switch act {
	case "start":
		if seconds > 0 {
			bt.TotalSec = seconds
			bt.RemainingSec = seconds
		} else if bt.RemainingSec <= 0 {
			if bt.TotalSec <= 0 {
				bt.TotalSec = 15 * 60
			}
			bt.RemainingSec = bt.TotalSec
		}
		bt.BaseRemSec = bt.RemainingSec
		bt.StartedAt = now
		bt.Running = true
	case "resume":
		if bt.RemainingSec > 0 {
			bt.BaseRemSec = bt.RemainingSec
			bt.StartedAt = now
			bt.Running = true
		}
	case "pause", "stop":
		if bt.Running && !bt.StartedAt.IsZero() {
			rem := bt.BaseRemSec - int(time.Since(bt.StartedAt).Seconds())
			if rem < 0 {
				rem = 0
			}
			bt.RemainingSec = rem
		}
		bt.BaseRemSec = bt.RemainingSec
		bt.StartedAt = time.Time{}
		bt.Running = false
	case "reset":
		bt.Running = false
		bt.StartedAt = time.Time{}
		if seconds > 0 {
			bt.TotalSec = seconds
		} else if bt.TotalSec <= 0 {
			bt.TotalSec = 15 * 60
		}
		bt.RemainingSec = bt.TotalSec
		bt.BaseRemSec = bt.TotalSec
	}
	s.saveBenchTimerState()
	s.Invalidate()
}

func propString(props map[string]any, keys ...string) string {
	for _, k := range keys {
		if props == nil {
			continue
		}
		if v, ok := props[k]; ok {
			if str, ok := v.(string); ok {
				if trimmed := strings.TrimSpace(str); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func propBool(props map[string]any, keys ...string) (bool, bool) {
	if props == nil {
		return false, false
	}
	for _, k := range keys {
		v, ok := props[k]
		if !ok || v == nil {
			continue
		}
		switch b := v.(type) {
		case bool:
			return b, true
		case string:
			low := strings.ToLower(strings.TrimSpace(b))
			if low == "true" || low == "1" || low == "yes" {
				return true, true
			}
			if low == "false" || low == "0" || low == "no" {
				return false, true
			}
		}
	}
	return false, false
}

func parseOpenModeProp(raw string) OpenMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "lab", "run":
		return OpenModeLab
	case "edit", "design":
		return OpenModeEdit
	case "review":
		return OpenModeReview
	case "source":
		return OpenModeSource
	default:
		return OpenModeDefault
	}
}

func normalizeNousExportFormat(rawTarget, lowerTarget string, props map[string]any) string {
	fmtStr := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(propString(props, "format")), "."))
	if fmtStr == "" && !strings.Contains(rawTarget, "://") && lowerTarget != "export" {
		fmtStr = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(lowerTarget), "."))
	}
	switch fmtStr {
	case "markdown":
		return "md"
	case "word":
		return "docx"
	default:
		return fmtStr
	}
}

func (s *Shell) resolveNousPinTarget(rawTarget string) (kind, target, subTarget string) {
	raw := strings.TrimSpace(rawTarget)
	if raw == "" {
		return "", "", ""
	}
	low := strings.ToLower(raw)
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err == nil {
			scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
			host := strings.TrimSpace(u.Host)
			path := strings.Trim(strings.TrimSpace(u.Path), "/")
			switch scheme {
			case "vault":
				rel := host
				if rel != "" && path != "" {
					rel = rel + "/" + path
				} else if rel == "" {
					rel = path
				}
				if dec, dErr := url.PathUnescape(rel); dErr == nil {
					rel = dec
				}
				rel = strings.Trim(filepath.ToSlash(strings.TrimSpace(rel)), "/")
				if rel == "" {
					return vault.PinKindURI, raw, ""
				}
				if strings.HasSuffix(strings.ToLower(rel), ".asterml") {
					return vault.PinKindFile, rel, ""
				}
				return vault.PinKindFolder, rel, ""
			case "pantry":
				hLow := strings.ToLower(host)
				segs := strings.Split(path, "/")
				if (hLow == "box" || hLow == "boxes") && len(segs) > 0 && strings.TrimSpace(segs[0]) != "" {
					return vault.PinKindBox, "pantry", strings.TrimSpace(segs[0])
				}
				switch hLow {
				case "table":
					return vault.PinKindTool, "pantry", "table"
				case "boxes":
					return vault.PinKindTool, "pantry", "boxes"
				default:
					return vault.PinKindTool, "pantry", "shelf"
				}
			case "vivarium":
				return vault.PinKindTool, "pantry", "vivarium"
			default:
				return vault.PinKindURI, raw, ""
			}
		}
		return vault.PinKindURI, raw, ""
	}
	switch low {
	case "vivarium", "animals", "cages":
		return vault.PinKindTool, "pantry", "vivarium"
	case "pantry", "reagents", "shelf":
		return vault.PinKindTool, "pantry", "shelf"
	case "plate", "dilution", "sop":
		return vault.PinKindTool, low, ""
	}
	if strings.HasPrefix(low, "box:") {
		return vault.PinKindBox, "pantry", strings.TrimSpace(raw[4:])
	}
	cleanRel := strings.Trim(filepath.ToSlash(raw), "/")
	if strings.HasSuffix(strings.ToLower(cleanRel), ".asterml") {
		return vault.PinKindFile, cleanRel, ""
	}
	for _, f := range s.VaultFolders {
		if strings.EqualFold(strings.Trim(filepath.ToSlash(f), "/"), cleanRel) {
			return vault.PinKindFolder, cleanRel, ""
		}
	}
	return vault.PinKindFile, cleanRel, ""
}

func (s *Shell) findMatchingHomePinID(rawTarget, kind, target, subTarget string) string {
	for _, p := range s.HomePins {
		if p.ID == rawTarget {
			return p.ID
		}
		if strings.EqualFold(p.Kind, kind) && strings.EqualFold(p.Target, target) && strings.EqualFold(p.SubTarget, subTarget) {
			return p.ID
		}
		if kind == vault.PinKindBox && strings.EqualFold(p.Kind, vault.PinKindBox) && strings.EqualFold(p.SubTarget, subTarget) {
			return p.ID
		}
	}
	return ""
}

func (s *Shell) validateNousAppAction(act, rawTarget, lowerTarget string, props map[string]any) error {
	switch act {
	case "sync_lan":
		if s.OnQuickLANSync == nil {
			return errors.New("局域网同步处理器未就绪")
		}
	case "export":
		fmtKey := normalizeNousExportFormat(rawTarget, lowerTarget, props)
		switch fmtKey {
		case "krt":
			if s.OnOpenKRTModal == nil && s.OnExportActiveDoc == nil {
				return errors.New("KRT 导出处理器未就绪")
			}
		case "md", "html", "pdf", "docx":
			if s.OnExportActiveDoc == nil {
				return fmt.Errorf("当前环境未注册 %s 导出处理器", fmtKey)
			}
		default:
			return fmt.Errorf("[INVALID_ARGS] 不支持的导出格式 %q（仅支持 krt / md / html / pdf / docx）", fmtKey)
		}
	case "pin":
		if rawTarget == "" {
			return errors.New("[INVALID_ARGS] ui.pin 缺少目标地址")
		}
		if pinned, has := propBool(props, "pinned"); has && !pinned {
			if s.OnRemoveHomePin == nil {
				return errors.New("主页取消固定处理器未就绪")
			}
			kind, target, subTarget := s.resolveNousPinTarget(rawTarget)
			if s.findMatchingHomePinID(rawTarget, kind, target, subTarget) == "" {
				return fmt.Errorf("[NOT_FOUND] 未找到对应的主页固定项：%s", rawTarget)
			}
		} else if s.OnPinToHome == nil {
			return errors.New("主页固定处理器未就绪")
		}
	}
	return nil
}

func (s *Shell) applyNousAppAction(act, rawTarget, lowerTarget string, props map[string]any) error {
	var actionErr error
	switch act {
	case "navigate", "open":
		if strings.Contains(rawTarget, "://") {
			if err := s.HandleWorkspaceURI(rawTarget); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				actionErr = err
			}
			s.Invalidate()
			return actionErr
		}
		switch lowerTarget {
		case "home":
			s.OpenHomeTab()
		case "calendar", "schedule":
			s.OpenCalendarTab()
		case "vivarium", "animals", "cages":
			s.OpenWorkbench("pantry", "vivarium")
		case "pantry", "reagents":
			s.OpenPantryTab()
		case "gallery", "images":
			s.OpenGalleryTab()
		case "krt":
			if s.OnOpenKRTModal != nil {
				s.OnOpenKRTModal()
			}
		}
	case "open_uri", "uri":
		uri := rawTarget
		if uri == "" {
			uri = propString(props, "uri", "url")
		}
		if uri != "" {
			if err := s.HandleWorkspaceURI(uri); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				actionErr = err
			}
		}
	case "open_file":
		filePath := rawTarget
		if filePath == "" {
			filePath = propString(props, "path", "file", "rel_path", "file_path")
		}
		if filePath != "" {
			if strings.Contains(filePath, "://") {
				if err := s.HandleWorkspaceURI(filePath); err != nil {
					s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
					actionErr = err
				}
				s.Invalidate()
				return actionErr
			}
			s.dispatchOpenIntent(OpenExperimentIntent{
				FilePath: filePath,
				Title:    propString(props, "title"),
				StepID:   propString(props, "step_id", "step", "block_id"),
				Query:    propString(props, "query"),
				Mode:     parseOpenModeProp(propString(props, "mode")),
			})
		}
	case "focus":
		if strings.Contains(rawTarget, "://") {
			if err := s.HandleWorkspaceURI(rawTarget); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				actionErr = err
			}
			s.Invalidate()
			return actionErr
		}
		stepID := rawTarget
		if stepID == "" {
			stepID = propString(props, "step_id", "step", "block_id", "id")
		}
		filePath := propString(props, "path", "file", "rel_path", "file_path")
		if filePath != "" {
			s.dispatchOpenIntent(OpenExperimentIntent{
				FilePath: filePath,
				StepID:   stepID,
				Query:    propString(props, "query"),
				Mode:     parseOpenModeProp(propString(props, "mode")),
			})
		} else if stepID != "" && s.OnSelectOutlineStep != nil {
			s.OnSelectOutlineStep(stepID)
		}
	case "mode":
		if tab := s.ActiveTab(); tab != nil {
			modeTarget := lowerTarget
			if strings.HasPrefix(modeTarget, "ui://mode/") {
				modeTarget = strings.Trim(strings.TrimPrefix(modeTarget, "ui://mode/"), "/")
			}
			var nextMode ViewMode
			matched := true
			switch modeTarget {
			case "run", "lab":
				nextMode = ModeLab
			case "design", "edit":
				nextMode = ModeEdit
			case "review":
				nextMode = ModeReview
			case "source":
				nextMode = ModeSource
			default:
				matched = false
			}
			if matched {
				if tab.Kind == TabFile {
					s.SetActiveTabMode(nextMode)
				} else {
					tab.Mode = nextMode
					s.SyncNousContext()
				}
			}
		}
	case "prefill_new":
		switch {
		case strings.HasPrefix(lowerTarget, "pantry://") || lowerTarget == "pantry" || lowerTarget == "reagents":
			if s.OnPrefillNewReagent != nil {
				catNo := propString(props, "catalog_no", "catalog", "cat_no")
				if catNo == "" {
					from := propString(props, "from_reagent")
					if strings.HasPrefix(strings.ToLower(from), "reagent://") {
						catNo = strings.TrimSpace(from[len("reagent://"):])
					}
				}
				s.OnPrefillNewReagent(ExternalReagentPreview{
					Name:        propString(props, "name", "title"),
					Vendor:      propString(props, "vendor", "brand", "manufacturer"),
					CatalogNo:   catNo,
					RRID:        propString(props, "rrid"),
					StorageTemp: propString(props, "storage", "storage_temp"),
					ProductURL:  propString(props, "product_url", "source_url", "url"),
					Notes:       propString(props, "notes", "from_reagent"),
				})
			} else {
				s.OpenPantryTab()
			}
		case strings.HasPrefix(lowerTarget, "vivarium://") || lowerTarget == "vivarium":
			if s.OnCreateAnimalForDate != nil {
				s.OnCreateAnimalForDate(propString(props, "date"))
			} else {
				s.OpenWorkbench("pantry", "vivarium")
			}
		case strings.HasPrefix(lowerTarget, "calendar://") || lowerTarget == "calendar":
			if s.OnCreateForDate != nil {
				s.OnCreateForDate(propString(props, "date"))
			} else {
				s.OpenCalendarTab()
			}
		default:
			if strings.Contains(rawTarget, "://") {
				if err := s.HandleWorkspaceURI(rawTarget); err != nil {
					actionErr = err
				}
			} else if s.OnCreate != nil {
				s.OnCreate()
			}
		}
	case "undo":
		if s.OnUndo != nil {
			s.OnUndo()
		}
	case "redo":
		if s.OnRedo != nil {
			s.OnRedo()
		}
	case "sync_lan":
		if s.OnQuickLANSync == nil {
			return errors.New("局域网同步处理器未就绪")
		}
		s.OnQuickLANSync()
	case "pin":
		if rawTarget == "" {
			return errors.New("[INVALID_ARGS] ui.pin 缺少目标地址")
		}
		kind, target, subTarget := s.resolveNousPinTarget(rawTarget)
		if pinned, has := propBool(props, "pinned"); has && !pinned {
			if s.OnRemoveHomePin == nil {
				return errors.New("主页取消固定处理器未就绪")
			}
			pinID := s.findMatchingHomePinID(rawTarget, kind, target, subTarget)
			if pinID == "" {
				return fmt.Errorf("[NOT_FOUND] 未找到对应的主页固定项：%s", rawTarget)
			}
			s.OnRemoveHomePin(pinID)
		} else {
			if s.OnPinToHome == nil {
				return errors.New("主页固定处理器未就绪")
			}
			s.OnPinToHome(kind, target, subTarget, propString(props, "label", "title"))
		}
	case "export":
		fmtKey := normalizeNousExportFormat(rawTarget, lowerTarget, props)
		switch fmtKey {
		case "krt":
			if s.OnOpenKRTModal != nil {
				s.OnOpenKRTModal()
			} else if s.OnExportActiveDoc != nil {
				actionErr = s.OnExportActiveDoc("krt")
			} else {
				return errors.New("KRT 导出处理器未就绪")
			}
		case "md", "html", "pdf", "docx":
			if s.OnExportActiveDoc == nil {
				return fmt.Errorf("当前环境未注册 %s 导出处理器", fmtKey)
			}
			actionErr = s.OnExportActiveDoc(fmtKey)
		default:
			return fmt.Errorf("[INVALID_ARGS] 不支持的导出格式 %q（仅支持 krt / md / html / pdf / docx）", fmtKey)
		}
	}
	s.Invalidate()
	return actionErr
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
	s.nousStore.VaultRoot = strings.TrimSpace(s.VaultPathInput)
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
		evalMobile := runtime.GOOS == "android" || runtime.GOOS == "ios" || s.PeekMobileLayout()
		s.nousCtrl = nousadapter.NewLiveControllerWithOptions(
			s.nousDocProvider(),
			s.nousStore,
			postFn,
			nousadapter.LiveControllerOptions{
				ACIMode:        asternous.ACINLRouter,
				Advisor:        s.nousAdvisor,
				ReagentLookup:  s.nousReagentLookup(),
				EvalMobileMode: evalMobile,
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

func (s *Shell) onNousOpenCitation(item agent.CitationItem) {
	if s == nil {
		return
	}
	uri := strings.TrimSpace(item.URI)
	if uri == "" {
		uri = strings.TrimSpace(item.ID)
	}
	if uri == "" {
		return
	}
	if err := s.HandleWorkspaceURI(uri); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		s.Invalidate()
	}
}

func (s *Shell) onNousZoomSVG(svgSource string) {
	if s == nil || strings.TrimSpace(svgSource) == "" {
		return
	}
	if fn, ok := nousZoomSVGHandlers.get(s); ok && fn != nil {
		fn(svgSource)
		return
	}
	s.OpenNousZoomSVG(svgSource)
}

func (s *Shell) resolveLocalMediaPath(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		if u, err := url.Parse(trimmed); err == nil {
			p := u.Path
			if dec, dErr := url.PathUnescape(p); dErr == nil {
				p = dec
			}
			// On Windows file:///C:/... leaves a leading slash before drive letter.
			if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
				p = p[1:]
			}
			trimmed = filepath.FromSlash(p)
		}
	} else if strings.HasPrefix(strings.ToLower(trimmed), "vault://") {
		rel := strings.TrimPrefix(trimmed, "vault://")
		rel = strings.TrimLeft(rel, "/")
		if idx := strings.IndexAny(rel, "?#"); idx >= 0 {
			rel = rel[:idx]
		}
		if dec, dErr := url.PathUnescape(rel); dErr == nil {
			rel = dec
		}
		if vp := strings.TrimSpace(s.VaultPathInput); vp != "" {
			trimmed = filepath.Join(vp, filepath.FromSlash(filepath.Clean(rel)))
		} else {
			trimmed = filepath.FromSlash(filepath.Clean(rel))
		}
	} else if !filepath.IsAbs(trimmed) {
		if vp := strings.TrimSpace(s.VaultPathInput); vp != "" {
			trimmed = filepath.Join(vp, filepath.FromSlash(trimmed))
		}
	}
	return filepath.Clean(trimmed)
}

// OpenMediaArtifact opens a media artifact (.png/.jpg/.webp/.gif/.svg in native
// DarkroomLightbox, or .pdf/.html/.csv/.tsv via OS opener), NEVER in the .asterml editor.
func (s *Shell) OpenMediaArtifact(rawPath string) error {
	if s == nil {
		return nil
	}
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return fmt.Errorf("媒体文件路径为空")
	}
	if fn, ok := nousOpenMediaArtifactHandlers.get(s); ok && fn != nil {
		return fn(p)
	}
	absPath := s.resolveLocalMediaPath(p)
	_, isImg, isMedia := IsMediaArtifactPath(absPath)
	if isImg {
		return s.OpenNousMediaLightbox(absPath)
	}
	if isMedia {
		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("未找到媒体文件：%s", filepath.Base(absPath))
		}
		return mygo.Shell.OpenPath(absPath)
	}
	return s.HandleWorkspaceURI(p)
}

func (s *Shell) onNousOpenMediaArtifact(rawPath string) {
	if s == nil || strings.TrimSpace(rawPath) == "" {
		return
	}
	if err := s.OpenMediaArtifact(rawPath); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		s.Invalidate()
	}
}

func (s *Shell) nousActionHost() host.WorkspaceActionHost {
	if s == nil {
		return nil
	}
	if s.nousCtrl != nil && s.nousCtrl.Host != nil && s.nousCtrl.Host.Workspace != nil {
		if ah, ok := s.nousCtrl.Host.Workspace.(host.WorkspaceActionHost); ok {
			return ah
		}
	}
	h := nousadapter.NewHost(s.nousDocProvider())
	if h != nil && h.Workspace != nil {
		if ah, ok := h.Workspace.(host.WorkspaceActionHost); ok {
			return ah
		}
	}
	return nil
}

// onNousAct executes TierAuto interactive chat card actions (ui.open,
// ui.select, ui.prefill_new, timer.start, etc.) directly in-process via
// WorkspaceBus (zero LLM round-trip) and emits a calm top-right toast.
func (s *Shell) onNousAct(action, targetURI string, params map[string]any) {
	if s == nil {
		return
	}
	act := strings.ToLower(strings.TrimSpace(action))
	target := strings.TrimSpace(targetURI)
	if act == "" {
		if target != "" {
			if err := s.HandleWorkspaceURI(target); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			}
			s.Invalidate()
		}
		return
	}

	ah := s.nousActionHost()
	if ah == nil {
		if target != "" {
			if err := s.HandleWorkspaceURI(target); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
			}
			s.Invalidate()
		}
		return
	}

	ctx := context.Background()
	prep, err := ah.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: act,
		Target: target,
		Params: params,
	})
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "执行失败：" + err.Error()})
		s.Invalidate()
		return
	}
	if prep == nil || prep.RequireApproval || !prep.AutoApprove {
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "该操作涉及数据变更，请在对话中确认后执行"})
		s.Invalidate()
		return
	}

	res, err := ah.CommitWorkspaceAction(ctx, prep)
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "执行失败：" + err.Error()})
		s.Invalidate()
		return
	}

	switch act {
	case "ui.select":
		lowerTgt := strings.ToLower(target)
		switch {
		case strings.HasPrefix(lowerTgt, "vivarium://"):
			s.OpenWorkbench("pantry", "vivarium")
		case strings.HasPrefix(lowerTgt, "pantry://"):
			s.OpenPantryTab()
		case strings.HasPrefix(lowerTgt, "gallery://"):
			s.OpenGalleryTab()
		}
		n := 0
		if res != nil {
			n = len(res.AffectedIDs)
		}
		if n > 0 {
			s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已高亮选中 %d 项", n)})
		} else {
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已更新当前选中状态"})
		}
	case "timer.start":
		s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已启动实验台计时器"})
	case "timer.pause":
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已暂停实验台计时器"})
	case "timer.resume":
		s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已继续实验台计时器"})
	case "timer.reset":
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已重置实验台计时器"})
	case "ui.prefill_new":
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已打开预填表单，核对后保存"})
	case "ui.open":
		// Navigation itself is immediate visual feedback; no noisy toast needed.
	default:
		if res != nil && strings.TrimSpace(res.Summary) != "" {
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: res.Summary})
		}
	}
	s.Invalidate()
}

func (s *Shell) nousChatCallbacks(ctrl *nousadapter.LiveController) nousui.ChatCallbacks {
	return nousui.ChatCallbacks{
		OnSend: func(prompt string) {
			ctrl.Send(prompt)
			s.clearNousPendingSelection()
		},
		OnSteer:             ctrl.Steer,
		OnStop:              ctrl.Cancel,
		OnApprove:           ctrl.Approve,
		OnOpenCitation:      s.onNousOpenCitation,
		OnOpenMediaArtifact: s.onNousOpenMediaArtifact,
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
		OnInsertAsterMLChecked: func(aml string) bool {
			if err := ctrl.InsertAsterML(aml); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
				return false
			}
			return true
		},
		OnZoomSVG: s.onNousZoomSVG,
		OnAct:     s.onNousAct,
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
		OnOpenCitation:      s.onNousOpenCitation,
		OnOpenMediaArtifact: s.onNousOpenMediaArtifact,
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
		OnInsertAsterMLChecked: func(aml string) bool {
			if err := s.ensureNous().InsertAsterML(aml); err != nil {
				s.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
				return false
			}
			return true
		},
		OnZoomSVG: s.onNousZoomSVG,
		OnAct:     s.onNousAct,
		StaticOrb: s.nousStaticOrb,
	}
}

func (s *Shell) renderNousMediaLightbox() {
	st, ok := nousMediaLightboxStates.get(s)
	if !ok || st == nil || !st.open || strings.TrimSpace(st.filePath) == "" {
		return
	}
	c := ui.Current()
	if c == nil {
		return
	}
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })
	filePath := st.filePath
	kit.DarkroomLightbox(tok, &st.open, &st.lightbox, kit.DarkroomLightboxProps{
		Key:         "nous-chat-media-lightbox",
		Title:       firstNonEmptyStr(st.title, filepath.Base(filePath), "实验图表预览"),
		FormatBadge: firstNonEmptyStr(st.formatBadge, "IMG"),
		Actions: []kit.DarkroomLightboxAction{
			{
				Label: "系统打开",
				Icon:  lucide.ExternalLink(),
				OnClick: func() {
					if err := mygo.Shell.OpenPath(filePath); err != nil {
						s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "无法使用系统应用打开：" + err.Error()})
						s.Invalidate()
					}
				},
			},
		},
		RenderImage: func(zoom float32) {
			if zoom <= 0 {
				zoom = 1.0
			}
			sz := c.Size().Peek()
			baseW := float32(640)
			baseH := float32(420)
			if sz.Width > 0 {
				baseW = min(float32(900), max(float32(320), sz.Width*0.76))
			}
			if sz.Height > 0 {
				baseH = min(float32(580), max(float32(240), sz.Height*0.66))
			}
			if st.isSVG {
				parsed, err := ui.ParseSVG([]byte(st.svgSource))
				if err != nil {
					ui.Row().Style(
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.DarkroomSurface),
						style.BorderWidth(1),
						style.BorderColor(tok.Danger),
					).Children(func() {
						ui.Text("矢量图预览失败：" + err.Error()).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.DangerText),
						)
					})
					return
				}
				ui.Row().Style(
					style.Justify(style.Center),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing16)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.DarkroomSurface),
					style.BorderWidth(1),
					style.BorderColor(tok.DarkroomBorder),
					style.Overflow(style.Clip),
				).Children(func() {
					ui.Image(parsed).Fit(ui.Contain).Style(
						style.Width(baseW * zoom),
						style.Height(baseH * zoom),
					)
				})
				return
			}
			if st.loadErr != "" || st.img == nil {
				msg := st.loadErr
				if msg == "" {
					msg = "图片解码失败"
				}
				ui.Row().Style(
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.DarkroomSurface),
					style.BorderWidth(1),
					style.BorderColor(tok.Danger),
				).Children(func() {
					ui.Text("图像预览失败：" + msg).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.DangerText),
					)
				})
				return
			}
			img := st.img
			ui.Row().Style(
				style.Justify(style.Center),
				style.Align(style.Center),
				style.Padding(float32(tok.Spacing12)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.DarkroomSurface),
				style.BorderWidth(1),
				style.BorderColor(tok.DarkroomBorder),
				style.Overflow(style.Clip),
			).Children(func() {
				ui.Image(func() ui.ImageSource { return img }).Fit(ui.Contain).Style(
					style.Width(baseW * zoom),
					style.Height(baseH * zoom),
				)
			})
		},
		OnClose: func() {
			s.CloseNousMediaLightbox()
		},
	})
}

func (s *Shell) renderNousZoomSVGLightbox() {
	st, ok := nousZoomSVGStates.get(s)
	if !ok || st == nil || !st.open || strings.TrimSpace(st.source) == "" {
		return
	}
	c := ui.Current()
	if c == nil {
		return
	}
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })
	src := st.source
	kit.DarkroomLightbox(tok, &st.open, &st.lightbox, kit.DarkroomLightboxProps{
		Key:         "nous-chat-svg-lightbox",
		Title:       "科研示意图",
		FormatBadge: "SVG",
		RenderImage: func(zoom float32) {
			if zoom <= 0 {
				zoom = 1.0
			}
			parsed, err := ui.ParseSVG([]byte(src))
			if err != nil {
				ui.Row().Style(
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.DarkroomSurface),
					style.BorderWidth(1),
					style.BorderColor(tok.Danger),
				).Children(func() {
					ui.Text("SVG 预览失败：" + err.Error()).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.DangerText),
					)
				})
				return
			}
			sz := c.Size().Peek()
			baseW := float32(640)
			baseH := float32(400)
			if sz.Width > 0 {
				baseW = min(float32(840), max(float32(320), sz.Width*0.72))
			}
			if sz.Height > 0 {
				baseH = min(float32(540), max(float32(240), sz.Height*0.62))
			}
			ui.Row().Style(
				style.Justify(style.Center),
				style.Align(style.Center),
				style.Padding(float32(tok.Spacing16)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.DarkroomSurface),
				style.BorderWidth(1),
				style.BorderColor(tok.DarkroomBorder),
				style.Overflow(style.Clip),
			).Children(func() {
				ui.Image(parsed).Fit(ui.Contain).Style(
					style.Width(baseW * zoom),
					style.Height(baseH * zoom),
				)
			})
		},
		OnClose: func() {
			s.CloseNousZoomSVG()
		},
	})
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
	s.renderNousZoomSVGLightbox()
	s.renderNousMediaLightbox()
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
