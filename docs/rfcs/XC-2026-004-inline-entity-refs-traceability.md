# [XC-2026-004] 科学文档 `@试剂` / `@cage` 与 `-80°C` 组织管跨实体引用、悬浮预览、就地领用与双向反查协议

- **状态**：`Audited · Needs User Decisions`（按 #200 交叉功能自动拆分规则独立成篇，统一纯 `.md` 文档与 LabOps 实体资产间的双向链接协议）
- **模板类型**：跨表面横切协议（`XC-RFC` · Cross-Cutting Contract）
- **关联活 RFC（双向互链）**：
  - 域 D 实体资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md) · [XC-2026-003 单真源与跨表面同步](XC-2026-003-labops-single-truth-sync.md)
  - 编辑器与伴随面板：[FE-2026-004 双链悬浮预览](FE-2026-004-wikilink-hover-preview.md)（共享悬浮卡片时序与材质）、[FE-2026-001 编辑区右键菜单](FE-2026-001-editor-context-menu.md)（同行左扫 `@试剂` 配液计算）、[FE-2026-010 悬浮备料速记本](FE-2026-010-floating-prep-pad.md)、`FS-2026-009`（台面执行领用）、`FS-2026-019`（双链与反向链接索引）
- **归属代码**：`internal/asterdoc/{live_markdown.go, inline_dilution_ui.go, inline_live.go, materials_drawer.go, view.go}` + `internal/vault/index.go` + `internal/tools/{pantry_shelf.go, pantry_boxes.go, vivarium.go, vivarium_sprint2.go}` + `AsterLab/prototypes/mygo-run/krt_modal.go`
- **对标标杆**：Obsidian（纯文本非侵入引用 + `Ctrl+Hover` 悬浮预览 + 反向链接）、Benchling Entity Mentions（`@` 实体提及双向关联实验记录、库存领用与 KRT 关键资源表自动汇总）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨实体引用与溯源闭环** | `[~]` 已深审待拍板 | 统一 `@试剂` / `@cage` / `@trace` 三类实体引用解析、悬浮预览、就地领用、反向引用列表、删前引用守卫与 KRT 回写 | 2026-12-29 |
| **中环 · 接口与八维/六轴矩阵** | `8/8` 已深审 | 统一 `FE-2026-004` 220ms/260ms 悬浮卡框架、补齐 `StockTx.ExperimentRef`、补齐 `VaultIndex.DocsReferencing{Reagent,Cage}` 反查 API 与删前软拦截 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | Hover 时序零抢焦测 + `ExperimentRef` 落盘测 + 反向引用增量更新测 + 删前软拦截测 + `@trace` 双向跳转测 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 4 主题下 `@试剂` / `@cage` 悬浮卡、试剂/笼卡详情「关联实验笔记」区、冻存盒组织管溯源跳转 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有跨表面实查缺口清单

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC04-1** | `P1 · 悬浮体验割裂` | **`@试剂`、`@cage` 与 `[[双链]]` 三类实体悬浮卡不统一**：① `inline_dilution_ui.go:1011-1060` 的 `@试剂` 悬浮卡仅有「在储藏室中定位」，无法就地快速领用；② `live_markdown.go:7220` 的 `@cage.C-101` 仅有 1 行干文本 whisper 条，既不展示分组/存栏/最新体重/福利警示，也无移入宽限期；③ 三者驻留与关闭时序未与 `FE-2026-004`（`220ms` 驻留 / `260ms` 移入宽限 / 零抢焦）完全统一。 | 编辑器正文 ↔ 储藏室 ↔ 动物房 |
| **G-XC04-2** | `P1 · 实验溯源链断裂` | **扣减流水从未记录所属实验文档**：`reagent.StockTx`（`reagent/engine.go:28`）虽已定义 `ExperimentRef string`，但 `inline_live.go:2806`（Run 步骤领用）、`materials_drawer.go:1191`（备料速记本领用）与 `QuickDispensePantryItem`（`pantry_shelf.go:2005`）均未写入文档路径，导致审计流水无法跳回对应 `.md` 实验。 | 试剂流水 ↔ Run ↔ 备料速记本 |
| **G-XC04-3** | `P1 · 反向引用只建索引未暴露` | **`VaultIndex` 已建好索引却未接入实体详情**：`vault/index.go:49-50` 的 `IndexedDoc` 早已持久化 `PantryCodes` 与 `CageCodes`，但试剂档案弹窗与动物笼卡侧滑抽屉（`VivariumPeek`）均未展示「关联实验笔记（N 篇）」列表，科研人员无法从一瓶试剂或一笼小鼠反查它参与过哪些实验。 | `VaultIndex` ↔ 试剂/笼卡详情 |
| **G-XC04-4** | `P1 · 删除无引用防呆` | **删除试剂或笼卡时未检查文档引用**：`DeletePantry`（`tools.go:642`）与 `deleteVivariumCage`（`vivarium.go:780`）均未向 `VaultIndex` 查询引用计数，误删已被多篇实验记录 `@试剂`/`@cage` 引用的资产会直接造成历史实验文档悬空断链。 | 删除操作 ↔ 历史实验文档 |
| **G-XC04-5** | `P1 · 组织管 ↔ 动物笼逆向入口隐蔽` | **终末取材双向溯源缺少一键右键入口**：`vivarium_sprint2.go:2212` 已实现 `TraceAnimalFromPantryItem`，且动物笼卡能一键跳到 `-80°C` 冻存盒（`L1050`），但反过来在冻存盒孔位右键（`pantry_boxes.go:1937`）与试剂详情页中未突出「溯源至源动物笼 `@cage.xxx`」按钮。 | 冻存盒 ↔ 动物房 |

