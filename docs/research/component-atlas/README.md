# AsterLab Scientific Component Atlas（全量科学需求遍历与组件架构总纲）

- **日期**：2026-12-13
- **分支 / 性质**：`feat/asternous-integration`（纯研究与产品架构设计交付，零生产代码改动）
- **核心结论**：生物医学湿实验虽有数百种具体方案变体，但其底层需求严格收敛为 **7 大共享引擎（`ENG-01..ENG-07`）** 与 **34 个正交科学组件（`SC-01..SC-34`）**，通过 `AsterML v2` 通用层-1 模块与 `AsterCore/vizui` 多密度投影自由组合，即可在不增设“实验专用大模块”的前提下全量覆盖常规湿实验。

---

## 一、交付文档导航索引（共 9 份）

| 序号 | 文档名称 | 核心内容摘要 |
|---|---|---|
| **00** | **`README.md`（本文档）** | 总索引、核心执行摘要、关键实证数字与跨文档架构准则 |
| **01** | [`01-competitive-and-standards-benchmark.md`](./01-competitive-and-standards-benchmark.md) | 对标 Cell Planner 1.4.0、LabRhytm、Gelly、LaBook、Benchling、protocols.io、LabOP、Autoprotocol、BioRender 共 9 大竞品/标准；提炼 5 项高价值原生交互组件与 6 大反模式 |
| **02** | [`02-experimental-requirements-taxonomy.md`](./02-experimental-requirements-taxonomy.md) | 建立 7 大科研能力域（`D1–D7`），完成 `E01–E40` 共 40 组代表性湿实验的八维结构化拆解（溯源 `B01–B22` 与 `testdata/protocols/`） |
| **03** | [`03-scientific-component-catalog.md`](./03-scientific-component-catalog.md) | 确立 7 大底层共享引擎（`ENG-01..ENG-07`）与 **34 个正交科学组件（`SC-01..SC-34`）** 完整契约（每项含 10 项输入/内核/红线/四密度/三态/联动/移动端规格） |
| **04** | [`04-experiment-component-coverage-matrix.md`](./04-experiment-component-coverage-matrix.md) | `E01–E40` × `SC-01..SC-34` 全量覆盖映射、5 批次经验饱和度曲线、组件频次分层与 6 大跨模块组合配方 |
| **05** | [`05-existing-capability-gap-audit.md`](./05-existing-capability-gap-audit.md) | 只读审计 `AsterCore`、`AsterLab/prototypes/mygo-run`、`AsterNous`；六档状态分级评估并指明 4 处禁止平行架构合并收口路径 |
| **06** | [`06-holdout-coverage-validation.md`](./06-holdout-coverage-validation.md) | 盲测验证 `H01–H12` 共 12 项未见实验（含 2 项边界压力测试：`H06` 膜片钳、`H12` 10x 单细胞建库），界定原生工作台与外部仪器/生信软件的明确边界 |
| **07** | [`07-component-interaction-design-spec.md`](./07-component-interaction-design-spec.md) | Visual-First 空白画布插入流、`UX-DESIGN` 合规底线、草稿容忍度与四态数据语义、LLM-ON/OFF 双向等价契约、跨组件联动与 `<680dp` 移动端重排规范 |
| **08** | [`08-phased-roadmap-and-complexity.md`](./08-phased-roadmap-and-complexity.md) | 引擎与 34 组件优先级评分矩阵、Phase 0–3 分阶段研发路线、PR 工作量估算与 G1–G4 硬性 Go/No-Go 验收门禁 |

---

## 二、核心执行摘要（Executive Summary）

### 1. 为什么放弃“完全自由绘图”，转向“受约束的生成式科学表达”？
- 早期验证表明：若将自由 2D 几何原语与排版树直接交给 LLM 临时绘制，模型在 $C_1V_1$ 配液体积、96 孔板边缘孔规避、凝胶对数迁移率及标尺比例一致性上极易出错；另一方面，为每一种实验开发“专用界面模板”又会导致代码膨胀并锁死科研人员的非标设计。
- **AsterLab 解法（三层分离）**：
  1. **AI / 人类语义输入层**：只表达实验意图与结构参数（`ComponentDecl`），禁止手算体积或硬写几何坐标；
  2. **确定性引擎层（`ENG-01..ENG-07`）**：由 `AsterCore` 统一承担坐标映射、$C_1V_1$ 与质量守恒计算、伪重复 `n_basis_id` 校验、排程投影及 4PL/OLS 拟合；
  3. **多密度同源渲染层（`AsterCore/vizui` + `AsterUI`）**：同一份科学状态同时投影为 `Micro / S / M / L` 四档密度与 `Design / Reading / Run` 三态视图。

