# [XC-2026-011] 跨设备离线同步（局域网 TLS/QR + 云端 Beta）、防篡改拦截与同步冲突解决协议

- **状态**：`Implemented · L1 Verified (Pending L2)`（Wave 0 + Wave 2 已修复 G-XC11-1/2/3/4/6 与 D-XC11-1/2/3；**Wave 3 已补齐 `pantry_merge` v2 `G-XC11-5` 独立 `tx` 行与修订号/墓碑交换律合并**；原型见 [`prototypes/proto-sync-conflict-diff.html`](prototypes/proto-sync-conflict-diff.html)）
- **模板类型**：横切交叉架构协议（`XC-RFC` · Cross-Cutting）
- **为何独立拆分（触发全部 3 条拆分条件）**：
  1. **跨 ≥ 5 域共享机制**：同时横跨纯 `.md` 笔记与 `data/` 资产同步（[`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) / [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)）、LabOps JSONL 合并（[`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) / [`FS-2026-015`](FS-2026-015-pantry-reagents.md) / [`FS-2026-017`](FS-2026-017-vivarium-animals.md)）、设置中心同步配置与配对 UI（[`FE-2026-021`](FE-2026-021-settings-and-model-hub.md)）、全端两级反馈与冲突/安全阻塞模态框（[`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md)）以及 21 CFR Part 11 已封存文档/WORM 审计链保护（[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) / [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)）。
  2. **多表面数据一致性与安全红线**：同步写盘会同时触碰磁盘 `.md`、内存活跃编辑器缓冲区（`LiveDocument`）、`VaultIndex` 与 `pantry.jsonl`，且必须硬守私钥隔离、防回滚、防篡改与零文件树红标纪律。
  3. **独立完整协议与状态机**：涵盖局域网 TLS 配对票据、清单签名校验、`DigestCache + 304` 零磁盘轮询、三方冲突检测与「本机 / 对端 / 两份都保留」收敛引擎。
- **归属模块**：
  - 同步引擎内核：`AsterLab/prototypes/mygo-run/internal/syncengine/{sync.go, manifest.go, tamper.go, digest_cache.go, lan_protocol.go, lan_server.go, lan_client.go, lan_qr.go, pantry_merge.go, preview.go, webdav.go, onedrive.go, gdrive.go, oauth.go, pathnorm.go}`
  - 宿主调度与翻译：`AsterLab/prototypes/mygo-run/{sync_host.go, vault_host.go}`
  - 壳层交互界面：`AsterLab/prototypes/mygo-run/internal/shell/{sync_modals.go, shell.go, commands_registry.go, settings.go}`
- **对标标杆**：Syncthing / Obsidian Sync / iCloud Drive（局域网零云直连、Ed25519 防篡改验签、清晰并排冲突解决面板、零文件树红标污染）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "离线同步冲突备份、状态栏克制入口与 pantry 合并已全闭环并通过 L1，待真机签收。"
rings:
  outer: done
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 0
ceo_decisions: []
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 离线同步与冲突解决闭环** | `[x]` L1 已全闭环 | **已做（W0/W2）**：修复 `Evict` 先于重载（G-XC11-2）、首差异块摘录（G-XC11-3）、网络计费状态刷新（G-XC11-4）、`LayerStack` 注册（G-XC11-6）、覆盖前 `.asterlab/history/conflict-backup/` 备份（D-XC11-3）与桌面/移动状态栏克制 `同步冲突 (N)` 胶囊（D-XC11-1）。**已做（Wave 3）**：完成 `pantry_merge` v2 独立 `tx` 行并集与 `revision`/`updatedAt`/`deleted` 墓碑合并，兼容混部提升 v1 `meta.stockLedger`（G-XC11-5，协同 `XC-2026-003`） | 2026-12-30 |
| **中环 · 内核与安全/UX 八维契约** | `8/8` 已深审 | 实查发现并修复设计：`Evict` 抢在 `resetLiveDraftCachesForFile` 前导致热重载失效、补齐差异块提取/网络监听/v2 合并接口与六轴矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` 已全通过 | `sync_host_p0_test.go` + `TestSyncConflict_DiffHunkShowsTailChangeWhenHeadMatches` + `TestXC010_SyncModalsLayerStackRegistrationAndBlocking` + **Wave 3 `internal/syncengine/pantry_merge_v2_test.go`（`TestMergePantryJSONLV2UnionTxAndRevisionTombstones` / `TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger`）** + `internal/syncengine` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 桌面并排双卡 / 移动端竖排堆叠冲突面板 + 安全拦截弹窗（含折叠技术详情）4 主题 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-XC11-1** | **P0 冲突点击「稍后处理」后缺醒目但克制的再次唤起入口** | `internal/shell/sync_modals.go:319-331` | 用户在冲突解决面板点「稍后处理」或按 `Esc`（`:123`）关闭后，文件树依铁律不贴红标；但桌面底部状态栏与移动端顶部目前缺少一个**单行克制状态胶囊（如 `同步冲突 (2)`）**供随时重新打开 `OpenSyncConflictModal(0)`（`:30`），用户只能钻进「设置 → 同步」深层才能找回未决冲突。 |
| **G-XC11-2** | **P0 冲突解决「采用对端」存在 `Evict` 早于热重载的实查顺序 bug** | `sync_host.go:1050-1060` & `vault_host.go:3253-3285` | `resolveSyncConflict("remote")` 先调用 `a.docStore.Evict(normTarget)`（`sync_host.go:1058`）删除了 `a.docStore.Docs[normTarget]`，**紧接着才调 `a.resetLiveDraftCachesForFile(normTarget)`（`:1060`）**；而 `vault_host.go:3264-3271` 恰恰从 `a.docStore.Docs[normRel]` 读取 `latestSrc`/`latestDoc`！结果 `latestDoc == nil && latestSrc == ""`，活跃编辑器的 `v.Doc` 与 `SyncDocEngineSource` 永远不会拿到新促进的对端内容，保存防抖还可能把旧内存反覆写磁盘！ |
| **G-XC11-3** | **P1 冲突预览仅给纯文本前段摘录，大文档末尾改动看不出差异** | `sync_host.go:1351-1395, 1457, 1461` & `internal/shell/sync_modals.go:135-136` | `extractConflictDocSummary` 仅截取文件前 6 行非空正文存入 `SyncConflictItem.LocalPreview`/`RemotePreview`（`internal/shell/shell.go:315-329`）；若两台设备分别修改实验第 8 步末尾读数，两张版本卡片的摘录**完全一模一样**。必须升级为「首个真实差异行附近的上下文摘录（带行号与 `+ / -` 标记）」。 |
| **G-XC11-4** | **P1 移动端非 Wi-Fi 大图策略缓存永不刷新** | `sync_host.go:36, 59-70, 577` | `currentNetworkMetered()` 在缓存 `networkMeteredKnown.Store(true)`（`:68`）后**永不再刷新**（`:63` 一旦为 `true` 切回实验室 Wi-Fi 仍被误判为蜂窝计费网络，导致 `pol.IsMeteredNetwork` 永远为 `true`、原图永不下载）。 |
| **G-XC11-5** | **P1 `pantry_merge.go` 与 `XC-2026-003` v2 独立 `tx` 行未对齐** | `internal/syncengine/pantry_merge.go:58` · `lan_server.go:648` · `sync.go:970` | 合并引擎虽已支持按 `tx_id`/`txId` 并集去重，但当前 `pantry.jsonl` 仍为 v1（`StockLedger` 嵌在 `meta` 内，且 `box`/`vivarium` 缺 `revision`），双端离线同时扣减同一试剂时 LWW 会丢流水；须协同 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 完成 v2 独立 `tx` 行与混部过渡合并。 |
| **G-XC11-6** | **P2 同步模态框未接入 `Shell.Layers` (`LayerStack`)** | `internal/shell/sync_modals.go:61, 350` · `commands_registry.go:200-219` | `s.Layers.Register` 尚未注册 `sync-conflict-modal` 与 `sync-alert-modal`，需接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) `TierModalNested`，自动冻结底层 Tooltip/画布交互并在关闭后归位焦点。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-XC11-1** | 冲突被「稍后处理」后的常驻克制入口 | **(Recommended)** 严禁在文件树贴红标；仅在桌面底部状态栏左侧与移动端顶栏微胶囊展示中性单行按钮 `同步冲突 (N)`（无刺眼红底横幅），点击直接呼出冲突解决面板。 | 仅隐藏在「设置 → 同步」内（缺点：用户容易遗忘导致长期双端分叉）。 |
| **D-XC11-2** | 冲突卡片预览区展示内容 | **(Recommended)** 展示「修改时间（本地时区）+ 设备名 + 文件大小 + **首个差异块上下文摘录**（自动定位到本机与对端第一处不同内容并标出行号，限 8 行）」，同时提供「查看完整差异」轻展开。 | 仅显示文件前 200 字摘录（缺点：文档后半段改动完全看不出区别）。 |
| **D-XC11-3** | 「采用本机 / 采用对端」覆盖另一方版本时是否留安全后悔药 | **(Recommended)** 覆盖前一律先将落败版本归档一份带时间戳快照至 `.asterlab/history/conflict-backup/`（受回收策略管理，不污染用户文件树与同步清单），并在轻提示中明确告知「已安全留存历史备份」。 | 直接永久删除落败方字节（缺点：科研原始记录一旦手滑点错不可找回）。 |

