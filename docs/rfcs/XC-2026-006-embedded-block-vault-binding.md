# [XC-2026-006] 纯 `.md` 内嵌科学块（`cryo_box` / `animal_cage` / `reagent_budget` / `schedule_calendar`）与 Vault 全局真源绑定协议

- **状态**：`Partially Implemented (W3 reagent_budget Binding L1 Verified) · M2 Pending`（Wave 3 已落地 `reagent_budget` 实时 Vault 查询与 `snapshot_at` / `binding_mode:"frozen"` 历史快照冻结；`cryo_box` / `animal_cage` / `schedule_calendar` 全域绑定及 D-XC006-1..4 拍板待续）
- **模板类型**：横切交叉架构协议（`XC-RFC` · 跨科学文档 / LabOps 储藏室与动物房 / 主日历三大域）
- **归属模块**：
  - 科学文档内嵌块模型：`AsterCore/asterdoc/{wave6_labware.go, wave6_calculators.go, schedule_calendar.go, schedule.go}`
  - 公共状态与组件浏览器：`AsterCore/vizui/{wave6_blocks.go, component_browser.go}`
  - 科学文档宿主接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/{wave5_editors.go, wave6_editors.go, view.go}`、`AsterLab/prototypes/mygo-run/vault_host.go`
  - Vault LabOps 存储消费方（底层持久化与合并契约归 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 与 `FS-2026-015/016/017`，本文件**绝不重复定义** `.asterlab/pantry.jsonl` 存储格式）：`AsterLab/prototypes/mygo-run/internal/tools/{pantry_boxes.go, pantry_shelf.go, vivarium.go, vivarium_sprint2.go}`
  - 主日历与实时日程消费方：`AsterLab/prototypes/mygo-run/internal/shell/{calendar.go, calendar_day_view.go}`
- **双向互链关联 RFC**（禁止多头重复定义）：
  - 科学组件族：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（`reagent_budget`）、[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（`cryo_box`、`animal_cage`）、[`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`schedule_calendar`）
  - 独立业务域：[`FS-2026-015`](FS-2026-015-pantry-reagents.md)（试剂库 Pantry）、[`FS-2026-016`](FS-2026-016-cryobox-grid.md)（冻存盒 9×9）、[`FS-2026-017`](FS-2026-017-vivarium-animals.md)（动物房 Vivarium）、[`FS-2026-007`](FS-2026-007-calendar-three-views.md)（三级主日历）、[`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧实时日程）
  - 关联横切协议：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回纯 `.md` 最小字节补丁与 Undo）、[`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（全局计时总线）、[`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)（LabOps 单一真源与订阅总线）、[`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（`@` 跨实体溯源）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（Seal 触发快照永久冻结）
- **对标标杆**：Benchling Entity Linking（实验记录内联实体卡实时映射全局库存/冻存盒/动物队列，并支持实验封存时冻结历史快照）+ Obsidian Dataview / Live Embed（纯 `.md` 内保留可读降级内容，离库依然可读不丢上下文）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "reagent_budget 实时绑定与冻结快照已过 L1；待拍板全实体主权规则并扩展至冻存盒与笼位。"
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
  - id: "D-XC006-1"
    question: "文档内嵌 LabOps 块与 Vault 实体的权威主权？"
    options:
      - "推荐：Vault 为实时真源，.md 存绑定引用 + 只读降级快照"
      - "双向任意互写"
  - id: "D-XC006-2"
    question: "实验完成或封存后绑定块如何对待后续库存变化？"
    options:
      - "推荐：自动固化为历史冻结快照，支持一键对比当前态"
      - "始终显示最新实时库存"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 静态快照 vs 实时绑定业务闭环** | `[~]` W3 部分落地 | **已做（Wave 3）**：`internal/asterdoc/wave6_editors.go` 落地 `resolveReagentBudgetBinding`、`FreezeReagentBudgetSnapshot` 与 `renderReagentBudgetBindingBadge`（设计态经 `LookupPantryReagent` / `MaterialsPantryProvider` + `scimath.Convert` 只读拉取实时库存，量纲不兼容显式警示且不污染 Pantry，缺失实体优雅降级；`snapshot_at` / `binding_mode:"frozen"` / Run / 只读态锁死历史快照）。**待做（M2）**：`cryo_box` / `animal_cage` / `schedule_calendar` 绑定与 D-XC006-1..4 全量收口 | 2026-12-30 |
| **中环 · 桥接接口与防撕裂契约** | `8/8` 已深审 | 校正 `component_browser.go` 路径、补齐 `BindingContract` / `SnapshotFreeze` Go 结构体、live-vs-frozen 状态机、兄弟清扫与六轴矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` `reagent_budget` 已通过 | `internal/asterdoc/reagent_budget_w3_test.go`（`TestReagentBudgetLiveVsFrozenBinding_XC006`）`-race` 全绿；*待 M2 补 `cryo_box` 碰撞 / `animal_cage` 伦理联检 / `schedule_calendar` 双向平移单测* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 实时态 / 漂移提醒态 / 历史冻结态 / 离线缺失态 4 态微胶囊在 4 视口×4 主题 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC006-1** | `P0 · 试剂预算完全脱库` | **`reagent_budget` 从未读取真实 Pantry 库存**：`AsterCore/vizui/component_browser.go:89` 宣称「关联试剂库存余量 · 缺口阻断提醒」，`AsterCore/asterdoc/wave6_calculators.go:179` 定义了 `PantryURI string`，但 `AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:307-337`（`renderReagentBudget`）直接构造 `vizui.ReagentBudgetState`（`AsterCore/vizui/wave6_blocks.go:575`）读取本地 YAML 的静态 `availableStock`，**全仓 `internal/tools/` 零调用对接**。储藏室领用完某抗体后，实验笔记内的 `reagent_budget` 依然显示旧库存充足。 | `reagent_budget` ↔ `FS-2026-015` |
| **G-XC006-2** | `P0 · 冻存盒双脑分裂` | **文档内 `cryo_box` 与储藏室 `PantryBox` 两套世界互不相识**：`AsterCore/asterdoc/wave6_labware.go:26` 的 `CryoBoxModel.BoxID` 仅为纯字符串（默认 `"CRYO-BOX-01"`，`:47`），`internal/asterdoc/wave6_editors.go:96-132`（`renderCryoBox`）直接构造 `vizui.CryoBoxState`（`AsterCore/vizui/wave6_blocks.go:42`），与 `internal/tools/pantry_boxes.go` **零互通**。笔记写入 A1 孔后冷库查不到，冷库 A1 已被占笔记里也零碰撞告警。 | `cryo_box` ↔ `FS-2026-016` |
| **G-XC006-3** | `P0 · 动物笼位孤岛` | **文档内 `animal_cage` 与动物房 `VivariumCage` 完全断链**：`AsterCore/asterdoc/wave6_labware.go:279-286`（`AnimalCageModel`）与 `internal/asterdoc/wave6_editors.go:172-208`（`renderAnimalCage`）构造 `vizui.AnimalCageState`（`AsterCore/vizui/wave6_blocks.go:203`），仅读写 `.md` 局部 YAML，**既未校验该 `CageID`/`AnimalID` 是否在 `.asterlab/pantry.jsonl`（`type:"vivarium"`）中存在或已安乐死/取材，也未同步笼容上限 `MaxPerCage` 与分组归属**。 | `animal_cage` ↔ `FS-2026-017` |
| **G-XC006-4** | `P0 · 纵向日程单向投影撕裂` | **`schedule_calendar` 仅单向投影至主日历，反向拖拽不回写**：`AsterCore/asterdoc/schedule.go:858-875`（Pass 4）已把 `schedule_calendar` 的事件投影进 `proj.Steps` 供主日历展示，但主日历（`FS-2026-007`）与侧栏（`FS-2026-008`）的拖拽写回函数（`vault_host.go`）只认识 `<step>` 标签与 frontmatter `date`，无法写回 `timer@1`；且块内点击 `-1d`/`+1d`（`internal/asterdoc/wave5_editors.go:300-322`）仅调用 `coreasterdoc.ShiftEventDay`，不联动同文档正文 `<step day="N">` 或动物房笼卡里程碑。 | `schedule_calendar` ↔ `FS-2026-007/008` |
| **G-XC006-5** | `P1 · 历史实验封存与动态真源矛盾` | **缺乏「设计态实时联动 vs 执行/封存态冻结快照」的生命周期界定**：若让内嵌块无条件实时覆盖 `.md` 数值，已执行/封存的实验记录会被今天的库存变化篡改，破坏 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 21 CFR Part 11 不可篡改红线。 | 全部 4 类绑定块 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC006-1** | **LabOps 实体（`cryo_box` / `animal_cage` / `reagent_budget`）的权威主权归属** | **A（推荐）· Vault LabOps 为实时态唯一主权真源，`.md` 内嵌块存「绑定引用 + 只读降级快照」**：① 未绑定可独立作本地规划块；② 已绑定在设计态通过 `VaultBindingProvider` 实时拉取并在 `.md` 保留轻量降级快照；③ 写操作分离：改需求量写 `.md`，点击显式动作「一键入盒 / 登记领用 / 同步入动物房」走 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 原子事务并记录 `ExperimentRef`。<br>**B · 文档 `.md` 与 LabOps 双向全自动静默同步**。 | **推荐 A**：消灭双脑分裂，守住不静默扣库存/不静默覆写冷库盒位的安全红线与纯 `.md` 可移植性。 |
| **D-XC006-2** | **文档进入「执行完成 / 电子签章封存（Sealed）」后，绑定块如何对待后续全局库存/盒位变化？** | **A（推荐）· 自动固化为「历史快照（Frozen Snapshot）」并可一键对比当前态**：实验开始执行（或 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 封存）瞬间，将实时余量/批号/盒位/动物状态固化进 `.md` 块快照并标记 `binding_mode: frozen` + `snapshot_at`；此后查阅永远展示当时真实记录，仅在微胶囊提供「查看当前储藏室实时状态 ↗」跳转。<br>**B · 永远展示最新实时库存**。 | **推荐 A**：符合科研记录不可篡改性与 Benchling / GLP 审计原则。 |
| **D-XC006-3** | **`schedule_calendar` 块与正文 `<step>` / 主日历的权威主权与双向写回** | **A（推荐）· `.md` 为唯一真源，双向外科补丁（[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)）**：主日历拖拽投影事件时通过 `SourceBlockID + EventID` 调 `ShiftEventDay`/更新 `time_of_day` 并走 `XC-2026-001` 最小字节补丁写回；块内点 `±1d` 若检测到匹配 `<step>` 则轻提示「同步顺延正文步骤 / 撤销」。<br>**B · 主日历中将 `schedule_calendar` 投影事件标为只读**。 | **推荐 A**：消除主日历“有的能拖、有的拖不动”的割裂感，保持 0 静默副作用。 |
| **D-XC006-4** | **当 `.md` 绑定的 Vault 实体已被删除或跨设备尚未同步到本机时，如何表现？** | **A（推荐）· 克制降级展示本地快照 + 行内「实体未在本库找到」徽标 + 一键重绑**：绝不报错白屏或清空快照，展示保留的降级快照并在标题右侧标「离线快照 · 未连接本库」，提供「重新关联储藏室 / 脱离绑定转为本地表」。<br>**B · 红色报错阻断渲染**。 | **推荐 A**：保证把 `.md` 发给合作者或换电脑打开时依然 100% 优雅可读。 |

---

## 1. 四类内嵌块的统一绑定矩阵（权威边界，禁止子 RFC 重复定义）

| 内嵌科学块 | 所属族 RFC | 对接 Vault 全局真源 | 绑定锚点字段（纯 `.md`） | 实时拉取（Read Projection） | 显式写回动作（Explicit Commit） | 防护红线 |
|---|---|---|---|---|---|---|
| **`reagent_budget`** | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | `.asterlab/pantry.jsonl`（[`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)） | `pantry_uri`（`pantry://item/<id>` 或 `labelCode`） | 实时库存 `remainingQty`、`unit`、`lotNo`、过期/低库存 `HealthFlags` | 「从储藏室刷新快照」「一键登记领用（走 `XC-2026-003` v2 `type:"tx"` + `ExperimentRef`）」 | 缺口且 `critical: true` 阻断启动 Run；编辑需求量绝不静默扣库存；过期试剂即便余量够也标阻断警告 |
| **`cryo_box`** | [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) | `.asterlab/pantry.jsonl` `type:"box"`（[`FS-2026-016`](FS-2026-016-cryobox-grid.md)） | `vault_box_id`（`PantryBox.ID`）+ `binding_mode` | 实时 9×9/10×10 网格占用、温区/液氮罐路径、目标孔碰撞检测 | 「提交入盒（碰撞硬拦）」「在冻存盒中定位（30s 聚光灯 ↗）」 | 严禁把计划放入的管静默覆写冷库已有占位管；提交前强制跑 `ParseBoxSlot` 与占位碰撞校验 |
| **`animal_cage`** | [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) | `.asterlab/pantry.jsonl` `type:"vivarium"`（[`FS-2026-017`](FS-2026-017-vivarium-animals.md)） | `vivarium_cage_ids[]` / `animal_ids[]` | 实时在笼个体、品系/性别/体重、在笼数 vs `MaxPerCage`、已取材/安乐死状态 | 「从动物房导入笼位队列」「同步分组标签至笼卡」「跳转动物房笼卡 ↗」 | 已终末取材/移出动物不可选入新实验；实有 + 计划超 `MaxPerCage` 硬阻断；混性别非繁育笼强警示 |
| **`schedule_calendar`** | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | 本 `.md` 自身（双向同步 [`FS-2026-007`](FS-2026-007-calendar-three-views.md) & [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)） | `id` + `events[].id` + frontmatter `date`（D0 锚点） | 主日历/侧栏实时消费 `schedule.go:858-875` Pass 4 投影 | 主日历拖改 → [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) 最小字节补丁调 `ShiftEventDay`；块内 `±1d` → 提示联动正文 `<step>` | 必须用 `time.Local` 解析 frontmatter `date`；`ShiftEventDay` 严禁负偏移倒挂 |

---

## 2. 精确 `live-vs-frozen` 状态机

```text
                       ┌────────────────────────────┐
                       │      BindingLocal          │
                       │ (无 vault_ref / 纯草稿块)   │
                       └─────────────┬──────────────┘
                                     │ 用户绑定实体 (Bind)
                                     ▼
   实体删除 / 离线缺失  ┌────────────────────────────┐  检测到 liveHash ≠ snapshotHash
  ┌──────────────────► │     BindingLiveSynced      │ ──────────────────────────────┐
  │                    │ (实时拉取且与快照哈希一致)  │                               ▼
  │  ┌──────────────── └───────▲──────────┬─────────┘              ┌────────────────────────────┐
  │  │ 重绑 / 同步恢复          │ 显式刷新  │ Run 启动 /             │    BindingLiveDrifted      │
  │  │                         │ 快照      │ XC-2026-012 Seal       │ (实时态变化，显示漂移微胶囊)│
┌─┴──┴─────────────┐           │          │ (单向不可逆于封存)      └──────────────┬─────────────┘
│  BindingMissing  │           └──────────┼──────────────────────────────────────┘
│ (保留快照 · 可重绑)│                      │ 固化 SnapshotFreeze（写 snapshot_at + digest）
└──────────────────┘                      ▼
                               ┌────────────────────────────┐
                               │       BindingFrozen        │
                               │ (锁定历史快照 · 只读展示)   │
                               └────────────────────────────┘
```

| 源状态 | 触发事件 | 守卫条件 | 目标状态 | 副作用（零静默篡改） |
|---|---|---|---|---|
| `BindingLocal` | 用户选择关联 Pantry/Box/Cage | 实体存在于当前 Vault | `BindingLiveSynced` | 写 `binding_mode: live` + `vault_ref` + 初次 `SnapshotFreeze`（经 `XC-2026-001`） |
| `BindingLiveSynced` | 收到 `LabOpsProjectionBus` 变更事件 | 实体仍存在且 `liveHash != snapshotHash` | `BindingLiveDrifted` | 仅更新内存投影与漂移微胶囊，**0 字节改写 `.md`** |
| `BindingLiveDrifted` | 用户点击「刷新对比 → 接受最新」 | 文档未封存且非 `ModeRun` | `BindingLiveSynced` | 更新 `.md` 降级快照 + `snapshot_digest`（单步 `Ctrl+Z` 可撤回） |
| `BindingLiveSynced` / `BindingLiveDrifted` | 收到 `LabOpsProjectionBus` 变更事件 | 绑定 ID 在 Vault 中已不存在/删除 | `BindingMissing` | 保留旧快照渲染，标题旁显示「离线快照 · 未连接本库」 |
| `BindingLiveSynced` / `BindingLiveDrifted` | 文档启动 Run 记录或触发 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) Seal | — | `BindingFrozen` | **原子写入 `SnapshotFreeze`（`binding_mode: frozen`、`snapshot_at`、`snapshot_digest`、`sealed_ref`）** |
| `BindingFrozen` | 后续储藏室领用/盒位移动/动物离笼 | 任何时候 | `BindingFrozen`（不变） | 历史展示 100% 不动；仅允许点击微胶囊「查看当前储藏室实时状态 ↗」 |
| `BindingFrozen` | Run 取消且未 Seal，用户显式点「恢复实时联动」 | `!doc.IsSealed()`（**Seal 后硬禁解冻**） | `BindingLiveDrifted` | 重新拉取当前态对比，产生 1 条 Undo |

