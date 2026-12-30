# [FS-2026-014] CSV / 结构化数据只读预览、大表性能、数值对齐与右键「发给 AsterNous 分析」

- **状态**：`Partially Implemented (W3 256KB Streaming CSV & Honest TSV L1 Verified) · M2 Pending`（Wave 3 已落地 `CSVPreviewMaxStreamBytes` 256 KiB 流式预览、`MaxCSVPreviewCols = 60` 列守卫、UTF-8/UTF-16 BOM 与 `;` 分隔自动探测、增强数值右对齐及诚实截断文案/TSV 复制标签（`D-014-1`、`D-014-3`）；GB18030/前导信息与 `.xlsx` 预览 `D-014-2/4` 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/file_preview.go`（`LoadFilePreviewWithLimit` / `parseTabularPreview` / `renderCSVPreviewSurface` / `renderHeavyFileMetadataCard` / 列宽与数值对齐）
  - `AsterLab/prototypes/mygo-run/internal/shell/asternous.go`（`SendFileToNous` / `activeEditableNoteRelPath` / `ErrNousInsertReadOnlyTarget`）
  - `AsterLab/prototypes/mygo-run/vault_host.go`（`OnSendFileToNous` / 预览缓存与打开路由）
- **关联活 RFC 与横切协议（双向互链，禁止两头重复定义）**：
  - **右键「发给 AsterNous 分析」与 `vault://` 移交、幂等芯片与只读防回写**：底层协议唯一收敛于 [XC-2026-009 全表面右键「发给 AsterNous 分析」移交契约](XC-2026-009-send-to-nous-asset-handoff.md)
  - **资产路径、自定义 `data/` 与重命名同步**：底层规则唯一收敛于 [XC-2026-008 全库科研资产路径与引用重写统一协议](XC-2026-008-asset-path-and-media-archive.md)
  - **关联表面**：[FS-2026-012 文件树与标签预览路由](FS-2026-012-filetree-tabs-splitpane.md)、[FS-2026-005D 文档内嵌 `data_table`（仅存原始数据边界）](FS-2026-005D-sciblocks-curves-data.md)、[FS-2026-023 AsterNous 智能体界面](FS-2026-023-asternous-agent-surface.md)
- **对标标杆**：macOS QuickLook / VS Code Rainbow CSV（零膨胀极速只读、千行万行零卡顿、清晰数值右对齐 + `tnum`）+ Obsidian（多格式原位无缝预览、不越界膨胀为电子表格编辑器、AI 动作安静收敛右键菜单）

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "256 KiB 流式 CSV 只读预览已通过 Windows 实机像素验收（od450_readout.csv 右对齐与 UTF-8 无截断）；待 M2 补齐 GB18030 与 .xlsx 预览。"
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
  - id: "D-014-2"
    question: "CSV 编码与分隔符自动探测范围？"
    options:
      - "推荐：支持 UTF-8/UTF-16/GB18030，且无逗号有分号时自动切分号"
      - "仅支持 UTF-8 与逗号"
  - id: "D-014-4"
    question: ".xlsx 工作簿只读预览深度？"
    options:
      - "推荐：极轻只读前 50 行 + Sheet 切换胶囊"
      - "暂不预览 .xlsx，仅跳转外部打开"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯只读边界闭环** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：`internal/shell/file_preview.go` 限制流式读取 `CSVPreviewMaxStreamBytes`（256 KiB，截断丢弃残缺尾行）+ `MaxCSVPreviewCols = 60`、`UTF-8`/`UTF-16LE`/`UTF-16BE` BOM 解码与 `;` 分隔探测、增强数值识别（`< 0.001`、`12.5 µM`、`37.0 °C`、科学计数法、`±`、比例）、诚实截断元数据与 TSV 复制文案（`D-014-1`、`D-014-3`）+ 右键接 `XC-2026-009`。**待做（M2）**：GB18030/前导行探测与 `.xlsx` 只读预览（`D-014-2/4`） | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 8 项真代码缺口（256 KiB 流式护栏、60 列上限、UTF-16/分号探测、增强数值与诚实 TSV 文案已修；GB18030、仪器前导行、行虚拟化与 `.xlsx` 待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 核心已通过 | `internal/shell/csv_lightbox_w3_test.go`（`TestCSVPreview_256KBStreamingLargeFile` / `TestCSVPreview_UTF16SemicolonAndWideColGuard`）+ `TestWorkerF2CSV` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 × 宽表（30 列）+ 窄表 + 重格式 PDF/XLSX 卡 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **大表流式解析与主线程非阻塞** | `file_preview.go:28, 119-233, 422-459` 已实现默认前 50 行截断、底部 `加载更多 (+100 行)` / `重置 50 行`、以及基于 `size+modTime` 的 `csvPreviewCache` | ① **致命 UI 主线程阻塞！**`parseTabularPreview`（`L192-221`）虽只保留前 `maxRows` 行切片，但**依然在 UI 渲染主线程内同步 `r.Read()` 跑完全部文件**以统计精确 `TotalRows`！打开一份 50MB / 300,000 行流式细胞或 RNA-seq 计数表直接冻死整个桌面窗口 `3–8 秒`！② **`resolveCSVPreviewData`（`L442`）在 `renderCSVPreviewSurface` 渲染体内直接同步调用磁盘 I/O `LoadFilePreviewWithLimit`**，且未对超大列数（如 2,000 列单细胞矩阵）做列宽/渲染列数上限保护，打开宽矩阵瞬间 OOM 或卡死。 | **P0** |
