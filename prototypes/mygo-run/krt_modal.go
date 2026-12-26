package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vivarium"
)

const (
	krtScopeCurrent = "current"
	krtScopeFolder  = "folder"
	krtScopeAll     = "all"
)

type krtEditableRow struct {
	id         string
	catLabel   string
	name       string
	vendor     string
	idText     string // combined CatalogNo / RRID cell
	lotNo      string
	notes      string
	pantryID   string
	sourceDocs []string
}

func (r *krtEditableRow) toKRTRow() labio.KRTRow {
	catNo, rrid := labio.SplitCatalogRRID(r.idText)
	return labio.KRTRow{
		ID:         r.id,
		Category:   labio.KRTCategoryFromLabel(r.catLabel),
		Name:       strings.TrimSpace(r.name),
		Vendor:     strings.TrimSpace(r.vendor),
		CatalogNo:  catNo,
		RRID:       rrid,
		LotNo:      strings.TrimSpace(r.lotNo),
		Notes:      strings.TrimSpace(r.notes),
		PantryID:   r.pantryID,
		SourceDocs: append([]string(nil), r.sourceDocs...),
	}
}

type krtModalState struct {
	open         bool
	scope        string
	currentRel   string
	currentDir   string
	folderCount  int
	totalCount   int
	rows         []*krtEditableRow
	nextCustomID int
	syncToPantry bool
	hoveredRowID string
	saveExportFn func(defaultName, mime string, data []byte) (string, error)
}

var (
	krtModalMu     sync.Mutex
	krtModalStates = map[*app]*krtModalState{}
)

func getKRTModalState(a *app) *krtModalState {
	krtModalMu.Lock()
	defer krtModalMu.Unlock()
	st := krtModalStates[a]
	if st == nil {
		st = &krtModalState{
			scope:        krtScopeCurrent,
			syncToPantry: true,
		}
		krtModalStates[a] = st
	}
	return st
}

// openKRTModal opens the editable Key Resources Table (KRT) modal for the active
// experiment / folder / vault and extracts deterministic resource rows from `.asterml`,
// Pantry archives, and Vivarium cage cards.
func (a *app) openKRTModal() {
	if a == nil {
		return
	}
	st := getKRTModalState(a)
	st.currentRel = filepath.ToSlash(strings.TrimSpace(a.activeDocRelPath()))
	if st.currentRel != "" {
		dir := filepath.ToSlash(filepath.Dir(st.currentRel))
		if dir == "." {
			dir = ""
		}
		st.currentDir = dir
		st.scope = krtScopeCurrent
	} else {
		st.currentDir = ""
		st.scope = krtScopeAll
	}
	st.syncToPantry = true
	st.hoveredRowID = ""
	a.refreshKRTModalRows(st)
	st.open = true
	a.invalidateUI()
}

func (a *app) krtCloseModal(st *krtModalState) {
	if st == nil {
		return
	}
	st.open = false
	st.hoveredRowID = ""
	if a != nil {
		a.invalidateUI()
	}
}

func (a *app) refreshKRTModalRows(st *krtModalState) {
	if a == nil || st == nil {
		return
	}
	docs, folderCount, totalCount := a.collectKRTDocs(st.scope, st.currentRel, st.currentDir)
	st.folderCount = folderCount
	st.totalCount = totalCount

	pantrySnap, cageSnap := a.collectKRTPantryAndCages(docs, st.scope)
	res := labio.ExtractKRT(labio.KRTExtractInput{
		Docs:   docs,
		Pantry: pantrySnap,
		Cages:  cageSnap,
	})

	rows := make([]*krtEditableRow, 0, len(res.Rows))
	for i, r := range res.Rows {
		id := r.ID
		if id == "" {
			id = fmt.Sprintf("krt-%03d", i+1)
		}
		rows = append(rows, &krtEditableRow{
			id:         id,
			catLabel:   labio.KRTCategoryLabelZH(r.Category),
			name:       r.Name,
			vendor:     r.Vendor,
			idText:     labio.JoinCatalogRRID(r.CatalogNo, r.RRID),
			lotNo:      r.LotNo,
			notes:      r.Notes,
			pantryID:   r.PantryID,
			sourceDocs: append([]string(nil), r.SourceDocs...),
		})
	}
	st.rows = rows
}

