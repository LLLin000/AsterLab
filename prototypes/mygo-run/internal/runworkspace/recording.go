package runworkspace

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/assays"
	"asterlab-mygo-prototype/internal/resultgrid"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
)

// ViewKind identifies the presentation of the recording module. The data
// source is always the same; the kind only selects how it is drawn.
type ViewKind string

const (
	ViewPlate   ViewKind = "plate"
	ViewTable   ViewKind = "table"
	ViewGallery ViewKind = "gallery"
	ViewForm    ViewKind = "form"
)

// LinkedAsset is a reference to a local file. Encoding never stores an absolute
// path in AsterML; root_id + relative_path is the durable identity.
type LinkedAsset struct {
	AssetID      string
	RootID       string
	RelativePath string
	MediaType    string
	Size         int64
	ModTime      string
	SHA256       string
	Available    bool
	WellID       string
	Timepoint    string
	FOVIndex     uint32
	LinkedTo     AssetLink
}

// AssetLink names the experiment object an asset belongs to.
type AssetLink struct {
	RunID    string
	TaskKey  string
	SampleID string
}

// SelectKind chooses the recording view for a task. The grid is the Core-backed
// plate/table record when one exists; a plate schema wins because it is the
// richest record for that task. Otherwise a measurement profile maps to a
// table, and any task with linked files can offer a gallery.
func SelectKind(task *RunTaskViewModel, grid *resultgrid.Grid, assets []LinkedAsset) ViewKind {
	if grid != nil && grid.Rows() > 0 && grid.Columns() > 0 {
		if assays.DefaultViewForSchema(grid.Schema) == "table" {
			return ViewTable
		}
		return ViewPlate
	}
	if task == nil {
		return ViewForm
	}
	if len(assets) > 0 {
		return ViewGallery
	}
	for _, m := range task.Modules {
		if m.Kind == "data_table" || m.Kind == "readout" || m.Kind == "measurement_profile" {
			return ViewTable
		}
	}
	if len(task.Actual.Measurements) > 0 {
		return ViewTable
	}
	return ViewForm
}

// RecordingView renders the unified recording module: the same data backed by
// plate, table, gallery, or form. The host supplies the write callbacks.
type RecordingView struct {
	RunID string
	Kind  ViewKind
	Grid  *resultgrid.Grid
	// Blind masks group identity in plate and table rendering. It is view
	// state, not data: the toggle lives in the Run header/bench and Core's
	// run.workspace blind projection is the authority (UX-P3, UX-DESIGN).
	Blind  bool
	Assets []LinkedAsset
	// PlannedWells/PlannedTimepoints/PlannedFOV carry the frozen plan's
	// capture slots into the gallery so whole unphotographed wells render
	// as gaps from the same source as the bench strip (UX-P4, UX-P5).
	// Empty means the plan declares no slots; recorded extras still show.
	PlannedWells      []string
	PlannedTimepoints []string
	PlannedFOV        int
	Task              *RunTaskViewModel
	OnOpenAsset       func(asset LinkedAsset)
	OnRelocate        func(asset LinkedAsset)
	OnRelabelAsset    func(asset LinkedAsset)
	// OnUnlinkAsset drops one link through Core; the host syncs every
	// surface after the write (UX-P5, UX-STATE).
	OnUnlinkAsset func(asset LinkedAsset)
	OnLinkFile    func(asset LinkedAsset)
	OnTimeline    func()
	// LinkErr holds the Core rejection cause for the last link attempt on this
	// task so the recording surface can show cause + retry (UX-P5).
	LinkErr string
	// AssetErr holds the failure cause for the last asset open/relocate/load
	// attempt so the asset list renders a persistent banner with retry (UX-P5).
	AssetErr        string
	OnRetryAssetErr func()
	OnKindChange    func(kind ViewKind)
	OnSaveBatch     func(cells []resultgrid.Cell)

	viewHost kit.ViewHost
	bodyRev  *ui.Signal[uint64]
	signals  *kit.SignalPool
}

func (r *RecordingView) host() *kit.ViewHost {
	if r == nil {
		return nil
	}
	return &r.viewHost
}

func (r *RecordingView) ensureBodyRev() *ui.Signal[uint64] {
	if r.bodyRev == nil {
		r.bodyRev = ui.NewSignal[uint64](0)
	}
	return r.bodyRev
}

func (r *RecordingView) pool() *kit.SignalPool {
	if r == nil {
		return nil
	}
	if r.signals == nil {
		r.signals = kit.NewSignalPool()
	}
	return r.signals
}

