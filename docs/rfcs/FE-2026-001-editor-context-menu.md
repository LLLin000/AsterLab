# [FE-2026-001] 编辑区极简对象感知右键菜单系统

- **状态**：`Merged on main · L1 Verified`（合入基线 `AsterUI@a0c7371` / `AsterLab@697063d`；`craft.Menu.QuickStrip` + `context_menu_spec.go` + `view.go` / `live_markdown.go` 单缓冲全量接线并全绿通过 `-race` 与 `mygo vet`）
- **模板类型**：纯前端 UI / 交互需求（`FE-RFC`）
- **影响仓库与包**：`AsterUI/craft/context_menu.go`（`QuickStrip` 原语 `L57, L123`）+ `AsterLab/prototypes/mygo-run/internal/asterdoc/{context_menu.go, context_menu_spec.go, view.go, live_markdown.go}`
- **对标标杆**：Apple Notes / Bear（顶部迷你图标条）、Linear / Raycast（2–4 字短动词 + 右对齐原生快捷键）、Obsidian / Microsoft Fluent 2（三层分层上下文菜单）
- **关联横切协议**：[`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（`@试剂/@cage` 引用右键就地领用）、[`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)（右键「发给 AsterNous 分析」）、[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（`Esc` 退栈与焦点归还编辑器）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（封存只读态隐藏写入项）

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "右键 QuickStrip 图标条与配液计算/转表格主菜单已合入主干并通过 L1，待 3.2K 真机签收。"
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
| **外环 · 业务流闭环** | `[x]` 已落地 | 6 步面包板流、主菜单直出智能识别（`配液计算` / `转为表格`）、7 类互斥命中区与锚定 `InlineCalcCard` 已接入单缓冲编辑区 | 2026-12-29 |
| **中环 · 七维完备契约** | `7/7` 已落地 | `craft.Menu.QuickStrip`、`ui.ShortcutText` 跨端快捷键、`BottomPadding` 隔离、零 `hoveredStepID` 双重校验、统一「等待」术语 | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 通过 | `TestContextMenu_*`、`TestContextMenus_*`、`TestFE001_FE004_UnifiedHostWiring`（`-race -count=1`）、`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` `go=0/nativeUI_critical=0` | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | 4 主题桌面右键 + 402×874 移动端 Action Sheet `@2x` 真机（含本地 Windows 3.2K）人工审验 | 2026-12-30 |

---

## 1. 问题定义、核心目标与 Non-Goals

### 当前实机痛点（立项时从 `v0.1.20` 截图与源码核实；已于 `AsterLab@697063d` 修复）
1. **步骤外误弹步骤菜单**：旧版 `internal/asterdoc/view.go` 优先读取未清空的 `v.hoveredStepID`（现 `hoveredStepID` 仅用于视觉高亮 `view.go:283, 1136, 1251`），且文末 `BottomPadding` 右键被 `OffsetAt` 钳位到 `EOF`，导致步骤下空白区右键错误弹出 `<step>` 菜单。现已由 `context_menu_spec.go:25, 69, 142` 的 `HitBlankCanvas`（`ClickPt.Y > TextBottom`）与双重边界校验根治。
2. **丢失编辑器基础菜单**：旧版 `asterContextMenu(ent.edEl, buildProseMenu)`（现 `view.go:2288, 2366, 2385` → `buildUnifiedProseContextMenu` at `view.go:660`）整块覆写了 MyGo 原生编辑菜单，导致 `剪切 / 复制 / 粘贴 / 全选 / 撤销 / 重做` 全部消失，只剩突兀的「复制段落」。
3. **术语与文案冗余**：存在「等待孵育」等错误术语及冗长括号说明（现已统一为「切换 人工操作 / 等待」）。

### 目标（In-Scope）
1. 几何包围盒 + 字节偏移双重校验命中机，彻底废弃用 `hoveredStepID` 决定菜单目标。
2. `AsterUI/craft` 扩展极简 **Zone 0 顶部迷你图标栏**，下方主菜单严格控制在 **≤ 6 行**，2–4 字短动词。
3. 高置信度科研智能识别（**`配液计算`**、**`转为表格`**）**直接上提至一级主菜单**，不藏在二级菜单中；并明确参数读取范围与结果卡片落点。
4. 严格遵循铁律 5：`问 AsterNous` 克制收口于选区/对象右键子菜单，零顶栏污染。

### 明确不做（Non-Goals）
- 不做菜单自定义拖拽排序配置页；不做花哨彩色图标墙；不把低频语法平铺在一级菜单。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

1. **入口触点**：桌面端编辑画布任意位置右键（或 `Shift+F10`/菜单键）；移动端长按选区或专属对象。7 类命中区严格互斥；只读态（Run / 封存）隐藏全部写入项。
2. **前置防呆**：`粘贴` 按实时剪贴板文本是否非空决定启用/置灰；`撤销`/`重做` 按真实栈态决定启用/置灰；`问 AsterNous` 未配置模型时点击引导至模型设置页。
3. **过程反馈**：编辑/格式化 `<16ms` 瞬时完成并关菜单；`复制 PNG`/`复制 TSV`/`问 AsterNous` 走右上角纸面轻提示。
4. **终态收敛**：点击有效项 → 执行原子变更 → 立即关闭菜单 → **焦点精确归还编辑器原光标/新选区** → 写入 1 步原子 Undo。
5. **ERP 恢复**：剪贴板或导出失败走单行可理解轻提示，绝不丢失选区与原文。
6. **跨表面同步**：触发的步骤切换/解散、插入模块、公式切换、配液写回均走统一文档写入路径，同步刷新大纲、日历与分屏。

### 2.1 一级主菜单「高置信度智能识别」精确行为契约（审计补全）
| 识别项（一级主菜单直出） | 触发条件 | 读取上下文范围（零猜测规则） | 点击后结果落点与出口 |
|---|---|---|---|
| **`配液计算`** | 选区命中浓度/稀释比/质量体积模式（由 `labguide.SuggestInlineCalc` 确定性解析，如 `1:1000 5 mL`、`50 mg/mL 10 mL`、`10X 500 mL`） | **1. 优先解析选区自身**（若选区已自洽含试剂+浓度+体积）；<br>**2. 仅在同一行向左补全**：若选区只含数值参数（如 `1:1000 5 mL` 缺试剂名），**仅向左回溯同行内最近的 `@试剂` 或试剂名**补全上下文，**绝不跨行瞎猜**；<br>**3. 缺母液浓度/分子量时**：比例稀释仍给出通用体积比（如 `母液 5 µL + 稀释液 4.995 mL`），摩尔/质量浓度则诚实留空供用户在卡片内补填。 | 原地锚定于选区正下方弹出既有的 `renderInlineCalcCardPanel` **配液计算卡片**（顶部明示识别到的试剂/批次或「通用稀释」，展示母液量 + 稀释液量 + 终体积），提供 **3 个显式出口**（绝不擅自改原文）：<br>① **`写回正文`**（将结果写回该选区，可单步 `Ctrl+Z` 撤回）；<br>② **`复制配方`**（复制纯文本配方，不改原文）；<br>③ **`Esc` / 点外部关闭**。 |
| **`转为表格`** | 选区含 `≥2` 行且每行具一致 Tab（`\t`）或逗号分隔结构（`≥2` 列） | 仅解析选中文本本身（按最大列数补齐缺列） | 原地将选区替换为标准对齐的 GFM 管道表格，写入 1 步原子 Undo，右上角轻提示「已转为表格」。 |

---

## 3. 中环：七维完备契约与前置接口审计

### 3.1 视觉解剖与 100% Token 绑定
```text
┌─────────────────────────────────────────┐  <- PanelRadius (12px), tok.Surface (0.86/0.88 磨砂) + 1px tok.Line2
│  [✂]  [📋]  [B]  [I]  [==]  [$]        │  <- Zone 0: 顶部迷你图标栏 (34px, 纯 15px 图标 + 350ms Tooltip)
├─────────────────────────────────────────┤  <- 1px tok.HairlineDivider
│  配液计算                                │  <- Zone 1: 命中对象专属 / 高置信智能识别 (一级直出, ≤3项)
├─────────────────────────────────────────┤
│  转为                                 ▸ │  <- Zone 2: 上下文核心动作 (2-4字短动词, ≤4项)
│  复制为                               ▸ │
│  问 AsterNous                         ▸ │
└─────────────────────────────────────────┘
```
- **跨 OS 快捷键格式**：强制调用 MyGo 原生 `ui.ShortcutText(mods, key)`（macOS 自动显 `⇧⌘V`，Windows/Linux 自动显 `Ctrl+Shift+V`），**严禁硬编码 `"Ctrl+..."`**。

### 3.2 前置底层 API 扩展（代码审计发现：`AsterUI/craft/context_menu.go`）
经实查 `AsterUI/craft/context_menu.go`，现有 `craft.Menu` 仅有 `Item`/`Separator`/`Group`/`Submenu`，尚缺顶部横排图标条能力。本 RFC 实施前须先在 `AsterUI/craft/context_menu.go` 扩展极简原语（同时同步至 `internal/uikit/kit/context_menu.go` 透传）：
```go
type QuickAction struct {
    Icon     *ui.SVG
    Text     string // 若无 Icon 时可用极短字形如 "B" / "I" / "$"
    Tooltip  string // 含 ui.ShortcutText
    Disabled bool
    Active   bool   // 当前选区已命中该行内格式时微亮
    OnClick  func()
}

// QuickStrip 在菜单最顶部挂载一行等宽紧凑图标按钮（桌面 28px 高；移动端 MobileSheet 自动升格为顶部 44px 触控图标条）
func (m *Menu) QuickStrip(actions ...QuickAction)
```
- 点击任一 `QuickAction` 后必须同步关闭 `ui.Menu` / `MobileSheet` 并把焦点归还编辑器。

### 3.3 精准命中判定机（Go 契约 + 零越界铁律）
```go
type ContextHitKind uint8
const (
    HitBlankCanvas ContextHitKind = iota // BottomPadding 或无文本空白区（绝对隔离 <step>）
    HitBlankProse                        // 普通正文无选区
    HitSelection                         // 非空文字选区
    HitStep                              // 严格落在 <step> 视觉垂直区间且 [OpenTagStart, CloseTagEnd) 内
    HitTableCell                         // 落在 GFM 表格 (Row, Col) 内
    HitMath                              // 落在 $...$ 或 $$...$$ 跨度内
    HitMermaid                           // 落在 ```mermaid 渲染块内
    HitLink                              // 落在 [[wikilink]] / `[text](url)` / paper:// 内
)

