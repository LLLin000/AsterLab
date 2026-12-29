# [XC-2026-006] 纯 `.md` 内嵌科学块（`cryo_box` / `animal_cage` / `reagent_budget` / `schedule_calendar`）与 Vault 全局真源绑定协议

- **状态**：`Audited · Needs User Decisions`（横切交叉机制独立拆分 RFC，待用户拍板 §0.5 决策项后进入实施）
- **模板类型**：横切交叉架构协议（`XC-RFC` · 跨科学文档 / LabOps 储藏室与动物房 / 主日历三大域）
- **归属模块**：
  - 科学文档内嵌块模型：`AsterCore/asterdoc/{wave6_labware.go, wave6_calculators.go, schedule_calendar.go, schedule.go}`
  - 科学文档宿主接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/{wave5_editors.go, wave6_editors.go, view.go}`、`AsterLab/prototypes/mygo-run/vault_host.go`
  - Vault LabOps 存储消费方（底层持久化与合并契约归 `FS-2026-015/016/017` 与 LabOps 横切 RFC，本文件**绝不重复定义** `.asterlab/pantry.jsonl` / `vivarium.jsonl` 存储格式）：`AsterLab/prototypes/mygo-run/internal/tools/{pantry_boxes.go, pantry_shelf.go, vivarium.go, vivarium_sprint2.go}`
  - 主日历与实时日程消费方：`AsterLab/prototypes/mygo-run/internal/shell/{calendar.go, calendar_day_view.go}`
- **双向互链关联 RFC**（禁止多头重复定义）：
  - 科学组件族：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（`reagent_budget`）、[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（`cryo_box`、`animal_cage`）、[`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`schedule_calendar`）
  - 独立业务域：[`FS-2026-015`](FS-2026-015-pantry-reagents.md)（试剂库 Pantry）、[`FS-2026-016`](FS-2026-016-cryobox-grid.md)（冻存盒 9×9）、`FS-2026-017`（动物房 Vivarium）、[`FS-2026-007`](FS-2026-007-calendar-three-views.md)（三级主日历）、[`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧实时日程）
  - 关联横切协议：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回纯 `.md` 最小字节补丁与 Undo）、[`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（全局计时总线）、LabOps 持久化与 `@实体` 溯源横切协议（见 `rfc-arch-labops` 的 `XC-2026-003`/`XC-2026-004`）
- **对标标杆**：Benchling Entity Linking（实验记录内联实体卡实时映射全局库存/冻存盒/动物队列，并支持实验封存时冻结历史快照）+ Obsidian Dataview / Live Embed（纯 `.md` 内保留可读降级内容，离库依然可读不丢上下文）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 静态快照 vs 实时绑定业务闭环** | `[~]` 已深审待拍板 | 界定 4 类内嵌块与 Vault 真源的权威主权（谁是真源、何时快照冻结、冲突如何消解，待拍板 D-XC006-1..4） | 2026-12-29 |
| **中环 · 桥接接口与防撕裂契约** | `8/8` 已深审 | 定位 4 类组件“名义关联实则完全孤岛”的全部源码断链，设计统一 `VaultBindingProvider` 只读投影 + 显式动作写回 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | `reagent_budget` 实时余量校验、`cryo_box` 冲突防撞、`animal_cage` 伦理联检、`schedule_calendar` 双向平移单测 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 实时态 / 漂移提醒态 / 历史冻结态 / 离线缺失态 4 态微胶囊在 4 视口×4 主题 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC006-1** | `P0 · 试剂预算完全脱库` | **`reagent_budget` 从未读取真实 Pantry 库存**：`component_browser.go:89` 宣称「关联试剂库存余量 · 缺口阻断提醒」，`AsterCore/asterdoc/wave6_calculators.go:179` 定义了 `PantryURI string`，但 `AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:307-337`（`renderReagentBudget`）直接解析本地 YAML 的硬编码 `available_stock` 静态数字，**全仓 `internal/tools/` 零调用对接**。用户在储藏室领用完某抗体后，实验笔记内的 `reagent_budget` 依然显示旧库存充足，完全起不到缺口阻断作用。 | `reagent_budget` ↔ `FS-2026-015` |
| **G-XC006-2** | `P0 · 冻存盒双脑分裂` | **文档内 `cryo_box` 与储藏室 `PantryBox` 两套世界互不相识**：`wave6_labware.go:26` 的 `CryoBoxModel.BoxID` 仅为纯字符串（默认 `"CRYO-BOX-01"`），`wave6_editors.go:96-132` 与 `internal/tools/pantry_boxes.go` **零互通**。科研人员把实验收获的细胞/组织写入笔记内 `cryo_box` A1 孔后，去冷库冻存盒（`FS-2026-016`）根本查不到该管；反过来冷库里 A1 孔早已放了别的样本，笔记里也零碰撞告警。 | `cryo_box` ↔ `FS-2026-016` |
| **G-XC006-3** | `P0 · 动物笼位孤岛` | **文档内 `animal_cage` 与动物房 `VivariumCage` 完全断链**：`wave6_labware.go:269-286`（`AnimalCageModel`）与 `wave6_editors.go:172-208` 仅读写 `.md` 局部 YAML，**既未校验该 `CageID`/`AnimalID` 是否在 `.asterlab/vivarium.jsonl` 中存在或已安乐死/取材，也未向动物房同步笼容上限（`MaxPerCage`）与分组归属**。 | `animal_cage` ↔ `FS-2026-017` |
| **G-XC006-4** | `P0 · 纵向日程单向投影撕裂` | **`schedule_calendar` 仅单向投影至主日历，反向拖拽不回写**：`AsterCore/asterdoc/schedule.go:858`（Pass 4）已把 `schedule_calendar` 的 `phases` 投影进 `proj.Steps` 供主日历展示，但主日历（`FS-2026-007`）与侧栏（`FS-2026-008`）的拖拽写回函数（`vault_host.go`）只认识 `<step>` 标签与 frontmatter `date`，**拖改由 `schedule_calendar` 投影出来的事件无法写回 `timer@1` 的 `day_offset`/`time_of_day`**；且块内点击 `+1d`/`-1d`（`wave5_editors.go:300-317`）仅修改 `timer@1`，不联动该文档正文同天 `<step day="3">` 或关联动物房笼卡里程碑。 | `schedule_calendar` ↔ `FS-2026-007/008` |
| **G-XC006-5** | `P1 · 历史实验封存与动态真源矛盾` | **缺乏「设计态实时联动 vs 执行/封存态冻结快照」的生命周期界定**：如果直接让所有内嵌块无条件实时覆盖 `.md` 内的数值，那么 3 个月前已完成/封存的实验记录里的「当时可用库存」或「当时冻存盒布局」会因为今天别人领走了试剂而被篡改，破坏科研审计留痕（21 CFR Part 11）。 | 全部 4 类绑定块 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC006-1** | **LabOps 实体（`cryo_box` / `animal_cage` / `reagent_budget`）的权威主权归属** | **A（推荐）· Vault LabOps 为实时态唯一主权真源，`.md` 内嵌块存「绑定引用 + 只读降级快照」**：<br>① **未绑定（纯规划草稿）**：可独立作为 `.md` 本地规划块存在；<br>② **已绑定（带 `vault_ref` / `pantry_uri` / `box_id` / `cage_id`）**：设计态渲染时通过 `VaultBindingProvider` **实时拉取**最新余量/槽位/动物状态展示，并在 `.md` 中保留上次同步的轻量摘要快照（确保脱机/用 Obsidian 打开 `.md` 仍可读）；<br>③ **写操作明确分离**：笔记内改「需求量 / 计划放哪孔」写 `.md`；点击显式动作「一键入盒 / 登记领用 / 同步入动物房」走 LabOps 原子事务（`pantry.jsonl` / `vivarium.jsonl`）并记录 `ExperimentRef` 双向溯源，绝不静默篡改全局库！<br>**B · 文档 `.md` 与 LabOps 双向全自动静默同步**（易引发多篇笔记互相覆盖全局库存/盒位，且违反铁律 3）。 | **推荐 A**：物理消灭双脑分裂，同时守住「不静默扣库存/不静默覆写冷库盒位」的安全红线与纯 `.md` 可移植性。 |
| **D-XC006-2** | **文档进入「执行完成 / 电子签章封存（Sealed）」后，绑定块如何对待后续的全局库存/盒位变化？** | **A（推荐）· 自动固化为「历史快照（Frozen Snapshot）」并可一键对比当前态**：实验开始执行（或封存）瞬间，将绑定实体的实时余量/批号/盒位/动物状态固化进 `.md` 块快照并标记 `snapshot_mode: frozen` + `snapshot_at`；此后查阅该历史实验时永远展示「实验当时的真实记录」，仅在顶部微胶囊提供「查看当前储藏室实时状态 ↗」跳转，绝不拿今天的库存篡改昨天的实验记录。<br>**B · 永远展示最新实时库存**。 | **推荐 A**：符合科研记录不可篡改性与 Benchling / GLP 审计原则。 |
| **D-XC006-3** | **`schedule_calendar` 块与正文 `<step>` / 主日历的权威主权与双向写回** | **A（推荐）· `.md` 为唯一真源，双向外科补丁（`XC-2026-001`）**：`schedule_calendar` 的真源就在本 `.md` 块内；在主日历（`FS-2026-007`）或侧栏（`FS-2026-008`）拖拽该块投影出的日程事件时，通过 `SourceBlockID + EventID` 路由调用 `ShiftEventDay` / 更新 `time_of_day` 并走 `XC-2026-001` 最小字节补丁写回该 `timer@1` 块；在块内点 `+1d/-1d` 若检测到同文档存在匹配 `day="N"` 的 `<step>`，右上角轻提示附带「同步顺延正文步骤 / 撤销」而非静默改写。<br>**B · 主日历中将 `schedule_calendar` 投影事件标为只读，必须回到笔记内修改**。 | **推荐 A**：消除主日历里“有的块能拖、有的块拖不动”的割裂感，同时保持 0 静默副作用。 |
| **D-XC006-4** | **当 `.md` 绑定的 Vault 实体已被删除或跨设备尚未同步到本机时，如何表现？** | **A（推荐）· 克制降级展示本地快照 + 行内「实体未在本库找到」徽标 + 一键重绑**：绝不报错白屏或清空快照，展示 `.md` 中保留的降级快照并在标题右侧以中性徽标标示「离线快照 · 未连接本库」，提供「重新关联储藏室 / 脱离绑定转为本地表」。<br>**B · 红色报错阻断渲染**。 | **推荐 A**：保证把 `.md` 发给合作者或换电脑打开时依然 100% 优雅可读。 |

---

## 1. 四类内嵌块的统一绑定矩阵（权威边界，禁止子 RFC 重复定义）

| 内嵌科学块 | 所属族 RFC | 对接 Vault 全局真源 | 绑定锚点字段（纯 `.md`） | 实时拉取（Read Projection） | 显式写回动作（Explicit Commit） | 防护红线 |
|---|---|---|---|---|---|---|
| **`reagent_budget`** | `FS-2026-005A` | `.asterlab/pantry.jsonl`（`FS-2026-015`） | `pantry_uri`（`pantry://item/<id>` 或 `labelCode`） | 实时库存 `remainingQty`、`unit`、`lotNo`、过期/低库存 `HealthFlags` | 「从储藏室刷新快照」「一键登记领用（走 `FS-2026-015` 扣减管线 + `ExperimentRef`）」 | 缺口且 `critical: true` 阻断启动 Run；编辑需求量绝不静默扣库存；过期试剂即便余量够也标阻断警告 |
| **`cryo_box`** | `FS-2026-005B` | `.asterlab/pantry.jsonl` `type:"box"`（`FS-2026-016`） | `vault_box_id`（关联 `PantryBox.ID`）+ `binding_mode: live\|snapshot\|local` | 实时 9×9/10×10 网格占用、温区/液氮罐路径、目标孔碰撞检测 | 「提交入盒（调用 `PlaceReagentInBox` + 碰撞硬拦）」「在冻存盒中定位（30 秒聚光灯 ↗）」 | 严禁把笔记中计划放入的管静默覆写冷库已有占位管；提交前强制跑 `ParseBoxSlot` 与占位碰撞校验 |
| **`animal_cage`** | `FS-2026-005B` | `.asterlab/vivarium.jsonl`（`FS-2026-017`） | `vivarium_cage_ids[]` / `animal_ids[]` | 实时在笼个体、品系/性别/体重、在笼数 vs 伦理上限 `MaxPerCage`、已取材/安乐死状态 | 「从动物房导入笼位队列」「同步分组标签至笼卡」「跳转动物房笼卡 ↗」 | 已终末取材/已移出动物不可被新实验选入；笼内实有 + 计划合笼超 `MaxPerCage` 硬阻断；混性别非繁育笼强警示 |
| **`schedule_calendar`** | `FS-2026-005E` | 本 `.md` 自身（双向同步 `FS-2026-007` 主日历 & `FS-2026-008` 实时侧栏） | `id` + `phases[].event_id` + 文档 frontmatter `date`（作为 D0 绝对日期锚点） | 主日历/侧栏实时消费 `schedule.go:858` 投影（`D0 + day_offset` → 真实本地 `YYYY-MM-DD`） | 主日历拖改 → `XC-2026-001` 外科补丁调 `ShiftEventDay`/`time_of_day`；块内 `±1d` → 刷新日历并提示是否联动正文 `<step>` | 必须用 `time.Local` 解析 frontmatter `date`；`ShiftEventDay` 严禁产生负偏移倒挂（`ev.DayOffset < parent.DayOffset` 硬阻断） |

---

## 2. 中环：统一只读投影 + 显式提交 Go 接口契约

```go
// AsterLab/prototypes/mygo-run/internal/asterdoc/vault_binding.go
// 严禁 asterdoc 直接 import internal/tools（保持包边界单向清晰），统一通过回调/接口注入！

type BindingStatus uint8

const (
	BindingLocal    BindingStatus = iota // 纯本地规划块，未关联 Vault
	BindingLiveSynced                    // 实时已连接且与快照一致
	BindingLiveDrifted                   // 实时态与上次快照存在差异（如库存被他人领用/盒位被占）
	BindingFrozen                        // 实验已执行/封存，锁定历史快照
	BindingMissing                       // 绑定的 Vault ID 在当前库中不存在（离线/已删）
)

type LiveReagentStock struct {
	ItemID        string
	Name          string
	RemainingQty  float64
	Unit          string
	LotNo         string
	Expired       bool
	NearExpiry    bool
	LowStock      bool
	Depleted      bool
}

type LiveCryoBoxSnapshot struct {
	BoxID        string
	BoxName      string
	ZoneLabel    string // e.g. "-80°C · 样本盒#4"
	Rows, Cols   int
	OccupiedSlot map[string]string // "A1" -> "HeLa-P3 (Lot#26A)"
}

type LiveVivariumCageSnapshot struct {
	CageID      string
	MaxPerCage  int
	Animals     []LiveVivariumAnimal
}

type LiveVivariumAnimal struct {
	AnimalID string
	Sex      string
	WeightG  float64
	Status   string // "active" | "harvested" | "deceased"
	Group    string
}

// VaultBindingProvider 由 vault_host.go 注入 asterdoc.View，单向提供实时投影与显式事务入口。
type VaultBindingProvider interface {
	ResolveReagentStock(pantryURI string) (LiveReagentStock, bool)
	ResolveCryoBox(boxID string) (LiveCryoBoxSnapshot, bool)
	ResolveVivariumCage(cageID string) (LiveVivariumCageSnapshot, bool)

	// 显式用户动作（全部产生原子 Undo Toast + ExperimentRef 双向溯源）
	CommitBudgetDispense(expPath string, items []BudgetDispenseReq) error
	CommitCryoBoxPlacement(expPath, boxID string, placements []CryoSlotPlacement) error
	OpenInVaultSurface(targetURI string) // 跳转至储藏室/冻存盒聚光灯/动物房笼卡
}
```

### 纯 `.md` 兼容与降级规则（8 列 Schema 增量字段）

| # | 新增可选键（严格向后兼容） | 适用块 | 默认值 | 说明 |
|---|---|---|---|---|
| 1 | `binding_mode: local \| live \| frozen` | `reagent_budget` / `cryo_box` / `animal_cage` | 未写时：有 `pantry_uri`/`vault_box_id`/`vivarium_cage_ids` 视为 `live`，否则 `local` | 封存或完成 Run 时自动切换为 `frozen` |
| 2 | `snapshot_at: "2026-12-29T14:30:00+08:00"` | 同上 | 空 | 本地时区 RFC3339，标明快照固化时刻 |
| 3 | `vault_box_id: "<PantryBox.ID>"` | `cryo_box`（存于 `plate@1` `layers.vault_box_id["A1"]`） | 空 | 兼容历史仅写人类可读 `BoxID`（按 ID 优先、名称次优精确匹配，多命中时弹窗要求显式指定，**绝不静默取第 0 个**） |
| 4 | `vivarium_cage_ids: [...]` | `animal_cage`（存于 `plate@1` `layers.vivarium_cage_id`） | 空 | 与 `.asterlab/vivarium.jsonl` 笼卡 ID 强绑定 |

---

## 3. 兄弟清扫与六轴组合红线

1. **防重绘死循环**：储藏室/动物房变更通过 `syncPantryAndVivariumToShell()` 递增单一 `vaultLabOpsRevSig`；内嵌绑定块只订阅自身关心的 `ItemID/BoxID/CageID` 投影哈希，**绝不触发外层 `editor.Buffer.Reset` 或重建整篇文档子树**（复用 `FS-2026-005` §3.1 隔离机制）。
2. **禁止隐式覆盖用户编辑**：当检测到 `BindingLiveDrifted`（例如另一同事刚把冻存盒 `A1` 占了），块顶显示中性漂移胶囊「储藏室已更新 · 1 处槽位冲突 [刷新对比]」，**绝不静默改写用户当前 `.md` 源码**。
3. **Run 态与封存态安全**：一旦文档进入 `ModeRun` 且启动记录（或 21 CFR Part 11 `Sealed`），绑定块不再随后台库存变化而变动历史数值，但 `reagent_budget` 允许在 Run 态点击「登记实际领用」将实际用量记入 `pantry.jsonl` `type:"tx"` 并绑定 `ExperimentRef`。

---

## 4. 内环验收门禁（L1 + L2）

- [ ] **L1 库存联动与阻断单测（`TestXC006_ReagentBudgetLiveShortageBlocksRun`）**：Pantry 某关键试剂余量从 `50 mL` 扣至 `5 mL`，文档内需 `20 mL`，断言 `reagent_budget` 同帧标红阻断且无法在未处理缺口前静默启动 Run；文档封存后扣清 Pantry，断言历史文档快照保持 `50 mL` 不被篡改。
- [ ] **L1 冻存盒碰撞拦截单测（`TestXC006_CryoBoxSlotCollisionGuard`）**：冷库 `box-80` 的 `A1` 已存他管，文档 `cryo_box` 计划向 `A1` 存入新细胞株并点「提交入盒」，断言硬拦并提示冲突坐标 `A1` 与推荐空槽，零覆盖。
- [ ] **L1 动物房状态联检单测（`TestXC006_AnimalCageHarvestedAnimalBlocked`）**：动物房中 `M-03` 已标记终末取材，文档 `animal_cage` 绑定该笼时显式警示 `M-03 已离笼/取材`，且不计入有效独立 `n`。
- [ ] **L1 日程双向外科补丁单测（`TestXC006_ScheduleCalendarBidirectionalShift`）**：主日历拖拽 `schedule_calendar` 的 `D3` 事件推迟 1 天，断言 `timer@1` 块内 `D3 → D4` 且级联 `D7 → D8` 原子写回 `.md`、`Ctrl+Z` 单步完整恢复、编辑器光标不丢。
- [ ] **L2 实机验收**：在 4 主题 × 4 视口下核查 4 类绑定块的 `实时已同步 / 存在漂移 / 历史快照 / 离线未找到` 四态胶囊与一键跳转聚光灯体验。
