# [XC-2026-007] 结构化可执行科学图块 vs 原生矢量 Mermaid 的功能边界、互转协议与非定量隔离红线

- **状态**：`Audited · Needs User Decisions`（横切交叉机制 RFC · 依据 `WORKFLOW_AND_RELEASE.md` §1.5 交叉拆分规则独立建档）
- **模板类型**：横切架构、语义边界与安全隔离协议（`XC-RFC`）
- **横跨四域与归属模块**：
  1. **原生矢量 Mermaid 域（`FS-2026-003`）**：`AsterCore/mermaid/{engine.go, types.go, flowchart.go, sugiyama.go, svg.go, ...}` + `AsterCore/vizui/mermaidview/`（待接入） + `AsterLab/prototypes/mygo-run/internal/asterdoc/mermaid_block.go`（待接入）
  2. **结构化科学图块域（`FS-2026-005E`）**：`AsterCore/asterdoc/{workflow_dag.go, qc_gate.go, wave6_structures.go}` + `AsterCore/vizui/{workflow_dag_block.go, qc_gate_block.go, wave6_blocks.go}` + `AsterLab/prototypes/mygo-run/internal/asterdoc/{widget_figure.go, wave5_editors.go, wave6_editors.go}`
  3. **`SciGraph` 语义事实提取域**：`AsterCore/asterdoc/scigraph.go` + `AsterCore/asterviz/capabilities_wave{5,6}.go`
  4. **`AsterNous` 智能体图表生成路由域**：`AsterNous/pkg/aci/tools.go:583` + `AsterNous/pkg/runtime/{help_cards.go:310-383, workspace.go:246}`
