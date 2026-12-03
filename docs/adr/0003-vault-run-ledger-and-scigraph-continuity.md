# ADR 0003: Scientific Workspace Integration —— 响应式科学引擎驱动的跨板块闭环联动

- **Status**: accepted（定稿 · 按 Phase 0–4 实施）
- **Date**: 2026-12-03
- **Builds on**: [ADR-0002](./0002-asterml-vault-pure-go-core.md) · [`CONTEXT.md`](../../CONTEXT.md) · [`docs/handbook/scigraph-and-ai.md`](../handbook/scigraph-and-ai.md) · [`docs/handbook/architecture.md`](../handbook/architecture.md)

> **核心原则**：真正的联动由一条统一的响应式科学信息处理链在内存中实时推导，而不是新建数据库、独立 Run 文件目录或跨 Vault 协议。**任何 UI 表面都不再独立解释时间语义、计时器状态与步骤完成度**；所有跨板块联动均以 `astercmd` 成功提交落盘的文档版本为准，通过 `VaultEventBus` 刷新投影。

---

## 1. 统一响应式处理链（Single Pipeline）

```mermaid
flowchart TB
  Src["01 · AsterML Source (.asterml 实验计划 + 科学组件 + 就地记录)"]
  SG["02 · SciGraph (唯一科学语义解析入口: 参数 / 样本 / 步骤 / 引用 / 锚点)"]
  Mid["03 · ProjectSchedule (时间投影) & Execution State (进度 / 计时 / 记录逻辑职责)"]
  VI["04 · VaultIndex (全库语义与状态汇总 · 仅存可丢弃重建缓存 index.json)"]

  subgraph Work["05 · Research Workspace (只消费统一投影)"]
    WDoc["实验文档 (Edit / Lab / Review)"]
    WCal["日历 (今日操作 / 未完成 / 正在等待 / 待安排)"]
    WTim["全局 Timer & 执行记录"]
    WRes["资源反查 (Pantry / Vivarium)"]
    WSch["全局搜索 & cmd/asterlab"]
  end

  Src --> SG --> Mid --> VI
  VI --> WDoc
  VI --> WCal
  VI --> WTim
  VI --> WRes
  VI --> WSch
```

### 管道运行纪律

1. **已提交版本为准**：编辑过程可实时更新当前文档自身预览，但日历、全局 Timer 与其他板块只消费**已成功提交保存**的文件版本，防止保存失败导致跨板块状态不一致。
2. **倒计时零写入刷新**：Timer 每秒倒计时变化**禁止**触发重新解析 `.asterml`、写入磁盘或重建 `VaultIndex`；仅在内存中刷新依赖当前时钟的视图投影。
3. **先正确、后基准**：先实现可工作的端到端联动，再通过可复现的 Go 基准测试量化解析、索引刷新与 UI 响应耗时，不预设未经验证的延迟指标。
4. **纯文件真源**：除现有 `.asterlab/pantry.jsonl`、`.asterlab/vivarium.json`、`internal/recovery` 快照及可丢弃缓存 `.asterlab/cache/index.json` 外，**不新增独立 `runs/*.jsonl` 目录或数据库**。

---

## 2. Track A 代码审计结论（6 处已验证断链）

经对当前 Pure-Go Vault 代码链路实查，底层积木大多已存在，当前真实断链集中于以下 6 处：

| # | 已验证源码断点 | 真实代码位置 | 直接影响 |
|---|---|---|---|
| 1 | `VaultIndex` 只扫旧 YAML `step@1` 与 `material@1` | `prototypes/mygo-run/internal/vault/index.go:262-309` | 漏掉现代 `#@ 步骤`、顶层 `timer@1`、顶层 `group_table@1` 与正文 `@pantry`，导致全局 `VaultTimers`、`GroupCount`、`PantryCodes` 盲区 |
| 2 | `SciAnchor`、`window` 计时与工时预算只活在单文档内 | `prototypes/mygo-run/internal/asterdoc/scigraph.go:346-426`<br>`prototypes/mygo-run/internal/asterdoc/widget_ops.go:2434-2485`<br>`prototypes/mygo-run/internal/asterdoc/asterdoc.go:1081-1151` | `HandsOnSec` 与 `TotalSpanSec` 已经算出来，却从未输出给 `VaultIndex` 与 `Calendar`（`vault_host.go:377-388` 连 `DurationMin` 都没填） |
| 3 | `timer@1` 未接入 `@param.*` 响应式求值 | `prototypes/mygo-run/internal/asterdoc/asterdoc.go:1112-1118` | `calculator`（`calc_eval.go:346`）和正文（`inline_live.go:15`）已支持 `@param`，但 `quantitySeconds` 只认静态数字，改参数无法联动计时器与日历 |
| 4 | 日历缺少跨天推导与打开意图参数 | `prototypes/mygo-run/internal/shell/calendar.go:1062-1073, 1740-1747`<br>`prototypes/mygo-run/main.go:4994`<br>`prototypes/mygo-run/internal/shell/tabs.go:286` | 日历已支持拖改单日 `scheduled_date` 与 `SetExperimentStartTime`，但无 `T₀` 跨天展开与预览；点击「继续运行」默认进 `ModeEdit` 文档顶部（`y=0`），既未切 `ModeLab` 也未传递 `ScrollToStepID` |
| 5 | `ModeLab` 步骤内不可记观察，且切入不关联计划快照 | `prototypes/mygo-run/internal/asterdoc/view.go:632-639, 1065-1120`<br>`prototypes/mygo-run/experiment_page.go:353-357` | 步骤正文被锁后，唯一补记区固定在整篇文末且无步骤/时间戳上下文；切 `ModeLab` 只拍恢复快照，未绑定为防清理的原计划版本 |
| 6 | Pantry / Vivarium 仅单向向日历吐事件 | `prototypes/mygo-run/vault_host.go:439-442` | 试剂库/动物房只能往日历发到期或取材提醒，无法反查「哪些实验正在引用该试剂或笼位」 |

