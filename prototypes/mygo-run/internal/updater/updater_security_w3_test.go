package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerifyManifestSignatureAndKeyRotation(t *testing.T) {
	pub1, priv1, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub2, priv2, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, wrongPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	manifest := []byte(`{"version":"0.2.0","tag":"v0.2.0","channel":"stable"}`)
	rawSig1 := ed25519.Sign(priv1, manifest)
	hexSig1 := []byte(hex.EncodeToString(rawSig1))
	b64Sig2 := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv2, manifest)))
	wrongSig := ed25519.Sign(wrongPriv, manifest)

	trusted := []ed25519.PublicKey{pub1, pub2}

	if err := VerifyManifestSignature(manifest, rawSig1, trusted); err != nil {
		t.Fatalf("expected raw signature valid: %v", err)
	}
	if err := VerifyManifestSignature(manifest, hexSig1, trusted); err != nil {
		t.Fatalf("expected hex signature valid: %v", err)
	}
	if err := VerifyManifestSignature(manifest, b64Sig2, trusted); err != nil {
		t.Fatalf("expected rotated key base64 signature valid: %v", err)
	}

	tampered := []byte(`{"version":"0.2.0","tag":"v0.2.0","channel":"evil"}`)
	if err := VerifyManifestSignature(tampered, rawSig1, trusted); err == nil {
		t.Fatal("expected tampered manifest rejected")
	}
	if err := VerifyManifestSignature(manifest, wrongSig, trusted); err == nil {
		t.Fatal("expected untrusted signing key rejected")
	}
	if err := VerifyManifestSignature(manifest, nil, trusted); err == nil {
		t.Fatal("expected empty signature rejected")
	}
	if err := VerifyManifestSignature(manifest, rawSig1, nil); err == nil {
		t.Fatal("expected empty trusted key list rejected")
	}
}

func TestFetchStaticManifestEnforcesEd25519WhenConfigured(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	prevPrimary := TrustedManifestPubKeyHex
	prevList := TrustedManifestPubKeysHex
	TrustedManifestPubKeyHex = hex.EncodeToString(pub)
	TrustedManifestPubKeysHex = ""
	defer func() {
		TrustedManifestPubKeyHex = prevPrimary
		TrustedManifestPubKeysHex = prevList
	}()

	var srvURL string
	var sigMode string // "valid" | "tampered" | "missing"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mf := ReleaseManifest{
			Version: "0.2.1",
			Tag:     "v0.2.1",
			Channel: "stable",
			BaseURL: srvURL + "/releases/v0.2.1",
			Assets: map[string]string{
				"windowsZip": "AsterLab-MyGo-0.2.1-win-x64.zip",
				"sums":       "SHA256SUMS.txt",
			},
		}
		raw, _ := json.Marshal(mf)
		switch r.URL.Path {
		case "/stable.json":
			_, _ = w.Write(raw)
		case "/stable.json.sig":
			switch sigMode {
			case "valid":
				sig := ed25519.Sign(priv, raw)
				_, _ = w.Write([]byte(hex.EncodeToString(sig)))
			case "tampered":
				_, _ = w.Write([]byte(strings.Repeat("00", 64)))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	sigMode = "valid"
	rel, err := fetchStaticManifest(context.Background(), srv.Client(), srvURL, "stable.json", "v0.2.0")
	if err != nil || rel == nil || rel.TagName != "v0.2.1" {
		t.Fatalf("expected valid signed manifest accepted, got rel=%+v err=%v", rel, err)
	}

	sigMode = "tampered"
	if _, err := fetchStaticManifest(context.Background(), srv.Client(), srvURL, "stable.json", "v0.2.0"); err == nil {
		t.Fatal("expected tampered manifest signature rejected")
	}

	sigMode = "missing"
	if _, err := fetchStaticManifest(context.Background(), srv.Client(), srvURL, "stable.json", "v0.2.0"); err == nil {
		t.Fatal("expected missing manifest signature rejected when trusted key configured")
	}
}

func TestRejectDowngradeAndInstallGuard(t *testing.T) {
	if err := RejectDowngrade("v0.2.0", "v0.1.9", false); err == nil {
		t.Fatal("expected downgrade v0.2.0 -> v0.1.9 rejected")
	}
	if err := RejectDowngrade("v1.0.0", "v1.0.0-rc.1", false); err == nil {
		t.Fatal("expected downgrade v1.0.0 -> v1.0.0-rc.1 rejected")
	}
	if err := RejectDowngrade("v0.2.0", "v0.1.9", true); err != nil {
		t.Fatalf("expected explicit allowDowngrade=true to pass, got %v", err)
	}
	if err := RejectDowngrade("v0.2.0", "v0.2.0", false); err != nil {
		t.Fatalf("expected equal version allowed, got %v", err)
	}
	if err := RejectDowngrade("v0.2.0", "v0.2.1", false); err != nil {
		t.Fatalf("expected upgrade allowed, got %v", err)
	}
	if err := RejectDowngrade("v0.2.0", "not-a-semver", false); err == nil {
		t.Fatal("expected invalid target version rejected")
	}

	prevVer := Version
	Version = "v0.5.0"
	defer func() { Version = prevVer }()
	if _, err := InstallAndScheduleRestartWithState(context.Background(), &ReleaseInfo{TagName: "v0.4.9"}, "", "", 0); err == nil || !strings.Contains(err.Error(), "downgrade") {
		t.Fatalf("expected InstallAndScheduleRestartWithState to block downgrade, got %v", err)
	}
}
