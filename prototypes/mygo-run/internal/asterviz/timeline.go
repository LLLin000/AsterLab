package asterviz

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"asterlab-mygo-prototype/internal/theme"
)

// TimelineStepStatus classifies the execution state of a scheduled protocol step (AV-09).
type TimelineStepStatus string

const (
	StepCompleted TimelineStepStatus = "completed"
	StepActive    TimelineStepStatus = "active"
	StepDelayed   TimelineStepStatus = "delayed"
	StepPending   TimelineStepStatus = "pending"
)

// TimelineStep represents a single scheduled step with immutable Planned timestamps
// and optional Actual timestamps.
type TimelineStep struct {
	ID           string
	Title        string
	PlannedStart time.Time
	PlannedEnd   time.Time
	ActualStart  *time.Time
	ActualEnd    *time.Time
	DependsOn    []string
	Status       TimelineStepStatus
}

// TimelinePlan holds a serial/dependency-linked experimental schedule and active deviation.
type TimelinePlan struct {
	Title            string
	ReferenceNow     time.Time
	ActiveDeviationH float64 // e.g., +2.0 hours applied to DeviationStepID (or first active/delayed step)
	DeviationStepID  string
	Steps            []TimelineStep
}

// ResolvedTimelineStep pairs the immutable original Step with its computed Forecast window.
type ResolvedTimelineStep struct {
	Step          TimelineStep // PlannedStart and PlannedEnd are never mutated
	ForecastStart time.Time
	ForecastEnd   time.Time
	DeltaHours    float64
	IsShifted     bool
}

// DefaultTimelinePlan returns a calibrated 4-step cell assay schedule with a +2 h active deviation.
func DefaultTimelinePlan() TimelinePlan {
	base := time.Date(2026, 12, 8, 8, 0, 0, 0, time.Local)
	t0 := base
	t1 := base.Add(1 * time.Hour) // 09:00
	t2 := base.Add(3 * time.Hour) // 11:00
	t3 := base.Add(5 * time.Hour) // 13:00
	t4 := base.Add(6 * time.Hour) // 14:00
	actSeedStart := t0
	actSeedEnd := t1
	actIncStart := t1
	now := base.Add(2*time.Hour + 30*time.Minute) // 10:30

	return TimelinePlan{
		Title:            "CCK-8 细胞增殖实验排程",
		ReferenceNow:     now,
		ActiveDeviationH: 2.0,
		DeviationStepID:  "step_incubate",
		Steps: []TimelineStep{
			{
				ID:           "step_seed",
				Title:        "细胞接种与贴壁",
				PlannedStart: t0,
				PlannedEnd:   t1,
				ActualStart:  &actSeedStart,
				ActualEnd:    &actSeedEnd,
				Status:       StepCompleted,
			},
			{
				ID:           "step_incubate",
				Title:        "药物共孵育 (37°C)",
				PlannedStart: t1,
				PlannedEnd:   t2,
				ActualStart:  &actIncStart,
				DependsOn:    []string{"step_seed"},
				Status:       StepActive,
			},
			{
				ID:           "step_stain",
				Title:        "CCK-8 显色反应",
				PlannedStart: t2,
				PlannedEnd:   t3,
				DependsOn:    []string{"step_incubate"},
				Status:       StepPending,
			},
			{
				ID:           "step_read",
				Title:        "酶标仪 OD450 读板",
				PlannedStart: t3,
				PlannedEnd:   t4,
				DependsOn:    []string{"step_stain"},
				Status:       StepPending,
			},
		},
	}
}

// ValidateTimelinePlan checks schedule integrity and bounded deviation range.
func ValidateTimelinePlan(plan TimelinePlan) error {
	if len(plan.Steps) == 0 {
		return errors.New("时间轴至少需要包含一个实验步骤")
	}
	if math.IsNaN(plan.ActiveDeviationH) || math.IsInf(plan.ActiveDeviationH, 0) || plan.ActiveDeviationH < -4 || plan.ActiveDeviationH > 24 {
		return errors.New("顺延偏差须在 -4 至 +24 小时范围内")
	}
	for _, st := range plan.Steps {
		if st.ID == "" {
			return errors.New("步骤缺少唯一标识 ID")
		}
		if st.PlannedEnd.Before(st.PlannedStart) {
			return fmt.Errorf("步骤 %q 的计划结束时间早于开始时间", st.Title)
		}
	}
	return nil
}

