# [XC-2026-011] 跨设备离线同步（局域网 TLS/QR + 云端 Beta）、防篡改拦截与同步冲突解决协议

- **状态**：`Audited · Ready for Review`（横切基础协议，同步冲突弹窗视觉与状态机变更前须交付 Prototype）
- **模板类型**：横切交叉架构协议（`XC-RFC` · Cross-Cutting）
- **为何独立拆分（触发全部 3 条拆分条件）**：
  1. **跨 ≥ 5 域共享机制**：同时横跨纯 `.md` 笔记与 `data/` 资产同步（`FS-2026-012` / `XC-2026-008`）、LabOps JSONL 合并（`FS-2026-015` / `FS-2026-017` / `XC-2026-003`）、设置中心同步配置与配对 UI（`FE-2026-021`）、全端两级反馈与冲突/安全阻塞模态框（`FS-2026-022`）以及 21 CFR Part 11 已封存文档/WORM 审计链保护（`FS-2026-009`）。
  2. **多表面数据一致性与安全红线**：同步写盘会同时触碰磁盘 `.md`、内存活跃编辑器缓冲区（`LiveDocument`）、`VaultIndex` 与 `pantry.jsonl`，且必须硬守私钥隔离、防回滚、防篡改与零文件树红标纪律。
  3. **独立完整协议与状态机**：涵盖局域网 TLS 配对票据、清单签名校验、`DigestCache + 304` 零磁盘轮询、三方冲突检测与「本机 / 对端 / 两份都保留」收敛引擎。
- **归属模块**：
  - 同步引擎内核：`AsterLab/prototypes/mygo-run/internal/syncengine/{sync.go, manifest.go, tamper.go, digest_cache.go, lan_protocol.go, lan_server.go, lan_client.go, lan_qr.go, pantry_merge.go, preview.go, webdav.go, onedrive.go, gdrive.go, oauth.go, pathnorm.go}`
  - 宿主调度与翻译：`AsterLab/prototypes/mygo-run/sync_host.go`
  - 壳层交互界面：`AsterLab/prototypes/mygo-run/internal/shell/{sync_modals.go, settings.go}`
- **对标标杆**：Syncthing / Obsidian Sync / iCloud Drive（局域网零云直连、Ed25519 防篡改验签、清晰并排冲突解决面板、零文件树红标污染）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 离线同步与冲突解决闭环** | `[~]` 已深审待批 | 局域网 TLS+QR/6 位码主力通道 + 云同步 Beta 折叠 + 防篡改硬拦截 + 并排冲突三选解决面板 | 2026-12-29 |
| **中环 · 内核与安全/UX 八维契约** | `8/8` 已深审 | 补齐冲突解决后活文档/标签页无损热重载、冲突「稍后处理」克制再召回入口、冲突差异高亮与 `pantry.jsonl` v2 合并联动 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 私钥绝对隔离断言、6 类防篡改/防回滚/WORM/Seal 攻击拦截单测、冲突三选落盘与活文档热刷测试、304 零读盘基准 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 桌面并排双卡 / 移动端竖排堆叠冲突面板 + 安全拦截弹窗（含折叠技术详情）4 主题 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-XC11-1** | **P0 冲突点击「稍后处理」后缺醒目但克制的再次唤起入口** | `internal/shell/sync_modals.go:319-331` | 用户在冲突解决面板点「稍后处理」或按 `Esc` 关闭后，文件树依铁律不贴丑陋红标；但桌面底部状态栏与移动端顶部目前缺少一个**单行克制状态胶囊（如 `2 项同步冲突待处理`）**供随时重新打开 `OpenSyncConflictModal(0)`，用户只能钻进「设置 → 同步」深层才能找回未决冲突。 |
| **G-XC11-2** | **P1 冲突解决「采用对端」后当前打开的编辑器未走无损同步** | `prototypes/mygo-run/sync_host.go` & `internal/shell/sync_modals.go:291-304` | 当用户正在编辑 `exp-a.md` 时发生同步冲突并在面板选择「采用对端版本」：磁盘文件被覆盖，但需确保活文档 `LiveDocument` 同步刷新（并把覆盖前的本机版本安全写入 100 步 Undo / `.asterlab/history` 备份），避免编辑器保存防抖把旧内存内容重新写回磁盘覆盖刚刚选中的对端版本！ |
| **G-XC11-3** | **P1 冲突预览仅给纯文本前段摘录，大文档末尾改动看不出差异** | `internal/shell/sync_modals.go:267-270` | `LocalPreview` / `RemotePreview` 仅展示文件开头静态摘录；如果两台设备分别修改了实验第 8 步末尾的读数，两张版本卡片的摘要看起来**完全一模一样**，用户无法判断该选本机还是对端！必须改为「首个真实差异行附近的上下文摘录（带 `+ / -` 行标记或变化行号）」。 |
| **G-XC11-4** | **P1 移动端非 Wi-Fi 大图按需下载与冲突清理边界** | `prototypes/mygo-run/sync_host.go:59-70, 95-98` | `currentNetworkMetered()` 在缓存 `networkMeteredKnown` 后**永不再刷新**（`:63` 一旦为 `true` 切回实验室 Wi-Fi 仍被误判为蜂窝计费网络，导致大图原件永远不下载），必须订阅网络变更事件或每次同步前刷新状态。 |
| **G-XC11-5** | **P1 `pantry_merge.go` 与 `XC-2026-003` v2 独立 `tx` 行未对齐** | `internal/syncengine/pantry_merge.go` | 当前 LabOps `StockLedger` 嵌在 `meta` 中，双端离线同时扣减同一试剂时 LWW 合并会丢一端流水（已由 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) 定位，本协议须协同实现按 `tx.ID` 并集归并 + `box`/`vivarium` 修订号合并）。 |
| **G-XC11-6** | **P2 同步模态框未接入 `LayerStack`** | `internal/shell/sync_modals.go:123, 389` | 需接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) `TierModalNested`，自动冻结底层 Tooltip 与画布交互并归位焦点。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-XC11-1** | 冲突被「稍后处理」后的常驻克制入口 | **(Recommended)** 严禁在文件树贴红标；仅在桌面底部状态栏左侧与移动端顶栏微胶囊展示中性单行按钮 `同步冲突 (N)`（无刺眼红底横幅），点击直接呼出冲突解决面板。 | 仅隐藏在「设置 → 同步」内（缺点：用户容易遗忘导致长期双端分叉）。 |
| **D-XC11-2** | 冲突卡片预览区展示内容 | **(Recommended)** 展示「修改时间（本地时区）+ 设备名 + 文件大小 + **首个差异块上下文摘录**（自动定位到本机与对端第一处不同内容并标出行号，限 8 行）」，同时提供「查看完整差异」轻展开。 | 仅显示文件前 200 字摘录（缺点：文档后半段改动完全看不出区别）。 |
| **D-XC11-3** | 「采用本机 / 采用对端」覆盖另一方版本时是否留安全后悔药 | **(Recommended)** 覆盖前一律先将落败版本归档一份带时间戳快照至 `.asterlab/history/conflict-backup/`（受回收策略管理，不污染用户文件树与同步清单），并在轻提示中明确告知「已安全留存历史备份」。 | 直接永久删除落败方字节（缺点：科研原始记录一旦手滑点错不可找回）。 |

