# AsterLab + AsterNous 云端开发交接文档（Handoff）

- **交接日期**：2026-12-25
- **适用分支**：四仓统一在 **`feat/megaswarm-unified-v1`**（所有代码、测试与 KB 级模型均已推送至 GitHub `origin`）
- **目标读者**：接手云端继续研发的开发者 / AI Agent

---

## 1. 四仓拓扑、已推送提交与云端一键克隆配置

四个核心仓库采用**同级目录布局**，通过 `go.mod` `replace` 本地联调。云端新环境务必保持如下目录结构，切勿把四仓分散到不相邻路径：

```text
<workspace>/
├── AsterCore/   (github.com/LLLin000/AsterCore)
├── AsterUI/     (github.com/LLLin000/AsterUI)
├── AsterNous/   (github.com/LLLin000/AsterNous)
└── AsterLab/    (github.com/LLLin000/AsterLab)
```

### 1.1 四仓基线（均已推送至 `origin/feat/megaswarm-unified-v1`）

| 仓库 | 分支 | 代码基线 Commit | 核心包含内容 |
|---|---|---|---|
| **AsterCore** | `feat/megaswarm-unified-v1` | `bcd0fc6` | 10.09 KB 纯 Go `heading_kb.go`（`#@` 退场 + 严格 `##/###/####` 步骤树）、Wave P1–P3 SciGraph 256-LRU + FNV64a + `O(S+M)` 扫描线、128-LRU 贴纸缓存、`molarity_calc` 中文化、MasterMix 宽列修复 |
| **AsterUI** | `feat/megaswarm-unified-v1` | `d872bc9` | Obsidian-calm 右上角半透明纸面 Toast（避开桌面右轨）、中性无彩色 OLED 纯黑暗室 Token（DaVinci/Capture One 风格） |
| **AsterNous** | `feat/megaswarm-unified-v1` | `cd3d1a3`（+ 本次设计文档提交） | 5 正交科学原语收敛（`read`/`edit`/`compute`/`viz`/`delegate`）、纯 Go 无 Eino-ADK `runLoop`、19.12 KB `reagent-kb-v1.0.0` 模型权重与训练套件、5 直连 + 9 粘贴 + CJK PDF COA 厂商适配器、独立根层 `/login` 与 `/model`、22 家验证 Provider |
| **AsterLab** | `feat/megaswarm-unified-v1` | `e4b85b8`（+ 本次文档与交接提交） | Sprint 0–6 + Wave P1–P3（100×–10,000× 提速）+ 风格 A 悬浮「备料速记本」、Z1 零缩进单轴排版 × 预设 1/4 节奏、单行磨砂命令面板、2 行精密储藏室、原生纸面图库、KRT 弹窗、路线 2 原生 OCR、`Ctrl+O/P` 拆分、RCU 微秒搜索、LAN TLS+QR 同步与防篡改、全局层级 `Esc` |

> **另注（未动到的本地独立研究仓）**：本机另有一个实验性研究仓 `LLLin000/AsterNousLab`（分支 `phase7-convergence`，含本地未提交研究草稿 `experiments/54a`, `54b`、`research/TRACK_EPISTEMIC_DYNAMICS.md`），不属于四仓产品构建依赖，本次按边界保持原状未改动。

### 1.2 云端环境初始化命令（Linux / macOS / Windows 通用）

```bash
mkdir -p ~/aster-workspace && cd ~/aster-workspace
for repo in AsterCore AsterUI AsterNous AsterLab; do
  git clone -b feat/megaswarm-unified-v1 "https://github.com/LLLin000/${repo}.git"
done

# 验证四仓依赖与全部单测（要求 Go 1.27+）
(cd AsterCore && go test -count=1 ./...)
(cd AsterNous && go test -count=1 ./...)
(cd AsterLab/prototypes/mygo-run && go test -count=1 ./internal/...)
(cd AsterLab && python3 scripts/ci/check_ui_hygiene.py)
```

