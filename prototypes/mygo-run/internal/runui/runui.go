package runui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/notebook"
	"asterlab-mygo-prototype/internal/resultgrid"
	"asterlab-mygo-prototype/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
)

// State is the real UI state; never fake success.
type State string

const (
	StateLoading         State = "loading"
	StateReady           State = "ready"
	StateDraft           State = "draft"
	StateSaving          State = "saving"
	StateSaved           State = "saved"
	StateValidationError State = "validation_error"
	StateError           State = "error"
	StateBlocked         State = "blocked"
	StateEmpty           State = "empty"
)

type Task struct {
	Key       string
	Title     string
	Timepoint string
	Status    string
	AssayID   string
	// Endpoint/Unit come from the frozen assay design, not from an earlier
	// measurement. A task with neither cannot produce a valid readout.
	Endpoint string
	Unit     string
	// DesignStepID is the frozen design's workflow node this task executes.
	// Empty means unresolved; the surface says so instead of guessing.
	DesignStepID      string
	ProtocolVersionID string
	Instruction       string
	Parameters        []FrozenParameter
	// Checks are the frozen protocol step's real checks, never placeholders.
	Checks []TaskCheck
}

type FrozenParameter struct {
	Key   string
	Label string
	Value string
	Unit  string
}

func (t Task) Done() bool { return t.Status == "completed" }

// taskSkipped reports the terminal rule-skip status Core projects. A skipped
// step never offers completion in any Run surface.
func taskSkipped(t *Task) bool {
	return t != nil && (t.Status == "skipped" || t.Status == "skipped_by_rule")
}

type TaskCheck struct {
	CheckID     string
	Label       string
	Instruction string
	Blocking    bool
}

type CheckAck struct {
	CheckID string
	Status  string
}

type CheckRow struct {
	Key  string
	Task string
	Def  TaskCheck
}

type Measurement struct {
	SampleID string
	Endpoint string
	Value    float64
	Unit     string
}

type AuditInfo struct {
	ActorID    string
	RecordedAt string
	Decision   string
	Warnings   []string
}

type Event struct {
	Kind      string
	Message   string
	TaskKey   string
	StepPath  string
	AssayID   string
	Timepoint string
	Checks    []CheckAck
}

type RunView struct {
	Title            string
	Status           string
	Revision         uint64
	DesignRevision   uint64
	AsterDocRevision uint64
	Tasks            []Task
	Measurements     []Measurement
	Events           []Event
	Audit            *AuditInfo
	// Modules renders the frozen design's reus able modules for a task. The
	// application supplies it; Run never edits the frozen plan through it.
	Modules func(c *ui.Context, task Task)
}

type DraftRow struct {
	SampleID string
	Value    string
}

type Draft struct {
	Rows  []DraftRow
	Error string
}

type Callbacks struct {
	SaveReadout  func(measurements []Measurement)
	SaveBatch    func(schema resultgrid.Schema, cells []resultgrid.Cell)
	CompleteTask func(taskKey string, checks []CheckAck)
	SaveChecks   func(taskKey string, checks []CheckAck)
	SelectTask   func(taskKey string)
	OpenBatch    func(batchID string)
}

type Workspace struct {
	View       RunView
	State      State
	Draft      Draft
	Grid       *resultgrid.Grid
	PlateView  bool
	ReviewView bool
	FullWidth  bool
	Callbacks  Callbacks
	Selected   string
	Width      int
	// Modules renders the frozen design's reusable modules for a task; the
	// application supplies it. Run never edits the frozen plan through it.
	Modules func(c *ui.Context, task Task)
	// Notebook is this run's read-only timeline; NotebookView switches the
	// surface between execution and the timeline.
	Notebook     notebook.Notebook
	NotebookView bool
	NotebookList components.ListState
	NotebookOpen map[string]bool
	Narrow       bool
	Error        string
	// CheckState holds one persistent bool per frozen check so the checkbox
	// keeps its value across frames. SavedChecks is what storage last returned;
	// a difference queues one SaveChecks call on the next frame.
	CheckState   map[string]*bool
	SavedChecks  map[string]bool
	CheckSaving  bool
	pendingCheck string
}

func NewWorkspace(v RunView, cb Callbacks) *Workspace {
	w := &Workspace{View: v, State: StateLoading, Callbacks: cb, Width: 1200}
	w.SyncChecks()
	w.Draft = NewDraft(v)
	if len(v.Tasks) == 0 && len(v.Measurements) == 0 {
		w.State = StateEmpty
	} else {
		w.State = StateReady
	}
	if w.Selected == "" {
		w.Selected = currentTaskKey(v.Tasks)
	}
	return w
}

func NewDraft(v RunView) Draft {
	rows := make([]DraftRow, 0, len(v.Measurements))
	for _, m := range v.Measurements {
		rows = append(rows, DraftRow{SampleID: m.SampleID, Value: formatValue(m.Value)})
	}
	if len(rows) == 0 {
		rows = []DraftRow{{}, {}}
	}
	return Draft{Rows: rows}
}

func currentTaskKey(tasks []Task) string {
	for _, t := range tasks {
		if !t.Done() {
			return t.Key
		}
	}
	if len(tasks) > 0 {
		return tasks[len(tasks)-1].Key
	}
	return ""
}

