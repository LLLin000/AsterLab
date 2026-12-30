# AsterLab 工程工作流、验收门禁与发版指南（权威文档）

本文件合并并取代原 `HANDOFF-VPS.md`、`docs/engineering/*` 与 `docs/release/*` 中的冗余说明，规范日常研发、自动化验真、内测反馈与发版流程。

---

## 1. 工作区隔离与分支纪律

- 并行工作区（如 `integration/`、`product/`、`aci/`）内的四仓必须保持 `go.mod` `replace` 全部指向当前工作区同级目录；开工与提交前运行：
  ```powershell
  powershell -File scripts/verify_workspace_isolation.ps1
  ```
- 严禁直接推送 `main`；功能与修复在工作分支（如 `feat/megaswarm-unified-v1`、`agent/<ID>-<slug>`）完成验证后再合并。
- 严禁运行全仓 `git checkout -- <dir>/`（测试刷新截图时仅按 `*.png` 精确回退）。

---

## 1.5 三层嵌套闭环研发模型与需求文档（RFC）标准模板

所有非 trivial 功能与重要体验重构，必须在写第一行代码前在 [`docs/rfcs/`](rfcs/README.md) 中立项**唯一活需求文档（Living RFC）**，审核通过后实施；**凡涉及前端界面的需求，必须先交付可交互 Prototype**。开发全程与发版后返修均在原 RFC 中实时更新外/中/内环进度与 PDCA 台账。

### 闭环三层架构（适配 Pure-Go + MyGo + 纯 `.md` 四仓）
1. **外环 · 业务与数据流闭环**（Breadboarding：`Places → Affordances → Connections`）：
   - 必须关死 **6 步业务回路**：入口触点（含互斥规则） → 前置防呆 → 过程反馈（`>300ms` 真实进度/可取消） → 终态收敛（原子写回纯 `.md` / 单一存储，绝不停在中间态） → ERP 可恢复错误（出了什么事 + 数据是否安全 + 下一步动作） → 跨表面同步（编辑器 / 分屏 / Run / 日历 / 侧栏 / AsterNous / 导出）。
2. **中环 · 八维完备契约**（FE/FS 签满 8/8，BE 签满 6/6 方可开工）：
   - ① 数据与 `5+N` 有限状态机（`Ideal / Loading / Partial / 4 类 Empty` + 过期回调丢弃）；
   - ② 交互与焦点（鼠标 / 键盘 / 中文 IME `st.Composing()` / `Esc` 退栈 / 弹窗关闭焦点归位 / 滚动保位）；
   - ③ 防御式 MyGo 布局（`3.2K / 1440 / 960 / 402` 四档视口 × 4 套主题 × 100% `theme.GetTokens` × `Overflow(Clip)`/`MinWidth(0)` × 原子 `Label+Input` 防孤立换行 × 等高正文网格）；
   - ④ 错误恢复与单步原子 Undo/Redo；
   - ⑤ 文案与权威词汇红线（2–4 字短动词、零黑话、`ActionWait` 统一「等待」）；
   - ⑥ 单真源、接口契约与生命周期（`OwnedWrites` 零违规、后台 `c.Post`、`editor.Block.Key` 稳定防丢焦、卸载清理）；
   - ⑦ **横向兄弟组件清扫（Horizontal Sibling Sweep）**：每次修复/升级通用交互模式，必须全局检索并同步对齐所有同类兄弟视图；
   - ⑧ **六轴组合交叉矩阵（Cross-Feature Interaction Matrix）**：强制逐一核查本功能与宿主 6 条正交机制的组合不变量，专治“单看没错、合起来就炸”的系统级缺陷：
     1. **× 插入/创建路径**（`/`、底部 `+`、右键、粘贴、Agent 写入 → 光标落点绝不误触展开源码）；
     2. **× 跨块拖拽与高度差**（渲染高度 $H_{\text{view}} \neq$ 源码高度 $H_{\text{src}}$ 时，拖拽期强制采用整块选区遮罩或单向迟滞锁，**物理杜绝 60Hz 震荡闪烁**）；
     3. **× 内嵌表单回写与外层重绘**（屏蔽自身修改引发的 `inlineBlocksRevSig` 子树重建与 `Buffer.Reset` 抢焦）；
     4. **× 容器嵌套与文件边界**（置于 `<step>` 首/尾行、文件首行 BOF、文末 EOF / `BottomPadding`）；
     5. **× Undo/Redo 与多视图联动**（分屏不抢焦、Run 态只读安全、日历/大纲实时投影）；
     6. **× 多视口极端宽度**（窄分屏/移动端不拆散 `标签+输入框`、宽表不溢卡）。