> **重要 `go.mod` 说明**：
> - `AsterNous/go.mod` 使用 `replace github.com/LLLin000/AsterCore => ../AsterCore`
> - `AsterLab/prototypes/mygo-run/go.mod` 使用 `replace` 指向 `../../../AsterCore`、`../../../AsterCore/vizui`、`../../../AsterNous`、`../../../AsterNous/ui`、`../../../AsterUI`
> - 工具链版本：`go 1.27.3`（`AsterCore`/`AsterNous` 声明 `go 1.27.0`），GUI 框架 `mygo`。

---

## 2. 离线模型家族完整盘点（KB 级 Tier-1 + MB 级 Tier-2）

所有 **KB 级模型权重、推理代码、评测集与训练脚本** 已全部提交并推送到 GitHub；**MB 级 ONNX 二进制**按 `.gitignore` 规则不入 Git（通过训练脚本复现或从 Release 包提取）。

| 模型 | 级别 | 体积 | 仓库与路径 | 验证指标 / 说明 |
|---|---|---|---|---|
| **`heading-kb` (`HKC1`)** | Tier-1 KB（纯 Go 内嵌） | `10.09 KB` | 权重与推理：`AsterCore/asterdoc/heading_kb.go`<br>单测：`AsterCore/asterdoc/heading_kb_test.go`<br>评测语料：`AsterLab/prototypes/mygo-run/internal/labguide/heading_kb_bench_test.go` | `< 10 µs/标题`；三区置信门控（`Section ≤ 0.25` / `Neutral` / `Step ≥ 0.75`）；严格配合 `##/###/####` 构建步骤树；纯父标题同形异义消歧 6/6 全通过 |
| **`reagent-kb-v1.0.0`** | Tier-1 KB（INT8 纯 Go 内嵌） | `19.12 KB`（`19,584 B`） | 权重：`AsterNous/pkg/source/reagent_model_weights.go`<br>推理与适配器：`AsterNous/pkg/source/{reagent_extractor.go, reagent_lookup.go, reagent_pdf.go, vendor_adapters.go, vendor_registry.go}`<br>训练脚本+数据集+报告：`AsterNous/pkg/source/reagent_model_train/{train.py, dataset.jsonl, eval_report.json}` | 24 家厂商 600 份样本按厂商/模板分组 80/20 零泄漏切分（474 训练 / 126 留出），**留出集 Macro-F1 = `0.9979`**；已接通储藏室零新增框自动补全与 AsterNous `read("reagent://...")` |
| **`ingest-classifier`** | Tier-1 KB（纯 Go 内嵌） | 纯 Go 编译内嵌 | `AsterLab/prototypes/mygo-run/internal/labio/{ingest_classifier.go, ingest_classifier_test.go}` | 拖拽与打开文件**单一路径**自动分流（SpectraMax / BioTek Gen5 / Tecan 酶标仪、QuantStudio / Bio-Rad CFX qPCR、通用表、图片魔数、PDF COA/SDS、SOP、安全附件）+ 贴纸容器自动推断（绝不覆盖人工已选） |
| **`sop-kb` + 路线 2 原生 OCR** | Tier-1 KB（纯 Go + OS OCR） | `0 MB` OCR 体积增量 | `AsterLab/prototypes/mygo-run/internal/labio/{sop_import.go, native_ocr.go, native_ocr_windows.go, native_ocr_other.go, ocr_postproc.go, instrument_ocr_parser.go}`<br>基准：`sop_*_bench_test.go` | 路线 2（系统原生 OCR + KB 级科学字段整理），Linux/macOS 需按需在 `native_ocr_other.go` 补接 Apple Vision / Tesseract 桥接 |
| **`labguide` 化学与备料引擎** | Tier-1 KB（纯 Go 内嵌） | 纯 Go 编译内嵌 | `AsterLab/prototypes/mygo-run/internal/labguide/{chem_properties.go, inline_dilution.go, hazards.go, materials.go}` | 205 种化学试剂理化性质库、溶液稀释计算（已修复 `1:1000 × 5 mL` 实耗 `5 μL` 核算防误报余量不足）、安全提示（已修复 `Tris-HCl` 零误报浓盐酸，53 项对抗测试 0 误报） |
| **`nl-router v2.0.0`** | Tier-2 MB（INT8 ONNX 兜底） | `22.84 MB`（不入 Git） | 训练与导出脚本（已入 Git）：`AsterLab/scripts/nl-router/{train_multitask_router.py, sop_train_corpus.py, export_bundle.py}`<br>推理加载：`AsterLab/prototypes/mygo-run/internal/asterdoc/nl_router_onnx.go` | 骨干 `BAAI/bge-small-zh-v1.5`；当前发版产物 SHA256：`a4067b95dd2684db19f79d55844e77a8ad22e27fe0f12e88c14aca1140503373`；仅在 Tier-1 无法处理时兜底。云端若需运行带 ONNX 测试，运行 `scripts/nl-router/` 重新导出或上传至 Release/对象存储后放入 `prototypes/mygo-run/models/nl-router/` |

