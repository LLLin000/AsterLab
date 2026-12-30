# [FS-2026-017] 动物房（Vivarium）：笼位分组、称重小键盘叠加层与批次/性别/实验记录溯源

- **状态**：`Partially Implemented (W3 pantry.jsonl v2 Vivarium Revision/Tombstone L1 Verified) · M2 Pending`（Wave 3 已在 `pantry_store.go` 与 `pantry_merge.go` 为 `vivarium` 记录补齐 `Revision`、旧分钟时间戳本地归一化与 `Deleted` 墓碑交换律合并；`SaveVivarium` 广播、台账 `Group` 列、称重叠加层限宽与 D-017-1..5 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：`AsterLab/prototypes/mygo-run/{pantry_store.go, main.go, vault_host.go}` + `internal/vivarium/engine.go` + `internal/tools/{vivarium.go, vivarium_sprint2.go, tools.go}` + `internal/asterdoc/{live_markdown.go, view.go}` + `internal/vault/index.go` + `internal/nousadapter/adapter_vivarium.go`
- **关联交叉 RFC（单一权威，双向互链）**：[XC-2026-003 LabOps 单真源与跨表面投影合并](XC-2026-003-labops-single-truth-sync.md) · [XC-2026-004 跨实体引用 `@cage` 与双向溯源](XC-2026-004-inline-entity-refs-traceability.md) · 兄弟资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-016 冻存盒](FS-2026-016-cryobox-grid.md)
- **对标标杆**：Benchling In Vivo（分组/批次/谱系/个体称重趋势与 ARRIVE 2.0 减员留痕）、Linear（笼架/台账双视图零闪烁切换 + 组合筛选胶囊 + Undo Toast）、Apple iOS 原生计算器/表单（戴手套 `≥52px` 实体感连续称重小键盘 + `mL/10g` 实时灌胃换算）

