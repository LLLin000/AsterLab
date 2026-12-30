# [XC-2026-012] 21 CFR Part 11 电子签章、实验封存（Seal）、Ed25519 签名、WORM 审计哈希链与冻结计划快照统一协议

- **状态**：`Partially Implemented (W2 P0 + W3 JCS v2 L1 Verified) · M2 Pending`（Wave 2 已落地自定义 `data/` 与 Unicode 资产封存正则、原子 `0600` 密钥写入、分片审计 Fail-Closed、`recovery/trash` 与 `file_tree` 封存硬守卫及 `(final_lock)` 中文化；**Wave 3 已落地 RFC 8785 JCS `MarshalCanonicalJSON`、`SealExperimentV2` 与 v1/v2 向后兼容验签（`D-XC12-5`）**；OS 钥匙串/Argon2id 私钥托管 `D-XC12-1` 与追加式多签 `signatures[]` `D-XC12-4` 待 M2）
- **模板类型**：横切架构、合规与写保护仲裁协议（`XC-RFC` · 涉及封存确认对话框与篡改告警条，须附轻交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/vault/seal.go`（Ed25519 密钥、封存记录、WORM 哈希链与分片账本）
  - `AsterLab/prototypes/mygo-run/internal/syncengine/{tamper.go, manifest.go, sync.go}`（远端防回滚、签名校验、WORM 拦截与篡改告警）
  - `AsterLab/prototypes/mygo-run/internal/recovery/{history.go, trash.go, backup.go}`（`.asterlab/plan-snapshots/` 不可变快照与回收站/备份缺口）
  - `AsterLab/prototypes/mygo-run/internal/shell/{shell.go, settings.go, file_tree.go}`（封存只读门禁、告警展示与文件树操作守卫）
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{context_menu_spec.go, frozen.go, core_aliases.go}`（右键只读拦截与冻结版本哈希校验）
  - `AsterLab/prototypes/mygo-run/internal/runworkspace/model.go` + `AsterLab/prototypes/mygo-run/{vault_host.go, run_lifecycle_ui.go, sync_host.go}`
  - `AsterCore/asterdoc/envelope.go`（YAML `seal` / `plan_snapshot` 控制面与 `ExecutionLedger` 摘要）
