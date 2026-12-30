# [FS-2026-015] 试剂库（Pantry）：货架/表格双视图、入库扣减闭环、跨表面告警真源与 `@试剂` 联动

- **状态**：`Partially Implemented (W3 Unified Health & pantry.jsonl v2 L1 Verified) · M2 Pending`（Wave 3 已落地 `reagent.EvaluateHealth`/`ParseLocalYMD` 跨货架·右抽屉·首页统一口径（`D-015-1`、`D-015-2`）及 `pantry.jsonl` v2 独立 `tx` 流水与并发合并；右键自适应快扣 `D-015-3`、归零释放与删除防呆 `D-015-4/5` 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：`AsterLab/prototypes/mygo-run/{pantry_store.go, main.go, vault_host.go, krt_modal.go}` + `internal/reagent/engine.go` + `internal/tools/{pantry_shelf.go, pantry_lookup.go, pantry_export.go, tools.go}` + `internal/shell/{right_drawer.go, home.go}` + `internal/asterdoc/{live_markdown.go, inline_dilution_ui.go, inline_live.go, materials_drawer.go}` + `internal/nousadapter/adapter_pantry.go` + `internal/syncengine/pantry_merge.go`
- **关联交叉 RFC（单一权威，双向互链）**：[XC-2026-003 LabOps 单真源与跨表面投影合并](XC-2026-003-labops-single-truth-sync.md) · [XC-2026-004 跨实体引用 `@试剂`/`@cage` 与双向反查](XC-2026-004-inline-entity-refs-traceability.md) · 兄弟资产：[FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md)
- **对标标杆**：Benchling Inventory（结构化批次/效期/扣减流水与实验记录双向溯源）、Linear（极速双视图切换 + 无噪音智能筛选胶囊 + 单步 Undo Toast）、Raycast（粘贴货号/URL/COA 瞬时解析回填）、Obsidian（本地纯文本单真源与零打扰双链预览）