```yaml rfc-status
module: "实验室资产 LabOps"
ceo_summary: "动物房空态页面已在 Windows 实机像素验收通过（#152 l2-13）；待 M2 落地称重防丢确认、个体 UID 与按组聚合视图（L1 仍 partial）。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: done
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-017-1"
    question: "终末取材提交入 -80°C 后源笼存栏如何联动？"
    options:
      - "推荐：默认勾选同步减员（ARRIVE 2.0），全笼取材后自动归档"
      - "仅建冻存管，手动改笼位存栏"
  - id: "D-017-4"
    question: "混养笼个体身份模型升级策略？"
    options:
      - "推荐：引入稳定 AnimalUID + 独立性别与状态"
      - "维持按序号数组记录"
verified_commit: "5785b0f"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与单真源闭环** | `[~]` W3 持久化已升级 | **已做（Wave 3）**：`prototypes/mygo-run/pantry_store.go` 与 `internal/syncengine/pantry_merge.go` 为 `vivarium` 记录补齐 `Revision`、旧本地分钟时间戳归一化（兼容 RFC3339）与 `Deleted` 墓碑交换律合并（对齐 `XC-2026-003`）。**待做（M2）**：`SaveVivarium` 广播、台账 `Group` 列、称重叠加层限宽/防丢与 D-017-1..5 | 2026-12-30 |
| **中环 · 内核与八维完备契约** | `8/8` 已深审 | 修复 `SaveVivarium` 漏同步 Shell、补齐台账 `Group` 列与改体重历史/福利校验、称重叠加层桌面限宽与 Numpad/未保存防丢、结构化批次/谱系/个体 ID、完整兄弟清扫与六轴矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 v2 同步已通过 | `pantry_v2_test.go`（`TestPantryV2TxRecordsRevisionsAndV1Migration`）+ `internal/syncengine/pantry_merge_v2_test.go` `-race` 全绿；*待 M2 补 GB 14925/称重/取材原子单测* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 笼架/台账/称重叠加层/终末取材/笼卡侧滑详情 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-017-1** | `P0 · 跨表面刷新遗漏` | **动物房保存后未同步刷新 Shell 投影（日历与 `Ctrl+O` 滞后）**：`main.go:5177-5183` 的 `SaveVivarium` 回调仅更新 `a.lastPantrySig`，**未调用 `a.syncPantryAndVivariumToShell()`**。新增/编辑笼卡、称重、拆笼、添加里程碑（给药/取材/称重）、记录减员或删除笼卡后，实验日程（`TabCalendar`）与 `Ctrl+O` 动物房分区的笼位数据不会即时更新。 | 动物房 ↔ 日历 ↔ `Ctrl+O` |
| **G-017-2** | `P0 · 福利与数据一致性缺口` | **动物台账视图缺失 `Group` 分组列，且表格内联改体重绕过历史与人道终点检测**：① `vivarium.go:1596-1607` 的 10 列仅含笼号/品系/基因型/存栏/周龄/体重/位置/伦理批件/状态，**完全漏掉 `Group` 实验分组列**（与笼卡正面展示 `group` 割裂）；② `vivarium.go:1653-1661` 表格内联 `ScrubNumber` 直接覆写 `WeightG` 并落盘，**未追加 `WeightHistory` 记录点、也未重新评估 `AssessWelfare` 触发 ≥15%/≥20% 体重骤降人道终点告警**。 | 动物台账视图、福利合规 |
| **G-017-3** | `P0 · 称重小键盘叠加层缺陷` | **称重小键盘叠加层（`vivarium_sprint2.go:1287-1640`）存在 4 处真实体验与数据漏洞**：<br>① **桌面超宽拉伸**：`sheet` 使用 `Width(Fill) × Height(Fill)` 无 `MaxWidth` 约束，在 `1440px` / `3.2K` 屏幕上 3 列触控数字键横向拉成巨型长条；<br>② **未保存草稿静默滞留**：`CloseVivariumWeighSheet()`（`L1078-1084`）关闭时只把当前输入写入内存 `weighDraftByCage`，**既不落盘也不弹窗询问「放弃/保存已测的 N 只」**，用户以为关掉就已保存，重启后整笼称重数据全部丢失；<br>③ **键盘快捷键不完整**：`L1398-1414` 仅绑主键盘 `0-9`，缺少实验室台式机高频的 **小键盘 Numpad / `←`/`→` 或 `Tab` 切个体 / 保存后 Undo Toast**；<br>④ 切下一笼只按切片顺序 `nextWeighableCageIdx`，未按当前激活的实验分组/筛选结果顺序推进。 | 连续称重叠加层（桌面 + 移动） |
| **G-017-4** | `P1 · 批次、谱系与个体身份断裂` | **缺结构化批次/拆笼谱系与个体身份锚点**：① `VivariumCage`（`vivarium.go:36-68`）无 `BatchID` / `ParentCageID` / `SourceCageCode` 字段，GB 14925 批量建笼或拆笼后子笼无法溯源同批来源与母笼；② 混养笼中 `IndividualWeights` 仅用 `1..totalN` 顺序下标，**无个体耳标/尾标 ID 与单只性别字段**，在 `RecordVivariumAttrition` 记录 `#2` 减员后总存栏减 1，`#5` 的历史称重轨道可能错位或被截断。 | 拆笼 / 批次 / 减员 / 个体称重 |
| **G-017-5** | `P1 · 终末取材半原子性与存栏脱节` | **终末取材入 `-80°C`（`vivarium_sprint2.go:2114-2209`）**：① 循环逐管 `UpsertPantry` 写入，中途若第 3 管失败无回滚机制；② 取材完成后**源笼的 `MaleCount/FemaleCount` 仍保持不变、状态也不更新**，可能造成已终末取材安乐死的动物继续显示在养存栏；③ `CommitHarvestToCryoBox` 写入完成后无一键「写回当前实验记录」快捷入口。 | 终末取材 ↔ `-80°C` 冻存盒 |
| **G-017-6** | `P1 · 科学红线 UTC 偏移` | **日期计算使用 UTC 零点**：`internal/vivarium/engine.go:453` 的 `parseYMD` 用 `time.Parse("2006-01-02", s)`（UTC），违反 `ARCHITECTURE_AND_SPEC.md` §4.3，导致隔离期结束日、伦理批件到期日、周龄及里程碑投影在东八区 00:00–08:00 产生 ±1 天偏移。 | 日历投影 / 隔离期 / 伦理预警 |
| **G-017-7** | `P1 · 实验记录反向溯源缺失` | **与纯 `.md` 实验文档双向联动不对称**：① 文档内 `@cage.C-101` 的 `Ctrl+Hover`（`live_markdown.go:7220`）仅显单行 whisper 文本，不如 `@试剂` / `[[双链]]` 卡片丰富；② 动物房笼卡侧滑详情（`VivariumPeek`）虽有手动填写的单个 `ExperimentRef` 字符串，**但未接入 `VaultIndex.IndexedDoc.CageCodes` 自动反查「全部引用本笼的实验笔记」**。 | 科学笔记 ↔ 动物房 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-017-1** | **终末取材（Terminal Harvest）提交入 `-80°C` 后，源笼存栏与状态如何联动？** | **A（推荐）· 默认勾选「同步登记终末取材减员（ARRIVE 2.0）并扣减存栏」，全笼取材后自动归档**：在终末取材确认卡中默认勾选（用户可为活体采血/尾尖活检取消勾选），提交时原子记录 `AttritionEuthanasia`、扣减对应性别存栏，若存栏归 `0` 则将笼状态置为 `archived` 并留存完整 `HarvestRefs` 与 `Attritions`。<br>**B · 永远不改存栏，由用户事后手动减员**。 | **推荐 A**：既彻底防止“已取材安乐死小鼠仍在养”的严重统计错误，又通过可取消勾选兼容非终末活体采样（采血/组织活检）。 |
| **D-017-2** | **连续称重叠加层在桌面端（`≥ 960px`）的布局形态** | **A（推荐）· 居中精密仪器面板（最大宽 `560px`）+ `tok.Scrim` 背景遮罩**：桌面保持紧凑双栏读数卡 + 实体键盘直输（主键盘 + Numpad）+ 可折叠屏幕小键盘（宽屏默认紧凑展示或一键收起），告别 3200px 巨型拉伸；移动端 `< 680dp` 维持全屏贴底 `≥52px` 手套大按键。<br>**B · 桌面端也铺满全屏**。 | **推荐 A**：兼顾桌面 3.2K 视觉比例优雅与移动端动物房戴手套单手盲操效率。 |
| **D-017-3** | **称重叠加层内有未保存草稿时点击 `← 动物房` 或按 `Esc` 如何处理？** | **A（推荐）· 克制三态防丢确认**：若本笼无新增修改则直接秒关；若已录入 ≥1 只未保存体重，弹出中性模态确认「本笼已录入 N 只体重尚未保存」，提供 `保存并关闭（Primary）` / `放弃草稿` / `继续称重`。<br>**B · 关闭即自动保存落盘**。 | **推荐 A**：防止误输（如小数点输错）在按 `Esc` 取消时被静默写入历史曲线，也杜绝用户误以为已保存而丢失整笼称重。 |
| **D-017-4** | **混养笼个体身份模型（`IndividualWeights`）升级策略** | **A（推荐）· 引入稳定 `AnimalUID`（默认 `#1..#N`，支持自定义耳标/尾标 + 独立性别 `M/F` + 状态 `active/attrited/harvested`）**：减员后该个体保留在历史曲线中标灰 `已减员`，不重排其余小鼠编号，确保整个实验周期内 `#3` 始终是同一只动物！<br>**B · 保持纯 `1..TotalAnimals()` 动态序号**。 | **推荐 A**：对标 Benchling In Vivo，从根上消除减员后个体体重序列错位（科研数据真实性底线）。 |
| **D-017-5** | **动物房是否增加「按实验分组（`Group`）折叠聚合」视图模式？** | **A（推荐）· 笼架视图新增轻量分组开关 `按房间/笼架 | 按实验分组`**：不新增第 3 个顶栏 Tab，在笼架视图筛选条右侧提供切换，按 `Control / Vehicle / Low-Dose / High-Dose` 自动聚合各组笼数、总只数（`n`）、男女比例与组均重±SD，直接服务 ARRIVE 2.0 与每日给药巡检。<br>**B · 仅在筛选胶囊和台账列中按分组筛选**。 | **推荐 A**：满足科研人员按对照组/给药组逐组巡检和称重的核心心智，零界面膨胀。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **笼架 / 台账双视图与实验分组聚合**：笼架视图支持「按设施房间」与「按实验分组（`Group`）」聚合，正面清晰展示 `Group` 彩色微标、性别比例条（`♂/♀`）、GB 14925-2023 密度占比、最新体重与人道终点警示；动物台账补齐 `实验分组` 列与列头排序，表格内联改体重同步写 `WeightHistory` 并实时触发 `AssessWelfare`。
2. **戴手套 / 台式机双优「连续称重小键盘叠加层」**：移动端 `< 680dp` 提供 `≥52px` 防误触实体感数字键盘与 `mL/10g` 实时灌胃体积换算；桌面端收敛为居中 `560px` 精密仪器面板，支持主键盘 + Numpad + `←/→/Tab` 切个体 + `Enter` 进下一只/下一笼 + 未保存草稿防丢确认 + 保存后 5s Undo Toast。
3. **完整全生命周期溯源链**：入库批次（`BatchID` / `Vendor` / `CertNo` / `IACUCNo` / 隔离期）→ GB 14925-2023 自动批量建笼与拆笼谱系（`ParentCageID`）→ 稳定个体编号/性别/耳标 + 体重曲线与 ARRIVE 2.0 减员流水 → 终末取材原子入 `-80°C` 冻存盒并双向跳转 → 纯 `.md` 实验文档 `@cage` 双向反查。