- **双向关联 RFC（禁止在关联 RFC 内重复定义本协议）**：
  - [`FS-2026-003`](FS-2026-003-mermaid-native-engine.md)（纯 Go 原生 GPU 矢量 Mermaid 渲染引擎 `AsterGraph`）
  - [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学组件底座生命周期与防震荡拖拽）
  - [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`workflow_dag`、`qc_gate`、`multilayer_stack`、`conceptual_schematic` 组件族规范）
  - [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（定量曲线/热图/二维物理标尺画布 `quantitative_canvas` — 明确与非定量图块的定量红线分野）
  - [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 态仅消费结构化可执行图块，绝不执行 Mermaid）
  - [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（内嵌图形画布/灯箱与外层编辑器的指针手势仲裁）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "已完成结构化图块与 Mermaid 四象限边界深审；待拍板布局内核复用与 flowchart 升格规则。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-XC07-1"
    question: "workflow_dag / qc_gate 拓扑画布是否复用 Mermaid 布局内核？"
    options:
      - "推荐：共享无头 Sugiyama 布局内核，纯 .md YAML 仍为唯一真源"
      - "独立维护两套布局引擎"
  - id: "D-XC07-2"
    question: "是否支持从 Mermaid flowchart 一键升格为可执行 workflow_dag？"
    options:
      - "推荐：支持显式预览确认升格（零静默猜测）"
      - "仅支持单向导出为 Mermaid"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 四象限选型树与单/双向互转协议** | `[~]` 已深审待拍板 | 明确人类与 `AsterNous` 何时用 Mermaid vs 4 类结构化图块；定义无损导出与受控升格规则 | 2026-12-29 |
| **中环 · 事实隔离防火墙与 SVG 安全契约** | `8/8` 已深审 | `SciGraph` `NonQuantitative` 硬隔离 + 显式 `role: conceptual_schematic` + 纯 Go `SanitizeSVG` 白名单防 XSS/XXE | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | `ToMermaid` 导出单测 + 受控升格零猜测单测 + `SciGraph` 非定量隔离断言 + `FuzzSanitizeSVG` 安全回归 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 同一实验文档并排展示 `workflow_dag` 2D 拓扑、导出 Mermaid、`multilayer_stack` 截面与 `conceptual_schematic` 在 4 主题 `@2x` 审验 | — |

---

## 0.5 为什么必须独立拆分 + 现有代码缺口审计 & 待拍板设计决策

### A. 为什么必须独立拆分出 `XC-2026-007`？
本议题同时命中「交叉功能自动独立拆分规则」全部三条红线：
1. **横跨 4 个独立研发域**：同时约束 `FS-2026-003`（Mermaid 原生引擎）、`FS-2026-005E`（4 类结构化科学图块）、`SciGraph`（文档语义事实源抽取）与 `AsterNous`（AI 绘图/写作工具路由）。若散落写在 `003` 或 `005E` 中，必然导致两头口径打架。
2. **存在高频用户与 AI 选型冲突**：面对“画一个样本分流后的 WB/qPCR 流程”、“画一个 RNA 质控决策树”、“画一个涂层截面示意图”这类需求，如果缺乏硬性四象限边界，用户或 AI 会把**需要 Run 态校验与止损的实验逻辑**退化成静态 ```` ```mermaid ````（失去环路阻断与下游锁定），或者把**仅作概念讲解的 Mermaid / Schematic 图**当成定量测量依据（违反铁律 3 零伪造）。
3. **拥有独立完整的互转协议与安全状态机**：单向导出、受控升格、非定量事实源防火墙与纯 Go SVG 安全白名单净化是独立的系统级协议，必须单点权威定义、四域共同消费。

### B. 现有代码实查缺口清单（全部定位至精确 `file.go:line`）

| 编号 | 严重度 | 现状与实查代码根因 | 影响域 |
|---|---|---|---|
| **G-XC07-1** | `P0 · 渲染与安全双缺口` | **`conceptual_schematic` 零 SVG 渲染且全仓零 SVG 净化**：① `AsterLab/.../asterdoc/widget_figure.go:170-173` 截胡 `IsSchematicFigure(data)` 至 `wave6_editors.go:403-414` → `AsterCore/vizui/wave6_blocks.go:801-812`，只画了 1 行徽章而完全不画 `st.Model.SVG`；② `AsterCore/asterdoc/wave6_structures.go:313-316` 与 `widget_figure.go:1195-1202`（`cachedSVG`）均无任何 SVG 安全白名单过滤，直接放行 `<script>`、`on*`、`<foreignObject>`、`javascript:`、`<!ENTITY>`；③ 对比 `AsterCore/mermaid/svg.go`（`TestMermaid_SecurityAndErrorHandling` 已验证 XSS 安全），同仓两套 SVG 产线安全水位严重割裂。 | `005E` · 导出 · 安全 |
| **G-XC07-2** | `P0 · 脆弱子串劫持与事实源未隔离` | **`IsSchematicFigure` 仅靠 `caption` 子串匹配且 `SciGraph` 无非定量防火墙**：① `wave6_structures.go:289-297` 用 `strings.Contains(caption, "Schematic")` 判定概念示意图，会误把带实拍照片的普通 `figure@1` 劫持成只读占位条；② `AsterCore/asterdoc/scigraph.go` 未对 `conceptual_schematic`、```` ```mermaid ```` 与 ```` ```svg ```` 打标 `FactIsolation = NonQuantitative`，存在下游解析或 AI 误把示意图内文字数值当实测事实引用的风险。 | `SciGraph` · `005E` · `AsterNous` |
| **G-XC07-3** | `P1 · Mermaid 引擎已就绪但编辑器/互转未接通` | **`AsterCore/mermaid` 12 类图内核已落地但与 `005E` 零互通**：实查 `AsterCore/mermaid/{engine.go, flowchart.go, sugiyama.go, svg.go, ...}` 已完整实现纯 Go 编译、Sugiyama 布局与安全 SVG 导出，但 `AsterCore/vizui/mermaidview/` 与 `AsterLab/.../asterdoc/mermaid_block.go` 尚未落地；同时 `workflow_dag.go` 与 `qc_gate.go` 缺少 `ToMermaid()` 导出函数，导致 `workflow_dag` 在 UI 仍被压扁为一维 `StepRail`（`vizui/workflow_dag_block.go:83-118`）。 | `003` · `005E` |
| **G-XC07-4** | `P1 · AsterNous 图表生成路由未对齐四象限` | **`AsterNous` 提示词与工具描述存在生成歧义**：`AsterNous/pkg/aci/tools.go:583` 列出 `workflow_dag` / `qc_gate` / `multilayer_stack` / `conceptual_schematic`，而 `AsterNous/pkg/runtime/help_cards.go:310-320` 与 `workspace.go:246` 鼓励直接输出 ```` ```svg ````，未明确说明：① 何时必须输出可执行的 `workflow_dag`/`qc_gate`/`multilayer_stack` 块；② 何时输出 ```` ```mermaid ````（静态关系图）；③ 严禁使用 Mermaid `xychart-beta`/`pie` 冒充定量统计拟合或实测数据表。 | `AsterNous` · `003` · `005E` |

### C. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC07-1** | **`workflow_dag` / `qc_gate` 的 2D 拓扑画布是否复用 `AsterCore/mermaid` 的 Sugiyama 布局求解器？** | **A（推荐）· 共享底层 `AsterCore/mermaid` 布局内核（导出 `SceneGraph` 供 `vizui` 渲染）**：`workflow_dag` 与 `qc_gate` 仍以结构化纯 `.md` YAML 为唯一事实源，渲染 2D 矢量图时经 `ToSceneGraph()` 直接复用 `AsterCore/mermaid` 的 Sugiyama 分层避障算法与三次贝塞尔边，并叠加关键路径高亮与点击交互；代码零重复、性能 `<50 µs`。<br>**B · 在 `vizui` 单独重造一套简化 DAG 布局器**。 | **推荐 A**：符合铁律 4（单一权威内核），天然支持任意复杂多分支 Fork/Join 与暗/浅主题 0ms 变色。 |
| **D-XC07-2** | **是否支持从 ```` ```mermaid ```` (`flowchart`) 一键「升格（Promote）」为可执行 `workflow_dag` / `qc_gate`？** | **A（推荐）· 支持「显式预览升格」（零静默猜测）**：在标准 Mermaid `flowchart` 右键菜单提供 `转为可执行流程拓扑 (DAG)…`；解析节点与有向边后弹出克制预览确认面板——**对所有 Mermaid 未声明的字段（如 `duration_min`、`transfer_ref`、`abort_on_fail`）显式留空/标待填并由用户确认，绝不静默伪造默认时长或默认止损**；若含环路则当场红标提示拆环。<br>**B · 严格单向（只允许结构化块导出 Mermaid，禁止反向升格）**。 | **推荐 A**：打通“先用 Mermaid 快速头脑风暴草图 → 成熟后一键升格为可进 Run 执行的严谨实验流程”的高频科研路径，同时零猜测守住科学红线。 |
| **D-XC07-3** | **`conceptual_schematic` 导出 PDF / 论文附图时，非定量印记如何处理？** | **A（推荐）· 编辑器内永久不可关闭；导出时默认保留于图注与 SVG `<metadata>`，允许用户显式勾选「出版洁净图面（仅移至图注，保留 `<metadata>` 溯源）」**：既防科研工作区误读为定量证据，又不阻碍论文投稿图面美观。<br>**B · 导出图面也强制硬烧录可见横幅水印**。 | **推荐 A**：兼顾内部数据诚信防线与学术出版配图需求。 |
| **D-XC07-4** | **`AsterNous` 聊天回复 vs 写入实验 `.md` 笔记时的默认制图策略** | **A（推荐）· 按载体与可执行性分流**：① 聊天临时解释概念/论文机理/软件架构 → 优先 ```` ```mermaid ````（快速矢量、零污染库）或安全 ```` ```svg ````；② 写入实验 `.md` 且涉及真实分支操作/质控止损/层厚约束 → **强制生成 `workflow_dag` / `qc_gate` / `multilayer_stack` 结构化块**；③ 写入实验 `.md` 的自由机理/器皿示意图 → 生成 `conceptual_schematic`（带非定量印记）；④ **任何场景均严禁用 Mermaid `xychart-beta` 替代 `standard_curve` / `dose_response` / `group_compare` 定量分析**。<br>**B · 一律优先生成 Mermaid，仅用户点名时生成科学块**。 | **推荐 A**：从 AI 源头守住“结构化可执行 vs 静态示意”的清晰心智，避免 AI 把关键 QC 门控画成死图。 |

---

## 1. 四象限核心决策树（人类用户 & AsterNous AI 统一选型协议）

### 1.1 二维四象限定位表

| | **静态表达 / 说明沟通（不进 Run 执行状态机）** | **可执行 / 受审计状态机（进 Run 预检、锁步、实测与偏差审计）** |
|---|---|---|
| **非定量 · 概念/关系表达** | **象限 I · 自由静态说明图**<br>• **原生 Mermaid（`FS-2026-003`）**：标准流程图、时序图、状态机、思维导图、类图/ER 图、论文思路草图<br>• **`conceptual_schematic`（`FS-2026-005E`）**：自由机制通路、分子作用、实验装置/器皿结构等 Mermaid 无法表达的任意安全矢量 SVG（**强制非定量印记**） | **象限 II · 可执行逻辑与门控拓扑**<br>• **`workflow_dag`（`FS-2026-005E`）**：多分支并行实验拓扑（Fork/Join、Kahn 环路硬阻断、关键路径耗时、前置顺序锁、绑定 `TransferRef` 分装）<br>• **`qc_gate`（`FS-2026-005E`）**：If/Else 质控决策树（显式阈值条件、`AbortOnFail` 止损并锁定下游 `DependentOperationIDs`、记入 Run 偏差审计） |
| **定量 · 物理约束/测量事实源** | **象限 III · 只读定量出版参考（由定量引擎派生）**<br>• 任何定量图表都必须由结构化数据块计算产出；**禁止**手写 Mermaid `xychart-beta` / `pie` 或 `conceptual_schematic` 冒充真实定量结果 | **象限 IV · 定量物理结构与测量画布**<br>• **`multilayer_stack`（`FS-2026-005E`）**：涂层/组织/梯度多层截面（`µm` 真实厚度、基底层隔离、功能层总厚硬约束、Run 态逐层实测与 `Δ`）<br>• **定量家族（`FS-2026-005D`）**：`quantitative_canvas`（1:1 `mm/µm` 校准标尺）、`standard_curve`（4PL/加权拟合）、`dose_response`、`group_compare` |

### 1.2 统一选型决策树（人类 & AsterNous 共用）

```mermaid
flowchart TD
    Start["用户或 AI 需要插入一张图"] --> Q1{"是否包含物理定量尺寸<br/>统计拟合或厚度约束?"}
    Q1 -- "是 (定量事实源)" --> Q2{"属于哪类物理定量模型?"}
    Q2 -- "多层材料/组织厚度 µm 约束" --> MS["multilayer_stack<br/>(FS-2026-005E)"]
    Q2 -- "二维 1:1 比例尺测距 / 曲线拟合" --> QD["quantitative_canvas / standard_curve<br/>(FS-2026-005D · 严禁用 Mermaid 冒充)"]
    Q1 -- "否 (逻辑流程或概念示意)" --> Q3{"是否需要进 Run 态执行<br/>拓扑校验/关键路径/QC 止损锁?"}
    Q3 -- "是 (可执行状态机)" --> Q4{"核心语义是并行步骤拓扑<br/>还是 If/Else 质控止损?"}
    Q4 -- "多分支 Fork/Join + 关键路径" --> DAG["workflow_dag<br/>(FS-2026-005E)"]
    Q4 -- "If/Else 阈值放行与失败止损" --> QC["qc_gate<br/>(FS-2026-005E)"]
    Q3 -- "否 (纯静态视觉说明)" --> Q5{"是否适合节点连线/时序/思维导图<br/>等标准文本图语法?"}
    Q5 -- "是" --> MM["原生 Mermaid<br/>(FS-2026-003 · NonQuantitative)"]
    Q5 -- "否 (分子通路/器皿装置等自由矢量)" --> CS["conceptual_schematic<br/>(FS-2026-005E · 强制净化 SVG + 非定量印记)"]
```

### 1.3 五大组件硬边界对照速查表

| 维度 | ` ```mermaid ` (`003`) | `workflow_dag` (`005E`) | `qc_gate` (`005E`) | `multilayer_stack` (`005E`) | `conceptual_schematic` (`005E`) |
|---|---|---|---|---|---|
| **纯 `.md` 载体** | ```` ```mermaid ```` | ```` ```asterlab `subflow@1` ```` | ```` ```asterlab `checklist@1` ```` | ```` ```asterlab `data_table@1` ```` | ```` ```asterlab `figure@1` ```` |
| **进入 `SciGraph` 定量事实源？** | **否**（`NonQuantitative`） | 是（流程拓扑与耗时） | 是（质控门控与依赖） | 是（物理层厚约束） | **否**（`NonQuantitative`） |
| **参与 Run 态预检与执行锁？** | **否**（纯只读插图） | **是**（环路硬阻断 + 前置锁） | **是**（失败锁下游 + 止损审计） | **是**（总厚硬阻断 + 逐层实测） | **否**（Run 态仅只读参考） |
| **允许自由环路 / 任意形状？** | 允许（Mermaid 语法任意画） | **严禁环路**（Kahn 硬阻断） | 严格 If/Else 规则列表 | 严格自上而下有序层栈 | 允许任意安全白名单 SVG |
| **渲染内核** | `AsterCore/mermaid` → `vizui/mermaidview` | 2D 拓扑复用 `mermaid` 布局核 + `vizui` 编辑行 | `vizui/qc_gate_block.go` | `vizui` 纵向比例截面 + 层表 | 净化 `SanitizeSVG` + `ui.ParseSVG` + 灯箱 |

---

## 2. 单向 / 受控双向互转协议（无损投影 vs 显式升格）

### 2.1 Go 权威互转接口契约（`AsterCore/asterdoc/diagram_bridge.go`）

```go
package asterdoc

// ExportWorkflowDAGToMermaid 将可执行 DAG 无损投影为标准 Mermaid flowchart LR 源码（只读视图/导出用）。
// 节点样式自动标注关键路径、分支 subgraph 与完成状态，并在首行写入溯源注释 `%% exported-from: workflow_dag:<id>`。
func ExportWorkflowDAGToMermaid(m WorkflowDAGModel) string

// ExportQCGateToMermaid 将 If/Else QC 门控规则无损投影为标准 Mermaid flowchart TD 菱形决策树。
func ExportQCGateToMermaid(m QCGateModel) string

// ExportMultilayerStackToSVG 将多层截面导出为带 µm 标尺与基底斜纹的纯安全矢量 SVG（出版/分享用）。
func ExportMultilayerStackToSVG(m MultilayerStackModel) string

// PromotePreview 保存从标准 Mermaid flowchart 升格为可执行 DAG 时的结构化草稿与显式缺失字段清单。
// 铁律：严禁对 Mermaid 缺失的 DurationMin / TransferRef / AbortOnFail 静默填猜测值！
type MermaidPromotePreview struct {
    CandidateDAG   WorkflowDAGModel
    DetectedCycles [][]string // 非空时阻止直接升格并标出成环节点
    MissingFields  []string   // 明确告知用户需补填的科学参数（如各节点预计时长）
}

// PreviewPromoteMermaidToWorkflowDAG 解析 Mermaid flowchart AST 产出受控升格预览（纯函数，不改文档）。
func PreviewPromoteMermaidToWorkflowDAG(mermaidSrc string) (MermaidPromotePreview, error)
```

### 2.2 互转不可违背的 4 条红线
1. **导出永远只读、不替代真源**：从 `workflow_dag` / `qc_gate` 导出的 Mermaid 源码仅用于复制到剪贴板、粘贴到论文/PPT、或作为独立静态插图；修改导出后的 Mermaid **绝不反向修改**原结构化科学块。
2. **禁止隐式降级**：用户右键/编辑可执行 `workflow_dag` / `qc_gate` / `multilayer_stack` 时，系统绝不静默将其降级替换为不可执行的 ```` ```mermaid ```` 或 `conceptual_schematic`。
3. **禁止静默升格猜测**：从 Mermaid `flowchart` 升格为 `workflow_dag` 时（`D-XC07-2`），仅提取明确声明的节点标题与有向边；`DurationMin` 保持 `0`（待用户显式确认）、`TransferRef` 留空，且必须经确认预览弹窗由用户点击「确认升格（替换 / 保留原图并在下方新建）」后才原子写回 `.md`。
4. **严禁 Mermaid 冒充可执行状态机或定量读数**：Run 引擎（[`FS-2026-009`](FS-2026-009-run-mode-and-review.md)）与 `SciGraph` 永远忽略 ```` ```mermaid ```` 块内的任何文本、箭头或数字，绝不把 Mermaid `gantt`/`xychart-beta` 当作实验日程计时器或标准曲线数据源。

---

## 3. 非定量隔离红线（`NonQuantitative` 防火墙）与 SVG 零脚本安全契约

### 3.1 `SciGraph` 非定量事实隔离防火墙
在 `AsterCore/asterdoc/scigraph.go` 中引入显式隔离标记：
```go
type FactIsolationLevel uint8
const (
    FactQuantitative    FactIsolationLevel = iota // 结构化科学计算/孔板/读数/多层厚度等真实实验事实
    FactProcedural                                // 步骤/DAG/QC 门控/日程等可执行流程事实
    FactNonQuantitative                           // conceptual_schematic、```mermaid、```svg 强制隔离区
)
```
- **硬规则 1（解析期隔离）**：`BuildSciGraph` 扫描到 `role == "conceptual_schematic"` / `IsSchematicFigure(data)`、```` ```mermaid ````、```` ```svg ```` 时，强制将其标为 `FactNonQuantitative`，跳过所有正则浓度/样本量 `n`/体积/时间实体抽取，**零污染 `UpstreamReagents`、`UpstreamGroups` 与 `ProjectSchedule`**。
- **硬规则 2（Run 态隔离）**：`FactNonQuantitative` 块在 Run 态永不生成可勾选/可确认的 `RunOperationRecord`，不计入实验完工率，不可作为实测证据签名归档。
- **硬规则 3（AsterNous AI 隔离）**：`read("doc://...")` 返回给 `AsterNous` 的结构化上下文中，对所有 `conceptual_schematic` 与 `mermaid` 块显式附带 `[NON-QUANTITATIVE ILLUSTRATION: DO NOT CITE AS MEASURED DATA]` 元标记，从协议层杜绝 AI 把示意图里画的 `"50 µm"` 或 `"n=6"` 误引用为实验实测值。

### 3.2 `conceptual_schematic` 显式 Schema 标识（修复脆弱子串劫持）
- **权威识别顺序（替换 `wave6_structures.go:289-297`）**：
  1. 若 `data["role"] == "conceptual_schematic"` 或 `data["non_quantitative"] == true` → 返回 `true`；
  2. 若 `data["role"] != ""`（如 `"evidence"` / `"photo"`）或 `strings.TrimSpace(textValue(data, "src")) != ""` → 返回 `false`（**彻底杜绝实拍图因图注写了 `"Schematic"` 被误劫持**）；
  3. 仅作为历史 `.md` 兼容兜底：无 `src` 且 `caption` 含 `SchematicNonQuantitativeBanner`（或 `"概念示意"`）时返回 `true`。
- **不可移除非定量印记**：编辑器与阅读态顶部恒显中性克制徽章 `概念示意 · 非定量`（`tok.TextMuted` + 极淡边框，符合铁律 8 零花哨红绿横幅）；`ToBlockMap` 自动补全 `role: "conceptual_schematic"`、`non_quantitative: true` 与标准 `caption`。

### 3.3 纯 Go SVG 零脚本白名单安全净化器（`AsterCore/asterdoc/svg_sanitize.go`）

> 统一收口 `conceptual_schematic`、`figure@1` 内嵌 SVG、拖入 `.svg` 文件与 `AsterNous` 输出的 ```` ```svg ````，与 `AsterCore/mermaid/svg.go` 达到同等最高安全水位。

```go
// SVGSanitizeLimits 防止 DoS、XML 实体炸弹与超大卡死渲染器
const (
    MaxSVGBytes    = 512 * 1024 // 512 KiB
    MaxSVGElements = 2000       // 最大 XML 元素节点数
    MaxSVGDepth    = 32         // 最大嵌套层级
)

// SanitizeSVG 使用 Go 标准库 encoding/xml 流式白名单重写 SVG，永不信任正则黑名单！
// 返回净化后的安全 SVG、被剥离项清单（供右上角轻提示诚实告知用户）及致命解析错误。
func SanitizeSVG(raw string) (clean string, stripped []string, err error)
```

**白名单与硬拒清单**：
1. **允许元素（纯几何与文字）**：`svg`, `g`, `defs`, `title`, `desc`, `metadata`, `rect`, `circle`, `ellipse`, `line`, `polyline`, `polygon`, `path`, `text`, `tspan`, `linearGradient`, `radialGradient`, `stop`, `clipPath`, `mask`, `marker`, `pattern`, `symbol`, `use`（仅限同文档 `#id` 片段引用）。
2. **硬剥离危险元素**：`script`, `foreignObject`, `iframe`, `object`, `embed`, `applet`, `audio`, `video`, `animate`, `set`, `animateTransform`, `handler`, `style`（防 CSS `url(http://...)` 外泄，或仅允许纯安全色值内联属性）。
3. **硬剥离危险属性与协议**：
   - 所有 `on*` 事件处理器属性（大小写不敏感：`onload`, `onerror`, `onclick`, `onmouseover` 等）；
   - 所有含 `javascript:`、`vbscript:`、`data:text/html`、`data:image/svg+xml` 的属性值；
   - 所有指向外部地址的 `href` / `xlink:href`（`http://`, `https://`, `file://`, `//`）——仅放行 `#local-id`；
   - 任何 XML `<!DOCTYPE ...>` / `<!ENTITY ...>` 声明（使用 `xml.Decoder` 禁用实体扩展，彻底杜绝 XXE 与 Billion Laughs 内存炸弹）。
4. **透明诚实反馈**：若 `len(stripped) > 0`，不静默吞掉、不崩溃，保留安全几何图形渲染并在右上角弹出单行纸面轻提示：「已自动移除 SVG 中的 N 项不安全标签/属性（脚本或外部引用）」。

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 非定量防火墙 | `SCI-004.1`, `SCI-004.2` | 定量曲线/4PL/误差棒/统计显著性/孔板热图/凝胶泳道必须走可执行结构化科学块（`FS-2026-005A–F`）；Mermaid 严格限定于定性流程、结构与示意，禁止伪装为定量结果 |
| 无损边界与 SVG 安全 | `SCI-005.2`, `SCI-005.3` | 受控互转不得静默丢失实测数据点或误差参数；所有 Mermaid SVG 导出经过双保险 XML/URL 白名单净化 |

---

## 4. 八维契约与六轴组合交叉矩阵（本 XC-RFC 必签表）

### 4.1 横向兄弟清扫表
| 涉及位置 | 同步清扫项 | 状态 |
|---|---|---|
| `AsterLab/.../asterdoc/widget_figure.go:262,572,969,1195-1202` | 所有内嵌 SVG 写入与 `cachedSVG` 解析路径统一接入 `coreasterdoc.SanitizeSVG` | `[ ]` 待实施 |
| `AsterCore/asterdoc/wave6_structures.go:289-325` | 升级 `IsSchematicFigure` 为显式 `role` 优先判据，`ToBlockMap` 强制调 `SanitizeSVG` | `[ ]` 待实施 |
| `AsterCore/asterdoc/scigraph.go` | 为 `conceptual_schematic` / ```` ```mermaid ```` / ```` ```svg ```` 补全 `FactNonQuantitative` 防火墙 | `[ ]` 待实施 |
| `AsterCore/vizui/workflow_dag_block.go` & `qc_gate_block.go` | 接入 `Export*ToMermaid` 右键菜单与 2D `SceneGraph` 布局复用（按 `D-XC07-1`） | `[ ]` 待实施 |
| `AsterNous/pkg/runtime/{help_cards.go, workspace.go}` & `pkg/aci/tools.go` | 写入 §1.1 四象限图表选型路由规范，禁止用 Mermaid `xychart-beta` 冒充定量分析 | `[ ]` 待实施 |

### 4.2 六轴组合交叉矩阵

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/AI 生成路径**（`/`、底部 `+`、`AsterNous` 聊天与文档写回） | 聊天与笔记严格按 §1.2 四象限选型；AI 写文档分支/质控必用 `workflow_dag`/`qc_gate`，自由示意图必带 `role: conceptual_schematic` 与非定量印记 | `TestXC007_DiagramSelectionRoutingMatrix` |
| **2. × 互转与高度差拖拽**（导出 Mermaid / 预览升格 / 跨块拖选） | 导出 Mermaid 不改动原结构化块；受控升格预览不猜测时长并支持原子 `Ctrl+Z`；升格前后跨块拖拽遵循 `FS-2026-005` 零闪烁与 `XC-2026-005` 手势仲裁 | `TestXC007_ExportAndControlledPromoteRoundTrip` |
| **3. × 恶意 SVG 输入 × IME × 自回声** | 在 `conceptual_schematic` / `figure@1` 源码编辑器键入中文或粘贴含 `<script>`/`onload`/`<!ENTITY>`/`http://` 的 SVG，0 次崩溃、100% 剥离危险载荷、焦点与原安全图形完整保留 | `TestXC007_SVGSanitizerSecurityAndFuzz` |
| **4. × `SciGraph` 与 Run 态边界** | 在 `conceptual_schematic` 或 ```` ```mermaid ```` 内写入 `"PBS 10 mM"` / `"500 µL"` / `"n=6"`，断言 `SciGraph` 提取 0 条试剂/分组事实、Run 预检 0 条操作生成 | `TestXC007_NonQuantitativeFactFirewall` |
| **5. × 导出与外部兼容**（PDF / HTML / 复制 SVG / Obsidian 离线打开） | 导出的 Mermaid SVG 与净化后 Schematic SVG 均可通过标准 XML 解析器且零脚本；普通 `.md` 在外部 Obsidian 中保留标准 ```` ```mermaid ```` 与可读 YAML 图块 | `TestXC007_ExportCleanXMLAndObsidianCompat` |
| **6. × 4 视口 × 4 主题**（`3.2K / 1440 / 960 / 402` × 浅/暖/深/OLED） | 同一文档内 Mermaid 矢量图、`workflow_dag` 2D 拓扑、`multilayer_stack` 截面与 `conceptual_schematic` 视觉调色板同源协调，暗色/OLED 下无白底刺眼与 `currentColor` 不可见 | `TestXC007_UnifiedThemesAnd4Viewports` |

---

## 5. 双向互链与责任边界总表（零重复定义）

| 关联 RFC | 权威职责归属 | 本 `XC-2026-007` 提供的跨界契约 |
|---|---|---|
| [`FS-2026-003`](FS-2026-003-mermaid-native-engine.md) | 纯 Go 原生 Mermaid 12 类图解析、Sugiyama 布局、`SceneGraph` 与 `vizui/mermaidview` 渲染 | 四象限选型边界 + `Export*ToMermaid` / `PreviewPromoteMermaidToWorkflowDAG` 互转接口 + `FactNonQuantitative` 隔离 |
| [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | 7 类流程/热循环/结构图组件的完整字段、编辑 UI、科学守卫与 Run 态执行 | 4 类图块与 Mermaid 的边界划分 + `conceptual_schematic` 显式 `role` 判据 + `SanitizeSVG` 安全白名单 |
| [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | 定量二维物理标尺画布、标准曲线拟合与统计图 | 划清“定量曲线/测距”vs“非定量 Mermaid `xychart-beta` / `conceptual_schematic`”的硬红线 |
| [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | Run 执行态冻结、实测、偏差与复盘 | 保证只有 `FactProcedural`/`FactQuantitative` 图块进 Run，彻底屏蔽 Mermaid 与 Schematic 伪装为可执行操作 |
| [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) | 块内画布指针手势 vs 外层编辑器文本拖选仲裁 | 约束 2D DAG 画布、Mermaid 悬停高亮与 Schematic 灯箱共享同一手势仲裁状态机 |

---

## 6. 内环 L1+L2 验收门禁 & PDCA 进化台账

### 6.1 验收门禁
- [ ] **L1 · 互转与防火墙单测**：`TestXC007_*` 6 项测试全绿（`go test -race`），覆盖 `ExportWorkflowDAGToMermaid`、`ExportQCGateToMermaid`、`PreviewPromoteMermaidToWorkflowDAG`（含环路拦截与零猜测缺失字段清单）、`SciGraph` 非定量隔离断言。
- [ ] **L1 · 安全白名单与 Fuzz**：`FuzzSanitizeSVG` + OWASP SVG XSS/XXE/SSRF 攻击语料集 100% 拦截通过，零 panic，单次净化 P95 `< 200 µs`。
- [ ] **L1 · 静态门禁**：`check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 0 违规。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：同一实验笔记内并排渲染 `workflow_dag`（2D 拓扑）+ 导出 ```` ```mermaid ```` + `qc_gate` + `multilayer_stack` + `conceptual_schematic`，在 4 主题 × 4 视口 `@2x` 截图审验视觉统一性与非定量印记清晰度。

### 6.2 PDCA 进化台账
| 日期 / 版本 | 发现来源 | 根因 | 受益兄弟模块 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 交叉架构深审 | ① `conceptual_schematic` 完全不画 SVG 且全仓无 SVG 安全净化；② `IsSchematicFigure` 靠 `caption` 子串误劫持实拍图；③ `workflow_dag`/`qc_gate` 与 `AsterCore/mermaid` 零互通；④ `AsterNous` 缺少结构化图块 vs Mermaid/SVG 选型边界 | `003`（Mermaid）、`005E`（科学图块）、`SciGraph` 与 `AsterNous` 分头演化，缺少统一跨界协议与纯 Go SVG 净化层 | `003` / `005D` / `005E` / `009` / `023` / `widget_figure.go` | 待落 `TestXC007_*` + `FuzzSanitizeSVG` | 本 `XC-2026-007` 独立成篇并双向互链 |
