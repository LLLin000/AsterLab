package nousadapter

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"asterlab-mygo-prototype/internal/assets"
)

// NousHandoffKind identifies the canonical asset kind handed to AsterNous (XC-2026-009).
type NousHandoffKind string

const (
	NousHandoffFile      NousHandoffKind = "vault"     // Single file: vault://<normRelPath>
	NousHandoffDir       NousHandoffKind = "vault_dir" // Folder: vault://<normRelPath>/
	NousHandoffSelection NousHandoffKind = "selection" // Editor text/block selection
)

const maxNousSelectionMetaRunes = 160

// ErrInvalidNousHandoff is returned when a handoff request violates XC-2026-009 URI or path guards.
var ErrInvalidNousHandoff = errors.New("invalid AsterNous asset handoff")

// NousAssetHandoff is the single canonical payload routed from FileTree, TabBar,
// Gallery, Lightbox, CSV/PDF preview, and Editor selection to AsterNous (XC-2026-009).
type NousAssetHandoff struct {
	Kind          NousHandoffKind `json:"kind"`
	RelPath       string          `json:"relPath"`
	URI           string          `json:"uri"`
	Label         string          `json:"label"`
	Summary       string          `json:"summary"`
	DefaultPrompt string          `json:"defaultPrompt"`
	SelectionMeta string          `json:"selectionMeta,omitempty"`
	IsDir         bool            `json:"isDir"`
	SourceSurface string          `json:"sourceSurface,omitempty"`
}

func sanitizeHandoffText(raw string, maxRunes int) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r == 0 || r < 0x20 || r == 0x7f:
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	if maxRunes > 0 && utf8.RuneCountInString(cleaned) > maxRunes {
		runes := []rune(cleaned)
		cleaned = string(runes[:maxRunes])
	}
	return cleaned
}

// BuildNousAssetHandoff builds and validates a canonical XC-2026-009 `vault://` handoff payload.
// It normalizes and validates relPath via assets.NormalizeVaultAssetRelPath (rejecting `..`,
// absolute paths, and `.asterphoto.json` sidecars) while supporting custom `data/` and nested
// Unicode directories such as `中文课题/data/Fig1/wb.png`.
func BuildNousAssetHandoff(kind NousHandoffKind, relPath, selectionMeta string) (NousAssetHandoff, error) {
	return BuildNousAssetHandoffWithSurface(kind, relPath, selectionMeta, "")
}

// BuildNousAssetHandoffWithSurface behaves like BuildNousAssetHandoff and attaches the originating
// UI surface (`file_tree`, `tab_bar`, `gallery`, `lightbox`, `file_preview`, `editor`).
func BuildNousAssetHandoffWithSurface(kind NousHandoffKind, relPath, selectionMeta, sourceSurface string) (NousAssetHandoff, error) {
	meta := sanitizeHandoffText(selectionMeta, maxNousSelectionMetaRunes)
	surface := sanitizeHandoffText(sourceSurface, 32)
	if kind == "" {
		kind = NousHandoffFile
	}

	var h NousAssetHandoff
	switch kind {
	case NousHandoffFile:
		norm, err := assets.NormalizeVaultAssetRelPath(relPath)
		if err != nil {
			return NousAssetHandoff{}, fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
		}
		label := path.Base(norm)
		summary := norm
		if meta != "" {
			summary = norm + " · " + meta
		}
		h = NousAssetHandoff{
			Kind:          NousHandoffFile,
			RelPath:       norm,
			URI:           "vault://" + norm,
			Label:         label,
			Summary:       summary,
			DefaultPrompt: "请帮我分析这份文件：",
			SelectionMeta: meta,
			IsDir:         false,
			SourceSurface: surface,
		}
	case NousHandoffDir:
		norm, err := assets.NormalizeVaultAssetRelPath(relPath)
		if err != nil {
			return NousAssetHandoff{}, fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
		}
		label := path.Base(norm) + "/"
		summary := "目录 " + norm + "/"
		if meta != "" {
			summary += " · " + meta
		}
		h = NousAssetHandoff{
			Kind:          NousHandoffDir,
			RelPath:       norm,
			URI:           "vault://" + norm + "/",
			Label:         label,
			Summary:       summary,
			DefaultPrompt: "请帮我综合分析该目录中的实验与数据：",
			SelectionMeta: meta,
			IsDir:         true,
			SourceSurface: surface,
		}
	case NousHandoffSelection:
		norm := ""
		if strings.TrimSpace(relPath) != "" {
			var err error
			norm, err = assets.NormalizeVaultAssetRelPath(relPath)
			if err != nil {
				return NousAssetHandoff{}, fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
			}
		}
		if norm == "" && meta == "" {
			return NousAssetHandoff{}, fmt.Errorf("%w: selection handoff requires relPath or selectionMeta", ErrInvalidNousHandoff)
		}
		uri := "vault://" + norm
		label := "正文选区"
		if norm != "" {
			label = path.Base(norm)
		} else {
			uri = "selection://active"
		}
		summary := label
		if meta != "" {
			summary = meta
		}
		h = NousAssetHandoff{
			Kind:          NousHandoffSelection,
			RelPath:       norm,
			URI:           uri,
			Label:         label,
			Summary:       summary,
			DefaultPrompt: "请帮我分析这段选区内容：",
			SelectionMeta: meta,
			IsDir:         false,
			SourceSurface: surface,
		}
	default:
		return NousAssetHandoff{}, fmt.Errorf("%w: unknown handoff kind %q", ErrInvalidNousHandoff, kind)
	}

	if err := ValidateNousAssetHandoff(h); err != nil {
		return NousAssetHandoff{}, err
	}
	return h, nil
}

