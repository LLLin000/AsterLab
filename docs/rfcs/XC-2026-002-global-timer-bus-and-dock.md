# [XC-2026-002] 全局多路计时总线与底栏计时坞（RunWorkspace / `ScientificRun` / `.md` `timer@1` / `BenchTimer` 四源统一收敛）

- **状态**：`Partially Implemented (W2 Dock Fixes L1 Verified) · M2 Pending`（Wave 2 已修复桌面/移动底栏遮蔽与 `right_drawer.go` 术语残留；统一 `GlobalTimerBus` 与 `ScientificRun` 离页聚合待 Wave 2.5 / M2）
- **模板类型**：横切架构与跨表面状态总线（`XC-RFC`）
- **审计基线**：`AsterLab@697063d` · `AsterCore@466f28f`
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{shell.go, right_drawer.go, mobile.go, asternous.go}`
  - `AsterLab/prototypes/mygo-run/internal/runworkspace/{bench.go, view.go}`（`runs.TimerRecord` / `runs.ActiveTimer`）
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{run_lifecycle.go, wave3_run_lifecycle.go}` + `AsterLab/prototypes/mygo-run/run_lifecycle_ui.go`
  - `AsterLab/prototypes/mygo-run/internal/vault/{runs.go, index.go}`
  - `AsterLab/prototypes/mygo-run/internal/nousadapter/adapter_timer_run_vault_ui_cfg.go`
  - `AsterCore/asterdoc/timeline.go`（`RecoverLiveElapsedSec`）
