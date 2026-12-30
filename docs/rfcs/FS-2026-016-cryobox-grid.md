# [FS-2026-016] 冻存盒（Cryobox）：9×9 网格存取、空位/占位右键菜单、盒子弹窗与样本批次溯源

- **状态**：`Partially Implemented (W3 pantry.jsonl v2 Box Revision/Tombstone L1 Verified) · M2 Pending`（Wave 3 已在 `pantry_store.go` 与 `pantry_merge.go` 为 `box` 记录补齐 `Revision` / RFC3339 `UpdatedAt` / `Deleted` 墓碑与交换律合并；网格交互/右键/键盘/`looseQuery` 与 D-016-1..4 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：`AsterLab/prototypes/mygo-run/{pantry_store.go, main.go}` + `internal/tools/{pantry_boxes.go, pantry_shelf.go, vivarium_sprint2.go}` + `internal/nousadapter/adapter_pantry.go` + `internal/uikit/labsticker`
- **关联交叉 RFC（单一权威，双向互链）**：[XC-2026-003 LabOps 单真源与跨表面投影合并](XC-2026-003-labops-single-truth-sync.md) · [XC-2026-004 跨实体引用与 `-80°C` 双向溯源](XC-2026-004-inline-entity-refs-traceability.md) · 兄弟资产：[FS-2026-015 试剂库](FS-2026-015-pantry-reagents.md) · [FS-2026-017 动物房](FS-2026-017-vivarium-animals.md)
- **对标标杆**：Benchling Box Management（标准 9×9 / 10×10 / 96 孔空间矩阵 + 批量连放 + 孔位交换/转移 + 批次与生物样本溯源）、Obsidian / Linear（单步右键直达 + `Esc` 逐层退栈 + 零闪烁局部刷新）、Apple Photos（30 秒寻管聚光灯视觉聚焦）