| **编码与科研仪器 CSV/TSV 兼容性** | `file_preview.go:175-187, 204-226` 已支持剥离 UTF-8 BOM、`LazyQuotes = true`、`FieldsPerRecord = -1` 与 UTF-8 合法性检测 | ① **中文 Windows Excel / Bio-Rad / Thermo 仪器高频导出的 `GB18030/GBK` 与 `UTF-16LE`（含 BOM）直接乱码！**代码检测到 `!utf8.ValidString` 后仅把状态栏标成 `"本地编码"`，然后把原始非 UTF-8 字节直接塞进表格渲染；② **欧洲仪器（如 Eppendorf / Zeiss / Leica）导出的分号 `;` 分隔 `.csv` 全部塌成 1 列**（`L152` 硬编码 `delim := ','`）；③ **仪器前导说明行（Preamble）**：酶标仪/qPCR（QuantStudio / BioTek）前 5–15 行常为 `Instrument, Date, Temperature...` 元信息，当前强行把第 1 行当表头导致其余数据列全部被命名为 `列 2`、`列 3`。 | **P0** |
| **大表渲染虚拟化与固定首列** | `file_preview.go:533-783` 已实现双轴原生滚动条（`ScrollBoth`）、吸顶表头（`Position(Sticky)`）、左右边缘真实溢出渐隐遮罩（`csvPreviewFadeVisibility`）与固定底栏 | ① **零行/列虚拟化**：`L650-719` 线性渲染 `len(data.Rows) × data.TotalCols` 全部 `ui.Row → ui.Box → ui.Text` 节点；当用户点几次「加载更多」展开到 550 行 × 40 列 = 22,000 个 UI 节点，每次滚动或悬停帧率暴跌；② **无列宽渲染上限保护**：若文件含 500 列，单帧直接创建 `50 × 500 = 25,000` 个 Box；③ **横向滚动时 `#` 行号列与第 1 标识列未支持左固定（Sticky Left）**，宽表往右滚到第 15 列就看不见当前行是哪个样本（如 `Sample_A1`）。 | **P1** |
| **数值对齐、列宽测算与单元格交互** | `file_preview.go:848-974` 已实现缺失哨兵（`-`/`—`/`N/A`/`NaN`/`null`）、数值/百分数/均值±SD（`84.2 ± 3.1`）/效靶比（`10:1`）识别（80% 阈值右对齐）、`tnum` 等宽数字与字符启发式列宽（56..220px，4px 栅格） | ① **科学计数法与带单位数值漏判**：`parsePreviewFloat` 虽支持 `1.2e-4`，但带单位列（如 `12.5 µM`、`37.0 °C`、`< 0.001`）被判为文本左对齐，导致数值列视觉参差；② **无法复制单个单元格或单列**，仅支持全表「复制为 TSV」；③ **「复制为 TSV」静默截断数据（严重科研诚信风险）**：`formatPreviewAsTSV`（`L313`）只复制当前内存加载的 `data.Rows`（默认 50 行），却弹出 `"已复制 TSV"` 而**不告知用户实际只复制了前 50 / 1200 行**！ | **P0** |
| **右键「发给 AsterNous 分析」与头栏纯净度** | `file_preview.go:294-377` 严格遵守铁律 5：顶栏仅留「用系统软件打开」，「发给 AsterNous 分析」收归预览区右键菜单；`asternous.go:618, 672` 实现幂等 `vault://` 芯片与 `ErrNousInsertReadOnlyTarget` 拦截防写进 CSV | ① **重格式卡（`.xlsx`）仅显示静态文件信息卡**：对于科研最常见的 `.xlsx`（多 Sheet 酶标仪/Prism 导出），连 Sheet 名称列表与行列概要都未展示，用户无法判断是否选对了文件；② **预览区右键仅绑定在 `csvRoot` 外层**，未携带鼠标悬停所在列名/行号上下文（无法右键单列「复制列」或「发给 AsterNous 分析该文件」统一走 `XC-2026-009`）。 | **P1** |

