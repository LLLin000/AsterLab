package timerbus

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// TimerSourceKind identifies which storage backend owns a timer entry.
// Priority order (highest to lowest): Run > RunWorkspace > DocModule > Bench.
type TimerSourceKind string

const (
	TimerSourceRun          TimerSourceKind = "run"           // ScientificRun (.asterlab/runs/*.json)
	TimerSourceRunWorkspace TimerSourceKind = "run_workspace" // runworkspace Task Timer (runs.TimerRecord)
	TimerSourceDocModule    TimerSourceKind = "doc_timer"     // Markdown inline timer@1 block
	TimerSourceBench        TimerSourceKind = "bench"         // Standalone bench timer (bench_timer.json)
)

// SourcePriority returns the deduplication precedence (lower number = higher priority).
func SourcePriority(k TimerSourceKind) int {
	switch k {
	case TimerSourceRun:
		return 0
	case TimerSourceRunWorkspace:
		return 1
	case TimerSourceDocModule:
		return 2
	case TimerSourceBench:
		return 3
	default:
		return 9
	}
}

// TimerStatus captures the unified XC-2026-002 timer lifecycle state machine.
type TimerStatus string

const (
	TimerIdle      TimerStatus = "idle"
	TimerRunning   TimerStatus = "running"
	TimerPaused    TimerStatus = "paused"
	TimerOvertime  TimerStatus = "overtime"
	TimerCompleted TimerStatus = "completed"
	TimerCancelled TimerStatus = "cancelled"
)

// CanonicalActionKind normalizes legacy aliases (e.g. "incubation") to canonical
// XC-2026-002 action kinds: "hands_on" | "wait" | "".
func CanonicalActionKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "hands_on", "handson", "manual", "active", "人工操作":
		return "hands_on"
	case "wait", "waiting", "incubation", "incubate", "hold", "等待", "孵育":
		return "wait"
	default:
		return ""
	}
}

// ActionKindLabel returns the authoritative Chinese UI label for an action kind.
func ActionKindLabel(raw string) string {
	switch CanonicalActionKind(raw) {
	case "hands_on":
		return "人工操作"
	case "wait":
		return "等待"
	default:
		return "独立秒表"
	}
}

// GlobalTimerEntry is the single authoritative timer snapshot shared across
// desktop dock, mobile mini-capsule, home, calendar, and AsterNous.
type GlobalTimerEntry struct {
	Key              string          `json:"key"`
	Source           TimerSourceKind `json:"source"`
	ActionKind       string          `json:"actionKind,omitempty"`
	Title            string          `json:"title"`
	DocRelPath       string          `json:"docRelPath,omitempty"`
	RunID            string          `json:"runId,omitempty"`
	StepOrOpID       string          `json:"stepOrOpId,omitempty"`
	Status           TimerStatus     `json:"status"`
	PlannedSec       int             `json:"plannedSec"`
	StartedAt        time.Time       `json:"startedAt,omitempty"`
	AccumulatedSec   int             `json:"accumulatedSec"`
	OvertimeNotified bool            `json:"overtimeNotified,omitempty"`
	PhaseIndex       int             `json:"phaseIndex,omitempty"`
	PhaseCount       int             `json:"phaseCount,omitempty"`
}

// IsActive reports whether the timer should appear in active dock snapshots.
func (e GlobalTimerEntry) IsActive() bool {
	switch e.Status {
	case TimerRunning, TimerPaused, TimerOvertime:
		return true
	default:
		return false
	}
}

// ElapsedSec recovers exact elapsed seconds using UTC wall-clock anchors so
// sleep/hibernation and cold restarts never drift or require 1Hz disk writes.
func (e GlobalTimerEntry) ElapsedSec(now time.Time) int {
	elapsed := e.AccumulatedSec
	if elapsed < 0 {
		elapsed = 0
	}
	if (e.Status == TimerRunning || e.Status == TimerOvertime) && !e.StartedAt.IsZero() {
		if now.IsZero() {
			now = time.Now().UTC()
		}
		if delta := int(now.UTC().Sub(e.StartedAt.UTC()).Seconds()); delta > 0 {
			elapsed += delta
		}
	}
	return elapsed
}

// RemainingSec returns remaining seconds for countdown timers (negative when overtime).
// For pure stopwatches (PlannedSec <= 0), it returns 0.
func (e GlobalTimerEntry) RemainingSec(now time.Time) int {
	if e.PlannedSec <= 0 {
		return 0
	}
	return e.PlannedSec - e.ElapsedSec(now)
}