```yaml rfc-status
module: "实验室资产 LabOps"
ceo_summary: "冻存盒 v2 版本与墓碑合并已过 L1；待 M2 补齐网格搬运/互换、缩容冲突拦截与移动端抽屉。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-016-1"
    question: "冻存盒孔位「移动」与「交换」的交互形态？"
    options:
      - "推荐：点选搬运 + 目标占位一键互换（拖拽后续增强）"
      - "必须鼠标拖拽完成"
  - id: "D-016-2"
    question: "缩小盒子行列尺寸时越界孔位仍有管如何处理？"
    options:
      - "推荐：硬拦截禁用保存并列明冲突坐标"
      - "自动移出到暂存区"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与单真源闭环** | `[~]` W3 持久化已升级 | **已做（Wave 3）**：`prototypes/mygo-run/pantry_store.go` 与 `internal/syncengine/pantry_merge.go` 为 `box` 记录补齐 `Revision`、RFC3339 `UpdatedAt`、`Deleted` 墓碑与交换律合并（对齐 `XC-2026-003`）。**待做（M2）**：`looseQuery` 池化、`SavePantryBoxes` 广播、空/占孔右键、方向键导航与 D-016-1..4 | 2026-12-30 |
| **中环 · 内核与八维完备契约** | `8/8` 已深审 | 修复 `looseQuery` 渲染期重建丢输入 Bug、补齐 `SavePantryBoxes` 同步 Shell、空/占孔右键与方向键导航、孔位交换/跨盒转移/批次聚合、完整兄弟清扫与六轴矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 v2 同步已通过 | `pantry_v2_test.go`（`TestPantryV2TxRecordsRevisionsAndV1Migration`）+ `internal/syncengine/pantry_merge_v2_test.go` `-race` 全绿；*待 M2 补 9×9 网格/缩容/右键单测* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 9×9 网格、寻管聚光灯、空/占孔右键、移动端双指缩放 Sheet 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-016-1** | `P0 · 渲染期重建丢输入` | **「从货架快速放入」搜索框每次重绘被清空**：`pantry_boxes.go:2337` 在 `renderBoxInspectorPanel` 渲染体内直接执行 `looseQuery := ui.NewSignal("")`（未使用 `w.pool()` 池化），导致切换孔位、点击预设管数或任意 `w.Invalidate()` 均瞬间清空用户已输入的筛选词并打断焦点。 | 冻存盒右侧检查器 |
| **G-016-2** | `P0 · 跨表面刷新遗漏` | **修改/新建/删除冻存盒未同步刷新 Shell 投影**：`main.go:5167-5173` 的 `SavePantryBoxes` 回调只更新 `a.lastPantrySig`，**未调用 `a.syncPantryAndVivariumToShell()`**。重命名冻存盒、修改 `-196°C` 液氮罐号/提篮号（`Canister`/`Rack`）后，`Ctrl+O`、右抽屉和首页显示的试剂盒位路径停留在旧名称。 | 主视图 ↔ `Ctrl+O` ↔ 右抽屉 |
| **G-016-3** | `P1 · 空位/占位右键半截开环` | **9×9 网格右键菜单缺少核心台面高频动作**（实查 `pantry_boxes.go:1937-2007`）：<br>① **空位右键**仅有 1 项「存入试剂到此孔位」（强制弹新建表单），**缺失「放入货架已有试剂…」「整排放入（PCR 盒）」「移入当前搬运管（移动模式下）」**；<br>② **占位右键**仅有 4 项（查看编辑/领用1管/复制坐标/从此孔位取出），**缺失「移至其他孔位」「交换孔位」「转移至其他收纳盒…」「分装/顺填相邻空孔」「溯源至动物笼（仅终末取材组织管显示）」**；<br>③ **「从此孔位取出」与「移除收纳盒」均无 Undo Toast**；<br>④ **货架上的盒子右键**（`pantry_shelf.go:4325-4336`）仅有 2 项（「打开收纳盒」「编辑盒子信息」），缺少「复制盒清单」「导出盒图 CSV」「移除收纳盒」。 | 冻存盒网格 / 货架盒卡 |
| **G-016-4** | `P1 · 领用与孔位释放脱节` | **冻存管扣减归零后仍死占孔位**：`pantry_boxes.go:1976-1987` 孔位右键「领用 1 管」直接调 `QuickDispensePantryItem(id, 1, unit, op)`，当最后 1 管被领用完（余量归 `0`、状态变 `exhausted`）时，既不提供 Undo，也不在 Toast 中提示「已领空 · 释放孔位」，用户必须再右键一次手动「从此孔位取出」。 | 9×9 / 10×10 冻存盒 |
| **G-016-5** | `P1 · 网格键盘导航与无障碍缺失` | **9×9 网格不支持方向键巡格**：`pantry_boxes.go:1218` 仅绑定了 `Esc` 退栈，未支持 `↑/↓/←/→` 在 `A1–I9` 间移动选中孔位、`Enter` 打开详情/新建、`Delete/Backspace` 取出孔位、`M` 进入移动模式；对桌面纯键盘核对整盒冻存管极不友好。 | 桌面冻存盒内页 |
| **G-016-6** | `P1 · 盒子缩容防呆与弹窗校验盲区` | **编辑已有盒子缩小行列数时的孤儿孔位风险**：`pantry_boxes.go:2484-2600` 允许在编辑盒子弹窗修改 `Rows`/`Cols`（如 10×10 改成 9×9），若 `J1–J10` 或 `A10–I10` 已有试剂占据，需硬拦或提示越界孔位处理，避免试剂在网格中“隐身消失”却仍占用 `meta.BoxID`。 | 新建/编辑盒子弹窗 |
| **G-016-7** | `P2 · 样本批次聚合与动物溯源弱` | **同批号/同细胞系多管分装与动物取材溯源不够直观**：① 选中某管时，网格未柔和圈亮该试剂**占用的全部同源孔位**（如 `A1–A6` 同一批次冻存细胞）或同 `LotNo` 批次管；② 终末取材入 `-80°C` 的组织管（`isHarvestedTissueTube`）在网格检查器与右键菜单中**未直出「跳转到源动物笼 `@cage.xxx`」**按钮（尽管 `vivarium_sprint2.go:2212` 已有 `TraceAnimalFromPantryItem`）。 | 生物样本 / 动物组织管 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-016-1** | **孔位「移动」与「交换」的交互形态** | **A（推荐）· 点选搬运 + 目标占位支持一键交换（保留拖拽为后续增强）**：选中占孔点「移至其他孔位」（或右键/按 `M`）进入搬运态，点击空位直接移入；点击另一占孔时自动弹出极轻确认（或直接提示「与 B3 互换孔位」）完成**原子互换**，全程 `Esc` 可取消，桌面/平板/触控 100% 稳定。<br>**B · 纯鼠标拖放（Drag & Drop）**：直接拖拽格子松手落位。 | **推荐 A**：桌面精确操控、平板触控与 `-80°C` 戴手套核对均不易误触，且规避 MyGo 嵌套 `ScrollView` 内拖拽冲突；后续可在同套 `MoveOrSwapSlot` 内核之上叠加桌面拖拽手势。 |
| **D-016-2** | **编辑盒子缩小行列时若超出边界的孔位有管，如何处理？** | **A（推荐）· 硬拦截并明示冲突坐标**：检测到目标尺寸之外存在已占孔位（如 `J1, J2, A10`）时，禁用「保存」并在表单下方单行提示「J1、J2、A10 仍有 3 管样本，请先移出或调大规格」，零静默失踪。<br>**B · 自动把越界管退回温区货架**。 | **推荐 A**：绝不静默拆散已建好的物理盒坐标（铁律 3 零静默猜测）。 |
| **D-016-3** | **同批号 / 同多孔位样本的高亮联动** | **A（推荐）· 选中联动柔亮同源孔 + 检查器展示批次概览**：点击一个占多孔（如 `A1–A6`）的细胞株或含 `LotNo` 的样本管时，网格中其余同源孔位显示柔和 `1.5px tok.Accent.Alpha(0.55)` 联结边；右键支持「高亮同批号全部管」。<br>**B · 仅高亮当前点击单孔**。 | **推荐 A**：科研人员在 9×9 冻存盒中最常找“这批 P3 代细胞一共还有几管、都在哪几格”。 |
| **D-016-4** | **移动端冻存盒默认交互模式（`402×874`）** | **A（推荐）· 全屏双指缩放矩阵 + 底部精简抽屉**：保留 `renderMobilePantryBoxSheet` 的 `mobile.Zoom` 捏合缩放，单击孔位在底部紧凑条显示管名/批号/余量 + 两大按钮「快扣 1 管 / 详情」，长按孔位弹 `MobileSheet`（移动/取出/溯源）。<br>**B · 移动端默认切为纯列表视图，网格作为次级入口**。 | **推荐 A**：低温冷库找管核心靠「几行几列」的物理空间位置感，捏合缩放 + 30 秒寻管聚光灯不可替代。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **标准物理盒型全覆盖**：稳定承载 6 种预置盒型（`9×9` 冻存盒、`10×10` 小管径盒、`5×10` EP 管盒、`5×5` 15 mL 管架、`4×4` 50 mL 管架、`8×12` 96 孔 PCR 盒）及自定义 `1..12 × 1..12` 行列；`-196°C` 液氮盒完整支持 `罐号 (Canister) · 提篮/架号 (Rack) · 盒名 · 孔位` 四级坐标。
2. **空位/占位完整右键与键盘存取闭环**：在网格内无需跳转离开即可完成「新建入孔 / 从货架单管或批量顺填入孔 / 孔内移动与互换 / 跨盒转移 / 领用 1 管 + Undo / 取出释放 + Undo / 动物组织管溯源跳转」。
3. **30 秒冷库寻管聚光灯**：从 `Ctrl+O`、货架搜索、文档 `@试剂` 或动物房取材溯源跳转入盒时，自动点亮目标孔位聚光灯（其余非目标孔降暗至 `0.20` 透明），按 `Esc` 或点击其他孔位瞬时退出聚光灯。
4. **批次与生物样本强关联**：呈现 `ItemType`（试剂/细胞/菌株/质粒/组织）、代次（`Passage`）、批号（`LotNo`）、冻存日（`FrozenOn`）及动物房双向溯源链（`@cage.C-101 #1 (肝) ↔ -80°C 盒#4 · A1`）。

