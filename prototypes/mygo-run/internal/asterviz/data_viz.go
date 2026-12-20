package asterviz

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"asterlab-mygo-prototype/internal/theme"
)

// DataGroupSample represents independent replicate measurements for one experimental group (AV-08).
type DataGroupSample struct {
	GroupID  string
	Label    string
	Values   []float64
	Outliers []int // Optional explicit 0-based outlier indices; if empty, computed via 1.5*IQR rule.
}

// DataTableDataset holds multi-group replicate values, optional scientific
// threshold cutoffs (IC50 / LLOQ / ULOQ), optional log-scale axis, and an
// optional 90/10 heatmap matrix.
type DataTableDataset struct {
	Title            string
	Unit             string
	YLabel           string
	Groups           []DataGroupSample
	HeatmapRows      []string
	HeatmapCols      []string
	HeatmapGrid      [][]float64
	LLOQ             *float64
	ULOQ             *float64
	ThresholdCutoffs []float64
	ThresholdLabel   string
	LogY             bool
}

// GroupStats holds pure-Go summary statistics and detected outlier indices for a DataGroupSample.
type GroupStats struct {
	GroupID    string
	Label      string
	N          int
	Mean       float64
	SD         float64
	Min        float64
	Max        float64
	OutlierIdx []int
}

// DefaultDataTableDataset returns a calibrated CCK-8 OD450 dataset with an outlier and 90/10 heatmap.
func DefaultDataTableDataset() DataTableDataset {
	return DataTableDataset{
		Title:  "CCK-8 细胞活力测定（OD₄₅₀）",
		Unit:   "OD",
		YLabel: "OD450",
		Groups: []DataGroupSample{
			{
				GroupID: "ctrl",
				Label:   "Control",
				Values:  []float64{0.41, 0.43, 0.39, 0.44, 0.42, 0.40},
			},
			{
				GroupID: "low",
				Label:   "10 µM",
				Values:  []float64{0.65, 0.68, 0.67, 0.70, 0.66, 0.96}, // 0.96 is a clear outlier
			},
			{
				GroupID: "high",
				Label:   "50 µM",
				Values:  []float64{1.08, 1.14, 1.11, 1.16, 1.09, 1.13},
			},
		},
		HeatmapRows: []string{"Ctrl", "10 µM", "50 µM"},
		HeatmapCols: []string{"24h", "48h", "72h", "96h"},
		HeatmapGrid: [][]float64{
			{0.40, 0.42, 0.44, 0.43},
			{0.54, 0.68, 0.76, 0.81},
			{0.78, 1.12, 1.24, 1.31},
		},
	}
}

// ComputeGroupStats computes N, sample Mean, sample SD, Min, Max, and outlier indices.
// Explicit g.Outliers are honored if provided; otherwise the 1.5*IQR fence is applied when N >= 4.
func ComputeGroupStats(g DataGroupSample) GroupStats {
	n := len(g.Values)
	st := GroupStats{
		GroupID: g.GroupID,
		Label:   g.Label,
		N:       n,
	}
	if n == 0 {
		return st
	}

	var sum float64
	st.Min = g.Values[0]
	st.Max = g.Values[0]
	for _, v := range g.Values {
		sum += v
		if v < st.Min {
			st.Min = v
		}
		if v > st.Max {
			st.Max = v
		}
	}
	st.Mean = sum / float64(n)

	if n > 1 {
		var sq float64
		for _, v := range g.Values {
			d := v - st.Mean
			sq += d * d
		}
		st.SD = math.Sqrt(sq / float64(n-1))
	}

	if len(g.Outliers) > 0 {
		seen := make(map[int]bool, len(g.Outliers))
		for _, idx := range g.Outliers {
			if idx >= 0 && idx < n && !seen[idx] {
				seen[idx] = true
				st.OutlierIdx = append(st.OutlierIdx, idx)
			}
		}
		sort.Ints(st.OutlierIdx)
		return st
	}

	if n >= 4 {
		sorted := make([]float64, n)
		copy(sorted, g.Values)
		sort.Float64s(sorted)
		q1 := quantileSorted(sorted, 0.25)
		q3 := quantileSorted(sorted, 0.75)
		iqr := q3 - q1
		if iqr > 0 {
			loFence := q1 - 1.5*iqr
			hiFence := q3 + 1.5*iqr
			for i, v := range g.Values {
				if v < loFence || v > hiFence {
					st.OutlierIdx = append(st.OutlierIdx, i)
				}
			}
		}
	}
	return st
}