```yaml rfc-status
module: "实验室资产 LabOps"
ceo_summary: "试剂库空态页面已在 Windows 实机像素验收通过（#152 l2-11，零 URI 泄露）；待 M2 补齐右键快扣撤销与删前引用防呆（L1 仍 partial）。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: done
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "D-015-3"
    question: "试剂库右键扣减的交互形态？"
    options:
      - "推荐：一级直出默认快扣（+ 撤销 Toast），次级展开常用量"
      - "点击后总是弹出扣减表单"
  - id: "D-015-5"
    question: "删除已被笔记 @试剂 引用的试剂记录时如何防呆？"
    options:
      - "推荐：软拦截确认提示受影响笔记数 + 5 秒撤销"
      - "允许直接删除"
verified_commit: "5785b0f"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与单真源闭环** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：`reagent.EvaluateHealth` + `ParseLocalYMD` 收敛货架/表格/右抽屉/首页告警真源（`D-015-1`、`D-015-2`），修复 `tabs.go` status-only `"exhausted"` 边界；`pantry.jsonl` v2 独立 `tx` 行与 `MergePantryJSONL` 并集合并。**待做（M2）**：右键自适应快扣子菜单、5s Undo 与引用防呆（`D-015-3..5`） | 2026-12-30 |
| **中环 · 内核与八维完备契约** | `8/8` 已深审 | 告警真源分裂（G-015-1）、UTC ±8h 偏移（G-015-2）与多端同步丢扣减（G-015-3）已根治；右键快扣/工程码/双向溯源/表格排序待 M2 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 核心已通过 | `internal/reagent/health_flags_w3_test.go`、`internal/shell/pantry_health_w3_test.go`、`pantry_v2_test.go`、`internal/syncengine/pantry_merge_v2_test.go` + `TestSprint2StatusFilter|TestClassifyPantry|TestWorkerD` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 货架/表格/右键快扣/右抽屉告警/首页告警 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-015-1** | `P0 · 跨表面口径分裂` | **主视图、右抽屉、首页三处告警统计不一致**：① `pantry_shelf.go:3370-3380` 按多标签独立累加（一只同时临期+低库存的试剂同时计入 `nearCount` 与 `lowStockCount`）；② `right_drawer.go:1024-1035` 仅对单字段 `QuickPantryItem.Status` 做互斥 `switch`，导致同时临期+低库存的试剂**在右抽屉丢失低库存归类**；③ `home.go:880-888` 的 `homeExpiryAlertItems()` 仅筛 `expired` / `near_expiry`，**完全漏报低库存与已耗尽告警**；④ `main.go:3845-3854` 冷启动未先打开工作台时 `a.tools` 为空，传入空 `PantryItemMeta{}` 分类，**低库存告警在右抽屉/首页彻底隐身**。 | 主视图 ↔ 右抽屉 ↔ 首页 |
| **G-015-2** | `P0 · 科学红线违规` | **日期解析使用 UTC 造成 ±8h 效期偏移**：`internal/reagent/engine.go:228` 用 `time.Parse("2006-01-02", s)`（UTC 零点），`pantry_shelf.go:1614, 1659` 构造 `asOf` 亦用 `time.UTC`，违反 `ARCHITECTURE_AND_SPEC.md` §4.3 强制要求 `time.ParseInLocation("2006-01-02", ..., time.Local)`，东八区 00:00–08:00 跨日临界点出现临期/过期误判。 | 效期计算 / 日历投影 |
| **G-015-3** | `P0 · 多端同步丢扣减` | **`pantry.jsonl` 合并模型与写入模型脱节**：`syncengine/pantry_merge.go:52-103` 已支持按 `tx_id` 去重合并并发流水，但 `pantry_store.go:64-86` 当前把 `StockLedger` 整块内嵌在 `reagent.meta` 快照行里、从未落独立 `type: "tx"` 增量行。桌面与手机离线各扣减同一试剂 1 次后同步，`MergePantryJSONL` 按 `revision/updatedAt` 整块 LWW 覆盖，**静默丢失另一端的扣减流水与余量变动**。 | 局域网/云同步、库存账本 |
| **G-015-4** | `P1 · 右键扣减半截开环` | **桌面右键与右抽屉快扣简陋且不可撤销**：① `pantry_shelf.go:4354-4362`（「领用 1 份」）与 `right_drawer.go:1155` 硬编码扣减 `1`，未复用 `pantry_shelf.go:1277` 已实现的 `quickDeductPresetsForUnit(unit)`（目前仅移动端可用）；② 扣减成功后 Toast **无 `撤销` 按钮**（兄弟模块 `vivarium.go:271, 800` 均有单步 `UndoLabel`）；③ `DeletePantry`（`tools.go:642-656`）硬删无撤销、无引用警告、且残留 `PantryMeta` 孤儿条目。 | 货架 / 表格 / 右抽屉右键 |
| **G-015-5** | `P1 · 工程黑话泄漏` | **内部错误码直吐用户界面**：`pantry_shelf.go:1977` 单位不兼容时直接抛出 `"[UNIT_MISMATCH] 无法将领用单位 ... \| hint: ..."` 给 Toast，违反铁律 1（零工程黑话/内部错误码）。 | 扣减反馈 Toast |
| **G-015-6** | `P1 · 文档双向联动半开环` | **`@试剂` 悬停卡与实验溯源缺口**：① `inline_dilution_ui.go:1011-1060` 的 `renderInlineReagentCardPanel` 仅提供「在储藏室中定位」，无法从 `@试剂` 浮卡就地快速领用；② `reagent.StockTx.ExperimentRef`（`reagent/engine.go:28`）在 `QuickDispensePantryItem`（`pantry_shelf.go:2005`）及 `inline_live.go:2806` / `materials_drawer.go:1191` 中**从未写入文档路径**（仅拼接字符串进 `Note`）；③ 试剂详情页无法反查「引用了本试剂的实验笔记列表」（`VaultIndex.IndexedDoc.PantryCodes` 已索引但未接入试剂详情）。 | 科学笔记 ↔ 储藏室 ↔ 备料速记本 |
| **G-015-7** | `P2 · 表格视图能力缺口` | **表格视图缺列排序与状态一致性微调**：`pantry_shelf.go:4417-4423` 固定按过期/临期置顶排序，用户点击列头无法按余量/效期/温区/名称切换升序降序；批量选中后缺少「批量导出采购补货清单」快捷出口。 | 表格视图 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-015-1** | **跨表面告警口径**：一只试剂**同时临期（≤30 天）且低库存**时，右抽屉与首页如何计数与分组？ | **A（已按推荐落地 · W3）· 独立布尔标签 + 主严重度分组**：`QuickPantryItem.HealthFlags` 携带 4 个独立布尔（`Depleted`/`Expired`/`ExpiringSoon`/`LowStock`），顶部独立计数；右抽屉列表行去重并展示组合次标（如 `临期 · 偏低`）。<br>**B · 纯互斥单状态**。 | **`[x]` 已落地（W3）**：彻底消除货架/右抽屉/首页三端数字打架。 |
| **D-015-2** | **首页（`TabHome`）是否展示「低库存 / 已耗尽」告警？** | **A（已按推荐落地 · W3）· 统一聚合提醒**：`homeExpiryAlertItems` 接入 `HealthFlags` 纳入低库存与已耗尽并按严重度排序，同步更新 Tooltip 与实验室实况。<br>**B · 维持仅展示效期**。 | **`[x]` 已落地（W3）**：补齐首页 ↔ 右抽屉 ↔ 储藏室三端真源闭环。 |
| **D-015-3** | **右键扣减的交互形态** | **A（推荐）· 自适应次级菜单 + 一步默认快扣**：右键菜单一级直出 `领用 1 <默认单位>`（点击立即扣减 + 3.5s `撤销` Toast），悬停展开子菜单 `快速领用 ▸` 列出 `quickDeductPresetsForUnit(unit)` 的 3 档常用量 + `自定义用量…`。<br>**B · 总是弹窗输入用量**：每次右键领用都先弹窗确认数字。 | **推荐 A**：兼顾台面单手高频 1 次点击和精确按 `µL/mL/mg` 领用，且有单步撤销兜底。 |
| **D-015-4** | **扣减余量至 `0` 时，是否自动归档/移出冻存盒？** | **A（推荐）· 自动标为 `已耗尽` 但保留原位 + 轻提示询问释放**：余量扣至 `0` 自动将状态置为 `已耗尽`（并登记首次开封日），**绝不静默删记录或静默清孔位**（空瓶/空管常需保留批号核对与 KRT 溯源）；若在冻存盒内，Toast 右侧提供 `释放孔位` 轻动作。<br>**B · 余量归零自动移出冻存盒并归档**。 | **推荐 A**：符合 Benchling 审计留痕原则与铁律 3（零静默猜测）。 |
| **D-015-5** | **删除已被 `.md` 实验笔记 `@试剂` 引用的试剂记录时如何防呆？** | **A（推荐）· 软拦截确认 + 5 秒撤销**：若 `VaultIndex` 查到有 `≥1` 篇文档引用该 `LabelCode/ID`，弹出克制中性确认框提示「有 N 篇实验笔记引用此试剂，删除后正文 `@试剂` 将转为未解析状态，建议改为标记已耗尽」，提供 `改为已耗尽（推荐）` / `仍要删除`。无引用时直接删除并给 5s `撤销` Toast。<br>**B · 一律直接删除 + Undo Toast**。 | **推荐 A**：保护历史实验溯源与 KRT 合规完整性。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **统一真源与双视图无缝协作**：货架视图（温区几何架 `-196°C 液氮 / -80°C / -20°C / 4°C / 常温避光` + 真实容器剪影 `labsticker`）与表格视图（多列可排序台账 + 批量勾选操作）共享唯一内存状态、筛选条件与 `.asterlab/pantry.jsonl` 持久化真源。
2. **三表面告警 100% 同源**：`reagent.EvaluateLifecycle`（修正为 `time.Local`）作为唯一权威评估引擎，向主视图、右抽屉、首页、日历及 AsterNous `pantry://` 输出完全一致的多维健康状态。
3. **低摩擦入库与台面扣减闭环**：支持粘贴货号 / 供应商 URL / PDF COA 经 `reagent-kb-v1.0.0`（19.12 KB 本地 INT8 + 供应商适配器）自动回填 `Vendor / CatalogNo / LotNo / 规格 / 储存温区`；桌面右键、表格行、右抽屉、`@试剂` 悬停卡、备料速记本与移动端手套大按钮全部走统一扣减管线，附**单步原子 Undo** 与 `ExperimentRef` 双向溯源。
4. **双端并发无损同步**：升级 `pantry.jsonl` 库存流水为独立 append-only `type: "tx"`（带 `txId`），与 `syncengine.MergePantryJSONL` 无缝闭环，多端离线扣减零丢失。

