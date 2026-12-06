# AsterLab V1.0 产品收口、Agenda-first Home 与科研闭环设计规范（Stage 0 Final）

- **状态**：Stage 0 Final 冻结定稿（范围与契约已冻结，进入 M1-A / M2 并行施工）
- **基线分支**：`feat/adr-0003-workspace-loop`（远端 HEAD `8a8e2e7` *ADR-0003 Hardening*；本地叠加了 1 个清理提交 `282f1c0` 移除历史 Rust/Web/Slint 与过时证据并解耦 Pure-Go SDK 检查）
- **关联权威**：[`CONTEXT.md`](../../CONTEXT.md) · [`docs/adr/0002-asterml-vault-pure-go-core.md`](../adr/0002-asterml-vault-pure-go-core.md) · [`docs/adr/0003-vault-run-ledger-and-scigraph-continuity.md`](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) · [`docs/product/design-system.md`](./design-system.md) · [`docs/product/ux-contract.md`](./ux-contract.md)

---

## 0. 代码现状审计（Stage 0 Reality Check）

开工前基于当前仓库源码核实的真实实现现状如下（所有设计决策均以此为准，不凭空假设文件或接口）：

| 模块 / 领域 | 源码实际位置 | 已核实代码现状与限制 |
|---|---|---|
| **Tab 与分屏持久化** | `prototypes/mygo-run/internal/shell/tabs.go`、`vault_host.go:282,519` | `TabKind` 为 `uint8` 枚举（`TabCalendar=0`, `TabFile=1`, `TabPantry=2`）；`WorkspacePersistState` 序列化保存至 `.asterlab/workspace.json`，由 `RestorePersistState` / `ExportPersistState` 读写。尚无 `TabHome` / `home.go`。 |
| **日历与今日议程** | `prototypes/mygo-run/internal/shell/calendar.go`、`internal/vault/index.go:872` | `TabCalendar` 已具备月/周视图、实验/试剂/动物房三域排期、拖拽改期、日弹窗及 `renderTodayAgendaStrip`（`calendar.go:1831`，在 `total == 0` 时直接 `return` 不渲染）。`VaultIndex.TodayAgenda(now)` 仅按今天计算四分区，需泛化为 `AgendaForDate(targetDate, now)`。 |
| **快捷键映射** | `prototypes/mygo-run/internal/shell/shell.go:316`、`hotkeys.go` | 真实快捷键：`Ctrl+O`（快速打开）、`Ctrl+K` / `Ctrl+P`（命令面板）、`Ctrl+Shift+F`（Vault 全库搜索）、`Ctrl+N`（新建实验）。 |
| **响应式与移动端判断** | `prototypes/mygo-run/internal/shell/mobile.go:28,509` | `IsMobileLayout(c)` 判断 `ForceMobilePreview || runtime.GOOS == "android" || runtime.GOOS == "ios" || w < 680`；桌面端窄窗/分屏需结合实际可用内容区宽度判断。 |
| **配置与同步边界** | `prototypes/mygo-run/internal/vault/vault.go:36-65,247-254,646,690`、`internal/syncengine/pathnorm.go:160` | `config.json` 参与同步但**无字段级合并**（并发修改保留冲突副本，仅 `pantry.jsonl` 有专用合并）；`local.json` 与 `workspace.json` 为本机隔离文件；`SaveConfig()` 当前构造全新 `LocalMachineState` 覆盖 `local.json`（若不收口为原子读改写，改主题/缩放将清空 `HomePins`）；`Vault.Rename`/`Vault.Move` 未维护 `HomePins`。 |
| **Workbench 与示例 SOP** | `prototypes/mygo-run/internal/tools/tools.go:22-27`、`main.go:4584`、`vault_host.go:217` | `tools.Workspace` 已统一承载 `ToolPantry`（含试剂货架 / 冻存盒 / 动物房 `pantryViewTab`）、`ToolSOP`、`ToolPlate`、`ToolDilution`；`main.go:4584` `ListSOPs` 返回 4 个内置方案；`vault_host.go:217` 初始化空 Vault 时仍调用 `v.SeedTemplates(defaultTemplateSeeds())`，需与“参考示例不自动污染个人模板”收口一致。 |
| **科研数据导入/导出** | `prototypes/mygo-run/experiment_page.go:1987-2135,2221,2267,2279`、`internal/labio/` | `importPlateMatrixBytesIntoDoc` 目前静默绑定第一块 `plate`、**未保存原始 CSV/XLSX 至 `assets/`**、写入了 `group`/`timepoint`/`replicate` 但只声明了 `well`/`value` 两列；`buildTidyObservationsFromDoc` 仅提取第一个数值列（`valueKey == ""`）并在无 `container_ref` 时静默回退至 `defaultPlateID`（`graph.PrimaryPlate()`），且无单表过滤。 |
| **文本转换与 NL 建议** | `prototypes/mygo-run/internal/asterdoc/view.go:4051`、`nl_doc_suggest.go` | 已有 `format_checklist` 与 `SuggestDocumentModules`；尚无 `text_convert.go`。 |

