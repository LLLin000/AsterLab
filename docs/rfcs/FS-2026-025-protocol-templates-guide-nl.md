# [FS-2026-025] Protocol 模板库、自然语言语义路由（ONNX `nlengine`）、交互式实验指引（`labguide`）与工作流树（`workflow` / `workflowtree`）

- **状态**：`Partially Implemented (W3 protocol.go Token & Label Cleanup L1 Verified) · M2 Pending`（Wave 3 已修复 `internal/protocol/protocol.go` 裸 `style.Palette.TextMuted` 为 `theme.GetTokens` 并清理 `Run %s · revision %d` 工程术语；三工作流模型收敛/非 Win ORT 与 D-025-1..4 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/protocol/{protocol.go, view.go, document.go, document_view.go, archive.go, markdown_theme.go}`
  - `AsterLab/prototypes/mygo-run/internal/labguide/{annotations.go, chem_properties.go, hazards.go, inline_dilution.go, materials.go}`
  - `AsterLab/prototypes/mygo-run/internal/nlengine/{engine.go, manifest.go, ort_discovery.go, ort_windows.go, ort_other.go, semantic_assist.go, wordpiece.go}`
  - `AsterLab/prototypes/mygo-run/internal/workflowtree/{design.go, tree.go}`
  - `AsterLab/prototypes/mygo-run/internal/workflow/{model.go, view.go}`
  - `AsterCore/asterdoc/workflow_dag.go` + `AsterLab/prototypes/mygo-run/protocol_page.go`
- **关联横切与业务 RFC**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（模板实例化与行内配液写回 `.md`） · [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（步骤定时联动） · [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（试剂属性与安全危害提示联动 `@试剂`） · [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)（`workflow_dag` 结构化流程与 Mermaid 边界） · [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（版本切换/指引横幅/Esc 退栈） · [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（冻结版本状态语义） · [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) · [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) · [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) · [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) · [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) · [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md)

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "模板页主题令牌与文案清理已过 L1；待拍板三套工作流模型真源收敛及跨平台离线语义路由。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-025-1"
    question: "三套工作流模型（workflow / workflowtree / workflow_dag）的单一真源？"
    options:
      - "推荐：以 workflow_dag + <step> 为持久化唯一真源，workflowtree 仅作冻结投影"
      - "维持现有三套并行模型"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 模板 / NL / 指引 / 流程树闭环** | `[~]` W3 局部落地 | **已做（Wave 3）**：`internal/protocol/protocol.go` 替换裸 `style.Palette.TextMuted` 为 `theme.GetTokens(c.Theme()).TextMuted`，并清理 `Run %s · revision %d` / `Design revision %d` 为克制中文标签（`已冻结 · 执行快照` / `草稿预览` / `未解析`）。**待做（M2）**：工作流三模型收敛、非 Win ORT、`archive.go` 委托与 D-025-1..4 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 6 项真代码缺口（`protocol.go` 裸调 `style.Palette` 与工程术语已修；三套工作流模型分裂、非 Win ORT 不可用、重复归档器待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 `protocol` 已通过 | `internal/protocol/protocol_test.go`（`TestRenderVersionsListsSummariesWithoutRawIDs` / `TestRenderProtocolStateVocabulary`）`-race` 全绿；`check_ui_hygiene.py` 0 违规 | 2026-12-30 |
| **内环 · L2 像素上限** | `[~]` 自动化截图已过 · 待 3.2K 人工签收 | Gate 7 `@2x` 导出 `evidence-protocol.png`；4 视口 × 4 主题模板预览/危害提示条/工作流画布手动 3.2K 审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策

### 1.1 现状已实现 vs 开环缺口逐项审计（精确源码位置）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **工作流模型三套分裂** | `internal/workflow/model.go:156` (`Editor` 含节点拖拽/框选/`Undo` at `L461`)、`internal/workflowtree/tree.go:49, 76` + `design.go:55` (`BuildDesign` 构建定义 Trie)、`AsterCore/asterdoc/workflow_dag.go` | **同一套实验流程存在 3 套独立数据结构**（画布编辑、冻结 Trie 树、纯 `.md` 内嵌 `workflow_dag`），缺乏双向无损投影契约，易造成模板编辑结果与执行步骤树脱节 | **P0** |
| **Protocol UI 违背 Token 与文案红线** | `internal/protocol/protocol.go:36` (`RenderVersions`) 与 `protocol.go:64` (`RenderVersionState`) 已区分 `frozen` / `preview` / `unresolved` | ① `protocol.go:68` **硬编码 `style.Palette.TextMuted`** 而非 `theme.GetTokens(tok)`（纯黑 OLED 主题失真）；② 直接向用户暴露 `已冻结 · Run %s · revision %d` 内部标识与英文词 | **P1** |
| **Protocol 内含重复导出/归档实现** | `internal/protocol/archive.go:48, 322, 491` 实现独立 `BuildArchive` / `WriteBundle` / `PDF` | 与主流管线 `internal/labio/bundle.go`、`internal/asterdoc/pdf_sheet.go` 形成双轨，且未接入 `XC-2026-012` 封存证明与 `XC-2026-008` `data/` 资产规范 | **P1** |
| **非 Windows 平台 ONNX 推理受限** | `internal/nlengine/engine.go:22, 71` 实现 SHA-256 校验与任务前缀 `Encode`；`ort_windows.go:102` 通过 `syscall.NewLazyDLL` 动态加载 ORT；`ort_discovery.go:14` 完成 macOS/Linux `.dylib`/`.so` 发现；`semantic_assist.go:18` 接入 `aci.SemanticAdvisor` | `internal/nlengine/ort_other.go:47` **在 macOS/Linux/iOS/Android 下即使找到共享库也直接返回 unsupported**（`CGO_ENABLED=0` 限制），导致非 Windows 端语义路由永远退回不可用/显式关键词态，且缺少 UI 层清晰的状态指示 | **P1** |
| **自然语言模型缓存与版本健康提示** | `internal/nlengine/manifest.go:20, 188` 校验模型清单与路径解析；`semantic_assist.go:18` 不静默假装已加载 ONNX | 缺少统一「本地语义引擎状态」读数接口给设置页（`FE-2026-021`）与命令面板（`FS-2026-018`），用户不知道当前是本地神经网络还是纯精确匹配，也不知道模型缺失时如何一键校验/下载 | **P2** |
| **LabGuide 化学/危害/稀释数据体量与解耦** | `internal/labguide/annotations.go:17` 定义极佳的 4 级克制注释体系（`AnnotFact` / `AnnotNotice` / `AnnotAction` / `AnnotCritical`）；`chem_properties.go`（681L）、`hazards.go`（943L）、`inline_dilution.go`（1692L）、`materials.go`（1077L）已覆盖理化性质、危化品提示与行内稀释推导 | ① `materials.go` / `hazards.go` 规则与内置字典写死在 Go 源码内，**无法由实验室自定义 SOP 补充或覆盖安全注意项**；② 危害提示需要与 `XC-2026-004` 的 `@试剂` 词条单真源联动，避免与 `Pantry` 试剂库属性两头漂移 | **P1** |

### 1.2 待拍板设计决策（`D-025-1..4`）

1. **【`D-025-1`】三套工作流模型（`workflow` / `workflowtree` / `workflow_dag`）的单一真源定位？**
   - **推荐方案（以 `AsterCore/asterdoc/workflow_dag` + `<step>` 为持久化唯一真源）**：`internal/workflowtree` 定位为只读冻结执行投影树（`BuildDesign` 输入来自 `FrozenAsterDoc`），`internal/workflow` 画布编辑器只读写 `workflow_dag` 的坐标与连线，严禁另外保存独立 JSON 私有格式。
   - **备选方案**：保留三套独立格式各自序列化（缺点：模板→实验→Run 转换必丢字段）。
2. **【`D-025-2`】macOS / Linux 非 Windows 平台如何支持本地离线 `nlengine` 语义路由？**
   - **推荐方案（分阶段：桌面用 `purego` 动态调用系统/随包 ORT，移动端保持关键词/轻量规则显式降级）**：先消除 `ort_other.go:47` 的无条件阻断，桌面 macOS/Linux 通过无 CGO 动态加载复用同一套 23 MB INT8 ONNX 包；iOS/Android 默认不强捆绑大 ORT 动态库，但在设置页如实展示「本地轻量匹配（节省存储）」。
   - **备选方案**：长期维持仅 Windows 支持 ONNX。
3. **【`D-025-3`】`labguide` 化学危害提示是否允许用户自定义覆盖（如本实验室特定防护规程）？**
   - **推荐方案（内置只读基线 + Vault 级增量覆盖，高危安全底线不可静默屏蔽）**：允许用户在试剂库（`XC-004` / `FS-015`）或 `.asterlab/labguide-overrides.json` 补充本地稀释惯例与提示；对 `AnnotCritical` 级硬安全底线（强腐蚀/挥发剧毒混配禁忌）允许「本次忽略」但**禁止永久删除内置条目**。
   - **备选方案**：完全写死在 Go 源码不可扩展。
4. **【`D-025-4`】`internal/protocol/archive.go` 的处置策略？**
   - **推荐方案（桥接收敛至 `FS-2026-024`，零两套归档并存）**：保留 `Archive.Markdown()` 作为纯文本导出辅助，`WriteBundle` 与 `PDF` 内部统一委托给 `labio.ExportAsterBundle` 与 `asterdoc.ExportDocumentPDF`。
   - **备选方案**：继续维护两套归档与 PDF 代码。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **标准方案库即拿即用**：一键浏览 Protocol 多版本（严格区分「已锁定执行快照」与「草稿预览」），实例化到新实验笔记且绝不污染模板本体。
2. **克制而精准的实验指引**：利用 `AnnotLevel` L0–L3 视觉层级，在关键配液/强酸碱/挥发步骤提供零打扰行内理化与危害提示。
3. **纯离线可解释语义路由**：本地 INT8 ONNX `nlengine` 严格作为非绑定建议器（Non-Binding `SemanticAdvisor`），绝不越权自动改写用户文档。

### 明确不做（Non-Goals）
- 不引入需要联网的云端嵌入向量 API 作为默认路由前置依赖（100% 离线可用优先）。
- 不在本 RFC 重复定义 `workflow_dag` vs Mermaid 互转细则（唯一权威见 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)）。
- 不在 `protocol` 内建第二套导出/归档管线（唯一权威见 [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md)）。

---

## 3. 外环：6 步业务回路与 8 列标准契约表

### 3.1 六步业务回路
1. **入口触点与互斥**：左轨模板/方案库、`Ctrl+O` 语义检索、实验新建弹窗绑定默认模板、行内配液计算器与 AsterNous 建议；模板目录本体强制只读。
2. **前置防呆**：模板实例化前校验版本状态（`unresolved` 禁止启动执行）、`labguide` 自动检测已知化学混配冲突与高危挥发操作；`nlengine` 启用前校验 ONNX 文件 SHA-256。
3. **过程反馈**：大型 Protocol 版本解析或首次加载 23 MB ONNX 包 `>300ms` 时显示非阻塞状态提示（后台 goroutine），不阻塞编辑器首帧输入。
4. **终态收敛**：模板实例化经 `XC-001` 原子生成新 `.md`（自动记录来源模板 ID 与版本），行内稀释调整精确写回对应 `<step>` / `asterlab` 块。
5. **ERP 可恢复错误**：ONNX 损坏/缺失 → 提示降级至精确匹配且给出「重新校验模型」入口；模板引用块失效 → 标明「未解析步骤」且允许保留其余有效内容。
6. **跨表面同步**：`protocol` 版本、Run 冻结树（`workflowtree`）、实验内 `workflow_dag` 与 `labguide` 危害提示同源自同一份 `.md` + 试剂字典真源。

### 3.2 权威契约表（8 列）

| # | 子能力 | 权威模块 / 入口 | 输入 | 输出 / 落盘契约 | 降级兜底 | Undo / 安全边界 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 方案版本展示 | `protocol.RenderVersions` / `RenderVersionState` (`protocol.go:36,64`) | `[]VersionSummary` | 去工程术语的状态标签（「执行快照」「草稿预览」「未解析」） | 缺标题回退 `Protocol`；重名加序号 | 只读展示，切版本不丢当前草稿 | `TestProto_VersionStateCalmLabels` |
| 2 | 方案文档投影 | `protocol.Build` (`document.go:75`) | 冻结源文本 + `revision` | `protocol.Document` + `.Markdown()` | 保留未知块原文 | 只读快照 | `TestProto_BuildDeterministic` |
| 3 | 执行流程树投影 | `workflowtree.BuildDesign` (`design.go:55`) | `*asterdoc.FrozenAsterDoc` + `BlockProvider` | 只读 `*workflowtree.Tree` | 缺失块标未解析叶节点 | 严禁原地改冻结树 | `TestProto_WorkflowTreeFrozenReadonly` |
| 4 | 流程画布编辑 | `workflow.Editor` (`model.go:156`) | `workflow_dag` 投影 | 回写 `workflow_dag` 坐标/连线 | 窄屏切换只读列表 | 完整 `Undo`/`Redo`（`model.go:461`） | `TestProto_WorkflowEditorRoundTrip` |
| 5 | 离线语义路由 | `nlengine.Engine.Encode` (`engine.go:71`) + `SemanticAdvisor` (`semantic_assist.go:18`) | `(task, text)` | L2 归一化 `[]float32` + 非绑定候选工具列表 | ORT 不可用返回 `Available()==false`；关键词须显式 opt-in | SHA-256 校验失败拒绝加载 | `TestProto_NLEngineGracefulFallback` |
| 6 | 理化/危害提示 | `labguide.LookupChemProperty` + `hazards.go` + `annotations.go:17` | 试剂名/步骤文本 | `AnnotLevel`（L0–L3）克制行内提示 | 无命中静默不扰民 | `AnnotCritical` 不可永久删除 | `TestProto_LabGuideHazardHierarchy` |
| 7 | 行内稀释推算 | `labguide/inline_dilution.go` | 溶质/目标浓度/体积 | 换算结果与密度修正建议 | 缺密度提示用户确认 | 写入须走 `XC-001` 且支持单步撤销 | `TestProto_InlineDilutionConservation` |
| 8 | 方案归档 | `protocol.Archive` (`archive.go:48`) → 委托 `FS-2026-024` | 投影 + 任务状态 + 正文 | 统一 `.asterbundle` / A4 PDF | 保留 `Archive.Markdown()` 纯文本 | 携带 `XC-012` 封存信息 | `TestProto_ArchiveDelegatesToLabIO` |

---

## 4. 中环 · 内核 Go 接口与性能/安全预算

```go
// 统一本地语义引擎健康读数（供设置页 FE-2026-021 与搜索框 FS-2026-018 消费）
type NLEngineStatus struct {
    State        string // "ready_onnx" | "keyword_opt_in" | "unavailable" | "integrity_failed"
    ModelVersion string
    ORTVersion   string
    Platform     string
    Detail       string // 面向用户的简洁说明，非栈错误
}

