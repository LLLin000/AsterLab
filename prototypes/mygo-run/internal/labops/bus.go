package labops

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// UndoWindow is the unified XC-2026-003 LabOps single-step Undo window (5 seconds).
const UndoWindow = 5 * time.Second

// ChangeScope describes the minimal LabOps entity set invalidated by a store mutation.
type ChangeScope uint16

const (
	ScopeReagent  ChangeScope = 1 << iota // reagent / meta / tx
	ScopeBox                              // cryo box and slot occupancy
	ScopeVivarium                         // vivarium cage / weight / milestone / harvest
	ScopeAll      = ScopeReagent | ScopeBox | ScopeVivarium
)

// ChangeEvent broadcasts one committed LabOps store mutation.
type ChangeEvent struct {
	Revision uint64
	Scope    ChangeScope
	ItemIDs  []string
	BoxIDs   []string
	CageIDs  []string
	Source   string // "ui" | "sync" | "fsnotify" | "undo" | "nous"
	Occurred time.Time
}

// Subscriber receives non-blocking change notifications from ProjectionBus.
type Subscriber interface {
	LabOpsScope() ChangeScope
	OnLabOpsChanged(ev ChangeEvent)
}

// ProjectionBus is the single post-write broadcast hub for LabOps (XC-2026-003).
type ProjectionBus struct {
	rev    atomic.Uint64
	mu     sync.RWMutex
	nextID uint64
	subs   map[uint64]Subscriber

	metaMu     sync.Mutex
	metaLoaded bool
}

// NewProjectionBus creates an empty LabOps ProjectionBus.
func NewProjectionBus() *ProjectionBus {
	return &ProjectionBus{
		subs: make(map[uint64]Subscriber),
	}
}

// Revision returns the monotonic broadcast revision counter.
func (b *ProjectionBus) Revision() uint64 {
	if b == nil {
		return 0
	}
	return b.rev.Load()
}

// Subscribe registers a subscriber and returns an unsubscribe closure.
func (b *ProjectionBus) Subscribe(sub Subscriber) func() {
	if b == nil || sub == nil {
		return func() {}
	}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.subs[id] = sub
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

// NotifyMutated increments Revision and fans out ev to matching subscribers outside the lock.
func (b *ProjectionBus) NotifyMutated(ev ChangeEvent) ChangeEvent {
	if b == nil {
		return ev
	}
	if ev.Scope == 0 {
		ev.Scope = ScopeAll
	}
	if ev.Occurred.IsZero() {
		ev.Occurred = time.Now()
	}
	ev.Revision = b.rev.Add(1)

	b.mu.RLock()
	targets := make([]Subscriber, 0, len(b.subs))
	for _, s := range b.subs {
		if s.LabOpsScope()&ev.Scope != 0 {
			targets = append(targets, s)
		}
	}
	b.mu.RUnlock()

	for _, s := range targets {
		s.OnLabOpsChanged(ev)
	}
	return ev
}

// EnsureMetaLoaded guarantees cold-start metadata loading runs before projections compute health.
// Retries automatically if a previous loader returned an error.
func (b *ProjectionBus) EnsureMetaLoaded(loader func() error) error {
	if b == nil || loader == nil {
		return nil
	}
	b.metaMu.Lock()
	defer b.metaMu.Unlock()
	if b.metaLoaded {
		return nil
	}
	if err := loader(); err != nil {
		return err
	}
	b.metaLoaded = true
	return nil
}

// ResetMetaLoaded clears the cold-start loaded latch (e.g. after vault switch).
func (b *ProjectionBus) ResetMetaLoaded() {
	if b == nil {
		return
	}
	b.metaMu.Lock()
	b.metaLoaded = false
	b.metaMu.Unlock()
}

// TxKind classifies append-only stock ledger entries (pantry.jsonl v2).
type TxKind string

const (
	TxIn      TxKind = "in"
	TxOut     TxKind = "out"
	TxAliquot TxKind = "aliquot"
	TxDiscard TxKind = "discard"
	TxUndo    TxKind = "undo" // 5s Undo reversal entry; never deletes historical tx rows
)

// TxRecord represents one immutable append-only reagent stock ledger entry.
type TxRecord struct {
	TxID          string  `json:"txId"`
	ItemID        string  `json:"itemId"`
	Kind          TxKind  `json:"kind"`
	Delta         float64 `json:"delta"`
	Unit          string  `json:"unit"`
	ReversesTxID  string  `json:"reversesTxId,omitempty"`
	ExperimentRef string  `json:"experimentRef,omitempty"`
	Operator      string  `json:"operator,omitempty"`
	DeviceID      string  `json:"deviceId,omitempty"`
	Note          string  `json:"note,omitempty"`
	CreatedAt     string  `json:"createdAt"` // RFC3339 local time with offset
}

// UndoToken identifies one pending single-step undo entry.
type UndoToken string

// UndoEntry captures the reversible metadata shown in the 5-second Undo Toast.
type UndoEntry struct {
	Token         UndoToken
	Scope         ChangeScope
	Label         string
	ItemID        string
	BoxID         string
	CageID        string
	TxID          string // non-empty for stock tx reversals (appends kind="undo")
	ExperimentRef string
	ReversalData  any // opaque payload for box/vivarium mutations
	CreatedAt     time.Time
	ExpiresAt     time.Time
	Undone        bool
}

// UndoResult returns the effect of a successful Undo call.
type UndoResult struct {
	Entry      UndoEntry
	ReversalTx *TxRecord // non-nil when a stock tx was reversed via append-only TxUndo
}

var (
	// ErrUndoNotFound indicates an unknown Undo token.
	ErrUndoNotFound = errors.New("labops: undo token not found")
	// ErrUndoExpired indicates the 5-second Undo window has elapsed.
	ErrUndoExpired = errors.New("labops: undo window expired")
	// ErrUndoAlreadyApplied prevents double-reversal of the same mutation.
	ErrUndoAlreadyApplied = errors.New("labops: mutation already undone")
	// ErrSealedEntityMutation blocks silent deletion of sealed-experiment-referenced entities.
	ErrSealedEntityMutation = errors.New("labops: entity is referenced by a sealed experiment")
)

// ReversalLedger maintains an append-only transaction log and a 5-second Undo registry
// synchronized with ProjectionBus (XC-2026-003).
type ReversalLedger struct {
	mu      sync.RWMutex
	bus     *ProjectionBus
	txs     []TxRecord
	txByID  map[string]TxRecord
	undos   map[UndoToken]*UndoEntry
	order   []UndoToken
	sealed  func(scope ChangeScope, entityID string) bool
	devCode string
}

// NewReversalLedger constructs a ReversalLedger attached to bus (optional).
func NewReversalLedger(bus *ProjectionBus) *ReversalLedger {
	return &ReversalLedger{
		bus:     bus,
		txByID:  make(map[string]TxRecord),
		undos:   make(map[UndoToken]*UndoEntry),
		devCode: "local",
	}
}

// SetSealedRefChecker installs a guard preventing silent deletion/mutation of sealed entities.
func (l *ReversalLedger) SetSealedRefChecker(fn func(scope ChangeScope, entityID string) bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.sealed = fn
	l.mu.Unlock()
}

// CanDelete checks whether an entity may be deleted without breaking sealed experiments.
func (l *ReversalLedger) CanDelete(scope ChangeScope, entityID string) error {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	fn := l.sealed
	l.mu.RUnlock()
	if fn != nil && fn(scope, entityID) {
		return ErrSealedEntityMutation
	}
	return nil
}

func newID(prefix string, now time.Time) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", prefix, now.UnixNano(), hex.EncodeToString(b[:]))
}

