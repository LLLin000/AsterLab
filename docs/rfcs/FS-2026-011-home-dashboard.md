# [FS-2026-011] 主页仪表盘（今日议程、快捷延期、置顶项目与空库冷启动引导）

- **状态**：`Partially Implemented (W3 Unified Pantry Alerts L1 Verified) · M2 Pending`（Wave 3 已统一 `homeExpiryAlertItems` 接入 `reagent.EvaluateHealth` / `HealthFlags` 纳入低库存与已耗尽并按严重度排序；D-011-1..4 快捷延期/空库冷启动/置顶排序待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{home.go, vault_launcher.go, tour.go, feedback_welcome.go, tabs.go}`
  - `AsterLab/prototypes/mygo-run/internal/vault/{local_state.go, index.go, vault.go}`
  - `AsterLab/prototypes/mygo-run/{vault_host.go, main.go}`
- **关联活 RFC 与横切协议（双向互链，禁止两头重复定义）**：
  - 消费主日历与排期投影：[FS-2026-007 三级主日历](FS-2026-007-calendar-three-views.md)
  - 消费全局多路计时总线：[XC-2026-002 全局多路计时总线与底栏计时坞](XC-2026-002-global-timer-bus-and-dock.md)
  - 消费 LabOps 效期/低库存/动物房真源投影：[XC-2026-003 LabOps 单一真源同步协议](XC-2026-003-labops-single-truth-sync.md)
  - 消费外部写回纯 `.md` 补丁与原子撤销：[XC-2026-001 外部写回最小字节补丁与 Undo](XC-2026-001-surgical-md-patch-and-undo.md)
  - 联动文件树与置顶目录同步：[FS-2026-012 文件树、自定义 data/、多标签与分屏](FS-2026-012-filetree-tabs-splitpane.md)
- **对标标杆**：Things 3「Today」（克制单焦点、绝不假逾期、一键顺延）+ Obsidian Vault Launcher（零迷惑本地目录冷启动）+ Craft / Linear（信息密度随宽屏呼吸、空态极静且有单一明确行动）

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "主页仪表盘与侧栏已在 Windows 实机像素验收通过（#152 l2-01，零红条）；待 M2 补齐快捷延期与空库冷启动引导（L1 仍 partial）。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: done
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "D-011-1"
    question: "主页逾期任务快捷延期的基准日期？"
    options:
      - "推荐：一律以「今天」为基准（悬停微按钮 + 右键子菜单）"
      - "以原逾期日期顺延"
  - id: "D-011-2"
    question: "空库冷启动首屏形态？"
    options:
      - "推荐：纯净聚焦欢迎态，仅保留单一主 CTA"
      - "展示多张示例模板卡片墙"
verified_commit: "5785b0f"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` W3 局部落地 | **已做（Wave 3）**：`internal/shell/home.go` `homeExpiryAlertItems` 接入 `QuickPantryItem.HealthFlags`（纳入低库存/已耗尽并按严重度排序，同步更新 Tooltip 与实验室实况）。**待做（M2）**：快捷延期/级联撤销、空库冷启动态与置顶排序（D-011-1..4） | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 8 项真代码缺口（`homeExpiryAlertItems` 漏低库存已修；快捷延期无级联/无撤销、逾期列表丢重复路径、冷启动空态割裂、置顶无排序 UI 待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 告警已通过 | `internal/shell/pantry_health_w3_test.go`（`TestPantryHealthUnifiedAcrossHomeAndRightDrawer`）`-race` 全绿；*待 M2 补 `TestHome_*` 全量用例* | 2026-12-30 |
| **内环 · L2 像素上限** | `[~]` 自动化截图已过 · 待 3.2K 人工签收 | Gate 7 `@2x` 导出 `evidence-shell-1186x753-light/dark.png`（瓷面双栏清晰无噪）；4 视口×4 主题手动 3.2K 签收待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **今日议程与诚实逾期判定** | `home.go:220-384` 已实现 `homeAgendaEntryTiming` / `isHomeAgendaEntryOverdue`（不伪造 `09:00`、进行中窗口不标红、已完成永不逾期）；`home.go:458-511` 去重避免同一步骤同时出现在「今日」与「需要处理」 | ① **`home.go:1252-1261` 漏按 `StepID` 去重**：顶部「继续卡片」展示某多天实验的一个逾期步骤时，`if ov.RelPath == cand.RelPath` 把**同一实验的其余逾期步骤一并从「需要处理」中隐藏**！② `home.go:364-366` 当 `tm.DateYMD == ""` 时直接 `return true`（把缺日期的异常项判为逾期），违背“无日期笔记不污染排期”。③ `home.go:131-148` 依赖 `s.CurrentHour` 或 `time.Now()`，但未挂跨午夜/每分钟轻量刷新心跳，长开应用跨 00:00 后「今天」仍停留在昨日。 | **P0** |
| **快捷延期（逾期恢复闭环）** | `home.go:1700-1715` 仅在议程行右键菜单中放了一项「整篇实验顺延到明天」，调用 `s.OnRescheduleExperiment(it.RelPath, nextYMD, "")` 并弹出 Toast | ① **明面入口缺失且未支持级联**：`home.go:1711` 传的是裸 `nextYMD` 而非 `"cascade:"+nextYMD`，导致多天实验 `<step date>` / ```` ```asterlab ```` 锚点未跟着平移，且**没有「顺延到今天 / 明天 / 下周一 / 自选日期」快捷选项**；② **硬编码 `baseT + 1d` 而非相对今天**：若实验是 5 天前逾期，`baseT.AddDate(0,0,1)` 顺延后仍是 4 天前，点完依然停在「需要处理」里像没生效一样！③ **无单步 Undo**：顺延后 Toast 未带 `[撤销]` 按钮且未写入编辑撤销栈；④ **已封存（Sealed）实验未前置拦截**：右键仍可点顺延，写回时才报错。 | **P0** |
| **7 日条与负载指示** | `home.go:1400-1537` 已实现周一至周日 7 日凹槽、`geo.RatioBar`（逾期/进行计划/已完成比例色条）、`SharedPillTransition` 选中态 | ① `home.go:895-930` `homeDateLoad` **仅按 `exp.Date == ymd` 统计**，未展开多天实验的 `D3 / D7` `DaySteps` 投影！导致周四有 `D3` 换液步骤但 7 日条周四显示空白（无负载条），与主日历严重不一致；② 移动端（`<680dp`）7 日条不支持左右手势轻扫翻周（仅能点小箭头）。 | **P0** |
| **置顶项目与固定入口（`HomePins`）** | `home.go:1998-2194` 已实现「固定入口」列表（支持 `file/folder/box/tool`、`trashed/missing` 失效标示 + 一键移除、右键定位/新建）、`local_state.go:299` 已有 `MoveHomePin(id, delta)` | ① **UI 仅截断前 8 项且无展开入口**（`home.go:2005` `if limit > 8 { limit = 8 }`），第 9 个置顶无提示静默消失；② **后端已有 `MoveHomePin` 但前端零排序 UI**（无拖拽/上移下移右键项）；③ **「研究课题」区（`home.go:2302-2352`）仅按笔记数排序取前 6 个且写死打开 `LatestRel`**，不支持右键「固定到主页 / 新建笔记 / 在文件树中定位」，且 `home.go:2332` 比较 `f.ModTime.After(time.Time{})` 恒为真（当 `f.Date == sum.LatestDate` 时被循环后一个文件任意覆盖，并非最新修改文件！）。 | **P1** |
| **空库冷启动引导 & Vault Launcher** | `home.go:2399-2435` 在无课题目录时展示两张 Starter 卡片（「新建实验记录」/「从实验模板起步」）；`vault_launcher.go:150-400` 已实现双栏新建/打开实验库弹窗；`tour.go` 存在 5 步导览 | ① **真·空库首页视觉割裂**：新建空库后首页同时堆叠「暂无安排 + 安排实验」、5 个台面工具大块、「暂无最近笔记」、2 张 Starter 卡、「科研笔记 0 篇 / 实验试剂 0 项」，**首屏出现多个竞争 CTA（违背 P1 原则：首屏唯一主 CTA）**；② `home.go:1590` 点击「+ 安排实验」若直接落盘在根目录造出 `未命名实验.md`，同样制造碎片；③ `tour.go:22-50` 仍保留过时文案（「编辑/实验」而非「设计/执行」、行尾 `✦` 旧提示），未同步纯 `.md` + `<step>` 新范式。 | **P1** |
| **实验室实况与预警投影** | `home.go:880-888, 2561-2623` 展示科研笔记数、实验试剂数与效期提示点 | `homeExpiryAlertItems()` **仅过滤 `expired` / `near_expiry`，漏掉 `low_stock` 低库存与动物房待称重/超载提醒**（与 `XC-2026-003` 审计一致），且 `renderHomeLabPulseSection` 仅读 `s.PantryItems`，未联动活跃计时器数量（应消费 `XC-2026-002`）。 | **P1** |
| **台面工具快捷启动** | `home.go:1802-1942` 5 个工具磁贴（孔板/配液/冻存/试剂/动物房）+ 更多（参考示例） | 桌面端 5 个磁贴放进窄右栏（`Grow(2)` 在 `960px` 视口下仅约 `340px` 宽）时，单个磁贴宽 `< 60px`，文字「动物房」极易挤压裁切；「更多」菜单仅有 1 项「参考示例」。 | **P2** |
| **移动端与快捷键** | `home.go:1043-1089` 桌面顶栏有 `Ctrl+O` 胶囊按钮；移动端采用单栏流式布局 + 下拉刷新 | 主页聚焦时缺少轻量键盘导航（`[`/`]` 切周、`T` 回今天、`N` 新建），且桌面端「新建笔记」按钮直接调 `triggerCreateBlankExperiment()` 未预填当前选中日期 `s.HomeDate`（若用户在看明天想新建明天实验，却创建了无日期笔记）。 | **P2** |

### 1.2 待拍板设计决策（需用户确认）

> 以下 4 项涉及主页信息密度与核心交互取舍，已给出推荐方案，请用户在评审时拍板：

1. **【决策 D-011-1】「需要处理（逾期）」行的快捷延期交互形态与基准日期**
   - **推荐方案（悬停微按钮 + 右键完整子菜单，一律以「今天」为基准）**：
     - 逾期条目悬停时，右侧除「继续 →」外显示一枚克制次级图标按钮 `↻ 顺延`（点击展开 3 项极轻 Popover：`移至今天` / `移至明天` / `自选日期…`，同时右键菜单保留同源选项）；
     - 逾期基准一律相对**今天**（如 5 天前逾期的实验点「移至今天」→ 改至今日、「移至明天」→ 改至明日），**彻底修复当前 `baseT + 1d` 顺延完仍逾期的问题**；
     - 多天实验默认执行**级联平移**（调用 `XC-2026-001` 原子写回 frontmatter `date` + `<step date>` + 块内锚点），并出右上角半透明轻提示 `已顺延至 2026-12-30 [撤销]`（5 秒单步原子回滚）。
   - **备选方案**：不在行内显示顺延图标，仅收归右键菜单，但仍必须改为相对「今天」计算并支持撤销。
2. **【决策 D-011-2】空库冷启动首屏形态（0 笔记且 0 试剂的新手 Vault）**
   - **推荐方案（纯净聚焦欢迎态，严格遵守 P1 单一主 CTA）**：
     - 当 `noteCount == 0 && len(s.Experiments) == 0 && len(s.HomePins) == 0` 时，主页折叠「7 日条 / 暂无最近笔记 / 0 篇 0 项统计」等空噪音区块，改为居中克制白纸引导区：
       - **唯一主 CTA**：「+ 新建第一篇实验记录」（支持选择课题名或直接进白纸 `.md`）；
       - **下方 2 个次级轻量卡片**：「从标准实验模板起步（CCK-8 / WB / 细胞传代）」与「导入已有本地目录 / 切换实验库」；
       - 一旦库内出现 ≥ 1 篇非模板笔记，立刻平滑切换为完整今日议程双栏仪表盘。
   - **备选方案**：空库也保持完整仪表盘骨架，仅用空态占位文案填充各区块。
3. **【决策 D-011-3】主页「固定入口（`HomePins`）」与侧边栏「置顶 / 常用（`PinnedNotes`）」是否合并为同一真源？**
   - **推荐方案（保持分工、单向映射清晰，避免概念打架）**：
     - 侧边栏「置顶 / 常用」专管**文件树内高频文档/课题目录**（纯路径列表 `config.json:pinnedNotes`）；
     - 主页「固定入口」专管**跨实体工作台快捷入口**（文件、课题目录、`-80°C` 冻存盒、台面工具，存 `.asterlab/local_state.json:homePins`），支持全部展开（`> 8` 项显示 `展开全部 (N)`）与右键「上移 / 下移」调序（接通已有 `MoveHomePin`）。
   - **备选方案**：合并两者为单一置顶列表，侧边栏仅过滤展示其中的文件与文件夹。
4. **【决策 D-011-4】在主页选中未来某一天（如明天）点击「+ 安排实验」时的落点**
   - **推荐方案（对齐 `FS-2026-007` D1，零根目录碎片文件）**：
     - 弹出轻量锚定新建卡（选目标课题文件夹 + 标题 + 可选模板，默认自动带入 `date: <s.HomeDate>`），回车后才落盘并打开，绝不在根目录静默生成 `未命名实验.md`。
   - **备选方案**：直接新建并打开，自动写入 `date: <s.HomeDate>`，后续由用户重命名/移动。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **3 秒看清今天要做什么**：打开 AsterLab 默认落于永久固定、不可关闭的 `TabHome`；首屏一眼锁定当前最紧迫的一步（Leica Spotlight 继续条）、本周 7 日负载分布（含多天实验 `D0/D3/D7` 真实投影）与今日操作/等待/逾期分桶。
2. **诚实且低焦虑的科研状态**：绝不给无 `start_time` 的实验伪造 `09:00` 报警；绝不把正在进行时间窗口内的实验标成红色逾期；绝不把无 `date` 的普通文献笔记塞进「待安排」污染视口；逾期条目 1 步顺延且可撤销。
3. **跨实体工作台枢纽**：一跳直达固定入口（课题/文件/冻存盒/台面工具）、最近笔记、课题卡片、常用模板与实验室实况（笔记/试剂效期+低库存/进行中计时器）。
4. **零挫败冷启动**：空库首次进入无空壳噪音、无过时导览黑话、唯一主 CTA 直接开始记录。

### 明确不做（Non-Goals）
- 不在主页内塞入完整月历网格或时间轴拖拽泳道（归 [FS-2026-007 三级主日历](FS-2026-007-calendar-three-views.md)）。
- 不在主页内直接编辑实验正文、孔板或配液公式（归 `TabFile` 科学笔记）。
- 不在主页放置无日期普通笔记的全量列表（归左侧文件树与 `Ctrl+O` 快速跳转）。
- 不在主页堆砌高饱和度红绿警报横幅（严格遵守 `DESIGN_SYSTEM.md` §5 两级克制反馈）。

---

## 3. 外环：面包板业务流（6 步闭环）+ 权威落盘契约

### 3.1 六步业务回路（Places → Affordances → Connections）

| 闭环阶段 | 触点 / 界面位置（Places & Affordances） | 契约行为与连接（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | 左轨「主页」图标 / 永久固定首标签 `TabHome` / 冷启动默认落点；顶栏 `快速跳转 (Ctrl+O)` 与唯一主 CTA `+ 新建笔记` | 打开任意模态框（`Ctrl+O` / `Ctrl+P` / Vault Launcher / 同步冲突面板）或右键菜单时屏蔽主页快捷键；已激活「顺延 Popover」在切日期或滚动时自动收起 |
| **2. 前置防呆** | 逾期顺延拦截已封存（Sealed）实验；`HomePins` 自动探测已删/入回收站目标显示「已移入回收站 / 已失效」+ 一键「移除」；无日期笔记严禁进入今日/待安排 | 绝不静默对只读/已封存 `.md` 写盘；绝不点击失效 Pin 报错崩页（失效态点击弹出克制提示「目标已移入回收站，可在回收站恢复或移除此入口」） |
| **3. 过程反馈** | 切换 7 日条日期即时 `NumericRoll` 刷新范围与计数；快捷顺延走 `XC-2026-001` 原子写回；Vault 切换/大库扫描 `>300ms` 展示克制骨架占位而非空白闪烁 | 移动端支持顶部下拉刷新重载索引与当日投影；顺延完成后右上角单行半透明轻提示附 `[撤销]`（5s） |
| **4. 终态收敛** | ① 点击继续卡 / 议程行 → 通过 `dispatchOpenIntent(OpenModeLab)` 精准打开目标 `.md` 并定位至 `StepID`；② 顺延 → 原子写回 `.md` frontmatter `date` + 级联锚点；③ 固定/排序/移除 → 原子写入 `.asterlab/local_state.json` | 主页自身**绝不维护第二份日程真相**，只消费已落盘 `.md` + `VaultIndex` + `XC-2026-002` + `XC-2026-003` 只读投影 |
| **5. ERP 可恢复错误** | 目标笔记在外部被删除 / 磁盘只读 / 顺延写盘冲突 | 三段式中文轻提示（或阻塞冲突模态框）：说明原因 + 明确本地笔记安全 + 提供「刷新索引」/「重试」/「打开原文件」 |
| **6. 跨表面同步** | 主页顺延/新建/置顶 ↔ 主日历 (`FS-2026-007`) ↔ 右侧实时日程 (`FS-2026-008`) ↔ 文件树 (`FS-2026-012`) ↔ 已打开的 `.md` 编辑器 (`XC-2026-001`) | 顺延后若目标 `.md` 正打开在任一标签或分屏，按 `XC-2026-001` 最小补丁刷新不丢焦；文件重命名/移动后由 `vault.rewriteHomePinsPrefix` 实时更新主页固定入口 |

### 3.2 主页动作 ⇄ 持久化落盘权威表（8 列）

| # | 主页操作 | 写回目标位置 | 写入前示例 | 写入后标准落盘 | 兼容性与向后兜底 | Undo 粒度 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 逾期/当日项快捷顺延（移至今天/明天/自选日期） | 目标 `.md` Frontmatter + 正文 `<step date>` + 块内日期键 | `date: 2026-12-24` | `date: 2026-12-29`（经 `XC-2026-001` 级联平移 `+5d`） | 兼容旧键 `scheduled_date`；保留原 YAML 注释与顺序 | 单步原子（5s Toast 撤销 + `Ctrl+Z`） | `TestHome_QuickRescheduleRelativeToTodayAndUndo` |
| 2 | 空日「+ 安排实验」创建 | 选定课题目录下新 `.md` | 无 | `---\ntitle: ...\ndate: <s.HomeDate>\nstage: planned\n---` | 取消弹窗 0 文件写入；不污染根目录 | 可移入回收站 | `TestHome_CreateScheduledNoteNoRootTrash` |
| 3 | 固定/取消固定到主页 | `.asterlab/local_state.json` (`homePins`) | `homePins: []` | 追加 `{id, kind, target, subTarget, label}` | 兼容旧 `local_state.json` 无 `homePins` 字段 | 轻提示 `[撤销]` 恢复 | `TestHome_PinUnpinPersist` |
| 4 | 固定入口上移 / 下移排序 | `.asterlab/local_state.json` (`homePins`) | `[A, B, C]` | `[B, A, C]`（调用 `v.MoveHomePin`） | 越界 `delta` 安全钳制不报错 | 单步可逆 | `TestHome_ReorderPinsPersist` |
| 5 | 从模板卡片一键新建 | 目标课题目录新 `.md` | `templates/CCK8.md` | 复制模板内容并重置 `date: <today>`、`stage: planned` | 模板原文件永不被改动 | 可移入回收站 | `TestHome_LaunchFromTemplateSetsToday` |
| 6 | 跨午夜日期推进 | 纯内存 `s.HomeDate`（仅当原值等于旧昨日时自动前推） | `HomeDate: 2026-12-28` | `HomeDate: 2026-12-29` | 若用户手动停在历史周回看则不强行跳走 | 无需 | `TestHome_MidnightRolloverRespectsManualBrowse` |
| 7 | 切换/新建本地实验库 | 全局配置 `recentVaults` + 新库 `.asterlab/` | 无或旧库 | 校验路径可写并初始化 `templates/`、`assets/`、`.asterlab/` | 路径不可写诚实拦截不崩 | 随时可切回旧库 | `TestHome_VaultLauncherSwitchAndRollback` |
| 8 | 课题卡片右键操作 | 不改原文件 / 写 `local_state.json` | — | 「在此课题新建笔记」/「固定到主页」/「在文件树中定位」 | 与文件树 `FS-2026-012` 菜单语义完全一致 | — | `TestHome_ProjectCardContextMenu` |

---

## 4. 中环内核与前端八维完备契约

### 4.1 后端投影接口与性能预算

```go
// HomeAgendaProjectionProvider 统一由 Vault 索引 + 多天 DaySteps 投影提供，
// 保证主页 7 日负载与主日历 FS-2026-007 100% 同源，绝不再各算一套。
type HomeDayLoad struct {
    DateYMD string
    Overdue int // 严格 past-date 或 timed 已结束未完成
    Active  int // 进行中（含当日窗口内与 D3/D7 跨天步骤日）
    Planned int // 已计划待开始（含多天步骤日）
    Done    int // 已完成
}

