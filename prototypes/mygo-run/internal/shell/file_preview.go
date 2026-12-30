package shell

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// MaxCSVPreviewRows caps the lightweight read-only CSV/TSV preview table at 50 data rows
// so large instrument exports render instantaneously with zero spreadsheet editing bloat.
const MaxCSVPreviewRows = 50

// CSVPreviewMaxStreamBytes bounds CSV/TSV preview disk reads to 256 KiB (FS-2026-014)
// so multi-MB instrument exports never load wholly into RAM or block the UI.
const CSVPreviewMaxStreamBytes int64 = 256 * 1024

// MaxCSVPreviewCols caps rendered columns so wide single-cell matrices stay responsive.
const MaxCSVPreviewCols = 60

const maxTextSnippetBytes = 64 * 1024
const maxTextSnippetLines = 40

// FilePreviewData holds parsed read-only preview data for a non-note polyglot Vault file
// (CSV/TSV tabular preview or PDF/XLSX/TXT heavy-file metadata card).
type FilePreviewData struct {
	RelPath          string
	AbsPath          string
	Name             string
	FileKind         string // "data" | "doc" | "image"
	Ext              string // lowercase ext with leading dot, e.g. ".csv", ".pdf"
	SizeBytes        int64
	ModTime          time.Time
	Backlinks        []vault.LinkRef
	IsTabular        bool
	Encoding         string // e.g. "UTF-8", "UTF-16LE", "本地编码"
	Delimiter        rune   // ',', '\t', or ';'
	Headers          []string
	Rows             [][]string // strictly capped at MaxCSVPreviewRows (50) data rows
	TotalRows        int        // exact total rows when TotalRowsKnown is true; sampled rows otherwise
	TotalRowsKnown   bool       // true when entire file fit inside CSVPreviewMaxStreamBytes
	TruncatedAtBytes bool       // true when streaming stopped at CSVPreviewMaxStreamBytes
	StreamedBytes    int64
	TotalCols        int
	ColsTruncated    bool
	TextSnippet      string // optional read-only snippet for small .txt files
	ParseErr         string
}

// IsPreviewableAssetPath reports whether relPath is a non-note Vault file rendered via
// the lightweight read-only preview surface (CSV/TSV/PDF/XLSX/TXT/etc.) instead of the
// scientific Markdown (.md) document editor.
func IsPreviewableAssetPath(relPath string) bool {
	p := strings.TrimSpace(relPath)
	if p == "" {
		return false
	}
	return !vault.IsNoteFileName(p)
}

// FormatPreviewStatusMeta formats a calm, honest bottom status-bar summary for read-only
// preview tabs (e.g. "只读预览 · 40 行 × 7 列 · UTF-8" or "只读预览 · PDF · 128.4 KB").
func FormatPreviewStatusMeta(data FilePreviewData) string {
	if data.IsTabular {
		enc := strings.TrimSpace(data.Encoding)
		if enc == "" {
			enc = "UTF-8"
		}
		if data.TruncatedAtBytes && !data.TotalRowsKnown {
			return fmt.Sprintf("只读预览 · 已预览前 %d 行 · 共 %s · %s", len(data.Rows), FormatFileSizeZH(data.SizeBytes), enc)
		}
		return fmt.Sprintf("只读预览 · %d 行 × %d 列 · %s", data.TotalRows, data.TotalCols, enc)
	}
	extBadge := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(data.Ext), "."))
	if extBadge == "" {
		extBadge = strings.ToUpper(strings.TrimPrefix(filepath.Ext(data.RelPath), "."))
	}
	if extBadge == "" {
		extBadge = "FILE"
	}
	if data.SizeBytes > 0 {
		return fmt.Sprintf("只读预览 · %s · %s", extBadge, FormatFileSizeZH(data.SizeBytes))
	}
	return fmt.Sprintf("只读预览 · %s", extBadge)
}