func quantileSorted(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func isOutlierIndex(st GroupStats, idx int) bool {
	for _, oi := range st.OutlierIdx {
		if oi == idx {
			return true
		}
	}
	return false
}

// ValidateDataTableDataset checks that ds has at least one group with finite measurements.
func ValidateDataTableDataset(ds DataTableDataset) error {
	if len(ds.Groups) == 0 {
		return errors.New("数据集至少需要包含一个实验分组")
	}
	for _, g := range ds.Groups {
		if len(g.Values) == 0 {
			return fmt.Errorf("分组 %q 缺少独立样本读数", g.Label)
		}
		for _, v := range g.Values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("分组 %q 包含无效数值", g.Label)
			}
		}
	}
	return nil
}

// DataVizProvider projects Data Table datasets into AsterViz SceneSpecs (AV-08).
type DataVizProvider struct{}

// SupportedModes returns all 4 Data Table projection modes.
func (DataVizProvider) SupportedModes() []ProjectionMode {
	return []ProjectionMode{ModeInline, ModeTable, ModeTransfer, ModeOperate}
}

// BuildScene builds a pure-Go SceneSpec for a DataTableDataset payload.
func (DataVizProvider) BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error) {
	ds := DefaultDataTableDataset()
	switch v := obj.Payload.(type) {
	case DataTableDataset:
		ds = v
	case *DataTableDataset:
		if v != nil {
			ds = *v
		}
	}

	if err := ValidateDataTableDataset(ds); err != nil {
		return SceneSpec{}, err
	}

	precision := ctx.Precision
	if precision == "" {
		precision = PrecisionProportional
	}
	grammar := DefaultEditorialGrammar(ctx.ReduceMotion)

	title := obj.Title
	if title == "" {
		title = ds.Title
	}
	if title == "" {
		title = "实验数据分布与均值标准差"
	}

	parts := make([]string, 0, len(ds.Groups))
	totalOutliers := 0
	statsList := make([]GroupStats, len(ds.Groups))
	for i, g := range ds.Groups {
		st := ComputeGroupStats(g)
		statsList[i] = st
		totalOutliers += len(st.OutlierIdx)
		parts = append(parts, fmt.Sprintf("%s %.2f±%.2f (n=%d)", st.Label, st.Mean, st.SD, st.N))
	}

	summary := strings.Join(parts, " · ")
	if totalOutliers > 0 {
		summary += fmt.Sprintf(" · 异常值 %d", totalOutliers)
	}

	spec := SceneSpec{
		ID:          obj.ID,
		Title:       title,
		Subtitle:    fmt.Sprintf("%d 组独立样本 · Mean ± SD", len(ds.Groups)),
		Precision:   precision,
		Grammar:     grammar,
		SummaryNote: summary,
	}

	if ctx.Mode == ModeInline || ctx.Mode == ModeTable {
		spec.Nodes = []SceneNode{
			{
				ID:         "data_readout",
				Kind:       NodeReadout,
				Role:       RolePrimary,
				Label:      title,
				ValueLabel: summary,
				Precision:  precision,
			},
		}
		return spec, nil
	}

	spec.Nodes = []SceneNode{
		{
			ID:        "scatter_mean_sd",
			Kind:      NodeChart,
			Role:      RolePrimary,
			Label:     "独立样本散点与 Mean ± SD",
			Sublabel:  ds.YLabel,
			Precision: precision,
		},
	}
	if len(ds.HeatmapGrid) > 0 && len(ds.HeatmapRows) > 0 && len(ds.HeatmapCols) > 0 {
		spec.Nodes = append(spec.Nodes, SceneNode{
			ID:        "heatmap_90_10",
			Kind:      NodeChart,
			Role:      RoleSecondary,
			Label:     "90/10 矩阵热图预览",
			Sublabel:  fmt.Sprintf("%d×%d", len(ds.HeatmapRows), len(ds.HeatmapCols)),
			Precision: precision,
		})
	}

	for _, st := range statsList {
		if len(st.OutlierIdx) > 0 {
			spec.Annotations = append(spec.Annotations, Annotation{
				ID:         "outlier_" + st.GroupID,
				TargetNode: "scatter_mean_sd",
				Anchor:     AnchorSurface,
				Text:       fmt.Sprintf("%s 异常点 n=%d", st.Label, len(st.OutlierIdx)),
				Priority:   2,
				Color:      EditorialWarmAmber,
			})
		}
	}

	return spec, nil
}

