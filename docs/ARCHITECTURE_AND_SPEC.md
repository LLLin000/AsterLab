# AsterLab 架构、纯 `.md` 科学笔记契约与科学语义规范（权威文档）

本文件合并并取代原 `CONTEXT.md`、`AGENT_API.md`、`docs/architecture.md`、`docs/asterdoc-contract.md`、`docs/adr/*`、`docs/contracts/*` 与 `docs/handbook/*`，是四仓架构、数据模型与科学计算规则的**唯一权威来源**。

---

## 1. 四仓分层与职责边界

所有研发在统一工作区四仓协同（禁止在 `AsterLab` / `AsterNous` 中复制或分叉 `AsterCore` 科学代码）：

| 仓库 | 唯一职责 | 依赖方向 |
|---|---|---|
| **`AsterCore`** | **唯一科学权威内核**：`asterdoc`（纯 `.md` 科学笔记解析/写回/SciGraph/ProjectSchedule/Timeline）、`docengine`（增量 Kahn DAG、`ApplyTx`、非对称锁孔 `PinPolicy`、`DragSession`）、`scimath`（确定性配液/稀释/接种/溶剂纯度计算）、`analysis`（真 4PL/IC50/标曲/Assay QC）、`astercmd`（人机同源语义命令总线）、`vizui`（专业科学组件与 `asterviz_atoms` 动态原语）、`schedule` / `vault` | 无 GUI 壳依赖（`vizui` 仅依赖 `AsterUI` + MyGo） |
| **`AsterUI`** | 纯 UI 基础层：`tokens`、`components`、`craft`、`motion`、`geo`（几何指示器）与 `geo/interact`（8 种 Layer-2 几何直接操控原语） | 零业务逻辑 |
| **`AsterNous`** | 离线/在线 AI Harness 与 Scientific ACI：高层科学操作均通过 `AsterCore/astercmd` & `docengine` 执行（严格受 `PolicyAbortOnPinned` 保护），Chat 内直接复用 `AsterCore/vizui` 同源渲染 | 消费 `AsterCore` + `AsterUI` |
| **`AsterLab`** | Pure-Go 单库（Vault）跨平台应用壳（`prototypes/mygo-run`）：Obsidian 风格分屏 Shell、文件树、主页、月/周/日多天日历、储藏室/工作台、活文档编辑与台面执行（Run）、PDF/Word/Excel/Prism/Tidy CSV 导出、`cmd/asterlab` CLI | 薄适配层消费 `AsterCore` + `AsterUI` + `AsterNous` |

---

## 2. 单一事实源：纯 `.md` 本地 Vault（ADR-0002 / ADR-0003）

