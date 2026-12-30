// Package vault implements AsterLab's Obsidian-style single-library transparent
// filesystem vault: one root directory containing `.asterlab/` system state,
// `assets/` media/attachments, `templates/` date-free `.md` templates,
// and arbitrary user project folders holding `.md` experiments.
package vault

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	SystemDirName    = ".asterlab"
	AssetsDirName    = "assets"
	TemplatesDirName = "templates"
	TrashDirName     = "trash"
	DefaultDataDir   = "data"
	ConfigFileName   = "config.json"
	LocalFileName    = "local.json"
	WorkspaceFile    = "workspace.json"
	TrashMetaFile    = "trash_meta.json"

	FileKindNote  = "note"
	FileKindData  = "data"
	FileKindImage = "image"
	FileKindDoc   = "doc"
)

// IsNoteFileName reports whether name has the canonical scientific notebook extension
// (`.md`, case-insensitive).
func IsNoteFileName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(lower, ".md")
}

// IsHiddenVaultFileName reports whether a file or directory name must stay strictly hidden
// from the user-facing vault file tree (dotfiles, `.asterlab`, and `.asterphoto.json` sidecars).
func IsHiddenVaultFileName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == SystemDirName || strings.HasPrefix(trimmed, ".") {
		return true
	}
	lower := strings.ToLower(trimmed)
	return strings.HasSuffix(lower, ".asterphoto.json")
}

// ClassifyFileKind maps a filename to one of the 4 supported polyglot file kinds:
// "note", "data", "image", "doc", or "" when unsupported/hidden.
func ClassifyFileKind(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if IsHiddenVaultFileName(base) {
		return ""
	}
	switch strings.ToLower(filepath.Ext(base)) {
	case ".md":
		return FileKindNote
	case ".csv", ".tsv", ".xlsx":
		return FileKindData
	case ".png", ".jpg", ".jpeg", ".webp", ".svg", ".tif", ".tiff", ".gif", ".bmp":
		return FileKindImage
	case ".pdf", ".txt":
		return FileKindDoc
	default:
		return ""
	}
}

func trimNoteExt(p string) string {
	lower := strings.ToLower(p)
	if strings.HasSuffix(lower, ".md") {
		return p[:len(p)-len(".md")]
	}
	return p
}

// isGenuineFileExt reports whether ext (including leading '.') is a real file
// extension (e.g. ".md", ".csv", ".png", ".txt", ".json", ".mp4") rather than
// a numeric decimal (".2", ".4", ".05") or version suffix (".v2", ".v10").
func isGenuineFileExt(ext string) bool {
	low := strings.ToLower(strings.TrimSpace(ext))
	if len(low) < 2 || len(low) > 8 || low[0] != '.' {
		return false
	}
	if ClassifyFileKind("x"+low) != "" {
		return true
	}
	body := low[1:]
	switch body {
	case "mp3", "mp4", "m4a", "m4v", "7z", "h5", "hdf5", "nd2", "bz2", "xz", "3gp", "sqlite3", "wmv":
		return true
	}
	if len(body) < 2 {
		return false
	}
	for i := 0; i < len(body); i++ {
		if body[i] < 'a' || body[i] > 'z' {
			return false
		}
	}
	return true
}

// Config holds syncable vault & workspace preferences inside `.asterlab/config.json`.
type Config struct {
	VaultPath           string            `json:"vaultPath,omitempty"` // mirrored from local.json at runtime only
	LastProjectDir      string            `json:"lastProjectDir,omitempty"`
	DefaultProjectDir   string            `json:"defaultProjectDir,omitempty"`
	HideAssetsInTree    bool              `json:"hideAssetsInTree,omitempty"`
	AssetsCollapsed     bool              `json:"assetsCollapsed,omitempty"`
	ThemeSource         string            `json:"themeSource,omitempty"` // system | light | dark
	ThemePreset         string            `json:"themePreset,omitempty"` // aurora | zinc | warm
	LiquidGlass         *bool             `json:"liquidGlass,omitempty"`
	TextScale           float32           `json:"textScale,omitempty"`   // 0 (system) | 0.9 | 1.0 | 1.15 | 1.25
	Density             string            `json:"density,omitempty"`     // comfortable | compact
	ReduceMotion        bool              `json:"reduceMotion,omitempty"`
	DefaultOpenMode     string            `json:"defaultOpenMode,omitempty"` // edit | read
	DefaultPlateFormat  int               `json:"defaultPlateFormat,omitempty"`
	DefaultExcessPct    int               `json:"defaultExcessPct,omitempty"`
	AutoArchiveAssets   *bool             `json:"autoArchiveAssets,omitempty"`
	TemplatesDir        string            `json:"templatesDir,omitempty"`
	TemplateFolder      string            `json:"templateFolder,omitempty"`
	FolderTemplates     map[string]string `json:"folderTemplates,omitempty"`
	DataDirName         string            `json:"dataDirName,omitempty"`
	ProjectDataDirs     map[string]string `json:"projectDataDirs,omitempty"`
	PinnedNotes         []string          `json:"pinnedNotes,omitempty"`
	Hotkeys             map[string]string `json:"hotkeys,omitempty"`
	MobilePullAction    string            `json:"mobilePullAction,omitempty"` // palette | new_exp | calc | tree
	MobileAutoHideDock  *bool             `json:"mobileAutoHideDock,omitempty"`
	MobileEditToolbar   *bool             `json:"mobileEditToolbar,omitempty"`
	FeedbackMode        bool              `json:"feedbackMode,omitempty"`
}

// FileEntry summarizes one `.md` note or polyglot data/image/doc file discovered on disk.
type FileEntry struct {
	RelPath    string // slash-separated path relative to VaultRoot
	AbsPath    string
	Name       string // base filename without .md (full filename for non-notes)
	Folder     string // parent folder relpath ("" for root)
	FileKind   string // "note" | "data" | "image" | "doc"
	IsTemplate bool
	IsAsset    bool
	Title      string
	Date       string   // YYYY-MM-DD (empty if unscheduled or template)
	StartTime  string   // HH:MM (empty if all-day / untimed)
	Duration   string   // optional document duration e.g. "14d", "4h"
	StartHour  float32  // fractional hour for Week Calendar hourly grid (0 if untimed)
	Status     string   // planned | in_progress | completed
	HasSteps   bool     // true when note contains explicit steps/schedule
	Tags       []string // frontmatter tags
	ModTime    time.Time
	Size       int64
}

// TreeNode represents a folder or file inside the Obsidian-like left file tree.
type TreeNode struct {
	RelPath   string
	AbsPath   string
	Name      string
	IsDir     bool
	IsSystem  bool   // templates or assets folder
	IsDataDir bool   // project data/ directory (customizable per project)
	FileKind  string // "note" | "data" | "image" | "doc" (empty for dirs)
	Entry     *FileEntry
	Children  []*TreeNode
}

// TrashItem records a soft-deleted file or folder in `.asterlab/trash/`.
type TrashItem struct {
	TrashName string    `json:"trashName"`
	OrigRel   string    `json:"origRel"`
	DeletedAt time.Time `json:"deletedAt"`
}

// cachedFileEntry caches parsed FileEntry metadata keyed by (size, modTimeNS, templateFolder)
// so warm ScanTree() walks skip os.ReadFile entirely.
type cachedFileEntry struct {
	size           int64
	modTimeNS      int64
	templateFolder string
	entry          FileEntry
}

// Vault owns the local root directory, event bus, and atomic file operations.
type Vault struct {
	Root         string
	Config       Config
	Events       *EventBus
	localMu      sync.Mutex
	entryCacheMu sync.RWMutex
	entryCache   map[string]cachedFileEntry
}

// defaultVaultDirForOS computes the platform default vault directory cleanly so
// mobile sandboxes (where <HOME> itself is read-only on iOS) resolve to writable Paths.
func defaultVaultDirForOS(goos, envDir, localAppData, home, cfgDir string) string {
	if env := strings.TrimSpace(envDir); env != "" {
		return filepath.Clean(env)
	}
	if goos == "ios" {
		if home = strings.TrimSpace(home); home != "" {
			return filepath.Join(home, "Documents", "AsterLab")
		}
		if cfgDir = strings.TrimSpace(cfgDir); cfgDir != "" {
			return filepath.Join(cfgDir, "AsterLab")
		}
	}
	if goos == "android" {
		if home = strings.TrimSpace(home); home != "" {
			return filepath.Join(home, "AsterLab")
		}
		if cfgDir = strings.TrimSpace(cfgDir); cfgDir != "" {
			return filepath.Join(cfgDir, "AsterLab")
		}
	}
	if local := strings.TrimSpace(localAppData); local != "" {
		return filepath.Join(local, "AsterLab", "vault")
	}
	if home = strings.TrimSpace(home); home != "" {
		return filepath.Join(home, "AsterLab")
	}
	return filepath.Join(".", "AsterLabVault")
}

