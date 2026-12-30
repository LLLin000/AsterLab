package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/manuscript"
	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

type cachedAssayResult struct {
	sourceLen  int
	sourceHash uint64
	modCount   int
	summaries  []astercore.AssaySummary
}

func (a *app) cachedDocumentAnalysis(relPath, source string, doc *asterdoc.Document) []astercore.AssaySummary {
	if doc == nil {
		return nil
	}
	if a.cachedAssays == nil {
		a.cachedAssays = map[string]cachedAssayResult{}
	}
	if source == "" {
		source = doc.Source
	}
	srcLen := len(source)
	srcHash := asterdoc.FastSourceHash("", source)
	modCount := len(doc.Modules)
	if prev, ok := a.cachedAssays[relPath]; ok && prev.sourceLen == srcLen && prev.sourceHash == srcHash && prev.modCount == modCount {
		return prev.summaries
	}
	res := astercore.AnalyzeDocument(doc, relPath)
	a.cachedAssays[relPath] = cachedAssayResult{
		sourceLen:  srcLen,
		sourceHash: srcHash,
		modCount:   modCount,
		summaries:  res,
	}
	return res
}

func (a *app) pooledSelectString(key, current string, onChange func(string)) *ui.Signal[string] {
	sig := a.pool().String(key, nil)
	if a.selectExpected == nil {
		a.selectExpected = map[string]string{}
	}
	if a.selectSyncing == nil {
		a.selectSyncing = map[string]bool{}
	}
	a.selectExpected[key] = current
	if sig.Peek() != current {
		if c := ui.Current(); c != nil {
			c.Post(func() {
				want := a.selectExpected[key]
				if sig.Peek() != want {
					a.selectSyncing[key] = true
					sig.Set(want)
					a.selectSyncing[key] = false
				}
			})
		} else {
			a.selectSyncing[key] = true
			sig.Set(current)
			a.selectSyncing[key] = false
		}
	}
	if onChange != nil {
		ui.Watch(sig.Get, func(nextVal, prev string) {
			if a.selectSyncing[key] {
				return
			}
			if nextVal != prev && nextVal != a.selectExpected[key] {
				onChange(nextVal)
			}
		})
	}
	return sig
}

func (a *app) ensureLiveViewsMap() {
	if a.liveViews == nil {
		a.liveViews = map[string]*asterdoc.View{}
	}
	if a.liveEditors == nil {
		a.liveEditors = map[string]*editor.State{}
	}
	if a.liveEditorSynced == nil {
		a.liveEditorSynced = map[string]string{}
	}
}

type cachedManuscriptEntry struct {
	sourceLen  int
	sourceHash uint64
	state      *manuscript.State
}

type manuscriptDocRev struct {
	sourceLen  int
	sourceHash uint64
	revision   uint64
}

var (
	manuscriptStateMu     sync.Mutex
	manuscriptStateCache  = map[*app]map[string]*cachedManuscriptEntry{}
	manuscriptDocRevCache = map[*app]map[string]*manuscriptDocRev{}
	docFindMatchMu        sync.Mutex
	docFindMatchCache     = map[*app]map[string]*ui.Signal[int]{}
	docScrollStateMu      sync.Mutex
	docScrollStateCache   = map[*app]map[string]*ui.ScrollState{}
)

func (a *app) docScrollState(key string) *ui.ScrollState {
	docScrollStateMu.Lock()
	defer docScrollStateMu.Unlock()
	byKey := docScrollStateCache[a]
	if byKey == nil {
		byKey = map[string]*ui.ScrollState{}
		docScrollStateCache[a] = byKey
	}
	if st, ok := byKey[key]; ok && st != nil {
		return st
	}
	st := ui.NewScrollState()
	byKey[key] = st
	return st
}

func syncTabTitleInTree(root *shell.PaneNode, relPath, title string) bool {
	if root == nil {
		return false
	}
	changed := false
	for i := range root.Tabs {
		if root.Tabs[i].Kind == shell.TabFile && root.Tabs[i].FilePath == relPath && root.Tabs[i].Title != title {
			root.Tabs[i].Title = title
			changed = true
		}
	}
	if syncTabTitleInTree(root.First, relPath, title) {
		changed = true
	}
	if syncTabTitleInTree(root.Second, relPath, title) {
		changed = true
	}
	return changed
}

func (a *app) syncOpenTabTitle(relPath, title string) {
	trimmed := strings.TrimSpace(title)
	if a.shell == nil || strings.TrimSpace(relPath) == "" || trimmed == "" {
		return
	}
	if syncTabTitleInTree(a.shell.RootPane, relPath, trimmed) {
		a.saveVaultWorkspace()
		a.invalidateUI()
	}
}

func (a *app) docFindMatchSignal(key string) *ui.Signal[int] {
	docFindMatchMu.Lock()
	defer docFindMatchMu.Unlock()
	byKey := docFindMatchCache[a]
	if byKey == nil {
		byKey = map[string]*ui.Signal[int]{}
		docFindMatchCache[a] = byKey
	}
	if sig, ok := byKey[key]; ok && sig != nil {
		return sig
	}
	sig := ui.NewSignal(0)
	byKey[key] = sig
	return sig
}

