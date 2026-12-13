# 07 · 科学组件交互设计规范（Interaction & Parity Spec）

- **日期**：2026-12-13
- **波次**：Wave 2C（AsterLab Scientific Component Atlas 人机协同与跨端交互规范）
- **上游依据**：
  - [01 · 竞品与标准横向对标基准](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/01-competitive-and-standards-benchmark.md)
  - [03 · 科学组件完整目录与七大共享引擎架构](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/03-scientific-component-catalog.md)
  - [05 · 已有能力与缺口审计](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/05-existing-capability-gap-audit.md)
  - 仓库权威规范：`docs/product/ux-contract.md`、`docs/product/design-system.md`、`docs/product/mobile-ux-system.md`、`docs/asterdoc-contract.md`

---

## 一、核心交互原则：Visual-First 与空白画布自由创作

### 1.1 去“AI 依赖”的空白画布插入流（Blank-Canvas Authoring）

AsterLab 必须是**无 AI 也可独立高效使用的原生科研工作台**。任何新实验文档（`.asterml`）打开即为空白画布或轻量骨架，研究人员不经 AI 对话即可随时自由创作：

1. **极简入门入口**：正文光标处输入 `/` 唤起斜杠菜单（映射 `AsterCore/astercmd/registry.go` 中的 `SlashEntry` 与 `StepPresetDefs`），按 `03` 目录分为高频直达（孔板 `SC-01`、分组 `SC-07`、配液 `SC-11/12`、数据表 `SC-28`）与科研域分类检索，平均 $\le 2$ 次点击即可把任意 `SC-xx` 插入当前 `step@1.blocks[]`。
2. **零强迫前置向导**：新建实验**绝不强制**弹窗要求“先选实验类型”“先填样本量”或“先加 96 孔板”。允许研究人员先写三行自然语言实验思路（`SC-34`），做到哪一步需要配液或排板，再在对应位置插入 `SC-11` 或 `SC-01`。
3. **渐进式披露与四档语义密度（`Micro / S / M / L`）**：
   - 默认以 **Scientific Editorial 排版美学** 融入文档流（`M` 正文投影）；
   - 复杂步骤允许把若干辅组折叠为 `Micro` 内联胶囊（如行内 `9.6 µL → 1.92 mL` 比例条），点击即平滑扩展为 `L` 操作面板或局部编辑抽屉；
   - **语义缩放不是隐藏元素，而是切换科学视觉编码**（例：配液在 `Micro` 是单行比例数字条，在 `M` 是比例条 + $C_1V_1$ 关系，在 `L` 解锁交互滑块与母液库存绑定）。

### 1.2 视觉设计系统合规底线（`UX-DESIGN`）

所有 `SC-01..SC-34` 在 `AsterCore/vizui` 与 `AsterUI` 落地时必须严格执行 `docs/product/design-system.md`：
- **单一 Token 源 & 严格 4px 栅格**：活跃 UI 包零字面量颜色/字号/间距/圆角，全部引用 `internal/theme/theme.go` 的 `Tokens`（图标统一包裹在 `24×24` `kit.IconBox`）。
- **90/10 极简信息层级**：90% 中性黑白灰纸面（主字 `#18181b` / 次字 `#71717a`）+ 10% 单一 `Accent` + 功能色仅用于 `03` 定义的分组区分与合规红/黄警告。**严禁大框套小框、严禁列表行各自套边框卡片**——同类行统一放入单个分组容器用 `1px tok.BorderSubtle` 分隔，绝不在能用留白与对齐解决的地方堆叠废话副标题。
- **桌面安全三角区级联菜单**：右键孔位设置分组、选择预设转子/Ladder 菜单统一调用 `kit.ContextMenu` + `m.Submenu(...)`。

---

## 二、草稿容忍度与四态科学数据契约（Draft Tolerance & 4-State Semantics）

吸取竞品“Rigid Workflow Lock-in”教训，AsterLab 建立严格的 **草稿宽容 vs 科学真实性零妥协** 双轨契约：