// DataVizViewOpts configures the MyGo 1.0 native Data Table visualization widget (AV-08).
type DataVizViewOpts struct {
	InitialMode  ProjectionMode
	Dataset      DataTableDataset
	ReduceMotion bool
}

// RenderDataViz renders the AV-08 Data Table visualization using MyGo 1.0 native ui/chart
// and AsterUI components.ChartTheme (zero hand-rolled chart axes).
func RenderDataViz(c *ui.Context, tok theme.Tokens, opts DataVizViewOpts) {
	if opts.InitialMode == "" {
		opts.InitialMode = ModeOperate
	}
	ds := opts.Dataset
	if len(ds.Groups) == 0 {
		ds = DefaultDataTableDataset()
	}

	modeSig := ui.NewSignal(opts.InitialMode)
	showOutliersSig := ui.NewSignal(true)

	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}
	steelMist := toStyleColor(EditorialSteelMist)

	activeBtnStyle := s.Of(
		s.Background(steelMid.Alpha(0.14)),
		s.BorderWidth(1),
		s.BorderColor(steelMid.Alpha(0.45)),
	)
	idleBtnStyle := s.Of(
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	)

	provider := DataVizProvider{}
	ct := components.ChartThemeFor(tok.Tokens)

	host := ui.Column().Style(s.Width(s.Fill))
	isMobile := containerNarrow(c, host)
	host.Children(func() {
		ui.DynamicOn(isMobile, func(mobile bool) {
			pad := float32(tok.Spacing24)
			gap := float32(tok.Spacing16)
			if mobile {
				pad = float32(tok.Spacing12)
				gap = float32(tok.Spacing12)
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(pad),
				s.Background(tok.Surface),
				s.Radius(float32(tok.PanelRadius)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(gap),
			).Children(func() {
				// Header: Title + 4-mode Projection Switcher
				headerTitle := func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("AsterViz · 独立样本散点与 90/10 热图（AV-08）").
							Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						ui.Text(ds.Title).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				}
				headerModes := func() {
					ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
						modes := []struct {
							m   ProjectionMode
							lbl string
						}{
							{ModeInline, "Inline"},
							{ModeTable, "Table"},
							{ModeTransfer, "Chart"},
							{ModeOperate, "Operate"},
						}
						for _, item := range modes {
							item := item
							btn := ui.ButtonBase().Key("av-dv-mode-"+string(item.m)).
								Style(
									s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									s.Radius(float32(tok.ControlRadius)),
									s.Dynamic(func() s.Attr {
										if modeSig.Get() == item.m {
											return activeBtnStyle
										}
										return idleBtnStyle
									}),
								).Label(item.lbl)
							btn.Children(func() {
								ui.Text(item.lbl).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Bold),
									s.TextColor(func() s.Color {
										if modeSig.Get() == item.m {
											return steelDeep
										}
										return tok.TextMuted
									}),
								)
							})
							btn.OnClick(func() {
								modeSig.Set(item.m)
							})
						}
					})
				}

				if mobile {
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				}

				ui.Dynamic(func() {
					mode := modeSig.Get()
					showOutliers := showOutliersSig.Get()

					pCtx := ProjectionContext{
						Mode:         mode,
						Precision:    PrecisionProportional,
						Dark:         tok.Dark,
						Mobile:       mobile,
						ReduceMotion: opts.ReduceMotion || theme.ReducedMotionEnabled(),
					}
					spec, err := provider.BuildScene(pCtx, ScientificObject{
						Kind:    "data_table",
						ID:      "cck8-od450",
						Title:   ds.Title,
						Payload: ds,
					})
					if err != nil {
						ui.Text(err.Error()).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Danger))
						return
					}

					stats := make([]GroupStats, len(ds.Groups))
					for i, g := range ds.Groups {
						stats[i] = ComputeGroupStats(g)
					}

					switch mode {
					case ModeInline:
						renderInlineProjection(tok, spec, steelMist, steelDeep)
					case ModeTable:
						renderDataStatsTable(tok, ds, stats, steelDeep)
					case ModeTransfer, ModeOperate:
						renderDataChartsBody(tok, ct, mobile, mode, ds, stats, showOutliers, showOutliersSig, activeBtnStyle, idleBtnStyle, steelDeep)
					}
				})
			})
		})
	})
}

