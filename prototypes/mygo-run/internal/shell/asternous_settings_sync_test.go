package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/uikit/kit"

	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
)

func isolateNousTestEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"ASTERNOUS_API_KEY",
		"ASTERNOUS_LIVE_API_KEY",
		"DEEPSEEK_API_KEY",
		"OPENAI_API_KEY",
		"OPENROUTER_API_KEY",
		"EXA_API_KEY",
	} {
		t.Setenv(k, "")
	}
	resetNousSecretsFallbackForTest()
	t.Cleanup(resetNousSecretsFallbackForTest)
}

func TestNousSaveSettingsPersistsSecretsAndReloadsOnStartup(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s1 := &Shell{VaultPathInput: vaultDir}
	store1 := s1.ensureNousStore()
	t.Cleanup(func() {
		if s1.nousCtrl != nil {
			_ = s1.nousCtrl.Close()
		}
	})

	store1.SetAPIKey("sk-test-persist-987654")
	store1.SetExaKey("exa-test-persist-123456")

	st := store1.Settings.Peek()
	st.Dialect = asternous.DialectOpenAI
	st.BaseURL = "https://api.deepseek.com/v1"
	st.ModelID = "deepseek-chat"
	st.SearchProvider = "exa"

	settingsChanged := 0
	s1.OnSettingsChanged = func() { settingsChanged++ }

	s1.saveNousSettings(st)

	if settingsChanged != 1 {
		t.Fatalf("expected OnSettingsChanged to be called once, got %d", settingsChanged)
	}
	if s1.Toasts == nil || s1.Toasts.Len() == 0 {
		t.Fatalf("expected success toast after saving AsterNous settings")
	}
	lastToast := s1.Toasts.Items()[s1.Toasts.Len()-1]
	if lastToast.Tone != kit.ToastSuccess {
		t.Fatalf("expected ToastSuccess, got %v (%q)", lastToast.Tone, lastToast.Message)
	}

	// Verify non-secret config JSON was written to Vault WITHOUT any raw secret text.
	cfgPath := nousui.SettingsConfigPath(vaultDir)
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("expected config file %s to be written: %v", cfgPath, err)
	}
	cfgStr := string(rawCfg)
	if !strings.Contains(cfgStr, "deepseek-chat") || !strings.Contains(cfgStr, "https://api.deepseek.com/v1") {
		t.Fatalf("config file missing saved model/baseURL: %s", cfgStr)
	}
	if strings.Contains(cfgStr, "sk-test-persist-987654") || strings.Contains(cfgStr, "exa-test-persist-123456") {
		t.Fatalf("raw API/Exa secrets must NEVER be written into vault config file: %s", cfgStr)
	}

	// Simulate app restart with a brand new Shell pointed at the same Vault.
	s2 := &Shell{VaultPathInput: vaultDir}
	store2 := s2.ensureNousStore()
	t.Cleanup(func() {
		if s2.nousCtrl != nil {
			_ = s2.nousCtrl.Close()
		}
	})

	if got := store2.APIKey(); got != "sk-test-persist-987654" {
		t.Fatalf("expected API key reloaded from cross-platform secrets, got %q", got)
	}
	if got := store2.ExaKey(); got != "exa-test-persist-123456" {
		t.Fatalf("expected Exa key reloaded from cross-platform secrets, got %q", got)
	}
	reloaded := store2.Settings.Peek()
	if !reloaded.APIKeySet || !reloaded.ExaKeySet {
		t.Fatalf("expected APIKeySet & ExaKeySet true after reload, got api=%v exa=%v", reloaded.APIKeySet, reloaded.ExaKeySet)
	}
	if reloaded.ModelID != "deepseek-chat" || reloaded.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("expected saved model/baseURL reloaded, got %+v", reloaded)
	}

	// Verify env var takes precedence over persisted secret on startup.
	t.Setenv("ASTERNOUS_API_KEY", "sk-env-override-000001")
	s3 := &Shell{VaultPathInput: vaultDir}
	store3 := s3.ensureNousStore()
	t.Cleanup(func() {
		if s3.nousCtrl != nil {
			_ = s3.nousCtrl.Close()
		}
	})
	if got := store3.APIKey(); got != "sk-env-override-000001" {
		t.Fatalf("expected ASTERNOUS_API_KEY env var to take precedence, got %q", got)
	}
}

