# [FS-2026-005B] 空间网格与笔刷布局科学组件族（7 组件：`plate` / `slide_rack` / `gel_lanes` / `wb_membrane_cut` / `cryo_box` / `culture_dish` / `animal_cage`）

- **状态**：`Partially Implemented (W3 P0/P1 Fixes L1 Verified) · M2 Pending`（Wave 3 已修复 `slide_rack` 宿主中文化、`gel_lanes` 画布点击命中/agarose 默认 `bp`/中文角色、`wb_membrane_cut` 动态泳道数/`DeleteCutLine`/`CancelDrag` 清理；Wave 6 交互升级与 D-005B-1..3 拍板待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：
  - 核心数据与校验内核：`AsterCore/asterdoc/{plate_layout.go, plate_target.go, slide_rack.go, gel_lanes.go, wb_membrane.go, wave6_labware.go}`
  - 可视化交互组件：`AsterCore/vizui/{component_browser.go, plate_designer.go, slide_rack_block.go, gel_lanes_block.go, wb_membrane_block.go, wave6_blocks.go, geo_interact_bridge.go}`、`AsterUI/geo/interact/{axis_handle.go, matrix_brush.go, engine.go}`
  - 编辑器宿主与 Run 态接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/{plate_ops.go, wave3_editors.go, wave4_editors.go, wave6_editors.go, wave3_run_lifecycle.go, wave4_run_lifecycle.go, wave6_run_lifecycle.go}`
- **双向互链关联 RFC（严格禁止重复定义已拆分协议）**：
  - 容器底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学组件防丢焦 / 防闪烁拖拽 / 原子 `Label+Input`）
  - 单组件升格：[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`plate` 96/384/24/6 孔板设计器完整独立状态机，本族 §3.1 仅做索引汇总与联动接口，不重复定义细节）
  - 横切协议：[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（内嵌空间网格/裁膜滑杆指针手势 vs 外层文本拖选仲裁）、[`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（`cryo_box` / `animal_cage` 与储藏室 `FS-2026-016` / 动物房 `FS-2026-017` 单真源实时绑定与快照冻结协议）
  - 上下游组件族：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（细胞接种/配液关联器皿面积与孔数）、[`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md)（`allocation_matrix` ↔ `slide_rack` 同步）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（`plate_heatmap` / `image_compare`）、[`FS-2026-016`](FS-2026-016-cryobox-grid.md)（独立冷库 9×9 冻存盒）
- **对标标杆**：Benchling Plate / Box / Histology Rack + SnapGene Gel Simulation（真实对数迁移标尺 + 物理约束可视化）+ LabArchives / BioRender 几何克制版

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "SCI-005.4/005.5 统一参数条/抽屉与 cryo_box 9×9 点阵预览已过 vizui -race（#145，AsterCore@5def244）；仍待 Pantry 内置冻存盒实机点击 L2 验收。"
rings:
  outer: partial
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "D-005B-1"
    question: "WB 裁膜线距离目的蛋白 < 5 kDa 时的校验级别？"
    options:
      - "推荐：滑杆柔性硬墙 + 表单确认后放行（未确认阻断 Run）"
      - "始终硬阻断不可放行"
  - id: "D-005B-2"
    question: "文档内嵌 cryo_box 的网格交互粒度？"
    options:
      - "推荐：9×9 精简交互点阵 + 一键跳冻存盒全屏"
      - "纯只读缩略预览"
verified_commit: "5def244"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 7 组件空间建模与纯 `.md` 真源闭环** | `[~]` W3 P0/P1 部分落地 | **已做（Wave 3）**：`slide_rack` 宿主种属/严重度中文化；`gel_lanes` 画布 `OnPointer` 选泳道/`PointerCancel` 清理/agarose 默认 `500 bp`/中文角色；`wb_membrane_cut` 动态 `SampleLaneCount`、`DeleteCutLine` 与 `CancelDrag`（`AsterCore/vizui`）。**待做（M2）**：Wave 6 三组件交互与 D-005B-1..3 拍板 | 2026-12-30 |
| **中环 · 内核与前端八维完备契约** | `8/8` 已深审 | 盘清 10 项真源码 P0/P1 缺口（Wave6 三大空间组件只读列表、`wave6Caches` 内存泄漏 + 弱签名、`CryoSlot.StoredDate` 往返丢字段、`culture_dish` 硬编码 9.6 cm²、`wb_membrane` 写死 4 泳道（已修）且未接 `OnAttachECL`、`gel_lanes` 画布不可点（已修）且泄漏英文枚举（已修）） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 局部已通过 | `AsterCore/vizui/spatial_workflow_w3_test.go`（`TestSpatial005B_SlideRackLocalizedHostSpecies` / `TestSpatial005B_GelLanesCanvasClickAndAgaroseAddAndChineseRoles` / `TestSpatial005B_WBMembraneDynamicLanesDeleteCutAndPointerCancel`）`-race` 全绿；*待 M2 补 Wave 6/ECL 回归用例* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题下 7 类空间容器真实填数与交互态 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 所属组件 | 现状与实查代码根因 |
|---|---|---|---|
| **G-005B-1** | `P0 · 假交互/完全只读` | `cryo_box`、`culture_dish`、`animal_cage` | **三大空间容器组件在 `vizui/wave6_blocks.go` 竟是 100% 只读平铺列表，零空间网格、零编辑交互**：实查 `wave6_blocks.go:57-118`（`RenderCryoBoxContent`）、`L136-200`（`RenderCultureDishContent`）、`L218-293`（`RenderAnimalCageContent`），三者虽然在 `State` 上声明了 `OnChange func()`，但**渲染体中从未调用过一次 `st.OnChange()`，无任何按钮/输入框/空间网格点击事件**！用户插入后只能看空壳或手改 YAML。 |
| **G-005B-2** | `P0 · 内存泄漏 + 弱哈希丢外部更新` | `cryo_box`、`culture_dish`、`animal_cage` | **`wave6_editors.go` 存在全局 `*View` 泄漏与失真缓存签名**：① `wave6_editors.go:70-94` 使用包级全局 `wave6Caches = map[*View]*wave6ViewCache{}` 且**从未在 `View` 卸载/关闭标签页时 `delete`**，长期开关文档持续泄漏内存；② `L106, L144, L182` 的缓存签名 `sig` 仅拼接 `len(Slots)` / `len(Animals)`，若 Undo / Agent / 分屏修改了某孔位的样本名、代次、TEER 值或动物分组而总数未变，`cached.sig == sig` 误判无变化导致**界面永久显示过期数据**。 |
| **G-005B-3** | `P0 · 序列化静默丢数据` | `cryo_box`、`slide_rack` | **字段往返持久化静默丢失**：① `AsterCore/asterdoc/wave6_labware.go:18` 定义了 `CryoSlot.StoredDate`，但 `BuildPlateFromCryoBox`（`L80-95`）从未写入、 `ParseCryoBoxFromPlate`（`L124-132`）从未读回；② `vizui/slide_rack_block.go:26, 126-144` 的 `RunStages`（`待固定→封闭中→一抗→二抗→已封片`）仅存在内存 `map`，`BuildPlateFromSlideRack` 未持久化，关闭或切页即丢全部染色进度。 |
| **G-005B-4** | `P0 · 科学硬编码违反铁律 3` | `culture_dish`、`wb_membrane_cut`、`gel_lanes` | **三处静默硬编码假设**：① `wave6_labware.go:249-251` 解析 `culture_dish` 时若 `area <= 0` 静默赋值 `9.6 cm²`（6 孔板面积），即使 `VesselKind == "transwell_12mm"`（实际 `1.12 cm²`）也会算错 8.5 倍接种细胞数；② `wb_membrane_block.go:245` 写死 `const sampleLaneCount = 4`，无视关联 `GelRef` 实际泳道数；③ `gel_lanes_block.go:111-128` 新增泳道在 `agarose`（bp）模式下仍写死 `ExpectedSize: 55` 与 `GroupID: "Model"`。 |
| **G-005B-5** | `P0 · 核心功能未接线` | `wb_membrane_cut` | **`OnAttachECL` 回调在编辑器中彻底未接线**：`wave4_editors.go:91-126`（`renderWBMembrane`）从未给 `st.OnAttachECL` 赋值，导致 `wb_membrane_block.go:560` 的「挂载条带 ECL 图」按钮**永远不渲染**，用户无法在文档内为任何裁膜条带挂载 ECL 曝光图！ |
| **G-005B-6** | `P1 · 画布不可点选 + 英文枚举泄漏` | `gel_lanes`、`slide_rack`、`wb_membrane_cut` | ① `gel_lanes_block.go:168-325` 凝胶盒画布无 `OnPointer` 命中测试，点击泳道无法选中；`L368` 直接渲染英文原始 `lane.Role`（`"ladder"`/`"negative_control"`）；② `slide_rack_block.go:113` 抗体宿主循环展示英文 `"Rabbit"/"Mouse"/"Goat"/"Rat"` 且无内联编辑样本/滴加体积能力；③ `wb_membrane_block.go:125` 仅允许添加写死 `50 kDa` 裁膜线，缺少删除裁膜线与增删目标蛋白 UI；且 `wb_membrane.go:270` 把 `<5 kDa` 碰撞标为 `Blocking: false` 而 `geo_interact_bridge.go:74` 滑杆设为硬墙，策略口径不一致。 |
| **G-005B-7** | `P1 · 伦理与性别守卫缺口` | `animal_cage` | `wave6_labware.go:307-335`（`EvaluateAnimalCage`）仅检 `MaxPerCage` 与重复 `AnimalID`，未检**同笼混性别（`M + F` 非繁育笼隐患）**与 `WeightG <= 0`，且 UI（`wave6_blocks.go:280-290`）压根未展示已解析的 `Sex` 与 `WeightG`。 |
| **G-005B-8** | `P0 · 跨域孤岛与三栈分裂` | `plate`、`cryo_box`、`animal_cage` | `plate` 独立问题收口于 [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（G-005F-1..7）；`cryo_box`/`animal_cage` 与冷库/动物房断链收口于 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（G-XC006-2..3）。 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005B-1** | **WB 裁膜线距离目的蛋白 `< 5 kDa` 时的校验级别统一** | **A（推荐）· 滑杆保持 `< 5 kDa` 柔性高阻尼硬墙提示，文本/表单/Agent 允许显式勾选「我已确认实测 Marker 间距安全」后放行（标为非阻断警告，未确认前阻断 Run）**：既防止手滑把目的条带剪烂，又允许极近分子量蛋白（如 100 vs 92 kDa 在 6% 低浓度胶上已分开）按实测 Marker 放行。<br>**B · 一律硬阻断不允许 `< 5 kDa`**。 | **推荐 A**：符合真实 WB 湿实验场景，同时消除 `geo_interact_bridge.go` 与 `wb_membrane.go` 的规则矛盾。 |
| **D-005B-2** | **文档内 `cryo_box` 的网格交互粒度** | **A（推荐）· 精简交互式 9×9 几何点阵 + 单槽点击编辑/标注 + 绑定 Vault 盒一键跳转 `FS-2026-016` 全屏聚光灯**：在笔记内既能直观看到 9×9 哪些槽位待放/已占（绝非平铺列表），又能单槽录入 `SampleID / ParentSampleID / CellLine / Passage / StoredDate`；深度移管/互换/液氮罐管理一键跳转 `FS-2026-016`（详见 `XC-2026-006`）。<br>**B · 文档内把 `FS-2026-016` 整套 107KB 冷库管理界面完整复制进来**。 | **推荐 A**：既实现真正可交互空间网格，又严守铁律 4（绝不复制平行冻存盒管理系统）。 |
| **D-005B-3** | **`culture_dish` 标准器皿生长面积查找表权威来源** | **A（推荐）· 在 `AsterCore/scimath` 固化标准物理生长面积表（Corning/Thermo 标准值：`35mm=9.6`, `60mm=21.5`, `100mm=56.7`, `T25=25.0`, `T75=75.0`, `6-well=9.6`, `12-well=3.8`, `24-well=1.9`, `Transwell-24w=0.33`, `Transwell-12w=1.12`, `Transwell-6w=4.67 cm²`），缺失且自定义器皿时报错要求填写，绝不静默回退 `9.6`**：并允许下游 `seeding` 直接按 `TotalGrowthAreaCM2` 换算接种密度（`cells/cm²`）。<br>**B · 维持手动输入面积**。 | **推荐 A**：消除 `transwell_12mm` 被静默算成 `9.6 cm²` 的 P0 科学事故。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **7 类真实湿实验空间载体全交互闭环**：把空间网格族从「孔板强、其余半只读」整体拉齐至同一交互与美学水准——每类容器均呈现其真实物理几何（孔阵、玻片架、凝胶泳道、PVDF 膜、9×9 冻存盒、培养皿/小室面积比、动物笼阵），支持直接点击/拖拽交互与零丢焦表单编辑。
2. **科学物理量纲与安全红线铁壁守卫**：严守电泳 `kDa/bp` 禁止混用 `mm`、孔容上限阻断、WB 裁膜安全边距与同宿主交叉信号预警、染色架 6 级空间层次与无一抗对照隔离、器皿真实 `cm²` 与 TEER 记录、动物独立 `AnimalID` 与笼容/性别伦理守卫。
3. **跨表面无分裂**：`plate` 细节归 `FS-2026-005F`；指针手势归 `XC-2026-005`；`cryo_box`/`animal_cage` 实时关联冷库/动物房归 `XC-2026-006`。

### 1.2 明确不做（Non-Goals）
- 不在 `gel_lanes` / `wb_membrane_cut` 中伪造实测条带灰度定量（规划参考条带必须与实测 ECL 图明确视觉隔离；定量测量归 `quantitative_canvas` / `data_table`）。
- 不把 `slide_rack` / `gel_lanes` / `cryo_box` 等子容器拆出新的顶层 `kind` 破坏 `plate@1` / `attachment@1` 既有解析兼容层（保持纯 `.md` 100% 向后兼容）。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路
1. **入口触点**：`+` / `/` / 右键 `插入 ▸ 实验空间`（7 项）或 `ComponentBrowser`；互斥规则与手势主权遵循 `FS-2026-005` 与 `XC-2026-005`。
2. **前置防呆**：
   - 全部 7 组件插入后光标落 `CloseLine + 1`，首帧即渲染交互卡片；
   - 物理约束实时阻断（上样体积超梳齿上限、`kDa/bp/mm` 跨量纲、笼容超 `MaxPerCage`、重复 `AnimalID`、无 `cm²` 面积自定义器皿）。
3. **过程反馈**：滑杆/笔刷 60fps 局部预演（`interact.AxisHandle` / `DragSession`），`>300ms` 大图 ECL 挂载与 SHA-256 哈希归档显示轻量进度条且可取消。
4. **终态收敛**：所有编辑通过 `emitModuleSelfEdit`（附 `LastSelfHash` 防自回声）原子写回纯 `.md`；Run 态进度（玻片染色阶段、异常脱片、ECL 曝光图、孔板加样）持久化写入文档或 Run 记录，切页零丢失。
5. **ERP 可恢复错误**：非法数值/物理冲突在控件下方或卡片顶柔和提示，绝不静默截断或篡改原模型；所有删除槽位/泳道/裁膜线支持 `Ctrl+Z` 原子撤销。
6. **跨表面同步**：`allocation_matrix` ↔ `slide_rack`、`gel_lanes` → `wb_membrane_cut`（Marker 与泳道数继承）、`culture_dish` → `seeding`（面积联动）、`cryo_box`/`animal_cage` ↔ Vault LabOps（`XC-2026-006`）。

### 2.2 八列标准纯 `.md` Schema 契约表

| # | 组件 `Kind` | 持久化载体 | 识别标志字段 | 权威源码 | 默认空模板策略 | 核心科学校验红线 | 兼容性 |
|---|---|---|---|---|---|---|---|
| 1 | **`plate`** | `plate@1` | `topology: "plate"` | `plate_layout.go` / `plate_target.go` | 96 孔空板（详见 `FS-2026-005F` §2.2） | `edge_pbs ≠ blank`、`Pinned` 正交、溢板拆板 | 详见 `FS-2026-005F` |
| 2 | **`slide_rack`** | `plate@1` | `topology: "rack_1d"` + `layers.container_subtype: "slide_rack"` | `asterdoc/slide_rack.go` | 默认 1 面板 + 样本玻片 + 独立无一抗对照 | 6 级空间分离（样本→切片→玻片→区域→面板→槽位）；无一抗对照计入二抗/封闭液、严禁计入一抗；同区域同宿主一抗冲突告警 | 新增 `layers.run_stage` 兼容旧文档 |
| 3 | **`gel_lanes`** | `plate@1` | `topology: "rack_1d"` + `layers.container_subtype: "gel_lanes"` | `asterdoc/gel_lanes.go` | SDS-PAGE 10% (`kDa`) 或 Agarose 1.5% (`bp`) | **严禁 `mm/cm`**、严禁 `kDa/bp` 互混；`LoadVolUL > MaxWellVolUL` 硬阻断；`LogRfFromSize` 非线性对数迁移；至少 1 Marker 提醒 | 100% 兼容现有 `ladder_marks_json` |
| 4 | **`wb_membrane_cut`** | `attachment@1` | `media_hint: "wb_membrane_cut"` | `asterdoc/wb_membrane.go` | 继承上游 `gel_lanes` 或默认 COL1A1/Vinculin/GAPDH | 严禁非 `kDa`；`<5 kDa` 裁膜碰撞预警/高阻尼硬墙（D-005B-1）；同条带同宿主一抗冲突警告（支持显式 `StripReprobe` 洗脱重探覆盖）；ECL `>2MiB` 走外部哈希归档 | 兼容 `container_ref` 关联 `gel_lanes` |
| 5 | **`cryo_box`** | `plate@1` | `topology: "cohort"` + `layers.container_subtype: "cryo_box"` | `asterdoc/wave6_labware.go:10-137` | 9×9（81 孔）空冻存盒，绝不伪造冻存管 | `ParentSampleID` 溯源；补全 `layers.stored_date` 往返；绑定 Vault 盒走 `XC-2026-006` 碰撞硬拦 | 兼容历史缺 `stored_date`/`vault_box_id` 块 |
| 6 | **`culture_dish`** | `plate@1` | `topology: "dish"` + `layers.container_subtype: "culture_dish"` | `asterdoc/wave6_labware.go:139-266` | 6 位空白器皿架 | 物理面积 `cm²` 按标准表（D-005B-3）零硬编码猜测；Transwell 绑定 `InsertID` 与 `TEER (Ω·cm²)`；面积 `≤0` 硬拦 | 兼容既有 `area_cm2` 与 `teer_ohms_cm2` |
| 7 | **`animal_cage`** | `plate@1` | `topology: "cohort"` + `layers.container_subtype: "animal_cage"` | `asterdoc/wave6_labware.go:268-415` | 3×4 笼阵，默认 `MaxPerCage: 5` | 独立 `AnimalID` 非空且去重（防伪重复）；单笼计数 `> MaxPerCage` 伦理红阻断；同笼混性别强警示；绑定动物房走 `XC-2026-006` | 兼容既有 `cage_id`/`sex`/`weight_g` |

### 2.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单
- `SCI-001`：电泳轴严守 `kDa`/`bp`（禁 `mm`）；上样体积 `µL`、质量 `µg`/`ng`、玻片滴加体积 `µL/区`、器皿面积 `cm²`、TEER `Ω·cm²`、体重 `g`、多层厚度 `nm/µm/mm`、定量画布 `px/mm ↔ px/µm` 显式单位换算与修约。
- `SCI-002`：取消 `9.6 cm²`、`100 µL`、`30 µL`、`500 µm`、`5 只/笼`、`Cage-1` 等静默回退；WB 裁膜高阻尼 + 显式确认；`StoredDate`/`RunStages`/`Fluorophore` 无损往返。
- `SCI-003`：玻片无一抗对照隔离；动物独立 `AnimalID` 防伪重复 + 笼容上限 + 同笼混性别告警。
- `SCI-004`：电泳/WB 规划条带与实测图隔离；WB 超出 Marker 标外推（覆盖 mTOR `289 kDa` 等）；定量画布未校定比例尺硬阻断输出实测值。
- `SCI-005`：电泳孔容溢出、WB 轴量纲错误、动物超笼、定量画布未校定硬阻断 Run 预检；全中文文案，禁用正文红横幅/绿勾/英文枚举；ECL `>2 MiB` 走 SHA-256 外置归档。

#### ② 内核 ↔ UI 字段映射矩阵（精简汇总）
| 组件 | 主面板露出 | 折叠进阶 | 明确不暴露（理由） |
| :--- | :--- | :--- | :--- |
| `slide_rack` | 靶标/一抗/二抗/中文宿主/荧光通道、`Regions`、`DefaultVolumePerRegionUL` | `AllocationRef`、`ExcludeReason` | `SlotID`（1-based 内部键） |
| `gel_lanes` | `GelKind`/`GelPercent`/`AxisUnit`/`CombSlots`/`MaxWellVolUL`/`MarkerName`、`Lanes` (`LoadVolUL`, `LoadMass+MassUnit`) | 自定义 `LadderMarks`、`TargetProteins/Sizes`、`Note` | `SlotKey`（内部映射键） |
| `wb_membrane_cut` | 动态 `SampleLaneCount`（继承 `gel_lanes`）、`MarkerBands`、`Targets`、`CutLines`、`Strips` | `CalibrationSource`、`<5 kDa` 实测确认勾选 | `ECLSlot.FOVIndex`（WB 恒 1） |
| `cryo_box` | 9×9 点阵、`SampleID`/`ParentSampleID`/`CellLine`/`Passage`/`FreezeMedium`/`StoredDate`/`VolumeML` | Vault 绑定与快照状态（`XC-2026-006`） | `Occupied`（派生） |
| `culture_dish` | 器皿预设 + 标准 `GrowthAreaCM2`、`Group`/`SampleID`/`InsertID`/`TEEROhmsCM2`（空=`—`） | 自定义面积、工作液量 `mL` | — |
| `animal_cage` | `MaxPerCage`、`Species/Strain`、按笼分组卡（`CageID`/`AnimalID`/`Group`/`Sex`/`WeightG`） | 繁育笼豁免开关、Vivarium 绑定（`XC-2026-006`） | `Slot` 内部序号 |
| `multilayer_stack` | `StackMode`、`Unit` (`nm`/`µm`/`mm`)、`MaxFunctionalSum`、`Layers` 规划/实测厚度 | — | `Layer.ID` |
| `quantitative_canvas` | `CanvasWidth/Height` + 统一 `Unit`、`PixelCalibrated` + `PxPerUnit`、2D 画布与比例尺、`Shapes` | 背景参考图叠加 | — |

#### ③ 默认模式与台面心智声明
- **`slide_rack`**：默认 1 切片/玻片、独立阻水笔滴加区，样本片与无一抗阴性对照片物理分区。
- **`gel_lanes`**：默认蛋白 SDS-PAGE（10% 胶、`kDa`、10 孔梳 `30 µL/孔`），支持 `±1 µL` 精细调整并按 `MaxWellVolUL` 拦截爆孔。
- **`wb_membrane_cut`**：默认继承上游 `gel_lanes` Marker 与泳道数；`<5 kDa` 高阻尼提醒并需确认后放行 Run；支持 `>250 kDa` 蛋白归属并标「外推」。
- **`cryo_box` / `culture_dish` / `animal_cage`**：新建为空容器（零捏造样本/动物）；`culture_dish` 按真实器皿查表（`transwell_12mm = 1.12 cm²`，禁静默写 `9.6 cm²`）。
- **`multilayer_stack` / `quantitative_canvas`**：多层厚度 `0` 视作无上限不回退 `500`；定量画布未校定比例尺或 `PxPerUnit <= 0` 禁止标「已校定」。

#### ④ 单位、仪器修约精度与零静默覆写表
| 组件/字段 | 单位控件 | 显示修约规则 | 输入 `0` / 空值 / 非法值行为 |
| :--- | :--- | :--- | :--- |
| `slide_rack` 每区体积 | `µL/区` | `<10 µL` 2 位、`≥10 µL` 1 位 | `≤0` 标提醒并阻断配液换算，不回退 `100` |
| `gel_lanes` 体积 / 质量 | `µL`；`µg`/`ng` | 体积 `<10` 2 位/`≥10` 1 位；质量 1 位 | 超 `MaxWellVolUL` 硬阻断；不回退 `30`/`10` |
| `wb_membrane_cut` 分子量 | 锁死 `kDa` | 整数或 1 位小数 | 越 Marker 界标「外推」，不丢弃 `>250 kDa` |
| `culture_dish` 面积 / TEER | `cm²`；`Ω·cm²` | 面积 2 位；TEER 整数 | `≤0` 报错，废除回退 `9.6`；TEER 空显 `—` |
| `animal_cage` 笼容 / 体重 | `只/笼`；`g` | 笼容整数；体重 1 位 | `MaxPerCage ≤ 0` 报错，不回退 `5`；负体重硬拦 |
| `multilayer_stack` 厚度 | `nm`/`µm`/`mm` | `<10` 2 位、`≥10` 1 位 | `MaxFunctionalSum=0` 表示无约束原样保留 |
| `quantitative_canvas` | `mm`/`µm` + 联动 `px/mm`/`px/µm` | 2 位小数 | `PxPerUnit ≤ 0` 强制 `PixelCalibrated=false` |

#### ⑤ 真实湿实验手算演练（Bench Walkthrough）
1. **`slide_rack` + `gel_lanes` → `wb_membrane_cut`**：3 只鼠 × 2 切片 + 1 无一抗对照（`100 µL/区`）→ 一抗 `600 µL`、二抗 `700 µL`。10 孔 10% SDS-PAGE 胶（上限 `25 µL`），L2–L7 上样 `20 µg / 15 µL`，检测 mTOR(`289 kDa`)、COL1A1(`139 kDa`)、Vinculin(`117 kDa`)、GAPDH(`37 kDa`)；`190/75 kDa` 裁两刀 → 3 条带全覆盖（mTOR 标外推不丢失），零宿主冲突。
2. **`culture_dish` + `animal_cage` + `quantitative_canvas`**：2 个 `60mm` 皿（`21.50 cm²` × 2）+ 2 个 `transwell_12mm`（`1.12 cm²` × 2）→ 总面积 **`45.24 cm²`**（非 `9.6×2`）；`Cage-1` 放 3 雄 + 1 雌 → 触发「同笼混性别」警示；`90×90 mm` 培养皿标定 `10.00 px/mm` 测得抑菌圈 `18.50 mm`（未校定硬阻断）。

---

## 3. 族内逐组件真源码深度契约（7 组件全覆盖）

### 3.1 `plate`（96 / 384 / 48 / 24 / 12 / 6 孔板设计器）→ 升格独立 RFC [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)
- **真实源码位置**：`AsterCore/asterdoc/{plate_layout.go, plate_target.go}`、`AsterCore/docengine/drag_session.go`、`AsterCore/vizui/{plate_designer.go, compact_plate.go, projection_plate.go}`、`AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go`（4,227 LOC）、`AsterLab/prototypes/mygo-run/internal/asterdoc/{plate_ops.go, docengine_bridge.go, view.go}`。
- **核心摘要与跨组件接口**：作为全产品最复杂的空间网格组件（>10,000 LOC），其完整字段、3 套 UI 栈收敛方案、`edge_pbs` vs `blank` 隔离守卫、保护性自动排布、梯度笔刷、Run 态 `DosingChecklistState` 与 8 项 L1 测试矩阵均独立定义于 [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)，指针手势仲裁归 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)。

---

### 3.2 `slide_rack`（玻片与染色架）
1. **真实源码位置**：
   - 模型/校验/计数：`AsterCore/asterdoc/slide_rack.go:10-699`（`StainPanelSpec`, `StainingRegionSpec`, `SlideRackModel`, `ComputeSlideRackCounts`, `ValidateSlideRack`, `ParseSlideRackFromPlate`, `BuildPlateFromSlideRack`, `GenerateSlideRackFromAllocation`, `DiffSlideRackAgainstAllocation`）
   - 可视化组件：`AsterCore/vizui/slide_rack_block.go:16-513`（`SlideRackBlockState`, `RenderSlideRackBlock`, `RenderSlideRackContent`）
   - 宿主接线与 Run 态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave3_editors.go:150-298`（`syncSlideRackToPlate`, `renderSlideRack`）、`wave3_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`Title`, `AllocationRef`, `DefaultVolumePerRegionUL`（每滴加区默认 µL）, `Panels[]`（`ID`, `Label`, `PrimaryAntibody`, `PrimaryHost`, `SecondaryAntibody`, `Fluorophore`, `HasNoPrimaryControl`）, `Regions[]`（`SlotID`, `SlideID`, `RackSlot`, `RegionLabel`, `RegionMode: independent|shared`, `SampleID`, `GroupID`, `SectionIDs[]`, `PanelIDs[]`, `Role: sample|negative_control`, `ControlKind`, `Excluded`, `ExcludeReason`, 新增持久化 `RunStage`）。
   - **操作**：从上游 `allocation_matrix` 一键同步（含 `DiffSlideRackAgainstAllocation` 变更提示）、切换 4 级密度（`micro/small/medium/large`）、新增/删除样本玻片与独立无一抗对照玻片、切换滴加区域模式（独立区/共享区）、编辑抗体面板（靶标名/宿主种属中文下拉/荧光通道/每区滴加体积）、Run 态逐片推进染色阶段（`待固定 → 封闭中 → 一抗 → 二抗 → 已封片`）与标记脱片/干片异常排除。
3. **后端科学铁律守卫**：
   - **6 级空间层次严禁混算**：`ComputeSlideRackCounts` 严格分离 `OriginalSampleCount`（独立生物样本）、`SectionCount`（切片数）、`PhysicalSlideCount`（物理载玻片）、`StainingRegionCount`（阻水笔滴加区）、`RackSlotCount`（染色架槽位），绝不把同一样本切出的 3 张切片冒充 `n=3`；
   - **无一抗阴性对照隔离**：`Role == "negative_control" / "no_primary_control"` 物理隔离展示在底部独立对照带，**计入二抗与封闭液总区域数（`TotalSecondaryRegions`），严格排除出一抗总区域数（`TotalPrimaryRegions`）**；
   - **同区双标同宿主冲突**：同一滴加区域分配 ≥2 个面板且 `PrimaryHost` 相同时，触发宿主交叉反应告警；
   - **脱片异常剔除**：标记 `Excluded = true` 后自动从有效计数扣减并保留原因审计。
4. **当前源码缺口审计**：
   - `slide_rack_block.go:26, 126-144`：`RunStages` 纯内存态不落盘，切页即丢；
   - `slide_rack_block.go:113`：宿主种属直出英文 `"Rabbit"/"Mouse"/"Goat"/"Rat"`；
   - 缺少内联编辑 `SampleID`/`SlideID`/`RackSlot`/`DefaultVolumePerRegionUL`、增删抗体面板与删除单张玻片操作；
   - 缺少染色架物理槽位几何缩略网格与批量推进染色阶段（全架一起进「封闭中」）。
5. **L1 人类真实操作测试矩阵**：
   - `TestSlideRack_SyncFromAllocationMatrix`：修改 `allocation_matrix` 后点「从样本矩阵同步」，断言样本/面板/无一抗对照自动对齐且原手工排除保留；
   - `TestSlideRack_PrimaryVsSecondaryRegionCount`：3 张样本片 + 1 张无一抗对照片（各 1 滴加区），断言 `TotalPrimaryRegions == 3`、`TotalSecondaryRegions == 4`；
   - `TestSlideRack_SameHostConflictDetected`：同区双标均选兔源一抗，断言中文冲突警示立即显现；
   - `TestSlideRack_RunStagePersistenceAndExclude`：Run 态推进至「一抗」并标记 `Slide-02` 脱片，重解析文档后断言状态 100% 持久化保留。

---

### 3.3 `gel_lanes`（电泳凝胶泳道）
1. **真实源码位置**：
   - 模型与对数迁移内核：`AsterCore/asterdoc/gel_lanes.go:12-579`（`GelLadderBand`, `GelLaneSlot`, `GelLanesModel`, `LogRfFromSize`, `ValidateGelLanes`, `HasBlockingGelLanesIssue`, `ParseGelLanesFromPlate`, `BuildPlateFromGelLanes`）
   - 可视化组件：`AsterCore/vizui/gel_lanes_block.go:16-467`（`GelLanesState`, `RenderGelLanesBlock`, `RenderGelLanesContent`）
   - 宿主接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave4_editors.go:48-89`（`renderGelLanes`）、`wave4_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`Title`, `GelKind`（`sds_page | agarose | native_page`）, `GelPercent`（%）, `AxisUnit`（严格 `kDa | bp`）, `MaxWellVolUL`, `CombSlots`, `MarkerName`, `LadderMarks[]`（`Size`, `Unit`, `Rf`）, `Lanes[]`（`LaneNo`, `SlotKey`, `Role`, `SampleID`, `GroupID`, `Label`, `LoadVolUL`, `LoadMass`, `MassUnit`, `PanelRef`, `TargetProteins[]`, `TargetSizes[]`, `ExpectedSize`, `ExpectedUnit`, `Note`）。
   - **操作**：切换胶体系（SDS-PAGE `kDa` / 琼脂糖 `bp`）、选择预染/DNA Marker 预设、调整胶浓度（%）与梳齿孔数/孔容上限（µL）、**在凝胶盒画布直接点击泳道选中并联动右侧清单**、增删/重排泳道、内联编辑泳道名/角色（中文下拉）/上样体积与质量/预期条带大小、批量统一上样体积、一键生成下游 `wb_membrane_cut`。
3. **后端科学铁律守卫**：
   - **量纲严格隔离（`gel_lanes.go:187-239`）**：迁移轴严格限制 `kDa`（蛋白）或 `bp`（核酸），**硬阻断物理距离 `mm`/`cm` 及 `kDa`/`bp` 互混**；
   - **非线性对数迁移（`LogRfFromSize` `gel_lanes.go:144-184`）**：基于 `log10(size)` 分段插值 Rf，严禁线性近似；
   - **梳齿孔容溢出硬阻断（`gel_lanes.go:240-248`）**：任一泳道 `LoadVolUL > MaxWellVolUL` 标红阻断冻结启动 Run，画布孔内液面标红；
   - **规划参考 ≠ 实测条带**：画布明确图例区分预染 Marker 与规划预期条带，绝不冒充实测电泳结果。
4. **当前源码缺口审计**：
   - `gel_lanes_block.go:168-325`：凝胶画布 `ui.Box().Draw` 未绑定 `OnPointer`，点击泳道零响应；
   - `gel_lanes_block.go:368`：直出英文原始 `lane.Role`（`"ladder"`/`"sample"`/`"negative_control"`）；
   - `gel_lanes_block.go:111-128`：新增泳道硬编码 `ExpectedSize: 55`（在 `agarose` `bp` 模式下荒谬）与 `GroupID: "Model"`；
   - 缺少内联编辑泳道名称、角色、目标分子量、删除泳道以及调节 `CombSlots`/`MaxWellVolUL`/`GelPercent` 控件。
5. **L1 人类真实操作测试矩阵**：
   - `TestGelLanes_ClickCanvasSelectsLaneAndSyncsList`：点击凝胶画布第 3 泳道，断言 `SelectedLane == 3` 且右侧对应泳道高亮；
   - `TestGelLanes_WellVolumeOverflowBlocksRun`：点 `+5 µL` 使 L2 达到 `35 / 30 µL`，断言 `HasBlockingGelLanesIssue == true`、孔内液面红警且阻断冻结 Run；
   - `TestGelLanes_UnitIsolationForbidsMMAndCrossUnit`：构造 `AxisUnit: "mm"` 或 `agarose + kDa`，断言 `ValidateGelLanes` 硬阻断；
   - `TestGelLanes_AddLaneRespectsGelKindAndChineseRoles`：切换琼脂糖后新增泳道断言合理默认 `bp` 值、界面零英文原始角色枚举。

---

### 3.4 `wb_membrane_cut`（Western Blot 裁膜与条带）
1. **真实源码位置**：
   - 模型与裁切校验：`AsterCore/asterdoc/wb_membrane.go:11-580`（`WBTargetBand`, `WBCutLine`, `WBMembraneStrip`, `NewWBMembraneFromGel`, `AssignTargetsToStrips`, `ValidateWBMembrane`, `ParseWBMembraneFromAttachment`, `SerializeWBMembraneToAttachment`）
   - 物理阻尼桥接：`AsterCore/vizui/geo_interact_bridge.go:13-152`（`WBCutMinMarginKDa = 5.0`, `WBCutConstraint`, `WBCutReferences`）
   - 可视化组件：`AsterCore/vizui/wb_membrane_block.go:18-593`（`WBMembraneState`, `RenderWBMembraneBlock`, `RenderWBMembraneContent`, `interact.AxisHandle`）
   - 宿主接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave4_editors.go:91-126`（`renderWBMembrane`）、`wave4_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`Title`, `GelRef`, `CalibrationSource`（`planned_from_gel | measured_marker_image`）, `CalibratedMinKDa/MaxKDa`, `AxisUnit`（恒 `kDa`）, `MarkerName`, `MarkerBands[]`, `Targets[]`（`Protein`, `ExpectedKDa`, `PrimaryAntibody`, `HostSpecies`, `Dilution`, `IsLoadingControl`）, `CutLines[]`（`ID`, `CutKDa`, `Label`）, `Strips[]`（`MinKDa/MaxKDa`, `Extrapolated`, `TargetIDs[]`, `StripReprobe`, `ECLSlot`）。
   - **操作**：关联上游 `gel_lanes` 继承 Marker 与真实泳道数、拖动 `interact.AxisHandle`（接入 `XC-2026-005` 手势仲裁 + `Shift` `0.1×` 精调 + 实时微卡尺间距）调整裁膜 `kDa`、在指定 `kDa` 新增或删除裁膜线、增删/编辑目标蛋白与一抗宿主种属（中文）、切换条带「洗脱重探（`StripReprobe`）」、为每条膜挂载并核验 ECL 曝光原图（`>2 MiB` 自动走 SHA-256 外部哈希归档）。
3. **后端科学铁律守卫**：
   - **严格 `kDa` 轴**：拒绝 `bp` 或物理 `mm`（`wb_membrane.go:242-250`）；
   - **`< 5 kDa` 裁膜碰撞安全边距**：`WBCutConstraint` 提供 6 DIP 弹性阻尼硬墙提示，并与 `ValidateWBMembrane` 按 D-005B-1 统一规则，附带对数迁移间距 `ΔRf`；
   - **同条带同宿主抗体冲突守卫（`wb_membrane.go:279-306`）**：同一裁剪条带内存在 ≥2 个相同宿主一抗（如双兔源）时立即预警交叉信号，除非用户显式勾选 `StripReprobe`（洗脱重探）或新增裁膜线分开；
   - **Marker 外推诚实标示（`Extrapolated`）**：超出已校准 Marker 上下界的条带明确标注「外推/未校准区间」；
   - **ECL 原图完整性**：超过 `2 MiB` 走外部附件哈希归档，记录 `SHA256`、`SizeBytes` 与 ROI 列表，绝不把大 Base64 塞爆 `.md`。
4. **当前源码缺口审计**：
   - `wave4_editors.go:91-126`：**`st.OnAttachECL` 完全未接线**，导致「挂载条带 ECL 图」按钮彻底不可见；
   - `wb_membrane_block.go:245`：`const sampleLaneCount = 4` 写死 4 泳道，未读取关联 `GelRef` 实际样本泳道数；
   - `wb_membrane_block.go:125`：仅支持新增写死 `50 kDa` 裁膜线，无删除裁膜线与增删目标蛋白控件；
   - `wb_membrane_block.go:523`：`sSpec.HostSpecies` 直出英文 `"Rabbit / Mouse"`；
   - `WBCutConstraint` 硬停 vs `ValidateWBMembrane` 非阻断警告口径不统一（待 D-005B-1 拍板）。
5. **L1 人类真实操作测试矩阵**：
   - `TestWBMembrane_DragCutLineRespects5kDaWallAndEscCancel`：拖 75 kDa 裁膜线向 37 kDa GAPDH 靠拢，断言在 `42 kDa` 遇阻尼提示；中途按 `Esc` 100% 恢复 `75 kDa` 且 `OnChange` 调 0 次；
   - `TestWBMembrane_SameHostConflictResolvedByReprobeOrCut`：同条带放置 COL1A1(兔) 与 GAPDH(兔)，断言冲突告警出现；勾选「启用洗脱重探」或新增裁膜线分开后告警消除；
   - `TestWBMembrane_AttachECLWiredAndHashesLargeBlob`：点击条带「挂载条带 ECL 图」导入 `3 MiB` 模拟图，断言 `OnAttachECL` 触发、写入外部哈希引用并显示 `SHA256` 前 8 位与体积；
   - `TestWBMembrane_DynamicLaneCountFromLinkedGel`：关联 8 泳道 SDS-PAGE 胶后，断言膜图动态渲染对应样本泳道数而非写死 4 道。

---

### 3.5 `cryo_box`（冻存盒与样本架 9×9）
1. **真实源码位置**：
   - 模型：`AsterCore/asterdoc/wave6_labware.go:10-137`（`CryoSlot`, `CryoBoxModel`, `IsCryoBoxPlate`, `BlankCryoBoxModel`, `BuildPlateFromCryoBox`, `ParseCryoBoxFromPlate`）
   - 可视化组件：`AsterCore/vizui/wave6_blocks.go:41-118`（`CryoBoxState`, `RenderCryoBoxBlock`, `RenderCryoBoxContent`）
   - 宿主接线与 Run 态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:96-132`（`renderCryoBox`）、`wave6_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`ID`, `Title`, `BoxID`, `Rows`（默认 9）, `Cols`（默认 9）, 新增 `VaultBoxID` / `BindingMode` / `SnapshotAt`（见 `XC-2026-006`）, `Slots[]`（`Slot: "A1".."I9"`, `SampleID`, `ParentSampleID`, `CellLine`, `Passage`, `FreezeMedium`, `StoredDate`, `Occupied`）。
   - **操作**：在精简交互式 9×9 几何点阵中点击空槽放入冻存管 / 点击占槽编辑或移出（单槽录入 `SampleID`、`ParentSampleID`、`CellLine`、`Passage`、冻存液、冻存日期）、批量顺填连续空槽（如冻存 6 管 `P3` 细胞）、切换规格（`9×9 / 10×10 / 8×12`）、绑定储藏室真实冻存盒（`XC-2026-006`：实时显示冷库占位碰撞 + 一键「提交入盒」+「在冷库中定位 ↗」跳转 `FS-2026-016` 30 秒聚光灯）。
3. **后端科学铁律守卫**：
   - **`ParentSampleID` 谱系溯源守卫**：冻存分装管强提示绑定母样 `ParentSampleID` 与代次 `Passage`，保障细胞/样本谱系可回溯；
   - **零虚构空白默认**：`BlankCryoBoxModel()` 保持 0 管空盒，严禁自动捏造假细胞管；
   - **槽位碰撞硬拦**：同一 `(BoxID, Slot)` 绝不允许双管覆盖；若绑定 Vault 冻存盒，提交入盒前强制按 `XC-2026-006` 校验冷库最新实时占位。
4. **当前源码缺口审计**：
   - `wave6_blocks.go:57-118`：当前为 100% 只读平铺列表，无 9×9 空间网格、无任何交互按钮、从未调用 `st.OnChange`；
   - `wave6_labware.go:18, 80-136`：`CryoSlot.StoredDate` 在 `BuildPlateFromCryoBox` 与 `ParseCryoBoxFromPlate` 中彻底丢失；
   - `wave6_editors.go:70-132`：全局 `wave6Caches` 内存泄漏 + `sig` 仅检 `len(Slots)` 漏刷内容修改；
   - 与 `FS-2026-016` 冷库冻存盒 0 互通（收口于 `XC-2026-006`）。
5. **L1 人类真实操作测试矩阵**：
   - `TestCryoBox_GridClickAddAndRoundTripStoredDate`：点击 `A1` 填 `HeLa-P3 / Parent:HeLa-P2 / 2026-12-29` 保存并重解析 `.md`，断言 `StoredDate` 与全部字段 100% 无损往返；
   - `TestCryoBox_ExternalEditRefreshesSameSlotCount`：外部 Undo/Agent 把 `A1` 从 `P3` 改为 `P4`（总管数仍为 1），断言组件缓存正确失效并实时刷新为 `P4`；
   - `TestCryoBox_VaultBindingCollisionGuard`：绑定 `XC-2026-006` 模拟冷库 `A1` 已被占，断言提交入盒被硬拦并提示冲突坐标 `A1`。

---

### 3.6 `culture_dish`（培养皿与 Transwell 小室）
1. **真实源码位置**：
   - 模型：`AsterCore/asterdoc/wave6_labware.go:139-266`（`CultureVesselSlot`, `CultureDishModel`, `TotalGrowthAreaCM2`, `BuildPlateFromCultureDish`, `ParseCultureDishFromPlate`）
   - 可视化组件：`AsterCore/vizui/wave6_blocks.go:120-200`（`CultureDishState`, `RenderCultureDishBlock`, `RenderCultureDishContent`）
   - 宿主接线与 Run 态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:134-170`（`renderCultureDish`）、`wave6_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`ID`, `Title`, `Rows`, `Cols`, `Slots[]`（`Slot`, `Group`, `SampleID`, `VesselKind`, `GrowthAreaCM2`, `InsertID`, `TEEROhmsCM2`）。
   - **操作**：空间网格点击新增/编辑/移除器皿槽位、从标准器皿预设表选择 `VesselKind`（自动带出权威物理生长面积 `cm²`，支持自定义且必填正值）、为 Transwell 小室填写 `InsertID` 与跨上皮电阻实测值 `TEER (Ω·cm²)`（在 Run 态亦允许就地记录 TEER 数值）、查看生长面积比例条（`geo.RatioBar`）与总生长面积汇总（供下游 `seeding` 引用）。
3. **后端科学铁律守卫**：
   - **禁止静默回退 `9.6 cm²`（修复 G-005B-4）**：删除 `wave6_labware.go:249-251` 的 `area = 9.6` 硬编码回退；按 D-005B-3 使用标准器皿物理生长面积表，未知类型且 `GrowthAreaCM2 <= 0` 时显式报错阻断下游接种换算；
   - **Transwell 屏障语义**：当 `VesselKind` 为 Transwell 小室时要求填写 `InsertID` 并校验 `TEEROhmsCM2 >= 0`（负数硬拦）；
   - **面积守恒**：`TotalGrowthAreaCM2()` 仅汇总有效未排除器皿，供细胞接种密度（`cells/cm²`）精确计算。
4. **当前源码缺口审计**：
   - `wave6_blocks.go:136-200`：100% 只读列表，无网格、无新增/编辑器皿、无 TEER 输入、从未调用 `st.OnChange`；
   - `wave6_labware.go:249-251`：缺失面积静默硬编码 `9.6`（严重污染 Transwell 接种计算）；
   - `wave6_editors.go:70-170`：`wave6Caches` 内存泄漏 + 弱签名 `sig` 漏刷面积与 TEER 修改。
5. **L1 人类真实操作测试矩阵**：
   - `TestCultureDish_PresetAreaNoSilent96Fallback`：新增 `transwell_12mm`（不填手工面积），断言自动解析为 `1.12 cm²` 而非 `9.6 cm²`；构造未知器皿且 `area=0` 断言返回校验错误；
   - `TestCultureDish_InPlaceTEERRecordingAndAreaSum`：新增 2 个 `60mm` 皿 + 1 个 `transwell_12mm` 并录入 `TEER=420 Ω·cm²`，断言总面积精确为 `44.12 cm²`、写回 `.md` 无损且焦点不丢。

---

### 3.7 `animal_cage`（动物笼位与个体采样分配）
1. **真实源码位置**：
   - 模型与伦理校验：`AsterCore/asterdoc/wave6_labware.go:268-415`（`AnimalUnit`, `AnimalCageModel`, `EvaluateAnimalCage`, `BuildPlateFromAnimalCage`, `ParseAnimalCageFromPlate`）
   - 可视化组件：`AsterCore/vizui/wave6_blocks.go:202-293`（`AnimalCageState`, `RenderAnimalCageBlock`, `RenderAnimalCageContent`）
   - 宿主接线与 Run 态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:172-208`（`renderAnimalCage`）、`wave6_run_lifecycle.go`
2. **字段与操作清单**：
   - **字段**：`ID`, `Title`, `MaxPerCage`（伦理上限，默认 5/笼）, `Rows`, `Cols`, 新增 `VivariumCageIDs[]` / `BindingMode`（见 `XC-2026-006`）, `Animals[]`（`Slot`, `AnimalID`, `CageID`, `Group`, `Sex`, `WeightG`）。
   - **操作**：按笼位卡片网格展示每笼在笼密度计（`geo.DensityMeter`）与个体列表（展示 `AnimalID`、分组、性别、体重 `g`）、新增/编辑/跨笼移动动物个体、调整 `MaxPerCage` 伦理上限、从 `randomization_blinding`（`FS-2026-005C`）导入独立随机盲码动物队列、绑定动物房（`XC-2026-006`：从 `.asterlab/vivarium.jsonl` 导入活体笼位并一键跳转动物房笼卡）。
3. **后端科学铁律守卫**：
   - **防伪重复独立 `AnimalID`**：每个动物个体必须具唯一非空 `AnimalID`（`EvaluateAnimalCage` 去重统计真实 `distinctAnimals = n`），重复或空 ID 硬阻断；
   - **笼容伦理上限硬守卫**：任一 `CageID` 在笼数 `> MaxPerCage` 立即红灯阻断启动 Run（遵循 IACUC/实验动物伦理）；
   - **同笼混性别强警示（新增补齐）**：同一 `CageID` 同时出现雄性（`M`）与雌性（`F`）且未显式标为繁育笼时发出强警告；
   - **已离笼/已取材个体拦截**：绑定动物房后，已在 `.asterlab/vivarium.jsonl` 标记终末取材/死亡的动物不可纳入有效 `n`（详见 `XC-2026-006`）。
4. **当前源码缺口审计**：
   - `wave6_blocks.go:218-293`：100% 只读列表，无法增删/移笼/改上限，且完全未渲染 `Sex` 与 `WeightG`；
   - `wave6_labware.go:307-335`：缺少混性别检测与体重合法性校验；
   - `wave6_editors.go:70-208`：`wave6Caches` 内存泄漏 + 弱签名 `sig` 漏刷动物字段修改；
   - 与动物房 `FS-2026-017` 零绑定（收口于 `XC-2026-006`）。
5. **L1 人类真实操作测试矩阵**：
   - `TestAnimalCage_EthicsOverflowAndDuplicateIDBlocked`：向 `Cage-1`（上限 5）添加第 6 只动物或重复 `M-01`，断言 `EvaluateAnimalCage` 立即红警且密度计标红；
   - `TestAnimalCage_MixedSexWarningAndWeightDisplay`：同笼放入 `M` 与 `F` 个体并填写体重 `22.4 g`，断言界面展示性别/体重并弹出混性别伦理警示；
   - `TestAnimalCage_EditAndMoveCageRoundTrip`：在组件内将 `M-02` 从 `Cage-1` 移至 `Cage-2`，断言原位更新不丢焦、`.md` 写回无损且 `Ctrl+Z` 恢复。

---

## 4. 中环内核与前端八维完备契约

1. **① 数据与 `5+N` 状态机**：全 7 组件统一覆盖 `Empty`（零虚构空白态 + 明确下一步动作）/ `Ideal` / `Loading`（大附件 ECL 哈希加载 >300ms）/ `Warning`（同宿主/混性别/缺 Marker）/ `BlockingError`（孔容超限/伦理超笼/非法量纲）/ `RunMode`（锁结构仅录台面进度与异常）/ `SealedReadOnly`。**立即废除包级全局 `wave6Caches`**，全部状态缓存挂载至 `asterdoc.View` 实例并在 `View` 销毁时释放，缓存签名改为基于模块原始 YAML span 的 `fastModuleHash`（彻底修复 G-005B-2）。
2. **② 交互、焦点、IME 与手势仲裁**：全部表单编辑继承 `FS-2026-005` §3.1 自回声抑制（`LastSelfHash`）与 `st.Composing()` IME 守卫；全部画布/网格/滑杆拖拽严格接入 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) `BlockGestureArbiter`。
3. **③ 4 视口防御式 MyGo 布局**：`3.2K / 1440 / 960 / 402` × 4 主题 100% 走 `theme.GetTokens`；桌面态 `gel_lanes`/`wb_membrane_cut` 采用左右双栏（画布 `Grow(3)` + 检视器 `Grow(2)`），移动端（`402px`）自动堆叠为单列（画布在上、清单在下），所有 `Label+Input` 封装为原子 `Row`（`NoShrink`）。
4. **④ 原子 Undo/Redo**：每次单槽编辑、移笼、改裁膜线、增删泳道对应恰好 1 步文档级 Undo（`XC-2026-001`）。
5. **⑤ 文案与权威词汇红线**：全族清零英文原始枚举（`ladder`→`分子量标准`、`sample`→`样本`、`negative_control`→`阴性对照`、`positive_control`→`阳性对照`、`Rabbit/Mouse/Goat/Rat`→`兔源/鼠源/山羊源/大鼠源`），零内部编号（`SC-02..SC-30` 仅 `DebugMode` 可见）。
6. **⑥ 单真源与 `OwnedWrites`**：纯 `.md` 写回走 `emitModuleSelfEdit`；Vault LabOps 实时投影与显式提交严格遵循 `XC-2026-006` 回调接口，禁止 `asterdoc` 直接 import `internal/tools`。
7. **⑦ 横向兄弟清扫表**：
   - `wave6Caches` 内存泄漏与弱签名 → 同步清扫 `wave6_editors.go` 全部 9 个 Wave6 编辑器（跨 `005A/005B/005C/005D/005E`）；
   - `OnAttachECL` 外部大附件哈希归档管线 → 复用 `wave3_editors.go:60-84` 的 `storeExternalBlob` / `readExternalBlob`（与 `image_compare` `005D` 同源）；
   - 宿主种属中文映射表 → `slide_rack` 与 `wb_membrane_cut` 共享唯一辅助函数。
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 不变量 | 覆盖测试 |
   |---|---|---|
   | **× 插入路径（`+`/`/`/右键/Agent）** | 插入 7 组件任一均光标落 `CloseLine + 1`，首帧即渲染完整卡片，零 YAML 闪现 | `TestSciBlock005B_InsertAll7RendersCard` |
   | **× 跨块拖拽（1→2→3）** | 拖拽经过 7 组件任一期间零高度震荡，块内画布与滑杆被 `XC-2026-005` 静音 | `TestSciBlock005B_DragSelectZeroFlicker` |
   | **× 块内编辑 × 外层同步 × IME** | 在 7 组件任意表单输入中文/数字，0 丢焦、0 整树重建、`fastModuleHash` 精准识别外部变更 | `TestSciBlock005B_InPlaceEditAndExternalSync` |
   | **× `<step>` 嵌套与 BOF/EOF** | 嵌入 `<step>` 内时正常隐藏冗余外标题（`Render*Content`），删块不破坏 `</step>` | `TestSciBlock005B_StepEmbeddedBoundary` |
   | **× Undo / 分屏 / Run 态** | Run 态锁定结构修改，允许玻片染色推进/脱片排除、WB 挂 ECL、培养皿录 TEER、孔板逐孔打卡 | `TestSciBlock005B_RunModeAndUndo` |
   | **× 4 视口极端宽度** | 402px 窄屏与 3.2K 宽屏下零裁切、零拆行、零横向溢出 | `TestSciBlock005B_DefensiveLayout4Viewports` |

