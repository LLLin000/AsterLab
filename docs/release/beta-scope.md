# AsterLab V1.0（Pure-Go Windows x64）交付范围

- 状态：V1.0 Pure-Go 交付范围权威定义（已依据 [ADR-0002](../adr/0002-asterml-vault-pure-go-core.md)、[ADR-0003](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) 与 [V1.0 产品收口规范](../product/v1-home-and-workflow-design.md) 移除历史 Rust Core / `Runs.dll` / SQLite `records` 条款）。
- 基线：`282f1c0` 已移除仓库内历史 Rust / Web / Slint 代码；V1.0 实现位于 Pure-Go `prototypes/mygo-run`。
- 权威关系：领域术语以 [`CONTEXT.md`](../../CONTEXT.md) 为准，CLI 字段以 [`AGENT_API.md`](../../AGENT_API.md) 为准，架构以 [`docs/handbook/architecture.md`](../handbook/architecture.md) 与 [`docs/architecture.md`](../architecture.md) 为准，UI 规则以 [`docs/product/ux-contract.md`](../product/ux-contract.md) 为准，文档状态以 [`doc-authority.md`](doc-authority.md) 为准。
- 引用方式：下游卡片写 `依据 DS-04`、`阻塞 L-02`；不要复制条目正文，也不要改写编号。

## 1. 交付平台

### 1.1 平台定义

| 项 | 定义 |
|---|---|
| 正式主发布平台 | **Windows 10/11 x64** Pure-Go 本地单机桌面工作台（离线优先，无需服务端；可选 WebDAV 同步与 GitHub Releases 应用内更新） |
| 伴随构建平台（非 V1.0 阻塞项） | `.github/workflows/release.yml` 同时产出 macOS Universal（`.dmg`/`.zip`）、Linux（`x64`/`arm64` `.tar.gz` + `.deb`）、Android（`.apk`/`.aab` 只读/轻量查看）与 iOS unsigned（`.ipa` 只读/轻量查看）；不阻断 Windows x64 V1.0 正式封版 |
| 前端与桌面壳 | Pure-Go MyGo Native 桌面应用 `prototypes/mygo-run`（`mygo@v0.10.0` + `onevra`），四大核心标签表面：`TabHome`（全局固定主页）、`TabCalendar`（实验日程）、`TabFile`（UnifiedLive `.asterml` 实验文档：`编辑 \| 实验 \| 回顾 \| 源码`）、`TabWorkbench` / `TabPantry`（统一台面工具与储藏室） |
| 核心引擎 | **Pure-Go Unified Core**：`internal/astercore`、`internal/astercmd`、`internal/vault`、`internal/asterdoc`、`internal/scimath`、`internal/nlengine`、`internal/labio`、`internal/recovery`、`internal/syncengine`、`internal/updater`。**已彻底移除 Rust Core、`Runs.dll`/`libRuns.so` FFI 与 SQLite `records` 库**（[ADR-0002](../adr/0002-asterml-vault-pure-go-core.md)） |
| 数据真源与缓存 | **`.asterml` 本地 Vault 为单一事实源（SSOT）**：`<Vault>/<ProjectFolder>/*.asterml`、`./assets/`、`./templates/`；同步配置 `.asterlab/config.json`、`.asterlab/pantry.jsonl`、`.asterlab/vivarium.json` 与不可变计划快照 `.asterlab/plan-snapshots/<sha256>.asterml`；本机状态 `.asterlab/local.json`（含 `HomePins`）与 `.asterlab/workspace.json`；可丢弃重建加速缓存 `.asterlab/cache/index.json` 与 `.asterlab/cache/cmd-journal.json` |
| Agent / CLI 面 | Pure-Go Vault-native CLI `asterlab.exe`（`prototypes/mygo-run/cmd/asterlab`，`cmd.*` / `vault.*` / `asterdoc.*`）与 `asterlab://` 深度链接（`internal/state`） |
| 自动化门禁与验收泳道 | `.github/workflows/linux-tests.yml`（`ubuntu-24.04`：SDK 契约、UI 规范检查、`go vet ./...`、`go build ./...`、Pure-Go 测试）、`.github/workflows/windows-build.yml`（`windows-2022`：`scripts/mygo-build.ps1`、Pure-Go 测试、SHA256）、Windows Gate（`lane:win`）负责真实窗口、安装包、DPI 与 GUI E2E 验收 |

平台结论：**V1.0 正式交付平台是 Windows x64 + Pure-Go MyGo Native 桌面应用（`mygo-run.exe` + `asterlab.exe`）+ `.asterml` 本地 Vault。** 不含 `Runs.dll`、Rust Core、SQLite 业务库、Web 包或 Slint 前端。

### 1.2 交付物

