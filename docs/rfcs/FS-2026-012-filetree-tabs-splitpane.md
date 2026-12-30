# [FS-2026-012] 课题优先文件树、自定义可嵌套 `data/` 目录、多标签页与分屏双向同步

- **状态**：`Partially Implemented (W2 Seal Guard + W3 Folder/File Nous Handoff L1 Verified) · M2 Pending`（Wave 2 已落文件树封存锁标与禁用重命名/删除/拖拽；Wave 3 已将文件+目录统一接入 `XC-2026-009` `BuildNousAssetHandoff` 并支撑自定义 `data/`；同文档双分屏实时同步、`fsnotify` 与 D-012-1..4 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{file_tree.go, file_tree_filter.go, tabs.go, shell.go}`
  - `AsterLab/prototypes/mygo-run/internal/vault/{vault.go, watcher.go, watch_ingest.go, events.go, local_state.go}`
  - `AsterLab/prototypes/mygo-run/{vault_host.go, experiment_page.go}`
- **关联活 RFC 与横切协议（双向互链，禁止两头重复定义）**：
  - **资产路径规范、自定义 `data/` 语义、哈希归档与跨块引用重写**：底层协议唯一收敛于 [XC-2026-008 全库科研资产路径与引用重写统一协议](XC-2026-008-asset-path-and-media-archive.md)
  - **右键「发给 AsterNous 分析」**：底层移交契约唯一收敛于 [XC-2026-009 全表面右键「发给 AsterNous 分析」移交契约](XC-2026-009-send-to-nous-asset-handoff.md)
  - **外部写回/分屏最小字节补丁与 Undo 仲裁**：底层同步协议唯一收敛于 [XC-2026-001 外部写回最小字节补丁与 Undo](XC-2026-001-surgical-md-patch-and-undo.md)
  - **关联表面**：[FS-2026-011 主页仪表盘](FS-2026-011-home-dashboard.md)、[FE-2026-013 全局图库与灯箱](FE-2026-013-gallery-and-lightbox.md)、[FS-2026-014 CSV/数据预览](FS-2026-014-csv-preview-and-nous-handoff.md)
- **对标标杆**：Obsidian Workspace（单栏极简文件树 + 多格式混排 + 递归任意分屏 + 同文档双分屏实时同步 + 无损重命名改链）+ ArcMD / VS Code（树内拼音/后缀/标签瞬筛、拖拽分屏落点遮罩、标签溢出下拉）

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "文件树封存锁标与右键发给 AsterNous 已过 L1；待 M2 补齐双分屏实时同步与 fsnotify 监听。"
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
  - id: "D-012-2"
    question: "文件树 VaultWatcher 监听升级方案？"
    options:
      - "推荐：桌面原生 fsnotify + 轮询兜底 + 移动前后台扫描"
      - "维持纯定时轮询"
  - id: "D-012-3"
    question: "同文档左右双分屏同时打开的编辑同步策略？"
    options:
      - "推荐：共享文档模型 + 零丢焦 Surgical Patch 实时同步"
      - "右分屏锁定只读"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` W2+W3 部分落地 | **已做（Wave 2+3）**：文件树封存锁标与禁用重命名/删除/拖拽（`XC-2026-012`）；文件与文件夹（含自定义 `data/`）统一右键「发给 AsterNous 分析」走 `XC-2026-009` `BuildNousAssetHandoff`。**待做（M2）**：同文档双分屏实时同步、`fsnotify` 热监听、自定义 `data/` UI 配置与 D-012-1..4 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 9 项真代码缺口（自定义 `data/` 零 UI 入口、重命名丢配置且砸毁滚动/撤销栈、双分屏不同步、`VaultWatcher` 轮询、长树无虚拟化） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 局部已通过 | `internal/shell/csv_lightbox_w3_test.go`（`TestFileTree_FolderAndFileUnifiedNousHandoffWithSealGuard`）+ `internal/assets/asset_archive_w3_test.go` `-race` 全绿；*待 M2 补 `TestTree_*` / `TestSplit_*` / `TestWatcher_*` 用例* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 × 深嵌套课题树 / 左右+上下分屏 / 溢出标签 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **自定义可嵌套 `data/` 目录** | `vault.go:439-543` 已完整实现 `DefaultDataDirName()`、`DataDirNameForProject(proj)`、`SetProjectDataDir(proj, name)`、`IsProjectDataDir(dirRel)` 与 `config.json` 持久化；`file_tree.go:1150` 给 `node.IsDataDir` 显示 `Database` 图标并默认折叠 | ① **零 UI 配置入口！**全仓检索 `SetProjectDataDir` 仅在单测中被调用，文件树课题右键菜单与设置页均**完全没有**「设置默认数据目录名 / 为此课题自定义数据目录 / 标记为课题数据目录」入口；② **重命名/移动课题或数据目录时漏迁移配置**：`vault.go:1488-1562` `Rename()`/`Move()` 完全未迁移 `v.Config.ProjectDataDirs` 与 `v.Config.FolderTemplates` 键，一改课题名自定义 `data/` 映射即断裂；③ `file_tree.go:571` 硬编码 `strings.EqualFold(node.Name, vault.DefaultDataDir)` 判断折叠，未按 `node.IsDataDir` 单一事实源。 | **P0** |
