package labops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BindingStatus encodes the XC-2026-006 live-vs-frozen state machine.
type BindingStatus uint8

const (
	BindingLocal       BindingStatus = iota // Pure local planning block (no Vault ref)
	BindingLiveSynced                       // Bound to Vault and digest matches snapshot
	BindingLiveDrifted                      // Live Vault state diverged from last snapshot
	BindingFrozen                           // Locked historical snapshot (Run / Seal)
	BindingMissing                          // Bound entity not found in current Vault (offline/deleted)
)

// String returns a human-readable Chinese status label for badges.
func (s BindingStatus) String() string {
	switch s {
	case BindingLocal:
		return "本地草稿"
	case BindingLiveSynced:
		return "实时已同步"
	case BindingLiveDrifted:
		return "存在漂移"
	case BindingFrozen:
		return "历史快照"
	case BindingMissing:
		return "离线快照 · 未连接本库"
	default:
		return "未知"
	}
}

// BindingTargetKind identifies which LabOps entity family an embedded block binds to.
type BindingTargetKind string

const (
	BindReagent  BindingTargetKind = "reagent"
	BindCryoBox  BindingTargetKind = "cryo_box"
	BindVivarium BindingTargetKind = "vivarium"
)

// SnapshotFreeze records an immutable point-in-time freeze metadata header (XC-2026-006).
type SnapshotFreeze struct {
	SnapshotAt     string `json:"snapshotAt" yaml:"snapshot_at"`
	SnapshotDigest string `json:"snapshotDigest" yaml:"snapshot_digest"`
	Reason         string `json:"reason" yaml:"snapshot_reason"` // bind | refresh | run_start | seal
	StoreRevision  uint64 `json:"storeRevision" yaml:"store_rev"`
	SealedByRef    string `json:"sealedByRef,omitempty" yaml:"sealed_ref,omitempty"`
	ReadOnlyLocked bool   `json:"readOnlyLocked" yaml:"read_only_locked"`
}

// BindingContract holds the durable binding descriptor persisted alongside a Markdown sci-block.
type BindingContract struct {
	TargetKind    BindingTargetKind `json:"targetKind" yaml:"target_kind,omitempty"`
	Mode          string            `json:"mode" yaml:"binding_mode,omitempty"` // local | live | frozen
	VaultURI      string            `json:"vaultURI,omitempty" yaml:"vault_uri,omitempty"`
	BoxID         string            `json:"boxID,omitempty" yaml:"vault_box_id,omitempty"`
	VivariumCages []string          `json:"vivariumCages,omitempty" yaml:"vivarium_cage_ids,omitempty"`
	Freeze        *SnapshotFreeze   `json:"freeze,omitempty" yaml:"snapshot_freeze,omitempty"`
}

// ErrSealedUnfreezeBlocked is returned when attempting to unfreeze a sealed block snapshot.
var ErrSealedUnfreezeBlocked = errors.New("labops: cannot unfreeze a sealed historical snapshot")

// UnfreezeBinding transitions a frozen non-sealed block back to live mode.
// Sealed blocks are permanently immutable under XC-2026-012.
func UnfreezeBinding(c BindingContract, docSealed bool) (BindingContract, error) {
	if docSealed || (c.Freeze != nil && (c.Freeze.ReadOnlyLocked || c.Freeze.Reason == "seal" || strings.TrimSpace(c.Freeze.SealedByRef) != "")) {
		return c, ErrSealedUnfreezeBlocked
	}
	c.Mode = "live"
	return c, nil
}

// FieldDiff reports one field-level delta between a frozen snapshot and live Vault truth.
type FieldDiff struct {
	Field       string `json:"field"`
	FrozenValue string `json:"frozenValue"`
	LiveValue   string `json:"liveValue"`
	Severity    string `json:"severity"` // info | warning | blocking
}

// BindingComparison is the unified comparison report returned for reagent_budget, cryo_box, and animal_cage.
type BindingComparison struct {
	TargetKind              BindingTargetKind `json:"targetKind"`
	Status                  BindingStatus     `json:"status"`
	Drifted                 bool              `json:"drifted"`
	FrozenDigest            string            `json:"frozenDigest,omitempty"`
	LiveDigest              string            `json:"liveDigest,omitempty"`
	Diffs                   []FieldDiff       `json:"diffs,omitempty"`
	SlotCollisions          []string          `json:"slotCollisions,omitempty"`
	HarvestedActiveConflict []string          `json:"harvestedActiveConflict,omitempty"`
	CapacityExceeded        bool              `json:"capacityExceeded,omitempty"`
	CanUnfreeze             bool              `json:"canUnfreeze"`
}

