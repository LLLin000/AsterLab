# AsterLab Scientific Component Atlas（Review Gate 审定修订版）

- **日期**：2026-12-13（已按 Review & Implementation Gate §十完成全面整改）
- **定位**：**Visual-first Scientific Notebook** 产品能力总纲（7 大共享引擎 `ENG-01..ENG-07` + 34 个正交产品能力 `SC-01..SC-34`）
- **核心原则**：**AsterLab 首先是一个无 AI 也可独立高效使用的优秀科研软件，然后才是一个优秀的 AI 科研软件**。彻底结束以 LLM 自由绘图为主导的研发阶段，转为「专业科学组件编辑/计算/表达 × 自由实验设计 × 人机共享高层语义编辑」。

---

## 一、交付文档全览（共 12 份资产）

| 序号 | 文档 / 脚本 | 核心内容与 Review 审定状态 |
|---|---|---|
| **00** | **`README.md`（本文档）** | 审定总索引、三大口径区分、修正后关键实证统计与工程门禁 |
| **01** | [`01-competitive-and-standards-benchmark.md`](./01-competitive-and-standards-benchmark.md) | 9 大竞品/标准（Cell Planner / LabRhytm / Gelly / LaBook / Benchling / protocols.io / LabOP / Autoprotocol / BioRender）横向对标、5 项原生交互标杆与 6 大反模式 |
| **02** | [`02-experimental-requirements-taxonomy.md`](./02-experimental-requirements-taxonomy.md) | 7 大科研能力域（`D1–D7`）与 `E01–E40` 共 40 组探索集湿实验八维拆解 |
| **03** | [`03-scientific-component-catalog.md`](./03-scientific-component-catalog.md) | **已整改**：明确 `SC-01..SC-34` 为四类性质（对象编辑器/计算工具/表达视图/工作台）的产品能力目录；修正稀释模型适用边界、自由加样顺序、`kDa`/物理标尺分离、方法感知统计诊断、`<LOD` vs 无扩增原因留痕及“草案可保存、正式输出阻断”契约 |
| **04** | [`04-experiment-component-coverage-matrix.md`](./04-experiment-component-coverage-matrix.md) | **已整改**：接入 [`scripts/audit_coverage.py`](./scripts/audit_coverage.py) 自动重算曲线（独立统计核心必需/核心+辅助/全部）、披露 `SC-08` 在 `E01–E40` 缺席核查，并严格分离架构可表达率与原型/实际完成率 |
| **05** | [`05-existing-capability-gap-audit.md`](./05-existing-capability-gap-audit.md) | 只读审计 `AsterCore` / `mygo-run` / `AsterNous`，界定六档代码成熟度与 4 处禁止平行架构收口边界 |
| **06** | [`06-holdout-coverage-validation.md`](./06-holdout-coverage-validation.md) | **已整改**：链接仓库内固化归档的 [`holdout-experiments-pool.md`](./holdout-experiments-pool.md)（脱离临时 `scratch`），明示仅验证架构组合自洽性而不宣称为外部实测完成率 |
| **07** | [`07-component-interaction-design-spec.md`](./07-component-interaction-design-spec.md) | **已整改**：严格对齐 `docs/asterdoc-contract.md` 的 Markdown-First `#@`/`##@` 语法（禁旧 `step@1` 创作）、操作级 `target{container, operation, scope}` 作用域、手动锁孔保护、Draft/Ready/Run 分离及模型高层语义调用 |
| **08** | [`08-phased-roadmap-and-complexity.md`](./08-phased-roadmap-and-complexity.md) | **已整改**：废止“大前置 Phase 0–3”，改为 **Wave 1 – Wave 6 纵向产品切片**（开发对应组件时顺带收口对应旧代码），并按 `核心+辅助` 真刚需频次重排优先级 |
| **09** | [`09-scientific-component-visual-atlas.md`](./09-scientific-component-visual-atlas.md) | **新增（前置设计门禁）**：全量 `SC-01..SC-34` 八态（空白/编辑/阅读/执行/`Micro-S-M-L`/关联/异常/移动端 `<680dp`）视觉与交互设计图谱（Wave 1 先进真实 MyGo Storybook 精修 5 组件） |
| **10** | [`10-wave1-acceptance-contract.md`](./10-wave1-acceptance-contract.md) | **已补强**：锁定统一 `W1-Golden` 数据集（11 项精确数值）、9 项孔板基础操作、`Draft/Ready/Run` 分离及 `W1-A..W1-F` 实机验收证据门禁 |
| **附 A** | [`holdout-experiments-pool.md`](./holdout-experiments-pool.md) | 归档 `H01–H12` 原始 8 维留出集拆解文本，确保 git 仓库内可复现核查 |
| **附 B** | [`scripts/audit_coverage.py`](./scripts/audit_coverage.py) | 从 `04` 原始表确定性计算饱和度曲线与全组件频次的 Python 审计脚本 |

---

## 二、Review Gate 核心整改结论摘要

### 1. 统计脚本重算结果与严谨结论（`04` & `06`）
经 [`scripts/audit_coverage.py`](./scripts/audit_coverage.py) 解析 `04` 原始 `E01–E40` 矩阵行：
- **核心必需累计组件数（`●`）**：`14 → 21 → 25 → 27 → 31`
- **核心＋辅助累计组件数（`●+◐`）**：`19 → 25 → 27 → 29 → 33`
- **含可选需求累计组件数（全部）**：`20 → 28 → 29 → 31 → 33`
- **`SC-08` 缺席说明**：在 `E01–E40` 原表中出现 `0` 次（原矩阵将多因素实验简化归入了 `SC-07`），但其独立需求依据来自 `02 §1 D2`、`AsterCore` `factors[]` 数据模型（`05`）及留出集 `H07/H09`。
- **审慎结论**：在选定的 40 个探索实验和 12 个留出实验中，初步建立了具有较高复用性的科学组件目录，未发现必须推翻现有科学对象架构的重大需求；**实际产品可用度与工作流覆盖率仍须通过后续 Wave 1–6 原型与真实无 AI 实验任务逐波验证**。

### 2. Visual-First 与科学正确性基线（`03` & `07`）
- **组件不是孤立表，Capability ≠ Data Type**：`SC-01..SC-34` 作为产品能力编号，共享底层唯一科学实体（如孔板布局、Run 孔位打卡与 `SC-24` 读数热图共用同一 `plate@1` 实体与关联数据）。
- **真正 Visual-First**：科学组件支持在空白文档**顶层直接放置**（孔板优先 / 流程优先 / 笔记优先三种拓扑等效生成同一 AsterDoc），通过带真实缩略预览的组件浏览器插入，无强制模板/步骤前置。
- **审慎联动**：下游计算必须绑定显式科学范围（例如 27 个占用孔中包含 3 个无细胞 Blank 时，共同液体按 `27` 孔算、细胞接种按 `24` 含细胞孔算）；涉及已手动固定的孔位时优先保留并给出变更预览，绝不静默重排覆盖人工设计。

### 3. 纵向产品切片排期（`08` & `10`）
暂不执行全量生产代码或大规模先置清理，改按 **Wave 1 → Wave 6** 逐波推进并在组件落盘时同步消除对应的旧实现：
- **Wave 1（首发细胞实验设计）**：`SC-01`, `SC-07`, `SC-14`, `SC-11`, `SC-34` + 组件浏览器 → 须先行全部通过 [`10-wave1-acceptance-contract.md`](./10-wave1-acceptance-contract.md)（7 项 LLM-OFF 端到端实测），再展开后续 Wave 2–6。
