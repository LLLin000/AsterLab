package nousadapter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

// ---------------------------------------------------------------------------
// Gallery DomainAdapter (5 actions, centralized `.asterlab/gallery_meta.json` + global scan)
// ---------------------------------------------------------------------------

type galleryCacheEntry struct {
	sig   string
	items []scicamera.GalleryItem
	seq   uint64
}

var galleryScanCache = struct {
	mu      sync.RWMutex
	seq     uint64
	entries map[string]galleryCacheEntry
}{
	entries: make(map[string]galleryCacheEntry),
}

func loadGalleryScanOptionsForVault(vaultRoot string) scicamera.VaultGalleryScanOptions {
	opts := scicamera.VaultGalleryScanOptions{
		VaultRoot:      filepath.Clean(vaultRoot),
		DefaultDataDir: vault.DefaultDataDir,
	}
	cfgPath := filepath.Join(opts.VaultRoot, vault.SystemDirName, vault.ConfigFileName)
	if raw, err := os.ReadFile(cfgPath); err == nil {
		var cfg vault.Config
		if json.Unmarshal(raw, &cfg) == nil {
			if strings.TrimSpace(cfg.DataDirName) != "" {
				opts.DefaultDataDir = strings.TrimSpace(cfg.DataDirName)
			}
			if len(cfg.ProjectDataDirs) > 0 {
				opts.ProjectDataDirs = cfg.ProjectDataDirs
			}
		}
	}
	return opts
}

func computeVaultGalleryStatSig(vaultRoot string) string {
	root := filepath.Clean(strings.TrimSpace(vaultRoot))
	if root == "" || root == "." {
		return ""
	}
	var parts []string
	// Include centralized gallery metadata and vault config.
	for _, sysFile := range []string{
		scicamera.GalleryMetaPath(root),
		filepath.Join(root, vault.SystemDirName, vault.ConfigFileName),
	} {
		if fi, err := os.Stat(sysFile); err == nil {
			parts = append(parts, fmt.Sprintf("S:%s:%d:%d", filepath.Base(sysFile), fi.Size(), fi.ModTime().UnixNano()))
		} else {
			parts = append(parts, fmt.Sprintf("S:%s:missing", filepath.Base(sysFile)))
		}
	}
	// Walk vault for images & legacy sidecars (skipping .asterlab & dotfiles).
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == vault.SystemDirName || strings.HasPrefix(name, ".") || name == vault.TemplatesDirName {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		low := strings.ToLower(name)
		if !scicamera.IsSupportedGalleryImageExt(filepath.Ext(name)) && !strings.HasSuffix(low, ".asterphoto.json") && !strings.HasSuffix(low, ".dng") {
			return nil
		}
		if fi, iErr := d.Info(); iErr == nil {
			if rel, rErr := filepath.Rel(root, p); rErr == nil {
				parts = append(parts, fmt.Sprintf("I:%s:%d:%d", filepath.ToSlash(rel), fi.Size(), fi.ModTime().UnixNano()))
			}
		}
		return nil
	})
	sort.Strings(parts)
	h := sha256.New()
	for _, s := range parts {
		h.Write([]byte(s))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func scanVaultGalleryCached(vaultRoot string) []scicamera.GalleryItem {
	key := filepath.Clean(vaultRoot)
	sig := computeVaultGalleryStatSig(vaultRoot)
	if sig == "" {
		galleryScanCache.mu.Lock()
		delete(galleryScanCache.entries, key)
		galleryScanCache.mu.Unlock()
		return scicamera.ScanVaultGallery(loadGalleryScanOptionsForVault(vaultRoot))
	}
	galleryScanCache.mu.RLock()
	if ent, ok := galleryScanCache.entries[key]; ok && ent.sig == sig {
		out := append([]scicamera.GalleryItem(nil), ent.items...)
		galleryScanCache.mu.RUnlock()
		return out
	}
	galleryScanCache.mu.RUnlock()

	scanned := scicamera.ScanVaultGallery(loadGalleryScanOptionsForVault(vaultRoot))
	stored := append([]scicamera.GalleryItem(nil), scanned...)
	galleryScanCache.mu.Lock()
	if _, exists := galleryScanCache.entries[key]; !exists && len(galleryScanCache.entries) >= 16 {
		var oldestKey string
		var oldestSeq uint64
		first := true
		for k, v := range galleryScanCache.entries {
			if first || v.seq < oldestSeq {
				oldestKey = k
				oldestSeq = v.seq
				first = false
			}
		}
		if oldestKey != "" {
			delete(galleryScanCache.entries, oldestKey)
		}
	}
	galleryScanCache.seq++
	galleryScanCache.entries[key] = galleryCacheEntry{sig: sig, items: stored, seq: galleryScanCache.seq}
	galleryScanCache.mu.Unlock()
	return scanned
}

func invalidateGalleryScanCache(vaultRoot string) {
	galleryScanCache.mu.Lock()
	delete(galleryScanCache.entries, filepath.Clean(vaultRoot))
	galleryScanCache.mu.Unlock()
}

type galleryAdapter struct {
	a *adapter
}

func (g *galleryAdapter) Scheme() string { return "gallery" }

func (g *galleryAdapter) Actions() []string {
	return []string{
		"gallery.import",
		"gallery.update",
		"gallery.batch_update",
		"gallery.pick_best",
		"gallery.insert_to_doc",
	}
}

func (g *galleryAdapter) vaultRoot() string {
	return g.a.p.vaultRoot()
}

func (g *galleryAdapter) assetsDir() string {
	return filepath.Join(g.a.p.vaultRoot(), vault.AssetsDirName)
}

func (g *galleryAdapter) listPhotos(bucket string) ([]scicamera.GalleryItem, error) {
	if g.a.p.Bridge != nil {
		return g.a.p.Bridge.ListGalleryPhotos(bucket)
	}
	all := scanVaultGalleryCached(g.vaultRoot())
	want := strings.ToLower(strings.TrimSpace(bucket))
	if want == "" || want == "all" {
		return all, nil
	}
	out := make([]scicamera.GalleryItem, 0, len(all))
	for _, it := range all {
		if it.EffectiveBucket() == want {
			out = append(out, it)
		}
	}
	return out, nil
}

// sanitizePhotoID validates a photo ID or vault-relative asset path (blocking
// path traversal `..` and absolute paths) and extracts the canonical LabPhotoID.
func sanitizePhotoID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("[INVALID_ARGS] gallery photo id is required")
	}
	slash := filepath.ToSlash(s)
	if strings.Contains(slash, "..") || strings.HasPrefix(slash, "/") || filepath.IsAbs(s) {
		return "", fmt.Errorf("[INVALID_ARGS] unsafe gallery photo path %q", raw)
	}
	base := filepath.Base(slash)
	base = strings.TrimSuffix(base, ".asterphoto.json")
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("[INVALID_ARGS] invalid gallery photo id %q", raw)
	}
	return base, nil
}

