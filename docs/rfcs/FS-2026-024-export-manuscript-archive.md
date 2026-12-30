# [FS-2026-024] 科学导出、手稿装配（Manuscript）与可复现归档管线（PDF / DOCX / SVG / PNG / Tidy CSV / XLSX / PZFX / `.asterbundle` / RO-Crate）

- **状态**：`Partially Implemented (W3 RO-Crate Seal, data/ & Frozen PDF L1 Verified) · M2 Pending`（Wave 3 已修复 `bundle.go` 自定义 `data/`/Unicode/wikilink 采集、`SealFiles`/公钥打包、私钥硬拒黑名单及 `pdf_sheet.go` `resolvePDFExportDate` + 冻结确定性导出；双渲染收敛/OOXML 去重/流式 ZIP 与 D-024-1..5 待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/manuscript/{asterviz_bridge.go, composition.go, focus.go, layout.go, projection.go, view.go}`
  - `AsterLab/prototypes/mygo-run/internal/labio/{bundle.go, docx.go, krt_export.go, xlsx_export.go, pzfx.go, tabular.go}`
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{pdf_sheet.go, component_export.go, plate_png.go, widget_tables.go}`
  - `AsterLab/prototypes/mygo-run/internal/uikit/plate/export.go`
  - `AsterLab/prototypes/mygo-run/internal/protocol/archive.go`（与导出重复的旧归档/PDF 入口）
  - `AsterCore/mermaid/svg.go` + `AsterCore/vizui/mermaidview/mermaidview.go`（矢量 SVG/PNG 导出）