- **`.asterml` 已正式淘汰退场，全库与全链路统一纯 `.md` 单一事实源**：**一份 `.md` 文件 = 一份完整科学笔记 / 实验档案**（YAML frontmatter + 自由 Markdown 正文 + 成对 `<step>` 步骤块 + 通用 ` ```asterlab ` 结构化科学模块 + 行内现场观察 `> [!obs]` / 偏离 `> [!dev]`）；不再使用 `.asterml` 后缀、分离的 SQLite `records` 库或 `runs.dll`。
- 项目归属由文件夹路径表达；日程归属由 frontmatter `date`（兼容旧键 `scheduled_date`）/ `start_time` / `duration` 与正文成对 `<step day/date/at/duration/mode>` 共同决定。
- `.asterlab/cache/index.json` 为可随时重建的加速缓存；`.asterlab/plan-snapshots/<sha256>.md` 保存首次执行锁定的不可变原计划快照；`./assets/` 与各项目 `data/` 归档图片与原始仪器文件并保留 SHA-256 溯源。

---

## 3. 科学笔记通用模块体系与组合铁律

- **严禁新增实验专用模块或实验专用字段**：凡能通过现有通用模块（`experiment`、`material`、`assay`、`step`、`prose`、`group_table`、`param_table`、`plate`、`calculator`、`timer`、`checklist`、`data_table`、`figure`、`attachment`、`subflow`）与第二层科学原语组合表达的需求，一律复用通用模块。
- **`figure@1` 仅作表达补充**：严禁把分组、浓度、参数或读数藏在图片/SVG 中解析。
- **步骤嵌套与全树扁平化**：`step@1.blocks[]` 内可自由嵌套任意通用模块；`compileSciGraph`、`ComputeBudgetSummary`、`populateCalcOutputsDAG` 与 `ParseStepTree` 一律基于完整展开的子块树计算，严禁只扫顶层模块。

### 3.1 内核封顶与反膨胀铁律（Core Cap Rule）

1. **通用模块集合封顶**：Go 内核模块类型封顶于既有通用集合，严禁新增学科专用模块或学科专用 UI 面板；连续曲线（电化学 CV/LSV/EIS、酶动力学、FPLC 色谱、标曲、剂量-效应、肿瘤生长等）统一复用 `data_table@1` 的 `layout: "xy_curve"` 通用视图渲染。
2. **可组合单位语法**：物理单位采用可组合的 UCUM 语法解析与显示，不再无止境地手工枚举学科单位字典。
3. **领域显示标签文档自描述**：`endpoint_label`、`role_label`、`class_label` 等人类可读标签直接写入 `.md` 文档本身；Go 内置翻译字典（`materialRoleLabel` / `assayEndpointLabel` / `instrumentClassLabel`）已冻结为遗留兜底，禁止继续追加新学科词条。
4. **学科规则内核外置**：跨学科专用质控与分析规则（如 ICH M10、化学计量学配平、Mouse-on-Mouse 等）一律通过 Custom Components 与 Domain Skills 在 Go 内核之外扩展。

### 3.2 原生 Markdown + 成对 `<step>` 步骤块（正式退场 `.asterml`、`#@` 与 `heading-kb`）

- **全库与全链路统一纯 `.md` 单一事实源（`.asterml` 已正式淘汰退场）**：日常科研笔记、文献调研、论文草稿与实验方案统一以标准 `.md` 存储，`vault.IsNoteFileName` / `ClassifyFileKind`、快照、导入导出与文件关联均仅认 `.md`。普通 `# / ## / ### / ####` 标题**永远只作纯文档大纲**，彻底删除 `heading-kb` 启发式猜步骤模型，0% 误判。
- **成对 `<step>` 块语法**（向后兼容旧版显式 `<!-- aster:step -->` 与 `kind: step` 模块）：
  - 语法：`<step [id="s1"] [day="0"] [date="2026-08-05"] [at="09:00"] [duration="30m"] [mode="hands_on|wait"]> ... </step>`（所有属性均可选；在外部 Obsidian/GitHub 中优雅降级为纯净 Markdown）。
  - **同天自然沿用**：单层 `<step>` 块内可自由空行、插 GFM 表格、孔板/配液块与复选框；连续步骤未写 `day` 时默认沿用前一步 `day`（首步默认为 `0`）。
  - **Frontmatter 时间原语统一**：文档级仅用 3 个可选字段 `date`（基准日）、`start_time`（如 `"09:00"`，未写则在周视图顶部半透明白底待定时区展示）、`duration`（如 `"14d"` / `"4h"`，整体改期只改 `date` 一个字段即可整链平移）。多天跨度终点取 `max(date + duration, 最大步骤投影日)`。
  - **日视图直接写回**：日视图中拖拽调节步骤底边 `duration`、拖动改 `at`/`start_time` 或切换 `hands_on`/`wait`，均经 `AsterCore/asterdoc` 原子写回 `<step>` 属性（保留原文其余字节无损）。
- **科研原位混合数据目录（自定义 `data/`）**：每个课题目录允许用户自定义数据目录名（全局默认 `data/`，可按目录覆写）及任意内部嵌套子目录（如 `Fig1/`、`Fig2/`），递归归属该项目并自动汇聚进全局「科研图库」（元数据统一收归 `.asterlab/gallery_meta.json`，不再产生 `.asterphoto.json` sidecar）。

### 3.3 离线轻量模型家族与统一文件接入

