# [XC-2026-004] 科学文档 `@试剂` / `@cage` 与 `-80°C` 组织管跨实体引用、悬浮预览、就地领用与双向反查协议

- **状态**：`Audited · Needs User Decisions`（按 #200 交叉功能自动拆分规则独立成篇，统一纯 `.md` 文档与 LabOps 实体资产间的双向链接协议）
- **模板类型**：跨表面横切协议（`XC-RFC` · Cross-Cutting Contract）
- **关联活 RFC（双向互链）**：
  - 域 D 实体资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md) · [XC-2026-003 单真源与跨表面同步](XC-2026-003-labops-single-truth-sync.md)
  - 编辑器与伴随面板：[FE-2026-004 双链悬浮预览](FE-2026-004-wikilink-hover-preview.md)（共享悬浮卡片时序与材质）、[FE-2026-001 编辑区右键菜单](FE-2026-001-editor-context-menu.md)（同行左扫 `@试剂` 配液计算）、[FE-2026-010 悬浮备料速记本](FE-2026-010-floating-prep-pad.md)、[FS-2026-009 台面执行与复盘](FS-2026-009-run-mode-and-review.md)、[FS-2026-019 标签、大纲与反向链接](FS-2026-019-tags-outline-backlinks.md)
  - 封存与焦点仲裁：[XC-2026-012 电子签章、封存与 WORM 审计](XC-2026-012-esign-seal-worm-audit.md)（重命名批量替换自动跳过已封存文档） · [XC-2026-010 LayerStack 与焦点协议](XC-2026-010-layerstack-hotkeys-focus-protocol.md)
- **归属代码**：`AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, inline_dilution_ui.go, inline_live.go, materials_drawer.go, view.go}` + `internal/vault/index.go` + `internal/tools/{tools.go, pantry_shelf.go, pantry_boxes.go, vivarium.go, vivarium_sprint2.go}` + `AsterLab/prototypes/mygo-run/krt_modal.go`
- **对标标杆**：Obsidian（纯文本非侵入引用 + `Ctrl+Hover` 悬浮预览 + 反向链接）、Benchling Entity Mentions（`@` 实体提及双向关联实验记录、库存领用与 KRT 关键资源表自动汇总）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "已完成 @试剂/@cage 跨实体引用深审（5 处缺口）；待拍板快捷领用与重命名联动后进入实现。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: done
open_gaps: 5
ceo_decisions:
  - id: "D-XC04-1"
    question: "正文 @试剂 悬浮卡是否开放「快捷领用」按钮？"
    options:
      - "推荐：开放 1 键快捷领用（优先带入同行稀释量）+ 5 秒撤销"
      - "悬浮卡仅只读定位，领用须进试剂库"
  - id: "D-XC04-2"
    question: "试剂或笼位重命名时是否自动重写引用它的 .md？"
    options:
      - "推荐：按不可变 ID 绑定 + 弹窗询问可选批量更新文本"
      - "全自动静默重写全部笔记"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨实体引用与溯源闭环** | `[~]` 已深审待拍板 | 统一 `@试剂` / `@cage` / `@trace` 三类实体引用解析、悬浮预览、就地领用、反向引用列表、删前引用守卫与 KRT 回写 | 2026-12-30 |
