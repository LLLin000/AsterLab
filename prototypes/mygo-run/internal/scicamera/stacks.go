package scicamera

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "golang.org/x/image/tiff"
)

// DefaultNearDupMaxDist is the default Hamming distance threshold for 64-bit dHash
// near-duplicate detection (<= 6 bits differing out of 64).
const DefaultNearDupMaxDist = 6

// SampleStack groups burst shots belonging to the same (ExperimentPath, SampleKey).
// Standalone shots with an empty SampleKey become single-item stacks keyed by LabPhotoID.
type SampleStack struct {
	Key            string
	ExperimentPath string
	SampleKey      string
	Cover          GalleryItem
	Items          []GalleryItem
	ActiveCount    int
	RejectedCount  int
}

func itemExperimentKey(it GalleryItem) string {
	if s := strings.TrimSpace(it.ExperimentPath); s != "" {
		return s
	}
	return strings.TrimSpace(it.Meta.Experiment.ExperimentID)
}

func stackKeyForItem(it GalleryItem) (stackKey, expKey, sampleKey string, grouped bool) {
	sampleKey = strings.TrimSpace(it.Meta.Experiment.SampleKey)
	expKey = itemExperimentKey(it)
	if sampleKey == "" {
		return "single|" + it.LabPhotoID, expKey, "", false
	}
	return expKey + "|" + sampleKey, expKey, sampleKey, true
}

// QualityScore scores a scientific capture for automatic best-shot cover recommendation.
// Higher BlurLaplacianScore (sharper) and lower HighlightClippedPct (less blown highlights)
// yield higher scores.
func QualityScore(it GalleryItem) float64 {
	return it.Meta.Calibration.BlurLaplacianScore - it.Meta.Calibration.HighlightClippedPct*5.0
}

func betterAutoCover(a, b GalleryItem) bool {
	sa, sb := QualityScore(a), QualityScore(b)
	if sa != sb {
		return sa > sb
	}
	ca, cb := strings.TrimSpace(a.Meta.Experiment.CapturedAt), strings.TrimSpace(b.Meta.Experiment.CapturedAt)
	if ca != cb {
		return ca > cb
	}
	return a.LabPhotoID > b.LabPhotoID
}

// BuildSampleStacks aggregates items sharing the same (ExperimentPath, SampleKey)
// while keeping ungrouped items (empty SampleKey) as standalone 1-item stacks.
// Order of returned stacks follows first appearance in items.
func BuildSampleStacks(items []GalleryItem) []SampleStack {
	if len(items) == 0 {
		return nil
	}
	stacks := make([]SampleStack, 0, len(items))
	idxByKey := make(map[string]int, len(items))

	for _, it := range items {
		sk, expKey, sampleKey, grouped := stackKeyForItem(it)
		idx, exists := idxByKey[sk]
		if !exists || !grouped {
			idx = len(stacks)
			idxByKey[sk] = idx
			stacks = append(stacks, SampleStack{
				Key:            sk,
				ExperimentPath: expKey,
				SampleKey:      sampleKey,
				Items:          []GalleryItem{it},
			})
			continue
		}
		stacks[idx].Items = append(stacks[idx].Items, it)
	}

	for i := range stacks {
		st := &stacks[i]
		coverIdx := -1
		manualPickIdx := -1
		active := 0
		rejected := 0

		for j, it := range st.Items {
			status := strings.TrimSpace(it.Meta.Experiment.PickStatus)
			if status == PickStatusRejected {
				rejected++
				continue
			}
			active++
			if status == PickStatusPick {
				if manualPickIdx < 0 || betterAutoCover(it, st.Items[manualPickIdx]) {
					manualPickIdx = j
				}
			}
			if coverIdx < 0 || betterAutoCover(it, st.Items[coverIdx]) {
				coverIdx = j
			}
		}

		if manualPickIdx >= 0 {
			coverIdx = manualPickIdx
		} else if coverIdx < 0 {
			// All shots rejected: keep the first item as cover so nothing vanishes silently.
			coverIdx = 0
		}

		st.ActiveCount = active
		st.RejectedCount = rejected
		st.Cover = st.Items[coverIdx]

		// Order strip items: Cover first, then active alternatives by quality, then rejected.
		coverID := st.Cover.LabPhotoID
		sort.SliceStable(st.Items, func(a, b int) bool {
			ia, ib := st.Items[a], st.Items[b]
			aCov := ia.LabPhotoID == coverID
			bCov := ib.LabPhotoID == coverID
			if aCov != bCov {
				return aCov
			}
			aRej := strings.TrimSpace(ia.Meta.Experiment.PickStatus) == PickStatusRejected
			bRej := strings.TrimSpace(ib.Meta.Experiment.PickStatus) == PickStatusRejected
			if aRej != bRej {
				return !aRej
			}
			return betterAutoCover(ia, ib)
		})
	}
	return stacks
}

