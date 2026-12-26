package scicamera

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const MetadataSchema = "asterphoto/1"

// Frame role constants for wet-lab scientific photography.
const (
	RoleSample   = "sample"
	RoleFlat     = "flat_field"
	RoleWBRef    = "wb_reference"
	RoleScaleRef = "scale_bar_ref"
)

// Library bucket constants for the single-library dual-view (暗房 | 随手拍).
const (
	BucketDarkroom = "darkroom"
	BucketBooth    = "booth"
)

// Burst stack pick status constants.
const (
	PickStatusNone     = ""
	PickStatusPick     = "pick"
	PickStatusArchived = "archived"
	PickStatusRejected = "rejected"
)

// PhotoMetadata captures the 5-layer linear DNG & experimental provenance sidecar
// (`<LabPhotoID>.asterphoto.json`) co-archived with every captured `.dng` + `.jpg`.
type PhotoMetadata struct {
	Schema        string          `json:"schema"`
	LabPhotoID    string          `json:"lab_photo_id"`
	PhotosAssetID string          `json:"photos_asset_id,omitempty"`
	Raw           RawInfo         `json:"raw"`
	Exposure      ExposureInfo    `json:"exposure"`
	Geometry      GeometryInfo    `json:"geometry"`
	Calibration   CalibrationInfo `json:"calibration"`
	Experiment    ExperimentInfo  `json:"experiment"`
}

type RawInfo struct {
	Format           string     `json:"format"` // bayer_cfa_dng | processed_jpeg_sim | processed_jpeg_android
	BitDepth         int        `json:"bit_depth"`
	SmartHDRDisabled bool       `json:"smart_hdr_disabled"`
	MultiFrameFusion bool       `json:"multi_frame_fusion"`
	RawSHA256        string     `json:"raw_sha256,omitempty"`
	AsShotNeutral    [3]float64 `json:"as_shot_neutral,omitempty"`
}

type ExposureInfo struct {
	ISO                float64    `json:"iso"`
	DeviceMinNativeISO float64    `json:"device_min_native_iso"`
	ShutterS           float64    `json:"shutter_s"`
	ApertureF          float64    `json:"aperture_f"`
	EVBias             float64    `json:"ev_bias"`
	FlickerGridHz      int        `json:"flicker_grid_hz"`
	ExposureMode       string     `json:"exposure_mode"` // auto | locked | batch_locked
	WBMode             string     `json:"wb_mode"`       // auto | locked_gains | kelvin
	WBKelvinEst        float64    `json:"wb_kelvin_est"`
	WBTintEst          float64    `json:"wb_tint_est"`
	WBRGBGains         [3]float64 `json:"wb_rgb_gains"`
}

type GeometryInfo struct {
	DeviceModel       string   `json:"device_model,omitempty"`
	OSVersion         string   `json:"os_version,omitempty"`
	PhysicalCameraID  string   `json:"physical_camera_id,omitempty"`
	FocalLengthMM     float64  `json:"focal_length_mm,omitempty"`
	FocalLength35mmEq float64  `json:"focal_length_35mm_eq,omitempty"`
	DigitalZoomFactor float64  `json:"digital_zoom_factor,omitempty"`
	FocusMode         string   `json:"focus_mode"`
	FocusLensPosition float64  `json:"focus_lens_position"`
	IMUPitchDeg       float64  `json:"imu_pitch_deg"`
	IMURollDeg        float64  `json:"imu_roll_deg"`
	IMUYawDeg         float64  `json:"imu_yaw_deg"`
	ScaleMMPerPx      *float64 `json:"scale_mm_per_px,omitempty"`
}