// DefaultVaultDir returns the default single-vault path on the user's machine.
func DefaultVaultDir() string {
	home, _ := os.UserHomeDir()
	cfgDir, _ := os.UserConfigDir()
	return defaultVaultDirForOS(
		runtime.GOOS,
		os.Getenv("ASTERLAB_VAULT_DIR"),
		os.Getenv("LOCALAPPDATA"),
		home,
		cfgDir,
	)
}

// formatVaultDirInitErr wraps directory initialization failures while preserving
// %w for errors.Is checks and adding an actionable hint when Windows Mandatory
// Integrity Control prevents a Low-IL executable from writing to Medium-IL paths.
func formatVaultDirInitErr(sub string, err error, isLowIL bool) error {
	if isLowIL && errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("init vault dir %s: %w (current process runs at Low Mandatory Level; restore integrity with 'icacls <exe> /setintegritylevel Medium' or build outside Low-IL directories)", sub, err)
	}
	return fmt.Errorf("init vault dir %s: %w", sub, err)
}

// Open initializes (or opens) an AsterLab vault at rootDir.
func Open(rootDir string) (*Vault, error) {
	if strings.TrimSpace(rootDir) == "" {
		rootDir = DefaultVaultDir()
	}
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	for _, sub := range []string{
		abs,
		filepath.Join(abs, SystemDirName),
		filepath.Join(abs, SystemDirName, TrashDirName),
		filepath.Join(abs, SystemDirName, SnapshotsDirName),
		filepath.Join(abs, SystemDirName, "cache"),
		filepath.Join(abs, AssetsDirName),
		filepath.Join(abs, TemplatesDirName),
	} {
		if info, statErr := os.Stat(sub); statErr == nil && info.IsDir() {
			continue
		}
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return nil, formatVaultDirInitErr(sub, err, detectProcessLowIntegrity())
		}
	}
	v := &Vault{
		Root:   abs,
		Events: &EventBus{},
		Config: Config{
			VaultPath:        abs,
			HideAssetsInTree: false,
			AssetsCollapsed:  true,
		},
	}
	_ = v.LoadConfig()
	_, _ = v.MigrateLegacyAsterML()
	return v, nil
}

// RewriteLegacyAsterMLRel converts a retired `.asterml` vault-relative path to its
// canonical `.md` sibling (preserving slash separators). Non-asterml paths pass through unchanged.
func RewriteLegacyAsterMLRel(rel string) (string, bool) {
	norm := strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if len(norm) > 8 && strings.EqualFold(norm[len(norm)-8:], ".asterml") {
		return norm[:len(norm)-8] + ".md", true
	}
	return rel, false
}

// MigrateLegacyAsterML silently upgrades retired `*.asterml` files inside the vault
// (including `templates/*.asterml`) to pure `.md` without data loss:
//   - If sibling `.md` does not exist, renames `.asterml` -> `.md`.
//   - If sibling `.md` already exists and has identical bytes (or lives in `templates/`),
//     removes the obsolete `.asterml` duplicate.
//   - Otherwise preserves distinct user content as `<base>-migrated.md` before removing `.asterml`.
func (v *Vault) MigrateLegacyAsterML() (int, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return 0, nil
	}
	tplDir := v.TemplateFolder()
	migrated := 0
	err := filepath.WalkDir(v.Root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != v.Root && (name == SystemDirName || name == ".git" || name == "node_modules" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if len(name) <= 8 || !strings.EqualFold(name[len(name)-8:], ".asterml") {
			return nil
		}
		mdPath := path[:len(path)-8] + ".md"
		if _, statErr := os.Stat(mdPath); os.IsNotExist(statErr) {
			if err := os.Rename(path, mdPath); err == nil {
				migrated++
			}
			return nil
		}
		// Sibling .md already exists. Check if identical or obsolete template duplicate.
		relSlash := ""
		if rel, rErr := filepath.Rel(v.Root, path); rErr == nil {
			relSlash = filepath.ToSlash(rel)
		}
		inTemplates := strings.HasPrefix(strings.ToLower(relSlash), strings.ToLower(tplDir)+"/")
		oldBytes, errOld := os.ReadFile(path)
		newBytes, errNew := os.ReadFile(mdPath)
		if errOld == nil && errNew == nil && (bytes.Equal(bytes.TrimSpace(oldBytes), bytes.TrimSpace(newBytes)) || inTemplates) {
			if os.Remove(path) == nil {
				migrated++
			}
			return nil
		}
		// Distinct user file outside templates/: preserve safely under `<base>-migrated.md`.
		base := path[:len(path)-8]
		alt := base + "-migrated.md"
		for n := 2; n < 100; n++ {
			if _, sErr := os.Stat(alt); os.IsNotExist(sErr) {
				break
			}
			alt = fmt.Sprintf("%s-migrated-%d.md", base, n)
		}
		if os.Rename(path, alt) == nil {
			migrated++
		}
		return nil
	})
	return migrated, err
}

func (v *Vault) systemPath(parts ...string) string {
	all := append([]string{v.Root, SystemDirName}, parts...)
	return filepath.Join(all...)
}

// AssetsDir returns `<Root>/assets`.
func (v *Vault) AssetsDir() string {
	return filepath.Join(v.Root, AssetsDirName)
}

// normalizeTemplateFolder cleans a vault-relative template folder path,
// defaulting to TemplatesDirName ("templates") when empty or unsafe.
func normalizeTemplateFolder(raw string) string {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	s = strings.Trim(s, "/")
	if s == "" || s == "." {
		return TemplatesDirName
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return TemplatesDirName
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return TemplatesDirName
	}
	return strings.Join(clean, "/")
}

// TemplateFolder returns the configured vault-relative template folder path
// (slash-separated, no leading/trailing '/'), defaulting to "templates".
func (v *Vault) TemplateFolder() string {
	if v == nil {
		return TemplatesDirName
	}
	raw := v.Config.TemplateFolder
	if strings.TrimSpace(raw) == "" {
		raw = v.Config.TemplatesDir
	}
	return normalizeTemplateFolder(raw)
}

// SetTemplateFolder persists a custom vault-relative template folder in
// `.asterlab/config.json` and ensures the directory exists on disk.
func (v *Vault) SetTemplateFolder(folderRel string) error {
	if v == nil {
		return fmt.Errorf("vault is nil")
	}
	norm := normalizeTemplateFolder(folderRel)
	v.Config.TemplateFolder = norm
	v.Config.TemplatesDir = norm
	if err := os.MkdirAll(v.AbsPath(norm), 0o755); err != nil {
		return err
	}
	return v.SaveConfig()
}

// isTemplatePath reports whether rel sits inside the configured TemplateFolder.
func (v *Vault) isTemplatePath(rel string) bool {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"), "/")
	tf := v.TemplateFolder()
	return norm == tf || strings.HasPrefix(norm, tf+"/")
}

// TemplatesDir returns `<Root>/<TemplateFolder>`.
func (v *Vault) TemplatesDir() string {
	return v.AbsPath(v.TemplateFolder())
}

// DefaultDataDirName returns the configured vault-wide default project data directory name ("data").
func (v *Vault) DefaultDataDirName() string {
	if v != nil {
		if clean := SanitizeFileName(v.Config.DataDirName); clean != "" && !IsHiddenVaultFileName(clean) {
			return clean
		}
	}
	return DefaultDataDir
}

func normalizeProjectRelKey(raw string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	norm = strings.Trim(norm, "/")
	if norm == "." {
		return ""
	}
	return norm
}

