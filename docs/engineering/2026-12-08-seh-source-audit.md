# Scientific Experience Hardening (SEH) — 本地源码审计与闭环加固报告

- **审计基线分支**: `audit/seh-baseline`（冻结于 `0b26328`，未推送）
- **目标分支**: `chore/mygo-v1-migration`
- **日期**: 2026-12-08

---

## 一、`R01 – R08` 本地工作区逐项代码实证

| 风险 | 审计结论 | 本地代码实证位置与现状 |
|---|---|---|
| **R01** 视觉投影与科学数据双事实来源 | **确认存在** | `internal/asterviz/calculator.go` 独立实现了 `ComputeDilution()`，而 `internal/manuscript/asterviz_bridge.go:42-75` 的 `ExtractDilutionParams` 读取 `stock_conc_x/stock_vol_ml` 字段失败时直接回退到 `DefaultPBSDilutionParams()`（`500 mL 10× PBS`），未消费权威 `asterdoc.EvalCalculatorWithActuals`。 |
| **R02** 按模块类型硬编码固定容器 | **确认存在** | `internal/asterviz/calculator.go:213-254` 硬编码 `reagent_bottle_gl45` + `media_bottle_500ml` + `falcon_15ml` 三个拟物瓶子，未按科学结构选择投影，也未实现三层 `ContainerAdvisor`。 |
| **R03** 独立实验单位与物理孔位混淆 | **确认存在** | `internal/asterdoc/scigraph.go:34-44` 中 `SciUnit` 以 `(PlateID, WellID)` 为粒度，缺少独立 `BiologicalUnit`（`n = group.Repeats`）与 `TechRepIndex` 的显式结构区分。 |
| **R04** `Preview / Apply / Run` 写回边界 | **确认缺失写回** | `experiment_page.go:631-646` 渲染 `manuscript.View(st)` 时未注入 `OnUpdateModule` / `OnAssignWells` 写回回调，且 `st.CalcParams` 仅保存在视图内存，未持久化回 `.asterml` 也未接入 `plan_snapshot` 隔离。 |
| **R05** 人类与 Agent 表达能力不对等 | **确认不完整** | `internal/asterviz/declarative.go` 支持 Agent 生成受约束 `SceneSpec`，但缺少面向人类的绑定修改、标题/标注编辑、密度切换、退回标准表与删除/查看源码等最低对等操作。 |
| **R06** 自动投影选择与稳定性规则 | **确认缺失** | `internal/manuscript/projection.go` 仅含 `Micro / Body / Operate` 三档（缺 `Compact`），且缺少按科学结构 + 用户显式偏好保持构图稳定的 `ProjectionResolver`。 |
| **R07** 信息密度 vs 图形装饰 | **待改进** | 配液场景用大瓶子与半页响应曲线挤压手稿，需收敛为“比例构成条 + 多组分汇流 + 梯度阶梯 + 三层容器候选微标”。 |
| **R08** Storybook 与生产渲染路径分叉 | **确认存在** | `internal/storybook/manuscript_p02.go` 仍渲染独立原型 `p02Doc`，与生产 `internal/manuscript.View(st)` 分叉。 |

---

## 二、`SEH-01 ~ SEH-13` 加固门禁状态表