func formatValue(v float64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func (w *Workspace) isNarrow() bool {
	if w.Narrow {
		return true
	}
	if w.Width > 0 && w.Width <= 1000 {
		return true
	}
	return false
}

func (w *Workspace) shouldStack() bool {
	c := ui.Current()
	if w.isNarrow() {
		return true
	}
	if c != nil {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		cW, _ := c.Size()
		if cW > 0 && cW <= 1000 {
			return true
		}
	}
	return false
}

func (w *Workspace) currentTask() *Task {
	for i := range w.View.Tasks {
		if w.View.Tasks[i].Key == w.Selected {
			return &w.View.Tasks[i]
		}
	}
	if len(w.View.Tasks) > 0 {
		return &w.View.Tasks[0]
	}
	return nil
}

func (w *Workspace) taskCounts() (done, total int) {
	for _, t := range w.View.Tasks {
		total++
		if t.Done() {
			done++
		}
	}
	return
}

func (w *Workspace) parseDraft() ([]Measurement, string) {
	var ms []Measurement
	hasValid := false
	for _, r := range w.Draft.Rows {
		id := strings.TrimSpace(r.SampleID)
		valStr := strings.TrimSpace(r.Value)
		if id == "" && valStr == "" {
			continue
		}
		if id == "" {
			return nil, "样本 / 孔位不能为空"
		}
		if valStr == "" {
			continue
		}
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			return nil, "测量值格式错误: " + valStr
		}
		hasValid = true
		ep, unit := "", ""
		if task := w.currentTask(); task != nil {
			ep, unit = task.Endpoint, task.Unit
		}
		if ep == "" && len(w.View.Measurements) > 0 {
			ep = w.View.Measurements[0].Endpoint
			unit = w.View.Measurements[0].Unit
		}
		if ep == "" {
			return nil, "当前任务没有可用的测量终点"
		}
		ms = append(ms, Measurement{SampleID: id, Endpoint: ep, Value: v, Unit: unit})
	}
	if !hasValid {
		return nil, "至少填写一条有效数值"
	}
	return ms, ""
}

func (w *Workspace) saveChecks(taskKey string) {
	if w.Callbacks.SaveChecks == nil {
		return
	}
	w.CheckSaving = true
	w.Callbacks.SaveChecks(taskKey, w.acks(taskKey))
}

func (w *Workspace) save() {
	if w.Grid != nil && w.Callbacks.SaveBatch != nil {
		if w.Grid.Preview != nil {
			w.Error = "请先确认或取消粘贴预览"
			w.Grid.Error = w.Error
			w.Grid.State = resultgrid.StateError
			return
		}
		w.State = StateSaving
		w.Grid.State = resultgrid.StateSaving
		w.Grid.Error = ""
		w.Error = ""
		w.Callbacks.SaveBatch(w.Grid.Schema, append([]resultgrid.Cell(nil), w.Grid.Cells...))
		return
	}
	ms, err := w.parseDraft()
	if err != "" {
		w.State = StateValidationError
		w.Draft.Error = err
		w.Error = err
		return
	}
	w.State = StateSaving
	w.Draft.Error = ""
	w.Error = ""
	if w.Callbacks.SaveReadout != nil {
		w.Callbacks.SaveReadout(ms)
	}
}

func (w *Workspace) complete() {
	t := w.currentTask()
	if t == nil {
		return
	}
	if taskSkipped(t) {
		// A rule-skipped step is terminal: completing it would contradict
		// Core's projected status. The button is disabled too; this guards
		// programmatic callers.
		return
	}
	if len(w.openBlocking(t)) > 0 {
		// The panel already explains which checks block completion; clicking
		// complete must not invent an error state or hide the checklist.
		return
	}
	w.State = StateSaving
	if w.Callbacks.CompleteTask != nil {
		w.Callbacks.CompleteTask(t.Key, w.acks(t.Key))
	}
}

func valueOrUnrecorded(value string) string {
	if strings.TrimSpace(value) == "" {
		return "未记录"
	}
	return value
}

func labelOr(label, fallback string) string {
	if strings.TrimSpace(label) != "" {
		return label
	}
	return fallback
}

func checkKey(taskKey, checkID string) string { return taskKey + "\x00" + checkID }

// SyncChecks rebuilds checkbox state from the loaded snapshot. A check counts
// as confirmed only when a stored event says "passed"; anything else, including
// an old event with no checks, stays unconfirmed.
func (w *Workspace) SyncChecks() {
	states := map[string]*bool{}
	saved := map[string]bool{}
	for _, task := range w.View.Tasks {
		for _, check := range task.Checks {
			key := checkKey(task.Key, check.CheckID)
			on := false
			if states[key] == nil {
				states[key] = &on
				saved[key] = false
			}
		}
	}
	for _, event := range w.View.Events {
		for _, ack := range event.Checks {
			for _, task := range w.View.Tasks {
				if !eventMatchesTask(event, task) {
					continue
				}
				key := checkKey(task.Key, ack.CheckID)
				on := ack.Status == "passed"
				states[key] = &on
				saved[key] = on
			}
		}
	}
	w.CheckState = states
	w.SavedChecks = saved
	w.CheckSaving = false
	w.pendingCheck = ""
}

func eventMatchesTask(event Event, task Task) bool {
	if event.TaskKey != "" {
		return event.TaskKey == task.Key
	}
	if event.StepPath != task.Title {
		return false
	}
	if event.AssayID != "" && task.AssayID != "" && event.AssayID != task.AssayID {
		return false
	}
	return event.Timepoint == task.Timepoint
}