func docHasWideModule(doc *asterdoc.Document) bool {
	if doc == nil {
		return false
	}
	for _, m := range doc.Modules {
		if m.Kind == "plate" || m.Kind == "data_table" {
			return true
		}
		if m.Kind == "step" {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok {
						k := fmt.Sprint(bm["kind"])
						if k == "plate" || k == "data_table" {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func manuscriptDocKey(viewKey string) string {
	parts := strings.SplitN(viewKey, "|", 3)
	if len(parts) == 3 && strings.TrimSpace(parts[2]) != "" {
		return parts[2]
	}
	return viewKey
}

func (a *app) ensureManuscriptRevisionLocked(docKey, source string) uint64 {
	return a.ensureManuscriptRevisionLockedHash(docKey, len(source), asterdoc.FastSourceHash("", source))
}

func (a *app) ensureManuscriptRevisionLockedHash(docKey string, srcLen int, srcHash uint64) uint64 {
	byDoc := manuscriptDocRevCache[a]
	if byDoc == nil {
		byDoc = map[string]*manuscriptDocRev{}
		manuscriptDocRevCache[a] = byDoc
	}
	rev, ok := byDoc[docKey]
	if !ok || rev == nil {
		byDoc[docKey] = &manuscriptDocRev{sourceLen: srcLen, sourceHash: srcHash, revision: 1}
		return 1
	}
	if rev.sourceLen != srcLen || rev.sourceHash != srcHash {
		rev.sourceLen = srcLen
		rev.sourceHash = srcHash
		rev.revision++
	}
	return rev.revision
}

func (a *app) currentManuscriptRevision(docKey, source string) uint64 {
	manuscriptStateMu.Lock()
	defer manuscriptStateMu.Unlock()
	return a.ensureManuscriptRevisionLockedHash(docKey, len(source), asterdoc.FastSourceHash("", source))
}

func (a *app) bumpManuscriptRevision(docKey, nextSource string) uint64 {
	manuscriptStateMu.Lock()
	defer manuscriptStateMu.Unlock()
	byDoc := manuscriptDocRevCache[a]
	if byDoc == nil {
		byDoc = map[string]*manuscriptDocRev{}
		manuscriptDocRevCache[a] = byDoc
	}
	srcLen := len(nextSource)
	srcHash := asterdoc.FastSourceHash("", nextSource)
	rev, ok := byDoc[docKey]
	if !ok || rev == nil {
		byDoc[docKey] = &manuscriptDocRev{sourceLen: srcLen, sourceHash: srcHash, revision: 2}
		return 2
	}
	rev.sourceLen = srcLen
	rev.sourceHash = srcHash
	rev.revision++
	return rev.revision
}

func (a *app) cachedManuscriptState(viewKey, source string, doc *asterdoc.Document) *manuscript.State {
	manuscriptStateMu.Lock()
	defer manuscriptStateMu.Unlock()
	byTab := manuscriptStateCache[a]
	if byTab == nil {
		byTab = map[string]*cachedManuscriptEntry{}
		manuscriptStateCache[a] = byTab
	}
	srcLen := len(source)
	srcHash := asterdoc.FastSourceHash("", source)
	rev := a.ensureManuscriptRevisionLockedHash(manuscriptDocKey(viewKey), srcLen, srcHash)
	// Fast O(1) cache hit: return immediately without iterating other open tabs or comparing giant strings.
	if entry, ok := byTab[viewKey]; ok && entry != nil && entry.sourceLen == srcLen && entry.sourceHash == srcHash && entry.state != nil {
		entry.state.Revision = rev
		return entry.state
	}
	for k, other := range byTab {
		if k != viewKey && other != nil && other.state != nil {
			other.state.CancelAllDrafts()
		}
	}
	st := manuscript.NewState(doc, nil)
	st.Revision = rev
	if prev, ok := byTab[viewKey]; ok && prev != nil && prev.state != nil {
		prev.state.CancelAllDrafts()
		st.RestoreProjectionPrefs(prev.state.CloneProjectionPrefs())
	}
	byTab[viewKey] = &cachedManuscriptEntry{
		sourceLen:  srcLen,
		sourceHash: srcHash,
		state:      st,
	}
	return st
}

func (a *app) buildPantryLocationMap() map[string]string {
	out := map[string]string{}
	if a.tools == nil || len(a.tools.Pantry.Items) == 0 {
		return out
	}
	for _, it := range a.tools.Pantry.Items {
		loc := a.tools.FormatPantryDisplayLocation(it)
		if loc == "" {
			loc = it.Location
		}
		if loc == "" {
			continue
		}
		if it.LabelCode != "" {
			out[it.LabelCode] = loc
		}
		if it.ID != "" {
			out[it.ID] = loc
		}
		if it.Name != "" {
			out[it.Name] = loc
		}
	}
	return out
}

func (a *app) buildPantryMentionItems() []asterdoc.PantryMentionItem {
	if a.tools == nil || len(a.tools.Pantry.Items) == 0 {
		return nil
	}
	out := make([]asterdoc.PantryMentionItem, 0, len(a.tools.Pantry.Items))
	for _, it := range a.tools.Pantry.Items {
		loc := a.tools.FormatPantryDisplayLocation(it)
		if loc == "" {
			loc = it.Location
		}
		meta := a.tools.MetaForPantryItem(it)
		out = append(out, asterdoc.PantryMentionItem{
			ID:        it.ID,
			Name:      it.Name,
			LabelCode: it.LabelCode,
			Location:  loc,
			ItemType:  meta.ItemType,
			Status:    it.Status,
		})
	}
	return out
}

var reNotesMolecularWeight = regexp.MustCompile(`(?i)(?:mw|molecular\s*weight|分子量)\s*[:=：]?\s*(\d+(?:\.\d+)?)`)

func parseMolecularWeightFromNotes(notes string) float64 {
	m := reNotesMolecularWeight.FindStringSubmatch(notes)
	if len(m) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func (a *app) buildMaterialsPantrySnapshot() []labguide.PantryStockSnapshot {
	if a == nil || a.tools == nil || len(a.tools.Pantry.Items) == 0 {
		return nil
	}
	a.tools.EnsurePantryMetaLoaded()
	out := make([]labguide.PantryStockSnapshot, 0, len(a.tools.Pantry.Items))
	for _, it := range a.tools.Pantry.Items {
		meta := a.tools.MetaForPantryItem(it)
		loc := a.tools.FormatPantryDisplayLocation(it)
		if loc == "" {
			loc = it.Location
		}
		exp := strings.TrimSpace(meta.ExpiresOn)
		if exp == "" {
			exp = strings.TrimSpace(it.ExpiresOn)
		}
		out = append(out, labguide.PantryStockSnapshot{
			ID:                it.ID,
			Name:              it.Name,
			Location:          loc,
			BoxSlot:           meta.BoxSlot,
			ExpiresOn:         exp,
			Status:            it.Status,
			Notes:             meta.Notes,
			RemainingQty:      meta.RemainingQty,
			LowStockThreshold: meta.LowStockThreshold,
			QtyUnit:           meta.QtyUnit,
			MolecularWeight:   parseMolecularWeightFromNotes(meta.Notes),
		})
	}
	return out
}

func insertMarkdownLineInStepOrDoc(src string, doc *asterdoc.Document, stepID, line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return src
	}
	if stepID != "" {
		tree := asterdoc.ParseStepTree(src, doc)
		if tree != nil {
			for _, sn := range tree.Flat {
				if sn != nil && sn.ID == stepID {
					at := sn.ScopeEnd
					if at < sn.LineEnd || at > len(src) {
						at = len(src)
					}
					prefix := "\n"
					if at > 0 && src[at-1] == '\n' {
						prefix = ""
					}
					return src[:at] + prefix + line + "\n" + src[at:]
				}
			}
		}
	}
	if src == "" {
		return line + "\n"
	}
	if strings.HasSuffix(src, "\n\n") {
		return src + line + "\n"
	}
	if strings.HasSuffix(src, "\n") {
		return src + "\n" + line + "\n"
	}
	return src + "\n\n" + line + "\n"
}

func sanitizeRawColKey(header string, idx int, used map[string]int) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(header)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	key := strings.Trim(b.String(), "_")
	if key == "" {
		key = fmt.Sprintf("col_%d", idx+1)
	}
	count := used[key]
	used[key] = count + 1
	if count > 0 {
		key = fmt.Sprintf("%s_%d", key, count+1)
	}
	return key
}

func buildRawIngestDataTableBlock(dec labio.IngestDecision, baseName, assetRel string) map[string]any {
	numCols := len(dec.Headers)
	for _, r := range dec.Rows {
		if len(r) > numCols {
			numCols = len(r)
		}
	}
	if numCols == 0 {
		numCols = 1
	}
	usedKeys := map[string]int{}
	keys := make([]string, numCols)
	cols := make([]any, 0, numCols)
	for i := 0; i < numCols; i++ {
		lbl := ""
		if i < len(dec.Headers) {
			lbl = strings.TrimSpace(dec.Headers[i])
		}
		if lbl == "" {
			lbl = fmt.Sprintf("列 %d", i+1)
		}
		k := sanitizeRawColKey(lbl, i, usedKeys)
		keys[i] = k
		cols = append(cols, map[string]any{
			"key":        k,
			"label":      lbl,
			"value_kind": "text",
		})
	}
	rows := make([]any, 0, len(dec.Rows))
	for _, rawRow := range dec.Rows {
		m := make(map[string]any, numCols)
		for i := 0; i < numCols; i++ {
			val := ""
			if i < len(rawRow) {
				val = rawRow[i]
			}
			m[keys[i]] = val
		}
		rows = append(rows, m)
	}
	brand := firstNonEmpty(strings.TrimSpace(dec.InstrumentBrand), "仪器原始数据")
	shortSHA := dec.RawSHA256
	if len(shortSHA) > 12 {
		shortSHA = shortSHA[:12]
	}
	caption := fmt.Sprintf("%s · 只读原始值 · raw_sha256: %s", brand, shortSHA)
	title := firstNonEmpty(strings.TrimSpace(dec.TableTitle), baseName)
	blk := map[string]any{
		"kind":          "data_table",
		"id":            fmt.Sprintf("dt-raw-%d", time.Now().UnixNano()%1000000),
		"schema":        1,
		"title":         title,
		"caption":       caption,
		"source_asset":  assetRel,
		"source_name":   baseName,
		"source_sha256": dec.RawSHA256,
		"imported_at":   time.Now().UTC().Format(time.RFC3339),
		"readonly":      true,
		"columns":       cols,
		"rows":          rows,
	}
	if strings.TrimSpace(dec.InstrumentBrand) != "" {
		blk["instrument"] = strings.TrimSpace(dec.InstrumentBrand)
	}
	return blk
}

func (a *app) registerBoothPhotoSidecar(assetRel, rawSHA, expPath, stepID string) {
	if a == nil || a.vault == nil || strings.TrimSpace(assetRel) == "" {
		return
	}
	assetsDir := a.vault.AssetsDir()
	if strings.TrimSpace(assetsDir) == "" {
		return
	}
	base := filepath.Base(assetRel)
	ext := strings.ToLower(filepath.Ext(base))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return
	}
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		return
	}
	relKey := scicamera.NormalizeGalleryRelKey(assetRel)
	if relKey == "" {
		relKey = "assets/" + base
	}
	if _, _, exists := scicamera.GetGalleryMeta(a.vault.Root, relKey); exists {
		return
	}
	meta := scicamera.PhotoMetadata{
		Schema:     scicamera.MetadataSchema,
		LabPhotoID: stem,
		Raw: scicamera.RawInfo{
			Format:    "imported_image",
			RawSHA256: rawSHA,
		},
		Calibration: scicamera.CalibrationInfo{
			ColorSpacePreview: "sRGB",
		},
		Experiment: scicamera.ExperimentInfo{
			ExperimentID: expPath,
			StepID:       stepID,
			FrameRole:    scicamera.RoleSample,
			CapturedAt:   time.Now().Format(time.RFC3339),
			Bucket:       scicamera.BucketBooth,
		},
	}
	if err := scicamera.UpsertGalleryMeta(a.vault.Root, relKey, meta); err == nil && a.labGallery != nil {
		a.labGallery.dirty = true
	}
}

func (a *app) ensureLiveSourceEditor(relPath, src string) *editor.State {
	return a.ensureLiveSourceEditorForTab(relPath, relPath, src, theme.GetTokens(nil))
}

func sourceEditorThemeForTokens(tok theme.Tokens) *editor.Theme {
	return &editor.Theme{
		Background:   tok.CodeBg,
		Text:         tok.Text,
		Cursor:       tok.Accent,
		Selection:    tok.Accent.Alpha(0.28),
		LineNumber:   tok.TextMuted,
		ActiveLine:   tok.Text.Alpha(0.05),
		Match:        tok.Warning.Alpha(0.28),
		CurrentMatch: tok.Warning.Alpha(0.55),
		GutterBorder: tok.BorderSubtle,
	}
}

func (a *app) ensureLiveSourceEditorForTab(editorKey, relPath, src string, tok theme.Tokens) *editor.State {
	a.ensureLiveViewsMap()
	normSrc := strings.ReplaceAll(src, "\r\n", "\n")
	if editorKey == "" {
		editorKey = relPath
	}
	ed := a.liveEditors[editorKey]
	if ed == nil {
		buf := editor.NewBuffer(normSrc)
		if lang := editor.LanguageFor("design.md"); lang != nil {
			buf.SetLanguage(lang)
		}
		ed = &editor.State{
			Buffer:      buf,
			DiffBase:    editor.NewBuffer(normSrc),
			SoftWrap:    true,
			LineNumbers: editor.LineNumbersOn,
			Theme:       sourceEditorThemeForTokens(tok),
			Font:        editor.Font{Size: float32(tok.TextData)},
		}
		a.liveEditors[editorKey] = ed
		a.liveEditorSynced[editorKey] = normSrc
		return ed
	}
	ed.Theme = sourceEditorThemeForTokens(tok)
	ed.Font = editor.Font{Size: float32(tok.TextData)}
	// If doc changed externally or via another split pane, keep buffer synchronized when it wasn't just edited
	if prev, ok := a.liveEditorSynced[editorKey]; !ok || (prev != normSrc && strings.ReplaceAll(ed.Buffer.String(), "\r\n", "\n") == prev) {
		ed.Buffer = editor.NewBuffer(normSrc)
		if lang := editor.LanguageFor("design.md"); lang != nil {
			ed.Buffer.SetLanguage(lang)
		}
		ed.DiffBase = editor.NewBuffer(normSrc)
		a.liveEditorSynced[editorKey] = normSrc
	}
	return ed
}

// flushSourceEditorForTab commits any pending text in the raw Source Mode editor buffer
// into the shared LiveDocument + disk, synchronizes sibling views/editors, and optionally
// evicts the detached editor entry (when leaving Source Mode) so re-entering Source Mode
// always initializes freshly from disk/LiveDocument without resurrecting stale edits.
func (a *app) flushSourceEditorForTab(paneID, tabID, relPath string, clearEditor bool) error {
	if a == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	srcKey := paneID + "|" + tabID + "|" + relPath
	var srcEd *editor.State
	if a.liveEditors != nil {
		srcEd = a.liveEditors[srcKey]
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil || ld == nil {
		if clearEditor {
			delete(a.liveEditors, srcKey)
			delete(a.liveEditorSynced, srcKey)
		}
		return err
	}
	if srcEd != nil && srcEd.Buffer != nil && !srcEd.ReadOnly {
		bufText := strings.ReplaceAll(srcEd.Buffer.String(), "\r\n", "\n")
		curSource := strings.ReplaceAll(ld.Source, "\r\n", "\n")
		if bufText != curSource {
			ld.ApplySourceDraft(bufText)
		}
	}
	flushErr := ld.Flush()
	if flushErr == nil {
		a.clearEmergencyDraft(relPath)
		ld.NotifySaved(a.vault, false)
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(relPath, ld.Source)
		}
		if clearEditor {
			delete(a.liveEditors, srcKey)
			delete(a.liveEditorSynced, srcKey)
		}
		a.syncLiveEditorsForFile(relPath, ld.Source)
		a.syncOpenLiveViewsForFile(relPath, ld)
		a.lastCompanionKey = ""
		a.refreshVaultTreeAndCalendar()
		if a.shell != nil {
			a.shell.BumpDataRevision()
		}
		return nil
	}
	if clearEditor {
		delete(a.liveEditors, srcKey)
		delete(a.liveEditorSynced, srcKey)
	}
	return flushErr
}

func (a *app) vaultFolderExists(folderRel string) bool {
	if a == nil || a.vault == nil {
		return false
	}
	norm := normalizeVaultRelPath(folderRel)
	if norm == "" {
		return true
	}
	info, err := os.Stat(a.vault.AbsPath(norm))
	return err == nil && info.IsDir()
}

func (a *app) ensureDocFlag(key string, def bool) *bool {
	if a.docFlags == nil {
		a.docFlags = map[string]*bool{}
	}
	if p, ok := a.docFlags[key]; ok {
		return p
	}
	v := def
	a.docFlags[key] = &v
	return &v
}

func (a *app) ensureDocQuery(key string) *string {
	if a.docFindQueries == nil {
		a.docFindQueries = map[string]*string{}
	}
	if p, ok := a.docFindQueries[key]; ok {
		return p
	}
	v := ""
	a.docFindQueries[key] = &v
	return &v
}

type cachedFilePreview struct {
	size      int64
	modTimeNS int64
	backlinks int
	data      shell.FilePreviewData
}

func (a *app) loadCachedFilePreview(relPath string) shell.FilePreviewData {
	abs := a.vault.AbsPath(relPath)
	var backlinks []vault.LinkRef
	if a.vaultIndex != nil {
		backlinks = a.vaultIndex.BacklinksFor(relPath)
	}
	if info, err := os.Stat(abs); err == nil {
		if a.filePreviewCache != nil {
			if c, ok := a.filePreviewCache[relPath]; ok && c.size == info.Size() && c.modTimeNS == info.ModTime().UnixNano() && c.backlinks == len(backlinks) {
				c.data.Backlinks = backlinks
				return c.data
			}
		}
		data := shell.LoadFilePreview(relPath, abs, backlinks)
		if a.filePreviewCache == nil {
			a.filePreviewCache = make(map[string]cachedFilePreview)
		}
		a.filePreviewCache[relPath] = cachedFilePreview{
			size:      info.Size(),
			modTimeNS: info.ModTime().UnixNano(),
			backlinks: len(backlinks),
			data:      data,
		}
		return data
	}
	return shell.LoadFilePreview(relPath, abs, backlinks)
}

func (a *app) renderVaultTabContent(pane *shell.PaneNode, tab shell.WorkspaceTab) {
	if tab.Kind == shell.TabExternalFile {
		a.renderExternalMarkdownTab(pane, tab)
		return
	}
	c := ui.Current()
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	if a.vault == nil || a.docStore == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24))).Children(func() {
			ui.Text("本地实验库尚未就绪").Style(style.FontSize(float32(tok.TextSection)), style.TextColor(tok.TextMuted))
		})
		return
	}
	if strings.TrimSpace(tab.FilePath) == "" {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("请选择或新建实验文件").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Text("在左侧文件树或日历中选择实验，也可以拖拽左侧文件到此处分屏对照。").
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		})
		return
	}

	// Non-note polyglot files (CSV/TSV/XLSX/PDF/TXT) render via the lightweight read-only preview surface.
	if !vault.IsNoteFileName(tab.FilePath) {
		if a.shell != nil {
			a.shell.RenderFilePreview(tok, a.loadCachedFilePreview(tab.FilePath))
		}
		return
	}

	ld, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing24)), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("无法读取实验文件："+tab.FilePath).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Danger))
			ui.Text(err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			components.Button("关闭此标签页", components.ButtonOutline).OnClick(func() {
				if a.shell != nil {
					a.shell.CloseTabInPane(pane.ID, tab.ID)
				}
			})
		})
		return
	}
	if changed, _ := ld.ReloadIfExternalChangedSafe(); changed {
		a.refreshVaultTreeAndCalendar()
	}

	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	docTitle := strings.TrimSpace(fm.Title)
	if docTitle == "" {
		docTitle = strings.TrimSpace(asterdoc.ExtractTitle(ld.Source))
	}
	if docTitle == "" {
		docTitle = strings.TrimSuffix(filepath.Base(tab.FilePath), filepath.Ext(tab.FilePath))
	}
	docDate := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
	docStatus := firstNonEmpty(strings.TrimSpace(fm.Stage), "planned")
	if docStatus != "planned" && docStatus != "in_progress" && docStatus != "completed" {
		docStatus = "planned"
	}
	docRuns := a.loadRunsForDesign(tab.FilePath)
	hasRunningRun := false
	for _, r := range docRuns {
		if r != nil && r.Status == asterdoc.RunStatusRunning {
			hasRunningRun = true
			break
		}
	}
	effectiveDocStatus := docStatus
	if hasRunningRun && effectiveDocStatus == "planned" {
		effectiveDocStatus = "in_progress"
	}
	showReviewTab := len(docRuns) > 0 ||
		strings.TrimSpace(fm.PlanSnapshot) != "" ||
		docStatus == "in_progress" ||
		docStatus == "completed" ||
		tab.Mode == shell.ModeReview
	isSealed := a.isDocumentSealed(tab.FilePath)
	isTemplate := a.isTemplateFileRel(tab.FilePath)
	isTemplateReadOnly := isTemplate && (a.templateEditUnlocked == nil || !a.templateEditUnlocked[tab.FilePath])
	// Template files must never enter Lab/Review execution mode; coerce back to Edit immediately.
	if isTemplate && (tab.Mode == shell.ModeLab || tab.Mode == shell.ModeReview) {
		tab.Mode = shell.ModeEdit
		for i := range pane.Tabs {
			if pane.Tabs[i].ID == tab.ID {
				pane.Tabs[i].Mode = shell.ModeEdit
				break
			}
		}
	}
	folderRel := filepath.ToSlash(filepath.Dir(tab.FilePath))
	if folderRel == "." {
		folderRel = ""
	}
	folderLabel := folderRel
	if folderLabel == "" {
		folderLabel = "根目录"
	}

	var modeBlurPark ui.Element
	setTabMode := func(m shell.ViewMode) {
		if isTemplate && (m == shell.ModeLab || m == shell.ModeReview) {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "模板文件不可直接执行，请先基于此模板新建实验"})
			}
			return
		}
		if isSealed && (m == shell.ModeEdit || m == shell.ModeLab) {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "记录已电子签章锁定，处于只读归档状态"})
			}
			return
		}
		if modeBlurPark.Valid() {
			modeBlurPark.Focus(ui.FocusOptions{PreventScroll: true})
		}
		if a.shell == nil {
			return
		}
		a.flushPendingProseSync(false)
		if tab.Mode == shell.ModeSource && m != shell.ModeSource {
			_ = a.flushSourceEditorForTab(pane.ID, tab.ID, tab.FilePath, true)
		}
		if pane.ID == a.shell.ActivePaneID && pane.ActiveTabID == tab.ID {
			a.shell.SetActiveTabMode(m)
		} else {
			for i := range pane.Tabs {
				if pane.Tabs[i].ID == tab.ID {
					pane.Tabs[i].Mode = m
					break
				}
			}
			a.shell.SyncNousContext()
		}
		a.saveVaultWorkspace()
		a.invalidateUI()
	}

	applyLiveSource := func(next string) {
		if isSealed {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "记录已锁定，只读状态下不可修改"})
			}
			return
		}
		if isTemplateReadOnly {
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "模板处于只读预览，点击「编辑母版」后方可修改"})
			}
			return
		}
		if next == ld.Source {
			return
		}
		prevWide := docHasWideModule(ld.Parsed)
		if err := a.commitDocumentEdit(tab.FilePath, next, true); err != nil {
			return
		}
		a.syncActiveDocCompanionState(tab.FilePath, ld.Source, ld.Parsed)
		if docHasWideModule(ld.Parsed) != prevWide {
			a.invalidateUI()
		}
	}

	mobileLayout := a.shell != nil && a.shell.PeekMobileLayout()
	activeMobileToastIsMobile = mobileLayout
	if mobileLayout {
		a.renderMobileTopToastOverlay(tok)
	}

	if a.shell != nil {
		a.shell.OnMobileDocToolbarAction = func(curTab shell.WorkspaceTab, action string) {
			a.handleMobileDocToolbarAction(curTab, action)
		}
	}

	pageCol := ui.Column().Key("vault-page:"+pane.ID+":"+tab.ID+":"+tab.FilePath).Style(style.Width(style.Fill), style.Height(style.Fill))
	theme.PaintCanvasBackground(pageCol, tok)
	if tab.Mode != shell.ModeSource && !isSealed && (a.shell == nil || pane.ID == a.shell.ActivePaneID) {
		pageCol.OnKey(func(ev ui.KeyEvent) bool {
			if c != nil && c.FocusTakesText() {
				return false
			}
			if ev.Mods == ui.Cmd && ev.Key == ui.KeyZ {
				a.undoActiveLiveDoc()
				return true
			}
			if (ev.Mods == (ui.Cmd|ui.Shift) && ev.Key == ui.KeyZ) || (ev.Mods == ui.Cmd && ev.Key == ui.KeyY) {
				a.redoActiveLiveDoc()
				return true
			}
			return false
		})
	}
	findOpen := a.pool().Bool("doc-find-open:"+pane.ID+":"+tab.ID, a.ensureDocFlag("doc-find-open:"+pane.ID+":"+tab.ID, false))
	ftbOpen := a.pool().Bool("doc-ftb-open:"+pane.ID+":"+tab.ID, a.ensureDocFlag("doc-ftb-open:"+pane.ID+":"+tab.ID, true))
	findQuery := a.pool().String("doc-find-q:"+pane.ID+":"+tab.ID, a.ensureDocQuery("doc-find-q:"+pane.ID+":"+tab.ID))
	if tab.Mode == shell.ModeSource && findOpen.Peek() {
		findOpen.Set(false)
	}
	if a.pendingFindQuery != nil {
		if pq := a.pendingFindQuery[tab.FilePath]; pq != "" {
			findQuery.Set(pq)
			if tab.Mode != shell.ModeSource {
				findOpen.Set(true)
			}
			delete(a.pendingFindQuery, tab.FilePath)
		}
	}
	if a.shell != nil && pane.ID == a.shell.ActivePaneID {
		if tab.Mode != shell.ModeSource {
			ui.Shortcut(ui.Cmd, ui.KeyF, func() {
				findOpen.Set(!findOpen.Peek())
			})
		}
		ui.Shortcut(ui.Cmd, ui.KeyS, func() {
			if isSealed {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "记录已电子签章锁定，处于只读归档状态"})
				return
			}
			if isTemplateReadOnly {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "模板处于只读预览，点击「编辑母版」后方可修改"})
				return
			}
			if ld == nil {
				return
			}
			if tab.Mode == shell.ModeSource {
				if err := a.flushSourceEditorForTab(pane.ID, tab.ID, tab.FilePath, false); err != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
					return
				}
				a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已保存"})
				a.invalidateUI()
				return
			}
			if err := ld.Flush(); err != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "保存失败：" + err.Error()})
				return
			}
			a.flushPendingProseSync(false)
			a.clearEmergencyDraft(tab.FilePath)
			ld.NotifySaved(a.vault, false)
			if a.vaultIndex != nil {
				a.vaultIndex.UpsertSource(tab.FilePath, ld.Source)
			}
			a.syncLiveEditorsForFile(tab.FilePath, ld.Source)
			a.syncOpenLiveViewsForFile(tab.FilePath, ld)
			a.lastCompanionKey = ""
			a.refreshVaultTreeAndCalendar()
			a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已保存"})
			a.invalidateUI()
		})
	}
	if a.shell != nil && pane.ID == a.shell.ActivePaneID {
		a.syncActiveDocCompanionState(tab.FilePath, ld.Source, ld.Parsed)
		hasUncommittedSource := ld.IsDirty()
		if !hasUncommittedSource && tab.Mode == shell.ModeSource && a.liveEditors != nil {
			srcKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
			if srcEd := a.liveEditors[srcKey]; srcEd != nil && srcEd.Buffer != nil && !srcEd.ReadOnly {
				if strings.ReplaceAll(srcEd.Buffer.String(), "\r\n", "\n") != strings.ReplaceAll(ld.Source, "\r\n", "\n") {
					hasUncommittedSource = true
				}
			}
		}
		if hasUncommittedSource {
			a.shell.StatusSaveLabel = "未保存"
			a.shell.StatusWarnLabel = ""
		} else {
			a.shell.StatusSaveLabel = "实时已保存"
			a.shell.StatusWarnLabel = ""
		}
		if ld.Parsed != nil {
			stepTree := asterdoc.CachedParseStepTree(ld.Source, ld.Parsed, -1)
			a.shell.SetStatusMeta(fmt.Sprintf("%d 步骤 · %d 模块", len(stepTree.Flat), len(ld.Parsed.Modules)))
		}
	}

	pageCol.Children(func() {
		modeBlurPark = ui.Box().Key("mode-blur-park:"+pane.ID+":"+tab.ID).Focusable().Style(style.Position(style.Absolute))
		// 1. Clean Obsidian 1-row Document Header on Desktop/Tablet (Breadcrumbs + responsive ui.Toolbar)
		if !mobileLayout {
			ui.Row().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)-float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing16)), style.Background(tok.Surface.Alpha(0.86)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Key("doc-hdr-crumbs:"+pane.ID+":"+tab.ID).Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.Overflow(style.Clip)).Children(func() {
					folderBtn := ui.ButtonBase().Key("doc-crumb-folder:"+pane.ID+":"+tab.ID).
						Style(style.MinWidth(0), style.Shrink(1), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Hover(style.Background(tok.GhostHover))).
						Label(folderLabel)
					folderBtn.Children(func() {
						ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
					})
					folderBtn.OnClick(func() {
						if a.shell != nil {
							a.shell.SelectedTreePath = folderRel
							a.invalidateUI()
						}
					})
					ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					ui.Text(docTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…")).TooltipTruncated()
				})

				ui.Toolbar(func() {
					if isSealed {
						components.Badge("记录已锁定", components.BadgeNeutral).Style(style.AlignSelf(style.Center))
					}

					var lv *asterdoc.View
					if a.liveViews != nil {
						lv = a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]
					}

					if tab.Mode == shell.ModeSource {
						components.Badge("高级源码视图", components.BadgeNeutral).Style(style.AlignSelf(style.Center))
						components.Button("返回编辑", components.ButtonSecondary).OnClick(func() {
							setTabMode(shell.ModeEdit)
							tab.Mode = shell.ModeEdit
						})
					} else if tab.Mode == shell.ModeManuscript {
						components.Badge("科学手稿", components.BadgeNeutral).Style(style.AlignSelf(style.Center))
						components.Button("返回编辑", components.ButtonSecondary).Key("doc-ms-back:" + tab.ID).OnClick(func() {
							setTabMode(shell.ModeEdit)
							tab.Mode = shell.ModeEdit
						})
					} else {
						// Decision 1.A Active-Expanded Hybrid capsule mode switcher:
						// inactive modes stay compact 28x22 icon pills with hover tooltip;
						// active mode smoothly expands with icon + 2-char label in a luminous elevated pill.
						modeTrackBg := tok.Elevated
						if tok.Dark {
							modeTrackBg = tok.Surface
						}
						modePillBg := tok.Surface
						modePillShadow := style.Shadow(
							style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
							style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient},
						)
						if tok.Dark {
							modePillBg = tok.Elevated
							modePillShadow = style.Shadow(
								style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
								style.BoxShadow{Y: 1, Blur: 4, Color: tok.ShadowAmbient},
							)
						}
						modeSegTrack := ui.Row().Key("doc-mode-seg:"+tab.ID).Style(
							style.Height(float32(tok.Spacing24)+float32(tok.Spacing4)),
							style.AlignSelf(style.Center),
							style.NoShrink(true),
							style.Background(modeTrackBg),
							style.BorderWidth(1),
							style.BorderColor(tok.Line2),
							style.Radius(float32(tok.PillRadius)),
							style.Padding(float32(tok.Spacing4)*0.5),
							style.Gap(float32(tok.Spacing4)*0.5),
							style.Align(style.Center),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: tok.ShadowAmbient}),
						)
						modeSegTrack.Children(func() {
							type modeSegItem struct {
								mode  shell.ViewMode
								key   string
								short string
								aria  string
								icon  *ui.SVG
							}
							modeSegs := []modeSegItem{
								{shell.ModeEdit, "doc-mode-ed:", "编辑", "编辑设计模式 (Ctrl+E)", lucide.Pencil()},
							}
							if !isTemplate {
								modeSegs = append(modeSegs, modeSegItem{
									shell.ModeLab, "doc-mode-lab:", "实验", "实验执行模式 · 防误触 (Ctrl+E)", lucide.FlaskConical(),
								})
								if showReviewTab {
									modeSegs = append(modeSegs, modeSegItem{
										shell.ModeReview, "doc-mode-rev:", "回顾", "计划 vs 实际回顾", lucide.RotateCcwClock(),
									})
								}
							}
							for _, seg := range modeSegs {
								seg := seg
								act := tab.Mode == seg.mode
								segAttrs := []style.Attr{
									style.Height(float32(tok.Spacing24) - 2),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.Radius(float32(tok.PillRadius)),
									style.BorderWidth(0),
									style.Background(style.Transparent),
									style.NoShrink(true),
									ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
								}
								if act {
									segAttrs = append(segAttrs, style.Padding(0, float32(tok.Spacing8)))
								} else {
									segAttrs = append(segAttrs,
										style.Padding(0, float32(tok.Spacing8)),
										style.Hover(style.Background(tok.GhostHover)),
									)
								}
								segBtn := ui.ButtonBase().Key(seg.key + tab.ID).
									Style(segAttrs...).
									Label(seg.aria).
									OnClick(func() {
										if !act {
											setTabMode(seg.mode)
											tab.Mode = seg.mode
										}
									})
								theme.ApplyTactilePress(segBtn)
								if !act {
									components.Tooltip(segBtn, seg.aria)
								}
								segBtn.Children(func() {
									ui.Box().IgnoreInput(true).Style(
										style.Position(style.Absolute),
										style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
									).Children(func() {
										if act {
											ui.Box().IgnoreInput(true).Style(
												style.Position(style.Absolute),
												style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
												style.Radius(float32(tok.PillRadius)),
												style.Background(modePillBg),
												style.BorderWidth(1),
												style.BorderColor(tok.Line2),
												modePillShadow,
												theme.LiquidLens("doc-mode-lens"),
											)
										}
									})
									col := tok.TextMuted
									if act {
										col = tok.Text
									}
									icoSz := float32(tok.IconSm) - 2
									fw := style.Medium
									if act {
										fw = style.Semibold
									}
									ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(seg.icon).Style(style.Width(icoSz), style.Height(icoSz), style.TextColor(col), style.NoShrink(true))
										ui.Text(seg.short).Style(
											style.FontSize(float32(tok.TextMeta)),
											style.FontWeight(fw),
											style.TextColor(col),
											style.SingleLine(true),
										)
									})
								})
							}
						})
					}

					if tab.Mode == shell.ModeEdit && !isSealed {
						undoBtn := components.IconButton(lucide.Undo2(), "撤销 (Ctrl+Z)", components.ButtonGhost).
							Disabled(!ld.CanUndo()).
							OnClick(func() {
								a.undoActiveLiveDoc()
							})
						theme.ApplyTactilePress(undoBtn)
						components.Tooltip(undoBtn, "撤销 (Ctrl+Z)")

						redoBtn := components.IconButton(lucide.Redo2(), "重做 (Ctrl+Y)", components.ButtonGhost).
							Disabled(!ld.CanRedo()).
							OnClick(func() {
								a.redoActiveLiveDoc()
							})
						theme.ApplyTactilePress(redoBtn)
						components.Tooltip(redoBtn, "重做 (Ctrl+Y)")
					}

					if tab.Mode != shell.ModeSource {
						findBtn := components.IconButton(lucide.Search(), "页内查找 (Ctrl+F)", components.ButtonGhost).
							Style(style.Dynamic(func() style.Attr {
								if findOpen.Get() {
									return style.Background(tok.AccentSoftBg)
								}
								return style.Attr{}
							})).
							OnClick(func() {
								findOpen.Set(!findOpen.Peek())
							})
						_ = findBtn
					} else {
						srcFindBtn := components.IconButton(lucide.Search(), "源码查找 (Ctrl+F)", components.ButtonGhost).
							OnClick(func() {
								if a.liveEditors != nil {
									if srcEd := a.liveEditors[pane.ID+"|"+tab.ID+"|"+tab.FilePath]; srcEd != nil {
										srcEd.Run(editor.Find)
									}
								}
							})
						_ = srcFindBtn
					}

					if !mobileLayout && tab.Mode == shell.ModeEdit && !isSealed {
						ftbBtn := components.IconButton(lucide.Type(), "排版工具栏", components.ButtonGhost).
							Key("doc-ftb-toggle").
							Style(style.Dynamic(func() style.Attr {
								if ftbOpen.Get() {
									return style.Background(tok.AccentSoftBg)
								}
								return style.Attr{}
							})).
							OnClick(func() {
								ftbOpen.Set(!ftbOpen.Peek())
							})
						components.Tooltip(ftbBtn, "排版工具栏（/ 可快速插入模块）")
					}

					if lv != nil && lv.HasTimers() && (tab.Mode == shell.ModeEdit || tab.Mode == shell.ModeLab) {
						tlBtn := components.IconButton(lucide.Clock(), "时间轴", components.ButtonGhost).
							Key("doc-tl-toggle").
							Style(style.Dynamic(func() style.Attr {
								if lv.TimelineOpen() {
									return style.Background(tok.AccentSoftBg)
								}
								return style.Attr{}
							})).
							OnClick(func() {
								lv.ToggleTimeline()
								a.invalidateUI()
							})
						components.Tooltip(tlBtn, "时间轴")
					}

					moreBtn := components.IconButton(lucide.Ellipsis(), "更多文档操作", components.ButtonGhost)
					kit.PopoverMenuButton(moreBtn, func(m *ui.Menu) {
						var curView *asterdoc.View
						if a.liveViews != nil {
							curView = a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]
						}
						if curView != nil && (tab.Mode == shell.ModeEdit || tab.Mode == shell.ModeLab) {
							m.Submenu("视图密度", func(sub *ui.Menu) {
								curZoom := curView.SemanticZoom()
								for _, opt := range []struct {
									tab   int
									label string
								}{
									{0, "概览"},
									{1, "聚焦"},
									{2, "全文"},
								} {
									opt := opt
									sub.Item(opt.label).Radio(curZoom == opt.tab).OnClick(func() {
										curView.SetSemanticZoom(opt.tab)
										a.invalidateUI()
									})
								}
							})
						}
						if ld.Parsed != nil {
							m.Submenu("导出", func(sub *ui.Menu) {
								sub.Item("PDF 执行单…").OnClick(func() {
									a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, ld.Parsed)
								})
								sub.Item("Word 报告 (.docx)…").OnClick(func() {
									if err := a.exportDocumentDocx(tab.FilePath, ld.Parsed); err != nil {
										if a.shell != nil {
											a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出 Word 失败：" + err.Error()})
										} else {
											addPageToast("导出 Word 失败："+err.Error(), "warning")
										}
									}
								})
								sub.Item("Markdown (.md)…").OnClick(func() {
									var selRun *asterdoc.ScientificRun
									if tab.Mode == shell.ModeReview {
										selRun = a.selectedReviewRunForDesign(tab.FilePath)
									}
									if err := a.exportDocumentMarkdown(tab.FilePath, ld.Parsed, selRun); err != nil {
										if a.shell != nil {
											a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出 Markdown 失败：" + err.Error()})
										} else {
											addPageToast("导出 Markdown 失败："+err.Error(), "warning")
										}
									}
								})
								sub.Item("Excel (.xlsx)…").OnClick(func() {
									a.runPaletteActionErrorToast("导出 Excel", a.exportActiveDocXLSX())
								})
								sub.Item("GraphPad Prism (.pzfx)…").OnClick(func() {
									a.runPaletteActionErrorToast("导出 Prism", a.exportActiveDocPZFX())
								})
								sub.Item("Tidy CSV…").OnClick(func() {
									if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, ""); err != nil {
										addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
									}
								})
								sub.Item("完整项目包 (.asterbundle)…").OnClick(func() {
									a.runPaletteActionErrorToast("导出项目包", a.exportActiveDocBundle())
								})
								sub.Item("RO-Crate 归档 (.eln)…").OnClick(func() {
									a.runPaletteActionErrorToast("导出 RO-Crate 归档", a.exportActiveDocELN())
								})
							})
						}
						m.Submenu("导入", func(sub *ui.Menu) {
							if !isSealed {
								sub.Item("酶标仪矩阵 (CSV / XLSX)…").OnClick(func() {
									if err := a.importPlateDataIntoDoc(tab.FilePath, ""); err != nil {
										addPageToast("导入仪器数据失败："+err.Error(), "warning")
									}
								})
								sub.Item("Prism (.pzfx)…").OnClick(func() {
									a.runPaletteActionErrorToast("导入 Prism", a.importPZFXAction())
								})
							}
							sub.Item("SOP 文档…").OnClick(func() {
								a.runPaletteActionErrorToast("导入 SOP 文档", a.importSOPAction())
							})
							sub.Item("项目包 (.asterbundle)…").OnClick(func() {
								a.runPaletteActionErrorToast("导入项目包", a.importAsterBundleAction())
							})
						})
						m.Submenu("电子签章", func(sub *ui.Menu) {
							if !isSealed {
								sub.Item("电子签章锁定记录").OnClick(func() {
									a.runPaletteActionErrorToast("电子签章锁定", a.sealActiveDocumentAction())
								})
							}
							sub.Item("校验签名完整性").OnClick(func() {
								a.runPaletteActionErrorToast("签名校验", a.verifyActiveDocumentSealAction())
							})
						})
						m.Separator()
						if ld.Parsed != nil {
							m.Item("分享实验文档…").OnClick(func() {
								if err := a.shareDocument(tab.FilePath, ld.Parsed); err != nil {
									if a.shell != nil {
										a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "分享实验文档失败：" + err.Error()})
									} else {
										addPageToast("分享实验文档失败："+err.Error(), "warning")
									}
								}
							})
						}
						m.Item("另存为模板").OnClick(func() {
							if tpl, err := a.vault.SaveAsTemplate(tab.FilePath, docTitle); err == nil {
								a.refreshVaultTreeAndCalendar()
								addPageToast("已保存为模板："+tpl.Name, "success")
							}
						})
						m.Item("创建副本").OnClick(func() {
							if dup, err := a.vault.DuplicateFile(tab.FilePath, docDate); err == nil {
								a.refreshVaultTreeAndCalendar()
								a.openVaultFileInActivePane(dup.RelPath, dup.Title)
							}
						})
						msLbl := "出版 / 手稿预览"
						if tab.Mode == shell.ModeManuscript {
							msLbl = "返回可视化编辑"
						}
						m.Item(msLbl).OnClick(func() {
							if tab.Mode == shell.ModeManuscript {
								setTabMode(shell.ModeEdit)
								tab.Mode = shell.ModeEdit
							} else {
								setTabMode(shell.ModeManuscript)
								tab.Mode = shell.ModeManuscript
							}
						})
						if !isSealed {
							srcLbl := "查看源码（高级）"
							if tab.Mode == shell.ModeSource {
								srcLbl = "返回可视化编辑"
							}
							m.Item(srcLbl).OnClick(func() {
								if tab.Mode == shell.ModeSource {
									setTabMode(shell.ModeEdit)
									tab.Mode = shell.ModeEdit
								} else {
									setTabMode(shell.ModeSource)
									tab.Mode = shell.ModeSource
								}
							})
						}
						m.Item("在文件管理器中显示").OnClick(func() {
							a.revealPathInOS(tab.FilePath)
						})
						if !isSealed {
							m.Item("移入回收站").OnClick(func() {
								a.deleteVaultFile(tab.FilePath)
							})
						}
					})
				}).Label("文档工具栏").Style(style.MinWidth(0), style.Shrink(1), style.Gap(float32(tok.Spacing4)), style.Padding(0), style.Align(style.Center))
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
		}

		if isTemplate {
			a.renderTemplatePreviewStrip(tok, tab.FilePath, isTemplateReadOnly, mobileLayout)
		}

		// Native In-Page FindBar (Ctrl+F) + live TextHighlight on document content
		findMatch := a.docFindMatchSignal(pane.ID + ":" + tab.ID)
		docHighlight := &ui.TextHighlight{
			Terms: func() []string {
				if !findOpen.Get() {
					return nil
				}
				q := strings.TrimSpace(findQuery.Get())
				if q == "" {
					return nil
				}
				return []string{q}
			},
			Current: func() int {
				if !findOpen.Get() {
					return -1
				}
				return findMatch.Get()
			},
			Color:        tok.Warning.Alpha(0.28),
			CurrentColor: tok.Warning.Alpha(0.55),
		}
		if tab.Mode != shell.ModeSource {
			ui.Box().Key("doc-findbar-slot:"+pane.ID+":"+tab.ID).Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
				components.FindBar(findOpen, findQuery, func() int {
					q := strings.TrimSpace(findQuery.Get())
					if q == "" {
						return 0
					}
					vc := countVisibleFindMatches(ld.Source, ld.Parsed, q)
					hc := docHighlight.Count()
					if vc > hc {
						return vc
					}
					return hc
				}, findMatch)
				ui.Show(findOpen, func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				})
			})
			ui.Watch(findMatch.Get, func(next, prev int) {
				if !findOpen.Peek() || next == prev {
					return
				}
				targets := collectVisibleFindTargets(ld.Source, ld.Parsed, findQuery.Peek())
				if len(targets) == 0 {
					return
				}
				idx := next % len(targets)
				if idx < 0 {
					idx += len(targets)
				}
				hit := targets[idx]
				if hit.StepID != "" {
					a.scrollToStepID = hit.StepID
				} else if hit.ModuleID != "" && a.liveViews != nil {
					if lv := a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]; lv != nil {
						lv.ScrollToModuleID = hit.ModuleID
					}
				} else if a.liveViews != nil {
					if lv := a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]; lv != nil {
						lv.RequestFocusTailProse()
					}
				}
				a.invalidateUI()
			})
			ui.Watch(findOpen.Get, func(open, _ bool) {
				if !open {
					findMatch.Set(0)
				}
			})
		}

		// 2. Source Mode
		if tab.Mode == shell.ModeSource {
			a.ensureLiveViewsMap()
			srcKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
			srcEd := a.ensureLiveSourceEditorForTab(srcKey, tab.FilePath, ld.Source, tok)
			srcReadOnly := isSealed || isTemplateReadOnly
			srcEd.ReadOnly = srcReadOnly
			bufText := strings.ReplaceAll(srcEd.Buffer.String(), "\r\n", "\n")
			curSource := strings.ReplaceAll(ld.Source, "\r\n", "\n")
			if !srcReadOnly && bufText != curSource {
				a.stageEmergencyDraft(tab.FilePath, bufText, srcEd.Cursor())
				ld.ApplySourceDraft(bufText)
				if strings.ReplaceAll(ld.Source, "\r\n", "\n") == bufText {
					a.liveEditorSynced[srcKey] = bufText
					for ek, sib := range a.liveEditors {
						if ek != srcKey && sib != nil && pipeKeyMatchesRelPath(ek, tab.FilePath) {
							sib.Buffer = editor.NewBuffer(bufText)
							if lang := editor.LanguageFor("design.md"); lang != nil {
								sib.Buffer.SetLanguage(lang)
							}
							sib.DiffBase = editor.NewBuffer(bufText)
							a.liveEditorSynced[ek] = bufText
						}
					}
					if a.vaultIndex != nil {
						a.vaultIndex.UpsertSource(tab.FilePath, ld.Source)
					}
					a.syncOpenLiveViewsForFile(tab.FilePath, ld)
					a.lastCompanionKey = ""
					if a.shell != nil {
						a.shell.BumpDataRevision()
					}
					if ld.ParseErr == nil {
						_, _, _ = a.snapshotDocFile(tab.FilePath, "source-edit", false)
					}
				}
			}
			ui.Column().Key("src-pane:"+pane.ID+":"+tab.ID).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				if ld.ParseErr != nil {
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.DangerBg)).Children(func() {
						ui.Text(ld.ParseErr.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}
				ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Background(tok.CodeBg)).Children(func() {
					editor.View(srcEd).Key("src-ed:"+pane.ID+":"+tab.ID).Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			})
			return
		}

		// 3. Parse failure fallback in Edit/Read (only when resilient parse cannot produce any document tree)
		if ld.Parsed == nil {
			errPadTop := float32(tok.Spacing24)
			if mobileLayout && a.shell != nil {
				errPadTop = max(errPadTop, a.shell.MobileTopReserve()+float32(tok.Spacing24))
			}
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(errPadTop, float32(tok.Spacing24), float32(tok.Spacing24), float32(tok.Spacing24)), style.Gap(float32(tok.Spacing12))).Children(func() {
				errTxt := "文档语法待修复"
				if ld.ParseErr != nil {
					errTxt = ld.ParseErr.Error()
				}
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
					ui.Text(errTxt).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.DangerText))
				})
				components.Button("切换到源码模式修复", components.ButtonSecondary).OnClick(func() {
					setTabMode(shell.ModeSource)
				})
			})
			return
		}

		// 3b. Plan vs Actual Review Mode (read-only comparison against pinned plan_snapshot)
		if tab.Mode == shell.ModeReview {
			a.renderPlanVsActualReviewView(tok, tab, ld, docTitle, docDate, docStatus, applyLiveSource)
			return
		}

		// 3c. Scientific Manuscript Presentation Mode (editorial view + SEH-05 optimistic-concurrency writeback)
		if tab.Mode == shell.ModeManuscript {
			viewKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
			docKey := manuscriptDocKey(viewKey)
			st := a.cachedManuscriptState(viewKey, ld.Source, ld.Parsed)
			isRunLocked := strings.TrimSpace(fm.PlanSnapshot) != "" || strings.TrimSpace(fm.Stage) == "completed"
			st.IsRunLocked = isRunLocked
			st.OnPatchModule = func(cmd manuscript.ModulePatchCommand) error {
				curLD := ld
				if a.docStore != nil && strings.TrimSpace(tab.FilePath) != "" {
					if opened, openErr := a.docStore.Open(tab.FilePath); openErr == nil && opened != nil {
						curLD = opened
					}
				}
				if curLD == nil {
					return fmt.Errorf("当前文档不可用，无法写回")
				}
				currentRev := a.currentManuscriptRevision(docKey, curLD.Source)
				if cmd.BaseRevision != currentRev {
					return fmt.Errorf("%w（请求版本 %d，当前文档版本 %d）", manuscript.ErrRevisionConflict, cmd.BaseRevision, currentRev)
				}
				curFM, _, _ := asterdoc.ScanFrontmatter(curLD.Source)
				if cmd.DocumentID != "" && strings.TrimSpace(curFM.ID) != "" && cmd.DocumentID != strings.TrimSpace(curFM.ID) {
					return fmt.Errorf("%w（文档标识不匹配）", manuscript.ErrRevisionConflict)
				}
				if strings.TrimSpace(curFM.PlanSnapshot) != "" || strings.TrimSpace(curFM.Stage) == "completed" {
					return fmt.Errorf("当前实验已锁定执行快照（plan_snapshot），禁止修改方案参数")
				}
				if curLD.Parsed == nil {
					return fmt.Errorf("当前文档未解析，无法写回")
				}
				patchProps := make(map[string]any, len(cmd.Patches))
				for k, v := range cmd.Patches {
					if k == "id" || k == "kind" || k == "schema" {
						continue
					}
					patchProps[k] = v
				}
				if len(patchProps) == 0 {
					return fmt.Errorf("补丁字段为空，未执行写回")
				}
				next, err := curLD.Parsed.UpdateModule(cmd.ModuleID, patchProps)
				if err != nil {
					foundInline := false
					for _, m := range curLD.Parsed.Modules {
						if m.Kind != "step" {
							continue
						}
						if stepNext, stepErr := asterdoc.UpdateStepBlockInSource(curLD.Source, m.ID, cmd.ModuleID, patchProps); stepErr == nil {
							next = stepNext
							err = nil
							foundInline = true
							break
						}
					}
					if !foundInline {
						return err
					}
				}
				if next != curLD.Source {
					if err := a.commitDocumentEdit(tab.FilePath, next, true); err != nil {
						return err
					}
					st.Revision = a.bumpManuscriptRevision(docKey, next)
					a.syncActiveDocCompanionState(tab.FilePath, curLD.Source, curLD.Parsed)
				}
				return nil
			}
			st.OnUpdateModule = func(moduleID string, props map[string]any) error {
				return st.OnPatchModule(manuscript.ModulePatchCommand{
					DocumentID:   st.DocumentID,
					ModuleID:     moduleID,
					BaseRevision: st.Revision,
					Patches:      props,
				})
			}
			st.OnAssignWells = func(plateID string, wells []string, groupID string) error {
				curLD := ld
				if a.docStore != nil && strings.TrimSpace(tab.FilePath) != "" {
					if opened, openErr := a.docStore.Open(tab.FilePath); openErr == nil && opened != nil {
						curLD = opened
					}
				}
				if curLD == nil {
					return fmt.Errorf("当前文档不可用，无法写回")
				}
				curFM, _, _ := asterdoc.ScanFrontmatter(curLD.Source)
				if strings.TrimSpace(curFM.PlanSnapshot) != "" || strings.TrimSpace(curFM.Stage) == "completed" {
					return fmt.Errorf("当前实验已锁定执行快照（plan_snapshot），禁止修改孔板分组")
				}
				if curLD.Parsed == nil {
					return fmt.Errorf("当前文档未解析，无法写回")
				}
				var targetPlate *asterdoc.Plate
				for i := range curLD.Parsed.Modules {
					if curLD.Parsed.Modules[i].ID == plateID && curLD.Parsed.Modules[i].Plate != nil {
						targetPlate = curLD.Parsed.Modules[i].Plate
						break
					}
				}
				if targetPlate == nil {
					return fmt.Errorf("未找到孔板 %q", plateID)
				}
				wellSet := make(map[string]bool, len(wells))
				for _, w := range wells {
					wellSet[strings.ToUpper(strings.TrimSpace(w))] = true
				}
				groups := map[string][]string{}
				for gid, list := range targetPlate.Groups {
					var kept []string
					for _, w := range list {
						nw := strings.ToUpper(strings.TrimSpace(w))
						if !wellSet[nw] {
							kept = append(kept, nw)
						}
					}
					if len(kept) > 0 {
						groups[gid] = kept
					}
				}
				if groupID != "" {
					for _, w := range wells {
						nw := strings.ToUpper(strings.TrimSpace(w))
						if nw != "" {
							groups[groupID] = append(groups[groupID], nw)
						}
					}
				}
				next, err := curLD.Parsed.UpdatePlate(plateID, groups)
				if err != nil {
					return err
				}
				if next != curLD.Source {
					if err := a.commitDocumentEdit(tab.FilePath, next, true); err != nil {
						return err
					}
					st.Revision = a.bumpManuscriptRevision(docKey, next)
					a.syncActiveDocCompanionState(tab.FilePath, curLD.Source, curLD.Parsed)
				}
				return nil
			}
			if mobileLayout && a.shell != nil {
				ui.Box().Style(
					style.Width(style.Fill),
					style.Grow(1),
					style.MinHeight(0),
					style.Padding(a.shell.MobileTopReserve(), 0, a.shell.MobileBottomReserve(), 0),
				).Children(func() {
					manuscript.View(st)
				})
			} else {
				manuscript.View(st)
			}
			return
		}

		// 4. Unified Edit / Read Document Canvas (Single Source of Truth)
		a.ensureLiveViewsMap()
		a.pruneClosedTabViews()
		doc := ld.Parsed
		viewKey := pane.ID + "|" + tab.ID + "|" + tab.FilePath
		v := a.liveViews[viewKey]
		if v == nil {
			v = &asterdoc.View{
				Registry:    asterdoc.BuiltinRegistry(),
				UnifiedLive: true,
				Allowed:     map[string]bool{asterdoc.PermDocumentEdit: true},
				AsyncDecode: a.windowReady,
				OnAsyncInvalidate: func() {
					if a.shell != nil {
						a.shell.Invalidate()
					}
				},
			}
			a.liveViews[viewKey] = v
		}
		if v.Allowed == nil {
			v.Allowed = map[string]bool{asterdoc.PermDocumentEdit: true}
		}
		v.Doc = doc
		v.DocumentTitle = docTitle
		v.SearchQuery = findQuery.Peek()
		v.BaseDir = a.vault.Root
		if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
			exportDir := filepath.Join(a.vault.Root, "exports")
			v.ExportDir = exportDir
			v.OnSaveExportFile = func(filename string, data []byte) (string, error) {
				name := filepath.Base(strings.TrimSpace(filename))
				if name == "" || name == "." || name == string(filepath.Separator) {
					return "", fmt.Errorf("无效的导出文件名")
				}
				if err := os.MkdirAll(exportDir, 0o755); err != nil {
					return "", err
				}
				target := filepath.Join(exportDir, name)
				if err := os.WriteFile(target, data, 0o644); err != nil {
					return "", err
				}
				return target, nil
			}
		} else {
			v.ExportDir = ""
			v.OnSaveExportFile = nil
		}
		v.MobileCompact = mobileLayout
		v.AltHoverPreviewQuery = a.altHoverPreviewQuery
		if a.shell != nil {
			v.DefaultPlateFormat = a.shell.DefaultPlateFormat
			v.DefaultExcessPct = a.shell.DefaultExcessPct
		}
		if a.scrollToStepID != "" && pane.ID == a.shell.ActivePaneID {
			v.ScrollToStepID = a.scrollToStepID
			a.scrollToStepID = ""
		}
		v.PantryLocationMap = a.buildPantryLocationMap()
		v.PantryCompletionItems = a.buildPantryMentionItems()
		v.MaterialsPantryProvider = a.buildMaterialsPantrySnapshot
		v.OnCloseMobileMaterials = func() {
			if a.shell != nil {
				a.shell.MobileMaterialsOpen = false
			}
			a.invalidateUI()
		}
		v.ShellPrepPadOpen = func() bool {
			return a.shell != nil && a.shell.PrepPadIsOpen()
		}
		v.OnOpenShellPrepPad = func() {
			if a.shell != nil {
				a.shell.PrepPadBoundRelPath = tab.FilePath
				a.shell.SetPrepPadOpen(true)
				a.invalidateUI()
			}
		}
		v.OnOpenVaultLink = func(relPath string) {
			resolved := strings.TrimSpace(relPath)
			trimNoteSuffix := func(s string) string {
				low := strings.ToLower(s)
				switch {
				case strings.HasSuffix(low, ".md"):
					return s[:len(s)-len(".md")]
				case strings.HasSuffix(low, ".asterml"):
					return s[:len(s)-len(".asterml")]
				default:
					return s
				}
			}
			if a.shell != nil && resolved != "" {
				resolvedNoExt := trimNoteSuffix(resolved)
				for _, f := range a.shell.VaultFiles {
					if f.RelPath == resolved {
						resolved = f.RelPath
						break
					}
					noExt := trimNoteSuffix(f.RelPath)
					base := trimNoteSuffix(filepath.Base(f.RelPath))
					if noExt == resolved || noExt == resolvedNoExt || base == resolved || base == resolvedNoExt || f.Title == resolved {
						resolved = f.RelPath
						break
					}
				}
			}
			a.openVaultFileInActivePane(resolved, "")
		}
		v.OnOpenPluginURI = func(rawURI string) bool {
			return a.handlePluginURI(rawURI)
		}
		v.OnToggleMode = func() {
			if tab.Mode == shell.ModeLab {
				setTabMode(shell.ModeEdit)
			} else {
				setTabMode(shell.ModeLab)
			}
		}
		nextLabMode := !isTemplate && tab.Mode == shell.ModeLab
		if v.LabMode != nextLabMode {
			v.ClearLiveFocus()
		}
		if isSealed || isTemplateReadOnly {
			v.Mode = asterdoc.ModeProtocol
			v.LabMode = false
			v.ReadOnly = true
			v.Allowed = map[string]bool{}
		} else if nextLabMode {
			v.Mode = asterdoc.ModeProtocol
			v.LabMode = true
			v.ReadOnly = false // Reserved execution slots & blank note areas stay interactive in Lab Mode!
			v.Allowed = map[string]bool{asterdoc.PermDocumentEdit: true}
		} else {
			v.Mode = asterdoc.ModeDesign
			v.LabMode = false
			v.ReadOnly = false
			v.Allowed = map[string]bool{asterdoc.PermDocumentEdit: true}
		}
		a.syncViewActiveSelection(viewKey, tab.FilePath, v, doc)
		// Wire unified Semantic Command Bus (astercmd) for Slash menus, `+` buttons, and well photo linking
		cmdMode := astercmd.ModeEdit
		if v.LabMode {
			cmdMode = astercmd.ModeLab
		}
		regEntries := astercmd.DefaultRegistry().SlashEntries("top_level", cmdMode)
		slashItems := make([]asterdoc.SlashCommandItem, 0, len(regEntries)+1)
		hasStepSlash := false
		for _, re := range regEntries {
			if re.CommandID == "step.create" || strings.TrimSpace(re.Slash) == "/step" {
				hasStepSlash = true
			}
			slashItems = append(slashItems, asterdoc.SlashCommandItem{
				CommandID:   re.CommandID,
				Label:       re.Label,
				Detail:      re.Detail,
				Slash:       re.Slash,
				Kind:        re.Kind,
				Preset:      re.Preset,
				SearchTerms: re.SearchTerms,
			})
		}
		if !hasStepSlash {
			slashItems = append([]asterdoc.SlashCommandItem{asterdoc.DefaultStepSlashItem()}, slashItems...)
		}
		v.ShowAdvancedPrimitives = false
		v.SlashItems = asterdoc.FilterScientificSlashItems(slashItems)
		if a.shell != nil {
			var targets []string
			for _, f := range a.shell.VaultFiles {
				targets = append(targets, f.RelPath)
			}
			v.VaultCompletionTargets = targets
		}
		runSlashCmd := func(item asterdoc.SlashCommandItem, stepID string, insertOffset int) {
			if isSealed {
				return
			}
			if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			if item.CommandID == "asset.embed" {
				paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent: mygo.FocusedWindow(),
					Title:  "选择要嵌入的图片或实验附件",
				})
				if pErr != nil || len(paths) == 0 {
					return
				}
				refPath := paths[0]
				if a.shell == nil || a.shell.AutoArchiveAssets {
					if rel, impErr := a.vault.ImportAssetFile(paths[0]); impErr == nil {
						refPath = rel
					}
				}
				res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
					Mode: cmdMode,
					Operations: []astercmd.Operation{{
						CommandID: "asset.embed",
						Args:      map[string]any{"asset": refPath, "at_offset": insertOffset},
					}},
				})
				if res.OK {
					applyLiveSource(res.NextSource)
					v.Doc = ld.Parsed
					v.Invalidate()
				}
				return
			}
			if item.CommandID == "plate.create" && item.Preset == "heatmap" && ld.Parsed != nil {
				for _, m := range ld.Parsed.Modules {
					if m.Kind == "plate" {
						addPageToast("已存在孔板，读数热图为同一孔板的图层，无需新建孔板", "info")
						v.Invalidate()
						return
					}
				}
			}
			if item.CommandID == "step.create" && (item.Preset == "" || item.Preset == "blank") {
				prevDoc := ld.Parsed
				if nextSrc, _, insErr := asterdoc.InsertNewHeadingStepInSource(ld.Source, insertOffset, ""); insErr == nil {
					applyLiveSource(nextSrc)
					v.Doc = ld.Parsed
					v.RequestFocusNewStepBody(prevDoc, nextSrc, insertOffset)
					v.Invalidate()
					return
				}
			}
			args := map[string]any{}
			if stepID != "" && item.CommandID != "step.create" {
				args["step_id"] = stepID
			} else if insertOffset >= 0 {
				args["at_offset"] = insertOffset
			}
			op := astercmd.Operation{CommandID: item.CommandID, Args: args}
			var insertDirectives map[string]string
			if item.CommandID == "block.insert" && item.Preset == "" && item.Kind != "" {
				if plan, ok := resolveRegistryInsertPlan(item.Kind); ok {
					for k, val := range args {
						plan.Op.Args[k] = val
					}
					op = plan.Op
					insertDirectives = plan.Directives
				}
			}
			if op.CommandID == "block.insert" && item.CommandID == "block.insert" {
				if _, hasKind := op.Args["kind"]; !hasKind && item.Kind != "" {
					op.Args["kind"] = item.Kind
				}
				if _, hasPreset := op.Args["preset"]; !hasPreset && item.Preset != "" {
					op.Args["preset"] = item.Preset
				}
			}
			if item.Preset != "" && (op.CommandID == "step.create" || op.CommandID == "plate.create") {
				if _, hasPreset := op.Args["preset"]; !hasPreset {
					op.Args["preset"] = item.Preset
				}
			}
			if op.CommandID == "doc.append_note" {
				op.Args["text"] = "现场记录："
			}
			res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
				Mode:        cmdMode,
				PlateFormat: v.DefaultPlateFormat,
				ExcessPct:   v.DefaultExcessPct,
				Operations:  []astercmd.Operation{op},
			})
			if res.OK {
				nextSrc := res.NextSource
				insertedID := ""
				if len(res.AffectedIDs) > 0 {
					insertedID = res.AffectedIDs[0]
				}
				if len(insertDirectives) > 0 && insertedID != "" {
					nextSrc = applyInsertDirectives(nextSrc, insertedID, insertDirectives)
				}
				if op.CommandID != "step.create" && op.CommandID != "doc.append_note" {
					nextSrc = v.RequestFocusAfterInsertedBlock(nextSrc, insertedID, insertOffset)
				} else if stepID == "" {
					v.RequestFocusTailProse()
				}
				applyLiveSource(nextSrc)
				v.Doc = ld.Parsed
				v.Invalidate()
			} else if res.Error != nil {
				addPageToast(res.Error.Message, "warning")
			}
		}
		v.OnExecuteSlash = runSlashCmd
		v.OnInspectModule = func(moduleID, kind string) {
			a.openLiveModuleInspector(tab.FilePath, ld, v, moduleID, kind, isSealed, applyLiveSource)
		}
		v.OnDocUndo = func() bool {
			a.undoActiveLiveDoc()
			return true
		}
		v.OnDocRedo = func() bool {
			a.redoActiveLiveDoc()
			return true
		}
		v.OnAttachPhotoToWell = func(plateID string, wells []string) {
			if isSealed {
				return
			}
			if plateID != "" {
				a.setDocActiveSelection(tab.FilePath, plateID)
			}
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  fmt.Sprintf("为 %s (%s) 选择实验照片", plateID, strings.Join(wells, ",")),
			})
			if pErr != nil || len(paths) == 0 {
				return
			}
			refPath := paths[0]
			if a.shell == nil || a.shell.AutoArchiveAssets {
				if rel, impErr := a.vault.ImportAssetFile(paths[0]); impErr == nil {
					refPath = rel
				}
			}
			targetSpec := fmt.Sprintf("@%s:%s", plateID, strings.Join(wells, ","))
			res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
				Mode: cmdMode,
				Operations: []astercmd.Operation{{
					CommandID: "asset.embed",
					Args: map[string]any{
						"asset":   refPath,
						"targets": []string{targetSpec},
						"role":    "obs",
					},
				}},
			})
			if res.OK {
				applyLiveSource(res.NextSource)
				v.Doc = ld.Parsed
				v.Invalidate()
				addPageToast(fmt.Sprintf("已关联照片到 %s", targetSpec), "success")
			}
		}
		v.OnChange = func(nextSrc string) {
			if v.LabMode && nextSrc != ld.Source {
				// Pin original pre-mutation source and promote stage on first real Lab action.
				base, err := a.ensureExecutionStartedAndPinned(tab.FilePath, ld.Source)
				if err != nil {
					if a.shell != nil {
						a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
					}
					return
				}
				baseFM, _, _ := asterdoc.ScanFrontmatter(base)
				curFM, _, _ := asterdoc.ScanFrontmatter(nextSrc)
				if strings.TrimSpace(curFM.PlanSnapshot) == "" && strings.TrimSpace(baseFM.PlanSnapshot) != "" {
					nextSrc = asterdoc.SetFrontmatterPlanSnapshot(nextSrc, baseFM.PlanSnapshot)
				}
				if (curFM.Stage == "" || curFM.Stage == "planned") && baseFM.Stage == "in_progress" {
					nextSrc = asterdoc.SetFrontmatterMetadata(nextSrc, "", curFM.ScheduledDate, "in_progress")
				}
			}
			applyLiveSource(nextSrc)
			v.Doc = ld.Parsed
		}
		v.OnLiveProseChange = func(nextSrc string) {
			if isSealed {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "记录已锁定，只读状态下不可修改"})
				}
				return
			}
			if isTemplateReadOnly {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "模板处于只读预览，点击「编辑母版」后方可修改"})
				}
				return
			}
			if v.LabMode && nextSrc != ld.Source {
				base, err := a.ensureExecutionStartedAndPinned(tab.FilePath, ld.Source)
				if err != nil {
					if a.shell != nil {
						a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
					}
					return
				}
				baseFM, _, _ := asterdoc.ScanFrontmatter(base)
				curFM, _, _ := asterdoc.ScanFrontmatter(nextSrc)
				if strings.TrimSpace(curFM.PlanSnapshot) == "" && strings.TrimSpace(baseFM.PlanSnapshot) != "" {
					nextSrc = asterdoc.SetFrontmatterPlanSnapshot(nextSrc, baseFM.PlanSnapshot)
				}
				if (curFM.Stage == "" || curFM.Stage == "planned") && baseFM.Stage == "in_progress" {
					nextSrc = asterdoc.SetFrontmatterMetadata(nextSrc, "", curFM.ScheduledDate, "in_progress")
				}
			}
			if nextSrc == ld.Source {
				return
			}
			_ = a.commitLiveProseEdit(tab.FilePath, nextSrc, v)
		}
		v.OnAppendStepObservation = func(stepID, kind, content string) {
			if isSealed {
				return
			}
			if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			if err := a.appendStepObservation(tab.FilePath, stepID, kind, content); err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "记录观察失败：" + err.Error()})
				}
				return
			}
			if latest, err := a.docStore.Open(tab.FilePath); err == nil && latest != nil {
				v.Doc = latest.Parsed
				v.SyncDocEngineSource(latest.Source)
				v.Invalidate()
				a.syncActiveDocCompanionState(tab.FilePath, latest.Source, latest.Parsed)
			}
			a.invalidateUI()
		}
		v.OnSetStepStatus = func(stepID string, status asterdoc.StepStatus) {
			if isSealed {
				return
			}
			if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			if err := a.setStepStatus(tab.FilePath, stepID, status); err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "更新步骤状态失败：" + err.Error()})
				}
				return
			}
			if latest, err := a.docStore.Open(tab.FilePath); err == nil && latest != nil {
				v.Doc = latest.Parsed
				v.SyncDocEngineSource(latest.Source)
				v.Invalidate()
				a.syncActiveDocCompanionState(tab.FilePath, latest.Source, latest.Parsed)
			}
			a.invalidateUI()
		}
		v.OnInsertStepBlock = func(stepID string, afterIdx int, block map[string]any) {
			if isSealed {
				return
			}
			if bid := strings.TrimSpace(fmt.Sprint(block["id"])); bid != "" && bid != "<nil>" {
				a.setDocActiveSelection(tab.FilePath, bid)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			if next, err := asterdoc.InsertStepBlockInSource(ld.Source, stepID, afterIdx, block); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnUpdateStepBlock = func(stepID, blockID string, props map[string]any) {
			if isSealed {
				return
			}
			if blockID != "" {
				a.setDocActiveSelection(tab.FilePath, blockID)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			if next, err := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, props); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnRemoveStepBlock = func(stepID, blockID string) {
			if isSealed {
				return
			}
			if next, err := asterdoc.RemoveStepBlockInSource(ld.Source, stepID, blockID); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnDuplicateBlock = func(stepID, blockID string) {
			if isSealed {
				return
			}
			if next, err := asterdoc.DuplicateStepBlockInSource(ld.Source, stepID, blockID); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnMoveStepBlock = func(stepID, blockID, dir string) {
			if isSealed {
				return
			}
			if next, err := asterdoc.MoveStepBlockInSource(ld.Source, stepID, blockID, dir); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnMoveStepBlockIndex = func(stepID, blockID string, toIndex int) {
			if isSealed {
				return
			}
			if next, err := asterdoc.MoveStepBlockToIndex(ld.Source, stepID, blockID, toIndex); err == nil {
				applyLiveSource(next)
			}
		}
		v.OnImportAssetBytes = func(data []byte, origName string) (string, error) {
			if isSealed {
				return "", errors.New("记录已锁定，只读状态下不可导入附件")
			}
			return a.vault.ImportAssetBytes(data, origName)
		}
		v.ExternalAttachmentStore = a.vault
		v.OnStoreExternalAttachment = func(filename string, data []byte) (asterdoc.ExternalAttachmentRef, error) {
			if isSealed {
				return asterdoc.ExternalAttachmentRef{}, errors.New("记录已锁定，只读状态下不可写入外部附件")
			}
			return a.vault.StoreExternalAttachment(data, filename, "application/octet-stream")
		}
		v.OnReadExternalAttachment = func(ref asterdoc.ExternalAttachmentRef) ([]byte, error) {
			return a.vault.ReadAndVerifyExternalAttachment(ref)
		}
		v.OnImportPlateMatrixFile = func(targetTableID string) {
			if isSealed {
				return
			}
			if targetTableID != "" {
				a.setDocActiveSelection(tab.FilePath, targetTableID)
			}
			if err := a.importPlateDataIntoDoc(tab.FilePath, targetTableID); err != nil {
				addPageToast("导入仪器数据失败："+err.Error(), "warning")
			}
		}
		v.OnExportTidyCSV = func(onlyTableID string) {
			if onlyTableID != "" {
				a.setDocActiveSelection(tab.FilePath, onlyTableID)
			}
			if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, onlyTableID); err != nil {
				addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
			}
		}
		attachFilesToBlock := func(stepID, blockID, wellID string, paths []string) {
			if isSealed || len(paths) == 0 {
				return
			}
			if blockID != "" {
				a.setDocActiveSelection(tab.FilePath, blockID)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			entries := make([]attachedFileEntry, 0, len(paths))
			for _, picked := range paths {
				if strings.TrimSpace(picked) == "" {
					continue
				}
				refPath := picked
				if a.shell == nil || a.shell.AutoArchiveAssets {
					if rel, impErr := a.vault.ImportAssetFile(picked); impErr == nil {
						refPath = rel
					}
				}
				var sumHex string
				var sizeBytes int64
				if rawBytes, rErr := os.ReadFile(picked); rErr == nil {
					h := sha256.Sum256(rawBytes)
					sumHex = hex.EncodeToString(h[:])
					sizeBytes = int64(len(rawBytes))
				}
				entries = append(entries, attachedFileEntry{
					OrigName:  filepath.Base(picked),
					RefPath:   refPath,
					SHA256:    sumHex,
					SizeBytes: sizeBytes,
				})
			}
			if len(entries) == 0 {
				return
			}
			patch, ok := applyAttachmentFilesToBlock(ld.Parsed, stepID, blockID, wellID, entries)
			if !ok {
				return
			}
			if stepID != "" {
				if next, uErr := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, patch); uErr == nil {
					applyLiveSource(next)
				}
			} else if ld.Parsed != nil {
				if next, uErr := ld.Parsed.UpdateModule(blockID, patch); uErr == nil {
					applyLiveSource(next)
				}
			}
		}
		v.OnPickAttachmentFile = func(stepID, blockID string) {
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  "选择实验照片或原始附件",
			})
			if pErr == nil && len(paths) > 0 {
				attachFilesToBlock(stepID, blockID, "", paths)
			}
		}
		v.OnPickAttachmentForWell = func(stepID, blockID, wellID string) {
			title := "选择实验照片或原始附件"
			if wellID != "" {
				title = fmt.Sprintf("为 %s 选择实验照片或附件", wellID)
			}
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  title,
			})
			if pErr == nil && len(paths) > 0 {
				attachFilesToBlock(stepID, blockID, wellID, paths)
			}
		}
		v.OnAttachFilesForWell = func(stepID, blockID, wellID string, paths []string) {
			attachFilesToBlock(stepID, blockID, wellID, paths)
		}
		v.OnPickFigureFile = func(stepID, blockID string) {
			if isSealed {
				return
			}
			if blockID != "" {
				a.setDocActiveSelection(tab.FilePath, blockID)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			paths, pErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent: mygo.FocusedWindow(),
				Title:  "选择示意图或照片（PNG / JPG / SVG）",
			})
			if pErr != nil || len(paths) == 0 {
				return
			}
			picked := paths[0]
			refPath := picked
			if a.shell == nil || a.shell.AutoArchiveAssets {
				if rel, impErr := a.vault.ImportAssetFile(picked); impErr == nil {
					refPath = rel
				}
			}
			props := map[string]any{"src": refPath}
			if strings.EqualFold(filepath.Ext(picked), ".svg") {
				if raw, rErr := os.ReadFile(picked); rErr == nil && strings.Contains(string(raw), "<svg") {
					props["svg"] = string(raw)
				}
			}
			if stepID == "" && ld.Parsed != nil {
				if next, uErr := ld.Parsed.UpdateModule(blockID, props); uErr == nil {
					applyLiveSource(next)
				}
			} else if next, uErr := asterdoc.UpdateStepBlockInSource(ld.Source, stepID, blockID, props); uErr == nil {
				applyLiveSource(next)
			}
		}
		v.OnPickFigureFromGallery = func(stepID, blockID string) {
			if isSealed {
				return
			}
			if blockID != "" {
				a.setDocActiveSelection(tab.FilePath, blockID)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			a.openLabGalleryPicker(func(relAsset, labID string) {
				if isSealed || strings.TrimSpace(relAsset) == "" {
					return
				}
				props := map[string]any{"src": relAsset}
				if strings.TrimSpace(labID) != "" {
					props["lab_photo_id"] = strings.TrimSpace(labID)
				}
				curSrc := ld.Source
				curParsed := ld.Parsed
				if a.docStore != nil {
					if latest, err := a.docStore.Open(tab.FilePath); err == nil && latest != nil {
						curSrc = latest.Source
						curParsed = latest.Parsed
					}
				}
				if stepID == "" && curParsed != nil {
					if next, uErr := curParsed.UpdateModule(blockID, props); uErr == nil {
						applyLiveSource(next)
						return
					}
				}
				if next, uErr := asterdoc.UpdateStepBlockInSource(curSrc, stepID, blockID, props); uErr == nil {
					applyLiveSource(next)
				}
			})
		}
		v.OnIngestDroppedFile = func(stepID, filePath string) {
			if isSealed || strings.TrimSpace(filePath) == "" {
				return
			}
			st, sErr := os.Stat(filePath)
			if sErr != nil || st.IsDir() {
				addPageToast("无法读取拖入的文件", "warning")
				return
			}
			const maxDropBytes = 32 << 20
			if st.Size() > maxDropBytes {
				addPageToast("文件超过 32 MiB 限制，未导入", "warning")
				return
			}
			raw, rErr := os.ReadFile(filePath)
			if rErr != nil {
				addPageToast("读取文件失败："+rErr.Error(), "warning")
				return
			}
			baseName := filepath.Base(filePath)
			dec := labio.ClassifyAndIngestFile(baseName, raw)
			importAsset := func() string {
				if a.vault != nil && (a.shell == nil || a.shell.AutoArchiveAssets) {
					if rel, impErr := a.vault.ImportAssetFile(filePath); impErr == nil {
						return rel
					}
				}
				return filePath
			}
			curSrc := ld.Source
			curDoc := ld.Parsed
			if a.docStore != nil {
				if latest, err := a.docStore.Open(tab.FilePath); err == nil && latest != nil {
					curSrc = latest.Source
					curDoc = latest.Parsed
				}
			}
			switch dec.Kind {
			case labio.IngestImage:
				relPath := importAsset()
				a.registerBoothPhotoSidecar(relPath, dec.RawSHA256, tab.FilePath, stepID)
				alt := strings.TrimSuffix(baseName, filepath.Ext(baseName))
				if alt == "" {
					alt = baseName
				}
				next := insertMarkdownLineInStepOrDoc(curSrc, curDoc, stepID, fmt.Sprintf("![%s](%s)", alt, relPath))
				applyLiveSource(next)
				addPageToast("已插入随手拍图片："+baseName, "success")
			case labio.IngestPlateReader, labio.IngestQPCRResults:
				relPath := importAsset()
				blk := buildRawIngestDataTableBlock(dec, baseName, relPath)
				var next string
				var insErr error
				if stepID != "" {
					next, insErr = asterdoc.InsertStepBlockInSource(curSrc, stepID, -1, blk)
				} else {
					insErr = errors.New("top-level")
				}
				if insErr != nil {
					insertAt := -1
					if stepID != "" {
						if tree := asterdoc.ParseStepTree(curSrc, curDoc); tree != nil {
							for _, sn := range tree.Flat {
								if sn != nil && sn.ID == stepID {
									insertAt = sn.ScopeEnd
									break
								}
							}
						}
					}
					next, _, insErr = asterdoc.InsertTopLevelModuleInSource(curSrc, insertAt, blk)
				}
				if insErr != nil {
					addPageToast("导入原始数据表失败："+insErr.Error(), "warning")
					return
				}
				applyLiveSource(next)
				brand := firstNonEmpty(strings.TrimSpace(dec.InstrumentBrand), "仪器")
				addPageToast(fmt.Sprintf("已按 %s 原始格式导入数据表", brand), "success")
			case labio.IngestReagentDatasheet:
				relPath := importAsset()
				next := insertMarkdownLineInStepOrDoc(curSrc, curDoc, stepID, fmt.Sprintf("[%s](%s)", baseName, relPath))
				applyLiveSource(next)
				addPageToast("已附加说明书；也可拖入「新建试剂」自动填表", "info")
			default:
				relPath := importAsset()
				next := insertMarkdownLineInStepOrDoc(curSrc, curDoc, stepID, fmt.Sprintf("[%s](%s)", baseName, relPath))
				applyLiveSource(next)
				addPageToast("已附加文件："+baseName, "success")
			}
		}
		v.OnCopyImage = func(pngBytes []byte) error {
			if len(pngBytes) == 0 {
				return nil
			}
			return mygo.Clipboard.WriteImage(pngBytes)
		}
		v.OnSavePlateExport = func(defaultName, format string, data []byte) error {
			if len(data) == 0 {
				return nil
			}
			title := "导出组件文件"
			switch format {
			case "csv":
				title = "导出孔板 CSV 布局"
			case "png":
				title = "导出组件 PNG 图像"
			case "svg":
				title = "导出组件 SVG 矢量图"
			case "md":
				title = "导出组件 Markdown"
			}
			path, sErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      mygo.FocusedWindow(),
				Title:       title,
				DefaultPath: defaultName,
			})
			if sErr == nil && path != "" {
				if wErr := os.WriteFile(path, data, 0o644); wErr != nil {
					return wErr
				}
				addPageToast("已导出："+filepath.Base(path), "success")
			}
			return nil
		}
		buildCapsuleInfo := func(codeOrName string) (asterdoc.ReagentCapsuleInfo, bool) {
			if a.tools == nil || len(a.tools.Pantry.Items) == 0 {
				return asterdoc.ReagentCapsuleInfo{}, false
			}
			key := strings.TrimSpace(codeOrName)
			if key == "" {
				return asterdoc.ReagentCapsuleInfo{}, false
			}
			a.tools.EnsurePantryMetaLoaded()
			for _, it := range a.tools.Pantry.Items {
				if !strings.EqualFold(it.ID, key) && !strings.EqualFold(it.LabelCode, key) && !strings.EqualFold(it.Name, key) {
					continue
				}
				meta := a.tools.MetaForPantryItem(it)
				loc := a.tools.FormatPantryDisplayLocation(it)
				if loc == "" {
					loc = it.Location
				}
				initial := meta.RemainingQty
				var sumOut float64
				var sumIn float64
				for _, tx := range meta.StockLedger {
					if tx.Delta < 0 {
						sumOut += -tx.Delta
					} else if tx.Delta > 0 {
						sumIn += tx.Delta
					}
				}
				if sumOut > 0 {
					initial = meta.RemainingQty + sumOut
				}
				if sumIn > initial {
					initial = sumIn
				}
				info := asterdoc.ReagentCapsuleInfo{
					ID:           it.ID,
					Name:         it.Name,
					LabelCode:    it.LabelCode,
					CatalogNo:    meta.CatalogNo,
					ProductURL:   meta.ProductURL,
					Notes:        meta.Notes,
					Location:     loc,
					ExpiresOn:    it.ExpiresOn,
					RemainingQty: meta.RemainingQty,
					InitialQty:   initial,
					QtyUnit:      meta.QtyUnit,
					LowStockThr:  meta.LowStockThreshold,
					Status:       it.Status,
					Operator:     meta.Operator,
					BoxSlot:      meta.BoxSlot,
					BoxSlots:     tools.ItemBoxSlots(meta),
				}
				if meta.BoxID != "" {
					for _, bx := range a.tools.PantryBoxes {
						if bx.ID == meta.BoxID {
							info.HasBox = true
							info.BoxRows = bx.Rows
							info.BoxCols = bx.Cols
							break
						}
					}
				}
				return info, true
			}
			return asterdoc.ReagentCapsuleInfo{}, false
		}
		v.LookupPantryReagent = buildCapsuleInfo
		v.LookupVivariumCage = func(codeOrID string) (asterdoc.CageHoverInfo, bool) {
			needle := strings.TrimSpace(codeOrID)
			if needle == "" || a.vault == nil {
				return asterdoc.CageHoverInfo{}, false
			}
			cages, err := a.loadVivarium()
			if err != nil {
				return asterdoc.CageHoverInfo{}, false
			}
			for _, cg := range cages {
				if strings.EqualFold(strings.TrimSpace(cg.ID), needle) || strings.EqualFold(strings.TrimSpace(cg.CageCode), needle) {
					loc := strings.TrimSpace(strings.Join([]string{strings.TrimSpace(cg.Room), strings.TrimSpace(cg.RackPos)}, " · "))
					loc = strings.Trim(loc, " ·")
					var spark []float64
					for _, wl := range cg.WeightHistory {
						if wl.WeightG > 0 {
							spark = append(spark, wl.WeightG)
						}
					}
					if len(spark) > 10 {
						spark = spark[len(spark)-10:]
					}
					latest := cg.WeightG
					if len(spark) > 0 {
						latest = spark[len(spark)-1]
					}
					return asterdoc.CageHoverInfo{
						Code:          cg.CageCode,
						Species:       string(cg.Species),
						Strain:        cg.Strain,
						Count:         cg.MaleCount + cg.FemaleCount,
						Location:      loc,
						LatestWeightG: latest,
						WeightSpark:   spark,
					}, true
				}
			}
			return asterdoc.CageHoverInfo{}, false
		}
		v.OnDeductPantryReagent = func(codeOrID string, delta float64, unit, operator, note string) (asterdoc.ReagentCapsuleInfo, error) {
			if a.tools == nil {
				a.tools = a.newToolsWorkspace()
			}
			a.tools.EnsurePantryMetaLoaded()
			key := strings.TrimSpace(codeOrID)
			for _, it := range a.tools.Pantry.Items {
				if !strings.EqualFold(it.ID, key) && !strings.EqualFold(it.LabelCode, key) && !strings.EqualFold(it.Name, key) {
					continue
				}
				meta := a.tools.PantryMeta[it.ID]
				if strings.TrimSpace(meta.QtyUnit) == "" && strings.TrimSpace(unit) != "" {
					meta.QtyUnit = strings.TrimSpace(unit)
				}
				if strings.TrimSpace(operator) != "" {
					meta.Operator = strings.TrimSpace(operator)
				}
				txNote := strings.TrimSpace(note)
				if operator != "" {
					txNote = strings.TrimSpace(operator + " · " + txNote)
				}
				reagent.ApplyTransaction(&meta.RemainingQty, &meta.StockLedger, reagent.StockTx{
					Kind:          reagent.TxOut,
					Delta:         -math.Abs(delta),
					Unit:          meta.QtyUnit,
					ExperimentRef: tab.FilePath,
					Note:          txNote,
				})
				a.tools.PantryMeta[it.ID] = meta
				if err := a.savePantryMeta(a.tools.PantryMeta); err != nil {
					return asterdoc.ReagentCapsuleInfo{}, err
				}
				if a.vault != nil && a.vault.Root != "" {
					_, a.lastPantrySig = computeVaultDiskSignatures(a.vault.Root)
				}
				a.syncPantryAndVivariumToShell()
				updated, _ := buildCapsuleInfo(it.ID)
				return updated, nil
			}
			return asterdoc.ReagentCapsuleInfo{}, fmt.Errorf("未在试剂库中找到 %s", key)
		}
		v.OnOpenPantryDetail = func(code string) {
			if a.tools == nil {
				a.tools = a.newToolsWorkspace()
			}
			a.tools.LocatePantryItem(code)
			if a.shell != nil {
				a.shell.OpenPantryTab()
			}
		}
		v.OnLocatePantryCode = func(code string) {
			if _, ok := buildCapsuleInfo(code); ok {
				if v.OpenReagentCapsule("", code) {
					return
				}
			}
			if a.tools == nil {
				a.tools = a.newToolsWorkspace()
			}
			a.tools.LocatePantryItem(code)
			if a.shell != nil {
				a.shell.OpenPantryTab()
			}
		}
		v.OnOpenFind = func() {
			findOpen.Set(true)
			a.invalidateUI()
		}
		v.OnTimerAction = func(stepID, blockID, action string) {
			if isSealed {
				return
			}
			if blockID != "" {
				a.setDocActiveSelection(tab.FilePath, blockID)
			} else if stepID != "" {
				a.setDocActiveSelection(tab.FilePath, stepID)
			}
			base := ld.Source
			if v.LabMode {
				var err error
				base, err = a.ensureExecutionStartedAndPinned(tab.FilePath, ld.Source)
				if err != nil {
					if a.shell != nil {
						a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: err.Error()})
					}
					return
				}
			}
			next, err := asterdoc.ApplyTimerActionInSource(base, stepID, blockID, action, time.Now())
			if err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: "计时操作失败：" + err.Error()})
				}
				return
			}
			applyLiveSource(next)
		}

		// Sync unified Document Outline (plain chapters + orthogonal nested steps)
		if pane.ID == a.shell.ActivePaneID {
			docOutline := asterdoc.CachedParseDocumentOutline(ld.Source, doc)
			var outline []shell.OutlineItem
			for _, on := range docOutline {
				meta := ""
				if on.IsStep {
					if on.RunningTimers > 0 {
						meta = "计时中"
					} else if v.LabMode && on.ChecksTotal > 0 {
						if on.ChecksDone >= on.ChecksTotal {
							meta = "✓"
						} else {
							meta = fmt.Sprintf("%d/%d", on.ChecksDone, on.ChecksTotal)
						}
					}
				}
				outline = append(outline, shell.OutlineItem{
					ID:        on.ID,
					Title:     on.Title,
					IsStep:    on.IsStep,
					Number:    on.Number,
					Depth:     on.Depth,
					StepDepth: on.StepDepth,
					Meta:      meta,
					Active:    on.ID == a.designSelected,
				})
			}
			a.shell.OutlineSteps = outline
		}

		// Calm non-blocking inline banner when InstrumentWatcher lands a new instrument export
		if a.watchIngestPending != nil && !isSealed {
			pending := *a.watchIngestPending
			ui.Row().Key("watch-ingest-banner").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
				style.Background(tok.AccentSoftBg),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				kit.IconBox(tok, lucide.Activity(), tok.Accent)
				ui.Text("发现新酶标仪数据 · "+pending.FileName).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("一键导入绑定孔板", components.ButtonPrimary).OnClick(func() {
					a.openWatchIngestIntoPlate(pending)
				})
				components.IconButton(lucide.X(), "稍后处理", components.ButtonGhost).OnClick(func() {
					a.watchIngestPendingDismissed = pending.SHA256
					a.watchIngestPending = nil
					a.invalidateUI()
				})
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		}

		if !mobileLayout && tab.Mode == shell.ModeLab {
			activeRun := a.activeRunForDesign(tab.FilePath)
			if activeRun == nil {
				ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing24))).Children(func() {
					a.renderModeLabRunStrip(tab.FilePath, ld.Source, docRuns, activeRun)
				})
			}
		}

		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			scrollKey := "doc-scroll:" + pane.ID + ":" + tab.ID + ":" + tab.FilePath
			docScrollSt := a.docScrollState(scrollKey)
			docScroll := ui.ScrollView().Key(scrollKey).Style(style.Width(style.Fill), style.Height(style.Fill))
			paneSize := docScroll.Size()
			if mobileLayout && a.shell != nil {
				docScroll.AlwaysBounce().TrackScroll(a.shell.MobileContentScrollState()).
					ScrollbarInsets(style.Pad(a.shell.MobileTopReserve(), 0, a.shell.MobileBottomReserve(), 0))
				a.shell.HandleMobilePullRefresh(docScroll)
				theme.ApplyEdgeFadeY(docScroll, tok, false, true)
			} else {
				docScroll.TrackScroll(docScrollSt)
				if tab.Mode == shell.ModeEdit && !isSealed {
					ftbReserve := float32(tok.Spacing48) + float32(tok.Spacing8)
					docScroll.ScrollbarInsets(style.Pad(0, 0, ftbReserve, 0))
				}
			}
			padTop := float32(tok.Spacing16)
			padH := float32(tok.Spacing32)
			padBot := float32(tok.Space(28))
			docGap := float32(tok.Spacing20)
			if !mobileLayout {
				padTop = float32(tok.Spacing32)
				if tab.Mode == shell.ModeEdit && !isSealed {
					padBot = float32(tok.Space(28)) + float32(tok.Spacing16)
				}
			} else {
				docGap = float32(tok.Spacing16)
			}
			if mobileLayout && a.shell != nil {
				padTop = a.shell.MobileTopReserve() + float32(tok.Spacing8)
				padH = float32(tok.Spacing16)
				padBot = a.shell.MobileBottomReserve() + float32(tok.Spacing24)
				if tab.Mode == shell.ModeLab {
					docGap = float32(tok.Spacing12)
				}
			}
			resolvePaneW := func(measuredW float32) float32 {
				if measuredW > 0 {
					return measuredW
				}
				winW := c.Size().Peek().Width
				if mobileLayout || winW <= 0 {
					return winW
				}
				// Deterministic Frame-1 fallback matching Shell.RenderSplitView chrome
				// so Frame 1 and Frame 2 resolve to the exact same asterdoc width bucket (zero remount).
				w := winW
				if a.shell != nil && a.shell.InSplitViewRoot() {
					if leftW := a.shell.LeftSidebarWidth(); leftW > 0 {
						w -= leftW + 1
					}
					if rightW := a.shell.RightDrawerWidth(); rightW > 0 {
						w -= rightW + 1
					}
					railW := float32(tok.Spacing32) + float32(tok.Spacing8)
					w -= railW
					if cols := a.shell.HorizontalSplitPaneCount(); cols > 1 {
						w = (w - float32(cols-1)) / float32(cols)
					}
					paneFrameW := float32(tok.Spacing8)*2 + 2
					w -= paneFrameW
				}
				if w < 320 {
					w = 320
				}
				return w
			}
			docScroll.Children(func() {
				// Readable line length adapts smoothly to actual pane width via asterdoc's single docCol.Size() DynamicOn.
				winW := c.Size().Peek().Width
				paneW := resolvePaneW(paneSize.Peek().Width)
				maxColW := float32(780)
				wideColW := float32(940)
				if paneW >= 1450 || winW >= 1900 {
					maxColW = 940
					wideColW = 1120
				} else if paneW >= 1100 || winW >= 1500 {
					maxColW = 860
					wideColW = 1040
				}
				if docHasWideModule(doc) {
					maxColW = wideColW
				}
				sidenoteW := float32(tok.Spacing48)*4 + float32(tok.Spacing32)
				sidenoteGap := float32(tok.Spacing24)
				showSidenotes := !mobileLayout && asterdoc.HasReferencedFootnotes(ld.Source) && paneW >= 920
				v.ShowRightSidenotes = showSidenotes
				v.SidenoteWidth = sidenoteW
				contentMaxW := maxColW
				if showSidenotes {
					contentMaxW = maxColW + sidenoteW + sidenoteGap
				}
				outerMaxW := contentMaxW
				if !mobileLayout {
					outerMaxW = contentMaxW + padH*2
					if paneW > 0 && outerMaxW > paneW {
						outerMaxW = paneW
					}
				}
				innerAvailW := outerMaxW - padH*2
				if paneW > 0 && paneW-padH*2 < innerAvailW {
					innerAvailW = paneW - padH*2
				}
				if innerAvailW < 240 {
					innerAvailW = 240
				}
				v.ContainerWidth = innerAvailW
				paneH := paneSize.Peek().Height
				minDocH := float32(0)
				if !mobileLayout && paneH > 120 {
					minDocH = paneH - 4
				}
				rowAttrs := []style.Attr{style.Width(style.Fill), style.Justify(style.Center)}
				if minDocH > 0 {
					rowAttrs = append(rowAttrs, style.MinHeight(minDocH))
				}
				ui.Row().Style(rowAttrs...).Children(func() {
					colStyle := []style.Attr{style.Width(style.Fill), style.Padding(padTop, padH, padBot, padH), style.Gap(docGap)}
					if minDocH > 0 {
						colStyle = append(colStyle, style.MinHeight(minDocH))
					}
					if !mobileLayout {
						colStyle = append(colStyle, style.MaxWidth(outerMaxW))
					}
					docContentCol := ui.Column().Style(colStyle...)
					docContentCol.HighlightText(docHighlight)
					docContentCol.Children(func() {
						// Clean unframed `# Title` (Craft/Obsidian borderless display heading, Semibold weight)
						if tab.Mode == shell.ModeEdit && !isSealed {
							if a.liveTitleDrafts == nil {
								a.liveTitleDrafts = map[string]*string{}
							}
							syncTitle := a.ensureDocQuery("hdr-sync-title:" + tab.FilePath)
							titleFocusedSig := a.pool().Bool("hdr-focus-title:"+tab.FilePath, nil)
							tBuf := a.liveTitleDrafts[tab.FilePath]
							if tBuf == nil {
								s := docTitle
								tBuf = &s
								a.liveTitleDrafts[tab.FilePath] = tBuf
								*syncTitle = "v:" + docTitle
							} else if *syncTitle == "" {
								*syncTitle = "v:" + docTitle
							} else if *syncTitle != "v:"+docTitle {
								// External change (Undo/Redo, AI edit, Source edit): refresh draft cleanly.
								*tBuf = docTitle
								*syncTitle = "v:" + docTitle
								a.syncOpenTabTitle(tab.FilePath, docTitle)
							}
							if !titleFocusedSig.Peek() && strings.TrimSpace(*tBuf) == "" {
								*tBuf = docTitle
							}
							commitTitle := func() {
								trimmed := strings.TrimSpace(*tBuf)
								if trimmed == "" {
									*tBuf = docTitle
									return
								}
								a.syncOpenTabTitle(tab.FilePath, trimmed)
								if trimmed != docTitle {
									*syncTitle = "v:" + trimmed
									next := asterdoc.SetFrontmatterMetadata(ld.Source, trimmed, docDate, docStatus)
									applyLiveSource(next)
								}
							}
							titleSig := ui.NewSignal(*tBuf)
							ui.Effect(func() {
								cur := titleSig.Get()
								*tBuf = cur
								if titleFocusedSig.Peek() {
									if trimmed := strings.TrimSpace(cur); trimmed != "" {
										syncTabTitleInTree(a.shell.RootPane, tab.FilePath, trimmed)
									}
								}
							})
							titleFontSize := float32(tok.TextPage)
							titleLineHeight := float32(1.35)
							titlePadV := float32(tok.Spacing4) * 0.5
							if mobileLayout {
								// Refined iOS/Obsidian-mobile title weight + generous line height so bold CJK bottoms never clip
								titleFontSize = float32(tok.TextPage) - 1
								titleLineHeight = 1.45
								titlePadV = float32(tok.Spacing4)
							}
							ti := ui.TextAreaBase(titleSig).Placeholder("输入实验名称…").Lines(1, 4)
							ti.Key("doc-hdr-title:" + pane.ID + ":" + tab.ID)
							ti.Style(
								style.Width(style.Fill),
								style.FontSize(titleFontSize),
								style.FontWeight(style.Semibold),
								style.LineHeight(titleLineHeight),
								style.TextColor(tok.Text),
								style.Padding(titlePadV, float32(tok.Spacing4)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(style.Transparent),
								style.Hover(style.Background(tok.Text.Alpha(0.04))),
								style.Focused(style.Background(tok.Accent.Alpha(0.07))),
								ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade, Colors: true}),
							)
							ti.OnTextKey(func(k ui.TextKey) bool {
								if k.Key == ui.KeyEnter && !ti.Composing() {
									commitTitle()
									if modeBlurPark.Valid() {
										modeBlurPark.Focus(ui.FocusOptions{PreventScroll: true})
									}
									a.invalidateUI()
									return true
								}
								return false
							}).OnPaste(func(text string) bool {
								cleaned := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", " "), "\n", " ")
								cleaned = strings.ReplaceAll(strings.ReplaceAll(cleaned, "\ufeff", ""), "\u200b", "")
								if cleaned != text {
									selStart, selEnd := ti.TextSelection()
									ti.ReplaceText(selStart, selEnd, cleaned)
									return true
								}
								return false
							}).OnSubmit(commitTitle).OnFocus(func(focused bool) {
								titleFocusedSig.Set(focused)
								if !focused {
									commitTitle()
									a.invalidateUI()
								}
							})
							isActiveTabNow := a.shell == nil || (pane.ID == a.shell.ActivePaneID && pane.ActiveTabID == tab.ID)
							if isActiveTabNow && a.consumePendingFocusTitle(tab.FilePath) {
								ti.AutoFocus(ui.FocusOptions{PreventScroll: true})
								if c != nil {
									c.Post(func() {
										if ti.Valid() {
											ti.Focus(ui.FocusOptions{PreventScroll: true})
										}
									})
								}
							}
						} else {
							roTitleSize := float32(tok.TextPage)
							roLineH := float32(1.35)
							if mobileLayout {
								roTitleSize = float32(tok.TextPage) - 1
								roLineH = 1.28
							}
							ui.Text(docTitle).Style(style.FontSize(roTitleSize), style.FontWeight(style.Semibold), style.LineHeight(roLineH), style.TextColor(tok.Text))
							isActiveTabNow := a.shell == nil || (pane.ID == a.shell.ActivePaneID && pane.ActiveTabID == tab.ID)
							if isActiveTabNow && !isSealed && !isTemplateReadOnly && a.consumePendingFocusTitle(tab.FilePath) {
								v.RequestFocusTailProse()
							}
						}

						// Obsidian Properties: borderless soft gray card on Mobile (matching iOS Obsidian), quiet single-line strip on Desktop
						renderPropsFields := func() {
							// Date property
							if a.liveDateDrafts == nil {
								a.liveDateDrafts = map[string]*string{}
							}
							syncDate := a.ensureDocQuery("hdr-sync-date:" + tab.FilePath)
							dateFocusedSig := a.pool().Bool("hdr-focus-date:"+tab.FilePath, nil)
							dBuf := a.liveDateDrafts[tab.FilePath]
							if dBuf == nil {
								s := docDate
								dBuf = &s
								a.liveDateDrafts[tab.FilePath] = dBuf
								*syncDate = "v:" + docDate
							} else if *syncDate == "" {
								*syncDate = "v:" + docDate
							} else if *syncDate != "v:"+docDate {
								// External change (Calendar reschedule, Undo/Redo, AI edit): refresh draft cleanly.
								*dBuf = docDate
								*syncDate = "v:" + docDate
							}
							// Only snap back an invalid draft when the date input is NOT focused so partial
							// mid-typing strings like "2" or "2026-0" are preserved until OnSubmit/blur.
							if !dateFocusedSig.Peek() {
								raw := strings.TrimSpace(*dBuf)
								if raw != docDate && raw != "" && asterdoc.NormalizeDateYMD(raw) == "" {
									*dBuf = docDate
								}
							}
							dateBadge := firstNonEmpty(docDate, "未排期")
							projFolders := append([]string{""}, a.vault.ProjectFolders()...)
							folderVal := folderRel
							projOpts := make([]components.SelectOption[string], 0, len(projFolders))
							for _, pf := range projFolders {
								projOpts = append(projOpts, components.SelectOption[string]{
									Value: pf,
									Label: firstNonEmpty(pf, "根目录"),
								})
							}
							statusLabels := map[string]string{
								"planned":     "计划中",
								"in_progress": "进行中",
								"completed":   "已完成",
							}
							sVal := effectiveDocStatus
							if _, ok := statusLabels[sVal]; !ok {
								sVal = "planned"
							}
							statusOpts := []components.SelectOption[string]{
								{Value: "planned", Label: statusLabels["planned"]},
								{Value: "in_progress", Label: statusLabels["in_progress"]},
								{Value: "completed", Label: statusLabels["completed"]},
							}

							propRow := func(icon *ui.SVG, label string, valueFn func()) {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0)).Children(func() {
									ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										kit.IconBox(tok, icon, tok.TextMuted)
										ui.Text(label).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.SingleLine(true))
									})
									ui.Spacer()
									ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center)).Children(valueFn)
								})
							}
							propDivider := func() {
								ui.Box().Style(
									style.Width(style.Fill),
									style.Height(1),
									style.Margin(0, 0, 0, float32(tok.Spacing32)),
									style.Background(tok.HairlineDivider),
								)
							}

							commitDate := func() {
								rawDate := strings.TrimSpace(*dBuf)
								if rawDate == "" {
									*syncDate = "v:"
									if docDate != "" {
										next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, "", docStatus)
										applyLiveSource(next)
									}
								} else if normDate := asterdoc.NormalizeDateYMD(rawDate); normDate != "" {
									*dBuf = normDate
									*syncDate = "v:" + normDate
									if normDate != docDate {
										next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, normDate, docStatus)
										applyLiveSource(next)
									}
								} else {
									*dBuf = docDate
									*syncDate = "v:" + docDate
								}
							}

							renderDatePickerTrigger := func(btnKey string) {
								calOpenSig := a.pool().Bool("doc-hdr-cal-open:"+btnKey, nil)
								monthStrSig := a.pool().String("doc-hdr-cal-month:"+btnKey, nil)
								calBtn := ui.ButtonBase().Key("doc-hdr-cal-btn:"+btnKey).Label("打开日期选择器").Style(
									style.Width(float32(tok.Spacing20)),
									style.Height(float32(tok.Spacing20)),
									style.Radius(float32(tok.ControlRadius)),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.Hover(style.Background(tok.GhostHover)),
									style.NoShrink(true),
								).OnClick(func() {
									curYM := strings.TrimSpace(monthStrSig.Peek())
									if curYM == "" {
										if baseYMD := asterdoc.NormalizeDateYMD(strings.TrimSpace(*dBuf)); len(baseYMD) >= 7 {
											monthStrSig.Set(baseYMD[:7])
										} else {
											monthStrSig.Set(time.Now().Format("2006-01"))
										}
									}
									calOpenSig.Set(!calOpenSig.Peek())
								})
								calBtn.Children(func() {
									ui.Icon(lucide.Calendar()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted))
								})
								components.Tooltip(calBtn, "选择实验日期（支持日历点选或输入 YYYY-MM-DD）")
								components.Popover(calBtn, calOpenSig, func(panel ui.Element) {
									panel.Style(
										style.Width(float32(tok.Spacing48)*5.4),
										style.Padding(float32(tok.Spacing12)),
										style.Radius(float32(tok.PanelRadius)),
										style.Background(tok.Surface),
										style.BorderWidth(1),
										style.BorderColor(tok.Border),
										style.Shadow(style.BoxShadow{X: 0, Y: float32(tok.Spacing8), Blur: float32(tok.Spacing24), Color: tok.ShadowColor}),
									)
									ui.Dynamic(func() {
										ymStr := strings.TrimSpace(monthStrSig.Get())
										viewMonth, err := time.Parse("2006-01", ymStr)
										if err != nil {
											if baseYMD := asterdoc.NormalizeDateYMD(strings.TrimSpace(*dBuf)); len(baseYMD) >= 7 {
												if parsed, pErr := time.Parse("2006-01", baseYMD[:7]); pErr == nil {
													viewMonth = parsed
												}
											}
											if viewMonth.IsZero() {
												now := time.Now()
												viewMonth = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
											}
										}
										selectedYMD := asterdoc.NormalizeDateYMD(strings.TrimSpace(*dBuf))
										todayYMD := time.Now().Format("2006-01-02")
										pickDate := func(ymd string) {
											*dBuf = ymd
											commitDate()
											calOpenSig.Set(false)
											a.invalidateUI()
										}
										ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
												prevBtn := ui.ButtonBase().Key("cal-prev:"+btnKey).Label("上个月").Style(
													style.Width(float32(tok.Spacing24)),
													style.Height(float32(tok.Spacing24)),
													style.Radius(float32(tok.ControlRadius)),
													style.Align(style.Center),
													style.Justify(style.Center),
													style.Hover(style.Background(tok.GhostHover)),
												).OnClick(func() {
													monthStrSig.Set(viewMonth.AddDate(0, -1, 0).Format("2006-01"))
												})
												prevBtn.Children(func() {
													ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
												})
												ui.Textf("%d 年 %02d 月", viewMonth.Year(), int(viewMonth.Month())).Style(
													style.FontSize(float32(tok.TextData)),
													style.FontWeight(style.Semibold),
													style.TextColor(tok.Text),
													style.FontFeatures("tnum"),
												)
												nextBtn := ui.ButtonBase().Key("cal-next:"+btnKey).Label("下个月").Style(
													style.Width(float32(tok.Spacing24)),
													style.Height(float32(tok.Spacing24)),
													style.Radius(float32(tok.ControlRadius)),
													style.Align(style.Center),
													style.Justify(style.Center),
													style.Hover(style.Background(tok.GhostHover)),
												).OnClick(func() {
													monthStrSig.Set(viewMonth.AddDate(0, 1, 0).Format("2006-01"))
												})
												nextBtn.Children(func() {
													ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
												})
											})
											// Weekday header row (Monday-first)
											ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
												for _, wd := range []string{"一", "二", "三", "四", "五", "六", "日"} {
													ui.Row().Style(style.Grow(1), style.Basis(0), style.Justify(style.Center)).Children(func() {
														ui.Text(wd).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
													})
												}
											})
											// 6-week calendar grid
											firstDay := time.Date(viewMonth.Year(), viewMonth.Month(), 1, 0, 0, 0, 0, time.Local)
											wdIdx := (int(firstDay.Weekday()) + 6) % 7 // Mon=0 .. Sun=6
											gridStart := firstDay.AddDate(0, 0, -wdIdx)
											for wk := 0; wk < 6; wk++ {
												ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
													for di := 0; di < 7; di++ {
														dayT := gridStart.AddDate(0, 0, wk*7+di)
														ymd := dayT.Format("2006-01-02")
														inMonth := dayT.Month() == viewMonth.Month()
														isSel := ymd == selectedYMD
														isToday := ymd == todayYMD
														bg := style.Transparent
														fg := tok.Text
														if !inMonth {
															fg = tok.TextMuted.Alpha(0.55)
														}
														borderW := float32(0)
														borderC := style.Transparent
														if isToday && !isSel {
															borderW = 1
															borderC = tok.Accent.Alpha(0.75)
														}
														if isSel {
															bg = tok.Accent
															fg = tok.AccentText
														}
														cell := ui.ButtonBase().Key("cal-d:"+btnKey+":"+ymd).Label(ymd).Style(
															style.Grow(1),
															style.Basis(0),
															style.Height(float32(tok.Spacing24)+float32(tok.Spacing4)),
															style.Radius(float32(tok.ControlRadius)),
															style.Background(bg),
															style.BorderWidth(borderW),
															style.BorderColor(borderC),
															style.Align(style.Center),
															style.Justify(style.Center),
															style.Hover(style.Background(tok.GhostHover)),
														).OnClick(func() {
															pickDate(ymd)
														})
														cell.Children(func() {
															ui.Text(strconv.Itoa(dayT.Day())).Style(
																style.FontSize(float32(tok.TextMeta)),
																style.FontWeight(func() style.Weight {
																	if isSel || isToday {
																		return style.Semibold
																	}
																	return style.Regular
																}()),
																style.TextColor(fg),
																style.FontFeatures("tnum"),
															)
														})
													}
												})
											}
											// Footer quick actions: 今天 / 清除
											ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
												components.Button("今天", components.ButtonGhost).Key("cal-today:"+btnKey).OnClick(func() {
													monthStrSig.Set(time.Now().Format("2006-01"))
													pickDate(todayYMD)
												})
												if selectedYMD != "" {
													components.Button("清除", components.ButtonGhost).Key("cal-clear:"+btnKey).OnClick(func() {
														pickDate("")
													})
												}
											})
										})
									})
								})
							}

							if mobileLayout {
								if tab.Mode == shell.ModeLab {
									// Pocket Bench mobile focus: collapse tall 3-row metadata form into 1 quiet hairline caption
									// (omit redundant status since the run header bar below already shows 进行中/已暂停).
									metaLine := strings.TrimSpace(dateBadge)
									if folderLabel != "" {
										metaLine += " · " + folderLabel
									}
									ui.Text(metaLine).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
										style.FontFeatures("tnum"),
										style.SingleLine(true),
										style.Ellipsis("…"),
									)
									return
								}
								propsOpenSig := a.pool().Bool("mob-props-open:"+tab.ID, nil)
								statusTxt := statusLabels[sVal]
								if statusTxt == "" {
									statusTxt = sVal
								}
								propSummary := strings.TrimSpace(dateBadge)
								if folderLabel != "" {
									propSummary += " · " + folderLabel
								}
								if statusTxt != "" {
									propSummary += " · " + statusTxt
								}
								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
									// Obsidian iOS-style sleek single-line collapsible properties bar (frees ~160px above the fold)
									propToggle := ui.ButtonBase().
										Key("mob-props-toggle:"+tab.ID).
										Label("实验属性 " + propSummary).
										Style(
											style.Width(style.Fill),
											style.MinHeight(float32(tok.Spacing32)),
											style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(tok.Elevated.Alpha(0.65)),
											style.Align(style.Center),
											style.Justify(style.SpaceBetween),
											style.Gap(float32(tok.Spacing8)),
											style.Hover(style.Background(tok.GhostHover)),
										).
										OnClick(func() {
											mygo.Haptics.Selection()
											propsOpenSig.Set(!propsOpenSig.Peek())
										})
									propToggle.Children(func() {
										ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Icon(lucide.SlidersHorizontal()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
											ui.Text("实验属性").Style(
												style.FontSize(float32(tok.TextMeta)),
												style.FontWeight(style.Medium),
												style.TextColor(tok.TextMuted),
												style.SingleLine(true),
												style.NoShrink(true),
											)
											ui.Text(propSummary).Style(
												style.FontSize(float32(tok.TextMeta)),
												style.TextColor(tok.Text),
												style.FontFeatures("tnum"),
												style.SingleLine(true),
												style.Ellipsis("…"),
												style.Grow(1),
												style.MinWidth(0),
											)
										})
										ui.Dynamic(func() {
											chev := lucide.ChevronDown()
											if propsOpenSig.Get() {
												chev = lucide.ChevronUp()
											}
											ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										})
									})
									ui.Show(propsOpenSig.Get, func() {
										propCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Gap(0), theme.AccordionTransition())
										kit.ApplyElevation(propCard, tok, kit.ElevationCard)
										propCard.Children(func() {
											propRow(lucide.Calendar(), "日期", func() {
												if tab.Mode == shell.ModeEdit && !isSealed {
													ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
														dt := asterdoc.BorderlessTextInput(tok, dBuf, float32(tok.TextBody), false, "YYYY-MM-DD")
														dt.Key("doc-hdr-date-m:" + pane.ID + ":" + tab.ID)
														dt.Style(style.FontFeatures("tnum"), style.TextAlign(style.End), style.Padding(float32(tok.Spacing4)*0.5, 0))
														dt.OnSubmit(commitDate).OnFocus(func(focused bool) {
															dateFocusedSig.Set(focused)
															if !focused && strings.TrimSpace(*dBuf) != docDate {
																commitDate()
																a.invalidateUI()
															}
														})
														renderDatePickerTrigger("m:" + pane.ID + ":" + tab.ID)
													})
												} else {
													ui.Text(dateBadge).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
											})
											propDivider()
											propRow(lucide.Folder(), "项目", func() {
												if tab.Mode == shell.ModeEdit && !isSealed {
													pSig := a.pooledSelectString("doc-hdr-proj-m:"+pane.ID+":"+tab.ID+":"+tab.FilePath, folderVal, func(next string) {
														if next != folderRel && (next == "" || a.vaultFolderExists(next)) {
															a.moveVaultFile(tab.FilePath, next)
														}
													})
													components.SelectQuiet(pSig, projOpts, "项目").Style(style.AlignSelf(style.End))
												} else {
													ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
												}
											})
											propDivider()
											propRow(lucide.Tag(), "状态", func() {
												if isSealed {
													kit.Badge(statusLabels[sVal], components.BadgeAccent)
												} else {
													sSig := a.pooledSelectString("doc-hdr-status-m:"+pane.ID+":"+tab.ID+":"+tab.FilePath, sVal, func(nextVal string) {
														if nextVal != docStatus {
															next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, nextVal)
															applyLiveSource(next)
														}
													})
													components.SelectQuiet(sSig, statusOpts, "状态").Style(style.AlignSelf(style.End))
												}
											})
										})
									})
								})
								return
							}

							ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, float32(tok.Spacing4)), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									if tab.Mode == shell.ModeEdit && !isSealed {
										renderDatePickerTrigger("d:" + pane.ID + ":" + tab.ID)
										ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.1)).Children(func() {
											dt := asterdoc.BorderlessTextInput(tok, dBuf, float32(tok.TextData), false, "YYYY-MM-DD")
											dt.Key("doc-hdr-date:" + pane.ID + ":" + tab.ID)
											dt.Style(style.FontFeatures("tnum"))
											dt.OnSubmit(commitDate).OnFocus(func(focused bool) {
												dateFocusedSig.Set(focused)
												if !focused && strings.TrimSpace(*dBuf) != docDate {
													commitDate()
													a.invalidateUI()
												}
											})
										})
									} else {
										ui.Icon(lucide.Calendar()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										ui.Text(dateBadge).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
									}
								})

								if tab.Mode == shell.ModeEdit && !isSealed {
									pSig := a.pooledSelectString("doc-hdr-proj:"+pane.ID+":"+tab.ID+":"+tab.FilePath, folderVal, func(next string) {
										if next != folderRel && (next == "" || a.vaultFolderExists(next)) {
											a.moveVaultFile(tab.FilePath, next)
										}
									})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(lucide.Folder()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										components.SelectQuiet(pSig, projOpts, "项目")
									})
								} else {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(lucide.Folder()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
										ui.Text(folderLabel).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
									})
								}

								statusGlyph, statusProg := geo.StatusPlanned, float32(0)
								switch sVal {
								case "in_progress":
									statusGlyph, statusProg = geo.StatusActive, 0.5
								case "completed":
									statusGlyph, statusProg = geo.StatusDone, 1
								}
								if isSealed {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										geo.StatusGlyph(tok.Tokens, statusGlyph, geo.WithStatusSize(13), geo.WithStatusProgress(statusProg), geo.WithStatusLabel(statusLabels[sVal]))
										ui.Text(statusLabels[sVal]).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
									})
								} else {
									sSig := a.pooledSelectString("doc-hdr-status:"+pane.ID+":"+tab.ID+":"+tab.FilePath, sVal, func(nextVal string) {
										if nextVal != docStatus {
											next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, nextVal)
											applyLiveSource(next)
										}
									})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										geo.StatusGlyph(tok.Tokens, statusGlyph, geo.WithStatusSize(13), geo.WithStatusProgress(statusProg), geo.WithStatusLabel(statusLabels[sVal]))
										components.SelectQuiet(sSig, statusOpts, "状态")
									})
								}

								// Document-top geometric workload bar (`■■░░ ✋ Xm · ⌛ Yh`, clickable to open live Right-Sidebar Day Calendar)
								if docProj := asterdoc.ProjectSchedule(ld.Parsed, nil, time.Now()); docProj.HandsOnSec > 0 || docProj.WaitSec > 0 || func() bool {
									for _, st := range docProj.Steps {
										if st.Overnight {
											return true
										}
									}
									return false
								}() {
									hasOvernight := false
									for _, st := range docProj.Steps {
										if st.Overnight {
											hasOvernight = true
											break
										}
									}
									handsSec := docProj.HandsOnSec
									waitSec := docProj.WaitSec
									totalSec := handsSec + waitSec
									ui.Box().Style(style.Grow(1))
									wlBtn := ui.ButtonBase().Key("doc-hdr-workload:"+pane.ID+":"+tab.ID).
										Style(
											style.Height(float32(tok.Spacing24)),
											style.Padding(0, float32(tok.Spacing8)),
											style.Radius(float32(tok.PillRadius)),
											style.Background(style.Transparent),
											style.Align(style.Center),
											style.Gap(float32(tok.Spacing8)),
											style.NoShrink(true),
											style.Hover(style.Background(tok.GhostHover)),
											ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
										).Label("工时概览与实时日程")
									theme.ApplyTactilePress(wlBtn)
									wlBtn.Children(func() {
										if totalSec > 0 {
											ratioHands := float32(handsSec) / float32(totalSec)
											barW := float32(tok.Spacing32) + float32(tok.Spacing12)
											barH := float32(5)
											barAccent := tok.Accent
											barWait := tok.Accent.Alpha(0.28)
											barTrack := tok.BorderSubtle
											ui.Box().Style(style.Width(barW), style.Height(barH), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
												p.Fill(r, barTrack, barH*0.5)
												if ratioHands > 0 {
													hw := r.W * ratioHands
													if hw < 3 {
														hw = 3
													}
													p.Fill(ui.Rect{X: r.X, Y: r.Y, W: hw, H: r.H}, barAccent, barH*0.5)
													if r.W-hw > 2 {
														p.Fill(ui.Rect{X: r.X + hw + 1, Y: r.Y, W: r.W - hw - 1, H: r.H}, barWait, barH*0.5)
													}
												} else {
													p.Fill(r, barWait, barH*0.5)
												}
											})
										}
										if handsSec > 0 {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
												ui.Icon(lucide.Hand()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(tok.TextMuted), style.NoShrink(true))
												ui.Text(asterdoc.FormatDurationCompact(time.Duration(handsSec)*time.Second)).Style(
													style.FontSize(float32(tok.TextMeta)),
													style.FontWeight(style.Medium),
													style.FontFeatures("tnum"),
													style.TextColor(tok.Text),
													style.SingleLine(true),
												)
											})
										}
										if waitSec > 0 || hasOvernight {
											waitTxt := "过夜"
											if waitSec > 0 {
												waitTxt = asterdoc.FormatDurationCompact(time.Duration(waitSec) * time.Second)
												if hasOvernight {
													waitTxt += "+过夜"
												}
											}
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
												ui.Icon(lucide.Hourglass()).Style(style.Width(float32(tok.IconSm)-1), style.Height(float32(tok.IconSm)-1), style.TextColor(tok.Accent), style.NoShrink(true))
												ui.Text(waitTxt).Style(
													style.FontSize(float32(tok.TextMeta)),
													style.FontWeight(style.Medium),
													style.FontFeatures("tnum"),
													style.TextColor(tok.TextMuted),
													style.SingleLine(true),
												)
											})
										}
									})
									components.Tooltip(wlBtn, "点击展开右侧实时日程（边写边同步）")
									wlBtn.OnClick(func() {
										if a.shell != nil {
											a.shell.OpenRightCalendarDrawer()
										}
									})
								}
							})
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						renderPropsFields()

						if tab.Mode == shell.ModeLab {
							activeRun := a.activeRunForDesign(tab.FilePath)
							if mobileLayout {
								a.renderModeLabRunStrip(tab.FilePath, ld.Source, docRuns, activeRun)
							}
							if activeRun != nil {
								a.renderScientificRunConsole(tab.FilePath, ld.Source, activeRun, setTabMode)
								if len(activeRun.Operations) == 0 {
									frozenSrc := activeRun.FrozenDesignSource
									if strings.TrimSpace(frozenSrc) == "" {
										frozenSrc = ld.Source
									}
									if frozenDoc, fErr := asterdoc.Parse(frozenSrc); fErr == nil && frozenDoc != nil {
										fvKey := "run-frozen|" + pane.ID + "|" + tab.ID + "|" + activeRun.RunID
										fv := a.liveViews[fvKey]
										if fv == nil {
											fv = &asterdoc.View{
												Registry:    asterdoc.BuiltinRegistry(),
												UnifiedLive: false,
												Mode:        asterdoc.ModeProtocol,
												ReadOnly:    true,
												Allowed:     map[string]bool{},
												AsyncDecode: a.windowReady,
												OnAsyncInvalidate: func() {
													if a.shell != nil && !a.hasActiveComposingEditor() {
														a.shell.Invalidate()
													}
												},
											}
											a.liveViews[fvKey] = fv
										}
										fv.Doc = frozenDoc
										fv.DocumentTitle = docTitle
										fv.SearchQuery = findQuery.Peek()
										fv.BaseDir = a.vault.Root
										fv.MobileCompact = mobileLayout
										fv.ContainerWidth = v.ContainerWidth
										fv.Mode = asterdoc.ModeProtocol
										fv.LabMode = false
										fv.ReadOnly = true
										fv.Allowed = map[string]bool{}
										fv.Render()
									}
								}
							} else {
								v.Render()
							}
						} else {
							// Render the single-source document body & step modules
							v.Render()
						}

						// Deterministic Pure-Go Scientific Analysis Projection (CCK-8 / RT-qPCR ΔΔCq / Descriptive)
						if summaries := a.cachedDocumentAnalysis(tab.FilePath, ld.Source, doc); len(summaries) > 0 {
							analOpen := a.pool().Bool("doc-analysis-open:"+pane.ID+":"+tab.ID, a.ensureDocFlag("doc-analysis-open:"+pane.ID+":"+tab.ID, true))
							analCard := ui.Column().Key("doc-analysis-card:"+tab.FilePath).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
							kit.ApplyElevation(analCard, tok, kit.ElevationCard)
							analCard.Children(func() {
								hdrBtn := ui.Row().Key("doc-analysis-hdr").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
								hdrBtn.Children(func() {
									ui.Show(analOpen.Get, func() {
										ui.Icon(lucide.ChevronDown()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
									})
									ui.Show(func() bool { return !analOpen.Get() }, func() {
										ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
									})
									ui.Text("读数自动汇总").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
									ui.Spacer()
									ui.Textf("%d 项", len(summaries)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								})
								hdrBtn.OnClick(func() {
									analOpen.Set(!analOpen.Peek())
								})
								ui.Show(analOpen.Get, func() {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
									for sIdx, sum := range summaries {
										sum := sum
										if sIdx > 0 {
											ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
										}
										ui.Column().Key(fmt.Sprintf("sum-%d-%s", sIdx, sum.Kind)).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
												ui.Text(asterdoc.FormatDisplayText(sum.Title)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
												var metaParts []string
												if sum.Control != "" {
													metaParts = append(metaParts, "对照："+asterdoc.FormatDisplayText(sum.Control))
												}
												if sum.BlankN > 0 && sum.BlankMean != nil {
													metaParts = append(metaParts, fmt.Sprintf("空白本底 %s（%d 孔）", asterdoc.FormatSciStat(*sum.BlankMean), sum.BlankN))
												}
												if sum.ExcludedN > 0 {
													metaParts = append(metaParts, fmt.Sprintf("已剔除 %d 异常孔", sum.ExcludedN))
												}
												if len(metaParts) > 0 {
													ui.Text(strings.Join(metaParts, " · ")).
														Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
												}
											})
											tblBox := ui.Column().Style(
												style.Width(style.Fill),
											).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider})
											tblBox.Children(func() {
												rowPadV := float32(tok.Spacing8)
												rowPadH := float32(0)
												switch sum.Kind {
												case "cck8":
													if sum.CCK8 != nil {
														for _, g := range sum.CCK8.Groups {
															ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Padding(rowPadV, rowPadH), style.Gap(float32(tok.Spacing12))).Children(func() {
																lblEl := ui.Text(asterdoc.FormatDisplayText(g.Group)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
																if !mobileLayout {
																	lblEl.Style(style.MinWidth(float32(tok.Spacing48)*3 + float32(tok.Spacing16)))
																}
																cckStat := fmt.Sprintf("均值 %s ± %s（%d 复孔）", asterdoc.FormatSciStat(g.Mean), asterdoc.FormatSciStat(g.SD), g.N)
																if g.N <= 1 {
																	cckStat = fmt.Sprintf("均值 %s（n=%d）", asterdoc.FormatSciStat(g.Mean), g.N)
																}
																ui.Text(cckStat).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
																ui.Textf("相对活力 %.1f%%", g.RelativeActivity*100).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
															})
														}
													}
												case "qpcr":
													if sum.QPCR != nil {
														for _, g := range sum.QPCR.Groups {
															ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Padding(rowPadV, rowPadH), style.Gap(float32(tok.Spacing12))).Children(func() {
																lblEl := ui.Text(asterdoc.FormatDisplayText(g.SampleID)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
																if !mobileLayout {
																	lblEl.Style(style.MinWidth(float32(tok.Spacing48)*3 + float32(tok.Spacing16)))
																}
																ui.Textf("ΔΔCq %.2f", g.DeltaDeltaCq).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
																ui.Textf("相对表达 %.2f×", g.FoldChange).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
															})
														}
													}
												default:
													for _, g := range sum.Groups {
														ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Padding(rowPadV, rowPadH), style.Gap(float32(tok.Spacing12))).Children(func() {
															lblEl := ui.Text(asterdoc.FormatDisplayText(g.Group)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
															if !mobileLayout {
																lblEl.Style(style.MinWidth(float32(tok.Spacing48)*3 + float32(tok.Spacing16)))
															}
															repTxt := fmt.Sprintf("%d 复孔", g.TechReplicates)
															if g.BioSamples > 0 {
																repTxt = fmt.Sprintf("%d 复孔 · 独立 n=%d", g.TechReplicates, g.BioSamples)
															}
															statTxt := fmt.Sprintf("均值 %s ± %s（%s）", asterdoc.FormatSciStat(g.Mean), asterdoc.FormatSciStat(g.SD), repTxt)
															ui.Text(statTxt).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1))
															if g.BlankCorrMean != nil {
																ui.Textf("扣空白 %s", asterdoc.FormatSciStat(*g.BlankCorrMean)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
															}
														})
													}
												}
											})
										})
									}
								})
							})
						}

						// Bottom blank canvas is now owned natively inside editor.View via State.BottomPadding
						// so clicking or dragging upward from the lower blank area anchors cleanly at EOF.

					})
				})
			})
			// Subtle progressive top scroll-edge dissolve on desktop
			if !mobileLayout {
				scrollEdgeTop := ui.Box().Key("doc-scroll-edge-top").IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Left(0), style.Right(0), style.Top(0),
					style.Height(float32(tok.Spacing24)),
				)
				theme.ApplyScrollEdgeGlass(scrollEdgeTop, tok, theme.ScrollEdgeTopSoft)
			}
			// Calm bottom-centered Liquid Glass floating toolbar pill over progressive scroll-edge glass.
			// Hidden by default at rest so it NEVER occludes charts or prose DOIs; toggled via the
			// top bar "排版工具栏" icon in Edit mode on non-sealed documents.
			if !mobileLayout && tab.Mode == shell.ModeEdit && !isSealed {
				ui.Show(ftbOpen.Get, func() {
					scrollEdge := ui.Box().Key("doc-scroll-edge-bot").IgnoreInput(true).Style(
						style.Position(style.Absolute),
						style.Left(0), style.Right(0), style.Bottom(0),
						style.Height(float32(tok.Spacing48)),
					)
					theme.ApplyScrollEdgeGlass(scrollEdge, tok, theme.ScrollEdgeBottomSoft)

					ui.Row().Key("doc-ftb-rail").PassThrough(true).Style(
						style.Position(style.Absolute),
						style.Left(0), style.Right(0), style.Bottom(0),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing16), float32(tok.Spacing12), float32(tok.Spacing16)),
						style.Justify(style.Center),
						style.Align(style.Center),
					).Children(func() {
						v.RenderFloatingToolbar(false)
					})
				})
			}
			if !mobileLayout {
				v.RenderFloatingStenoPad(tok)
			}
			if hasBlockSyntaxError(ld) && tab.Mode != shell.ModeSource {
				var fixTooltip string
				if len(ld.BlockErrors) > 0 {
					var blkSummary []string
					for _, be := range ld.BlockErrors {
						lbl := localizedSyntaxBlockKind(be.Kind)
						if be.Line > 0 {
							lbl += fmt.Sprintf(" 第 %d 行", be.Line)
						}
						blkSummary = append(blkSummary, lbl)
					}
					fixTooltip = "待修复：" + strings.Join(blkSummary, "、") + "（点击切至源码）"
				} else {
					fixTooltip = "点击切至源码模式修复语法"
				}
				fixBtn := ui.ButtonBase().Key("doc-bot-syntax-fix:"+pane.ID+":"+tab.ID).
					Label("待语法闭合").
					Style(
						style.Position(style.Absolute),
						style.Left(float32(tok.Spacing16)),
						style.Bottom(float32(tok.Spacing12)),
						style.ZIndex(30),
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, float32(tok.Spacing12)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.Line2),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					)
				fixBtn.Children(func() {
					ui.Text("待语法闭合").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				})
				components.Tooltip(fixBtn, fixTooltip)
				fixBtn.OnClick(func() {
					setTabMode(shell.ModeSource)
				})
			}
			v.RenderPlateOverlay()
			a.renderPlateImportDialog(tab.FilePath)
		})
	})
}

