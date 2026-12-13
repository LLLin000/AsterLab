# AsterLab 科学组件图谱 — 已有能力与缺口审计（Wave 1C）

> **审计范围**：`AsterCore`、`AsterLab/prototypes/mygo-run`、`AsterNous` 三个代码库（只读代码审计，不涉及代码修改）。  
> **审计目标**：盘点可直接复用的底层共享引擎，按六档状态对全能力面进行逐项分级，并明确指出禁止平行架构的合并收口路径，确保后续 Component Atlas 复用 `AsterCore` + `AsterUI` + `AsterLab` 而不重造轮子。

---

## 一、底层共享引擎盘点（已有基础设施可复用清单）

经过对三个仓库的源码级盘点，AsterLab 已经在 `AsterCore` 与 `AsterNous` 中沉淀了七大核心共享引擎，Component Atlas 应直接以其作为唯一权威底座：

### 1. 空间网格引擎（`plate` / 孔板与容器布局）
- **核心契约与布局计算**：
  - `AsterCore/asterdoc/asterdoc.go`：`Plate` 结构体、`ValidPlateWell(well, topology string, rows, cols int) bool`。
  - `AsterCore/asterdoc/plate_layout.go`：`PlateLayoutDirection`（`LayoutRowMajor` 等）、`PlateLayoutGroupSpec`、`PlateLayoutSpec`、`PlateLayoutPlateResult`、`PlateLayoutPlan`（支持 4/6/12/24/48/96/384 标准孔板与自定义行列槽位）。
  - `AsterCore/asterviz/container_advisor.go`：`AdviseContainers`、`AdviseRecommendations`、`ReconcileContainerSelection`（根据实验通量与体积自动推荐容器规格）。
- **可视化投影与交互渲染**：
  - `AsterCore/asterviz/projections_extended.go`：`PlateProjectionData`（及 `BuildPlateProjection`）。
  - `AsterCore/vizui/projection_plate.go`：`RenderPlateProjection`（支持 Micro / Compact / Body / Operate 四档语义密度，含 `renderPlateGridCore`、`renderPlateOperate`、`RenderPlateGalleryComparison`）。
- **复用结论**：孔板拓扑校验、布局排布与四档密度渲染已成熟，可直接复用，无需另写孔板网格组件。

### 2. 样本映射与科学图谱引擎（`allocation_matrix` / `SciGraph`）
- **单文档科学关系图谱**：
  - `AsterCore/asterdoc/scigraph.go`：`SciGraph`、`BuildSciGraph`、`SciContainer`、`SciUnit`、`BiologicalUnit`、`SciGroup`、`SciReagent`、`SciAnchor`、`SciCalcOutput`、`SciModuleNode`、`SciGroupReadoutStats`、`ContextAt`。
  - `AsterCore/asterdoc/scigraph_edges.go`：跨模块依赖边解析（`EdgeExactObjectRef`、`EdgeSharedCondition`、`EdgeSampleLineage`、`EdgeCalcDependency`）。
  - `AsterCore/asterdoc/relations.go`：行内引用与跨模块对象关系提取。
- **样本分配矩阵投影**：
  - `AsterCore/asterviz/projections.go`：`AllocationMarkerSpec`、`AllocationMatrixData`、`ResolveAllocationProjection`。
  - `AsterCore/vizui/projection_allocation.go`：`RenderAllocationProjection`、`renderAllocationMicro`、`drawAssaySlidePill`。
- **复用结论**：`SciGraph` 已能完成“实验组 -> 样品 -> 孔位 -> 试剂 -> 计算输出 -> 读数”的语义连线，`allocation_matrix` 已具备可视化载体。

### 3. 公式与量纲引擎（`scimath` / `calc_eval`）
- **量纲与单位换算**：
  - `AsterCore/scimath/units.go`：`ConcFactorToBase`、`ConvertConcWithMW`、`DilutionC1V1`、`Round4`、`FormatNumber`。
  - `AsterCore/scimath/quantity.go`：`NewQuantity`、`ParseQuantity`、`FormatQuantity`。