| 产物 | 生成方式 | 说明 |
|---|---|---|
| `prototypes/mygo-run/dist/mygo-run.exe` | `scripts/mygo-build.ps1`（`CGO_ENABLED=0`，发布包带 `-Release` / `-tags=mygo_noinspector`） | Pure-Go 桌面应用；零 Rust / Go / Node / `Runs.dll` 运行时依赖 |
| `prototypes/mygo-run/dist/asterlab.exe` | `scripts/mygo-build.ps1` | Pure-Go Vault-native JSON CLI |
| 离线 NL-Router 包（可选 `-IncludeNLModel`） | `scripts/mygo-release.ps1 -IncludeNLModel` | `models/nl-router/`（`manifest.json` + `router.int8.onnx` + `vocab.txt` + `schemas.json`）+ `onnxruntime.dll`；缺失时优雅降级为本地确定性规则 |
| 便携压缩包与安装包 | `scripts/mygo-package.ps1` + `scripts/mygo-release.ps1` + `scripts/mygo-installer.nsi` | `release/AsterLab-MyGo-<version>-win-x64.zip` 与 `AsterLab-MyGo-<version>-win-x64-setup.exe` |
| 校验清单与构建元数据 | `scripts/mygo-release.ps1` / `.github/workflows/release.yml` | `BUILD_INFO.txt`、`SHA256SUMS.txt`、`release-manifest.json` |

未签名（Authenticode `NotSigned`，除非在发布环境启用 `ENABLE_AZURE_SIGN == 'true'`）是已知状态，必须如实披露，不得暗示已签名。

### 1.3 平台边界

- V1.0 正式支持承诺聚焦 **Windows 10/11 x64**；macOS / Linux / Android / iOS 为跨平台发布流水线伴随产物，其中移动端维持只读/轻量查看定位，不将双向移动端同步作为 Windows V1.0 阻塞条件。
- 目标机器无需安装 Rust、Go、Node 或任何数据库服务；不构建、不加载、不分发 `Runs.dll` 或 `libRuns.so`。
- Linux / Windows hosted CI 上的单元测试是 Windows Gate 的前置条件，但真实窗口 DPI、安装/升级/卸载和 GUI E2E 结论仍以 Windows Gate 实机验证为准。

### 1.4 历史文档冲突处置

| 位置 | 历史表述 | 现状与处置 |
|---|---|---|
| [`docs/adr/0001-web-first-beta.md`](../adr/0001-web-first-beta.md) | Web UI 为产品壳 | **已取代**：[ADR-0002](../adr/0002-asterml-vault-pure-go-core.md)（2026-11-20）正式取代其 Web-first 条款并退休 `Runs.dll` / SQLite `records` |
| [`docs/product/ux-contract.md`](../product/ux-contract.md) | 旧 `Design / Run / Notebook` 写入边界与 `TabPantry` 3 表面 | **已对齐（2026-12-06）**：更新为 `.asterml` SSOT、`ModeLab` / `plan_snapshot`、`ToolWritebackTarget` 及 `TabHome` / `TabWorkbench` 四表面 |
| [`docs/architecture.md`](../architecture.md) §1/§3 | 早期 Rust + SQLite + Slint 记录 | §3/§6 标为历史；现行架构见文档头部 ADR-0002 说明及 [`docs/handbook/architecture.md`](../handbook/architecture.md) |
| 仓库根 [`README.md`](../../README.md) | 保留早期 Rust/Web/SQLite 说明段落 | 历史说明参考 [`doc-authority.md`](doc-authority.md) §3；以 ADR-0002 与本文为准 |

## 2. V1.0 必须闭环