---

## 3. 用户核心产品与 UX 决策全记录（严禁回退！）

过去 67 轮高密度迭代与 6 轮多角色实测中，用户明确拍板了以下**不可违背的设计决策**，现已同步更新至四份权威规范文档（[`PRODUCT_AND_UX.md`](PRODUCT_AND_UX.md)、[`DESIGN_SYSTEM.md`](DESIGN_SYSTEM.md)、[`ARCHITECTURE_AND_SPEC.md`](ARCHITECTURE_AND_SPEC.md)、`AsterNous/docs/design/01-harness-kernel-architecture.md`）：

### 3.1 必须坚守的已定稿设计
1. **纯 `.md` 单一事实源、纯净白纸 Markdown 与 Z1 零缩进排版**：
   - **`.asterml` 已正式淘汰退场，全库与全链路统一纯 `.md` 单一事实源**；彻底退场 `#@` 与 `heading-kb` 启发式猜步骤，普通 `# / ## / ### / ####` 永远保持纯净文档大纲，显式实验步骤统一采用成对 `<step ...>...</step>`（原位隐藏标签 + 悬停微胶囊 UI）。
   - 视觉重心锁死 `0px` 左对齐（零步骤缩进、零左侧竖导轨），**预设 1 行距 × 预设 4 极简风**（标题到正文 `4–5px`、正文行高 `1.65`），**系统绝不自动画 H2 分隔线**（由用户手打 `---` 决定）。
   - 正文内科学提示绝不破坏纸面连贯性：采用极轻标记 + **`Ctrl+Hover` 悬浮预览 / `Ctrl+Click` 跳转**（对齐 Obsidian 双链心智）；「发给 AsterNous 分析」统一收敛进右键上下文菜单，严禁裸露为顶栏按钮墙。
2. **风格 A 悬浮「备料速记本」（Kokuyo Steno）+ 全局层级 `Esc`**：
   - 备料与配液彻底移出正文与右侧栏，桌面从主区右缘 `Top(15%)` 滑出（`Alt+M`），手机从底栏「材料表」按钮一键拉起。
   - 双栏速记格式（左 `材料 · 盒位` | 右 `浓度 · 用量`），P.1 备料勾选，P.2 翻页独立配液计算（`×0.5/×1/×2/×5` + 不落盘临时草稿速算）；**大幅弱化危险警告说教**（仅 P.2 留 1 条安静提示）。
   - 移动端暗色模式下必须保持高对比深灰纸面 + 亮边线圈 + `0.68` 遮罩，绝不能与暗色背景糊成一片。
   - 全产品严格执行层级 `Esc` 回退（速记本、储藏室盒位详情、图库灯箱 + `←/→`、命令面板子视图、模态弹窗）。