// EffectiveStatus resolves live running->overtime transition purely in memory.
func (e GlobalTimerEntry) EffectiveStatus(now time.Time) TimerStatus {
	if e.Status == TimerRunning && e.PlannedSec > 0 && e.ElapsedSec(now) >= e.PlannedSec {
		return TimerOvertime
	}
	return e.Status
}

// TimerSourceAdapter is implemented by each backend storage owner.
// The bus never touches specific files directly.
type TimerSourceAdapter interface {
	Kind() TimerSourceKind
	ListActive(now time.Time) []GlobalTimerEntry
	StartOrResume(key string, now time.Time) error
	Pause(key string, now time.Time) error
	Complete(key string, now time.Time) error
	Cancel(key string, now time.Time) error
	MarkOvertimeNotified(key string) error
}

// GlobalTimerBus defines the authoritative multi-source timer convergence contract (XC-2026-002).
type GlobalTimerBus interface {
	RegisterSource(adapter TimerSourceAdapter)
	RefreshFromSources(now time.Time)
	TickClock(now time.Time) (newlyOvertime []GlobalTimerEntry)
	ActiveSnapshot(now time.Time) []GlobalTimerEntry
	ClockSignal() *ui.Signal[time.Time]
	StartOrResume(key string, now time.Time) error
	Pause(key string, now time.Time) error
	Complete(key string, now time.Time) error
	Cancel(key string, now time.Time) error
	OnRunEnded(runID string, now time.Time)
	OnJumpToSource(entry GlobalTimerEntry)
}

var (
	// ErrTimerNotFound is returned when an action targets an unknown timer key.
	ErrTimerNotFound = errors.New("timerbus: timer not found")
	// ErrAdapterMissing is returned when the owning adapter is not registered.
	ErrAdapterMissing = errors.New("timerbus: timer adapter not registered")
)

// Bus is the default concurrency-safe implementation of GlobalTimerBus.
// RefreshFromSources reads storage only on explicit lifecycle events;
// TickClock runs purely in memory with zero disk I/O.
type Bus struct {
	mu       sync.RWMutex
	adapters map[TimerSourceKind]TimerSourceAdapter
	entries  map[string]GlobalTimerEntry
	notified map[string]bool
	clockMu  sync.Mutex
	clockSig *ui.Signal[time.Time]
	onJump   func(GlobalTimerEntry)
}

// NewBus constructs a GlobalTimerBus with an initialized UTC clock signal.
func NewBus() *Bus {
	return &Bus{
		adapters: make(map[TimerSourceKind]TimerSourceAdapter),
		entries:  make(map[string]GlobalTimerEntry),
		notified: make(map[string]bool),
		clockSig: ui.NewSignal(time.Now().UTC()),
	}
}

// SetJumpHandler registers the callback invoked by OnJumpToSource.
func (b *Bus) SetJumpHandler(fn func(GlobalTimerEntry)) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.onJump = fn
	b.mu.Unlock()
}

// RegisterSource attaches or replaces a backend source adapter.
func (b *Bus) RegisterSource(adapter TimerSourceAdapter) {
	if b == nil || adapter == nil {
		return
	}
	b.mu.Lock()
	b.adapters[adapter.Kind()] = adapter
	b.mu.Unlock()
}

// ClockSignal returns the reactive 1Hz memory-only clock signal.
func (b *Bus) ClockSignal() *ui.Signal[time.Time] {
	if b == nil {
		return nil
	}
	return b.clockSig
}