---

## 1. 核心协议、安全红线与 Go 接口契约

### 1.1 通道优先级与零污染隔离
1. **主力通道 · 局域网 TLS 直连 + QR / 6 位配对码**：
   - 配对票据 TTL `5min`（`sync_host.go:57` `lanPairingTicketTTL`），输错次数超限自动锁定；首次连接强校验 TLS 证书指纹，不匹配直接硬拦截并中文提示。
   - 轮询采用 `DigestCache` + HTTP `304 Not Modified`，无变更时实现**零磁盘读取**与零无效 UI 重绘。
2. **次级通道 · 云同步（Beta）**：
   - 支持 WebDAV（含坚果云限流适配）、OneDrive、Google Drive；在「设置 → 同步」默认折叠。
3. **绝对隔离不出本机的文件清单（Hard Security Denylist）**：
   - `.asterlab/keys/*.key.json`（Ed25519 私钥，仅交换公钥）；
   - `.asterlab/lan_tls.key.pem`、`sync_config.json`、`lan_peers.json`、`local.json`、`cache/`、`history/`（含 `conflict-backup/` 与 `pantry-v1-backup-*`）、`tx/wal.jsonl`；
   - 任何 API Key / Bearer Token / WebDAV 密码 / OAuth 凭据仅存 `mygo.Secrets`，永不进入同步流。