func (w *Workspace) checkOn(taskKey, checkID string) *bool {
	key := checkKey(taskKey, checkID)
	if w.CheckState == nil {
		w.CheckState = map[string]*bool{}
	}
	on := w.CheckState[key]
	if on == nil {
		value := false
		on = &value
		w.CheckState[key] = on
	}
	if w.SavedChecks == nil {
		w.SavedChecks = map[string]bool{}
	}
	return on
}

func (w *Workspace) openBlocking(task *Task) []TaskCheck {
	open := []TaskCheck{}
	for _, check := range task.Checks {
		if check.Blocking && !*w.checkOn(task.Key, check.CheckID) {
			open = append(open, check)
		}
	}
	return open
}

func (w *Workspace) acks(taskKey string) []CheckAck {
	acks := []CheckAck{}
	for _, task := range w.View.Tasks {
		if task.Key != taskKey {
			continue
		}
		for _, check := range task.Checks {
			// Core accepts passed/failed/blocked/skipped. An unchecked box is
			// persisted as failed, never as an invented "pending" status.
			status := "failed"
			if *w.checkOn(taskKey, check.CheckID) {
				status = "passed"
			}
			acks = append(acks, CheckAck{CheckID: check.CheckID, Status: status})
		}
	}
	return acks
}

func View(w *Workspace) {
	c := ui.Current()
	if w == nil {
		return
	}
	if w.pendingCheck != "" && !w.CheckSaving {
		task := w.pendingCheck
		w.pendingCheck = ""
		w.saveChecks(task)
	}
	t := c.Theme()
	tokens := theme.GetTokens(t)

	// Keyboard shortcuts
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		w.save()
	})
	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if c.Shortcut(ui.Cmd, ui.KeyN) && w.Grid == nil {
		w.Draft.Rows = append(w.Draft.Rows, DraftRow{})
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		// Header bar with status and metadata
		// TODO(mygo 1.0): .Background(tokens.CardBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tokens.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(52), s.Padding(0, 16), s.Align(s.Center), s.Background(tokens.CardBackground), s.BorderWidth(1), s.BorderColor(tokens.CardBorder)).Children(func() {
			// TODO(mygo 1.0): .FontSize(t.Rem(1.29)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(w.View.Title).Style(s.FontSize(t.Rem(1.29)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MaxWidth(520)) // UX-P3: 18px → Rem.
			tab := 0
			if w.NotebookView {
				tab = 1
			}
			components.Tabs(&tab, components.TabsHighlight, "执行", "运行日志")
			w.NotebookView = tab == 1
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.Grid != nil {
				ui.Button("保存").OnClick(func() { w.save() })
			}
			ui.Spacer()
			// Metadata Badges
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.View.Status != "" {
					// TODO(mygo 1.0): .Background(tokens.NeutralBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.NeutralBg)).Children(func() {
						// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tokens.NeutralText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.View.Status).Style(s.FontSize(t.Rem(0.79)), s.TextColor(tokens.NeutralText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
					})
				}
				// TODO(mygo 1.0): .Background(tokens.NeutralBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.NeutralBg)).Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tokens.NeutralText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("rev %d", w.View.Revision).Style(s.FontSize(t.Rem(0.79)), s.TextColor(tokens.NeutralText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
				})
				// Save State Badge
				renderStateBadge(w.State, tokens)
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.State == StateLoading {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正在加载实验运行数据…").Style(s.FontSize(t.Rem(1)), s.TextColor(s.Palette.TextMuted)) // UX-P3: 14px → Rem.
			})
			return
		}
		if w.NotebookView {
			notebookPanel(w, t)
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.State == StateEmpty {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("当前运行暂无任务与测量记录").Style(s.FontSize(t.Rem(1)), s.TextColor(s.Palette.TextMuted)) // UX-P3: 14px → Rem.
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.State == StateBlocked {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Column().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(1.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("运行阻塞").Style(s.FontSize(t.Rem(1.14)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger)) // UX-P3: 16px → Rem.
					// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(w.Error).Style(s.FontSize(t.Rem(0.93)), s.TextColor(s.Palette.TextMuted)) // UX-P3: 13px → Rem.
				})
			})
			return
		}

		// Scrollable main workspace body
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.FullWidth || w.shouldStack() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(16)).Children(func() {
					recordPanel(w, t, tokens)
					plateCard(w, t, tokens)
					taskPanel(w, t, tokens)
					readinessCard(w, t, tokens)
				})
			} else {
				// 2 balanced proportional columns: Left (Execution & Readiness), Right (Plate & Flow)
				ui.Box().Style(s.Width(s.Fill), s.Columns(s.Tracks(s.Fr(1), s.Fr(1))), s.Gap(16), s.Padding(16)).Children(func() {
					ui.Column().Style(s.Gap(16)).Children(func() {
						recordPanel(w, t, tokens)
						readinessCard(w, t, tokens)
					})
					ui.Column().Style(s.Gap(16)).Children(func() {
						plateCard(w, t, tokens)
						taskPanel(w, t, tokens)
					})
				})
			}
		})
	})
}

