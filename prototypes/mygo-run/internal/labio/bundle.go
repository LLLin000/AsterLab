package labio

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	AsterBundleFormat        = "asterbundle"
	AsterBundleSchemaVersion = 1
	ROCrateContext11         = "https://w3id.org/ro/crate/1.1/context"
	ROCrateProfile11         = "https://w3id.org/ro/crate/1.1"
)

// BundleFileEntry describes one file inside an `.asterbundle` archive.
type BundleFileEntry struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"` // experiment | asset | plan_snapshot | run | seal | public_key | extra
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
}

// AsterBundleManifest is stored as `manifest.json` at the root of an `.asterbundle` ZIP.
type AsterBundleManifest struct {
	Format            string            `json:"format"`
	SchemaVersion     int               `json:"schemaVersion"`
	CreatedAt         string            `json:"createdAt"`
	ExperimentRelPath string            `json:"experimentRelPath"`
	Title             string            `json:"title,omitempty"`
	Files             []BundleFileEntry `json:"files"`
}

// AsterBundleOptions configures ExportAsterBundle.
type AsterBundleOptions struct {
	Title           string
	ExtraRelPaths   []string // additional vault-relative files to include
	IncludeAllAssets bool    // include all files under <vaultRoot>/assets/ (otherwise only referenced assets)
}

// AsterBundleImportOptions configures ImportAsterBundle.
type AsterBundleImportOptions struct {
	OverwriteExisting bool
}

// AsterBundleImportResult summarizes the files verified and written by ImportAsterBundle.
type AsterBundleImportResult struct {
	Manifest          AsterBundleManifest `json:"manifest"`
	ExperimentRelPath string              `json:"experimentRelPath"`
	ImportedFiles     []string            `json:"importedFiles"`
	AssetFiles        []string            `json:"assetFiles"`
	SnapshotFiles     []string            `json:"snapshotFiles"`
	RunFiles          []string            `json:"runFiles,omitempty"`
	SealFiles         []string            `json:"sealFiles,omitempty"`
	PublicKeyFiles    []string            `json:"publicKeyFiles,omitempty"`
}

var (
	reBundleAssetRef    = regexp.MustCompile(`(?:\./)?((?:assets|data)/[^\r\n"'<>\]\x60]+)`)
	reBundleWikiLinkRef = regexp.MustCompile(`(!?\[\[)([^\]\r\n]+)(\]\])`)
	reBundleSnapshotRef = regexp.MustCompile(`(?:\./)?(\.asterlab/plan-snapshots/[A-Za-z0-9_.\-/]+\.md)`)
)