// CaptureLabPhoto captures a lab photo via mobile camera (or test hook).
func (a *app) CaptureLabPhoto(ctx context.Context) (string, error) {
	if a != nil && a.capturePhotoFn != nil {
		return a.capturePhotoFn(ctx)
	}
	return CaptureLabPhoto(ctx)
}

// ShareFile opens the OS native share sheet for path (or test hook).
func (a *app) ShareFile(path, text string) error {
	if a != nil && a.shareFileFn != nil {
		return a.shareFileFn(path, text)
	}
	return ShareFile(path, text)
}

func (a *app) activeLiveViewForTab(tab shell.WorkspaceTab) *asterdoc.View {
	if a == nil || len(a.liveViews) == 0 {
		return nil
	}
	if a.shell != nil {
		if pane := a.shell.ActivePane(); pane != nil {
			if v := a.liveViews[pane.ID+"|"+tab.ID+"|"+tab.FilePath]; v != nil {
				return v
			}
		}
	}
	for k, v := range a.liveViews {
		if v == nil {
			continue
		}
		if (tab.ID != "" && strings.HasSuffix(k, "|"+tab.ID+"|"+tab.FilePath)) ||
			(tab.FilePath != "" && strings.HasSuffix(k, "|"+tab.FilePath)) {
			return v
		}
	}
	return nil
}

