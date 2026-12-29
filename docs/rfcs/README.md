# AsterLab 全产品活需求档案库（Living RFC Registry）

本目录是 AsterLab 所有非 trivial 功能、33 个科学组件族与跨表面横切协议的**唯一活需求档案库**。规范、模板与交叉拆分规则见 [`docs/WORKFLOW_AND_RELEASE.md`](../WORKFLOW_AND_RELEASE.md#15-三层嵌套闭环研发模型与需求文档rfc标准模板)（含 §1.5.5 `XC-YYYY-NNN` 交叉功能自动独立拆分规则）。

> **使用纪律**：
> 1. 动代码前先建 RFC（前端/混合必附可交互 Prototype）并完成真源码深度审计；
> 2. 跨 ≥2 个产品域/表面的共享机制或控制权冲突，统一抽离为 `XC-YYYY-NNN` 横切 RFC 并双向互链，**严禁在两份文档内各自重复定义**；
> 3. 开发与测试期间实时打勾更新该 RFC 的 **外环 / 中环 / 内环进度看板**；
> 4. 发版后每次真机发现问题，直接回到原 RFC 底部 **PDCA 进化台账**走完 4 步闭环（修根因 → 扫同类兄弟 → 补回归用例 → 回写规范/Lint）。

---

## 总览统计（2026-12-29 全库盘点）

| 分区 | 编号范围 | 活 RFC 数 | 核心待拍板项数 | 审计状态 |
|---|---|---|---|---|
| **域 A · 编辑器与渲染内核** | `001`–`006` | `6` | `0` | 规格已定稿（含部分模块已落地单测/内核） |
| **科学组件全域（33 组件）** | `005A`–`005F` | `6` | `30` | 全量真源码深审完成 · 待拍板 |
| **域 B · 时间规划与台面执行** | `007`–`010` | `4` | `16` | 全量真源码深审完成 · 待拍板 |
| **域 C · 科研工作区与多格式资产** | `011`–`014` | `4` | `16` | 全量真源码深审完成 · 待拍板 |
| **域 D · 实验室实体资产 LabOps** | `015`–`017` | `3` | `14` | 全量真源码深审完成 · 待拍板 |
| **域 E · 检索、知识网络与平台壳层** | `018`–`023` | `6` | `18` | 全量真源码深审完成 · 待拍板 |
| **横切交叉协议** | `XC-2026-001`–`011` | `11` | `31` | 全量真源码深审完成 · 待拍板 |
| **合计** | — | **`40`** | **`125`** | **0 重复编号 · 0 死链 · 0 残留旧名文件** |

> [!NOTE]
> `docs/rfcs/` 全量链接校验通过（`40` 份活 RFC + `README.md` 共 `41` 个文件）。所有 `XC-2026-001`–`011` 与域 B–E / 科学组件之间已建立核心链接；域 A 早期档案（`001`–`006`）为独立先发 RFC，后续进入代码合入阶段时按需补挂横切回链即可。

---

## 1. 域 A · 编辑器与渲染内核（`001`–`006`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FE-2026-001` | 编辑区极简对象感知右键菜单系统 | FE | `Audited · Prototype Ready` | `[~]` | `7/7` | `[ ] / [ ]` | `0` | [FE-2026-001-editor-context-menu.md](FE-2026-001-editor-context-menu.md) |
| `FS-2026-002` | 增强型原地直编 Markdown（GFM）表格编辑器 | FS | `Audited · Prototype Ready` | `[~]` | `7/7` | `[ ] / [ ]` | `0` | [FS-2026-002-gfm-table-editor.md](FS-2026-002-gfm-table-editor.md) |
| `FS-2026-003` | 纯 Go 原生 GPU 矢量 Mermaid 渲染引擎（`AsterGraph`） | FS | `Audited · Prototype Ready` | `[~]` | `7/7` | `[ ] / [ ]` | `0` | [FS-2026-003-mermaid-native-engine.md](FS-2026-003-mermaid-native-engine.md) |
| `FE-2026-004` | `[[双链]]` `Ctrl/Cmd+Hover` 悬浮页面预览卡片 | FE | `Audited · Prototype Ready` | `[~]` | `7/7` | `[ ] / [ ]` | `0` | [FE-2026-004-wikilink-hover-preview.md](FE-2026-004-wikilink-hover-preview.md) |
| `FS-2026-005` | 单缓冲内嵌科学组件（` ```asterlab `）全生命周期、表单稳定与防闪烁拖拽契约 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `0` | [FS-2026-005-scientific-blocks-lifecycle.md](FS-2026-005-scientific-blocks-lifecycle.md) |
| `FS-2026-006` | 纯 `.md` 全量 Markdown 语法（对标 Obsidian）+ 极简 LaTeX + `<step>` 边界标准记录表 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `0` | [FS-2026-006-markdown-syntax-and-latex.md](FS-2026-006-markdown-syntax-and-latex.md) |

---

## 2. 科学组件全域（`005A`–`005F`，全覆盖 33 个真实组件）

挂接于父底座 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) 之下，按交互范式拆为 5 大组件族 + 1 份单组件升格（`plate` 孔板设计器）：

| 编号 | 标题 | 类型 | 覆盖组件 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|---|
| `FS-2026-005A` | 计算与配液表单族 | FS | 8 个：`seeding` / `ratio_dilution` / `serial_dilution` / `group_mastermix` / `aliquot_transfer` / `molarity_calc` / `centrifuge_calc` / `reagent_budget` | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `5` | [FS-2026-005A-sciblocks-calc-prep.md](FS-2026-005A-sciblocks-calc-prep.md) |
| `FS-2026-005B` | 空间网格与笔刷布局科学组件族 | FS | 7 个：`plate`（详 `005F`）/ `slide_rack` / `gel_lanes` / `wb_membrane_cut` / `cryo_box` / `culture_dish` / `animal_cage` | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-005B-sciblocks-spatial-grid.md](FS-2026-005B-sciblocks-spatial-grid.md) |
| `FS-2026-005C` | 实验设计与分组矩阵族 | FS | 4 个：`group_table` / `allocation_matrix` / `factorial_matrix` / `randomization_blinding` | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `5` | [FS-2026-005C-sciblocks-design-matrix.md](FS-2026-005C-sciblocks-design-matrix.md) |
| `FS-2026-005D` | 定量曲线、热图与图像族 | FS | 7 个：`plate_heatmap` / `standard_curve` / `dose_response` / `group_compare` / `data_table` / `image_compare` / `quantitative_canvas` | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `7` | [FS-2026-005D-sciblocks-curves-data.md](FS-2026-005D-sciblocks-curves-data.md) |
| `FS-2026-005E` | 流程、热循环与结构图族 | FS | 7 个：`thermocycler` / `workflow_dag` / `qc_gate` / `schedule_calendar` / `proportional_timeline` / `multilayer_stack` / `conceptual_schematic` | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `6` | [FS-2026-005E-sciblocks-workflow-instruments.md](FS-2026-005E-sciblocks-workflow-instruments.md) |
| `FS-2026-005F` | 孔板设计器（单组件升格） | FS | `plate`（6/12/24/48/96/384 孔，多图层笔刷与保护性排布） | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-005F-plate-designer-96well.md](FS-2026-005F-plate-designer-96well.md) |

---

## 3. 域 B · 时间规划与台面执行（`007`–`010`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-007` | 三级主日历（月 / 周 / 日并行泳道、未排期白块拖入与跨天 D0/D3/D7 平移） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-007-calendar-three-views.md](FS-2026-007-calendar-three-views.md) |
| `FS-2026-008` | 右侧边栏实时日程（边写边排期、时间轴拖选时间段、双向无损同步 `.md`） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-008-live-schedule-sidebar.md](FS-2026-008-live-schedule-sidebar.md) |
| `FS-2026-009` | 台面执行（Run）与就地复盘（偏差 Δ、手操/等待计时器、突发加步/跳过与三方状态收敛） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-009-run-mode-and-review.md](FS-2026-009-run-mode-and-review.md) |
| `FE-2026-010` | 悬浮备料速记本（`Alt+M` 跨视图浮窗、多页记录、Esc 退栈与焦点归位） | FE | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FE-2026-010-floating-prep-pad.md](FE-2026-010-floating-prep-pad.md) |