- **表达式与约束求值**：
  - `AsterCore/scimath/expr.go` 与 `AsterCore/scimath/quantity_eval.go`：`EvalQuantity`、`EvalConstraint`（带量纲检查的表达式求值）。
  - `AsterCore/asterdoc/calc_eval.go`：`ValidateFormulaExpr`、`EvalFormula`、`EvalCalculator`（`CalcSampleInput`、`CalcActualContext`、`CalcRow`、`CalcResult`），可读取 `SciGraph.UpstreamCalcOutputs` 联动计算。
- **复用结论**：量纲换算、$C_1V_1 = C_2V_2$ 稀释与上游变量联动已具备单一权威实现，UI 侧应彻底停止自行实现公式计算器。

### 4. 时间与排程引擎（`schedule` / `timeline`）
- **跨文档日历与事件聚合**：
  - `AsterCore/schedule/schedule.go`：`Domain`、`EventKind`、`Severity`、`Event`、`Filter`、`UpcomingSummary`、`FilterEvents`、`IndexByDate`、`SummarizeUpcoming`。
- **单文档步骤排程与计划/实际对比**：
  - `AsterCore/asterdoc/schedule.go`：`StepObservation`、`ProjectedTimer`、`ScheduledStep`、`ScheduleProjection`、`ProjectSchedule`、`PreviewReschedule`、`ReviewStepComparison`、`PlanVsActualReview`。
- **可视化组件**：
  - `AsterCore/asterviz/catalog.go` 中已注册 `timeline`（Layer L2 projection），`AsterCore/vizui/component_tree.go` 中已接入 `case "timeline"`。
- **复用结论**：排程数据结构与计划/实际偏差核对引擎完备，日历外壳已接入 `mygo-run/internal/shell/calendar.go`。

### 5. 统计与拟合引擎（`analysis` / `standard_curve`）
- **生物测定纯函数分析**：
  - `AsterCore/analysis/analysis.go`：`CellStatus`（区分 `Raw`/`Missing`/`Invalid`/`Undetected`）、`Provenance`、`AnalyzeCCK8`（`CCK8Group`/`CCK8Result`）、`AnalyzeQPCR`（`QPCRGroup`/`QPCRResult`，2^-ΔΔCt 法）。
- **标准曲线投影**：
  - `AsterCore/asterviz/projections_extended.go`：`CurvePointData`、`StandardCurveProjectionData`、`ResolveStandardCurveProjection`（基于真实 `DataRef` 点的 OLS 线性回归与动态坐标轴）。
  - `AsterCore/vizui/projection_curve.go`：`RenderStandardCurveProjection`、`renderCurvePlotCanvas`。
- **复用结论**：数据状态语义（不把缺失当零）和线性标曲渲染已就绪，但高阶统计检验与非线性拟合模型仍有明显缺口（见第二节）。

### 6. 二维几何与 LabSticker 引擎（`geometry` / `labsticker`）
- **声明式 2D 几何画布**：
  - `AsterCore/asterviz/geometry.go`：`GeometryShape`、`GeometryCanvasData`、`GeometryViewport`、`ResolveGeometryCanvas`（支持 `circle`、`rect`、`ellipse`、`polygon`、`line`、`arrow`/`leader`、`scale_bar`、`text` 及锚点计算）。
  - `AsterCore/vizui/geometry_canvas.go`：基于 `mygo/ui.Painter` 的矢量渲染，覆盖 `rect`、`circle`、`ellipse`、`polygon`、`polyline`、`line`、`arrow`/`leader`、`scale_bar`、`text`。
- **实验耗材与模式动物矢量贴纸库**：
  - `AsterCore/vizui/labsticker/`：`catalog.go`（`VesselID`、`VesselSpec`、`Sticker`、`SuggestVesselID`）、`animals.go`（`AnimalSpeciesID`、`RenderAnimalSticker`、`SuggestAnimalID`）、`anchors.go`（`WellAnchor`、`VesselAnchor`、`PipetteAnchor`）、`dynamic_parts.go`（`DrawDynamicVessel`、`DrawDynamicPipette`、`VesselHitTest`）、`sdf.go`（`StickerFromImage`）。
  - `AsterCore/vizui/labsticker/assets/`：已内置 26 个专业矢量 SVG（PCR 管/板、EP 管、冻存管/盒、离心管/架、试剂瓶、三角瓶、移液器及 7 种模式动物）。
