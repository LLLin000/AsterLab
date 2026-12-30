package asterdoc

import (
	"fmt"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
)

type RunWave6Kind string

const (
	Wave6CryoBox         RunWave6Kind = "cryo_box"
	Wave6CultureDish     RunWave6Kind = "culture_dish"
	Wave6AnimalCage      RunWave6Kind = "animal_cage"
	Wave6Randomization   RunWave6Kind = "randomization_blinding"
	Wave6Centrifuge      RunWave6Kind = "centrifuge_calc"
	Wave6Molarity        RunWave6Kind = "molarity_calc"
	Wave6ReagentBudget   RunWave6Kind = "reagent_budget"
	Wave6MultilayerStack RunWave6Kind = "multilayer_stack"
	Wave6QuantCanvas     RunWave6Kind = "quantitative_canvas"
)

// RunWave6Record converges all Wave 6 operational state cleanly into RunOperationRecord.
type RunWave6Record struct {
	SubKind         RunWave6Kind                       `json:"subKind"`
	CryoBox         *coreasterdoc.CryoBoxModel         `json:"cryoBox,omitempty"`
	ConfirmedSlots  map[string]bool                    `json:"confirmedSlots,omitempty"`
	CultureDish     *coreasterdoc.CultureDishModel     `json:"cultureDish,omitempty"`
	AnimalCage      *coreasterdoc.AnimalCageModel      `json:"animalCage,omitempty"`
	Randomization   *coreasterdoc.RandomizationModel   `json:"randomization,omitempty"`
	Centrifuge      *coreasterdoc.CentrifugeModel      `json:"centrifuge,omitempty"`
	CentrifugeDone  bool                               `json:"centrifugeDone,omitempty"`
	Molarity        *coreasterdoc.MolarityModel        `json:"molarity,omitempty"`
	MolarityDone    bool                               `json:"molarityDone,omitempty"`
	ReagentBudget   *coreasterdoc.ReagentBudgetModel   `json:"reagentBudget,omitempty"`
	MultilayerStack *coreasterdoc.MultilayerStackModel `json:"multilayerStack,omitempty"`
	QuantCanvas     *coreasterdoc.QuantCanvasModel     `json:"quantCanvas,omitempty"`
	LastActionNote  string                             `json:"lastActionNote,omitempty"`
	LastUpdatedAt   *time.Time                         `json:"lastUpdatedAt,omitempty"`
}

func validateWave6RunPreflight(doc *Document) error {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	for _, m := range flat {
		switch m.Kind {
		case "plate":
			if m.Plate == nil {
				continue
			}
			cp := localPlateToCorePlate(m.Plate)
			if coreasterdoc.IsAnimalCagePlate(cp) {
				if cage, ok := coreasterdoc.ParseAnimalCageFromPlate(cp); ok {
					_, issues := coreasterdoc.EvaluateAnimalCage(cage)
					if len(issues) > 0 {
						return fmt.Errorf("动物笼位 %q 校验未通过：%s", cage.Title, strings.Join(issues, "；"))
					}
				}
			}
		case "data_table":
			if coreasterdoc.IsReagentBudgetModule(m.Data) {
				if bud, ok := coreasterdoc.ParseReagentBudget(m.Data); ok {
					ev := coreasterdoc.EvaluateReagentBudget(bud)
					if len(ev.Blocks) > 0 {
						return fmt.Errorf("试剂预算 %q 存在关键库存不足：%s", bud.Title, strings.Join(ev.Blocks, "；"))
					}
				}
			}
			if coreasterdoc.IsMultilayerStackModule(m.Data) {
				if st, ok := coreasterdoc.ParseMultilayerStack(m.Data); ok {
					ev := coreasterdoc.EvaluateMultilayerStack(st)
					if ev.ExceedsConstraint {
						return fmt.Errorf("多层结构 %q 超出总厚约束：%s", st.Title, ev.WarningMessage)
					}
				}
			}
		case "calculator":
			if coreasterdoc.IsCentrifugeCalculator(m.Data) {
				if cent, ok := coreasterdoc.ParseCentrifugeFromCalculator(m.Data); ok {
					inMap := calcInputsMap(m.Data)
					maxRCF := numOrDefault(inMap["max_rotor_rcf"], 0)
					res := scimath.ComputeCentrifuge(scimath.CentrifugeInput{
						Mode:        cent.Mode,
						RadiusMM:    cent.RadiusMM,
						RPM:         cent.RPM,
						RCF:         cent.RCF,
						MaxRotorRPM: cent.MaxRotorRPM,
						MaxRotorRCF: maxRCF,
						DurationMin: cent.DurationMin,
						TempC:       cent.TempC,
					})
					if !res.Valid {
						return fmt.Errorf("离心换算 %q 参数错误：%s", cent.Title, res.Error)
					}
					var exceeds []string
					if cent.MaxRotorRPM > 0 && res.RPM > cent.MaxRotorRPM {
						exceeds = append(exceeds, fmt.Sprintf("目标转速 %.0f RPM 超出转子上限 %.0f RPM", res.RPM, cent.MaxRotorRPM))
					}
					if maxRCF > 0 && res.RCF > maxRCF {
						exceeds = append(exceeds, fmt.Sprintf("目标离心力 %.0f ×g 超出转子上限 %.0f ×g", res.RCF, maxRCF))
					}
					if len(exceeds) > 0 {
						return fmt.Errorf("离心换算 %q 超出转子安全上限：%s；请更换更高规格转子或降低目标离心力", cent.Title, strings.Join(exceeds, "；"))
					}
					if res.SafetyWarn != "" {
						return fmt.Errorf("离心换算 %q 超出转子安全上限：%s", cent.Title, res.SafetyWarn)
					}
				}
			} else if coreasterdoc.IsMolarityCalculator(m.Data) {
				if mol, ok := coreasterdoc.ParseMolarityFromCalculator(m.Data); ok {
					res := scimath.ComputeMolarity(scimath.MolarityInput{
						Mode:          mol.Mode,
						MWGPerMol:     mol.MWGPerMol,
						MolarityMM:    mol.MolarityMM,
						VolumeML:      mol.VolumeML,
						MassMG:        mol.MassMG,
						PercentWV:     mol.PercentWV,
						ConcMGPerML:   mol.ConcMGPerML,
						PurityPct:     mol.PurityPct,
						SaltFactor:    mol.SaltFactor,
						DensityGPerML: mol.DensityGPerML,
					})
					if !res.Valid {
						return fmt.Errorf("摩尔配液 %q 参数错误：%s", mol.Title, res.Error)
					}
				}
			}
		case "attachment":
			if coreasterdoc.IsQuantCanvasAttachment(m.Data) {
				if qc, ok := coreasterdoc.ParseQuantCanvasFromAttachment(m.Data); ok {
					ev := coreasterdoc.EvaluateQuantCanvas(qc)
					if ev.BlockingIssue != "" {
						return fmt.Errorf("物理画布 %q 校验阻断：%s", qc.Title, ev.BlockingIssue)
					}
				}
			}
		}
	}
	return nil
}

