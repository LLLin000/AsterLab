package shell

import (
	"fmt"
	"math"
	"time"

	"asterlab-mygo-prototype/internal/labops"
)

// LabOpsUndoToastModel represents the unified 5-second top-right Undo Toast view state (XC-2026-003 D-XC03-3).
type LabOpsUndoToastModel struct {
	Visible     bool
	Token       labops.UndoToken
	Message     string
	ActionLabel string // "撤销"
	RemainingMS int64
	Scope       labops.ChangeScope
}

// BuildLabOpsUndoToast derives the current 5-second Undo Toast view model from a ReversalLedger.
func BuildLabOpsUndoToast(ledger *labops.ReversalLedger, now time.Time) LabOpsUndoToastModel {
	if ledger == nil {
		return LabOpsUndoToastModel{Visible: false}
	}
	entry, rem, ok := ledger.ActiveUndo(now)
	if !ok {
		return LabOpsUndoToastModel{Visible: false}
	}
	remMS := rem.Milliseconds()
	if remMS < 0 {
		remMS = 0
	}
	sec := int(math.Ceil(rem.Seconds()))
	if sec < 1 {
		sec = 1
	}
	msg := entry.Label
	if msg == "" {
		msg = "已更新实验室数据"
	}
	return LabOpsUndoToastModel{
		Visible:     true,
		Token:       entry.Token,
		Message:     fmt.Sprintf("%s（%ds 内可撤销）", msg, sec),
		ActionLabel: "撤销",
		RemainingMS: remMS,
		Scope:       entry.Scope,
	}
}