type ContextHit struct {
    Kind        ContextHitKind
    ClickPt     ui.Point
    ByteOffset  int
    SelStart    int
    SelEnd      int
    StepID      string // 仅 HitStep 非空；严禁读取 v.hoveredStepID
    TableKey    string
    TableRow    int
    TableCol    int
    LinkTarget  string
    HasDilution bool   // 选区命中 labguide.SuggestInlineCalc
    HasTSV      bool   // 选区命中多行表格文本
}
```
- **核心防越界铁律**：
  1. `clickY > textBottom`（落在 `BottomPadding`）→ **直接返回 `HitBlankCanvas`**；
  2. `HitStep` 必须**同时满足** `clickY ∈ [rail.TopY, rail.BottomY]` 且 `offset ∈ [OpenTagStart, CloseTagEnd)`；
  3. 已有选区时：若点击落在选区矩形内则保留选区走 `HitSelection`；若落在选区外则移动光标按新落点判定。

### 3.4 全 7 类命中区菜单矩阵（终版）

| 命中类型 | Zone 0 顶部图标栏 | Zone 1 一级直出专属组 | Zone 2–3 次级组 |
|---|---|---|---|
| **1. 空白正文 / 空白底区** | `粘贴` `全选` `撤销` `重做` | （无） | `插入 ▸`（步骤 / 表格 / 公式 / Mermaid / 孔板 / 分组表 / 数据表 / 计算器 / 计时器）<br>`粘贴纯文本` |
| **2. 文字选区** | `剪切` `复制` `加粗` `斜体` `高亮` `公式` | *仅命中时一级直出*：<br>`配液计算`（若 `HasDilution`）<br>`转为表格`（若 `HasTSV`） | `转为 ▸`（步骤 / 待办 / 标注块 / 批注 / 双链）<br>`复制为 ▸`（纯文本 / LaTeX / 链接）<br>`问 AsterNous ▸`（解释 / 核查 / 润色） |
| **3. `<step>` 内部** | 同选区/无选区规则 | `时间与时长`<br>`切换 人工 / 等待`<br>`解散步骤` | 分割线 + 同 1 或 2（永不丢失基础编辑） |
| **4. 表格单元格** | 同选区/无选区规则 | `行 ▸`（上插/下插/删除）<br>`列 ▸`（左插/右插/对齐 ▸/升序/降序/删除） | `复制 TSV`<br>`编辑源码` |
| **5. 行内/块级公式** | `剪切` `复制` `编辑源码` | `复制 LaTeX`<br>`行内 / 块级切换` | `问 AsterNous ▸`（解释 / 推导） |
| **6. Mermaid 图块** | `复制 PNG` `复制 SVG` `放大` `编辑源码` | （已收敛至顶部栏） | `复制源码`<br>`转为图片附件`<br>`删除图块` |
| **7. 链接 / 双链** | `打开` `复制链接` | `在新标签打开`<br>`取消链接` | 分割线 + 同 1/2 |
| **8. 只读态** | `复制` `全选` | （对象只读复制项） | 隐藏全部写入项 |

### 3.5 8 态、键盘/IME 与四档视口
- **8 态**：Normal / Hover（`tok.SelectedRow`）/ Active（`tok.Fill3`）/ Focus（`↑↓→←Enter Esc` 完整导航，关闭后焦点必归编辑器）/ Active-Format（顶部 `B`/`I` 微亮）/ Disabled（`0.35` 透明度跳过聚焦）/ Empty（零可用项不弹出）/ Error（走右上角轻提示）。
- **IME 保护**：中文组合态 `st.Composing()==true` 下若右键，先安全提交/保持预编辑不破坏字节边界。
- **4 视口**：桌面 `3.2K / 1440 / 960` 自动四边翻转防裁切；移动端 `<680dp` 由 `craft.ContextMenu` 自动转为 `MobileSheet`（顶部 `44px` 横排触控图标条 + 下方紧凑项）。

### 3.6 横向兄弟右键菜单清扫清单（Horizontal Sibling Sweep）
| 兄弟表面 / 文件 | 需核查的同类隐患 | 对齐状态 |
|---|---|---|
| 步骤头部右键（`asterdoc/view.go:1079, 2322, 2643`） | 旧文案「等待孵育」 | `[x]` 已改为「切换 人工操作 / 等待」 |
| 日视图步骤块右键（`shell/calendar_day_view.go:1677`） | 旧文案「等待孵育」（注：`L1095` 汇总文案仍保留「等待空档」，后续随 `FS-2026-007` 对齐） | `[x]` 菜单项已改为「切换 人工操作 / 等待」 |
| GFM 表格右键（`asterdoc/markdown_table.go:559`） | 旧版带括号冗余文案、缺行列项 | `[x]` 已与 `FS-2026-002` 统一精简 |
| 文件树 / 标签页 / 图库 / CSV 右键（`shell/`） | 核查 `kit.ContextMenu` 统一封装与短动词 | `[~]` 随 `FS-2026-012`–`014` 顺手巡检 |

---

### 3.7 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：上下文菜单本身不承载独立算法内核，但作为 `配液计算` / `转为表格` 的高频触发口，必须遵守以下科学 × UX 约束。

| 约束维度 | 引用公理 | 契约要求 |
|---|---|---|
| 作用域诚实（零跨行猜） | `SCI-002.2`, `SCI-002.5` | `配液计算` 仅读取选区优先 → 同行向左扫 `@试剂`，绝不跨行猜测母液浓度或试剂名；缺 `MW` 时明示待填而非隐式赋值 |
| 精度与显式写回 | `SCI-001.1`, `SCI-001.2` | `InlineCalcCard` 全部输入带显式单位，移液结果走 `formatPipetteUL`；用户点「写回正文」前 **0 字节修改原笔记** |
| 冷静表达与词汇 | `SCI-005.2` | 菜单项统一「切换 人工操作 / 等待」；零 `pantry://` 或内部错误码透出 |

