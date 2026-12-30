# [FS-2026-023] AsterNous 科学智能体界面集成（右抽屉 / 独立 Tab、多会话、`@` 引用与安全审批闭环）

- **状态**：`Audited · Ready for Review`（前端多会话切换条、`@` 浮窗 IME 与阻塞审批卡调整前须交付 Prototype）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：
  - 壳层集成与桥接：`AsterLab/prototypes/mygo-run/internal/shell/{asternous.go, asternous_infra.go, right_drawer.go, tabs.go}` + `nous_bridge_methods.go`
  - 统一控制面适配：`AsterLab/prototypes/mygo-run/internal/nousadapter/{adapter.go, bus.go, controller.go, workspace_mutate.go, adapter_*.go}`
  - 智能体 UI 与运行时：`AsterNous/ui/{chat_view.go, composer.go, controller.go, session_manager.go, sessions_overlay.go, slash.go, store*.go}` + `AsterNous/pkg/runtime/{approval.go, tool_act.go, tool_ask_user.go, refs.go}` + `AsterUI/agent/{approval.go, composer.go, turn.go, orb.go}`
- **对标标杆**：Tern-OMP / Cursor Composer（右抽屉 ↔ 独立全宽 Tab 同源热切、多并行会话、URI 原生 `@` 引用、内嵌零跳脸 Action Dock 审批/追问卡）
- **关联与横切互链**：
  - 横切协议（禁止重复定义）：
    - [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) — Agent `edit` 回写纯 `.md` 最小字节补丁与人工 100 步 Undo/Redo 同源环
    - [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) — 全表面右键「发给 AsterNous 分析」移交与幂等附件芯片
    - [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) — AsterNous 根层 Overlay（`/login` `/model` `/sessions` `/skills` `/mcp`）与 `Esc` 退栈仲裁
    - [`XC-2026-013`](XC-2026-013-minimal-agent-schema-and-backend-inference.md) — 最小完备 Agent Schema 与后端自动接管（`compute` 极简 action 与 `help_cards` 对齐）
  - 关联文档：[`FE-2026-021`](FE-2026-021-settings-and-model-hub.md)（模型/6 角色/安全模式设置）、[`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md)（CSV 只读预览与防写进 CSV 边界）、[`FS-2026-020`](FS-2026-020-plugin-host-protocol.md)（插件 `ResourceReader` 与 `ReferenceProvider`）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成 AsterNous 协作面深审（7 处缺口）；待拍板只读页回写路由与未保存草稿冲突策略。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: done
open_gaps: 7
ceo_decisions:
  - id: "D-023-1"
    question: "在只读 CSV/PDF 页与 AI 对话后，请求回写结论如何路由？"
    options:
      - "推荐：硬禁写原文件，提供 1 键选择器写入同课题 .md 笔记"
      - "自动在同目录新建独立结论文件"
  - id: "D-023-2"
    question: "审批应用 AI 修改时本地编辑器有未保存草稿如何处理？"
    options:
      - "推荐：先静默落盘为独立 Undo 检查点，再基于最新哈希应用补丁"
      - "阻断审批要求用户先手动保存"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 科学智能体协作闭环** | `[~]` 已深审待批 | 右抽屉 ↔ `TabChat` 共享实时会话 + 多会话并行切换 + `@` 拼音引用 + `ForceApproval`/`AskUser` 阻塞卡 + 防写进 CSV/只读文件 | 2026-12-29 |
| **中环 · 内核与前端八维契约** | `8/8` 已深审 | 补齐未保存草稿冲突引导、封存/模板 `.md` 在 `adapter.go` 的前置硬阻断、`@` 引用防 IME 竞态与多会话同开 `TabChat` 并发同步 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | `ForceApproval` 不可绕过单测、CSV/PDF/封存防写回单测、右抽屉↔`TabChat` 零丢流切换、中文 IME `@` 补全回归 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 右抽屉 `360px` / `TabChat` 宽屏 / 移动端 `402×874` Sheet × 4 主题审批卡、追问卡与图表灯箱 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-023-1** | **P0 模板/封存 `.md` 写保护漏口** | `internal/nousadapter/adapter.go:404-446` | `PreviewEdit` 与 `CommitEdit` 已校验 `isEditableMarkdownNotePath(path)`（成功拦截 `.csv`/`.tsv`/`.pdf`/`.png` 防止 AI 写进 CSV，返回 `ErrReadOnlyNonNoteTarget`），但**未检查目标 `.md` 是否位于 `templates/` 只读模板目录或已 21 CFR Part 11 签章封存（`IsDocumentSealed`）**！仅靠 `ModeLab` 无法阻断 AI 在设计态改写已封存实验或只读模板。 |
| **G-023-2** | **P0 编辑器未保存草稿（`ErrUnsavedDraft`）导致 AI 写回硬失败无引导** | `internal/nousadapter/adapter.go:444-446` | 当用户在编辑器刚敲完字（自动保存防抖尚未落盘，`hasUnsavedDraft()==true`）就点击审批应用 AI 修改时，`CommitEdit` 直接返回底层英文错误 `tx.ErrUnsavedDraft: save editor buffer before AI commit`，既未先自动静默落盘同步缓冲区，也未给出中文恢复动作。 |
| **G-023-3** | **P1 `nousMgr` 惰性初始化首帧闪烁** | `internal/shell/asternous.go:1728-1739` | 当用户首次点击右轨打开 AsterNous 且尚未预热时，`ensureNous()` 在渲染期间通过临时 `ui.Watch` 异步初始化 `s.nousMgr`，导致打开首帧先渲染单会话 `s.nousStore`，下一帧 `nousStoreGenSig++` 再整体切换成 `nousMgr` 多会话，引起首帧滚动位置与输入框焦点的瞬时跳动。 |
| **G-023-4** | **P1 `ForceApproval` 与 `AskUser` 在多会话后台触发时的视觉召回缺口** | `internal/shell/right_drawer.go:568-596` & `AsterNous/ui/composer.go:60-74` | 当后台非活跃会话（如 Session B）触发 `ForceApproval`（如 `vault.seal` / `run.unblind`）或 `AskUser` 追问卡时，右轨 `AsterOrb` 会切为 `OrbApproval` 脉冲态，但**当前处于 Session A 或主文档的用户点击 Orb 仍停留在 Session A**，缺少“一键直达待审批会话”的直达提示或会话条高亮角标。 |
| **G-023-5** | **P1 `composer.go` 的 `restoreComposerFocus` 与中文 IME 竞态风险** | `AsterNous/ui/composer.go:194-215, 338-348` | 在 `@` 引用补全后 `restoreComposerFocus` 同步执行 `ta.ReplaceText(0, 1<<30, cur)` + `c.Post` 再次置光标；若用户在异步 `c.Post` 到达前已开始键入中文拼音，延迟的 `SetTextSelection` 虽检查了 `store.Input.Peek() != cur`，但中文预编辑串（preedit）尚未写入 `store.Input`，仍可能打断正在组合的 IME！应改为在 `c.Post` 内额外判断 `!ta.Composing()`。 |
| **G-023-6** | **P1 `Esc` 拦截与宿主 `LayerStack` 双层竞争** | `AsterNous/ui/composer.go:262-286` & `internal/shell/asternous.go:2750-2760` | Composer 内注册了 `OnShortcut(Esc)`（依次关 `/` `@` 浮窗 → 关上下文环 → 退子智能体 → 跳过 `ask_user` → 关 Overlay → 停止流式输出），同时 `asternous.go:2755` 又挂了 `OverlayShortcut(Esc)`，`shell.go:1347` 又挂了全局 `Esc`；三处各自消费且未统一入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 仲裁，易出现按一次 `Esc` 既关了 Overlay 又误中止正在跑的流式回复或误跳过 `AskUser`。 |
| **G-023-7** | **P2 CSV 分析结果自动回写目标笔记的快捷路径缺失** | `internal/nousadapter/adapter.go:401` | 当用户右键 `data/plate1.csv` 触发「发给 AsterNous 分析」（[`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)）后，当前激活标签页仍是只读 `.csv`；AI 生成结论或 `asterlab` 图表卡片后，用户点「写入实验笔记」会被 `ErrReadOnlyNonNoteTarget` 拦截，尚缺自动推荐/定位到同课题主 `.md` 笔记（如反链首篇或同目录最近 `.md`）一键切换写入的顺滑闭环。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-023-1** | 在只读 `.csv`/`.pdf` 预览页与 AsterNous 对话后，AI 请求回写结论到 `.md` 时的路由策略 | **(Recommended)** **硬拦截绝不写进 CSV/PDF 原文件**；同时在回写动作/审批卡中自动检出「同课题反向链接的 `.md` 笔记（或同课题最近 `.md`）」，提供 1 键选择器「写入指定实验笔记（`xxx.md`）」或「新建分析笔记并写入」，由用户显式确认目标 `.md` 后再提交。 | 仅报错“当前页为只读文件，请手动切去笔记后再试”（缺点：用户来回切标签页体验割裂）。 |
| **D-023-2** | 审批提交 AI 修改时遇到本地编辑器存在未保存草稿（`Dirty==true`）的处理 | **(Recommended)** 先把当前编辑器内存草稿静默落盘同步（作为 Undo 栈前一个独立检查点），再基于最新哈希应用 AI 最小补丁（对齐 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)），既不丢用户刚打的字，又让 AI 审批一次成功且可一步 `Ctrl+Z` 撤回 AI 修改。 | 直接报错阻断要求用户先手动按 `Ctrl+S`（缺点：AsterLab 主打实时自动保存，用户很少有手动 `Ctrl+S` 习惯）。 |
| **D-023-3** | 右抽屉与独立全宽 `TabChat` 同时打开同一会话时的同步策略 | **(Recommended)** 两者共享同一个 `*nousui.ManagedSession`（含同一 `ChatStore` / 流式状态 / 审批状态）；当用户把当前抽屉会话「展开到独立标签页」时，自动收起右侧 AI 抽屉（避免同屏双份输入框抢焦），切回其他文档标签时点击右轨 Orb 仍无缝接管同一会话继续聊。 | 允许同屏左右同时渲染同一个会话的两份完整聊天流（缺点：双倍渲染开销、双输入框抢焦、滚动位打架）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **双形态无缝承接（右抽屉 `360px` ↔ 独立全宽 `TabChat` + 移动端 Sheet）**：
   - 桌面右轨 `AsterOrb`（4 态几何状态：`OrbIdle` / `OrbOpen` / `OrbThinking` / `OrbApproval`）一键展开右侧伴随 AI 抽屉，支持一键展开为全宽 `TabChat`（适合长篇文献综述、多图对照与深度排错），两者共用单一 `SessionManager` 实时会话实例，**切形态零断流、零丢草稿**。
   - **严禁顶栏明面 AI 按钮墙**（铁律 5）：文档/文件树/图库/CSV 预览中的「发给 AsterNous 分析」统一走右键菜单（契约见 [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)）。