type CalibrationInfo struct {
	LightingPreset      string     `json:"lighting_preset,omitempty"`
	ReferenceTarget     string     `json:"reference_target,omitempty"` // none | neutral_gray_patch_18pct | colorchecker_24
	ReferenceROINorm    [4]float64 `json:"reference_roi_norm,omitempty"`
	ReferenceLinearRGB  [3]float64 `json:"reference_linear_rgb,omitempty"`
	FlatFieldAssetID    string     `json:"flat_field_asset_id,omitempty"`
	ColorSpacePreview   string     `json:"color_space_preview"`
	HighlightClippedPct float64    `json:"highlight_clipped_pct"`
	BlurLaplacianScore  float64    `json:"blur_laplacian_score"`
}

type ExperimentInfo struct {
	ExperimentID      string   `json:"experiment_id,omitempty"`
	StepID            string   `json:"step_id,omitempty"`
	BatchID           string   `json:"batch_id,omitempty"`
	SlotLabel         string   `json:"slot_label,omitempty"`
	Timepoint         string   `json:"timepoint,omitempty"`
	FrameRole         string   `json:"frame_role"` // sample | flat_field | wb_reference | scale_bar_ref
	BatchRefAssetID   string   `json:"batch_ref_asset_id,omitempty"`
	CapturedAt        string   `json:"captured_at"`
	NonDestructiveOps []string `json:"non_destructive_ops"`

	// Single-library dual-bucket, same-sample burst stacks, perceptual dedup, and reverse refs.
	Bucket     string   `json:"bucket,omitempty"`      // "darkroom" | "booth"
	SampleKey  string   `json:"sample_key,omitempty"`  // same-sample burst group key
	PickStatus string   `json:"pick_status,omitempty"` // "" | "pick" | "archived" | "rejected"
	DHash      uint64   `json:"dhash,omitempty"`       // 64-bit difference hash (9x8 luma gradient)
	RefDocs    []string `json:"ref_docs,omitempty"`    // reverse-reference experiment paths/IDs
	Channel    string   `json:"channel,omitempty"`     // fluorescence / microscopy channel label
	ScaleBar   string   `json:"scale_bar,omitempty"`   // human-readable scale bar annotation (e.g. "50 µm")
	Rating     int      `json:"rating,omitempty"`      // 0-5 quality rating
}

// ArchivedPhoto holds resolved Vault paths and metadata after archiving a shot.
type ArchivedPhoto struct {
	LabPhotoID string
	PreviewRel string
	PreviewAbs string
	RawRel     string
	RawAbs     string
	MetaRel    string
	MetaAbs    string
	Meta       PhotoMetadata
}

// GalleryItem summarizes a vault lab photo for fast in-app Lab Gallery rendering.
type GalleryItem struct {
	LabPhotoID     string        `json:"lab_photo_id"`
	RelPath        string        `json:"rel_path,omitempty"`
	Project        string        `json:"project,omitempty"`
	SubFolder      string        `json:"sub_folder,omitempty"`
	ExperimentPath string        `json:"experiment_path,omitempty"`
	PreviewRel     string        `json:"preview_rel,omitempty"`
	PreviewAbs     string        `json:"preview_abs,omitempty"`
	RawRel         string        `json:"raw_rel,omitempty"`
	RawAbs         string        `json:"raw_abs,omitempty"`
	HasRaw         bool          `json:"has_raw"`
	Meta           PhotoMetadata `json:"meta"`
}

// EffectiveBucket returns the canonical library bucket for the item.
// Legacy scientific photos with an empty bucket default to BucketDarkroom.
func (it GalleryItem) EffectiveBucket() string {
	return EffectiveBucket(it.Meta)
}

// EffectiveBucket returns "booth" if explicitly tagged as such; otherwise "darkroom".
func EffectiveBucket(meta PhotoMetadata) string {
	if strings.TrimSpace(strings.ToLower(meta.Experiment.Bucket)) == BucketBooth {
		return BucketBooth
	}
	return BucketDarkroom
}

// ShutterPreset represents an anti-flicker shutter option aligned to local AC power frequency.
type ShutterPreset struct {
	Label    string
	Seconds  float64
	AutoMode bool
}

