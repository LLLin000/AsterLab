package shell

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/modules/runs"

	asternous "github.com/LLLin000/AsterNous"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const nousRefCacheTTL = 2 * time.Second

type nousRefSnapshot struct {
	mu           sync.Mutex
	fetchedAt    time.Time
	pantryItems  []runs.PantryItem
	pantryBoxes  []tools.PantryBox
	cages        []tools.VivariumCage
	galleryItems []scicamera.GalleryItem
}

var (
	nousRefCaches     weakShellMap[*nousRefSnapshot]
	nousPlateIDLineRe = regexp.MustCompile(`(?m)^\s*(?:plate_id|id)\s*:\s*["']?([A-Za-z0-9._-]+)["']?`)
)

func (s *Shell) ensureNousRefSnapshot() *nousRefSnapshot {
	if snap, ok := nousRefCaches.get(s); ok && snap != nil {
		return snap
	}
	snap := &nousRefSnapshot{}
	nousRefCaches.set(s, snap)
	return snap
}

func (s *Shell) invalidateNousRefCache() {
	if s == nil {
		return
	}
	if snap, ok := nousRefCaches.get(s); ok && snap != nil {
		snap.mu.Lock()
		snap.fetchedAt = time.Time{}
		snap.mu.Unlock()
	}
}

func (s *Shell) refreshNousRefSnapshotLocked(snap *nousRefSnapshot) {
	if !snap.fetchedAt.IsZero() && time.Since(snap.fetchedAt) < nousRefCacheTTL {
		return
	}
	bridge := s.nousWorkspaceBridge()
	if bridge == nil {
		snap.pantryItems = nil
		snap.pantryBoxes = nil
		snap.cages = nil
		snap.galleryItems = nil
		snap.fetchedAt = time.Now()
		return
	}
	if ledger, _, boxes, err := bridge.ListPantry(); err == nil {
		snap.pantryItems = append([]runs.PantryItem(nil), ledger.Items...)
		snap.pantryBoxes = append([]tools.PantryBox(nil), boxes...)
	}
	if cages, err := bridge.ListVivariumCages(); err == nil {
		snap.cages = append([]tools.VivariumCage(nil), cages...)
	}
	if photos, err := bridge.ListGalleryPhotos(""); err == nil {
		snap.galleryItems = append([]scicamera.GalleryItem(nil), photos...)
	}
	snap.fetchedAt = time.Now()
}

// nousDraftStoragePath returns <vault>/.asterlab/nous_drafts.json when a vault
// root is configured so unsent composer drafts survive app restart.
func (s *Shell) nousDraftStoragePath() string {
	if s == nil {
		return ""
	}
	vp := strings.TrimSpace(s.VaultPathInput)
	if vp == "" {
		return ""
	}
	return filepath.Join(vp, ".asterlab", "nous_drafts.json")
}

func cloneActivePageContext(ctx asternous.ActivePageContext) asternous.ActivePageContext {
	if len(ctx.SelectedURIs) > 0 {
		ctx.SelectedURIs = append([]string(nil), ctx.SelectedURIs...)
	}
	return ctx
}

func (s *Shell) rememberScientificPageContext(ctx asternous.ActivePageContext) asternous.ActivePageContext {
	if s != nil {
		s.lastScientificPageCtx = cloneActivePageContext(ctx)
	}
	return ctx
}

