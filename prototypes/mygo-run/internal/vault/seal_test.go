package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealExperimentAndTamperDetection(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	assetBytes := []byte("Well,OD450\nA1,0.850\n")
	assetRef, err := v.ImportAssetBytes(assetBytes, "plate.csv")
	if err != nil {
		t.Fatalf("ImportAssetBytes: %v", err)
	}

	expRel := "proj/sealed_assay.asterml"
	expAbs := v.AbsPath(expRel)
	if err := os.MkdirAll(filepath.Dir(expAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	expSrc := "---\ntitle: Sealed Assay\n---\n\nReadout: " + assetRef + "\n"
	if err := os.WriteFile(expAbs, []byte(expSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	sealRec, err := v.SealExperiment(expRel, SealOptions{
		SealedBy: "dr.lin@lab.org",
		Meaning:  "approval",
	})
	if err != nil {
		t.Fatalf("SealExperiment: %v", err)
	}
	if sealRec.Payload.SealedBy != "dr.lin@lab.org" || sealRec.Payload.SealedAt == "" || len(sealRec.Payload.Assets) != 1 {
		t.Fatalf("unexpected seal payload: %+v", sealRec.Payload)
	}

	// Verify clean seal passes.
	res, err := v.VerifyExperimentSeal(expRel)
	if err != nil || !res.Valid {
		t.Fatalf("VerifyExperimentSeal expected valid=true, got res=%+v err=%v", res, err)
	}

	// CRLF line-ending normalization should remain valid under canonical hashing.
	if err := os.WriteFile(expAbs, []byte(strings.ReplaceAll(expSrc, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if res2, err := v.VerifyExperimentSeal(expRel); err != nil || !res2.Valid {
		t.Fatalf("expected canonical CRLF->LF seal verification valid, got res=%+v err=%v", res2, err)
	}

	// 1. Tamper .asterml content -> verification must fail.
	if err := os.WriteFile(expAbs, []byte(expSrc+"\nTampered!\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if badExp, err := v.VerifyExperimentSeal(expRel); err == nil || badExp.Valid {
		t.Fatalf("expected seal verification failure after .asterml tampering, got %+v", badExp)
	}
	// Restore original .asterml
	if err := os.WriteFile(expAbs, []byte(expSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Tamper referenced asset -> verification must fail.
	if err := os.WriteFile(v.AbsPath(assetRef), []byte("Well,OD450\nA1,9.999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if badAsset, err := v.VerifyExperimentSeal(expRel); err == nil || badAsset.Valid || len(badAsset.MismatchedFiles) == 0 {
		t.Fatalf("expected seal verification failure after asset tampering, got %+v err=%v", badAsset, err)
	}
	if err := os.WriteFile(v.AbsPath(assetRef), assetBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Forge seal signature -> verification must fail.
	forged := *sealRec
	forged.SignatureHex = strings.Repeat("00", 64)
	if badSig, err := v.VerifyExperimentSealRecord(&forged); err == nil || badSig.Valid {
		t.Fatalf("expected forged signature rejection, got %+v", badSig)
	}
}

func TestAuditLogHashChainAndTamperDetection(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	if _, err := v.AppendAuditEvent("alice", "experiment_created", "exp1.asterml", map[string]any{"stage": "planned"}); err != nil {
		t.Fatalf("AppendAuditEvent #1: %v", err)
	}
	if _, err := v.AppendAuditEvent("alice", "readout_imported", "exp1.asterml", map[string]any{"wells": 96}); err != nil {
		t.Fatalf("AppendAuditEvent #2: %v", err)
	}
	if _, err := v.AppendAuditEvent("bob", "experiment_sealed", "exp1.asterml", nil); err != nil {
		t.Fatalf("AppendAuditEvent #3: %v", err)
	}

	report, err := v.VerifyAuditChain()
	if err != nil || !report.Valid || report.Count != 3 {
		t.Fatalf("VerifyAuditChain expected valid count=3, got %+v err=%v", report, err)
	}

	// Tamper entry #2 in .asterlab/audit_log.jsonl -> VerifyAuditChain must detect break at seq 2.
	logPath := filepath.Join(root, ".asterlab", "audit_log.jsonl")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 audit log lines, got %d", len(lines))
	}
	var ev2 AuditEvent
	if err := json.Unmarshal([]byte(lines[1]), &ev2); err != nil {
		t.Fatal(err)
	}
	ev2.Actor = "mallory"
	tamperedLine, _ := json.Marshal(ev2)
	lines[1] = string(tamperedLine)
	if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tamperedReport, err := v.VerifyAuditChain()
	if err == nil || tamperedReport.Valid || tamperedReport.BrokenSeq != 2 {
		t.Fatalf("expected audit chain tamper detection at seq 2, got %+v err=%v", tamperedReport, err)
	}
}