---

## 5. 端到端同步与原子 Undo

- 所有编辑提交前登记 `LastSelfHash`，通过 `emitModuleSelfEdit` 原子写回 `.md`；
- `allocation_matrix` → `slide_rack`、`gel_lanes` → `wb_membrane_cut` 等跨块派生在目标块正挂载于分屏时通过目标块的 `RevSig` 局部刷新，不抢当前侧焦点；
- `cryo_box` / `animal_cage` 的 Vault LabOps 显式写回（提交入盒/同步笼卡）走 `XC-2026-006` 原子事务并附带 5s 右上角可撤销轻提示。

---

## 6. 分阶段里程碑

- **M1（底座清障 + 严重缺口止血）**：迁移 `wave6Caches` 至 `View` 实例并替换为 `fastModuleHash`；修复 `CryoSlot.StoredDate` 丢失与 `culture_dish` 硬编码 `9.6 cm²`；接线 `wb_membrane_cut` 的 `OnAttachECL`；全族清理英文原始枚举。
- **M2（Wave6 三大空间组件补齐真交互）**：将 `cryo_box`、`culture_dish`、`animal_cage` 从只读列表升级为真正可交互空间网格 + 行内编辑表单，补齐 `gel_lanes` 画布点击选中与 `slide_rack` `RunStage` 持久化。
- **M3（横切协议合流）**：全族接入 `XC-2026-005` 手势仲裁与 `XC-2026-006` Vault 绑定；`plate` 按 `FS-2026-005F` 收敛单一权威栈。