// 统一工作流投影边界（衔接 workflow_dag <-> workflowtree <-> workflow.Editor）
type WorkflowSourceCodec interface {
    DecodeFromDAG(dagYAML string) (workflow.WorkflowDocument, error)
    EncodeToDAG(doc workflow.WorkflowDocument) (string, error)
    ProjectFrozenTree(frozen *asterdoc.FrozenAsterDoc, bp workflowtree.BlockProvider) (*workflowtree.Tree, error)
}
```

### 性能与安全预算

| 指标 | 预算上限 | 验证手段 |
|---|---|---|
| `nlengine` 单次短句 `Encode("route", text)`（Windows INT8 ORT） | `< 15 ms` | `BenchmarkProto_NLEngineEncode` |
| 500 节点 `workflowtree.BuildDesign` | `< 10 ms` | `BenchmarkProto_WorkflowTree500` |
| `labguide` 理化与危害单步实时扫描 | `< 1 ms`（零阻塞击键） | `BenchmarkProto_LabGuideHazardScan` |
| 安全红线 | ① 严禁跳过 ONNX SHA-256 校验；② 严禁自动用低置信 `SemanticAdvisor` 改写文档；③ 严禁静默屏蔽高危混配 `AnnotCritical` | 单测硬断言 |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1`（模板步骤参数必带物理单位，缺密度时明示待确认而非假填 `1.0`）、`SCI-002.1` / `SCI-002.2`（标准方案默认采用台面最稳操作模式如 `equal_volume_discard`）、`SCI-005.1`（`AnnotCritical` 高危化学混配/腐蚀提示不可永久静默屏蔽）、`SCI-005.2`（统一「等待」术语与 `theme.GetTokens`、清除 `Run %s · revision %d` 工程黑话）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `VersionState`（`frozen`/`preview`/`unresolved`） | `protocol.go` | 主面板露出 | 汉化为「执行快照 / 草稿预览 / 未解析」 |
| `AnnotLevel`（`AnnotFact`..`AnnotCritical`） | `labguide/annotations.go` | 主面板露出（分级克制） | `AnnotCritical` 仅允许本会话临时折叠 |
| `InlineDilution` 密度参数 | `labguide/inline_dilution.go` | 主面板露出 | 缺密度提示用户确认，绝不静默假填 `1.0` |
| `SemanticAdvisor`（`NLEngineStatus`） | `nlengine` | 折叠进阶 / 设置页可见 | 仅作非绑定建议，严禁低置信度自动改写文档 |
| `ORT` / SHA-256 校验失败 | `nlengine/manifest.go` | 降级提示 | 诚实切换至显式关键词匹配，绝不伪装 ONNX |