// DataDirNameForProject returns the data subdirectory name for projectRel
// (custom per-project override if configured, otherwise vault default "data").
func (v *Vault) DataDirNameForProject(projectRel string) string {
	def := v.DefaultDataDirName()
	if v == nil || len(v.Config.ProjectDataDirs) == 0 {
		return def
	}
	norm := normalizeProjectRelKey(projectRel)
	if norm == "" {
		return def
	}
	if name, ok := v.Config.ProjectDataDirs[norm]; ok {
		if clean := SanitizeFileName(name); clean != "" && !IsHiddenVaultFileName(clean) {
			return clean
		}
	}
	for k, name := range v.Config.ProjectDataDirs {
		if strings.EqualFold(normalizeProjectRelKey(k), norm) {
			if clean := SanitizeFileName(name); clean != "" && !IsHiddenVaultFileName(clean) {
				return clean
			}
		}
	}
	// If nested project path has no exact override, inherit top-level project override if configured.
	if idx := strings.IndexByte(norm, '/'); idx > 0 {
		top := norm[:idx]
		for k, name := range v.Config.ProjectDataDirs {
			if strings.EqualFold(normalizeProjectRelKey(k), top) {
				if clean := SanitizeFileName(name); clean != "" && !IsHiddenVaultFileName(clean) {
					return clean
				}
			}
		}
	}
	return def
}

// SetProjectDataDir configures a custom data folder name for projectRel and persists config.json.
// Passing an empty name clears the per-project override back to the vault default ("data").
func (v *Vault) SetProjectDataDir(projectRel, name string) error {
	if v == nil {
		return fmt.Errorf("vault is nil")
	}
	projNorm, err := NormalizeFolderPath(projectRel)
	if err != nil {
		return err
	}
	if projNorm == "" {
		return fmt.Errorf("项目文件夹路径不能为空")
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		if v.Config.ProjectDataDirs != nil {
			delete(v.Config.ProjectDataDirs, projNorm)
		}
		return v.SaveConfig()
	}
	clean := SanitizeFileName(trimmed)
	if clean == "" || IsHiddenVaultFileName(clean) {
		return fmt.Errorf("数据目录名称 %q 无效", name)
	}
	if v.Config.ProjectDataDirs == nil {
		v.Config.ProjectDataDirs = map[string]string{}
	}
	v.Config.ProjectDataDirs[projNorm] = clean
	return v.SaveConfig()
}

// IsProjectDataDir reports whether dirRel is a project's configured `<project>/<dataDir>` folder.
func (v *Vault) IsProjectDataDir(dirRel string) bool {
	if v == nil {
		return false
	}
	norm := normalizeProjectRelKey(dirRel)
	if norm == "" || strings.HasPrefix(norm, SystemDirName) ||
		norm == AssetsDirName || strings.HasPrefix(norm, AssetsDirName+"/") ||
		v.isTemplatePath(norm) {
		return false
	}
	idx := strings.LastIndexByte(norm, '/')
	if idx <= 0 {
		return false
	}
	proj := norm[:idx]
	leaf := norm[idx+1:]
	return strings.EqualFold(leaf, v.DataDirNameForProject(proj))
}

// IsInsideProjectDataDir reports whether relPath sits inside any project's `<project>/<dataDir>/**`
// hierarchy (supporting arbitrary user nesting like `ExoGel-DM/data/Fig1/panel.png` or
// `ExoGel-DM/原始数据/Fig2/sub/wound.png`), returning the owning projectRel and nested subDir inside data/.
func (v *Vault) IsInsideProjectDataDir(relPath string) (projectRel string, subDir string, ok bool) {
	if v == nil {
		return "", "", false
	}
	norm := normalizeProjectRelKey(relPath)
	if norm == "" || strings.HasPrefix(norm, SystemDirName) ||
		norm == AssetsDirName || strings.HasPrefix(norm, AssetsDirName+"/") ||
		v.isTemplatePath(norm) {
		return "", "", false
	}
	parts := strings.Split(norm, "/")
	if len(parts) < 2 {
		return "", "", false
	}
	// Walk prefixes to find the `<project>/<dataDir>` boundary.
	for i := 0; i < len(parts)-1; i++ {
		projCand := strings.Join(parts[:i+1], "/")
		dataName := v.DataDirNameForProject(projCand)
		if !strings.EqualFold(parts[i+1], dataName) {
			continue
		}
		rem := parts[i+2:]
		if len(rem) == 0 {
			return projCand, "", true
		}
		isDir := false
		if st, err := os.Stat(v.AbsPath(norm)); err == nil && st.IsDir() {
			isDir = true
		}
		if isDir {
			return projCand, strings.Join(rem, "/"), true
		}
		if len(rem) == 1 {
			return projCand, "", true
		}
		return projCand, strings.Join(rem[:len(rem)-1], "/"), true
	}
	return "", "", false
}

// IsPinnedNote reports whether relPath is currently pinned in the sidebar Pinned Notes list.
func (v *Vault) IsPinnedNote(relPath string) bool {
	if v == nil {
		return false
	}
	norm := normalizePinRelPath(relPath)
	if norm == "" {
		return false
	}
	for _, p := range v.Config.PinnedNotes {
		if normalizePinRelPath(p) == norm {
			return true
		}
	}
	return false
}

// TogglePinnedNote toggles relPath in Config.PinnedNotes and persists config.json.
// Returns the new pinned state.
func (v *Vault) TogglePinnedNote(relPath string) (bool, error) {
	if v == nil {
		return false, fmt.Errorf("vault is nil")
	}
	norm := normalizePinRelPath(relPath)
	if norm == "" {
		return false, fmt.Errorf("路径不能为空")
	}
	kept := make([]string, 0, len(v.Config.PinnedNotes))
	removed := false
	for _, p := range v.Config.PinnedNotes {
		pn := normalizePinRelPath(p)
		if pn == "" {
			continue
		}
		if pn == norm {
			removed = true
			continue
		}
		kept = append(kept, pn)
	}
	if !removed {
		kept = append(kept, norm)
	}
	v.Config.PinnedNotes = kept
	return !removed, v.SaveConfig()
}

func (v *Vault) rewritePinnedNotes(oldRel, newRel string) {
	if v == nil || len(v.Config.PinnedNotes) == 0 {
		return
	}
	oldNorm := normalizePinRelPath(oldRel)
	newNorm := normalizePinRelPath(newRel)
	if oldNorm == "" || newNorm == "" || oldNorm == newNorm {
		return
	}
	changed := false
	for i, p := range v.Config.PinnedNotes {
		pn := normalizePinRelPath(p)
		if pn == oldNorm {
			v.Config.PinnedNotes[i] = newNorm
			changed = true
		} else if strings.HasPrefix(pn, oldNorm+"/") {
			v.Config.PinnedNotes[i] = newNorm + pn[len(oldNorm):]
			changed = true
		}
	}
	if changed {
		_ = v.SaveConfig()
	}
}

// ListTemplates discovers ALL `.md` files inside the configured TemplateFolder
// (recursively). Any note placed inside that folder is automatically a template.
func (v *Vault) ListTemplates() ([]FileEntry, error) {
	if v == nil {
		return nil, nil
	}
	tf := v.TemplateFolder()
	rootAbs := v.AbsPath(tf)
	if _, err := os.Stat(rootAbs); os.IsNotExist(err) {
		return nil, nil
	}
	var out []FileEntry
	err := filepath.WalkDir(rootAbs, func(path string, d os.DirEntry, wErr error) error {
		if wErr != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != rootAbs && IsHiddenVaultFileName(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if IsHiddenVaultFileName(name) || !IsNoteFileName(name) {
			return nil
		}
		rel := v.RelPath(path)
		folder := v.RelPath(filepath.Dir(path))
		fe := v.inspectFileEntry(path, rel, folder)
		fe.IsTemplate = true
		fe.Date = ""
		out = append(out, fe)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		li := strings.ToLower(strings.TrimSpace(out[i].Title))
		if li == "" {
			li = strings.ToLower(out[i].Name)
		}
		lj := strings.ToLower(strings.TrimSpace(out[j].Title))
		if lj == "" {
			lj = strings.ToLower(out[j].Name)
		}
		if li != lj {
			return li < lj
		}
		return strings.ToLower(out[i].RelPath) < strings.ToLower(out[j].RelPath)
	})
	return out, nil
}

// AbsPath converts a vault-relative slash path into an OS path inside Root.
func (v *Vault) AbsPath(rel string) string {
	clean := filepath.FromSlash(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "/"))
	if clean == "" || clean == "." {
		return v.Root
	}
	return filepath.Join(v.Root, clean)
}