// RecordTx appends an immutable transaction to the ledger, emits a ProjectionBus event,
// and opens a 5-second Undo window that reverses via an append-only TxUndo entry.
func (l *ReversalLedger) RecordTx(tx TxRecord, label string, now time.Time) (TxRecord, UndoToken, error) {
	if l == nil {
		return TxRecord{}, "", errors.New("labops: nil reversal ledger")
	}
	if tx.ItemID == "" {
		return TxRecord{}, "", errors.New("labops: itemId is required")
	}
	if now.IsZero() {
		now = time.Now()
	}
	if tx.TxID == "" {
		tx.TxID = newID("rtx", now)
	}
	if tx.CreatedAt == "" {
		tx.CreatedAt = now.Format(time.RFC3339)
	}
	if tx.DeviceID == "" {
		tx.DeviceID = l.devCode
	}
	if tx.Kind == "" {
		tx.Kind = TxOut
	}
	if label == "" {
		label = fmt.Sprintf("领用 %.4g %s", math.Abs(tx.Delta), tx.Unit)
	}

	token := UndoToken(newID("undo", now))
	entry := &UndoEntry{
		Token:         token,
		Scope:         ScopeReagent,
		Label:         label,
		ItemID:        tx.ItemID,
		TxID:          tx.TxID,
		ExperimentRef: tx.ExperimentRef,
		CreatedAt:     now,
		ExpiresAt:     now.Add(UndoWindow),
	}

	l.mu.Lock()
	if _, dup := l.txByID[tx.TxID]; dup {
		l.mu.Unlock()
		return tx, "", fmt.Errorf("labops: duplicate txId %q", tx.TxID)
	}
	l.txs = append(l.txs, tx)
	l.txByID[tx.TxID] = tx
	l.undos[token] = entry
	l.order = append(l.order, token)
	bus := l.bus
	l.mu.Unlock()

	if bus != nil {
		bus.NotifyMutated(ChangeEvent{
			Scope:    ScopeReagent,
			ItemIDs:  []string{tx.ItemID},
			Source:   "ui",
			Occurred: now,
		})
	}
	return tx, token, nil
}