---

## 1. 四层信息架构与产品范围边界

### 1.1 四层派生架构（文档为唯一事实源）

AsterLab 绝不做成平行于实验文档的第二个“任务管理软件”。一切状态与视图严格围绕 `.asterml + Vault + SciGraph` 派生：

```text
  [ Home · 工作入口 ]         ── 今天做什么、最近在做什么、快速进入哪里（派生视图）
          │
          ├──▶ [ Experiment ]  ── .asterml 实验档案本体（设计 / 执行 / 记录 / 回顾）
          ├──▶ [ Workbench  ]  ── 孔板速排 / 配液计算 / 冻存盒 / 试剂 / 动物房 / 示例（可独立用，也可回写实验）
          ├──▶ [ Calendar   ]  ── 完整月历、周历、三域排期与跨天时间预测（从文档派生）
          └──▶ [ Knowledge  ]  ── 历史实验、个人模板、文件树与跨库全文搜索（Ctrl+Shift+F）
```

### 1.2 产品与平台边界

1. **实验文档是唯一事实源**：一份 `.asterml` 即一份具体实验档案；计划、执行、计时、观察与读数均属于该档案。
2. **示例 SOP 定位收口**：保留 `main.go:4584` 的 4 个内置方案，但明确降级为 Workbench 内的**「参考示例（Examples）」**——不作为新实验默认模板、不强制用户遵循、不上 Home，用户可复制修改为个人模板。
3. **V1.0 平台范围与五大核心环节**：
   - **Windows x64** 为 V1.0.0 正式主发布平台；
   - **macOS** 随 Release 保留构建与 Beta 分发，但不作为 Windows x64 V1.0.0 正式发布阻塞项；
   - **移动端（Android / iOS）**维持既有的只读 / 轻量 AsterML Viewer 定位，不把完整双向 Vault 同步作为 Windows V1.0 的发布阻断条件；
   - **V1.0 五大核心闭环**：`01 写实验`（自由笔记与科学模块）· `02 安排实验`（跨天计划与时间预测）· `03 做实验`（步骤、计时与现场记录）· `04 记录结果`（原始数据、读数与溯源）· `05 复用实验`（历史方案、个人模板与组件级复用）。

---

## 2. `ux-contract.md` §5 前置视觉审计与 3 套 Home 版式对照

### 2.1 现有基线截图与页面职责

