package syncengine

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLANQRCodeEncoding(t *testing.T) {
	uri := BuildPairingURI(
		"192.168.1.42",
		48123,
		strings.Repeat("ab", 32),
		strings.Repeat("cd", 32),
		"482910",
		"AsterLab Desktop Vault",
	)

	cases := []struct {
		name    string
		payload string
	}{
		{name: "short_v1", payload: "hello"},
		{name: "medium_v5", payload: strings.Repeat("asterlab-lan://", 5)},
		{name: "real_pairing_uri", payload: uri},
		{name: "near_limit_l", payload: strings.Repeat("X", 320)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mat1, err := EncodeQRMatrix(tc.payload)
			if err != nil {
				t.Fatalf("EncodeQRMatrix failed: %v", err)
			}
			mat2, err := EncodeQRMatrix(tc.payload)
			if err != nil {
				t.Fatalf("EncodeQRMatrix (repeat) failed: %v", err)
			}
			size := len(mat1)
			if size < 21 || (size-21)%4 != 0 {
				t.Fatalf("invalid QR dimension %d (expected 21+4*(v-1))", size)
			}
			version := (size-21)/4 + 1
			for r := 0; r < size; r++ {
				if len(mat1[r]) != size {
					t.Fatalf("row %d not square: got %d want %d", r, len(mat1[r]), size)
				}
				for c := 0; c < size; c++ {
					if mat1[r][c] != mat2[r][c] {
						t.Fatalf("QR encoding is non-deterministic at (%d,%d)", r, c)
					}
				}
			}

			// Verify all three 7x7 finder patterns (dark outer ring, light 5x5 ring, dark 3x3 center).
			assertFinderPatternAt(t, mat1, 0, 0)
			assertFinderPatternAt(t, mat1, 0, size-7)
			assertFinderPatternAt(t, mat1, size-7, 0)

			// Verify timing patterns.
			for i := 8; i < size-8; i++ {
				want := i%2 == 0
				if mat1[6][i] != want {
					t.Fatalf("horizontal timing pattern mismatch at (6,%d)", i)
				}
				if mat1[i][6] != want {
					t.Fatalf("vertical timing pattern mismatch at (%d,6)", i)
				}
			}

			// Verify fixed dark module.
			if !mat1[size-8][8] {
				t.Fatalf("fixed dark module at (%d,8) is light", size-8)
			}

			// Full ISO/IEC 18004 round-trip decode + Reed-Solomon syndrome check!
			decoded, gotEC, gotMask, err := decodeQRMatrixForTest(mat1)
			if err != nil {
				t.Fatalf("QR v%d decode failed: %v", version, err)
			}
			if decoded != tc.payload {
				t.Fatalf("QR v%d (EC=%v mask=%d) decoded mismatch:\ngot:  %q\nwant: %q", version, gotEC, gotMask, decoded, tc.payload)
			}
		})
	}

	if _, err := EncodeQRMatrix(""); err == nil {
		t.Fatalf("expected error on empty QR content")
	}
}

func assertFinderPatternAt(t *testing.T, mat [][]bool, top, left int) {
	t.Helper()
	for dr := 0; dr < 7; dr++ {
		for dc := 0; dc < 7; dc++ {
			want := dr == 0 || dr == 6 || dc == 0 || dc == 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4)
			if mat[top+dr][left+dc] != want {
				t.Fatalf("finder mismatch at (%d,%d) offset (%d,%d): got %v want %v", top, left, dr, dc, mat[top+dr][left+dc], want)
			}
		}
	}
}