// FormatFileSizeZH formats a byte size into a compact human-readable string.
func FormatFileSizeZH(n int64) string {
	if n < 0 {
		return "0 B"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.2f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// LoadFilePreview inspects absPath on disk and builds a lightweight read-only preview model.
// For `.csv` / `.tsv`, parses headers and caps preview rows to MaxCSVPreviewRows (50) while
// counting exact TotalRows and TotalCols. For `.pdf` / `.xlsx` / `.txt` / other files,
// builds a calm metadata card with size, modified time, and backlinks.
func LoadFilePreview(relPath, absPath string, backlinks []vault.LinkRef) FilePreviewData {
	return LoadFilePreviewWithLimit(relPath, absPath, backlinks, MaxCSVPreviewRows)
}

// LoadFilePreviewWithLimit behaves like LoadFilePreview but caps tabular preview rows at maxRows.
func LoadFilePreviewWithLimit(relPath, absPath string, backlinks []vault.LinkRef, maxRows int) FilePreviewData {
	if maxRows <= 0 {
		maxRows = MaxCSVPreviewRows
	}
	normRel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "/")
	name := filepath.Base(normRel)
	if name == "" || name == "." {
		name = filepath.Base(absPath)
	}
	ext := strings.ToLower(filepath.Ext(name))
	kind := vault.ClassifyFileKind(name)
	if kind == "" {
		kind = vault.FileKindDoc
	}
	out := FilePreviewData{
		RelPath:   normRel,
		AbsPath:   absPath,
		Name:      name,
		FileKind:  kind,
		Ext:       ext,
		Backlinks: append([]vault.LinkRef(nil), backlinks...),
	}
	if info, err := os.Stat(absPath); err == nil {
		out.SizeBytes = info.Size()
		out.ModTime = info.ModTime()
	} else {
		out.ParseErr = fmt.Sprintf("无法读取文件：%v", err)
		return out
	}

	switch ext {
	case ".csv", ".tsv":
		out.IsTabular = true
		delim := ','
		if ext == ".tsv" {
			delim = '\t'
		}
		parseTabularPreview(absPath, delim, maxRows, &out)
	case ".txt":
		loadPlainTextSnippet(absPath, &out)
	}
	return out
}

func decodeUTF16Bytes(raw []byte, bigEndian bool) []byte {
	if len(raw) < 2 {
		return nil
	}
	pairs := len(raw) / 2
	u16 := make([]uint16, 0, pairs)
	for i := 0; i+1 < len(raw); i += 2 {
		if bigEndian {
			u16 = append(u16, binary.BigEndian.Uint16(raw[i:i+2]))
		} else {
			u16 = append(u16, binary.LittleEndian.Uint16(raw[i:i+2]))
		}
	}
	return []byte(string(utf16.Decode(u16)))
}

func detectCSVDelimiter(sample []byte, fallback rune) rune {
	if fallback != ',' {
		return fallback
	}
	firstLine := sample
	if idx := bytes.IndexAny(sample, "\r\n"); idx >= 0 {
		firstLine = sample[:idx]
	}
	if bytes.Count(firstLine, []byte{','}) == 0 && bytes.Count(firstLine, []byte{';'}) >= 2 {
		return ';'
	}
	return fallback
}

func parseTabularPreview(absPath string, delim rune, maxRows int, out *FilePreviewData) {
	if maxRows <= 0 {
		maxRows = MaxCSVPreviewRows
	}
	f, err := os.Open(absPath)
	if err != nil {
		out.ParseErr = fmt.Sprintf("无法打开表格文件：%v", err)
		return
	}
	defer f.Close()

	// Bounded streaming read: NEVER buffer a multi-MB CSV wholly into RAM (FS-2026-014).
	chunk := make([]byte, CSVPreviewMaxStreamBytes)
	nRead, readErr := io.ReadFull(f, chunk)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		out.ParseErr = fmt.Sprintf("读取表格文件失败：%v", readErr)
		return
	}
	raw := chunk[:nRead]
	out.StreamedBytes = int64(nRead)
	truncated := out.SizeBytes > int64(nRead) && nRead >= int(CSVPreviewMaxStreamBytes)
	out.TruncatedAtBytes = truncated
	out.TotalRowsKnown = !truncated

	// Clean BOM handling: UTF-8 BOM, UTF-16LE BOM, UTF-16BE BOM.
	encLabel := "UTF-8"
	switch {
	case len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF:
		raw = raw[3:]
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		raw = decodeUTF16Bytes(raw[2:], false)
		encLabel = "UTF-16LE"
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		raw = decodeUTF16Bytes(raw[2:], true)
		encLabel = "UTF-16BE"
	}

	// If truncated mid-stream, drop any trailing incomplete line so the last preview row is clean.
	if truncated {
		if lastNL := bytes.LastIndexByte(raw, '\n'); lastNL >= 0 {
			raw = raw[:lastNL+1]
		}
	}

	delim = detectCSVDelimiter(raw, delim)
	out.Delimiter = delim

	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = delim
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	rowIdx := 0
	maxCols := 0
	validUTF8 := true
	for {
		rec, rErr := r.Read()
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			out.ParseErr = fmt.Sprintf("第 %d 行解析异常：%v", rowIdx+1, rErr)
			break
		}
		if len(rec) > maxCols {
			maxCols = len(rec)
		}
		if len(rec) > MaxCSVPreviewCols {
			out.ColsTruncated = true
			rec = rec[:MaxCSVPreviewCols]
		}
		if validUTF8 && rowIdx <= maxRows {
			for _, cell := range rec {
				if !utf8.ValidString(cell) {
					validUTF8 = false
					break
				}
			}
		}
		if rowIdx == 0 {
			out.Headers = append([]string(nil), rec...)
		} else {
			out.TotalRows++
			if len(out.Rows) < maxRows {
				out.Rows = append(out.Rows, append([]string(nil), rec...))
			}
		}
		rowIdx++
	}
	if validUTF8 {
		out.Encoding = encLabel
	} else {
		out.Encoding = "本地编码"
	}
	if maxCols > MaxCSVPreviewCols {
		out.ColsTruncated = true
		out.TotalCols = MaxCSVPreviewCols
	} else {
		out.TotalCols = maxCols
	}
	if len(out.Headers) < out.TotalCols {
		for i := len(out.Headers); i < out.TotalCols; i++ {
			out.Headers = append(out.Headers, fmt.Sprintf("列 %d", i+1))
		}
	}
}

