# Adaptive Notebook 与康奈尔科学排版研究笔记

- **状态**: 研究笔记（Storybook 原型已收口验证，**暂缓迁入生产 `internal/asterdoc`**，待 [ADR-0003](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) 工作空间闭环完成后作为后续阶段重启）
- **日期**: 2026-12-03
- **关联资产**: `prototypes/mygo-run/internal/storybook/cornell_biofilm.go` · `prototypes/mygo-run/internal/storybook/cornell_biofilm_test.go` · `prototypes/mygo-run/internal/uikit/plate/plate.go`

---

## 1. 研究结论与版式收敛

围绕“长实验文档如何在宽屏与执行态下兼顾阅读效率与视觉秩序”，我们在原生 MyGo UI 画廊中以同一份生物膜双支路实验（HAMA / Van / Lys，CLSM + CV）做了 `1360×1350` 同尺寸公平对照：

| 候选版式 | 实测评价（主观设计评分） | 结论 |
|---|---|---|
| **A · 线性基线**（816 px 居中） | 美观自然、简单实验甚至优于双栏（8.0） | **保留**，作为「标准文档」模式 |
| **B · 全宽康奈尔** | 表格列距过大、管理软件表单感明显（6.5） | **淘汰** |
| **C · 居中紧凑笔记** | 接近纸质笔记，但双容器被迫纵向堆叠（7.5） | **淘汰** |
| **D · 自适应混合**（960 px 居中） | 分组矩阵 + 质控边注 + 跨栏科学图版最具辨识度（8.5） | **保留**，作为「智能排版」模式 |

**核心判断**：不再把康奈尔当作必须遵守的固定双栏模板，而是收敛为 **「1 套确定性排版引擎 + 2 种用户模式（标准文档 A / 智能排版 D）」**——同一份 `.asterml` 原文零改动切换。

---

## 2. 六种确定性排版原语与引擎规则

智能排版（D）由 6 种确定性原语驱动（不依赖端侧 AI 实时猜布局）：

| 原语 | 职责 | 典型触发条件 |
|---|---|---|
| `Flow` | 普通自由正文与笔记 | 纯 Markdown 段落 / 随手观察（不强行占左栏） |
| `Cue` | 左侧步骤导航与科学线索轨道 | 明确 `#@ 步骤`（显示序号、锚点、时长、作用域、限制、进度） |
| `Columns` | 相关小型组件并排 | 成对短计时器 / 小型对比项 |
| `Margin` | 附属参数与局部换算边注 | 高度门禁通过时（正文行数足够匹配边注高度，如 Step 03 计算器） |
| `Span` | 大型科学图表全宽跨栏 | 宽表格、双容器排布 |
| `Composite` | 共享图例与上下文的多面板科学图版 | 2 个以上容器引用同一 `group_table` 时合并顶部单图例，消除重复标题与底部计数 |

### 三条硬约束

1. **高度门禁动态选位（`decideCompanionPlacement`）**：正文较短（≤ 3 行）而参数较多（> 4 项）时，参数自动回落到正文下方排成无横线多列参数条（Spec Strip），避免正文下方留出大片空白；支持用户在局部手动覆盖（`自动 ⇄ 边注 / 下方`）。
2. **四级减线纪律**：章节间用留白 + 1 条 `BorderSubtle` 发丝线；表格保留必要行线；普通参数区 **零横线** 仅靠对齐与 `4px` 栅格留白；仅可交互科学对象（孔板、计时器、按钮）保留明确边框。
3. **布局稳定性不变式（Layout Stability Invariant）**：`decideCompanionPlacement` 只能读取静态文档结构，**绝不**因 Run 态勾选、启停计时器或数值更新而触发布局重排。

---

## 3. 已完成的代码基线与验证成果

1. **`plateui.Props` 图版能力补齐**（[plate.go](../../prototypes/mygo-run/internal/uikit/plate/plate.go#L88-L91)）：
   - 新增 `HideLegend bool`，并修复交互分支漏判 `HideFooter` 的问题（[plate_test.go](../../prototypes/mygo-run/internal/uikit/plate/plate_test.go#L119-L143) 覆盖验证）。
2. **Storybook Section 9 原生交互原型**（[cornell_biofilm.go](../../prototypes/mygo-run/internal/storybook/cornell_biofilm.go)）：
   - 支持 **标准文档 (A) / 智能排版 (D)**、**紧凑 / 标准 / 笔记** 三档密度、**设计态 / 执行态** 切换，以及 **5 类真实实验预设**（生物膜双支路、简单配液、跨天动物、显微镜检测、材料制备）。
   - `python scripts/ci/check_ui_hygiene.py` 通过（活跃包 **0 违规**）；`go test` 与 `1360×1350` 七张真图检查全部通过。

---

## 4. 为什么暂缓迁入生产 & 未来重启时机

1. **实测揭示的优先序问题**：对比 D 的设计态与执行态截图发现，由于前置完整分组与容器图占满首屏，第一条可勾选操作落在约 **890 px** 处。**科研人员回到实验台时，缺的不是更漂亮的静态排版，而是「从日历继续运行直接定位到当前步骤、就地记观察、次日找回记录」的工作闭环。**
2. **未来重启（RX-07）条件**：
   - 待 [ADR-0003](../adr/0003-vault-run-ledger-and-scigraph-continuity.md) 的引擎联动、日历闭环、就地观察与真人可用性测试验证完成后；
   - 按真实阅读障碍将 `Composite`、`Margin` 高度门禁与 `Cue` 逐项迁入 `internal/asterdoc`，届时左栏 `Cue` 将自然升级为承载 **设计态（计划线索）/ 执行态（进度与计时）/ 回顾态（实际时间与观察锚点）** 的三态统一状态轨道。