func (g *galleryAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	bucket := ""
	if expr, ok := u.Filters["bucket"]; ok && expr.Raw != "" {
		bucket = expr.Raw
	}
	items, err := g.listPhotos(bucket)
	if err != nil {
		return nil, err
	}

	switch u.Selector {
	case host.SelectorSelection:
		selIDs := g.a.headlessSelectedGalleryIDs()
		selSet := make(map[string]bool, len(selIDs))
		for _, id := range selIDs {
			selSet[id] = true
		}
		var matched []scicamera.GalleryItem
		for _, it := range items {
			if selSet[it.LabPhotoID] {
				matched = append(matched, it)
			}
		}
		return map[string]any{
			"engine":       "asterlab-live",
			"selector":     "selection",
			"selected_ids": selIDs,
			"total":        len(matched),
			"photos":       matched,
		}, nil

	case host.SelectorSingle:
		id, err := sanitizePhotoID(u.ID)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if strings.EqualFold(it.LabPhotoID, id) {
				return map[string]any{"engine": "asterlab-live", "photo": it}, nil
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] gallery photo %q not found", id)

	case host.SelectorMultiID:
		var matched []scicamera.GalleryItem
		for _, rawID := range u.IDs {
			id, err := sanitizePhotoID(rawID)
			if err != nil {
				continue
			}
			for _, it := range items {
				if strings.EqualFold(it.LabPhotoID, id) {
					matched = append(matched, it)
					break
				}
			}
		}
		return map[string]any{"engine": "asterlab-live", "total": len(matched), "photos": matched}, nil

	default:
		const supportedGalleryFilters = "bucket, project, sub_folder, experiment_id, experiment, sample_key, group, pick_status, frame_role, role, channel, rating"
		for k := range u.Filters {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "bucket", "project", "sub_folder", "subfolder", "experiment_id", "experiment", "sample_key", "group", "pick_status", "frame_role", "role", "channel", "rating":
			default:
				return nil, fmt.Errorf("[INVALID_FILTER] unsupported gallery filter %q | hint: supported filters are %s", k, supportedGalleryFilters)
			}
		}
		var filtered []scicamera.GalleryItem
		for _, it := range items {
			if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
				hay := strings.ToLower(strings.Join([]string{
					it.LabPhotoID, it.RelPath, it.Project, it.SubFolder,
					it.PreviewRel, it.Meta.Experiment.ExperimentID,
					it.Meta.Experiment.SampleKey, it.Meta.Experiment.SlotLabel,
					it.Meta.Experiment.Timepoint,
					it.Meta.Experiment.PickStatus, it.Meta.Experiment.Channel,
					it.Meta.Experiment.ScaleBar, strings.Join(it.Meta.Experiment.RefDocs, " "),
					strings.Join(it.Meta.Experiment.NonDestructiveOps, " "),
				}, " "))
				if !strings.Contains(hay, q) {
					continue
				}
			}
			ok := true
			for k, expr := range u.Filters {
				switch strings.ToLower(strings.TrimSpace(k)) {
				case "bucket":
					if !host.MatchStringFilter(it.EffectiveBucket(), expr) {
						ok = false
					}
				case "project":
					if !host.MatchStringFilter(it.Project, expr) {
						ok = false
					}
				case "sub_folder", "subfolder":
					if !host.MatchStringFilter(it.SubFolder, expr) {
						ok = false
					}
				case "experiment_id", "experiment":
					if !host.MatchStringFilter(it.Meta.Experiment.ExperimentID, expr) {
						ok = false
					}
				case "sample_key", "group":
					if !host.MatchStringFilter(it.Meta.Experiment.SampleKey, expr) {
						ok = false
					}
				case "pick_status":
					if !host.MatchStringFilter(it.Meta.Experiment.PickStatus, expr) {
						ok = false
					}
				case "frame_role", "role":
					if !host.MatchStringFilter(it.Meta.Experiment.FrameRole, expr) {
						ok = false
					}
				case "channel":
					if !host.MatchStringFilter(it.Meta.Experiment.Channel, expr) {
						ok = false
					}
				case "rating":
					if !host.MatchFloatFilter(float64(it.Meta.Experiment.Rating), expr) {
						ok = false
					}
				default:
					ok = false
				}
				if !ok {
					break
				}
			}
			if ok {
				filtered = append(filtered, it)
			}
		}
		if u.CountOnly {
			return map[string]any{"engine": "asterlab-live", "total": len(filtered)}, nil
		}
		paged := paginateSlice(filtered, u.Offset, u.Limit)
		return map[string]any{
			"engine": "asterlab-live",
			"total":  len(filtered),
			"photos": paged,
			"items":  paged, // legacy compatibility alias
		}, nil
	}
}