// RelPath converts an OS path inside Root into a slash-separated relative path.
func (v *Vault) RelPath(abs string) string {
	rel, err := filepath.Rel(v.Root, abs)
	if err != nil {
		return ""
	}
	slash := filepath.ToSlash(rel)
	if slash == "." {
		return ""
	}
	return slash
}

// LoadConfig reads syncable `.asterlab/config.json` and machine-local `.asterlab/local.json`.
func (v *Vault) LoadConfig() error {
	p := v.systemPath(ConfigFileName)
	if data, err := os.ReadFile(p); err == nil {
		var cfg Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return err
		}
		v.Config = cfg
	}
	if lm, err := v.loadLocalState(); err == nil && lm.LastProjectDir != "" {
		v.Config.LastProjectDir = lm.LastProjectDir
	}
	v.Config.VaultPath = v.Root
	return nil
}

// SaveConfig persists syncable `.asterlab/config.json` (without machine-local absolute paths)
// and atomically updates machine-local fields inside `.asterlab/local.json` while preserving HomePins.
func (v *Vault) SaveConfig() error {
	if err := v.updateLocalState(func(lm *LocalMachineState) {
		lm.VaultPath = v.Root
		lm.LastProjectDir = v.Config.LastProjectDir
	}); err != nil {
		return err
	}
	syncCfg := v.Config
	syncCfg.VaultPath = ""
	syncCfg.LastProjectDir = ""
	data, err := json.MarshalIndent(syncCfg, "", "  ")
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(v.systemPath(ConfigFileName), data)
}

// LoadWorkspaceJSON reads `.asterlab/workspace.json`.
func (v *Vault) LoadWorkspaceJSON(dst any) error {
	data, err := os.ReadFile(v.systemPath(WorkspaceFile))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

// SaveWorkspaceJSON writes `.asterlab/workspace.json` atomically.
func (v *Vault) SaveWorkspaceJSON(src any) error {
	data, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(v.systemPath(WorkspaceFile), data)
}

// SeedTemplates populates `templates/` once when empty with starter protocol templates.
func (v *Vault) SeedTemplates(seeds map[string]string) error {
	if len(seeds) == 0 {
		return nil
	}
	entries, err := os.ReadDir(v.TemplatesDir())
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() && IsNoteFileName(e.Name()) {
				return nil
			}
		}
	}
	for name, content := range seeds {
		fname := SanitizeFileName(name)
		if !IsNoteFileName(fname) {
			fname += ".md"
		}
		target := filepath.Join(v.TemplatesDir(), fname)
		clean, err := asterdoc.ClearExecutionDataForTemplate(content, trimNoteExt(fname))
		if err != nil {
			clean = content
		}
		if err := asterdoc.WriteFileAtomic(target, []byte(clean)); err != nil {
			return err
		}
	}
	return nil
}

// ScanTree reads the vault folder hierarchy and all supported polyglot file entries
// (`.md` notes, `.csv`/`.tsv`/`.xlsx` data, images, and `.pdf`/`.txt` docs).
// `.asterlab/`, dotfiles, and `.asterphoto.json` sidecars are strictly excluded;
// `assets/` is placed at the bottom (or omitted when HideAssetsInTree).
func (v *Vault) ScanTree() (*TreeNode, []FileEntry, error) {
	rootNode := &TreeNode{
		RelPath: "",
		AbsPath: v.Root,
		Name:    filepath.Base(v.Root),
		IsDir:   true,
	}
	var allFiles []FileEntry
	if err := v.walkDir(rootNode, &allFiles); err != nil {
		return nil, nil, err
	}
	// Prune vanished files from the stat cache.
	present := make(map[string]struct{}, len(allFiles))
	for i := range allFiles {
		present[allFiles[i].RelPath] = struct{}{}
	}
	v.entryCacheMu.Lock()
	for k := range v.entryCache {
		if _, ok := present[k]; !ok {
			delete(v.entryCache, k)
		}
	}
	v.entryCacheMu.Unlock()
	return rootNode, allFiles, nil
}

func (v *Vault) walkDir(dirNode *TreeNode, allFiles *[]FileEntry) error {
	entries, err := os.ReadDir(dirNode.AbsPath)
	if err != nil {
		return err
	}
	var dirs, files []*TreeNode
	var assetsNode *TreeNode

	for _, de := range entries {
		name := de.Name()
		if IsHiddenVaultFileName(name) {
			continue
		}
		if !de.IsDir() && dirNode.RelPath == "" && strings.EqualFold(name, AgentGuideFileName) {
			continue
		}
		abs := filepath.Join(dirNode.AbsPath, name)
		rel := v.RelPath(abs)
		if de.IsDir() {
			if dirNode.RelPath == "" && name == AssetsDirName {
				if v.Config.HideAssetsInTree {
					continue
				}
				an := &TreeNode{RelPath: rel, AbsPath: abs, Name: name, IsDir: true, IsSystem: true}
				_ = v.walkAssetsDir(an)
				assetsNode = an
				continue
			}
			child := &TreeNode{
				RelPath:   rel,
				AbsPath:   abs,
				Name:      name,
				IsDir:     true,
				IsSystem:  rel == v.TemplateFolder(),
				IsDataDir: v.IsProjectDataDir(rel),
			}
			if err := v.walkDir(child, allFiles); err == nil {
				dirs = append(dirs, child)
			}
			continue
		}
		kind := ClassifyFileKind(name)
		if kind == "" {
			continue
		}
		info, _ := de.Info()
		if kind == FileKindNote {
			fe := v.inspectFileEntryWithInfo(abs, rel, dirNode.RelPath, info)
			fe.FileKind = FileKindNote
			*allFiles = append(*allFiles, fe)
			files = append(files, &TreeNode{
				RelPath:  rel,
				AbsPath:  abs,
				Name:     fe.Name,
				IsDir:    false,
				FileKind: FileKindNote,
				Entry:    &fe,
			})
			continue
		}
		var mt time.Time
		var sz int64
		if info != nil {
			mt = info.ModTime()
			sz = info.Size()
		}
		fe := FileEntry{
			RelPath:  rel,
			AbsPath:  abs,
			Name:     name,
			Folder:   dirNode.RelPath,
			FileKind: kind,
			IsAsset:  true,
			Title:    name,
			ModTime:  mt,
			Size:     sz,
		}
		*allFiles = append(*allFiles, fe)
		files = append(files, &TreeNode{
			RelPath:  rel,
			AbsPath:  abs,
			Name:     name,
			IsDir:    false,
			FileKind: kind,
			Entry:    &fe,
		})
	}

	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].IsSystem != dirs[j].IsSystem {
			return !dirs[i].IsSystem
		}
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	dirNode.Children = append(dirNode.Children, dirs...)
	dirNode.Children = append(dirNode.Children, files...)
	if assetsNode != nil {
		dirNode.Children = append(dirNode.Children, assetsNode)
	}
	return nil
}

