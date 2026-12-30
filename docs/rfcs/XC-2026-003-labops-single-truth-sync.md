# [XC-2026-003] LabOps 单一真源持久化、跨表面投影与双端并发合并协议

- **状态**：`Partially Implemented (W3 LabOps v2 L1 Verified) · M2 Pending`（Wave 3 已落地统一 `reagent.EvaluateHealth` / `ParseLocalYMD` 跨 Home·Pantry·RightDrawer 口径、`pantry.jsonl` v2 独立 `tx` 行与修订号/墓碑及 `MergePantryJSONL` 并集合并；`D-XC03-1` 已按推荐落地；`LabOpsProjectionBus` 全写入广播与 `D-XC03-2/3` 待续）
- **模板类型**：跨表面横切协议（`XC-RFC` · Cross-Cutting Contract）
- **关联活 RFC（双向互链）**：
  - 域 D 实体资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md)
  - 跨实体引用与内嵌绑定：[XC-2026-004 文档跨实体引用与双向反查](XC-2026-004-inline-entity-refs-traceability.md) · [XC-2026-006 内嵌科学块与 Vault 真源绑定](XC-2026-006-embedded-block-vault-binding.md)
  - 离线同步与封存守卫：[XC-2026-011 离线同步与冲突解决](XC-2026-011-offline-sync-and-conflict-resolution.md)（`pantry_merge.go` v2 对接） · [XC-2026-012 电子签章、封存与 WORM 审计](XC-2026-012-esign-seal-worm-audit.md)（已封存实验关联引用禁静默删与快照冻结）
  - 消费本投影的下游表面：[FS-2026-007 三级主日历](FS-2026-007-calendar-three-views.md)（只读投影）、[FE-2026-010 备料速记本](FE-2026-010-floating-prep-pad.md)、[FS-2026-011 主页仪表盘](FS-2026-011-home-dashboard.md)、[FS-2026-018 全局检索与命令面板](FS-2026-018-search-and-command-palette.md)（`Ctrl+O` 试剂/动物分区）、[FS-2026-005A](FS-2026-005A-sciblocks-calc-prep.md) / [FS-2026-005B](FS-2026-005B-sciblocks-spatial-grid.md)
- **归属代码**：`AsterLab/prototypes/mygo-run/{pantry_store.go, main.go, vault_host.go}` + `internal/reagent/engine.go` + `internal/vivarium/engine.go` + `internal/syncengine/pantry_merge.go` + `internal/tools/{pantry_shelf.go, pantry_boxes.go, vivarium.go}` + `internal/shell/{right_drawer.go, home.go, tabs.go}` + `internal/nousadapter/{adapter_pantry.go, adapter_vivarium.go}`
- **对标标杆**：Benchling Unified Registry（单源实体投影 + 不可变流水账本）、SQLite WAL / CRDT Append-Only Log（双端离线扣减零丢失合并）、Linear（所有变更统一 5s Undo Toast）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "统一健康评估与 pantry.jsonl v2 交换律合并已过 L1；待 M2 收敛全局投影总线与 5s 撤销。"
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
  - id: "D-XC03-3"
    question: "LabOps 全局单步 Undo 统一窗口与语义？"
    options:
      - "推荐：全部写入统一 5 秒右上角撤销 Toast（扣减追加冲销流水）"
      - "仅扣减支持撤销，其余操作需手动恢复"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面单一真源与合并契约** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：统一 `reagent.EvaluateHealth` + `ParseLocalYMD` 消除 Home/Pantry/RightDrawer 三端分裂与 UTC ±8h 偏移（`D-XC03-1`）；`pantry.jsonl` v2 独立 `type:"tx"` + `revision`/`deleted` 墓碑 + 幂等带备份 v1→v2 迁移 + `MergePantryJSONL` 并集交换律合并（对齐 `XC-2026-011` G-XC11-5）。**待做（M2）**：全写入入口收敛至 `LabOpsProjectionBus`（含 `SavePantryBoxes`/`SaveVivarium`）与 `D-XC03-2/3` | 2026-12-30 |