func buildWave6PlateOp(m Module) (RunOperationRecord, bool) {
	if m.Plate == nil {
		return RunOperationRecord{}, false
	}
	cp := localPlateToCorePlate(m.Plate)
	if cryo, ok := coreasterdoc.ParseCryoBoxFromPlate(cp); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(cryo.Title, "冻存盒与样本架"),
			Kind: "plate", ContainerID: m.ID, ContainerTitle: cryo.Title, Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6CryoBox, CryoBox: &cryo, ConfirmedSlots: map[string]bool{}},
		}, true
	}
	if dish, ok := coreasterdoc.ParseCultureDishFromPlate(cp); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(dish.Title, "培养皿与 Transwell 小室"),
			Kind: "plate", ContainerID: m.ID, ContainerTitle: dish.Title, Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6CultureDish, CultureDish: &dish, ConfirmedSlots: map[string]bool{}},
		}, true
	}
	if cage, ok := coreasterdoc.ParseAnimalCageFromPlate(cp); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(cage.Title, "动物笼位分配"),
			Kind: "plate", ContainerID: m.ID, ContainerTitle: cage.Title, Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6AnimalCage, AnimalCage: &cage, ConfirmedSlots: map[string]bool{}},
		}, true
	}
	return RunOperationRecord{}, false
}

func buildWave6DataTableOp(m Module) (RunOperationRecord, bool) {
	if rnd, ok := coreasterdoc.ParseRandomization(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(rnd.Title, "分层区组随机与盲码"),
			Kind: "data_table", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6Randomization, Randomization: &rnd},
		}, true
	}
	if bud, ok := coreasterdoc.ParseReagentBudget(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(bud.Title, "试剂与耗材预算校验"),
			Kind: "data_table", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6ReagentBudget, ReagentBudget: &bud},
		}, true
	}
	if st, ok := coreasterdoc.ParseMultilayerStack(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(st.Title, "多层结构截面"),
			Kind: "data_table", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6MultilayerStack, MultilayerStack: &st},
		}, true
	}
	return RunOperationRecord{}, false
}

func buildWave6CalculatorOp(m Module) (RunOperationRecord, bool) {
	if cent, ok := coreasterdoc.ParseCentrifugeFromCalculator(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(cent.Title, "离心转速与 RCF 换算"),
			Kind: "calculator", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6Centrifuge, Centrifuge: &cent},
		}, true
	}
	if mol, ok := coreasterdoc.ParseMolarityFromCalculator(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(mol.Title, "摩尔与质量体积配液"),
			Kind: "calculator", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6Molarity, Molarity: &mol},
		}, true
	}
	return RunOperationRecord{}, false
}