// ExportAsterBundle packages a `.md` experiment along with its referenced `./assets/`
// and `.asterlab/plan-snapshots/` into a self-contained `.asterbundle` ZIP with SHA-256 `manifest.json`.
func ExportAsterBundle(vaultRoot, expRelPath string, opts ...AsterBundleOptions) ([]byte, error) {
	if strings.TrimSpace(vaultRoot) == "" || strings.TrimSpace(expRelPath) == "" {
		return nil, errors.New("labio: vaultRoot and expRelPath are required")
	}
	var opt AsterBundleOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	rootAbs, err := filepath.Abs(vaultRoot)
	if err != nil {
		return nil, err
	}
	normExpRel, err := sanitizeBundleRelPath(expRelPath)
	if err != nil {
		return nil, fmt.Errorf("labio: invalid experiment path: %w", err)
	}
	expAbs, err := safeJoinUnder(rootAbs, normExpRel)
	if err != nil {
		return nil, err
	}
	expBytes, err := os.ReadFile(expAbs)
	if err != nil {
		return nil, fmt.Errorf("labio: read experiment %s: %w", normExpRel, err)
	}

	type filePayload struct {
		rel  string
		kind string
		data []byte
	}
	seen := map[string]bool{}
	var payloads []filePayload

	addVaultFile := func(rel, kind string, required bool) error {
		norm, sErr := sanitizeBundleRelPath(rel)
		if sErr != nil {
			return sErr
		}
		if isDenylistedPrivateKeyPath(norm) {
			if required {
				return fmt.Errorf("labio: refusing to bundle private key file %q", norm)
			}
			return nil
		}
		if seen[norm] {
			return nil
		}
		abs, jErr := safeJoinUnder(rootAbs, norm)
		if jErr != nil {
			return jErr
		}
		raw, rErr := os.ReadFile(abs)
		if rErr != nil {
			if !required && os.IsNotExist(rErr) {
				return nil
			}
			return fmt.Errorf("labio: read %s: %w", norm, rErr)
		}
		seen[norm] = true
		payloads = append(payloads, filePayload{rel: norm, kind: kind, data: raw})
		return nil
	}

	if err := addVaultFile(normExpRel, "experiment", true); err != nil {
		return nil, err
	}

	dataCfg := loadBundleVaultDataConfig(rootAbs)
	expText := string(expBytes)
	for _, assetRel := range collectBundleAssetRefs(rootAbs, normExpRel, expText, dataCfg) {
		if err := addVaultFile(assetRel, "asset", false); err != nil {
			return nil, err
		}
	}
	for _, m := range reBundleSnapshotRef.FindAllStringSubmatch(expText, -1) {
		if len(m) >= 2 {
			if err := addVaultFile(m[1], "plan_snapshot", false); err != nil {
				return nil, err
			}
		}
	}

	// Include matching `.asterlab/seals/*.seal.json` and public verification keys (`*.pub.json`),
	// strictly excluding private keys (`*.key.json`, `*.key.enc.json`, `lan_tls.key.pem`, etc.).
	for _, sealInfo := range findMatchingSealFiles(rootAbs, normExpRel) {
		if err := addVaultFile(sealInfo.sealRel, "seal", false); err != nil {
			return nil, err
		}
		if sealInfo.keyID != "" && isSafeBundleKeyID(sealInfo.keyID) {
			pubRel := ".asterlab/keys/" + sealInfo.keyID + ".pub.json"
			if err := addVaultFile(pubRel, "public_key", false); err != nil {
				return nil, err
			}
		}
	}

	// Also include matching `.asterlab/runs/*.json` execution records belonging to this experiment.
	expDocID := extractBundleFrontmatterID(expText)
	runsDir := filepath.Join(rootAbs, ".asterlab", "runs")
	if entries, rErr := os.ReadDir(runsDir); rErr == nil {
		for _, de := range entries {
			if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") || strings.Contains(strings.ToLower(de.Name()), ".sync-conflict-") {
				continue
			}
			runRel := ".asterlab/runs/" + de.Name()
			runAbs, jErr := safeJoinUnder(rootAbs, runRel)
			if jErr != nil {
				continue
			}
			rawRun, rfErr := os.ReadFile(runAbs)
			if rfErr != nil {
				continue
			}
			var meta struct {
				DesignRelPath string `json:"designRelPath"`
				DesignDocID   string `json:"designDocId"`
			}
			if jErr := json.Unmarshal(rawRun, &meta); jErr != nil {
				continue
			}
			matched := false
			metaDocID := strings.TrimSpace(meta.DesignDocID)
			if expDocID != "" && metaDocID != "" {
				matched = expDocID == metaDocID
			} else if strings.TrimSpace(meta.DesignRelPath) != "" {
				if normRunDesign, nErr := sanitizeBundleRelPath(meta.DesignRelPath); nErr == nil {
					matched = normRunDesign == normExpRel
				}
			}
			if !matched {
				continue
			}
			if err := addVaultFile(runRel, "run", false); err != nil {
				return nil, err
			}
			for _, assetRel := range collectBundleAssetRefs(rootAbs, normExpRel, string(rawRun), dataCfg) {
				if err := addVaultFile(assetRel, "asset", false); err != nil {
					return nil, err
				}
			}
		}
	}

	// Also include any `.asterlab/plan-snapshots/` matching frontmatter plan_snapshot key or sha256 if present.
	snapDir := filepath.Join(rootAbs, ".asterlab", "plan-snapshots")
	if opt.IncludeAllAssets {
		assetsRoot := filepath.Join(rootAbs, "assets")
		_ = filepath.WalkDir(assetsRoot, func(p string, d os.DirEntry, wErr error) error {
			if wErr != nil || d.IsDir() {
				return nil
			}
			if rel, rErr := filepath.Rel(rootAbs, p); rErr == nil {
				_ = addVaultFile(filepath.ToSlash(rel), "asset", false)
			}
			return nil
		})
	}

	for _, extraRel := range opt.ExtraRelPaths {
		kind := "extra"
		norm, err := sanitizeBundleRelPath(extraRel)
		if err != nil {
			return nil, err
		}
		if isDenylistedPrivateKeyPath(norm) {
			return nil, fmt.Errorf("labio: refusing to bundle private key file %q", norm)
		}
		switch {
		case strings.HasPrefix(norm, "assets/") || strings.HasPrefix(norm, "data/"):
			kind = "asset"
		case strings.HasPrefix(norm, ".asterlab/plan-snapshots/"):
			kind = "plan_snapshot"
		case strings.HasPrefix(norm, ".asterlab/runs/"):
			kind = "run"
		case strings.HasPrefix(norm, ".asterlab/seals/") && strings.HasSuffix(strings.ToLower(norm), ".seal.json"):
			kind = "seal"
		case strings.HasPrefix(norm, ".asterlab/keys/") && strings.HasSuffix(strings.ToLower(norm), ".pub.json"):
			kind = "public_key"
		}
		if err := addVaultFile(norm, kind, true); err != nil {
			return nil, err
		}
	}
	_ = snapDir

	sort.Slice(payloads, func(i, j int) bool {
		return payloads[i].rel < payloads[j].rel
	})

	manifest := AsterBundleManifest{
		Format:            AsterBundleFormat,
		SchemaVersion:     AsterBundleSchemaVersion,
		CreatedAt:         time.Now().UTC().Format(time.RFC3339),
		ExperimentRelPath: normExpRel,
		Title:             strings.TrimSpace(opt.Title),
		Files:             make([]BundleFileEntry, 0, len(payloads)),
	}
	for _, p := range payloads {
		sum := sha256.Sum256(p.data)
		manifest.Files = append(manifest.Files, BundleFileEntry{
			Path:      p.rel,
			Kind:      p.kind,
			SHA256:    hex.EncodeToString(sum[:]),
			SizeBytes: int64(len(p.data)),
		})
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if w, err := zw.Create("manifest.json"); err != nil {
		return nil, err
	} else if _, err := w.Write(manifestBytes); err != nil {
		return nil, err
	}
	for _, p := range payloads {
		w, err := zw.Create(p.rel)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(p.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ImportAsterBundle verifies `manifest.json` SHA-256 digests and zip-slip path safety
// before atomically extracting an `.asterbundle` into destVaultRoot.
func ImportAsterBundle(bundleZip []byte, destVaultRoot string, opts ...AsterBundleImportOptions) (*AsterBundleImportResult, error) {
	if len(bundleZip) == 0 {
		return nil, errors.New("labio: empty asterbundle archive")
	}
	if strings.TrimSpace(destVaultRoot) == "" {
		return nil, errors.New("labio: destVaultRoot is required")
	}
	var opt AsterBundleImportOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	rootAbs, err := filepath.Abs(destVaultRoot)
	if err != nil {
		return nil, err
	}

	zr, err := zip.NewReader(bytes.NewReader(bundleZip), int64(len(bundleZip)))
	if err != nil {
		return nil, fmt.Errorf("labio: open asterbundle zip: %w", err)
	}

	zipEntries := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		// Reject symlinks or special device modes.
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("labio: zip-slip symlink rejected: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if _, err := sanitizeBundleRelPath(f.Name); err != nil {
				return nil, fmt.Errorf("labio: zip-slip path traversal rejected (%s): %w", f.Name, err)
			}
			continue
		}
		norm, err := sanitizeBundleRelPath(f.Name)
		if err != nil {
			return nil, fmt.Errorf("labio: zip-slip path traversal rejected (%s): %w", f.Name, err)
		}
		if isDenylistedPrivateKeyPath(norm) {
			return nil, fmt.Errorf("labio: private key file rejected in archive: %s", norm)
		}
		if _, err := safeJoinUnder(rootAbs, norm); err != nil {
			return nil, fmt.Errorf("labio: unsafe destination path (%s): %w", f.Name, err)
		}
		raw, err := readZipBytes(f)
		if err != nil {
			return nil, err
		}
		zipEntries[norm] = raw
	}

	manifestRaw, ok := zipEntries["manifest.json"]
	if !ok {
		return nil, errors.New("labio: asterbundle missing manifest.json")
	}
	var manifest AsterBundleManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return nil, fmt.Errorf("labio: parse manifest.json: %w", err)
	}
	if manifest.Format != AsterBundleFormat || manifest.SchemaVersion <= 0 {
		return nil, fmt.Errorf("labio: invalid asterbundle manifest format %q v%d", manifest.Format, manifest.SchemaVersion)
	}
	if len(manifest.Files) == 0 {
		return nil, errors.New("labio: asterbundle manifest contains no files")
	}

	manifestSet := map[string]bool{"manifest.json": true}
	for _, entry := range manifest.Files {
		norm, err := sanitizeBundleRelPath(entry.Path)
		if err != nil {
			return nil, fmt.Errorf("labio: invalid manifest path %q: %w", entry.Path, err)
		}
		raw, exists := zipEntries[norm]
		if !exists {
			return nil, fmt.Errorf("labio: manifest entry %q missing from archive", norm)
		}
		if int64(len(raw)) != entry.SizeBytes {
			return nil, fmt.Errorf("labio: size mismatch for %s: got %d want %d", norm, len(raw), entry.SizeBytes)
		}
		sum := sha256.Sum256(raw)
		gotHex := hex.EncodeToString(sum[:])
		if !strings.EqualFold(gotHex, strings.TrimSpace(entry.SHA256)) {
			return nil, fmt.Errorf("labio: SHA-256 checksum mismatch for %s: got %s want %s", norm, gotHex, entry.SHA256)
		}
		manifestSet[norm] = true
	}

	for name := range zipEntries {
		if !manifestSet[name] {
			return nil, fmt.Errorf("labio: unverified archive entry %q not listed in manifest.json", name)
		}
	}

	if err := os.MkdirAll(rootAbs, 0o755); err != nil {
		return nil, err
	}

	res := &AsterBundleImportResult{
		Manifest:          manifest,
		ExperimentRelPath: manifest.ExperimentRelPath,
	}

	// Stage and check overwrite conflicts before writing.
	if !opt.OverwriteExisting {
		for _, entry := range manifest.Files {
			norm, _ := sanitizeBundleRelPath(entry.Path)
			if entry.Kind == "asset" || entry.Kind == "plan_snapshot" || entry.Kind == "run" {
				// Content-addressed / immutable assets, snapshots, and isolated runs can safely deduplicate.
				continue
			}
			dstAbs, err := safeJoinUnder(rootAbs, norm)
			if err != nil {
				return nil, err
			}
			if _, statErr := os.Stat(dstAbs); statErr == nil {
				return nil, fmt.Errorf("labio: destination file %s already exists", norm)
			}
		}
	}

	for _, entry := range manifest.Files {
		norm, _ := sanitizeBundleRelPath(entry.Path)
		dstAbs, err := safeJoinUnder(rootAbs, norm)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return nil, err
		}
		if err := writeFileAtomicSimple(dstAbs, zipEntries[norm]); err != nil {
			return nil, err
		}
		res.ImportedFiles = append(res.ImportedFiles, norm)
		switch entry.Kind {
		case "asset":
			res.AssetFiles = append(res.AssetFiles, norm)
		case "plan_snapshot":
			res.SnapshotFiles = append(res.SnapshotFiles, norm)
		case "run":
			res.RunFiles = append(res.RunFiles, norm)
		case "seal":
			res.SealFiles = append(res.SealFiles, norm)
		case "public_key":
			res.PublicKeyFiles = append(res.PublicKeyFiles, norm)
		}
	}

	return res, nil
}

