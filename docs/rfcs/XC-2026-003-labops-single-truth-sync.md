# [XC-2026-003] LabOps 单一真源持久化、跨表面投影与双端并发合并协议

- **状态**：`Audited · Needs User Decisions`（按 #200 交叉功能自动拆分规则独立成篇，收口全产品 LabOps 数据真源与多表面同步控制权）
- **模板类型**：跨表面横切协议（`XC-RFC` · Cross-Cutting Contract）
- **关联活 RFC（双向互链）**：
  - 域 D 实体资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md)
  - 跨实体引用：[XC-2026-004 文档跨实体引用与双向反查](XC-2026-004-inline-entity-refs-traceability.md)
  - 消费本投影的下游表面：`FS-2026-007`（日历只读投影）、`FE-2026-010`（备料速记本）、`FS-2026-011`（主页提醒）、`FS-2026-018`（`Ctrl+O` 试剂/动物分区）、`FS-2026-005A/B` 与 [XC-2026-006 内嵌科学块与 Vault 真源绑定](XC-2026-006-embedded-block-vault-binding.md)（嵌入式 `reagent_budget`/`cryo_box`/`animal_cage` 科学块）
- **归属代码**：`AsterLab/prototypes/mygo-run/{pantry_store.go, main.go, vault_host.go}` + `internal/reagent/engine.go` + `internal/vivarium/engine.go` + `internal/syncengine/pantry_merge.go` + `internal/shell/{right_drawer.go, home.go}` + `internal/nousadapter/{adapter_pantry.go, adapter_vivarium.go}`
- **对标标杆**：Benchling Unified Registry（单源实体投影 + 不可变流水账本）、SQLite WAL / CRDT Append-Only Log（双端离线扣减零丢失合并）、Linear（所有变更统一 5s Undo Toast）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面单一真源与合并契约** | `[~]` 已深审待拍板 | 消灭 5 处真实跨表面分裂（冷启动丢低库存 / 互斥 switch 吞告警 / SaveBoxes&SaveVivarium 漏刷新 / UTC 8h 偏移 / 并发扣减 LWW 覆盖） | 2026-12-29 |
| **中环 · 内核接口与八维/六轴矩阵** | `8/8` 已深审 | 统一 `reagent.EvaluateHealth` + `QuickPantryItem` 多维标志 + `pantry.jsonl` `type:"tx"` 增量行 + `PantryBox/VivariumCage` 乐观版本 + 统一 5s Undo 协议 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 五表面告警一致单测 + 双端并发扣减 `MergePantryJSONL` 压力测 + 本地时区临界测 + 损坏文件防覆写测 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 任一表面变更后，主视图/右抽屉/首页/日历/`Ctrl+O` 同帧一致性实机核验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 为什么必须拆出 `XC-2026-003`？（跨 6+ 表面实查根因）

| 编号 | 严重度 | 实查跨表面冲突与源码位置 | 影响的 RFC |
|---|---|---|---|
| **G-XC03-1** | `P0 · 告警口径三端分裂` | ① `pantry_shelf.go:3370-3380` 按多标签独立累加（同时临期+低库存同时计入两项）；② `right_drawer.go:1024-1035` 对单字段 `QuickPantryItem.Status` 做互斥 `switch`，导致同时临期+低库存的试剂在右抽屉丢失低库存告警；③ `home.go:880-888` 仅筛 `expired`/`near_expiry`，漏报 `low`/`exhausted`；④ `main.go:3845-3854` 冷启动未打开工作台时传空 `PantryItemMeta{}`，**低库存告警在右抽屉与首页完全隐身**。 | `FS-2026-015` · `FS-2026-011` |
| **G-XC03-2** | `P0 · 写回漏广播投影` | `main.go:5127, 5141, 5160`（`UpsertPantry`/`DeletePantry`/`SavePantryMeta`）均会调用 `a.syncPantryAndVivariumToShell()`，但同文件紧邻的 **`SavePantryBoxes`（`main.go:5167-5173`）与 `SaveVivarium`（`main.go:5177-5183`）遗漏了该调用**！导致盒子改名、称重、拆笼、减员、加里程碑后，日历、`Ctrl+O`、右抽屉与首页停留在陈旧快照。 | `FS-2026-016` · `FS-2026-017` · `FS-2026-007` · `FS-2026-018` |
| **G-XC03-3** | `P0 · 并发扣减 LWW 丢账` | `syncengine/pantry_merge.go:52-103` 已实现按 `tx_id`/`txId` 去重合并并发流水，但 `pantry_store.go:64-91` 仅写入 `reagent`/`meta`/`box`/`vivarium` 四种 snapshot 行，从未输出独立 `type: "tx"` 行，且 `pantryBoxRecord` 与 `pantryVivariumRecord` 均缺少 `revision`（`VivariumCage.UpdatedAt` 仅精确到分钟 `"2006-01-02 15:04"`）。双端离线同时扣减同一试剂或同分钟编辑同一笼卡/盒名时，合并会按 LWW 覆盖或退回 hash 字典序丢数据。 | `FS-2026-015` · `FS-2026-016` · `FS-2026-017` |
| **G-XC03-4** | `P0 · UTC ±8h 时区漂移` | `internal/reagent/engine.go:228` 与 `internal/vivarium/engine.go:453` 的 `parseYMD` 均使用 `time.Parse("2006-01-02", s)`（解析为 UTC 零点），`pantry_shelf.go:1614, 1659` 亦使用 `time.UTC`，直接违反 `ARCHITECTURE_AND_SPEC.md` §4.3「全部本地日期解析统一使用 `time.ParseInLocation("2006-01-02", ..., time.Local)`」。 | `FS-2026-015` · `FS-2026-017` · `FS-2026-007` |
| **G-XC03-5** | `P1 · 嵌入式块与主面板双真源风险` | `FS-2026-005A/B` 中的文档内嵌 `reagent_budget` / `cryo_box` / `animal_cage` 科学块与独立 LabOps 面板若各自维护副本会产生写冲突，必须明确「纯 `.md` 仅存轻量快照/引用，实体库 `.asterlab/pantry.jsonl` 永远是库存/盒位/存栏的唯一写真源」。 | `FS-2026-005A/B` · `FS-2026-015/016/017` |