func (g *galleryAdapter) targetPhotoIDs(u host.ParsedURI, params map[string]any) ([]string, error) {
	var rawIDs []string
	switch u.Selector {
	case host.SelectorSelection:
		rawIDs = g.a.headlessSelectedGalleryIDs()
	case host.SelectorMultiID:
		rawIDs = append([]string(nil), u.IDs...)
	case host.SelectorSingle, host.SelectorSubResource:
		if u.ID != "" {
			rawIDs = []string{u.ID}
		}
	}
	if len(rawIDs) == 0 {
		if path := strField(params, "rel_path", "path", "file", "photo_id", "id"); path != "" {
			rawIDs = []string{path}
		} else if ids := stringSliceField(params, "photo_ids", "ids"); len(ids) > 0 {
			rawIDs = ids
		}
	}
	out := make([]string, 0, len(rawIDs))
	for _, r := range rawIDs {
		id, err := sanitizePhotoID(r)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// resolveGalleryImportSource resolves a vault-relative (`assets/foo.png`, `vault://assets/foo.png`)
// or external local file path (`file:///...`, `/abs/path/foo.png`) for `gallery.import`,
// returning (srcAbsPath, photoID, error).
func (g *galleryAdapter) resolveGalleryImportSource(u host.ParsedURI, params map[string]any) (string, string, error) {
	rawPath := strField(params, "path", "rel_path", "file", "source", "src", "image")
	if rawPath == "" {
		if u.Path != "" && !strings.EqualFold(u.Path, "photos") && !strings.EqualFold(u.Path, "all") {
			rawPath = u.Path
		} else if u.ID != "" && !strings.EqualFold(u.ID, "photos") && !strings.EqualFold(u.ID, "all") {
			rawPath = u.ID
		}
	}
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return "", "", fmt.Errorf("[INVALID_ARGS] gallery.import requires path (or rel_path) to an image file")
	}

	low := strings.ToLower(rawPath)
	var absPath string
	switch {
	case strings.HasPrefix(low, "file://"):
		p := strings.TrimPrefix(rawPath, rawPath[:len("file://")])
		absPath = filepath.Clean(filepath.FromSlash(p))
	case strings.HasPrefix(low, "vault://"):
		rel := strings.TrimLeft(rawPath[len("vault://"):], "/")
		cleanRel := filepath.ToSlash(filepath.Clean(rel))
		if cleanRel == "" || cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, "../") || filepath.IsAbs(rel) {
			return "", "", fmt.Errorf("[INVALID_ARGS] unsafe vault image path %q", rawPath)
		}
		absPath = filepath.Join(g.a.p.vaultRoot(), filepath.FromSlash(cleanRel))
	case filepath.IsAbs(rawPath):
		absPath = filepath.Clean(rawPath)
	default:
		cleanRel := filepath.ToSlash(filepath.Clean(rawPath))
		if cleanRel == "" || cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, "../") {
			return "", "", fmt.Errorf("[INVALID_ARGS] unsafe relative image path %q", rawPath)
		}
		absPath = filepath.Join(g.a.p.vaultRoot(), filepath.FromSlash(cleanRel))
		if _, err := os.Stat(absPath); err != nil {
			// Also allow bare filenames living directly inside `<vault>/assets/`.
			cand := filepath.Join(g.assetsDir(), filepath.FromSlash(cleanRel))
			if _, cErr := os.Stat(cand); cErr == nil {
				absPath = cand
			}
		}
	}

	fi, err := os.Stat(absPath)
	if err != nil {
		return "", "", fmt.Errorf("[NOT_FOUND] gallery import image %q not found: %w", rawPath, err)
	}
	if fi.IsDir() {
		return "", "", fmt.Errorf("[INVALID_ARGS] gallery.import path %q is a directory", rawPath)
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	if !scicamera.IsSupportedGalleryImageExt(ext) {
		return "", "", fmt.Errorf("[INVALID_ARGS] unsupported image format %q for gallery.import (supported: .png, .jpg, .jpeg, .webp, .tif, .tiff, .bmp, .gif)", ext)
	}

	photoIDRaw := strField(params, "photo_id", "id")
	if photoIDRaw == "" {
		photoIDRaw = filepath.Base(absPath)
	}
	photoID, err := sanitizePhotoID(photoIDRaw)
	if err != nil {
		return "", "", err
	}
	return absPath, photoID, nil
}

func applyGalleryMetaParams(meta *scicamera.PhotoMetadata, params map[string]any) {
	if meta.Schema == "" {
		meta.Schema = scicamera.MetadataSchema
	}
	if meta.Experiment.CapturedAt == "" {
		meta.Experiment.CapturedAt = time.Now().Format(time.RFC3339)
	}
	if meta.Experiment.FrameRole == "" {
		meta.Experiment.FrameRole = scicamera.RoleSample
	}
	if meta.Experiment.Bucket == "" {
		meta.Experiment.Bucket = scicamera.BucketDarkroom
	}
	if s := strField(params, "bucket"); s != "" {
		meta.Experiment.Bucket = strings.ToLower(s)
	}
	if s := strField(params, "group", "sample_key"); s != "" {
		meta.Experiment.SampleKey = s
	}
	if s := strField(params, "caption", "slot_label", "notes"); s != "" {
		meta.Experiment.SlotLabel = s
	}
	if s := strField(params, "experiment_id"); s != "" {
		meta.Experiment.ExperimentID = s
	}
	if s := strField(params, "step_id"); s != "" {
		meta.Experiment.StepID = s
	}
	if s := strField(params, "timepoint"); s != "" {
		meta.Experiment.Timepoint = s
	}
	if s := strField(params, "pick_status"); s != "" {
		meta.Experiment.PickStatus = s
	}
	if s := strField(params, "channel"); s != "" {
		meta.Experiment.Channel = s
	}
	if s := strField(params, "scale_bar", "scaleBar"); s != "" {
		meta.Experiment.ScaleBar = s
	}
	if r, ok := intField(params, "rating"); ok {
		if r < 0 {
			r = 0
		}
		if r > 5 {
			r = 5
		}
		meta.Experiment.Rating = r
	}
	if s := strField(params, "ref_doc", "doc_uri"); s != "" {
		scicamera.AddRefDoc(meta, strings.TrimPrefix(s, "vault://"))
	}
	if tags := stringSliceField(params, "tags", "add_tags"); len(tags) > 0 {
		seen := map[string]bool{}
		for _, op := range meta.Experiment.NonDestructiveOps {
			seen[op] = true
		}
		for _, tg := range tags {
			tok := "tag:" + tg
			if !seen[tok] {
				meta.Experiment.NonDestructiveOps = append(meta.Experiment.NonDestructiveOps, tok)
				seen[tok] = true
			}
		}
	}
	if rmTags := stringSliceField(params, "remove_tags"); len(rmTags) > 0 {
		rmSet := map[string]bool{}
		for _, tg := range rmTags {
			rmSet["tag:"+tg] = true
			rmSet[tg] = true
		}
		var kept []string
		for _, op := range meta.Experiment.NonDestructiveOps {
			if !rmSet[op] {
				kept = append(kept, op)
			}
		}
		meta.Experiment.NonDestructiveOps = kept
	}
}

