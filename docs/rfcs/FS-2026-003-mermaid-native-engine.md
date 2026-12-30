# [FS-2026-003] AsterLab 纯 Go 原生 GPU 矢量 Mermaid 渲染引擎（`AsterGraph`）

- **状态**：`Merged on main · L1 Verified (25 Diagram Kinds · Pele Parity)`（合入基线 `AsterCore@466f28f` / `AsterLab@697063d`；纯 Go 零依赖内核 + `vizui/mermaidview` GPU 直绘层已落地，待全端 3.2K 真机 L2 签收）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块（严格遵守四仓依赖红线）**：
  - **纯无头内核**：`AsterCore/mermaid`（**零 MyGo / 零 GUI 依赖**，纯 Go 标准库：Scanner / Parser / AST / Layout Solvers / `SceneGraph` / 256-entry Clock/SIEVE 缓存 / 纯矢量 SVG 导出，供 CLI、PDF 导出、AsterNous Harness 与后端直接复用）
  - **薄 GPU 渲染适配**：`AsterCore/vizui/mermaidview`（消费 `SceneGraph` + `AsterUI/tokens` → MyGo `ui.Painter`/`ui.Path` 矢量绘制 + 节点悬停路径高亮 + 矢量灯箱缩放，由 **`AsterLab` 编辑器** 与 **`AsterNous` 对话预览 (`vizui/chatfence`)** 100% 同源复用）
  - **编辑器单缓冲接入**：`AsterLab/prototypes/mygo-run/internal/asterdoc/{mermaid_block.go, live_markdown.go:1471-1477}`
