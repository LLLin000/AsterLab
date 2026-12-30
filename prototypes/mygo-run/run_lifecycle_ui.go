package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

const runPreviewSentinel = "__preview__"

const runMutationCooldown = 350 * time.Millisecond

type runOpAdvanceGuardState struct {
	lastOpID   string
	lastRealAt time.Time
	lastUINow  time.Time
	hasUINow   bool
}

type runLifecycleCooldownState struct {
	lastRealAt time.Time
	lastUINow  time.Time
	hasUINow   bool
}

var (
	runMutationGuardMu       sync.Mutex
	runOpAdvanceGuardByRun   = map[string]runOpAdvanceGuardState{}
	runLifecycleCooldownByID = map[string]runLifecycleCooldownState{}
)

func tryCurrentUI() (ctx *ui.Context) {
	defer func() {
		if recover() != nil {
			ctx = nil
		}
	}()
	return ui.Current()
}

// canRunOpAdvance checks whether an operation advance gesture ("完成当前操作" / "跳过" / "确认按计划")
// is allowed without recording a cooldown yet. Call recordRunOpAdvance only AFTER the mutation
// succeeds so validation failures never permanently lock out retrying the same operation.
func canRunOpAdvance(run *asterdoc.ScientificRun, opID string) bool {
	if run == nil || strings.TrimSpace(opID) == "" {
		return false
	}
	// Reject if target operation is already completed or skipped.
	for i := range run.Operations {
		if run.Operations[i].OperationID == opID {
			eff := asterdoc.EffectiveRunOperationStatus(run.Operations[i])
			if eff == asterdoc.RunOpCompleted || eff == asterdoc.RunOpSkipped {
				return false
			}
			break
		}
	}
	nowReal := time.Now()
	c := tryCurrentUI()
	var nowUI time.Time
	hasUI := false
	if c != nil {
		nowUI = c.Now()
		hasUI = true
	}
	runMutationGuardMu.Lock()
	defer runMutationGuardMu.Unlock()
	prev := runOpAdvanceGuardByRun[run.RunID]
	if prev.lastOpID == opID {
		return false
	}
	if !prev.lastRealAt.IsZero() && nowReal.Sub(prev.lastRealAt) < runMutationCooldown {
		if !prev.hasUINow || !hasUI || nowUI.Sub(prev.lastUINow) < runMutationCooldown {
			return false
		}
	}
	return true
}

func recordRunOpAdvance(run *asterdoc.ScientificRun, opID string) {
	if run == nil || strings.TrimSpace(opID) == "" {
		return
	}
	nowReal := time.Now()
	c := tryCurrentUI()
	var nowUI time.Time
	hasUI := false
	if c != nil {
		nowUI = c.Now()
		hasUI = true
	}
	runMutationGuardMu.Lock()
	runOpAdvanceGuardByRun[run.RunID] = runOpAdvanceGuardState{
		lastOpID:   opID,
		lastRealAt: nowReal,
		lastUINow:  nowUI,
		hasUINow:   hasUI,
	}
	runMutationGuardMu.Unlock()
}

func clearRunOpAdvanceCooldown(runID string) {
	if strings.TrimSpace(runID) == "" {
		return
	}
	runMutationGuardMu.Lock()
	if st, ok := runOpAdvanceGuardByRun[runID]; ok {
		st.lastRealAt = time.Time{}
		st.hasUINow = false
		runOpAdvanceGuardByRun[runID] = st
	}
	runMutationGuardMu.Unlock()
}

func allowRunLifecycleAction(actionKey string) bool {
	if strings.TrimSpace(actionKey) == "" {
		return true
	}
	nowReal := time.Now()
	c := tryCurrentUI()
	var nowUI time.Time
	hasUI := false
	if c != nil {
		nowUI = c.Now()
		hasUI = true
	}
	runMutationGuardMu.Lock()
	defer runMutationGuardMu.Unlock()
	prev := runLifecycleCooldownByID[actionKey]
	if !prev.lastRealAt.IsZero() && nowReal.Sub(prev.lastRealAt) < runMutationCooldown {
		if !prev.hasUINow || !hasUI || nowUI.Sub(prev.lastUINow) < runMutationCooldown {
			return false
		}
	}
	runLifecycleCooldownByID[actionKey] = runLifecycleCooldownState{
		lastRealAt: nowReal,
		lastUINow:  nowUI,
		hasUINow:   hasUI,
	}
	return true
}

func clearRunLifecycleActionCooldown(actionKey string) {
	if strings.TrimSpace(actionKey) == "" {
		return
	}
	runMutationGuardMu.Lock()
	delete(runLifecycleCooldownByID, actionKey)
	runMutationGuardMu.Unlock()
}

// runReadoutPreviewByOp caches the last plate-readout preview per Run operation (key: baseKey).
var runReadoutPreviewByOp = map[string]asterdoc.RunPlateReadoutPreview{}

// runReadoutFileBytesByOp preserves original binary bytes (e.g. .xlsx) loaded via "从文件导入…"
// while runReadoutFileDisplayByOp holds the normalized CSV text shown in the textarea.
var (
	runReadoutFileBytesByOp   = map[string][]byte{}
	runReadoutFileDisplayByOp = map[string]string{}
)

var runConsoleRevByRun = map[string]*ui.Signal[uint64]{}
var runBoolSigByKey = map[string]*ui.Signal[bool]{}
var runReviewDiffCache = map[string]*editor.DiffState{}
var runUIRevSeq uint64

func getRunBoolSig(key string, initial bool) *ui.Signal[bool] {
	if s, ok := runBoolSigByKey[key]; ok && s != nil {
		return s
	}
	s := ui.NewSignal(initial)
	runBoolSigByKey[key] = s
	return s
}

var runIntSigByKey = map[string]*ui.Signal[int]{}

func getRunIntSig(key string, initial int) *ui.Signal[int] {
	if s, ok := runIntSigByKey[key]; ok && s != nil {
		return s
	}
	s := ui.NewSignal(initial)
	runIntSigByKey[key] = s
	return s
}

func getRunReviewDiffState(runID, pinnedSrc, liveSrc string) *editor.DiffState {
	normPinned := strings.ReplaceAll(pinnedSrc, "\r\n", "\n")
	normLive := strings.ReplaceAll(liveSrc, "\r\n", "\n")
	cacheKey := runID + "|" + asterdoc.SourceSHA256Hex(normPinned) + "|" + asterdoc.SourceSHA256Hex(normLive)
	if st, ok := runReviewDiffCache[cacheKey]; ok && st != nil {
		return st
	}
	oldBuf := editor.NewBuffer(normPinned)
	newBuf := editor.NewBuffer(normLive)
	if lang := editor.LanguageFor("design.md"); lang != nil {
		oldBuf.SetLanguage(lang)
		newBuf.SetLanguage(lang)
	}
	st := &editor.DiffState{
		Old:          oldBuf,
		New:          newBuf,
		Layout:       editor.DiffUnified,
		Inline:       editor.DiffInlineWordAlt,
		Indicators:   editor.DiffBars,
		ContextLines: 3,
		FitContent:   true,
		Wrap:         true,
		NoScrollbars: true,
		Editable:     false,
	}
	runReviewDiffCache[cacheKey] = st
	return st
}

func nextRunUIRev() string {
	return strconv.FormatUint(atomic.AddUint64(&runUIRevSeq, 1), 10)
}

func getRunConsoleRev(runID string) *ui.Signal[uint64] {
	if s, ok := runConsoleRevByRun[runID]; ok && s != nil {
		return s
	}
	s := ui.NewSignal(uint64(1))
	runConsoleRevByRun[runID] = s
	return s
}

func bumpRunConsoleRev(runID string) {
	if runID == "" {
		return
	}
	s := getRunConsoleRev(runID)
	s.Set(s.Peek() + 1)
}

type runSegOption struct {
	ID    string
	Label string
}

func renderRunSegmentedTrack(tok theme.Tokens, key string, opts []runSegOption, activeID string, onSelect func(string)) {
	if len(opts) == 0 {
		return
	}
	track := ui.Row().Key(key).Role(ui.RoleRadioGroup).BaseStyle(
		style.Direction(style.Horizontal),
		craft.RecessedWellStyle(tok.Tokens),
		style.Wrap(true),
		style.Align(style.Center),
		style.Padding(float32(tok.Spacing4)),
		style.Gap(float32(tok.Spacing4)),
		style.Radius(float32(tok.PillRadius)),
	)
	track.Children(func() {
		for _, opt := range opts {
			opt := opt
			isActive := opt.ID == activeID
			btn := ui.ButtonBase().
				Key(key + ":" + opt.ID).
				Role(ui.RoleRadio).
				Label(opt.Label).
				Checked(func() bool { return isActive }).
				BaseStyle(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.Radius(float32(tok.PillRadius)),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
				).Children(func() {
					if isActive {
						ui.Box().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.Surface),
							style.BorderWidth(1),
							style.BorderColor(tok.Border),
							style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient}),
							theme.SharedPillTransition("run-seg-pill:"+key),
						)
					}
				})
				fw := style.Regular
				fg := tok.TextMuted
				if isActive {
					fw = style.Semibold
					fg = tok.Text
				}
				ui.Text(opt.Label).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(fw),
					style.TextColor(fg),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			btn.OnClick(func() {
				if onSelect != nil {
					onSelect(opt.ID)
				}
			})
		}
	})
}

func renderRunOpStatusGlyph(tok theme.Tokens, st asterdoc.RunOperationStatus) {
	sz := float32(tok.Spacing12)
	switch st {
	case asterdoc.RunOpCompleted:
		geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(sz), geo.WithSignalDone(), geo.WithStatusLabel("已完成"))
	case asterdoc.RunOpBlocked:
		geo.StatusGlyph(tok.Tokens, geo.StatusBlocked, geo.WithStatusSize(sz), geo.WithStatusLabel("前置阻塞"))
	case asterdoc.RunOpSkipped:
		geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(sz), geo.WithStatusLabel("已跳过"))
	default:
		geo.StatusGlyph(tok.Tokens, geo.StatusPlanned, geo.WithStatusSize(sz), geo.WithStatusLabel("待执行"))
	}
}

func formatRunBadgeHuman(badge string) string {
	b := strings.TrimSpace(badge)
	switch b {
	case "", "0/0 项":
		return ""
	case "0/1 计时":
		return "待计时"
	case "1/1 计时":
		return "已计时"
	}
	if strings.HasSuffix(b, " 行读数") {
		return strings.TrimSuffix(b, " 行读数") + " 项读数"
	}
	return b
}

func formatRunOpBadgeSuffix(badge string) string {
	b := formatRunBadgeHuman(badge)
	if b == "" {
		return ""
	}
	return " · " + b
}

// normalizeYAMLValueForBaseline converts YAML-decoded values (especially time.Time from
// unquoted dates like `scheduled_date: 2026-12-23` vs quoted `"2026-12-23"`) into canonical
// comparable strings/values so YAML quoting differences never trigger false drift.
func normalizeYAMLValueForBaseline(v any) any {
	switch tv := v.(type) {
	case time.Time:
		if tv.Hour() == 0 && tv.Minute() == 0 && tv.Second() == 0 && tv.Nanosecond() == 0 {
			return tv.Format("2006-01-02")
		}
		return tv.UTC().Format(time.RFC3339)
	case string:
		return strings.TrimSpace(strings.ReplaceAll(tv, "\r\n", "\n"))
	case []any:
		out := make([]any, len(tv))
		for i := range tv {
			out[i] = normalizeYAMLValueForBaseline(tv[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(tv))
		for k, val := range tv {
			out[k] = normalizeYAMLValueForBaseline(val)
		}
		return out
	default:
		return v
	}
}

// canonicalRunBaselineSource normalizes a design document for drift comparison by stripping
// volatile lifecycle frontmatter keys (stage/status/updated_at/plan_snapshot/seal/asterml),
// YAML re-serialization noise (quoting/key order), CRLF line endings, trailing whitespace,
// and leading/trailing blank lines. Real content edits remain strictly detected.
func canonicalRunBaselineSource(src string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(src), "\r\n", "\n")
	if norm == "" {
		return ""
	}
	fmPart := ""
	bodyPart := norm
	if strings.HasPrefix(norm, "---\n") {
		rest := norm[4:]
		if endIdx := strings.Index(rest, "\n---"); endIdx >= 0 {
			rawFM := rest[:endIdx]
			bodyPart = strings.TrimPrefix(rest[endIdx+4:], "\n")
			volatile := map[string]bool{
				"stage":         true,
				"status":        true,
				"updated_at":    true,
				"updated":       true,
				"plan_snapshot": true,
				"seal":          true,
				"asterml":       true,
				"last_run_id":   true,
				"last_run_at":   true,
				"active_run":    true,
			}
			var fmMap map[string]any
			if err := yaml.Unmarshal([]byte(rawFM), &fmMap); err == nil && fmMap != nil {
				for k := range volatile {
					delete(fmMap, k)
				}
				for k, v := range fmMap {
					if v == nil {
						delete(fmMap, k)
						continue
					}
					nv := normalizeYAMLValueForBaseline(v)
					if sv, ok := nv.(string); ok && sv == "" {
						delete(fmMap, k)
						continue
					}
					fmMap[k] = nv
				}
				if b, mErr := json.Marshal(fmMap); mErr == nil {
					fmPart = string(b)
				}
			} else {
				var kept []string
				for _, ln := range strings.Split(rawFM, "\n") {
					tr := strings.TrimSpace(ln)
					if tr == "" {
						continue
					}
					if ci := strings.IndexByte(tr, ':'); ci > 0 {
						k := strings.ToLower(strings.TrimSpace(tr[:ci]))
						if volatile[k] {
							continue
						}
					}
					kept = append(kept, tr)
				}
				fmPart = strings.Join(kept, "\n")
			}
		}
	}
	bodyLines := strings.Split(bodyPart, "\n")
	for i := range bodyLines {
		bodyLines[i] = strings.TrimRight(bodyLines[i], " \t")
	}
	normBody := strings.Trim(strings.Join(bodyLines, "\n"), "\n")
	if fmPart == "" {
		return normBody
	}
	return fmPart + "\n---\n" + normBody
}

// runDesignDiverged reports whether currentDesignSource has meaningful scientific differences
// from run's frozen snapshot, ignoring volatile lifecycle transitions and YAML re-serialization.
func runDesignDiverged(run *asterdoc.ScientificRun, currentDesignSource string) bool {
	if run == nil || strings.TrimSpace(currentDesignSource) == "" {
		return false
	}
	if strings.TrimSpace(run.FrozenDesignSource) != "" {
		return canonicalRunBaselineSource(currentDesignSource) != canonicalRunBaselineSource(run.FrozenDesignSource)
	}
	if strings.TrimSpace(run.DesignSnapshotSHA) == "" {
		return false
	}
	return asterdoc.SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA
}

type runGroupSummaryItem struct {
	Name      string
	Condition string
}

func extractRunGroupSummaries(doc *asterdoc.Document) []runGroupSummaryItem {
	if doc == nil {
		return nil
	}
	var out []runGroupSummaryItem
	for _, m := range asterdoc.FlattenModules(doc) {
		if m.Kind != "group_table" || m.Data == nil {
			continue
		}
		rawRows, ok := m.Data["rows"].([]any)
		if !ok {
			continue
		}
		for _, rr := range rawRows {
			rm, ok := rr.(map[string]any)
			if !ok {
				continue
			}
			name := strings.TrimSpace(fmt.Sprint(rm["name"]))
			if name == "" || name == "<nil>" {
				name = strings.TrimSpace(fmt.Sprint(rm["id"]))
			}
			if name == "" || name == "<nil>" {
				continue
			}
			cond := strings.TrimSpace(fmt.Sprint(rm["condition"]))
			if cond == "<nil>" {
				cond = ""
			}
			out = append(out, runGroupSummaryItem{Name: name, Condition: cond})
		}
	}
	return out
}

type runChecklistRefItem struct {
	Key  string
	Text string
}

func extractRunChecklistItems(doc *asterdoc.Document) []runChecklistRefItem {
	if doc == nil {
		return nil
	}
	var out []runChecklistRefItem
	seen := 0
	for _, m := range asterdoc.FlattenModules(doc) {
		if m.Kind != "checklist" || m.Data == nil {
			continue
		}
		items, ok := m.Data["items"].([]any)
		if !ok {
			continue
		}
		for _, raw := range items {
			text := ""
			switch v := raw.(type) {
			case string:
				text = strings.TrimSpace(v)
			case map[string]any:
				for _, k := range []string{"label", "text", "title", "name"} {
					if s, ok := v[k].(string); ok && strings.TrimSpace(s) != "" {
						text = strings.TrimSpace(s)
						break
					}
				}
			}
			if text == "" {
				continue
			}
			seen++
			out = append(out, runChecklistRefItem{
				Key:  fmt.Sprintf("%s:%d", m.ID, seen),
				Text: text,
			})
		}
	}
	return out
}

func (a *app) renderRunDesignQuickRefStrip(tok theme.Tokens, run *asterdoc.ScientificRun, doc *asterdoc.Document) {
	if run == nil || doc == nil {
		return
	}
	checks := extractRunChecklistItems(doc)
	groups := extractRunGroupSummaries(doc)
	if len(checks) == 0 && len(groups) == 0 {
		return
	}
	openSig := getRunBoolSig("run-quickref-open:"+run.RunID, false)
	var parts []string
	if len(checks) > 0 {
		parts = append(parts, fmt.Sprintf("核对清单 %d 项", len(checks)))
	}
	if len(groups) > 0 {
		parts = append(parts, fmt.Sprintf("实验分组 %d 组", len(groups)))
	}
	title := "设计速览 · " + strings.Join(parts, " · ")

	ui.Column().Key("run-design-quickref:"+run.RunID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Elevated),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		toggleBtn := ui.ButtonBase().Key("run-quickref-toggle:"+run.RunID).Label(title).Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), 0),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Cursor(style.CursorPointer),
		)
		toggleBtn.Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, lucide.ClipboardList(), tok.TextMuted)
				ui.Text(title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
			})
			lbl := func() string {
				if openSig.Get() {
					return "收起"
				}
				return "展开"
			}
			ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})
		toggleBtn.OnClick(func() {
			openSig.Set(!openSig.Peek())
			a.invalidateUI()
		})
		ui.Show(openSig.Get, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(0, 0, float32(tok.Spacing4), 0)).Children(func() {
				if len(checks) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("准备核对").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						for _, ch := range checks {
							ch := ch
							chkSig := getRunBoolSig("run-quickref-chk:"+run.RunID+":"+ch.Key, false)
							rowBtn := ui.ButtonBase().Key("run-qchk:"+run.RunID+":"+ch.Key).Label(ch.Text).Style(
								style.Width(style.Fill),
								style.Justify(style.Start),
								style.Align(style.Center),
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(style.Transparent),
								style.Gap(float32(tok.Spacing8)),
								style.Cursor(style.CursorPointer),
								style.Hover(style.Background(tok.GhostHover)),
							)
							rowBtn.Children(func() {
								ui.Text(func() string {
									if chkSig.Get() {
										return "☑"
									}
									return "☐"
								}).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent), style.NoShrink(true))
								ui.Text(ch.Text).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
							rowBtn.OnClick(func() {
								chkSig.Set(!chkSig.Peek())
							})
						}
					})
				}
				if len(groups) > 0 {
					if len(checks) > 0 {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("实验分组").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
							for _, it := range groups {
								lbl := it.Name
								if it.Condition != "" {
									lbl += " · " + it.Condition
								}
								kit.Badge(lbl, components.BadgeNeutral)
							}
						})
					})
				}
			})
		})
	})
}

func renderMobileGroupSummaryStrip(tok theme.Tokens, runID string, doc *asterdoc.Document) {
	items := extractRunGroupSummaries(doc)
	if len(items) == 0 {
		return
	}
	ui.Column().Key("mob-run-groups:"+runID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Textf("实验分组 (%d)", len(items)).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Semibold),
			style.TextColor(tok.TextMuted),
		)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, it := range items {
				lbl := it.Name
				if it.Condition != "" {
					lbl += " · " + it.Condition
				}
				kit.Badge(lbl, components.BadgeNeutral)
			}
		})
	})
}

func stripLeadingStepNum(t string) string {
	return asterdoc.StripDuplicateStepNumbering(t)
}

func formatRunStepHeader(num, title string) string {
	return asterdoc.FormatStepHeaderDisplay(num, title)
}

func (a *app) renderRunStepGroupedSelector(tok theme.Tokens, relPath string, run *asterdoc.ScientificRun, activeOp *asterdoc.RunOperationRecord) {
	if run == nil || len(run.Operations) == 0 {
		return
	}

	// Collect distinct sorted DayOffset values and per-day completion stats.
	type dayStat struct {
		total int
		done  int
	}
	dayStats := map[int]*dayStat{}
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.DayOffset == nil {
			continue
		}
		d := *op.DayOffset
		st := dayStats[d]
		if st == nil {
			st = &dayStat{}
			dayStats[d] = st
		}
		st.total++
		if eff := asterdoc.EffectiveRunOperationStatus(*op); eff == asterdoc.RunOpCompleted || eff == asterdoc.RunOpSkipped {
			st.done++
		}
	}
	distinctDays := make([]int, 0, len(dayStats))
	for d := range dayStats {
		distinctDays = append(distinctDays, d)
	}
	sort.Ints(distinctDays)

	defaultDay := "all"
	if len(distinctDays) >= 2 && activeOp != nil && activeOp.DayOffset != nil {
		defaultDay = strconv.Itoa(*activeOp.DayOffset)
	}
	dayFilterSig := a.runInputSig("run-day-filter:"+run.RunID, defaultDay)
	selectedDayStr := "all"
	if len(distinctDays) >= 2 {
		cur := strings.TrimSpace(dayFilterSig.Peek())
		if cur != "all" {
			if dv, err := strconv.Atoi(cur); err == nil {
				if _, ok := dayStats[dv]; ok {
					selectedDayStr = cur
				}
			}
		}
	}

	selectedDay := -1
	filterByDay := false
	if selectedDayStr != "all" {
		if dv, err := strconv.Atoi(selectedDayStr); err == nil {
			selectedDay = dv
			filterByDay = true
		}
	}

	selectOp := func(opID string) {
		clearRunOpAdvanceCooldown(run.RunID)
		run.ActiveOperationID = opID
		bumpRunConsoleRev(run.RunID)
		if !a.saveUpdatedRun(relPath, run) {
			a.invalidateUI()
		}
	}

	ui.Column().Key("run-op-switcher:"+run.RunID).Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// 1. Compact Day Filter Pill Strip (craft.SharedPill visual twin, preserves per-option keys)
		if len(distinctDays) >= 2 {
			totalAll := len(run.Operations)
			doneAll := 0
			for i := range run.Operations {
				if eff := asterdoc.EffectiveRunOperationStatus(run.Operations[i]); eff == asterdoc.RunOpCompleted || eff == asterdoc.RunOpSkipped {
					doneAll++
				}
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
				strip := ui.Row().Key("run-day-strip:"+run.RunID).Role(ui.RoleRadioGroup).BaseStyle(
					style.Direction(style.Horizontal),
					craft.RecessedWellStyle(tok.Tokens),
					style.Wrap(true),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing4)),
					style.Gap(float32(tok.Spacing4)),
					style.Radius(float32(tok.PillRadius)),
				)
				strip.Children(func() {
					renderDayPill := func(keyID, label string, done, total int, isActive bool, onClick func()) {
						glyphState := geo.StatusPlanned
						var gOpts []geo.StatusOption
						gOpts = append(gOpts, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(label))
						if total > 0 && done >= total {
							glyphState = geo.StatusDone
							gOpts = append(gOpts, geo.WithSignalDone())
						} else if done > 0 {
							glyphState = geo.StatusActive
							gOpts = append(gOpts, geo.WithStatusProgress(float32(done)/float32(total)))
						}
						btn := ui.ButtonBase().
							Key("run-day-pill:"+run.RunID+":"+keyID).
							Role(ui.RoleRadio).
							Label(label).
							Checked(func() bool { return isActive }).
							BaseStyle(
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.BorderWidth(0),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.Cursor(style.CursorPointer),
								style.NoShrink(true),
								style.Hover(style.Background(tok.GhostHover)),
							)
						theme.ApplyTactilePress(btn)
						btn.Children(func() {
							ui.Box().IgnoreInput(true).Style(
								style.Position(style.Absolute),
								style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							).Children(func() {
								if isActive {
									ui.Box().IgnoreInput(true).Style(
										style.Position(style.Absolute),
										style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
										style.Radius(float32(tok.PillRadius)),
										style.Background(tok.Surface),
										style.BorderWidth(1),
										style.BorderColor(tok.Border),
										style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient}),
										theme.SharedPillTransition("run-day-pill:"+run.RunID),
									)
								}
							})
							fg := tok.TextMuted
							fw := style.Regular
							if isActive {
								fg = tok.Text
								fw = style.Semibold
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								geo.StatusGlyph(tok.Tokens, glyphState, gOpts...)
								ui.Text(label).Style(
									style.FontSize(float32(tok.TextData)),
									style.FontWeight(fw),
									style.TextColor(fg),
									style.FontFeatures("tnum"),
									style.SingleLine(true),
								)
							})
						})
						btn.OnClick(onClick)
					}

					renderDayPill("all", "全部", doneAll, totalAll, !filterByDay, func() {
						dayFilterSig.Set("all")
						bumpRunConsoleRev(run.RunID)
						a.invalidateUI()
					})
					for _, d := range distinctDays {
						d := d
						st := dayStats[d]
						dStr := strconv.Itoa(d)
						lbl := fmt.Sprintf("D%d", d)
						renderDayPill(dStr, lbl, st.done, st.total, filterByDay && selectedDay == d, func() {
							dayFilterSig.Set(dStr)
							if activeOp == nil || activeOp.DayOffset == nil || *activeOp.DayOffset != d {
								fallbackOpID := ""
								for i := range run.Operations {
									cand := run.Operations[i]
									if cand.DayOffset != nil && *cand.DayOffset == d {
										if fallbackOpID == "" {
											fallbackOpID = cand.OperationID
										}
										if cand.Wave5 == nil || cand.Wave5.SubKind != asterdoc.Wave5ScheduleCalendar {
											selectOp(cand.OperationID)
											return
										}
									}
								}
								if fallbackOpID != "" {
									selectOp(fallbackOpID)
									return
								}
							}
							bumpRunConsoleRev(run.RunID)
							a.invalidateUI()
						})
					}
				})
				ui.Textf("已完成 %d/%d", doneAll, totalAll).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontFeatures("tnum"),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
			})
		}

		// 2. Step-Grouped Operation Cards (preserving document order)
		type stepGroup struct {
			key       string
			header    string
			dayOffset *int
			ops       []*asterdoc.RunOperationRecord
		}
		var groups []*stepGroup
		groupByKey := map[string]*stepGroup{}
		for i := range run.Operations {
			op := &run.Operations[i]
			if filterByDay && (op.DayOffset == nil || *op.DayOffset != selectedDay) {
				continue
			}
			gKey := strings.TrimSpace(op.StepID)
			header := formatRunStepHeader(op.StepNumber, op.StepTitle)
			if gKey == "" {
				gKey = "__op__:" + op.OperationID
				header = ""
			}
			grp := groupByKey[gKey]
			if grp == nil {
				grp = &stepGroup{
					key:       gKey,
					header:    header,
					dayOffset: op.DayOffset,
				}
				groupByKey[gKey] = grp
				groups = append(groups, grp)
			} else if grp.dayOffset == nil && op.DayOffset != nil {
				grp.dayOffset = op.DayOffset
			}
			grp.ops = append(grp.ops, op)
		}

		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Elevated),
			style.BorderWidth(0),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			for gIdx, grp := range groups {
				if gIdx > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				ui.Column().Key("run-step-grp:"+run.RunID+":"+grp.key).Style(
					style.Width(style.Fill),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					if grp.header != "" {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(grp.header).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.TextMuted),
							)
							if grp.dayOffset != nil && !filterByDay {
								ui.Textf("D%d", *grp.dayOffset).Style(
									style.Padding(0, float32(tok.Spacing4)),
									style.Radius(float32(tok.PillRadius)),
									style.Background(tok.Surface),
									style.FontSize(float32(tok.TextMeta)),
									style.FontFeatures("tnum"),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
								)
							}
						})
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						for _, op := range grp.ops {
							op := op
							isActive := activeOp != nil && op.OperationID == activeOp.OperationID
							effSt := asterdoc.EffectiveRunOperationStatus(*op)
							statusBorder := tok.Border
							statusFg := tok.TextMuted
							switch effSt {
							case asterdoc.RunOpCompleted:
								statusBorder = tok.Success.Alpha(0.35)
								statusFg = tok.SuccessText
							case asterdoc.RunOpBlocked:
								statusBorder = tok.Warning.Alpha(0.45)
								statusFg = tok.WarningText
							case asterdoc.RunOpSkipped:
								statusBorder = tok.BorderSubtle
							}
							proj := asterdoc.ProjectRunOperation(*op)
							badgeSuffix := formatRunOpBadgeSuffix(proj.TargetBadge)
							opDisplayTitle := op.Title
							if op.Kind == "step" && grp.header != "" {
								if len(op.CheckItems) > 0 {
									opDisplayTitle = "核对清单"
								} else {
									opDisplayTitle = "步骤确认"
									if strings.TrimSpace(proj.TargetBadge) == "0/0 项" {
										badgeSuffix = ""
									}
								}
							}
							chipLabel := opDisplayTitle + badgeSuffix

							attrs := []style.Attr{
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.Cursor(style.CursorPointer),
								ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
							}
							if isActive {
								attrs = append(attrs,
									style.Background(tok.AccentSoftBg),
									style.BorderWidth(1),
									style.BorderColor(tok.Accent.Alpha(0.45)),
								)
							} else {
								attrs = append(attrs,
									style.Background(tok.Surface),
									style.BorderWidth(1),
									style.BorderColor(statusBorder),
									style.Hover(style.Background(tok.GhostHover)),
								)
							}
							chip := ui.ButtonBase().Key("run-op-chip:"+run.RunID+":"+op.OperationID).Label(chipLabel).Style(attrs...)
							theme.ApplyTactilePress(chip)
							chip.Children(func() {
								fg := statusFg
								fw := style.Medium
								if isActive {
									fg = tok.Text
									fw = style.Semibold
								}
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									renderRunOpStatusGlyph(tok, effSt)
									ui.Text(chipLabel).Style(
										style.FontSize(float32(tok.TextData)),
										style.FontWeight(fw),
										style.TextColor(fg),
										style.FontFeatures("tnum"),
										style.SingleLine(true),
									)
								})
							})
							chip.OnClick(func() {
								selectOp(op.OperationID)
							})
						}
					})
				})
			}
		})
	})
}