- **基线截图（仓库实拍）**：
  - 宽屏桌面（月视图）：[`../sdk/evidence/v2-visual-catalog/home_calendar_month_light.png`](../sdk/evidence/v2-visual-catalog/home_calendar_month_light.png)
  - 宽屏桌面（周视图）：[`../sdk/evidence/v2-visual-catalog/home_calendar_week_light.png`](../sdk/evidence/v2-visual-catalog/home_calendar_week_light.png)
  - 窄屏桌面（`900×600`）：[`../../prototypes/mygo-run/internal/shell/evidence-shell-900x600-light.png`](../../prototypes/mygo-run/internal/shell/evidence-shell-900x600-light.png)
  - 移动端参考：[`../sdk/evidence/v2-visual-catalog/mobile_workbench_calendar_light.png`](../sdk/evidence/v2-visual-catalog/mobile_workbench_calendar_light.png)
- **表面职责（引用 `ux-contract.md` §1）**：`TabHome` 承担「全局工作入口」（今日议程聚焦、最近/固定入口跳转、台面工具直达与空白实验发起），不承载完整月/周排期编辑（由 `TabCalendar` 负责），也不承载模块正文编辑（由 `TabFile` 负责）。
- **典型场景**：研究者清晨打开桌面端，第一眼确认今日待办实验与逾期提醒，一键继续未完步骤；或在实验台前快速查冻存盒、算配液，或新建空白实验记录。
- **遵循规则 ID**：`UX-IA-1`、`UX-P1`（首屏唯一 Primary CTA）、`UX-P3`（`Tokens` 单源）、`UX-P4`（内容决定版式）、`UX-LAYOUT`、`UX-DONE`。

### 2.2 中央内容区可用宽度计算（为何不能按窗口总宽判断）

桌面端扣除左侧 `40px` Ribbon、展开的 Vault 文件树（`~240px`）以及可选右侧 Companion Drawer（`~300px`）后，中央 Pane 实际可用宽度 `contentW` 远小于窗口总宽：
- `1360×880` 窗口展开左树时 `contentW ≈ 1080dp`，若同时开右抽屉则 `contentW ≈ 780dp`；
- `900×600` 窗口展开左树时 `contentW ≈ 620dp`。

因此，Home 布局**必须以 Home 所在 Pane 的实际可用宽度 `contentW` + `IsMobileLayout(c)` 为依据**，而不是直接拿整窗宽度做 `>=960dp` 一刀切。

### 2.3 三套 Home 版式方案对比与选型

| 方案 | 版式结构 | 优点 | 缺点 / 取舍 | 结论 |
|---|---|---|---|---|
| **方案 1：48%/52% 均分双栏 + 迷你月历** | 左侧迷你月历 + 四分区；右侧 6 个功能块平铺 | 入口全 | 迷你月历与 `TabCalendar` 功能重复且占高；右侧 6 块像仪表盘堆砌；`680–959dp` 中等宽度未定义 | **淘汰** |
| **方案 2：全单栏纵向启动页** | 单列从上到下排列周条、议程、工具、书签、最近 | 任意宽度都不会挤 | 宽屏（`1360×880`）右侧大量留白，台面工具与最近实验容易掉出首屏折叠线外 | **备选** |
| **方案 3：Agenda-first 自适应布局（推荐）** | **周日期条 + 动态主 CTA + 60/40 非对称轻侧栏** | 不重复月历；首屏聚焦“今天做什么”；右侧只放轻量操作入口与单行列表；三档断点全覆盖 | 需抽象 `AgendaForDate` 并处理中等宽度切栏阈值 | **推荐** |

### 2.4 方案 3 三档自适应断点规范