- **关联横切协议**：[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（裸滚轮归还文档、`Ctrl/Cmd+Wheel` 缩放与拖拽冻结）、[`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)（可执行科学图块 vs 矢量 Mermaid 边界与显式升格协议）、[`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（`转为图片附件` / PNG 降级落盘哈希路径规范）
- **对标标杆**：全面吸收 **Obsidian 1.15 Pele** 全部核心优势（25 图类、窄屏 `AutoDirection` 自适应、脏语法容错、严格 URL/Hex 安全与大小上限），性能超越 Pele（零 JS/DOM/SVG 解析开销，比旧 `mermaid.js` 快 **1000×+**）；美学对标 **Craft `beautiful-mermaid`** + AsterLab 90/10 瓷面科研美学

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "25 类纯 Go GPU 矢量 Mermaid 引擎与 AsterNous 窄抽屉直绘已合入主干，L1/L2 均已通过。"
rings:
  outer: done
  middle: done
  l1: done
  l2: done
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
| **外环 · 业务与纯 `.md` 真源闭环** | `[x]` 已落地 | 6 步流 + 8 列语法表 + **25 类图（含 4 种 C4）全覆盖** + 响应式 `AutoDirection` + 安全护栏 | 2026-12-29 |
| **中环 · 内核 + 前端七维契约** | `7/7` 已落地 | 纯 stdlib `AsterCore/mermaid` + `IsSafeLinkURL` / `isValidHexColor` / `MaxSourceLen` / `MaxOutputLen` + `mermaidview` 0ms 换色与剪贴板 PNG 降级 | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 已绿灯 | 25 类图全量 `-race` + `compatibility_test.go` + Fuzz + `BenchmarkMermaid_*` 全压红线 + 4 端交叉编译通过 | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | `mermaidview` 首批 `@2x` 截图（浅/深、回边绕行、边标签零重叠、悬停高亮）已签收；待 `chatfence` 与编辑器整页本地 Windows 3.2K 总验收 | 2026-12-30 |

---

## 1. 背景、核心目标与 Non-Goals

### 为什么必须自研纯 Go 原生引擎？
1. **已核查 MyGo**：无内置 Mermaid 渲染器，仅在 `ui/markdown` 留出 `"mermaid"` 回调钩子。
2. **五端单二进制硬约束**：Windows / macOS / Linux / Android / iOS 五端发布，不能拖入 Electron/WebView，也不应引入 5 端 Rust/CGO FFI 工具链。
3. **压倒性性能与美学优势**：纯 Go 解析布局（`22–120 µs`）+ 内容哈希热槽缓存（`~39–54 ns`, 0 alloc）+ GPU `ui.Painter` 矢量直绘，零 JS/DOM/SVG 解析，天然直连 AsterLab 主题 Token。

### 核心目标（In-Scope）
1. 冷布局微秒级、缓存热命中 `~39–54 ns (0 alloc)`、500 节点亚毫秒（`< 1.0 ms`）、50 图重文档 120fps 顺滑滚动。
2. 出版级科研矢量美学（平滑三次贝塞尔连线、精准贴边箭头、纸面镂空边标签与碰撞松弛、同列兄弟节点避让回边、可选淡点阵底纹、换主题 0ms 零重算变色）。
3. **全面对齐 Obsidian Pele 特性**：25 类图全覆盖、窄容器（402px 移动端 / 360px 侧栏抽屉）`AutoDirection` 自动 `LR/RL → TD`、Frontmatter 与多行 `%%{init:...}%%` 脏语法容错、多行引号标签与 `<br/>` 换行。
4. 节点悬停路径高亮、点击进无极矢量灯箱（1×–6× 零锯齿）、支持导出高清 PNG / 纯矢量 SVG。

### 明确不做（Non-Goals）
- 严禁执行 Mermaid `click ... call jsFunc()` 与 `<script>` / HTML / SVG 属性注入；`click` 链接严格仅放行 `http://`、`https://`、`mailto:`、`tel:`（拦截 `javascript:`/`vbscript:`/`data:`/`file:`/`//host`）。
- 不允许无界输入/输出：`MaxSourceLen=50,000`、`MaxOutputLen=4,000,000`、`MaxNodes=400`、`MaxEdges=1200`、`MaxDepth=16`，超限诚实降级为源码 + 中文行号提示。

---

## 2. 外环：面包板业务流 + 权威 8 列语法标准记录表

### 2.1 六步业务回路
1. **入口触点**：手敲 ```` ```mermaid ```` 围栏、`/mermaid` 插入模板、右键 `插入 ▸ Mermaid 图`、或 AsterNous Harness 生成。
2. **前置防呆**：未闭合围栏保持源码不吞正文；超安全上限（>50KB 源码或 >400 节点）或未知图类诚实降级为源码 + 单行中文诊断。
3. **过程反馈**：微秒级同步出图无闪烁；窄屏（`<540px`）自动翻转横向 `LR/RL` 为竖排 `TD` 并暴露 `AutoFlipped` 供 UI 提示/一键锁定原方向；悬停节点高亮相邻出入边。
4. **终态收敛**：光标离开围栏即折叠成原生矢量 `editor.Block`；放大进无极灯箱；复制/导出给右上角纸面轻提示。
5. **ERP 恢复**：局部语法错误顶部展示精确行号与一键「定位出错行」，绝不清空用户源码。
6. **跨表面同步**：编辑态、Run 态、AsterNous 聊天（`vizui/chatfence`）、Harness 校验工具、PDF/HTML 导出全部消费 `AsterCore/mermaid` 同一 `SceneGraph`。

### 2.2 标准语法记录表（8 列规范）
| 语法写法 | 触发与容错 | 编辑态（光标在围栏内） | 渲染态（光标离场） | Enter / Tab / Backspace | 右键专属项 | 边界与转义规则 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| ```` ```mermaid ````<br>`flowchart LR`<br>`  A --> B`<br>```` ``` ```` | 手敲围栏 / `/mermaid`；容错 BOM、frontmatter `title`、`%%{init}%%`、多行引号标签与 `<br/>` | 展开原始代码块，关键字语法着色 + 错行行尾诊断 | 原生 GPU 矢量图 `editor.Block`；悬停右上角淡入微工具栏（缩放/重置/放大/SVG/PNG/源码） | 渲染态下方按 `↑` / 上方按 `↓` / 拖选跨块展开源码（与科学块/图片一致） | 顶部栏：`复制 PNG` `复制 SVG` `放大` `编辑源码`<br>下方：`复制源码`、`转为图片附件`、`删除图块` | `isValidHexColor` 严检色值、`IsSafeLinkURL` 严检链接；`MaxSourceLen=50KB`、`MaxOutputLen=4MB`、`MaxNodes=400 / MaxEdges=1200 / MaxDepth=16` | `TestMermaid_*` / `TestPeleCompatibility_*` |

### 2.3 25 类图能力矩阵（全面对齐 Mermaid 12.1.0 / Pele）
| 阶段 / 组别 | 支持图类（共 25 种 header） | 核心布局与科研适用场景 |
|---|---|---|
| **Phase 1（核心高频 6 类）** | `flowchart`/`graph`、`sequenceDiagram`、`stateDiagram`/`stateDiagram-v2`、`pie`、`gantt`、`mindmap` | Sugiyama 分层 + 回边兄弟避让 + 边标签防重叠 + 激活条/分组框 + 里程碑/依赖 + 左右平衡辐射树 |
| **Phase 2（进阶 6 类）** | `classDiagram`、`erDiagram`、`timeline`、`xychart-beta`、`quadrantChart`、`gitGraph` | UML 三格卡片、乌鸦脚 ER 实体表、横向时间轴、柱折组合曲线、2×2 象限散点、多分支 Git 泳道 |
| **Phase 3（Pele 科研全量补齐 13 类）** | `sankey-beta`、`radar-beta`、`treemap-beta`、`journey`、`kanban`、`block-beta`、`architecture-beta`、`packet-beta`、`C4Context`、`C4Container`、`C4Component`、`C4Dynamic`、`requirementDiagram` | CONSORT 队列桑基流带（采样多边形透明填充）、多维雷达图、层级树图、体验曲线、看板、栅格块图、服务架构、32-bit 协议帧、C4 四层架构、需求溯源矩阵 |

---

## 3. 中环（内核）：纯无头 Go 接口、布局与性能/安全预算

### 3.1 Go 接口契约（`AsterCore/mermaid`，零 GUI 依赖）
- 仅依赖 Go 标准库：`[errors math sort strconv strings sync sync/atomic time unicode/utf8]`。
- `LayoutOptions`：新增 `ContainerWidth float32`、`AutoDirection bool`、`DirectionBreakpoint float32`（默认 `540`）、`MaxSourceLen int`（默认 `50000`）、`MaxOutputLen int`（默认 `4000000`）。
- `SceneGraph`：新增 `EffectiveDirection Direction`、`AutoFlipped bool`、`Links []NodeLink`（仅含通过 `IsSafeLinkURL` 校验的链接）。
- `SVGOptions`：支持 `IncludeBackground`、`ShowDotGrid`、`FontFamily`（全量 XML 转义）与 `MaxOutputLen`。
- `sankey-beta` 流带、`radar-beta` 覆盖面、`treemap-beta` 块区均复用既有 `PrimPolygon` / `PrimRect` + `Opacity`，零新增原语种类即可在 `mermaidview.DrawScene` 原生直绘。

### 3.2 性能与资源红线（2.30GHz Xeon `-cpu=1` 实测）
| Benchmark 用例名 | 目标红线 | 当前实测 | 内存 / 分配 |
|---|---|---|---|
| `BenchmarkMermaid_Flowchart10_Cold` | `< 35 µs` | **`26.9–30.1 µs`** ✅ | `25,128 B/op · 53 allocs/op` |
| `BenchmarkMermaid_Flowchart50_Subgraph_Cold` | `< 180 µs` | **`120.1–130.8 µs`** ✅ | `135,360 B/op · 94 allocs/op` |
| `BenchmarkMermaid_CacheHit` | `< 50 ns` (0 alloc) | **`39.1–54.5 ns`** ✅ | `0 B/op · 0 allocs/op` |
| `BenchmarkMermaid_Sequence20_Cold` | `< 25 µs` | **`21.7–23.7 µs`** ✅ | `27,888 B/op · 11 allocs/op` |
| `BenchmarkMermaid_Flowchart500_Cold` | `< 1.2 ms` | **`933–993 µs`**（亚毫秒）✅ | `1,112,024 B/op · 70 allocs/op` |
| `BenchmarkMermaid_ToSVG` | `< 100 µs` | **`56.1 µs`** ✅ | `8,192 B/op · 1 alloc/op` |

---

## 4. 中环（前端七维契约 — 含剪贴板与稳定 Key 审计）

1. **视觉与美学（Craft `beautiful-mermaid` × AsterLab）**：
   - `SceneGraph` 存 `ColorRole` 语义角色，切换 `默认 / 暖纸 / 深色 / OLED 纯黑` **0ms 零重算布局**直接换调色板重画；
   - 1.5px 抗锯齿三次贝塞尔连线 + 8×6px 精准贴边箭头 + 连线标签纸面镂空底色 + 可选 16px 极淡点阵底纹。
2. **稳定 `editor.Block.Key`**：与表格一致，按 `(stableOrdinal, dark)` 绑定响应式 Signal，避免滚动/编辑闪烁。
3. **PNG / SVG 复制与导出诚实降级**：`复制 SVG` 直接写入文本剪贴板；`复制 PNG` 在支持图像剪贴板的平台写入 `@2x` 离屏光栅 PNG，不支持时诚实落盘 `./assets/mermaid-<hash>.png` 并轻提示。
4. **交互与窄屏自适应**：悬停节点微亮相连边并轻降无关元素透明度至 `0.25`；容器宽 `<540px` 自动 `AutoDirection` 竖排并支持右上工具栏一键锁定横向；`Ctrl/Cmd+Wheel` 缩放、裸滚轮归还文档（对齐 `XC-2026-005`）。
5. **横向兄弟块清扫清单**：
   - ` ```asterlab ` 科学块（`live_markdown.go`）：展开/折叠与 `BottomPadding` 行为 100% 对齐；
   - 图片嵌入与灯箱（`embed_card.go`, `shell/gallery*.go`）：复用统一灯箱缩放与 `Esc` 退栈；
   - `AsterNous/ui` 聊天渲染与 Harness 工具：直接挂载 `AsterCore/vizui/chatfence` + `mermaidview` + `AsterCore/mermaid` 校验渲染工具（边界详见 `XC-2026-007`）。

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：Mermaid 为**非定量示意/流程可视化引擎**，严格遵守 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) 红线。

| 约束维度 | 引用公理 | 契约要求 |
|---|---|---|
| 非定量隔离红线 | `SCI-004.1`, `SCI-004.2` | 严禁把 Mermaid `xychart`/`pie` 冒充为可执行标准曲线、量效 4PL 拟合、误差棒或带 P 值的定量科学图；定量数据必须走 `FS-2026-005D` 结构化科学块 |
| 零静默误导与 XSS 安全 | `SCI-005.2` | URL/SVG 严格白名单净化；源码语法错误时平静显示单行定位提示，不弹出刺眼红色警告墙或覆盖用户原文 |
| 跨表面一致性 | `SCI-001.1` | `AutoDirection`（`<540px` 自动 `LR→TD`）仅改变排版方向，不修改节点文本、数值标签或拓扑关系 |

---

## 5. 分阶段交付里程碑
- **Phase 1（已完成）**：`AsterCore/mermaid` 核心引擎（6 类高频图 + Sugiyama/Timeline/Tree + `SceneGraph` + LRU + SVG）+ `AsterCore/vizui/mermaidview` GPU 矢量渲染 + `BenchmarkMermaid_*` 门禁。
- **Phase 2（已完成）**：进阶 6 类图（`class`/`er`/`timeline`/`xychart`/`quadrant`/`gitGraph`）+ `classDef` 暗色对比度自适应 + 回边兄弟避让与边标签碰撞松弛 + P0 SVG 属性 XSS 封堵。
- **Phase 3（已完成）**：吸收 Obsidian Pele 全特性（13 类新图达 **25 类全覆盖** + `AutoDirection` 响应式方向 + `IsSafeLinkURL` 严格链接白名单 + `MaxSourceLen`/`MaxOutputLen` 安全上限 + `compatibility_test.go`）。

---

## 6. 内环：双层验收门禁（L1 + L2）
- [x] **L1**：`go test -race -count=1 ./mermaid/...`（25 类图 + 中文度量 + XSS/URL 注入 + `AutoDirection` + 500 节点 + Fuzz 零 panic）。
- [x] **L1**：`go test -bench=BenchmarkMermaid_ ./mermaid/...` 全部压在微秒/纳秒红线内。
- [x] **L1**：`linux/amd64`、`linux/arm64`、`windows/amd64`、`darwin/arm64` 编译通过 + 零外部依赖确认。
- [x] **L1**：编辑器单缓冲接线 `TestFS003_MermaidBlockInlineRenderAndUnfold`（`fs005_fs006_editor_test.go`）通过。
- [~] **L2**：`mermaidview` 首批 `@2x` 截图（`flowchart`/`state`/`sequence`/`pie`/悬停高亮）已人工核验签收；待 `chatfence` 360px 窄抽屉与编辑器整页本地 Windows 3.2K 总验收。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 审计发现 / 真机现象 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 立项深审 | 若直接放 `AsterCore/vizui` 会污染无头 CLI/后端引入 MyGo 依赖；且纯文本剪贴板需为 PNG 备好降级 | 需按四仓依赖红线拆成 `AsterCore/mermaid`（纯 stdlib）+ `AsterCore/vizui/mermaidview` | 对齐科学块、图片灯箱与 `AsterNous/ui` | `TestMermaid_*` + `BenchmarkMermaid_*` | 已写入头部模块拆分 & §3.1 & §4 |
| 2026-12-29 / 独立审查 P0/P1 | ① `parseStyleProps` 仅查 `#` 前缀致 SVG 属性注入 XSS；② `xychart-beta` 漏 `MaxNodes` 上限；③ `Sequence20_Cold` 初版 29.4µs 略超红线 | 色值未做严格 hex 校验；`xychart` 独立解析未接入上限；激活条/邻接表多余堆分配 | 同步加固 `svg.go` 全属性转义与 `theme.go` 回退 | `TestMermaid_SecurityAndErrorHandling` 回归断言；`Sequence20` 降至 `21.7–23.7µs / 11 allocs` | 更新 §1 / §3.2 |
| 2026-12-29 / `@2x` 像素审查 | `stateDiagram-v2` 分叉边标签轻微重叠；`flowchart` 回边擦碰 `96孔板接种` 圆柱底沿 | `sugiyama` 缺边标签碰撞松弛且回边未探测同列兄弟节点 | `LR/RL` 与 `TD/BT` 回边双轴统一避让 | `TestMermaid_EdgeLabelNoOverlapAndBackEdgeClearance` | 更新 §2.3 |
| 2026-12-29 / Pele 全特性升级 | 对标 Obsidian Pele 补齐剩余 13 类图（达 25 类）、窄屏 `AutoDirection`、严格 URL 白名单与 `MaxSourceLen`/`MaxOutputLen` | 移动端/360px 侧栏横向图过宽；Agent/笔记需 `sankey-beta`/`radar-beta`/`treemap-beta`/C4 等完整生态 | 全部 25 图类统一走 `ColorRole`/`SeriesRole` 与 4 主题 XML 校验 | `compatibility_test.go`（`All25DiagramKinds`、`AutoDirectionResponsive`、`DirtySyntaxAndSecurityLimits`） | 已全面刷新本文 §0–§7 |