func loadPlainTextSnippet(absPath string, out *FilePreviewData) {
	f, err := os.Open(absPath)
	if err != nil {
		return
	}
	defer f.Close()
	buf := make([]byte, maxTextSnippetBytes)
	n, _ := io.ReadFull(f, buf)
	if n <= 0 {
		return
	}
	raw := buf[:n]
	if !utf8.Valid(raw) {
		return
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > maxTextSnippetLines {
		lines = append(lines[:maxTextSnippetLines], "…")
	}
	out.TextSnippet = strings.Join(lines, "\n")
}

// RenderFilePreview renders a calm read-only CSV/TSV preview table (capped at 50 rows)
// or a clean heavy-file metadata card (`.pdf`, `.xlsx`, `.txt`, etc.) with 2 quiet actions:
// "用系统软件打开" and "发给 AsterNous 分析".
func (s *Shell) RenderFilePreview(tok theme.Tokens, data FilePreviewData) {
	s.cachePreviewStatusMeta(data.RelPath, FormatPreviewStatusMeta(data))
	if data.IsTabular {
		s.renderCSVPreviewSurface(tok, data)
		return
	}
	s.renderHeavyFileMetadataCard(tok, data)
}

func (s *Shell) triggerOpenSystemFile(relPath string) {
	if s == nil {
		return
	}
	if s.OnOpenSystemFile != nil {
		s.OnOpenSystemFile(relPath)
		return
	}
	if s.OnRevealInExplorer != nil {
		s.OnRevealInExplorer(relPath)
	}
}

func (s *Shell) triggerSendFileToNous(relPath string) {
	s.triggerSendHandoffToNous(nousadapter.NousHandoffFile, relPath, "", "file_preview")
}

// triggerSendHandoffToNous routes FileTree, Preview, and Gallery handoffs through the
// single canonical XC-2026-009 builder/validator (nousadapter.BuildNousAssetHandoffWithSurface).
func (s *Shell) triggerSendHandoffToNous(kind nousadapter.NousHandoffKind, relPath, selectionMeta, sourceSurface string) {
	if s == nil {
		return
	}
	h, err := nousadapter.BuildNousAssetHandoffWithSurface(kind, relPath, selectionMeta, sourceSurface)
	if err != nil {
		s.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: "无法附加该路径，请检查文件名或目录权限"})
		s.Invalidate()
		return
	}
	if s.OnSendFileToNous != nil {
		if h.IsDir {
			s.OnSendFileToNous(h.RelPath + "/")
		} else {
			s.OnSendFileToNous(h.RelPath)
		}
		return
	}
	s.SendFileToNous(h.RelPath)
}

func (s *Shell) renderFilePreviewActionButtons(tok theme.Tokens, relPath string) {
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true)).Children(func() {
		openBtn := components.Button("用系统软件打开", components.ButtonGhost).
			Key("file-preview-open-sys").
			Style(style.NoShrink(true))
		openBtn.OnClick(func() {
			s.triggerOpenSystemFile(relPath)
		})
	})
}

func sanitizeTSVCell(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}

func formatPreviewAsTSV(data FilePreviewData) string {
	colCount := len(data.Headers)
	for _, row := range data.Rows {
		if len(row) > colCount {
			colCount = len(row)
		}
	}
	if colCount == 0 {
		return ""
	}
	lines := make([]string, 0, len(data.Rows)+1)
	if len(data.Headers) > 0 {
		hdr := make([]string, colCount)
		for i := 0; i < colCount; i++ {
			if i < len(data.Headers) {
				hdr[i] = sanitizeTSVCell(data.Headers[i])
			}
		}
		lines = append(lines, strings.Join(hdr, "\t"))
	}
	for _, row := range data.Rows {
		cols := make([]string, colCount)
		for i := 0; i < colCount; i++ {
			if i < len(row) {
				cols[i] = sanitizeTSVCell(row[i])
			}
		}
		lines = append(lines, strings.Join(cols, "\t"))
	}
	return strings.Join(lines, "\n")
}

