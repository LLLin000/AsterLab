# AsterLab 文档权威登记

- 状态：权威（文档状态登记）· 生效日期 2026-12-06
- 范围：只登记每份文档的「权威 / 历史 / 研究」状态、生效日期与冲突处置；不定义产品语义、字段、枚举或验收。
- 关联：V1.0 交付范围 [`beta-scope.md`](beta-scope.md)；领域术语 [`CONTEXT.md`](../../CONTEXT.md)；CLI 接口 [`AGENT_API.md`](../../AGENT_API.md)；UI 规则 [`ux-contract.md`](../product/ux-contract.md)；V1.0 产品规范 [`v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md)；文档地图 [`docs/README.md`](../README.md)。

## 1. 状态定义

| 状态 | 含义 | 使用规则 |
|---|---|---|
| 权威 | 当前规范或当前入口 | 可以据此实现、评审和验收；冲突按 §3 处置 |
| 历史 | 已被取代或仅记录当时决策 | 保留原文用于追溯；不得作为当前实现依据 |
| 研究 | 候选方案、证据或调研 | 未被权威文档引用前不进入当前设计 |

## 2. 登记表

| 文档 | 状态 | 权威范围 | 生效日期 |
|---|---|---|---|
| [`docs/adr/0002-asterml-vault-pure-go-core.md`](../adr/0002-asterml-vault-pure-go-core.md) | 权威（ADR） | `.asterml` 本地 Vault 单真源（SSOT）、Pure-Go `astercore` 统一核心、退场 Rust Core / `Runs.dll` / SQLite `records` | 2026-11-20 |
| [`docs/adr/0003-vault-run-ledger-and-scigraph-continuity.md`](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) | 权威（ADR） | `SciGraph` + `ProjectSchedule` + `VaultIndex` 响应式科学引擎、时间三语义、`plan_snapshot` 与单文件试验档案边界 | 2026-12-03 |
| [`docs/product/v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md) | 权威（冻结规范） | V1.0 Stage 0 Final 产品收口：Agenda-first `TabHome`、`HomePins`、`TabWorkbench`、7 步仪器导入、Tidy CSV 保真与施工门禁 | 2026-12-06 |
| [`docs/release/beta-scope.md`](beta-scope.md) | 权威 | V1.0（Pure-Go Windows x64）交付平台、交付物、必须闭环（`L-01`–`L-06`）、非目标与发布 DoD（`DS-01`–`DS-08`） | 2026-12-06 |
| [`docs/product/ux-contract.md`](../product/ux-contract.md) | 权威 | 四大表面（`TabHome` / `TabCalendar` / `TabFile` / `TabWorkbench`）、规则 id、写边界（`ModeLab` / `plan_snapshot` / `ToolWritebackTarget`）与交互约束 | 2026-12-06 |
| [`docs/product/design-system.md`](../product/design-system.md) | 权威 | 唯一 Token 源、4 倍数栅格、圆角与组件选型规范 | 2026-11-12 |
| [`docs/handbook/architecture.md`](../handbook/architecture.md) & [`docs/HANDBOOK.md`](../HANDBOOK.md) | 权威 | Pure-Go Vault + `astercmd` + `astercore` + `nlengine` + `updater` 分层架构与包索引 | 2026-12-03 |
| [`docs/README.md`](../README.md) | 权威 | 文档地图与阅读顺序（用户指南 vs 仓库工程手册） | 2026-12-03 |
| [`docs/architecture.md`](../architecture.md) | 权威（含历史节） | 模块依赖与迁移演进；§3/§6 Slint 内容及旧 SQLite/Rust 段落为历史记录，现行分层见头部 ADR-0002 说明与 `handbook/architecture.md` | 2026-11-20 |
| [`CONTEXT.md`](../../CONTEXT.md) | 权威（领域术语） | 领域术语与对象边界（旧 SQLite/Run 分层描述以 ADR-0002 / ADR-0003 为准） | 2026-11-05 |
| [`AGENT_API.md`](../../AGENT_API.md) | 权威 | CLI/深度链接与 Pure-Go `cmd/asterlab` 接口契约 | 2026-11-12 |
| [`README.md`](../../README.md) | 权威（含历史节） | 项目入口导览；「启动」「当前工作流」及早期 Rust/SQLite 描述为历史记录 | 2026-11-13 |
| [`docs/contracts/core-v1.md`](../contracts/core-v1.md) 等 | 权威（历史契约参考） | 各契约字段、身份、兼容与测试矩阵 | 2026-11-05 |
| [`docs/product/ownership.md`](../product/ownership.md) | 权威（流程规则） | 单文件单写者规则与 Windows Gate 并发约束（Rust `src/cli.rs` 已退场，按当前 Pure-Go 包边界执行） | 2026-11-12 |
| [`docs/adr/0001-web-first-beta.md`](../adr/0001-web-first-beta.md) | 历史（已被取代） | 早期 Web-first Beta 决策；前端与存储条款已被 ADR-0002 正式取代 | 2026-11-07 |
| [`docs/archive/`](../archive/README.md) | 历史（已归档） | 早期 Rune / Slint / Web 设计、旧 `implementation-plan.md` 与历史根文档 | 2026-11-15 |
| [`docs/research/`](../research/README.md) | 研究 | 调研证据、候选方案与历史原型 | 各文档自身日期 |
| [`docs/sdk/huvec-tube-formation-case/`](../sdk/huvec-tube-formation-case/UI-REDESIGN.md) & [`cross-assay-primitives-audit.md`](../sdk/cross-assay-primitives-audit.md) | 权威候选（V2 演进基线） | HUVEC 纸面设计、三板块重排与五大通用原语 | 2026-11-15 |