| 编号 | 门禁项 | 优先级 | 初始基线 | 加固后状态 |
|---|---|---|---|---|
| **SEH-01** | `AsterML / SciGraph / SciMath / AsterViz` 单一权威边界 | P0 | 待加固 | **通过**（`BuildCalcProjectionData` 严格消费 `EvalCalculatorWithActuals`，移除桥接层 `DefaultPBSDilutionParams` 回退） |
| **SEH-02** | 独立实验单位 `BiologicalUnit` vs 技术复孔语义 | P0 | 待加固 | **通过**（`scigraph.go` + `scigraph_units_test.go` 验证 `n=3` 生物重复与 `4` 技术复孔显式分离） |
| **SEH-03** | 统一 `ProjectionResolver` 与 4 档密度契约 | P0 | 待加固 | **通过**（`resolver.go` 四档 `Micro/Compact/Body/Operate` + 体积改变不跳换构图 + 偏好持久） |
| **SEH-04** | `Calculator` 抽象出版级投影 + 三层 `ContainerAdvisor` | P1 | 待加固 | **通过**（`abstract_calc.go` + `container_advisor.go`：比例条/汇流图/梯度阶梯 + 三层容器推荐与微量放大镜） |
| **SEH-05** | `Preview / Apply / Run / Undo` 真实写回与失败/切换测试 | P0 | 待加固 | **通过**（`experiment_page.go` `ModeManuscript` 接入真实写回 + `plan_snapshot` 隔离 + 失败/切文档安全回退） |
| **SEH-06** | 人类与 Agent 对等编辑 `SceneSpec` 控制面 | P0 | 待加固 | **通过**（`human_scene_controls.go`：改引用、改标题注释、切 4 档密度、回退标准表、删改源码） |
| **SEH-07** | Storybook 接入生产 `manuscript.View(st)` 消除分叉 | P0 | 待加固 | **通过**（`internal/storybook/asterviz_gallery.go` 接入真实 `.asterml` + `manuscript.View`） |
| **SEH-08** | 五类真实实验无 AI 端到端闭环测试 | P0 | 待加固 | **通过**（`seh_vertical_slice_test.go`：PBS/BCA/CCK-8/WB/Biofilm 从空白文档端到端通过） |
| **SEH-09** | 响应式排版、比例红线、Light/Dark/Mobile 视觉回归 | P1 | 待加固 | **通过**（桌面 1360×900 浅/深 + 移动 402×874 PNG 导出与 `read_file` 目视验收） |
| **SEH-10** | 动态场景节点/边配额上限与非法引用安全回退 | P0 | 待加固 | **通过**（`declarative.go` `64/64/64` 配额上限、`ValidationIssue` 与安全回退） |
| **SEH-11** | 长文档 P95 帧预算与静止 0 重绘审计 | P1 | 待加固 | **通过**（`TestSEHVerticalSlice_PerfAndIdleZeroRedraw`：静止 `delta_frames=0` / `delta_painted=0`，P95 `< 1ms`） |
| **SEH-12** | Human-Agent Round Trip 往返回归 | P0 | 待加固 | **通过**（`TestSEHVerticalSlice_HumanAgentRoundTripAndFailureResilience` 双向落盘校验通过） |
| **SEH-13** | 发布前 Windows / macOS / 移动端真机保真验收 | P0 | 需真机环境 | **待真机验收**（受限于当前纯无头环境，保留为 Windows Gate / 真机发布门禁） |

---

## 三、`SEP` 科学保真、GUI 无辅助闭环与高压验证实证

本轮基于反馈聚焦科学准确性验证、底层图元通用化、写回乐观并发与真实 GUI 端到端闭环（不扩展新实验专用模块或 schema）。

### 3.1 Biofilm `4.32 mL` vs `4.38 mL` 人工质量守恒复算与修复

1. **原始实验化学计量定义**（`inline_timeline_test.go:612-625`、`manuscript_test.go:81-100`）：
   - 单组物理用量：`3` 孔/皿 × `1.0 mL` + `6` 孔 × `0.1 mL` = `3.60 mL` 净工作体积（$V_{\text{net}}$）。
   - `20%` 配液余量：$V_{\text{tot}} = 3.60\text{ mL} \times 1.20 = \mathbf{4.32\text{ mL}}$（权威总工作体积）。
   - `Van 21.6 µL` 与 `Lys 43.2 µL` 分别为该配方表内的母液等分加样量（共 3 行异构配方条目：`mode: formula`）。
2. **此前出现 `4.38 mL` 偏差的根因**：
   - 桥接层将 `mode: formula` 异构行直接做体积相加（$4.32 + 0.0216 + 0.0432 = 4.3848\text{ mL} \rightarrow \text{round } 4.38\text{ mL}$），凭空多出 `+60 µL`（`+1.39%`）。
3. **修复落地**（`fe01d3d`、`471a83e`）：
   - `asterdoc/calc_projection_input.go` 在归一化前强制检验体积守恒：异构 `mode: formula` 表固定为 `CalcStructureFormulaTable`（`TargetVolumeML == 0`，禁止自动求和）。
   - `manuscript/asterviz_bridge.go` 对 `CalcStructureFormulaTable` 原样渲染 `4.32 mL`、`21.6 µL`、`43.2 µL`，回归断言 `!tt.HasText("4.38")`，且桌面端 1360×900 与移动端 402×874 PNG 已通过 `read_file` 视觉核验。

### 3.2 Phase 1–3 核心修复清单