// Invalidate schedules a reactive rebuild of the recording view.
func (r *RecordingView) Invalidate() {
	if r == nil {
		return
	}
	r.viewHost.Invalidate()
	if r.bodyRev != nil {
		r.bodyRev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// invalidateHeader refreshes the header and error banners without remounting
// an active PlateView (whose SignalPool FocusBind cannot be double-mounted in
// the same frame).
func (r *RecordingView) invalidateHeader() {
	if r == nil {
		return
	}
	r.viewHost.Invalidate()
}

// Render draws the selected view plus a compact view switcher and the single
// Core write action. Save lives in the header so it stays visible while the
// plate or table is scrolled.
func (r *RecordingView) Render() {
	c := ui.Current()
	if r == nil || r.Task == nil {
		return
	}
	r.renderBody(c)
}

func (r *RecordingView) renderBody(c *ui.Context) {
	t := c.Theme()
	tokens := theme.GetTokens(t)
	recovered := syncGridDraft(r.RunID, r.Task.TaskKey, r.Grid, time.Now())
	// The Run blind switch is the single mask source: the grid's Blind flag
	// is re-applied every render so plate and table never disagree, and
	// unmasking restores the groups already in the cells.
	if r.Grid != nil {
		r.Grid.Blind = r.Blind
	}
	saveNow := func() {
		if r.Grid == nil || r.OnSaveBatch == nil {
			return
		}
		if r.Grid.State == resultgrid.StateSaving {
			return
		}
		if err := r.Grid.CommitPendingEdit(); err != nil {
			r.Grid.Error = err.Error()
			r.Grid.State = resultgrid.StateError
			return
		}
		r.Grid.Error = ""
		r.OnSaveBatch(r.Grid.Cells)
	}
	if r.Grid != nil && r.OnSaveBatch != nil {
		ui.Shortcut(ui.Cmd, ui.KeyS, func() {
			saveNow()
			r.invalidateHeader()
		})
	}
	r.host().Render(func() {
		views := r.availableViews()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
			for _, v := range views {
				v := v
				label := viewLabel(v)
				b := ui.ButtonBase().Style(s.Padding(3, 10), s.Radius(5))
				if v == r.Kind {
					b.Style(s.Background(s.Palette.Accent))
					b.Children(func() {
						ui.Text(label).Style(s.FontSize(t.Rem(.76)), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
					})
				} else {
					b.Children(func() {
						ui.Text(label).Style(s.FontSize(t.Rem(.76)), s.TextColor(s.Palette.TextMuted))
					})
				}
				b.OnClick(func() {
					blocked := false
					if r.Grid != nil {
						if err := r.Grid.CommitPendingEdit(); err != nil {
							r.Grid.Error = err.Error()
							r.Grid.State = resultgrid.StateError
							blocked = true
						}
					}
					if !blocked {
						r.Kind = v
						if r.OnKindChange != nil {
							r.OnKindChange(v)
						}
					}
					r.Invalidate()
				})
			}
			if r.Grid != nil && r.Grid.State == resultgrid.StateSaved {
				ui.Row().Style(s.Gap(float32(tokens.Spacing4)), s.Align(s.Center)).Children(func() {
					geo.StatusGlyph(tokens.Tokens, geo.StatusDone, geo.WithStatusSize(12), geo.WithSignalDone(), geo.WithStatusLabel("已保存"))
					ui.Text("已保存").Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tokens.SuccessText))
				})
			} else if r.Grid != nil && r.OnSaveBatch != nil {
				// UX-STATE, UX-P5: make unsaved, saving, and retryable failure states explicit beside Save.
				switch r.Grid.State {
				case resultgrid.StateError:
					ui.Row().Style(s.Gap(float32(tokens.Spacing4)), s.Align(s.Center)).Children(func() {
						geo.StatusGlyph(tokens.Tokens, geo.StatusBlocked, geo.WithStatusSize(12), geo.WithStatusColor(tokens.DangerText), geo.WithStatusLabel("保存失败"))
						ui.Text("保存失败").Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tokens.DangerText))
					})
				case resultgrid.StateSaving:
					ui.Row().Style(s.Gap(float32(tokens.Spacing4)), s.Align(s.Center)).Children(func() {
						geo.StatusGlyph(tokens.Tokens, geo.StatusActive, geo.WithStatusSize(12), geo.WithStatusColor(tokens.WarningText), geo.WithStatusLabel("保存中"))
						ui.Text("保存中…").Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
					})
				default:
					ui.Row().Style(s.Gap(float32(tokens.Spacing4)), s.Align(s.Center)).Children(func() {
						geo.StatusGlyph(tokens.Tokens, geo.StatusDraft, geo.WithStatusSize(12), geo.WithStatusColor(tokens.WarningText), geo.WithStatusLabel("未保存"))
						ui.Text("未保存").Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tokens.WarningText))
					})
				}
				saveLabel := "保存读数"
				if r.Grid.State == resultgrid.StateError {
					saveLabel = "重试保存"
				}
				// UX-P1: one primary per task state. Reads stay primary while
				// the readout is the task's job; once the task can complete
				// (no readout plan left), 标记完成 owns the primary and the
				// save demotes so the two never compete.
				saveStyle := components.ButtonPrimary
				if canMarkComplete(r.Task) {
					saveStyle = components.ButtonSecondary
				}
				save := components.Button(saveLabel, saveStyle)
				save.Disabled(r.Grid.State == resultgrid.StateSaving)
				save.OnClick(func() {
					if r.Grid.State != resultgrid.StateSaving {
						saveNow()
						r.invalidateHeader()
					}
				})
			}
		})
		if r.Grid != nil && r.Grid.State == resultgrid.StateError && r.Grid.Error != "" {
			// UX-P5 / UX-STATE / UX-DONE: retain the Core rejection cause and choose guidance per cause.
			headline, guidance := gridErrorPresentation(r.Grid.Error)
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tokens.Spacing8), float32(tokens.Spacing12)), s.Radius(float32(tokens.ControlRadius)), s.Gap(float32(tokens.Spacing8)), s.Background(tokens.DangerBg), s.Align(s.Center)).Children(func() {
				geo.StatusGlyph(tokens.Tokens, geo.StatusBlocked, geo.WithStatusSize(14), geo.WithStatusColor(tokens.DangerText), geo.WithStatusLabel("错误"))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tokens.Spacing4))).Children(func() {
					ui.Text(headline).Style(s.FontSize(float32(tokens.TextMeta)), s.TextColor(tokens.DangerText))
					ui.Text(guidance).Style(s.FontSize(float32(tokens.TextMeta)), s.TextColor(tokens.DangerText))
				})
			})
		}
		if r.Kind != ViewGallery && r.AssetErr != "" {
			renderAssetErrBanner(r.AssetErr, r.OnRetryAssetErr, t, tokens)
		}

		if recovered && r.Grid != nil && r.Grid.State != resultgrid.StateSaved {
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tokens.Spacing8), float32(tokens.Spacing12)), s.Radius(float32(tokens.ControlRadius)), s.Background(tokens.WarningBg), s.Align(s.Center), s.Gap(float32(tokens.Spacing8))).Children(func() {
				geo.StatusGlyph(tokens.Tokens, geo.StatusDraft, geo.WithStatusSize(14), geo.WithStatusColor(tokens.WarningText), geo.WithStatusLabel("草稿"))
				ui.Text("已恢复上次未保存的录入草稿（按 Ctrl+S 保存记录）").Style(s.FontSize(float32(tokens.TextMeta)), s.TextColor(tokens.WarningText))
				ui.Spacer()
				components.Button("丢弃草稿", components.ButtonGhost).OnClick(func() {
					discardGridDraft(r.RunID, r.Task.TaskKey, r.Grid)
					r.Invalidate()
				})
			})
		}
	})
	bodyRev := r.ensureBodyRev()
	ui.DynamicOn(bodyRev.Get, func(uint64) {
		switch r.Kind {
		case ViewPlate:
			r.renderPlate()
		case ViewTable:
			r.renderTable()
		case ViewGallery:
			r.renderGallery()
		default:
			r.renderForm()
		}
	})
}

