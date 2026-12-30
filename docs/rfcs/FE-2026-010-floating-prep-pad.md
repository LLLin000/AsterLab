# [FE-2026-010] 悬浮备料速记本（`Alt+M` 跨视图浮窗、多页记录、Esc 退栈与焦点归位）

- **状态**：`Partially Implemented (W3 Shell PrepPad & Alt+M L1 Verified) · M2 Pending`（Wave 3 已将 PrepPad 提升至 `Shell` 顶层、补齐真实 `Alt+M` 全局热键与 `LayerStack` `TierPrepPad` 退栈/IME/焦点归位（`D1`）；`local_state.json` 跨重启持久化 `D3` 与快速领用 Undo 闭环 `D4` 待 M2）
- **模板类型**：纯前端 UI / 交互需求（`FE-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/materials_drawer.go`（2,384 行）
  - `AsterLab/prototypes/mygo-run/experiment_page.go`（`Alt+M` 注册 L1853、`RenderFloatingStenoPad` 挂载 L3882）
  - `AsterLab/prototypes/mygo-run/internal/shell/{shell.go, hotkeys.go, mobile.go}`
  - `AsterLab/prototypes/mygo-run/internal/labguide/materials.go`
  - `AsterLab/prototypes/mygo-run/internal/vault/local_state.go`