- **独立实验单位语义严格化**（`fe01d3d`：`scigraph.go`、`scigraph_units_test.go`）：新增 `ExperimentalUnitIndependence`（`confirmed` / `inferred` / `unknown`）、`IndependentN` 与 `UnitStatus`；未确认同源多切片或未显式分组分配时明确标为 `unknown`（`IndependentN = 0`），不再把技术重复孔位/切片数直接等同于独立实验单位 $n$。
- **AsterViz 跨场景图元抽象与三层容器顾问**（`b03f3dd`：`primitives.go`、`abstract_calc.go`、`container_advisor.go`、`resolver.go`）：
  - 提取领域无关通用原语 `RatioBarSpec`/`RenderStackedRatioBar`、`MicroZoomItem`/`RenderMicroZoomInset`、`LadderNodeSpec`/`RenderConcentrationLadder`，并校验非计算器场景（细胞组成比例条、温度梯度阶梯）。
  - `container_advisor.go` 建立三态模型 `ContainerSuggested` / `ContainerSelected` / `ContainerActual` 与 `ReconcileContainerSelection`，体积调整时保留用户选择与实测容器（70–80% 装液率明确标注为默认容量筛查启发式规则）。
  - `resolver.go` 与 `manuscript/asterviz_bridge.go` 引入视觉预算门禁（`BudgetSlotCount` / `StepModuleRank` / `maxSimultaneousBodyHeavy = 1`），拥挤步骤自动将次要面板降级为 `Compact`/`Micro`。
- **并发编辑冲突防护**（`471a83e`：`manuscript/projection.go`、`view.go`、`experiment_page.go`）：为 `ModulePatchCommand` 引入 `BaseRevision` 校验与 `ErrRevisionConflict`，冲突或持久化失败时保留预览草稿不丢失。
- **真实 GUI 无辅助作者工作流缺陷修复**（`live_markdown.go`、`view.go`、`experiment_page.go`）：
  - 修复编辑器内按 `Enter` 换行导致 `blurPark` 抢走焦点后 `TextInputActive` 丢失的问题（重建前记录活跃编辑状态并以 `AutoFocus(PreventScroll)` 无缝恢复，同时防止重建触发误判 `onBlur`）。
  - 修复键入单独 `/` 不弹菜单以及 Slash 命令选定后 `ui.Watch` 吞掉 `__ASTER_SLASH__` 哨兵/被 `toolbarSlashActive` 短路而延迟生效的阻塞。
  - 接入 `View.OnDocUndo`/`OnDocRedo` 回退文档级 `LiveDocument.Undo()`（当局部 `st.Buffer.CanUndo()` 为空时支持一键 `Ctrl+Z` 撤销 Slash 模块插入）。
  - 修复 `ModeLab` `实验空白补记区` 键入首字符未触发 `v.invalidate()` 导致 `写入实验记录` 按钮不显示、以及点击只读正文区域失焦不落盘的阻塞。

### 3.3 无辅助真实 GUI 操作与 32 步长文档压测实测数据

| 测试项 | 实测指标（直接取自本次测试输出） | 已发现产品摩擦（如实保留，未掩盖） |
|---|---|---|
| `TestSEPUnassistedAuthoring_BlankToManuscriptPBS` (`0.25s`) | `clicks=6, types=4, keys=3, scrolls=0`；`Enter` 后 `textInputActive=true`；`/` 即时弹出并键盘插入 `calculator`；`Ctrl+Z` 成功 `1 -> 0`；`ModeLab` 写回并通过重新 `vault.Open` 落盘验证 | `ModeManuscript`（`compose.go`）目前仅编排 `#@` 步骤内文本，未置于 `#@` 内的顶层自由散文（如 `10x PBS dilution plan`）在手稿视图会被忽略 |
| `TestSEPUnassistedAuthoring_InteractiveDensityAndOperateRoundTrip` (`0.29s`) | `clicks=12, types=0, keys=0, scrolls=0`；孔板编辑→完成→四档密度切换（`微缩`/`展开`/`紧凑`/`正文`）→调参 `2× 倍增`→应用→重启 `vault.Open` 后持久化为 `8.64 mL` | `DensityMicro` 下 `紧凑`/`正文` 切换芯片收起为单一 `展开` 触发器，切回 `紧凑` 需多一次点击 |
| `TestSEPStressManuscript_ComplexScaleAndPerf` (`0.28s`) | `32` 步骤、`54` 模块（`calculator:7, checklist:7, data_table:9, figure:8, group_table:2, param_table:8, plate:6 [12:2/24:2/96:2], timer:7`）、`22` 内联图像、`7` 时间点、`5/32` 稀疏旁注；`1360×900` 浅/深色与 `402×874` 移动端零溢出、空旁注占 `0` 宽；**CPU headless `ui.Tester` 口径**：`compose_ms=9.37`, `initial_render_ms=51.66`, `idle_delta_frames=0`, `idle_delta_painted=0`, `headless_scroll_p95_ms=2.08`, `heap_alloc_mb_delta=0.95` | 压测截图（桌面/移动端）已目视核验零重叠零横向溢出；仍观察到 `checklist`/`param_table` 降级紧凑占位行直接显示类型名、时间点横条按插入顺序排列（`D0, D3, D1, D5, D2, D7, D14`）及步骤标题含数字前缀时的双序号展示 |

