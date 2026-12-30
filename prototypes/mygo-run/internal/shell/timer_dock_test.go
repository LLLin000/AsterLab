package shell

import (
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labops"
	"asterlab-mygo-prototype/internal/timerbus"
	"asterlab-mygo-prototype/internal/vault"
)

func TestXC002_BottomDockSummarySinglePrimaryAndPopoverWhen3Plus(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	empty := BuildTimerDockSummary(nil, now)
	if empty.Visible {
		t.Fatalf("expected hidden dock when 0 timers active")
	}

	two := []timerbus.GlobalTimerEntry{
		{Key: "run:1", Source: timerbus.TimerSourceRun, ActionKind: "wait", Title: "一抗等待", Status: timerbus.TimerRunning, PlannedSec: 600, StartedAt: now.Add(-100 * time.Second)},
		{Key: "bench:1", Source: timerbus.TimerSourceBench, ActionKind: "hands_on", Title: "台面", Status: timerbus.TimerRunning, PlannedSec: 120, StartedAt: now.Add(-100 * time.Second)},
	}
	sum2 := BuildTimerDockSummary(two, now)
	if !sum2.Visible || sum2.Primary == nil || sum2.Primary.Key != "bench:1" {
		t.Fatalf("expected bench:1 (20s rem) as primary, got %+v", sum2)
	}
	if sum2.OverflowBadge != "+1" || sum2.UsePopoverList {
		t.Fatalf("expected +1 badge without >=3 popover list, got %+v", sum2)
	}

	three := append(two, timerbus.GlobalTimerEntry{
		Key: "doc:a:m1", Source: timerbus.TimerSourceDocModule, ActionKind: "incubation",
		Title: "封闭", DocRelPath: "exp/a.md", StepOrOpID: "m1",
		Status: timerbus.TimerRunning, PlannedSec: 60, StartedAt: now.Add(-125 * time.Second), // overtime +01:05
	})
	sum3 := BuildTimerDockSummary(three, now)
	if !sum3.UsePopoverList || sum3.TotalCount != 3 || sum3.OverflowCount != 2 || sum3.OverflowBadge != "+2" {
		t.Fatalf("expected >=3 frosted popover summary (+2), got %+v", sum3)
	}
	if sum3.Primary.Key != "doc:a:m1" || !sum3.Primary.IsOvertime || sum3.Primary.DisplayTime != "+01:05" {
		t.Fatalf("expected overtime doc timer as primary +01:05, got %+v", sum3.Primary)
	}
	if sum3.Primary.ActionLabel != "等待" {
		t.Fatalf("expected canonical label 等待, got %q", sum3.Primary.ActionLabel)
	}
}

func TestXC002_CollectShellTimerEntriesConvergesSourcesAndDedupes(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	s := &Shell{
		VaultTimers: []vault.VaultTimerEntry{
			{RelPath: "exp/a.md", StepID: "t1", TimerID: "tm1", DocTitle: "静态重复", Title: "孵育", Mode: "incubation", Status: "running", PlannedSec: 300, StartedAt: now.Add(-60 * time.Second).Format(time.RFC3339)},
			{RelPath: "exp/b.md", StepID: "t2", TimerID: "tm2", DocTitle: "独立文档计时", Title: "封闭", Mode: "wait", Status: "running", PlannedSec: 300, StartedAt: now.Add(-120 * time.Second).Format(time.RFC3339)},
		},
		BenchTimer: BenchTimerState{
			Initialized: true, ID: "bt1", Title: "台面等待",
			TotalSec: 600, RemainingSec: 400, BaseRemSec: 500, Running: true, StartedAt: now.Add(-100 * time.Second),
		},
	}
	runEntries := []timerbus.GlobalTimerEntry{
		{Key: "run:r1:t1", DocRelPath: "exp/a.md", StepOrOpID: "t1", Title: "Run 优先", ActionKind: "wait", Status: timerbus.TimerRunning, PlannedSec: 300, StartedAt: now.Add(-200 * time.Second)},
	}
	got := CollectShellTimerEntries(s, runEntries, now)
	if len(got) != 3 {
		t.Fatalf("expected 3 deduplicated entries across sources, got %d: %+v", len(got), got)
	}
	if got[0].Key != "run:r1:t1" {
		t.Fatalf("expected Run timer most urgent (100s rem), got %s", got[0].Key)
	}
}

func TestXC003_LabOpsUndoToastModel(t *testing.T) {
	ledger := labops.NewReversalLedger(nil)
	t0 := time.Date(2026, 12, 30, 11, 0, 0, 0, time.Local)
	_, tok, err := ledger.RecordTx(labops.TxRecord{ItemID: "r1", Kind: labops.TxOut, Delta: -1, Unit: "mL"}, "领用 1 mL", t0)
	if err != nil {
		t.Fatal(err)
	}
	toast := BuildLabOpsUndoToast(ledger, t0.Add(1500*time.Millisecond))
	if !toast.Visible || toast.Token != tok || toast.ActionLabel != "撤销" {
		t.Fatalf("unexpected active toast: %+v", toast)
	}
	expired := BuildLabOpsUndoToast(ledger, t0.Add(6*time.Second))
	if expired.Visible {
		t.Fatalf("expected toast hidden after 5s window, got %+v", expired)
	}
}
