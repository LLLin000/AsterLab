package recovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeSeal(t *testing.T, vaultRoot, expRel string, assetRels []string) {
	t.Helper()
	sealsDir := filepath.Join(vaultRoot, ".asterlab", "seals")
	if err := os.MkdirAll(sealsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	type asset struct {
		Path string `json:"path"`
	}
	type payload struct {
		ExperimentRelPath string  `json:"experimentRelPath"`
		Assets            []asset `json:"assets"`
	}
	type rec struct {
		Payload payload `json:"payload"`
	}
	var assets []asset
	for _, a := range assetRels {
		assets = append(assets, asset{Path: a})
	}
	data, err := json.Marshal(rec{Payload: payload{ExperimentRelPath: expRel, Assets: assets}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(expRel))
	if err := os.WriteFile(filepath.Join(sealsDir, hex.EncodeToString(sum[:16])+".seal.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrashBlocksSealedDocumentAndAssets(t *testing.T) {
	root := t.TempDir()
	expRel := "proj/sealed.md"
	assetRel := "proj/data/raw (1).csv"
	unsealedRel := "proj/draft.md"

	for _, rel := range []string{expRel, assetRel, unsealedRel} {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("content-"+rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFakeSeal(t, root, expRel, []string{assetRel})

	// 1. Sealed .md must be rejected with exact Chinese message.
	if _, err := MoveToTrash(root, expRel); err == nil || !strings.Contains(err.Error(), "已电子签章封存，禁止移入回收站/删除") {
		t.Fatalf("expected MoveToTrash to block sealed .md, got err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(expRel))); err != nil {
		t.Fatalf("sealed .md must remain on disk: %v", err)
	}

	// 2. Sealed referenced asset must be rejected.
	if _, err := MoveToTrash(root, assetRel); err == nil || !strings.Contains(err.Error(), "已电子签章封存，禁止移入回收站/删除") {
		t.Fatalf("expected MoveToTrash to block sealed asset, got err=%v", err)
	}

	// 3. Parent directory containing sealed file must be rejected.
	if _, err := MoveToTrash(root, "proj"); err == nil || !strings.Contains(err.Error(), "已电子签章封存，禁止移入回收站/删除") {
		t.Fatalf("expected MoveToTrash to block directory with sealed file, got err=%v", err)
	}

	// 4. Unsealed sibling works normally.
	entry, err := MoveToTrash(root, unsealedRel)
	if err != nil {
		t.Fatalf("expected unsealed MoveToTrash to succeed, got err=%v", err)
	}

	// 5. PurgeTrashItem must refuse if trash metadata points at a sealed path.
	trashMeta := []TrashEntry{{TrashName: entry.TrashName, OrigRel: expRel}}
	metaBytes, _ := json.Marshal(trashMeta)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(TrashMetaRel)), metaBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PurgeTrashItem(root, entry.TrashName); err == nil || !strings.Contains(err.Error(), "已电子签章封存，禁止移入回收站/删除") {
		t.Fatalf("expected PurgeTrashItem to block sealed entry, got err=%v", err)
	}

	// 6. RestoreFromTrash with overwrite=true must not overwrite a sealed file.
	if _, err := RestoreFromTrash(root, entry.TrashName, true); err == nil || !strings.Contains(err.Error(), "已电子签章封存，禁止移入回收站/删除") {
		t.Fatalf("expected RestoreFromTrash overwrite to block sealed target, got err=%v", err)
	}
}