func (r *RecordingView) availableViews() []ViewKind {
	out := []ViewKind{}
	if r.Grid != nil && r.Grid.Rows() > 0 && r.Grid.Columns() > 0 {
		if assays.DefaultViewForSchema(r.Grid.Schema) == "table" {
			out = append(out, ViewTable, ViewPlate)
		} else {
			out = append(out, ViewPlate, ViewTable)
		}
	} else if len(r.Task.Actual.Measurements) > 0 {
		out = append(out, ViewTable)
	}
	if len(r.Assets) > 0 || r.OnLinkFile != nil {
		out = append(out, ViewGallery)
	}
	if len(out) == 0 {
		out = append(out, ViewForm)
	}
	return out
}

func viewLabel(kind ViewKind) string {
	switch kind {
	case ViewPlate:
		return "孔板"
	case ViewTable:
		return "表格"
	case ViewGallery:
		return "图片与文件"
	default:
		return "表单"
	}
}

// cellStatusLabel maps a Core cell status to operator-facing wording, never the
// raw enum value (UX-STATE).
func cellStatusLabel(status string) string {
	switch status {
	case "raw", "recorded":
		return "已记录"
	case "missing", "":
		return "缺失"
	case "excluded":
		return "排除"
	}
	return status
}

// renderPlate draws the plate view fed by the result grid.
func (r *RecordingView) renderPlate() {
	if r.Grid == nil {
		ui.Text("当前步骤未配置孔板读数表。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Column().Key("recording-plate").Style(s.Width(s.Fill)).Children(func() {
		resultgrid.PlateView(r.Grid)
	})
}