---

## 3. 中环：`BindingContract`、`SnapshotFreeze` 与 `VaultBindingProvider` Go 契约

```go
// AsterLab/prototypes/mygo-run/internal/asterdoc/vault_binding.go
// 严禁 asterdoc 直接 import internal/tools（保持包边界单向清晰），统一通过接口注入。

type BindingStatus uint8

const (
	BindingLocal       BindingStatus = iota // 纯本地规划块，未关联 Vault
	BindingLiveSynced                       // 实时已连接且与快照哈希一致
	BindingLiveDrifted                      // 实时态与上次快照存在差异（他人领用/盒位被占）
	BindingFrozen                           // 实验已执行/封存，锁定历史快照
	BindingMissing                          // 绑定的 Vault ID 在当前库不存在（离线/已删）
)

type BindingTargetKind string

const (
	BindReagent  BindingTargetKind = "reagent"
	BindCryoBox  BindingTargetKind = "cryo_box"
	BindVivarium BindingTargetKind = "vivarium"
)

// BindingContract 为纯 `.md` 块与 Vault 实体之间的权威绑定描述（随块 YAML 持久化）。
type BindingContract struct {
	TargetKind     BindingTargetKind `json:"targetKind" yaml:"target_kind,omitempty"`
	Mode           string            `json:"mode" yaml:"binding_mode,omitempty"` // "local" | "live" | "frozen"
	VaultURI       string            `json:"vaultURI" yaml:"vault_uri,omitempty"`
	BoxID          string            `json:"boxID,omitempty" yaml:"vault_box_id,omitempty"`
	VivariumCages  []string          `json:"vivariumCages,omitempty" yaml:"vivarium_cage_ids,omitempty"`
	Freeze         *SnapshotFreeze   `json:"freeze,omitempty" yaml:"snapshot_freeze,omitempty"`
}

// SnapshotFreeze 在 Bind 初次同步、显式刷新快照、启动 Run 或 XC-2026-012 Seal 时固化。
type SnapshotFreeze struct {
	SnapshotAt     string `json:"snapshotAt" yaml:"snapshot_at"`         // RFC3339 本地时区
	SnapshotDigest string `json:"snapshotDigest" yaml:"snapshot_digest"` // sha256(canonical JSON)
	Reason         string `json:"reason" yaml:"snapshot_reason"`         // "bind" | "refresh" | "run_start" | "seal"
	StoreRevision  uint64 `json:"storeRevision" yaml:"store_rev"`        // 固化瞬间的 LabOpsProjectionBus 版本号
	SealedByRef    string `json:"sealedByRef,omitempty" yaml:"sealed_ref,omitempty"`
	ReadOnlyLocked bool   `json:"readOnlyLocked" yaml:"read_only_locked"`
}

type LiveReagentStock struct {
	ItemID       string
	Name         string
	RemainingQty float64
	Unit         string
	LotNo        string
	Expired      bool
	NearExpiry   bool
	LowStock     bool
	Depleted     bool
	ContentHash  string
}

type LiveCryoBoxSnapshot struct {
	BoxID        string
	BoxName      string
	ZoneLabel    string // e.g. "-80°C · 样本盒#4"
	Rows, Cols   int
	OccupiedSlot map[string]string // "A1" -> "HeLa-P3 (Lot#26A)"
	ContentHash  string
}

type LiveVivariumCageSnapshot struct {
	CageID      string
	MaxPerCage  int
	Animals     []LiveVivariumAnimal
	ContentHash string
}

type LiveVivariumAnimal struct {
	AnimalID string
	Sex      string
	WeightG  float64
	Status   string // "active" | "harvested" | "deceased"
	Group    string
}

type BudgetDispenseReq struct {
	ItemID   string
	Delta    float64
	Unit     string
	Operator string
	Note     string
}

type CryoSlotPlacement struct {
	Slot       string
	SampleID   string
	CellLine   string
	Passage    string
	FreezeDate string
}

// VaultBindingProvider 由 vault_host.go 注入 asterdoc.View，单向提供实时投影与显式事务入口。
type VaultBindingProvider interface {
	StoreRevision() uint64
	ResolveReagentStock(pantryURI string) (LiveReagentStock, bool)
	ResolveCryoBox(boxID string) (LiveCryoBoxSnapshot, bool)
	ResolveVivariumCage(cageID string) (LiveVivariumCageSnapshot, bool)

	// 显式用户动作（全部产生原子 5s Undo Toast + ExperimentRef 双向溯源）
	CommitBudgetDispense(expPath string, items []BudgetDispenseReq) error
	CommitCryoBoxPlacement(expPath, boxID string, placements []CryoSlotPlacement) error
	FreezeBlockForSeal(expPath, blockID, reason, sealedRef string) (SnapshotFreeze, error)
	OpenInVaultSurface(targetURI string) // 跳转储藏室/冻存盒 30s 聚光灯/动物房笼卡
}
```