func TestNousClearSecretDeletesPersistedKey(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	s1 := &Shell{VaultPathInput: vaultDir}
	store1 := s1.ensureNousStore()
	t.Cleanup(func() {
		if s1.nousCtrl != nil {
			_ = s1.nousCtrl.Close()
		}
	})

	store1.SetAPIKey("sk-to-be-cleared-111")
	store1.SetExaKey("exa-to-be-cleared-222")
	st := store1.Settings.Peek()
	st.BaseURL = "https://api.openai.com/v1"
	st.ModelID = "gpt-4o"
	s1.saveNousSettings(st)

	if loadNousSecret(nousAPIKeySecretName) != "sk-to-be-cleared-111" {
		t.Fatalf("expected API key stored before clear")
	}

	// Clear both keys and save. Cloud endpoint without API key should warn cleanly and delete secrets.
	store1.ClearAPIKey()
	store1.ClearExaKey()
	s1.saveNousSettings(store1.Settings.Peek())

	if got := loadNousSecret(nousAPIKeySecretName); got != "" {
		t.Fatalf("expected API key secret deleted, got %q", got)
	}
	if got := loadNousSecret(nousExaKeySecretName); got != "" {
		t.Fatalf("expected Exa key secret deleted, got %q", got)
	}
	lastToast := s1.Toasts.Items()[s1.Toasts.Len()-1]
	if lastToast.Tone != kit.ToastWarning {
		t.Fatalf("expected ToastWarning when saving cloud endpoint with cleared key, got %v (%q)", lastToast.Tone, lastToast.Message)
	}

	// Fresh Shell after restart should NOT see deleted keys.
	s2 := &Shell{VaultPathInput: vaultDir}
	store2 := s2.ensureNousStore()
	t.Cleanup(func() {
		if s2.nousCtrl != nil {
			_ = s2.nousCtrl.Close()
		}
	})
	if store2.APIKey() != "" || store2.ExaKey() != "" {
		t.Fatalf("expected empty keys after delete + restart, got api=%q exa=%q", store2.APIKey(), store2.ExaKey())
	}
	if store2.Settings.Peek().APIKeySet || store2.Settings.Peek().ExaKeySet {
		t.Fatalf("expected APIKeySet & ExaKeySet false after delete + restart")
	}
}

func TestResetWorkspaceForVaultResetsNousControllerAndStore(t *testing.T) {
	isolateNousTestEnv(t)
	vaultA := t.TempDir()
	vaultB := t.TempDir()

	s := &Shell{VaultPathInput: vaultA}
	ctrlA := s.ensureNous()
	storeA := s.ensureNousStore()
	if ctrlA == nil || storeA == nil {
		t.Fatalf("expected initial Nous controller and store")
	}
	if got := ctrlA.Inner().Context().VaultRoot; got != vaultA {
		t.Fatalf("expected initial VaultRoot %q, got %q", vaultA, got)
	}
	s.BindNousSelection("选中组件：CCK-8 96孔板", true)

	// Switch vaults: ResetWorkspaceForVault must close & drop old Nous state.
	s.ResetWorkspaceForVault()
	if s.nousCtrl != nil || s.nousStore != nil {
		t.Fatalf("expected ResetWorkspaceForVault to clear nousCtrl and nousStore")
	}
	if got := s.activeNousPendingSelection(); got != "" {
		t.Fatalf("expected pending selection cleared on vault reset, got %q", got)
	}

	// Re-open in Vault B: new controller must point to Vault B, never Vault A.
	s.VaultPathInput = vaultB
	ctrlB := s.ensureNous()
	t.Cleanup(func() {
		if s.nousCtrl != nil {
			_ = s.nousCtrl.Close()
		}
	})
	if ctrlB == ctrlA {
		t.Fatalf("expected a new LiveController instance after vault switch")
	}
	if got := ctrlB.Inner().Context().VaultRoot; got != vaultB {
		t.Fatalf("expected VaultRoot %q after switch, got %q", vaultB, got)
	}
}

