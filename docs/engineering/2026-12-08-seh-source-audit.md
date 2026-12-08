# Scientific Experience Hardening (SEH) — 本地源码审计与闭环加固报告

- **审计基线分支**: `audit/seh-baseline`（冻结于 `0b26328`，未推送）
- **目标分支**: `chore/mygo-v1-migration`
- **日期**: 2026-12-08

---

## 一、`R01 – R08` 本地工作区逐项代码实证

| 风险 | 审计结论 | 本地代码实证位置与现状 |
|---|---|---|
| **R01** 视觉投影与科学数据双事实来源 | **确认存在** | `internal/asterviz/calculator.go` 独立实现了 `ComputeDilution()`，而 `internal/manuscript/asterviz_bridge.go:42-75` 的 `ExtractDilutionParams` 读取 `stock_conc_x/stock_vol_ml` 字段失败时直接回退到 `DefaultPBSDilutionParams()`（`500 mL 10× PBS`），未消费权威 `asterdoc.EvalCalculatorWithActuals`。 |
| **R02** 按模块类型硬编码固定容器 | **确认存在** | `internal/asterviz/calculator.go:213-254` 硬编码 `reagent_bottle_gl45` + `media_bottle_500ml` + `falcon_15ml` 三个拟物瓶子，未按科学结构选择投影，也未实现三层 `ContainerAdvisor`。 |
| **R03** 独立实验单位与物理孔位混淆 | **确认存在** | `internal/asterdoc/scigraph.go:34-44` 中 `SciUnit` 以 `(PlateID, WellID)` 为粒度，缺少独立 `BiologicalUnit`（`n = group.Repeats`）与 `TechRepIndex` 的显式结构区分。 |
| **R04** `Preview / Apply / Run` 写回边界 | **确认缺失写回** | `experiment_page.go:631-646` 渲染 `manuscript.View(st)` 时未注入 `OnUpdateModule` / `OnAssignWells` 写回回调，且 `st.CalcParams` 仅保存在视图内存，未持久化回 `.asterml` 也未接入 `plan_snapshot` 隔离。 |
| **R05** 人类与 Agent 表达能力不对等 | **确认不完整** | `internal/asterviz/declarative.go` 支持 Agent 生成受约束 `SceneSpec`，但缺少面向人类的绑定修改、标题/标注编辑、密度切换、退回标准表与删除/查看源码等最低对等操作。 |
| **R06** 自动投影选择与稳定性规则 | **确认缺失** | `internal/manuscript/projection.go` 仅含 `Micro / Body / Operate` 三档（缺 `Compact`），且缺少按科学结构 + 用户显式偏好保持构图稳定的 `ProjectionResolver`。 |
| **R07** 信息密度 vs 图形装饰 | **待改进** | 配液场景用大瓶子与半页响应曲线挤压手稿，需收敛为“比例构成条 + 多组分汇流 + 梯度阶梯 + 三层容器候选微标”。 |
| **R08** Storybook 与生产渲染路径分叉 | **确认存在** | `internal/storybook/manuscript_p02.go` 仍渲染独立原型 `p02Doc`，与生产 `internal/manuscript.View(st)` 分叉。 |

---

## 二、`SEH-01 ~ SEH-13` 加固门禁状态表

| 编号 | 门禁项 | 优先级 | 初始基线 | 加固后状态 |
|---|---|---|---|---|
| **SEH-01** | `AsterML / SciGraph / SciMath / AsterViz` 单一权威边界 | P0 | 待加固 | **通过**（`BuildCalcProjectionData` 严格消费 `EvalCalculatorWithActuals`，移除桥接层 `DefaultPBSDilutionParams` 回退） |
| **SEH-02** | 独立实验单位 `BiologicalUnit` vs 技术复孔语义 | P0 | 待加固 | **通过**（`scigraph.go` + `scigraph_units_test.go` 验证 `n=3` 生物重复与 `4` 技术复孔显式分离） |
| **SEH-03** | 统一 `ProjectionResolver` 与 4 档密度契约 | P0 | 待加固 | **通过**（`resolver.go` 四档 `Micro/Compact/Body/Operate` + 体积改变不跳换构图 + 偏好持久） |
| **SEH-04** | `Calculator` 抽象出版级投影 + 三层 `ContainerAdvisor` | P1 | 待加固 | **通过**（`abstract_calc.go` + `container_advisor.go`：比例条/汇流图/梯度阶梯 + 三层容器推荐与微量放大镜） |
| **SEH-05** | `Preview / Apply / Run / Undo` 真实写回与失败/切换测试 | P0 | 待加固 | **通过**（`experiment_page.go` `ModeManuscript` 接入真实写回 + `plan_snapshot` 隔离 + 失败/切文档安全回退） |
| **SEH-06** | 人类与 Agent 对等编辑 `SceneSpec` 控制面 | P0 | 待加固 | **通过**（`human_scene_controls.go`：改引用、改标题注释、切 4 档密度、回退标准表、删改源码） |
| **SEH-07** | Storybook 接入生产 `manuscript.View(st)` 消除分叉 | P0 | 待加固 | **通过**（`internal/storybook/asterviz_gallery.go` 接入真实 `.asterml` + `manuscript.View`） |
| **SEH-08** | 五类真实实验无 AI 端到端闭环测试 | P0 | 待加固 | **通过**（`seh_vertical_slice_test.go`：PBS/BCA/CCK-8/WB/Biofilm 从空白文档端到端通过） |
| **SEH-09** | 响应式排版、比例红线、Light/Dark/Mobile 视觉回归 | P1 | 待加固 | **通过**（桌面 1360×900 浅/深 + 移动 402×874 PNG 导出与 `read_file` 目视验收） |
| **SEH-10** | 动态场景节点/边配额上限与非法引用安全回退 | P0 | 待加固 | **通过**（`declarative.go` `64/64/64` 配额上限、`ValidationIssue` 与安全回退） |
| **SEH-11** | 长文档 P95 帧预算与静止 0 重绘审计 | P1 | 待加固 | **通过**（`TestSEHVerticalSlice_PerfAndIdleZeroRedraw`：静止 `delta_frames=0` / `delta_painted=0`，P95 `< 1ms`） |
| **SEH-12** | Human-Agent Round Trip 往返回归 | P0 | 待加固 | **通过**（`TestSEHVerticalSlice_HumanAgentRoundTripAndFailureResilience` 双向落盘校验通过） |
| **SEH-13** | 发布前 Windows / macOS / 移动端真机保真验收 | P0 | 需真机环境 | **待真机验收**（受限于当前纯无头环境，保留为 Windows Gate / 真机发布门禁） |