| 生命周期阶段 | 允许缺失的字段（Draft Tolerant） | 唯一允许触发的硬阻断（100% Deterministic Block） | 禁止的静默错误行为 |
|---|---|---|---|
| **Design 草案编写期** | 允许分组仅填名称未填 `bio_n`；允许孔板只画一半；允许试剂暂未绑定 `pantry://` 批号；允许任何字段标为 `[待定]` | 1. **物理/数学不可能**：`V_stock > V_total`（`V_diluent < 0`）、单孔累加体积超出容器上限、总功能层厚违背显式约束；<br>2. **槽位物理冲突**：同一孔/冻存格/动物被赋给两个互斥对象；<br>3. **事务哈希冲突**：并发编辑写覆冲突（`expectedHash` mismatch）。 | 1. 严禁将缺失值静默当作 `0` 或 `"不适用"`；<br>2. 严禁将负数稀释体积静默截断（clamp）为 `0` 让错误配方显得合法；<br>3. 严禁自动用示例假数据（如固定 BCA 6 点或 PBS/BSA 默认值）填充空白生产组件。 |
| **Frozen → Run 冻结转执行期** | 允许实验后期分析模型暂未选定（如先采数据后选 t 检验/ANOVA） | 若当前文档包含结构化计算/容器，必须核验：所需配液关键量纲闭合、容器容量不溢出、盲态随机化种子确定、`checklist` 前置生物安全确认完成。 | 严禁冻结后偷偷篡改原 `Design` 版本中的分组定义或设计参数；所有变更必须落入 `Run` 偏差字段。 |

### 四态数据单元格规范（继承 `AsterCore/analysis/analysis.go` `CellStatus`）

所有读数与定量组件（`SC-24..SC-28`）每一个数据值均强制携带四态之一：
1. **`Raw`（有效实测值）**：正常参与统计均值、标准差、曲线拟合与热图着色。
2. **`Missing`（未测/空白留空）**：渲染为占位虚线框 `-`，在自由度计算、均值分母与曲线点集中**严格剔除**，不作 `0` 处理。
3. **`Invalid`（人工标记无效/气泡/脱片/污染）**：保留原始输入数字但呈灰色删除线，附必填原因标签（如 `气泡异常`），不参与正式统计但留存可审计证据。
4. **`Undetected`（低于检测限 `<LOD` 或 qPCR 无扩增 `Undetermined`）**：保留下限边界标记并提示超定量限（区别于“数值真为 0”），在 `SC-25` 标曲反算中标红提示超出下限外推。

---

## 三、LLM-ON / LLM-OFF 双向等价契约（Parity Contract）

AsterLab 的核心竞争力在于：**人类鼠标编辑与 AI Co-author 工具调用共享完全同一套结构化模型与写入通道，不存在“AI 能画的界面人改不动，人改的结果 AI 看不见”的割裂问题**。

```
[人类 UI 原位操作] ──(拖拽孔板 / 拖动 WB 裁切线 / 修改梯形稀释倍数)──┐
                                                                      ├──▶ asterdoc.ComponentDecl & SciGraph
[AI Co-author (AsterNous)] ──(viz / edit / calc Tool Calling)─────────┘         │
                                                                                ▼
                                                                 astercmd.ExecuteBatch + WAL (HarnessGate)
                                                                                │
                                                                                ▼
                                                                 LiveDocument ↔ AsterCore/vizui 同源渲染
```

1. **同一 `ComponentDecl` 真相源**：AI 通过 `AsterNous` `viz`/`edit` 工具提交的组件声明与人类在 `AsterLab` 点击斜杠菜单插入的组件，共享 `AsterCore/asterdoc` 同一组 Schema 与校验函数（通过 `AsterNous/pkg/host/astercore` 路由，严禁使用独立拷贝）。
2. **原子命令对齐（消除 `astercmd` 盲区）**：人类每一次 UI 拖拽（例如将 `SC-30` WB 裁切线从 `50 kDa` 拖到 `48 kDa`，或调整 `SC-13` 稀释倍数）都会生成标准的 `astercmd` 原子命令，因此**天然纳入同一条跨端 Undo/Redo 历史栈**（解决 `05` 审计指出的 `aster_draft.go` 独立 JSON 撤销栈问题）。
3. **LLM-OFF 完备性检查清单**：`SC-01..SC-34` 每一个组件在没有任何 LLM Key 或断网离线状态下，必须拥有 100% 完整的直接编辑 UI（鼠标表单、滑块、拖拽手柄、表格编辑、右键上下文菜单）；AI 只负责“加速初始生成、文献查证与全局冲突审校”，绝不独占任何核心渲染能力。
4. **可审计的确认边界（Design Ledger Guard）**：AI 提出的所有参数建议或备选方案仅呈“Candidate/Draft”态，**只有人类显式点击「采用/插入文档」或直接编辑确认后，才写入正式 `LiveDocument` 并升格为已确认设计事实**，禁止 AI 擅自把自身猜测标为 `ConfirmedDecision`。

---

## 四、跨组件响应式联动拓扑（Reactive Linking without LLM Round-Trips）

所有已绑定的确定性因果链均由 `ENG-01..ENG-07` 与 `SciGraph` 在内存毫秒级实时触发，**无需等待 LLM 重新思考或重新输出整段 JSON**。