3. **默认模式与台面心智声明**：模板实例化永远生成新实验笔记而绝不修改母版；`nlengine` 离线本地运行，默认仅提供候选建议而不越权修改方案参数；`labguide` 遵循「能不打扰就不打扰，真危险单行必明示」的原则。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 行内稀释体积/浓度 | `µL`/`mL`、`mM`/`µM` | `< 10 µL` 2 位、`≥ 10 µL` 1 位 | 总量守恒；数值与单位间严格 1 空格 |
| 试剂密度 | `g/mL` | 2–3 位小数 | 缺失显「待确认」，禁止隐式填 `1.0` |
| 危害等级提示 | L0–L3 单行 | 最多 1 条紧邻步骤 | `Tris-HCl` 等缓冲液零误报浓盐酸 |

5. **真实湿实验台面演练（Bench Walkthrough）**：在无 ONNX 动态库的 macOS 环境打开标准方案库实例化「WB 蛋白定量」：系统如实显示「本地轻量匹配」，母版文件保持未改；步骤含无水乙醇（缺密度确认）与浓盐酸（L3 提示）时分别提示补确认密度与通风橱操作，且关闭后重开仍保留 L3 安全底线提示。

---

## 5. 中环 · 前端八维完备契约、兄弟清扫与六轴组合矩阵