3. **极简与反膨胀铁律**：
   - 导航拆分为 Obsidian 心智：**`Ctrl+O`**（快速切换：`全部 / 文件 / 试剂库 / 动物房`，微秒级 RCU 折叠检索）与 **`Ctrl+P`**（单行极简命令面板，去除冗余第二行解释，GPU 真磨砂玻璃 `ApplyPanelGlass`）。
   - 主题名一律用朴素中文（`默认 / 暖纸 / 柔暖 / 冷灰 / 纯黑`）；设置页字号 1:1 校准至 `12px` 文件树。
   - 储藏室 2 行精密顶栏：主域（`试剂耗材 | 动物房`）与次级视图（`⊞ 货架 | ≡ 表格`）区分层级；温度与状态单行收敛，去掉无意义的 `(0)` 噪音。
   - 实验图库（`TabGallery`）采用原生纸面 Apple Photos / Obsidian 视图，独立侧栏入口，支持同一样品多拍选最佳并归档其余副本；结果组件 `+ 图片` 提供「本地目录 / AsterLab 图库」双入口。
   - 提醒态度克制：**记录本不是行为规范警察**；非阻碍提示统一走右上角 Obsidian 风格半透明纸面 Toast，日历重叠用淡黄色而非红线。
   - **原始数据边界**：主应用 ELN `data_table` 严守「仅存原始数据、不做院内统计拟合」（导出 `.pzfx / .xlsx / .csv` 交由专业统计软件）；期刊投稿 **KRT 关键资源表**通过 `Ctrl+P` 按需弹出可编辑面板并支持回写储藏室。
   - **局域网同步优先**：TLS + QR / 6 位码局域网直连为主力（私钥绝对不出本机，防篡改/防回滚硬拦截），云同步折叠为 `(Beta)`。

### 3.2 明确否决 / 已退场事项（严禁死灰复燃）
- ❌ **`.asterml` 专有文件后缀**（已正式淘汰退场，全库与全链路统一纯 `.md` 单一事实源）
- ❌ `#@` 专有步骤语法与 `heading-kb` 启发式猜步骤
- ❌ `Alt+Hover` 触发路径
- ❌ 在文档/图库/预览顶栏暴露「发给 AsterNous 分析」等明面 AI 按钮墙（统一收敛进右键上下文菜单）
- ❌ 右侧栏「方案体检」、旧版「可转交互组件」、右侧栏重复材料表
- ❌ 正文内红色/绿色块级警告横幅、与正文混在一起的 `@DMSO` 突兀标签
- ❌ 实验图库强制黑色暗房背景、`DNG原片 / 灰卡` 冗余筛选标签、花哨不可用的 BioRender 拟物调色旋钮/倍率滚轮
- ❌ 非主流/参数化主题名（如 `630nm 暗室红`）
- ❌ 内置语音识别模块（明确交给系统语音输入法，防止安装包膨胀）
- ❌ 移动端塞入 GPL 传染的 Linux 虚拟机（`iSH` / `PRoot`），以及现阶段不必要的跨设备手机→桌面 LAN 远程算力委派
- ❌ 强加四阶段科研闭环（AsterLab 本质是“后端语义连通的科研笔记本”，不强加用户行为）
- ❌ 为每种具体湿实验换算/公式建细化 LLM 工具（退场 75 参 `compute` 与独立 `calc`，践行「Harness 管数据，后端存在工具计算，开放算账/分析交给 `eval`」）
- ❌ 69 组件 / 10.8 KB 私有 JSON DSL `viz` 工具、Google A2UI Express DSL（含 DSL+`.md` 拼接层）、OpenAI `DIL` 流式编译器与 JS Reconciler
- ❌ 在桌面端人为“默认关闭”或分多档切换去阉割 LLM 写代码/跑分析的能力，或每轮前置再调一次 LLM 做 `toolanalysis`

---

## 4. 已完成里程碑与当前发版状态

- **质量门禁状态（截至 `e4b85b8`）**：
  - `AsterCore` (`12/12` 包)、`AsterNous` (`pkg/...`)、`AsterLab/prototypes/mygo-run/internal/...` (`38/38` 包) 全量单测 **PASS**。
  - `python scripts/ci/check_ui_hygiene.py`：**0 violations**。
