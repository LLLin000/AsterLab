package syncengine

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type benchNoopRemoteStore struct{}

func (benchNoopRemoteStore) Get(context.Context, string) ([]byte, error) { return nil, ErrNotFound }
func (benchNoopRemoteStore) GetWithETag(context.Context, string) ([]byte, string, error) {
	return nil, "", ErrNotFound
}
func (benchNoopRemoteStore) GetVerified(context.Context, string, string) ([]byte, error) {
	return nil, ErrNotFound
}
func (benchNoopRemoteStore) Put(context.Context, string, []byte, string) error { return nil }
func (benchNoopRemoteStore) PutIfMatch(context.Context, string, []byte, string, string) (string, error) {
	return "", nil
}
func (benchNoopRemoteStore) Delete(context.Context, string) error        { return nil }
func (benchNoopRemoteStore) TestConnection(context.Context) error        { return nil }
func (benchNoopRemoteStore) RequestCount() int64                         { return 0 }

func setup50MBBenchmarkVault(b *testing.B) string {
	b.Helper()
	root := b.TempDir()
	expDir := filepath.Join(root, "experiments")
	assetDir := filepath.Join(root, "assets")
	if err := os.MkdirAll(expDir, 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		b.Fatal(err)
	}

	past := time.Now().Add(-10 * time.Second)

	// 50 realistic .asterml experiment files.
	for i := 0; i < 50; i++ {
		p := filepath.Join(expDir, fmt.Sprintf("exp-%03d.asterml", i))
		content := fmt.Sprintf(`{"id":"exp-%03d","title":"Benchmark Experiment %03d","status":"active","notes":"50MB warm poll benchmark payload"}`, i, i)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.Chtimes(p, past, past); err != nil {
			b.Fatal(err)
		}
	}

	// 50 MiB of binary image assets (10 × 5 MiB files).
	const imgSize = 5 << 20
	imgBuf := make([]byte, imgSize)
	if _, err := rand.Read(imgBuf); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		// Make each image distinct without slow rand.Read × 10.
		imgBuf[0] = byte(i)
		imgBuf[len(imgBuf)-1] = byte(i ^ 0xA5)
		p := filepath.Join(assetDir, fmt.Sprintf("microscope-%02d.tif", i))
		if err := os.WriteFile(p, imgBuf, 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.Chtimes(p, past, past); err != nil {
			b.Fatal(err)
		}
	}

	return root
}

func uncachedWalkAndHash(root string) (int, error) {
	count := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == root {
			return nil
		}
		relSlash := filepath.ToSlash(mustRel(root, p))
		if d.IsDir() {
			if IsSyncIgnored(relSlash + "/") {
				return filepath.SkipDir
			}
			return nil
		}
		if IsSyncIgnored(relSlash) || IsConflictCopyPath(relSlash) {
			return nil
		}
		if _, err := NormalizeVaultPath(relSlash); err != nil {
			return err
		}
		if _, _, err := SHA256File(p); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}

func BenchmarkLANManifestWarmPoll_50MBVault(b *testing.B) {
	root := setup50MBBenchmarkVault(b)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		b.Fatal(err)
	}
	srv, err := NewLANHostServer(LANHostOptions{
		VaultRoot:     root,
		VaultName:     "bench-vault",
		DeviceID:      "bench-host",
		SignerPrivKey: priv,
		SignerKeyID:   "bench-key",
	})
	if err != nil {
		b.Fatal(err)
	}

	b.Run("UncachedFullSHA256", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			n, err := uncachedWalkAndHash(root)
			if err != nil {
				b.Fatal(err)
			}
			if n != 60 {
				b.Fatalf("expected 60 files, got %d", n)
			}
		}
	})

	b.Run("CachedDigestAndManifest", func(b *testing.B) {
		// Warm cache once (initial cold build populates DigestCache + signed manifest cache).
		srv.vaultMu.Lock()
		if _, err := srv.buildLiveManifestLocked(); err != nil {
			srv.vaultMu.Unlock()
			b.Fatal(err)
		}
		srv.vaultMu.Unlock()

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			srv.vaultMu.Lock()
			data, err := srv.buildLiveManifestLocked()
			srv.vaultMu.Unlock()
			if err != nil {
				b.Fatal(err)
			}
			if len(data) == 0 {
				b.Fatal("empty manifest")
			}
		}
	})
}