| **中环 · 内核接口与八维/六轴矩阵** | `8/8` 已深审 | 补齐 `pantry.jsonl` v2 `pantryTxRecord` 结构体、`box`/`vivarium` 修订号、`LabOpsProjectionBus` 订阅接口、v1→v2 迁移路径与兄弟清扫表（实际路径：`prototypes/mygo-run/pantry_store.go`、`internal/tools/pantry_shelf.go`） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 已通过 | `internal/reagent/health_flags_w3_test.go`（`TestEvaluateHealthIndependentFlagsAndTimezone`）、`internal/shell/pantry_health_w3_test.go`（`TestPantryHealthUnifiedAcrossHomeAndRightDrawer`）、`pantry_v2_test.go`（`TestPantryV2TxRecordsRevisionsAndV1Migration`）、`internal/syncengine/pantry_merge_v2_test.go`（`TestMergePantryJSONLV2UnionTxAndRevisionTombstones` / `TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger`）`-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 自动化 Gate 7 `@2x` 截图（`evidence-shell-1186x753-light/dark.png`）已过；任一表面变更后主视图/右抽屉/首页/日历/`Ctrl+O` 手动 3.2K 实机核验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 为什么必须拆出 `XC-2026-003`？（跨 6+ 表面实查根因）

| 编号 | 严重度 | 实查跨表面冲突与源码位置 | 影响的 RFC |
|---|---|---|---|
| **G-XC03-1** | `P0 · 告警口径三端分裂` | ① `internal/tools/pantry_shelf.go:3370-3380` 按 `pantryMatchesStatusFilter` 多维度独立累加（同时临期+低库存同时计入两项）；② `internal/shell/right_drawer.go:1024-1035` 对单字段 `QuickPantryItem.Status`（`internal/shell/tabs.go:102-110`）做互斥 `switch`，导致同时临期+低库存的试剂在右抽屉丢失低库存告警；③ `internal/shell/home.go:880-888`（`homeExpiryAlertItems`）仅筛 `"expired"` / `"near_expiry"`，漏报 `"low"` / `"exhausted"`；④ `main.go:3845-3854` 冷启动未打开工作台时先用空 `tools.PantryItemMeta{}` 调 `ClassifyPantryItemStatus`（仅当 `a.tools != nil` 才覆盖），**低库存告警在右抽屉与首页可能隐身**。 | `FS-2026-015` · `FS-2026-011` |
| **G-XC03-2** | `P0 · 写回漏广播投影` | `main.go:5127, 5141, 5160`（`UpsertPantry` / `DeletePantry` / `SavePantryMeta`）均会调用 `a.syncPantryAndVivariumToShell()`，但同文件紧邻的 **`SavePantryBoxes`（`main.go:5167-5173`）与 `SaveVivarium`（`main.go:5177-5183`）遗漏了该调用**！导致盒子改名、称重、拆笼、减员、加里程碑后，日历、`Ctrl+O`、右抽屉与首页停留在陈旧快照。 | `FS-2026-016` · `FS-2026-017` · `FS-2026-007` · `FS-2026-018` |
| **G-XC03-3** | `P0 · 并发扣减 LWW 丢账` | `internal/syncengine/pantry_merge.go:58-103` 已实现按 `tx_id`/`txId` 去重合并并发流水，但 `pantry_store.go:26`（`pantryJSONLSchemaVersion = 1`）与 `pantry_store.go:636-675`（`marshalPantryJSONL`）仅写入 `schema`/`box`/`reagent`/`meta`/`vivarium` 快照行，从未输出独立 `type: "tx"` 行；`pantryBoxRecord`（`pantry_store.go:47-59`）与 `pantryVivariumRecord`（`pantry_store.go:88-91`）均缺少 `revision`；且 `VivariumCage.UpdatedAt`（`internal/tools/vivarium.go:64`）未统一强制 RFC3339。双端离线同时扣减同一试剂或同分钟编辑同一笼卡/盒名时，合并会按 LWW 覆盖或退回 hash 字典序丢数据。 | `FS-2026-015` · `FS-2026-016` · `FS-2026-017` · `XC-2026-011` |
| **G-XC03-4** | `P0 · UTC ±8h 时区漂移` | `internal/reagent/engine.go:228` 与 `internal/vivarium/engine.go:467` 的 `parseYMD` 均使用 `time.Parse("2006-01-02", s)`（解析为 UTC 零点），`internal/tools/pantry_shelf.go:1613, 1659` 亦使用 `time.UTC`，直接违反本地日期解析统一使用 `time.ParseInLocation("2006-01-02", ..., time.Local)` 铁律。 | `FS-2026-015` · `FS-2026-017` · `FS-2026-007` |
| **G-XC03-5** | `P1 · 嵌入式块与主面板双真源风险` | `FS-2026-005A/B` 中的文档内嵌 `reagent_budget` / `cryo_box` / `animal_cage` 科学块与独立 LabOps 面板若各自维护副本会产生写冲突，必须明确「纯 `.md` 仅存绑定引用与轻量快照，实体库 `.asterlab/pantry.jsonl` 永远是库存/盒位/存栏的唯一写真源」（绑定生命周期与冻结状态机见 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)）。 | `FS-2026-005A/B` · `XC-2026-006` |

### B. 待拍板跨表面架构决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC03-1** | **多表面告警口径统一**（关联 `FS-2026-015` D-015-1/2） | **A（已按推荐落地 · W3）· 唯一 `reagent.EvaluateHealth` 产出 4 独立布尔 + 1 主状态**：所有表面（货架/表格/右抽屉/首页）共享 `QuickPantryItem.HealthFlags` 独立布尔字段；统计数按维度如实计数，列表行按主严重度去重展示并附次要微标（如 `临期 · 偏低`）；首页纳入低库存/已耗尽并按严重度排序。<br>**B · 全产品改纯互斥单状态**（临期压制低库存显示）。 | **`[x]` 已落地（W3）**：彻底消除三端数字打架；Gate 4 回归同步修复 `internal/shell/tabs.go` 仅设 `Status:"exhausted"` 时右抽屉漏显 `已耗尽待补货` 分组的边界问题。 |
| **D-XC03-2** | **文档内嵌 `cryo_box` / `animal_cage` / `reagent_budget` 科学块与 LabOps 实体库的写权限边界** | **A（推荐）· 单向投影 + 显式动作写回**：文档内的 ` ```asterlab ` 块保存「实验当下设计快照」，不随库存实时变动而偷偷篡改历史 `.md` 字节；需要同步实库存时由用户显式点击「同步至储藏室 / 登记领用 / 从动物房拉取」完成原子事务。<br>**B · 文档内改块自动双向实时改写 `pantry.jsonl`**。 | **推荐 A**：守住铁律 4（历史实验文档不可被后续库存变化静默污染）与 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 21 CFR Part 11 审计可复现性。 |
| **D-XC03-3** | **LabOps 全局单步 Undo 统一窗口与语义** | **A（推荐）· 全部写入操作统一 5 秒右上角 `撤销` Toast**：扣减（追加 `kind:"undo"` 冲销流水，引用 `reversesTxId`）、孔位移动/互换/取出、删试剂/删盒/删笼、称重保存、终末取材、顺延里程碑 100% 一致；已封存实验关联引用不可静默删。<br>**B · 仅删除与拆笼提供撤销，扣减与称重不提供撤销**。 | **推荐 A**：台面高频操作（尤其戴手套移动端）最怕误触，统一 5s Undo 是 Linear 级安全网。 |