1. **5+N 状态机**：`Ideal | LoadingModel | DegradedNoORT | UnresolvedVersion | FrozenReadOnly | EmptyTemplates | EmptySearch | IntegrityError`。
2. **交互、焦点与 IME**：模板筛选/画布搜索支持中文 IME；`Esc` 依次取消画布框选/拖拽 → 关闭危害详情 → 退出弹窗（遵 `XC-010`）。
3. **防御式布局**：`3.2K / 1440 / 960 / 402` × 4 主题 × **100% `theme.GetTokens`**（清扫 `protocol.go:68` 裸 `style.Palette.TextMuted`）；移动端 `402px` 将 `workflow` 画布切为只读纵向步骤卡流，禁用窄屏拖拽连线误触。
4. **错误恢复与 Undo**：`workflow.Editor` 自带 `Undo/Redo`（`model.go:461`），回写 `.md` 并入 `XC-001` 统一 Undo 栈；`AnnotCritical` 点击「忽略」仅在本会话折叠，不改写风险事实。
5. **文案红线**：统一使用 **「等待」**（严禁「孵育空档」/「等待孵育」）；「执行快照 / 草稿预览 / 未解析」替换 `Run %s · revision %d`。
6. **单真源与生命周期**：`nlengine` 懒加载并随应用退出调 `Close()` 释放 ORT 资源；`protocol.State` 不持有第二份持久化副本。
7. **横向兄弟清扫清单**：
   - `internal/protocol/protocol.go:68`（清除裸 `style.Palette` 与工程术语）；
   - `internal/protocol/archive.go:322, 491`（收敛委托至 `FS-2026-024`）；
   - `internal/nlengine/ort_other.go:47`（清理硬错误并补 `NLEngineStatus`）；
   - `internal/labguide/hazards.go` + `internal/vault`（与 `XC-004` `@试剂` 单源联动）。
