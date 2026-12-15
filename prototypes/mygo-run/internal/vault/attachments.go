package vault

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const BlobDirName = "blobs"

func blobSubPath(shaHex, ext string) string {
	return "./" + AssetsDirName + "/" + BlobDirName + "/" + shaHex[:2] + "/" + shaHex + ext
}

// StoreExternalAttachment persists arbitrary binary data (including > 2 MiB raw files and images)
// under `<Vault>/assets/blobs/<sha[0:2]>/<sha><ext>` with content-hash deduplication.
func (v *Vault) StoreExternalAttachment(data []byte, origName, mediaType string) (asterdoc.ExternalAttachmentRef, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return asterdoc.ExternalAttachmentRef{}, fmt.Errorf("Vault 未初始化")
	}
	if len(data) == 0 {
		return asterdoc.ExternalAttachmentRef{}, fmt.Errorf("空附件内容")
	}
	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])

	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(origName)))
	if ext == "" {
		ext = ".bin"
	}
	rel := blobSubPath(shaHex, ext)
	abs := v.AbsPath(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return asterdoc.ExternalAttachmentRef{}, err
	}

	if existing, err := os.ReadFile(abs); err == nil {
		if sha256.Sum256(existing) == sum && bytes.Equal(existing, data) {
			return asterdoc.ExternalAttachmentRef{
				AssetPath: rel,
				SHA256:    shaHex,
				OrigName:  filepath.Base(origName),
				MediaType: mediaType,
				StoredAt:  time.Now().UTC().Format(time.RFC3339),
				SizeBytes: int64(len(data)),
			}, nil
		}
		return asterdoc.ExternalAttachmentRef{}, fmt.Errorf("外部附件存储 SHA-256 冲突：%s", rel)
	} else if !os.IsNotExist(err) {
		return asterdoc.ExternalAttachmentRef{}, err
	}

	if err := asterdoc.WriteFileAtomic(abs, data); err != nil {
		return asterdoc.ExternalAttachmentRef{}, err
	}
	return asterdoc.ExternalAttachmentRef{
		AssetPath: rel,
		SHA256:    shaHex,
		OrigName:  filepath.Base(origName),
		MediaType: mediaType,
		StoredAt:  time.Now().UTC().Format(time.RFC3339),
		SizeBytes: int64(len(data)),
	}, nil
}

// ReadAndVerifyExternalAttachment reads a stored external blob and verifies its SHA-256 digest.
func (v *Vault) ReadAndVerifyExternalAttachment(ref asterdoc.ExternalAttachmentRef) ([]byte, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, fmt.Errorf("Vault 未初始化")
	}
	rel := strings.TrimSpace(ref.AssetPath)
	if rel == "" {
		return nil, fmt.Errorf("缺少外部附件路径")
	}
	abs := v.AbsPath(rel)
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("读取外部附件失败: %w", err)
	}
	if strings.TrimSpace(ref.SHA256) != "" {
		sum := sha256.Sum256(data)
		got := hex.EncodeToString(sum[:])
		if !strings.EqualFold(got, strings.TrimSpace(ref.SHA256)) {
			return nil, fmt.Errorf("外部附件 SHA-256 校验失败: got %s want %s", got, ref.SHA256)
		}
	}
	return data, nil
}