// RefreshFromSources reloads cached entries from all registered adapters.
// Call ONLY on lifecycle events (startup, run mutation, doc save, timer action), never at 1Hz.
func (b *Bus) RefreshFromSources(now time.Time) {
	if b == nil {
		return
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	b.mu.RLock()
	adapters := make([]TimerSourceAdapter, 0, len(b.adapters))
	for _, ad := range b.adapters {
		adapters = append(adapters, ad)
	}
	b.mu.RUnlock()

	fresh := make(map[string]GlobalTimerEntry)
	for _, ad := range adapters {
		for _, e := range ad.ListActive(now) {
			if strings.TrimSpace(e.Key) == "" {
				continue
			}
			e.Source = ad.Kind()
			e.ActionKind = CanonicalActionKind(e.ActionKind)
			e.Status = e.EffectiveStatus(now)
			fresh[e.Key] = e
		}
	}

	b.mu.Lock()
	for k, e := range fresh {
		if b.notified[k] || e.OvertimeNotified {
			e.OvertimeNotified = true
			b.notified[k] = true
			fresh[k] = e
		}
	}
	// Prune notification memory only for timers that are no longer active.
	for k := range b.notified {
		if _, ok := fresh[k]; !ok {
			delete(b.notified, k)
		}
	}
	b.entries = fresh
	b.mu.Unlock()
}

// TickClock advances the in-memory clock signal and returns any timers that
// transitioned into overtime for the FIRST time (single-shot notification guarantee).
// Performs zero disk reads and zero 1Hz disk writes; MarkOvertimeNotified is called
// at most once per timer key.
func (b *Bus) TickClock(now time.Time) (newlyOvertime []GlobalTimerEntry) {
	if b == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var toMark []struct {
		key string
		ad  TimerSourceAdapter
	}

	b.mu.Lock()
	for k, e := range b.entries {
		if !e.IsActive() {
			continue
		}
		eff := e.EffectiveStatus(now)
		if eff == TimerOvertime {
			e.Status = TimerOvertime
			if !e.OvertimeNotified && !b.notified[k] {
				e.OvertimeNotified = true
				b.notified[k] = true
				newlyOvertime = append(newlyOvertime, e)
				if ad, ok := b.adapters[e.Source]; ok {
					toMark = append(toMark, struct {
						key string
						ad  TimerSourceAdapter
					}{key: k, ad: ad})
				}
			}
			b.entries[k] = e
		}
	}
	sig := b.clockSig
	b.mu.Unlock()

	for _, m := range toMark {
		_ = m.ad.MarkOvertimeNotified(m.key)
	}
	if sig != nil {
		b.clockMu.Lock()
		sig.Set(now.UTC())
		b.clockMu.Unlock()
	}
	sortEntries(newlyOvertime, now)
	return newlyOvertime
}

// ActiveSnapshot returns deduplicated, urgency-sorted active timers.
// Same (DocRelPath, StepOrOpID) pairs owned by a higher-priority source
// (Run or RunWorkspace) automatically suppress lower-priority doc timer@1 blocks.
func (b *Bus) ActiveSnapshot(now time.Time) []GlobalTimerEntry {
	if b == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	b.mu.RLock()
	raw := make([]GlobalTimerEntry, 0, len(b.entries))
	for _, e := range b.entries {
		if !e.IsActive() {
			continue
		}
		e.Status = e.EffectiveStatus(now)
		e.ActionKind = CanonicalActionKind(e.ActionKind)
		raw = append(raw, e)
	}
	b.mu.RUnlock()

	return DeduplicateAndSort(raw, now)
}

// DeduplicateAndSort applies XC-2026-002 source precedence deduplication and urgency sorting.
func DeduplicateAndSort(raw []GlobalTimerEntry, now time.Time) []GlobalTimerEntry {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	// Track highest-priority source holding each (docRelPath, stepOrOpID) identity.
	type stepIdentity struct {
		doc  string
		step string
	}
	claimed := make(map[stepIdentity]int)
	for _, e := range raw {
		if !e.IsActive() {
			continue
		}
		doc := normalizeRelPath(e.DocRelPath)
		step := strings.TrimSpace(e.StepOrOpID)
		if doc == "" || step == "" {
			continue
		}
		id := stepIdentity{doc: doc, step: step}
		prio := SourcePriority(e.Source)
		if prev, ok := claimed[id]; !ok || prio < prev {
			claimed[id] = prio
		}
	}

	out := make([]GlobalTimerEntry, 0, len(raw))
	seenKeys := make(map[string]bool, len(raw))
	for _, e := range raw {
		if !e.IsActive() || seenKeys[e.Key] {
			continue
		}
		e.ActionKind = CanonicalActionKind(e.ActionKind)
		e.Status = e.EffectiveStatus(now)
		doc := normalizeRelPath(e.DocRelPath)
		step := strings.TrimSpace(e.StepOrOpID)
		if e.Source == TimerSourceDocModule && doc != "" && step != "" {
			if best, ok := claimed[stepIdentity{doc: doc, step: step}]; ok && best < SourcePriority(TimerSourceDocModule) {
				// Active Run / RunWorkspace owns this step; suppress static timer@1.
				continue
			}
		}
		seenKeys[e.Key] = true
		out = append(out, e)
	}
	sortEntries(out, now)
	return out
}

func urgencyBucket(e GlobalTimerEntry, now time.Time) int {
	switch e.EffectiveStatus(now) {
	case TimerOvertime:
		return 0
	case TimerRunning:
		if e.PlannedSec > 0 {
			return 1
		}
		switch CanonicalActionKind(e.ActionKind) {
		case "hands_on":
			return 2
		case "wait":
			return 3
		default:
			return 4
		}
	case TimerPaused:
		return 5
	default:
		return 9
	}
}

func sortEntries(entries []GlobalTimerEntry, now time.Time) {
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		ba, bb := urgencyBucket(a, now), urgencyBucket(b, now)
		if ba != bb {
			return ba < bb
		}
		// Overtime: most overdue (most negative remaining) first.
		if ba == 0 {
			ra, rb := a.RemainingSec(now), b.RemainingSec(now)
			if ra != rb {
				return ra < rb
			}
		}
		// Countdown running: shortest remaining time first.
		if ba == 1 {
			ra, rb := a.RemainingSec(now), b.RemainingSec(now)
			if ra != rb {
				return ra < rb
			}
		}
		// Tie-break by source priority, then key for stability.
		pa, pb := SourcePriority(a.Source), SourcePriority(b.Source)
		if pa != pb {
			return pa < pb
		}
		return a.Key < b.Key
	})
}

