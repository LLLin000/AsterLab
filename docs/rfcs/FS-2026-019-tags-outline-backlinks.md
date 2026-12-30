# [FS-2026-019] 渐进式标签系统（`#tag`）、右抽屉大纲与双链反向链接实时同步

- **状态**：`Audited · Ready for Review`（前端标签面板、重命名模态框与大纲联动改造前须交付 Prototype）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：
  - 索引与重写内核：`AsterLab/prototypes/mygo-run/internal/vault/{index.go, events.go, vault.go}` + `internal/asterdoc/`（大纲解析、内联 `#tag` 词法与双链提取）
  - 壳层交互表面：`AsterLab/prototypes/mygo-run/internal/shell/{right_drawer.go, file_tree.go, file_tree_filter.go, tabs.go}`
- **对标标杆**：Obsidian **Tags Pane + Nested Tags (`#a/b`) + Outline Scroll-Spy + Backlinks with Context Snippet**
- **关联与横切互链**：
  - 关联文档：[`FE-2026-004`](FE-2026-004-wikilink-hover-preview.md)（`[[双链]]` `Ctrl+Hover` 悬浮预览）、[`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md)（文件树快筛与重命名双链重写）、[`FS-2026-018`](FS-2026-018-search-and-command-palette.md)（`Ctrl+O` `#tag` 过滤）
  - 横切协议：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（跨文件全局重命名标签的原子写回与 Undo 契约）、[`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（`@试剂`/`@cage` 实体引用与反向追溯，避免与普通 `#tag` 混淆）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成标签/大纲/反链源码深审（6 处缺口）；待拍板标签入口与封存重命名策略后进入实现。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: na
open_gaps: 6
ceo_decisions:
  - id: "D-019-1"
    question: "渐进式标签聚合入口放置位置？"
    options:
      - "推荐：左栏快筛旁原地折叠胶囊，绝不新增第四栏挤压正文"
      - "固定右侧抽屉独立标签 Tab"
  - id: "D-019-2"
    question: "全局重命名 #tag 遇到已签章封存文档时如何处理？"
    options:
      - "推荐：自动跳过已封存文档并在确认框明示跳过数量"
      - "禁止全局重命名"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 知识网络闭环** | `[~]` 已深审待批 | frontmatter + 正文内联 `#tag` 统一解析 + 嵌套标签聚合/筛选/全局重命名 + 大纲双向联动 + 反向链接带语境摘录 | 2026-12-29 |
| **中环 · 内核与前端八维契约** | `8/8` 已深审 | O(1) 倒排反向链接图、消灭大纲每帧重解析、标签防误判词法（标题/代码块/色值/URL 零误判） | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 内联标签词法 Fuzz、跨文件重命名标签原子回滚测试、大纲 Scroll-Spy 与反向链接实时刷新测试 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 右抽屉大纲（纯笔记 vs 实验混合）+ 反向链接语境摘录 + 左侧标签聚合抽屉 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-019-1** | **P0 缺失正文 `#tag` 索引** | `internal/vault/index.go:718` | `indexOneSource` 仅采集 YAML frontmatter 的 `fm.Tags`（`Tags: append([]string(nil), fm.Tags...)`），**完全不扫描 Markdown 正文中的内联 `#tag` / 嵌套 `#assay/elisa`**。科研人员在正文随手写 `# WesternBlot` 之外的 `#wb`、`#elisa/day3` 无法被索引、无法筛选也无法聚合。 |
| **G-019-2** | **P0 缺失标签聚合视图与全局重命名** | `internal/shell/file_tree.go`, `internal/vault/index.go:2332-2345` | 当前仅有 `TagsByPath()` 给文件树输入框打 `#tag` 手动过滤，**没有全库标签计数聚合列表（含嵌套层级 `#assay/elisa` 折叠）、没有点击标签一键筛选、没有全局原子「重命名/合并标签」能力**（跨 YAML frontmatter + 正文内联 `#tag` 同步改写且跳过代码块/封存文档）。 |
| **G-019-3** | **P1 反向链接 O(N) 扫描且缺语境/行号** | `internal/vault/index.go:2271-2329` & `internal/shell/right_drawer.go:2279-2359` | ① `BacklinksFor` 每次调用持读锁线性遍历全库 `idx.docs` 做字符串比对，无内存反向邻接索引；② `LinkRef` 仅存 `SourceRel/SourceTitle/SourceDate/Kind`，**不含命中行号与上下文摘录**，点击反向链接只能跳到目标文档顶部而无法定位到引用所在行；③ `RightDrawer` 在无引用时直接隐藏「关联」区块，用户无法确认“当前确实 0 反链”还是“功能不存在”（且缺少「出链 Outgoing Links」一览）。 |
| **G-019-4** | **P1 大纲每帧重解析与术语偏差** | `internal/shell/right_drawer.go:1342, 1401, 1449-1475` | ① `renderDrawerOutline` 在**每一帧渲染中**调用 `s.NousDocSource()` + `asterdoc.CachedParseDocumentOutline(src, nil)` 并线性扫描全部 `s.Experiments` 计算完成态；② 纯 Markdown 笔记（无 `<step>`）在大纲区仍硬编码标题 `"步骤大纲"` 与空态 `"暂无步骤"`，违背纯白纸 Markdown 心智（应区分普通大纲与步骤大纲）；③ 编辑器滚动正文时缺少实时反向高亮大纲当前章节（Scroll-Spy），且大纲点击跳转在单缓冲活文档中偶发断链（与 `FS-2026-008` 同源）。 |
| **G-019-5** | **P2 反向链接与标签变更同步延迟** | `internal/shell/tabs.go:582` & `internal/vault/index.go:472-510` | 编辑器正在输入 `[[目标笔记]]` 或 `#新标签` 时，只有落盘触发全量刷新才会更新 `CurrentBacklinks` 与 `VaultTagsByPath`；若左右分屏同时打开 A、B 两篇文档，在 A 中新增 `[[B]]` 保存后，右侧 B 的大纲抽屉反向链接未自动重算刷新。 |
| **G-019-6** | **P2 右抽屉按钮违反铁律 5 审查点** | `internal/shell/right_drawer.go:1303-1305` | `renderDrawerAssetSummary` 裸放了 `"发给 AsterNous 分析"` 按钮，与 `AGENTS.md` 铁律 5（AI 分析统一收敛进右键上下文菜单）及 [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) 冲突，需核查收敛。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-019-1** | 渐进式标签聚合入口的放置位置（严禁双栏挤压正文） | **(Recommended)** 渐进披露在**左侧实验库顶栏快筛旁增加极轻「标签」折叠切换胶囊**（或点 `#` 展开紧凑标签云/嵌套树，占左栏原地空间，零新增第四栏），点击任意标签自动写入快筛 `#tag` 过滤文件树，右键标签支持「全局重命名 / 合并」。 | 在左侧 40px Ribbon 新增独立标签图标切整页（缺点：增加顶级导航噪音，与课题优先文件树割裂）。 |
| **D-019-2** | 全局重命名 `#tag` 遇到已签章封存文档（21 CFR Part 11 Sealed）时的策略 | **(Recommended)** **严格跳过已封存文档（绝不破坏数字签名）**，在预览确认弹窗中明确列出“将修改 N 篇笔记，自动跳过 M 篇已封存归档笔记”，并支持单次事务撤销。 | 允许改写并破坏封存签名（绝对禁止，违背 WORM 合规红线）。 |
| **D-019-3** | 右抽屉无反向链接时的展示策略 | **(Recommended)** 若 `反向链接 = 0` 且 `相关历史实验 = 0`，底部保留一行极淡单行折叠头 `关联 · 0`（默认折叠，不占屏）；展开可看「反向链接（0）」与「出链（M）」，避免用户困惑且零视觉噪音。 | 维持现状 0 项完全隐藏（缺点：用户不知此处支持反向链接）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **渐进式标签系统（零配置可用、大库有序）**：
   - 自动统一索引 YAML `tags: [...]` 与正文内联 `#标签` / 嵌套 `#一级/二级`（支持中英文、数字、`-`/`_`/`/`），词法级免疫 Markdown 标题（`# 标题`）、代码围栏/行内代码、十六进制颜色（`#ffffff`）、URL 锚点（`https://...#sec`）与纯数字编号（`#123`）。
   - 支持点击正文 `#tag` 胶囊一键筛选左侧文件树；左栏渐进式标签聚合视图支持按频次/字母排序、嵌套层级折叠、一键筛选、全局原子重命名/合并。
2. **右抽屉活大纲（普通大纲 + `<step>` 步骤同轨共生）**：
   - 普通 `# / ## / ### / ####` 永远保持纯净文档大纲（铁律 9），显式 `<step>` 步骤叠加进度环/完成态（`geo.StatusGlyph` / `geo.ProgressRing`）；当文档同时含普通标题与 `<step>` 时提供 `[ 全部 | 仅步骤 ]` 胶囊，纯笔记自动展示标题 `"文档大纲"` 与空态 `"暂无标题或步骤"`。
   - 双向实时同步：编辑增删标题/步骤 `≤ 150ms` 防抖刷新大纲；滚动正文实时高亮当前可见章节（Scroll-Spy）；点击大纲项平滑滚入并瞬时微亮目标行 `1.2s`。
3. **双链反向链接实时同步（带语境与行号）**：
   - 维护内存 O(1) 倒排邻接图（覆盖 `[[wikilink]]`、`[[note#heading]]`、相对 Markdown 链接 `[...](path.md)`、`repeat_of` 复现谱系，以及 `data/` 资产反链）。
   - 展示引用来源文档、行号与 1 行语境摘录（高亮 `[[...]]` 锚点）；点击直接打开并滚至引用行，右键支持新标签/分屏打开与复制双链；分屏中任意一侧编辑保存即时触发另一侧反链列表刷新。

### 明确不做（Non-Goals）
- 不引入重型力导向全局知识图谱（Force-Directed Graph Canvas）消耗 GPU（保持科研工作台克制实用）。
- 不允许通过启发式规则把普通 `# 标题` 猜成实验步骤或把 `#tag` 自动改写成 YAML 强迫迁移（遵循纯白纸 Markdown 原则）。
- 不做跨 Vault 全局标签同步（标签体系严格限定在当前 Vault 事实源内）。

---

## 2. 外环：面包板业务流（6 步回路）与 8 列标准语法契约表

### 2.1 六步业务回路
1. **入口触点**：
   - 标签：正文输入 `#` 触发已有标签轻补全 / 点击正文 `#tag` 胶囊 / 左栏快筛输入 `#tag` 或展开「标签」折叠列表 / 右键标签选「重命名标签…」；
   - 大纲：桌面右侧轨 `ListTree`（`Ctrl+Shift+R`）、移动端左滑唤出大纲抽屉；
   - 反链：右抽屉下部「关联」折叠区，及 CSV/PDF 预览页关联卡片。
2. **前置防呆**：
   - 全局重命名标签前先展示影响范围摘要弹窗（受影响文件数、将替换处数、已封存自动跳过数、是否与目标已有标签合并）；
   - 目标标签名非法（含空格/仅数字/含 `#` 前缀冗余）时即时规范化并阻断提交。
3. **过程反馈**：
   - 全局重命名影响 `> 20` 篇文档或耗时 `> 300ms` 时在弹窗内显示真实进度条（`已处理 k / N 篇`）与可取消按钮；单文档编辑大纲/反链刷新静默无感（`< 5ms`）。
4. **终态收敛**：
   - 重命名逐篇原子写回（`WriteFileAtomic`），仅替换合法 frontmatter `tags` 项与非代码区正文 `#tag`，原文其余字节（含 `<step>`、科学块、换行符风格）100% 字节保真；完成后推送右上角半透明轻提示（`已将 #old 重命名为 #new（12 篇）`，附 `撤销`）。
5. **ERP 可恢复错误**：
   - 某篇文件因只读权限或外部占用写回失败时，跳过该篇并继续/回滚并清晰列出失败文件名与原因（说明其余文件安全），绝不留下半写坏文件。
6. **跨表面同步**：
   - 变更经 `VaultIndex.UpsertSource` 原子更新正向/反向索引与标签表 → 同帧同步左栏文件树、标签计数、右抽屉大纲/反链、分屏对侧标签页及 `Ctrl+O` 缓存。

### 2.2 八列标准语法与数据结构契约表

| 序号 | 语法 / 原语 | 合法形式 | 词法边界与排除规则 | 存储真源 | 规范化规则 | 嵌套/重命名语义 | 外部 Markdown 兼容 |
|---|---|---|---|---|---|---|---|
| 1 | Frontmatter 标签 | `tags: [elisa, assay/day3]` 或 YAML 列表 | 位于文首 `---` 块内 | `.md` YAML frontmatter | 去除前导 `#`、保留大小写显示、索引按小写折叠去重 | 重命名精确匹配段或前缀替换 | 标准 Obsidian/Hugo YAML |
| 2 | 正文内联标签 | `#elisa`、`#细胞/传代`、`#qpcr-2026` | 必须前接行首或空白/中文标点；**硬排除**：`# ` 标题、围栏/行内代码、URL `#frag`、HTML 实体、`#([0-9a-fA-F]{3,8})` 色值、纯数字 `#123` | `.md` 正文原位 | 同上，与 Frontmatter 合并去重入 `IndexedDoc.Tags` | 重命名仅替换完整标签词边界，嵌套父重命名级联更新子标签 | 100% 兼容 Obsidian Inline Tag |
| 3 | 嵌套层级标签 | `#parent/child/leaf` | 以 `/` 分割，最多 4 层显示，过滤首尾 `/` | `.md` 原文 | 点击 `#parent` 自动匹配 `#parent` 及全部 `#parent/*` 后代 | 重命名 `#parent` → `#new` 自动把 `#parent/child` 改写为 `#new/child` | 兼容 Obsidian Nested Tags |
| 4 | 普通文档大纲 | `#` ~ `####` 标题行 | 排除围栏代码内 `#` 注释与 `<step>` 内部子行误升格 | `.md` 标题行 | 清理反引号与 Markdown 强调符；记录字节偏移与行号 | 仅用于导览，永不触发步骤语义（铁律 9） | 标准 GFM Heading |
| 5 | 显式步骤大纲 | `<step ...>...</step>` | 仅成对 `<step>` 块生成 `IsStep=true` 节点 | `.md` `<step>` 块 | 携带 `Number`、完成度 `ChecksDone/Total`、计时态与天次 | 支持 `[ 全部 | 仅步骤 ]` 切换 | 优雅降级为纯净 Markdown |
| 6 | 双链入链（Wikilink） | `[[note]]`、`[[note|alias]]`、`[[note#heading]]` | 跳过代码围栏与行内代码 | 引用方 `.md` | 同时匹配相对路径、去后缀文件名与文档 `Title` | 文件重命名自动重写（[`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md)）；反链附行号与摘录 | 兼容 Obsidian Wikilink |
| 7 | Markdown 相对链接 | `[label](../data/a.csv)`、`[sop](sop.md)` | 排除 `http(s)://`/`paper://` 等外链 | 引用方 `.md` | 相对引用方目录解析为规范 Vault 路径 | 同步纳入 `.md` 与 `data/` 资产的反向链接 | 标准 CommonMark Link |
| 8 | 实验复现谱系 | Frontmatter `repeat_of: "exp-a.md"` | YAML 单值字段 | 引用方 `.md` | 解析为 `Kind: "repeat_of"` 反向链接 | 标注 `复现引用` 徽章 | 标准 YAML |

---

## 3. 中环内核设计（架构、Go 接口与性能预算）

### 3.1 增量倒排索引与标签重构引擎（`internal/vault`）
```go
// LinkRef 升级：携带行号与单行语境摘录，支持精准滚入
type LinkRef struct {
    SourceRel   string `json:"sourceRel"`
    SourceTitle string `json:"sourceTitle"`
    SourceDate  string `json:"sourceDate,omitempty"`
    Kind        string `json:"kind"` // "wikilink" | "markdown" | "repeat_of"
    LineNum     int    `json:"lineNum,omitempty"`
    Snippet     string `json:"snippet,omitempty"`
    MatchCount  int    `json:"matchCount,omitempty"` // 同文档多处引用折叠计数
}

// TagStat 描述全库标签聚合节点（支持嵌套树渲染）
type TagStat struct {
    Tag       string   `json:"tag"`       // 规范标签（不含 #），如 "assay/elisa"
    Count     int      `json:"count"`     // 含直接与后代去重文档数
    DirectCnt int      `json:"directCnt"` // 直接挂在该标签上的文档数
    DocRels   []string `json:"-"`
}

// VaultIndex 新增 O(1) 查询与原子重命名接口
func ExtractInlineTags(src string) []string
func (idx *VaultIndex) AllTagStats() []TagStat
func (idx *VaultIndex) OutgoingLinksFor(relPath string) []LinkRef
func (v *Vault) PreviewRenameTag(oldTag, newTag string, isSealed func(rel string) bool) (TagRenamePlan, error)
func (v *Vault) CommitRenameTag(plan TagRenamePlan) (TagRenameResult, error)
```
1. **O(1) 倒排反向链接图 & 标签倒排表**：
   - 在 `VaultIndex` 内维护 `backlinksByTarget map[string][]LinkRef`（按规范 `relPath` / 小写基名双键索引）与 `docsByTag map[string]map[string]struct{}`；`UpsertSource` 仅差量撤销旧文档边、插入新文档边，**消除每次打开文档时的全库 O(N) 扫描**。
2. **大纲派生快照去每帧重解析**：
   - 将 `OutlineSteps` 的解析与完成度拼装移出 `right_drawer.go` 渲染体，统一在文档打开/保存/防抖编辑（150ms）及 Run 步骤状态变更时产出不可变 `[]OutlineItem` 快照写入响应式 `outlineSig`，UI 渲染纯读取零解析、零线性扫 `Experiments`。

### 3.2 性能与安全预算表
| 指标 | 目标预算 | 测量方式 |
|---|---|---|
| `ExtractInlineTags` 解析 50KB 文档 | `< 0.3 ms`（单遍状态机扫描，零回溯正则） | `BenchmarkExtractInlineTags50KB` |
| `BacklinksFor` / `AllTagStats`（1,000 篇库） | `< 0.05 ms`（O(1) 倒排命中） | `BenchmarkVaultIndexBacklinks1000` |
| 大纲防抖刷新（400 行重文档） | `< 1.0 ms`，渲染帧 0 次解析 | `BenchmarkOutlineProjection400Lines` |
| 全局重命名标签（100 篇受影响文档） | `< 150 ms`（后台协程 + 原子写盘 + 跳过封存） | `TestVaultRenameTag_AtomicAndSkipsSealed` |

---

## 4. 中环前端八维完备契约

1. **① `5+N` 状态机**：
   - 大纲：`Empty`（无标题无步骤）/ `HeadingsOnly`（纯笔记大纲，隐藏「仅步骤」切换）/ `StepsMixed`（显示 `[ 全部 | 仅步骤 ]`）/ `AssetPreview`（CSV/PDF 显示文件概览 + 关联反链）/ `StaleLoading`（切文档过渡防闪旧大纲）。
   - 标签聚合：`NoTags`（引导在正文输入 `#标签`）/ `TreeList` / `Filtering`（高亮已激活标签胶囊，支持再次点击取消或 `Shift+Click` 多标签叠加）/ `RenamingPreview` / `RenamingProgress`。
2. **② 交互、焦点与 IME**：
   - 正文输入 `#`（且前为空白/行首、非 IME 组合态）弹出极轻标签补全浮窗（复用 `internal/search` 拼音模糊排序），`↑/↓/Enter/Tab` 选入、`Esc` 关闭不抢编辑器焦点；
   - 点击正文 `#tag` 胶囊自动展开左栏（如折叠）并注入 `#tag` 快筛；
   - 大纲点击跳转经单一 `ScrollToLine / ScrollToStepID` 信号直达单缓冲活文档精确行并短时高亮 `1.2s`，**不丢失当前编辑模式**。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - 右抽屉大纲严格限制最大缩进层级 4 级（`leftPad <= Spacing8 + 4*Spacing12`），长标题 `SingleLine + Ellipsis` + `TooltipTruncated`；
   - 反链语境摘录限 1–2 行截断（居中包裹 `[[...]]`），绝不撑破 300px 右抽屉；
   - 移动端（`402×874`）：左滑拉出右侧抽屉完整展示大纲 + 反链，点击大纲项后自动平滑收起抽屉并滚至目标位置。
4. **④ 错误恢复与原子 Undo**：
   - 重命名标签生成的 `TagRenameUndoToken` 保存修改前每篇文档的原文哈希与替换位置，点击轻提示 `撤销` 时先校验哈希未冲突再原子回滚（若期间用户手改过某篇，保留手改版本并提示跳过）。
5. **⑤ 文案与权威词汇红线**：
   - 纯笔记大纲标题用 `"文档大纲"`，含步骤文档用 `"大纲与步骤"`；
   - 反链类型中文统一：`双链引用` / `链接引用` / `复现引用`；
   - 严禁出现 `backlink_ref`、`wikilink` 原词、`SC-xx` 或 `.asterml`。
6. **⑥ 单真源、接口契约与生命周期**：
   - 标签与反链唯一真源在 `VaultIndex`（派自磁盘 `.md`），`Shell.VaultTagsByPath` / `CurrentBacklinks` 改为版本号驱动快照；
   - 清理 `right_drawer.go:1303` 明面 AI 按钮，收敛至文件预览与右抽屉右键菜单（对齐 [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)）。
7. **⑦ 横向兄弟组件清扫清单**：
   | 兄弟表面 | 源码位置 | 对齐核查点 |
   |---|---|---|
   | 文件树 `#tag` 快筛 | `internal/shell/file_tree_filter.go:181` | 消费统一 `IndexedDoc.Tags`（含正文内联标签与嵌套前缀匹配） |
   | `Ctrl+O` 快速切换 | `internal/shell/command_palette.go:1973` | 对齐 `FS-2026-018` `SearchTermTag` 精确+嵌套前缀匹配 |
   | `[[双链]]` 悬浮预览 | `internal/asterdoc/wikilink_preview.go`（`FE-2026-004`） | 共用同一 `ExtractWikiLinks` / 标题锚点解析器 |
   | CSV/PDF 预览页反链区 | `internal/shell/file_preview.go:1093` | 共享 `LinkRef` 行号与语境摘录跳转 |
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 明确不变量 | 覆盖回归测试 |
   |---|---|---|
   | **× 插入/编辑路径** | 正文输入 `#tag` 或粘贴含 `#ffffff`/````go\n#comment` 代码块时，零误识别标签、零丢焦 | `TestInlineTags_LexicalExclusionsAndIME` |
   | **× 跨块/重文档滚动** | 滚动 400 行含表格/孔板文档时，大纲 Scroll-Spy 节流（`100ms`）平稳高亮当前节，零布局抖动 | `TestOutline_ScrollSpyThrottledNoJank` |
   | **× 标签重命名 × 活跃编辑器** | 重命名当前正打开文档内的 `#tag` 时，走 `XC-2026-001` 最小补丁保留编辑器光标与滚动位 | `TestRenameTag_PreservesActiveEditorCaret` |
   | **× `<step>` 嵌套与边界** | `<step>` 内写 `#tag` 与 `[[双链]]` 正常索引；`<step>` 置于 BOF/EOF 时大纲竖轨首尾不溢绘 | `TestOutlineAndTags_InsideStepAndBoundaries` |
   | **× Undo/Redo × 分屏联动** | 分屏左侧 A 增删 `[[B]]` 保存后，右侧 B 的反链同帧增减；重命名标签一键撤销还原所有未冲突文件 | `TestBacklinks_SplitPaneLiveSyncAndTagUndo` |
   | **× 4 视口极端宽度** | 300px 右抽屉与 402px 移动端下嵌套 4 级大纲与长反链摘录零水平溢出 | `TestRightDrawer_OutlineBacklinks4Viewports` |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算、配液算法或统计拟合（本组件为标签、大纲与反向链接知识网络）。
- **治理边界约束**：① 标签与反链提取严格排除代码块/色值（如 `#ffffff`），避免污染实验分类检索；② 遵守 `SCI-005.2` 冷静无噪音展示，重命名 `#tag` 走 `XC-2026-001` 最小补丁保留编辑器光标且尊重 `SCI-005.3` 封存文档只读边界。

---

## 5. 端到端同步与原子 Undo
- 编辑正文保存 → `VaultIndex.UpsertSource`（增量更新标签倒排 + 反向链接边）→ 广播 `OnIndexUpdated(changedRels)` → 所有打开的分屏/右抽屉/标签云按需刷新。
- 文件重命名/移动由 [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) 原子重写引用方 `[[...]]` 与相对路径并触发 `VaultIndex` 增量刷新，确保零断链残留。

---

## 6. 分阶段里程碑
- **M1（词法与倒排内核）**：实现 `ExtractInlineTags`（含 Fuzz）、`VaultIndex` O(1) 反向邻接图与 `LinkRef` 行号/摘录、`AllTagStats` 与 `PreviewRenameTag`/`CommitRenameTag`。
- **M2（右抽屉大纲升级与反链联动）**：移除 `renderDrawerOutline` 每帧重解析，补齐纯笔记文案、Scroll-Spy 双向定位、反链语境跳转与分屏实时刷新。
- **M3（渐进式标签聚合与补全 UI）**：左栏折叠标签聚合树、正文 `#` 拼音补全浮窗、重命名确认模态框与批量撤销闭环。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`FuzzExtractInlineTags`（10 万次零 panic 且代码块/色值/URL 0 误报）+ 6 项组合矩阵单测 + `BenchmarkVaultIndexBacklinks1000` `< 0.05ms`。
- [ ] **L1 静态门禁**：`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：4 视口 × 4 主题下核查左栏折叠标签树、右抽屉大纲（纯笔记 vs 实验混合）及带语境摘录的反向链接列表 `@2x` 截图。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① 仅索引 YAML 标签漏正文 `#tag`；② 缺标签聚合与全局重命名；③ 反链 O(N) 扫描且无行号/摘录；④ 大纲每帧重解析且纯笔记错标“步骤大纲” | `vault/index.go:718` 未扫正文、`vault/index.go:2271` 缺反向邻接表、`right_drawer.go:1469` 渲染体调用 `CachedParseDocumentOutline` | 清扫文件树快筛、`Ctrl+O`、`FE-2026-004`、`file_preview.go` 反链展示 | 待落 `FuzzExtractInlineTags`、`TestBacklinks_*`、`TestOutline_*` | 本 RFC 立项并双向互链 `FS-2026-018` / `FE-2026-004` / `XC-2026-001` |