1. **宽工作区（`!IsMobileLayout(c) && contentW >= 820dp`）**：
   - **左主栏（~60%）**：顶部「今天 / YYYY 年 M 月 D 日 · 星期X」+ 横向 7 日周日期条（含 `‹ 上一周`、`返回今天`、`下一周` 与「完整日历 ↗」）+ 所选日期议程（顶部优先呈现具名「需要处理」行如 `Biofilm · 染色记录 / 已逾期 2 小时 [继续 →]`，无任务时显示「该日暂无安排的实验」空态，不消失）。
   - **右轻侧栏（~40%）**：
     - P0 固定主入口：右上角固定 **`+ 新建实验`** 主按钮（位置与文案恒定不跳动）+ 快速打开 `Ctrl+O` / 全库搜索 `Ctrl+Shift+F`；
     - P0 轻量横向工具入口：`孔板` · `配液` · `冻存` · `试剂` · `更多`（统一单色线性图标，**严禁 Emoji 混用**）；
     - P1 固定入口（`HomePins` 单行列表，最多 6–8 条，长名称单行省略加完整名称 Tooltip）；
     - P1 最近实验（3–5 条，排除 `templates/`）；
     - P2 条件异常提示（仅在存在逾期实验或临期/过期试剂时出现；**Home 内不重复展示运行中 Timer**，全局计时器统一由底部状态栏承载）。
2. **中等工作区（`!IsMobileLayout(c) && contentW < 820dp`，覆盖 `900×600` 开树/分屏）**：
   - 自动退化为单栏纵向流：标题与固定 `+ 新建实验` → 周日期条与四分区议程 → 横向工具入口条 → 固定入口与最近实验。
3. **移动端（`IsMobileLayout(c)`）**：
   - 单栏移动端 Home，与现有移动端底岛（`mobile.go`）协同。

> **固定 `+ 新建实验` + 具名「继续实验」排序与原生视觉硬规（`UX-P1` / `UX-P4`）**：
> - **`+ 新建实验` 按钮位置与文案恒定**：始终固定在 Home 顶栏右上角，不随逾期状态改变主按钮含义；
> - **具名「需要处理」推荐排序**：左栏议程顶部按确定性优先级突出一条具名继续入口：`已逾期 active 步骤（逾期最久优先）` → `今日到期 active 步骤（时间最近优先）` → `进行中最近操作实验`；
> - **原生工作台视觉约束**：无嵌套卡片、左右栏无背景色差（仅靠留白与 `1px HairlineDivider` 纵横分割）、无欢迎语/统计大数字/宣传语、正常状态保持黑白灰（Amber 仅用于「需要处理」等需注意信号）。

---

## 3. 交互与数据契约（P0 / P1 收口）

### 3.1 Tab 生命周期、枚举兼容与 `workspace.json` 无损迁移（P0）

1. **全局标签生命周期契约**（解决分屏歧义）：

| 对象 | 生命周期与多开规则 | 分屏行为 |
|---|---|---|
| `TabHome` | **全局唯一，固定首位，不允许关闭** | 任意分屏内点击 `+` 或双击标签栏空白处，均**聚焦全局 `TabHome`**，绝不在各分屏重复创建 |
| `TabCalendar` | 全局唯一，可关闭 | 从 Home「完整日历 ↗」或 Ribbon 打开/聚焦 |
| `TabFile` | 允许多开 | 支持在多个 Pane 并排打开同一或不同 `.asterml` |
| `TabWorkbench` | **全局唯一**，内部通过工具路由切换 | 切换工具、切换标签或分屏时**保留当前工具草稿** |

2. **`TabKind` 枚举只能尾部追加**（防止已落盘 `.asterlab/workspace.json` 中的整数枚举值错位）：
   ```go
   const (
       TabCalendar  TabKind = iota // 0（保留完整月/周排期视图）
       TabFile                     // 1
       TabPantry                   // 2（与 TabWorkbench 共用统一工作台路由）
       TabHome                     // 3（新增：全局工作入口）
       TabWorkbench                // 4（新增：统一工具工作台）
   )
   ```
3. **旧工作区迁移策略**：
   - **全新 Vault**：默认创建并激活固定的 `TabHome`（`Pinned: true`，位于首个标签位）；
   - **已有 `workspace.json` 的老 Vault**：`RestorePersistState` 完整保留原有分屏树、打开的实验标签及 `ActiveTabID`，仅检查首个叶子 Pane 是否存在 `TabHome`；若缺失则在标签列表头部插入固定的 `TabHome`，**绝不抢走用户原有的活动标签焦点**。

