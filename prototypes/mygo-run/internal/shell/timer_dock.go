package shell

import (
	"fmt"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/timerbus"
)

// TimerDockPopoverRow represents one row inside the frosted "+N" timer popover list
// displayed when >= 3 active timers run concurrently (XC-2026-002 D1).
type TimerDockPopoverRow struct {
	Key         string
	Source      timerbus.TimerSourceKind
	Title       string
	ActionLabel string // 人工操作 | 等待 | 独立秒表
	DisplayTime string // e.g. "04:58" | "+03:12" | "1:02:05"
	IsOvertime  bool
	Status      timerbus.TimerStatus
	DocRelPath  string
	StepOrOpID  string
	CanPause    bool
	CanResume   bool
	CanComplete bool
	CanJump     bool
}

// TimerDockSummary models the 24px desktop bottom-dock / 28px mobile mini-capsule
// summary view driven by GlobalTimerBus (XC-2026-002 D1).
type TimerDockSummary struct {
	Visible        bool
	Primary        *TimerDockPopoverRow
	OverflowCount  int                   // len(all) - 1
	OverflowBadge  string                // e.g. "+2" when OverflowCount > 0
	UsePopoverList bool                  // true when total active timers >= 3
	TotalCount     int                   // total deduplicated active timers
	PopoverRows    []TimerDockPopoverRow // urgency-sorted list for frosted popover
}

// FormatTimerDuration formats a timer's live countdown/elapsed/overtime value with tnum-friendly digits.
func FormatTimerDuration(e timerbus.GlobalTimerEntry, now time.Time) (string, bool) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	eff := e.EffectiveStatus(now)
	if eff == timerbus.TimerOvertime && e.PlannedSec > 0 {
		over := e.ElapsedSec(now) - e.PlannedSec
		if over < 0 {
			over = 0
		}
		return "+" + formatClockSec(over), true
	}
	if e.PlannedSec > 0 {
		rem := e.RemainingSec(now)
		if rem < 0 {
			return "+" + formatClockSec(-rem), true
		}
		return formatClockSec(rem), false
	}
	return formatClockSec(e.ElapsedSec(now)), false
}