func normalizeRelPath(p string) string {
	s := strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	return strings.ToLower(s)
}

func (b *Bus) lookupAdapter(key string) (GlobalTimerEntry, TimerSourceAdapter, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	e, ok := b.entries[key]
	if !ok {
		return GlobalTimerEntry{}, nil, ErrTimerNotFound
	}
	ad, ok := b.adapters[e.Source]
	if !ok {
		return e, nil, ErrAdapterMissing
	}
	return e, ad, nil
}

// StartOrResume dispatches start/resume to the owning adapter and refreshes the snapshot.
func (b *Bus) StartOrResume(key string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, ad, err := b.lookupAdapter(key)
	if err != nil {
		return err
	}
	if err := ad.StartOrResume(key, now); err != nil {
		return err
	}
	b.RefreshFromSources(now)
	return nil
}

// Pause dispatches pause to the owning adapter and refreshes the snapshot.
func (b *Bus) Pause(key string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, ad, err := b.lookupAdapter(key)
	if err != nil {
		return err
	}
	if err := ad.Pause(key, now); err != nil {
		return err
	}
	b.RefreshFromSources(now)
	return nil
}

// Complete dispatches completion to the owning adapter and refreshes the snapshot.
func (b *Bus) Complete(key string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, ad, err := b.lookupAdapter(key)
	if err != nil {
		return err
	}
	if err := ad.Complete(key, now); err != nil {
		return err
	}
	b.RefreshFromSources(now)
	return nil
}

// Cancel dispatches cancellation to the owning adapter and refreshes the snapshot.
func (b *Bus) Cancel(key string, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, ad, err := b.lookupAdapter(key)
	if err != nil {
		return err
	}
	if err := ad.Cancel(key, now); err != nil {
		return err
	}
	b.RefreshFromSources(now)
	return nil
}

// OnRunEnded cancels every active timer belonging to runID so finished or aborted
// runs never leave zombie entries in the bottom dock.
func (b *Bus) OnRunEnded(runID string, now time.Time) {
	id := strings.TrimSpace(runID)
	if b == nil || id == "" {
		return
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	b.mu.RLock()
	var targets []struct {
		key string
		ad  TimerSourceAdapter
	}
	for k, e := range b.entries {
		if e.RunID == id && e.IsActive() {
			if ad, ok := b.adapters[e.Source]; ok {
				targets = append(targets, struct {
					key string
					ad  TimerSourceAdapter
				}{key: k, ad: ad})
			}
		}
	}
	b.mu.RUnlock()

	for _, t := range targets {
		_ = t.ad.Cancel(t.key, now)
	}
	b.RefreshFromSources(now)
}

// OnJumpToSource invokes the registered jump handler for the given timer entry.
func (b *Bus) OnJumpToSource(entry GlobalTimerEntry) {
	if b == nil {
		return
	}
	b.mu.RLock()
	fn := b.onJump
	b.mu.RUnlock()
	if fn != nil {
		fn(entry)
	}
}