### 3.2 标签栏与快捷键行为契约（P0）

| 用户动作 | 确定行为 |
|---|---|
| 点击标签栏末尾 `+` 按钮 | 打开或聚焦全局唯一的 `TabHome` |
| 双击标签栏尾部空白处 | 同 `+` 按钮，打开或聚焦全局唯一的 `TabHome` |
| `Ctrl+N` 或点击 Home「+ 新建实验」 | 直接新建纯空白 `.asterml`（仅写入 `created_at` 创建时间与可编辑占位标题；**`scheduled_date` 留空**，不把随手笔记自动变成今日待办；**严禁自动填充 Objective、分组或步骤**；仅在从日历指定日期格创建时才写入 `scheduled_date`） |
| 点击 Home「完整日历 ↗」 | 打开或聚焦 `TabCalendar` |
| `Ctrl+O` / `Ctrl+K`(`Ctrl+P`) / `Ctrl+Shift+F` | 严格保持现有语义：快速打开 / 命令面板 / Vault 全库搜索 |

### 3.3 `AgendaForDate` 双维度单源投影契约（P0）

将 `VaultIndex.TodayAgenda(now time.Time)` 重构为双维度投影（仍共用同一份 `ProjectSchedule` / `StepSummaries` 数据源，不建第二套任务系统）：

1. **日期相关（随周日期条选中日期 `targetDate` 变化）**：
   - 当日实验安排、当日计划步骤、**当日已完成记录**（查看过去日期时可见当日已完成实验/步骤，不再被无条件过滤）；
2. **实时状态（始终以真实 `now` 为准，绝不因选中未来日期而误判逾期）**：
   - 当前逾期步骤（`需要处理`）、正在等待（`正在等待`）、待安排实验（`待安排`）；
3. **周日期条与空态要求**：
   - 周日期条必须提供 **`‹ 上一周`、`返回今天`、`下一周`** 三个基本控件；
   - 当选中日期既无排期又无实时待办（`total == 0`）时，Home 必须渲染明确空态（「该日暂无安排的实验」）与引导操作，不再像旧 `renderTodayAgendaStrip` 一样静默消失。

### 3.4 `HomePins` 本机存储、原子读改写与引用一致性（P0）

1. **存储位置与原子读改写收口**：
   - V1.0 将 `HomePins` 存入本机隔离的 `.asterlab/local.json`（`LocalMachineState.HomePins`），**不放入 `config.json`**，避免 `syncengine` 在多设备离线编辑时产生冲突副本；
   - **修复 `SaveConfig()` 覆盖清空风险**（`vault.go:247-254`）：必须将 `local.json` 抽离为统一的 `loadLocalState()` + `updateLocalState(func(*LocalMachineState))` 原子读改写路径，确保修改主题/UI 缩放调用 `SaveConfig()` 时绝不覆盖 `HomePins`，保存 `HomePins` 时也绝不丢失 `VaultPath`/`LastProjectDir`。
2. **数据结构（动态解析显示名）**：
   ```go
   type HomePin struct {
       ID            string `json:"id"`
       Kind          string `json:"kind"` // "file" | "folder" | "box" | "tool"
       Target        string `json:"target"`
       SubTarget     string `json:"subTarget,omitempty"`
       LabelOverride string `json:"labelOverride,omitempty"` // 仅用户主动改名时有值；默认从目标实时解析
   }
   ```
3. **引用一致性与回归测试矩阵**（必须在 `internal/vault` 单测全覆盖）：
   - 文件重命名 / 跨目录移动 → 更新匹配 `Target`；
   - **文件夹移动/重命名 → 按路径前缀批量更新所有后代文件与子文件夹 `HomePin.Target`**；
   - 移入回收站（`.asterlab/trash/`）→ 标记为“已移入回收站（可恢复/移除）”；从回收站恢复 → 自动恢复有效；
   - 冻存盒被删除 / 未知 `SubTarget` → 显示失效态或安全降级到工具根视图并提供一键移除；
   - **持久化回归 5 项必测**：修改主题后书签仍在、修改 UI 缩放后书签仍在、切换 Vault 不串书签、外部同步导致目标文件缺失安全降级、书签写入失败不显示虚假成功提示。