以下五大科研闭环与工程边界（对应 [`v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md) §1.2）为发布硬要求；未验证项不得冒充完成。

| ID | 必须闭环 | 必须成立 | 依据 |
|---|---|---|---|
| L-01 | `01 写实验` & `02 安排实验` | 空白 `.asterml` 创建、Markdown Live Preview 编辑、`@param` 响应式计算与计时、`ProjectSchedule` 跨天预测、`TabHome` `AgendaForDate` 与 `TabCalendar` 拖改期均直接读写 `.asterml`，重启后回读一致 | [`ux-contract.md`](../product/ux-contract.md) §1；[`adr/0003`](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) |
| L-02 | `03 做实验` & `plan_snapshot` 冻结 | `ModeLab`（防误触）锁原文并仅在首个真实执行动作后锁定 `.asterlab/plan-snapshots/<sha256>.asterml` 与 `stage: in_progress`；`plan_snapshot` 跨设备同步且不被历史快照清理误删；Timer 到期绝不自动置步骤 `completed` | [`ux-contract.md`](../product/ux-contract.md) §1.1；[`adr/0003`](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) §4.4 |
| L-03 | 写入边界与 Workbench 回写安全 | `astercmd` 原子校验 `expected_hash` 与 `ModeLab` 写守卫；`TabWorkbench` 切换不丢草稿且仅写入显式绑定的 `ToolWritebackTarget`（检验文档路径、`StepID`/`AnchorID`、目标块类型与组别冲突），不从当前激活页签隐式猜测 | [`ux-contract.md`](../product/ux-contract.md) §1.3；[`v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md) §3.5 |
| L-04 | `04 记录结果`（输入输出保真） | 7 步仪器文件导入（CSV/TSV/XLSX）将原文件以 64-bit/SHA-256 归档至 `./assets/`（防碰撞）、多孔板 `>=2` 必选板、优先填入已有 `data_table`；多数值列 Tidy CSV 完整保留单位、生物学/技术重复、`raw` vs `derived`、值状态与异常孔排除原因 | [`v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md) §3.6 |
| L-05 | `05 复用实验` & `HomePins` 一致性 | 历史实验复制、个人模板复用与参考示例隔离（空 Vault 不污染个人模板）；`HomePins` 存于 `.asterlab/local.json` 并经原子读改写保护，文件/文件夹重命名移动与回收站恢复保持引用一致 | [`v1-home-and-workflow-design.md`](../product/v1-home-and-workflow-design.md) §3.4 |
| L-06 | 索引可重建与快照可恢复 | 删除 `.asterlab/cache/index.json` 后重启可从 `.asterml` 全量重建；`internal/recovery` 快照与导入资产防碰撞恢复可用；Windows 构建、升级/回滚与卸载不破坏用户 Vault 数据 | [`adr/0002`](../adr/0002-asterml-vault-pure-go-core.md)；[`adr/0003`](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) |

## 3. 非目标

V1.0 明确不做以下内容；任何一项都不构成发布阻塞，也不得在发布说明中被描述为“已内置”：

1. Rust Core、`Runs.dll` / `libRuns.so` 原生模块或 SQLite 权威记录库（已按 ADR-0002 正式退休）。
2. 插件 ABI、模板市场、真实仪器串口/驱动直连控制。
3. 多用户实时协同编辑、账号权限体系、服务器端集中数据库。
4. 电子签名（CFR 21 Part 11）或法定审计链；`operator` / `checked_by` / `> [!obs]` 仅为实验记录字段。
5. 移动端（Android / iOS）完整双向后台同步作为 Windows V1.0 的发布阻塞项。
6. 完整 ISA / AnIML / OBI / RO-Crate 导入导出或自动化实验方案生成代理。

## 4. 发布 DoD

| ID | 要求 | 证据（命令 / 工件） | 泳道 |
|---|---|---|---|
| DS-01 | 干净 Windows x64 机器安装/解压后可直接启动 `mygo-run.exe` 与 `asterlab.exe`，无需 Rust/Go/Node/`Runs.dll` | 运行 `AsterLab-MyGo-*-win-x64-setup.exe` 或解压 zip，启动后创建/打开纯文件 Vault | Windows |
| DS-02 | 四大表面（`TabHome`、`TabCalendar`、`TabFile`、`TabWorkbench`）及分屏、伴侣抽屉、命令面板、全局搜索可达且符合设计规范 | `python scripts/ci/check_ui_hygiene.py` 0 违规；1360×880、900×600、402×874 截图审查 | VPS + Windows |
| DS-03 | SDK 21 模块契约一致且 Pure-Go `astercore` / `astercmd` / `cmd/asterlab` 全量通过 | `python scripts/sdk/check.py`；`go vet ./...`；`go test -count=1 ./internal/... ./cmd/... ./e2e` | VPS + Windows |
| DS-04 | `ModeLab` 防误触与 `plan_snapshot` 锁定、跨设备同步及重启 Plan-vs-Actual 回顾闭环通过 | `internal/recovery`、`internal/syncengine`、`internal/vault` 与 `TestPhase3ExecutionObservationAndPlanVsActualRestartRecovery` | VPS + Windows |
| DS-05 | 7 步仪器导入、多数值列 Tidy CSV 导出、Word/PDF 导出与 `./assets/` SHA-256 防碰撞归档通过 | `TestDataFidelity*`、`TestTidyObservations*`、`TestM123LabIOImportExportAndShareWiring`、`internal/vault` 资产碰撞单测 | VPS + Windows |
| DS-06 | `TabHome`、`HomePins`（`local.json` 原子读改写）与 `TabWorkbench` 显式 `ToolWritebackTarget` 回写安全通过 | `TestV1HomeIntegration*`、`internal/tools`、`internal/shell` 单测全绿 | VPS + Windows |
| DS-07 | 根包 Pure-Go 测试门禁（显式 `-skip` 仅排除已退休 `Runs.dll` 与待对齐历史用例，不静默漏测新 V1.0 用例）在 Linux 与 Windows CI 全绿 | `.github/workflows/linux-tests.yml` 与 `.github/workflows/windows-build.yml` 原始输出 | VPS + Windows |
| DS-08 | Windows x64 安装、Beta 覆盖升级、应用内更新（`internal/updater`）与回滚、100%/150%/200% DPI 与深浅主题、卸载保留 Vault 实机验收 | Windows Gate 实机原始输出、`SHA256SUMS.txt`、`BUILD_INFO.txt`、`release-manifest.json` | Windows |

所有 DoD 的原始输出（命令、时间、机器与 commit）必须贴到发布记录或对应 PR；只写“通过”不算证据。
