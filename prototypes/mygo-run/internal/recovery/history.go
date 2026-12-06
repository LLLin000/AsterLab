// Package recovery provides AsterLab's local File Recovery snapshot history
// (`.asterlab/history/`), full-vault `.zip` backup and verified atomic restore
// with rollback safety, and `.asterlab/trash/` recovery helpers.
package recovery

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	HistoryDirRel           = ".asterlab/history"
	PlanSnapshotsDirRel     = ".asterlab/plan-snapshots"
	DefaultMaxCopiesPerFile = 30
	DefaultRetentionDays    = 30
	DefaultMinInterval      = 2 * time.Minute
)

// SnapshotPolicy configures SHA-256 deduplication and retention pruning for `.asterlab/history/`.
type SnapshotPolicy struct {
	MaxCopiesPerFile int
	RetentionDays    int
	MinInterval      time.Duration
}

// DefaultSnapshotPolicy returns the standard retention policy (30 copies, 30 days, 2m throttle).
func DefaultSnapshotPolicy() SnapshotPolicy {
	return SnapshotPolicy{
		MaxCopiesPerFile: DefaultMaxCopiesPerFile,
		RetentionDays:    DefaultRetentionDays,
		MinInterval:      DefaultMinInterval,
	}
}

// SnapshotEntry describes one point-in-time file recovery snapshot.
type SnapshotEntry struct {
	ID        string    `json:"id"`
	RelPath   string    `json:"relPath"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Reason    string    `json:"reason,omitempty"`
}

// SnapshotRecord describes an immutable ADR-0003 frozen plan snapshot stored under
// `.asterlab/plan-snapshots/<sha256>.asterml` (syncable across devices and never pruned).
type SnapshotRecord struct {
	SHA256    string    `json:"sha256"`
	RelPath   string    `json:"relPath"`
	AbsPath   string    `json:"absPath,omitempty"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
}

// HistoryManager manages automatic and manual File Recovery snapshots under `.asterlab/history/`.
type HistoryManager struct {
	VaultRoot string
	Policy    SnapshotPolicy
	NowFn     func() time.Time
	seq       atomic.Uint64
}

// NewHistoryManager creates a HistoryManager rooted at vaultRoot.
func NewHistoryManager(vaultRoot string, policy SnapshotPolicy) *HistoryManager {
	if policy.MaxCopiesPerFile <= 0 {
		policy.MaxCopiesPerFile = DefaultMaxCopiesPerFile
	}
	if policy.RetentionDays < 0 {
		policy.RetentionDays = DefaultRetentionDays
	}
	if policy.MinInterval < 0 {
		policy.MinInterval = DefaultMinInterval
	}
	return &HistoryManager{
		VaultRoot: filepath.Clean(vaultRoot),
		Policy:    policy,
		NowFn:     time.Now,
	}
}

// SnapshotFile reads `<vaultRoot>/<relPath>` and stores a SHA-256 deduplicated
// recovery snapshot under `.asterlab/history/`.
// Returns (entry, created, err) where created is false when skipped due to dedup or throttle.
func (h *HistoryManager) SnapshotFile(relPath, reason string, force bool) (SnapshotEntry, bool, error) {
	normRel, absPath, err := h.resolveVaultFile(relPath)
	if err != nil {
		return SnapshotEntry{}, false, err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return SnapshotEntry{}, false, err
	}
	return h.SnapshotBytes(normRel, data, reason, force)
}