- **复用结论**：`geometry` + `labsticker` 已构成完整的科学插画与耗材动态液面可视化引擎，可支撑实验操作示意与装置图组装。

### 7. 文档命令与事务引擎（`astercmd` / `vault` / `HarnessGate`）
- **命令注册与原子批处理**：
  - `AsterCore/astercmd/registry.go`：`DefaultRegistry`、`CommandDescriptor`、`StepPresetDefs`、`SlashEntry`、`CleanStarterBlock`。
  - `AsterCore/astercmd/executor.go`：`ExecuteBatch`、`ExecuteBatchOnFile`、`DocumentHash`（支持 `doc.*`、`group.*`、`plate.*`、`step.*`、`block.*` 事务化编辑）。
- **Vault 存储与实时文档索引**：
  - `AsterCore/vault/live_doc.go`：`LiveDocument`、`DocStore`。
  - `AsterCore/vault/vault.go` & `index.go` & `semantic.go`：`Vault`、`VaultIndex`（`IndexedDoc`、`AgendaEntry`、`VaultTimerEntry`、`BasesQuery`、`SelectResumeStepFromSummaries`、`RelatedDocHit`）。
- **Agent 安全事务闸门**：
  - `AsterNous/pkg/tx/wal.go`：`HarnessGate`（WAL 日志、幂等键去重、`expectedHash` 乐观锁与人工审批回调 `ApproveFn`）。
  - `AsterNous/pkg/host/astercore/adapter.go`：`NewHost` 将 `LiveDocument` 与 `HarnessGate` 接入 `host.Host`，驱动 `AsterNous/pkg/runtime/tools.go` 中的 `read`、`calc`、`viz`、`edit` 工具。
- **复用结论**：从底层文件锁、WAL 事务到 Agent 工具链已形成闭环，是所有编辑器与 AI Co-author 能力的唯一合法写入通道。

---

## 二、六档状态分类逐项审计表

下表覆盖容器、分组、计算、流程、时间、读数/分析、结构示意、编辑器与 Agent 工具共 9 个能力面，依据源码实际状态划分为六档：

