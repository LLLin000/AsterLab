package scicamera

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	GalleryMetaSchema   = "astergallery/2"
	GalleryMetaFileName = "gallery_meta.json"
	vaultSystemDirName  = ".asterlab"
)

// GalleryMetaStore is the centralized gallery metadata index persisted at
// `<Vault>/.asterlab/gallery_meta.json`, keyed by normalized vault-relative path
// (`filepath.ToSlash`, without leading "./" or "/").
type GalleryMetaStore struct {
	Schema string                   `json:"schema"`
	Photos map[string]PhotoMetadata `json:"photos"`
}

// VaultGalleryScanOptions configures recursive global gallery aggregation across
// `<Vault>/assets/**` and every project's custom `<project>/<dataDir>/**`.
type VaultGalleryScanOptions struct {
	VaultRoot         string
	DefaultDataDir    string                         // default "data"
	ProjectDataDirs   map[string]string              // projectRel -> custom data dir name
	DataDirForProject func(projectRel string) string // optional dynamic resolver (e.g. v.DataDirNameForProject)
}

var galleryMetaMu sync.Mutex

// NormalizeGalleryRelKey normalizes a vault-relative image path to slash form
// without leading "./" or "/".
func NormalizeGalleryRelKey(rel string) string {
	s := filepath.ToSlash(strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/")))
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimLeft(s, "/")
	if s == "." {
		return ""
	}
	return s
}

// VaultRootFromAssetsDir resolves the vault root given an assetsDir path.
// When assetsDir is `<vault>/assets`, returns `<vault>`; for standalone test directories
// not named `assets`, returns assetsDir itself so metadata stays isolated inside that directory.
func VaultRootFromAssetsDir(assetsDir string) string {
	clean := filepath.Clean(strings.TrimSpace(assetsDir))
	if clean == "" || clean == "." {
		return ""
	}
	if strings.EqualFold(filepath.Base(clean), "assets") {
		return filepath.Dir(clean)
	}
	return clean
}

// GalleryMetaPath returns `<vaultRoot>/.asterlab/gallery_meta.json`.
func GalleryMetaPath(vaultRoot string) string {
	clean := filepath.Clean(strings.TrimSpace(vaultRoot))
	if clean == "" || clean == "." {
		return ""
	}
	return filepath.Join(clean, vaultSystemDirName, GalleryMetaFileName)
}

// LoadGalleryMetaStore loads `<vaultRoot>/.asterlab/gallery_meta.json`, returning an
// initialized empty store when the file does not yet exist.
func LoadGalleryMetaStore(vaultRoot string) (*GalleryMetaStore, error) {
	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()
	return loadGalleryMetaStoreLocked(vaultRoot)
}

func loadGalleryMetaStoreLocked(vaultRoot string) (*GalleryMetaStore, error) {
	st := &GalleryMetaStore{
		Schema: GalleryMetaSchema,
		Photos: map[string]PhotoMetadata{},
	}
	p := GalleryMetaPath(vaultRoot)
	if p == "" {
		return st, nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return st, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return st, nil
	}
	var loaded GalleryMetaStore
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return st, err
	}
	if loaded.Schema == "" {
		loaded.Schema = GalleryMetaSchema
	}
	if loaded.Photos == nil {
		loaded.Photos = map[string]PhotoMetadata{}
	}
	// Normalize keys on load.
	norm := make(map[string]PhotoMetadata, len(loaded.Photos))
	for k, v := range loaded.Photos {
		nk := NormalizeGalleryRelKey(k)
		if nk == "" {
			continue
		}
		norm[nk] = v
	}
	loaded.Photos = norm
	return &loaded, nil
}

// SaveGalleryMetaStore atomically persists st to `<vaultRoot>/.asterlab/gallery_meta.json`.
func SaveGalleryMetaStore(vaultRoot string, st *GalleryMetaStore) error {
	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()
	return saveGalleryMetaStoreLocked(vaultRoot, st)
}