### 典型全链路联动示例（修改一个参数引发 5 环级联重算）

> **用户操作（LLM-OFF，毫秒级完成）**：在 `SC-07`（分组设计器）中将实验组从 `3 组 × 4 复孔` 调整为 `4 组 × 6 复孔`（另加 Blank 3 孔，总所需孔位从 `15` 变更为 `27` 孔）。

1. **触发 `ENG-02` `SciGraph` 依赖广播**：识别下游订阅该 `group_table` ID 的所有块。
2. **联动 `SC-01` 微孔板布局器**：`PlateLayoutPlan` 自动在 96 孔板上重新排布新增 1 组及每组 6 复孔（仍遵循避边缘孔策略），并刷新剩余空孔提示。
3. **联动 `SC-12` Master Mix 与 `SC-14` 细胞接种**：`rxn_count` 从 `15` 自动更新为 `27`（乘 `+10%` 余量 $\approx 30$ 份），直接重算抗体/混合液各组分 $\mu\text{L}$ 用量与细胞悬液需求体积。
4. **联动 `SC-17` 试剂库存校验器**：对比 `pantry://` 当前抗体余量，若发现原管余量只够 22 孔，立即在页面顶部与 `SC-17` 状态灯弹出**“抗体剩余量不足以支撑 27 孔（缺口 18 µL），请关联新批号或降低体积”**。
5. **联动 `SC-24` 读数热图与 `SC-27` 统计骨架**：在 `SC-24` 孔板矩阵同步更新孔位分组色框，并准备好接收 4 组数据对比（且实时检查每组独立生物 $n$ 是否仍满足统计检验前提）。

---

## 五、Design → Reading → Run 三态流转与移动端（`<680dp`）规范

### 5.1 三态生命周期权限与界面形态

| 维度 | `Design`（实验设计态） | `Reading`（阅读 / AI 卡片 / 审阅态） | `Run`（实验台冻结执行态） |
|---|---|---|---|
| **设计参数与拓扑** | **完全可写**（分组、梯次、孔数、时间偏移、裁膜线均可修改） | **只读投影**（高密度 Scientific Editorial 图文+旁注视图，可切换 `Micro/S/M/L` 查看细节） | **只读锁定**（创建 Run 时冻结 `Experiment` 与 `Protocol` 版本快照，杜绝执行中悄然改基线污染追溯） |
| **执行与实测输入** | 仅预设规则与告警（如安全裕度/容量警报） | 展示计划值 vs Run 实测值双轨偏差微章 | **独占激活**：开放 `checklist` 勾选、步骤 `timer` 倒计时、`Run actual` 实测值录入（细胞计数/称量偏差/温度）、四态数据表填报与 `SC-20` 判定点分流选择 |
| **界面视觉重心** | 工具栏、滑块、孔板框选把手、设计预警横幅 | 去框化洁净排版、公式推导悬浮、引用跳转 | **大触控热区（台面操作优先）**、当前激活步骤突出、异常与超量程红线高亮、快速拍照挂载（`SciCamera`） |

### 5.2 移动端（`< 680dp`，典型 `402×874` 视口）严格自适应规范

严格对照 `docs/product/mobile-ux-system.md`，移动端不是把桌面网页等比缩小或硬塞进窄列，必须遵循以下重排规则：

1. **公式与定量算式不跨行撕裂**：如 `SC-11` 配液公式，窄屏时自动切换为纵向组合（`9.6 µL 母液` + `1910.4 µL 缓冲液` → 下行居中箭头 + `1.92 mL 终体积`），禁止把等号孤立留在行尾而结果掉到下一行。
2. **多维宽矩阵与高密孔板分层折叠**：
   - 96/384 孔板（`SC-01`/`SC-24`）先渲染“分组色块占孔概览条 + 异常警报”，点击进入带双指缩放的局部孔板全屏抽屉；
   - 数据台账（`SC-28`）支持一键在“冻结首列横滑表格”和“单动物/单样本卡片表单（适合单手录入）”间切换。
3. **并行流转的纵向导轨保留**：`Parallel`（`SC-18`）在 `<680dp` 时改为垂直堆叠，但左侧保留同一根节点延伸出的双色分支竖线与 Join 汇合标记，不退化成无差异顺序列表。
4. **全屏二级编辑页 & `mobile.Sheet`**：复杂修改（如修改分组结构、拖动 WB 裁切线、设置 PCR 循环）不在窄屏使用桌面浮层弹窗，统一推送全屏导航页（顶部 `取消 | 标题 | 保存`）或底部 `mobile.Sheet`（配合纯黑 `tok.Scrim` 遮罩与滑动收起）。