func (a *app) collectKRTDocs(scope, currentRel, currentDir string) (docs []labio.KRTDocInput, folderCount, totalCount int) {
	if a.vault == nil {
		return nil, 0, 0
	}
	_, entries, err := a.vault.ScanTree()
	if err != nil {
		return nil, 0, 0
	}

	normCurrent := filepath.ToSlash(strings.TrimSpace(currentRel))
	normDir := filepath.ToSlash(strings.TrimSpace(currentDir))

	type candidate struct {
		rel   string
		title string
	}
	var all []candidate
	for _, e := range entries {
		rel := filepath.ToSlash(strings.TrimSpace(e.RelPath))
		lowRel := strings.ToLower(rel)
		if !strings.HasSuffix(lowRel, ".asterml") && !strings.HasSuffix(lowRel, ".md") {
			continue
		}
		if strings.HasPrefix(lowRel, "templates/") || strings.HasPrefix(lowRel, ".asterlab/") {
			continue
		}
		title := strings.TrimSpace(e.Title)
		if title == "" {
			title = strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
		}
		all = append(all, candidate{rel: rel, title: title})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].rel < all[j].rel })
	totalCount = len(all)

	for _, c := range all {
		eDir := filepath.ToSlash(filepath.Dir(c.rel))
		if eDir == "." {
			eDir = ""
		}
		if eDir == normDir && (normCurrent != "" || normDir != "") {
			folderCount++
		}
	}

	for _, c := range all {
		eDir := filepath.ToSlash(filepath.Dir(c.rel))
		if eDir == "." {
			eDir = ""
		}
		include := false
		switch scope {
		case krtScopeCurrent:
			include = normCurrent != "" && strings.EqualFold(c.rel, normCurrent)
		case krtScopeFolder:
			include = eDir == normDir
		default:
			include = true
		}
		if !include {
			continue
		}
		src := a.readKRTDocSource(c.rel)
		if strings.TrimSpace(src) == "" {
			continue
		}
		docs = append(docs, labio.KRTDocInput{
			Name:    c.title,
			RelPath: c.rel,
			Source:  src,
		})
	}
	return docs, folderCount, totalCount
}

func (a *app) readKRTDocSource(relPath string) string {
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil && strings.TrimSpace(ld.Source) != "" {
			return ld.Source
		}
	}
	if a.vault == nil {
		return ""
	}
	raw, err := os.ReadFile(a.vault.AbsPath(relPath))
	if err != nil {
		return ""
	}
	return string(raw)
}