// BuildActivePageContext projects the user's currently active AsterLab page,
// document mode, focus step, and live selections (vivarium cages, pantry items,
// gallery photo, or active document selection) into AsterNous's KV-cache-safe
// ActivePageContext. When a main-workspace TabChat is active, it preserves the
// last non-chat scientific page/document context (or returns zero if none yet)
// rather than showing a self-referential pill for the chat tab itself.
func (s *Shell) BuildActivePageContext() asternous.ActivePageContext {
	if s == nil {
		return asternous.ActivePageContext{}
	}
	if s.IsKRTModalOpen != nil && s.IsKRTModalOpen() {
		return s.rememberScientificPageContext(asternous.ActivePageContext{
			PageKind:     "krt",
			PageTitle:    "关键资源表",
			SelectedURIs: []string{"krt://table"},
		})
	}
	if s.VaultSettingsOpen {
		return asternous.ActivePageContext{
			PageKind:  "settings",
			PageTitle: "设置",
		}
	}

	bridge := s.nousWorkspaceBridge()
	tab := s.ActiveTab()
	if tab == nil {
		return asternous.ActivePageContext{
			PageKind:  "home",
			PageTitle: "主页",
		}
	}

	switch tab.Kind {
	case TabHome:
		return asternous.ActivePageContext{
			PageKind:  "home",
			PageTitle: "主页",
		}
	case TabCalendar:
		ctx := asternous.ActivePageContext{
			PageKind:  "calendar",
			PageTitle: "实验日程",
		}
		if d := strings.TrimSpace(s.SelectedDate); d != "" {
			ctx.SelectedSummary = d
			ctx.SelectedURIs = []string{"calendar://date/" + d}
		}
		return s.rememberScientificPageContext(ctx)
	case TabGallery:
		ctx := asternous.ActivePageContext{
			PageKind:  "gallery",
			PageTitle: "科研图库",
		}
		if bridge != nil {
			ids := bridge.SelectedGalleryIDs()
			if len(ids) > 0 {
				ctx.SelectedURIs = make([]string, 0, len(ids))
				for _, id := range ids {
					if clean := strings.TrimSpace(id); clean != "" {
						ctx.SelectedURIs = append(ctx.SelectedURIs, "gallery://photo/"+clean)
					}
				}
				if len(ctx.SelectedURIs) == 1 {
					ctx.SelectedSummary = "已选 1 张图片"
				} else if len(ctx.SelectedURIs) > 1 {
					ctx.SelectedSummary = fmt.Sprintf("已选 %d 张图片", len(ctx.SelectedURIs))
				}
			}
		}
		return s.rememberScientificPageContext(ctx)
	case TabPantry, TabWorkbench:
		sub := strings.ToLower(strings.TrimSpace(s.ActiveWorkbenchSubTarget))
		isVivarium := sub == tools.SubTargetVivarium || strings.HasPrefix(sub, "cage:")
		var vivIDs, pantryIDs []string
		if bridge != nil {
			vivIDs = bridge.SelectedVivariumCageIDs()
			pantryIDs = bridge.SelectedPantryIDs()
		}
		if !isVivarium && sub == "" && len(vivIDs) > 0 && len(pantryIDs) == 0 {
			isVivarium = true
		}
		if isVivarium {
			ctx := asternous.ActivePageContext{
				PageKind:  "vivarium",
				PageTitle: "动物房",
			}
			for _, id := range vivIDs {
				if clean := strings.TrimSpace(id); clean != "" {
					ctx.SelectedURIs = append(ctx.SelectedURIs, "vivarium://cage/"+clean)
				}
			}
			if len(ctx.SelectedURIs) > 0 {
				ctx.SelectedSummary = fmt.Sprintf("已选 %d 个笼位", len(ctx.SelectedURIs))
			}
			return s.rememberScientificPageContext(ctx)
		}
		ctx := asternous.ActivePageContext{
			PageKind:  "pantry",
			PageTitle: "储藏室",
		}
		for _, id := range pantryIDs {
			if clean := strings.TrimSpace(id); clean != "" {
				ctx.SelectedURIs = append(ctx.SelectedURIs, "pantry://item/"+clean)
			}
		}
		if len(ctx.SelectedURIs) > 0 {
			ctx.SelectedSummary = fmt.Sprintf("已选 %d 项试剂", len(ctx.SelectedURIs))
		}
		return s.rememberScientificPageContext(ctx)
	case TabChat:
		return cloneActivePageContext(s.lastScientificPageCtx)
	default:
		// TabFile: distinguish non-note polyglot assets (CSV/TSV/PDF/image read-only preview)
		// from scientific note documents (.md) so stale .md outline/selection never leaks.
		rel := strings.TrimSpace(tab.FilePath)
		if rel != "" && !vault.IsNoteFileName(rel) {
			ctx := asternous.ActivePageContext{
				PageKind:     "file_preview",
				PageTitle:    firstNonEmptyStr(tab.Title, filepath.Base(rel), "文件预览"),
				SelectedURIs: []string{"vault://" + filepath.ToSlash(rel)},
			}
			return s.rememberScientificPageContext(ctx)
		}
		// Scientific note TabFile (Design editor vs Bench Run mode)
		modeLab := tab.Mode == ModeLab
		kind := "editor"
		if modeLab {
			kind = "run"
		}
		docPath := s.nousDocProviderPath()
		ctx := asternous.ActivePageContext{
			PageKind:  kind,
			PageTitle: firstNonEmptyStr(tab.Title, fileStem(tab.FilePath), "实验文档"),
			DocPath:   docPath,
			ModeLab:   modeLab,
		}
		if rel != "" {
			ctx.SelectedURIs = []string{"vault://" + filepath.ToSlash(rel)}
		}
		for _, step := range s.OutlineSteps {
			if step.Active {
				ctx.FocusStep = firstNonEmptyStr(step.Title, step.ID)
				break
			}
		}
		sel := strings.TrimSpace(s.activeNousPendingSelection())
		if sel == "" && s.NousActiveSelection != nil {
			sel = strings.TrimSpace(s.NousActiveSelection())
		}
		if sel != "" {
			ctx.SelectedSummary = sel
		}
		return s.rememberScientificPageContext(ctx)
	}
}