### 1.2 明确不做（Non-Goals）
- 不做 3D 旋转冷库动画或拟物液氮雾气粒子特效（遵守几何化与克制设计铁律）。
- 不做盒内任意自由像素摆放（严格遵循标准 `A1..L12` 离散行列矩阵）。
- 不把冻存盒独立成另一套数据库文件（继续收口于 `<Vault>/.asterlab/pantry.jsonl` 的 `type: "box"` 与 `meta.boxId/boxSlot/boxSlots`）。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

### 2.1 六步业务回路

1. **入口触点（含互斥规则）**：
   - 货架视图点击温区内的冻存盒卡片 → 进入盒内空间视图（桌面为右主区原地切入带面包屑 `← 返回货架`；移动端弹 `renderMobilePantryBoxSheet`）；
   - 货架/表格/`Ctrl+O`/文档 `@试剂`/动物房取材溯源点击「定位」→ 直接打开所属盒并激活目标孔聚光灯；
   - 顶部快捷切换条（`len(PantryBoxes) > 1`）实现多盒一键切换；
   - **互斥规则**：打开盒子配置弹窗（`PantryBoxDialogOpen`）或管详情弹窗（`PantryDialogOpen`）时，自动暂停网格快捷键（方向键/`M`/`Delete`）与空/占孔右键。
2. **前置防呆**：
   - 坐标归一化（`c02` → `C2`）与越界校验（`ParseBoxSlot(slot, box.Rows, box.Cols)`）；
   - 碰撞检测（单孔放入、批量顺填 `FindConsecutiveEmptySlots`、PCR 整排 8 联管放入 `PlaceReagentInPCRStrip` 均检查剩余连续空位）；
   - 编辑缩容冲突拦截（按 D-016-2）；新建/编辑盒名非空与行列合法范围 `[1, 12]` 校验。
3. **过程反馈**：
   - 网格渲染、盒内模糊搜索高亮、按效期/按品目着色切换、孔位选中与移动 `< 16ms` 零卡顿；
   - 进入搬运模式顶部明确显示可取消胶囊「移动模式：点击空孔移入或占孔互换（`Esc` 取消）」，光标悬停空孔显示目标预览提示。
4. **终态收敛**：
   - 盒位变动原子写入 `pantry.jsonl`（同时更新 `meta.boxId/boxSlot/boxSlots` 与可读 `reagent.location` 字符串），刷新 `lastPantrySig` 并调用 `syncPantryAndVivariumToShell()`；
   - 领用、移动、互换、取出、删盒全部落定明确终态，绝不残留半截 `boxMoveItemID`。