func (a *app) liveViewForPath(relPath string) *asterdoc.View {
	if a == nil {
		return nil
	}
	trimmed := strings.TrimSpace(relPath)
	if trimmed != "" && len(a.liveViews) > 0 {
		for k, v := range a.liveViews {
			if v != nil && strings.HasSuffix(k, "|"+trimmed) {
				return v
			}
		}
	}
	if a.shell != nil {
		if tab := a.shell.ActiveTab(); tab != nil && tab.Kind == shell.TabFile && tab.FilePath != "" {
			return a.activeLiveViewForTab(*tab)
		}
	}
	return nil
}

func mapMobileToolbarActionToAsterDoc(action string) (string, bool) {
	switch action {
	case "at_entity", "trigger_mention":
		return "trigger_mention", true
	case "slash_module", "trigger_slash":
		return "trigger_slash", true
	case "footnote", "add_footnote":
		return "add_footnote", true
	case "nl_structure", "trigger_nl":
		return "trigger_nl", true
	case "heading", "format_heading":
		return "format_heading", true
	case "heading_1", "format_heading_1":
		return "format_heading_1", true
	case "heading_2", "format_heading_2":
		return "format_heading_2", true
	case "heading_3", "format_heading_3":
		return "format_heading_3", true
	case "bold", "format_bold":
		return "format_bold", true
	case "italic", "format_italic":
		return "format_italic", true
	case "quote", "format_quote":
		return "format_quote", true
	case "component_browser", "open_component_browser":
		return "open_component_browser", true
	case "checklist", "format_checklist":
		return "format_checklist", true
	case "bullet_list", "format_bullet":
		return "format_bullet", true
	case "indent":
		return "indent", true
	case "outdent":
		return "outdent", true
	case "move_block_up":
		return "move_block_up", true
	case "move_block_down":
		return "move_block_down", true
	case "fold_block":
		return "fold_block", true
	case "cursor_left":
		return "cursor_left", true
	case "cursor_right":
		return "cursor_right", true
	default:
		if strings.HasPrefix(action, "symbol:") && len(action) > len("symbol:") {
			return action, true
		}
		return "", false
	}
}

type mobileTopToastState struct {
	msg  string
	tone string
	seq  uint64
}

var (
	mobileTopToastMu          sync.Mutex
	mobileTopToast            mobileTopToastState
	activeMobileToastIsMobile bool
	mobileToastInvalidate     func()
)

func (a *app) renderMobileTopToastOverlay(tok theme.Tokens) {
	if a != nil && a.shell != nil {
		mobileToastInvalidate = func() { a.shell.Invalidate() }
	}
	mobileTopToastMu.Lock()
	cur := mobileTopToast
	mobileTopToastMu.Unlock()
	if strings.TrimSpace(cur.msg) == "" {
		return
	}
	c := ui.Current()
	topSafe := float32(0)
	maxW := float32(tok.Spacing48) * 7
	if c != nil {
		topSafe = c.SafeArea().Peek().Top
		if vw := c.Size().Peek().Width; vw > float32(tok.Spacing48) {
			maxW = vw - float32(tok.Spacing32)
		}
	}
	topOffset := topSafe + float32(tok.Spacing48) + float32(tok.Spacing8)
	if a != nil && a.shell != nil {
		if r := a.shell.MobileTopReserve(); r > 0 {
			topOffset = r + float32(tok.Spacing8)
		}
	}
	iconCol := tok.Accent
	switch cur.tone {
	case "success":
		iconCol = tok.Success
	case "warning":
		iconCol = tok.Warning
	case "danger", "error":
		iconCol = tok.Danger
	}
	ui.Overlay(func() {
		ui.Row().
			Key("mob-top-toast-layer").
			PassThrough(true).
			Style(
				style.Position(style.Absolute),
				style.Left(0),
				style.Right(0),
				style.Top(topOffset),
				style.Justify(style.Center),
				style.Padding(0, float32(tok.Spacing16)),
			).
			Children(func() {
				ui.Row().
					Key(fmt.Sprintf("mob-top-toast-pill:%d", cur.seq)).
					PassThrough(true).
					Style(
						style.MaxWidth(maxW),
						style.Height(float32(tok.Spacing32)),
						style.Padding(0, float32(tok.Spacing12)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderStrong),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing8)),
					).
					Children(func() {
						ui.Box().Style(
							style.Width(float32(tok.Spacing8)),
							style.Height(float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(iconCol),
							style.NoShrink(true),
						)
						ui.Text(cur.msg).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.Text),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
					})
			})
	})
}

func addPageToast(title string, tone string) {
	defer func() { _ = recover() }()
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return
	}
	c := ui.Current()
	if activeMobileToastIsMobile {
		mobileTopToastMu.Lock()
		mobileTopToast.seq++
		seq := mobileTopToast.seq
		mobileTopToast.msg = trimmed
		mobileTopToast.tone = tone
		inv := mobileToastInvalidate
		mobileTopToastMu.Unlock()
		if inv != nil {
			inv()
		}
		if c != nil {
			c.After(2600*time.Millisecond, func() {
				mobileTopToastMu.Lock()
				if mobileTopToast.seq == seq {
					mobileTopToast.msg = ""
					mobileTopToast.tone = ""
				}
				invFn := mobileToastInvalidate
				mobileTopToastMu.Unlock()
				if invFn != nil {
					invFn()
				}
			})
		}
		return
	}
	if c != nil {
		c.AddToast(ui.Toast{Title: trimmed, Type: tone})
	}
}

func (a *app) handleMobileDocToolbarAction(curTab shell.WorkspaceTab, action string) {
	if a == nil || a.docStore == nil || a.vault == nil || strings.TrimSpace(curTab.FilePath) == "" {
		return
	}
	curLD, err := a.docStore.Open(curTab.FilePath)
	if err != nil {
		return
	}
	applyDoc := func(next string) {
		if next == curLD.Source {
			return
		}
		if err := a.commitDocumentEdit(curTab.FilePath, next, true); err != nil {
			return
		}
		a.syncActiveDocCompanionState(curTab.FilePath, curLD.Source, curLD.Parsed)
	}

	if mapped, ok := mapMobileToolbarActionToAsterDoc(action); ok {
		handled := false
		if v := a.activeLiveViewForTab(curTab); v != nil {
			handled = v.DispatchMobileAction(mapped)
			if mapped == "open_component_browser" && handled && a.shell != nil {
				a.shell.SetMobileSciPadOpen(false)
			}
			if a.shell != nil {
				a.shell.Invalidate()
			}
		}
		if !handled && strings.HasPrefix(mapped, "symbol:") {
			sym := strings.TrimPrefix(mapped, "symbol:")
			if sym != "" {
				next := curLD.Source
				if !strings.HasSuffix(next, "\n") && len(next) > 0 {
					next += "\n"
				}
				next += sym
				applyDoc(next)
				if a.windowReady {
					addPageToast("已插入 "+sym, "success")
				}
			}
		}
		return
	}

	fm, _, _ := asterdoc.ScanFrontmatter(curLD.Source)
	docTitle := strings.TrimSpace(fm.Title)
	if docTitle == "" {
		base := filepath.Base(curTab.FilePath)
		low := strings.ToLower(base)
		if strings.HasSuffix(low, ".md") {
			docTitle = base[:len(base)-len(".md")]
		} else {
			docTitle = base
		}
	}
	docDate := asterdoc.NormalizeDateYMD(fm.ScheduledDate)

	lastStepID := ""
	if curLD.Parsed != nil {
		for _, m := range curLD.Parsed.Modules {
			if m.Kind == "step" {
				lastStepID = m.ID
			}
		}
	}
	runMobileCmd := func(cmdID string, args map[string]any, toastTitle string) {
		var platFmt, excPct int
		if a.shell != nil {
			platFmt = a.shell.DefaultPlateFormat
			excPct = a.shell.DefaultExcessPct
		}
		res := astercmd.ExecuteBatch(curLD.Source, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations:  []astercmd.Operation{{CommandID: cmdID, Args: args}},
		})
		if res.OK {
			applyDoc(res.NextSource)
			if a.windowReady {
				addPageToast(toastTitle, "success")
			}
		} else if res.Error != nil && a.windowReady {
			addPageToast(res.Error.Message, "warning")
		}
	}

	switch action {
	case "undo":
		if a.shell != nil && a.shell.OnUndo != nil {
			a.shell.OnUndo()
		}
	case "redo":
		if a.shell != nil && a.shell.OnRedo != nil {
			a.shell.OnRedo()
		}
	case "add_step", "insert_step":
		runMobileCmd("step.create", map[string]any{"preset": "blank"}, "已添加空白步骤")
	case "add_checklist", "insert_checklist":
		args := map[string]any{"kind": "checklist"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入检查清单")
	case "add_param", "insert_param_table":
		args := map[string]any{"kind": "param_table"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入参数表")
	case "insert_data_table":
		args := map[string]any{"kind": "data_table"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入数据表")
	case "insert_timer":
		args := map[string]any{"kind": "timer"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入计时器")
	case "insert_calculator":
		args := map[string]any{"kind": "calculator"}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("block.insert", args, "已插入配液计算器")
	case "insert_deviation":
		note := "待补充实测偏离说明"
		var next string
		var obsErr error
		if lastStepID != "" {
			next, obsErr = asterdoc.AppendStepObservationInSource(curLD.Source, lastStepID, "deviation", note, time.Now())
		}
		if obsErr != nil || lastStepID == "" {
			line := fmt.Sprintf("> [!dev] %s · %s", time.Now().Format("2006-01-02 15:04"), note)
			next = strings.TrimRight(curLD.Source, "\r\n") + "\n\n" + line + "\n"
		}
		applyDoc(next)
		if a.windowReady {
			addPageToast("已记录实测偏离", "success")
		}
	case "insert_obs":
		note := "待补充现场观察备注"
		var next string
		var obsErr error
		if lastStepID != "" {
			next, obsErr = asterdoc.AppendStepObservationInSource(curLD.Source, lastStepID, "observation", note, time.Now())
		}
		if obsErr != nil || lastStepID == "" {
			line := fmt.Sprintf("> [!obs] %s · %s", time.Now().Format("2006-01-02 15:04"), note)
			next = strings.TrimRight(curLD.Source, "\r\n") + "\n\n" + line + "\n"
		}
		applyDoc(next)
		if a.windowReady {
			addPageToast("已插入观察备注", "success")
		}
	case "add_plate", "insert_plate":
		platFmt := 12
		if a.shell != nil && a.shell.DefaultPlateFormat > 0 {
			platFmt = a.shell.DefaultPlateFormat
		}
		args := map[string]any{"format": platFmt}
		if lastStepID != "" {
			args["step_id"] = lastStepID
		}
		runMobileCmd("plate.create", args, "已插入孔板")
	case "camera_photo", "insert_attachment":
		a.importCameraPhotoIntoDoc(curTab, curLD, applyDoc)
	case "export_tidy_csv":
		if err := a.exportDocumentTidyCSV(curTab.FilePath, curLD.Parsed, ""); err != nil {
			addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
		}
	case "export_docx":
		if err := a.exportDocumentDocx(curTab.FilePath, curLD.Parsed); err != nil {
			addPageToast("导出 Word 失败："+err.Error(), "warning")
		}
	case "import_plate_data":
		if err := a.importPlateDataIntoDoc(curTab.FilePath, ""); err != nil {
			addPageToast("导入孔板数据失败："+err.Error(), "warning")
		}
	case "share_doc":
		if err := a.shareDocument(curTab.FilePath, curLD.Parsed); err != nil {
			addPageToast("分享实验文档失败："+err.Error(), "warning")
		}
	case "open_timer", "timer":
		if a.shell != nil {
			a.shell.RightTab = 1
			a.shell.MobileDrawer = "outline"
		}
	case "source_mode":
		if a.shell != nil {
			if curTab.Mode == shell.ModeSource {
				paneID := a.shell.ActivePaneID
				_ = a.flushSourceEditorForTab(paneID, curTab.ID, curTab.FilePath, true)
				a.shell.SetActiveTabMode(shell.ModeEdit)
			} else {
				a.shell.SetActiveTabMode(shell.ModeSource)
			}
		}
	case "copy_source":
		if a.windowReady {
			ui.Current().WriteClipboard(curLD.Source)
			addPageToast("已复制笔记源码", "success")
		}
	case "export_pdf":
		if curLD.Parsed != nil {
			a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, curLD.Parsed)
		}
	case "save_template":
		if tpl, tErr := a.vault.SaveAsTemplate(curTab.FilePath, docTitle); tErr == nil {
			a.refreshVaultTreeAndCalendar()
			if a.windowReady {
				addPageToast("已保存为模板："+tpl.Name, "success")
			}
		}
	case "duplicate":
		if dup, dErr := a.vault.DuplicateFile(curTab.FilePath, docDate); dErr == nil {
			a.refreshVaultTreeAndCalendar()
			if a.shell != nil {
				if pane := a.shell.ActivePane(); pane != nil {
					a.shell.OpenFileInPane(pane.ID, dup.RelPath, dup.Title, shell.ModeEdit, true)
				}
			}
		}
	case "delete":
		a.deleteVaultFile(curTab.FilePath)
	}
}

type photoRouteOption struct {
	Kind     string // "figure_slot" | "plate_embed" | "inline_embed"
	Label    string
	Detail   string
	ModuleID string
	StepID   string
	PlateID  string
}

type photoRouteRequest struct {
	open       bool
	asset      string
	rawAbs     string
	labPhotoID string
	tabPath    string
	options    []photoRouteOption
	applyDoc   func(string)
}

func sanitizeWikiAssetPath(relAsset string) string {
	clean := filepath.ToSlash(strings.TrimSpace(relAsset))
	clean = strings.ReplaceAll(clean, "\\", "/")
	clean = strings.ReplaceAll(clean, "[", "")
	clean = strings.ReplaceAll(clean, "]", "")
	clean = strings.ReplaceAll(clean, "|", "")
	clean = strings.ReplaceAll(clean, "\r", "")
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.TrimLeft(clean, "/")
	if clean == "" {
		return ""
	}
	if !strings.HasPrefix(clean, "./") {
		clean = "./" + clean
	}
	return clean
}

func isEmptyPlaceholderSVG(svg string) bool {
	s := strings.ToLower(strings.TrimSpace(svg))
	if s == "" {
		return true
	}
	for _, shape := range []string{"<path", "<rect", "<circle", "<ellipse", "<line", "<polyline", "<polygon", "<text", "<image"} {
		if strings.Contains(s, shape) {
			return false
		}
	}
	return true
}

func collectPhotoRouteOptions(doc *asterdoc.Document) []photoRouteOption {
	if doc == nil {
		return nil
	}
	var slots []photoRouteOption
	var plates []photoRouteOption
	inspectMod := func(kind, id, stepID, stepTitle string, data map[string]any) {
		switch kind {
		case "figure":
			src := strings.TrimSpace(fmt.Sprint(data["src"]))
			if src == "<nil>" {
				src = ""
			}
			svg := strings.TrimSpace(fmt.Sprint(data["svg"]))
			if svg == "<nil>" {
				svg = ""
			}
			if src == "" && isEmptyPlaceholderSVG(svg) && id != "" {
				title := strings.TrimSpace(fmt.Sprint(data["title"]))
				if title == "" || title == "<nil>" {
					title = "待拍照片槽位 (" + id + ")"
				}
				detail := "填入该照片槽位（figure@1）"
				if stepTitle != "" {
					detail = "步骤「" + stepTitle + "」照片槽位"
				}
				slots = append(slots, photoRouteOption{
					Kind:     "figure_slot",
					Label:    "填入照片槽位 · " + title,
					Detail:   detail,
					ModuleID: id,
					StepID:   stepID,
				})
			}
		case "plate":
			if id != "" {
				title := strings.TrimSpace(fmt.Sprint(data["title"]))
				if title == "" || title == "<nil>" {
					title = id
				}
				plates = append(plates, photoRouteOption{
					Kind:    "plate_embed",
					Label:   "以 ![[]] 嵌入并关联孔板 · " + title,
					Detail:  "插入 ![[...]]{@" + id + "}，可在卡片中再点选具体孔位",
					PlateID: id,
				})
			}
		}
	}
	for _, m := range doc.Modules {
		inspectMod(m.Kind, m.ID, "", "", m.Data)
		if m.Kind == "step" {
			stTitle := strings.TrimSpace(fmt.Sprint(m.Data["title"]))
			if stTitle == "<nil>" {
				stTitle = ""
			}
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok {
						inspectMod(
							strings.TrimSpace(fmt.Sprint(bm["kind"])),
							strings.TrimSpace(fmt.Sprint(bm["id"])),
							m.ID,
							stTitle,
							bm,
						)
					}
				}
			}
		}
	}
	out := make([]photoRouteOption, 0, len(slots)+len(plates)+1)
	out = append(out, slots...)
	out = append(out, plates...)
	if len(out) > 0 {
		out = append(out, photoRouteOption{
			Kind:   "inline_embed",
			Label:  "直接以 ![[]] 插入文档正文",
			Detail: "生成标准可关联图片卡片，不占用既有槽位",
		})
	}
	return out
}

