package asterdoc

// ExternalAttachmentRef describes an external content-addressed asset stored outside
// Run JSON / inline Base64 (e.g. > 2 MiB raw plate files or microscopy images).
type ExternalAttachmentRef struct {
	AssetPath string `json:"assetPath"`
	SHA256    string `json:"sha256"`
	OrigName  string `json:"origName,omitempty"`
	MediaType string `json:"mediaType,omitempty"`
	StoredAt  string `json:"storedAt,omitempty"`
	SizeBytes int64  `json:"sizeBytes"`
}

// ExternalAttachmentStore persists and verifies large binary assets by content SHA-256.
type ExternalAttachmentStore interface {
	StoreExternalAttachment(data []byte, origName, mediaType string) (ExternalAttachmentRef, error)
	ReadAndVerifyExternalAttachment(ref ExternalAttachmentRef) ([]byte, error)
}
