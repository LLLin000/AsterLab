# [XC-2026-002] 全局多路计时总线与底栏计时坞（Run / `.md` `timer@1` / 独立 `BenchTimer` 三源统一收敛）

- **状态**：`Audited · Ready for Review`（横切交叉机制 RFC · 依据 `WORKFLOW_AND_RELEASE.md` §1.5 交叉拆分规则独立建档）
- **模板类型**：横切架构与跨表面状态总线（`XC-RFC`）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{shell.go, right_drawer.go, mobile.go}`
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/run_lifecycle.go` + `AsterLab/prototypes/mygo-run/run_lifecycle_ui.go`
  - `AsterLab/prototypes/mygo-run/internal/vault/{runs.go, index.go}`
  - `AsterLab/prototypes/mygo-run/internal/nousadapter/adapter_timer_run_vault_ui_cfg.go`
  - `AsterCore/asterdoc/timeline.go`（`RecoverLiveElapsedSec`）
- **双向关联 RFC**：
  - [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 手操/等待计时器）
  - [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（日历日视图显示运行中步骤脉冲）
  - [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`timer@1` 科学组件） · [`FS-2026-011`](FS-2026-011-home-dashboard.md)（主页今日进行中） · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md)（全端壳层 24px 底部状态栏与手机底栏 28px 迷你计时舱） · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（内嵌块与全局真源绑定）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面计时单一真源闭环** | `[~]` 待审 | 终结 Run / `.md` / `BenchTimer` 三套割裂计时器；离页持续跳动 + 到点轻提示 + 一键回跳 | 2026-12-29 |
| **中环 · 总线架构与六轴组合矩阵** | `8/8` 已深审 | 0 写盘 1Hz 内存刷新、休眠恢复、跨天绝不首尾拼接、统一「等待/人工操作」词汇 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 并发多路计时 + 跨标签页跳转 + 休眠壁钟恢复 + 零每秒写盘 I/O 断言（`-race`） | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 桌面 24px 底栏多路计时坞 + 手机 28px 迷你计时舱在 4 视口 × 4 主题 `@2x` 审验 | — |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 三套计时器割裂现状审计（精确源码证据）

1. **来源 A：`ScientificRun` 步骤计时器（`run_lifecycle.go:985` / `run_lifecycle_ui.go:2348`）**
   - 持久化于 `.asterlab/runs/<runID>.json`，仅在当前 Run 控制台处于挂载状态时靠局部 `tickCtx.After(time.Second)` 驱动；
   - **缺口**：一旦用户切到另一个文档、日历或储藏室，Run 计时器从视野彻底消失，`VaultIndex.ActiveTimers()` 根本不扫 `.asterlab/runs/*.json`！超时也不会在全局任何表面提醒！
2. **来源 B：`.md` 文档内嵌 `timer@1` 块（`vault/index.go:2376`）**
   - 经 `VaultIndex.ActiveTimers()` 投影进 `s.VaultTimers`；
   - **缺口**：与来源 A 的 Run 计时器并列存在但无去重/主次归属，同一份实验开启 Run 后可能同时出现文档级与 Run 级混淆。
3. **来源 C：右抽屉独立 `BenchTimer`（`right_drawer.go:66-190, 1767` / `bench_timer.json`）**
   - 独立 JSON 文件持久化，拥有自己的 `Steps[]` 分段与 `tickQueued`；
   - **缺口**：`right_drawer.go:1852` 注释与部分文案仍残留「孵育」概念；且与底栏计时坞、AsterNous `timer.*` 之间存在两套读取口径。

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】底栏多路计时坞（桌面 `24px` / 手机 `28px`）同时运行 `≥ 3` 路计时器时如何收纳？**
   - **推荐方案**：底栏主位永远显示**剩余时间最短（或已超时最高优）的 1 路活跃计时器**（含状态点 + 简称 + `tnum` 倒计时/超时 `+03:12`），右侧紧跟 `+N` 胶囊；点击 `+N` 向上展开克制磨砂浮层列出全部并行计时器（按「已超时 → 即将到期 → 人工操作 → 等待 → 独立秒表」排序），每行支持一键「暂停/继续」「完成」「跳回所属步骤」。
   - **备选方案**：在底栏横向平铺最多 3 枚胶囊，超出折叠。
2. **【决策 D2】计时器到点（00:00）提醒策略**
   - **推荐方案**：到点自动切为**正计时超时模式（`+00:01` 琥珀色）**，推送 1 条右上角半透明轻提示（附「前往该步骤 / 完成计时」轻动作）+ 可选系统轻提示音（设置页可静音，移动端配 `Haptics.Success`），**绝不弹出打断当前写作的阻塞大模态框**。

---

## 2. 外环与中环核心契约：统一 `GlobalTimerBus`

```go
type TimerSourceKind string
const (
    TimerSourceRun        TimerSourceKind = "run"        // 最高优：ScientificRun 步骤计时
    TimerSourceDocModule  TimerSourceKind = "doc_timer"  // 文档 timer@1（仅在无同步骤活跃 Run 时显示）
    TimerSourceBench      TimerSourceKind = "bench"      // 独立台面秒表（无文档归属）
)

type GlobalTimerEntry struct {
    Key            string          // 唯一稳定键：run:<runID>:<opID> | doc:<relPath>:<modID> | bench:<idx>
    Source         TimerSourceKind
    ActionKind     string          // 严格 canonical："hands_on" | "wait"（UI 一律显示「人工操作」/「等待」）
    Title          string
    DocRelPath     string
    RunID          string
    StepOrOpID     string
    Status         string          // "running" | "paused" | "overtime"
    PlannedSec     int
    StartedAt      time.Time       // 壁钟锚点，休眠唤醒无损恢复
    AccumulatedSec int
    OvertimeNotified bool          // 防重复刷屏 Toast
}
```

### 不可违背的 5 条总线铁律
1. **零每秒写盘**：1Hz 时钟 Tick 仅在 UI 主线程驱动全局 `timerClockSig` 做纯内存 `RecoverLiveElapsedSec` 计算；磁盘 I/O 仅发生在 `start / pause / finish / reset` 显式动作瞬间；
2. **去重优先级**：当某实验启动了 `ScientificRun` 时，同文档同步骤的静态 `timer@1` 自动让位于 `TimerSourceRun`，底栏绝不出现重复双条；
3. **跨天隔离**：绝不跨天自动把 D0 与 D3 两个计时器首尾串联；
4. **单次到点提醒**：每路计时器进入超时仅推送 1 次右上角轻提示（记 `OvertimeNotified = true`），绝不每秒轰炸；
5. **人机同源**：AsterNous `read("timer://active")` 与 `act("timer.*", ...)` 直接读写本总线同一真源。

### 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 跨标签页 / 切日历 / 切储藏室** | Run 内启动 1h「等待」计时后切去任意视图：底栏计时坞持续精准跳动，点击一键跳回原文档 `执行` 态对应步骤 | `TestXC002_RunTimerVisibleCrossAllTabs` |
| **× 系统休眠 / 进程冷重启恢复** | 记录 `StartedAt = T-45m` 后冷重启：启动首帧立即准确恢复已走 `45:00` 并正确判定是否超时 | `TestXC002_WallClockRecoveryAfterRestart` |
| **× 多路并行（Run 等待 + 另一实验人工操作 + 独立秒表）** | 3 路并发时底栏高优排序准确、展开浮层互不串态、暂停其中 1 路不影响另 2 路 | `TestXC002_MultiChannelPriorityAndIsolation` |
| **× 每秒 Tick × 文档编辑器中文 IME 打字** | 底栏计时器每秒跳动仅重绘底栏时钟局部区域（`MYGO_CHECK_DAMAGE=1`），绝不打断编辑区 IME 组合态与焦点 | `TestXC002_TickZeroInterferenceWithEditorIME` |
| **× Run 完成 / 终止 / 封存** | Run 完成或提前终止时，所属全部运行中计时器自动安全结算并从底栏活跃坞移除，不留僵尸计时 | `TestXC002_RunEndCleansUpActiveTimers` |
| **× 4 视口（桌面 24px 底栏 / 手机 28px 迷你舱）× 4 主题** | 窄屏 `960px` 标题自动省略保 `tnum` 时间完整可见；手机 `402dp` 胶囊零裁切、OLED 下超时琥珀色清晰无刺眼红框 | `TestXC002_ResponsiveDockAndThemes` |

---

## 3. 内环验收与 PDCA 台账

- [ ] **L1**：`TestXC002_*` 6 项组合测试在 `go test -race` 全绿；断言运行 10 秒 0 次磁盘写入；`check_ui_hygiene.py` 0 违规。
- [ ] **L2**：桌面 `1440/960` 底栏多路展开浮层 + 手机 `402` 迷你计时舱在 4 主题 `@2x` 真实截图审验。

| 日期 / 版本 | 审计发现 | 根因 | 受益兄弟模块 | 新增回归用例 |
|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | Run 计时器离页后底栏不可见且无到点提醒；全仓存在 3 套互不通气计时器 | `ScientificRun` 计时器、`.md` `VaultTimers`、`BenchTimer` 各自独立演化 | `005E` / `007` / `009` / `011` / `022` | `TestXC002_*` |