// ELNArtifact represents a file included in an RO-Crate v1.1 `.eln` package.
type ELNArtifact struct {
	CratePath   string `json:"cratePath"`   // relative path inside crate, e.g. "archive/plan-snapshot.md" or "assets/plate.csv"
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MediaType   string `json:"mediaType,omitempty"`
	Data        []byte `json:"-"`
}

// ELNExportInput configures RO-Crate v1.1 `.eln` packaging.
type ELNExportInput struct {
	Title          string        `json:"title"`
	Description    string        `json:"description,omitempty"`
	AuthorName     string        `json:"authorName,omitempty"`
	AuthorORCID    string        `json:"authorOrcid,omitempty"`
	LicenseURL     string        `json:"licenseUrl,omitempty"`
	DatePublished  string        `json:"datePublished,omitempty"`
	ExperimentName string        `json:"experimentName,omitempty"` // defaults to "experiment.md"
	AsterML        []byte        `json:"-"`
	ArchiveFiles   []ELNArtifact `json:"archiveFiles,omitempty"` // e.g. plan snapshots, run JSONs, XLSX/CSV exports
	SealFiles      []ELNArtifact `json:"sealFiles,omitempty"`    // `.seal.json` and `*.pub.json` verification artifacts
	RawAssets      []ELNArtifact `json:"rawAssets,omitempty"`    // raw instrument/image assets
}