func (a *app) collectKRTPantryAndCages(docs []labio.KRTDocInput, scope string) ([]labio.KRTPantrySnapshot, []labio.KRTCageSnapshot) {
	dir := a.pantryDataDir()
	if dir == "" {
		return nil, nil
	}
	store, err := loadPantryStore(dir)
	if err != nil {
		return nil, nil
	}

	pantryOut := make([]labio.KRTPantrySnapshot, 0, len(store.Items))
	for _, it := range store.Items {
		meta := store.Meta[it.ID]
		vendor := strings.TrimSpace(meta.Vendor)
		catNo := strings.TrimSpace(meta.CatalogNo)
		if pv, pc := labio.ParsePantryVendorCatalog(catNo); pv != "" {
			if vendor == "" {
				vendor = pv
			}
			catNo = pc
		}
		rrid := labio.ExtractRRIDFromText(meta.Notes)
		if rrid == "" {
			rrid = labio.ExtractRRIDFromText(meta.CatalogNo)
		}
		category := strings.TrimSpace(meta.SampleKind)
		if category == "" && meta.ItemType == "biosample" {
			category = "biosample"
		}
		pantryOut = append(pantryOut, labio.KRTPantrySnapshot{
			ID:          it.ID,
			LabelCode:   it.LabelCode,
			Name:        it.Name,
			Vendor:      vendor,
			CatalogNo:   catNo,
			RRID:        rrid,
			LotNo:       meta.LotNo,
			Category:    category,
			StorageTemp: it.Location,
			Notes:       meta.Notes,
		})
	}

	docMatches := func(cg tools.VivariumCage) bool {
		if scope == krtScopeAll && len(docs) == 0 {
			return true
		}
		codeLow := strings.ToLower(strings.TrimSpace(cg.CageCode))
		refLow := strings.ToLower(strings.TrimSpace(cg.ExperimentRef))
		for _, d := range docs {
			srcLow := strings.ToLower(d.Source)
			if codeLow != "" && (strings.Contains(srcLow, "@cage."+codeLow) || strings.Contains(srcLow, "#cage:"+codeLow) || strings.Contains(srcLow, "cage_code: "+codeLow)) {
				return true
			}
			if refLow != "" {
				if strings.EqualFold(refLow, strings.TrimSpace(d.Name)) || strings.EqualFold(refLow, strings.TrimSpace(d.RelPath)) {
					return true
				}
			}
		}
		return false
	}

	cagesOut := make([]labio.KRTCageSnapshot, 0, len(store.Vivarium))
	for _, cg := range store.Vivarium {
		if !docMatches(cg) {
			continue
		}
		var reasons []string
		reasonSeen := map[string]bool{}
		for _, att := range cg.Attritions {
			lbl := vivarium.AttritionCauseLabel(att.Cause)
			if lbl != "" && !reasonSeen[lbl] {
				reasonSeen[lbl] = true
				reasons = append(reasons, lbl)
			}
		}
		cagesOut = append(cagesOut, labio.KRTCageSnapshot{
			Code:           cg.CageCode,
			Species:        string(cg.Species),
			Strain:         cg.Strain,
			Genotype:       cg.Genotype,
			MaleCount:      cg.MaleCount,
			FemaleCount:    cg.FemaleCount,
			Count:          cg.TotalAnimals(),
			AgeWeeks:       krtAgeWeeksFromDOB(cg.DOB, time.Now()),
			Vendor:         cg.Vendor,
			CatalogNo:      cg.CertNo,
			EthicsApproval: cg.IACUCNo,
			RemovedCount:   len(cg.Attritions),
			RemovalReasons: strings.Join(reasons, ", "),
			ExperimentRef:  cg.ExperimentRef,
		})
	}
	return pantryOut, cagesOut
}

func krtAgeWeeksFromDOB(dob string, now time.Time) string {
	dob = strings.TrimSpace(dob)
	if dob == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", dob)
	if err != nil || t.After(now) {
		return ""
	}
	weeks := int(now.Sub(t).Hours() / (24 * 7))
	if weeks <= 0 {
		return "<1 周"
	}
	return fmt.Sprintf("%d 周", weeks)
}

func (a *app) krtBuildExportRows(st *krtModalState) []labio.KRTRow {
	rows := make([]labio.KRTRow, 0, len(st.rows))
	for _, er := range st.rows {
		if strings.TrimSpace(er.name) == "" && strings.TrimSpace(er.vendor) == "" && strings.TrimSpace(er.idText) == "" {
			continue
		}
		rows = append(rows, er.toKRTRow())
	}
	labio.ComputeKRTMissing(rows)
	return rows
}

// syncKRTToPantry writes user-completed Vendor / CatalogNo / RRID / LotNo fields back to
// corresponding entries in `<Vault>/.asterlab/pantry.jsonl`. Empty edited values never
// overwrite existing non-empty Pantry records.
func (a *app) syncKRTToPantry(rows []labio.KRTRow) (int, error) {
	if a == nil {
		return 0, nil
	}
	dir := a.pantryDataDir()
	if dir == "" {
		return 0, nil
	}
	store, err := loadPantryStore(dir)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if strings.TrimSpace(r.PantryID) == "" {
			continue
		}
		meta := store.Meta[r.PantryID]
		changed := false

		// Persist dedicated Vendor field and keep CatalogNo convention ("Vendor CatNo") in sync.
		newCat := strings.TrimSpace(r.CatalogNo)
		newVendor := strings.TrimSpace(r.Vendor)
		if newVendor != "" && newVendor != strings.TrimSpace(meta.Vendor) {
			meta.Vendor = newVendor
			changed = true
		}
		if newVendor != "" || newCat != "" {
			combined := newCat
			switch {
			case newVendor != "" && newCat != "":
				if !strings.Contains(strings.ToLower(newCat), strings.ToLower(newVendor)) {
					combined = newVendor + " " + newCat
				}
			case newVendor != "":
				combined = newVendor
			}
			if combined != "" && combined != strings.TrimSpace(meta.CatalogNo) {
				meta.CatalogNo = combined
				changed = true
			}
		}

		if lot := strings.TrimSpace(r.LotNo); lot != "" && lot != strings.TrimSpace(meta.LotNo) {
			meta.LotNo = lot
			changed = true
		}

		if rrid := strings.TrimSpace(r.RRID); rrid != "" {
			nextNotes := labio.UpsertRRIDInNotes(meta.Notes, rrid)
			if nextNotes != strings.TrimSpace(meta.Notes) {
				meta.Notes = nextNotes
				changed = true
			}
		}

		if changed {
			store.Meta[r.PantryID] = meta
			updated++
		}
	}
	if updated == 0 {
		return 0, nil
	}
	if err := savePantryStore(dir, store); err != nil {
		return 0, err
	}
	if a.tools != nil {
		// Reload cached pantry metadata in-place if tools workspace is already mounted.
		for id, meta := range store.Meta {
			if a.tools.PantryMeta != nil {
				a.tools.PantryMeta[id] = meta
			}
		}
	}
	return updated, nil
}

