# [FS-2026-018] 全局零语法检索（`Ctrl+O`）与命令面板（`Ctrl+P`）

- **状态**：`Audited · Ready for Review`（前端交互与大库异步检索变更前须交付 Prototype）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：
  - 检索与打分内核：`AsterLab/prototypes/mygo-run/internal/search/{fuzzy_search.go, pinyin_table.go}` + `internal/vault/index.go`（RCU N-gram 快照与科学折叠 `FoldSearchText`）
  - 壳层交互表面：`AsterLab/prototypes/mygo-run/internal/shell/{command_palette.go, search_modal.go, commands_registry.go, fuzzy_search.go, plugins.go}`
- **对标标杆**：Obsidian **Quick Switcher (`Ctrl+O`) + Command Palette (`Ctrl+P`)** × Raycast / Spotlight 分区防淹没与毫秒级拼音模糊检索
- **关联与横切互链**：
  - 横切协议：[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（`Esc` 退栈仲裁、子视图回退、快捷键绑定与弹窗关闭焦点归位）
  - 上游/下游消费：[`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md)（`#tag` 结构化标签筛选）、[`FS-2026-020`](FS-2026-020-plugin-host-protocol.md)（插件 `SearchProvider` 与 `AllModeLimit` 槽位）、[`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md)（`Ctrl+Enter` 分屏打开）、[`FS-2026-015`](FS-2026-015-pantry-reagents.md) / [`FS-2026-017`](FS-2026-017-vivarium-animals.md)（试剂与动物房定位跳转）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成零语法检索与异步化源码深审（7 处缺口）；待拍板分区配额后进入实现与 L1 测试。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: na
open_gaps: 7
ceo_decisions:
  - id: "D-018-1"
    question: "Ctrl+O 全部模式各分区防淹没默认配额？"
    options:
      - "推荐：文件≤6、附件≤4、试剂≤4、动物≤3、插件≤3、片段≤3"
      - "按相关性混排不设分区配额"
  - id: "D-018-2"
    question: "Ctrl+O 与 Ctrl+Shift+F 合并还是拆分？"
    options:
      - "推荐：维持双入口（Ctrl+O 瞬时跳转，Ctrl+Shift+F 多行全文）"
      - "合并为单一检索浮窗"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与零语法检索闭环** | `[~]` 已深审待批 | `Ctrl+O` / `Ctrl+P` / `Ctrl+Shift+F` 三分心智 + 分区顺序与防淹没配额 + `>` 快捷切换 | 2026-12-29 |
| **中环 · 内核与前端八维契约** | `8/8` 已深审 | 消除 UI 线程 1000 文件同步读盘与 1500ms 插件阻塞；补齐 `#tag` 精确过滤、`Ctrl+Shift+F` IME 守卫与防淹没配额 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 1000+ 笔记/2000+ 试剂 Benchmark（`< 2ms`）、IME 组合键单测、分区配额与插件溢出跳转测试 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 4 视口 × 4 主题磨砂玻璃透底零重影、单行命令极简度、插件分区隔断 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-018-1** | **P0 性能卡顿** | `internal/shell/command_palette.go:2599-2605`, `2290-2413` | `buildPaletteEntriesAndRows()` 运行在 UI 渲染 `shownRowsMemo` 同步路径上，缓存未命中时逐一调用 `cachedPaletteDocChunks(absPath)` 同步 `os.Open` + `io.ReadAll(16KB)` 扫描全库笔记；且 `paletteExcerptMap` 达 256 条即全表清空（`:2402`），导致 1,000 篇大库每次打开 `Ctrl+O` 产生 1,000 次同步磁盘读取并 4 次清空缓存，直接阻塞主线程数百毫秒。 |
| **G-018-2** | **P0 性能卡顿** | `internal/shell/plugins.go:1018-1028` | `buildPluginPaletteEntries` 在 `Ctrl+O` 每次按键的 `shownRowsMemo` 同步求值中以 `1500ms` 超时直接调用 `PluginRegistry.SafeSearch(...)`；若外部 `stdio_rpc`/`asterlink` 插件响应耗时 500ms，整个输入框打字掉帧卡死。 |
| **G-018-3** | **P1 分区顺序与防淹没失守** | `internal/shell/command_palette.go:2824-2841` | `Ctrl+O`「全部」模式：① 核心 4 区（`exps` / `assets` / `cages` / `pantry`）**零数量配额**，搜 `"a"` 或 `"p"` 时数百篇实验笔记彻底淹没动物房、试剂库与插件分区；② `ext-lookup`（在线检索）被错排在 `plugHits` 之前，违背 `ARCHITECTURE_AND_SPEC.md` §7 规定的 `文件 → 附件 → 动物房 → 试剂库 → 插件分区 → 正文与批注片段 → 在线检索`；③ `Ctrl+O` 内无独立的「正文与批注片段」分区，正文命中仅混入 `exps` 且被 `-2000` 扣分掩埋。 |
| **G-018-4** | **P1 `#tag` 过滤退化** | `internal/shell/command_palette.go:1973-1979` | `ParseSearchQuery` 已解析 `SearchTermTag`（`#tag`），但 `paletteMatchTermOnEntry` 仅分支处理了 `SearchTermExt`（`ext:`），漏掉 `SearchTermTag`，导致在 `Ctrl+O` 输入 `#elisa` 退化为普通全文模糊匹配，会误匹配标题或正文里含 `elisa` 但无该标签的笔记。 |
| **G-018-5** | **P1 中文 IME 与关闭焦点缺口** | `internal/shell/search_modal.go:412-416`, `455-485` | `Ctrl+Shift+F` 全库搜索弹窗：① `inp.OnTextKey` 缺少 `inp.Composing()` 守卫，且无 `inp.OnKey` 预拦截（对比 `command_palette.go:741-763`），中文拼音选词按 `Enter`/`Backspace`/`↑↓` 直接误触发打开文档或吞字；② `Esc` 关闭时直接调 `s.Invalidate()` 而未走 `closePalette()` 响应式关闭与 `fallbackFocusEl` 焦点归位。 |
| **G-018-6** | **P2 命令源分裂** | `internal/shell/commands_registry.go:126-130` vs `command_palette.go:3058-3062` | `CommandRegistry` 定义 `vault.new_exp` 调用 `triggerCreateBlankExperiment()`（不自动排期），但 `command_palette.go` 硬编码副本 `cmd-new` 调用 `triggerCreateForDate(s.ensureSelectedDate())`（强行排入当前日期），两处命令行为与数据源不一致。 |
| **G-018-7** | **P2 缓存键漏项** | `internal/shell/command_palette.go:2415-2469` | `paletteCacheKey()` 仅采样首尾元素（`firstExpKey`/`lastExpKey`），若中间某篇笔记改名、增删标签或修改 `Stage` 而未递增 `DataRevision`，`Ctrl+O` 会返回陈旧标题与状态。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-018-1** | `Ctrl+O`「全部」模式核心分区的防淹没默认配额 | **(Recommended)** `文件 ≤ 6`、`数据与附件 ≤ 4`、`动物房 ≤ 3`、`试剂库 ≤ 4`、`插件主分区 ≤ AllModeLimit(默认3)`、`正文片段 ≤ 3`、`在线检索 ≤ 1`；每超额分区末尾附 1 行可键盘选中的 `查看全部 N 条 ↵`（回车直接切至对应专有标签页并保留当前查询词）。 | 不设核心区配额，仅限流插件分区（缺点：大库下试剂/动物/插件永远被实验列表淹没）。 |
| **D-018-2** | `Ctrl+O` 与 `Ctrl+Shift+F` 的合并还是拆分 | **(Recommended)** 维持 Obsidian 双入口心智：`Ctrl+O` 主打零语法跨实体瞬时跳转（文件/附件/试剂/动物/插件，毫秒出结果），`Ctrl+Shift+F` 主打按文档聚合的多行全文与命中行号检视（保留 `Ctrl+O` 底部 1 行「在全库全文中搜索“…” `Ctrl+Shift+F`」无缝衔接）。 | 将 `Ctrl+Shift+F` 完全并入 `Ctrl+O` 新标签（缺点：难以展示单文档多行上下文命中列表）。 |
| **D-018-3** | 异步插件搜索结果到达时的光标稳定性 | **(Recommended)** 异步回填插件分区仅追加在核心分区下方；若用户已用 `↑/↓` 移动光标，严格保持当前选中项 `key` 锚定不动，**绝不把光标重置回第 0 项**。 | 每次异步回调重置光标至第 0 项（缺点：用户按回车前瞬间跳行误打开）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **三 Surface 正交分工**：
   - `Ctrl+O`（快速切换 / 零语法统一检索）：`全部 | 文件 | 试剂库 | 动物房 | [已启用插件标签...]`，输入 `>` 原地无感切换为命令模式。
   - `Ctrl+P` / `Ctrl+K`（命令面板）：极简单行命令列表（去二级说明噪音），高频子操作收敛至子视图（`插入模板…`、`导出…`、`切换外观主题…`），消费单一 `CommandRegistry` + `PluginRegistry.EnabledCommands()`。
   - `Ctrl+Shift+F`（全库全文检索）：按文档分组展示多行正文命中、科学符号折叠高亮居中摘录与精确行号跳转。
2. **科学友好零语法打分引擎**：统一复用 `internal/search`（fzf-v2 Smith-Waterman + 8 级分层 + 音节锚定全拼/简拼/混合拼音）与 `vault.FoldSearchText`（`cck8`→`CCK-8`、`10ul`→`10 μL`、`tnfa`→`TNF-α`、`4c`→`4℃`），同时支持隐形高级过滤词（`ext:csv`、`#tag`、`!排除`），不强迫科研人员记忆查询语法。
3. **大库绝对零卡顿预算**：UI 渲染路径 **0 次磁盘读取、0 次阻塞 RPC**；1,000 份实验 + 2,000 条试剂 + 500 笼动物下每次按键匹配 P95 `< 2ms`（总帧耗时 `< 8ms`）。
4. **全键盘零鼠标闭环**：`↑/↓/PgUp/PgDn` 跨分区跳过分组头、`Tab`/`Shift+Tab` 切标签、`Enter` 当前页打开、`Ctrl/Cmd+Enter` 向右分屏打开、`Backspace` 空词回退子视图、`Esc` 遵守 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 退栈并精确归还焦点。

### 明确不做（Non-Goals）
- 不做 SQL / 正则 / Dataview 式复杂查询语言弹窗（保持零语法直觉心智）。
- 不在 `Ctrl+P` 顶层平铺几十个冷门导出或主题子项（一律归入子视图，但顶层键入关键词时仍可穿透直搜 `subActions`）。
- 不在休眠插件未启用时暴露任何插件标签页或拉起插件子进程（铁律对齐 [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md)）。

---

## 2. 外环：面包板业务流（6 步回路）与标准查询契约表

### 2.1 六步业务回路
1. **入口触点（含互斥规则）**：
   - `Ctrl/Cmd+O` 开快速切换、`Ctrl/Cmd+P`/`Ctrl/Cmd+K` 开命令面板、`Ctrl/Cmd+Shift+F` 开全库全文检索；三者严格互斥（打开其一自动关闭其余两面板，且保留同一 `fallbackFocusEl` 锚点）。
   - `Ctrl+O` 下键入 `>` 自动无缝枢轴切换至 `commands` 模式；在 `commands` 模式清空输入后按 `Backspace` 不误关面板，在子视图（`templates`/`export`/`theme`）空输入按 `Backspace` 或 `Esc` 仅回退到 `commands` 顶层。
2. **前置防呆**：
   - 空库或某分区为空时展示克制单卡引导（不展示虚假演示数据）；
   - 中文 IME 组合期（`inp.Composing() == true`）硬屏蔽 `Enter`/`Esc`/`Tab`/`Backspace`/`↑↓`/`PgUp/PgDn`，严禁吞掉已提交拼音前缀或提前执行命令；
   - 外部联网试剂检索（`paletteExternalLookup`）仅在非离线态且命中试剂特征或本地零命中时作为末行「手动触发 `↵`」，严禁击键自动外发网络请求。
3. **过程反馈（`> 300ms` 真实进度 / 可取消）**：
   - 本地核心分区同步 `< 2ms` 出结果；
   - 外部插件搜索与联网试剂检索走带 `seq` 代次号的后台 goroutine，超时 `1500ms` 自动取消，若 `> 120ms` 未返回仅在插件分区头显示极轻单行「检索中…」，新击键立即递增 `seq` 丢弃过期回调。
4. **终态收敛**：
   - `Enter` 打开命中目标（实验笔记 / CSV 预览 / 图库灯箱 / 储藏室试剂定位 / 动物笼卡定位 / 外部插件动作）并关闭面板；
   - `Ctrl/Cmd+Enter` 在右侧分屏打开（仅对支持分屏的文档/数据/插件条目生效）；
   - 带 `keepOpen=true` 的条目（如进入子视图或点击「查看全部 N 条」）保持面板打开并自动聚焦输入框。
5. **ERP 可恢复错误**：
   - 外部联网检索失败 / 插件搜索超时：仅在对应分区/预览卡内展示一句克制中文原因（说明本地检索不受影响）+ `重试` 按钮，绝不关闭面板或阻断本地条目选择。
6. **跨表面同步**：
   - 订阅 `VaultIndex` RCU 快照、`Shell.DataRevision`、`PluginRegistry.Revision()` 与 LabOps 广播（[`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)）；文件重命名/删除或插件启停后，面板打开期间若停留于已停用插件标签，自动平滑回退至「全部」。

### 2.2 八列标准检索语法与分区契约表（零语法为主、隐形前缀增强）

| 序号 | 语法 / 模式 | 触发位置 | 解析规则 | 作用域 | 打分/排序优先级 | 非法/边界降级 | 纯 `.md` / 外部兼容 |
|---|---|---|---|---|---|---|---|
| 1 | 纯文本 / 空格多词 `AND` | `Ctrl+O` / `Ctrl+P` / `Ctrl+Shift+F` | 空格拆分，全部词须命中（含科学折叠 `FoldSearchText`） | 全实体 | 8 级分层（Exact `100000` > Prefix `80000` > Sub `60000` > TightFuzzy `40000` > PinyinFull `30000` > PinyinMix `20000` > PinyinInit `10000` > Loose `6000`）+ 字段权重（标题 `+3000` > 关键词 `+1200` > 步骤 `+200` > 正文 `-2000`）+ 顺序保序 `+100` | 单字/超短词跳过低置信度语义回退 | 100% 兼容标准 `.md` 标题、frontmatter 与正文 |
| 2 | 拼音全拼 / 简拼 / 混合 | 同上 | 音节锚定 + 64-bit `PinyinMask` 单周期剪枝 | 中文标题/试剂/动物/命令 | 严格低于字面精准/子串，高于松散散列模糊 | 无中文时不构建拼音表（0 额外分配） | 仅内存索引，不写回 `.md` |
| 3 | `>` 命令枢轴 | `Ctrl+O` 输入框首字符 | `strings.TrimLeft(q, " ")` 以 `>` 开头切换 `commands` | 命令面板 | 同步清空插件/实体区，仅排命令 + 穿透 `subActions` | 删除 `>` 不自动跳回，按 `Ctrl+O` 切回 | 无磁盘影响 |
| 4 | `#tag` / `!#tag` | `Ctrl+O`（`全部`/`文件`） | `SearchTermTag` 仅匹配 `IndexedDoc.Tags`（frontmatter + 内联标签，含嵌套前缀 `#assay` 匹配 `#assay/elisa`） | 实验/笔记 | 命中加 `FuzzyTierPrefix`；`!#tag` 硬排除 | `#` 后为空时忽略，不报错 | 对齐 [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) 标签规范 |
| 5 | `ext:<suffix>` / `!ext:<suffix>` | `Ctrl+O`（`全部`/`文件`） | `SearchTermExt` 精确比对小写后缀（自动剥离前导 `.`） | 笔记与 `data/` 附件 | 命中加 `FuzzyTierExact` | `ext:` 空后缀忽略 | 兼容 `.md/.csv/.tsv/.png/.pdf` |
| 6 | `!term` 排除词 | `Ctrl+O` / 树快筛 | 任意命中该词的条目直接剔除 | 全实体 | 仅作布尔过滤，不加分 | 孤立 `!` 忽略 | 无副作用 |
| 7 | `全部` 分区隔断与配额 | `Ctrl+O` 默认标签 | 严格固定顺序：`① 文件(≤6) → ② 数据与附件(≤4) → ③ 动物房(≤3) → ④ 试剂库(≤4) → ⑤ 插件主分区(≤AllModeLimit,默认3) → ⑥ 正文与批注片段(≤3) → ⑦ 在线检索(≤1)` | 全局切换 | 分区内按得分降序；超额追加 `查看全部 N 条 ↵` 跳转行 | 空分区完全隐藏（零空标题噪音） | 遵循 `ARCHITECTURE_AND_SPEC.md` §7 |
| 8 | 语义兜底召回（`Ctrl+Shift+F`） | `Ctrl+Shift+F` 精确零命中时 | 仅当精确命中为 0 时启用，且须通过 `isRelevantSemanticHit`（多词 ≥60% 召回 / 单词 ≥72% bigram 召回 + 过滤空白/未命名模板） | 非模板 `.md` | 标注 `语义相近 · ` 前缀并居中截断至匹配词 | 乱码/无意义串诚实返回 0 条 | 只读内存缓存 |

---

## 3. 中环内核设计（架构、Go 接口与性能预算）

### 3.1 零主线程 I/O 检索管线架构
1. **消灭 `cachedPaletteDocChunks` 同步磁盘读盘**：
   - 废除 `command_palette.go:2599` 在 UI 线程读盘解析的 `paletteExcerptMap`（256 上限全清空）。
   - `VaultIndex`（`internal/vault/index.go`）在已有 RCU `searchSnapshot` + `WarmSearchIndexAsync()`（每 24 篇 `runtime.Gosched()`）中直接维护每篇文档的预抽取 `StepTitles []string` 与 `PreviewChunks []string`（首 4KB 非围栏正文分块），`Ctrl+O` 只读原子指针 `idx.SearchSnapshot()`，**UI 线程磁盘 I/O 严格归零**。
2. **异步非阻塞插件搜索协调器（`paletteAsyncSearch`）**：
   ```go
   type PluginSearchSnapshot struct {
       Seq      uint64
       Mode     string
       Query    string
       Loading  bool
       ErrText  string
       Entries  []paletteEntry // 已按 AllModeLimit 裁切并附 OverflowRow
   }
   ```
   - 每次查询变更仅触发本地同步匹配（`< 2ms`）立即出图；若存在已启用 `SearchProvider`，在后台 goroutine 以 `context.WithTimeout(ctx, 1200*time.Millisecond)` 并行查询，返回前校验 `seq == curSeq` 并通过 `c.Post` 更新 `pluginSearchSig`，过期回调静默丢弃。
3. **单一命令权威源收敛**：
   - `command_palette.go` 彻底移除重复硬编码的 `cmd-new` 等动作，所有核心命令统一从 `s.ensureCommandRegistry()` + Host 声明的 `PaletteCommands` + `PluginRegistry.EnabledCommands()` 生成，保证快捷键展示、命令标题与执行回调（例如 `vault.new_exp` 不自动排期）100% 一致。

### 3.2 性能与内存预算表（1,000 笔记 / 2,000 试剂 / 500 笼动物）

| 指标 | 目标预算 | 测量方式（L1 `testing.B`） |
|---|---|---|
| `Ctrl+O` 冷启动首次打开（无查询词） | `< 5 ms`（0 次主线程 `os.Open`） | `BenchmarkPaletteOpen1000Notes` |
| `Ctrl+O` 单次按键增量模糊 + 拼音打分 | P95 `< 2.0 ms`，0 heap 爆炸（复用栈缓冲） | `BenchmarkPaletteFilter1000Notes2000Pantry` |
| `Ctrl+Shift+F` RCU N-gram 全文检索 | `< 0.5 ms`（热命中 `< 0.1 ms`） | `BenchmarkVaultIndexSearch1000Notes` |
| `Ctrl+P` 命令面板打开与过滤 | `< 0.5 ms` | `BenchmarkCommandPaletteFilter` |
| 异步插件检索最坏情况下 UI 帧时间 | `< 8 ms`（绝不被慢插件阻塞） | `TestPaletteSlowPluginDoesNotBlockUI` |

---

## 4. 中环前端八维完备契约

1. **① 数据与 `5+N` 状态机**：
   - `Closed` / `OpenIdle`（空查询：展示最近打开笔记 + 常用命令）/ `TypingLocal`（本地秒出 + 插件 `Loading` 轻提示）/ `Ready`（全分区就绪）/ `SubView`（模板/导出/主题子视图）/ `Partial`（某插件超时降级，本地结果正常可用）/ `EmptyNoMatch`（4 类空态区分：未输入、筛选零命中、全库为空、插件未启用）。
   - 所有异步回调（插件搜索、外部试剂检索）携带单调 `seq`，过期必丢弃。
2. **② 交互、焦点与中文 IME**：
   - `Ctrl+O`、`Ctrl+P`、`Ctrl+Shift+F` 三面板**全部**配备双层 IME 守卫（`inp.OnKey` 预拦截 + `inp.OnTextKey` 检查 `inp.Composing()`），修复 `search_modal.go` 漏守卫缺口。
   - 键盘导航严格跳过 `isHeader` 分组标题行，循环滚动时调用 `list.ScrollTo(rIdx, 0)` 确保高亮行始终完全可见。
   - `Esc` 退栈与关闭焦点归位统一接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（子视图 `Esc` 回命令顶层 → 顶层 `Esc` 响应式关闭并精确恢复原焦点元素，不调破坏性全树 `s.Invalidate()` 销毁焦点链）。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - 桌面（`3.2K` / `1440` / `960`）：居中磨砂浮层（`ApplyPanelGlass` + `DialogRadius(18)` + 高不透明度瓷面底色，杜绝透底重影），宽 `min(624px, winW-48)`、高 `min(552px, winH-48)`；列表使用虚拟化 `ui.List` + `KeepFocus()` + 单行左右对齐（左侧图标+标题 `Grow(1) MinWidth(0) Ellipsis`，右侧元数据/快捷键 `NoShrink(true)`）。
   - 移动端（`402×874`）：原生全屏页 + 右滑返回容器 + 顶部单行搜索框与 `取消` 按钮，命中行高 `≥ 48dp`，底留白避让软键盘与 `SafeArea`。
   - 4 套主题（默认浅/暖纸/默认深/OLED 纯黑）100% 走 `theme.GetTokens`，零字面量。
4. **④ 错误恢复与 Undo**：检索为纯只读操作，不产生 Undo 污染；执行修改类命令（如插入模板）的 Undo 归属目标文档原子事务。
5. **⑤ 文案与权威词汇红线**：零 `.asterml`/`AsterML`、零 `SC-xx`/`blk-`、零英文物种枚举（动物品系全部经 `formatAnimalSpeciesLabel` 翻译）、`Ctrl+P` 极简单行无冗长副标题墙。
6. **⑥ 单真源、接口契约与生命周期**：`CommandRegistry` 为命令单真源；`VaultIndex` RCU 快照为笔记/标签/片段单真源；卸载面板时取消挂起异步上下文并清空 `extLookupSeq`。
7. **⑦ 横向兄弟组件清扫清单**：
   | 兄弟检索入口 | 源码文件 | 对齐核查点 |
   |---|---|---|
   | 左侧文件树快筛 | `internal/shell/file_tree_filter.go` | 共用 `internal/search` + `#tag` / `ext:` / `!` 语法一致 |
   | 设置页全局检索 | `internal/shell/settings.go:90` | 共用 `search.ParseSearchQuery` + 拼音匹配 |
   | AsterNous `@` 引用浮窗 | `internal/shell/asternous.go` + `AsterNous/ui/composer.go` | 共用 `internal/search` 拼音打分与双层 IME 守卫 |
   | 储藏室 / 动物房快搜 | `internal/tools/{pantry_shelf.go, vivarium.go}` | 共用 `internal/search` 与 `FoldSearchText` |
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 明确不变量 | 覆盖回归测试 |
   |---|---|---|
   | **× 插入/创建路径** | 在 `Ctrl+P` 执行「新建实验」或「插入模板」后不自动排期、光标落点正确且不误触 YAML 展开 | `TestPalette_NewExpMatchesRegistryNoAutoSchedule` |
   | **× 跨块拖拽/底层悬浮态** | 面板打开期间 `hasTooltipBlockingOverlay()==true` 冻结底层 Tooltip 与周视图拖选；关闭后恢复 | `TestPalette_SuppressesTooltipsAndUnderlyingDrag` |
   | **× 中文 IME × 快速连击** | `Ctrl+O` / `Ctrl+P` / `Ctrl+Shift+F` 拼音组合期按 `Enter/Esc/Backspace/↑↓` 零误触、零吞字 | `TestSearchModalAndPalette_IMECompositionGuard` |
   | **× 分区溢出与插件热插拔** | 1000 篇大库下「全部」区严格按 7 分区配额隔断；运行中停用插件平滑退回「全部」无 panic | `TestPalette_AllModePartitionOrderAndQuotas` |
   | **× 分屏与焦点归位** | `Ctrl+Enter` 精准向右分屏；`Esc` 逐层退子视图再关面板，光标 100% 归回原编辑器行偏移 | `TestPalette_SplitOpenAndEscFocusRestore` |
   | **× 4 视口极端宽度** | `3.2K` / `1440` / `960` / `402` 下长文件名/长路径单行省略不挤飞右侧快捷键胶囊与行号 | `TestPalette_Responsive4ViewportsNoOverflow` |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算、配液算法、统计拟合或仪器修约（本组件为全局零语法检索与命令面板）。
- **治理边界约束**：① 遵守 `SCI-005.2`，检索结果展示试剂名、物理盒位、笼号与可读标题，严禁暴露 `pantry://`、`.asterml` 或内部模块 ID；② 经 `Ctrl+P` 触发文档变更（如插入模板）必须走 `XC-2026-001` 原子撤销并遵守 `SCI-004.1` 封存只读守卫。

---

## 5. 端到端同步与原子 Undo
- 检索索引只消费已落盘或 `VaultIndex.UpsertSource` 增量同步的文档版本；重命名/移动后由 `FS-2026-012` 刷新 `VaultIndex` 并递增 `DataRevision`，下次开启面板自动命中新路径。
- 在 `Ctrl+P` 触发文档变更（如「插入模板」）走 `XC-2026-001` 原子事务与单步 Undo，撤销一步即还原插入前完整文档。

---

## 6. 分阶段里程碑
- **M1（内核零卡顿与 `#tag` 修复）**：将 `StepTitles`/`PreviewChunks` 收归 `VaultIndex` RCU 快照，废除 `cachedPaletteDocChunks` 主线程读盘；修复 `paletteMatchTermOnEntry` 对 `SearchTermTag` 的精确过滤；统一 `CommandRegistry` 消灭 `cmd-new` 行为分裂。
- **M2（分区配额与异步插件检索）**：落地「全部」7 分区固定顺序、核心配额与 `查看全部 N 条 ↵` 跳转行；将 `buildPluginPaletteEntries` 改造为代次号异步管线（保留选中锚点）。
- **M3（IME 与焦点统一闭环）**：补齐 `search_modal.go` 双层 IME 守卫并接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 统一退栈与焦点归位；补全 Benchmark 与 L2 `@2x` 审验。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`go test -race ./internal/search/... ./internal/vault/... ./internal/shell/...` 全绿（含上述 6 项组合矩阵单测）。
- [ ] **L1 性能基准**：`BenchmarkPaletteFilter1000Notes2000Pantry` P95 `< 2ms`，`BenchmarkPaletteOpen1000Notes` 断言 0 次同步文件打开。
- [ ] **L1 静态与渲染门禁**：`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` 0 违规、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：`3.2K / 1440 / 960 / 402` × 4 主题下 `Ctrl+O`（多分区+溢出跳转行）、`Ctrl+P`（顶层+子视图）、`Ctrl+Shift+F`（多行文档分组）`@2x` 截图逐张核验零透底重影、零截断。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① 1000 篇大库首开 `Ctrl+O` 主线程同步读盘；② 插件搜索 1500ms 同步阻塞；③ 「全部」区无配额且在线检索错排插件前；④ `Ctrl+O` 忽略 `#tag`；⑤ `Ctrl+Shift+F` 缺 IME 守卫 | `command_palette.go:2599` 同步 `os.Open`、`plugins.go:1018` 同步 `SafeSearch`、`command_palette.go:2824` 未裁切核心区、`:1973` 漏 `SearchTermTag`、`search_modal.go:455` 漏 `Composing()` | 同步对齐树快筛、设置搜索、AsterNous `@`、LabOps 快搜四处检索入口 | 待落 `TestPalette_*`、`TestSearchModalAndPalette_IMECompositionGuard`、`BenchmarkPalette*` | 本 RFC 立项并双向互链 `XC-2026-010` / `FS-2026-019` / `FS-2026-020` |
