# [FS-2026-007] 三级主日历（月 / 周 / 日并行泳道、未排期白块拖入与跨天 D0/D3/D7 平移）

- **状态**：`Partially Implemented (P0/W2 L1 Verified) · M2 Pending`（Wave 1 + Wave 2 已落地月视图 3 轨+溢出、`<step date>` 级联平移、自适应 24h+折叠带、日视图 sticky 时间轴、空白拖选/双击 3 出口浮卡与周视图已排期块拖移；月视图跨度带拖拽、`Alt` 级联显式步与键盘快捷切换待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{calendar.go, calendar_day_view.go}`
  - `AsterLab/prototypes/mygo-run/vault_host.go`（`rescheduleExperiment` / `shiftDocScheduleDateAnchors` / `wireScientificNotebookV2Callbacks`）
  - `AsterLab/prototypes/mygo-run/internal/nousadapter/adapter_calendar.go`
  - `AsterCore/schedule/schedule.go` + `AsterCore/asterdoc/{steps.go, timeline.go}`
- **对标标杆**：Notion Calendar（时间轴丝滑直操、拖选时段、磁吸鬼影、零垃圾文件） + Fantastical（跨天跨度带与清晰层级） + Benchling（多天实验周期 `D0/D3/D7` 与人工操作 vs 被动等待并行排班）
- **关联横切 RFC**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回纯 `.md` 最小字节补丁与统一 Undo 仲裁） · [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（全局多路计时总线） · [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)（试剂/动物房日程投影单一真源） · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（内嵌 `schedule_calendar` 块与主日历双向绑定） · [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧边栏实时日程）

```yaml rfc-status
module: "日程与台面执行"
ceo_summary: "月/周/日视图与右抽屉排期已在 Windows 实机像素验收通过（#152 l2-07/l2-10）；待 M2 补齐月跨度带拖拽与级联步（L1 仍 partial）。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: done
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "007:D3"
    question: "日视图拖拽某步时间时，同天后续步骤如何联动？"
    options:
      - "推荐：默认仅改目标步 + 链式自然顺推，按住 Alt 级联显式步"
      - "始终级联平移同天全部后续步骤"