### 1.2 明确不做（Non-Goals）
- 不做动物房门禁硬件/IVC 笼架温湿度 IoT 硬件直连或繁殖家系基因型孟德尔自动排配复杂 ERP。
- 不在动物房内嵌入统计显著性检验弹窗（如组间 ANOVA p-value；仅展示基础描述性均值/SD 与体重降幅百分比，统计导出走纯原始 CSV/XLSX）。
- 不为动物房另起影子存储文件（严格收口于 `<Vault>/.asterlab/pantry.jsonl` 的 `type: "vivarium"` 记录）。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

### 2.1 六步业务回路

1. **入口触点（含互斥规则）**：
   - 工作台与储藏室顶栏第 1 行切 `动物房`（`⊞ 笼架视图 | ≡ 动物台账`）；
   - `Ctrl+O` 切 `动物房` 标签直达笼卡侧滑详情（`VivariumPeek`）；
   - 实验日程点击动物里程碑（隔离期结束 / 给药 / 称重 / 取材 / IACUC 到期）直达对应笼卡；
   - 文档正文 `@cage.C-101` `Ctrl+Click` 或冻存盒组织管右键「溯源源动物笼」直达；
   - **互斥规则**：称重小键盘叠加层（`weighOpen`）、终末取材 Sheet（`harvestOpen`）、拆笼弹窗、新建/编辑笼卡弹窗互斥；叠加层打开时屏蔽主视图快捷键。
2. **前置防呆**：
   - **GB 14925-2023 密度硬校验与自动分笼预览**：批量入库超单笼上限（小鼠 5 / 大鼠 3 / 豚鼠 2 / 兔比格 1 / 斑马鱼 20）自动规划多笼（`PlanGB14925BatchCagesWithCodes`）并防笼号/架位碰撞；
   - **物种生理体重上限拦截**：称重输入超出 `SpeciesMaxWeightG`（如小鼠 > 80 g）硬拦截不可保存，防少敲小数点（把 `21.5` 打成 `215`）污染均值与灌胃量；
   - **人道终点即时预警**：单只或笼均体重较峰值/D0 下降 `≥15%` 温和警示、`≥20%` 醒目触发「达人道终点复核」（不阻断保存但明确留痕）；
   - **伦理与基因型科学真实性**：裸鼠默认 `Foxn1^nu/nu` 绝不标 `WT`；空笼禁用称重/拆笼/终末取材/减员按钮。
3. **过程反馈**：
   - 称重按键震动反馈（移动端 `mygo.Haptics.Selection()`）+ 实时刷新 `较 D0 ±X.X%` 与 `灌胃量 X.XX mL`；
   - 批量建笼/终末取材先展示精确预览胶囊（目标笼号或目标盒位 `A1–A5`），点击确认后单次合并写盘 `< 16ms`。
4. **终态收敛**：
   - 每次笼卡增删改、称重、拆笼、减员、里程碑变更、终末取材均原子写入 `<Vault>/.asterlab/pantry.jsonl`，刷新 `lastPantrySig` 并**强制调用 `syncPantryAndVivariumToShell()`**；
   - 终末取材采用两阶段预校验 + 失败全回滚（内存快照 + 仅单次写盘），杜绝半截孤儿冻存管。