func renderDataStatsTable(tok theme.Tokens, ds DataTableDataset, stats []GroupStats, steelDeep s.Color) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		for i, st := range stats {
			if i > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			}
			outNote := "无异常"
			outCol := tok.TextMuted
			if len(st.OutlierIdx) > 0 {
				outNote = fmt.Sprintf("异常 %d 例", len(st.OutlierIdx))
				outCol = tok.Warning
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(st.Label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text(fmt.Sprintf("n=%d", st.N)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
				ui.Text(fmt.Sprintf("%.2f ± %.2f %s", st.Mean, st.SD, ds.Unit)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(steelDeep), s.FontFeatures("tnum"))
				ui.Text(outNote).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(outCol), s.FontFeatures("tnum"))
			})
		}
	})
}

func renderDataChartsBody(
	tok theme.Tokens,
	ct components.ChartTheme,
	mobile bool,
	mode ProjectionMode,
	ds DataTableDataset,
	stats []GroupStats,
	showOutliers bool,
	showOutliersSig *ui.Signal[bool],
	activeBtnStyle, idleBtnStyle s.Attr,
	steelDeep s.Color,
) {
	// Control bar in Operate mode: outlier highlight toggle + concise legend
	if mode == ModeOperate {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			toggleBtn := ui.ButtonBase().Key("av-dv-toggle-outliers").Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Dynamic(func() s.Attr {
					if showOutliersSig.Get() {
						return activeBtnStyle
					}
					return idleBtnStyle
				}),
			).Label("异常值标注")
			toggleBtn.Children(func() {
				ui.Text("异常值标注 (1.5×IQR)").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			})
			toggleBtn.OnClick(func() {
				showOutliersSig.Set(!showOutliersSig.Peek())
			})

			ui.Text("● 独立样本  |  — Mean ± SD  |  ◆ 异常点").
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		})
	}

	plotH := float32(tok.Spacing48)*4 + float32(tok.Spacing16)
	if mobile {
		plotH = float32(tok.Spacing48)*3 + float32(tok.Spacing32)
	}

	scatterPanel := func() {
		widthAttr := s.Grow(3)
		if mobile {
			widthAttr = s.Width(s.Fill)
		}
		ui.Column().Style(
			widthAttr,
			s.MinWidth(0),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(ct.PlotBackground),
			s.BorderWidth(1),
			s.BorderColor(ct.Border),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(fmt.Sprintf("独立样本散点与 Mean ± SD（%s）", ds.YLabel)).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(ct.TitleText))
			renderScatterMeanSDPlot(tok, ct, ds, stats, showOutliers, plotH)
		})
	}

	hasHeatmap := len(ds.HeatmapGrid) > 0 && len(ds.HeatmapRows) > 0 && len(ds.HeatmapCols) > 0
	heatmapPanel := func() {
		widthAttr := s.Grow(2)
		if mobile {
			widthAttr = s.Width(s.Fill)
		}
		ui.Column().Style(
			widthAttr,
			s.MinWidth(0),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(ct.PlotBackground),
			s.BorderWidth(1),
			s.BorderColor(ct.Border),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("90/10 矩阵热图预览").
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(ct.TitleText))
			renderHeatmapPreviewPlot(tok, ct, ds, plotH)
		})
	}

	if !hasHeatmap {
		scatterPanel()
		return
	}

	if mobile {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			scatterPanel()
			heatmapPanel()
		})
	} else {
		ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			scatterPanel()
			heatmapPanel()
		})
	}
}