verified_commit: "5785b0f"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` P0/W2 已落地 | **已做（W1/W2）**：月视图 3 轨+溢出、`shiftDocScheduleDateAnchors` 平移 `<step date>`、自适应 24h+`☾ 00–07`/`☾ 22–24` 折叠带、日视图 sticky 时间轴、空白拖选/双击 3 出口锚定浮卡（零根目录碎片，`D1/D2` 已落地）与周视图已排期块拖移+`Esc` 取消。**待做（M2）**：月视图跨度带拖拽平移（`D4`）、日视图 `Alt` 级联显式步（`D3`）与 `M/W/D/T` 快捷键 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 8 项真代码开环缺口（早/夜截断、周视图只读块、`<step date>` 漏平移、跨度带缺拖拽/溢出、拖选时段缺位） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W1/W2 核心已通过 | `TestMonthSpanPackingThreeTracksAndOverflow_FS2026007` + `calendar_w2_test.go`（8 项全绿）+ `TestShiftDocScheduleDateAnchors_MixedStepAndAsterlab` `-race` 全绿；`check_ui_hygiene.py` / `check_mygo_vet.py` 0 违规；*待 M2 补月视图跨度带拖拽与基准测* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 × 月/周/日三视图 `@2x` 真实截图审验 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **月视图多天跨度带** | `calendar.go:1765, 2134-2259` 已实现 `max(date+duration, 最大步骤日)` 跨度计算、单周切段圆角、步骤日 `D0/D3/D7` 节点标尺、淡黄撞车底色提示 | ① `packMonthWeekSpans(..., 2)`（`L1840`）硬限制 2 条轨，第 3+ 条多天实验**静默消失无 `+N` 溢出提示**；② 跨度带 `bandBtn`（`L2173`）**不可拖拽平移且无右键菜单**（仅单日 pill 支持 `Shift` 级联拖放） | **P0** |
| **周视图待定时区 & 拖入时间轴** | `calendar.go:2689-2728, 3651-3780` 已实现顶部半透明白底虚线「待定时」胶囊、向下拖拽 30 分钟磁吸鬼影、松手写回 frontmatter `date` + `start_time` 并同步清除今日待安排 | ① `resolveDropTarget`（`L3698`）直接使用滚动内部 `weekAxisBounds` 未裁剪可视区，拖拽至视口边缘**不支持自动滚屏**；② `OnCalendarSetStartTime` 写入后**无单步撤销** | **P1** |
| **周视图已排期色块** | `calendar.go:2829-3165` 已实现扫描线区间重叠分栏（最多 2 栏 + `+N 项` 溢出按钮）、左缘人工操作/等待比例色条 | **周视图所有已排期色块均为纯点击打开按钮（`L2984-3123`）**：无法上下拖改 `start_time`、无法左右跨列拖改日期、无法拖底边改时长、**无右键上下文菜单** | **P0** |
| **时间轴空白处交互（拖选时段）** | 周视图 `calendar.go:3172` 仅支持**双击空白格**触发 `OnCreateForDateTime`；日视图 `calendar_day_view.go:1265` **空白处零响应** | ① 周视图双击直接调用 `createBlankExperimentAt("", ymd, hhmm)`（`vault_host.go:3831`），**在 Vault 根目录直接造出无时长、无课题归属的 `未命名实验.md` 碎片**，违背 `PRODUCT_AND_UX.md` 铁律；② 周/日视图均**完全缺失「拖拽框选时间段」**与「向已有实验追加 `<step>`」入口 | **P0** |
| **日视图并行泳道与直操** | `calendar_day_view.go:460-771, 1037-2307` 已实现按实验分泳道、实心操作 vs 虚线透明「等待」空档 vs 0 高检查点刻线（带 `+15m` 与下拉手柄）、`hands_on × hands_on` 淡黄重叠带、拖拽改 `at` / 底边改 `duration`（15m 磁吸 / `Shift` 5m 精调）及右键菜单 | ① **时间轴硬编码 `07:00–22:00`**（`L23-24, 1737` 及 `calendar.go:2639, 2846`），早于 `07:00` 或晚于 `22:00` 的步骤被**直接 `return` 静默丢弃**；② 日视图未排期芯片拖入时间轴时鬼影横跨全宽（`L1441`），未对齐目标泳道；③ 拖拽改 `duration` 仅改单步，对同天无显式 `at` 的下游链式步骤未给出明确顺推视觉预览 | **P0** |
| **跨天 `D0/D3/D7` 级联平移** | `vault_host.go:1883-1944` 已实现 `cascade:YYYY-MM-DD` 平移 frontmatter `date`、```` ```asterlab ```` 块内日期键与关联动物房笼卡里程碑 | **`shiftDocScheduleDateAnchors`（`vault_host.go:1769-1810`）只扫了 ```` ```asterlab ```` 围栏块，完全漏掉正文 `<step date="YYYY-MM-DD">` 显式日期属性**！导致混合使用 `day="3"` 与 `date="2026-08-08"` 的多天实验平移后日期撕裂 | **P0** |
| **跨表面数据一致性** | `calendar.go:464` 消费已落盘 `s.Experiments` + `s.CalendarEvents`（试剂临期/动物房） | ① 主日历未合入正在编辑的 `LiveDocSchedule`（分屏一边改 `.md` 一边看主日历有延迟且与右侧栏不一致）；② `editDocAtomic`（`vault_host.go:3682`）传 `takeEditSnapshot=false`，日历拖拽改期后**无法按 `Ctrl+Z` 撤销**；③ 拖拽未接入统一「右上角轻提示 + 撤销」反馈 | **P1** |
| **全局快捷键与退栈** | `calendar.go:699, 720` 已支持 `Esc` 取消周/日视图拖拽 | 缺少键盘切换视图（`M`/`W`/`D` 或 `1`/`2`/`3`）、`T` 回到今天、`←`/`→` 翻周期（焦点不在输入框时） | **P2** |

### 1.2 待拍板设计决策（需用户确认）

> 以下 4 项存在产品取舍，已给出推荐方案，请用户在评审时拍板：

1. **【决策 D1】周 / 日视图空白时间轴「拖拽框选时间段（Drag-to-Schedule）」要不要做？松手后落点是什么？**
   - **推荐方案（强烈建议做）**：支持在周视图某天列或日视图泳道/空白区**按住垂直拖拽框选 `[start_time, end_time]`**（默认 15 分钟磁吸，按住 `Shift` 5 分钟精调，位移 `< 12px` 不触发以防误触）。**严禁松手就自动在根目录新建 `未命名实验.md`**！松手后在选区旁弹出极轻锚定浮卡（`Popover`，`Esc` 直接取消无任何磁盘写入），仅提供 3 个清晰去向：
     1. **向已有实验追加 `<step>`**（日视图落在某实验泳道内时自动预选该实验，直接写入 `<step at="10:00" duration="90m">...</step>`，**0 垃圾文件**）；
     2. **排入待定时实验**（从当前 Vault 有日期/未定时实验中一键选定，写入其 `date` + `start_time`）；
     3. **新建实验笔记**（要求选定目标课题文件夹 + 标题，回车才落盘）。
   - **备选方案**：不做拖拽框选，保留双击弹出上述锚定浮卡（但仍必须废除当前双击静默建根目录碎片文件的行为）。
2. **【决策 D2】`07:00–22:00` 之外的早间/夜间步骤如何展示？**
   - **推荐方案（动态自适应 24h + 折叠早/夜静默带）**：画布数据域永远覆盖 `00:00–24:00`，绝不静默丢弃任何步骤；默认视口初始滚动锚定在 `08:00`（或当日首个步骤前 30 分钟）；若当日在 `00:00–07:00` 或 `22:00–24:00` 无步骤，将早/夜区视觉轻柔压缩为可点击展开的紧凑折叠带（含夜间琥珀色标记），一旦存在早/夜步骤自动无损展开对应时段。
   - **备选方案**：恒定展示完整 `00:00–24:00` 24 行，初始自动滚至 `08:00`。
3. **【决策 D3】日视图拖拽调整某一步的 `at` 或 `duration` 时，同天后续步骤如何联动？**
   - **推荐方案（默认仅改目标步 + 链式自然顺推 + `Alt` 级联显式步）**：
     - 后续没有显式 `at` 属性的链式 `<step>` 随前步结束时间自动顺推（符合 `<step>` 语义，不篡改原文）；
     - 后续已写显式 `at="14:00"` 的步骤**默认保持原锚点不动**（若产生碰撞由系统轻柔提示），仅当用户**按住 `Alt` 拖拽**时才连带顺延同实验同天后续全部显式 `at` 步骤。
   - **备选方案**：始终自动顺推同实验同天所有后续步骤的 `at`。
4. **【决策 D4】月视图跨度带拖拽与默认级联策略**
   - **推荐方案**：月视图跨度带显示上限提升至 **3 条轨 + 溢出 `+N 项` 浮层**；允许直接拖拽跨度带（或首日 `D0`）到新日期——**默认即执行整实验平移（改 `date` 并级联平移显式 `<step date>` 与 ```` ```asterlab ```` 锚点；若存在关联动物房笼卡里程碑，弹出轻量二次确认或 Toast 附「同步平移笼卡 / 撤销」动作）**，不再强依赖难以发现的 `Shift` 隐式修饰键。
   - **备选方案**：保留普通拖只改 `date`、`Shift` 拖才级联的隐藏键策略。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **三级缩放职责绝对清晰**：
   - **月视图（宏观周期）**：看清多天实验周期带（`D0/D3/D7`）、科研撞车密度（仅统计 `hands_on × hands_on` 冲突）与动物房/试剂关键节点；
   - **周视图（排期统筹）**：通过顶部半透明待定时区白块拖入、色块直接拖移/调时、空白拖选排期，完成一周内多实验的高层排布；
   - **日视图（台面并行泳道）**：把当天全部并行实验按独立泳道展开至 `<step>` 粒度，清晰区分实心操作、虚线透明「等待」空档与检查点刻线，利用等待空档插空并行，直接拖拽调参并原子写回纯 `.md`。