### 3.5 Workbench 统一工具路由与显式回写目标契约（P0/P1）

1. **统一路由**：不为 5 个台面工具拆出 5 种 `TabKind`，统一由全局唯一的 `TabWorkbench`（兼容旧 `TabPantry`）承载同一个 `tools.Workspace`；Shell 提供 `OpenWorkbench(toolID tools.Tool, subTarget string)` 深链直达指定冻存盒（`BoxID`）、孔板速排、配液计算、试剂货架、动物房或参考示例，切换工具/标签/分屏时保留草稿。
2. **工具结果回写实验文档的显式目标上下文（P0）**：
   - 工具内点击「插入实验」/「更新实验模块」**严禁依赖当前激活 Tab**（因为当前激活的正是 Workbench 本身），必须绑定显式目标上下文：
   ```go
   type ToolWritebackTarget struct {
       DocumentPath string // 目标 .asterml 相对路径
       StepID       string // 可选目标步骤 ID
       AnchorID     string // 可选插入或更新的锚点块 ID
       Mode         string // "insert" | "update"
   }
   ```
   - 从某篇实验打开工具时自动携带 `ToolWritebackTarget`；独立打开或原文档已关闭时要求用户显式选择目标实验与步骤位置；写入前展示目标摘要确认，经 `astercmd` 原子提交并支持 Undo。

### 3.6 科研数据导入 / 导出完整保真契约（P0，优先级高于文本转换）

针对 `experiment_page.go:1987-2135,2221` 审计出的数据可靠性缺口，M2 必须完整实现以下 7 步导入生命周期与多指标长表导出：

1. **7 步导入生命周期（区分计划与实测，优先填充已有计划表）**：
   - ① 选择或拖入仪器文件（CSV / TSV / XLSX）；
   - ② 解析并预览原始数据（行数、孔位、识别列与缺失/超量程值）；
   - ③ 显式确认目标孔板（0 板独立、1 板自动、**`>= 2` 块板必选**，严禁静默绑定第一块）、指标名、单位与时间点；
   - ④ 选择**「写入已有计划 `data_table`」**或**「创建新 `data_table`」**（优先填充已有计划表，避免计划与实测分裂成两张表）；
   - ⑤ 通过 `vault.ImportAssetBytes` 将原始文件归档至 `./assets/` 并写入 `source_asset`、`source_name`、`source_sha256`、`imported_at`（及可用的仪器标识）；
   - ⑥ 通过统一提交接口写入实验记录（遵守 ADR-0003 `plan_snapshot` 冻结与执行态边界，不以裸编辑覆盖计划快照）；
   - ⑦ 刷新 `SciGraph`、`VaultIndex` 与视图；**保存失败时保留待确认草稿、绝不显示导入成功、支持安全重试**。
2. **多数值列完整长表导出 & 清除静默主孔板回退（P0）**：
   - 重写 `buildTidyObservationsFromDoc(doc, title, onlyTableID)`：
     - 遍历每张表**全部数值指标列**（彻底修复目前在 `valueKey == ""` 处仅取第一列的问题）；
     - 完整输出并保留：实验名、表 ID、孔板 ID、样本 ID、孔位、分组、对照角色、**生物学重复与技术重复**、时间点、指标名、数值、**值状态（区分正常 / 缺失 / 零值 / 超量程）**、单位、**数据性质（原始读数 `raw` vs 计算衍生 `derived`）**、**异常值排除标识及排除原因**（严禁删除原始读数）；
     - **彻底删除** `experiment_page.go:2279` 在无 `container_ref` 时静默回退到 `defaultPlateID`（`graph.PrimaryPlate()`）的逻辑；
   - **导出范围分离**：`data_table` 表头 / 右键「导出 Tidy CSV」→ **仅导出当前表**；文档 `…` 菜单 / 回顾态「导出报告 ▾」→ **导出整篇实验的所有表汇总**、Word `.docx` 或 PDF。