### 1.2 待拍板设计决策（需用户确认）

> 以下 4 项涉及性能上限、科研数据保真与格式边界，已给出推荐方案，请用户在评审时拍板：

1. **【决策 D-014-1】`[x]` 已按推荐落地（W3）· 超大 CSV/TSV（> 256 KiB）的首屏加载策略**
   - **已落地**：`internal/shell/file_preview.go` 实施 `CSVPreviewMaxStreamBytes`（256 KiB 流式读取并丢弃残缺尾行）+ `MaxCSVPreviewCols = 60` 列守卫，底栏诚实显示 `已预览前 N 行 · 共 X MB（只读预览）`（见 `TestCSVPreview_256KBStreamingLargeFile` / `TestCSVPreview_UTF16SemicolonAndWideColGuard`）。
     - 打开文件时主线程绝不阻塞：后台以流式仅读前 `256 KB`（或凑足 51 行），`< 15ms` 内通过 `c.Post` 呈现前 50 行表头与数据，底栏暂显 `前 50 行 · 统计总行数中…`；
     - 同步在后台轻量字节计数（按 `\n` 扫描且支持取消）得出精确总行数后无跳动更新底栏为 `仅展示前 50 行 · 共 128,420 行（只读预览）`；
     - 预览列数单屏上限钳制为 **前 60 列**（超出时右缘底栏明示 `仅展示前 60 / 420 列 · 请用系统软件打开或发给 AsterNous 分析完整矩阵`），物理杜绝超宽矩阵卡爆 UI。
   - **备选方案**：超过 10MB 的 CSV 直接跳过精确总行数统计，底栏改为展示 `仅展示前 50 行 · 文件较大 (42.8 MB)`。
2. **【决策 D-014-2】编码自动转码与分隔符自动探测的范围**
   - **推荐方案（纯 Go 轻量自动识别 UTF-8 / UTF-8 BOM / UTF-16LE-BE / GB18030，并仅在 `.csv` 首行 `,` 为 0 且 `;` >= 2 时自动切换 `;`）**：
     - 状态栏诚实展示真实识别编码与分隔符（如 `只读预览 · 120 行 × 8 列 · GB18030` 或 `UTF-8 · 分号分隔`），**绝不修改原文件字节**；
     - 探测到仪器前导元信息行（前若干行仅 1–2 列、后续连续多行稳定 >= 4 列）时，顶部展示极轻单行折叠条 `检测到 N 行仪器前导信息 [展开查看]`，自动对齐真正的表头行。
   - **备选方案**：仅做 UTF-8 + GB18030 转码与 `;` 探测，不做仪器前导行自动跳过（保持第 1 行原样展示）。
3. **【决策 D-014-3】`[x]` 已按推荐落地（W3）· 「复制为 TSV」遇到未加载全表时的行为**
   - **已落地**：当预览被截断时右键菜单明确标注 **`复制当前预览前 N 行 (TSV)`**，绝不静默截断伪装为全表复制。
     - 若 `len(data.Rows) == data.TotalRows`：右键菜单显示 `复制为 TSV`，复制全部行并提示 `已复制全部 N 行 TSV`；
     - 若 `len(data.Rows) < data.TotalRows`：右键菜单明确写为 **`复制当前预览前 N 行 (TSV)`**，Toast 诚实提示 `已复制前 50 / 1200 行 TSV`，绝不让科研人员误以为复制了全量数据粘贴进 Prism！同时支持点击单元格右键 **`复制单元格`**。
   - **备选方案**：后台读取完整文件复制全部 TSV（但超过 5MB 时可能撑爆系统剪贴板）。