// ExportELN creates an ELN Consortium / RO-Crate v1.1 compliant `.eln` ZIP archive
// containing `ro-crate-metadata.json`, the experiment `.md`, `archive/` files,
// seal/public-key verification files, and raw `assets/`.
func ExportELN(in ELNExportInput) ([]byte, error) {
	if len(in.AsterML) == 0 && len(in.ArchiveFiles) == 0 && len(in.SealFiles) == 0 && len(in.RawAssets) == 0 {
		return nil, errors.New("labio: ELN export requires experiment source or artifacts")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "AsterLab Experiment"
	}
	pubDate := strings.TrimSpace(in.DatePublished)
	if pubDate == "" {
		pubDate = time.Now().UTC().Format(time.RFC3339)
	}
	licenseURL := strings.TrimSpace(in.LicenseURL)
	if licenseURL == "" {
		licenseURL = "https://creativecommons.org/licenses/by/4.0/"
	}

	type crateFile struct {
		path      string
		name      string
		desc      string
		mediaType string
		data      []byte
		sha256    string
	}

	seen := map[string]bool{}
	var files []crateFile
	addCrateFile := func(defaultPrefix string, art ELNArtifact) error {
		p := strings.TrimSpace(art.CratePath)
		if p == "" {
			p = filepath.ToSlash(filepath.Join(defaultPrefix, filepath.Base(art.Name)))
		} else if defaultPrefix != "" && !strings.HasPrefix(p, defaultPrefix+"/") && !strings.Contains(p, "/") {
			p = defaultPrefix + "/" + p
		}
		norm, err := sanitizeBundleRelPath(p)
		if err != nil {
			return err
		}
		if norm == "ro-crate-metadata.json" {
			return errors.New("labio: artifact cannot overwrite ro-crate-metadata.json")
		}
		if isDenylistedPrivateKeyPath(norm) {
			return fmt.Errorf("labio: refusing to include private key file %q in RO-Crate export", norm)
		}
		if seen[norm] {
			return nil
		}
		seen[norm] = true
		mt := strings.TrimSpace(art.MediaType)
		if mt == "" {
			mt = inferCrateMediaType(norm)
		}
		sum := sha256.Sum256(art.Data)
		files = append(files, crateFile{
			path:      norm,
			name:      firstNonEmptyStr(art.Name, filepath.Base(norm)),
			desc:      art.Description,
			mediaType: mt,
			data:      art.Data,
			sha256:    hex.EncodeToString(sum[:]),
		})
		return nil
	}

	if len(in.AsterML) > 0 {
		expName := firstNonEmptyStr(in.ExperimentName, "experiment.md")
		if err := addCrateFile("", ELNArtifact{
			CratePath:   filepath.Base(expName),
			Name:        filepath.Base(expName),
			Description: "Canonical scientific Markdown experiment source",
			MediaType:   "text/markdown",
			Data:        in.AsterML,
		}); err != nil {
			return nil, err
		}
	}
	for _, af := range in.ArchiveFiles {
		if err := addCrateFile("archive", af); err != nil {
			return nil, err
		}
	}
	for _, sf := range in.SealFiles {
		if err := addCrateFile("seals", sf); err != nil {
			return nil, err
		}
	}
	for _, ra := range in.RawAssets {
		if err := addCrateFile("assets", ra); err != nil {
			return nil, err
		}
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].path < files[j].path
	})

	hasPart := make([]map[string]string, 0, len(files))
	for _, f := range files {
		hasPart = append(hasPart, map[string]string{"@id": f.path})
	}

	rootDataset := map[string]any{
		"@id":           "./",
		"@type":         "Dataset",
		"name":          title,
		"description":   firstNonEmptyStr(in.Description, "Exported from AsterLab ELN"),
		"datePublished": pubDate,
		"license":       map[string]string{"@id": licenseURL},
		"hasPart":       hasPart,
	}

	graph := []map[string]any{
		{
			"@id":        "ro-crate-metadata.json",
			"@type":      "CreativeWork",
			"conformsTo": map[string]string{"@id": ROCrateProfile11},
			"about":      map[string]string{"@id": "./"},
		},
		rootDataset,
	}

	if strings.TrimSpace(in.AuthorName) != "" {
		authorID := "#author-1"
		if strings.TrimSpace(in.AuthorORCID) != "" {
			authorID = strings.TrimSpace(in.AuthorORCID)
		}
		rootDataset["author"] = map[string]string{"@id": authorID}
		graph = append(graph, map[string]any{
			"@id":   authorID,
			"@type": "Person",
			"name":  strings.TrimSpace(in.AuthorName),
		})
	}

	for _, f := range files {
		ent := map[string]any{
			"@id":            f.path,
			"@type":          "File",
			"name":           f.name,
			"encodingFormat": f.mediaType,
			"contentSize":    len(f.data),
			"sha256":         f.sha256,
		}
		if f.desc != "" {
			ent["description"] = f.desc
		}
		graph = append(graph, ent)
	}

	crateMeta := map[string]any{
		"@context": ROCrateContext11,
		"@graph":   graph,
	}
	metaBytes, err := json.MarshalIndent(crateMeta, "", "  ")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if w, err := zw.Create("ro-crate-metadata.json"); err != nil {
		return nil, err
	} else if _, err := w.Write(metaBytes); err != nil {
		return nil, err
	}
	for _, f := range files {
		w, err := zw.Create(f.path)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func inferCrateMediaType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".md":
		return "text/markdown"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv"
	case ".tsv":
		return "text/tab-separated-values"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".pzfx":
		return "application/xml"
	case ".png":
		return "image/png"
	}
	if mt := mime.TypeByExtension(ext); mt != "" {
		return mt
	}
	return "application/octet-stream"
}

func sanitizeBundleRelPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("empty path")
	}
	if strings.ContainsRune(s, '\x00') {
		return "", errors.New("null byte in path")
	}
	// Reject Windows drive letters (e.g. C:\foo or C:foo) and UNC paths.
	if len(s) >= 2 && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) && s[1] == ':' {
		return "", fmt.Errorf("drive-letter path not allowed: %q", raw)
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "\\") {
		return "", fmt.Errorf("absolute path not allowed: %q", raw)
	}
	slash := strings.ReplaceAll(s, "\\", "/")
	slash = strings.TrimPrefix(slash, "./")
	slash = strings.TrimSuffix(slash, "/")
	if slash == "" || slash == "." {
		return "", fmt.Errorf("invalid empty relative path %q", raw)
	}
	parts := strings.Split(slash, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return "", fmt.Errorf("path traversal segment %q in %q", p, raw)
		}
	}
	return strings.Join(parts, "/"), nil
}

func safeJoinUnder(rootAbs, relSlash string) (string, error) {
	joined := filepath.Join(rootAbs, filepath.FromSlash(relSlash))
	rel, err := filepath.Rel(rootAbs, joined)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes root: %s", relSlash)
	}
	return joined, nil
}

func writeFileAtomicSimple(dstPath string, data []byte) error {
	dir := filepath.Dir(dstPath)
	tmp, err := os.CreateTemp(dir, ".asterbundle-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func extractBundleFrontmatterID(src string) string {
	norm := strings.ReplaceAll(strings.TrimPrefix(src, "\xef\xbb\xbf"), "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return ""
	}
	rest := norm[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "id:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
			val = strings.Trim(val, `"'`)
			return strings.TrimSpace(val)
		}
	}
	return ""
}

// isDenylistedPrivateKeyPath strictly blocks private signing and TLS keys from entering
// or leaving `.asterbundle` / RO-Crate archives.
func isDenylistedPrivateKeyPath(rel string) bool {
	low := strings.ToLower(filepath.ToSlash(strings.TrimSpace(rel)))
	base := filepath.Base(low)
	switch {
	case base == "lan_tls.key.pem":
		return true
	case strings.HasSuffix(low, ".key.json"),
		strings.HasSuffix(low, ".key.enc.json"),
		strings.HasSuffix(low, ".key.pem"),
		strings.HasSuffix(low, ".priv.json"),
		strings.HasSuffix(low, ".key"):
		return true
	}
	return false
}

func isSafeBundleKeyID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

type bundleSealMatch struct {
	sealRel string
	keyID   string
}

