package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	corescimath "github.com/LLLin000/AsterCore/scimath"
)

// RunLifecycleStatus tracks the execution lifecycle state of one independent ScientificRun.
type RunLifecycleStatus string

const (
	RunStatusRunning   RunLifecycleStatus = "running"
	RunStatusPaused    RunLifecycleStatus = "paused"
	RunStatusCompleted RunLifecycleStatus = "completed"
)

// RunOperationStatus tracks operation-level readiness and execution completion inside a Run.
type RunOperationStatus string

const (
	RunOpPending   RunOperationStatus = "pending"
	RunOpBlocked   RunOperationStatus = "blocked"
	RunOpCompleted RunOperationStatus = "completed"
	RunOpSkipped   RunOperationStatus = "skipped"
)

// RunCellCountRecord holds live bench hemocytometer measurements isolated to one ScientificRun.
type RunCellCountRecord struct {
	SquareCounts     []int     `json:"squareCounts,omitempty"`
	DeadCounts       []int     `json:"deadCounts,omitempty"`
	DilutionFactor   float64   `json:"dilutionFactor"`
	ChamberVolumeML  float64   `json:"chamberVolumeML,omitempty"`
	ViableCellsPerML float64   `json:"viableCellsPerML"`
	TotalCellsPerML  *float64  `json:"totalCellsPerML,omitempty"`
	ViabilityPct     *float64  `json:"viabilityPct,omitempty"`
	LowViabilityWarn bool      `json:"lowViabilityWarn,omitempty"`
	RecordedAt       time.Time `json:"recordedAt"`
}

// RunSeedingDerived holds deterministic cell-seeding outputs derived inside one ScientificRun.
type RunSeedingDerived struct {
	TargetWells        int      `json:"targetWells"`
	TargetCellsPerWell float64  `json:"targetCellsPerWell"`
	VolumePerWellUL    float64  `json:"volumePerWellUL"`
	OveragePct         float64  `json:"overagePct"`
	TotalCellsNeeded   float64  `json:"totalCellsNeeded"`
	TotalSuspensionUL  float64  `json:"totalSuspensionUL"`
	StockSuspensionUL  *float64 `json:"stockSuspensionUL,omitempty"`
	MediaVolumeUL      *float64 `json:"mediaVolumeUL,omitempty"`
	MicroPipetteWarn   bool     `json:"microPipetteWarn,omitempty"`
	Warnings           []string `json:"warnings,omitempty"`
}

// RunRatioDerived holds deterministic ratio-dilution outputs resolved for one Run operation.
type RunRatioDerived struct {
	RatioDenom        float64 `json:"ratioDenom"`
	VolumePerTargetUL float64 `json:"volumePerTargetUL"`
	TargetWells       int     `json:"targetWells"`
	OveragePct        float64 `json:"overagePct"`
	StockVolumeUL     float64 `json:"stockVolumeUL"`
	DiluentVolumeUL   float64 `json:"diluentVolumeUL"`
	TotalVolumeUL     float64 `json:"totalVolumeUL"`
	StockLabel        string  `json:"stockLabel,omitempty"`
	DiluentLabel      string  `json:"diluentLabel,omitempty"`
	MicroPipetteWarn  bool    `json:"microPipetteWarn,omitempty"`
	Valid             bool    `json:"valid"`
	ErrorMsg          string  `json:"errorMsg,omitempty"`
}

// RunDeviationRecord captures well-level outliers and execution deviations inside a Run.
type RunDeviationRecord struct {
	ID          string    `json:"id"`
	OperationID string    `json:"operationID,omitempty"`
	ContainerID string    `json:"containerID,omitempty"`
	WellID      string    `json:"wellID,omitempty"`
	Kind        string    `json:"kind"` // "deviation" | "observation" | "outlier_well" | "outlier_well_cleared"
	Content     string    `json:"content"`
	RecordedAt  time.Time `json:"recordedAt"`
}

// RunOperationRecord represents one operation node instantiated from the frozen Design.
type RunOperationRecord struct {
	OperationID       string                            `json:"operationID"`
	ModuleID          string                            `json:"moduleID"`
	Title             string                            `json:"title"`
	Kind              string                            `json:"kind"` // "seeding" | "ratio_dilution" | "step"
	ContainerID       string                            `json:"containerID,omitempty"`
	ContainerTitle    string                            `json:"containerTitle,omitempty"`
	Scope             coreasterdoc.OperationTargetScope `json:"scope,omitempty"`
	GroupIDs          []string                          `json:"groupIDs,omitempty"`
	ExplicitWells     []string                          `json:"explicitWells,omitempty"`
	ManualTargetCount int                               `json:"manualTargetCount,omitempty"`
	SourceMode        string                            `json:"sourceMode,omitempty"` // "bound" | "manual"
	ResolvedWells     []string                          `json:"resolvedWells,omitempty"`
	PlannedVolumeUL   float64                           `json:"plannedVolumeUL,omitempty"`
	ActualVolumeUL    *float64                          `json:"actualVolumeUL,omitempty"`
	ActualNote        string                            `json:"actualNote,omitempty"`
	Status            RunOperationStatus                `json:"status"`
	BlockReason       string                            `json:"blockReason,omitempty"`
	CellCount         *RunCellCountRecord               `json:"cellCount,omitempty"`
	SeedingDerived    *RunSeedingDerived                `json:"seedingDerived,omitempty"`
	RatioDerived      *RunRatioDerived                  `json:"ratioDerived,omitempty"`
	CompletedAt       *time.Time                        `json:"completedAt,omitempty"`
}