---

## 1. 核心协议与安全红线（Single Source of Truth）

### 1.1 通道优先级与零污染隔离
1. **主力通道 · 局域网 TLS 直连 + QR / 6 位配对码**：
   - 配对票据 TTL `5min`，输错次数超限自动锁定配对；首次连接强校验 TLS 证书指纹，不匹配直接硬拦截并中文提示。
   - 轮询采用 `DigestCache` + HTTP `304 Not Modified`，无变更时实现**零磁盘读取**与零无效 UI 重绘。
2. **次级通道 · 云同步（Beta）**：
   - 支持 WebDAV（含坚果云限流适配）、OneDrive、Google Drive；在「设置 → 同步」默认折叠，绝不喧宾夺主干扰局域网直连主路径。
3. **绝对隔离不出本机的文件清单（Hard Security Denylist）**：
   - `.asterlab/keys/*.key.json`（Ed25519 私钥，仅交换公钥）；
   - `.asterlab/lan_tls.key.pem`、`sync_config.json`、`lan_peers.json`、`local.json`、`cache/`、`history/`、`tx/wal.jsonl`；
   - 任何 API Key / Bearer Token / WebDAV 密码 / OAuth 凭据仅存 `mygo.Secrets`，永不进入同步流。

### 1.2 六类防篡改与完整性硬拦截（Zero Silent Overwrite）
以下任一异常触发时，同步事务**立即中止写入、本地数据 100% 完好**，并调用 `OpenSyncAlertModal` 弹出居中克制安全拦截面板（严禁退化为容易被忽视的 3.5 秒轻提示）：
1. **`manifest_rollback`**：远端 `VaultRevision` 低于本机上次已同步版本（防重放/回滚攻击）；
2. **`worm_modify` / `worm_delete`**：远端试图修改或删除 `.asterlab/plan-snapshots/<sha256>.md` 或已封存只读实验；
3. **`seal_invalid`**：已封存实验（21 CFR Part 11 Seal）数字签名验签失败；
4. **`audit_chain_broken`**：对端 WORM 审计哈希链断裂；
5. **`manifest_signature`**：远端清单 Ed25519 签名校验不通过；
6. **`device_revoked` / `tls_mismatch`**：当前设备已被主机撤销授权或 TLS 指纹变化（弹窗提供单一「重新配对」直达设置 → 同步）。