5. **ERP 可恢复错误**：
   - 空间不足（如请求连放 6 管但仅剩 4 空位）在检查器内单行克制提示可用空位数，绝不部分写入半截数据；
   - 单孔取出、移动/互换、删除空盒均提供 5 秒右上角 `撤销` Toast；删除含管盒子时保留现有安全退回温区货架机制（`pantry_boxes.go:727-744`）并附带 `撤销` 恢复整盒与全部孔位映射。
6. **跨表面同步**：
   - 盒子改名/换温区/换液氮罐号 → 货架分组归属、表格「位置」列、`Ctrl+O` 副标题、右抽屉位置文本、文档 `@试剂` 悬浮卡位置、备料速记本左栏盒位、动物房 `HarvestRefs` 展示名全部即时刷新。

### 2.2 八列标准 Schema / 记录契约表

| # | 记录 / 字段 | 载体 | 规范定义 | 权威归属 | 默认值 | 校验与红线 | 兼容性 |
|---|---|---|---|---|---|---|---|
| 1 | `type: "box"` | `.asterlab/pantry.jsonl` | `id, name, kind, zoneKey, canister, rack, shelfPos, rows, cols, notes` | `pantry_boxes.go:53` + `pantry_store.go:47` | `rows/cols` 取自 `LookupPantryBoxSpec(kind)` | `rows, cols ∈ [1, 12]`；`zoneKey ∈ {"-196","-80","-20","4C","ambient"}` | 100% 兼容历史 v1 JSONL |
| 2 | `meta.boxId` / `boxSlot` / `boxSlots` | `.asterlab/pantry.jsonl` | 单孔写 `boxSlot: "C2"`；多孔连放写 `boxSlot: "A1"` + 排序去重 `boxSlots: ["A1","A2","A3"]` | `pantry_boxes.go:205` (`ItemBoxSlots`) | 空串表示货架散放 | 同一 `(boxId, slot)` 严禁被两个不同 `itemID` 占用 | 兼容仅有旧 `boxSlot` 无 `boxSlots` 记录 |
| 3 | `reagent.location` 格式化串 | `.asterlab/pantry.jsonl` | `-196°C 液氮 · 罐#1 / T2-R3 · 细胞盒#1 · A1–A3` 或 `-80°C · 抗体盒#2 · C2` | `formatBoxItemLocation` | 移出盒后退回 `ZoneDisplayPrefix(box.ZoneKey)` | 盒子改名或换温区时批量同步盒内全部 `reagent.location` | 纯可读字符串，外部导出友好 |
| 4 | 生物样本批次字段 | `PantryItemMeta` | `itemType: "biosample"`, `sampleKind: "cell\|strain\|plasmid\|tissue"`, `lotNo`, `passage`, `frozenOn`, `operator` | `tools.PantryItemMeta` | `itemType: "reagent"` | 展示时 `tnum` 等宽字体；绝不暴露内部枚举原词 | 历史普通试剂优雅降级 |
| 5 | 动物取材双向溯源标记 | `meta.notes` + `VivariumCage.HarvestRefs` | `@trace cage=C-101 animal=#1 tissue=肝 box=box-80 slot=A1` | `vivarium.FormatTraceLine` / `ParseTraceLine` | 仅组织取材管写入 | 解析失败不崩溃，兜底遍历 `VivariumCages.HarvestRefs` | 与 `FS-2026-017` 双向强耦合 |
| 6 | 盒内搜索与聚光灯 | 运行时内存态（不落盘） | `pantrySearch`（共享 `w.pool()`）+ `spotlightBoxID/spotlightSlot` | `pantry_boxes.go` + `pantry_shelf.go:425` | 默认空 | `Esc` 优先清聚光灯，绝不污染持久存储 | 兼容 `reagent://` 深度链接 |
| 7 | 着色模式切换 | 运行时偏好 | `boxColorByCategory: false(按效期) \| true(按品目)` | `pantry_boxes.go:2009` | `false`（按效期） | 品目色强制取自 `theme.CategoricalColor(key, dark)`，禁止散写硬编码色值 | 0 迁移成本 |
| 8 | AsterNous 控制面 | `pantry://boxes`, `pantry://box/<id>/slots/A1..A6` + `act("pantry.box_* / place_slots / move_slot / remove_slot")` | 5 个盒位专属标准动作 | `nousadapter/adapter_pantry.go:859-979` | 全部变更走 `WriteTierApproval` | 碰撞/越界在 `Prepare` 阶段即诚实拒单 | 与 `DefaultActionRegistry()` 100% 对齐 |

---

## 3. 中环内核：架构、Go 接口、算法与性能预算

### 3.1 孔位原子操作与交换/跨盒/撤销接口