---

## 4. 内环：双层验收门禁（L1 + L2）
- [x] **L1**：`TestContextMenu_NoStepLeakInBottomPadding`（先 hover `<step>` 标题，再移至文末空白右键，断言有 `粘贴/全选/插入` 且**零 `<step>` 项**）。
- [x] **L1**：`TestContextMenu_DilutionPrimaryPromotionAndScope` + `TestContextMenu_TSVPrimaryPromotion` + `TestContextMenu_InlineCalcNeedsInfoHonestMWInput`（选中 `1:1000 5 mL` 断言 `配液计算` 在一级主菜单；同行左扫补全试剂名；不跨行猜测；点开弹窗不篡改原文直到点「写回正文」）。
- [x] **L1**：`TestContextMenu_All7HitZonesAndReadOnly` + `TestContextMenus_StepHeaderAndProse` + `TestFE001_FE004_UnifiedHostWiring` + `check_ui_hygiene.py` + `check_mygo_vet.py` 0 违规。
- [ ] **L2**：4 主题桌面右键（含本地 Windows 3.2K）+ 移动端 402px Action Sheet `@2x` 截图逐张人工审验。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 | 根因 | 兄弟清扫结果 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | 步骤外空白区右键误弹 `<step>` 菜单且丢失剪切/复制/粘贴 | 读取 stale `hoveredStepID` + EOF 钳位 + 覆写原生菜单 | 清扫全仓 4 处同类菜单与「孵育」文案 | 待落 `TestContextMenu_*` + 术语 Lint | 已写入 §3.3 & §3.6 |
| 2026-12-29 / 原型审阅 | `配液计算` 藏在 `转为 ▸` 二级菜单难以发现，且未明确读取范围与结果落点 | 一二级分层未突出高置信科研智能识别，RFC 漏写数据范围与弹窗出口 | 同步核查 `转为表格` 同样上提一级主菜单 | 待落 `TestContextMenu_DilutionPrimaryPromotionAndScope` | 已写入 §2.1 & §3.4 |