| **同文档分屏双向实时同步** | `shell.go:2066-2257` + `tabs.go:1483-1639` 已实现递归二叉树 `PaneNode` 左右/上下分屏、边缘拖拽落点高亮、标签中键关闭、溢出下拉；`experiment_page.go:1790` 为每个分屏标签分配独立 `a.liveViews[paneID+"|"+tabID+"|"+filePath]` | ① **同文档双分屏实时打字不同步！**`vault_host.go:1685-1698` `commitLiveProseEdit` 执行 `ld.ApplyLiveProseFast(nextSource)` 后**仅更新当前 `activeView.Doc = ld.Parsed`**，既不通知也不修补另一分屏绑定同一 `relPath` 的兄弟 `asterdoc.View`！② 当延迟防抖或结构化保存触发 `commitDocumentEdit` 后，另一分屏被迫触发整缓冲 `Buffer.Reset`，**直接破坏另一分屏的滚动位置、选区甚至抢走当前输入焦点**；③ 两分屏同时分别处于「设计态」与「执行态（Run）」或「源码态」查看同一 `.md` 时，缺少跨分屏写入锁/光标偏移重映射契约（需收敛至 `XC-2026-001`）。 | **P0** |
| **重命名 / 移动后全链路同步闭环** | `vault.go:1438-1563` 已实现 `Rename`/`Move` + `RewriteWikiAndRepeatLinks`（重写 `[[双链]]`、Markdown 相对链接、`vault://`、`repeat_of`）+ `rewritePinnedNotes` + `rewriteHomePinsPrefix` + `RewriteRunDesignPaths`；`vault_host.go:2740-2870` 同步 `MoveGalleryMeta` 与 `shell.SyncFileRename` | ① **砸毁打开文档的滚动与撤销栈**：`vault_host.go:2753-2760` 重命名文件时粗暴 `delete(a.liveViews, k)`，导致用户按 `F2` 重命名当前正在写的笔记后，编辑器瞬间滚回顶部且清空内存 Undo 栈！② **同步阻塞 UI 线程**：`events.go:614-627` 在 UI 线程同步全库 `ScanTree()` + 逐文件 `os.ReadFile`，千篇笔记重命名卡顿明显；③ **漏重写 ```` ```asterlab ```` 块内资产路径**（`image_compare`/`data_table`/`figure@1` 的 `source_file`/`image` 路径，详见 `XC-2026-008`）及 AsterNous 草稿中的 `vault://` 芯片（见 `XC-2026-009`）；④ **`shell.SyncFileRename`（`tabs.go:1862`）漏迁 4 处状态**：未迁移 `s.folderOpen` 折叠态、未清理/迁移 `s.csvPreviewLimit` / `s.csvPreviewCache` / `s.previewMetaByPath`，且重命名非 `.md` 文件（如 `.csv`）时标签标题未带新文件名更新；⑤ **无重命名/移动后的一键撤销 Toast**。 | **P0** |
| **文件热监听（External Hot-Watch）** | `watcher.go:15-276` 实现纯 Go `VaultWatcher`（400ms 轮询 + 120ms 防抖 + `SyncSnapshot` 抑制自写回声） | **本质是 400ms 全树 `filepath.WalkDir` 轮询而非真 OS 事件监听（`fsnotify`）**！在含数千张显微镜/WB 原图与嵌套 `data/` 的大库中，每秒 2.5 次全树遍历 `Stat` 造成持续 CPU/I/O 占用与笔记本掉电；外部修改当前正打开且有未保存编辑的 `.md` 时，缺少克制冲突处理（静默覆写或直接丢弃外部更新）。 | **P1** |
| **多格式文件树体验与扩展性** | `file_tree.go:499-1665` + `file_tree_filter.go:86-275` 已实现单栏课题优先树、顶部「置顶 / 常用」、拼音/首字母/`#tag`/`ext:csv`/`!排除` 实时快筛（保持 IME 不丢焦）、`F2` 仅选主干不选后缀、拖拽移动防自循环、严格隐藏 `.asterlab`/`.sync-conflict-*`/`.asterphoto.json` | ① **右键「移动至」子菜单（`file_tree.go:1621`）把全部 `VaultFolders` 平铺为无搜索长列表**，嵌套深或 >30 个课题时溢出屏幕；② **缺少文件夹拖拽落点自动展开**（拖文件悬停在折叠的课题目录上 600ms 不会自动展开以放入子目录 `data/Fig1/`）；③ **大库节点树未做懒挂载/虚拟滚动**：展开 500+ 文件时全量构建所有行节点；④ **树内不支持多选批量移动/删除/发给 AsterNous**；⑤ 文件树底部缺少回收站快捷入口（删完文件后用户不知道去哪恢复）。 | **P1** |
| **标签页交互细节与持久化** | `shell.go:2424-2750` + `tabs.go:2103-2135` 已实现统一标题栏单行融合（单分屏）、`TabOverflowThreshold = 5` 下拉、中键关闭、固定标签、拖拽换序与 `.asterlab/workspace.json` 持久化 | ① **同文件不可控重复开页**：从文件树点击已打开文件在当前分屏聚焦复用，但在「左分屏已打开 A，激活右分屏再点 A」时会在右分屏再开一份（合理），但标签栏**无视觉标记提示该文件在另一分屏也已打开**；② **标签拖拽跨分屏排序不连续**：`shell.go:2656` `pill.OnDrop` 仅处理 `dragged.PaneID == pane.ID` 同分屏换序，**把左分屏标签直接拖到右分屏标签栏插入指定位置无效**（只能拖到内容区中心末尾）；③ **未保存脏标记（Dirty Dot）缺失**；④ 分屏分隔线拖拽修改 `node.Ratio` 后未防抖写盘 `workspace.json`，重启易丢失分屏比例。 | **P2** |