// ScientificRun is an isolated, persisted execution instance frozen from one Design snapshot.
// Run measurements, derived calculations, outlier wells, and actual notes belong strictly
// to this Run and never mutate the source Design document or sibling Runs.
type ScientificRun struct {
	RunID                string               `json:"runID"`
	RunNumber            int                  `json:"runNumber"`
	DesignRelPath        string               `json:"designRelPath"`
	DesignTitle          string               `json:"designTitle"`
	DesignSnapshotSHA    string               `json:"designSnapshotSHA"`
	FrozenDesignSource   string               `json:"frozenDesignSource"`
	Status               RunLifecycleStatus   `json:"status"`
	StartedAt            time.Time            `json:"startedAt"`
	PausedAt             *time.Time           `json:"pausedAt,omitempty"`
	ResumedAt            *time.Time           `json:"resumedAt,omitempty"`
	CompletedAt          *time.Time           `json:"completedAt,omitempty"`
	UpdatedAt            time.Time            `json:"updatedAt"`
	ActiveOperationID    string               `json:"activeOperationID,omitempty"`
	Operations           []RunOperationRecord `json:"operations,omitempty"`
	ExcludedWellsByPlate map[string][]string  `json:"excludedWellsByPlate,omitempty"`
	Deviations           []RunDeviationRecord `json:"deviations,omitempty"`
}

// RunReviewOpComparison compares frozen planned metrics vs Run-recorded actuals for one operation.
type RunReviewOpComparison struct {
	OperationID     string             `json:"operationID"`
	Title           string             `json:"title"`
	Kind            string             `json:"kind"`
	ContainerID     string             `json:"containerID,omitempty"`
	ContainerTitle  string             `json:"containerTitle,omitempty"`
	TargetWellCount int                `json:"targetWellCount"`
	Status          RunOperationStatus `json:"status"`
	BlockReason     string             `json:"blockReason,omitempty"`
	PlannedSummary  string             `json:"plannedSummary"`
	ActualSummary   string             `json:"actualSummary"`
	PlannedVolumeUL float64            `json:"plannedVolumeUL,omitempty"`
	ActualVolumeUL  *float64           `json:"actualVolumeUL,omitempty"`
	DeltaVolumeUL   *float64           `json:"deltaVolumeUL,omitempty"`
	DeltaVolumePct  *float64           `json:"deltaVolumePct,omitempty"`
	Note            string             `json:"note,omitempty"`
	CompletedAt     *time.Time         `json:"completedAt,omitempty"`
}

// RunReviewSummary provides isolated Plan-vs-Actual comparison for one ScientificRun.
type RunReviewSummary struct {
	RunID                string                  `json:"runID"`
	RunNumber            int                     `json:"runNumber"`
	Status               RunLifecycleStatus      `json:"status"`
	DesignSnapshotSHA    string                  `json:"designSnapshotSHA"`
	DesignDiverged       bool                    `json:"designDiverged"`
	CompletedCount       int                     `json:"completedCount"`
	BlockedCount         int                     `json:"blockedCount"`
	PendingCount         int                     `json:"pendingCount"`
	Operations           []RunReviewOpComparison `json:"operations,omitempty"`
	ExcludedWellsByPlate map[string][]string     `json:"excludedWellsByPlate,omitempty"`
	Deviations           []RunDeviationRecord    `json:"deviations,omitempty"`
}