func findMatchingSealFiles(rootAbs, normExpRel string) []bundleSealMatch {
	sealsDir := filepath.Join(rootAbs, ".asterlab", "seals")
	entries, err := os.ReadDir(sealsDir)
	if err != nil {
		return nil
	}
	var out []bundleSealMatch
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".seal.json") {
			continue
		}
		sealRel := ".asterlab/seals/" + de.Name()
		abs, err := safeJoinUnder(rootAbs, sealRel)
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		var rec struct {
			Payload struct {
				ExperimentRelPath string `json:"experimentRelPath"`
				KeyID             string `json:"keyId"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(raw, &rec); err != nil {
			continue
		}
		rel, err := sanitizeBundleRelPath(rec.Payload.ExperimentRelPath)
		if err != nil || rel != normExpRel {
			continue
		}
		out = append(out, bundleSealMatch{
			sealRel: sealRel,
			keyID:   strings.TrimSpace(rec.Payload.KeyID),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].sealRel < out[j].sealRel })
	return out
}

type bundleVaultDataConfig struct {
	DefaultDataDir  string
	ProjectDataDirs map[string]string
}

func loadBundleVaultDataConfig(rootAbs string) bundleVaultDataConfig {
	cfgPath := filepath.Join(rootAbs, ".asterlab", "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return bundleVaultDataConfig{}
	}
	var parsed struct {
		DataDirName     string            `json:"dataDirName"`
		ProjectDataDirs map[string]string `json:"projectDataDirs"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return bundleVaultDataConfig{}
	}
	return bundleVaultDataConfig{
		DefaultDataDir:  strings.TrimSpace(parsed.DataDirName),
		ProjectDataDirs: parsed.ProjectDataDirs,
	}
}

func (c bundleVaultDataConfig) dataDirForProject(projDir string) string {
	normProj := strings.Trim(filepath.ToSlash(strings.TrimSpace(projDir)), "/")
	if normProj != "" && len(c.ProjectDataDirs) > 0 {
		if d, ok := c.ProjectDataDirs[normProj]; ok && strings.TrimSpace(d) != "" {
			return strings.TrimSpace(d)
		}
		parts := strings.Split(normProj, "/")
		for i := len(parts); i >= 1; i-- {
			pref := strings.Join(parts[:i], "/")
			if d, ok := c.ProjectDataDirs[pref]; ok && strings.TrimSpace(d) != "" {
				return strings.TrimSpace(d)
			}
		}
	}
	if c.DefaultDataDir != "" {
		return c.DefaultDataDir
	}
	return "data"
}

func (c bundleVaultDataConfig) isKnownAssetOrDataPath(rel string) bool {
	norm := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "./")
	norm = strings.TrimPrefix(norm, "/")
	if norm == "" {
		return false
	}
	low := strings.ToLower(norm)
	if strings.HasPrefix(low, "assets/") || strings.HasPrefix(low, "data/") {
		return true
	}
	if c.DefaultDataDir != "" {
		defLow := strings.ToLower(c.DefaultDataDir)
		for _, seg := range strings.Split(low, "/") {
			if seg == defLow {
				return true
			}
		}
	}
	for proj, custom := range c.ProjectDataDirs {
		cLow := strings.ToLower(strings.TrimSpace(custom))
		if cLow == "" {
			continue
		}
		pLow := strings.ToLower(strings.Trim(filepath.ToSlash(strings.TrimSpace(proj)), "/"))
		if pLow != "" && strings.HasPrefix(low, pLow+"/"+cLow+"/") {
			return true
		}
		if strings.Contains(low, "/"+cLow+"/") || strings.HasPrefix(low, cLow+"/") {
			return true
		}
	}
	return false
}

