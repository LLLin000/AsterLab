# [FS-2026-026] 科学相机（`scicamera`）、R2 静态自动更新与启动看门狗（`updater`）、崩溃防护（`crashguard`）、灾备恢复（`recovery`）与内测反馈（`devfeedback`）

- **状态**：`Partially Implemented (W3 Updater Ed25519, CrashGuard & DevFeedback HTTPS L1 Verified) · M2 Pending`（Wave 3 已落地 `updater` Ed25519 验签+密钥轮换+防降级（`D-026-1`）、`crashguard` `crashLogMu` 并发互斥与全量密钥脱敏、`devfeedback` HTTPS 强制与二次脱敏；`stacks.go:187`/`backup.go` 私钥策略与 D-026-2..5 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/scicamera/{scicamera.go, gallery_store.go, metadata.go, stacks.go}` + `sci_camera_view.go`
  - `AsterLab/prototypes/mygo-run/internal/updater/{updater.go, watchdog.go}` + `update_host.go`
  - `AsterLab/prototypes/mygo-run/internal/crashguard/crashguard.go`
  - `AsterLab/prototypes/mygo-run/internal/recovery/{backup.go, history.go, trash.go}` + `recovery_host.go`
  - `AsterLab/prototypes/mygo-run/internal/devfeedback/{bundle.go, upload.go}` + `feedback_host.go`
- **关联横切与业务 RFC**：[`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（拍摄资产路径与哈希归档规范） · [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（相机全屏/恢复弹窗/更新弹窗退栈） · [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md)（`.asterlab/gallery-meta.json` 与备份协同） · [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（回收站/栈删废片/备份的 Seal 与 WORM 硬守卫） · [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) · [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) · [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) · [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md)

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "更新器 Ed25519 验签、崩溃防护与 HTTPS 反馈已过 L1；待 M2 收口备份私钥策略与回收站封存守卫。"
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
  - id: "D-026-3"
    question: "全库备份 BackupVaultZip 的默认私钥策略？"
    options:
      - "推荐：默认排除所有私钥，仅允许显式勾选含加密私钥（本机灾备）"
      - "默认随库打包私钥"
  - id: "D-026-4"
    question: "科学相机 scicamera 在桌面端的定位？"
    options:
      - "推荐：桌面端定位为 SD 卡/目录导入与连拍叠栈整理，不强调 WebCam"
      - "桌面端也接入 WebCam 拍摄"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 采集 / 更新 / 防护 / 灾备 / 反馈闭环** | `[~]` W3 安全加固已落地 | **已做（Wave 3）**：`internal/updater/updater.go` 新增 `TrustedReleasePublicKeys`、`VerifyManifestSignature`（Ed25519 含密钥轮换）、Fail-Closed `.sig` 验签与 `RejectDowngrade`（`D-026-1`）；`internal/crashguard/crashguard.go` 加 `crashLogMu` 互斥锁并扩展密钥脱敏（`gh[pousr]_`/`github_pat_`/`sk-`/`xox[baprs]-`/`AKIA`/`ya29.`/`X-Feedback-Key`/`privateKeyHex`/`oauth_token`/`refresh_token`/`client_secret`/`authorization`）；`internal/devfeedback/upload.go` 强制 HTTPS 并二次脱敏。**待做（M2）**：`stacks.go` 废片 Seal 拦截、`backup.go` 默认排私钥与 D-026-2..5 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 7 项真代码缺口（更新包 Ed25519/防降级、`crash.log` 并发互斥+脱敏、`devfeedback` HTTPS+二次脱敏已修；`stacks.go` 废片守卫与备份私钥选项待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 安全包已通过 | `internal/updater/updater_security_w3_test.go`（`TestVerifyManifestSignatureAndKeyRotation` / `TestFetchStaticManifestEnforcesEd25519WhenConfigured` / `TestRejectDowngradeAndInstallGuard`）、`internal/crashguard/crashguard_w3_test.go`（`TestCrashGuardW3_ConcurrentWritesDoNotInterleave` / `TestCrashGuardW3_ExpandedSecretRedaction`）、`internal/devfeedback/upload_security_w3_test.go`（`TestUploadBundleW3_EnforcesHTTPSAndSanitizesFields`）`-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口 × 4 主题下相机取景 HUD、更新提示卡、紧急草稿恢复弹窗与内测反馈面板 3.2K `@2x` 截图审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策

### 1.1 现状已实现 vs 开环缺口逐项审计（精确源码位置）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 安全与可靠性风险 | 严重度 |
|---|---|---|---|
| **自动更新包缺 Ed25519 签名校验** | `internal/updater/updater.go:33` 走 `https://release.asterlab.party` 静态源（`L332` `fetchStaticManifest`）并回退 GitHub Releases（`L461`）；`L607, 645` 仅校验 `SHA256SUMS.txt`；`L1107, 1156` 支持失败回滚与 `watchdog.go:78, 116, 154` 启动看门狗 | **无非对称签名校验**：`SHA256SUMS.txt` 与安装包来自同一 CDN/R2 源，若 DNS/CDN/桶密钥被劫持，攻击者可同步替换包体与 `SHA256SUMS.txt`；且缺少 `MinSupportedVersion` 防降级（rollback attack）校验 | **P0** |
| **回收站与相机废片删除绕过 Seal 守卫** | `internal/recovery/trash.go:31, 97, 168` 实现回收站移入/恢复/彻底清除；`internal/scicamera/stacks.go:187` (`RemoveRejectedFromStack`) 支持清理栈内被拒废片 | ① `recovery/trash.go` 与 `backup.go` **完全无 `seal`/`worm` 引用**，可直接把已封存实验及其原始资产移入回收站并彻底销毁；② `scicamera/stacks.go:187` 删除被拒废片前未调用 `IsAssetProtected` 检查是否已被某封存记录引用 | **P0** |
| **整库 ZIP 备份未区分私钥与大缓存** | `internal/recovery/backup.go:70, 237, 309` 实现 `BackupVaultZip` / `VerifyBackupZip` / `RestoreVaultZip` | 备份策略未显式区分「导出可分享镜像（必须排除 `*.key*` 私钥与临时缓存）」与「本机灾备完整快照（加密私钥）」；且 `RestoreVaultZip` 在恢复到非空目录时缺乏与现有已封存记录的防覆盖确认 | **P0** |
| **科学相机元数据与桌面兜底边界** | `internal/scicamera/scicamera.go:93` 在桌面返回 `errors.ErrUnsupported`；`gallery_store.go:24, 242, 457` 与 `stacks.go:23, 71, 251, 335` 完成图库元数据汇总、样品叠栈及 dHash 近重复检测 | 桌面端缺「从相机卡/文件夹导入保留 RAW+EXIF+LabPhotoID」的一等入口；`gallery_store.go:24` 单一 `gallery-meta.json` 在手机+桌面双端同时拍照/标星时依赖 `XC-011` 冲突合并，当前缺行级时间戳冲突细化 | **P1** |
| **CrashGuard 草稿保护与脱敏盲区** | `internal/crashguard/crashguard.go:53, 66, 114, 124` 实现 `defer` panic 捕获、秘密脱敏正则（`L40-42`）与 `.asterlab/cache/emergency-drafts/` SHA-256 原子草稿 | ① `WriteCrashReport`（`L100`）用 `O_APPEND` 在多 goroutine 并发 panic 时无包级互斥锁，堆栈易交错截断；② 正则 `secretKeyValRe` 未覆盖 `X-Feedback-Key` / 私钥十六进制（`privateKeyHex`）与 `OPENAI_API_KEY`/`ANTHROPIC_API_KEY` 常见 sk- 前缀；③ 缺少冷启动时自动弹出「发现未保存紧急草稿」恢复闭环的独立验证断言 | **P1** |
| **DevFeedback 上传密钥与发布隔离** | `internal/devfeedback/upload.go:21-24` 注明公开版 `-tags=mygo_noinspector` 不编译 UI 调用方，测试版使用只写 `X-Feedback-Key`；`bundle.go:428, 638` 实现实时会话与 ZIP 导出；`upload.go:109` 支持 Windows/macOS 文件剪贴板 | ① `upload.go:109` 在 Linux 下静默返回 `nil` 却未告诉用户「已保存文件但未写入剪贴板」；② 反馈包打包前未强制过一遍 `crashguard.SanitizeCrashText` 对全部附加日志二次兜底脱敏；③ `DefaultUploadEndpoint` 在 HTTP 明文 URL 配置下未拒绝传输 | **P1** |
| **启动看门狗恢复提示与诊断闭环** | `internal/updater/watchdog.go:32, 78, 116, 154` 记录 `UpdateState`、备份本地数据并评估启动失败自动回滚 | 回滚成功后缺乏统一「回滚通知 + 一键附带 `crash.log` 反馈」路径；未记录连续失败次数与冷却窗，极端场景可能反复触发同坏版本下载 | **P2** |

### 1.2 待拍板设计决策（`D-026-1..5`）

1. **【`D-026-1`】`[x]` 已按推荐落地（W3）· R2 静态自动更新强制 Ed25519 验签与防降级**
   - **已落地**：`internal/updater/updater.go` 新增 `TrustedReleasePublicKeys`、`VerifyManifestSignature`（Ed25519 raw/hex/base64 + 密钥轮换）、`fetchStaticManifest` 配置信任公钥时 Fail-Closed 校验 `.sig`，并在 `InstallAndScheduleRestartWithState` 强制执行 `RejectDowngrade`（见 `TestVerifyManifestSignatureAndKeyRotation`、`TestFetchStaticManifestEnforcesEd25519WhenConfigured`、`TestRejectDowngradeAndInstallGuard`）。
   - **备选方案**：仅靠 HTTPS + 同源 `SHA256SUMS.txt`（风险：单点 CDN/桶凭据泄露即可供应链投毒）。
2. **【`D-026-2`】`recovery` 回收站与 `scicamera` 清理被拒废片如何遵循 `XC-012`？**
   - **推荐方案（统一拦截 + 仅可清除未封存项）**：`MoveToTrash` / `PurgeTrashItem` / `RemoveRejectedFromStack` 在删盘前一律调用 `VaultTrustGuard.CanMutate` 与 `IsAssetProtected`；批量删废片时自动跳过被封存引用的照片并在结果中明示 `已跳过 N 张受签章保护的图像`。
   - **备选方案**：依赖用户自己留意不删封存文件。
3. **【`D-026-3`】`BackupVaultZip` 的默认私钥策略？**
   - **推荐方案（默认排除私钥 `*.key*`，提供显式勾选「含加密私钥（仅限本机灾备）」）**：分享型或网盘型备份永不带出签名私钥；选择本机灾备时仅允许打包加密形态 `.key.enc.json`（`XC-012`）。
   - **备选方案**：默认无差别打包整个 `.asterlab/`。
4. **【`D-026-4`】科学相机 `scicamera` 在桌面端的一等定位？**
   - **推荐方案（移动端原生取景 + 桌面端「相机导入/连拍栈整理」）**：桌面端不强行调 WebCam 替代科学 RAW 采集，而是点击「科学采集」时提供「从 SD 卡/文件夹导入（保留 DNG/EXIF 与自动叠栈去重）」与「扫码手机直传（复用 `XC-011` 局域网通道）」。
   - **备选方案**：桌面端隐藏科学相机入口。
5. **【`D-026-5`】紧急草稿恢复弹窗（`crashguard`）与自动更新的互斥时机？**
   - **推荐方案（灾备草稿优先于一切非紧急弹窗）**：冷启动若同时存在「紧急草稿」与「新版本可用 / 引导弹窗」，严格先弹出恢复确认（支持预览 Diff / 一键恢复 / 另存为新文件 / 丢弃），更新提示延后至用户处理完毕后以右下角轻提示展示。
   - **备选方案**：启动时多弹窗叠加。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **科学图像采集可信**：移动端支持 RAW/DNG 锁定曝光/白平衡/对焦/水平仪（`scicamera.go:17`）与 `LabPhotoID` 自动命名，叠栈与 dHash 查重不误删受保护原片。
2. **更新供应链可验、启动可自愈**：静态 R2 源低成本全球分发 + Ed25519 强验签 + 启动看门狗自动回滚。
3. **零数据丢失底线**：崩溃前原子暂存草稿、回收站/整库备份守住 `XC-012` 红线、内测反馈强制二次脱敏且绝不泄漏密钥。

### 明确不做（Non-Goals）
- 不做强制静默后台自动重启更新（始终由用户确认或下次冷启动生效）。
- 不在本 RFC 重复定义图库浏览/灯箱操控细则（唯一权威见 [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md)）。
- 不在公开正式发行版（`-tags=mygo_noinspector`）中编译 `devfeedback` 测试版直传 UI（严格遵 `WORKFLOW_AND_RELEASE.md` §3）。

---

## 3. 外环：6 步业务回路与 8 列契约表

### 3.1 六步业务回路
1. **入口触点与互斥**：移动端拍摄按钮、设置页「检查更新 / 备份与恢复 / 回收站」、冷启动看门狗与紧急草稿弹窗、内测版浮动反馈键；互斥规则：冷启动恢复 > 封存告警 > 更新提示 > 新手引导。
2. **前置防呆**：更新校验 HTTPS + Ed25519 + SHA-256 + 磁盘空间；反馈上报校验 HTTPS 与脱敏规则；回收站/删废片校验 `XC-012` 守卫。
3. **过程反馈**：更新下载/备份压缩/还原/反馈上传 `>300ms` 显示真实字节进度与「取消」按钮；相机对焦/锁定实时返回 `Telemetry`（`scicamera.go:36`）。
4. **终态收敛**：拍摄原子落盘原片+预览+元数据；更新写 `UpdateState` 并触发看门狗健康标记（`MarkBootHealthy`）；备份写 `.tmp` 后原子重命名。
5. **ERP 可恢复错误**：网络中断支持断点/回退 GitHub；坏更新包自动回滚至备份并标黑该版本；反馈无剪贴板支持的 Linux 明确告知本地 ZIP 路径。
6. **跨表面同步**：新拍摄照片即刻投影进 `FE-2026-013` 图库；恢复草稿同步刷新活跃文档与 `VaultIndex`；看门狗回滚通知写入诊断包。

### 3.2 权威契约表（8 列）

| # | 子域 | 核心入口 | 落盘位置 / 协议 | 关键安全约束 | 失败降级 | 跨 RFC 绑定 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | 原生科学采集 | `scicamera.New` / `Configure` (`scicamera.go:93,109`) | `assets/` 或自定义 `data/` + `gallery-meta.json` | 锁 AE/AWB/AF + 记录 `AsShotNeutral` | 桌面 `ErrUnsupported` 转导入/扫码 | `XC-008` / `013` | `TestOps_SciCameraTelemetryArchive` |
| 2 | 叠栈与废片清理 | `BuildSampleStacks` / `RemoveRejectedFromStack` (`stacks.go:71,187`) | `gallery-meta.json` + 原文件 | 删前必检 `IsAssetProtected` | 被保护原片跳过并回报 | `XC-012` / `013` | `TestOps_StackRejectSkipsSealed` |
| 3 | R2 静态更新 | `CheckForUpdate` / `DownloadAndVerifyAsset` (`updater.go:461,607`) | 本地 staging 目录 | HTTPS + **Ed25519 验签** + SHA-256 + 防回滚 | 主源失败回退 GitHub | `021` / `022` | `TestOps_UpdaterEd25519AndNoDowngrade` |
| 4 | 启动看门狗 | `EvaluateStartupWatchdog` / `MarkBootHealthy` (`watchdog.go:116,154`) | `update-state.json` + 本地数据备份 | 连续失败回滚并跳过坏版本 | 无备份时仅告警不崩 | `022` | `TestOps_WatchdogRollbackAndBlocklist` |
| 5 | 崩溃与紧急草稿 | `RecoverAndWriteCrashLog` / `SaveEmergencyDraft` (`crashguard.go:53,124`) | `crash.log`（1 MiB 轮转）+ `emergency-drafts/` | 互斥写锁 + 全密钥/sk- 前缀脱敏 | 损坏草稿隔离不阻启动 | `022` / `XC-001` | `TestOps_CrashSanitizeAndDraftRestore` |
| 6 | 回收站与整库备份 | `MoveToTrash` (`trash.go:31`) / `BackupVaultZip` (`backup.go:70`) | `.asterlab/trash/` + `<dest>.zip` | 阻断封存/WORM 删除；默认排除私钥 | 还原前自动预检哈希 | `XC-012` / `024` | `TestOps_BackupExcludesKeysAndTrashGuard` |
| 7 | 内测反馈打包上传 | `ExportSession` (`bundle.go:428`) / `UploadBundle` (`upload.go:37`) | 临时目录 ZIP → 只写中继 | 强制 HTTPS + 二次脱敏 + 公开版不编译 | Linux 明确提示本地路径 | `022` | `TestOps_FeedbackSanitizeAndHTTPSOnly` |
| 8 | 桌面诊断包导出 | `diag.ExportBundle` (`feedback_host.go:140`) | 用户自选 ZIP 路径 | 仅含脱敏日志与环境元数据 | 不含实验正文与私钥 | `021` | `TestOps_DiagBundleNoSecrets` |

---

## 4. 中环 · 内核 Go 接口与性能/安全预算

```go
// internal/updater/signature.go（新增）
type SignedManifestPolicy struct {
    TrustedPubKeys []ed25519.PublicKey // 编译期注入主/备发布公钥
    CurrentVersion string
    BlockedTags    []string            // 看门狗回滚后拉黑的坏版本
    AllowDowngrade bool                // 正式版恒为 false
}

// VerifyReleaseManifestEd25519 在下载安装包前强制验证 manifest 与 SHA256SUMS 签名
func VerifyReleaseManifestEd25519(manifestRaw, sigRaw []byte, policy SignedManifestPolicy) error

// internal/recovery/backup.go（选项增强）
type BackupSecurityPolicy struct {
    IncludeEncryptedKeys bool // 仅本机灾备显式为 true；默认 false 排除 *.key*
    ExcludeCacheDirs     bool // 默认 true
    TrustGuard           VaultTrustGuard
}
```

### 性能与安全预算

| 指标 | 预算上限 | 验证手段 |
|---|---|---|
| `SaveEmergencyDraft`（100 KB `.md` 原子暂存） | `< 5 ms` | `BenchmarkOps_SaveEmergencyDraft` |
| `FindNearDuplicates`（1,000 张图片 dHash 汉明距离） | `< 20 ms`（基于已缓存 dHash） | `BenchmarkOps_DHash1000Items` |
| 1 GB Vault 整库备份峰值内存 | `< 32 MB`（流式 ZIP） | `BenchmarkOps_BackupStreaming` |
| 安全红线 | ① 零未验签更新执行；② 零明文私钥备份；③ 零未脱敏凭证写入 `crash.log`/反馈包；④ 零删除已封存文件 | 单测 + 静态检查 |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1`（保留相机锁定 AE/AWB/AF、`AsShotNeutral`、真实 MIME 与曝光元数据）、`SCI-004.1`（原片非破坏采集、紧急草稿恢复绝不静默覆盖磁盘较新正文）、`SCI-005.2`（全量密钥脱敏、禁止露出 `dHash`/`SHA256SUMS.txt`/`watchdog` 黑话）、`SCI-005.3`（更新包 Ed25519 强验签+防降级、封存原片禁经回收站/废片清理删除、备份默认排除私钥）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `Telemetry`（AE/AWB/AF 锁定、`AsShotNeutral`） | `scicamera.go` | 主面板露出（相机 HUD） | 采集后随元数据归档，保证色度可追溯 |
| `IsAssetProtected`（删废片守卫） | `stacks.go` / `trash.go` | 自动跳过并回报 | 封存引用照片严禁移入回收站或物理删除 |
| `TrustedReleasePublicKeys` / `RejectDowngrade` | `updater.go` | 后台强制（失败阻断） | 仅靠 SHA-256 无 `.sig` 一律 Fail-Closed 拒绝 |
| `BackupSecurityPolicy.IncludeEncryptedKeys` | `recovery/backup.go` | 折叠进阶（默认 `false`） | 分享/网盘备份永不带出 `*.key*` |
| `crashLogMu` / `SanitizeCrashText` | `crashguard.go` / `upload.go` | 后台强制 | HTTPS + 二次脱敏，0 密钥/token 泄漏 |

3. **默认模式与台面心智声明**：桌面端科学采集不强行用普通 WebCam 冒充科学相机，默认提供「从 SD 卡/文件夹保留原片导入」与「扫码手机直传」；冷启动若发现崩溃紧急草稿，优先于更新提示弹窗展示并默认对比差异而非静默覆写较新文件。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 异常值行为 |
|---|---|---|---|
| 相机曝光 / 增益 | `ms` / `ISO`（`tnum`） | 保留仪器原始整数/分数 | 缺失元数据显示 `—`，不伪造默认值 |
| 紧急草稿时间差 | 本地时间戳 | 显式对比草稿 vs 磁盘修改时间 | 磁盘较新时禁一键覆盖，引导预览 Diff 或另存副本 |
| 更新版本号 | SemVer | 严禁低于当前版本 | 检测到降级或验签失败直接拒绝安装并留痕 |

5. **真实湿实验台面演练（Bench Walkthrough）**：实验员在手机暗室锁曝光拍摄 6 张 WB 胶图 → 2 张标废片，其中 1 张已被封存报告引用 → 点击「清理废片」仅删除未引用 1 张并提示「已跳过 1 张受签章保护的图像」；应用异常退出后重开，优先弹出紧急草稿 Diff 保护未保存称量数值不丢失。

---

## 5. 中环 · 前端八维完备契约、兄弟清扫与六轴组合矩阵

1. **5+N 状态机**：每个子域均独立定义终态（更新：`Idle/Checking/UpToDate/Available/Downloading/VerifyingSig/ReadyToRestart/RolledBack/Error`；草稿：`None/Found/Previewing/Restored/Discarded`；相机：`DesktopImport/MobileLive/Capturing/Archiving/PermissionDenied`）。
2. **交互、焦点与退栈**：遵循 `XC-010` `LayerStack`——相机全屏/草稿恢复/更新弹窗按层 `Esc` 关闭；冷启动草稿恢复不因后台异步索引完成而抢丢焦点。
3. **防御式布局**：`3.2K / 1440 / 960 / 402` × 4 主题 × 100% `theme.GetTokens`；移动端 `402px` 科学相机 HUD 避开系统安全区刘海/底条，按钮触控热区 `≥ 44px`；OLED 纯黑下更新/反馈卡片保持清晰描边层次。
4. **错误恢复与 Undo**：回收站恢复默认不覆写同名新文件（自动重命名或提示）；草稿恢复支持先另存副本再比较，绝不默默覆盖磁盘较新正文。
5. **文案红线**：使用 **「恢复未保存内容」「检查更新」「备份实验库」「移入回收站」**；禁止露出 `dHash`、`SHA256SUMS.txt`、`watchdog`、`O_APPEND`、`ErrUnsupported` 等内部词。
6. **单真源与生命周期**：`crashguard` 写入加包级 `sync.Mutex`；`updater` 下载支持 `context.CancelFunc` 并清理 `.part`；卸载相机页面时释放原生 `PluginView`。
7. **横向兄弟清扫清单**：
   - `internal/updater/updater.go` + `watchdog.go`（补 Ed25519 验签 + 坏版本拉黑表）；
   - `internal/recovery/trash.go` + `backup.go` + `internal/scicamera/stacks.go:187`（接 `XC-012` 守卫与默认排私钥）；
   - `internal/crashguard/crashguard.go`（互斥锁 + 扩充脱敏规则）；
   - `internal/devfeedback/upload.go` + `bundle.go`（HTTPS 强校验 + 二次脱敏 + Linux 剪贴板诚实提示）。
8. **六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 恶意/篡改镜像更新 × R2 静态源** | 仅改 `SHA256SUMS.txt` 或替换旧版包体时，`VerifyReleaseManifestEd25519` 100% 拒绝安装且零覆盖原可执行文件 | `TestOps_UpdaterEd25519AndNoDowngrade` |
| **× 坏新版本冷启动崩溃 × 启动看门狗** | 连续启动失败自动回滚备份目录，并将该 Tag 记入跳过表，同时弹出单行回滚通知 | `TestOps_WatchdogRollbackAndBlocklist` |
| **× 多 goroutine 并发 panic × 敏感信息脱敏** | 并发写入 `crash.log` 不交错截断；`Bearer`、`X-Feedback-Key`、`sk-...`、`privateKeyHex` 全部 `<redacted>` | `TestOps_CrashSanitizeAndDraftRestore` |
| **× 回收站 & 相机栈删废片 × `XC-012` 封存** | 封存实验或其引用的原始照片在回收站与 `RemoveRejectedFromStack` 中均被拦截保留 | `TestOps_StackRejectSkipsSealed` |
| **× 冷启动紧急草稿 × 磁盘外部较新文件** | 检测到磁盘文件修改时间晚于草稿时，提供「预览差异 / 另存副本」而非静默覆写 | `TestOps_DraftRestoreNeverOverwritesNewer` |
| **× 4 视口 × 移动端相机 HUD & 反馈面板** | `402px` 刘海/Home 条避让完整、桌面端走导入/扫码无死按钮、反馈面板 Linux 明确提示路径 | `TestOps_SciCameraAndFeedback4Viewports` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：交付移动端相机取景/叠栈整理 HUD 与桌面「更新 + 恢复草稿 + 备份设置」交互原型。
- **Phase 1（P0 安全红线封口）**：落地更新 Ed25519 验签与防降级；为 `trash.go` / `backup.go` / `stacks.go:187` 接入 `XC-012` 守卫与默认排除私钥。
- **Phase 2（P1/P2 可靠性打磨）**：`crashguard` 互斥锁与扩展脱敏；`devfeedback` HTTPS 与二次脱敏；看门狗坏版本拉黑表；桌面端相机卡导入/扫码体验收口。

---

## 7. 内环 L1/L2 验收门禁

- [ ] **L1 机器下限**：
  - 全部 `TestOps_*` 测试在 `go test -race -count=1 ./internal/scicamera ./internal/updater ./internal/crashguard ./internal/recovery ./internal/devfeedback` 全绿（含 `TestOps_SciCameraTelemetryArchive`、`TestOps_StackRejectSkipsSealed`、`TestOps_UpdaterEd25519AndNoDowngrade`、`TestOps_WatchdogRollbackAndBlocklist`、`TestOps_CrashSanitizeAndDraftRestore`、`TestOps_BackupExcludesKeysAndTrashGuard`、`TestOps_FeedbackSanitizeAndHTTPSOnly`、`TestOps_DiagBundleNoSecrets`、`TestOps_DraftRestoreNeverOverwritesNewer`、`TestOps_SciCameraAndFeedback4Viewports`）；
  - 3 项性能基准达标（草稿暂存 `< 5 ms`、1000 张 dHash `< 20 ms`、1 GB 备份内存 `< 32 MB`）；
  - `verify_release_bundle.py` 与 `check_ui_hygiene.py` 0 违规。
- [ ] **L2 像素上限**：
  - 4 视口 × 4 主题下核验冷启动紧急草稿弹窗、更新提示条、设置页备份与回收站、移动端 `402×874` 相机取景与叠栈 `@2x` 截图。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-30 / HEAD | ① 更新包仅 SHA-256 无 Ed25519 验签；② 回收站与 `RemoveRejectedFromStack` 无 Seal 守卫；③ 整库备份未默认排除私钥；④ `crash.log` 无互斥且缺 `sk-`/`privateKeyHex` 脱敏；⑤ Linux 剪贴板静默无提示且缺 HTTPS 拦截 | 端侧基建按单痛点独立迭代，未统一接入 `XC-012` 守卫与供应链签名门禁 | 同步清扫 `updater.go`、`watchdog.go`、`trash.go`、`backup.go`、`stacks.go`、`crashguard.go`、`upload.go` | 立项 `TestOps_*` 10 项测试 + 3 项基准 | 立项 `FS-2026-026` 活 RFC |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 更新验签、崩溃防护与反馈上传安全加固落地**：`updater.go` 新增 Ed25519 验签/密钥轮换/`RejectDowngrade`；`crashguard.go` 加 `crashLogMu` 同步轮转与扩展脱敏正则；`devfeedback/upload.go` 强制 HTTPS（允许 loopback 测试）并在上传前二次调 `SanitizeCrashText` | — | `updater.go` / `crashguard.go` / `devfeedback/upload.go` | `TestVerifyManifestSignatureAndKeyRotation`、`TestFetchStaticManifestEnforcesEd25519WhenConfigured`、`TestRejectDowngradeAndInstallGuard`、`TestCrashGuardW3_ConcurrentWritesDoNotInterleave`、`TestCrashGuardW3_ExpandedSecretRedaction`、`TestUploadBundleW3_EnforcesHTTPSAndSanitizesFields` | `D-026-1` 标 `[x]`；状态升为 `Partially Implemented (W3 Updater Ed25519, CrashGuard & DevFeedback HTTPS L1 Verified) · M2 Pending` |