// StartScientificRun freezes designSource into a new isolated ScientificRun, builds the
// container + operation registries, and evaluates per-operation preconditions.
// Missing pre-count measurements block only the cell-seeding operation (NOT Run creation).
func StartScientificRun(designRelPath, designSource string, runNumber int, now time.Time) (*ScientificRun, error) {
	if strings.TrimSpace(designSource) == "" {
		return nil, fmt.Errorf("实验设计正文为空，无法启动 Run")
	}
	if runNumber <= 0 {
		runNumber = 1
	}
	if now.IsZero() {
		now = time.Now()
	}
	frozenDoc, err := Parse(designSource)
	if err != nil {
		return nil, fmt.Errorf("实验设计存在语法错误，无法冻结启动 Run：%w", err)
	}
	snapSHA := SourceSHA256Hex(designSource)
	runSalt := SourceSHA256Hex(fmt.Sprintf("%s|%s|%d|%d", filepathToSlashTrim(designRelPath), snapSHA, runNumber, now.UnixNano()))
	shortSalt := runSalt
	if len(shortSalt) > 8 {
		shortSalt = shortSalt[:8]
	}
	fm, _, _ := ScanFrontmatter(designSource)
	title := strings.TrimSpace(fm.Title)
	if title == "" {
		title = "未命名实验"
	}

	platesByID := map[string]*Plate{}
	excludedByPlate := map[string][]string{}
	flat, _ := flattenModules(frozenDoc.Modules)
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil {
			platesByID[m.ID] = m.Plate
			if len(m.Plate.ExcludedWells) > 0 {
				ex := make([]string, 0, len(m.Plate.ExcludedWells))
				for _, w := range m.Plate.ExcludedWells {
					if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
						ex = append(ex, nw)
					}
				}
				sort.Strings(ex)
				excludedByPlate[m.ID] = ex
			}
		}
	}

	opCtx := BuildDocPlateOperationContext(frozenDoc)
	var ops []RunOperationRecord
	for _, m := range flat {
		if m.Kind != "calculator" {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(textValue(m.Data, "mode")))
		if mode != "seeding" && mode != "cell_seeding" && mode != "ratio_dilution" {
			continue
		}
		normKind := mode
		if normKind == "cell_seeding" {
			normKind = "seeding"
		}
		op := buildRunOpFromCalcModule(frozenDoc, opCtx, platesByID, m, normKind, now)
		ops = append(ops, op)
	}

	if len(ops) == 0 {
		stepTree := CachedParseStepTree(designSource, frozenDoc, -1)
		for _, sn := range stepTree.Flat {
			ops = append(ops, RunOperationRecord{
				OperationID: sn.ID,
				ModuleID:    sn.ID,
				Title:       strings.TrimSpace(sn.Number + " " + sn.Title),
				Kind:        "step",
				Status:      RunOpPending,
			})
		}
	}

	activeOpID := ""
	for _, op := range ops {
		if op.Status != RunOpCompleted {
			activeOpID = op.OperationID
			break
		}
	}

	return &ScientificRun{
		RunID:                fmt.Sprintf("run-%04d-%s-%s", runNumber, now.UTC().Format("20060102T150405"), shortSalt),
		RunNumber:            runNumber,
		DesignRelPath:        filepathToSlashTrim(designRelPath),
		DesignTitle:          title,
		DesignSnapshotSHA:    snapSHA,
		FrozenDesignSource:   designSource,
		Status:               RunStatusRunning,
		StartedAt:            now,
		UpdatedAt:            now,
		ActiveOperationID:    activeOpID,
		Operations:           ops,
		ExcludedWellsByPlate: excludedByPlate,
	}, nil
}

func filepathToSlashTrim(rel string) string {
	return strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
}