所有本地轻量模型仅服务高确定性提取/分类任务，不干预正文大纲写作：

| 层级 | 模型 / 引擎 | 体积与位置 | 职责与性能基线 |
|---|---|---|---|
| **Tier-1 (KB)** | `reagent-kb-v1.0.0` | `19.12 KB` INT8 内嵌 · `AsterNous/pkg/source/reagent_model_weights.go`（训练脚本与数据在 `pkg/source/reagent_model_train/`） | 跨 24 家试剂厂商 HTML/PDF COA 字段抽取（600 样本分组零泄漏，held-out Macro-F1 `0.9979`）；配 5 直连 + 9 粘贴厂商适配器，与 AsterNous `read("reagent://...")` 同源 |
| **Tier-1 (KB)** | `ingest-classifier` | 纯 Go 内嵌 · `AsterLab/prototypes/mygo-run/internal/labio/ingest_classifier.go` | 拖拽与打开文件**单一路径**分类（SpectraMax / BioTek / Tecan 酶标仪、QuantStudio / Bio-Rad qPCR、通用表、图片、PDF COA、SOP、安全附件）+ 试剂容器贴纸推断（绝不覆盖人工已选贴纸） |
| **Tier-1 (KB)** | `sop-kb` & **路线 2 原生 OCR** | 纯 Go 内嵌 · `AsterLab/prototypes/mygo-run/internal/labio/{sop_import.go, native_ocr*.go, instrument_ocr_parser.go}` | 零体积增量调用 OS 原生 OCR（Windows WinRT OCR）+ KB 级科学字段整理；SOP 乱序文本解析首层拦截 |
| **Tier-1 (KB)** | `labguide` 化学与备料引擎 | 纯 Go 内嵌 · `AsterLab/prototypes/mygo-run/internal/labguide/{chem_properties.go, inline_dilution.go, hazards.go, materials.go}` | 205 种常见化学试剂理化性质库、行内溶液稀释速算（兼容 `1:N` 实耗母液核算）、防误报安全提示（如 `Tris-HCl` 零误报浓盐酸）与备料速记本数据源 |
| **Tier-2 (MB, 评估留存)** | `nl-router v2.0.0` | `22.84 MB` INT8 ONNX（发布包分发，不入 Git；训练脚本在 `AsterLab/scripts/nl-router/`） | 暂按兵不动，待科学笔记 + `<step>` + 三级日历实测后评估去留 |

### 3.4 高性能索引、缓存与局域网同步基线（Wave P1–P3）

- **全库检索与扫描**：`Vault.ScanTree`（1,000 份实验 `5.54 ms`）+ RCU 折叠中英文 N-gram 索引（`0.025–0.036 ms` 微秒级检索，`Ctrl+O` 与全局搜索同源）。
- **渲染与媒体缓存**：显微/电泳图 512px 磁盘缩略图 + 全局 Texture LRU 金字塔（热命中 `41.5 ns`），仅灯箱按需解原图；400 行重文档 256-LRU 分段缓存（`0.38 µs`）；Pantry `O(1)` 增量 `O_APPEND` JSONL（2,000 试剂写入 `0.275 ms`）。
- **局域网直连同步与防篡改**：`DigestCache` + `304 Not Modified` 零磁盘读取轮询；TLS + 6 位配对码 / QR 扫码配对；私钥（`.key.json` / `lan_tls.key.pem` / `sync_config.json` / `lan_peers.json`）严格隔离不出本机，仅交换公钥；已封存实验（21 CFR Part 11 Seal）、`plan-snapshots`、WORM 审计链与 `VaultRevision` 受防篡改/防回滚硬拦截。

---

## 4. 不可违背的科学语义与计算红线

1. **独立生物重复 (`independent_n`) vs 技术重复 (`technical_repeats`)**：
   - 严禁把孔位数或 `Repeats`（如 36 个 PBS 护城河孔）当作独立生物重复 `n`；未显式声明样本映射时严禁自动切分伪造 `BiologicalUnit`。
   - `edge_pbs`（防蒸发水封孔）与 `blank`（吸光度背景扣除孔）严格区分角色：`edge_pbs` 不参与背景扣除，也不触发 `ARRIVE_MISSING_N` / `SCI-01`。
