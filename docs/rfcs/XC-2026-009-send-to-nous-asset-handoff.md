# [XC-2026-009] 全表面右键「发给 AsterNous 分析」与 `vault://` 资产移交契约

- **状态**：`Partially Implemented (W3 Unified Handoff L1 Verified) · M2 Pending`（Wave 3 已落地 `internal/nousadapter/asset_handoff.go` 并统一接入 FileTree 文件+目录、Gallery 卡片、Lightbox 右键关闭叠加层与 CSV/PDF 预览；`D-XC09-1` 已按推荐落地，`D-XC09-2/3` 待续）
- **模板类型**：横切交叉机制（`XC-RFC` · 全产品 AI 入口与移交唯一权威契约，**严禁在任何关联业务 RFC 中重复定义**）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/shell/{asternous.go, file_tree.go, file_preview.go, shell.go, right_drawer.go}`
  - `AsterLab/prototypes/mygo-run/{sci_camera_view.go, vault_host.go}`
  - `AsterLab/prototypes/mygo-run/internal/nousadapter/asset_handoff.go`（Wave 3 统一 `vault://` 移交与重命名同步模块）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "文件树/灯箱统一发给 AsterNous 移交协议已过 L1；待 M2 补齐目录摘要配额与只读页写回选单。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "D-XC09-2"
    question: "右键课题文件夹或 data/ 发给 AsterNous 时如何序列化？"
    options:
      - "推荐：目录级 vault:// 芯片 + 自动附带目录结构摘要配额"
      - "递归塞入全部文件内容"
  - id: "D-XC09-3"
    question: "分析只读 CSV/图片后点击 AI「写入笔记」的目标选择？"
    options:
      - "推荐：绝不改写原文件，弹出 1 步轻量目标笔记选单"
      - "固定写入当前最后打开的笔记"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 全表面统一入口与只读守卫** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：`BuildNousAssetHandoff` / `BuildNousAssetHandoffWithSurface`、`ValidateNousAssetHandoff` 与 `SyncVaultURIOnRename` 已统一接入 FileTree（文件+文件夹，保留 W2 封存守卫）、Gallery 卡片、Lightbox（先收起全屏叠加层再开抽屉，`D-XC09-1`）与 CSV/PDF 预览。**待做（M2）**：目录配额摘要（`D-XC09-2`）与只读回写目标选择 Popover（`D-XC09-3`） | 2026-12-30 |
| **中环 · 协议与接口契约** | `8/8` 已深审 | 盘清 6 项跨表面真实源码缺口（灯箱缺入口、文件夹右键缺入口、右抽屉 `right_drawer.go:1303` 违规明面放按钮、重命名/删除后已挂草稿芯片变死链、AsterNous 未配置模型时未给诚实引导） | 2026-12-29 |
| **内环 · L1 跨表面对抗验收** | `[x]` W3 核心已通过 | `internal/nousadapter/asset_handoff_test.go`（`TestBuildNousAssetHandoff_CanonicalURIsAndSanitization` / `TestBuildNousAssetHandoff_RejectsTraversalAndSidecar` / `TestSyncVaultURIOnRename`）+ `internal/shell/csv_lightbox_w3_test.go`（`TestFileTree_FolderAndFileUnifiedNousHandoffWithSealGuard` / `TestLightbox_PointerCenteredZoom8xAndLayerStackEsc`）`-race` 全绿 | 2026-12-30 |

---

## 1. 拆分触发依据、现有代码缺口审计 & 待拍板设计决策

### 1.1 为何必须自动拆分为独立 `XC-2026-009`
满足 `WORKFLOW_AND_RELEASE.md` §1.5.5 **条件 1（跨 ≥ 2 个产品域的共享机制）与条件 2（多表面控制权收敛）**：
- `AGENTS.md` 铁律 5 明确要求「发给 AsterNous 分析」统一收敛进右键上下文菜单、严禁明面顶栏按钮墙。该动作横跨 **3 大域 × 6 个独立 UI 表面**（文件树、标签栏、全局图库/灯箱、CSV/PDF 只读预览、编辑器正文选区、AsterNous 抽屉与独立 Tab），共用同一套 `SendFileToNous`、`vault://` URI 规范、幂等芯片去重与 `ErrNousInsertReadOnlyTarget` 只读防写回守卫。

### 1.2 真实源码审计缺口清单（覆盖全部 6 个调用表面）