### 纯 `.md` 兼容与降级规则（增量字段）

| # | 新增可选键（严格向后兼容） | 适用块 | 默认值 | 说明 |
|---|---|---|---|---|
| 1 | `binding_mode: local \| live \| frozen` | `reagent_budget` / `cryo_box` / `animal_cage` | 有锚点键视为 `live`，否则 `local` | 封存或启动 Run 时单向切换 `frozen` |
| 2 | `snapshot_at` / `snapshot_digest` / `snapshot_reason` | 同上 | 空 | 本地时区 RFC3339 与规范摘要 |
| 3 | `vault_box_id: "<PantryBox.ID>"` | `cryo_box` | 空 | ID 优先、名称次优精确匹配；多命中弹窗指定，**绝不静默取第 0 个** |
| 4 | `vivarium_cage_ids: [...]` | `animal_cage` | 空 | 与 `.asterlab/pantry.jsonl` `type:"vivarium"` 笼卡 ID 强绑定 |

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 量纲冲突保真不覆写 | `SCI-001.3`, `SCI-002.5` | `reagent_budget` 等实时绑定遇到 Pantry 与块内单位不兼容（如 `g` vs `mL`）时，**严禁覆盖原快照数值**，仅递增 `UnitMismatches` 并如实标注单位冲突 |
| 执行/封存态强制冻结 | `SCI-005.3` | 仅可编辑设计态允许拉取实时 Vault 真源；Run 与 Sealed 态严格读取冻结快照，防止日后库存波动篡改历史实验预算与记录 |
| 零 URI 泄漏 | `SCI-005.2` | 绑定行库存改为只读展示，UI 文案只显试剂名与数值，禁露 `pantry://` 或 `库存://` |