2. **零碎片、零静默丢数据、100% 可撤销**：绝不在 Vault 根目录制造垃圾文件；绝不静默丢弃 `07:00–22:00` 以外的步骤；每一次日历直操均可单步 `Ctrl+Z` 或点击轻提示「撤销」无损回退。

### 明确不做（Non-Goals）
- 不做日历内长文本/孔板/表格直接编辑（内容编辑归科学笔记 `TabFile`，日历只操作时间与模式原语）。
- 不做第三方 CalDAV / Google Calendar 双向云同步（本地纯 `.md` 为唯一真源；只读 `.ics` 订阅/导出另行评估）。
- 不做无日期普通文献笔记的强制入历（未写 `date` 且非 `in_progress` 的普通 `.md` 绝不污染日历）。

---

## 3. 外环：面包板业务流（6 步闭环）+ 权威语法契约

### 3.1 六步业务回路（Places → Affordances → Connections）

| 闭环阶段 | 触点 / 界面位置（Places & Affordances） | 契约行为与连接（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | 左轨「实验日程」Tab / 右侧栏「展开完整日历」/ `Ctrl+P` 跳转；顶栏 `月 \| 周 \| 日` 切换、`< 今天 >`、`+ 新建`、`⋯` 域筛选（实验/试剂/动物房） | 任一拖拽开始时自动关闭 `DayPopover` 与右键菜单；任意弹窗（`Ctrl+O`/`Ctrl+P`/同步冲突）打开时立即取消并屏蔽时间轴悬停线与拖拽 |
| **2. 前置防呆** | 拖拽启动阈值（移动 `≥ 6px`、空白拖选 `≥ 12px`）；已封存（21 CFR Part 11 Sealed）文档拦截 | 对已封存实验：拖拽手柄隐藏、指针为默认箭头，强行拖放/右键改期弹出克制轻提示「已电子签章锁定，只读不可改期」且零写盘 |
| **3. 过程反馈** | 拖拽中 `DrawOver` GPU 渲染半透明虚线鬼影 + 左侧时间轴实时时间胶囊（`tnum`）+ 冲突带实时重算；跨天平移 `>300ms`（含大库多文件检查）展示进度并支持 `Esc` 取消 | `Esc` 在任何拖拽瞬间立即回滚至初始位置，0 副作用；拖拽靠近 `ScrollView` 上下 `36px` 边缘触发平滑自动滚屏（最高 `420 px/s`） |
| **4. 终态收敛（原子写回纯 `.md`）** | 松手提交唯一走 `AsterCore/asterdoc` 原子写回（`PatchFrontmatterSchedule` / `UpdateStepTagAttrsInSource` / `InsertStepBlockInSource` / `ShiftExperimentScheduleCascade`） | 一次拖拽仅产生 **1 次原子写盘** + **1 条可撤销快照**；写盘成功后右上角单行轻提示（如 `已调整至 10:30 · 45m [撤销]`），绝不停留在内存改了磁盘没改的中间态 |
| **5. ERP 可恢复错误** | 文件被外部删除 / 磁盘只读 / `<step>` ID 已失效 / 同步冲突 | 立即回滚内存投影至磁盘真源，并给出三段式中文提示（出了什么事 + 本地原笔记是否安全 + 下一步动作如「刷新日程」或「打开原文件」） |
| **6. 跨表面同步** | 主日历 ↔ 右侧边栏实时日程 ↔ 打开中的 `.md` 编辑器/分屏 ↔ 主页今日议程 ↔ 动物房笼卡里程碑 ↔ AsterNous `calendar://` | 同一 `commitDocumentEdit` 通道广播变更；若目标 `.md` 正打开在编辑器中，采用最小字节范围补丁同步（不重建整树、不丢焦，见 `FS-2026-008`） |