func formatVivariumCageSubtitle(cg tools.VivariumCage) string {
	var parts []string
	if strain := strings.TrimSpace(cg.Strain); strain != "" {
		parts = append(parts, strain)
	}
	sexCount := ""
	switch {
	case cg.MaleCount > 0 && cg.FemaleCount > 0:
		sexCount = fmt.Sprintf("%d♂%d♀", cg.MaleCount, cg.FemaleCount)
	case cg.MaleCount > 0:
		sexCount = fmt.Sprintf("%d♂", cg.MaleCount)
	case cg.FemaleCount > 0:
		sexCount = fmt.Sprintf("%d♀", cg.FemaleCount)
	}
	if sexCount != "" {
		parts = append(parts, sexCount)
	}
	if age := formatCageAgeZH(cg.DOB); age != "" {
		parts = append(parts, age)
	}
	loc := strings.TrimSpace(strings.Join(nonEmptyStrs(cg.Room, cg.RackPos), " "))
	if loc != "" {
		parts = append(parts, loc)
	}
	return strings.Join(parts, " · ")
}

func formatCageAgeZH(dob string) string {
	raw := strings.TrimSpace(dob)
	if raw == "" {
		return ""
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return ""
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	days := int(math.Round(today.Sub(t).Hours() / 24))
	if days < 0 {
		return ""
	}
	if days < 14 {
		return fmt.Sprintf("%d天龄", days)
	}
	return fmt.Sprintf("%d周龄", days/7)
}

func nonEmptyStrs(items ...string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if t := strings.TrimSpace(it); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func nousRefMatches(query string, fields ...string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return true
	}
	qLower := strings.ToLower(q)
	for _, f := range fields {
		if f == "" {
			continue
		}
		if strings.Contains(strings.ToLower(f), qLower) {
			return true
		}
		if _, ok := FuzzyMatch(f, q); ok {
			return true
		}
	}
	return false
}

// queryNousReferences backs the composer's URI-native `@` reference picker
// across all read URI domains using fast cached workspace data.
func (s *Shell) queryNousReferences(scope, query string) []nousui.ReferenceCandidate {
	if s == nil {
		return nil
	}
	sc := strings.ToLower(strings.TrimSpace(scope))
	qTrim := strings.TrimSpace(query)

	snap := s.ensureNousRefSnapshot()
	snap.mu.Lock()
	s.refreshNousRefSnapshotLocked(snap)
	pantryItems := snap.pantryItems
	pantryBoxes := snap.pantryBoxes
	cages := snap.cages
	galleryItems := snap.galleryItems
	snap.mu.Unlock()

	perDomainCap := 12
	if sc == "" {
		perDomainCap = 3
	}
	maxTotal := 18

	var out []nousui.ReferenceCandidate
	seenURIs := make(map[string]bool)
	appendCapped := func(items []nousui.ReferenceCandidate, capN int) {
		added := 0
		for i := 0; i < len(items) && added < capN && len(out) < maxTotal; i++ {
			uriKey := strings.ToLower(strings.TrimSpace(items[i].URI))
			if uriKey != "" {
				if seenURIs[uriKey] {
					continue
				}
				seenURIs[uriKey] = true
			}
			out = append(out, items[i])
			added++
		}
	}

	normVaultRel := func(raw string) string {
		p := strings.TrimSpace(raw)
		if p == "" {
			return ""
		}
		p = filepath.ToSlash(filepath.Clean(p))
		p = strings.TrimPrefix(p, "./")
		p = strings.TrimLeft(p, "/")
		return strings.ToLower(p)
	}
	isImageRelPath := func(rel string) bool {
		switch strings.ToLower(filepath.Ext(strings.TrimSpace(rel))) {
		case ".png", ".jpg", ".jpeg", ".webp", ".tif", ".tiff", ".bmp", ".gif":
			return true
		}
		return false
	}

	galleryRelSet := make(map[string]bool)
	galleryBaseSet := make(map[string]bool)
	vaultRoot := strings.TrimSpace(s.VaultPathInput)
	recordGalleryPath := func(raw string) {
		n := normVaultRel(raw)
		if n == "" || n == "." {
			return
		}
		galleryRelSet[n] = true
		if base := strings.ToLower(strings.TrimSpace(filepath.Base(n))); base != "" && base != "." {
			galleryBaseSet[base] = true
			if stem := strings.ToLower(strings.TrimSpace(fileStem(base))); stem != "" {
				galleryBaseSet[stem] = true
			}
		}
	}
	for _, it := range galleryItems {
		if id := strings.ToLower(strings.TrimSpace(it.LabPhotoID)); id != "" {
			galleryBaseSet[id] = true
		}
		recordGalleryPath(it.RelPath)
		recordGalleryPath(it.PreviewRel)
		recordGalleryPath(it.RawRel)
		if vaultRoot != "" {
			if it.PreviewAbs != "" {
				if rel, err := filepath.Rel(vaultRoot, it.PreviewAbs); err == nil && !strings.HasPrefix(rel, "..") {
					recordGalleryPath(rel)
				}
			}
			if it.RawAbs != "" {
				if rel, err := filepath.Rel(vaultRoot, it.RawAbs); err == nil && !strings.HasPrefix(rel, "..") {
					recordGalleryPath(rel)
				}
			}
		}
	}

	include := func(aliases ...string) bool {
		if sc == "" {
			return true
		}
		for _, a := range aliases {
			if sc == a {
				return true
			}
		}
		return false
	}

	// 1. vault / file -> vault://<relpath> (notes + data/ CSV/PNG/PDF assets)
	if include("vault", "file") {
		var vaultCands []nousui.ReferenceCandidate
		seenVaultRel := make(map[string]bool)
		for _, f := range s.VaultFiles {
			if f.IsTemplate {
				continue
			}
			rel := strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(f.RelPath)), "/")
			if rel == "" {
				continue
			}
			relKey := normVaultRel(rel)
			if seenVaultRel[relKey] {
				continue
			}
			seenVaultRel[relKey] = true
			// In unscoped global `@`, deduplicate image assets that are already
			// surfaced under `实验图库` (gallery) so the same figure never appears twice.
			if sc == "" && len(galleryItems) > 0 && isImageRelPath(rel) {
				baseKey := strings.ToLower(strings.TrimSpace(filepath.Base(rel)))
				stemKey := strings.ToLower(strings.TrimSpace(fileStem(rel)))
				if galleryRelSet[relKey] || galleryBaseSet[baseKey] || galleryBaseSet[stemKey] {
					continue
				}
			}
			fallbackName := fileStem(rel)
			if f.IsAsset {
				fallbackName = filepath.Base(rel)
			}
			title := firstNonEmptyStr(f.Title, f.Name, fallbackName)
			sub := strings.Join(nonEmptyStrs(rel, f.Date), " · ")
			uri := "vault://" + rel
			if !nousRefMatches(qTrim, title, rel, f.Folder, f.Date, uri) {
				continue
			}
			vaultCands = append(vaultCands, nousui.ReferenceCandidate{
				Kind:     "vault",
				Label:    title,
				Subtitle: sub,
				URI:      uri,
			})
			if len(vaultCands) >= perDomainCap {
				break
			}
		}
		appendCapped(vaultCands, perDomainCap)
	}

	// 2. pantry -> pantry://item/<id> and pantry://box/<id>
	if include("pantry") {
		var pantryCands []nousui.ReferenceCandidate
		if len(pantryItems) > 0 {
			for _, it := range pantryItems {
				if strings.TrimSpace(it.ID) == "" {
					continue
				}
				label := firstNonEmptyStr(it.Name, it.ID)
				sub := strings.Join(nonEmptyStrs(it.Location, it.LabelCode, it.ExpiresOn), " · ")
				uri := "pantry://item/" + it.ID
				if !nousRefMatches(qTrim, label, sub, it.ID, it.LabelCode, uri) {
					continue
				}
				pantryCands = append(pantryCands, nousui.ReferenceCandidate{
					Kind:     "pantry",
					Label:    label,
					Subtitle: sub,
					URI:      uri,
				})
				if len(pantryCands) >= perDomainCap {
					break
				}
			}
		} else {
			for _, it := range s.PantryItems {
				if strings.TrimSpace(it.ID) == "" {
					continue
				}
				label := firstNonEmptyStr(it.Name, it.ID)
				sub := strings.Join(nonEmptyStrs(it.Location, it.CatalogNumber, it.LotNumber), " · ")
				uri := "pantry://item/" + it.ID
				if !nousRefMatches(qTrim, label, sub, it.ID, uri) {
					continue
				}
				pantryCands = append(pantryCands, nousui.ReferenceCandidate{
					Kind:     "pantry",
					Label:    label,
					Subtitle: sub,
					URI:      uri,
				})
				if len(pantryCands) >= perDomainCap {
					break
				}
			}
		}
		for _, box := range pantryBoxes {
			if len(pantryCands) >= perDomainCap {
				break
			}
			if strings.TrimSpace(box.ID) == "" {
				continue
			}
			label := firstNonEmptyStr(box.Name, box.ID)
			dims := ""
			if box.Rows > 0 && box.Cols > 0 {
				dims = fmt.Sprintf("%d×%d", box.Rows, box.Cols)
			}
			sub := strings.Join(nonEmptyStrs("冻存盒", box.ZoneKey, box.ShelfPos, box.Rack, dims), " · ")
			uri := "pantry://box/" + box.ID
			if !nousRefMatches(qTrim, label, sub, box.ID, uri) {
				continue
			}
			pantryCands = append(pantryCands, nousui.ReferenceCandidate{
				Kind:     "pantry",
				Label:    label,
				Subtitle: sub,
				URI:      uri,
			})
		}
		appendCapped(pantryCands, perDomainCap)
	}

	// 3. vivarium / cage -> vivarium://cage/<id>
	if include("vivarium", "cage") {
		var vivCands []nousui.ReferenceCandidate
		if len(cages) > 0 {
			for _, cg := range cages {
				if strings.TrimSpace(cg.ID) == "" {
					continue
				}
				label := firstNonEmptyStr(cg.CageCode, cg.Strain, cg.ID)
				sub := formatVivariumCageSubtitle(cg)
				uri := "vivarium://cage/" + cg.ID
				if !nousRefMatches(qTrim, label, sub, cg.ID, cg.Strain, cg.Genotype, cg.Room, uri) {
					continue
				}
				vivCands = append(vivCands, nousui.ReferenceCandidate{
					Kind:     "vivarium",
					Label:    label,
					Subtitle: sub,
					URI:      uri,
				})
				if len(vivCands) >= perDomainCap {
					break
				}
			}
		} else {
			for _, cg := range s.PaletteCages {
				if strings.TrimSpace(cg.ID) == "" {
					continue
				}
				label := firstNonEmptyStr(cg.Code, cg.Strain, cg.ID)
				cnt := ""
				if cg.Count > 0 {
					cnt = fmt.Sprintf("%d只", cg.Count)
				}
				sub := strings.Join(nonEmptyStrs(cg.Strain, cg.Species, cnt, cg.Location), " · ")
				uri := "vivarium://cage/" + cg.ID
				if !nousRefMatches(qTrim, label, sub, cg.ID, cg.Strain, cg.Location, uri) {
					continue
				}
				vivCands = append(vivCands, nousui.ReferenceCandidate{
					Kind:     "vivarium",
					Label:    label,
					Subtitle: sub,
					URI:      uri,
				})
				if len(vivCands) >= perDomainCap {
					break
				}
			}
		}
		appendCapped(vivCands, perDomainCap)
	}

	// 4. cal / calendar -> calendar://event/<id>
	if include("cal", "calendar") {
		var calCands []nousui.ReferenceCandidate
		for _, ev := range s.CalendarEvents {
			if strings.TrimSpace(ev.ID) == "" {
				continue
			}
			label := firstNonEmptyStr(ev.Title, ev.ID)
			sub := strings.Join(nonEmptyStrs(ev.DateYMD, ev.Subtitle), " · ")
			uri := "calendar://event/" + ev.ID
			if !nousRefMatches(qTrim, label, sub, ev.DateYMD, ev.ID, uri) {
				continue
			}
			calCands = append(calCands, nousui.ReferenceCandidate{
				Kind:     "calendar",
				Label:    label,
				Subtitle: sub,
				URI:      uri,
			})
			if len(calCands) >= perDomainCap {
				break
			}
		}
		appendCapped(calCands, perDomainCap)
	}

	// 5. gallery / photo -> gallery://photo/<id>
	if include("gallery", "photo") {
		var galCands []nousui.ReferenceCandidate
		for _, it := range galleryItems {
			id := strings.TrimSpace(it.LabPhotoID)
			if id == "" {
				continue
			}
			relBase := ""
			if strings.TrimSpace(it.RelPath) != "" {
				relBase = filepath.Base(it.RelPath)
			}
			label := firstNonEmptyStr(it.Meta.Experiment.SampleKey, it.Meta.Experiment.SlotLabel, it.Meta.Experiment.Channel, relBase, id)
			bucketZH := "暗房"
			if it.EffectiveBucket() == scicamera.BucketBooth {
				bucketZH = "拍摄台"
			}
			capturedDate := strings.TrimSpace(it.Meta.Experiment.CapturedAt)
			if len(capturedDate) >= 10 {
				capturedDate = capturedDate[:10]
			}
			sub := strings.Join(nonEmptyStrs(bucketZH, it.Meta.Experiment.Channel, capturedDate, id), " · ")
			uri := "gallery://photo/" + id
			if !nousRefMatches(qTrim, label, sub, id, it.RelPath, it.PreviewRel, it.RawRel, it.ExperimentPath, it.Meta.Experiment.ExperimentID, uri) {
				continue
			}
			galCands = append(galCands, nousui.ReferenceCandidate{
				Kind:     "gallery",
				Label:    label,
				Subtitle: sub,
				URI:      uri,
			})
			if len(galCands) >= perDomainCap {
				break
			}
		}
		appendCapped(galCands, perDomainCap)
	}

	// 6. run -> run://active + active steps / plates
	if include("run") {
		var runCands []nousui.ReferenceCandidate
		activeTitle := "当前台面执行"
		if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && strings.TrimSpace(tab.Title) != "" {
			activeTitle = tab.Title
		}
		if nousRefMatches(qTrim, "run://active", "当前台面执行", activeTitle, "active", "执行") {
			runCands = append(runCands, nousui.ReferenceCandidate{
				Kind:     "run",
				Label:    "当前台面执行",
				Subtitle: activeTitle,
				URI:      "run://active",
			})
		}
		for _, st := range s.OutlineSteps {
			if len(runCands) >= perDomainCap {
				break
			}
			id := strings.TrimSpace(st.ID)
			if id == "" {
				continue
			}
			label := firstNonEmptyStr(st.Title, id)
			sub := strings.Join(nonEmptyStrs("步骤", st.Number, st.Meta), " · ")
			uri := "run://active/step/" + id
			if !nousRefMatches(qTrim, label, sub, id, uri) {
				continue
			}
			runCands = append(runCands, nousui.ReferenceCandidate{
				Kind:     "run",
				Label:    label,
				Subtitle: sub,
				URI:      uri,
			})
		}
		if s.NousDocSource != nil && len(runCands) < perDomainCap {
			src := s.NousDocSource()
			if strings.Contains(src, "plate") {
				seenPlate := map[string]bool{}
				for _, m := range nousPlateIDLineRe.FindAllStringSubmatch(src, -1) {
					if len(m) < 2 || len(runCands) >= perDomainCap {
						break
					}
					pid := strings.TrimSpace(m[1])
					if pid == "" || seenPlate[pid] || !strings.Contains(strings.ToLower(pid), "plate") {
						continue
					}
					seenPlate[pid] = true
					uri := "run://active/plate/" + pid
					if !nousRefMatches(qTrim, pid, "孔板", uri) {
						continue
					}
					runCands = append(runCands, nousui.ReferenceCandidate{
						Kind:     "run",
						Label:    pid,
						Subtitle: "当前孔板布局",
						URI:      uri,
					})
				}
			}
		}
		appendCapped(runCands, perDomainCap)
	}

	// 7. krt -> krt://table
	if include("krt") {
		if nousRefMatches(qTrim, "krt://table", "关键资源表", "krt", "star methods", "资源") {
			appendCapped([]nousui.ReferenceCandidate{{
				Kind:     "krt",
				Label:    "关键资源表 (KRT)",
				Subtitle: "STAR Methods 试剂与模型汇总",
				URI:      "krt://table",
			}}, 1)
		}
	}

	// 8. Enabled plugin references (e.g. PaperForge -> paper://doc/<citekey>).
	// Dormant plugins return nil immediately with zero process launch.
	if s.PluginRegistry != nil {
		pctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		plugRefs := s.PluginRegistry.SafeQueryReferences(pctx, sc, qTrim, perDomainCap)
		cancel()
		if len(plugRefs) > 0 {
			cands := make([]nousui.ReferenceCandidate, 0, len(plugRefs))
			for _, pr := range plugRefs {
				cands = append(cands, nousui.ReferenceCandidate{
					Kind:     pr.Kind,
					Label:    pr.Label,
					Subtitle: pr.Subtitle,
					URI:      pr.URI,
				})
			}
			appendCapped(cands, perDomainCap)
		}
	}

	return out
}