| 能力面 | 组件 / 能力项 | 现状状态 | 源码依据（文件路径与符号） | 缺口与后续动作说明 |
|---|---|---|---|---|
| **容器** | 标准/自定义孔板（`plate` / `plate_grid`） | **已成熟实现** | `AsterCore/asterdoc/plate_layout.go` (`PlateLayoutPlan`)；`AsterCore/vizui/projection_plate.go` (`RenderPlateProjection`) | 四档密度与容器推荐均完备，仅需在 `mygo-run` 中替换旧渲染器 |
| **容器** | 耗材与模式动物贴纸（`vessel` / `pipette` / `dish`） | **已成熟实现** | `AsterCore/vizui/labsticker/catalog.go`, `animals.go`, `dynamic_parts.go`, `assets/*.svg` | 支持动态液面与锚点命中，可直接作为组件图谱 L1 原语 |
| **容器** | 冻存盒与库位库存（Pantry / Cryobox） | **需要视觉精修** | `AsterLab/prototypes/mygo-run/pantry_store.go` (`pantryStore`, `pantryBoxRecord`, `pantryReagentRecord`) | 已有 `.asterlab/pantry.jsonl` 持久化与 `01..17` 盒型贴纸，缺统一库存网格 UI 与试剂消耗联动 |
| **分组** | 分组与样本分配矩阵（`allocation_matrix` / `group_table`） | **已成熟实现** | `AsterCore/asterviz/projections.go` (`AllocationMatrixData`)；`AsterCore/vizui/projection_allocation.go` (`RenderAllocationProjection`) | 与 `SciGraph` 联动完备，注意合并 `mygo-run/internal/manuscript/projection.go` 中的旧 `group_table` |
| **分组** | 实验分组随机化与盲法分配（Randomization / Blinding） | **完全缺失** | 未在 `AsterCore/asterdoc` 或 `AsterCore/analysis` 中观察到随机分组/设盲符号 | 需在 `AsterCore/asterdoc` 或 `analysis` 补充区组随机化、动物/样本随机分配与盲码映射模块 |
| **计算** | 稀释计算与多组分体系（`calculator` / `ratio_bar` / `multi_component` / `ladder`） | **已成熟实现** | `AsterCore/scimath/units.go` (`DilutionC1V1`)；`AsterCore/asterdoc/calc_eval.go`；`AsterCore/vizui/projection_ratio.go`, `projection_multicomp.go`, `projection_ladder.go` | L1/L2 引擎与四档密度投影齐全，可作为组件图谱标杆 |
| **计算** | 快捷计算抽屉（Quick Dilution / Molar Mass） | **重复实现，应合并** | `AsterLab/prototypes/mygo-run/internal/shell/right_drawer.go` (`computeQuickDilution`, `computeQuickMolarMass`) | 与 `AsterCore/scimath/units.go` 逻辑重复，应删去本地算法改调 `scimath` |
| **计算** | 细胞计数 / 传代与冻存密度计算 | **完全缺失** | 未在 `AsterCore/scimath` 或 `asterviz/calculator.go` 中观察到细胞密度/接种量计算 | 需在 `scimath` 增加血球计数板/活率/传代接种体积计算公式与对应 `calculator` 预设 |
| **流程** | 编排原语（`sequence` / `parallel` / `series` / `repeat` / `subflow`） | **已有底层但缺实际 UI** | `AsterCore/asterviz/catalog.go` (`sequence`, `parallel`, `series`, `repeat`)；`AsterCore/asterdoc/steps.go` (`StepTree`)；`AsterCore/vizui/component_tree.go` | `component_tree.go` 仅作基础容器递归，缺带分支连线、循环角标与子流程折叠态的高保真流程编排 UI |
| **流程** | 实验检查清单（`checklist`）与文档大纲 | **需要视觉精修** | `AsterCore/asterdoc/spec/modules.json` (`checklist`)；`AsterCore/astercmd/registry.go` (`CleanStarterBlock`) | 协议结构完整，但在 `AsterCore/vizui` 中尚未独立成对齐 `design-system.md` 的 L2 投影组件 |
| **时间** | 日历视图与跨文档排程（Calendar / Agenda） | **已成熟实现** | `AsterCore/schedule/schedule.go` (`SummarizeUpcoming`)；`AsterLab/prototypes/mygo-run/internal/shell/calendar.go` | 已有月/周日程聚合与事件胶囊，运行态稳定 |
| **时间** | 步骤时间线与计时器（`timeline` / `timer`） | **已有底层但缺实际 UI** | `AsterCore/asterdoc/schedule.go` (`ScheduleProjection`, `PlanVsActualReview`)；`AsterCore/vizui/component_tree.go` (`case "timeline"`) | 后端计划/实际对比完备，但 `vizui` 缺少独立的 `projection_timeline.go` 交互甘特/时间轴渲染器 |
| **读数/分析** | 细胞活性（CCK-8）与荧光定量（qPCR 2^-ΔΔCt） | **已有底层但缺实际 UI** | `AsterCore/analysis/analysis.go` (`AnalyzeCCK8`, `AnalyzeQPCR`) | 纯函数统计已完备，但 `AsterCore/vizui` 缺少直接消费 `CCK8Result` / `QPCRResult` 的结果看板投影 |
| **读数/分析** | 通用标准曲线（`standard_curve`）与通用图表（`chart`） | **需要补充科学模型** | `AsterCore/asterviz/projections_extended.go` (`ResolveStandardCurveProjection`)；`AsterCore/vizui/projection_curve.go` | 当前仅支持 OLS 线性回归；缺少 4PL/5PL 曲线拟合（ELISA/BCA）、IC50/EC50、R²/残差与误差棒渲染 |
| **读数/分析** | 通用统计检验与高维组学/流式分析（t-test / ANOVA / Survival / Flow） | **完全缺失** | 未在 `AsterCore/analysis` 中观察到假设检验、生存分析或流式门控符号 | 需补充基础显著性检验（t 检验、单/双因素 ANOVA、非参数检验）及常见生物医学分析模块 |
| **结构示意** | 2D 几何画布与比例尺（`canvas` / `overlay` / `scale_bar`） | **已成熟实现** | `AsterCore/asterviz/geometry.go` (`ResolveGeometryCanvas`)；`AsterCore/vizui/geometry_canvas.go` | 支持图元、箭头引导线与比例尺，可直接承接显微图像标注与结构图 |
| **结构示意** | 科学显微拍照与图库标注（SciCamera / LabGallery） | **需要视觉精修** | `AsterLab/prototypes/mygo-run/sci_camera_view.go` (`openSciCamera`, `openLabGallery`) | 已有拍照与缩略图缓存，可与 `geometry_canvas` 打通矢量标注叠加 |
| **结构示意** | 分子结构 / 质粒图谱 / 蛋白电泳条带示意 | **完全缺失** | 未在 `AsterCore/asterviz` 或 `vizui` 中观察到质粒环图、序列或凝胶电泳投影 | 属分子生物学高频刚需，后续应在 `asterviz` + `vizui` 规划专项 L2 投影 |
| **编辑器** | Design / Run / Notebook 三态工作台页面 | **重复实现，应合并** | `AsterLab/prototypes/mygo-run/design_page.go`, `notebook_page.go`, `run_page.go`, `experiment_page.go` | 四页面目前仍导入本地 `internal/asterdoc` 与旧 `modules/runs`，未统一切换至 `AsterCore` 单一内核 |
| **编辑器** | 交互式场景卡片与协同编辑面板（Coauthor Sheet） | **已成熟实现** | `AsterCore/vizui/scene_card.go`, `coauthor_editor.go`, `editorial_canvas.go`；`AsterNous/ui/scene_card.go` | 已实现 `AsterNous` 与 `AsterLab` 共享同一 `SceneCardState` 渲染器 |
| **编辑器** | 草稿撤销/重做（Undo / Redo） | **需要视觉精修** | `AsterLab/prototypes/mygo-run/aster_draft.go` (`captureAsterDraft`, `asterDraftUndoStep`) | 目前仅针对 `asterDraftState` 表单字段做本地 JSON 快照，尚未与 `astercmd` 文档命令历史统一 |
| **Agent 工具** | 科学读写/计算/可视化/事务编辑工具集（`read`/`calc`/`viz`/`edit`） | **已成熟实现** | `AsterNous/pkg/runtime/tools.go`, `harness.go`, `session.go`, `workspace.go`；`AsterNous/pkg/tx/wal.go` (`HarnessGate`) | 工具契约、上下文账本与 WAL 事务审批闸门已完备 |
| **Agent 工具** | 文献与外部知识路由（PubMed / Crossref / OpenAlex / PDF / Web） | **已成熟实现** | `AsterNous/pkg/source/router.go`, `sources.go`, `pdf.go`, `web.go`, `exa.go` | 具备 SSRF 防护、JATS/PubMed XML 解析与撤稿标记识别 |
| **Agent 工具** | Agent 宿主适配层（`standalone` vs `astercore`） | **重复实现，应合并** | `AsterNous/pkg/host/standalone/standalone.go` vs `AsterNous/pkg/host/astercore/adapter.go` | `standalone` 明确标注为 Mock/测试用途，生产路径与组件校验必须唯一绑定 `astercore` 宿主 |

