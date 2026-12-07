# Research 文档索引

这些文件记录 AsterLab / Lab Workbench 的产品研究、术语和设计边界。它们含有产品建议、源码观察和桌面走查，**不等同于代码已实现或用户测试已通过**。当前运行能力以 README.md 与 AGENT_API.md 为准；科学对象术语以 CONTEXT.md 为准。 **已冻结的当前设计契约与 Rune 迁移门槛见 [docs/design/README.md](../design/README.md)。**

## 建议阅读顺序

1. [完整交接说明](../../HANDOFF.md) — 项目目标、当前基线、待解决问题、OMP 下一步与验收要求。
2. [设计基线与术语表](2026-11-03-cellplanner-design-baseline-and-glossary.md) — 当前产品方向与关键对象定义。
3. [UI/UX 设计画布评审](2026-11-03-cellplanner-uiux-canvas-review.md) — 四步流程、关系图、工具中心、真实案例、消融评估候选。
4. [视觉语言与图标方案研究](2026-11-04-asterlab-visual-language-research.md) — 现有界面核对、图标集、视觉图层、风险和后续验收；内含 [Gemini SVG 图标样张](2026-11-04-asterlab-ui-icon-exploration.svg)。
4b. [结构化实验记录 v1.1：ResultGrid 与批量读数](2026-11-09-structured-experimental-recording.md) — 孔板/表格统一输入、Excel 粘贴、Rust 批量事务契约；产品候选，未实现。
5. [全界面 UI/UX 走查](2026-11-05-asterlab-ui-ux-audit.md) — 操作者视角的导航收敛、逐屏布局/文案、单位与移动端问题；区分源码事实、浏览器观察和建议。
6. [前端架构:设计工作区与共用词表](2026-11-05-design-workspace-architecture.md) — 四区域壳、浏览/草稿状态、四步流程、受控词表、外部产品参考与已知数据缺口。
7. [K0 知识覆盖审计](2026-11-05-k0-knowledge-coverage-audit.md) — 实验/步骤/仪器覆盖矩阵、代码事实、文档冲突与证据审核计划；当前没有 Source Checked 以上条目。
8. [K2 仪器来源审计](k2-instruments/README.md) — 移液器、CO₂ 培养箱、吸光度读板机、荧光显微镜四份逐项来源记录；全部仍为 research_draft。
9. [K2/K3 操作模块来源审计](k2-operations/README.md) — 液体转移、接种/孵育、洗涤/取样、吸光度/荧光读出四份逐项操作记录；全部仍为 research_draft。逐字段矩阵见 [field-evidence-matrix](k2-operations/field-evidence-matrix.md)；AI 预审见 [k2.1-review](k2-operations/k2.1-review.md)；五操作横向验证见 [k2.2-cross-operation-matrix](k2-operations/k2.2-cross-operation-matrix.md)。
10. [组别 × 检测覆盖语义研究](2026-11-04-asterlab-assay-coverage-research.md) — 核实现状、未知/明确不做/不适用契约缺口、保守文案与四态候选。
11. [协议知识、步骤模型与相关项目](2026-11-05-protocol-knowledge-and-related-projects.md) — 常见实验的步骤/目的/对照/失败模式、协议软件与标准参照、产品边界。
12. [实验设计契约与步骤块](2026-11-03-cellplanner-contract-modules.md) — Protocol/步骤块复用、参数、Agent 写 Protocol 的契约。
13. [实验设计模型](2026-11-02-cellplanner-experiment-design-model.md) — 科学设计模型、n、Assay、对照、样本及 CLI 契约边界。
14. [Semantic Component Contract v1(S0)](../contracts/semantic-component-contract.md) — 统一语义接口、Typed Binding、递归组合与现有 Core 映射；不新建组件运行时。
15. [操作与仪器记录规范](record-standard.md) — OperationRecord / InstrumentRecord 的必填结构、实验来源优先级、证据等级、UNKNOWN 分类、JSON 转换与审核清单；本轮仅限体外/细胞/微生物/分子湿实验。
16. [Protocol 来源清单](protocol-sources.md) — protocols.io、Bio-protocol、Nature Protocols、JoVE、Current Protocols、CSH、ASM 等仓库的用途与访问注意。
17. [覆盖账本](coverage-ledger.md) — 操作/仪器覆盖、来源强度、JSON 覆盖与下一批优先级；文件数量不等于可验收。
18. [粒度冻结](k2-operations/granularity-freeze.md) — 最小可审计科学操作的四条判定、四层结构、Custom Step 与争议裁决。
19. [Bio-protocol 4298 类器官拆解](k2-operations/organoid-bio-protocol-4298.md) — 直接读取完整 Bio-protocol；只覆盖体外 Matrigel dome，不把方法参数写成通用默认。
20. [Morimoto 基础细胞培养](k2-operations/morimoto-basic-cell-culture.md) — 传代、血球计数、台盼蓝、冻存/复苏；大学 lab protocol 直接读取。
21. [Protocol-driven Operation Discovery](protocol-discovery/README.md) — 每篇 Protocol 两张表、来源索引、覆盖矩阵与缺口；B01–B22 已完成，覆盖矩阵见 [coverage-matrix](protocol-discovery/coverage-matrix.md)，一致性审查见 [catalog-consistency-audit](protocol-discovery/catalog-consistency-audit.md)，候选复审见 [candidate-recheck](protocol-discovery/candidate-recheck.md)，剩余实验地图见 [gap-map](protocol-discovery/gap-map.md)，Post-B22 见 [post-b22-review](protocol-discovery/post-b22-review.md)，Promotion Review v2 见 [promotion-review](protocol-discovery/promotion-review/README.md)。
22. [粒度与生物膜](k2-operations/granularity-and-biofilm.md) — 生物膜不是单一 OperationModule；CV/CFU 是方法模板。
23. [粒度候选](k2-operations/granularity-candidates.md) / [独立复审](k2-operations/granularity-candidate-review.md) / [五场景](k2-operations/granularity-scenarios.md) — 约 18–20 个候选的四维审查与五类实验组合验证。
24. [Catalog 晋升审计](k2-operations/catalog-promotion-audit.md) — 原子性不等于公共模块；复用广度/语义稳定/抽象收益/差异成本四道门槛，以及第一版公共操作清单。
25. [实验设计流程走查](2026-11-02-cellplanner-design-flow-walkthrough.md) — L929、SA 梯度、生物膜、动物/影像等已有案例和 gap。
26. [组件体系与 LabwareProfile 设计评审](2026-11-05-component-profile-and-labware-design-review.md) — C3 架构基线：通用表格/计算器、LabwareProfile、计划容器/孔位/包含关系、修订顺序；评审稿。
27. [Scientific Fact-Aware Components 研究记录](2026-11-06-scientific-fact-aware-components.md) — 类型化科学属性、规则评估、Corning/PCR 参考核对、组件联动与最小闭环；研究稿。
28. [实验设计工作区草图研究](2026-11-06-workspace-sketch-analysis.md) — 导航栏、受限流程图、统一组件语法、多样品入流、卡片工作区、成熟项目与算法参考。
29. [Western blot 工作流 UX 试验](2026-11-07-western-blot-workflow-ux.md) — 用 11 步复杂实验验证设计摘要、流程换行与步骤四模块。
30. [视觉审查:设计工作流与执行驾驶舱](2026-11-07-visual-audit.md) — 1440/390 截图审查,图标、移动端流程、执行模块列和表单重叠的修复记录。
31. [Plan → Session → Results 双场景走查](2026-11-07-plan-session-results-review.md) — L929 多检测跨天与 Western blot 流程,含子代理视觉反馈和剩余限制。
32. [Step Detail 组件视觉审计](2026-11-08-component-visual-audit.md) — 两列组件布局、只读表格、Execution brief 和弹层关闭行为。
33. [Kubai UI 技巧借鉴](2026-11-08-kubai-ui-principles.md) — 浮层分层、连续性、材质小配方和动画节奏在 AsterLab 的落地范围。
34. [更广 UI 参考:表格、表单与定位](2026-11-08-broader-ui-research.md) — 数据表格等宽数字、嵌套圆角、长表单 Drawer 与“用户知道自己在哪”。
35. [Adaptive Notebook 与康奈尔科学排版研究笔记](2026-12-03-adaptive-notebook-cornell-layout-study.md) — A/B/C/D 同尺寸实测收敛、六种确定性排版原语（含 `Composite`）、Storybook 基线与暂缓迁入说明（研究笔记，待工作空间闭环后重启）。
36. [用极简表达承载复杂科学关系：产品哲学与跨模块可视化研究笔记](2026-12-07-simplifying-complex-scientific-relationships.md) — 跨领域调研（Shipman & Marshall、Prism、NC3Rs EDA、Bret Victor、Tufte、HCI Brushing & Linking）、6 类湿实验关系极简表达、以及「孔板 ↔ 分组 ↔ 配液 ↔ 读数 ↔ 显微照片」去文字化空间可视化候选（研究笔记，尚未进入生产代码实施）。
37. [Scientific Manuscript：交互式科学手稿表现层架构提案](2026-12-07-scientific-manuscript-presentation.md) — 跳出多卡片与固定康奈尔，建立连续科学手稿、`Inline/Aside/Figure/Series/Margin` 五原语、科学对象三态语义缩放、`Hover/Focus/Inspect`、`Context Lens` 与“同源不等于同组”红线；含 P0 Storybook 四版对照原型（研究笔记，尚未迁入生产 `internal/asterdoc`）。
38. [AsterViz：原生动态科学可视化引擎架构提案与 V0.1/V0.2 验证](2026-12-07-asterviz-dynamic-scientific-visualization.md) — 基于 `mygo v0.10.0`（`Painter` / `Path` / `Canvas` / `ui/chart` / `shader`）的响应式科学可视化引擎蓝图、预览态与实验事实隔离红线、以及 V0.1/V0.2 原生验证原型（研究笔记，尚未进入生产 `internal/asterdoc`）。
39. [AsterLab 五大系统与 AsterViz 视觉引擎统一架构及实施路线图](2026-12-07-asterviz-architecture-and-roadmap.md) — 整合 Art Direction 工艺标准、五大核心系统边界、`ProjectionProvider` 协议、九大科学视觉原语与 `AV-01~AV-11` 垂直切片路线图（研究笔记，尚未迁入生产 `internal/asterdoc`）。

## 证据标签

- **实现现状**：由当前源码、README 或 Agent API 核对。
- **产品候选**：研究者/Agent 提出的设计方向，仍需讨论或比较。
- **待验证**：未由真实用户测试、实际仪器或真实执行数据验证。
- **外部依据**：官方文档、标准或论文链接。官方资料支持的是其具体声明，不自动证明 AsterLab 方案最佳。