// ComputeSerialCascade computes coaxial Forecast windows from plan without mutating
// any step's PlannedStart or PlannedEnd. A deviation (e.g. +2 h) on an active/delayed step
// shifts its own ForecastEnd (and ForecastStart if not yet started) and serially cascades
// to all downstream dependent steps.
func ComputeSerialCascade(plan TimelinePlan) ([]ResolvedTimelineStep, error) {
	if err := ValidateTimelinePlan(plan); err != nil {
		return nil, err
	}

	devStepID := plan.DeviationStepID
	if devStepID == "" {
		for _, st := range plan.Steps {
			if st.Status == StepActive || st.Status == StepDelayed {
				devStepID = st.ID
				break
			}
		}
	}

	byID := make(map[string]ResolvedTimelineStep, len(plan.Steps))
	out := make([]ResolvedTimelineStep, 0, len(plan.Steps))
	devDur := time.Duration(math.Round(plan.ActiveDeviationH * float64(time.Hour)))

	for i, st := range plan.Steps {
		// Copy step value; PlannedStart/PlannedEnd remain strictly untouched.
		dur := st.PlannedEnd.Sub(st.PlannedStart)
		fStart := st.PlannedStart
		if st.ActualStart != nil {
			fStart = *st.ActualStart
		}

		// Serial dependency push from upstream steps (explicit DependsOn, or prior step if serial).
		for _, depID := range st.DependsOn {
			if up, ok := byID[depID]; ok {
				plannedGap := st.PlannedStart.Sub(up.Step.PlannedEnd)
				if plannedGap < 0 {
					plannedGap = 0
				}
				minStart := up.ForecastEnd.Add(plannedGap)
				if st.ActualStart == nil && minStart.After(fStart) {
					fStart = minStart
				}
			}
		}
		if len(st.DependsOn) == 0 && i > 0 && st.ActualStart == nil {
			prev := out[i-1]
			if prev.IsShifted && prev.ForecastEnd.After(fStart) {
				plannedGap := st.PlannedStart.Sub(prev.Step.PlannedEnd)
				if plannedGap < 0 {
					plannedGap = 0
				}
				minStart := prev.ForecastEnd.Add(plannedGap)
				if minStart.After(fStart) {
					fStart = minStart
				}
			}
		}

		fEnd := fStart.Add(dur)
		if st.ActualEnd != nil {
			fEnd = *st.ActualEnd
		} else if st.ID == devStepID && devDur != 0 {
			if st.ActualStart == nil && devDur > 0 {
				fStart = fStart.Add(devDur)
				fEnd = fStart.Add(dur)
			} else {
				fEnd = fEnd.Add(devDur)
				if fEnd.Before(fStart) {
					fEnd = fStart
				}
			}
		}

		deltaH := fEnd.Sub(st.PlannedEnd).Hours()
		shifted := math.Abs(fStart.Sub(st.PlannedStart).Seconds()) > 1 || math.Abs(fEnd.Sub(st.PlannedEnd).Seconds()) > 1

		res := ResolvedTimelineStep{
			Step:          st,
			ForecastStart: fStart,
			ForecastEnd:   fEnd,
			DeltaHours:    deltaH,
			IsShifted:     shifted,
		}
		byID[st.ID] = res
		out = append(out, res)
	}

	return out, nil
}

// TimelineProvider projects TimelinePlan objects into AsterViz SceneSpecs (AV-09).
type TimelineProvider struct{}

// SupportedModes returns all 4 Timer projection modes.
func (TimelineProvider) SupportedModes() []ProjectionMode {
	return []ProjectionMode{ModeInline, ModeTable, ModeTransfer, ModeOperate}
}