func (a *app) krtAddBlankRow(st *krtModalState) {
	st.nextCustomID++
	st.rows = append(st.rows, &krtEditableRow{
		id:       fmt.Sprintf("krt-custom-%d", st.nextCustomID),
		catLabel: labio.KRTCategoryLabelZH(labio.KRTChemicals),
	})
	a.invalidateUI()
}

func (a *app) krtDeleteRow(st *krtModalState, id string) {
	next := make([]*krtEditableRow, 0, len(st.rows))
	for _, r := range st.rows {
		if r.id != id {
			next = append(next, r)
		}
	}
	st.rows = next
	a.invalidateUI()
}

func (a *app) krtSaveExportFile(st *krtModalState, defaultName, mime string, data []byte) (string, error) {
	if st != nil && st.saveExportFn != nil {
		return st.saveExportFn(defaultName, mime, data)
	}
	return a.savePantryExport(defaultName, mime, data)
}

func (a *app) krtCopyMarkdown(c *ui.Context, st *krtModalState) {
	rows := a.krtBuildExportRows(st)
	synced := 0
	if st.syncToPantry {
		n, err := a.syncKRTToPantry(rows)
		if err != nil {
			if c != nil {
				c.AddToast(ui.Toast{Title: "同步储藏室失败", Description: err.Error(), Type: "error"})
			}
			return
		}
		synced = n
	}
	md := labio.RenderKRTMarkdown(rows)
	if c != nil {
		c.WriteClipboard(md)
		desc := fmt.Sprintf("已复制 %d 项材料表格到剪贴板", len(rows))
		if synced > 0 {
			desc += fmt.Sprintf("，并同步补全 %d 条储藏室档案", synced)
		}
		c.AddToast(ui.Toast{Title: "已复制 Markdown", Description: desc, Type: "success"})
	}
}

func (a *app) krtExportCSV(c *ui.Context, st *krtModalState) {
	rows := a.krtBuildExportRows(st)
	synced := 0
	if st.syncToPantry {
		n, err := a.syncKRTToPantry(rows)
		if err != nil {
			if c != nil {
				c.AddToast(ui.Toast{Title: "同步储藏室失败", Description: err.Error(), Type: "error"})
			}
			return
		}
		synced = n
	}
	data := labio.RenderKRTCSV(rows)
	name := fmt.Sprintf("key_resources_table_%s.csv", time.Now().Format("20060102"))
	path, err := a.krtSaveExportFile(st, name, "text/csv", data)
	if err != nil {
		if c != nil {
			c.AddToast(ui.Toast{Title: "导出 CSV 失败", Description: err.Error(), Type: "error"})
		}
		return
	}
	if c != nil {
		desc := filepath.Base(path)
		if synced > 0 {
			desc += fmt.Sprintf(" · 已同步 %d 条储藏室档案", synced)
		}
		c.AddToast(ui.Toast{Title: "已导出 KRT CSV", Description: desc, Type: "success"})
	}
}