// ValidateNousAssetHandoff checks URI scheme, traversal safety, and kind/trailing-slash parity.
func ValidateNousAssetHandoff(h NousAssetHandoff) error {
	switch h.Kind {
	case NousHandoffFile:
		norm, err := assets.NormalizeVaultAssetRelPath(h.RelPath)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
		}
		if h.IsDir || h.URI != "vault://"+norm {
			return fmt.Errorf("%w: file handoff URI mismatch %q", ErrInvalidNousHandoff, h.URI)
		}
	case NousHandoffDir:
		norm, err := assets.NormalizeVaultAssetRelPath(h.RelPath)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
		}
		if !h.IsDir || h.URI != "vault://"+norm+"/" {
			return fmt.Errorf("%w: dir handoff URI mismatch %q", ErrInvalidNousHandoff, h.URI)
		}
	case NousHandoffSelection:
		if h.RelPath != "" {
			norm, err := assets.NormalizeVaultAssetRelPath(h.RelPath)
			if err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidNousHandoff, err)
			}
			if h.URI != "vault://"+norm {
				return fmt.Errorf("%w: selection handoff URI mismatch %q", ErrInvalidNousHandoff, h.URI)
			}
		} else if !strings.HasPrefix(h.URI, "selection://") {
			return fmt.Errorf("%w: selection handoff missing URI", ErrInvalidNousHandoff)
		}
	default:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidNousHandoff, h.Kind)
	}
	return nil
}

// SyncVaultURIOnRename updates a staged `vault://` draft chip URI when a file or folder is
// renamed/moved inside the Vault (XC-2026-009).
func SyncVaultURIOnRename(uri, oldRel, newRel string, isDir bool) (string, bool) {
	if !strings.HasPrefix(uri, "vault://") {
		return uri, false
	}
	oldNorm, err := assets.NormalizeVaultAssetRelPath(oldRel)
	if err != nil {
		return uri, false
	}
	newNorm, err := assets.NormalizeVaultAssetRelPath(newRel)
	if err != nil {
		return uri, false
	}
	target := strings.TrimPrefix(uri, "vault://")
	hadTrailing := strings.HasSuffix(target, "/")
	targetNorm := strings.TrimRight(target, "/")
	if targetNorm == oldNorm {
		if hadTrailing || isDir {
			return "vault://" + newNorm + "/", true
		}
		return "vault://" + newNorm, true
	}
	if isDir && strings.HasPrefix(targetNorm, oldNorm+"/") {
		rest := strings.TrimPrefix(targetNorm, oldNorm+"/")
		if hadTrailing {
			return "vault://" + newNorm + "/" + rest + "/", true
		}
		return "vault://" + newNorm + "/" + rest, true
	}
	return uri, false
}
