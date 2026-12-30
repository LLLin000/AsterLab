# AsterLab 决策总图与拍板路线图（Decisions Roadmap）

> **统计基线（2026-12-30 Wave 0–3 同步实算）**：全库 **`44`** 份活 RFC（域 A `001`–`006` 已合并 `main` 且 L1 绿灯，`0` 项开放决策；其余 `38` 份原共 `144` 项决策中，**`35` 项已按推荐默认方案在 Wave 0–3 落地并通过 L1 验证**，**`109` 项仍开放待 M2 / 后续拍板**）。返回总索引见 [`README.md`](README.md)。

---

## 1. 跨 RFC 依赖波次总图（Wave 0 → Wave 3）

```mermaid
flowchart LR
  subgraph M["已合入主干 (Merged · L1 Verified)"]
    A0["域 A: 001-006 (编辑器/GFM/Mermaid/双链/科学块/LaTeX)"]
  end

  subgraph W0["Wave 0 · 基础横切协议 (XC-001..012)"]
    XC1["XC-001 外科补丁/Undo"]
    XC2["XC-002 全局计时总线"]
    XC3["XC-003 LabOps 单真源"]
    XC4["XC-004 @实体引用反查"]
    XC5["XC-005 指针手势仲裁"]
    XC6["XC-006 内嵌块 Vault 绑定"]
    XC7["XC-007 图块 vs Mermaid"]
    XC8["XC-008 资产路径与归档"]
    XC9["XC-009 发给 AsterNous"]
    XC10["XC-010 LayerStack/快捷键"]
    XC11["XC-011 离线同步/冲突"]
    XC12["XC-012 电子签章/Seal/WORM"]
  end

  subgraph W1["Wave 1 · 科学组件全域 (P0)"]
    S5F["005F 孔板设计器 (96/384)"]
    S5A["005A 计算配液 (8 组件)"]
    S5B["005B 空间网格 (7 组件)"]
    S5C["005C 实验设计 (4 组件)"]
    S5D["005D 定量曲线 (7 组件)"]
    S5E["005E 流程热循环 (7 组件)"]
  end

  subgraph W2["Wave 2 · 时间规划与台面执行"]
    B7["007 三级主日历"]
    B8["008 实时日程侧栏"]
    B9["009 台面执行 Run/复盘"]
    B10["010 悬浮备料速记本"]
  end

  subgraph W3["Wave 3 · LabOps / 工作区 / 同步 / 导出 / 封存"]
    D15["015-017 LabOps (试剂/冻存/动物)"]
    C11["011-014 主页/文件树/图库/CSV"]
    E18["018-023 检索/标签/插件/设置/壳层/Nous"]
    F24["024 导出/手稿/RO-Crate"]
    F25["025 模板/NL/指引/流程树"]
    F26["026 相机/更新/崩溃/灾备"]
  end

  A0 --> W0
  XC1 --> S5A & S5B & S5C & S5D & S5E & B8 & B9 & XC11
  XC5 --> S5F & S5B & S5D & S5E & C11
  XC6 --> S5A & S5B & S5E & D15
  XC7 --> S5E & F24 & F25
  XC2 --> B7 & B9 & S5E & F25
  XC10 --> B7 & B8 & B10 & C11 & E18 & XC11
  XC3 --> D15 & C11 & XC11
  XC4 --> D15 & B9 & B10 & E18
  XC8 --> C11 & F24 & F26 & XC9
  XC9 --> C11 & E18 & F24
  XC11 --> D15 & C11 & F26
  XC12 --> S5F & B9 & C11 & E18 & F24 & F26
  S5F --> B9 & F24
  S5E --> B9 & F25
```

---

## 2. Top 18 最高杠杆跨 RFC 决策（一页速拍表）

> **用法**：若您同意默认推荐项，只需回复「**Top 18 全部按推荐**」即可一次解锁全仓绝大多数下游 RFC；若需调整某项，仅列出编号与选项即可。

