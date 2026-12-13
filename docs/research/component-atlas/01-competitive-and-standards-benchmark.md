# 01 · 竞品与标准横向对标基准（Competitive & Standards Benchmark）

- **日期**：2026-12-13
- **波次**：Wave 1A（AsterLab Scientific Component Atlas 研究基线）
- **状态**：研究基线文档（仅研究与架构参考，不替代产品契约与代码实现）
- **证据来源**：
  - 内部实证与产品研究：[Cell Planner 功能清单](file:///D:/L/AI/Cindy/CellPlanner-ProductStudy/02-feature-inventory.md)、[观察到的页面流程](file:///D:/L/AI/Cindy/CellPlanner-ProductStudy/05-observed-workflows.md)、[REA 证据与边界](file:///D:/L/AI/Cindy/CellPlanner-ProductStudy/15-rea-findings.md)、[实验设计主流程与对象关系](file:///D:/L/AI/AsterLab/AsterLab/docs/research/2026-11-02-cellplanner-experiment-design-model.md)、[协议知识与相关项目](file:///D:/L/AI/AsterLab/AsterLab/docs/research/2026-11-05-protocol-knowledge-and-related-projects.md)
  - 外部公开文档与检索核验（2026-12-13）：LabRhytm、Gelly (`gelly.bio`)、LaBook (`labookapp.com`)、LabOP (`Bioprotocols/labop`)、Autoprotocol (`autoprotocol.org`)、protocols.io、BioRender、Benchling

---

## 1. 对标对象总览与定位差异

当前湿实验数字化生态分裂为三类彼此割裂的工具形态：**面向个人/团队的湿实验工作台与 ELN**、**面向机器人的自动化协议语言**、**面向表达与教学的科学绘图工具**。没有任何单一产品同时打通「科学设计语义（分组/$n$/对照）→ 可计算专业交互（板图/配方/凝胶）→ 版本化执行记录（Run）→ 读数与分析」。

### 1.1 三大阵营定位矩阵

| 阵营 | 代表对象 | 核心定位 | 数据与执行模型 | 对 AsterLab 的关键启示 |
|---|---|---|---|---|
| **湿实验软件产品（ELN / 工作台）** | **Cell Planner 1.4.0** | 个人桌面端任务规划 + 实验笔记 + 独立计算器 | SQLite `kv` + 富文本/表格大对象分层存储；以 Project/Task 为中心，缺少独立样本/孔板/Run 对象 | 本地优先架构与独立公式页思路可参考，但“任务≠实验设计”与“计算器脱节”是核心缺陷 |
| | **LabRhytm** | Apple 生态原生湿实验视觉设计与日程工作台 | Today 工作台 + 原生交互式孔板/核酸胶/WB 裁膜设计器 + 缓冲液计算器 + 抗体/Marker 库 + 离线 OCR | **高价值原生交互标杆**：证明 WB 裁膜规划、DNA 胶条带预测、孔板配色分组值得原生精研 |
| | **Gelly** (`gelly.bio`) | 本地优先、支持审计签名与 MCP 的现代生物 ELN | 本地索引 + 签名版本块（含 AI 模型溯源）+ 生物实体卡 + 原生分析（DNA 胶/FCS 流式/OME-TIFF 显微） | 局部块级审计签名、多模态原始文件内置预览与 MCP 接入思路值得借鉴 |
| | **LaBook** (`labookapp.com`) | 桌面端“协议驱动日历”与一体化湿实验 ELN | 相对时间协议自动映射到真实日历并支持冲突检测与提前/延后联动 + 日常笔记 + 内置胶图/显微镜分析 | 相对时间锚点（`offset`）动态投影到日历与冲突提醒机制是时间规划维度的优秀范式 |
| | **Benchling** | 企业级云端 R&D 平台（ELN + LIMS + Registry） | 交互式 96/384 孔板映射 + AI Plate Annotator（防边缘效应/梯度矩阵）+ 模板化 Notebook + 仪器数据 Runs | **企业级基准**：分离“可复用板设计”与“实际板记录”，以及上下文感知的孔位元数据标注 |
| | **protocols.io** | 开放式动态实验协议库与社区协作平台 | Protocol → Materials → Steps/Substeps（含计时器/警告）→ Checklist Run；支持 Fork 与 DOI 版本化 | Steps/Materials/Run 分层与可 Fork 版本控制成熟，但 Run 仅为执行清单，不承载分组与统计设计 |
| **自动化协议语言** | **LabOP** (`Bioprotocols/labop`) | 实验室开放协议语言（硬件抽象层） | 基于 SBOL3 与 UML 数据模型；`pyLabOP` 构建控制流/数据流图（Graphviz），编译至 Opentrons 等液体处理设备 | 提供“协议原语（Primitives）”与容器引用抽象，但重语义网本体，缺乏人类决策点与生物设计表达 |
| | **Autoprotocol** (`autoprotocol.org`) | 云实验室（Strateos）机器人执行 JSON 标准 | 纯数据（无循环/条件分支等运行时逻辑），由 `liquid_handle`/`incubate`/`thermocycle` 等精确量化原语与 `refs` 构成 | “参数必须精确量化、拒绝模糊动词”的原则正确，但完全剥离动态判定与非机器人人工操作 |
| **科学绘图工具** | **BioRender** | 科研矢量绘图与图形化 SOP（Graphical Protocols） | 标准化实验器材/分子图标库 + 网格标尺画布，将文本协议转为可视化流程图以降低新人操作失误 | 证明“视觉化流程”显著降低湿实验出错率，但纯图形层无法参与体积计算、容量校验与 Run 记录 |

### 1.2 核心定位引用与核验摘要

1. **Cell Planner 1.4.0**（[cellplanner.app](https://cellplanner.app/)；[02-feature-inventory.md](file:///D:/L/AI/Cindy/CellPlanner-ProductStudy/02-feature-inventory.md)）：Electron + React + SQLite 桌面应用，导航含 `Planner`、`Lab Notes`、`Formula`（含 Solution Preparation、Solution Conversion、Serial Dilution、Molecular Calculator、PCR Reaction Setup）、`Library Tables` 与 `Library Documents`。REA 静态检查与 UI 走查证实其未包含独立铺板（plate-map）模块与正式实验单位/Run 版本冻结机制。
2. **LabRhytm**（Apple App Store，iPhone / iPad / Mac + iCloud 同步）：提供 Today Workbench、6/12/24/48/96/384 孔板可视化分组配色布局、核酸凝胶电泳规划（内置 11 种 DNA Ladder 与荧光/示意图 PNG 导出）、Western Blot 蛋白胶与裁膜规划（分子量 Marker、上样泳道、目标蛋白与内参位置建模）、缓冲液配方缩放计算器、Apple Vision 离线 OCR 附件管理与 My Library 抗体/Ladder 库。
3. **Gelly**（[gelly.bio](https://gelly.bio/)）：跨平台（Mac / Windows / iOS / Android）本地优先 ELN。支持离线全文索引、DNA 凝胶定标、流式细胞术（FCS / FlowJo 工作区）与显微成像（OME-TIFF Z-stack / time-lapse）分析、条码/CAS 号库存（对接 PubChem）、生物卡片（质粒/抗体/细胞系）、块级双签名审计（记录编辑者与 AI 模型来源），以及通过 MCP 接入 Claude Code / Codex。
4. **LaBook**（[labookapp.com](https://labookapp.com/)）：跨平台桌面端应用，核心特色为 **Protocol-Driven Calendar**——协议步骤以相对小时/天定义，启动实验后自动映射至日历并在细胞生长提前/延后时联动顺延或清理后续步骤，同时支持日程冲突标红、每日关联 ELN 页面与本地胶图/显微镜/质粒分析。
5. **LabOP**（[github.com/Bioprotocols/labop](https://github.com/Bioprotocols/labop)；[github.com/Bioprotocols/labop-specification](https://github.com/Bioprotocols/labop-specification)）：由 Bioprotocols 工作组维护，基于 SBOL3 与 UML 构建，通过 `pyLabOP` 以代码方式组合移液、混匀、测量、容器管理等原语，表达控制流与数据流并可编译至 Opentrons 等自动化平台。
6. **Autoprotocol**（[autoprotocol.org](https://autoprotocol.org/)；[github.com/autoprotocol](https://github.com/autoprotocol)）：由 Transcriptic / Strateos 发起的开放 JSON 协议标准，配套 `autoprotocol-python`。核心设计哲学是 **Just Data（无运行时逻辑、无循环分支）**，强制所有操作参数量化，通过容器 `refs` 与原子指令驱动云实验室设备。
7. **protocols.io**（[protocols.io](https://www.protocols.io/)；[Editor](https://www.protocols.io/help/editor)；[Run](https://www.protocols.io/help/ongoing-research-work/run)）：动态分步协议平台，支持材料清单、步骤/子步骤、计时器、注意事项标记、Checklist Run 执行记录以及基于 Fork 与 DOI 的版本管理。
8. **BioRender**（[biorender.com](https://www.biorender.com/)）：科研绘图与 Graphical Protocols 平台，提供海量标准化耗材与生物分子图标、对齐网格与标尺，用于制作直观的 SOP 图解以减少湿实验人为失误，但不具备底层实验数据模型。
9. **Benchling**（[benchling.com](https://www.benchling.com/)；[Plate Annotator](https://help.benchling.com/hc/en-us/articles/40192825686669-Automate-plate-map-annotations)；[Runs](https://help.benchling.com/hc/en-us/articles/38247110160269-How-to-use-Runs)）：R&D 全流程平台，具备原生交互式 96/384 孔板多层元数据标注、AI 辅助排板（规避边缘效应、设计梯度优化网格）、结构化 Notebook 表格、库存注册表以及面向仪器/分析流水线的 Runs。

---

## 2. 七大科研能力维度横向对照矩阵

下表严格采用四档能力判定标签：**`已验证原生交互`**（有专用可视化控件或交互式结构编辑）、**`仅文本/表单`**（依赖自由文本、普通表格或静态表单填写）、**`仅自动化脚本`**（需通过 Python/JSON 编写或编译生成，无面向人类的图形交互）、**`缺失`**（无对应能力或仅靠外部工具）。

| 科研能力维度 | Cell Planner 1.4.0 | LabRhytm | Gelly (`gelly.bio`) | LaBook | Benchling | protocols.io | BioRender | LabOP | Autoprotocol |
|---|---|---|---|---|---|---|---|---|---|
| **01 · 实验空间与容器**<br>（孔板/培养皿/电泳槽/凝胶/动物笼位） | **`缺失`**<br>仅 Library Tables 可手工建表模拟，无原生孔板/容器对象 | **`已验证原生交互`**<br>支持 6–384 孔板布局、核酸琼脂糖胶、蛋白胶与 WB 膜布局 | **`仅文本/表单`**<br>支持条码/CAS 库存与冰箱/盒位置追踪，未见原生交互排板设计器 | **`仅文本/表单`**<br>支持细胞系与冰箱/冻存位置管理，未见原生孔板布局器 | **`已验证原生交互`**<br>原生 96/384 孔板交互映射 + AI 辅助排板（边缘效应/优化网格） | **`仅文本/表单`**<br>在 Materials 清单中以文本/耗材列表记录容器 | **`已验证原生交互`**<br>仅图形级容器图标拖拽排版（不可计算容量或关联样本） | **`仅自动化脚本`**<br>通过容器对象与 Labware 原语定义，面向机器人甲板 | **`仅自动化脚本`**<br>通过 JSON `refs` 声明容器类型与孔位坐标 |
| **02 · 实验分组与样本关系**<br>（独立 $n$/技术重复/对照/来源/分样） | **`仅文本/表单`**<br>以 Project/Task 层级组织，无正式样本、分组或 $n$ 校验模型 | **`已验证原生交互`**<br>孔板与泳道支持分组颜色标签、对照与样品槽位映射（缺独立 $n$ 统计校验） | **`仅文本/表单`**<br>支持质粒/抗体/细胞系生物卡片与关联，缺实验单位/伪重复校验 | **`仅文本/表单`**<br>支持细胞株维护记录与实验关联，无分组与样本谱系模型 | **`已验证原生交互`**<br>Registry 样本谱系 + 孔板多层元数据（样品/浓度/对照/细胞系） | **`缺失`**<br>协议本身面向通用方法，不承载具体实验分组与 $n$ 分配 | **`缺失`**<br>仅可手动绘制分组示意图，无结构化分组或样本关系 | **`仅自动化脚本`**<br>支持数据流与样本/试剂输入输出传参，无统计意义上的 $n$ 语义 | **`缺失`**<br>仅描述物理液体转移，不表达对照角色或生物学重复 |
| **03 · 科学计算与配制**<br>（稀释/$C_1V_1$/细胞接种/配方缩放/主混液） | **`仅文本/表单`**<br>内置 5 类独立计算器（溶液配制/换算/梯度稀释/分子量/PCR），但与任务脱节 | **`已验证原生交互`**<br>内置常用缓冲液配方库与按体积缩放计算、凝胶浓度配制参数 | **`仅文本/表单`**<br>支持化学品/试剂库查询与笔记内记录，未见专用配液/梯度联动计算器 | **`仅文本/表单`**<br>支持共享配方库与 ELN 内嵌表格计算 | **`已验证原生交互`**<br>结构化表格公式 + 浓度梯度优化网格 + 库存扣减联动 | **`仅文本/表单`**<br>支持步骤内试剂用量标注与简单按比例缩放 | **`缺失`**<br>纯视觉绘图，不参与任何数值或体积计算 | **`仅自动化脚本`**<br>通过 `pyLabOP` 脚本计算移液体积与浓度参数 | **`仅自动化脚本`**<br>通过 `autoprotocol-python` 生成精确体积与浓度 JSON |
| **04 · 实验操作与流程**<br>（分步协议/热循环/流式设门/对照与判定点） | **`仅文本/表单`**<br>Library Documents 富文本协议，无结构化步骤参数、对照或 Run 绑定 | **`已验证原生交互`**<br>针对电泳/WB 跑胶条件与模板库有结构化输入，通用步骤为文档/清单 | **`仅文本/表单`**<br>支持带签名与 AI 溯源的块级协议/实验记录及 MCP 读写 | **`仅文本/表单`**<br>支持带相对时间偏移的步骤协议与日常操作记录 | **`已验证原生交互`**<br>模板/子模板 + 结构化步骤表 + 仪器流水线 Runs | **`已验证原生交互`**<br>细粒度 Steps/Substeps、内置计时器、警告标记与 Checklist Run | **`已验证原生交互`**<br>Graphical Protocols 可视化操作步骤图（仅用于阅读与教学） | **`仅自动化脚本`**<br>标准化协议原语（移液/混匀/温育/测量）与控制流图 | **`仅自动化脚本`**<br>线性无分支原子指令序列（`liquid_handle`、`thermocycle` 等） |
| **05 · 时间与实验规划**<br>（相对时间锚点/日程冲突/跨天追踪/倒计时） | **`仅文本/表单`**<br>Planner 提供周格任务视图与基础计时器线索，无相对时间锚点 | **`已验证原生交互`**<br>Today Workbench 聚合活跃实验、周日程与待办步骤 | **`仅文本/表单`**<br>按日期/实验组织 Run 与笔记，支持全文检索，非强日程调度器 | **`已验证原生交互`**<br>**核心强项**：协议相对时间自动投影至日历、动态顺延与日程冲突标红 | **`仅文本/表单`**<br>Notebook 按日期归档与任务指派，偏项目里程碑而非个人台面日程 | **`已验证原生交互`**<br>Run 模式下支持步骤内嵌倒计时器，但不做跨天个人日历冲突排程 | **`缺失`**<br>仅可在图中用文本标注时间节点，无排程能力 | **`仅自动化脚本`**<br>可声明温育时长与等待原语，面向机台调度而非人手日历 | **`仅自动化脚本`**<br>通过 `incubate` 时长与 `scheduling` 约束供云端机器人排队 |
| **06 · 实验读数与分析**<br>（OD/qPCR/WB 条带定标/流式 FCS/显微图像） | **`仅文本/表单`**<br>Lab Notes 支持记录 outcome/brief 与粘贴图片/PDF，无数据解析引擎 | **`仅文本/表单`**<br>支持文档内贴图、表格与 Apple Vision 离线 OCR 归档，无定量条带分析 | **`已验证原生交互`**<br>**核心强项**：原生 DNA 胶定标、FCS/FlowJo 流式处理、OME-TIFF 计数追踪 | **`已验证原生交互`**<br>内置凝胶/印迹、显微镜图像与质粒图谱本地分析工具 | **`已验证原生交互`**<br>Runs 对接仪器原始文件与结构化结果解析表 | **`缺失`**<br>专注于方法执行，结果分析需导出至外部 ELN 或统计软件 | **`缺失`**<br>仅支持导入已生成的图表用于排版美化 | **`仅自动化脚本`**<br>支持声明测量输出数据集与下游数据流接口 | **`仅自动化脚本`**<br>返回仪器原始读数（如 `spectrophotometry` 矩阵）供外部脚本解析 |
| **07 · 科学结构与示意**<br>（泳道图/板图导出/质粒图/实验关系图） | **`缺失`**<br>仅富文本粘贴外部图片，无原生科学结构渲染 | **`已验证原生交互`**<br>支持核酸胶示意图/荧光模拟图导出（PNG）、WB 裁膜与板图可视化 | **`已验证原生交互`**<br>支持生物实体卡、质粒/序列关联与成像通道视图 | **`已验证原生交互`**<br>支持质粒图谱查看与实验分析图像嵌入笔记 | **`已验证原生交互`**<br>原生序列/质粒编辑器、分子克隆图谱与交互式孔板图 | **`仅文本/表单`**<br>支持步骤配图上传与协议流程图自动预览 | **`已验证原生交互`**<br>**核心强项**：高精度科研矢量图标库、生物通路图与 Graphical Protocols | **`仅自动化脚本`**<br>`pyLabOP` 可通过 Graphviz 自动渲染协议控制流/数据流 DAG 图 | **`缺失`**<br>纯 JSON 数据，无内置图形渲染输出 |

> **矩阵补充参照（实验设计与自动化边界）**：
> - 若考察“科学设计合理性校验（实验单位/伪重复/盲法/随机化）”，专业工具如 **NC3Rs EDA**（[eda.nc3rs.org.uk](https://eda.nc3rs.org.uk/)）通过有向图呈现实验单位与测量关系并提供统计与偏差检查，但无实验室耗材/执行/读数闭环。
> - 若考察“无代码机器人甲板编排”，**Opentrons Protocol Designer**（[docs.opentrons.com/protocol-designer](https://docs.opentrons.com/protocol-designer/)）提供极佳的甲板/移液器/模块步骤表单与仿真，但完全不表达科学分组、对照语义与非机器人人工操作。

---

## 3. 高价值专业交互清单（值得 AsterLab 原生精研的组件）

基于上述对标与 AsterML v2 架构原则（**通用模块承载结构，高价值专业交互组件内嵌于 `step@1.blocks[]` 并与 `RecordProjection` 同源**），以下五类湿实验高频场景**绝不应交给 LLM 临时绘制静态矩形或输出一段自由文本**，而必须由 AsterLab 提供确定性、可计算、可校验的原生交互组件。

### 3.1 WB 裁膜规划器（Western Blot Membrane Cut & Lane Planner）

- **对标来源**：LabRhytm 的蛋白胶与裁膜规划器（分子量为核心轴，映射 Marker、泳道样本、目标蛋白条带位置与裁膜切线）。
- **为什么不能让 LLM 临时画矩形**：
  1. **物理比例与分子量非线性**：SDS-PAGE（如 8%、10%、12% 或梯度胶）中蛋白迁移率近似呈对数关系，LLM 生成的 SVG 矩形极易出现“70 kDa 与 55 kDa 间距失真”“裁膜切线穿过目标条带边缘”的致命错误。
  2. **抗体复用与内参约束**：同一张膜裁切后需匹配不同种属一抗/二抗或相同分子量蛋白的分开上样，必须结合抗体库中的预测分子量（kDa）、胶浓度和 Marker 参照带进行确定性碰撞检查。
- **AsterLab 原生交互设计要点**：
  - 输入绑定：`group_table` 的样本/分组列表 + `param_table` 的胶浓度、上样量（µg）+ 选中 Ladder/Marker 定义 + 目标蛋白与内参预期分子量。
  - 原生交互：拖拽调整泳道顺序与空泳道/阳性对照位置；在分子量标尺上拖动裁膜水平切线，实时高亮“安全裁切区间”与“条带距离过近（< 5–10 kDa）警告”。
  - 执行与笔记联动：冻结为 Run 后，直接在同源卡片上传实际曝光图，并将实际条带位置与规划泳道对齐，避免笔记中“泳道顺序记反”的常见事故。

### 3.2 96/384 孔板分配器（Interactive 96/384-Well Plate Mapper）

- **对标来源**：Benchling 交互式孔板映射 + LabRhytm 6–384 孔板配色分组布局。
- **为什么不能让 LLM 临时画矩形**：
  1. **容量与坐标确定性**：96 孔（8×12）或 384 孔（16×24）涉及单孔最大工作体积（如 96 孔板常规 200 µL/孔）、多通道移液器（8 道/12 道）的整行/整列对齐规律，以及空白对照、标准曲线、边缘孔留空（evaporation edge-effect guard）规则。LLM 文本或临时绘图极易算错总孔数或超出板容量。
  2. **独立 $n$ 与技术孔隔离**：必须在底层将 `group_id`、`allocation_unit_id`、`assay_plan_id` 与物理 `well_id` 严格绑定，防止把 3 个技术复孔误算作 $n=3$。
- **AsterLab 原生交互设计要点**：
  - 复用 `plate` 通用模块，支持框选、行/列批量指派、方向性序列填充（梯度方向、复孔方向）与一键“边缘孔留白（填 PBS/培养基）”。
  - 实时统计面板：显示每组已分配孔数 vs 计划所需孔数、空白/阳性/背景对照是否齐备、单孔加样总体积是否超限。
  - 严格遵守 `2026-11-02` 规范：**仅在使用实体孔板的实验中显现**，动物/临床/队列实验绝不强塞空白孔板。

### 3.3 梯度稀释阶梯（Serial Dilution Ladder & Volume Planner）

- **对标来源**：Cell Planner `/formula` 的 Serial Dilution 概念 + Benchling 浓度优化网格。
- **为什么不能让 LLM 临时画矩形或纯文字**：
  1. **连续误差与死体积（Dead Volume）计算**：10 倍或 2 倍倍比稀释（如 ELISA 标准曲线、IC50 药物梯度、CFU 菌液稀释）需要从终末孔倒推每一步的“母液取样量 + 稀释液量 + 冗余余量（如 +10% 移液损耗）”。LLM 心算极易在多步稀释中算错总母液需求，导致做到最后一孔液体不够。
  2. **移液器量程可行性**：若某步算出需吸取 `0.3 µL`，常规 P2/P10 移液器误差极大，确定性引擎应直接标红提示“建议增加中间预稀释梯度”。
- **AsterLab 原生交互设计要点**：
  - 参数输入：起始母液浓度、目标最高浓度、稀释倍数（如 1:2、1:3、1:10）、梯度点数、每孔/每管终体积、复孔数及损耗系数。
  - 可视化阶梯图：直观展示每一管/每一列孔的浓度标签、吸取上一步体积、加入稀释液体积与总配制体积，并一键投影为 `plate` 上的浓度梯度列或 `checklist` 配液清单。

### 3.4 热循环程序编辑器（Thermocycler / PCR Program Editor）

- **对标来源**：Autoprotocol `thermocycle` 温度曲线原语 + Cell Planner PCR Reaction Setup。
- **为什么不能让 LLM 临时画矩形或纯文字**：
  1. **阶段嵌套与升温速率语义**：PCR / RT-qPCR / 梯度退火包含“预变性 → [变性 → 退火（含梯度/降落）→ 延伸] × N 循环 → 终延伸 → 熔解曲线（Melting Curve）/ 4°C 保存”。文本描述极易遗漏循环数、荧光采集触发点（plate read 时机）或热盖温度（通常 105°C）。
  2. **总时长与仪器兼容性**：确定性时间轴可直接算出程序总耗时（供日历排程使用），并校验退火温度与引物 $T_m$、酶延伸速率（如 1 kb/min vs 15 s/kb）的匹配度。
- **AsterLab 原生交互设计要点**：
  - 阶梯折线图交互：直接点击或拖拽温度/时间节点编辑参数，循环区块以括号与 `×35` 徽章包裹，明确标注荧光采集点（相机图标）。
  - 与 PCR Master Mix 配制联动：根据反应孔数（来自 `plate` 或 `group_table`）+ 损耗系数自动生成体系配制表，并把最终实测程序截图/扩增参数绑定到 `Run`。

### 3.5 细胞计数与接种计算器（Cell Counting & Seeding Calculator）

- **对标来源**：Thermo Fisher 贴壁细胞传代与计数标准流程（`2026-11-05` §3.1）+ Cell Planner 溶液/浓度计算场景。
- **为什么不能让 LLM 临时画矩形或纯文字**：
  1. **多参数强耦合**：血球计数板四象限计数（含台盼蓝 1:1 等稀释倍数）→ 活细胞密度（cells/mL）与活率（%）→ 目标接种密度（cells/well 或 cells/cm²）× 孔数（含余量）→ 所需原细胞悬液体积与补充培养基体积。任何一步单位换算（$10^4$ 系数、µL vs mL）出错都会导致整块板细胞过密或过稀。
  2. **生物边界校验**：活率 `< 90%`（或自定义阈值）时需触发警告而非静默继续；且应把“本次实际计数密度、活率、传代代次（Passage）”作为 `Run` 真实元数据沉淀，而非算完即弃的草稿纸。
- **AsterLab 原生交互设计要点**：
  - 上半区：输入计数室格数计数、稀释倍数与死细胞数，即时得出活细胞密度与活率状态灯。
  - 下半区：自动读取当前实验 `plate` 或 `group_table` 所需的接种孔数与单孔接种体积，直接输出“取 $X$ mL 原细胞悬液 + $Y$ mL 完全培养基混匀，每孔加 $V$ µL”。
  - 执行闭环：一键写入 `Run` 的 `execution_fields`（记录实际代次、活率与实际接种密度）。

---

## 4. 需要避开的竞品反模式（Anti-patterns）

综合对 9 个竞品/标准的分析以及 AsterLab 既定架构规则，设计科学组件与实验工作流时必须严防以下六类反模式：

1. **反模式一：固定实验流程锁死草稿（Rigid Workflow Lock-in）**
   - *竞品教训*：部分 LIMS 与传统表单要求用户在新建实验时填完所有必填项（样本量、完整对照、全部时间点、仪器型号）才允许保存；或强行把所有实验塞进“必须有孔板”的固定模板（导致动物实验、MRI 影像队列被迫虚构空板）。
   - *AsterLab 规避原则*：严格执行「**未知 ≠ 否 / 零 / 不适用**」。草案阶段允许任何关键字段处于“待确认”并随时保存；**仅在创建执行批次（Run）冻结时**，针对影响执行安全或主要结论的当前模式必需项进行阻断。
2. **反模式二：计算器与实验设计脱节（Disconnected Calculators）**
   - *竞品教训*：Cell Planner 将 Solution Preparation、Serial Dilution、PCR Setup 放在独立的 `/formula` 子页面中。用户算完体积后，结果既不回填到实验方案的物料清单，也不记录进执行批次的真实配液偏差，沦为“网页版掌上计算器”。
   - *AsterLab 规避原则*：所有科学计算组件（配液、梯度稀释、细胞接种、PCR 体系）必须作为通用模块或 `calculator` 嵌入步骤与设计中，输入自动消费 `group_table`/`plate` 规模，输出直接进入 `Run` 的操作清单与实际偏差记录。
3. **反模式三：纯装饰性绘图无法参与计算与执行记录（Decorative-Only Visuals）**
   - *竞品教训*：BioRender 的 Graphical Protocols 虽大幅提升了视觉可读性，但本质是静态矢量图——图标里的“96 孔板”或“离心管”无法感知样本分组、无法校验体积溢出、也不能在 Run 中点击打卡或关联原始读数。
   - *AsterLab 规避原则*：恪守 AsterML v2 铁律——**`figure@1` 仅负责补充表达，绝不承担结构化实验数据职责**；所有承载分组、参数、容器坐标、梯度与时间轴的视觉呈现，必须由结构化数据模型同源渲染。
4. **反模式四：用“任务”或“孔数”替代科学实验单位（Task / Well Conflation）**
   - *竞品教训*：Cell Planner 以 Project/Task 组织工作，容易把“做一次实验”混同于一个待办任务；而简单排板工具常把孔板里的孔数直接当成独立样本数 $n$，掩盖伪重复（Pseudoreplication）与批次混杂。
   - *AsterLab 规避原则*：明确分离 `Project → Experiment（研究问题与版本化设计）→ Run（执行批次）→ Optional Plate/Well`，并在后台独立追踪材料来源（`biological_source_id`）、处理分配单位（`allocation_unit_id`）与计数基准（`n_basis_id`）。
5. **反模式五：Protocol 示例参数、设计变量与 Run 实际值混写（Layer Mixing）**
   - *竞品教训*：protocols.io 或普通 ELN 常把厂商协议中的示例参数（如“加 10 µL CCK-8”）、本次实验的设计变量（如“每组浓度 0/10/50 µM”）和实际操作值（如“实际孵育 2 h 15 min”）混写在同一段富文本中，导致修订协议污染历史记录，或无法追踪真实执行偏差。
   - *AsterLab 规避原则*：强制参数分层（`protocol_fixed` / `design_variable` / `run_actual`），Run 创建时冻结设计版本与 Protocol 版本，实际执行值与偏差仅追加记录在 Run 中，绝不覆盖原计划。
6. **反模式六：只服务自动化机台的“纯数据无判定”模型（Headless Automation Bias）**
   - *竞品教训*：Autoprotocol（禁循环与分支）与 Opentrons Protocol Designer 假设全流程由机器人按固定坐标执行，无法表达湿实验中大量依赖人类经验的**中间判定点**（如“显微镜下观察细胞消化脱离 >90% 再中和”）、**读数解释边界**（如“OD450 不直接等于活细胞数”）与**非破坏性/分样复用策略**。
   - *AsterLab 规避原则*：将“判定点（Decision Points）”“失败模式（Failure Modes）”与多态 `sample_use`（可重复测量/终末/分样/需固定）纳入步骤契约，服务真实人类科学家在台面上的科学判断与复现需求。
