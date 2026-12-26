package scicamera

import (
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T, absPath string, shade uint8) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: shade, G: uint8(x * 10), B: uint8(y * 10), A: 255})
		}
	}
	f, err := os.Create(absPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func assertZeroAsterphotoJSONFiles(t *testing.T, root string) {
	t.Helper()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".asterphoto.json") {
			t.Fatalf("FORBIDDEN .asterphoto.json sidecar file leaked at %s", path)
		}
		return nil
	})
}

func TestGlobalVaultGalleryAggregationAndZeroSidecarLeak(t *testing.T) {
	vaultRoot := t.TempDir()
	assetsDir := filepath.Join(vaultRoot, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. Drop images directly into nested project `data/` folders (NO manual import!).
	writeTestPNG(t, filepath.Join(vaultRoot, "ExoGel-DM", "data", "Fig1", "Fig1.png"), 40)
	writeTestPNG(t, filepath.Join(vaultRoot, "ExoGel-DM", "data", "Fig2", "Day7", "wound_d7.png"), 80)
	writeTestPNG(t, filepath.Join(vaultRoot, "Hydrogel-B", "原始数据", "CLSM", "biofilm.png"), 120)
	writeTestPNG(t, filepath.Join(assetsDir, "bench_shot_001.png"), 160)

	// 2. Capture a camera shot + import an external PNG -> ZERO `.asterphoto.json` written!
	extPNG := filepath.Join(t.TempDir(), "external_gel.png")
	writeTestPNG(t, extPNG, 200)
	if _, err := SaveCapturedTrio(assetsDir, "20261226_LAB_SMP_001", extPNG, "", PhotoMetadata{
		Experiment: ExperimentInfo{ExperimentID: "ExoGel-DM", Bucket: BucketDarkroom},
	}); err != nil {
		t.Fatalf("SaveCapturedTrio: %v", err)
	}
	if _, err := ImportImageToGallery(assetsDir, filepath.Join(vaultRoot, "ExoGel-DM", "data", "Fig1", "Fig1.png"), "Fig1", PhotoMetadata{
		Experiment: ExperimentInfo{ExperimentID: "ExoGel-DM", SlotLabel: "Fig1 Macro"},
	}); err != nil {
		t.Fatalf("ImportImageToGallery(in-place): %v", err)
	}

	// Central metadata file MUST exist; ZERO `.asterphoto.json` sidecars anywhere in vaultRoot!
	if _, err := os.Stat(GalleryMetaPath(vaultRoot)); err != nil {
		t.Fatalf("expected central .asterlab/gallery_meta.json: %v", err)
	}
	assertZeroAsterphotoJSONFiles(t, vaultRoot)

	// 3. ScanVaultGallery recursively aggregates BOTH project data/** (default & custom) AND assets/**.
	items := ScanVaultGallery(VaultGalleryScanOptions{
		VaultRoot:       vaultRoot,
		DefaultDataDir:  "data",
		ProjectDataDirs: map[string]string{"Hydrogel-B": "原始数据"},
	})
	if len(items) != 5 {
		t.Fatalf("expected 5 aggregated gallery items, got %d: %+v", len(items), items)
	}

	byRel := make(map[string]GalleryItem, len(items))
	for _, it := range items {
		byRel[it.RelPath] = it
	}
	fig1, ok := byRel["ExoGel-DM/data/Fig1/Fig1.png"]
	if !ok || fig1.Project != "ExoGel-DM" || fig1.SubFolder != "Fig1" || fig1.Meta.Experiment.SlotLabel != "Fig1 Macro" {
		t.Fatalf("unexpected Fig1 item: %+v", fig1)
	}
	d7, ok := byRel["ExoGel-DM/data/Fig2/Day7/wound_d7.png"]
	if !ok || d7.Project != "ExoGel-DM" || d7.SubFolder != "Fig2/Day7" {
		t.Fatalf("unexpected nested Day7 item: %+v", d7)
	}
	customProj, ok := byRel["Hydrogel-B/原始数据/CLSM/biofilm.png"]
	if !ok || customProj.Project != "Hydrogel-B" || customProj.SubFolder != "CLSM" {
		t.Fatalf("unexpected custom data dir item: %+v", customProj)
	}
	if _, ok := byRel["assets/bench_shot_001.png"]; !ok {
		t.Fatalf("missing assets/bench_shot_001.png from global gallery")
	}

	// 4. MoveGalleryMeta cleanly re-keys central store when a photo moves.
	if err := MoveGalleryMeta(vaultRoot, "ExoGel-DM/data/Fig1/Fig1.png", "ExoGel-DM/data/Fig3/Fig3.png"); err != nil {
		t.Fatalf("MoveGalleryMeta: %v", err)
	}
	m, matchedKey, found := GetGalleryMeta(vaultRoot, "ExoGel-DM/data/Fig3/Fig3.png")
	if !found || matchedKey != "ExoGel-DM/data/Fig3/Fig3.png" || m.Experiment.SlotLabel != "Fig1 Macro" {
		t.Fatalf("expected moved metadata under new key, got found=%v key=%q meta=%+v", found, matchedKey, m)
	}
}

func TestLegacySidecarReadOnlyFallbackAndNoRewrite(t *testing.T) {
	vaultRoot := t.TempDir()
	assetsDir := filepath.Join(vaultRoot, "assets")
	writeTestPNG(t, filepath.Join(assetsDir, "legacy_001.jpg"), 90)
	legacyPath := filepath.Join(assetsDir, "legacy_001.asterphoto.json")
	if err := WriteSidecarJSON(legacyPath, PhotoMetadata{
		Schema:     MetadataSchema,
		LabPhotoID: "legacy_001",
		Experiment: ExperimentInfo{
			ExperimentID: "OldExp",
			SlotLabel:    "Legacy Caption",
			CapturedAt:   "2025-05-01T10:00:00Z",
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Read-only scan picks up legacy sidecar metadata seamlessly.
	items := ScanLabGallery(assetsDir)
	if len(items) != 1 || items[0].Meta.Experiment.SlotLabel != "Legacy Caption" {
		t.Fatalf("expected legacy sidecar read cleanly, got %+v", items)
	}
	// Updating via UpdateGalleryMeta stores into central gallery_meta.json, never creating new sidecars.
	updated, _, err := UpdateGalleryMeta(vaultRoot, "legacy_001", func(m *PhotoMetadata) {
		m.Experiment.SlotLabel = "Migrated Caption"
	})
	if err != nil || updated.Experiment.SlotLabel != "Migrated Caption" {
		t.Fatalf("UpdateGalleryMeta failed: %v %+v", err, updated)
	}
	items2 := ScanLabGallery(assetsDir)
	if len(items2) != 1 || items2[0].Meta.Experiment.SlotLabel != "Migrated Caption" {
		t.Fatalf("expected central gallery_meta.json override, got %+v", items2)
	}
}