func buildRunOpFromCalcModule(
	doc *Document,
	opCtx coreasterdoc.PlateOperationContext,
	platesByID map[string]*Plate,
	m Module,
	normKind string,
	now time.Time,
) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	plateID := firstNonEmpty(
		textValue(m.Data, "plate_ref"),
		textValue(m.Data, "container_ref"),
		textValue(inMap, "plate_ref"),
		textValue(inMap, "container_ref"),
	)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID)
	title := strings.TrimSpace(textValue(m.Data, "title"))
	if title == "" {
		if normKind == "seeding" {
			title = "细胞计数与接种"
		} else {
			title = "工作液比例配制"
		}
	}

	defScope := coreasterdoc.ScopeAllOccupiedWells
	if normKind == "seeding" {
		defScope = coreasterdoc.ScopeCellSeededWells
	}
	scopeStr := firstNonEmpty(textValue(inMap, "target_scope"), textValue(m.Data, "target_scope"))
	scope := defScope
	if scopeStr != "" {
		scope = coreasterdoc.OperationTargetScope(scopeStr)
	}
	groupIDs := calcStringSlice(inMap["group_ids"])
	if len(groupIDs) == 0 {
		groupIDs = calcStringSlice(m.Data["group_ids"])
	}
	explicitWells := calcStringSlice(inMap["explicit_wells"])
	if len(explicitWells) == 0 {
		explicitWells = calcStringSlice(m.Data["explicit_wells"])
	}

	sourceMode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(inMap, "source_mode"), textValue(m.Data, "source_mode"))))
	manualCount := 0
	if rawM, ok := numericValue(inMap["target_well_count"]); ok && math.Trunc(rawM) == rawM && int(rawM) > 0 {
		manualCount = int(rawM)
	}
	if sourceMode == "" {
		if plateID == "" && manualCount > 0 {
			sourceMode = "manual"
		} else {
			sourceMode = "bound"
		}
	}

	containerTitle := ""
	if p := platesByID[plateID]; p != nil {
		containerTitle = firstNonEmpty(strings.TrimSpace(p.Title), fmt.Sprintf("%d 孔板", p.Format))
	}

	rec := RunOperationRecord{
		OperationID:       opID,
		ModuleID:          m.ID,
		Title:             title,
		Kind:              normKind,
		ContainerID:       plateID,
		ContainerTitle:    containerTitle,
		Scope:             scope,
		GroupIDs:          groupIDs,
		ExplicitWells:     explicitWells,
		ManualTargetCount: manualCount,
		SourceMode:        sourceMode,
		Status:            RunOpPending,
	}

	var targetCount int
	var targetErr error
	if sourceMode == "manual" {
		if manualCount <= 0 {
			targetErr = fmt.Errorf("独立手动模式需要大于 0 的整数目标孔数")
		} else {
			targetCount = manualCount
		}
	} else if plateID == "" && textValue(m.Data, "operation_id") == "" && textValue(inMap, "operation_id") == "" {
		targetErr = fmt.Errorf("未绑定目标容器：请在设计态关联孔板或切换为独立手动模式")
	} else {
		ref := coreasterdoc.OperationTargetRef{
			ContainerID:   plateID,
			OperationID:   firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
			Scope:         scope,
			GroupIDs:      groupIDs,
			ExplicitWells: explicitWells,
		}
		wells, err := coreasterdoc.ResolveOperationTargetInContext(opCtx, ref)
		if err != nil {
			targetErr = fmt.Errorf("操作目标解析失败：%w", err)
		} else if len(wells) == 0 {
			targetErr = fmt.Errorf("目标容器 %q 中无符合作用域 (%s) 的孔位", plateID, scope)
		} else {
			rec.ResolvedWells = wells
			targetCount = len(wells)
		}
	}

	if normKind == "seeding" {
		seedingIn, sErr := buildWave1CellSeedingInputs(doc, m.Data, nil)
		// Allow missing/empty square_counts pre-count without failing numeric params
		targetCells, tcErr := optionalStrictFloat(inMap, "target_cells_per_well", 5000, true, 0, "每孔目标细胞数必须大于 0")
		volPerWell, vwErr := optionalStrictFloat(inMap, "volume_per_well_ul", 100, true, 0, "单孔接种体积必须大于 0")
		overagePct, ovErr := optionalStrictFloat(inMap, "overage_pct", 10, false, 0, "配制余量百分比不能为负")
		if targetErr != nil {
			rec.Status = RunOpBlocked
			rec.BlockReason = targetErr.Error()
			return rec
		}
		if tcErr != nil {
			rec.Status = RunOpBlocked
			rec.BlockReason = tcErr.Error()
			return rec
		}
		if vwErr != nil {
			rec.Status = RunOpBlocked
			rec.BlockReason = vwErr.Error()
			return rec
		}
		if ovErr != nil {
			rec.Status = RunOpBlocked
			rec.BlockReason = ovErr.Error()
			return rec
		}
		if sErr != nil && len(seedingIn.Count.SquareCounts) == 0 {
			rec.Status = RunOpBlocked
			rec.BlockReason = sErr.Error()
			return rec
		}

		seedInput := corescimath.CellSeedingInput{
			TargetCellsPerWell: targetCells,
			VolumePerWellUL:    volPerWell,
			TargetWellCount:    targetCount,
			OveragePct:         overagePct,
		}
		if len(seedingIn.Count.SquareCounts) > 0 {
			cRes := corescimath.CountCells(seedingIn.Count)
			rec.CellCount = &RunCellCountRecord{
				SquareCounts:     append([]int(nil), seedingIn.Count.SquareCounts...),
				DeadCounts:       append([]int(nil), seedingIn.Count.DeadCounts...),
				DilutionFactor:   seedingIn.Count.DilutionFactor,
				ChamberVolumeML:  seedingIn.Count.ChamberVolumeML,
				ViableCellsPerML: cRes.ViableCellsPerML,
				TotalCellsPerML:  cRes.TotalCellsPerML,
				ViabilityPct:     cRes.ViabilityPct,
				LowViabilityWarn: cRes.LowViabilityWarn,
				RecordedAt:       now,
			}
			if cRes.HasCount && cRes.ViableCellsPerML > 0 {
				v := cRes.ViableCellsPerML
				seedInput.ActualStockCellsPerML = &v
			}
		}
		seedRes := corescimath.ComputeCellSeeding(seedInput)
		rec.PlannedVolumeUL = seedRes.TotalSuspensionUL
		rec.SeedingDerived = &RunSeedingDerived{
			TargetWells:        targetCount,
			TargetCellsPerWell: targetCells,
			VolumePerWellUL:    volPerWell,
			OveragePct:         overagePct,
			TotalCellsNeeded:   seedRes.TotalCellsNeeded,
			TotalSuspensionUL:  seedRes.TotalSuspensionUL,
			StockSuspensionUL:  seedRes.StockSuspensionUL,
			MediaVolumeUL:      seedRes.MediaVolumeUL,
			MicroPipetteWarn:   seedRes.MicroPipetteWarn,
			Warnings:           append([]string(nil), seedRes.Warnings...),
		}
		if seedRes.Readiness == corescimath.OpReadinessReady {
			rec.Status = RunOpPending
		} else if seedRes.Readiness == corescimath.OpReadinessDraftWaitingCount || len(seedingIn.Count.SquareCounts) == 0 {
			rec.Status = RunOpBlocked
			rec.BlockReason = "待录入实测细胞计数后可执行"
		} else {
			rec.Status = RunOpBlocked
			rec.BlockReason = firstNonEmpty(seedRes.ErrorMsg, "细胞接种前置条件未满足")
		}
		return rec
	}

	// ratio_dilution
	if targetErr != nil {
		rec.Status = RunOpBlocked
		rec.BlockReason = targetErr.Error()
		return rec
	}
	ratioDenom, err := optionalStrictFloat(inMap, "ratio_denom", 10, true, 1, "稀释比例分母必须大于 1")
	if err != nil {
		rec.Status = RunOpBlocked
		rec.BlockReason = err.Error()
		return rec
	}
	volPerTarget, err := optionalStrictFloat(inMap, "volume_per_target_ul", 100, true, 0, "单孔配液用量必须大于 0")
	if err != nil {
		rec.Status = RunOpBlocked
		rec.BlockReason = err.Error()
		return rec
	}
	overagePct, err := optionalStrictFloat(inMap, "overage_pct", 10, false, 0, "配制余量百分比不能为负")
	if err != nil {
		rec.Status = RunOpBlocked
		rec.BlockReason = err.Error()
		return rec
	}
	stockLbl := firstNonEmpty(textValue(inMap, "stock_label"), "工作母液")
	dilLbl := firstNonEmpty(textValue(inMap, "diluent_label"), "稀释液")
	rRes := corescimath.ComputeRatioDilution(corescimath.RatioDilutionInput{
		RatioDenom:        ratioDenom,
		VolumePerTargetUL: volPerTarget,
		TargetCount:       targetCount,
		OveragePct:        overagePct,
		Mode:              "simple_dilution",
	})
	rec.RatioDerived = &RunRatioDerived{
		RatioDenom:        ratioDenom,
		VolumePerTargetUL: volPerTarget,
		TargetWells:       targetCount,
		OveragePct:        overagePct,
		StockVolumeUL:     rRes.StockVolumeUL,
		DiluentVolumeUL:   rRes.DiluentVolumeUL,
		TotalVolumeUL:     rRes.TotalVolumeUL,
		StockLabel:        stockLbl,
		DiluentLabel:      dilLbl,
		MicroPipetteWarn:  rRes.MicroPipetteWarn,
		Valid:             rRes.Valid,
		ErrorMsg:          rRes.ErrorMsg,
	}
	if !rRes.Valid {
		rec.Status = RunOpBlocked
		rec.BlockReason = firstNonEmpty(rRes.ErrorMsg, "配液计算前置条件未满足")
		return rec
	}
	rec.PlannedVolumeUL = rRes.TotalVolumeUL
	rec.Status = RunOpPending
	return rec
}