5. **ERP 可恢复错误**：
   - 拆笼、删笼、顺延里程碑（已有 Undo）+ **新增称重保存、终末取材、减员记录** 统一提供 5 秒右上角 `撤销` Toast；
   - 称重叠加层退出防丢确认（D-017-3）；目标冻存盒剩余空位不足时在取材 Sheet 内明示可用空位数并支持一键新建 `-80°C` 组织盒。
6. **跨表面同步**：
   - 笼卡变动 → 笼架 ↔ 台账 ↔ `Ctrl+O` 动物房 ↔ 日历里程碑/隔离期/IACUC 事件 ↔ 冻存盒组织管双向溯源 ↔ 文档 `@cage` 悬浮卡 ↔ AsterNous `vivarium://` 全链路同帧更新。

### 2.2 八列标准 Schema / 记录契约表

| # | 记录 / 语法形态 | 载体文件 | 关键字段与规范 | 权威归属 | 可选/默认值 | 校验与安全红线 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `type: "vivarium"` | `.asterlab/pantry.jsonl` | `id, cageCode, species, strain, genotype, maleCount, femaleCount, facilityGrade, room, rackPos, dob, arrivedOn, quarantineDays, weightG, weightHistory, iacucNo, iacucExpiresOn, milestones, vendor, certNo, idMethod, animalIds, status, experimentRef, group, maxCapacity, healthNotes, updatedAt, revision, batchId, parentCageId, animals, individualWeights, harvestRefs, attritions` | `vivarium.go:36` + `pantry_store.go:88` | `status="active"`, `revision` 单调递增 | `maleCount, femaleCount >= 0`；日期统一本地时区 `YYYY-MM-DD`；**裸鼠禁默认 `WT`** | 新增 `revision`/`batchId`/`parentCageId`/`animals` 全部 `omitempty`，100% 兼容现有 JSONL |
| 2 | `animals[]`（新增稳定个体档案） | `VivariumCage.Animals` | `uid`（如 `#1` / 耳标号）, `sex`（`M\|F`）, `status`（`active\|attrited\|harvested`）, `baselineG`, `currentG`, `weights[]`, `updatedAt` | `vivarium/engine.go` | 未迁入时自动由 `IndividualWeights` 惰性映射 | 减员/取材只变更 `status`，绝不重排其他在养个体 `uid` | 双向同步兼容旧 `individualWeights` 字段 |
| 3 | `weightHistory[]` | `VivariumCage.WeightHistory` | `date`（本地 `YYYY-MM-DD`）, `weightG`, `note` | `vivarium/engine.go:35` | 同日多次称重覆写当日点位，历史日只增不改 | 表格内联改体重与连续称重共用同一写入函数 | 100% 兼容 |
| 4 | `attritions[]`（ARRIVE 2.0） | `VivariumCage.Attritions` | `id, animalId, cause (natural\|euthanasia\|outlier), dateYMD, sex, note` | `vivarium_sprint2.go` | 必填 `cause` 与 `dateYMD` | 严禁把减员样本静默从实验历史抹除，保证 ARRIVE 2.0 样本流可审计 | 100% 兼容 |
| 5 | `harvestRefs[]` | `VivariumCage.HarvestRefs` | `itemId, itemName, sourceCageId, sourceCageCode, sourceAnimalId, tissueType, boxId, boxName, boxSlot, harvestedOn` | `vivarium_sprint2.go:2114` | 与冻存管 `meta.notes` `@trace` 行双向对应 | 提交前一次性预分配全部空位，失败整体回滚 | 与 `FS-2026-016` 强契约对齐 |
| 6 | `milestones[]` | `VivariumCage.Milestones` | `id, kind (dosing\|weigh\|harvest\|wean\|check), dateYMD, title, note, done, doneAt` | `vivarium/engine.go:24` | 投影至 `TabCalendar` 只读日程 | 拆笼时自动继承未完成未来里程碑；全组顺延提供 `撤销顺延` | 100% 兼容 |
| 7 | 文档 `@cage` 引用 | 纯 `.md` 科学笔记正文 | `@cage.C-101`（支持别名与 `Ctrl+Hover` 富悬浮卡 / `Ctrl+Click` 定位） | `asterdoc/live_markdown.go:7149` + `vault/index.go:50` | 无须修改 `.md` 语法 | 不污染纯 `.md` 正文；反向索引自动汇入笼卡详情「关联实验笔记」 | 100% 兼容现有 `CageCodes` 索引 |
| 8 | AsterNous 控制面 | `read("vivarium://...")` + `act("vivarium.*")` | 12 个标准动作（建笼/更新/删笼/拆笼/称重/减员/取材/里程碑/状态等）+ 子资源 `animals/1,2,4`、`milestones`、`weights`、`welfare`、`harvests`、`attritions` | `nousadapter/adapter_vivarium.go` | 全部变更走 `WriteTierApproval` | 遵循 `MatchFilter` 全字段检索与 `group`/`sex`/`age_wk`/`alert` 过滤 | 与 `DefaultActionRegistry()` 12/12 对齐 |

---

## 3. 中环内核：架构、Go 接口、算法与性能预算

### 3.1 统一称重、谱系与终末取材事务契约