// renderTable draws a table projection of the same Core-backed grid. It never
// becomes a second authoritative dataset: identity and values come from Grid.
func (r *RecordingView) renderTable() {
	c := ui.Current()
	t := c.Theme()
	if r.Grid == nil {
		if len(r.Task.Actual.Measurements) == 0 {
			ui.Text("尚无已记录的实际读数。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			return
		}
		ui.Box().Style(s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(8)).Children(func() {
			ui.Text("样本").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Text("字段").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Text("数值").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Text("状态").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			for _, m := range r.Task.Actual.Measurements {
				ui.Text(m.SampleID).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
				ui.Text(m.Field).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Text(m.Value+" "+m.Unit).Style(s.FontSize(12), s.FontFeatures("tnum"))
				ui.Text(cellStatusLabel(m.Status)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
		return
	}
	g := r.Grid
	// UX-P1, UX-P3, UX-P4, UX-P5, UX-LAYOUT: keep the themed record table aligned and readable at both breakpoints.
	ui.ScrollView().Key("recording-table").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(.75))).Children(func() {
			posHeader := "孔位"
			if g.Schema.Layout != "" && g.Schema.Layout != "plate96" {
				posHeader = "位置"
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1.5)), s.Padding(t.Space(.5), t.Space(1))).Children(func() {
				ui.Text(posHeader+" / 样本").Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text("字段").Style(s.Width(68), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text("数值").Style(s.Width(88), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text("状态").Style(s.Width(44), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			})
			for _, cell := range g.Cells {
				cell := cell
				rr, cc := cell.Row, cell.Column
				well := ""
				if rr < len(g.Schema.RowLabels) && cc < len(g.Schema.ColumnLabels) {
					if g.Schema.Layout == "" || g.Schema.Layout == "plate96" {
						well = g.Schema.RowLabels[rr] + g.Schema.ColumnLabels[cc]
					} else {
						well = g.Schema.RowLabels[rr] + " · " + g.Schema.ColumnLabels[cc]
					}
				}
				input, ok := g.InputAt(rr, cc)
				if !ok {
					continue
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1.5)), s.Padding(t.Space(.75), t.Space(1)), s.Radius(6), s.Background(s.Palette.
					Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
					Border)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(well).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"))
						meta := cell.SampleID
						// UX-P2, UX-DESIGN: the blind mask hides group
						// treatment names in table rows too; sample
						// coordinates stay visible.
						if !r.Blind && cell.Group != "" && cell.Group != cell.SampleID {
							meta += " · " + cell.Group
						}
						meta += fmt.Sprintf(" · 重复 %d", cell.Replicate)
						ui.Text(meta).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
					})
					ui.Text(cell.Field).Style(s.Width(68), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
					inputSig := r.pool().String("cell-input:"+well, input)
					e := ui.TextInput(inputSig).Placeholder("—").Style(s.Width(88), s.Padding(4))
					e.Label(well + " 读数").OnFocus(func(focused bool) {
						if focused {
							g.FocusInput = well
						}
					})
					if well == g.FocusInput {
						// Focus follows the same well when a breakpoint rebuilds
						// the field (UX-03).
						e.AutoFocus()
					}
					e.OnChange(func() {
						val := inputSig.Peek()
						*input = val
						if val == "" {
							cell.Value, cell.Status = nil, "missing"
							if err := g.SetCell(cell); err != nil {
								g.Error = err.Error()
								g.State = resultgrid.StateError
							}
						} else if v, err := strconv.ParseFloat(val, 64); err != nil {
							g.Error = "请输入数字"
							g.State = resultgrid.StateError
						} else {
							cell.Value, cell.Status = &v, "raw"
							if err := g.SetCell(cell); err != nil {
								g.Error = err.Error()
								g.State = resultgrid.StateError
							}
						}
					})
					status := cell.Status
					if status == "" {
						status = "missing"
					}
					ui.Text(cellStatusLabel(status)).Style(s.Width(44), s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			}
		})
	})
	if g.Error != "" {
		ui.Text(g.Error).Style(s.FontSize(t.Rem(.75)), s.TextColor(s.Palette.Danger))
	}
}

// assetMatrix groups linked assets strictly by Core coordinates. Missing any
// coordinate stays in the explicit unlabelled bucket; paths are never parsed.
// Planned wells/timepoints from the frozen plan are unioned in so whole
// unphotographed wells render as gaps instead of vanishing (UX-P4, UX-P5):
// plan order first, recorded extras after. Gaps on planned-but-empty cells
// are 1..fovPerWell; without a plan FOV only holes between recorded frames
// are flagged, never a total.
type assetMatrixCell struct {
	WellID     string
	Timepoint  string
	Assets     []LinkedAsset
	FOVIndices []uint32
	Gaps       []uint32
}

func assetMatrix(assets []LinkedAsset, planWells, planTimepoints []string, fovPerWell int) []assetMatrixCell {
	type key struct{ well, timepoint string }
	groups := map[key][]LinkedAsset{}
	for _, asset := range assets {
		k := key{asset.WellID, asset.Timepoint}
		if k.well == "" || k.timepoint == "" || asset.FOVIndex == 0 {
			k = key{"未标注", ""}
		}
		groups[k] = append(groups[k], asset)
	}
	// The plan leads: planned wells render even with zero links.
	wanted := map[string]bool{}
	orderedWells := make([]string, 0, len(planWells))
	for _, well := range planWells {
		if well = strings.TrimSpace(well); well != "" && !wanted[well] {
			wanted[well] = true
			orderedWells = append(orderedWells, well)
		}
	}
	extraWells := []string{}
	for k := range groups {
		if k.well == "未标注" || wanted[k.well] {
			continue
		}
		wanted[k.well] = true
		extraWells = append(extraWells, k.well)
	}
	sort.Strings(extraWells)
	orderedWells = append(orderedWells, extraWells...)
	wantTime := map[string]bool{}
	orderedTimes := make([]string, 0, len(planTimepoints))
	for _, tp := range planTimepoints {
		if tp = strings.TrimSpace(tp); tp != "" && !wantTime[tp] {
			wantTime[tp] = true
			orderedTimes = append(orderedTimes, tp)
		}
	}
	extraTimes := []string{}
	for k := range groups {
		if k.timepoint == "" || wantTime[k.timepoint] {
			continue
		}
		wantTime[k.timepoint] = true
		extraTimes = append(extraTimes, k.timepoint)
	}
	sort.Strings(extraTimes)
	orderedTimes = append(orderedTimes, extraTimes...)
	keys := make([]key, 0, len(orderedWells)*len(orderedTimes)+1)
	for _, well := range orderedWells {
		for _, tp := range orderedTimes {
			keys = append(keys, key{well, tp})
		}
	}
	if _, ok := groups[key{"未标注", ""}]; ok {
		keys = append(keys, key{"未标注", ""})
	}
	cells := make([]assetMatrixCell, 0, len(keys))
	for _, k := range keys {
		cell := assetMatrixCell{WellID: k.well, Timepoint: k.timepoint, Assets: groups[k]}
		if k.well != "未标注" {
			seen := map[uint32]bool{}
			for _, asset := range cell.Assets {
				if !seen[asset.FOVIndex] {
					cell.FOVIndices = append(cell.FOVIndices, asset.FOVIndex)
					seen[asset.FOVIndex] = true
				}
			}
			sort.Slice(cell.FOVIndices, func(i, j int) bool {
				return cell.FOVIndices[i] < cell.FOVIndices[j]
			})
			if len(cell.Assets) == 0 {
				// Whole well unphotographed: every planned slot is a gap.
				for i := 1; i <= fovPerWell; i++ {
					cell.Gaps = append(cell.Gaps, uint32(i))
				}
			} else if fovPerWell > 0 {
				// Planned total bounds the row, like the bench strip.
				for i := 1; i <= fovPerWell; i++ {
					if !seen[uint32(i)] {
						cell.Gaps = append(cell.Gaps, uint32(i))
					}
				}
			} else {
				// No plan: only flag holes, never a total.
				var max uint32
				for _, fov := range cell.FOVIndices {
					if fov > max {
						max = fov
					}
				}
				for i := uint32(1); i < max; i++ {
					if !seen[i] {
						cell.Gaps = append(cell.Gaps, i)
					}
				}
			}
		}
		sort.Slice(cell.Assets, func(i, j int) bool {
			return cell.Assets[i].FOVIndex < cell.Assets[j].FOVIndex
		})
		cells = append(cells, cell)
	}
	return cells
}

// renderGallery draws the coordinate matrix, one asset preview, and file actions.
// The preview uses Core coordinates only, never path-derived data.
func (r *RecordingView) renderGallery() {
	c := ui.Current()
	t := c.Theme()
	tokens := theme.GetTokens(t)
	cells := assetMatrix(r.Assets, r.PlannedWells, r.PlannedTimepoints, r.PlannedFOV)
	ui.Column().Key("recording-gallery").Style(s.Gap(t.Space(2))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(1.5))).Children(func() {
			ui.Text("孔位 × 时间点").Style(s.FontSize(float32(tokens.TextBody)), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			ui.Textf("%d 个文件 · 本地引用", len(r.Assets)).
				Style(s.FontSize(float32(tokens.TextMeta)), s.TextColor(s.Palette.TextMuted))
			if r.OnLinkFile != nil {
				components.Button("关联本地文件", components.ButtonSecondary).OnClick(func() {
					r.OnLinkFile(LinkedAsset{LinkedTo: AssetLink{TaskKey: r.Task.TaskKey}})
					r.Invalidate()
				})
			}
		})
		if r.LinkErr != "" {
			ui.Row().Style(s.Padding(float32(tokens.Spacing8), float32(tokens.Spacing12)), s.Radius(float32(tokens.ControlRadius)), s.Background(tokens.DangerBg), s.BorderWidth(1), s.BorderColor(tokens.DangerText), s.Align(s.Center), s.Gap(float32(tokens.Spacing8))).Children(func() {
				geo.StatusGlyph(tokens.Tokens, geo.StatusBlocked, geo.WithStatusSize(14), geo.WithStatusColor(tokens.DangerText), geo.WithStatusLabel("关联失败"))
				ui.Text("关联失败："+r.LinkErr).Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tokens.DangerText))
				ui.Spacer()
				retry := components.Button("重新关联", components.ButtonPrimary)
				retry.OnClick(func() {
					if r.OnLinkFile != nil {
						r.OnLinkFile(LinkedAsset{LinkedTo: AssetLink{TaskKey: r.Task.TaskKey}})
						r.Invalidate()
					}
				})
			})
		}
		if r.AssetErr != "" {
			renderAssetErrBanner(r.AssetErr, r.OnRetryAssetErr, t, tokens)
		}
		if len(r.Assets) == 0 {
			ui.Text("尚未关联本地文件。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		if len(cells) > 0 {
			byKey, wells, times := map[[2]string]assetMatrixCell{}, []string{}, []string{}
			wellSet, timeSet := map[string]bool{}, map[string]bool{}
			var unlabelled *assetMatrixCell
			for i := range cells {
				cell := cells[i]
				if cell.WellID == "未标注" {
					unlabelled = &cell
					continue
				}
				byKey[[2]string{cell.WellID, cell.Timepoint}] = cell
				if !wellSet[cell.WellID] {
					wellSet[cell.WellID] = true
					wells = append(wells, cell.WellID)
				}
				if !timeSet[cell.Timepoint] {
					timeSet[cell.Timepoint] = true
					times = append(times, cell.Timepoint)
				}
			}
			// Cells arrive in plan fill order (planned wells/timepoints
			// first, recorded extras after); keep it so the strip and the
			// gallery read the same frozen plan in the same order (UX-P4).
			ui.ScrollView().Style(s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.MinWidth(float32(180+184*len(times))), s.Gap(t.Space(.5))).Children(func() {
					ui.Row().Style(s.Gap(t.Space(.5))).Children(func() {
						matrixCellBox("孔位", tokens, t, 180, func() {})
						for _, timepoint := range times {
							matrixCellBox(timepoint, tokens, t, 180, func() {})
						}
					})
					for _, well := range wells {
						well := well
						ui.Row().Style(s.Gap(t.Space(.5))).Children(func() {
							matrixCellBox(well, tokens, t, 180, func() {})
							for _, timepoint := range times {
								cell, exists := byKey[[2]string{well, timepoint}]
								matrixCellBox("", tokens, t, 180, func() {
									if !exists || (len(cell.Assets) == 0 && len(cell.Gaps) == 0) {
										ui.Text("1 个缺口 · 未关联视野").
											Style(s.FontSize(t.Rem(.7)), s.TextColor(tokens.WarningText))
										if r.OnLinkFile != nil {
											components.Button("补齐", components.ButtonSecondary).OnClick(func() {
												r.OnLinkFile(LinkedAsset{
													WellID: well, Timepoint: timepoint, FOVIndex: 1,
													LinkedTo: AssetLink{TaskKey: r.Task.TaskKey},
												})
												r.Invalidate()
											})
										}
										return
									}
									if len(cell.Gaps) > 0 {
										ui.Textf("%d 个缺口 · FOV %v", len(cell.Gaps), cell.Gaps).
											Style(s.FontSize(t.Rem(.7)), s.TextColor(tokens.WarningText))
										for _, gap := range cell.Gaps {
											gap := gap
											if r.OnLinkFile != nil {
												components.Button(fmt.Sprintf("补齐 FOV %d", gap), components.ButtonSecondary).OnClick(func() {
													r.OnLinkFile(LinkedAsset{
														WellID: well, Timepoint: timepoint, FOVIndex: gap,
														LinkedTo: AssetLink{TaskKey: r.Task.TaskKey},
													})
													r.Invalidate()
												})
											}
										}
									}
									if len(cell.FOVIndices) > 0 {
										ui.Textf("FOV %v", cell.FOVIndices).
											Style(s.FontSize(t.Rem(.7)), s.TextColor(s.Palette.Text))
									}
								})
							}
						})
					}
					if unlabelled != nil {
						matrixCellBox("未标注", tokens, t, 180, func() {
							ui.Textf("%d 个未标注文件", len(unlabelled.Assets)).
								Style(s.FontSize(t.Rem(.7)), s.TextColor(s.Palette.TextMuted))
						})
					}
				})
			})
		}
		if len(r.Assets) > 0 {
			selected := r.Assets[0]
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2)), s.Background(tokens.Surface), s.BorderWidth(1), s.BorderColor(tokens.Border), s.Gap(t.Space(.75))).Children(func() {
				ui.Text("资产预览").Style(s.FontSize(t.Rem(.78)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				ui.Text(selected.RelativePath).Style(s.FontSize(t.Rem(.72)), s.TextColor(s.Palette.TextMuted))
				ui.Textf("孔位：%s · 时间点：%s · 视野：%s",
					labelOr(selected.WellID, "未标注"), labelOr(selected.Timepoint, "未标注"),
					fovLabel(selected.FOVIndex)).Style(s.FontSize(t.Rem(.72)), s.TextColor(s.Palette.Text))
				if r.OnTimeline != nil {
					components.Button("返回 Run 时间线", components.ButtonGhost).OnClick(func() {
						r.OnTimeline()
					})
				}
			})
		}
		for _, a := range r.Assets {
			assetRow(a, r.OnOpenAsset, r.OnRelocate, r.OnRelabelAsset, r.OnUnlinkAsset, t, tokens)
		}
		if len(r.Task.Actual.Measurements) > 0 {
			ui.Divider()
			ui.Text("定量指标").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
			r.renderTable()
		}
	})
}