func (a *app) renderMobilePocketBenchNav(tok theme.Tokens, relPath string, run *asterdoc.ScientificRun, activeOp *asterdoc.RunOperationRecord) {
	if run == nil || len(run.Operations) == 0 {
		return
	}

	// Collect distinct sorted DayOffset values so multi-day protocols show a compact Day pill.
	daySeen := map[int]bool{}
	for i := range run.Operations {
		if run.Operations[i].DayOffset != nil {
			daySeen[*run.Operations[i].DayOffset] = true
		}
	}
	distinctDays := make([]int, 0, len(daySeen))
	for d := range daySeen {
		distinctDays = append(distinctDays, d)
	}
	sort.Ints(distinctDays)

	defaultDay := "all"
	if len(distinctDays) >= 2 && activeOp != nil && activeOp.DayOffset != nil {
		defaultDay = strconv.Itoa(*activeOp.DayOffset)
	}
	dayFilterSig := a.runInputSig("run-day-filter:"+run.RunID, defaultDay)
	selectedDayStr := "all"
	selectedDay := -1
	filterByDay := false
	if len(distinctDays) >= 2 {
		cur := strings.TrimSpace(dayFilterSig.Peek())
		if cur != "all" {
			if dv, err := strconv.Atoi(cur); err == nil && daySeen[dv] {
				selectedDayStr = cur
				selectedDay = dv
				filterByDay = true
			}
		} else if activeOp != nil && activeOp.DayOffset != nil {
			// Default multi-day mobile bench focus to active op's day so the nav stays compact.
			selectedDay = *activeOp.DayOffset
			selectedDayStr = strconv.Itoa(selectedDay)
			filterByDay = true
		}
	}

	filteredOps := make([]*asterdoc.RunOperationRecord, 0, len(run.Operations))
	for i := range run.Operations {
		op := &run.Operations[i]
		if filterByDay && (op.DayOffset == nil || *op.DayOffset != selectedDay) {
			continue
		}
		filteredOps = append(filteredOps, op)
	}
	if len(filteredOps) == 0 {
		for i := range run.Operations {
			filteredOps = append(filteredOps, &run.Operations[i])
		}
	}

	activeIdx := 0
	for i, op := range filteredOps {
		if activeOp != nil && op.OperationID == activeOp.OperationID {
			activeIdx = i
			break
		}
	}

	allOpsOpenSig := getRunBoolSig("mob-bench-all-ops:"+run.RunID, false)
	selectOp := func(opID string) {
		clearRunOpAdvanceCooldown(run.RunID)
		run.ActiveOperationID = opID
		bumpRunConsoleRev(run.RunID)
		if !a.saveUpdatedRun(relPath, run) {
			a.invalidateUI()
		}
	}

	tapSize := float32(tok.Spacing32 + tok.Spacing8)

	ui.Column().Key("mob-bench-nav:"+run.RunID).Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// Row 1 (multi-day only): dedicated full-width Day pill strip so D0..D10+ never collides with < / > buttons
		if len(distinctDays) >= 2 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center)).Children(func() {
				dayPill := ui.Row().Key("mob-bench-day:"+run.RunID).Role(ui.RoleRadioGroup).BaseStyle(
					style.Direction(style.Horizontal),
					craft.RecessedWellStyle(tok.Tokens),
					style.Wrap(true),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing4)),
					style.Gap(float32(tok.Spacing4)),
					style.Radius(float32(tok.PillRadius)),
				)
				dayPill.Children(func() {
					for _, d := range distinctDays {
						d := d
						dStr := strconv.Itoa(d)
						lbl := fmt.Sprintf("D%d", d)
						isActive := selectedDayStr == dStr
						btn := ui.ButtonBase().
							Key("mob-bench-day-pill:"+run.RunID+":"+dStr).
							Role(ui.RoleRadio).
							Label(lbl).
							Checked(func() bool { return isActive }).
							BaseStyle(
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.BorderWidth(0),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.Cursor(style.CursorPointer),
								style.NoShrink(true),
								style.Hover(style.Background(tok.GhostHover)),
							)
						theme.ApplyTactilePress(btn)
						btn.Children(func() {
							ui.Box().IgnoreInput(true).Style(
								style.Position(style.Absolute),
								style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							).Children(func() {
								if isActive {
									ui.Box().IgnoreInput(true).Style(
										style.Position(style.Absolute),
										style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
										style.Radius(float32(tok.PillRadius)),
										style.Background(tok.Surface),
										style.BorderWidth(1),
										style.BorderColor(tok.Border),
										style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient}),
										theme.SharedPillTransition("mob-bench-day:"+run.RunID),
									)
								}
							})
							fg := tok.TextMuted
							fw := style.Regular
							if isActive {
								fg = tok.Text
								fw = style.Semibold
							}
							ui.Text(lbl).Style(
								style.FontSize(float32(tok.TextData)),
								style.FontWeight(fw),
								style.TextColor(fg),
								style.FontFeatures("tnum"),
								style.SingleLine(true),
							)
						})
						btn.OnClick(func() {
							mygo.Haptics.Selection()
							dayFilterSig.Set(dStr)
							if activeOp == nil || activeOp.DayOffset == nil || *activeOp.DayOffset != d {
								for i := range run.Operations {
									if run.Operations[i].DayOffset != nil && *run.Operations[i].DayOffset == d {
										selectOp(run.Operations[i].OperationID)
										return
									}
								}
							}
							bumpRunConsoleRev(run.RunID)
							a.invalidateUI()
						})
					}
				})
			})
		}

		// Row 2: step counter + expand all steps sheet trigger + < / > gloved-hand tap buttons
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(
				style.Grow(1),
				style.MinWidth(0),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Textf("第 %d / %d 步", activeIdx+1, len(filteredOps)).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Text),
					style.SingleLine(true),
				)

				toggleLbl := func() string {
					if allOpsOpenSig.Get() {
						return "收起步骤 ▴"
					}
					return "全部步骤 ▾"
				}
				toggleBtn := ui.ButtonBase().
					Key("mob-bench-expand-ops:"+run.RunID).
					Label("展开全部步骤").
					Style(
						style.MinHeight(float32(tok.Spacing32)),
						style.Padding(0, float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(0),
						style.Align(style.Center),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Background(tok.GhostHover)),
						style.NoShrink(true),
					)
				toggleBtn.Children(func() {
					ui.Text(toggleLbl).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				})
				toggleBtn.OnClick(func() {
					allOpsOpenSig.Set(!allOpsOpenSig.Peek())
					a.invalidateUI()
				})
			})

			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				hasPrev := activeIdx > 0
				prevFg := tok.Text
				if !hasPrev {
					prevFg = tok.TextMuted.Alpha(0.4)
				}
				prevBtn := ui.ButtonBase().
					Key("mob-bench-prev:"+run.RunID).
					Label("上一步").
					Disabled(!hasPrev).
					Style(
						style.Width(tapSize),
						style.Height(tapSize),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderSubtle),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Background(tok.GhostHover)),
					)
				theme.ApplyTactilePress(prevBtn)
				prevBtn.Children(func() {
					kit.IconBox(tok, lucide.ChevronLeft(), prevFg)
				})
				prevBtn.OnClick(func() {
					if hasPrev {
						mygo.Haptics.Selection()
						selectOp(filteredOps[activeIdx-1].OperationID)
					}
				})

				hasNext := activeIdx < len(filteredOps)-1
				nextFg := tok.Text
				if !hasNext {
					nextFg = tok.TextMuted.Alpha(0.4)
				}
				nextBtn := ui.ButtonBase().
					Key("mob-bench-next:"+run.RunID).
					Label("下一步").
					Disabled(!hasNext).
					Style(
						style.Width(tapSize),
						style.Height(tapSize),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Surface),
						style.BorderWidth(1),
						style.BorderColor(tok.BorderSubtle),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Background(tok.GhostHover)),
					)
				theme.ApplyTactilePress(nextBtn)
				nextBtn.Children(func() {
					kit.IconBox(tok, lucide.ChevronRight(), nextFg)
				})
				nextBtn.OnClick(func() {
					if hasNext {
						mygo.Haptics.Selection()
						selectOp(filteredOps[activeIdx+1].OperationID)
					}
				})
			})
		})

		// Geometric Step Progress Track (6px monochrome dots linked by 1px hairlines)
		trackOps := make([]asterdoc.RunOperationStatus, len(filteredOps))
		activeTrackIdx := activeIdx
		for i, op := range filteredOps {
			trackOps[i] = op.Status
		}
		ui.Box().
			Key("mob-bench-track:"+run.RunID).
			Label(fmt.Sprintf("步骤进度 %d / %d", activeIdx+1, len(filteredOps))).
			Style(style.Width(style.Fill), style.Height(float32(tok.Spacing20))).
			Draw(func(p *ui.Painter, r ui.Rect) {
				n := len(trackOps)
				if n == 0 || r.W <= 0 {
					return
				}
				cy := r.Y + r.H/2
				pad := float32(tok.Spacing8)
				xs := make([]float32, n)
				if n == 1 {
					xs[0] = r.X + r.W/2
				} else {
					usable := r.W - 2*pad
					if usable < 0 {
						usable = 0
					}
					for i := 0; i < n; i++ {
						xs[i] = r.X + pad + usable*float32(i)/float32(n-1)
					}
				}

				dotR := float32(3)
				if n > 24 && r.W > 0 {
					stepW := (r.W - 2*pad) / float32(n-1)
					if stepW*0.3 < dotR {
						dotR = stepW * 0.3
					}
					if dotR < 1.5 {
						dotR = 1.5
					}
				}

				// 1px connecting hairlines between adjacent dots
				for i := 0; i < n-1; i++ {
					lineCol := tok.Border
					if trackOps[i] == asterdoc.RunOpCompleted || trackOps[i] == asterdoc.RunOpSkipped {
						lineCol = tok.Text.Alpha(0.55)
					}
					p.Line(xs[i], cy, xs[i+1], cy, 1, lineCol)
				}

				// Geometric dots on top of hairlines
				for i, st := range trackOps {
					cx := xs[i]
					if i == activeTrackIdx {
						outerR := dotR + 2.5
						bgCircle := &ui.Path{}
						bgCircle.Circle(cx, cy, outerR)
						p.FillPath(bgCircle, tok.Canvas)
						ring := &ui.Path{}
						ring.Circle(cx, cy, outerR)
						p.StrokePath(ring, 1.25, tok.Text)
						core := &ui.Path{}
						core.Circle(cx, cy, dotR-0.5)
						p.FillPath(core, tok.Text)
						continue
					}
					switch st {
					case asterdoc.RunOpCompleted:
						c := &ui.Path{}
						c.Circle(cx, cy, dotR)
						p.FillPath(c, tok.Text)
					case asterdoc.RunOpBlocked:
						c := &ui.Path{}
						c.Circle(cx, cy, dotR)
						p.FillPath(c, tok.Danger)
					case asterdoc.RunOpSkipped:
						bg := &ui.Path{}
						bg.Circle(cx, cy, dotR)
						p.FillPath(bg, tok.Canvas)
						ring := &ui.Path{}
						ring.Circle(cx, cy, dotR)
						p.StrokePath(ring, 1, tok.TextMuted.Alpha(0.5))
						p.Line(cx-dotR*0.6, cy+dotR*0.6, cx+dotR*0.6, cy-dotR*0.6, 1, tok.TextMuted.Alpha(0.5))
					default:
						bg := &ui.Path{}
						bg.Circle(cx, cy, dotR)
						p.FillPath(bg, tok.Canvas)
						ring := &ui.Path{}
						ring.Circle(cx, cy, dotR)
						p.StrokePath(ring, 1.2, tok.BorderStrong)
					}
				}
			})

		// Native MyGo bottom sheet for 1-tap random jump across all steps & operations
		mobile.Sheet(allOpsOpenSig, mobile.SheetOptions{
			Detents:    []float32{0.62, 0.90},
			Background: tok.Surface,
			Label:      "全部实验步骤",
		}, func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Padding(0, float32(tok.Spacing12), float32(tok.Spacing16), float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Padding(0, float32(tok.Spacing4)),
				).Children(func() {
					ui.Text("全部步骤").Style(
						style.FontSize(float32(tok.TextSection)),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
					)
					ui.Spacer()
					ui.Text(fmt.Sprintf("%d 项", len(run.Operations))).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
					)
				})

				ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
						type stepGrp struct {
							title string
							ops   []*asterdoc.RunOperationRecord
						}
						var groups []*stepGrp
						groupByTitle := map[string]*stepGrp{}
						for i := range run.Operations {
							opItem := &run.Operations[i]
							gTitle := strings.TrimSpace(formatRunStepHeader(opItem.StepNumber, opItem.StepTitle))
							if gTitle == "" {
								gTitle = "实验步骤"
							}
							g := groupByTitle[gTitle]
							if g == nil {
								g = &stepGrp{title: gTitle}
								groupByTitle[gTitle] = g
								groups = append(groups, g)
							}
							g.ops = append(g.ops, opItem)
						}
						for gi, g := range groups {
							g := g
							mobile.Section(g.title, func() {
								card := ui.Column().Style(
									style.Width(style.Fill),
									style.Radius(float32(tok.PanelRadius)),
									style.Background(tok.Elevated),
									style.BorderWidth(1),
									style.BorderColor(tok.BorderSubtle),
									style.Overflow(style.Clip),
								)
								card.Children(func() {
									for oi, opItem := range g.ops {
										opItem := opItem
										if oi > 0 {
											ui.Box().Style(
												style.Width(style.Fill),
												style.Height(1),
												style.Background(tok.HairlineDivider),
											)
										}
										isCur := activeOp != nil && opItem.OperationID == activeOp.OperationID
										effItemSt := asterdoc.EffectiveRunOperationStatus(*opItem)
										glyphState := geo.StatusPlanned
										switch effItemSt {
										case asterdoc.RunOpCompleted:
											glyphState = geo.StatusDone
										case asterdoc.RunOpSkipped:
											glyphState = geo.StatusPlanned
										case asterdoc.RunOpBlocked:
											glyphState = geo.StatusBlocked
										default:
											if isCur {
												glyphState = geo.StatusActive
											}
										}
										title := strings.TrimSpace(opItem.Title)
										if title == "" {
											title = opItem.OperationID
										}
										sub := ""
										if opItem.DayOffset != nil {
											sub = fmt.Sprintf("D%d", *opItem.DayOffset)
										}
										if effItemSt == asterdoc.RunOpCompleted {
											if sub != "" {
												sub += " · "
											}
											sub += "已完成"
										} else if effItemSt == asterdoc.RunOpSkipped {
											if sub != "" {
												sub += " · "
											}
											sub += "已跳过"
										}
										bg := tok.Surface
										if isCur {
											bg = tok.AccentSoftBg
										}
										mobile.ListRow(mobile.RowOptions{
											Title:    title,
											Subtitle: sub,
											Leading: func() {
												geo.StatusGlyph(tok.Tokens, glyphState, geo.WithStatusSize(float32(tok.Spacing16)))
											},
											Trailing: func() {
												if isCur {
													ui.Text("当前").Style(
														style.FontSize(float32(tok.TextMeta)),
														style.FontWeight(style.Medium),
														style.TextColor(tok.Accent),
													)
												}
											},
											Disclosure: !isCur,
										}).Key(fmt.Sprintf("mob-sheet-op:%s:%d:%d", run.RunID, gi, oi)).Style(
											style.MinHeight(float32(tok.Spacing48)),
											style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
											style.Background(bg),
											style.FontSize(float32(tok.TextBody)),
											style.TextColor(tok.Text),
										).OnClick(func() {
											mygo.Haptics.Selection()
											run.ActiveOperationID = opItem.OperationID
											bumpRunConsoleRev(run.RunID)
											allOpsOpenSig.Set(false)
											if !a.saveUpdatedRun(relPath, run) {
												a.invalidateUI()
											}
										})
									}
								})
							}).Style(style.Padding(0))
						}
					})
				})
			})
		})
	})
}

func styleRunRecessedInput(tok theme.Tokens, el ui.Element, extra ...style.Attr) {
	attrs := []style.Attr{
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4)+2, float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.RecessedWell),
		style.BorderWidth(1),
		style.BorderColor(style.Transparent),
		style.FontSize(float32(tok.TextData)),
		style.TextColor(tok.Text),
		style.Focused(style.Background(tok.Surface), style.BorderColor(tok.BorderFocused)),
	}
	attrs = append(attrs, extra...)
	el.Style(attrs...)
}

func renderRunCCK8SummaryPills(tok theme.Tokens, sum *asterdoc.RunCCK8Summary) {
	if sum == nil || len(sum.Groups) == 0 {
		return
	}
	blankBadge := "未扣Blank"
	blankTone := components.BadgeNeutral
	switch strings.ToLower(strings.TrimSpace(sum.BlankMode)) {
	case "group", "fixed_value":
		blankBadge = "Blank校正"
		blankTone = components.BadgeSuccess
	case "already_subtracted":
		blankBadge = "已扣背景"
		blankTone = components.BadgeNeutral
	}
	isWellOnly := strings.EqualFold(strings.TrimSpace(sum.AggregationLevel), "well_only_qc")

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("CCK-8 分组汇总").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			components.Badge(blankBadge, blankTone)
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Text("组别").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("独立单位 / 有效孔").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("均值 ± SD").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			ui.Text("相对活力").Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		for idx, g := range sum.Groups {
			if idx > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			}
			prefix := ""
			if g.Group == sum.ControlGroup {
				prefix = "对照组 "
			}
			unitN := g.UnitN
			if !isWellOnly && unitN == 0 && g.N > 0 {
				unitN = g.N
			}
			wellN := g.WellN
			if wellN == 0 && g.N > 0 {
				wellN = g.N
			}
			sdEst := g.SDEstimable || (isWellOnly && wellN >= 2) || (!isWellOnly && unitN >= 2)
			sdTxt := "SD —"
			if sdEst {
				sdTxt = fmt.Sprintf("SD %.4f", g.SD)
			}
			unitTxt := fmt.Sprintf("独立单位 n=%d (有效孔 %d)", unitN, wellN)
			meanTxt := fmt.Sprintf("均值 %.4f ± %s", g.Mean, sdTxt)
			if isWellOnly {
				unitTxt = fmt.Sprintf("孔级 QC (有效孔 %d)", wellN)
				meanTxt = fmt.Sprintf("均值 %.4f · %s", g.Mean, sdTxt)
			}
			pct := g.RelativeActivity * 100
			viabilityVal := pct
			if viabilityVal < 0 {
				viabilityVal = 0
			} else if viabilityVal > 100 {
				viabilityVal = 100
			}
			barW := float32(tok.Spacing48) + float32(tok.Spacing8)
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Text(prefix+g.Group).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2), style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
				ui.Text(unitTxt).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				ui.Text(meanTxt).Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				ui.Row().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*2.5), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					components.Meter(viabilityVal, 0, 100, &ui.MeterLevels{
						Warning:       84.999,
						Critical:      69.999,
						NormalColor:   tok.Success,
						WarningColor:  tok.Warning,
						CriticalColor: tok.Danger,
					}).Label(fmt.Sprintf("%s 相对活力 %.1f%%", prefix+g.Group, pct)).Style(style.Width(barW))
					ui.Textf("活力 %.1f%%", pct).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
				})
			})
		}
	})
}

func renderRunStdCurveResultPanel(tok theme.Tokens, sc *asterdoc.RunStdCurveResult) {
	if sc == nil {
		return
	}
	unit := firstNonEmptyRun(sc.ConcUnit, "µg/mL")
	accepted := sc.HasAcceptedRange || (sc.CalibrationMax == 0 && (sc.LLOQ > 0 || sc.ULOQ > 0))
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("BCA 标准曲线 · "+strings.ToUpper(sc.Model)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			if !sc.Converged {
				components.Badge("拟合未收敛："+firstNonEmptyRun(sc.ErrorMsg, "检查标准点"), components.BadgeWarning)
			} else {
				components.Badge(fmt.Sprintf("R² = %.4f", sc.R2), components.BadgeSuccess)
			}
			ui.Spacer()
			var metaParts []string
			if sc.Converged {
				if sc.CalibrationMax > 0 {
					metaParts = append(metaParts, fmt.Sprintf("校准覆盖 %.1f–%.1f %s", sc.CalibrationMin, sc.CalibrationMax, unit))
				}
				if accepted {
					lo, hi := sc.AcceptedMin, sc.AcceptedMax
					if lo == 0 && hi == 0 {
						lo, hi = sc.LLOQ, sc.ULOQ
					}
					metaParts = append(metaParts, fmt.Sprintf("校准接受范围 %.1f–%.1f %s", lo, hi, unit))
				} else {
					metaParts = append(metaParts, "无合格校准接受范围")
				}
			}
			metaParts = append(metaParts, fmt.Sprintf("有效标准点 %d", sc.StandardPointN))
			if sc.ExcludedStdN > 0 {
				metaParts = append(metaParts, fmt.Sprintf("排除标准点 %d", sc.ExcludedStdN))
			}
			ui.Text(strings.Join(metaParts, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		})
		if len(sc.Unknowns) > 0 {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		}
		for idx, u := range sc.Unknowns {
			if idx > 0 {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			}
			if len(u.Dilutions) > 1 {
				rollupTxt := "无量程内稀释度"
				if u.UndilutedConc != nil {
					sdTxt := ""
					if u.UndilutedSD != nil {
						sdTxt = fmt.Sprintf(" ± %.2f", *u.UndilutedSD)
					}
					rollupTxt = fmt.Sprintf("原液汇总 %.2f%s %s（%d/%d 稀释度在量程内）", *u.UndilutedConc, sdTxt, unit, u.InRangeDilutionN, len(u.Dilutions))
				}
				var dilParts []string
				for _, d := range u.Dilutions {
					if d.UndilutedConc != nil && d.DilutedConc != nil {
						dilParts = append(dilParts, fmt.Sprintf("%g×(%s):实测%.2f→原液%.2f[%s]", d.DilutionFactor, firstNonEmptyRun(d.Well, "—"), *d.DilutedConc, *d.UndilutedConc, d.RangeFlag))
					} else {
						dilParts = append(dilParts, fmt.Sprintf("%g×(%s):%s", d.DilutionFactor, firstNonEmptyRun(d.Well, "—"), firstNonEmptyRun(d.RangeFlag, "missing")))
					}
				}
				ui.Textf("未知样本 %s（%d 孔）· %s · 状态 %s · 明细：%s", u.SampleID, u.WellCount, rollupTxt, firstNonEmptyRun(u.RangeFlag, "ok"), strings.Join(dilParts, "; ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4), 0))
				continue
			}
			concTxt := "—"
			if u.UndilutedConc != nil {
				dilTxt := ""
				if u.DilutedConc != nil {
					dilTxt = fmt.Sprintf("实测 %.2f -> ", *u.DilutedConc)
				}
				concTxt = fmt.Sprintf("%s稀释 %g× 原液 %.2f %s", dilTxt, u.DilutionFactor, *u.UndilutedConc, unit)
			}
			ui.Textf("未知样本 %s（孔 %s · %d 孔）· %s · 状态 %s", u.SampleID, firstNonEmptyRun(u.Well, "—"), u.WellCount, concTxt, firstNonEmptyRun(u.RangeFlag, "ok")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Padding(float32(tok.Spacing4), 0))
		}
	})
}

func renderRunAnalysisRecordSummary(tok theme.Tokens, rec asterdoc.RunAnalysisRecord) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		if rec.Stale {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "分析结果已过期："+firstNonEmptyRun(rec.StaleReason, "数据集或排除孔已变更，请重新运行分析"), "", nil)
		}
		if rec.CCK8 != nil {
			var parts []string
			for _, g := range rec.CCK8.Groups {
				if g.Group == rec.CCK8.ControlGroup {
					parts = append(parts, fmt.Sprintf("对照组 %s 相对活性 %.1f%%", g.Group, g.RelativeActivity*100))
				} else {
					parts = append(parts, fmt.Sprintf("处理组 %s %.1f%%", g.Group, g.RelativeActivity*100))
				}
			}
			if len(parts) > 0 {
				ui.Text("CCK-8 相对活力："+strings.Join(parts, " / ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			}
			renderRunCCK8SummaryPills(tok, rec.CCK8)
		}
		if rec.StandardCurve != nil {
			renderRunStdCurveResultPanel(tok, rec.StandardCurve)
		}
	})
}

func distinctRunWells(rows []asterdoc.RunReadoutWellRow) int {
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Well != "" {
			seen[r.Well] = true
		}
	}
	return len(seen)
}

func (a *app) runInputSig(key, defaultVal string) *ui.Signal[string] {
	if a.runInputSigs == nil {
		a.runInputSigs = map[string]*ui.Signal[string]{}
	}
	if sig, ok := a.runInputSigs[key]; ok && sig != nil {
		return sig
	}
	sig := ui.NewSignal(defaultVal)
	a.runInputSigs[key] = sig
	return sig
}

func (a *app) loadRunsForDesign(relPath string) []*asterdoc.ScientificRun {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	designDocID := ""
	if a.docStore != nil {
		if ld, err := a.docStore.Open(relPath); err == nil && ld != nil {
			fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
			designDocID = strings.TrimSpace(fm.ID)
		}
	}
	runs, err := a.vault.ListRunsForDesignWithID(relPath, designDocID)
	if err != nil {
		return nil
	}
	return runs
}

func (a *app) activeRunForDesign(relPath string) *asterdoc.ScientificRun {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return nil
	}
	if a.activeRunByDoc == nil {
		a.activeRunByDoc = map[string]string{}
	}
	selected := strings.TrimSpace(a.activeRunByDoc[relPath])
	if selected == runPreviewSentinel {
		return nil
	}
	if selected != "" {
		run, err := a.vault.LoadRun(selected)
		if err == nil && run != nil {
			return run
		}
		a.activeRunByDoc[relPath] = ""
	}
	// Cold restart / fresh tab open: if this experiment has an active running Run on disk,
	// automatically restore it so the live timer and execution controls appear immediately.
	runs := a.loadRunsForDesign(relPath)
	for _, r := range runs {
		if r != nil && r.Status == asterdoc.RunStatusRunning {
			a.activeRunByDoc[relPath] = r.RunID
			return r
		}
	}
	return nil
}

func (a *app) selectedReviewRunForDesign(relPath string) *asterdoc.ScientificRun {
	runs := a.loadRunsForDesign(relPath)
	if len(runs) == 0 {
		return nil
	}
	if a.reviewRunByDoc != nil {
		if id := strings.TrimSpace(a.reviewRunByDoc[relPath]); id != "" {
			for _, r := range runs {
				if r != nil && r.RunID == id {
					return r
				}
			}
		}
	}
	return runs[0]
}

func (a *app) setRunError(relPath, msg string) {
	if a.runErrByDoc == nil {
		a.runErrByDoc = map[string]string{}
	}
	a.runErrByDoc[relPath] = strings.TrimSpace(msg)
}

func (a *app) rejectIfSealedForRun(relPath string) bool {
	if !a.isDocumentSealed(relPath) {
		return false
	}
	const msg = "该实验已封存锁定，无法修改或启动新执行"
	a.setRunError(relPath, msg)
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: msg})
	}
	a.invalidateUI()
	return true
}

func (a *app) syncDesignStageForRunLifecycle(relPath, fromStage, toStage string) {
	if a == nil || a.docStore == nil || strings.TrimSpace(relPath) == "" || strings.TrimSpace(toStage) == "" {
		return
	}
	if a.isDocumentSealed(relPath) {
		return
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil || ld == nil {
		return
	}
	fm, _, _ := asterdoc.ScanFrontmatter(ld.Source)
	curStage := strings.TrimSpace(fm.Stage)
	if curStage == "" {
		curStage = "planned"
	}
	if fromStage != "" && curStage != fromStage {
		return
	}
	if curStage == toStage {
		// Ensure disk matches memory even if a previous edit only mutated in-memory state.
		if a.vault != nil {
			if abs := a.vault.AbsPath(relPath); abs != "" {
				if raw, rErr := os.ReadFile(abs); rErr == nil && string(raw) != ld.Source {
					_ = asterdoc.WriteFileAtomic(abs, []byte(ld.Source))
				}
			}
		}
		return
	}
	nextSrc := asterdoc.SetFrontmatterMetadata(ld.Source, "", fm.ScheduledDate, toStage)
	if nextSrc == ld.Source {
		return
	}
	if err := a.commitDocumentEdit(relPath, nextSrc, false); err != nil {
		// Fallback to direct atomic write + in-memory sync if commitDocumentEdit failed.
		if a.vault != nil {
			if abs := a.vault.AbsPath(relPath); abs != "" {
				if wErr := asterdoc.WriteFileAtomic(abs, []byte(nextSrc)); wErr != nil {
					a.setRunError(relPath, fmt.Sprintf("同步实验阶段失败：%v", wErr))
					return
				}
			}
		}
		if err2 := ld.ApplyEdit(nextSrc); err2 != nil {
			return
		}
		if a.vault != nil {
			ld.NotifySaved(a.vault, false)
		}
		if a.vaultIndex != nil {
			a.vaultIndex.UpsertSource(relPath, ld.Source)
		}
		if a.liveEditorSynced != nil {
			a.liveEditorSynced[relPath] = strings.ReplaceAll(ld.Source, "\r\n", "\n")
		}
		a.lastCompanionKey = ""
		if a.vault != nil {
			a.refreshVaultTreeAndCalendar()
		}
	}
}

func (a *app) completeRunAndSyncStage(relPath string, run *asterdoc.ScientificRun) bool {
	if a.rejectIfSealedForRun(relPath) {
		return false
	}
	if run == nil || run.Status == asterdoc.RunStatusCompleted || run.Status == asterdoc.RunStatusTerminated {
		return false
	}
	if !allowRunLifecycleAction("complete:" + run.RunID) {
		return false
	}
	if err := asterdoc.CompleteRun(run, time.Now()); err != nil {
		a.setRunError(relPath, err.Error())
		a.invalidateUI()
		return false
	}
	if a.vault == nil || run == nil {
		return false
	}
	if err := a.vault.SaveRun(run); err != nil {
		a.setRunError(relPath, fmt.Sprintf("保存执行状态失败：%v", err))
		bumpRunConsoleRev(run.RunID)
		a.invalidateUI()
		return false
	}
	// Transition planned or in_progress designs to completed and persist to disk.
	a.syncDesignStageForRunLifecycle(relPath, "", "completed")
	if a.vault != nil {
		a.refreshVaultTreeAndCalendar()
	}
	a.setRunError(relPath, "")
	bumpRunConsoleRev(run.RunID)
	a.invalidateUI()
	return true
}

func (a *app) startNewRunForDesign(relPath, curSource string) {
	if a.vault == nil || strings.TrimSpace(relPath) == "" {
		return
	}
	if a.isDocumentSealed(relPath) {
		const msg = "该实验已封存锁定，无法启动新执行"
		a.setRunError(relPath, msg)
		if a.shell != nil {
			a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: msg})
		}
		a.invalidateUI()
		return
	}
	if strings.TrimSpace(curSource) == "" {
		a.setRunError(relPath, "实验设计正文为空，无法开始执行")
		a.invalidateUI()
		return
	}
	actionKey := "start:" + normalizeVaultRelPath(relPath)
	if !allowRunLifecycleAction(actionKey) {
		return
	}
	stagedSource := curSource
	stageTransitioned := false
	if strings.TrimSpace(curSource) != "" {
		fm, _, _ := asterdoc.ScanFrontmatter(curSource)
		curStage := strings.TrimSpace(fm.Stage)
		if curStage != "in_progress" && curStage != "completed" {
			nextSrc := asterdoc.SetFrontmatterMetadata(curSource, "", fm.ScheduledDate, "in_progress")
			if nextSrc != curSource {
				stagedSource = nextSrc
				stageTransitioned = true
			}
		}
	}
	if stageTransitioned {
		if err := a.commitDocumentEdit(relPath, stagedSource, false); err != nil && a.docStore != nil {
			if ld, openErr := a.docStore.Open(relPath); openErr == nil && ld != nil {
				_ = ld.ApplyEdit(stagedSource)
			}
		}
		if a.docStore != nil {
			if ld, openErr := a.docStore.Open(relPath); openErr == nil && ld != nil && strings.TrimSpace(ld.Source) != "" {
				stagedSource = ld.Source
			}
		}
	}
	nextNum := a.vault.NextRunNumber(relPath)
	run, err := asterdoc.StartScientificRun(relPath, stagedSource, nextNum, time.Now())
	if err != nil {
		clearRunLifecycleActionCooldown(actionKey)
		a.setRunError(relPath, err.Error())
		a.invalidateUI()
		return
	}
	if hm := a.historyManager(); hm != nil {
		_, _ = hm.SavePinnedPlanSnapshot([]byte(stagedSource))
	}
	if err := a.vault.SaveRun(run); err != nil {
		a.setRunError(relPath, fmt.Sprintf("保存第 %d 次执行失败：%v", run.RunNumber, err))
		a.invalidateUI()
		return
	}
	if a.activeRunByDoc == nil {
		a.activeRunByDoc = map[string]string{}
	}
	if a.reviewRunByDoc == nil {
		a.reviewRunByDoc = map[string]string{}
	}
	a.activeRunByDoc[relPath] = run.RunID
	a.reviewRunByDoc[relPath] = run.RunID
	a.setRunError(relPath, "")
	a.invalidateUI()
}

type runDeviationFeedback struct {
	isErr bool
	msg   string
}

var (
	runNoteDraftByKey         = map[string]string{}
	runDeviationFeedbackByKey = map[string]runDeviationFeedback{}
)