func renderStateBadge(state State, tokens theme.Tokens) {
	c := ui.Current()
	switch state {
	case StateSaving:
		// TODO(mygo 1.0): .Background(tokens.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.WarningBg)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("⏳ 保存中…").Style(s.FontSize(c.Theme().Rem(0.79)), s.TextColor(tokens.WarningText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
		})
	case StateSaved:
		// TODO(mygo 1.0): .Background(tokens.SuccessBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.SuccessBg)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.SuccessText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("✓ 已保存").Style(s.FontSize(c.Theme().Rem(0.79)), s.TextColor(tokens.SuccessText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
		})
	case StateValidationError, StateError, StateBlocked:
		// TODO(mygo 1.0): .Background(tokens.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.DangerBg)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("⚠ 错误").Style(s.FontSize(c.Theme().Rem(0.79)), s.TextColor(tokens.DangerText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
		})
	case StateDraft:
		// TODO(mygo 1.0): .Background(tokens.NeutralBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.NeutralBg)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.NeutralText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("● 草稿 (未保存)").Style(s.FontSize(c.Theme().Rem(0.79)), s.TextColor(tokens.NeutralText)) // UX-P3: 11px → Rem.
		})
	default:
		// TODO(mygo 1.0): .Background(tokens.NeutralBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(tokens.NeutralBg)).Children(func() {
			// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.NeutralText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("● 就绪").Style(s.FontSize(c.Theme().Rem(0.79)), s.TextColor(tokens.NeutralText)) // UX-P3: 11px → Rem.
		})
	}
}

func recordPanel(w *Workspace, t *ui.Theme, tokens theme.Tokens) {
	// TODO(mygo 1.0): .Background(tokens.CardBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tokens.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(16), s.Padding(20), s.Radius(12), s.Background(tokens.CardBackground), s.BorderWidth(1), s.BorderColor(tokens.CardBorder)).Children(func() {
		ct := w.currentTask()
		taskTitle := "当前任务"
		if ct != nil && ct.Title != "" {
			taskTitle = "当前任务 · " + ct.Title
		}
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(t.Rem(1.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(taskTitle).Style(s.FontSize(t.Rem(1.14)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 16px → Rem.
			ui.Spacer()
			done, total := w.taskCounts()
			// TODO(mygo 1.0): .Background(tokens.NeutralBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(2, 8), s.Radius(6), s.Background(tokens.NeutralBg)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.NeutralText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("任务进度 %d/%d", done, total).Style(s.FontSize(t.Rem(0.79)), s.TextColor(tokens.NeutralText), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
			})
		})
		// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("具体操作条件继承已选 Protocol").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.

		// Task chips stepper
		// Task chips stepper with wrapping to avoid clipping
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range w.View.Tasks {
				task := w.View.Tasks[i]
				selected := task.Key == w.Selected
				bg := tokens.NeutralBg
				txtColor := tokens.NeutralText
				if selected {
					bg = t.Accent
					txtColor = t.AccentText
				}
				label := task.Title
				if task.Timepoint != "" {
					label = task.Timepoint + " " + label
				}
				if task.AssayID != "" {
					label += " · " + task.AssayID
				}
				if task.Done() {
					label += " ✓"
				}
				key := task.Key
				// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Style(s.Radius(8), s.Padding(6, 12), s.Background(bg))
				b.Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(txtColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(s.FontSize(t.Rem(0.86)), s.TextColor(txtColor), s.FontWeight(s.Bold)) // UX-P3: 12px → Rem.
				})
				// TODO(mygo 1.0): this handler changes w.Selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					w.Selected = key
					if w.Callbacks.SelectTask != nil {
						w.Callbacks.SelectTask(key)
					}
				})
			}
		})
		ui.Divider()

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.Grid != nil {
			ui.Row().Style(s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): this handler changes w.PlateView, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("Plate").OnClick(func() {
					w.PlateView = true
				})
				ui.Button("Table").OnClick(func() {
					w.PlateView = false
				})
				// TODO(mygo 1.0): this handler changes w.FullWidth, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("全宽编辑").OnClick(func() {
					w.PlateView = false
					w.FullWidth = !w.FullWidth
				})
				// TODO(mygo 1.0): this handler changes w.ReviewView, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("汇总").OnClick(func() {
					w.ReviewView = true
				})
				ui.Button("原始表格").OnClick(func() {
					w.ReviewView = false
				})
			})
			if w.ReviewView {
				reviewPanel(w, t, tokens)
			} else if w.PlateView {
				plateGrid(w.Grid)
			} else {
				resultgrid.View(w.Grid, resultgrid.Options{FullWidth: w.FullWidth})
				switch w.Grid.State {
				case resultgrid.StateDraft:
					w.State = StateDraft
				case resultgrid.StateError:
					w.State = StateError
					w.Error = w.Grid.Error
				}
			}
		} else {
			label := "原始测量记录"
			if len(w.View.Measurements) > 0 {
				m := w.View.Measurements[0]
				label = m.Endpoint
				if m.Unit != "" {
					label += " (" + m.Unit + ")"
				}
			}
			ui.Column().Style(s.Gap(6)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(1.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(t.Rem(1.07)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 15px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("仅记录原始读数；派生结果由 assay 结果表独立呈现").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
			})
			ui.Box().Style(s.Columns(s.Tracks(s.Fr(1), s.Fr(1), s.Fixed(36))), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("样本 / 孔位").Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("原始测量值").Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted), s.FontWeight(s.Bold)) // UX-P3: 11px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("").Style(s.FontSize(t.Rem(0.79))) // UX-P3: 11px → Rem.
				for i := range w.Draft.Rows {
					i := i
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep w.Draft.Rows[i].SampleID in a *ui.Signal and pass it
					inp1 := ui.TextInput(&w.Draft.Rows[i].SampleID).Placeholder("样本编号 (如 Control-1)")
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if inp1.Changed() {
						w.State = StateDraft
					}
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep w.Draft.Rows[i].Value in a *ui.Signal and pass it
					inp2 := ui.TextInput(&w.Draft.Rows[i].Value).Placeholder("原始测量值")
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if inp2.Changed() {
						w.State = StateDraft
					}
					if len(w.Draft.Rows) > 1 {
						ui.Button("✕").OnClick(func() {
							w.Draft.Rows = append(w.Draft.Rows[:i], w.Draft.Rows[i+1:]...)
							w.State = StateDraft
						})
					} else {
						ui.Spacer()
					}
				}
			})
			// TODO(mygo 1.0): this handler changes w.Draft.Rows, w.State, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("+ 新增一行 (Ctrl+N)").OnClick(func() {
				w.Draft.Rows = append(w.Draft.Rows, DraftRow{})
				w.State = StateDraft
			})
		}
		// Notifications
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.State == StateValidationError || w.State == StateError || w.Draft.Error != "" {
			msg := w.Draft.Error
			if msg == "" {
				msg = w.Error
			}
			// TODO(mygo 1.0): .Background(tokens.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tokens.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(10, 14), s.Radius(8), s.Background(tokens.DangerBg), s.BorderWidth(1), s.BorderColor(tokens.DangerText)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("⚠ "+msg).Style(s.FontSize(t.Rem(0.86)), s.TextColor(tokens.DangerText), s.FontWeight(s.Bold)) // UX-P3: 12px → Rem.
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.State == StateSaved {
			// TODO(mygo 1.0): .Background(tokens.SuccessBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tokens.SuccessText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(10, 14), s.Radius(8), s.Background(tokens.SuccessBg), s.BorderWidth(1), s.BorderColor(tokens.SuccessText)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.SuccessText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("✓ 记录已成功持久化至实验记录").Style(s.FontSize(t.Rem(0.86)), s.TextColor(tokens.SuccessText), s.FontWeight(s.Bold)) // UX-P3: 12px → Rem.
			})
		}

		// Action buttons
		open := []TaskCheck{}
		if ct != nil {
			open = w.openBlocking(ct)
		}
		if len(open) > 0 {
			names := make([]string, 0, len(open))
			for _, check := range open {
				names = append(names, labelOr(check.Label, check.CheckID))
			}
			// TODO(mygo 1.0): .Background(tokens.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(8, 12), s.Radius(6), s.Background(tokens.WarningBg)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("完成前需确认："+strings.Join(names, "、")).Style(s.FontSize(t.Rem(0.86)), s.TextColor(tokens.WarningText)) // UX-P3: 12px → Rem.
			})
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			saveLabel := "保存读数 (Ctrl+S)"
			if w.State == StateSaving {
				saveLabel = "保存中…"
			}
			// TODO(mygo 1.0): .Background(t.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			btnSave := ui.ButtonBase().Style(s.Radius(8), s.Padding(8, 20), s.Background(t.Accent)).OnClick(func() { w.save() })
			btnSave.Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(saveLabel).Style(s.FontSize(t.Rem(0.93)), s.FontWeight(s.Bold), s.TextColor(t.AccentText)) // UX-P3: 13px → Rem.
			})

			btnComplete := ui.Button("完成本步").Style(s.Radius(8), s.Padding(8, 16)).
				Disabled(len(open) > 0 || taskSkipped(ct))
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if btnComplete.Clicked() && len(open) == 0 && !taskSkipped(ct) {
				w.complete()
			}
		})
	})
}