// AntiFlickerShutterPresets returns shutter speeds aligned with integer multiples of 50Hz or 60Hz AC lighting.
func AntiFlickerShutterPresets(gridHz int) []ShutterPreset {
	if gridHz == 60 {
		return []ShutterPreset{
			{Label: "自动", AutoMode: true},
			{Label: "1/60s", Seconds: 1.0 / 60.0},
			{Label: "1/120s", Seconds: 1.0 / 120.0},
			{Label: "1/240s", Seconds: 1.0 / 240.0},
			{Label: "1/500s", Seconds: 1.0 / 500.0},
		}
	}
	return []ShutterPreset{
		{Label: "自动", AutoMode: true},
		{Label: "1/50s", Seconds: 1.0 / 50.0},
		{Label: "1/100s", Seconds: 1.0 / 100.0},
		{Label: "1/200s", Seconds: 1.0 / 200.0},
		{Label: "1/400s", Seconds: 1.0 / 400.0},
	}
}

// WBPreset represents a reproducible laboratory lighting Kelvin/Tint anchor.
type WBPreset struct {
	Label    string
	Mode     string // auto | lock_current | kelvin
	Kelvin   float64
	Tint     float64
}

// DefaultISOPresets returns discrete standard ISO stops aligned with mobile sensor hardware.
func DefaultISOPresets() []float64 {
	return []float64{50, 100, 200, 400, 800, 1600}
}

// DefaultWBPresets returns lab lighting presets (standard 5000K D50 benchtop, 5500K, 6500K hood).
func DefaultWBPresets() []WBPreset {
	return []WBPreset{
		{Label: "AWB", Mode: "auto"},
		{Label: "定白锁定", Mode: "lock_current"},
		{Label: "4500K", Mode: "kelvin", Kelvin: 4500, Tint: 0},
		{Label: "5000K", Mode: "kelvin", Kelvin: 5000, Tint: 0},
		{Label: "5500K", Mode: "kelvin", Kelvin: 5500, Tint: 0},
		{Label: "6500K", Mode: "kelvin", Kelvin: 6500, Tint: 0},
	}
}

// RoleCode maps a human frame role into its 3-letter canonical filename token.
func RoleCode(role string) string {
	switch strings.TrimSpace(role) {
	case RoleFlat:
		return "FLT"
	case RoleWBRef:
		return "REF"
	case RoleScaleRef:
		return "SCL"
	default:
		return "SMP"
	}
}

// RoleLabel returns the concise Chinese UI badge label for a frame role.
func RoleLabel(role string) string {
	switch strings.TrimSpace(role) {
	case RoleFlat:
		return "平场"
	case RoleWBRef:
		return "灰卡"
	case RoleScaleRef:
		return "标尺"
	default:
		return "样本"
	}
}

var nonTagRe = regexp.MustCompile(`[^A-Za-z0-9]+`)

// SanitizeExpTag extracts an ASCII uppercase experiment code safe for DNG/Lightroom/ImageJ filenames.
func SanitizeExpTag(raw string) string {
	cleaned := nonTagRe.ReplaceAllString(strings.ToUpper(strings.TrimSpace(raw)), "")
	if cleaned == "" {
		return "LAB"
	}
	if len(cleaned) > 12 {
		cleaned = cleaned[:12]
	}
	return cleaned
}

var seqTailRe = regexp.MustCompile(`_(\d{3,5})(?:\.[^.]+)?$`)