func (g *galleryAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	if action == "gallery.import" {
		srcAbs, photoID, err := g.resolveGalleryImportSource(u, params)
		if err != nil {
			return nil, err
		}
		payload := cloneMap(params)
		payload["_import_src_abs"] = srcAbs
		payload["_photo_ids"] = []string{photoID}

		var oldStr string
		cur, _, ok := scicamera.GetGalleryMeta(g.vaultRoot(), photoID)
		if ok {
			ob, _ := json.MarshalIndent(cur, "", "  ")
			oldStr = string(ob) + "\n"
		} else {
			cur = scicamera.PhotoMetadata{
				Schema:     scicamera.MetadataSchema,
				LabPhotoID: photoID,
			}
		}
		next := cur
		applyGalleryMetaParams(&next, params)
		nb, _ := json.MarshalIndent(next, "", "  ")
		newStr := string(nb) + "\n"
		summary := fmt.Sprintf("Import image %s into gallery (%s)", filepath.Base(srcAbs), photoID)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      firstNonEmptyStr(u.Raw, "gallery://photo/"+photoID),
			Summary:     summary,
			DiffPreview: tx.UnifiedDiff(oldStr, newStr, ".asterlab/gallery_meta.json"),
			AutoApprove: true,
			Payload:     payload,
		}, nil
	}

	ids, err := g.targetPhotoIDs(u, params)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("[INVALID_ARGS] %s requires target gallery photo id", action)
	}
	payload := cloneMap(params)
	payload["_photo_ids"] = ids

	var oldStr, newStr, summary string
	switch action {
	case "gallery.update":
		cur, _, ok := scicamera.GetGalleryMeta(g.vaultRoot(), ids[0])
		if ok {
			ob, _ := json.MarshalIndent(cur, "", "  ")
			oldStr = string(ob) + "\n"
		} else {
			cur.LabPhotoID = ids[0]
		}
		next := cur
		applyGalleryMetaParams(&next, params)
		nb, _ := json.MarshalIndent(next, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Update gallery photo metadata %s", ids[0])

	case "gallery.batch_update":
		summary = fmt.Sprintf("Batch update %d gallery photo metadata entries", len(ids))
		newStr = summary + "\n"

	case "gallery.pick_best":
		summary = fmt.Sprintf("Pick %s as stack best cover", ids[0])
		newStr = summary + "\n"

	case "gallery.insert_to_doc":
		summary = fmt.Sprintf("Insert gallery photo %s into active document", ids[0])
		newStr = summary + "\n"

	default:
		return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported gallery action %q", action)
	}

	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: tx.UnifiedDiff(oldStr, newStr, ".asterlab/gallery_meta.json"),
		Payload:     payload,
	}, nil
}

func (g *galleryAdapter) updateSidecar(photoID string, mutate func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error) {
	if g.a.p.Bridge != nil {
		if _, _, ok := scicamera.GetGalleryMeta(g.vaultRoot(), photoID); ok {
			return g.a.p.Bridge.UpdateGalleryPhotoMeta(photoID, mutate)
		}
	}
	// Resolve existing gallery item relPath if the image lives inside a project's data/ tree.
	key := photoID
	for _, it := range scanVaultGalleryCached(g.vaultRoot()) {
		if strings.EqualFold(it.LabPhotoID, photoID) && it.RelPath != "" {
			key = it.RelPath
			break
		}
	}
	meta, _, err := scicamera.UpdateGalleryMeta(g.vaultRoot(), key, func(m *scicamera.PhotoMetadata) {
		if m.LabPhotoID == "" {
			m.LabPhotoID = photoID
		}
		if mutate != nil {
			mutate(m)
		}
	})
	if err != nil {
		return scicamera.PhotoMetadata{}, err
	}
	invalidateGalleryScanCache(g.vaultRoot())
	if g.a.p.Bridge != nil {
		g.a.p.Bridge.RefreshGallery()
	}
	return meta, nil
}