---

## 1. 权威架构：单一存储 + 单一推送总线 + 零影子文件

```text
                ┌────────────────────────────────────────────────────┐
                │   唯一持久化真源：<Vault>/.asterlab/pantry.jsonl    │
                │   (schema v2 | box | reagent | meta | tx | vivarium)│
                └─────────────────────────┬──────────────────────────┘
                                          │ O(1) O_APPEND + 损坏拒写 + MergePantryJSONL
                                          ▼
                ┌────────────────────────────────────────────────────┐
                │      权威域服务 & 纯函数评估层（唯一口径，本地时区）   │
                │  reagent.EvaluateHealth()  |  vivarium.AssessWelfare()│
                └─────────────────────────┬──────────────────────────┘
                                          │ 每次落盘后强制广播（零遗漏）
                                          │ LabOpsProjectionBus.NotifyMutated(scope)
          ┌───────────────┬───────────────┼───────────────┬───────────────┐
          ▼               ▼               ▼               ▼               ▼
   主工作台 (Tools)   右抽屉 & 首页     实验日程(Calendar)  Ctrl+O 检索     AsterNous Bus
  货架/表格/盒/笼    QuickPantryItem   效期/里程碑/IACUC  试剂/动物缓存   pantry:// vivarium://
```

### 1.1 强制写入广播不变量（根治 `G-XC03-2`）
所有写入 `<Vault>/.asterlab/pantry.jsonl` 的宿主入口（`UpsertPantry`、`DeletePantry`、`SavePantryMeta`、`SavePantryBoxes`、`SaveVivarium`、`AppendPantryTx`）以及外部 `fsnotify` 检测到 `pantry.jsonl` 磁盘签名变化后，**一律必须走唯一广播入口 `a.onLabOpsStoreMutated(scope)`**：
1. 更新 `a.lastPantrySig`（防止自身写入触发 `fsnotify` 自回声）；
2. 确保 `a.tools` 已加载 `PantryMeta`、`PantryBoxes`、`VivariumCages`（彻底消灭 `main.go:3845-3854` 冷启动传空 meta 问题）；
3. 递增单调 `vaultLabOpsRevSig`（供 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 内嵌科学块按实体 ID 精准订阅，绝不触发 `Buffer.Reset`）；
4. 刷新 `a.shell.PantryItems`（携带完整多维健康布尔）、`a.shell.PaletteCages`、`a.shell.CalendarEvents`、`a.shell.HomePins` 与当前打开文档的 `CurrentMatchedReagents` / `MaterialsDrawer`；
5. `a.shell.BumpDataRevision()` + `a.shell.Invalidate()`（非 UI 线程调用自动经 `c.Post` 回到主线程）。