| **中环 · 接口与八维/六轴矩阵** | `8/8` 已深审 | 校正实查代码位置、补齐 `EntityRefResolver` / `EntityBacklinkIndex` / `EntityMutationGuard` Go 接口、精确解析与转义语法、兄弟清扫表 | 2026-12-30 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 语法/转义单测 + Hover 时序零抢焦测 + `ExperimentRef` 落盘测 + 反向引用增量更新测 + 删前软拦截测 + `@trace` 双向跳转测 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 4 主题下 `@试剂` / `@cage` 悬浮卡、试剂/笼卡详情「关联实验笔记」区、冻存盒组织管溯源跳转 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有跨表面实查缺口清单

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC04-1** | `P1 · 悬浮体验割裂` | **`@试剂`、`@cage` 与 `[[双链]]` 三类实体悬浮卡不统一**：① `internal/asterdoc/inline_dilution_ui.go:1011-1060`（`renderInlineReagentCardPanel`）的 `@试剂` 悬浮卡仅有「在储藏室中定位」，无法就地快速领用；② `internal/asterdoc/live_markdown.go:8415-8515`（`renderLinkOrCageCueWhisperBar`，由 `:6445-6446` 调用）对 `inlineCueCage` 仅渲染 1 行干文本 whisper 条（`IgnoreInput(true)`），既不展示分组/存栏/最新体重/福利警示，也无移入宽限期；③ 三者驻留与关闭时序未与 `FE-2026-004`（`220ms` 驻留 / `260ms` 移入宽限 / 零抢焦）完全统一。 | 编辑器正文 ↔ 储藏室 ↔ 动物房 |
| **G-XC04-2** | `P1 · 实验溯源链断裂` | **扣减流水从未记录所属实验文档**：`reagent.StockTx`（`internal/reagent/engine.go:22-30`）虽已定义 `ExperimentRef string`，但 `internal/asterdoc/view.go:189` 的 `OnDeductPantryReagent` 回调签名缺少 `expRelPath` 参数；`internal/asterdoc/inline_live.go:2806`（Run 步骤领用）、`internal/asterdoc/materials_drawer.go:1191`（备料速记本领用）与 `internal/tools/pantry_shelf.go:1962, 2005-2010`（`QuickDispensePantryItem`）均未写入文档路径，导致审计流水无法跳回对应 `.md` 实验。 | 试剂流水 ↔ Run ↔ 备料速记本 |
| **G-XC04-3** | `P1 · 反向引用只建索引未暴露到 UI` | **`VaultIndex` 已有反查方法但覆盖不全且未接入详情页**：`internal/vault/index.go:49-50` 的 `IndexedDoc` 已持久化 `PantryCodes` / `CageCodes`，且 `:2541-2548` 已提供 `DocsUsingPantry(pantryCode)` 与 `DocsUsingCage(cageCode)`，但两者仅做单一 code 精确匹配（未覆盖内部不可变 `ID` 与试剂 `Name` 别名），且试剂档案弹窗与动物笼卡侧滑抽屉（`VivariumPeek`）均未渲染「关联实验笔记（N 篇）」列表。 | `VaultIndex` ↔ 试剂/笼卡详情 |
| **G-XC04-4** | `P1 · 删除无引用防呆` | **删除试剂或笼卡时未检查文档引用**：`DeletePantry`（`internal/tools/tools.go:642`）与 `deleteVivariumCage`（`internal/tools/vivarium.go:768`）均未调用 `VaultIndex` 查询引用计数，误删已被多篇实验记录 `@试剂`/`@cage` 引用的资产会直接造成历史实验文档悬空断链（含 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 已封存文档）。 | 删除操作 ↔ 历史实验文档 |
| **G-XC04-5** | `P1 · 组织管 ↔ 动物笼逆向入口隐蔽` | **终末取材双向溯源缺少一键右键入口**：`internal/tools/vivarium_sprint2.go:2212` 已实现 `TraceAnimalFromPantryItem`，且 `VivariumCage.HarvestRefs`（`internal/tools/vivarium.go:66`）记录了双向引用，但冻存盒孔位右键菜单（`internal/tools/pantry_boxes.go:1937-2007` 的 `attachBoxSlotContextMenu`）仅有「查看 / 编辑」「领用 1 管」「复制盒位坐标」「从此孔位取出」，缺少「溯源至源动物笼」入口。 | 冻存盒 ↔ 动物房 |