```go
// internal/tools/vivarium.go — 补齐结构化批次、谱系与乐观版本字段
type VivariumAnimal struct {
    UID       string        `json:"uid"`                 // 稳定个体编号/耳标，如 "#1" 或 "E-104"
    Sex       string        `json:"sex,omitempty"`       // "M" | "F"
    Status    string        `json:"status"`              // "active" | "attrited" | "harvested"
    BaselineG float64       `json:"baselineG,omitempty"` // D0 基线体重 (g)
    CurrentG  float64       `json:"currentG,omitempty"`  // 最新体重 (g)
    History   []WeightEntry `json:"history,omitempty"`   // 个体纵向体重轨迹
    UpdatedAt string        `json:"updatedAt,omitempty"`
}

// RecordInlineCageWeight 供动物台账 ScrubNumber 调用：同步更新 WeightG、当日 WeightHistory 并返回 WelfareReport
func (w *Workspace) RecordInlineCageWeight(cageID string, nextWeightG float64) (vivarium.WelfareReport, error)

// CommitWeighCageAtomic 提交整笼个体称重草稿，返回可一键撤销的前态快照
type WeighUndoSnapshot struct {
    CageID        string
    PrevCage      VivariumCage
}
func (w *Workspace) CommitWeighCageAtomic(cageID string, advanceNext bool) (WeighUndoSnapshot, bool)

// CommitHarvestAtomic 两阶段预检 + 内存事务克隆 + 单次合并写盘 + 可选同步登记 ARRIVE 2.0 减员与空笼归档
type HarvestCommitOptions struct {
    RecordAttritionAndDecrement bool // 默认 true（D-017-1），活体采血可取消勾选
    ArchiveWhenEmpty            bool // 默认 true
}
type HarvestUndoSnapshot struct {
    CreatedItemIDs []string
    PrevCages      []VivariumCage
    CreatedBoxID   string
}
func (w *Workspace) CommitHarvestAtomic(opts HarvestCommitOptions) ([]vivarium.HarvestCryoRef, HarvestUndoSnapshot, error)
```

### 3.2 性能与安全预算表

| 操作 / 场景 | 目标预算（P95） | 保证机制 |
|---|---|---|
| 500 笼动物房加载与筛选（品系/分组/性别/福利警报） | `≤ 5 ms` | 预建 `search.PreparedFuzzyText` + `AssessWelfare` 惰性/版本缓存 |
| 称重小键盘按键响应（输入数字 → 重算 Δ% 与灌胃 `mL`） | `≤ 4 ms`（240Hz 级跟手） | 纯内存 O(1) 运算；仅局部更新读数卡与当前个体胶囊 |
| 终末取材批量入 `-80°C`（20 管）落盘 | `≤ 8 ms` | 合并 1 次 `savePantryMeta` + 1 次 `saveVivarium` + 1 次 `syncPantryAndVivariumToShell` |
| 科学安全与合规红线 | **0 静默违规** | 本地时区 `time.ParseInLocation`；物种生理上限硬拦截；GB 14925 密度提示；裸鼠非 `WT`；ARRIVE 2.0 减员不可静默抹除 |

---

### 3.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2`（体重 `g` 与灌胃量 `mL` 仪器分度修约、本地时区）、`SCI-003.2`（稳定个体 `AnimalUID` 防止减员后编号错位与伪重复）、`SCI-005.1`（GB 14925-2023 密度硬校验、物种生理体重上限硬拦、人道终点 `≥15% / ≥20%` 预警）、`SCI-005.2` / `SCI-005.3`（ARRIVE 2.0 减员留痕与终末取材两阶段原子事务）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `Species` / `Strain` / `Genotype` | `VivariumCage` | 主面板露出 | 裸鼠默认 `Foxn1^nu/nu`，严禁标 `WT` |
| `Group` / `MaleCount` / `FemaleCount` | `VivariumCage` | 主面板露出（台账补 `实验分组` 列） | 混性别合笼显式提示 |
| `VivariumAnimal`（`uid`, `sex`, `status`, `baselineG`, `currentG`） | `vivarium/engine.go` | 主面板露出（称重叠加层） | 减员个体保留标灰，绝不重排其余 `#N` |
| `WeightG` / `WeightHistory` / `WelfareReport` | `RecordInlineCageWeight` | 主面板露出（含 `Δ%`） | 台账内联改体重必写历史并重算福利告警 |
| `Attritions`（`natural/euthanasia/outlier`） | ARRIVE 2.0 | 主面板露出（历史留痕） | 严禁静默删除减员个体 |
| `HarvestRefs` / `RecordAttritionAndDecrement` | `CommitHarvestAtomic` | 主面板露出（取材确认默认勾选） | 活体采血/尾检可取消勾选；失败全回滚 |

3. **默认模式与台面心智声明**：默认按房间/笼架分组（可切「按实验分组」巡检），终末取材默认勾选「同步登记安乐死减员并扣减存栏」防止已安乐死小鼠仍在养统计出错；称重叠加层在桌面收敛为 `560px` 居中仪器面板、在移动端维持 `≥52px` 手套大按键，未保存关闭必弹三态防丢确认。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 体重 `weightG` | `g`（`tnum`） | 天平精度 `0.1 g`（如 `21.4 g`） | 负值或超 `SpeciesMaxWeightG`（如小鼠 `> 80 g`）硬阻断 |
| 灌胃给药量 | `mL`（`mL/10g` 切换） | `0.01 mL`（如 `0.20 mL`） | 无合法体重或超上限时显示 `—` |
| 体重降幅 / 人道终点 | `%`（`tnum`） | `1` 位小数（如 `-20.3%`） | `≥15%` 温和警示、`≥20%` 标示「达人道终点复核」 |
| 隔离期 / IACUC 日期 | 本地 `YYYY-MM-DD` | 整数周龄 / 天数 | 严禁 UTC 零点 ±8h 偏移 |