4. **【决策 D-014-4】`.xlsx` 工作簿预览深度**
   - **推荐方案（极轻只读前 50 行 + Sheet 切换胶囊，绝不膨胀为电子表格编辑器）**：
     - 复用已有纯 Go `xlsx` 读取能力（若已有 `labio` 解析器），打开 `.xlsx` 时若文件 `<= 15MB` 直接在预览卡展示 Sheet 切换胶囊 + 当前 Sheet 前 50 行只读表格（复用同一套 CSV 表格渲染器）；若 `> 15MB` 或含加密/复杂格式则诚实降级为文件信息卡 +「用系统软件打开」。
   - **备选方案**：`.xlsx` 保持重格式文件信息卡，仅补充显示 Sheet 名称清单与各 Sheet 行列数摘要。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **瞬开只读、绝不膨胀**：点击课题目录或 `data/` 下的 `.csv` / `.tsv`（及可选 `.xlsx`），`< 30ms` 呈现干净、等宽数字右对齐、吸顶表头、清晰边框的只读科学数据表；`.pdf` / 超大重格式以安静信息卡呈现路径、大小、修改时间、反向引用与系统打开入口。
2. **大表零卡顿与数据绝对诚实**：彻底消灭 UI 主线程同步扫描大文件与无上限节点渲染；正确解码中文实验室常见的 `GB18030`/`UTF-16` 与 `;` 分隔导出；复制与截断永远明示精确行列范围，绝不静默丢行。
3. **干净的 AI 协作闭环**：严格遵守铁律 5，顶栏零 AI 按钮墙；右键「发给 AsterNous 分析」统一走 [XC-2026-009](XC-2026-009-send-to-nous-asset-handoff.md) 附带规范 `vault://` 芯片并严守只读防回写红线（AI 分析结果绝不写进 `.csv`/`.pdf`）。

### 明确不做（Non-Goals）
- 不做成在线电子表格编辑器（不做单元格编辑、公式计算、条件格式、合并单元格编辑——需要编辑一键「用系统软件打开」）。
- 不在 CSV 预览页内做院内统计拟合弹窗（统计建模与作图由右键「发给 AsterNous 分析」或在导出 `.pzfx`/`.csv` 后交专业工具完成，严守铁律 9）。
- 不把「发给 AsterNous 分析」的 `vault://` 协议与幂等逻辑在本文件重复定义（唯一权威见 [XC-2026-009](XC-2026-009-send-to-nous-asset-handoff.md)）。

---

## 3. 外环：面包板业务流（6 步闭环）+ 格式兼容权威表

### 3.1 六步业务回路（Places → Affordances → Connections）