// ReagentBudgetSnapshot represents one bound reagent_budget snapshot (live or frozen).
type ReagentBudgetSnapshot struct {
	ItemID       string  `json:"itemId"`
	Name         string  `json:"name"`
	RemainingQty float64 `json:"remainingQty"`
	Unit         string  `json:"unit"`
	LotNo        string  `json:"lotNo,omitempty"`
	Expired      bool    `json:"expired,omitempty"`
	NearExpiry   bool    `json:"nearExpiry,omitempty"`
	LowStock     bool    `json:"lowStock,omitempty"`
	Depleted     bool    `json:"depleted,omitempty"`
}

// CryoBoxSnapshot represents a bound cryo_box grid snapshot (live or frozen).
type CryoBoxSnapshot struct {
	BoxID        string            `json:"boxId"`
	BoxName      string            `json:"boxName"`
	ZoneLabel    string            `json:"zoneLabel"`
	Rows         int               `json:"rows"`
	Cols         int               `json:"cols"`
	OccupiedSlot map[string]string `json:"occupiedSlot,omitempty"`
}

// CryoSlotPlacement describes a planned vial placement submitted from a cryo_box block.
type CryoSlotPlacement struct {
	Slot     string `json:"slot"`
	SampleID string `json:"sampleId"`
	Label    string `json:"label,omitempty"`
}

// AnimalSnapshot represents one animal record inside an animal_cage binding snapshot.
type AnimalSnapshot struct {
	AnimalID string  `json:"animalId"`
	Sex      string  `json:"sex"`
	WeightG  float64 `json:"weightG"`
	Status   string  `json:"status"` // active | harvested | deceased
	Group    string  `json:"group,omitempty"`
}

// AnimalCageSnapshot represents a bound animal_cage snapshot (live or frozen).
type AnimalCageSnapshot struct {
	CageID     string           `json:"cageId"`
	MaxPerCage int              `json:"maxPerCage"`
	Animals    []AnimalSnapshot `json:"animals,omitempty"`
}

func sha256Canonical(v any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func newFreeze(digest, reason string, storeRev uint64, sealedRef string, now time.Time) SnapshotFreeze {
	if now.IsZero() {
		now = time.Now()
	}
	locked := reason == "seal" || strings.TrimSpace(sealedRef) != ""
	return SnapshotFreeze{
		SnapshotAt:     now.Format(time.RFC3339),
		SnapshotDigest: digest,
		Reason:         reason,
		StoreRevision:  storeRev,
		SealedByRef:    strings.TrimSpace(sealedRef),
		ReadOnlyLocked: locked,
	}
}

func effectiveBaseStatus(c BindingContract, liveFound bool, frozenDigest, liveDigest string) BindingStatus {
	if strings.TrimSpace(c.Mode) == "local" && strings.TrimSpace(c.VaultURI) == "" && strings.TrimSpace(c.BoxID) == "" && len(c.VivariumCages) == 0 {
		return BindingLocal
	}
	if strings.TrimSpace(c.Mode) == "frozen" || (c.Freeze != nil && c.Freeze.ReadOnlyLocked) {
		return BindingFrozen
	}
	if !liveFound {
		return BindingMissing
	}
	if frozenDigest != "" && liveDigest != "" && frozenDigest != liveDigest {
		return BindingLiveDrifted
	}
	return BindingLiveSynced
}

func canUnfreeze(c BindingContract, docSealed bool) bool {
	if docSealed {
		return false
	}
	if c.Mode != "frozen" {
		return false
	}
	if c.Freeze != nil && (c.Freeze.ReadOnlyLocked || c.Freeze.Reason == "seal" || strings.TrimSpace(c.Freeze.SealedByRef) != "") {
		return false
	}
	return true
}

// --- Reagent Budget ---

// DigestReagentSnapshot computes the deterministic SHA-256 digest of a ReagentBudgetSnapshot.
func DigestReagentSnapshot(s ReagentBudgetSnapshot) string {
	return sha256Canonical(s)
}

// FreezeReagentSnapshot creates an immutable SnapshotFreeze for a reagent_budget block.
func FreezeReagentSnapshot(s ReagentBudgetSnapshot, reason string, storeRev uint64, sealedRef string, now time.Time) SnapshotFreeze {
	return newFreeze(DigestReagentSnapshot(s), reason, storeRev, sealedRef, now)
}

// CompareReagentBinding compares a frozen/saved reagent_budget snapshot against live Vault state.
func CompareReagentBinding(contract BindingContract, frozen ReagentBudgetSnapshot, live *ReagentBudgetSnapshot, docSealed bool) BindingComparison {
	fd := DigestReagentSnapshot(frozen)
	ld := ""
	if live != nil {
		ld = DigestReagentSnapshot(*live)
	}
	status := effectiveBaseStatus(contract, live != nil, fd, ld)
	cmp := BindingComparison{
		TargetKind:   BindReagent,
		Status:       status,
		Drifted:      live != nil && fd != ld,
		FrozenDigest: fd,
		LiveDigest:   ld,
		CanUnfreeze:  canUnfreeze(contract, docSealed),
	}
	if live == nil {
		return cmp
	}
	if frozen.RemainingQty != live.RemainingQty || frozen.Unit != live.Unit {
		sev := "info"
		if live.RemainingQty < frozen.RemainingQty {
			sev = "warning"
		}
		if live.Depleted {
			sev = "blocking"
		}
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field:       "remainingQty",
			FrozenValue: fmt.Sprintf("%.4g %s", frozen.RemainingQty, frozen.Unit),
			LiveValue:   fmt.Sprintf("%.4g %s", live.RemainingQty, live.Unit),
			Severity:    sev,
		})
	}
	if frozen.LotNo != live.LotNo {
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field: "lotNo", FrozenValue: frozen.LotNo, LiveValue: live.LotNo, Severity: "info",
		})
	}
	if frozen.Expired != live.Expired {
		sev := "info"
		if live.Expired {
			sev = "blocking"
		}
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field: "expired", FrozenValue: strconv.FormatBool(frozen.Expired), LiveValue: strconv.FormatBool(live.Expired), Severity: sev,
		})
	}
	return cmp
}