### B. 待拍板跨表面设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC04-1** | **在文档正文 `@试剂` 悬浮卡中是否开放「快捷领用」按钮？** | **A（推荐）· 开放 1 键「快捷领用」+ 5s Undo（仅非只读或 Run 态可见）**：悬停卡底部并排展示 `快速领用 1 <单位>` 与 `储藏室定位`（若文档内同行含 `1:1000 5 mL` 稀释量则优先建议实耗量），点击登记带 `ExperimentRef` 的流水并弹 `撤销` Toast，**绝不修改 `.md` 原文**。<br>**B · `@试剂` 悬浮卡严格纯只读，领用统一去备料速记本或储藏室**。 | **推荐 A**：既遵守纯白纸零篡改原则，又让台面记录与领用一步闭环。 |
| **D-XC04-2** | **当试剂 `LabelCode` 或动物 `CageCode` 被重命名时，是否自动重写引用它的 `.md` 文档？** | **A（推荐）· 优先按不可变内部 `ID` 绑定 + 重命名提示可选批量更新文本**：`VaultIndex` 支持按 `LabelCode`/`Name`/`CageCode` 匹配；重命名 `CageCode`/`LabelCode` 且存在 `≥1` 篇文档引用时，弹出克制选项「是否同步更新 N 篇实验笔记中的 `@旧编号`（已封存实验跳过只读保护）？」，绝不静默改动已封存文档。<br>**B · 自动无提示重写全部 `.md` 文件**。 | **推荐 A**：兼顾 Obsidian 引用感知重命名体验与 21 CFR Part 11 封存实验不可篡改红线。 |

---

## 1. 统一跨实体引用语法与协议表

| 引用类型 | 纯 `.md` / 元数据文本语法 | 触发与预览协议 | 写入与双向反查契约 |
|---|---|---|---|
| **试剂引用** | `@R-001` / `@PBS` / `@抗体制剂` | 普通写作零打扰；`Ctrl/Cmd+Hover` 驻留 `220ms` 弹磨砂浮卡（`260ms` 移入宽限，复用 `FE-2026-004`）；展示名称/温区盒位/余量/效期/安静安全提示 +「快捷领用」「储藏室定位」 | `VaultIndex.DocsReferencingReagent(id, code, name)` 反查至试剂详情页；领用强制写 `StockTx.ExperimentRef = docRelPath` |
| **动物笼引用** | `@cage.C-101` | 同上 `220ms/260ms` 浮卡；展示笼号/`Group` 分组/品系基因型/性别存栏/最新体重与福利状态 +「打开笼卡详情」 | `VaultIndex.DocsReferencingCage(id, cageCode)` 反查至 `VivariumPeek`「关联实验笔记」 |
| **组织管 ↔ 动物笼溯源** | `@trace cage=C-101 animal=#1 tissue=肝 box=box-80 slot=A1`（存于 `meta.notes`）+ `VivariumCage.HarvestRefs` | 笼卡侧滑抽屉点击「跳转」→ 激活 `-80°C` 盒 30s 寻管聚光灯；冻存盒组织管右键/检查器点击「溯源动物笼」→ 打开 `VivariumPeek` | 终末取材原子写入双向引用，Undo 同步清理两边 |
| **KRT 关键资源表回写** | `Ctrl+P` → `KRT 关键资源表` | 汇总当前文档 `@试剂` + 备料试剂，自动带出 `Vendor/CatalogNo/LotNo/RRID`；空值绝不覆盖已有字段 | 写回直接走 `XC-2026-003` 统一总线刷新全表面 |