func BenchmarkEngineScanLocalVault_50MBVault(b *testing.B) {
	root := setup50MBBenchmarkVault(b)
	eng, err := NewEngine(root, benchNoopRemoteStore{}, DefaultDesktopDownloadPolicy(), "bench-dev")
	if err != nil {
		b.Fatal(err)
	}

	b.Run("UncachedFullSHA256", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			n, err := uncachedWalkAndHash(root)
			if err != nil {
				b.Fatal(err)
			}
			if n != 60 {
				b.Fatalf("expected 60 files, got %d", n)
			}
		}
	})

	b.Run("CachedDigestScan", func(b *testing.B) {
		// Warm DigestCache once.
		if _, err := eng.scanLocalVault(); err != nil {
			b.Fatal(err)
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			files, err := eng.scanLocalVault()
			if err != nil {
				b.Fatal(err)
			}
			if len(files) != 60 {
				b.Fatalf("expected 60 files, got %d", len(files))
			}
		}
	})
}

func TestLANManifestIfNoneMatchAndDigestCache(t *testing.T) {
	root := t.TempDir()
	expPath := filepath.Join(root, "exp.asterml")
	if err := os.WriteFile(expPath, []byte(`{"id":"e1","v":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-5 * time.Second)
	if err := os.Chtimes(expPath, past, past); err != nil {
		t.Fatal(err)
	}

	srv, err := NewLANHostServer(LANHostOptions{
		VaultRoot: root,
		VaultName: "v",
		DeviceID:  "host-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	const token = "test-token-123"
	srv.peers = []LANTrustedPeer{{
		DeviceID:  "peer-1",
		TokenHash: hashBearerToken(token),
	}}

	// 1. First GET returns 200 with ETag.
	req1 := httptest.NewRequest(http.MethodGet, "/lan/v1/object?path="+ManifestRelPath, nil)
	req1.Header.Set("Authorization", "Bearer "+token)
	w1 := httptest.NewRecorder()
	srv.handleObject(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w1.Code, w1.Body.String())
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag")
	}

	// 2. Second GET with matching If-None-Match returns 304 Not Modified with ETag.
	req2 := httptest.NewRequest(http.MethodGet, "/lan/v1/object?path="+ManifestRelPath, nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	srv.handleObject(w2, req2)
	if w2.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", w2.Code)
	}
	if w2.Header().Get("ETag") != etag {
		t.Fatalf("expected ETag %q on 304, got %q", etag, w2.Header().Get("ETag"))
	}

	// 3. Same-size edit directly on disk (within 2s grace window) MUST invalidate cache and return 200 with new ETag.
	if err := os.WriteFile(expPath, []byte(`{"id":"e1","v":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/lan/v1/object?path="+ManifestRelPath, nil)
	req3.Header.Set("Authorization", "Bearer "+token)
	req3.Header.Set("If-None-Match", etag)
	w3 := httptest.NewRecorder()
	srv.handleObject(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("expected 200 after same-size edit, got %d", w3.Code)
	}
	if w3.Header().Get("ETag") == etag {
		t.Fatal("expected ETag to change after same-size edit")
	}

	// 4. DigestCache Save + Load round-trip persists entries.
	if err := srv.digestCache.Save(); err != nil {
		t.Fatalf("digestCache.Save: %v", err)
	}
	dc2 := NewDigestCache(root)
	if err := dc2.Load(root); err != nil {
		t.Fatalf("digestCache.Load: %v", err)
	}
	if dc2.Len() == 0 {
		t.Fatal("expected persisted digest cache entries after Load")
	}
}
