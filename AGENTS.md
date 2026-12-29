# AsterLab Agent & Developer Guide

本文件是所有开发者与 AI Agent 在本仓库工作的**唯一入口**。所有规范已收敛为 **4 份权威文档**（见下表），严禁在仓库内另起平行规划、临时 TODO 或重复规范文档。

## 1. 权威规范地图（只看这 4 份）

| 你要改什么 | 唯一权威文档 |
|---|---|
| 产品原则、视图架构、多天日程/执行语义、桌面与移动端 UX | [`docs/PRODUCT_AND_UX.md`](docs/PRODUCT_AND_UX.md) |
| 颜色 Token、4px 栅格、圆角、字号、几何化组件、动效与 UI Hygiene | [`docs/DESIGN_SYSTEM.md`](docs/DESIGN_SYSTEM.md) |
| 四仓架构、纯 `.md` 单真源、SciGraph / docengine / scimath / 科学原语与 CLI | [`docs/ARCHITECTURE_AND_SPEC.md`](docs/ARCHITECTURE_AND_SPEC.md) |
| 构建、测试、三层闭环 RFC 模板、`mygo-automation` 实机验收、内测反馈（`FB-*`）与发版 | [`docs/WORKFLOW_AND_RELEASE.md`](docs/WORKFLOW_AND_RELEASE.md) |
| 单项功能的活需求文档与外/中/内环及 PDCA 演进台账（先审后写、含前端必附 Prototype） | [`docs/rfcs/`](docs/rfcs/README.md) |

> 面向终端科研用户的公开帮助中心位于 [`docs/guide/`](docs/guide/index.md)（部署至 `docs.asterlab.party`），不属于开发规范；严禁在 `docs/rfcs/` 之外另起平行规划或临时 TODO 文档。

## 2. 九条不可违背的核心铁律

1. **前端表达铁律（简洁高效但内容充分）**：面向科研用户的默认界面零工程黑话、零内部编号（`SC-xx`/`blk-`）、零英文原始枚举、零 `.asterml`/`AsterML` 遗留术语；既不堆废话和误报预警，也不隐藏关键科学数值、浓度/单位、总母液/稀释液与偏差增量（`Δ`）。
2. **几何化优先（少文字多几何）**：用昼夜带、比例色条、跨天节点标尺、状态点/进度环、网格笔刷与直接拖拽替代文字清单与按钮墙。
3. **后端语义铁律（零猜测、零硬编码、零伪造）**：多板/多表/多列存在歧义时必须显式指定，绝不静默回退第 0 项；绝不把 `Repeats`/PBS 护城河孔冒充独立生物重复 `n`；绝不把 `edge_pbs` 混入吸光度 `blank`；绝不把等待/孵育算成人工操作（`HandsOn`）；绝不跨天盲目拼接计时器；绝不用线性近似冒充 4PL/加权拟合。
4. **单一权威内核与人机同源**：桌面、移动与 AI Agent 共用同一套 `AsterCore`（`asterdoc` / `docengine` / `scimath` / `vizui`）与单文件纯 `.md` 科学笔记事实源（`.asterml` 已正式淘汰退场），禁止新增实验专用模块或在 `AsterLab`/`AsterNous` 另造平行科学模型。
5. **视图极简心智**：文档顶栏只保留真正服务科研生命周期的核心切换（`设计` ↔ `执行`，含就地复盘），砍掉空洞或重叠模式；打印/出版预览收归导出，源码收归 `⋯` 菜单，「发给 AsterNous 分析」统一收敛进右键上下文菜单，严禁摆成明面顶栏按钮墙。
6. **真实台面可执行性（多天与并行闭环）**：实验文档通过 frontmatter（`date` / `start_time` / `duration`）与正文 `<step>` 块精确投影到主页与 **月 / 周 / 日** 三级日历（周视图顶部半透明白底待定时区支持拖入时间轴，日视图支持多实验并行泳道与直接拖拽调控步骤 `duration`）；台面执行（Run）保持「天次/步骤 → 计时器/配液/孔板/读数表」就地共生。
7. **实机像素验真门禁**：任何 UI 或引擎改动必须同时通过 `go test`、`python scripts/ci/check_ui_hygiene.py`（活跃包 0 违规）以及真实视口截图核验，严禁仅凭代码数值或单测文字验收。
8. **全局克制反馈与阻塞弹窗分级铁律**：非阻碍性提示统一走**右上角 Obsidian 风格半透明纸面轻提示**（避开右侧工具轨、单行、去重、无红绿粗边框、UI 线程安全）；凡阻碍性错误、同步文档冲突或安全/防篡改拦截，直接弹出**克制中性模态解决面板**（冲突面板明确展示本机 vs 对端设备及最后修改时间并供选择），严禁在页面内到处堆砌红红绿绿的提示横幅或给文件树贴冲突红标（详见 [`docs/DESIGN_SYSTEM.md`](docs/DESIGN_SYSTEM.md) §5）。
9. **科学笔记纯白纸 Markdown 与反膨胀铁律**：**`.asterml` 已正式淘汰退场，全库与全链路统一纯 `.md` 单一事实源**；`#@`、`Alt+Hover` 与 `heading-kb` 启发式标题猜步骤均已正式退场；普通 `# / ## / ### / ####` 永远保持纯净文档大纲，仅通过成对 `<step ...>...</step>`（原位隐藏标签 + 悬停微胶囊 UI）表达显式实验步骤，配 `Ctrl+Hover/Click` 科学双链、课题优先多格式文件树（含自定义可嵌套 `data/` 目录与图库全局聚合）与风格 A 悬浮「备料速记本」，严禁新增明面按钮墙、非主流主题名、花哨拟物装饰或院内统计拟合弹窗。

## 3. 必跑门禁命令

```powershell
# 1. 四仓隔离验证（并行工作区）
powershell -File scripts/verify_workspace_isolation.ps1

# 2. UI 规范静态门禁（必须 0 violations）
python scripts/ci/check_ui_hygiene.py

# 3. 核心与前端测试
cd prototypes/mygo-run && go test ./...

# 4. 正式发布版构建（剥离底层检查器）
cd prototypes/mygo-run && go build -tags=mygo_noinspector -o dist/mygo-run.exe .
```

## 4. 协作与安全红线

- 禁止将任何真实 API Key / Token / 内测用户原始反馈截图提交入库。
- 禁止直接向 `main` 分支推送；使用工作分支提交并验证后合并。
- 禁止使用 `git checkout -- <dir>/` 粗粒度回退目录（如需恢复测试生成的图片，仅限 `*.png`）。
- 收到 `FB-YYYYMMDD-HHMMSS` 内测反馈编号时，按 [`docs/WORKFLOW_AND_RELEASE.md`](docs/WORKFLOW_AND_RELEASE.md) §4 拉取私有反馈仓并逐张核查截图。