### 1.2 待拍板设计决策（需用户确认）

> 以下 4 项涉及工作区核心心智与性能架构，已给出推荐方案，请用户在评审时拍板：

1. **【决策 D-012-1】自定义课题 `data/` 目录的配置方式与重命名联动策略**
   - **推荐方案（全局默认 + 按课题右键自定义 + 自动重命名联动，底层规则收敛于 `XC-2026-008`）**：
     - 设置中心「实验库」提供全局默认数据目录名（默认 `data`，可改为 `原始数据` 等）；
     - 文件树内任意非系统目录右键新增一项 **`设为本课题数据目录`**（若已是数据目录则显示 **`取消数据目录标记`**，在课题根文件夹右键显示 **`自定义数据目录名…`**）；
     - 当课题目录或已标记的数据目录被重命名/移动时，自动原子同步迁移 `config.json:projectDataDirs` 与 `folderTemplates`，并触发图库 (`FE-2026-013`) 增量重扫。
   - **备选方案**：仅保留设置页的全局默认 `dataDirName`，不暴露按单课题覆写的右键入口。
2. **【决策 D-012-2】`VaultWatcher` 升级方案：原生 `fsnotify` 还是分级自适应监听？**
   - **推荐方案（桌面端原生 `fsnotify` + 轮询兜底 + 移动端前后台切换扫描）**：
     - Windows / macOS / Linux 桌面端启用 OS 原生目录监听（`fsnotify` / 平台 watcher），结合 150ms 防抖与自写回声令牌（Self-Write Token）实现 **0 空转 CPU** 与 `< 200ms` 外部落盘热显现；
     - 遇到网络挂载盘 / watcher 句柄超限时自动平滑降级为自适应轮询（空闲降频至 2s–5s）；移动端（iOS/Android）仅在 App 回到前台或手动下拉时增量扫描。
   - **备选方案**：维持纯 stdlib 轮询，仅将间隔放宽至 1.5s 并跳过未变 `DirModTime` 子树。
3. **【决策 D-012-3】同文档在左右两分屏同时打开时的编辑同步模式**
   - **推荐方案（实时共享文档模型 + 零丢焦 Surgical Patch，对齐 `XC-2026-001`）**：
     - 同一 `relPath` 的全部 `asterdoc.View` 共享同一份 `*vault.LiveDocument` 与版本序列号；
     - 左分屏打字时，右分屏（无论是设计态、执行态还是源码态）在 `<= 16ms` 内通过 `XC-2026-001` 最小字节范围补丁同步更新文本与内嵌组件，**严格保持右分屏自身的滚动偏移、折叠态与选区，且绝对禁止右分屏反向抢焦点**；
     - 仅当两分屏中恰好都在输入（极罕见快速交替）时按 `FocusedPaneID` 为权威写者，单步 `Ctrl+Z` 共享同一文档撤销时间线。
   - **备选方案**：允许分屏打开同一文档，但强制非焦点分屏以只读实时镜像渲染（需点击「在此分屏编辑」切换写权）。