func (s *Shell) attachFilePreviewContextMenu(el ui.Element, tok theme.Tokens, data FilePreviewData) {
	relPath := data.RelPath
	if s == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	c := ui.Current()
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		m.Item("发给 AsterNous 分析").OnClick(func() {
			meta := ""
			if data.IsTabular {
				if data.TruncatedAtBytes && !data.TotalRowsKnown {
					meta = fmt.Sprintf("已预览前 %d 行 · 共 %s", len(data.Rows), FormatFileSizeZH(data.SizeBytes))
				} else {
					meta = fmt.Sprintf("%d 行 × %d 列 · %s", data.TotalRows, data.TotalCols, FormatFileSizeZH(data.SizeBytes))
				}
			}
			s.triggerSendHandoffToNous(nousadapter.NousHandoffFile, relPath, meta, "file_preview")
		})
		if data.IsTabular && (len(data.Headers) > 0 || len(data.Rows) > 0) {
			isTruncated := (data.TotalRowsKnown && len(data.Rows) < data.TotalRows) || (data.TruncatedAtBytes && !data.TotalRowsKnown)
			copyLabel := "复制为 TSV"
			toastMsg := "已复制 TSV"
			if isTruncated {
				copyLabel = fmt.Sprintf("复制当前预览前 %d 行 (TSV)", len(data.Rows))
				if data.TotalRowsKnown {
					toastMsg = fmt.Sprintf("已复制前 %d / %d 行 TSV", len(data.Rows), data.TotalRows)
				} else {
					toastMsg = fmt.Sprintf("已复制前 %d 行 TSV（文件共 %s）", len(data.Rows), FormatFileSizeZH(data.SizeBytes))
				}
			}
			m.Item(copyLabel).OnClick(func() {
				s.writeClipboard(c, formatPreviewAsTSV(data))
				s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: toastMsg})
				s.Invalidate()
			})
		}
		m.Item("复制相对路径").OnClick(func() {
			s.writeClipboard(c, relPath)
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制路径"})
			s.Invalidate()
		})
		m.Separator()
		m.Item("用系统软件打开").OnClick(func() {
			s.triggerOpenSystemFile(relPath)
		})
		if s.OnRevealInExplorer != nil {
			m.Item("在资源管理器中显示").OnClick(func() {
				s.OnRevealInExplorer(relPath)
			})
		}
	})
}

const csvPreviewFadeScrimWidth float32 = 24

// csvPreviewFadeVisibility gates horizontal edge scroll cues strictly on real scroll overflow:
// left fade ONLY when scrolled right (X > 1), right fade ONLY when overflowing with remaining
// off-screen columns (MaxX > 1 && X < MaxX - 1).
func csvPreviewFadeVisibility(scrollX, maxX float32) (showLeft, showRight bool) {
	if math.IsNaN(float64(scrollX)) || math.IsNaN(float64(maxX)) || maxX <= 1 {
		return false, false
	}
	return scrollX > 1, scrollX < maxX-1
}

func paintCSVPreviewEdgeFade(p *ui.Painter, b ui.Rect, base style.Color, fromLeft bool) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	const steps = 10
	stepW := b.W / float32(steps)
	for i := 0; i < steps; i++ {
		t := float32(i+1) / float32(steps)
		if fromLeft {
			t = float32(steps-i) / float32(steps)
		}
		alpha := t * t * 0.92
		x := b.X + float32(i)*stepW
		w := stepW + 0.5
		if i == steps-1 {
			w = b.X + b.W - x
		}
		p.Fill(ui.Rect{X: x, Y: b.Y, W: w, H: b.H}, base.Alpha(alpha), 0)
	}
}

const csvPreviewLoadMoreStep = 100

type csvPreviewCacheEntry struct {
	absPath   string
	limit     int
	sizeBytes int64
	modTime   time.Time
	data      FilePreviewData
}

func (s *Shell) resolveCSVPreviewData(data FilePreviewData) (FilePreviewData, int) {
	limit := MaxCSVPreviewRows
	norm := normalizeTabRelPath(data.RelPath)
	if s != nil && norm != "" && s.csvPreviewLimit != nil {
		if saved := s.csvPreviewLimit[norm]; saved > limit {
			limit = saved
		}
	}
	if limit <= len(data.Rows) || data.TotalRows <= len(data.Rows) || strings.TrimSpace(data.AbsPath) == "" {
		return data, limit
	}
	if s != nil && s.csvPreviewCache != nil {
		if ent, ok := s.csvPreviewCache[norm]; ok &&
			ent.absPath == data.AbsPath &&
			ent.limit == limit &&
			ent.sizeBytes == data.SizeBytes &&
			ent.modTime.Equal(data.ModTime) {
			return ent.data, limit
		}
	}
	expanded := LoadFilePreviewWithLimit(data.RelPath, data.AbsPath, data.Backlinks, limit)
	if expanded.ParseErr == "" && len(expanded.Rows) > len(data.Rows) {
		if s != nil {
			if s.csvPreviewCache == nil {
				s.csvPreviewCache = make(map[string]csvPreviewCacheEntry, 4)
			}
			s.csvPreviewCache[norm] = csvPreviewCacheEntry{
				absPath:   data.AbsPath,
				limit:     limit,
				sizeBytes: data.SizeBytes,
				modTime:   data.ModTime,
				data:      expanded,
			}
		}
		return expanded, limit
	}
	return data, limit
}