func (a *app) saveUpdatedRun(relPath string, run *asterdoc.ScientificRun) bool {
	if a.vault == nil || run == nil {
		return false
	}
	if a.rejectIfSealedForRun(relPath) {
		return false
	}
	if err := a.vault.SaveRun(run); err != nil {
		a.setRunError(relPath, fmt.Sprintf("保存执行状态失败：%v", err))
		bumpRunConsoleRev(run.RunID)
		a.invalidateUI()
		return false
	}
	a.setRunError(relPath, "")
	bumpRunConsoleRev(run.RunID)
	a.invalidateUI()
	return true
}

// applyRunLifecycleTransition persists run state and atomically converges the linked
// design document's frontmatter stage + home/calendar projections (FS-2026-009 §3.2).
func (a *app) applyRunLifecycleTransition(relPath string, run *asterdoc.ScientificRun, toStage string) bool {
	if !a.saveUpdatedRun(relPath, run) {
		return false
	}
	if strings.TrimSpace(toStage) != "" {
		a.syncDesignStageForRunLifecycle(relPath, "", toStage)
		if a.vault != nil {
			a.refreshVaultTreeAndCalendar()
		}
	}
	return true
}

// runTimeDelta quantifies planned-vs-actual timer duration deviation (Δt) in Chinese.
type runTimeDelta struct {
	PlannedSec int
	ActualSec  int
	DeltaSec   int
	DeltaPct   float64
	Overtime   bool
	Label      string
}

func computeRunTimeDelta(tr *asterdoc.RunTimerRecord) (runTimeDelta, bool) {
	if tr == nil || tr.PlannedSec <= 0 || tr.ActualSec == nil {
		return runTimeDelta{}, false
	}
	actual := *tr.ActualSec
	delta := actual - tr.PlannedSec
	pct := float64(delta) / float64(tr.PlannedSec) * 100.0
	lbl := "按计划耗时"
	if delta != 0 {
		sign := "+"
		absDelta := delta
		if delta < 0 {
			sign = "-"
			absDelta = -delta
		}
		lbl = fmt.Sprintf("Δ %s%s (%+.0f%%)", sign, asterdoc.FormatTimerPlannedLabel(absDelta), pct)
	}
	return runTimeDelta{
		PlannedSec: tr.PlannedSec,
		ActualSec:  actual,
		DeltaSec:   delta,
		DeltaPct:   pct,
		Overtime:   delta > 0,
		Label:      lbl,
	}, true
}

func isAdHocRunOperation(op asterdoc.RunOperationRecord) bool {
	if strings.EqualFold(strings.TrimSpace(op.Kind), "adhoc") {
		return true
	}
	if op.ActualInputs != nil {
		if flag, ok := op.ActualInputs["adHoc"].(bool); ok && flag {
			return true
		}
	}
	return false
}

// addAdHocRunOperation inserts a temporary bench step into run without mutating
// FrozenDesignSource or DesignSnapshotSHA (FS-2026-009 D3).
func addAdHocRunOperation(run *asterdoc.ScientificRun, afterOpID, title, actionKind string, plannedSec int, now time.Time) (*asterdoc.RunOperationRecord, error) {
	if run == nil {
		return nil, fmt.Errorf("执行记录为空")
	}
	if run.Status != asterdoc.RunStatusRunning && run.Status != asterdoc.RunStatusPaused {
		return nil, fmt.Errorf("仅进行中或已暂停的执行可添加临时步骤")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("请填写临时步骤名称")
	}
	if actionKind != "wait" {
		actionKind = "hands_on"
	}
	if plannedSec < 0 {
		plannedSec = 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	adHocIdx := 1
	var dayOffset *int
	insertAt := len(run.Operations)
	for i := range run.Operations {
		if isAdHocRunOperation(run.Operations[i]) {
			adHocIdx++
		}
		if afterOpID != "" && run.Operations[i].OperationID == afterOpID {
			insertAt = i + 1
			if run.Operations[i].DayOffset != nil {
				d := *run.Operations[i].DayOffset
				dayOffset = &d
			}
		}
	}
	opID := fmt.Sprintf("adhoc-%d-%d", now.UnixNano(), adHocIdx)
	rec := asterdoc.RunOperationRecord{
		OperationID:  opID,
		ModuleID:     opID,
		Title:        title,
		Kind:         "adhoc",
		StepNumber:   "+临时",
		DayOffset:    dayOffset,
		Status:       asterdoc.RunOpPending,
		ActualInputs: map[string]any{"adHoc": true},
	}
	if actionKind == "wait" || plannedSec > 0 {
		rec.Timer = &asterdoc.RunTimerRecord{
			PlannedSec: plannedSec,
			ActionKind: actionKind,
			Status:     "idle",
		}
	}
	ops := make([]asterdoc.RunOperationRecord, 0, len(run.Operations)+1)
	ops = append(ops, run.Operations[:insertAt]...)
	ops = append(ops, rec)
	ops = append(ops, run.Operations[insertAt:]...)
	run.Operations = ops
	run.Deviations = append(run.Deviations, asterdoc.RunDeviationRecord{
		ID:          fmt.Sprintf("dev-adhoc-%d", now.UnixNano()),
		OperationID: opID,
		Kind:        "adhoc_added",
		Content:     fmt.Sprintf("临时加步：%s", title),
		RecordedAt:  now,
	})
	run.Revision++
	run.UpdatedAt = now
	return &run.Operations[insertAt], nil
}

func verifyRunSnapshotIntact(run *asterdoc.ScientificRun) bool {
	if run == nil {
		return false
	}
	if strings.TrimSpace(run.FrozenDesignSource) == "" || strings.TrimSpace(run.DesignSnapshotSHA) == "" {
		return true
	}
	return asterdoc.SourceSHA256Hex(run.FrozenDesignSource) == run.DesignSnapshotSHA
}

type runConvergenceSummary struct {
	CompletedCount int
	SkippedCount   int
	AdHocCount     int
	DeviationCount int
	OvertimeCount  int
	TotalDeltaSec  int
	SnapshotIntact bool
	DesignDiverged bool
	HeadlineZH     string
}

func computeRunConvergenceSummary(run *asterdoc.ScientificRun, currentDesignSource string) runConvergenceSummary {
	if run == nil {
		return runConvergenceSummary{}
	}
	sum := runConvergenceSummary{
		DeviationCount: len(run.Deviations),
		SnapshotIntact: verifyRunSnapshotIntact(run),
		DesignDiverged: asterdoc.DesignSourceDiverged(run, currentDesignSource),
	}
	for i := range run.Operations {
		op := run.Operations[i]
		if isAdHocRunOperation(op) {
			sum.AdHocCount++
		}
		switch asterdoc.EffectiveRunOperationStatus(op) {
		case asterdoc.RunOpCompleted:
			sum.CompletedCount++
		case asterdoc.RunOpSkipped:
			sum.SkippedCount++
		}
		if td, ok := computeRunTimeDelta(op.Timer); ok {
			sum.TotalDeltaSec += td.DeltaSec
			if td.Overtime {
				sum.OvertimeCount++
			}
		}
	}
	parts := []string{fmt.Sprintf("已完成 %d", sum.CompletedCount)}
	if sum.SkippedCount > 0 {
		parts = append(parts, fmt.Sprintf("跳过 %d", sum.SkippedCount))
	}
	if sum.AdHocCount > 0 {
		parts = append(parts, fmt.Sprintf("临时加步 %d", sum.AdHocCount))
	}
	if sum.DeviationCount > 0 {
		parts = append(parts, fmt.Sprintf("偏离 %d", sum.DeviationCount))
	}
	sum.HeadlineZH = strings.Join(parts, " · ")
	return sum
}

func (a *app) recordRunDeviation(relPath string, run *asterdoc.ScientificRun, opID, kind string, noteSig *ui.Signal[string], draftKey, feedbackKey string) bool {
	if run == nil {
		return false
	}
	if a.rejectIfSealedForRun(relPath) {
		return false
	}
	txt := ""
	if noteSig != nil {
		txt = strings.TrimSpace(noteSig.Peek())
	}
	if txt == "" && draftKey != "" {
		txt = strings.TrimSpace(runNoteDraftByKey[draftKey])
	}
	if txt == "" {
		msg := "请先输入偏离说明内容"
		if kind == "observation" {
			msg = "请先输入现场观察内容"
		}
		a.setRunError(relPath, msg)
		if feedbackKey != "" {
			runDeviationFeedbackByKey[feedbackKey] = runDeviationFeedback{isErr: true, msg: msg}
		}
		bumpRunConsoleRev(run.RunID)
		a.invalidateUI()
		return false
	}
	prevLen := len(run.Deviations)
	if err := asterdoc.AppendRunDeviation(run, opID, kind, txt, time.Now()); err != nil {
		msg := err.Error()
		a.setRunError(relPath, msg)
		if feedbackKey != "" {
			runDeviationFeedbackByKey[feedbackKey] = runDeviationFeedback{isErr: true, msg: msg}
		}
		bumpRunConsoleRev(run.RunID)
		a.invalidateUI()
		return false
	}
	if !a.saveUpdatedRun(relPath, run) {
		run.Deviations = run.Deviations[:prevLen]
		msg := "保存失败，请重试"
		if a.runErrByDoc != nil && strings.TrimSpace(a.runErrByDoc[relPath]) != "" {
			msg = strings.TrimSpace(a.runErrByDoc[relPath])
		}
		if feedbackKey != "" {
			runDeviationFeedbackByKey[feedbackKey] = runDeviationFeedback{isErr: true, msg: msg}
		}
		bumpRunConsoleRev(run.RunID)
		a.invalidateUI()
		return false
	}
	if noteSig != nil {
		noteSig.Set("")
	}
	if draftKey != "" {
		delete(runNoteDraftByKey, draftKey)
	}
	okMsg := "已记录偏离"
	if kind == "observation" {
		okMsg = "已记录现场观察"
	}
	if feedbackKey != "" {
		runDeviationFeedbackByKey[feedbackKey] = runDeviationFeedback{isErr: false, msg: okMsg}
	}
	if a.shell != nil {
		a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: okMsg})
	}
	if runHeatmapMobile() {
		mygo.Haptics.Success()
	}
	bumpRunConsoleRev(run.RunID)
	a.invalidateUI()
	return true
}

func (a *app) renderModeLabRunStrip(relPath, curSource string, runs []*asterdoc.ScientificRun, activeRun *asterdoc.ScientificRun) {
	// Active runs render a single consolidated slim bar inside renderScientificRunConsoleInner.
	if activeRun != nil {
		return
	}
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			strip := ui.Column().Key("lab-run-strip:"+relPath).Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), 0),
				style.Gap(float32(tok.Spacing4)),
			)
			strip.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					docCompleted := false
					if len(runs) == 0 {
						if env, err := asterdoc.ParseEnvelope(curSource); err == nil && strings.EqualFold(strings.TrimSpace(env.Frontmatter.Stage), "completed") {
							docCompleted = true
						}
					}
					if len(runs) == 0 {
						if docCompleted {
							ui.Text("实验已完成").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.SuccessText))
						} else {
							ui.Text("尚未启动执行").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
						}
					} else {
						var runOpts []runSegOption
						for _, r := range runs {
							runOpts = append(runOpts, runSegOption{
								ID:    r.RunID,
								Label: fmt.Sprintf("第 %d 次执行 · %s", r.RunNumber, runStatusShortLabel(r.Status)),
							})
						}
						renderRunSegmentedTrack(tok, "lab-run-seg:"+relPath, runOpts, "", func(runID string) {
							if a.activeRunByDoc == nil {
								a.activeRunByDoc = map[string]string{}
							}
							a.activeRunByDoc[relPath] = runID
							a.setRunError(relPath, "")
							a.invalidateUI()
						})
					}
					ui.Spacer()
					if a.isDocumentSealed(relPath) {
						ui.Text("已封存只读").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					} else {
						startLabel := "开始执行"
						btnVariant := components.ButtonPrimary
						if len(runs) > 0 {
							startLabel = "启动新执行"
						} else if docCompleted {
							startLabel = "重新执行"
							btnVariant = components.ButtonSecondary
						}
						startBtn := components.Button(startLabel, btnVariant)
						theme.ApplyTactilePress(startBtn)
						startBtn.OnClick(func() {
							a.startNewRunForDesign(relPath, curSource)
						})
					}
				})
				if a.runErrByDoc != nil {
					if stripErr := strings.TrimSpace(a.runErrByDoc[relPath]); stripErr != "" {
						kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, stripErr, "", nil)
					}
				}
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		})
	})
}

func (a *app) renderScientificRunConsole(relPath, currentDesignSource string, run *asterdoc.ScientificRun, setTabMode func(shell.ViewMode)) {
	if run == nil {
		return
	}
	revSig := getRunConsoleRev(run.RunID)
	ui.DynamicOn(revSig.Get, func(rev uint64) {
		a.renderScientificRunConsoleInner(relPath, currentDesignSource, run, rev, setTabMode)
	})
}

func (a *app) renderScientificRunConsoleInner(relPath, currentDesignSource string, run *asterdoc.ScientificRun, rev uint64, setTabMode func(shell.ViewMode)) {
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	errMsg := ""
	if a.runErrByDoc != nil {
		errMsg = strings.TrimSpace(a.runErrByDoc[relPath])
	}

	provOpenSig := a.runInputSig("prov-open:"+run.RunID, "0")
	termOpenSig := a.runInputSig("term-open:"+run.RunID, "0")
	adhocOpenSig := a.runInputSig("adhoc-open:"+run.RunID, "0")

	allOpsFinished := len(run.Operations) > 0
	for i := range run.Operations {
		if eff := asterdoc.EffectiveRunOperationStatus(run.Operations[i]); eff != asterdoc.RunOpCompleted && eff != asterdoc.RunOpSkipped {
			allOpsFinished = false
			break
		}
	}

	frozenSource := firstNonEmptyRun(run.FrozenDesignSource, currentDesignSource)
	frozenDoc, _ := asterdoc.Parse(frozenSource)
	mobileRun := runHeatmapMobile()
	unfinishedCount := 0
	for i := range run.Operations {
		if eff := asterdoc.EffectiveRunOperationStatus(run.Operations[i]); eff != asterdoc.RunOpCompleted && eff != asterdoc.RunOpSkipped {
			unfinishedCount++
		}
	}
	var currentActiveOp *asterdoc.RunOperationRecord
	for i := range run.Operations {
		if run.Operations[i].OperationID == run.ActiveOperationID {
			currentActiveOp = &run.Operations[i]
			break
		}
	}
	if currentActiveOp == nil && len(run.Operations) > 0 {
		currentActiveOp = &run.Operations[0]
	}
	isFinalActiveOp := allOpsFinished || (currentActiveOp != nil && asterdoc.EffectiveRunOperationStatus(*currentActiveOp) != asterdoc.RunOpCompleted && currentActiveOp.Status != asterdoc.RunOpSkipped && unfinishedCount <= 1)
	bottomOwnsCompleteCTA := mobileRun && len(run.Operations) > 0 && isFinalActiveOp && run.Status == asterdoc.RunStatusRunning

	var otherRunningTimer *asterdoc.RunOperationRecord
	anyRunningTimer := false
	if run.Status == asterdoc.RunStatusRunning {
		for i := range run.Operations {
			cand := &run.Operations[i]
			if cand.Timer != nil && cand.Timer.Status == "running" {
				anyRunningTimer = true
				if otherRunningTimer == nil && cand.OperationID != run.ActiveOperationID {
					otherRunningTimer = cand
				}
			}
		}
	}
	var liveTickSig *ui.Signal[time.Time]
	if anyRunningTimer {
		liveTickSig = ui.NewSignal(time.Now())
		stopped := false
		tickCtx := ui.Current()
		ui.OnCleanup(func() { stopped = true })
		var scheduleTick func()
		scheduleTick = func() {
			if stopped || run.Status != asterdoc.RunStatusRunning || tickCtx == nil {
				return
			}
			tickCtx.After(time.Second, func() {
				if stopped || run.Status != asterdoc.RunStatusRunning {
					return
				}
				stillRunning := false
				for i := range run.Operations {
					if tr := run.Operations[i].Timer; tr != nil && tr.Status == "running" {
						stillRunning = true
						break
					}
				}
				if !stillRunning {
					stopped = true
					return
				}
				liveTickSig.Set(time.Now())
				scheduleTick()
			})
		}
		scheduleTick()
	}

	syncDayFilterForOp := func(targetOpID string) {
		daySig, exists := a.runInputSigs["run-day-filter:"+run.RunID]
		if !exists || daySig == nil || strings.TrimSpace(daySig.Peek()) == "all" {
			return
		}
		for i := range run.Operations {
			if run.Operations[i].OperationID == targetOpID && run.Operations[i].DayOffset != nil {
				daySig.Set(strconv.Itoa(*run.Operations[i].DayOffset))
				return
			}
		}
	}

	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			console := ui.Column().Key(fmt.Sprintf("run-console:%s:%d:%s", run.RunID, rev, run.ActiveOperationID)).Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), 0),
				style.Background(tok.Canvas),
				style.Gap(float32(tok.Spacing8)),
			)
			console.Children(func() {
				// 1. Single Slim Run Bar (~44px): consolidates Run switcher, single status pill, resume line & calm actions.
				allRuns := a.loadRunsForDesign(relPath)
				ui.Row().Key("run-slim-bar:"+run.RunID).Style(
					style.Width(style.Fill),
					style.MinHeight(float32(tok.Spacing32)),
					style.Wrap(true),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						if len(allRuns) >= 2 {
							switchBtn := components.ButtonWith(fmt.Sprintf("第 %d 次执行", run.RunNumber), components.ButtonOptions{
								Variant:      components.ButtonGhost,
								TrailingIcon: lucide.ChevronDown(),
							}).Key("run-switcher-btn:" + run.RunID).Label("切换执行记录")
							kit.PopoverMenuButton(switchBtn, func(m *ui.Menu) {
								for _, cand := range allRuns {
									cand := cand
									lbl := fmt.Sprintf("第 %d 次执行 · %s", cand.RunNumber, runStatusShortLabel(cand.Status))
									if cand.RunID == run.RunID {
										lbl = "✓ " + lbl
									}
									m.Item(lbl).OnClick(func() {
										if a.activeRunByDoc == nil {
											a.activeRunByDoc = map[string]string{}
										}
										a.activeRunByDoc[relPath] = cand.RunID
										a.setRunError(relPath, "")
										a.invalidateUI()
									})
								}
							})
						} else {
							ui.Textf("第 %d 次执行", run.RunNumber).Style(
								style.FontSize(float32(tok.TextData)),
								style.FontWeight(style.Semibold),
								style.FontFeatures("tnum"),
								style.TextColor(tok.Text),
								style.SingleLine(true),
							)
						}
						kit.Badge(runStatusShortLabel(run.Status), runStatusBadgeTone(run.Status))
						if runDesignDiverged(run, currentDesignSource) {
							ui.Text("设计已更新 · 沿用锁定基准").Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.WarningText),
								style.SingleLine(true),
							)
						} else if !mobileRun {
							resume := asterdoc.BuildRunResumeSummary(run, time.Now())
							if s := strings.TrimSpace(resume.SummaryText); s != "" {
								ui.Text(s).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.FontFeatures("tnum"),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
								)
							}
						}
					})

					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
						if a.isDocumentSealed(relPath) {
							ui.Text("已封存只读").Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						} else {
							switch run.Status {
							case asterdoc.RunStatusRunning:
								components.Button("暂停", components.ButtonGhost).OnClick(func() {
									if a.rejectIfSealedForRun(relPath) {
										return
									}
									clearRunOpAdvanceCooldown(run.RunID)
									if err := asterdoc.PauseRun(run, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.saveUpdatedRun(relPath, run)
								})
								if !bottomOwnsCompleteCTA {
									completeRunVariant := components.ButtonSecondary
									if allOpsFinished || len(run.Operations) == 0 {
										completeRunVariant = components.ButtonPrimary
									}
									components.Button("完成执行", completeRunVariant).OnClick(func() {
										a.completeRunAndSyncStage(relPath, run)
									})
								}
							case asterdoc.RunStatusPaused:
								components.Button("恢复执行", components.ButtonPrimary).OnClick(func() {
									if a.rejectIfSealedForRun(relPath) {
										return
									}
									clearRunOpAdvanceCooldown(run.RunID)
									if err := asterdoc.ResumeRun(run, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.saveUpdatedRun(relPath, run)
								})
								components.Button("完成执行", components.ButtonSecondary).OnClick(func() {
									a.completeRunAndSyncStage(relPath, run)
								})
							case asterdoc.RunStatusCompleted, asterdoc.RunStatusTerminated:
								components.Button("重新开启", components.ButtonSecondary).OnClick(func() {
									if a.rejectIfSealedForRun(relPath) {
										return
									}
									if err := asterdoc.ReopenRun(run, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.applyRunLifecycleTransition(relPath, run, "in_progress")
								})
							}
						}
						moreBtn := ui.ButtonBase().
							Key("run-more-menu:"+run.RunID).
							Label("更多操作").
							Tooltip("更多操作").
							Style(
								style.Width(float32(tok.Spacing24)),
								style.Height(float32(tok.Spacing24)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(style.Transparent),
								style.BorderWidth(0),
								style.Align(style.Center),
								style.Justify(style.Center),
								style.Cursor(style.CursorPointer),
								style.Hover(style.Background(tok.GhostHover)),
							)
						moreBtn.Children(func() {
							kit.IconBox(tok, lucide.Ellipsis(), tok.TextMuted)
						})
						theme.ApplyTactilePress(moreBtn)
						kit.PopoverMenuButton(moreBtn, func(m *ui.Menu) {
							if !a.isDocumentSealed(relPath) {
								m.Item("启动新执行").OnClick(func() {
									a.startNewRunForDesign(relPath, currentDesignSource)
								})
							}
							provItemLabel := "溯源与基准快照详情"
							if provOpenSig.Peek() == "1" {
								provItemLabel = "收起基准快照详情"
							}
							m.Item(provItemLabel).OnClick(func() {
								if provOpenSig.Peek() == "1" {
									provOpenSig.Set("0")
								} else {
									provOpenSig.Set("1")
								}
								a.invalidateUI()
							})
							m.Item("返回文档预览").OnClick(func() {
								if a.activeRunByDoc == nil {
									a.activeRunByDoc = map[string]string{}
								}
								a.activeRunByDoc[relPath] = runPreviewSentinel
								a.setRunError(relPath, "")
								a.invalidateUI()
							})
							if !a.isDocumentSealed(relPath) && (run.Status == asterdoc.RunStatusRunning || run.Status == asterdoc.RunStatusPaused) {
								adhocLbl := "+ 临时加步…"
								if adhocOpenSig.Peek() == "1" {
									adhocLbl = "收起临时加步"
								}
								m.Item(adhocLbl).OnClick(func() {
									if adhocOpenSig.Peek() == "1" {
										adhocOpenSig.Set("0")
									} else {
										adhocOpenSig.Set("1")
									}
									a.invalidateUI()
								})
								m.Separator()
								m.Item("提前终止本次执行…").OnClick(func() {
									if termOpenSig.Peek() == "1" {
										termOpenSig.Set("0")
									} else {
										termOpenSig.Set("1")
									}
									a.invalidateUI()
								})
							}
						})
					})
				})

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				// Pinned slim 32px active-timer bar when a timer is running on another operation
				if otherRunningTimer != nil && otherRunningTimer.Timer != nil {
					rt := otherRunningTimer
					pinBtn := ui.ButtonBase().Key("run-pinned-timer:"+run.RunID+":"+rt.OperationID).Label("跳转到运行中计时器 " + rt.Title).Style(
						style.Width(style.Fill),
						style.Height(float32(tok.Spacing32)),
						style.Padding(0, float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.AccentSoftBg),
						style.BorderWidth(0),
						style.Align(style.Center),
						style.Justify(style.SpaceBetween),
						style.Cursor(style.CursorPointer),
					)
					theme.ApplyTactilePress(pinBtn)
					pinBtn.Children(func() {
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
							ui.Text("计时中："+rt.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
						})
						ui.Dynamic(func() {
							nowTick := time.Now()
							if liveTickSig != nil {
								nowTick = liveTickSig.Get()
							}
							elapsed := asterdoc.RunTimerElapsedSec(rt.Timer, nowTick)
							clockTxt, over := formatRunTimerClockText(rt.Timer, elapsed)
							clockCol := tok.Accent
							if over {
								clockCol = tok.WarningText
							}
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true)).Children(func() {
								ui.Text(clockTxt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(clockCol), style.SingleLine(true))
								ui.Text("切换").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true))
							})
						})
					})
					pinBtn.OnClick(func() {
						run.ActiveOperationID = rt.OperationID
						syncDayFilterForOp(rt.OperationID)
						bumpRunConsoleRev(run.RunID)
						if !a.saveUpdatedRun(relPath, run) {
							a.invalidateUI()
						}
					})
				}

				ui.Show(func() bool { return provOpenSig.Get() == "1" }, func() {
					provRow := ui.Row().Key("run-prov:"+run.RunID).Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Align(style.Center),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Elevated),
						style.Gap(float32(tok.Spacing12)),
						theme.AccordionTransition(),
					)
					provRow.Children(func() {
						ui.Icon(lucide.Lock()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
						ui.Text("已锁定基准").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
						ui.Textf("实例 %s", run.RunID).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						ui.Textf("快照 %s", run.DesignSnapshotSHA).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				})

				if errMsg != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, errMsg, "", nil)
				}

				if run.Status == asterdoc.RunStatusPaused {
					kit.InlineBanner(tok, lucide.CirclePause(), kit.BannerWarning, "已暂停：在点击「恢复执行」前，操作完成与数值录入已锁定。", "", nil)
				}

				if run.Status == asterdoc.RunStatusTerminated {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "终止原因："+firstNonEmptyRun(run.TerminationReason, "未记录"), "", nil)
				}

				ui.Show(func() bool {
					return (run.Status == asterdoc.RunStatusRunning || run.Status == asterdoc.RunStatusPaused) && termOpenSig.Get() == "1"
				}, func() {
					termSig := a.runInputSig("terminate-reason:"+run.RunID, "")
					ui.Row().Key("run-term-panel:"+run.RunID).Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Align(style.End),
						style.Padding(float32(tok.Spacing12)),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Elevated),
						style.Gap(float32(tok.Spacing8)),
						theme.AccordionTransition(),
					).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("终止原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ti := ui.TextInputBase(termSig).Placeholder("请填写提前终止原因").Key("run-term-reason:" + run.RunID).Label("终止原因")
							styleRunRecessedInput(tok, ti)
						})
						components.Button("确认提前终止", components.ButtonSecondary).OnClick(func() {
							if a.rejectIfSealedForRun(relPath) {
								return
							}
							if err := asterdoc.TerminateRun(run, strings.TrimSpace(termSig.Peek()), time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.applyRunLifecycleTransition(relPath, run, "terminated")
						})
					})
				})

				ui.Show(func() bool {
					return (run.Status == asterdoc.RunStatusRunning || run.Status == asterdoc.RunStatusPaused) && adhocOpenSig.Get() == "1"
				}, func() {
					adTitleSig := a.runInputSig("adhoc-title:"+run.RunID, "")
					adKindSig := a.runInputSig("adhoc-kind:"+run.RunID, "hands_on")
					adMinSig := a.runInputSig("adhoc-min:"+run.RunID, "")
					ui.Row().Key("run-adhoc-panel:"+run.RunID).Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Align(style.End),
						style.Padding(float32(tok.Spacing12)),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Elevated),
						style.Gap(float32(tok.Spacing8)),
						theme.AccordionTransition(),
					).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("临时步骤名称").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ti := ui.TextInputBase(adTitleSig).Placeholder("如 补离心 5 分钟").Key("run-adhoc-title:" + run.RunID).Label("临时步骤名称")
							styleRunRecessedInput(tok, ti)
						})
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.4), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("计划耗时 (分钟)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ti := ui.TextInputBase(adMinSig).Placeholder("可选").Key("run-adhoc-min:" + run.RunID).Label("计划耗时 (分钟)")
							styleRunRecessedInput(tok, ti)
						})
						ui.Dynamic(func() {
							renderRunSegmentedTrack(tok, "run-adhoc-kind:"+run.RunID, []runSegOption{
								{ID: "hands_on", Label: "人工操作"},
								{ID: "wait", Label: "等待"},
							}, adKindSig.Get(), func(k string) {
								adKindSig.Set(k)
							})
						})
						components.Button("插入临时步骤", components.ButtonPrimary).OnClick(func() {
							if a.rejectIfSealedForRun(relPath) {
								return
							}
							plannedSec := 0
							if raw := strings.TrimSpace(adMinSig.Peek()); raw != "" {
								if mins, err := strconv.Atoi(raw); err == nil && mins > 0 {
									plannedSec = mins * 60
								} else {
									a.setRunError(relPath, "计划耗时 (分钟) 必须为正整数")
									a.invalidateUI()
									return
								}
							}
							added, err := addAdHocRunOperation(run, run.ActiveOperationID, adTitleSig.Peek(), adKindSig.Peek(), plannedSec, time.Now())
							if err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							run.ActiveOperationID = added.OperationID
							adTitleSig.Set("")
							adMinSig.Set("")
							adhocOpenSig.Set("0")
							a.saveUpdatedRun(relPath, run)
						})
					})
				})

				// 2. Collapsible design quick-reference strip (checklist + groups, default collapsed)
				a.renderRunDesignQuickRefStrip(tok, run, frozenDoc)

				// 2b. Operation Stepper (or free-form bench observation composer for prose / custom experiments)
				if len(run.Operations) == 0 {
					draftKey := "blank-run-note:" + run.RunID
					fbKey := "blank-run-fb:" + run.RunID
					noteSig := a.runInputSig(draftKey, runNoteDraftByKey[draftKey])
					btnMinH := float32(tok.Spacing32 + tok.Spacing12)
					ui.Column().Key("blank-run-notes-card:"+run.RunID).Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing12)),
						style.Radius(float32(tok.PanelRadius)),
						style.Background(tok.Elevated),
						style.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("现场观察与执行记录").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
						})
						if run.Status == asterdoc.RunStatusRunning {
							ta := ui.TextAreaBase(noteSig).Placeholder("记录本次执行的现场观察、操作备注或条件偏离…").Key("blank-run-note-input:" + run.RunID).Label("现场观察与执行记录")
							styleRunRecessedInput(tok, ta, style.Height(float32(tok.Spacing48)*2))
							ta.OnChange(func() {
								cur := noteSig.Peek()
								runNoteDraftByKey[draftKey] = cur
								if strings.TrimSpace(cur) != "" {
									if fb, ok := runDeviationFeedbackByKey[fbKey]; ok && fb.isErr {
										delete(runDeviationFeedbackByKey, fbKey)
										a.setRunError(relPath, "")
										bumpRunConsoleRev(run.RunID)
										a.invalidateUI()
									}
								}
							})
							ta.OnFocus(func(focused bool) {
								if !focused {
									runNoteDraftByKey[draftKey] = noteSig.Peek()
								}
							})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								obsBtn := components.Button("记录现场观察", components.ButtonSecondary).Key("blank-run-submit-obs:" + run.RunID).Style(style.MinHeight(btnMinH))
								if mobileRun {
									obsBtn.Style(style.Grow(1), style.MinWidth(0))
								}
								theme.ApplyTactilePress(obsBtn)
								obsBtn.OnClick(func() {
									a.recordRunDeviation(relPath, run, "", "observation", noteSig, draftKey, fbKey)
								})
								devBtn := components.Button("记录偏离说明", components.ButtonSecondary).Key("blank-run-submit-dev:" + run.RunID).Style(style.MinHeight(btnMinH))
								if mobileRun {
									devBtn.Style(style.Grow(1), style.MinWidth(0))
								}
								theme.ApplyTactilePress(devBtn)
								devBtn.OnClick(func() {
									a.recordRunDeviation(relPath, run, "", "deviation", noteSig, draftKey, fbKey)
								})
							})
							if fb, ok := runDeviationFeedbackByKey[fbKey]; ok && fb.msg != "" {
								tone := kit.BannerSuccess
								icon := lucide.Check()
								if fb.isErr {
									tone = kit.BannerDanger
									icon = lucide.TriangleAlert()
								}
								kit.InlineBanner(tok, icon, tone, fb.msg, "", nil)
							}
						}
						renderRunDeviationsSection(tok, run.Deviations)
					})
					return
				}

				var activeOp *asterdoc.RunOperationRecord
				for i := range run.Operations {
					if run.Operations[i].OperationID == run.ActiveOperationID {
						activeOp = &run.Operations[i]
						break
					}
				}
				if activeOp == nil {
					activeOp = &run.Operations[0]
					run.ActiveOperationID = activeOp.OperationID
				}

				if mobileRun {
					a.renderMobilePocketBenchNav(tok, relPath, run, activeOp)
					renderMobileGroupSummaryStrip(tok, run.RunID, frozenDoc)
				} else {
					a.renderRunStepGroupedSelector(tok, relPath, run, activeOp)
				}

				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

				// 3. Active Operation Detail Card
				activeProj := asterdoc.ProjectRunOperation(*activeOp)
				effActiveSt := asterdoc.EffectiveRunOperationStatus(*activeOp)
				opDisplayHdr := formatRunStepHeader(activeOp.StepNumber, firstNonEmptyRun(activeOp.Title, activeOp.StepTitle))
				ui.Row().Key("run-op-detail:"+activeOp.OperationID).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(opDisplayHdr).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
					kit.Badge(runOpStatusLabel(effActiveSt), runOpStatusTone(effActiveSt))
					if activeOp.ContainerTitle != "" {
						kit.Badge("容器 "+activeOp.ContainerTitle, components.BadgeNeutral)
					} else if activeOp.ContainerID != "" {
						kit.Badge("容器 "+runReviewPlateLabel(frozenDoc, activeOp.ContainerID), components.BadgeNeutral)
					}
					ui.Spacer()
					headerBadge := formatRunBadgeHuman(activeProj.TargetBadge)
					if headerBadge != "" {
						if activeProj.UnitLabel == "孔" {
							headerBadge = "目标 " + headerBadge
						}
						ui.Text(headerBadge).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
				})

				if activeOp.Status == asterdoc.RunOpBlocked && strings.TrimSpace(activeOp.BlockReason) != "" {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "操作前置阻塞："+activeOp.BlockReason, "", nil)
				}

				stepExclude := make([]string, 0, len(activeOp.CheckItems)+4)
				for _, ci := range activeOp.CheckItems {
					stepExclude = append(stepExclude, ci.Text)
				}
				stepRefForDedup := asterdoc.ExtractStepRefSummary(frozenSource, activeOp.StepID)
				for _, sp := range stepRefForDedup.StepProse {
					if sp.Body != "" {
						stepExclude = append(stepExclude, sp.Body)
					}
				}
				if stepBody := asterdoc.ExtractStepBodyProse(frozenSource, activeOp.StepID, activeOp.StepNumber, stepExclude...); strings.TrimSpace(stepBody) != "" {
					ui.Column().Key("run-op-prose:"+activeOp.OperationID).Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Elevated.Alpha(0.65)),
						style.Gap(float32(tok.Spacing4)),
					).Children(func() {
						for _, ln := range strings.Split(stepBody, "\n") {
							if strings.TrimSpace(ln) == "" {
								continue
							}
							renderRunInlineMarkdownLine(tok, ln, float32(tok.TextBody), tok.Text, 1.55)
						}
					})
				}

				a.renderRunStepRefStrip(tok, relPath, run, activeOp, frozenSource)

				if len(activeOp.CheckItems) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						for idx := range activeOp.CheckItems {
							chk := activeOp.CheckItems[idx]
							plainChk := asterdoc.PlainTextFromInlineMarkdown(chk.Text)
							if mobileRun {
								if idx > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
								}
								rowBtn := ui.ButtonBase().
									Key("run-chk:"+run.RunID+":"+activeOp.OperationID+":"+chk.ID).
									Label(plainChk).
									Style(
										style.Width(style.Fill),
										style.MinHeight(float32(tok.Spacing48)),
										style.Padding(float32(tok.Spacing12), float32(tok.Spacing4)),
										style.Background(style.Transparent),
										style.BorderWidth(0),
										style.Align(style.Center),
										style.Gap(float32(tok.Spacing12)),
										style.Cursor(style.CursorPointer),
										style.Hover(style.Background(tok.GhostHover)),
									)
								rowBtn.Children(func() {
									if chk.Checked {
										geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(float32(tok.IconSm)), geo.WithSignalDone(), geo.WithStatusLabel("已勾选"))
									} else {
										geo.StatusGlyph(tok.Tokens, geo.StatusPlanned, geo.WithStatusSize(float32(tok.IconSm)), geo.WithStatusLabel("未勾选"))
									}
									lblCol := tok.Text
									if chk.Checked {
										lblCol = tok.TextMuted
									}
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										renderRunInlineMarkdownLine(tok, chk.Text, float32(tok.TextBody)+1, lblCol, 1.42)
									})
									if chk.Required {
										ui.Box().Label("必检项").Style(
											style.Width(6),
											style.Height(6),
											style.Radius(float32(tok.PillRadius)),
											style.Background(tok.Danger),
											style.NoShrink(true),
										)
									}
								})
								rowBtn.OnClick(func() {
									mygo.Haptics.Light()
									if err := asterdoc.ToggleRunChecklistItem(run, activeOp.OperationID, chk.ID, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									a.saveUpdatedRun(relPath, run)
								})
								continue
							}
							labelRaw := chk.Text
							if chk.Required {
								labelRaw += " *"
							}
							labelPlain := asterdoc.PlainTextFromInlineMarkdown(labelRaw)
							chkSig := ui.NewSignal(chk.Checked)
							onToggle := func() {
								if err := asterdoc.ToggleRunChecklistItem(run, activeOp.OperationID, chk.ID, time.Now()); err != nil {
									chkSig.Set(chk.Checked)
									a.setRunError(relPath, err.Error())
									a.invalidateUI()
									return
								}
								a.saveUpdatedRun(relPath, run)
							}
							if labelPlain == labelRaw {
								cb := components.Checkbox(chkSig, labelPlain).Key("run-chk:" + run.RunID + ":" + activeOp.OperationID + ":" + chk.ID)
								cb.OnChange(onToggle)
							} else {
								lblCol := tok.Text
								if chk.Checked {
									lblCol = tok.TextMuted
								}
								ui.Row().Key("run-chk-row:"+run.RunID+":"+activeOp.OperationID+":"+chk.ID).Style(
									style.Width(style.Fill),
									style.Align(style.Center),
									style.Gap(float32(tok.Spacing8)),
								).Children(func() {
									cb := components.Checkbox(chkSig, "").Key("run-chk:" + run.RunID + ":" + activeOp.OperationID + ":" + chk.ID).Label(labelPlain)
									cb.OnChange(onToggle)
									ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Cursor(style.CursorPointer)).OnClick(func() {
										chkSig.Set(!chkSig.Peek())
										onToggle()
									}).Children(func() {
										renderRunInlineMarkdownLine(tok, labelRaw, float32(tok.TextData), lblCol, 1.45)
									})
								})
							}
						}
					})
				}

				if activeOp.Kind == "timer" && activeOp.Timer != nil && activeOp.Wave5 == nil && activeOp.Wave6 == nil {
					a.renderWave3RunTimerTimeline(relPath, run, activeOp)
					a.renderRunLiveTimerPanel(tok, relPath, run, activeOp, liveTickSig, mobileRun)
				} else if activeOp.Kind == "step" && activeOp.Wave5 == nil && activeOp.Wave6 == nil {
					if stepTimer := asterdoc.EnsureStepDurationTimer(frozenSource, activeOp); stepTimer != nil && stepTimer.PlannedSec > 0 {
						a.renderRunStepCountdownCapsule(tok, relPath, run, activeOp, liveTickSig, mobileRun)
					}
				}

				if activeOp.Kind == "data_table" && activeOp.Wave5 == nil && activeOp.Wave6 == nil {
					a.renderWave3RunAllocationAudit(relPath, run, activeOp)
					baseKey := run.RunID + ":" + activeOp.OperationID
					rowsSig := a.runInputSig("readout-rows:"+baseKey, "")
					rawCSVSig := a.runInputSig("readout-csv:"+baseKey, "")
					srcNameSig := a.runInputSig("readout-src:"+baseKey, "plate_readout.csv")
					rNoteSig := a.runInputSig("readout-note:"+baseKey, "")
					amendReasonSig := a.runInputSig("readout-amend-reason:"+baseKey, "")
					tableTitle := activeOp.Title
					if activeOp.Readout != nil && strings.TrimSpace(activeOp.Readout.TableTitle) != "" {
						tableTitle = activeOp.Readout.TableTitle
					}
					readoutCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8)))
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					readoutCard.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text(tableTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
							ui.Spacer()
							components.Button("从文件导入…", components.ButtonSecondary).OnClick(func() {
								var picked string
								if a.openImportFileFn != nil {
									p, err := a.openImportFileFn("选择酶标仪读数文件 (CSV / TSV / TXT / XLSX)")
									if err != nil {
										a.setRunError(relPath, "打开读数文件失败："+err.Error())
										a.invalidateUI()
										return
									}
									picked = p
								} else {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Parent:  mygo.FocusedWindow(),
										Title:   "选择酶标仪读数文件 (CSV / TSV / TXT / XLSX)",
										Filters: []mygo.FileFilter{{Name: "表格与酶标仪读数", Extensions: []string{"csv", "tsv", "txt", "xlsx"}}},
									})
									if err != nil {
										a.setRunError(relPath, "打开读数文件失败："+err.Error())
										a.invalidateUI()
										return
									}
									if len(paths) > 0 {
										picked = paths[0]
									}
								}
								if strings.TrimSpace(picked) == "" {
									return
								}
								rawBytes, err := os.ReadFile(picked)
								if err != nil {
									a.setRunError(relPath, "读取文件失败："+err.Error())
									a.invalidateUI()
									return
								}
								baseName := filepath.Base(picked)
								srcNameSig.Set(baseName)
								ext := strings.ToLower(filepath.Ext(baseName))
								isXLSX := ext == ".xlsx" || (len(rawBytes) >= 4 && rawBytes[0] == 'P' && rawBytes[1] == 'K' && rawBytes[2] == 0x03 && rawBytes[3] == 0x04)
								if isXLSX {
									tbl, tErr := labio.ParseTabularData(rawBytes, labio.TabularOptions{Format: "xlsx"})
									if tErr != nil {
										a.setRunError(relPath, "解析 XLSX 文件失败："+tErr.Error())
										a.invalidateUI()
										return
									}
									displayText := formatTabularRowsAsCSV(tbl.Rows)
									runReadoutFileBytesByOp[baseKey] = rawBytes
									runReadoutFileDisplayByOp[baseKey] = displayText
									rawCSVSig.Set(displayText)
								} else {
									delete(runReadoutFileBytesByOp, baseKey)
									delete(runReadoutFileDisplayByOp, baseKey)
									cleaned := bytes.TrimPrefix(rawBytes, []byte{0xef, 0xbb, 0xbf})
									rawCSVSig.Set(string(cleaned))
								}
								preview, pErr := asterdoc.PreviewRunPlateReadout(run, activeOp.OperationID, activeOp.ContainerID, baseName, rawBytes, labio.PlateImportOptions{})
								if pErr != nil {
									delete(runReadoutPreviewByOp, baseKey)
									a.setRunError(relPath, pErr.Error())
									a.invalidateUI()
									return
								}
								runReadoutPreviewByOp[baseKey] = preview
								a.setRunError(relPath, "")
								a.invalidateUI()
							})
						})
						ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("原始读数 CSV / TSV").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ta := ui.TextAreaBase(rawCSVSig).Placeholder("粘贴 96/384 孔板矩阵或长表 CSV/TSV 内容，或从 .csv/.tsv/.txt/.xlsx 文件导入").Key("run-readout-csv:" + baseKey).Label("原始读数 CSV/TSV")
							styleRunRecessedInput(tok, ta, style.Height(float32(tok.Spacing48)*2))
						})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Column().Style(style.Width(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("来源文件名").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ti := ui.TextInputBase(srcNameSig).Placeholder("plate_readout.csv").Key("run-readout-src:" + baseKey).Label("来源文件名")
								styleRunRecessedInput(tok, ti)
							})
							ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("读数备注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								ti := ui.TextInputBase(rNoteSig).Placeholder("可选").Key("run-readout-note:" + baseKey).Label("读数备注")
								styleRunRecessedInput(tok, ti)
							})
							if activeOp.Status == asterdoc.RunOpCompleted {
								ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("读数更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									ti := ui.TextInputBase(amendReasonSig).Placeholder("必填").Key("run-readout-amend-reason:" + baseKey).Label("读数更正原因")
									styleRunRecessedInput(tok, ti)
								})
							}
							components.Button("预览读数绑定", components.ButtonGhost).OnClick(func() {
								payload := resolveReadoutPayloadBytes(baseKey, rawCSVSig.Peek())
								preview, err := asterdoc.PreviewRunPlateReadout(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), payload, labio.PlateImportOptions{})
								if err != nil {
									delete(runReadoutPreviewByOp, baseKey)
									a.setRunError(relPath, err.Error())
									a.invalidateUI()
									return
								}
								runReadoutPreviewByOp[baseKey] = preview
								a.invalidateUI()
							})
							if activeOp.Status == asterdoc.RunOpCompleted {
								components.Button("更正读数记录", components.ButtonSecondary).OnClick(func() {
									if a.rejectIfSealedForRun(relPath) {
										return
									}
									var store asterdoc.ExternalAttachmentStore
									if a.vault != nil {
										store = a.vault
									}
									payload := resolveReadoutPayloadBytes(baseKey, rawCSVSig.Peek())
									if err := asterdoc.AmendRunReadoutWithStore(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), payload, labio.PlateImportOptions{}, store, rNoteSig.Peek(), amendReasonSig.Peek(), time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									delete(runReadoutPreviewByOp, baseKey)
									delete(runReadoutFileBytesByOp, baseKey)
									delete(runReadoutFileDisplayByOp, baseKey)
									a.saveUpdatedRun(relPath, run)
								})
							} else {
								components.Button("写入本次执行数据集", components.ButtonSecondary).OnClick(func() {
									if a.rejectIfSealedForRun(relPath) {
										return
									}
									var store asterdoc.ExternalAttachmentStore
									if a.vault != nil {
										store = a.vault
									}
									payload := resolveReadoutPayloadBytes(baseKey, rawCSVSig.Peek())
									if err := asterdoc.ImportRunPlateReadoutWithStore(run, activeOp.OperationID, activeOp.ContainerID, srcNameSig.Peek(), payload, labio.PlateImportOptions{}, store, time.Now()); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
									delete(runReadoutPreviewByOp, baseKey)
									delete(runReadoutFileBytesByOp, baseKey)
									delete(runReadoutFileDisplayByOp, baseKey)
									a.setRunError(relPath, "")
									a.saveUpdatedRun(relPath, run)
								})
							}
						})
						if preview, ok := runReadoutPreviewByOp[baseKey]; ok {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								components.Badge(fmt.Sprintf("预览：匹配 %d 孔 · 未匹配 %d 孔", preview.MatchedWells, preview.UnmatchedWells), components.BadgeNeutral)
								metaTxt := fmt.Sprintf("样本绑定 %d 条 · 排除 %d 条 · 指标 %s", preview.SampleBoundRows, preview.ExcludedRows, strings.Join(preview.MetricColumns, ", "))
								if len(preview.Wells) > 0 {
									metaTxt += " · 孔位：" + strings.Join(preview.Wells, ", ")
								}
								ui.Text(metaTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							})
						}
						if activeOp.Readout != nil {
							ro := activeOp.Readout
							if len(ro.Rows) > 0 && !ro.ManualSummaryOnly {
								ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
									var roMeta []string
									roMeta = append(roMeta, "来源文件 "+firstNonEmptyRun(ro.SourceFileName, "—"))
									if ro.PlateID != "" {
										roMeta = append(roMeta, "孔板 "+runReviewPlateLabel(frozenDoc, ro.PlateID))
									}
									roMeta = append(roMeta, "指标 "+strings.Join(ro.MetricColumns, ", "))
									roMeta = append(roMeta, fmt.Sprintf("已绑定 %d 条孔位读数", len(ro.Rows)))
									ui.Text(strings.Join(roMeta, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
									if ro.AnalysisSummary != nil {
										renderRunCCK8SummaryPills(tok, ro.AnalysisSummary)
									}
									for _, rec := range run.Analyses {
										if rec.Binding.OperationID == activeOp.OperationID {
											if rec.CCK8 != nil && ro.AnalysisSummary != nil && len(run.Analyses) == 1 {
												continue
											}
											renderRunAnalysisRecordSummary(tok, rec)
										}
									}
								})
							} else if ro.ManualSummaryOnly || (len(ro.Rows) == 0 && ro.RecordedRows > 0) {
								components.Badge("仅手工记录行数（未导入原始读数）", components.BadgeWarning)
							}
						}
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("实测读数行数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
							ti := ui.TextInputBase(rowsSig).Placeholder("如 24").Key("run-readout-rows:" + baseKey).Label("实测读数行数")
							styleRunRecessedInput(tok, ti, style.Width(float32(tok.Spacing48)*2))
							components.Button("仅记行数", components.ButtonGhost).OnClick(func() {
								if a.rejectIfSealedForRun(relPath) {
									return
								}
								rows, err := strconv.Atoi(strings.TrimSpace(rowsSig.Peek()))
								if err != nil {
									a.setRunError(relPath, "实测读数行数必须为整数")
									a.invalidateUI()
									return
								}
								if err := asterdoc.RecordRunReadout(run, activeOp.OperationID, rows, rNoteSig.Peek(), time.Now()); err != nil {
									a.setRunError(relPath, err.Error())
									a.invalidateUI()
									return
								}
								a.saveUpdatedRun(relPath, run)
							})
						})
					})
				}

				// 3a. Seeding Run-local Count Entry & Deterministic Readout
				if activeOp.Kind == "seeding" {
					a.renderRunSeedingPanel(relPath, run, activeOp)
				}

				// 3b. Frozen Ratio Prep Readout
				if activeOp.Kind == "ratio_dilution" {
					a.renderRunRatioPanel(activeOp)
				}

				// 3b2. Wave 3 Multi-Condition Image Capture & ROI Overlay
				if activeOp.Kind == "image_compare" || activeOp.ImageCapture != nil {
					a.renderWave3RunImageComparePanel(relPath, run, activeOp)
				}

				// 3b3. Wave 4 Molecular Panels (WB Membrane Cut, Thermocycler, Ordered Master Mix)
				if activeOp.WBMembrane != nil {
					a.renderWave4RunWBMembranePanel(relPath, run, activeOp)
				}
				if activeOp.Thermocycler != nil {
					a.renderWave4RunThermocyclerPanel(relPath, run, activeOp)
				}
				if activeOp.MasterMix != nil {
					a.renderWave4RunMasterMixPanel(relPath, run, activeOp)
				}

				// 3b4. Wave 5 Complex / Longitudinal Panels
				if activeOp.Wave5 != nil {
					a.renderWave5RunPanel(relPath, run, activeOp)
				}

				// 3b5. Wave 6 Long-tail Scientific Panels
				if activeOp.Wave6 != nil {
					a.renderWave6RunPanel(relPath, run, activeOp)
				}

				// 3c. Linked Container Plate Highlight & Run-local Outlier Controls
				if activeOp.ContainerID != "" && activeOp.Wave6 == nil {
					a.renderRunPlatePanel(relPath, run, activeOp)
				}

				// 3d. Operation Execution Footer: Actual Volume, Deviation Note, Complete
				a.renderRunExecutionFooter(relPath, run, activeOp)

				// 4. Recorded Deviations Log for this Run
				if len(run.Deviations) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					renderRunDeviationsSection(tok, run.Deviations)
				}
			})
		})
	})
}