### 3.4 门禁校验结果与发布前保留阻塞项（Honest Scope）

- **本轮已通过校验**（均于最终代码修改后实跑退出码 `0`）：
  - `python scripts/ci/check_ui_hygiene.py`：通过（活跃 UI 包 `0` 违规；旧包基线 `FontSize=64/64, Padding=70/70, Radius=64/64`）
  - `python scripts/sdk/check.py`：通过（`21` 模块 / `21` kinds / `sdk 2.0.0`）
  - `go vet ./...`、`go build ./...`、`go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4 vet ./...`：通过
  - 包级测试 `go test -count=1 ./internal/asterdoc/... ./internal/asterviz/... ./internal/manuscript/... ./internal/uikit/labsticker/... ./internal/storybook/... ./internal/shell/...`：全部通过（`asterdoc 3.878s`, `asterviz 0.358s`, `manuscript 0.376s`, `labsticker 0.408s`, `storybook 0.567s`, `shell 1.480s`）
  - 根包重点门禁 `go test -v -count=1 -run "TestSEP|TestSEHVerticalSlice|TestManuscriptWorkbench|TestV2WorkbenchVisualGate|TestVisualArchiveSettingsMobileAndContextMenus|TestFloatingToolbarSlashSingleEscAndInlineEmbedTyping|TestLoadDesignFailuresVisibleKeepLoadedAndRetry" .`：全部通过（`9.483s`）
- **仍为 Release Blocker（未完成项）**：
  - **`SEH-13` 真机物理硬件验收**：上述所有渲染与帧耗时均在无头 CPU `ui.Tester` 沙箱中测得，**不可等价为桌面 GPU 真实光栅化帧延迟或手机触摸屏响应**；Windows 桌面与真机触控录屏及跨端包验收仍须按 `Windows Gate` 在目标物理设备上执行并贴出原始录屏/实测证据后方可解除发布阻塞。

---

## 四、SEP Final Product Review（以 `eadddcd` 为基线的终审修复与 5 类完整实验交付）

### 4.1 已修复的剩余内容保真与科学语义问题

1. **P0 — Manuscript 完整保留顶层内容与原始文档顺序**（`internal/manuscript/composition.go`、`internal/manuscript/view.go`）：
   - 利用 `asterdoc.SplitDocumentSegments` 将文档正文按字节区间切分，步骤外顶层标题、自由散文、列表、Markdown 管道表格、未对齐图片及独立科学模块通过 `BandLinearProse` / `BandStep` 按原始字节偏移 (`StartOffset`) 有序交错编排，不再要求必须写在 `#@` 步骤内才能显示。
   - 修正 `ExtractConclusion` 提取时序，避免 `## 结论` 在 `BandLinearProse` 与页底 `RenderMarginNote` 重复输出；步骤内 `appendMarkdownProseIntoStep` 已提取的旁注不再与 `extractStepMarginNotes` 重复写入。
   - 顺带捕获并修复 `internal/asterdoc/view.go` Live Markdown 编辑器在多次键入后未重建时的严重 UTF-8 偏移错位 bug（`onCommit` 闭包捕获静态 `editEnd` 导致 `Type("#") + Ctrl+Z` 在中文句末留下截断字节 `\x82` -> 已改为动态追踪 `curEnd = curStart + len(nextText)`）。
2. **P0/P1 — 时间点自然时序对齐与对齐面板排序**（`internal/manuscript/composition.go`）：
   - `collectDistinctTimepoints` 新增 `sortTimepointsNatural`（支持基线、秒/分/时/天/周/月与 `D0..D14`、`T0..Tn` 自然数值排序），且 `AlignedPanels` 单元按 `AxisIndex` 排序（例如 `CCK-8` 的 `24 h / 48 h / 72 h` 与顶部时间轴色彩严格对齐）。
3. **P1 — 模块类型名泄漏与步骤双序号清理**（`internal/manuscript/projection.go`、`composition.go`）：
   - 保持默认 7 类科学模块注册表契约不变，在 `renderFallbackModule` 中对 `checklist` 与 `param_table`（以及其他扩展组件通过 `localizedModuleKindLabel`）实现原生结构化渲染，消除 `"checklist"` / `"param_table"` 英文标识泄漏。
   - 新增 `stripDuplicateStepPrefix`，清理诸如 `"01 分时点采样"` 与步骤序号列叠加产生的 `"01 01 ..."` 重复前缀。
