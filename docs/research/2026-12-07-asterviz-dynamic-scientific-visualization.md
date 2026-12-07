# AsterViz：原生动态科学可视化引擎架构提案与 V0.1/V0.2 验证

- **状态**: 研究笔记（原生动态科学可视化架构提案与 V0.1/V0.2 技术验证，尚未进入生产 `internal/asterdoc`）
- **日期**: 2026-12-07
- **关联资产**: `prototypes/mygo-run/internal/storybook/asterviz_gallery.go` · `prototypes/mygo-run/internal/storybook/asterviz_gallery_test.go` · `prototypes/mygo-run/go.mod` · [Scientific Manuscript：交互式科学手稿表现层架构提案](2026-12-07-scientific-manuscript-presentation.md)

---

## 1. 四层产品视觉演进定位

将 AsterLab 的文档与视觉表达能力划分为四个递进层次：

1. **01 · Scientific Notebook**：静态文字与实验记录。
2. **02 · Scientific Manuscript**（当前 P0.2 原型）：自适应科学图文排版与语义编排（`Sequence / Parallel / Association / Alignment`）。
3. **03 · Reactive Scientific Document**：科学对象之间的实时关系联动（`Hover / Focus / Inspect` + `Context Lens`）。
4. **04 · Generative Scientific Visualization（`AsterViz`）**：**按实验内容与科学引擎状态动态构造可交互科学图形**（可拖动液面、体积转移流线、实时稀释/剂量-效应曲线），而不局限于静态 SVG 或固定预制控件。

---

## 2. 本地 `github.com/egoist/mygo v0.10.0` 原生能力实测审计

经 `go.mod` 与 `go doc` 实测确认，**AsterLab 当前锁定的 `mygo v0.10.0` 已全部原生具备动态科学可视化所需的核心能力，无需引入 WebView 或额外第三方图形库**（**实现现状**）：

| 技术层 | 本地 `mygo v0.10.0` 实测 API | 在 `AsterViz` 中的用途 |
|---|---|---|
| **矢量绘制与路径裁剪** | `ui.Painter`（`FillPath`、`StrokePath`、`FillPathGradient`、`ClipPath`、`Transform`）、`ui.LinearGradient{Oklab: true}` | 手绘移液器、容量瓶、培养皿、弯月面与浓度色深渐变，零外部 SVG 依赖 |
| **路径构造、裁剪与命中** | `ui.Path`（`MoveTo`/`LineTo`/`QuadTo`/`CubeTo`/`Trim(from, to)`/`Contains(x, y)`） | 液体转移流线进度裁剪（`Trim`）；瓶身/液面/孔位独立命中检测（`Contains`） |
| **GPU 分层纹理缓存** | `ui.Canvas`（`NewCanvas`、`Draw`、`Bitmap`） | 缓存不变的刻度线、坐标轴与背景网格，拖动时仅重绘动态液面 |
| **原生图形语法图表** | `github.com/egoist/mygo/ui/chart`（`Linear`/`Log`/`SymLog`/`Band`/`Time` 比例尺、`Plot`、`Area`、`Line`、`Rect`、`Point`、`RuleY`、`Select`） | 实时稀释曲线、对数剂量-效应曲线、时间序列与对齐图版 |
| **GPU 着色器** | `github.com/egoist/mygo/ui/shader`（Go/Kage 方言 `Compile` + `DrawInstances`） | 后续用于液体混合扩散场、热力梯度、显微多通道融合 |
| **交互与帧调度** | `Element.HitTest`、`Element.Dragged`、`Painter.AnimationFrame`、`Painter.Visible`、`ui.Motion` | 直接拖动液面调参、可见区域按需绘制、静止时零空转 |

---

## 3. 架构原则与外部参考吸收

1. **借鉴架构思想而非引入 JS 运行时**（**外部依据**）：
   - **Vega**：声明式图形语法 + Reactive Dataflow / Signals；
   - **D3.js**：Data Join 与稳定科学对象身份过渡；
   - **Rive**：交互状态机与平滑过渡；
   - **Observable Plot**：图层、分面与共享坐标（直接对应 P0.2 的 `Aligned Scientific Panels`）。
