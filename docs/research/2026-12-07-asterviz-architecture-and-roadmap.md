# AsterLab 五大系统与 AsterViz 视觉引擎统一架构及实施路线图

- **状态**: 架构提案与 `AV-01 ~ AV-05`（Calculator 垂直切片）核心引擎已落地（`internal/asterviz` + `internal/uikit/labsticker/anchors.go` 已通过验证，后续按 `AV-06 ~ AV-11` 推进并接入生产 `internal/asterdoc`）
- **日期**: 2026-12-07
- **关联资产**: `prototypes/mygo-run/internal/asterdoc/registry.go` · `prototypes/mygo-run/internal/uikit/labsticker/dynamic_parts.go` · `prototypes/mygo-run/internal/theme/motion.go` · [Scientific Manuscript：交互式科学手稿表现层架构提案](2026-12-07-scientific-manuscript-presentation.md) · [AsterViz：原生动态科学可视化引擎架构提案与 V0.1/V0.2 验证](2026-12-07-asterviz-dynamic-scientific-visualization.md)

---

## 1. 五大核心系统定位（AsterViz 下沉为共享视觉引擎）

**核心定位转变**：AsterViz **不是需要用户单独学习的新画图工具**，而是 AsterLab 所有科学组件共享的底层视觉表达引擎。人类照常写实验计划、添加通用组件、填写科学参数，组件自动生成高信息密度、可交互的科学图版；Agent 在预设投影之外，可按需利用同一套视觉原语自由组合新场景。

| 系统 | 职责 | 严禁越界 |
|---|---|---|
| **AsterML v2** | 科学文档语言，定义实验结构与内容 | 不存储临时渲染状态 |
| **SciGraph** | 科学关系引擎（`ExactObjectRef` / `SampleLineage` / `SharedCondition` / `CalcDependency`） | 不凭同组传播异常剔除 |
| **SciMath** | 科学计算与量纲校验引擎（唯一权威数值来源） | 动画插值不得反向改写权威值 |
| **AsterViz** | **底层科学视觉表达引擎**（场景图、BioArt 资产、构图语法、响应绑定、动效、直接操作） | 不发明科学数据，不绕过提交命令 |
| **Manuscript** | 科学文档排版与编辑（连续手稿、阅读态/操作态/工作台三投影） | 不新增实验专用模块 |

---

## 2. 科学组件高信息密度升级矩阵（同源数据 · 三态投影）

所有组件共享同一份 AsterML 科学数据，按内容自动决定视觉复杂度（**简单公式不强行画大图，绝不重做成臃肿大卡片**），并支持切换表达形态：

| 现有组件 | 简洁表达（`Micro`） | 丰富表达（`Body`） | 完整操作（`Operate`） |
|---|---|---|---|
| **Calculator** | 行内计算结果 | 主体式响应式配液图版（`TransferProjection`） | 完整计算器与多步换算 |
| **Group Table** | 分组色标胶囊 | `2 × 2` 条件矩阵 + 顶排条件图标 + 独立 `n` | 实验设计与独立实验单位编辑器 |
| **Plate** | 微型孔板点阵 | 单维多层科学数据空间（分组 / 样本 / 单位 / 读数 / 质控切换） | 孔位分配与批量编辑器 |
| **Data Table** | 精确数值 | 内联独立样本散点 + `Mean ± SD` + 异常态 + 热图 | 数据导入、身份匹配与清洗工作台 |
| **Timer** | 行内倒计时 | `Planned / Actual / Forecast` 同轴动态时间轴 | 调度编辑与依赖传播视图 |
| **Figure** | 缩略图角标 | 共享坐标对比图列 / ROI 局部放大场景 | 图像浏览与孔位/样本关联工具 |
| **Sample** | 行内样品引用 | 样品空间分布与 1 跳血缘卡 | 样品与冻存谱系管理 |

---

## 3. Art Direction 视觉工艺与科学精度红线

整合自 `asterviz-art-direction` 视觉指导方案（**产品候选**）：

1. **初期只把 `Scientific Editorial` 做到出版级**：
   - **角色权重驱动构图**（`primary / secondary / supporting / context`）：目标产物/当前焦点放大为视觉主角（`1.25–1.7×` 辅助对象），取消对称均分与多余矩形外框；
   - **关系就地标注**：转移体积标在路径弧线上，补液量与总体积直接贴在目标液面与注入箭头旁，结果数值坐落于主对象下方，**砍掉重复的 KPI 结果卡片**；
   - **低饱和出版物钢蓝色板**：开发克制的出版物钢蓝（`#477EA8` 系柔和灰蓝玻璃）与暖纸面，不与深色模式和语义分组色冲突；不直接反相白色 SVG。