### B. 待拍板跨表面设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC04-1** | **在文档正文 `@试剂` 悬浮卡中是否开放「快捷领用」按钮？** | **A（推荐）· 开放 1 键「快捷领用」+ 5s Undo（仅非只读或 Run 态可见）**：悬停卡底部并排展示 `快速领用 1 <单位>` 与 `储藏室定位`（若文档内同行含 `1:1000 5 mL` 稀释量则优先建议实耗量），点击登记带 `ExperimentRef` 的流水并弹 `撤销` Toast，**绝不修改 `.md` 原文**。<br>**B · `@试剂` 悬浮卡严格纯只读，领用统一去备料速记本或储藏室**。 | **推荐 A**：既遵守纯白纸零篡改原则，又让台面记录与领用一步闭环。 |
| **D-XC04-2** | **当试剂 `LabelCode` 或动物 `CageCode` 被重命名时，是否自动重写引用它的 `.md` 文档？** | **A（推荐）· 优先按不可变内部 `ID` 绑定 + 重命名提示可选批量更新文本**：`VaultIndex` 支持按 `LabelCode`/`Name`/`CageCode` 匹配；重命名 `CageCode`/`LabelCode` 且存在 `≥1` 篇文档引用时，弹出克制选项「是否同步更新 N 篇实验笔记中的 `@旧编号`（已封存实验跳过只读保护）？」，绝不静默改动已封存文档。<br>**B · 自动无提示重写全部 `.md` 文件**。 | **推荐 A**：兼顾 Obsidian 引用感知重命名体验与 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 封存实验不可篡改红线。 |

---

## 1. 统一跨实体引用语法、精确解析与转义规则

### 1.1 规范语法表

| 引用类型 | 纯 `.md` / 元数据文本语法 | 触发与预览协议 | 写入与双向反查契约 |
|---|---|---|---|
| **试剂引用（Markdown 链接形式）** | `[@PBS](asterlab://pantry?code=R-001)` 或 `[@抗体制剂](#R-001)` | 对齐 `reMDInlineMention`（`live_markdown.go:599`）；`Ctrl/Cmd+Hover` 驻留 `220ms` 弹磨砂浮卡（`260ms` 移入宽限，复用 `FE-2026-004`） | `EntityBacklinkIndex.DocsReferencingReagent(id, code, name)` 反查；领用强制写 `ExperimentRef = docRelPath` |
| **试剂引用（裸 `@` 提及）** | `@R-001` / `@PBS` / `@抗体制剂` | 普通写作零打扰；仅当命中库存字典且不在转义/邮箱/代码块上下文中激活下划线提示与悬浮预览 | 同上 |
| **动物笼引用** | `[@C-101](asterlab://vivarium?cage=C-101)` 或 `@cage.C-101` | 同上 `220ms/260ms` 浮卡（取代现单行 whisper 条）；展示笼号/分组/品系基因型/存栏/最新体重曲线与福利状态 +「打开笼卡详情」 | `EntityBacklinkIndex.DocsReferencingCage(id, cageCode)` 反查至 `VivariumPeek`「关联实验笔记」 |
| **组织管 ↔ 动物笼溯源** | `@trace cage=C-101 animal=#1 tissue=肝 box=box-80 slot=A1`（存于 `meta.notes`）+ `VivariumCage.HarvestRefs` | 笼卡侧滑抽屉点击「跳转」→ 激活 `-80°C` 盒 30s 寻管聚光灯；冻存盒孔位右键点击「溯源动物笼」→ 打开 `VivariumPeek` | 终末取材原子写入双向引用，5s Undo 同步清理两边 |
| **KRT 关键资源表回写** | `Ctrl+P` → `KRT 关键资源表` | 汇总当前文档 `@试剂` + 备料试剂，自动带出 `Vendor/CatalogNo/LotNo/RRID`；空值绝不覆盖已有字段 | 写回直接走 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 统一总线刷新全表面 |

### 1.2 精确解析与转义文法（EBNF）

```ebnf
entity_ref      := md_mention | bare_cage_ref | bare_reagent_ref | trace_kv_line ;

md_mention      := "[@" mention_label "](" mention_href ")" ;
                   (* 对齐 live_markdown.go:599 reMDInlineMention *)
mention_label   := { CHAR - ( "]" | "\r" | "\n" ) } ;   (* 经 sanitizeInlineMentionLabel 替换 [ ] 为 ( ) *)
mention_href    := "asterlab://pantry?code=" uri_val
                 | "asterlab://vivarium?cage=" uri_val
                 | "#" hash_id ;
uri_val         := { CHAR - ( ")" | "\r" | "\n" ) } ;   (* URL query-escaped，解析时 url.QueryUnescape *)
hash_id         := ( ALPHA | DIGIT | "_" | "." | ":" | "-" )+ ;

bare_cage_ref   := left_boundary "@cage." code_token right_boundary ;
bare_reagent_ref:= left_boundary "@" code_token right_boundary ;
code_token      := ( ALPHA | DIGIT | CJK | "_" | "-" )+ ;  (* 末尾不允许孤立标点 . , ; : ! ? ) ] *)

trace_kv_line   := "@trace" ( WS key "=" kv_val )+ ;
key             := "cage" | "animal" | "tissue" | "box" | "slot" ;
kv_val          := ( CHAR - ( WS | "\r" | "\n" ) )+ ;

left_boundary   := BOF | WS | "(" | "（" | "[" | "【" | "," | "，" | ":" | "：" | ";" | "；" ;
right_boundary  := EOF | WS | ")" | "）" | "]" | "】" | "," | "，" | "." | "。" | ";" | "；" ;
```

