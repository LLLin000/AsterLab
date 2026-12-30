# [FS-2026-005] 单缓冲内嵌科学组件（` ```asterlab `）全生命周期、表单稳定与防闪烁拖拽契约

- **状态**：`Merged on main · L1 Verified`（合入基线 `AsterCore@466f28f` / `AsterLab@697063d`；插入即渲染 + 逐模块 `RevSig`/`LastSelfHash` 防自回声 + 拖选高度冻结 + `vizui` 原子表单稳态全绿通过 `-race` 与 `mygo vet`）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：`AsterLab/prototypes/mygo-run/internal/asterdoc/{inline_blocks.go, live_markdown.go, floating_toolbar.go, view.go, widget_ops.go, wave3..6_editors.go}` + `AsterCore/vizui/{cell_seeding_block.go, serial_dilution_block.go, ratio_prep_block.go, wave1_shared.go, ...}`
- **对标标杆**：Obsidian / Notion / CodeMirror 6（块级组件插入即渲染、跨块拖选零布局震荡、组件内表单零丢焦）
- **关联横切协议**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外科补丁写回纯 `.md` 与自回声屏蔽）、[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（块内手势 vs 外层拖选与高度冻结仲裁）、[`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（内嵌块与 Vault 实体实时绑定/快照固化）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（封存后内嵌块只读锁定）

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "科学块插入即渲染、逐模块防回声丢焦与拖选零闪烁已合入主干并通过 L1，待 3.2K 真机签收。"
rings:
  outer: done
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 0
ceo_decisions: []
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[x]` 已落地 | 插入自动补尾部换行 + 光标精准落 `CloseLine+1` + `RequestFocusAfterInsertedBlock`（含 `<step>` 内插块不碰 `</step>`） | 2026-12-29 |
| **中环 · 八维完备契约（含六轴组合矩阵）** | `8/8` 已落地 | 逐模块 `RevSig` + `LastSelfHash` 自回声屏蔽 + 静默 `quietSyncUnifiedBufferFromDoc` + 拖选高度冻结 + `DragSelSig` 半透明遮罩 + `vizui` 原子 `Label+Input` 防折行 | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 通过 | `TestFS005_*` + `TestSciBlock_*` + `internal/asterdoc` 全包 `-race -count=1` 绿灯；`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规 | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | 全部计算器/孔板/表格/计时器在 4 视口 × 4 主题实机（含本地 Windows 3.2K）填表后 `@2x` 审验 | 2026-12-30 |

---

## 1. 实机暴露的 4 个核心缺陷（全部已定位到精确源码根因并修复合入 `main`）

1. **底部 `+` 或 `/` 插入组件时直接吐出 YAML 源码**（对应实机图 `blk-calculator-calc-3`）：
   - **根因**：插入 ```` ```asterlab ... ``` ```` 后未保证尾部换行，且外层编辑器光标落在了闭合围栏行 `ms.CloseLine` 上；`live_markdown.go:1205, 1485` 判定 `activeLine <= ms.CloseLine` 为 `modTouched = true`，立刻把新插入的组件炸回 YAML 源码。现已由插入自动补尾 `\n` 与 `CloseLine+1` 落焦根治。
2. **组件内部填数字 / 改参数 / 切下拉菜单完全不稳定（丢焦、跳光标、打断输入法、下拉框乱关）**：
   - **根因**：旧版 `view.go` 检测到 `v.Doc.Source` 哈希变化后触发全局 `inlineBlocksRevSig++`，导致每次按键整棵销毁并重建 `renderRegisteredModule` 子树。现已在 `inline_blocks.go:17, 91, 113, 127, 600` 替换为逐模块 `inlineModuleHostState`（独立 `RevSig` + `LastSelfHash` 自回声屏蔽），全仓已移除全局 `inlineBlocksRevSig`。
3. **从组件下方（1）往上拖选到组件中下部（2）剧烈 60Hz 闪烁，拖到（3）才稳定**：
   - **根因（经典高度差正反馈震荡环）**：渲染态组件高约 `520px`，展开成原始 YAML 仅高约 `280px`。当鼠标拖到 `2`（位于 `[280px, 520px]` 差值带内）：帧 1 命中 520px 卡片 → `modTouched = true` 折叠成 280px YAML → 帧 2 鼠标点 `2` 掉出 280px YAML 之外 → `modTouched = false` 卡片又弹回 520px → 下一像素鼠标又命中卡片 → **60Hz 无限震荡闪烁**！现已在 `live_markdown.go:1205` 引入 `!freezeBlocks` 拖拽高度冻结。
4. **组件内部表单排版拆行断裂**（实机图 `细胞计数与接种` 右栏）：
   - **根因**：旧版 `AsterCore/vizui/cell_seeding_block.go` 与 `ratio_prep_block.go` 在 `FlexWrap` 行内把 `ui.Text("余量(%)")` 和它的输入框作为两个独立兄弟节点放进 Wrap 行，导致容器略窄时 `余量(%)` 孤零零留在上一行尾，输入框 `[10]` 掉到下一行。现已统一收敛为原子 `wave1FieldPair`（`AsterCore/vizui/cell_seeding_block.go:931, 1279`、`AsterCore/vizui/ratio_prep_block.go:587`）。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

1. **入口触点**：底部浮条 `+` 菜单、行首 `/` 命令、右键 `插入 ▸` 科学组件、或 AsterNous `edit` 写入。
2. **前置防呆**：插入点若在非空行末尾自动前置 `\n\n` 隔开段落；若在文末（EOF）自动在闭合 ```` ``` ```` 后补 `\n`；若在 `<step>` 内自动保持 `</step>` 独立成行。
3. **插入即渲染（零 YAML 惊吓不变量）**：通过任何 GUI 入口（`+` / `/` / 右键）插入科学组件后，**外层编辑器光标强制落到闭合围栏之后的下一空行（`ms.CloseLine + 1`）**，确保新插入的组件**100% 立即呈现为完整交互卡片**，绝不向用户倾倒原始 YAML！
4. **终态收敛**：组件内任意表单输入、孔位涂抹、模式切换（`关联容器 / 独立手动`、`计算场景` 下拉）实时驱动 `AsterCore/scimath` & `docengine` 重算并原子写回纯 `.md`，同时保持当前输入焦点、光标偏移与滚动位置 100% 纹丝不动。
5. **ERP 恢复**：非法数值输入（如负体积、0 稀释倍数）在字段下方展示克制单行校验提示，绝不清空用户输入或炸回 YAML。
6. **跨表面同步**：组件内修改原子落盘后，分屏、Run 态、右侧备料速记本、日历排班与 `SciGraph` 引用胶囊同帧更新。

---

## 3. 中环（八维完备契约 — 含六轴组合交叉矩阵）

### 3.1 防丢焦核心架构：屏蔽自回声 + 组件级独立版本信号
```go
// 每个科学模块持有一个独立版本信号与自回声抑制窗口，绝不用全局 inlineBlocksRevSig 全量炸毁所有组件！
type inlineModuleHostState struct {
    ModID          string
    RevSig         *ui.Signal[uint64] // 仅当外部（Undo/Agent/分屏）改动该模块时递增
    LocalEditGuard bool               // 当前模块内部 TextInput 拥有焦点且正在编辑时为 true
    LastSelfHash   uint64             // 本模块自身提交给 v.Doc.Source 的最新内容哈希
}
```
1. **组件内部编辑写回流程**：
   - 组件内输入控件（`ui.TextInput` / `components.TextBox`）维护本地编辑 Signal；
   - 写入 `v.Doc.Source` 前先登记 `state.LastSelfHash = FastModuleHash(nextMod)`；
   - `view.go` 在 `renderUnifiedLiveDocument` 收到自身回声（`curModHash == state.LastSelfHash`）时，**不递增 `state.RevSig`、不重建组件子树、不触发外层 `editor.Buffer.Reset` 抢焦**；
   - 仅当外部来源（`Ctrl+Z` Undo、Agent `edit`、右侧分屏、或另一关联模块如孔板孔数变化）真正改变了本模块数据时，才递增 `state.RevSig` 刷新非聚焦字段。
2. **输入控件防跳光标规则**：所有数值/文本输入框采用「本地草稿 Signal + `OnChange` 节流同步 + `Blur`/`Enter` 规范化写回」，禁止在每次按键后用 `fmt.Sprintf("%.2f", v)` 把用户正在打的 `"0."` 或 `"10"` 强行覆写回输入框！

### 3.2 跨块鼠标拖拽防震荡契约（物理消灭 1→2 闪烁）
针对任意渲染高度 $H_{\text{view}} \neq H_{\text{src}}$ 的块级 `editor.Block`（科学组件 ` ```asterlab `、GFM 表格、Mermaid 图、嵌入图片、多行公式）：
- **铁律（Drag-Phase Visual Stability / 拖拽期零高度突变）**：
  1. **拖拽期间（`pointerDragging == true`）严禁在鼠标移动中途将视觉块炸成源码**：当鼠标从块下方（1）拖过块（2）到块上方（3）时，保持 `editor.Block` 的视觉卡片与高度 $H_{\text{view}}$ 100% 稳定，同时在卡片顶层叠绘柔和的 `tok.Accent.Alpha(0.18)` + `1.5px tok.Accent` 整块选中遮罩（与 Obsidian / Notion 跨块拖选视觉一致）；
  2. 底层 `st.Selection` 依然精确涵盖该块的 `[OpenLineStart, CloseRawEnd)` 完整字节跨度——松手后按 `Ctrl+C` 复制完整原始 Markdown/YAML，按 `Backspace/Delete` 一步删除整块；
  3. **何时展开源码**：① 光标在块下方行按 `↑` 或块上方行按 `↓` 进入块内；② 右键点击块选择 `编辑源码`；③ 若确实需要在拖选松手后展开源码，仅允许在 **`PointerUp` 松手结算**且带有单向迟滞锁，**绝对禁止在 `PointerMove` 期间反复切换 $H_{\text{view}} \leftrightarrow H_{\text{src}}$**！

### 3.3 原子 `Label + Input` 防孤立换行契约（修复 `余量(%)` 拆行）
- 在 `AsterCore/vizui` 与 `asterdoc/widget_*` 的所有表单流式换行（`Wrap`）容器中，**严禁把标签 `ui.Text` 和对应的输入框 `TextBox` 平铺为两个可被拆开的兄弟元素**！
- 必须统一封装为不可拆分原子对 `ui.Row().Style(style.Align(style.Center), style.Gap(Spacing4), style.NoShrink(true))`，确保 `余量(%)` 与 `[ 10 ]` 永远绑定同行移动。

### 3.4 六轴组合交叉矩阵（本 RFC 必签表）
| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 插入路径（`+` / `/` / 右键 / Agent）** | 插入后自动补尾 `\n` 且光标落至 `CloseLine + 1`，新组件首帧即渲染卡片，零 YAML 闪现 | `TestSciBlock_InsertFromToolbarRendersImmediately` |
| **× 跨块拖拽（1→2→3 高度差）** | `PointerMove` 拖过任意 `editor.Block` 时高度零跳变、0 次 `SetBlocks` 震荡、选区覆盖完整 YAML 字节 | `TestSciBlock_DragSelectAcrossHeightDiffZeroFlicker` |
| **× 块内填表 × 外层同步 × IME** | 在每个科学组件内连续键入数字/小数点/中文 IME/切下拉框，0 次丢焦、0 次跳光标、结果实时重算并落盘 | `TestSciBlock_InPlaceFormEditingAllWidgets` |
| **× `<step>` 嵌套与 BOF/EOF** | 置于 `<step>` 末行时 `↓` 正常离开步骤、`↑` 正常进源码，删块不破坏 `</step>` | `TestSciBlock_NestedInStepNavigation` |
| **× Undo/Redo & 分屏 & Run 态** | 改参数后 `Ctrl+Z` 恢复原值；分屏实时更新不抢本侧焦点；Run 态锁定结构修改但允许台面记录 | `TestSciBlock_UndoAndSplitSync` |
| **× 4 视口防爆布局** | 3.2K / 1440 / 960 / 402 下所有 `Label+Input` 同行不拆散，宽矩阵 `ScrollX` 不溢卡 | `TestSciBlock_DefensiveLayout4Viewports` |

### 3.5 横向兄弟组件清扫清单（全系列科学组件逐一纳管）
必须把以下全部现存科学组件全部纳入**真人填表自动化测试矩阵** + 原子 `Label+Input` 布局清扫：
1. 计算器家族：`cell_seeding_block.go`（细胞计数与接种）、`serial_dilution_block.go`（连续梯度稀释）、`ratio_prep_block.go`（比例配液）、`mastermix_block.go`（体系配液）、`widget_ops.go`（通用计算器与场景切换下拉框）；
2. 孔板与容器家族：`plate_designer.go`（96/24/6 孔板）、`gel_lanes_block.go`、`slide_rack_block.go`；
3. 表格家族：`groups_editor.go`（分组表）、`widget_tables.go`（参数表/数据表）、`allocation_matrix_block.go`；
4. 计时与附件家族：`projection_timeline.go`、`thermocycler_block.go`、`image_compare_block.go`、`wb_membrane_block.go`。

---

### 3.6 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

> 定位：本文件为全部 33 个科学组件的生命周期父底座（各组件 5 表详规见 [`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)–[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)）。

| 约束维度 | 引用公理 | 契约要求 |
|---|---|---|
| 零静默覆写与草稿保护 | `SCI-002.5` | 逐模块 `RevSig` + `LastSelfHash` 抑制回声重建；用户在输入框输入 `0` 或暂态非法草稿（如 `"0."`）时严禁失焦清草稿或后台回退默认值 |
| 原子 `Label+Input` 防折行 | `SCI-001.1` | 全部带物理量纲输入框与单位标签必须原子 `NoShrink` 同行绑定，杜绝 `余量(%)` 等标签脱离单位或孤立折行 |
| 正文工作区冷静克制 | `SCI-005.2` | 全族内嵌卡片严禁刺眼红色警告条（统一中性 `RecessedWell + BorderSubtle`）、严禁多余菱形/绿勾装饰图标、严禁透出 `pantry://` 等内部协议 |

---

## 4. 内环：双层验收门禁（L1 + L2）
- [x] **L1 插入与防闪烁与表单稳定**：`TestFS005_InsertRendersImmediatelyZeroYAMLShock`、`TestFS005_SciBlockFormEditPerModuleEchoSuppressionZeroFocusLoss`、`TestFS005_DragSelectAcrossHeightDiffZeroFlicker`（`fs005_fs006_editor_test.go`）与 `TestNativeMD_BottomPaddingDragSelect1To2NoMutationAndPureClickEOF` 全绿。
- [~] **L1 真人填表全矩阵测试**：核心计算器与 `FS-2026-005` 生命周期已覆盖；其余 33 组件扩展交互矩阵随 `FS-2026-005A..F` 逐族落地。
- [x] **L1 静态门禁**：`check_ui_hygiene.py` & `check_mygo_vet.py` & `MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：全部核心计算器/孔板/表格填写真实数据后在 4 主题 × 4 视口（含本地 Windows 3.2K）`@2x` 截图逐张核查（确认 `余量(%)` 等零拆行错位）。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 底部 `+` 插组件直接出 YAML 源码；② 填细胞计数/梯度稀释表单极不稳定；③ `余量(%)` 与输入框拆行；④ 从 1 拖到 2 狂闪、拖到 3 才稳 | ① 插入后光标停 `CloseLine` 触发 `modTouched`；② `inlineBlocksRevSig` 全量重建子树丢焦；③ `Label` 与 `Input` 未原子成组；④ `H_view(520)≠H_src(280)` 拖拽期无迟滞锁引发 60Hz 正反馈震荡 | 全部 4 大类科学组件 + 表格 + Mermaid + 图片嵌入统一纳入防震荡与原子布局清扫 | 待落 `TestSciBlock_*` 6 项组合矩阵测试 | 升级中环为「八维契约（含六轴组合矩阵）」并立项本 RFC |