```go
// internal/tools/pantry_boxes.go
type BoxSlotUndoSnapshot struct {
    Kind        string // "move" | "swap" | "remove_slot" | "transfer_box" | "delete_box"
    Description string
    Box         *PantryBox                 // 仅 delete_box 非空
    PrevMetas   map[string]PantryItemMeta  // 涉及试剂的完整前态 meta
    PrevLocs    map[string]string          // 涉及试剂的完整前态 location
}

// MoveOrSwapBoxSlot 若 toSlot 为空则移动；若被另一试剂占用且 allowSwap=true 则原子互换两者孔位
func (w *Workspace) MoveOrSwapBoxSlot(itemID, boxID, fromSlot, toSlot string, allowSwap bool) (BoxSlotUndoSnapshot, error)

// TransferSlotToBox 将 itemID 的指定孔位（或整批孔位）原子迁移至目标收纳盒的指定空位
func (w *Workspace) TransferSlotToBox(itemID, fromBoxID, fromSlot, toBoxID, toSlot string) (BoxSlotUndoSnapshot, error)

// ValidateBoxResize 校验将 boxID 调整为 (newRows, newCols) 后是否会裁切掉已有占孔，返回越界坐标清单
func (w *Workspace) ValidateBoxResize(boxID string, newRows, newCols int) (outOfBounds []string)

// UndoBoxSlotOp 原子回滚单步盒位/删盒操作并同步 Shell
func (w *Workspace) UndoBoxSlotOp(snap BoxSlotUndoSnapshot) error
```

### 3.2 性能与渲染预算表

| 操作 / 场景 | 目标预算（P95） | 保证机制 |
|---|---|---|
| `10×10`（100 孔）/ `96 孔 PCR` 整盒首帧渲染 | `≤ 6 ms` | 单次预构建 `slotMap`（`O(N_box_items)`）+ 格内纯几何轻量绘制 + 稳定 `Key("box-slot-"+box.ID+"-"+coord)` |
| 盒内实时模糊搜索高亮（100 孔） | `≤ 1.5 ms` | 复用 `search.GetPreparedFuzzyText` 缓存；`looseQuery` 移入 `w.pool()` 零重建 |
| 单孔点击选中 / 方向键巡格重绘 | `≤ 2 ms` | 局部 Signal 驱动选中边框与右侧检查器，避免整页重算温区统计 |
| 批量连放 9 管 / 终末取材 20 管写盘 | `≤ 5 ms` | 合并为 1 次 `savePantryMeta()` + 1 次 `syncPantryAndVivariumToShell()`，避免 N 次重复写盘 |

---

### 3.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-002.5`（零静默覆盖占孔与缩容丢管）、`SCI-003.1`（空位/占孔/同批号多孔/终末组织管角色边界清晰）、`SCI-005.2`（30 秒寻管聚光灯克制聚焦、零内部 ID 泄漏）、`SCI-005.3`（`box` 记录含 `Revision/UpdatedAt/Deleted` 墓碑与动物房双向溯源）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `ZoneKey` / `Canister` / `Rack` / `Name` | `PantryBox` | 主面板露出（四级物理坐标） | `-196°C` 液氮盒必显罐号与提篮号 |
| `Rows × Cols`（`1..12 × 1..12`） | `LookupPantryBoxSpec` | 主面板露出 | 缩容存在越界占孔时硬拦并列出坐标 |
| `ItemBoxSlots`（`boxSlot` / `boxSlots`） | `PantryItemMeta` | 主面板露出（同源柔亮边框） | 同一 `(boxId, slot)` 严禁双占碰撞 |
| `SampleKind` / `LotNo` / `Passage` / `FrozenOn` | `PantryItemMeta` | 主面板露出（检查器） | 缺失字段直接省略，不显空 `·` |
| `@trace cage=… animal=… tissue=…` | `meta.notes` / `HarvestRefs` | 主面板露出（可读跳转按钮） | 仅组织管显示「溯源源动物笼」，隐藏 `@trace` 语法 |

3. **默认模式与台面心智声明**：默认按效期着色（可切「按品目」），搬运模式默认「点击空孔移入 / 点击占孔确认互换」而非易误触拖拽，兼顾 `-80°C` 戴手套核对与桌面精确管理；最后一管领空后保留孔位坐标并附 Toast「释放孔位」轻动作。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 盒位坐标 | `A1..L12`（`tnum`） | 归一化大写去前导零（`c02` → `C2`） | 越界坐标（如 `J1` 之于 `9×9`）硬拦 |
| 管数 / 剩余孔数 | 整数管 | `已放 42/81 孔` | 连放空间不足时拒绝半截写入并显示可用空位数 |
| 盒子缩容 | `Rows / Cols` | 整数 `1..12` | 若越界孔仍有管，禁用保存并列出冲突坐标 |

5. **真实湿实验台面演练（Bench Walkthrough）**：在 `9×9` 细胞冻存盒存入 6 管 `HEK293T (P5, Lot 2026A)` 连占 `A1–A6` → 选中 `A2` 时其余 5 管柔亮联结 → 将 `A2` 移动至已被 `B3` 占用的孔位时显式确认原子互换 → 误将 `10×10` 盒缩为 `9×9` 时列出 `J1–J10` 冲突坐标并拦截保存。

---

## 4. 中环前端八维完备契约