// NextLabPhotoID returns the next canonical lab photo ID (<YYYYMMDD>_<TAG>_<ROLE>_<NNN>)
// guaranteed not to collide with any existing `.jpg`, `.dng`, or `.asterphoto.json` in assetsDir.
func NextLabPhotoID(assetsDir, dateYMD, expTag, role string) string {
	compactDate := strings.ReplaceAll(strings.TrimSpace(dateYMD), "-", "")
	if len(compactDate) != 8 {
		compactDate = time.Now().Format("20060102")
	}
	tag := SanitizeExpTag(expTag)
	code := RoleCode(role)
	prefix := compactDate + "_" + tag + "_" + code + "_"

	maxSeq := 0
	if entries, err := os.ReadDir(assetsDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasPrefix(name, compactDate+"_"+tag+"_") {
				continue
			}
			stem := strings.TrimSuffix(name, ".asterphoto.json")
			stem = strings.TrimSuffix(stem, filepath.Ext(stem))
			if m := seqTailRe.FindStringSubmatch(stem); len(m) == 2 {
				if n, convErr := strconv.Atoi(m[1]); convErr == nil && n > maxSeq {
					maxSeq = n
				}
			}
		}
	}
	for seq := maxSeq + 1; ; seq++ {
		id := fmt.Sprintf("%s%03d", prefix, seq)
		if _, err := os.Stat(filepath.Join(assetsDir, id+".jpg")); os.IsNotExist(err) {
			if _, err2 := os.Stat(filepath.Join(assetsDir, id+".dng")); os.IsNotExist(err2) {
				if _, err3 := os.Stat(filepath.Join(assetsDir, id+".asterphoto.json")); os.IsNotExist(err3) {
					return id
				}
			}
		}
	}
}