---

## 2. Go 统一接口契约

```go
// internal/vault/index.go — 补齐反向引用查询（O(N_docs) 内存扫描，< 0.5ms / 1000 docs）
func (idx *VaultIndex) DocsReferencingReagent(itemID, labelCode, name string) []DocRef
func (idx *VaultIndex) DocsReferencingCage(cageID, cageCode string) []DocRef

// internal/asterdoc/view.go — 升级回调签名，强制透传 ExperimentRef
OnDeductPantryReagent func(codeOrID string, delta float64, unit, operator, expRelPath, note string) (ReagentCapsuleInfo, error)

// 统一悬浮卡时序常量（与 FE-2026-004 共享唯一真源）
const (
    EntityHoverDwellMS = 220
    EntityHoverGraceMS = 260
)
```

---

## 3. 中环六轴组合交叉矩阵（跨实体不变量）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 文本输入与 IME**（正文键入 `@`、中文试剂名） | 普通鼠标划过绝不弹悬浮卡；IME 组合态不误触发 `@` 预览卡；点击浮卡内按钮 `KeepFocus()` 不丢失编辑器光标与滚动位 | `TestXC004_EntityHoverTimingAndNoFocusSteal` |
| **2. × 就地领用与纯 `.md` 只读隔离**（编辑态 / Run 态 / 已封存只读文档） | 点击浮卡或备料速记本「快捷领用」只写 `pantry.jsonl`（带 `ExperimentRef`），**0 字节修改 `.md` 原文**；已封存只读文档隐藏领用按钮或允许只读查库存（绝不改文档） | `TestXC004_DeductWritesExperimentRefWithoutDirtyingMD` |
| **3. × 反向引用实时同步**（编辑 `.md` 增删 `@试剂`/`@cage` 后保存） | 文档落盘后 `VaultIndex` 增量刷新，试剂详情与笼卡详情的「关联实验笔记」立即增减，无残留死链 | `TestXC004_BacklinksUpdateIncrementallyOnSave` |
| **4. × 删除/重命名边界守卫**（删被引用的试剂/笼卡；重命名 `CageCode`） | 删除被引用实体弹出软拦截（建议改为「已耗尽/已归档」）；批量重命名自动跳过已封存文档并提示跳过篇数 | `TestXC004_DeleteAndRenameReferenceGuard` |
| **5. × 双向溯源闭环**（`@cage` ↔ 终末取材 ↔ `-80°C` 冻存盒） | 动物笼 → 冻存盒自动点亮 30s 聚光灯；冻存盒组织管 → 动物笼直接打开对应 `VivariumPeek`；`Esc` 按层退回 | `TestXC004_BidirectionalHarvestCryoJump` |
| **6. × 移动端降级（`402×874`）** | 移动端无 `Ctrl+Hover`，长按 `@试剂`/`@cage` 走 `MobileSheet` 展示同款精简信息卡（定位/领用/打开笼卡），遮罩统一 `tok.Scrim` | `TestXC004_MobileLongPressEntitySheet` |

---

## 4. 内环验收与 PDCA 台账

### L1 机器门禁
- [ ] `TestXC004_EntityHoverTimingAndNoFocusSteal`、`TestXC004_DeductWritesExperimentRefWithoutDirtyingMD`、`TestXC004_BacklinksUpdateIncrementallyOnSave`、`TestXC004_DeleteAndRenameReferenceGuard`、`TestXC004_BidirectionalHarvestCryoJump` 全绿；
- [ ] `check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。

### PDCA 台账
| 日期 / 版本 | 发现来源 | 根因 | 跨 RFC 影响范围 | 新增门禁 |
|---|---|---|---|---|
| 2026-12-29 / 交叉架构拆分 | 审计 `FS-2026-015/016/017` 与 `FE-2026-004` 时发现 `@试剂`/`@cage`/`@trace` 跨编辑器、备料速记本、索引、KRT 与三类实体资产 | `ExperimentRef` 未传参、`VaultIndex` 反向索引未接线、`@cage` 停留在单行 whisper 条 | 双向收敛 `FS-2026-015/016/017`、`FE-2026-001/004/010`、`FS-2026-009/019` | 本 `XC-2026-004` 独立成篇 |
