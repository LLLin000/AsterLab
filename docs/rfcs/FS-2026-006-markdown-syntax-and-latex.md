# [FS-2026-006] 纯 `.md` 活文档全量 Markdown 语法（对标 Obsidian）+ 极简 LaTeX + `<step>` 边界标准记录表

- **状态**：`Merged on main · L1 Verified`（合入基线 `AsterLab@697063d`；22 项 Markdown 语法 + 等高网格 + 极简 LaTeX + `<step>` 6px 底界收口 + 全仓「等待」术语统一已全绿通过 `-race` / `hygiene` / `mygo vet`）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：`AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, live_md_fast.go, live_latex.go, calc_latex.go, inline_live.go, view.go}` + `internal/shell/{calendar*.go, right_drawer.go}` + `AsterCore/vizui`
- **对标标杆**：Obsidian Live Preview（全量 GFM + Obsidian 语法一致行为、等高行距、极简斜体变色 LaTeX 编辑态）+ Notion（清晰无框容器边界）
- **关联横切协议**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（纯 `.md` 外科补丁写回与 IME 安全）、[`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（`![[img.png]]` / `![alt](img)` 嵌入路径与哈希归档）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（封存后正文与 `<step>` 只读锁）

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "22 项 Markdown 语法、极简 LaTeX、等高行与「等待」术语统一已合入主干并通过 L1，待真机签收。"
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
| **外环 · 业务与纯 `.md` 真源闭环** | `[x]` 已落地 | 22 项语法全覆盖 + `<step>` 6px 收口底界与 3 路径退出 + 「等待」权威词汇全仓统一 | 2026-12-29 |
| **中环 · 八维完备契约（含六轴组合矩阵）** | `8/8` 已落地 | 移除空行 `0.52×` 压缩、升级 `activeLineDecorFingerprint`（H1–H6/列表）、透明 Math Serif `Height(Fill)` 基线居中与 `TokenRegexp` 极简编辑态、全 13 类 Callout、1–3 级引用、安全 HTTP/HTML/Tag/转义/注释与 `![[note]]` 防环嵌入 | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 通过 | `TestFS006_*` + `TestFS003_MermaidBlockInlineRenderAndUnfold` + `internal/asterdoc` 全包 `-race -count=1` 全绿；`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` `go=0/nativeUI_critical=0` | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | 全语法样本文档（含 LaTeX/列表/代码块/Callout/Step）4 主题 `@2x` 真机（含本地 Windows 3.2K）审验 | 2026-12-30 |

---

## 1. 背景、核心目标与 Non-Goals

### 本轮必须根治的 5 项实机体验问题
1. **术语修正**：全 UI 将与「人工操作」相对的状态统一改为 **「等待」**（彻底清理 10+ 处「孵育 / 等待孵育 / 孵育空档」误用；保留正文自然语言识别词典）。
2. **全行等高网格**：已删除 `0.52×` 空行压缩（见 `live_markdown.go:1799` 注释锁定），保证空行与正文行等高，自由排版不跳动。
3. **无序/有序列表完全对齐 Obsidian**：已修复编辑行圆点渲染、升级 `activeLineDecorFingerprint`（`live_md_fast.go:340` 纳入 H1–H6 与列表装饰指纹）以及回车续行/编号递增/空项退出/`Tab`/`Shift+Tab` 缩进。
4. **LaTeX 极简且排版准确**：编辑 `$...$` / `$$...$$` 时**不做浮动预览气泡**（零视觉负担），仅做**斜体 + 柔和主题色染色**；闭合离开后原地渲染为**无灰框透明纸面、`TextProse × 1.05` Math Serif、严格垂直居中贴合基线**（修复 `Height(Fill)` 缺失导致的上标漂移与灰底尾巴），并补齐多行 `$$\n...\n$$` 块级公式。
5. **`<step>` 零歧义进出与 ```` ```asterlab ```` 角色正交**：步骤底部左侧细线加 6px 收口微横杠标示底界；定死 3 条离开路径（尾行 `↓` / 任意行 `Ctrl+Enter` / 点底界外空白）；废弃旧 ```` ```asterlab kind: step ````，确保 `<step>`=容器、```` ```asterlab ````=原子科学对象绝对正交。

### 明确不做（Non-Goals）
- 标签系统本轮仅落 `#标签` / `#课题/子标签` 的语法解析与极轻行内胶囊渲染（与 `# ` 标题严格零冲突），侧栏标签树与全库标签筛选留待下一期慢慢完善。
- 不做 LaTeX 编辑期浮动预览弹窗（尊重极简克制偏好）。

---

## 2. 外环：统一 8 列 Markdown & 科研语法标准记录表（权威单一清单）

> 以后每新增或调整任何语法，**必须先更新本表**，确保触发、编辑态、渲染态、键盘流、右键、转义与回归用例 8 列无一遗漏。

| # | 语法类别与写法 | 触发与容错 | 编辑态（光标在 token 内） | 渲染态（光标离场） | Enter / Tab / Backspace | 右键专属项 | 边界与转义规则 | 回归用例 ID |
|---|---|---|---|---|---|---|---|---|
| 1 | **标题 H1–H6**<br>`# ` … `###### ` | 行首 1–6 个 `#` + 空格 | 展开 `#` 源码，保持标题字号字重 | 隐藏 `# `，按 H1–H6 阶梯渲染 | 空标题 `### ` 按 `Enter` 清前缀回归普通行 | `段落 ▸ H1–H6` | `\#` 转义不触发；`#标签`（无空格）不触发标题 | `TestMD_HeadingsH1ToH6` |
| 2 | **粗体 / 斜体 / 粗斜体**<br>`**b**` `__b__` `*i*` `_i_` `***bi***` | 成对闭合即识别 | 光标在 token 内展开定界符并保持粗/斜样式 | 隐藏定界符，Token 级折叠 | `Ctrl+B`/`Ctrl+I` 选区包裹/取消 | 顶部快捷栏 `B` / `I` | 词内下划线 `a_b_c` 不误触发斜体；反斜杠 `\*` `\_` 转义忽略 | `TestMD_EmphasisAllVariants` |
| 3 | **删除线 / 高亮 / 行内代码**<br>`~~del~~` `==mark==` `` `code` `` | 成对闭合 | 展开定界符，保留淡底色 | `~~` 删除线；`==` 柔和暖琥珀高亮底；`` ` `` 淡底等宽体 | — | 顶部快捷栏 `==` | 行内代码内一切 Markdown/公式/双链均不解析 | `TestMD_StrikeHighlightCode` |
| 4 | **Obsidian 隐藏注释**<br>`%% 注释 %%`（支持单行/多行） | 成对 `%%` | 展开源码并淡灰斜体显示 | 渲染态完全隐藏不占版面（导出时过滤） | — | — | 代码块与行内代码内不触发 | `TestMD_Comments` |
| 5 | **反斜杠转义**<br>`\*` `\#` `\-` `\$` `\[` `\\` | 反斜杠 + ASCII 标点 | 展开完整 `\*` 源码 | 隐藏 `\`，仅显示字面标点字符且不触发语法 | — | — | 仅对 CommonMark 标点集生效，不破坏 LaTeX 内 `\frac` | `TestMD_BackslashEscapes` |
| 6 | **无序列表**<br>`- ` `* ` `+ `（支持多级缩进） | 打完 `- ` 瞬间即渲染 | 光标在前缀后保持 `•` 渲染；光标退入 `[0, prefixEnd)` 或拖选时展开 `- ` | 实心圆点 `•`（2 级起 `◦`）+ 24px/级视觉缩进 | 非空项 `Enter` 续同级 `- `；空项 `Enter` 退一级或顶层清空；`Tab`/`Shift+Tab` 增减缩进 | `段落 ▸ 无序列表` | `activeLineDecorFingerprint` 必须纳入列表指纹 | `TestMD_UnorderedListFull` |
| 7 | **有序列表**<br>`1. ` `2. `（支持多级缩进） | 打完 `1. ` 瞬间即渲染 | 同上（光标在前缀后保持 `tnum` 编号） | 等宽数字 `1.` + 缩进 | 非空项 `Enter` 自动递增 `2. `；空项 `Enter` 退级/清空；`Tab`/`Shift+Tab` 缩进 | `段落 ▸ 有序列表` | 支持任意起始数字递增 | `TestMD_OrderedListFull` |
| 8 | **待办清单**<br>`- [ ] ` / `- [x] ` | 打完 `- [ ] ` 瞬间渲染 | 光标在前缀后保持可点击复选框 | 14px 光学方框（移动端 18px） | `Enter` 续 `- [ ] `；空项 `Enter` 清空；`Tab`/`Shift+Tab` 缩进 | `转为 ▸ 待办` | 兼容无尾空格 `- [ ]文字` | `TestMD_TaskListIndentAndEnter` |
| 9 | **标准外部链接**<br>`[标题](https://...)` | 标准 Markdown 链接 | 光标在 token 内展开源码 | 隐藏 `[](url)` 仅显示带克制底线的 `标题`，`Ctrl+Click` 用系统浏览器打开 | 选区上 `Ctrl+V` 粘贴 URL 自动包裹为 `[选区](url)` | `打开` / `复制链接` / `取消链接` | 仅放行 `http`/`https`/`mailto`（防 `javascript:`） | `TestMD_StandardHTTPLinks` |
| 10 | **双链与锚点**<br>`[[note]]` `[[note\|alias]]` `[[note#h]]` | `[[` 触发补全 | 展开源码 | 渲染轻量链接文字/胶囊；`Ctrl+Hover` 弹页面预览卡片（见 `FE-2026-004`） | `Ctrl+Click` 打开；`Ctrl+Shift+Click` 分屏 | `预览页面` / `打开` / `分屏` / `取消链接` | 不在代码块内触发 | `TestMD_WikiLinksAndAnchors` |
| 11 | **图片与笔记嵌入**<br>`![[img.png]]` `![alt](img)` `![[note]]` | 独立行嵌入 | `↑`/`↓` 进入或右键编辑源码 | 图片渲染无框卡片+灯箱；`![[note]]` 渲染紧凑只读引用卡片（防循环嵌套） | 拖拽跨块遵循 `FS-2026-005` 防震荡契约 | 图片右键 / 放大 | 自引用或循环 `A→B→A` 阻断并诚实提示 | `TestMD_ImageAndNoteEmbeds` |
| 12 | **围栏代码块**<br>```` ```lang ... ``` ```` | 3+ 反引号 | 展开原始代码，语言关键字着色 | 渲染浅纸底代码卡片 + 右上角语言角标 + 悬停一键 `复制` 按钮 | 块内 `Tab` 缩进；`Ctrl+Enter` 跳出块外 | `复制代码` | 未闭合围栏不吞噬后续全部编辑能力 | `TestMD_FencedCodeBlocks` |
| 13 | **行内 LaTeX**<br>`$E = mc^2$` | 成对 `$`（跳过货币如 `$10`） | **极简无浮卡**：仅斜体 + 柔和主题色染色，一眼可知在打 LaTeX；闭合 `$` 后输空格/`→` 即折叠 | **透明无灰框**、`TextProse×1.05` Math Serif、`Height(Fill)` 严格垂直基线居中、精准字宽零尾巴 | 不需回车即折叠；`←` 进入尾部立刻展开源码 | `编辑源码` / `复制 LaTeX` / `转块级公式` | `\$` 转义；行内代码内不触发 | `TestMD_InlineLatexBaselineAndTint` |
| 14 | **块级 LaTeX（单行 & 多行）**<br>`$$...$$` / `$$\n...\n$$` | 单行或多行 `$$` 围栏 | 源码斜体 + 柔和染色（无额外浮卡） | 居中出版级 2D 数学排版 `editor.Block`（分数、根号、上下标、求和/积分符号） | 下方 `↑` / 上方 `↓` 展开源码；拖拽遵循防震荡契约 | `编辑源码` / `复制 LaTeX` / `转行内公式` | 未闭合 `$$` 仅作源码提示，不吞后续正文 | `TestMD_MultilineDisplayLatex` |
| 15 | **引用与嵌套引用**<br>`> ` / `>> ` | 行首 `>` 链 | 展开 `>` 源码 | 左侧 1–3 层清晰竖条（每层 3px + 10px 间距） | `Enter` 续同级 `> `；空 `> ` 按 `Enter` 退出一层 | `转为 ▸ 标注块` | 支持内部混排列表/公式 | `TestMD_NestedBlockquotes` |
| 16 | **Callout 标注块（全 13 类 + 别名）**<br>`> [!type][+-] 标题` | 覆盖 `note/abstract/info/todo/tip/success/question/warning/failure/danger/bug/example/quote` 及全部 Obsidian 别名 | 光标在标题行展开源码 | 柔和纸面色调左竖条 + 图标 + 可折叠三角 | `Enter` 续 `> ` | 切换类型 / 折叠 | 默认不强占过多垂直空间 | `TestMD_Callout13Types` |
| 17 | **行内标签（一期基础）**<br>`#水凝胶` `#课题/水凝胶` | 空白后 `#` + 非空白非纯数字标签字符 | 展开源码 | 极轻纸面小胶囊（`tok.Fill2` 淡底 + `tok.TextMuted`，绝不刺眼） | — | — | 与标题 `# `（有空格）、URL 锚点 `#sec`、十六进制色 `#fff` 严格隔离 | `TestMD_InlineTags` |
| 18 | **内联学术 HTML**<br>`<sup>` `<sub>` `<br>` `<kbd>` | 成对闭合或 `<br>` | 展开标签源码 | `H<sub>2</sub>O` 真下标、`Ca<sup>2+</sup>` 真上标、`<kbd>` 键帽、`<br>` 换行 | — | — | 严禁执行 `<script>` / `on*` 事件属性 | `TestMD_AcademicInlineHTML` |
| 19 | **分隔线 & 批注 & 等高空行**<br>`---`、`[^1]`、空行 | 原有支持 + 删除 `0.52×` 压缩 | 空行与其他正文行**严格等高** | 1px 细线 / 上标批注徽章 / 等高空行 | — | — | 空行高度误差必须 `< 0.5px` | `TestMD_UniformLineHeight` |
| 20 | **实验步骤容器**<br>`<step [day/at/duration/mode]>...</step>` | `/step` / 右键 `转为步骤` | 开闭标签按需展开；步骤内左侧虚线底部带 **6px 收口微横杠** 明确底界 | 无框 Z1 排版 + 右侧微胶囊（`等待` 非 `孵育`）；与 ` ```asterlab ` 严格正交（废弃 `kind: step`） | **3 条确定退出**：① 尾行按 `↓`；② 任意行 `Ctrl+Enter`；③ 点收口线外空白 | 仅步骤内出现：`时间与时长` / `切换 人工 / 等待` / `解散步骤` | 开标签后默认保留清晰换行以兼容 CommonMark；嵌套科学块在末行时共享边界状态机 | `TestMD_StepExitAndNesting` |
| 21 | **GFM 表格** | 详见 [`FS-2026-002`](FS-2026-002-gfm-table-editor.md) | 原地单格直编 | 印刷级交互表格 | Excel 级 8 键流 | 行/列/TSV/源码 | `\|` 转义与管道符自动对齐 | `TestGFMTable_*` |
| 22 | **Mermaid 图 & 科学组件** | 详见 [`FS-2026-003`](FS-2026-003-mermaid-native-engine.md) & [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) | 围栏展开源码 | GPU 矢量图 / 科学交互卡片 | 插入即渲染 + 拖拽零闪烁 | 对象专属菜单 | 零脚本执行 + 安全上限 | `TestMermaid_*` / `TestSciBlock_*` |

---

## 3. 中环（八维完备契约关键点）
- **权威词汇红线**：同步把 `ActionWait` 全仓 UI 文案统一为 **「等待」**（`inline_live.go`、`view.go`、`calendar.go`、`calendar_day_view.go`、`right_drawer.go`），并在 `scripts/ci/check_ui_hygiene.py` 新增禁用词检查（拦截非测试 UI 中出现 `等待孵育` / `孵育空档`）。
- **六轴组合校验**：
  - 列表项内含行内公式 `$E=mc^2$` + `**粗体**` + `[[双链]]` 组合混排不互相吞字符；
  - `<step>` 内写 `- ` 无序列表、`- [ ] ` 待办、多行 `$$` 公式与 ` ```asterlab ` 块，退出路径不互相打架；
  - 中文 IME 组合输入期间输入 `#` / `-` / `$` / `*` 不吞字、不提前折叠。

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 契约要求 |
|---|---|---|
| 科学公式与符号保真 | `SCI-001.1`, `SCI-004.1` | LaTeX 行内 `$...$` / 块级 `$$...$$` 渲染与源码严格 1:1 往返，希腊字母（`µ`、`Δ`、`α`）、上下标 `<sup>`/`<sub>` 与单位不丢失或错位 |
| 术语与语法修复克制 | `SCI-005.2` | `ActionWait` 全仓统一为「等待」（CI 禁用「等待孵育 / 孵育空档」）；`待语法闭合` 仅在正文工作区左下角以单一冷静胶囊呈现，禁止顶/底双重复与红色警示框 |

---

## 4. 内环：双层验收门禁（L1 + L2）
- [x] **L1**：`TestFS006_TerminologyUniformLinesAndMinimalistLatex`、`TestFS006_Full22ItemMarkdownMatrix`、`TestNativeMD_TaskListEmptyAndTightCJKAndEnterContinuation`、`TestNativeMD_StepNativeExitDownArrowOnly`、`TestNativeMD_3ATokenLevelLivePreview`、`TestNativeMD_IMEIsolationAndUTF8Safety`、`TestMD_10KLines_PerfReportAndParity` 全绿（含术语红线 Lint）。
- [ ] **L2**：构造一份包含全部 22 项语法的「全语法综合检阅笔记」，在 4 主题 × Desktop/Mobile（含本地 Windows 3.2K）下 `@2x` 截图逐项核验（重点检查 `$E=mc^2$` 基线居中无灰框、空行等高、`<step>` 收口线清晰）。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 真机现象 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | ① 空行缩窄；② `- `+回车不渲染；③ LaTeX 变小浮上标带灰框且回车才渲染；④ `<step>` 退出抽象；⑤ `等待` 写成 `孵育` | ① `0.52×` 硬编码压缩；② 列表关在 `!isActive` + 指纹漏算 + Enter 未处理；③ 字号用 `TextBody-0.5` + 缺 `Height(Fill)` + 灰底胶囊；④ 缺底部视觉收口与 `Ctrl+Enter`；⑤ UI 枚举词典未统一 | 全仓 5 文件清理「孵育」UI 状态标签 | 22 项对抗式语法测试 + 术语 Lint | 建立唯一 8 列权威语法标准记录表 |