### B. 待拍板跨表面架构决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC03-1** | **多表面告警口径统一**（关联 `FS-2026-015` D-015-1/2） | **A（推荐）· 唯一 `reagent.EvaluateHealth` 产出 4 独立布尔 + 1 主状态**：所有表面（货架/表格/右抽屉/首页）共享 `QuickPantryItem` 独立布尔字段；统计数按维度如实计数，列表行按主严重度去重展示并附次要微标（如 `临期 · 偏低`）；首页折叠聚合前 3 条（含低库存/已耗尽），0 告警零占位。<br>**B · 全产品改纯互斥单状态**（临期压制低库存显示）。 | **推荐 A**：彻底消除三端数字打架，且不掩盖补货刚需。 |
| **D-XC03-2** | **文档内嵌 `cryo_box` / `animal_cage` / `reagent_budget` 科学块与 LabOps 实体库的写权限边界** | **A（推荐）· 单向投影 + 显式动作写回**：文档内的 ` ```asterlab ` 块保存「实验当下设计快照」，不随库存实时变动而偷偷篡改历史 `.md` 字节；需要同步实库存时由用户显式点击「同步至储藏室 / 登记领用 / 从动物房拉取」完成原子事务。<br>**B · 文档内改块自动双向实时改写 `pantry.jsonl`**。 | **推荐 A**：守住铁律 4（历史实验文档不可被后续库存变化静默污染）与 21 CFR Part 11 审计可复现性。 |
| **D-XC03-3** | **LabOps 全局单步 Undo 统一窗口与语义** | **A（推荐）· 全部写入操作统一 5 秒右上角 `撤销` Toast**：扣减（追加 `kind:"undo"` 冲销流水）、孔位移动/互换/取出、删试剂/删盒/删笼、称重保存、终末取材、顺延里程碑 100% 一致；已封存实验关联引用不可静默删。<br>**B · 仅删除与拆笼提供撤销，扣减与称重不提供撤销**。 | **推荐 A**：台面高频操作（尤其戴手套移动端）最怕误触，统一 5s Undo 是 Linear 级安全网。 |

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
                                          │ a.broadcastLabOpsChanged(scope)
          ┌───────────────┬───────────────┼───────────────┬───────────────┐
          ▼               ▼               ▼               ▼               ▼
   主工作台 (Tools)   右抽屉 & 首页     实验日程(Calendar)  Ctrl+O 检索     AsterNous Bus
  货架/表格/盒/笼    QuickPantryItem   效期/里程碑/IACUC  试剂/动物缓存   pantry:// vivarium://
```

### 1.1 强制写入广播不变量（根治 `G-XC03-2`）
所有写入 `<Vault>/.asterlab/pantry.jsonl` 的 5 条宿主入口（`UpsertPantry`、`DeletePantry`、`SavePantryMeta`、`SavePantryBoxes`、`SaveVivarium`）及新增的 `AppendPantryTx`、以及外部 `fsnotify` 检测到 `pantry.jsonl` 磁盘签名变化后，**一律必须走唯一广播入口 `a.onLabOpsStoreMutated()`**：
1. 更新 `a.lastPantrySig`（防止自身写入触发 `fsnotify` 自回声）；
2. 确保 `a.tools` 已加载 `PantryMeta`、`PantryBoxes`、`VivariumCages`（彻底消灭冷启动传空 meta 问题）；
3. 刷新 `a.shell.PantryItems`（携带完整 `HealthFlags` 多维布尔）、`a.shell.PaletteCages`、`a.shell.CalendarEvents`、`a.shell.HomePins` 与当前打开文档的 `CurrentMatchedReagents` / `MaterialsDrawer`；
4. `a.shell.BumpDataRevision()` + `a.shell.Invalidate()`（非 UI 线程调用自动经 `c.Post` 回到主线程）。

---

## 2. `.asterlab/pantry.jsonl` v2 统一 Schema 与并发合并契约