// onNousAttachForStore opens the native file picker and stages chosen files onto store.
func (s *Shell) onNousAttachForStore(store *nousui.ChatStore) {
	if s == nil {
		return
	}
	if store == nil {
		store = s.ensureNousStore()
	}
	if store == nil {
		return
	}
	var (
		paths []string
		err   error
	)
	if s.OnPickNousAttachments != nil {
		paths, err = s.OnPickNousAttachments()
	} else {
		startDir := strings.TrimSpace(s.VaultPathInput)
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      mygo.FocusedWindow(),
			Title:       "选择附件（图像 / 表格 / 实验文档 / PDF）",
			DefaultPath: startDir,
			Multiple:    true,
			Filters: []mygo.FileFilter{
				{Name: "科研附件 (图像/表格/文档/PDF)", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "svg", "csv", "tsv", "md", "txt", "pdf"}},
				{Name: "实验图像", Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "svg"}},
				{Name: "数据表", Extensions: []string{"csv", "tsv"}},
				{Name: "文档与 PDF", Extensions: []string{"md", "txt", "pdf"}},
			},
		})
	}
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "选择附件失败：" + err.Error()})
		s.Invalidate()
		return
	}
	if len(paths) == 0 {
		return
	}
	added := 0
	var firstErr error
	for _, p := range paths {
		if aErr := store.AddFileAttachment(p); aErr != nil {
			if firstErr == nil {
				firstErr = aErr
			}
			continue
		}
		added++
	}
	if firstErr != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "部分附件添加失败：" + firstErr.Error()})
	} else if added > 0 {
		s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已附加 %d 个文件", added)})
	}
	s.Invalidate()
}