### 1.2 六类防篡改与完整性硬拦截（Zero Silent Overwrite）
以下任一异常触发时（`internal/syncengine/tamper.go:29` `TamperAlert`），同步事务**立即中止写入、本地数据 100% 完好**，并经 `formatTamperAlertZH`（`sync_host.go:256`）翻译后调用 `OpenSyncAlertModal`（`sync_modals.go:43`）：
1. **`manifest_rollback`**：远端 `VaultRevision` 低于本机上次已同步版本；
2. **`worm_modify` / `worm_delete`**：远端试图修改或删除 `.asterlab/plan-snapshots/<sha256>.md` 或 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) 已封存只读实验；
3. **`seal_invalid`**：已封存实验（21 CFR Part 11 Seal）数字签名验签失败；
4. **`audit_chain_broken`**：对端 WORM 审计哈希链断裂；
5. **`manifest_signature`**：远端清单 Ed25519 签名校验不通过；
6. **`device_revoked` / `tls_mismatch`**：当前设备已被主机撤销授权或 TLS 指纹变化（弹窗提供单一「重新配对」直达设置 → 同步）。

### 1.3 Concrete Go 接口契约（冲突差异 / 热重载握手 / 网络状态 / v2 合并）

```go
package syncengine // internal/syncengine/conflict_diff.go

// ConflictDiffLine 表示差异块中的单行，供桌面并排双卡与移动端竖排卡片渲染。
type ConflictDiffLine struct {
	LineNo int    `json:"lineNo"` // 1-based 原文件行号（空行占位为 0）
	Kind   string `json:"kind"`   // "context" | "removed" | "added"
	Text   string `json:"text"`
}

// ConflictDiffHunk 精确描述本机与对端第一处（或全部）差异窗口，根治 G-XC11-3。
type ConflictDiffHunk struct {
	FirstDiffLine int                `json:"firstDiffLine"` // 1-based；0 表示仅元数据差异
	TotalHunks    int                `json:"totalHunks"`
	LocalLines    []ConflictDiffLine `json:"localLines"`  // 限 8 行上下文（前 2 + 变更 + 后 2）
	RemoteLines   []ConflictDiffLine `json:"remoteLines"` // 限 8 行上下文
	Truncated     bool               `json:"truncated"`
}

// DiffHunkExtractor 比较本机与对端文本字节，输出首个真实差异块上下文与完整差异列表。
type DiffHunkExtractor interface {
	ExtractFirstHunk(localBytes, remoteBytes []byte, maxLines int) ConflictDiffHunk
	ExtractAllHunks(localBytes, remoteBytes []byte) []ConflictDiffHunk
}
```