4. **【决策 D-012-4】重命名/移动后涉及大量文件（如重写 > 50 篇 `.md` 链接）时的反馈与撤销策略**
   - **推荐方案（后台协程重写 + `>300ms` 克制进度提示 + 完整引用计数汇总）**：
     - 磁盘 `os.Rename` 与当前打开标签/树节点立即就地迁移（保持打开编辑器滚动位与 Undo 栈不丢失）；
     - 跨库链接重写（`XC-2026-008`）在后台协程扫描并原子落盘，完成后 `c.Post` 弹单行轻提示：`已重命名并更新 12 处引用`（若为外部未打开文件全部无痕落盘；若命中其他已打开标签则走 `XC-2026-001` 最小补丁更新）。
   - **备选方案**：保持同步阻塞完成全部重写后再刷新界面，仅对 > 500 篇库切后台。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **单栏课题优先、多格式原位共生**：严格遵循单栏文件树（绝不做双栏挤压正文），一个课题目录下同时清晰呈现 `.md` 实验笔记、自定义可嵌套 `data/`（含 `Fig1/`、`WB/` 等任意层级）、`.csv`/`.tsv`、图片与 `.pdf`，且系统内部目录（`.asterlab/`、`.asterphoto.json`、`.sync-conflict-*`）100% 隐身。
2. **丝滑极速筛选与键盘可达**：支持中文全拼/首字母/混合拼音、`#tag`、`ext:csv`、`!排除` 组合瞬筛且中文 IME 组合期零丢焦；支持 `↑/↓/Enter/F2/Del` 全键盘文件树操作。
3. **Obsidian 级多标签与任意递归分屏**：支持左右/上下无限合理分屏、标签跨分屏拖拽插入、文件从树拖入内容区四边直接分屏、同文档双分屏实时零抢焦双向同步，以及重启后无损恢复工作区布局。
4. **引用感知的重命名/移动闭环**：改名或拖拽移动任意文件、课题目录或嵌套 `data/` 子目录后，全库双链、相对路径、科学块引用、打开标签页、分屏、导航历史、置顶、主页快捷入口、图库元数据与 Run 记录全部自动无损同步，**不丢光标、不丢滚动位、不丢 Undo 栈**。

### 明确不做（Non-Goals）
- 不做双栏文件浏览器（Folder Pane + Note List Pane），严禁挤压正文编辑区宽度。
- 不在文件树上给同步冲突文件贴红色角标或暴露 `.sync-conflict-*` 碎片文件（冲突一律交由同步冲突模态面板处理，见 `DESIGN_SYSTEM.md` §5）。
- 不把资产路径规范与 `vault://` 移交规则在本文件重复定义（分别收敛于 [XC-2026-008](XC-2026-008-asset-path-and-media-archive.md) 与 [XC-2026-009](XC-2026-009-send-to-nous-asset-handoff.md)）。

---

## 3. 外环：面包板业务流（6 步闭环）+ 权威落盘契约

### 3.1 六步业务回路（Places → Affordances → Connections）