func (a *app) renderRunSeedingPanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	baseKey := run.RunID + ":" + op.OperationID

	defaultSq := ""
	defaultDead := ""
	defaultAvail := ""
	defaultDil := "2"
	if op.CellCount != nil {
		if op.CellCount.AvailableStockVolumeUL != nil {
			defaultAvail = strconv.FormatFloat(*op.CellCount.AvailableStockVolumeUL, 'f', -1, 64)
		}
		if len(op.CellCount.SquareCounts) > 0 {
			defaultSq = joinIntSliceCSV(op.CellCount.SquareCounts)
		}
		if len(op.CellCount.DeadCounts) > 0 {
			defaultDead = joinIntSliceCSV(op.CellCount.DeadCounts)
		}
		if op.CellCount.DilutionFactor > 0 {
			defaultDil = strconv.FormatFloat(op.CellCount.DilutionFactor, 'f', -1, 64)
		}
	}

	sqSig := a.runInputSig("squares:"+baseKey, defaultSq)
	deadSig := a.runInputSig("dead:"+baseKey, defaultDead)
	dilSig := a.runInputSig("dilution:"+baseKey, defaultDil)
	availSig := a.runInputSig("avail-stock:"+baseKey, defaultAvail)
	amendReasonSig := a.runInputSig("amend-reason:"+baseKey, "")
	buildOverride := func() (asterdoc.RunCellCountOverride, error) {
		sqs, err := parseIntCSV(sqSig.Peek())
		if err != nil {
			return asterdoc.RunCellCountOverride{}, fmt.Errorf("活细胞计数格式无效：%w", err)
		}
		var deads []int
		if strings.TrimSpace(deadSig.Peek()) != "" {
			deads, err = parseIntCSV(deadSig.Peek())
			if err != nil {
				return asterdoc.RunCellCountOverride{}, fmt.Errorf("死细胞计数格式无效：%w", err)
			}
		}
		dil, err := strconv.ParseFloat(strings.TrimSpace(dilSig.Peek()), 64)
		if err != nil || math.IsNaN(dil) || dil == 0 {
			return asterdoc.RunCellCountOverride{}, fmt.Errorf("稀释倍数必须大于 0")
		}
		ov := asterdoc.RunCellCountOverride{SquareCounts: sqs, DeadCounts: deads, DilutionFactor: &dil}
		if raw := strings.TrimSpace(availSig.Peek()); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(v) {
				return asterdoc.RunCellCountOverride{}, fmt.Errorf("可用原悬液体积 (µL) 必须为数值")
			}
			ov.AvailableStockVolumeUL = &v
		}
		return ov, nil
	}

	seedingCard := ui.Column().Key("run-seeding:"+baseKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), 0),
		style.Gap(float32(tok.Spacing8)),
	)
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	seedingCard.Children(func() {
		ui.Text("细胞计数录入").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Grow(2), style.MinWidth(float32(tok.Spacing48)*4), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("4 大格活细胞计数（逗号分隔）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(sqSig).Placeholder("如 75,76,74,75").Key("run-sq-in:" + baseKey).Label("4 大格活细胞数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("死细胞计数（可选）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(deadSig).Placeholder("如 3,2,3,2").Key("run-dead-in:" + baseKey).Label("4 大格死细胞数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("台盼蓝稀释倍数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(dilSig).Placeholder("2").Key("run-dil-in:" + baseKey).Label("稀释倍数")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("可用原悬液体积 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(availSig).Placeholder("可选").Key("run-avail-stock:" + baseKey).Label("可用原悬液体积 (µL)")
				styleRunRecessedInput(tok, ti)
			})
			if op.Status != asterdoc.RunOpCompleted {
				components.Button("录入并计算", components.ButtonSecondary).OnClick(func() {
					ov, err := buildOverride()
					if err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					if err := asterdoc.RecordRunCellCountWithOverride(run, op.OperationID, ov, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			} else {
				ui.Column().Style(style.Width(float32(tok.Spacing48)*3), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(amendReasonSig).Placeholder("必填").Key("run-amend-reason:" + baseKey).Label("更正原因")
					styleRunRecessedInput(tok, ti)
				})
				components.Button("更正计数", components.ButtonSecondary).OnClick(func() {
					ov, err := buildOverride()
					if err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					if err := asterdoc.AmendRunCellCount(run, op.OperationID, ov, strings.TrimSpace(amendReasonSig.Peek()), time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			}
		})

		if len(op.Amendments) > 0 {
			components.Badge(fmt.Sprintf("已更正 %d 次", len(op.Amendments)), components.BadgeWarning)
			for _, am := range op.Amendments {
				ui.Textf("%s：%s -> %s（%s）", am.Reason, am.BeforeSummary, am.AfterSummary, am.AmendedAt.Format("15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		}

		if op.SeedingDerived != nil {
			sd := op.SeedingDerived
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing16))).Children(func() {
				if op.CellCount != nil {
					renderRunStatBlock(tok, "实测活细胞浓度", fmt.Sprintf("%.2f×10⁶ cells/mL", op.CellCount.ViableCellsPerML/1e6))
					if op.CellCount.ViabilityPct != nil {
						renderRunStatBlock(tok, "细胞活率", fmt.Sprintf("%.1f%%", *op.CellCount.ViabilityPct))
					}
				}
				if sd.StockSuspensionUL != nil && sd.MediaVolumeUL != nil {
					renderRunStatBlock(tok, "细胞悬液体积", formatRunVolSmart(*sd.StockSuspensionUL))
					renderRunStatBlock(tok, "完全培养基补充", formatRunVolSmart(*sd.MediaVolumeUL))
				}
				renderRunStatBlock(tok, "总配制体积", formatRunVolSmart(sd.TotalSuspensionUL))
				renderRunStatBlock(tok, "有效接种孔数", fmt.Sprintf("%d 孔", sd.TargetWells))
			})
			for _, w := range sd.Warnings {
				kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, w, "", nil)
			}
		}
	})
}

func (a *app) renderRunRatioPanel(op *asterdoc.RunOperationRecord) {
	if op.RatioDerived == nil {
		return
	}
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	rd := op.RatioDerived
	ratioCard := ui.Column().Key("run-ratio:"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), 0),
		style.Gap(float32(tok.Spacing8)),
	)
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	ratioCard.Children(func() {
		ui.Text("工作液配制计划（基于冻结快照）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		if !rd.Valid {
			kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerDanger, rd.ErrorMsg, "", nil)
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing16))).Children(func() {
			renderRunStatBlock(tok, "稀释比例", fmt.Sprintf("1:%s", strconv.FormatFloat(rd.RatioDenom, 'f', -1, 64)))
			renderRunStatBlock(tok, "母液取用量", formatRunVolSmart(rd.StockVolumeUL))
			renderRunStatBlock(tok, "稀释液用量", formatRunVolSmart(rd.DiluentVolumeUL))
			renderRunStatBlock(tok, "总配制体积", formatRunVolSmart(rd.TotalVolumeUL))
			renderRunStatBlock(tok, "目标孔数", fmt.Sprintf("%d 孔", rd.TargetWells))
		})
	})
}

func runHeatmapMobile() bool {
	if c := ui.Current(); c != nil {
		if w := c.Size().Peek().Width; w > 0 && w < 680 {
			return true
		}
	}
	return false
}

// runReadoutForPlate merges imported readout rows bound to plateID across Run operations.
func runReadoutForPlate(run *asterdoc.ScientificRun, plateID string) *asterdoc.RunReadoutRecord {
	if run == nil {
		return nil
	}
	var merged *asterdoc.RunReadoutRecord
	for i := range run.Operations {
		ro := run.Operations[i].Readout
		if ro == nil || ro.ManualSummaryOnly || len(ro.Rows) == 0 {
			continue
		}
		if ro.PlateID != "" && ro.PlateID != plateID {
			continue
		}
		if merged == nil {
			merged = &asterdoc.RunReadoutRecord{PlateID: plateID, MetricUnits: map[string]string{}}
		}
		if len(merged.MetricColumns) == 0 {
			merged.MetricColumns = append(merged.MetricColumns, ro.MetricColumns...)
		}
		for k, v := range ro.MetricUnits {
			if _, ok := merged.MetricUnits[k]; !ok {
				merged.MetricUnits[k] = v
			}
		}
		for _, r := range ro.Rows {
			if r.PlateID != "" && r.PlateID != plateID {
				continue
			}
			merged.Rows = append(merged.Rows, r)
		}
	}
	if merged == nil || len(merged.Rows) == 0 {
		return nil
	}
	return merged
}

func buildRunPlateHeatmapState(doc *asterdoc.Document, run *asterdoc.ScientificRun, plate *asterdoc.Plate, ro *asterdoc.RunReadoutRecord, opID, selectedWell string, readOnly bool, onSelect func(string), onToggle func(string)) *vizui.PlateHeatmapState {
	format := plate.Format
	if format == 0 {
		r, c := asterdoc.PlateFormatDimensions(plate)
		format = r * c
	}
	metric := ""
	if len(ro.MetricColumns) > 0 {
		metric = ro.MetricColumns[0]
	}
	if metric == "" && len(ro.Rows) > 0 {
		metric = ro.Rows[0].Metric
	}
	unit := ro.MetricUnits[metric]
	lblMap := asterdoc.PlateGroupLabelMap(doc)
	plateGroups := plate.WellGroups()
	st := vizui.NewPlateHeatmapState(plate.ID, firstNonEmptyRun(plate.Title, plate.ID), format, metric, unit)
	st.LayerMode = "heatmap"
	st.SelectedWell = selectedWell
	st.ReadOnly = readOnly
	st.OnSelectWell = onSelect
	st.OnToggleExclude = onToggle
	for _, row := range ro.Rows {
		if metric != "" && row.Metric != "" && row.Metric != metric {
			continue
		}
		wellID := strings.ToUpper(strings.TrimSpace(row.Well))
		if wellID == "" {
			continue
		}
		if unit == "" && row.Unit != "" {
			st.Unit = row.Unit
			unit = row.Unit
		}
		gid := firstNonEmptyRun(row.GroupID, plateGroups[wellID])
		gname := firstNonEmptyRun(row.GroupName, lblMap[gid])
		ws, hasWS := run.WellStatuses[plate.ID][wellID]
		opExcluded := false
		if hasWS {
			for _, oid := range ws.ExcludeFromOps {
				if oid == opID && opID != "" {
					opExcluded = true
				}
			}
		}
		hw := vizui.PlateHeatmapWell{
			WellID: wellID, GroupID: gid, GroupName: gname,
			SampleID: firstNonEmptyRun(row.SampleID, plate.Samples[wellID]),
			Role:     plate.Roles[wellID],
			RawValue: row.RawValue,
		}
		if row.Value != nil {
			v := *row.Value
			hw.Value = &v
		}
		switch {
		case row.Excluded || (hasWS && (ws.ExcludeFromAnalysis || ws.Removed || opExcluded)):
			hw.Status = "excluded"
			hw.ExcludeReason = firstNonEmptyRun(row.ExcludeReason, ws.AnalysisExcludeReason, ws.FlagReason, "已排除")
		case row.ValueStatus == "above_uloq" || row.ValueStatus == "overflow":
			hw.Status = "overflow"
			if hw.RawValue == "" {
				hw.RawValue = row.ValueStatus
			}
		case row.Value != nil && (row.ValueStatus == "" || row.ValueStatus == "ok" || row.ValueStatus == "normal" || row.ValueStatus == "detected"):
			hw.Status = "ok"
		default:
			hw.Status = "missing"
			if hw.RawValue == "" {
				hw.RawValue = row.ValueStatus
			}
		}
		st.Wells[wellID] = hw
	}
	return st
}

func (a *app) renderPlateLayerSwitcher(tok theme.Tokens, key string, layerSig *ui.Signal[string]) {
	curLayer := layerSig.Peek()
	renderRunSegmentedTrack(tok, "plate-layer-switch:"+key, []runSegOption{
		{ID: "layout", Label: "分组排布"},
		{ID: "heatmap", Label: "读数热图"},
	}, curLayer, func(id string) {
		layerSig.Set(id)
		a.invalidateUI()
	})
}

