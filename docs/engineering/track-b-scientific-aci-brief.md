# Session B 任务书：Track B — Scientific ACI & Qwen 35B 验证（AI 接口与评测主线）

- **轨道定位**：Scientific Agent-Computer Interface (ACI) 与模型对照评测主线（基于 Wave 2 已稳科学能力立刻启动，不等待 Wave 3）
- **必读上游**：
  - [`parallel-tracks-guide.md`](./parallel-tracks-guide.md)（双轨隔离与所有权红线）
  - [`../research/component-atlas/03-scientific-component-catalog.md`](../research/component-atlas/03-scientific-component-catalog.md)
  - [`../asterdoc-contract.md`](../asterdoc-contract.md) & [`../../AGENT_API.md`](../../AGENT_API.md)
  - [`../sdk/scigraph-nl-architecture.md`](../sdk/scigraph-nl-architecture.md)

---

## 1. 工作区与分支边界（强制隔离）

- **唯一工作目录**：`D:\L\AI\AsterLab-Workspaces\aci\`
- **仓库分支状态**：
  - `AsterNous`：`feat/scientific-aci`（起点 `b151de88`）
  - `AsterLab`：`feat/scientific-aci`（起点 `feat/asternous-integration`）
  - `AsterCore`：固定 `f749fad6`（**`detached` 只读，禁止修改**）
  - `AsterUI`：固定 `1876b446`（**`detached` 只读，禁止修改**）
- **开工与验收前必跑**：
  ```powershell
  D:\L\AI\AsterLab-Workspaces\aci\AsterLab\scripts\verify_workspace_isolation.ps1 -WorkspaceRoot D:\L\AI\AsterLab-Workspaces\aci
  ```
  > 注：若在 `D:\L\AI\AsterLab-Workspaces\aci\AsterNous` 单独跑 `go test ./...`，需注意不要引用 Track A 目录下的任何代码（以 `verify_workspace_isolation.ps1` 与 `go list -m -json all` 核验为准）。若确实需要 `AsterCore` 新公共接口，提交最小接口需求给 Track A 协调合入，禁止在 ACI 分支自建第二套科学模型。

---

## 2. 核心目标

将 Wave 1–2 已落地的十项科学能力（`SC-01`, `SC-07`, `SC-11`, `SC-13`, `SC-14`, `SC-24`, `SC-25`, `SC-26`, `SC-28`, `SC-34`）以**近原生 Function Calling（Scientific ACI）**形态暴露给 LLM，降低工具发现、参数构造、对象定位、状态观测与错误恢复成本，并完成 **Qwen 35B 级候选模型 + 强参考模型**的严谨对照评测。

---

## 3. 分阶段实施路线（严格按序推进）

### B0 · 固定基线与旧 Harness 遥测
- 保留现有 `read` / `edit` / `calc` / `viz` 原语，围绕 Wave 1–2 代表性科研任务建立可复现基线评测集。
- 每次评测必须锁定并记录：模型精确 ID、Provider/推理参数、成功产物率、首次合法工具调用率、工具错误与重复重试次数、输入/输出 Token、KV Cache 命中率、真实 API 成本、首次响应延迟与端到端完成耗时，以及文档与科学数据安全性。
- **首轮试跑**：在 B0 即用少量请求跑通 **Qwen 35B**（先确认并记录实际可用的精确模型 ID 与推理配置），建立“旧 Harness 基线”（历史 Muse-Ember 数据仅作参考，不跨版本直接比较）。

### B1 · 高层科学操作 Adapter（Native-style Scientific Actions）
- 优先扩展现有 `AsterLab/prototypes/mygo-run/internal/nousadapter`（已有 `PreviewEdit` / `CommitEdit` / `Eval` / `Inspect` 事务护栏）及 `AsterCmd` / Host，**不新建第二套文档事务系统**。
- 第一版重点候选操作（可结合既有 `astercmd` 合并精简，禁止退回万能二级文本协议，且保留原有通用检索与高级操作入口）：
  1. `observe_workspace`：当前文档结构、科学对象清单、当前选区与科学诊断摘要
  2. `inspect_object`：查看特定科学对象参数、绑定与上下游关系
  3. `discover_tools`：按注册契约发现当前所有科学能力与参数说明
  4. `create_plate` / `assign_samples`：真实孔板、实验分组、独立单位与技术复孔分配
  5. `calculate_seeding` / `prepare_solution` / `serial_dilution`：细胞接种、单步/比例配液、梯度稀释及 `OperationTargetRef` 绑定
  6. `fit_standard_curve` / `analyze_readout`：显式绑定指标、Blank 扣除策略与拟合模型（复核标准曲线/CCK-8）
  7. `insert_component` / `update_component`：专业科学模块插入与局部修改
- **红线验证**：AI 经 `nousadapter` 写入的路径必须与 Notebook 人类编辑等价——**锁孔保护、独立样本身份检查、科学诊断校验绝不允许被 AI 路径绕过**。

### B2 · Observation 与 Feedback + 首轮 12 项 Qwen ACI 对照
- Adapter 自动完成对象解析、参数规范化、单位校验、版本校验、幂等控制与科学重算。
- 工具返回简洁的结构化科学状态、稳定对象引用、计算结果变化与可恢复诊断（缺失关键参数时引导进入合法 Draft/Waiting 或明确追问，严禁诱导模型伪造实验数值）。
- **B2 完成即开展第一轮 12 项代表性任务 Qwen ACI 对照测，不等待 NL-Router。**

### B3 · 可选 Semantic Assist（接入现有 INT8 ONNX `NL-Router`）
- 仅在 B1–B2 稳定后接入现有 `internal/nlengine`（`NL-Router`），首版只提供三项辅助：
  1. Top-K 工具语义 + 关键词混合检索；
  2. 基于名称/别称/当前选区的对象辅助定位；
  3. 短小真实的调用范例推荐。
- **五项必过反向守卫测试**：
  - NL 推荐完全错误时，主模型仍能找到并调用正确工具；
  - NL 模型文件缺失或未加载时，全部合法工具仍完整可用；
  - 主模型明确指定工具时，禁止经过 NL 分类否决；
  - NL 推荐不得静默覆盖模型已提供的合法参数；
  - 不同强弱模型享有相同的工具集合与高级接口权限（不按模型名设白名单）。

### B4 · Chat 共享生产科学组件 (`vizui` 同源渲染)
- 高层科学调用返回的科学对象与计算结果在 Chat 中直接复用 `AsterCore/vizui` 确定性组件渲染，支持用户在 Chat 内改参并显式确认写入正式 Notebook。
- **作用域红线**：Chat 临时试算对象与正式 `.asterml` 文档存储作用域分离；Chat 试算不得未经确认自动覆盖正式实验设计。

### B5 · 四实验组正式对照评测（12 项筛查 → 40 项扩展）
- 严格设置四组对照（B/C/D 保持完全一致的工具描述与范例，避免混淆范例优化与 NL 检索收益）：
  - **A 组**：旧 Harness（原有 `read/edit/calc/viz`）
  - **B 组**：新 ACI（全部相关科学工具直接加载）
  - **C 组**：新 ACI（关键词按需检索）
  - **D 组**：新 ACI（`NL-Router` 混合检索 + 范例推荐）
- 至少包含 **Qwen 35B 级候选模型** + **1 个强参考模型**（验证新 ACI 未限制强模型原本可完成的复杂任务），专项覆盖错误 NL 推荐、无 NL 模型、长任务、多对象歧义与缺失参数场景。

---

## 4. 禁止事项

- 禁止提前开发 Wave 3–6 未实现科学功能（`SC-04/09/21/32` 等由 Track A 交付，Track B 等其合入后通过能力注册清单接入）；
- 禁止重构 `AsterCore`、重写 Eino Runtime 或自建 AI 专用科学数据模型；
- 禁止把 `NL-Router` 变成主模型的强制路由器或隐藏合法工具；
- 禁止为刷高通过率而由 Adapter 静默修正/补造科学实验参数；
- 禁止仅凭单一模型单次运行宣称 ACI 已全面可用。

---

## 5. 交付清单

1. `verify_workspace_isolation.ps1` 原始输出 + 四仓实际参与编译的 commit SHA；
2. 高层 ACI 工具契约与 `nousadapter` / `AsterNous` 实现、人机同源等价护栏验证；
3. 可复现任务集与确定性科学产物校验器；
4. B0 / B2（12 项）/ B5（40 项，含多模型四组对照 + 反向守卫实测）完整评测报告（含真实精确模型 ID、Token、延迟与 API 成本）；
5. Chat 试算 → Notebook 正式落盘 UI 证据，申请合入 `feat/asternous-integration` 完成 Integration Gate（G4）。
