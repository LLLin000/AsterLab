package syncengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	digestCacheRelPath          = ".asterlab/cache/sha256-stat.json"
	digestCacheSchemaVersion    = 1
	digestCacheDefaultGrace     = 2 * time.Second
	digestCacheLargeFileBytes   = 1 << 20 // 1 MiB
	digestCacheLargeFileGrace   = 100 * time.Millisecond
	digestCacheDebounceInterval = 2 * time.Second
)

// digestCacheEntry stores the stat signature and verified SHA-256 digest for a file.
type digestCacheEntry struct {
	Size      int64  `json:"size"`
	ModTimeNS int64  `json:"modTimeNs"`
	SHA256    string `json:"sha256"`
}

type digestCacheFile struct {
	Version int                         `json:"version"`
	Entries map[string]digestCacheEntry `json:"entries"`
}

// DigestCache is a thread-safe stat-validated SHA-256 cache persisted under
// `.asterlab/cache/sha256-stat.json` (which is ignored by IsSyncIgnored).
//
// Security invariant: to avoid racy sub-second filesystem mtime granularity
// collisions when a file is rewritten in place with the same byte size, cached
// digests are only trusted after a grace period since the file's mtime:
//   - >= 2s for all files (matches git's racy-file window)
//   - >= 100ms for large files (>= 1 MiB)
// Files modified more recently are always re-hashed from disk.
type DigestCache struct {
	mu               sync.RWMutex
	vaultRoot        string
	entries          map[string]digestCacheEntry
	dirty            bool
	lastSaveAt       time.Time
	debounceInterval time.Duration
}

// NewDigestCache creates an empty DigestCache associated with vaultRoot.
func NewDigestCache(vaultRoot string) *DigestCache {
	return &DigestCache{
		vaultRoot:        filepath.Clean(vaultRoot),
		entries:          make(map[string]digestCacheEntry),
		debounceInterval: digestCacheDebounceInterval,
	}
}

// Load reads persisted cache entries from `<vaultRoot>/.asterlab/cache/sha256-stat.json`.
// Missing or corrupt cache files are treated safely as an empty cache.
func (c *DigestCache) Load(vaultRoot string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if vaultRoot != "" {
		c.vaultRoot = filepath.Clean(vaultRoot)
	}
	if c.entries == nil {
		c.entries = make(map[string]digestCacheEntry)
	}
	if c.vaultRoot == "" {
		return nil
	}
	cachePath := filepath.Join(c.vaultRoot, filepath.FromSlash(digestCacheRelPath))
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var payload digestCacheFile
	if err := json.Unmarshal(raw, &payload); err != nil {
		// Corrupt cache is harmless; rebuild lazily from disk.
		return nil
	}
	if payload.Version != digestCacheSchemaVersion || len(payload.Entries) == 0 {
		return nil
	}
	for k, v := range payload.Entries {
		if k != "" && v.SHA256 != "" && v.Size >= 0 {
			c.entries[k] = v
		}
	}
	c.dirty = false
	return nil
}

// HashFile returns the SHA-256 hex digest and size of absPath. When info matches
// a cached entry past the racy-mtime grace window, no file bytes are read from disk.
func (c *DigestCache) HashFile(absPath, relPath string, info os.FileInfo) (string, int64, error) {
	if info == nil {
		var err error
		info, err = os.Stat(absPath)
		if err != nil {
			return "", 0, err
		}
	}
	sz := info.Size()
	modTime := info.ModTime()
	modNS := modTime.UnixNano()

	c.mu.RLock()
	entry, ok := c.entries[relPath]
	c.mu.RUnlock()

	if ok && entry.Size == sz && entry.ModTimeNS == modNS && entry.SHA256 != "" {
		age := time.Since(modTime)
		if age >= digestCacheDefaultGrace || (sz >= digestCacheLargeFileBytes && age >= digestCacheLargeFileGrace) {
			return entry.SHA256, sz, nil
		}
	}

	sum, hashedSize, err := SHA256File(absPath)
	if err != nil {
		return "", 0, err
	}

	next := digestCacheEntry{
		Size:      hashedSize,
		ModTimeNS: modNS,
		SHA256:    sum,
	}
	c.mu.Lock()
	if cur, exists := c.entries[relPath]; !exists || cur != next {
		c.entries[relPath] = next
		c.dirty = true
	}
	c.mu.Unlock()

	return sum, hashedSize, nil
}

// Invalidate drops any cached digest for relPath so the next HashFile re-reads it.
func (c *DigestCache) Invalidate(relPath string) {
	c.mu.Lock()
	if _, ok := c.entries[relPath]; ok {
		delete(c.entries, relPath)
		c.dirty = true
	}
	c.mu.Unlock()
}

// Prune removes cached entries whose normalized relPath is not present in alive.
func (c *DigestCache) Prune(alive map[string]struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if _, ok := alive[k]; !ok {
			delete(c.entries, k)
			c.dirty = true
		}
	}
}

// Save atomically persists the cache to `<vaultRoot>/.asterlab/cache/sha256-stat.json`
// if dirty. Safe to call on shutdown.
func (c *DigestCache) Save() error {
	c.mu.Lock()
	if !c.dirty || c.vaultRoot == "" {
		c.mu.Unlock()
		return nil
	}
	snapshot := make(map[string]digestCacheEntry, len(c.entries))
	for k, v := range c.entries {
		snapshot[k] = v
	}
	vaultRoot := c.vaultRoot
	c.dirty = false
	c.lastSaveAt = time.Now()
	c.mu.Unlock()

	data, err := json.Marshal(digestCacheFile{
		Version: digestCacheSchemaVersion,
		Entries: snapshot,
	})
	if err != nil {
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
		return err
	}
	cachePath := filepath.Join(vaultRoot, filepath.FromSlash(digestCacheRelPath))
	if err := asterdoc.WriteFileAtomic(cachePath, data); err != nil {
		c.mu.Lock()
		c.dirty = true
		c.mu.Unlock()
		return err
	}
	return nil
}

// SaveDebounced persists the cache only if dirty and at least debounceInterval
// has elapsed since the previous save. Non-blocking, no background goroutines.
func (c *DigestCache) SaveDebounced() {
	c.mu.RLock()
	shouldSave := c.dirty && c.vaultRoot != "" && time.Since(c.lastSaveAt) >= c.debounceInterval
	c.mu.RUnlock()
	if !shouldSave {
		return
	}
	_ = c.Save()
}

// Len returns the number of cached entries (useful for tests/diagnostics).
func (c *DigestCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