5. **真实湿实验台面演练（Bench Walkthrough）**：`C-101` 笼 5 只 `C57BL/6J` 雄鼠（D0 基线 `22.0 g`）：称重叠加层误敲 `215` → 触发小鼠 `>80 g` 硬拦并清空灌胃量；改输 `17.5 g` → 显示较 D0 `-20.5%` 达人道终点提醒、`0.1 mL/10g` 灌胃 `0.18 mL`；记录 `#2` 减员后 `#3–#5` 身份编号不变；终末取材 5 份肝组织入 `-80°C` `A1–A5` 自动扣减存栏至 `0` 并归档保留全链溯源。

---

## 4. 中环前端八维完备契约

### 4.1 视觉解剖、Token 绑定与 `5+N` 有限状态机
```text
┌─ 动物房主视图 ──────────────────────────────────────────────────────────────┐
│ 试剂耗材  动物房                 [⊞ 笼架视图 | ≡ 动物台账]  [连续称重] [+ 建笼]│
│ 🔍 搜笼号 / 品系 / 分组 / 基因型 / 批件…   [按房间 | 按分组] [高危警报·2]    │
├─────────────────────────────────────────────────────────────────────────────┤
│ 笼架视图（按分组）：                                                         │
│  ▾ Model-HighDose（3 笼 · 15 只 · 8♂/7♀ · 均重 21.4±0.8 g）  [全组称重]     │
│    ┌───────────────────┐  ┌───────────────────┐  ┌───────────────────┐     │
│    │ C-101  [Model-HD] │  │ C-102  [Model-HD] │  │ C-103  [Model-HD] │     │
│    │ C57BL/6J · WT     │  │ 5♂/0♀ · 8w · 21.2g│  │ ⚠ 体重 -16.2%     │     │
│    └───────────────────┘  └───────────────────┘  └───────────────────┘     │
│ 台账视图：勾选 | 笼号 | 实验分组 | 物种品系 | 基因型 | 存栏 | 周龄 | 体重 | 位置 | 批件 | 状态 │
└─────────────────────────────────────────────────────────────────────────────┘

┌─ 连续称重小键盘叠加层（桌面居中 max-w 560px / 移动全屏贴底） ─────────────────┐
│ [← 动物房]   C-101 · C57BL/6J · Model-HD                       [1 / 6 笼]   │
│ [#1 ✓ 21.2g]  [#2 称重中 19.8g]  [#3 待测]  [#4 待测]  [#5 待测]            │
│ ┌─────────────────────────────┬───────────────────────────────────────────┐ │
│ │ 个体 #2 (♂)                  │ 灌胃量 · 0.1 mL/10g ▾                     │ │
│ │ 19.8 g                      │ 0.20 mL                                   │ │
│ │ 较 D0 -10.4% (折线微图)      │ (点击切 0.1 / 0.2 / 自定义 mL/kg)         │ │
│ └─────────────────────────────┴───────────────────────────────────────────┘ │
│  [  7  ]  [  8  ]  [  9  ]    <- 移动端 ≥52px 手套按键；桌面支持主键盘+Numpad│
│  [  4  ]  [  5  ]  [  6  ]                                                  │
│  [  1  ]  [  2  ]  [  3  ]                                                  │
│  [  .  ]  [  0  ]  [  ⌫  ]                                                  │
│  [上一只]              [保存并进 #3 → / 保存并进 C-102 →]                     │
└─────────────────────────────────────────────────────────────────────────────┘
```
- **Token 与色彩规范**：分组标签颜色统一走 `theme.CategoricalColor(cg.Group, dark)`；性别比例条与福利预警统一用 `tok.InfoText`/`tok.Warning`/`tok.Danger`；叠加层背景遮罩统一 `tok.Scrim`；体重、周龄、灌胃量全部启用 `FontFeatures("tnum")` 并保留数值与单位间 1 空格（`21.4 g`、`0.20 mL`）。
- **`5+N` 有限状态机**：
  1. `Ideal`：笼架/台账正常展示，统计与福利警报实时同步；
  2. `Loading`：冷启动加载 `VivariumCages` 轻量骨架；
  3. `Partial`：缺 DOB/批件/分组的笼卡优雅显示 `—`，不误报过期或超密；
  4. `Empty-FirstRun`（0 笼）：居中引导 +「+ 登记首笼（支持 GB 14925 自动分笼）」；
  5. `Empty-Filter`（筛选无命中）：明确原因 +「清除筛选」；
  6. `Empty-Cage`（存栏为 0 / 已归档笼）：保留完整历史体重、ARRIVE 2.0 减员与 `-80°C` 取材溯源只读展示，禁用称重/拆笼/取材按钮；
  7. `Weigh-OverMax`（输入超物种生理上限）：读数变危险色 + 单行阻断说明 + 灌胃量显 `—` + 禁保存；
  8. `Weigh-HumaneEndpoint`（体降 `≥20%`）：读数标红 +「较 D0 -21.3% · 达人道终点」+ 允许保存并在侧滑详情高亮复核提醒。

### 4.2 交互、焦点、键盘、中文 IME 与 `Esc` 退栈
- **统一笼卡/台账行右键菜单（`kit.ContextMenu`）**：`快速查看` / `编辑笼卡` / 分隔线 / `连续称重` / `拆笼分笼` / `终末取材入 -80°C` / `记录减员` / `复制 @cage 引用` / 分隔线 / `状态切换 ▸`（检疫 / 在养 / 实验中 / 繁育 / 归档）/ `删除笼卡`（危险项 + 5s Undo）。
- **称重小键盘叠加层完整键盘映射**：
  - 非自定义系数输入态：主键盘 `0–9` + 小键盘 `Numpad 0–9`、`.` / `NumpadDecimal`、`Backspace`/`Delete`、`Enter`/`NumpadEnter`（确认当前个体并推进下一只；末只保存整笼并进筛选队列下一笼）、`←`/`→` 或 `Tab`/`Shift+Tab` 在 `#1..#N` 间切换；
  - `weighCustomMode == true` 时将键盘让渡给 `mL/kg` 输入框并挂 `guardTextInputIME`，按 `Enter` 退出输入回归称重态；
  - `Esc`：有未保存草稿时弹三态防丢确认（D-017-3），无草稿立即关闭叠加层并归还焦点至触发笼卡。