// BuildScene builds a pure-Go SceneSpec for a TimelinePlan payload.
func (TimelineProvider) BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error) {
	plan := DefaultTimelinePlan()
	switch v := obj.Payload.(type) {
	case TimelinePlan:
		plan = v
	case *TimelinePlan:
		if v != nil {
			plan = *v
		}
	}

	resolved, err := ComputeSerialCascade(plan)
	if err != nil {
		return SceneSpec{}, err
	}

	precision := ctx.Precision
	if precision == "" {
		precision = PrecisionProportional
	}
	grammar := DefaultEditorialGrammar(ctx.ReduceMotion)

	title := obj.Title
	if title == "" {
		title = plan.Title
	}
	if title == "" {
		title = "实验同轴时间轴（Planned / Actual / Forecast）"
	}

	last := resolved[len(resolved)-1]
	summary := fmt.Sprintf("计划 %s 结束 · 预测 %s (顺延 %+.1f h)",
		last.Step.PlannedEnd.Format("15:04"),
		last.ForecastEnd.Format("15:04"),
		last.DeltaHours,
	)

	spec := SceneSpec{
		ID:          obj.ID,
		Title:       title,
		Subtitle:    fmt.Sprintf("%d 步串行排程 · 偏差 %+.1f h", len(resolved), plan.ActiveDeviationH),
		Precision:   precision,
		Grammar:     grammar,
		SummaryNote: summary,
	}

	if ctx.Mode == ModeInline || ctx.Mode == ModeTable {
		spec.Nodes = []SceneNode{
			{
				ID:         "timeline_readout",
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
			ID:        "coaxial_timeline",
			Kind:      NodeChart,
			Role:      RolePrimary,
			Label:     "Planned / Actual / Forecast 同轴时间轴",
			Sublabel:  summary,
			Precision: precision,
			Draggable: true,
			DragParam: "deviation_h",
		},
	}

	if math.Abs(plan.ActiveDeviationH) > 0.05 {
		spec.Annotations = []Annotation{
			{
				ID:         "cascade_shift",
				TargetNode: "coaxial_timeline",
				Anchor:     AnchorSurface,
				Text:       fmt.Sprintf("串行顺延 %+.1f h", plan.ActiveDeviationH),
				Priority:   3,
				Color:      EditorialWarmAmber,
			},
		}
	}

	return spec, nil
}

// TimelineViewOpts configures the MyGo 1.0 native coaxial Timeline widget (AV-09).
type TimelineViewOpts struct {
	InitialMode  ProjectionMode
	InitialPlan  TimelinePlan
	ReduceMotion bool
	OnCommit     func(TimelinePlan) error
}

// RenderTimeline renders the AV-09 coaxial Planned / Actual / Forecast timeline using
// MyGo 1.0 native ui/chart (chart.Time + chart.Band + chart.Plot) and components.ChartTheme.
func RenderTimeline(c *ui.Context, tok theme.Tokens, opts TimelineViewOpts) {
	if opts.InitialMode == "" {
		opts.InitialMode = ModeOperate
	}
	plan := opts.InitialPlan
	if len(plan.Steps) == 0 {
		plan = DefaultTimelinePlan()
	}

	tx := NewTransaction(plan)
	modeSig := ui.NewSignal(opts.InitialMode)
	tickSig := ui.NewSignal(0)
	bump := func() {
		tickSig.Set(tickSig.Peek() + 1)
	}

	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}
	steelMist := toStyleColor(EditorialSteelMist)
	amberCol := toStyleColor(EditorialWarmAmber)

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

	provider := TimelineProvider{}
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
				headerTitle := func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("AsterViz · 同轴时间轴与串行顺延（AV-09）").
							Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						ui.Text(func() string {
							_ = tickSig.Get()
							return tx.StatusText()
						}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(func() s.Color {
							_ = tickSig.Get()
							switch tx.State {
							case TxCommitted:
								return tok.Success
							case TxError:
								return tok.Danger
							case TxPreview:
								return steelMid
							default:
								return tok.TextMuted
							}
						}))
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
							{ModeTransfer, "Timeline"},
							{ModeOperate, "Operate"},
						}
						for _, item := range modes {
							item := item
							btn := ui.ButtonBase().Key("av-tl-mode-"+string(item.m)).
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
					_ = tickSig.Get()

					pCtx := ProjectionContext{
						Mode:         mode,
						Precision:    PrecisionProportional,
						Dark:         tok.Dark,
						Mobile:       mobile,
						ReduceMotion: opts.ReduceMotion || theme.ReducedMotionEnabled(),
					}
					spec, err := provider.BuildScene(pCtx, ScientificObject{
						Kind:    "timer",
						ID:      "cck8-schedule",
						Title:   tx.Draft.Title,
						Payload: tx.Draft,
					})
					if err != nil {
						spec, _ = provider.BuildScene(pCtx, ScientificObject{
							Kind:    "timer",
							ID:      "cck8-schedule",
							Title:   tx.Saved.Title,
							Payload: tx.Saved,
						})
					}

					resolved, err := ComputeSerialCascade(tx.Draft)
					if err != nil {
						resolved, _ = ComputeSerialCascade(tx.Saved)
					}

					switch mode {
					case ModeInline:
						renderInlineProjection(tok, spec, steelMist, steelDeep)
					case ModeTable:
						renderTimelineTable(tok, resolved, steelDeep, amberCol)
					case ModeTransfer, ModeOperate:
						renderCoaxialTimelineBody(
							tok, ct, mobile, mode, tx, resolved,
							activeBtnStyle, idleBtnStyle, steelMid, steelDeep, amberCol,
							opts.OnCommit, bump,
						)
					}
				})
			})
		})
	})
}