| 闭环阶段 | 触点 / 界面位置（Places & Affordances） | 契约行为与连接（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | 文件树点击 `.csv`/`.tsv`/`.pdf`/`.xlsx`/`.txt`、`Ctrl+O` 选中数据文件、双链/反向引用点击打开 → 均落于标准 `TabFile` 只读预览表面；顶栏仅保留文件名、维度摘要与 `用系统软件打开`；右键上下文菜单提供 `发给 AsterNous 分析` / `复制单元格` / `复制 TSV` / `复制相对路径` / `用系统软件打开` / `在资源管理器中显示` | 预览页属于严格只读表面，屏蔽所有文档编辑器快捷键（`/`、打字插入、`Ctrl+S`）；切换标签或关闭标签时取消该文件正在进行的后台统计协程 |
| **2. 前置防呆** | 超大文件（`> 5MB`）流式首块解析；超宽表（`> 60` 列）诚实列截断；损坏/空文件显示「当前表格为空」或单行解析警示但不崩；AI 回写拦截 `ErrNousInsertReadOnlyTarget` | 严禁主线程同步读完整个大文件；严禁在无提示情况下把截断的前 50 行伪装为全量数据复制 |
| **3. 过程反馈** | 首次加载 `> 80ms` 展示克制骨架表；后台统计总行数期间底栏柔和显示 `统计总行数中…`；点击 `加载更多 (+100 行)` 后台增量读盘并保留当前竖/横滚动位置 | 横向滚动仅在真实溢出时显示左右边缘羽化遮罩（`csvPreviewFadeVisibility`），底栏固定在横向滚动区之外永不被裁切 |
| **4. 终态收敛** | 全程**绝对只读（0 磁盘写入）**；右键「发给 AsterNous 分析」走 [XC-2026-009](XC-2026-009-send-to-nous-asset-handoff.md) 打开右抽屉并聚焦输入框；点击反向引用链接直接跳转对应 `.md` 实验笔记 | 关闭标签时释放该路径的 `csvPreviewCache` 与 `csvPreviewLimit` 内存条目，防内存泄漏 |
| **5. ERP 可恢复错误** | 文件被外部删除 / Excel 独占锁住无读权限 / 畸形引号超长单行（`> 1MB` 单行保护） | 预览区展示三段式中文提示（原因 + 原文件未受修改 +「重新加载」或「在资源管理器中显示」），绝不直吐 Go 英文错误 |
| **6. 跨表面同步** | 外部仪器覆盖或重导出同一 `.csv` → `VaultWatcher` (`FS-2026-012`) 检测到 `size`/`modTime` 变化，自动失效 `csvPreviewCache` 并静默重载当前预览页，保留用户滚动位置；文件被重命名/移动 → `SyncFileRename` 更新标签路径与缓存键 | 状态栏底部实时同步 `FormatPreviewStatusMeta`（`只读预览 · N 行 × M 列 · UTF-8`） |

### 3.2 多格式只读预览能力与边界权威表（8 列）

| # | 文件扩展名 | 渲染形态 | 编码 / 分隔符处理 | 行/列性能护栏 | 右键菜单能力 | AI 回写保护 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | `.csv` | 只读吸顶表格 | 自动识 UTF-8 / BOM / UTF-16 / GB18030；`,` 默认（自动探测 `;`） | 首屏 50 行 × 最多 60 列；虚拟化滚动；后台计总行 | 发给 AsterNous / 复制单元格 / 复制当前预览 TSV / 相对路径 / 系统打开 | 硬拦截（`XC-2026-009`） | `TestCSVPreview_LargeFileStreamingAndGBK` |
| 2 | `.tsv` | 只读吸顶表格 | 同上；强制 `\t` 分隔 | 同上 | 同上 | 硬拦截 | `TestCSVPreview_TSVAlignmentAndTruncationCopy` |
| 3 | `.xlsx`（若采 D-014-4 推荐） | 只读多 Sheet 表格（`>15MB` 降级信息卡） | 原生 XML UTF-8 | 仅解当前选中 Sheet 前 50 行 × 60 列 | 同上 + 切换 Sheet | 硬拦截 | `TestXLSXPreview_SheetSwitchAndLargeFallback` |
| 4 | `.pdf` | 冷静文件信息卡 | 元信息 + 反向引用列表 | 0 全文内存载入 | 发给 AsterNous / 相对路径 / 系统打开 / 资源管理器 | 硬拦截 | `TestHeavyPreview_PDFMetadataAndBacklinks` |
| 5 | `.txt` / `.log` | 文件信息卡 + 首 40 行纯文本摘录 | 自动转码 UTF-8 / GB18030 | 硬截 `64 KB` / 40 行 | 同上 | 硬拦截 | `TestHeavyPreview_TextSnippetLimit` |
| 6 | 其他未知/二进制（`.pzfx`/`.fcs`/`.abf`） | 冷静文件信息卡 | 仅 `os.Stat` | 0 文件内容读取 | 发给 AsterNous / 相对路径 / 系统打开 / 资源管理器 | 硬拦截 | `TestHeavyPreview_UnknownBinarySafeCard` |
| 7 | 空文件（`0 B`）或仅表头无数据 | 空表占位卡 | 正常标记编码 | 立即返回 | 复制相对路径 / 系统打开 | 硬拦截 | `TestCSVPreview_EmptyAndHeaderOnly` |
| 8 | 单行超长恶意/畸形 CSV（无换行 20MB） | 降级单行错误卡 | 扫描器硬限单行 `512 KB` | 防 OOM | 用系统软件打开 | 硬拦截 | `TestCSVPreview_OverlongLineGuard` |