// BuildRunPlateOperationContext builds the authoritative container + operation context
// from the frozen Design document and the Run's isolated operations & outlier exclusions.
func BuildRunPlateOperationContext(frozenDoc *Document, run *ScientificRun) coreasterdoc.PlateOperationContext {
	ctx := BuildDocPlateOperationContext(frozenDoc)
	if run == nil {
		return ctx
	}
	if ctx.Operations == nil {
		ctx.Operations = map[string]coreasterdoc.PlateOperationDef{}
	}
	for _, op := range run.Operations {
		if op.OperationID == "" || op.SourceMode == "manual" {
			continue
		}
		excluded := append([]string(nil), run.ExcludedWellsByPlate[op.ContainerID]...)
		if existing, ok := ctx.Operations[op.OperationID]; ok {
			merged := map[string]bool{}
			for _, w := range existing.ExcludedWells {
				merged[strings.ToUpper(strings.TrimSpace(w))] = true
			}
			for _, w := range excluded {
				merged[strings.ToUpper(strings.TrimSpace(w))] = true
			}
			var all []string
			for w := range merged {
				if w != "" {
					all = append(all, w)
				}
			}
			sort.Strings(all)
			existing.ExcludedWells = all
			ctx.Operations[op.OperationID] = existing
		} else {
			ctx.Operations[op.OperationID] = coreasterdoc.PlateOperationDef{
				OperationID:   op.OperationID,
				ContainerID:   op.ContainerID,
				DefaultScope:  op.Scope,
				GroupIDs:      append([]string(nil), op.GroupIDs...),
				ExcludedWells: excluded,
			}
		}
	}
	return ctx
}

