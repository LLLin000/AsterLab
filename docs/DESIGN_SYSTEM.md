# AsterLab 视觉与交互设计系统（权威文档）

本文件取代原 `DESIGN.md`、`docs/product/design-system.md`、`docs/product/design-system-v2.md` 及 `docs/handbook/design-system.md`，是全部 UI 视觉 Token、几何语言、组件规范与物理动效的**唯一权威来源**。

---

## 1. 单一 Token 源与零字面量铁律

全部颜色、字号、间距、图标尺度、圆角与控件高度必须取自 `internal/theme/theme.go` 的 `theme.GetTokens(c.Theme())`（底层同源于 `AsterUI/tokens`）。活跃 UI 包内严禁出现 `ui.Hex`、`FontSize(数字)`、非零 `Padding(数字)`、`Radius(数字)`，由 `python scripts/ci/check_ui_hygiene.py` 强制门禁（活跃包必须 **0 违规**）。

| 类别 | 唯一来源 | 规范取值 |
|---|---|---|
| **字号（12/13/14 宪法）** | `tok.TextPage/Section/Prose/Body/Data/Meta` | Chrome 统一 `13px`（`TextBody`/`TextData`），文件树与设置页 1:1 校准为 `12px`（`TextData` 跟随全局缩放倍数），正文 `14px`（`TextProse`），元信息 `12px`（`TextMeta`），页面大标题 `20px`（`TextPage`）；数值一律配 `FontFeatures("tnum")` |
| **间距（严格 4px 栅格）** | `tok.Spacing4/8/12/16/20/24/32/48` 或 `t.Space(n)` | 顶层块间距 `Spacing16`；模块内部 `Spacing12`；行内/控件间距 `Spacing8` / `Spacing4` |
| **图标（偶数光学对齐）** | `tok.IconSm(14) / IconMd(16) / IconLg(18)` + `IconBoxSize(20)` | 列表/行内/标题图标统一走 `kit.IconBox`，保证不同宽高比矢量图标视觉居中 |
| **圆角（四档同心几何）** | `ControlRadius(8)` / `PanelRadius(14)` / `DialogRadius(18)` / `PillRadius(999)` | 嵌套内圆角必须用 `tok.InnerPanelRadius(pad)` / `theme.ConcentricRadius(outer, pad)`（`max(2, R_outer - pad)`），禁止内外同值 |
| **控件高度** | `tok.ButtonHeight` / `tok.InputHeight` / `tok.RowHeight` | 顶栏 `44px` + 胶囊 `28px` 居中，上下保留 `8px` 瓷面呼吸留白 |

---

## 2. 色彩体系：C1 单色瓷面 + 精密仪器信号色（90/10 层级）

90% 中性黑白灰纸面（Porcelain Mist 浅色 / Obsidian Liquid 深色）+ 10% 克制单色 `Accent` 与信号色，禁用紫色/霓虹渐变与重阴影。

| 层级 | Token | Light (`paper`) | Dark (`paper`) | 用途 |
|---|---|---|---|---|
| 表面阶梯 | `Canvas / Surface / Elevated / SelectedRow` | `#F4F4F3 / #FFFFFF / #F7F7F5 / #E9E9E7` | `#0E0E10 / #131316 / #1A1A1E / #222227` | 纸面、卡片、凹槽、选中行；配 `Fill1..4` 与 `Line1..4` 发丝线 |
| 文字层级 | `Text / TextMuted` | `#141416 / #6E6E73` | `#F2F2F4 / #888890` | 靠字重与灰阶区分层级，不靠彩色文字 |
| 主强调 & 信息色 | `Accent / AccentHover / InfoText` | `#18181B / #27272A / #18181B` | `#EAEAEF / #FFFFFF / #EAEAEF` | 每屏唯一 Primary CTA；默认 `paper` 预设采用单色钛灰，0% AI 蓝 |
| 信号色 | `Success / Warning / Danger` | `#2E6F4E / #B84323 / #B83B37` | `#52A67A / #E06B4D / #F47B76` | 语义状态与警示，软底无硬边框 |
| 顶光与暗房 | `SpecularRimTop` / `HairlineDivider` / `Darkroom*` | 1px 顶光边线（`ApplyTopLitBorder`）与中性无彩色 OLED 纯黑暗室（`#000000`） | 同左 | 实体仪器质感与低眩光暗室使用 |