- **本机已打包但尚未推 GitHub Release 的 `v0.1.17-e4b85b8`**：
  - 本机位于 `D:\AsterLab-Release\v0.1.17-e4b85b8\`（原生 Medium IL，`icacls` 核查 0 条 Low IL，`asterlab.exe tools --json` 冒烟通过），内含正式版 `mygo-run.exe`（`-tags=mygo_noinspector`）、`asterlab.exe`、`mygo-run-e2e.exe`（`-tags=e2e`）、`AsterLab-MyGo-0.1.17-win-x64.zip`（54.78 MB，含 `nl-router v2.0.0` + `onnxruntime.dll`）。
  - **发版版本策略红线**：默认**仅递增补丁号（`X.Y.Z` → `X.Y.(Z+1)`）**，除非用户明确要求，严禁擅自升次版本或主版本。

---

## 5. 云端下一阶段开发路线图（按优先级排序）

### P0 — AsterNous Harness vNext Wave A（稳定性底座 + OMP 4+1 极简原语收敛）
详见 `AsterNous/docs/design/01-harness-kernel-architecture.md` §7，全部落在 `AsterNous`：
1. **上下文压缩四件套（`pkg/compaction` + `pkg/runtime/session.go`）**：
   - 游标式 `toolclear`：压缩前先把最新 3 条以外 `> 600` 字符的旧 `read` 输出归档并替换为单行指针，固定 `toolOutputsClearedThrough` 游标保证后续轮次 KV-Cache 前缀稳定；
   - 校准型 Outbound 上下文计量 + Usage-Anchored 防空压滞回状态机（按模型校准系数 + 上轮真实 `PromptTokens` 为锚，无收益时暂停至再增长 `min(50k, 10% window)` 再重武装）；
   - 全退出路径持久化中途压缩（正常、用户停止、看门狗中止、报错、中途插话均写盘，且清理广播不复用已取消 `ctx`）；
   - 科研版 4 段交接单（`## Active work` 置顶 → `## Constraints` → `## Decisions` 含 `✗` → `## Context`）+ **仅对标识符（DOI/PMID/货号/浓度/BlockID）逐字校验** + 压缩后首次生成隐式 `<system-reminder>` 恢复提示。
2. **五道流式运行时护栏（`pkg/control` + `pkg/runtime/loop.go` + `pkg/model`）**：
   - 双层静默看门狗 `watchdog`（`streamMs`/`toolMs`/`chattyMs`，SSE keepalive 绝不重置主超时，**等待用户审批 / `ask_user` 期间暂停计时**）；
   - 成功态复读熔断 `repeatcall`（剥离 `*Ms`/`*At` 后比对 `(tool, args, state, output)`）+ **OpenMinis `repeated_validation_error`**（同一工具连续 3 次校验错即打断纠偏）；
   - 流式工具参数退化掐断 `runaway`（末尾 16 KB 周期 ≤ 256 复读立即截断并纠偏）；
   - 思考链死循环熔断 `reasoningloop`（32 KB 内 200B 精确重复 ≥ 4 次且跨度 ≥ 4 KB）；
   - `cache_control` 严格代理 4xx / 200 SSE 首帧报错自动剥离缓存 + Gemini `thoughtSignature` 兼容。
3. **工具层瘦身、OMP 对称架构骨架与 AsterViz v3 转向**（详见 `AsterCore/docs/asterviz-next-rfc.md` v3 & `AsterNous/docs/design/03-frontend-ui-architecture.md`）：
   - 退场 75 参 `compute` 与 10.8 KB 私有 DSL `viz`，收敛为 **4+1 极简原语**：`read(uri)`、`edit(uri, ...)`、`eval`、`delegate`、`ask_user`；
   - 建立声明式 `SchemeRegistry`（`SchemeSpec`：`backing`、`write.tier`、`rewrites` 并发锁、`read-supersede`）；
   - **AsterViz v3 聊天多格式管线（借鉴 Tern，落地于 `mygo/ui/markdown.Options`）**：原生 ```` ```asterlab ```` 块原位预览（复用 `AsterCore/vizui` + 一键插入笔记）+ ```` ```svg ```` 矢量示意图（暗亮底板/放大/源码切换）+ LaTeX / ```` ```diff ```` / ```` ```csv ```` 表格 + `eval` 侧通道 PNG/SVG/独立 `.html` 媒体卡片 + 极简 `ask_user` 卡片（拒绝 3D/TikZ/WebView/`:::tabs` 膨胀项）。