func matrixCellBox(title string, tokens theme.Tokens, t *ui.Theme, width float32, body func()) {
	ui.Column().Style(s.Width(width), s.MinHeight(76), s.Padding(t.Space(1), t.Space(1.25)), s.Background(tokens.Surface), s.BorderWidth(1), s.BorderColor(tokens.Border), s.Gap(t.Space(.5))).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(t.Rem(.75)), s.FontWeight(s.Bold), s.TextColor(t.Text))
		}
		body()
	})
}

func fovLabel(index uint32) string {
	if index == 0 {
		return "未标注"
	}
	return strconv.FormatUint(uint64(index), 10)
}

// assetRow renders one linked file with the actions its state allows: labelled
// links can be opened, relabelled or unlinked; missing files keep relocation;
// unlabelled files only offer relabelling. Every write goes through the host
// callbacks into Core, and the host syncs all surfaces after (UX-P5, UX-STATE).
func assetRow(a LinkedAsset, open, relocate, relabel, unlink func(LinkedAsset), t *ui.Theme, tokens theme.Tokens) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1.5), t.Space(2)), s.Radius(6), s.Background(tokens.Elevated), s.BorderWidth(1), s.BorderColor(tokens.Border), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
		name := a.RelativePath
		if name == "" {
			name = a.AssetID
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(name).Style(s.FontSize(t.Rem(.8)), s.FontWeight(600), s.TextColor(t.Text), s.SingleLine(true), s.Ellipsis("…"))
			meta := a.MediaType
			if a.Size > 0 {
				meta += " · " + humanSize(a.Size)
			}
			if meta != "" {
				ui.Text(meta).Style(s.FontSize(t.Rem(.7)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			}
			if a.WellID == "" || a.Timepoint == "" || a.FOVIndex == 0 {
				ui.Text("未标注 · 可重设坐标或解除关联").
					Style(s.FontSize(t.Rem(.68)), s.FontWeight(s.Bold), s.TextColor(tokens.WarningText))
			}
		})
		if a.WellID == "" || a.Timepoint == "" || a.FOVIndex == 0 {
			if relabel != nil {
				components.Button("重设坐标", components.ButtonGhost).OnClick(func() {
					relabel(a)
				})
			}
			if unlink != nil {
				components.Button("解除关联", components.ButtonGhost).OnClick(func() {
					unlink(a)
				})
			}
			return
		}
		if !a.Available {
			// UX-P5 / UX-STATE: keep a missing asset link visible and offer relocation.
			ui.Row().Style(s.Padding(2, 7), s.Radius(5), s.Background(tokens.WarningBg)).Children(func() {
				ui.Text("未解析 · 文件不可用").Style(s.FontSize(t.Rem(.68)), s.FontWeight(s.Bold), s.TextColor(tokens.WarningText))
			})
			if relocate != nil {
				components.Button("重新定位", components.ButtonGhost).OnClick(func() {
					relocate(a)
				})
			}
			if unlink != nil {
				components.Button("解除关联", components.ButtonGhost).OnClick(func() {
					unlink(a)
				})
			}
			return
		}
		if open != nil {
			components.Button("打开", components.ButtonGhost).OnClick(func() {
				open(a)
			})
		}
		if relabel != nil {
			components.Button("重设坐标", components.ButtonGhost).OnClick(func() {
				relabel(a)
			})
		}
		if unlink != nil {
			components.Button("解除关联", components.ButtonGhost).OnClick(func() {
				unlink(a)
			})
		}
	})
}