---

## 4. 域 C · 科研工作区与多格式资产（`011`–`014`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-011` | 主页仪表盘（今日议程、快捷延期、置顶项目与空库冷启动引导） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-011-home-dashboard.md](FS-2026-011-home-dashboard.md) |
| `FS-2026-012` | 课题优先文件树、自定义可嵌套 `data/` 目录、多标签页与分屏双向同步 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-012-filetree-tabs-splitpane.md](FS-2026-012-filetree-tabs-splitpane.md) |
| `FE-2026-013` | 全局科研图库（Gallery）跨课题聚合筛选与灯箱（Lightbox）物理操控契约 | FE | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FE-2026-013-gallery-and-lightbox.md](FE-2026-013-gallery-and-lightbox.md) |
| `FS-2026-014` | CSV / 结构化数据只读预览、大表性能、数值对齐与右键「发给 AsterNous 分析」 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-014-csv-preview-and-nous-handoff.md](FS-2026-014-csv-preview-and-nous-handoff.md) |

---

## 5. 域 D · 实验室实体资产 LabOps（`015`–`017`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-015` | 试剂库（Pantry）：货架/表格双视图、入库扣减闭环、跨表面告警真源与 `@试剂` 联动 | FS | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `5` | [FS-2026-015-pantry-reagents.md](FS-2026-015-pantry-reagents.md) |
| `FS-2026-016` | 冻存盒（Cryobox）：9×9 网格存取、空位/占位右键菜单、盒子弹窗与样本批次溯源 | FS | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `4` | [FS-2026-016-cryobox-grid.md](FS-2026-016-cryobox-grid.md) |
| `FS-2026-017` | 动物房（Vivarium）：笼位分组、称重小键盘叠加层与批次/性别/实验记录溯源 | FS | `Audited · Needs User Decisions` | `[~]` | `8/8` | `[ ] / [ ]` | `5` | [FS-2026-017-vivarium-animals.md](FS-2026-017-vivarium-animals.md) |

