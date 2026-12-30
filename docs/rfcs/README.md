# AsterLab 全产品活需求档案库（Living RFC Registry）

本目录是 AsterLab 所有非 trivial 功能、33 个科学组件族与跨表面横切协议的**唯一活需求档案库**。规范、模板与交叉拆分规则见 [`docs/WORKFLOW_AND_RELEASE.md`](../WORKFLOW_AND_RELEASE.md#15-三层嵌套闭环研发模型与需求文档rfc标准模板)（含 §1.5.5 `XC-YYYY-NNN` 交叉功能自动独立拆分规则）。

> **使用纪律**：
> 1. 动代码前先建 RFC（前端/混合必附可交互 Prototype）并完成真源码深度审计；
> 2. 跨 ≥2 个产品域/表面的共享机制或控制权冲突，统一抽离为 `XC-YYYY-NNN` 横切 RFC 并双向互链，**严禁在两份文档内各自重复定义**；
> 3. 开发与测试期间实时打勾更新该 RFC 的 **外环 / 中环 / 内环进度看板**；
> 4. 发版后每次真机发现问题，直接回到原 RFC 底部 **PDCA 进化台账**走完 4 步闭环（修根因 → 扫同类兄弟 → 补回归用例 → 回写规范/Lint）。

---

## 总览统计（2026-12-30 `feat/swarm-four-waves` Wave 4 同步盘点）

| 分区 | 编号范围 | 活 RFC 数 | 已按推荐落地 | 仍开放待拍板 | `open_gaps` | `ceo_decisions` | 审计/实施状态 |
|---|---|---|---|---|---|---|---|
| **域 A · 编辑器与渲染内核** | `001`–`006` | `6` | `—` | `0` | `0` | `0` | **`L1 6/6 · L2 1/6`**（`003` 已过 L2；其余待 3.2K 真机签收） |
| **科学组件全域（33 组件）** | `005A`–`005F` | `6` | `14` | `16` | `9` | `7` | **`L1 6/6 · L2 3/6`**（`005A/005C/005F` 实机通过；`005B` 待冻存盒点击） |
| **域 B · 时间规划与台面执行** | `007`–`010` | `4` | `5` | `11` | `10` | `4` | **`L1 0/4 (partial) · L2 2/4`**（`007/010` 实机通过；`008/009` 待续） |
| **域 C · 科研工作区与多格式资产** | `011`–`014` | `4` | `3` | `13` | `10` | `8` | **`L1 0/4 (partial) · L2 1/4`**（`011` 实机通过；`012/013/014` 待续） |
| **域 D · 实验室实体资产 LabOps** | `015`–`017` | `3` | `2` | `12` | `11` | `6` | **`L1 0/3 (partial) · L2 2/3`**（`015/017` 空态实机通过；`016` 待续） |
| **域 E · 检索、知识网络与平台壳层** | `018`–`023` | `6` | `12` | `6` | `2` | `0` | **`L1 6/6 · L2 4/6`**（`018/019/020/021` 实机通过；`022` 待 3.2K 屏、`023` 待实时截图） |
| **域 F · 导出归档、模板引导与系统韧性** | `024`–`026` | `3` | `1` | `13` | `11` | `5` | **`L1 0/3 (partial) · L2 0/3`**（W3 核心 L1 已过 · M2 待续） |
| **横切交叉协议** | `XC-2026-001`–`013` | `13` | `28` | `11` | `10` | `3` | **`L1 11/13 · L2 0/13 (1 na)`**（`XC-013` 全 7 类已覆盖；`XC-005` 待真机触控、`XC-012` 待 OS 钥匙串后端） |
| **合计** | — | **`45`** | **`65`** | **`82`** | **`63`** | **`33`** | **基线共 `147` 项（`65 + 82`）· `L1 29/45 · L2 13/45 (1 na)` · 0 重复 · 0 死链** |

> [!NOTE]
> `docs/rfcs/` 全量链接校验通过（`45` 份活 RFC + `README.md` + `DECISIONS-ROADMAP.md` 共 `47` 份 Markdown + `8` 份主题离线交互 HTML 原型 + `1` 份总览大厅）。`open_gaps` / `ceo_decisions` 统计直接聚合自 45 份活 RFC 的 `yaml rfc-status` 状态卡。**科学严谨性 × UX 契约覆盖率：`45/45`（100%）**，对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md`（`v1.0.1`，`SCI-001`–`SCI-005`）：
> - **完整 5 表上台前契约（`18` 份）**：`005A–005F`（33 科学组件）、`007–010`（日程/执行/备料本）、`013–014`（图库灯箱/CSV）、`015–017`（LabOps）、`024–026`（导出归档/方案指引/相机更新恢复）；
> - **专项科学对齐契约（`19` 份）**：`001–003`、`005–006`、`011–012`、`023`、`XC-001..004`、`XC-006..009`、`XC-011..013`；
> - **显式不适用声明 + 治理边界（`8` 份）**：`004`、`018–022`、`XC-005`、`XC-010`。
>
> Wave 1–4 代码已本地提交于 `feat/swarm-four-waves`（`AsterCore@5def244` [W1A `f0fe86e` / W3 `73f144c`] / `AsterNous@a6b873a` / `AsterLab@5785b0f` [W1+W2 `7a4fd0b` / W3A `db52f95`] / `AsterUI@a0c7371`），已完成 `-race` 与 Windows 桌面 Direct3D 像素验收（`#152` + `#159`）；物理 3.2K 屏、真机移动端 `402×874` 触控、OS 原生钥匙串后端与 `cryo_box` 实机点击仍如实标记 `pending`。

---

## 快速导航：拍板路线图与可交互原型

- **全局决策路线图与 Top 18 一页速拍表**：[`DECISIONS-ROADMAP.md`](DECISIONS-ROADMAP.md)（含 Wave 0 → Wave 3 Mermaid 依赖拓扑图 + 全量 `144` 项决策分组索引）
- **可交互离线 HTML 原型套件（8 份，支持 4 主题 × `1440/960/402px` 视口实时切换）**：
  - 总览大厅：[`prototypes/index.html`](prototypes/index.html)
  - 周/日并行泳道与拖选排期（`FS-2026-007` / `FS-2026-008`）：[`prototypes/proto-calendar-drag-schedule.html`](prototypes/proto-calendar-drag-schedule.html)
  - 96/384 孔板与笔刷手势仲裁（`FS-2026-005F` / `XC-2026-005`）：[`prototypes/proto-plate-384-and-brush.html`](prototypes/proto-plate-384-and-brush.html)
  - 8 类计算与配液表单（`FS-2026-005A`）：[`prototypes/proto-sciblocks-calc-forms.html`](prototypes/proto-sciblocks-calc-forms.html)
  - 曲线拟合、多臂量效、盲法统计、热循环、时间线与 WB 切膜（`FS-2026-005B–E`）：[`prototypes/proto-sciblocks-curves-design.html`](prototypes/proto-sciblocks-curves-design.html)
  - 设计↔执行、Shell 级备料速记本 `Alt+M` 与冷静视觉规范（`FS-2026-009` / `FE-2026-010` / `FS-2026-006` / `FS-2026-022`）：[`prototypes/proto-run-preppad-workbench.html`](prototypes/proto-run-preppad-workbench.html)
  - LabOps 试剂库 / 9×9 冻存盒 / 动物房连续称重（`FS-2026-015`–`017`）：[`prototypes/proto-labops-pantry-cryo-vivarium.html`](prototypes/proto-labops-pantry-cryo-vivarium.html)
  - 科研图库 8× 光学灯箱 / CSV 流式只读预览 / 导出归档（`FE-2026-013` / `FS-2026-014` / `FS-2026-024`）：[`prototypes/proto-assets-csv-lightbox-export.html`](prototypes/proto-assets-csv-lightbox-export.html)
  - 同步冲突 Diff / 篡改拦截 / `LayerStack` 退栈（`XC-2026-011` / `XC-2026-010`）：[`prototypes/proto-sync-conflict-diff.html`](prototypes/proto-sync-conflict-diff.html)

---

## 1. 域 A · 编辑器与渲染内核（`001`–`006`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FE-2026-001` | 编辑区极简对象感知右键菜单系统 | FE | `Merged on main · L1 Verified` | `[x]` | `7/7` | `[x] / [~]` | `0` | [FE-2026-001-editor-context-menu.md](FE-2026-001-editor-context-menu.md) |
| `FS-2026-002` | 增强型原地直编 Markdown（GFM）表格编辑器 | FS | `Merged on main · L1 Verified` | `[x]` | `7/7` | `[x] / [~]` | `0` | [FS-2026-002-gfm-table-editor.md](FS-2026-002-gfm-table-editor.md) |
| `FS-2026-003` | 纯 Go 原生 GPU 矢量 Mermaid 渲染引擎（`AsterGraph`） | FS | `Merged on main · L1 Verified` | `[x]` | `7/7` | `[x] / [~]` | `0` | [FS-2026-003-mermaid-native-engine.md](FS-2026-003-mermaid-native-engine.md) |
| `FE-2026-004` | `[[双链]]` `Ctrl/Cmd+Hover` 悬浮页面预览卡片 | FE | `Merged on main · L1 Verified` | `[x]` | `7/7` | `[x] / [~]` | `0` | [FE-2026-004-wikilink-hover-preview.md](FE-2026-004-wikilink-hover-preview.md) |
| `FS-2026-005` | 单缓冲内嵌科学组件（` ```asterlab `）全生命周期、表单稳定与防闪烁拖拽契约 | FS | `Merged on main · L1 Verified` | `[x]` | `8/8` | `[x] / [~]` | `0` | [FS-2026-005-scientific-blocks-lifecycle.md](FS-2026-005-scientific-blocks-lifecycle.md) |
| `FS-2026-006` | 纯 `.md` 全量 Markdown 语法（对标 Obsidian）+ 极简 LaTeX + `<step>` 边界标准记录表 | FS | `Merged on main · L1 Verified` | `[x]` | `8/8` | `[x] / [~]` | `0` | [FS-2026-006-markdown-syntax-and-latex.md](FS-2026-006-markdown-syntax-and-latex.md) |

---

## 2. 科学组件全域（`005A`–`005F`，全覆盖 33 个真实组件）

挂接于父底座 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) 之下，按交互范式拆为 5 大组件族 + 1 份单组件升格（`plate` 孔板设计器）：

| 编号 | 标题 | 类型 | 覆盖组件 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|---|
| `FS-2026-005A` | 计算与配液表单族 | FS | 8 个：`seeding` / `ratio_dilution` / `serial_dilution` / `group_mastermix` / `aliquot_transfer` / `molarity_calc` / `centrifuge_calc` / `reagent_budget` | `L1 & L2 Desktop Verified`（`l2-06` 底部浮动栏微瑕待调） | `[~]` | `8/8` | `[x] / [x]` | `1`（+4 已落地） | [FS-2026-005A-sciblocks-calc-prep.md](FS-2026-005A-sciblocks-calc-prep.md) |
| `FS-2026-005B` | 空间网格与笔刷布局科学组件族 | FS | 7 个：`plate`（详 `005F`）/ `slide_rack` / `gel_lanes` / `wb_membrane_cut` / `cryo_box` / `culture_dish` / `animal_cage` | `L1 Verified · Pending L2 (cryo_box)` | `[~]` | `8/8` | `[x] / [ ]` | `2` | [FS-2026-005B-sciblocks-spatial-grid.md](FS-2026-005B-sciblocks-spatial-grid.md) |
| `FS-2026-005C` | 实验设计与分组矩阵族 | FS | 4 个：`group_table` / `allocation_matrix` / `factorial_matrix` / `randomization_blinding` | `L1 & L2 Desktop Verified`（`l2-04`） | `[~]` | `8/8` | `[x] / [x]` | `1`（+3 已落地） | [FS-2026-005C-sciblocks-design-matrix.md](FS-2026-005C-sciblocks-design-matrix.md) |
| `FS-2026-005D` | 定量曲线、热图与图像族 | FS | 7 个：`plate_heatmap` / `standard_curve` / `dose_response` / `group_compare` / `data_table` / `image_compare` / `quantitative_canvas` | `L1 Verified · Pending L2` | `[~]` | `8/8` | `[x] / [ ]` | `2`（+2 已落地） | [FS-2026-005D-sciblocks-curves-data.md](FS-2026-005D-sciblocks-curves-data.md) |
| `FS-2026-005E` | 流程、热循环与结构图族 | FS | 7 个：`thermocycler` / `workflow_dag` / `qc_gate` / `schedule_calendar` / `proportional_timeline` / `multilayer_stack` / `conceptual_schematic` | `L1 Verified · Pending L2` | `[~]` | `8/8` | `[x] / [ ]` | `1`（+1 已落地） | [FS-2026-005E-sciblocks-workflow-instruments.md](FS-2026-005E-sciblocks-workflow-instruments.md) |
| `FS-2026-005F` | 孔板设计器（单组件升格） | FS | `plate`（6/12/24/48/96/384 孔，多图层笔刷与保护性排布） | `Implemented · L1 & L2 Desktop Verified`（`l2-fix-01`） | `[x]` | `8/8` | `[x] / [x]` | `0`（+4 已落地） | [FS-2026-005F-plate-designer-96well.md](FS-2026-005F-plate-designer-96well.md) |

---

## 3. 域 B · 时间规划与台面执行（`007`–`010`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-007` | 三级主日历（月 / 周 / 日并行泳道、未排期白块拖入与跨天 D0/D3/D7 平移） | FS | `Partially Implemented · L2 Desktop Verified`（`l2-07/l2-10`） | `[~]` | `8/8` | `[x] / [x]` | `1`（+2 已落地） | [FS-2026-007-calendar-three-views.md](FS-2026-007-calendar-three-views.md) |
| `FS-2026-008` | 右侧边栏实时日程（边写边排期、时间轴拖选时间段、双向无损同步 `.md`） | FS | `Partially Implemented (Adaptive 24h & XC-001 Patch L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `3`（+1 已落地） | [FS-2026-008-live-schedule-sidebar.md](FS-2026-008-live-schedule-sidebar.md) |
| `FS-2026-009` | 台面执行（Run）与就地复盘（偏差 Δ、手操/等待计时器、突发加步/跳过与三方状态收敛） | FS | `Partially Implemented (W3 Lifecycle/Ad-hoc/Δt L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [~]` | `3`（+1 已落地） | [FS-2026-009-run-mode-and-review.md](FS-2026-009-run-mode-and-review.md) |
| `FE-2026-010` | 悬浮备料速记本（`Alt+M` 跨视图浮窗、多页记录、Esc 退栈与焦点归位） | FE | `Partially Implemented · L2 Desktop Verified`（`l2-08`） | `[~]` | `8/8` | `[x] / [x]` | `1`（+1 已落地） | [FE-2026-010-floating-prep-pad.md](FE-2026-010-floating-prep-pad.md) |

---

## 4. 域 C · 科研工作区与多格式资产（`011`–`014`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-011` | 主页仪表盘（今日议程、快捷延期、置顶项目与空库冷启动引导） | FS | `Partially Implemented · L2 Desktop Verified`（`l2-01`） | `[~]` | `8/8` | `[x] / [x]` | `2` | [FS-2026-011-home-dashboard.md](FS-2026-011-home-dashboard.md) |
| `FS-2026-012` | 课题优先文件树、自定义可嵌套 `data/` 目录、多标签页与分屏双向同步 | FS | `Partially Implemented (W2 Seal Guard + W3 Nous Handoff L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `4` | [FS-2026-012-filetree-tabs-splitpane.md](FS-2026-012-filetree-tabs-splitpane.md) |
| `FE-2026-013` | 全局科研图库（Gallery）跨课题聚合筛选与灯箱（Lightbox）物理操控契约 | FE | `Partially Implemented (W3 Lightbox 8x Pointer Zoom L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `3`（+1 已落地） | [FE-2026-013-gallery-and-lightbox.md](FE-2026-013-gallery-and-lightbox.md) |
| `FS-2026-014` | CSV / 结构化数据只读预览、大表性能、数值对齐与右键「发给 AsterNous 分析」 | FS | `Partially Implemented (W3 256KB Streaming CSV & Honest TSV L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `2`（+2 已落地） | [FS-2026-014-csv-preview-and-nous-handoff.md](FS-2026-014-csv-preview-and-nous-handoff.md) |

---

## 5. 域 D · 实验室实体资产 LabOps（`015`–`017`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-015` | 试剂库（Pantry）：货架/表格双视图、入库扣减闭环、跨表面告警真源与 `@试剂` 联动 | FS | `Partially Implemented · L2 Desktop Verified`（`l2-11` 空态） | `[~]` | `8/8` | `[x] / [x]` | `2`（+2 已落地） | [FS-2026-015-pantry-reagents.md](FS-2026-015-pantry-reagents.md) |
| `FS-2026-016` | 冻存盒（Cryobox）：9×9 网格存取、空位/占位右键菜单、盒子弹窗与样本批次溯源 | FS | `Partially Implemented (W3 v2 Box Rev/Tombstone L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `4` | [FS-2026-016-cryobox-grid.md](FS-2026-016-cryobox-grid.md) |
| `FS-2026-017` | 动物房（Vivarium）：笼位分组、称重小键盘叠加层与批次/性别/实验记录溯源 | FS | `Partially Implemented · L2 Desktop Verified`（`l2-13` 空态） | `[~]` | `8/8` | `[x] / [x]` | `2` | [FS-2026-017-vivarium-animals.md](FS-2026-017-vivarium-animals.md) |

---

## 6. 域 E · 检索、知识网络与平台壳层（`018`–`023`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-018` | 全局零语法检索（`Ctrl+O`）与命令面板（`Ctrl+P`） | FS | `Implemented · L1 & L2 Desktop Verified`（`l2-02`） | `[x]` | `8/8` | `[x] / [x]` | `0`（+2 已落地） | [FS-2026-018-search-and-command-palette.md](FS-2026-018-search-and-command-palette.md) |
| `FS-2026-019` | 渐进式标签系统（`#tag`）、右抽屉大纲与双链反向链接实时同步 | FS | `Implemented · L1 & L2 Desktop Verified`（`l2-fix-04`） | `[x]` | `8/8` | `[x] / [x]` | `0`（+2 已落地） | [FS-2026-019-tags-outline-backlinks.md](FS-2026-019-tags-outline-backlinks.md) |
| `FS-2026-020` | 第三方插件宿主协议（`AsterPlugin v1`） | FS | `Implemented · L1 & L2 Desktop Verified`（`l2-16`） | `[x]` | `8/8` | `[x] / [x]` | `0`（+2 已落地） | [FS-2026-020-plugin-host-protocol.md](FS-2026-020-plugin-host-protocol.md) |
| `FE-2026-021` | 设置中心与 Tern 风格模型 / 角色管理中心 | FE | `Implemented · L1 & L2 Desktop Verified`（`l2-03`） | `[x]` | `8/8` | `[x] / [x]` | `0`（+2 已落地） | [FE-2026-021-settings-and-model-hub.md](FE-2026-021-settings-and-model-hub.md) |
| `FS-2026-022` | 全端壳层、3.2K 高分屏与移动端 `402×874` 交互、两级克制反馈体系 | FS | `Implemented · L1 Verified · Pending L2`（待物理 3.2K 屏） | `[~]` | `8/8` | `[x] / [ ]` | `0`（+2 已落地） | [FS-2026-022-shell-responsive-feedback.md](FS-2026-022-shell-responsive-feedback.md) |
| `FS-2026-023` | AsterNous 科学智能体界面集成（右抽屉 / 独立 Tab、多会话、`@` 引用与安全审批闭环） | FS | `Implemented · L1 Verified · Pending L2`（待实时截图） | `[~]` | `8/8` | `[x] / [ ]` | `0`（+2 已落地） | [FS-2026-023-asternous-agent-surface.md](FS-2026-023-asternous-agent-surface.md) |

---

## 7. 域 F · 导出归档、模板引导与系统韧性（`024`–`026`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-024` | 科学导出、手稿装配（Manuscript）与可复现归档管线（PDF / DOCX / SVG / PNG / Tidy CSV / XLSX / PZFX / `.asterbundle` / RO-Crate） | FS | `Partially Implemented (W3 RO-Crate Seal, data/ & Frozen PDF L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `5` | [FS-2026-024-export-manuscript-archive.md](FS-2026-024-export-manuscript-archive.md) |
| `FS-2026-025` | Protocol 模板库、自然语言语义路由（ONNX `nlengine`）、交互式实验指引（`labguide`）与工作流树（`workflow` / `workflowtree`） | FS | `Partially Implemented (W3 protocol.go Token/Labels L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [~]` | `4` | [FS-2026-025-protocol-templates-guide-nl.md](FS-2026-025-protocol-templates-guide-nl.md) |
| `FS-2026-026` | 科学相机（`scicamera`）、R2 静态自动更新与启动看门狗（`updater`）、崩溃防护（`crashguard`）、灾备恢复（`recovery`）与内测反馈（`devfeedback`） | FS | `Partially Implemented (W3 Updater Ed25519/CrashGuard/HTTPS L1 Verified) · M2 Pending` | `[~]` | `8/8` | `[x] / [ ]` | `4`（+1 已落地） | [FS-2026-026-scicamera-updater-recovery.md](FS-2026-026-scicamera-updater-recovery.md) |

---

## 8. 横切交叉协议（`XC-2026-001`–`XC-2026-013`）

跨 ≥2 个产品域/表面的共享机制与控制权仲裁唯一权威来源（关联域 RFC 仅引用，不重复定义）：

| 编号 | 标题 | 类型 | 状态 | 核心关联域 | 仍开放决策 | 档案 |
|---|---|---|---|---|---|---|
| `XC-2026-001` | 外部表面写回纯 `.md` 最小字节补丁（Surgical Range Patch）与编辑器光标 / IME / Undo 仲裁契约 | XC | `Implemented · L1 Verified (Pending L2)` | `005` / `005A–F` / `006` / `007`–`010` / `012` / `023` / `025` / `XC-011` | `0`（+2 已落地） | [XC-2026-001-surgical-md-patch-and-undo.md](XC-2026-001-surgical-md-patch-and-undo.md) |
| `XC-2026-002` | 全局多路计时总线与底栏计时坞（Run / `ScientificRun` / `.md` `timer@1` / `BenchTimer` 四源统一收敛） | XC | `Implemented · L1 Verified (Pending L2)` | `005E` / `007` / `009` / `011` / `022` / `025` | `0`（+1 已落地） | [XC-2026-002-global-timer-bus-and-dock.md](XC-2026-002-global-timer-bus-and-dock.md) |
| `XC-2026-003` | LabOps 单一真源持久化、跨表面投影与双端并发合并协议 | XC | `Implemented · L1 Verified (Pending L2)` | `007` / `010` / `011` / `015`–`018` / `XC-006` / `XC-011` | `0`（+2 已落地） | [XC-2026-003-labops-single-truth-sync.md](XC-2026-003-labops-single-truth-sync.md) |
| `XC-2026-004` | 科学文档 `@试剂` / `@cage` 与 `-80°C` 组织管跨实体引用、悬浮预览、就地领用与双向反查协议 | XC | `Implemented · L1 Verified (Pending L2)` | `001` / `004` / `009` / `010` / `015`–`017` / `019` / `025` | `0`（+2 已落地） | [XC-2026-004-inline-entity-refs-traceability.md](XC-2026-004-inline-entity-refs-traceability.md) |
| `XC-2026-005` | 内嵌科学块内部指针手势 vs 外层单缓冲编辑器文本拖选与滚动仲裁协议 | XC | `Implemented · L1 Verified (Pending Mobile L2)` | `002` / `003` / `005` / `005A–F` / `013` / `XC-001` / `XC-010` | `0`（+3 已落地） | [XC-2026-005-inline-block-gesture-arbitration.md](XC-2026-005-inline-block-gesture-arbitration.md) |
| `XC-2026-006` | 纯 `.md` 内嵌科学块（`cryo_box` / `animal_cage` / `reagent_budget` / `schedule_calendar`）与 Vault 全局真源绑定协议 | XC | `Implemented · L1 Verified (Pending L2)` | `005` / `005A–B` / `005E` / `007`–`008` / `015`–`017` / `XC-001`–`004` / `XC-012` | `0`（+2 已落地） | [XC-2026-006-embedded-block-vault-binding.md](XC-2026-006-embedded-block-vault-binding.md) |
| `XC-2026-007` | 结构化可执行科学图块 vs 原生矢量 Mermaid 的功能边界、互转协议与非定量隔离红线 | XC | `Implemented · L1 Verified (Pending L2)` | `003` / `005D` / `005E` / `009` / `024` / `025` / `XC-005` | `0`（+2 已落地） | [XC-2026-007-structured-diagram-vs-mermaid-boundary.md](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) |
| `XC-2026-008` | 全库科研资产路径规范、自定义 `data/` 目录语义、内容哈希归档与引用重写统一协议 | XC | `Partially Implemented (W3 Archive Path & Content Store L1 Verified) · M2 Pending` | `003` / `005D` / `006` / `012`–`014` / `018` / `022`–`024` / `026` / `XC-009` | `3` | [XC-2026-008-asset-path-and-media-archive.md](XC-2026-008-asset-path-and-media-archive.md) |
| `XC-2026-009` | 全表面右键「发给 AsterNous 分析」与 `vault://` 资产移交契约 | XC | `Partially Implemented (W3 Unified Handoff L1 Verified) · M2 Pending` | `001` / `012`–`014` / `021` / `023` / `024` / `XC-008` | `2`（+1 已落地） | [XC-2026-009-send-to-nous-asset-handoff.md](XC-2026-009-send-to-nous-asset-handoff.md) |
| `XC-2026-010` | 全局 `LayerStack` `Esc` 退栈仲裁、跨端快捷键路由与焦点归位协议 | XC | `Implemented · L1 Verified (Pending L2)` | `001` / `004` / `008` / `010` / `013` / `018` / `020`–`023` / `025`–`026` / `XC-005` / `XC-011` | `0`（+2 已落地） | [XC-2026-010-layerstack-hotkeys-focus-protocol.md](XC-2026-010-layerstack-hotkeys-focus-protocol.md) |
| `XC-2026-011` | 跨设备离线同步（局域网 TLS/QR + 云端 Beta）、防篡改拦截与同步冲突解决协议 | XC | `Implemented · L1 Verified (Pending L2)` | `009` / `012` / `015` / `017` / `021`–`022` / `026` / `XC-001` / `XC-003` / `XC-008` / `XC-010` / `XC-012` | `0`（+3 已落地） | [XC-2026-011-offline-sync-and-conflict-resolution.md](XC-2026-011-offline-sync-and-conflict-resolution.md) |
| `XC-2026-012` | 21 CFR Part 11 电子签章、实验封存（Seal）、Ed25519 签名、WORM 审计哈希链与冻结计划快照统一协议 | XC | `Implemented · L1 Verified (OS Keychain Backend Pending)` | `001` / `002` / `005` / `005F` / `006` / `007` / `009` / `012`–`013` / `019` / `021`–`026` / `XC-003` / `XC-006` / `XC-008` / `XC-011` | `0`（+5 已落地） | [XC-2026-012-esign-seal-worm-audit.md](XC-2026-012-esign-seal-worm-audit.md) |
| `XC-2026-013` | 最小完备 Agent Schema 与后端自动接管统一协议（`AsterCore/asterdoc` + `AsterNous`） | XC | `Implemented · L1 Verified (7/7 data_table Schemas)` | `005A` / `023` | `0`（+3 已落地） | [XC-2026-013-minimal-agent-schema-and-backend-inference.md](XC-2026-013-minimal-agent-schema-and-backend-inference.md) |