func plateCard(w *Workspace, t *ui.Theme, tokens theme.Tokens) {
	// TODO(mygo 1.0): .Background(tokens.CardBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tokens.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(12), s.Padding(20), s.Radius(12), s.Background(tokens.CardBackground), s.BorderWidth(1), s.BorderColor(tokens.CardBorder)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(1.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("空间板视图 · 只读").Style(s.FontSize(t.Rem(1.07)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 15px → Rem.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.Grid == nil {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("当前任务尚无 assay schema").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
			return
		}
		plateGrid(w.Grid)
	})
}

func plateGrid(grid *resultgrid.Grid) {
	c := ui.Current()
	if grid == nil || grid.Rows() == 0 || grid.Columns() == 0 {
		return
	}
	ui.Column().Style(s.Gap(3)).Children(func() {
		// TODO(mygo 1.0): .Columns(grid.Columns() + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Columns(s.Repeat(grid.Columns()+1, s.Fr(1))), s.Gap(3)).Children(func() {
			ui.Text("")
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, label := range grid.Schema.ColumnLabels {
				// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.64)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(c.Theme().Rem(0.64)), s.FontWeight(s.Bold)) // UX-P3: 9px → Rem.
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for row, label := range grid.Schema.RowLabels {
				// TODO(mygo 1.0): .FontSize(c.Theme().Rem(0.64)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(c.Theme().Rem(0.64)), s.FontWeight(s.Bold)) // UX-P3: 9px → Rem.
				for col := range grid.Columns() {
					cell, _ := grid.CellAt(row, col)
					value := "—"
					if cell.Value != nil {
						value = strconv.FormatFloat(*cell.Value, 'g', -1, 64)
					}
					cellLabel := value
					if cell.SampleID != "" {
						cellLabel = cell.SampleID + " · " + value
					}
					rr, cc := row, col
					ui.Button(cellLabel).OnClick(func() {
						grid.SetSelection(resultgrid.Selection{StartRow: rr, StartColumn: cc, EndRow: rr, EndColumn: cc})
					})
				}
			}
		})
	})
}

// notebookRow is one line of the timeline: a day heading or a stored record.
type notebookRow struct {
	key   string
	day   string
	entry *notebook.Entry
}

