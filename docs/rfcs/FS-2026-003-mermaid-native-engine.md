# [FS-2026-003] AsterLab 纯 Go 原生 GPU 矢量 Mermaid 渲染引擎（`AsterGraph`）

- **状态**：`Audited · Prototype Ready`（已完成四仓依赖隔离与字体度量/剪贴板深审，待终审开工）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块（严格遵守四仓依赖红线）**：
  - **纯无头内核**：`AsterCore/mermaid`（**零 MyGo / 零 GUI 依赖**，纯 Go 标准库：Scanner / Parser / AST / Layout Solvers / `SceneGraph` / LRU 缓存 / 纯矢量 SVG 导出，供 CLI、PDF 导出、单测与后端直接复用）
  - **薄 GPU 渲染适配**：`AsterCore/vizui/mermaidview`（消费 `SceneGraph` + `AsterUI/tokens` → MyGo `ui.Painter`/`ui.Path` 矢量绘制 + 节点悬停路径高亮 + 矢量灯箱缩放，由 **`AsterLab` 编辑器** 与 **`AsterNous` 对话预览** 100% 同源复用）
  - **编辑器单缓冲接入**：`AsterLab/prototypes/mygo-run/internal/asterdoc/mermaid_block.go`
- **对标标杆**：性能超越 **Obsidian 1.15 Pele**（零 JS/DOM/SVG 解析开销，比旧 `mermaid.js` 快 **1000×+**）；美学对标 **Craft `beautiful-mermaid`** + AsterLab 90/10 瓷面科研美学

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` 已深审待批 | 6 步流 + 8 列语法表 + 11 类图分阶段覆盖 + 安全护栏 | 2026-12-29 |
| **中环 · 内核 + 前端七维契约** | `7/7` 已深审 | 纯无头 `AsterCore/mermaid` 拆层 + 可注入 `TextMeasurer` + 剪贴板 PNG 降级契约 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 11 类图单测 + Fuzz + `BenchmarkMermaid_*` 微秒红线 + 5 端编译 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 6 类图 × 4 主题 × 4× 矢量放大 `@2x` 人工审验 | — |

---

## 1. 背景、核心目标与 Non-Goals

### 为什么必须自研纯 Go 原生引擎？
1. **已核查 MyGo**：无内置 Mermaid 渲染器，仅在 `ui/markdown` 留出 `"mermaid"` 回调钩子。
2. **五端单二进制硬约束**：Windows / macOS / Linux / Android / iOS 五端发布，不能拖入 Electron/WebView，也不应引入 5 端 Rust/CGO FFI 工具链。
3. **压倒性性能与美学优势**：纯 Go 解析布局（`10–80 µs`）+ 内容哈希 LRU（`<50 ns`）+ GPU `ui.Painter` 矢量直绘，零 JS/DOM/SVG 解析，天然直连 AsterLab 5 套主题 Token。

### 核心目标（In-Scope）
1. 冷布局 `10–80 µs`、缓存热命中 `<50 ns`、50 图重文档 120fps 顺滑滚动。
2. 出版级科研矢量美学（平滑三次贝塞尔连线、精准贴边箭头、纸面镂空边标签、可选淡点阵底纹、换主题 0ms 零重算变色）。
3. 兼容标准 ```` ```mermaid ```` 围栏，Phase 1 落齐 6 类科研最高频图，Phase 2 补齐其余 5 类。
4. 节点悬停路径高亮、点击进无极矢量灯箱（1×–6× 零锯齿）、支持导出高清 PNG / 纯矢量 SVG。

### 明确不做（Non-Goals）
- 严禁执行 Mermaid `click ... call jsFunc()` 与 `<script>` / HTML 注入（与 Pele 安全模型对齐）。
- 不支持过时 `%%{init}%%` 复杂 JS 钩子；未支持冷门图类诚实降级为源码 + 单行提示，绝不白屏。

---

## 2. 外环：面包板业务流 + 权威 8 列语法标准记录表