### 3.2 日历 ⇄ 纯 `.md` 权威映射标准表（8 列）

| # | 日历操作 | 写回目标位置 | 写入前示例 | 写入后标准 `.md` | 兼容性与向后兜底 | Undo 粒度 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 周/日待定时白块拖入时段 | Frontmatter | `date: 2026-08-05` | `date: 2026-08-05`<br>`start_time: "10:30"` | 兼容旧键 `scheduled_date`，写回优先保留原键名 | 单步原子 | `TestCal_WeekUntimedDropToSlot` |
| 2 | 周视图已排期块拖改日期/时间 | Frontmatter | `date: 2026-08-05`<br>`start_time: "09:00"` | `date: 2026-08-06`<br>`start_time: "14:00"` | 保留其余全部 YAML 字段顺序与注释 | 单步原子 | `TestCal_WeekTimedBlockDragMove` |
| 3 | 日视图拖拽步骤底边 / 检查点下拉 | 正文 `<step>` 开标签 | `<step id="s1" at="09:00">` | `<step id="s1" at="09:00" duration="45m">` | 无 `id` 时按行号稳定定位并补最小属性 | 单步原子 | `TestCal_DayStepResizeDuration` |
| 4 | 日视图垂直拖拽步骤主体 | 正文 `<step>` 开标签 | `<step id="s1" at="09:00" duration="30m">` | `<step id="s1" at="10:15" duration="30m">` | 同步保留 `day` / `mode` 等既有属性 | 单步原子 | `TestCal_DayStepDragMoveAt` |
| 5 | 切换步骤「人工操作 / 等待」 | 正文 `<step>` 开标签 | `<step id="s2" duration="2h">` | `<step id="s2" duration="2h" mode="wait">` | 严格写 canonical `hands_on` / `wait` | 单步原子 | `TestCal_DayStepToggleMode` |
| 6 | 时间轴拖选 → 追加步骤到已有实验 | 正文末尾或对应 `day` 末步后 | `</step>` | 插入 `<step day="N" at="14:00" duration="1h" mode="hands_on">\n...\n</step>` | 前后自动保空行，绝不破坏既有 ` ```asterlab ` 围栏 | 单步原子 | `TestCal_DragRangeAppendStep` |
| 7 | 跨天平移（`D0` 整体改期 `Δd` 天） | Frontmatter + `<step date>` + `asterlab` 锚点 | `date: 2026-08-05` + `<step date="2026-08-08">` | `date: 2026-08-07` + `<step date="2026-08-10">` | `day="3"` 相对偏移自动随 `date` 偏移；历史 `actual_at`/`started_at` **严禁被改** | 单步原子（含关联笼卡） | `TestCal_CascadeShiftAllAnchors` |
| 8 | 清除排期日期 | Frontmatter | `date: 2026-08-05`<br>`start_time: "09:00"` | 移除 `date` 与 `start_time` | 笔记回归纯净普通 `.md`，不删文件 | 单步原子 | `TestCal_ClearScheduleDate` |

---

## 4. 中环 · 内核架构、算法与性能/安全预算

### 4.1 统一日历投影引擎（消除主日历与右侧栏双轨分叉）
- 将当前分散在 `calendar.go`、`calendar_day_view.go`、`right_calendar_drawer.go` 中的 3 套投影逻辑收敛至单一纯函数投影入口：
  ```go
  // AsterCore/schedule 或 internal/shell/calendar_projection.go
  type CalendarProjectionInput struct {
      Experiments   []ExperimentItem
      LiveDoc       *LiveDocCalendarSnapshot // 正在编辑文档的内存实时态（带 IsDraftPreview 标记）
      DomainEvents  []schedule.Event         // 试剂临期 / 动物房里程碑（只读）
      Filter        schedule.Filter
      RangeStartYMD string
      RangeEndYMD   string
  }
  ```
- **唯一时间解析红线**：全链路 100% 使用 `time.ParseInLocation("2006-01-02", ..., time.Local)`，彻底杜绝 UTC ±8h 跨日漂移。

### 4.2 核心排布算法契约
1. **月视图多天跨度带装轨（Interval Graph Track Packing）**：
   - 按 `startYMD` 升序、跨度天数降序贪心分配 `track ∈ [0, 2]`（最多 3 轨）；超出 3 轨的实验计入当日 `overflowSpans`，在单元格底部合并计入 `+N 项` 浮层，**绝不静默消失**。
2. **周视图扫描线重叠算法（Sweep-Line Connected Components）**：
   - 保留现有 `wkOverlapComp` 连通分量算法（`calendar.go:2870`），最大并排 2 栏 + `+N 项` 溢出按钮；新增已排期块的垂直拖拽与跨列日期拖拽状态机 `weekTimedDragState`（与 `weekUntimedDragState` 互斥）。
3. **日视图多实验并行泳道与冲突带**：
   - 1–4 泳道自适应等分宽度；`> 4` 泳道（移动端 `> 2`）启用横向 `ScrollView`（固定左侧时间轴 gutter 不随横向滚走，当前 `calendar_day_view.go:1461` 横滚时连时间轴一起滚走是已知缺陷，需改为 sticky gutter！）；
   - **科学冲突判定铁律**：仅当两个不同实验泳道在 `[s, e)` 上同时处于 `ActionHandsOn` 且 `DurationMin > 0` 时绘制淡黄冲突带；`hands_on × wait` 与 `wait × wait` 永远为 **0 冲突**。
4. **全 24h 可达与自适应折叠带**：
   - `resolveDayHourBounds(lanes, liveDrag)`：默认工作窗 `07:00–22:00`；若存在 `< 07:00` 或 `> 22:00` 的步骤，自动扩展对应边界至覆盖全部步骤（留 30 分钟余量）；无早/夜步骤时在顶/底显示 24px 淡灰折叠带（`00:00–07:00` / `22:00–24:00`），点击或拖拽悬停 400ms 自动展开。

### 4.3 性能与科学安全预算

| 指标 | 预算上限 | 验证手段 |
|---|---|---|
| 1,000 份实验 Vault 月视图切换/重算 | `< 8 ms`（P95） | `BenchmarkCal_MonthProject1000Exps` |
| 周/日视图拖拽悬停重绘帧耗时 | `< 2 ms`（仅触发 `axisBox.Repaint()`，**0 次整窗 Rebuild**） | `MYGO_CHECK_DAMAGE=1` + `BenchmarkCal_DragRepaint` |
| 跨天平移改写单文件（含 50 个 `<step>`） | `< 5 ms` | `BenchmarkCal_CascadeShiftDoc` |
| 科学安全红线 | ① 严禁将 `wait` 计入 `HandsOnMin`；② 严禁改写历史 `actual_at`/`started_at`；③ 严禁为无时长检查点捏造高度（保持 0 高刻线） | 单测硬断言 |

---

### 4.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1`（显式本地时区与时间单位）、`SCI-001.2`（`15m / 5m` 排期分度与时长可读修约）、`SCI-002.5`（零静默丢步与历史时间戳不可篡改）、`SCI-005.2`（平静克制视觉反馈与零工程 ID 泄漏）、`SCI-005.3`（已封存实验不可改期）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `startYMD` / `endYMD`（本地 `time.Local`） | `CalendarProjectionInput` | 主面板露出 | 严禁 UTC 解析造成 ±8h 跨日偏移 |
| `ActionHandsOn` vs `ActionWait` | `asterdoc.Step` | 主面板露出（实心 vs 虚线） | 仅 `hands_on × hands_on` 计入冲突带 |
| `shiftDocScheduleDateAnchors`（`date` / `<step date>` / `asterlab`） | `vault_host.go` | 主面板露出（整实验平移） | 历史 `actual_at` / `started_at` **明确不修改** |
| `resolveDayHourBounds`（`00:00–24:00` 折叠带） | `calendar_day_view.go` | 折叠进阶（`☾ 00–07` / `☾ 22–24`） | 有早/夜步骤时自动无损展开 |
| `Locked / Sealed` 状态 | `21 CFR Part 11` | 主面板露出（禁用拖拽手柄） | 强行拖拽拦截并给平静轻提示 |