func (v *Vault) walkAssetsDir(an *TreeNode) error {
	entries, err := os.ReadDir(an.AbsPath)
	if err != nil {
		return err
	}
	var dirs, files []*TreeNode
	for _, de := range entries {
		name := de.Name()
		if IsHiddenVaultFileName(name) {
			continue
		}
		abs := filepath.Join(an.AbsPath, name)
		rel := v.RelPath(abs)
		if de.IsDir() {
			sub := &TreeNode{RelPath: rel, AbsPath: abs, Name: name, IsDir: true}
			_ = v.walkAssetsDir(sub)
			dirs = append(dirs, sub)
			continue
		}
		kind := ClassifyFileKind(name)
		if kind == "" {
			kind = FileKindDoc
		}
		info, _ := de.Info()
		var mt time.Time
		var sz int64
		if info != nil {
			mt = info.ModTime()
			sz = info.Size()
		}
		files = append(files, &TreeNode{
			RelPath:  rel,
			AbsPath:  abs,
			Name:     name,
			FileKind: kind,
			Entry: &FileEntry{
				RelPath:  rel,
				AbsPath:  abs,
				Name:     name,
				Folder:   an.RelPath,
				FileKind: kind,
				IsAsset:  true,
				Title:    name,
				ModTime:  mt,
				Size:     sz,
			},
		})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	an.Children = append(an.Children, dirs...)
	an.Children = append(an.Children, files...)
	return nil
}

func (v *Vault) inspectFileEntry(abs, rel, folder string) FileEntry {
	info, _ := os.Stat(abs)
	return v.inspectFileEntryWithInfo(abs, rel, folder, info)
}

func sourceHasExplicitSteps(raw string) bool {
	return strings.Contains(raw, "<step") ||
		strings.Contains(raw, "kind: step") ||
		strings.Contains(raw, "<!-- aster:step") ||
		strings.Contains(raw, "#@")
}

func (v *Vault) inspectFileEntryWithInfo(abs, rel, folder string, info os.FileInfo) FileEntry {
	var mt time.Time
	var sz int64
	var mtNS int64
	tf := v.TemplateFolder()
	if info != nil {
		mt = info.ModTime()
		sz = info.Size()
		mtNS = mt.UnixNano()
		v.entryCacheMu.RLock()
		cached, ok := v.entryCache[rel]
		v.entryCacheMu.RUnlock()
		if ok && cached.size == sz && cached.modTimeNS == mtNS && cached.templateFolder == tf && cached.entry.Folder == folder {
			return cached.entry
		}
	}
	baseName := trimNoteExt(filepath.Base(abs))
	isTmpl := v.isTemplatePath(rel)
	fe := FileEntry{
		RelPath:    rel,
		AbsPath:    abs,
		Name:       baseName,
		Folder:     folder,
		FileKind:   FileKindNote,
		IsTemplate: isTmpl,
		Title:      baseName,
		Status:     "planned",
		ModTime:    mt,
		Size:       sz,
	}
	rawBytes, err := os.ReadFile(abs)
	if err != nil {
		return fe
	}
	raw := string(rawBytes)
	fe.HasSteps = sourceHasExplicitSteps(raw)
	if fm, _, ok := asterdoc.ScanFrontmatter(raw); ok {
		if strings.TrimSpace(fm.Title) != "" {
			fe.Title = strings.TrimSpace(fm.Title)
		}
		if !isTmpl {
			fe.Date = asterdoc.NormalizeDateYMD(fm.ScheduledDate)
			fe.StartTime = asterdoc.NormalizeStartTimeHHMM(fm.StartTime)
			fe.StartHour = asterdoc.ParseStartHour(fe.StartTime)
			fe.Duration = strings.TrimSpace(fm.Duration)
		}
		if strings.TrimSpace(fm.Stage) != "" {
			fe.Status = normalizeStatus(fm.Stage)
		}
		if len(fm.Tags) > 0 {
			fe.Tags = append([]string(nil), fm.Tags...)
		}
	}
	if fe.Date == "" && !isTmpl {
		meta := asterdoc.InspectExperiment(raw, nil)
		if meta.ScheduledDate != "" {
			fe.Date = meta.ScheduledDate
		}
		if fe.Title == baseName && strings.TrimSpace(meta.Title) != "" {
			fe.Title = meta.Title
		}
	}
	if info != nil {
		v.entryCacheMu.Lock()
		if v.entryCache == nil {
			v.entryCache = make(map[string]cachedFileEntry)
		}
		v.entryCache[rel] = cachedFileEntry{
			size:           sz,
			modTimeNS:      mtNS,
			templateFolder: tf,
			entry:          fe,
		}
		v.entryCacheMu.Unlock()
	}
	return fe
}

func normalizeStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "in_progress", "running":
		return "in_progress"
	case "completed", "done":
		return "completed"
	default:
		return "planned"
	}
}

// ProjectFolders returns all folder relative paths (excluding `.asterlab`, `assets`, `templates`).
func (v *Vault) ProjectFolders() []string {
	var folders []string
	_ = filepath.WalkDir(v.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if path == v.Root {
			return nil
		}
		name := d.Name()
		if name == SystemDirName || strings.HasPrefix(name, ".") {
			return filepath.SkipDir
		}
		rel := v.RelPath(path)
		if rel == AssetsDirName || strings.HasPrefix(rel, AssetsDirName+"/") || v.isTemplatePath(rel) {
			return filepath.SkipDir
		}
		folders = append(folders, rel)
		return nil
	})
	sort.Strings(folders)
	return folders
}

// CreateFolder creates a project directory under parentRel ("" for vault root).
func (v *Vault) CreateFolder(parentRel, name string) (string, error) {
	clean := SanitizeFileName(name)
	if clean == "" {
		return "", fmt.Errorf("文件夹名称不能为空")
	}
	parentAbs := v.AbsPath(parentRel)
	targetAbs := filepath.Join(parentAbs, clean)
	if _, err := os.Stat(targetAbs); err == nil {
		return "", fmt.Errorf("文件夹 %q 已存在", clean)
	}
	if err := os.MkdirAll(targetAbs, 0o755); err != nil {
		return "", err
	}
	return v.RelPath(targetAbs), nil
}

// NewExperimentDocID returns a fresh stable DesignDocID: exp-DATE-HEX.
func NewExperimentDocID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("exp-%s-%d", time.Now().UTC().Format("20060102"), time.Now().UnixNano())
	}
	return fmt.Sprintf("exp-%s-%s", time.Now().UTC().Format("20060102"), hex.EncodeToString(b[:]))
}

// ensureFrontmatterDocID sets the frontmatter id only when missing or empty, preserving other keys.
func ensureFrontmatterDocID(src, docID string) string {
	return setFrontmatterDocID(src, docID, false)
}

// forceFrontmatterDocID replaces or assigns the frontmatter id unconditionally.
func forceFrontmatterDocID(src, docID string) string {
	return setFrontmatterDocID(src, docID, true)
}

func setFrontmatterDocID(src, docID string, force bool) string {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return src
	}
	prefix := ""
	work := src
	if strings.HasPrefix(work, "\ufeff") {
		prefix = "\ufeff"
		work = work[len(prefix):]
	}
	work = strings.ReplaceAll(work, "\r\n", "\n")
	lines := strings.SplitAfter(work, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return prefix + "---\nid: " + docID + "\n---\n\n" + work
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		tr := strings.TrimSpace(lines[i])
		if tr == "---" || tr == "..." {
			closeIdx = i
			break
		}
		if strings.HasPrefix(tr, "```") {
			break
		}
	}
	if closeIdx < 0 {
		return prefix + "---\nid: " + docID + "\n---\n\n" + work
	}
	for i := 1; i < closeIdx; i++ {
		trimmed := strings.TrimRight(lines[i], "\n")
		if strings.HasPrefix(trimmed, "id:") || strings.HasPrefix(trimmed, "id :") {
			v := strings.TrimPrefix(strings.TrimPrefix(trimmed, "id:"), "id :")
			v = strings.Trim(strings.TrimSpace(v), "\"'")
			if force || v == "" {
				lines[i] = "id: " + docID + "\n"
			}
			return prefix + strings.Join(lines, "")
		}
	}
	lines = append(lines, "")
	copy(lines[2:], lines[1:])
	lines[1] = "id: " + docID + "\n"
	return prefix + strings.Join(lines, "")
}

func interpolateTemplateVars(src, title, dateYMD, timeHHMM string) string {
	if !strings.Contains(src, "{{") {
		return src
	}
	return strings.NewReplacer(
		"{{title}}", title,
		"{{date}}", dateYMD,
		"{{time}}", timeHHMM,
	).Replace(src)
}

// CreateNote creates a new `.md` scientific note inside folderRel.
// Plain notes keep pure clean Markdown without forced modules.
func (v *Vault) CreateNote(folderRel, title, dateYMD, initialContent string) (FileEntry, error) {
	rawTitle := strings.TrimSpace(title)
	if strings.HasSuffix(strings.ToLower(rawTitle), ".md") {
		rawTitle = trimNoteExt(rawTitle)
	}
	baseTitle := strings.TrimSpace(rawTitle)
	if baseTitle == "" {
		baseTitle = "未命名笔记"
	}
	dirAbs := v.AbsPath(folderRel)
	if err := os.MkdirAll(dirAbs, 0o755); err != nil {
		return FileEntry{}, err
	}
	targetAbs := v.uniqueNotePath(dirAbs, SanitizeFileName(baseTitle), ".md")
	stemTitle := trimNoteExt(filepath.Base(targetAbs))
	now := time.Now()
	normDate := asterdoc.NormalizeDateYMD(dateYMD)
	tplDate := normDate
	if tplDate == "" {
		tplDate = now.Format("2006-01-02")
	}
	src := interpolateTemplateVars(initialContent, stemTitle, tplDate, now.Format("15:04"))
	if strings.TrimSpace(src) == "" {
		if normDate != "" {
			src = fmt.Sprintf("---\ntitle: %s\ndate: %s\n---\n\n# %s\n\n", stemTitle, normDate, stemTitle)
		} else {
			src = fmt.Sprintf("# %s\n\n", stemTitle)
		}
	} else {
		if normDate != "" {
			src = asterdoc.SetFrontmatterMetadata(src, stemTitle, normDate, "planned")
		} else if _, _, hasFM := asterdoc.ScanFrontmatter(src); hasFM {
			src = asterdoc.SetFrontmatterMetadata(src, stemTitle, "", "")
		}
	}
	if err := asterdoc.WriteFileAtomic(targetAbs, []byte(src)); err != nil {
		return FileEntry{}, err
	}
	if !v.isTemplatePath(folderRel) {
		v.Config.LastProjectDir = folderRel
		_ = v.SaveConfig()
	}
	rel := v.RelPath(targetAbs)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventCreate, RelPath: rel})
	}
	return v.inspectFileEntry(targetAbs, rel, folderRel), nil
}

