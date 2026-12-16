package nousadapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
)

const testDocSource = "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-test\ntitle: Test\n---\n\n```step\nid: s1\ntitle: Incubation\n```\n"

func setupProvider(t *testing.T) (DocProvider, string, *string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "exp.asterml")
	if err := os.WriteFile(path, []byte(testDocSource), 0o644); err != nil {
		t.Fatal(err)
	}
	var committed string
	var p DocProvider
	p = DocProvider{
		Path:      func() string { return path },
		Source:    func() string { return testDocSource },
		VaultRoot: func() string { return dir },
		OnCommitted: func(newSource string) {
			committed = newSource
			// Simulate the editor reloading from the committed source.
			p.Source = func() string { return newSource }
		},
	}
	return p, path, &committed
}

func TestAdapterInspectEvalPreviewCommit(t *testing.T) {
	p, path, committed := setupProvider(t)
	h := NewHost(p)

	if got := h.Docs.Path(); got != path {
		t.Fatalf("Path = %q, want %q", got, path)
	}
	if h.Docs.Dirty() || h.Docs.ModeLab() {
		t.Fatal("expected clean, non-lab document")
	}
	hash := h.Docs.DiskHash()
	if hash == "" || hash != tx.SHA256Hex([]byte(testDocSource)) {
		t.Fatalf("DiskHash = %q", hash)
	}

	obj, err := h.Docs.Inspect("asterml://current/objects")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !strings.Contains(obj, "astercore") {
		t.Fatalf("Inspect output missing astercore tag: %s", obj)
	}

	res, err := h.Compute.Eval("4.5 mL - 22.5 uL", nil, "uL")
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if res.Formatted != "4477.5 uL" {
		t.Fatalf("Eval = %+v, want 4477.5 uL", res)
	}

	lines := strings.Split(testDocSource, "\n")
	anchor := tx.HashlineTag(6, lines[5]) // line 6 is empty; use title line below instead
	_ = anchor
	titleIdx := 4 // 0-based: title line is line 5
	ops := []tx.EditOp{{Anchor: tx.HashlineTag(titleIdx+1, lines[titleIdx]), Replacement: "title: Updated"}}

	diff, err := h.Docs.PreviewEdit(hash, ops)
	if err != nil {
		t.Fatalf("PreviewEdit: %v", err)
	}
	if !strings.Contains(diff, "title: Updated") {
		t.Fatalf("PreviewEdit diff missing replacement:\n%s", diff)
	}

	commitRes, err := h.Docs.CommitEdit(hash, "test-key-1", ops)
	if err != nil {
		t.Fatalf("CommitEdit: %v", err)
	}
	if commitRes.WritesCount != 1 || commitRes.NewHash == "" {
		t.Fatalf("CommitEdit result = %+v", commitRes)
	}
	if *committed == "" || !strings.Contains(*committed, "title: Updated") {
		t.Fatalf("OnCommitted source = %q", *committed)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != *committed {
		t.Fatal("on-disk source differs from OnCommitted source")
	}
	// Idempotent dedup: same key returns without a second write.
	dedup, err := h.Docs.CommitEdit(hash, "test-key-1", ops)
	if err != nil {
		t.Fatalf("CommitEdit dedup: %v", err)
	}
	if !dedup.Deduplicated || dedup.WritesCount != 0 {
		t.Fatalf("dedup result = %+v", dedup)
	}
}

func TestAdapterCommitRejectsDirtyAndModeLab(t *testing.T) {
	p, _, _ := setupProvider(t)
	dirty, lab := true, false
	p.Dirty = func() bool { return dirty }
	p.ModeLab = func() bool { return lab }
	h := NewHost(p)
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-dirty", nil); err == nil || !strings.Contains(err.Error(), tx.ErrUnsavedDraft.Error()) {
		t.Fatalf("dirty commit err = %v, want ErrUnsavedDraft", err)
	}

	dirty, lab = false, true
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-lab", nil); err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("ModeLab commit err = %v, want ErrModeLabShield", err)
	}
}