### 2. 实证覆盖度与饱和度结论（来自 `04` 与 `06`）
- **40 组探索集（`E01–E40`）覆盖验证**：
  - **31 / 40（77.5%）** 可由当前模型与已设计组件**完全覆盖**；
  - **9 / 40（22.5%）** 属于**组合覆盖**（`E04, E07, E21, E22, E23, E28, E29, E34, E39`），全部落入 `SC-01..SC-34` 既定增量范围内（如 `SC-05`、`SC-10`、`SC-23`、`SC-25/26 4PL`、`SC-27` 检验、`SC-30` WB 裁膜）；
  - **40 / 40（100%）架构可承载**，经验饱和度曲线在 Batch 1 (`19/34`) → Batch 2 (`26/34`) → Batch 3 (`28/34`) → Batch 4 (`30/34`) → Batch 5 (`34/34`) 后完全收敛，无一项需要增设单实验大组件。
- **12 组未见留出集（`H01–H12`）盲测验证**（严格禁用 `SC-35+`）：
  - **10 项核心湿实验**（`H01–H05`, `H07–H11`）：**7 项完全覆盖**（`H01, H04, H05, H07, H08, H10, H11`）+ **3 项组合可用**（`H02, H03, H09`）= **10 / 10（100%）覆盖**；
  - **2 项边界压力测试**：`H12`（10x scRNA-seq）湿实验建库与 Pooling nM 前段被组合覆盖，毛细管 `.xad` 波形解析与下游生信交还外部软件；`H06`（全细胞膜片钳）则划定高频硬件电生理（`.abf` 10–50 kHz Sweep）处于通用湿实验核心边界之外（总体统计：**7/12 完全覆盖 58.3%、4/12 组合可用 33.3%、1/12 超出核心边界 8.3%**）。

### 3. 代码现状收口与分阶段落地策略（来自 `05` 与 `08`）
- **先收口，再扩张**：必须在 Phase 0（约 `12–16` 人天）清理 `mygo-run/internal/` 对 `AsterCore` 的本地包镜像、`manuscript/projection.go` 7 个旧渲染器、`right_drawer.go` 重复计算以及 `aster_draft.go` 脱离 `astercmd` 的撤销栈，并锁死 `AsterNous` 生产路由只走 `pkg/host/astercore`。
- **分步建成核心与壁垒**：
  - **Phase 1（约 `24–32` 人天）**：拉通覆盖 80%+ 频次的主干（`SC-01`, `SC-07`, `SC-11..14`, `SC-21`, `SC-24..28`, `SC-34`）与 LLM-OFF 无 AI 空白画布闭环；
  - **Phase 2（约 `20–26` 人天）**：打造差异化原生交互壁垒（`SC-30` WB 裁膜、`SC-05` 电泳泳道、`SC-10` 随机设盲、`SC-17` 库存预扣、`SC-23` 热循环、`SC-08` 多因素矩阵）；
  - **Phase 3（约 `16–22` 人天）**：补全长尾容器（`SC-02, 03, 04, 06, 15, 18..20, 29, 33`）与 `<680dp` 移动端实操全对齐。

---

## 三、所有工程与设计红线备忘（Hard Guardrails）

1. **AsterML v2 模块边界**：严禁绕开 Layer-1 通用模块新增实验专用结构或面板；`figure@1` 永远不可作为分组、配液、读数的结构化数据载体。
2. **科学数据卫生**：遵循「**未知 ≠ 否 / 零 / 不适用**」，严禁把缺失孔填 `0`、严禁把负稀释体积截断为 `0`、严禁在生产路径残留示例测试数据。
3. **LLM-ON / LLM-OFF 对等**：所有组件必须优先具备完整的无 AI 鼠标/键盘交互，并与 AI Co-author 消费同一套 `ComponentDecl` 与 `astercmd` + `HarnessGate` 事务通道。
4. **双端可视化门禁**：每一阶段均须通过 `check_ui_hygiene.py`（活跃包 0 违规）、桌面宽屏 + `402×874` 移动端真实渲染截图核查及真实多模型 `AsterNous` 集成评测。