---

## 4. 中环内核与前端八维完备契约

### 4.1 异步流式解析与列虚拟化架构

```go
const (
    MaxCSVPreviewCols      = 60         // 单次渲染列硬上限，防止超宽矩阵爆 UI 节点
    MaxCSVSingleLineBytes  = 512 * 1024 // 单行字节护栏，防止无换行大文件 OOM
    csvFastHeadBytes       = 256 * 1024 // 首屏快读上限
)

type TabularPreviewLoadResult struct {
    Data          FilePreviewData
    TotalRowsDone bool   // false 时底栏显示「统计总行数中…」，后台计数完成后 true
    ColsTruncated bool   // TotalCols > MaxCSVPreviewCols
    Delimiter     rune   // ',' | '\t' | ';'
    PreambleLines []string
}

// LoadFilePreviewAsync 在后台协程执行：
// 阶段 1：仅读前 256KB 解码前 limit 行并立即经 onPartial 回调 c.Post 上屏（<15ms）；
// 阶段 2：继续流式字节扫描精确 TotalRows（响应 ctx.Done 取消），完成后经 onComplete 更新底栏。
func LoadFilePreviewAsync(ctx context.Context, relPath, absPath string, backlinks []vault.LinkRef, limit int,
    onPartial func(TabularPreviewLoadResult),
    onComplete func(totalRows int, err error),
)
```

- **行虚拟化（Row Virtualization）**：当已展开行数 `> 100` 时，基于 `scrollState.Y()` 与固定行高 `rowH = float32(tok.RowHeight)` 仅构建可视窗口 `[firstRow-5, lastRow+5]` 内的行节点，上下以精确高度 `Spacer` 占位，保证展开至 1,000 行仍维持 `< 4ms/帧`。
- **增强数值对齐检测（`detectPreviewNumericCols`）**：
  - 支持标准浮点、科学计数法（`1.23e-4`、`2.5E+6`）、百分数、千分位、均值±SD（`84.2 ± 3.1`）、比值（`10:1`）、比较前缀（`< 0.001`、`>= 50`）与常见数值+单位（`12.5 µM`、`37.0 °C`）；
  - 数值列强制表头与数据单元格**同向右对齐 + `FontFeatures("tnum")`**；文本列统一左对齐。

### 4.2 前端八维完备契约

1. **① `5+N` 有限状态机**：`LoadingSkeleton` / `PartialCounting(已显示前50行, 后台计总行)` / `Ideal` / `EmptyTable("当前表格为空")` / `TruncatedColsBanner` / `ParseError(单行温和警示 + 已成功解析行保留)` / `FileMissingError(恢复动作)`。
2. **② 交互、焦点与键盘**：
   - 支持方向键 / `PageUp` / `PageDown` / `Home` / `End` 滚表、`Shift+滚轮` 横向滚动；
   - 点击任意单元格轻柔高亮该单元格，`Ctrl+C` 复制当前选中单元格内容；单元格内右键提供 `复制单元格` + 通用菜单项；
   - 表头/数据超长省略时自动启用 `.TooltipTruncated()` 显示完整原文。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - `3.2K` / `1440` / `960` / `402` 下表格容器恒定 `MinWidth(0) + Overflow(Clip)`，横向滚动严格局限于表格区内部，顶栏文件名 `Ellipsis("…")` + 底栏状态与加载按钮永不溢出或随横向滚动移出视口；
   - `#` 行号列采用 `Position(Sticky) + Left(0)`（若底层 MyGo 支持双轴 Sticky）或保持清晰斑马纹与 `1px tok.HairlineDivider`；
   - 移动端（`402×874`）：横向手势优先交由表格横滑，不误触外层侧栏抽屉（遵守 `PRODUCT_AND_UX.md` §5.1）。