3. **内环 · 双层验证 + 4 步 PDCA 进化台账**：
   - **科学严谨性总纲（`SCI-001`–`SCI-005`）**：跨项目常青公理唯一收敛于 `home/standards/SCIENTIFIC-RIGOR-CORE.md`（`v1.0.1`）。每份 `docs/rfcs/` 活 RFC 须内嵌 `### 科学 × UX 耦合契约` 章节（高科学风险域填满 5 表契约；边界/横切域写专项对齐表；纯壳层/导航域写显式「不适用」+ `SCI-005.2` 视觉克制与安全边界），严禁把同一个组件的科学规则与 UX 表单拆成两张皮。
   - **L1 机器下限**：`check_ui_hygiene.py` + `check_mygo_vet.py` + `go test -race`（非理想态 + 对抗式组合交互矩阵 + Fuzz）+ `testing.B` 性能基准 + `MYGO_CHECK_DAMAGE=1` + `smoke_real_app.py`；
   - **L2 像素上限**：真实 MyGo `@2x` 多视口 × 多主题截图逐张人工审验（严禁仅凭单测文字宣称 UI 通过）；
   - **L3 4 步 PDCA**：真机发现 1 个问题 → ① 修根因 ② 扫全仓同类兄弟 ③ 补永久回归用例 ④ 回写原 RFC 台账与静态门禁。

### 四类 RFC 分流与必填结构
| 需求类型 | 编号前缀 | 必交 Prototype | 必填章节 |
|---|---|---|---|
| **纯前端 UI / 交互（FE）** | `FE-YYYY-NNN` | **必须** | `0. 外中内环看板` → `1. 缺口审计与待拍板决策 / 目标与 Non-Goals` → `2. 外环 6 步面包板流` → `3. 中环八维（解剖与 Token / 8 态 / 命中与键盘 IME / 4 视口 / 文案 / 依赖 API / 兄弟清扫表 / 六轴组合矩阵）` → `4. 内环 L1+L2 验收` → `5. PDCA 台账` |
| **纯后端 / 引擎 / 协议（BE）** | `BE-YYYY-NNN` | 否（须附数据流图与性能表） | `0. 外中内环看板` → `1. 缺口审计与待拍板决策 / 目标与 Non-Goals` → `2. 外环（权威 Schema/语法与向后兼容）` → `3. 中环六维（架构与 Go 接口 / 算法与缓存 / 科学安全红线 / 性能预算表 / 失败降级 / 兄弟调用点清扫）` → `4. 内环单测/Fuzz/Bench/5 端编译` → `5. PDCA 台账` |
| **前后端混合（FS）** | `FS-YYYY-NNN` | **必须** | `0. 外中内环看板` → `1. 缺口审计与待拍板决策 / 目标与 Non-Goals` → `2. 外环（6 步流 + 8 列标准语法记录表 + 纯 .md 兼容性）` → `3. 中环内核（架构与 Go 接口 / 布局缓存 / 性能与安全预算）` → `4. 中环前端八维（含 editor.Block 生命周期、兄弟清扫表与六轴组合交叉矩阵）` → `5. 端到端同步与原子 Undo` → `6. 分阶段里程碑` → `7. 内环 L1+L2 验收` → `8. PDCA 台账` |
| **横切交叉机制（XC）** | `XC-YYYY-NNN` | 视是否含共享交互原语 | `0. 外中内环看板` → `1. 拆分触发依据、现代码缺口审计与待拍板决策` → `2. 边界划分与关联域双向互链矩阵` → `3. 统一协议/状态机/仲裁契约与 Go 接口` → `4. 跨表面不变量与六轴组合防冲突矩阵` → `5. 内环跨表面对抗测试与验收门禁` → `6. PDCA 台账` |

### 1.5.5 交叉功能自动独立拆分规则（Cross-Cutting Split Rule, `XC-YYYY-NNN`）

在任何功能立项、代码审计或 RFC 编写/演进过程中，严禁把横切多域的共享机制硬塞进某一单个表面 RFC，更严禁在两份及以上 RFC 中各自重复定义互相矛盾的规则。凡满足以下**三大触发条件之一**，必须立即自动独立拆分为 `XC-YYYY-NNN` 横切 RFC：

1. **跨 ≥ 2 个产品域的共享机制（Shared Mechanism Across ≥ 2 Domains）**：
   - 同一套数据结构、文件存储契约、URI/路径协议、重写算法或后台总线被 ≥ 2 个业务域共同消费（例如：外部表面写回 `.md` 补丁与 Undo 仲裁 `XC-2026-001`、全局多路计时总线 `XC-2026-002`、资产路径与哈希归档 `XC-2026-008`、全表面「发给 AsterNous 分析」`XC-2026-009`）。
2. **多表面控制权冲突 / 交互仲裁（Multi-Surface Control Arbitration）**：
   - 两个及以上宿主或子表面竞争同一输入通道、焦点、滚动轴、`Esc` 退栈顺序、拖拽落点或热键（例如：内嵌科学块指针手势 vs 外层编辑器文本拖选 `XC-2026-005`、全局 `LayerStack` `Esc` 退栈顺序、跨视图拖拽路由）。
