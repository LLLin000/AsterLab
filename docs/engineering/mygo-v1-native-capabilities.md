# MyGo 1.0 原生能力盘点与三层 UI 边界

> 状态：现行工程参考（基于 `github.com/egoist/mygo@v1.0.0-beta.4`，2026-12-07 盘点）

## 1. 核心原则（Anti-Reinvention Rule）

在 AsterLab（`prototypes/mygo-run`）与 AsterUI（`github.com/LLLin000/asterui`）中新增或重构任何交互控件、可视化图表、编辑器、移动端原语或跨平台基础设施之前，**必须先核对本清单**：

1. **MyGo 1.0 原生已完备的能力**：直接复用其状态机、手势、无障碍语义与 GPU 渲染内核，仅在 AsterUI / AsterLab 侧做 **90/10 极简纸面主题薄封装** 或科学领域语义扩展，禁止另起炉灶重造底层几何/状态机。
2. **UI 硬约束衔接**：所有新封装仍须严格遵守 [`docs/product/design-system.md`](../product/design-system.md) 的唯一 Token 源、4px 栅格、四档圆角与 `check_ui_hygiene.py` 门禁，以及 [`AGENTS.md`](../../AGENTS.md) 中的 AsterML v2 模块组合铁律。

---

## 2. 六大原生能力矩阵（禁止重复造轮子）

### 2.1 科学可视化与 GPU 图形渲染

| 包 / 原语 | 已原生提供的核心能力 | 对 AsterLab / AsterViz 的直接价值 |
|---|---|---|
| `ui/chart` | Headless 图表内核（类 Swift Charts / visx）：<br>• **比例尺**：`NewLinear`、`NewLog`（自定义底数与幂次刻度）、`NewSymLog`（支持 0 与负值）、`NewBand`、`NewTime`、`AnimateLinear`（轴域变化平滑过渡）。<br>• **图元与曲线**：`Plot`（四侧轴自适应布局）、`Rect` / `RectStyle`、`Point`、`RuleX` / `RuleY`、`Anchor`、`Line` / `Area`（支持 `NaN` 断点、`CurveLinear` / `CurveMonotone` / `CurveStep*`）、`Pie` / `Sector`、`Stack`、`Select` / `SliceAt` / `Nearest`。 | `AV-08` 数据表柱图/散点/均值/热图、`AV-09` 时间轴、剂量-反应对数曲线直接复用，不再自建坐标系、刻度取整与柱形过渡。 |
| `ui/shader` | Go 语法片段与滤镜着色器，统一编译至 Metal / D3D11 / OpenGL / WebGL 2 / CPU 软渲染：<br>• `DrawInstances`：单次 GPU instanced draw 最多绘制 **65,536 个四边形**（每实例最多 16 个 float）。<br>• 后处理：`ColorEffect`、`DistortionEffect`、`LayerEffect`。 | 384/1536 孔板高密度热图、大规模节点画布、显微镜伪彩 LUT 映射与高性能局部滤镜。 |
| `plugins/render` | Go 原生无头渲染（类似 Remotion）：将任意 `ui` 视图按帧 GPU/硬件编码为 **MP4 / MOV / WebM / 透明通道 PNG**，支持多核并行、静止帧去重、相机快门级 `MotionBlur`、`Interpolate` / `Spring` / `Sequence` 与音轨混音。 | AsterViz 动画导出、论文高清静帧、实验流程演示视频原生出片，无需浏览器或外挂 FFmpeg 脚本。 |

### 2.2 富文本、流式 Markdown 与代码 / Diff 编辑器

| 包 / 原语 | 已原生提供的核心能力 | 对 AsterLab 的直接价值 |
|---|---|---|
| `ui/richtext` | 基于虚拟化 `ui.List` 的富文本编辑器（10 万段落仅重排当前段）：标题、列表、任务框、嵌套引用、表格、链接、**任意 App `ui` 元素作为独立 Block 嵌入**；稳定 `ParagraphStyle.ID` 跟随编辑与 Undo/Redo；响应式 `Formatting()`；JSON / Markdown / HTML / RTF 双向编解码。 | Notebook 富文本笔记、实验记录混排与文档级结构化编辑。 |
| `ui/markdown` | 专为 LLM 流式输出设计的 Markdown：`markdown.Stream(src, done, &opts)` 增量解析尾部块，半闭合语法（`**bold`、`$$math$$`、未闭合代码块/表格）平滑预渲染；`Reveal` 按词/句/行淡入；跨块统一选区与 `Copy as Markdown`；数学公式、GitHub Alerts、脚注、`Resolve` / `CodeLink` / `Preview`。 | AI 助手 / Agent 流式对话气泡、Protocol 只读渲染与 `@` 引用预览。 |
| `ui/editor` | Zed 风格百万行虚拟化代码编辑器 + `editor.DiffView`（分栏/统一 Diff、词级高亮、折叠未改行、Hunk 操作、Patch 解析与格式化）。 | AsterML / YAML 源码查看、Protocol 版本 Diff 审阅、实验变更对比。 |