func executePhotoRouteChoice(source string, mode astercmd.ExecMode, platFmt, excPct int, relAsset string, opt photoRouteOption) astercmd.BatchResult {
	safeAsset := sanitizeWikiAssetPath(relAsset)
	if safeAsset == "" {
		return astercmd.BatchResult{Error: &astercmd.CommandError{Code: "INVALID_ARGS", Message: "无效的照片路径"}}
	}
	switch opt.Kind {
	case "figure_slot":
		return astercmd.ExecuteBatch(source, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": opt.ModuleID,
					"step_id":   opt.StepID,
					"props": map[string]any{
						"src":     safeAsset,
						"svg":     "",
						"caption": "现场实验照片（原图已无损归档）",
					},
				},
			}},
		})
	default:
		atOff := -1
		if fnDoc := asterdoc.ParseFootnotes(source); fnDoc != nil && fnDoc.TrailingDefStart >= 0 {
			atOff = fnDoc.TrailingDefStart
			for atOff > 0 && (source[atOff-1] == '\n' || source[atOff-1] == '\r') {
				atOff--
			}
		}
		args := map[string]any{
			"asset":     safeAsset,
			"at_offset": atOff,
		}
		if opt.Kind == "plate_embed" && opt.PlateID != "" {
			args["targets"] = []string{opt.PlateID}
		}
		return astercmd.ExecuteBatch(source, astercmd.BatchRequest{
			Mode:        mode,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "asset.embed",
				Args:      args,
			}},
		})
	}
}

func (a *app) importCameraPhotoIntoDoc(curTab shell.WorkspaceTab, curLD *vault.LiveDocument, applyDoc func(string)) {
	if isMobileRuntime() && a.capturePhotoFn == nil {
		a.openSciCamera(curTab, curLD, applyDoc)
		return
	}
	photoPath, err := a.CaptureLabPhoto(context.Background())
	if errors.Is(err, errors.ErrUnsupported) {
		paths, dErr := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  mygo.FocusedWindow(),
			Title:   "选择实验拍照或显微照片",
			Filters: []mygo.FileFilter{{Name: "图像文件", Extensions: []string{"png", "jpg", "jpeg", "webp", "tif", "tiff"}}},
		})
		if dErr != nil || len(paths) == 0 {
			return
		}
		photoPath = paths[0]
		err = nil
	}
	if err != nil {
		addPageToast("拍照失败："+err.Error(), "warning")
		return
	}
	if strings.TrimSpace(photoPath) == "" {
		return
	}
	relAsset, err := a.vault.ImportAssetFile(photoPath)
	if err != nil {
		addPageToast("导入照片原图失败："+err.Error(), "warning")
		return
	}
	_, _ = a.generateAssetPreviewSidecar(relAsset)

	safeAsset := sanitizeWikiAssetPath(relAsset)
	var platFmt, excPct int
	if a.shell != nil {
		platFmt = a.shell.DefaultPlateFormat
		excPct = a.shell.DefaultExcessPct
	}
	opts := collectPhotoRouteOptions(curLD.Parsed)
	if len(opts) > 0 {
		a.pendingPhotoRoute = &photoRouteRequest{
			open:     true,
			asset:    safeAsset,
			tabPath:  curTab.FilePath,
			options:  opts,
			applyDoc: applyDoc,
		}
		return
	}

	res := executePhotoRouteChoice(curLD.Source, astercmd.ModeEdit, platFmt, excPct, safeAsset, photoRouteOption{Kind: "inline_embed"})
	if res.OK {
		applyDoc(res.NextSource)
		addPageToast("已无损归档照片并插入 ![[...]] 图片卡片", "success")
	} else if res.Error != nil {
		addPageToast(res.Error.Message, "warning")
	}
}

func (a *app) renderPhotoRouteSheet() {
	c := ui.Current()
	if a == nil || a.pendingPhotoRoute == nil || a.docStore == nil {
		return
	}
	req := a.pendingPhotoRoute
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	openSig := a.pool().Bool("photo-route-sheet-open", &req.open)
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents:    []float32{0.50, 0.80},
		Background: tok.Surface,
		Label:      "选择照片归档位置",
	}, func() {
		ui.Column().Key("photo-route-sheet").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing24), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, lucide.Camera(), tok.Accent)
				ui.Text("选择照片归档位置").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if req.rawAbs != "" {
					kit.Badge("无损 DNG", components.BadgeAccent)
					expBtn := ui.ButtonBase().Key("photo-route-export-raw").
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).
						Label("导出原片").
						OnClick(func() {
							a.shareLabFiles([]string{req.rawAbs}, req.labPhotoID)
						})
					theme.ApplyTactilePress(expBtn)
					expBtn.Children(func() {
						ui.Text("导出原片").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent))
					})
				}
			})
			ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.Overflow(style.Clip)).Children(func() {
				for i, opt := range req.options {
					opt := opt
					if i > 0 {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
					}
					row := ui.ButtonBase().Key(fmt.Sprintf("photo-route-%d-%s-%s", i, opt.Kind, opt.ModuleID+opt.PlateID)).
						Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Justify(style.Start)).Label(opt.Label).
						OnClick(func() {
							ld, lErr := a.docStore.Open(req.tabPath)
							if lErr != nil || ld == nil {
								req.open = false
								return
							}
							var platFmt, excPct int
							if a.shell != nil {
								platFmt = a.shell.DefaultPlateFormat
								excPct = a.shell.DefaultExcessPct
							}
							res := executePhotoRouteChoice(ld.Source, astercmd.ModeEdit, platFmt, excPct, req.asset, opt)
							req.open = false
							if res.OK {
								if req.applyDoc != nil {
									req.applyDoc(res.NextSource)
								}
								mygo.Haptics.Success()
								addPageToast("已归档现场照片", "success")
							} else if res.Error != nil {
								addPageToast(res.Error.Message, "warning")
							}
						})
					theme.ApplyTactilePress(row)
					row.Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							ui.Text(opt.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							if opt.Detail != "" {
								ui.Text(opt.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
					})
				}
			})
		})
	})
}

func (a *app) saveExportBytes(defaultName, title string, filter mygo.FileFilter, data []byte) (string, error) {
	if a != nil && a.saveExportFileFn != nil {
		return a.saveExportFileFn(defaultName, title, data)
	}
	home, _ := os.UserHomeDir()
	defPath := filepath.Join(home, defaultName)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       title,
		DefaultPath: defPath,
		Filters:     []mygo.FileFilter{filter},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	if wErr := asterdoc.WriteFileAtomic(path, data); wErr != nil {
		return "", wErr
	}
	addPageToast("已导出："+filepath.Base(path), "success")
	return path, nil
}

func docDisplayTitle(doc *asterdoc.Document, relPath string) string {
	if doc != nil {
		if fm, _, ok := asterdoc.ScanFrontmatter(doc.Source); ok && strings.TrimSpace(fm.Title) != "" {
			return strings.TrimSpace(fm.Title)
		}
	}
	base := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
	if base == "" {
		return "AsterLab 实验记录"
	}
	return base
}

func sanitizeExportStem(name string) string {
	s := vault.SanitizeFileName(name)
	if s == "" {
		return "experiment"
	}
	return s
}

func (a *app) exportDocumentTidyCSV(relPath string, doc *asterdoc.Document, onlyTableID string) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	obs := buildTidyObservationsFromDoc(doc, title, onlyTableID)
	if len(obs) == 0 {
		return errors.New("当前无可导出的数值读数")
	}
	csvBytes, err := labio.ExportTidyCSV(obs, labio.TidyCSVOptions{IncludeUTF8BOM: true})
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(title)
	dlgTitle := "导出 Tidy 长表 CSV"
	if tid := strings.TrimSpace(onlyTableID); tid != "" {
		stem += "-" + sanitizeExportStem(tid)
		dlgTitle = "导出单表 Tidy CSV"
	}
	_, err = a.saveExportBytes(stem+"-tidy.csv", dlgTitle, mygo.FileFilter{Name: "CSV", Extensions: []string{"csv"}}, csvBytes)
	return err
}

func (a *app) exportDocumentDocx(relPath string, doc *asterdoc.Document) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	vaultRoot := ""
	if a != nil && a.vault != nil {
		vaultRoot = a.vault.Root
	}
	docxDoc := buildDocxDocumentFromAsterDoc(doc, title, vaultRoot)
	docxBytes, err := labio.ExportDocx(docxDoc)
	if err != nil {
		return err
	}
	_, err = a.saveExportBytes(sanitizeExportStem(title)+".docx", "导出 Word 实验报告 (.docx)", mygo.FileFilter{Name: "Word 文档", Extensions: []string{"docx"}}, docxBytes)
	return err
}

type plateImportTargetMode string

const (
	plateImportModeCreate       plateImportTargetMode = "create"
	plateImportModeFill         plateImportTargetMode = "fill"
	plateImportIndependentPlate                       = "__independent__"
)

type plateBindingOption struct {
	ID     string
	Title  string
	Format int
}

type existingTableOption struct {
	ID           string
	Title        string
	StepID       string
	ContainerRef string
	RowCount     int
	PlannedEmpty bool
	Data         map[string]any
}

type ImportIntent string

const (
	ImportIntentActualReadings   ImportIntent = "actual_readings"
	ImportIntentPlannedStructure ImportIntent = "planned_structure"
)

type ImportColumnMapping struct {
	SourceColumn string
	TargetKey    string
	TargetLabel  string
	Unit         string
	ValueKind    string // "number" | "text" | "categorical"
}

type ImportMetadataConflict struct {
	Well          string
	Field         string // "group" | "sample_id" | "timepoint" | "replicate" | "role"
	PlannedValue  string
	ImportedValue string
	PlannedRole   string
}

type ImportOverwriteConflict struct {
	Identity  string
	PlateID   string
	Well      string
	SampleID  string
	Timepoint string
	Replicate string
	Metric    string
	OldValue  string
	NewValue  string
}

type plateImportDraft struct {
	Open                   bool
	RelPath                string
	PreviewDocHash         string
	RawBytes               []byte
	SourceName             string
	SourceSHA256           string
	Parsed                 *labio.PlateImportResult
	Preview                labio.PlateImportPreview
	Plates                 []plateBindingOption
	SelectedPlate          string
	ExistingTables         []existingTableOption
	TargetMode             plateImportTargetMode
	TargetTableID          string
	TableTitle             string
	ColumnMappings         []ImportColumnMapping
	Timepoint              string
	Intent                 ImportIntent
	Conflicts              []ImportMetadataConflict
	ConflictResolution     string // "" | "use_plan" | "use_imported"
	OverwriteConflicts     []ImportOverwriteConflict
	AllowOverwriteExisting bool
	DuplicateBatchID       string
	AllowDuplicateImport   bool
	RemeasurementCount     int
	AppendedTimepointCount int
	FillBlankCount         int
	NewRowCount            int
	ArchivedAssetRel       string
	IsLabMode              bool
	ErrorMsg               string
	DocChangedConcurrently bool
}

var (
	plateImportMu     sync.Mutex
	plateImportDrafts = map[*app]*plateImportDraft{}
)

func (a *app) currentPlateImportDraft() *plateImportDraft {
	if a == nil {
		return nil
	}
	plateImportMu.Lock()
	defer plateImportMu.Unlock()
	return plateImportDrafts[a]
}

func (a *app) setPlateImportDraft(d *plateImportDraft) {
	if a == nil {
		return
	}
	plateImportMu.Lock()
	defer plateImportMu.Unlock()
	if d == nil {
		delete(plateImportDrafts, a)
		return
	}
	plateImportDrafts[a] = d
}

func (a *app) isPathInLabMode(relPath string) bool {
	if a == nil || a.shell == nil {
		return false
	}
	if t := a.shell.ActiveTab(); t != nil && t.FilePath == relPath {
		return t.Mode == shell.ModeLab
	}
	return false
}

func (a *app) importPlateDataIntoDoc(relPath string, targetTableID string) error {
	c := kit.SafeCurrentContext()
	if a == nil || a.docStore == nil {
		return errors.New("文档存储未就绪")
	}
	var picked string
	if a.openImportFileFn != nil {
		p, err := a.openImportFileFn("选择酶标仪读数文件 (CSV / TSV / XLSX)")
		if err != nil {
			return err
		}
		picked = p
	} else {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  mygo.FocusedWindow(),
			Title:   "选择酶标仪读数文件 (CSV / TSV / XLSX)",
			Filters: []mygo.FileFilter{{Name: "表格与酶标仪导出", Extensions: []string{"csv", "tsv", "txt", "xlsx"}}},
		})
		if err != nil {
			return err
		}
		if len(paths) > 0 {
			picked = paths[0]
		}
	}
	if strings.TrimSpace(picked) == "" {
		return nil
	}
	raw, err := os.ReadFile(picked)
	if err != nil {
		return err
	}
	draft, err := a.preparePlateImportDraft(relPath, raw, filepath.Base(picked), targetTableID, a.isPathInLabMode(relPath))
	if err != nil {
		return err
	}
	// Headless / test callers without a UI context commit immediately when unambiguous.
	if c == nil {
		nextSrc, err := a.commitPlateImportDraft(draft)
		if err != nil {
			return err
		}
		if nextSrc != "" {
			addPageToast("已导入酶标仪矩阵并生成数据表", "success")
		}
		return nil
	}
	draft.Open = true
	a.setPlateImportDraft(draft)
	if a.shell != nil {
		a.shell.Invalidate()
	}
	return nil
}

func (a *app) importPlateMatrixBytesIntoDoc(relPath string, rawBytes []byte, sourceTitle string) (string, error) {
	draft, err := a.preparePlateImportDraft(relPath, rawBytes, sourceTitle, "", a.isPathInLabMode(relPath))
	if err != nil {
		return "", err
	}
	return a.commitPlateImportDraft(draft)
}

func collectDocPlatesAndTables(doc *asterdoc.Document) ([]plateBindingOption, []existingTableOption) {
	var plates []plateBindingOption
	var tables []existingTableOption
	if doc == nil {
		return plates, tables
	}
	addPlate := func(id string, data map[string]any) {
		fmtVal := 96
		if n, ok := asFloat(data["format"]); ok && n > 0 {
			fmtVal = int(n)
		}
		plates = append(plates, plateBindingOption{
			ID:     id,
			Title:  firstNonEmpty(stringField(data, "title"), id),
			Format: fmtVal,
		})
	}
	addTable := func(id, stepID string, data map[string]any) {
		rows, _ := data["rows"].([]any)
		cols, _ := data["columns"].([]any)
		plannedEmpty := len(rows) == 0
		if !plannedEmpty {
			hasReading := false
			var numKeys []string
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					vk := stringField(cm, "value_kind")
					k := stringField(cm, "key")
					if vk == "number" && !isTidyMetaColumnKey(k) {
						numKeys = append(numKeys, k)
					}
				}
			}
			if len(numKeys) == 0 {
				numKeys = []string{"value", "reading", "od450", "ct"}
			}
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				for _, nk := range numKeys {
					if v, ok := rm[nk]; ok && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
						hasReading = true
						break
					}
				}
				if hasReading {
					break
				}
			}
			plannedEmpty = !hasReading
		}
		tables = append(tables, existingTableOption{
			ID:           id,
			Title:        firstNonEmpty(stringField(data, "title"), id),
			StepID:       stepID,
			ContainerRef: firstNonEmpty(stringField(data, "container_ref"), stringField(data, "plate_id")),
			RowCount:     len(rows),
			PlannedEmpty: plannedEmpty,
			Data:         data,
		})
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			addPlate(m.ID, m.Data)
		case "data_table":
			addTable(m.ID, "", m.Data)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, _ := raw.(map[string]any)
					if bm == nil {
						continue
					}
					switch stringField(bm, "kind") {
					case "plate":
						addPlate(stringField(bm, "id"), bm)
					case "data_table":
						addTable(stringField(bm, "id"), m.ID, bm)
					}
				}
			}
		}
	}
	return plates, tables
}

func docSourceSHA256(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}

func findExistingTableByID(tables []existingTableOption, id string) *existingTableOption {
	for i := range tables {
		if tables[i].ID == id {
			return &tables[i]
		}
	}
	return nil
}

func tableNumericColumns(tb *existingTableOption) []map[string]any {
	if tb == nil || tb.Data == nil {
		return nil
	}
	cols, _ := tb.Data["columns"].([]any)
	var out []map[string]any
	for _, rc := range cols {
		if cm, ok := rc.(map[string]any); ok {
			k := stringField(cm, "key")
			if stringField(cm, "value_kind") == "number" && !isTidyMetaColumnKey(k) {
				out = append(out, cm)
			}
		}
	}
	return out
}

func matchTargetNumericCol(numCols []map[string]any, orig, lbl, sanitizedKey string) (map[string]any, bool) {
	for _, cm := range numCols {
		ck := stringField(cm, "key")
		cl := stringField(cm, "label")
		if strings.EqualFold(ck, sanitizedKey) || strings.EqualFold(ck, lbl) || strings.EqualFold(ck, orig) ||
			(cl != "" && (strings.EqualFold(cl, lbl) || strings.EqualFold(cl, orig))) {
			return cm, true
		}
	}
	return nil, false
}

func buildColumnMappingsForTarget(parsedRes *labio.PlateImportResult, targetTable *existingTableOption, prev []ImportColumnMapping) []ImportColumnMapping {
	if parsedRes == nil {
		return nil
	}
	prevBySrc := map[string]ImportColumnMapping{}
	for _, p := range prev {
		prevBySrc[p.SourceColumn] = p
	}
	numCols := tableNumericColumns(targetTable)
	usedKeys := map[string]bool{
		"well": true, "group": true, "role": true, "timepoint": true, "replicate": true,
		"sample_id": true, "bio_replicate": true, "tech_replicate": true, "import_batch_id": true,
	}

	if parsedRes.FromLongTable && len(parsedRes.MetricColumns) > 0 {
		out := make([]ImportColumnMapping, 0, len(parsedRes.MetricColumns))
		for _, orig := range parsedRes.MetricColumns {
			lbl, parsedUnit := labio.ParseMetricHeaderUnit(orig)
			if parsedUnit == "" && parsedRes.MetricUnits != nil {
				parsedUnit = parsedRes.MetricUnits[orig]
			}
			k := sanitizeImportColKey(lbl)
			unit := parsedUnit
			vk := "number"

			if targetTable != nil {
				if len(parsedRes.MetricColumns) == 1 {
					switch len(numCols) {
					case 1:
						k = stringField(numCols[0], "key")
						lbl = firstNonEmpty(stringField(numCols[0], "label"), lbl)
						if unit == "" {
							unit = stringField(numCols[0], "unit")
						}
					default:
						if len(numCols) >= 2 {
							if matched, ok := matchTargetNumericCol(numCols, orig, lbl, k); ok {
								k = stringField(matched, "key")
								lbl = firstNonEmpty(stringField(matched, "label"), lbl)
								if unit == "" {
									unit = stringField(matched, "unit")
								}
							} else {
								// Never silently pick first numeric column when target has multiple numeric columns.
								k = ""
							}
						}
					}
				} else if len(numCols) > 0 {
					if matched, ok := matchTargetNumericCol(numCols, orig, lbl, k); ok {
						k = stringField(matched, "key")
						lbl = firstNonEmpty(stringField(matched, "label"), lbl)
						if unit == "" {
							unit = stringField(matched, "unit")
						}
					}
				}
			}

			if old, hasOld := prevBySrc[orig]; hasOld {
				if old.TargetLabel != "" {
					lbl = old.TargetLabel
				}
				if old.Unit != "" {
					unit = old.Unit
				}
				if old.ValueKind != "" {
					vk = old.ValueKind
				}
				if old.TargetKey != "" && (targetTable == nil || len(numCols) < 2) {
					k = old.TargetKey
				} else if old.TargetKey != "" && targetTable != nil {
					for _, nc := range numCols {
						if stringField(nc, "key") == old.TargetKey {
							k = old.TargetKey
							break
						}
					}
				}
			}
			if k != "" {
				baseK := k
				for n := 2; usedKeys[k]; n++ {
					k = fmt.Sprintf("%s_%d", baseK, n)
				}
				usedKeys[k] = true
			}
			out = append(out, ImportColumnMapping{
				SourceColumn: orig,
				TargetKey:    k,
				TargetLabel:  firstNonEmpty(lbl, orig),
				Unit:         unit,
				ValueKind:    vk,
			})
		}
		return out
	}

	// Single-metric matrix import
	k := "value"
	lbl := "测定读数"
	unit := ""
	vk := "number"
	if targetTable != nil {
		if len(numCols) == 1 {
			k = stringField(numCols[0], "key")
			lbl = firstNonEmpty(stringField(numCols[0], "label"), lbl)
			unit = stringField(numCols[0], "unit")
		} else if len(numCols) >= 2 {
			// Never silently pick first numeric column when target has multiple numeric columns.
			k = ""
		}
	}
	if old, hasOld := prevBySrc["value"]; hasOld {
		if old.TargetLabel != "" {
			lbl = old.TargetLabel
		}
		if old.Unit != "" {
			unit = old.Unit
		}
		if old.ValueKind != "" {
			vk = old.ValueKind
		}
		if old.TargetKey != "" {
			if targetTable == nil || len(numCols) < 2 {
				k = old.TargetKey
			} else {
				for _, nc := range numCols {
					if stringField(nc, "key") == old.TargetKey {
						k = old.TargetKey
						break
					}
				}
			}
		}
	}
	return []ImportColumnMapping{{
		SourceColumn: "value",
		TargetKey:    k,
		TargetLabel:  lbl,
		Unit:         unit,
		ValueKind:    vk,
	}}
}

func (a *app) preparePlateImportDraft(relPath string, rawBytes []byte, sourceName, targetTableID string, isLabMode bool) (*plateImportDraft, error) {
	if a == nil || a.docStore == nil || a.vault == nil {
		return nil, errors.New("vault doc store unavailable")
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(sourceName)), "."))
	var tabOpt labio.TabularOptions
	switch ext {
	case "csv", "tsv", "xlsx":
		tabOpt.Format = ext
	}
	parsedRes, err := labio.ImportPlateMatrix(rawBytes, labio.PlateImportOptions{TabularOptions: tabOpt})
	if err != nil {
		return nil, err
	}
	preview := labio.SummarizePlateImport(parsedRes)
	if preview.RowCount == 0 {
		return nil, errors.New("未识别到有效孔位读数")
	}

	normName := strings.TrimSpace(filepath.Base(sourceName))
	if normName == "" || normName == "." {
		normName = "plate_import"
	}
	if filepath.Ext(normName) == "" {
		fmtExt := preview.Format
		if fmtExt == "" {
			fmtExt = "csv"
		}
		normName += "." + fmtExt
	}
	sum := sha256.Sum256(rawBytes)
	shaHex := hex.EncodeToString(sum[:])

	plates, tables := collectDocPlatesAndTables(ld.Parsed)
	selectedPlate := ""
	switch len(plates) {
	case 0:
		selectedPlate = plateImportIndependentPlate
	case 1:
		selectedPlate = plates[0].ID
	default:
		// >= 2 plates: NEVER silently pick the first plate; require explicit selection!
		selectedPlate = ""
	}

	targetMode := plateImportModeCreate
	chosenTable := ""
	if strings.TrimSpace(targetTableID) != "" {
		tb := findExistingTableByID(tables, targetTableID)
		if tb == nil {
			return nil, fmt.Errorf("未找到目标数据表 %q", targetTableID)
		}
		targetMode = plateImportModeFill
		chosenTable = tb.ID
		if tb.ContainerRef != "" {
			selectedPlate = tb.ContainerRef
		}
	} else {
		for _, tb := range tables {
			if tb.PlannedEmpty {
				targetMode = plateImportModeFill
				chosenTable = tb.ID
				if tb.ContainerRef != "" {
					selectedPlate = tb.ContainerRef
				}
				break
			}
		}
	}

	tblTitle := "酶标仪导入读数"
	stemTitle := strings.TrimSuffix(normName, filepath.Ext(normName))
	if stemTitle != "" && stemTitle != "plate_import" {
		tblTitle = stemTitle + " 读数"
	}

	var targetTable *existingTableOption
	if targetMode == plateImportModeFill && chosenTable != "" {
		targetTable = findExistingTableByID(tables, chosenTable)
	}
	colMappings := buildColumnMappingsForTarget(parsedRes, targetTable, nil)

	sharedTP := ""
	tpMixed := false
	for _, w := range parsedRes.Ordered {
		if w.Timepoint == "" {
			continue
		}
		if sharedTP == "" {
			sharedTP = w.Timepoint
		} else if sharedTP != w.Timepoint {
			tpMixed = true
			break
		}
	}
	if tpMixed {
		sharedTP = ""
	}

	draft := &plateImportDraft{
		RelPath:        relPath,
		PreviewDocHash: docSourceSHA256(ld.Source),
		RawBytes:       append([]byte(nil), rawBytes...),
		SourceName:     normName,
		SourceSHA256:   shaHex,
		Parsed:         parsedRes,
		Preview:        preview,
		Plates:         plates,
		SelectedPlate:  selectedPlate,
		ExistingTables: tables,
		TargetMode:     targetMode,
		TargetTableID:  chosenTable,
		TableTitle:     tblTitle,
		ColumnMappings: colMappings,
		Timepoint:      sharedTP,
		Intent:         ImportIntentActualReadings,
		IsLabMode:      isLabMode,
	}
	refreshPlateImportAnalysis(draft, ld.Parsed)
	return draft, nil
}

func sanitizeImportColKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '_' || r == '-' || r == ' ':
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return "value"
	}
	return s
}

type platePlanLookup struct {
	groupNames      map[string]string
	groupRoles      map[string]string
	groupByLower    map[string]asterdoc.SciGroup
	plateTimepoints map[string]string
	plateSamples    map[string]map[string]string
	plateReps       map[string]map[string]int
	plateRoles      map[string]map[string]string
	graph           *asterdoc.SciGraph
}

func buildPlatePlanLookup(doc *asterdoc.Document) platePlanLookup {
	lk := platePlanLookup{
		groupNames:      map[string]string{},
		groupRoles:      map[string]string{},
		groupByLower:    map[string]asterdoc.SciGroup{},
		plateTimepoints: map[string]string{},
		plateSamples:    map[string]map[string]string{},
		plateReps:       map[string]map[string]int{},
		plateRoles:      map[string]map[string]string{},
	}
	if doc == nil {
		return lk
	}
	lk.graph = asterdoc.CachedBuildSciGraph(doc)
	for _, g := range doc.GroupList() {
		lk.groupNames[g.ID] = firstNonEmpty(g.Name, g.ID)
		lk.groupRoles[g.ID] = g.Role
		sg := asterdoc.SciGroup{ID: g.ID, Name: firstNonEmpty(g.Name, g.ID), Role: g.Role}
		if g.ID != "" {
			lk.groupByLower[strings.ToLower(strings.TrimSpace(g.ID))] = sg
		}
		if g.Name != "" {
			lk.groupByLower[strings.ToLower(strings.TrimSpace(g.Name))] = sg
		}
	}
	recordPlate := func(id string, data map[string]any, pl *asterdoc.Plate) {
		if id == "" {
			return
		}
		lk.plateTimepoints[id] = stringField(data, "timepoint")
		if pl != nil {
			if lk.plateTimepoints[id] == "" {
				lk.plateTimepoints[id] = pl.Timepoint
			}
			if len(pl.Samples) > 0 {
				sm := map[string]string{}
				for w, s := range pl.Samples {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(s) != "" {
						sm[uw] = strings.TrimSpace(s)
					}
				}
				lk.plateSamples[id] = sm
			}
			if len(pl.Replicates) > 0 {
				rm := map[string]int{}
				for w, r := range pl.Replicates {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && r > 0 {
						rm[uw] = r
					}
				}
				lk.plateReps[id] = rm
			}
			if len(pl.Roles) > 0 {
				rlm := map[string]string{}
				for w, r := range pl.Roles {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(r) != "" {
						rlm[uw] = strings.TrimSpace(r)
					}
				}
				lk.plateRoles[id] = rlm
			}
		}
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			recordPlate(m.ID, m.Data, m.Plate)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok && stringField(bm, "kind") == "plate" {
						recordPlate(stringField(bm, "id"), bm, nil)
					}
				}
			}
		}
	}
	return lk
}

func (lk platePlanLookup) plannedWellMeta(plateID, well, effTP string, targetTable *existingTableOption) (planGroupID, planGroupName, planRole, planSampleID, planTP string, planRep int) {
	uw := strings.ToUpper(strings.TrimSpace(well))
	if plateID != "" && uw != "" {
		if lk.graph != nil {
			if u, ok := lk.graph.UnitByPlateWell[plateID+":"+uw]; ok {
				planGroupID = u.GroupID
				planGroupName = firstNonEmpty(u.GroupName, u.GroupID)
				planRole = firstNonEmpty(u.Role, lk.groupRoles[u.GroupID])
				if u.Blank {
					planRole = "blank"
				}
				planSampleID = u.SampleID
				planRep = u.RepIndex
			}
		}
		if sm := lk.plateSamples[plateID]; sm != nil && sm[uw] != "" && planSampleID == "" {
			planSampleID = sm[uw]
		}
		if rm := lk.plateReps[plateID]; rm != nil && rm[uw] > 0 {
			planRep = rm[uw]
		}
		if rlm := lk.plateRoles[plateID]; rlm != nil && rlm[uw] != "" {
			planRole = rlm[uw]
		}
		planTP = lk.plateTimepoints[plateID]
	}
	if targetTable != nil && targetTable.Data != nil && uw != "" {
		if rows, ok := targetTable.Data["rows"].([]any); ok {
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				rw := strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(rm, "well"), stringField(rm, "well_id"))))
				if rw != uw {
					continue
				}
				rtp := strings.TrimSpace(stringField(rm, "timepoint"))
				if rtp != "" && effTP != "" && !strings.EqualFold(rtp, effTP) {
					continue
				}
				if g := stringField(rm, "group"); g != "" && planGroupName == "" {
					planGroupName = g
					if sg, ok := lk.groupByLower[strings.ToLower(strings.TrimSpace(g))]; ok {
						planGroupID = sg.ID
						planGroupName = sg.Name
						if planRole == "" {
							planRole = sg.Role
						}
					}
				}
				if rl := stringField(rm, "role"); rl != "" && planRole == "" {
					planRole = rl
				}
				if s := firstNonEmpty(stringField(rm, "sample_id"), stringField(rm, "sample")); s != "" && planSampleID == "" {
					planSampleID = s
				}
				if rtp != "" && planTP == "" {
					planTP = rtp
				}
				if rp, ok := asFloat(firstNonEmpty(stringField(rm, "tech_replicate"), stringField(rm, "replicate"))); ok && rp > 0 && planRep == 0 {
					planRep = int(rp)
				}
				break
			}
		}
	}
	return
}

func inferStandardRoleFromGroupLabel(grp string) string {
	switch strings.ToLower(strings.TrimSpace(grp)) {
	case "control", "ctrl", "对照组", "对照":
		return "control"
	case "treatment", "trt", "treat", "给药组", "处理组":
		return "treatment"
	case "blank", "空白", "空白组":
		return "blank"
	case "vehicle", "溶剂对照", "溶媒对照":
		return "vehicle"
	case "positive_control", "pos", "阳性对照":
		return "positive_control"
	case "negative_control", "neg", "阴性对照":
		return "negative_control"
	case "standard", "std", "标准品":
		return "standard"
	case "ntc":
		return "ntc"
	}
	return ""
}

func existingTableBatches(data map[string]any) []map[string]any {
	if data == nil {
		return nil
	}
	var out []map[string]any
	if raw, ok := data["import_batches"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range m {
					cp[k] = v
				}
				out = append(out, cp)
			}
		}
	}
	if len(out) == 0 {
		if legacySHA := stringField(data, "source_sha256"); legacySHA != "" {
			short := legacySHA
			if len(short) > 8 {
				short = short[:8]
			}
			rows, _ := data["rows"].([]any)
			b := map[string]any{
				"batch_id":      "batch-000-" + short,
				"source_asset":  stringField(data, "source_asset"),
				"source_name":   stringField(data, "source_name"),
				"source_sha256": legacySHA,
				"imported_at":   stringField(data, "imported_at"),
				"row_count":     len(rows),
			}
			if inst := stringField(data, "instrument"); inst != "" {
				b["instrument"] = inst
			}
			out = append(out, b)
		}
	}
	return out
}

func existingOverwriteHistory(data map[string]any) []map[string]any {
	if data == nil {
		return nil
	}
	var out []map[string]any
	if raw, ok := data["overwrite_history"].([]any); ok {
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range m {
					cp[k] = v
				}
				out = append(out, cp)
			}
		}
	}
	return out
}

func isPlateWellEmpty(w labio.PlateWellReading, fromLongTable bool) bool {
	if fromLongTable {
		return false
	}
	if w.Value != nil || w.Raw != "" {
		return false
	}
	for _, mr := range w.MetricRaws {
		if strings.TrimSpace(mr) != "" {
			return false
		}
	}
	return true
}

func rowCompositeIdentity(plateID string, row map[string]any) (well, sampleID, timepoint, replicate string) {
	well = strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(row, "well"), stringField(row, "well_id"))))
	sampleID = strings.TrimSpace(firstNonEmpty(stringField(row, "sample_id"), stringField(row, "sample")))
	timepoint = strings.TrimSpace(firstNonEmpty(stringField(row, "timepoint"), stringField(row, "time")))
	tech := strings.TrimSpace(firstNonEmpty(stringField(row, "tech_replicate"), stringField(row, "technical_replicate"), stringField(row, "tech_rep"), stringField(row, "replicate"), stringField(row, "rep")))
	bio := strings.TrimSpace(firstNonEmpty(stringField(row, "bio_replicate"), stringField(row, "biological_replicate"), stringField(row, "bio_rep")))
	switch {
	case bio != "" && tech != "":
		replicate = "bio:" + bio + "/tech:" + tech
	case bio != "":
		replicate = "bio:" + bio
	default:
		replicate = tech
	}
	_ = plateID
	return well, sampleID, timepoint, replicate
}

func formatMeasurementIdentity(plateID, well, sampleID, timepoint, replicate, metricKey string) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s",
		strings.TrimSpace(plateID),
		strings.ToUpper(strings.TrimSpace(well)),
		strings.TrimSpace(sampleID),
		strings.TrimSpace(timepoint),
		strings.TrimSpace(replicate),
		strings.TrimSpace(metricKey),
	)
}

func isNonEmptyTableValue(v any) bool {
	if v == nil {
		return false
	}
	return strings.TrimSpace(fmt.Sprint(v)) != ""
}

type mergeRowsReport struct {
	MergedRows             []any
	OverwriteConflicts     []ImportOverwriteConflict
	OverwriteHistory       []map[string]any
	FillBlankCount         int
	AppendedTimepointCount int
	RemeasurementCount     int
	NewRowCount            int
}