---

## 4. 兄弟清扫与六轴组合防冲突矩阵

### 横向兄弟清扫
- 统一清扫 `internal/asterdoc/wave6_editors.go` 中的 `renderCryoBox`（`:96`）、`renderAnimalCage`（`:172`）、`renderReagentBudget`（`:307`），接入同一个 `resolveBindingBadge(status, driftCount)` 状态微胶囊组件与 `VaultBindingProvider`。
- 同步对齐 `internal/asterdoc/wave5_editors.go:300-322`（`schedule_calendar` 的 `-1d`/`+1d`）与主日历（`FS-2026-007`）/侧栏（`FS-2026-008`）反向拖拽入口。

### 六轴组合交叉矩阵
| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（`/`、底部 `+`、AsterNous 写入） | 新插入块默认 `BindingLocal`，不强迫立即绑定；一旦选定实体即转 `BindingLiveSynced`，光标绝不误展开源码 | `TestXC006_InsertStartsLocalAndBindsCleanly` |
| **2. × 跨块拖拽与高度差** | 绑定状态微胶囊固定高度槽位（`MinHeight`），漂移提示出现不造成垂直抖动；拖拽冻结期暂停 `LabOpsProjectionBus` 子树重绘 | `TestXC006_DriftBadgeZeroLayoutJitter` |
| **3. × 块内回写 × 外层重绘** | 内嵌块仅订阅自身关心实体 ID 的投影哈希，**绝不触发外层 `editor.Buffer.Reset` 或重建整篇文档子树** | `TestXC006_SelectiveSubscriptionNoFocusLoss` |
| **4. × `<step>` 嵌套与边界** | `schedule_calendar` 或 `reagent_budget` 嵌在 `<step>` 内时，双向补丁精准限定在该块围栏范围，绝不破坏 `</step>` | `TestXC006_ScheduleCalendarBidirectionalShift` |
| **5. × Run 态 / Seal / Undo** | Run 启动或 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) Seal 后自动冻结 `BindingFrozen`；仅 Run 态允许显式「登记实际领用」写 `pantry.jsonl` `tx`；Seal 后硬禁解冻 | `TestXC006_ReagentBudgetLiveShortageBlocksRun` |
| **6. × 4 视口极端宽度 / 离线** | 402px 窄屏下微胶囊单行截断不折散；离库打开 `.md` 保持 `BindingMissing` 降级快照可读 | `TestXC006_MissingEntityGracefulFallback` |