// --- Cryo Box (XC-2026-006) ---

func normalizeCryoSnapshot(s CryoBoxSnapshot) CryoBoxSnapshot {
	out := CryoBoxSnapshot{
		BoxID:     strings.TrimSpace(s.BoxID),
		BoxName:   strings.TrimSpace(s.BoxName),
		ZoneLabel: strings.TrimSpace(s.ZoneLabel),
		Rows:      s.Rows,
		Cols:      s.Cols,
	}
	if len(s.OccupiedSlot) > 0 {
		out.OccupiedSlot = make(map[string]string, len(s.OccupiedSlot))
		for k, v := range s.OccupiedSlot {
			nk := strings.ToUpper(strings.TrimSpace(k))
			if nk != "" {
				out.OccupiedSlot[nk] = strings.TrimSpace(v)
			}
		}
	}
	return out
}

// DigestCryoBoxSnapshot computes a deterministic SHA-256 digest over a cryo_box snapshot.
func DigestCryoBoxSnapshot(s CryoBoxSnapshot) string {
	norm := normalizeCryoSnapshot(s)
	keys := make([]string, 0, len(norm.OccupiedSlot))
	for k := range norm.OccupiedSlot {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	type slotKV struct {
		Slot  string `json:"s"`
		Value string `json:"v"`
	}
	slots := make([]slotKV, len(keys))
	for i, k := range keys {
		slots[i] = slotKV{Slot: k, Value: norm.OccupiedSlot[k]}
	}
	return sha256Canonical(struct {
		BoxID     string   `json:"boxId"`
		BoxName   string   `json:"boxName"`
		ZoneLabel string   `json:"zoneLabel"`
		Rows      int      `json:"rows"`
		Cols      int      `json:"cols"`
		Slots     []slotKV `json:"slots"`
	}{
		BoxID: norm.BoxID, BoxName: norm.BoxName, ZoneLabel: norm.ZoneLabel,
		Rows: norm.Rows, Cols: norm.Cols, Slots: slots,
	})
}

// FreezeCryoBoxSnapshot creates an immutable SnapshotFreeze for a cryo_box block.
func FreezeCryoBoxSnapshot(s CryoBoxSnapshot, reason string, storeRev uint64, sealedRef string, now time.Time) SnapshotFreeze {
	return newFreeze(DigestCryoBoxSnapshot(s), reason, storeRev, sealedRef, now)
}

// CheckCryoBoxPlacements hard-checks planned vial placements against live occupied slots.
// Returns conflicting slot coordinates (sorted) and never overwrites live vials.
func CheckCryoBoxPlacements(live CryoBoxSnapshot, placements []CryoSlotPlacement) []string {
	norm := normalizeCryoSnapshot(live)
	var collisions []string
	seen := map[string]bool{}
	for _, p := range placements {
		slot := strings.ToUpper(strings.TrimSpace(p.Slot))
		if slot == "" {
			continue
		}
		if existing, occupied := norm.OccupiedSlot[slot]; occupied && existing != "" && !strings.EqualFold(existing, strings.TrimSpace(p.SampleID)) {
			if !seen[slot] {
				seen[slot] = true
				collisions = append(collisions, slot)
			}
		}
	}
	sort.Strings(collisions)
	return collisions
}

// CompareCryoBoxBinding compares a frozen/saved cryo_box snapshot against live Vault state.
func CompareCryoBoxBinding(contract BindingContract, frozen CryoBoxSnapshot, live *CryoBoxSnapshot, planned []CryoSlotPlacement, docSealed bool) BindingComparison {
	nf := normalizeCryoSnapshot(frozen)
	fd := DigestCryoBoxSnapshot(nf)
	ld := ""
	var nl CryoBoxSnapshot
	if live != nil {
		nl = normalizeCryoSnapshot(*live)
		ld = DigestCryoBoxSnapshot(nl)
	}
	status := effectiveBaseStatus(contract, live != nil, fd, ld)
	cmp := BindingComparison{
		TargetKind:   BindCryoBox,
		Status:       status,
		Drifted:      live != nil && fd != ld,
		FrozenDigest: fd,
		LiveDigest:   ld,
		CanUnfreeze:  canUnfreeze(contract, docSealed),
	}
	if live == nil {
		return cmp
	}
	if nf.BoxName != nl.BoxName {
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field: "boxName", FrozenValue: nf.BoxName, LiveValue: nl.BoxName, Severity: "info",
		})
	}
	if nf.ZoneLabel != nl.ZoneLabel {
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field: "zoneLabel", FrozenValue: nf.ZoneLabel, LiveValue: nl.ZoneLabel, Severity: "warning",
		})
	}
	slotSet := map[string]bool{}
	for k := range nf.OccupiedSlot {
		slotSet[k] = true
	}
	for k := range nl.OccupiedSlot {
		slotSet[k] = true
	}
	slots := make([]string, 0, len(slotSet))
	for k := range slotSet {
		slots = append(slots, k)
	}
	sort.Strings(slots)
	for _, slot := range slots {
		fv, lv := nf.OccupiedSlot[slot], nl.OccupiedSlot[slot]
		if fv != lv {
			sev := "warning"
			if fv == "" && lv != "" {
				sev = "blocking"
			}
			cmp.Diffs = append(cmp.Diffs, FieldDiff{
				Field: "slot:" + slot, FrozenValue: fv, LiveValue: lv, Severity: sev,
			})
		}
	}
	if len(planned) > 0 {
		cmp.SlotCollisions = CheckCryoBoxPlacements(nl, planned)
	}
	return cmp
}