// SnapshotBytes saves data as a SHA-256 deduplicated snapshot for relPath.
// Content blobs are stored once per SHA-256 inside the file's history bucket so
// repeated or reverted states share storage cleanly.
func (h *HistoryManager) SnapshotBytes(relPath string, data []byte, reason string, force bool) (SnapshotEntry, bool, error) {
	normRel, _, err := h.resolveVaultFile(relPath)
	if err != nil {
		return SnapshotEntry{}, false, err
	}
	now := h.nowUTC()
	sumBytes := sha256.Sum256(data)
	sum := hex.EncodeToString(sumBytes[:])

	existing, err := h.ListSnapshots(normRel)
	if err != nil {
		return SnapshotEntry{}, false, err
	}
	if len(existing) > 0 {
		latest := existing[0]
		if latest.SHA256 == sum {
			return latest, false, nil
		}
		if !force && h.Policy.MinInterval > 0 && now.Sub(latest.CreatedAt) < h.Policy.MinInterval {
			return latest, false, nil
		}
	}

	dir := h.snapshotBucketDir(normRel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return SnapshotEntry{}, false, err
	}

	blobPath := filepath.Join(dir, sum+".blob")
	if _, statErr := os.Stat(blobPath); errors.Is(statErr, os.ErrNotExist) {
		if err := asterdoc.WriteFileAtomic(blobPath, data); err != nil {
			return SnapshotEntry{}, false, err
		}
	}

	n := h.seq.Add(1)
	id := fmt.Sprintf("%s-%04d_%s", now.Format("20060102-150405.000"), n%10000, sum[:8])
	entry := SnapshotEntry{
		ID:        id,
		RelPath:   normRel,
		CreatedAt: now,
		Size:      int64(len(data)),
		SHA256:    sum,
		Reason:    strings.TrimSpace(reason),
	}
	metaBytes, err := json.Marshal(entry)
	if err != nil {
		return SnapshotEntry{}, false, err
	}
	if err := asterdoc.WriteFileAtomic(filepath.Join(dir, id+".json"), metaBytes); err != nil {
		return SnapshotEntry{}, false, err
	}

	if _, err := h.Prune(normRel); err != nil {
		return entry, true, err
	}
	return entry, true, nil
}

// ListSnapshots returns all recorded recovery snapshots for relPath, newest first.
func (h *HistoryManager) ListSnapshots(relPath string) ([]SnapshotEntry, error) {
	normRel, _, err := h.resolveVaultFile(relPath)
	if err != nil {
		return nil, err
	}
	dir := h.snapshotBucketDir(normRel)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []SnapshotEntry
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(dir, de.Name()))
		if rErr != nil {
			continue
		}
		var m SnapshotEntry
		if json.Unmarshal(raw, &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// ReadSnapshot loads and verifies the SHA-256 integrity of snapshotID for relPath.
func (h *HistoryManager) ReadSnapshot(relPath, snapshotID string) ([]byte, error) {
	normRel, _, err := h.resolveVaultFile(relPath)
	if err != nil {
		return nil, err
	}
	safeID := filepath.Base(strings.TrimSpace(snapshotID))
	if safeID == "" || safeID == "." || safeID == ".." {
		return nil, errors.New("recovery: invalid snapshot id")
	}
	dir := h.snapshotBucketDir(normRel)
	metaBytes, err := os.ReadFile(filepath.Join(dir, safeID+".json"))
	if err != nil {
		return nil, err
	}
	var meta SnapshotEntry
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, err
	}
	blobBytes, err := os.ReadFile(filepath.Join(dir, meta.SHA256+".blob"))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(blobBytes)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, meta.SHA256) {
		return nil, fmt.Errorf("recovery: snapshot %s integrity check failed: got %s want %s", safeID, got, meta.SHA256)
	}
	return blobBytes, nil
}

// RestoreSnapshot verifies snapshotID, captures a safety `pre-restore` snapshot
// of the current file on disk if present, and atomically restores the snapshot.
func (h *HistoryManager) RestoreSnapshot(relPath, snapshotID string) error {
	normRel, absPath, err := h.resolveVaultFile(relPath)
	if err != nil {
		return err
	}
	data, err := h.ReadSnapshot(normRel, snapshotID)
	if err != nil {
		return err
	}
	if curData, rErr := os.ReadFile(absPath); rErr == nil {
		_, _, _ = h.SnapshotBytes(normRel, curData, "pre-restore", true)
	}
	return asterdoc.WriteFileAtomic(absPath, data)
}