平台结论：**V1.0 正式交付平台是 Windows x64 + Pure-Go MyGo Native 桌面应用（`mygo-run.exe` + `asterlab.exe`）+ `.asterml` 本地 Vault。** Rust Core、`Runs.dll`、`libRuns.so`、SQLite `records` 库、Web 包与 Slint 原型均已退场并在 `282f1c0` 移除仓库源码，不再参与构建与分发。交付物、验收泳道与非目标见 [`beta-scope.md`](beta-scope.md) §1、§3。

§2 的「生效日期」是该文档当前状态对应的最后修订日期。

## 3. 冲突与处置

| 位置 | 现表述 | 冲突 | 处置 |
|---|---|---|---|
| [`docs/adr/0001-web-first-beta.md`](../adr/0001-web-first-beta.md) | Web UI 是产品壳；Slint 不作第二正式前端 | **已解决（2026-11-20）**：[ADR-0002](../adr/0002-asterml-vault-pure-go-core.md) 已正式取代其 Web-first 前端条款并确立 Pure-Go Vault + MyGo Native | 标记 `0001` 为历史 |
| [`docs/product/ux-contract.md`](../product/ux-contract.md) | 旧 `Design / Run / Notebook` SQLite/Core 写边界及仅 3 个标签表面 | **已解决（2026-12-06）**：H06 已按 ADR-0002 / ADR-0003 与 `v1-home-and-workflow-design.md` 同步更新为 `TabHome` / `TabCalendar` / `TabFile` / `TabWorkbench` 与 `.asterml` SSOT 写边界 | — |
| [`docs/release/beta-scope.md`](beta-scope.md) | 旧 v0.1.0 Beta Rust Core / `Runs.dll` / SQLite 范围 | **已解决（2026-12-06）**：H06 已更新为 Pure-Go V1.0 Windows x64 范围与 DoD | — |
| [`docs/README.md`](../README.md) 权威文档表 | `implementation-plan.md` 是「唯一当前实施计划」 | **已解决（2026-11-15）**：`docs/README.md` 已同步更新，`implementation-plan.md` 已归档至 `docs/archive/` | — |
| [`CONTEXT.md`](../../CONTEXT.md) / [`README.md`](../../README.md) / [`docs/architecture.md`](../architecture.md) 局部段落 | 仍保留部分早期 Rust/SQLite/Web 时代词条 | 历史对照保留，不作为 Pure-Go V1.0 运行或打包依据 | 引用时以 ADR-0002、ADR-0003、`beta-scope.md` 与 `handbook/architecture.md` 为准 |

## 4. 历史文档阅读规则

1. 历史文档保留原文事实，不改写当时结论；需要纠正时在头部或章节头加日期化说明。
2. 历史文档中的命令、路径和完成项可用于追溯 commit 与验收记录，但不得作为新实现的依据。
3. 同一事实在权威文档与历史文档不一致时，以权威文档为准；权威文档之间冲突记录到 §3，不在实现中静默选边。