func buildDatasetThreshold(ds DataTableDataset) (chart.Threshold, bool) {
	var raw []float64
	if len(ds.ThresholdCutoffs) > 0 {
		raw = append(raw, ds.ThresholdCutoffs...)
	} else {
		if ds.LLOQ != nil {
			raw = append(raw, *ds.LLOQ)
		}
		if ds.ULOQ != nil {
			raw = append(raw, *ds.ULOQ)
		}
	}
	valid := make([]float64, 0, len(raw))
	for _, v := range raw {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			valid = append(valid, v)
		}
	}
	if len(valid) == 0 {
		return chart.Threshold{}, false
	}
	sort.Float64s(valid)
	dedup := valid[:0]
	for _, v := range valid {
		if len(dedup) == 0 || v > dedup[len(dedup)-1] {
			dedup = append(dedup, v)
		}
	}
	return chart.NewThreshold(dedup...), true
}

func renderScatterMeanSDPlot(
	tok theme.Tokens,
	ct components.ChartTheme,
	ds DataTableDataset,
	stats []GroupStats,
	showOutliers bool,
	plotH float32,
) {
	labels := make([]string, len(ds.Groups))
	allVals := make([]float64, 0, len(ds.Groups)*6)
	minPos := math.Inf(1)
	for i, g := range ds.Groups {
		labels[i] = g.Label
		for _, v := range g.Values {
			allVals = append(allVals, v)
			if v > 0 && v < minPos {
				minPos = v
			}
		}
		allVals = append(allVals, stats[i].Mean-stats[i].SD, stats[i].Mean+stats[i].SD)
	}
	thresh, hasThresh := buildDatasetThreshold(ds)
	if hasThresh {
		for _, c := range thresh.Cutoffs {
			allVals = append(allVals, c)
			if c > 0 && c < minPos {
				minPos = c
			}
		}
	}
	lo, hi := chart.Extent(allVals...)
	useLog := ds.LogY && !math.IsInf(minPos, 1) && hi > minPos
	if useLog {
		lo = minPos * 0.8
		hi = hi * 1.2
	} else {
		if lo > 0 {
			lo = 0
		}
		hi = hi * 1.12
		if hi <= lo {
			hi = lo + 1
		}
	}

	xBand := chart.NewBand(labels...).Padding(0.32, 0.20)
	var yTicks []chart.Tick
	var yAt func(float64) float32
	var ySpan func(float64, float64) chart.Span
	if useLog {
		yLog := chart.NewLog(lo, hi).Nice()
		yTicks = yLog.Ticks(4)
		yAt = yLog.At
		ySpan = func(a, b float64) chart.Span {
			return yLog.Span(math.Max(yLog.Lo, a), math.Min(yLog.Hi, b))
		}
	} else {
		yLin := chart.NewLinear(lo, hi).Nice(4)
		yTicks = yLin.Ticks(4)
		yAt = yLin.At
		ySpan = func(a, b float64) chart.Span {
			return yLin.Span(math.Max(lo, a), math.Min(hi, b))
		}
	}

	if hasThresh {
		lbl := strings.TrimSpace(ds.ThresholdLabel)
		if lbl == "" {
			if ds.LLOQ != nil && ds.ULOQ != nil {
				lbl = fmt.Sprintf("定量阈值 LLOQ %.2f · ULOQ %.2f %s", *ds.LLOQ, *ds.ULOQ, ds.Unit)
			} else if ds.LLOQ != nil {
				lbl = fmt.Sprintf("下限阈值 LLOQ %.2f %s", *ds.LLOQ, ds.Unit)
			} else if ds.ULOQ != nil {
				lbl = fmt.Sprintf("上限阈值 ULOQ %.2f %s", *ds.ULOQ, ds.Unit)
			} else {
				lbl = fmt.Sprintf("科学阈值分区（%d 级）", thresh.Len())
			}
		}
		ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Warning))
	}

	chart.Plot(chart.Axes{
		Left:   yTicks,
		Bottom: xBand.Ticks(),
		Gap:    float32(tok.Spacing8),
	}, func(area ui.Element) {
		area.Label("scatter-mean-sd-plot")

		// Subtle horizontal grid lines aligned to yScale ticks
		for _, tick := range yTicks {
			chart.RuleY(tick.At, 1).Style(s.Background(ct.Grid))
		}

		// Scientific threshold reference lines (IC50 / LLOQ / ULOQ) via chart.NewThreshold
		if hasThresh {
			for ci, cutoff := range thresh.Cutoffs {
				cy := yAt(cutoff)
				if !math.IsNaN(float64(cy)) && cy >= 0 && cy <= 1 {
					ruleCol := tok.Warning.Alpha(0.75)
					if ci == len(thresh.Cutoffs)-1 && ds.ULOQ != nil && cutoff == *ds.ULOQ {
						ruleCol = tok.Danger.Alpha(0.75)
					}
					chart.RuleY(cy, 1.5).Style(s.Background(ruleCol))
				}
			}
		}

		for gi, g := range ds.Groups {
			st := stats[gi]
			seriesCol := ct.SeriesColor(gi)
			cx := xBand.At(gi)

			// Mean ± SD whisker (vertical SD span + horizontal Mean bar)
			sdSpan := ySpan(st.Mean-st.SD, st.Mean+st.SD)
			whiskerW := float32(0.012)
			chart.Rect(chart.Span{Lo: cx - whiskerW*0.5, Hi: cx + whiskerW*0.5}, sdSpan).
				Style(s.Background(ct.Axis))

			capHalf := float32(0.032)
			meanY := yAt(st.Mean)
			chart.Rect(chart.Span{Lo: cx - capHalf, Hi: cx + capHalf}, chart.Span{Lo: meanY - 0.008, Hi: meanY + 0.008}).
				Style(s.Background(ct.TitleText))
			chart.Rect(chart.Span{Lo: cx - capHalf*0.6, Hi: cx + capHalf*0.6}, chart.Span{Lo: sdSpan.Hi - 0.005, Hi: sdSpan.Hi + 0.005}).
				Style(s.Background(ct.Axis))
			chart.Rect(chart.Span{Lo: cx - capHalf*0.6, Hi: cx + capHalf*0.6}, chart.Span{Lo: sdSpan.Lo - 0.005, Hi: sdSpan.Lo + 0.005}).
				Style(s.Background(ct.Axis))

			// Independent sample scatter points with deterministic jitter
			nPts := len(g.Values)
			for pi, v := range g.Values {
				jitter := float32(0)
				if nPts > 1 {
					norm := float32(pi)/float32(nPts-1) - 0.5
					jitter = norm * xBand.Width() * 0.42
				}
				px := cx + jitter
				py := yAt(v)
				if math.IsNaN(float64(py)) {
					continue
				}
				ptFill := seriesCol
				if hasThresh {
					if bucket, ok := thresh.Index(v); ok {
						if ds.LLOQ != nil && bucket == 0 {
							ptFill = tok.Warning
						} else if ds.ULOQ != nil && bucket == thresh.Len()-1 {
							ptFill = tok.Danger
						}
					}
				}
				isOut := showOutliers && isOutlierIndex(st, pi)
				if isOut {
					chart.Point(px, py, float32(tok.Spacing12), float32(tok.Spacing12)).
						Style(
							s.Radius(float32(tok.PillRadius)),
							s.Background(ct.PlotBackground),
							s.BorderWidth(2),
							s.BorderColor(tok.Danger),
						)
				} else {
					chart.Point(px, py, float32(tok.Spacing8), float32(tok.Spacing8)).
						Style(
							s.Radius(float32(tok.PillRadius)),
							s.Background(ptFill),
							s.BorderWidth(1),
							s.BorderColor(ct.PlotBackground),
						)
				}
			}
		}
	}).Style(s.Height(plotH), s.Width(s.Fill))
}