- **IME 保护**：新建/编辑笼卡表单（品系、分组、伦理批件、健康备注）、减员表单、里程碑表单全部挂 `guardTextInputIME(...)`。

### 4.3 防御式 MyGo 布局（4 视口 × 4 主题）
| 视口档位 | 布局契约 |
|---|---|
| **`3.2K` / `1440px`** | 笼架自适应多列卡片；称重叠加层居中限宽 `max-w 560px` + `DialogRadius` + `tok.Scrim`；台账 11 列（含 `实验分组`）舒适展开 |
| **`960px`** | 台账外包 `ScrollX`（`MinWidth(1080)`）+ 卡片 `Overflow(Clip)`；筛选胶囊自动横滚不爆顶；编辑表单内 `Label+Input` 原子成组不拆行 |
| **`402×874`（移动端）** | 笼架单列大卡片；点击「连续称重」全屏铺开，底部 `≥52px` 实体感 3×4 数字按键 + `≥48px` 主按钮，单次 `SafeArea` 贴合 Home Indicator；遮罩统一 `tok.Scrim` |
| **4 套主题** | 浅色 / 暖纸 / 深色 / OLED 纯黑下高对比读数、人道终点警示色与分组分类色全部可读 |

### 4.4 横向兄弟组件清扫表
| 兄弟表面 / 文件 | 需对齐隐患 | 状态 |
|---|---|---|
| `main.go:5177-5183` | `SaveVivarium` 补调 `a.syncPantryAndVivariumToShell()` | `[ ]` 必修 |
| `internal/vivarium/engine.go:453` | `parseYMD` 改为 `time.ParseInLocation("2006-01-02", s, time.Local)` | `[ ]` 必修 |
| `internal/tools/vivarium.go:1596-1665` | 台账补 `实验分组` 列；内联 `ScrubNumber` 改体重接入 `RecordInlineCageWeight` | `[ ]` 必修 |
| `internal/tools/vivarium_sprint2.go:1287-1640` | 称重叠加层桌面限宽 `560px` + Numpad/`←/→`/`Tab` + 未保存防丢确认 + 保存 Undo | `[ ]` 必修 |
| `internal/tools/vivarium_sprint2.go:2114-2209` | `CommitHarvestAtomic` 原子化 + 默认联动减员归档（D-017-1）+ Undo | `[ ]` 待实施 |
| `internal/asterdoc/live_markdown.go:7220` | `@cage.C-101` `Ctrl+Hover` 升级为富信息只读浮卡（复用 `FE-2026-004` 220ms/260ms 时序） | `[ ]` 待实施 |
| `internal/tools/pantry_boxes.go:1937` | 冻存盒组织管右键直出「溯源源动物笼」一键跳回 `VivariumPeek` | `[ ]` 与 `FS-2026-016` 联动 |

### 4.5 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 创建/分笼路径**（单笼新建 / GB 14925 批量建笼 / 复制上一笼 / 拆笼 / AsterNous `vivarium.*`） | 全路径复用唯一架位与笼号碰撞检测；裸鼠自动 `Foxn1^nu/nu`；批次建笼与拆笼写入 `BatchID`/`ParentCageID`；拆笼后立即同步日历与 `Ctrl+O` | `TestVivarium_AllCreateAndSplitLineageSync` |
| **2. × 连续称重叠加层 × 键盘/触控/滚动**（桌面主键盘+Numpad / 移动端手套点击 / 切换自定义 `mL/kg`） | 切换自定义 `mL/kg` 时主键盘不抢走输入；超上限拦截不崩溃；切回笼架后原列表滚动位置与筛选条件完整保留 | `TestVivarium_WeighOverlayKeypadAndDraftGuard` |
| **3. × 内联改表与表单回写重绘**（台账 `ScrubNumber` 改体重 / 侧滑详情记录减员 / 编辑笼卡） | 台账改体重同时更新 `WeightHistory` 并触发福利评估；侧滑表单键入中文 IME 0 次丢焦；`SaveVivarium` 回声不关闭当前打开的侧滑抽屉 | `TestVivarium_TableWeightHistoryAndIMEStability` |
| **4. × 边界与极值态**（0 只空笼、超密度 6 只小鼠、体重跌 20.0% 临界值、生理上限 80.1g、东八区 00:30 隔离期到期） | 空笼禁称重/拆笼/取材；20.0% 精准触发人道终点；80.1g 硬拦；本地时区 00:30 零 ±1 天偏移 | `TestVivarium_WelfareThresholdsAndLocalTimezone` |
| **5. × Undo/Redo 与多表面联动**（称重保存 / 拆笼 / 删笼 / 终末取材入 `-80°C` ↔ 冻存盒 / 日历 / `Ctrl+O` / `@cage`） | 终末取材点 `撤销` 同时清理 `-80°C` 对应孔位管、恢复源笼存栏与 `HarvestRefs`；任意变更后日历里程碑与 `Ctrl+O` 同帧刷新 | `TestVivarium_CrossSurfaceSyncAndAtomicUndo` |
| **6. × 4 视口极端宽度**（`3.2K / 1440 / 960 / 402`） | `3.2K` 称重叠加层居中限宽 `560px` 不拉宽变形；`960px` 台账 `ScrollX` 不溢卡；`402×874` 称重按键 `≥52px`、单次 SafeArea、遮罩 `tok.Scrim` | `TestVivarium_DefensiveLayout4Viewports` |