2. **多会话并行管理**：
   - 支持新建、切换、重命名、归档与删除多个独立会话（每个会话隔离草稿持久化、滚动偏移与上下文窗口计数）；后台会话进入审批/完成态时显示柔和未读/待确认徽点，点击直达对应会话。
3. **URI 原生 `@` 引用、`/` 命令与中文 IME 绝对稳定**：
   - 输入 `@` 呼出 drop-up 候选浮窗，统一聚合当前 Vault 笔记（`vault://`）、试剂（`pantry://`）、动物笼卡（`vivarium://`）、实验数据/图片与已启用插件提供的 `ReferenceProvider`（如 `@paper:`），支持拼音模糊过滤与草稿引用芯片（`DraftRefTokens`）发送时确定性物化。
   - 严格双层中文 IME 守卫（`ta.OnKey` + `ta.OnTextKey` + `c.Post` 补全回调校验 `!ta.Composing()`），杜绝预编辑期误发送、误换行或光标回跳吞字。
4. **内嵌克制审批卡（`ForceApproval`）与追问卡（`AskUser`）**：
   - 收纳于 Composer 顶部一体式 Action Dock（不跳出吓人弹窗打断阅读）：
     - `WriteTierAuto`（计时器/导航/只读查询/勾选）零摩擦执行；
     - `WriteTierApproval` 展示精简统一 Diff 预览与 `批准 / 拒绝`，支持在输入框键入修改意见一键「拒绝并引导重写（Deny-and-Steer）」；
     - 高危不可逆动作 **`run.unblind` 与 `vault.seal` 强制 `ForceApproval`**，在任意 `ApprovalMode`（含 `ApprovalAutoEdit` / `ApprovalSessionSmart`）下均硬锁人工确认不可绕过；
     - `AskUser` 追问卡支持单选/多选选项与可选自由文本回复，明确区隔 `Esc` 仅跳过当前追问而不误停整个会话。