---

## 三、禁止平行架构的合并建议

在审计中发现，由于早期原型演进与模块抽离，当前仓库群存在 **4 处明显的平行实现/代码镜像**。后续推进 Component Atlas 时，必须严格遵守 **“不重造轮子、禁止平行架构”** 原则，按以下方案收口：

### 1. 消除 `mygo-run/internal/*` 对 `AsterCore` 的本地镜像拷贝
- **重叠现状**：`mygo-run/go.mod` 已正式引入 `github.com/LLLin000/AsterCore` 与 `github.com/LLLin000/AsterCore/vizui`，但 `mygo-run/internal/` 下仍保留了大量同名本地包：
  - `internal/asterdoc/`（53 个非测试 Go 文件）vs `AsterCore/asterdoc/`（23 个非测试 Go 文件）
  - `internal/asterviz/`（27 个文件，含 `abstract_calc.go`、`plate_space.go`、`timeline.go` 等）vs `AsterCore/asterviz/` + `AsterCore/vizui/`
  - `internal/astercmd/`、`internal/scimath/`、`internal/schedule/`、`internal/analysis/`、`internal/vault/` vs `AsterCore` 对应包
- **合并建议**：禁止在 `mygo-run/internal/` 中新增任何科学模型或组件定义。所有新组件（包括 Component Atlas 新增的 L1/L2/L3 组件）必须先进入 `AsterCore/asterdoc`、`AsterCore/asterviz` 与 `AsterCore/vizui`，`mygo-run` 仅保留壳层路由与业务胶水，逐步将 `design_page.go`、`notebook_page.go`、`run_page.go` 的 `import` 迁移至 `AsterCore`。