type HomeQuickRescheduleReq struct {
    RelPath     string
    TargetYMD   string // 相对 today 解析后的真实日期（如 today / today+1 / 用户自选）
    Cascade     bool   // 默认 true：多天实验级联平移 <step date> 与块内日期锚点
}
```

- **修复 `homeDateLoad`（`home.go:895`）**：必须遍历 `exp.DaySteps` 中经 `resolveDayStepDateYMD(exp.Date, step)` 映射落到 `ymd` 的步骤，使多天实验的 `D3`/`D7` 准确点亮 7 日条比例色条。
- **修复 `collectHomeProjectSummaries`（`home.go:2332`）**：新增 `LatestModTime time.Time` 字段，严格比较 `f.ModTime.After(sum.LatestModTime)` 确定课题内「最近更新笔记」。
- **性能预算**：
  - 1,000 篇 `.md` 库冷渲染 `homeView()` `< 8 ms`（消费已缓存 `VaultIndex` / `s.Experiments` 内存投影，渲染期 **0 次磁盘 `os.ReadFile`**）；
  - 切换 7 日条任意日期 `< 4 ms`（`MYGO_CHECK_DAMAGE=1` 帧一致性通过）。

### 4.2 前端八维完备契约

1. **① 数据与 `5+N` 有限状态机**：
   - `Ideal`：有今日议程 + 置顶 + 最近 + 课题 + 实验室实况；
   - `AllDone`：今日安排全部完成且 0 逾期 → 展示克制「今日实验已全部完成」绿点横条（`home.go:1271`）；
   - `EmptyVaultColdStart`：0 非模板笔记且 0 置顶 → 切换纯净冷启动引导态（决策 D-011-2）；
   - `EmptyDay`：有库但选中日期无安排 → 单行「暂无安排」+ `+ 安排实验` 幽灵按钮；
   - `Loading`：Vault 切换或首次索引建立 `>120ms` → 展示 `kit.SkeletonCard` 骨架；
   - `Partial / BrokenPin`：个别 `HomePin` 指向文件已删或入回收站 → 仅该行标 `tok.Warning` +「移除」，不影响其余区块；
   - `Error`：Vault 目录不可访问 → 居中克制恢复卡（「打开其他实验库」/「重试」）。
2. **② 交互、焦点与键盘/IME 纪律**：
   - 主页无常驻文本输入框，键盘焦点清晰落于当前聚焦按钮（`kit.ApplyFocusRing`）；
   - 支持无修饰快捷键（仅当无弹窗、无输入框聚焦且 `TabHome` 激活时）：`[` / `]` 上/下一周、`T` 回到今天、`Ctrl+O` 快速跳转、`Ctrl+N` 新建笔记；
   - 「顺延 Popover」与「安排实验弹窗」遵循中文 IME `Composing()` 守卫与 `Esc` 退栈归位。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - `3.2K`（`2560+`）：内容区最大宽度封顶 `1560px`（`home.go:975`）居中，左 3 : 右 2 双栏不拉成面条；
   - `1440×900`：标准双栏 `3:2`，台面工具 5 磁贴在右栏宽 `< 420px` 时**自动折为 3+2 网格**（修复窄右栏挤压「动物房」）；
   - `960×600`：单栏或紧凑双栏（阈值 `homeWideTwoColBreakpoint = 820`，需扣除已展开侧栏宽度），`900×600` 首屏唯一主 CTA `+ 新建笔记`；
   - `402×874`（移动端）：单栏卡片流，所有触控行/按钮 `MinHeight >= 48dp`（`mobileTouchMin`），底部留白避让悬浮玻璃底栏与 `SafeArea`，支持下拉刷新与 7 日条左右横扫翻周；
   - 4 套主题（默认浅 / 暖纸 / 默认深 / OLED 纯黑）：100% `theme.GetTokens`，零字面量色值/字号/间距。
4. **④ 错误恢复与单步原子 Undo**：
   - 主页顺延走 `XC-2026-001` 原子提交，返回 `undoToken` 挂载于右上角轻提示 `[撤销]` 按钮（5s 有效）并压入目标文档 Undo 栈；
   - 取消固定/移除失效入口支持 5s 轻提示 `[撤销]` 恢复。
5. **⑤ 文案与权威词汇红线**：
   - 状态词严格限定单一词表：`进行中` / `已完成` / `未开始` / `需要处理` / `正在等待` / `待安排` / `待定时`；
   - 清理 `tour.go` 内过时词汇（「编辑/实验」→「设计/执行」，移除 `✦` 启发式旧引导，零 `.asterml`/`AsterML` 术语）；
   - 全部数字/日期/时间启用 `style.FontFeatures("tnum")`。
6. **⑥ 单真源、接口契约与生命周期**：
   - `TabHome` 全局单例永久固定于首个叶子分屏（`tabs.go:320`）；
   - 跨午夜定时心跳使用低频分钟级检查，销毁/切库时自动停止防泄漏；
   - 实验室实况卡片直接订阅 `XC-2026-002`（活跃计时器数）与 `XC-2026-003`（效期 + 低库存 + 动物房待办），绝不重复实现筛选逻辑。
7. **⑦ 横向兄弟组件清扫（Horizontal Sibling Sweep）**：

| 兄弟表面 / 文件 | 共用模式 | 清扫对齐点 |
|---|---|---|
| `internal/shell/calendar.go` | 日期负载统计、快捷顺延级联、空日新建 | 统一复用 `HomeDayLoad` / 多天 `DaySteps` 投影与 `XC-2026-001` 级联顺延，消除主页与日历数字不一致 |
| `internal/shell/right_calendar_drawer.go` | 「正在等待 / 进行中 / 已逾期」状态语义与时间展示 | 统一复用 `homeAgendaEntryTiming` / `isHomeAgendaEntryOverdue` 诚实逾期规则 |
| `internal/shell/file_tree.go` | 课题目录右键菜单、置顶同步 | 课题卡片右键与文件树目录右键保持同词表、同行为 |
| `internal/shell/tour.go` | 新手冷启动导览文案 | 同步更新为纯 `.md` + `<step>` + `设计 ↔ 执行` + 备料速记本新范式 |

8. **⑧ 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 插入/新建路径** | 空日「+ 安排实验」与顶部「+ 新建笔记」绝不在根目录静默产生 `未命名实验.md` 碎片；从模板新建永不改写母版 | `TestHome_CreateAndTemplateNoPollution` |
| **× 跨表面顺延与多天投影** | 逾期多天实验一键「移至今天」后，7 日条今日/D3 负载条、主日历、右侧日程与已打开 `.md` 同步更新且 `Ctrl+Z`/Toast 可单步撤销 | `TestHome_QuickRescheduleSyncAllSurfaces` |
| **× 同实验多逾期步骤去重** | 同一实验 2 个逾期步骤，顶部继续条展示最早 1 步，其余 1 步仍保留在「需要处理」列表（按 `RelPath + StepID` 精确去重，不误吞） | `TestHome_OverdueDedupByStepID` |
| **× 切库与冷启动边界** | 从有数据 Vault 切到全新空 Vault 后，`HomeDate`/`HomePins`/`TodayAgenda` 全量重置无残留并进入纯净冷启动引导态 | `TestHome_SwitchToEmptyVaultColdStart` |
| **× 分屏与多标签共生** | `TabHome` 放左分屏、`.md` 放右分屏时，右分屏修改 `date` 或勾完步骤保存后，左分屏主页即时刷新且绝不抢走右分屏编辑器焦点 | `TestHome_SplitPaneLiveRefreshNoStealFocus` |
| **× 4 视口极端宽度** | `3.2K / 1440 / 960 / 402` 下 5 个台面工具、7 日条、长中文标题+路径无截断爆框，空库首屏仅 1 个主 CTA | `TestHome_DefensiveLayout4Viewports` |

---

### 4.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：主页为只读跨表面聚合仪表盘，**不承担配液或统计拟合计算**；但必须守住多天日程/低库存/效期/计时器的跨表面科学口径一致性与冷静视觉规范。

| 约束维度 | 引用公理 | 内核 / 界面契约 |
|---|---|---|
| 告警单一真源与零 URI 泄漏 | `SCI-005.2` | `homeExpiryAlertItems` 统一消费 `reagent.EvaluateHealth` / `HealthFlags`（含临期、过期、低库存、已耗尽），只显示试剂名、余量与天数，严禁透出 `pantry://` 或内部 ID |
| 诚实逾期与跨天投影 | `SCI-001.1`, `SCI-002.5` | 无日期笔记绝不判为逾期；`homeDateLoad` 必须展开多天实验 `DaySteps`（`D0/D3/D7`），与主日历一致；快捷顺延以「今天」为基准级联平移且不修改历史 `actual_at` |
| 冷静表达与单位一致 | `SCI-005.2`, `SCI-001.2` | 正文与提醒区禁用刺眼红框横幅与多余装饰图标；所有时长/余量/天数启用 `tnum` 且数值与单位间保留 1 空格 |