// SavePinnedPlanSnapshot writes an immutable ADR-0003 frozen plan snapshot to
// `.asterlab/plan-snapshots/<sha256>.asterml` so it syncs across devices and is
// never pruned as ephemeral local history.
func (h *HistoryManager) SavePinnedPlanSnapshot(source []byte) (SnapshotRecord, error) {
	if h == nil || strings.TrimSpace(h.VaultRoot) == "" {
		return SnapshotRecord{}, errors.New("recovery: VaultRoot is required")
	}
	if len(source) == 0 {
		return SnapshotRecord{}, errors.New("recovery: empty plan snapshot source")
	}
	sumBytes := sha256.Sum256(source)
	sum := hex.EncodeToString(sumBytes[:])
	relPath := PlanSnapshotsDirRel + "/" + sum + ".asterml"
	absPath := filepath.Join(h.VaultRoot, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return SnapshotRecord{}, err
	}
	needWrite := true
	if existing, err := os.ReadFile(absPath); err == nil {
		if sha256.Sum256(existing) == sumBytes && bytes.Equal(existing, source) {
			needWrite = false
		}
	}
	if needWrite {
		if err := asterdoc.WriteFileAtomic(absPath, source); err != nil {
			return SnapshotRecord{}, err
		}
	}
	return SnapshotRecord{
		SHA256:    sum,
		RelPath:   relPath,
		AbsPath:   absPath,
		Size:      int64(len(source)),
		CreatedAt: h.nowUTC(),
	}, nil
}

// LoadPinnedPlanSnapshot loads and verifies an immutable ADR-0003 frozen plan snapshot
// by SHA-256 hex from `.asterlab/plan-snapshots/<sha256>.asterml`, falling back to
// legacy `.asterlab/history/*/<sha256>.blob` buckets for 100% backward compatibility.
func (h *HistoryManager) LoadPinnedPlanSnapshot(sha256Hex string) ([]byte, bool) {
	if h == nil || strings.TrimSpace(h.VaultRoot) == "" {
		return nil, false
	}
	cleanHash, ok := normalizeSHA256Hex(sha256Hex)
	if !ok {
		return nil, false
	}
	pinnedPath := filepath.Join(h.VaultRoot, filepath.FromSlash(PlanSnapshotsDirRel), cleanHash+".asterml")
	if data, ok := readVerifiedSHA256File(pinnedPath, cleanHash); ok {
		return data, true
	}
	// Fallback read from ephemeral local `.asterlab/history/` buckets for existing vaults.
	historyRoot := filepath.Join(h.VaultRoot, filepath.FromSlash(HistoryDirRel))
	entries, err := os.ReadDir(historyRoot)
	if err != nil {
		return nil, false
	}
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		cand := filepath.Join(historyRoot, de.Name(), cleanHash+".blob")
		if data, ok := readVerifiedSHA256File(cand, cleanHash); ok {
			return data, true
		}
	}
	return nil, false
}

// ReadSnapshotBySHA256 reads and verifies a content-addressed `.blob` snapshot directly by SHA-256 hex,
// falling back to portable `.asterlab/plan-snapshots/<sha256>.asterml` when absent from local history.
func (h *HistoryManager) ReadSnapshotBySHA256(relPath, sha256Hex string) ([]byte, error) {
	normRel, _, err := h.resolveVaultFile(relPath)
	if err != nil {
		return nil, err
	}
	cleanHash, ok := normalizeSHA256Hex(sha256Hex)
	if !ok {
		return nil, fmt.Errorf("recovery: invalid snapshot hash %q", sha256Hex)
	}
	dir := h.snapshotBucketDir(normRel)
	blobBytes, err := os.ReadFile(filepath.Join(dir, cleanHash+".blob"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if data, ok := h.LoadPinnedPlanSnapshot(cleanHash); ok {
				return data, nil
			}
		}
		return nil, err
	}
	sum := sha256.Sum256(blobBytes)
	got := hex.EncodeToString(sum[:])
	if !strings.EqualFold(got, cleanHash) {
		return nil, fmt.Errorf("recovery: snapshot blob %s integrity check failed: got %s want %s", cleanHash, got, cleanHash)
	}
	return blobBytes, nil
}