**强制排除与转义规则（Zero False-Positive Redline）**：
1. **反斜杠转义**：`\@R-001`、`\@cage.C-101`、`\[@PBS](...)` 均按字面量文本渲染，**不进入语义下划线、不触发悬浮卡、不计入 `VaultIndex` 反查**。
2. **代码与公式隔离**：fenced code block（```` ``` ```` / `~~~`）、行内代码 `` `...` ``（对齐 `inCodeSpan()`，`live_markdown.go:8320`）以及 LaTeX 数学块 `$$...$$` / `$...$` 内一律跳过解析。
3. **邮箱与 URL 隔离**：前驱字符为字母/数字/点/下划线/连字符（如 `user@example.com` 或 `https://example.org/@lab`）时不满足 `left_boundary`，严禁误识别为 `@试剂`。
4. **标签与 URI 安全转义**：写入 `md_mention` 时，显示名经 `sanitizeInlineMentionLabel`（`live_markdown.go:7207`）将 `[` `]` 替换为 `(` `)` 并压平换行；URI 参数经 `url.QueryEscape` 编码；解析时忽略含 `..` 或控制字符的异常值。
5. **与关系语法互斥**：紧跟 `{` 的 `[@plate:A1]{role=readout}`（`live_markdown.go:8320` 已显式排除 `lineText[m[1]] == '{'`）归科学关系系统处理，不混入 LabOps 试剂/笼位引用。

---

## 2. Go 统一接口契约

```go
package vault // internal/vault/index.go — 扩展既有 DocsUsingPantry(:2541) / DocsUsingCage(:2546)

// EntityRefMatch 描述一次反向引用命中，区分不可变内部 ID 与可变人类编号。
type EntityRefMatch struct {
	Doc       DocRef
	MatchedBy string // "id" | "code" | "name" | "tx_ledger"
	RawTokens []string
	IsSealed  bool // 来自 XC-2026-012 封存状态，批量重命名必须跳过
}

// EntityBacklinkIndex 统一试剂与笼卡的反向引用查询（O(N_docs) 内存扫描，< 0.5ms / 1000 docs）。
type EntityBacklinkIndex interface {
	DocsReferencingReagent(itemID, labelCode, name string) []EntityRefMatch
	DocsReferencingCage(cageID, cageCode string) []EntityRefMatch
}

// EntityDeleteDecision 描述删除前软拦截结论。
type EntityDeleteDecision struct {
	Allowed         bool
	ActiveRefCount  int
	SealedRefCount  int
	Refs            []EntityRefMatch
	SuggestedAction string // "archive" | "mark_exhausted" | "confirm_delete"
}

// EntityMutationGuard 挂入 DeletePantry (tools.go:642) 与 deleteVivariumCage (vivarium.go:768)。
type EntityMutationGuard interface {
	CheckDeleteReagent(itemID, labelCode, name string) EntityDeleteDecision
	CheckDeleteCage(cageID, cageCode string) EntityDeleteDecision
	PlanRenameCode(entityKind, oldCode, newCode string) (editableDocs, sealedSkipped []DocRef)
}
```