// CreateExperiment creates a new `.md` experiment file in folderRel,
// cleanly interpolating template variables and assigning a fresh DesignDocID.
func (v *Vault) CreateExperiment(folderRel, title, dateYMD, templateSource string) (FileEntry, error) {
	rawTitle := strings.TrimSpace(title)
	if strings.HasSuffix(strings.ToLower(rawTitle), ".md") {
		rawTitle = trimNoteExt(rawTitle)
	}
	baseTitle := strings.TrimSpace(rawTitle)
	if baseTitle == "" {
		baseTitle = "未命名实验"
	}
	dirAbs := v.AbsPath(folderRel)
	if err := os.MkdirAll(dirAbs, 0o755); err != nil {
		return FileEntry{}, err
	}
	targetAbs := v.uniqueNotePath(dirAbs, SanitizeFileName(baseTitle), ".md")
	if strings.TrimSpace(templateSource) == "" {
		return FileEntry{}, fmt.Errorf("缺少初始实验内容")
	}
	now := time.Now()
	normDate := asterdoc.NormalizeDateYMD(dateYMD)
	tplDate := normDate
	if tplDate == "" {
		tplDate = now.Format("2006-01-02")
	}
	src := interpolateTemplateVars(templateSource, baseTitle, tplDate, now.Format("15:04"))
	// Instantiate template via asterdoc.InstantiateTemplate so module IDs and internal
	// references are freshly remapped instead of duplicating template IDs.
	if instantiated, instErr := asterdoc.InstantiateTemplate(src, nil); instErr == nil && strings.TrimSpace(instantiated) != "" {
		src = instantiated
	}
	if normDate != "" {
		src = asterdoc.SetFrontmatterMetadata(src, baseTitle, normDate, "planned")
	} else {
		src = asterdoc.SetFrontmatterMetadata(src, baseTitle, "", "planned")
	}
	// Fresh DesignDocID: never share the template's id (or lack of one).
	src = forceFrontmatterDocID(src, NewExperimentDocID())
	if err := asterdoc.WriteFileAtomic(targetAbs, []byte(src)); err != nil {
		return FileEntry{}, err
	}
	if !v.isTemplatePath(folderRel) {
		v.Config.LastProjectDir = folderRel
		_ = v.SaveConfig()
	}
	rel := v.RelPath(targetAbs)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventCreate, RelPath: rel})
	}
	return v.inspectFileEntry(targetAbs, rel, folderRel), nil
}

// SetExperimentStartTime updates start_time (HH:MM) in an experiment's frontmatter.
func (v *Vault) SetExperimentStartTime(relPath, startTimeHHMM string) error {
	abs := v.AbsPath(relPath)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	updated := asterdoc.SetFrontmatterStartTime(string(raw), startTimeHHMM)
	if updated == string(raw) {
		return nil
	}
	return asterdoc.WriteFileAtomic(abs, []byte(updated))
}

// DuplicateFile creates a non-colliding copy in the same folder (`<Name> 2.md`),
// optionally assigning a new target date (for biological repeats).
func (v *Vault) DuplicateFile(relPath, targetDateYMD string) (FileEntry, error) {
	abs := v.AbsPath(relPath)
	rawBytes, err := os.ReadFile(abs)
	if err != nil {
		return FileEntry{}, err
	}
	dirAbs := filepath.Dir(abs)
	base := trimNoteExt(filepath.Base(abs))
	nextAbs := v.uniqueNotePath(dirAbs, base, ".md")
	newTitle := trimNoteExt(filepath.Base(nextAbs))
	repeatOf := trimNoteExt(filepath.ToSlash(relPath))
	src, prepErr := asterdoc.PrepareRepeatExperiment(string(rawBytes), newTitle, strings.TrimSpace(targetDateYMD), repeatOf)
	if prepErr != nil {
		src = string(rawBytes)
		if strings.TrimSpace(targetDateYMD) != "" {
			src = asterdoc.SetFrontmatterMetadata(src, newTitle, targetDateYMD, "planned")
		} else {
			src = asterdoc.SetFrontmatterMetadata(src, newTitle, "", "planned")
		}
	}
	if IsNoteFileName(relPath) {
		src = forceFrontmatterDocID(src, NewExperimentDocID())
	}
	if err := asterdoc.WriteFileAtomic(nextAbs, []byte(src)); err != nil {
		return FileEntry{}, err
	}
	nextRel := v.RelPath(nextAbs)
	return v.inspectFileEntry(nextAbs, nextRel, v.RelPath(dirAbs)), nil
}

// SaveAsTemplate writes a date-free, execution-cleared copy into `templates/`.
func (v *Vault) SaveAsTemplate(relPath, templateName string) (FileEntry, error) {
	abs := v.AbsPath(relPath)
	rawBytes, err := os.ReadFile(abs)
	if err != nil {
		return FileEntry{}, err
	}
	base := strings.TrimSpace(templateName)
	if base == "" {
		base = trimNoteExt(filepath.Base(abs)) + " 模板"
	}
	clean, err := asterdoc.ClearExecutionDataForTemplate(string(rawBytes), base)
	if err != nil {
		return FileEntry{}, err
	}
	// Strip source document id so templates never collide with the originating experiment's id.
	clean = stripFrontmatterIDLine(clean)
	targetDir := v.TemplatesDir()
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return FileEntry{}, err
	}
	targetAbs := v.uniqueNotePath(targetDir, SanitizeFileName(base), ".md")
	if err := asterdoc.WriteFileAtomic(targetAbs, []byte(clean)); err != nil {
		return FileEntry{}, err
	}
	rel := v.RelPath(targetAbs)
	return v.inspectFileEntry(targetAbs, rel, v.RelPath(targetDir)), nil
}

// stripFrontmatterIDLine removes any `id:` key inside the leading YAML frontmatter
// so saved templates never duplicate the originating experiment's unique id.
func stripFrontmatterIDLine(src string) string {
	norm := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return src
	}
	endIdx := strings.Index(norm[4:], "\n---")
	if endIdx < 0 {
		return src
	}
	fmBody := norm[4 : 4+endIdx]
	rest := norm[4+endIdx:]
	lines := strings.Split(fmBody, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		trim := strings.TrimSpace(ln)
		if strings.HasPrefix(trim, "id:") && !strings.HasPrefix(ln, " ") && !strings.HasPrefix(ln, "\t") {
			continue
		}
		kept = append(kept, ln)
	}
	return "---\n" + strings.Join(kept, "\n") + rest
}