### 4.1 视觉解剖、Token 绑定与 `5+N` 有限状态机
```text
┌────────────────────────────────────────────────────────────────────────────┐
│ [← 返回货架]  -80°C / 细胞冻存盒 #1   9×9 · 已放 42/81 孔   [编辑盒子] [+ 新建] │  <- 1. 面包屑顶栏
│ 切换收纳盒：[细胞盒 #1] [抗体盒 #2] [组织盒 #4]                               │  <- 2. 多盒快切条
│ 🔍 搜盒内试剂、货号、批号或孔位…                    [按效期 | 按品目] 适配 2mL │  <- 3. 检索与着色模式条
├──────────────────────────────────────────────────┬─────────────────────────┤
│       1    2    3    4    5    6    7    8    9  │ 孔位 C2  [正常]          │  <- 4. 左空间矩阵 + 右检查器
│  A  [A1] [A2] [A3] [  ] [  ] [  ] [  ] [  ] [  ] │ 🧫 HEK293T (P5)         │
│  B  [  ] [B2] [  ] [  ] [  ] [  ] [  ] [  ] [  ] │ Lot 2026A · 冻存 12-01  │
│  C  [  ] [★C2][  ] [  ] [  ] [  ] [  ] [  ] [  ] │ 占用孔位：C2–C4 (3管)    │
│  …  (同源孔柔亮边框 / 聚光灯压暗其余孔至 20%)      │ [查看档案] [领用 1 管]    │
│  I  [  ] [  ] [  ] [  ] [  ] [  ] [  ] [  ] [  ] │ [移至/互换] [跨盒] [取出] │
│  图例：● 正常  ● 临期  ● 已过期  ○ 空位            │ ── 本盒清单 (42 管) ──   │
└──────────────────────────────────────────────────┴─────────────────────────┘
```
- **颜色规范**：按效期模式严格使用 `tok.SuccessBg/WarningBg/DangerBg/Surface`；按品目模式严格使用 `theme.CategoricalColor(key, dark)`；严禁散写字面量色值。
- **`5+N` 状态机**：
  1. `Ideal`：正常展示矩阵 + 选中孔检查器 + 底部清单；
  2. `Loading`：冷启动加载 `PantryBoxes` 轻量占位；
  3. `Partial`：存在旧数据缺 `LotNo`/效期时只渲染有效行不显示空 `·` 分隔符；
  4. `Empty-Box`（盒内 0 管）：矩阵全空孔可点击/双击新建，右侧检查器突出「从货架快速放入」列表与「批量连放 1/3/6/9 管」；
  5. `Empty-SearchHit`（盒内搜索 0 命中）：全部占孔压暗 `0.45`，顶部温和提示「盒内无匹配样本」+「清除高亮」；
  6. `Move-Mode`（搬运中）：源孔虚线/半透标记 + 顶部搬运横条 + 悬停空孔/占孔动态提示「移入 / 互换」；
  7. `Spotlight-Mode`（30s 寻管聚光灯）：目标孔 `3px tok.Accent` + 柔和光晕，其余孔压暗至 `0.20`；
  8. `Box-Full`（已满 81/81 孔）：`+ 在空位新增试剂` 自动置灰并 Tooltip 提示「本盒已满，请先取出或新建收纳盒」。

### 4.2 交互、焦点、键盘、中文 IME 与 `Esc` 退栈
- **统一空位 / 占位右键菜单（`kit.ContextMenu` + `m.Submenu`）**：
  - **空位右键**：`新建试剂入孔` / `放入货架试剂 ▸`（列出同温区前 8 项散放试剂 + `更多…` 聚焦右侧待放入搜索框）/ （若处于搬运态）`移入此孔位` / （若 PCR 96 孔盒）`整排放入 8 联管 ▸` / `复制空位坐标`。
  - **占位右键**：`查看详情` / `领用 1 管`（附 Undo + 归零时附「释放孔位」轻动作）/ `移至 / 互换孔位` / `移至其他盒 ▸`（列出同温区/跨温区目标盒）/ `分装顺填相邻孔…` / （仅动物取材组织管）`溯源源动物笼 @cage.xxx` / `复制盒位坐标` / 分隔线 / `从此孔位取出`（危险项 + Undo）。
  - **货架上的收纳盒右键**：`打开收纳盒` / `编辑盒子信息` / `导出盒图 CSV` / 分隔线 / `移除收纳盒`（危险项 + 保留盒内试剂回货架 + Undo）。
- **网格键盘快捷键**（仅在无弹窗且无输入焦点时生效）：
  - `↑ / ↓ / ← / →`：在 `A1–I9`（或当前 `Rows × Cols`）内循环/夹紧移动 `selectedBoxSlot`；
  - `Enter`：占孔打开详情弹窗，空孔打开「在此孔新建试剂」弹窗；
  - `M`：对当前占孔启动/取消搬运模式；
  - `Delete / Backspace`：对当前占孔执行「从此孔位取出」（附 5s Undo Toast）；
  - `Esc` 严格退栈顺序（补齐 `handlePantryBoxEscape`）：弹窗内二次确认 → 弹窗关闭 → 取消搬运模式 → 重置批量管数回 `1` → 退出寻管聚光灯 → 返回货架。