// --- Animal Cage (XC-2026-006) ---

func normalizeAnimalCageSnapshot(s AnimalCageSnapshot) AnimalCageSnapshot {
	out := AnimalCageSnapshot{
		CageID:     strings.TrimSpace(s.CageID),
		MaxPerCage: s.MaxPerCage,
	}
	if len(s.Animals) > 0 {
		out.Animals = make([]AnimalSnapshot, len(s.Animals))
		for i, a := range s.Animals {
			out.Animals[i] = AnimalSnapshot{
				AnimalID: strings.TrimSpace(a.AnimalID),
				Sex:      strings.ToUpper(strings.TrimSpace(a.Sex)),
				WeightG:  a.WeightG,
				Status:   strings.ToLower(strings.TrimSpace(a.Status)),
				Group:    strings.TrimSpace(a.Group),
			}
		}
		sort.Slice(out.Animals, func(i, j int) bool {
			return out.Animals[i].AnimalID < out.Animals[j].AnimalID
		})
	}
	return out
}

// DigestAnimalCageSnapshot computes a deterministic SHA-256 digest over an animal_cage snapshot.
func DigestAnimalCageSnapshot(s AnimalCageSnapshot) string {
	return sha256Canonical(normalizeAnimalCageSnapshot(s))
}

// FreezeAnimalCageSnapshot creates an immutable SnapshotFreeze for an animal_cage block.
func FreezeAnimalCageSnapshot(s AnimalCageSnapshot, reason string, storeRev uint64, sealedRef string, now time.Time) SnapshotFreeze {
	return newFreeze(DigestAnimalCageSnapshot(s), reason, storeRev, sealedRef, now)
}