---

## 6. 域 E · 检索、知识网络与平台壳层（`018`–`023`）

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|---|---|
| `FS-2026-018` | 全局零语法检索（`Ctrl+O`）与命令面板（`Ctrl+P`） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-018-search-and-command-palette.md](FS-2026-018-search-and-command-palette.md) |
| `FS-2026-019` | 渐进式标签系统（`#tag`）、右抽屉大纲与双链反向链接实时同步 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-019-tags-outline-backlinks.md](FS-2026-019-tags-outline-backlinks.md) |
| `FS-2026-020` | 第三方插件宿主协议（`AsterPlugin v1`） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-020-plugin-host-protocol.md](FS-2026-020-plugin-host-protocol.md) |
| `FE-2026-021` | 设置中心与 Tern 风格模型 / 角色管理中心 | FE | `Audited · Prototype Ready` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FE-2026-021-settings-and-model-hub.md](FE-2026-021-settings-and-model-hub.md) |
| `FS-2026-022` | 全端壳层、3.2K 高分屏与移动端 `402×874` 交互、两级克制反馈体系 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-022-shell-responsive-feedback.md](FS-2026-022-shell-responsive-feedback.md) |
| `FS-2026-023` | AsterNous 科学智能体界面集成（右抽屉 / 独立 Tab、多会话、`@` 引用与安全审批闭环） | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | `3` | [FS-2026-023-asternous-agent-surface.md](FS-2026-023-asternous-agent-surface.md) |

---

## 7. 横切交叉协议（`XC-2026-001`–`XC-2026-011`）

跨 ≥2 个产品域/表面的共享机制与控制权仲裁唯一权威来源（关联域 RFC 仅引用，不重复定义）：