func (a *app) renderRunPlatePanel(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	frozenDoc, err := asterdoc.Parse(run.FrozenDesignSource)
	if err != nil || frozenDoc == nil {
		return
	}
	var plate *asterdoc.Plate
	for _, m := range asterdoc.FlattenModules(frozenDoc) {
		if m.Kind == "plate" && m.ID == op.ContainerID && m.Plate != nil {
			plate = m.Plate
			break
		}
	}
	if plate == nil {
		return
	}
	if a.renderWave3RunSlideRackPanel(relPath, run, op, plate) {
		return
	}
	if a.renderWave4RunGelLanesPanel(relPath, run, op, plate) {
		return
	}
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	coreP := &coreasterdoc.Plate{
		Kind:          plate.Kind,
		ID:            plate.ID,
		Schema:        plate.Schema,
		Title:         plate.Title,
		Format:        plate.Format,
		Topology:      plate.Topology,
		Rows:          plate.Rows,
		Columns:       plate.Columns,
		Groups:        plate.Groups,
		Samples:       plate.Samples,
		Replicates:    plate.Replicates,
		Roles:         plate.Roles,
		Factors:       plate.Factors,
		Layers:        plate.Layers,
		ExcludedWells: plate.ExcludedWells,
		PinnedWells:   plate.PinnedWells,
	}
	isGelPlate := coreasterdoc.IsGelLanesPlate(coreP)
	isRack1D := strings.EqualFold(strings.TrimSpace(plate.Topology), "rack_1d")

	rows, cols := asterdoc.PlateFormatDimensions(plate)
	lblMap := asterdoc.PlateGroupLabelMap(frozenDoc)
	idxMap := buildOrderedGroupPaletteMap(frozenDoc, plate)

	excludedSet := map[string]bool{}
	for _, w := range plate.ExcludedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			excludedSet[nw] = true
		}
	}
	for _, w := range run.ExcludedWellsByPlate[plate.ID] {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			excludedSet[nw] = true
		}
	}
	pinnedSet := map[string]bool{}
	for _, w := range plate.PinnedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			pinnedSet[nw] = true
		}
	}

	wells := map[string]plateui.WellState{}
	for well, group := range plate.WellGroups() {
		fMap := map[string]string{}
		for k, v := range plate.WellFactors(well) {
			fMap[k] = v
		}
		for lName, lVals := range plate.Layers {
			if lv := strings.TrimSpace(lVals[well]); lv != "" {
				fMap[lName] = lv
			}
		}
		roleVal := plate.Roles[well]
		if excludedSet[strings.ToUpper(well)] && roleVal == "" {
			roleVal = "blank"
		}
		wells[well] = plateui.WellState{
			Group:     group,
			SampleID:  plate.Samples[well],
			Replicate: plate.Replicates[well],
			Role:      roleVal,
			Factors:   fMap,
		}
	}

	if a.runPlateStates == nil {
		a.runPlateStates = map[string]*plateui.InteractionState{}
	}
	stateKey := run.RunID + ":" + plate.ID
	st := a.runPlateStates[stateKey]
	if st == nil {
		st = &plateui.InteractionState{}
		a.runPlateStates[stateKey] = st
	}

	opCtx := asterdoc.BuildRunPlateOperationContext(frozenDoc, run)
	opExcludedSet := map[string]bool{}
	for _, w := range opCtx.Operations[op.OperationID].ExcludedWells {
		if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
			opExcludedSet[nw] = true
		}
	}
	highlightedWells := make([]string, 0, len(op.ResolvedWells))
	for _, w := range op.ResolvedWells {
		if !opExcludedSet[strings.ToUpper(strings.TrimSpace(w))] {
			highlightedWells = append(highlightedWells, w)
		}
	}
	var flaggedWells, opExcludedWells []string
	for wid, ws := range run.WellStatuses[plate.ID] {
		if ws.Flagged {
			flaggedWells = append(flaggedWells, wid)
		}
		if opExcludedSet[strings.ToUpper(wid)] {
			opExcludedWells = append(opExcludedWells, wid)
		}
	}
	sort.Strings(flaggedWells)
	sort.Strings(opExcludedWells)

	wellSig := a.runInputSig("outlier-well:"+run.RunID, "")
	reasonSig := a.runInputSig("outlier-reason:"+run.RunID, "")

	plateCard := ui.Column().Key("run-plate:"+stateKey+":"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(plateCard, tok, kit.ElevationCard)
	plateCard.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			title := strings.TrimSpace(plate.Title)
			if title == "" {
				title = runReviewPlateLabel(frozenDoc, plate.ID)
			}
			plateHeaderTxt := "目标孔板：" + title
			if isGelPlate {
				plateHeaderTxt = "目标凝胶泳道：" + title
			} else if isRack1D {
				plateHeaderTxt = "目标排布条带：" + title
			}
			if len(highlightedWells) > 0 {
				if isGelPlate || isRack1D {
					plateHeaderTxt = fmt.Sprintf("%s（关联 %d 个目标位）", plateHeaderTxt, len(highlightedWells))
				} else {
					plateHeaderTxt = fmt.Sprintf("目标孔板：%s（高亮 %d 个操作目标孔）", title, len(highlightedWells))
				}
			}
			ui.Text(plateHeaderTxt).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Spacer()
			if len(flaggedWells) > 0 {
				components.Badge(fmt.Sprintf("异常标记 %s", strings.Join(flaggedWells, ",")), components.BadgeWarning)
			}
			if len(opExcludedWells) > 0 {
				components.Badge(fmt.Sprintf("操作排除 %s", strings.Join(opExcludedWells, ",")), components.BadgeNeutral)
			}
		})

		renderLayoutBody := func() {
			if isGelPlate || isRack1D {
				renderRunCompactWellSlotStrip(tok, plate, coreP, run, cols, idxMap, lblMap, excludedSet, wellSig, func() {
					a.invalidateUI()
				})
				return
			}
			plateui.View(plateui.Props{
				Wells:       wells,
				Rows:        rows,
				Cols:        cols,
				Topology:    plate.Topology,
				Roles:       plate.Roles,
				Interactive: true,
				SelectedIDs: append([]string(nil), highlightedWells...),
				OnSelect: func(ids []string) {
					if len(ids) > 0 {
						wellSig.Set(strings.Join(ids, ","))
					}
				},
				ColorBy:     "group",
				GroupIndex:  idxMap,
				GroupLabels: lblMap,
				ExcludedIDs: excludedSet,
				PinnedIDs:   pinnedSet,
				HideFooter:  true,
				State:       st,
			})
		}

		if ro := runReadoutForPlate(run, plate.ID); ro != nil {
			layerSig := a.runInputSig("plate-layer:"+run.RunID+":"+plate.ID, "layout")
			revSig := a.runInputSig("plate-heatmap-rev:"+run.RunID+":"+plate.ID, "0")
			ui.Dynamic(func() {
				_ = revSig.Get()
				a.renderPlateLayerSwitcher(tok, run.RunID+":"+plate.ID, layerSig)
				if layerSig.Get() == "heatmap" {
					selWell := wellSig.Get()
					if strings.Contains(selWell, ",") {
						selWell = ""
					}
					hmState := buildRunPlateHeatmapState(frozenDoc, run, plate, ro, op.OperationID, selWell, false,
						func(wellID string) {
							wellSig.Set(wellID)
							a.invalidateUI()
						},
						func(wellID string) {
							ws := run.WellStatuses[plate.ID][wellID]
							nextExcluded := !ws.ExcludeFromAnalysis
							reason := ""
							if nextExcluded {
								reason = reasonSig.Peek()
							}
							if err := asterdoc.SetRunWellAnalysisExclusion(run, plate.ID, wellID, nextExcluded, reason, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								revSig.Set(nextRunUIRev())
								a.invalidateUI()
								return
							}
							a.setRunError(relPath, "")
							revSig.Set(nextRunUIRev())
							a.saveUpdatedRun(relPath, run)
						})
					vizui.RenderPlateHeatmap(tok.Tokens, hmState, runHeatmapMobile())
				} else {
					renderLayoutBody()
				}
			})
		} else {
			renderLayoutBody()
		}

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常孔位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(wellSig).Placeholder("如 B4").Key("run-out-well:" + run.RunID).Label("异常孔位")
				styleRunRecessedInput(tok, ti)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("异常原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextInputBase(reasonSig).Placeholder("如 气泡 / 污染 / 漏液").Key("run-out-reason:" + run.RunID).Label("异常原因")
				styleRunRecessedInput(tok, ti)
			})
			components.Button("标记异常孔", components.ButtonSecondary).OnClick(func() {
				rawWells := strings.Split(wellSig.Peek(), ",")
				reason := strings.TrimSpace(reasonSig.Peek())
				changed := false
				for _, rw := range rawWells {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					if err := asterdoc.ToggleRunOutlierWell(run, plate.ID, w, reason, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入异常孔位，例如 B4")
					a.invalidateUI()
					return
				}
				wellSig.Set("")
				a.saveUpdatedRun(relPath, run)
			})
			components.Button("排除本操作", components.ButtonGhost).OnClick(func() {
				changed := false
				for _, rw := range strings.Split(wellSig.Peek(), ",") {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					st := run.WellStatuses[plate.ID][w]
					found := false
					var kept []string
					for _, oid := range st.ExcludeFromOps {
						if oid == op.OperationID {
							found = true
						} else {
							kept = append(kept, oid)
						}
					}
					if found {
						st.ExcludeFromOps = kept
					} else {
						st.ExcludeFromOps = append(kept, op.OperationID)
					}
					if err := asterdoc.SetRunWellStatus(run, plate.ID, w, st, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入孔位")
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
			components.Button("排除统计分析", components.ButtonGhost).OnClick(func() {
				changed := false
				for _, rw := range strings.Split(wellSig.Peek(), ",") {
					w := strings.ToUpper(strings.TrimSpace(rw))
					if w == "" {
						continue
					}
					st := run.WellStatuses[plate.ID][w]
					nextExcluded := !st.ExcludeFromAnalysis
					reason := ""
					if nextExcluded {
						reason = reasonSig.Peek()
					}
					if err := asterdoc.SetRunWellAnalysisExclusion(run, plate.ID, w, nextExcluded, reason, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					changed = true
				}
				if !changed {
					a.setRunError(relPath, "请先选择或输入孔位")
					a.invalidateUI()
					return
				}
				a.setRunError(relPath, "")
				a.runInputSig("plate-heatmap-rev:"+run.RunID+":"+plate.ID, "0").Set(nextRunUIRev())
				a.saveUpdatedRun(relPath, run)
			})
		})
	})
}

func formatRunTimerClockText(tr *asterdoc.RunTimerRecord, elapsed int) (string, bool) {
	if tr == nil {
		return "00:00", false
	}
	if tr.PlannedSec > 0 && tr.Status != "completed" {
		if elapsed > tr.PlannedSec {
			return "+" + asterdoc.FormatTimerClockHMS(elapsed-tr.PlannedSec), true
		}
		return asterdoc.FormatTimerClockHMS(tr.PlannedSec - elapsed), false
	}
	if tr.PlannedSec > 0 && tr.OvertimeSec > 0 {
		return asterdoc.FormatTimerClockHMS(elapsed) + " (+" + asterdoc.FormatTimerPlannedLabel(tr.OvertimeSec) + ")", true
	}
	return asterdoc.FormatTimerClockHMS(elapsed), false
}

func (a *app) renderRunStepRefStrip(tok theme.Tokens, relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord, frozenSource string) {
	ref := asterdoc.ExtractStepRefSummary(frozenSource, op.StepID)
	if !ref.HasAny() {
		return
	}
	refKey := "run-ref-open:" + run.RunID + ":" + op.OperationID
	openSig := getRunBoolSig(refKey, ref.ShouldAutoExpand())
	readOnly := run.Status != asterdoc.RunStatusRunning

	summaryParts := make([]string, 0, 4)
	if len(ref.QuickItems) > 0 {
		summaryParts = append(summaryParts, fmt.Sprintf("关联块 %d", len(ref.QuickItems)))
	}
	if len(ref.StepProse) > 0 {
		summaryParts = append(summaryParts, fmt.Sprintf("提醒 %d", len(ref.StepProse)))
	}
	if len(ref.StepParams) > 0 {
		summaryParts = append(summaryParts, fmt.Sprintf("参数 %d", len(ref.StepParams)))
	}
	if len(ref.Materials) > 0 {
		summaryParts = append(summaryParts, fmt.Sprintf("材料 %d", len(ref.Materials)))
	}
	stripTitle := "本步准备与参数"
	if len(summaryParts) > 0 {
		stripTitle += " · " + strings.Join(summaryParts, " / ")
	}

	ui.Column().Key("run-ref-strip:"+run.RunID+":"+op.OperationID).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		toggleBtn := ui.ButtonBase().Key("run-ref-toggle:"+run.RunID+":"+op.OperationID).Label(stripTitle).Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), 0),
			style.Background(style.Transparent),
			style.BorderWidth(0),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Cursor(style.CursorPointer),
		)
		toggleBtn.Children(func() {
			ui.Text(stripTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
			chevron := "展开"
			if openSig.Peek() {
				chevron = "收起"
			}
			ui.Text(chevron).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})
		toggleBtn.OnClick(func() {
			openSig.Set(!openSig.Peek())
			a.invalidateUI()
		})

		ui.Show(openSig.Get, func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(0, 0, float32(tok.Spacing4), 0)).Children(func() {
				if len(ref.QuickItems) > 0 {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, qi := range ref.QuickItems {
							kindLbl := "孔板"
							if qi.Kind == "subflow" {
								kindLbl = "子步骤"
							}
							lbl := kindLbl + " · " + qi.Title
							if qi.Meta != "" {
								lbl += " (" + qi.Meta + ")"
							}
							kit.Badge(lbl, components.BadgeNeutral)
						}
					})
				}
				for _, sp := range ref.StepProse {
					barCol := tok.BorderStrong
					txtCol := tok.Text
					if sp.Tone == "warning" {
						barCol = tok.Warning
						txtCol = tok.WarningText
					} else if sp.Tone == "tip" || sp.Tone == "note" {
						barCol = tok.Accent
					}
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Box().Style(style.Width(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(barCol), style.NoShrink(true))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
							if sp.Title != "" {
								ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(txtCol))
							}
							if sp.Body != "" {
								cleanedRefBody := asterdoc.CleanStepBodyForRun(sp.Body, sp.Title)
								for _, ln := range strings.Split(cleanedRefBody, "\n") {
									if strings.TrimSpace(ln) == "" {
										continue
									}
									renderRunInlineMarkdownLine(tok, ln, float32(tok.TextMeta), tok.TextMuted, 1.45)
								}
							}
						})
					})
				}

				if len(ref.StepParams) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					hasRecordActual := false
					type paramInputRef struct {
						p   asterdoc.StepRefParam
						sig *ui.Signal[string]
					}
					var inputs []paramInputRef
					for idx, p := range ref.StepParams {
						if idx > 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						}
						plannedTxt := p.PlannedValue
						if p.Unit != "" {
							plannedTxt = strings.TrimSpace(plannedTxt + " " + p.Unit)
						}
						if p.RecordActual {
							hasRecordActual = true
						}
						ak := "param:" + p.TableID + ":" + p.Key
						curActual := ""
						if op.ActualInputs != nil {
							if raw, ok := op.ActualInputs[ak]; ok && raw != nil {
								curActual = strings.TrimSpace(fmt.Sprint(raw))
							}
						}
						pSig := a.runInputSig("run-param:"+run.RunID+":"+op.OperationID+":"+p.TableID+":"+p.Key, curActual)
						if p.RecordActual {
							inputs = append(inputs, paramInputRef{p: p, sig: pSig})
						}
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
							ui.Text(p.Label).Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*2), style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
							if p.RecordActual && !readOnly {
								placeholder := "实测值"
								if plannedTxt != "" {
									placeholder = "计划 " + plannedTxt
								}
								ui.Row().Style(style.Width(float32(tok.Spacing48)*3), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									ti := ui.TextInputBase(pSig).Placeholder(placeholder).Key("run-param-in:" + run.RunID + ":" + op.OperationID + ":" + p.TableID + ":" + p.Key).Label(p.Label + " 实测")
									styleRunRecessedInput(tok, ti)
									if p.Unit != "" {
										ui.Text(p.Unit).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
									}
								})
							} else {
								disp := plannedTxt
								if curActual != "" {
									disp = curActual
									if p.Unit != "" && !strings.Contains(curActual, p.Unit) {
										disp += " " + p.Unit
									}
								}
								ui.Text(firstNonEmptyRun(disp, "—")).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							}
						})
					}
					if hasRecordActual && !readOnly {
						ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
							components.Button("保存参数实测", components.ButtonGhost).OnClick(func() {
								now := time.Now()
								for _, it := range inputs {
									if err := asterdoc.RecordRunParamActual(run, op.OperationID, it.p.TableID, it.p.Key, it.sig.Peek(), now); err != nil {
										a.setRunError(relPath, err.Error())
										a.invalidateUI()
										return
									}
								}
								a.saveUpdatedRun(relPath, run)
							})
						})
					}
				}

				if len(ref.Materials) > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("所需材料").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
						for _, mat := range ref.Materials {
							line := mat.Name
							if mat.Condition != "" {
								line += " · " + mat.Condition
							}
							ui.Text(line).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					})
				}
			})
		})
	})
}

func renderRunInlineMarkdownLine(tok theme.Tokens, text string, fontSize float32, textColor style.Color, lineHeight float32) {
	spans := asterdoc.ParseRunInlineMarkdownSpans(text)
	if len(spans) == 0 {
		return
	}
	if len(spans) == 1 && spans[0].Kind == "plain" {
		ui.Text(spans[0].Text).Style(
			style.FontSize(fontSize),
			style.TextColor(textColor),
			style.LineHeight(lineHeight),
		)
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)*0.5),
	).Children(func() {
		for _, sp := range spans {
			switch sp.Kind {
			case "code":
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize-1),
					style.FontFeatures("tnum"),
					style.TextColor(tok.Text),
					style.Background(tok.CodeBg),
					style.Padding(0, float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
					style.LineHeight(lineHeight),
				)
			case "bold":
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize),
					style.FontWeight(style.Semibold),
					style.TextColor(textColor),
					style.LineHeight(lineHeight),
				)
			case "italic":
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize),
					style.Italic(true),
					style.TextColor(textColor),
					style.LineHeight(lineHeight),
				)
			case "link":
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize),
					style.TextColor(tok.Accent),
					style.LineHeight(lineHeight),
				)
			case "math":
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize),
					style.FontFeatures("tnum"),
					style.TextColor(textColor),
					style.LineHeight(lineHeight),
				)
			default:
				ui.Text(sp.Text).Style(
					style.FontSize(fontSize),
					style.TextColor(textColor),
					style.LineHeight(lineHeight),
				)
			}
		}
	})
}

func (a *app) renderRunStepCountdownCapsule(tok theme.Tokens, relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord, liveTickSig *ui.Signal[time.Time], mobileRun bool) {
	if op == nil || op.Timer == nil || op.Timer.PlannedSec <= 0 {
		return
	}
	tr := op.Timer
	baseKey := run.RunID + ":" + op.OperationID
	plannedLbl := asterdoc.FormatTimerPlannedLabel(tr.PlannedSec)
	isWait := strings.EqualFold(strings.TrimSpace(tr.ActionKind), "wait")
	isRunning := tr.Status == "running"
	isPaused := tr.Status == "paused"
	isDone := tr.Status == "completed"
	readOnly := run.Status != asterdoc.RunStatusRunning || op.Status == asterdoc.RunOpCompleted

	startVerb := fmt.Sprintf("开始 %s 计时", plannedLbl)
	if isWait {
		startVerb = fmt.Sprintf("开始 %s 等待计时", plannedLbl)
	}
	btnMinH := float32(tok.Spacing32)
	if mobileRun {
		btnMinH = float32(tok.Spacing32 + tok.Spacing8)
	}

	ui.Row().Key("run-step-timer-capsule:"+baseKey).Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Children(func() {
		if !isRunning && !isPaused && !isDone {
			startBtn := ui.ButtonBase().Key("run-step-timer-start:"+baseKey).Label(startVerb).Disabled(readOnly).Style(
				style.MinHeight(btnMinH),
				style.Padding(0, float32(tok.Spacing12)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.AccentSoftBg),
				style.BorderWidth(1),
				style.BorderColor(tok.Accent.Alpha(0.35)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Gap(float32(tok.Spacing4)),
				style.Cursor(style.CursorPointer),
				style.NoShrink(true),
			)
			theme.ApplyTactilePress(startBtn)
			startBtn.Children(func() {
				kit.IconBox(tok, lucide.Timer(), tok.Accent)
				ui.Text(startVerb).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Accent),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
			startBtn.OnClick(func() {
				if a.rejectIfSealedForRun(relPath) {
					return
				}
				if err := asterdoc.StartRunTimer(run, op.OperationID, time.Now()); err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
			if isWait {
				ui.Text("等待 · 可后台倒计时").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
				)
			} else {
				ui.Text("预计时长 "+plannedLbl).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontFeatures("tnum"),
					style.TextColor(tok.TextMuted),
				)
			}
			return
		}

		if isDone {
			kit.IconBox(tok, lucide.Check(), tok.SuccessText)
			doneTxt := fmt.Sprintf("已完成计时（计划 %s）", plannedLbl)
			if tr.ActualSec != nil && *tr.ActualSec > 0 {
				doneTxt = fmt.Sprintf("已完成计时 · 实测 %s（计划 %s）", asterdoc.FormatTimerClockHMS(*tr.ActualSec), plannedLbl)
			}
			ui.Text(doneTxt).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Medium),
				style.FontFeatures("tnum"),
				style.TextColor(tok.SuccessText),
			)
			return
		}

		// Running or Paused: live countdown + Pause/Resume + Complete
		kit.IconBox(tok, lucide.Timer(), tok.Accent)
		ui.Dynamic(func() {
			nowTick := time.Now()
			if liveTickSig != nil {
				nowTick = liveTickSig.Get()
			}
			elapsed := asterdoc.RunTimerElapsedSec(tr, nowTick)
			clockTxt, over := formatRunTimerClockText(tr, elapsed)
			clockCol := tok.Accent
			if over {
				clockCol = tok.WarningText
			} else if isPaused {
				clockCol = tok.TextMuted
			}
			ui.Text(clockTxt).Style(
				style.FontSize(float32(tok.TextSection)),
				style.FontWeight(style.Semibold),
				style.FontFeatures("tnum"),
				style.TextColor(clockCol),
				style.SingleLine(true),
			)
		})
		ui.Text("目标 "+plannedLbl).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontFeatures("tnum"),
			style.TextColor(tok.TextMuted),
		)
		ui.Spacer()
		if !readOnly {
			toggleLbl := "暂停"
			if isPaused {
				toggleLbl = "继续"
			}
			components.Button(toggleLbl, components.ButtonSecondary).Key("run-step-timer-toggle:" + baseKey).Style(style.MinHeight(btnMinH)).OnClick(func() {
				if a.rejectIfSealedForRun(relPath) {
					return
				}
				var err error
				if isRunning {
					err = asterdoc.PauseRunTimer(run, op.OperationID, time.Now())
				} else {
					err = asterdoc.StartRunTimer(run, op.OperationID, time.Now())
				}
				if err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
			components.Button("结束计时", components.ButtonGhost).Key("run-step-timer-done:" + baseKey).Style(style.MinHeight(btnMinH)).OnClick(func() {
				if a.rejectIfSealedForRun(relPath) {
					return
				}
				if err := asterdoc.CompleteRunTimer(run, op.OperationID, time.Now()); err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})
		}
	})
}

func (a *app) renderRunLiveTimerPanel(tok theme.Tokens, relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord, liveTickSig *ui.Signal[time.Time], mobileRun bool) {
	if op == nil || op.Timer == nil {
		return
	}
	baseKey := run.RunID + ":" + op.OperationID
	tr := op.Timer
	isCompleted := op.Status == asterdoc.RunOpCompleted || tr.Status == "completed"
	isRunning := tr.Status == "running"
	readOnly := run.Status != asterdoc.RunStatusRunning

	defaultMin := ""
	if tr.ActualSec != nil {
		defaultMin = strconv.Itoa(*tr.ActualSec / 60)
	}
	timerSig := a.runInputSig("timer-min:"+baseKey, defaultMin)
	noteSig := a.runInputSig("timer-note:"+baseKey, "")
	reasonSig := a.runInputSig("timer-amend-reason:"+baseKey, "")
	manualOpenSig := getRunBoolSig("timer-manual:"+baseKey, false)

	btnMinH := float32(tok.Spacing32)
	if mobileRun {
		a.renderMobilePrecisionTimerRing(tok, relPath, run, op, liveTickSig, timerSig, noteSig, reasonSig, manualOpenSig)
		return
	}

	ui.Column().Key("run-live-timer:"+baseKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(0),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			if !isCompleted && !readOnly {
				playLabel := "开始"
				playIcon := lucide.Play()
				playBg := tok.Surface
				playFg := tok.Text
				playBorder := tok.BorderSubtle
				if isRunning {
					playLabel = "暂停"
					playIcon = lucide.Pause()
					playBg = tok.AccentSoftBg
					playFg = tok.Accent
					playBorder = tok.Accent.Alpha(0.35)
				}
				playBtn := ui.ButtonBase().Key("run-timer-play:"+baseKey).Label(playLabel).Style(
					style.MinHeight(btnMinH),
					style.Padding(0, float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(playBg),
					style.BorderWidth(1),
					style.BorderColor(playBorder),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Gap(float32(tok.Spacing4)),
					style.NoShrink(true),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				)
				theme.ApplyTactilePress(playBtn)
				playBtn.Children(func() {
					kit.IconBox(tok, playIcon, playFg)
					ui.Text(playLabel).Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(style.Medium),
						style.TextColor(playFg),
						style.SingleLine(true),
					)
				})
				playBtn.OnClick(func() {
					if a.rejectIfSealedForRun(relPath) {
						return
					}
					var err error
					if isRunning {
						err = asterdoc.PauseRunTimer(run, op.OperationID, time.Now())
					} else {
						err = asterdoc.StartRunTimer(run, op.OperationID, time.Now())
					}
					if err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			}

			ui.Dynamic(func() {
				nowTick := time.Now()
				if liveTickSig != nil {
					nowTick = liveTickSig.Get()
				}
				elapsed := asterdoc.RunTimerElapsedSec(tr, nowTick)
				clockTxt, over := formatRunTimerClockText(tr, elapsed)
				clockCol := tok.Text
				if isRunning {
					clockCol = tok.Accent
				}
				if over {
					clockCol = tok.WarningText
				} else if isCompleted {
					clockCol = tok.SuccessText
				}
				ui.Text(clockTxt).Style(
					style.FontSize(float32(tok.TextSection)),
					style.FontWeight(style.Semibold),
					style.FontFeatures("tnum"),
					style.TextColor(clockCol),
					style.SingleLine(true),
				)
			})

			if tr.PlannedSec > 0 {
				ui.Text("计划 "+asterdoc.FormatTimerPlannedLabel(tr.PlannedSec)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontFeatures("tnum"),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
			}
			if tr.ActionKind == "wait" {
				kit.Badge("等待", components.BadgeNeutral)
			} else if tr.ActionKind == "hands_on" {
				kit.Badge("人工操作", components.BadgeNeutral)
			}

			ui.Spacer()

			if !isCompleted && !readOnly && (isRunning || tr.Status == "paused" || tr.AccumulatedSec > 0) {
				finishBtn := ui.ButtonBase().Key("run-timer-finish:"+baseKey).Label("结束计时").Style(
					style.MinHeight(btnMinH),
					style.Padding(0, float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Gap(float32(tok.Spacing4)),
					style.NoShrink(true),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				)
				theme.ApplyTactilePress(finishBtn)
				finishBtn.Children(func() {
					kit.IconBox(tok, lucide.Check(), tok.Text)
					ui.Text("结束计时").Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})
				finishBtn.OnClick(func() {
					if a.rejectIfSealedForRun(relPath) {
						return
					}
					if err := asterdoc.CompleteRunTimer(run, op.OperationID, time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			}

			manualLbl := func() string {
				if manualOpenSig.Get() {
					return "收起补录"
				}
				return "手工补录"
			}
			components.Button(manualLbl, components.ButtonGhost).OnClick(func() {
				manualOpenSig.Set(!manualOpenSig.Peek())
				a.invalidateUI()
			})
		})

		ui.Show(manualOpenSig.Get, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
				ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("实测耗时 (分钟)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(timerSig).Placeholder("如 30").Key("run-timer-min:" + baseKey).Label("实测耗时 (分钟)")
					styleRunRecessedInput(tok, ti)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("计时备注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(noteSig).Placeholder("可选").Key("run-timer-note:" + baseKey).Label("计时备注")
					styleRunRecessedInput(tok, ti)
				})
				if op.Status == asterdoc.RunOpCompleted {
					ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("计时更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ti := ui.TextInputBase(reasonSig).Placeholder("必填").Key("run-timer-amend-reason:" + baseKey).Label("计时更正原因")
						styleRunRecessedInput(tok, ti)
					})
					components.Button("更正耗时记录", components.ButtonSecondary).OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						mins, err := strconv.Atoi(strings.TrimSpace(timerSig.Peek()))
						if err != nil {
							a.setRunError(relPath, "实测耗时 (分钟) 必须为整数")
							a.invalidateUI()
							return
						}
						if err := asterdoc.AmendRunTimerActual(run, op.OperationID, mins*60, noteSig.Peek(), reasonSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				} else {
					components.Button("记录耗时", components.ButtonSecondary).OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						mins, err := strconv.Atoi(strings.TrimSpace(timerSig.Peek()))
						if err != nil {
							a.setRunError(relPath, "实测耗时 (分钟) 必须为整数")
							a.invalidateUI()
							return
						}
						if err := asterdoc.RecordRunTimerActual(run, op.OperationID, mins*60, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		})
	})
}

func (a *app) renderMobilePrecisionTimerRing(
	tok theme.Tokens,
	relPath string,
	run *asterdoc.ScientificRun,
	op *asterdoc.RunOperationRecord,
	liveTickSig *ui.Signal[time.Time],
	timerSig *ui.Signal[string],
	noteSig *ui.Signal[string],
	reasonSig *ui.Signal[string],
	manualOpenSig *ui.Signal[bool],
) {
	baseKey := run.RunID + ":" + op.OperationID
	tr := op.Timer
	isCompleted := op.Status == asterdoc.RunOpCompleted || tr.Status == "completed"
	isRunning := tr.Status == "running"
	readOnly := run.Status != asterdoc.RunStatusRunning
	canFinish := !isCompleted && !readOnly && (isRunning || tr.Status == "paused" || tr.AccumulatedSec > 0)

	ui.Column().Key("run-live-timer:"+baseKey).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing16)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing16)),
	).Children(func() {
		// Signature 168x168 Monochrome Precision Circular Dial
		ui.Dynamic(func() {
			nowTick := time.Now()
			if liveTickSig != nil {
				nowTick = liveTickSig.Get()
			}
			elapsed := asterdoc.RunTimerElapsedSec(tr, nowTick)
			over := false
			overSec := 0
			if tr.PlannedSec > 0 && elapsed > tr.PlannedSec {
				over = true
				overSec = elapsed - tr.PlannedSec
			} else if tr.PlannedSec > 0 && tr.OvertimeSec > 0 {
				over = true
				overSec = tr.OvertimeSec
			}

			var frac float32
			if isCompleted {
				frac = 1
			} else if tr.PlannedSec > 0 {
				frac = float32(elapsed) / float32(tr.PlannedSec)
				if frac < 0 {
					frac = 0
				} else if frac > 1 {
					frac = 1
				}
			} else if elapsed > 0 {
				frac = float32(elapsed%60) / 60.0
			}

			mainClock := asterdoc.FormatTimerClockHMS(elapsed)
			clockCol := tok.Text
			subCol := tok.TextMuted
			arcCol := tok.Text
			if over {
				clockCol = tok.WarningText
				subCol = tok.WarningText
				arcCol = tok.Warning
			} else if isCompleted {
				clockCol = tok.SuccessText
				arcCol = tok.Success
			}

			subtitle := "自由计时"
			if over && overSec > 0 {
				subtitle = fmt.Sprintf("+%s · 目标 %s", asterdoc.FormatTimerPlannedLabel(overSec), asterdoc.FormatTimerPlannedLabel(tr.PlannedSec))
			} else if tr.PlannedSec > 0 {
				plannedLbl := asterdoc.FormatTimerPlannedLabel(tr.PlannedSec)
				if tr.ActionKind == "wait" {
					subtitle = "等待 · 目标 " + plannedLbl
				} else if tr.ActionKind == "hands_on" {
					subtitle = "人工操作 · 目标 " + plannedLbl
				} else {
					subtitle = "目标 " + plannedLbl
				}
			} else if tr.ActionKind == "wait" {
				subtitle = "等待 · 自由计时"
			}

			statusLbl := "待开始"
			statusDotCol := tok.BorderStrong
			if isCompleted {
				statusLbl = "已完成"
				statusDotCol = tok.Success
			} else if isRunning {
				statusLbl = "进行中"
				statusDotCol = tok.Text
				if over {
					statusDotCol = tok.Warning
				}
			} else if tr.Status == "paused" || tr.AccumulatedSec > 0 {
				statusLbl = "已暂停"
				statusDotCol = tok.Warning
			}

			const dialSize float32 = 168
			ui.Box().
				Key("mob-timer-dial:"+baseKey).
				Label(fmt.Sprintf("%s %s %s", statusLbl, mainClock, subtitle)).
				Style(
					style.Width(dialSize),
					style.Height(dialSize),
					style.NoShrink(true),
				).
				Draw(func(p *ui.Painter, r ui.Rect) {
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					tickOuterR := dialSize*0.5 - 3
					for i := 0; i < 12; i++ {
						ang := float64(i)*30.0*math.Pi/180.0 - math.Pi/2
						tickLen := float32(4)
						tickCol := tok.HairlineDivider
						if i%3 == 0 {
							tickLen = 7
							tickCol = tok.BorderStrong.Alpha(0.55)
						}
						rIn := tickOuterR - tickLen
						x0 := cx + rIn*float32(math.Cos(ang))
						y0 := cy + rIn*float32(math.Sin(ang))
						x1 := cx + tickOuterR*float32(math.Cos(ang))
						y1 := cy + tickOuterR*float32(math.Sin(ang))
						p.Line(x0, y0, x1, y1, 1, tickCol)
					}

					trackR := dialSize*0.5 - 16
					track := &ui.Path{}
					track.Circle(cx, cy, trackR)
					p.StrokePath(track, 4, tok.BorderSubtle)

					if frac > 0 {
						arc := &ui.Path{}
						arc.Circle(cx, cy, trackR).Trim(0, frac).Cap(ui.RoundCap)
						p.Transform(ui.Rotation(-90).Around(cx, cy), func() {
							p.StrokePath(arc, 4, arcCol)
						})
					}
				}).
				Children(func() {
					ui.Column().IgnoreInput(true).Style(
						style.Position(style.Absolute),
						style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Gap(float32(tok.Spacing4)),
					).Children(func() {
						ui.Text(mainClock).Style(
							style.FontSize(float32(tok.TextPage)),
							style.FontWeight(style.Bold),
							style.FontFeatures("tnum"),
							style.TextColor(clockCol),
							style.SingleLine(true),
						)
						ui.Text(subtitle).Style(
							style.MaxWidth(116),
							style.TextAlign(style.Center),
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(subCol),
						)
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Box().Style(
								style.Width(6),
								style.Height(6),
								style.Radius(float32(tok.PillRadius)),
								style.Background(statusDotCol),
								style.NoShrink(true),
							)
							ui.Text(statusLbl).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						})
					})
				})
		})

		// 3-button gloved-hand horizontal control row (48dp height)
		ctrlH := float32(tok.Spacing48)
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			finishFg := tok.Text
			if !canFinish {
				finishFg = tok.TextMuted.Alpha(0.45)
			}
			finishBtn := ui.ButtonBase().
				Key("run-timer-finish:"+baseKey).
				Label("结束计时").
				Disabled(!canFinish).
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.MinHeight(ctrlH),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				)
			theme.ApplyTactilePress(finishBtn)
			finishBtn.Children(func() {
				ui.Text("结束计时").Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(finishFg),
					style.SingleLine(true),
				)
			})
			finishBtn.OnClick(func() {
				if !canFinish || a.rejectIfSealedForRun(relPath) {
					return
				}
				mygo.Haptics.Success()
				if err := asterdoc.CompleteRunTimer(run, op.OperationID, time.Now()); err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})

			playDisabled := isCompleted || readOnly
			playLabel := "开始"
			playIcon := lucide.Play()
			playBg := tok.Text
			playFg := tok.Surface
			playBorderW := float32(0)
			playBorderCol := style.Transparent
			if isCompleted {
				playLabel = "已完成"
				playIcon = lucide.Check()
				playBg = tok.Elevated
				playFg = tok.TextMuted
			} else if isRunning {
				playLabel = "暂停"
				playIcon = lucide.Pause()
				playBg = tok.Surface
				playFg = tok.Text
				playBorderW = 1
				playBorderCol = tok.Text
			} else if readOnly {
				playBg = tok.Elevated
				playFg = tok.TextMuted
			}
			playBtn := ui.ButtonBase().
				Key("run-timer-play:"+baseKey).
				Label(playLabel).
				Disabled(playDisabled).
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.MinHeight(ctrlH),
					style.Padding(0, float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(playBg),
					style.BorderWidth(playBorderW),
					style.BorderColor(playBorderCol),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Gap(float32(tok.Spacing4)),
					style.Cursor(style.CursorPointer),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				)
			theme.ApplyTactilePress(playBtn)
			playBtn.Children(func() {
				kit.IconBox(tok, playIcon, playFg)
				ui.Text(playLabel).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.TextColor(playFg),
					style.SingleLine(true),
				)
			})
			playBtn.OnClick(func() {
				if playDisabled || a.rejectIfSealedForRun(relPath) {
					return
				}
				var err error
				if isRunning {
					mygo.Haptics.Light()
					err = asterdoc.PauseRunTimer(run, op.OperationID, time.Now())
				} else {
					mygo.Haptics.Medium()
					err = asterdoc.StartRunTimer(run, op.OperationID, time.Now())
				}
				if err != nil {
					a.setRunError(relPath, err.Error())
					a.invalidateUI()
					return
				}
				a.saveUpdatedRun(relPath, run)
			})

			manualLbl := func() string {
				if manualOpenSig.Get() {
					return "收起补录"
				}
				return "手工补录"
			}
			manualBtn := ui.ButtonBase().
				Key("run-timer-manual-toggle:"+baseKey).
				Label("手工补录").
				Style(
					style.Grow(1),
					style.MinWidth(0),
					style.MinHeight(ctrlH),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Cursor(style.CursorPointer),
					style.Hover(style.Background(tok.GhostHover)),
				)
			theme.ApplyTactilePress(manualBtn)
			manualBtn.Children(func() {
				ui.Text(manualLbl).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
			})
			manualBtn.OnClick(func() {
				mygo.Haptics.Light()
				manualOpenSig.Set(!manualOpenSig.Peek())
				a.invalidateUI()
			})
		})

		ui.Show(manualOpenSig.Get, func() {
			initTotalMin := 10
			if parsed, err := strconv.Atoi(strings.TrimSpace(timerSig.Peek())); err == nil && parsed >= 0 {
				initTotalMin = parsed
			} else if tr.PlannedSec > 0 {
				initTotalMin = (tr.PlannedSec + 30) / 60
			}
			initH := initTotalMin / 60
			if initH > 23 {
				initH = 23
			}
			initM := initTotalMin % 60
			hrSig := getRunIntSig("mob-timer-wheel-hr:"+baseKey, initH)
			minSig := getRunIntSig("mob-timer-wheel-min:"+baseKey, initM)

			hourItems := make([]string, 24)
			for i := 0; i < 24; i++ {
				hourItems[i] = fmt.Sprintf("%02d 时", i)
			}
			minItems := make([]string, 60)
			for i := 0; i < 60; i++ {
				minItems[i] = fmt.Sprintf("%02d 分", i)
			}

			// Keep timerSig synced whenever user spins either native mobile.Wheel
			syncWheelToSig := func() {
				tot := hrSig.Peek()*60 + minSig.Peek()
				nextStr := strconv.Itoa(tot)
				if strings.TrimSpace(timerSig.Peek()) != nextStr {
					timerSig.Set(nextStr)
				}
			}
			ui.Watch(hrSig.Get, func(_, _ int) { syncWheelToSig() })
			ui.Watch(minSig.Get, func(_, _ int) { syncWheelToSig() })

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			ui.Column().Key("mob-timer-manual-panel:"+baseKey).Style(
				style.Width(style.Fill),
				style.Gap(float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing4), 0, 0, 0),
			).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ui.Text("拨动滚轮选择实测耗时").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Text(func() string {
						h, m := hrSig.Get(), minSig.Get()
						tot := h*60 + m
						if h > 0 {
							return fmt.Sprintf("%d 小时 %d 分（%d min）", h, m, tot)
						}
						return fmt.Sprintf("%d 分钟", tot)
					}).Key("mob-timer-wheel-readout:"+baseKey).Style(
						style.FontSize(float32(tok.TextData)),
						style.FontWeight(style.Semibold),
						style.FontFeatures("tnum"),
						style.TextColor(tok.Text),
					)
				})

				// Native MyGo dual mobile.Wheel drum pickers (gloved-hand friendly)
				ui.Row().Key("mob-timer-wheels:"+baseKey).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
					style.Gap(float32(tok.Spacing4)),
					style.Align(style.Center),
				).Children(func() {
					mobile.Wheel(hrSig, hourItems).Key("mob-timer-wheel-hr:" + baseKey).Label("耗时小时滚轮")
					mobile.Wheel(minSig, minItems).Key("mob-timer-wheel-min:" + baseKey).Label("耗时分钟滚轮")
				})

				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("计时备注").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(noteSig).Placeholder("可选").Key("run-timer-note:" + baseKey).Label("计时备注")
					styleRunRecessedInput(tok, ti)
				})
				if op.Status == asterdoc.RunOpCompleted {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("计时更正原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ti := ui.TextInputBase(reasonSig).Placeholder("必填").Key("run-timer-amend-reason:" + baseKey).Label("计时更正原因")
						styleRunRecessedInput(tok, ti)
					})
					btn := components.Button("更正耗时记录", components.ButtonSecondary).Key("mob-timer-amend-btn:" + baseKey).Style(style.Width(style.Fill), style.MinHeight(ctrlH))
					btn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						mins := hrSig.Peek()*60 + minSig.Peek()
						if err := asterdoc.AmendRunTimerActual(run, op.OperationID, mins*60, noteSig.Peek(), reasonSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						manualOpenSig.Set(false)
						a.saveUpdatedRun(relPath, run)
					})
				} else {
					btn := components.Button("记录耗时", components.ButtonSecondary).Key("mob-timer-record-btn:" + baseKey).Style(style.Width(style.Fill), style.MinHeight(ctrlH))
					btn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						mins := hrSig.Peek()*60 + minSig.Peek()
						if err := asterdoc.RecordRunTimerActual(run, op.OperationID, mins*60, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						mygo.Haptics.Success()
						manualOpenSig.Set(false)
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		})
	})
}

