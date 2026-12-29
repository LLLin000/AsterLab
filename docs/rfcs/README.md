# AsterLab 活需求档案库（Living RFC Registry）

本目录是 AsterLab 所有非 trivial 功能与核心体验重构的**唯一活需求档案库**。规范与模板定义见 [`docs/WORKFLOW_AND_RELEASE.md`](../WORKFLOW_AND_RELEASE.md#15-三层嵌套闭环研发模型与需求文档rfc标准模板)。

> **使用纪律**：
> 1. 动代码前先建 RFC（前端/混合必附可交互 Prototype）并完成深度代码审计；
> 2. 开发与测试期间实时打勾更新该 RFC 的 **外环 / 中环 / 内环进度看板**；
> 3. 发版后每次真机发现问题，直接回到原 RFC 底部 **PDCA 进化台账**走完 4 步闭环（修根因 → 扫同类兄弟 → 补回归用例 → 回写规范/Lint）。

---

## 活跃 RFC 索引表

| 编号 | 标题 | 类型 | 状态 | 外环 | 中环 (8维) | 内环 L1/L2 | 档案 |
|---|---|---|---|---|---|---|---|
| `FE-2026-001` | 编辑区极简对象感知右键菜单系统 | FE | `Audited · Prototype Ready` | `[~]` | `8/8` | `[ ] / [ ]` | [FE-2026-001-editor-context-menu.md](FE-2026-001-editor-context-menu.md) |
| `FS-2026-002` | 增强型原地直编 Markdown（GFM）表格编辑器 | FS | `Audited · Prototype Ready` | `[~]` | `8/8` | `[ ] / [ ]` | [FS-2026-002-gfm-table-editor.md](FS-2026-002-gfm-table-editor.md) |
| `FS-2026-003` | 纯 Go 原生 GPU 矢量 Mermaid 渲染引擎（`AsterGraph`） | FS | `Audited · Prototype Ready` | `[~]` | `8/8` | `[ ] / [ ]` | [FS-2026-003-mermaid-native-engine.md](FS-2026-003-mermaid-native-engine.md) |
| `FE-2026-004` | `[[双链]]` `Ctrl/Cmd+Hover` 悬浮页面预览卡片 | FE | `Audited · Prototype Ready` | `[~]` | `8/8` | `[ ] / [ ]` | [FE-2026-004-wikilink-hover-preview.md](FE-2026-004-wikilink-hover-preview.md) |
| `FS-2026-005` | 单缓冲内嵌科学组件全生命周期、表单稳定与防闪烁拖拽契约 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | [FS-2026-005-scientific-blocks-lifecycle.md](FS-2026-005-scientific-blocks-lifecycle.md) |
| `FS-2026-006` | 纯 `.md` 全量 Markdown 语法（对标 Obsidian）+ 极简 LaTeX + `<step>` 边界标准表 | FS | `Audited · Ready for Review` | `[~]` | `8/8` | `[ ] / [ ]` | [FS-2026-006-markdown-syntax-and-latex.md](FS-2026-006-markdown-syntax-and-latex.md) |
