# AsterLab 规范索引

本仓库已收敛为 **4 份内部权威规范** + **1 套公开用户帮助手册**，彻底消除多头文档与规则冲突。

| 分类 | 文档 | 负责范围 |
|---|---|---|
| **总入口** | [`../AGENTS.md`](../AGENTS.md) | 七条核心铁律、必跑门禁命令与协作红线 |
| **产品与 UX** | [`PRODUCT_AND_UX.md`](PRODUCT_AND_UX.md) | 信息架构、视图收敛（`设计 ↔ 执行`）、多天日程与台面执行语义、移动端手势与物理、状态词表、自由文档优先与冷静诊断 |
| **设计系统** | [`DESIGN_SYSTEM.md`](DESIGN_SYSTEM.md) | C1 单色+琥珀信号色盘、12/13/14 字号宪法、4px 栅格、四档同心圆角、几何化组件与 Layer-2 交互原语、动效与 UI Hygiene 门禁 |
| **架构与 AsterML** | [`ARCHITECTURE_AND_SPEC.md`](ARCHITECTURE_AND_SPEC.md) | 四仓分层（`AsterCore` / `AsterUI` / `AsterNous` / `AsterLab`）、`.asterml` v2.1 单真源、SciGraph / docengine / scimath / ProjectSchedule、通用模块组合铁律与 CLI 接口 |
| **工程与发版** | [`WORKFLOW_AND_RELEASE.md`](WORKFLOW_AND_RELEASE.md) | 本地构建与交叉编译、`mygo-automation` 实机像素验真、内测反馈（`FB-*`）SOP、发版打包与回归基线 |
| **云端开发交接** | [`HANDOFF_CLOUD.md`](HANDOFF_CLOUD.md) | 2026-12-25 全栈进度、四仓基线与 `go.mod` 配置、KB/MB 模型清单、全部产品决策红线与下一阶段 Harness vNext 路线图 |
| **公开用户手册** | [`guide/index.md`](guide/index.md) | 面向科研用户的帮助中心（部署至 `docs.asterlab.party`，零开发术语） |
| **发布记录** | [`release/CHANGELOG.md`](release/CHANGELOG.md) | 版本变更日志 |
| **SDK 目录校验** | [`sdk/module-catalog-v1.md`](sdk/module-catalog-v1.md) | 供 `scripts/sdk/check.py` 自动校验的模块清单 |