func (a *app) renderRunExecutionFooter(relPath string, run *asterdoc.ScientificRun, op *asterdoc.RunOperationRecord) {
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	mobileRun := runHeatmapMobile()
	baseKey := run.RunID + ":" + op.OperationID
	allOpsFinished := len(run.Operations) > 0
	for i := range run.Operations {
		if run.Operations[i].Status != asterdoc.RunOpCompleted && run.Operations[i].Status != asterdoc.RunOpSkipped {
			allOpsFinished = false
			break
		}
	}

	showVol := op.Kind == "seeding" || op.Kind == "ratio_dilution" || op.PlannedVolumeUL > 0
	defaultActual := ""
	if op.ActualVolumeUL != nil {
		defaultActual = strconv.FormatFloat(*op.ActualVolumeUL, 'f', -1, 64)
	}
	volSig := a.runInputSig("actual-vol:"+baseKey, defaultActual)
	noteDraftKey := "actual-note:" + baseKey
	noteFBKey := "actual-note-fb:" + baseKey
	noteSig := a.runInputSig(noteDraftKey, firstNonEmptyRun(runNoteDraftByKey[noteDraftKey], op.ActualNote))

	syncDayAfterAdvance := func() {
		daySig, exists := a.runInputSigs["run-day-filter:"+run.RunID]
		if !exists || daySig == nil || strings.TrimSpace(daySig.Peek()) == "all" {
			return
		}
		for i := range run.Operations {
			if run.Operations[i].OperationID == run.ActiveOperationID && run.Operations[i].DayOffset != nil {
				daySig.Set(strconv.Itoa(*run.Operations[i].DayOffset))
				return
			}
		}
	}

	footerBar := ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
	)
	kit.ApplyElevation(footerBar, tok, kit.ElevationCard)
	footerBar.Children(func() {
		if mobileRun {
			unfinishedCount := 0
			for i := range run.Operations {
				if run.Operations[i].Status != asterdoc.RunOpCompleted && run.Operations[i].Status != asterdoc.RunOpSkipped {
					unfinishedCount++
				}
			}
			isFinalOp := allOpsFinished || (op.Status != asterdoc.RunOpCompleted && op.Status != asterdoc.RunOpSkipped && unfinishedCount <= 1)

			if showVol {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("实测总用量 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(volSig).Placeholder("可选，如 1950").Key("run-act-vol:" + baseKey).Label("实测用量 (µL)")
					styleRunRecessedInput(tok, ti)
				})
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("执行备注 / 偏离说明").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ti := ui.TextAreaBase(noteSig).Placeholder("记录实际操作观察或偏离").Lines(3, 6).Key("run-act-note:" + baseKey).Label("执行备注或偏离说明")
				styleRunRecessedInput(tok, ti, style.MinHeight(float32(tok.Spacing48+tok.Spacing16)))
				ti.OnChange(func() {
					cur := noteSig.Peek()
					runNoteDraftByKey[noteDraftKey] = cur
					if strings.TrimSpace(cur) != "" {
						delete(runDeviationFeedbackByKey, noteFBKey)
					}
				})
				ti.OnFocus(func(focused bool) {
					if !focused {
						runNoteDraftByKey[noteDraftKey] = noteSig.Peek()
					}
				})
			})

			// Clean 2-row thumb layout: secondary compact row (44dp) + full-width 48dp primary CTA
			secH := float32(tok.Spacing32 + tok.Spacing12)
			priH := float32(tok.Spacing48)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				devBtn := components.Button("记录偏离", components.ButtonSecondary).Key("run-submit-dev:" + baseKey).Style(
					style.Grow(1),
					style.MinWidth(0),
					style.MinHeight(secH),
					style.Padding(0, float32(tok.Spacing12)),
				)
				theme.ApplyTactilePress(devBtn)
				devBtn.OnClick(func() {
					clearRunOpAdvanceCooldown(run.RunID)
					a.recordRunDeviation(relPath, run, op.OperationID, "deviation", noteSig, noteDraftKey, noteFBKey)
				})
				if op.Status != asterdoc.RunOpCompleted {
					skipBtn := components.Button("跳过", components.ButtonGhost).Style(
						style.Grow(1),
						style.MinWidth(0),
						style.MinHeight(secH),
						style.Padding(0, float32(tok.Spacing12)),
					)
					theme.ApplyTactilePress(skipBtn)
					skipBtn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						if !canRunOpAdvance(run, op.OperationID) {
							return
						}
						if err := asterdoc.SkipRunOperation(run, op.OperationID, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						recordRunOpAdvance(run, op.OperationID)
						syncDayAfterAdvance()
						a.saveUpdatedRun(relPath, run)
					})
				}
			})

			if op.Status == asterdoc.RunOpCompleted && !allOpsFinished {
				amendBtn := components.Button("更正实测记录", components.ButtonSecondary).Style(
					style.Width(style.Fill),
					style.MinHeight(priH),
					style.Padding(0, float32(tok.Spacing16)),
				)
				theme.ApplyTactilePress(amendBtn)
				amendBtn.OnClick(func() {
					if a.rejectIfSealedForRun(relPath) {
						return
					}
					clearRunOpAdvanceCooldown(run.RunID)
					var actualPtr *float64
					var mode asterdoc.RunActualConfirmation
					if showVol {
						if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
							v, err := strconv.ParseFloat(raw, 64)
							if err != nil || math.IsNaN(v) || v == 0 {
								a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
								a.invalidateUI()
								return
							}
							actualPtr = &v
							mode = asterdoc.ActualMeasured
						}
					}
					if err := asterdoc.AmendRunOperationActual(run, op.OperationID, mode, actualPtr, noteSig.Peek(), noteSig.Peek(), time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					a.saveUpdatedRun(relPath, run)
				})
			} else {
				ctaLabel := "完成本步，下一步 →"
				if isFinalOp {
					ctaLabel = "完成本次执行"
				}
				ctaVariant := components.ButtonPrimary
				if run.Status != asterdoc.RunStatusRunning {
					ctaVariant = components.ButtonSecondary
				}
				doneBtn := components.Button(ctaLabel, ctaVariant).Style(
					style.Width(style.Fill),
					style.MinHeight(priH),
					style.Padding(0, float32(tok.Spacing16)),
				)
				theme.ApplyTactilePress(doneBtn)
				doneBtn.OnClick(func() {
					if a.rejectIfSealedForRun(relPath) {
						return
					}
					if allOpsFinished {
						a.completeRunAndSyncStage(relPath, run)
						return
					}
					if !canRunOpAdvance(run, op.OperationID) {
						return
					}
					var actualPtr *float64
					if showVol {
						if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
							v, err := strconv.ParseFloat(raw, 64)
							if err != nil || math.IsNaN(v) || v == 0 {
								a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
								a.invalidateUI()
								return
							}
							actualPtr = &v
						}
					}
					if err := asterdoc.CompleteRunOperationWithConfirm(run, op.OperationID, "", actualPtr, noteSig.Peek(), time.Now()); err != nil {
						a.setRunError(relPath, err.Error())
						a.invalidateUI()
						return
					}
					recordRunOpAdvance(run, op.OperationID)
					mygo.Haptics.Success()
					syncDayAfterAdvance()
					a.saveUpdatedRun(relPath, run)
				})
			}
			if fb, ok := runDeviationFeedbackByKey[noteFBKey]; ok && fb.msg != "" {
				tone := kit.BannerSuccess
				icon := lucide.Check()
				if fb.isErr {
					tone = kit.BannerDanger
					icon = lucide.TriangleAlert()
				}
				kit.InlineBanner(tok, icon, tone, fb.msg, "", nil)
			}
			return
		}

		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
			if showVol {
				ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("实测总用量 (µL)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ti := ui.TextInputBase(volSig).Placeholder("可选，如 1950").Key("run-act-vol:" + baseKey).Label("实测用量 (µL)")
					styleRunRecessedInput(tok, ti)
				})
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.5), style.MaxWidth(340), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("执行备注 / 偏离说明").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					if op.Status != asterdoc.RunOpCompleted && op.Status != asterdoc.RunOpSkipped {
						for _, reason := range []string{"设备故障", "样本不足", "方案调整"} {
							rText := reason
							chip := ui.ButtonBase().Key("skip-reason-chip:" + baseKey + ":" + rText).Label("填入跳过原因 " + rText).Style(
								style.Padding(1, float32(tok.Spacing4)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(tok.Elevated),
								style.BorderWidth(0),
								style.Hover(style.Background(tok.GhostHover)),
							)
							chip.Children(func() {
								ui.Text(rText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
							chip.OnClick(func() {
								noteSig.Set(rText)
								runNoteDraftByKey[noteDraftKey] = rText
							})
						}
					}
				})
				ti := ui.TextInputBase(noteSig).Placeholder("记录实际操作观察或偏离").Key("run-act-note:" + baseKey).Label("执行备注或偏离说明")
				styleRunRecessedInput(tok, ti)
				ti.OnChange(func() {
					cur := noteSig.Peek()
					runNoteDraftByKey[noteDraftKey] = cur
					if strings.TrimSpace(cur) != "" {
						delete(runDeviationFeedbackByKey, noteFBKey)
					}
				})
				ti.OnFocus(func(focused bool) {
					if !focused {
						runNoteDraftByKey[noteDraftKey] = noteSig.Peek()
					}
				})
			})
			ui.Spacer()
			ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.NoShrink(true)).Children(func() {
				devBtn := components.Button("记录偏离", components.ButtonSecondary).Key("run-submit-dev:" + baseKey).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
				theme.ApplyTactilePress(devBtn)
				devBtn.OnClick(func() {
					clearRunOpAdvanceCooldown(run.RunID)
					a.recordRunDeviation(relPath, run, op.OperationID, "deviation", noteSig, noteDraftKey, noteFBKey)
				})
				if op.Status == asterdoc.RunOpCompleted {
					amendBtn := components.Button("更正实测记录", components.ButtonSecondary).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					if mobileRun {
						amendBtn.Style(style.MinHeight(float32(tok.Spacing48)))
					}
					theme.ApplyTactilePress(amendBtn)
					amendBtn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						clearRunOpAdvanceCooldown(run.RunID)
						var actualPtr *float64
						var mode asterdoc.RunActualConfirmation
						if showVol {
							if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
								v, err := strconv.ParseFloat(raw, 64)
								if err != nil || math.IsNaN(v) || v == 0 {
									a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
									a.invalidateUI()
									return
								}
								actualPtr = &v
								mode = asterdoc.ActualMeasured
							}
						}
						if err := asterdoc.AmendRunOperationActual(run, op.OperationID, mode, actualPtr, noteSig.Peek(), noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						a.saveUpdatedRun(relPath, run)
					})
				} else {
					planBtn := components.Button("确认按计划", components.ButtonGhost).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					theme.ApplyTactilePress(planBtn)
					planBtn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						if !canRunOpAdvance(run, op.OperationID) {
							return
						}
						if err := asterdoc.CompleteRunOperationWithConfirm(run, op.OperationID, asterdoc.ActualConfirmedAsPlanned, nil, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						recordRunOpAdvance(run, op.OperationID)
						syncDayAfterAdvance()
						a.saveUpdatedRun(relPath, run)
					})
					skipBtn := components.Button("跳过", components.ButtonGhost).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)))
					theme.ApplyTactilePress(skipBtn)
					skipBtn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						if !canRunOpAdvance(run, op.OperationID) {
							return
						}
						if err := asterdoc.SkipRunOperation(run, op.OperationID, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						recordRunOpAdvance(run, op.OperationID)
						syncDayAfterAdvance()
						a.saveUpdatedRun(relPath, run)
					})
					primaryOpBtn := components.ButtonPrimary
					if run.Status != asterdoc.RunStatusRunning || allOpsFinished {
						primaryOpBtn = components.ButtonSecondary
					}
					doneBtn := components.Button("完成当前操作", primaryOpBtn).Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)))
					if mobileRun {
						doneBtn.Style(style.MinHeight(float32(tok.Spacing48)))
					}
					theme.ApplyTactilePress(doneBtn)
					doneBtn.OnClick(func() {
						if a.rejectIfSealedForRun(relPath) {
							return
						}
						if !canRunOpAdvance(run, op.OperationID) {
							return
						}
						var actualPtr *float64
						if showVol {
							if raw := strings.TrimSpace(volSig.Peek()); raw != "" {
								v, err := strconv.ParseFloat(raw, 64)
								if err != nil || math.IsNaN(v) || v == 0 {
									a.setRunError(relPath, "实测用量 (µL) 必须大于 0")
									a.invalidateUI()
									return
								}
								actualPtr = &v
							}
						}
						if err := asterdoc.CompleteRunOperationWithConfirm(run, op.OperationID, "", actualPtr, noteSig.Peek(), time.Now()); err != nil {
							a.setRunError(relPath, err.Error())
							a.invalidateUI()
							return
						}
						recordRunOpAdvance(run, op.OperationID)
						syncDayAfterAdvance()
						a.saveUpdatedRun(relPath, run)
					})
				}
			})
		})
	})
}

type compactWellSlot struct {
	ID      string
	MatchID string
	Sub     string
	Meta    string
	GroupID string
	Role    string
}

func renderRunCompactWellSlotStrip(
	tok theme.Tokens,
	plate *asterdoc.Plate,
	coreP *coreasterdoc.Plate,
	run *asterdoc.ScientificRun,
	cols int,
	idxMap map[string]int,
	lblMap map[string]string,
	excludedSet map[string]bool,
	wellSig *ui.Signal[string],
	onSelect func(),
) {
	var slots []compactWellSlot
	emptyCount := 0

	if gel, ok := coreasterdoc.ParseGelLanesFromPlate(coreP); ok && len(gel.Lanes) > 0 {
		for _, ln := range gel.Lanes {
			sid := fmt.Sprintf("L%d", ln.LaneNo)
			matchID := strings.TrimSpace(ln.SlotKey)
			if matchID == "" {
				matchID = sid
			}
			meta := ""
			if ln.LoadVolUL > 0 {
				meta = fmt.Sprintf("%.0fµL", ln.LoadVolUL)
			}
			sub := firstNonEmptyRun(ln.Label, ln.SampleID, lblMap[ln.GroupID], ln.GroupID, ln.Role)
			slots = append(slots, compactWellSlot{
				ID:      sid,
				MatchID: matchID,
				Sub:     sub,
				Meta:    meta,
				GroupID: strings.TrimSpace(ln.GroupID),
				Role:    strings.TrimSpace(ln.Role),
			})
		}
		if gel.CombSlots > len(gel.Lanes) {
			emptyCount = gel.CombSlots - len(gel.Lanes)
		}
	} else {
		wellGroups := plate.WellGroups()
		if cols <= 0 {
			cols = 8
		}
		for c := 1; c <= cols; c++ {
			aKey := fmt.Sprintf("A%d", c)
			nKey := strconv.Itoa(c)
			key := aKey
			gid := strings.TrimSpace(wellGroups[aKey])
			if gid == "" && wellGroups[nKey] != "" {
				gid = strings.TrimSpace(wellGroups[nKey])
				key = nKey
			}
			sample := strings.TrimSpace(plate.Samples[aKey])
			if sample == "" && plate.Samples[nKey] != "" {
				sample = strings.TrimSpace(plate.Samples[nKey])
				key = nKey
			}
			role := strings.TrimSpace(plate.Roles[aKey])
			if role == "" && plate.Roles[nKey] != "" {
				role = strings.TrimSpace(plate.Roles[nKey])
				key = nKey
			}
			if gid == "" && sample == "" && role == "" {
				emptyCount++
				continue
			}
			slots = append(slots, compactWellSlot{
				ID:      key,
				MatchID: key,
				Sub:     firstNonEmptyRun(sample, lblMap[gid], gid, role),
				GroupID: gid,
				Role:    role,
			})
		}
	}

	ui.Row().Key("run-compact-well-strip:"+plate.ID).Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, sl := range slots {
			sl := sl
			groupCol := tok.BorderStrong
			if sl.GroupID != "" && !strings.EqualFold(sl.Role, "ladder") {
				if gc := plateui.GroupColorIndexed(sl.GroupID, idxMap, tok.Dark); gc.A > 0 {
					groupCol = gc
				} else {
					groupCol = tok.InfoText
				}
			} else if strings.EqualFold(sl.Role, "ladder") {
				groupCol = tok.InfoText
			}

			isSel := func() bool {
				curSel := strings.TrimSpace(wellSig.Get())
				return strings.EqualFold(curSel, sl.ID) || (sl.MatchID != "" && strings.EqualFold(curSel, sl.MatchID))
			}
			ws := run.WellStatuses[plate.ID][sl.ID]
			if !ws.Flagged && sl.MatchID != "" {
				ws = run.WellStatuses[plate.ID][sl.MatchID]
			}
			isFlagged := ws.Flagged
			isExcl := excludedSet[strings.ToUpper(sl.ID)] || (sl.MatchID != "" && excludedSet[strings.ToUpper(sl.MatchID)])

			baseBg := tok.Elevated
			baseBd := tok.BorderSubtle
			if isFlagged || isExcl {
				baseBg = tok.WarningBg
				baseBd = tok.Warning
			}

			btn := ui.ButtonBase().Key("run-well-slot:"+plate.ID+":"+sl.ID).Label(sl.ID).Style(
				style.MinWidth(float32(tok.Spacing48)+float32(tok.Spacing16)),
				style.MaxWidth(float32(tok.Spacing48)*2+float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(func() style.Color {
					if isSel() {
						return tok.InfoBg
					}
					return baseBg
				}),
				style.BorderWidth(1),
				style.BorderColor(func() style.Color {
					if isSel() {
						return tok.InfoText
					}
					return baseBd
				}),
				style.Hover(style.Background(tok.ElementHover)),
				ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
			)
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					ui.Box().Style(
						style.Width(style.Fill),
						style.Height(float32(tok.Spacing4)*0.75),
						style.Radius(float32(tok.PillRadius)),
						style.Background(groupCol),
					)
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text(sl.ID).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Semibold),
							style.FontFeatures("tnum"),
							style.TextColor(tok.Text),
							style.SingleLine(true),
						)
						ui.Spacer()
						if sl.Meta != "" {
							ui.Text(sl.Meta).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontFeatures("tnum"),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						}
					})
					if sl.Sub != "" {
						ui.Text(sl.Sub).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
							style.Ellipsis("…"),
						)
					}
				})
			})
			btn.OnClick(func() {
				if strings.EqualFold(strings.TrimSpace(wellSig.Peek()), sl.ID) {
					wellSig.Set("")
				} else {
					wellSig.Set(sl.ID)
				}
				if onSelect != nil {
					onSelect()
				}
			})
		}
		if len(slots) == 0 {
			ui.Text("暂无已分配槽位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		if emptyCount > 0 {
			kit.Badge(fmt.Sprintf("空余 %d 槽位", emptyCount), components.BadgeNeutral)
		}
	})
}

func runReviewPlateLabel(frozenDoc *asterdoc.Document, plateID string) string {
	pid := strings.TrimSpace(plateID)
	if frozenDoc != nil && pid != "" {
		for _, m := range asterdoc.FlattenModules(frozenDoc) {
			if m.ID != pid {
				continue
			}
			if m.Plate != nil && strings.TrimSpace(m.Plate.Title) != "" {
				return strings.TrimSpace(m.Plate.Title)
			}
			if m.Data != nil {
				if title, ok := m.Data["title"].(string); ok && strings.TrimSpace(title) != "" {
					return strings.TrimSpace(title)
				}
			}
		}
	}
	if pid == "" || strings.HasPrefix(pid, "blk-") || strings.HasPrefix(pid, "plate-") {
		return "实验孔板"
	}
	return pid
}

func runAmendFieldLabel(field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "actual", "actual_value", "calc":
		return "实测值"
	case "timer", "duration", "elapsed":
		return "耗时"
	case "readout", "plate_readout":
		return "读数"
	case "wells", "well_status":
		return "孔位状态"
	default:
		return "记录"
	}
}