### 1.2 成熟产品对标矩阵
| 能力维度 | 行业标杆 | AsterLab 吸收并超越的设计 |
|---|---|---|
| 试剂档案与批次溯源 | Benchling Inventory | 完整 `Vendor / CatalogNo / LotNo / RRID / COA 说明书` + 与 KRT 关键资源表和纯 `.md` 实验双向反查，且 100% 本地离线零月费 |
| 视觉空间记忆 | 物理冰箱货架 + Linear 胶囊 | 2 行精密顶栏（无 `(0)` 噪音胶囊）+ `labsticker` 容器形态剪影 + 温区与盒位一键 `30 秒寻管聚光灯` |
| 极速建档录入 | Raycast 剪贴板智能识别 | 粘贴货号/官网链接/PDF COA → `19.12 KB` 本地模型与厂商适配器秒填全部字段（绝不覆盖人工已选容器贴纸） |
| 跨视图无打扰联动 | Obsidian 双链体验 | 正文 `@试剂` 极轻下划线 + `Ctrl+Hover` 悬浮卡（展示余量/盒位/效期/安静安全提示，支持一键定位或快扣） |

### 1.3 明确不做（Non-Goals）
- 不做重型 ERP 采购审批流、财务报销或跨组织多仓库权限审批树。
- 不把试剂主数据拆回 SQLite 或多散落 JSON 文件（严格守死 `.asterlab/pantry.jsonl` 单文件真源）。
- 不在文档正文或主视图到处弹高饱和红绿警报横幅（严格遵守铁律 8 两级克制反馈）。
- 不在试剂详情页塞入院内统计拟合或重型 PDF 编辑器（说明书仅元信息预览 + 系统默认应用打开）。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

### 2.1 六步业务回路（全路径关死）

1. **入口触点（含互斥规则）**：
   - 左侧 Ribbon「工作台与储藏室」→ 顶栏 `试剂耗材` 主域（`⊞ 货架 | ≡ 表格` 切换，保留上次视图与筛选条件）；
   - `Ctrl+O` 切 `试剂库` 分区直接定位；文档内 `@试剂` `Ctrl+Click` / 悬停卡「定位」；右抽屉告警行点击/右键；首页提醒条点击；
   - **互斥规则**：新建/编辑试剂弹窗、批量迁移弹窗、删除确认框与右键菜单由 `Shell.Layers` 统一互斥管理，任一时刻至多存在 1 个顶级模态。
2. **前置防呆**：
   - 单位换算校验（`µL ↔ mL ↔ L`、`µg ↔ mg ↔ g`、`管/盒/支` 离散计数），跨量纲（如 `mg` 扣 `mL`）以克制中文提示阻断，**零 `[UNIT_MISMATCH]` 等工程码**；
   - 扣减量超当前余量时按实扣清至 `0` 并在流水与 Toast 明示「请求 X，按实扣清 Y」；
   - 表单脏态关闭拦截（已有 `pantryDirtyConfirmOpen`，保留并补齐 `Esc` 触发一致）。
3. **过程反馈（`>300ms` 真实进度/可取消）**：
   - 本地入库/扣减/筛选 `< 16ms` 瞬时完成；
   - 粘贴货号/URL 在线反查（`OnLookupExternalReagent`，上限 20s）与 PDF COA 本地解析展示行内轻量旋转进度 + 可取消按钮，离线模式明确提示「当前离线，已使用本地识别」，过期回调按 `lookupReqID` 丢弃。
4. **终态收敛（原子写回单真源）**：
   - 每次入库/编辑/扣减/报废/删除原子落盘至 `<Vault>/.asterlab/pantry.jsonl`（O(1) 追加增量行 + 定期安全压缩，损坏文件硬拒覆写）；
   - 同步推进内存快照、刷新 `lastPantrySig` 避免 `fsnotify` 自回声重载，并**强制调用 `syncPantryAndVivariumToShell()`**。
5. **ERP 可恢复错误**：
   - 落盘失败（磁盘满 / 权限拒绝 / 乐观锁 `ExpectedRevision` 冲突 / `pantry.jsonl` 损坏）：不静默丢数据，给出「出了什么事 + 本地原文件未损坏 + 重试 / 备份并检查」明确出口；
   - 扣减、报废、无引用删除提供 5 秒右上角 Obsidian 风格半透明轻提示 + `撤销`（扣减撤销追加反向冲销或回退未落盘前快照）。