---

## 3. 全系统联动矩阵（Integration Matrix）

| 用户动作 | 原始事实位置 | 引擎解析与刷新链路 | 消费板块 | 优先级 | 当前缺口与最小修复 |
|---|---|---|---|---|---|
| **修改实验参数** (`param_table`) | `.asterml` | `SciGraph` → `calc_eval` + `timerBudgetSec` → `ProjectSchedule` → `VaultEventBus` | 实验正文 / 计算器 / **未启动 Timer / 未冻结日程** | **P0** | 补全 `timer@1` 的 `@param.*` 解析，并锁定已启动计时实例 |
| **调整计划时间**（日历 / 顶栏） | `.asterml` frontmatter (`scheduled_date` / `start_time`) | `ProjectSchedule` 重算未发生步骤的 `PlannedAt`/`ForecastAt`（不改动已有 `ActualAt`） | 日历 / 实验顶栏 | **P0** | 日历拖动或改时提供实时预览并更新计划 `T₀` |
| **进入或推进执行** | `.asterml` (`stage`) + Pinned `plan_snapshot` | 首个有效执行动作（非单纯切 `ModeLab`）置 `in_progress` 并锁定 `plan_snapshot` | 实验 / 日历 / 大纲 | **P0** | 区分「浏览 `ModeLab`」与「产生真实执行动作」 |
| **启停计时器** | `.asterml` `timer@1` (`status`/`started_at`) | `VaultIndex` 改读 `SciGraph` 全量 `timer@1` → 全局 `VaultTimers` | 实验 / **状态栏 / 抽屉 / 日历等待栏** | **P0** | 修复 `VaultIndex` 只读旧 `step@1` 的盲区；倒计时仅内存更新 |
| **完成步骤 / 勾选** | `.asterml` checklist 或显式步骤完成标记 | `StepTree` 区分 Checklist 进度与步骤完成态 → `VaultIndex` | 实验 / 大纲 / **日历今日议程** | **P0** | 支持无 Checklist 的纯文字步骤完成，驱动日历定位 |
| **步骤内记观察** | 单文件步骤范围下的结构化观察注记 | 不改冻结计划步骤正文；`VaultIndex` 全文与步骤摘要实时索引 | 实验 / **回顾 / 搜索** | **P0** | `ModeLab` 步骤旁加「+ 记观察」（自动带时间与上下文） |
| **录入测量值** (`data_table`) | `.asterml` `data_table@1` | `astercore.AnalyzeDocument` 实时计算（零二次录入） | 实验 / 回顾 / 导出 | **P0** | 保持单文件真源，回顾态直接聚合读数摘要 |
| **引用试剂 / 动物** | `.asterml` `@pantry` / 笼位标识 | `VaultIndex` 在内存维护 `PantryCode/CageCode → []DocRef` 倒排 | 实验 / **Pantry / Vivarium / 搜索** | **P1** | `VaultIndex` 改用 `SciGraph` 提取正文引用，零额外文件实现反查 |
| **修改资源状态** | `.asterlab/pantry.jsonl` / `vivarium.json` | `Project*CalendarEvents` + `OnScheduleChanged` | 日历 / 储藏室 / 动物房 | **P1** | 复用现有回调刷新受影响实验的轻量警告徽标 |

---

## 4. 最小语义与联动契约（定稿边界）

### 4.1 三种时间语义：`PlannedAt` / `ActualAt` / `ForecastAt`