```go
package asterdoc // internal/asterdoc/view.go — 统一解析与扣减回调（升级 :186-189）

// 统一悬浮卡时序常量（与 FE-2026-004 共享唯一真源）。
const (
	EntityHoverDwellMS = 220
	EntityHoverGraceMS = 260
)

type EntityKind uint8

const (
	EntityReagent EntityKind = iota + 1
	EntityCage
	EntityTrace
)

type ParsedEntityRef struct {
	Kind       EntityKind
	RawText    string
	Label      string
	CodeOrID   string
	LineIdx    int
	StartByte  int
	EndByte    int
	Escaped    bool
}

type EntityRefResolver interface {
	ResolveReagent(codeOrName string) (ReagentCapsuleInfo, bool)
	ResolveCage(codeOrID string) (CageHoverInfo, bool)
	TraceOriginCage(itemID string) (cageCode, animalID, tissue string, ok bool)
}

// View.OnDeductPantryReagent 升级签名：强制透传 expRelPath（写入 StockTx.ExperimentRef / pantry.jsonl v2 tx）。
type DeductReagentFunc func(codeOrID string, delta float64, unit, operator, expRelPath, note string) (ReagentCapsuleInfo, error)

// EntityHoverController 统一 @试剂 / @cage / [[双链]] 三类浮卡的驻留、移入宽限与零抢焦关闭。
type EntityHoverController interface {
	OnPointerEnter(ref ParsedEntityRef, anchorRect ui.Rect, ctrlHeld bool)
	OnPointerLeaveCard()
	Cancel()
	IsOpen() bool
}
```

---

### 2.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 零内部协议泄漏 | `SCI-005.2` | `@试剂`/`@cage`/`-80°C` 组织管悬浮预览与告警文案仅展示实体名、批号、物理盒位与可读余量，严禁透出 `pantry://`、`库存://` 或内部 ID |
| 单位安全领用与双向溯源 | `SCI-001.3`, `SCI-005.3` | 就地领用必经单位量纲校验并写入 `ExperimentRef` 与 `txId`；组织取材管 `@trace` 行保持与动物笼 `HarvestRefs` 双向一致 |

---

## 3. 横向兄弟组件清扫表（Horizontal Sibling Sweep）