- **验证场景**：一只 `0.25 L`（阈值 `300 mL`）且 20 天后到期的 `DMEM`，在首页提醒、右抽屉与货架三处同时命中临期+偏低且单位一致；5 天前逾期的多天实验在主页点「移至今天」后同步平移 `<step date>` 并支持 5s `撤销`。

---

## 5. 分阶段里程碑

- **M1（正确性止血）**：修复 `StepID` 逾期去重、相对今日的级联顺延 + 5s 撤销、`homeDateLoad` 多天 `DaySteps` 投影、`collectHomeProjectSummaries` 最新修改时间比较。
- **M2（冷启动与置顶完整闭环）**：落地空库纯净冷启动态、更新 `tour.go` 文案、补齐 `HomePins` 全部展开与上/下排序 UI、接入 `XC-2026-002`/`XC-2026-003` 实况指标。
- **M3（多视口与实机验真）**：补齐窄右栏台面工具 3+2 折行、移动端 7 日条横扫翻周、跨午夜自动推进及 4 视口 × 4 主题 `@2x` 像素审验。

---

## 6. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 单测与竞态**：`go test -race ./internal/shell -run TestHome_` 全部绿灯（含上述六轴矩阵全部用例）。
- [ ] **L1 静态与帧一致**：`python scripts/ci/check_ui_hygiene.py`（0 违规）、`python scripts/ci/check_mygo_vet.py`（0 违规）、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：`3.2K / 1440 / 960 / 402` × 4 主题 ×（满载日程态 / 今日全完成态 / 空库冷启动态）`@2x` 真实窗口截图逐张审验。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | ① 逾期顺延传 `baseT+1d` 导致多天前逾期项顺延后仍逾期且未级联、无撤销；② `homeDateLoad` 漏多天 `DaySteps`；③ 逾期去重误吞同实验其余步骤；④ 空库多 CTA 竞争 + `tour.go` 文案过时；⑤ `collectHomeProjectSummaries` 时间比较恒真 | `home.go:895, 1255, 1710, 2332` 与 `tour.go:22` 历史演化未闭环 | 联动 `calendar.go`、`right_calendar_drawer.go`、`file_tree.go` 与 `XC-2026-001/002/003` | 待落 `TestHome_*` 6 项矩阵用例 | 立项本活 RFC `FS-2026-011` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 统一试剂告警落地**：`internal/shell/home.go` 的 `homeExpiryAlertItems` 改经 `QuickPantryItem.HealthFlags`（`reagent.EvaluateHealth`）纳入低库存与已耗尽并按严重度排序，同步更新 Tooltip 与实验室实况 | — | `internal/shell/home.go` / `right_drawer.go` / `tabs.go` | `TestPantryHealthUnifiedAcrossHomeAndRightDrawer` | 标为 `Partially Implemented (W3 Unified Pantry Alerts L1 Verified) · M2 Pending` |