### 2.3 高工艺桌面交互控件

| 原生 API | 原生内置细节 | 可简化的现有/规划自造件 |
|---|---|---|
| `Element.Scrub` + `ui.NumberInput` / `ui.DecimalInput` | 标签拖数：`Shift` 10×、`Alt` 0.1×、越窗口边缘拖动、触屏轴锁定、`OnScrubEnd(from, to)` 合并单次撤销。 | `asterui/craft.ScrubNumber` 可收敛为基于 `Element.Scrub` 的主题薄封装。 |
| `Element.PopoverMenu` / `Element.ContextMenu` + `c.SetMenuPresentation(ui.PopoverMenus)` | 窗内自绘菜单原生内置：子菜单**安全三角区**、按下-拖动-松开触发、`Submenu` / `Danger` / `Trailing` / `Subtitle` / `Icon` / `Checked` / `Radio` / `Content` / `EditItems`、边缘翻转、键盘首字检索、`Style` / `ItemStyle` / `SeparatorStyle`。 | `asterui/craft.ContextMenu` 可逐步迁移为原生 `PopoverMenu` 主题封装，去除自维护状态机。 |
| `ui.PreviewCard` / `ui.PreviewCardBase` | 0.6s 开启 / 0.3s 关闭延迟、触发器到卡片的跨间隙安全三角区、嵌套预览卡、触屏自动抑制。 | 文献引用、试剂/样本、链接悬停预览卡直接使用。 |
| `ui/command` (`command.Palette`) | 原生 `Cmd+K` 命令面板：CJK/Unicode 子序列模糊打分、虚拟列表、键盘导航与无障碍 ComboBox 语义。 | 全局命令面板直接使用，不重造模糊匹配与虚拟滚动列表。 |
| `ui.Table` / `ui.OutlineTable` / `ui.Tree` / `ui.Split` / `ui.Sidebar` / `ui.FindBar` | `ui.Table` 支持行虚拟化 + `VirtualColumns()` 列虚拟化、`Frozen` 冻结列、`RowHeader`、列宽拖拽/双击自适应/换序/`TableLayout` 持久化、多列 `SortBy`、`HeaderMenu` / `CellMenu`；`Element.Drag` / `OnDrop` / `Reorder` 原生拖拽重排。 | 大规模实验读数表、树形目录树、分栏布局与 `Cmd+F` 查找条直接复用。 |

### 2.4 动效、材质、加载器与异步数据流

* **Retained 动效引擎**：`ui.Animate(&ui.Transition{...})` 与 `ui.NewTimeline` 在引擎层推进动画，不重跑 Go 视图绑定，且自动响应系统 Reduce Motion。
* **`plugins/glass`**：跨平台 GPU 着色器实现的 Liquid Glass、`glass.NewGroup` 融合面板与 `ScrollEdge` 滚动边缘模糊。
* **`plugins/loading`**：内置 **29 款** `loading.dev` 原生动画（`Arc`、`Orbit`、`Ring`、`Wave`、`Blocks` 等），不可见时自动停帧。
* **异步与状态边界**：`ui.NewAsync`、`ui.Loading`、`ui.Errored`、`ui.NewStore`（自动取消竞态异步请求与统一错误边界）。

### 2.5 跨平台桌面 / 移动端底座与官方插件

* **文档生命周期（`mygo.NewDocuments`）**：原子写盘（Windows 使用 `ReplaceFileW` 防半写损坏）、自动保存、崩溃恢复副本、外部修改冲突检测、最近文档列表。
* **本地数据库（`plugins/sqlite`）**：零 CGO 预编译原生 SQLite（macOS / Windows / Linux / iOS / Android 全通）。
* **移动端原生栈与硬件**：
  * `ui/mobile`：`Sheet`（多档 detent + 手势拖走）、`Drawer`、`ActionSheet`、`SwipeRow`、`PageView`、`Zoomable`、`Wheel`、`DatePicker` / `TimePicker`。
  * `mygo.NewTabs` + `ui.Router{SystemStack: true}` + `Element.PullToRefresh` + `mygo.Haptics` / `mygo.Share`。
  * 官方硬件插件：`plugins/camera`（AVCaptureSession / CameraX 实时预览 + 拍照 + **原生二维码/条码扫描**）、`plugins/imagepicker`、`plugins/permissionflow`、`plugins/biometrics`、`plugins/push`、`plugins/preferences`。
* **更新、终端与本地化**：`plugins/updater`（Sparkle 风格纯原生更新窗）、`plugins/terminal`（基于 `libghostty-vt` 的零 CGO 终端控件）、`transfer`（多 MIME + 懒序列化 + 敏感剪贴板隐藏）、`mygo.WatchFiles`、`i18n`（ICU 复数 + CLDR 数字/日期）。

### 2.6 调试、测试、E2E 自动化与 WebAssembly