func mergeImportedRowsByIdentity(
	plateID string,
	existingRowsRaw []any,
	existingOverwrites []map[string]any,
	importedRows []map[string]any,
	metricKeys []string,
	batchID string,
	recordedAt string,
	conflictResolution string,
	allowOverwrite bool,
) mergeRowsReport {
	rep := mergeRowsReport{
		MergedRows:       make([]any, 0, len(existingRowsRaw)+len(importedRows)),
		OverwriteHistory: append([]map[string]any(nil), existingOverwrites...),
	}
	metricSet := map[string]bool{}
	for _, mk := range metricKeys {
		if strings.TrimSpace(mk) != "" {
			metricSet[mk] = true
		}
	}

	for _, rr := range existingRowsRaw {
		if rm, ok := rr.(map[string]any); ok {
			cp := map[string]any{}
			for k, v := range rm {
				cp[k] = v
			}
			rep.MergedRows = append(rep.MergedRows, cp)
		}
	}

	metaOverrideOnConflict := map[string]bool{
		"group": true, "role": true, "sample_id": true, "timepoint": true,
		"replicate": true, "tech_replicate": true, "bio_replicate": true,
	}

	for _, ir := range importedRows {
		irWell, irSample, irTP, irRep := rowCompositeIdentity(plateID, ir)
		matchIdx := -1
		plannedSlot := false

		// Pass 1: exact composite measurement identity (plate_id + well + sample_id + timepoint + replicate)
		for idx, raw := range rep.MergedRows {
			dst, _ := raw.(map[string]any)
			if dst == nil {
				continue
			}
			dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
			if dWell == irWell &&
				strings.EqualFold(dSample, irSample) &&
				strings.EqualFold(dTP, irTP) &&
				dRep == irRep {
				matchIdx = idx
				break
			}
		}

		// Pass 2: planned unfilled slot for (plate_id, well) where blank metadata & blank metric cells allow filling in-place
		if matchIdx == -1 && irWell != "" {
			for idx, raw := range rep.MergedRows {
				dst, _ := raw.(map[string]any)
				if dst == nil {
					continue
				}
				dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
				if dWell != irWell {
					continue
				}
				sampleCompat := dSample == "" || irSample == "" || strings.EqualFold(dSample, irSample)
				tpCompat := dTP == "" || irTP == "" || strings.EqualFold(dTP, irTP)
				repCompat := dRep == "" || irRep == "" || dRep == irRep
				if !sampleCompat || !tpCompat || !repCompat {
					continue
				}
				allBlankForIncoming := true
				for mk := range metricSet {
					if isNonEmptyTableValue(ir[mk]) && isNonEmptyTableValue(dst[mk]) {
						allBlankForIncoming = false
						break
					}
				}
				if allBlankForIncoming {
					matchIdx = idx
					plannedSlot = true
					break
				}
			}
		}

		if matchIdx >= 0 {
			dst := rep.MergedRows[matchIdx].(map[string]any)
			dWell, dSample, dTP, dRep := rowCompositeIdentity(plateID, dst)
			effSample := firstNonEmpty(irSample, dSample)
			effTP := firstNonEmpty(irTP, dTP)
			effRep := firstNonEmpty(irRep, dRep)

			for k, v := range ir {
				if metricSet[k] {
					if !isNonEmptyTableValue(v) {
						continue
					}
					if !isNonEmptyTableValue(dst[k]) {
						dst[k] = v
						rep.FillBlankCount++
					} else {
						ident := formatMeasurementIdentity(plateID, irWell, effSample, effTP, effRep, k)
						oldStr := strings.TrimSpace(fmt.Sprint(dst[k]))
						newStr := strings.TrimSpace(fmt.Sprint(v))
						rep.OverwriteConflicts = append(rep.OverwriteConflicts, ImportOverwriteConflict{
							Identity:  ident,
							PlateID:   plateID,
							Well:      irWell,
							SampleID:  effSample,
							Timepoint: effTP,
							Replicate: effRep,
							Metric:    k,
							OldValue:  oldStr,
							NewValue:  newStr,
						})
						if allowOverwrite {
							rep.OverwriteHistory = append(rep.OverwriteHistory, map[string]any{
								"identity":    ident,
								"plate_id":    plateID,
								"well":        irWell,
								"sample_id":   effSample,
								"timepoint":   effTP,
								"replicate":   effRep,
								"metric":      k,
								"old_value":   dst[k],
								"new_value":   v,
								"batch_id":    batchID,
								"recorded_at": recordedAt,
							})
							dst[k] = v
						}
					}
					continue
				}
				if k == "import_batch_id" {
					if !isNonEmptyTableValue(dst[k]) {
						dst[k] = v
					}
					continue
				}
				if !isNonEmptyTableValue(dst[k]) {
					dst[k] = v
				} else if conflictResolution == "use_imported" && metaOverrideOnConflict[k] && isNonEmptyTableValue(v) {
					dst[k] = v
				}
			}
			_ = plannedSlot
			_ = dWell
			continue
		}

		// Appending a new row: classify whether it's a re-measurement (same timepoint), a new timepoint, or a brand-new well.
		seenSameTP := false
		seenDiffTP := false
		seenWellOrSample := false
		for _, raw := range rep.MergedRows {
			dst, _ := raw.(map[string]any)
			if dst == nil {
				continue
			}
			dWell, dSample, dTP, _ := rowCompositeIdentity(plateID, dst)
			if dWell == irWell || (irSample != "" && strings.EqualFold(dSample, irSample)) {
				seenWellOrSample = true
				if irTP != "" && dTP != "" {
					if strings.EqualFold(irTP, dTP) {
						seenSameTP = true
					} else {
						seenDiffTP = true
					}
				}
			}
		}
		switch {
		case seenSameTP:
			rep.RemeasurementCount++
		case seenDiffTP:
			rep.AppendedTimepointCount++
		case seenWellOrSample:
			rep.RemeasurementCount++
		default:
			rep.NewRowCount++
		}
		cp := map[string]any{}
		for k, v := range ir {
			cp[k] = v
		}
		rep.MergedRows = append(rep.MergedRows, cp)
	}
	return rep
}

func buildImportedRowsFromDraft(draft *plateImportDraft, doc *asterdoc.Document, targetTable *existingTableOption, batchID string) (rows []map[string]any, metaFlags [7]bool) {
	if draft == nil || draft.Parsed == nil {
		return nil, metaFlags
	}
	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}
	lk := buildPlatePlanLookup(doc)
	globalTP := strings.TrimSpace(draft.Timepoint)
	var hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep bool

	for _, w := range draft.Parsed.Ordered {
		if isPlateWellEmpty(w, draft.Parsed.FromLongTable) {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(w.Coord))
		impTP := firstNonEmpty(strings.TrimSpace(w.Timepoint), globalTP)
		impRep := w.TechReplicate
		if impRep == 0 {
			impRep = w.Replicate
		}
		impRole := strings.TrimSpace(w.Role)
		impGroup := strings.TrimSpace(w.Group)
		impSample := strings.TrimSpace(w.SampleID)

		planGID, planGName, planRole, planSample, planTP, planRep := lk.plannedWellMeta(containerRef, well, impTP, targetTable)

		finalGroup := firstNonEmpty(impGroup, planGName)
		finalSample := firstNonEmpty(impSample, planSample)
		finalTP := firstNonEmpty(impTP, planTP)
		finalRep := impRep
		if finalRep == 0 {
			finalRep = planRep
		}
		finalRole := firstNonEmpty(impRole, planRole)

		switch draft.ConflictResolution {
		case "use_plan":
			finalGroup = firstNonEmpty(planGName, impGroup)
			finalSample = firstNonEmpty(planSample, impSample)
			finalTP = firstNonEmpty(planTP, impTP)
			if planRep > 0 {
				finalRep = planRep
			}
			finalRole = firstNonEmpty(planRole, impRole)
		case "use_imported":
			finalGroup = firstNonEmpty(impGroup, planGName)
			finalSample = firstNonEmpty(impSample, planSample)
			finalTP = firstNonEmpty(impTP, planTP)
			if impRep > 0 {
				finalRep = impRep
			}
			if impRole != "" {
				finalRole = impRole
			} else if impGroup != "" && (planGID != "" || planGName != "") &&
				!strings.EqualFold(impGroup, planGID) && !strings.EqualFold(impGroup, planGName) {
				// Imported group overrode planned group: NEVER carry over old planned role (e.g., control).
				if sg, ok := lk.groupByLower[strings.ToLower(impGroup)]; ok {
					finalRole = sg.Role
				} else {
					finalRole = inferStandardRoleFromGroupLabel(impGroup)
				}
			}
		default:
			if impGroup != "" && (planGID != "" || planGName != "") &&
				!strings.EqualFold(impGroup, planGID) && !strings.EqualFold(impGroup, planGName) {
				if sg, ok := lk.groupByLower[strings.ToLower(impGroup)]; ok && impRole == "" {
					finalRole = sg.Role
				} else if impRole == "" {
					finalRole = inferStandardRoleFromGroupLabel(impGroup)
				}
			}
		}

		row := map[string]any{
			"well": well,
		}
		if batchID != "" {
			row["import_batch_id"] = batchID
		}
		if finalSample != "" {
			row["sample_id"] = finalSample
			hasSampleID = true
		}
		if finalGroup != "" {
			row["group"] = finalGroup
			hasGroup = true
		}
		if finalRole != "" {
			row["role"] = finalRole
			hasRole = true
		}
		if finalTP != "" {
			row["timepoint"] = finalTP
			hasTimepoint = true
		}
		// P0-04: Only export bio_replicate when explicitly declared in imported data!
		if w.BioReplicate > 0 {
			row["bio_replicate"] = w.BioReplicate
			hasBioRep = true
		}
		if w.TechReplicate > 0 {
			row["tech_replicate"] = w.TechReplicate
			hasTechRep = true
		} else if finalRep > 0 {
			row["replicate"] = finalRep
			hasReplicate = true
		}

		if draft.Parsed.FromLongTable && len(w.MetricRaws) > 0 {
			for _, ms := range draft.ColumnMappings {
				tk := strings.TrimSpace(ms.TargetKey)
				if tk == "" {
					continue
				}
				if mv, ok := w.MetricValues[ms.SourceColumn]; ok && mv != nil {
					row[tk] = *mv
				} else if mr := strings.TrimSpace(w.MetricRaws[ms.SourceColumn]); mr != "" {
					row[tk] = mr
				}
			}
		} else if len(draft.ColumnMappings) > 0 {
			tk := strings.TrimSpace(draft.ColumnMappings[0].TargetKey)
			if tk != "" {
				if w.Value != nil {
					row[tk] = *w.Value
				} else if w.Raw != "" {
					row[tk] = w.Raw
				}
			}
		}
		rows = append(rows, row)
	}
	metaFlags = [7]bool{hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep}
	return rows, metaFlags
}

func refreshPlateImportAnalysis(draft *plateImportDraft, doc *asterdoc.Document) {
	if draft == nil || draft.Parsed == nil {
		return
	}
	draft.Conflicts = nil
	draft.OverwriteConflicts = nil
	draft.DuplicateBatchID = ""
	draft.FillBlankCount = 0
	draft.AppendedTimepointCount = 0
	draft.RemeasurementCount = 0
	draft.NewRowCount = 0

	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}
	var targetTable *existingTableOption
	if draft.TargetMode == plateImportModeFill {
		targetTable = findExistingTableByID(draft.ExistingTables, draft.TargetTableID)
	}

	lk := buildPlatePlanLookup(doc)
	globalTP := strings.TrimSpace(draft.Timepoint)
	seenConflict := map[string]bool{}
	addConflict := func(well, field, plannedVal, importedVal, plannedRole string) {
		key := well + "\x00" + field
		if seenConflict[key] {
			return
		}
		seenConflict[key] = true
		draft.Conflicts = append(draft.Conflicts, ImportMetadataConflict{
			Well:          well,
			Field:         field,
			PlannedValue:  plannedVal,
			ImportedValue: importedVal,
			PlannedRole:   plannedRole,
		})
	}

	for _, w := range draft.Parsed.Ordered {
		if isPlateWellEmpty(w, draft.Parsed.FromLongTable) {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(w.Coord))
		effTP := firstNonEmpty(strings.TrimSpace(w.Timepoint), globalTP)
		effRep := w.TechReplicate
		if effRep == 0 {
			effRep = w.Replicate
		}
		planGID, planGName, planRole, planSample, planTP, planRep := lk.plannedWellMeta(containerRef, well, effTP, targetTable)

		if w.Group != "" && (planGName != "" || planGID != "") {
			if !strings.EqualFold(w.Group, planGName) && !strings.EqualFold(w.Group, planGID) {
				addConflict(well, "group", firstNonEmpty(planGName, planGID), w.Group, planRole)
			}
		}
		if w.SampleID != "" && planSample != "" && !strings.EqualFold(w.SampleID, planSample) {
			addConflict(well, "sample_id", planSample, w.SampleID, planRole)
		}
		if effTP != "" && planTP != "" && !strings.EqualFold(effTP, planTP) {
			addConflict(well, "timepoint", planTP, effTP, planRole)
		}
		if effRep > 0 && planRep > 0 && effRep != planRep {
			addConflict(well, "replicate", strconv.Itoa(planRep), strconv.Itoa(effRep), planRole)
		}
		if w.Role != "" && planRole != "" && !strings.EqualFold(w.Role, planRole) {
			addConflict(well, "role", planRole, w.Role, planRole)
		}
	}

	if targetTable != nil && targetTable.Data != nil {
		batches := existingTableBatches(targetTable.Data)
		for _, b := range batches {
			if strings.EqualFold(stringField(b, "source_sha256"), draft.SourceSHA256) && draft.SourceSHA256 != "" {
				draft.DuplicateBatchID = firstNonEmpty(stringField(b, "batch_id"), "batch-000")
				break
			}
		}

		metricKeys := make([]string, 0, len(draft.ColumnMappings))
		for _, m := range draft.ColumnMappings {
			if tk := strings.TrimSpace(m.TargetKey); tk != "" {
				metricKeys = append(metricKeys, tk)
			}
		}
		importedRows, _ := buildImportedRowsFromDraft(draft, doc, targetTable, "")
		existingRowsRaw, _ := targetTable.Data["rows"].([]any)
		plateID := firstNonEmpty(containerRef, targetTable.ContainerRef, stringField(targetTable.Data, "plate_id"))
		rep := mergeImportedRowsByIdentity(
			plateID,
			existingRowsRaw,
			existingOverwriteHistory(targetTable.Data),
			importedRows,
			metricKeys,
			"",
			"",
			draft.ConflictResolution,
			false,
		)
		draft.OverwriteConflicts = rep.OverwriteConflicts
		draft.FillBlankCount = rep.FillBlankCount
		draft.AppendedTimepointCount = rep.AppendedTimepointCount
		draft.RemeasurementCount = rep.RemeasurementCount
		draft.NewRowCount = rep.NewRowCount
	}
}

func (a *app) commitPlateImportDraft(draft *plateImportDraft) (string, error) {
	fail := func(err error) (string, error) {
		if draft != nil && err != nil {
			draft.ErrorMsg = err.Error()
			a.pool().String("imp-err:"+draft.RelPath, &draft.ErrorMsg).Set(draft.ErrorMsg)
			a.invalidateUI()
		}
		return "", err
	}
	if a == nil || a.docStore == nil || a.vault == nil {
		return fail(errors.New("vault doc store unavailable"))
	}
	if draft == nil || draft.Parsed == nil {
		return fail(errors.New("导入草稿无效"))
	}
	if len(draft.Plates) >= 2 && strings.TrimSpace(draft.SelectedPlate) == "" {
		return fail(errors.New("文档包含多块孔板，请显式选择目标孔板或独立表"))
	}
	containerRef := strings.TrimSpace(draft.SelectedPlate)
	if containerRef == plateImportIndependentPlate {
		containerRef = ""
	}

	ld, err := a.docStore.Open(draft.RelPath)
	if err != nil {
		return fail(err)
	}

	// P0-01: Optimistic concurrency check against PreviewDocHash
	curDocHash := docSourceSHA256(ld.Source)
	if strings.TrimSpace(draft.PreviewDocHash) != "" && curDocHash != draft.PreviewDocHash {
		draft.DocChangedConcurrently = true
		return fail(errors.New("目标文档在预览后已被其他操作修改，已保留当前草稿，请刷新预览后重新确认导入"))
	}
	draft.DocChangedConcurrently = false

	// Refresh plates/tables from live document while preserving user target choice
	_, liveTables := collectDocPlatesAndTables(ld.Parsed)
	var targetTable *existingTableOption
	if draft.TargetMode == plateImportModeFill {
		targetTable = findExistingTableByID(liveTables, draft.TargetTableID)
		if targetTable == nil {
			return fail(fmt.Errorf("未找到目标数据表 %q", draft.TargetTableID))
		}
	}

	// P0-06: Decouple ADR-0003 plan_snapshot freeze from ModeEdit vs ModeLab via ImportIntent.
	isLabMode := draft.IsLabMode || a.isPathInLabMode(draft.RelPath)
	intent := draft.Intent
	if intent == "" {
		intent = ImportIntentActualReadings
	}
	if intent == ImportIntentPlannedStructure && isLabMode {
		return fail(errors.New("实验执行模式 (ModeLab) 下禁止写入计划结构，请切回编辑模式或选择导入实测读数"))
	}
	if intent == ImportIntentActualReadings && isLabMode && targetTable == nil {
		return fail(errors.New("实验执行模式下不可新建数据表结构，请先选择已有数据表或切回编辑模式"))
	}

	// P0-02: Validate per-column mappings (target key, uniqueness, UCUM unit, unit compatibility)
	if len(draft.ColumnMappings) == 0 {
		return fail(errors.New("缺少列映射配置"))
	}
	existingColByKey := map[string]map[string]any{}
	if targetTable != nil && targetTable.Data != nil {
		if cols, ok := targetTable.Data["columns"].([]any); ok {
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					existingColByKey[stringField(cm, "key")] = cm
				}
			}
		}
	}
	seenTargetKeys := map[string]bool{}
	metricKeys := make([]string, 0, len(draft.ColumnMappings))
	for i := range draft.ColumnMappings {
		m := &draft.ColumnMappings[i]
		tk := strings.TrimSpace(m.TargetKey)
		if tk == "" {
			return fail(fmt.Errorf("目标数据表包含多列，请为导入列 %q 显式选择目标列", m.SourceColumn))
		}
		if isTidyMetaColumnKey(tk) {
			return fail(fmt.Errorf("目标列 %q 为保留元数据字段，不可作为指标列", tk))
		}
		if seenTargetKeys[tk] {
			return fail(fmt.Errorf("多个导入列重复映射到目标列 %q", tk))
		}
		seenTargetKeys[tk] = true
		vk := firstNonEmpty(strings.TrimSpace(m.ValueKind), "number")
		switch vk {
		case "number", "text", "categorical":
		default:
			return fail(fmt.Errorf("列 %q 的值类型 %q 无效", tk, vk))
		}
		m.ValueKind = vk
		if uErr := asterdoc.ValidateUCUMUnit(m.Unit); uErr != nil {
			return fail(fmt.Errorf("列 %q 单位无效：%w", tk, uErr))
		}
		if ec, exists := existingColByKey[tk]; exists {
			existUnit := strings.TrimSpace(stringField(ec, "unit"))
			wantUnit := strings.TrimSpace(m.Unit)
			if existUnit != "" && wantUnit != "" && !strings.EqualFold(existUnit, wantUnit) {
				return fail(fmt.Errorf("目标列 %q 已有单位 %q，与导入映射单位 %q 不一致", tk, existUnit, wantUnit))
			}
		}
		metricKeys = append(metricKeys, tk)
	}

	// P0-03 & P0-01: Re-run SciGraph conflict & merge checks against live document
	refreshPlateImportAnalysis(draft, ld.Parsed)
	if len(draft.Conflicts) > 0 && draft.ConflictResolution != "use_plan" && draft.ConflictResolution != "use_imported" {
		c0 := draft.Conflicts[0]
		return fail(fmt.Errorf("检测到 %d 项实验设计元数据冲突（如 %s %s: 计划=%q vs 导入=%q），请先选择「以实验计划为准」或「以导入文件为准」",
			len(draft.Conflicts), c0.Well, c0.Field, c0.PlannedValue, c0.ImportedValue))
	}
	if draft.DuplicateBatchID != "" && !draft.AllowDuplicateImport {
		short := draft.SourceSHA256
		if len(short) > 12 {
			short = short[:12]
		}
		return fail(fmt.Errorf("检测到重复导入：该文件 (%s...) 已在批次 %s 中导入，请确认是否为刻意重复导入", short, draft.DuplicateBatchID))
	}
	if len(draft.OverwriteConflicts) > 0 && !draft.AllowOverwriteExisting {
		o0 := draft.OverwriteConflicts[0]
		return fail(fmt.Errorf("默认合并仅填充空白单元格；覆盖已有非空读数（%s: %s=%s -> %s）需要显式确认 AllowOverwriteExisting",
			o0.Identity, o0.Metric, o0.OldValue, o0.NewValue))
	}

	// Step 5: Archive raw instrument file via vault.ImportAssetBytes into ./assets/
	assetRel := draft.ArchivedAssetRel
	if assetRel == "" {
		rel, impErr := a.vault.ImportAssetBytes(draft.RawBytes, draft.SourceName)
		if impErr != nil {
			return fail(fmt.Errorf("归档原始数据文件失败：%w", impErr))
		}
		assetRel = rel
		draft.ArchivedAssetRel = rel
	}
	if draft.SourceSHA256 == "" {
		sum := sha256.Sum256(draft.RawBytes)
		draft.SourceSHA256 = hex.EncodeToString(sum[:])
	}
	importedAt := time.Now().UTC().Format(time.RFC3339)

	// P0-05: Generate unique batch_id for this import batch
	var existingBatches []map[string]any
	if targetTable != nil {
		existingBatches = existingTableBatches(targetTable.Data)
	}
	usedBatchIDs := map[string]bool{}
	for _, b := range existingBatches {
		if bid := stringField(b, "batch_id"); bid != "" {
			usedBatchIDs[bid] = true
		}
	}
	shortSHA := draft.SourceSHA256
	if len(shortSHA) > 8 {
		shortSHA = shortSHA[:8]
	}
	batchIdx := len(existingBatches) + 1
	batchID := fmt.Sprintf("batch-%03d-%s", batchIdx, shortSHA)
	for usedBatchIDs[batchID] {
		batchIdx++
		batchID = fmt.Sprintf("batch-%03d-%s", batchIdx, shortSHA)
	}

	importedRows, metaFlags := buildImportedRowsFromDraft(draft, ld.Parsed, targetTable, batchID)
	if len(importedRows) == 0 {
		return fail(errors.New("未识别到有效孔位读数"))
	}
	hasSampleID, hasGroup, hasRole, hasTimepoint, hasReplicate, hasBioRep, hasTechRep := metaFlags[0], metaFlags[1], metaFlags[2], metaFlags[3], metaFlags[4], metaFlags[5], metaFlags[6]

	buildColumns := func(existingCols []any) []any {
		colList := make([]any, 0, len(existingCols)+8+len(draft.ColumnMappings))
		seen := map[string]int{}
		for _, rc := range existingCols {
			if cm, ok := rc.(map[string]any); ok {
				cp := map[string]any{}
				for k, v := range cm {
					cp[k] = v
				}
				ck := stringField(cp, "key")
				if ck != "" {
					seen[ck] = len(colList)
				}
				colList = append(colList, cp)
			}
		}
		ensureCol := func(key, label, valueKind, unit string) {
			if idx, ok := seen[key]; ok {
				if unit != "" {
					if cm, ok := colList[idx].(map[string]any); ok && stringField(cm, "unit") == "" {
						cm["unit"] = unit
					}
				}
				return
			}
			col := map[string]any{
				"key":        key,
				"label":      label,
				"value_kind": valueKind,
			}
			if unit != "" {
				col["unit"] = unit
			}
			seen[key] = len(colList)
			colList = append(colList, col)
		}
		ensureCol("well", "孔位", "text", "")
		if hasSampleID {
			ensureCol("sample_id", "样本", "text", "")
		}
		if hasGroup {
			ensureCol("group", "分组", "categorical", "")
		}
		if hasRole {
			ensureCol("role", "角色", "categorical", "")
		}
		if hasTimepoint {
			ensureCol("timepoint", "时间点", "text", "")
		}
		if hasBioRep {
			ensureCol("bio_replicate", "生物学重复", "number", "")
		}
		if hasTechRep {
			ensureCol("tech_replicate", "技术重复", "number", "")
		}
		if hasReplicate {
			ensureCol("replicate", "重复", "number", "")
		}
		ensureCol("import_batch_id", "导入批次", "text", "")
		for _, ms := range draft.ColumnMappings {
			ensureCol(strings.TrimSpace(ms.TargetKey), firstNonEmpty(strings.TrimSpace(ms.TargetLabel), ms.TargetKey), ms.ValueKind, strings.TrimSpace(ms.Unit))
		}
		return colList
	}

	newBatch := map[string]any{
		"batch_id":      batchID,
		"source_asset":  assetRel,
		"source_name":   draft.SourceName,
		"source_sha256": draft.SourceSHA256,
		"imported_at":   importedAt,
		"row_count":     len(importedRows),
	}
	if draft.Parsed.Instrument != "" {
		newBatch["instrument"] = draft.Parsed.Instrument
	}
	nextBatches := append(existingBatches, newBatch)
	batchesAny := make([]any, len(nextBatches))
	for i, b := range nextBatches {
		batchesAny[i] = b
	}

	var platFmt, excPct int
	if a.shell != nil {
		platFmt = a.shell.DefaultPlateFormat
		excPct = a.shell.DefaultExcessPct
	}

	baseSource := ld.Source
	// P0-06: Committing actual_readings MUST ALWAYS freeze plan_snapshot & promote stage,
	// regardless of whether the UI tab is in ModeEdit or ModeLab.
	if intent == ImportIntentActualReadings {
		pinned, pinErr := a.ensureExecutionStartedAndPinned(draft.RelPath, ld.Source)
		if pinErr != nil {
			return fail(pinErr)
		}
		baseSource = pinned
	}

	var res astercmd.BatchResult
	if targetTable != nil {
		existingCols, _ := targetTable.Data["columns"].([]any)
		mergedCols := buildColumns(existingCols)

		existingRowsRaw, _ := targetTable.Data["rows"].([]any)
		plateID := firstNonEmpty(containerRef, targetTable.ContainerRef, stringField(targetTable.Data, "plate_id"))
		mergeRep := mergeImportedRowsByIdentity(
			plateID,
			existingRowsRaw,
			existingOverwriteHistory(targetTable.Data),
			importedRows,
			metricKeys,
			batchID,
			importedAt,
			draft.ConflictResolution,
			draft.AllowOverwriteExisting,
		)

		updateProps := map[string]any{
			"columns":        mergedCols,
			"rows":           mergeRep.MergedRows,
			"source_asset":   assetRel,
			"source_name":    draft.SourceName,
			"source_sha256":  draft.SourceSHA256,
			"imported_at":    importedAt,
			"import_batches": batchesAny,
		}
		if len(mergeRep.OverwriteHistory) > 0 {
			owAny := make([]any, len(mergeRep.OverwriteHistory))
			for i, ow := range mergeRep.OverwriteHistory {
				owAny[i] = ow
			}
			updateProps["overwrite_history"] = owAny
		}
		if containerRef != "" {
			updateProps["container_ref"] = containerRef
		} else if len(draft.Plates) >= 2 {
			updateProps["container_ref"] = nil
		}
		if draft.Parsed.Instrument != "" {
			updateProps["instrument"] = draft.Parsed.Instrument
		}
		res = astercmd.ExecuteBatch(baseSource, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.update",
				Args: map[string]any{
					"module_id": targetTable.ID,
					"step_id":   targetTable.StepID,
					"props":     updateProps,
				},
			}},
		})
	} else {
		rowsAny := make([]any, len(importedRows))
		for i, r := range importedRows {
			rowsAny[i] = r
		}
		props := map[string]any{
			"columns":        buildColumns(nil),
			"rows":           rowsAny,
			"source_asset":   assetRel,
			"source_name":    draft.SourceName,
			"source_sha256":  draft.SourceSHA256,
			"imported_at":    importedAt,
			"import_batches": batchesAny,
		}
		if containerRef != "" {
			props["container_ref"] = containerRef
		}
		if draft.Parsed.Instrument != "" {
			props["instrument"] = draft.Parsed.Instrument
		}
		cmdMode := astercmd.ModeEdit
		if isLabMode {
			cmdMode = astercmd.ModeLab
		}
		res = astercmd.ExecuteBatch(baseSource, astercmd.BatchRequest{
			Mode:        cmdMode,
			PlateFormat: platFmt,
			ExcessPct:   excPct,
			Operations: []astercmd.Operation{{
				CommandID: "block.insert",
				Args: map[string]any{
					"kind":  "data_table",
					"title": firstNonEmpty(strings.TrimSpace(draft.TableTitle), "酶标仪导入读数"),
					"props": props,
				},
			}},
		})
	}

	if !res.OK {
		if res.Error != nil {
			return fail(res.Error)
		}
		return fail(errors.New("导入数据表失败"))
	}

	// Step 7: Commit atomically; on save failure retain pending draft, do NOT show success toast, allow safe retry!
	takeEditSnap := intent == ImportIntentPlannedStructure && !isLabMode
	if err := a.commitDocumentEdit(draft.RelPath, res.NextSource, takeEditSnap); err != nil {
		return fail(err)
	}
	delete(a.cachedAssays, draft.RelPath)
	if ldAfter, openErr := a.docStore.Open(draft.RelPath); openErr == nil && ldAfter != nil {
		if ldAfter.Parsed != nil {
			_ = asterdoc.CachedBuildSciGraph(ldAfter.Parsed)
		}
		a.syncActiveDocCompanionState(draft.RelPath, ldAfter.Source, ldAfter.Parsed)
	}
	a.setPlateImportDraft(nil)
	if a.windowReady {
		addPageToast("已导入仪器数据并归档原文件", "success")
	}
	return res.NextSource, nil
}

func (a *app) renderPlateImportDialog(relPath string) {
	c := ui.Current()
	draft := a.currentPlateImportDraft()
	if draft == nil || !draft.Open || draft.RelPath != relPath {
		return
	}
	var curDoc *asterdoc.Document
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil {
			curDoc = ld.Parsed
		}
	}
	refreshAnalysis := func() {
		refreshPlateImportAnalysis(draft, curDoc)
	}

	tok := theme.GetTokens(ui.Untrack(c.Theme))
	openSig := a.pool().Bool("plate-import-dlg-open:"+relPath, &draft.Open)
	ui.Box().Key("plate-import-dlg:" + relPath).Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("导入仪器读数").Style(style.Width(float32(tok.Spacing48)*12), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.IconBox(tok, lucide.Table2(), tok.Accent)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("导入仪器数据并归档溯源").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						ui.Text(draft.SourceName).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
					kit.Badge(strings.ToUpper(firstNonEmpty(draft.Preview.Format, "CSV")), components.BadgeNeutral)
				})

				// Step 2: Parse & Preview summary
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4))).Children(func() {
					summaryLine := fmt.Sprintf("识别 %d 行 · %d 孔位 · 列: %s",
						draft.Preview.RowCount, draft.Preview.WellCount, strings.Join(draft.Preview.Columns, ", "))
					ui.Text(summaryLine).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
					if draft.Preview.MissingCount > 0 || draft.Preview.OverflowCount > 0 || draft.Preview.ZeroCount > 0 {
						statLine := fmt.Sprintf("缺失 %d · 超量程 %d · 零值 %d",
							draft.Preview.MissingCount, draft.Preview.OverflowCount, draft.Preview.ZeroCount)
						ui.Text(statLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					}
					if draft.TargetMode == plateImportModeFill && (draft.FillBlankCount > 0 || draft.AppendedTimepointCount > 0 || draft.RemeasurementCount > 0 || draft.NewRowCount > 0) {
						mergeLine := fmt.Sprintf("合并预判：填补空白 %d · 新时间点追加 %d · 复测追加 %d · 新增孔位 %d",
							draft.FillBlankCount, draft.AppendedTimepointCount, draft.RemeasurementCount, draft.NewRowCount)
						ui.Text(mergeLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					}
					if len(draft.Parsed.Ordered) > 0 {
						var samples []string
						for _, w := range draft.Parsed.Ordered {
							if w.Value == nil && w.Raw == "" {
								continue
							}
							valDisp := w.Raw
							if w.Value != nil {
								valDisp = strconv.FormatFloat(*w.Value, 'g', -1, 64)
							}
							samples = append(samples, w.Coord+":"+valDisp)
							if len(samples) >= 4 {
								break
							}
						}
						if len(samples) > 0 {
							ui.Text("预览："+strings.Join(samples, "  ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						}
					}
				})

				// P0-06: Explicit ImportIntent selector
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("导入语义与快照边界 (ADR-0003)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						actualVar := components.ButtonOutline
						if draft.Intent == "" || draft.Intent == ImportIntentActualReadings {
							actualVar = components.ButtonSecondary
						}
						components.Button("实测读数 (锁定计划快照)", actualVar).OnClick(func() {
							draft.Intent = ImportIntentActualReadings
							draft.ErrorMsg = ""
						})
						if !draft.IsLabMode {
							planVar := components.ButtonOutline
							if draft.Intent == ImportIntentPlannedStructure {
								planVar = components.ButtonSecondary
							}
							components.Button("计划结构 (仅编辑模式)", planVar).OnClick(func() {
								draft.Intent = ImportIntentPlannedStructure
								draft.ErrorMsg = ""
							})
						}
					})
				})

				// Step 3: Explicit plate binding
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("目标孔板绑定").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					switch len(draft.Plates) {
					case 0:
						ui.Text("当前文档暂无孔板模块，将作为独立数据表导入。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					case 1:
						p := draft.Plates[0]
						pSig := a.pooledSelectString("imp-plate-single:"+relPath, draft.SelectedPlate, func(nextVal string) {
							draft.SelectedPlate = nextVal
							draft.ConflictResolution = ""
							refreshAnalysis()
						})
						plateOpts := []components.SelectOption[string]{
							{Value: p.ID, Label: fmt.Sprintf("自动绑定：%s (%d 孔)", p.Title, p.Format)},
							{Value: plateImportIndependentPlate, Label: "不绑定孔板（独立表）"},
						}
						components.Select(pSig, plateOpts, "目标孔板绑定").Style(style.Width(style.Fill))
					default:
						pSig := a.pooledSelectString("imp-plate-multi:"+relPath, draft.SelectedPlate, func(nextVal string) {
							draft.SelectedPlate = nextVal
							draft.ConflictResolution = ""
							draft.ErrorMsg = ""
							refreshAnalysis()
						})
						plateOpts := make([]components.SelectOption[string], 0, len(draft.Plates)+2)
						if draft.SelectedPlate == "" {
							plateOpts = append(plateOpts, components.SelectOption[string]{Value: "", Label: "请选择目标孔板（必选）", Disabled: true})
						}
						for _, p := range draft.Plates {
							plateOpts = append(plateOpts, components.SelectOption[string]{
								Value: p.ID,
								Label: fmt.Sprintf("%s (%d 孔 · %s)", p.Title, p.Format, p.ID),
							})
						}
						plateOpts = append(plateOpts, components.SelectOption[string]{Value: plateImportIndependentPlate, Label: "不绑定孔板（独立表）"})
						components.Select(pSig, plateOpts, "目标孔板绑定").Style(style.Width(style.Fill))
					}
				})

				// Step 4: Fill existing planned data_table OR create new data_table
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("写入目标").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						if len(draft.ExistingTables) > 0 {
							fillVar := components.ButtonOutline
							if draft.TargetMode == plateImportModeFill {
								fillVar = components.ButtonSecondary
							}
							components.Button("写入已有数据表", fillVar).OnClick(func() {
								draft.TargetMode = plateImportModeFill
								if draft.TargetTableID == "" {
									draft.TargetTableID = draft.ExistingTables[0].ID
								}
								draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, findExistingTableByID(draft.ExistingTables, draft.TargetTableID), draft.ColumnMappings)
								refreshAnalysis()
							})
						}
						newVar := components.ButtonOutline
						if draft.TargetMode == plateImportModeCreate {
							newVar = components.ButtonSecondary
						}
						components.Button("创建新数据表", newVar).OnClick(func() {
							draft.TargetMode = plateImportModeCreate
							draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, nil, draft.ColumnMappings)
							refreshAnalysis()
						})
					})
					if draft.TargetMode == plateImportModeFill && len(draft.ExistingTables) > 0 {
						tSig := a.pooledSelectString("imp-target-table:"+relPath, draft.TargetTableID, func(nextVal string) {
							draft.TargetTableID = nextVal
							draft.ColumnMappings = buildColumnMappingsForTarget(draft.Parsed, findExistingTableByID(draft.ExistingTables, nextVal), draft.ColumnMappings)
							refreshAnalysis()
						})
						tblOpts := make([]components.SelectOption[string], 0, len(draft.ExistingTables)+1)
						if draft.TargetTableID == "" {
							tblOpts = append(tblOpts, components.SelectOption[string]{Value: "", Label: "选择已有数据表", Disabled: true})
						}
						for _, tb := range draft.ExistingTables {
							stateLbl := fmt.Sprintf("已有 %d 行", tb.RowCount)
							if tb.PlannedEmpty {
								stateLbl = "计划空表"
							}
							tblOpts = append(tblOpts, components.SelectOption[string]{
								Value: tb.ID,
								Label: fmt.Sprintf("%s (%s · %s)", tb.Title, stateLbl, tb.ID),
							})
						}
						components.Select(tSig, tblOpts, "目标数据表").Style(style.Width(style.Fill))
					} else {
						titleSig := a.pool().String("imp-table-title:"+relPath, &draft.TableTitle)
						components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "新数据表标题"})
					}
				})

				// P0-02: Per-column metric/unit/value_kind mapping controls + global optional timepoint
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("逐列指标与单位映射 (UCUM)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1))
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.5)).Children(func() {
							tpSig := a.pool().String("imp-tp:"+relPath, &draft.Timepoint)
							components.TextBox(tpSig, components.TextBoxOptions{Placeholder: "全局时间点(可选)"})
						})
					})
					var targetNumCols []map[string]any
					if draft.TargetMode == plateImportModeFill {
						targetNumCols = tableNumericColumns(findExistingTableByID(draft.ExistingTables, draft.TargetTableID))
					}
					for idx := range draft.ColumnMappings {
						idx := idx
						mp := &draft.ColumnMappings[idx]
						ui.Row().Key(fmt.Sprintf("imp-col-map:%d:%s", idx, mp.SourceColumn)).
							Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(mp.SourceColumn).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Width(float32(tok.Spacing48)*2.0), style.SingleLine(true), style.Ellipsis("…"))
							if draft.TargetMode == plateImportModeFill && len(targetNumCols) > 0 {
								kSig := a.pooledSelectString(fmt.Sprintf("imp-col-key:%s:%d:%s", relPath, idx, mp.SourceColumn), mp.TargetKey, func(nextVal string) {
									mp.TargetKey = nextVal
									for _, nc := range targetNumCols {
										if stringField(nc, "key") == nextVal {
											if mp.Unit == "" {
												mp.Unit = stringField(nc, "unit")
											}
											mp.TargetLabel = firstNonEmpty(stringField(nc, "label"), mp.TargetLabel)
											break
										}
									}
									refreshAnalysis()
								})
								colOpts := make([]components.SelectOption[string], 0, len(targetNumCols)+2)
								colOpts = append(colOpts, components.SelectOption[string]{Value: "", Label: "请选择目标列", Disabled: true})
								seenKeys := map[string]bool{"": true}
								for _, nc := range targetNumCols {
									nk := stringField(nc, "key")
									seenKeys[nk] = true
									nl := firstNonEmpty(stringField(nc, "label"), nk)
									nu := stringField(nc, "unit")
									disp := nl
									if nu != "" {
										disp += " [" + nu + "]"
									}
									colOpts = append(colOpts, components.SelectOption[string]{Value: nk, Label: disp})
								}
								newKey := sanitizeImportColKey(mp.SourceColumn)
								if !seenKeys[newKey] {
									colOpts = append(colOpts, components.SelectOption[string]{Value: newKey, Label: "新建列 (" + newKey + ")"})
								}
								components.Select(kSig, colOpts, "目标列")
							}
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								lblSig := a.pool().String(fmt.Sprintf("imp-col-lbl:%s:%d", relPath, idx), &mp.TargetLabel)
								components.TextBox(lblSig, components.TextBoxOptions{Placeholder: "指标名"})
							})
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.7)).Children(func() {
								unitSig := a.pool().String(fmt.Sprintf("imp-col-unit:%s:%d", relPath, idx), &mp.Unit)
								components.TextBox(unitSig, components.TextBoxOptions{Placeholder: "单位(如AU)"})
							})
							vkSig := a.pooledSelectString(fmt.Sprintf("imp-col-vk:%s:%d:%s", relPath, idx, mp.SourceColumn), firstNonEmpty(mp.ValueKind, "number"), func(nextVal string) {
								mp.ValueKind = nextVal
							})
							components.SelectString(vkSig, []string{"number", "text", "categorical"}, "值类型")
						})
					}
				})

				// P0-03: SciGraph Metadata Conflict Resolution
				if len(draft.Conflicts) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Warning), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Textf("检测到 %d 项实验设计元数据冲突（请选择裁决方式）", len(draft.Conflicts)).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.WarningText))
						limit := len(draft.Conflicts)
						if limit > 3 {
							limit = 3
						}
						for i := 0; i < limit; i++ {
							cf := draft.Conflicts[i]
							ui.Textf("· %s %s：计划=%q vs 导入=%q", cf.Well, cf.Field, cf.PlannedValue, cf.ImportedValue).
								Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						}
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							planBtnVar := components.ButtonOutline
							if draft.ConflictResolution == "use_plan" {
								planBtnVar = components.ButtonSecondary
							}
							components.Button("以实验计划为准", planBtnVar).OnClick(func() {
								draft.ConflictResolution = "use_plan"
								draft.ErrorMsg = ""
								refreshAnalysis()
							})
							impBtnVar := components.ButtonOutline
							if draft.ConflictResolution == "use_imported" {
								impBtnVar = components.ButtonSecondary
							}
							components.Button("以导入文件为准", impBtnVar).OnClick(func() {
								draft.ConflictResolution = "use_imported"
								draft.ErrorMsg = ""
								refreshAnalysis()
							})
						})
					})
				}

				// P0-01: Duplicate re-import & Overwrite confirmation gates
				if draft.DuplicateBatchID != "" {
					dupSig := a.pool().Bool("imp-dup:"+relPath, &draft.AllowDuplicateImport)
					components.Checkbox(dupSig, fmt.Sprintf("检测到与批次 %s 相同 SHA-256 的文件，仍要重复导入", draft.DuplicateBatchID))
				}
				if len(draft.OverwriteConflicts) > 0 {
					ovSig := a.pool().Bool("imp-ov:"+relPath, &draft.AllowOverwriteExisting)
					components.Checkbox(ovSig, fmt.Sprintf("允许覆盖 %d 个已有非空读数并记录覆盖审计历史", len(draft.OverwriteConflicts)))
				}

				ui.Text("原文件将归档至 ./assets/ 并写入批次 SHA-256 与导入时间戳。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

				errSig := a.pool().String("imp-err:"+relPath, &draft.ErrorMsg)
				ui.Dynamic(func() {
					if msg := errSig.Get(); msg != "" {
						kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, msg, "", nil)
					}
				})

				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Button("取消", components.ButtonGhost).OnClick(func() {
						a.setPlateImportDraft(nil)
					})
					if draft.DocChangedConcurrently {
						components.Button("刷新文档状态", components.ButtonOutline).OnClick(func() {
							if ldNow, lErr := a.docStore.Open(draft.RelPath); lErr == nil && ldNow != nil {
								draft.PreviewDocHash = docSourceSHA256(ldNow.Source)
								draft.Plates, draft.ExistingTables = collectDocPlatesAndTables(ldNow.Parsed)
								draft.DocChangedConcurrently = false
								draft.ErrorMsg = ""
								errSig.Set("")
								curDoc = ldNow.Parsed
								refreshAnalysis()
							}
						})
					}
					ui.Dynamic(func() {
						confirmLbl := "确认导入"
						if errSig.Get() != "" {
							confirmLbl = "重试导入"
						}
						components.Button(confirmLbl, components.ButtonPrimary).OnClick(func() {
							_, _ = a.commitPlateImportDraft(draft)
						})
					})
				})
			})
		})
	})
	if !draft.Open {
		a.setPlateImportDraft(nil)
	}
}

