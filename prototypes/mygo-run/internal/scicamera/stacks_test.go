package scicamera

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func makeGradientImage(w, h int, horizontal, invert bool, brightnessShift int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Asymmetric 2D pattern (high-low-high quadrants + gentle slope) so dHash
			// contains a balanced mix of 0 and 1 bits instead of degenerate all-0/all-1.
			nx := float64(x) / float64(max(1, w-1))
			ny := float64(y) / float64(max(1, h-1))
			var v float64
			if horizontal {
				v = 120.0*(1.0-nx) + 60.0*ny
				if nx > 0.35 && nx < 0.72 && ny < 0.65 {
					v += 75.0
				}
				if ny > 0.55 && nx < 0.45 {
					v -= 55.0
				}
			} else {
				v = 120.0*(1.0-ny) + 60.0*nx
			}
			if invert {
				v = 255.0 - v
			}
			v += float64(brightnessShift)
			if v < 0 {
				v = 0
			}
			if v > 255 {
				v = 255
			}
			u := uint8(v)
			img.Set(x, y, color.RGBA{R: u, G: u, B: u, A: 255})
		}
	}
	return img
}

func TestEffectiveBucketLegacyDefaultsToDarkroom(t *testing.T) {
	var legacy PhotoMetadata
	if got := EffectiveBucket(legacy); got != BucketDarkroom {
		t.Fatalf("expected legacy empty bucket -> darkroom, got %q", got)
	}
	legacy.Experiment.Bucket = BucketBooth
	if got := EffectiveBucket(legacy); got != BucketBooth {
		t.Fatalf("expected explicit booth bucket -> booth, got %q", got)
	}
	legacy.Experiment.Bucket = BucketDarkroom
	if got := EffectiveBucket(legacy); got != BucketDarkroom {
		t.Fatalf("expected explicit darkroom bucket -> darkroom, got %q", got)
	}

	// Verify ScanLabGallery keeps legacy JSON sidecars compatible and defaults bucket to darkroom.
	dir := t.TempDir()
	id := "20261201_LEGACY_SMP_001"
	sidecar := filepath.Join(dir, id+".asterphoto.json")
	raw := `{"schema":"asterphoto/1","lab_photo_id":"20261201_LEGACY_SMP_001","raw":{"format":"bayer_cfa_dng","bit_depth":12},"experiment":{"experiment_id":"LEGACY","frame_role":"sample","captured_at":"2026-12-01T10:00:00Z","non_destructive_ops":[]}}`
	if err := os.WriteFile(sidecar, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	items := ScanLabGallery(dir)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].EffectiveBucket() != BucketDarkroom || items[0].Meta.Experiment.Bucket != BucketDarkroom {
		t.Fatalf("expected legacy scanned item in darkroom, got %+v", items[0].Meta.Experiment)
	}
}