6. **跨表面同步**：
   - 货架 ↔ 表格 ↔ 冻存盒格位 ↔ 右抽屉健康度 ↔ 首页提醒 ↔ 日历效期/补货事件 ↔ 备料速记本 ↔ 文档 `@试剂` 悬浮卡 ↔ KRT 关键资源表 ↔ AsterNous `pantry://` 全部同帧一致。

### 2.2 八列标准语法 / Schema 记录表（`.asterlab/pantry.jsonl` & 纯 `.md` 兼容）

| # | 记录 / 语法形态 | 载体文件 | 关键字段与语法规范 | 权威归属 | 可选/默认值 | 校验与安全红线 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `type: "schema"` | `.asterlab/pantry.jsonl` 第 1 行 | `{"type":"schema","version":2}` | `pantry_store.go` | `version: 1` 兼容升级至 `2` | 损坏 JSON 直接报错拒覆写 | 保留读取 `v1` 全部能力 |
| 2 | `type: "reagent"` | `.asterlab/pantry.jsonl` | `id`, `labelCode`, `name`, `location`, `purchasedOn`, `openedOn`, `shelfLifeDays`, `openedShelfLifeDays`, `exhausted`, `revision`, `updatedAt`, `meta` | `pantry_store.go` + `runs.PantryItem` | `exhausted=false`；**严禁持久化 `daysRemaining`/`status` 等时间派生字段** | `revision` 乐观锁防并发静默覆写；`YYYY-MM-DD` 统一本地时区 | 兼容旧 3-file JSON 首次无损迁移 |
| 3 | `type: "meta"` | `.asterlab/pantry.jsonl` | `id`, `meta: {vendor, catalogNo, lotNo, rrid, itemType, sampleKind, vesselId, remainingQty, lowStockThreshold, qtyUnit, boxId, boxSlot, boxSlots, manuals, productUrl, operator, expiresOn, restockBy, notes}` | `tools.PantryItemMeta` | `qtyUnit: "mL"`；空字段 `omitempty` | 合并并入 `reagent.meta`，删除主记录时同步清理孤儿 `meta` | 保留读取历史独立 `meta` 行 |
| 4 | **`type: "tx"`（新增独立流水行）** | `.asterlab/pantry.jsonl` | `{"type":"tx","txId":"rtx-...","itemId":"...","dateYMD":"2026-12-29","kind":"in|out|aliquot|discard|undo","delta":-5,"unit":"mL","operator":"...","experimentRef":"projects/a.md","note":"...","createdAt":"..."}` | `reagent.StockTx` + `pantry_store.go` | `kind="out"` | 按 `txId` 幂等去重；与 `syncengine.MergePantryJSONL` 原生对齐 | 旧快照内嵌 `meta.stockLedger` 加载时自动按 `tx.ID` 并集归并，零丢失 |
| 5 | 文档 `@试剂` 引用 | 纯 `.md` 科学笔记正文 | `@R-001` / `@PBS` / `@抗体制剂(Lot#2026A)` | `asterdoc/inline_dilution_ui.go` + `vault/index.go` | 未命中储藏室时不报错，仅轻灰提示「未入库」 | 绝不篡改正文原始 Markdown；支持外部 Obsidian 无损阅读 | 100% 兼容现有 `PantryCodes` 索引 |
| 6 | 配液计算回写与领用 | 纯 `.md`（行内 / ` ```asterlab `） | 悬停卡或备料速记本触发 `OnDeductPantryReagent(id, delta, unit, op, expRelPath, stepTitle)` | `asterdoc/inline_live.go` + `materials_drawer.go` | 须显式点击「登记领用」才扣库存 | 绝不因编辑配液参数而静默扣减库存；强制写入 `experimentRef` | 兼容无 `expRelPath` 调用降级为空字符串 |
| 7 | KRT 关键资源表回写 | `krt_modal.go` ↔ `pantry.jsonl` | 补全 `vendor` / `catalogNo` / `lotNo` / `rrid` 反向写回试剂档案 | `krt_modal.go` | 空值绝不覆盖已有非空字段 | 仅更新显式填写字段，保留其余 `meta` 无损 | 已在 `krt_modal_test.go` 验证 |
| 8 | AsterNous 控制面 | `read("pantry://...")` + `act("pantry.*")` | 14 个标准动作（`upsert/batch_upsert/delete/dispense/discard/relocate/deplete/attach_manual/export` 等） | `nousadapter/adapter_pantry.go` | `pantry.export` 走 `WriteTierAuto`，变更走 `WriteTierApproval` | 严禁另建影子文件，全部直连 `pantry.jsonl` | 与 `DefaultActionRegistry()` 14/14 对齐 |

---

## 3. 中环内核：架构、Go 接口、算法与性能/安全预算

### 3.1 单一权威健康度评估器与跨表面投影接口

```go
// internal/reagent/engine.go — 唯一权威纯函数，严禁在 shell/home/drawer 复制判断逻辑
type HealthFlags struct {
    Depleted      bool   // 已耗尽（Exhausted 或启用余量跟踪且 RemainingQty <= 0）
    Expired       bool   // 已过期（!Depleted 且 effectiveDays < 0）
    NearExpiry    bool   // 临期（!Depleted && !Expired && 0 <= effectiveDays <= 30）
    LowStock      bool   // 低库存（!Depleted && LowStockThreshold > 0 && RemainingQty <= LowStockThreshold）
    EffectiveExp  string // min(未开封效期, 开封后效期)，YYYY-MM-DD（本地时区）
    DaysRemaining *int   // 相对 todayLocal 零点的整数天差（可为负）
    PrimaryStatus string // 主状态（单值排序用）："exhausted" | "expired" | "near_expiry" | "low" | "in_stock"
}