func (s *Shell) renderCSVPreviewSurface(tok theme.Tokens, data FilePreviewData) {
	data, currentLimit := s.resolveCSVPreviewData(data)
	metaSummary := fmt.Sprintf("%d 行 × %d 列 · %s", data.TotalRows, data.TotalCols, FormatFileSizeZH(data.SizeBytes))
	if data.TruncatedAtBytes && !data.TotalRowsKnown {
		metaSummary = fmt.Sprintf("已预览前 %d 行 · 共 %s", len(data.Rows), FormatFileSizeZH(data.SizeBytes))
	}
	if data.ColsTruncated {
		metaSummary += fmt.Sprintf(" · 仅显示前 %d 列", MaxCSVPreviewCols)
	}
	if data.Delimiter == ';' {
		metaSummary += " · 分号分隔"
	}
	scrollState := s.scrollStateFor("csv-preview:" + data.RelPath)

	csvRoot := ui.Column().Key("csv-preview-root:"+data.RelPath).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Surface),
		style.MinWidth(0),
		style.MinHeight(0),
	)
	s.attachFilePreviewContextMenu(csvRoot, tok, data)
	csvRoot.Children(func() {
		// Top calm header bar
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing12)),
			style.BorderWidth(0, 0, 1, 0),
			style.BorderColor(tok.HairlineDivider),
			style.NoShrink(true),
		).Children(func() {
			ui.Icon(lucide.Table()).Style(
				style.Width(float32(tok.IconMd)),
				style.Height(float32(tok.IconMd)),
				style.TextColor(tok.TextMuted),
				style.NoShrink(true),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(data.Name).Style(
					style.FontSize(float32(tok.TextSection)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
				ui.Text(metaSummary).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			s.renderFilePreviewActionButtons(tok, data.RelPath)
		})

		if data.ParseErr != "" {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
				style.Background(tok.Elevated),
				style.BorderWidth(0, 0, 1, 0),
				style.BorderColor(tok.HairlineDivider),
			).Children(func() {
				ui.Text(data.ParseErr).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.Warning),
				)
			})
		}

		// Horizontally and vertically scrollable styled read-only table with native
		// dual-axis scrollbars, sticky column headers on vertical scroll, and subtle edge fades.
		ui.Box().Key("csv-preview-scroll-wrap").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinWidth(0),
			style.MinHeight(0),
			style.Overflow(style.Clip),
		).Children(func() {
			ui.Box().
				Key("csv-preview-scroll").
				TrackScroll(scrollState).
				ScrollbarAxes(true, true).
				KeepScrollbars(true).
				Style(
					style.Direction(style.Vertical),
					style.Align(style.Start),
					style.Width(style.Fill),
					style.Height(style.Fill),
					style.MinWidth(0),
					style.MinHeight(0),
					style.Overflow(style.ScrollBoth),
				).Children(func() {
				ui.Column().Style(
					style.Padding(0, float32(tok.Spacing16), float32(tok.Spacing16), float32(tok.Spacing16)),
					style.Gap(float32(tok.Spacing12)),
					style.Align(style.Start),
					style.NoShrink(true),
				).Children(func() {
					if data.TotalCols == 0 && len(data.Headers) == 0 {
						ui.Text("当前表格为空").Style(
							style.Padding(float32(tok.Spacing16), 0),
							style.FontSize(float32(tok.TextBody)),
							style.TextColor(tok.TextMuted),
						)
						return
					}

					colW := computePreviewColWidths(data.Headers, data.Rows, data.TotalCols)
					numericCols := detectPreviewNumericCols(data.Rows, data.TotalCols)
					rowIdxW := float32(tok.Spacing48)
					totalTableW := rowIdxW + 2
					for _, w := range colW {
						totalTableW += w
					}

					ui.Column().Key("csv-preview-table").Style(
						style.Width(totalTableW),
						style.Margin(float32(tok.Spacing12), 0, 0, 0),
						style.NoShrink(true),
						style.Radius(float32(tok.PanelRadius)),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderSubtle),
						style.Background(tok.Surface),
					).Children(func() {
						// Sticky Table Header Row: locks to scroll viewport top during vertical scroll
						// while staying horizontally aligned with data columns.
						ui.Row().Key("csv-preview-header").Style(
							style.Width(style.Fill),
							style.Position(style.Sticky),
							style.Top(0),
							style.ZIndex(2),
							style.NoShrink(true),
							style.Background(tok.Elevated),
							style.BorderWidth(0, 0, 1, 0),
							style.BorderColor(tok.BorderSubtle),
							style.Align(style.Center),
						).Children(func() {
							ui.Box().Style(
								style.Width(rowIdxW),
								style.Align(style.End),
								style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
								style.BorderWidth(0, 1, 0, 0),
								style.BorderColor(tok.HairlineDivider),
								style.NoShrink(true),
							).Children(func() {
								ui.Text("#").Style(
									style.Width(style.Fill),
									style.TextAlign(style.End),
									style.FontSize(float32(tok.TextMeta)),
									style.FontWeight(style.Semibold),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
								)
							})
							for ci := 0; ci < data.TotalCols; ci++ {
								hdr := ""
								if ci < len(data.Headers) {
									hdr = strings.TrimSpace(data.Headers[ci])
								}
								if hdr == "" {
									hdr = fmt.Sprintf("列 %d", ci+1)
								}
								rightBorder := float32(1)
								if ci == data.TotalCols-1 {
									rightBorder = 0
								}
								isNum := ci < len(numericCols) && numericCols[ci]
								boxAlign := style.Start
								txtAlign := style.Start
								if isNum {
									boxAlign = style.End
									txtAlign = style.End
								}
								ui.Box().Style(
									style.Width(colW[ci]),
									style.Align(boxAlign),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
									style.BorderWidth(0, rightBorder, 0, 0),
									style.BorderColor(tok.HairlineDivider),
									style.NoShrink(true),
								).Children(func() {
									ui.Text(hdr).Style(
										style.Width(style.Fill),
										style.TextAlign(txtAlign),
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(style.Semibold),
										style.TextColor(tok.Text),
										style.SingleLine(true),
										style.Ellipsis("…"),
									).TooltipTruncated()
								})
							}
						})

						// Table Data Rows (default 50, expandable via footer Load More)
						for ri, row := range data.Rows {
							rowBg := tok.Surface
							if ri%2 == 1 {
								rowBg = tok.Elevated.Alpha(0.45)
							}
							bottomBorder := float32(1)
							if ri == len(data.Rows)-1 {
								bottomBorder = 0
							}
							ui.Row().Key(fmt.Sprintf("csv-row-%d", ri)).Style(
								style.Width(style.Fill),
								style.Background(rowBg),
								style.BorderWidth(0, 0, bottomBorder, 0),
								style.BorderColor(tok.HairlineDivider),
								style.Align(style.Center),
							).Children(func() {
								ui.Box().Style(
									style.Width(rowIdxW),
									style.Align(style.End),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
									style.BorderWidth(0, 1, 0, 0),
									style.BorderColor(tok.HairlineDivider),
									style.NoShrink(true),
								).Children(func() {
									ui.Text(fmt.Sprintf("%d", ri+1)).Style(
										style.Width(style.Fill),
										style.TextAlign(style.End),
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
										style.FontFeatures("tnum"),
										style.SingleLine(true),
									)
								})
								for ci := 0; ci < data.TotalCols; ci++ {
									val := ""
									if ci < len(row) {
										val = row[ci]
									}
									rightBorder := float32(1)
									if ci == data.TotalCols-1 {
										rightBorder = 0
									}
									isNum := ci < len(numericCols) && numericCols[ci]
									boxAlign := style.Start
									txtAlign := style.Start
									if isNum {
										boxAlign = style.End
										txtAlign = style.End
									}
									ui.Box().Style(
										style.Width(colW[ci]),
										style.Align(boxAlign),
										style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)),
										style.BorderWidth(0, rightBorder, 0, 0),
										style.BorderColor(tok.HairlineDivider),
										style.NoShrink(true),
									).Children(func() {
										ui.Text(val).Style(
											style.Width(style.Fill),
											style.TextAlign(txtAlign),
											style.FontSize(float32(tok.TextData)),
											style.TextColor(tok.Text),
											style.FontFeatures("tnum"),
											style.SingleLine(true),
											style.Ellipsis("…"),
										).TooltipTruncated()
									})
								}
							})
						}
					})
				})
			})

			// Left-edge subtle fade cue ONLY when horizontally scrolled right (X > 1).
			ui.Show(func() bool {
				showLeft, _ := csvPreviewFadeVisibility(scrollState.X(), scrollState.MaxX())
				return showLeft
			}, func() {
				ui.Box().
					Key("csv-preview-left-scroll-cue").
					IgnoreInput(true).
					AccessHidden(true).
					Style(
						style.Position(style.Absolute),
						style.Top(0),
						style.Bottom(0),
						style.Left(0),
						style.Width(csvPreviewFadeScrimWidth),
					).
					Draw(func(p *ui.Painter, b ui.Rect) {
						showLeft, _ := csvPreviewFadeVisibility(scrollState.X(), scrollState.MaxX())
						if !showLeft {
							return
						}
						paintCSVPreviewEdgeFade(p, b, tok.Surface, true)
					})
			})

			// Right-edge subtle fade cue + quiet chevron indicator when columns overflow viewport.
			ui.Show(func() bool {
				_, showRight := csvPreviewFadeVisibility(scrollState.X(), scrollState.MaxX())
				return showRight
			}, func() {
				ui.Box().
					Key("csv-preview-right-scroll-cue").
					IgnoreInput(true).
					AccessHidden(true).
					Style(
						style.Position(style.Absolute),
						style.Top(0),
						style.Bottom(0),
						style.Right(0),
						style.Width(csvPreviewFadeScrimWidth),
						style.Align(style.End),
						style.Justify(style.Center),
						style.Padding(0, float32(tok.Spacing4), 0, 0),
					).
					Draw(func(p *ui.Painter, b ui.Rect) {
						_, showRight := csvPreviewFadeVisibility(scrollState.X(), scrollState.MaxX())
						if !showRight {
							return
						}
						paintCSVPreviewEdgeFade(p, b, tok.Surface, false)
					}).
					Children(func() {
						ui.Icon(lucide.ChevronRight()).Style(
							style.Width(float32(tok.IconSm)),
							style.Height(float32(tok.IconSm)),
							style.TextColor(tok.TextMuted.Alpha(0.7)),
						)
					})
			})
		})

		// Fixed bottom footer bar OUTSIDE horizontal scroll container so scrolling right never clips it.
		if data.TotalCols > 0 || len(data.Headers) > 0 {
			footerNote := fmt.Sprintf("共 %d 行（只读预览）", data.TotalRows)
			if data.TruncatedAtBytes && !data.TotalRowsKnown {
				footerNote = fmt.Sprintf("已预览前 %d 行 · 共 %s（只读预览）", len(data.Rows), FormatFileSizeZH(data.SizeBytes))
			} else if data.TotalRows > len(data.Rows) {
				footerNote = fmt.Sprintf("仅展示前 %d 行 · 共 %d 行（只读预览）", len(data.Rows), data.TotalRows)
			}
			if data.ColsTruncated {
				footerNote += fmt.Sprintf(" · 已截断前 %d 列", MaxCSVPreviewCols)
			}
			normPath := normalizeTabRelPath(data.RelPath)
			ui.Row().Key("csv-preview-footer-bar").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing16)),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
				style.Background(tok.Surface),
				style.BorderWidth(1, 0, 0, 0),
				style.BorderColor(tok.HairlineDivider),
				style.NoShrink(true),
			).Children(func() {
				ui.Text(footerNote).Key("csv-preview-footer").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				)
				if data.TotalRows > MaxCSVPreviewRows && strings.TrimSpace(data.AbsPath) != "" {
					if len(data.Rows) < data.TotalRows {
						components.Button(fmt.Sprintf("加载更多 (+%d 行)", csvPreviewLoadMoreStep), components.ButtonGhost).
							Key("csv-preview-load-more").
							Style(style.NoShrink(true)).
							OnClick(func() {
								if s.csvPreviewLimit == nil {
									s.csvPreviewLimit = make(map[string]int, 4)
								}
								nextLimit := currentLimit + csvPreviewLoadMoreStep
								if nextLimit > data.TotalRows {
									nextLimit = data.TotalRows
								}
								s.csvPreviewLimit[normPath] = nextLimit
								s.Invalidate()
							})
					}
					if currentLimit > MaxCSVPreviewRows {
						components.Button(fmt.Sprintf("重置 %d 行", MaxCSVPreviewRows), components.ButtonGhost).
							Key("csv-preview-reset-rows").
							Style(style.NoShrink(true)).
							OnClick(func() {
								if s.csvPreviewLimit != nil {
									delete(s.csvPreviewLimit, normPath)
								}
								if s.csvPreviewCache != nil {
									delete(s.csvPreviewCache, normPath)
								}
								s.Invalidate()
							})
					}
				}
			})
		}
	})
}