// decodeQRMatrixForTest decodes a QR matrix produced by EncodeQRMatrix strictly
// following ISO/IEC 18004 format/version reading, mask reversal, de-interleaving,
// Reed-Solomon zero-syndrome verification, and byte-mode extraction.
func decodeQRMatrixForTest(mat [][]bool) (string, qrECLevel, int, error) {
	size := len(mat)
	version := (size-21)/4 + 1

	// Read format bits copy 1 (bit 0 at (0,8), bit 14 at (8,0)).
	fmt1 := 0
	readBit := func(r, c int, idx int) {
		if mat[r][c] {
			fmt1 |= 1 << idx
		}
	}
	for i := 0; i <= 5; i++ {
		readBit(i, 8, i)
	}
	readBit(7, 8, 6)
	readBit(8, 8, 7)
	readBit(8, 7, 8)
	for i := 9; i < 15; i++ {
		readBit(8, 14-i, i)
	}
	// Read format bits copy 2 and assert exact agreement.
	fmt2 := 0
	for i := 0; i < 8; i++ {
		if mat[8][size-1-i] {
			fmt2 |= 1 << i
		}
	}
	for i := 8; i < 15; i++ {
		if mat[size-15+i][8] {
			fmt2 |= 1 << i
		}
	}
	if fmt1 != fmt2 {
		return "", 0, 0, fmt.Errorf("format copies differ: %015b vs %015b", fmt1, fmt2)
	}
	unmaskedFmt := fmt1 ^ 0x5412
	data5 := unmaskedFmt >> 10
	rem := data5
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	if ((data5 << 10) | rem) != unmaskedFmt {
		return "", 0, 0, fmt.Errorf("format BCH check failed: %015b", unmaskedFmt)
	}
	ecLevel := qrECLevel((data5 >> 3) & 0x3)
	mask := data5 & 0x7

	var spec qrVersionSpec
	switch ecLevel {
	case qrECM:
		spec = qrSpecsM[version-1]
	case qrECL:
		spec = qrSpecsL[version-1]
	default:
		return "", 0, 0, fmt.Errorf("unexpected EC level %v", ecLevel)
	}

	// Reconstruct function-module mask.
	dummy := makeQRGrid(size)
	isFunc := makeQRGrid(size)
	drawQRFunctionPatterns(dummy, isFunc, spec)

	// Extract raw bitstream along ISO/IEC 18004 zigzag.
	unmasked := cloneQRGrid(mat)
	applyQRMask(unmasked, isFunc, mask)

	var bits []bool
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < size; vert++ {
			for j := 0; j < 2; j++ {
				col := right - j
				upward := ((right + 1) & 2) == 0
				row := vert
				if upward {
					row = size - 1 - vert
				}
				if !isFunc[row][col] {
					bits = append(bits, unmasked[row][col])
				}
			}
		}
	}

	// Verify total module count matches spec.totalWords*8 (plus 0..7 remainder bits).
	if len(bits) < spec.totalWords*8 || len(bits) > spec.totalWords*8+7 {
		return "", ecLevel, mask, fmt.Errorf("module count mismatch: got %d bits, spec totalWords=%d (%d bits)", len(bits), spec.totalWords, spec.totalWords*8)
	}

	codewords := make([]byte, spec.totalWords)
	for i := 0; i < spec.totalWords; i++ {
		var b byte
		for j := 0; j < 8; j++ {
			b <<= 1
			if bits[i*8+j] {
				b |= 1
			}
		}
		codewords[i] = b
	}

	// De-interleave blocks.
	numBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, numBlocks)
	ecBlocks := make([][]byte, numBlocks)
	for i := 0; i < spec.g1Blocks; i++ {
		dataBlocks[i] = make([]byte, 0, spec.g1DataWords)
		ecBlocks[i] = make([]byte, 0, spec.ecPerBlock)
	}
	for i := 0; i < spec.g2Blocks; i++ {
		dataBlocks[spec.g1Blocks+i] = make([]byte, 0, spec.g2DataWords)
		ecBlocks[spec.g1Blocks+i] = make([]byte, 0, spec.ecPerBlock)
	}

	idx := 0
	maxDataLen := spec.g1DataWords
	if spec.g2DataWords > maxDataLen {
		maxDataLen = spec.g2DataWords
	}
	for pos := 0; pos < maxDataLen; pos++ {
		for b := 0; b < numBlocks; b++ {
			limit := spec.g1DataWords
			if b >= spec.g1Blocks {
				limit = spec.g2DataWords
			}
			if pos < limit {
				dataBlocks[b] = append(dataBlocks[b], codewords[idx])
				idx++
			}
		}
	}
	for pos := 0; pos < spec.ecPerBlock; pos++ {
		for b := 0; b < numBlocks; b++ {
			ecBlocks[b] = append(ecBlocks[b], codewords[idx])
			idx++
		}
	}

	// Verify Reed-Solomon remainder matches transmitted EC bytes for EVERY block.
	div := rsGeneratorPoly(spec.ecPerBlock)
	var dataStream []byte
	for b := 0; b < numBlocks; b++ {
		wantEC := rsComputeRemainder(dataBlocks[b], div)
		if !bytes.Equal(wantEC, ecBlocks[b]) {
			return "", ecLevel, mask, fmt.Errorf("RS mismatch in block %d", b)
		}
		dataStream = append(dataStream, dataBlocks[b]...)
	}

	// Parse Byte-mode segment.
	dbits := bytesToBits(dataStream)
	readInt := func(start, count int) int {
		v := 0
		for i := 0; i < count; i++ {
			v <<= 1
			if dbits[start+i] {
				v |= 1
			}
		}
		return v
	}
	mode := readInt(0, 4)
	if mode != 0b0100 {
		return "", ecLevel, mask, fmt.Errorf("unexpected mode %04b", mode)
	}
	ccBits := qrCountBits(version)
	length := readInt(4, ccBits)
	out := make([]byte, length)
	pos := 4 + ccBits
	for i := 0; i < length; i++ {
		out[i] = byte(readInt(pos+i*8, 8))
	}
	return string(out), ecLevel, mask, nil
}