func (g *galleryAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	ids := stringSliceField(params, "_photo_ids")
	if len(ids) == 0 && prepared.Action != "gallery.import" {
		return nil, fmt.Errorf("[INVALID_ARGS] missing photo id(s)")
	}

	switch prepared.Action {
	case "gallery.import":
		srcAbs := strField(params, "_import_src_abs")
		photoID := ""
		if len(ids) > 0 {
			photoID = ids[0]
		}
		if srcAbs == "" || photoID == "" {
			var parsed host.ParsedURI
			if prepared.Target != "" {
				parsed, _ = host.ParseWorkspaceURI(prepared.Target)
			}
			var err error
			srcAbs, photoID, err = g.resolveGalleryImportSource(parsed, params)
			if err != nil {
				return nil, err
			}
		}
		meta, _, ok := scicamera.GetGalleryMeta(g.vaultRoot(), photoID)
		if !ok {
			meta = scicamera.PhotoMetadata{
				Schema:     scicamera.MetadataSchema,
				LabPhotoID: photoID,
			}
		}
		applyGalleryMetaParams(&meta, params)
		archived, err := scicamera.ImportImageToGallery(g.assetsDir(), srcAbs, photoID, meta)
		if err != nil {
			return nil, err
		}
		invalidateGalleryScanCache(g.vaultRoot())
		if g.a.p.Bridge != nil {
			g.a.p.Bridge.RefreshGallery()
		}
		g.a.notifyWorkspaceMutated("gallery", archived.LabPhotoID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      firstNonEmptyStr(prepared.Target, "gallery://photo/"+archived.LabPhotoID),
			Summary:     fmt.Sprintf("Imported %s into gallery (%s)", archived.PreviewRel, archived.LabPhotoID),
			AffectedIDs: []string{archived.LabPhotoID},
			Data: map[string]any{
				"photo_id":    archived.LabPhotoID,
				"preview_rel": archived.PreviewRel,
				"meta_rel":    archived.MetaRel,
				"meta":        archived.Meta,
			},
		}, nil

	case "gallery.update":
		meta, err := g.updateSidecar(ids[0], func(m *scicamera.PhotoMetadata) {
			applyGalleryMetaParams(m, params)
		})
		if err != nil {
			return nil, err
		}
		g.a.notifyWorkspaceMutated("gallery", ids[0])
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Updated gallery metadata for %s", ids[0]),
			AffectedIDs: []string{ids[0]},
			Data:        map[string]any{"photo_id": ids[0], "meta": meta},
		}, nil

	case "gallery.batch_update":
		for _, id := range ids {
			if _, err := g.updateSidecar(id, func(m *scicamera.PhotoMetadata) {
				applyGalleryMetaParams(m, params)
			}); err != nil {
				return nil, err
			}
		}
		g.a.notifyWorkspaceMutated("gallery", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Updated %d gallery photo metadata entries", len(ids)),
			AffectedIDs: ids,
		}, nil

	case "gallery.pick_best":
		if g.a.p.Bridge != nil {
			if err := g.a.p.Bridge.PickGalleryStackBest(ids[0]); err != nil {
				return nil, err
			}
		} else {
			items := scanVaultGalleryCached(g.vaultRoot())
			stacks := scicamera.BuildSampleStacks(items)
			picked := false
			for _, st := range stacks {
				for _, sh := range st.Items {
					if strings.EqualFold(sh.LabPhotoID, ids[0]) {
						for _, ch := range scicamera.ApplyStackPick(st, sh.LabPhotoID) {
							key := ch.RelPath
							if key == "" {
								key = "assets/" + ch.LabPhotoID
							}
							_ = scicamera.UpsertGalleryMeta(g.vaultRoot(), key, ch.Meta)
						}
						invalidateGalleryScanCache(g.vaultRoot())
						picked = true
						break
					}
				}
				if picked {
					break
				}
			}
			if !picked {
				if _, err := g.updateSidecar(ids[0], func(m *scicamera.PhotoMetadata) {
					m.Experiment.PickStatus = scicamera.PickStatusPick
				}); err != nil {
					return nil, err
				}
			}
		}
		g.a.notifyWorkspaceMutated("gallery", ids[0])
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Picked %s as best cover", ids[0]),
			AffectedIDs: []string{ids[0]},
		}, nil

	case "gallery.insert_to_doc":
		caption := firstNonEmptyStr(strField(params, "caption"), ids[0])
		relAsset := "./assets/" + ids[0] + ".jpg"
		if items, err := g.listPhotos(""); err == nil {
			for _, it := range items {
				if strings.EqualFold(it.LabPhotoID, ids[0]) && it.PreviewRel != "" {
					relAsset = it.PreviewRel
					break
				}
			}
		}
		snippet := fmt.Sprintf("```asterlab\nkind: figure\nid: fig-%s\nschema: 1\nsrc: %s\ncaption: %s\n```\n", slugID("img", ids[0]), relAsset, caption)
		if g.a.p.OnInsertAsterML != nil {
			targetPath := g.a.p.path()
			if targetPath != "" && !isEditableMarkdownNotePath(targetPath) {
				return nil, fmt.Errorf("%w (%s)", ErrReadOnlyNonNoteTarget, filepath.Base(targetPath))
			}
			if g.a.p.Path != nil && strings.TrimSpace(targetPath) == "" {
				return nil, ErrReadOnlyNonNoteTarget
			}
			if err := g.a.p.OnInsertAsterML(snippet); err != nil {
				return nil, err
			}
		}
		docRef := firstNonEmptyStr(strings.TrimPrefix(strField(params, "doc_uri"), "vault://"), filepath.Base(g.a.p.path()))
		if docRef != "" {
			if g.a.p.Bridge != nil {
				_, _ = g.a.p.Bridge.LinkGalleryPhotoToDoc(ids[0], docRef)
			} else {
				_, _ = g.updateSidecar(ids[0], func(m *scicamera.PhotoMetadata) {
					scicamera.AddRefDoc(m, docRef)
				})
			}
		}
		g.a.notifyWorkspaceMutated("gallery", ids[0])
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Inserted figure %s into document", ids[0]),
			AffectedIDs: []string{ids[0]},
			Data:        map[string]any{"src": relAsset, "caption": caption},
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported gallery action %q", prepared.Action)
}

// ---------------------------------------------------------------------------
// KRT DomainAdapter (4 actions, deterministic extraction + canonical pantry.jsonl)
// ---------------------------------------------------------------------------

type krtAdapter struct {
	a *adapter
}

func (k *krtAdapter) Scheme() string { return "krt" }

func (k *krtAdapter) Actions() []string {
	return []string{
		"krt.upsert_row",
		"krt.delete_row",
		"krt.sync_pantry",
		"krt.export",
	}
}

type krtCacheEntry struct {
	sig string
	res labio.KRTResult
	seq uint64
}

var krtScanCache = struct {
	mu      sync.RWMutex
	seq     uint64
	entries map[string]krtCacheEntry
}{
	entries: make(map[string]krtCacheEntry),
}