3. **默认模式与台面心智声明**：默认工作窗 `07:00–22:00`（无早/夜步骤时折起静默带）、默认 `15m` 吸附（`Shift` 切 `5m` 精调），空白拖选松手仅弹 3 出口锚定浮卡，绝不在根目录静默创建碎片实验笔记。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 步骤开始时间 `at` | 本地 `HH:MM`（`tnum`） | 24h 制零补齐（如 `08:30`） | 缺失 `at` 按链式顺序自然顺推，不写死 `09:00` |
| 持续时长 `duration` | `min` / `h m`（`tnum`） | `< 120m` 显整数分钟，`≥ 120m` 显 `h m` | 检查点 `duration=0` 保持 0 高刻线，绝不捏造高度 |
| 跨天偏移 `day` / `date` | `D-7 / D0 / D3 / D14` | 整数天差（保留负偏移） | 级联平移仅改计划锚点，历史实测时间戳 1 字节不改 |

5. **真实湿实验台面演练（Bench Walkthrough）**：`D0` 细胞铺板（`09:00` 人工操作 `45m`）+ `23:00` 晚间加药（`15m`）+ `D3` 收样（`<step date="2026-08-08">`）：日视图自动展开 `22:00–24:00` 不蒸发 `23:00` 步骤；整体拖移 `+2d` 后 frontmatter `date` 与 `<step date>` 同步变为 `+2d`，而已完成的历史 `actual_at` 保持不变。