func TestLiveContextSyncOnTabSwitchAndBindNousSelection(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()

	// Start on Home with no document tab open.
	s := &Shell{VaultPathInput: vaultDir}
	s.EnsureTabs()
	ctrl := s.ensureNous()
	t.Cleanup(func() {
		if s.nousCtrl != nil {
			_ = s.nousCtrl.Close()
		}
	})
	if got := ctrl.Inner().Context().DocID; got != "" {
		t.Fatalf("expected empty DocID on Home, got %q", got)
	}

	// Open Doc A and verify live context refreshes dynamically.
	s.OpenFileInPane(s.ActivePaneID, "experiments/cck8.asterml", "CCK-8 增殖检测", ModeEdit, true)
	ctxA := ctrl.SyncContext()
	wantPathA := filepath.Join(vaultDir, "experiments/cck8.asterml")
	if ctxA.DocID != "cck8" || ctxA.DocPath != wantPathA || ctxA.VaultRoot != vaultDir {
		t.Fatalf("unexpected context for Doc A: %+v (want DocID=cck8 Path=%s)", ctxA, wantPathA)
	}

	// Trigger "让 AI 修改" via BindNousSelection (simulate double-call from inspector_panel + authoring_wiring).
	selPrompt := "选中组件：96孔板 (node=blk-plate-1, def=plate@1, origin=native)"
	s.BindNousSelection(selPrompt, true)
	s.BindNousSelection(selPrompt, true) // idempotency check

	if !s.RightOpen || s.RightTab != 3 {
		t.Fatalf("expected BindNousSelection(openDrawer=true) to open right drawer tab 3, got open=%v tab=%d", s.RightOpen, s.RightTab)
	}
	draft := s.ensureNousStore().Input.Peek()
	wantDraft := formatNousSelectionDraft(selPrompt)
	if draft != wantDraft {
		t.Fatalf("expected composer draft %q (idempotent), got %q", wantDraft, draft)
	}
	if got := ctrl.Inner().Context().ActiveSelection; got != selPrompt {
		t.Fatalf("expected inner ActiveSelection %q after BindNousSelection, got %q", selPrompt, got)
	}

	// Switching to Doc B must NOT leak Doc A's pending selection!
	s.OpenFileInPane(s.ActivePaneID, "experiments/wb.asterml", "Western Blot", ModeEdit, true)
	ctxB := ctrl.SyncContext()
	if ctxB.DocID != "wb" {
		t.Fatalf("expected DocID=wb after tab switch, got %q", ctxB.DocID)
	}
	if ctxB.ActiveSelection != "" {
		t.Fatalf("expected Doc A pending selection NOT to leak to Doc B, got %q", ctxB.ActiveSelection)
	}

	// Switch back to Doc A, re-bind selection, and submit via OnSend:
	// Turn dispatch must capture selection, then clear pending selection cleanly.
	s.OpenFileInPane(s.ActivePaneID, "experiments/cck8.asterml", "CCK-8 增殖检测", ModeEdit, false)
	s.BindNousSelection(selPrompt, true)
	cbs := s.nousChatCallbacks(ctrl)
	cbs.OnSend("把对照组改成 PBS")
	ctrl.Wait()

	if got := s.activeNousPendingSelection(); got != "" {
		t.Fatalf("expected nousPendingSelection cleared after OnSend, got %q", got)
	}
	afterCtx := ctrl.SyncContext()
	if afterCtx.ActiveSelection != "" {
		t.Fatalf("expected next SyncContext ActiveSelection empty after send cleared pending selection, got %q", afterCtx.ActiveSelection)
	}
}