### 2. 收口三套 UI 渲染管线至 `AsterCore/vizui` 单一渲染树
- **重叠现状**：当前存在三套并行的模块渲染路径：
  1. `AsterCore/vizui`（`component_tree.go`、`projection_dispatch.go`、`editorial_canvas.go`）—— 覆盖 `catalog.go` 全部 44 种组件；
  2. `mygo-run/internal/manuscript/projection.go`（`NewDefaultRegistry` 注册的 7 个旧渲染器）与 `asterviz_bridge.go`（仅桥接了 `calculator` 与 `RenderSharedEditorialScene`）；
  3. `mygo-run/modules/runs/`（`runs.go` / `runs_native.go` 中的旧 `RunService`/`DesignService` 接口）及 `internal/blockui/`、`internal/runui/`。
- **合并建议**：将 `AsterCore/vizui` 确立为唯一的跨端（Desktop / Mobile / Nous Chat）科学组件渲染层。像 `AsterNous/ui/scene_card.go` 那样直接别名或委托给 `vizui.RenderInteractiveSceneCard` 与 `vizui.RenderEditorialProjection`，逐步淘汰 `internal/manuscript/projection.go` 中的 7 个旧渲染器及 `internal/asterviz/renderer_mygo.go`。

### 3. 清理壳层内重复的科学计算逻辑
- **重叠现状**：`mygo-run/internal/shell/right_drawer.go` 中自行实现了 `quickConcUnitBase`、`quickVolToUL`、`computeQuickDilution`、`computeQuickMolarMass`，与 `AsterCore/scimath/units.go`（`ConcFactorToBase`、`ConvertConcWithMW`、`DilutionC1V1`）功能完全重叠。
- **合并建议**：`right_drawer.go` 及未来所有快捷计算面板一律复用 `AsterCore/scimath` 与 `AsterCore/asterviz/calculator.go`，确保单位换算精度与错误提示口径全站一致。

### 4. 明确 `AsterNous` 宿主边界，禁止 `standalone` 演变为第二科学内核
- **重叠现状**：`AsterNous/pkg/host/standalone/standalone.go` 封装了 `AsterNous/pkg/asterml` 与 `AsterNous/pkg/scimath` 实现 `host.Host`；而 `AsterNous/pkg/host/astercore/adapter.go` 封装了 `AsterCore` 实现同一套 `host.Host` 接口。
- **合并建议**：严格遵守 `standalone.go` 头部注释的定位边界——`standalone` 仅用于脱离 AsterLab 的隔离单测与最小 CLI 验证；所有生产环境与 Component Atlas 的组件校验（`ValidateSceneSpecStrict` / `ValidateComposedScene`）、表达式求值与文档提交（`HarnessGate` + `ExecuteBatch`）必须唯一通过 `AsterNous/pkg/host/astercore` 路由至 `AsterCore`。

---

## 四、Component Atlas 后续复用路线总结

1. **L1 原子与 L2 投影层**：直接以 `AsterCore/asterviz/catalog.go`（44 种组件）与 `AsterCore/vizui/labsticker`（26 种耗材/动物 SVG）为起点，补齐 `timeline` 独立投影文件、`checklist` 投影、`CCK8`/`QPCR` 结果看板及 `standard_curve` 的 4PL/IC50 拟合模型。
2. **数据与事务层**：所有新组件的数据契约进入 `AsterCore/asterdoc/spec/modules.json` 与 `SciGraph`，所有变更命令通过 `AsterCore/astercmd` + `AsterNous/pkg/tx/wal.go`（`HarnessGate`）执行。
3. **跨宿主统一渲染**：`AsterLab`（Design / Run / Notebook）与 `AsterNous`（Chat 场景卡片）统一消费 `AsterCore/vizui` 与 `AsterUI`，彻底终止原型期本地镜像包的增量扩张。