2. **多容器与多表零歧义**：
   - 文档内存在 `>= 2` 块孔板/胶图或数据表时，所有引用与导入必须显式指定 ID（如 `@plate.<id>.group_wells(...)`），严禁静默回退第 0 块板或第 0 列；跨容器 `SCI-01` 必须按单容器独立核查，绝不把多张板的孔数相加比对。
3. **时间计算与多天投影真实性**：
   - `timer@1` 必须通过显式 `action: "wait"` 或 `mode: "window"` 区分**等待/孵育**与**人工操作（`HandsOn`）**，严禁靠时长阈值猜测，也绝不把 16h 过夜或 14 天给药周期计入 `HandsOn`。
   - 单步骤内多个顺序计时器时长累加（确保 `DurationSec >= HandsOnSec`）。
   - 多天步骤须显式声明 `day_offset` / `relative_after` 或使用 `timer@1`（`schedule_window: schedule_calendar`）；严禁把跨了多天的两个计时器首尾拼接成连续时钟。
   - 全部本地日期解析统一使用 `time.ParseInLocation("2006-01-02", ..., time.Local)`，杜绝 UTC 8 小时偏移。
4. **统计与拟合诚实性**：
   - 4PL 标准曲线与剂量-效应 IC50 曲线必须输出真实非线性拟合采样点、残差、复孔 CV、明确 `IC50Type = "relative"` 以及 `>ULOQ` / `ExtrapolatedIC50` / `IncompletePlateau` / `AmbiguousFit` 警告；超量程外推值绝不钳制也不混入有效定量汇总。
   - `ComputeAssayQC`（`Z'` / `S/B` / `S/N` / `SSMD`）只接受显式指定的阳性/阴性对照值。
5. **非对称锁孔保护与事务一致性**：
   - `docengine` 对人工编辑采用 `PolicySkipPinned`（跳过锁孔），对 Agent 写入采用 `PolicyAbortOnPinned`（触及锁孔即拒绝事务）。

---

## 5. Pure-Go Vault CLI（`cmd/asterlab`）

- 统一提供机器可读 JSON 输出（供自动化脚本与 Agent 调用）：支持 Vault 列表、文档校验（`validate`/`assess`）、`SciGraph` 查询、日程投影与 `asterlab://` 深度链接定位。
- 全部状态变更走 `AsterCore/astercmd` / `docengine` 原子事务接口，保证与 GUI 行为 100% 等价。

---

## 6. AsterNous v3 统一控制面（Read / Edit / Act 三分与统一 `WorkspaceBus`）

Agent 对 AsterLab 的读写与操控严格收敛为**正交三分协议**，与 GUI 共享同一套真实持久化存储：

1. **`read(uri)`（纯 URL 只读查询与渐进式发现）**：
   - 统一语法 `<scheme>://<selector>[?<filter_and_sort>][#<anchor>]`（由 `AsterNous/pkg/host/uri.go` 的 `ParseWorkspaceURI` 权威解析），支持 **5 种选择器**：
     - 集合（`collection`）：`vivarium://cages`、`pantry://items`、`pantry://boxes`、`calendar://events`、`gallery://photos`、`krt://rows`
     - 单项（`single`）：`vivarium://cage/C-104`、`pantry://item/PN-012`、`pantry://box/B-01`、`gallery://photo/IMG_001`
     - 子资源与切片（`subresource`）：`vivarium://cage/C-104/animals/1,2,4`、`vivarium://cage/C-104/milestones`、`pantry://item/PN-012/ledger`、`pantry://item/PN-012/trace_animal`、`pantry://box/B-01/slots/A1..A6`
     - 多 ID 批量（`multi_id`）：`vivarium://cages/C-101,C-104,C-105`、`pantry://items/PN-001,PN-005`
     - 实时 GUI 选中态（`selection`）：`vivarium://selection`、`pantry://selection`、`gallery://selection`
   - 过滤微语法：`q`、`sort=field:asc|desc`、`limit`（默认 `30`）、`offset`、`view=compact|full`、`group_by`、`count_only`，以及任意字段上的 OR（`a,b`）、NOT（`!x`）、数值/日期区间（`8-10`、`2026-12-25..2027-01-03`）、比较符（`>=`、`<=`、`>`、`<`、`!=`）与 `min_*`/`max_*`；所有域适配器复用同一套 `host.MatchFilter` / `MatchStringFilter` / `MatchFloatFilter`。
   - 100% 兼容历史别名（`pantry://{all,low,expired,expiring,matched,search}`、`vivarium://{all,alerts}`、`calendar://{today,week,upcoming,date/YYYY-MM-DD,range,all}`、`krt://all`、`gallery://all`、`timer://{active,bench,all}`、`cfg://all`、`run://current`、`vault://index`），并提供 `read("help://actions")` / `read("help://actions/<domain>")` 渐进式披露动作参数提示。