func saveGalleryMetaStoreLocked(vaultRoot string, st *GalleryMetaStore) error {
	p := GalleryMetaPath(vaultRoot)
	if p == "" {
		return fmt.Errorf("vaultRoot is required")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if st == nil {
		st = &GalleryMetaStore{Schema: GalleryMetaSchema, Photos: map[string]PhotoMetadata{}}
	}
	if st.Schema == "" {
		st.Schema = GalleryMetaSchema
	}
	if st.Photos == nil {
		st.Photos = map[string]PhotoMetadata{}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// GetGalleryMeta looks up PhotoMetadata in `<vaultRoot>/.asterlab/gallery_meta.json`
// by normalized vault-relative path or LabPhotoID (with read-only fallback to any
// pre-existing legacy `.asterphoto.json` sidecar in `<vaultRoot>/assets/`).
// Returns (meta, matchedRelKey, found).
func GetGalleryMeta(vaultRoot, relKeyOrID string) (PhotoMetadata, string, bool) {
	norm := NormalizeGalleryRelKey(relKeyOrID)
	if norm == "" || strings.TrimSpace(vaultRoot) == "" {
		return PhotoMetadata{}, "", false
	}
	galleryMetaMu.Lock()
	st, _ := loadGalleryMetaStoreLocked(vaultRoot)
	galleryMetaMu.Unlock()

	if st != nil {
		if m, ok := st.Photos[norm]; ok {
			return m, norm, true
		}
		for k, m := range st.Photos {
			if strings.EqualFold(k, norm) {
				return m, k, true
			}
		}
		// Match by LabPhotoID or filename stem.
		wantID := strings.TrimSuffix(filepath.Base(norm), ".asterphoto.json")
		if ext := filepath.Ext(wantID); ext != "" {
			wantID = strings.TrimSuffix(wantID, ext)
		}
		for k, m := range st.Photos {
			if strings.EqualFold(strings.TrimSpace(m.LabPhotoID), wantID) {
				return m, k, true
			}
			kStem := strings.TrimSuffix(filepath.Base(k), filepath.Ext(k))
			if strings.EqualFold(kStem, wantID) {
				return m, k, true
			}
		}
	}

	// Read-only legacy `.asterphoto.json` fallback so pre-v2 vaults migrate seamlessly.
	if m, key, ok := readLegacySidecarFallback(vaultRoot, norm); ok {
		return m, key, true
	}
	return PhotoMetadata{}, "", false
}

func readLegacySidecarFallback(vaultRoot, norm string) (PhotoMetadata, string, bool) {
	// Direct sibling sidecar for a relative image path.
	if strings.Contains(norm, "/") {
		stem := strings.TrimSuffix(norm, filepath.Ext(norm))
		cand := filepath.Join(vaultRoot, filepath.FromSlash(stem)+".asterphoto.json")
		if m, err := readDirectSidecarFile(cand); err == nil {
			return m, norm, true
		}
	}
	// Legacy `<vault>/assets/<id>.asterphoto.json` or `<vaultRoot>/<id>.asterphoto.json`.
	id := strings.TrimSuffix(filepath.Base(norm), ".asterphoto.json")
	if ext := filepath.Ext(id); ext != "" {
		id = strings.TrimSuffix(id, ext)
	}
	for _, dir := range []string{filepath.Join(vaultRoot, "assets"), vaultRoot} {
		cand := filepath.Join(dir, id+".asterphoto.json")
		if m, err := readDirectSidecarFile(cand); err == nil {
			key := id
			if filepath.Base(dir) == "assets" {
				key = "assets/" + id
				for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp", ".tif", ".tiff", ".bmp", ".gif"} {
					if _, sErr := os.Stat(filepath.Join(dir, id+ext)); sErr == nil {
						key = "assets/" + id + ext
						break
					}
				}
			}
			return m, key, true
		}
	}
	return PhotoMetadata{}, "", false
}

// UpsertGalleryMeta atomically saves meta into `<vaultRoot>/.asterlab/gallery_meta.json`
// keyed by normalized relKey (NEVER creates `.asterphoto.json` sidecar files).
func UpsertGalleryMeta(vaultRoot, relKey string, meta PhotoMetadata) error {
	norm := NormalizeGalleryRelKey(relKey)
	if norm == "" {
		return fmt.Errorf("gallery metadata key is required")
	}
	if meta.Schema == "" {
		meta.Schema = MetadataSchema
	}
	if meta.Experiment.NonDestructiveOps == nil {
		meta.Experiment.NonDestructiveOps = []string{}
	}
	if meta.LabPhotoID == "" {
		meta.LabPhotoID = strings.TrimSuffix(filepath.Base(norm), filepath.Ext(norm))
	}

	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()
	st, err := loadGalleryMetaStoreLocked(vaultRoot)
	if err != nil {
		st = &GalleryMetaStore{Schema: GalleryMetaSchema, Photos: map[string]PhotoMetadata{}}
	}
	st.Photos[norm] = meta
	return saveGalleryMetaStoreLocked(vaultRoot, st)
}

// UpdateGalleryMeta mutates an existing (or newly synthesized) entry in `<vaultRoot>/.asterlab/gallery_meta.json`.
func UpdateGalleryMeta(vaultRoot, relKeyOrID string, mutate func(*PhotoMetadata)) (PhotoMetadata, string, error) {
	norm := NormalizeGalleryRelKey(relKeyOrID)
	if norm == "" {
		return PhotoMetadata{}, "", fmt.Errorf("gallery photo key/id is required")
	}
	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()

	st, err := loadGalleryMetaStoreLocked(vaultRoot)
	if err != nil {
		st = &GalleryMetaStore{Schema: GalleryMetaSchema, Photos: map[string]PhotoMetadata{}}
	}

	matchedKey := ""
	var meta PhotoMetadata
	found := false
	if m, ok := st.Photos[norm]; ok {
		meta, matchedKey, found = m, norm, true
	} else {
		wantID := strings.TrimSuffix(filepath.Base(norm), ".asterphoto.json")
		if ext := filepath.Ext(wantID); ext != "" {
			wantID = strings.TrimSuffix(wantID, ext)
		}
		for k, m := range st.Photos {
			if strings.EqualFold(k, norm) || strings.EqualFold(strings.TrimSpace(m.LabPhotoID), wantID) ||
				strings.EqualFold(strings.TrimSuffix(filepath.Base(k), filepath.Ext(k)), wantID) {
				meta, matchedKey, found = m, k, true
				break
			}
		}
	}
	if !found {
		if leg, legKey, ok := readLegacySidecarFallback(vaultRoot, norm); ok {
			meta, matchedKey, found = leg, legKey, true
		}
	}
	if !found {
		// Check if a matching image file exists in assets/ to key by its real vault-relative path.
		id := strings.TrimSuffix(filepath.Base(norm), ".asterphoto.json")
		if ext := filepath.Ext(id); ext != "" {
			id = strings.TrimSuffix(id, ext)
		}
		matchedKey = norm
		if !strings.Contains(matchedKey, "/") {
			assetsDir := filepath.Join(vaultRoot, "assets")
			for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp", ".tif", ".tiff", ".bmp", ".gif"} {
				if _, sErr := os.Stat(filepath.Join(assetsDir, id+ext)); sErr == nil {
					matchedKey = "assets/" + id + ext
					break
				}
			}
			if matchedKey == norm {
				matchedKey = "assets/" + id
			}
		}
		meta = PhotoMetadata{
			Schema:     MetadataSchema,
			LabPhotoID: id,
			Experiment: ExperimentInfo{
				FrameRole:         RoleSample,
				Bucket:            BucketDarkroom,
				CapturedAt:        time.Now().Format(time.RFC3339),
				NonDestructiveOps: []string{},
			},
		}
	}
	if mutate != nil {
		mutate(&meta)
	}
	if meta.Schema == "" {
		meta.Schema = MetadataSchema
	}
	if meta.Experiment.NonDestructiveOps == nil {
		meta.Experiment.NonDestructiveOps = []string{}
	}
	st.Photos[matchedKey] = meta
	if err := saveGalleryMetaStoreLocked(vaultRoot, st); err != nil {
		return PhotoMetadata{}, "", err
	}
	return meta, matchedKey, nil
}

// DeleteGalleryMeta removes an entry from `<vaultRoot>/.asterlab/gallery_meta.json`.
func DeleteGalleryMeta(vaultRoot, relKeyOrID string) error {
	norm := NormalizeGalleryRelKey(relKeyOrID)
	if norm == "" || strings.TrimSpace(vaultRoot) == "" {
		return nil
	}
	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()
	st, err := loadGalleryMetaStoreLocked(vaultRoot)
	if err != nil || len(st.Photos) == 0 {
		return nil
	}
	changed := false
	if _, ok := st.Photos[norm]; ok {
		delete(st.Photos, norm)
		changed = true
	} else {
		wantID := strings.TrimSuffix(filepath.Base(norm), filepath.Ext(norm))
		for k, m := range st.Photos {
			if strings.EqualFold(k, norm) || strings.EqualFold(m.LabPhotoID, wantID) {
				delete(st.Photos, k)
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return saveGalleryMetaStoreLocked(vaultRoot, st)
}

// MoveGalleryMeta updates keys in `<vaultRoot>/.asterlab/gallery_meta.json` when a file or folder is renamed/moved.
func MoveGalleryMeta(vaultRoot, oldRel, newRel string) error {
	oldKey := NormalizeGalleryRelKey(oldRel)
	newKey := NormalizeGalleryRelKey(newRel)
	if oldKey == "" || newKey == "" || oldKey == newKey || strings.TrimSpace(vaultRoot) == "" {
		return nil
	}
	galleryMetaMu.Lock()
	defer galleryMetaMu.Unlock()
	st, err := loadGalleryMetaStoreLocked(vaultRoot)
	if err != nil || len(st.Photos) == 0 {
		return nil
	}
	changed := false
	updates := map[string]PhotoMetadata{}
	var deletes []string
	for k, m := range st.Photos {
		if k == oldKey {
			deletes = append(deletes, k)
			updates[newKey] = m
			changed = true
		} else if strings.HasPrefix(k, oldKey+"/") {
			deletes = append(deletes, k)
			updates[newKey+k[len(oldKey):]] = m
			changed = true
		}
	}
	if !changed {
		return nil
	}
	for _, k := range deletes {
		delete(st.Photos, k)
	}
	for k, m := range updates {
		st.Photos[k] = m
	}
	return saveGalleryMetaStoreLocked(vaultRoot, st)
}

func resolveDataDirNameForProject(opts VaultGalleryScanOptions, projectRel string) string {
	if opts.DataDirForProject != nil {
		if n := strings.TrimSpace(opts.DataDirForProject(projectRel)); n != "" {
			return n
		}
	}
	norm := NormalizeGalleryRelKey(projectRel)
	if len(opts.ProjectDataDirs) > 0 && norm != "" {
		if n, ok := opts.ProjectDataDirs[norm]; ok && strings.TrimSpace(n) != "" {
			return strings.TrimSpace(n)
		}
		for k, v := range opts.ProjectDataDirs {
			if strings.EqualFold(NormalizeGalleryRelKey(k), norm) && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		if idx := strings.IndexByte(norm, '/'); idx > 0 {
			top := norm[:idx]
			for k, v := range opts.ProjectDataDirs {
				if strings.EqualFold(NormalizeGalleryRelKey(k), top) && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	if def := strings.TrimSpace(opts.DefaultDataDir); def != "" {
		return def
	}
	return "data"
}

// ScanVaultGallery recursively aggregates ALL scientific images across:
//   - `<Vault>/assets/**`
//   - Every project folder's custom `<project>/<dataDir>/**` (at any nesting depth, recording Project & SubFolder)
//
// Metadata is loaded centrally from `<Vault>/.asterlab/gallery_meta.json` with read-only
// fallback to any pre-existing legacy `.asterphoto.json` sidecar (ZERO sidecar writes!).
func ScanVaultGallery(opts VaultGalleryScanOptions) []GalleryItem {
	root := filepath.Clean(strings.TrimSpace(opts.VaultRoot))
	if root == "" || root == "." {
		return nil
	}
	store, _ := LoadGalleryMetaStore(root)
	if store == nil {
		store = &GalleryMetaStore{Schema: GalleryMetaSchema, Photos: map[string]PhotoMetadata{}}
	}

	// Build secondary lookup from LabPhotoID -> storeKey for central entries keyed differently.
	storeKeyByID := make(map[string]string, len(store.Photos))
	for k, m := range store.Photos {
		if id := strings.ToLower(strings.TrimSpace(m.LabPhotoID)); id != "" {
			storeKeyByID[id] = k
		}
		stem := strings.ToLower(strings.TrimSuffix(filepath.Base(k), filepath.Ext(k)))
		if stem != "" {
			if _, exists := storeKeyByID[stem]; !exists {
				storeKeyByID[stem] = k
			}
		}
	}

	usedStoreKeys := map[string]bool{}
	seenRelPaths := map[string]bool{}
	var items []GalleryItem

	registerImage := func(absPath, projectRel, subFolder string, info fs.FileInfo) {
		relOS, err := filepath.Rel(root, absPath)
		if err != nil {
			return
		}
		rel := NormalizeGalleryRelKey(relOS)
		if rel == "" || seenRelPaths[strings.ToLower(rel)] {
			return
		}
		seenRelPaths[strings.ToLower(rel)] = true

		ext := filepath.Ext(absPath)
		stem := strings.TrimSuffix(filepath.Base(absPath), ext)
		dirAbs := filepath.Dir(absPath)

		var meta PhotoMetadata
		hasMeta := false
		if m, ok := store.Photos[rel]; ok {
			meta = m
			hasMeta = true
			usedStoreKeys[rel] = true
		} else if sk, ok := storeKeyByID[strings.ToLower(stem)]; ok {
			// Match central entry by stem if it lives in the same folder or has no explicit file.
			skDir := filepath.ToSlash(filepath.Dir(sk))
			relDir := filepath.ToSlash(filepath.Dir(rel))
			if skDir == relDir || !strings.Contains(sk, ".") {
				meta = store.Photos[sk]
				hasMeta = true
				usedStoreKeys[sk] = true
			}
		}
		if !hasMeta {
			// Read-only fallback to pre-existing legacy `.asterphoto.json` sidecar.
			legCand := filepath.Join(dirAbs, stem+".asterphoto.json")
			if m, rErr := readDirectSidecarFile(legCand); rErr == nil {
				meta = m
				hasMeta = true
			}
		}
		if !hasMeta {
			capturedAt := ""
			if info != nil {
				capturedAt = info.ModTime().UTC().Format(time.RFC3339)
			}
			meta = PhotoMetadata{
				Schema:     MetadataSchema,
				LabPhotoID: stem,
				Raw: RawInfo{
					Format: "file_" + strings.TrimPrefix(strings.ToLower(ext), "."),
				},
				Calibration: CalibrationInfo{
					ColorSpacePreview: "sRGB",
				},
				Experiment: ExperimentInfo{
					ExperimentID:      projectRel,
					SlotLabel:         subFolder,
					FrameRole:         RoleSample,
					CapturedAt:        capturedAt,
					Bucket:            BucketDarkroom,
					NonDestructiveOps: []string{},
				},
			}
		}

		id := strings.TrimSpace(meta.LabPhotoID)
		if id == "" {
			id = stem
			meta.LabPhotoID = id
		}
		if meta.Experiment.Bucket == "" {
			meta.Experiment.Bucket = BucketDarkroom
		}
		if meta.Experiment.CapturedAt == "" && info != nil {
			meta.Experiment.CapturedAt = info.ModTime().UTC().Format(time.RFC3339)
		}

		expPath := meta.Experiment.ExperimentID
		if expPath == "" {
			expPath = projectRel
		}
		item := GalleryItem{
			LabPhotoID:     id,
			RelPath:        rel,
			Project:        projectRel,
			SubFolder:      subFolder,
			ExperimentPath: expPath,
			PreviewRel:     "./" + rel,
			PreviewAbs:     absPath,
			Meta:           meta,
		}
		rawCand := filepath.Join(dirAbs, stem+".dng")
		if _, sErr := os.Stat(rawCand); sErr == nil {
			if rawRelOS, rErr := filepath.Rel(root, rawCand); rErr == nil {
				item.RawAbs = rawCand
				item.RawRel = "./" + NormalizeGalleryRelKey(rawRelOS)
				item.HasRaw = true
			}
		}
		items = append(items, item)
	}

	// Track legacy `.asterphoto.json` files inside assets/ that have no preview image yet
	// (backward-compatible support for metadata-only unit fixtures).
	var orphanSidecars []string

	walkImageTree := func(baseAbs, projectRel string) {
		if _, err := os.Stat(baseAbs); err != nil {
			return
		}
		_ = filepath.WalkDir(baseAbs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if path != baseAbs && (name == vaultSystemDirName || strings.HasPrefix(name, ".")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			low := strings.ToLower(name)
			if strings.HasSuffix(low, ".asterphoto.json") {
				if projectRel == "" {
					orphanSidecars = append(orphanSidecars, path)
				}
				return nil
			}
			if !IsSupportedGalleryImageExt(filepath.Ext(name)) {
				return nil
			}
			subFolder := ""
			if projectRel != "" {
				if relSub, rErr := filepath.Rel(baseAbs, filepath.Dir(path)); rErr == nil {
					relSub = filepath.ToSlash(relSub)
					if relSub != "." {
						subFolder = relSub
					}
				}
			}
			info, _ := d.Info()
			registerImage(path, projectRel, subFolder, info)
			return nil
		})
	}

	// 1. Scan `<Vault>/assets/**` recursively (or standalone directory when VaultRoot has no assets/ subdir).
	assetsAbs := filepath.Join(root, "assets")
	if fi, err := os.Stat(assetsAbs); err == nil && fi.IsDir() {
		walkImageTree(assetsAbs, "")
	} else {
		// Standalone test dir passed directly to ScanLabGallery(tempDir).
		walkImageTree(root, "")
	}

	// 2. Recursively discover every project folder's custom `<project>/<dataDir>/**` at any depth.
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path == root {
			return nil
		}
		name := d.Name()
		if name == vaultSystemDirName || strings.HasPrefix(name, ".") {
			return filepath.SkipDir
		}
		relOS, rErr := filepath.Rel(root, path)
		if rErr != nil {
			return nil
		}
		rel := NormalizeGalleryRelKey(relOS)
		if rel == "assets" || strings.HasPrefix(rel, "assets/") || rel == "templates" || strings.HasPrefix(rel, "templates/") {
			return filepath.SkipDir
		}
		idx := strings.LastIndexByte(rel, '/')
		if idx > 0 {
			projRel := rel[:idx]
			leaf := rel[idx+1:]
			wantDataDir := resolveDataDirNameForProject(opts, projRel)
			if strings.EqualFold(leaf, wantDataDir) {
				walkImageTree(path, projRel)
				return filepath.SkipDir
			}
		}
		return nil
	})

	// 3. Include metadata-only legacy sidecars in assets/ whose image file wasn't present.
	seenIDs := make(map[string]bool, len(items))
	for _, it := range items {
		seenIDs[strings.ToLower(it.LabPhotoID)] = true
	}
	for _, scPath := range orphanSidecars {
		id := strings.TrimSuffix(filepath.Base(scPath), ".asterphoto.json")
		if seenIDs[strings.ToLower(id)] {
			continue
		}
		meta, err := readDirectSidecarFile(scPath)
		if err != nil {
			continue
		}
		if meta.LabPhotoID != "" {
			id = meta.LabPhotoID
		}
		if seenIDs[strings.ToLower(id)] {
			continue
		}
		if meta.Experiment.Bucket == "" {
			meta.Experiment.Bucket = BucketDarkroom
		}
		seenIDs[strings.ToLower(id)] = true
		item := GalleryItem{
			LabPhotoID:     id,
			ExperimentPath: meta.Experiment.ExperimentID,
			Meta:           meta,
		}
		rawCand := filepath.Join(filepath.Dir(scPath), id+".dng")
		if _, sErr := os.Stat(rawCand); sErr == nil {
			if rawRelOS, rErr := filepath.Rel(root, rawCand); rErr == nil {
				item.RawAbs = rawCand
				item.RawRel = "./" + NormalizeGalleryRelKey(rawRelOS)
				item.HasRaw = true
			}
		}
		items = append(items, item)
	}

	// 4. Include metadata-only central store entries (e.g. pre-registered gallery.update records).
	for k, meta := range store.Photos {
		if usedStoreKeys[k] {
			continue
		}
		id := strings.TrimSpace(meta.LabPhotoID)
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(k), filepath.Ext(k))
		}
		if seenIDs[strings.ToLower(id)] {
			continue
		}
		if meta.Experiment.Bucket == "" {
			meta.Experiment.Bucket = BucketDarkroom
		}
		seenIDs[strings.ToLower(id)] = true
		item := GalleryItem{
			LabPhotoID:     id,
			RelPath:        k,
			ExperimentPath: meta.Experiment.ExperimentID,
			Meta:           meta,
		}
		absCand := filepath.Join(root, filepath.FromSlash(k))
		if _, sErr := os.Stat(absCand); sErr == nil {
			item.PreviewAbs = absCand
			item.PreviewRel = "./" + k
		}
		rawCand := filepath.Join(filepath.Dir(absCand), id+".dng")
		if _, sErr := os.Stat(rawCand); sErr == nil {
			if rawRelOS, rErr := filepath.Rel(root, rawCand); rErr == nil {
				item.RawAbs = rawCand
				item.RawRel = "./" + NormalizeGalleryRelKey(rawRelOS)
				item.HasRaw = true
			}
		}
		items = append(items, item)
	}

	sort.Slice(items, func(i, j int) bool {
		ci, cj := items[i].Meta.Experiment.CapturedAt, items[j].Meta.Experiment.CapturedAt
		if ci != cj {
			return ci > cj
		}
		if items[i].LabPhotoID != items[j].LabPhotoID {
			return items[i].LabPhotoID > items[j].LabPhotoID
		}
		return items[i].RelPath < items[j].RelPath
	})
	return items
}
