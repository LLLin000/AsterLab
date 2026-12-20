package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
)

func TestVaultCustomComponentCRUDAndVersionBump(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	// Empty store returns empty list without error.
	list, err := v.ListCustomComponents()
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list, got len=%d err=%v", len(list), err)
	}

	def := &ir.ComponentDef{
		ID:       "my_elisa_card",
		Title:    "ELISA 定量卡",
		Tier:     ir.TierL3,
		Origin:   ir.OriginCustom,
		Category: "assay",
		PropsSchema: []ir.PropSpec{
			{Name: "wavelength_nm", Label: "波长", Type: "number", Unit: "nm", Default: 450.0, Mutability: ir.MutabilityParamEditable},
		},
	}
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("SaveCustomComponent v1: %v", err)
	}

	// Verify file lives strictly under .asterlab/components/<id>.json (not local.json or templates/).
	wantPath := filepath.Join(v.Root, SystemDirName, ComponentsDirName, "my_elisa_card.json")
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("expected component file at %s: %v", wantPath, err)
	}
	if _, err := os.Stat(filepath.Join(v.Root, TemplatesDirName, "my_elisa_card.json")); !os.IsNotExist(err) {
		t.Fatalf("component must not be saved under templates/")
	}

	got1, err := v.LoadCustomComponent("my_elisa_card")
	if err != nil {
		t.Fatalf("LoadCustomComponent v1: %v", err)
	}
	if got1.Version != 1 || got1.Origin != ir.OriginCustom || got1.Title != "ELISA 定量卡" {
		t.Fatalf("unexpected loaded v1: %+v", got1)
	}

	// Overwrite auto-bumps version to 2.
	def.Title = "ELISA 定量卡 v2"
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("SaveCustomComponent v2: %v", err)
	}
	got2, err := v.LoadCustomComponent("my_elisa_card")
	if err != nil {
		t.Fatalf("LoadCustomComponent v2: %v", err)
	}
	if got2.Version != 2 || got2.Title != "ELISA 定量卡 v2" {
		t.Fatalf("expected auto-bumped version 2, got %+v", got2)
	}

	// Save a second component and confirm deterministic ID sorting.
	if err := v.SaveCustomComponent(&ir.ComponentDef{
		ID:    "alpha_note",
		Title: "Alpha Card",
	}); err != nil {
		t.Fatalf("SaveCustomComponent alpha_note: %v", err)
	}
	all, err := v.ListCustomComponents()
	if err != nil {
		t.Fatalf("ListCustomComponents: %v", err)
	}
	if len(all) != 2 || all[0].ID != "alpha_note" || all[1].ID != "my_elisa_card" {
		t.Fatalf("unexpected list order: %+v", all)
	}

	// Delete removes the file.
	if err := v.DeleteCustomComponent("alpha_note"); err != nil {
		t.Fatalf("DeleteCustomComponent: %v", err)
	}
	if _, err := v.LoadCustomComponent("alpha_note"); !os.IsNotExist(err) {
		t.Fatalf("expected deleted component to be missing, got err=%v", err)
	}
}

func TestVaultCustomComponentValidationAndSecurity(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	// Reject traversal & invalid IDs.
	for _, badID := range []string{"", "../evil", "..\\evil", "a/b", "a..b", ".hidden", "1bad", "bad name"} {
		if err := v.SaveCustomComponent(&ir.ComponentDef{ID: badID, Title: "bad"}); err == nil {
			t.Errorf("expected SaveCustomComponent to reject id %q", badID)
		}
		if _, err := v.LoadCustomComponent(badID); err == nil {
			t.Errorf("expected LoadCustomComponent to reject id %q", badID)
		}
		if err := v.DeleteCustomComponent(badID); err == nil {
			t.Errorf("expected DeleteCustomComponent to reject id %q", badID)
		}
	}

	// Reject builtin origin and builtin ID collision.
	if err := v.SaveCustomComponent(&ir.ComponentDef{ID: "my_custom_x", Title: "x", Origin: ir.OriginBuiltin}); err == nil {
		t.Fatal("expected SaveCustomComponent to reject OriginBuiltin")
	}
	if err := v.SaveCustomComponent(&ir.ComponentDef{ID: "plate", Title: "override plate", Origin: ir.OriginCustom}); err == nil {
		t.Fatal("expected SaveCustomComponent to reject colliding builtin id")
	}

	// Validate BaseL3Ref against registry.DefaultRegistry().
	if err := v.SaveCustomComponent(&ir.ComponentDef{ID: "bad_base_ref", Title: "bad", BaseL3Ref: "nonexistent_l3_mod"}); err == nil {
		t.Fatal("expected SaveCustomComponent to reject unknown BaseL3Ref")
	}

	fork, err := registry.DefaultRegistry().ForkFromL3("plate", "custom_lab_plate", "实验室定制孔板", []ir.SlotSpec{
		{Name: "notes_slot", Label: "附加说明"},
	})
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	if err := v.SaveCustomComponent(fork); err != nil {
		t.Fatalf("SaveCustomComponent valid fork: %v", err)
	}

	// Reject dropping BaseL3Ref locked constraints if modified.
	if len(fork.LockedFields) > 0 {
		broken := fork.Clone()
		broken.LockedFields = nil
		if err := v.SaveCustomComponent(broken); err == nil {
			t.Fatal("expected SaveCustomComponent to reject custom wrapper that drops base locked fields")
		}
	}

	// Reject symlink target file (best effort on Windows when symlink privilege is unavailable).
	compDir := v.ComponentsDir()
	if err := os.MkdirAll(compDir, 0o755); err != nil {
		t.Fatalf("mkdir components: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(outside, []byte(`{"id":"sym_test","origin":"custom","version":1}`), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	symPath := filepath.Join(compDir, "sym_test.json")
	if err := os.Symlink(outside, symPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable in this Windows environment: %v", err)
		}
		t.Fatalf("create symlink: %v", err)
	}
	if _, err := v.LoadCustomComponent("sym_test"); err == nil {
		t.Fatal("expected LoadCustomComponent to reject symlink file")
	}
	if err := v.SaveCustomComponent(&ir.ComponentDef{ID: "sym_test", Title: "overwrite"}); err == nil {
		t.Fatal("expected SaveCustomComponent to reject symlink target")
	}
	if list, err := v.ListCustomComponents(); err != nil {
		t.Fatalf("ListCustomComponents should skip symlink without failing: %v", err)
	} else {
		for _, item := range list {
			if item.ID == "sym_test" {
				t.Fatal("expected symlink file to be excluded from ListCustomComponents")
			}
		}
	}
}

func TestGlobalComponentsHelpers(t *testing.T) {
	// Redirect OS config dir using platform-appropriate env var to keep test isolated.
	tmpCfg := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", tmpCfg)
	case "darwin":
		t.Setenv("HOME", tmpCfg)
	default:
		t.Setenv("XDG_CONFIG_HOME", tmpCfg)
	}
	def := &ir.ComponentDef{
		ID:     "global_shared_card",
		Title:  "全局共享组件",
		Tier:   ir.TierL3,
		Origin: ir.OriginCustom,
	}
	if err := ExportGlobalComponent(def); err != nil {
		t.Fatalf("ExportGlobalComponent: %v", err)
	}
	items, err := ListGlobalComponents()
	if err != nil {
		t.Fatalf("ListGlobalComponents: %v", err)
	}
	if len(items) != 1 || items[0].ID != "global_shared_card" {
		t.Fatalf("unexpected global components: %+v", items)
	}
}