2. **`edit(uri, ...)`（纯 `.md` 文档与会话账本原子编辑）**：
   - 负责纯 `.md` / `vault://` 科学文档结构化变更与 `ledger://` 状态更新（统一经 `HarnessGate` + `ExpectedHash` + `PolicyAbortOnPinned` + Intent WAL，写后自动回传 `SciGraph` 诊断）；对历史非文档 `WorkspaceMutateHost` URI 保留向后兼容转发垫片。
3. **`act(action, target, params)`（领域级全软件操控与强审批门禁）**：
   - 经 `host.WorkspaceActionHost` 两阶段 `PrepareWorkspaceAction` / `CommitWorkspaceAction` 执行；`runtime.DefaultActionRegistry()` 注册 **10 域共 67 个标准动作**：`vivarium`（12）、`pantry`（14）、`calendar`（4）、`gallery`（4）、`krt`（4）、`timer`（5）、`run`（4）、`vault`（10）、`ui`（9）、`cfg`（1）。
   - 严格区分 `WriteTierAuto`（计时器、勾选、UI 导航/选中、导出等零摩擦执行）与 `WriteTierApproval`（持久化变更走预览与审批断点）；高风险不可逆动作 **`run.unblind` 与 `vault.seal` 强制 `ForceApproval`**，在任何 `ApprovalMode`（含 `ApprovalAutoEdit` / `ApprovalSessionSmart`）下均不可跳过人工确认；`cfg.set` 仅允许白名单非密钥配置，硬拦截所有 API Key / Token。
4. **1 条统一 `WorkspaceBus` + N 个可插拔 `DomainAdapter` 与零影子文件铁律**：
   - `AsterLab/prototypes/mygo-run/internal/nousadapter` 通过统一 `WorkspaceBus` 调度各域 `DomainAdapter`，并以契约测试强校验与 `DefaultActionRegistry()` 67/67 动作对齐。
   - 所有读写与变更直连 AsterLab 唯一真实存储：camelCase `.asterlab/pantry.jsonl`（含嵌套 `meta`、`box`、`vivarium`）、`bench_timer.json`、`.asterlab/gallery_meta.json`、`.asterlab/config.json` 与纯 `.md` 文档；**严禁另建任何影子存储文件**（禁止 `calendar-notes.jsonl`、`krt.jsonl`、`vault-prefs.json`、`bench-timer.json`）。

---

## 7. 原生插件协议与扩展槽（`AsterPlugin v1`）

为支撑官方可选工作台与未来第三方科研插件市场，AsterLab 将插件宿主契约收口为独立公开 Go 子模块 **`github.com/LLLin000/AsterLab/pluginsdk`**（`ProtocolVersion = "1.0"`，零 `internal/` 依赖），并与 JSON-RPC 2.0 / `AsterLink` v1 进程协议对齐：