| 表面 / 源码位置 | 现状 | 真实缺口 / 违背规范项 | 严重度 |
|---|---|---|---|
| **文件树（`file_tree.go:1611`）** | 全部叶子文件右键已有 `发给 AsterNous 分析` | **文件夹节点右键（`file_tree.go:1260-1357`）完全缺失「发给 AsterNous 分析」**！用户想让 AI 综合分析整个课题目录或 `data/Fig1/` 文件夹下的实验记录与数据表时无入口（违背 `PRODUCT_AND_UX.md` §2「右键文件、文件夹或预览区即可干净触发」）。 | **P0** |
| **科研图库与灯箱（`sci_camera_view.go:2587, 3536`）** | 图库网格卡片右键已有 `发给 AsterNous 分析` | **全屏灯箱内完全缺失「发给 AsterNous 分析」**（既无右键菜单也无 `⋯` 入口），用户在灯箱放大看完条带想发给 AI 必须先关灯箱再找回卡片右键；且从图库 Tab 或灯箱触发后，若灯箱是全屏 Overlay，打开右侧 AsterNous 抽屉会被灯箱遮住（用户以为点了没反应）！ | **P0** |
| **右抽屉资产面板（`right_drawer.go:1303`）** | 直接在资产面板明面渲染 `components.Button("发给 AsterNous 分析", ...)` | 与其它 5 表面“收归右键上下文菜单”的极简纪律不统一，需核查是否保留为右抽屉次级上下文入口还是收进 `⋯` 菜单。 | **P2** |
| **CSV / PDF 预览与标签栏（`file_preview.go:352`, `shell.go:2535`）** | 顶栏零 AI 按钮，右键菜单已有 `发给 AsterNous 分析`；`asternous.go:672` 拦截向只读文件插入 | ① **从只读 CSV 预览发给 AsterNous 后，用户在右抽屉得到分析结论点击「插入到笔记」时仅报错 `当前页为只读文件，请先切换到实验笔记再插入`**，缺少一步到位选择「插入到引用此 CSV 的反向链接笔记 / 最近打开笔记 / 新建分析笔记」的闭环引导；② 未传入预览页当前已知的编码/维度上下文。 | **P1** |
| **重命名 / 删除后的草稿芯片一致性（`asternous.go:618-655`）** | `SendFileToNous` 把 `vault://<norm>` 存入 `store.DraftRefTokens` 并做 URI 幂等去重、自动聚焦输入框 | ① **当文件被重命名或移动（`FS-2026-012` / `XC-2026-008`）时，`DraftRefTokens` 中已挂的 `vault://<oldRel>` 芯片不会同步更新**，发送给 Agent 直接报文件不存在；② 文件被删除后草稿芯片未标失效或清理；③ 文件夹路径若用 `vault://<dir>` 需要明确区分文件与目录前缀或元数据 `IsDir`。 | **P0** |
| **未配置 LLM / 插件离线时的冷态体验** | `SendFileToNous` 直接打开右抽屉并写入预设引导词 `"请帮我分析这份文件："` | 若用户尚未在设置中配置任何模型 API Key / 本地模型，右抽屉打开后只看到已塞入的芯片却无法发送，应以克制单行提示引导一键跳设置页（`FE-2026-021`）且**保留已附加芯片不丢失**，配置完回来直接发送。 | **P1** |

### 1.3 待拍板设计决策（需用户确认）

1. **【决策 D-XC09-1】`[x]` 已按推荐落地（W3）· 从全屏灯箱触发「发给 AsterNous 分析」时的窗口编排**
   - **已落地**：全屏灯箱 `OnContextMenu` 触发「发给 AsterNous 分析」时先平滑收起灯箱叠加层，再附带 `vault://` 芯片打开右侧 AsterNous 抽屉并聚焦输入框（见 `internal/shell/lightbox_layer.go`、`sci_camera_view.go` 与 `TestLightbox_PointerCenteredZoom8xAndLayerStackEsc`）。
   - **备选方案**：灯箱保持打开，右侧叠一层浮窗抽屉（窄屏易严重挤压）。
2. **【决策 D-XC09-2】右键课题文件夹 / `data/` 目录触发「发给 AsterNous 分析」时如何序列化负载？**
   - **推荐方案（目录级 `vault://<dir>/` 芯片 + 自动附带目录结构摘要配额）**：
     - URI 尾部带 `/` 明确标识目录（`vault://ExoGel-DM/data/Fig1/`），Kind 标为 `"vault_dir"`；
     - Agent 工具链读取目录芯片时先列出文件清单（上限 100 项）再按需读具体文件，严禁一次把目录下 500MB 文件全塞进上下文导致 Token 爆炸。
   - **备选方案**：仅展开该目录下前 5 个 `.md`/`.csv` 文件作为多个独立芯片附加。