func (a *app) krtExportDOCX(c *ui.Context, st *krtModalState) {
	rows := a.krtBuildExportRows(st)
	synced := 0
	if st.syncToPantry {
		n, err := a.syncKRTToPantry(rows)
		if err != nil {
			if c != nil {
				c.AddToast(ui.Toast{Title: "同步储藏室失败", Description: err.Error(), Type: "error"})
			}
			return
		}
		synced = n
	}
	title := "Key Resources Table (论文材料表)"
	data, err := labio.RenderKRTWordDOCX(title, rows)
	if err != nil {
		if c != nil {
			c.AddToast(ui.Toast{Title: "生成 Word 文档失败", Description: err.Error(), Type: "error"})
		}
		return
	}
	name := fmt.Sprintf("key_resources_table_%s.docx", time.Now().Format("20060102"))
	path, err := a.krtSaveExportFile(st, name, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data)
	if err != nil {
		if c != nil {
			c.AddToast(ui.Toast{Title: "导出 DOCX 失败", Description: err.Error(), Type: "error"})
		}
		return
	}
	if c != nil {
		desc := filepath.Base(path)
		if synced > 0 {
			desc += fmt.Sprintf(" · 已同步 %d 条储藏室档案", synced)
		}
		c.AddToast(ui.Toast{Title: "已导出 Word 三线表", Description: desc, Type: "success"})
	}
}

// renderKRTModal renders the centered paper-minimalist editable Key Resources Table dialog
// when open. Mount it once near other app-level dialogs in main.go.
func (a *app) renderKRTModal() {
	if a == nil {
		return
	}
	krtModalMu.Lock()
	st := krtModalStates[a]
	krtModalMu.Unlock()
	if st == nil || !st.open {
		return
	}
	c := ui.Current()
	if c == nil {
		return
	}
	tok := theme.GetTokens(ui.Untrack(c.Theme))
	openSig := a.pool().Bool("krt-modal-open", &st.open)
	syncSig := a.pool().Bool("krt-sync-pantry", &st.syncToPantry)

	catOptions := make([]string, 0, len(labio.KRTCategories()))
	for _, cat := range labio.KRTCategories() {
		catOptions = append(catOptions, labio.KRTCategoryLabelZH(cat))
	}

	ui.Shortcut(0, ui.KeyEscape, func() {
		a.krtCloseModal(st)
	})

	ui.Box().Key("krt-modal-host").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			panel.Label("论文材料表 (Key Resources Table)").Style(
				style.Width(style.Percent(94)),
				style.MaxWidth(float32(tok.Spacing48)*24),
				style.MaxHeight(style.Percent(86)),
				style.Padding(float32(tok.Spacing20)),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.Line1),
				style.Gap(float32(tok.Spacing12)),
			)
			panel.Children(func() {
				// Live count based on current editable cell values.
				liveMissing := 0
				for _, er := range st.rows {
					vm, im := labio.RowMissingFields(er.toKRTRow())
					if vm {
						liveMissing++
					}
					if im {
						liveMissing++
					}
				}

				// --- Top Bar ---
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Gap(float32(tok.Spacing12)),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing12)), style.Wrap(true)).Children(func() {
						ui.Text("论文材料表 (Key Resources Table)").Style(
							style.FontSize(float32(tok.TextSection)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
						)

						// Scope capsule switcher
						renderKRTScopePills(a, st, tok)

						// Live summary pill
						countText := fmt.Sprintf("%d 项 · 信息完整", len(st.rows))
						pillBg := tok.Success.Alpha(0.10)
						pillText := tok.Success
						if liveMissing > 0 {
							countText = fmt.Sprintf("%d 项 · %d 处待补", len(st.rows), liveMissing)
							pillBg = tok.Warning.Alpha(0.10)
							pillText = tok.WarningText
						}
						ui.Box().Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(pillBg),
						).Children(func() {
							ui.Text(countText).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(pillText),
							)
						})
					})

					components.Button("", components.ButtonGhost).Key("krt-close-btn").Label("关闭").
						Style(style.Padding(float32(tok.Spacing4))).
						Children(func() {
							ui.Icon(lucide.X()).Style(style.Size(16, 16), style.TextColor(tok.TextMuted))
						}).OnClick(func() {
						a.krtCloseModal(st)
					})
				})

				// --- Middle Editable Table (data_table style) ---
				ui.Column().Style(
					style.Width(style.Fill),
					style.Grow(1),
					style.MinHeight(float32(tok.Spacing48)*4),
					style.Radius(float32(tok.ControlRadius)),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Background(tok.Surface),
				).Children(func() {
					// Table Header Row
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Center),
						style.Background(tok.Elevated),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
						style.Gap(float32(tok.Spacing8)),
					).Children(func() {
						krtHeaderCell(tok, "分类", float32(tok.Spacing48)*2.85)
						krtHeaderCellFlex(tok, "资源名称", 1.6)
						krtHeaderCellFlex(tok, "厂商/来源", 1.0)
						krtHeaderCellFlex(tok, "货号 / RRID", 1.7)
						krtHeaderCellFlex(tok, "批号", 0.85)
						krtHeaderCellFlex(tok, "备注", 1.85)
						ui.Box().Style(style.Width(float32(tok.Spacing24)))
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

					// Scrollable Rows
					ui.ScrollView().Key("krt-table-scroll").Style(
						style.Width(style.Fill),
						style.Grow(1),
						style.MaxHeight(float32(tok.Spacing48)*8),
					).Children(func() {
						if len(st.rows) == 0 {
							ui.Box().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing24)),
								style.Align(style.Center),
								style.Justify(style.Center),
							).Children(func() {
								ui.Text("当前范围暂未识别到材料条目，可点击下方「+ 添加一行」手动补录。").Style(
									style.FontSize(float32(tok.TextBody)),
									style.TextColor(tok.TextMuted),
								)
							})
						}
						for _, er := range st.rows {
							er := er
							renderKRTEditableRow(a, st, tok, er, catOptions)
						}
					})

					// Add-row footer strip inside table frame
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Center),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					).Children(func() {
						components.Button("+ 添加一行", components.ButtonGhost).Key("krt-add-row-btn").OnClick(func() {
							a.krtAddBlankRow(st)
						})
					})
				})

				// --- Footer Bar ---
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Gap(float32(tok.Spacing12)),
					style.Wrap(true),
				).Children(func() {
					components.Checkbox(syncSig, "同步补全回储藏室").Key("krt-sync-checkbox")

					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Button("复制 Markdown", components.ButtonSecondary).Key("krt-copy-md-btn").OnClick(func() {
							a.krtCopyMarkdown(c, st)
						})
						components.Button("导出 .csv", components.ButtonSecondary).Key("krt-export-csv-btn").OnClick(func() {
							a.krtExportCSV(c, st)
						})
						components.Button("导出 .docx", components.ButtonPrimary).Key("krt-export-docx-btn").OnClick(func() {
							a.krtExportDOCX(c, st)
						})
					})
				})
			})
		})
	})
}