5. **只读保护与 `.md` 唯一写回防线**：
   - 所有写入严守四重硬防线：① 仅允许可编辑 `.md`（**硬拒绝 `.csv` / `.tsv` / `.pdf` / 图片，绝不写进原始仪器数据**）；② 拒绝只读 `templates/` 与已 21 CFR Part 11 封存文档；③ 拒绝 `ModeLab` 执行保护态对方案结构的破坏性改写；④ 拒绝触碰人工锁定的孔板锁孔（`PolicyAbortOnPinned`）与敏感密钥配置（`cfg.set` 硬拦 API Key/Token）。

### 明确不做（Non-Goals）
- 不允许 AI 绕过 `WorkspaceBus` 自建影子存储文件（严禁 `calendar-notes.jsonl`/`krt.jsonl`/`vault-prefs.json`）。
- 不允许在聊天流中另造一套与 `AsterCore/vizui` 割裂的科学组件渲染器（聊天内联预览与文档卡片 100% 同源渲染）。
- 不在未认证任何模型时假装发起流式请求（Composer 模型胶囊诚实展示 `未登录 · /login`）。

---

## 2. 外环：面包板业务流（6 步回路）与 8 列控制面安全契约表

### 2.1 六步业务回路
1. **入口触点**：右轨 `AsterOrb`（开抽屉）、抽屉顶栏「展开为独立标签页」（开 `TabChat`）、各表面右键「发给 AsterNous 分析」（[`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)）、Inspector「让 AI 修改」（预填选中块上下文）、移动端底部悬浮栏 AI 球。
2. **前置防呆**：
   - 未配置可用模型时发送消息直接引导至 `/login`；
   - `ActivePageContext` 胶囊诚实展示当前页类型（实验笔记 / 只读 CSV / 储藏室 / 动物房 / 日历），提示 AI 读写边界；
   - 流式输出期间用户继续键入支持 `Enter` 立即插话（Steering）或 `Ctrl+Enter` 回合后队列（Follow-up），防重复误发。
3. **过程反馈**：
   - 顶边 `1px→2px` 真实上下文窗口进度条（基于模型真实 `ContextWindow`，零硬编码 `128000`）+ 1 行极轻活动 HUD + 可折叠工具调用轨迹与子智能体胶囊；随时支持点「停止」取消流式生成。
4. **终态收敛**：
   - 普通问答/计算/可视化卡片直接渲染于消息流（SVG/图表点击进原生 `DarkroomLightbox` 放大，绝不在 `.md` 编辑器里硬打开二进制图片）；
   - 文档 `edit` 经 `HarnessGate` + `ExpectedHash` + Intent WAL 原子落盘并同步刷新活文档编辑器、100 步 Undo 环与 `SciGraph` 诊断；
   - 工作区 `act` 经 `WorkspaceBus` 写回真实存储并调用 `NotifyDomainMutated` 广播刷新对应面板。
5. **ERP 可恢复错误**：
   - 网络断开/限流/模型报错：停靠在 Composer 上方的非抢焦错误条（`重试` / `切换模型` / `详情 ▸`），不清空用户刚发出的问题与上下文；
   - 写入遇只读 CSV/模板/封存/锁孔：清晰返回中文拦截原因与安全替代路径（如选择同课题 `.md` 笔记写入）。
6. **跨表面同步**：
   - 标签页切换、`ModeLab` 切换、文件树/图库/储藏室选中态变更均调用 `Shell.SyncNousContext()` 实时同步全部托管会话；AI 变更落盘后即时回刷编辑器、日历、储藏室与动物房。

### 2.2 八列控制面三分与写入安全契约表

| 序号 | 工具 / 表面能力 | 协议 / 入口 | 允许目标范围 | 审批等级 | 不可绕过硬防线 | 失败/冲突恢复 | 持久化去向 |
|---|---|---|---|---|---|---|---|
| 1 | `read(uri)` | `ParseWorkspaceURI` + `WorkspaceBus` | `vault`/`pantry`/`vivarium`/`calendar`/`gallery`/`krt`/`timer`/`run`/`cfg`/`help` + 已启用插件 `ResourceReader` | `ReadOnly`（0 审批） | 休眠插件返回 `ErrPluginDisabled`（0 进程）；过滤/分页默认限 30 条防爆上下文 | 返回结构化错误码与 `help://actions` 提示 | 纯只读（0 写盘） |
| 2 | `edit(uri)` 文档修改 | `HarnessGate` + `ExpectedHash` + WAL | **仅限非模板、非封存、设计态 `.md` 笔记** | 随 `ApprovalMode` | **硬拦截 `.csv`/`.tsv`/`.pdf`/图片（`ErrReadOnlyNonNoteTarget`）**、模板目录、已封存文档、`ModeLab`、`PolicyAbortOnPinned` | 草稿先静默落盘同步；冲突返回最新哈希供重算；Undo 归入 100 步环 | 原 `.md`（原子写盘 + WAL） |
| 3 | `act(action, target)` 自动档 | `WorkspaceActionHost` (`WriteTierAuto`) | 计时器启停、Run 勾选、UI 导航/选中、导出触发 | 自动执行（0 弹窗） | 校验处理器就绪与参数合法；绝不越出当前 Vault | 返回明确中文失败提示 | 对应真实存储（0 影子文件） |
| 4 | `act(action, target)` 审批档 | `WorkspaceActionHost` (`WriteTierApproval`) | 试剂/动物/日程/图库/Vault 持久化变更、`cfg.set`（白名单） | 随 `ApprovalMode` | `cfg.set` 硬拦所有 API Key/Token；路径防 `..` 逃逸 | 审批卡拒绝可附意见引导重写 | `.asterlab/pantry.jsonl` / `gallery_meta.json` / `config.json` |
| 5 | `act` 高危不可逆档 | `run.unblind` / `vault.seal` | 盲态揭盲、21 CFR Part 11 实验封存 | **`ForceApproval`（永远强制人工确认）** | 即使 `ApprovalAutoEdit` / `ApprovalSessionSmart` 亦绝对不可跳过 | 取消即 0 变更，保留盲态/未封存态 | 审计链 + 签名封存文件 |
| 6 | `ask_user` 阻塞追问 | `tool_ask_user.go` | 多选/单选/自由输入澄清歧义（如多板歧义、实验方案分支） | 阻塞等待用户交互 | 绝不自动默认选中第 0 项（铁律 3） | 按 `Esc` 或「跳过」显式回报 `skipped=true` | 写入当前会话轨迹 |
| 7 | `@` 实体引用 | `Composer` + `queryNousReferences` | Vault 笔记/数据表/试剂/动物/插件 `ReferenceProvider` | 只读候选 | 中文 IME 组合期禁止误选与回跳光标 | 引用目标被删时提示失效芯片并允许移除 | 草稿芯片持久化于会话草稿 |
| 8 | 媒体/图表查看 | `OpenNousMediaLightbox` / `OpenNousZoomSVG` | `.png`/`.jpg`/`.webp`/`.svg` | 只读预览 | **绝不将图片/HTML 送入 `.md` 文本编辑器打开** | 解码失败展示克制错误卡 + 「系统打开」 | 仅读盘/内存解码 |

---

## 3. 中环内核与适配层设计

1. **补齐 `nousadapter/adapter.go` 写保护四件套**：
   ```go
   type DocProvider struct {
       // 新增只读保护判定回调，与 Shell.CanToggleNoteMode 共用唯一规则
       IsTemplate func(relPath string) bool
       IsSealed   func(relPath string) bool
       FlushDraft func() error // 审批提交前静默落盘未保存草稿，消除 ErrUnsavedDraft 误阻断
   }
   ```
   - `PreviewEdit` / `CommitEdit` 入口顺序硬校验：① `isEditableMarkdownNotePath(path)`（防写进 CSV/PDF/图片）→ ② `!IsTemplate(path)` → ③ `!IsSealed(path)` → ④ `!modeLab()` → ⑤ `FlushDraft()`（若存在未保存草稿）→ ⑥ `HarnessGate` + `PolicyAbortOnPinned`。
2. **智能只读上下文回写目标解析（解决 CSV 分析回写痛点）**：
   - 当激活页为 `.csv`/`.tsv`/`.pdf` 时，为 Action Dock 提供 `SuggestTargetMarkdownNotes(assetRelPath)`：优先取 `VaultIndex.BacklinksFor(assetRelPath)` 中的 `.md` 笔记，其次取同课题目录最近修改的 `.md` 笔记，供用户一键选定目标笔记回写，严禁静默选第 0 篇直接写！
3. **预热 `SessionManager` 消除首帧双切闪烁**：
   - 在应用初始化或首次空闲帧（非渲染期 `PostUI`）轻量初始化空壳 `SessionManager`（零网络请求、零模型加载），打开抽屉首帧直接命中多会话态，彻底消除 `asternous.go:1728` 首帧闪烁与 `OwnedWrites`。

---

## 4. 中环前端八维完备契约

1. **① `5+N` 状态机**：`Unauthenticated` / `Idle` / `Streaming` / `WaitingApproval(Normal | ForceApproval)` / `WaitingAskUser` / `ErrorBanner` / `OfflineReadOnly` / `SubagentDrillDown`；多会话聚合状态驱动右轨 `AsterOrb`（`OrbApproval` 优先于 `OrbThinking`）。
2. **② 交互、焦点与 IME**：
   - `restoreComposerFocus` 的延迟 `c.Post` 必须增加 `if ta.Composing() { return }` 守卫；
   - `@` 与 `/` 浮窗键盘导览（`↑/↓/Enter/Tab/Esc`）与中文 IME 严格隔离；
   - Composer 内部 `Esc` 与根层 Overlay（`/login` `/model` `/sessions` `/skills` `/mcp`）严格接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 单次单层退栈（按一次 `Esc` 绝不连消两层）。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - 右抽屉 `360px`（可拖拽调节范围 `320–560px`）：消息气泡、工具轨迹、Diff 预览与内联 `vizui` 科学卡片全部 `MinWidth(0) + Overflow(Clip)`，代码块与宽表自带 `ScrollX`；
   - 独立 `TabChat`：居中舒适阅读列宽（`MaxWidth 840px`），上方单行会话切换条 + 按钮一键回收到右抽屉；
   - 移动端 `402×874`：底部 Sheet / 全屏对话页，所有操作按钮命中区 `≥ 44dp`，输入框锚定软键盘正上方。
4. **④ 错误恢复与原子 Undo**：
   - 每次 AI `CommitEdit` 直接压入目标 `*vault.LiveDocument` 的 100 步 Undo 环（[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)），用户按 `Ctrl+Z` 一键完整撤销 AI 修改；AI 下一轮对话自动感知 `UserUndidAI` 通知避免重复覆盖用户已撤销内容。
5. **⑤ 文案与权威词汇红线**：零 `.asterml`、零 `DOOM_LOOP`/`blk-`/`SC-xx`、零英文原始工具名裸露于主标题（展示中文动作描述，技术参数折叠在轨迹详情内）。
6. **⑥ 单真源与生命周期**：`SessionManager` 统一托管全部 `ManagedSession`；所有会话共享同一 `WorkspaceBus`、`ReagentLookupService` 与凭据存储；关闭应用时 `Close()` 取消所有挂起 HTTP 流并刷盘会话草稿。
7. **⑦ 横向兄弟清扫清单**：
   | 兄弟表面 | 源码位置 | 对齐核查点 |
   |---|---|---|
   | 文件树 / 图库 / CSV 预览右键「发给 AsterNous 分析」 | `file_tree.go`, `file_preview.go`, `gallery` | 全由 [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md) 统一移交，幂等去重芯片 |
   | 块详情 Inspector「让 AI 修改」 | `internal/shell/asternous.go:580` | 复用 `BindNousSelection` + 清除挂起选区闭环 |
   | 插件 `ResourceReader` & `ReferenceProvider` | `pluginsdk/plugin.go:121,135` | 休眠插件 0 进程、启用插件无缝出现在 `@` 候选列表 |
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 明确不变量 | 覆盖回归测试 |
   |---|---|---|
   | **× CSV/PDF/模板/封存防写回** | 处于 `.csv`/`.pdf`/`templates/`/已封存 `.md` 时，AI `PreviewEdit`/`CommitEdit` 100% 硬拦截，原文件字节 0 改动 | `TestNousAdapter_BlocksCSVTemplateSealedAndModeLab` |
   | **× `ForceApproval` 不可绕过** | 即使处于 `ApprovalAutoEdit` 或 `ApprovalSessionSmart`，`run.unblind` 与 `vault.seal` 仍 100% 弹出阻塞审批卡 | `TestNousApproval_ForceApprovalCannotBeBypassed` |
   | **× `@` 引用 × 中文 IME 组合输入** | 键入 `@细胞` 拼音选词与补全回焦期间，零吞字、零误发送、零打断预编辑串 | `TestNousComposer_AtMentionAndIMEComposition` |
   | **× 右抽屉 ↔ `TabChat` 多会话切换** | 流式输出或挂起 `AskUser` 期间从右抽屉展开至 `TabChat` 再切回，流不断、状态不丢、不出现双输入框 | `TestNousSurface_DrawerToTabChatSeamlessHandoff` |
   | **× 编辑器未保存草稿 × AI 回写 × Undo** | 编辑器刚改字未落盘时批准 AI 修改，先保草稿再打补丁，按 1 次 `Ctrl+Z` 仅撤回 AI 修改保留人工草稿 | `TestNousCommit_FlushesDirtyDraftAndSingleStepUndo` |
   | **× 4 视口极端宽度** | `3.2K` / `1440` / `960` / `402` 下 `360px` 抽屉、审批 Diff 卡、`AskUser` 选项卡与内联 `vizui` 卡片零溢出 | `TestNousSurface_Responsive4Viewports` |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 内核 / 交互契约 |
|---|---|---|
| 零编造实测与明确溯源 | `SCI-001.1`, `SCI-004.1` | AI 严禁编造测量值、P 值、IC50 或未实测的活率；AI 推导建议必须携带单位并明确与原始 `.md` 实测观察区分 |
| 定量图 vs Mermaid 边界 | `SCI-004.2` | 定量曲线/孔板/统计结果必须路由至结构化可执行块（`FS-2026-005A–F`），仅示意/流程图允许走 `mermaid.render`（严格对齐 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)） |
| 不可绕过安全审批 | `SCI-003.3`, `SCI-005.3` | `run.unblind`、`vault.seal` 等操作强制 `ForceApproval` 弹出阻塞审批卡；对 CSV/PDF/模板/封存 `.md` 的写回 100% 硬拦截 |
| 冷静表达与单步撤销 | `SCI-002.5`, `SCI-005.2` | 隐藏 `.asterml`、`DOOM_LOOP`、`blk-`/`SC-xx` 等内部词；每次 AI `CommitEdit` 压入文档 Undo 环并支持 `Ctrl+Z` 完整撤销 |

