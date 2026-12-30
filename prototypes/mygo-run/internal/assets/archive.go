package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// ContentStoreRelDir is the canonical immutable content-addressed blob pool (XC-2026-008).
	ContentStoreRelDir = "assets/blobs"
	// DefaultDataDirName is the default project-local raw data directory name.
	DefaultDataDirName = "data"
	// ForbiddenSidecarSuffix marks legacy per-photo JSON sidecars banned by XC-2026-008.
	ForbiddenSidecarSuffix = ".asterphoto.json"
)

var (
	// ErrInvalidAssetPath is returned when a vault-relative asset path is empty, absolute, or escapes the vault root.
	ErrInvalidAssetPath = errors.New("invalid vault asset relative path")
	// ErrSidecarForbidden is returned when attempting to normalize or archive a banned .asterphoto.json sidecar.
	ErrSidecarForbidden = errors.New("sidecar .asterphoto.json is forbidden; use centralized .asterlab/gallery_meta.json")
	// ErrHashMismatch is returned when an archived blob's SHA-256 digest does not match its expected hash.
	ErrHashMismatch = errors.New("archived asset SHA-256 mismatch")
)

// IsSidecarPath reports whether path targets a forbidden legacy `.asterphoto.json` sidecar file.
func IsSidecarPath(p string) bool {
	s := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if s == "" {
		return false
	}
	base := path.Base(s)
	return strings.HasSuffix(strings.ToLower(base), ForbiddenSidecarSuffix)
}

func hasWindowsDrivePrefix(s string) bool {
	if len(s) < 2 {
		return false
	}
	c := s[0]
	isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	return isAlpha && s[1] == ':'
}

// NormalizeVaultAssetRelPath canonicalizes a vault-relative asset path (XC-2026-008).
//
// Rules:
//   - Converts Windows backslashes to forward slashes and strips leading `./`.
//   - Preserves original casing and Unicode directories (e.g. `中文课题/data/Fig 1/wb.png`).
//   - Rejects empty paths, NUL bytes, absolute/UNC paths, Windows drive prefixes,
//     any `..` traversal segment, and banned `.asterphoto.json` sidecars.
func NormalizeVaultAssetRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("%w: contains NUL byte", ErrInvalidAssetPath)
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidAssetPath)
	}
	if strings.HasPrefix(s, "\\\\") || strings.HasPrefix(s, "//") {
		return "", fmt.Errorf("%w: UNC/scheme-relative path rejected", ErrInvalidAssetPath)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if hasWindowsDrivePrefix(s) || strings.HasPrefix(s, "/") {
		return "", fmt.Errorf("%w: absolute path rejected", ErrInvalidAssetPath)
	}
	// Strip redundant leading "./" segments before splitting.
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimRight(s, "/")
	if s == "" || s == "." {
		return "", fmt.Errorf("%w: resolves to vault root", ErrInvalidAssetPath)
	}

	rawSegs := strings.Split(s, "/")
	outSegs := make([]string, 0, len(rawSegs))
	for _, seg := range rawSegs {
		switch seg {
		case "", ".":
			continue
		case "..":
			return "", fmt.Errorf("%w: path traversal segment '..' rejected", ErrInvalidAssetPath)
		default:
			outSegs = append(outSegs, seg)
		}
	}
	if len(outSegs) == 0 {
		return "", fmt.Errorf("%w: resolves to vault root", ErrInvalidAssetPath)
	}
	norm := strings.Join(outSegs, "/")
	if IsSidecarPath(norm) {
		return "", fmt.Errorf("%w: %s", ErrSidecarForbidden, norm)
	}
	return norm, nil
}

// ParseCustomDataSubpath checks whether rel sits under a custom (or default "data")
// project data directory or vault-root data directory.
// Returns (project, subFolder, ok) where subFolder preserves nested Unicode dirs (e.g. "Fig1/荧光").
func ParseCustomDataSubpath(rel, dataDirName string) (project string, subFolder string, ok bool) {
	norm, err := NormalizeVaultAssetRelPath(rel)
	if err != nil {
		return "", "", false
	}
	dd := strings.TrimSpace(strings.Trim(strings.ReplaceAll(dataDirName, "\\", "/"), "/"))
	if dd == "" {
		dd = DefaultDataDirName
	}
	segs := strings.Split(norm, "/")
	if len(segs) < 2 {
		return "", "", false
	}
	// Root-level <dataDir>/<file...>
	if strings.EqualFold(segs[0], dd) {
		if len(segs) > 2 {
			return "", strings.Join(segs[1:len(segs)-1], "/"), true
		}
		return "", "", true
	}
	// Project-scoped <project>/<dataDir>/<sub...>/<file>
	if len(segs) >= 3 && strings.EqualFold(segs[1], dd) {
		if len(segs) > 3 {
			return segs[0], strings.Join(segs[2:len(segs)-1], "/"), true
		}
		return segs[0], "", true
	}
	return "", "", false
}