func gridErrorPresentation(errMsg string) (string, string) {
	lower := strings.ToLower(errMsg)
	switch {
	case strings.Contains(errMsg, "实验数据已保存") || (strings.Contains(errMsg, "刷新") && (strings.Contains(errMsg, "已写入 Core") || strings.Contains(errMsg, "已保存到 Core"))):
		return errMsg, "实验数据已妥善保存，仅界面刷新未完成；请点击重试刷新。"
	case strings.Contains(lower, "conflict") || strings.Contains(errMsg, "冲突") || strings.Contains(lower, "revision"):
		return "未保存 · " + errMsg, "实验记录已在其他窗口更新，请重新加载当前运行核对后再保存。"
	case strings.Contains(errMsg, "未接受全部单元格") || strings.Contains(errMsg, "被 Core 拒绝") || strings.Contains(lower, "rejected") || strings.Contains(lower, "invalid"):
		return "未保存 · " + errMsg, "部分单元格数值、状态或孔位不符合实验方案要求，请核对后重试保存。"
	case strings.Contains(lower, "permission") || strings.Contains(lower, "read-only") || strings.Contains(lower, "denied") || strings.Contains(errMsg, "权限") || strings.Contains(errMsg, "只读"):
		return "未保存 · " + errMsg, "检查目标目录权限后，点击重试保存。"
	case strings.Contains(errMsg, "请输入数字") || strings.Contains(lower, "cell coordinate") || strings.Contains(lower, "must be finite") || strings.Contains(lower, "missing status"):
		return "未保存 · " + errMsg, "请修正无效的单元格输入后，重新提交并保存。"
	default:
		return "未保存 · " + errMsg, "请根据上方错误原因排查后，点击重试保存。"
	}
}