---

## 2. `.asterlab/pantry.jsonl` v2 Concrete Go Structs 与并发合并契约

### 2.1 `pantry.jsonl` v2 记录结构体（对齐 `pantry_store.go:47-91`）

```go
package main // AsterLab/prototypes/mygo-run/pantry_store.go (v2 升级契约)

const pantryJSONLSchemaVersionV2 = 2

// pantryTxKind 对齐 internal/reagent/engine.go:12-19，新增 "undo" 冲销类型。
type pantryTxKind string

const (
	pantryTxIn      pantryTxKind = "in"
	pantryTxOut     pantryTxKind = "out"
	pantryTxAliquot pantryTxKind = "aliquot"
	pantryTxDiscard pantryTxKind = "discard"
	pantryTxUndo    pantryTxKind = "undo" // 5s Undo 冲销流水，禁止物理删旧 tx 行
)

// pantryTxRecord 为 v2 新增的独立 append-only 流水行（type: "tx"）。
// 与 internal/syncengine/pantry_merge.go:22-27 的 tx_id / txId 探针直接对接，
// 双端离线并发扣减同一试剂时按 TxID 并集去重合并，零丢账。
type pantryTxRecord struct {
	Type          string       `json:"type"`                    // 固定 "tx"
	TxID          string       `json:"txId"`                    // 幂等主键，如 "rtx-<unixns>-<device4>-<rand4>"
	ItemID        string       `json:"itemId"`                  // 归属 reagents.ID
	Kind          pantryTxKind `json:"kind"`                    // in | out | aliquot | discard | undo
	Delta         float64      `json:"delta"`                   // 领用为负，入库/冲销为正
	Unit          string       `json:"unit"`                    // 规范单位（mL / uL / mg / ug / vial）
	ReversesTxID  string       `json:"reversesTxId,omitempty"`  // kind=="undo" 时必填，指向被冲销的 TxID
	ExperimentRef string       `json:"experimentRef,omitempty"` // Vault 相对路径，由 XC-2026-004 强制透传
	Operator      string       `json:"operator,omitempty"`      // 领用人/操作员
	DeviceID      string       `json:"deviceId,omitempty"`      // 产生设备短 ID
	Note          string       `json:"note,omitempty"`
	CreatedAt     string       `json:"createdAt"` // RFC3339 本地时区（含偏移量），严禁仅存分钟
}

// pantryBoxRecord v2：新增 Revision 与 RFC3339 UpdatedAt，消除同盒改名退回 hash 比较的随机性。
type pantryBoxRecord struct {
	Type      string              `json:"type"` // 固定 "box"
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Kind      tools.PantryBoxKind `json:"kind"`
	ZoneKey   string              `json:"zoneKey"`
	Canister  string              `json:"canister,omitempty"`
	Rack      string              `json:"rack,omitempty"`
	ShelfPos  string              `json:"shelfPos,omitempty"`
	Rows      int                 `json:"rows"`
	Cols      int                 `json:"cols"`
	Notes     string              `json:"notes,omitempty"`
	Revision  int64               `json:"revision"`            // 每次修改单调 +1（v1 读取缺省 1）
	UpdatedAt string              `json:"updatedAt,omitempty"` // RFC3339 本地时区
	Deleted   bool                `json:"deleted,omitempty"`   // 墓碑标记，防止离线删除复活
}

// pantryVivariumRecord v2：外层显式承载 Revision 与 RFC3339 UpdatedAt（兼容旧 "2006-01-02 15:04"）。
type pantryVivariumRecord struct {
	Type      string `json:"type"` // 固定 "vivarium"
	Revision  int64  `json:"revision"`
	UpdatedAt string `json:"updatedAt,omitempty"` // RFC3339 本地时区
	Deleted   bool   `json:"deleted,omitempty"`   // 墓碑标记，防止离线删笼复活
	tools.VivariumCage
}
```