func renderTimelineTable(tok theme.Tokens, resolved []ResolvedTimelineStep, steelDeep, amberCol s.Color) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		for i, r := range resolved {
			if i > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			}
			actualStr := "—"
			if r.Step.ActualStart != nil {
				if r.Step.ActualEnd != nil {
					actualStr = fmt.Sprintf("%s–%s", r.Step.ActualStart.Format("15:04"), r.Step.ActualEnd.Format("15:04"))
				} else {
					actualStr = fmt.Sprintf("%s–进行中", r.Step.ActualStart.Format("15:04"))
				}
			}
			deltaStr := "准时"
			deltaCol := tok.TextMuted
			if r.IsShifted {
				deltaStr = fmt.Sprintf("%+.1f h", r.DeltaHours)
				deltaCol = amberCol
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Gap(float32(tok.Spacing8))).Children(func() {
				stepGlyph := geo.StatusPlanned
				stepLabel := "待执行"
				switch r.Step.Status {
				case StepCompleted:
					stepGlyph = geo.StatusDone
					stepLabel = "已完成"
				case StepActive:
					stepGlyph = geo.StatusActive
					stepLabel = "进行中"
				case StepDelayed:
					stepGlyph = geo.StatusOverdue
					stepLabel = "已顺延"
				}
				if r.IsShifted && stepGlyph == geo.StatusPlanned {
					stepGlyph = geo.StatusOverdue
					stepLabel = "受上游顺延影响"
				}
				geo.StatusGlyph(tok.Tokens, stepGlyph, geo.WithStatusSize(13), geo.WithStatusLabel(stepLabel))
				ui.Text(r.Step.Title).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Text("计划 "+r.Step.PlannedStart.Format("15:04")+"–"+r.Step.PlannedEnd.Format("15:04")).
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
				ui.Text("实测 "+actualStr).
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(steelDeep), s.FontFeatures("tnum"))
				ui.Text("预测 "+r.ForecastStart.Format("15:04")+"–"+r.ForecastEnd.Format("15:04")).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
				ui.Text(deltaStr).
					Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(deltaCol), s.FontFeatures("tnum"))
			})
		}
	})
}

