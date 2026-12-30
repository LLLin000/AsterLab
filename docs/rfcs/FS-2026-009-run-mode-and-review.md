# [FS-2026-009] 台面执行（Run）与就地复盘（计划 vs 实际偏差 Δ、手操/等待计时器、突发加步/跳过与三方状态收敛）

- **状态**：`Partially Implemented (W3 Lifecycle/Ad-hoc/Δt Convergence L1 Verified) · M2 Pending`（Wave 3 已落地 `applyRunLifecycleTransition` 修复 `Reopen`/`Terminate` 三方状态收敛、`addAdHocRunOperation` 突发临时加步（`D3`）、`computeRunTimeDelta` 耗时差值 `Δt`、跳过快捷原因与「等待/人工操作」词汇清扫；顶栏两态收敛 `D1` 与 Run 计时接入 `GlobalTimerBus` `D4` 待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/{experiment_page.go, run_lifecycle_ui.go, vault_host.go}`
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/run_lifecycle.go`
  - `AsterLab/prototypes/mygo-run/internal/vault/runs.go`
  - `AsterLab/prototypes/mygo-run/internal/shell/{right_drawer.go, calendar_day_view.go, home.go}`
  - `AsterCore/asterdoc/timeline.go` + `AsterLab/prototypes/mygo-run/internal/nousadapter/adapter_timer_run_vault_ui_cfg.go`