3. **【决策 D-XC09-3】分析只读 CSV / 图片后，用户点击 AI 回复的「写入笔记」时的目标选择**
   - **推荐方案（绝不静默改写 CSV，弹出 1 步轻量目标选择 Popover）**：
     - 若当前活动 Tab 是只读预览（`.csv`/`.pdf`）或图库：按优先级列出 ① 反向引用该资产的 `.md` 实验笔记、② 另一分屏中正打开的 `.md` 笔记、③ 最近打开的 `.md` 笔记、④「新建分析记录 `.md`」，用户点击即精准追加并自动跳至写入位置；
     - 保持 `ErrNousInsertReadOnlyTarget` 作为底层不可绕过的硬守卫（严禁任何代码路径向 `.csv`/`.tsv`/`.pdf`/图片写回 Markdown）。
   - **备选方案**：维持当前纯报错提示，要求用户手动切到 `.md` 标签后再点插入。

---

## 2. 边界划分与关联域双向互链矩阵

| 关联 RFC | 表面 | 触发触点（严格统一文案「发给 AsterNous 分析」） | 严禁项 |
|---|---|---|---|
| [FS-2026-012](FS-2026-012-filetree-tabs-splitpane.md) | 文件树（文件 + 文件夹）& 标签栏 | 叶子文件右键、课题/`data/` 目录右键、文件标签右键 | 严禁放顶栏明面按钮 |
| [FE-2026-013](FE-2026-013-gallery-and-lightbox.md) | 科研图库 & 全屏灯箱 | 图库网格卡片右键、灯箱画布右键 / `⋯` 菜单 | 严禁放图库/灯箱顶栏明面按钮墙 |
| [FS-2026-014](FS-2026-014-csv-preview-and-nous-handoff.md) | CSV/TSV/XLSX/PDF 只读预览 | 表格/卡片任意区域右键上下文菜单 | 严禁放预览页顶栏 |
| [FE-2026-001](FE-2026-001-editor-context-menu.md) | 文档编辑器正文选区 | 选中文本/科学块右键「发给 AsterNous 分析」 | 走 `BindNousSelection` |
| [XC-2026-008](XC-2026-008-asset-path-and-media-archive.md) | 资产路径与重命名协议 | 提供规范 `relPath` 并在重命名/删除时回调同步草稿芯片 | 不在外部自造 URI 拼接 |
| `FS-2026-023` | AsterNous 智能体界面 | 接收移交请求、展示芯片、渲染模型引导、执行只读防回写与目标笔记插入 | 不重复定义上游 6 表面菜单规范 |

---

## 3. 统一移交契约与 Go 接口

```go
type NousHandoffKind string

const (
    NousHandoffFile      NousHandoffKind = "vault"      // 单文件：vault://<normRelPath>
    NousHandoffDir       NousHandoffKind = "vault_dir"  // 文件夹：vault://<normRelPath>/
    NousHandoffSelection NousHandoffKind = "selection"  // 编辑器选区片段
)

type NousHandoffRequest struct {
    Kind         NousHandoffKind
    RelPath      string // 经 XC-2026-008 NormalizeAssetRelPath 归一化
    Selection    string // 仅 Kind == NousHandoffSelection 时有效
    SourceSurface string // "file_tree" | "tab_bar" | "gallery" | "lightbox" | "file_preview" | "editor"
    CloseOverlay func() // 若源自全屏 Overlay（如灯箱），打开抽屉前平滑收起防遮挡
}

// SendToNous 是全产品 6 大表面的唯一移交入口：
// 1. 按 URI 幂等去重：重复发送同一文件不堆叠重复芯片、不重复拼接文本，仅重新打开抽屉并 FocusComposer；
// 2. 草稿为空时预填克制提示（文件："请帮我分析这份文件：" / 目录："请帮我综合分析该目录中的实验与数据："），草稿非空时零覆盖用户已打文字；
// 3. 移动端打开底部 MobileNousSheet，桌面端展开右侧 AsterNous 抽屉（若独立 TabChat 已激活则直接聚焦该 TabChat）。
func (s *Shell) SendToNous(req NousHandoffRequest)

// SyncNousDraftAssetRename / Remove 由 XC-2026-008 重命名/删除事件调用，保证草稿芯片零死链。
func (s *Shell) SyncNousDraftAssetRename(oldRel, newRel string)
func (s *Shell) MarkNousDraftAssetDeleted(rel string)
```

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 只读溯源移交 | `SCI-001.1`, `SCI-004.1`, `SCI-005.3` | 移交 `vault://` 资产必须保留原文件路径、单位表头、Schema 与 SHA-256 溯源；AI 仅只读读取 `.csv`/`.pdf`/封存文档，严禁静默写回原始观测数据 |
| 克制入口 | `SCI-005.2` | 全表面统一收敛于右键「发给 AsterNous 分析」（顶栏零 AI 按钮墙），幂等去重芯片 |