func TestBuildSampleStacksAutoRecommendAndManualPick(t *testing.T) {
	items := []GalleryItem{
		{
			LabPhotoID:     "S1_BLUR",
			ExperimentPath: "exp-a.asterml",
			Meta: PhotoMetadata{
				Calibration: CalibrationInfo{BlurLaplacianScore: 45, HighlightClippedPct: 2.0},
				Experiment:  ExperimentInfo{SampleKey: "well-A1", CapturedAt: "2026-12-24T10:00:01Z"},
			},
		},
		{
			LabPhotoID:     "S1_SHARP",
			ExperimentPath: "exp-a.asterml",
			Meta: PhotoMetadata{
				Calibration: CalibrationInfo{BlurLaplacianScore: 280, HighlightClippedPct: 1.0},
				Experiment:  ExperimentInfo{SampleKey: "well-A1", CapturedAt: "2026-12-24T10:00:02Z"},
			},
		},
		{
			LabPhotoID:     "S1_CLIPPED",
			ExperimentPath: "exp-a.asterml",
			Meta: PhotoMetadata{
				Calibration: CalibrationInfo{BlurLaplacianScore: 290, HighlightClippedPct: 30.0},
				Experiment:  ExperimentInfo{SampleKey: "well-A1", CapturedAt: "2026-12-24T10:00:03Z"},
			},
		},
		{
			LabPhotoID:     "S2_OTHER_EXP",
			ExperimentPath: "exp-b.asterml",
			Meta: PhotoMetadata{
				Calibration: CalibrationInfo{BlurLaplacianScore: 100, HighlightClippedPct: 0.5},
				Experiment:  ExperimentInfo{SampleKey: "well-A1", CapturedAt: "2026-12-24T10:00:04Z"},
			},
		},
		{
			LabPhotoID:     "SINGLE_1",
			ExperimentPath: "exp-a.asterml",
			Meta: PhotoMetadata{
				Experiment: ExperimentInfo{SampleKey: "", CapturedAt: "2026-12-24T10:00:05Z"},
			},
		},
		{
			LabPhotoID:     "SINGLE_2",
			ExperimentPath: "exp-a.asterml",
			Meta: PhotoMetadata{
				Experiment: ExperimentInfo{SampleKey: "", CapturedAt: "2026-12-24T10:00:06Z"},
			},
		},
	}

	stacks := BuildSampleStacks(items)
	if len(stacks) != 4 {
		t.Fatalf("expected 4 stacks (1 burst + 1 other-exp + 2 singles), got %d", len(stacks))
	}
	burst := stacks[0]
	if len(burst.Items) != 3 || burst.ActiveCount != 3 || burst.RejectedCount != 0 {
		t.Fatalf("unexpected burst counts: %+v", burst)
	}
	if burst.Cover.LabPhotoID != "S1_SHARP" {
		t.Fatalf("expected auto-recommended cover S1_SHARP (sharp + low clipping), got %s", burst.Cover.LabPhotoID)
	}

	// Manual pick overrides auto-recommendation; rejected shots never become cover.
	items[0].Meta.Experiment.PickStatus = PickStatusPick
	items[1].Meta.Experiment.PickStatus = PickStatusRejected
	stacks2 := BuildSampleStacks(items)
	if stacks2[0].Cover.LabPhotoID != "S1_BLUR" {
		t.Fatalf("expected manual pick S1_BLUR as cover, got %s", stacks2[0].Cover.LabPhotoID)
	}
	if stacks2[0].ActiveCount != 2 || stacks2[0].RejectedCount != 1 {
		t.Fatalf("unexpected counts after pick+reject: active=%d rejected=%d", stacks2[0].ActiveCount, stacks2[0].RejectedCount)
	}
	if stacks2[0].Items[0].LabPhotoID != "S1_BLUR" || stacks2[0].Items[2].LabPhotoID != "S1_SHARP" {
		t.Fatalf("expected cover first and rejected last, got order: %s, %s, %s",
			stacks2[0].Items[0].LabPhotoID, stacks2[0].Items[1].LabPhotoID, stacks2[0].Items[2].LabPhotoID)
	}
}

func TestApplyStackPickAndRemoveRejectedPreservesArchived(t *testing.T) {
	dir := t.TempDir()
	mkItem := func(id, status string) GalleryItem {
		prev := filepath.Join(dir, id+".jpg")
		side := filepath.Join(dir, id+".asterphoto.json")
		if err := os.WriteFile(prev, []byte("img-"+id), 0o644); err != nil {
			t.Fatal(err)
		}
		meta := PhotoMetadata{
			Schema:     MetadataSchema,
			LabPhotoID: id,
			Experiment: ExperimentInfo{SampleKey: "band-1", PickStatus: status, Bucket: BucketDarkroom},
		}
		if err := WriteSidecarJSON(side, meta); err != nil {
			t.Fatal(err)
		}
		return GalleryItem{LabPhotoID: id, PreviewAbs: prev, Meta: meta}
	}

	pickIt := mkItem("SHOT_1", PickStatusPick)
	archIt := mkItem("SHOT_2", PickStatusArchived)
	rejIt := mkItem("SHOT_3", PickStatusRejected)

	st := SampleStack{
		Key:       "exp|band-1",
		SampleKey: "band-1",
		Items:     []GalleryItem{pickIt, archIt, rejIt},
	}

	changed := ApplyStackPick(st, "SHOT_2")
	if len(changed) != 2 {
		t.Fatalf("expected 2 changed items (SHOT_1 archived, SHOT_2 pick), got %d: %+v", len(changed), changed)
	}
	for _, c := range changed {
		if c.LabPhotoID == "SHOT_2" && c.Meta.Experiment.PickStatus != PickStatusPick {
			t.Fatalf("expected SHOT_2 pick, got %q", c.Meta.Experiment.PickStatus)
		}
		if c.LabPhotoID == "SHOT_1" && c.Meta.Experiment.PickStatus != PickStatusArchived {
			t.Fatalf("expected SHOT_1 archived, got %q", c.Meta.Experiment.PickStatus)
		}
		if c.LabPhotoID == "SHOT_3" {
			t.Fatalf("rejected SHOT_3 must stay rejected")
		}
	}

	removed, err := RemoveRejectedFromStack(st)
	if err != nil {
		t.Fatalf("RemoveRejectedFromStack: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed rejected item, got %d", removed)
	}
	if _, err := os.Stat(rejIt.PreviewAbs); !os.IsNotExist(err) {
		t.Fatalf("expected rejected preview deleted")
	}
	if _, err := os.Stat(pickIt.PreviewAbs); err != nil {
		t.Fatalf("expected pick preview preserved: %v", err)
	}
	if _, err := os.Stat(archIt.PreviewAbs); err != nil {
		t.Fatalf("expected archived alternative preserved for reviewers: %v", err)
	}
}