func formatClockSec(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func toDockRow(e timerbus.GlobalTimerEntry, now time.Time) TimerDockPopoverRow {
	eff := e.EffectiveStatus(now)
	disp, overtime := FormatTimerDuration(e, now)
	title := strings.TrimSpace(e.Title)
	if title == "" {
		title = timerbus.ActionKindLabel(e.ActionKind)
	}
	return TimerDockPopoverRow{
		Key:         e.Key,
		Source:      e.Source,
		Title:       title,
		ActionLabel: timerbus.ActionKindLabel(e.ActionKind),
		DisplayTime: disp,
		IsOvertime:  overtime,
		Status:      eff,
		DocRelPath:  e.DocRelPath,
		StepOrOpID:  e.StepOrOpID,
		CanPause:    eff == timerbus.TimerRunning || eff == timerbus.TimerOvertime,
		CanResume:   eff == timerbus.TimerPaused,
		CanComplete: eff == timerbus.TimerRunning || eff == timerbus.TimerPaused || eff == timerbus.TimerOvertime,
		CanJump:     strings.TrimSpace(e.DocRelPath) != "",
	}
}

// BuildTimerDockSummary constructs the bottom-dock summary helper showing the single
// most-urgent timer in the primary slot and a "+N" frosted popover list when >=3 timers are active.
func BuildTimerDockSummary(entries []timerbus.GlobalTimerEntry, now time.Time) TimerDockSummary {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	sorted := timerbus.DeduplicateAndSort(entries, now)
	if len(sorted) == 0 {
		return TimerDockSummary{Visible: false}
	}
	rows := make([]TimerDockPopoverRow, len(sorted))
	for i, e := range sorted {
		rows[i] = toDockRow(e, now)
	}
	primary := rows[0]
	overflow := len(rows) - 1
	badge := ""
	if overflow > 0 {
		badge = fmt.Sprintf("+%d", overflow)
	}
	return TimerDockSummary{
		Visible:        true,
		Primary:        &primary,
		OverflowCount:  overflow,
		OverflowBadge:  badge,
		UsePopoverList: len(rows) >= 3,
		TotalCount:     len(rows),
		PopoverRows:    rows,
	}
}

// CollectShellTimerEntries converges Shell.ActiveTimers (RunWorkspace), Shell.VaultTimers (.md timer@1),
// Shell.BenchTimer (standalone stopwatch/countdown), and optional ScientificRun entries into one
// deduplicated, urgency-sorted GlobalTimerEntry slice without touching shell.go.
func CollectShellTimerEntries(s *Shell, runEntries []timerbus.GlobalTimerEntry, now time.Time) []timerbus.GlobalTimerEntry {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	raw := make([]timerbus.GlobalTimerEntry, 0, len(runEntries)+16)
	for _, r := range runEntries {
		r.Source = timerbus.TimerSourceRun
		raw = append(raw, r)
	}
	if s != nil {
		for _, t := range s.ActiveTimers {
			st := timerbus.TimerPaused
			switch strings.ToLower(strings.TrimSpace(t.Status)) {
			case "running":
				st = timerbus.TimerRunning
			case "overtime":
				st = timerbus.TimerOvertime
			}
			elapsed := int(t.ElapsedS)
			planned := 0
			if t.RemainingS != nil {
				planned = elapsed + int(*t.RemainingS)
			}
			title := strings.TrimSpace(t.RunTitle)
			if tk := strings.TrimSpace(t.TaskKey); tk != "" {
				if title != "" {
					title += " (" + tk + ")"
				} else {
					title = tk
				}
			}
			raw = append(raw, timerbus.GlobalTimerEntry{
				Key:            fmt.Sprintf("rws:%s:%s", t.RunID, t.TimerID),
				Source:         timerbus.TimerSourceRunWorkspace,
				ActionKind:     timerbus.CanonicalActionKind(t.Mode),
				Title:          title,
				RunID:          t.RunID,
				StepOrOpID:     t.TaskKey,
				Status:         st,
				PlannedSec:     planned,
				StartedAt:      now.UTC(),
				AccumulatedSec: elapsed,
			})
		}
		for _, vt := range s.VaultTimers {
			st := timerbus.TimerPaused
			if strings.EqualFold(vt.Status, "running") {
				st = timerbus.TimerRunning
			}
			var started time.Time
			if vt.StartedAt != "" {
				if parsed, err := time.Parse(time.RFC3339, vt.StartedAt); err == nil {
					started = parsed.UTC()
				}
			}
			title := strings.TrimSpace(vt.Title)
			if title == "" {
				title = strings.TrimSpace(vt.DocTitle)
			} else if dt := strings.TrimSpace(vt.DocTitle); dt != "" {
				title = dt + " · " + title
			}
			stepKey := strings.TrimSpace(vt.StepID)
			if stepKey == "" {
				stepKey = strings.TrimSpace(vt.TimerID)
			}
			raw = append(raw, timerbus.GlobalTimerEntry{
				Key:            fmt.Sprintf("doc:%s:%s", vt.RelPath, vt.TimerID),
				Source:         timerbus.TimerSourceDocModule,
				ActionKind:     timerbus.CanonicalActionKind(vt.Mode),
				Title:          title,
				DocRelPath:     vt.RelPath,
				StepOrOpID:     stepKey,
				Status:         st,
				PlannedSec:     vt.PlannedSec,
				StartedAt:      started,
				AccumulatedSec: vt.ElapsedSec,
			})
		}
		if s.BenchTimer.Initialized && (s.BenchTimer.Running || s.BenchTimer.RemainingSec > 0) {
			bt := s.BenchTimer
			st := timerbus.TimerPaused
			var started time.Time
			accum := bt.TotalSec - bt.RemainingSec
			if bt.Running {
				st = timerbus.TimerRunning
				if !bt.StartedAt.IsZero() {
					started = bt.StartedAt.UTC()
					accum = bt.TotalSec - bt.BaseRemSec
				}
			}
			if accum < 0 {
				accum = 0
			}
			action := "wait"
			if bt.ActiveStepIdx >= 0 && bt.ActiveStepIdx < len(bt.Steps) {
				action = timerbus.CanonicalActionKind(bt.Steps[bt.ActiveStepIdx].Mode)
				if action == "" {
					action = "wait"
				}
			}
			id := strings.TrimSpace(bt.ID)
			if id == "" {
				id = "default"
			}
			title := strings.TrimSpace(bt.Title)
			if title == "" {
				title = "台面计时器"
			}
			raw = append(raw, timerbus.GlobalTimerEntry{
				Key:            "bench:" + id,
				Source:         timerbus.TimerSourceBench,
				ActionKind:     action,
				Title:          title,
				Status:         st,
				PlannedSec:     bt.TotalSec,
				StartedAt:      started,
				AccumulatedSec: accum,
				PhaseIndex:     bt.ActiveStepIdx,
				PhaseCount:     len(bt.Steps),
			})
		}
	}
	return timerbus.DeduplicateAndSort(raw, now)
}