func TestAdapterWorkspaceReadsAndInProcessAsterCmd(t *testing.T) {
	p, _, committed := setupProvider(t)
	today := time.Now().Format("2006-01-02")
	p.CalendarEvents = func() []CalendarEntry {
		return []CalendarEntry{
			{ID: "ev1", Domain: "experiment", Kind: "exp_planned", DateYMD: today, Title: "IF Staining"},
		}
	}
	p.PantryItems = func() []PantryEntry {
		return []PantryEntry{
			{ID: "r1", Name: "Anti-CD31", Location: "-20C", Status: "expired", ExpiresOn: "2026-01-01"},
			{ID: "r2", Name: "PBS", Location: "RT", Status: "opened"},
		}
	}
	p.MatchedReagents = func() []PantryEntry {
		return []PantryEntry{{ID: "r1", Name: "Anti-CD31", Status: "expired"}}
	}
	p.ActiveTimers = func() []TimerEntry {
		return []TimerEntry{{Source: "bench", ID: "t1", Title: "Incubation", Status: "running", RemainingSec: 300}}
	}
	p.VaultFiles = func() []VaultFileEntry {
		return []VaultFileEntry{{RelPath: "exp.asterml", Title: "Test", Date: today}}
	}

	h := NewHost(p)
	if h.Workspace == nil {
		t.Fatal("expected non-nil WorkspaceHost")
	}

	for uri, want := range map[string]string{
		"calendar://today":            "IF Staining",
		"calendar://upcoming":         "IF Staining",
		"pantry://expired":            "Anti-CD31",
		"pantry://matched":            "Anti-CD31",
		"timer://active":              "Incubation",
		"vault://index":               "exp.asterml",
		"cmd://list":                  "group.create",
		"cmd://describe/group.create": "name",
	} {
		got, err := h.Workspace.ReadWorkspace(uri, "", 0, 0)
		if err != nil {
			t.Fatalf("ReadWorkspace(%s): %v", uri, err)
		}
		if !strings.Contains(got, want) {
			t.Fatalf("ReadWorkspace(%s) missing %q:\n%s", uri, want, got)
		}
	}

	ops := []tx.EditOp{
		{CommandID: "group.create", ClientRef: "g1", Args: map[string]any{"name": "Treat", "color": "teal"}},
		{CommandID: "plate.create", ClientRef: "p1", Args: map[string]any{"title": "96-well", "format": 96}},
	}
	diff, err := h.Docs.PreviewEdit(h.Docs.DiskHash(), ops)
	if err != nil {
		t.Fatalf("PreviewEdit astercmd: %v", err)
	}
	if !strings.Contains(diff, "Treat") || !strings.Contains(diff, "96-well") {
		t.Fatalf("unexpected diff:\n%s", diff)
	}
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "adapter-cmd-1", ops); err != nil {
		t.Fatalf("CommitEdit astercmd: %v", err)
	}
	if !strings.Contains(*committed, "Treat") {
		t.Fatalf("OnCommitted missing Treat:\n%s", *committed)
	}

	// ModeLab allows doc.append_note while blocking group.create
	p.ModeLab = func() bool { return true }
	hLab := NewHost(p)
	if _, err := hLab.Docs.PreviewEdit(hLab.Docs.DiskHash(), []tx.EditOp{{CommandID: "doc.append_note", Args: map[string]any{"text": "Lab note"}}}); err != nil {
		t.Fatalf("ModeLab AllowInLab failed: %v", err)
	}
	if _, err := hLab.Docs.PreviewEdit(hLab.Docs.DiskHash(), []tx.EditOp{{CommandID: "group.create", Args: map[string]any{"name": "X"}}}); err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("ModeLab expected ErrModeLabShield for group.create, got %v", err)
	}
}

var _ host.DocumentHost = (*adapter)(nil)
var _ host.WorkspaceHost = (*adapter)(nil)