// EvaluateHealth 必须使用 time.ParseInLocation("2006-01-02", raw, todayLocal.Location())
func EvaluateHealth(in LifecycleInput, todayLocal time.Time) HealthFlags

// internal/shell/shell.go — 扩展跨表面投影，杜绝右抽屉/首页丢失多维告警
type QuickPantryItem struct {
    ID                string
    LabelCode         string
    Name              string
    Location          string
    Status            string  // PrimaryStatus
    IsDepleted        bool    // 独立告警标志（同源于 reagent.EvaluateHealth）
    IsExpired         bool
    IsNearExpiry      bool
    IsLowStock        bool
    DaysRemaining     *int
    RemainingQty      float64
    LowStockThreshold float64
    QtyUnit           string
    ExpiresOn         string
    LotNumber         string
    CatalogNumber     string
    Vendor            string
}
```

### 3.2 统一扣减与单步撤销事务契约

```go
// internal/tools/pantry_shelf.go
type DispenseRequest struct {
    ItemID        string
    Delta         float64 // 正数表示扣减量
    Unit          string  // 为空则使用 meta.QtyUnit
    Operator      string
    ExperimentRef string  // 文档相对路径（如 "projects/elisa.md"），可为空
    Note          string
}

type DispenseReceipt struct {
    TxID           string
    ItemID         string
    ItemName       string
    ActualDeducted float64
    Requested      float64
    Clamped        bool
    PrevRemaining  float64
    NextRemaining  float64
    Unit           string
    PrevExhausted  bool
    PrevOpenedOn   string
    JustDepleted   bool   // 本次恰好扣至 0
    BoxID          string // 非空表示位于冻存盒内，Toast 可附「释放孔位」轻动作
    BoxSlot        string
}

// QuickDispenseWithReceipt 执行扣减 + 落盘独立 tx 行 + 同步主状态 + 触发 Shell 投影刷新
func (w *Workspace) QuickDispenseWithReceipt(req DispenseRequest) (DispenseReceipt, error)

// UndoDispenseReceipt 根据收据追加补偿流水或回退本次扣减，恢复余量与 Exhausted 状态
func (w *Workspace) UndoDispenseReceipt(rec DispenseReceipt) error
```

### 3.3 性能与安全红线预算表

| 指标项 | 目标预算（P95） | 实测基线 / 保证机制 |
|---|---|---|
| 2,000 试剂冷启动加载 `pantry.jsonl` | `≤ 25 ms` | 行级流式扫描 + `stat` mtime/size 缓存（热命中 0 读盘 `pantry_store.go:800`） |
| 2,000 试剂单次扣减 `O_APPEND` 落盘 | `≤ 1.0 ms` | 基线已达 `0.275 ms`；新增 `type: "tx"` 行同样 `O(1)` 追加，超过 500 条增量行时后台原子压缩 |
| 2,000 试剂货架/表格搜索与状态筛选 | `≤ 4 ms` | `search.PreparedFuzzyText` 缓存 + 表格分页（15/50/全部）+ 独立 `Signal` 避免整树重排 |
| 货号/URL 在线反查超时控制 | 硬上限 `20 s` + 可取消 | 后台 goroutine + `context.WithTimeout` + `reqID` 过期回调丢弃 + `c.Post` 回主线程 |
| 数据防损红线 | **0 静默覆盖** | 损坏 JSONL 拒写（`qa_chaos_scale_test.go:68`）；`ExpectedRevision` 乐观锁；跨量纲扣减硬阻断 |

---

### 3.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.3`（全库 `mL↔µL`/`g↔mg` 显式换算与量纲冲突硬阻断）、`SCI-002.5`（余量扣减钳位留痕、绝不静默清空孔位或删记录）、`SCI-005.2`（跨货架/右抽屉/首页唯一健康真源、零 `[UNIT_MISMATCH]` 与零 `pantry://` URI 泄漏）、`SCI-005.3`（独立 `tx` 流水支持双端并集合并审计）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `HealthFlags`（`Depleted`/`Expired`/`NearExpiry`/`LowStock`） | `reagent.EvaluateHealth` | 主面板露出（多维布尔计数） | 货架、右抽屉、首页 100% 同源 |
| `RemainingQty` / `LowStockThreshold` / `QtyUnit` | `PantryItemMeta` | 主面板露出（`tnum`） | 跨量纲扣减硬阻断且返回纯中文说明 |
| `StockTx`（`type: "tx"`, `txId`, `experimentRef`） | `pantry.jsonl` v2 | 折叠进阶（详情流水）/ 自动写回 | 每次领用强制记录 `experimentRef`；支持反向冲销 |
| `Vendor` / `CatalogNo` / `LotNo` / `RRID` | `PantryItemMeta` | 主面板露出（详情与 KRT） | COA 粘贴识别绝不覆盖人工已选容器贴纸 |
| `EffectiveExp` / `DaysRemaining`（`time.Local`） | `reagent.ParseLocalYMD` | 主面板露出 | 严禁落盘时间派生字段；禁止 UTC 偏移 |
| `[UNIT_MISMATCH]` / `hint:` / `pantry://` | 内部报错与协议 | **明确不暴露** | 一律清洗为试剂名 + 人类可读中文 |

3. **默认模式与台面心智声明**：默认按效期与低库存严重度置顶；扣减至 `0` 时自动标记「已耗尽」但**保留批号与原孔位**（Toast 可选「释放孔位」），防止空瓶批号断链影响 KRT 投稿与溯源。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 余量与扣减量 | `µL / mL / L`、`µg / mg / g`、`管/盒/支` | 液体/质量按有效数字修约，离散件整数 | 超余量扣减钳位至 `0` 并明示「请求 X，按实扣清 Y」 |
| 未开封/开封效期 | 本地 `YYYY-MM-DD` | 整数天差（东八区零点对齐） | 缺失效期显 `—`，严禁误报过期 |
| 删除被引用试剂 | 确认弹窗 | 统计引用篇数 | 有 `@试剂` 引用时默认推荐「改为已耗尽」 |