2. **四层 BioArt 动态资产与标准锚点**：
   - 在现有 [dynamic_parts.go](../../prototypes/mygo-run/internal/uikit/labsticker/dynamic_parts.go)（`Back SVG + ClipPath + Front SVG + HitMask`）基础上，补齐标准化局部锚点（`mouth` / `surface` / `bottom` / `right_wall` / `tip` / `well:<id>`），所有锚点经过同一 `局部 → 世界 → 视口` 变换。
3. **三档精度声明红线**：
   - `Illustrative`（关系示意，不画伪精确刻度）、`Proportional`（明确比例与范围）、`Calibrated`（经过验证的容器几何标定）。
   - 例如：`65 µL` 相对于 `15 mL` 仅占 `0.43%`，不得画成半管；固定 `500 mL` 总体积只改母液取用量时，工作液总液位**必须保持不动**，仅更新组成比例与浓度编码。
4. **事件驱动动效与安全事务状态机**：
   - 拖动跟手 0 延迟（直接操作优先）；预设/重置做 `150–250 ms` 过渡，松手轻微阻尼余波后**静止 0 重绘**；严格支持 `ReduceMotion`（保留颜色/描边/文字状态，关闭路径/余波动画）；
   - 安全状态机：`Idle → Preview → Validating → Committing → Committed`（失败进 `Error` 并保留草稿，`Cancel` 归位，未确认前绝不篡改已保存计划或实测记录）；所有拖动参数均须配备键盘/精确数值输入等价路径。

---

## 4. `ProjectionProvider` 协议与九大可复用视觉原语

为避免业务模块散落调用底层绘图 API，定义统一投影协议（概念接口，零侵入对接现有 [registry.go](../../prototypes/mygo-run/internal/asterdoc/registry.go) 的 `Mode` / `Density` / `Action` 权限）：

```go
type ProjectionProvider interface {
    SupportedModes() []ProjectionMode
    BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error)
}
```

**工程解耦铁律**：`SceneSpec / Visual Grammar / Projection / Reactive Binding` 全部保持**纯 Go 无 UI 框架依赖**，仅最外层 `renderer` 适配 `MyGo` 原生绘制（零 `onevra/components` 依赖），确保后续升级 `MyGo 1.0 Signals` 时迁移成本最小化。

**九大长期可复用科学视觉原语**：`容器` · `转移` · `矩阵` · `时间` · `统计` · `分层` · `放大` · `梯度` · `分布`。

---

## 5. 统一实施路线（`AV-01 ~ AV-11`，垂直切片推进）

统一收口前序路线，不再并行维护多套阶段编号：

| 阶段 | 任务 | 核心交付目标 |
|---|---|---|
| **AV-01** | BioArt 动态资产标准化 | `Anchors`、`PrecisionMode`、低饱和 Editorial 钢蓝色板、`HitMask` 同源变换 |
| **AV-02** | Scene Runtime | 角色布局、锚点连线、标签防碰撞、安全事务状态机（`Preview → Apply`） |
| **AV-03** | Visual Grammar | Editorial 构图、排版、色彩、事件驱动动效与静止 0 重绘调度 |
| **AV-04** | Projection Provider | 组件与 AsterViz 的标准投影协议，不改 AsterML schema |
| **AV-05** | **Calculator 升级（首批垂直切片）** | `Inline / Table / Transfer / Operate` 四态投影与主体式 PBS 配液图版 |
| **AV-06** | Plate 升级 | 分组 / 样本 / 单位 / 读数 / 质控单维切换的科学数据空间 |
| **AV-07** | Group Table 升级 | `2 × 2` 因子矩阵、条件图标聚焦、独立实验单位 `n` 显式呈现 |
| **AV-08** | Data Table 升级 | 内联独立样本散点、`Mean ± SD`、异常值标记与分布预览 |
| **AV-09** | Timer 升级 | `Planned / Actual / Forecast` 三态动态时间轴与串行顺延 |
| **AV-10** | Manuscript 集成 | 嵌入连续手稿、桌面/窄屏/移动端双态同步验证 |
| **AV-11** | Agent 场景生成 | 超出预设投影的受约束声明式自由组合（白名单校验 + 安全回退） |

**垂直切片施工顺序**：
1. 先用 **`AV-05 Calculator`** 垂直打穿 `AV-01 ~ AV-04` 的最小真实内核（在 `internal/storybook` 验证主体式构图、锚点标注、直接拖动 + 精确输入、静止 0 重绘与 `ReduceMotion`）；
2. 再横向逐个点亮 `AV-06 Plate` → `AV-07 Group Table` → `AV-08 Data Table` → `AV-09 Timer` → `AV-10 Manuscript` → `AV-11 Agent`。