| 编号 | 标题 | 类型 | 状态 | 核心关联域 | 待拍板 | 档案 |
|---|---|---|---|---|---|---|
| `XC-2026-001` | 外部表面写回纯 `.md` 最小字节补丁（Surgical Range Patch）与编辑器光标 / IME / Undo 仲裁契约 | XC | `Audited · Ready for Review` | `005` / `005A–F` / `007`–`010` / `012` / `023` | `2` | [XC-2026-001-surgical-md-patch-and-undo.md](XC-2026-001-surgical-md-patch-and-undo.md) |
| `XC-2026-002` | 全局多路计时总线与底栏计时坞（Run / `.md` `timer@1` / 独立 `BenchTimer` 三源统一收敛） | XC | `Audited · Ready for Review` | `005E` / `007` / `009` / `011` / `022` | `2` | [XC-2026-002-global-timer-bus-and-dock.md](XC-2026-002-global-timer-bus-and-dock.md) |
| `XC-2026-003` | LabOps 单一真源持久化、跨表面投影与双端并发合并协议 | XC | `Audited · Needs User Decisions` | `007` / `010` / `011` / `015`–`018` / `XC-006` | `3` | [XC-2026-003-labops-single-truth-sync.md](XC-2026-003-labops-single-truth-sync.md) |
| `XC-2026-004` | 科学文档 `@试剂` / `@cage` 与 `-80°C` 组织管跨实体引用、悬浮预览、就地领用与双向反查协议 | XC | `Audited · Needs User Decisions` | `001` / `004` / `009` / `010` / `015`–`017` / `019` | `2` | [XC-2026-004-inline-entity-refs-traceability.md](XC-2026-004-inline-entity-refs-traceability.md) |
| `XC-2026-005` | 内嵌科学块内部指针手势 vs 外层单缓冲编辑器文本拖选与滚动仲裁协议 | XC | `Audited · Needs User Decisions` | `002` / `003` / `005` / `005A–F` / `013` / `XC-010` | `3` | [XC-2026-005-inline-block-gesture-arbitration.md](XC-2026-005-inline-block-gesture-arbitration.md) |
| `XC-2026-006` | 纯 `.md` 内嵌科学块（`cryo_box` / `animal_cage` / `reagent_budget` / `schedule_calendar`）与 Vault 全局真源绑定协议 | XC | `Audited · Needs User Decisions` | `005A–B` / `005E` / `007`–`008` / `015`–`017` / `XC-001`–`004` | `4` | [XC-2026-006-embedded-block-vault-binding.md](XC-2026-006-embedded-block-vault-binding.md) |
| `XC-2026-007` | 结构化可执行科学图块 vs 原生矢量 Mermaid 的功能边界、互转协议与非定量隔离红线 | XC | `Audited · Needs User Decisions` | `003` / `005D` / `005E` / `009` / `XC-005` | `4` | [XC-2026-007-structured-diagram-vs-mermaid-boundary.md](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) |
| `XC-2026-008` | 全库科研资产路径规范、自定义 `data/` 目录语义、内容哈希归档与引用重写统一协议 | XC | `Audited · Ready for Review` | `005D` / `006` / `012`–`014` / `018` / `022`–`023` / `XC-009` | `3` | [XC-2026-008-asset-path-and-media-archive.md](XC-2026-008-asset-path-and-media-archive.md) |
| `XC-2026-009` | 全表面右键「发给 AsterNous 分析」与 `vault://` 资产移交契约 | XC | `Audited · Ready for Review` | `001` / `012`–`014` / `021` / `023` / `XC-008` | `3` | [XC-2026-009-send-to-nous-asset-handoff.md](XC-2026-009-send-to-nous-asset-handoff.md) |
| `XC-2026-010` | 全局 `LayerStack` `Esc` 退栈仲裁、跨端快捷键路由与焦点归位协议 | XC | `Audited · Ready for Review` | `001` / `004` / `008` / `010` / `013` / `018` / `020`–`023` / `XC-011` | `2` | [XC-2026-010-layerstack-hotkeys-focus-protocol.md](XC-2026-010-layerstack-hotkeys-focus-protocol.md) |
| `XC-2026-011` | 跨设备离线同步（局域网 TLS/QR + 云端 Beta）、防篡改拦截与同步冲突解决协议 | XC | `Audited · Ready for Review` | `009` / `012` / `015` / `017` / `021`–`022` / `XC-003` / `XC-008` / `XC-010` | `3` | [XC-2026-011-offline-sync-and-conflict-resolution.md](XC-2026-011-offline-sync-and-conflict-resolution.md) |