| `type` | 合并策略（`syncengine.MergePantryJSONL`） | 关键版本 / 幂等键 | 必填升级点 |
|---|---|---|---|
| `schema` | 取最大 `version` 置第 1 行 | `version: 2` | 100% 向后兼容读取 `version: 1` |
| `reagent` | 按 `id` 实体合并：`revision` 大者胜 → `updatedAt`（RFC3339）新者胜 → hash | `id`, `revision`, `updatedAt` | 绝不持久化 `daysRemaining`/`status` 派生字段 |
| `tx`（新增） | **Append-Only 按 `txId` 并集去重合并**，双端并发扣减/入库 0 丢失 | `txId`, `itemId`, `kind`, `delta`, `unit`, `experimentRef`, `createdAt` | 加载时与旧 `meta.stockLedger` 按 `txId` 去重归并，自动重算权威余量 |
| `box` | 按 `id` 实体合并 | `id`, `revision`（新增）, `updatedAt`（新增 RFC3339） | 消除同盒改名退回 hash 比较的随机性 |
| `vivarium` | 按 `id` 实体合并 | `id`, `revision`（新增）, `updatedAt`（升级 RFC3339） | 兼容读取旧 `"2006-01-02 15:04"` 分钟时间戳 |

- **本地时区铁律**：新建共享工具 `ParseLocalYMD(raw string, loc *time.Location) (time.Time, error)`（默认 `time.Local`），统一替换 `internal/reagent/engine.go:228`、`internal/vivarium/engine.go:453` 与 `internal/tools/pantry_shelf.go:1614, 1659` 的全部 UTC 解析点。

---

## 3. 中环六轴组合交叉矩阵（跨表面不变量）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 冷启动与外部写入**（未打开工作台先看首页/右抽屉 / 外部编辑器或同步改写 `pantry.jsonl`） | 冷启动即加载完整 `PantryMeta` 再投影 `Shell.PantryItems`；外部写入经 `fsnotify` 自动触发 `onLabOpsStoreMutated()`，损坏 JSONL 硬拦不覆写 | `TestXC003_ColdStartAndExternalWatchSync` |
| **2. × 跨表面写入闭环**（货架/表格/冻存盒/动物房/右抽屉/文档 `@试剂`/AsterNous `act()`） | 任意 1 处写入，其余 5 处表面 1 帧内数据 100% 吻合，零陈旧盒名/零失步日历里程碑 | `TestXC003_AllWritersBroadcastToAllSurfaces` |
| **3. × 并发多端同步合并**（桌面+手机离线各扣减同一试剂 + 并发改不同盒/笼） | `MergePantryJSONL` 按 `txId` 保留两端全部扣减流水，余量精确叠加；`box`/`vivarium` 按 `revision` 确定性收敛且交换律成立（`merge(A,B) == merge(B,A)`） | `TestXC003_CommutativeConcurrentTxAndEntityMerge` |
| **4. × 本地时区边界**（UTC+8 `00:30` / UTC-8 `23:30`） | 试剂效期、动物隔离期、IACUC 到期日与日历投影在任意时区 0 偏移 | `TestXC003_LocalTimezoneZeroDrift` |
| **5. × 统一 5s Undo 与线程安全**（后台同步/查找回调 + UI 线程 Toast 撤销） | 后台 goroutine 通知全部经 `c.Post` 切回 UI 主线程；点 `撤销` 原子写回单真源并二次广播所有表面 | `TestXC003_AtomicUndoAndMainThreadSafety` |
| **6. × 嵌入式科学块边界**（`FS-2026-005A/B` 块 vs LabOps 实体库） | LabOps 实体库变更不篡改已存 `.md` 历史设计快照；显式触发「登记领用/拉取」才建立带 `ExperimentRef` 的事务连接 | `TestXC003_EmbeddedBlockSnapshotIsolation` |

---

## 4. 内环验收与 PDCA 台账

### L1 机器门禁
- [ ] `TestXC003_ColdStartAndExternalWatchSync` / `TestXC003_AllWritersBroadcastToAllSurfaces` / `TestXC003_CommutativeConcurrentTxAndEntityMerge` / `TestXC003_LocalTimezoneZeroDrift` 全部通过 `go test -race -count=1 ./...`；
- [ ] `check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 0 违规。

### PDCA 台账
| 日期 / 版本 | 发现来源 | 根因 | 跨 RFC 影响范围 | 新增门禁 |
|---|---|---|---|---|
| 2026-12-29 / 交叉架构拆分 | 审计 `FS-2026-015/016/017` 时发现三者共用同一套 `pantry.jsonl` 广播、告警口径、本地时区与合并协议，且存在 5 处真实跨表面脱节 | 历史上各面板各自拼装投影与持久化回调，缺少统一的 `onLabOpsStoreMutated()` 总线与独立 `type:"tx"` 行 | 收口 `FS-2026-015/016/017`、`FS-2026-007`、`FS-2026-011`、`FS-2026-018`、`FS-2026-005A/B` 全部重复定义 | 本 `XC-2026-003` 独立成篇 |
