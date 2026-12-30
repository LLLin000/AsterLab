# [FS-2026-008] 右侧边栏实时日程（边写边排期、时间轴拖选时间段、双向无损同步 `.md`）

- **状态**：`Partially Implemented (Adaptive 24h & XC-001 Patch L1 Verified) · M2 Pending`（Wave 0/2 已落地 `XC-2026-001` 最小字节补丁通道、`right_calendar_drawer.go` 自适应 24h+折叠带及 `cancelActiveCalendarDrags` 纳管 `rightCalDrag`；空白拖选插步、单缓冲 `ScrollToStepID` 与 3+ 并行主副轨待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{right_calendar_drawer.go, right_drawer.go, calendar.go}`
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, view.go}`
  - `AsterLab/prototypes/mygo-run/vault_host.go`（`SyncLiveDocCalendar` / `editDocAtomic` / `commitDocumentEdit` / `OnCalendarOpenStep`）
  - `AsterCore/asterdoc/{steps.go, steptime_kb.go}`
- **对标标杆**：Notion Calendar 伴随侧栏 + Obsidian 双向大纲联动 + Fantastical 窄栏即时排期（在 `320px–360px` 窄侧栏内做到零拥挤、边写边显、反向直操不抢光标不崩撤销栈）
- **关联横切 RFC**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（唯一权威定义 Surgical Range Patch、IME 队列与光标/Undo 仲裁，本 RFC 直接引用不重复定义） · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（内嵌日程块与实时投影联动） · [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（全局 `LayerStack` `Esc` 取消拖拽与焦点归位） · [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（三级主日历）

```yaml rfc-status
module: "日程与台面执行"
ceo_summary: "右侧日程已接通 XC-001 最小字节补丁与自适应 24h；待 M2 补齐空白拖选插步与平滑跳回步骤。"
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
  - id: "008:D1"
    question: "右侧实时日程空白时间轴是否支持拖拽框选直接插步？"
    options:
      - "推荐：支持 15min 磁吸拖选，通过 XC-001 原子插入 <step>"
      - "仅展示与拖拽已有步骤"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` 部分落地 | **已做（W0/W2）**：反向写回接通 `XC-2026-001` 最小字节补丁与统一 Undo（`D2` 已落地）、`right_calendar_drawer.go` 自适应 24h+`☾ 00–07`/`☾ 22–24` 折叠带与 `Esc` 取消 `rightCalDrag`。**待做（M2）**：空白拖选插步（`D1`）、单缓冲 `ScrollToStepID` 滚动高亮（`D3`）、3+ 并发重叠主副轨（`D4`） | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 定位 7 项精确源码缺口（单缓冲 `ScrollToStepID` 未接通、`Buffer.Reset` 砸毁撤销栈、缺空白拖选与块身拖移、3+ 重叠死盖、`Esc` 漏取消） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` 核心子项已通过 | `TestCal_RightCalendarDrawer_Adaptive24hAndFoldRails` + `internal/asterdoc/surgical_patch_test.go`（4 项）`-race` 全绿；*待 M2 补拖选/跳转/3+ 重叠测试* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | `320px / 360px` 窄侧栏 × 4 主题 × 边写边排/拖选/3+并行重叠 `@2x` 截图逐张审验 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **正向联动（边写 `<step>` 边刷新）** | `vault_host.go:3054` `SyncLiveDocCalendar` 将当前编辑文档的 `LiveDocCalendarSnapshot` 实时推入 `s.LiveDocSchedule`；`right_calendar_drawer.go:153-220` `liveMergedExperiments()` 叠合内存态并经 `rightCalRevSig` 增量局部刷新；支持日/周/月三态切换、手操/等待比例条与正文自然语言时长识别（`steptime_kb.go`） | ① 文档未设 frontmatter `date` 但写了 `<step>` 时，`liveMergedExperiments`（`L164`）将其静默投到「今天」，界面**没有任何「草稿预览·未定日期」提示**，用户拖拽改时长易误以为已正式排入今天；② 侧栏切到新文档或点「今」时，`ScrollView`（`L849`）**不会自动滚到首步或当前时间红线**；③ 空态提示文案（`L862`）仍含 `"37°C 孵育 2 h"` | **P1** |
| **反向跳转（点日程块跳回文档 `<step>` 行）** | `right_calendar_drawer.go:1032-1040` 点击日程块调用 `OnCalendarOpenStep(relPath, stepID)` → `vault_host.go:3745` → `experiment_page.go:1841` 设置 `v.ScrollToStepID` | **严重断链！** 全局检索证实 `v.ScrollToStepID` **仅在旧版卡片视图（`view.go:2060`）与 `composer.go:1392` 被消费**；在当前默认单缓冲 Markdown 活文档编辑器（`live_markdown.go`）中**完全未被读取**——点击右侧日程块不会滚动正文、不会高亮该 `<step>`、也不会定位光标！ | **P0** |
| **反向同步（侧栏拖拽改 `duration` 回写 `.md`）** | `right_calendar_drawer.go:1103-1164` 已实现活跃文档步骤底边 `6px` 拖拽手柄（15m 吸附 / `Shift` 5m 精调），松手调 `OnCalendarStepUpdateDuration` → `editDocAtomic` → `UpdateStepTagAttrsInSource` | **严重破坏编辑器状态！** `editDocAtomic`（`vault_host.go:3682`）调用 `commitDocumentEdit(relPath, next, false)`（`takeEditSnapshot=false`）→ `live_markdown.go:3379` 触发 **`st.Buffer.Reset(norm)`**：① **直接清空 MyGo 编辑器原生字符级 Undo 栈**；② 光标仅做 `cur > len(norm)` 截断而不按字节差重算，改上游 `<step>` 会导致**正文光标漂移错位**；③ 若此时用户处于中文 IME 组合态（`st.Composing()==true`），`Buffer.Reset` 被跳过且无待合入队列，**造成侧栏与编辑器文本静默分叉**！ | **P0** |
| **侧栏空白时间轴拖选时间段（Drag-to-Schedule）** | `right_calendar_drawer.go:872` `timelineBox` 为纯展示网格 | **完全未实现**：空白时间轴无任何 `OnPointer` 响应，不能拖选时间段来为当前文档设 `start_time` 或直接插入定时 `<step>`；上方待定时芯片（`L818`）点击也只是硬编码写死 `"09:00"`，**无法拖入目标时段** | **P0** |
| **侧栏日程块完整直操与 `Esc` 取消** | 仅支持底边 `6px` 拖改 `duration` | ① **不支持拖拽块身改 `at`（开始时间）**；② **无右键上下文菜单**（无法快捷改时长/切换「人工操作 / 等待」/顺延 30m/跳转定位）；③ **`calendar.go:554` 的 `cancelActiveCalendarDrags()` 漏掉了 `s.rightCalDrag`**，拖拽中途按 `Esc` 无法取消！ | **P0** |
| **窄侧栏（`320px/360px`）并发重叠布局** | `right_calendar_drawer.go:560-584, 974-982` 实现了活跃文档（左 58%）vs 伴随实验（右 40%）的 2 列防遮挡 | **硬编码最大 2 列（`totalCols = 1 | 2`）**：当 3 个及以上并行步骤在同一时段重叠时，`column` 在 `0/1` 间翻转，**第 3 个步骤直接压死盖住第 1 个步骤**，完全不可点选！ | **P0** |
| **侧栏周/月视图信息完整性** | `right_calendar_drawer.go:1173-1472` 已实现紧凑 7 日条 + 议程列表、42 格迷你月历 + 选中日列表 | 侧栏周/月视图仅读 `exps`，完全未投影 `s.CalendarEvents`（试剂临期/动物房节点），导致在侧栏看周/月排班时看不到同一天有动物收样或试剂到期 | **P2** |

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】右侧边栏时间轴空白处「拖拽框选时间段（Drag-to-Create/Schedule）」要不要做？如何防误触并原子写回纯 `.md`？**
   - **推荐方案（强烈建议做，差异化核心体验）**：
     - **防误触三道闸**：① 仅允许在 `cardsLayer` 空白区按左键启动（点在卡片或滚动条上绝不触发）；② 启动前必须满足**垂直拖动位移 `≥ 12px` 且 `|dy| > 1.5 * |dx|`**（避免误把侧栏拖动/滚轮当框选）；③ 框选最小有效时长 `15m`（默认 15m 吸附，`Shift` 5m 精调），拖动中实时在左侧时间标尺画精确起止胶囊（如 `10:00 – 11:30 · 1h30m`），松手前按 `Esc` 零痕迹取消。
     - **松手后的克制锚定微浮卡（零垃圾文件、直写当前活跃 `.md`）**：
       - **场景 A（当前文档尚无 `start_time` 且无定时步骤）**：主动作 `设为实验开始时段（写 frontmatter start_time + duration 或首步）`，次动作 `插入新步骤 <step at="..." duration="...">`；
       - **场景 B（当前文档已有步骤，默认聚焦当前笔记）**：主动作直插 `<step at="10:00" duration="1h30m" mode="hands_on">`（自动带内联标题输入框，回车即插入文档光标下方/文末并自动同步）；次动作提供切换「人工操作 / 等待」；
       - **场景 C（当前未打开文档或已封存只读）**：仅展示只读提示或「在主日历中新建…」。
   - **备选方案**：右侧窄侧栏不做空白拖选（仅在全屏主日历提供），侧栏只支持「待定时芯片拖入时间轴」+「现有步骤拖改 `at`/`duration`」。
2. **【决策 D2】反向同步编辑器时如何做到「不抢光标 + 不崩 Undo 栈 + 不打断 IME」？**
   - **推荐方案（Surgical Range Patch 最小字节补丁通道）**：
     - 当侧栏修改的 `relPath` 正处于某个已打开的活文档 `editor.State` 中时，**禁止走 `st.Buffer.Reset(norm)`**！
     - 改为由 `AsterCore/asterdoc` 返回精确的字节级替换三元组 `{ByteStart, ByteEnd, Replacement}`（例如仅把 `duration="30m"` 替换为 `duration="45m"`，仅改动 3 个字节）；
     - 活跃编辑器在 UI 线程以**单步事务替换（`st.Buffer.Replace(start, end, repl)`）**原地打补丁：
       1. 保留 100% 原生编辑器 Undo 栈，用户在编辑器按 `Ctrl+Z` 可一步撤回侧栏的时长修改；
       2. 精确重算当前光标与选区字节偏移（若补丁在光标前，光标自动平移 `Δbytes`，纹丝不动不丢焦）；
       3. 若编辑器正处于中文 IME 组合态（`st.Composing()==true`），补丁先进入 `pendingExternalPatches` 队列，待 `CompositionEnd` 同帧原子合入，彻底杜绝丢字或分叉；
       4. 自身补丁登记 `LastSelfHash` 屏蔽 `inlineBlocksRevSig` 子树重建（与 `FS-2026-005` 同源）。
   - **备选方案**：继续全量写回 `.md` 并重置 `Buffer`，但把每次侧栏拖拽登记到文档级 `LiveDocument.UndoStack`（缺点：会打断用户编辑器的原生字符级撤销历史）。
3. **【决策 D3】点击侧栏日程块跳回文档对应 `<step>` 行的焦点行为**
   - **推荐方案（平滑滚入 + 1.2s 脉冲高亮，不暴力抢焦展开标签源码）**：单击侧栏步骤块 → 单缓冲编辑器平滑滚至该 `<step>` 行居中偏上位置（约视口 `28%` 处），对该步骤范围叠绘 1.2 秒柔和 `tok.Accent.Alpha(0.14)` 淡出脉冲高亮；**不强行把光标插进 `<step ...>` 开标签行**（避免把干净的白纸步骤炸出原始 `<step>` 尖括号源码）。双击侧栏步骤块或右键「编辑此步骤」时，才将光标精准落入步骤标题文本行并聚焦编辑器。
   - **备选方案**：单击即直接聚焦编辑器并将光标移至步骤首行正文。
4. **【决策 D4】`320px / 360px` 窄侧栏下 3+ 并行步骤重叠的视觉解耦策略**
   - **推荐方案（主文档优先轨 + 伴随压缩轨）**：
     - 正在编辑的当前实验永远优先占据左侧主列（宽 `66%`），确保步骤标题与时间完整可读；
     - 同时间段的其他并行实验（1 个或多个）统一放入右侧伴随区（宽 `32%`）：1 个伴随块直接显示紧凑标题；`≥ 2` 个并发伴随块自动平分为最多 2 条彩色窄柱 + 顶部 `+N` 胶囊，悬停弹出完整并发清单浮卡，点击任一条可跳转对应文档或展开全屏日视图泳道。
   - **备选方案**：所有并发步骤严格均分宽度（3 并行时每列仅 ~80px，文字只能显示 2–3 个汉字）。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
让科研人员在左侧写纯 `.md` 实验方案时，右侧 `320px–360px` 的「实时日程」伴随抽屉真正成为**所写即所排、所拖即所写**的活时间引擎：
1. **键盘敲击级响应（`< 16ms` 投影）**：在 `<step>` 内写下 `duration="2h"` 或正文写下 `室温静置 45 min`，不等自动保存防抖，右侧时间轴即刻重排；
2. **双工直操不干扰写作流**：在侧栏拖拽改时长、拖移开始时间、拖选空白插入步骤，**左手编辑器的光标、选区、滚动位置、中文输入法与 `Ctrl+Z` 撤销栈纹丝不动**；
3. **窄栏零挤压美学**：在 `320px` 极限宽度下保持 90/10 瓷面呼吸感，零文字重叠、零越界截断。

### 明确不做（Non-Goals）
- 不在 `320px` 窄侧栏硬塞 4–6 列多实验并行泳道（多实验深度排班点右上角 `↗` 图标一键进全屏日视图 `FS-2026-007`）。
- 不在侧栏展示复杂表单编辑器或弹出阻塞大弹窗（所有微调均为直接拖拽、轻浮卡或右键菜单）。

---

## 3. 外环：面包板业务流（6 步回路）+ 双向补丁语法契约

### 3.1 六步业务回路
1. **入口触点**：右侧工具轨日历图标 / 编辑器 `<step>` 胶囊「在日程查看」/ 命令面板「打开实时日程」；打开时自动锚定当前活跃文档的 `date`（未设日期则显示「草稿预览 · 今日」淡标签，提供一键「设为今日日期」）。
2. **前置防呆**：
   - 未打开任何 `.md` 文档时，侧栏正常作为 Vault 只读/全库快捷日程浏览，空白拖选引导去主日历；
   - 当前文档已封存（Sealed）或位于模板文件夹只读预览时，所有拖拽手柄自动隐藏，空白拖选禁用。
3. **过程反馈**：
   - 拖拽底边调 `duration` / 拖块身移 `at` / 拖选空白时段：全程仅驱动 `timelineBox.Repaint()`，实时在左侧时间槽绘制高精度时间胶囊 + 虚线预览框，**0 次整窗 Rebuild**；
   - `Esc` 立即取消并清空 `s.rightCalDrag` / `s.rightCalRangeDrag`。
4. **终态收敛（Surgical Patch → 统一落盘）**：
   - 松手后生成精确字节补丁 `{ByteStart, ByteEnd, Replacement}` → 若文档已在活跃编辑器打开，走编辑器事务性原位补丁（不调 `Buffer.Reset`、不抢焦），再走统一自动保存管线落盘；若修改的是其他未打开伴随实验，走 `editDocAtomic` 原子写盘；
   - 写入完成后推送右上角轻提示（含「撤销」轻动作）。
5. **ERP 可恢复错误**：
   - 若补丁应用前检测到目标 `<step>` 已被用户刚删除或行号漂移（Hash/ID 不匹配），拒绝盲写并弹出轻提示「步骤内容已变动，日程已自动重新同步」，零数据损坏。
6. **跨表面同步**：
   - 反向修改即时同步至：活跃编辑器（含左右分屏同文件另一侧）+ 全屏主日历 + 主页今日议程 + 底部工作负载统计条。

### 3.2 Surgical Range Patch 原子写回规则表（8 列）

| # | 侧栏直操动作 | 源码定位方式 | 最小字节替换示例 | 编辑器光标影响 | Undo 行为 | IME 组合态保护 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 拖底边改 `duration` | 按 `stepID` 找 `<step ...>` 开标签字节区间 `[openS, openE)` | `duration="30m"` → `duration="45m"`（或属性尾追加 ` duration="45m"`） | 仅补丁在光标前时光标平移 `Δbytes`，绝不抢焦 | 编辑器内 `Ctrl+Z` 一步撤销 | 组合中暂存队列，落字后合入 | `TestLiveCal_ResizeDurationSurgicalPatch` |
| 2 | 拖块身改 `at` | 同上 | `at="09:00"` → `at="10:30"`（无则追加） | 同上 | 单步撤销 | 同上 | `TestLiveCal_DragMoveAtSurgicalPatch` |
| 3 | 右键切换 `hands_on`/`wait` | 同上 | `mode="hands_on"` → `mode="wait"` | 同上 | 单步撤销 | 同上 | `TestLiveCal_ToggleModeSurgicalPatch` |
| 4 | 拖待定时芯片落入时段 | 文档级：frontmatter 区间；步骤级：目标 `<step>` 开标签 | 插入/更新 `start_time: "10:00"` 或 `at="10:00"` | 同上 | 单步撤销 | 同上 | `TestLiveCal_UntimedChipDropToSlot` |
| 5 | 空白时间轴拖选 → 插入新步骤 | 光标所在顶层块之后或文末 EOF（确保不拆断既有 `<step>` 或 ```` ```asterlab ````） | `\n\n<step at="14:00" duration="1h" mode="hands_on">\n标题\n</step>\n` | 光标可保持原位，或按用户回车进入新步骤正文 | 单步撤销整块插入 | 同上 | `TestLiveCal_DragRangeInsertStep` |
| 6 | 空白时间轴拖选 → 设文档开始时间 | Frontmatter 区间（无 frontmatter 则在 BOF 原子创建） | `date: YYYY-MM-DD\nstart_time: "09:30"` | 光标平移 `+len(fm)` 不丢焦 | 单步撤销 | 同上 | `TestLiveCal_DragRangeSetDocStart` |
| 7 | 单击日程块定位正文 | `stepID` → 正文行号 `LineIndex` | 只读（0 字节修改） | 平滑滚动 + 1.2s 高亮脉冲，不抢焦不展开标签 | 无 | 不打断组合 | `TestLiveCal_ClickBlockScrollToStep` |
| 8 | 编辑器正文敲字改 `<step>` | 编辑器 `OnChange` 防抖 `80ms` 重算 `ProjectSchedule` | 正向单向投影（0 反向写回） | 零回声、零抖动 | 编辑器原生 | 组合中延迟至组合结束 | `TestLiveCal_KeystrokeLiveProject` |

---

## 4. 中环 · 内核架构、Go 接口与性能/安全预算

### 4.1 Surgical Patch 接口契约（`AsterCore/asterdoc` + `internal/asterdoc`）
```go
// AsterCore/asterdoc/step_patch.go
type SourceBytePatch struct {
    ByteStart   int    // UTF-8 字节起始偏移
    ByteEnd     int    // UTF-8 字节结束偏移（半开区间）
    Replacement string // 替换文本
    BaseSHA256  string // 期望基线哈希，防竞态覆盖
}

// ComputeStepTagAttrPatch 返回仅修改单个 <step> 开标签属性的最小字节补丁
func ComputeStepTagAttrPatch(source, stepID string, patch StepTagAttrPatch) (SourceBytePatch, bool, error)

// ComputeFrontmatterSchedulePatch 返回仅修改 frontmatter 排期字段的最小字节补丁
func ComputeFrontmatterSchedulePatch(source string, patch ScheduleFrontmatterPatch) (SourceBytePatch, bool, error)
```
- **编辑器接收端（`live_markdown.go`）**：
  - 新增 `ApplyExternalSurgicalPatch(relPath string, p SourceBytePatch) bool`：
  - 若 `st.Composing()` 为真 → 压入 `entry.pendingPatches`；
  - 否则验证 `BaseSHA256` → 调用 `st.Buffer.ReplaceRange(p.ByteStart, p.ByteEnd, p.Replacement)`（保留 Undo 栈！）→ 按 `Δ = len(p.Replacement) - (p.ByteEnd - p.ByteStart)` 调整 `st.Selection` → 更新 `entry.syncedText` 与 `entry.lastOwnedSource`（彻底避免下一帧误判外部变更而调用 `st.Buffer.Reset`！）。

### 4.2 单缓冲编辑器 `ScrollToStepID` 消费契约
- 在 `live_markdown.go` 的单缓冲渲染周期末尾检查 `v.ScrollToStepID`：
  1. 通过 `CachedParseStepTree(curBuf, v.Doc, -1)` 查找到 `sn.ID == v.ScrollToStepID` 对应的 `OpenLine` 与 `CloseLine`；
  2. 调用 `st.ScrollLineIntoView(sn.OpenLine, 0.28)`（将步骤标题平滑滚至视口上 28% 位置）；
  3. 设置 `v.stepPulseHighlight = {StepID: sn.ID, StartLine: sn.OpenLine, EndLine: sn.CloseLine, Until: now.Add(1200 * time.Millisecond)}`；
  4. 立即清空 `v.ScrollToStepID = ""`，确保只触发一次且不锁定后续手动滚屏。

### 4.3 性能预算
- 编辑器每次敲字到侧栏投影重算：防抖 `60–80ms`，单次 `ProjectSchedule` + `step-time-kb` 推理 `< 1.5 ms`（400 行文档）；
- 侧栏拖拽 60fps 预览：每帧耗时 `< 1.5 ms`，仅重绘 `timelineBox`，**0 次调用 `s.Invalidate()`**（修正当前 `right_calendar_drawer.go:1145` 每拖一步就 `s.Invalidate()` 重建全窗口的性能缺陷！）。

---

### 4.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1`（显式时间单位与本地时区）、`SCI-001.2`（`15m / 5m` 吸附与紧凑时长修约）、`SCI-002.5`（最小字节补丁零静默覆写正文/IME/Undo）、`SCI-005.2`（平静克制「等待」术语与零内部 ID 暴露）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `LiveDocCalendarSnapshot`（含草稿预览态） | `SyncLiveDocCalendar` | 主面板露出 | 未设 `date` 必显「草稿预览 · 尚未指定日期」 |
| `SourceBytePatch {ByteStart, ByteEnd, Replacement, BaseSHA256}` | `asterdoc/step_patch.go` | 后台原子应用（不暴露字节偏移） | SHA 不匹配立即拒写并刷新投影 |
| `DurationInferred`（正文识别时长） | `steptime_kb.go` | 主面板露出（轻标「正文识别」） | 严禁暴露内部枚举名或误改原文数字 |
| `ActionKind`（`hands_on` / `wait`） | `<step mode>` | 主面板露出 | 统一文案「人工操作 / 等待」 |
| `3+` 并行步骤（主轨 `66%` + 伴随 `32%`） | `right_calendar_drawer.go` | 折叠进阶（`+N` 悬停清单） | 严禁第 3 块压死覆盖第 1 块 |

3. **默认模式与台面心智声明**：默认聚焦当前活跃实验笔记，右侧边栏以 `320px–360px` 紧凑呈现当天 `07:00–22:00`（无早/夜步骤时折叠），拖拽改时长走最小字节补丁保住左手编辑器光标、IME 与原生 `Ctrl+Z` 撤销栈。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 非法值行为 |
|---|---|---|---|
| 步骤时长 `duration` | `min` / `h`（`tnum`） | 拖拽默认 `15m` 步进、`Shift` `5m` 精调 | 最小拖拽时长 `15m`；正文手写 `0m` 视为检查点刻线 |
| 开始时间 `at` | `HH:MM`（`tnum`） | 24h 本地时间 | 文档无 `date` 时仅草稿预览，不静默写死今日日期 |
| IME 组合态补丁 | `pendingPatches` 队列 | 不可见队列 | `Composing()==true` 期间零 `Buffer.Reset`，落字后原子合入 |

5. **真实湿实验台面演练（Bench Walkthrough）**：边写 `<step at="09:00" duration="30m">细胞消化</step>` 边在编辑器第 50 字节输入中文备注，同时在右侧栏将底边拖至 `45m`：补丁仅替换 `30m→45m` 共 3 字节，编辑器光标纹丝不动、中文输入零丢失，按 1 次 `Ctrl+Z` 精准撤回 `45m→30m`。

---

## 5. 中环 · 前端八维完备契约

### ① 数据与 `5+N` 有限状态机
- `Ideal`：日/周/月三态流畅切换，顶部工作负载条（人工操作 vs 等待）实时跳动；
- `DraftPreview`（特殊状态）：文档未设 `date` 但已有 `<step>`，顶部展示极淡一行「草稿预览 · 尚未指定实验日期 · [设为今日]」，防止误解；
- `Empty`（4 类）：① 无打开文档且当日无全库排期；② 打开文档尚无步骤（展示中性提示「输入 `/step` 或在下方时间轴拖选时段，即可开始排期」）；③ 搜索/日期当日无安排；④ 文档已封存只读；
- `Dragging`：`Idle | ResizeDuration | MoveAt | UntimedChipDrop | RangeSelectCreate`，全部受 `cancelActiveCalendarDrags()` 统一托管。

### ② 交互、焦点、IME 与 `Esc` 退栈
- 侧栏内任何点击/拖拽默认**不抢夺左侧编辑器的键盘焦点**（仅当用户主动双击步骤或打开拖选浮卡输入步骤标题时才聚焦对应输入框）；
- 拖选浮卡打开后自动聚焦标题框，`Enter` 提交，`Esc` 关闭浮卡并归还焦点至原编辑器；
- 拖拽过程中按 `Esc` 立即取消 `s.rightCalDrag` / `s.rightCalRangeDrag`（补齐 `calendar.go:554` 遗漏）。

### ③ 防御式 MyGo 布局（`320px / 360px` 窄侧栏 × 4 主题）
- 左侧时间标尺固定 `40px`（`tnum`），卡片区最小可用宽度 `260px`（在 `320px` 侧栏下）；
- 极短步骤（`15m` / `20m`，高 `< 32px`）采用单行紧凑排版（图标 + 截断标题 + 右侧等宽时长），绝不挤压换行；`≥ 46px` 展开第二行 `HH:MM–HH:MM`；
- 伴随实验卡片自动降低视觉权重（`tok.Elevated.Alpha(0.85)` + `tok.TextMuted`），当前活跃文档卡片高对比瓷面 + 实心/虚线/双段比例左轨；
- 4 套主题（默认 / 暖纸 / 柔暖 / 纯黑 OLED）100% 走 `theme.GetTokens`，纯黑模式下「等待」虚线框保持清晰可读（`tok.BorderStrong.Alpha(0.65)`）。

### ④ 错误恢复与原子 Undo
- 侧栏操作失败（文件锁/磁盘满/封存拦截）立刻回弹卡片至原位并推右上角轻提示；
- 拖拽释放后支持 `Ctrl+Z`（无论焦点在编辑器还是侧栏）一步还原。

### ⑤ 文案与权威词汇红线
- 全侧栏统一「人工操作」与「等待」，清理 `right_calendar_drawer.go:862` 中 `"37°C 孵育 2 h"` 等可能引发术语歧义的文案，改为中性示例（如 `如 /step 或写下时长 45 min，此处实时排布`）；
- 「正文识别」微标记简洁准确，严禁暴露 `DurationInferred`、`step-id`、`ActionWait`。

### ⑥ 单真源、接口契约与生命周期
- 修复 `right_calendar_drawer.go:1145` 拖拽中高频 `s.Invalidate()`，改为 `rightCalAxisRepaint()` 局部 GPU 重绘；
- `bumpRightCalRev()` 保持对 `kit.SafeCurrentContext() != nil` 的 `OwnedWrites` 守卫；
- 切换文档或关闭右侧抽屉时自动终止所有进行中拖拽并释放临时浮卡状态。

### ⑦ 横向兄弟组件清扫清单
- 与主日历日视图（`calendar_day_view.go`）共享同一套右键菜单构造器（定位步骤 / 切换人工操作或等待 / 快捷时长 15m·30m·1h·2h / 顺延 30m）、同一套吸附函数 `snapStepDurationMin` / `snapDayTimeMin` 与同一套 `cancelActiveCalendarDrags()` 取消链；
- 同步在侧栏周/月视图合入 `CalendarEvents`（试剂临期 / 动物房里程碑）只读标点，与主日历一致。

### ⑧ 六轴组合交叉矩阵（本 RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 空白拖选 vs 垂直滚轮 vs 右键菜单** | 在 `320px` 侧栏内滚轮滚动绝不误触拖选；位移 `< 12px` 不弹浮卡；右键点击卡片或空白区立刻弹 `kit.ContextMenu` 并中止任何待启动拖拽 | `TestLiveCal_DragSelectVsScrollAndMenu` |
| **× 拖拽改时长 × 编辑器光标/选区/撤销栈** | 在编辑器敲入 3 句话后光标停在第 50 字节，侧栏拖改第 1 步时长 `30m→45m`：编辑器零丢焦、光标精确停在对应字符、按 1 次 `Ctrl+Z` 撤销时长修改、再按 `Ctrl+Z` 撤销第 3 句话 | `TestLiveCal_ReverseSyncPreservesUndoAndCaret` |
| **× 侧栏拖拽 × 中文 IME 组合输入** | 编辑器拼音组合中（`st.Composing()==true`），侧栏或后台更新日程：不吞候选词、不调用 `Buffer.Reset`，组合落字后原子合入补丁零丢失 | `TestLiveCal_ReverseSyncDuringIME` |
| **× `<step>` 边界（BOF / EOF / 嵌套科学组件 / 无 frontmatter）** | 空白文档（无 frontmatter）拖选时段自动在 BOF 合法插入 YAML frontmatter 并在正文追加 `<step>`；文末嵌套 ` ```asterlab ` 时插在闭合围栏之后不破坏 YAML | `TestLiveCal_InsertStepAtBoundaries` |
| **× 分屏同文件 × 单击跳转定位** | 左右分屏同时打开同一 `.md`：侧栏修改时长双屏同步且均不抢焦；单击侧栏步骤块，活跃分屏平滑滚至该 `<step>` 并触发 1.2s 高亮脉冲 | `TestLiveCal_SplitSyncAndClickScroll` |
| **× 窄侧栏 `320px/360px` × 3+ 并发重叠 × 4 主题** | 3 个并行步骤同时间重叠时：当前文档独占 66% 主轨、伴随实验清晰收纳在右侧 32% 伴随轨 + `+N` 悬停展开，零互相遮挡；OLED 纯黑下虚线等待块清晰可辨 | `TestLiveCal_Narrow320OverlapAndThemes` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：交付 `320px/360px` 窄侧栏交互原型，验证「空白拖选 + 锚定插步浮卡」「3+ 并行主副轨收纳」「单击脉冲高亮定位」。
- **Phase 1（P0 核心双向闭环）**：实现 `ComputeStepTagAttrPatch` + `ApplyExternalSurgicalPatch`（彻底消灭 `Buffer.Reset` 砸撤销栈）；打通单缓冲编辑器 `ScrollToStepID` 平滑滚动与脉冲高亮；把 `s.rightCalDrag` 接入 `cancelActiveCalendarDrags()`。
- **Phase 2（P0/P1 直操补全与性能）**：补齐侧栏拖块身改 `at`、待定时芯片拖入、空白拖选框选时段、右键菜单、局部 `Repaint()` 替代全窗 `Invalidate()` 与 3+ 重叠主副轨算法。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [x] **L1 机器下限（Wave 0/2 核心子项已通过）**：`TestCal_RightCalendarDrawer_Adaptive24hAndFoldRails`、`internal/asterdoc/surgical_patch_test.go`（`TestXC001_*` 4 项）在 `go test -race` 全绿，`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规；*M2 待补空白拖选、单缓冲 `ScrollToStepID` 滚动高亮与 3+ 并行主副轨回归*。
- [ ] **L2 像素上限**：待 L2 实机像素审验（`1440×900` / `960×640` × 4 套主题 `@2x`）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 点侧栏日程块不能滚到单缓冲编辑器 `<step>` 行；② 拖改时长砸毁编辑器 Undo 栈；③ 3+ 重叠步骤死盖；④ 拖拽中按 `Esc` 无效；⑤ 缺空白拖选与块身移时 | `ScrollToStepID` 只接了旧卡片视图；反向写回走 `commitDocumentEdit` 触发 `Buffer.Reset`；列数硬编码 2 列；`cancelActiveCalendarDrags` 漏 `rightCalDrag` | 同步对齐 `calendar_day_view.go` 右键菜单与取消链 | 待落 `TestLiveCal_*` 14 项测试 | 立项 `FS-2026-008` 原子活 RFC |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 0 + Wave 2 部分落地**：反向补丁通道接入 `XC-2026-001`（保留 Undo/光标/IME）；`right_calendar_drawer.go` 去除 `06:00–23:00` 截断改自适应 24h+`☾ 00–07`/`☾ 22–24` 折叠带；`cancelActiveCalendarDrags` 纳管 `s.rightCalDrag`；空白拖选、`ScrollToStepID` 与 3+ 主副轨留 M2 | — | `right_calendar_drawer.go` / `calendar.go` / `live_markdown.go` | `TestCal_RightCalendarDrawer_Adaptive24hAndFoldRails`、`TestXC001_*` | 标为 Partially Implemented · M2 Pending |