5. **真实湿实验台面演练（Bench Walkthrough）**：一瓶 `DMEM`（余量 `0.25 L`，阈值 `300 mL`，且 20 天后到期）同时命中 `NearExpiry + LowStock`：货架、右抽屉与首页均准确计入临期与偏低；实验员从 `@DMEM` 扣减 `50 mL` 后自动换算为 `200 mL`，记录 `txId` 与 `experimentRef`；若误填扣减 `50 g`，系统以纯中文提示「无法从体积（mL）中扣减质量（g）」并保持库存不变。

---

## 4. 中环前端八维完备契约

### 4.1 视觉解剖、Token 绑定与 `5+N` 有限状态机
```text
┌────────────────────────────────────────────────────────────────────────────┐
│ 试剂耗材  动物房                     [⊞ 货架 | ≡ 表格]  [导入/导出 ▾] [+ 新增] │  <- Row 1 (44px, 下划线域切换 + 唯一 Primary CTA)
│ [全部 148] [-196°C] [-80°C] [-20°C] [4°C] [常温] │ [临期·3] [低库存·5] [已耗尽·1] │  <- Row 2 (单行温区 + 零 (0) 噪音智能告警胶囊)
├────────────────────────────────────────────────────────────────────────────┤
│  🔍 搜名称 / 货号 / 批号 / 供应商 / 位置…            [批次筛选] [已选 0 项]   │  <- 极轻平铺检索条 (无大框套小框)
├────────────────────────────────────────────────────────────────────────────┤
│  货架视图：按温区折叠层板 → 容器剪影卡片(余量进度条 + 效期微标) + 冻存盒入口  │
│  表格视图：可点击排序列头 (勾选|名称|供应商·货号|批号|位置|余量|效期|状态)    │
└────────────────────────────────────────────────────────────────────────────┘
```
- **100% `theme.GetTokens(c.Theme())`**：严禁任何 `ui.Hex` / 字面量字号 / 非零 `Padding(数字)` / `Radius(数字)`；全部余量、效期天数、货号启用 `FontFeatures("tnum")`；数值与单位间保留 1 空格（`500 µL`、`4 °C`）。
- **`5+N` 有限状态机**：
  1. `Ideal`：完整货架/表格渲染，告警胶囊仅在 `count > 0` 或当前激活该筛选时显示；
  2. `Loading`：冷启动加载或外部 COA 解析时仅局部骨架/行内旋转指示，不锁死主工作区；
  3. `Partial`：部分试剂缺余量/缺效期/缺供应商时优雅降级显示 `—` 而不误报低库存或过期；
  4. `Empty-FirstRun`（库内 0 试剂）：居中轻引导 +「粘贴货号快速录入」「导入 CSV」「+ 新增试剂」；
  5. `Empty-Filter`（筛选无命中）：明确提示「当前温区/状态/搜索词下无匹配试剂」+ 一键「清除筛选」；
  6. `Empty-OfflineLookup`（断网查货号）：诚实回退本地 `reagent-kb` 识别并标注「离线模式」；
  7. `Empty-CorruptStore`（`pantry.jsonl` 损坏）：居中克制错误面板，明示原文件未动 +「打开目录检查 / 导出诊断」；
  8. `Stale-Callback`：快速连续输入或关闭弹窗后，旧的 `OnLookupExternalReagent` 回调按 `lookupSeq` 自动丢弃。

### 4.2 交互、焦点、键盘、中文 IME 与 `Esc` 退栈
- **右键上下文菜单**（强制 `kit.ContextMenu` + `m.Submenu`，2–4 字短动词）：
  - 货架卡片 / 表格行统一菜单：`查看详情` / `领用 1 <单位>` / `快速领用 ▸`（按单位 3 档 + `自定义…`）/ `移至冻存盒…` / `复制 @试剂` / `复制 KRT` / 分隔线 / `标记已耗尽` / `删除`（危险项）。
  - 右抽屉告警行右键：`储藏室定位` / `领用 1 <单位>` / `快速领用 ▸` / `标记已补货`。
- **中文 IME 护栏**：搜索框、新建/编辑表单、自定义扣减框全部挂 `guardTextInputIME(...)`，组合态（`Composing() == true`）下不触发即时筛选重排、不抢焦、不响应 `Enter` 提交。
- **焦点与 `Esc` 退栈**：弹窗打开自动聚焦首个输入框（`pantryNeedInitialFocus`）；关闭或保存后焦点归还触发行/搜索框并保持列表滚动位置；`Esc` 严格逐层关闭：日期选择器 → 脏态确认框 → 详情/新建弹窗 → 清除批量勾选 → 清除搜索框。

### 4.3 防御式 MyGo 布局（4 视口 × 4 主题）
| 视口档位 | 布局契约 |
|---|---|
| **`3.2K` / `1440px`** | 2 行顶栏单行不换行；货架自适应多列网格（最小卡宽 `216px`）；表格满宽铺开无截断 |
| **`960px`（窄桌面/分屏）** | 温区胶囊自动入水平 `ScrollX` 防折成 3 行；表格外包 `ScrollX` + 卡片顶层 `Overflow(Clip)`；表单内所有 `Label+Input` 封装为原子不可拆 `Row` |
| **`402×874`（移动端）** | 货架单/双列自适应；点试剂默认进入「快速扣减页」（`≥48px` 手套友好快扣按钮，保留 `renderMobilePantryQuickDeductPage`），右上角「编辑」进入详情；底栏弹出编辑卡锚定于 `safeBottom + Spacing8`；所有遮罩统一 `tok.Scrim` |
| **4 套主题** | `默认 / 暖纸 / 柔暖 / 冷灰 / 纯黑`（浅/深/OLED 暗室）全覆盖，高对比发丝线与 `ApplyPanelGlass` 磨砂浮层无透字 |