func renderCoaxialTimelineBody(
	tok theme.Tokens,
	ct components.ChartTheme,
	mobile bool,
	mode ProjectionMode,
	tx *Transaction[TimelinePlan],
	resolved []ResolvedTimelineStep,
	activeBtnStyle, idleBtnStyle s.Attr,
	steelMid, steelDeep, amberCol s.Color,
	onCommit func(TimelinePlan) error,
	bump func(),
) {
	if len(resolved) == 0 {
		return
	}

	// Legend row
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
		legendItem := func(lbl string, col s.Color) {
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(col))
				ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}
		legendItem("Planned (计划基准)", ct.Border)
		legendItem("Actual (实际执行)", steelMid)
		legendItem("Forecast (串行预测)", amberCol)
	})

	// Compute time domain across Planned, Actual, Forecast
	minT := resolved[0].Step.PlannedStart
	maxT := resolved[0].Step.PlannedEnd
	for _, r := range resolved {
		if r.Step.PlannedStart.Before(minT) {
			minT = r.Step.PlannedStart
		}
		if r.Step.PlannedEnd.After(maxT) {
			maxT = r.Step.PlannedEnd
		}
		if r.ForecastEnd.After(maxT) {
			maxT = r.ForecastEnd
		}
	}
	minT = minT.Add(-15 * time.Minute)
	maxT = maxT.Add(30 * time.Minute)

	// Reverse step labels so step 0 sits at the top of the plot
	revLabels := make([]string, len(resolved))
	for i, r := range resolved {
		revLabels[len(resolved)-1-i] = r.Step.Title
	}

	xTime := chart.NewTime(minT, maxT)
	xTime.Format = func(t time.Time) string {
		return t.Format("15:04")
	}
	yBand := chart.NewBand(revLabels...).Padding(0.18, 0.08)

	plotH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
	if mobile {
		plotH = float32(tok.Spacing48)*3 + float32(tok.Spacing32)
	}

	tickCount := 6
	if mobile {
		tickCount = 3
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(ct.PlotBackground),
		s.BorderWidth(1),
		s.BorderColor(ct.Border),
	).Children(func() {
		chart.Plot(chart.Axes{
			Left:   yBand.Ticks(),
			Bottom: xTime.Ticks(tickCount),
			Gap:    float32(tok.Spacing8),
		}, func(area ui.Element) {
			area.Label("coaxial-timeline-plot")

			for _, tick := range xTime.Ticks(tickCount) {
				chart.RuleX(tick.At, 1).Style(s.Background(ct.Grid))
			}

			// Reference Now line
			if !tx.Draft.ReferenceNow.IsZero() {
				nowFrac := xTime.At(tx.Draft.ReferenceNow)
				if nowFrac >= 0 && nowFrac <= 1 {
					chart.RuleX(nowFrac, 2).Style(s.Background(tok.Accent.Alpha(0.75)))
				}
			}

			for i, r := range resolved {
				bandIdx := len(resolved) - 1 - i
				band := yBand.Band(bandIdx)
				bandH := band.Hi - band.Lo

				// Coaxial 3 sub-tracks within each step's band:
				// Top third: Planned (immutable baseline)
				// Middle third: Actual (if started)
				// Bottom third: Forecast (shifted by serial cascade)
				planSpan := chart.Span{Lo: band.Lo + bandH*0.64, Hi: band.Lo + bandH*0.92}
				actSpan := chart.Span{Lo: band.Lo + bandH*0.34, Hi: band.Lo + bandH*0.62}
				foreSpan := chart.Span{Lo: band.Lo + bandH*0.06, Hi: band.Lo + bandH*0.32}

				chart.Rect(xTime.Span(r.Step.PlannedStart, r.Step.PlannedEnd), planSpan).
					Style(
						s.Background(ct.Border.Alpha(0.55)),
						s.Radius(float32(tok.ControlRadius)),
						s.BorderWidth(1),
						s.BorderColor(ct.Axis.Alpha(0.45)),
					)

				if r.Step.ActualStart != nil {
					aEnd := tx.Draft.ReferenceNow
					if r.Step.ActualEnd != nil {
						aEnd = *r.Step.ActualEnd
					}
					if aEnd.After(*r.Step.ActualStart) {
						chart.Rect(xTime.Span(*r.Step.ActualStart, aEnd), actSpan).
							Style(s.Background(steelMid), s.Radius(float32(tok.ControlRadius)))
					}
				}

				foreCol := steelDeep.Alpha(0.45)
				if r.IsShifted {
					foreCol = amberCol
				}
				chart.Rect(xTime.Span(r.ForecastStart, r.ForecastEnd), foreSpan).
					Style(s.Background(foreCol), s.Radius(float32(tok.ControlRadius)))
			}
		}).Style(s.Height(plotH), s.Width(s.Fill))
	})

	// Operate controls: Deviation presets (+0h / +1h / +2h / +4h) + Cancel / Apply
	if mode == ModeOperate {
		ctrlRow := func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("当前步骤偏差").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
				for _, dh := range []float64{0, 1, 2, 4} {
					dh := dh
					lbl := fmt.Sprintf("+%.0f h", dh)
					pb := ui.ButtonBase().Key(fmt.Sprintf("av-tl-dev-%.0f", dh)).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Dynamic(func() s.Attr {
							if math.Abs(tx.Draft.ActiveDeviationH-dh) < 0.05 {
								return activeBtnStyle
							}
							return idleBtnStyle
						}),
					).Label(lbl)
					pb.Children(func() {
						ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
					})
					pb.OnClick(func() {
						tx.BeginPreview(func(p *TimelinePlan) {
							p.ActiveDeviationH = dh
						})
						bump()
					})
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				cancelBtn := ui.ButtonBase().Key("av-tl-cancel").Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
				).Label("取消")
				cancelBtn.Children(func() {
					ui.Text("取消").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				cancelBtn.OnClick(func() {
					tx.Cancel()
					bump()
				})

				applyBtn := ui.ButtonBase().Key("av-tl-apply").Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Accent),
				).Label("应用到排程")
				applyBtn.Children(func() {
					ui.Text("应用到排程").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.AccentText))
				})
				applyBtn.OnClick(func() {
					tx.ValidateAndCommit(ValidateTimelinePlan, onCommit)
					bump()
				})
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(ctrlRow)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(ctrlRow)
		}
	}
}