func startTestLANHost(t *testing.T, vaultRoot string, onMutated func()) (*LANHostServer, ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	host, err := NewLANHostServer(LANHostOptions{
		VaultRoot:      vaultRoot,
		VaultName:      "Desktop Lab Vault",
		DeviceID:       "desktop-01",
		ListenAddr:     "127.0.0.1:0",
		SignerPrivKey:  priv,
		SignerKeyID:    "default",
		OnVaultMutated: onMutated,
	})
	if err != nil {
		t.Fatalf("NewLANHostServer: %v", err)
	}
	if err := host.Start(); err != nil {
		t.Fatalf("host.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = host.Stop(ctx)
	})
	return host, pub
}

func TestLANPairingAndSecurity(t *testing.T) {
	ctx := context.Background()
	desktopDir := t.TempDir()
	host, hostPub := startTestLANHost(t, desktopDir, nil)

	ticket, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	if _, ok := host.CurrentPairingTicket(); !ok {
		t.Fatalf("expected active pairing ticket")
	}

	// Wrong-code attempts -> lockout after 5 attempts.
	wrongCode := "000000"
	if ticket.Code == wrongCode {
		wrongCode = "999999"
	}
	for i := 1; i <= 4; i++ {
		_, err := PairWithLANHost(ctx, ticket.URI, wrongCode, "mobile-bad", "Bad Phone", "")
		if !errors.Is(err, ErrLANForbidden) {
			t.Fatalf("attempt %d: expected ErrLANForbidden, got %v", i, err)
		}
	}
	// 5th wrong attempt triggers HTTP 429 lockout.
	_, err = PairWithLANHost(ctx, ticket.URI, wrongCode, "mobile-bad", "Bad Phone", "")
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("attempt 5: expected HTTP 429 lockout error, got %v", err)
	}
	if _, ok := host.CurrentPairingTicket(); ok {
		t.Fatalf("expected ticket cleared/locked after 5 failed attempts")
	}
	// Even the real code must be rejected while locked.
	_, err = PairWithLANHost(ctx, ticket.URI, ticket.Code, "mobile-01", "iPhone", "")
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected locked pairing error, got %v", err)
	}

	// Generate fresh ticket.
	ticket, err = host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket #2: %v", err)
	}

	// MITM wrong TLS fingerprint must be strictly rejected during handshake!
	parsedHost, parsedPort, _, parsedPub, parsedCode, parsedVault, err := ParsePairingURI(ticket.URI)
	if err != nil {
		t.Fatalf("ParsePairingURI: %v", err)
	}
	mitmFP := strings.Repeat("00", 32)
	if mitmFP == host.TLSFingerprint() {
		mitmFP = strings.Repeat("ff", 32)
	}
	mitmURI := BuildPairingURI(parsedHost, parsedPort, mitmFP, parsedPub, parsedCode, parsedVault)
	if _, err := PairWithLANHost(ctx, mitmURI, parsedCode, "mobile-01", "iPhone", ""); err == nil || !strings.Contains(strings.ToLower(err.Error()), "fingerprint mismatch") {
		t.Fatalf("expected MITM TLS fingerprint mismatch rejection, got %v", err)
	}

	// Legitimate QR pairing succeeds!
	cfg, err := PairWithLANHost(ctx, ticket.URI, "", "mobile-01", "iPhone 16 Pro", strings.Repeat("11", 32))
	if err != nil {
		t.Fatalf("PairWithLANHost (QR) failed: %v", err)
	}
	if cfg.TLSFingerprint != host.TLSFingerprint() {
		t.Fatalf("fingerprint mismatch: got %s want %s", cfg.TLSFingerprint, host.TLSFingerprint())
	}
	if cfg.HostPubKeyHex != hex.EncodeToString(hostPub) {
		t.Fatalf("host pubkey mismatch")
	}

	// Single-use code cannot be reused.
	if _, err := PairWithLANHost(ctx, ticket.URI, "", "mobile-02", "Second Phone", ""); !errors.Is(err, ErrLANForbidden) {
		t.Fatalf("expected single-use pairing code to be rejected on reuse, got %v", err)
	}

	// Host persists ONLY SHA-256 hash of bearer token, never plaintext.
	peersRaw, err := os.ReadFile(filepath.Join(desktopDir, filepath.FromSlash(LANPeersRelPath)))
	if err != nil {
		t.Fatalf("read lan_peers.json: %v", err)
	}
	if strings.Contains(string(peersRaw), cfg.BearerToken) {
		t.Fatalf("SECURITY VIOLATION: plaintext bearer token found in lan_peers.json")
	}
	peers := host.TrustedPeers()
	if len(peers) != 1 || peers[0].DeviceID != "mobile-01" || peers[0].TokenHash != hashBearerToken(cfg.BearerToken) {
		t.Fatalf("unexpected trusted peers: %+v", peers)
	}

	// Also verify NewLANRemoteStore rejects wrong TLS fingerprint (MITM).
	badCfg := cfg
	badCfg.TLSFingerprint = mitmFP
	badStore, err := NewLANRemoteStore(badCfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore(badCfg): %v", err)
	}
	if err := badStore.TestConnection(ctx); err == nil || !strings.Contains(strings.ToLower(err.Error()), "fingerprint mismatch") {
		t.Fatalf("expected LANRemoteStore MITM rejection, got %v", err)
	}

	// Valid store works.
	store, err := NewLANRemoteStore(cfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}
	if err := store.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}

	// RevokePeer immediately invalidates token.
	if err := host.RevokePeer("mobile-01"); err != nil {
		t.Fatalf("RevokePeer: %v", err)
	}
	if _, err := store.Get(ctx, ManifestRelPath); !errors.Is(err, ErrAuthExpired) {
		t.Fatalf("expected ErrAuthExpired after RevokePeer, got %v", err)
	}

	// Manual host:port + 6-digit code pairing works.
	ticket2, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket #3: %v", err)
	}
	cfgManual, err := PairWithLANHost(ctx, ticket2.HostAddr, ticket2.Code, "mobile-manual", "iPad", "")
	if err != nil {
		t.Fatalf("PairWithLANHost (manual) failed: %v", err)
	}
	if cfgManual.TLSFingerprint != host.TLSFingerprint() {
		t.Fatalf("manual pairing did not pin host TLS fingerprint")
	}
}