func (a *app) renderScientificRunReviewPanel(relPath, docTitle, currentDesignSource string, runs []*asterdoc.ScientificRun) {
	if len(runs) == 0 {
		return
	}
	if a.reviewRunByDoc == nil {
		a.reviewRunByDoc = map[string]string{}
	}
	selectedID := strings.TrimSpace(a.reviewRunByDoc[relPath])
	var selectedRun *asterdoc.ScientificRun
	for _, r := range runs {
		if r.RunID == selectedID {
			selectedRun = r
			break
		}
	}
	if selectedRun == nil {
		selectedRun = runs[0]
		a.reviewRunByDoc[relPath] = selectedRun.RunID
	}

	rev := asterdoc.BuildRunReviewSummary(selectedRun, currentDesignSource)
	kpis := asterdoc.ComputeRunReviewKPIs(rev, selectedRun)
	convSum := computeRunConvergenceSummary(selectedRun, currentDesignSource)
	tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
	frozenDoc, _ := asterdoc.Parse(selectedRun.FrozenDesignSource)
	reviewReadOnly := rev.Status == asterdoc.RunStatusCompleted || rev.Status == asterdoc.RunStatusTerminated
	revProvOpenSig := a.runInputSig("rev-prov-open:"+selectedRun.RunID, "0")
	revFilterSig := a.runInputSig("rev-filter:"+selectedRun.RunID, "all")
	conclusionSig := a.runInputSig("rev-conclusion:"+selectedRun.RunID, selectedRun.Conclusion)
	nextIterSig := a.runInputSig("rev-next-iter:"+selectedRun.RunID, selectedRun.NextIterationNote)

	hasDevForOp := map[string]bool{}
	for _, d := range rev.Deviations {
		if d.OperationID != "" {
			hasDevForOp[d.OperationID] = true
		}
	}
	rawOpByID := map[string]*asterdoc.RunOperationRecord{}
	for i := range selectedRun.Operations {
		rawOpByID[selectedRun.Operations[i].OperationID] = &selectedRun.Operations[i]
	}

	mobileReview := runHeatmapMobile()
	ui.Column().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(980)).Children(func() {
			reviewRoot := ui.Column().Key("run-review-panel:"+selectedRun.RunID).Style(
				style.Width(style.Fill),
				style.Padding(0),
				style.Background(style.Transparent),
				style.BorderWidth(0),
				style.Gap(float32(tok.Spacing12)),
			)
			reviewRoot.Children(func() {
				renderCompleteBtn := func() {
					if rev.Status != asterdoc.RunStatusCompleted && rev.Status != asterdoc.RunStatusTerminated {
						btn := components.Button("完成本次执行", components.ButtonPrimary).OnClick(func() {
							a.completeRunAndSyncStage(relPath, selectedRun)
						})
						theme.ApplyTactilePress(btn)
					} else {
						btn := components.Button("重新开启", components.ButtonGhost).OnClick(func() {
							if a.rejectIfSealedForRun(relPath) {
								return
							}
							if err := asterdoc.ReopenRun(selectedRun, time.Now()); err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.applyRunLifecycleTransition(relPath, selectedRun, "in_progress")
						})
						theme.ApplyTactilePress(btn)
					}
				}
				provLbl := func() string {
					if revProvOpenSig.Get() == "1" {
						return "收起溯源"
					}
					return "溯源"
				}
				renderProvBtn := func() {
					btn := components.Button(provLbl, components.ButtonGhost).Tooltip(fmt.Sprintf("快照 %s · 实例 %s", rev.DesignSnapshotSHA, selectedRun.RunID)).OnClick(func() {
						if revProvOpenSig.Peek() == "1" {
							revProvOpenSig.Set("0")
						} else {
							revProvOpenSig.Set("1")
						}
						a.invalidateUI()
					})
					theme.ApplyTactilePress(btn)
				}
				if mobileReview {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Textf("第 %d 次执行 · 已锁定基准", rev.RunNumber).Style(
								style.FontSize(float32(tok.TextData)),
								style.FontWeight(style.Semibold),
								style.FontFeatures("tnum"),
								style.TextColor(tok.Text),
								style.Grow(1),
								style.MinWidth(0),
							)
							kit.Badge(runStatusShortLabel(rev.Status), runStatusBadgeTone(rev.Status))
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Textf("已完成 %d / %d", rev.CompletedCount, len(rev.Operations)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							renderProvBtn()
							ui.Spacer()
							renderCompleteBtn()
						})
					})
				} else {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Textf("第 %d 次执行", rev.RunNumber).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
							kit.Badge(runStatusShortLabel(rev.Status), runStatusBadgeTone(rev.Status))
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(lucide.Lock()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								ui.Text("已锁定基准").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							})
							ui.Textf("已完成 %d / %d", rev.CompletedCount, len(rev.Operations)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
							renderProvBtn()
						})
						renderCompleteBtn()
					})
				}

				ui.Show(func() bool { return revProvOpenSig.Get() == "1" }, func() {
					ui.Row().Key("rev-prov:"+selectedRun.RunID).Style(
						style.Width(style.Fill),
						style.Wrap(true),
						style.Align(style.Center),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Elevated),
						style.Gap(float32(tok.Spacing12)),
						theme.AccordionTransition(),
					).Children(func() {
						ui.Textf("实例标识：%s", selectedRun.RunID).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
						ui.Textf("快照摘要：%s", rev.DesignSnapshotSHA).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					})
				})

				if len(runs) > 1 {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("切换执行").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
						var revOpts []runSegOption
						for _, r := range runs {
							revOpts = append(revOpts, runSegOption{ID: r.RunID, Label: fmt.Sprintf("第 %d 次执行", r.RunNumber)})
						}
						renderRunSegmentedTrack(tok, "rev-run-switch:"+selectedRun.RunID, revOpts, selectedRun.RunID, func(runID string) {
							a.reviewRunByDoc[relPath] = runID
							a.invalidateUI()
						})
					})
				}

				if rev.Status == asterdoc.RunStatusTerminated {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "终止原因："+firstNonEmptyRun(rev.TerminationReason, "未记录"), "", nil)
				}
				diverged := runDesignDiverged(selectedRun, currentDesignSource)
				if diverged {
					kit.InlineBanner(tok, lucide.TriangleAlert(), kit.BannerWarning, "设计已更新，本次记录仍沿用锁定基准", "", nil)
				}
				pinnedPlanSrc := strings.TrimSpace(selectedRun.FrozenDesignSource)
				if pinnedPlanSrc == "" && strings.TrimSpace(selectedRun.DesignSnapshotSHA) != "" {
					if hm := a.historyManager(); hm != nil {
						if raw, err := hm.ReadSnapshotBySHA256(relPath, selectedRun.DesignSnapshotSHA); err == nil {
							pinnedPlanSrc = strings.TrimSpace(string(raw))
						}
					}
				}
				livePlanSrc := strings.TrimSpace(currentDesignSource)
				planDiffers := pinnedPlanSrc != "" && livePlanSrc != "" &&
					canonicalRunBaselineSource(pinnedPlanSrc) != canonicalRunBaselineSource(livePlanSrc)
				if diverged || planDiffers {
					diffOpenSig := getRunBoolSig("rev-plan-diff:"+selectedRun.RunID, false)
					ui.Column().Key("rev-plan-diff-box:"+selectedRun.RunID).Style(
						style.Width(style.Fill),
						style.Padding(float32(tok.Spacing4), 0),
						style.Gap(float32(tok.Spacing8)),
					).Children(func() {
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
						components.Collapsible("查看方案原文差异", diffOpenSig, func() {
							if !planDiffers {
								ui.Text("冻结快照与当前设计一致").Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
								)
								return
							}
							diffState := getRunReviewDiffState(selectedRun.RunID, pinnedPlanSrc, livePlanSrc)
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text("冻结方案 → 当前设计").Style(
										style.FontSize(float32(tok.TextMeta)),
										style.FontWeight(style.Medium),
										style.TextColor(tok.TextMuted),
									)
								})
								editor.DiffView(diffState).Style(style.Width(style.Fill))
							})
						})
					})
				}

				// Executive Plan vs Actual KPI Strip (flat recessed well, hairline-divided, tnum)
				maxOverTxt := "无"
				if kpis.MaxOvertimeSec > 0 {
					maxOverTxt = "+" + asterdoc.FormatTimerPlannedLabel(kpis.MaxOvertimeSec)
				}
				kpiStrip := ui.Row().Key("rev-kpi-strip:"+selectedRun.RunID).Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Align(style.Center),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.PanelRadius)),
					style.BorderWidth(0),
					style.Gap(float32(tok.Spacing16)),
				)
				theme.ApplyRecessedWell(kpiStrip, tok)
				kpiStrip.Children(func() {
					renderKPI := func(label, val string, warn bool) {
						valCol := tok.Text
						if warn {
							valCol = tok.WarningText
						}
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(valCol), style.SingleLine(true))
						})
					}
					renderKPI("偏离/观察", strconv.Itoa(kpis.DeviationCount), kpis.DeviationCount > 0)
					ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
					renderKPI("最大超时", maxOverTxt, kpis.MaxOvertimeSec > 0)
					ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
					renderKPI("已剔除孔", strconv.Itoa(kpis.ExcludedUnitCount), kpis.ExcludedUnitCount > 0)
					ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
					renderKPI("更正", strconv.Itoa(kpis.AmendmentCount), kpis.AmendmentCount > 0)
					if convSum.SkippedCount > 0 {
						ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
						renderKPI("跳过", strconv.Itoa(convSum.SkippedCount), true)
					}
					if convSum.AdHocCount > 0 {
						ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))
						renderKPI("临时加步", strconv.Itoa(convSum.AdHocCount), false)
					}
				})

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					craft.SharedPill(tok.Tokens, revFilterSig, []craft.SharedPillOption[string]{
						{Value: "all", Label: "全部"},
						{Value: "deviations", Label: "仅看偏离与异常"},
					}, craft.SharedPillOptions{
						MatchKey: "rev-filter:" + selectedRun.RunID,
						Label:    "回顾筛选",
					})
				})

				// Per-operation Plan vs Actual rows (flat hairline-separated sections, empty ops compact)
				ui.Dynamic(func() {
					onlyDeviations := revFilterSig.Get() == "deviations"
					shownOps := 0
					ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Children(func() {
						for _, op := range rev.Operations {
							op := op
							rawOp := rawOpByID[op.OperationID]
							if onlyDeviations {
								isExc := op.AmendmentCount > 0 ||
									op.Status == asterdoc.RunOpSkipped ||
									op.Status == asterdoc.RunOpBlocked ||
									strings.TrimSpace(op.DeviationSummary) != "" ||
									hasDevForOp[op.OperationID] ||
									(rawOp != nil && rawOp.Timer != nil && rawOp.Timer.OvertimeSec > 0)
								if !isExc {
									continue
								}
							}
							shownOps++
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

							badgeTxt := formatRunBadgeHuman(op.TargetBadge)
							if badgeTxt == "0 孔" {
								badgeTxt = ""
							}
							if badgeTxt == "" && op.TargetWellCount > 0 {
								badgeTxt = fmt.Sprintf("%d 孔", op.TargetWellCount)
							}
							resolvedTxt := op.ResolvedSummary
							if strings.TrimSpace(resolvedTxt) == "" {
								resolvedTxt = "—"
							}
							plannedEmpty := strings.TrimSpace(op.PlannedSummary) == "" || strings.TrimSpace(op.PlannedSummary) == "—"
							resolvedEmpty := strings.TrimSpace(resolvedTxt) == "—"
							actualEmpty := strings.TrimSpace(op.ActualSummary) == "" || strings.TrimSpace(op.ActualSummary) == "—" || strings.TrimSpace(op.ActualSummary) == "未记录实测"
							hasReadoutRows := op.Kind == "data_table" && rawOp != nil && rawOp.Readout != nil && len(rawOp.Readout.Rows) > 0 && !rawOp.Readout.ManualSummaryOnly
							isEmptyOp := plannedEmpty && resolvedEmpty && actualEmpty &&
								!(rawOp != nil && isAdHocRunOperation(*rawOp)) &&
								strings.TrimSpace(op.DeviationSummary) == "" &&
								!hasDevForOp[op.OperationID] &&
								op.AmendmentCount == 0 &&
								op.ActualVolumeUL == nil &&
								strings.TrimSpace(op.Note) == "" &&
								!hasReadoutRows &&
								(rawOp == nil || rawOp.Timer == nil || (rawOp.Timer.OvertimeSec == 0 && rawOp.Timer.ActualSec == nil)) &&
								(rawOp == nil || (rawOp.ImageCapture == nil && rawOp.GelLanes == nil && rawOp.WBMembrane == nil && rawOp.MasterMix == nil && rawOp.Thermocycler == nil && rawOp.Wave5 == nil && rawOp.Wave6 == nil))
							if isEmptyOp {
								ui.Row().Style(
									style.Width(style.Fill),
									style.Align(style.Center),
									style.Padding(float32(tok.Spacing8), 0),
									style.Gap(float32(tok.Spacing8)),
								).Children(func() {
									renderRunOpStatusGlyph(tok, op.Status)
									ui.Text(fmt.Sprintf("%s · %s", op.Title, runOpStatusLabel(op.Status))).Style(
										style.FontSize(float32(tok.TextData)),
										style.TextColor(tok.TextMuted),
										style.Grow(1),
										style.MinWidth(0),
										style.SingleLine(true),
									)
									if badgeTxt != "" {
										ui.Text(badgeTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
									}
								})
								continue
							}

							opCard := ui.Column().Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing8), 0),
								style.Gap(float32(tok.Spacing8)),
							)
							opCard.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(op.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
									components.Badge(runOpStatusLabel(op.Status), runOpStatusTone(op.Status))
									if rawOp != nil && isAdHocRunOperation(*rawOp) {
										components.Badge("临时加步", components.BadgeNeutral)
									}
									if cTitle := strings.TrimSpace(op.ContainerTitle); cTitle != "" && cTitle != strings.TrimSpace(op.Title) {
										components.Badge(cTitle, components.BadgeNeutral)
									}
									if op.AmendmentCount > 0 {
										components.Badge(fmt.Sprintf("已更正 %d 次", op.AmendmentCount), components.BadgeWarning)
									}
									ui.Spacer()
									if badgeTxt != "" {
										ui.Text(badgeTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
									}
								})
								var deltaTxt string
								if op.ActualVolumeUL != nil && op.PlannedVolumeUL > 0 {
									delta := *op.ActualVolumeUL - op.PlannedVolumeUL
									deltaTxt = fmt.Sprintf("%+.1f µL", delta)
									if op.DeltaVolumePct != nil {
										deltaTxt += fmt.Sprintf(" (%+.1f%%)", *op.DeltaVolumePct)
									} else if op.DeltaVolumeUL != nil {
										deltaTxt = fmt.Sprintf("%+.1f µL", *op.DeltaVolumeUL)
									}
								}
								var timeDeltaTxt string
								if rawOp != nil {
									if td, ok := computeRunTimeDelta(rawOp.Timer); ok {
										timeDeltaTxt = td.Label
									}
								}
								plannedSummaryTxt := op.PlannedSummary
								if rawOp != nil && isAdHocRunOperation(*rawOp) {
									plannedSummaryTxt = "未在原计划中"
								}
								if mobileReview {
									layerList := ui.Column().Style(
										style.Width(style.Fill),
										style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
										style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
										style.BorderWidth(0),
									).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider})
									theme.ApplyRecessedWell(layerList, tok)
									layerList.Children(func() {
										renderMobLayer := func(label, val string) {
											ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing4))).Children(func() {
												ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Text))
											})
										}
										renderMobLayer("原计划", plannedSummaryTxt)
										renderMobLayer("执行方案", resolvedTxt)
										renderMobLayer("实际记录", op.ActualSummary)
										if op.DeviationSummary != "" {
											renderMobLayer("偏差", op.DeviationSummary)
										}
										if deltaTxt != "" {
											renderMobLayer("用量差值", deltaTxt)
										}
										if timeDeltaTxt != "" {
											renderMobLayer("耗时差值", timeDeltaTxt)
										}
									})
								} else {
									layerStrip := ui.Row().Style(
										style.Width(style.Fill),
										style.Wrap(true),
										style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
										style.Radius(tok.InnerPanelRadius(tok.Spacing4)),
										style.BorderWidth(0),
										style.Gap(float32(tok.Spacing12)),
									)
									theme.ApplyRecessedWell(layerStrip, tok)
									layerStrip.Children(func() {
										renderLayerCol := func(label, val string) {
											ui.Column().Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.2), style.Gap(float32(tok.Spacing4))).Children(func() {
												ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
												ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Medium), style.FontFeatures("tnum"), style.TextColor(tok.Text))
											})
										}
										renderLayerCol("原计划", plannedSummaryTxt)
										renderLayerCol("执行方案", resolvedTxt)
										renderLayerCol("实际记录", op.ActualSummary)
										if op.DeviationSummary != "" {
											renderLayerCol("偏差", op.DeviationSummary)
										}
										if deltaTxt != "" {
											renderLayerCol("用量差值", deltaTxt)
										}
										if timeDeltaTxt != "" {
											renderLayerCol("耗时差值", timeDeltaTxt)
										}
									})
								}
								if strings.TrimSpace(op.Note) != "" {
									ui.Text("备注："+op.Note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								}
								renderWave3ReviewDetails(tok, rawOp)
								renderWave4ReviewDetails(tok, rawOp)
								if hasReadoutRows {
									ro := rawOp.Readout
									ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
										var roMeta []string
										roMeta = append(roMeta, "来源文件 "+firstNonEmptyRun(ro.SourceFileName, "—"))
										if ro.PlateID != "" {
											roMeta = append(roMeta, "孔板 "+runReviewPlateLabel(frozenDoc, ro.PlateID))
										}
										roMeta = append(roMeta, "指标 "+strings.Join(ro.MetricColumns, ", "))
										roMeta = append(roMeta, fmt.Sprintf("已绑定 %d 条孔位读数（%d 孔）", len(ro.Rows), distinctRunWells(ro.Rows)))
										ui.Text(strings.Join(roMeta, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
										a.renderRunExplicitAnalysisPanel(tok, relPath, selectedRun, rawOp, frozenDoc, rev.Status == asterdoc.RunStatusTerminated)
									})
								}
								if op.AmendmentCount > 0 && rawOp != nil && len(rawOp.Amendments) > 0 {
									ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
										for _, am := range rawOp.Amendments {
											changeTxt := ""
											if len(am.BeforeData) > 0 || len(am.AfterData) > 0 {
												keySet := map[string]bool{}
												for k := range am.BeforeData {
													keySet[k] = true
												}
												for k := range am.AfterData {
													keySet[k] = true
												}
												keys := make([]string, 0, len(keySet))
												for k := range keySet {
													keys = append(keys, k)
												}
												sort.Strings(keys)
												var diffs []string
												for _, k := range keys {
													bv, bok := am.BeforeData[k]
													av, aok := am.AfterData[k]
													bs := fmt.Sprintf("%v", bv)
													as := fmt.Sprintf("%v", av)
													if bok != aok || bs != as {
														diffs = append(diffs, fmt.Sprintf("%s: %s -> %s", k, bs, as))
													}
												}
												changeTxt = strings.Join(diffs, " · ")
											}
											if changeTxt == "" {
												changeTxt = fmt.Sprintf("%s -> %s", am.BeforeSummary, am.AfterSummary)
											}
											ui.Textf("更正（%s）%s（原因：%s，%s）", runAmendFieldLabel(am.Field), changeTxt, firstNonEmptyRun(am.Reason, "未填写"), am.AmendedAt.Format("2006-01-02 15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
										}
									})
								}
							})
						}
						if onlyDeviations && shownOps == 0 {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							ui.Text("无偏离或异常操作").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Padding(float32(tok.Spacing12), 0))
						}
					})
				})

				// Readout heatmap layer per frozen plate (reuses plate@1 identity)
				if frozenDoc != nil {
					for _, m := range frozenDoc.Modules {
						if m.Kind != "plate" || m.Plate == nil {
							continue
						}
						plate := m.Plate
						ro := runReadoutForPlate(selectedRun, plate.ID)
						if ro == nil {
							continue
						}
						layerSig := a.runInputSig("review-plate-layer:"+selectedRun.RunID+":"+plate.ID, "layout")
						revWellSig := a.runInputSig("review-plate-well:"+selectedRun.RunID+":"+plate.ID, "")
						revReasonSig := a.runInputSig("review-out-reason:"+selectedRun.RunID+":"+plate.ID, "")
						revMutSig := a.runInputSig("review-heatmap-rev:"+selectedRun.RunID+":"+plate.ID, "0")
						ui.Column().Key("review-plate-heatmap:"+selectedRun.RunID+":"+plate.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Dynamic(func() {
								_ = revMutSig.Get()
								a.renderPlateLayerSwitcher(tok, "rev:"+selectedRun.RunID+":"+plate.ID, layerSig)
								if layerSig.Get() == "heatmap" {
									if !reviewReadOnly {
										ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
											ui.Text("排除原因").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
											ti := ui.TextInputBase(revReasonSig).Placeholder("点击排除孔前填写原因（如 气泡/离群）").Key("rev-out-reason:" + selectedRun.RunID + ":" + plate.ID).Label("Review 排除原因")
											styleRunRecessedInput(tok, ti, style.Grow(1), style.MinWidth(float32(tok.Spacing48)*4))
										})
									}
									var onToggle func(string)
									if !reviewReadOnly {
										onToggle = func(wellID string) {
											ws := selectedRun.WellStatuses[plate.ID][wellID]
											nextExcluded := !ws.ExcludeFromAnalysis
											reason := ""
											if nextExcluded {
												reason = revReasonSig.Peek()
											}
											if err := asterdoc.SetRunWellAnalysisExclusion(selectedRun, plate.ID, wellID, nextExcluded, reason, time.Now()); err != nil {
												a.setRunError(relPath, err.Error())
												revMutSig.Set(nextRunUIRev())
												a.invalidateUI()
												return
											}
											a.setRunError(relPath, "")
											revMutSig.Set(nextRunUIRev())
											a.saveUpdatedRun(relPath, selectedRun)
										}
									}
									onSel := func(wellID string) {
										revWellSig.Set(wellID)
										a.invalidateUI()
									}
									hmState := buildRunPlateHeatmapState(frozenDoc, selectedRun, plate, ro, "", revWellSig.Get(), reviewReadOnly, onSel, onToggle)
									vizui.RenderPlateHeatmap(tok.Tokens, hmState, runHeatmapMobile())
								}
							})
						})
					}
				}

				// Outlier wells & deviations
				if len(rev.FlaggedWellsByPlate) > 0 || len(rev.OpExcludedWellsByOp) > 0 || len(rev.AnalysisExcludedWellsByPlate) > 0 || len(rev.Deviations) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("异常孔与执行偏离").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
						sortedKeys := func(m map[string][]string) []string {
							keys := make([]string, 0, len(m))
							for k := range m {
								keys = append(keys, k)
							}
							sort.Strings(keys)
							return keys
						}
						opLabelByID := map[string]string{}
						for _, op := range rev.Operations {
							if op.OperationID != "" && strings.TrimSpace(op.Title) != "" {
								opLabelByID[op.OperationID] = strings.TrimSpace(op.Title)
							}
						}
						for _, pid := range sortedKeys(rev.FlaggedWellsByPlate) {
							if ws := rev.FlaggedWellsByPlate[pid]; len(ws) > 0 {
								ui.Textf("异常标记孔（待判）：%s · %s", runReviewPlateLabel(frozenDoc, pid), strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
							}
						}
						for _, oid := range sortedKeys(rev.OpExcludedWellsByOp) {
							if ws := rev.OpExcludedWellsByOp[oid]; len(ws) > 0 {
								opLbl := firstNonEmptyRun(opLabelByID[oid], "当前操作")
								ui.Textf("操作已排除孔（%s）：%s", opLbl, strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							}
						}
						for _, pid := range sortedKeys(rev.AnalysisExcludedWellsByPlate) {
							if ws := rev.AnalysisExcludedWellsByPlate[pid]; len(ws) > 0 {
								ui.Textf("统计已排除孔：%s · %s", runReviewPlateLabel(frozenDoc, pid), strings.Join(ws, ", ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							}
						}
						for _, d := range rev.Deviations {
							ui.Textf("[%s] %s", d.RecordedAt.Format("15:04:05"), d.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
						}
					})
				}

				// Bottom flat 复盘结论与下次改进 section
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				ui.Column().Key("rev-conclusion-box:"+selectedRun.RunID).Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), 0),
					style.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text("复盘结论与下次改进").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("复盘结论").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ta := ui.TextAreaBase(conclusionSig).Placeholder("简要总结本次结果是否符合预期、关键发现…").Key("rev-conclusion-in:" + selectedRun.RunID).Label("复盘结论")
						styleRunRecessedInput(tok, ta, style.Height(float32(tok.Spacing48)*1.5))
					})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("下次改进要点").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ta := ui.TextAreaBase(nextIterSig).Placeholder("记录下次启动新执行时要调整的浓度、时间窗或注意项…").Key("rev-next-iter-in:" + selectedRun.RunID).Label("下次改进要点")
						styleRunRecessedInput(tok, ta, style.Height(float32(tok.Spacing48)*1.5))
					})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						saveBtn := components.Button("保存结论", components.ButtonSecondary)
						theme.ApplyTactilePress(saveBtn)
						saveBtn.OnClick(func() {
							selectedRun.Conclusion = strings.TrimSpace(conclusionSig.Peek())
							selectedRun.NextIterationNote = strings.TrimSpace(nextIterSig.Peek())
							selectedRun.UpdatedAt = time.Now()
							a.saveUpdatedRun(relPath, selectedRun)
						})
						restartBtn := components.Button("基于当前方案启动新执行", components.ButtonGhost)
						theme.ApplyTactilePress(restartBtn)
						restartBtn.OnClick(func() {
							a.startNewRunForDesign(relPath, currentDesignSource)
						})
					})
				})
			})
		})
	})
}

func (a *app) renderRunExplicitAnalysisPanel(tok theme.Tokens, relPath string, selectedRun *asterdoc.ScientificRun, rawOp *asterdoc.RunOperationRecord, frozenDoc *asterdoc.Document, terminated bool) {
	if selectedRun == nil || rawOp == nil || rawOp.Readout == nil {
		return
	}
	ro := rawOp.Readout
	akey := selectedRun.RunID + ":" + rawOp.OperationID

	metrics := append([]string(nil), ro.MetricColumns...)
	if len(metrics) == 0 {
		seenM := map[string]bool{}
		for _, r := range ro.Rows {
			if r.Metric != "" && !seenM[r.Metric] {
				seenM[r.Metric] = true
				metrics = append(metrics, r.Metric)
			}
		}
	}
	defaultMetric := ""
	if len(metrics) > 0 {
		defaultMetric = metrics[0]
	}

	type ctrlOption struct {
		id    string
		label string
		role  string
	}
	var ctrlOpts []ctrlOption
	seenG := map[string]bool{}
	hasBlankGroup := false
	hasStdData := false
	if frozenDoc != nil {
		for _, gi := range frozenDoc.GroupList() {
			role := strings.ToLower(strings.TrimSpace(gi.Role))
			if role == "blank" || strings.EqualFold(gi.ID, "blank") {
				hasBlankGroup = true
				continue
			}
			if role == "standard" {
				hasStdData = true
				continue
			}
			if gi.ID == "" || seenG[gi.ID] {
				continue
			}
			seenG[gi.ID] = true
			ctrlOpts = append(ctrlOpts, ctrlOption{id: gi.ID, label: firstNonEmptyRun(gi.Name, gi.ID), role: role})
		}
		for _, m := range frozenDoc.Modules {
			if m.Kind == "plate" && m.Plate != nil && (m.Plate.ID == ro.PlateID || ro.PlateID == "") {
				if len(m.Plate.Layers["concentration"]) > 0 {
					hasStdData = true
				}
			}
		}
	}
	if len(ctrlOpts) == 0 {
		for _, r := range ro.Rows {
			gid := firstNonEmptyRun(r.GroupID, r.GroupName)
			if gid == "" || seenG[gid] {
				continue
			}
			role := strings.ToLower(strings.TrimSpace(r.Role))
			if role == "blank" || strings.EqualFold(gid, "blank") {
				hasBlankGroup = true
				continue
			}
			if role == "standard" {
				hasStdData = true
				continue
			}
			seenG[gid] = true
			ctrlOpts = append(ctrlOpts, ctrlOption{id: gid, label: firstNonEmptyRun(r.GroupName, gid), role: role})
		}
	}

	defaultCtrl := ""
	for _, opt := range ctrlOpts {
		if opt.role == "vehicle" || opt.role == "control" {
			defaultCtrl = opt.id
			break
		}
	}
	if defaultCtrl == "" && len(ctrlOpts) > 0 {
		defaultCtrl = ctrlOpts[0].id
	}
	defaultMethod := "cck8_viability"
	if hasStdData {
		defaultMethod = "standard_curve_bca"
	}
	defaultBlank := "none"
	if hasBlankGroup {
		defaultBlank = "group"
	}

	metricSig := a.runInputSig("analysis-metric:"+akey, defaultMetric)
	methodSig := a.runInputSig("analysis-method:"+akey, defaultMethod)
	blankSig := a.runInputSig("analysis-blank:"+akey, defaultBlank)
	ctrlSig := a.runInputSig("analysis-ctrl:"+akey, defaultCtrl)
	modelSig := a.runInputSig("analysis-model:"+akey, "ols")
	revSig := a.runInputSig("analysis-rev:"+akey, "0")

	ui.Column().Key("run-analysis-panel:"+akey).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Dynamic(func() {
			_ = revSig.Get()
			curMethod := methodSig.Get()

			if !terminated {
				ui.Column().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(0),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("分析方法").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.NoShrink(true))
						if len(metrics) > 0 {
							mOpts := make([]components.SelectOption[string], 0, len(metrics))
							for _, m := range metrics {
								mOpts = append(mOpts, components.SelectOption[string]{Value: m, Label: m})
							}
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.6)).Children(func() {
								components.Select(metricSig, mOpts, "指标").Style(style.Width(style.Fill))
							})
						}
						ui.Box().Style(style.Width(float32(tok.Spacing48) * 3.2)).Children(func() {
							components.Select(methodSig, []components.SelectOption[string]{
								{Value: "cck8_viability", Label: "CCK-8 细胞活力"},
								{Value: "standard_curve_bca", Label: "BCA 标准曲线反算"},
							}, "方法").Style(style.Width(style.Fill))
						})
						if curMethod == "cck8_viability" {
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.8)).Children(func() {
								components.Select(blankSig, []components.SelectOption[string]{
									{Value: "group", Label: "按 Blank 组扣除"},
									{Value: "already_subtracted", Label: "仪器已扣除"},
									{Value: "none", Label: "不扣除"},
								}, "空白扣除").Style(style.Width(style.Fill))
							})
							if len(ctrlOpts) > 0 {
								cOpts := make([]components.SelectOption[string], 0, len(ctrlOpts))
								for _, opt := range ctrlOpts {
									cOpts = append(cOpts, components.SelectOption[string]{Value: opt.id, Label: opt.label})
								}
								ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.8)).Children(func() {
									components.Select(ctrlSig, cOpts, "对照组").Style(style.Width(style.Fill))
								})
							}
						} else {
							ui.Box().Style(style.Width(float32(tok.Spacing48) * 2.0)).Children(func() {
								components.Select(modelSig, []components.SelectOption[string]{
									{Value: "ols", Label: "OLS"},
									{Value: "4pl", Label: "4PL"},
								}, "模型").Style(style.Width(style.Fill))
							})
						}
						ui.Spacer()
						components.Button("运行分析", components.ButtonPrimary).OnClick(func() {
							binding := asterdoc.RunAnalysisBinding{
								OperationID: rawOp.OperationID,
								TableID:     ro.TableID,
								PlateID:     ro.PlateID,
								Metric:      metricSig.Peek(),
							}
							var err error
							if methodSig.Peek() == "standard_curve_bca" {
								binding.Method = "standard_curve_bca"
								binding.CurveModel = modelSig.Peek()
								binding.ConcUnit = "µg/mL"
								_, err = asterdoc.RunStandardCurveAnalysis(selectedRun, binding, time.Now())
							} else {
								binding.Method = "cck8_viability"
								binding.BlankMode = blankSig.Peek()
								binding.ControlGroup = ctrlSig.Peek()
								_, err = asterdoc.RunCCK8Analysis(selectedRun, binding, time.Now())
							}
							if err != nil {
								a.setRunError(relPath, err.Error())
								a.invalidateUI()
								return
							}
							a.setRunError(relPath, "")
							revSig.Set(nextRunUIRev())
							a.saveUpdatedRun(relPath, selectedRun)
						})
					})
				})
			}

			shown := 0
			for _, rec := range selectedRun.Analyses {
				if rec.Binding.OperationID == rawOp.OperationID {
					renderRunAnalysisRecordSummary(tok, rec)
					shown++
				}
			}
			if shown == 0 && ro.AnalysisSummary != nil {
				var parts []string
				for _, g := range ro.AnalysisSummary.Groups {
					if g.Group == ro.AnalysisSummary.ControlGroup {
						parts = append(parts, fmt.Sprintf("对照组 %s 相对活性 %.1f%%", g.Group, g.RelativeActivity*100))
					} else {
						parts = append(parts, fmt.Sprintf("处理组 %s %.1f%%", g.Group, g.RelativeActivity*100))
					}
				}
				if len(parts) > 0 {
					ui.Text("CCK-8 相对活力："+strings.Join(parts, " / ")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				}
				renderRunCCK8SummaryPills(tok, ro.AnalysisSummary)
			}
		})
	})
}

func firstNonEmptyRun(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func renderRunStatBlock(tok theme.Tokens, label, val string) {
	ui.Column().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		ui.Text(val).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text))
	})
}