- **IME 保护**：盒内搜索框、`looseSF`（改用 `w.pool().String("box-loose-search-"+box.ID, ...)`）、批量管数框、盒子配置弹窗全部挂 `guardTextInputIME(...)`。

### 4.3 防御式 MyGo 布局（4 视口 × 4 主题）
| 视口档位 | 布局契约 |
|---|---|
| **`3.2K` / `1440px`** | 左右两栏布局：左自适应网格（方格比例稳定、字号随缩放）、右固定 `307px`（`Spacing48 * 6.4`）检查器与有序清单 |
| **`960px`** | 当主区 `< 820px` 时自动切上下堆叠（已有 `pantry_boxes.go:1323`），确保 10×10 与 96 孔 PCR 盒单格最小宽度不挤压乱码；宽表/网格外包 `Overflow(Clip)` |
| **`402×874`（移动端）** | 全屏 `renderMobilePantryBoxSheet` 支持双指捏合缩放 `mobile.Zoom` + 单指平移（不与竖滑冲突）；底部选中管精简条展示 `坐标 · 管名 · 批号` 与 `≥48px`「快扣 1 管 / 详情」按钮；遮罩统一 `tok.Scrim` |
| **4 套主题** | `默认 / 暖纸 / 柔暖 / 冷灰 / 纯黑` 下空孔边框、占孔对比度、聚光灯光晕与暗色高对比纸面均达标 |

### 4.4 横向兄弟组件清扫表
| 兄弟表面 / 文件 | 需对齐隐患 | 状态 |
|---|---|---|
| `internal/tools/pantry_boxes.go:2337` | `ui.NewSignal("")` 改为 `w.pool().String(...)` 防重绘清空输入 | `[ ]` 必修 |
| `main.go:5167-5173` | `SavePantryBoxes` 补调 `a.syncPantryAndVivariumToShell()` | `[ ]` 必修 |
| `internal/tools/pantry_shelf.go:4325-4336` | 补齐货架盒子右键菜单（导出盒图 / 移除收纳盒） | `[ ]` 待实施 |
| `internal/tools/pantry_boxes.go:1937-2007` | 补齐空位/占位右键菜单、Undo 与组织管溯源跳转 | `[ ]` 待实施 |
| `internal/tools/vivarium_sprint2.go:2114` | 终末取材批量入盒改用合并写盘 + 同步刷新 Shell | `[ ]` 与 `FS-2026-017` 联动 |

### 4.5 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（空孔双击新建 / 空孔右键放入货架管 / 批量连放 1–9 管 / PCR 整排 / 动物终末取材入盒 / AsterNous `pantry.place_slots`） | 全路径共用碰撞校验与坐标归一化；连放跨行折行顺序明确（行优先 `A8→A9→B1`）且预预览与实落位 100% 一致 | `TestCryobox_AllPlacementPathsCollisionSafe` |
| **2. × 跨块/空间网格交互与缩放**（桌面点击/双击/搬运模式 / 移动端 `mobile.Zoom` 捏合缩放 + 选格） | 搬运态点击占孔不静默覆盖，明确触发互换；移动端捏合缩放时绝不误触双击新建或误扣管 | `TestCryobox_MoveSwapAndMobileZoomNoMisclick` |
| **3. × 弹窗表单与检查器搜索重绘**（`looseQuery` 池化 / 盒子缩容编辑 / 中文 IME） | 检查器搜索框输入中文或切换批量 preset 按钮时搜索词 0 丢失、0 丢焦；编辑盒名不踢出当前盒内页 | `TestCryobox_LooseSearchPooledAndResizeGuard` |
| **4. × 边界与极值**（1×1 最小盒、10×10 满盒、96 孔 PCR、缩容遇占孔、删除含管盒） | 满盒禁新建并明示原因；缩容遇越界占孔硬拦并列出坐标；删盒安全退管回货架且可 5s 撤销 | `TestCryobox_FullBoxResizeAndDeleteUndo` |
| **5. × Undo/Redo 与多表面联动**（移动/互换/取出/领用/改盒名 ↔ 货架/表格/`Ctrl+O`/右抽屉/动物房溯源） | 盒子改名后 `Shell.PantryItems` 与 `Ctrl+O` 位置立即可见；单孔取出/移动/互换点 `撤销` 精确还原坐标与 `location` 字符串 | `TestCryobox_CrossSurfaceSyncAndUndo` |
| **6. × 4 视口极端宽度**（`3.2K / 1440 / 960 / 402`） | `960px` 窄屏自动上下堆叠不挤压 10×10 格子；检查器 `Label+Input` 同行不拆散；移动端 `402×874` 安全区单次处理无黑边 | `TestCryobox_DefensiveLayout4Viewports` |

---

## 5. 端到端同步、多端合并与原子 Undo