### 3.7 选中文本确定性转步骤契约（P1）

- **严格限定为选中文本触发**：用户在编辑态选中文本 → 右键「转换为实验步骤」→ 弹出确定性转换预览 → 用户确认后原子写入 `.asterml`，支持完整 100 步 Undo/Redo，**100% 保留原文，不自动重写整篇文档**；
- **防误伤负例规则**：必须单测覆盖 `1.5 mL PBS`（小数点不误判为 `1.` 步骤）、代码块、Markdown 表格、LaTeX 公式、文献引用与嵌套列表；
- `- [ ]` 勾选清单转换直接复用现有 `format_checklist`（`internal/asterdoc/view.go:4051`）。

---

## 4. 源码落点与影响范围

| 文件 / 包 | 职责与改动边界 |
|---|---|
| `prototypes/mygo-run/internal/shell/tabs.go` | 尾部追加 `TabHome` / `TabWorkbench`、`OpenHomeTab()`、`OpenWorkbench()` 及 `RestorePersistState` 无损迁移。 |
| `prototypes/mygo-run/internal/shell/home.go`（新） | 实现 Agenda-first 三档自适应 Home 页面、周日期条、动态 CTA、轻量工具条、单行 `HomePins` 与最近实验列表。 |
| `prototypes/mygo-run/internal/shell/shell.go` | `+` 与标签栏空白双击统一调用 `OpenHomeTab()`；保留 `Ctrl+O`/`Ctrl+K`/`Ctrl+Shift+F`/`Ctrl+N`。 |
| `prototypes/mygo-run/internal/shell/calendar.go` | 抽离共享四分区议程渲染器，接收 `AgendaForDate` 输出并支持空态展示。 |
| `prototypes/mygo-run/internal/vault/vault.go` & `index.go` | `LocalMachineState.HomePins` 读写、前缀级重命名/移动/回收站联动、`AgendaForDate` 投影。 |
| `prototypes/mygo-run/internal/tools/tools.go` | 增加按 `(Tool, subTarget)` 直达具体冻存盒/子视图的入口方法。 |
| `prototypes/mygo-run/experiment_page.go` & `internal/asterdoc/widget_tables.go` | 补齐多孔板选择、原文件 `assets/` SHA256 留证、附加列声明、单表/整篇 Tidy CSV 分离与就近导出入口。 |
| `prototypes/mygo-run/internal/asterdoc/text_convert.go`（新） | 选中文本确定性转 `#@` 步骤预览解析器与负例单测。 |

---

## 5. 分阶段施工计划与验收标准（M1-A → M5）

