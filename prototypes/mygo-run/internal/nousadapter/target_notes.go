package nousadapter

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// TargetNoteCandidate describes an editable Markdown note eligible to receive
// AI conclusions or inserted blocks routed from a read-only asset page (CSV/PDF/image).
type TargetNoteCandidate struct {
	RelPath string `json:"rel_path"`
	Title   string `json:"title"`
	Folder  string `json:"folder,omitempty"`
	Date    string `json:"date,omitempty"`
	Reason  string `json:"reason"` // "backlink" | "same_dir" | "same_project" | "recent"
}

func normSlashRel(p string) string {
	s := strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	s = strings.TrimPrefix(s, "./")
	s = strings.Trim(s, "/")
	return s
}

func isDefaultTemplatePath(rel string) bool {
	n := strings.ToLower(normSlashRel(rel))
	return n == "templates" || strings.HasPrefix(n, "templates/")
}

func isEditableTargetNote(rel string, isTemplate, isSealed func(relPath string) bool) bool {
	n := normSlashRel(rel)
	if n == "" || !strings.EqualFold(filepath.Ext(n), ".md") {
		return false
	}
	if isTemplate != nil {
		if isTemplate(n) {
			return false
		}
	} else if isDefaultTemplatePath(n) {
		return false
	}
	if isSealed != nil && isSealed(n) {
		return false
	}
	return true
}

func topProjectFolder(rel string) string {
	n := normSlashRel(rel)
	if n == "" {
		return ""
	}
	dir := path.Dir(n)
	if dir == "." || dir == "" {
		return ""
	}
	if idx := strings.IndexByte(dir, '/'); idx >= 0 {
		return dir[:idx]
	}
	return dir
}

func parentDirRel(rel string) string {
	n := normSlashRel(rel)
	if n == "" {
		return ""
	}
	dir := path.Dir(n)
	if dir == "." {
		return ""
	}
	return dir
}

func sortNoteCandidates(list []TargetNoteCandidate) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Date != list[j].Date {
			return list[i].Date > list[j].Date
		}
		return list[i].RelPath < list[j].RelPath
	})
}

// SuggestTargetMarkdownNotes returns prioritized editable .md note candidates
// for routing AI output away from a read-only CSV/PDF/image asset page.
// Never includes non-.md files, templates, or sealed notes.
// Order: backlinks -> same directory -> same top-level project -> other vault notes.
func SuggestTargetMarkdownNotes(
	vaultFiles []VaultFileEntry,
	assetRelPath string,
	backlinks []string,
	isTemplate func(relPath string) bool,
	isSealed func(relPath string) bool,
) []TargetNoteCandidate {
	byPath := make(map[string]VaultFileEntry, len(vaultFiles))
	for _, f := range vaultFiles {
		n := normSlashRel(f.RelPath)
		if !isEditableTargetNote(n, isTemplate, isSealed) {
			continue
		}
		cp := f
		cp.RelPath = n
		if cp.Folder == "" {
			cp.Folder = parentDirRel(n)
		}
		byPath[n] = cp
	}
	if len(byPath) == 0 {
		return nil
	}

	assetDir := parentDirRel(assetRelPath)
	assetProj := topProjectFolder(assetRelPath)
	seen := make(map[string]bool, len(byPath))
	out := make([]TargetNoteCandidate, 0, len(byPath))

	for _, bl := range backlinks {
		n := normSlashRel(bl)
		f, ok := byPath[n]
		if !ok || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, TargetNoteCandidate{
			RelPath: f.RelPath,
			Title:   f.Title,
			Folder:  f.Folder,
			Date:    f.Date,
			Reason:  "backlink",
		})
	}

	var sameDir, sameProj, rest []TargetNoteCandidate
	for n, f := range byPath {
		if seen[n] {
			continue
		}
		fDir := parentDirRel(n)
		fProj := topProjectFolder(n)
		switch {
		case assetDir != "" && strings.EqualFold(fDir, assetDir):
			sameDir = append(sameDir, TargetNoteCandidate{RelPath: f.RelPath, Title: f.Title, Folder: f.Folder, Date: f.Date, Reason: "same_dir"})
		case assetProj != "" && strings.EqualFold(fProj, assetProj):
			sameProj = append(sameProj, TargetNoteCandidate{RelPath: f.RelPath, Title: f.Title, Folder: f.Folder, Date: f.Date, Reason: "same_project"})
		default:
			rest = append(rest, TargetNoteCandidate{RelPath: f.RelPath, Title: f.Title, Folder: f.Folder, Date: f.Date, Reason: "recent"})
		}
	}

	sortNoteCandidates(sameDir)
	sortNoteCandidates(sameProj)
	sortNoteCandidates(rest)
	out = append(out, sameDir...)
	out = append(out, sameProj...)
	out = append(out, rest...)
	return out
}

// SuggestSameProjectMarkdownNotes returns only editable .md notes belonging to
// the same project directory (or linked via backlinks) as assetRelPath.
func SuggestSameProjectMarkdownNotes(
	vaultFiles []VaultFileEntry,
	assetRelPath string,
	backlinks []string,
	isTemplate func(relPath string) bool,
	isSealed func(relPath string) bool,
) []TargetNoteCandidate {
	all := SuggestTargetMarkdownNotes(vaultFiles, assetRelPath, backlinks, isTemplate, isSealed)
	if len(all) == 0 {
		return nil
	}
	assetProj := topProjectFolder(assetRelPath)
	out := make([]TargetNoteCandidate, 0, len(all))
	for _, c := range all {
		if c.Reason == "backlink" || c.Reason == "same_dir" || c.Reason == "same_project" || assetProj == "" {
			out = append(out, c)
		}
	}
	return out
}