| 闭环阶段 | 触点 / 界面位置（Places & Affordances） | 契约行为与连接（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | 左轨 `40px` Ribbon + 左侧悬浮圆角岛「实验库」；顶部工具栏（新建笔记/新建课题/刷新/全折全展）+ 单行快筛框 + 置顶区 + 多格式树 + 底部 Vault 切换条；主工作区多标签栏与分屏分隔线 | 触发 `F2` 行内重命名时暂停树内单键导航；打开右键菜单/新建目录弹窗时自动抑制拖拽落点高亮；`Ctrl+B` 折叠/展开左栏 |
| **2. 前置防呆** | 重命名预选仅选中文件名主干（保护 `.md`/`.csv` 后缀）；拖拽 `canDropVaultItem` 硬阻断「拖进自身 / 拖进自己子目录 / 拖到原父目录」；系统目录（`templates/`、`assets/`）禁重命名与删除；删除文件夹弹二次确认（移入 `.asterlab/trash/`）；已封存文档重命名/移动提示保留审计哈希链 | AI 或内部创建文件前必须 `os.Stat` 防静默覆写；拖拽悬停折叠目录 `600ms` 自动展开方便放入嵌套 `data/Fig1/` |
| **3. 过程反馈** | 树内拖拽高亮目标文件夹 `1px tok.Accent` 边框；拖文件/标签到工作区边缘渲染 4 边 + 中心半透明分屏落点遮罩；重命名重写 `>300ms` 展示克制状态栏进度并可等待完成 | 筛选框输入中文拼音/IME 期间严格走响应式 `filterSig`（禁 `s.Invalidate()` 销毁输入框）；分屏拖分隔线 60fps 跟手 |
| **4. 终态收敛** | ① 磁盘原子重命名/移动；② 按 [XC-2026-008](XC-2026-008-asset-path-and-media-archive.md) 重写全库引用 + 迁移 `ProjectDataDirs`/`FolderTemplates`/`PinnedNotes`/`HomePins`/`gallery_meta.json`/`runs`；③ 就地迁移 `a.liveViews` 键与 `PaneNode` 标签路径（不销毁编辑器状态）；④ 持久化 `.asterlab/workspace.json` | 同文档双分屏修改走 [XC-2026-001](XC-2026-001-surgical-md-patch-and-undo.md) 最小字节补丁同步，绝不丢焦或丢失未落盘字符 |
| **5. ERP 可恢复错误** | 目标同名冲突 / OS 权限占用（如 Excel 正锁住 `.csv`）/ 非法文件名字符（`\/:*?"<>|`） | 立即中止操作、原文件 100% 原地无损、行内重命名保持编辑态或右上角单行中文提示具体原因（零 Go 英文 `rename ... access is denied` 原始报错） |
| **6. 跨表面同步** | 文件树 ↔ 标签栏/分屏/后退前进历史 ↔ 主页 (`FS-2026-011`) ↔ 图库 (`FE-2026-013`) ↔ CSV 预览 (`FS-2026-014`) ↔ 主日历 (`FS-2026-007`) ↔ 全局检索 (`FS-2026-018`) ↔ AsterNous (`XC-2026-009`) | 外部编辑器/仪器脚本写入 Vault 目录 → `VaultWatcher` 经 150ms 防抖推送事件至 UI 主线程，新文件自动现身树中且若为正打开的 `.md` 则触发无冲突热重载或冲突解决模态框 |

### 3.2 工作区操作 ⇄ 磁盘与状态同步权威表（8 列）

| # | 操作 | 写回目标位置 | 写入前示例 | 写入后标准状态 | 兼容性与向后兜底 | Undo 粒度 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | `F2` 重命名笔记或目录 | 磁盘 `os.Rename` + `.md` `title` + 全库引用 (`XC-2026-008`) + `config.json` + `local_state.json` + `workspace.json` | `ProjA/old.md` | `ProjA/new.md`（打开标签/分屏/历史/`liveViews` 键无缝迁移，滚动位保留） | 保留原后缀；重命名课题时同步迁 `ProjectDataDirs` 与 `FolderTemplates` | Toast `[撤销]` 一键改回（含引用） | `TestTree_RenamePreservesEditorScrollAndMigratesConfig` |
| 2 | 拖拽/右键移动文件或嵌套 `data/` | 磁盘 `os.Rename` + 全库相对链接/双链/块引用 (`XC-2026-008`) + `gallery_meta.json` | `ProjA/data/Fig1/a.png` | `ProjB/data/Fig1/a.png` | 禁移入自身子目录；目标同名 `.md` 自动去重后缀，非 `.md` 明确提示防覆盖 | Toast `[撤销]` 移回原位 | `TestTree_MoveNestedDataRewritesAllRefs` |
| 3 | 自定义课题 `data/` 目录 | `.asterlab/config.json` (`dataDirName` / `projectDataDirs`) | 默认 `"data"` | `projectDataDirs["ProjA"] = "原始数据"` | 继承顶层课题配置；图库与树图标即时切换 `Database` | 可一键还原默认 `data` | `TestTree_CustomDataDirUIAndGallerySync` |
| 4 | 同文档左右/上下分屏编辑 | 共享 `*vault.LiveDocument` + `.md` 磁盘原子落盘 | 左/右分屏同开 `exp.md` | 左分屏键入 → 右分屏 `<=16ms` 最小补丁刷新，右分屏不抢焦/不跳滚动 | 支持左设计 + 右执行/右源码跨模式同步 | 共享文档 `Ctrl+Z` 撤销栈 | `TestSplit_SameDocBidirectionalSyncNoFocusSteal` |
| 5 | 拖拽标签跨分屏插序 / 边缘分屏 | 内存 `RootPane` 二叉树 + `.asterlab/workspace.json` | 左 Pane `[Home, A, B]` | 右 Pane `[B, C]`（空 Pane 自动折叠，单分屏自动融入标题栏） | 单例 Tab（主页/日历/图库/储藏室）跨分屏时移动而非克隆 | 可拖回或关闭 | `TestTabs_CrossPaneDragInsertAndCollapse` |
| 6 | 删除文件/目录至回收站 | `.asterlab/trash/<stamp>_<name>` + `trash_meta.json` + 关闭对应打开标签 | `ProjA/exp.md` | 移入回收站，关闭所有指向该路径的标签并清理历史 | 文件夹删除必须弹确认框；不直接物理永久删除 | 回收站一键还原原路径 | `TestTree_SoftDeleteClosesTabsAndRestores` |
| 7 | 外部工具写入新 `.csv`/图片/`.md` | 外部磁盘写入 → `VaultWatcher` 增量入库 | 仪器导出 `ProjA/data/plate.csv` | `< 300ms` 自动出现在树中与图库中，不重置当前树折叠态与筛选词 | 若正打开文件被外部修改且本机无脏改则热重载；本机有脏改弹克制冲突模态框 | — | `TestWatcher_ExternalCreateHotAppearsPreservesState` |
| 8 | 重启恢复工作区布局 | `.asterlab/workspace.json` | 多分屏 + 比例 + 侧栏态 | `RestorePersistState` 修复坏 ID/已删文件标签并还原比例与激活分屏 | 自动降级处理外部已删除文件的孤儿标签 | — | `TestWorkspace_RestoreSplitRatioAndPruneMissing` |

