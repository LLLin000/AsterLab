# Session A 任务书：Track A — Wave 3 组织切片与成像（Scientific Product）

- **轨道定位**：科学产品主线（LLM-OFF 产品能力扩展，不等待 Track B / ACI）
- **必读上游**：
  - [`parallel-tracks-guide.md`](./parallel-tracks-guide.md)（双轨隔离与所有权红线）
  - [`../research/component-atlas/03-scientific-component-catalog.md`](../research/component-atlas/03-scientific-component-catalog.md)
  - [`../research/component-atlas/08-phased-roadmap-and-complexity.md`](../research/component-atlas/08-phased-roadmap-and-complexity.md)
  - [`../research/component-atlas/09-scientific-component-visual-atlas.md`](../research/component-atlas/09-scientific-component-visual-atlas.md)
  - [`../asterdoc-contract.md`](../asterdoc-contract.md) & [`../product/design-system.md`](../product/design-system.md)

---

## 1. 工作区与分支边界（强制隔离）

- **唯一工作目录**：`D:\L\AI\AsterLab-Workspaces\product\`
- **仓库分支状态**：
  - `AsterCore`：`feat/wave3-histology`（起点 `f749fad6`）
  - `AsterLab`：`feat/wave3-histology`（起点 `feat/asternous-integration`）
  - `AsterNous`：固定 `b151de88`（**只读，禁止修改**）
  - `AsterUI`：固定 `1876b446`（**只读，禁止修改**）
- **开工与验收前必跑**：
  ```powershell
  D:\L\AI\AsterLab-Workspaces\product\AsterLab\scripts\verify_workspace_isolation.ps1 -WorkspaceRoot D:\L\AI\AsterLab-Workspaces\product
  ```
  严禁直接修改 `D:\L\AI\AsterLab\` 主检出目录或 `D:\L\AI\AsterLab-Workspaces\aci\`。

---

## 2. 产品目标

按 Component Atlas 完成 Wave 3 四个科学组件（**`SC-09`、`SC-04`、`SC-21`、`SC-32`**），打通从**原始组织样本 → 样本与检测分配 → 玻片/切片空间与抗体配液 → 染色时序执行 → 显微图像采集与多条件对照 → Run/Review 归档**的完整 **LLM-OFF** 闭环，**不建设任何实验专用固定页面或平行科学内核**。

---

## 3. 严格实施顺序

### A1 · `SC-09` 通用样本–检测分配矩阵 (`Sample × Assay Mapping`)
- **先做 `SC-09`，再做 `SC-04`**：先定义“每个独立样本/实验单位需要做哪些检测”，再落物理玻片。
- 复用 `SciGraph` 与现有 `allocation_matrix`，保持通用语义（同时适用于 IF 多指标、WB 多靶标、qPCR 多基因、材料多表征）。
- 明确区分：**原始独立样本数** vs **检测单元数** vs **独立阴性对照**；禁止将阴性对照或检测单元数混同为独立生物学样本数 `n`。

### A2 · `SC-04` 玻片与染色架 + `SC-11` 操作级配液真联动
- 空间层级比孔板更细：严格区分 **Sample（原始样本）** / **Section（组织切片）** / **Slide（物理玻片）** / **Staining region（实际滴加试剂区域）** / **Staining panel（抗体/指标组合）** / **Rack slot（染色架槽位）**。
- 支持一玻片多切片、共享区域/独立区域、单标及多标规划，独立列出 No-primary 阴性对照并置于独立分组行（禁止重复绘制到每个样本行产生误导）。
- **直接复用 Wave 1 的 `SC-11` 配液计算与操作级绑定 (`OperationTargetRef`)**：
  - 一抗工作液仅统计对应靶标的滴加区域（**排除** No-primary 对照区域）；
  - 二抗工作液与封闭液统计含对应对照在内的实际滴加区域；
  - 严禁把“玻片总数 × 固定体积”当作所有试剂的统一配制口径。

### A3 · `SC-21` 比例区间时间线 (`Proportional Interval Timeline`)
- 复用现有 `schedule`、`ProjectSchedule`、`timer@1` 与 `ScientificRun`。
- 实现真实按耗时比例渲染的区间条：计划时间 vs 实际时间独立持久化、计时器恢复、跨天孵育/时间窗口与超时提醒、并行步骤多泳道、等待时间与手操作时间区分；极短步骤采用外部标注而不扭曲比例。
- **不提前开发** Wave 5 复杂多分支并行编排器。

### A4 · `SC-32` 多条件图像对照 + 提前偿还 `> 2 MiB` 附件债务
- 复用 `figure`、`attachment`、`SciCamera` 与 `Facet` 排版能力。
- 实现空图槽占位、本地图像导入、样本/分组/时间点/通道绑定、非破坏性 ROI 标注、真实空间比例尺校准（标尺绑定物理尺寸，不任意裁剪或单独拉亮某组图片掩盖差异）、暴露/像素标尺元信息保留与 `Run` 实际视野缺失/异常记录。
- **提前偿还工程债务（Wave 2 登记）**：基于现有 Vault / Attachment 机制实现 `> 2 MiB` 原始图像/检测文件外置存储与内容 SHA-256 引用（不再受限于内嵌 Base64 2 MiB 上限）。
- **明确非目标**：不开发全切片数字病理（WSI）解析器或大型图像处理平台。

### A5 · 主程序完整集成 & 能力元数据登记
- 四个组件均可从空白文档通过可视化组件浏览器插入、人工直接编辑、保存/撤销重做、持久化恢复并冻结进入 `Run` 执行、导出与 Review。
- 严格遵守 UI Design System 与 `check_ui_hygiene.py`（活跃 UI 包 **0 违规**）及桌面宽屏 + `402×874` 移动端视觉验收。
- 为每个新增组件按 [`parallel-tracks-guide.md`](./parallel-tracks-guide.md) §3 补充最小能力注册描述（供 Track B 后续接入）。

---

## 4. 核心科学验收情景（必过红线）

使用一个接近真实双标/双靶标组织切片 IF 场景贯穿（例如：原始样本 6–17 例、双靶标如 `COL1`/`OCN` 各设独立 No-primary 对照、每片可多切片/独立滴加区域、跨天 12 h 一抗孵育、6 个视野通道图像归档），重点验证：
1. 原始样本数、切片数、物理玻片数、实际滴加区域数、显微视野数互不混淆；
2. 阴性对照独立统计，不污染样本计数与一抗体积；
3. 一抗与二抗绑定不同 `OperationTargetRef` 区域集合，算量精确区分（例如 34 个一抗目标区域 vs 36 个二抗含对照区域）；
4. 已确认样本身份与原图附件不可静默覆盖，原图保留来源与 SHA-256，比例尺物理校准一致；
5. 计划设计、实测耗时、图像附件与历史 `Run` 严格隔离。

---

## 5. 协作规则与交付清单

- 不修改 `AsterNous`、不开发 AI 专用 Renderer、不等待 Track B 完成（G4 已移至 Integration Gate）。
- 若必须调整公共 `astercmd` / `Core` 接口，控制为最小变更并在说明中注明对 Track B 的影响。
- **交付物**：
  1. `verify_workspace_isolation.ps1` 原始输出 + 四仓实际参与编译的 commit SHA；
  2. 单元测试、科学正确性集成测试与完整 LLM-OFF 主程序 UI E2E 测试结果；
  3. `check_ui_hygiene.py` 通过输出 + 桌面端 & `402×874` 移动端真实渲染截图 + 真实 `.asterml` / `Run JSON` / 图像附件与 SHA 核验；
  4. 新增组件的最小能力注册描述，声明达成 **Product Ready（G1–G3）** 并申请合入 `feat/asternous-integration`。