---

## 4. 跨表面不变量与六轴组合防冲突矩阵

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 6 大表面入口一致性** | 文件树（含目录）、标签栏、图库卡片、灯箱、CSV/PDF 预览、编辑器选区 100% 统一文案「发给 AsterNous 分析」，顶栏零明面按钮墙 | `TestXC09_AllSurfacesUnifiedMenuNoHeaderBloat` |
| **× 幂等去重与已有草稿保护** | 连续两次对同一 CSV 发送仅保留 1 枚芯片并重新聚焦输入框；输入框已有用户草稿时附加新芯片绝不覆盖用户文字 | `TestXC09_IdempotentChipAndPreserveUserDraft` |
| **× 全屏 Overlay（灯箱）编排** | 从全屏灯箱触发发送自动收起灯箱并展开右侧 AsterNous 抽屉（移动端弹 Sheet），焦点精准落入输入框 | `TestXC09_LightboxHandoffClosesOverlayAndFocuses` |
| **× 只读文件防回写铁律** | 活动页为 `.csv`/`.tsv`/`.pdf`/图库时，底层 `validateActiveNoteForInsert()` 恒拦截写回只读文件，并通过目标选择引导写入合法 `.md` | `TestXC09_ReadOnlyTargetInsertBlockedAndGuided` |
| **× 资产重命名 / 删除同步** | 芯片挂在草稿尚未发送时重命名原 CSV/图片，草稿芯片 URI 自动更新至新路径；删除原文件则标注已失效提示 | `TestXC09_RenameAndDeleteUpdatesStagedChips` |
| **× 多会话与独立 `TabChat` / 移动端** | 若用户已将 AsterNous 展开为独立 `TabChat` 并处于分屏中，发送动作直接附加到当前活跃会话并聚焦，不强行再开冗余右抽屉 | `TestXC09_ActiveTabChatRoutingAndMobileSheet` |

---

## 5. 内环：跨表面验收门禁

- [ ] **L1**：`go test -race ./internal/shell . -run "TestXC09_|TestNousUXPolish_|TestPolyglot"` 全绿。
- [ ] **L1**：`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规；静态断言顶栏不出现明面 `发给 AsterNous 分析` 按钮。

---

## 6. PDCA 进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 域 C 交叉审计 | 「发给 AsterNous 分析」横跨 6 表面，存在文件夹与灯箱漏入口、灯箱遮挡抽屉、重命名致草稿芯片断链、只读回写缺目标引导等跨表面问题 | `file_tree.go:1260`、`sci_camera_view.go:3536`、`asternous.go:618,672` | 统一对齐文件树/标签栏/图库/灯箱/预览/编辑器 6 表面 | 待落 `TestXC09_*` 6 项对抗用例 | 依据 §1.5.5 拆出 `XC-2026-009` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 统一移交落地**：新增 `internal/nousadapter/asset_handoff.go`（`BuildNousAssetHandoff`、`BuildNousAssetHandoffWithSurface`、`ValidateNousAssetHandoff`、`SyncVaultURIOnRename`），打通 `file_tree.go`（文件+文件夹，保留 W2 Seal 守卫）、`file_preview.go`、Gallery 卡片与 Lightbox 右键菜单 | — | `asset_handoff.go` / `file_tree.go` / `file_preview.go` / `sci_camera_view.go` / `lightbox_layer.go` | `TestBuildNousAssetHandoff_CanonicalURIsAndSanitization`、`TestBuildNousAssetHandoff_RejectsTraversalAndSidecar`、`TestSyncVaultURIOnRename`、`TestFileTree_FolderAndFileUnifiedNousHandoffWithSealGuard` | `D-XC09-1` 标 `[x]`；状态升为 `Partially Implemented (W3 Unified Handoff L1 Verified) · M2 Pending` |