### 1.3 三方冲突检测与解决协议
1. **冲突产生**：同路径 `.md` 在本机与对端相对共同基线哈希均发生修改且内容字节不同 → 写对端副本至隔离暂存区（**绝不在用户可见文件树生成裸冲突副本或贴红标**）并登记 `SyncConflictItem`，立即弹出居中冲突解决面板（桌面并排双卡 / `< 680` 竖排堆叠；多文件提供顶部步进胶囊）。
2. **三大清晰收敛动作**：
   - **采用本机版本**：保留本机 `.md`，递增修订号推送覆盖对端，落败对端版本留存 `.asterlab/history/conflict-backup/`；
   - **采用对端版本**：先备份本机版本至 `.asterlab/history/conflict-backup/`，原子替换磁盘 `.md` 并强制热刷新当前打开的编辑器缓冲区与 `VaultIndex`（杜绝旧内存防抖反覆写）；
   - **两份都保留**：本机保持原名，对端以清晰后缀 `<原名>（来自<对端设备名> <MM-DD HHmm>）.md` 落于同课题目录并纳入 `VaultIndex`。
3. **LabOps 结构化无冲突合并（协同 [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)）**：
   - `.asterlab/pantry.jsonl` 走字段级 + 独立 `tx.ID` 集合并集自动合并，双端离线分别领用试剂或称重动物不产生人工冲突弹窗且零丢账。

### 1.4 报错中文翻译铁律
- 面向用户的轻提示与安全弹窗**严禁直吐 Go/网络英文原始错**（如 `connectex`、`EOF`、`deadline exceeded`、`remote manifest revision rollback`），全部经 `formatSyncErrorZH` / `formatTamperAlertZH` 译为三段式中文，原始英文错误仅收纳在折叠的 `技术详情 ▸` 内供排错。

---

## 2. 反重复定义边界表（双向互链）

| 关联 RFC | 职责分工 |
|---|---|
| [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) | 文件树永不渲染冲突红标；同步落盘后由 `fsnotify` / `SyncTabsWithVaultFiles` 刷新树与打开标签页 |
| [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) / [`FS-2026-015`](FS-2026-015-pantry-reagents.md) / [`FS-2026-017`](FS-2026-017-vivarium-animals.md) | 定义 `pantry.jsonl` v2 独立 `tx` 行与 `box`/`vivarium` 修订号；本协议 `pantry_merge.go` 执行双端并集合并 |
| [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 承载「设置 → 同步」配置面板（局域网配对 QR/6 位码 + 折叠云同步 Beta + 大图下载策略） |
| [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 承载两级反馈视觉容器（同步完成走右上轻提示；冲突/安全拦截走居中中性模态框；「稍后处理」后走底栏克制胶囊） |
| [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) | 同步冲突/安全阻塞模态框注册于 `TierModalNested`，冻结底层画布与 Tooltip 并管理 `Esc` 与焦点归位 |

---

## 3. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`go test -race ./internal/syncengine/...` + `sync_host_lan_test.go` + `sync_continuity_test.go` 全绿。
- [ ] **L1 安全与冲突单测**：
  - `TestSyncSecurity_PrivateKeysNeverLeaveDevice`（验证全部私钥/凭据文件 100% 在 denylist）；
  - `TestSyncSecurity_BlocksAll6TamperAndRollbackVectors`（覆盖回滚/WORM/Seal/审计链/清单签名/TLS 指纹）；
  - `TestSyncConflict_ResolveRemoteReloadsActiveEditorWithoutClobber`（验证打开编辑状态下选「采用对端」不发生旧内存反覆写且备份本机）；
  - `TestSyncConflict_DiffSnippetShowsTailChange`（验证长文档末尾冲突精准定位差异摘录）；
  - `TestSyncNetwork_MeteredStatusRefreshesOnWiFiSwitch`（验证切回 Wi-Fi 后重新放行原图下载）。
- [ ] **L2 实机像素审验**：桌面并排双卡（含差异摘录与多冲突步进胶囊）、移动端 `402×874` 竖排冲突卡、防篡改阻塞弹窗（含折叠技术详情）在 4 主题下 `@2x` 截图逐张审验。

---

## 4. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 跨城域架构审计 | ① 冲突点「稍后处理」缺底栏克制再召回入口；② 选「采用对端」存在活跃编辑器旧草稿反覆写风险；③ 冲突预览只截文首看不出文末差异；④ `networkMeteredKnown` 缓存永不刷新；⑤ 同步弹窗漏接 `LayerStack` | `sync_modals.go:123,267,319`、`sync_host.go:63` | 对齐 LabOps 合并（`XC-2026-003`）、两级反馈（`FS-2026-022`）与 `LayerStack`（`XC-2026-010`） | 待落 `TestSyncConflict_*`、`TestSyncSecurity_*`、`TestSyncNetwork_*` | 按交叉拆分规则独立建档 `XC-2026-011` 并全网双向互链 |