func (a *app) shareDocument(relPath string, doc *asterdoc.Document) error {
	if a == nil || a.vault == nil || doc == nil {
		return errors.New("文档未就绪")
	}
	title := docDisplayTitle(doc, relPath)
	shareDir := filepath.Join(a.vault.Root, ".asterlab", "cache", "share")
	_ = os.MkdirAll(shareDir, 0o755)
	pdfPath := filepath.Join(shareDir, sanitizeExportStem(title)+".pdf")
	f, err := os.Create(pdfPath)
	exportBytesPath := ""
	exportFilter := mygo.FileFilter{Name: "PDF", Extensions: []string{"pdf"}}
	if err == nil {
		pdfErr := asterdoc.ExportDocumentPDF(f, doc, asterdoc.DocumentPDFOptions{
			Title:   title,
			BaseDir: a.vault.Root,
		})
		_ = f.Close()
		if pdfErr == nil {
			exportBytesPath = pdfPath
		} else {
			_ = os.Remove(pdfPath)
		}
	}
	if exportBytesPath == "" {
		// Fallback to sharing raw .md if headless environment has no CJK PDF font.
		notePath := filepath.Join(shareDir, sanitizeExportStem(title)+".md")
		if wErr := asterdoc.WriteFileAtomic(notePath, []byte(doc.Source)); wErr != nil {
			return wErr
		}
		exportBytesPath = notePath
		exportFilter = mygo.FileFilter{Name: "实验笔记 (Markdown)", Extensions: []string{"md"}}
	}
	err = a.ShareFile(exportBytesPath, title)
	if errors.Is(err, errors.ErrUnsupported) {
		raw, rErr := os.ReadFile(exportBytesPath)
		if rErr != nil {
			return rErr
		}
		_, err = a.saveExportBytes(filepath.Base(exportBytesPath), "保存分享文件", exportFilter, raw)
		return err
	}
	return err
}

func isTidyMetaColumnKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "", "id", "plate_id", "well", "well_id", "sample", "sample_id", "group", "role",
		"timepoint", "time", "replicate", "rep", "bio_replicate", "biological_replicate",
		"bio_rep", "tech_replicate", "technical_replicate", "tech_rep", "replicate_kind",
		"import_batch_id", "excluded", "exclude_reason", "reason", "note", "qualifier":
		return true
	}
	return false
}

func classifyRawCellValue(rawVal any, hasVal bool) (val float64, status string, missing bool, rawStr string) {
	if !hasVal || rawVal == nil {
		return 0, "missing", true, ""
	}
	switch v := rawVal.(type) {
	case float64:
		if math.IsInf(v, 0) {
			return 0, "overflow", true, fmt.Sprint(v)
		}
		if math.IsNaN(v) {
			return 0, "missing", true, "NaN"
		}
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return v, "ok", false, ""
	case float32:
		f := float64(v)
		if math.IsInf(f, 0) {
			return 0, "overflow", true, fmt.Sprint(v)
		}
		if math.IsNaN(f) {
			return 0, "missing", true, "NaN"
		}
		if f == 0 {
			return 0, "zero", false, "0"
		}
		return f, "ok", false, ""
	case int:
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return float64(v), "ok", false, ""
	case int64:
		if v == 0 {
			return 0, "zero", false, "0"
		}
		return float64(v), "ok", false, ""
	default:
		s := strings.TrimSpace(fmt.Sprint(rawVal))
		if labio.IsOverflowValue(s) {
			return 0, "overflow", true, s
		}
		if labio.IsMissingValue(s) {
			return 0, "missing", true, s
		}
		if f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64); err == nil {
			if math.IsInf(f, 0) {
				return 0, "overflow", true, s
			}
			if math.IsNaN(f) {
				return 0, "missing", true, s
			}
			if f == 0 {
				return 0, "zero", false, "0"
			}
			return f, "ok", false, ""
		}
		return 0, "missing", true, s
	}
}

func buildTidyObservationsFromDoc(doc *asterdoc.Document, docTitle, onlyTableID string) []labio.TidyObservation {
	if doc == nil {
		return nil
	}
	groupNames := map[string]string{}
	groupRoles := map[string]string{}
	groupIndepN := map[string]int{}
	groupByLower := map[string]asterdoc.SciGroup{}
	for _, g := range doc.GroupList() {
		name := firstNonEmpty(g.Name, g.ID)
		groupNames[g.ID] = name
		groupRoles[g.ID] = g.Role
		sg := asterdoc.SciGroup{ID: g.ID, Name: name, Role: g.Role}
		if g.ID != "" {
			groupByLower[strings.ToLower(strings.TrimSpace(g.ID))] = sg
		}
		if g.Name != "" {
			groupByLower[strings.ToLower(strings.TrimSpace(g.Name))] = sg
		}
	}
	experimentalUnit := ""
	for _, m := range doc.Modules {
		switch m.Kind {
		case "experiment":
			if u := strings.TrimSpace(stringField(m.Data, "experimental_unit")); u != "" {
				experimentalUnit = u
			}
		case "group":
			if n, ok := asFloat(m.Data["independent_n"]); ok && n > 0 {
				if gid := stringField(m.Data, "id"); gid != "" {
					groupIndepN[gid] = int(n)
				}
			}
		case "group_table":
			if rows, ok := m.Data["rows"].([]any); ok {
				for _, rr := range rows {
					if rm, ok := rr.(map[string]any); ok {
						if n, ok := asFloat(rm["independent_n"]); ok && n > 0 {
							if gid := stringField(rm, "id"); gid != "" {
								groupIndepN[gid] = int(n)
							}
						}
					}
				}
			}
		}
	}
	graph := asterdoc.CachedBuildSciGraph(doc)

	type plateMeta struct {
		plate          *asterdoc.Plate
		timepoint      string
		excludedSet    map[string]bool
		excludeReasons map[string]string
		samples        map[string]string
		replicates     map[string]int
		roles          map[string]string
		explicitBio    map[string]int // well -> explicit bio_replicate from plate layers/bio_replicates
		verifiedBio    map[string]int // groupID + "\x00" + unitKey -> 1-based bio replicate ONLY when backed by SciGraph experimental_unit + independent_n
	}
	platesByID := map[string]plateMeta{}
	recordPlate := func(id string, data map[string]any, pl *asterdoc.Plate) {
		if id == "" {
			return
		}
		pm := plateMeta{
			plate:          pl,
			timepoint:      stringField(data, "timepoint"),
			excludedSet:    map[string]bool{},
			excludeReasons: map[string]string{},
			samples:        map[string]string{},
			replicates:     map[string]int{},
			roles:          map[string]string{},
			explicitBio:    map[string]int{},
			verifiedBio:    map[string]int{},
		}
		if pl != nil {
			if pm.timepoint == "" {
				pm.timepoint = pl.Timepoint
			}
			for _, w := range pl.ExcludedWells {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					pm.excludedSet[uw] = true
				}
			}
			for w, s := range pl.Samples {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(s) != "" {
					pm.samples[uw] = strings.TrimSpace(s)
				}
			}
			for w, r := range pl.Replicates {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && r > 0 {
					pm.replicates[uw] = r
				}
			}
			for w, r := range pl.Roles {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" && strings.TrimSpace(r) != "" {
					pm.roles[uw] = strings.TrimSpace(r)
				}
			}
		}
		if brMap, ok := data["bio_replicates"].(map[string]any); ok {
			for w, bv := range brMap {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if n, ok := asFloat(bv); ok && n > 0 {
						pm.explicitBio[uw] = int(n)
					}
				}
			}
		}
		if layersMap, ok := data["layers"].(map[string]any); ok {
			if brLayer, ok := layersMap["bio_replicate"].(map[string]any); ok {
				for w, bv := range brLayer {
					if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
						if n, ok := asFloat(bv); ok && n > 0 {
							pm.explicitBio[uw] = int(n)
						}
					}
				}
			}
		}
		if erMap, ok := data["exclude_reasons"].(map[string]any); ok {
			for w, rv := range erMap {
				if uw := strings.ToUpper(strings.TrimSpace(w)); uw != "" {
					if rStr := strings.TrimSpace(fmt.Sprint(rv)); rStr != "" && rStr != "<nil>" {
						pm.excludeReasons[uw] = rStr
					}
				}
			}
		}
		if ewRaw, ok := data["excluded_wells"].([]any); ok {
			for _, w := range ewRaw {
				if uw := strings.ToUpper(strings.TrimSpace(fmt.Sprint(w))); uw != "" {
					pm.excludedSet[uw] = true
				}
			}
		}
		// P0-04 Anti-pseudoreplication: NEVER auto-infer BioReplicate purely from distinct SampleIDs.
		// Populate verifiedBio ONLY when backed by a verified SciGraph experimental-unit relationship:
		// explicit experimental_unit + group independent_n > 0 matching distinct biological units in that group.
		if experimentalUnit != "" && graph != nil {
			wellsByGroup := map[string][]string{}
			for _, u := range graph.Units {
				if u.PlateID == id && !u.Blank && !u.Excluded && u.GroupID != "" {
					wellsByGroup[u.GroupID] = append(wellsByGroup[u.GroupID], u.WellID)
				}
			}
			expUnitLower := strings.ToLower(strings.TrimSpace(experimentalUnit))
			isWellUnit := expUnitLower == "well" || expUnitLower == "孔" || strings.Contains(expUnitLower, "单孔")
			for gid, wells := range wellsByGroup {
				indN := groupIndepN[gid]
				if indN <= 0 {
					continue
				}
				sort.Strings(wells)
				distinctUnits := make([]string, 0, len(wells))
				seenUnit := map[string]bool{}
				allHaveExplicitSample := true
				for _, w := range wells {
					sid := pm.samples[w]
					if sid == "" || strings.EqualFold(sid, w) {
						allHaveExplicitSample = false
						if isWellUnit {
							sid = w
						} else {
							continue
						}
					}
					if !seenUnit[sid] {
						seenUnit[sid] = true
						distinctUnits = append(distinctUnits, sid)
					}
				}
				if (allHaveExplicitSample || isWellUnit) && len(distinctUnits) == indN {
					for i, unitKey := range distinctUnits {
						pm.verifiedBio[gid+"\x00"+unitKey] = i + 1
					}
				}
			}
		}
		platesByID[id] = pm
	}

	var dataTables []map[string]any
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			recordPlate(m.ID, m.Data, m.Plate)
		case "data_table":
			dataTables = append(dataTables, m.Data)
		case "step":
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					bm, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					switch stringField(bm, "kind") {
					case "plate":
						recordPlate(stringField(bm, "id"), bm, nil)
					case "data_table":
						dataTables = append(dataTables, bm)
					}
				}
			}
		}
	}

	type tidyMetricCol struct {
		key      string
		label    string
		unit     string
		dataKind string
		formula  string
	}

	var out []labio.TidyObservation
	onlyID := strings.TrimSpace(onlyTableID)
	for _, dt := range dataTables {
		tableID := stringField(dt, "id")
		if onlyID != "" && tableID != onlyID {
			continue
		}

		// NEVER fall back to defaultPlateID / graph.PrimaryPlate().
		plateID := firstNonEmpty(stringField(dt, "container_ref"), stringField(dt, "plate_id"))
		if plateID == "" {
			if sr := stringField(dt, "source_ref"); strings.HasPrefix(sr, "@plate.") {
				plateID = strings.TrimPrefix(sr, "@plate.")
			}
		}
		pm, hasPlateMeta := platesByID[plateID]

		rows, _ := dt["rows"].([]any)
		var metricCols []tidyMetricCol
		seenMetricKeys := map[string]bool{}
		if cols, ok := dt["columns"].([]any); ok {
			for _, rc := range cols {
				cm, _ := rc.(map[string]any)
				if cm == nil {
					continue
				}
				k := stringField(cm, "key")
				if isTidyMetaColumnKey(k) {
					continue
				}
				vk := stringField(cm, "value_kind")
				switch vk {
				case "number":
					seenMetricKeys[k] = true
					dk := firstNonEmpty(stringField(cm, "data_kind"), "raw")
					metricCols = append(metricCols, tidyMetricCol{
						key:      k,
						label:    firstNonEmpty(stringField(cm, "label"), k),
						unit:     stringField(cm, "unit"),
						dataKind: dk,
					})
				case "formula":
					seenMetricKeys[k] = true
					metricCols = append(metricCols, tidyMetricCol{
						key:      k,
						label:    firstNonEmpty(stringField(cm, "label"), k),
						unit:     stringField(cm, "unit"),
						dataKind: "derived",
						formula:  stringField(cm, "formula"),
					})
				}
			}
		}
		if len(metricCols) == 0 {
			// Fallback: inspect undeclared numeric/overflow keys in deterministic sorted order.
			candKeys := map[string]bool{}
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					for k, v := range rm {
						if isTidyMetaColumnKey(k) || seenMetricKeys[k] {
							continue
						}
						if _, ok := asFloat(v); ok || labio.IsOverflowValue(fmt.Sprint(v)) {
							candKeys[k] = true
						}
					}
				}
			}
			sorted := make([]string, 0, len(candKeys))
			for k := range candKeys {
				sorted = append(sorted, k)
			}
			sort.Strings(sorted)
			for _, k := range sorted {
				lbl := k
				if len(sorted) == 1 && k == "value" {
					lbl = firstNonEmpty(stringField(dt, "title"), k)
				}
				metricCols = append(metricCols, tidyMetricCol{
					key:      k,
					label:    lbl,
					dataKind: "raw",
				})
			}
		}
		if len(metricCols) == 0 {
			metricCols = append(metricCols, tidyMetricCol{
				key:      "value",
				label:    firstNonEmpty(stringField(dt, "title"), "value"),
				dataKind: "raw",
			})
		}

		for _, rr := range rows {
			rm, _ := rr.(map[string]any)
			if rm == nil {
				continue
			}
			well := strings.ToUpper(strings.TrimSpace(firstNonEmpty(stringField(rm, "well"), stringField(rm, "well_id"))))
			var grp, groupID, unitGroupName, role, sampleID, excludeReason string
			var bioRep, techRep int
			var excluded bool

			if plateID != "" && well != "" {
				var unit asterdoc.SciUnit
				hasUnit := false
				if graph != nil {
					unit, hasUnit = graph.UnitByPlateWell[plateID+":"+well]
				}
				if hasUnit {
					groupID = unit.GroupID
					unitGroupName = firstNonEmpty(unit.GroupName, unit.GroupID)
					grp = unitGroupName
					role = groupRoles[unit.GroupID]
					if unit.Blank {
						role = "blank"
					}
					sampleID = unit.SampleID
					techRep = unit.RepIndex
					if unit.Excluded {
						excluded = true
					}
				}
				if hasPlateMeta {
					if pm.samples[well] != "" && sampleID == "" {
						sampleID = pm.samples[well]
					}
					if pm.replicates[well] > 0 {
						techRep = pm.replicates[well]
					}
					if pm.roles[well] != "" && role == "" {
						role = pm.roles[well]
					}
					if pm.excludedSet[well] {
						excluded = true
					}
					if r := pm.excludeReasons[well]; r != "" {
						excludeReason = r
					}
					if eb := pm.explicitBio[well]; eb > 0 {
						bioRep = eb
					} else {
						unitKey := sampleID
						if unitKey == "" {
							unitKey = well
						}
						if bi := pm.verifiedBio[groupID+"\x00"+unitKey]; bi > 0 {
							bioRep = bi
						}
					}
				}
			}

			if g := stringField(rm, "group"); g != "" {
				sameAsUnit := (groupID != "" && strings.EqualFold(g, groupID)) ||
					(unitGroupName != "" && strings.EqualFold(g, unitGroupName))
				if sameAsUnit {
					grp = unitGroupName
				} else if sg, ok := groupByLower[strings.ToLower(strings.TrimSpace(g))]; ok {
					grp = sg.Name
					role = sg.Role
				} else {
					// Row group overrides plate group without matching doc group: NEVER inherit stale unit role (e.g., control).
					grp = g
					role = ""
				}
			}
			if r := stringField(rm, "role"); r != "" {
				role = r
			}
			if sid := firstNonEmpty(stringField(rm, "sample_id"), stringField(rm, "sample")); sid != "" {
				sampleID = sid
			}
			// P0-04: NEVER auto-infer BioReplicate from distinct SampleIDs; only accept explicit declaration or verified SciGraph relationship.
			if br, ok := asFloat(firstNonEmpty(stringField(rm, "bio_replicate"), stringField(rm, "biological_replicate"), stringField(rm, "bio_rep"))); ok && br > 0 {
				bioRep = int(br)
			}

			if tr, ok := asFloat(firstNonEmpty(stringField(rm, "tech_replicate"), stringField(rm, "technical_replicate"), stringField(rm, "tech_rep"))); ok && tr > 0 {
				techRep = int(tr)
			} else if rv, ok := asFloat(firstNonEmpty(stringField(rm, "replicate"), stringField(rm, "rep"))); ok && rv > 0 {
				techRep = int(rv)
			}

			tp := firstNonEmpty(stringField(rm, "timepoint"), stringField(rm, "time"))
			if tp == "" && hasPlateMeta {
				tp = pm.timepoint
			}

			if exB, ok := rm["excluded"].(bool); ok && exB {
				excluded = true
			} else if exS := strings.ToLower(stringField(rm, "excluded")); exS == "true" || exS == "1" {
				excluded = true
			}
			if r := firstNonEmpty(stringField(rm, "exclude_reason"), stringField(rm, "reason")); r != "" {
				excludeReason = r
			}
			if excluded && excludeReason == "" {
				excludeReason = "excluded_well"
			}

			// Collect numeric variables for formula evaluation
			rowVars := map[string]float64{}
			for k, v := range rm {
				if num, ok := asFloat(v); ok && !math.IsNaN(num) && !math.IsInf(num, 0) {
					rowVars[k] = num
				}
			}

			for _, mc := range metricCols {
				var val float64
				var status, rawStr string
				var missing bool

				if mc.dataKind == "derived" && mc.formula != "" {
					if evalRes, evalErr := asterdoc.EvalFormula(mc.formula, rowVars); evalErr == nil && !math.IsNaN(evalRes) && !math.IsInf(evalRes, 0) {
						val = evalRes
						if val == 0 {
							status = "zero"
						} else {
							status = "ok"
						}
					} else {
						rawVal, hasVal := rm[mc.key]
						val, status, missing, rawStr = classifyRawCellValue(rawVal, hasVal)
					}
				} else {
					rawVal, hasVal := rm[mc.key]
					if !hasVal && mc.key == "value" && len(metricCols) == 1 {
						for _, alt := range []string{"value", "reading", "od450", "ct"} {
							if v, ok := rm[alt]; ok {
								rawVal, hasVal = v, true
								break
							}
						}
					}
					val, status, missing, rawStr = classifyRawCellValue(rawVal, hasVal)
				}

				if qual := strings.TrimSpace(stringField(rm, "qualifier")); qual != "" {
					if labio.IsOverflowValue(qual) {
						status = "overflow"
						missing = true
						if rawStr == "" {
							rawStr = qual
						}
					} else if labio.IsMissingValue(qual) {
						status = "missing"
						missing = true
						if rawStr == "" {
							rawStr = qual
						}
					}
				}

				repKind := "unclassified"
				switch {
				case bioRep > 0 && techRep > 0:
					repKind = "biological_and_technical"
				case bioRep > 0:
					repKind = "biological"
				case techRep > 0:
					repKind = "technical"
				}

				out = append(out, labio.TidyObservation{
					Experiment:    docTitle,
					TableID:       tableID,
					PlateID:       plateID,
					SampleID:      sampleID,
					Well:          well,
					Group:         grp,
					Role:          role,
					BioReplicate:  bioRep,
					TechReplicate: techRep,
					ReplicateKind: repKind,
					Replicate:     techRep,
					Timepoint:     tp,
					Metric:        mc.label,
					Value:         val,
					ValueStatus:   status,
					Missing:       missing,
					RawValue:      rawStr,
					Unit:          mc.unit,
					DataKind:      mc.dataKind,
					Excluded:      excluded,
					ExcludeReason: excludeReason,
				})
			}
		}
	}
	return out
}

func buildDocxDocumentFromAsterDoc(doc *asterdoc.Document, title, vaultRoot string) labio.DocxDocument {
	out := labio.DocxDocument{Title: title}
	if doc == nil {
		return out
	}
	if fm, _, ok := asterdoc.ScanFrontmatter(doc.Source); ok {
		if fm.ScheduledDate != "" {
			out.Metadata = append(out.Metadata, labio.DocxMetaKV{Key: "计划日期", Value: fm.ScheduledDate})
		}
		if fm.Stage != "" {
			out.Metadata = append(out.Metadata, labio.DocxMetaKV{Key: "阶段状态", Value: fm.Stage})
		}
	}
	fnDoc := asterdoc.ParseFootnotes(doc.Source)
	fnNumByID := map[string]int{}
	if fnDoc != nil {
		for _, e := range fnDoc.Entries {
			out.Footnotes = append(out.Footnotes, e.Body)
			fnNumByID[e.ID] = len(out.Footnotes)
		}
	}

	segs := asterdoc.SplitDocumentSegments(doc.Source, doc)
	var curSec *labio.DocxSection
	ensureSec := func() *labio.DocxSection {
		if curSec == nil {
			out.Sections = append(out.Sections, labio.DocxSection{Heading: "实验内容", Level: 1})
			curSec = &out.Sections[len(out.Sections)-1]
		}
		return curSec
	}
	for _, seg := range segs {
		switch seg.Kind {
		case asterdoc.SegmentProse:
			for _, ln := range strings.Split(seg.Text, "\n") {
				tr := strings.TrimSpace(ln)
				if tr == "" || strings.HasPrefix(tr, "[^") && strings.Contains(tr, "]:") {
					continue
				}
				if hs, isStep := asterdoc.ParseHeadingStepLine(tr); isStep {
					lvl := 1
					if hs.Level > 1 {
						lvl = 2
					}
					out.Sections = append(out.Sections, labio.DocxSection{Heading: hs.Title, Level: lvl})
					curSec = &out.Sections[len(out.Sections)-1]
					continue
				}
				if strings.HasPrefix(tr, "#") {
					lvl := len(tr) - len(strings.TrimLeft(tr, "#"))
					if lvl < 1 {
						lvl = 1
					} else if lvl > 3 {
						lvl = 3
					}
					heading := strings.TrimSpace(strings.TrimLeft(tr, "#"))
					if heading != "" {
						out.Sections = append(out.Sections, labio.DocxSection{Heading: heading, Level: lvl})
						curSec = &out.Sections[len(out.Sections)-1]
					}
					continue
				}
				sec := ensureSec()
				if strings.HasPrefix(tr, "- ") || strings.HasPrefix(tr, "* ") {
					sec.Bullets = append(sec.Bullets, strings.TrimSpace(tr[2:]))
					continue
				}
				var fnIDs []int
				for id, num := range fnNumByID {
					if strings.Contains(tr, "[^"+id+"]") {
						fnIDs = append(fnIDs, num)
					}
				}
				sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: tr, FootnoteIDs: fnIDs})
			}
		case asterdoc.SegmentModule:
			if seg.Module == nil {
				continue
			}
			sec := ensureSec()
			appendModuleToDocxSection(sec, seg.Module.Kind, seg.Module.Data, seg.Module.Plate, vaultRoot)
		}
	}
	return out
}

func appendModuleToDocxSection(sec *labio.DocxSection, kind string, data map[string]any, plate *asterdoc.Plate, vaultRoot string) {
	switch kind {
	case "step":
		title := stringField(data, "title")
		if title != "" {
			sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: title})
		}
		if blks, ok := data["blocks"].([]any); ok {
			for _, raw := range blks {
				if bm, ok := raw.(map[string]any); ok {
					appendModuleToDocxSection(sec, stringField(bm, "kind"), bm, nil, vaultRoot)
				}
			}
		}
	case "group_table":
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: []string{"组别", "角色", "条件", "样本量"}}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					nStr := firstNonEmpty(fmt.Sprint(rm["independent_n"]), fmt.Sprint(rm["technical_repeats"]))
					if nStr == "<nil>" {
						nStr = ""
					}
					tbl.Rows = append(tbl.Rows, []string{stringField(rm, "name"), stringField(rm, "role"), stringField(rm, "condition"), nStr})
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "param_table":
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: []string{"参数", "设定值", "单位", "实测值"}}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					tbl.Rows = append(tbl.Rows, []string{stringField(rm, "label"), stringField(rm, "value"), stringField(rm, "unit"), stringField(rm, "actual")})
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "data_table":
		var headers, keys []string
		if cols, ok := data["columns"].([]any); ok {
			for _, rc := range cols {
				if cm, ok := rc.(map[string]any); ok {
					keys = append(keys, stringField(cm, "key"))
					headers = append(headers, firstNonEmpty(stringField(cm, "label"), stringField(cm, "key")))
				}
			}
		}
		if len(headers) == 0 {
			headers = []string{"well", "value"}
			keys = []string{"well", "value"}
		}
		tbl := labio.DocxTable{Caption: stringField(data, "title"), Headers: headers}
		if rows, ok := data["rows"].([]any); ok {
			for _, rr := range rows {
				if rm, ok := rr.(map[string]any); ok {
					rowVals := make([]string, len(keys))
					for i, k := range keys {
						rowVals[i] = stringField(rm, k)
					}
					tbl.Rows = append(tbl.Rows, rowVals)
				}
			}
		}
		sec.Tables = append(sec.Tables, tbl)
	case "plate":
		if plate != nil {
			tbl := labio.DocxTable{Caption: firstNonEmpty(plate.Title, fmt.Sprintf("%d 孔板布局", plate.Format)), Headers: []string{"组别", "分配孔位"}}
			for g, ws := range plate.Groups {
				tbl.Rows = append(tbl.Rows, []string{g, strings.Join(ws, ", ")})
			}
			if len(tbl.Rows) > 0 {
				sec.Tables = append(sec.Tables, tbl)
			}
		}
	case "figure":
		src := stringField(data, "src")
		capText := firstNonEmpty(stringField(data, "caption"), stringField(data, "title"))
		if src != "" && vaultRoot != "" && strings.EqualFold(filepath.Ext(src), ".png") {
			abs := filepath.Join(vaultRoot, filepath.FromSlash(strings.TrimPrefix(src, "./")))
			if b, err := os.ReadFile(abs); err == nil {
				sec.Figures = append(sec.Figures, labio.DocxFigure{Caption: capText, PNGBytes: b})
			}
		} else if capText != "" {
			sec.Paragraphs = append(sec.Paragraphs, labio.DocxPara{Text: "[附图] " + capText})
		}
	}
}

func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func (a *app) renderPlanVsActualReviewView(

	tok theme.Tokens,
	tab shell.WorkspaceTab,
	ld *vault.LiveDocument,
	docTitle, docDate, docStatus string,
	applyLiveSource func(string),
) {
	now := time.Now()
	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	var pinnedPlanDoc *asterdoc.Document
	if strings.TrimSpace(fm.PlanSnapshot) != "" {
		if snapSrc, ok := a.loadPinnedPlanSnapshot(tab.FilePath, fm.PlanSnapshot); ok {
			if pDoc, err := asterdoc.Parse(snapSrc); err == nil {
				pinnedPlanDoc = pDoc
			}
		}
	}
	rev := asterdoc.BuildPlanVsActualReview(ld.Parsed, pinnedPlanDoc, fm.PlanSnapshot, now)
	actualProj := rev.ActualProj
	runs := a.loadRunsForDesign(tab.FilePath)

	mobileLayout := a.shell != nil && a.shell.PeekMobileLayout()
	activeMobileToastIsMobile = mobileLayout
	if mobileLayout {
		a.renderMobileTopToastOverlay(tok)
	}
	revScroll := ui.ScrollView().Key("review-scroll:" + tab.ID).AlwaysBounce().Style(style.Width(style.Fill), style.Height(style.Fill))
	if mobileLayout && a.shell != nil {
		revScroll.TrackScroll(a.shell.MobileContentScrollState()).
			ScrollbarInsets(style.Pad(a.shell.MobileTopReserve(), 0, a.shell.MobileBottomReserve(), 0))
		theme.ApplyEdgeFadeY(revScroll, tok, false, true)
	}
	revScroll.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
			revPad := style.Padding(float32(tok.Spacing24))
			if mobileLayout && a.shell != nil {
				revPad = style.Padding(
					a.shell.MobileTopReserve()+float32(tok.Spacing8),
					float32(tok.Spacing12),
					a.shell.MobileBottomReserve()+float32(tok.Spacing24),
					float32(tok.Spacing12),
				)
			}
			ui.Column().Style(style.Width(style.Fill), style.MaxWidth(860), revPad, style.Gap(float32(tok.Spacing16))).Children(func() {
				// 1. Header + Explicit Experiment Completion Action
				// When independent runs exist, renderScientificRunReviewPanel owns the single
				// experiment title and single Primary CTA ("完成本次执行"), so keep this top
				// utility row strictly free of a duplicate title or competing black button.
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(docTitle).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
						meta := "计划 vs 实际回顾"
						if len(runs) > 0 {
							meta += fmt.Sprintf(" · 共 %d 次执行", len(runs))
						} else {
							switch rev.SnapshotState {
							case asterdoc.PlanSnapshotLocked:
								meta += " · 原计划快照已锁定"
							case asterdoc.PlanSnapshotMissing:
								meta += " · 原计划快照缺失"
							default:
								meta += " · 尚未启动执行"
							}
						}
						ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						repBtn := components.Button("导出报告 ▾", components.ButtonSecondary)
						kit.PopoverMenuButton(repBtn, func(m *ui.Menu) {
							if len(runs) > 0 {
								selRun := a.selectedReviewRunForDesign(tab.FilePath)
								if selRun != nil {
									frozenDoc, fErr := asterdoc.Parse(selRun.FrozenDesignSource)
									frozenErrText := func() string {
										if fErr != nil {
											return fErr.Error()
										}
										return "冻结文档为空"
									}
									m.Item(fmt.Sprintf("导出第 %d 次执行冻结 Tidy CSV…", selRun.RunNumber)).OnClick(func() {
										hasRunReadout := false
										for _, rop := range selRun.Operations {
											if rop.Readout != nil && len(rop.Readout.Rows) > 0 && !rop.Readout.ManualSummaryOnly {
												hasRunReadout = true
												break
											}
										}
										if hasRunReadout {
											csvBytes, err := asterdoc.ExportRunTidyCSV(selRun, "")
											if err != nil {
												addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
												return
											}
											stem := sanitizeExportStem(docTitle) + fmt.Sprintf("-run%d-tidy.csv", selRun.RunNumber)
											if _, err := a.saveExportBytes(stem, "导出本次执行 Tidy CSV", mygo.FileFilter{Name: "CSV", Extensions: []string{"csv"}}, csvBytes); err != nil {
												addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
											}
											return
										}
										if fErr != nil || frozenDoc == nil {
											addPageToast("冻结设计解析失败，无法导出："+frozenErrText(), "warning")
											return
										}
										if err := a.exportDocumentTidyCSV(tab.FilePath, frozenDoc, ""); err != nil {
											addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
										}
									})
									buildParsedRunExportDoc := func() (*asterdoc.Document, error) {
										exportSrc := buildRunExportSource(selRun)
										if strings.TrimSpace(exportSrc) == "" {
											return frozenDoc, fErr
										}
										ed, eErr := asterdoc.Parse(exportSrc)
										if eErr != nil || ed == nil {
											if frozenDoc != nil {
												return frozenDoc, nil
											}
											return nil, eErr
										}
										return ed, nil
									}
									m.Item(fmt.Sprintf("导出第 %d 次执行完整报告 Word (.docx)…", selRun.RunNumber)).OnClick(func() {
										exportDoc, eErr := buildParsedRunExportDoc()
										if eErr != nil || exportDoc == nil {
											addPageToast("冻结设计解析失败，无法导出："+frozenErrText(), "warning")
											return
										}
										if err := a.exportDocumentDocx(tab.FilePath, exportDoc); err != nil {
											if a.shell != nil {
												a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出 Word 失败：" + err.Error()})
											} else {
												addPageToast("导出 Word 失败："+err.Error(), "warning")
											}
										}
									})
									m.Item(fmt.Sprintf("导出第 %d 次执行完整报告 PDF 执行单…", selRun.RunNumber)).OnClick(func() {
										exportDoc, eErr := buildParsedRunExportDoc()
										if eErr != nil || exportDoc == nil {
											addPageToast("冻结设计解析失败，无法导出："+frozenErrText(), "warning")
											return
										}
										a.startDocumentPDFExport(fmt.Sprintf("%s-Run%d", docTitle, selRun.RunNumber), "", "", a.vault.Root, exportDoc)
									})
									m.Item(fmt.Sprintf("导出第 %d 次执行完整报告 Markdown (.md)…", selRun.RunNumber)).OnClick(func() {
										if fErr != nil || frozenDoc == nil {
											addPageToast("冻结设计解析失败，无法导出："+frozenErrText(), "warning")
											return
										}
										if err := a.exportDocumentMarkdown(tab.FilePath, frozenDoc, selRun); err != nil {
											if a.shell != nil {
												a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出 Markdown 失败：" + err.Error()})
											} else {
												addPageToast("导出 Markdown 失败："+err.Error(), "warning")
											}
										}
									})
								}
							} else if ld.Parsed != nil {
								m.Item("导出 Tidy CSV（全部数据表）…").OnClick(func() {
									if err := a.exportDocumentTidyCSV(tab.FilePath, ld.Parsed, ""); err != nil {
										addPageToast("导出 Tidy CSV 失败："+err.Error(), "warning")
									}
								})
								m.Item("导出 Word 报告 (.docx)…").OnClick(func() {
									if err := a.exportDocumentDocx(tab.FilePath, ld.Parsed); err != nil {
										addPageToast("导出 Word 报告失败："+err.Error(), "warning")
									}
								})
								m.Item("导出 PDF 执行单…").OnClick(func() {
									a.startDocumentPDFExport(docTitle, "", "", a.vault.Root, ld.Parsed)
								})
							}
						})
						if len(runs) == 0 {
							if docStatus != "completed" {
								if !a.isDocumentSealed(tab.FilePath) {
									components.ButtonWith("标记完成", components.ButtonOptions{
										Variant:     components.ButtonPrimary,
										LeadingIcon: lucide.Check(),
									}).OnClick(func() {
										next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, "completed")
										applyLiveSource(next)
									})
								}
							} else {
								components.Badge("已完成", components.BadgeSuccess)
								if !a.isDocumentSealed(tab.FilePath) {
									components.Button("重新打开执行", components.ButtonGhost).OnClick(func() {
										next := asterdoc.SetFrontmatterMetadata(ld.Source, docTitle, docDate, "in_progress")
										applyLiveSource(next)
									})
								}
							}
						} else if docStatus == "completed" {
							components.Badge("已完成", components.BadgeSuccess)
						}
					})
				})

				if len(runs) > 0 {
					a.renderScientificRunReviewPanel(tab.FilePath, docTitle, ld.Source, runs)
				} else {
					if rev.SnapshotState == asterdoc.PlanSnapshotMissing {
						kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning,
							"原计划快照缺失或损坏，以下仅展示当前方案与实际执行记录，不能替代初始计划对照。", "", nil)
					}

				// 2. Summary Strip (strictly separates Original Planned Start vs Current Planned Start vs Actual)
				doneSteps := 0
				for _, st := range actualProj.Steps {
					if st.Status == asterdoc.StepCompleted {
						doneSteps++
					}
				}
				origStartStr := "—"
				if rev.SnapshotState == asterdoc.PlanSnapshotLocked {
					if !rev.OriginalPlannedStart.IsZero() {
						origStartStr = rev.OriginalPlannedStart.Format("2006-01-02 15:04")
					} else {
						origStartStr = "未排期"
					}
				}
				actualStartStr := "尚未开始"
				if !rev.ActualStart.IsZero() {
					actualStartStr = rev.ActualStart.Format("2006-01-02 15:04")
				}
				sumStrip := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing24)))
				sumStrip.Children(func() {
					renderMetric := func(lbl, val string) {
						ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
						})
					}
					renderMetric("原计划开始", origStartStr)
					if !rev.CurrentPlannedStart.IsZero() && !rev.CurrentPlannedStart.Equal(rev.OriginalPlannedStart) {
						renderMetric("当前排期", rev.CurrentPlannedStart.Format("2006-01-02 15:04"))
					}
					renderMetric("实际开始", actualStartStr)
					renderMetric("步骤完成", fmt.Sprintf("%d / %d", doneSteps, len(actualProj.Steps)))
					renderMetric("现场观察", fmt.Sprintf("%d 条", len(actualProj.Observations)))
				})

				// 3. Step-by-Step Plan vs Actual Comparison (single hairline-divided container)
				if len(rev.Steps) > 0 {
					stepsList := ui.Column().Style(style.Width(style.Fill))
					kit.ApplyElevation(stepsList, tok, kit.ElevationCard)
					stepsList.Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider})
					stepsList.Children(func() {
						for _, st := range rev.Steps {
							st := st
							ui.Column().Key("rev-step:"+st.StepID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									dotCol := tok.BorderStrong
									stLbl := "待执行"
									stTxtCol := tok.TextMuted
									if st.DeletedFromCurrent {
										dotCol, stLbl, stTxtCol = tok.Warning, "已删除", tok.WarningText
									} else {
										switch st.Status {
										case asterdoc.StepCompleted:
											dotCol, stLbl, stTxtCol = tok.Success, "已完成", tok.SuccessText
										case asterdoc.StepInProgress:
											dotCol, stLbl, stTxtCol = tok.Accent, "进行中", tok.Accent
										case asterdoc.StepSkipped:
											dotCol, stLbl, stTxtCol = tok.Warning, "已跳过", tok.WarningText
										}
									}
									ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(dotCol), style.NoShrink(true))
									titleTxt := st.Number + " " + st.Title
									if st.Renamed && st.OriginalTitle != "" {
										titleTxt += fmt.Sprintf("（原名：%s）", st.OriginalTitle)
									}
									ui.Text(titleTxt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
									if st.AddedAfterFreeze && !st.DeletedFromCurrent {
										ui.Text("新增").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
									}
									ui.Text(stLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(stTxtCol), style.NoShrink(true))
								})

								// Planned vs Actual timestamps (never substitutes current plan for missing baseline)
								planTime := "—"
								switch {
								case rev.SnapshotState != asterdoc.PlanSnapshotLocked:
									planTime = "—"
								case st.AddedAfterFreeze:
									planTime = "新增"
								case st.HasOriginal && !st.OriginalPlannedAt.IsZero():
									planTime = st.OriginalPlannedAt.Format("01-02 15:04")
								case st.HasOriginal:
									planTime = "未排期"
								}
								actTime := "—"
								if st.DeletedFromCurrent {
									actTime = "已删除"
								} else if !st.ActualAt.IsZero() {
									actTime = st.ActualAt.Format("01-02 15:04")
								} else if !st.ForecastAt.IsZero() {
									actTime = "预计 " + st.ForecastAt.Format("01-02 15:04")
								}
								metaLine := fmt.Sprintf("原计划 %s · 实际 %s", planTime, actTime)
								if st.ChecksTotal > 0 {
									metaLine += fmt.Sprintf(" · 核对 %d/%d", st.ChecksDone, st.ChecksTotal)
								}
								ui.Text(metaLine).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))

								for oi, obs := range st.Observations {
									obs := obs
									bg := tok.Elevated
									fg := tok.Text
									tag := "观察"
									if obs.Kind == "deviation" {
										bg = tok.WarningBg
										fg = tok.WarningText
										tag = "偏离"
									}
									ui.Row().Key(fmt.Sprintf("rev-obs:%s:%d", st.StepID, oi)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
										ui.Text(tag).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg))
										if obs.Timestamp != "" {
											ui.Text(obs.Timestamp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
										}
										ui.Text(obs.Content).Style(style.FontSize(float32(tok.TextData)), style.TextColor(fg), style.Grow(1), style.MinWidth(0))
									})
								}
							})
						}
					})
				}

					// 4. Recorded Data Table Readouts Summary (single hairline-divided container)
					if ld.Parsed != nil {
						var dtMods []asterdoc.Module
						for _, m := range ld.Parsed.Modules {
							if m.Kind == "data_table" {
								dtMods = append(dtMods, m)
							}
						}
						if len(dtMods) > 0 {
							dtList := ui.Column().Style(style.Width(style.Fill))
							kit.ApplyElevation(dtList, tok, kit.ElevationCard)
							dtList.Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider})
							dtList.Children(func() {
								for _, m := range dtMods {
									rows, _ := m.Data["rows"].([]any)
									title := firstNonEmpty(fmt.Sprint(m.Data["title"]), m.ID)
									ui.Row().Key("rev-dt:"+m.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), style.Align(style.Center)).Children(func() {
										ui.Text("实测数据表 · "+title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
										ui.Spacer()
										ui.Textf("%d 条读数", len(rows)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
									})
								}
							})
						}
					}
				}
			})
		})
	})
}