func TestAdapterLiveDocDiskHashUndoAndModeLabInsertShield(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	path := filepath.Join(dir, "exp.asterml")
	if err := os.WriteFile(path, []byte(testDocSource), 0o644); err != nil {
		t.Fatal(err)
	}
	ds := vault.NewDocStore(v)
	ld, err := ds.Open("exp.asterml")
	if err != nil {
		t.Fatalf("DocStore.Open: %v", err)
	}

	// Simulate an unpersisted syntax-broken buffer draft: DiskHash must still match on-disk bytes!
	ld.ApplySourceDraft(testDocSource + "\n```asterlab\nkind: [broken\n")
	if !ld.Dirty {
		t.Fatal("expected ld.Dirty=true when draft has ParseErr")
	}
	modeLab := false
	committedCalls := 0
	alwaysAsk := false
	activeSel := "plate-main"
	p := DocProvider{
		Path:            func() string { return ld.AbsPath },
		Source:          func() string { return ld.Source },
		Dirty:           func() bool { return ld.Dirty },
		ModeLab:         func() bool { return modeLab },
		VaultRoot:       func() string { return dir },
		LiveDoc:         func() *vault.LiveDocument { return ld },
		AlwaysAskEdit:   func() bool { return alwaysAsk },
		ActiveSelection: func() string { return activeSel },
		OnCommitted: func(newSource string) {
			committedCalls++
			// Real main.go calls ld.ApplyEdit(newSource): since ReloadIfExternalChanged already
			// updated ld.Source to newSource, ld.ApplyEdit(newSource) is a zero-write no-op!
			_ = ld.ApplyEdit(newSource)
		},
	}
	h := NewHost(p)
	if got, want := h.Docs.DiskHash(), tx.SHA256Hex([]byte(testDocSource)); got != want {
		t.Fatalf("DiskHash must hash on-disk bytes even with dirty buffer: got=%s want=%s", got, want)
	}
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-real-dirty", []tx.EditOp{{CommandID: "doc.append_note", Args: map[string]any{"text": "x"}}}); err == nil || !strings.Contains(err.Error(), tx.ErrUnsavedDraft.Error()) {
		t.Fatalf("expected ErrUnsavedDraft when buffer truly diverges from disk, got %v", err)
	}

	// Restore valid buffer == disk while forcing ld.Dirty=true: no spurious ErrUnsavedDraft!
	if err := ld.ApplyEdit(testDocSource); err != nil {
		t.Fatal(err)
	}
	ld.Dirty = true
	if h.Docs.Dirty() {
		t.Fatal("expected Dirty()=false when buffer matches disk bytes")
	}

	ops := []tx.EditOp{{CommandID: "group.create", Args: map[string]any{"name": "AI Group", "role": "treatment"}}}
	commitRes, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-clean-undo", ops)
	if err != nil {
		t.Fatalf("CommitEdit failed: %v", err)
	}
	if commitRes.WritesCount != 1 || committedCalls != 1 {
		t.Fatalf("expected WritesCount=1 and committedCalls=1, got writes=%d calls=%d", commitRes.WritesCount, committedCalls)
	}
	if ld.Dirty || !ld.CanUndo() || !strings.Contains(ld.Source, "AI Group") {
		t.Fatalf("expected LiveDocument synced cleanly with Undo snapshot (dirty=%v canUndo=%v)", ld.Dirty, ld.CanUndo())
	}

	// Deduplicated replay must NOT trigger OnCommitted again.
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-clean-undo", ops); err != nil {
		t.Fatalf("CommitEdit dedup failed: %v", err)
	}
	if committedCalls != 1 {
		t.Fatalf("expected OnCommitted not to fire on dedup, got %d", committedCalls)
	}

	// Undo restores pre-AI source and RefreshContext detects UserUndidAI.
	if !ld.Undo() {
		t.Fatal("expected ld.Undo() to succeed after AI commit")
	}
	if strings.Contains(ld.Source, "AI Group") {
		t.Fatalf("expected Undo to revert AI Group:\n%s", ld.Source)
	}
	notice, err := h.Docs.RefreshContext()
	if err != nil || !notice.UserUndidAI {
		t.Fatalf("expected UserUndidAI notice after Undo, got notice=%+v err=%v", notice, err)
	}

	// Controller initialization: ACINLRouter + AlwaysAskEdit + ActiveSelection + ModeLab InsertAsterML shield.
	store := nousui.NewChatStore()
	ctrl := NewLiveControllerWithOptions(p, store, nil, LiveControllerOptions{AlwaysAskEdit: &alwaysAsk})
	defer ctrl.Close()
	if store.Settings.Peek().AlwaysAskEdit {
		t.Fatal("expected AlwaysAskEdit=false from LiveControllerOptions")
	}
	if ctrl.ActiveSelection() != "plate-main" {
		t.Fatalf("ActiveSelection = %q, want plate-main", ctrl.ActiveSelection())
	}
	ctrl.SetActiveSelection("plate-2")
	activeSel = ""
	if ctrl.ActiveSelection() != "plate-2" {
		t.Fatalf("SetActiveSelection failed, got %q", ctrl.ActiveSelection())
	}
	modeLab = true
	if err := ctrl.InsertAsterML("```asterlab\nkind: plate\n```"); err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("expected ModeLab InsertAsterML to reject with ErrModeLabShield, got %v", err)
	}
}