func buildWave6AttachmentOp(m Module) (RunOperationRecord, bool) {
	if qc, ok := coreasterdoc.ParseQuantCanvasFromAttachment(m.Data); ok {
		return RunOperationRecord{
			OperationID: m.ID, ModuleID: m.ID, Title: firstNonEmpty(qc.Title, "定量二维物理标尺画布"),
			Kind: "attachment", Status: RunOpPending,
			Wave6: &RunWave6Record{SubKind: Wave6QuantCanvas, QuantCanvas: &qc},
		}, true
	}
	return RunOperationRecord{}, false
}

// ValidateWave6OpCompletion enforces internal completion gates across all 9 executable Wave 6 sub-kinds.
func ValidateWave6OpCompletion(op *RunOperationRecord) error {
	if op == nil || op.Wave6 == nil {
		return nil
	}
	w6 := op.Wave6
	switch w6.SubKind {
	case Wave6CryoBox:
		if w6.CryoBox != nil {
			for _, sl := range w6.CryoBox.Slots {
				if sl.Occupied && (w6.ConfirmedSlots == nil || !w6.ConfirmedSlots[sl.Slot]) {
					return fmt.Errorf("冻存管槽位 %s (%s) 尚未确认入库", sl.Slot, sl.SampleID)
				}
			}
		}
	case Wave6CultureDish:
		if w6.CultureDish != nil {
			for _, sl := range w6.CultureDish.Slots {
				if w6.ConfirmedSlots == nil || !w6.ConfirmedSlots[sl.Slot] {
					return fmt.Errorf("培养器皿 %s 尚未确认接种/TEER 实测", sl.Slot)
				}
			}
		}
	case Wave6AnimalCage:
		if w6.AnimalCage != nil {
			for _, a := range w6.AnimalCage.Animals {
				if w6.ConfirmedSlots == nil || !w6.ConfirmedSlots[a.Slot] {
					return fmt.Errorf("实验动物 %s (%s) 尚未确认采样分组", a.AnimalID, a.Slot)
				}
			}
		}
	case Wave6Randomization:
		if w6.Randomization != nil {
			for _, a := range w6.Randomization.Assignments {
				if !a.Confirmed {
					return fmt.Errorf("随机单位 %s (%s) 尚未确认执行", a.UnitID, a.BlindCode)
				}
			}
		}
	case Wave6Centrifuge:
		if !w6.CentrifugeDone {
			return fmt.Errorf("尚未确认离心参数与实际转速执行")
		}
	case Wave6Molarity:
		if !w6.MolarityDone {
			return fmt.Errorf("尚未确认称量/配液定容完成")
		}
	case Wave6ReagentBudget:
		if w6.ReagentBudget != nil {
			for _, it := range w6.ReagentBudget.Items {
				if !it.Confirmed {
					return fmt.Errorf("物料 %s 批号/库存核对尚未确认", it.Name)
				}
			}
		}
	case Wave6MultilayerStack:
		if w6.MultilayerStack != nil {
			for _, l := range w6.MultilayerStack.Layers {
				if !l.Confirmed {
					return fmt.Errorf("材料层 %s 实测厚度尚未确认", l.Name)
				}
			}
		}
	case Wave6QuantCanvas:
		if w6.QuantCanvas != nil {
			ev := coreasterdoc.EvaluateQuantCanvas(*w6.QuantCanvas)
			if ev.BlockingIssue != "" {
				return fmt.Errorf("定量画布存在阻断：%s", ev.BlockingIssue)
			}
			for _, sh := range w6.QuantCanvas.Shapes {
				if !sh.Confirmed {
					return fmt.Errorf("物理几何对象 %s 测量尚未确认", sh.Label)
				}
			}
		}
	}
	return nil
}