// notebookPanel renders the stored timeline with Onevra's List, following the
// activity-feed pattern: day headings, a category icon per record, the action
// first, its time right-aligned, and details folded behind one disclosure.
func notebookPanel(w *Workspace, t *ui.Theme) {
	entries := w.Notebook.Entries
	rows := notebookRows(entries)
	w.NotebookList.Key = func(i int) any { return rows[i].key }
	if w.NotebookOpen == nil {
		w.NotebookOpen = map[string]bool{}
	}
	// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(t.Space(6)), s.Gap(t.Space(3))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .FontSize(t.Rem(1.43)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("运行日志").Style(s.FontSize(t.Rem(1.43)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 20px → Rem.
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("只读 · 系统记录").Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("Design rev %d · %d 条记录", w.Notebook.DesignRevision, len(entries)).
				Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(entries) == 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("此运行还没有可追溯的记录。").Style(s.FontSize(t.Rem(0.93)), s.TextColor(t.TextMuted)) // UX-P3: 13px → Rem.
			return
		}
		components.List(&w.NotebookList, len(rows), func(i int) {
			row := rows[i]
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if row.entry == nil {
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(3), 0), s.Gap(t.Space(2)), s.Align(s.Center)).
					Children(func() {
						// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(row.day).Style(s.FontSize(t.Rem(0.79)), s.FontWeight(s.Bold), s.TextColor(t.TextMuted), s.NoShrink(true)) // UX-P3: 11px → Rem.
						// TODO(mygo 1.0): .Background(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Grow(1), s.Height(1), s.Background(t.Border))
					})
				return
			}
			entry := *row.entry
			open := w.NotebookOpen[entry.ID]
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2.5), 0), s.Gap(t.Space(3)), s.Align(s.Start)).Children(func() {
					// TODO(mygo 1.0): .Radius(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(t.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(t.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(t.Space(7), t.Space(7)).Style(s.NoShrink(true), s.Radius(t.Space(2)), s.BorderWidth(1), s.BorderColor(t.Border), s.Background(t.Background), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						components.Icon(notebookIcon(entry.Category)).
							Size(t.Space(3.5), t.Space(3.5)).TextColor(t.TextMuted)
					})
					// TODO(mygo 1.0): .Gap(t.Space(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(.75))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .FontSize(t.Rem(1.0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(entry.Title).Style(s.FontSize(t.Rem(1.0)), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"))
							ui.Spacer()
							main, secondary := entryTime(entry)
							ui.Column().Style(s.Align(s.End)).Children(func() {
								// TODO(mygo 1.0): .FontSize(t.Rem(.78)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(main).Style(s.FontSize(t.Rem(.78)), s.TextColor(t.TextMuted), s.FontFeatures("tnum"))
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if secondary != "" {
									// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(secondary).Style(s.FontSize(t.Rem(.7)), s.TextColor(t.TextMuted), s.FontFeatures("tnum"))
								}
							})
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if summary := entrySummary(entry); summary != "" {
							// TODO(mygo 1.0): .FontSize(t.Rem(.78)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(summary).Style(s.FontSize(t.Rem(.78)), s.TextColor(t.TextMuted))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if entry.Note != "" {
							// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(entry.Note).Style(s.FontSize(t.Rem(.72)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(entry.References) > 0 {
							first := entry.References[0]
							// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("来源："+first.Label+" "+first.ID).Style(s.FontSize(t.Rem(.72)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
						}
						// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						switch entry.Trace {
						case notebook.TraceInvalid:
							// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("来源失效：引用的记录在此运行中不存在。").
								Style(s.FontSize(t.Rem(.72)), s.TextColor(t.Warning))
						case notebook.TraceMissing:
							// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("来源未记录：这条记录无法追溯到原始数据。").
								Style(s.FontSize(t.Rem(.72)), s.TextColor(t.Warning))
						}
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
							if w.Callbacks.OpenBatch != nil {
								for _, ref := range entry.References {
									if ref.Kind != "readout_batch" {
										continue
									}
									batchID := ref.ID
									if components.Button("打开原始孔板", components.ButtonGhost).Clicked() {
										w.Callbacks.OpenBatch(batchID)
									}
									break
								}
							}
							if entry.TaskID != "" {
								if components.Button("查看任务", components.ButtonGhost).Clicked() {
									w.Selected = entry.TaskID
									w.NotebookView = false
									if w.Callbacks.SelectTask != nil {
										w.Callbacks.SelectTask(entry.TaskID)
									}
								}
							}
							components.Collapsible("详情", &open, components.CollapsibleOptions{}, func() {
								// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								for _, detail := range entry.Details {
									// TODO(mygo 1.0): .FontSize(t.Rem(.78)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(detail.Label+"："+detail.Value).Style(s.FontSize(t.Rem(.78)), s.TextColor(t.TextMuted))
								}
								// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								for _, ref := range entry.References {
									// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("来源："+ref.Label+" "+ref.ID).Style(s.FontSize(t.Rem(.72)), s.TextColor(t.TextMuted))
								}
							})
							w.NotebookOpen[entry.ID] = open
						})
					})
				})
				ui.Divider()
			})
		}).Fill()
	})
}