### 4.4 错误恢复、文案红线与单真源生命周期
- **文案与词汇红线**：彻底清除 `[UNIT_MISMATCH]`、`hint:`、原始英文 status（`near_expiry`/`exhausted`）、`.asterml` 等；统一中文状态词 `充足 / 偏低 / 临期 / 已过期 / 已耗尽`；2–4 字短动词。
- **单真源与生命周期**：严禁在渲染体内 `ui.NewSignal(...)` 分配未池化局部状态（统一使用 `w.pool()`）；异步外部查货号回调必经 `c.Post` 回到 UI 线程；卸载或切换 Vault 时调用 `ResetPantryState()` 清空全部草稿、缓存与未决请求序列号。

### 4.5 横向兄弟组件清扫表（Horizontal Sibling Sweep）
| 兄弟表面 / 文件 | 需同步对齐的同类隐患 | 状态 |
|---|---|---|
| `internal/shell/right_drawer.go:1020-1162` | 改用 `QuickPantryItem` 独立多维布尔标志，补齐「临期+低库存」双维度计数与右键 `快速领用 ▸` + Undo | `[ ]` 待实施 |
| `internal/shell/home.go:880-888` | 扩展 `homeExpiryAlertItems` 为 `homePantryAlertItems`，纳入低库存与已耗尽（按 D-015-2 拍板） | `[ ]` 待实施 |
| `main.go:3841-3883` & `vault_host.go:928-970` | 冷启动即加载 `PantryMeta` 后再投影 `Shell.PantryItems`，杜绝空 meta 隐身低库存 | `[ ]` 待实施 |
| `internal/reagent/engine.go:223` & `internal/vivarium/engine.go:453` | 全部 `parseYMD` 统一改为 `time.ParseInLocation("2006-01-02", s, time.Local)` | `[ ]` 待实施 |
| `internal/asterdoc/inline_dilution_ui.go:1011` | `@试剂` 悬浮卡新增「快捷领用」动作并透传当前文档路径作为 `ExperimentRef` | `[ ]` 待实施 |
| `internal/asterdoc/materials_drawer.go:1191` & `inline_live.go:2806` | 领用调用改为传 `ExperimentRef` 并接入 `UndoDispenseReceipt` | `[ ]` 待实施 |
| `internal/tools/pantry_boxes.go:1976` | 孔位右键「领用 1 管」接入 `QuickDispenseWithReceipt` + Undo + 归零「释放孔位」轻动作 | `[ ]` 待实施 |

### 4.6 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（手动 `+ 新增` / 粘贴货号 COA / CSV 批量导入 / AsterNous `pantry.upsert`） | 所有入口均经同一校验与 `pantry.jsonl` 写管线；粘贴 COA 识别结果绝不覆盖人工已选容器贴纸；建档后立即高亮定位且不触发脏态误拦 | `TestPantry_AllCreatePathsCanonicalSync` |
| **2. × 跨视图/滚动与高度差**（货架 ↔ 表格 ↔ 详情抽屉切换 / 表格排序分页） | 切换货架/表格保持当前温区、状态胶囊与搜索词不丢失；批量勾选栏弹出/收起不引发列表跳顶；宽表格 `ScrollX` 无卡顿震荡 | `TestPantry_ShelfTableStatePreservation` |
| **3. × 表单回写与外层重绘**（弹窗改余量/阈值、粘贴 URL 异步回填、IME 组合态） | 表单内键入中文/小数点 0 次丢焦；异步 COA 回填仅写空字段或显式确认覆写；`SavePantryMeta` 回声不重置弹窗草稿 | `TestPantry_FormEditAndAsyncLookupNoFocusLoss` |
| **4. × 边界与空/极值态**（0 试剂、2,000 试剂、余量扣成负数、跨量纲单位、跨午夜 00:30 本地时间） | 余量扣减钳位至 `0` 并按实记账；跨量纲返回纯中文提示无工程码；东八区 00:30 本地日期零 ±1 天偏移 | `TestPantry_BoundaryUnitsAndLocalTimezone` |
| **5. × Undo/Redo 与多表面联动**（货架/表格/右抽屉/`@试剂`/备料速记本扣减 + 撤销 + 分屏） | 任一表面扣减后，其余全部表面（含右抽屉数字、首页提醒、日历事件、备料速记本）同帧刷新；点 Toast `撤销` 精确回滚余量、状态与告警数 | `TestPantry_CrossSurfaceDeductAndUndo` |
| **6. × 多视口极端宽度**（`3.2K / 1440 / 960 / 402`） | 窄分屏下所有 `Label+Input` 同行不拆散、温区胶囊不折行爆顶、宽表格 `ScrollX` 不溢卡；移动端快扣按钮 `≥48px`、遮罩统一 `tok.Scrim` | `TestPantry_DefensiveLayout4Viewports` |

---

## 5. 端到端同步、多端合并与原子 Undo

1. **独立 `tx` 行与无冲突合并**：
   - 每次入库/领用/分装/报废/冲销均 `O_APPEND` 追加 1 行 `{"type":"tx","txId":"rtx-...","itemId":"...","delta":...}`；
   - 加载 `pantry.jsonl` 时按 `reagent` 基础快照 + 全部 `tx` 归并还原权威 `StockLedger`（对已合并进 snapshot 的旧 `txId` 自动去重）；
   - 双端离线各扣减同一试剂 `5 mL` 与 `3 mL` → 局域网/云同步走 `syncengine.MergePantryJSONL` 按 `txId` 并集保留两条流水，同步后余量精确扣减 `8 mL`（0 丢账）。