2. **图形语法而非实验专用组件库**：
   - 严禁演化为 `BiofilmWidget` / `CCK8Widget` / `WesternBlotWidget` 的无底洞；只提供通用底层原语（`Rect / Circle / Path / Line / Text / Image / Arc / Group`）与 `Bind / Repeat / Layout / Event / Motion / Reference` 通用属性。
3. **受约束的声明式图版（零任意代码执行）**：
   - 未来 Agent 仅生成受约束的 `AsterViz` 场景描述（`bind` 引用 `SciGraph` / `scimath` 实体），所有科学计算、量纲换算与校验仍由科学引擎负责，图形层不执行任意代码、不直接读写文件或网络。
4. **核心美术与部件化原则（BioArt 分层动态 SVG 部件，不手写简陋几何图形）**：
   - 不靠手写粗糙矩形/折线从零画仪器，而是将仓库现有的 BioRender / NIH-BioArt 风格 `internal/uikit/labsticker/assets/*.svg` 拆解为 **4 层动态部件**：
     1. **`Back SVG`**：磨砂玻璃底壳与体积阴影；
     2. **`Inner ClipPath`**：60fps 原生 `ui.Painter` 动态液面、双层溶液、3D 弯月面与浓度色深变化；
     3. **`Front SVG`**：玻璃高光反射、刻度线、旋盖与条纹前景（叠加在液面之上）；
     4. **`HitMask`**：与内壁轮廓同源的 `ui.Path.Contains` 精确非矩形命中区域。
   - 按需补充同风格 SVG（如 `18_micropipette_p100.svg`）；科学溶液使用具名 BioArt 试剂色板（清澈 PBS 冰蓝、母液深蓝、DMEM 玫瑰红、LB 琥珀金），严禁用炭黑 `tok.Accent` 填充液体。

---

## 4. 关键科学安全红线与性能基线

> [!IMPORTANT]
> **预览态与实验事实严格隔离**：
> 在图形中拖动液面、滑块或控制点时，**默认仅进入临时预览态（`Preview`）**；只有经过 `scimath` 量纲与合理性校验，并由研究者显式点击「应用到方案」确认后，才允许通过统一命令回调写回实验计划。**绝不允许因误拖示意图而静默修改已保存的实验计划或实测记录。**

- **性能目标（`待验证`）**：60 FPS（单帧预算 ≤ 16.7 ms）、可见区域按需绘制（`Painter.Visible`）、静止时停止动画、参数更新不触发全篇文档重排。
- **跨平台一致性（`待验证`）**：Windows / macOS / 移动端真机渲染一致性需在对应平台实测，不以单一平台框架能力代替真机验收。

---

## 5. V0.1–V0.8 渐进路线与未来包边界

先在 `internal/storybook` 用原生 MyGo 验证视觉上限，再反向抽象最小声明式 Schema，不提前铺开空壳包：

| 阶段 | 原型主题 | 核心验证内容 |
|---|---|---|
| **V0.1（本次已建）** | 动态移液器与液体容器 | `Painter` + `Path` + `ClipPath` + `Path.Contains` 命中 + 垂直拖动调参 |
| **V0.2（本次已建）** | 响应式 PBS 配液模拟 | `C₁V₁=C₂V₂` 联动、`Path.Trim` 转移流线、`ui/chart` 实时稀释曲线、预览态/应用守门 |
| **V0.3** | 多图层动态孔板 | 命中检测、框选与跨视图 `Focus` 联动 |
| **V0.4** | 交互式统计图版 | 共享坐标、`ui/chart` 数据增删与过渡 |
| **V0.5** | 实验时间轴 | 时间播放、进度与计划/实际偏差 |
| **V0.6** | 声明式场景加载器 | 不改 Go 代码加载受约束场景描述 |
| **V0.7** | Agent 动态生成图版 | Schema 校验、安全白名单与 `SciGraph` 绑定 |
| **V0.8** | Scientific Manuscript 集成 | 嵌入连续手稿、状态共享与移动端适配 |

未来成熟后收口为独立子系统 `internal/asterviz/`（`schema / scene / binding / geometry / layout / interaction / motion / renderer / primitives / validation / export`），与 `internal/asterdoc` 解耦。