// ContentAddressedBlobRelPath returns `assets/blobs/<sha[0:2]>/<sha><ext>` for a valid 64-hex SHA-256 digest.
func ContentAddressedBlobRelPath(sha256Hex, ext string) (string, error) {
	sum := strings.ToLower(strings.TrimSpace(sha256Hex))
	if len(sum) != 64 {
		return "", fmt.Errorf("%w: sha256 must be 64 hex chars", ErrInvalidAssetPath)
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return "", fmt.Errorf("%w: invalid sha256 hex: %v", ErrInvalidAssetPath, err)
	}
	cleanExt := strings.ToLower(strings.TrimSpace(ext))
	if cleanExt != "" && !strings.HasPrefix(cleanExt, ".") {
		cleanExt = "." + cleanExt
	}
	if strings.ContainsAny(cleanExt, "/\\:") || strings.Contains(cleanExt, "..") {
		return "", fmt.Errorf("%w: invalid extension %q", ErrInvalidAssetPath, ext)
	}
	return fmt.Sprintf("%s/%s/%s%s", ContentStoreRelDir, sum[:2], sum, cleanExt), nil
}

// ArchiveResult describes a streamed content-addressed asset archive operation.
type ArchiveResult struct {
	BlobRelPath  string `json:"blobRelPath"`
	BlobAbsPath  string `json:"blobAbsPath"`
	SHA256       string `json:"sha256"`
	SizeBytes    int64  `json:"sizeBytes"`
	Deduplicated bool   `json:"deduplicated"`
	OrigName     string `json:"origName"`
}

// ArchiveToContentStore streams r into vaultRoot's immutable SHA-256 content-addressed pool
// (`assets/blobs/<sha[0:2]>/<sha><ext>`). Identical bytes deduplicate automatically without
// rewriting existing blobs or polluting project directories with sidecar files.
func ArchiveToContentStore(vaultRoot, origName string, r io.Reader) (ArchiveResult, error) {
	if strings.TrimSpace(vaultRoot) == "" {
		return ArchiveResult{}, fmt.Errorf("%w: vault root is empty", ErrInvalidAssetPath)
	}
	if r == nil {
		return ArchiveResult{}, fmt.Errorf("archive reader is nil")
	}
	cleanName := filepath.Base(strings.ReplaceAll(strings.TrimSpace(origName), "\\", "/"))
	if IsSidecarPath(cleanName) {
		return ArchiveResult{}, fmt.Errorf("%w: %s", ErrSidecarForbidden, cleanName)
	}
	ext := strings.ToLower(path.Ext(cleanName))

	storeRoot := filepath.Join(vaultRoot, filepath.FromSlash(ContentStoreRelDir))
	if err := os.MkdirAll(storeRoot, 0o755); err != nil {
		return ArchiveResult{}, fmt.Errorf("create content store: %w", err)
	}
	tmp, err := os.CreateTemp(storeRoot, ".ingest-*")
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("create temp blob: %w", err)
	}
	tmpPath := tmp.Name()
	keepTmp := false
	defer func() {
		if !keepTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, h), r)
	if closeErr := tmp.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("stream blob: %w", err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	blobRel, err := ContentAddressedBlobRelPath(sum, ext)
	if err != nil {
		return ArchiveResult{}, err
	}
	blobAbs := filepath.Join(vaultRoot, filepath.FromSlash(blobRel))

	// Deduplicate if matching verified blob already exists.
	if info, statErr := os.Stat(blobAbs); statErr == nil && !info.IsDir() {
		if info.Size() == written {
			if existingHash, hErr := hashFile(blobAbs); hErr == nil && existingHash == sum {
				return ArchiveResult{
					BlobRelPath:  blobRel,
					BlobAbsPath:  blobAbs,
					SHA256:       sum,
					SizeBytes:    written,
					Deduplicated: true,
					OrigName:     cleanName,
				}, nil
			}
		}
		return ArchiveResult{}, fmt.Errorf("%w: existing blob at %s failed integrity check", ErrHashMismatch, blobRel)
	}

	if err := os.MkdirAll(filepath.Dir(blobAbs), 0o755); err != nil {
		return ArchiveResult{}, fmt.Errorf("create blob shard dir: %w", err)
	}
	if err := os.Rename(tmpPath, blobAbs); err != nil {
		return ArchiveResult{}, fmt.Errorf("commit blob: %w", err)
	}
	keepTmp = true
	return ArchiveResult{
		BlobRelPath:  blobRel,
		BlobAbsPath:  blobAbs,
		SHA256:       sum,
		SizeBytes:    written,
		Deduplicated: false,
		OrigName:     cleanName,
	}, nil
}

// VerifyArchivedBlob validates that blobRelPath under vaultRoot exists and matches expectedSHA256.
func VerifyArchivedBlob(vaultRoot, blobRelPath, expectedSHA256 string) error {
	norm, err := NormalizeVaultAssetRelPath(blobRelPath)
	if err != nil {
		return err
	}
	want := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if len(want) != 64 {
		return fmt.Errorf("%w: expected sha256 must be 64 hex chars", ErrHashMismatch)
	}
	abs := filepath.Join(vaultRoot, filepath.FromSlash(norm))
	got, err := hashFile(abs)
	if err != nil {
		return fmt.Errorf("read archived blob %s: %w", norm, err)
	}
	if got != want {
		return fmt.Errorf("%w: got %s want %s for %s", ErrHashMismatch, got, want, norm)
	}
	return nil
}