4. **④ 错误恢复与零破坏保证**：只读预览永不写入用户数据文件，不存在写坏风险；磁盘被删/占用时提供「重试」按钮。
5. **⑤ 文案与权威词汇红线**：状态栏统一 `只读预览 · N 行 × M 列 · <编码>`；零英文错误原文；顶栏零 AI 按钮，右键严格统一为「发给 AsterNous 分析」（见 `XC-2026-009`）。
6. **⑥ 单真源与生命周期**：`csvPreviewCache` 改为有界 LRU（最多保留 8 份打开中数据表），关闭标签或切库时立刻清空对应缓存并取消后台计行 `context.CancelFunc`。
7. **⑦ 横向兄弟组件清扫**：

| 兄弟表面 / 文件 | 共用模式 | 清扫对齐点 |
|---|---|---|
| `internal/shell/file_tree.go` | `.csv`/`.tsv`/`.pdf` 图标、点击预览、右键菜单 | 统一图标与「发给 AsterNous 分析」文案（见 `XC-2026-009`） |
| `internal/shell/right_drawer.go` | 资产预览详情与反向引用 | 复用 `FormatFileSizeZH`、`FormatPreviewStatusMeta` 与 `triggerSendFileToNous` |
| `internal/asterdoc/widget_tables.go` | 文档内嵌 `data_table` 数值对齐与 `tnum` | 复用同套缺失哨兵与科学数值右对齐规则 |

8. **⑧ 六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 打开与刷新路径** | 从文件树 / `Ctrl+O` / 反向引用打开 50MB CSV 首屏 `< 50ms` 无卡顿；外部覆盖写盘后自动失效缓存静默重载 | `TestCSVPreview_AsyncOpenAndWatcherReload` |
| **× 双轴滚动与遮罩/固定底栏** | 横滚右移出现左渐隐、到尾隐藏右渐隐；竖滚表头吸顶对齐列宽；底栏始终固定可见不被裁切 | `TestCSVPreview_StickyHeaderFadeAndFixedFooter` |
| **× 编码/分隔符/畸形输入** | GB18030 中文表头、UTF-16LE、分号 CSV、512KB 超长单行、0 字节空表均无乱码、无崩溃 | `TestCSVPreview_EncodingsDelimitersAndMalformed` |
| **× 分屏对照（左 CSV + 右 `.md`）** | 左右分屏一边看 CSV 一边写 `.md` 或一边开 AsterNous 抽屉：从 CSV 右键「发给 AsterNous 分析」自动附芯片，AI 点「插入笔记」时若焦点在 CSV 标签则被 `XC-2026-009` 拦截，切回右分屏 `.md` 才允许写入 | `TestCSVPreview_SplitWithMDAndNousReadOnlyGuard` |
| **× 重命名 / 移动 / 删除** | 预览中的 CSV 被重命名或移动后标签与缓存无缝迁移；被删除后自动关闭该预览标签 | `TestCSVPreview_RenameMoveDeleteSync` |
| **× 4 视口极端宽度** | `3.2K / 1440 / 960 / 402` 下 60 列宽表与长中文路径在表头/表格/底栏零溢出，移动端横滑不误拉抽屉 | `TestCSVPreview_DefensiveLayout4Viewports` |

---

### 4.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2`（数值/科学计数法/带单位列 `tnum` 右对齐、编码与分隔符诚实显示）、`SCI-004.1`（只读预览 0 磁盘写入、AI 结果禁回写 CSV、`复制 TSV` 严禁静默截断伪装全表）、`SCI-005.2`（冷静状态栏、零英文报错原文）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `Encoding` / `Delimiter`（UTF-8/UTF-16/GB18030、`,`/`\t`/`;`） | `file_preview.go` | 主面板露出（底栏） | 诚实展示实际识别结果，不改原字节 |
| `Rows` / `TotalRows` / `ColsTruncated`（`60` 列） | `TabularPreviewLoadResult` | 主面板露出（底栏） | 截断必显「前 50 / N 行」或「前 60 / M 列」 |
| `MissingSentinels`（`-`/`—`/`N/A`/`NaN`/`null`） | `detectPreviewNumericCols` | 主面板露出 | 原样保留，**严禁转为 `0` 污染解读** |
| `PreambleLines`（仪器前导信息） | 探测结果 | 折叠进阶 | 自动对齐真正表头，保留可展开查阅 |
| `ErrNousInsertReadOnlyTarget` | `asternous.go` | 后台拦截 + 中文提示 | 禁止将 AI 文本写入 `.csv`/`.tsv`/`.pdf` |