// ComputeFileSHA256 computes lowercase hex SHA-256 of path via streaming I/O.
func ComputeFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// WriteSidecarJSON writes meta atomically to path.
func WriteSidecarJSON(path string, meta PhotoMetadata) error {
	if meta.Schema == "" {
		meta.Schema = MetadataSchema
	}
	if meta.Experiment.NonDestructiveOps == nil {
		meta.Experiment.NonDestructiveOps = []string{}
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readDirectSidecarFile(path string) (PhotoMetadata, error) {
	var meta PhotoMetadata
	data, err := os.ReadFile(path)
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal(data, &meta)
	return meta, err
}

// ReadSidecarJSON reads a legacy `.asterphoto.json` sidecar if present on disk,
// or seamlessly resolves the entry from centralized `<Vault>/.asterlab/gallery_meta.json`.
func ReadSidecarJSON(path string) (PhotoMetadata, error) {
	if strings.EqualFold(filepath.Base(path), GalleryMetaFileName) {
		vaultRoot := filepath.Dir(filepath.Dir(filepath.Clean(path)))
		st, err := LoadGalleryMetaStore(vaultRoot)
		if err != nil {
			return PhotoMetadata{}, err
		}
		if len(st.Photos) == 0 {
			return PhotoMetadata{}, os.ErrNotExist
		}
		var best PhotoMetadata
		bestAt := ""
		first := true
		for _, m := range st.Photos {
			if first || m.Experiment.CapturedAt > bestAt {
				best = m
				bestAt = m.Experiment.CapturedAt
				first = false
			}
		}
		return best, nil
	}
	meta, err := readDirectSidecarFile(path)
	if err == nil {
		return meta, nil
	}
	if os.IsNotExist(err) && strings.HasSuffix(strings.ToLower(path), ".asterphoto.json") {
		id := strings.TrimSuffix(filepath.Base(path), ".asterphoto.json")
		vaultRoot := VaultRootFromAssetsDir(filepath.Dir(path))
		if m, _, ok := GetGalleryMeta(vaultRoot, id); ok {
			return m, nil
		}
	}
	return meta, err
}

// SaveCapturedTrio stores `<labPhotoID>.jpg` and optional `<labPhotoID>.dng` (hashing raw bytes)
// inside assetsDir, and records metadata centrally in `<Vault>/.asterlab/gallery_meta.json`
// (NEVER writing `.asterphoto.json` sidecars into user directories).
func SaveCapturedTrio(assetsDir, labPhotoID, previewSrcPath, rawSrcPath string, meta PhotoMetadata) (ArchivedPhoto, error) {
	var out ArchivedPhoto
	if strings.TrimSpace(assetsDir) == "" {
		return out, fmt.Errorf("assetsDir is required")
	}
	if strings.TrimSpace(labPhotoID) == "" {
		labPhotoID = NextLabPhotoID(assetsDir, "", "", meta.Experiment.FrameRole)
	}
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return out, err
	}

	meta.Schema = MetadataSchema
	meta.LabPhotoID = labPhotoID
	if meta.Experiment.CapturedAt == "" {
		meta.Experiment.CapturedAt = time.Now().Format(time.RFC3339)
	}
	if meta.Calibration.ColorSpacePreview == "" {
		meta.Calibration.ColorSpacePreview = "sRGB"
	}
	if strings.TrimSpace(meta.Experiment.Bucket) == "" {
		meta.Experiment.Bucket = BucketDarkroom
	}

	vaultRoot := VaultRootFromAssetsDir(assetsDir)
	isAssetsSubdir := strings.EqualFold(filepath.Base(filepath.Clean(assetsDir)), "assets")
	relKey := labPhotoID
	if isAssetsSubdir {
		relKey = "assets/" + labPhotoID
	}

	out.LabPhotoID = labPhotoID
	if strings.TrimSpace(previewSrcPath) != "" {
		ext := strings.ToLower(filepath.Ext(previewSrcPath))
		if ext == "" {
			ext = ".jpg"
		}
		name := labPhotoID + ext
		dst := filepath.Join(assetsDir, name)
		if err := copyFileAtomic(previewSrcPath, dst); err != nil {
			return out, err
		}
		if isAssetsSubdir {
			relKey = "assets/" + name
			out.PreviewRel = "./assets/" + name
		} else {
			relKey = name
			out.PreviewRel = "./" + name
		}
		out.PreviewAbs = dst
		if meta.Experiment.DHash == 0 {
			if h, hErr := ComputeFileDHash(dst); hErr == nil && h != 0 {
				meta.Experiment.DHash = h
			}
		}
	}

	if strings.TrimSpace(rawSrcPath) != "" {
		if _, err := os.Stat(rawSrcPath); err == nil {
			rawName := labPhotoID + ".dng"
			rawDst := filepath.Join(assetsDir, rawName)
			if err := copyFileAtomic(rawSrcPath, rawDst); err != nil {
				return out, err
			}
			sum, err := ComputeFileSHA256(rawDst)
			if err == nil {
				meta.Raw.RawSHA256 = sum
			}
			if isAssetsSubdir {
				out.RawRel = "./assets/" + rawName
			} else {
				out.RawRel = "./" + rawName
			}
			out.RawAbs = rawDst
		}
	}

	if err := UpsertGalleryMeta(vaultRoot, relKey, meta); err != nil {
		return out, err
	}
	out.MetaRel = vaultSystemDirName + "/" + GalleryMetaFileName
	out.MetaAbs = GalleryMetaPath(vaultRoot)
	out.Meta = meta
	return out, nil
}

// IsSupportedGalleryImageExt reports whether ext (with leading dot) is a supported
// scientific gallery image format.
func IsSupportedGalleryImageExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".tif", ".tiff", ".bmp", ".gif":
		return true
	default:
		return false
	}
}