- **对标标杆**：Benchling（多轮独立 Run 隔离、冻结基线快照、偏差与更正审计链、电子签章只读保护） + Obsidian（无冗余顶栏模式、单文件可移植性）
- **关联横切 RFC**：[`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（唯一权威定义全局多路计时总线与底栏计时坞，本 RFC 直接接入） · [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（Run 同步 frontmatter 与采纳临时步骤写回 `.md` 仲裁） · [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（实体引用溯源） · [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)（结构化图块 Run 态边界） · [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md)（Run 冲突与 Seal 防篡改）

```yaml rfc-status
module: "日程与台面执行"
ceo_summary: "Run 生命周期状态机、突发临时加步与 Δt 复盘已过 L1；待拍板顶栏两态收口并接入统一计时总线。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "009:D1"
    question: "文档顶栏模式是否严格收敛为「设计 ↔ 执行」两态？"
    options:
      - "推荐：收敛为设计 ↔ 执行两态（复盘内嵌于执行态子切换）"
      - "保留编辑 / 实验 / 回顾三态"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：`applyRunLifecycleTransition` 收敛 `ReopenRun`（`→ in_progress`）/`TerminateRun`（`→ terminated`）/`completeRunAndSyncStage` 与日历刷新；`addAdHocRunOperation` 突发临时加步（不篡改冻结快照，`D3`）+ 内联 `+ 临时加步…` 面板；跳过快捷胶囊；复盘 `Δt` 与 KPI 计数；清除「被动等待/操作计时」。**待做（M2）**：顶栏 `设计↔执行` 两态收口（`D1`）与 Run 计时接 `XC-2026-002` 总线（`D4`） | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 定位 7 项精确源码开环缺口（顶栏三态待收口、突发加步已补、三套计时器待接总线、`Reopen`/`Terminate` 断链已修、`Δt` 已补、一键反哺设计待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 核心已通过 | `run_convergence_w3_test.go`（`TestRunConvergence_DeviationAdHocAndSnapshotImmutability` / `TestRunConvergence_ThreeWayStageTransitions` / `TestRunConvergence_ZeroBannedWaitTerminology`）+ `TestWave1_Step3_FullRunLifecycle` `-race` 全绿；`check_mygo_vet.py` 0 违规（`adKindSig` 已包 `ui.Dynamic`） | 2026-12-30 |
| **内环 · L2 像素上限** | `[~]` 自动化截图已过 · 待 3.2K 人工签收 | Gate 7 `@2x` 导出 `evidence-runui-1200x760-light/dark/scale200.png`、`evidence-review-summary.png`（备注：旧暗色 fixture 仍含少量历史英文占位串，待后续清理）；手动 3.2K 真机点击签收待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **顶栏模式切换心智** | `experiment_page.go:1129-1230` 已实现 LiquidLens 分段胶囊，含防误触 `ModeLab`、移动端默认 `ModeLab` 打开、模板/已封存自动只读 | **与 `AGENTS.md` 铁律 5 直接冲突**：真实代码 `L1151-1160` 仍并列展示 **`编辑 \| 实验 \| 回顾`** 三个顶栏模式（`ModeEdit / ModeLab / ModeReview`），而非极简 **`设计 ↔ 执行`（含就地复盘）** 两态；导致执行中查计划 vs 实际偏差必须切离当前执行上下文 | **P0** |
| **冻结基线快照（`plan_snapshot`）** | `run_lifecycle.go:459-683` `StartScientificRun` 冻结 `FrozenDesignSource` + `DesignSnapshotSHA`；`vault/runs.go:32-86` SHA-256 完整性防篡改校验；`run_lifecycle_ui.go:401-494` `canonicalRunBaselineSource` 精准检测设计漂移并内置 `editor.DiffView` 原文对比 | **存在两套快照落盘机制未收敛**：`StartScientificRun`（`run_lifecycle_ui.go:2083`）调 `hm.SavePinnedPlanSnapshot` 但**未将 SHA 写回 `.md` frontmatter `plan_snapshot`**，而 `vault_host.go:1950` `ensureExecutionStartedAndPinned` 另有一套写 frontmatter 的逻辑，双轨并存 | **P1** |
| **手操 vs 「等待」计时器与全局计时坞** | `run_lifecycle.go:985-1107` 已实现 `StartRunTimer`/`PauseRunTimer`/`CompleteRunTimer`、`RecoverLiveElapsedSec` 防休眠漂移、手工补录与更正审计；`run_lifecycle_ui.go:2348, 2587, 4328` 支持同 Run 跨步置顶计时条 | **严重割裂！全仓存在 3 套互不相通的计时器**：① `ScientificRun` 计时器（存在 `.asterlab/runs/*.json`，仅在当前 Run 控制台打开时局部 `After(1s)` 跳动）；② `.md` 正文 `timer@1`（被 `VaultIndex.ActiveTimers()` 扫入底栏 `VaultTimers`）；③ 右抽屉独立 `BenchTimer`（`bench_timer.json`）。**结果**：在 Run 启动 2h 等待计时后切去别的标签页或日历，底栏多路计时坞完全看不到、到点无轻提示！且 `run_lifecycle_ui.go:4452` 写着 `"被动等待"`（未统一为「等待」） | **P0** |
| **计划 vs 实际偏差（`Δ`）记录与复盘** | `run_lifecycle.go:412-454` 已支持体积实测/偏差（`DeltaVolumeUL`/`DeltaVolumePct`）、孔位剔除与异常标记、偏离/观察日志、操作更正审计（`Amendments`）及 `Conclusion`/`NextIterationNote` | ① `RunReviewOpComparison` **未量化并展示时间偏差 `Δt`**（实际耗时 − 计划耗时及超时百分比）与温度/浓度/参数 `Δ`；② 复盘写完 `NextIterationNote` 后**没有一键「基于本次复盘修订原设计 / 另存新方案」**的闭环动作，复盘停留在只读墙 | **P1** |
| **突发临时加步（Ad-hoc Step）、跳过与失败速记** | `run_lifecycle.go:2516, 4299, 4518` 已实现 `SkipRunOperation`、`AppendRunDeviation`、`TerminateRun`（藏在 `⋯` 菜单中） | ① **完全缺失「突发临时加步（Ad-hoc Step）」**：`ScientificRun.Operations` 冻结后写死，实验中临时补一次离心/重洗/补液只能塞纯文本偏离，无法挂计时器、勾选或实测用量；② 点击「跳过」（`run_lifecycle_ui.go:5133`）允许零说明直接跳过，缺少常见原因快捷胶囊（设备故障/样本不足/方案调整）；③ 缺少单步级「失败/异常速记」快速流（记录失败原因 + 拍照/标孔 + 一键决定继续下步或提前终止） | **P0** |
| **三方状态收敛（Run ↔ 原 `.md` ↔ 日历/主页）** | `run_lifecycle_ui.go:1932-2026` 在开始 Run 和完成 Run 时通过 `syncDesignStageForRunLifecycle` 同步原 `.md` 的 frontmatter `stage` | **3 处严重状态撕裂**：<br>① `ReopenRun`（`L2515, L5688`）重新开启已完成 Run 后，**未把 `.md` `stage` 从 `completed` 改回 `in_progress`**，导致日历/主页仍显示已完成；<br>② `TerminateRun`（提前终止）后，**未同步终止态至原 `.md` / 主页 / 日历**，主页仍当「进行中」挂在今日待恢复；<br>③ Run 内各步骤的实时状态（`done`/`in_progress`/`skipped`）与实测耗时**完全没有投影回日历日视图与右侧实时日程**！ | **P0** |
| **内存与生命周期卫生** | `run_lifecycle_ui.go:168-200, 2108` 使用全局 map 缓存输入草稿、Signal 与 Diff 状态 | 包级全局 `map`（`runConsoleRevByRun`、`runReviewDiffCache`、`runNoteDraftByKey` 等）在切换 Vault 或关闭文档后**永不释放**，存在跨 Vault 串值与内存缓慢增长隐患 | **P2** |

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】文档顶栏模式：收敛为 `设计 ↔ 执行` 两态（推荐）还是保留 `编辑 | 实验 | 回顾` 三态？**
   - **推荐方案（对齐 `AGENTS.md` 铁律 5）**：顶栏严格收口为 **`设计` ↔ `执行`** 两态胶囊（`Ctrl+E` 一键互切）。进入 `执行` 后：
     - 未启动 Run 时：防误触阅读态 + 顶条「开始执行」主 CTA；
     - 运行/暂停中：默认展示「台面操作」步骤流，顶条右侧附极轻子切换 `台面操作 | 复盘对比`（含红点/数字提示当前偏离数），随时就地核对计划 vs 实际 `Δ`；
     - 已完成/已终止：自动默认落入「复盘对比」视图，随时可切回「台面操作」查单步记录或点击「重新开启 / 启动第 N+1 次执行」。
   - **备选方案**：保留顶栏三态（`设计 | 执行 | 复盘`），仅在存在历史 Run 时显现第 3 枚胶囊。
2. **【决策 D2】Run 数据落盘与纯 `.md` 单真源的边界**
   - **推荐方案（多 Run 隔离 JSON + `.md` 同步摘要 + 按需反哺）**：
     - `.asterlab/runs/<runID>.json` 作为**多轮重复实验（Run #1 / #2 / #3）的隔离实测账本**（含冻结快照校验、计时器毫秒锚点、逐孔剔除、更正审计链），确保同一份设计 `.md` 重复做 3 次绝不互相污染；
     - 每次 Run 生命周期变更（`start / pause / resume / complete / terminate / reopen`）**强制原子同步**原 `.md` 的 frontmatter 状态键（`stage`、`plan_snapshot`、`active_run_id`）并立即刷新主页与日历；
     - 在就地复盘底部提供显式动作 **`将复盘结论写入笔记`**（以标准 `> [!obs]` / 复盘小结段落追加至 `.md` 文末，或一键「修订为新设计」），彻底解决用户「导出纯 `.md` 备份时看不到实测结果」的痛点。
   - **备选方案**：单次执行直接把全部实测字段回写进 `.md` 的 ` ```asterlab ` 块内（缺点：同方案做第 2 次生物重复时必须复制整份 `.md` 文件）。
3. **【决策 D3】`[x]` 已按推荐落地（W3）· 「突发临时加步（Ad-hoc Step）」如何表达？**
   - **已落地**：`run_lifecycle_ui.go` 新增 `isAdHocRunOperation` / `addAdHocRunOperation` 与内联 `+ 临时加步…` 面板（`人工操作 | 等待` 分段包装于 `ui.Dynamic`，0 mygo vet 违规），绝不篡改 `FrozenDesignSource` / `DesignSnapshotSHA`（`verifyRunSnapshotIntact`）；复盘清晰显示 `临时加步`（`未在原计划中`）与 `耗时差值`（`Δt`）（见 `TestRunConvergence_DeviationAdHocAndSnapshotImmutability`）。
     - **绝不静默篡改已冻结的 `plan_snapshot`**；
     - 在复盘对照表中清晰标出 **`+ 临时加步`** 标签（计划列显示 `未在原计划中`）；
     - 复盘中支持一键 **`采纳至原设计方案`**，将该步骤以标准 `<step>` 块回写至原 `.md` 供下次实验复用。
   - **备选方案**：不新增独立结构，仅强化「偏离记录」支持挂临时秒表。
4. **【决策 D4】全产品三套计时器的收敛策略**
   - **推荐方案（统一底栏多路计时坞 + 清晰角色分工）**：
     - 将 **`ScientificRun` 活跃计时器**（`running`/`paused`）与 `.md` 文档 `timer@1` **统一聚合至底部 `24px` 全局多路计时坞**（跨标签页/日历/储藏室持续每秒跳动，绝不因离开 Run 页而失联；超时自动变琥珀色并推送 1 条右上角轻提示 + 系统通知音/震动，点击直接跳回对应实验的对应步骤）；
     - 右侧抽屉原有 `BenchTimer` 明确降级定位于 **「独立台面秒表（不绑定任何实验文档的临时计时）」**，同样汇入底栏计时坞，彻底终结「三套计时器各自为政」。
   - **备选方案**：保持 Run 计时器仅在 Run 页面可见，不接入底栏计时坞。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **真实台面零误触、零迷航**：无论在桌面大屏还是手机戴手套操作（`≥ 48dp` 主按钮），单手即可完成「看当前天次（`全部 / D0 / D3 / …`）→ 启/停计时 → 勾清单/录实数/记偏差/临时加步 → 完成本步推进」；
2. **计划 vs 实际偏差（`Δ`）诚实量化**：体积 `ΔV`、时间 `Δt`、活率/浓度/剔除孔、临时加步、跳过原因、更正审计链一目了然，拒绝静默覆盖原计划；
3. **三方状态 100% 收敛**：Run 控制台、原 `.md` 笔记、主页今日议程与三级日历/右侧实时日程永远表达同一个客观事实（绝不出现「Run 已重开但日历仍显示已完成」）。

### 明确不做（Non-Goals）
- 不在 Run 执行态允许直接篡改原实验设计结构（如删改原孔板分组映射、修改原设计公式——必须切回 `设计` 模式修改，且当前运行中的 Run 永远保持冻结快照隔离）。
- 不在 Run 读数表内内置重型统计软件弹窗（严格遵守 `PRODUCT_AND_UX.md` 边界：原始读数保真 + 污染孔删除线标记 + `.pzfx`/`.xlsx`/`.csv` 导出 + 右键发给 AsterNous 深度分析）。

---

## 3. 外环：面包板业务流（6 步回路）+ 状态收敛与偏差契约

### 3.1 六步业务回路
1. **入口触点与互斥**：文档顶栏切换至 `执行`（`Ctrl+E`） / 主页「一键继续运行」 / 底部计时坞点击运行中步骤；已封存文档或模板目录文档自动锁定为只读，禁启新 Run。
2. **前置防呆**：
   - 仅浏览 `执行` 态**绝不提前冻结快照或修改原 `.md` `stage`**；
   - 点击「开始执行」时执行预检（语法完整性、多容器绑定零歧义），校验通过后原子冻结 `plan_snapshot`（SHA-256）并将原 `.md` `stage` 升格为 `in_progress`；
   - 防连点误推进保护（`allowRunOpAdvance` 350ms 冷却窗，保留并覆盖跳过/临时加步）。
3. **过程反馈**：
   - **步骤共生**：天次过滤条（`全部 / D0 / D3 / …`）+ 步骤进度条 + 当前步专属工具（清单、手操/等待计时器、细胞计数/配液器、孔板热图与异常孔标记、读数表导入、现场观察/偏离/失败速记、`+ 临时加步`）；
   - **并行计时可视化**：本步计时器运行中每秒纯内存刷新不写盘；开启「等待」计时器后可自由切换至同天另一「人工操作」步，顶部 `32px` 置顶计时条 + 底部全局计时坞双轨守护。
4. **终态收敛**：
   - 完成最后一步或点击「完成执行」→ Run 状态转为 `completed` → 原子同步原 `.md` frontmatter `stage: completed` → 自动切入就地「复盘对比」面板 → 推送右上角轻提示；
   - 提前终止（`TerminateRun`）→ 必填终止原因 → Run 转为 `terminated` → 原子同步原 `.md` `stage: terminated`（或回退并注明已终止，不再挂在主页今日待恢复）→ 自动切入复盘面板；
   - 重新开启（`ReopenRun`）→ Run 回到 `running` → 原子同步原 `.md` `stage: in_progress` → 主页与日历同步恢复「进行中」。
5. **ERP 可恢复错误**：
   - 快照 SHA-256 校验失败 / Run JSON 损坏 / 磁盘写满 → 严禁静默覆盖或丢弃实测数据，以克制模态框说明「文件受损位置 + 原 `.md` 设计完好 + 导出原始 JSON 备份/恢复」动作；
   - 外部修改了原设计 `.md` → 仅展示温和单行提示「设计已更新 · 本次执行仍沿用锁定基准（点击查看差异）」，绝不强行重置进行中数据。
6. **跨表面同步**：
   - **Run → 底栏多路计时坞**：运行/暂停中计时器实时投影（含倒计时/超时琥珀色）；
   - **Run → 日历日视图 & 右侧实时日程**：已完成的步骤叠加克制绿勾与实测耗时标签（如 `实 42m (+12m)`），进行中的步骤显示脉冲活动点；
   - **Run → 主页今日议程**：进行中实验优先置顶「继续执行：第 N 步（已完成 X/Y）」，已终止实验自动移出待恢复队列。

### 3.2 Run 生命周期与三方状态收敛真值表（权威单一契约）

| Run 动作 | `ScientificRun.Status` | 原 `.md` frontmatter `stage` | `plan_snapshot` | 主页今日议程 | 日历 / 侧栏投影 | 底部计时坞 |
|---|---|---|---|---|---|---|
| 仅切到 `执行` 预览 | 无 Run | 不变（`planned` / `draft`） | **不冻结** | 不变 | 计划态 | 无 |
| 点击「开始执行」 | `running` | `in_progress` | 冻结 SHA 写入 JSON + `.md` | 置顶「进行中」 | 活动脉冲点 | 就绪 |
| 点击「暂停」 | `paused` | `in_progress`（附 `run_paused` 投影） | 锁定不可变 | 标「已暂停 · 点击恢复」 | 暂停态 | 活跃计时自动暂停 |
| 点击「恢复执行」 | `running` | `in_progress` | 锁定不可变 | 恢复「进行中」 | 活动脉冲点 | 按需继续 |
| 点击「完成执行」 | `completed` | `completed` | 锁定不可变 | 移入「今日已完成」 | 灰化完成态 + 实测耗时 | 停止并清出活跃坞 |
| 点击「提前终止」 | `terminated` | `terminated`（或按 D2 约定） | 锁定不可变 | 移出待恢复，标「已终止」 | 终止标记（带原因悬停） | 停止全部计时器 |
| 点击「重新开启」 | `running` | **`in_progress`（修复断链！）** | 沿用原锁定快照 | 重新回到「进行中」 | 恢复活动脉冲点 | 可重新启动计时 |
| 电子签章封存（Seal） | 冻结只读 | `sealed` 标记 | 不可篡改硬校验 | 只读归档 | 只读不可拖改 | 禁止启动 |

---

## 4. 中环 · 内核架构、Go 接口与性能/安全预算

### 4.1 核心扩展接口（`internal/asterdoc/run_lifecycle.go`）
```go
// 1. 突发临时加步（不修改 FrozenDesignSource，仅追加至本次 Run）
type AdHocOpInput struct {
    AfterOpID   string // 空则追加至当前天次末尾
    Title       string
    ActionKind  string // "hands_on" | "wait"
    PlannedSec  int    // 可选，0 表示无固定计划时长
    DayOffset   *int
    Note        string
}
func AddAdHocRunOperation(run *ScientificRun, in AdHocOpInput, now time.Time) (*RunOperationRecord, error)

// 2. 步级异常/失败速记（不强制终止整次实验，可联动标孔或转入终止）
type StepFailureInput struct {
    OperationID string
    Reason      string
    Severity    string // "recoverable" | "step_failed"
    FlagWells   []string
    ContainerID string
}
func RecordRunStepFailure(run *ScientificRun, in StepFailureInput, now time.Time) error

// 3. 统一时间偏差 Δt 量化扩展（加入 RunReviewOpComparison）
type RunTimeDelta struct {
    PlannedSec int     `json:"plannedSec"`
    ActualSec  int     `json:"actualSec"`
    DeltaSec   int     `json:"deltaSec"` // ActualSec - PlannedSec
    DeltaPct   float64 `json:"deltaPct"`
    Overtime   bool    `json:"overtime"`
}
```

### 4.2 统一计时器投影接口（终结三套计时器割裂）
- 新增 `Vault.ListActiveRunTimers() []GlobalActiveTimer`，在 `VaultIndex` / `Shell` 层将 `ScientificRun` 活跃计时器、`.md` `timer@1` 计时器与独立 `BenchTimer` 聚合为唯一视图模型 `shell.GlobalTimerEntry`：
  - 每秒跳动**严格纯内存计算**（`RecoverLiveElapsedSec(status, startedAt, accumulatedSec, now)`），**绝不每秒写盘**；仅在 `start / pause / finish / amend` 四个状态跃迁点原子写盘；
  - 进程崩溃或系统休眠唤醒后，依靠持久化 `StartedAt`（RFC3339）+ `AccumulatedSec` 自动精确恢复真实已过秒数。

### 4.3 性能与科学安全预算
- Run 控制台单步切换 / 计时器每秒 Tick：局部 `ui.Dynamic` 仅重绘时钟数字区域（`< 0.5 ms`），**严禁每秒重建整个 `renderScientificRunConsoleInner`**；
- 包级临时缓存改造：将 `runConsoleRevByRun` / `runNoteDraftByKey` / `runReviewDiffCache` 收敛进 `app` 实例结构体字段（切换 Vault 或关闭文档时按 `relPath`/`runID` 自动回收）；
- **科学安全铁律**：
  1. 绝不把跨天两个计时器首尾拼接；
  2. 绝不把 `wait` 计入 `HandsOn` 汇总；
  3. 已完成步骤的任何数值更正必须写明原因并落入不可删除的 `Amendments` 审计链；
  4. 仪器读数导入严格保存原字节 SHA-256，污染孔仅加删除线与 `Excluded: true`，绝不抹除原始读数。

---

### 4.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2`（`ΔV`、`Δt` 显式单位与带符号修约）、`SCI-002.4` / `SCI-002.5`（冻结基线不篡改、临时加步不覆盖原计划）、`SCI-004.1`（实测数据默认不可静默抹除、更正留 ALCOA+ 审计链）、`SCI-005.1`（Run 前机械/试剂安全预检硬阻断）、`SCI-005.2`（统一「等待/人工操作/等待超时提醒」与冷静状态表达）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `FrozenDesignSource` / `DesignSnapshotSHA` | `StartScientificRun` | 折叠进阶（`⋯ → 溯源与基准快照`） | 默认台面隐藏 64 位哈希；SHA 不匹配硬告警 |
| `RunTimeDelta {PlannedSec, ActualSec, DeltaSec, DeltaPct, Overtime}` | `run_lifecycle_ui.go` | 主面板露出（复盘对比） | 统一显示 `Δ +12 m (+40%)`，区分提前/超时 |
| `DeltaVolumeUL` / `DeltaVolumePct` | `RunReviewOpComparison` | 主面板露出 | 走移液器分度修约（`<10 µL` 2 位、`≥10 µL` 1 位） |
| `AdHocOpInput`（突发临时加步） | `addAdHocRunOperation` | 主面板露出（`+ 临时加步…`） | 绝不修改 `FrozenDesignSource` |
| `Amendments` / `Excluded: true` | `run_lifecycle.go` | 主面板露出（留痕） | 污染孔只加删除线不删原始读数 |
| `Run.Status` ↔ `.md stage` ↔ 日历/主页 | `applyRunLifecycleTransition` | 主面板露出（四处同步） | 覆盖 `Start/Pause/Resume/Complete/Reopen/Terminate` |

3. **默认模式与台面心智声明**：默认仅浏览 `执行` 态不提前冻结快照；点击「开始执行」才冻结基准并升格 `in_progress`。计时器严格区分「人工操作」与「等待」，`wait` 绝不计入 `HandsOnMin`；突发离心/补液走 `+ 临时加步…`，确保台面真实过程与计划清晰对照。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 异常值行为 |
|---|---|---|---|
| 实测耗时 `ActualSec` / `Δt` | `s` / `min` / `h m`（`tnum`） | 整数分钟（超时 `< 10m` 显 1 位小数） | 休眠唤醒按 `StartedAt + AccumulatedSec` 恢复，零漂移 |
| 实测体积 `DeltaVolumeUL` | `µL` / `mL`（`tnum`） | `< 10 µL` 2 位小数、`≥ 10 µL` 1 位小数 | 留空显 `—`（未实测），严禁默认填充计划值伪造 `Δ=0` |
| 跳过原因 | 快捷胶囊 + 文本 | 原文留痕 | 允许备注原因；已执行步骤仅支持带原因「更正记录」 |

5. **真实湿实验台面演练（Bench Walkthrough）**：启动 qPCR 预混 Run（计划 `30m`）→ 开启 `2h` 等待计时并切去日历 → 临时加步「补离心 `12,000 ×g · 2 min`」→ 实际 `42m` 完成主步：复盘表如实输出 `Δ +12 m (+40%)` 与 `+ 临时加步`，冻结基准 SHA-256 1 字节未变；若重开该 Run，`.md` `stage`、日历与主页同步回到 `in_progress`。

---

## 5. 中环 · 前端八维完备契约

### ① 数据与 `5+N` 有限状态机
- `PreRunPreview`（未启动，防误触只读浏览）→ `Running` → `Paused`（锁定数值录入防误碰）→ `Completed`（默认落就地复盘） / `Terminated`（展示终止原因 + 复盘）→ `SealedReadOnly`（21 CFR Part 11 全只读）；
- 加载中展示轻量步骤骨架；空步骤设计文档（纯自由笔记无 `<step>`）仍允许启动「自由记录执行」，自动生成 1 个通用记录节点 + 支持随时 `+ 临时加步`。

### ② 交互、焦点、键盘与 `Esc` 退栈
- 桌面快捷键：`Ctrl+E`（设计 ↔ 执行互切）、`Space`（焦点不在输入框时启/停当前步计时器，需先明确防误触：仅在计时器卡片聚焦时生效）、`Esc`（收起临时加步弹层 / 跳过原因弹层 / 终止确认面板 / 溯源展开区）；
- 中文 IME 组合输入偏离说明、备注、复盘结论时，后台计时器每秒跳动**严禁打断 `TextArea` 焦点与输入法候选框**！

### ③ 防御式 MyGo 布局（4 视口 × 4 主题）
- **桌面（`3.2K / 1440 / 960`）**：居中 `MaxWidth(980)` 纸面流，单行精简顶条（~44px）；所有 `Label+Input`（实测用量、耗时补录、更正原因）原子成组防拆行（同 `FS-2026-005`）；
- **移动端（`402×874` / 戴手套台面场景）**：保留 `renderMobilePocketBenchNav` 与 `48dp` 底部主按钮，计时环居中大字 `tnum`，跳过/偏离/临时加步为 `44dp` 双列清晰触控区；输入卡锚定软键盘正上方；
- **4 主题**（含 OLED 纯黑）：禁止在页面内堆砌红/绿/橙粗边框横幅——仅保留 1 条克制状态提示，成功/偏离已记录统一走右上角半透明纸面轻提示（`Shell.PushToast`），清理 `run_lifecycle_ui.go` 中冗余的内联大面积警告框。

### ④ 错误恢复与原子 Undo
- 单步勾选/备注/临时加步删除（未完成前）支持一键撤销；已完成步骤受合规审计保护，不提供静默覆盖，改为明确「更正记录（留审计痕迹）」；
- 输入草稿（`actual-note` / `actual-vol`）在切换步骤或意外切 Tab 时保留，不丢失未提交的现场文字。

### ⑤ 文案与权威词汇红线
- 清理 `run_lifecycle_ui.go:4452` 中的 `"被动等待"` → 统一为 **「等待」**；`"操作计时"` → **「人工操作」**；
- 隐藏 `run-0001-20261229T...` 与 64 位 SHA-256 哈希，仅收归于 `⋯ → 溯源与基准快照详情` 中按需展开，默认台面零工程黑话；
- 所有偏差统一使用清晰符号 `Δ`（如 `Δ +12 m (+40%)`、`Δ -50 µL (-2.5%)`）。

### ⑥ 单真源、接口契约与生命周期
- 100% 遵守 `OwnedWrites` 铁律；计时器 `tickCtx.After(time.Second)` 注册 `ui.OnCleanup` 退出即停，绝不泄漏 goroutine；
- `run.Status` 变更全部经单一协调函数 `app.applyRunLifecycleTransition(relPath, run, nextStage)` 同步 `.md` + 刷新 `VaultIndex` + 刷新 `Shell.Experiments` + 刷新 `Shell.TodayAgenda`。

### ⑦ 横向兄弟组件清扫清单
- `run_lifecycle_ui.go`、`right_drawer.go`（`BenchTimer`）、`shell.go`（底栏全局多路计时坞）、`home.go`（今日议程继续运行卡片）、`calendar_day_view.go`（步骤完成状态投影）、`nousadapter/adapter_timer_run_vault_ui_cfg.go`（`run.*` / `timer.*` 动作）。

### ⑧ 六轴组合交叉矩阵（本 RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 计时器每秒跳动 × 偏离备注中文 IME 输入** | 计时器运行期间在底部备注框连续打中文拼音/换行：零丢焦、零打断 IME 候选框、CPU 不因每秒全树重建飙升 | `TestRun_LiveTimerTickDoesNotBreakIME` |
| **× 跨标签页 / 日历切换 × 多路并行等待计时** | 在 Run 中启动 2h「等待」计时后切到日历或另一实验：底栏多路计时坞持续准确跳动，超时弹出右上角轻提示，点击一键跳回该 Run 步骤 | `TestRun_TimerPersistsInGlobalDockCrossTab` |
| **× 突发临时加步 × 冻结快照完整性 × 复盘对照** | Run 中插入 1 个带 15m 计时器的临时步骤并完成后：`FrozenDesignSource` SHA-256 100% 不变；复盘清楚标记 `+ 临时加步`；点击「采纳回设计」原子追加 `<step>` 至原 `.md` | `TestRun_AdHocStepPreservesFrozenSnapshot` |
| **× 生命周期全回路（Start → Pause → Resume → Complete → Reopen → Terminate）** | 每一次状态跃迁后，Run JSON、原 `.md` frontmatter `stage`、主页今日议程与日历状态 4 处 100% 一致（彻底修复 `Reopen`/`Terminate` 断链） | `TestRun_ThreeWayStateConvergenceAllTransitions` |
| **× 左右分屏（左设计 / 右执行）× 修改原设计** | 左屏修改设计文本保存后：右屏正在运行的 Run 保持冻结基准不崩溃，仅温和提示「设计已更新 · 沿用锁定基准」，点击 Diff 准确展示行级差异 | `TestRun_SplitDesignEditWhileRunning` |
| **× 4 视口（含 402dp 手机戴手套）× 已封存只读** | 移动端 402dp 下主 CTA `≥48dp` 零裁切零越界；已封存实验打开默认只读复盘，所有写入/计时/跳过/加步按钮不可触发且后端硬拦截 | `TestRun_Mobile402AndSealedReadOnly` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：交付「`设计 ↔ 执行` 两态顶栏 + 就地 `台面操作 | 复盘对比` 分段 + `+ 临时加步` 轻抽屉 + 跳过/失败速记胶囊 + 底栏多路计时坞联动」可交互原型。
- **Phase 1（P0 状态收敛与计时统一）**：落地 `applyRunLifecycleTransition` 修复 `Reopen`/`Terminate` 三方状态断链；打通 `ScientificRun` 计时器接入全局底栏计时坞；统一「等待」术语；清理包级全局 map 至 `app` 实例。
- **Phase 2（P0/P1 真实台面能力补全）**：顶栏收敛为 `设计 ↔ 执行`（含就地复盘）；实现 `AddAdHocRunOperation` 与 `RecordRunStepFailure`；复盘补全时间偏差 `Δt` 量化与「写入复盘结论 / 采纳临时步骤回原 `.md`」。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 机器下限**：
  - 6 项六轴组合测试 + 8 行三方状态真值表测试在 `go test -race -count=1 ./...` 100% 通过；
  - `check_ui_hygiene.py` & `check_mygo_vet.py` **0 违规**（含禁用「被动等待」/「等待孵育」检查）；
  - `MYGO_CHECK_DAMAGE=1` 验证计时器每秒 Tick 仅刷新数字局部脏区。
- [ ] **L2 像素上限**：
  - 全链路实操一个多天（D0/D3）实验：开始执行 → 开等待计时切日历验证底栏计时坞 → 临时加步 → 跳过一步 → 录偏离与体积实测 → 完成后查就地复盘 `ΔV`/`Δt` 与原文 Diff；在桌面 `1440` + 手机 `402` × 4 主题 `@2x` 截图逐张审验。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 顶栏仍是「编辑\|实验\|回顾」三态；② 缺突发临时加步；③ Run 计时器离页后底栏计时坞看不到；④ `ReopenRun`/`TerminateRun` 未同步 `.md` `stage` 导致日历与主页状态撕裂；⑤ 写着「被动等待」 | 早期 Run 与底栏 `VaultTimers`/`BenchTimer` 分开演进，状态同步逻辑散落在各按钮回调中未收口 | 同步清扫 `right_drawer.go`、`home.go`、`calendar_day_view.go`、`adapter_timer_run_vault_ui_cfg.go` | 待落 `TestRun_*` 14 项测试 | 立项 `FS-2026-009` 原子活 RFC |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 Run 生命周期与复盘收敛落地**：`run_lifecycle_ui.go` 新增 `applyRunLifecycleTransition`（修复两处 `ReopenRun` 与 `TerminateRun` 及 `completeRunAndSyncStage` 日历刷新）、`computeRunTimeDelta`、`addAdHocRunOperation`、`verifyRunSnapshotIntact`、`computeRunConvergenceSummary`、内联 `+ 临时加步…` 面板、跳过原因快捷胶囊，并将「被动等待/操作计时」清扫为「等待/人工操作」 | — | `run_lifecycle_ui.go` | `TestRunConvergence_DeviationAdHocAndSnapshotImmutability`、`TestRunConvergence_ThreeWayStageTransitions`、`TestRunConvergence_ZeroBannedWaitTerminology`、`TestWave1_Step3_FullRunLifecycle` | `D3` 标 `[x]`；状态升为 `Partially Implemented (W3 Lifecycle/Ad-hoc/Δt Convergence L1 Verified) · M2 Pending` |