// SidecarPathForItem resolves the `.asterphoto.json` sidecar path for a GalleryItem.
func SidecarPathForItem(it GalleryItem) string {
	dir := ""
	if it.PreviewAbs != "" {
		dir = filepath.Dir(it.PreviewAbs)
	} else if it.RawAbs != "" {
		dir = filepath.Dir(it.RawAbs)
	}
	if dir == "" || it.LabPhotoID == "" {
		return ""
	}
	return filepath.Join(dir, it.LabPhotoID+".asterphoto.json")
}

// ApplyStackPick sets targetID as "pick" and marks all other non-rejected siblings
// in the same stack as "archived". Rejected siblings remain "rejected".
// Returns the modified items that changed status so callers can persist their sidecars.
func ApplyStackPick(stack SampleStack, targetID string) []GalleryItem {
	var changed []GalleryItem
	for _, it := range stack.Items {
		cur := strings.TrimSpace(it.Meta.Experiment.PickStatus)
		next := cur
		if it.LabPhotoID == targetID {
			next = PickStatusPick
		} else if cur != PickStatusRejected {
			next = PickStatusArchived
		}
		if next != cur {
			it.Meta.Experiment.PickStatus = next
			changed = append(changed, it)
		}
	}
	return changed
}

// RemoveRejectedFromStack deletes preview/raw/legacy-sidecar files AND central gallery metadata
// ONLY for items marked PickStatusRejected in stack, strictly preserving pick/archived/unmarked shots.
func RemoveRejectedFromStack(stack SampleStack) (int, error) {
	removed := 0
	var firstErr error
	for _, it := range stack.Items {
		if strings.TrimSpace(it.Meta.Experiment.PickStatus) != PickStatusRejected {
			continue
		}
		paths := []string{it.PreviewAbs, it.RawAbs, SidecarPathForItem(it)}
		deletedAny := false
		for _, p := range paths {
			if strings.TrimSpace(p) == "" {
				continue
			}
			if err := os.Remove(p); err != nil {
				if !os.IsNotExist(err) && firstErr == nil {
					firstErr = err
				}
				continue
			}
			deletedAny = true
		}
		// Also purge central `.asterlab/gallery_meta.json` record if derivable.
		dir := ""
		if it.PreviewAbs != "" {
			dir = filepath.Dir(it.PreviewAbs)
		} else if it.RawAbs != "" {
			dir = filepath.Dir(it.RawAbs)
		}
		if dir != "" {
			vaultRoot := VaultRootFromAssetsDir(dir)
			key := it.RelPath
			if key == "" {
				key = it.LabPhotoID
			}
			_ = DeleteGalleryMeta(vaultRoot, key)
		}
		if deletedAny {
			removed++
		}
	}
	return removed, firstErr
}

// AddRefDoc appends docRef to meta.Experiment.RefDocs if not already present.
// Returns true if the slice changed.
func AddRefDoc(meta *PhotoMetadata, docRef string) bool {
	if meta == nil {
		return false
	}
	norm := strings.TrimSpace(filepath.ToSlash(strings.ReplaceAll(docRef, "\\", "/")))
	if norm == "" {
		return false
	}
	for _, existing := range meta.Experiment.RefDocs {
		if strings.EqualFold(strings.TrimSpace(filepath.ToSlash(strings.ReplaceAll(existing, "\\", "/"))), norm) {
			return false
		}
	}
	meta.Experiment.RefDocs = append(meta.Experiment.RefDocs, norm)
	return true
}