func notebookRows(entries []notebook.Entry) []notebookRow {
	rows := make([]notebookRow, 0, len(entries)+4)
	last := "\x00"
	for i := range entries {
		day := notebookDay(entries[i])
		if day != last {
			// The same heading may reappear when unknown-time records sit at
			// both ends of the stored order; the index keeps row keys unique.
			rows = append(rows, notebookRow{key: fmt.Sprintf("day:%s:%d", day, i), day: day})
			last = day
		}
		rows = append(rows, notebookRow{key: "entry:" + entries[i].ID, entry: &entries[i]})
	}
	return rows
}

// notebookDay groups by the stored time's local calendar day. A record without
// a stored time gets its own honest group instead of an invented date.
func notebookDay(entry notebook.Entry) string {
	raw := entry.RecordedAt
	if raw == "" {
		raw = entry.OccurredAt
	}
	if raw == "" {
		return "时间未记录"
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "时间未记录"
	}
	local := at.Local()
	y, m, d := local.Date()
	now := time.Now()
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, time.Local)
	date := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	switch {
	case date.Equal(today):
		return "今天"
	case date.Equal(today.AddDate(0, 0, -1)):
		return "昨天"
	}
	return local.Format("2006 年 1 月 2 日")
}

func entryTime(entry notebook.Entry) (main, secondary string) {
	raw := entry.RecordedAt
	if raw == "" {
		raw = entry.OccurredAt
	}
	if raw == "" {
		return "未记录", ""
	}
	main = timeOnly(raw)
	if entry.OccurredAt != "" && entry.RecordedAt != "" && entry.OccurredAt != entry.RecordedAt {
		secondary = "发生 " + timeOnly(entry.OccurredAt)
	}
	return main, secondary
}

func entrySummary(entry notebook.Entry) string {
	parts := []string{}
	if entry.TaskID != "" {
		parts = append(parts, "任务 "+entry.TaskID)
	}
	if entry.DesignStepID != "" {
		parts = append(parts, "步骤 "+entry.DesignStepID)
	}
	for _, detail := range entry.Details {
		if detail.Label == "时间点" {
			parts = append(parts, detail.Value)
		}
	}
	return strings.Join(parts, " · ")
}

func notebookIcon(category notebook.Category) *ui.SVG {
	switch category {
	case notebook.Execution:
		return lucide.Play()
	case notebook.Checklist:
		return lucide.ListChecks()
	case notebook.Measurement:
		return lucide.Table2()
	case notebook.Observation:
		return lucide.Eye()
	case notebook.Deviation:
		return lucide.TriangleAlert()
	}
	return lucide.Settings()
}

func recordedLabel(entry notebook.Entry) string {
	raw := entry.RecordedAt
	if raw == "" {
		raw = entry.OccurredAt
	}
	if raw == "" {
		return "时间未记录"
	}
	if entry.RecordedAt == "" {
		return timeOnly(raw)
	}
	return timeOnly(raw)
}

func timeOnly(raw string) string {
	if len(raw) >= 16 {
		return raw[11:16]
	}
	return raw
}

// reviewPanel is the read-only derivation view: per-sample technical
// replicates with recorded, missing and excluded counts. It never edits cells
// and never turns a count of wells into an independent biological n.
func reviewPanel(w *Workspace, t *ui.Theme, tokens theme.Tokens) {
	review := resultgrid.Summarize(w.Grid)
	ui.Column().Style(s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(1.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("结果审阅").Style(s.FontSize(t.Rem(1.07)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 15px → Rem.
		// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%s · v%d · 冻结设计", review.SchemaID, review.SchemaVersion).
			Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(review.Rows) == 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("尚无已记录的读数。").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
			return
		}
		ui.Row().Style(s.Gap(12)).Children(func() {
			for _, header := range []string{"样本", "组别", "字段", "记录", "缺失", "排除", "均值", "SD"} {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(header).Style(s.FontSize(t.Rem(0.79)), s.FontWeight(s.Bold), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			}
		})
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, row := range review.Rows {
			ui.Row().Style(s.Gap(12)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(row.SampleID).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.Text)) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(row.Group).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(row.Field).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", row.Recorded).Style(s.FontSize(t.Rem(0.86)), s.FontFeatures("tnum")) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", row.Missing).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.Warning), s.FontFeatures("tnum")) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", row.Excluded).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted), s.FontFeatures("tnum")) // UX-P3: 12px → Rem.
				if row.Recorded == 0 {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("—").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
					// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("—").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
					return
				}
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.4g", row.Mean).Style(s.FontSize(t.Rem(0.86)), s.FontFeatures("tnum")) // UX-P3: 12px → Rem.
				if row.Recorded < 2 {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("—").Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
				} else {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.4g", row.SD).Style(s.FontSize(t.Rem(0.86)), s.FontFeatures("tnum")) // UX-P3: 12px → Rem.
				}
			})
		}
		// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("按样本汇总技术重复（算术均值、样本 SD，n−1）；生物学重复 n 不由孔位或行数推导。").
			Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
	})
}