---

## 7. 内环：L1 + L2 双层验收门禁

- [ ] **L1 机器下限**：7 组件全部单元测试与真人操作矩阵（含 §3.2–§3.7 及 `FS-2026-005F` §3.3）`go test -race ./...` 全绿；`check_ui_hygiene.py` 0 违规；`check_mygo_vet.py` 0 违规；`MYGO_CHECK_DAMAGE=1` 0 违规。
- [ ] **L2 像素上限**：在 `3.2K / 1440 / 960 / 402` × 4 主题下对全部 7 组件填写真实实验数据后 `@2x` 截图逐张核查（重点验证：9×9 冻存盒点阵清晰、WB 裁膜 5 kDa 阻尼与标注不重叠、电泳孔容溢出液面警报直观、动物笼混性别警示克制无噪音）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机 / 源码审计现象 | 根因 | 兄弟清扫 | 新增回归 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① Wave6 `cryo_box`/`culture_dish`/`animal_cage` 竟为纯只读列表且 `wave6Caches` 全局泄漏+弱签名；② `CryoSlot.StoredDate` 往返丢失、`culture_dish` 硬编码 `9.6 cm²`；③ `wb_membrane` 未接 `OnAttachECL` 且写死 4 泳道；④ `gel_lanes` 画布不可点且泄漏英文角色；⑤ `plate` 逾 10k LOC 跨 3 栈分裂 | 早期 Wave6 仅交付 MVP 展示卡未闭环交互与 Vault 绑定；各波次缓存未复用 `fastModuleHash` | 同步清扫全部 9 个 `wave6_editors.go` 组件，并独立拆分 `FS-2026-005F`、`XC-2026-005`、`XC-2026-006` | 立项全 7 组件 L1 真人操作测试矩阵 | 立项本活 RFC `FS-2026-005B` 并建立 3 项双向互链 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 P0/P1 修复落地**：`AsterCore/vizui/{slide_rack_block.go, gel_lanes_block.go, wb_membrane_block.go}` 修复共享 `localizedHostSpecies` 中文化、`gel_lanes` 画布点击命中/`PointerCancel`/agarose 默认 `500 bp` + 中文角色、`wb_membrane` 动态 `SampleLaneCount` + `DeleteCutLine`（只读守卫）+ `CancelDrag` | — | `slide_rack_block.go` / `gel_lanes_block.go` / `wb_membrane_block.go` | `TestSpatial005B_SlideRackLocalizedHostSpecies`、`TestSpatial005B_GelLanesCanvasClickAndAgaroseAddAndChineseRoles`、`TestSpatial005B_WBMembraneDynamicLanesDeleteCutAndPointerCancel` | 标为 `Partially Implemented (W3 P0/P1 Fixes L1 Verified) · M2 Pending` |