8. **六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 模板实例化 × 未保存草稿 / IME** | 从模板新建永远落新文件，绝不覆盖原模板或当前活跃未保存草稿 | `TestProto_InstantiateNeverMutatesTemplate` |
| **× 工作流画布拖拽 × `XC-005` 手势仲裁** | 画布内拖拽节点/框选绝不触发外层编辑器文本拖选；松手单次写回 `workflow_dag` | `TestProto_WorkflowCanvasGestureIsolation` |
| **× 非 Windows / 缺失 ONNX × `Ctrl+O` & AsterNous** | 模型缺失或 SHA-256 不匹配时干净降级，不崩溃、不静默冒充已启用 ONNX | `TestProto_NLEngineGracefulFallback` |
| **× `AnnotCritical` 安全提示 × 四主题 & 窄屏** | L3 单行提示在默认/暖纸/柔暖/OLED 纯黑下均清晰可读、无刺眼大红底框、`402px` 换行不裁切 | `TestProto_LabGuideHazardHierarchy` |
| **× 冻结快照 `workflowtree` × `XC-012` Seal** | 冻结执行版本展示与 `workflowtree` 完全只读，任何编辑操作被阻断 | `TestProto_WorkflowTreeFrozenReadonly` |
| **× 行内稀释计算 × 单位换算 & 密度缺省** | 稀释总量守恒且单位/数值间留 1 空格；缺密度值明确标出待确认而非假填 `1.0` | `TestProto_InlineDilutionConservation` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：交互原型覆盖模板版本浏览器（去工程术语）、4 级 `labguide` 克制安全提示与 `workflow` 画布/移动卡片双态切换。
- **Phase 1（P0/P1 去重与合规修复）**：清扫 `protocol.go:68` Token/文案；将 `protocol/archive.go` 导出桥接到 `FS-2026-024`；落地 `WorkflowSourceCodec` 消除三模型分叉。
- **Phase 2（跨平台 NL 与可扩展指引）**：接入 `NLEngineStatus` 到设置页；推进 macOS/Linux 无 CGO ORT 动态加载；支持 Vault 级 `labguide` 安全补充覆盖。

