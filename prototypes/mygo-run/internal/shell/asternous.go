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

	"github.com/LLLin000/AsterCore/vizui/chatfence"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/source"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/agent"
	"github.com/LLLin000/AsterUI/components"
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
// ReagentLookupService into the live AsterNous controller and all managed sessions.
func (s *Shell) SyncNousReagentLookup(svc *source.ReagentLookupService) {
	if s == nil {
		return
	}
	if s.nousCtrl != nil {
		s.nousCtrl.SetReagentLookup(svc)
	}
	if s.nousMgr != nil {
		for _, ms := range s.nousMgr.AllSessions() {
			if ms != nil && ms.Controller != nil {
				ms.Controller.SetReagentLookup(svc)
			}
		}
	}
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

// SyncNousContext immediately pushes the active tab's file path, ModeLab state,
// and KV-cache-safe ActivePageContext (page kind, title, live selections, focus
// step) to all managed AsterNous sessions so tab switches, selection changes,
// and Design↔Run toggles stay live on desktop and mobile.
func (s *Shell) SyncNousContext() {
	if s == nil {
		return
	}
	vp := strings.TrimSpace(s.VaultPathInput)
	if s.nousStore != nil {
		s.nousStore.VaultRoot = vp
	}
	pageCtx := s.BuildActivePageContext()
	if s.nousCtrl != nil {
		liveCtx := s.nousCtrl.SyncContext()
		if s.nousMgr != nil {
			s.nousMgr.UpdateContext(liveCtx)
			s.nousMgr.SetActivePageContext(pageCtx)
			ml := pageCtx.ModeLab
			for _, ms := range s.nousMgr.AllSessions() {
				if ms != nil && ms.Store != nil {
					ms.Store.VaultRoot = vp
					if ms.Store.ModeLab != nil && ms.Store.ModeLab.Peek() != ml {
						ms.Store.ModeLab.Set(ml)
					}
				}
			}
			return
		}
		s.nousCtrl.SetActivePageContext(pageCtx)
		return
	}
	if s.nousMgr != nil {
		s.nousMgr.SetActivePageContext(pageCtx)
		return
	}
	if s.nousStore != nil {
		s.nousStore.SetActivePageContext(pageCtx)
	}
}

// IsInAppPreviewDocPath reports whether raw refers to a non-note table/document
// (.csv, .tsv, .pdf) that AsterLab opens inside its built-in read-only preview tab
// when located inside the active Vault.
func IsInAppPreviewDocPath(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	switch strings.ToLower(filepath.Ext(trimmed)) {
	case ".csv", ".tsv", ".pdf":
		return true
	default:
		return false
	}
}

// IsMediaArtifactPath classifies a path/URI by file extension into raster/SVG
// image media vs external HTML media (never opened in the note editor).
// Vault-relative .csv/.tsv/.pdf files are intentionally NOT marked as external
// media here so they open inside AsterLab's built-in read-only preview tab.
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
	case ".html", ".htm":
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
// inside AsterLab's native DarkroomLightbox overlay without ever opening it in the .md editor.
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
	s.invalidateNousRefCache()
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
		s.SyncNousContext()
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
// pre-populates the composer draft idempotently, updates the unified Context Pill,
// and optionally opens the docked AsterNous drawer tab.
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
	s.SyncNousContext()
	if openDrawer {
		s.RightOpen = true
		s.RightTab = 3
		s.ensureNousDockedSettings().Set(false)
		s.ensureNousOpen().Set(false)
		s.markActiveNousSessionRead()
		store.FocusComposer()
		s.Invalidate()
	}
}

// SendFileToNous attaches a canonical vault:// reference chip (`@[label](vault://<relPath>)`
// backed by DraftRefTokens) into the AsterNous composer draft idempotently, focuses the
// composer immediately, and opens the docked AsterNous drawer (or mobile sheet) so the
// user can analyze any note, CSV/TSV dataset, image, or PDF without repeating the filename.
func (s *Shell) SendFileToNous(relPath string) {
	if s == nil {
		return
	}
	norm := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "./")
	norm = strings.TrimLeft(norm, "/")
	if norm == "" {
		return
	}
	label := filepath.Base(norm)
	uri := "vault://" + norm
	cand := nousui.ReferenceCandidate{
		Kind:     "vault",
		Label:    label,
		Subtitle: norm,
		URI:      uri,
	}
	store := s.ensureNousStore()
	alreadyAttached := false
	if store.DraftRefTokens != nil {
		for _, ref := range store.DraftRefTokens.Peek() {
			if ref.URI == uri {
				alreadyAttached = true
				break
			}
		}
	}
	if !alreadyAttached {
		wasEmpty := strings.TrimSpace(store.Input.Peek()) == ""
		store.StageDraftRef(cand)
		if wasEmpty {
			store.SetComposerDraft("请帮我分析这份文件：")
		}
		if store.ActiveSessionID != nil {
			store.SaveSessionDraft(store.ActiveSessionID.Peek(), store.Input.Peek())
		}
	}
	s.SyncNousContext()
	if s.PeekMobileLayout() {
		s.MobileNousSheetOpen = true
		store.RequestScrollToBottom()
	} else {
		s.RightOpen = true
		s.RightTab = 3
	}
	s.ensureNousDockedSettings().Set(false)
	s.ensureNousOpen().Set(false)
	s.markActiveNousSessionRead()
	store.FocusComposer()
	s.Invalidate()
}