| 字段 | 含义 | 是否持久化 | 推导与保护规则 |
|---|---|---|---|
| `PlannedAt` | 原计划时间或显式时间约束 | **是**（frontmatter / 偏移定义） | 仅随用户显式修改计划而变，**永不被实际延迟覆盖** |
| `ActualAt` | 实际发生时间（锚点/步骤/计时启动） | **是**（必须持久化记录） | 一旦发生即固化，后续改计划或改参数不得改变已发生事实 |
| `ForecastAt` | 根据当前进展实时预计的后续时间 | **否**（内存实时推导） | 仅对**明确依赖**已发生 `ActualAt`（如 `T₀ + 24h`）的未发生下游步骤生效；如 `T₀` 延迟 2h，则周二检测 `ForecastAt` 自动顺延 2h，原 `PlannedAt` 保持不变 |

### 4.2 三个正交维度（不再混淆 `window` 与被动等待）

| 维度 | 允许取值 | 规则 |
|---|---|---|
| **操作性质（`ActionKind`）** | `active`（主动操作）\| `wait`（被动等待）\| `unspecified`（未明确） | 短等待（如 15 min）也可标为 `wait`；要求在 14:00–16:00 执行的时间窗口仍属于 `active` |
| **时间约束（`TimeConstraint`）** | `fixed`（固定时刻）\| `relative`（相对时刻）\| `window`（时间窗口）\| `unscheduled`（未安排） | 未声明时间保持 `unscheduled`，不猜填、不强制填写 |
| **执行状态（`StepStatus`）** | `pending` \| `in_progress` \| `completed` \| `skipped` | 独立表达执行状态，不从“是否长计时器”反推 |

### 4.3 文件粒度 = 方案 A（一文件一次实验档案 · 不做单文件多 Run）

- 本阶段明确采用 **方案 A**：**1 份 `.asterml` 文件 = 1 次具体实验档案**（承载本次实验的设计、执行、勾选、计时、观察与读数）。
- 需要重复做同一实验时，通过「从模板新建 / 创建副本（保留 `repeat_of` 血缘）」生成新 `.asterml` 文件，**不做单文件多 Run，不新建 `runs/*.jsonl` 目录**，天然实现零跨批次覆盖与零 Repeat 统计混淆。

### 4.4 初始计划快照（`plan_snapshot`）的保存与防清理边界

- 复用 `internal/recovery` 的内容寻址快照机制生成初始 `plan_snapshot`（于首个有效执行动作时绑定并写入 frontmatter）。
- **防清理规则**：`internal/recovery` 执行历史快照配额清理时，**必须跳过并永久保护仍被任意 `.asterml` `plan_snapshot` 引用的哈希对象**。
- **独立性边界声明**：在完整 Vault 内，计划 vs 实际回顾可 100% 还原初始冻结方案；若将单个 `.asterml` 脱离 Vault 单独复制出去，仅带走当前文档与就地观察（需要独立带走时通过「导出完整报告」合并输出原计划对照）。

### 4.5 响应式联动边界（电子表格的科研约束版）

- 修改 `@param.*` 仅同步更新正文、Calculator、**尚未启动的计划 Timer（`started_at == ""`）** 以及**明确引用该参数/锚点的未来计划**。
- **已经启动的 Timer 实例（`started_at != ""`）与历史实际记录严禁被后续参数改动静默篡改**。
- 参数变化影响日历的前提是存在显式声明依赖（如 `@param.incubate_h`），严禁仅凭两个数值相等做猜测联动。

### 4.6 纯文字步骤与四种独立完成语义

- 无 Checklist、无 Timer 的纯文字步骤（如 `#@ 整理实验数据` + 一段说明）是完全合法的实验步骤，可排入日程、执行并标记完成。
- 严格区分四种状态，**绝不相互自动替代**：
  1. **Checklist 勾选**：完成某条具体核对项；
  2. **Timer 到期**：预定时间已到（**Timer 到期绝不自动把步骤置为 `completed`**）；
  3. **步骤完成**：研究者显式确认该步骤结束（写入步骤完成状态）；
  4. **实验完成**：研究者显式确认整份实验档案结束（`stage: completed`）。

### 4.7 日历四分区今日议程 & 人工优先的「继续运行」落点

在现有 `calendar.go` 当日议程中呈现四个分区（不新建一级页面）：

1. **今日需要操作**：`PlannedAt` 或 `ForecastAt` 落在今日的 `active` 步骤。
2. **未完成**：跨天逾期且尚未 `completed` 的进行中实验步骤。
3. **正在等待**：当前处于 `wait` 阶段、由计时器或相对时间窗口自动推进的被动等待（展示剩余时长与预计结束时刻）。
4. **待安排实验**：`stage != completed` 但尚未声明明确时间约束的自由实验文档（轻量折叠/计数入口，避免自由文档在日历中隐身）。