| # | 决策 ID | 所属 RFC | 核心议题 | 推荐方案（Default） | 解锁的下游 RFC | 拍板 |
|---|---|---|---|---|---|---|
| 1 | `XC-2026-001:D1` | [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) | 外部表面写回纯 `.md` 补丁是否合并进活跃编辑器同一条 `Ctrl+Z` 时间线？ | 统一事务 Undo 时间线（`EndGroup` → `Transact` → `NameStep` → `Edit`/`EditRemote`） | `005A–F`, `007`, `008`, `009`, `010`, `012`, `023`, `025`, `XC-011` | `[x]` W0 |
| 2 | `XC-2026-003:D-XC03-1` | [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) | 多表面试剂告警口径（同时临期且低库存时如何计数与分组）？ | 唯一 `reagent.EvaluateHealth` 产出 4 独立布尔 + 1 主状态（列表去重附次标） | `011`, `015`, `016`, `017`, `XC-006`, `XC-011` | `[x]` W3 |
| 3 | `XC-2026-005:D-XC005-2` | [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) | 内嵌科学块边缘空白拖选 vs 内部控件拖拽的主权分界？ | Origin-Wins Lease：按 `PointerPress` 落点锁定主权，期间零高度突变 | `002`, `003`, `005`, `005A–F`, `013`, `XC-010` | `[x]` W0 |
| 4 | `XC-2026-006:D-XC006-1` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | 文档内嵌 `cryo_box` / `animal_cage` / `reagent_budget` 与 Vault 实体的权威主权？ | Vault LabOps 为实时态唯一真源，`.md` 存绑定引用 + 只读降级快照 | `005A`, `005B`, `005E`, `015`–`017`, `XC-003` | `[ ]` W3 |
| 5 | `XC-2026-006:D-XC006-2` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | 执行完成 / 签章封存后，绑定块如何对待后续库存/盒位变动？ | 自动固化为「历史快照（Frozen Snapshot）」，支持一键对比当前态 | `005A`, `009`, `015`–`017`, `024`, `XC-012` | `[ ]` W3 |
| 6 | `XC-2026-010:D-XC10-1` | [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) | 同一帧内 `Esc` 退栈的严格分层顺序？ | 固化 10 级权威 `LayerStack` 退栈表（IME → 录制/拖拽 → 菜单/悬浮卡 → 速记本 → 模态 → 灯箱 → 面板 → 编辑器） | `001`, `004`, `008`, `010`, `013`, `018`, `020`–`023`, `025`, `026`, `XC-011` | `[x]` W0 |
| 7 | `XC-2026-011:D-XC11-1` | [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 同步冲突点击「稍后处理」后的常驻克制入口？ | 严禁文件树贴红标；仅底部状态栏/移动顶栏中性胶囊 `同步冲突 (N)` | `009`, `012`, `015`, `017`, `021`, `022`, `026` | `[x]` W2 |
| 8 | `XC-2026-012:D-XC12-1` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | Ed25519 签署私钥如何安全托管且绝不同步？ | OS 钥匙串优先 + Argon2id 加密信封兜底，绝对禁止私钥进同步/默认备份 | `009`, `021`, `024`, `026`, `XC-011` | `[ ]` W2.5 |
| 9 | `XC-2026-012:D-XC12-3` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 已封存实验被重命名、移动或删除时的仲裁规则？ | 原地硬禁止，统一走 `VaultTrustGuard.CanMutate`，仅允许「创建修订版副本」 | `005F`, `009`, `012`, `019`, `024`, `026` | `[x]` W2 |
| 10 | `XC-2026-002:D1` | [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) | 底栏多路计时坞同时运行 `≥ 3` 路计时器时如何收纳？ | 主位显示最紧急 1 路（`tnum` 倒计时/超时 `+mm:ss`）+ 右侧 `+N` 磨砂展开浮层 | `005E`, `007`, `009`, `011`, `022`, `025` | `[ ]` W2.5* |
| 11 | `XC-2026-004:D-XC04-1` | [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md) | 正文 `@试剂` 悬浮卡是否开放「快捷领用」按钮？ | 开放 1 键 `快速领用`（优先建议同行稀释实耗量）+ 5 秒撤销轻提示 | `001`, `004`, `009`, `010`, `015`–`017`, `019` | `[ ]` W3 |
| 12 | `XC-2026-007:D-XC07-1` | [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | `workflow_dag` / `qc_gate` 拓扑画布是否复用 `AsterCore/mermaid` 布局内核？ | 共享无头 `AsterCore/mermaid` Sugiyama 内核（纯 `.md` YAML 仍为唯一事实源） | `003`, `005D`, `005E`, `009`, `024`, `025` | `[ ]` W2.5 |
| 13 | `XC-2026-008:D-XC08-2` | [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md) | 三类资产落盘策略分工（零重复复制原则）？ | 用户 `data/` 原位引用 + 外部拖入/粘贴走 `./assets/blobs/<sha256>` + 相机存 `<dataDir>/captures/` | `005D`, `006`, `012`–`014`, `018`, `024`, `026`, `XC-009` | `[ ]` W3 |
| 14 | `FS-2026-005F:D-005F-1` | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | 三套孔板 UI 栈（`uikit/plate` / `vizui/plate_designer` / `MatrixBrush`）如何收敛？ | 统一收敛至 `AsterCore/vizui/plate` 单一权威组件，双端与 AsterNous 复用 | `005B`, `005D`, `009`, `023`, `024` | `[ ]` W2.5 |
| 15 | `FS-2026-007:D1` | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) | 周/日视图空白时间轴「拖拽框选时间段」要不要做？松手落点？ | 要做（15min 磁吸、`<12px` 防误触），松手弹 3 出口锚定卡，严禁自动建垃圾文件 | `008`, `011`, `XC-001`, `XC-010` | `[x]` W2 |
| 16 | `FS-2026-009:D1` | [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | 文档顶栏模式：收敛为 `设计 ↔ 执行` 两态还是保留三态？ | 严格收敛 `设计 ↔ 执行` 两态（`Ctrl+E`），复盘作为执行态内子切换 | `005A–F`, `010`, `022`, `XC-002`, `XC-012` | `[ ]` W2.5 |
| 17 | `FS-2026-024:D-024-3` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | `.asterbundle` 与 `RO-Crate 1.1` 是否统一为双清单 ZIP？ | 统一为流式双清单 ZIP（`manifest.json` + `ro-crate-metadata.json` + 可选 `.seal.json`） | `005F`, `009`, `014`, `025`, `026`, `XC-008`, `XC-012` | `[ ]` W3 |
| 18 | `FS-2026-025:D-025-1` | [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) | 三套工作流模型（`workflow` / `workflowtree` / `workflow_dag`）的单一真源？ | 以 `AsterCore/asterdoc/workflow_dag` + `<step>` 为持久化唯一真源 | `005E`, `009`, `023`, `024`, `XC-007` | `[ ]` W3 |

> \*`#4/#5 XC-2026-006:D-XC006-1/2` 在 Wave 3 已完成 `reagent_budget` 实时查询与冻结 `snapshot_at` 绑定，`#10 XC-2026-002:D1` 在 Wave 2 已修复桌面/移动底栏显示，`#13 XC-2026-008:D-XC08-2` 已完成 `internal/assets/archive.go` 归一化与内容寻址存储，`#17 FS-2026-024:D-024-3` 已完成 RO-Crate `.seal.json` + 自定义 `data/` 打包与私钥黑名单；但上述 5 项均尚余子域收敛（如 `cryo_box`/`animal_cage` 绑定、`GlobalTimerBus`、流式双清单 ZIP 等），故诚实保持 `[ ]`。Top 18 合计：**`7` 项已落地（`[x]`）· `11` 项待 M2 / 后续收口（`[ ]`）**。

---

## 3. 关联可交互原型（HTML Prototypes · 离线自包含）

- 统一总览入口：[`prototypes/index.html`](prototypes/index.html)
- 配合 Wave 2 `007`/`008`：[`prototypes/proto-calendar-drag-schedule.html`](prototypes/proto-calendar-drag-schedule.html)
- 配合 Wave 1 `005F`/`XC-005`：[`prototypes/proto-plate-384-and-brush.html`](prototypes/proto-plate-384-and-brush.html)
- 配合 Wave 1 `005A`：[`prototypes/proto-sciblocks-calc-forms.html`](prototypes/proto-sciblocks-calc-forms.html)
- 配合 Wave 0 `XC-011`/`XC-010`：[`prototypes/proto-sync-conflict-diff.html`](prototypes/proto-sync-conflict-diff.html)

---

## 4. 全量决策分组索引（44 份 RFC · 基线共 144 项：35 已落地 / 109 开放）

> **说明**：域 A（[`FE-2026-001`](FE-2026-001-editor-context-menu.md)–[`FS-2026-006`](FS-2026-006-markdown-syntax-and-latex.md)）已合并至 `main` 且 L1 验证通过，开放决策数为 **`0`**（仅保留本地 Windows 3.2K 真机 L2 视觉签收项）。下列分组索引保留基线 `144` 项完整 ID，其中已在 Wave 0–3 按推荐落地的 **`35`** 项对应见 §5 计数校验与各源 RFC 状态看板（Wave 2.5/3 新增 `12` 项：`XC-003:D-XC03-1`、`XC-009:D-XC09-1`、`XC-012:D-XC12-5`、`005F:D-005F-2`、`009:D3`、`010:D1`、`013:D-013-2`、`014:D1/D3`、`015:D-015-1/2`、`026:D-026-1`）。

### Wave 0 · 基础横切协议（Foundation XC，解锁全域）（12 份 RFC · 36 项）

建议最先一次性拍板。全部 12 份横切协议定义跨表面控制权与单一真源，是后续所有域 RFC 的硬前置。

| 决策 ID | 所属 RFC | 问题摘要 | 推荐方案（节选） |
|---|---|---|---|
| `XC-001:D1` | [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) | Undo 栈仲裁：外部表面补丁是否合并进活跃编辑器的同一条 `Ctrl+Z` 时间线？ | 推荐方案（统一事务 Undo 时间线）：当目标 `.md` 正挂载于活跃编辑器 `editor.Buffer` 时，用户发起的外部表面意图（日历拖拽、右侧实时日程改时长、备料速记本转存）通过… |
| `XC-001:D2` | [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) | 当 `BaseSHA256` 校验不匹配（例如用户在 IME 落字瞬间刚好改到同一行 `<step>`）时如何仲裁？ | 推荐方案（先语义重算，再降级提示，绝不静默丢弃或硬覆写）：结构化意图（`StepTagAttrPatch`、`ScheduleFrontmatterPatch`）在 `CompositionEnd` 后基于最新文档… |
| `XC-002:D1` | [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) | 底栏多路计时坞（桌面 `24px` / 手机 `28px`）同时运行 `≥ 3` 路计时器时如何收纳？ | 推荐方案：底栏主位永远显示剩余时间最短（或已超时最高优）的 1 路活跃计时器（含状态点 + 简称 + `tnum` 倒计时/超时 `+03:12`），右侧紧跟 `+N` 胶囊；点击 `+N` 向上展开克制磨砂浮层列… |
| `XC-002:D2` | [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) | 计时器到点（00:00）提醒策略 | 推荐方案：到点自动切为正计时超时模式（`+00:01` 琥珀色），推送 1 条右上角半透明轻提示（附「前往该步骤 / 完成计时」轻动作）+ 可选系统轻提示音（设置页可静音，移动端配… |
| `D-XC03-1` | [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) | 多表面告警口径统一（关联 `FS-2026-015` D-015-1/2） | A（推荐）· 唯一 `reagent.EvaluateHealth` 产出 4 独立布尔 + 1 主状态：所有表面（货架/表格/右抽屉/首页）共享 `QuickPantryItem` 独立布尔字段；统计数按维度如实… |
| `D-XC03-2` | [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) | 文档内嵌 `cryo_box` / `animal_cage` / `reagent_budget` 科学块与 LabOps 实体库的写权限边界 | A（推荐）· 单向投影 + 显式动作写回：文档内的 ` ```asterlab ` 块保存「实验当下设计快照」，不随库存实时变动而偷偷篡改历史 `.md… |
| `D-XC03-3` | [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) | LabOps 全局单步 Undo 统一窗口与语义 | A（推荐）· 全部写入操作统一 5 秒右上角 `撤销` Toast：扣减（追加 `kind:"undo"` 冲销流水，引用 `reversesTxId`）、孔位移动/互换/取出、删试剂/删盒/删笼、称重保存、终末取… |
| `D-XC04-1` | [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md) | 在文档正文 `@试剂` 悬浮卡中是否开放「快捷领用」按钮？ | A（推荐）· 开放 1 键「快捷领用」+ 5s Undo（仅非只读或 Run 态可见）：悬停卡底部并排展示 `快速领用 1 <单位>` 与 `储藏室定位`（若文档内同行含 `1:1000 5 mL` 稀释量则优先建… |
| `D-XC04-2` | [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md) | 当试剂 `LabelCode` 或动物 `CageCode` 被重命名时，是否自动重写引用它的 `.md` 文档？ | A（推荐）· 优先按不可变内部 `ID` 绑定 + 重命名提示可选批量更新文本：`VaultIndex` 支持按 `LabelCode`/`Name`/`CageCode` 匹配；重命名 `CageCode`/… |
| `D-XC005-1` | [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) | 移动端（`402×874`）内嵌画布/网格的默认单指手势主权 | A（推荐）· 内嵌卡片默认只读预览/点击展开全屏 Sheet（单指恒归文档滚屏），全屏 Sheet 内启用 `点选  /  笔刷  /  行列` 触控模式：文档流单指滑屏 100% 顺滑零误改；展开全屏 Sheet… |
| `D-XC005-2` | [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) | 桌面端从内嵌科学块「边缘外侧空白」拖选 vs「内部交互控件」拖拽的分界 | A（推荐）· 严格按 `PointerPress` 落点判定主权（Origin-Wins Lease）：① 落点在块外正文或卡片空白留白区 → `OwnerOuterTextDrag`，结束前屏蔽一切块内… |
| `D-XC005-3` | [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) | 桌面端内嵌画布滚轮缩放的修饰键策略 | A（推荐）· 裸滚轮永远滚文档，`Ctrl/Cmd + 滚轮` 或点击「放大」进模态灯箱才缩放：保证阅读长实验记录绝不被画布吞掉滚轮。 B · 点击聚焦画布后裸滚轮直接缩放。 |
| `D-XC006-1` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | LabOps 实体（`cryo_box` / `animal_cage` / `reagent_budget`）的权威主权归属 | A（推荐）· Vault LabOps 为实时态唯一主权真源，`.md` 内嵌块存「绑定引用 + 只读降级快照」：① 未绑定可独立作本地规划块；② 已绑定在设计态通过 `VaultBindingProvider`… |
| `D-XC006-2` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | 文档进入「执行完成 / 电子签章封存（Sealed）」后，绑定块如何对待后续全局库存/盒位变化？ | A（推荐）· 自动固化为「历史快照（Frozen Snapshot）」并可一键对比当前态：实验开始执行（或 `XC-2026-012` 封存）瞬间，将实时余量/批号/盒位/动物状态固化进 `.md` 块快照并标记… |
| `D-XC006-3` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | `schedule_calendar` 块与正文 `<step>` / 主日历的权威主权与双向写回 | A（推荐）· `.md` 为唯一真源，双向外科补丁（`XC-2026-001`）：主日历拖拽投影事件时通过 `SourceBlockID + EventID` 调 `ShiftEventDay`/更新… |
| `D-XC006-4` | [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | 当 `.md` 绑定的 Vault 实体已被删除或跨设备尚未同步到本机时，如何表现？ | A（推荐）· 克制降级展示本地快照 + 行内「实体未在本库找到」徽标 + 一键重绑：绝不报错白屏或清空快照，展示保留的降级快照并在标题右侧标「离线快照 · 未连接本库」，提供「重新关联储藏室 / 脱离绑定转为本地表… |
| `D-XC07-1` | [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | `workflow_dag` / `qc_gate` 的 2D 拓扑画布是否复用 `AsterCore/mermaid` 的 Sugiyama 布局求解器？ | A（推荐）· 共享底层 `AsterCore/mermaid` 布局内核（导出 `SceneGraph` 供 `vizui` 渲染）：`workflow_dag` 与 `qc_gate` 仍以结构化纯 `.md`… |
| `D-XC07-2` | [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | 是否支持从 ` `mermaid ```` (`flowchart`) 一键「升格（Promote）」为可执行 `workflow_dag` / `qc_gate`？ | A（推荐）· 支持「显式预览升格」（零静默猜测）：在标准 Mermaid `flowchart` 右键菜单提供 `转为可执行流程拓扑 (DAG)…`；解析节点与有向边后弹出克制预览确认面板——对所有 Mermaid… |
| `D-XC07-3` | [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | `conceptual_schematic` 导出 PDF / 论文附图时，非定量印记如何处理？ | A（推荐）· 编辑器内永久不可关闭；导出时默认保留于图注与 SVG `<metadata>`，允许用户显式勾选「出版洁净图面（仅移至图注，保留 `<metadata>` 溯源）」：既防科研工作区误读为定量证据，又不… |
| `D-XC07-4` | [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | `AsterNous` 聊天回复 vs 写入实验 `.md` 笔记时的默认制图策略 | A（推荐）· 按载体与可执行性分流：① 聊天临时解释概念/论文机理/软件架构 → 优先 ` `mermaid `（快速矢量、零污染库）或安全` `svg`；② 写入实验 `.md` 且涉及真实分支操作/质控止损/层… |
| `D-XC08-1` | [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md) | 全局图库扫描范围：严格「全 Vault 非隐藏目录全部图片」，还是仅限 `assets/` + `<project>/<dataDir>/`？ | 推荐方案（全 Vault 递归聚合全部非隐藏图片 + 智能标注归属课题与子目录）： |
| `D-XC08-2` | [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md) | 三种资产落盘策略的明确分工（零重复复制原则） | 推荐方案（原位优先 + 内容寻址不可变归档）： |
| `D-XC08-3` | [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md) | 磁盘已删除文件的孤儿 `gallery_meta.json` 条目如何处理？ | 推荐方案（扫描时静默跳过不渲染幽灵卡，保留 30 天墓碑供从回收站还原后自动恢复标注，超期自动惰性清理）：绝不在图库里展示无图空白卡片，且用户误删后从 `.asterlab/trash/` 还原图片时标注/用途/连… |
| `D-XC09-1` | [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) | 从全屏灯箱触发「发给 AsterNous 分析」时的窗口编排 | 推荐方案（平滑收起全屏灯箱 → 附带 `vault://` 芯片打开右侧 AsterNous 抽屉并聚焦输入框）：桌面端打开右抽屉后图库 Tab 仍在左侧可见，用户可随时再点图；移动端自动关闭灯箱并平滑上拉… |
| `D-XC09-2` | [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) | 右键课题文件夹 / `data/` 目录触发「发给 AsterNous 分析」时如何序列化负载？ | 推荐方案（目录级 `vault://<dir>/` 芯片 + 自动附带目录结构摘要配额）： |
| `D-XC09-3` | [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) | 分析只读 CSV / 图片后，用户点击 AI 回复的「写入笔记」时的目标选择 | 推荐方案（绝不静默改写 CSV，弹出 1 步轻量目标选择 Popover）： |
| `D-XC10-1` | [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) | 同一帧内 `Esc` 退栈的严格分层顺序（由顶到底，每次 `Esc` 只退 1 层） | (Recommended) 固化 10 级权威退栈优先级（见 §1.2 表）：IME → 快捷键录制/拖拽取消 → 右键/悬浮卡/补全 → 备料速记本 → 阻塞模态与嵌套子层 → 媒体/SVG 灯箱 → 面板子视图… |
| `D-XC10-2` | [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) | 弹窗关闭后的焦点归位机制 | (Recommended) 在 `LayerStack` 引入 焦点保存栈（Focus Restoration Stack）：每层从关闭切至打开时捕获当前活跃 `ui.Element` 与编辑器… |
| `D-XC11-1` | [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 冲突被「稍后处理」后的常驻克制入口 | (Recommended) 严禁在文件树贴红标；仅在桌面底部状态栏左侧与移动端顶栏微胶囊展示中性单行按钮 `同步冲突 (N)`（无刺眼红底横幅），点击直接呼出冲突解决面板。 |
| `D-XC11-2` | [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 冲突卡片预览区展示内容 | (Recommended) 展示「修改时间（本地时区）+ 设备名 + 文件大小 + 首个差异块上下文摘录（自动定位到本机与对端第一处不同内容并标出行号，限 8 行）」，同时提供「查看完整差异」轻展开。 |
| `D-XC11-3` | [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 「采用本机 / 采用对端」覆盖另一方版本时是否留安全后悔药 | (Recommended) 覆盖前一律先将落败版本归档一份带时间戳快照至 `.asterlab/history/conflict-backup/`（受回收策略管理，不污染用户文件树与同步清单），并在轻提示中明确告知… |
| `D-XC12-1` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | Ed25519 签署私钥如何安全托管，同时兼容纯离线跨平台？ | 推荐方案（OS 钥匙串优先 + Argon2id 加密信封兜底，绝对禁止同步私钥）：桌面端优先存入系统钥匙串（Windows DPAPI / Credential Manager、macOS Keychain、Li… |
| `D-XC12-2` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 审计日志写入失败时，封存/建钥/关键记录动作是否硬阻断（Fail-Closed）？ | 推荐方案（硬阻断 Fail-Closed + 统一写入分片账本）：废除 `EnsureSigningKey`（`seal.go:200`）写旧版 `audit_log.jsonl` 的路径，全量新事件统一写入… |
| `D-XC12-3` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 已封存实验被重命名、移动或删除时的仲裁规则？ | 推荐方案（原地禁止重命名/移动/删入回收站，仅允许「基于此创建修订版副本」）：在 `file_tree.go`、`recovery/trash.go` 与 `vault_host.go` 全部接入统一… |
| `D-XC12-4` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 是否支持「作者 + PI 复核」追加式多签章链？ | 推荐方案（向后兼容的追加签名数组 `signatures[]` · 升 `SealSchemaVersion = 2`）：单次封存仍兼容解析 `schemaVersion: 1` 的单签记录；`v2` 支持在不修改… |
| `D-XC12-5` | [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 跨语言/长期归档签名载荷是否切换至 RFC 8785 (JCS) 规范化 JSON？ | 推荐方案（新签 `v2` 采用 JCS 规范化，旧签 `v1` 保留 Go `json.Marshal` 兼容验签）：按 `schemaVersion` 分支验签，零破坏升级；并在 `.seal.json` 内显式… |

### Wave 1 · 科学组件全域（SciBlocks 33 组件 · P0）（6 份 RFC · 30 项）

依赖 Wave 0 的 `XC-001`（外科补丁）、`XC-005`（手势仲裁）、`XC-006`（Vault 绑定）与 `XC-007`（图块边界）。

| 决策 ID | 所属 RFC | 问题摘要 | 推荐方案（节选） |
|---|---|---|---|
| `D-005F-1` | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | 三套孔板 UI 栈（`uikit/plate` vs `vizui/plate_designer` vs `MatrixBrush`）如何收敛？ | A（推荐）· 以 `AsterCore/vizui/plate` 为唯一权威引擎吸收 `uikit/plate` 全部生产能力 + 原生内嵌 `MatrixBrush` 梯度图层：分阶段沉降收敛（供… |
| `D-005F-2` | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | 96 孔板「缩容改规格」（如 96 → 24 孔）或「已有读数重排」时的防呆策略 | A（推荐）· 检测受影响孔位后克制中性确认框 + 可选「仅重排未锁定空孔 / 保留原板另建新板」：调用 `PlateHasRecordedData` 与越界检查，若存在已有读数或将被裁剪的已分配孔，弹出克制中性模态… |
| `D-005F-3` | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | 384 孔板（16×24）在内嵌文档流中的默认视觉密度 | A（推荐）· 内嵌态默认展示「高密度微缩热色矩阵卡 + 统计胶囊 + 一键放大精编」：384 孔在 720px 文档列宽下每孔仅 `22px`；内嵌态展示清晰 16×24 几何点阵与图例（悬停看详情、点击整行/整列… |
| `D-005F-4` | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | `edge_pbs` 外圈 PBS 护城河的默认开关与统计展示 | A（推荐）· 96 孔板新建默认关闭外圈 PBS（仅在用户右键/按钮或语义明确要求时开启），开启后顶栏独立计数 `含样本 X · 空白对照 Y · 外圈 PBS Z`：三类孔位用三种明确几何语言区分（实心色点 =… |
| `D-005A-1` | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | 微体积移液警报阈值（`MinPipetteWarnUL`）是否在全族统一口径？ | A（推荐）· 分档统一默认 + 可选自定义：全族统一默认 `1.0 µL` 警报阈值（覆盖通用 P2/P10 移液器最低可靠下限，同时保留卡片内 `inputs.min_pipette_warn_ul` 可选覆写：… |
| `D-005A-2` | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | `centrifuge_calc` 超出转子上限（`MaxRotorRPM` / `MaxRotorRCF`）时，是否硬阻断 Run 态启动？ | A（推荐）· 设计态醒目警示 + Run 态预检硬阻断（支持显式更换转子/调整上限）：设计态仍允许展示换算结果以便用户直观看到超出多少（同时展示危险态进度条与中文警示），但进入 Run 态（… |
| `D-005A-3` | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | `group_mastermix` 历史旧格式（`ratio`/`volume_per_unit`）与 Wave 4 顺序配方格式如何收敛？ | A（推荐）· 单一引擎收敛 + 无损读取旧文档：① 所有新建/场景切换生成的 `group_mastermix` 统一采用 Wave 4 结构化配方（保留 `step_order`、`comp_mode`、… |
| `D-005A-4` | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | `serial_dilution` 溶剂（DMSO）携带计算是否显式新增可选 `stock_conc` 字段？ | A（推荐）· 新增可选 `stock_conc`（母液原浓度）+ 显式按需展开「溶剂/DMSO 追踪」折叠行：默认界面零负担不展示 DMSO 参数；开启溶剂追踪后，必填 `stock_conc`（如 `10 mM`… |
| `D-005A-5` | [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) | `aliquot_transfer` 同源多行分装的 `DeadVolumeKind` 扣减规则 | A（推荐）· 语义区分扣减：`unrecoverable_holdup`（管底死体积）按唯一 `SourceID` 仅计 1 次（取同源行最大申报值，若同源行 `StockVolUL` 不一致则触发… |
| `D-005B-1` | [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) | WB 裁膜线距离目的蛋白 `< 5 kDa` 时的校验级别统一 | A（推荐）· 滑杆保持 `< 5 kDa` 柔性高阻尼硬墙提示，文本/表单/Agent 允许显式勾选「我已确认实测 Marker 间距安全」后放行（标为非阻断警告，未确认前阻断 Run）：既防止手滑把目的条带剪烂，… |
| `D-005B-2` | [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) | 文档内 `cryo_box` 的网格交互粒度 | A（推荐）· 精简交互式 9×9 几何点阵 + 单槽点击编辑/标注 + 绑定 Vault 盒一键跳转 `FS-2026-016` 全屏聚光灯：在笔记内既能直观看到 9×9 哪些槽位待放/已占（绝非平铺列表），又能单… |
| `D-005B-3` | [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) | `culture_dish` 标准器皿生长面积查找表权威来源 | A（推荐）· 在 `AsterCore/scimath` 固化标准物理生长面积表（Corning/Thermo 标准值：`35mm=9.6`, `60mm=21.5`, `100mm=56.7`,… |
| `D-005C-1` | [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md) | `randomization_blinding` 在盲态（`Blinded == true`）下如何防止 `.md` 原文或 AI 意外泄密真实分组？ | A（推荐）· 分离密封盲底（Sealed Key Envelope）+ 纯 `.md` 脱敏投影：盲态开启时，`.md` 内的 `randomization_blinding` 仅保存脱敏分配行（`unit_id`… |
| `D-005C-2` | [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md) | `PermutedBlockRandomize` 尾块样本数不足完整 `BlockSize` 时如何保证无偏随机？ | A（推荐）· 完整随机区组截断（Shuffled Full-Block Truncation）：对尾块先构造完整平衡池（长度 `BlockSize`，每组精确 `BlockSize / len(Arms)` 份），… |
| `D-005C-3` | [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md) | `group_table` 存在两套 UI（`AsterCore/vizui/groups_editor.go` vs `AsterLab/widget_tables.go`），如何统一？ | A（推荐）· 单一权威架构收敛至 `AsterCore/vizui/groups_editor.go`：将 `widget_tables.go` 中的 `renderUnifiedGroupTable` 优秀特性（… |
| `D-005C-4` | [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md) | 删除已被 `plate` 或 `allocation_matrix` 引用的分组行时如何防呆？ | A（推荐）· 软拦截三选一模态：删除前扫描同文档全部 `plate`/`assay`/`allocation_matrix` 引用，若发现 `≥1` 处引用（例如「96 孔板中有 12 个孔位使用该组别」），弹出克… |
| `D-005C-5` | [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md) | `allocation_matrix` 在 Run 态勾选采样进度（`待测 → 进行中 → 完成`）的持久化位置？ | A（推荐）· 写入 Run 执行记录（`RunOperationRecord`），不污染 Design 态 `.md` 模板：Run 态点击矩阵单元格实时持久化至当前运行的 `run_*.json`（与… |
| `D-005D-1` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | 超出定量区间（`<LLOQ` / `>ULOQ`）的未知样本反算值如何呈现？ | A（推荐）· 强制屏蔽主数值，灰显悬停参考值：主结果列显示 `< LLOQ` 或 `> ULOQ`（不以粗体呈现外推数值），悬停/展开审计明细时以删除线弱显「外推参考值（不可用于报告）」，同时明确呈现… |
| `D-005D-2` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | 标准曲线 `standard_curve` 标准点是否允许通过拖拽改变 `(X, Y)` 实测值？ | A（推荐）· 禁止拖拽改实测值，仅允许点击切换「纳入 / 排除（填原因）」：标准点属于实测校准数据，卡片上点选仅做「纳入/排除」离群点审计（与 GraphPad Prism 一致）；修改数值必须经展开的「校准点数据… |
| `D-005D-3` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | `standard_curve` 4PL 模型的 X 轴刻度策略？ | A（推荐）· 4PL 默认 `log₁₀(浓度)`（含 0 浓度断轴锚点），提供 `线性` |
| `D-005D-4` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | `plate_heatmap` 在设计态与 `data_table` 矩阵视图的关系如何收口？ | A（推荐）· 单一底层模型，角色分离：`plate_heatmap` 作为绑定到 `plate@1` + 读数源（Run `RunReadoutRecord` 或同文档 `data_table`）的只读/排除审计热… |
| `D-005D-5` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | 当 `group_compare`（qPCR ΔΔCt）未指定 `control_group` 时如何处理？ | A（推荐）· 硬报错要求显式指定对照组：移除 `compare.go:239` 静默回退 `groupOrder[0]`，UI 顶部提供「基准对照组」下拉选择器，未选时显示引导徽章「请选择对照组以计算 ΔΔCt」。… |
| `D-005D-6` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | 定量曲线/统计组件的数据录入与联动策略？ | A（推荐）· 「绑定上游 `data_table` / Run 读数（主推）」+「折叠就地数据表（手录/粘贴 TSV）」双轨：默认折叠数据明细保持卡片极简，点击「编辑数据 / 绑定数据表」展开轻量编辑表或选择同文档… |
| `D-005D-7` | [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) | `quantitative_canvas` 的 2D 画布交互深度定位？ | A（推荐）· 轻量级物理标尺与卡尺测量画布（标定 + 拖放圆/矩形/两点卡尺 + 背景显微图底图）：严格服务「抑菌圈直径 / 划痕宽度 / 组织截面」等物理测距，必须先画 2 点已知长度标尺（如 `10 mm` 或… |
| `D-005E-1` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | 热循环 `thermocycler` 热盖温度低于 `峰值模块温度 + 2°C` 时的门禁策略 | A（推荐）· 默认阻断 Run 启动 + 显式勾选豁免：物理越界（热盖 `<0°C` 或 `>125°C`、模块 `<0°C` 或 `>105°C`）永久硬阻断；常规冷凝风险（… |
| `D-005E-2` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | `qc_gate` 触发 `AbortOnFail = true` 但未配置 `DependentOperationIDs` 时，Run 态应如何阻断？ | A（推荐）· 未绑定具体下游时默认阻断本步骤后续未完成操作 + 给出「止损终止 Run」快捷出口：Design 态提供可视化操作选择器显式勾选 `DependentOperationIDs`；若仍留空，触发… |
| `D-005E-3` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | `workflow_dag` 的 Design 态图形渲染形态 | A（推荐）· 2D 矢量有向拓扑图（复用 `AsterCore/mermaid` 布局求解器）+ 可编辑节点行：上方用纯 Go GPU 矢量绘制 Fork/Join 并行拓扑（自动高亮最长关键路径 + 状态色点 +… |
| `D-005E-4` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | `schedule_calendar` 是否允许负偏移天（`D-7` / `D-1` 预适应、术前禁食）？ | A（推荐）· 允许 `DayOffset ∈ [-365, +3650]`，仅禁止顺延后晚于/早于显式依赖倒挂：`D0` 是造模/给药基准日，允许 `D-7 适应性饲养`、`D-1 禁食`、`D0 给药`、… |
| `D-005E-5` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | `multilayer_stack` Run 态实测记录方式 | A（推荐）· 逐层实测输入 + 显式「按计划确认」标记：Run 态默认展开逐层行（展示 `计划 µm` + 可填 `实测 µm` + 自动算 `Δ` 偏差与实测功能层总厚约束校验）；同时保留一键「全部按计划确认（标… |
| `D-005E-6` | [`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md) | `conceptual_schematic` 渲染与编辑收敛方案 | A（推荐）· 彻底移除残缺占位，统一走净化 SVG 矢量管线 + 不可移除非定量印记：在 `AsterCore/asterdoc` 落地纯 Go `SanitizeSVG` 白名单净化器，在… |

### Wave 2 · 时间规划与台面执行（Calendar / Run）（4 份 RFC · 16 项）

依赖 `XC-001`、`XC-002`（多路计时总线）、`XC-010`（LayerStack 焦点栈）与 `XC-012`（封存只读守卫）。

| 决策 ID | 所属 RFC | 问题摘要 | 推荐方案（节选） |
|---|---|---|---|
| `007:D1` | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) | 周 / 日视图空白时间轴「拖拽框选时间段（Drag-to-Schedule）」要不要做？松手后落点是什么？ | 推荐方案（强烈建议做）：支持在周视图某天列或日视图泳道/空白区按住垂直拖拽框选 `[start_time, end_time]`（默认 15 分钟磁吸，按住 `Shift` 5 分钟精调，位移 `< 12px` 不… |
| `007:D2` | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) | `07:00–22:00` 之外的早间/夜间步骤如何展示？ | 推荐方案（动态自适应 24h + 折叠早/夜静默带）：画布数据域永远覆盖 `00:00–24:00`，绝不静默丢弃任何步骤；默认视口初始滚动锚定在 `08:00`（或当日首个步骤前 30 分钟）；若当日在… |
| `007:D3` | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) | 日视图拖拽调整某一步的 `at` 或 `duration` 时，同天后续步骤如何联动？ | 推荐方案（默认仅改目标步 + 链式自然顺推 + `Alt` 级联显式步）： |
| `007:D4` | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) | 月视图跨度带拖拽与默认级联策略 | 推荐方案：月视图跨度带显示上限提升至 3 条轨 + 溢出 `+N 项` 浮层；允许直接拖拽跨度带（或首日 `D0`）到新日期——默认即执行整实验平移（改 `date` 并级联平移显式 `<step date>` 与… |
| `008:D1` | [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | 右侧边栏时间轴空白处「拖拽框选时间段（Drag-to-Create/Schedule）」要不要做？如何防误触并原子写回纯 `.md`？ | 推荐方案（强烈建议做，差异化核心体验）： |
| `008:D2` | [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | 反向同步编辑器时如何做到「不抢光标 + 不崩 Undo 栈 + 不打断 IME」？ | 推荐方案（Surgical Range Patch 最小字节补丁通道）： |
| `008:D3` | [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | 点击侧栏日程块跳回文档对应 `<step>` 行的焦点行为 | 推荐方案（平滑滚入 + 1.2s 脉冲高亮，不暴力抢焦展开标签源码）：单击侧栏步骤块 → 单缓冲编辑器平滑滚至该 `<step>` 行居中偏上位置（约视口 `28%` 处），对该步骤范围叠绘 1.2 秒柔和… |
| `008:D4` | [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | `320px / 360px` 窄侧栏下 3+ 并行步骤重叠的视觉解耦策略 | 推荐方案（主文档优先轨 + 伴随压缩轨）： |
| `009:D1` | [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | 文档顶栏模式：收敛为 `设计 ↔ 执行` 两态（推荐）还是保留 `编辑 ｜ 实验 ｜ 回顾` 三态？ | 推荐方案（对齐 `AGENTS.md` 铁律 5）：顶栏严格收口为 `设计` ↔ `执行` 两态胶囊（`Ctrl+E` 一键互切）。进入 `执行` 后： |
| `009:D2` | [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | Run 数据落盘与纯 `.md` 单真源的边界 | 推荐方案（多 Run 隔离 JSON + `.md` 同步摘要 + 按需反哺）： |
| `009:D3` | [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | 「突发临时加步（Ad-hoc Step）」如何表达？ | 推荐方案：在 Run 步骤条提供 `+ 临时加步` 入口（支持选插在「当前步之后」或「本天末尾」），创建带 `IsAdHoc: true` 标记的 `RunOperationRecord`（支持填标题、选择「人工操… |
| `009:D4` | [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | 全产品三套计时器的收敛策略 | 推荐方案（统一底栏多路计时坞 + 清晰角色分工）： |
| `010:D1` | [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | 宿主提升：升级为 Shell 级「跨视图悬浮浮窗」（推荐）还是保持文档内局部浮窗？ | 推荐方案（强烈建议）：将悬浮备料速记本从 `asterdoc.View` 提升至 `Shell` 顶层全局 Overlay 宿主（全窗口唯一实例，彻底消除分屏双书签冲突）： |
| `010:D2` | [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | 多页记录结构：保持 2 页（P.2 内嵌便携台面便签）还是扩为 3 页？ | 推荐方案 A（2 页主心智 + P.2 内嵌台面临时便签，推荐）： |
| `010:D3` | [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | 备料勾选状态与临时草稿的持久化边界 | 推荐方案：按文档 `RelPath` 持久化至本地非同步状态 `.asterlab/local_state.json`（勾选清单、各试剂当前倍率、临时便签草稿），绝不修改纯 `.md` 正文、绝不触发文件脏状态、绝… |
| `010:D4` | [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | 右键「快速领用」倍率联动与撤销安全 | 推荐方案：若用户在 P.2 将某试剂倍率调为 `×2`，右键菜单文案动态显示 `快速领用（×2 · 200 µL）`，扣减后经统一 `Shell.PushToast` 在右上角弹出含 5 秒「撤销」 按钮的轻提示，… |

### Wave 3 · LabOps / 工作区 / 检索壳层 / 导出与韧性（16 份 RFC · 62 项）

依赖 `XC-003`（LabOps 真源）、`XC-004`（`@实体` 引用）、`XC-008`（资产路径）、`XC-009`（移交 Nous）、`XC-011`（离线同步）与 `XC-012`（封存与 WORM）。

| 决策 ID | 所属 RFC | 问题摘要 | 推荐方案（节选） |
|---|---|---|---|
| `D-015-1` | [`FS-2026-015`](FS-2026-015-pantry-reagents.md) | 跨表面告警口径：一只试剂同时临期（≤30 天）且低库存时，右抽屉与首页如何计数与分组？ | A（推荐）· 独立布尔标签 + 主严重度分组：数据层 `QuickPantryItem` 携带 4 个独立布尔（`IsDepleted`/`IsExpired`/`IsNearExpiry`/… |
| `D-015-2` | [`FS-2026-015`](FS-2026-015-pantry-reagents.md) | 首页（`TabHome`）是否展示「低库存 / 已耗尽」告警？ | A（推荐）· 折叠聚合单行：首页「库存与效期提醒」统一聚合 `已过期 / 临期 / 低库存 / 已耗尽` 四类（默认最多展示前 3 条最高优先级 + `查看全部 N 项 →` 跳转储藏室），0 告警时整块隐藏零噪音… |
| `D-015-3` | [`FS-2026-015`](FS-2026-015-pantry-reagents.md) | 右键扣减的交互形态 | A（推荐）· 自适应次级菜单 + 一步默认快扣：右键菜单一级直出 `领用 1 <默认单位>`（点击立即扣减 + 3.5s `撤销` Toast），悬停展开子菜单 `快速领用 ▸` 列出… |
| `D-015-4` | [`FS-2026-015`](FS-2026-015-pantry-reagents.md) | 扣减余量至 `0` 时，是否自动归档/移出冻存盒？ | A（推荐）· 自动标为 `已耗尽` 但保留原位 + 轻提示询问释放：余量扣至 `0` 自动将状态置为 `已耗尽`（并登记首次开封日），绝不静默删记录或静默清孔位（空瓶/空管常需保留批号核对与 KRT 溯源）；若在冻… |
| `D-015-5` | [`FS-2026-015`](FS-2026-015-pantry-reagents.md) | 删除已被 `.md` 实验笔记 `@试剂` 引用的试剂记录时如何防呆？ | A（推荐）· 软拦截确认 + 5 秒撤销：若 `VaultIndex` 查到有 `≥1` 篇文档引用该 `LabelCode/ID`，弹出克制中性确认框提示「有 N 篇实验笔记引用此试剂，删除后正文 `@试剂` 将… |
| `D-016-1` | [`FS-2026-016`](FS-2026-016-cryobox-grid.md) | 孔位「移动」与「交换」的交互形态 | A（推荐）· 点选搬运 + 目标占位支持一键交换（保留拖拽为后续增强）：选中占孔点「移至其他孔位」（或右键/按 `M`）进入搬运态，点击空位直接移入；点击另一占孔时自动弹出极轻确认（或直接提示「与 B3 互换孔位」… |
| `D-016-2` | [`FS-2026-016`](FS-2026-016-cryobox-grid.md) | 编辑盒子缩小行列时若超出边界的孔位有管，如何处理？ | A（推荐）· 硬拦截并明示冲突坐标：检测到目标尺寸之外存在已占孔位（如 `J1, J2, A10`）时，禁用「保存」并在表单下方单行提示「J1、J2、A10 仍有 3 管样本，请先移出或调大规格」，零静默失踪。 B… |
| `D-016-3` | [`FS-2026-016`](FS-2026-016-cryobox-grid.md) | 同批号 / 同多孔位样本的高亮联动 | A（推荐）· 选中联动柔亮同源孔 + 检查器展示批次概览：点击一个占多孔（如 `A1–A6`）的细胞株或含 `LotNo` 的样本管时，网格中其余同源孔位显示柔和… |
| `D-016-4` | [`FS-2026-016`](FS-2026-016-cryobox-grid.md) | 移动端冻存盒默认交互模式（`402×874`） | A（推荐）· 全屏双指缩放矩阵 + 底部精简抽屉：保留 `renderMobilePantryBoxSheet` 的 `mobile.Zoom` 捏合缩放，单击孔位在底部紧凑条显示管名/批号/余量 + 两大按钮「快… |
| `D-017-1` | [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 终末取材（Terminal Harvest）提交入 `-80°C` 后，源笼存栏与状态如何联动？ | A（推荐）· 默认勾选「同步登记终末取材减员（ARRIVE 2.0）并扣减存栏」，全笼取材后自动归档：在终末取材确认卡中默认勾选（用户可为活体采血/尾尖活检取消勾选），提交时原子记录… |
| `D-017-2` | [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 连续称重叠加层在桌面端（`≥ 960px`）的布局形态 | A（推荐）· 居中精密仪器面板（最大宽 `560px`）+ `tok.Scrim` 背景遮罩：桌面保持紧凑双栏读数卡 + 实体键盘直输（主键盘 + Numpad）+ 可折叠屏幕小键盘（宽屏默认紧凑展示或一键收起），… |
| `D-017-3` | [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 称重叠加层内有未保存草稿时点击 `← 动物房` 或按 `Esc` 如何处理？ | A（推荐）· 克制三态防丢确认：若本笼无新增修改则直接秒关；若已录入 ≥1 只未保存体重，弹出中性模态确认「本笼已录入 N 只体重尚未保存」，提供 `保存并关闭（Primary）` / `放弃草稿` /… |
| `D-017-4` | [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 混养笼个体身份模型（`IndividualWeights`）升级策略 | A（推荐）· 引入稳定 `AnimalUID`（默认 `#1..#N`，支持自定义耳标/尾标 + 独立性别 `M/F` + 状态 `active/attrited/harvested`）：减员后该个体保留在历史曲线… |
| `D-017-5` | [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 动物房是否增加「按实验分组（`Group`）折叠聚合」视图模式？ | A（推荐）· 笼架视图新增轻量分组开关 `按房间/笼架` |
| `D-011-1` | [`FS-2026-011`](FS-2026-011-home-dashboard.md) | 「需要处理（逾期）」行的快捷延期交互形态与基准日期 | 推荐方案（悬停微按钮 + 右键完整子菜单，一律以「今天」为基准）： |
| `D-011-2` | [`FS-2026-011`](FS-2026-011-home-dashboard.md) | 空库冷启动首屏形态（0 笔记且 0 试剂的新手 Vault） | 推荐方案（纯净聚焦欢迎态，严格遵守 P1 单一主 CTA）： |
| `D-011-3` | [`FS-2026-011`](FS-2026-011-home-dashboard.md) | 主页「固定入口（`HomePins`）」与侧边栏「置顶 / 常用（`PinnedNotes`）」是否合并为同一真源？ | 推荐方案（保持分工、单向映射清晰，避免概念打架）： |
| `D-011-4` | [`FS-2026-011`](FS-2026-011-home-dashboard.md) | 在主页选中未来某一天（如明天）点击「+ 安排实验」时的落点 | 推荐方案（对齐 `FS-2026-007` D1，零根目录碎片文件）： |
| `D-012-1` | [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | 自定义课题 `data/` 目录的配置方式与重命名联动策略 | 推荐方案（全局默认 + 按课题右键自定义 + 自动重命名联动，底层规则收敛于 `XC-2026-008`）： |
| `D-012-2` | [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | `VaultWatcher` 升级方案：原生 `fsnotify` 还是分级自适应监听？ | 推荐方案（桌面端原生 `fsnotify` + 轮询兜底 + 移动端前后台切换扫描）： |
| `D-012-3` | [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | 同文档在左右两分屏同时打开时的编辑同步模式 | 推荐方案（实时共享文档模型 + 零丢焦 Surgical Patch，对齐 `XC-2026-001`）： |
| `D-012-4` | [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | 重命名/移动后涉及大量文件（如重写 > 50 篇 `.md` 链接）时的反馈与撤销策略 | 推荐方案（后台协程重写 + `>300ms` 克制进度提示 + 完整引用计数汇总）： |
| `D-013-1` | [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | 图库顶栏的「视图分组」心智：保留「暗房 ｜ 随手拍」，还是升格为「全部 ｜ 暗房（科研原片）｜ 随手拍」？ | 推荐方案（增加「全部」默认入口 + 轻量二行筛选条）： |
| `D-013-2` | [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | 桌面端灯箱滚轮默认行为：直接滚轮缩放，还是 `Ctrl+滚轮` 缩放？ | 推荐方案（灯箱全屏模态内直接滚轮即平滑缩放，无需按 `Ctrl`）： |
| `D-013-3` | [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | 桌面端无物理科研相机时，灯箱底栏「叠影参考」按钮的去留 | 推荐方案（能力感知显隐）：仅在支持原生科研相机（iOS / Android）或检测到可用拍摄会话时显示「叠影参考」；桌面端替换为更有高频价值的静默工具或保持精简（保留「插入当前实验 / 定位到文件 / 导出原片 /… |
| `D-013-4` | [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | 灯箱背景色是否跟随全局主题？ | 推荐方案（图库网格 100% 跟随全局主题纸面；全屏灯箱默认采用中性无彩色暗室幕布 `tok.DarkroomCanvas`，提供灯箱内一键切换「暗底 / 亮底」以兼容透明背景 PNG 与浅色线条图）： |
| `D-014-1` | [`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md) | 超大 CSV/TSV（如 > 5MB 或 > 50,000 行）的首屏加载策略 | 推荐方案（首块 256 KB 瞬时解析出前 50 行 + 后台协程流式计总行数）： |
| `D-014-2` | [`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md) | 编码自动转码与分隔符自动探测的范围 | 推荐方案（纯 Go 轻量自动识别 UTF-8 / UTF-8 BOM / UTF-16LE-BE / GB18030，并仅在 `.csv` 首行 `,` 为 0 且 `;` >= 2 时自动切换 `;`）： |
| `D-014-3` | [`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md) | 「复制为 TSV」遇到未加载全表时的行为 | 推荐方案（显式诚实、零静默截断）： |
| `D-014-4` | [`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md) | `.xlsx` 工作簿预览深度 | 推荐方案（极轻只读前 50 行 + Sheet 切换胶囊，绝不膨胀为电子表格编辑器）： |
| `D-018-1` | [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) | `Ctrl+O`「全部」模式核心分区的防淹没默认配额 | (Recommended) `文件 ≤ 6`、`数据与附件 ≤ 4`、`动物房 ≤ 3`、`试剂库 ≤ 4`、`插件主分区 ≤ AllModeLimit(默认3)`、`正文片段 ≤ 3`、`在线检索 ≤ 1`；每超… |
| `D-018-2` | [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) | `Ctrl+O` 与 `Ctrl+Shift+F` 的合并还是拆分 | (Recommended) 维持 Obsidian 双入口心智：`Ctrl+O` 主打零语法跨实体瞬时跳转（文件/附件/试剂/动物/插件，毫秒出结果），`Ctrl+Shift+F` 主打按文档聚合的多行全文与命中行… |
| `D-018-3` | [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) | 异步插件搜索结果到达时的光标稳定性 | (Recommended) 异步回填插件分区仅追加在核心分区下方；若用户已用 `↑/↓` 移动光标，严格保持当前选中项 `key` 锚定不动，绝不把光标重置回第 0 项。 |
| `D-019-1` | [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) | 渐进式标签聚合入口的放置位置（严禁双栏挤压正文） | (Recommended) 渐进披露在左侧实验库顶栏快筛旁增加极轻「标签」折叠切换胶囊（或点 `#` 展开紧凑标签云/嵌套树，占左栏原地空间，零新增第四栏），点击任意标签自动写入快筛 `#tag` 过滤文件树，右键… |
| `D-019-2` | [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) | 全局重命名 `#tag` 遇到已签章封存文档（21 CFR Part 11 Sealed）时的策略 | (Recommended) 严格跳过已封存文档（绝不破坏数字签名），在预览确认弹窗中明确列出“将修改 N 篇笔记，自动跳过 M 篇已封存归档笔记”，并支持单次事务撤销。 |
| `D-019-3` | [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) | 右抽屉无反向链接时的展示策略 | (Recommended) 若 `反向链接 = 0` 且 `相关历史实验 = 0`，底部保留一行极淡单行折叠头 `关联 · 0`（默认折叠，不占屏）；展开可看「反向链接（0）」与「出链（M）」，避免用户困惑且零视觉… |
| `D-020-1` | [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) | 第三方进程外插件（`stdio_rpc` / `asterlink`）的 UI 渲染边界 | (Recommended) 进程外插件优先支持无 UI 耦合槽位（`Ctrl+O` 检索分区、`Ctrl+P` 命令、自定义 URI、AI `ResourceReader`/`ReferenceProvider`、… |
| `D-020-2` | [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) | 第三方插件首次启用时的权限确认交互 | (Recommended) 对官方内置 `native_go` 插件保持一键开关（权限清单在详情页可展开透明审阅）；对来自 `~/.asterlab/plugins/` 的第三方外部插件，首次开启前弹出克制中性权限… |
| `D-020-3` | [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) | `HealthStatus` 缺失核心指引的结构化字段扩展 | (Recommended) 在 `pluginsdk.HealthStatus` 向后兼容新增可选字段 `MissingBinaryName`、`InstallHints []string`、… |
| `D-021-1` | [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 在设置 → AsterNous AI 内点 `/login` 或 `/model` 时是否保留设置弹窗在底层 | (Recommended) 接入 `XC-2026-010` 分层模态栈：`/login`、`/model` 作为第 2 层叠加在设置弹窗之上，完成后或按 `Esc` 仅退回顶层，平滑回到设置 → AsterNou… |
| `D-021-2` | [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 全局个人偏好（外观主题/密度/缩放/快捷键/模型密钥）的持久化层级 | (Recommended) App 级全局配置（`~/.asterlab/app_prefs.json`）+ Vault 级覆写（`<Vault>/.asterlab/config.json`）双层合并：个人外观、… |
| `D-021-3` | [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 模型角色配置是否在设置 → AsterNous AI 中直接内联摘要展示 | (Recommended) 在「设置 → AsterNous AI」的「模型账号」卡下方增加紧凑 6 角色状态只读摘要条（… |
| `D-022-1` | [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 3.2K 高分屏（逻辑宽 `≥ 1920 DIP` 或物理 `≥ 2880px`）默认密度与阅读列宽策略 | (Recommended) 保留用户手动密度优先；首次启动检测大屏/高分屏时推荐 `DensityComfortable`（舒适，字号/行高/内边距微抬 ~1.08×），同时正文单栏编辑区保持… |
| `D-022-2` | [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 桌面右上角轻提示的动态避让优先级 | (Recommended) 将 `extraRight` 升级为响应式 `*ui.Signal[float32]`：实时取… |
| `D-022-3` | [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 顶部 `s.Error` 存盘失败红字条的收敛形态 | (Recommended) 彻底删除 `shell.go:1848` 顶部红字条：瞬时/可自动重试的写盘提示走右上角轻提示；持续性目录无权限或磁盘已满等阻碍性写盘失败直接弹出克制中性模态解决面板（说明“当前内存草稿… |
| `D-023-1` | [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | 在只读 `.csv`/`.pdf` 预览页与 AsterNous 对话后，AI 请求回写结论到 `.md` 时的路由策略 | (Recommended) 硬拦截绝不写进 CSV/PDF 原文件；同时在回写动作/审批卡中自动检出「同课题反向链接的 `.md` 笔记（或同课题最近 `.md`）」，提供 1 键选择器「写入指定实验笔记（… |
| `D-023-2` | [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | 审批提交 AI 修改时遇到本地编辑器存在未保存草稿（`Dirty==true`）的处理 | (Recommended) 先把当前编辑器内存草稿静默落盘同步（作为 Undo 栈前一个独立检查点），再基于最新哈希应用 AI 最小补丁（对齐 `XC-2026-001`），既不丢用户刚打的字，又让 AI 审批一次… |
| `D-023-3` | [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | 右抽屉与独立全宽 `TabChat` 同时打开同一会话时的同步策略 | (Recommended) 两者共享同一个 `*nousui.ManagedSession`（含同一 `ChatStore` / 流式状态 / 审批状态）；当用户把当前抽屉会话「展开到独立标签页」时，自动收起右侧… |
| `D-024-1` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | 孔板 PNG/SVG 导出是否彻底收敛至 `internal/uikit/plate/export.go` 单一真源？ | 推荐方案（立即收敛，废弃旧圆点光栅器）：由 `plate.RenderSVG` / `plate.RenderPNG`（支持 `colorBy` / `factorKey` / 拓扑标签 / 图例）成为唯一出口，… |
| `D-024-2` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | PDF 导出中 CJK 字体缺失时的跨平台兜底策略？ | 推荐方案（随包内置最小子集 NotoSansSC 或按需下载校验字体包，零硬报错）：在桌面/移动端发布包中内置精简或完整压缩版 Noto Sans SC 字体（或首用按 SHA-256 拉取至本地缓存）；同时增加「… |
| `D-024-3` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | `.asterbundle` 与 `RO-Crate 1.1` 是否统一为「带合规证明的双清单 ZIP」？ | 推荐方案（默认双清单 + 流式 ZIP 写入）：每个 `.asterbundle` 同时包含 `manifest.json`（内部快速校验）与 `ro-crate-metadata.json`（FAIR 学术互操作… |
| `D-024-4` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | DOCX 导出是否统一收敛 `internal/labio/docx.go` 与 `krt_export.go`？ | 推荐方案（统一 OOXML Core Builder）：抽取 `labio.OOXMLWriter`（统一 `styles.xml`、CJK EastAsia 字体、表格边框与页眉页脚），`ExportDocx`… |
| `D-024-5` | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) | 导出数据表时「排除孔位 / 异常值 / 盲法分组」的默认安全口径？ | 推荐方案（原始数据永久保留 + 显式标记列 + 盲态防泄露门禁）：`ExportDataTableRaw` 与 `ExportTidyCSV` 默认导出全部原始观测并以 `excluded` /… |
| `D-025-1` | [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) | 三套工作流模型（`workflow` / `workflowtree` / `workflow_dag`）的单一真源定位？ | 推荐方案（以 `AsterCore/asterdoc/workflow_dag` + `<step>` 为持久化唯一真源）：`internal/workflowtree` 定位为只读冻结执行投影树（… |
| `D-025-2` | [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) | macOS / Linux 非 Windows 平台如何支持本地离线 `nlengine` 语义路由？ | 推荐方案（分阶段：桌面用 `purego` 动态调用系统/随包 ORT，移动端保持关键词/轻量规则显式降级）：先消除 `ort_other.go:47` 的无条件阻断，桌面 macOS/Linux 通过无 CGO… |
| `D-025-3` | [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) | `labguide` 化学危害提示是否允许用户自定义覆盖（如本实验室特定防护规程）？ | 推荐方案（内置只读基线 + Vault 级增量覆盖，高危安全底线不可静默屏蔽）：允许用户在试剂库（`XC-004` / `FS-015`）或 `.asterlab/labguide-overrides.json`… |
| `D-025-4` | [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) | `internal/protocol/archive.go` 的处置策略？ | 推荐方案（桥接收敛至 `FS-2026-024`，零两套归档并存）：保留 `Archive.Markdown()` 作为纯文本导出辅助，`WriteBundle` 与 `PDF` 内部统一委托给… |
| `D-026-1` | [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | R2 静态自动更新是否强制启用内置 Ed25519 公钥验签 `manifest.json` + `SHA256SUMS.txt`？ | 推荐方案（强制 Ed25519 验签 + 禁止版本回退）：在二进制编译期嵌入发布根公钥（支持主/备双公钥轮换），下载后先验证 `manifest.sig` 再校验包体 SHA-256；若远端版本号 `<` 当前正式… |
| `D-026-2` | [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | `recovery` 回收站与 `scicamera` 清理被拒废片如何遵循 `XC-012`？ | 推荐方案（统一拦截 + 仅可清除未封存项）：`MoveToTrash` / `PurgeTrashItem` / `RemoveRejectedFromStack` 在删盘前一律调用… |
| `D-026-3` | [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | `BackupVaultZip` 的默认私钥策略？ | 推荐方案（默认排除私钥 `*.key*`，提供显式勾选「含加密私钥（仅限本机灾备）」）：分享型或网盘型备份永不带出签名私钥；选择本机灾备时仅允许打包加密形态 `.key.enc.json`（`XC-012`）。 |
| `D-026-4` | [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | 科学相机 `scicamera` 在桌面端的一等定位？ | 推荐方案（移动端原生取景 + 桌面端「相机导入/连拍栈整理」）：桌面端不强行调 WebCam 替代科学 RAW 采集，而是点击「科学采集」时提供「从 SD 卡/文件夹导入（保留 DNG/EXIF 与自动叠栈去重）」… |
| `D-026-5` | [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | 紧急草稿恢复弹窗（`crashguard`）与自动更新的互斥时机？ | 推荐方案（灾备草稿优先于一切非紧急弹窗）：冷启动若同时存在「紧急草稿」与「新版本可用 / 引导弹窗」，严格先弹出恢复确认（支持预览 Diff / 一键恢复 / 另存为新文件 / 丢弃），更新提示延后至用户处理完毕后… |

---

## 5. 计数校验摘要（与 `README.md` 及源 RFC 1:1 对账）

| 波次 / 分区 | RFC 数 | Wave 0–3 已按推荐落地 | 仍开放待拍板 | 基线合计 |
|---|---|---|---|---|
| 已合并主干 · 域 A（`001`–`006`） | `6` | `—` | `0` | `0` |
| Wave 0 · 基础横切协议（`XC-001`–`012`） | `12` | `14` | `22` | `36` |
| Wave 1 · 科学组件全域（`005A`–`005F`） | `6` | `10` | `20` | `30` |
| Wave 2 · 时间规划与台面执行（`007`–`010`） | `4` | `5` | `11` | `16` |
| Wave 3 · LabOps / 工作区 / 检索壳层 / 导出与韧性（16 份） | `16` | `6` | `56` | `62` |
| **合计（全库）** | **`44`** | **`35`** | **`109`** | **`144`** |

---

## 6. 下一阶段路线图（Next Phases：L2 Real-Device 3.2K Gate → M2 Convergence → Release & L3 PDCA）

对齐 [`WORKFLOW_AND_RELEASE.md`](../WORKFLOW_AND_RELEASE.md#15-三层嵌套闭环研发模型与需求文档rfc标准模板) §1.5 与 §2 五级验收门禁：

1. **Gate A · L2 Windows 3.2K 实机签收 & Smoke Phase B ACL 修复（当前发布前收尾项）**：
   - `feat/wave25-wave3` 已通过 Gate 1–4（含 `MYGO_CHECK_DAMAGE=1` 与 `legacy_theme_ratchet=99/102`）、Gate 5A 双构建+冷启、Gate 6 `assemble_site.py` 与 Gate 7 14 张自动化 `@2x` 截图导出；
   - **待闭环**：① 排查 Windows 临时目录 sandbox ACL 对 `smoke_real_app.py` Phase B 创建 `.asterlab` 的限制并重跑完整 E2E 冒烟；② 在 Windows 3.2K（`200%`）、`1440×900`、`960×640` 与 `402×874` 四档视口 × 四主题下完成人工点击签收（覆盖域 A `001`–`006`、5 类几何配液、三级日历、Shell `Alt+M` PrepPad、8× 指针灯箱、256 KiB CSV 预览、统一健康告警、孔板缩容确认与封存只读锁标）；③ 顺手清理旧 `evidence-runui-1200x760-dark.png` fixture 残留串（`任务 b · not_started`、`save: ok`）。
2. **Wave 3.5 / M2 · 核心架构收敛（剩余 109 项决策中的高杠杆收口）**：
   - `XC-2026-002`：落地统一 `GlobalTimerBus`（接管 `ScientificRun` 离页计时与单次到点提醒）及零每秒写盘断言；
   - `XC-2026-003` & `FS-2026-015/016/017`：全写入入口收敛至 `LabOpsProjectionBus`（含 `SavePantryBoxes`/`SaveVivarium`）、冻存盒 `looseQuery` 池化/右键/键盘、动物房台账 `Group` 列/称重叠加层限宽防丢、右键自适应快扣 + 5s Undo；
   - `XC-2026-006` & `FS-2026-005B/005E`：补齐 `cryo_box` / `animal_cage` / `schedule_calendar` 实时 Vault 绑定与 `conceptual_schematic` 净化 SVG 渲染、Wave 6 表单互动；
   - `FS-2026-005F/005C/005D`：三套孔板 UI 栈收敛至 `AsterCore/vizui/plate` 与 384 孔微缩卡，`group_table` 双脑收敛与 `quantitative_canvas` 物理标尺；
   - `FS-2026-007/008/009/010`：月视图跨度带拖拽、日视图 `Alt` 级联步、右窄侧栏拖选插步、`ScrollToStepID` 平滑滚动、Run 顶栏 `设计 ↔ 执行` 两态收口（`009:D1`）与 PrepPad `local_state.json` 持久化（`010:D3`）；
   - `XC-2026-012` & `FS-2026-024/025/026`：OS 钥匙串 + Argon2id 私钥托管（`D-XC12-1`）、`signatures[]` 追加多签（`D-XC12-4`）、共享 `sealschema`、流式双清单 ZIP + `OOXMLWriter` 去重、`plate_png.go` 收敛、工作流三模型收敛与 `stacks.go`/`backup.go` 私钥/封存策略。
3. **域 E（`018`–`023` · 18 项开放决策）& 域 C 剩余打磨**：
   - `FS-2026-011/012/013/014`：主页相对今日级联延期/空库冷启动、同文档双分屏实时同步/`fsnotify`、图库子目录时间筛选与异步缩略图、CSV GB18030/前导行/`.xlsx` 只读预览；
   - 依序推进检索（`018`）、标签/反向链接（`019`）、插件宿主（`020`）、设置与模型中心（`021`）、响应壳层与两级反馈（`022`）及 AsterNous 界面闭环（`023`）。
4. **Release 门禁 & L3 PDCA 持续进化**：
   - 五级门禁全绿：`check_ui_hygiene.py`、`check_mygo_vet.py`、`run_go_gate.py`（含 `MYGO_CHECK_DAMAGE=1`）、`smoke_real_app.py`、`verify_release_bundle.py`、`scripts/sdk/check.py` 与 `assemble_site.py`；
   - 正式发版使用 `-tags=mygo_noinspector`；发版后每次内测反馈（`FB-YYYYMMDD-HHMMSS`）严格走原 RFC 底部 4 步 PDCA 台账闭环（修根因 → 扫全仓同类兄弟 → 补永久回归用例 → 回写规范/Lint）。