func renderAssetErrBanner(message string, onRetry func(), t *ui.Theme, tokens theme.Tokens) {
	if message == "" {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tokens.Spacing8), float32(tokens.Spacing12)), s.Radius(float32(tokens.ControlRadius)), s.Background(tokens.DangerBg), s.BorderWidth(1), s.BorderColor(tokens.DangerText), s.Align(s.Center), s.Gap(float32(tokens.Spacing8))).Children(func() {
		geo.StatusGlyph(tokens.Tokens, geo.StatusBlocked, geo.WithStatusSize(14), geo.WithStatusColor(tokens.DangerText), geo.WithStatusLabel("错误"))
		ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(message).Style(s.FontSize(float32(tokens.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tokens.DangerText))
		})
		if onRetry != nil {
			components.Button("重试", components.ButtonPrimary).OnClick(func() {
				onRetry()
			})
		}
	})
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// renderForm draws the actual-parameter form, comparing planned vs actual.
func (r *RecordingView) renderForm() {
	c := ui.Current()
	t := c.Theme()
	tokens := theme.GetTokens(t)
	planned := r.Task.Planned
	if planned == nil || len(planned.Parameters) == 0 {
		ui.Text("此步骤没有计划参数。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		return
	}
	ui.Column().Key("recording-form").Style(s.Gap(t.Space(1.5))).Children(func() {
		ui.Text("计划与实际参数").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		for _, p := range planned.Parameters {
			p := p
			actual, hasActual := r.Task.Actual.Parameters[p.Key]
			plannedText := p.Value
			if p.Unit != "" {
				plannedText += " " + p.Unit
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
				ui.Text(p.Label).Style(s.FontSize(t.Rem(.8)), s.TextColor(s.Palette.TextMuted), s.Width(120))
				ui.Text(plannedText).Style(s.FontSize(t.Rem(.82)), s.FontWeight(600), s.TextColor(s.Palette.Text))
				if hasActual && actual != plannedText {
					ui.Row().Style(s.Padding(2, 7), s.Radius(5), s.Background(tokens.WarningBg)).Children(func() {
						ui.Text("实际 "+actual).Style(s.FontSize(t.Rem(.7)), s.TextColor(tokens.WarningText))
					})
				}
			})
		}
	})
}