2. **原子 Undo 语义**：
   - 扣减撤销（5s 内）：追加一条 `kind: "undo"` 的反向 `tx`（或未同步前本地直接标记撤销并写冲销流水），保持审计链不可篡改且余量与 `Exhausted` 精确恢复；
   - 软删除撤销（5s 内）：内存中暂存被删 `PantryItem + PantryItemMeta` 完整副本，点击 `撤销` 原子恢复并重建 `Shell.PantryItems`。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 交付与用户拍板）**：交付可交互 Prototype（覆盖：2 行顶栏 + 货架/表格切换 + 右键自适应 `快速领用 ▸` + 右抽屉多维告警对齐 + `@试剂` 悬浮卡就地领用），确认 `D-015-1 ~ D-015-5`。
- **Phase 1（内核真源收敛）**：`reagent.EvaluateHealth`（本地时区）+ `QuickPantryItem` 多维布尔 + 冷启动 Meta 加载 + `pantry.jsonl` 独立 `type: "tx"` 行 + 双端合并单测。
- **Phase 2（交互闭环与文档联动）**：右键自适应快扣子菜单 + 单步 Undo + 软删除引用检查 + 表格列排序 + `@试剂` 悬浮卡快扣 + `ExperimentRef` 写入与试剂详情反向引用列表。
- **Phase 3（清扫与实机像素验真）**：完成 §4.5 全量兄弟清扫、L1 全套自动化门禁与 L2 4 视口 × 4 主题 `@2x` 人工审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 · 跨表面一致性单测**：`TestPantry_HealthTruthAcrossShelfDrawerHome`（构造同时临期+低库存、纯低库存、已耗尽、已过期 4 试剂，冷启动即断言主视图胶囊、右抽屉计数、首页提醒 100% 吻合）。
- [ ] **L1 · 本地时区与单位单测**：`TestPantry_LocalTimezoneNo8HourDrift` + `TestPantry_UnitMismatchCleanChineseError`（断言错误文本零 `[UNIT_MISMATCH]`/`hint:`）。
- [ ] **L1 · 并发合并与撤销单测**：`TestPantry_ConcurrentTxMergeNoLostDeduction` + `TestPantry_DeductAndDeleteUndo` + `TestPantry_ExperimentRefBacklink`。
- [ ] **L1 · 静态与帧不变量门禁**：`python scripts/ci/check_ui_hygiene.py`（0 违规）、`python scripts/ci/check_mygo_vet.py`（0 违规）、`go test -race ./...`、`MYGO_CHECK_DAMAGE=1`、`smoke_real_app.py` 全绿。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：`3.2K / 1440 / 960 / 402` × 4 主题下核查：货架视图、表格排序视图、右键自适应快扣子菜单、右抽屉多维告警、首页提醒、文档 `@试剂` 悬浮卡快扣。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | 右抽屉丢失“临期+低库存”的双重低库存告警、冷启动低库存隐身、首页漏报低库存 | `right_drawer.go:1024` 互斥单状态 `switch` + `main.go:3854` 冷启动传空 `PantryItemMeta{}` + `home.go:883` 仅筛效期 | 同步纳入货架/表格/右抽屉/首页/日历五表面真源收敛 | 待落 `TestPantry_HealthTruthAcrossShelfDrawerHome` | 本 RFC §0.5 & §3.1 |
| 2026-12-29 / 全量源码审计 | 效期日期 `parseYMD` 用 UTC 违背 §4.3 本地时区红线；`pantry.jsonl` 扣减流水未落独立 `tx` 行导致双端并发扣减 LWW 覆盖 | `reagent/engine.go:228` 用 `time.Parse`；`pantry_store.go:79` 仅把 `StockLedger` 内嵌在 `meta` 快照中 | 同步清扫 `vivarium/engine.go:453` 同款 UTC `parseYMD` | 待落 `TestPantry_LocalTimezoneNo8HourDrift` & `TestPantry_ConcurrentTxMergeNoLostDeduction` | 本 RFC §2.2 & §5 |
| 2026-12-29 / 全量源码审计 | 桌面右键领用硬编码 `1` 且无 Undo；单位不兼容报错直吐 `[UNIT_MISMATCH]`；`@试剂` 扣减未写 `ExperimentRef` | 仅移动端接入 `quickDeductPresetsForUnit`；`pantry_shelf.go:1977` 工程错误直传 Toast；`StockTx.ExperimentRef` 未传参 | 同步清扫冻存盒孔位右键、右抽屉右键、备料速记本与行内执行领用 | 待落 `TestPantry_CrossSurfaceDeductAndUndo` & `TestPantry_UnitMismatchCleanChineseError` | 本 RFC §3.2 & §4.5 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 LabOps v2 落地**：统一 `reagent.EvaluateHealth` + `ParseLocalYMD` 接入 `pantry_shelf.go`/`tabs.go`/`home.go`/`right_drawer.go`（根治 G-015-1/2，并修复 `tabs.go` status-only `"exhausted"` 边界）；`pantry_store.go` 升 v2 独立 `tx` 行与 `pantry_merge.go` 交换律并集合并（根治 G-015-3） | — | `engine.go` / `pantry_shelf.go` / `tabs.go` / `home.go` / `right_drawer.go` / `pantry_store.go` / `pantry_merge.go` | `TestEvaluateHealthIndependentFlagsAndTimezone`、`TestPantryHealthUnifiedAcrossHomeAndRightDrawer`、`TestPantryV2TxRecordsRevisionsAndV1Migration`、`TestMergePantryJSONLV2UnionTxAndRevisionTombstones` | `D-015-1`、`D-015-2` 标 `[x]`；状态升为 `Partially Implemented (W3 Unified Health & pantry.jsonl v2 L1 Verified) · M2 Pending` |
