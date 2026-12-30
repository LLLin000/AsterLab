package devfeedback

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadBundleW3_EnforcesHTTPSAndSanitizesFields(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "bundle.zip")
	if err := os.WriteFile(zipPath, []byte("PK-dummy-zip-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Non-loopback plaintext HTTP and non-HTTP schemes must be rejected.
	for _, badURL := range []string{
		"http://feedback.asterlab.party/upload",
		"http://example.com:8080/feedback",
		"ftp://feedback.asterlab.party/upload",
		"https://user:pass@feedback.asterlab.party/upload",
		"not-a-url",
	} {
		if _, err := UploadBundle(badURL, "key", zipPath, "tester", "1.0.0", 1, false, "hi"); err == nil {
			t.Fatalf("expected UploadBundle to reject insecure endpoint %q", badURL)
		}
	}

	// Loopback HTTP (httptest) is allowed for tests and fields are re-sanitized before upload.
	var gotTester, gotVersion, gotSummary string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotTester = r.FormValue("tester")
		gotVersion = r.FormValue("version")
		gotSummary = r.FormValue("summary")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": "FB-W3"})
	}))
	defer srv.Close()

	secretBearer := "super-secret-jwt-token-12345"
	secretSK := "sk" + "-proj-abcdefghijklmnopqrstuvwxyz1234"
	secretGHO := "gho" + "_1234567890abcdefghijKLMNOP"

	resp, err := UploadBundle(
		srv.URL,
		"write-only-key",
		zipPath,
		"Alice Bearer "+secretBearer,
		"v0.2.0 api_key=my_hidden_key_99",
		1,
		true,
		"failed with "+secretSK+" and "+secretGHO,
	)
	if err != nil || !resp.OK {
		t.Fatalf("UploadBundle loopback failed: resp=%+v err=%v", resp, err)
	}
	for _, secret := range []string{secretBearer, secretSK, secretGHO, "my_hidden_key_99"} {
		if strings.Contains(gotTester, secret) || strings.Contains(gotVersion, secret) || strings.Contains(gotSummary, secret) {
			t.Fatalf("upload leaked secret %q: tester=%q version=%q summary=%q", secret, gotTester, gotVersion, gotSummary)
		}
	}
	if !strings.Contains(gotSummary, "<redacted>") || !strings.Contains(gotTester, "<redacted>") {
		t.Fatalf("expected <redacted> markers: tester=%q summary=%q", gotTester, gotSummary)
	}
}