- **双向关联 RFC**：
  - [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 人工操作/等待计时器）
  - [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（日历日视图显示运行中步骤脉冲）
  - [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`timer@1` 科学组件） · [`FS-2026-011`](FS-2026-011-home-dashboard.md)（主页今日进行中） · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md)（全端壳层 24px 底部状态栏与手机底栏 28px 迷你计时舱） · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（内嵌块与全局真源绑定）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "桌面/移动底栏多路计时显示与术语残留已修复并通过 L1；待 M2 落地统一 GlobalTimerBus。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "XC-002:D1"
    question: "底栏多路计时坞同时运行 ≥3 路计时器时如何收纳？"
    options:
      - "推荐：主位显最紧急 1 路 + 右侧 +N 磨砂浮层列表"
      - "在底栏并排铺开全部计时器"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面计时单一真源闭环** | `[~]` 部分落地 | **已做（Wave 2）**：修复 `shell.go` `else if` 遮蔽 `VaultTimers`、`mobile.go` 接入 `VaultTimers`+`BenchTimer`+`+N` 溢出、清理 `right_drawer.go` `incubation` 注释残留。**待做（M2）**：统一 `GlobalTimerBus` 接管 `ScientificRun` 离页计时与单次到点提醒（D1/D2 待收口） | 2026-12-30 |
| **中环 · 总线架构与六轴组合矩阵** | `8/8` 已就绪 | 明确 `GlobalTimerBus` Go 接口、完整状态机、壁钟恢复与持久化契约、0 写盘 1Hz 内存 Tick、兄弟清扫与权威词汇 | 2026-12-30 |
| **内环 · L1 机器下限** | `[~]` 底栏回归已过 | **已通过**：`internal/shell` `-race`（含 `shell.go`/`mobile.go` 底栏计时坞修复与 `right_drawer.go` 清理）及 `check_ui_hygiene.py` 0 违规。**待补（M2）**：`TestXC002_*` 四源统一总线并发/冷重启/零写盘 I/O 专项测试 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 桌面 24px 底栏多路计时坞 + 手机 28px 迷你计时舱在 4 视口 × 4 主题 `@2x` 审验 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 四套计时器割裂与遮蔽现状审计（`AsterLab@697063d` 精确源码证据）

1. **来源 A1：`runworkspace` 任务计时器（`internal/runworkspace/bench.go:38-140`, `view.go:37-46, 2546-2575, 2699-2743`）**
   - 经 `Callbacks.LoadTimers` / `SaveTimer` / `TimerAction` 驱动 `runs.TimerRecord`，投影到 `Shell.ActiveTimers []runs.ActiveTimer`（`shell.go:359`）；
   - **现状优势**：已接入桌面底栏 `renderDesktopTimerDockPill`（`shell.go:2019`）与手机迷你计时舱 `renderMobileMiniTimerCapsule`（`mobile.go:1899`），但只覆盖 `runworkspace` 模型，不覆盖 `ScientificRun`！
2. **来源 A2：`ScientificRun` 步骤计时器（`internal/asterdoc/run_lifecycle.go:985`, `wave3_run_lifecycle.go:194, 371`, `run_lifecycle_ui.go:2348-2378`）**
   - 持久化于 `.asterlab/runs/<runID>.json`（`vault/runs.go:32-63`），仅在 Run 控制台挂载期间靠局部 `tickCtx.After(time.Second, ...)` 刷新 `liveTickSig`；
   - **缺口**：切去任意其他文档、日历或储藏室后计时器从视野彻底消失；`VaultIndex.ActiveTimers()` 不扫描 `.asterlab/runs/*.json`；`shell/asternous.go:884-960` 的 `ActiveTimers` 适配器也完全漏掉了 `ScientificRun`！
3. **来源 B：`.md` 文档内嵌 `timer@1` 块（`internal/vault/index.go:54, 152, 2376`）**
   - 由 `VaultIndex.ActiveTimers()` 聚合至 `Shell.VaultTimers []vault.VaultTimerEntry`（`shell.go:628`）；
   - **缺口**：桌面底栏 `shell.go:2019-2022` 写了 `if len(s.ActiveTimers) > 0 { ... } else if len(s.VaultTimers) > 0 { ... }`，**一旦存在 `ActiveTimers` 就直接隐藏全部 `VaultTimers`**；手机底栏 `mobile.go:1899` 更只判断 `len(s.ActiveTimers) > 0`，完全忽略 `VaultTimers` 和 `BenchTimer`！
4. **来源 C：右抽屉独立 `BenchTimer`（`internal/shell/right_drawer.go:66-190, 1767-1852`）**
   - 持久化于 `<Vault>/.asterlab/bench_timer.json`，使用私有 `tickQueued` 500ms 轮询（`:1778-1790`），并在 `right_drawer.go:1717, 1742, 1852` 注释与文案映射（`:1709` `"incubation"`）中仍残留「孵育」旧概念；
   - **缺口**：`adapter_timer_run_vault_ui_cfg.go:29-145`（`timerAdapter`）只能直接读写 `bench_timer.json`，与 `ScientificRun` 存在两套执行/恢复口径。

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】底栏多路计时坞（桌面 `24px` / 手机 `28px`）同时运行 `≥ 3` 路计时器时如何收纳？**
   - **推荐方案**：底栏主位永远显示**剩余时间最短（或已超时最高优）的 1 路活跃计时器**（含状态点 + 简称 + `tnum` 倒计时/超时 `+03:12`），右侧紧跟 `+N` 胶囊；点击 `+N` 向上展开克制磨砂浮层列出全部并行计时器（按「已超时 → 即将到期 → 人工操作 → 等待 → 独立秒表」排序），每行支持一键「暂停/继续」「完成」「跳回所属步骤」。
   - **备选方案**：在底栏横向平铺最多 3 枚胶囊，超出折叠。
2. **【决策 D2】计时器到点（00:00）提醒策略**
   - **推荐方案**：到点自动切为**正计时超时模式（`+00:01` 琥珀色）**，推送 1 条右上角半透明轻提示（附「前往该步骤 / 完成计时」轻动作）+ 可选系统轻提示音（设置页可静音，移动端配 `Haptics.Success`），**绝不弹出打断当前写作的阻塞大模态框**。

---

## 2. 外环与中环核心契约：`GlobalTimerBus` 接口、状态机与持久化恢复

### 2.1 Go 接口与统一快照结构

```go
// AsterLab/prototypes/mygo-run/internal/timerbus/bus.go
package timerbus

import (
    "time"
    "github.com/egoist/mygo/ui"
)

type TimerSourceKind string

const (
    TimerSourceRun          TimerSourceKind = "run"           // 最高优：ScientificRun (.asterlab/runs/*.json)
    TimerSourceRunWorkspace TimerSourceKind = "run_workspace" // runworkspace 任务计时（runs.TimerRecord）
    TimerSourceDocModule    TimerSourceKind = "doc_timer"     // 文档 timer@1（无同步骤活跃 Run 时展示）
    TimerSourceBench        TimerSourceKind = "bench"         // 独立台面秒表（bench_timer.json）
)

type TimerStatus string

const (
    TimerIdle      TimerStatus = "idle"
    TimerRunning   TimerStatus = "running"
    TimerPaused    TimerStatus = "paused"
    TimerOvertime  TimerStatus = "overtime"  // 倒计时越过 PlannedSec 后正计时
    TimerCompleted TimerStatus = "completed"
    TimerCancelled TimerStatus = "cancelled"
)

type GlobalTimerEntry struct {
    Key              string          // run:<runID>:<opID> | rws:<runID>:<timerID> | doc:<relPath>:<modID> | bench:<id>
    Source           TimerSourceKind
    ActionKind       string          // 严格 canonical："hands_on" | "wait"（UI 仅显示「人工操作」/「等待」）
    Title            string
    DocRelPath       string
    RunID            string
    StepOrOpID       string
    Status           TimerStatus
    PlannedSec       int             // 0 表示纯正向秒表
    StartedAt        time.Time       // UTC 壁钟锚点；运行中休眠/冷重启无损恢复
    AccumulatedSec   int             // 历次运行累计秒数（仅在 pause/complete/start 时落盘）
    OvertimeNotified bool            // 单次到点提醒防重复标记（随状态落盘或按 Key 记忆）
    PhaseIndex       int             // 多段计时当前段索引（可选）
    PhaseCount       int             // 多段计时总段数（可选）
}

// TimerSourceAdapter 由各存储后端实现，Bus 自身不直接操作具体文件格式。
type TimerSourceAdapter interface {
    Kind() TimerSourceKind
    ListActive(now time.Time) []GlobalTimerEntry
    StartOrResume(key string, now time.Time) error
    Pause(key string, now time.Time) error
    Complete(key string, now time.Time) error
    Cancel(key string, now time.Time) error
    MarkOvertimeNotified(key string) error
}

// GlobalTimerBus 是底栏计时坞、手机迷你舱、主页今日进行中、日历脉冲与 AsterNous 的唯一权威真源。
type GlobalTimerBus interface {
    RegisterSource(adapter TimerSourceAdapter)
    // RefreshFromSources 仅在生命周期事件（启动、Run 变更、文档保存、动作提交）触发，禁止 1Hz 扫盘。
    RefreshFromSources(now time.Time)
    // TickClock 纯内存推进 ui.Signal[time.Time] 并检测新入 overtime 的条目（0 磁盘写）。
    TickClock(now time.Time) (newlyOvertime []GlobalTimerEntry)
    ActiveSnapshot(now time.Time) []GlobalTimerEntry // 已去重 + 优先级排序
    ClockSignal() *ui.Signal[time.Time]
    StartOrResume(key string, now time.Time) error
    Pause(key string, now time.Time) error
    Complete(key string, now time.Time) error
    Cancel(key string, now time.Time) error
    OnRunEnded(runID string, now time.Time) // Run 完成/终止时安全结算所有归属计时器
    OnJumpToSource(entry GlobalTimerEntry)  // 一键回跳至所属文档/执行态对应步骤
}
```

### 2.2 生命周期状态机

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> running : StartOrResume（写入 StartedAt=UTC now，落盘 1 次）
    running --> paused : Pause（AccumulatedSec+=delta, StartedAt=nil，落盘 1 次）
    paused --> running : StartOrResume（重置 StartedAt=UTC now，落盘 1 次）
    running --> overtime : TickClock 检测到 PlannedSec>0 且 Elapsed>=PlannedSec（内存切换 + 单次 Toast + 标 OvertimeNotified）
    overtime --> paused : Pause（保存超时累计秒数，落盘 1 次）
    overtime --> completed : Complete（写入 ActualSec=Elapsed，落盘 1 次）
    running --> completed : Complete（写入 ActualSec=Elapsed，落盘 1 次）
    paused --> completed : Complete（写入 ActualSec=AccumulatedSec，落盘 1 次）
    idle --> cancelled : Cancel
    running --> cancelled : Cancel / OnRunEnded（清理僵尸计时）
    paused --> cancelled : Cancel / OnRunEnded
    overtime --> cancelled : Cancel / OnRunEnded
```

### 2.3 持久化与冷重启壁钟恢复契约

| 来源 | 唯一持久化介质 | 落盘时机（严格零 1Hz I/O） | 恢复公式 |
|---|---|---|---|
| `ScientificRun` | `.asterlab/runs/<runID>.json`（`vault.SaveRun` 原子写 + SHA-256 校验） | 仅 `start / pause / complete / amend / run_end` | `coreasterdoc.RecoverLiveElapsedSec(status, startedAt, accumulatedSec, now)`（`timeline.go:139`）与 `RunTimerElapsedSec`（`run_lifecycle.go:985`） |
| `RunWorkspace` | 宿主 `Callbacks.TimerAction` 对应 Run 存储 | 仅显式 `TimerAction` | `runs.TimerRecord` 累计值 + 壁钟 `StartedAt` |
| `.md` `timer@1` | 纯 `.md` 区块（写回走 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)） | 仅用户显式起停/完成 | `VaultIndex.ActiveTimers()`（`vault/index.go:2376`）投影 |
| `BenchTimer` | `<Vault>/.asterlab/bench_timer.json`（`.tmp` + `os.Rename` 原子替换） | 仅 `start / pause / reset / advance / set` | `rem := BaseRemSec - int(time.Since(StartedAt).Seconds())`；冷重启若 `rem <= 0` 转 `overtime` 并仅推 1 次汇总提醒（绝不静默归零丢超时） |

### 2.4 不可违背的 5 条总线铁律
1. **零每秒写盘**：1Hz 时钟仅驱动 `timerClockSig` 做纯内存 `RecoverLiveElapsedSec` 计算；磁盘 I/O 严格只发生在显式状态跃迁瞬间；
2. **去重优先级**：`TimerSourceRun` > `TimerSourceRunWorkspace` > `TimerSourceDocModule` > `TimerSourceBench`；同 `(DocRelPath, StepOrOpID)` 存在活跃 Run 时，静态 `timer@1` 自动折叠让位；
3. **跨天隔离**：绝不跨天把 D0 与 D3 两个计时器首尾串联，也不在多段计时之间自动无确认混算「人工操作」与「等待」；
4. **单次到点提醒**：进入 `overtime` 时仅推送 1 次右上角轻提示并标记 `OvertimeNotified = true`，绝不每秒轰炸；
5. **人机同源**：`adapter_timer_run_vault_ui_cfg.go` 与 `shell/asternous.go:884` 的 `ActiveTimers` 统一改为直接委托 `GlobalTimerBus.ActiveSnapshot(time.Now())`。

---

### 2.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 时长精度与休眠防漂移 | `SCI-001.1`, `SCI-001.2` | 统一基于持久化 `StartedAt` + `AccumulatedSec` 计算 `RecoverLiveElapsedSec`，严禁依赖易漂移的内存计数器每秒写盘；显式区分「人工操作」与「等待」耗时 |
| 跨标签守护与冷静提醒 | `SCI-005.2` | 统一术语「等待」与「等待超时提醒」（禁「孵育超时/被动等待」）；底栏计时坞以克制色调提示超时，点击直跳对应步骤 |

---

## 3. 兄弟调用点清扫与六轴组合交叉矩阵

### 3.1 水平兄弟清扫表

| 源码位置 | 现状问题 | 对齐动作 |
|---|---|---|
| `internal/shell/shell.go:2019-2022` | `if len(s.ActiveTimers)>0 ... else if len(s.VaultTimers)>0` 互相遮蔽 | 统一读 `s.TimerBus.ActiveSnapshot(now)`，渲染主胶囊 + `+N` 浮层 |
| `internal/shell/mobile.go:1899, 1960` | 仅读取 `s.ActiveTimers`，完全漏掉 `VaultTimers`/`ScientificRun`/`BenchTimer` | 改为读 `s.TimerBus.ActiveSnapshot(now)` |
| `internal/shell/asternous.go:884-960` | 手工拼接 3 处且漏掉 `ScientificRun` `.asterlab/runs/*.json` | 统一委托 `s.TimerBus.ActiveSnapshot(now)` |
| `internal/shell/right_drawer.go:1709, 1717, 1742, 1852` | 私有 `tickQueued` 500ms 轮询；注释与解析映射残留 `incubation` / 孵育 | 迁移至 `TimerBus` 1Hz 信号；对外词汇统一「人工操作」/「等待」 |
| `run_lifecycle_ui.go:2348-2378` | 局部 `tickCtx.After(time.Second)` 卸载即失明 | 订阅 `s.TimerBus.ClockSignal()`，离页后底栏继续精确跳动 |
| `internal/nousadapter/adapter_timer_run_vault_ui_cfg.go:29` | 仅直连 `bench_timer.json` | 写操作经 `TimerBus` 路由到对应 `TimerSourceAdapter` |

### 3.2 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 跨标签页 / 切日历 / 切储藏室** | Run 内启动 1h「等待」计时后切去任意视图：底栏计时坞持续精准跳动，点击一键跳回原文档 `执行` 态对应步骤 | `TestXC002_RunTimerVisibleCrossAllTabs` |
| **× 系统休眠 / 进程冷重启恢复** | 记录 `StartedAt = T-45m` 后冷重启：启动首帧立即准确恢复已走 `45:00`，若已超计划时长则直接进入 `overtime` 并仅推 1 次提醒 | `TestXC002_WallClockRecoveryAfterRestart` |
| **× 四源并行与同步骤去重** | 同时存在 `ScientificRun` + 同文档 `timer@1` + 另一实验人工操作 + 独立秒表：同步骤静态 `timer@1` 自动去重，其余 3 路排序准确、暂停互不串态 | `TestXC002_MultiChannelPriorityAndDeduplication` |
| **× 每秒 Tick × 文档编辑器中文 IME 打字** | 底栏计时器每秒跳动仅脏标底栏时钟区域（`MYGO_CHECK_DAMAGE=1`），绝不触发编辑区重建或打断 IME 组合态 | `TestXC002_TickZeroInterferenceWithEditorIME` |
| **× Run 完成 / 终止 / 封存** | Run 完成或提前终止时 `OnRunEnded` 安全结算/清理所属全部活跃计时器，底栏零僵尸条目 | `TestXC002_RunEndCleansUpActiveTimers` |
| **× 4 视口（桌面 24px 底栏 / 手机 28px 迷你舱）× 4 主题** | `960px` 标题自动省略保 `tnum` 时间完整；手机 `402dp` 胶囊零裁切、OLED 下超时琥珀色清晰无刺眼红框 | `TestXC002_ResponsiveDockAndThemes` |

---

## 4. 内环验收与 PDCA 台账

- [~] **L1（Wave 2 底栏已修复，M2 总线待建）**：`internal/shell` `-race` 全绿（`shell.go` 独立 `status-vault-timer-pill`、`mobile.go` 聚合 `VaultTimers`/`BenchTimer`/`+N`、`right_drawer.go:1717,1742,1852` 注释对齐 `ActionWait`）；待 M2 落地 `GlobalTimerBus` 及 `TestXC002_*` 6 项专项测试 + 10 秒零写盘断言。
- [ ] **L2**：待 L2 实机像素审验（桌面 `1440/960` 底栏多路展开浮层 + 手机 `402` 迷你计时舱 4 主题 `@2x`）。

| 日期 / 版本 | 审计发现 | 根因 | 受益兄弟模块 | 新增回归用例 |
|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | Run 计时器离页后底栏不可见且无到点提醒；存在互不通气的计时器 | `ScientificRun`、`.md` `VaultTimers`、`BenchTimer` 各自演化 | `005E` / `007` / `009` / `011` / `022` | `TestXC002_*` |
| 2026-12-30 / `697063d` | ① 实查为 **4 套**计时模型（漏记 `internal/runworkspace` 的 `runs.TimerRecord`）；② `shell.go:2019-2022` 用 `else if` 导致 `ActiveTimers` 隐藏 `VaultTimers`；③ `mobile.go:1899` 完全漏掉 `VaultTimers`/`BenchTimer`；④ `shell/asternous.go:884` 漏掉 `ScientificRun` | 缺乏统一 `GlobalTimerBus` 聚合与去重接口 | `runworkspace` / `shell` / `mobile` / `asternous` / `nousadapter` | `TestXC002_MultiChannelPriorityAndDeduplication` |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 2 部分落地**：修复 `shell.go` `else if` 遮蔽与 `mobile.go` 漏 `VaultTimers`/`BenchTimer`，清理 `right_drawer.go` `incubation` 注释残留（保留 NL 解析别名映射「等待」）；`GlobalTimerBus` + `ScientificRun` 离页聚合留 M2 | — | `shell.go` / `mobile.go` / `right_drawer.go` | `internal/shell` `-race` 全绿（待 M2 补 `TestXC002_*`） |