---

## 5. 中环 · 前端八维完备契约

### ① 数据与 `5+N` 有限状态机
- `Ideal`：正常月/周/日排布，实时红线每 60s 仅触发 `axisBox.Repaint()`；
- `Loading`：大库冷启动扫描中展示骨架日历框，不闪现「暂无排期」误导空态；
- `Partial`：部分 `.md` frontmatter 日期非法时隔离跳过并在右上角汇总 1 条轻提示，绝不拖垮整张日历；
- `4 类 Empty`：① 全库零排期实验（引导「为笔记设定日期」或「+ 新建实验」）；② 当日有待定时实验但时间轴为空（引导拖入上方待定时白块）；③ 筛选/搜索无结果（一键「清除筛选」）；④ 选中某日仅有试剂/动物房只读提醒（清晰展示提醒清单 + 空白时间轴仍可拖选排期）；
- `DragState` 互斥机：`Idle | WeekUntimedDrag | WeekTimedMoveDrag | WeekRangeCreateDrag | DayStepMoveDrag | DayStepResizeDrag | DayMilestonePullDrag | DayUntimedDrag | DayRangeCreateDrag | MonthSpanDrag`（同一时刻至多 1 个激活态，任何新模态打开或 `Esc` 立即归 `Idle`）。

### ② 交互、焦点、键盘与 `Esc` 退栈
- 焦点不在文本输入框时支持：`M`（月）/ `W`（周）/ `D`（日）、`T`（今天）、`←`/`→`（上一/下一周期）；
- `Esc` 严格单层退栈：活跃拖拽取消 → 拖选新建浮卡关闭 → 日期详情 Popover 关闭 → 域筛选菜单关闭；
- 拖拽操作全部走 `PointerPress / PointerMove / PointerRelease / PointerCancel`，失焦或移出窗口释放也能安全收尾，不卡死「粘手鬼影」。