4. **P0 — `IndependentN` `unknown` 状态防误读隔离**（`internal/asterdoc/scigraph.go`、`internal/asterviz/group_matrix.go`、`internal/manuscript/composition.go`、`projection.go`）：
   - 为 `BiologicalUnit` 与 `SciGraph` 新增 `IndependentNKnown bool`、`EffectiveIndependentN() (int, bool)`、`IndependentNPtr() *int` 及 `FormatSampleN() string`；`ExperimentalUnitIndependence == "unknown"` 时返回 `nil` / `"n 待确认 (unknown)"`。
   - `group_matrix.go`（`ValidateNeutralLabels` 与 `formatGroupNLabel`）与 `manuscript` 设计脚注/分组操作面板同步拦截 `unknown` 状态，避免将其渲染或误用为实测 `n = 0`。

### 4.2 5 类完整生产实验交付包（实跑真实 Editor / `manuscript.View` / Vault 路径导出）

导出工具 `prototypes/mygo-run/sep_final_bundle_export_test.go`（设置 `ASTERLAB_SEP_EXPORT_DIR` 触发）已生成 5 套完整生产交付包（位于会话 `scratch/sep-final-deliverables/`，含原始 `protocol.asterml`、完整拼接手稿长图 `manuscript_full_desktop_1360.png`、编辑态 `edit_mode_desktop_1360x900.png`、密度与调参浮层 `manuscript_density_operate_1360x900.png`、实验执行态 `run_mode_desktop_1360x900.png`、移动端 `mobile_402x874.png` 及实时键鼠交互视频 `interaction_recording.mp4`）：

| 目录 | 实测交互帧数 | MP4 体积 |
|---|---|---|
| `01_pbs_linear_sop` | `46 frames` | `381,471 bytes` |
| `02_bca_protein_assay` | `46 frames` | `666,018 bytes` |
| `03_cck8_timecourse` | `33 frames` | `419,056 bytes` |
| `04_western_blot` | `30 frames` | `390,539 bytes` |
| `05_biofilm_dual_branch` | `46 frames` | `757,305 bytes` |

### 4.3 最终代码验证结果与硬件门禁现状（Honest Scope）

- **全量检查均在最终代码编辑后实跑退出码 `0`**：
  - `python scripts/ci/check_ui_hygiene.py`（活跃包 `0` 违规）与 `python scripts/sdk/check.py`（`21` 模块 / `sdk 2.0.0`）
  - `go vet ./...`、`go build ./...`、`go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4 vet ./...`、`go build -tags=mygo_noinspector -o .../asterlab-desktop.exe .`
  - 6 个核心包测试全部通过：`asterdoc 4.005s`、`asterviz 0.418s`、`manuscript 0.423s`、`labsticker 0.438s`、`storybook 0.620s`、`shell 1.653s`
  - 根包门禁全套通过（`10.663s`）：含新增 `TestManuscriptContentFidelityTimepointsAndFallbacks`、`TestSEPStressManuscript_ComplexScaleAndPerf`（`compose_ms=12.97`, `initial_render_ms=58.83`, `idle_delta_frames=0`, `idle_delta_painted=0`, `headless_scroll_p95_ms=2.74`, `heap_alloc_mb_delta=1.02`）、`TestSEPUnassistedAuthoring_BlankToManuscriptPBS`（`frictions: none`）及 `TestSEPUnassistedAuthoring_InteractiveDensityAndOperateRoundTrip`
- **`SEH-13` Windows / 移动端物理硬件门禁（如实标注未闭合边界）**：
  - 本机已确认具备物理 GPU（`NVIDIA GeForce RTX 5060 Laptop GPU` + `Intel(R) Arc(TM) 140T GPU`）并成功编译发布版 `asterlab-desktop.exe`；启动试运行时，因用户自 09:10 起已运行的 `D:\programs\AsterLab\mygo-run.exe`（`PID 38980`）持有单实例互斥锁，`asterlab-desktop.exe` 按 `RequestSingleInstanceLock()` 预期退让退出（无崩溃日志），未在破坏用户现存进程的前提下强行接管窗口。
  - **结论**：桌面 GPU 真实交互窗口实录（关闭既有 `mygo-run.exe` 后的 IME 中文连续输入与真实交换链帧耗时）及物理 Android/iOS 真机触控验收（本机未连接移动端设备）仍保持为 **`SEH-13` 发布阻塞项**。