func renderKRTScopePills(a *app, st *krtModalState, tok theme.Tokens) {
	items := []struct {
		id       string
		label    string
		disabled bool
	}{
		{id: krtScopeCurrent, label: "当前实验", disabled: st.currentRel == ""},
		{id: krtScopeFolder, label: fmt.Sprintf("当前文件夹 (%d)", st.folderCount), disabled: st.folderCount == 0 && st.currentRel == ""},
		{id: krtScopeAll, label: fmt.Sprintf("全部实验 (%d)", st.totalCount), disabled: false},
	}

	ui.Row().Style(
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
		style.Padding(float32(tok.Spacing4)),
		style.Radius(float32(tok.PillRadius)),
		style.Background(tok.Elevated),
	).Children(func() {
		for _, it := range items {
			it := it
			active := st.scope == it.id
			bg := style.Transparent
			fg := tok.TextMuted
			weight := style.Regular
			if active {
				bg = tok.Surface
				fg = tok.Text
				weight = style.Medium
			}
			btn := ui.Box().Key("krt-scope-"+it.id).Label(it.label).Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(bg),
			)
			if active {
				btn.Style(style.BorderWidth(1), style.BorderColor(tok.Line1))
			}
			if it.disabled {
				btn.Style(style.Opacity(0.45))
			} else {
				btn.OnClick(func() {
					if st.scope == it.id {
						return
					}
					st.scope = it.id
					a.refreshKRTModalRows(st)
					a.invalidateUI()
				})
			}
			btn.Children(func() {
				ui.Text(it.label).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(weight),
					style.TextColor(fg),
				)
			})
		}
	})
}