func renderHeatmapPreviewPlot(
	tok theme.Tokens,
	ct components.ChartTheme,
	ds DataTableDataset,
	plotH float32,
) {
	// Reverse row order so row 0 sits at top of the chart (y=1 is top in chart.Plot)
	revRows := make([]string, len(ds.HeatmapRows))
	for i, r := range ds.HeatmapRows {
		revRows[len(ds.HeatmapRows)-1-i] = r
	}

	xHeat := chart.NewBand(ds.HeatmapCols...).Padding(0.08, 0.04)
	yHeat := chart.NewBand(revRows...).Padding(0.08, 0.04)

	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, row := range ds.HeatmapGrid {
		for _, v := range row {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if math.IsInf(minV, 1) || maxV <= minV {
		minV, maxV = 0, 1
	}

	steelBase := toStyleColor(EditorialSteelBlue)
	if tok.Dark {
		steelBase = toStyleColor(EditorialSteelLight)
	}

	chart.Plot(chart.Axes{
		Left:   yHeat.Ticks(),
		Bottom: xHeat.Ticks(),
		Gap:    float32(tok.Spacing8),
	}, func(area ui.Element) {
		area.Label("heatmap-90-10-preview")
		for rIdx, row := range ds.HeatmapGrid {
			if rIdx >= len(ds.HeatmapRows) {
				break
			}
			plotRow := len(ds.HeatmapRows) - 1 - rIdx
			for cIdx, v := range row {
				if cIdx >= len(ds.HeatmapCols) {
					break
				}
				frac := float32((v - minV) / (maxV - minV))
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				cellCol := theme.MixColor(ct.PlotBackground, steelBase, 0.15+0.78*frac)
				txtCol := ct.TitleText
				if frac > 0.55 && !tok.Dark {
					txtCol = tok.AccentText
				} else if frac > 0.55 && tok.Dark {
					txtCol = ct.PlotBackground
				}
				cell := chart.Rect(xHeat.Band(cIdx), yHeat.Band(plotRow)).Style(
					s.Background(cellCol),
					s.Radius(float32(tok.ControlRadius)),
					s.BorderWidth(1),
					s.BorderColor(ct.Border),
					s.Justify(s.Center),
					s.Align(s.Center),
				)
				cell.Children(func() {
					ui.Text(fmt.Sprintf("%.2f", v)).
						Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(txtCol), s.FontFeatures("tnum"))
				})
			}
		}
	}).Style(s.Height(plotH), s.Width(s.Fill))
}