// ErrNousInsertReadOnlyTarget is returned when an AsterNous note insertion
// targets a read-only non-Markdown file (e.g. .csv/.tsv/.pdf/.png) or non-note view.
var ErrNousInsertReadOnlyTarget = errors.New("当前页为只读文件，请先切换到实验笔记再插入")

// activeEditableNoteRelPath returns the vault-relative path of the active
// editable Markdown (.md) note, or "" if the active tab is a read-only preview
// (.csv/.tsv/.pdf/.png), Gallery, Pantry, Calendar, Home, KRT, or Settings.
func (s *Shell) activeEditableNoteRelPath() string {
	if s == nil {
		return ""
	}
	tab := s.ActiveTab()
	if tab == nil {
		rel := strings.TrimSpace(s.CurrentDocRelPath)
		if rel != "" && vault.IsNoteFileName(rel) {
			return rel
		}
		return ""
	}
	switch tab.Kind {
	case TabFile:
		rel := strings.TrimSpace(tab.FilePath)
		if rel != "" && vault.IsNoteFileName(rel) {
			return rel
		}
		return ""
	case TabChat:
		ctx := s.lastScientificPageCtx
		kind := strings.ToLower(strings.TrimSpace(ctx.PageKind))
		if (kind == "editor" || kind == "run" || kind == "doc") && strings.TrimSpace(ctx.DocPath) != "" {
			p := strings.TrimSpace(ctx.DocPath)
			if vault.IsNoteFileName(p) {
				return p
			}
		}
		return ""
	default:
		return ""
	}
}

func (s *Shell) validateActiveNoteForInsert() error {
	rel := s.activeEditableNoteRelPath()
	if rel == "" {
		return ErrNousInsertReadOnlyTarget
	}
	return s.validateTargetMarkdownNote(rel)
}

// CloseNous flushes unsent composer drafts and cleanly closes all managed
// AsterNous session controllers (used on app shutdown and vault switch).
func (s *Shell) CloseNous() {
	if s == nil {
		return
	}
	if s.nousMgr != nil {
		for _, ms := range s.nousMgr.AllSessions() {
			if ms != nil && ms.Store != nil && ms.Store.Input != nil {
				ms.Store.SaveSessionDraft(ms.ID, ms.Store.Input.Peek())
			}
		}
		_ = s.nousMgr.CloseAll()
		s.nousMgr = nil
	} else if s.nousStore != nil && s.nousStore.Input != nil {
		sid := ""
		if s.nousStore.ActiveSessionID != nil {
			sid = s.nousStore.ActiveSessionID.Peek()
		}
		s.nousStore.SaveSessionDraft(sid, s.nousStore.Input.Peek())
	}
	if s.nousCtrl != nil {
		_ = s.nousCtrl.Close()
		s.nousCtrl = nil
	}
	s.nousStore = nil
	s.invalidateNousRefCache()
}