func stripBundleURLFragmentAndQuery(s string) string {
	if idx := strings.IndexAny(s, "#?"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func isBundleExternalRef(ref string) bool {
	low := strings.ToLower(strings.TrimSpace(ref))
	return low == "" ||
		strings.HasPrefix(low, "http://") ||
		strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(low, "data:") ||
		strings.HasPrefix(low, "mailto:") ||
		strings.HasPrefix(low, "#")
}

func resolveBundleCandidateAssetRel(rootAbs, expRel, rawTarget string, cfg bundleVaultDataConfig) string {
	clean := stripBundleURLFragmentAndQuery(rawTarget)
	clean = strings.TrimSpace(strings.Trim(clean, "<>\"'"))
	if isBundleExternalRef(clean) {
		return ""
	}
	clean = filepath.ToSlash(clean)
	if strings.HasPrefix(clean, "/") {
		norm, err := sanitizeBundleRelPath(clean[1:])
		if err != nil {
			return ""
		}
		return norm
	}
	expDir := filepath.ToSlash(filepath.Dir(expRel))
	if expDir == "." || expDir == "/" {
		expDir = ""
	}
	if strings.HasPrefix(clean, "./") || strings.HasPrefix(clean, "../") {
		if expDir != "" {
			joined := filepath.ToSlash(filepath.Clean(filepath.Join(expDir, clean)))
			if !strings.HasPrefix(joined, "../") && joined != ".." {
				if norm, err := sanitizeBundleRelPath(joined); err == nil {
					if abs, jErr := safeJoinUnder(rootAbs, norm); jErr == nil {
						if _, sErr := os.Stat(abs); sErr == nil {
							return norm
						}
					}
					if rootNorm, rErr := sanitizeBundleRelPath(strings.TrimPrefix(clean, "./")); rErr == nil && rootNorm != norm {
						if abs, jErr := safeJoinUnder(rootAbs, rootNorm); jErr == nil {
							if _, sErr := os.Stat(abs); sErr == nil {
								return rootNorm
							}
						}
					}
					if cfg.isKnownAssetOrDataPath(norm) {
						return norm
					}
				}
			}
		}
		norm, err := sanitizeBundleRelPath(strings.TrimPrefix(clean, "./"))
		if err != nil {
			return ""
		}
		return norm
	}
	normRoot, err := sanitizeBundleRelPath(clean)
	if err != nil {
		return ""
	}
	if abs, jErr := safeJoinUnder(rootAbs, normRoot); jErr == nil {
		if _, sErr := os.Stat(abs); sErr == nil {
			return normRoot
		}
	}
	if expDir != "" {
		docRel := filepath.ToSlash(filepath.Clean(filepath.Join(expDir, clean)))
		if !strings.HasPrefix(docRel, "../") && docRel != ".." {
			if normDoc, nErr := sanitizeBundleRelPath(docRel); nErr == nil {
				if abs, jErr := safeJoinUnder(rootAbs, normDoc); jErr == nil {
					if _, sErr := os.Stat(abs); sErr == nil {
						return normDoc
					}
				}
				if cfg.isKnownAssetOrDataPath(normDoc) && !cfg.isKnownAssetOrDataPath(normRoot) {
					return normDoc
				}
			}
		}
	}
	return normRoot
}

func extractBundleMarkdownLinkTargets(text string) []string {
	var out []string
	n := len(text)
	for i := 0; i < n-2; i++ {
		if text[i] != ']' || text[i+1] != '(' {
			continue
		}
		j := i + 2
		for j < n && (text[j] == ' ' || text[j] == '\t') {
			j++
		}
		if j >= n {
			break
		}
		if text[j] == '<' {
			end := strings.IndexByte(text[j+1:], '>')
			if end >= 0 {
				target := strings.TrimSpace(text[j+1 : j+1+end])
				if target != "" {
					out = append(out, target)
				}
				i = j + 1 + end
				continue
			}
		}
		depth := 1
		start := j
		for j < n && depth > 0 {
			ch := text[j]
			if ch == '\n' || ch == '\r' {
				depth = -1
				break
			}
			if ch == '(' {
				depth++
			} else if ch == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
			j++
		}
		if depth == 0 && j > start {
			raw := strings.TrimSpace(text[start:j])
			if qIdx := strings.Index(raw, ` "`); qIdx > 0 {
				raw = strings.TrimSpace(raw[:qIdx])
			} else if qIdx := strings.Index(raw, ` '`); qIdx > 0 {
				raw = strings.TrimSpace(raw[:qIdx])
			}
			if raw != "" {
				out = append(out, raw)
			}
			i = j
		}
	}
	return out
}

func trimBundleTrailingAssetPunct(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		last := s[len(s)-1]
		switch last {
		case '.', ',', ';', ':', '!', '?', '\'', '"':
			s = strings.TrimSpace(s[:len(s)-1])
		case ')':
			if strings.Count(s, ")") > strings.Count(s, "(") {
				s = strings.TrimSpace(s[:len(s)-1])
			} else {
				return s
			}
		default:
			return s
		}
	}
	return s
}

func collectBundleAssetRefs(rootAbs, expRel, text string, cfg bundleVaultDataConfig) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		n, err := sanitizeBundleRelPath(p)
		if err != nil || n == "" || seen[n] {
			return
		}
		if isDenylistedPrivateKeyPath(n) {
			return
		}
		seen[n] = true
		out = append(out, n)
	}

	fileExists := func(rel string) bool {
		abs, err := safeJoinUnder(rootAbs, rel)
		if err != nil {
			return false
		}
		st, sErr := os.Stat(abs)
		return sErr == nil && !st.IsDir()
	}

	// 1. Markdown links/images (Unicode, spaces, balanced parens, <...>).
	for _, raw := range extractBundleMarkdownLinkTargets(text) {
		resolved := resolveBundleCandidateAssetRel(rootAbs, expRel, raw, cfg)
		if resolved == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(resolved))
		if cfg.isKnownAssetOrDataPath(resolved) || (ext != "" && ext != ".md" && fileExists(resolved)) {
			add(resolved)
		}
	}

	// 2. Obsidian wikilinks (`![[...]]` embeds and `[[...]]` pointing to asset/data dirs).
	for _, m := range reBundleWikiLinkRef.FindAllStringSubmatch(text, -1) {
		if len(m) < 3 {
			continue
		}
		isEmbed := strings.HasPrefix(m[1], "!")
		target := m[2]
		if pipeIdx := strings.IndexByte(target, '|'); pipeIdx >= 0 {
			target = target[:pipeIdx]
		}
		target = stripBundleURLFragmentAndQuery(target)
		if isBundleExternalRef(target) {
			continue
		}
		resolved := resolveBundleCandidateAssetRel(rootAbs, expRel, target, cfg)
		if resolved == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(resolved))
		if !strings.Contains(target, "/") && !fileExists(resolved) {
			cands := []string{"assets/" + target, "data/" + target}
			expDir := filepath.ToSlash(filepath.Dir(expRel))
			if expDir != "" && expDir != "." {
				projData := cfg.dataDirForProject(expDir)
				cands = append(cands, filepath.ToSlash(filepath.Join(expDir, projData, target)))
				cands = append(cands, filepath.ToSlash(filepath.Join(expDir, target)))
			}
			for _, cand := range cands {
				if norm, err := sanitizeBundleRelPath(cand); err == nil && fileExists(norm) {
					resolved = norm
					break
				}
			}
		}
		if cfg.isKnownAssetOrDataPath(resolved) || (isEmbed && ext != "" && ext != ".md") {
			add(resolved)
		}
	}

	// 3. Direct bare references (assets/, data/, and configured custom project data dirs).
	linePrefixes := []string{"assets/", "data/"}
	seenPrefix := map[string]bool{"assets/": true, "data/": true}
	if cfg.DefaultDataDir != "" && !seenPrefix[cfg.DefaultDataDir+"/"] {
		linePrefixes = append(linePrefixes, cfg.DefaultDataDir+"/")
		seenPrefix[cfg.DefaultDataDir+"/"] = true
	}
	for proj, custom := range cfg.ProjectDataDirs {
		c := strings.TrimSpace(custom)
		if c == "" {
			continue
		}
		full := strings.Trim(filepath.ToSlash(strings.TrimSpace(proj)), "/") + "/" + c
		if full != "/" && !seenPrefix[full+"/"] {
			linePrefixes = append(linePrefixes, full+"/")
			seenPrefix[full+"/"] = true
		}
		if !seenPrefix[c+"/"] {
			linePrefixes = append(linePrefixes, c+"/")
			seenPrefix[c+"/"] = true
		}
	}

	for _, line := range strings.Split(text, "\n") {
		cleaned := reBundleWikiLinkRef.ReplaceAllString(line, " ")
		for _, pref := range linePrefixes {
			searchFrom := 0
			for searchFrom < len(cleaned) {
				idx := strings.Index(cleaned[searchFrom:], pref)
				if idx < 0 {
					break
				}
				absIdx := searchFrom + idx
				searchFrom = absIdx + len(pref)
				if absIdx > 0 {
					prev := cleaned[absIdx-1]
					if prev != ' ' && prev != '\t' && prev != '/' && prev != ':' && prev != '"' && prev != '\'' && prev != '(' && prev != '<' && prev != '=' && prev != '`' {
						continue
					}
				}
				tokStart := absIdx
				if absIdx > 0 && cleaned[absIdx-1] == '/' {
					scan := absIdx - 2
					for scan >= 0 {
						ch := cleaned[scan]
						if ch == ' ' || ch == '\t' || ch == ':' || ch == '"' || ch == '\'' || ch == '(' || ch == '<' || ch == '=' || ch == '`' || ch == '[' {
							break
						}
						scan--
					}
					candPrefix := strings.TrimPrefix(cleaned[scan+1:absIdx], "./")
					if candPrefix != "" && candPrefix != "./" {
						tokStart = scan + 1
					}
				}
				rest := cleaned[tokStart:]
				end := len(rest)
				for k, ch := range rest {
					if ch == '"' || ch == '\'' || ch == '`' || ch == '<' || ch == '>' || ch == ']' || ch == '\r' || ch == '\n' {
						end = k
						break
					}
				}
				cand := trimBundleTrailingAssetPunct(strings.TrimPrefix(rest[:end], "./"))
				if cand == "" {
					continue
				}
				if norm, err := sanitizeBundleRelPath(cand); err == nil && fileExists(norm) {
					add(norm)
					continue
				}
				expDir := filepath.ToSlash(filepath.Dir(expRel))
				if expDir != "" && expDir != "." {
					docCand := filepath.ToSlash(filepath.Clean(filepath.Join(expDir, cand)))
					if !strings.HasPrefix(docCand, "../") && docCand != ".." {
						if normDoc, err := sanitizeBundleRelPath(docCand); err == nil && fileExists(normDoc) {
							add(normDoc)
							continue
						}
					}
				}
				if sp := strings.IndexAny(cand, " \t"); sp > 0 {
					firstTok := trimBundleTrailingAssetPunct(cand[:sp])
					if firstTok != "" {
						add(firstTok)
						continue
					}
				}
				add(cand)
			}
		}
	}

	// 4. Regex scan fallback for any remaining assets/data tokens.
	for _, m := range reBundleAssetRef.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		raw := trimBundleTrailingAssetPunct(m[1])
		if raw == "" {
			continue
		}
		alreadyCovered := false
		for s := range seen {
			if s == raw || strings.HasPrefix(s, raw+" ") || strings.HasSuffix(s, "/"+raw) {
				alreadyCovered = true
				break
			}
			if sp := strings.IndexAny(raw, " \t"); sp > 0 && s == trimBundleTrailingAssetPunct(raw[:sp]) {
				alreadyCovered = true
				break
			}
		}
		if alreadyCovered {
			continue
		}
		if sp := strings.IndexAny(raw, " \t"); sp > 0 {
			if norm, err := sanitizeBundleRelPath(raw); err != nil || !fileExists(norm) {
				firstTok := trimBundleTrailingAssetPunct(raw[:sp])
				if firstTok != "" {
					if resolved := resolveBundleCandidateAssetRel(rootAbs, expRel, firstTok, cfg); resolved != "" {
						add(resolved)
					}
				}
				continue
			}
		}
		if resolved := resolveBundleCandidateAssetRel(rootAbs, expRel, raw, cfg); resolved != "" {
			add(resolved)
		}
	}

	sort.Strings(out)
	return out
}