1. **清单、最小权限与碰撞保护**：
   - 每个插件通过声明式 `Manifest`（进程外插件为 `~/.asterlab/plugins/<id>/plugin.json`）声明反域名 `ID`、SemVer、运行时类型（`native_go` / `stdio_rpc` / `asterlink`）、13 项最小权限枚举（`Permission`）与贡献点（侧栏、设置页、`Ctrl+O` 检索分区、命令面板、自定义 URI 协议）。
   - `ValidateManifest` 硬拦截保留内置协议（`http`/`https`/`file`/`asterlab`/`vault`/`pantry`/`vivarium`/`calendar`/`gallery`/`krt`/`run`/`timer`/`ui`/`cfg`/`doi`/`pmid`/`pmc`/`rrid`/`source`）与保留 `Ctrl+O` 标签键（`all`/`files`/`pantry`/`vivarium`/`commands`）。
   - `NewScopedHost` 对未声明权限或越权打开其他插件侧栏返回 `ErrPermissionDenied`；`Registry` 所有 UI 渲染、检索、URI 路由与健康检查均带 `Safe*` Panic 隔离，单个插件故障绝不拖垮主工作区。
2. **默认休眠零开销铁律（`DormantByDefault`）**：
   - 未启用插件严格做到**零子进程、零后台 goroutine、零右侧轨多余图标、零 `Ctrl+O` 多余分区标签**；点击未启用插件所属 URI（如 `paper://`）仅弹出克制轻提示引导前往「设置 → 插件」，绝不静默拉起子进程。
3. **5 大宿主扩展槽与数据隔离**：
   - **右侧轨与右侧抽屉（`RightTabPlugin`）**：启用后动态出现图标，360px 有界容器内渲染插件侧栏，同步继承主窗口亮/暗/暖纸/暗房主题。
   - **设置 → 扩展 / 插件（`plugins`）**：统一展示插件元信息、`AsterPlugin v1.0` 协议徽章、诚实健康灯（零假绿）、可展开中文权限清单、启停开关与有界滚动插件设置区。
   - **零语法 `Ctrl+O` 分区检索与 `Ctrl+P` 命令**：`全部` 模式下严格按 `文件 → 附件 → 动物房 → 试剂库 → 插件分区（默认限 3 条 + 溢出跳转行防淹没） → 正文与批注片段 → 在线检索` 隔断；切换到插件专属标签（如 `文献`）可全量检索并触发 DOI 等高优动作卡片。
   - **外部纯 Markdown 标签页（`TabExternalFile`）**：供插件打开宿主 Vault 之外的独立 `.md` 笔记（如 `~/.paperforge/notes/<citekey>.md`），支持活文档编辑与原子写回原路径，**绝不污染 AsterLab Vault 文件树与索引**；仅在用户主动触发“复制到工作区”时将 `.md` 写入当前课题目录、图表写入 `<课题>/data/`。
   - **自定义 URI 路由、AI 只读数据面与模型角色复用**：活文档编辑器（非活动行点击胶囊 + `Ctrl+Hover/Click` 轻提示）、操作系统 Deep Link（`openRunWellLink`）与 AsterNous `handleWorkspaceURI` 统一分发自定义协议（如 `paper://doc/<citekey>/page/<n>` 与 `paper://<citekey>?p=<n>&annot=<id>`）；启用插件可通过可选 `ResourceReader` 向 AsterNous `read("<scheme>://...")` 暴露结构化只读数据（休眠时返回 `ErrPluginDisabled` 零启动），通过 `ReferenceProvider` 接入 `@` 引用面板（如 `@paper:` / `@文献:`），并通过 `ThemeObserver` / `WorkspaceObserver` 实时响应主题与实验库切换；宿主通过 `ResolveModelRole("ocr"|"translate"|"fast")` 与 `TranslateText` 诚实复用 AsterNous 已配置模型（纯文本模型对 `ocr` 绝不假绿）。
4. **首个一等官方插件**：`com.asterlab.paperforge`（`internal/plugins/paperforge_adapter.go`）直接嵌入公开子模块 `github.com/LLLin000/PaperForge-Desktop/plugin`，对接 Rust `paperforge-core 0.1.0`（数据独立存于 `~/.paperforge`），并在保存配置时自动同步 `refs.bib` 导出注册与运行时环境变量变更。