// RecordMutation registers a reversible non-ledger LabOps mutation (box/cage/reagent edit)
// with the unified 5-second Undo window and broadcasts to ProjectionBus.
func (l *ReversalLedger) RecordMutation(scope ChangeScope, label, entityID string, reversalData any, now time.Time) UndoToken {
	if l == nil {
		return ""
	}
	if now.IsZero() {
		now = time.Now()
	}
	token := UndoToken(newID("undo", now))
	entry := &UndoEntry{
		Token:        token,
		Scope:        scope,
		Label:        label,
		ReversalData: reversalData,
		CreatedAt:    now,
		ExpiresAt:    now.Add(UndoWindow),
	}
	ev := ChangeEvent{Scope: scope, Source: "ui", Occurred: now}
	switch scope {
	case ScopeReagent:
		entry.ItemID = entityID
		if entityID != "" {
			ev.ItemIDs = []string{entityID}
		}
	case ScopeBox:
		entry.BoxID = entityID
		if entityID != "" {
			ev.BoxIDs = []string{entityID}
		}
	case ScopeVivarium:
		entry.CageID = entityID
		if entityID != "" {
			ev.CageIDs = []string{entityID}
		}
	}

	l.mu.Lock()
	l.undos[token] = entry
	l.order = append(l.order, token)
	bus := l.bus
	l.mu.Unlock()

	if bus != nil {
		bus.NotifyMutated(ev)
	}
	return token
}

// Undo executes a single-step reversal if and only if the token is still within UndoWindow (5s).
// For stock transactions, it appends a Kind=TxUndo reversal row referencing ReversesTxID
// and NEVER deletes or mutates the original transaction record.
func (l *ReversalLedger) Undo(token UndoToken, now time.Time) (UndoResult, error) {
	if l == nil {
		return UndoResult{}, ErrUndoNotFound
	}
	if now.IsZero() {
		now = time.Now()
	}

	l.mu.Lock()
	entry, ok := l.undos[token]
	if !ok {
		l.mu.Unlock()
		return UndoResult{}, ErrUndoNotFound
	}
	if entry.Undone {
		l.mu.Unlock()
		return UndoResult{}, ErrUndoAlreadyApplied
	}
	if now.Sub(entry.CreatedAt) > UndoWindow {
		l.mu.Unlock()
		return UndoResult{}, ErrUndoExpired
	}
	entry.Undone = true

	var revPtr *TxRecord
	if entry.TxID != "" {
		orig, hasOrig := l.txByID[entry.TxID]
		if !hasOrig {
			l.mu.Unlock()
			return UndoResult{}, ErrUndoNotFound
		}
		rev := TxRecord{
			TxID:          newID("rtx-undo", now),
			ItemID:        orig.ItemID,
			Kind:          TxUndo,
			Delta:         -orig.Delta,
			Unit:          orig.Unit,
			ReversesTxID:  orig.TxID,
			ExperimentRef: orig.ExperimentRef,
			Operator:      orig.Operator,
			DeviceID:      l.devCode,
			Note:          "5s undo reversal of " + orig.TxID,
			CreatedAt:     now.Format(time.RFC3339),
		}
		l.txs = append(l.txs, rev)
		l.txByID[rev.TxID] = rev
		revCopy := rev
		revPtr = &revCopy
	}
	entryCopy := *entry
	bus := l.bus
	l.mu.Unlock()

	if bus != nil {
		ev := ChangeEvent{
			Scope:    entryCopy.Scope,
			Source:   "undo",
			Occurred: now,
		}
		if entryCopy.ItemID != "" {
			ev.ItemIDs = []string{entryCopy.ItemID}
		}
		if entryCopy.BoxID != "" {
			ev.BoxIDs = []string{entryCopy.BoxID}
		}
		if entryCopy.CageID != "" {
			ev.CageIDs = []string{entryCopy.CageID}
		}
		bus.NotifyMutated(ev)
	}
	return UndoResult{Entry: entryCopy, ReversalTx: revPtr}, nil
}

// ActiveUndo returns the most recent undoable entry still inside the 5-second UndoWindow.
func (l *ReversalLedger) ActiveUndo(now time.Time) (UndoEntry, time.Duration, bool) {
	if l == nil {
		return UndoEntry{}, 0, false
	}
	if now.IsZero() {
		now = time.Now()
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	for i := len(l.order) - 1; i >= 0; i-- {
		e := l.undos[l.order[i]]
		if e == nil || e.Undone {
			continue
		}
		rem := e.ExpiresAt.Sub(now)
		if rem > 0 && now.Sub(e.CreatedAt) <= UndoWindow {
			return *e, rem, true
		}
	}
	return UndoEntry{}, 0, false
}

// Transactions returns an immutable snapshot copy of the append-only ledger.
func (l *ReversalLedger) Transactions() []TxRecord {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]TxRecord, len(l.txs))
	copy(out, l.txs)
	return out
}

// Balance recomputes authoritative stock balance as max(0, baseQty + Σtx.Delta).
func (l *ReversalLedger) Balance(itemID string, baseQty float64) float64 {
	if l == nil {
		return math.Max(0, baseQty)
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	sum := baseQty
	for _, tx := range l.txs {
		if tx.ItemID == itemID {
			sum += tx.Delta
		}
	}
	if sum < 0 {
		return 0
	}
	return sum
}
