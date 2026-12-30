# [FS-2026-002] 增强型原地直编 Markdown（GFM）表格编辑器

- **状态**：`Merged on main · L1 Verified`（合入基线 `AsterLab@697063d`；`gfm_table_session.go` + `gfm_table_widget.go` + `live_markdown.go` 单缓冲全量接线，11/11 `-race` 与 `mygo vet` 全绿）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：内核解析/变更/序列化 `internal/asterdoc/gfm_table_session.go` + 编辑渲染 `internal/asterdoc/{gfm_table_widget.go, inline_blocks.go, live_markdown.go}`
- **对标标杆**：Typora（原地直编 + 网格建表）、Notion / Craft（边缘 `+` 行列条 + 悬停手柄）、Obsidian Advanced Tables（`Tab`/`Enter` 键盘流 + 底层管道符自动对齐）+ 科研数据流（Excel/Prism TSV 双向互通 + 数值感知排序）
- **关联横切协议**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（原子表格补丁写回纯 `.md` 与撤销栈）、[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（格内直编/横向滚动 vs 外层拖选与 `DragSelSig` 遮罩仲裁）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（封存只读态禁用表格写入）

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "GFM 表格就地编辑、科学排序与 Excel/Prism TSV 双向互通已合入主干并通过 L1，待真机签收。"
rings:
  outer: done
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 0
ceo_decisions: []
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[x]` 已落地 | 6 步流 + 东亚宽度对齐写回 + Excel/Prism TSV 双向互通（`FormatGFMTableAsTSV` 剥离行内 Markdown）+ 多行 TSV 粘贴自动建表 | 2026-12-29 |
| **中环 · 内核 + 前端七维契约** | `7/7` 已落地 | 稳定 `gfm-blk:<ordinal>:<dark>` Block Key、`GFMTableSessionHub` 响应式单格直编、`hub.TakesInnerKey` + IME 守卫、BOF/EOF/`<step>` 嵌套护栏与 `DragSelSig` 遮罩 | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 通过 | `TestGFMTable*` + `TestContextMenus_GFMTableCopyTSVAndMarkdown`（`-race -count=1` 全绿）；基准 `Parse50x8` 21.0µs / `Sort200Rows` 108.7µs (2 allocs) / `Serialize200x10` 179.6µs (1 alloc)；`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规 | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | 4 视口（含 402px/520px 宽表）× 4 主题实机（含本地 Windows 3.2K）`@2x` 人工审验 | 2026-12-30 |

---

## 1. 背景、核心目标与 Non-Goals

### 痛点分析
1. **AsterLab 现状**：`renderGFMPipeTableWidget` 在设计态为只读卡片，改一个字必须退回原始 `| --- |` 竖线源码手敲。
2. **Obsidian 表格通病**：每格嵌 CodeMirror 导致大表卡顿、光标跳飞、粘贴 Excel 碎裂、缺数值感知排序。

### 核心目标（In-Scope）
1. **纯 `.md` 100% 兼容**：写回永远是列宽自动对齐的标准 GFM 管道表，外部用 Obsidian / GitHub 打开无损。
2. **单活跃格轻量直编**：整张表最多只挂载 **1 个**活跃单格输入控件，其余 `R×C-1` 格为只读排版，200×10 大表零卡顿。
3. **Excel 级键盘流 + Notion 式轻手柄**：`Tab`/`Shift+Tab`/`Enter`/`Shift+Enter`/`↑↓`/`Ctrl+Enter`/`Esc` 全闭环；静止态零杂讯，仅悬停显出边缘 `+` 条与表头排序/对齐手柄。
4. **Excel / Prism TSV 双向无损互通 + 数值感知排序**。

### 明确不做（Non-Goals）
- 不做合并单元格（违背标准 GFM 纯 `.md`）；不做单元格公式引擎（归 `calculator`/`data_table`）；不做重型多视图数据库。

---

## 2. 外环：面包板业务流 + 权威 8 列语法标准记录表

### 2.1 六步业务回路
1. **入口触点**：`/table` 悬停网格选择器（默认 3×3，最大 8×8）、正文右键 `插入 ▸ 表格`、粘贴多行 TSV 自动建表、或手敲 `| H1 | H2 |` + 分隔行。
2. **前置防呆**：手敲未成型的分隔行保持纯文本不吞字；不规则 TSV 自动按最大列数补空列；只读态禁用全部编辑与 `+` 条，保留横向滚动与 `复制 TSV`。
3. **过程反馈**：活跃格 `1.5px tok.Accent` 锐利内描边；边缘 `+` 条与排序/对齐手柄仅悬停轻现。
4. **终态收敛**：切格 / 失焦 / `Esc` / `Ctrl+Enter` 原子规范化为对齐工整的纯 `.md` 管道表写回，光标落至目标格或表外正文。
5. **ERP 恢复**：加减行列、排序、拖拽换序、区域粘贴均为 **1 步原子 `Ctrl+Z` 可撤回**；粘贴自动建表时右上角轻提示附「撤销为纯文本」。
6. **跨表面同步**：写回 `.md` 后同帧同步至分屏、Run 态、PDF/Word 导出与 AsterNous。

### 2.2 标准语法记录表（8 列规范）
| 语法写法 | 触发与容错 | 编辑态（单元格聚焦） | 渲染态（单元格失焦） | Enter / Tab / Backspace | 右键专属项 | 边界与转义规则 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| `\| H1 \| H2 \|`<br>`\| :--- \| ---: \|`<br>`\| v1 \| v2 \|` | `/table` 网格建表 / 粘贴 TSV / 手敲标准管道表；容错无首尾 `\|` | 仅活跃 `(r, c)` 格展开单格编辑框（支持中文 IME）；其余格保持行内 Markdown 渲染 | 印刷级纯净表格（`tok.Fill2` 表头、`1px tok.Line1` 细线、对齐、数值 `tnum`、宽表 `ScrollX` + 边缘渐隐） | `Tab` 右移（末格自动加行）；`Shift+Tab` 左移；`Enter` 下移（末行自动加行）；`Shift+Enter` 格内 `<br>`；`Ctrl+Enter` 跳出至下方正文；首行 `↑` / 末行 `↓` 平滑离表 | `行 ▸`（上插/下插/删除）<br>`列 ▸`（左插/右插/对齐 ▸/升序/降序/删除）<br>`复制 TSV`<br>`编辑源码` | 格内 `\|` 自动转义为 `\|` 落盘，渲染还原；格内 `\n` 存为 `<br>`；写回按东亚显示宽度对齐管道符；表前后保留换行防黏连 | `TestGFMTable_*` |

---

## 3. 中环（内核）：数据契约、算法与性能预算

### 3.1 Go 接口契约（先定接口再写代码）
```go
type GFMTableSession struct {
    StableID  string // 稳定表标识（按文档出现序，不随内容哈希变化！）
    Table     *gfmTableBlock
    OpenLine  int
    CloseLine int
    ByteStart int
    ByteEnd   int
    ActiveRow int    // -2=未编辑, -1=表头, 0..N-1=数据行
    ActiveCol int
    SortCol   int
    SortAsc   bool
}

type TableMutationKind uint8
const (
    MutSetCell TableMutationKind = iota
    MutInsertRowAbove
    MutInsertRowBelow
    MutDeleteRow
    MutInsertColLeft
    MutInsertColRight
    MutDeleteCol
    MutMoveRow
    MutMoveCol
    MutSetAlign
    MutSortCol
    MutPasteTSVRegion
)

func ApplyGFMTableMutation(tbl *gfmTableBlock, mut TableMutation) (*gfmTableBlock, error)
func SerializeGFMTable(tbl *gfmTableBlock) string
func ParseClipboardTSV(raw string) (rows [][]string, ok bool)
```

### 3.2 核心算法与性能预算
- **科研数值感知排序**：提取前导数值（支持正负号、小数、科学计数法 `1.5e-4`、`10^-3`、带单位前缀如 `25 µg/mL`）；列中 `≥70%` 非空值为数值则按浮点比较（空值恒置底），否则自然序排序。
- **Excel/Prism TSV 互通**：正文粘贴 `≥2` 行且每行 `\t` 数一致（`≥1`）自动转表；单元格内粘贴多行多列 TSV 从 `(r, c)` 自动向右下填充并按需扩行/扩列。
- **性能预算**：50×8 表格解析+列宽 `<80 µs`；单元格 `Tab` 跳格 `<200 µs`；200 行数值排序 `<150 µs`；200×10 往返序列化 `<120 µs`。

---

## 4. 中环（前端七维契约 — 含 MyGo 深度审计修复）

### 4.1 关键代码审计发现：MyGo `editor.Block.Key` 防丢焦架构
实查 `mygo/ui/editor/blocks.go:35-40`：MyGo 在 `SetBlocks` 时若 `Key` 变更会**销毁并重建整个 Block 元素**（导致内部 `ui.TextInput` 丢失焦点与中文 IME 状态）；若 `Key` 稳定则保持元素和焦点不重建且不再重复调 `Content`。
- **现行漏洞（已修复）**：旧版 `live_markdown.go` 把 `FastSourceHash(tb.RawText)` 编进了 `blockKey`，每改一个字都会销毁重建整张表；现 `live_markdown.go:1265-1323, 1443` 已切换为 `GFMTableBlockKey(ti, blockDark)` 与 `NewGFMTableBlock`（`gfm_table_widget.go:45-46`）。
- **强制架构**：
  1. `editor.Block.Key` 必须稳定为 `fmt.Sprintf("gfm-blk:%d:%t", tableOrdinal, blockDark)`（**严禁把文本哈希编入 Key**）；
  2. 每个表实例在 `View.gfmSessions[tableOrdinal]` 持有一个响应式 `*ui.Signal[*GFMTableSession]`；`Content` 内通过 `ui.Dynamic` 订阅该 Signal，做到改字、切格、加行列、排序 **0 次销毁 Block、0 次丢焦、0 次打断中文 IME**！

### 4.2 键鼠路由与 BOF / EOF / `<step>` 嵌套边界（审计补全）
1. **事件路由**：活跃单元格内嵌 `ui.TextInput`（在 `Interactive: true` 的 `editor.Block` 中）显式拦截 `Tab`/`Shift+Tab`/`Enter`/`Shift+Enter`/`↑↓`/`Ctrl+Enter`/`Esc`，避免被外层 `editor` 吞键；`Ctrl+Z` 在格内未修改时交还文档级 Undo。
2. **文件首尾边界（BOF / EOF）**：
   - 表格位于文档第 0 行（BOF）时，在表头按 `↑` 在表前自动插入空行并落焦，绝不卡死；
   - 表格位于文末（EOF）时，末行按 `↓` 或 `Ctrl+Enter` 自动补 `\n` 并落焦至表外新行。
3. **嵌套在 `<step>...</step>` 内**：表格增减行改变 `CloseLine` 时，同步触发 `stepRails` 重算并保证绝不吞掉紧随其后的 `</step>` 关闭标签。
4. **编辑态 ↔ 渲染态 ↔ 源码态三态机**：单击格内进原地直编（永不炸回竖线源码）；仅下方按 `↑` / 上方按 `↓` / 跨表拖选 / 右键 `编辑源码` 时展开原始 Markdown 源码。
5. **移动端（402×874）**：横向平滑滚动 + 点击单元格平滑编辑；边缘微 `+` 条在 `<680dp` 下替换为表右下角克制的 `加行 / 加列` 微胶囊（仅聚焦该表时显现）。

### 4.3 横向兄弟表格组件清扫清单
| 兄弟表格 / 文件 | 共用交互模式 | 对齐核查点 |
|---|---|---|
| 分组表 / 参数表 / 数据表（`asterdoc/widget_tables.go`） | `Tab`/`Enter` 跳格、TSV 复制、横向 `ScrollX` | 核查快捷键、边缘渐隐、只读态禁用一致 |
| CSV 只读预览（`shell/csv_view.go`） | 宽表横向滚动、`tnum`、右键 `复制 TSV` | 核查右键短动词与 `tnum` 一致 |
| 试剂库 / 动物房表视图（`shell/pantry*.go`, `vivarium*.go`） | 数值感知排序、4 视口防挤爆 | 核查空态分治与列宽策略 |

---

### 4.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：GFM 表格为通用结构化文本表格，不内置统计检验，但必须保证科研数值排序与跨工具复制（Excel / Prism）的绝对保真。

| 约束维度 | 引用公理 | 契约要求 |
|---|---|---|
| 科学数值与单位感知排序 | `SCI-001.1`, `SCI-001.3` | 排序识别科学计数法（`1.2e-3`）与常见单位（`2 µM < 10 µM`），空值/缺失哨兵恒置底，不按字典序把 `10` 排在 `2` 前 |
| 原始数据零静默篡改 | `SCI-004.1` | 双向 TSV 粘贴自动剥离行内 MD 样式但不四舍五入截断原始数值小数位；`NaN` / `—` / `N/A` 原样保留不转为 `0` |
| 冷静表达 | `SCI-005.2` | 全表只读/编辑态均使用中性发丝线与 `tnum` 等宽数字，无冗余装饰图标 |

---

## 5. 端到端数据同步与原子 Undo
- 格内打字期间只更新 `GFMTableSession` 本地草稿与活跃格 UI，切格/失焦/`Ctrl+S` 时原子写回 `v.Doc.Source`（`st.Composing()` 期间绝不触发外部同步）；结构操作单步入文档撤销栈。

---

## 6. 分阶段交付里程碑
- **Phase 1**：`GFMTableSession` 稳定 Key + Signal 架构、`TableMutation` + `SerializeGFMTable`、原地单格直编、全 8 快捷键、边缘 `+` 条、右键行列/对齐/TSV、BOF/EOF/`<step>` 嵌套护栏。
- **Phase 2**：表头数值感知排序、拖拽行列换序、Excel/Prism TSV 双向粘贴（正文自动建表 + 格内区域填充）、`/table` 悬停网格选择器。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [x] **L1**：`TestGFMTableRoundTrip`（中文、`|` 转义、`<br>`、对齐、行内 `$公式$` 100% 无损）。
- [x] **L1**：`TestGFMTableStableKeyNoFocusDrop`（连续打字/切格/增行期间断言 `editor.Block` 元素未销毁重建且 IME/焦点不丢失）。
- [x] **L1**：`TestGFMTableKeyboardPasteSortAndNesting` + `TestGFMTableScientificSortAndMutations` + `TestGFMTableTSVInterop` + `TestGFMTableBOFEOFAndStepNesting` + `TestGFMTableReadOnlyDisablesEditing` + `TestGFMTableScanAndDragSelectionOverlay`（8 快捷键、末格 `Tab` 增行、TSV 粘贴、数值排序 `2 < 10`、BOF/EOF 与 `<step>` 内嵌套）。
- [x] **L1**：`BenchmarkGFMTableParse50x8` / `BenchmarkGFMTableSort200Rows` / `BenchmarkGFMTableSerialize200x10` + `check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2**：4 视口（含 402px 宽表）× 4 主题实机（含本地 Windows 3.2K）`@2x` 截图逐张审验。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | GFM 表格仅只读展示，改格须退回竖线源码 | 未做单格原地直编 | 盘点 3 类兄弟表格 | 待落 `TestGFMTable_*` | 初稿立项 |
| 2026-12-29 / 代码深审 | 现有 `blockKey` 含 `FastSourceHash(RawText)`，原地改字会触发 `editor.Block` 销毁丢焦 | MyGo `Block.Key` 变化即重建元素 | 同步检查 Mermaid 块与科学块 Key 稳定性 | 待落 `TestGFMTableStableKeyNoFocusDrop` | 已写入 §4.1 & §4.2 |