// CompareAnimalCageBinding compares a frozen/saved animal_cage snapshot against live Vault state,
// flagging harvested/deceased animals and MaxPerCage overflow.
func CompareAnimalCageBinding(contract BindingContract, frozen AnimalCageSnapshot, live *AnimalCageSnapshot, plannedAnimalIDs []string, docSealed bool) BindingComparison {
	nf := normalizeAnimalCageSnapshot(frozen)
	fd := DigestAnimalCageSnapshot(nf)
	ld := ""
	var nl AnimalCageSnapshot
	if live != nil {
		nl = normalizeAnimalCageSnapshot(*live)
		ld = DigestAnimalCageSnapshot(nl)
	}
	status := effectiveBaseStatus(contract, live != nil, fd, ld)
	cmp := BindingComparison{
		TargetKind:   BindVivarium,
		Status:       status,
		Drifted:      live != nil && fd != ld,
		FrozenDigest: fd,
		LiveDigest:   ld,
		CanUnfreeze:  canUnfreeze(contract, docSealed),
	}
	if live == nil {
		return cmp
	}
	fMap := make(map[string]AnimalSnapshot, len(nf.Animals))
	for _, a := range nf.Animals {
		fMap[a.AnimalID] = a
	}
	lMap := make(map[string]AnimalSnapshot, len(nl.Animals))
	activeCount := 0
	for _, a := range nl.Animals {
		lMap[a.AnimalID] = a
		if a.Status == "" || a.Status == "active" {
			activeCount++
		}
	}
	// Diff every animal present in either snapshot.
	idSet := map[string]bool{}
	for id := range fMap {
		idSet[id] = true
	}
	for id := range lMap {
		idSet[id] = true
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		fa, inF := fMap[id]
		la, inL := lMap[id]
		switch {
		case inF && !inL:
			cmp.Diffs = append(cmp.Diffs, FieldDiff{
				Field: "animal:" + id, FrozenValue: fa.Status, LiveValue: "removed", Severity: "blocking",
			})
		case !inF && inL:
			cmp.Diffs = append(cmp.Diffs, FieldDiff{
				Field: "animal:" + id, FrozenValue: "absent", LiveValue: la.Status, Severity: "info",
			})
		default:
			if fa.Status != la.Status {
				sev := "warning"
				if la.Status == "harvested" || la.Status == "deceased" {
					sev = "blocking"
				}
				cmp.Diffs = append(cmp.Diffs, FieldDiff{
					Field: "animal:" + id + ".status", FrozenValue: fa.Status, LiveValue: la.Status, Severity: sev,
				})
			}
			if fa.WeightG != la.WeightG {
				cmp.Diffs = append(cmp.Diffs, FieldDiff{
					Field:       "animal:" + id + ".weightG",
					FrozenValue: fmt.Sprintf("%.2f g", fa.WeightG),
					LiveValue:   fmt.Sprintf("%.2f g", la.WeightG),
					Severity:    "info",
				})
			}
			if fa.Group != la.Group {
				cmp.Diffs = append(cmp.Diffs, FieldDiff{
					Field: "animal:" + id + ".group", FrozenValue: fa.Group, LiveValue: la.Group, Severity: "warning",
				})
			}
		}
	}
	// Check planned cohort animals against harvested/deceased live state and cage capacity.
	plannedNew := 0
	for _, pid := range plannedAnimalIDs {
		id := strings.TrimSpace(pid)
		if id == "" {
			continue
		}
		if la, ok := lMap[id]; ok {
			if la.Status == "harvested" || la.Status == "deceased" {
				cmp.HarvestedActiveConflict = append(cmp.HarvestedActiveConflict, id)
			}
		} else {
			plannedNew++
		}
	}
	sort.Strings(cmp.HarvestedActiveConflict)
	if nl.MaxPerCage > 0 && activeCount+plannedNew > nl.MaxPerCage {
		cmp.CapacityExceeded = true
		cmp.Diffs = append(cmp.Diffs, FieldDiff{
			Field:       "capacity",
			FrozenValue: strconv.Itoa(nf.MaxPerCage),
			LiveValue:   fmt.Sprintf("%d/%d", activeCount+plannedNew, nl.MaxPerCage),
			Severity:    "blocking",
		})
	}
	return cmp
}