* **内置开发者检查器（`F12`）**：元素树、实时改写 Go 样式并一键 `Copy as Go`、点击 `file:line` 跳转编辑器、强制 `:hover/:active/:focus`、Flex/Grid 布局叠加层、性能与 Issues 面板（正式版通过 `-tags mygo_noinspector` 剥离）。
* **单测与视觉回归**：`ui.NewTester`（虚拟时钟 `tt.Advance`、帧预算 `tt.Stats()`、未追踪读取审计 `tt.Untracked()`）+ `ui/golden` + `mygo vet`。
* **跨端 E2E 自动化（`plugins/automation`）**：通过 Unix Socket / TCP 从外部驱动已构建 App（桌面 + iOS 模拟器 + Android adb）：读取无障碍节点树、按 `Key`/ID 触发动作、发送键鼠/触控输入、PNG 截图与 `idle` 等待。Windows Gate 与移动端 E2E 验收优先采用此协议。
* **零改动编译 WebAssembly（`mygo build -platform web`）**：纯 `ui` 应用可直接输出静态 WebGL 2 网站，可直接用于发布 `LLLin000/asterui` 的在线交互式 Gallery。

---

## 3. 三层工程边界（MyGo 1.0 vs AsterUI vs AsterLab / AsterViz）

| 层级 | 核心定位 | 负责内容 | 禁止越界事项 |
|---|---|---|---|
| **MyGo 1.0 原生层** | 渲染引擎、无障碍/输入法、底层交互状态机、系统插件 | `ui/chart`、`ui/shader`、`ui/richtext`、`ui/markdown`、`ui/editor`、`ui/command`、`ui.Table` / `OutlineTable`、`Element.Scrub`、`PopoverMenu`、`PreviewCard`、`ui/mobile`、`plugins/*` | 不承载 AsterLab 90/10 纸面设计语言 |
| **AsterUI (`github.com/LLLin000/asterui`)** | 开源极简设计系统与高工艺通用组件库 | 90/10 单色纸面 Token、4px 栅格、四档圆角、Oklab 4 档动效语义、`IconBox` + 全套 Lucide 图标、纸面工艺容器（`Elevated` / `TopLit` / `Recessed` / `SectionCard` / `Keycap` / `FilterBar` / `SidePeek`），以及**给 MyGo 原生控件统一换肤的薄封装** | 不重造菜单安全三角、拖数手势、命令面板模糊搜索、虚拟表格、富文本排版引擎 |
| **AsterLab / AsterViz** | 科学实验领域引擎与科研工作台 | `AsterML` 文档模型、`SciGraph` / `SciMath` 统计、BioArt 4 层动态 SVG 零件、`Plate` 孔板、`LabSticker`、`WorkflowNode`、Darkroom 暗房灯箱、Run / Design / Notebook 业务壳 | 不在业务包内手写通用图表坐标轴、通用 Diff 视图、通用流式 Markdown、通用扫码相机 |

---

## 4. 三步推进节奏（由主控统一调度）

1. **阶段一 — 收官 `chore/mygo-v1-migration` 全量迁移 `[已完成]`**：
   * `[x]` 迁移完 `internal/*` 与根包 `.`，清零所有 `onevra` 依赖；
   * `[x]` 扩展 `scripts/ci/check_ui_hygiene.py` 门禁，跑通 `go vet` / `go test` / `mygo vet` 与真实渲染截图核验。
2. **阶段二 — 升级开源 `LLLin000/asterui`（AsterUI 减脂 + 皮肤预设 + Web Demo） `[已完成]`**：
   * `[x]` 将 `ScrubNumber`、`ContextMenu`、`PreviewCard` 等收敛为基于 MyGo 1.0 原生 `Element.Scrub` / `PopoverMenu` / `ui.PreviewCard` 的轻量主题层；
   * `[x]` 补齐面向 `ui/chart`、`ui/command`、`ui/editor.DiffView`、`ui/markdown.Stream` 的 90/10 极简纸面主题预设与 Storybook 参考实现；
   * `[x]` 使用 `mygo build -platform web` 为 `LLLin000/asterui`（AsterUI）生成静态 WebAssembly 在线交互 Gallery。
3. **阶段三 — AsterLab / AsterViz 后续需求原生对接 `[进行中]`**：
   * `[x]` 全局快捷命令 → `ui/command` CJK/Unicode 子序列模糊匹配 + `ui.List` 虚拟列表已接入 `internal/shell/command_palette.go`；
   * `[x]` `AV-08` / `AV-09` 图表与时间轴、协议版本对比（`ui/editor.DiffView`）、Agent/`2manuscript` 流式输出（`ui/markdown.Stream`）→ 90/10 纸面参考故事已落地 `internal/storybook/asterviz_gallery.go`；
   * `[x]` `AV-01 ~ AV-11`（含 `ui/chart` 散点/热图/时间轴、`2×2` 因子矩阵、孔板科学数据空间与白名单声明式加载）+ `2manuscript`（`ModeManuscript`「手稿」工作台切换与 `AV-10` 桥接）已落地并验收；后续按需接入 `ui/shader` 大规模热图、`plugins/render` 视频导出、`plugins/camera` 移动端扫码与 `plugins/automation` E2E。