func TestLANZeroPrivateKeyLeakage(t *testing.T) {
	ctx := context.Background()
	desktopDir := t.TempDir()
	writeFile(t, desktopDir, ".asterlab/keys/default.key.json", `{"privateKey":"TOP-SECRET-ED25519"}`)
	writeFile(t, desktopDir, ".asterlab/sync_config.json", `{"password":"SECRET-WEBDAV-PASSWORD"}`)
	writeFile(t, desktopDir, "notes.asterml", `{"title":"safe"}`)

	host, _ := startTestLANHost(t, desktopDir, nil)
	ticket, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	cfg, err := PairWithLANHost(ctx, ticket.URI, "", "peer-1", "Peer", "")
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	store, err := NewLANRemoteStore(cfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}

	forbidden := []string{
		".asterlab/keys/default.key.json",
		".asterlab/lan_tls.key.pem",
		".asterlab/lan_tls.cert.pem",
		".asterlab/lan_peers.json",
		".asterlab/sync_config.json",
		".asterlab/sync-state.json",
	}
	for _, p := range forbidden {
		if _, err := store.Get(ctx, p); !errors.Is(err, ErrLANForbidden) {
			t.Fatalf("GET %s: expected ErrLANForbidden (403), got %v", p, err)
		}
		if err := store.Put(ctx, p, []byte("evil"), "application/octet-stream"); !errors.Is(err, ErrLANForbidden) {
			t.Fatalf("PUT %s: expected ErrLANForbidden (403), got %v", p, err)
		}
	}

	// Verify live manifest never exposes any private key / secret path.
	manifestRaw, err := store.Get(ctx, ManifestRelPath)
	if err != nil {
		t.Fatalf("GET manifest: %v", err)
	}
	manifest, err := ParseManifest(manifestRaw)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	for _, p := range forbidden {
		if _, leaked := manifest.Entries[p]; leaked {
			t.Fatalf("SECURITY VIOLATION: live manifest leaked private path %q", p)
		}
	}
	if _, ok := manifest.Entries["notes.asterml"]; !ok {
		t.Fatalf("expected live manifest to include notes.asterml")
	}
}