### ③ 防御式 MyGo 布局（4 视口 × 4 主题）
- **4 视口**：`3.2K`（200% 缩放，工具栏单行宽松呼吸）、`1440×900`（左右抽屉同时展开时工具栏自动检测 `isCalendarToolbarNarrow` 平滑折两行零截断）、`960×640`（周视图单列自动精简为单行标题、日视图 >3 泳道启用横滚 + sticky 时间轴）、`402×874`（移动端月历 4px 圆点阵 + 下方当日卡片流；日视图 2 泳道横滑；禁用小手柄误触，用 `+15m`/`-15m` 与 Sheet 精调）；
- **4 主题**（默认 / 暖纸 / 柔暖 / 纯黑 OLED）：100% 使用 `theme.GetTokens` + `theme.CategoricalColor(key, tok.Dark)`；OLED 纯黑下待定时白块用抬升深灰瓷面 `tok.Fill2` + 清晰虚线描边，严禁纯白刺眼块；
- 全卡片强制 `Overflow(Clip)` + `MinWidth(0)` + `tnum` 等宽数字。

### ④ 错误恢复与单步原子 Undo
- 每次日历拖拽写回（改日期、改 `start_time`、改 `duration`、改 `at`、切换模式、追加步骤、跨天平移）均记入 `CalendarUndoStack`（同时对接 `LiveDocument` Undo）：按 `Ctrl+Z` 或点击右上角轻提示的「撤销」按钮，原子恢复 `.md` 原内容（含关联动物房笼卡回滚）并立刻刷新日历投影。

### ⑤ 文案与权威词汇红线
- 统一使用 **「人工操作」** 与 **「等待」**（严禁出现「等待孵育」「孵育空档」「孵育等待」）；
- 禁用一切工程标识（`step-id`、`blk-`、`StartTimeSet`、`.asterml`）；
- 数值与单位间严格 1 空格（`15 分钟`、`1 h 30 m`）+ `tnum`。

### ⑥ 单真源、接口契约与生命周期
- 严禁在 `render` 内写 Signal（零 `OwnedWrites` 违规）；
- 日历拖拽中仅更新轻量 `draw` 状态并调 `axisBox.Repaint()`，**严禁每帧 `s.Invalidate()` 重建整棵 Shell UI 树**；
- 卸载日历 Tab 时自动调用 `cancelActiveCalendarDrags()` 并清理当前时间定时器。

### ⑦ 横向兄弟组件清扫清单
- `calendar.go`（月/周）、`calendar_day_view.go`（日）、`right_calendar_drawer.go`（右侧栏实时日程）、`home.go`（主页 7 日条与今日议程）与 `adapter_calendar.go`（AsterNous `calendar://`）共享同一 `CalendarProjection` 与「等待」术语规范；
- 同步修复 `shiftDocScheduleDateAnchors`（`vault_host.go:1769`）与 `adapter_calendar.go` 中的 `calendar.cascade_shift` 动作，确保 GUI 拖拽平移与 AI Agent 平移 100% 行为等价（均平移 `<step date="...">`）。