func krtHeaderCell(tok theme.Tokens, label string, w float32) {
	ui.Text(label).Style(
		style.Width(w),
		style.FontSize(float32(tok.TextMeta)),
		style.FontWeight(style.Medium),
		style.TextColor(tok.TextMuted),
	)
}

func krtHeaderCellFlex(tok theme.Tokens, label string, grow float32) {
	ui.Text(label).Style(
		style.Grow(grow),
		style.MinWidth(0),
		style.FontSize(float32(tok.TextMeta)),
		style.FontWeight(style.Medium),
		style.TextColor(tok.TextMuted),
	)
}

func renderKRTEditableRow(a *app, st *krtModalState, tok theme.Tokens, er *krtEditableRow, catOptions []string) {
	catSig := a.pool().String("krt-cat-"+er.id, &er.catLabel)
	nameSig := a.pool().String("krt-name-"+er.id, &er.name)
	vendorSig := a.pool().String("krt-vendor-"+er.id, &er.vendor)
	idSig := a.pool().String("krt-id-"+er.id, &er.idText)
	lotSig := a.pool().String("krt-lot-"+er.id, &er.lotNo)
	notesSig := a.pool().String("krt-notes-"+er.id, &er.notes)

	vm, im := labio.RowMissingFields(er.toKRTRow())
	hovered := st.hoveredRowID == er.id

	rowEl := ui.Row().Key("krt-row-"+er.id).Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
	)
	if hovered {
		rowEl.Style(style.Background(tok.GhostHover))
	}
	rowEl.OnHover(func(enter bool) {
		if enter {
			st.hoveredRowID = er.id
		} else if st.hoveredRowID == er.id {
			st.hoveredRowID = ""
		}
	})

	rowEl.Children(func() {
		// 1. Category select
		ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.85)).Children(func() {
			components.SelectString(catSig, catOptions, "分类").Key("krt-sel-" + er.id).Style(
				style.Width(style.Fill),
			)
		})

		// 2. Resource name
		krtInlineCell(tok, "krt-inp-name-"+er.id, nameSig, "资源名称", 1.6, false)

		// 3. Vendor / Source (amber highlight when missing)
		krtInlineCell(tok, "krt-inp-vendor-"+er.id, vendorSig, "待补", 1.0, vm)

		// 4. CatalogNo / RRID (amber highlight when missing)
		krtInlineCell(tok, "krt-inp-id-"+er.id, idSig, "待补", 1.7, im)

		// 5. Lot No.
		krtInlineCell(tok, "krt-inp-lot-"+er.id, lotSig, "", 0.85, false)

		// 6. Notes
		krtInlineCell(tok, "krt-inp-notes-"+er.id, notesSig, "", 1.85, false)

		// Row delete button (subtle ×, brightens on hover)
		delOpacity := float32(0.32)
		if hovered {
			delOpacity = 0.9
		}
		components.Button("", components.ButtonGhost).Key("krt-del-"+er.id).Label("删除行").
			Style(
				style.Width(float32(tok.Spacing24)),
				style.Height(float32(tok.Spacing24)),
				style.Padding(0),
				style.Opacity(delOpacity),
			).
			Children(func() {
				ui.Icon(lucide.X()).Style(style.Size(14, 14), style.TextColor(tok.TextMuted))
			}).OnClick(func() {
			a.krtDeleteRow(st, er.id)
		})
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
}

func krtInlineCell(tok theme.Tokens, key string, sig *ui.Signal[string], placeholder string, grow float32, missing bool) {
	wrap := ui.Box().Style(
		style.Grow(grow),
		style.MinWidth(0),
		style.Radius(float32(tok.ControlRadius)),
	)
	if missing {
		wrap.Style(style.Background(tok.Warning.Alpha(0.10)))
	}
	wrap.Children(func() {
		inp := components.TextBox(sig, components.TextBoxOptions{
			Placeholder: placeholder,
		}).Key(key).Style(
			style.Width(style.Fill),
			style.FontSize(float32(tok.TextBody)),
			style.Background(style.Transparent),
			style.BorderWidth(0),
		)
		if missing {
			inp.Style(style.TextColor(tok.Text))
		}
	})
}