### 2.1 六步业务回路
1. **入口触点**：手敲 ```` ```mermaid ```` 围栏、`/mermaid` 插入模板、右键 `插入 ▸ Mermaid 图`、或 AsterNous 生成。
2. **前置防呆**：未闭合围栏保持源码不吞正文；超安全上限（>400 节点）或冷门图类诚实降级为源码 + 单行提示。
3. **过程反馈**：微秒级同步出图无闪烁；源码态实时提示语法错误行号；悬停节点高亮相邻出入边。
4. **终态收敛**：光标离开围栏即折叠成原生矢量 `editor.Block`；放大进无极灯箱；复制/导出给右上角纸面轻提示。
5. **ERP 恢复**：局部语法错误顶部展示精确行号与一键「定位出错行」，绝不清空用户源码。
6. **跨表面同步**：编辑态、Run 态、AsterNous 聊天、PDF/HTML 导出全部消费 `AsterCore/mermaid` 同一 `SceneGraph`。

### 2.2 标准语法记录表（8 列规范）
| 语法写法 | 触发与容错 | 编辑态（光标在围栏内） | 渲染态（光标离场） | Enter / Tab / Backspace | 右键专属项 | 边界与转义规则 | 回归用例 ID |
|---|---|---|---|---|---|---|---|
| ```` ```mermaid ````<br>`flowchart LR`<br>`  A --> B`<br>```` ``` ```` | 手敲围栏 / `/mermaid`；容错 `%%` 注释、中文节点名与引号标签 | 展开原始代码块，关键字语法着色 + 错行行尾诊断 | 原生 GPU 矢量图 `editor.Block`；悬停右上角淡入 3 微图标（`放大 / 复制 / 源码`） | 渲染态下方按 `↑` / 上方按 `↓` / 拖选跨块展开源码（与科学块/图片一致） | 顶部栏：`复制 PNG` `复制 SVG` `放大` `编辑源码`<br>下方：`复制源码`、`转为图片附件`、`删除图块` | 忽略一切 JS 回调与非法 URL scheme；单图上限 `MaxNodes=400 / MaxEdges=1200 / MaxDepth=16` | `TestMermaid_*` |

### 2.3 11 类图分阶段矩阵
- **Phase 1（科研高频 6 类）**：`flowchart`/`graph`（TD/LR/BT/RL + `subgraph` + 全节点形状/箭头）、`sequenceDiagram`（参与者/实虚箭头/`note`/`alt`/`opt`/`loop`/`rect`/激活条）、`stateDiagram`/`stateDiagram-v2`、`gantt`（`section`/`done`/`active`/`crit`/`milestone`/`after`）、`pie`、`mindmap`。
- **Phase 2（进阶 5 类）**：`classDiagram`、`erDiagram`、`timeline`、`xychart-beta`、`quadrantChart`。

---

## 3. 中环（内核）：纯无头 Go 接口、布局与性能/安全预算

### 3.1 Go 接口契约（`AsterCore/mermaid`，零 GUI 依赖）
```go
package mermaid

// TextMeasurer 允许 GUI 注入真实字体度量，无头/CLI/单测自动使用校准的东亚/拉丁字宽表
type TextMeasurer func(text string, fontSize float32, bold bool) (w, h float32)

type LayoutOptions struct {
    MaxWidth float32      // 容器最大宽度，0 表示自然宽
    Measure  TextMeasurer // nil 时回退 CalibratedTextMeasure（东亚宽字符 1.0em，防中文截断）
    MaxNodes int          // 默认 400
    MaxEdges int          // 默认 1200
}

type ColorRole uint8
const (
    RoleSurface ColorRole = iota
    RoleCanvas
    RoleSubgraphFill
    RoleBorder
    RoleEdge
    RolePrimary
    RoleText
    RoleTextMuted
    RolePrimaryText
)

type SceneGraph struct {
    Kind        DiagramKind
    Width       float32
    Height      float32
    Primitives  []Primitive      // 不可变纯几何图元（Rect/Polygon/Stadium/Cylinder/Circle/Bezier/Polyline/Text/Group）
    NodeBounds  []NodeHitBox     // 供 GUI 悬停路径高亮
    EdgeLinks   []EdgeAdjacency  // 节点 -> 相连边索引
    Diagnostics []Diagnostic     // 行号 + 中文说明，永不 panic
}