### 2.2 统一健康评估与跨表面投影结构体

```go
// internal/reagent/health.go — 唯一健康评估口径（取代 pantry_shelf.go:1591 私有结构与 right_drawer.go:1024 互斥 switch）
type HealthFlags struct {
	Depleted   bool   `json:"depleted"`
	Expired    bool   `json:"expired"`
	NearExpiry bool   `json:"nearExpiry"`
	LowStock   bool   `json:"lowStock"`
	DaysRem    *int   `json:"daysRem,omitempty"`
	Canonical  string `json:"canonical"` // exhausted | expired | near_expiry | low | in_stock
}

// EvaluateHealth 纯函数，强制使用 loc（默认 time.Local）解析日期。
func EvaluateHealth(in LifecycleInput, today time.Time, loc *time.Location) HealthFlags

// internal/shell/tabs.go:102 升级 QuickPantryItem（新增独立布尔字段，向后兼容 Status）
type QuickPantryItem struct {
	ID            string
	Name          string
	Location      string
	Status        string // 主严重度，仅用于排序与旧逻辑兼容
	IsDepleted    bool
	IsExpired     bool
	IsNearExpiry  bool
	IsLowStock    bool
	DaysRemaining *int
	ExpiresOn     string
	LotNumber     string
	CatalogNumber string
}
```

### 2.3 投影/订阅总线接口（`LabOpsProjectionBus`）

```go
// LabOpsChangeScope 描述一次写入影响到的最小实体集合与修订号。
type LabOpsChangeScope uint16

const (
	ScopeReagent  LabOpsChangeScope = 1 << iota // reagent / meta / tx
	ScopeBox                                    // box 及其槽位映射
	ScopeVivarium                               // vivarium 笼卡 / 称重 / 里程碑 / 减员
	ScopeAll      = ScopeReagent | ScopeBox | ScopeVivarium
)

type LabOpsChangeEvent struct {
	Revision  uint64
	Scope     LabOpsChangeScope
	ItemIDs   []string // 受影响试剂 ID（nil 表示全量刷新）
	BoxIDs    []string // 受影响冻存盒 ID
	CageIDs   []string // 受影响笼卡 ID
	Source    string   // "ui" | "sync" | "fsnotify" | "undo" | "nous"
	Occurred  time.Time
}

// LabOpsSubscriber 由右抽屉、首页、主日历、Ctrl+O、asterdoc 绑定块、AsterNous 适配层实现。
type LabOpsSubscriber interface {
	LabOpsScope() LabOpsChangeScope
	OnLabOpsChanged(ev LabOpsChangeEvent) // 必须非阻塞；UI 更新由总线统一 Post 到主线程
}

// LabOpsProjectionBus 为全局单一写入后广播总线，消灭宿主遗漏 syncPantryAndVivariumToShell。
type LabOpsProjectionBus interface {
	Revision() uint64
	Subscribe(sub LabOpsSubscriber) (unsubscribe func())
	NotifyMutated(ev LabOpsChangeEvent)
	EnsureMetaLoaded() error
}
```

