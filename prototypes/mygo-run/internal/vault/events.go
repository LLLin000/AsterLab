package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

// EventKind identifies a Vault filesystem lifecycle event.
type EventKind string

const (
	EventCreate EventKind = "create"
	EventModify EventKind = "modify"
	EventRename EventKind = "rename"
	EventDelete EventKind = "delete"
)

// VaultEvent describes a change to a tracked file or folder inside the Vault.
type VaultEvent struct {
	Kind    EventKind
	RelPath string
	OldPath string
	At      time.Time
}

// EventBus implements an Obsidian-style publish/subscribe bus for Vault changes.
type EventBus struct {
	mu   sync.RWMutex
	seq  int
	subs map[int]func(VaultEvent)
}

// Subscribe registers a listener and returns an unsubscribe closure.
func (b *EventBus) Subscribe(fn func(VaultEvent)) func() {
	if b == nil || fn == nil {
		return func() {}
	}
	b.mu.Lock()
	b.seq++
	id := b.seq
	if b.subs == nil {
		b.subs = map[int]func(VaultEvent){}
	}
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

// Emit broadcasts ev synchronously to registered subscribers.
func (b *EventBus) Emit(ev VaultEvent) {
	if b == nil {
		return
	}
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	b.mu.RLock()
	fns := make([]func(VaultEvent), 0, len(b.subs))
	for _, fn := range b.subs {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()
	for _, fn := range fns {
		fn(ev)
	}
}

// SnapshotMeta records one File Recovery snapshot inside `.asterlab/snapshots/`.
type SnapshotMeta struct {
	ID        string    `json:"id"`
	RelPath   string    `json:"relPath"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
}

const (
	SnapshotsDirName      = "snapshots"
	maxSnapshotsPerFile   = 20
	defaultSnapshotMinGap = 2 * time.Minute
)

// RecordSnapshot saves a deduplicated point-in-time recovery snapshot of relPath
// inside `.asterlab/snapshots/`, throttling repeated writes unless force is true.
func (v *Vault) RecordSnapshot(relPath, content string, force bool) error {
	if v == nil || strings.TrimSpace(relPath) == "" || strings.TrimSpace(content) == "" {
		return nil
	}
	sumBytes := sha256.Sum256([]byte(content))
	sum := hex.EncodeToString(sumBytes[:])
	dir := v.snapshotDirFor(relPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	existing := v.ListSnapshots(relPath)
	if len(existing) > 0 {
		latest := existing[0]
		if latest.SHA256 == sum {
			return nil
		}
		if !force && time.Since(latest.CreatedAt) < defaultSnapshotMinGap {
			return nil
		}
	}
	id := fmt.Sprintf("%s_%s", time.Now().Format("20060102-150405"), sum[:8])
	snapPath := filepath.Join(dir, id+".md")
	if err := asterdoc.WriteFileAtomic(snapPath, []byte(content)); err != nil {
		return err
	}
	meta := SnapshotMeta{
		ID:        id,
		RelPath:   relPath,
		CreatedAt: time.Now(),
		Size:      int64(len(content)),
		SHA256:    sum,
	}
	metaBytes, _ := json.Marshal(meta)
	_ = asterdoc.WriteFileAtomic(filepath.Join(dir, id+".json"), metaBytes)

	// Prune old snapshots beyond retention limit.
	updated := v.ListSnapshots(relPath)
	for i := maxSnapshotsPerFile; i < len(updated); i++ {
		_ = os.Remove(filepath.Join(dir, updated[i].ID+".md"))
		_ = os.Remove(filepath.Join(dir, updated[i].ID+".json"))
	}
	return nil
}

// ListSnapshots returns all recovery snapshots for relPath, newest first.
func (v *Vault) ListSnapshots(relPath string) []SnapshotMeta {
	if v == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	dir := v.snapshotDirFor(relPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []SnapshotMeta
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m SnapshotMeta
		if json.Unmarshal(raw, &m) == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

// ReadSnapshot loads the saved source of snapshotID for relPath.
func (v *Vault) ReadSnapshot(relPath, snapshotID string) (string, error) {
	if v == nil || relPath == "" || snapshotID == "" {
		return "", os.ErrInvalid
	}
	p := filepath.Join(v.snapshotDirFor(relPath), filepath.Base(snapshotID)+".md")
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (v *Vault) snapshotDirFor(relPath string) string {
	h := sha256.Sum256([]byte(filepath.ToSlash(strings.TrimSpace(relPath))))
	return v.systemPath(SnapshotsDirName, hex.EncodeToString(h[:8]))
}

// replaceWikiLinks scans single-line `[[...]]` references while preserving
// nested single brackets (e.g. `[[GelMA+10% (Batch #2) [final] & pH7.4]]`
// or `[[Note [v2]]]`) and invokes fn(full, inner) for each match.
func replaceWikiLinks(source string, fn func(full, inner string) string) string {
	if !strings.Contains(source, "[[") {
		return source
	}
	var b strings.Builder
	b.Grow(len(source))
	last := 0
	for i := 0; i < len(source)-1; {
		if source[i] != '[' || source[i+1] != '[' {
			i++
			continue
		}
		pos := i + 2
		depth := 0
		end := -1
		for j := pos; j < len(source); {
			ch := source[j]
			if ch == '\r' || ch == '\n' {
				break
			}
			if ch == '[' {
				if j+1 < len(source) && source[j+1] == '[' {
					// Nested `[[` means the outer `[[` was unclosed; rescan from inner `[[`.
					break
				}
				depth++
				j++
				continue
			}
			if ch == ']' {
				if j+1 < len(source) && source[j+1] == ']' {
					if depth > 0 && j+2 < len(source) && source[j+2] == ']' {
						// `]]]` closes an inner `[...]` right before the wikilink terminator `]]`.
						depth--
						j++
						continue
					}
					end = j + 2
					break
				}
				if depth > 0 {
					depth--
				}
				j++
				continue
			}
			j++
		}
		if end > pos+2 {
			full := source[i:end]
			inner := source[pos : end-2]
			b.WriteString(source[last:i])
			b.WriteString(fn(full, inner))
			last = end
			i = end
			continue
		}
		i += 2
	}
	if last == 0 {
		return source
	}
	b.WriteString(source[last:])
	return b.String()
}

// splitWikiLinkParts splits the inside of `[[...]]` into (beforePipe, aliasWithPipe).
func splitWikiLinkParts(inner string) (beforePipe, alias string) {
	if pipeIdx := strings.IndexByte(inner, '|'); pipeIdx >= 0 {
		return inner[:pipeIdx], inner[pipeIdx:]
	}
	return inner, ""
}

// splitLinkAnchor separates a heading/block anchor (`#Heading` / `#^blk`) from a
// note/file target without splitting `#` that belongs inside filenames such as
// `(Batch #2)` or `Batch #2` (inside parens/brackets or preceded by whitespace).
func splitLinkAnchor(raw string) (target, anchor string) {
	parenDepth := 0
	bracketDepth := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '(':
			parenDepth++
		case ')':
			if parenDepth > 0 {
				parenDepth--
			}
		case '[':
			bracketDepth++
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
			}
		case '#':
			if i == 0 || parenDepth > 0 || bracketDepth > 0 {
				continue
			}
			prev := raw[i-1]
			if prev == ' ' || prev == '\t' {
				continue
			}
			return raw[:i], raw[i:]
		}
	}
	return raw, ""
}

// replaceMarkdownLinks scans single-line `[label](dest)` and `![alt](dest)`
// links while tolerating nested `[...]` in labels and balanced `(...)` (e.g.
// `(Batch #2)`) or `<...>` in destinations.
func replaceMarkdownLinks(source string, fn func(full, labelPart, inner string) string) string {
	if !strings.Contains(source, "](") {
		return source
	}
	var b strings.Builder
	b.Grow(len(source))
	last := 0
	for i := 0; i < len(source); {
		if source[i] != '[' {
			i++
			continue
		}
		if i+1 < len(source) && source[i+1] == '[' {
			i += 2
			continue
		}
		start := i
		if i > 0 && source[i-1] == '!' {
			start = i - 1
		}
		sqDepth := 1
		closeBracket := -1
		for j := i + 1; j < len(source); j++ {
			ch := source[j]
			if ch == '\r' || ch == '\n' {
				break
			}
			if ch == '[' {
				sqDepth++
			} else if ch == ']' {
				sqDepth--
				if sqDepth == 0 {
					closeBracket = j
					break
				}
			}
		}
		if closeBracket < 0 || closeBracket+1 >= len(source) || source[closeBracket+1] != '(' {
			i++
			continue
		}
		innerStart := closeBracket + 2
		parenDepth := 1
		inAngle := false
		closeParen := -1
		for k := innerStart; k < len(source); k++ {
			ch := source[k]
			if ch == '\r' || ch == '\n' {
				break
			}
			if k == innerStart && ch == '<' {
				inAngle = true
				continue
			}
			if inAngle {
				if ch == '>' {
					inAngle = false
				}
				continue
			}
			if ch == '(' {
				parenDepth++
			} else if ch == ')' {
				parenDepth--
				if parenDepth == 0 {
					closeParen = k
					break
				}
			}
		}
		if closeParen < innerStart {
			i++
			continue
		}
		full := source[start : closeParen+1]
		labelPart := source[start : closeBracket+1]
		inner := source[innerStart:closeParen]
		b.WriteString(source[last:start])
		b.WriteString(fn(full, labelPart, inner))
		last = closeParen + 1
		i = closeParen + 1
	}
	if last == 0 {
		return source
	}
	b.WriteString(source[last:])
	return b.String()
}

// ExtractWikiLinks returns normalized target note names/paths referenced via [[...]].
func ExtractWikiLinks(source string) []string {
	if !strings.Contains(source, "[[") {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	replaceWikiLinks(source, func(full, inner string) string {
		beforePipe, _ := splitWikiLinkParts(inner)
		tgt, _ := splitLinkAnchor(strings.TrimSpace(beforePipe))
		target := strings.TrimSpace(tgt)
		if target != "" && !seen[target] {
			seen[target] = true
			out = append(out, target)
		}
		return full
	})
	return out
}

// splitMarkdownLinkInner parses the inner portion of `(...)` in a Markdown link,
// separating optional angle-brackets, destination path, `#anchor`, and optional `"title"`.
func splitMarkdownLinkInner(inner string) (dest, anchor, suffix string, angled bool, ok bool) {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return "", "", "", false, false
	}
	if strings.HasPrefix(trimmed, "<") {
		end := strings.IndexByte(trimmed, '>')
		if end <= 1 {
			return "", "", "", false, false
		}
		dest = trimmed[1:end]
		suffix = trimmed[end+1:]
		angled = true
	} else {
		// Split destination from optional whitespace + quoted title (`"..."` / `'...'`),
		// keeping spaces that belong to unangled filenames (e.g. `GelMA+10% (Batch #2).md`).
		splitAt := -1
		for i := 0; i < len(trimmed); i++ {
			if trimmed[i] == ' ' || trimmed[i] == '\t' {
				j := i
				for j < len(trimmed) && (trimmed[j] == ' ' || trimmed[j] == '\t') {
					j++
				}
				if j < len(trimmed) && (trimmed[j] == '"' || trimmed[j] == '\'') {
					splitAt = i
					break
				}
			}
		}
		if splitAt >= 0 {
			dest = trimmed[:splitAt]
			suffix = trimmed[splitAt:]
		} else {
			dest = trimmed
		}
	}
	dest, anchor = splitLinkAnchor(dest)
	return dest, anchor, suffix, angled, dest != ""
}

func isExternalLinkTarget(dest string) bool {
	low := strings.ToLower(strings.TrimSpace(dest))
	if low == "" || strings.HasPrefix(low, "#") {
		return true
	}
	for _, pfx := range []string{"http://", "https://", "mailto:", "data:", "tel:", "file://", "asterlab://"} {
		if strings.HasPrefix(low, pfx) {
			return true
		}
	}
	return false
}

// resolveVaultLinkPath resolves a Markdown link destination against noteRel's folder.
// Returns (resolvedNoteRel, resolvedVaultRootRel).
func resolveVaultLinkPath(noteRel, dest string) (relResolved, rootResolved string) {
	slash := filepath.ToSlash(strings.TrimSpace(dest))
	if slash == "" {
		return "", ""
	}
	if strings.HasPrefix(strings.ToLower(slash), "vault://file/") {
		p := strings.TrimPrefix(slash[len("vault://file/"):], "/")
		clean := filepath.ToSlash(filepath.Clean(p))
		return clean, clean
	}
	if strings.HasPrefix(strings.ToLower(slash), "vault://") {
		p := strings.TrimPrefix(slash[len("vault://"):], "/")
		clean := filepath.ToSlash(filepath.Clean(p))
		return clean, clean
	}
	noteDir := filepath.ToSlash(filepath.Dir(filepath.ToSlash(noteRel)))
	if noteDir == "." {
		noteDir = ""
	}
	if noteDir != "" {
		relResolved = filepath.ToSlash(filepath.Clean(noteDir + "/" + slash))
	} else {
		relResolved = filepath.ToSlash(filepath.Clean(slash))
	}
	relResolved = strings.TrimPrefix(relResolved, "./")
	rootResolved = filepath.ToSlash(filepath.Clean(strings.TrimPrefix(slash, "./")))
	rootResolved = strings.TrimPrefix(rootResolved, "/")
	return relResolved, rootResolved
}

// ExtractMarkdownLinks extracts normalized vault-relative paths referenced via
// `[label](target)` or `![alt](target)` from a note at noteRel.
func ExtractMarkdownLinks(noteRel, source string) []string {
	if !strings.Contains(source, "](") {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		p = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./")
		p = strings.TrimPrefix(p, "/")
		if p == "" || p == "." || strings.HasPrefix(p, "..") || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	replaceMarkdownLinks(source, func(full, _, inner string) string {
		dest, _, _, _, ok := splitMarkdownLinkInner(inner)
		if !ok || isExternalLinkTarget(dest) {
			return full
		}
		relRes, rootRes := resolveVaultLinkPath(noteRel, dest)
		add(relRes)
		if rootRes != "" && rootRes != relRes {
			add(rootRes)
		}
		return full
	})
	return out
}

func computeRelativeMarkdownPath(noteRel, targetRel string, preferDotSlash bool) string {
	noteDir := filepath.ToSlash(filepath.Dir(filepath.ToSlash(noteRel)))
	if noteDir == "." {
		noteDir = ""
	}
	targetClean := strings.TrimPrefix(filepath.ToSlash(targetRel), "/")
	var rel string
	if noteDir == "" {
		rel = targetClean
	} else if r, err := filepath.Rel(filepath.FromSlash(noteDir), filepath.FromSlash(targetClean)); err == nil {
		rel = filepath.ToSlash(r)
	} else {
		rel = targetClean
	}
	if preferDotSlash && !strings.HasPrefix(rel, "./") && !strings.HasPrefix(rel, "../") {
		rel = "./" + rel
	}
	return rel
}

// RewriteWikiAndRepeatLinks updates cross-file references (`[[old]]`, Markdown relative links
// `[label](rel)` / `![alt](rel)`, and frontmatter `repeat_of`) across all vault `.md`
// files whenever any note, data file, image, or document is renamed or moved.
// Files with no matching references are left completely untouched.
func (v *Vault) RewriteWikiAndRepeatLinks(oldRel, newRel string) (int, error) {
	if v == nil || oldRel == "" || newRel == "" || oldRel == newRel {
		return 0, nil
	}
	oldSlash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(oldRel)), "/")
	newSlash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(newRel)), "/")
	if oldSlash == "" || newSlash == "" || oldSlash == newSlash {
		return 0, nil
	}
	oldIsNote := IsNoteFileName(oldSlash)
	oldFileName := filepath.Base(oldSlash)
	newFileName := filepath.Base(newSlash)
	oldBase := trimNoteExt(oldFileName)
	newBase := trimNoteExt(newFileName)
	oldRelNoExt := trimNoteExt(oldSlash)
	newRelNoExt := trimNoteExt(newSlash)

	matchWikiTarget := func(rawTgt string) (string, bool) {
		tgt := strings.TrimSpace(rawTgt)
		if tgt == "" {
			return "", false
		}
		tgtSlash := strings.TrimPrefix(filepath.ToSlash(tgt), "./")
		tgtSlash = strings.TrimPrefix(tgtSlash, "/")
		if oldIsNote {
			hasExplicitExt := IsNoteFileName(tgtSlash)
			tgtNorm := trimNoteExt(tgtSlash)
			switch {
			case tgtSlash == oldSlash:
				return newSlash, true
			case tgtNorm == oldRelNoExt:
				if hasExplicitExt {
					return newSlash, true
				}
				return newRelNoExt, true
			case oldBase != newBase && strings.EqualFold(tgtNorm, oldBase) && !strings.Contains(tgtNorm, "/"):
				if hasExplicitExt {
					return newFileName, true
				}
				return newBase, true
			default:
				return "", false
			}
		}
		switch {
		case tgtSlash == oldSlash || strings.EqualFold(tgtSlash, oldSlash):
			return newSlash, true
		case !strings.Contains(tgtSlash, "/") && strings.EqualFold(tgtSlash, oldFileName):
			if oldFileName != newFileName {
				return newFileName, true
			}
			return newSlash, true
		default:
			return "", false
		}
	}

	_, files, err := v.ScanTree()
	if err != nil {
		return 0, err
	}
	updatedCount := 0
	for _, f := range files {
		if f.IsAsset || !IsNoteFileName(f.RelPath) {
			continue
		}
		rawBytes, rErr := os.ReadFile(f.AbsPath)
		if rErr != nil {
			continue
		}
		orig := string(rawBytes)
		next := replaceWikiLinks(orig, func(full, inner string) string {
			beforePipe, alias := splitWikiLinkParts(inner)
			trimmed := strings.TrimSpace(beforePipe)
			if trimmed == "" {
				return full
			}
			// Try exact full target first so `#` inside filenames (e.g. `Batch #2`) matches cleanly.
			if replaced, ok := matchWikiTarget(trimmed); ok {
				return "[[" + replaced + alias + "]]"
			}
			// Otherwise test each `#` boundary for `Target#Heading` / `Target#^blk` anchors.
			for i := 1; i < len(trimmed); i++ {
				if trimmed[i] != '#' {
					continue
				}
				if replaced, ok := matchWikiTarget(trimmed[:i]); ok {
					return "[[" + replaced + trimmed[i:] + alias + "]]"
				}
			}
			return full
		})

		if strings.Contains(next, "](") {
			next = replaceMarkdownLinks(next, func(full, labelPart, inner string) string {
				dest, anchor, suffix, angled, ok := splitMarkdownLinkInner(inner)
				if !ok || isExternalLinkTarget(dest) {
					return full
				}
				lowDest := strings.ToLower(dest)
				if strings.HasPrefix(lowDest, "vault://file/") {
					p := strings.TrimPrefix(filepath.ToSlash(dest[len("vault://file/"):]), "/")
					if p == oldSlash {
						rebuilt := "vault://file/" + newSlash + anchor
						if angled {
							rebuilt = "<" + rebuilt + ">"
						}
						return labelPart + "(" + rebuilt + suffix + ")"
					}
					return full
				}
				if strings.HasPrefix(lowDest, "vault://") {
					p := strings.TrimPrefix(filepath.ToSlash(dest[len("vault://"):]), "/")
					if p == oldSlash {
						rebuilt := "vault://" + newSlash + anchor
						if angled {
							rebuilt = "<" + rebuilt + ">"
						}
						return labelPart + "(" + rebuilt + suffix + ")"
					}
					return full
				}

				relRes, rootRes := resolveVaultLinkPath(f.RelPath, dest)
				preferDotSlash := strings.HasPrefix(dest, "./")
				var newDest string
				switch {
				case relRes == oldSlash:
					newDest = computeRelativeMarkdownPath(f.RelPath, newSlash, preferDotSlash)
				case rootRes == oldSlash:
					if preferDotSlash {
						newDest = "./" + newSlash
					} else {
						newDest = newSlash
					}
				default:
					return full
				}
				rebuilt := newDest + anchor
				if angled {
					rebuilt = "<" + rebuilt + ">"
				}
				return labelPart + "(" + rebuilt + suffix + ")"
			})
		}

		if oldIsNote {
			if fm, _, hasFM := asterdoc.ScanFrontmatter(next); hasFM && fm.RepeatOf != "" {
				if fm.RepeatOf == oldSlash || fm.RepeatOf == oldRelNoExt || (oldBase != newBase && fm.RepeatOf == oldBase) {
					next = strings.Replace(next, "repeat_of: "+fm.RepeatOf, "repeat_of: "+newRelNoExt, 1)
				}
			}
		}
		if next != orig {
			if asterdoc.WriteFileAtomic(f.AbsPath, []byte(next)) == nil {
				updatedCount++
				if v.Events != nil {
					v.Events.Emit(VaultEvent{Kind: EventModify, RelPath: f.RelPath})
				}
			}
		}
	}
	return updatedCount, nil
}
