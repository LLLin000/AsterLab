// Code generated to eliminate the schedule fork; single source of truth is AsterCore/schedule.
package schedule

import (
	coreschedule "github.com/LLLin000/AsterCore/schedule"
)

// --- Exported Types ---
type (
	Domain = coreschedule.Domain
	Event = coreschedule.Event
	EventKind = coreschedule.EventKind
	Filter = coreschedule.Filter
	Severity = coreschedule.Severity
	UpcomingSummary = coreschedule.UpcomingSummary
)

// --- Exported Constants ---
const (
	DomainExperiment = coreschedule.DomainExperiment
	DomainReagent = coreschedule.DomainReagent
	DomainVivarium = coreschedule.DomainVivarium
	KindAnimalArrival = coreschedule.KindAnimalArrival
	KindAnimalDosing = coreschedule.KindAnimalDosing
	KindAnimalHarvest = coreschedule.KindAnimalHarvest
	KindAnimalWeigh = coreschedule.KindAnimalWeigh
	KindExpDone = coreschedule.KindExpDone
	KindExpPlanned = coreschedule.KindExpPlanned
	KindExpRunning = coreschedule.KindExpRunning
	KindIACUCExpiry = coreschedule.KindIACUCExpiry
	KindQuarantineEnd = coreschedule.KindQuarantineEnd
	KindReagentExpired = coreschedule.KindReagentExpired
	KindReagentExpirySoon = coreschedule.KindReagentExpirySoon
	KindReagentOpened = coreschedule.KindReagentOpened
	KindReagentPurchase = coreschedule.KindReagentPurchase
	KindReagentRestock = coreschedule.KindReagentRestock
	SeverityDanger = coreschedule.SeverityDanger
	SeverityInfo = coreschedule.SeverityInfo
	SeveritySuccess = coreschedule.SeveritySuccess
	SeverityWarning = coreschedule.SeverityWarning
)

// --- Exported Functions ---
var (
	DefaultFilter = coreschedule.DefaultFilter
	FilterEvents = coreschedule.FilterEvents
	IndexByDate = coreschedule.IndexByDate
	KindLabel = coreschedule.KindLabel
	SummarizeUpcoming = coreschedule.SummarizeUpcoming
)