### ⑧ 六轴组合交叉矩阵（本 RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 空白拖选 vs 滚动 vs 右键** | 滚轮垂直滚动与 `PointerPress` 拖选零冲突；位移 `< 12px` 仅视作点击/聚焦绝不误弹创建浮卡；右键点击空白格直接弹菜单且绝不启动拖拽 | `TestCal_DragRangeVsScrollAndContextMenu` |
| **× 跨天平移 × 混合绝对/相对步骤** | 同时含 `day="3"`、`<step date="2026-08-08">`、` ```asterlab planned_date` 与历史 `actual_at` 的文档级联平移 `+2d`：计划锚点全移 `+2d`，历史 `actual_at` 1 字节不改 | `TestCal_CascadeShiftMixedAnchors` |
| **× 拖拽进行中 × 外部文件变更 / 模态打断** | 拖拽中途按 `Esc`、`Ctrl+O`、`Ctrl+P` 或后台 `fsnotify` 刷新，立即干净中止拖拽并恢复原状，零崩溃、零半截写盘 | `TestCal_DragInterruptRecovery` |
| **× 早/夜边界（00:00–07:00 / 22:00–24:00）与跨午夜过夜步骤** | `06:00` 晨间给药与 `23:30` 收样完整渲染不丢失；跨午夜 `23:00` 持续 `2h` 自动截断显示当日段并在次日 `00:00` 接续，不把 16h 过夜等待标成冲突 | `TestCal_EarlyNightAndOvernightSteps` |
| **× Undo/Redo × 分屏编辑 × 已封存实验** | 左屏编辑 `.md`、右屏日历拖改时长后按 `Ctrl+Z`，双屏瞬时一致且不抢左屏焦点；已封存实验所有拖拽手柄禁用且写回硬拦截 | `TestCal_UndoSplitAndSealedGuard` |
| **× 4 视口极端宽度 × 多泳道（6+ 并行实验）** | 6 泳道横滚时左侧时间轴 sticky 锁定不动；`960px` 窄屏与 `402px` 手机端卡片文字零裁切、零按钮重叠、顶部工具栏自动折行 | `TestCal_MultiLaneStickyAnd4Viewports` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：在 `docs/rfcs/prototypes/` 或 Storybook 内交付可交互原型，重点验证「拖选时间段 → 锚定浮卡追加 `<step>`（0 垃圾文件）」「周视图已排期块拖移」「日视图 sticky 时间轴与早/夜折叠带」。
- **Phase 1（P0 数据真源与缺失补齐）**：修复 `shiftDocScheduleDateAnchors` 漏移 `<step date>`；解除 `07:00–22:00` 硬截断；统一主日历与右侧栏投影函数；打通日历操作原子 Undo。
- **Phase 2（P0/P1 直操体验闭环）**：落地空白拖选时间段 + 锚定浮卡（废除根目录双击建碎片）；补齐周视图已排期块拖拽/右键；补齐月视图跨度带 3 轨 + 溢出 + 拖拽平移；日视图横滚 sticky 时间轴与拖入泳道对齐。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [x] **L1 机器下限（Wave 1 + Wave 2 核心已通过）**：`TestMonthSpanPackingThreeTracksAndOverflow_FS2026007`、`calendar_w2_test.go`（`TestCal_ResolveDayHourBounds_AdaptiveAndFoldRails` / `TestCal_DayView_EarlyAndLateStepsRendered_NoCutoff` / `TestCal_DayView_FoldRailsToggleFull24h` / `TestCal_DayView_StickyGutterOnMultiLaneHScroll` / `TestCal_WeekView_BlankDoubleClickOpensPopoverNoJunkCreate` / `TestCal_WeekView_BlankVerticalDragSelectOpensRangePopover` / `TestCal_WeekView_TimedBlockDragMoveAndEscCancel` / `TestCal_RightCalendarDrawer_Adaptive24hAndFoldRails`）与 `TestShiftDocScheduleDateAnchors_MixedStepAndAsterlab` 在 `go test -race` 全绿；`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。*M2 待补月视图跨度带拖拽、`Alt` 级联与 1,000 实验基准*。
- [ ] **L2 像素上限**：待 L2 实机像素审验（4 视口 × 4 主题 × 月/周/日三视图 `@2x`）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 周视图双击空白在根目录造垃圾文件；② `07:00–22:00` 外步骤蒸发；③ 跨天平移漏移 `<step date>`；④ 周视图已排期块不能拖；⑤ 月视图跨度带超 2 轨消失 | 早期实现按单场景增量堆砌，未做统一投影与全时间域契约 | 同步清扫 `right_calendar_drawer.go`、`home.go`、`adapter_calendar.go` | 待落 `TestCal_*` 14 项测试 | 立项 `FS-2026-007` 原子活 RFC |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 1 + Wave 2 落地**：月视图跨度带升至 3 轨+溢出；`shiftDocScheduleDateAnchors` 级联平移 `<step date>`（不碰历史时间戳）；`resolveDayHourBounds` 自适应 24h+折叠带；日视图 sticky gutter；废除根目录双击建碎片，上线空白垂直拖选/双击 3 出口锚定浮卡与周视图已排期块拖移+`Esc` 取消；月视图跨度带拖拽留 M2 | — | `vault_host.go` / `calendar.go` / `calendar_day_view.go` / `right_calendar_drawer.go` | `TestMonthSpanPackingThreeTracksAndOverflow_FS2026007`、`calendar_w2_test.go`（8 项）、`TestShiftDocScheduleDateAnchors_MixedStepAndAsterlab` | 标为 Partially Implemented · M2 Pending |