### 2.4 合并策略与本地时区铁律

| `type` | 合并策略（`syncengine.MergePantryJSONL`） | 关键版本 / 幂等键 | 必填升级点 |
|---|---|---|---|
| `schema` | 取最大 `version` 置第 1 行 | `version: 2` | 100% 向后兼容读取 `version: 1` |
| `reagent` | 按 `id` 实体合并：`revision` 大者胜 → `updatedAt`（RFC3339）新者胜 → hash | `id`, `revision`, `updatedAt`, `deleted` | 绝不持久化 `daysRemaining`/`status` 派生字段 |
| `tx`（新增） | **Append-Only 按 `txId` 并集去重合并**，双端并发扣减/入库/冲销 0 丢失 | `txId`, `itemId`, `kind`, `delta`, `unit`, `reversesTxId`, `experimentRef`, `createdAt` | 重算权威余量 = `max(0, baseQty + Σtx.delta)`，避免双端各自 `meta.RemainingQty` 互相覆盖 |
| `box` | 按 `id` 实体合并 | `id`, `revision`, `updatedAt`, `deleted` | 消除同盒改名退回 hash 比较的随机性 |
| `vivarium` | 按 `id` 实体合并 | `id`, `revision`, `updatedAt`, `deleted` | 兼容读取旧 `"2006-01-02 15:04"` 分钟时间戳 |

- **本地时区铁律**：新建共享工具 `ParseLocalYMD(raw string, loc *time.Location) (time.Time, error)`（`loc == nil` 时默认 `time.Local`），统一替换 `internal/reagent/engine.go:228`、`internal/vivarium/engine.go:467` 与 `internal/tools/pantry_shelf.go:1613, 1659` 的全部 UTC 解析点。

### 2.5 从 v1 → v2 无损迁移路径（可回滚、零丢账）

1. **读兼容（Step 0）**：`parsePantryJSONLWithStats`（`pantry_store.go:386`）同时接受 `schema.version == 1` 与 `2`；遇到缺 `revision` 的 `box`/`vivarium` 缺省赋值 `revision = 1`；遇到 `"2006-01-02 15:04"` 的 `updatedAt` 按 `time.Local` 升级为 RFC3339（仅内存中归一化，不改磁盘）。
2. **写前备份（Step 1）**：首次触发 v2 持久化或 compaction 前，将原始 v1 `pantry.jsonl` 复制一份至 `.asterlab/history/pantry-v1-backup-<YYYYMMDD-HHMMSS>.jsonl`（受历史备份清理策略管辖，不进入同步清单，遵循 [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) 隔离名单）。
3. **账本拆分（Step 2）**：遍历每条 `meta.StockLedger` 中的 `reagent.StockTx`（`internal/reagent/engine.go:22-30`），按确定性 ID（保留原 `tx.ID`；若为空则 `sha256(itemID+dateYMD+kind+delta+note)[:16]`）生成 `type:"tx"` 行并去重；**原 `meta.StockLedger` 在 v2 迁出后清空**（读时若同时发现两者则按 `TxID` 去重合并，保证幂等）。
4. **原子提交（Step 3）**：先写临时文件并校验重新解析 0 错误、实体数与余额完全相等，再经 `asterdoc.WriteFileAtomic` 替换 `pantry.jsonl`（第 1 行写 `{"type":"schema","version":2}`）。任何解析/校验异常立即中止并保留原 v1 文件不动。
5. **双端过渡期护栏（Step 4）**：`MergePantryJSONL`（`internal/syncengine/pantry_merge.go:58`）在混部期间同时识别 `v1`（仅 `meta.StockLedger`）与 `v2`（独立 `type:"tx"` 行），升级到 v2 的设备不会丢弃旧设备提交的 `meta.StockLedger` 流水。