// onNousExportMarkdown writes exported conversation Markdown cleanly to
// <vault>/exports/chat-<timestamp>.md (or delegates to OnExportNousMarkdown)
// and emits a calm Obsidian toast with the saved filename.
func (s *Shell) onNousExportMarkdown(markdown string) {
	if s == nil {
		return
	}
	content := strings.TrimSpace(markdown)
	if content == "" {
		s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "当前对话暂无可导出的内容"})
		s.Invalidate()
		return
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if s.OnExportNousMarkdown != nil {
		savedPath, err := s.OnExportNousMarkdown(content)
		if err != nil {
			s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出对话失败：" + err.Error()})
			s.Invalidate()
			return
		}
		if strings.TrimSpace(savedPath) != "" {
			s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已导出对话：" + filepath.Base(savedPath)})
			s.Invalidate()
		}
		return
	}
	baseDir := strings.TrimSpace(s.VaultPathInput)
	if baseDir == "" {
		baseDir = os.TempDir()
	}
	exportDir := filepath.Join(baseDir, "exports")
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "创建导出目录失败：" + err.Error()})
		s.Invalidate()
		return
	}
	stamp := time.Now().Format("20060102-150405")
	outPath := filepath.Join(exportDir, fmt.Sprintf("chat-%s.md", stamp))
	for i := 2; ; i++ {
		if _, err := os.Stat(outPath); os.IsNotExist(err) {
			break
		}
		outPath = filepath.Join(exportDir, fmt.Sprintf("chat-%s-%d.md", stamp, i))
	}
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "导出对话失败：" + err.Error()})
		s.Invalidate()
		return
	}
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已导出对话：" + filepath.Base(outPath)})
	s.Invalidate()
}