func computeKRTStatSig(vaultRoot string) string {
	var parts []string
	_ = filepath.WalkDir(vaultRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == vaultRoot {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == vault.SystemDirName || name == vault.AssetsDirName || name == vault.TemplatesDirName || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !isVaultNoteRelPath(name) {
			return nil
		}
		if fi, iErr := d.Info(); iErr == nil {
			if rel, rErr := filepath.Rel(vaultRoot, p); rErr == nil {
				parts = append(parts, fmt.Sprintf("D:%s:%d:%d", filepath.ToSlash(rel), fi.Size(), fi.ModTime().UnixNano()))
			}
		}
		return nil
	})
	sort.Strings(parts)
	h := sha256.New()
	for _, s := range parts {
		h.Write([]byte(s))
		h.Write([]byte{'\n'})
	}
	pantryPath := canonicalPantryPath(vaultRoot)
	if fi, err := os.Stat(pantryPath); err == nil {
		fmt.Fprintf(h, "P:%d:%d\n", fi.Size(), fi.ModTime().UnixNano())
	} else {
		h.Write([]byte("P:missing\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func cloneKRTResult(src labio.KRTResult) labio.KRTResult {
	out := src
	if len(src.Rows) > 0 {
		out.Rows = append([]labio.KRTRow(nil), src.Rows...)
	}
	return out
}

func (k *krtAdapter) extractAll(scope, relPath, folderRel string) (labio.KRTResult, error) {
	if k.a.p.Bridge != nil {
		return k.a.p.Bridge.ExtractKRT(scope, relPath, folderRel)
	}
	root := k.a.p.vaultRoot()
	cacheKey := filepath.Clean(root) + "|" + scope + "|" + relPath + "|" + folderRel
	sig := computeKRTStatSig(root)
	krtScanCache.mu.RLock()
	if ent, ok := krtScanCache.entries[cacheKey]; ok && ent.sig == sig {
		cached := cloneKRTResult(ent.res)
		krtScanCache.mu.RUnlock()
		return cached, nil
	}
	krtScanCache.mu.RUnlock()

	var docs []labio.KRTDocInput
	seenDocs := map[string]bool{}
	for _, f := range scanVaultNotesOnDisk(root) {
		abs := filepath.Join(root, filepath.FromSlash(f.RelPath))
		if raw, rErr := os.ReadFile(abs); rErr == nil {
			seenDocs[strings.ToLower(f.RelPath)] = true
			docs = append(docs, labio.KRTDocInput{
				Name:    firstNonEmptyStr(f.Title, filepath.Base(f.RelPath)),
				RelPath: f.RelPath,
				Source:  string(raw),
			})
		}
	}
	if v, err := vault.Open(root); err == nil {
		if _, entries, err := v.ScanTree(); err == nil {
			for _, e := range entries {
				if e.IsTemplate || e.IsAsset || !isVaultNoteRelPath(e.RelPath) || seenDocs[strings.ToLower(e.RelPath)] {
					continue
				}
				if raw, rErr := os.ReadFile(e.AbsPath); rErr == nil {
					docs = append(docs, labio.KRTDocInput{
						Name:    firstNonEmptyStr(e.Title, e.Name),
						RelPath: e.RelPath,
						Source:  string(raw),
					})
				}
			}
		}
	}
	st, err := loadCanonicalPantryStoreReadOnly(root)
	if err != nil {
		return labio.KRTResult{}, err
	}
	pantrySnap := make([]labio.KRTPantrySnapshot, 0, len(st.Items))
	for _, it := range st.Items {
		m := st.Meta[it.ID]
		vendor := strings.TrimSpace(m.Vendor)
		catNo := strings.TrimSpace(m.CatalogNo)
		if pv, pc := labio.ParsePantryVendorCatalog(catNo); pv != "" {
			if vendor == "" {
				vendor = pv
			}
			catNo = pc
		}
		rrid := labio.ExtractRRIDFromText(m.Notes)
		if rrid == "" {
			rrid = labio.ExtractRRIDFromText(m.CatalogNo)
		}
		pantrySnap = append(pantrySnap, labio.KRTPantrySnapshot{
			ID:          it.ID,
			LabelCode:   it.LabelCode,
			Name:        it.Name,
			Vendor:      vendor,
			CatalogNo:   catNo,
			RRID:        rrid,
			LotNo:       m.LotNo,
			Category:    firstNonEmptyStr(m.SampleKind, m.ItemType),
			StorageTemp: it.Location,
			Notes:       m.Notes,
		})
	}
	cagesSnap := make([]labio.KRTCageSnapshot, 0, len(st.Vivarium))
	for _, cg := range st.Vivarium {
		cagesSnap = append(cagesSnap, labio.KRTCageSnapshot{
			Code:           cg.CageCode,
			Species:        string(cg.Species),
			Strain:         cg.Strain,
			Genotype:       cg.Genotype,
			MaleCount:      cg.MaleCount,
			FemaleCount:    cg.FemaleCount,
			Count:          cg.TotalAnimals(),
			Vendor:         cg.Vendor,
			CatalogNo:      cg.CertNo,
			EthicsApproval: cg.IACUCNo,
			ExperimentRef:  cg.ExperimentRef,
		})
	}
	res := labio.ExtractKRT(labio.KRTExtractInput{
		Docs:   docs,
		Pantry: pantrySnap,
		Cages:  cagesSnap,
	})
	// Also include canonical pantry entries that carry explicit RRID, Vendor, or CatalogNo
	// even if not yet referenced in a doc, so krt.upsert_row -> read("krt://rows")
	// is 100% symmetric without any shadow file!
	seenPantry := map[string]bool{}
	for _, r := range res.Rows {
		if r.PantryID != "" {
			seenPantry[r.PantryID] = true
		}
	}
	for _, ps := range pantrySnap {
		if seenPantry[ps.ID] {
			continue
		}
		if ps.RRID == "" && ps.CatalogNo == "" && ps.Vendor == "" && !strings.Contains(strings.ToLower(ps.Notes), "krt") {
			continue
		}
		res.Rows = append(res.Rows, labio.KRTRow{
			ID:        ps.ID,
			Category:  labio.KRTCategoryFromLabel(ps.Category),
			Name:      ps.Name,
			Vendor:    ps.Vendor,
			CatalogNo: ps.CatalogNo,
			RRID:      ps.RRID,
			LotNo:     ps.LotNo,
			Notes:     ps.Notes,
			PantryID:  ps.ID,
		})
	}
	labio.ComputeKRTMissing(res.Rows)

	krtScanCache.mu.Lock()
	if _, exists := krtScanCache.entries[cacheKey]; !exists && len(krtScanCache.entries) >= 16 {
		var oldestKey string
		var oldestSeq uint64
		first := true
		for ck, v := range krtScanCache.entries {
			if first || v.seq < oldestSeq {
				oldestKey = ck
				oldestSeq = v.seq
				first = false
			}
		}
		if oldestKey != "" {
			delete(krtScanCache.entries, oldestKey)
		}
	}
	krtScanCache.seq++
	krtScanCache.entries[cacheKey] = krtCacheEntry{sig: sig, res: cloneKRTResult(res), seq: krtScanCache.seq}
	krtScanCache.mu.Unlock()
	return res, nil
}

func (k *krtAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	scope := ""
	if vals := u.RawQuery["scope"]; len(vals) > 0 {
		scope = vals[0]
	}
	res, err := k.extractAll(scope, "", "")
	if err != nil {
		return nil, err
	}
	// Support `krt://table`, `krt://rows`, `krt://all`, and `krt://` as collection reads.
	isCollectionAlias := u.Selector == host.SelectorSingle &&
		(strings.EqualFold(u.ID, "table") || strings.EqualFold(u.ID, "rows") || strings.EqualFold(u.ID, "all"))
	if u.Selector == host.SelectorSingle && !isCollectionAlias {
		for _, r := range res.Rows {
			if r.ID == u.ID || r.PantryID == u.ID {
				return map[string]any{"engine": "asterlab-live", "row": r}, nil
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] KRT row %q not found", u.ID)
	}

	const supportedKRTFilters = "category, vendor, source, rrid, scope"
	for fk := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(fk)) {
		case "category", "vendor", "source", "rrid", "scope":
		default:
			return nil, fmt.Errorf("[INVALID_FILTER] unsupported krt filter %q | hint: supported filters are %s", fk, supportedKRTFilters)
		}
	}

	var filtered []labio.KRTRow
	for _, r := range res.Rows {
		if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
			hay := strings.ToLower(r.ID + " " + string(r.Category) + " " + r.Name + " " + r.Vendor + " " + r.CatalogNo + " " + r.RRID + " " + r.LotNo + " " + r.Notes)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		ok := true
		for fk, expr := range u.Filters {
			switch strings.ToLower(strings.TrimSpace(fk)) {
			case "category":
				if !host.MatchStringFilter(string(r.Category), expr) {
					ok = false
				}
			case "vendor", "source":
				if !host.MatchStringFilter(r.Vendor, expr) {
					ok = false
				}
			case "rrid":
				if !host.MatchStringFilter(r.RRID, expr) {
					ok = false
				}
			case "scope":
				// Handled via u.RawQuery["scope"] above.
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if ok {
			filtered = append(filtered, r)
		}
	}
	if u.CountOnly {
		return map[string]any{"engine": "asterlab-live", "total": len(filtered)}, nil
	}
	paged := paginateSlice(filtered, u.Offset, u.Limit)
	return map[string]any{
		"engine": "asterlab-live",
		"total":  len(filtered),
		"rows":   paged,
	}, nil
}

func (k *krtAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if u.ID != "" {
		payload["_row_id"] = u.ID
	}
	var summary string
	autoApprove := false
	switch action {
	case "krt.upsert_row":
		name := strField(params, "resource_name", "name", "reagent")
		if name == "" && u.ID == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] krt.upsert_row requires resource_name/name")
		}
		summary = fmt.Sprintf("Upsert KRT row %q into canonical pantry store", firstNonEmptyStr(name, u.ID))
	case "krt.delete_row":
		id := firstNonEmptyStr(u.ID, strField(params, "row_id", "pantry_id", "id"))
		if id == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] krt.delete_row requires row id")
		}
		payload["_row_id"] = id
		summary = fmt.Sprintf("Delete KRT backing record %s", id)
	case "krt.sync_pantry":
		summary = "Sync KRT identifiers/catalog/lot fields back to canonical pantry.jsonl"
	case "krt.export":
		autoApprove = true
		summary = fmt.Sprintf("Export KRT as %s", firstNonEmptyStr(strField(params, "format"), "md"))
	default:
		return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported krt action %q", action)
	}
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: tx.UnifiedDiff("", summary+"\n", ".asterlab/pantry.jsonl"),
		AutoApprove: autoApprove,
		Payload:     payload,
	}, nil
}