// resetNousForVault closes and drops the cached AsterNous manager/controller/store
// and any pending selection when switching Vaults so AI never points at the old Vault.
func (s *Shell) resetNousForVault() {
	if s == nil {
		return
	}
	s.CloseNous()
	s.lastScientificPageCtx = asternous.ActivePageContext{}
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
	var insertHook func(string) error
	if s.OnNousInsertAsterML != nil {
		rawInsert := s.OnNousInsertAsterML
		insertHook = func(aml string) error {
			if err := s.validateActiveNoteForInsert(); err != nil {
				return err
			}
			return rawInsert(aml)
		}
	}
	return nousadapter.DocProvider{
		Path: func() string {
			rel := s.activeEditableNoteRelPath()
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
		IsTemplate: s.isTemplateRelPath,
		IsSealed:   s.IsDocumentSealed,
		FlushDraft: s.flushActiveNousDraftCheckpoint,
		OnCommitted: func(newSource string) {
			if s.OnNousCommitted != nil {
				s.OnNousCommitted(newSource)
			}
			s.Invalidate()
		},
		OnInsertAsterML: insertHook,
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
			s.invalidateNousRefCache()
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
		OnPluginReadURI: func(ctx context.Context, rawURI string) (string, bool, error) {
			if s.PluginRegistry == nil {
				return "", false, nil
			}
			return s.PluginRegistry.SafeReadResource(ctx, rawURI)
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
				if vault.IsNoteFileName(rel) {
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
	if vault.IsNoteFileName(cleanRel) {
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

func (s *Shell) postNousUI(fn func()) {
	if fn == nil {
		return
	}
	if c := currentUIContext(); c != nil {
		c.Post(fn)
		return
	}
	if s.hostCtx != nil {
		s.hostCtx.Post(fn)
		return
	}
	fn()
}

// ensureNousStoreRef creates the lightweight Signal-backed ChatStore without
// spinning up LiveController, and wires root-level overlay mounting flags,
// drawer header hiding, and vault-scoped draft persistence.
func (s *Shell) ensureNousStoreRef() *nousui.ChatStore {
	created := false
	if s.nousStore == nil {
		s.nousStore = nousui.NewChatStore()
		created = true
	}
	s.nousStore.RootOverlayMounted = true
	s.nousStore.HideSessionHeader = true
	s.nousStore.OnRequestCloseHostSettings = s.CloseSettings
	s.nousStore.OnOpenSettings = s.openNousSettings
	s.nousStore.OnSettingsMutated = s.nousSaveSettingsForStore(s.nousStore)
	s.nousStore.VaultRoot = strings.TrimSpace(s.VaultPathInput)
	draftPath := s.nousDraftStoragePath()
	s.nousStore.DraftStoragePath = draftPath
	if created && draftPath != "" && s.nousStore.Input != nil && s.nousStore.Input.Peek() == "" {
		if saved := s.nousStore.LoadSessionDraft("default"); saved != "" {
			s.nousStore.SetComposerDraft(saved)
		}
	}
	return s.nousStore
}

// ActiveNousStore returns the active managed session's ChatStore (or the
// default store for single-session callers).
func (s *Shell) ActiveNousStore() *nousui.ChatStore {
	if s == nil {
		return nil
	}
	if s.nousMgr != nil {
		if st := s.nousMgr.ActiveStore(); st != nil {
			return st
		}
	}
	return s.nousStore
}

// ActiveNousController returns the active managed session's *nousui.LiveController.
func (s *Shell) ActiveNousController() *nousui.LiveController {
	if s == nil {
		return nil
	}
	if s.nousMgr != nil {
		if c := s.nousMgr.ActiveController(); c != nil {
			return c
		}
	}
	if s.nousCtrl != nil {
		return s.nousCtrl.Inner()
	}
	return nil
}

// NousSessionManager returns the initialized multi-session SessionManager on Shell.
func (s *Shell) NousSessionManager() *nousui.SessionManager {
	return s.ensureNousMgr()
}

func (s *Shell) markActiveNousSessionRead() {
	if s == nil || s.nousMgr == nil {
		return
	}
	sid := strings.TrimSpace(s.nousMgr.ActiveID.Peek())
	if sid != "" {
		s.nousMgr.MarkSessionRead(sid)
	}
}

func (s *Shell) ensureNousStore() *nousui.ChatStore {
	s.ensureNous()
	if st := s.ActiveNousStore(); st != nil {
		return st
	}
	return s.nousStore
}

func (s *Shell) ensureNousMgr() *nousui.SessionManager {
	if s == nil {
		return nil
	}
	s.ensureNous()
	return s.nousMgr
}

// EnsureNousInitialized pre-initializes AsterNous controller and SessionManager
// outside a UI render pass so opening the AI drawer triggers zero OwnedWrites.
func (s *Shell) EnsureNousInitialized() {
	if s == nil {
		return
	}
	s.ensureNous()
}

// ensureNous lazily creates the AsterNous store/controller pair and binds it
// into s.nousMgr (nousui.SessionManager) so multi-session drawer tabs and
// full-width TabChat views share the exact same live ManagedSession instances.
func (s *Shell) ensureNous() *nousadapter.LiveController {
	s.ensureNousStoreRef()
	if s.nousCtrl == nil {
		postFn := s.postNousUI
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
		s.nousStore.Hooks.OnQueryReferences = s.queryNousReferences
		s.nousStore.Hooks.OnOpenMediaArtifact = s.onNousOpenMediaArtifact
		store := s.nousStore
		s.postNousUI(func() {
			hydrateNousSecrets(store)
		})
	}
	if s.nousMgr == nil && s.nousCtrl != nil {
		initMgr := func() {
			if s.nousMgr != nil || s.nousCtrl == nil {
				return
			}
			cfg := s.nousCtrl.ControllerConfig()
			cfg.SessionID = "default"
			cfg.ActivePageContext = s.BuildActivePageContext()
			mgr := nousui.NewSessionManager(cfg)
			oldDefault := mgr.GetSession("default")
			mgr.AttachExistingSession("default", s.nousStore, s.nousCtrl.Inner())
			if oldDefault != nil && oldDefault.Controller != nil && oldDefault.Controller != s.nousCtrl.Inner() {
				_ = oldDefault.Controller.Close()
			}
			s.nousMgr = mgr
			pageCtx := cfg.ActivePageContext
			s.postNousUI(func() {
				mgr.SetActivePageContext(pageCtx)
				genSig := s.ensureNousStoreGenSig()
				genSig.Set(genSig.Peek() + 1)
			})
		}
		if kit.SafeCurrentContext() != nil {
			// Run NewSessionManager inside ui.Watch's apply callback (outside the owned
			// render scope) so any initial signal writes inside SessionManager do not emit
			// OwnedWrites diagnostics during lazy drawer initialization.
			initSig := ui.NewSignal(false)
			ui.Watch(initSig.Get, func(_, _ bool) {
				initMgr()
			})
		} else {
			initMgr()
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

// openNousSettings opens AsterLab's docked or floating AsterNous settings view
// (wired to nousui.ChatStore.OnOpenSettings so `/settings` works in Drawer, TabChat, and floating panel).
func (s *Shell) openNousSettings() {
	if s == nil {
		return
	}
	if s.nousOpen != nil && s.nousOpen.Peek() {
		if st := s.ActiveNousStore(); st != nil && st.ActiveTab != nil {
			st.ActiveTab.Set(1)
		}
		s.Invalidate()
		return
	}
	s.ensureNousDockedSettings().Set(true)
	if tab := s.ActiveTab(); tab == nil || tab.Kind != TabChat {
		s.RightOpen = true
		s.RightTab = 3
	}
	s.Invalidate()
}

// saveNousSettings persists write-only secrets via cross-platform mygo.Secrets
// (deleting them when cleared), applies updated model/provider/key settings to
// all managed AsterNous sessions immediately, and reports status via toast.
func (s *Shell) saveNousSettings(st nousui.SettingsState) {
	s.saveNousSettingsForStore(nil, st)
}

func (s *Shell) saveNousSettingsForStore(targetStore *nousui.ChatStore, st nousui.SettingsState) {
	if s == nil {
		return
	}
	ctrl := s.ensureNous()
	store := targetStore
	if store == nil {
		store = s.ensureNousStore()
	}
	if store == nil {
		return
	}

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

	applyKeys := func(dst *nousui.ChatStore) {
		if dst == nil {
			return
		}
		if apiKey != "" {
			dst.SetAPIKey(apiKey)
		} else {
			dst.ClearAPIKey()
		}
		if exaKey != "" {
			dst.SetExaKey(exaKey)
		} else {
			dst.ClearExaKey()
		}
	}
	applyKeys(s.nousStore)
	if s.nousMgr != nil {
		for _, ms := range s.nousMgr.AllSessions() {
			if ms == nil || ms.Store == nil {
				continue
			}
			applyKeys(ms.Store)
		}
	}

	err := ctrl.SaveSettings(st)
	if s.nousMgr != nil {
		s.nousMgr.ApplySettingsAll(context.Background(), st)
	}
	s.notifySettingsChanged()
	s.Invalidate()
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
		return
	}
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "AsterNous 助手配置已保存"})
}

func (s *Shell) nousSaveSettingsForStore(targetStore *nousui.ChatStore) func(nousui.SettingsState) {
	return func(st nousui.SettingsState) {
		s.saveNousSettingsForStore(targetStore, st)
	}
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

// OpenMediaArtifact opens image artifacts (.png/.jpg/.webp/.gif/.svg) in native
// DarkroomLightbox, vault-relative .csv/.tsv/.pdf files in AsterLab's built-in
// read-only preview tab, and external/non-previewable files via the OS opener.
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
	if IsInAppPreviewDocPath(absPath) {
		if vp := strings.TrimSpace(s.VaultPathInput); vp != "" {
			if rel, err := filepath.Rel(vp, absPath); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
				if _, err := os.Stat(absPath); err != nil {
					return fmt.Errorf("未找到文件：%s", filepath.Base(absPath))
				}
				relSlash := filepath.ToSlash(rel)
				s.OpenFileInPane(s.ActivePaneID, relSlash, filepath.Base(relSlash), s.DefaultFileOpenMode(), false)
				s.Invalidate()
				return nil
			}
		}
		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("未找到文件：%s", filepath.Base(absPath))
		}
		return mygo.Shell.OpenPath(absPath)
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

func (s *Shell) sendOnManagedSession(ms *nousui.ManagedSession, prompt string) {
	if s == nil {
		return
	}
	s.SyncNousContext()
	if ms != nil && ms.Controller != nil {
		ms.Controller.Send(prompt, nil)
	} else if ctrl := s.ensureNous(); ctrl != nil {
		ctrl.Send(prompt)
	}
	s.clearNousPendingSelection()
}

func (s *Shell) nousChatCallbacksForSession(ms *nousui.ManagedSession, allowExpand bool) nousui.ChatCallbacks {
	resolveSession := func() *nousui.ManagedSession {
		if ms != nil {
			return ms
		}
		if mgr := s.ensureNousMgr(); mgr != nil {
			return mgr.ActiveSession()
		}
		return nil
	}
	var scrollOffset *ui.Signal[float32]
	if target := resolveSession(); target != nil {
		scrollOffset = target.ScrollOffset
	}
	cb := nousui.ChatCallbacks{
		OnSend: func(prompt string) {
			s.sendOnManagedSession(resolveSession(), prompt)
		},
		OnSteer: func(prompt string) {
			if target := resolveSession(); target != nil && target.Controller != nil {
				target.Controller.Steer(prompt)
				return
			}
			s.ensureNous().Steer(prompt)
		},
		OnStop: func() {
			if target := resolveSession(); target != nil && target.Controller != nil {
				target.Controller.Cancel()
				return
			}
			if s.nousCtrl != nil {
				s.nousCtrl.Cancel()
			}
		},
		OnApprove: func(id string, ok bool) {
			s.SyncNousContext()
			if target := resolveSession(); target != nil && target.Controller != nil {
				target.Controller.RespondApproval(id, ok)
				return
			}
			if s.nousCtrl != nil {
				s.nousCtrl.Approve(id, ok)
			}
		},
		OnOpenCitation:      s.onNousOpenCitation,
		OnOpenMediaArtifact: s.onNousOpenMediaArtifact,
		OnAttach: func() {
			var targetStore *nousui.ChatStore
			if target := resolveSession(); target != nil {
				targetStore = target.Store
			}
			s.onNousAttachForStore(targetStore)
		},
		OnSelectModel: func(modelID string) {
			targetStore := s.ensureNousStore()
			if target := resolveSession(); target != nil && target.Store != nil {
				targetStore = target.Store
			}
			st := nousui.ApplyModelPreset(targetStore.Settings.Peek(), modelID)
			s.saveNousSettingsForStore(targetStore, st)
		},
		OnNewSession: func() {
			if mgr := s.ensureNousMgr(); mgr != nil {
				mgr.NewSessionTab()
				return
			}
			s.ensureNous().NewSession()
		},
		OnSwitchSession: func(id string) {
			if mgr := s.ensureNousMgr(); mgr != nil {
				mgr.OpenOrActivateSession(id)
				return
			}
			_ = s.ensureNous().SwitchSession(id)
		},
		OnQueryReferences: s.queryNousReferences,
		OnExportMarkdown:  s.onNousExportMarkdown,
		OnOpenSettings:    s.openNousSettings,
		OnInsertAsterML: func(aml string) {
			if err := s.validateActiveNoteForInsert(); err != nil {
				if errors.Is(err, ErrNousInsertReadOnlyTarget) && s.openNousTargetNoteSelector(s.activeAssetRelPath(), aml) {
					return
				}
				s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: err.Error()})
				return
			}
			if err := s.ensureNous().InsertAsterML(aml); err != nil {
				if errors.Is(err, ErrNousInsertReadOnlyTarget) || errors.Is(err, nousadapter.ErrReadOnlyNonNoteTarget) {
					if s.openNousTargetNoteSelector(s.activeAssetRelPath(), aml) {
						return
					}
				}
				tone := kit.ToastDanger
				if errors.Is(err, ErrInsertPendingApproval) || errors.Is(err, ErrNousInsertReadOnlyTarget) || errors.Is(err, nousadapter.ErrReadOnlyNonNoteTarget) || errors.Is(err, nousadapter.ErrReadOnlyTemplateTarget) || errors.Is(err, nousadapter.ErrSealedDocumentTarget) {
					tone = kit.ToastInfo
				}
				s.PushToast(kit.Toast{Tone: tone, Message: err.Error()})
			}
		},
		OnInsertAsterMLChecked: func(aml string) bool {
			if err := s.validateActiveNoteForInsert(); err != nil {
				if errors.Is(err, ErrNousInsertReadOnlyTarget) && s.openNousTargetNoteSelector(s.activeAssetRelPath(), aml) {
					return false
				}
				s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: err.Error()})
				return false
			}
			if err := s.ensureNous().InsertAsterML(aml); err != nil {
				if errors.Is(err, ErrNousInsertReadOnlyTarget) || errors.Is(err, nousadapter.ErrReadOnlyNonNoteTarget) {
					if s.openNousTargetNoteSelector(s.activeAssetRelPath(), aml) {
						return false
					}
				}
				tone := kit.ToastDanger
				if errors.Is(err, ErrInsertPendingApproval) || errors.Is(err, ErrNousInsertReadOnlyTarget) || errors.Is(err, nousadapter.ErrReadOnlyNonNoteTarget) || errors.Is(err, nousadapter.ErrReadOnlyTemplateTarget) || errors.Is(err, nousadapter.ErrSealedDocumentTarget) {
					tone = kit.ToastInfo
				}
				s.PushToast(kit.Toast{Tone: tone, Message: err.Error()})
				return false
			}
			return true
		},
		OnZoomSVG:    s.onNousZoomSVG,
		OnAct:        s.onNousAct,
		ScrollOffset: scrollOffset,
		StaticOrb:    s.nousStaticOrb,
	}
	if allowExpand {
		cb.OnExpandSessionTab = s.expandNousSessionToTab
	}
	return cb
}

// expandNousSessionToTab opens or focuses full-width TabChat for sessionID and
// automatically collapses the right AsterNous companion drawer (plus any floating
// AsterNous popover) so two identical AsterNous chats never render side-by-side.
func (s *Shell) expandNousSessionToTab(sessionID string) {
	if s == nil {
		return
	}
	s.OpenChatTab(sessionID)
	s.RightOpen = false
	if s.nousOpen != nil && s.nousOpen.Peek() {
		s.nousOpen.Set(false)
	}
	s.Invalidate()
}

func (s *Shell) nousChatCallbacks(_ *nousadapter.LiveController) nousui.ChatCallbacks {
	return s.nousChatCallbacksForSession(nil, !s.PeekMobileLayout())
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
	mgr := s.ensureNousMgr()
	inSettings := s.ensureNousDockedSettings()
	c := ui.Current()
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })
	allowExpand := !s.PeekMobileLayout()

	ui.Column().Style(
		style.Width(style.Fill),
		style.Grow(1),
		style.MinHeight(0),
	).Children(func() {
		ui.Show(inSettings, func() {
			store := s.ensureNousStore()
			nousui.RenderSettings(store, true, s.nousSaveSettingsForStore(store))
		}, func() {
			if mgr != nil {
				nousui.RenderSessionTabBar(tok.Tokens, mgr, s.nousChatCallbacksForSession(nil, allowExpand))
				ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.DynamicOn(func() string {
						return mgr.ActiveID.Get()
					}, func(activeID string) {
						ms := mgr.GetSession(activeID)
						if ms == nil {
							ms = mgr.ActiveSession()
						}
						var store *nousui.ChatStore
						if ms != nil && ms.Store != nil {
							store = ms.Store
							store.HideSessionHeader = true
							store.OnOpenSettings = s.openNousSettings
							store.OnSettingsMutated = s.nousSaveSettingsForStore(store)
							store.ScrollOffset = ms.ScrollOffset
						} else {
							store = s.ensureNousStore()
							if store != nil {
								store.OnOpenSettings = s.openNousSettings
								store.OnSettingsMutated = s.nousSaveSettingsForStore(store)
							}
						}
						nousui.RenderChat(store, s.nousChatCallbacksForSession(ms, allowExpand))
					})
				})
				return
			}
			store := s.ensureNousStore()
			if store != nil {
				store.OnOpenSettings = s.openNousSettings
				store.OnSettingsMutated = s.nousSaveSettingsForStore(store)
			}
			nousui.RenderChat(store, s.nousChatCallbacksForSession(nil, allowExpand))
		})
	})
}