| 表面 / 文件 | 现状偏差 | 本次统一对齐动作 |
|---|---|---|
| `internal/asterdoc/inline_dilution_ui.go:1011-1060` | `@试剂` 浮卡仅有「在储藏室中定位」，无快捷领用 | 并排新增 `快速领用`（支持同行稀释量推荐，写 `expRelPath` + 5s Undo） |
| `internal/asterdoc/live_markdown.go:8415-8515` | `@cage` 停留在单行不可交互 whisper 条 | 升级为复用 `FE-2026-004` 的 `220ms/260ms` 交互浮卡，支持「打开笼卡详情」 |
| `internal/asterdoc/inline_live.go:2806` | Run 步骤领用未传 `expRelPath` | 改调升级版 `OnDeductPantryReagent`，写入当前 `.md` 相对路径 |
| `internal/asterdoc/materials_drawer.go:1191` | 备料速记本快速领用未传 `expRelPath` | 同上透传当前文档路径 |
| `internal/tools/pantry_shelf.go:1962, 2005-2010` | `QuickDispensePantryItem` 未接受/写入 `ExperimentRef` | 增加可选 `expRelPath` 并同步写出 v2 `type:"tx"`（[`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)） |
| `internal/tools/tools.go:642` & `internal/tools/vivarium.go:768` | 删除前未查 `VaultIndex` 引用 | 接入 `EntityMutationGuard`，有引用弹软拦截；含封存引用禁用静默删 |
| `internal/tools/pantry_boxes.go:1937-2007` | 组织管孔位右键缺「溯源至源动物笼」 | 检测 `TraceAnimalFromPantryItem`（`vivarium_sprint2.go:2212`）命中时置顶显示跳转项 |
| `internal/vault/index.go:2541-2548` | `DocsUsingPantry` / `DocsUsingCage` 仅单一 code 匹配 | 扩展为 `EntityBacklinkIndex`，返回 `MatchedBy` 与 `IsSealed` |

---

## 4. 中环六轴组合交叉矩阵（跨实体不变量）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 文本输入、转义与 IME**（键入 `@`、`\@R-001`、邮箱、代码块、中文试剂名） | 转义符/代码/公式/邮箱 0 误触发；普通鼠标划过绝不弹浮卡；IME 组合态不误触发预览；点击浮卡按钮 `KeepFocus()` 不丢编辑器光标与滚动位 | `TestXC004_ParsingEscapingAndNoFocusSteal` |
| **2. × 就地领用与纯 `.md` 只读隔离**（编辑态 / Run 态 / 已封存只读文档） | 点击浮卡或备料速记本「快捷领用」只写 `pantry.jsonl`（带 `ExperimentRef`），**0 字节修改 `.md` 原文**；已封存只读文档隐藏领用按钮（仅保留只读查库存） | `TestXC004_DeductWritesExperimentRefWithoutDirtyingMD` |
| **3. × 反向引用实时同步**（编辑 `.md` 增删 `@试剂`/`@cage` 后保存） | 文档落盘后 `VaultIndex` 增量刷新，试剂详情与笼卡详情的「关联实验笔记」立即增减，无残留死链 | `TestXC004_BacklinksUpdateIncrementallyOnSave` |
| **4. × 删除/重命名边界守卫**（删被引用的试剂/笼卡；重命名 `CageCode`） | 删除被引用实体弹出软拦截（建议改为「已耗尽/已归档」）；批量重命名自动跳过 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 已封存文档并提示跳过篇数 | `TestXC004_DeleteAndRenameReferenceGuard` |
| **5. × 双向溯源闭环**（`@cage` ↔ 终末取材 ↔ `-80°C` 冻存盒） | 动物笼 → 冻存盒自动点亮 30s 聚光灯；冻存盒组织管右键 → 动物笼直接打开对应 `VivariumPeek`；`Esc` 按 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 分层退回 | `TestXC004_BidirectionalHarvestCryoJump` |
| **6. × 移动端降级（`402×874`）** | 移动端无 `Ctrl+Hover`，长按 `@试剂`/`@cage` 走 `MobileSheet` 展示同款精简信息卡（定位/领用/打开笼卡），遮罩统一 `tok.Scrim` | `TestXC004_MobileLongPressEntitySheet` |

---

## 5. 内环验收与 PDCA 台账

### L1 机器门禁
- [ ] `TestXC004_ParsingEscapingAndNoFocusSteal`、`TestXC004_DeductWritesExperimentRefWithoutDirtyingMD`、`TestXC004_BacklinksUpdateIncrementallyOnSave`、`TestXC004_DeleteAndRenameReferenceGuard`、`TestXC004_BidirectionalHarvestCryoJump`、`TestXC004_MobileLongPressEntitySheet` 全绿；
- [ ] `check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。

### L2 实机验收
- [ ] 4 主题下 `@试剂`/`@cage` 悬浮卡、`VivariumPeek` 关联实验笔记、冻存盒孔位右键溯源动物笼及 402px 长按 Sheet `@2x` 截图审验。

### PDCA 台账
| 日期 / 版本 | 发现来源 | 根因 | 跨 RFC 影响范围 | 新增门禁 |
|---|---|---|---|---|
| 2026-12-29 / 交叉架构拆分 | 审计 `FS-2026-015/016/017` 与 `FE-2026-004` 时发现 `@试剂`/`@cage`/`@trace` 跨编辑器、备料速记本、索引、KRT 与三类实体资产 | `ExperimentRef` 未传参、反向索引未接入 UI、`@cage` 停留在单行 whisper 条 | 双向收敛 `FS-2026-015/016/017`、`FE-2026-001/004/010`、`FS-2026-009/019` | 本 `XC-2026-004` 独立成篇 |
| 2026-12-30 / 实现级细化 | 核对 `live_markdown.go:599, 8319-8355, 8415-8515`、`internal/vault/index.go:2541-2548`、`inline_live.go:404` 校正行号并补齐 EBNF 解析转义文法与 Go 接口 | 原引 `live_markdown.go:7220` 与实际代码偏移；缺 `EntityBacklinkIndex` 与 `EntityMutationGuard` 契约 | 对齐 `XC-2026-003`、`XC-2026-010`、`XC-2026-012` | 新增 `TestXC004_ParsingEscapingAndNoFocusSteal` |