func isPreviewMissingSentinel(trimmed string) bool {
	switch strings.ToLower(trimmed) {
	case "", "-", "—", "–", "na", "n/a", "nan", "null", "none":
		return true
	}
	return false
}

func parsePreviewFloat(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	s = strings.TrimSuffix(s, "%")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func isPreviewNumericValue(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	// Strip scientific comparison prefixes (e.g. "< 0.001", ">= 50", "≤ 0.05").
	for _, pfx := range []string{"<=", ">=", "≤", "≥", "<", ">", "~"} {
		if strings.HasPrefix(s, pfx) {
			s = strings.TrimSpace(strings.TrimPrefix(s, pfx))
			break
		}
	}
	if parsePreviewFloat(s) {
		return true
	}
	// Support scientific mean ± SD (e.g. "84.2 ± 3.1") and E:T ratios (e.g. "10:1", "2.5:1").
	if parts := strings.Split(s, "±"); len(parts) == 2 {
		return parsePreviewFloat(parts[0]) && parsePreviewFloat(parts[1])
	}
	if parts := strings.Split(s, ":"); len(parts) == 2 {
		return parsePreviewFloat(parts[0]) && parsePreviewFloat(parts[1])
	}
	// Support numeric measurements with a short unit suffix (e.g. "12.5 µM", "37.0 °C", "1.2e-4 ng/mL").
	if fields := strings.Fields(s); len(fields) == 2 && parsePreviewFloat(fields[0]) && len([]rune(fields[1])) <= 8 {
		return true
	}
	return false
}

// detectPreviewNumericCols inspects sample rows to determine which CSV/TSV
// columns hold numeric/ratio measurements and should be right-aligned.
func detectPreviewNumericCols(rows [][]string, totalCols int) []bool {
	out := make([]bool, totalCols)
	if totalCols <= 0 || len(rows) == 0 {
		return out
	}
	for ci := 0; ci < totalCols; ci++ {
		nonEmpty := 0
		numeric := 0
		for ri := 0; ri < len(rows) && ri < MaxCSVPreviewRows; ri++ {
			if ci >= len(rows[ri]) {
				continue
			}
			v := strings.TrimSpace(rows[ri][ci])
			if isPreviewMissingSentinel(v) {
				continue
			}
			nonEmpty++
			if isPreviewNumericValue(v) {
				numeric++
			}
		}
		if nonEmpty > 0 && numeric*10 >= nonEmpty*8 {
			out[ci] = true
		}
	}
	return out
}

func measurePreviewCellWidth(text string, isHeader bool) float32 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0
	}
	var w float32
	for _, r := range trimmed {
		switch {
		case r > 0x7f:
			w += 13.0
		case strings.ContainsRune("il1.,:;|!' -/()", r):
			w += 5.0
		case strings.ContainsRune("WMGQODHN%", r):
			w += 8.4
		default:
			w += 7.2
		}
	}
	if isHeader {
		w *= 1.06
	}
	return w
}