func TestLANBidirectionalTwoVaultSync(t *testing.T) {
	ctx := context.Background()
	desktopDir := t.TempDir()
	mobileDir := t.TempDir()

	// Seed Desktop vault with experiment, pantry reagent A, and run record.
	writeFile(t, desktopDir, "exp.asterml", `{"id":"exp-1","title":"Western Blot v1"}`)
	writeFile(t, desktopDir, PantryLedgerRelPath, strings.Join([]string{
		`{"type":"schema","version":1}`,
		`{"type":"tx","tx_id":"tx-a","reagent":"PBS","delta":500,"timestamp":"2026-12-24T01:00:00Z"}`,
	}, "\n")+"\n")
	writeFile(t, desktopDir, ".asterlab/runs/run1.json", `{"runId":"run1","status":"done"}`)

	var mutated atomic.Int64
	host, _ := startTestLANHost(t, desktopDir, func() {
		mutated.Add(1)
	})

	ticket, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	cfg, err := PairWithLANHost(ctx, ticket.URI, "", "mobile-ios", "iPhone", "")
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	store, err := NewLANRemoteStore(cfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}
	mobileEngine, err := NewEngine(mobileDir, store, DefaultDesktopDownloadPolicy(), "mobile-ios")
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// Step 1: Initial pull from Desktop -> Mobile.
	rep1, err := mobileEngine.Sync(ctx)
	if err != nil {
		t.Fatalf("initial Sync failed: %v", err)
	}
	if len(rep1.DownloadedOriginals) < 3 {
		t.Fatalf("expected at least 3 downloaded files on initial sync, got %+v", rep1.DownloadedOriginals)
	}
	for _, rel := range []string{"exp.asterml", PantryLedgerRelPath, ".asterlab/runs/run1.json"} {
		deskBytes, _ := os.ReadFile(filepath.Join(desktopDir, filepath.FromSlash(rel)))
		mobBytes, err := os.ReadFile(filepath.Join(mobileDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("mobile missing %s after initial sync: %v", rel, err)
		}
		if !bytes.Equal(deskBytes, mobBytes) {
			t.Fatalf("content mismatch for %s after initial sync", rel)
		}
	}

	// Step 2: Concurrent offline edits on BOTH Desktop and Mobile!
	writeFile(t, desktopDir, "exp.asterml", `{"id":"exp-1","title":"Western Blot v2 DESKTOP"}`)
	writeFile(t, desktopDir, PantryLedgerRelPath, strings.Join([]string{
		`{"type":"schema","version":1}`,
		`{"type":"tx","tx_id":"tx-a","reagent":"PBS","delta":500,"timestamp":"2026-12-24T01:00:00Z"}`,
		`{"type":"tx","tx_id":"tx-b","reagent":"TBST","delta":250,"timestamp":"2026-12-24T02:00:00Z"}`,
	}, "\n")+"\n")

	writeFile(t, mobileDir, "exp.asterml", `{"id":"exp-1","title":"Western Blot v2 MOBILE"}`)
	writeFile(t, mobileDir, PantryLedgerRelPath, strings.Join([]string{
		`{"type":"schema","version":1}`,
		`{"type":"tx","tx_id":"tx-a","reagent":"PBS","delta":500,"timestamp":"2026-12-24T01:00:00Z"}`,
		`{"type":"tx","tx_id":"tx-c","reagent":"BSA","delta":100,"timestamp":"2026-12-24T03:00:00Z"}`,
	}, "\n")+"\n")

	// Step 3: Mobile syncs with live Desktop LANHostServer!
	rep2, err := mobileEngine.Sync(ctx)
	if err != nil {
		t.Fatalf("bidirectional Sync failed: %v", err)
	}
	if !rep2.MergedPantry {
		t.Fatalf("expected MergedPantry=true, got report: %+v", rep2)
	}
	if len(rep2.Conflicts) != 1 || rep2.Conflicts[0].RelPath != "exp.asterml" {
		t.Fatalf("expected 1 conflict for exp.asterml, got %+v", rep2.Conflicts)
	}
	if mutated.Load() == 0 {
		t.Fatalf("expected Desktop OnVaultMutated callback to be invoked")
	}

	// Verify BOTH Desktop and Mobile pantry.jsonl contain tx-a, tx-b, AND tx-c with zero loss!
	for _, side := range []struct {
		name string
		dir  string
	}{{"desktop", desktopDir}, {"mobile", mobileDir}} {
		raw, err := os.ReadFile(filepath.Join(side.dir, filepath.FromSlash(PantryLedgerRelPath)))
		if err != nil {
			t.Fatalf("read %s pantry.jsonl: %v", side.name, err)
		}
		text := string(raw)
		for _, want := range []string{"tx-a", "tx-b", "tx-c", "PBS", "TBST", "BSA"} {
			if !strings.Contains(text, want) {
				t.Fatalf("%s pantry.jsonl missing %q:\n%s", side.name, want, text)
			}
		}
	}

	// Verify Mobile preserved its own edit AND kept Desktop's edit in .sync-conflict copy.
	mobExp, _ := os.ReadFile(filepath.Join(mobileDir, "exp.asterml"))
	if !strings.Contains(string(mobExp), "v2 MOBILE") {
		t.Fatalf("mobile exp.asterml lost local edit: %s", string(mobExp))
	}
	conflictPath := filepath.Join(mobileDir, filepath.FromSlash(rep2.Conflicts[0].ConflictCopyPath))
	conflictData, err := os.ReadFile(conflictPath)
	if err != nil {
		t.Fatalf("missing conflict copy at %s: %v", conflictPath, err)
	}
	if !strings.Contains(string(conflictData), "v2 DESKTOP") {
		t.Fatalf("conflict copy missing desktop content: %s", string(conflictData))
	}
	deskExp, _ := os.ReadFile(filepath.Join(desktopDir, "exp.asterml"))
	if !strings.Contains(string(deskExp), "v2 DESKTOP") {
		t.Fatalf("desktop exp.asterml unexpectedly overwritten: %s", string(deskExp))
	}
}

func TestLANWORMProtection(t *testing.T) {
	ctx := context.Background()
	desktopDir := t.TempDir()

	sealRel := ".asterlab/seals/exp.seal.json"
	snapRel := ".asterlab/plan-snapshots/snap.json"
	origSeal := `{"sealed":true,"sig":"orig"}`
	origSnap := `{"snapshot":true,"rev":1}`
	writeFile(t, desktopDir, sealRel, origSeal)
	writeFile(t, desktopDir, snapRel, origSnap)

	host, _ := startTestLANHost(t, desktopDir, nil)
	ticket, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	cfg, err := PairWithLANHost(ctx, ticket.URI, "", "rogue-peer", "Rogue", "")
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	store, err := NewLANRemoteStore(cfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}

	// Overwrite with different bytes -> 409 Conflict!
	for _, tc := range []struct {
		rel  string
		orig string
	}{
		{sealRel, origSeal},
		{snapRel, origSnap},
	} {
		if err := store.Put(ctx, tc.rel, []byte(`{"tampered":true}`), "application/json"); !errors.Is(err, ErrLANConflict) {
			t.Fatalf("PUT overwrite %s: expected ErrLANConflict (409), got %v", tc.rel, err)
		}
		if err := store.Delete(ctx, tc.rel); !errors.Is(err, ErrLANConflict) {
			t.Fatalf("DELETE %s: expected ErrLANConflict (409), got %v", tc.rel, err)
		}
		// Idempotent PUT with exact identical bytes succeeds.
		if err := store.Put(ctx, tc.rel, []byte(tc.orig), "application/json"); err != nil {
			t.Fatalf("idempotent PUT %s failed: %v", tc.rel, err)
		}
		got, err := os.ReadFile(filepath.Join(desktopDir, filepath.FromSlash(tc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.rel, err)
		}
		if string(got) != tc.orig {
			t.Fatalf("WORM file %s was tampered: got %s want %s", tc.rel, string(got), tc.orig)
		}
	}
}

func TestLANSignedManifestTwoVaultRoundTrip(t *testing.T) {
	ctx := context.Background()
	desktopDir := t.TempDir()
	mobileDir := t.TempDir()

	hostPub, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey host: %v", err)
	}
	mobPub, mobPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey mobile: %v", err)
	}

	writeFile(t, desktopDir, "exp-signed.asterml", "# Signed Exp v1\n")

	host, err := NewLANHostServer(LANHostOptions{
		VaultRoot:     desktopDir,
		VaultName:     "SignedLab",
		DeviceID:      "desktop-host-01",
		ListenAddr:    "127.0.0.1:0",
		SignerPrivKey: hostPriv,
		SignerKeyID:   "desktop-host-01",
	})
	if err != nil {
		t.Fatalf("NewLANHostServer: %v", err)
	}
	if err := host.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = host.Stop(ctx) }()

	ticket, err := host.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	cfg, err := PairWithLANHost(ctx, ticket.URI, "", "mobile-client-01", "iPhone", hex.EncodeToString(mobPub))
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	store, err := NewLANRemoteStore(cfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}

	eng, err := NewEngine(mobileDir, store, DefaultMobileDownloadPolicy(), "mobile-client-01")
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	eng.SignerKeyID = "mobile-client-01"
	eng.SignerPrivKey = mobPriv
	eng.RequireSignedManifest = true
	eng.TrustedPubKeys = map[string]ed25519.PublicKey{
		"mobile-client-01": mobPub,
		"desktop-host-01":  hostPub,
	}

	// Round 1: Desktop -> Mobile (host signs live manifest with desktop-host-01)
	rep1, err := eng.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync round 1 (signed host -> mobile) failed: %v", err)
	}
	if len(rep1.TamperAlerts) != 0 {
		t.Fatalf("unexpected tamper alerts on round 1: %+v", rep1.TamperAlerts)
	}

	// Round 2: Mobile edits -> pushes signed manifest with mobile-client-01
	writeFile(t, mobileDir, "mobile-note.asterml", "# Mobile bench note\n")
	rep2, err := eng.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync round 2 (mobile signed push) failed: %v", err)
	}
	if len(rep2.TamperAlerts) != 0 {
		t.Fatalf("unexpected tamper alerts on round 2: %+v", rep2.TamperAlerts)
	}

	// Round 3: Desktop edits -> host re-signs manifest -> Mobile pulls cleanly
	writeFile(t, desktopDir, "desktop-v2.asterml", "# Desktop v2\n")
	rep3, err := eng.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync round 3 (host re-signed -> mobile) failed: %v", err)
	}
	if len(rep3.TamperAlerts) != 0 {
		t.Fatalf("unexpected tamper alerts on round 3: %+v", rep3.TamperAlerts)
	}
	if _, err := os.Stat(filepath.Join(mobileDir, "desktop-v2.asterml")); err != nil {
		t.Fatalf("expected desktop-v2.asterml synced to mobile: %v", err)
	}

	// Tamper check: corrupt manifest signature on disk -> Mobile MUST reject!
	mPath := filepath.Join(desktopDir, filepath.FromSlash(ManifestRelPath))
	rawM, err := os.ReadFile(mPath)
	if err != nil {
		t.Fatalf("read host manifest: %v", err)
	}
	m, err := ParseManifest(rawM)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	m.SignatureHex = strings.Repeat("aa", ed25519.SignatureSize)
	badRaw, _ := MarshalManifest(m)
	if err := os.WriteFile(mPath, badRaw, 0o644); err != nil {
		t.Fatalf("write tampered manifest: %v", err)
	}
	repBad, err := eng.Sync(ctx)
	if !errors.Is(err, ErrManifestSignatureInvalid) {
		t.Fatalf("expected ErrManifestSignatureInvalid on tampered LAN manifest, got err=%v alerts=%+v", err, repBad.TamperAlerts)
	}
	if len(repBad.TamperAlerts) == 0 || repBad.TamperAlerts[0].Kind != "manifest_signature" {
		t.Fatalf("expected manifest_signature TamperAlert, got %+v", repBad.TamperAlerts)
	}
}