---

## 7. 内环 L1/L2 验收门禁

- [ ] **L1 机器下限**：
  - 全部 `TestProto_*` 测试在 `go test -race -count=1 ./internal/protocol ./internal/labguide ./internal/nlengine ./internal/workflowtree ./internal/workflow` 全绿（含 `TestProto_VersionStateCalmLabels`、`TestProto_BuildDeterministic`、`TestProto_WorkflowTreeFrozenReadonly`、`TestProto_WorkflowEditorRoundTrip`、`TestProto_NLEngineGracefulFallback`、`TestProto_LabGuideHazardHierarchy`、`TestProto_InlineDilutionConservation`、`TestProto_ArchiveDelegatesToLabIO`、`TestProto_InstantiateNeverMutatesTemplate`、`TestProto_WorkflowCanvasGestureIsolation`）；
  - 3 项性能基准达标（`Encode` `< 15 ms`、`BuildDesign` `< 10 ms`、危害扫描 `< 1 ms`）；
  - `check_ui_hygiene.py` 确认 `internal/protocol/` 0 处裸 `style.Palette`。
- [ ] **L2 像素上限**：
  - 4 视口 × 4 主题下核验模板版本栏、`labguide` L1/L3 提示、工作流画布/移动列表 `@2x` 截图。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-30 / HEAD | ① `workflow`/`workflowtree`/`workflow_dag` 三套模型分裂；② `protocol.go:68` 裸用 `style.Palette` 与工程术语；③ `protocol/archive.go` 重复 PDF/ZIP；④ `ort_other.go:47` 非 Win 端不支持 ORT；⑤ `labguide` 字典不可本地扩展 | 早期模块独立试验期引入，未收口单一真源与跨平台状态接口 | 同步清扫 `protocol.go`、`archive.go`、`ort_other.go`、`hazards.go` | 立项 `TestProto_*` 10 项测试 + 3 项基准 | 立项 `FS-2026-025` 活 RFC |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 `protocol.go` Token 与文案清扫落地**：替换裸 `style.Palette.TextMuted` 为 `theme.GetTokens(c.Theme()).TextMuted`，清除 `Run %s · revision %d` / `Design revision %d` 内部标识，统一为 `已冻结 · 执行快照` / `草稿预览` / `未解析` | — | `internal/protocol/protocol.go` | `TestRenderVersionsListsSummariesWithoutRawIDs`、`TestRenderProtocolStateVocabulary` | 标为 `Partially Implemented (W3 protocol.go Token & Label Cleanup L1 Verified) · M2 Pending` |