// RecordRunCellCount validates live bench counts, computes seeding volumes against the frozen
// operation's target wells, and writes the result strictly into run (never modifying Design).
func RecordRunCellCount(run *ScientificRun, opID string, squares, dead []int, dilution float64, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可录入实测计数", run.Status)
	}
	if len(squares) == 0 {
		return fmt.Errorf("请至少录入 1 个各大格活细胞计数")
	}
	for _, sq := range squares {
		if sq < 0 {
			return fmt.Errorf("活细胞计数必须为非负整数")
		}
	}
	for _, d := range dead {
		if d < 0 {
			return fmt.Errorf("死细胞计数必须为非负整数")
		}
	}
	if math.IsNaN(dilution) || math.IsInf(dilution, 0) || dilution <= 0 {
		return fmt.Errorf("稀释倍数必须大于 0")
	}
	if now.IsZero() {
		now = time.Now()
	}

	idx := -1
	for i := range run.Operations {
		if run.Operations[i].OperationID == opID || run.Operations[i].ModuleID == opID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到操作 %q", opID)
	}
	op := &run.Operations[idx]
	if op.Kind != "seeding" {
		return fmt.Errorf("操作 %q (%s) 不是细胞计数接种操作", op.Title, op.Kind)
	}

	targetCount := op.ManualTargetCount
	if op.SourceMode != "manual" {
		if len(op.ResolvedWells) == 0 && op.BlockReason != "" && op.SeedingDerived == nil {
			return fmt.Errorf("%s", op.BlockReason)
		}
		targetCount = len(op.ResolvedWells)
	}
	if targetCount <= 0 {
		return fmt.Errorf("目标孔数为 0，无法计算接种体积")
	}

	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return fmt.Errorf("冻结设计解析失败：%w", err)
	}
	var targetCells, volPerWell, overage float64 = 5000, 100, 10
	if op.SeedingDerived != nil {
		if op.SeedingDerived.TargetCellsPerWell > 0 {
			targetCells = op.SeedingDerived.TargetCellsPerWell
		}
		if op.SeedingDerived.VolumePerWellUL > 0 {
			volPerWell = op.SeedingDerived.VolumePerWellUL
		}
		overage = op.SeedingDerived.OveragePct
	} else {
		flat, _ := flattenModules(frozenDoc.Modules)
		for _, m := range flat {
			if m.ID == op.ModuleID {
				inMap := calcInputsMap(m.Data)
				if v, ok := numericValue(inMap["target_cells_per_well"]); ok && v > 0 {
					targetCells = v
				}
				if v, ok := numericValue(inMap["volume_per_well_ul"]); ok && v > 0 {
					volPerWell = v
				}
				if v, ok := numericValue(inMap["overage_pct"]); ok && v >= 0 {
					overage = v
				}
				break
			}
		}
	}

	countIn := corescimath.CellCountInput{
		SquareCounts:   append([]int(nil), squares...),
		DeadCounts:     append([]int(nil), dead...),
		DilutionFactor: dilution,
	}
	cRes := corescimath.CountCells(countIn)
	var actualStock *float64
	if cRes.HasCount && cRes.ViableCellsPerML > 0 {
		v := cRes.ViableCellsPerML
		actualStock = &v
	}
	seedRes := corescimath.ComputeCellSeeding(corescimath.CellSeedingInput{
		TargetCellsPerWell:    targetCells,
		VolumePerWellUL:       volPerWell,
		TargetWellCount:       targetCount,
		OveragePct:            overage,
		ActualStockCellsPerML: actualStock,
	})

	op.CellCount = &RunCellCountRecord{
		SquareCounts:     append([]int(nil), squares...),
		DeadCounts:       append([]int(nil), dead...),
		DilutionFactor:   dilution,
		ViableCellsPerML: cRes.ViableCellsPerML,
		TotalCellsPerML:  cRes.TotalCellsPerML,
		ViabilityPct:     cRes.ViabilityPct,
		LowViabilityWarn: cRes.LowViabilityWarn,
		RecordedAt:       now,
	}
	op.PlannedVolumeUL = seedRes.TotalSuspensionUL
	op.SeedingDerived = &RunSeedingDerived{
		TargetWells:        targetCount,
		TargetCellsPerWell: targetCells,
		VolumePerWellUL:    volPerWell,
		OveragePct:         overage,
		TotalCellsNeeded:   seedRes.TotalCellsNeeded,
		TotalSuspensionUL:  seedRes.TotalSuspensionUL,
		StockSuspensionUL:  seedRes.StockSuspensionUL,
		MediaVolumeUL:      seedRes.MediaVolumeUL,
		MicroPipetteWarn:   seedRes.MicroPipetteWarn,
		Warnings:           append([]string(nil), seedRes.Warnings...),
	}
	if seedRes.Readiness == corescimath.OpReadinessReady {
		if op.Status != RunOpCompleted {
			op.Status = RunOpPending
		}
		op.BlockReason = ""
	} else {
		op.Status = RunOpBlocked
		op.BlockReason = firstNonEmpty(seedRes.ErrorMsg, "实测计数不满足可执行条件")
	}
	run.UpdatedAt = now
	return nil
}

// CompleteRunOperation records actual execution volume & note and completes an unblocked operation.
func CompleteRunOperation(run *ScientificRun, opID string, actualVolUL *float64, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可完成操作", run.Status)
	}
	if actualVolUL != nil && (math.IsNaN(*actualVolUL) || math.IsInf(*actualVolUL, 0) || *actualVolUL < 0) {
		return fmt.Errorf("实测用量必须为非负数值")
	}
	if now.IsZero() {
		now = time.Now()
	}
	idx := -1
	for i := range run.Operations {
		if run.Operations[i].OperationID == opID || run.Operations[i].ModuleID == opID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到操作 %q", opID)
	}
	op := &run.Operations[idx]
	if op.Status == RunOpBlocked {
		return fmt.Errorf("当前操作前置条件未满足：%s", firstNonEmpty(op.BlockReason, "请先完成前置输入"))
	}
	if actualVolUL != nil {
		v := *actualVolUL
		op.ActualVolumeUL = &v
	}
	op.ActualNote = strings.TrimSpace(note)
	op.Status = RunOpCompleted
	op.BlockReason = ""
	ts := now
	op.CompletedAt = &ts
	run.UpdatedAt = now

	nextActive := ""
	for _, cand := range run.Operations {
		if cand.Status != RunOpCompleted && cand.Status != RunOpSkipped {
			nextActive = cand.OperationID
			break
		}
	}
	if nextActive != "" {
		run.ActiveOperationID = nextActive
	}
	return nil
}