func buildOrderedGroupPaletteMap(doc *asterdoc.Document, plate *asterdoc.Plate) map[string]int {
	out := map[string]int{}
	idx := 0
	if doc != nil {
		for _, g := range doc.GroupList() {
			if g.ID != "" {
				if _, seen := out[g.ID]; !seen {
					out[g.ID] = idx
					idx++
				}
			}
		}
	}
	if plate != nil {
		var keys []string
		for gid := range plate.Groups {
			keys = append(keys, gid)
		}
		sort.Strings(keys)
		for _, gid := range keys {
			if gid != "" {
				if _, seen := out[gid]; !seen {
					out[gid] = idx
					idx++
				}
			}
		}
	}
	return out
}

func parseIntCSV(raw string) ([]int, error) {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		v, err := strconv.Atoi(t)
		if err != nil {
			return nil, fmt.Errorf("%q 不是有效整数", t)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("至少需要输入 1 个计数")
	}
	return out, nil
}

func joinIntSliceCSV(vals []int) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

func formatRunVolSmart(ul float64) string {
	if math.Abs(ul) >= 1000 {
		return fmt.Sprintf("%.3f mL", ul/1000.0)
	}
	return fmt.Sprintf("%.1f µL", ul)
}

func runStatusShortLabel(st asterdoc.RunLifecycleStatus) string {
	switch st {
	case asterdoc.RunStatusRunning:
		return "进行中"
	case asterdoc.RunStatusPaused:
		return "已暂停"
	case asterdoc.RunStatusCompleted:
		return "已完成"
	case asterdoc.RunStatusTerminated:
		return "已终止"
	default:
		return string(st)
	}
}

func runStatusBadgeTone(st asterdoc.RunLifecycleStatus) components.BadgeVariant {
	switch st {
	case asterdoc.RunStatusRunning:
		return components.BadgeAccent
	case asterdoc.RunStatusPaused:
		return components.BadgeWarning
	case asterdoc.RunStatusCompleted:
		return components.BadgeSuccess
	case asterdoc.RunStatusTerminated:
		return components.BadgeWarning
	default:
		return components.BadgeNeutral
	}
}

func runOpStatusLabel(st asterdoc.RunOperationStatus) string {
	switch st {
	case asterdoc.RunOpCompleted:
		return "已完成"
	case asterdoc.RunOpBlocked:
		return "前置阻塞"
	case asterdoc.RunOpSkipped:
		return "已跳过"
	default:
		return "待执行"
	}
}

func runOpStatusTone(st asterdoc.RunOperationStatus) components.BadgeVariant {
	switch st {
	case asterdoc.RunOpCompleted:
		return components.BadgeSuccess
	case asterdoc.RunOpBlocked:
		return components.BadgeWarning
	default:
		return components.BadgeNeutral
	}
}

func renderRunDeviationsSection(tok theme.Tokens, deviations []asterdoc.RunDeviationRecord) {
	if len(deviations) == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Textf("本次执行现场观察与偏离记录（%d 条）", len(deviations)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		for _, dev := range deviations {
			dev := dev
			tag := "偏离"
			tone := components.BadgeWarning
			switch dev.Kind {
			case "observation":
				tag = "现场观察"
				tone = components.BadgeNeutral
			case "outlier_well":
				tag = "异常孔 " + dev.WellID
				tone = components.BadgeWarning
			case "outlier_well_cleared":
				tag = "恢复孔 " + dev.WellID
				tone = components.BadgeNeutral
			case "reopened":
				tag = "重新打开"
				tone = components.BadgeNeutral
			}
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.Badge(tag, tone)
				ui.Text(dev.Content).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
				ui.Spacer()
				ui.Text(dev.RecordedAt.Format("15:04:05")).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
			})
		}
	})
}

func resolveReadoutPayloadBytes(baseKey, textareaText string) []byte {
	if raw, ok := runReadoutFileBytesByOp[baseKey]; ok && len(raw) > 0 {
		if disp, ok2 := runReadoutFileDisplayByOp[baseKey]; ok2 && disp == textareaText {
			return raw
		}
	}
	return []byte(textareaText)
}

func formatTabularRowsAsCSV(rows [][]string) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, r := range rows {
		_ = w.Write(r)
	}
	w.Flush()
	return buf.String()
}

// buildRunExportSource combines the Run's frozen design source with a complete, structured
// "执行实测与偏差报告" Markdown section so Word & PDF exports preserve 100% of Run actuals.
func buildRunExportSource(selRun *asterdoc.ScientificRun) string {
	if selRun == nil {
		return ""
	}
	base := strings.TrimRight(selRun.FrozenDesignSource, "\r\n")
	report := strings.TrimSpace(formatRunExportReportMarkdown(selRun))
	if report == "" {
		return base
	}
	if base == "" {
		return report + "\n"
	}
	return base + "\n\n---\n\n" + report + "\n"
}

// formatRunExportReportMarkdown formats all execution actuals, cell counts, volumes, timer actuals,
// readouts, outlier/excluded wells, amendments, and deviations for a ScientificRun as clean Markdown.
func formatRunExportReportMarkdown(selRun *asterdoc.ScientificRun) string {
	if selRun == nil {
		return ""
	}
	rev := asterdoc.BuildRunReviewSummary(selRun, "")
	var b strings.Builder

	fmt.Fprintf(&b, "## 执行实测与偏差报告（第 %d 次执行）\n\n", selRun.RunNumber)
	fmt.Fprintf(&b, "- 执行编号：%s\n", selRun.RunID)
	fmt.Fprintf(&b, "- 执行状态：%s（%s）\n", runStatusShortLabel(selRun.Status), selRun.Status)
	if selRun.DesignSnapshotSHA != "" {
		fmt.Fprintf(&b, "- 冻结快照 SHA-256：%s\n", selRun.DesignSnapshotSHA)
	}
	if !selRun.StartedAt.IsZero() {
		fmt.Fprintf(&b, "- 启动时间：%s\n", selRun.StartedAt.Format("2006-01-02 15:04:05"))
	}
	if selRun.PausedAt != nil {
		fmt.Fprintf(&b, "- 暂停时间：%s\n", selRun.PausedAt.Format("2006-01-02 15:04:05"))
	}
	if selRun.ResumedAt != nil {
		fmt.Fprintf(&b, "- 恢复时间：%s\n", selRun.ResumedAt.Format("2006-01-02 15:04:05"))
	}
	if selRun.CompletedAt != nil {
		fmt.Fprintf(&b, "- 完成时间：%s\n", selRun.CompletedAt.Format("2006-01-02 15:04:05"))
	}
	if selRun.TerminatedAt != nil {
		fmt.Fprintf(&b, "- 终止时间：%s\n", selRun.TerminatedAt.Format("2006-01-02 15:04:05"))
	}
	if strings.TrimSpace(selRun.TerminationReason) != "" {
		fmt.Fprintf(&b, "- 终止原因：%s\n", strings.TrimSpace(selRun.TerminationReason))
	}

	compByOpID := make(map[string]asterdoc.RunReviewOpComparison, len(rev.Operations))
	for _, comp := range rev.Operations {
		compByOpID[comp.OperationID] = comp
	}

	if len(selRun.Operations) > 0 {
		b.WriteString("\n### 操作实测与计划对照\n")
		for idx, op := range selRun.Operations {
			comp := compByOpID[op.OperationID]
			title := firstNonEmptyRun(op.Title, op.OperationID)
			fmt.Fprintf(&b, "\n#### %d. %s（%s）\n", idx+1, title, runOpStatusLabel(op.Status))
			if strings.TrimSpace(comp.PlannedSummary) != "" {
				fmt.Fprintf(&b, "- 计划（Planned）：%s\n", comp.PlannedSummary)
			}
			if strings.TrimSpace(comp.ResolvedSummary) != "" {
				fmt.Fprintf(&b, "- 解析目标（Resolved）：%s\n", comp.ResolvedSummary)
			}
			if strings.TrimSpace(comp.ActualSummary) != "" {
				fmt.Fprintf(&b, "- 实测（Actual）：%s\n", comp.ActualSummary)
			}
			if op.PlannedVolumeUL > 0 || op.ActualVolumeUL != nil {
				var vParts []string
				if op.PlannedVolumeUL > 0 {
					vParts = append(vParts, "计划体积 "+formatRunVolSmart(op.PlannedVolumeUL))
				}
				if op.ActualVolumeUL != nil {
					vParts = append(vParts, "实测体积 "+formatRunVolSmart(*op.ActualVolumeUL))
				}
				if comp.DeltaVolumeUL != nil && comp.DeltaVolumePct != nil {
					vParts = append(vParts, fmt.Sprintf("偏差 %+.1f µL (%+.1f%%)", *comp.DeltaVolumeUL, *comp.DeltaVolumePct))
				}
				fmt.Fprintf(&b, "- 体积记录：%s\n", strings.Join(vParts, " · "))
			}
			if strings.TrimSpace(comp.DeviationSummary) != "" {
				fmt.Fprintf(&b, "- 偏差摘要（Deviation）：%s\n", comp.DeviationSummary)
			}
			if strings.TrimSpace(op.BlockReason) != "" {
				fmt.Fprintf(&b, "- 阻塞原因：%s\n", strings.TrimSpace(op.BlockReason))
			}
			if strings.TrimSpace(op.SkipReason) != "" {
				fmt.Fprintf(&b, "- 跳过原因：%s\n", strings.TrimSpace(op.SkipReason))
			}
			if op.CompletedAt != nil {
				fmt.Fprintf(&b, "- 完成时间：%s\n", op.CompletedAt.Format("2006-01-02 15:04:05"))
			}
			if strings.TrimSpace(op.ActualNote) != "" {
				fmt.Fprintf(&b, "- 执行备注：%s\n", strings.TrimSpace(op.ActualNote))
			}
			if len(op.ActualInputs) > 0 {
				var pKeys []string
				for k := range op.ActualInputs {
					if strings.HasPrefix(k, "param:") {
						pKeys = append(pKeys, k)
					}
				}
				sort.Strings(pKeys)
				for _, pk := range pKeys {
					fmt.Fprintf(&b, "- 参数实测（%s）：%v\n", strings.TrimPrefix(pk, "param:"), op.ActualInputs[pk])
				}
			}
			if op.CellCount != nil {
				cc := op.CellCount
				var cParts []string
				cParts = append(cParts, fmt.Sprintf("活细胞浓度 %.2f×10⁶ cells/mL", cc.ViableCellsPerML/1e6))
				if len(cc.SquareCounts) > 0 {
					cParts = append(cParts, "活细胞格计数 ["+joinIntSliceCSV(cc.SquareCounts)+"]")
				}
				if len(cc.DeadCounts) > 0 {
					cParts = append(cParts, "死细胞格计数 ["+joinIntSliceCSV(cc.DeadCounts)+"]")
				}
				if cc.DilutionFactor > 0 {
					cParts = append(cParts, fmt.Sprintf("稀释倍数 %g×", cc.DilutionFactor))
				}
				if cc.ViabilityPct != nil {
					cParts = append(cParts, fmt.Sprintf("活率 %.1f%%", *cc.ViabilityPct))
				}
				if cc.AvailableStockVolumeUL != nil {
					cParts = append(cParts, "可用原悬液 "+formatRunVolSmart(*cc.AvailableStockVolumeUL))
				}
				fmt.Fprintf(&b, "- 细胞计数实测：%s\n", strings.Join(cParts, " · "))
			}
			if op.SeedingDerived != nil {
				sd := op.SeedingDerived
				var sParts []string
				sParts = append(sParts, fmt.Sprintf("有效孔数 %d 孔", sd.TargetWells))
				if sd.StockSuspensionUL != nil {
					sParts = append(sParts, "细胞悬液 "+formatRunVolSmart(*sd.StockSuspensionUL))
				}
				if sd.MediaVolumeUL != nil {
					sParts = append(sParts, "完全培养基 "+formatRunVolSmart(*sd.MediaVolumeUL))
				}
				sParts = append(sParts, "总配制体积 "+formatRunVolSmart(sd.TotalSuspensionUL))
				fmt.Fprintf(&b, "- 接种配液实算：%s\n", strings.Join(sParts, " · "))
			}
			if op.Timer != nil {
				var tParts []string
				tParts = append(tParts, fmt.Sprintf("计划 %d 分 %d 秒", op.Timer.PlannedSec/60, op.Timer.PlannedSec%60))
				if op.Timer.ActualSec != nil {
					tParts = append(tParts, fmt.Sprintf("实测 %d 分 %d 秒", *op.Timer.ActualSec/60, *op.Timer.ActualSec%60))
				}
				if op.Timer.OvertimeSec > 0 {
					tParts = append(tParts, fmt.Sprintf("超时 %d 秒", op.Timer.OvertimeSec))
				}
				fmt.Fprintf(&b, "- 计时实测：%s\n", strings.Join(tParts, " · "))
			}
			if len(op.CheckItems) > 0 {
				doneCnt := 0
				for _, ck := range op.CheckItems {
					if ck.Checked {
						doneCnt++
					}
				}
				fmt.Fprintf(&b, "- 核对清单：已完成 %d / %d 项\n", doneCnt, len(op.CheckItems))
			}
			if op.Readout != nil {
				ro := op.Readout
				var rParts []string
				if ro.SourceFileName != "" {
					rParts = append(rParts, "来源文件 "+ro.SourceFileName)
				}
				if ro.PlateID != "" {
					rParts = append(rParts, "孔板 "+ro.PlateID)
				}
				if len(ro.MetricColumns) > 0 {
					rParts = append(rParts, "指标 "+strings.Join(ro.MetricColumns, ", "))
				}
				rParts = append(rParts, fmt.Sprintf("记录条数 %d", ro.RecordedRows))
				if ro.Note != "" {
					rParts = append(rParts, "备注 "+ro.Note)
				}
				fmt.Fprintf(&b, "- 读数采集：%s\n", strings.Join(rParts, " · "))
				if len(ro.Rows) > 0 {
					limit := len(ro.Rows)
					if limit > 96 {
						limit = 96
					}
					var valSnippets []string
					for _, row := range ro.Rows[:limit] {
						valStr := firstNonEmptyRun(row.RawValue, row.ValueStatus, "—")
						if row.Value != nil {
							valStr = fmt.Sprintf("%.4g", *row.Value)
						}
						entry := fmt.Sprintf("%s=%s", row.Well, valStr)
						if row.Metric != "" {
							entry = fmt.Sprintf("%s(%s)=%s", row.Well, row.Metric, valStr)
						}
						if row.Excluded {
							reason := firstNonEmptyRun(row.ExcludeReason, "已排除")
							entry += fmt.Sprintf("[排除:%s]", reason)
						}
						valSnippets = append(valSnippets, entry)
					}
					if len(ro.Rows) > limit {
						valSnippets = append(valSnippets, fmt.Sprintf("…共 %d 条", len(ro.Rows)))
					}
					fmt.Fprintf(&b, "- 孔位实测值：%s\n", strings.Join(valSnippets, "; "))
				}
			}
			if len(op.Amendments) > 0 {
				for _, am := range op.Amendments {
					fmt.Fprintf(&b, "- 更正审计（%s · %s）：%s -> %s（原因：%s）\n",
						am.AmendedAt.Format("2006-01-02 15:04:05"),
						firstNonEmptyRun(am.Field, "实测"),
						firstNonEmptyRun(am.BeforeSummary, "—"),
						firstNonEmptyRun(am.AfterSummary, "—"),
						firstNonEmptyRun(am.Reason, "未说明"))
				}
			}
		}
	}

	if len(selRun.Analyses) > 0 {
		b.WriteString("\n### 本次执行统计分析汇总\n")
		for _, rec := range selRun.Analyses {
			if rec.CCK8 != nil {
				for _, g := range rec.CCK8.Groups {
					fmt.Fprintf(&b, "- CCK-8 组别 %s：均值 %.4f，SD %.4f，相对活力 %.1f%%（有效孔 %d）\n",
						g.Group, g.Mean, g.SD, g.RelativeActivity*100, g.WellN)
				}
			}
			if rec.StandardCurve != nil {
				sc := rec.StandardCurve
				fmt.Fprintf(&b, "- 标准曲线（%s）：R²=%.4f，LLOQ=%.2f，ULOQ=%.2f %s\n",
					strings.ToUpper(sc.Model), sc.R2, sc.LLOQ, sc.ULOQ, firstNonEmptyRun(sc.ConcUnit, "µg/mL"))
				for _, u := range sc.Unknowns {
					if u.UndilutedConc != nil {
						fmt.Fprintf(&b, "- 未知样本 %s（孔 %s）：原液浓度 %.2f %s（状态 %s）\n",
							u.SampleID, firstNonEmptyRun(u.Well, "—"), *u.UndilutedConc, firstNonEmptyRun(sc.ConcUnit, "µg/mL"), firstNonEmptyRun(u.RangeFlag, "ok"))
					}
				}
			}
		}
	}

	// Collect all outlier / excluded wells across WellStatuses and ExcludedWellsByPlate.
	var wellLines []string
	seenWell := map[string]bool{}
	var plateIDs []string
	for cid := range selRun.WellStatuses {
		plateIDs = append(plateIDs, cid)
	}
	sort.Strings(plateIDs)
	for _, cid := range plateIDs {
		var wids []string
		for wid := range selRun.WellStatuses[cid] {
			wids = append(wids, wid)
		}
		sort.Strings(wids)
		for _, wid := range wids {
			ws := selRun.WellStatuses[cid][wid]
			var flags []string
			if ws.Flagged {
				flags = append(flags, "异常标记（"+firstNonEmptyRun(ws.FlagReason, "执行异常")+"）")
			}
			if ws.ExcludeFromAnalysis {
				flags = append(flags, "分析排除（"+firstNonEmptyRun(ws.AnalysisExcludeReason, "异常孔")+"）")
			}
			if ws.Removed {
				flags = append(flags, "已移除")
			}
			if len(ws.ExcludeFromOps) > 0 {
				flags = append(flags, "跳过操作 ["+strings.Join(ws.ExcludeFromOps, ", ")+"]")
			}
			if len(flags) > 0 {
				key := cid + ":" + strings.ToUpper(strings.TrimSpace(wid))
				seenWell[key] = true
				wellLines = append(wellLines, fmt.Sprintf("- 孔位 %s（容器 %s）：%s", strings.ToUpper(strings.TrimSpace(wid)), cid, strings.Join(flags, "；")))
			}
		}
	}
	var exPlateIDs []string
	for pid := range selRun.ExcludedWellsByPlate {
		exPlateIDs = append(exPlateIDs, pid)
	}
	sort.Strings(exPlateIDs)
	for _, pid := range exPlateIDs {
		for _, w := range selRun.ExcludedWellsByPlate[pid] {
			nw := strings.ToUpper(strings.TrimSpace(w))
			key := pid + ":" + nw
			if nw != "" && !seenWell[key] {
				seenWell[key] = true
				wellLines = append(wellLines, fmt.Sprintf("- 孔位 %s（容器 %s）：已排除", nw, pid))
			}
		}
	}
	if len(wellLines) > 0 {
		b.WriteString("\n### 异常孔与排除孔清单\n")
		for _, ln := range wellLines {
			b.WriteString(ln + "\n")
		}
	}

	if len(selRun.Deviations) > 0 {
		b.WriteString("\n### 现场观察与偏离记录\n")
		for _, dev := range selRun.Deviations {
			kindLabel := "偏离"
			switch dev.Kind {
			case "observation":
				kindLabel = "现场观察"
			case "outlier_well":
				kindLabel = "异常孔 " + dev.WellID
			case "outlier_well_cleared":
				kindLabel = "恢复孔 " + dev.WellID
			case "reopened":
				kindLabel = "重新打开"
			}
			fmt.Fprintf(&b, "- [%s] [%s] %s\n", dev.RecordedAt.Format("2006-01-02 15:04:05"), kindLabel, dev.Content)
		}
	}

	if concMD := asterdoc.FormatRunConclusionMarkdown(selRun); concMD != "" {
		b.WriteString(concMD)
	}

	return strings.TrimSpace(b.String())
}

// buildHumanReadableMarkdown converts an AsterML document (and optional selected Run) into clean,
// portable Markdown without raw ```asterlab YAML syntax boilerplate.
func buildHumanReadableMarkdown(doc *asterdoc.Document, title string, selRun *asterdoc.ScientificRun) string {
	if doc == nil {
		if selRun != nil {
			return formatRunExportReportMarkdown(selRun) + "\n"
		}
		return ""
	}
	var b strings.Builder
	fm, bodyStart, hasFM := asterdoc.ScanFrontmatter(doc.Source)
	dispTitle := strings.TrimSpace(title)
	if dispTitle == "" {
		dispTitle = strings.TrimSpace(fm.Title)
	}
	if dispTitle != "" {
		fmt.Fprintf(&b, "# %s\n\n", dispTitle)
	}
	var metaParts []string
	if strings.TrimSpace(fm.ScheduledDate) != "" {
		metaParts = append(metaParts, "计划日期："+strings.TrimSpace(fm.ScheduledDate))
	}
	if strings.TrimSpace(fm.Stage) != "" {
		metaParts = append(metaParts, "状态："+strings.TrimSpace(fm.Stage))
	}
	if len(metaParts) > 0 {
		fmt.Fprintf(&b, "> %s\n\n", strings.Join(metaParts, " · "))
	}

	view := &asterdoc.View{Doc: doc}
	segs := asterdoc.SplitDocumentSegments(doc.Source, doc)
	firstH1Skipped := false
	for _, seg := range segs {
		switch seg.Kind {
		case asterdoc.SegmentProse:
			text := seg.Text
			if hasFM && seg.Start < bodyStart {
				cut := bodyStart - seg.Start
				if cut >= len(text) {
					continue
				}
				text = text[cut:]
			}
			var outLines []string
			for _, ln := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
				trimmed := strings.TrimSpace(ln)
				if !firstH1Skipped && dispTitle != "" && strings.HasPrefix(trimmed, "# ") {
					h1 := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
					if strings.EqualFold(h1, dispTitle) {
						firstH1Skipped = true
						continue
					}
				}
				if hs, isStep := asterdoc.ParseHeadingStepLine(trimmed); isStep {
					hashes := "##"
					if hs.Level > 1 {
						hashes = "###"
					}
					outLines = append(outLines, hashes+" "+hs.Title)
					continue
				}
				outLines = append(outLines, ln)
			}
			chunk := strings.TrimSpace(strings.Join(outLines, "\n"))
			if chunk != "" {
				b.WriteString(chunk)
				b.WriteString("\n\n")
			}
		case asterdoc.SegmentEmbed:
			if emb := strings.TrimSpace(seg.Text); emb != "" {
				b.WriteString(emb)
				b.WriteString("\n\n")
			}
		case asterdoc.SegmentModule:
			if seg.Module == nil || seg.Module.Kind == "workflow" {
				continue
			}
			md := strings.TrimSpace(formatModuleVisibleText(view, seg.Module.Kind, seg.Module.Data))
			if md != "" {
				b.WriteString(md)
				b.WriteString("\n\n")
			}
		}
	}

	if selRun != nil {
		if rep := strings.TrimSpace(formatRunExportReportMarkdown(selRun)); rep != "" {
			b.WriteString("---\n\n")
			b.WriteString(rep)
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func formatModuleVisibleText(view *asterdoc.View, kind string, data map[string]any) string {
	if data == nil {
		return ""
	}
	if view != nil {
		if md := strings.TrimSpace(view.FormatModuleAsMarkdown(kind, data)); md != "" {
			return md
		}
	}
	switch kind {
	case "step":
		var b strings.Builder
		if title := strings.TrimSpace(stringField(data, "title")); title != "" {
			fmt.Fprintf(&b, "## %s\n\n", title)
		}
		if blks, ok := data["blocks"].([]any); ok {
			for _, raw := range blks {
				if bm, ok := raw.(map[string]any); ok {
					if part := strings.TrimSpace(formatModuleVisibleText(view, stringField(bm, "kind"), bm)); part != "" {
						b.WriteString(part)
						b.WriteString("\n\n")
					}
				}
			}
		}
		return strings.TrimSpace(b.String())
	case "timer":
		title := firstNonEmptyRun(stringField(data, "title"), "计时器")
		dur := fmt.Sprint(data["duration_min"])
		if dur == "" || dur == "<nil>" {
			return "### " + title
		}
		return fmt.Sprintf("### %s（%s 分钟）", title, dur)
	case "figure":
		title := firstNonEmptyRun(stringField(data, "title"), stringField(data, "caption"), "附图")
		src := stringField(data, "src")
		if src != "" {
			return fmt.Sprintf("![%s](%s)", title, src)
		}
		return title
	case "attachment":
		title := firstNonEmptyRun(stringField(data, "title"), stringField(data, "name"), "附件")
		path := firstNonEmptyRun(stringField(data, "path"), stringField(data, "src"))
		if path != "" {
			return fmt.Sprintf("- 附件：[%s](%s)", title, path)
		}
		return "- 附件：" + title
	default:
		var parts []string
		for _, k := range []string{"title", "name", "label", "caption", "text", "markdown", "body", "note", "description"} {
			if s := strings.TrimSpace(stringField(data, k)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	}
}

func (a *app) exportDocumentMarkdown(relPath string, doc *asterdoc.Document, selRun *asterdoc.ScientificRun) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	md := buildHumanReadableMarkdown(doc, title, selRun)
	stem := sanitizeExportStem(title)
	if selRun != nil {
		stem += fmt.Sprintf("-run%d", selRun.RunNumber)
	}
	_, err := a.saveExportBytes(stem+".md", "导出 Markdown 文档 (.md)", mygo.FileFilter{Name: "Markdown", Extensions: []string{"md"}}, []byte(md))
	return err
}

func (a *app) exportDocumentHTML(relPath string, doc *asterdoc.Document, selRun *asterdoc.ScientificRun) error {
	if doc == nil {
		return errors.New("文档尚未解析")
	}
	title := docDisplayTitle(doc, relPath)
	md := buildHumanReadableMarkdown(doc, title, selRun)
	var body strings.Builder
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "### "):
			body.WriteString("<h3>" + html.EscapeString(strings.TrimPrefix(trimmed, "### ")) + "</h3>\n")
		case strings.HasPrefix(trimmed, "## "):
			body.WriteString("<h2>" + html.EscapeString(strings.TrimPrefix(trimmed, "## ")) + "</h2>\n")
		case strings.HasPrefix(trimmed, "# "):
			body.WriteString("<h1>" + html.EscapeString(strings.TrimPrefix(trimmed, "# ")) + "</h1>\n")
		case trimmed == "":
			body.WriteString("<br/>\n")
		default:
			body.WriteString("<p>" + html.EscapeString(line) + "</p>\n")
		}
	}
	htmlDoc := fmt.Sprintf("<!doctype html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\"/><title>%s</title><style>body{font-family:-apple-system,BlinkMacSystemFont,Segoe UI,sans-serif;max-width:860px;margin:32px auto;padding:0 20px;line-height:1.65;color:#18181b;}h1,h2,h3{margin-top:1.4em;}</style></head><body>\n%s</body></html>\n",
		html.EscapeString(title), body.String())
	stem := sanitizeExportStem(title)
	if selRun != nil {
		stem += fmt.Sprintf("-run%d", selRun.RunNumber)
	}
	_, err := a.saveExportBytes(stem+".html", "导出 HTML 文档 (.html)", mygo.FileFilter{Name: "HTML", Extensions: []string{"html"}}, []byte(htmlDoc))
	return err
}

func (a *app) exportActiveDocByFormat(format string) error {
	fmtKey := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	switch fmtKey {
	case "markdown":
		fmtKey = "md"
	case "word":
		fmtKey = "docx"
	}
	if fmtKey == "krt" {
		a.openKRTModal()
		return nil
	}
	if a.shell == nil || a.docStore == nil || a.vault == nil {
		return errors.New("当前实验库未就绪")
	}
	tab := a.shell.ActiveTab()
	if tab == nil || tab.Kind != shell.TabFile || strings.TrimSpace(tab.FilePath) == "" {
		return errors.New("请先打开一份 .md 实验笔记再导出")
	}
	ld, err := a.docStore.Open(tab.FilePath)
	if err != nil {
		return err
	}
	if ld == nil || ld.Parsed == nil {
		return errors.New("当前文档语法尚未闭合，请先修复后再导出")
	}
	var selRun *asterdoc.ScientificRun
	if tab.Mode == shell.ModeReview {
		selRun = a.selectedReviewRunForDesign(tab.FilePath)
	}
	switch fmtKey {
	case "pdf":
		a.startDocumentPDFExport(firstNonEmpty(tab.Title, "实验方案"), "", "", a.vault.Root, ld.Parsed)
		return nil
	case "docx":
		return a.exportDocumentDocx(tab.FilePath, ld.Parsed)
	case "md":
		return a.exportDocumentMarkdown(tab.FilePath, ld.Parsed, selRun)
	case "html":
		return a.exportDocumentHTML(tab.FilePath, ld.Parsed, selRun)
	default:
		return fmt.Errorf("不支持的导出格式 %q（支持 krt / md / html / pdf / docx）", format)
	}
}

type visibleFindHit struct {
	StepID   string
	ModuleID string
}

// collectVisibleFindTargets scans visible document content (skipping YAML frontmatter and
// raw ```asterlab syntax boilerplate) and returns one target entry per case-insensitive match.
func collectVisibleFindTargets(source string, doc *asterdoc.Document, query string) []visibleFindHit {
	qLower := strings.ToLower(strings.TrimSpace(query))
	if qLower == "" {
		return nil
	}
	if source == "" && doc != nil {
		source = doc.Source
	}
	if strings.TrimSpace(source) == "" {
		return nil
	}
	if doc == nil {
		doc, _ = asterdoc.Parse(source)
	}
	_, bodyStart, hasFM := asterdoc.ScanFrontmatter(source)
	if bodyStart > len(source) {
		bodyStart = len(source)
	}

	var hits []visibleFindHit
	appendHits := func(text, stepID, moduleID string) {
		if text == "" {
			return
		}
		cnt := strings.Count(strings.ToLower(text), qLower)
		for i := 0; i < cnt; i++ {
			hits = append(hits, visibleFindHit{StepID: stepID, ModuleID: moduleID})
		}
	}

	if doc != nil {
		stepTree := asterdoc.CachedParseStepTree(source, doc, -1)
		stepIDAt := func(offset int) string {
			if stepTree == nil {
				return ""
			}
			best := ""
			bestSpan := 1<<31 - 1
			for _, sn := range stepTree.Flat {
				if sn != nil && sn.LineStart <= offset && offset < sn.ScopeEnd {
					span := sn.ScopeEnd - sn.LineStart
					if span < bestSpan {
						bestSpan = span
						best = sn.ID
					}
				}
			}
			return best
		}
		view := &asterdoc.View{Doc: doc}
		for _, seg := range asterdoc.SplitDocumentSegments(source, doc) {
			switch seg.Kind {
			case asterdoc.SegmentProse:
				text := seg.Text
				if hasFM && seg.Start < bodyStart {
					cut := bodyStart - seg.Start
					if cut >= len(text) {
						continue
					}
					text = text[cut:]
				}
				appendHits(text, stepIDAt(seg.Start), "")
			case asterdoc.SegmentEmbed:
				appendHits(seg.Text, stepIDAt(seg.Start), "")
			case asterdoc.SegmentModule:
				if seg.Module == nil || seg.Module.Kind == "workflow" {
					continue
				}
				vis := formatModuleVisibleText(view, seg.Module.Kind, seg.Module.Data)
				stepID := stepIDAt(seg.Start)
				if seg.Module.Kind == "step" {
					stepID = seg.Module.ID
				}
				appendHits(vis, stepID, seg.Module.ID)
			}
		}
		return hits
	}

	// Fallback when source failed to parse: scan body lines skipping ```asterlab fences.
	body := strings.ReplaceAll(source[bodyStart:], "\r\n", "\n")
	inAsterFence := false
	for _, ln := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(ln)
		if !inAsterFence {
			if strings.HasPrefix(tr, "```asterlab") {
				inAsterFence = true
				continue
			}
			appendHits(ln, "", "")
		} else {
			if strings.HasPrefix(tr, "```") {
				inAsterFence = false
			}
		}
	}
	return hits
}

// countVisibleFindMatches counts case-insensitive matches in visible document content,
// ignoring YAML frontmatter and raw ```asterlab YAML syntax boilerplate (e.g. schema:/kind:).
func countVisibleFindMatches(source string, doc *asterdoc.Document, query string) int {
	return len(collectVisibleFindTargets(source, doc, query))
}