// ComputeImageDHash computes a pure-Go 64-bit difference hash (9x8 grayscale gradient).
// Each of the 64 bits is set when luma(x, y) > luma(x+1, y).
func ComputeImageDHash(img image.Image) uint64 {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 0
	}

	const gridW = 9
	const gridH = 8
	var grid [gridH][gridW]float64

	for gy := 0; gy < gridH; gy++ {
		y0 := b.Min.Y + (gy*h)/gridH
		y1 := b.Min.Y + ((gy+1)*h)/gridH
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > b.Max.Y {
			y1 = b.Max.Y
		}
		for gx := 0; gx < gridW; gx++ {
			x0 := b.Min.X + (gx*w)/gridW
			x1 := b.Min.X + ((gx+1)*w)/gridW
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > b.Max.X {
				x1 = b.Max.X
			}
			var sum float64
			var count int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, bl, _ := img.At(x, y).RGBA()
					// BT.709 luminance in [0..65535].
					lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)
					sum += lum
					count++
				}
			}
			if count > 0 {
				grid[gy][gx] = sum / float64(count)
			}
		}
	}

	var hash uint64
	var bit uint
	for gy := 0; gy < gridH; gy++ {
		for gx := 0; gx < gridW-1; gx++ {
			if grid[gy][gx] > grid[gy][gx+1] {
				hash |= uint64(1) << bit
			}
			bit++
		}
	}
	return hash
}

// ComputeFileDHash decodes an image file and returns its 64-bit perceptual dHash.
func ComputeFileDHash(path string) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return 0, err
	}
	return ComputeImageDHash(img), nil
}

// DHashDistance returns the Hamming distance (0..64) between two 64-bit dHashes.
func DHashDistance(a, b uint64) int {
	return bits.OnesCount64(a ^ b)
}

// FindNearDuplicates identifies exact SHA-256 matches and perceptual dHash matches
// within maxDist Hamming distance (default DefaultNearDupMaxDist when maxDist < 0).
// Returns map[LabPhotoID] -> sorted list of matching LabPhotoIDs.
func FindNearDuplicates(items []GalleryItem, maxDist int) map[string][]string {
	if maxDist < 0 {
		maxDist = DefaultNearDupMaxDist
	}
	if len(items) < 2 {
		return nil
	}
	dupSets := make(map[string]map[string]struct{})
	addPair := func(a, b string) {
		if a == "" || b == "" || a == b {
			return
		}
		if dupSets[a] == nil {
			dupSets[a] = make(map[string]struct{})
		}
		dupSets[a][b] = struct{}{}
		if dupSets[b] == nil {
			dupSets[b] = make(map[string]struct{})
		}
		dupSets[b][a] = struct{}{}
	}

	for i := 0; i < len(items); i++ {
		shaI := strings.TrimSpace(strings.ToLower(items[i].Meta.Raw.RawSHA256))
		dI := items[i].Meta.Experiment.DHash
		for j := i + 1; j < len(items); j++ {
			shaJ := strings.TrimSpace(strings.ToLower(items[j].Meta.Raw.RawSHA256))
			dJ := items[j].Meta.Experiment.DHash
			exactSHA := shaI != "" && shaI == shaJ
			nearHash := dI != 0 && dJ != 0 && DHashDistance(dI, dJ) <= maxDist
			if exactSHA || nearHash {
				addPair(items[i].LabPhotoID, items[j].LabPhotoID)
			}
		}
	}

	if len(dupSets) == 0 {
		return nil
	}
	out := make(map[string][]string, len(dupSets))
	for id, set := range dupSets {
		list := make([]string, 0, len(set))
		for other := range set {
			list = append(list, other)
		}
		sort.Strings(list)
		out[id] = list
	}
	return out
}