// renderWorkspaceChatTab renders a full-width main-workspace TabChat sharing
// the exact same ManagedSession from s.nousMgr as the right companion drawer.
func (s *Shell) renderWorkspaceChatTab(tok theme.Tokens, tab WorkspaceTab) {
	mgr := s.ensureNousMgr()
	sid := strings.TrimSpace(tab.SessionID)
	if sid == "" && mgr != nil {
		sid = strings.TrimSpace(mgr.ActiveID.Peek())
	}
	if sid == "" {
		sid = "default"
	}
	var ms *nousui.ManagedSession
	if mgr != nil {
		ms = mgr.GetSession(sid)
		if ms == nil {
			ms = mgr.OpenOrActivateSession(sid)
		} else if strings.TrimSpace(mgr.ActiveID.Peek()) != sid {
			// Sync manager active session when this TabChat is focused (async to stay reactivity-safe).
			if activeTab := s.ActiveTab(); activeTab != nil && activeTab.ID == tab.ID {
				targetSID := sid
				s.postNousUI(func() {
					if cur := s.ActiveTab(); cur != nil && cur.Kind == TabChat && strings.TrimSpace(cur.SessionID) == targetSID {
						if strings.TrimSpace(mgr.ActiveID.Peek()) != targetSID {
							mgr.OpenOrActivateSession(targetSID)
						}
					}
				})
			}
		}
	}
	var store *nousui.ChatStore
	if ms != nil && ms.Store != nil {
		store = ms.Store
		store.HideSessionHeader = true
		store.OnOpenSettings = s.openNousSettings
		store.ScrollOffset = ms.ScrollOffset
	} else {
		store = s.ensureNousStore()
		if store != nil {
			store.OnOpenSettings = s.openNousSettings
		}
	}
	inSettings := s.ensureNousDockedSettings()

	ui.Column().Key("tab-chat-"+sid).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Canvas),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(float32(tok.Spacing32)),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
			style.Background(tok.Surface),
			style.NoShrink(true),
		).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Grow(1), style.MinWidth(0)).Children(func() {
				kit.IconBox(tok, lucide.Sparkles(), tok.Accent)
				titleFn := func() string {
					if ms != nil && ms.Title != nil {
						if t := strings.TrimSpace(ms.Title.Get()); t != "" {
							return t
						}
					}
					return firstNonEmptyStr(tab.Title, "AsterNous 对话")
				}
				ui.Text(titleFn).Style(
					style.FontSize(float32(tok.TextBody)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.MinWidth(0),
				)
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				dockBtn := components.IconButton(lucide.PanelRight(), "停靠到右侧栏", components.ButtonGhost).OnClick(func() {
					if mgr != nil {
						mgr.OpenOrActivateSession(sid)
					}
					if store != nil {
						store.RequestScrollToBottom()
					}
					if pane := findPaneWithTab(s.RootPane, tab.ID); pane != nil {
						s.CloseTabInPane(pane.ID, tab.ID)
					}
					s.RightOpen = true
					s.RightTab = 3
					s.markActiveNousSessionRead()
					s.Invalidate()
				})
				theme.ApplyTactilePress(dockBtn)
				s.renderNousSettingsToggleBtn(tok)
			})
		})
		components.HairlineDivider()
		ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Show(inSettings, func() {
				nousui.RenderSettings(store, true, s.nousSaveSettingsForStore(store))
			}, func() {
				nousui.RenderChat(store, s.nousChatCallbacksForSession(ms, false))
			})
		})
	})
}

var _ nousadapter.WorkspaceBridge // keep import explicit for bridge methods