- **关联横切与业务 RFC**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（写回补丁前 Seal 阻断） · [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)（LabOps 实体溯源与审计事件） · [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（自定义 `data/` 资产路径纳入封存范围） · [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md)（同步期防篡改/防回滚与 `TamperAlert` 仲裁） · [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`ModeSealedReadOnly` 孔板只读锁） · [`FS-2026-007`](FS-2026-007-calendar-three-views.md) · [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) · [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) · [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) · [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) · [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) · [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) · [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md)

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "封存硬守卫、Fail-Closed 审计链与 JCS v2 验签已过 L1；待拍板 OS 钥匙串私钥托管与多签链。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "D-XC12-1"
    question: "Ed25519 签署私钥如何跨平台离线安全托管？"
    options:
      - "推荐：OS 钥匙串优先 + Argon2id 加密信封兜底，绝对禁止同步"
      - "明文权限 0600 存本地磁盘"
  - id: "D-XC12-4"
    question: "是否支持「作者 + PI 复核」追加式多签章链？"
    options:
      - "推荐：升 SealSchemaVersion=2 追加 signatures[]，向后兼容 v1"
      - "保持单签模式"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 电子签章与 WORM 合规闭环** | `[~]` W2+W3 核心已落地 | **已做（W2）**：自定义 `data/`+Unicode/空格/括号资产封存、原子 `0600` 写私钥、审计 Fail-Closed 统一分片账本、`trash.go`/`file_tree.go` 封存硬守卫与 `final_lock` 中文化（`D-XC12-2/3`）。**已做（Wave 3）**：RFC 8785 JCS 规范化序列化 `MarshalCanonicalJSON`、`SealSchemaVersionV2 = 2` / `CanonicalizationRFC8785 = "rfc8785"`、`SealExperimentV2` 与 v1/v2 向后兼容验签（`D-XC12-5`）。**待做（M2）**：OS 钥匙串/Argon2id（`D-XC12-1`）、追加式多签 `v2`（`D-XC12-4`）与 `sealschema` 去重 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 9 项真代码缺口（明文私钥、审计链双轨分叉、`data/` 资产漏封、文件树/回收站零守卫、重命名撕裂 `.seal.json`） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` P0+JCS v2 已通过 | `internal/vault/seal_p0_test.go`（`TestSealP0_CustomDataDirAndUnicodeAssetRefs` / `TestSealP0_AtomicKeyWriteAndAuditFailClosed` / **`TestSealW3_MarshalCanonicalJSONRFC8785`** / **`TestSealW3_V1AndV2BackwardsCompat`**）+ `internal/recovery/trash_seal_test.go` + `shift_schedule_w2_test.go` `-race` 全绿；*待 M2 补多签/钥匙串测试* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口 × 4 主题下封存弹窗、只读徽章、验真异常横幅 3.2K `@2x` 实机截图审验待执行 | 2026-12-30 |

---

## 1. 拆分触发依据、现有代码缺口审计 & 待拍板设计决策

### 1.1 拆分触发依据（符合 §1.5.5 全部 3 条）
1. **跨 ≥2 个产品域共享机制**：`ExperimentSealRecord`、`.asterlab/audit_log*.jsonl` 哈希链与 `.asterlab/plan-snapshots/<sha256>.md` 被编辑器（`XC-001`）、日历（`007`）、台面执行（`009`）、文件树（`012`）、图库（`013`）、同步引擎（`XC-011`）、导出归档（`024`）、回收站与备份（`026`）与 AsterNous（`023`）共同消费。
2. **多表面控制权冲突 / 写保护仲裁**：已封存文档必须统一拦截人工编辑、拖拽改期、右键菜单、Agent `vault.seal`/写入、远端同步覆盖与回收站删除，禁止各表面各自判断 `sealed`。
3. **独立完整状态机与合规生命周期**：包含密钥生成/轮换 → 计划冻结 → 签名封存（含会签/复核含义）→ 完整性验真 → 篡改告警隔离 → 修订版继承（禁止原地解封）。

### 1.2 现有代码缺口审计（精确源码位置）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 合规风险 | 严重度 |
|---|---|---|---|
| **Ed25519 私钥存储与原子性** | `internal/vault/seal.go:197` 已生成 `ed25519` 密钥对并写 `pub.json` / `key.json`（权限 `0o600`） | ① 私钥以**明文 JSON**落盘在 `.asterlab/keys/<id>.key.json`，一旦 Vault 目录被网盘或备份打包即私钥泄露；② `os.WriteFile(privPath, privBytes, 0o600)` **非原子写入**（同文件 `pubPath` 用了 `WriteFileAtomic`），断电易留半截密钥 | **P0** |
| **审计账本双轨分叉 & 静默丢错** | `internal/vault/seal.go:553` (`AppendAuditEvent`) 写旧版 `audit_log.jsonl`，`seal.go:565` (`AppendDeviceAuditEvent`) 写分片 `audit_log.<device>.jsonl`，`seal.go:720` (`VerifyAllAuditChains`) 同时校验两类 | ① `EnsureSigningKey`（`seal.go:200`）仍写入旧版单文件账本，而 `SealExperiment`（`seal.go:400`）写入设备分片账本，**导致多设备同步时建钥事件仍发生链头冲突**；② 两处均用 `_, _ =` **静默丢弃写盘失败错误**，违反 21 CFR Part 11「无审计则不落盘」红线 | **P0** |
| **封存资产扫描覆盖不全** | `internal/vault/seal.go:104` 正则 `sealAssetRefRe` 匹配 `assets/[A-Za-z0-9_.\-/]+` 并计入 `SealedAssetDigest` | **漏掉自定义 `data/` 目录（`XC-2026-008`）、`![[...]]` 双链图片、含中文/空格路径及关联 `.asterlab/plan-snapshots/`**，被引用数据文件仍可在封存后被悄悄替换而验真仍显示通过 | **P0** |
| **文件树 / 回收站零 Seal 守卫** | `vault_host.go:1650, 1713, 3660`、`shell/shell.go:725, 824`、`asterdoc/context_menu_spec.go:735` 已做编辑与模式拦截 | ① `internal/shell/file_tree.go` **完全未引用 `IsDocumentSealed`**，用户仍可重命名/移动/删除已封存实验；② `vault_host.go:2721` 重命名时只迁移了 `sealedDocCache`，磁盘 `.seal.json` 内 `ExperimentRelPath` 仍是旧路径，**导致封存关系直接失联**；③ `internal/recovery/trash.go:31, 168` (`MoveToTrash` / `PurgeTrashItem`) **无 Seal/WORM 拦截**，可彻底销毁封存文档 | **P0** |
| **Schema 镜像重复 & 非 JCS 规范化** | `internal/syncengine/tamper.go:180` (`VerifySealBytesAgainstVault`)、`tamper.go:328` (`VerifyAuditChainBytes`) 与 `vault/seal.go:429` 并行校验 | ① `syncengine/tamper.go` 为避免循环依赖**复制了一整份 `sealRecordView` 与 `computeAuditEventHash`**，字段演进极易漂移；② `vault/seal.go:369` 直接用 Go `json.Marshal(payload)` 签名，**未声明 RFC 8785 (JCS) 规范化**，跨语言验签脆弱 | **P1** |
| **封存缓存语义模糊 & 主线程 I/O** | `vault_host.go:5304-5317` (`isDocumentSealed`) 命中缓存直接返回 bool，未命中调 `VerifyExperimentSeal` | ① `vault_host.go:5314` 在首次查 `isDocumentSealed` 时同步读取并 SHA-256 哈希整篇 `.md` 与所有附件，大附件场景阻塞 UI 渲染帧；② 把「正常有效封存」与「已封存但校验篡改异常」压成同一个 `true`，丢掉篡改状态徽章 | **P1** |
| **冻结计划快照与封存脱钩** | `vault_host.go:1953-1967` 与 `run_lifecycle_ui.go:2083` 调 `SavePinnedPlanSnapshot`（`recovery/history.go:258`）写 `.asterlab/plan-snapshots/<sha>.md`；`AsterCore/asterdoc/envelope.go:21-40` 定义 `EnvelopeSeal` 与 `PlanSnapshot` | ① `SealExperiment` 未校验当前文档引用的 `plan_snapshot` 文件是否完整存在并纳入 `SealedAssetDigest`；② `run_lifecycle_ui.go:2083` 写快照时用 `_, _ =` 吞掉了失败错误 | **P1** |
| **签署人身份与会签语义单薄** | `vault_host.go:5350` `defaultSealActor()` 直接取环境变量 `ASTERLAB_ACTOR`/`USERNAME`；弹窗（`vault_host.go:5556`）仅填自由文本签署人 | ① 未强制本地签署口令/生物识别二次确认；② 仅支持单条 `.seal.json` 覆写，不支持「作者提交 (`review`) → PI 复核会签 (`approval`) → 终稿锁定 (`final_lock`)」追加式多签名链 | **P2** |
| **同步篡改告警聚合与展示** | `syncengine/sync.go:130, 142, 154, 295, 387, 401, 414, 452` 完整采集 `TamperAlert`，经 `sync_host.go:203, 832, 1266` 传给 `shell/settings.go:1048, 3638` | 告警仅在设置页可见且无「导出篡改证据包 / 定位受影响文件 / 逐条核销」交互入口 | **P1** |

### 1.3 待拍板设计决策（`D-XC12-1..5`）

1. **【`D-XC12-1`】Ed25519 签署私钥如何安全托管，同时兼容纯离线跨平台？**
   - **推荐方案（OS 钥匙串优先 + Argon2id 加密信封兜底，绝对禁止同步私钥）**：桌面端优先存入系统钥匙串（Windows DPAPI / Credential Manager、macOS Keychain、Linux Secret Service）；无钥匙串环境（CLI / headless / 容器）采用用户签署口令派生的 Argon2id + AES-256-GCM 加密文件 `.asterlab/keys/<id>.key.enc.json`（原子写入）；并在 `syncengine` 排除列表中硬性排除 `*.key.json` 与 `*.key.enc.json`，仅同步 `*.pub.json` 公钥。
   - **备选方案**：继续明文保存在 `.asterlab/keys/`（风险：一次网盘同步或打包即永久失去不可抵赖性）。
2. **【`D-XC12-2`】审计日志写入失败时，封存/建钥/关键记录动作是否硬阻断（Fail-Closed）？**
   - **推荐方案（硬阻断 Fail-Closed + 统一写入分片账本）**：废除 `EnsureSigningKey`（`seal.go:200`）写旧版 `audit_log.jsonl` 的路径，全量新事件统一写入 `.asterlab/audit_log.<deviceID>.jsonl`；旧版 `audit_log.jsonl` 转为只读历史链保留验真。任何封存、建钥、撤销导出或会签前若 `AppendDeviceAuditEvent` 返回错误，**立即中止并原子回滚 `.seal.json`**，杜绝无痕签章。
   - **备选方案**：继续忽略审计错误（风险：磁盘满或权限异常时签章成功但无审计链）。
3. **【`D-XC12-3`】已封存实验被重命名、移动或删除时的仲裁规则？**
   - **推荐方案（原地禁止重命名/移动/删入回收站，仅允许「基于此创建修订版副本」）**：在 `file_tree.go`、`recovery/trash.go` 与 `vault_host.go` 全部接入统一 `VaultTrustGuard.CanMutate(relPath)`。若实验已封存，禁用重命名/移动/删除与回收站操作，只提供「复制为新修订草稿 (`repeat_of`/`supersedes`)」与「查看签章证书」。
   - **备选方案**：允许重命名并迁移 `.seal.json`（缺点：破坏既有 `ExperimentRelPath` 签名载荷与历史审计引用一致性）。
4. **【`D-XC12-4`】是否支持「作者 + PI 复核」追加式多签章链？**
   - **推荐方案（向后兼容的追加签名数组 `signatures[]` · 升 `SealSchemaVersion = 2`）**：单次封存仍兼容解析 `schemaVersion: 1` 的单签记录；`v2` 支持在不修改原文哈希的前提下追加 `review` → `approval` → `final_lock` 多条独立 Ed25519 签名（每条绑定各自 `keyId`、`meaning`、`sealedAt` 与可选备注），任意一条验签失败即整体标为 `SealStateTampered`。
   - **备选方案**：仅保留单签记录，多人审核退化为普通 Markdown 注释。
5. **【`D-XC12-5`】`[x]` 已按推荐落地（W3）· 跨语言/长期归档签名载荷切换至 RFC 8785 (JCS) 规范化 JSON**
   - **已落地**：`internal/vault/seal.go` 新增 `MarshalCanonicalJSON`（UTF-16 键序、禁 HTML 转义、ECMAScript 数字格式化、`-0 -> 0`）、`SealSchemaVersionV2 = 2`、`CanonicalizationRFC8785 = "rfc8785"` 与 `SealExperimentV2`，按 `schemaVersion` 向后兼容验签 `v1` 与 `v2`（见 `TestSealW3_MarshalCanonicalJSONRFC8785`、`TestSealW3_V1AndV2BackwardsCompat`）。
   - **备选方案**：继续依赖 Go struct 字段顺序（跨语言校验工具如 Python/Rust 易因键序差异误报篡改）。

---

## 2. 边界划分与关联域双向互链矩阵

> **单一权威原则（§1.5.5）**：本 RFC 是 AsterLab 电子签章、Seal 只读守卫、Ed25519 密钥托管、WORM 哈希链、篡改告警与 `plan-snapshots` 校验规则的**唯一权威来源**。下游业务 RFC 只描述自身 UI 入口与禁用表现，禁止重复定义签名算法、哈希规范或审计 JSONL 字段。

| 方向 | 关联 RFC | 边界与消费关系 |
|---|---|---|
| 上游依赖 | [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md) | 权威资产引用解析器（同时覆盖 `assets/`、自定义 `data/` 与 `![[...]]`），替代 `seal.go:104` 窄正则 |
| 上游依赖 | [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) | 任何外部写回补丁进入 `DocumentPatchCoordinator` 前调用本协议 `CanMutate(relPath)` 硬阻断 |
| 协同协议 | [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 同步引擎消费共享 `sealschema` 与 `TamperAlert`，远端覆盖/删除/断链由 `XC-011` 拦截并回报本协议状态机 |
| 消费方 | [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) | 孔板设计器依据本协议进入 `ModeSealedReadOnly`（禁笔刷/改孔/排孔，仅允许只读预览与导出） |
| 消费方 | [`FS-2026-007`](FS-2026-007-calendar-three-views.md) · [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) | 日历禁拖改已封存实验；Run 在首次实际执行时调用冻结计划快照并硬校验成功 |
| 消费方 | [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md) · [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | 文件树锁死封存文件重命名/删除；图库禁删/禁改被封存记录引用的原始图像与元数据 |
| 消费方 | [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) | 设置页提供密钥管理、审计链巡检与篡改告警台账；Shell 统一渲染只读锁徽章与轻提示 |
| 消费方 | [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | Agent 调 `vault.seal` 必须走人类确认审批卡，严禁静默签章 |
| 消费方 | [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) · [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md) | `.asterbundle` / RO-Crate / PDF 归档携带 `.seal.json` + 公钥 + 审计切片；回收站/备份强制遵循 `CanMutate` |
| 消费方 | [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md) | 封存实验关联的试剂扣减与动物房批次事件不可回改 |

---

## 3. 统一协议、外环 6 步回路与 Go 接口契约

### 3.1 外环 6 步合规回路（Places → Affordances → Connections）

| 阶段 | 界面触点（Places & Affordances） | 契约行为（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | 命令面板 `host-seal-doc`、文档顶栏锁图标、右键「签章与完整性」；Agent `vault.seal` 审批卡 | 仅限普通实验 `.md`（模板/CSV/PDF/未落盘草稿禁用）；存在未保存缓冲时先原子 `Flush()`，若编辑器在 IME 组合态先完成落字 |
| **2. 前置防呆** | 封存确认弹窗（签章含义：`review` / `approval` / `final_lock` + 签署人 + 资产清单预览） | 自动核验：引用资产全存在、关联 `plan_snapshot` 可读且哈希一致、当前设备签署密钥已解锁；任一缺失则禁用「确认封存」并列明缺件 |
| **3. 过程反馈** | 大附件（`>50 MB`）哈希计算超过 `300ms` 展示进度条（`已完成 N / M 个附件`），支持 `Esc` 取消 | 取消后 0 个 `.seal.json` 落盘、0 条审计污染；全过程在后台 goroutine 计算，UI 经 `c.Post` 刷新 |
| **4. 终态收敛** | 原子写入 `.seal.json` → **同步追加设备分片审计事件** → 刷新状态缓存 `SealStateValid` | 严格两阶段提交：审计事件写入失败立即删除刚生成的临时 `.seal.json` 并报错；成功后所有打开的分屏 Tab 退出 `ModeSource` 并锁为只读 |
| **5. ERP 可恢复错误** | 验签发现正文/附件哈希不匹配、公钥不一致、断链或私钥解锁失败 | 明确提示三要素：① 异常文件/原因 ② 本地原数据未被覆盖且已冻结保护 ③ 下一步动作（「查看差异报告」「导出篡改证据包」「前往设置校验账本」） |
| **6. 跨表面同步** | 文件树锁标、编辑器/分屏只读条、日历禁拖、Run 禁写、图库受保护标、回收站拒删、同步引擎 WORM 拦截 | 统一通过 `TrustStateBus` 广播 `SealStateChanged{RelPath, State}`，各表面无需轮询磁盘哈希 |

### 3.2 权威落盘与校验契约表（8 列）

| # | 操作 / 工件 | 权威路径 | Schema / 格式 | 签名 / 哈希规则 | 向后兼容 | 并发 / 同步策略 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 签署公钥 | `.asterlab/keys/<keyID>.pub.json` | JSON（含 `keyId`/`publicKeyHex`/`createdAt`） | Ed25519 32B 公钥十六进制 | `v1` 兼容 | 可跨设备同步，同名公钥冲突硬告警 | `TestXC012_KeyPubSyncConflict` |
| 2 | 签署私钥 | OS 钥匙串或 `.asterlab/keys/<keyID>.key.enc.json` | Argon2id + AES-256-GCM | 原子写 `0o600` | 只读迁移旧明文 `.key.json` | **严禁同步** | `TestXC012_EncryptedKeyStoreAtomic` |
| 3 | 实验封存记录 | `.asterlab/seals/<sha256(rel)[:16]>.seal.json` | `ExperimentSealRecord`（`v1`/`v2`） | `v2` 采用 RFC 8785 JCS + Ed25519 | 双栈验签 `v1` & `v2` | WORM 只追加会签，远端禁删禁覆 | `TestXC012_SealV1V2Compat` |
| 4 | 冻结计划快照 | `.asterlab/plan-snapshots/<sha256>.md` | 内容寻址纯 `.md` | 全文件 SHA-256 | 兼容回退读 `.asterlab/history/` | WORM 只增不删，跨端同步 | `TestXC012_PlanSnapshotIncludedInSeal` |
| 5 | 设备分片审计链 | `.asterlab/audit_log.<deviceID>.jsonl` | 每行一条 JSON `AuditEvent` | `seq` 连续 + `prevHash` + SHA-256 | 保留旧 `audit_log.jsonl` 只读验真 | 单设备单写者，零链头冲突 | `TestXC012_ShardedAuditNoConflict` |
| 6 | 远端同步清单 | `.asterlab/sync-manifest.json` | `SyncManifest` | `VaultRevision` 单调递增 + Ed25519 | `manifest.go` 现有字段 | 回滚即触发 `ErrManifestRollback` | `TestXC012_ManifestRollbackAndSig` |
| 7 | 封存文档守卫 | `VaultTrustGuard.CanMutate(relPath)` | 内存缓存状态枚举 | 首次异步验签后缓存 | 兼容 `Shell.IsDocumentSealed` | 监听 `fsnotify` 自动失效重验 | `TestXC012_RenameDeleteTrashBlocked` |
| 8 | 篡改告警证据包 | `<export>/tamper-report-<ts>.zip` | JSON + 受影响哈希清单 | 含本地审计链头哈希 | 无旧格式 | 只读导出，不包含私钥 | `TestXC012_TamperEvidenceExport` |

### 3.3 统一 Go 接口（消除 `vault` 与 `syncengine` 重复镜像）

```go
// 建议抽离零依赖共享包: AsterCore/sealschema 或 internal/sealschema
type SealState uint8

const (
    SealStateNone     SealState = iota // 未封存
    SealStatePending                   // 后台异步验签中（暂按只读防误写）
    SealStateValid                     // 签章与全部资产/快照哈希均有效
    SealStateTampered                  // 存在签章损坏、正文/资产篡改或公钥冲突
)

type SealStatus struct {
    RelPath         string
    State           SealState
    Reason          string
    MismatchedFiles []string
    Signers         []string // 含多签会签链
    CheckedAt       time.Time
}

type VaultTrustGuard interface {
    Status(relPath string) SealStatus
    CanMutate(relPath string) (allowed bool, reason string) // 供编辑器、日历、文件树、回收站、Agent 统一调用
    IsAssetProtected(relPath string) (protected bool, bySealRel string)
    Subscribe(fn func(SealStatus)) (unsubscribe func())
}

// 统一封存两阶段提交接口（审计失败必回滚）
type SealService interface {
    Seal(ctx context.Context, expRel string, opts SealOptions, onProgress func(done, total int)) (*ExperimentSealRecord, error)
    Verify(ctx context.Context, expRel string) (SealStatus, error)
    VerifyAllLedgers(ctx context.Context) (legacy AuditChainReport, shards map[string]AuditChainReport, err error)
}
```

### 3.4 性能与安全预算

| 指标 | 预算上限 | 验证手段 |
|---|---|---|
| `CanMutate(relPath)` 热路径缓存查询 | `< 100 ns`（零磁盘 I/O，不阻塞渲染帧） | `BenchmarkXC012_CanMutateCached` |
| 100 个引用资产封存/验签（总 50 MB） | `< 400 ms`（后台 goroutine + 流式 `io.Copy` 哈希） | `BenchmarkXC012_Seal100Assets` |
| 10,000 条设备分片审计链完整校验 | `< 50 ms` | `BenchmarkXC012_VerifyAudit10k` |
| 安全红线 | ① 零明文私钥同步；② 零静默丢弃审计错误；③ 零未经确认的 Agent 签章；④ 零跳过回收站/文件树守卫 | 单测 + 静态 grep 门禁 |

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 不可逆审计与盲底保护 | `SCI-003.3`, `SCI-004.1` | 揭盲（`run.unblind`）与封存（`vault.seal`）强制 `ForceApproval` 留存原因/操作人/时间戳至 WORM 哈希链；封存后全写操作彻底只读 |
| 可复现签章与私钥隔离 | `SCI-005.3` | 基于 JCS v2 规范化哈希 + Ed25519 签名产出 `.seal.json` + 公钥；严禁在任何导包、日志或反馈中泄漏 `*.key*` 私钥 |

---

## 4. 前端八维完备契约、兄弟清扫与六轴组合矩阵

### 4.1 前端八维要点
1. **5+N 状态机**：`None | Pending | Valid | Tampered | LoadingKey | ReauthRequired | Verifying(progress) | AuditBroken`；过期异步验签回调按 `(relPath, gen)` 丢弃。
2. **交互与焦点**：封存弹窗走 `LayerStack`（`XC-010`），`Esc` 单层关闭并归位焦点；口令输入支持 IME 安全屏蔽与回车提交。
3. **防御式布局**：`3.2K / 1440 / 960 / 402` × 4 主题 × 100% `theme.GetTokens`；窄屏/移动端弹窗转底部 Sheet，长文件名/SHA-256 摘要强制 `Overflow(Clip)` + `tnum` 等宽字体。
4. **错误恢复与 Undo**：已封存文档不支持 `Ctrl+Z` 解封；撤销入口仅针对「取消尚未提交的弹窗」。篡改告警横幅提供「查看详情 / 导出证据包 / 重新校验」。
5. **文案红线**：使用 **「封存锁定」「复核确认」「批准放行」「终稿归档」**；禁将内部枚举（`final_lock`、`keyId`、`prevHash`）裸露于主文案（当前 `vault_host.go:5466` 按钮含 `(final_lock)` 括号英文枚举，须移除！）。
6. **单真源与生命周期**：`render` 内禁止同步调用 `VerifyExperimentSeal`（零渲染期磁盘 I/O）；卸载 Shell 时释放订阅句柄与内存密钥。
7. **横向兄弟清扫清单**：
   - `internal/vault/seal.go`（审计统一分片 + 原子写私钥 + asset 引用接 `XC-008`）；
   - `internal/syncengine/tamper.go`（复用共享 `sealschema`，删去重复结构体镜像）；
   - `internal/shell/file_tree.go` + `internal/recovery/trash.go` + `internal/recovery/backup.go`（补齐 `CanMutate` 与 `IsAssetProtected` 守卫）；
   - `internal/shell/settings.go`（篡改告警增加导出证据包与逐文件定位）；
   - `run_lifecycle_ui.go:2083`（消除 `_, _ = hm.SavePinnedPlanSnapshot` 静默吞错）。
8. **六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 外部编辑 / Agent 写入 × 已封存实验** | `XC-001` 补丁协调器、日历拖改、Agent `edit` 与 `vault.seal` 无授权调用全部被拦截，磁盘 0 字节变动 | `TestXC012_AllWriteSurfacesBlockedWhenSealed` |
| **× 拖拽重命名 / 移动 / 删入回收站 × 封存文档及引用资产** | 文件树与 `recovery.MoveToTrash` / `PurgeTrashItem` 同时拦截封存 `.md` 与其 `assets/`/`data/` 引用文件，引导「复制为修订版」 | `TestXC012_RenameDeleteTrashBlocked` |
| **× 多设备离线并发建钥与封存 × `XC-011` 同步** | 双端同时生成密钥并各自封存不同实验：审计日志写入各自设备分片 `audit_log.<dev>.jsonl`，同步零链头冲突且 `VerifyAllLedgers` 全绿 | `TestXC012_ShardedAuditNoConflict` |
| **× `plan_snapshot` 缺失/被改 × 封存与 Run 边界** | Run 启动时若快照落盘失败硬阻断进入执行态；封存前若引用 `plan_snapshot` 损坏或缺失，禁用确认按钮 | `TestXC012_PlanSnapshotIncludedInSeal` |
| **× 自定义 `data/` 与中文空格附件 × 验真与导出** | 被封存文档引用 `./data/ELISA 结果.csv` 与 `![[荧光图 1.png]]` 后修改任一文件 1 字节，验真精确检出 `SealStateTampered` 并列出路径 | `TestXC012_CustomDataAndUnicodeAssetsSealed` |
| **× 4 视口 × 弹窗与告警横幅 × 异步大附件验签** | `402px` 手机端弹窗不溢出、`3.2K` 高分屏不模糊；异步验签 `>300ms` 可取消且 UI 零卡帧 | `TestXC012_AsyncVerifyCancelAndResponsive` |

---

## 5. 内环 L1/L2 验收门禁

- [x] **L1（Wave 2 P0 + Wave 3 JCS v2 已通过）**：`internal/vault`（含 `TestSealP0_CustomDataDirAndUnicodeAssetRefs`、`TestSealP0_AtomicKeyWriteAndAuditFailClosed`、`TestSealW3_MarshalCanonicalJSONRFC8785`、`TestSealW3_V1AndV2BackwardsCompat`）、`internal/recovery`（含 `TestTrashBlocksSealedDocumentAndAssets`）、`internal/shell`（文件树封存锁标与禁用重命名/删除/拖拽）及 `TestCalendar_SealMeaningLabelLocalized` 在 `go test -race` 全绿；*M2 待落地：OS 钥匙串/Argon2id 加密信封、`signatures[]` `v2` 多签链、共享 `sealschema` 与 3 项基准测试*。
- [ ] **L2 像素上限**：待 L2 实机像素审验（`3.2K / 1440 / 960 / 402` × 4 主题 `@2x`）。

---

## 6. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-30 / HEAD | ① 私钥明文且非原子落盘；② 建钥写旧单链审计且吞错；③ `sealAssetRefRe` 漏扫 `data/` 与中文路径；④ 文件树/回收站零 Seal 守卫且重命名撕裂 `.seal.json`；⑤ `tamper.go` 复制 `sealRecordView` | 早期安全模块分散在 `vault` / `syncengine` / `recovery` / `vault_host` 各自演进，缺统一 `TrustGuard` 与共享 `sealschema` | 同步清扫 `file_tree.go`、`recovery/trash.go`、`run_lifecycle_ui.go:2083`、`vault_host.go:5466` | 立项 `TestXC012_*` 11 项回归测试 + 3 项基准 | 立项 `XC-2026-012` 唯一合规权威 RFC |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 2 P0 落地**：升级 `seal.go` 支持自定义 `data/`+Unicode/空格/括号引用与篡改检出、原子 `0600` 写私钥与审计 Fail-Closed 回滚；新增 `recovery/trash.go` `isSealedOrProtectedPath` 与 `file_tree.go` 封存锁标/禁用重命名删除拖拽；`vault_host.go` 去除 `(final_lock)` 裸英文；钥匙串/JCS/多签 `v2` 留 M2 | — | `internal/vault/seal.go` / `internal/recovery/trash.go` / `internal/shell/file_tree.go` / `vault_host.go` | `TestSealP0_CustomDataDirAndUnicodeAssetRefs`、`TestSealP0_AtomicKeyWriteAndAuditFailClosed`、`TestTrashBlocksSealedDocumentAndAssets`、`TestCalendar_SealMeaningLabelLocalized` | 标为 Partially Implemented · M2 Pending |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 RFC 8785 JCS 与 `SealExperimentV2` 落地**：`internal/vault/seal.go` 新增 `MarshalCanonicalJSON`（UTF-16 键序、禁 HTML 转义、ECMAScript 数字格式、`-0 -> 0`）、`SealSchemaVersionV2=2`、`CanonicalizationRFC8785="rfc8785"`、`SealExperimentV2` 与 v1/v2 向后兼容验签 | — | `internal/vault/seal.go` | `TestSealW3_MarshalCanonicalJSONRFC8785`、`TestSealW3_V1AndV2BackwardsCompat` | `D-XC12-5` 标 `[x]`；状态升为 `Partially Implemented (W2 P0 + W3 JCS v2 L1 Verified) · M2 Pending` |