// Rename renames a file (updating its title metadata and rewriting vault references) or folder on disk.
func (v *Vault) Rename(relPath, newName string) (string, error) {
	clean := SanitizeFileName(newName)
	if clean == "" {
		return "", fmt.Errorf("名称不能为空")
	}
	oldAbs := v.AbsPath(relPath)
	info, err := os.Stat(oldAbs)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(oldAbs)
	targetName := clean
	if !info.IsDir() {
		oldExt := filepath.Ext(oldAbs)
		if IsNoteFileName(oldAbs) {
			if !IsNoteFileName(clean) {
				targetName += oldExt
			}
		} else if oldExt != "" {
			newExt := filepath.Ext(clean)
			if !strings.EqualFold(newExt, oldExt) && !isGenuineFileExt(newExt) {
				targetName += oldExt
			}
		}
	}
	newAbs := filepath.Join(dir, targetName)
	if strings.EqualFold(oldAbs, newAbs) && oldAbs == newAbs {
		return relPath, nil
	}
	if _, err := os.Stat(newAbs); err == nil && !strings.EqualFold(oldAbs, newAbs) {
		return "", fmt.Errorf("%q 已存在", targetName)
	}
	var movedChildFiles []string
	if info.IsDir() {
		movedChildFiles = v.collectRelativeFilesUnder(oldAbs)
	}
	if err := os.Rename(oldAbs, newAbs); err != nil {
		return "", err
	}
	if !info.IsDir() && IsNoteFileName(newAbs) {
		if raw, rErr := os.ReadFile(newAbs); rErr == nil {
			titleOnly := trimNoteExt(targetName)
			fm, _, hasFM := asterdoc.ScanFrontmatter(string(raw))
			if hasFM {
				updated := asterdoc.SetFrontmatterMetadata(string(raw), titleOnly, fm.ScheduledDate, fm.Stage)
				_ = asterdoc.WriteFileAtomic(newAbs, []byte(updated))
			}
		}
	}
	newRel := v.RelPath(newAbs)
	if info.IsDir() {
		oldPrefix := normalizePinRelPath(relPath)
		newPrefix := normalizePinRelPath(newRel)
		for _, childOldRel := range movedChildFiles {
			if strings.HasPrefix(childOldRel, oldPrefix+"/") {
				childNewRel := newPrefix + childOldRel[len(oldPrefix):]
				_, _ = v.RewriteWikiAndRepeatLinks(childOldRel, childNewRel)
			}
		}
	} else {
		_, _ = v.RewriteWikiAndRepeatLinks(relPath, newRel)
	}
	v.rewritePinnedNotes(relPath, newRel)
	_, _ = v.rewriteHomePinsPrefix(relPath, newRel)
	_, _ = v.RewriteRunDesignPaths(relPath, newRel)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventRename, RelPath: newRel, OldPath: relPath})
	}
	return newRel, nil
}

// Move moves a file or folder into destFolderRel ("" for vault root), rewriting vault references.
func (v *Vault) Move(srcRel, destFolderRel string) (string, error) {
	srcAbs := v.AbsPath(srcRel)
	destDirAbs := v.AbsPath(destFolderRel)
	if err := os.MkdirAll(destDirAbs, 0o755); err != nil {
		return "", err
	}
	if strings.HasPrefix(filepath.Clean(destDirAbs)+string(filepath.Separator), filepath.Clean(srcAbs)+string(filepath.Separator)) {
		return "", fmt.Errorf("不能将文件夹移动到自身子目录")
	}
	info, err := os.Stat(srcAbs)
	if err != nil {
		return "", err
	}
	base := filepath.Base(srcAbs)
	destAbs := filepath.Join(destDirAbs, base)
	if srcAbs == destAbs {
		return srcRel, nil
	}
	if !info.IsDir() && IsNoteFileName(base) {
		if _, statErr := os.Stat(destAbs); statErr == nil {
			stem := trimNoteExt(base)
			destAbs = v.uniqueNotePath(destDirAbs, stem, filepath.Ext(base))
		}
	} else if _, statErr := os.Stat(destAbs); statErr == nil {
		return "", fmt.Errorf("目标目录已存在同名项 %q", base)
	}
	var movedChildFiles []string
	if info.IsDir() {
		movedChildFiles = v.collectRelativeFilesUnder(srcAbs)
	}
	if err := os.Rename(srcAbs, destAbs); err != nil {
		return "", err
	}
	newRel := v.RelPath(destAbs)
	if info.IsDir() {
		oldPrefix := normalizePinRelPath(srcRel)
		newPrefix := normalizePinRelPath(newRel)
		for _, childOldRel := range movedChildFiles {
			if strings.HasPrefix(childOldRel, oldPrefix+"/") {
				childNewRel := newPrefix + childOldRel[len(oldPrefix):]
				_, _ = v.RewriteWikiAndRepeatLinks(childOldRel, childNewRel)
			}
		}
	} else {
		_, _ = v.RewriteWikiAndRepeatLinks(srcRel, newRel)
	}
	v.rewritePinnedNotes(srcRel, newRel)
	_, _ = v.rewriteHomePinsPrefix(srcRel, newRel)
	_, _ = v.RewriteRunDesignPaths(srcRel, newRel)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventRename, RelPath: newRel, OldPath: srcRel})
	}
	return newRel, nil
}

func (v *Vault) collectRelativeFilesUnder(dirAbs string) []string {
	var out []string
	_ = filepath.WalkDir(dirAbs, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dirAbs && IsHiddenVaultFileName(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if IsHiddenVaultFileName(d.Name()) {
			return nil
		}
		if rel := v.RelPath(path); rel != "" {
			out = append(out, rel)
		}
		return nil
	})
	return out
}

// Trash soft-deletes a file or folder into `.asterlab/trash/`.
func (v *Vault) Trash(relPath string) (TrashItem, error) {
	srcAbs := v.AbsPath(relPath)
	if _, err := os.Stat(srcAbs); err != nil {
		return TrashItem{}, err
	}
	stamp := time.Now().Format("20060102-150405")
	trashName := fmt.Sprintf("%s_%s", stamp, filepath.Base(srcAbs))
	destAbs := v.systemPath(TrashDirName, trashName)
	for n := 2; ; n++ {
		if _, err := os.Stat(destAbs); os.IsNotExist(err) {
			break
		}
		trashName = fmt.Sprintf("%s_%d_%s", stamp, n, filepath.Base(srcAbs))
		destAbs = v.systemPath(TrashDirName, trashName)
	}
	if err := os.Rename(srcAbs, destAbs); err != nil {
		return TrashItem{}, err
	}
	item := TrashItem{TrashName: trashName, OrigRel: relPath, DeletedAt: time.Now()}
	_ = v.appendTrashMeta(item)
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventDelete, RelPath: relPath})
	}
	return item, nil
}

// RestoreFromTrash moves a soft-deleted item back to its original location.
func (v *Vault) RestoreFromTrash(trashName string) (string, error) {
	items := v.listTrashMeta()
	var target *TrashItem
	var remaining []TrashItem
	for i := range items {
		if items[i].TrashName == trashName {
			cp := items[i]
			target = &cp
		} else {
			remaining = append(remaining, items[i])
		}
	}
	trashAbs := v.systemPath(TrashDirName, trashName)
	if _, err := os.Stat(trashAbs); err != nil {
		return "", err
	}
	origRel := strings.TrimPrefix(trashName, strings.SplitN(trashName, "_", 2)[0]+"_")
	if target != nil && target.OrigRel != "" {
		origRel = target.OrigRel
	}
	origAbs := v.AbsPath(origRel)
	_ = os.MkdirAll(filepath.Dir(origAbs), 0o755)
	if err := os.Rename(trashAbs, origAbs); err != nil {
		return "", err
	}
	_ = v.saveTrashMeta(remaining)
	restoredRel := v.RelPath(origAbs)
	if target != nil && target.OrigRel != "" && normalizePinRelPath(target.OrigRel) != normalizePinRelPath(restoredRel) {
		_, _ = v.rewriteHomePinsPrefix(target.OrigRel, restoredRel)
	}
	if v.Events != nil {
		v.Events.Emit(VaultEvent{Kind: EventCreate, RelPath: restoredRel})
	}
	return restoredRel, nil
}

// ListTrash returns all recorded soft-deleted items in `.asterlab/trash/`, newest first.
func (v *Vault) ListTrash() []TrashItem {
	items := v.listTrashMeta()
	out := make([]TrashItem, 0, len(items))
	for _, it := range items {
		if _, err := os.Stat(v.systemPath(TrashDirName, it.TrashName)); err == nil {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].DeletedAt.After(out[j].DeletedAt)
	})
	return out
}

func (v *Vault) listTrashMeta() []TrashItem {
	data, err := os.ReadFile(v.systemPath(TrashMetaFile))
	if err != nil {
		return nil
	}
	var out []TrashItem
	_ = json.Unmarshal(data, &out)
	return out
}

func (v *Vault) saveTrashMeta(items []TrashItem) error {
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(v.systemPath(TrashMetaFile), data)
}

func (v *Vault) appendTrashMeta(item TrashItem) error {
	items := v.listTrashMeta()
	items = append(items, item)
	return v.saveTrashMeta(items)
}