func taskPanel(w *Workspace, t *ui.Theme, tokens theme.Tokens) {
	// TODO(mygo 1.0): .Background(tokens.CardBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tokens.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(8), s.Padding(16), s.Radius(8), s.Background(tokens.CardBackground), s.BorderWidth(1), s.BorderColor(tokens.CardBorder)).Children(func() {
		ct := w.currentTask()
		// TODO(mygo 1.0): .FontSize(t.Rem(1.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("任务与结果").Style(s.FontSize(t.Rem(1.07)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 15px → Rem.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct == nil {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("当前运行没有任务").Style(s.FontSize(t.Rem(0.93)), s.TextColor(t.TextMuted)) // UX-P3: 13px → Rem.
			return
		}
		title := ct.Title
		if ct.Timepoint != "" {
			title = ct.Timepoint + " · " + title
		}
		// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(s.FontSize(t.Rem(0.93)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 13px → Rem.
		// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("任务 "+ct.Key+" · "+ct.Status).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		// Right-side inspector keeps its existing primary recording flow visible: UX-P1/UX-LAYOUT.
		// Frozen protocol details are an inspector section; UX-P2/P3 and UX-STATE.
		ui.Divider()
		// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("协议与参数 · 只读 · 已冻结").Style(s.FontSize(t.Rem(0.86)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 12px → Rem.
		// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("已冻结 · 无编辑入口").Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct.ProtocolVersionID != "" {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("协议版本 "+ct.ProtocolVersionID).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		}
		// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("实验记录 v%d · 方案第 %d 版 · 冻结流程 #%d",
			w.View.Revision, w.View.DesignRevision, w.View.AsterDocRevision).
			Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct.Instruction != "" {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("操作说明").Style(s.FontSize(t.Rem(0.79)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 11px → Rem.
			// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ct.Instruction).Style(s.FontSize(t.Rem(0.86)), s.TextColor(t.Text)) // UX-P3: 12px → Rem.
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(ct.Parameters) > 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("冻结参数").Style(s.FontSize(t.Rem(0.79)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 11px → Rem.
			for _, p := range ct.Parameters {
				value := strings.TrimSpace(strings.Join([]string{p.Value, p.Unit}, " "))
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(labelOr(p.Label, p.Key)+" · "+value).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ct.AssayID != "" {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Assay "+ct.AssayID).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(ct.Checks) > 0 {
			ui.Divider()
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("执行检查").Style(s.FontSize(t.Rem(0.86)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 12px → Rem.
				open := w.openBlocking(ct)
				if len(open) > 0 {
					// TODO(mygo 1.0): .Background(tokens.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Padding(2, 6), s.Radius(5), s.Background(tokens.DangerBg)).Children(func() {
						// TODO(mygo 1.0): .FontSize(t.Rem(0.71)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tokens.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 项阻塞", len(open)).Style(s.FontSize(t.Rem(0.71)), s.TextColor(tokens.DangerText), s.FontWeight(s.Bold)) // UX-P3: 10px → Rem.
					})
				} else {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d/%d 已确认", len(ct.Checks)-len(open), len(ct.Checks)).
						Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
				}
			})
			for _, check := range ct.Checks {
				check := check
				on := w.checkOn(ct.Key, check.CheckID)
				box := components.Checkbox(on, labelOr(check.Label, check.CheckID))
				if box.Changed() {
					w.pendingCheck = ct.Key
				}
				if check.Instruction != "" {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(check.Instruction).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
				}
				if check.Blocking && !*on {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tokens.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("阻塞：未确认").Style(s.FontSize(t.Rem(0.79)), s.TextColor(tokens.DangerText)) // UX-P3: 11px → Rem.
				}
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.Modules != nil {
			ui.Divider()
			if ct.DesignStepID == "" {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("未关联设计步骤").Style(s.FontSize(t.Rem(0.86)), s.FontWeight(s.Bold), s.TextColor(t.TextMuted)) // UX-P3: 12px → Rem.
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("该任务没有 design_step_id：可能来自旧运行，或设计把同一检测关联到了多个步骤。不按标题猜测对应模块。").
					Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			} else {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("设计模块 · "+ct.DesignStepID).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
				w.Modules(*ct)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.Grid != nil {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("结果表 %s · %d × %d", w.Grid.Schema.ID, w.Grid.Rows(), w.Grid.Columns()).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		} else if len(w.View.Measurements) > 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("已记录 %d 条原始测量", len(w.View.Measurements)).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		} else {
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("尚无结果记录").Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
		}
	})
}

func readinessCard(w *Workspace, t *ui.Theme, tokens theme.Tokens) {
	// TODO(mygo 1.0): .Background(tokens.CardBackground) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tokens.CardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(14), s.Padding(20), s.Radius(12), s.Background(tokens.CardBackground), s.BorderWidth(1), s.BorderColor(tokens.CardBorder)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.Rem(1.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("实验就绪检查").Style(s.FontSize(t.Rem(1.07)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 15px → Rem.

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.View.Audit != nil {
			ui.Divider()
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("创建记录").Style(s.FontSize(t.Rem(0.79)), s.FontWeight(s.Bold), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			actor := w.View.Audit.ActorID
			if actor == "" {
				actor = "未记录"
			}
			// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("操作者 "+actor+" · "+valueOrUnrecorded(w.View.Audit.RecordedAt)).
				Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
			for _, warning := range w.View.Audit.Warnings {
				// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("警告："+warning).Style(s.FontSize(t.Rem(0.79)), s.TextColor(tokens.WarningText)) // UX-P3: 11px → Rem.
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(w.View.Events) > 0 {
			ui.Divider()
			// TODO(mygo 1.0): .FontSize(t.Rem(0.93)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("运行事件").Style(s.FontSize(t.Rem(0.93)), s.FontWeight(s.Bold), s.TextColor(t.Text)) // UX-P3: 13px → Rem.
			for _, e := range w.View.Events {
				ui.Row().Style(s.Padding(3, 6)).Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(0.79)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(e.Kind+": "+e.Message).Style(s.FontSize(t.Rem(0.79)), s.TextColor(t.TextMuted)) // UX-P3: 11px → Rem.
				})
			}
		}
	})
}