func TestLANAdapterFilteringSkipsVirtualNICs(t *testing.T) {
	raw := []rawLANAdapter{
		{name: "VirtualBox Host-Only Network", ip: net.ParseIP("192.168.56.1")},
		{name: "vEthernet (WSL)", ip: net.ParseIP("172.24.160.1")},
		{name: "docker0", ip: net.ParseIP("172.17.0.1")},
		{name: "Tailscale", ip: net.ParseIP("100.80.12.34")},
		{name: "VMware Network Adapter VMnet8", ip: net.ParseIP("192.168.133.1")},
		{name: "Wi-Fi", ip: net.ParseIP("192.168.1.42")},
	}
	cands := rankLANIPv4Candidates(raw)
	if len(cands) == 0 {
		t.Fatalf("expected non-empty adapter candidates")
	}
	if cands[0].IP != "192.168.1.42" || !cands[0].Preferred {
		t.Fatalf("expected real Wi-Fi 192.168.1.42 preferred first, got %+v", cands)
	}
}

func TestLANAdapterFilteringExcludesMihomoAndProxyFakeIP(t *testing.T) {
	raw := []rawLANAdapter{
		{name: "Mihomo", ip: net.ParseIP("198.18.0.1")},
		{name: "Clash Meta Tunnel", ip: net.ParseIP("198.19.0.1")},
		{name: "sing-box", ip: net.ParseIP("198.18.1.2")},
		{name: "flclash", ip: net.ParseIP("192.168.10.9")},
		{name: "v2ray-tun", ip: net.ParseIP("10.0.0.2")},
		{name: "wg0", ip: net.ParseIP("10.8.0.2")},
		{name: "Tailscale", ip: net.ParseIP("100.64.0.5")},
		{name: "LinkLocal", ip: net.ParseIP("169.254.12.34")},
		{name: "VirtualBox Host-Only Network", ip: net.ParseIP("192.168.56.1")},
		{name: "WLAN", ip: net.ParseIP("192.168.1.42")},
	}
	cands := rankLANIPv4Candidates(raw)
	if len(cands) == 0 {
		t.Fatalf("expected non-empty candidates")
	}
	if cands[0].Name != "WLAN" || cands[0].IP != "192.168.1.42" || !cands[0].Preferred {
		t.Fatalf("expected WLAN (192.168.1.42) preferred over Mihomo/VirtualBox, got %+v", cands)
	}
	for _, c := range cands {
		if strings.HasPrefix(c.IP, "198.18.") || strings.HasPrefix(c.IP, "198.19.") || strings.HasPrefix(c.IP, "169.254.") {
			t.Fatalf("proxy fake-IP or link-local address must be excluded: %+v", c)
		}
		if c.IP != "192.168.1.42" && c.Preferred {
			t.Fatalf("virtual/proxy adapter must never be marked Preferred: %+v", c)
		}
	}
}