---

## 4. 中环内核与前端八维完备契约

### 4.1 核心 Go 契约与性能预算

```go
// 1. LiveView 就地迁移（替代粗暴 delete(a.liveViews, k)）
// 保持打开文档的 ScrollY、Selection、折叠态与内存 Undo 栈在 F2 重命名/移动后 100% 存活。
func (a *app) remapLiveViewKeys(oldRel, newRel string)

// 2. 同文档多分屏实时广播（收敛于 XC-2026-001）
// commitLiveProseEdit 在更新 activeView 后，立即向所有 relPath 相同的兄弟 LiveView 推送最小范围补丁。
func (a *app) broadcastLiveDocPatch(relPath string, originView *asterdoc.View, patch SurgicalTextPatch)

// 3. Shell 级路径迁移完整清单（扩展 tabs.go:SyncFileRename）
// 同步迁移：RootPane Tabs（含非 .md 文件名更新）、History、CurrentDocRelPath、SelectedTreePath、
// folderOpen、csvPreviewLimit/csvPreviewCache、previewMetaByPath。
func (s *Shell) SyncFileRename(oldRel, newRel, newTitle string)
```

- **性能预算**：
  - 5,000 文件 Vault：文件树快筛响应 `< 10 ms`（`PreparedFuzzyText` 预缓存）；
  - 展开 500 节点：仅渲染视口可视行 + 上下各 15 行缓冲（虚拟化后首帧 `< 6 ms`）；
  - `VaultWatcher` 空闲态 CPU 占用 `< 0.2%`（桌面端 OS 原生事件监听，杜绝 400ms 全树轮询）。

### 4.2 前端八维完备契约

1. **① 数据与 `5+N` 有限状态机**：
   - 树状态：`Normal` / `Filtering(query)` / `FilterEmpty("未找到匹配文件")` / `VaultEmpty("暂无实验文件" + 新建)` / `InlineRenaming(relPath)` / `Dragging(payload)` / `ExternalSyncing`；
   - 分屏状态：`SinglePane(标题栏融合)` / `MultiPane(独立子标签栏 + 焦点高亮边)` / `DragSplitPreview(top|bottom|left|right|center)`；
   - 过期后台重写回调按 `vaultEpoch` 校验，切库后自动丢弃旧库回调。