func TestDHashAndFindNearDuplicates(t *testing.T) {
	imgA := makeGradientImage(90, 80, true, false, 0)
	imgAShift := makeGradientImage(90, 80, true, false, 20) // slightly brighter -> same/near dHash
	imgB := makeGradientImage(90, 80, true, true, 0)       // inverted -> far dHash

	hA := ComputeImageDHash(imgA)
	hAShift := ComputeImageDHash(imgAShift)
	hB := ComputeImageDHash(imgB)

	if hA == 0 {
		t.Fatalf("expected non-zero dHash for gradient image")
	}
	if dist := DHashDistance(hA, hAShift); dist > DefaultNearDupMaxDist {
		t.Fatalf("expected near-identical gradient dHash distance <= %d, got %d", DefaultNearDupMaxDist, dist)
	}
	if dist := DHashDistance(hA, hB); dist < 32 {
		t.Fatalf("expected inverted image dHash distance >= 32, got %d", dist)
	}

	// Verify file-based dHash matches in-memory dHash.
	tmp := filepath.Join(t.TempDir(), "grad.png")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, imgA); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	fileHash, err := ComputeFileDHash(tmp)
	if err != nil {
		t.Fatalf("ComputeFileDHash: %v", err)
	}
	if fileHash != hA {
		t.Fatalf("file dHash %x != memory dHash %x", fileHash, hA)
	}

	items := []GalleryItem{
		{
			LabPhotoID: "IMG_A",
			Meta: PhotoMetadata{
				Raw:        RawInfo{RawSHA256: "aaa"},
				Experiment: ExperimentInfo{DHash: hA},
			},
		},
		{
			LabPhotoID: "IMG_A_BRIGHT",
			Meta: PhotoMetadata{
				Raw:        RawInfo{RawSHA256: "bbb"},
				Experiment: ExperimentInfo{DHash: hAShift},
			},
		},
		{
			LabPhotoID: "IMG_B",
			Meta: PhotoMetadata{
				Raw:        RawInfo{RawSHA256: "ccc"},
				Experiment: ExperimentInfo{DHash: hB},
			},
		},
		{
			LabPhotoID: "IMG_B_EXACT_SHA",
			Meta: PhotoMetadata{
				Raw:        RawInfo{RawSHA256: "ccc"},
				Experiment: ExperimentInfo{DHash: 0}, // exact SHA match even without dHash
			},
		},
	}

	dups := FindNearDuplicates(items, DefaultNearDupMaxDist)
	if len(dups["IMG_A"]) != 1 || dups["IMG_A"][0] != "IMG_A_BRIGHT" {
		t.Fatalf("expected IMG_A near-dup IMG_A_BRIGHT, got %v", dups["IMG_A"])
	}
	if len(dups["IMG_B"]) != 1 || dups["IMG_B"][0] != "IMG_B_EXACT_SHA" {
		t.Fatalf("expected IMG_B exact-SHA dup IMG_B_EXACT_SHA, got %v", dups["IMG_B"])
	}
}

func TestAddRefDocDeduplicates(t *testing.T) {
	var meta PhotoMetadata
	if !AddRefDoc(&meta, "Exp-01.asterml") {
		t.Fatalf("expected first AddRefDoc to return true")
	}
	if AddRefDoc(&meta, "exp-01.asterml") {
		t.Fatalf("expected duplicate AddRefDoc (case-insensitive) to return false")
	}
	if !AddRefDoc(&meta, "subdir\\Exp-02.asterml") {
		t.Fatalf("expected second distinct doc to return true")
	}
	if len(meta.Experiment.RefDocs) != 2 || meta.Experiment.RefDocs[1] != "subdir/Exp-02.asterml" {
		t.Fatalf("unexpected RefDocs: %v", meta.Experiment.RefDocs)
	}
}