func TestLANAdapterRankingCampus17217WiFiBeatsVirtualBoxAndDocker(t *testing.T) {
	raw := []rawLANAdapter{
		{name: "VirtualBox Host-Only Network", ip: net.ParseIP("192.168.56.1")},
		{name: "docker0", ip: net.ParseIP("172.17.0.1")},
		{name: "vEthernet (WSL)", ip: net.ParseIP("172.17.16.1")},
		{name: "WLAN", ip: net.ParseIP("172.17.65.123")},
	}
	cands := rankLANIPv4Candidates(raw)
	if len(cands) != 4 {
		t.Fatalf("expected 4 candidates, got %+v", cands)
	}
	if cands[0].Name != "WLAN" || cands[0].IP != "172.17.65.123" || !cands[0].Preferred {
		t.Fatalf("expected physical WLAN (172.17.65.123) ranked first and Preferred, got %+v", cands)
	}
	for _, c := range cands[1:] {
		if c.Preferred {
			t.Fatalf("virtual adapter must never be marked Preferred: %+v", c)
		}
	}
}

func TestLANHostRevokePeerKeepsPairingTicketAlive(t *testing.T) {
	ctx := context.Background()
	hostRoot := t.TempDir()
	writeFile(t, hostRoot, "exp.asterml", "# Host\n")

	srv, err := NewLANHostServer(LANHostOptions{
		VaultRoot:  hostRoot,
		VaultName:  "Lab",
		DeviceID:   "desktop-01",
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("NewLANHostServer: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop(ctx) }()

	// Pair a peer first (consuming the initial ticket), then verify RevokePeer auto-refreshes a ticket.
	t1, err := srv.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket 1: %v", err)
	}
	if _, err := PairWithLANHost(ctx, t1.URI, "", "phone-01", "Phone 1", ""); err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	if _, ok := srv.CurrentPairingTicket(); ok {
		t.Fatalf("expected single-use ticket consumed after pair")
	}
	if err := srv.RevokePeer("phone-01"); err != nil {
		t.Fatalf("RevokePeer: %v", err)
	}
	tAfterRevoke, ok := srv.CurrentPairingTicket()
	if !ok || tAfterRevoke.Code == "" || tAfterRevoke.URI == "" {
		t.Fatalf("expected fresh active pairing ticket after RevokePeer when previous was consumed, got ok=%v ticket=%+v", ok, tAfterRevoke)
	}

	// Now pair a second peer, explicitly generate a fresh active ticket, revoke, and verify it stays identical & alive.
	t2, err := srv.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket 2: %v", err)
	}
	if _, err := PairWithLANHost(ctx, t2.URI, "", "phone-02", "Phone 2", ""); err != nil {
		t.Fatalf("PairWithLANHost 2: %v", err)
	}
	tKeep, err := srv.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket keep: %v", err)
	}
	if err := srv.RevokePeer("phone-02"); err != nil {
		t.Fatalf("RevokePeer 2: %v", err)
	}
	gotKeep, ok := srv.CurrentPairingTicket()
	if !ok || gotKeep.Code != tKeep.Code {
		t.Fatalf("expected active ticket %q preserved across RevokePeer, got ok=%v ticket=%+v", tKeep.Code, ok, gotKeep)
	}
}