- **JSONL 同步合并**：`type: "box"` 属于 snapshot 实体记录（`syncengine/pantry_merge.go:104`），建议为 `PantryBox` 补充 `Revision int64` 与 `UpdatedAt string`（当前 `pantryBoxRecord` 缺少 `revision`/`updatedAt`，导致双端并发改同一个盒名时 `MergePantryJSONL` 只能退回按 hash 字典序决胜！）；孔位分配存于 `meta.boxId/boxSlot/boxSlots` 并由 `reagent` / `meta` 的 `revision` 推进。
- **单步原子 Undo**：`MoveOrSwapBoxSlot`、`RemoveSlotFromReagent`、`TransferSlotToBox`、`DeletePantryBox` 均返回 `BoxSlotUndoSnapshot`，经右上角轻提示提供 5 秒一键回滚，确保冷库误操作零心理负担。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 与拍板）**：交付可交互 9×9 网格 Prototype（空/占孔完整右键菜单、搬运与互换态、同源多管联动高亮、缩容冲突拦截、组织管溯源按钮），确认 `D-016-1 ~ D-016-4`。
- **Phase 1（P0 Bug 修复与内核补齐）**：修复 `looseQuery` 池化、`SavePantryBoxes` 同步 Shell、为 `PantryBox` 补 `Revision/UpdatedAt`、实现 `MoveOrSwapBoxSlot` / `TransferSlotToBox` / `ValidateBoxResize` / `UndoBoxSlotOp`。
- **Phase 2（交互与无障碍补全）**：空/占孔完整右键菜单、方向键/`M`/`Enter`/`Delete` 键盘导航、同源孔高亮、组织管溯源一键跳动物房、盒图 CSV 导出。
- **Phase 3（清扫与实机验真）**：L1 自动化全绿 + L2 4 视口 × 4 主题 `@2x` 审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 · 根因防回归单测**：`TestCryobox_LooseSearchSurvivesInvalidate`（验证修复 `pantry_boxes.go:2337`）+ `TestCryobox_SaveBoxSyncsShellLocations`（验证修复 `main.go:5167`）。
- [ ] **L1 · 存取与防呆矩阵单测**：`TestCryobox_MoveSwapTransferAndUndo`、`TestCryobox_ResizeRejectsOccupiedOutOfBounds`、`TestCryobox_KeyboardNavigationAndEscStack`、`TestCryobox_ContextMenuEmptyOccupiedAndHarvestTrace`。
- [ ] **L1 · 静态与帧不变量门禁**：`check_ui_hygiene.py`（0 违规）、`check_mygo_vet.py`（0 违规）、`go test -race ./...`、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 · 真实窗口 `@2x` 审验**：`3.2K / 1440 / 960 / 402` × 4 主题下实拍 9×9 盒、96 孔 PCR 盒、寻管聚光灯、空/占孔右键、移动端双指缩放 Sheet。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | 冻存盒右侧「从货架快速放入」搜索框一重绘就被清空 | `pantry_boxes.go:2337` 在渲染函数内调用 `ui.NewSignal("")` 未进 `w.pool()` | 全查 `internal/tools/` 渲染体内裸 `ui.NewSignal` 调用点 | 待落 `TestCryobox_LooseSearchSurvivesInvalidate` + `check_mygo_vet.py` 规则校验 | 本 RFC §0.5 & §4.4 |
| 2026-12-29 / 全量源码审计 | 改盒名/液氮罐号后 `Ctrl+O` 与右抽屉仍显示旧位置；`PantryBox` 缺 `revision/updatedAt` | `main.go:5167` `SavePantryBoxes` 漏调 `syncPantryAndVivariumToShell()`；`pantryBoxRecord` 未持久化时间戳/版本号 | 同步检查 `main.go:5177` `SaveVivarium` 同样漏调 | 待落 `TestCryobox_SaveBoxSyncsShellLocations` | 本 RFC §0.5 & §5 |
| 2026-12-29 / 全量源码审计 | 9×9 空位/占位右键缺少货架放入、移动互换、跨盒转移、Undo 与组织管溯源跳转，且无方向键导航 | `pantry_boxes.go:1937-2007` 早期仅实现最简 1/4 项菜单，未接入 `MoveOrSwap` 与 `TraceAnimalFromPantryItem` | 与 `FS-2026-015` 试剂右键、`FS-2026-017` 动物房右键统一短动词与 Undo 规范 | 待落 `TestCryobox_ContextMenuEmptyOccupiedAndHarvestTrace` | 本 RFC §4.2 & §4.5 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 `pantry.jsonl` v2 盒记录同步升级**：`pantry_store.go` 与 `internal/syncengine/pantry_merge.go` 为 `box` 记录补齐 `Revision`、RFC3339 `UpdatedAt` 与 `Deleted` 墓碑，消除双端并发改盒名退回 hash 比较与离线删盒复活风险 | — | `prototypes/mygo-run/pantry_store.go` / `internal/syncengine/pantry_merge.go` | `TestPantryV2TxRecordsRevisionsAndV1Migration`、`TestMergePantryJSONLV2UnionTxAndRevisionTombstones` | 标为 `Partially Implemented (W3 pantry.jsonl v2 Box Revision/Tombstone L1 Verified) · M2 Pending` |