```go
package main // sync_host.go & vault_host.go — 修复 G-XC11-2 热重载顺序 bug，显式对接 XC-2026-001

// EditorReloadOutcome 表示同步写回后活跃编辑器缓冲区的协同结果。
type EditorReloadOutcome uint8

const (
	ReloadApplied      EditorReloadOutcome = iota // 已通过 XC-2026-001 最小补丁/远端替换无损更新内存缓冲区
	ReloadNoActiveView                            // 当前未在任何分屏打开该文件，仅刷新 VaultIndex
	ReloadIMEQueued                               // 当前处于中文 IME 组合态，已入 XC-2026-001 pending patch 队列
	ReloadDirtyDeferred                           // 用户有未落盘的本地键入，先转冲突保护绝不静默丢稿
)

// EditorReloadHandshake 在 resolveSyncConflict("remote") 与后台同步落盘后调用。
// 强制顺序：① 备份落败版本 → ② 原子写磁盘 → ③ 重新解析并更新 docStore.Docs[normRel]
//           → ④ 经 XC-2026-001 Buffer.EditRemote / pending-patch 队列刷新活跃视图 → ⑤ 刷新 VaultIndex。
// 严禁在读取 latestDoc 前先调用 docStore.Evict(normTarget)！
type EditorReloadHandshake interface {
	BackupLoser(relPath string, loserBytes []byte, reason string) (backupRelPath string, err error)
	PromoteAndReload(relPath string, nextBytes []byte, rev string) (EditorReloadOutcome, error)
}

// NetworkStatusObserver 根治 G-XC11-4：替换 sync_host.go:36-70 的永久静态缓存。
type NetworkStatusObserver interface {
	IsMetered(ctx context.Context) bool // 每次同步周期开始时刷新，或由 OS 网络变更事件驱动失效
	RefreshNow() (metered bool)
	SubscribeChange(fn func(metered bool)) (unsubscribe func())
}

// PantryMergeV2Options 对齐 XC-2026-003，混部期间同时兼容 v1 meta.StockLedger 与 v2 独立 type:"tx" 行。
type PantryMergeV2Options struct {
	AllowV1LegacyLedger bool // 默认 true：自动把旧版 meta.StockLedger 提升为幂等 tx 行归并
	RespectTombstones   bool // 默认 true：按 revision 保留 box/vivarium Deleted 墓碑防止离线复活
}

func MergePantryJSONLV2(localData, remoteData []byte, opts PantryMergeV2Options) ([]byte, PantryMergeResult, error)
```

### 1.4 三方冲突检测与三大收敛动作
1. **冲突产生**：同路径 `.md` 在本机与对端相对共同基线哈希均修改且内容字节不同 → 写对端副本至隔离暂存区（**绝不在文件树贴红标**）并登记 `SyncConflictItem`（`internal/shell/shell.go:315`），弹出居中冲突解决面板（桌面并排双卡 / `< 680` 竖排堆叠；多文件顶部步进胶囊；原型见 [`prototypes/proto-sync-conflict-diff.html`](prototypes/proto-sync-conflict-diff.html)）。
2. **三大动作**：
   - **采用本机版本**：备份落败对端版本至 `.asterlab/history/conflict-backup/`，递增修订号推送覆盖对端；
   - **采用对端版本**：先备份本机版本至 `.asterlab/history/conflict-backup/`，走 `EditorReloadHandshake.PromoteAndReload` 原子替换磁盘并**安全热重载活跃编辑器缓冲区与 `VaultIndex`**（杜绝旧内存防抖反覆写，中文 IME 态自动排队）；
   - **两份都保留**：本机保持原名，对端以 `<原名> (来自 <对端设备名> <HH-mm>).md`（对齐 `sync_host.go:1076`）落于同课题目录并纳入 `VaultIndex`。
3. **LabOps 结构化无冲突合并（协同 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)）**：
   - `.asterlab/pantry.jsonl` 走 `MergePantryJSONLV2`（`lan_server.go:648`、`sync.go:970`），双端离线分别领用试剂或称重动物不产生人工冲突弹窗且零丢账。