3. **子模块拥有独立完整状态机（Independent Full State Machine）**：
   - 某子模块自身源码体量庞大、拥有独立多阶段生命周期与独立状态机/存储/并发语义，若留在父 RFC 内会严重稀释精度或导致父文档超载（若仍属单一业务域子升格，可按父号加字母后缀如 `FS-2026-005F`；若同时横切多域则一律升格为 `XC-YYYY-NNN`）。

**命名、占位与双向互链硬规范**：
- **编号命名**：统一采用 `docs/rfcs/XC-YYYY-NNN-<kebab-slug>.md`（如 `XC-2026-008-asset-path-and-media-archive.md`）；多人/多 Agent 并行立项前必须先查重占位，严禁撞号。
- **双向互链（Two-Way Linking）**：
  1. 新拆出的 `XC-YYYY-NNN` 必须在「关联域双向互链矩阵」中显式列出全部上游/下游消费方 RFC 编号、相对链接与各自消费边界；
  2. 所有关联的 `FE/BE/FS` RFC 必须在自身对应章节显式给出指向该 `XC-YYYY-NNN` 的相对链接，并声明「本节底层协议/仲裁规则唯一收敛于 `[XC-YYYY-NNN](...)`」。
- **硬红线 —— 禁止两头重复定义（Single Authority / Zero Duplication）**：
  - 一旦某机制已拆分为 `XC-YYYY-NNN`，该 `XC` 文档即成为该机制的**唯一权威事实源**；
  - 关联的 `FE/BE/FS` RFC **只允许描述本表面独有的触发触点、UI 呈现与特有边界**，严禁把 `XC` 内的状态机、URI 语法、优先级表或底层存储 Schema 复制粘贴到业务 RFC 中造成「两头各自演化、互打架」。

---

## 2. 五级本地与 CI 验收门禁

1. **静态 UI 规范 + MyGo 响应式/线程安全门禁（均须 0 严重违规）**：
   ```powershell
   python scripts/ci/check_ui_hygiene.py
   python scripts/ci/check_mygo_vet.py
   ```
2. **统一 Go 构建、测试与 `MYGO_CHECK_DAMAGE=1` 渲染一致性门禁**：
   ```powershell
   # AsterCore / AsterUI / AsterNous
   go test ./...
   # AsterLab（含 pluginsdk -race、internal/cmd/e2e/root 全套测试与 MYGO_CHECK_DAMAGE=1 帧不变量门禁）
   cd pluginsdk && go test -race -count=1 ./...
   python scripts/ci/run_go_gate.py
   ```
3. **实机窗口与发版产物冒烟门禁（`mygo-automation`）**：
   - 构建正式发行版（`-tags=mygo_noinspector`）与自动化测试版（`-tags=e2e`），统一运行跨平台实机门禁：
     ```powershell
     python scripts/ci/smoke_real_app.py --release-bin <mygo-run-release> --e2e-bin <mygo-run-e2e>
     ```
   - 自动核验：Phase A 正式版冷启动不崩且已剥离自动化端口；Phase B 真实 OS 窗口（Linux Xvfb / Windows 桌面 / macOS）走通打开实验 → 实时日程 → 全屏日历/储藏室 → 设置切换 → 新建落盘 → 进程冷重启复现。
4. **五端发布包完整性校验（`publish-release` 前阻断）**：
   ```powershell
   python scripts/ci/verify_release_bundle.py --platform <windows|linux|macos|android|ios> --version <ver>
   ```
5. **文档站点与 SDK 校验**：
   ```powershell
   python scripts/sdk/check.py
   python scripts/docs/assemble_site.py tmp/site-check
   ```

---

## 3. 正式发版构建（Windows）

- 所有面向用户的正式发行版必须使用 `-tags=mygo_noinspector` 剥离底层 F12 检查器：
  ```powershell
  cd prototypes/mygo-run
  go build -tags=mygo_noinspector -o dist/mygo-run.exe .
  ```
- 若本机可执行文件从 `Low Mandatory Level` 目录构建运行并出现写盘 `Access is denied`，先排查并恢复令牌级别：`icacls <exe> /setintegritylevel Medium`。
- 内测直传密钥通过构建环境 `BETA_FEEDBACK_KEY` / `BETA_FEEDBACK_ENDPOINT` 注入，严禁硬编码进源码。

---

## 4. 内测反馈拉取与修复 SOP（`FB-YYYYMMDD-HHMMSS`）

1. 反馈源位于私有仓库 `LLLin000/asterlab-feedback` 的 `submissions/FB-*/`（含 `feedback.md`、`manifest.json`、`logs/recent.log` 与 `shots/*.png`）。
2. 将反馈仓库 clone/pull 至会话临时 `scratch` 目录读取 `feedback.md` 并**逐张查看全部原始截图**；严禁将反馈截图或真实 Key 提交进主仓库。
3. 修复完成后复现原场景并截对比图确认，在反馈单或回复中附上对应修复提交与验证结果。