2. **② 交互、焦点、键盘与中文 IME**：
   - 快筛输入框（`tree-filter-input`）与 `F2` 行内重命名输入框（`rename-<rel>`）严守 `tb.Composing()` 守卫（IME 组合期 `Enter`/`Esc` 仅交输入法，不提交/不取消重命名）；
   - `F2` 重命名自动全选主干（不含 `.md`/`.csv` 后缀），`Esc` 取消并还原焦点至原树行；
   - 点击任意非聚焦分屏立即切换 `ActivePaneID` 并同步右抽屉大纲/关联与左树高亮；
   - 快捷键完备：`Ctrl+B` 切换左栏、`Ctrl+W` 关闭当前标签、`Ctrl+\` 向右分屏、`Alt+←/→` 后退前进、`Ctrl+Tab` 切标签。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - 文件树遵循 `12px`（`tok.TextData`）精密标尺 + 单色安静图标 + `16px` 缩进导轨（深层嵌套 `>6` 级时最小保留文件名 `96px` 可读宽度并启用平滑省略 + 完整路径 Tooltip）；
   - 标签栏严格单行不折行，支持横向滚动 + 左右边缘羽化（`ApplyEdgeFadeX`），`>5` 标签自动显现溢出下拉箭头；
   - 分屏最小宽/高硬下限 `216px`（`Spacing48 * 4.5`），视口缩小导致总宽不足时自动按比例收敛并拒绝新建超出下限的冗余分屏；
   - 移动端（`402×874`）：文件树以左滑抽屉呈现、全屏单栈模式禁用桌面分屏、行高 `>= 48dp`。
4. **④ 错误恢复与单步原子 Undo**：
   - 重命名/移动遇到目标占用或权限错误：原文件零损坏、展示明确中文提示；
   - 软删除入 `.asterlab/trash/`，在文件树底部 Vault 栏旁或菜单提供「回收站」入口一键还原。
5. **⑤ 文案与权威词汇红线**：
   - 系统目录汉化：`templates` → `实验模板`、`assets` → `图片与附件`；自定义 `data/` 保持用户命名配 `Database` 图标；
   - 全树与标签提示词零 `.asterml`/`AsterML` 遗留词；右键 AI 入口严格统一为「发给 AsterNous 分析」（见 `XC-2026-009`）。
6. **⑥ 单真源、接口契约与生命周期**：
   - 目录展开态 `folderOpen` 持久化至 `.asterlab/local_state.json`，切换 Vault 时由 `ResetWorkspaceForVault()` 彻底清空防串库；
   - `VaultWatcher.Stop()` 在切换 Vault 与退出应用时严格等待后台协程排空（零回调泄漏）。
7. **⑦ 横向兄弟组件清扫（Horizontal Sibling Sweep）**：

| 兄弟表面 / 文件 | 共用模式 | 清扫对齐点 |
|---|---|---|
| `internal/shell/search_modal.go` (`Ctrl+O`) | 拼音/后缀/标签快筛算法 | 与 `file_tree_filter.go` 共用同一 `PreparedFuzzyText` 与 `ParseSearchQuery` 评分核心 |
| `internal/shell/home.go` | 置顶项目、课题卡片、失效 Pin 检测 | 重命名/删除后同步更新 `HomePins` 与课题列表 |
| `sci_camera_view.go` + `gallery_store.go` | 自定义 `data/` 识别与重命名元数据迁移 | 统一消费 `XC-2026-008` 目录语义与 `MoveGalleryMeta` |
| `internal/shell/file_preview.go` | 重命名/外部修改后缓存失效 | `SyncFileRename` 与 `VaultWatcher` 同步更新/失效 `csvPreviewCache` |

8. **⑧ 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 插入/创建路径** | 在选中课题或嵌套 `data/` 内点击新建笔记，笔记落于所属课题而非塞进 `data/`；外部/Agent 创建前 `os.Stat` 防覆写 | `TestTree_NewNoteFromDataSubdirTargetsProjectRoot` |
| **× 拖拽移动与分屏落点** | 文件从树拖入另一课题移动、拖入内容区四边分屏、标签跨分屏拖入指定索引，0 死循环、0 空分屏残留 | `TestWorkspace_DragDropTreeAndCrossPaneTab` |
| **× 同文档双分屏 × IME × 内嵌表单** | 左分屏中文 IME 输入或改科学组件参数，右分屏同文档实时更新且不抢左分屏焦点、不打断 IME、不重置右分屏滚动位 | `TestSplit_SameDocIMEAndSciBlockSync` |
| **× 深层嵌套 `data/` 与重命名** | 重命名含 `data/Fig1/wb.png` 的课题目录，同步迁移 `ProjectDataDirs`、重写 `.md` 图片/双链/块路径、更新 `gallery_meta.json` 与打开标签 | `TestTree_RenameProjectWithNestedDataFullClosure` |
| **× Undo/Redo & 外部热改冲突** | `F2` 重命名当前打开文档后按 `Ctrl+Z` 仍可撤销重命名前的正文编辑；外部修改正打开脏文档时弹出冲突解决模态框不静默丢数据 | `TestTree_RenameKeepsEditorUndoAndExternalConflict` |
| **× 4 视口极端宽度** | `3.2K / 1440 / 960 / 402` 下 20 个标签页溢出下拉正常、双分屏不低于 `216px` 下限、深嵌套树不溢出左栏 | `TestWorkspace_DefensiveLayout4Viewports` |

---

### 4.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：文件树/多标签/分屏本身**不承担科学数值计算**；其核心科学职责是保护原始实验资产（`data/`）与已封存记录（Sealed）免遭误改/误删，并确保重命名与双分屏编辑不丢实验记录。

| 约束维度 | 引用公理 | 内核 / 界面契约 |
|---|---|---|
| 已封存与原始资产只读保护 | `SCI-004.1`, `SCI-005.3` | 已封存（Sealed）实验显示锁标并禁用重命名/删除/拖拽；`data/` 原始数据目录默认折叠防误改，系统目录（`.asterlab/`、`.sync-conflict-*`）严格隐身 |
| 重命名与分屏零静默丢失 | `SCI-002.5` | 重命名/移动必须迁移 `ProjectDataDirs`/`gallery_meta.json`/引用路径与 `liveViews`（保留滚动位与 Undo 栈）；同文档双分屏走 `XC-2026-001` 最小补丁，严禁 `Buffer.Reset` 覆写另一侧输入 |
| 洁净科研命名与克制表达 | `SCI-005.2` | 树内与标签栏不暴露 `.asterml`/内部冲突碎片文件；错误提示转译为中文并说明原文件安全 |

- **验证场景**：重命名含 `data/Fig1/wb.png` 的课题目录后，实验笔记图片路径、`gallery_meta.json` 标注与 `ProjectDataDirs` 全部无损同步；封存实验在文件树与右键菜单内无法被删改。

---

## 5. 分阶段里程碑

- **M1（正确性止血）**：修复同文档双分屏实时同步（接入 `XC-2026-001`）、重命名保留 `liveViews` 滚动与撤销栈、迁移 `ProjectDataDirs`/`FolderTemplates`/`folderOpen`/`csvPreviewCache`。
- **M2（自定义 `data/` 与原生热监听）**：补齐自定义 `data/` 右键与设置 UI、接入桌面端原生 `fsnotify` 热监听 + 外部修改冲突保护、补齐跨分屏标签精准插序与拖拽悬停自动展开文件夹。
- **M3（大库性能与多视口验真）**：落地文件树虚拟化滚动、「移动至」可搜索浮层、回收站入口与 4 视口 × 4 主题 `@2x` 像素审验。

---

## 6. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 单测与竞态**：`go test -race ./internal/vault ./internal/shell` 全套（含上述六轴矩阵用例 + 5,000 文件快筛 Benchmark）。
- [ ] **L1 静态与帧一致**：`check_ui_hygiene.py`（0 违规）、`check_mygo_vet.py`（0 违规）、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：4 视口 × 4 主题下嵌套 `data/` 文件树、双分屏同文档对照、溢出标签栏与拖拽分屏遮罩 `@2x` 审验。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | ① `SetProjectDataDir` 无 UI 且重命名漏迁 `ProjectDataDirs`/`FolderTemplates`；② 同文档双分屏打字不同步；③ 重命名粗暴 `delete(a.liveViews)` 丢滚动位与撤销栈；④ `VaultWatcher` 为 400ms 全树轮询；⑤ `pill.OnDrop` 不支持跨分屏插序 | `vault.go:496,1488`、`vault_host.go:1685,2753`、`watcher.go:96`、`shell.go:2656` | 同步收敛资产路径至 `XC-2026-008`、AI 移交至 `XC-2026-009`、补丁同步至 `XC-2026-001` | 待落 `TestTree_*` / `TestSplit_*` / `TestWorkspace_*` | 立项本活 RFC `FS-2026-012` 并拆出 `XC-2026-008` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 文件夹+文件统一 Nous 移交落地**：`internal/shell/file_tree.go` 将文件夹与叶子文件统一接入 `XC-2026-009` `BuildNousAssetHandoff`（保留 W2 封存删除/重命名硬守卫），与 `internal/assets/archive.go` 自定义 `data/` 归一化对齐 | — | `internal/shell/file_tree.go` / `internal/nousadapter/asset_handoff.go` | `TestFileTree_FolderAndFileUnifiedNousHandoffWithSealGuard` | 标为 `Partially Implemented (W2 Seal Guard + W3 Folder/File Nous Handoff L1 Verified) · M2 Pending` |