type attachedFileEntry struct {
	OrigName  string
	RefPath   string
	SHA256    string
	SizeBytes int64
}

func cloneAnyMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func findBlockDataInDoc(doc *asterdoc.Document, stepID, blockID string) map[string]any {
	if doc == nil || strings.TrimSpace(blockID) == "" {
		return nil
	}
	for _, m := range doc.Modules {
		if m.ID == blockID {
			return cloneAnyMap(m.Data)
		}
		if m.Kind == "step" && (stepID == "" || m.ID == stepID) {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok && fmt.Sprint(bm["id"]) == blockID {
						return cloneAnyMap(bm)
					}
				}
			}
		}
	}
	return nil
}

func firstMapStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if m == nil {
			continue
		}
		v, exists := m[k]
		if !exists || v == nil {
			continue
		}
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" && s != "<nil>" {
			return s
		}
	}
	return ""
}

func migrateLegacyItemsToImageCompareFiles(rawItems any) []any {
	arr, ok := rawItems.([]any)
	if !ok || len(arr) == 0 {
		return nil
	}
	out := make([]any, 0, len(arr))
	for i, raw := range arr {
		im, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		path := firstMapStr(im, "path", "asset_path", "src", "file_path")
		name := firstNonEmpty(firstMapStr(im, "name", "orig_name", "label"), func() string {
			if path != "" {
				return filepath.Base(path)
			}
			return ""
		}())
		slotID := firstNonEmpty(firstMapStr(im, "slot_id", "well_id"), fmt.Sprintf("slot-%d", i+1))
		cond := firstNonEmpty(firstMapStr(im, "condition", "group"), "Control")
		ch := firstNonEmpty(firstMapStr(im, "channel"), "Merge")
		status := firstMapStr(im, "status")
		if status == "" {
			if path != "" {
				status = "captured"
			} else {
				status = "empty"
			}
		}
		entry := map[string]any{
			"slot_id":   slotID,
			"condition": cond,
			"channel":   ch,
			"fov_index": 1,
			"status":    status,
		}
		if path != "" {
			entry["path"] = path
		}
		if name != "" {
			entry["name"] = name
		}
		if sha := firstMapStr(im, "sha256"); sha != "" {
			entry["sha256"] = sha
		}
		out = append(out, entry)
	}
	return out
}

func applyAttachmentFilesToBlock(doc *asterdoc.Document, stepID, blockID, wellID string, entries []attachedFileEntry) (map[string]any, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	blockData := findBlockDataInDoc(doc, stepID, blockID)
	if blockData != nil && coreasterdoc.IsImageCompareAttachment(blockData) {
		if _, hasFiles := blockData["files"]; !hasFiles {
			if migrated := migrateLegacyItemsToImageCompareFiles(blockData["items"]); len(migrated) > 0 {
				blockData["files"] = migrated
			}
		}
		model, ok := coreasterdoc.ParseImageCompareFromAttachment(blockData)
		if !ok {
			return nil, false
		}
		targetSlot := strings.TrimSpace(wellID)
		for idx, ent := range entries {
			assigned := false
			if idx == 0 && targetSlot != "" {
				for si := range model.Slots {
					if strings.EqualFold(strings.TrimSpace(model.Slots[si].SlotID), targetSlot) {
						model.Slots[si].AssetPath = ent.RefPath
						model.Slots[si].OrigName = ent.OrigName
						model.Slots[si].SHA256 = ent.SHA256
						model.Slots[si].SizeBytes = ent.SizeBytes
						model.Slots[si].Status = "captured"
						if model.Slots[si].ScaleBarUm <= 0 {
							model.Slots[si].ScaleBarUm = model.DefaultScaleBarUm
						}
						assigned = true
						break
					}
				}
			}
			if !assigned {
				for si := range model.Slots {
					if strings.TrimSpace(model.Slots[si].AssetPath) == "" || model.Slots[si].Status == "empty" {
						model.Slots[si].AssetPath = ent.RefPath
						model.Slots[si].OrigName = ent.OrigName
						model.Slots[si].SHA256 = ent.SHA256
						model.Slots[si].SizeBytes = ent.SizeBytes
						model.Slots[si].Status = "captured"
						if model.Slots[si].ScaleBarUm <= 0 {
							model.Slots[si].ScaleBarUm = model.DefaultScaleBarUm
						}
						assigned = true
						break
					}
				}
			}
			if !assigned {
				cond := "Control"
				if len(model.Conditions) > 0 {
					cond = model.Conditions[0]
				}
				ch := "Merge"
				if len(model.Channels) > 0 {
					ch = model.Channels[0]
				}
				newSlotID := fmt.Sprintf("slot-%d", len(model.Slots)+1)
				if idx == 0 && targetSlot != "" {
					newSlotID = targetSlot
				}
				model.Slots = append(model.Slots, coreasterdoc.ImagePanelSlot{
					SlotID:     newSlotID,
					Condition:  cond,
					Channel:    ch,
					FOVIndex:   1,
					OrigName:   ent.OrigName,
					AssetPath:  ent.RefPath,
					SHA256:     ent.SHA256,
					SizeBytes:  ent.SizeBytes,
					ScaleBarUm: model.DefaultScaleBarUm,
					Status:     "captured",
				})
			}
		}
		serialized := coreasterdoc.SerializeImageCompareToAttachment(blockID, model.Title, model)
		return map[string]any{
			"files": serialized["files"],
			"items": nil,
		}, true
	}

	var existing []any
	if blockData != nil {
		if arr, ok := blockData["items"].([]any); ok {
			existing = append(existing, arr...)
		}
	}
	wellCount := 0
	for _, raw := range existing {
		if wm, ok := raw.(map[string]any); ok && wellID != "" && strings.EqualFold(fmt.Sprint(wm["well_id"]), wellID) {
			wellCount++
		}
	}
	for _, ent := range entries {
		entry := map[string]any{
			"id":    fmt.Sprintf("att-%d", len(existing)+1),
			"label": ent.OrigName,
			"src":   ent.RefPath,
		}
		if wellID != "" {
			wellCount++
			entry["well_id"] = strings.ToUpper(strings.TrimSpace(wellID))
			entry["fov_index"] = wellCount
		}
		existing = append(existing, entry)
	}
	return map[string]any{"items": existing}, true
}

func (a *app) syncViewActiveSelection(viewKey, relPath string, v *asterdoc.View, doc *asterdoc.Document) {
	if a == nil || v == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	if a.prevViewFocusedCell == nil {
		a.prevViewFocusedCell = map[string]string{}
	}
	if a.prevViewSelectedGroup == nil {
		a.prevViewSelectedGroup = map[string]string{}
	}
	if a.prevViewSelectedGroupSet == nil {
		a.prevViewSelectedGroupSet = map[string]bool{}
	}
	if v.FocusedTableCell != a.prevViewFocusedCell[viewKey] {
		a.prevViewFocusedCell[viewKey] = v.FocusedTableCell
		if modID := resolveSelectionModuleIDFromFocusKey(doc, v.FocusedTableCell); modID != "" {
			a.setDocActiveSelection(relPath, modID)
		}
	}
	if !a.prevViewSelectedGroupSet[viewKey] {
		a.prevViewSelectedGroupSet[viewKey] = true
		a.prevViewSelectedGroup[viewKey] = v.SelectedGroup
	} else if v.SelectedGroup != a.prevViewSelectedGroup[viewKey] {
		a.prevViewSelectedGroup[viewKey] = v.SelectedGroup
		if strings.TrimSpace(v.SelectedGroup) != "" {
			a.setDocActiveSelection(relPath, strings.TrimSpace(v.SelectedGroup))
		}
	}
	if curSel := a.activeSelectionForDoc(relPath); curSel != "" && doc != nil {
		if !docContainsSelectionID(doc, curSel) {
			a.setDocActiveSelection(relPath, "")
		}
	}
}

func resolveSelectionModuleIDFromFocusKey(doc *asterdoc.Document, focusKey string) string {
	if doc == nil || strings.TrimSpace(focusKey) == "" {
		return ""
	}
	parts := strings.Split(focusKey, ":")
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p != "" && docContainsSelectionID(doc, p) {
			return p
		}
	}
	return ""
}

func docContainsSelectionID(doc *asterdoc.Document, id string) bool {
	if doc == nil || strings.TrimSpace(id) == "" {
		return false
	}
	for _, g := range doc.GroupList() {
		if strings.EqualFold(g.ID, id) {
			return true
		}
	}
	for _, m := range doc.Modules {
		if strings.EqualFold(m.ID, id) {
			return true
		}
		if m.Kind == "step" {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok && strings.EqualFold(fmt.Sprint(bm["id"]), id) {
						return true
					}
				}
			}
		}
	}
	return false
}

func activeSelectionLabelForDoc(doc *asterdoc.Document, selID string) string {
	id := strings.TrimSpace(selID)
	if id == "" || doc == nil {
		return ""
	}
	for _, g := range doc.GroupList() {
		if strings.EqualFold(g.ID, id) {
			return "实验组 · " + firstNonEmpty(strings.TrimSpace(g.Name), id)
		}
	}
	for _, st := range asterdoc.CachedParseStepTree(doc.Source, doc, -1).Flat {
		if strings.EqualFold(st.ID, id) {
			return "步骤 · " + firstNonEmpty(strings.TrimSpace(st.Title), "当前步骤")
		}
	}
	kindLabel := func(kind string, data map[string]any, plate *asterdoc.Plate) string {
		title := ""
		if data != nil {
			title = strings.TrimSpace(fmt.Sprint(data["title"]))
			if title == "<nil>" {
				title = ""
			}
		}
		if title == "" && plate != nil {
			title = strings.TrimSpace(plate.Title)
		}
		switch kind {
		case "step":
			return "步骤 · " + firstNonEmpty(title, "当前步骤")
		case "plate":
			return "孔板 · " + firstNonEmpty(title, "微孔板")
		case "group_table":
			return "分组 · " + firstNonEmpty(title, "实验分组")
		case "calculator":
			return "计算 · " + firstNonEmpty(title, "实验计算")
		case "data_table":
			return "数据 · " + firstNonEmpty(title, "实验读数表")
		case "param_table":
			return "参数 · " + firstNonEmpty(title, "条件参数")
		case "attachment":
			return "附件 · " + firstNonEmpty(title, "图片与附件")
		case "figure":
			return "图示 · " + firstNonEmpty(title, "实验插图")
		default:
			return firstNonEmpty(title, "当前模块")
		}
	}
	for _, m := range doc.Modules {
		if strings.EqualFold(m.ID, id) {
			return kindLabel(m.Kind, m.Data, m.Plate)
		}
		if m.Kind == "step" && m.Data != nil {
			if blks, ok := m.Data["blocks"].([]any); ok {
				for _, raw := range blks {
					if bm, ok := raw.(map[string]any); ok && strings.EqualFold(fmt.Sprint(bm["id"]), id) {
						return kindLabel(fmt.Sprint(bm["kind"]), bm, nil)
					}
				}
			}
		}
	}
	return ""
}

func (a *app) openImportFilePath(title string, filters []mygo.FileFilter) (string, error) {
	if a != nil && a.openImportFileFn != nil {
		return a.openImportFileFn(title)
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  mygo.FocusedWindow(),
		Title:   title,
		Filters: filters,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

func (a *app) buildExperimentXLSXData(relPath string, doc *asterdoc.Document) labio.ExperimentXLSXData {
	title := docDisplayTitle(doc, relPath)
	out := labio.ExperimentXLSXData{Title: title}
	if doc == nil {
		return out
	}
	if fm, _, ok := asterdoc.ScanFrontmatter(doc.Source); ok {
		if fm.ScheduledDate != "" {
			out.Metadata = append(out.Metadata, labio.XLSXMetaRow{Key: "Scheduled Date", Value: fm.ScheduledDate})
		}
		if fm.Stage != "" {
			out.Metadata = append(out.Metadata, labio.XLSXMetaRow{Key: "Stage", Value: fm.Stage})
		}
		if fm.PlanSnapshot != "" {
			out.Metadata = append(out.Metadata, labio.XLSXMetaRow{Key: "Plan Snapshot", Value: fm.PlanSnapshot})
		}
	}
	for _, g := range doc.GroupList() {
		out.Groups = append(out.Groups, labio.XLSXGroupRow{
			ID:           g.ID,
			Name:         firstNonEmpty(g.Name, g.ID),
			Role:         g.Role,
			Condition:    g.Condition,
			IndependentN: g.IndependentN,
			TechRepeats:  g.TechnicalRepeats,
		})
	}
	for _, m := range doc.Modules {
		switch m.Kind {
		case "plate":
			if m.Plate != nil {
				pl := labio.XLSXPlateLayout{
					Title:  firstNonEmpty(m.Plate.Title, m.ID),
					Format: m.Plate.Format,
					Rows:   m.Plate.Rows,
					Cols:   m.Plate.Columns,
				}
				for groupID, coords := range m.Plate.Groups {
					for _, coord := range coords {
						pl.Cells = append(pl.Cells, labio.XLSXPlateCell{
							Coord: coord,
							Group: groupID,
						})
					}
				}
				sort.Slice(pl.Cells, func(i, j int) bool { return pl.Cells[i].Coord < pl.Cells[j].Coord })
				out.Plates = append(out.Plates, pl)
			}
		case "data_table":
			headers, rows := extractTableHeadersAndRows(m.Data)
			if len(headers) > 0 && len(rows) > 0 {
				out.RawTables = append(out.RawTables, labio.XLSXDataTable{
					Title:   firstNonEmpty(fmt.Sprint(m.Data["title"]), m.ID),
					Headers: headers,
					Rows:    rows,
				})
			}
		case "calculator":
			out.Recipes = append(out.Recipes, labio.XLSXRecipe{
				Title: firstNonEmpty(fmt.Sprint(m.Data["title"]), m.ID),
				Mode:  firstNonEmpty(fmt.Sprint(m.Data["mode"]), "formula"),
			})
		}
	}
	for _, sum := range a.cachedDocumentAnalysis(relPath, doc.Source, doc) {
		switch sum.Kind {
		case "cck8":
			if sum.CCK8 != nil {
				rows := make([][]string, 0, len(sum.CCK8.Groups))
				for _, g := range sum.CCK8.Groups {
					rows = append(rows, []string{
						g.Group,
						fmt.Sprintf("%d", g.N),
						asterdoc.FormatSciStat(g.Mean),
						asterdoc.FormatSciStat(g.SD),
						fmt.Sprintf("%.1f%%", g.RelativeActivity*100),
					})
				}
				out.AnalyzedTables = append(out.AnalyzedTables, labio.XLSXDataTable{
					Title:   sum.Title,
					Headers: []string{"Group", "Replicates", "Mean", "SD", "RelativeActivity"},
					Rows:    rows,
				})
			}
		case "qpcr":
			if sum.QPCR != nil {
				rows := make([][]string, 0, len(sum.QPCR.Groups))
				for _, g := range sum.QPCR.Groups {
					rows = append(rows, []string{
						g.SampleID,
						fmt.Sprintf("%.2f", g.DeltaDeltaCq),
						fmt.Sprintf("%.3f", g.FoldChange),
					})
				}
				out.AnalyzedTables = append(out.AnalyzedTables, labio.XLSXDataTable{
					Title:   sum.Title,
					Headers: []string{"Sample", "ddCq", "FoldChange"},
					Rows:    rows,
				})
			}
		default:
			if len(sum.Groups) > 0 {
				rows := make([][]string, 0, len(sum.Groups))
				for _, g := range sum.Groups {
					rows = append(rows, []string{
						g.Group,
						fmt.Sprintf("%d", g.TechReplicates),
						asterdoc.FormatSciStat(g.Mean),
						asterdoc.FormatSciStat(g.SD),
					})
				}
				out.AnalyzedTables = append(out.AnalyzedTables, labio.XLSXDataTable{
					Title:   sum.Title,
					Headers: []string{"Group", "Replicates", "Mean", "SD"},
					Rows:    rows,
				})
			}
		}
	}
	if obs := buildTidyObservationsFromDoc(doc, title, ""); len(obs) > 0 && len(out.RawTables) == 0 {
		rows := make([][]string, 0, len(obs))
		for _, o := range obs {
			rows = append(rows, []string{o.TableID, o.Group, o.Well, o.SampleID, o.Metric, strconv.FormatFloat(o.Value, 'g', -1, 64), o.Unit})
		}
		out.RawTables = append(out.RawTables, labio.XLSXDataTable{
			Title:   "Tidy Observations",
			Headers: []string{"Table", "Group", "Well", "Sample", "Metric", "Value", "Unit"},
			Rows:    rows,
		})
	}
	return out
}

func extractTableHeadersAndRows(data map[string]any) ([]string, [][]string) {
	if data == nil {
		return nil, nil
	}
	colsRaw, _ := data["columns"].([]any)
	rowsRaw, _ := data["rows"].([]any)
	if len(colsRaw) == 0 || len(rowsRaw) == 0 {
		return nil, nil
	}
	var keys, headers []string
	for _, c := range colsRaw {
		cm, ok := c.(map[string]any)
		if !ok {
			continue
		}
		k := strings.TrimSpace(fmt.Sprint(cm["key"]))
		lbl := strings.TrimSpace(fmt.Sprint(cm["label"]))
		if lbl == "<nil>" || lbl == "" {
			lbl = k
		}
		if k != "" {
			keys = append(keys, k)
			headers = append(headers, lbl)
		}
	}
	var outRows [][]string
	for _, r := range rowsRaw {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		line := make([]string, len(keys))
		for i, k := range keys {
			if val, exists := rm[k]; exists && val != nil {
				line[i] = fmt.Sprint(val)
			}
		}
		outRows = append(outRows, line)
	}
	return headers, outRows
}

func (a *app) exportActiveDocXLSX() error {
	if a == nil || a.docStore == nil {
		return errors.New("本地实验库未就绪")
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return errors.New("请先打开一份实验笔记")
	}
	ld, err := a.docStore.Open(rel)
	if err != nil || ld.Parsed == nil {
		return errors.New("当前文档尚未解析，无法导出 Excel")
	}
	expData := a.buildExperimentXLSXData(rel, ld.Parsed)
	xlsxBytes, err := labio.ExportExperimentXLSX(expData)
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(docDisplayTitle(ld.Parsed, rel))
	_, err = a.saveExportBytes(stem+".xlsx", "导出 Excel (.xlsx)", mygo.FileFilter{Name: "Excel 工作簿", Extensions: []string{"xlsx"}}, xlsxBytes)
	return err
}

func buildPZFXDocumentFromAsterDoc(relPath string, doc *asterdoc.Document) (labio.PZFXDocument, error) {
	if doc == nil {
		return labio.PZFXDocument{}, errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	obs := buildTidyObservationsFromDoc(doc, title, "")
	if len(obs) == 0 {
		return labio.PZFXDocument{}, errors.New("当前文档没有可导出的分组数值读数")
	}
	byTableMetric := map[string][]labio.TidyObservation{}
	var tableKeys []string
	for _, o := range obs {
		k := firstNonEmpty(o.TableID, "Data") + " | " + firstNonEmpty(o.Metric, "Value")
		if _, seen := byTableMetric[k]; !seen {
			tableKeys = append(tableKeys, k)
		}
		byTableMetric[k] = append(byTableMetric[k], o)
	}
	tables := make([]labio.PZFXTable, 0, len(tableKeys))
	for tIdx, tk := range tableKeys {
		items := byTableMetric[tk]
		groupMap := map[string][]labio.PZFXDatum{}
		var groupOrder []string
		for _, it := range items {
			g := firstNonEmpty(strings.TrimSpace(it.Group), "Default")
			if _, ok := groupMap[g]; !ok {
				groupOrder = append(groupOrder, g)
			}
			v := it.Value
			groupMap[g] = append(groupMap[g], labio.PZFXDatum{
				Value:    &v,
				Excluded: it.Excluded,
			})
		}
		maxRep := 1
		for _, g := range groupOrder {
			if len(groupMap[g]) > maxRep {
				maxRep = len(groupMap[g])
			}
		}
		yCols := make([]labio.PZFXColumn, 0, len(groupOrder))
		for _, g := range groupOrder {
			vals := groupMap[g]
			subs := make([][]labio.PZFXDatum, maxRep)
			for i := 0; i < maxRep; i++ {
				if i < len(vals) {
					subs[i] = []labio.PZFXDatum{vals[i]}
				} else {
					subs[i] = []labio.PZFXDatum{{}}
				}
			}
			yCols = append(yCols, labio.PZFXColumn{
				Title:      g,
				Subcolumns: subs,
			})
		}
		tables = append(tables, labio.PZFXTable{
			ID:         fmt.Sprintf("Table%d", tIdx+1),
			Title:      tk,
			TableType:  labio.PZFXTableGrouped,
			Replicates: maxRep,
			YColumns:   yCols,
		})
	}
	return labio.PZFXDocument{
		Infos: []labio.PZFXInfo{{
			Title: title,
			Notes: "Exported from AsterLab (" + relPath + ")",
		}},
		Tables: tables,
	}, nil
}

func (a *app) exportActiveDocPZFX() error {
	if a == nil || a.docStore == nil {
		return errors.New("本地实验库未就绪")
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return errors.New("请先打开一份实验笔记")
	}
	ld, err := a.docStore.Open(rel)
	if err != nil || ld.Parsed == nil {
		return errors.New("当前文档尚未解析，无法导出 Prism")
	}
	pzfxDoc, err := buildPZFXDocumentFromAsterDoc(rel, ld.Parsed)
	if err != nil {
		return err
	}
	raw, err := labio.ExportPZFX(pzfxDoc)
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(docDisplayTitle(ld.Parsed, rel))
	_, err = a.saveExportBytes(stem+".pzfx", "导出 GraphPad Prism (.pzfx)", mygo.FileFilter{Name: "GraphPad Prism", Extensions: []string{"pzfx"}}, raw)
	return err
}

func pzfxToAsterMLDataTableProps(tbl labio.PZFXTable) map[string]any {
	cols := []any{
		map[string]any{"key": "group", "label": "分组", "value_kind": "text"},
		map[string]any{"key": "row_label", "label": "样本/行", "value_kind": "text"},
		map[string]any{"key": "replicate", "label": "复孔", "value_kind": "number"},
		map[string]any{"key": "value", "label": "读数", "value_kind": "number"},
		map[string]any{"key": "excluded", "label": "剔除", "value_kind": "text"},
	}
	var rows []any
	for _, yc := range tbl.YColumns {
		gTitle := firstNonEmpty(strings.TrimSpace(yc.Title), "Default")
		for subIdx, sub := range yc.Subcolumns {
			for rIdx, d := range sub {
				if d.Value == nil && strings.TrimSpace(d.Raw) == "" {
					continue
				}
				rowLbl := fmt.Sprintf("Row %d", rIdx+1)
				if rIdx < len(tbl.RowTitles) && strings.TrimSpace(tbl.RowTitles[rIdx]) != "" {
					rowLbl = tbl.RowTitles[rIdx]
				}
				var val any = d.Raw
				if d.Value != nil {
					val = *d.Value
				}
				excl := ""
				if d.Excluded {
					excl = "excluded"
				}
				rows = append(rows, map[string]any{
					"group":     gTitle,
					"row_label": rowLbl,
					"replicate": subIdx + 1,
					"value":     val,
					"excluded":  excl,
				})
			}
		}
	}
	return map[string]any{
		"title":   firstNonEmpty(strings.TrimSpace(tbl.Title), "Prism 导入数据"),
		"columns": cols,
		"rows":    rows,
	}
}

func (a *app) importPZFXAction() error {
	if a == nil || a.vault == nil {
		return errors.New("本地实验库尚未初始化")
	}
	picked, err := a.openImportFilePath("导入 GraphPad Prism (.pzfx)", []mygo.FileFilter{{Name: "GraphPad Prism", Extensions: []string{"pzfx"}}})
	if err != nil || strings.TrimSpace(picked) == "" {
		return err
	}
	raw, err := os.ReadFile(picked)
	if err != nil {
		return err
	}
	parsed, err := labio.ImportPZFX(raw)
	if err != nil {
		return err
	}
	if len(parsed.Tables) == 0 {
		return errors.New("Prism 文件中未包含数据表")
	}
	insertTables := func(base string) (string, error) {
		working := base
		for _, tbl := range parsed.Tables {
			props := pzfxToAsterMLDataTableProps(tbl)
			res := astercmd.ExecuteBatch(working, astercmd.BatchRequest{
				Mode: astercmd.ModeEdit,
				Operations: []astercmd.Operation{{
					CommandID: "block.insert",
					Args: map[string]any{
						"kind":  "data_table",
						"title": props["title"],
						"props": props,
					},
				}},
			})
			if !res.OK {
				if res.Error != nil {
					return "", errors.New(res.Error.Message)
				}
				return "", errors.New("插入 Prism 数据表失败")
			}
			working = res.NextSource
		}
		return working, nil
	}
	rel := a.activeDocRelPath()
	modeLab, sealed := a.isPathInModeLabOrLocked(rel)
	if rel != "" && !sealed && !modeLab && a.docStore != nil {
		if ld, dErr := a.docStore.Open(rel); dErr == nil && ld.Parsed != nil {
			working, iErr := insertTables(ld.Source)
			if iErr != nil {
				return iErr
			}
			if working != ld.Source {
				if cErr := a.commitDocumentEdit(rel, working, true); cErr != nil {
					return cErr
				}
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已从 Prism 导入 %d 张数据表", len(parsed.Tables))})
				}
				a.invalidateUI()
				return nil
			}
		}
	}
	stem := strings.TrimSuffix(filepath.Base(picked), filepath.Ext(picked))
	today := time.Now().Format("2006-01-02")
	src := fmt.Sprintf("---\nasterml: \"2.1\"\ntitle: %s\nscheduled_date: \"%s\"\nstage: \"planned\"\n---\n\n# %s\n", stem, today, stem)
	src, err = insertTables(src)
	if err != nil {
		return err
	}
	proj := ""
	if a.shell != nil {
		proj = a.shell.DefaultProjectDir
	}
	entry, err := a.vault.CreateExperiment(proj, stem, today, src)
	if err != nil {
		return err
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已新建实验并导入 Prism (%d 张表)", len(parsed.Tables))})
	}
	return nil
}

func (a *app) exportActiveDocBundle() error {
	if a == nil || a.vault == nil || a.docStore == nil {
		return errors.New("本地实验库未就绪")
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return errors.New("请先打开一份实验笔记")
	}
	ld, err := a.docStore.Open(rel)
	if err != nil {
		return err
	}
	_ = ld.Flush()
	title := docDisplayTitle(ld.Parsed, rel)
	zipBytes, err := labio.ExportAsterBundle(a.vault.Root, rel, labio.AsterBundleOptions{Title: title})
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(title)
	_, err = a.saveExportBytes(stem+".asterbundle", "导出完整项目包 (.asterbundle)", mygo.FileFilter{Name: "AsterLab 项目包", Extensions: []string{"asterbundle"}}, zipBytes)
	return err
}

func (a *app) importAsterBundleAction() error {
	if a == nil || a.vault == nil {
		return errors.New("本地实验库尚未初始化")
	}
	picked, err := a.openImportFilePath("导入 AsterLab 项目包 (.asterbundle)", []mygo.FileFilter{{Name: "AsterLab 项目包", Extensions: []string{"asterbundle", "zip"}}})
	if err != nil || strings.TrimSpace(picked) == "" {
		return err
	}
	raw, err := os.ReadFile(picked)
	if err != nil {
		return err
	}
	res, err := labio.ImportAsterBundle(raw, a.vault.Root, labio.AsterBundleImportOptions{OverwriteExisting: false})
	if err != nil {
		return err
	}
	a.refreshVaultTreeAndCalendar()
	if strings.TrimSpace(res.ExperimentRelPath) != "" {
		a.openVaultFileInActivePane(res.ExperimentRelPath, res.Manifest.Title)
	}
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: fmt.Sprintf("已校验并导入项目包（%d 个文件）", len(res.ImportedFiles)),
		})
	}
	return nil
}

func (a *app) exportActiveDocELN() error {
	if a == nil || a.vault == nil || a.docStore == nil {
		return errors.New("本地实验库未就绪")
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return errors.New("请先打开一份实验笔记")
	}
	ld, err := a.docStore.Open(rel)
	if err != nil {
		return err
	}
	_ = ld.Flush()
	title := docDisplayTitle(ld.Parsed, rel)
	in := labio.ELNExportInput{
		Title:          title,
		ExperimentName: filepath.Base(rel),
		AsterML:        []byte(ld.Source),
	}
	if ld.Parsed != nil {
		if xlsxBytes, xErr := labio.ExportExperimentXLSX(a.buildExperimentXLSXData(rel, ld.Parsed)); xErr == nil && len(xlsxBytes) > 0 {
			in.ArchiveFiles = append(in.ArchiveFiles, labio.ELNArtifact{
				CratePath: "archive/" + sanitizeExportStem(title) + ".xlsx",
				Name:      sanitizeExportStem(title) + ".xlsx",
				MediaType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
				Data:      xlsxBytes,
			})
		}
	}
	elnBytes, err := labio.ExportELN(in)
	if err != nil {
		return err
	}
	stem := sanitizeExportStem(title)
	_, err = a.saveExportBytes(stem+".eln", "导出 RO-Crate 归档 (.eln)", mygo.FileFilter{Name: "ELN RO-Crate 归档", Extensions: []string{"eln"}}, elnBytes)
	return err
}

func (a *app) importSOPAction() error {
	if a == nil || a.vault == nil {
		return errors.New("本地实验库尚未初始化")
	}
	picked, err := a.openImportFilePath("导入 SOP 文档 (.docx / .md / .txt)", []mygo.FileFilter{{Name: "SOP 文档", Extensions: []string{"docx", "md", "txt"}}})
	if err != nil || strings.TrimSpace(picked) == "" {
		return err
	}
	raw, err := os.ReadFile(picked)
	if err != nil {
		return err
	}
	res, err := labio.ImportSOP(raw, filepath.Base(picked))
	if err != nil {
		return err
	}
	today := time.Now().Format("2006-01-02")
	proj := ""
	if a.shell != nil {
		proj = a.shell.DefaultProjectDir
	}
	entry, err := a.vault.CreateExperiment(proj, res.Title, today, res.AsterML)
	if err != nil {
		return err
	}
	a.refreshVaultTreeAndCalendar()
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{
			Tone:    kit.ToastSuccess,
			Message: fmt.Sprintf("已导入 SOP：《%s》（%d 步骤 · %d 参数 · %d 核对项）", res.Title, res.StepsCount, res.ParamsCount, res.ChecksCount),
		})
	}
	return nil
}

func (a *app) isTemplateFileRel(rel string) bool {
	if a == nil || a.vault == nil {
		return false
	}
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "/")
	tf := strings.Trim(strings.ReplaceAll(strings.TrimSpace(a.vault.TemplateFolder()), "\\", "/"), "/")
	if norm == "" || tf == "" {
		return false
	}
	return norm == tf || strings.HasPrefix(norm, tf+"/")
}

func (a *app) createFromTemplateAndOpen(templateRelPath string) string {
	if a == nil || a.vault == nil {
		return ""
	}
	folder := ""
	if a.vault.Config.DefaultProjectDir != "" && a.vault.Config.DefaultProjectDir != "/" {
		folder = a.vault.Config.DefaultProjectDir
	}
	newRel := a.createBlankExperimentAt(folder, time.Now().Format("2006-01-02"), "")
	if newRel == "" {
		return ""
	}
	if err := a.insertTemplateIntoActiveDoc(templateRelPath); err != nil {
		return newRel
	}
	return newRel
}

func (a *app) renderTemplatePreviewStrip(tok theme.Tokens, filePath string, readOnly, mobileLayout bool) {
	padTop := float32(tok.Spacing8)
	if mobileLayout && a.shell != nil {
		padTop = max(padTop, a.shell.MobileTopReserve()+float32(tok.Spacing8))
	}
	ui.Row().Key("template-preview-strip").Style(
		style.Width(style.Fill),
		style.Padding(padTop, float32(tok.Spacing16), float32(tok.Spacing8), float32(tok.Spacing16)),
		style.Background(tok.Elevated),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.NoShrink(true),
	).Children(func() {
		kit.IconBox(tok, lucide.LayoutTemplate(), tok.TextMuted)
		lbl := "模板预览"
		if !readOnly {
			lbl = "正在编辑母版"
		}
		ui.Text(lbl).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
		)
		ui.Spacer()
		if readOnly {
			components.Button("编辑母版", components.ButtonSecondary).Key("tpl-unlock-edit").OnClick(func() {
				if a.templateEditUnlocked == nil {
					a.templateEditUnlocked = map[string]bool{}
				}
				a.templateEditUnlocked[filePath] = true
				a.invalidateUI()
			})
		} else {
			components.Button("完成编辑", components.ButtonSecondary).Key("tpl-lock-preview").OnClick(func() {
				if a.templateEditUnlocked != nil {
					a.templateEditUnlocked[filePath] = false
				}
				a.invalidateUI()
			})
		}
		components.Button("基于此模板新建实验", components.ButtonPrimary).Key("tpl-create-exp").OnClick(func() {
			a.createFromTemplateAndOpen(filePath)
		})
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
}

// hasBlockSyntaxError reports whether ld has a real block/fence syntax or schema
// parse error rather than cross-reference-only warnings (Index == -1, e.g. a
// standalone plate block referencing a group ID defined elsewhere).
func hasBlockSyntaxError(ld *vault.LiveDocument) bool {
	if ld == nil || ld.ParseErr == nil {
		return false
	}
	if len(ld.BlockErrors) == 0 {
		return true
	}
	for _, be := range ld.BlockErrors {
		if be.Index >= 0 {
			return true
		}
	}
	return false
}

func localizedSyntaxBlockKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "plate":
		return "孔板"
	case "calculator":
		return "计算器"
	case "data_table":
		return "数据表"
	case "group_table":
		return "分组表"
	case "param_table":
		return "参数表"
	case "checklist":
		return "核对清单"
	case "timer":
		return "计时器"
	case "figure":
		return "图表"
	case "attachment":
		return "附件"
	case "subflow":
		return "子流程"
	case "instrument_profile":
		return "仪器参数"
	case "step":
		return "步骤"
	default:
		return "模块"
	}
}