- **关联横切与业务 RFC**：[`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)（结构化科学图 vs Mermaid 矢量导出边界） · [`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（自定义 `data/` 目录与资产引用解析） · [`XC-2026-009`](XC-2026-009-send-to-nous-asset-handoff.md)（`vault://` 资产移交） · [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（归档封存证明与签章证书携带） · [`FS-2026-003`](FS-2026-003-mermaid-native-engine.md) · [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) · [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md) · [`FS-2026-009`](FS-2026-009-run-mode-and-review.md) · [`FS-2026-014`](FS-2026-014-csv-preview-and-nous-handoff.md) · [`FS-2026-025`](FS-2026-025-protocol-templates-guide-nl.md) · [`FS-2026-026`](FS-2026-026-scicamera-updater-recovery.md)

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "RO-Crate 封存打包与自定义 data/ 归档已过 L1；待 M2 收敛双清单流式 ZIP、OOXML 与孔板导出。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-024-3"
    question: ".asterbundle 与 RO-Crate 1.1 是否统一为双清单流式 ZIP？"
    options:
      - "推荐：统一为流式双清单 ZIP（manifest + ro-crate + 可选 .seal.json）"
      - "保持两套独立导出格式"
  - id: "D-024-2"
    question: "PDF 导出中 CJK 字体缺失时的跨平台兜底策略？"
    options:
      - "推荐：随包内置精简 NotoSansSC 或按需 SHA-256 拉取缓存"
      - "依赖系统已安装字体"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 导出与归档业务闭环** | `[~]` W3 安全与封存已落地 | **已做（Wave 3）**：`internal/labio/bundle.go` 修复 `reBundleAssetRef` + `collectBundleAssetRefs`（覆盖自定义 `data/`、Unicode/空格/括号路径与 `![[...]]`）、自动打包匹配 `.seal.json`/`.pub.json`、`ExportELN` RO-Crate v1.1 `SealFiles` 与私钥硬黑名单；`internal/asterdoc/pdf_sheet.go` 替换硬编码 `2000-01-01` 为 `resolvePDFExportDate`（`pdf.go` `ExportFrozenPDFWithRunRecords` 显式设 `Deterministic: true`）。**待做（M2）**：孔板/DOCX/流式 ZIP 收敛与 D-024-1..5 | 2026-12-30 |
| **中环 · 内核与前端八维（含六轴矩阵）** | `8/8` 已深审 | 盘清 7 项真代码缺口（RO-Crate 漏封存与自定义 `data/` 漏打包、PDF 硬编码时间戳已修；双份孔板渲染器、双份 DOCX 生成器、双份 PDF/ZIP 管线、系统 CJK 字体待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 核心已通过 | `internal/labio/bundle_seal_w3_test.go`（`TestBundleW3_CustomDataDirUnicodeSealAndPrivateKeyDenylist`）+ `internal/asterdoc/pdf_test.go`（`TestExportFrozenPDFWithRunRecordsPaginatesDeterministically` 等 `TestExportDocumentPDF*`）+ `internal/manuscript` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口 × 4 主题下统一导出面板 + 实导 A4 PDF/DOCX/SVG/PNG 逐页人工审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策

### 1.1 现状已实现 vs 开环缺口逐项审计（精确源码位置）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 重复分裂 | 严重度 |
|---|---|---|---|
| **孔板 PNG / SVG 双轨分裂** | `internal/uikit/plate/export.go:46` (`RenderSVG`) 与 `export.go:284` (`RenderPNG`) 输出含标题、标签与图例的完整卡片；`internal/asterdoc/component_export.go:123` (`RenderPlateSVG`) 已复用它 | `internal/asterdoc/plate_png.go:17` (`RenderPlatePNG`) 是**独立手绘圆点的第二套光栅器**，缺失孔位标签、分组图例、培养皿/泳道拓扑语义，导致导出的 PNG 与界面/SVG 长相不一致 | **P0** |
| **DOCX 生成器双份并存** | `internal/labio/docx.go:73` (`ExportDocx`) 支持章节、表格、脚注与内嵌 PNG；`internal/labio/krt_export.go:1415` (`RenderKRTWordDOCX`) 为 STAR Methods 关键资源表独立拼 OOXML | 两套手写 `archive/zip` + `encoding/xml` OOXML 构建器并存，样式/字体（CJK EastAsia 映射）、页眉页脚与 XML 转义规则各自演化 | **P1** |
| **归档与 PDF 双管线并存** | `internal/asterdoc/pdf_sheet.go:155` (`ExportDocumentPDF`) 与 `internal/labio/bundle.go:75` (`ExportAsterBundle`，含 `bundle.go:564` RO-Crate 1.1 `@graph`) 为主流管线 | `internal/protocol/archive.go:48, 322, 491` 仍保留另一套 `Archive.WriteBundle` / `Archive.PDF` 独立实现，两套归档 manifest schema 不互通（详互链 `FS-2026-025`） | **P1** |
| **`.asterbundle` 资产正则 & 合规缺件** | `internal/labio/bundle.go:75, 287` 实现 SHA-256 校验与 zip-slip 防护 | ① `bundle.go:69` `reBundleAssetRef` 仅匹配 `assets/[A-Za-z0-9_.\-/]+`，**漏掉自定义 `data/` 目录（`XC-008`）、`![[...]]` 双链图片及含中文/空格路径**；② 未打包 `.asterlab/seals/*.seal.json`、公钥与审计链切片（`XC-012`），外部核验方无法离线验证 21 CFR Part 11 签章 | **P0** |
| **PDF 跨平台字体与可复现时间戳** | `internal/asterdoc/pdf_sheet.go:55-76` 列出 Win/macOS/Linux/Android 字体路径并做 `probeFontLoadsCleanly`；`pdf_sheet.go:168-169` 锁死 `2000-01-01` 创建时间保确定性 | ① 精简 Linux 容器或无预装字体的移动端直接报 `cannot export Chinese text: no valid CJK TrueType font found`（`pdf_sheet.go:131`）；② 强制 `2000-01-01` 导致已封存终稿 PDF 元数据丢失真实签章时间；③ 未接入 `AsterCore/mermaid/svg.go` 矢量嵌入，复杂图退化为位图 | **P0** |
| **导出无统一任务编排与取消** | 各调用点（`experiment_page.go:4729, 6869, 8706`、`widget_tables.go:5348`、`component_export.go:1080`）各自同步在回调中写盘 | ① 大实验打包 `.asterbundle` 或渲染多页 A4 PDF 时无统一进度条、`Esc`/按钮取消与后台 `c.Post` 回报；② `ExportAsterBundle` 把所有文件字节全量读进内存 slice `payloads`（`bundle.go:101`），多张高分辨率显微 TIFF 时易 OOM | **P1** |
| **手稿装配（Manuscript）视图缺统一导出栏** | `internal/manuscript/asterviz_bridge.go:29`、`projection.go:39, 63`、`view.go:371` 实现统一密度切换与 `DocumentIR` 投影 | 缺少「一键导出当前手稿装配视图」的格式/脱敏/DPI/主题统一对话框与导出历史记录 | **P1** |

### 1.2 待拍板设计决策（`D-024-1..5`）

1. **【`D-024-1`】孔板 PNG/SVG 导出是否彻底收敛至 `internal/uikit/plate/export.go` 单一真源？**
   - **推荐方案（立即收敛，废弃旧圆点光栅器）**：由 `plate.RenderSVG` / `plate.RenderPNG`（支持 `colorBy` / `factorKey` / 拓扑标签 / 图例）成为唯一出口，`asterdoc/plate_png.go` 改为薄封装转发，确保屏幕上所见即导出 SVG/PNG。
   - **备选方案**：保留两套渲染器（缺点：每次孔板 UI 演进必然出现双端不一致）。
2. **【`D-024-2`】PDF 导出中 CJK 字体缺失时的跨平台兜底策略？**
   - **推荐方案（随包内置最小子集 NotoSansSC 或按需下载校验字体包，零硬报错）**：在桌面/移动端发布包中内置精简或完整压缩版 Noto Sans SC 字体（或首用按 SHA-256 拉取至本地缓存）；同时增加「可复现确定性模式 / 正式签章归档模式」开关——后者在 PDF 元数据与尾页签章页写入真实 `SealedAt` 与 `ExperimentSHA256`。
   - **备选方案**：继续依赖宿主 OS 字体目录（缺点：Linux CI/容器/精简系统直接无法导出中文 PDF）。
3. **【`D-024-3`】`.asterbundle` 与 `RO-Crate 1.1` 是否统一为「带合规证明的双清单 ZIP」？**
   - **推荐方案（默认双清单 + 流式 ZIP 写入）**：每个 `.asterbundle` 同时包含 `manifest.json`（内部快速校验）与 `ro-crate-metadata.json`（FAIR 学术互操作），且可选「含封存证明」打包 `.seal.json` + 公钥 + 相关审计链片段；写入改为流式 `io.Copy` 算哈希，内存峰值 `< 16 MB`。
   - **备选方案**：将 `.asterbundle` 与 `RO-Crate` 拆成两个独立菜单项与实现。
4. **【`D-024-4`】DOCX 导出是否统一收敛 `internal/labio/docx.go` 与 `krt_export.go`？**
   - **推荐方案（统一 OOXML Core Builder）**：抽取 `labio.OOXMLWriter`（统一 `styles.xml`、CJK EastAsia 字体、表格边框与页眉页脚），`ExportDocx` 与 `RenderKRTWordDOCX` 共用底座，消除双份 XML 拼装。
   - **备选方案**：维持两份实现各自维护。
5. **【`D-024-5`】导出数据表时「排除孔位 / 异常值 / 盲法分组」的默认安全口径？**
   - **推荐方案（原始数据永久保留 + 显式标记列 + 盲态防泄露门禁）**：`ExportDataTableRaw` 与 `ExportTidyCSV` 默认导出**全部原始观测**并以 `excluded` / `qc_status` / `value_status` 列显式标注（绝不静默丢行！）；若实验仍处于盲法（`blinded`）且未完成经审计的揭盲（`UnblindRunGroupCompare`），导出弹窗显式拦截或仅允许输出脱敏分组码 `Group_A/B`。
   - **备选方案**：默认剔除 `excluded` 行直接导出（风险：破坏科研可复现性与审稿核验链）。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **所见即所得与单一导出引擎**：孔板、曲线、表格、手稿装配、KRT 与整篇实验笔记均走统一导出引擎与视觉 Token。
2. **出版级 & 审稿可复现**：Tidy 长表（Prism/R/Python 直读）、`.pzfx`、`.xlsx`、`.docx`、矢量 `.svg`、高 DPI `.png`、A4 `.pdf` 与 `.asterbundle` + RO-Crate 1.1 一键产出，携带哈希与封存证明。
3. **大文件流式零 OOM + 可取消进度**：任何超过 `300ms` 的导出均不冻结 UI，支持中途取消并自动清理半成品临时文件。

### 明确不做（Non-Goals）
- 不引入外部 Pandoc / LaTeX / Chromium / LibreOffice 运行时依赖（坚持 100% Pure-Go 跨 5 端离线导出）。
- 不做云端期刊投稿 API 直连或在线协编 Word。
- 不在本 RFC 定义 21 CFR Part 11 签名格式（唯一权威见 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)）。

---

## 3. 外环：6 步业务回路与 8 列导出契约表

### 3.1 六步业务回路
1. **入口触点与互斥**：文档顶栏「导出」、命令面板 `host-export-pdf` / `host-export-xlsx`、组件右键 `buildComponentShareMenu`（`component_export.go:1080`）、数据表工具栏与手稿视图工具栏统一打开「导出与归档抽屉/弹窗」；互斥禁止同时写入同一目标路径。
2. **前置防呆**：自动检测 ① CJK 字体可用性 ② 缺失的外部资产/快照（高亮列明并允许「跳过缺失继续」或「取消」）③ 盲法未揭盲防泄露告警 ④ 若为已封存实验提示「将随包携带签章证明」。
3. **过程反馈**：耗时 `>300ms` 展示分阶段真实进度（扫描引用 → 渲染图表 → 写入归档 → SHA-256 校验），提供「取消」按钮并清理 `.tmp` 文件。
4. **终态收敛**：全部格式均先写同目录 `<name>.tmp` 再原子 `os.Rename`，写完校验输出字节数与哈希，成功后右下/右上克制轻提示（含「打开所在文件夹 / 复制路径」）。
5. **ERP 可恢复错误**：权限不足 / 磁盘已满 / 字体损坏 / 资产丢失时，明确告知 ① 失败环节 ② 原实验 `.md` 与数据完好无损 ③ 一键重试或切换保存目录。
6. **跨表面同步**：导出不修改源 `.md`（只读零副作用）；成功归档后可选向设备审计账本（`XC-012`）追加一条 `export_bundle_created` 记录（仅记路径/哈希/格式）。

### 3.2 权威导出格式契约表（8 列）

| # | 格式 | 入口函数 / 目标模块 | 默认包含内容 | 关键科学/合规约束 | 主题策略 | 原子性与大小保护 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| 1 | A4 PDF | `asterdoc.ExportDocumentPDF` (`pdf_sheet.go:155`) | 标题、元数据、步骤、表格、孔板、计算配方、图片、可选尾页签章页 | 支持 CJK 兜底；正式签章态写入真实 `SealedAt` | 强制浅色纸面（防费墨） | 流式写 `.tmp` 后原子重命名 | `TestExp_PDFCJKAndSealFooter` |
| 2 | Word DOCX | `labio.ExportDocx` (`docx.go:73`) + 统一 `OOXMLWriter` | 章节、表格、脚注、内嵌 PNG、STAR KRT 附录 | EastAsia 中文字体完整声明 | 浅色纸面 | 标准 OOXML ZIP 结构校验 | `TestExp_DOCXUnifiedOOXML` |
| 3 | Standalone SVG | `plate.RenderSVG` / `component_export.go:259` / `mermaid/svg.go` | 纯矢量几何、文字与图例 | 禁止将位图伪装成 SVG（定量图遵 `XC-007`） | 可选浅/深色（默认浅色） | XML 转义校验 | `TestExp_PlateSVGMatchesUI` |
| 4 | High-DPI PNG | `plate.RenderPNG` (`uikit/plate/export.go:284`) / `RenderModulePNG` | 2x/3x 高清卡片图 | `plate_png.go` 收敛转发，带完整标签与图例 | 可选浅/深色 | 无底部多余空白裁剪（`cropBottomCanvasRows`） | `TestExp_PlatePNGUnified` |
| 5 | Tidy CSV | `labio.ExportTidyCSV` (`tabular.go:931`) | 长格式观测行（含 UTF-8 BOM） | 保留全部原始值并显式含 `excluded` / `value_status` | N/A | Excel 中文不乱码 | `TestExp_TidyCSVPreservesExcluded` |
| 6 | Excel XLSX | `labio.ExportExperimentXLSX` (`xlsx_export.go:136`) | 元数据、分组、孔板矩阵、长表多 Sheet | 数值列存真浮点而非文本 | N/A | 防止 CSV/公式注入前缀 | `TestExp_XLSXFormulaInjectionSafe` |
| 7 | Prism PZFX | `labio.ExportPZFX` (`pzfx.go:68`) | PrismXML 5.00 分组/XY 表 | 排除值标记保留供 Prism 复核 | N/A | XML 合法性与往返一致 | `TestExp_PZFXRoundTrip` |
| 8 | `.asterbundle` + RO-Crate 1.1 | `labio.ExportAsterBundle` (`bundle.go:75`) | `.md` + `assets/` + 自定义 `data/` + `plan-snapshots/` + `seal.json` + 公钥 + 双 manifest | 严格遵循 `XC-008` 与 `XC-012`；zip-slip 硬防御 | N/A | 流式写入 + SHA-256 逐项验证 | `TestExp_BundleDataDirAndSeal` |

---

## 4. 中环 · 内核架构、Go 接口与性能/安全预算

```go
// 建议落于 AsterLab/prototypes/mygo-run/internal/labio/pipeline.go
type ExportFormat string

const (
    FormatPDF    ExportFormat = "pdf"
    FormatDOCX   ExportFormat = "docx"
    FormatSVG    ExportFormat = "svg"
    FormatPNG    ExportFormat = "png"
    FormatCSV    ExportFormat = "tidy_csv"
    FormatXLSX   ExportFormat = "xlsx"
    FormatPZFX   ExportFormat = "pzfx"
    FormatBundle ExportFormat = "asterbundle"
)

type ExportRequest struct {
    VaultRoot       string
    ExpRelPath      string
    Format          ExportFormat
    DestPath        string
    IncludeSeal     bool // 启用时携带 XC-2026-012 seal.json + 公钥 + 审计切片
    Deterministic   bool // true=固定时间便于逐字节回归；false=写入真实时间/签章时间
    AllowUnblinded  bool // 仅经审计揭盲后允许为 true
    DarkTheme       bool // 仅对 SVG/PNG 生效
    DPI             int  // 默认 2x
}

type ExportProgress struct {
    Stage string // "scan" | "render" | "pack" | "verify"
    Done  int
    Total int
    Label string
}

type ExportJobResult struct {
    DestPath     string
    SHA256       string
    SizeBytes    int64
    SkippedFiles []string
    Warnings     []string
}

type ExportCoordinator interface {
    Run(ctx context.Context, req ExportRequest, onProgress func(ExportProgress)) (ExportJobResult, error)
}
```

### 性能与安全预算

| 指标 | 预算上限 | 验证手段 |
|---|---|---|
| 100 MB 显微图像实验流式打包 `.asterbundle` 峰值内存 | `< 24 MB` | `BenchmarkExp_BundleStreaming100MB` |
| 含 20 页图文 + 3 块孔板的 A4 PDF 生成 | `< 600 ms` | `BenchmarkExp_PDF20Pages` |
| 10,000 行 Tidy CSV / XLSX 导出 | `< 150 ms` | `BenchmarkExp_Tabular10kRows` |
| 安全红线 | ① 防止 zip-slip 路径穿越；② 防止 XLSX/CSV 公式注入（`=`, `+`, `-`, `@` 开头文本转义）；③ 盲法未揭盲防泄露；④ 严禁打包私钥 `*.key*` | 单测硬断言 |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2`（数值列存真浮点、单位表头完整、PDF/SVG/PNG 所见即所得）、`SCI-003.1` / `SCI-003.3`（导出孔板严格区分 `edge_pbs` 与光学 `blank`、未揭盲文档禁泄真实分组名）、`SCI-004.1`（Tidy CSV/PZFX 永久保留全部原始观测并显式含 `excluded` 列）、`SCI-005.3`（`.asterbundle`/RO-Crate 1.1 携带 `seal.json`+公钥+SHA-256、严禁打包私钥）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `Format`（PDF/DOCX/SVG/PNG/CSV/XLSX/PZFX/Bundle） | `ExportRequest` | 主面板露出 | 隐藏 `OOXML`/`RO-Crate @graph`/`BOM` 实现词 |
| `IncludeSeal`（`.seal.json` + 公钥） | `XC-2026-012` | 主面板露出（默认随封存勾选） | **全链路黑名单硬拒 `*.key*` 私钥** |
| `Deterministic` | `ExportRequest` / `pdf_sheet.go` | 后台区分 | 回归测试确定性 `2000-01-01`；正式签章写 `SealedAt` |
| `AllowUnblinded` | 揭盲审计态 | 前置阻断提示 | 未经审计揭盲仅允许输出脱敏码 `Group_A/B` |
| `excluded` / `value_status` | `ExportTidyCSV` | 默认导出列 | 严禁静默丢弃排除孔或异常观测 |

3. **默认模式与台面心智声明**：PDF/DOCX 导出无论当前界面是否为 OLED 纯黑，默认强制浅色纸面（省墨且符合期刊审稿习惯）；数据导出默认「保留全部原始记录并标注剔除列」，保护科研可复现性与审稿核验链。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 异常值行为 |
|---|---|---|---|
| XLSX 数值单元格 | 浮点 + 独立单位列 | 存储真浮点，防文本化 | `=`, `+`, `-`, `@` 开头文本自动防公式注入 |
| 孔板 SVG/PNG 摘要 | 分类计数 | 调用 `FormatWellSummaryText` | `edge_pbs` 不计入 `blank` 或样本孔 |
| 缺失资产 / 字体 | 预检清单 | 显式列出缺失文件 | 不静默产出破图，支持跳过或取消并清理 `.tmp` |

5. **真实湿实验台面演练（Bench Walkthrough）**：封存一篇含自定义 `data/实验 图1.tiff`、96 孔板（36 孔 `edge_pbs`）与 2 个排除孔的实验 → 导出 `.asterbundle` + `Tidy CSV` + `A4 PDF`：归档包含中文路径原图与 `.seal.json` 但不含私钥；`Tidy CSV` 完整保留 2 个排除孔并标 `excluded=true`；孔板 SVG 与 PDF 尾页真实记录 `SealedAt` 与 `ExperimentSHA256`。

---

## 5. 中环 · 前端八维完备契约、兄弟清扫与六轴组合矩阵

1. **5+N 状态机**：`Idle | Precheck | PrecheckBlocked(missingAssets/blinded/noFont) | Running(stage, done, total) | Cancelling | Succeeded | PartialWarning(skipped) | Failed(recoverable)`。
2. **交互、焦点与键盘**：`Esc` 单层退栈（取消确认 → 关闭导出弹窗），焦点返回原触发按钮；保存路径输入框支持 IME。
3. **防御式布局**：`3.2K / 1440 / 960 / 402` × 4 主题 × 100% `theme.GetTokens`；移动端 `402px` 采用底部 Sheet 并默认对接系统分享面板（`Share`），导出选项项高 `≥ 44px`。
4. **错误恢复**：失败保留用户已选格式、目录与开关状态，一键「换个目录重试」或「忽略缺失资产继续」。导出全程零修改源文档。
5. **文案红线**：使用 **「导出」「归档包」「保留原始记录」「含签章证明」**；严禁暴露 `OOXML`、`RO-Crate @graph`、`BOM`、`PZFX XML 5.00` 等实现细节词。
6. **单真源与生命周期**：后台 `goroutine` + `context.WithCancel` + `c.Post` 刷新进度；Tab/弹窗销毁时自动 `cancel()`。
7. **横向兄弟清扫清单**：
   - `internal/asterdoc/plate_png.go` → 收敛至 `internal/uikit/plate/export.go`；
   - `internal/labio/krt_export.go` + `internal/labio/docx.go` → 共享 `OOXMLWriter`；
   - `internal/protocol/archive.go` → 废弃重复归档/PDF 逻辑并转发到 `labio.ExportAsterBundle` / `asterdoc.ExportDocumentPDF`；
   - `internal/asterdoc/component_export.go` + `internal/manuscript/view.go` + `experiment_page.go` → 共用 `ExportCoordinator`。
8. **六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 自定义 `data/` 与中文/Unicode 文件名 × `.asterbundle` / RO-Crate** | 引用 `./data/实验 图1.tiff` 与 `![[结果 2.png]]` 完整入包且 `ImportAsterBundle` 原路径无损还原 | `TestExp_BundleDataDirAndSeal` |
| **× 已封存实验 × 导出与盲法防泄露** | 勾选含签章证明时自动附带 `.seal.json` + 公钥 + 审计切片，绝不含私钥 `*.key*`；未揭盲文档禁泄真实分组名 | `TestExp_SealedAndBlindedExportGuard` |
| **× 导出中途取消 / 磁盘满 / 权限拒绝** | 取消后立即中止压缩、删除 `.tmp` 残文件、源 `.md` 零字节改动 | `TestExp_CancelCleansTempFile` |
| **× 科学组件 × 深色主题 UI vs 浅色纸面导出** | OLED 纯黑主题下导出的 PDF/DOCX 自动切换浅色纸面且文字对比度 `≥ 4.5:1`；SVG/PNG 保持主题可选且孔板与 UI 1:1 一致 | `TestExp_DarkUIExportsLightPaper` |
| **× 大文件 / 缺失外链 × 进度与不卡帧** | 100 MB 资产流式归档无 OOM；缺失图片给出清单而非静默破图 | `TestExp_MissingAssetPrecheck` |
| **× 4 视口 × 导出弹窗与移动端分享** | `402px` 移动端 Sheet 无横滚、选项易点；`960px` 窄窗长路径省略不破框 | `TestExp_ExportDialog4Viewports` |

---

## 6. 分阶段里程碑与 Prototype 交付契约

- **Phase 0（Prototype 先行）**：交付统一「导出与归档」抽屉/弹窗交互原型（桌面弹窗 + 手机 Sheet），覆盖格式选择、前置缺件检查、签章证明开关与 `>300ms` 进度/取消态。
- **Phase 1（P0 收敛与合规修复）**：收敛 `plate_png.go` 至 `plate.RenderPNG`；`bundle.go` 接 `XC-008` 引用解析 + `XC-012` 封存证明 + 流式写入；解决 PDF CJK 字体跨平台兜底与真实签章时间。
- **Phase 2（P1 去重与手稿装配闭环）**：抽取 `OOXMLWriter` 合并 `docx.go` 与 `krt_export.go`；废弃 `protocol/archive.go` 重复 PDF/ZIP；落地 `ExportCoordinator` 并接入 `manuscript/view.go`。

---

## 7. 内环 L1/L2 验收门禁

- [ ] **L1 机器下限**：
  - 全部 `TestExp_*` 回归与六轴测试在 `go test -race -count=1 ./internal/labio ./internal/asterdoc ./internal/uikit/plate ./internal/manuscript ./internal/protocol` 全绿（含 `TestExp_PDFCJKAndSealFooter`、`TestExp_DOCXUnifiedOOXML`、`TestExp_PlateSVGMatchesUI`、`TestExp_PlatePNGUnified`、`TestExp_TidyCSVPreservesExcluded`、`TestExp_XLSXFormulaInjectionSafe`、`TestExp_PZFXRoundTrip`、`TestExp_BundleDataDirAndSeal`、`TestExp_SealedAndBlindedExportGuard`、`TestExp_CancelCleansTempFile`、`TestExp_DarkUIExportsLightPaper`、`TestExp_MissingAssetPrecheck`、`TestExp_ExportDialog4Viewports`）；
  - 3 项性能基准达标（流式打包峰值 `< 24 MB`、20 页 PDF `< 600 ms`、10k 行表格 `< 150 ms`）；
  - `check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。
- [ ] **L2 像素上限**：
  - 实导同一份含「中文步骤 + 96 孔板 + 标准曲线 + 缺失图提醒 + 封存签章」的实验为 PDF/DOCX/SVG/PNG/XLSX，人工逐页核验排版与孔板 1:1 一致性；并在 4 视口 × 4 主题下核验导出弹窗 `@2x` 截图。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-30 / HEAD | ① `plate_png.go` 与 `plate/export.go` 双渲染分裂；② `docx.go` 与 `krt_export.go` 双 OOXML；③ `protocol/archive.go` 与主流管线重复；④ `bundle.go` 漏扫 `data/` 与 `.seal.json` 且全量进内存；⑤ 无预装 CJK 字体的 Linux 导出失败 | 多阶段快速迭代各模块就地自建导出器，缺乏统一 `ExportCoordinator` 与流式归档底座 | 同步清扫 `component_export.go`、`manuscript/view.go`、`experiment_page.go`、`protocol/archive.go` | 立项 `TestExp_*` 13 项测试 + 3 项基准 | 立项 `FS-2026-024` 活 RFC |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 RO-Crate 封存、`data/` 采集与 PDF 时间戳落地**：`internal/labio/bundle.go` 新增 `collectBundleAssetRefs` 支持自定义 `data/`/Unicode/空格/括号/`![[...]]`、打包 `.seal.json`/`.pub.json`、私钥全链路 denylist（导出/导入/RO-Crate）；`internal/asterdoc/pdf_sheet.go` 落地 `resolvePDFExportDate`（`pdf.go` `ExportFrozenPDFWithRunRecords` 设 `Deterministic: true` 修复 Gate 4 回归） | — | `bundle.go` / `pdf_sheet.go` / `pdf.go` | `TestBundleW3_CustomDataDirUnicodeSealAndPrivateKeyDenylist`、`TestExportFrozenPDFWithRunRecordsPaginatesDeterministically` | 标为 `Partially Implemented (W3 RO-Crate Seal, data/ & Frozen PDF L1 Verified) · M2 Pending` |