- **`OpenExperimentIntent`（人工优先落点）**：`{FilePath, StepID, Mode(edit|lab|review), Query}`。从日历「继续运行」进入 `ModeLab` 时，优先定位**当前需要人工处理的 `active` 步骤**（今日到期/昨日未完成 `active` 步骤 → 最近操作且未完成的 `active` 步骤 → 首个未完成 `active` 步骤），**绝不让长周期被动等待 Timer 无条件抢占人工待办步骤焦点**。

### 4.8 统一语义消费表

| 现有语义来源 | 对外输出 | 消费者 |
|---|---|---|
| `StepTree` | 步骤、层级、`ActionKind`、进度与完成状态 | 日历、大纲、回顾 |
| `SciAnchor` | `T₀`、`PlannedAt` / `ActualAt` / `ForecastAt`、时间窗口 | 日历 |
| `Timer` | 计划时长（含 `@param` 解析）、实际计时状态 | 正文、日历、全局 Timer |
| `Param / Calc` | 已解析数值、单位、显式依赖 | 正文、计算器、时间规划 |
| `Group / Plate` | 分组、样本与容器映射 | 实验、结果记录 |
| `Data Table` | 实际读数及记录对象 | 回顾、分析、导出 |
| `Observation` | 原文、时间、步骤归属 | 回顾、搜索 |
| `Resource Ref` | 已明确的 `@pantry` / 笼位引用 | Pantry、Vivarium |

- 不新增 NL 模型；现有 `nl_suggest` 仅作为可选渐进增强（如识别文字中的时间并建议建立锚点，不采纳也不影响正常使用）。

---

## 5. 调整后的实施顺序与验收用例

| 阶段 | 核心内容 | 代码落点 |
|---|---|---|
| **Phase 0** | **最小语义契约**：落地 3 种时间（`Planned/Actual/Forecast`）、3 个正交维度、4 种完成态、方案 A 约定与 `recovery` 快照 pin 保护 | `internal/asterdoc/`、`internal/recovery/` |
| **Phase 1** | **科学解析链统一**：`VaultIndex` 接入 `BuildSciGraph`；`timer@1` 支持 `@param.*` 且锁已启动实例；实现 `ProjectSchedule` 与性能基准测试 | `internal/asterdoc/schedule.go`（新）、`asterdoc.go`、`internal/vault/index.go` |
| **Phase 2** | **日历与实验融合**：四分区今日议程、跨天与 `ForecastAt` 联动、时间调整预览、`OpenExperimentIntent` 人工优先落点、全局计时器一致 | `internal/shell/intent.go`（新）、`calendar.go`、`main.go`、`vault_host.go` |
| **Phase 3** | **执行与回顾闭环**：纯文字步骤完成、步骤内观察、实际读数、Pinned `plan_snapshot` 计划/实际对照、搜索与重启恢复 | `internal/asterdoc/view.go`、`experiment_page.go` |
| **Gate** | **真实科研体验测试**：简单配液 + 跨天实验 + 多实验并行，真人计时对标 CellPlanner（恢复 `≤10s`、记录 `≤5s`、查找 `≤15s`、0 次重输上下文） | — |
| **Phase 4** | **资源轻量联动**：Pantry / Vivarium 关联实验反查与上下文跳转 | `internal/tools/`、`vault_host.go`、`cmd/asterlab` |
| **后续阶段** | **Adaptive Notebook 集成**（按 [`2026-12-03-adaptive-notebook-cornell-layout-study.md`](../research/2026-12-03-adaptive-notebook-cornell-layout-study.md) 归档基线在闭环跑通后重启） | `internal/asterdoc/` |

### 必测验收用例

1. 修改参数，正文、Calculator、未启动 Timer 和明确依赖的未来日程一致更新；**已启动的 Timer 实例保持当时数值不被覆盖**。
2. 实际开始时间延迟 2 小时，仅重新预测具有对应依赖的后续任务（`ForecastAt`），原 `PlannedAt` 与历史事实不变。
3. **Timer 到期不自动完成实验步骤**。
4. **无 Checklist 的普通文字步骤**可正常排入日程、执行并标记完成。
5. 多个实验同时运行时，全局 Timer、今日四分区议程及「继续运行」人工优先落点完全一致。
6. 关闭重开后，原计划（Pinned `plan_snapshot`）、实际观察、测量读数与执行状态 **0 丢失、0 混淆**。
7. 未维护任何 Pantry / Vivarium 资源库时，写实验 → 排日程 → 做实验 → 记观察 → 找记录的核心闭环依然 100% 完整。
8. 删除 `.asterlab/cache/index.json` 派生缓存后，重启可完全重建全部联动关系。