### P1 — 桌面全能力 `eval`（不阉割）+ 手机轻量差异化 + 全软件对称操控补全
1. **`eval` 端差异化实现**：
   - **桌面端**：直接开放本机 Python / R / Shell 执行能力（走统一 `ApprovalMode` 审批，绝不默认禁用或制造复杂切换摩擦）；仅在裸机未装 Python 时无缝回落内嵌 Pure-Go ES6 JS（`goja`，MIT，限步限内存），确保算账与 CSV 数据分析永不罢工；后端 `AsterCore` 确定性算法按需经 `asterlab` CLI 或轻桥接供脚本调用。
   - **移动端**：自然差异化，仅保留轻量纯 Go 内嵌 `eval`（`goja`）+ 手机原生实验台能力（相机 OCR / 计时 / 速记本 / 系统语音输入法），零 GPL 虚拟机、不做跨设备 LAN 算力委派。
2. **全软件对称 `edit(uri)` 处理器补全**：按 `SchemeSpec` 依次打通纯 `.md` 科学文档（`vault://`，含 `docengine` 全量事务与 `Undo`）、`pantry://`（含 `reagent-kb` 自动补全与 KRT 回写）、`vivarium://`、`calendar://`、`timer://`、`run://`、`labguide://`、`gallery://`、`app://`（导航/聚焦/导出）与 `cfg://` 设置。

### P2 — Harness vNext Wave B & C（MyGo 聊天体验、隐私可观测性与跨实验记忆）
1. **MyGo 聊天 UI 与 `vizui/chatfence` 完善（`AsterCore/vizui` + `AsterNous/ui` + `AsterLab`）**：抽离共享 `chatfence`（补齐 CSV/TSV 表格、Obsidian `> [!NOTE]` Callout、`doi://`/`pmid://`/`vault://` 悬停预览卡与图片灯箱）；引入 Alma 同源 `SendKey` 消息状态账本 + Tombstone 规则、首字静默 10 秒计时器（`思考中… 24s · 约 XXK tokens`）、统一 MyGo 小动画至 30fps 节拍避免长期占住 GPU 显存；接入会话相对媒体 URI（借鉴 `minis://`）与 `ModelImageGate`。
2. **科研版 `Rearview` 隐私足迹账本**：封闭词表（`turn>read>eval!>edit ✓`）+ 只降不升诚实回执 + 分钟级时间戳 + 零自动上传，接入现有脱敏诊断包。
3. **可选 `ToolModel` + Vault 原生跨实验实验室记忆**：存为 Vault 内透明 JSONL/Markdown（天然随 LAN Sync 同步），无 Embedding 时直接复用 `AsterLab/internal/vault/index.go` 的 0.025 ms 中英文 N-gram 索引，绝不因缺向量模型静默失效。

### P3 — 发版与跨平台收口
1. 决定是否将 `v0.1.17` 正式发布至 GitHub Releases（并托管 `nl-router v2.0.0` ONNX 包供云端/用户按需下载）。
2. 为 `AsterLab/prototypes/mygo-run/internal/labio/native_ocr_other.go` 补齐 macOS（Apple Vision）/ Linux 原生 OCR 适配。
3. 在 `AsterNous/pkg/eval/aci/` 40 题基准前挂透明 usage 统计代理，实测对比收敛后 4+1 原语与旧 75 参 `compute` 的准确率、KV-Cache 命中率、步骤数与单题成本。