// ToggleRunOutlierWell marks or unmarks wellID as an outlier strictly within this Run's ledger.
func ToggleRunOutlierWell(run *ScientificRun, containerID, wellID, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可标记异常孔", run.Status)
	}
	containerID = strings.TrimSpace(containerID)
	wellID = strings.ToUpper(strings.TrimSpace(wellID))
	if containerID == "" || !isCanonicalWellCoord(wellID) {
		return fmt.Errorf("请提供有效的容器与孔位坐标（例如 B4）")
	}
	if now.IsZero() {
		now = time.Now()
	}
	// Verify container & well exist on frozen plate
	if frozenDoc, err := Parse(run.FrozenDesignSource); err == nil {
		if p, found := frozenDoc.PlateByID(containerID); !found || p == nil {
			return fmt.Errorf("冻结设计中不存在容器 %q", containerID)
		} else {
			geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
			if ok {
				row := int(wellID[0] - 'A')
				col, _ := strconv.Atoi(wellID[1:])
				if row < 0 || row >= geom.Rows || col < 1 || col > geom.Columns {
					return fmt.Errorf("孔位 %s 超出容器 %q 范围 (%dx%d)", wellID, containerID, geom.Rows, geom.Columns)
				}
			}
		}
	}

	if run.ExcludedWellsByPlate == nil {
		run.ExcludedWellsByPlate = map[string][]string{}
	}
	cur := run.ExcludedWellsByPlate[containerID]
	removed := false
	next := make([]string, 0, len(cur)+1)
	for _, w := range cur {
		if strings.EqualFold(w, wellID) {
			removed = true
			continue
		}
		next = append(next, strings.ToUpper(strings.TrimSpace(w)))
	}
	kind := "outlier_well_cleared"
	msg := fmt.Sprintf("取消容器 %s 异常孔 %s", containerID, wellID)
	if !removed {
		next = append(next, wellID)
		kind = "outlier_well"
		msg = fmt.Sprintf("标记异常孔 %s（%s）", wellID, firstNonEmpty(strings.TrimSpace(reason), "执行异常"))
	}
	sort.Strings(next)
	if len(next) == 0 {
		delete(run.ExcludedWellsByPlate, containerID)
	} else {
		run.ExcludedWellsByPlate[containerID] = next
	}
	run.Deviations = append(run.Deviations, RunDeviationRecord{
		ID:          fmt.Sprintf("dev-%d", len(run.Deviations)+1),
		OperationID: run.ActiveOperationID,
		ContainerID: containerID,
		WellID:      wellID,
		Kind:        kind,
		Content:     msg,
		RecordedAt:  now,
	})
	run.UpdatedAt = now
	return nil
}

// AppendRunDeviation appends a dated execution deviation or observation strictly to run.
func AppendRunDeviation(run *ScientificRun, opID, kind, content string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录偏离", run.Status)
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return fmt.Errorf("偏离或观察内容不能为空")
	}
	if strings.TrimSpace(kind) == "" {
		kind = "deviation"
	}
	if now.IsZero() {
		now = time.Now()
	}
	run.Deviations = append(run.Deviations, RunDeviationRecord{
		ID:          fmt.Sprintf("dev-%d", len(run.Deviations)+1),
		OperationID: firstNonEmpty(strings.TrimSpace(opID), run.ActiveOperationID),
		Kind:        kind,
		Content:     content,
		RecordedAt:  now,
	})
	run.UpdatedAt = now
	return nil
}

// PauseRun transitions a running ScientificRun into RunStatusPaused while keeping all recorded data.
func PauseRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("仅进行中状态的 Run 可暂停")
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusPaused
	run.PausedAt = &ts
	run.UpdatedAt = now
	return nil
}

// ResumeRun resumes a paused ScientificRun back to RunStatusRunning.
func ResumeRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusPaused {
		return fmt.Errorf("仅已暂停状态的 Run 可恢复")
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	run.UpdatedAt = now
	return nil
}

// CompleteRun marks run as completed if at least one operation ran or all unblocked ops completed.
func CompleteRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status == RunStatusCompleted {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusCompleted
	run.CompletedAt = &ts
	run.UpdatedAt = now
	return nil
}

// ReopenRun reopens a completed Run for further recording without changing DesignSnapshotSHA.
func ReopenRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusCompleted {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	run.CompletedAt = nil
	run.UpdatedAt = now
	return nil
}