| 阶段 | 独立交付内容 | 核心验收标准 |
|---|---|---|
| **M1-A** | `TabHome`、标签栏 `+`/双击统一、`workspace.json` 无损迁移 | 独立 PR；老 Vault 恢复原标签与分屏零丢失、新 Vault 进 Home；重排/关闭/重启单测全绿 |
| **M1-B** | Agenda-first Home、周日期条、`AgendaForDate` 双维度投影、固定 `+ 新建实验` + 具名继续、三档自适应 | 独立 PR；`check_ui_hygiene.py` 0 违规；附 `1360×880`、`900×600`、`402×874` 实拍截图 |
| **M1-C** | `HomePins`（`local.json` 原子读改写）7 场景生命周期、从历史实验再次执行/个人模板复用、`TabWorkbench` 深链与 `ToolWritebackTarget` 回写 | 独立 PR；文件/文件夹移动重命名与回收站 7 场景 + 配置改写不丢书签 5 项测试全绿；工具直达与回写功能测试通过 |
| **M2** | **科研数据输入输出保真闭环**（可与 M1 并行，先于 M3） | 7 步导入生命周期（写入已有表/新建表 + 多孔板必选 + 原文件 `assets/` SHA256 + 失败留草稿）；多数值列完整 Tidy CSV（含单位/重复类型/缺失零值超量程/异常孔排除原因）+ 去除静默主孔板回退 + Word/PDF 校验 |
| **M3** | 文档编辑效率（选中文本确定性转步骤 + **个人组件级复用**；不阻断 V1.0 发布） | 含 `1.5 mL PBS`/代码块/表格/公式负例单测；从历史实验复制孔板/分组/配液/数据表模块并自动重建 ID 与引用；Undo/Redo 一致 |
| **M4** | **真实科研场景闭环验收** + 清理 `docs/release/beta-scope.md` | 使用真实实验文档、真实仪器数据与跨天操作验证；覆盖实验进行中快速拍照记录与步骤附件关联；冻存盒/试剂/动物房直达独立功能测试 |
| **M5** | Windows x64 V1.0.0 RC 正式封版 | 全新安装、Beta 覆盖升级、R2 更新与失败回滚、卸载保留 Vault、100%/150%/200% DPI、深浅主题、长文档与复杂孔板、两周真实试用；**必跑全量 `go test ./...` + CLI / sync / updater / installer 门禁** |

> **并行施工约定**：M1（`internal/shell/`、`internal/vault/` 本地状态、`internal/tools/`）与 M2（`experiment_page.go` 导入导出、`internal/labio/`、`internal/asterdoc/widget_tables.go`）改动文件边界正交，可由两个 Agent 并行开展。

**标准校验命令**：
- Go 分包测试（在 `prototypes/mygo-run` 目录执行）：
  `go test ./internal/shell/... ./internal/vault/... ./internal/tools/... ./internal/labio/... ./internal/asterdoc/...`
- Go 全量测试（M5 RC 必跑，在 `prototypes/mygo-run` 目录执行）：
  `go test ./...`
- SDK 与 UI 门禁（在仓库根目录执行）：
  `python scripts/sdk/check.py` 与 `python scripts/ci/check_ui_hygiene.py`

---

## 6. 已定稿的 4 项交互决策

| 决策项 | 定稿结论 |
|---|---|
| 标签栏空白处双击行为 | 与点击 `+` 一致，打开或聚焦全局唯一的 `TabHome` |
| Home 日历形态 | 采用**单周日期条**（含 `‹ 上一周`、`返回今天`、`下一周`，整月点「完整日历 ↗」进 `TabCalendar`） |
| `HomePins` 展示形态 | **紧凑单行列表**（与文件树视觉统一，长文件名单行省略加 Tooltip） |
| 新建实验默认状态 | 纯空白文档（仅含 `created_at` 与可编辑占位标题，不自动写入 `scheduled_date`，零预填内容） |

---

## 7. 发布前清账清单（Pre-Release Hygiene Checklist）

1. **内置模板自动播种收口**：检查并调整 `vault_host.go:217` 的 `SeedTemplates(defaultTemplateSeeds())`，空 Vault 首次启动不自动灌入预置 SOP 到个人模板区，统一归入 Workbench「参考示例」。
2. **计划快照可迁移性核查**：验证跨设备同步与备份恢复后，`plan_snapshot` 哈希引用是否仍然有效，若缺失快照须清晰提示而非静默报错。
3. **文档权威冲突对齐**：同步修订 `docs/product/ux-contract.md` 遗留的旧 `Design / Run / Notebook` 写入边界段落，使其与 ADR-0002 / ADR-0003 单真源规范一致。
4. **过时交付范围更新**：清理 `docs/release/beta-scope.md` 中的旧 `Runs.dll` / SQLite 表述。