func TestEmptyVaultFirstSyncNoConfigConflict(t *testing.T) {
	ctx := context.Background()
	hostRoot := t.TempDir()
	mobileRoot := t.TempDir()

	writeFile(t, hostRoot, ".asterlab/config.json", `{"name":"Desktop Lab"}`)
	writeFile(t, hostRoot, "exp-01.asterml", "# Experiment 01\n")
	writeFile(t, mobileRoot, ".asterlab/config.json", `{"name":"Fresh Mobile"}`)

	srv, err := NewLANHostServer(LANHostOptions{
		VaultRoot:  hostRoot,
		VaultName:  "Desktop Lab",
		DeviceID:   "desktop-01",
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("NewLANHostServer: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Stop(ctx) }()

	ticket, err := srv.GeneratePairingTicket(2 * time.Minute)
	if err != nil {
		t.Fatalf("GeneratePairingTicket: %v", err)
	}
	peerCfg, err := PairWithLANHost(ctx, ticket.URI, "", "mobile-01", "Phone", "")
	if err != nil {
		t.Fatalf("PairWithLANHost: %v", err)
	}
	store, err := NewLANRemoteStore(peerCfg)
	if err != nil {
		t.Fatalf("NewLANRemoteStore: %v", err)
	}
	eng, err := NewEngine(mobileRoot, store, DefaultMobileDownloadPolicy(), "mobile-01")
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	rep, err := eng.Sync(ctx)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(rep.Conflicts) != 0 {
		t.Fatalf("expected zero conflicts on empty vault first sync, got %+v", rep.Conflicts)
	}
	// Verify no .asterlab/config.sync-conflict-*.json file was created.
	entries, err := os.ReadDir(filepath.Join(mobileRoot, ".asterlab"))
	if err != nil {
		t.Fatalf("ReadDir .asterlab: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "sync-conflict") {
			t.Fatalf("unexpected spurious conflict file %q in empty vault first sync", e.Name())
		}
	}
	gotCfg, err := os.ReadFile(filepath.Join(mobileRoot, ".asterlab", "config.json"))
	if err != nil || string(gotCfg) != `{"name":"Desktop Lab"}` {
		t.Fatalf("expected remote config adopted cleanly, got=%q err=%v", string(gotCfg), err)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", abs, err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", abs, err)
	}
}

func init() {
	// Ensure fmt import stays meaningful in test helpers if trimmed later.
	_ = fmt.Sprintf
}