// BuildRunReviewSummary builds the Planned vs Actual + Deviation summary for one isolated ScientificRun.
func BuildRunReviewSummary(run *ScientificRun, currentDesignSource string) RunReviewSummary {
	if run == nil {
		return RunReviewSummary{}
	}
	summary := RunReviewSummary{
		RunID:                run.RunID,
		RunNumber:            run.RunNumber,
		Status:               run.Status,
		DesignSnapshotSHA:    run.DesignSnapshotSHA,
		DesignDiverged:       strings.TrimSpace(currentDesignSource) != "" && SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA,
		ExcludedWellsByPlate: run.ExcludedWellsByPlate,
		Deviations:           append([]RunDeviationRecord(nil), run.Deviations...),
	}
	for _, op := range run.Operations {
		switch op.Status {
		case RunOpCompleted:
			summary.CompletedCount++
		case RunOpBlocked:
			summary.BlockedCount++
		default:
			summary.PendingCount++
		}
		wellN := len(op.ResolvedWells)
		if op.SourceMode == "manual" {
			wellN = op.ManualTargetCount
		}
		plannedSum := "—"
		actualSum := "未记录实测"
		switch op.Kind {
		case "seeding":
			if op.SeedingDerived != nil {
				plannedSum = fmt.Sprintf("总需求 %s 细胞 · 计划混悬液 %s",
					formatCompactFloat(op.SeedingDerived.TotalCellsNeeded),
					formatVolSmart(op.SeedingDerived.TotalSuspensionUL),
				)
				if op.SeedingDerived.StockSuspensionUL != nil && op.SeedingDerived.MediaVolumeUL != nil {
					plannedSum = fmt.Sprintf("悬液 %s + 培养基 %s = %s",
						formatVolSmart(*op.SeedingDerived.StockSuspensionUL),
						formatVolSmart(*op.SeedingDerived.MediaVolumeUL),
						formatVolSmart(op.SeedingDerived.TotalSuspensionUL),
					)
				}
			}
			if op.CellCount != nil {
				actualSum = fmt.Sprintf("实测 %.2f×10⁶ cells/mL", op.CellCount.ViableCellsPerML/1e6)
				if op.ActualVolumeUL != nil {
					actualSum += fmt.Sprintf(" · 实际配液 %s", formatVolSmart(*op.ActualVolumeUL))
				}
			} else if op.ActualVolumeUL != nil {
				actualSum = fmt.Sprintf("实际配液 %s", formatVolSmart(*op.ActualVolumeUL))
			}
		case "ratio_dilution":
			if op.RatioDerived != nil && op.RatioDerived.Valid {
				plannedSum = fmt.Sprintf("1:%s · %s + %s = %s",
					strconv.FormatFloat(op.RatioDerived.RatioDenom, 'f', -1, 64),
					formatVolSmart(op.RatioDerived.StockVolumeUL),
					formatVolSmart(op.RatioDerived.DiluentVolumeUL),
					formatVolSmart(op.RatioDerived.TotalVolumeUL),
				)
			}
			if op.ActualVolumeUL != nil {
				actualSum = fmt.Sprintf("实际配液 %s", formatVolSmart(*op.ActualVolumeUL))
			} else if op.Status == RunOpCompleted {
				actualSum = "已按计划配制完成"
			}
		}

		comp := RunReviewOpComparison{
			OperationID:     op.OperationID,
			Title:           op.Title,
			Kind:            op.Kind,
			ContainerID:     op.ContainerID,
			ContainerTitle:  op.ContainerTitle,
			TargetWellCount: wellN,
			Status:          op.Status,
			BlockReason:     op.BlockReason,
			PlannedSummary:  plannedSum,
			ActualSummary:   actualSum,
			PlannedVolumeUL: op.PlannedVolumeUL,
			ActualVolumeUL:  op.ActualVolumeUL,
			Note:            op.ActualNote,
			CompletedAt:     op.CompletedAt,
		}
		if op.ActualVolumeUL != nil && op.PlannedVolumeUL > 0 {
			delta := *op.ActualVolumeUL - op.PlannedVolumeUL
			pct := (delta / op.PlannedVolumeUL) * 100.0
			comp.DeltaVolumeUL = &delta
			comp.DeltaVolumePct = &pct
		}
		summary.Operations = append(summary.Operations, comp)
	}
	return summary
}

func formatVolSmart(ul float64) string {
	if math.Abs(ul) >= 1000 {
		return fmt.Sprintf("%.3f mL", ul/1000.0)
	}
	return fmt.Sprintf("%.1f µL", ul)
}

func formatCompactFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

func isCanonicalWellCoord(w string) bool {
	if len(w) < 2 || w[0] < 'A' || w[0] > 'P' {
		return false
	}
	col, err := strconv.Atoi(w[1:])
	return err == nil && col >= 1 && w[1:] == strconv.Itoa(col)
}

// PlateFormatDimensions returns resolved physical rows and columns for p.
func PlateFormatDimensions(p *Plate) (int, int) {
	if p == nil {
		return 8, 12
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok || geom.Rows <= 0 || geom.Columns <= 0 {
		return 8, 12
	}
	return geom.Rows, geom.Columns
}