---

## 5. 内环验收门禁（L1 + L2）

- [ ] **L1 库存联动与阻断单测（`TestXC006_ReagentBudgetLiveShortageBlocksRun`）**：Pantry 某关键试剂余量从 `50 mL` 扣至 `5 mL`，文档需 `20 mL`，断言同帧标红阻断且无法静默启动 Run；Seal 后扣清 Pantry，断言历史快照保持 `50 mL` 不被篡改。
- [ ] **L1 冻存盒碰撞拦截单测（`TestXC006_CryoBoxSlotCollisionGuard`）**：冷库 `box-80` 的 `A1` 已存他管，文档 `cryo_box` 计划写入 `A1` 点「提交入盒」，断言硬拦并提示冲突坐标 `A1` 与推荐空槽，零覆盖。
- [ ] **L1 动物房状态联检单测（`TestXC006_AnimalCageHarvestedAnimalBlocked`）**：动物房中 `M-03` 已终末取材，文档绑定该笼时显式警示且不计入有效独立 `n`。
- [ ] **L1 日程双向外科补丁单测（`TestXC006_ScheduleCalendarBidirectionalShift`）**：主日历拖拽 `D3` 事件推迟 1 天，断言 `timer@1` 块内 `D3 → D4` 原子写回 `.md`、`Ctrl+Z` 单步完整恢复、光标不丢。
- [ ] **L1 状态机边界测**：`TestXC006_MissingEntityGracefulFallback` 与 `TestXC006_SelectiveSubscriptionNoFocusLoss` 全绿。
- [ ] **L2 实机验收**：4 主题 × 4 视口下核查 4 类绑定块的 `实时已同步 / 存在漂移 / 历史快照 / 离线未找到` 四态胶囊与一键跳转聚光灯体验。