func (s *Shell) renderDockedAsterNous() {
	inSettings := s.ensureNousDockedSettings()
	c := ui.Current()
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })
	isMobileSheet := s.PeekMobileLayout() || s.MobileNousSheetOpen
	if isMobileSheet {
		if store := s.ActiveNousStore(); store != nil {
			ss := store.ChatScrollState()
			curY := ui.Untrack(ss.Y)
			maxY := ui.Untrack(ss.MaxY)
			if curY <= 0 || (maxY > 0 && curY >= maxY-32) {
				store.RequestScrollToBottom()
			}
		}
	}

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
			ui.Row().Style(
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
				style.NoShrink(true),
			).Children(func() {
				s.renderNousSettingsToggleBtn(tok)
				if isMobileSheet {
					closeBtn := components.IconButton(lucide.X(), "关闭科研助手", components.ButtonGhost).OnClick(func() {
						s.MobileNousSheetOpen = false
						s.Invalidate()
					})
					theme.ApplyTactilePress(closeBtn)
				}
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		s.renderDockedAsterNousBody()
	})
}

func (s *Shell) nousRootChatCallbacks() nousui.ChatCallbacks {
	return s.nousChatCallbacksForSession(nil, !s.PeekMobileLayout())
}

func nousSVGPlateColors(darkTok theme.Tokens, svgSrc string) (bg, border style.Color) {
	if chatfence.NeedsLightBackdrop(svgSrc, true) {
		lightTok := theme.LightTokens()
		return lightTok.Canvas, lightTok.Line2
	}
	return darkTok.DarkroomSurface, darkTok.DarkroomBorder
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
	tok := theme.DarkTokens()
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
						ui.Text("矢量图预览失败："+err.Error()).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.DangerText),
						)
					})
					return
				}
				plateBg, plateBorder := nousSVGPlateColors(tok, st.svgSource)
				ui.Row().Style(
					style.Justify(style.Center),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing16)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(plateBg),
					style.BorderWidth(1),
					style.BorderColor(plateBorder),
					style.Overflow(style.Clip),
				).Children(func() {
					ui.Image(parsed).Fit(ui.Contain).Style(
						style.Width(baseW*zoom),
						style.Height(baseH*zoom),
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
					ui.Text("图像预览失败："+msg).Style(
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
					style.Width(baseW*zoom),
					style.Height(baseH*zoom),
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
	tok := theme.DarkTokens()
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
					ui.Text("SVG 预览失败："+err.Error()).Style(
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
			plateBg, plateBorder := nousSVGPlateColors(tok, src)
			ui.Row().Style(
				style.Justify(style.Center),
				style.Align(style.Center),
				style.Padding(float32(tok.Spacing16)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(plateBg),
				style.BorderWidth(1),
				style.BorderColor(plateBorder),
				style.Overflow(style.Clip),
			).Children(func() {
				ui.Image(parsed).Fit(ui.Contain).Style(
					style.Width(baseW*zoom),
					style.Height(baseH*zoom),
				)
			})
		},
		OnClose: func() {
			s.CloseNousZoomSVG()
		},
	})
}

func nousStoreHasOpenOverlay(store *nousui.ChatStore, track bool) bool {
	if store == nil || store.Overlay == nil {
		return false
	}
	var kind nousui.OverlayKind
	if track {
		kind = store.Overlay.Get()
	} else {
		kind = store.Overlay.Peek()
	}
	host := ""
	if store.OverlayHost != nil {
		if track {
			host = store.OverlayHost.Get()
		} else {
			host = store.OverlayHost.Peek()
		}
	}
	return kind != nousui.OverlayNone && host == ""
}

// activeNousOverlaySession returns whichever ManagedSession currently has an
// open root overlay (preferring the focused TabChat session, then the drawer's
// ActiveID, then lowest session ID for determinism). When track is true it
// subscribes to the manager's session-list version, ActiveID, and every
// managed session's Overlay signal so ui.DynamicOn remounts immediately when
// any session (including a TabChat session) opens or closes an overlay.
func (s *Shell) activeNousOverlaySession(track bool) *nousui.ManagedSession {
	if s == nil || s.nousMgr == nil {
		return nil
	}
	activeID := ""
	if track {
		if s.nousMgr.Version != nil {
			_ = s.nousMgr.Version.Get()
		}
		if s.nousMgr.ActiveID != nil {
			activeID = strings.TrimSpace(s.nousMgr.ActiveID.Get())
		}
	} else if s.nousMgr.ActiveID != nil {
		activeID = strings.TrimSpace(s.nousMgr.ActiveID.Peek())
	}
	tabSessionID := ""
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabChat {
		tabSessionID = strings.TrimSpace(tab.SessionID)
	}
	var (
		best         *nousui.ManagedSession
		bestPriority int
	)
	for _, ms := range s.nousMgr.AllSessions() {
		if ms == nil || ms.Store == nil {
			continue
		}
		// Always read every session's overlay signal when track=true so
		// ui.DynamicOn stays subscribed to all sessions.
		if !nousStoreHasOpenOverlay(ms.Store, track) {
			continue
		}
		prio := 1
		switch {
		case tabSessionID != "" && ms.ID == tabSessionID:
			prio = 3
		case activeID != "" && ms.ID == activeID:
			prio = 2
		}
		if best == nil || prio > bestPriority || (prio == bestPriority && ms.ID < best.ID) {
			best = ms
			bestPriority = prio
		}
	}
	return best
}

// activeNousOverlayStore returns the ChatStore that currently owns an open root
// overlay across all managed sessions (or the pre-manager nousStore fallback).
// Shared by renderNousRootOverlays, AnyModalOpen, and Escape/Back handlers so
// visibility, modal locking, and dismissal never drift apart.
func (s *Shell) activeNousOverlayStore() *nousui.ChatStore {
	if s == nil {
		return nil
	}
	if s.nousMgr != nil {
		if ms := s.activeNousOverlaySession(false); ms != nil && ms.Store != nil {
			return ms.Store
		}
		if len(s.nousMgr.AllSessions()) == 0 && nousStoreHasOpenOverlay(s.nousStore, false) {
			return s.nousStore
		}
		return nil
	}
	if nousStoreHasOpenOverlay(s.nousStore, false) {
		return s.nousStore
	}
	return nil
}

func (s *Shell) hasOpenNousOverlay() bool {
	return s.activeNousOverlayStore() != nil
}

func (s *Shell) dismissActiveNousOverlay() bool {
	store := s.activeNousOverlayStore()
	if store == nil {
		return false
	}
	store.CloseOverlay()
	return true
}

// renderNousRootOverlays mounts the single standalone Tern-OMP overlay layer
// (/login, /logout, /model, /sessions, /skills, /mcp, /usage) at the root
// window layer for both desktop and mobile layouts.
func (s *Shell) renderNousRootOverlays() {
	if s == nil {
		return
	}
	genSig := s.ensureNousStoreGenSig()
	ui.DynamicOn(func() string {
		gen := genSig.Get()
		if ms := s.activeNousOverlaySession(true); ms != nil {
			return fmt.Sprintf("%d:%s", gen, ms.ID)
		}
		activeID := ""
		if s.nousMgr != nil && s.nousMgr.ActiveID != nil {
			activeID = strings.TrimSpace(s.nousMgr.ActiveID.Get())
		}
		return fmt.Sprintf("%d:%s", gen, activeID)
	}, func(_ string) {
		var (
			ms    *nousui.ManagedSession
			store *nousui.ChatStore
		)
		if ms = s.activeNousOverlaySession(false); ms != nil && ms.Store != nil {
			store = ms.Store
		} else {
			if s.nousMgr != nil {
				ms = s.nousMgr.ActiveSession()
			}
			store = s.ActiveNousStore()
			if store == nil {
				store = s.ensureNousStoreRef()
			}
		}
		isMob := s.PeekMobileLayout()
		if store.MobilePreview != nil && store.MobilePreview.Peek() != isMob {
			mp := store.MobilePreview
			if c := ui.Current(); c != nil {
				c.Post(func() {
					if mp.Peek() != isMob {
						mp.Set(isMob)
					}
				})
			}
		}
		cb := s.nousRootChatCallbacks()
		if ms != nil {
			cb = s.nousChatCallbacksForSession(ms, !isMob)
		}
		nousui.RenderRootOverlays(store, cb)
		ui.Show(func() bool {
			return nousStoreHasOpenOverlay(store, true)
		}, func() {
			ui.Overlay(func() {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Width(0),
					style.Height(0),
				).OverlayShortcut(0, ui.KeyEscape, func() {
					store.CloseOverlay()
					s.Invalidate()
				})
			})
		})
	})
	s.renderNousZoomSVGLightbox()
	s.renderNousMediaLightbox()
}

func (s *Shell) renderFloatingAsterNous() {
	if s.RightOpen && (s.RightTab == 3 || s.RightTab == RightTabInspector || s.RightTab == RightTabPlugin) {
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