**外观主题命名与极简原则**：
- 所有用户可见外观主题一律采用**朴素直观中文名**（`默认 / 暖纸 / 柔暖 / 冷灰 / 纯黑`），严禁出现晦涩参数名或非主流命名（已明确废弃 `630nm 暗室红` 命名，暗室预设统一为 DaVinci/Capture One 风格中性无彩色 OLED 纯黑）。
- **桌面三栏统一悬浮圆角岛**：左「实验库」、中「主工作区」、右「伴随抽屉」统一 `12px` 圆角悬浮岛 + `8px` 桌面留白沟槽，消除直角撞圆角；外侧 `40px` 图标轨无框贴桌。
- **半透明磨砂玻璃浮层规范**：命令面板（`Ctrl+P`）、快速切换（`Ctrl+O`）与设置面板统一采用真实 GPU 模糊 `ApplyPanelGlass` 配高不透明度瓷面底色（如 `SidebarBackground.Alpha(0.86)` / `Canvas.Alpha(0.92)`），彻底杜绝未模糊底色导致的文字透底重影。
- **图库视觉一致性**：实验图库（`TabGallery`）直接继承当前主题的原生纸面画廊视觉，严禁强加独立黑色背景割裂整体风格。

**唯一允许的具名科学调色板**（定义于 `internal/theme/theme.go`，禁止在调用点散写色值）：
- `theme.CategoricalPalette(dark)` / `theme.CategoricalColor(key, dark)`：8 色无障碍实验室分类色（分组/因子/样本）。
- `theme.GradientRampColor(tNorm, dark)`：连续单调浓度梯度色阶。
- `theme.WellRoleColor(role, dark)`：孔位角色语义色（`sample`/`standard`/`blank`/`edge_pbs`/`vehicle`/`positive_control`/`negative_control`/`ntc`）。

---

## 3. 排版、去框化与几何化组件语言

- **纸面正文与 Z1 零缩进单轴排版（预设 1 行距 × 预设 4 极简风）**：
  - 普通 Markdown 正文（`LineHeight = 1.65`）直接铺在 `tok.Canvas` 纸面上，零外边框、零卡片底色。
  - **视觉重心绝对锁死在 `0px` 左轴**：文档大标题、属性条、H1/H2/H3/H4 步骤标题与步骤正文严格左对齐，**彻底取消步骤缩进与左侧竖导轨**。
  - **原生同基线步骤编号与紧凑节奏**：`1.`、`1.1`、`1.2.1` 使用同文本流原生编号（零基线偏移）；遵循 Gestalt 邻近律，步骤标题与紧随正文间距压缩至 `4–5px`，段间保留清晰呼吸留白；折叠三角、`D+` 跨天胶囊与 `⏱` 仅悬停显现。
  - **分隔线归还用户控制**：严禁为 H2/步骤自动渲染水平分隔线；分隔线仅由用户在 Markdown 中显式书写 `---` 产生。
- **风格 A 悬浮「备料速记本」（Steno Pad）视觉规范**：
  - 模拟立式线圈速记本（Kokuyo Steno）：顶部 9 枚居中装订线圈、纸面中轴双栏分隔线（左 `材料 · 盒位` | 右 `浓度 · 用量`）、支持翻页切至独立配液页。
  - 桌面端从文档主区右缘约 `Top(15%)` 滑出（宽 `296–332px`，不遮挡顶栏与文档属性）；移动端暗色模式下必须使用抬高明度的深灰纸面 + 清晰亮边轮廓 + 钛灰线圈 + `0.68` 深色遮罩，杜绝与暗底融成一片。
- **去大框套小框**：同类行放入单个容器并用 `1px` `tok.Line1`/`tok.HairlineDivider` 分隔；嵌套在 `step@1` 内的子块自动省略外层重框；宽表格（如分组表/矩阵表）必须包入横向 `ScrollX` + 顶层卡片 `Overflow(Clip)`，严禁内容飞出卡片边界。
- **几何化优先（少文字多几何）**：
  - 时间排班采用 **GPU 绘制的 24h 昼夜带 / 跨天节点标尺**（实心胶囊=人工操作，半透描边=等待，琥珀点=夜间触点，水平拖拽直接推移启动时间），禁止按钮墙和纯文字清单。
  - 状态采用 `geo.StatusGlyph` / `geo.ProgressRing`；数值配比采用比例条与坐标标尺。
  - **Layer-2 直接几何操控原语（`AsterUI/geo/interact`）**：统一复用 `ScrubTrack`、`AxisHandle`、`InlineExact`、`ClusterHandle`、`CurveNode`、`RadialDial`、`MatrixBrush`、`ArcConnect`、`VernierScrubRail`（`Shift = 0.1×` 精调、`<= 6px` 阻尼墙）。
