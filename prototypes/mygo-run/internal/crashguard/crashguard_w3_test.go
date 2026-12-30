package crashguard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCrashGuardW3_ConcurrentWritesDoNotInterleave(t *testing.T) {
	logDir := t.TempDir()
	const workers = 20
	const perWorker = 5

	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(id int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				msg := fmt.Sprintf("worker-%02d-report-%02d", id, i)
				if _, err := WriteCrashReport(logDir, msg, []byte("stack-"+msg), map[string]string{"worker": fmt.Sprintf("%02d", id)}); err != nil {
					t.Errorf("WriteCrashReport failed: %v", err)
				}
			}
		}(w)
	}
	wg.Wait()

	raw, err := os.ReadFile(filepath.Join(logDir, CrashLogFileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	wantCount := workers * perWorker
	if got := strings.Count(text, "=== AsterLab Crash Report @ "); got != wantCount {
		t.Fatalf("expected %d crash report headers, got %d", wantCount, got)
	}
	for w := 0; w < workers; w++ {
		for i := 0; i < perWorker; i++ {
			needle := fmt.Sprintf("Panic: worker-%02d-report-%02d\nStack:\nstack-worker-%02d-report-%02d\n", w, i, w, i)
			if !strings.Contains(text, needle) {
				t.Fatalf("report %d/%d interleaved or missing", w, i)
			}
		}
	}
}

func TestCrashGuardW3_ExpandedSecretRedaction(t *testing.T) {
	secrets := []string{
		"gho" + "_1234567890abcdefghijKLMNOP",
		"ghp" + "_abcdefghijklmnopqrstuvwxyz123456",
		"github_pat" + "_1234567890abcdefghij123456",
		"sk" + "-proj-abcdefghijklmnopqrstuvwxyz1234",
		"sk" + "-ant-api03-abcdefghijklmnopqrstuvwx",
		"xoxb" + "-123456789012-" + "abcdefghij123456",
		"AKIA" + "IOSFODNN7EXAMPLE",
		"ya29" + ".a0AfH6SMB_example_oauth_token_12345",
		"eyJhbGciOiJIUzI1NiJ9" + ".bearer-payload.sig",
		"fb_secret_write_key_999",
		"deadbeefdeadbeefdeadbeefdeadbeef",
		"oauth_secret_value_777",
	}

	sample := strings.Join([]string{
		"Authorization: Bearer " + secrets[8],
		"gh oauth=" + secrets[0],
		"gh pat " + secrets[1],
		"fine=" + secrets[2],
		"openai " + secrets[3],
		"anthropic " + secrets[4],
		"slack " + secrets[5],
		"aws " + secrets[6],
		"google " + secrets[7],
		"X-Feedback-Key: " + secrets[9],
		"privateKeyHex: " + secrets[10],
		"oauth_token=" + secrets[11],
	}, "\n")

	sanitized := SanitizeCrashText(sample)
	for _, s := range secrets {
		if strings.Contains(sanitized, s) {
			t.Errorf("SanitizeCrashText leaked secret %q in:\n%s", s, sanitized)
		}
	}

	logDir := t.TempDir()
	logPath, err := WriteCrashReport(logDir, sample, nil, map[string]string{
		"X-Feedback-Key": secrets[9],
		"privateKeyHex":  secrets[10],
		"oauthToken":     secrets[11],
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets {
		if strings.Contains(string(raw), s) {
			t.Errorf("crash.log leaked secret %q", s)
		}
	}
}