---

## 5. 端到端同步、多端合并与原子 Undo

- **JSONL 同步合并**：为 `VivariumCage` 新增单调递增 `Revision int64` 字段并写入 `pantryVivariumRecord`，与 `syncengine.MergePantryJSONL` 的实体合并规则（最高 `revision` → 最新 `updatedAt` → hash）完全对齐，消除仅靠分钟级 `UpdatedAt`（`"2006-01-02 15:04"`）在同分钟并发编辑时退回 hash 比较的隐患（同时将 `UpdatedAt` 升级为 RFC3339 秒级本地时间，读取兼容旧分钟格式）。
- **全操作单步原子 Undo**：补齐称重保存、终末取材、减员记录的 5 秒右上角 `撤销` Toast（与既有拆笼、删笼、顺延里程碑形成 100% 统一的安全网）。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 与拍板）**：交付可交互 Prototype（覆盖：笼架按分组聚合 + 台账 `实验分组` 列 + 桌面 `560px` 居中/移动全屏连续称重叠加层 + 未保存防丢确认 + 终末取材同步减员选项），确认 `D-017-1 ~ D-017-5`。
- **Phase 1（P0 Bug 修复与内核升级）**：`SaveVivarium` 补调 `syncPantryAndVivariumToShell()`、`vivarium/engine.go` 本地时区修正、`VivariumCage` 扩展 `Revision/BatchID/ParentCageID/Animals`、`RecordInlineCageWeight`、`CommitHarvestAtomic`。
- **Phase 2（交互闭环与文档双向溯源）**：称重叠加层桌面限宽 + Numpad/`←/→`/`Tab` + 未保存防丢确认 + Undo；台账 `实验分组` 列与排序；笼架「按实验分组」视图；笼卡详情「关联实验笔记」反向列表 + 正文 `@cage` 富浮卡。
- **Phase 3（清扫与实机验真）**：L1 全套自动化门禁 + L2 4 视口 × 4 主题 `@2x` 人工审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 · 根因防回归单测**：`TestVivarium_SaveSyncsCalendarAndPalette`（验证修复 `main.go:5177`）+ `TestVivarium_TableScrubWeightLogsHistoryAndWelfare`（验证修复 `vivarium.go:1653`）。
- [ ] **L1 · 称重、谱系与取材事务单测**：`TestVivarium_WeighOverlayCloseDirtyGuardAndUndo`、`TestVivarium_IndividualAnimalStableUIDAfterAttrition`、`TestVivarium_HarvestAtomicRollbackAndDecrement`、`TestVivarium_LocalTimezoneQuarantineAndIACUC`。
- [ ] **L1 · 静态与帧不变量门禁**：`check_ui_hygiene.py`（0 违规）、`check_mygo_vet.py`（0 违规）、`go test -race ./...`、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：`3.2K / 1440 / 960 / 402` × 4 主题下实拍笼架（按房间/按分组）、11 列动物台账、桌面居中与移动全屏称重叠加层、终末取材确认卡、正文 `@cage` 浮卡。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | 动物房保存后日历里程碑与 `Ctrl+O` 不刷新；`parseYMD` 用 UTC 存在 ±8h 偏移 | `main.go:5177` `SaveVivarium` 漏调 `syncPantryAndVivariumToShell()`；`vivarium/engine.go:453` 用 `time.Parse` | 同步纳入 `FS-2026-015` `reagent/engine.go` 与 `FS-2026-016` `SavePantryBoxes` | 待落 `TestVivarium_SaveSyncsCalendarAndPalette` & `TestVivarium_LocalTimezoneQuarantineAndIACUC` | 本 RFC §0.5 & §3 |
| 2026-12-29 / 全量源码审计 | 动物台账缺失 `实验分组` 列；表格内联改体重不写 `WeightHistory` 也不触发人道终点复核 | `vivarium.go:1596` 10 列定义漏 `Group`；`vivarium.go:1653` 直接写 `WeightG` 绕过历史与福利函数 | 统一所有体重写入入口走 `RecordInlineCageWeight` / `CommitWeighCageAtomic` | 待落 `TestVivarium_TableScrubWeightLogsHistoryAndWelfare` | 本 RFC §0.5 & §3.1 |
| 2026-12-29 / 全量源码审计 | 称重叠加层桌面无最大宽度限制、关闭时未保存草稿静默丢、缺 Numpad/Undo；终末取材未联动减员与原子回滚 | `vivarium_sprint2.go:1389` `Width(Fill)` 无 `MaxWidth`；`L1078` 关闭未提示草稿；`L2114` 逐管写入未扣源笼存栏 | 统一对齐 `FS-2026-015`/`016` 全部 LabOps 写入动作 5s Undo 契约 | 待落 `TestVivarium_WeighOverlayCloseDirtyGuardAndUndo` & `TestVivarium_HarvestAtomicRollbackAndDecrement` | 本 RFC §0.5 & §4 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 `pantry.jsonl` v2 笼卡记录同步升级**：`pantry_store.go` 与 `internal/syncengine/pantry_merge.go` 为 `vivarium` 记录补齐 `Revision`、旧本地分钟时间戳向 RFC3339 归一化与 `Deleted` 墓碑交换律合并 | — | `prototypes/mygo-run/pantry_store.go` / `internal/syncengine/pantry_merge.go` | `TestPantryV2TxRecordsRevisionsAndV1Migration`、`TestMergePantryJSONLV2UnionTxAndRevisionTombstones` | 标为 `Partially Implemented (W3 pantry.jsonl v2 Vivarium Revision/Tombstone L1 Verified) · M2 Pending` |