---

### 2.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 跨表面单位与健康单真源 | `SCI-001.3`, `SCI-005.2` | `reagent.EvaluateHealth` 与本地时区 `time.Local` 作为试剂/动物房唯一真源；库存合并按 `txId` 交换律并集去重，绝不因并发同步丢失扣减流水 |
| 墓碑与版本防复活 | `SCI-005.3` | `reagent`/`box`/`vivarium` 记录统一含 `Revision`、`UpdatedAt`（RFC3339）与 `Deleted` 墓碑；用户可见面严禁透出 `pantry://` 或内部修订号 |

---

## 3. 横向兄弟组件清扫表（Horizontal Sibling Sweep）

| 表面 / 文件 | 现状偏差 | 本次统一对齐动作 |
|---|---|---|
| `internal/tools/pantry_shelf.go:1591, 1613, 1659, 3370` | 私有 `pantryHealth` + UTC `asOf` + 多维度计数 | 改调唯一 `reagent.EvaluateHealth(..., time.Local)`；导出独立布尔标志 |
| `internal/shell/right_drawer.go:1024-1035` | 对单字段 `QuickPantryItem.Status` 互斥 `switch` | 改为按 `IsDepleted`/`IsExpired`/`IsNearExpiry`/`IsLowStock` 独立计数，行内叠加次要微标 |
| `internal/shell/home.go:880-888` | `homeExpiryAlertItems()` 仅筛过期/临期，漏报低库存与已耗尽 | 纳入 `IsLowStock || IsDepleted`，折叠聚合前 3 条，0 告警零占位 |
| `main.go:3845-3854` | 冷启动可能传入空 `tools.PantryItemMeta{}` | 调用前强制 `bus.EnsureMetaLoaded()`，禁止用空 meta 计算状态 |
| `main.go:5167-5183` | `SavePantryBoxes` 与 `SaveVivarium` 漏调 `syncPantryAndVivariumToShell()` | 全部 5+1 条写入入口统一收敛到 `bus.NotifyMutated(scope)` |
| `internal/reagent/engine.go:228` & `internal/vivarium/engine.go:467` | `parseYMD` 使用 UTC `time.Parse` | 统一替换为 `ParseLocalYMD`（`time.ParseInLocation(..., time.Local)`） |
| `internal/tools/pantry_boxes.go` & `internal/tools/vivarium.go:64` | 无 `Revision`、缺墓碑标记 | 对齐 `pantryBoxRecord` / `pantryVivariumRecord` v2 修订号与 `Deleted` 墓碑 |
| `internal/nousadapter/{adapter_pantry.go, adapter_vivarium.go}` | 需与主 UI 同源读取 `HealthFlags` / 修订号 | 订阅 `LabOpsProjectionBus`，禁止缓存孤立副本 |

---