### 1.5 报错中文翻译铁律
- 面向用户的轻提示与安全弹窗**严禁直吐 Go/网络英文原始错**，全部经 `formatSyncErrorZH`（`sync_host.go:273`）/ `formatTamperAlertZH`（`sync_host.go:256`）译为三段式中文，原始英文错误仅收纳在折叠的 `技术详情`（`sync_modals.go:429-462`）内供排错。

---

### 1.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 原始测量与库存零静默覆写 | `SCI-002.5`, `SCI-004.1` | 同步冲突必须弹出克制 Diff 解决模态框由人裁决，严禁 LWW 静默丢弃另一端的实验读数、减员记录或 `pantry.jsonl` v2 `tx` 扣减流水 |
| 封存完整性与防篡改 | `SCI-005.3` | 同步前后验证 TLS/哈希完整性，已封存实验与 WORM 审计链绝不允许被低版本或篡改副本静默覆盖 |

---

## 2. 横向兄弟清扫与反重复定义边界表（双向互链）

| 关联 RFC | 职责分工 |
|---|---|
| [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) | 定义活跃编辑器 `Buffer.EditRemote`、IME 排队与不抢焦热重载原语；本协议 `EditorReloadHandshake` 直接复用 |
| [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | 文件树永不渲染冲突红标；同步落盘后刷新树与打开标签页 |
| [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) / [`FS-2026-015`](FS-2026-015-pantry-reagents.md) / [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 定义 `pantry.jsonl` v2 独立 `tx` 行与 `box`/`vivarium` 修订号及墓碑；本协议 `pantry_merge.go` 执行双端并集合并 |
| [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) | 定义 21 CFR Part 11 Seal 签名、WORM 哈希链与 `plan-snapshots` 不可变规则；本协议同步前强制调用验签 |
| [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 承载「设置 → 同步」配置面板（局域网配对 QR/6 位码 + 折叠云同步 Beta + 大图下载策略） |
| [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 承载两级反馈视觉容器（同步完成走右上轻提示；冲突/安全拦截走居中模态框；「稍后处理」后走底栏克制胶囊） |
| [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) | `sync-conflict-modal` 与 `sync-alert-modal` 注册于 `TierModalNested`，管理 `Esc` 与焦点归位 |

---

## 3. 中环六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 外部/远端写入与活跃编辑**（正在编辑 A 文件时点「采用对端」或收到远端更新） | 先写磁盘并更新 `docStore.Docs[normRel]` 再走 `XC-2026-001` 刷新活跃视图（**禁止先 `Evict` 后重载**）；IME 拼字中自动排队不截断拼音 | `TestSyncConflict_ResolveRemoteReloadsActiveEditorWithoutClobber` |
| **2. × 长文档差异定位与 UI 高度稳定**（文末第 8 步读数冲突、20+ 个未决冲突） | 冲突卡片展示 `ExtractFirstHunk` 首个差异块（最多 8 行带行号），卡片高度有界可滚动；多冲突走顶部单行步进胶囊不撑爆弹窗 | `TestSyncConflict_DiffSnippetShowsTailChange` |
| **3. × LabOps 并发写入与 v1/v2 混部**（桌面 v2 与手机 v1 离线同时扣减同一试剂） | `MergePantryJSONLV2` 将旧 `meta.StockLedger` 与新 `type:"tx"` 按 `txId` 幂等并集归并，余量 0 丢失且满足交换律 | `TestSyncPantry_V2MergeCommutativeWithLegacyV1` |
| **4. × 容器边界与 Seal/WORM 保护**（远端企图改写已封存实验或 `plan-snapshots`） | 同步事务立即硬拦截中止，本地 100% 无损，弹居中 `OpenSyncAlertModal`（严禁退化为 3.5s Toast）；文件树 0 红标 | `TestSyncSecurity_BlocksAll6TamperAndRollbackVectors` |
| **5. × LayerStack / Undo / 稍后处理**（弹窗打开按 `Esc`、多模态叠加） | `Esc` 仅关最顶层同步模态并归位焦点；点「稍后处理」底栏显示克制胶囊 `同步冲突 (N)`；覆盖落败方必先留存 `history/conflict-backup/` | `TestSyncConflict_LaterPillAndLayerStackEsc` |
| **6. × 多视口与网络切换（`402×874` / 蜂窝↔Wi-Fi）** | `< 680` 自动竖排堆叠双卡；按钮 `MinHeight(48)` 达触控热区；蜂窝切回 Wi-Fi 后 `NetworkStatusObserver` 刷新为非计费并恢复原图下载 | `TestSyncNetwork_MeteredStatusRefreshesOnWiFiSwitch` |

---

## 4. 内环：双层验收门禁（L1 + L2）
- [x] **L1（Wave 0 + Wave 2 + Wave 3 全绿）**：`internal/syncengine` `-race` 全绿（含 `pantry_merge_v2_test.go` 的 `TestMergePantryJSONLV2UnionTxAndRevisionTombstones` 与 `TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger`，完成 `G-XC11-5`）；`sync_host_p0_test.go`、`TestSyncConflict_DiffHunkShowsTailChangeWhenHeadMatches`、`TestXC010_SyncModalsLayerStackRegistrationAndBlocking` 及既有 `TestSyncContinuity`/`TestAppResolveSyncConflictModes` 全绿。
- [ ] **L2 实机像素审验**：待 3.2K 真机像素审验（对照交互原型 [`prototypes/proto-sync-conflict-diff.html`](prototypes/proto-sync-conflict-diff.html)，4 主题 `@2x`）。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 跨域架构审计 | ① 冲突点「稍后处理」缺底栏克制再召回入口；② 冲突预览只截文首看不出文末差异；③ `networkMeteredKnown` 缓存永不刷新；④ 同步弹窗漏接 `LayerStack` | `sync_modals.go:135, 319, 350`、`sync_host.go:63, 1351` | 对齐 LabOps 合并（`XC-2026-003`）、两级反馈（`FS-2026-022`）与 `LayerStack`（`XC-2026-010`） | 待落 `TestSyncConflict_*`、`TestSyncSecurity_*`、`TestSyncNetwork_*` | 按交叉拆分规则独立建档 `XC-2026-011` 并全网双向互链 |
| 2026-12-30 / 实现级深审 | 实查发现 **`sync_host.go:1058` 先 `Evict` 后调 `resetLiveDraftCachesForFile`（`vault_host.go:3264`）导致热重载失效** | 两个函数对 `docStore.Docs` 存在生命周期假设倒置 | 统一收口 `EditorReloadHandshake`，链接 `XC-2026-001` 与 `XC-2026-012` | 强化 `TestSyncConflict_ResolveRemoteReloadsActiveEditorWithoutClobber` 并新增 `TestSyncPantry_V2MergeCommutativeWithLegacyV1` | 补齐 §1.3 Go 接口、§3 六轴矩阵与原型链接 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 0 + Wave 2 落地**：修复 `resolveSyncConflict("remote")` 重载顺序、末尾差异块摘录、网络计费状态刷新/TTL、`LayerStack` 注册、覆盖前 `.asterlab/history/conflict-backup/` 备份，并在 `shell.go` / `mobile.go` 挂接 `RenderSyncConflictStatusPill`（`◐ 同步冲突 (N)`）；`pantry_merge` v2 留 Wave 3 | — | `sync_host.go` / `sync_modals.go` / `shell.go` / `mobile.go` | `TestSyncHost_NetworkMeteredRefreshAndTTL_GXC114`、`TestSyncHost_ResolveConflictRemoteReopensBeforeReset_GXC112`、`TestSyncHost_ConflictBackupBeforeOverwrite_DXC113`、`TestSyncConflict_DiffHunkShowsTailChangeWhenHeadMatches`、`TestXC010_SyncModalsLayerStackRegistrationAndBlocking` | 标为 Partially Implemented · M2 Pending |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 `G-XC11-5` 闭环**：升级 `internal/syncengine/pantry_merge.go` 支持 `pantry.jsonl` v2 独立 `tx` 行按 `txId` 并集去重、混部自动提升 v1 内嵌 `meta.stockLedger`，并按 `revision` → 解析后 RFC3339 `updatedAt` → `deleted` 墓碑 → hash 严格交换律合并 | — | `internal/syncengine/pantry_merge.go` / `prototypes/mygo-run/pantry_store.go` | `TestMergePantryJSONLV2UnionTxAndRevisionTombstones`、`TestMergePantryJSONLMixedV1AndV2PreservesEmbeddedLedger` | 状态升为 `Implemented · L1 Verified (Pending L2)` |