func (k *krtAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}

	switch prepared.Action {
	case "krt.upsert_row":
		id := firstNonEmptyStr(strField(params, "_row_id"), strField(params, "pantry_id", "id"))
		name := firstNonEmptyStr(strField(params, "resource_name", "name", "reagent"), id)
		vendor := strField(params, "source", "vendor")
		catNo := strField(params, "catalog_no", "catalogNo")
		rrid := strField(params, "rrid")
		ident := strField(params, "identifier")
		if ident != "" {
			c2, r2 := labio.SplitCatalogRRID(ident)
			if catNo == "" {
				catNo = c2
			}
			if rrid == "" {
				rrid = r2
			}
		}
		lotNo := strField(params, "lot_no", "lotNo")
		category := strField(params, "category", "reagent_type")

		notes := strField(params, "notes")
		if rrid != "" {
			notes = labio.UpsertRRIDInNotes(notes, rrid)
		}
		if !strings.Contains(strings.ToLower(notes), "krt") {
			if notes != "" {
				notes += "\n"
			}
			notes += "KRT"
		}

		pa := &pantryAdapter{a: k.a}
		saved, _, err := pa.upsertOne(id, map[string]any{
			"name":        name,
			"vendor":      vendor,
			"catalog_no":  strings.TrimSpace(catNo),
			"lot_no":      lotNo,
			"sample_kind": category,
			"notes":       notes,
		})
		if err != nil {
			return nil, err
		}
		k.a.notifyWorkspaceMutated("krt", saved.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Upserted KRT row %s (%s)", saved.Name, saved.ID),
			AffectedIDs: []string{saved.ID},
			Data:        map[string]any{"id": saved.ID, "name": saved.Name, "vendor": vendor, "rrid": rrid, "catalog_no": strings.TrimSpace(catNo), "lot_no": lotNo},
		}, nil

	case "krt.delete_row":
		id := strField(params, "_row_id", "row_id", "pantry_id", "id")
		pantryTargetID := id
		if res, eErr := k.extractAll("all", "", ""); eErr == nil {
			for _, r := range res.Rows {
				if r.ID == id || r.PantryID == id {
					if r.PantryID == "" {
						docs := strings.Join(r.SourceDocs, ", ")
						if docs == "" {
							docs = "experiment document"
						}
						return nil, fmt.Errorf("[DOC_BACKED_ROW] KRT row %q (%s) is derived from %s with no pantry backing record | hint: edit the reagent/resource entry inside %s instead", id, r.Name, docs, docs)
					}
					pantryTargetID = r.PantryID
					break
				}
			}
		}
		if k.a.p.Bridge != nil {
			if err := k.a.p.Bridge.DeletePantryItem(pantryTargetID, nil); err != nil {
				return nil, err
			}
		} else {
			st, err := loadCanonicalPantryStore(k.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			idx, cur, ok := findPantryItemIdx(st.Items, pantryTargetID)
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] KRT backing record %q not found | hint: read(\"krt://rows\") to inspect valid row IDs", id)
			}
			st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
			delete(st.Meta, cur.ID)
			if err := saveCanonicalPantryStore(k.a.p.vaultRoot(), st); err != nil {
				return nil, err
			}
		}
		k.a.notifyWorkspaceMutated("krt", pantryTargetID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Deleted KRT backing record %s", pantryTargetID),
			AffectedIDs: []string{pantryTargetID},
		}, nil

	case "krt.sync_pantry":
		res, err := k.extractAll("all", "", "")
		if err != nil {
			return nil, err
		}
		rows := res.Rows
		if filterIDs := stringSliceField(params, "row_ids", "ids"); len(filterIDs) > 0 {
			want := make(map[string]bool, len(filterIDs))
			for _, fid := range filterIDs {
				want[strings.TrimSpace(fid)] = true
			}
			filtered := make([]labio.KRTRow, 0, len(filterIDs))
			for _, r := range rows {
				if want[r.ID] || (r.PantryID != "" && want[r.PantryID]) {
					filtered = append(filtered, r)
				}
			}
			rows = filtered
		}
		dryRun, _ := boolField(params, "dry_run")
		if dryRun {
			return &host.WorkspaceEditResult{
				OK:      true,
				Action:  prepared.Action,
				Target:  prepared.Target,
				Summary: fmt.Sprintf("Dry-run KRT sync: %d rows scanned", len(rows)),
				Data:    map[string]any{"rows": len(rows), "dry_run": true},
			}, nil
		}
		updated := 0
		if k.a.p.Bridge != nil {
			updated, err = k.a.p.Bridge.SyncKRTToPantry(rows)
			if err != nil {
				return nil, err
			}
		} else {
			st, lErr := loadCanonicalPantryStore(k.a.p.vaultRoot())
			if lErr != nil {
				return nil, lErr
			}
			for _, r := range rows {
				if r.PantryID == "" {
					continue
				}
				m := st.Meta[r.PantryID]
				changed := false
				if r.Vendor != "" && r.Vendor != m.Vendor {
					m.Vendor = r.Vendor
					changed = true
				}
				if r.CatalogNo != "" && r.CatalogNo != m.CatalogNo {
					m.CatalogNo = r.CatalogNo
					changed = true
				}
				if r.LotNo != "" && r.LotNo != m.LotNo {
					m.LotNo = r.LotNo
					changed = true
				}
				if r.RRID != "" {
					nextNotes := labio.UpsertRRIDInNotes(m.Notes, r.RRID)
					if nextNotes != m.Notes {
						m.Notes = nextNotes
						changed = true
					}
				}
				if changed {
					st.Meta[r.PantryID] = m
					updated++
				}
			}
			if updated > 0 {
				if err := saveCanonicalPantryStore(k.a.p.vaultRoot(), st); err != nil {
					return nil, err
				}
			}
		}
		k.a.notifyWorkspaceMutated("krt", "sync")
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: fmt.Sprintf("Synced %d KRT record(s) back to pantry.jsonl", updated),
			Data:    map[string]any{"updated": updated, "scanned": len(rows)},
		}, nil

	case "krt.export":
		format := strings.ToLower(firstNonEmptyStr(strField(params, "format"), "md"))
		if k.a.p.Bridge != nil {
			fn, data, savedPath, rowCount, _, err := k.a.p.Bridge.ExportKRT("all", "", "", format, false)
			if err != nil {
				return nil, err
			}
			outData := map[string]any{"filename": fn, "saved_path": savedPath, "row_count": rowCount, "format": format}
			if format != "docx" && format != "word" {
				outData["content"] = string(data)
			}
			return &host.WorkspaceEditResult{
				OK:      true,
				Action:  prepared.Action,
				Target:  prepared.Target,
				Summary: fmt.Sprintf("Exported %d KRT rows (%s)", rowCount, fn),
				Data:    outData,
			}, nil
		}
		res, err := k.extractAll("all", "", "")
		if err != nil {
			return nil, err
		}
		var data []byte
		switch format {
		case "md", "markdown":
			data = []byte(labio.RenderKRTMarkdown(res.Rows))
		case "csv":
			data = labio.RenderKRTCSV(res.Rows)
		case "docx", "word":
			data, err = labio.RenderKRTWordDOCX("Key Resources Table", res.Rows)
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("[INVALID_ARGS] unsupported KRT format %q", format)
		}
		if outPath := strField(params, "output_path"); outPath != "" {
			abs := outPath
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(k.a.p.vaultRoot(), abs)
			}
			_ = os.MkdirAll(filepath.Dir(abs), 0o755)
			_ = os.WriteFile(abs, data, 0o644)
		}
		outData := map[string]any{"row_count": len(res.Rows), "format": format, "bytes": len(data)}
		if format != "docx" && format != "word" {
			outData["content"] = string(data)
		}
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: fmt.Sprintf("Exported %d KRT rows (%s)", len(res.Rows), format),
			Data:    outData,
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported krt action %q", prepared.Action)
}