func normalizeSHA256Hex(raw string) (string, bool) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if len(clean) != 64 {
		return "", false
	}
	if _, err := hex.DecodeString(clean); err != nil {
		return "", false
	}
	return clean, true
}

func readVerifiedSHA256File(absPath, cleanHash string) ([]byte, bool) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, false
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), cleanHash) {
		return nil, false
	}
	return data, true
}

func (h *HistoryManager) pinnedPlanSnapshotHash(absPath string) string {
	if strings.TrimSpace(absPath) == "" {
		return ""
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return ""
	}
	fm, _, ok := asterdoc.ScanFrontmatter(string(raw))
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(fm.PlanSnapshot))
}

// Prune enforces RetentionDays and MaxCopiesPerFile on relPath's history and
// removes unreferenced content blobs while preserving any pinned `plan_snapshot`.
// Returns the number of pruned snapshots.
func (h *HistoryManager) Prune(relPath string) (int, error) {
	normRel, absPath, err := h.resolveVaultFile(relPath)
	if err != nil {
		return 0, err
	}
	snaps, err := h.ListSnapshots(normRel)
	if err != nil || len(snaps) == 0 {
		return 0, err
	}
	dir := h.snapshotBucketDir(normRel)
	cutoff := time.Time{}
	if h.Policy.RetentionDays > 0 {
		cutoff = h.nowUTC().AddDate(0, 0, -h.Policy.RetentionDays)
	}
	pinnedHash := h.pinnedPlanSnapshotHash(absPath)

	pruned := 0
	keptHashes := map[string]bool{}
	unpinnedSeen := 0
	for _, s := range snaps {
		if pinnedHash != "" && strings.EqualFold(s.SHA256, pinnedHash) {
			keptHashes[strings.ToLower(s.SHA256)] = true
			continue
		}
		tooOld := !cutoff.IsZero() && s.CreatedAt.Before(cutoff)
		tooMany := h.Policy.MaxCopiesPerFile > 0 && unpinnedSeen >= h.Policy.MaxCopiesPerFile
		if tooOld || tooMany {
			_ = os.Remove(filepath.Join(dir, s.ID+".json"))
			pruned++
			continue
		}
		unpinnedSeen++
		keptHashes[strings.ToLower(s.SHA256)] = true
	}

	if pruned > 0 {
		entries, rErr := os.ReadDir(dir)
		if rErr == nil {
			for _, de := range entries {
				if !de.IsDir() && strings.HasSuffix(de.Name(), ".blob") {
					hash := strings.ToLower(strings.TrimSuffix(de.Name(), ".blob"))
					if !keptHashes[hash] {
						_ = os.Remove(filepath.Join(dir, de.Name()))
					}
				}
			}
		}
	}
	return pruned, nil
}

func (h *HistoryManager) snapshotBucketDir(normRel string) string {
	sum := sha256.Sum256([]byte(normRel))
	return filepath.Join(h.VaultRoot, filepath.FromSlash(HistoryDirRel), hex.EncodeToString(sum[:8]))
}

func (h *HistoryManager) resolveVaultFile(relPath string) (string, string, error) {
	if strings.TrimSpace(h.VaultRoot) == "" {
		return "", "", errors.New("recovery: VaultRoot is required")
	}
	norm := filepath.ToSlash(filepath.Clean(strings.TrimSpace(relPath)))
	norm = strings.TrimPrefix(norm, "./")
	if norm == "" || norm == "." || strings.HasPrefix(norm, "..") || filepath.IsAbs(relPath) {
		return "", "", fmt.Errorf("recovery: invalid relative path %q", relPath)
	}
	abs := filepath.Join(h.VaultRoot, filepath.FromSlash(norm))
	relCheck, err := filepath.Rel(h.VaultRoot, abs)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("recovery: path %q escapes vault root", relPath)
	}
	return norm, abs, nil
}

func (h *HistoryManager) nowUTC() time.Time {
	if h.NowFn != nil {
		return h.NowFn().UTC()
	}
	return time.Now().UTC()
}