3. **默认模式与台面心智声明**：默认流式快读前 `256 KiB`（约 50 行 × 最多 60 列）只读呈现，确保千行万行酶标仪/RNA-seq 导出秒开零卡顿；复制到剪贴板时若处于截断态，菜单明确写「复制当前预览前 N 行 (TSV)」，防止误把前 50 行当全表粘贴进 Prism。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 原始数值单元格 | 原文字符串（`tnum` 右对齐） | **零二次四舍五入**，保真原文件有效数字 | `NaN`/`< 0.001`/`N/A` 原样展示，绝不改 `0` |
| 单行字节保护 | `512 KB` | 超长畸形行降级错误卡 | 防 OOM 崩溃，提供系统软件打开 |
| TSV 复制 | 剪贴板文本 | 保留表头与原值 | 截断态 toast 明示 `前 X / Y 行` |

5. **真实湿实验台面演练（Bench Walkthrough）**：打开 1,200 行分号分隔 `UTF-16LE` 酶标仪导出 `.csv`（含 `1.2e-4`、`12.5 µM`、`< 0.001` 与 `NaN`）：首屏 `< 30ms` 正确解码中文表头、数值列右对齐且 `NaN` 原样呈现；右键明确显示「复制当前预览前 50 行 (TSV)」；分屏下右键「发给 AsterNous 分析」不会误写回 `.csv`。

---

## 5. 分阶段里程碑

- **M1（性能与数据保真止血）**：将 `LoadFilePreviewWithLimit` 改造为两阶段异步流式（`256KB` 瞬显 + 后台可取消计总行）、新增列渲染上限 60 列保护、补齐 GB18030/UTF-16LE 自动转码与 `;` 分隔探测、修复「复制为 TSV」诚实标注已加载行数。
- **M2（交互增强与 `.xlsx`）**：补齐 >100 行虚拟化滚动、单元格选中与「复制单元格」、仪器前导信息折叠提示、`.xlsx` 多 Sheet 轻量只读预览与关闭标签缓存回收。
- **M3（多视口与实机验真）**：补全六轴回归测试与性能 Benchmark，4 视口 × 4 主题 `@2x` 像素审验。

---

## 6. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 单测与基准**：`go test -race ./internal/shell -run "TestCSVPreview_|TestHeavyPreview_|TestPolyglot"` 全绿 + `BenchmarkCSVPreview_50MB` 首屏 `< 25ms`。
- [ ] **L1 静态与帧一致**：`check_ui_hygiene.py`（0 违规）、`check_mygo_vet.py`（0 违规）、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：4 视口 × 4 主题下 30 列科学数值 CSV（含中文 GBK/均值±SD/科学计数法）与 PDF 信息卡 `@2x` 审验。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | ① 50MB CSV 同步扫全文件冻死 UI；② GBK/UTF-16 乱码与 `;` 分隔塌成单列；③ 加载更多后无虚拟化与列上限；④ 复制 TSV 静默截断前 50 行 | `file_preview.go:152,192,313,442,650` | 对齐 `XC-2026-009` 全表面 AI 移交与 `widget_tables.go` 数值对齐 | 待落 `TestCSVPreview_*` 与 50MB Benchmark | 立项本活 RFC `FS-2026-014` 并拆出 `XC-2026-009` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 256 KiB 流式 CSV 预览与诚实 TSV 落地**：`internal/shell/file_preview.go` 硬限 `CSVPreviewMaxStreamBytes`（256 KiB）与 `MaxCSVPreviewCols = 60`、补 UTF-8/UTF-16LE/BE BOM 解码与 `;` 分隔自动探测、增强带单位/比较符号/科学计数法右对齐检测、诚实截断文案与 TSV 菜单标签，并接入 `XC-2026-009` | — | `internal/shell/file_preview.go` | `TestCSVPreview_256KBStreamingLargeFile`、`TestCSVPreview_UTF16SemicolonAndWideColGuard`、`TestWorkerF2CSV` | `D-014-1`、`D-014-3` 标 `[x]`；状态升为 `Partially Implemented (W3 256KB Streaming CSV & Honest TSV L1 Verified) · M2 Pending` |