func ConfirmRunWave6Slot(run *ScientificRun, opID, slot string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave6 == nil {
		return fmt.Errorf("操作 %s 不含 Wave 6 数据", opID)
	}
	slot = strings.TrimSpace(slot)
	valid := false
	switch op.Wave6.SubKind {
	case Wave6CryoBox:
		if op.Wave6.CryoBox != nil {
			for _, sl := range op.Wave6.CryoBox.Slots {
				if sl.Occupied && strings.EqualFold(strings.TrimSpace(sl.Slot), slot) {
					slot = sl.Slot
					valid = true
					break
				}
			}
		}
	case Wave6CultureDish:
		if op.Wave6.CultureDish != nil {
			for _, sl := range op.Wave6.CultureDish.Slots {
				if strings.EqualFold(strings.TrimSpace(sl.Slot), slot) {
					slot = sl.Slot
					valid = true
					break
				}
			}
		}
	case Wave6AnimalCage:
		if op.Wave6.AnimalCage != nil {
			for _, an := range op.Wave6.AnimalCage.Animals {
				if strings.EqualFold(strings.TrimSpace(an.Slot), slot) {
					slot = an.Slot
					valid = true
					break
				}
			}
		}
	}
	if !valid {
		return fmt.Errorf("操作 %s 中不存在有效槽位 %q", opID, slot)
	}
	if op.Wave6.ConfirmedSlots == nil {
		op.Wave6.ConfirmedSlots = map[string]bool{}
	}
	op.Wave6.ConfirmedSlots[slot] = true
	op.Wave6.LastActionNote = "已确认槽位 " + slot
	op.Wave6.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

func CalibrateRunQuantCanvas(run *ScientificRun, opID string, pxPerMM float64, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave6 == nil || op.Wave6.SubKind != Wave6QuantCanvas || op.Wave6.QuantCanvas == nil {
		return fmt.Errorf("操作 %s 不含定量物理画布", opID)
	}
	if pxPerMM <= 0 {
		return fmt.Errorf("像素比例尺必须大于 0 (px/mm)")
	}
	op.Wave6.QuantCanvas.PixelCalibrated = true
	op.Wave6.QuantCanvas.PxPerMM = pxPerMM
	op.Wave6.LastActionNote = fmt.Sprintf("已校准比例尺 %.2f px/mm", pxPerMM)
	op.Wave6.LastUpdatedAt = &now
	run.UpdatedAt = now
	return nil
}

func ConfirmRunRandomizationAll(run *ScientificRun, opID string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave6 == nil || op.Wave6.Randomization == nil {
		return fmt.Errorf("操作 %s 不含随机化分配数据", opID)
	}
	for i := range op.Wave6.Randomization.Assignments {
		op.Wave6.Randomization.Assignments[i].Confirmed = true
	}
	op.Wave6.LastActionNote = fmt.Sprintf("已按盲码完成全部 %d 例随机执行确认", len(op.Wave6.Randomization.Assignments))
	op.Wave6.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}

func ConfirmRunWave6ExecutionFlag(run *ScientificRun, opID, note string, now time.Time) error {
	op, now, err := ensureWave5MutableOp(run, opID, now)
	if err != nil {
		return err
	}
	if op.Wave6 == nil {
		return fmt.Errorf("操作 %s 不含 Wave 6 数据", opID)
	}
	switch op.Wave6.SubKind {
	case Wave6Centrifuge:
		op.Wave6.CentrifugeDone = true
	case Wave6Molarity:
		op.Wave6.MolarityDone = true
	case Wave6ReagentBudget:
		if op.Wave6.ReagentBudget == nil {
			return fmt.Errorf("操作 %s 缺少试剂预算模型", opID)
		}
		ev := coreasterdoc.EvaluateReagentBudget(*op.Wave6.ReagentBudget)
		if len(ev.Blocks) > 0 {
			return fmt.Errorf("试剂库存不足，无法确认通过：%s", strings.Join(ev.Blocks, "；"))
		}
		for i := range op.Wave6.ReagentBudget.Items {
			op.Wave6.ReagentBudget.Items[i].Confirmed = true
		}
	case Wave6MultilayerStack:
		if op.Wave6.MultilayerStack == nil {
			return fmt.Errorf("操作 %s 缺少多层结构模型", opID)
		}
		ev := coreasterdoc.EvaluateMultilayerStack(*op.Wave6.MultilayerStack)
		if ev.ExceedsConstraint {
			return fmt.Errorf("多层结构超出功能厚度上限，无法确认：%s", ev.WarningMessage)
		}
		for i := range op.Wave6.MultilayerStack.Layers {
			op.Wave6.MultilayerStack.Layers[i].Confirmed = true
			if op.Wave6.MultilayerStack.Layers[i].ActualThicknessUM == 0 {
				op.Wave6.MultilayerStack.Layers[i].ActualThicknessUM = op.Wave6.MultilayerStack.Layers[i].PlannedThicknessUM
			}
		}
	case Wave6QuantCanvas:
		if op.Wave6.QuantCanvas == nil || !op.Wave6.QuantCanvas.PixelCalibrated || op.Wave6.QuantCanvas.PxPerMM <= 0 {
			return fmt.Errorf("物理画布尚未显式完成像素比例尺校准 (px/mm > 0)，禁止自动伪造标尺确认")
		}
		for i := range op.Wave6.QuantCanvas.Shapes {
			op.Wave6.QuantCanvas.Shapes[i].Confirmed = true
		}
	}
	op.Wave6.LastActionNote = firstNonEmpty(strings.TrimSpace(note), "已完成确认")
	op.Wave6.LastUpdatedAt = &now
	op.ActualConfirmation = ActualMeasured
	run.UpdatedAt = now
	return nil
}