// Engine 并发安全，内置 FNV-1a 内容哈希 256-LRU 缓存（热命中 < 50 ns, 0 alloc）
type Engine struct { /* ... */ }
func (e *Engine) Compile(src string, opt LayoutOptions) (*SceneGraph, error)
func (sg *SceneGraph) ToSVG(pal Palette) string
```

### 3.2 性能与资源红线（CI Benchmark 门禁）
| Benchmark 用例名 | 目标红线 | 对比 Pele (Electron) | 对比 Mermaid.js |
|---|---|---|---|
| `BenchmarkMermaid_Flowchart10_Cold` | `< 35 µs` | ~0.1 ms + 2–8 ms DOM | 8–25 ms（快 500–1000×） |
| `BenchmarkMermaid_Flowchart50_Subgraph_Cold` | `< 180 µs` | ~0.3 ms + 5–15 ms DOM | 40–120 ms |
| `BenchmarkMermaid_CacheHit` | `< 50 ns` (0 alloc) | DOM 保持 | 重排抖动 |
| `BenchmarkMermaid_Sequence20_Cold` | `< 25 µs` | ~0.1 ms + DOM | 10–30 ms |
| 二进制体积增量 | `< 180 KB` | 230 KB JS + Electron | 1.6 MB gzip JS |

---

## 4. 中环（前端七维契约 — 含剪贴板与稳定 Key 审计）

1. **视觉与美学（Craft `beautiful-mermaid` × AsterLab）**：
   - `SceneGraph` 存 `ColorRole` 语义角色，切换 `默认 / 暖纸 / 深色 / OLED 纯黑` **0ms 零重算布局**直接换调色板重画；
   - 1.5px 抗锯齿三次贝塞尔连线 + 8×6px 精准贴边箭头 + 连线标签纸面镂空底色 + 可选 16px 极淡点阵底纹。
2. **稳定 `editor.Block.Key`**：与表格一致，按 `(stableOrdinal, dark)` 绑定响应式 Signal，避免滚动/编辑闪烁。
3. **PNG / SVG 复制与导出诚实降级（代码审计发现）**：
   - 实查 `mygo/ui/services.go`：`c.WriteClipboard(text)` 写纯文本，二进制图片需经 `transfer.Data` 写入系统剪贴板；
   - **明确契约**：`复制 SVG` 直接调用 `c.WriteClipboard(sg.ToSVG(pal))` 100% 五端可用；`复制 PNG` 在支持图像剪贴板的桌面平台将 `@2x` 离屏光栅 PNG 写入剪贴板，若当前平台不支持图像剪贴板则**诚实自动导出至 `./assets/mermaid-<hash>.png` 并弹轻提示**，绝不静默失败！
4. **交互与灯箱**：悬停节点微亮相连边并轻降无关元素透明度；点击「放大」复用矢量灯箱支持 1×–6× 无极缩放平移（零锯齿）+ `Esc` 焦点归位。
5. **横向兄弟块清扫清单**：
   - ` ```asterlab ` 科学块（`live_markdown.go:1159`）：展开/折叠与 `BottomPadding` 行为 100% 对齐；
   - 图片嵌入与灯箱（`embed_card.go`, `shell/gallery*.go`）：复用统一灯箱缩放与 `Esc` 退栈；
   - `AsterNous/ui` 聊天渲染：直接挂载 `AsterCore/vizui/mermaidview`，聊天与笔记 100% 同源。

---

## 5. 分阶段交付里程碑
- **Phase 1**：`AsterCore/mermaid` 核心引擎（6 类高频图 + Sugiyama/Timeline/Tree + `SceneGraph` + LRU + SVG）+ `AsterCore/vizui/mermaidview` GPU 矢量渲染 + `asterdoc` 单缓冲接入 + 矢量灯箱 + `BenchmarkMermaid_*` 门禁。
- **Phase 2**：进阶 5 类图（`class`/`er`/`timeline`/`xychart`/`quadrant`）+ `classDef` 暗色对比度自适应 + PDF 矢量导出对接 + `AsterNous` 聊天接入。

---

## 6. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`go test -race ./mermaid/... ./vizui/mermaidview/...`（11 类图 + 中文度量 + Fuzz 零 panic）。
- [ ] **L1**：`go test -bench=BenchmarkMermaid_ ./mermaid/...` 全部压在微秒/纳秒红线内。
- [ ] **L1**：5 端编译通过（Win/Mac/Linux/Android/iOS）+ `check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2**：6 类图 × 4 主题 × 402px 移动端 × 4× 矢量放大 `@2x` 截图逐张人工审验。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 审计发现 / 真机现象 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 立项深审 | 若直接放 `AsterCore/vizui` 会污染无头 CLI/后端引入 MyGo 依赖；且纯文本剪贴板需为 PNG 备好降级 | 需按四仓依赖红线拆成 `AsterCore/mermaid`（纯 stdlib）+ `AsterCore/vizui/mermaidview` | 对齐科学块、图片灯箱与 `AsterNous/ui` | 待落 `TestMermaid_*` + `BenchmarkMermaid_*` | 已写入头部模块拆分 & §3.1 & §4 |