func computePreviewColWidths(headers []string, rows [][]string, totalCols int) []float32 {
	out := make([]float32, totalCols)
	for ci := 0; ci < totalCols; ci++ {
		var maxW float32
		if ci < len(headers) {
			hdr := strings.TrimSpace(headers[ci])
			if hdr == "" {
				hdr = fmt.Sprintf("列 %d", ci+1)
			}
			if hw := measurePreviewCellWidth(hdr, true); hw > maxW {
				maxW = hw
			}
		}
		for ri := 0; ri < len(rows) && ri < MaxCSVPreviewRows; ri++ {
			if ci < len(rows[ri]) {
				if cw := measurePreviewCellWidth(rows[ri][ci], false); cw > maxW {
					maxW = cw
				}
			}
		}
		// Cell horizontal padding (8px * 2) + 8px cushion, snapped cleanly to 4px grid.
		w := float32(math.Ceil(float64(maxW+24)/4.0) * 4.0)
		if w < 56 {
			w = 56
		}
		if w > 220 {
			w = 220
		}
		out[ci] = w
	}
	return out
}

func (s *Shell) renderHeavyFileMetadataCard(tok theme.Tokens, data FilePreviewData) {
	icon := lucide.FileText()
	if data.FileKind == vault.FileKindData {
		icon = lucide.Table()
	} else if data.FileKind == vault.FileKindImage {
		icon = lucide.Image()
	}
	extBadge := strings.ToUpper(strings.TrimPrefix(data.Ext, "."))
	if extBadge == "" {
		extBadge = "FILE"
	}
	modText := "—"
	if !data.ModTime.IsZero() {
		modText = data.ModTime.Format("2006-01-02 15:04")
	}

	heavyRoot := ui.ScrollView().Key("heavy-file-card-scroll:"+data.RelPath).Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Surface),
	)
	s.attachFilePreviewContextMenu(heavyRoot, tok, data)
	heavyRoot.Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing24)),
			style.Align(style.Center),
		).Children(func() {
			ui.Column().Key("heavy-file-card").Style(
				style.Width(style.Fill),
				style.MaxWidth(float32(tok.Spacing48)*12),
				style.Padding(float32(tok.Spacing24)),
				style.Gap(float32(tok.Spacing16)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
			).Children(func() {
				// Title + Ext badge
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					ui.Box().Style(
						style.Width(float32(tok.Spacing32)),
						style.Height(float32(tok.Spacing32)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.HairlineDivider),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.NoShrink(true),
					).Children(func() {
						ui.Icon(icon).Style(
							style.Width(float32(tok.IconMd)),
							style.Height(float32(tok.IconMd)),
							style.TextColor(tok.TextMuted),
						)
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(data.Name).Style(
							style.FontSize(float32(tok.TextSection)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
						ui.Text("文件信息卡 · " + extBadge).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				// Metadata rows
				metaRows := [][2]string{
					{"路径", data.RelPath},
					{"大小", FormatFileSizeZH(data.SizeBytes)},
					{"修改时间", modText},
				}
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, mr := range metaRows {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
							ui.Text(mr[0]).Style(
								style.Width(float32(tok.Spacing48)+float32(tok.Spacing24)),
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.NoShrink(true),
							)
							ui.Text(mr[1]).Style(
								style.FontSize(float32(tok.TextData)),
								style.TextColor(tok.Text),
								style.FontFeatures("tnum"),
								style.Grow(1),
								style.MinWidth(0),
								style.SingleLine(true),
								style.Ellipsis("…"),
							).TooltipTruncated()
						})
					}
				})

				// Backlinks list
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(fmt.Sprintf("反向引用 (%d)", len(data.Backlinks))).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.TextMuted),
					)
					if len(data.Backlinks) == 0 {
						ui.Text("暂无笔记引用此文件").Style(
							style.FontSize(float32(tok.TextData)),
							style.TextColor(tok.TextMuted),
						)
					} else {
						for _, bl := range data.Backlinks {
							bl := bl
							lbl := firstNonEmptyStr(bl.SourceTitle, bl.SourceRel)
							btn := ui.ButtonBase().Key("heavy-bl:" + bl.SourceRel).Label(lbl).Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Justify(style.Start),
								style.Hover(style.Background(tok.GhostHover)),
							)
							btn.Children(func() {
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Icon(lucide.FileText()).Style(
										style.Width(float32(tok.IconSm)),
										style.Height(float32(tok.IconSm)),
										style.TextColor(tok.TextMuted),
									)
									ui.Text(lbl).Style(
										style.FontSize(float32(tok.TextData)),
										style.TextColor(tok.Accent),
										style.SingleLine(true),
										style.Ellipsis("…"),
									)
								})
							})
							btn.OnClick(func() {
								s.OpenFileInPane(s.ActivePaneID, bl.SourceRel, lbl, s.DefaultFileOpenMode(), false)
								s.Invalidate()
							})
						}
					}
				})

				if data.TextSnippet != "" {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					ui.Box().Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.HairlineDivider),
					).Children(func() {
						ui.Text(data.TextSnippet).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.Text),
						)
					})
				}

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				// Quiet action buttons
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					s.renderFilePreviewActionButtons(tok, data.RelPath)
				})
			})
		})
	})
}