---

## 6. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 交叉架构拆分 | 审计 `FS-2026-005A/B/E` 与 `FS-2026-015/016/017` 发现 4 类内嵌块名义关联实则完全孤岛 | `wave6_editors.go:96, 172, 307` 仅读写本地 YAML，`schedule.go:858` 仅单向投影 | 统一 4 类绑定块微胶囊与 `VaultBindingProvider` 注入契约 | 立项 `TestXC006_*` 4 项主测 | 独立拆出 `XC-2026-006` 并双向互链 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 `reagent_budget` 绑定落地**：`internal/asterdoc/wave6_editors.go` 新增 `resolveReagentBudgetBinding`、`FreezeReagentBudgetSnapshot` 与 `renderReagentBudgetBindingBadge`（设计态实时 `LookupPantryReagent` + `scimath.Convert` 不变异 Pantry、缺失降级、量纲不兼容显式标注；`snapshot_at`/`binding_mode:"frozen"`/Run/只读态严格锁死历史快照）；`cryo_box`/`animal_cage`/`schedule_calendar` 留 M2 | — | `internal/asterdoc/wave6_editors.go` | `TestReagentBudgetLiveVsFrozenBinding_XC006` | 标为 `Partially Implemented (W3 reagent_budget Binding L1 Verified) · M2 Pending`（决策项保持开放待全域收敛） |