- **验证场景**：AI 分析已上传 `.csv` 酶标仪读数后给出计算建议，点击「插入笔记」时若活跃标签为 `.csv`/封存文档则被硬拦截；用户批准写入 `.md` 后按 1 次 `Ctrl+Z` 仅撤回 AI 补丁而完整保留人工未保存草稿。

---

## 5. 端到端同步与原子 Undo
- AI 变更 `.md` 经 `HarnessGate` + `XC-2026-001` 原子落盘并触发 `VaultIndex.UpsertSource` 与 `SyncTabsWithVaultFiles`，实时同步分屏、日历与大纲；AI 变更 LabOps 经 `WorkspaceBus` 触发 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 广播刷新储藏室与动物房。

---

## 6. 分阶段里程碑
- **M1（只读与安全防线补齐）**：在 `nousadapter/adapter.go` 补齐 `IsTemplate`、`IsSealed` 硬拦截与 `FlushDraft` 静默前置落盘；落地 CSV/PDF 预览页 AI 结论写回目标 `.md` 显式选择器。
- **M2（交互零闪烁与 IME/Esc 收敛）**：预热 `SessionManager` 消除首帧跳动；修复 `restoreComposerFocus` 的 IME 竞态守卫；将 Composer 与根层 Overlay `Esc` 纳入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)；增加后台待审批会话直达高亮。
- **M3（多会话联测与 L2 审验）**：补全 6 项组合矩阵测试与 4 视口 × 4 主题 `@2x` 像素审验。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`AsterNous` `go test -race ./...` + `AsterLab` `go test -race ./internal/nousadapter/... ./internal/shell/...` + `nous_closed_loop_final_test.go` + 67/67 `WorkspaceBus` 动作契约对齐测试全绿。
- [ ] **L1 静态与渲染门禁**：`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` 0 违规、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：右抽屉 `360px`、独立 `TabChat`、移动端 `402×874` Sheet × 4 主题下 `@` 浮窗、`ForceApproval` 卡、`AskUser` 卡与内联科学卡片 `@2x` 截图逐张审验。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① `adapter.go` 防写 CSV 但漏防模板与已封存 `.md`；② 未保存草稿触发 `ErrUnsavedDraft` 英文硬报错；③ `ensureNous` 首帧双切；④ `restoreComposerFocus` 与 IME 潜在竞态；⑤ `Esc` 三处竞争 | `nousadapter/adapter.go:404,444`、`shell/asternous.go:1728,2755`、`AsterNous/ui/composer.go:207,262` | 对齐右键移交（`XC-2026-009`）、`Esc` 退栈（`XC-2026-010`）、最小补丁（`XC-2026-001`） | 待落 `TestNousAdapter_BlocksCSVTemplateSealedAndModeLab`、`TestNousComposer_AtMentionAndIMEComposition` | 本 RFC 立项并双向互链 `XC-2026-001/009/010` & `FS-2026-014/020` & `FE-2026-021` |
