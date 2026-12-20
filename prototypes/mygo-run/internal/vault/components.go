package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"

	"asterlab-mygo-prototype/internal/asterdoc"
)

// ComponentsDirName is the syncable Vault directory under `.asterlab/` holding
// user-authored custom ComponentDef JSON files (kept completely separate from
// machine-local `local.json` and document starter `templates/*.asterml`).
const ComponentsDirName = "components"

// ComponentsDir returns the Vault's `.asterlab/components` directory path.
func (v *Vault) ComponentsDir() string {
	return v.systemPath(ComponentsDirName)
}

func validateComponentID(id string) error {
	if !ir.IsValidID(id) {
		return fmt.Errorf("invalid custom component id %q", id)
	}
	if strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("invalid custom component id %q: path separator or traversal not allowed", id)
	}
	return nil
}

func rejectSymlink(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink path %q", path)
	}
	return nil
}

func resolveComponentPath(baseDir, id string) (string, error) {
	if err := validateComponentID(id); err != nil {
		return "", err
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	if err := rejectSymlink(absBase); err != nil {
		return "", err
	}
	target := filepath.Join(absBase, id+".json")
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.ContainsAny(rel, `/\`) {
		return "", fmt.Errorf("component path escapes store directory for id %q", id)
	}
	if err := rejectSymlink(absTarget); err != nil {
		return "", err
	}
	return absTarget, nil
}

func normalizeAndValidateCustomDef(def *ir.ComponentDef) (*ir.ComponentDef, error) {
	if def == nil {
		return nil, errors.New("custom component definition is nil")
	}
	if err := validateComponentID(def.ID); err != nil {
		return nil, err
	}
	cp := def.Clone()
	switch cp.Origin {
	case "", ir.OriginCustom:
		cp.Origin = ir.OriginCustom
	case ir.OriginBuiltin:
		return nil, fmt.Errorf("cannot save builtin component %q as custom component", cp.ID)
	default:
		return nil, fmt.Errorf("custom component %q must have origin %q, got %q", cp.ID, ir.OriginCustom, cp.Origin)
	}
	if cp.Version <= 0 {
		cp.Version = 1
	}
	if !cp.Tier.Valid() {
		cp.Tier = ir.TierL3
	}

	reg := registry.DefaultRegistry()
	if existing, ok := reg.Get(cp.ID); ok && existing.Origin == ir.OriginBuiltin {
		return nil, fmt.Errorf("custom component id %q collides with builtin component", cp.ID)
	}
	if cp.BaseL3Ref != "" {
		base, ok := reg.Get(cp.BaseL3Ref)
		if !ok {
			return nil, fmt.Errorf("base L3 component %q not found for custom component %q", cp.BaseL3Ref, cp.ID)
		}
		cp.BaseL3Ref = base.ID
		if err := ir.ValidateCustomDefAgainstBase(cp, base); err != nil {
			return nil, err
		}
	}
	return cp, nil
}

func readComponentFile(path, expectID string) (*ir.ComponentDef, error) {
	if err := rejectSymlink(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var def ir.ComponentDef
	if err := json.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("parse custom component %q: %w", path, err)
	}
	if err := validateComponentID(def.ID); err != nil {
		return nil, err
	}
	if expectID != "" && def.ID != expectID {
		return nil, fmt.Errorf("custom component id mismatch: file %q contains id %q", expectID, def.ID)
	}
	if def.Origin == "" {
		def.Origin = ir.OriginCustom
	} else if def.Origin != ir.OriginCustom {
		return nil, fmt.Errorf("custom component %q has invalid origin %q", def.ID, def.Origin)
	}
	if def.Version <= 0 {
		def.Version = 1
	}
	return &def, nil
}

func saveComponentToDir(baseDir string, def *ir.ComponentDef) error {
	cp, err := normalizeAndValidateCustomDef(def)
	if err != nil {
		return err
	}
	if err := rejectSymlink(baseDir); err != nil {
		return err
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return err
	}
	target, err := resolveComponentPath(baseDir, cp.ID)
	if err != nil {
		return err
	}
	// Auto-bump Version strictly on overwrite so snapshot-by-default instances can detect updates.
	if _, statErr := os.Lstat(target); statErr == nil {
		if prev, prevErr := readComponentFile(target, cp.ID); prevErr == nil && prev.Version >= cp.Version {
			cp.Version = prev.Version + 1
		}
	}
	raw, err := cp.CanonicalJSON()
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(target, raw)
}

func listComponentsInDir(baseDir string) ([]*ir.ComponentDef, error) {
	if err := rejectSymlink(baseDir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]*ir.ComponentDef, 0, len(entries))
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".json") {
			continue
		}
		if de.Type()&os.ModeSymlink != 0 {
			continue
		}
		id := strings.TrimSuffix(de.Name(), ".json")
		p, err := resolveComponentPath(baseDir, id)
		if err != nil {
			continue
		}
		def, err := readComponentFile(p, id)
		if err != nil {
			continue
		}
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// SaveCustomComponent persists a canonical custom ComponentDef under `.asterlab/components/<id>.json`.
// It auto-bumps Version on overwrite and validates against registry.DefaultRegistry() when BaseL3Ref is set.
func (v *Vault) SaveCustomComponent(def *ir.ComponentDef) error {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return errors.New("vault is not initialized")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()
	if err := rejectSymlink(v.systemPath()); err != nil {
		return err
	}
	if err := saveComponentToDir(v.ComponentsDir(), def); err != nil {
		return err
	}
	return nil
}

// LoadCustomComponent loads a persisted custom ComponentDef by ID from `.asterlab/components/<id>.json`.
func (v *Vault) LoadCustomComponent(id string) (*ir.ComponentDef, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault is not initialized")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()
	if err := rejectSymlink(v.systemPath()); err != nil {
		return nil, err
	}
	p, err := resolveComponentPath(v.ComponentsDir(), id)
	if err != nil {
		return nil, err
	}
	return readComponentFile(p, id)
}

// ListCustomComponents returns all valid custom ComponentDefs stored in `.asterlab/components/`,
// sorted deterministically by ID. Missing store directories return an empty slice with nil error.
func (v *Vault) ListCustomComponents() ([]*ir.ComponentDef, error) {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return nil, errors.New("vault is not initialized")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()
	if err := rejectSymlink(v.systemPath()); err != nil {
		return nil, err
	}
	return listComponentsInDir(v.ComponentsDir())
}

// DeleteCustomComponent removes `.asterlab/components/<id>.json` after strict ID and symlink checks.
func (v *Vault) DeleteCustomComponent(id string) error {
	if v == nil || strings.TrimSpace(v.Root) == "" {
		return errors.New("vault is not initialized")
	}
	v.localMu.Lock()
	defer v.localMu.Unlock()
	if err := rejectSymlink(v.systemPath()); err != nil {
		return err
	}
	p, err := resolveComponentPath(v.ComponentsDir(), id)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

func globalComponentsDir() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(cfgDir) == "" {
		if err == nil {
			err = errors.New("user config directory is unavailable")
		}
		return "", err
	}
	return filepath.Join(cfgDir, "AsterLab", ComponentsDirName), nil
}

// ExportGlobalComponent writes a copy of def into the OS user config library
// (`os.UserConfigDir()/AsterLab/components/<id>.json`). Vault operations never depend on it.
func ExportGlobalComponent(def *ir.ComponentDef) error {
	dir, err := globalComponentsDir()
	if err != nil {
		return err
	}
	return saveComponentToDir(dir, def)
}

// ListGlobalComponents returns custom ComponentDefs stored under
// `os.UserConfigDir()/AsterLab/components/`. If the OS config directory is
// unavailable, it returns (nil, nil) so Vault operations never fail.
func ListGlobalComponents() ([]*ir.ComponentDef, error) {
	dir, err := globalComponentsDir()
	if err != nil {
		return nil, nil
	}
	return listComponentsInDir(dir)
}