// ImportImageToGallery registers an image already inside the Vault (in-place without duplicating)
// or atomically copies an external srcAbsPath into assetsDir, storing all metadata centrally
// in `<Vault>/.asterlab/gallery_meta.json` (NEVER creating `.asterphoto.json` sidecar files).
func ImportImageToGallery(assetsDir, srcAbsPath, labPhotoID string, meta PhotoMetadata) (ArchivedPhoto, error) {
	var out ArchivedPhoto
	if strings.TrimSpace(assetsDir) == "" {
		return out, fmt.Errorf("assetsDir is required")
	}
	srcClean := filepath.Clean(strings.TrimSpace(srcAbsPath))
	if srcClean == "" {
		return out, fmt.Errorf("source image path is required")
	}
	fi, err := os.Stat(srcClean)
	if err != nil {
		return out, err
	}
	if fi.IsDir() {
		return out, fmt.Errorf("source path %q is a directory, expected image file", srcClean)
	}
	ext := strings.ToLower(filepath.Ext(srcClean))
	if !IsSupportedGalleryImageExt(ext) {
		return out, fmt.Errorf("unsupported gallery image extension %q", ext)
	}
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return out, err
	}
	if strings.TrimSpace(labPhotoID) == "" {
		stem := strings.TrimSuffix(filepath.Base(srcClean), filepath.Ext(srcClean))
		stem = strings.TrimSpace(stem)
		if stem == "" || stem == "." || stem == ".." {
			labPhotoID = NextLabPhotoID(assetsDir, "", "", meta.Experiment.FrameRole)
		} else {
			labPhotoID = stem
		}
	}

	vaultRoot := VaultRootFromAssetsDir(assetsDir)
	absRoot, _ := filepath.Abs(vaultRoot)
	absSrc, _ := filepath.Abs(srcClean)
	isAssetsSubdir := strings.EqualFold(filepath.Base(filepath.Clean(assetsDir)), "assets")

	var targetAbs, relKey string
	// Keep images already inside the Vault in-place so project `data/` images are never duplicated into `assets/`.
	if relInside, rErr := filepath.Rel(absRoot, absSrc); rErr == nil && relInside != "" && !strings.HasPrefix(relInside, "..") && !filepath.IsAbs(relInside) {
		targetAbs = absSrc
		relKey = NormalizeGalleryRelKey(relInside)
	} else {
		targetName := labPhotoID + ext
		targetAbs = filepath.Join(assetsDir, targetName)
		absDst, _ := filepath.Abs(targetAbs)
		if !strings.EqualFold(filepath.Clean(absSrc), filepath.Clean(absDst)) {
			if err := copyFileAtomic(srcClean, targetAbs); err != nil {
				return out, err
			}
		}
		if isAssetsSubdir {
			relKey = "assets/" + targetName
		} else {
			relKey = targetName
		}
	}

	meta.Schema = MetadataSchema
	meta.LabPhotoID = labPhotoID
	if meta.Raw.Format == "" {
		meta.Raw.Format = "imported_" + strings.TrimPrefix(ext, ".")
	}
	if meta.Experiment.CapturedAt == "" {
		meta.Experiment.CapturedAt = time.Now().Format(time.RFC3339)
	}
	if meta.Experiment.FrameRole == "" {
		meta.Experiment.FrameRole = RoleSample
	}
	if meta.Calibration.ColorSpacePreview == "" {
		meta.Calibration.ColorSpacePreview = "sRGB"
	}
	if strings.TrimSpace(meta.Experiment.Bucket) == "" {
		meta.Experiment.Bucket = BucketDarkroom
	}
	if meta.Experiment.DHash == 0 {
		if h, hErr := ComputeFileDHash(targetAbs); hErr == nil && h != 0 {
			meta.Experiment.DHash = h
		}
	}

	if err := UpsertGalleryMeta(vaultRoot, relKey, meta); err != nil {
		return out, err
	}
	out.LabPhotoID = labPhotoID
	out.PreviewRel = "./" + relKey
	out.PreviewAbs = targetAbs
	out.MetaRel = vaultSystemDirName + "/" + GalleryMetaFileName
	out.MetaAbs = GalleryMetaPath(vaultRoot)
	out.Meta = meta
	return out, nil
}

// ScanLabGallery enumerates all vault gallery images (recursively aggregating `<Vault>/assets/**`
// and project `<project>/data/**`, backed by central `.asterlab/gallery_meta.json` and read-only
// legacy `.asterphoto.json` fallback) newest-first.
func ScanLabGallery(assetsDir string) []GalleryItem {
	clean := filepath.Clean(strings.TrimSpace(assetsDir))
	if clean == "" || clean == "." {
		return nil
	}
	vaultRoot := VaultRootFromAssetsDir(clean)
	return ScanVaultGallery(VaultGalleryScanOptions{VaultRoot: vaultRoot})
}