## 4. 中环六轴组合交叉矩阵（跨表面不变量）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 冷启动与外部写入**（未打开工作台先看首页/右抽屉 / 外部同步改写 `pantry.jsonl`） | 冷启动即通过 `EnsureMetaLoaded()` 加载完整 `PantryMeta` 再投影 `Shell.PantryItems`；外部写入经 `fsnotify` 自动触发 `NotifyMutated(ScopeAll)`，损坏 JSONL 硬拦不覆写 | `TestXC003_ColdStartAndExternalWatchSync` |
| **2. × 跨表面写入闭环**（货架/表格/冻存盒/动物房/右抽屉/文档 `@试剂`/AsterNous） | 任意 1 处写入（含 `SavePantryBoxes`/`SaveVivarium`），其余 5 处表面 1 帧内数据 100% 吻合，零陈旧盒名/零失步日历里程碑 | `TestXC003_AllWritersBroadcastToAllSurfaces` |
| **3. × 并发多端同步合并**（桌面+手机离线各扣减同一试剂 + 并发改不同盒/笼 + 混部 v1/v2） | `MergePantryJSONL` 按 `txId` 保留两端全部扣减/冲销流水，余量精确叠加；`box`/`vivarium` 按 `revision` 确定性收敛且交换律成立（`merge(A,B) == merge(B,A)`） | `TestXC003_CommutativeConcurrentTxAndEntityMerge` |
| **4. × 本地时区边界**（UTC+8 `00:30` / UTC-8 `23:30`） | 试剂效期、动物隔离期、IACUC 到期日与日历投影在任意时区 0 偏移 | `TestXC003_LocalTimezoneZeroDrift` |
| **5. × 统一 5s Undo 与线程安全**（后台同步回调 + UI 线程 Toast 撤销） | 后台 goroutine 通知全部经 `c.Post` 切回 UI 主线程；扣减撤销追加 `kind:"undo"` 冲销流水（`reversesTxId`）而非抹删历史，二次广播所有表面 | `TestXC003_AtomicUndoAndMainThreadSafety` |
| **6. × 嵌入式科学块与 Seal 边界**（[`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 块 & [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 封存文档） | LabOps 实体库变更不篡改已存 `.md` 历史设计快照或已封存快照；显式触发「登记领用/拉取」才建立带 `ExperimentRef` 的事务连接；删除被封存实验引用的实体仅允许归档/耗尽 | `TestXC003_EmbeddedBlockSnapshotIsolation` |

---

## 5. 内环验收与 PDCA 台账

### L1 机器门禁
- [ ] `TestXC003_ColdStartAndExternalWatchSync`、`TestXC003_AllWritersBroadcastToAllSurfaces`、`TestXC003_CommutativeConcurrentTxAndEntityMerge`、`TestXC003_LocalTimezoneZeroDrift`、`TestXC003_AtomicUndoAndMainThreadSafety`、`TestXC003_EmbeddedBlockSnapshotIsolation`、`TestXC003_MigrateV1ToV2IdempotentAndBackup` 全部通过 `go test -race -count=1 ./...`；
- [ ] `check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 0 违规。

### L2 实机验收
- [ ] 冷启动直接打开首页/右抽屉核验低库存+临期双微标一致性；在冻存盒改名、动物房称重后同帧检查日历、`Ctrl+O` 与右抽屉同步刷新。

### PDCA 台账
| 日期 / 版本 | 发现来源 | 根因 | 跨 RFC 影响范围 | 新增门禁 |
|---|---|---|---|---|
| 2026-12-29 / 交叉架构拆分 | 审计 `FS-2026-015/016/017` 时发现三者共用同一套 `pantry.jsonl` 广播、告警口径、本地时区与合并协议，且存在 5 处真实跨表面脱节 | 历史上各面板各自拼装投影与持久化回调，缺少统一的广播总线与独立 `type:"tx"` 行 | 收口 `FS-2026-015/016/017`、`FS-2026-007`、`FS-2026-011`、`FS-2026-018`、`FS-2026-005A/B` | 本 `XC-2026-003` 独立成篇 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 LabOps v2 落地**：① `internal/reagent/engine.go` 新增 `ParseLocalYMD`、`HealthFlags`、`EvaluateHealth` 并在 `pantry_shelf.go`/`tabs.go`/`home.go`/`right_drawer.go` 统一接入（修复 `tabs.go` status-only `"exhausted"` → `h.Depleted`）；② `prototypes/mygo-run/pantry_store.go` 升 v2（`pantryTxRecord`、`Revision`/`UpdatedAt`/`Deleted` 墓碑、`appendPantryTxRecord`、带备份幂等 `migratePantryV1ToV2`）；③ `internal/syncengine/pantry_merge.go` 实现 `txId` 并集 + v1 `meta.stockLedger` 混部提升 + `revision`/`updatedAt`/`deleted` 交换律合并 | — | `engine.go` / `pantry_shelf.go` / `tabs.go` / `home.go` / `right_drawer.go` / `pantry_store.go` / `pantry_merge.go` | `TestEvaluateHealthIndependentFlagsAndTimezone`、`TestPantryHealthUnifiedAcrossHomeAndRightDrawer`、`TestPantryV2TxRecordsRevisionsAndV1Migration`、`TestMergePantryJSONLV2UnionTxAndRevisionTombstones`、`TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger` | `D-XC03-1` 标 `[x]`；状态升为 `Partially Implemented (W3 LabOps v2 L1 Verified) · M2 Pending` |