- **组件唯一语义与右键收敛**：主/次按钮用 `components.Button`；图标按钮用 `components.IconButton` + `lucide.*`；右键与级联菜单**强制统一调用 `kit.ContextMenu` + `m.Submenu`**（内置安全三角区与防误关延时，禁止直接调用 `components.ContextMenu`）；对话框用 `components.Dialog`；「发给 AsterNous 分析」等 AI 协作入口统一收敛至右键上下文菜单，严禁裸露为顶栏按钮墙。
- **文案纪律与纯 `.md` 统一**：书面语、去感叹号、去营销腔、去口语；**`.asterml` 已正式淘汰退场，全库与全链路统一纯 `.md` 单一事实源**，面向科研用户的全部界面、文件筛选器、导出与错误提示严禁出现 `.asterml` 或 `AsterML` 工程术语（统一表达为 `.md` / `实验笔记`）；数值与单位间留 1 个空格（`100 µL`、`37 °C`）并启用 `tnum`。

---

## 4. 物理动效系统（Spatial vs Effects 双轨）

- **空间位移**用弹簧物理（高阻尼无过度回弹），**光学变化**（颜色/遮罩透明度）用无回弹 `EaseOut`；开启系统 `ReduceMotion` 时空间位移瞬时退化。
- 四档桌面/通用动效：`MotionMicro`（按压/悬停微反馈）、`MotionSnappy`（胶囊切换/选中环）、`MotionFluid`（抽屉/手风琴/视图过渡）、`MotionHero`（共享元素飞入）；移动端严格遵守 `MotionTouchPress` / `MotionEffect` / `MotionInline` / `MotionDrawer` / `MotionPagePush` / `MotionSheet`。
- 悬停/聚焦显隐次要编辑手柄与行内工具按钮，静止态保持纸面极度干净。

---

## 5. 全局提示反馈与冲突解决规范（强制）

严禁在界面中到处铺设大块红/绿/橙色提示横幅（禁止“顶红条 + 卡内红框 + 底部红 Toast”三联轰炸），严禁在文件树上给冲突文件贴刺眼红色角标。全产品反馈严格收敛为**两级克制形态**：

1. **非阻碍性轻提示 → 右上角 Obsidian 风格半透明纸面轻提示（Obsidian-Calm Translucent Notice）**：
   - 统一由 `components.Toasts()` / `s.PushToast(...)` 承载，固定悬浮于**右上角安全区并避开桌面右侧工具轨**（不遮挡底栏、工具条与移动端科学面板），单行紧凑、同类消息自动去重、3.5 秒自动消隐。
   - **视觉克制**：采用与当前主题同源的半透明瓷面/雾面浮层 + `1px` 极细发丝边与轻柔阴影（彻底替代厚重黑胶囊与高饱和警报框）；**严禁使用刺眼的红/绿/橙粗边框或大面积彩色进度条**，仅以左侧一枚克制的 14px 小图标区隔语义，必要时右侧附低调 `撤销` 轻动作。
   - 后台 goroutine 触发 `PushToast` 必须自动切回 UI 主线程（`c.Post`），严禁跨线程直接写 UI 状态。
2. **阻碍性错误 / 冲突 / 安全拦截 → 居中克制模态解决面板（Modal Resolution Dialog）**：
   - 凡需用户知情或拍板的问题——**同步文档冲突、防篡改/版本回滚/WORM 拦截、设备配对被撤销、21 CFR Part 11 封存确认**——一律通过 `components.Dialog`（`DialogRadius`、90% 中性纸面、发丝线分隔、单一 Primary CTA）直接弹窗引导解决，不用吓人的红绿横幅堆满页面。
   - **同步冲突解决面板**（对标 Obsidian Sync / Syncthing / iCloud）：明确列出冲突文档，并排对比 **「本机版本（电脑/手机）」** 与 **「对端版本」**（含设备名、本地时区最后修改时间、大小/摘录预览），提供 **采用本机 / 采用对端 / 两份都保留** 三个清晰动作；严禁仅在文件树中留下两个同名文件或贴丑陋红标。
   - **报错翻译铁律**：面向科研用户严禁直吐 Go 底层英文错误（如 `connectex`、`remote manifest revision rollback`），必须用一句克制中文说清“发生了什么 + 本地数据是否安全 + 下一步点哪里”。