// ExportBundleReport summarizes files packaged for Lightroom / ImageJ / journal submission.
type ExportBundleReport struct {
	DestDir       string
	CSVPath       string
	ShotCount     int
	RawCount      int
	ExportedFiles []string
}

// ExportBatchBundle copies all photos matching batchID (or all lab photos if batchID == "")
// into destDir together with README_calibration.csv for external pro software ingestion.
func ExportBatchBundle(assetsDir, batchID, destDir string) (ExportBundleReport, error) {
	var rep ExportBundleReport
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return rep, err
	}
	rep.DestDir = destDir
	gallery := ScanLabGallery(assetsDir)
	var rows [][]string
	rows = append(rows, []string{
		"lab_photo_id", "batch_id", "role", "raw_format", "preview_file", "raw_file",
		"iso", "shutter_s", "wb_kelvin", "wb_gains_rgb", "focus_pos",
		"pitch_deg", "roll_deg", "captured_at", "raw_sha256",
	})
	for _, it := range gallery {
		if batchID != "" && it.Meta.Experiment.BatchID != batchID {
			continue
		}
		rep.ShotCount++
		prevName := ""
		if it.PreviewAbs != "" {
			prevName = filepath.Base(it.PreviewAbs)
			dst := filepath.Join(destDir, prevName)
			if err := copyFileAtomic(it.PreviewAbs, dst); err != nil {
				return rep, err
			}
			rep.ExportedFiles = append(rep.ExportedFiles, dst)
		}
		rawName := ""
		if it.RawAbs != "" {
			rawName = filepath.Base(it.RawAbs)
			dst := filepath.Join(destDir, rawName)
			if err := copyFileAtomic(it.RawAbs, dst); err != nil {
				return rep, err
			}
			rep.RawCount++
			rep.ExportedFiles = append(rep.ExportedFiles, dst)
		}
		// Materialize calibration JSON into the external export bundle directory (never into the Vault).
		dstMeta := filepath.Join(destDir, it.LabPhotoID+".asterphoto.json")
		if err := WriteSidecarJSON(dstMeta, it.Meta); err != nil {
			return rep, err
		}
		rep.ExportedFiles = append(rep.ExportedFiles, dstMeta)
		rows = append(rows, []string{
			it.LabPhotoID,
			it.Meta.Experiment.BatchID,
			it.Meta.Experiment.FrameRole,
			it.Meta.Raw.Format,
			prevName,
			rawName,
			fmt.Sprintf("%.0f", it.Meta.Exposure.ISO),
			fmt.Sprintf("%.6f", it.Meta.Exposure.ShutterS),
			fmt.Sprintf("%.0f", it.Meta.Exposure.WBKelvinEst),
			fmt.Sprintf("[%.4f %.4f %.4f]", it.Meta.Exposure.WBRGBGains[0], it.Meta.Exposure.WBRGBGains[1], it.Meta.Exposure.WBRGBGains[2]),
			fmt.Sprintf("%.4f", it.Meta.Geometry.FocusLensPosition),
			fmt.Sprintf("%.2f", it.Meta.Geometry.IMUPitchDeg),
			fmt.Sprintf("%.2f", it.Meta.Geometry.IMURollDeg),
			it.Meta.Experiment.CapturedAt,
			it.Meta.Raw.RawSHA256,
		})
	}
	csvPath := filepath.Join(destDir, "README_calibration.csv")
	f, err := os.OpenFile(csvPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return rep, err
	}
	w := csv.NewWriter(f)
	if err := w.WriteAll(rows); err != nil {
		f.Close()
		return rep, err
	}
	w.Flush()
	if err := f.Close(); err != nil {
		return rep, err
	}
	rep.CSVPath = csvPath
	rep.ExportedFiles = append(rep.ExportedFiles, csvPath)
	return rep, nil
}