// ImportAssetBytes stores pasted/dropped image or document bytes into `<Vault>/assets/`
// using a 16-hex (64-bit) content hash suffix with full SHA-256 collision verification,
// falling back to a full 64-hex SHA-256 filename on prefix collision so two distinct files
// never collide or reuse wrong bytes. Returns a vault-relative `./assets/<file>` ref.
func (v *Vault) ImportAssetBytes(data []byte, origName string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("空资源内容")
	}
	if err := os.MkdirAll(v.AssetsDir(), 0o755); err != nil {
		return "", err
	}
	baseOrig := filepath.Base(strings.TrimSpace(origName))
	rawExt := filepath.Ext(baseOrig)
	ext := ".png"
	stemRaw := baseOrig
	if isGenuineFileExt(rawExt) {
		ext = strings.ToLower(rawExt)
		stemRaw = strings.TrimSuffix(baseOrig, rawExt)
	}
	stem := SanitizeFileName(stemRaw)
	if stem == "" {
		stem = "figure"
	}
	sum := sha256.Sum256(data)
	shortHash := hex.EncodeToString(sum[:8])
	fileName := fmt.Sprintf("%s_%s%s", stem, shortHash, ext)
	dest := filepath.Join(v.AssetsDir(), fileName)

	existing, err := os.ReadFile(dest)
	if err == nil {
		if sha256.Sum256(existing) == sum && bytes.Equal(existing, data) {
			return "./" + AssetsDirName + "/" + fileName, nil
		}
		fileName, dest, err = v.resolveFullHashAssetDest(stem, ext, sum, data)
		if err != nil {
			return "", err
		}
		if fileName == "" {
			return "", fmt.Errorf("asset hash resolution failed")
		}
		if _, statErr := os.Stat(dest); statErr == nil {
			return "./" + AssetsDirName + "/" + fileName, nil
		}
	} else if !os.IsNotExist(err) {
		if _, statErr := os.Stat(dest); statErr == nil {
			fileName, dest, err = v.resolveFullHashAssetDest(stem, ext, sum, data)
			if err != nil {
				return "", err
			}
			if _, st2 := os.Stat(dest); st2 == nil {
				return "./" + AssetsDirName + "/" + fileName, nil
			}
		} else {
			return "", err
		}
	}

	if err := asterdoc.WriteFileAtomic(dest, data); err != nil {
		return "", err
	}
	return "./" + AssetsDirName + "/" + fileName, nil
}

func (v *Vault) resolveFullHashAssetDest(stem, ext string, sum [sha256.Size]byte, data []byte) (string, string, error) {
	fullHash := hex.EncodeToString(sum[:])
	fileName := fmt.Sprintf("%s_%s%s", stem, fullHash, ext)
	dest := filepath.Join(v.AssetsDir(), fileName)
	if existing, err := os.ReadFile(dest); err == nil {
		if sha256.Sum256(existing) == sum && bytes.Equal(existing, data) {
			return fileName, dest, nil
		}
		return "", "", fmt.Errorf("asset full sha256 collision at %s", fileName)
	} else if !os.IsNotExist(err) {
		return "", "", err
	}
	return fileName, dest, nil
}

// ImportAssetFile copies an external local file into `<Vault>/assets/`.
func (v *Vault) ImportAssetFile(srcPath string) (string, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	return v.ImportAssetBytes(data, filepath.Base(srcPath))
}

// UpdateFileDate updates a `.md` file's date metadata on disk.
func (v *Vault) UpdateFileDate(relPath, dateYMD string) error {
	abs := v.AbsPath(relPath)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	fe := v.inspectFileEntry(abs, relPath, v.RelPath(filepath.Dir(abs)))
	updated := asterdoc.SetFrontmatterMetadata(string(raw), fe.Title, dateYMD, fe.Status)
	return asterdoc.WriteFileAtomic(abs, []byte(updated))
}

func (v *Vault) uniqueNotePath(dirAbs, baseStem, ext string) string {
	stem := SanitizeFileName(baseStem)
	if stem == "" {
		stem = "未命名笔记"
	}
	if ext == "" {
		ext = ".md"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	cand := filepath.Join(dirAbs, stem+ext)
	if _, err := os.Stat(cand); os.IsNotExist(err) {
		return cand
	}
	for n := 2; ; n++ {
		c := filepath.Join(dirAbs, stem+" "+strconv.Itoa(n)+ext)
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
}

// SanitizeFileName strips OS-forbidden filename characters while keeping CJK and spaces.
func SanitizeFileName(name string) string {
	s := strings.TrimSpace(name)
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_",
		"/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
		"\r", "", "\n", "", "\t", " ",
	)
	s = replacer.Replace(s)
	s = strings.Trim(s, ". ")
	return s
}

// NormalizeFolderPath validates and normalizes a vault-relative folder path using '/' separators.
// Empty string or "/" resolves to "" (vault root). Single names create root folders; nested "a/b"
// paths create nested subfolders. Rejects traversal ("..", "."), empty segments, and system roots.
func NormalizeFolderPath(raw string) (string, error) {
	norm := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	norm = strings.Trim(norm, "/")
	if norm == "" {
		return "", nil
	}
	parts := strings.Split(norm, "/")
	cleaned := make([]string, 0, len(parts))
	for i, part := range parts {
		seg := strings.TrimSpace(part)
		if seg == "" {
			return "", fmt.Errorf("文件夹路径包含空目录名")
		}
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("文件夹路径不能包含 . 或 ..")
		}
		if i == 0 && (strings.EqualFold(seg, SystemDirName) || strings.EqualFold(seg, AssetsDirName) || strings.EqualFold(seg, TemplatesDirName)) {
			return "", fmt.Errorf("不能使用系统保留目录 %q", seg)
		}
		sanitized := SanitizeFileName(seg)
		if sanitized == "" {
			return "", fmt.Errorf("文件夹名称 %q 包含无效字符", seg)
		}
		if i == 0 && (strings.EqualFold(sanitized, SystemDirName) || strings.EqualFold(sanitized, AssetsDirName) || strings.EqualFold(sanitized, TemplatesDirName)) {
			return "", fmt.Errorf("不能使用系统保留目录 %q", sanitized)
		}
		cleaned = append(cleaned, sanitized)
	}
	return strings.Join(cleaned, "/"), nil
}

// MigrateLegacyExperiments safely imports any existing `legacyDataDir/experiments/*/experiment.md`
// into the vault once, flattening legacy exec/record sections into single-source `.md`.
func (v *Vault) MigrateLegacyExperiments(legacyDataDir string) (int, error) {
	if strings.TrimSpace(legacyDataDir) == "" {
		return 0, nil
	}
	marker := v.systemPath("migrated_legacy.flag")
	if _, err := os.Stat(marker); err == nil {
		return 0, nil
	}
	expRoot := filepath.Join(legacyDataDir, "experiments")
	entries, err := os.ReadDir(expRoot)
	if err != nil {
		return 0, nil
	}
	migrated := 0
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		srcFile := filepath.Join(expRoot, de.Name(), "experiment.md")
		rawBytes, rErr := os.ReadFile(srcFile)
		if rErr != nil {
			continue
		}
		// Copy any local ./assets/* into vault/assets/
		legacyAssets := filepath.Join(expRoot, de.Name(), "assets")
		if assetEntries, aErr := os.ReadDir(legacyAssets); aErr == nil {
			for _, ae := range assetEntries {
				if !ae.IsDir() {
					_, _ = v.ImportAssetFile(filepath.Join(legacyAssets, ae.Name()))
				}
			}
		}
		flat, fErr := asterdoc.FlattenEnvelopeToSingleSource(string(rawBytes))
		if fErr != nil {
			flat = string(rawBytes)
		}
		meta := asterdoc.InspectExperiment(flat, nil)
		title := meta.Title
		if fm, _, ok := asterdoc.ScanFrontmatter(flat); ok && strings.TrimSpace(fm.Title) != "" {
			title = fm.Title
		}
		if strings.TrimSpace(title) == "" {
			title = de.Name()
		}
		target := v.uniqueNotePath(v.Root, SanitizeFileName(title), ".md")
		if wErr := asterdoc.WriteFileAtomic(target, []byte(flat)); wErr == nil {
			migrated++
		}
	}
	_ = asterdoc.WriteFileAtomic(marker, []byte(time.Now().Format(time.RFC3339)))
	return migrated, nil
}