- **对标标杆**：Kokuyo Steno 立式线圈速记本（物理直觉） + Raycast Floating Notes（跨视图常驻呼出、`Esc` 丝滑退栈、绝不抢丢原焦点） + Obsidian 极简纸面克制
- **关联横切 RFC**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（便签一键转存 `> [!obs]` 回写 `.md` 仲裁） · [`XC-2026-003`](XC-2026-003-labops-single-truth-sync.md)（库存扣减与余量跨表面真源） · [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（`@试剂` 引用与就地领用） · [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（全局 `LayerStack` `Esc` 退栈与跨端焦点归位协议） · [`FS-2026-015`](FS-2026-015-pantry-reagents.md)（试剂库盒位聚光灯与库存扣减联动）

```yaml rfc-status
module: "日程与台面执行"
ceo_summary: "Alt+M 悬浮备料本已在 Windows 实机像素验收通过（#152 l2-08）；待 M2 补齐本地勾选持久化与倍率快扣（L1 仍 partial）。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: done
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "010:D3"
    question: "备料勾选状态与临时草稿持久化边界？"
    options:
      - "推荐：按文档 RelPath 存入非同步 local_state.json，绝不弄脏 .md"
      - "写入文档 frontmatter"
verified_commit: "5785b0f"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 6 步面包板交互流** | `[~]` W3 P0 已落地 | **已做（Wave 3）**：提升为 `Shell` 顶层跨视图浮窗（`PrepPadOpen`/`PrepPadPage`/`PrepPadPinned`/`PrepPadScratch`/`PrepPadBoundRelPath`）、接通真实 `Alt+M`（`doc.materials_steno`）全局热键、注册 `PrepPadLayerID`（`TierPrepPad = TierFloatingTool`）实现 IME 安全三步 `Esc` 退栈与 `RestoreFocusFor`、倍率缩放快速领用与 `emitStenoToast`（清空草稿带 Undo）、底栏避让（`D1`）。**待做（M2）**：`local_state.json` 持久化（`D3`）与快速领用 5s Undo（`D4`） | 2026-12-30 |
| **中环 · 八维完备契约（含六轴矩阵）** | `8/8` 已深审 | 定位 6 项精确源码缺口（宿主提升/真 `Alt+M`/`Esc` 竞争/IME 守卫/`Toast` 路由已修；跨重启持久化与快速领用倍率 Undo 待收尾） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 核心已通过 | `internal/shell/preppad_shell_w3_test.go`（`TestPrepPad_AltMToggleAcrossTabsAndRemembersPage` / `TestPrepPad_EscMultiStepUnwindAndFocusRestore` / `TestPrepPad_HigherTierLayerTakesPriorityOverPrepPad`）+ `internal/asterdoc` `TestFloatingStenoPad` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题（含 OLED 纯黑线圈与纸面对比度）3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **跨视图呼出与常驻（`Alt+M`）** | `experiment_page.go:1853-1858, 3881-3883` 已实现 Style A 线圈速记本、右缘竖排「材料」书签与 `Alt+M` 开关；`materials_drawer.go:780` 实现了移动端底部 Sheet 版本 | **根本架构局限：目前完全不是「跨视图浮窗」**！`Alt+M` 和 `RenderFloatingStenoPad` 仅挂载在单个文档标签页 `asterdoc.View` 内部：<br>① 切到储藏室（去 `-80°C` 冰箱找试剂！）、日历、主页或图库时，**速记本直接消失且 `Alt+M` 彻底失灵**；<br>② 在 P.2 点击「盒位聚光灯 (L)」跳去储藏室后，速记本瞬间没了，无法对照清单勾选「已备」或核对克数；<br>③ 文档暂无材料时（`len(rows)==0`）右缘书签被隐藏（`L606`），非文档页更无法用 `Alt+M` 打开草稿速算 | **P0** |
| **备料勾选、倍率与临时记录持久化** | `materials_drawer.go:147-185, 1794-1977` 已实现 P.1 双栏备料勾选、P.2 `×0.5 / ×1 / ×2 / ×5` 动态缩放与单行草稿速算输入框 | **纯内存易失**：`materialsCheckedMap`、`materialsScaleMap`、`stenoScratch` 全存在 `asterdoc.View` 内存里。关闭标签页、切换分屏或重启应用后，**已勾好的 8/10 备料进度和倍率全部清零**！且不支持自由多行台面速记便签（如临场记天平称量实数） | **P0** |
| **`Esc` 多层退栈、IME 保护与焦点归位** | `materials_drawer.go:345-372, 69-87` 已设计 3 层 `Esc` 退栈（草稿框失焦 → P.2 翻回 P.1 → 关闭速记本并 `restoreLastLiveEditorFocus`）与完整键盘流（`↑↓`/`Space`/`Enter`/`Tab`/`1–4`/`[` `]`/`L`） | **3 处真实焦点/退栈漏洞**：<br>① `materials_drawer.go:614` 注册全局 `ui.Shortcut(0, ui.KeyEscape, ...)`，当用户同时打开 `Ctrl+P` 命令面板、`Ctrl+O` 快切、右键菜单或模态对话框时，**与 Shell 全局 `Esc` 退栈链竞争，可能一次 `Esc` 同时关掉两层或吞掉外层弹窗 `Esc`**；<br>② `materials_drawer.go:1886` 在草稿框按 `Esc` **未检测中文 IME 组合态（`Composing()`）**，拼音输入按 `Esc` 取消候选词会误把输入框退焦；<br>③ 从日历/储藏室等非编辑器表面按 `Alt+M` 关闭后，`restoreLastLiveEditorFocus` 仅认 `liveEditors` 无法将焦点归还给原表面控件 | **P0** |
| **反馈提示与右键菜单规范一致性** | `materials_drawer.go:1163-1221, 1822-1856` 已提供右键「在储藏室定位 / 快速领用 1 份 / 复制用量 / 清空草稿」 | ① **`L1194, 1200, 1218, 1848` 绕过 `Shell.PushToast` 直接调用了 `c.AddToast(ui.Toast{...})`**，违背 `DESIGN_SYSTEM.md` §5 全局统一右上角半透明纸面轻提示规范；<br>② **右键「快速领用 1 份」（`L1185-1207`）未乘以当前所选倍率**（切 `×2` 仍只扣 `1×`），且点击即直接扣库存无「撤销」按钮，误点代价高；<br>③ 桌面端面板硬编码 `Bottom(20)`（`L674`），在 `960px` 宽下与编辑器底部浮动排版栏（`doc-ftb-rail`）有垂直重叠风险，且与 `DESIGN_SYSTEM.md` §3「右缘 `Top(15%)` 滑出」存在偏差 | **P1** |
| **桌面左右分屏（Split View）兼容** | 每个文档 Pane 各自独立渲染 `v.RenderFloatingStenoPad` | 左右分屏打开两份实验时，**左 Pane 也会在中间分割线旁贴出一枚竖排「材料」书签和浮窗**，视觉杂乱且与右 Pane 争夺 `Alt+M` | **P1** |
| **遗留死代码** | `materials_drawer.go:1981-2383` | 仍残留约 400 行已淘汰的旧右侧大纲折叠材料表 `RenderMaterialsSection`，存在双份渲染逻辑漂移风险 | **P2** |

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】`[x]` 已按推荐落地（W3）· 宿主提升：升级为 Shell 级「跨视图悬浮浮窗」**
   - **已落地**：`internal/shell/shell.go` 接管 `PrepPadOpen`/`PrepPadPage`/`PrepPadPinned`/`PrepPadScratch`/`PrepPadBoundRelPath`/`RenderPrepPad` 与真实 `Alt+M`（`doc.materials_steno`）热键，注册 `PrepPadLayerID` 至 `s.layerArbiter()`（`TierPrepPad = TierFloatingTool`），`Esc` 遵循 IME 优先 → 草稿框失焦 → P.2 → P.1 → 关闭并 `RestoreFocusFor` 归还焦点（见 `TestPrepPad_AltMToggleAcrossTabsAndRemembersPage`、`TestPrepPad_EscMultiStepUnwindAndFocusRestore`、`TestPrepPad_HigherTierLayerTakesPriorityOverPrepPad`）。
     - 始终自动跟踪「最近活跃的实验笔记」并在标题旁提供一枚极轻图钉（`钉选此实验`），钉选后无论切去**储藏室 `-80°C` 找管、主日历核对时间、还是主页**，速记本都保持悬浮不关闭，可边找试剂边勾选「已备」；
     - **`Alt+M` 在全应用任意表面 100% 生效**（无活跃实验笔记时默认直接打开草稿速算/便签页）。
   - **备选方案**：保留仅在文档页内可见，仅在跳转「盒位聚光灯」时以迷你只读悬浮条承接。
2. **【决策 D2】多页记录结构：保持 2 页（P.2 内嵌便携台面便签）还是扩为 3 页？**
   - **推荐方案 A（2 页主心智 + P.2 内嵌台面临时便签，推荐）**：
     - **`P.1/2 备料单`**：双栏 Gregg 格式（左 `材料 · 盒位` | 右 `浓度 · 用量`）+ 本地勾选进度；
     - **`P.2/2 配液与速记`**：上半区为选中试剂的 `×0.5 / ×1 / ×2 / ×5` 缩放配液与公式草稿速算；下半区提供安静的多行「台面临时便签」（可自由记天平称量实数、管号、批号），附低调操作「复制」与「转存为当前实验现场观察 `> [!obs]`」；
     - 优点：保持 `Tab` 一次即可在 2 页间往返的零思考成本，不增加翻页负担。
   - **备选方案 B（3 页独立翻页）**：`P.1/3 备料单` | `P.2/3 配液缩放与速算` | `P.3/3 多页自由速记便签（支持建多张临时纸页）`。
3. **【决策 D3】备料勾选状态与临时草稿的持久化边界**
   - **推荐方案**：按文档 `RelPath` 持久化至本地非同步状态 `.asterlab/local_state.json`（勾选清单、各试剂当前倍率、临时便签草稿），**绝不修改纯 `.md` 正文、绝不触发文件脏状态、绝不引发多端同步冲突**；并在 P.1 底部提供低调「清空勾选」入口（一键开启新一轮备料）。
   - **备选方案**：仅保留内存态，重启即清空。
4. **【决策 D4】右键「快速领用」倍率联动与撤销安全**
   - **推荐方案**：若用户在 P.2 将某试剂倍率调为 `×2`，右键菜单文案动态显示 **`快速领用（×2 · 200 µL）`**，扣减后经统一 `Shell.PushToast` 在右上角弹出含 **5 秒「撤销」** 按钮的轻提示，一键回退库存流水，零误扣风险。
   - **备选方案**：快速领用始终固定按 `1×` 扣减，需手动去储藏室改量。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **真正的「台面随身线圈本」**：科研人员写方案、去储藏室找盒位、看日历核对时间或执行 Run 时，按 `Alt+M`（手机点底栏「材料表」）一秒滑出，备料、查盒位、调倍率、速算、记零碎数字一气呵成；
2. **零打扰键盘流与无损退栈**：单手 `Alt+M` 呼出 → `↑↓` 选材 → `Space` 勾选 → `Enter`/`Tab` 翻页 → `1–4` 切倍率 → `L` 盒位聚光灯 → `Esc` 逐层优雅退栈并将焦点 100% 归还至呼出前的原控件（编辑器的原光标或储藏室的原列表项）；
3. **90/10 建筑感纸面美学**：浅色瓷面清晰利落，深色/OLED 纯黑下抬高纸面明度 + 顶光 1px 边线 + 钛灰装订线圈，绝不与暗底融成一片。

### 明确不做（Non-Goals）
- 不做成完整 Markdown 富文本编辑器或持久多文件夹笔记本（正式长期记录归 `.md` 笔记，速记本只承载「当前备料 + 临时速算 + 临场碎记」，可一键转存 `> [!obs]`）。
- 不把 KRT（期刊投稿 Key Resources Table）塞进悬浮速记本（KRT 保持由 `Ctrl+P` 唤出独立合规弹窗）。
- 不恢复已淘汰的右侧大纲底部折叠材料表（清理 `RenderMaterialsSection` 死代码）。

---

## 3. 外环：6 步面包板交互流（Places → Affordances → Connections）

| 闭环阶段 | 触点 / 界面位置 | 契约行为与连接 |
|---|---|---|
| **1. 入口触点与互斥** | ① 全应用任意表面快捷键 `Alt+M`；② 桌面主区右缘竖排书签（当前有活跃/钉选实验材料时轻柔显现）；③ 移动端底栏「材料表」按钮；④ 命令面板 `打开备料速记本` | 打开 `Ctrl+P` / `Ctrl+O` / 同步冲突等高优先级模态框时，速记本让出键盘拦截权但不销毁状态；全局唯一浮窗，左右分屏不重复渲染书签 |
| **2. 前置防呆** | 绑定实验检查（无活跃文档时直落草稿速算页）；快速领用前检查试剂库存与封存状态 | 若绑定实验为空白无材料笔记，按 `Alt+M` 仍可打开（默认展示空态引导 + 直达草稿速算按钮），绝不静默无响应 |
| **3. 过程反馈** | 弹性抽屉滑出动画（`theme.MotionDrawer`，`ReduceMotion` 下瞬时切换）；P.1 实时统计 `已备 X/Y`；P.2 键入配方（如 `50 mM Tris-HCl 100 mL`）微秒级即时计算输出称量克数/移液体积与最多 1 条安静安全提示 | 勾选、倍率切换与草稿输入均即时响应（`< 16ms`），绝不触碰或重算外层 `.md` 文档正文 |
| **4. 终态收敛** | ① 勾选/倍率/草稿异步防抖 `250ms` 写入 `.asterlab/local_state.json`；② 用户主动点「转存为现场观察」时原子写入绑定文档 `> [!obs]`（或当前活跃 Run 观察日志）；③ 关闭时严格归还焦点至 `prevFocusedElement` | 绝不把临时草稿静默写脏正式 `.md` 文件；关闭后键盘立刻回到呼出前的精确位置 |
| **5. ERP 可恢复错误** | 试剂在储藏室已被删（盒位失效）/ 库存不足导致领用失败 / 绑定文档被删除或重命名 | 通过统一 `Shell.PushToast` 给出克制中文提示；绑定文档重命名时跟随新路径，被删除时自动解除钉选并提示保留草稿不丢 |
| **6. 跨表面同步** | 备料速记本 ↔ 储藏室（盒位聚光灯联动 + 扣减库存实时刷新余量预警）↔ 科学笔记（正文增删 `@试剂` 实时更新 P.1 清单，转存观察同步落盘）↔ Run 台面执行 | 在储藏室补充或扣减试剂库存后，悬浮速记本内的余量与临期/不足轻提示同帧自动刷新 |

---

### 3.5 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2` / `SCI-001.3`（配液单位显式展示、移液/称量修约与跨量纲禁盲加）、`SCI-002.1` / `SCI-002.5`（倍率缩放联动领用与草稿零污染 `.md`）、`SCI-005.2`（严禁透出 `pantry://` 等内部 URI、P.1 零长篇危险说教、冷静中性反馈）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `PrepPadBoundRelPath` / `PrepPadPinned` | `Shell` 宿主状态 | 主面板露出（图钉微标） | 跨切储藏室/日历时保持悬浮不丢清单 |
| `materialQuickDeductSpec(row, mult)` | `materials_drawer.go` | 主面板露出（`×0.5 / ×1 / ×2 / ×5`） | 右键快扣必乘当前倍率并显精确数值+单位 |
| `stenoScratch`（配方草稿与便签） | `materials_drawer.go` | 主面板露出（P.2） | 仅存本地状态，未点「转存观察」绝不写脏 `.md` |
| `PantryID` / `pantry://` URI | 储藏室映射 | **明确不暴露** | 仅显示试剂名、批号与物理盒位 |
| `rawTI.Composing`（IME 守卫） | `materials_drawer.go` | 后台拦截 | 组合态 `Esc` 不失焦不退栈 |

3. **默认模式与台面心智声明**：`Alt+M` 默认打开 `P.1/2 备料单`（双栏 Gregg 备料清单，无绑定材料时直落 `P.2` 草稿速算）；P.2 默认 `×1` 倍率，切换倍率仅放大配方与快速领用建议量，绝不静默修改原实验文档。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 异常值行为 |
|---|---|---|---|
| 液体用量 | `µL` / `mL`（`tnum`） | `< 10 µL` 2 位、`≥ 10 µL` 1 位（`formatPipetteUL`） | 跨量纲（如 `mL` 与 `mg`）禁止盲加并给出中文原因 |
| 固体称量 | `mg` / `g`（`tnum`） | `formatMassBenchMG`（`< 1 mg` 提示改稀配） | 缺分子量 `MW` 显「未填 MW」，绝不默认填 `1` 或 `0` |
| 安全提示 | 单行安静微字 | 最多 1 条 | `Tris-HCl` 等常见缓冲液零误报浓盐酸 |

5. **真实湿实验台面演练（Bench Walkthrough）**：打开某加药实验按 `Alt+M` → 钉选 → 切去储藏室按 `L` 聚光灯寻 `-80°C` 管 → P.2 切倍率 `×2`（如 `100 µL → 200 µL`）→ 右键菜单显示「快速领用（×2 · 200 µL）」且附 5s `撤销` → 转存天平实测 `> [!obs]` 后原 `.md` 才落盘。

---

## 4. 中环：八维完备契约

### ① 解剖、Token 与 `8` 态有限状态机
- **几何解剖（桌面）**：宽 `clamp(296px, 34%, 332px)`，高度随内容自适应并夹紧于 `[220px, min(540px, winH*0.66)]`，锚定于主工作区右缘安全区（`Right: Spacing16`，`Top: max(64px, winH*0.15)` 且底部保证与底部浮条/状态栏留 `≥ 16px` 呼吸间隙）；顶部 9 枚装订孔与钛灰金属针（移动端 10 枚）+ 1px `SpecularRimTop`；P.1 采用 `Grow(7) | 1px greggDivider | Grow(5)` 经典双栏。
- **8 态覆盖**：
  1. `CollapsedWithBookmark`（有材料显示右缘书签）；
  2. `CollapsedHidden`（无材料隐藏书签，但 `Alt+M` 依然可呼出）；
  3. `OpenP1_Ideal`（备料双栏列表）；
  4. `OpenP1_Empty`（当前文档尚无材料 → 引导示例 + 一键切草稿速算）；
  5. `OpenP2_PrepFocused`（聚焦试剂配液卡片 + 倍率 + 盒位聚光灯 + 草稿速算 + 临时便签）；
  6. `OpenP2_ScratchOnly`（无绑定文档时的纯草稿速算/便签态）；
  7. `PinnedCrossView`（钉选状态跨切至储藏室/日历，标题栏显淡色图钉标识）；
  8. `ErrorRecoverable`（库存扣减失败 / 配方无法识别 / 缺分子量提示）。

### ② 命中、键盘流、IME 保护、`Esc` 统一退栈与焦点归位
- **纳入 Shell 全局层级 `Esc` 协调栈**（彻底废除 `materials_drawer.go:614` 独立抢占式 `ui.Shortcut(0, ui.KeyEscape)`）：
  ```
  最高优：模态对话框 / 同步冲突面板
    → 右键菜单 / 下拉 Popover
      → 命令面板(Ctrl+P) / 快速切换(Ctrl+O)
        → 图库灯箱 / 盒位详情弹窗
          → 悬浮备料速记本（内部再细分为 3 层）：
              1. 草稿/便签输入框聚焦中（且非 IME 组合态！）→ 输入框失焦回速记本
              2. 当前在 P.2 → 翻回 P.1
              3. 当前在 P.1 → 关闭速记本并精准归还焦点
  ```
- **IME 铁律**：在 P.2 草稿输入框与便签框中按下 `Esc` 时，必须先检查 `ui.Untrack(ti.Composing)`（若正在中文候选词组合态，**严禁消费 `Esc`**，交给 OS/IME 关闭候选窗！）。
- **通用焦点归位（Cross-View Focus Restoration）**：打开速记本瞬间通过 `prevFocus := c.FocusedElement()` 记录呼出前的真实聚焦元素（无论是文档编辑器、文件树、储藏室搜索框还是日历）；关闭时若 `prevFocus.Valid()` 则 `c.Post(func() { prevFocus.Focus(ui.FocusOptions{PreventScroll: true}) })`，绝不把光标甩丢或暴力滚动页面！

### ③ 防御式 MyGo 布局（4 视口 × 4 主题）
- **`3.2K`（200% 缩放）**：`332px` 宽舒适展示，线圈与双栏比例严格按 4px 栅格；
- **`1440×900`**：锚定主工作区右缘，自动避让展开的右侧伴随抽屉（位于抽屉左侧 `Spacing16` 处，绝不压盖右侧实时日程或 AsterNous 聊天输入区！）；
- **`960×640`**：宽度平滑收至 `296px`，高度按 `winH*0.66` 夹紧并启用内层 `ScrollView`，底部与编辑区浮动排版栏零重叠；
- **`402×874`（移动端）**：转为圆角底部 Sheet（`tok.Scrim` 纯黑遮罩），单行触控高 `≥ 44dp`，暗色/OLED 模式下使用抬高纸面 `tok.Elevated.Mix(tok.Text, 0.08)` + `tok.BorderStrong` 轮廓 + 亮边线圈，彻底杜绝与暗底融成一片；键盘弹起时 P.2 速算输入框平滑滚入可视区不被输入法遮挡。

### ④ 错误恢复与操作安全
- 右键「快速领用」触发后经 `Shell.PushToast` 展示 `已领用 <试剂> <量>（剩余 <余量>）[撤销]`，点击「撤销」调用储藏室逆向补回；
- 「清空草稿 / 清空勾选」亦附 3.5 秒轻量撤销，防手滑误清。

### ⑤ 文案与权威词汇红线
- 全组件零工程黑话（不出现 `PantryID` 内部编号、`CalcMode`、`steno`）；
- 安全提示严守 `PRODUCT_AND_UX.md` P5 铁律：P.1 列表零长篇危险说教，P.2 至多保留 1 条极安静的实用提示（且保持 `Tris-HCl` 零误报浓盐酸）；
- 数值与单位间严格 1 空格 + `tnum` 等宽数字。

### ⑥ 依赖 API、Shell 宿主契约与生命周期
- 所有提示统一改为调用注入回调 `OnNotify(kit.Toast)` → `Shell.PushToast`，**全面移除 `c.AddToast(...)` 直调**；
- 右键菜单统一对齐 `kit.ContextMenu`（内置安全三角与统一退栈）；
- 彻底删除 `materials_drawer.go:1981-2383` 遗留死代码 `RenderMaterialsSection`；
- 宿主状态收敛为 `Shell.StenoPadState`（关联 `BoundDocRelPath`、`Pinned`、`Open`、`Flipped`、`PrevFocus`），卸载/切换 Vault 时重置状态并加载新 Vault 的 `.asterlab/local_state.json`。

### ⑦ 横向兄弟组件清扫清单
- `materials_drawer.go`（桌面浮窗 + 移动端底部 Sheet）、`experiment_page.go`（移除局部挂载改接 Shell 宿主）、`shell.go`（全局 `Alt+M` 与 `Esc` 退栈协调）、`mobile.go`（底栏「材料表」一键呼出与暗色遮罩 `tok.Scrim`）、`pantry_shelf.go`（盒位聚光灯返回/联动更新余量）。

### ⑧ 六轴组合交叉矩阵（本 RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 跨视图切换（文档 → 储藏室聚光灯 → 日历）** | 在文档页打开并钉选速记本，按 `L` 跳储藏室盒位聚光灯：速记本持续悬浮不消失，可在储藏室边看盒位边勾选已备；在主页/日历按 `Alt+M` 均正常呼出 | `TestPrepPad_CrossViewPinAndAltM` |
| **× `Esc` 多层退栈 × 外层模态（`Ctrl+P` / `Ctrl+O` / 右键菜单）** | 速记本打开状态下按 `Ctrl+P` 开命令面板，按第 1 次 `Esc` 仅关命令面板（速记本保持打开），再按 `Esc` 逐层退草稿框 → P.1 → 关速记本 | `TestPrepPad_EscStackWithGlobalModals` |
| **× P.2 输入框中文 IME × 焦点精准归位** | 在 P.2 草稿框中文拼音组合中按 `Esc` 仅取消候选词不退焦；全部退出关闭后焦点 100% 归还呼出前元素（编辑器原字节光标不动、无页面跳滚） | `TestPrepPad_IMEAndFocusRestore` |
| **× 桌面左右分屏 + 展开右侧抽屉（实时日程 / AsterNous）** | 左右分屏全窗口仅 1 枚书签、1 个浮窗；右侧抽屉展开时浮窗自动左移贴齐主区右缘，零压盖右侧抽屉内容与底部浮动排版栏 | `TestPrepPad_SplitViewAndRightDrawerNoOverlap` |
| **× 本地持久化 × 重启恢复 × 纯 `.md` 零污染** | 勾选 3/5 材料、设 `×2` 并写临时便签后重启应用：状态完整恢复，原 `.md` 文件 SHA-256 1 字节未改；点击「转存观察」才原子追加 `> [!obs]` | `TestPrepPad_LocalPersistZeroMdPollution` |
| **× 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题（含 OLED 纯黑）** | `960px` 下 296px 卡片双栏零截断溢出；`402dp` 手机 OLED 纯黑下纸面/线圈/亮边对比度清晰、行高 `≥ 44dp`、`tok.Scrim` 遮罩正确 | `TestPrepPad_4ViewportsAndOLEDContrast` |

---

## 5. Prototype 交付与分阶段里程碑

- **Phase 0（Prototype 先行）**：交付 Shell 级悬浮速记本原型，演示「文档页 `Alt+M` → 钉选 → 按 `L` 跳储藏室仍常驻悬浮 → 勾选/调 `×2` 快速领用带撤销 Toast → `Esc` 3 层退栈归还焦点」。
- **Phase 1（P0 宿主提升与退栈/焦点修复）**：将挂载点与 `Alt+M` 提至 `Shell` 顶层 Overlay；接入 Shell 统一 `Esc` 栈；修复 P.2 草稿框 IME `Esc` 判断与通用 `PrevFocus` 焦点归位；接入 `.asterlab/local_state.json` 持久化。
- **Phase 2（P1 规范收敛与体验打磨）**：全部 Toast 改走 `Shell.PushToast`；快速领用联动当前倍率并带 5s 撤销；P.2 补齐多行「台面临时便签」与一键「转存为 `> [!obs]`」；清理 `RenderMaterialsSection` 400 行死代码；调整桌面定位避开底部浮条与右侧抽屉。

---

## 6. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 机器下限**：
  - 6 项六轴组合测试在 `go test -race -count=1 ./...` 100% 通过；
  - `python scripts/ci/check_ui_hygiene.py` & `python scripts/ci/check_mygo_vet.py` **0 违规**（确认 0 处 `c.AddToast` 违规与 0 处硬编码色值）；
  - `MYGO_CHECK_DAMAGE=1` 验证翻页、勾选、草稿打字帧渲染无脏区异常。
- [ ] **L2 像素上限**：
  - 在 `3.2K / 1440 / 960 / 402` × `默认 / 暖纸 / 柔暖 / 纯黑` 下 `@2x` 实机截图审验：P.1 双栏对齐、P.2 缩放/速算/便签、储藏室跨视图悬浮态、分屏零双书签、OLED 纯黑高对比纸面与线圈。

---

## 7. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 / 审计发现 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 切去储藏室/日历速记本消失且 `Alt+M` 失灵；② 重启后备料勾选全丢；③ 全局 `Esc` 与 `Ctrl+P` 竞争、草稿框 `Esc` 未判 IME；④ 绕过 `Shell.PushToast`；⑤ 分屏出双书签；⑥ 快速领用无视倍率 | 速记本挂在单文档 `asterdoc.View` 内部而非 `Shell` 全局层；状态全存 View 内存；独立注册 `ui.Shortcut(Esc)` | 同步清理 `experiment_page.go`、`shell.go`、`mobile.go` 及 `RenderMaterialsSection` 死代码 | 待落 `TestPrepPad_*` 6 项组合矩阵测试 | 立项 `FE-2026-010` 原子活 RFC |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 Shell 级 PrepPad 与 `Alt+M` 落地**：`internal/shell/shell.go` 接管宿主状态、绑定真实 `Alt+M` 全局热键（关闭 `XC-2026-010` 缺口）、注册 `PrepPadLayerID` 至 `layerArbiter()` 并路由全局 `Esc` / `AnyModalOpen()`；`internal/asterdoc/materials_drawer.go` 补 `rawTI.Composing` IME 守卫、`materialQuickDeductSpec(row, mult)`、`SetStenoToastHandler`/`emitStenoToast` 与底部工具栏避让（`Spacing48+Spacing16`） | — | `internal/shell/shell.go` / `internal/asterdoc/materials_drawer.go` | `TestPrepPad_AltMToggleAcrossTabsAndRemembersPage`、`TestPrepPad_EscMultiStepUnwindAndFocusRestore`、`TestPrepPad_HigherTierLayerTakesPriorityOverPrepPad`、`TestFloatingStenoPad` | `D1` 标 `[x]`；状态升为 `Partially Implemented (W3 Shell PrepPad & Alt+M L1 Verified) · M2 Pending` |
