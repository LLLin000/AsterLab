# AsterLab Product UX Contract v1

Status: binding for all UI work from 2026-11-12 (updated 2026-12-06 for ADR-0002/0003 & V1.0 Pure-Go Vault alignment). A UI change that cannot cite a rule id below is not reviewable. This contract governs product behaviour; it is deliberately separate from the module SDK manifest.

## 核心设计铁律（Golden Principles）

以下两条铁律是 AsterLab 全部前端交互、视觉密度与后端科学计算的最高约束，任何改动不得违背：

1. **用户所见是简洁高效但内容充分的**：既不堆砌噪点、重复角标与误报预警（如空白孔生物学重复警告、非阻断项亮红灯告警、重复的 `< 2 µL` 徽章），也不因追求极简而隐藏科研关键数值、浓度/单位、总母液/总稀释液、空白孔剔除说明与实测偏差增量。
2. **严禁在后端用代码猜测或写死不确定的科学对应关系**：多板/多表/多列存在歧义时必须要求用户显式指定，绝不静默回退到第 0 项（如 `@plate.<missing_id>.sample_wells` 必须报「未找到孔板」而非回退主孔板）；缺乏明确样本映射时绝不强行切分伪造生物重复；拟合曲线绝不用线性近似直线或线性残差冒充非线性/加权模型（`4PL` / `1/x` / `1/x²`）。

## 1. Information architecture

Obsidian-grade single-vault local experiment workbench organizing a minimalist `40px` left **Ribbon** + transparent Vault **File Tree** (`.asterlab/`, `assets/`, `templates/`, `<ProjectFolder>/*.asterml`) alongside a recursive **Peer Split-Pane Tree** (`PaneNode` hosting `TabHome`, `TabCalendar`, `TabFile`, `TabWorkbench` — with `TabPantry` preserved as a compatible singleton alias), Back/Forward history, a 24px **Desktop Status Bar**, a slim collapsible 3-tab **Right Companion Drawer** (`步骤大纲` | `速算与计时` | `关联与诊断`), `Ctrl+K/O` floating Command Palette, and `Ctrl+Shift+F` **Vault Global Search Modal**.

| # | Surface | One job | Primary action | Does not belong here |
|---|---|---|---|---|
| 1 | 主页（`TabHome` · 全局固定入口） | Agenda-first daily entry: week date strip (`AgendaForDate`), named priority resume, `HomePins` (`local.json`), recent experiments & workbench quick-launch | `+ 新建实验`（固定主按钮） / resume priority step / open pinned or recent item | Full month calendar grid, module prose editing, running-timer duplication |
| 2 | 实验日程（`TabCalendar` · 全局唯一可关闭） | Orthogonal date view (`月` / `周`) over project folders via frontmatter `scheduled_date` + cross-day `ProjectSchedule` projection, drag-to-schedule & day Popover | `＋ 新建实验` / double-click empty day / click day item | Editing module tables, 4-tool clutter |
| 3 | 实验文档（`TabFile` · `编辑 \| 实验 \| 回顾 \| 源码`） | Single-source-of-truth `.asterml` Live-Preview workbench where Design, `ModeLab` execution, in-situ observations (`> [!obs]`/`> [!dev]`) & `ModeReview` plan-vs-actual live in one file | Inline edit/execute (`checklist`, `timer`, `param_table`, `plate`, `calculator`, `data_table`, `figure`) + `⋯` Export | Separate SQLite/Run copies, manual Save blockers |
| 4 | 工作台与储藏室（`TabWorkbench` / `TabPantry` · 全局唯一） | Unified bench workspace (`tools.Workspace`): reagent shelf, cryo/PCR boxes, vivarium cages, standalone Plate Studio, Dilution Calc & reference SOP examples | Quick locate from `Ctrl+K`, Home tools bar or `param_table` coordinate badge + explicit `ToolWritebackTarget` confirmation | Silent writeback inferred from active tab, nested multi-tab chrome |

Decisions taken (ADR-0002 / ADR-0003 / V1.0):

- **Obsidian Vault & Peer Split-Pane Shell (`internal/shell/` & `internal/vault/`)**:
  - **40px Ribbon + File Tree (`file_tree.go`)**: hosts `主页`, `实验日程`, `储藏室 / 工作台`, `+ 新建实验`, `+ 新建项目文件夹`, `库设置`, and a true-filesystem tree (`F2` inline rename, drag-to-move/split/schedule, full native `ContextMenu`). Project ownership = folder path; schedule = YAML frontmatter `scheduled_date` / `date`.
  - **Peer Split-Pane Tree (`tabs.go` & `shell.go`)**: every leaf pane is equal; `TabHome` is the global pinned non-closable singleton at the head of the first leaf pane (clicking `+` or double-clicking blank tab bar focuses `TabHome`); `TabCalendar` is a closable global singleton; `TabWorkbench` / `TabPantry` share one global singleton `tools.Workspace` preserving drafts across switches; `TabFile` supports 4-way edge drag-to-split (`left`/`right`/`up`/`down`), middle-click tab close, opening the same `.asterml` file side-by-side sharing one `*vault.LiveDocument` with unified 100-step `Ctrl+Z/Y` Undo/Redo, plus `.asterlab/workspace.json` session restore.
  - **Motion System (`internal/theme/motion.go`)**: frequency-budgeted 4-tier springs (`MotionMicro`, `MotionSnappy`, `MotionFluid`, `MotionHero`), `NumericRoll`, `FloatingBarTransition`, `LiquidSplitTransition`, `HeroFlyTransition`, `Oklab` color interpolation, and `ApplyNudge` sponge shake.
  - **UnifiedLive Document Canvas (`experiment_page.go` & `internal/asterdoc/`)**: strips frontmatter into `# Title` + 1-line property pills (`📅 日期` / `📁 项目` / `状态`), renders frameless `prose` & interactive `checklist`/`timer` in both `编辑` (`ModeEdit`) and `实验` (`ModeLab`), reveals hover `⋮⋮` block grips + `+` insert gaps (`/` slash menu), layer-pill `plate@1` (`[分组]` + layers + `单值 | 平铺列表 | 等比序列` + right-click well ops), `data_table@1` header `Popover`, `figure@1` `Ctrl+V` clipboard PNG paste into `./assets/`, and `param_table@1` inline `记偏离` deviation input.
- **Single `.asterml` SSOT (no separate SQLite / `Design / Run / Notebook` split)**: one `.asterml` file = one experiment archive (plan, execution, observations, and readings live together). Local `.asterlab/cache/index.json` is a disposable rebuildable acceleration cache; there is no `Runs.dll` or SQLite `records` store.

Write boundaries (no exceptions):

- **Committed-version projection**: editing updates local document preview immediately, while cross-surface projections (`TabHome` `AgendaForDate`, `TabCalendar`, `VaultIndex`, global timer badges) consume only committed on-disk `.asterml` versions via `VaultEventBus`. Timer countdown ticks refresh memory-only without writing disk or re-indexing.
- **`ModeLab` anti-accidental-edit & `plan_snapshot` immutability**: switching to `ModeLab` (`实验模式 · 防误触`) locks existing plan prose and module structure at the UI layer and opens only execution slots (`checklist`, `timer`, `> [!obs]`/`> [!dev]` in-situ observations, `data_table@1` readings, and the end-of-document blank observation area). The first real execution action pins an immutable `plan_snapshot` in `.asterlab/plan-snapshots/<sha256>.asterml`; `ModeReview` (`回顾`) compares live execution against that frozen snapshot read-only.
- **Workbench → Experiment explicit writeback (`ToolWritebackTarget`)**: `TabWorkbench` retains session drafts across tab/pane switches and writes back only to an explicitly bound `ToolWritebackTarget{DocumentPath, StepID, AnchorID, Mode}` after preview confirmation via `internal/astercmd` (never inferring the target from the currently active tab).
- **Data fidelity (`data_table@1` & `./assets/`)**: instrument CSV/TSV/XLSX imports archive raw source bytes into `./assets/` with `source_asset` / `source_name` / `source_sha256` / `imported_at` provenance, require explicit plate choice when `>= 2` plates exist, and keep raw readings distinct from derived calculations and outlier exclusion flags.

### 1.1 `plan_snapshot`: frozen vs plan preview

`ModeReview` and `plan_snapshot` distinguish two states and must never conflate them:

- **方案快照已锁定** — an execution action has pinned `.asterlab/plan-snapshots/<sha256>.asterml` and recorded `plan_snapshot` in frontmatter. Plan-vs-actual review compares against that immutable hash (protected from ephemeral history pruning).
- **纯浏览 / 未锁定** — merely viewing `ModeLab` without an execution write does not prematurely freeze or mutate `stage: in_progress`.

### 1.2 In-situ observations vs plan structure

In-situ observations (`> [!obs]`, `> [!dev]`) and `ModeLab` end-of-document blank notes record execution context with timestamps without mutating frozen plan steps. Derived statistical summaries (`astercore.AnalyzeDocument`) are read-only projections over `data_table@1` and never overwrite raw observations.

### 1.3 Workbench → Experiment: explicit `ToolWritebackTarget`

When launched from an experiment, `TabWorkbench` captures an explicit `ToolWritebackTarget` (validated against `ExpectedDocHash` and `StepID`/`AnchorID` before commit). When opened standalone or after the target document closes, the user must explicitly choose the destination experiment and step before committing through `astercmd`.

## 2. Enforceable UX principles

Each principle has a test that fails the change, not a slogan.

**P1 Task first.** Exactly one primary action is visible per surface without
scrolling at 900×600. *Test:* at 900×600 the primary control is in the initial
viewport; everything else may be below the fold.

**P2 Progressive disclosure.** Default view shows only what is needed to decide
the next action. Parameters, versions, block ids and provenance live in the
inspector, a detail section, or an expanded row. *Test:* no raw identifier
(`uuid`, `step-id`, `block-version-id`) is visible in a default view; each is
reachable in ≤1 click.

**P3 One component language.** Use existing Onevra/MyGo components and the
theme tokens. No new visual vocabulary per page. Scientific widgets (plate,
workflow canvas, result grid) may be specialised but must share spacing, type
scale, state colours and focus behaviour. *Test:* the page uses no literal
colour or font size outside the theme; new widgets reuse `components.*`.

**P4 Content decides layout.** A plate is a matrix, a workflow is a graph, a
record is a table, a protocol is a document. Do not wrap everything in the same
card. *Test:* the surface's main region is the shape of its content, not a
stack of cards.

**P5 State is explicit and recoverable.** Every surface names the state in the
same words, and every failed or unsaved state offers a way back. *Test:* the
state word comes from §3; a failure shows cause + retry; navigation and restart
do not silently discard a draft.

**P6 Freeform-first and progressive formalization (自由文档是默认状态，科学结构按需赋予).**
A blank `.asterml` opens as plain writing paper; ordinary Markdown without any
fenced scientific module (`step`, `group_table`, `plate`, `calculator`) is a
valid, complete, saveable, and exportable experiment record. Built-in experiment
templates / recipe wizards MUST NOT be required or foregrounded as creation
gates. Generic modules and `AsterViz` are opt-in expressive tools rather than
authoring constraints. *Test (`Blank Notebook Test`)*: a human researcher with
0 AI, 0 preset templates, and 0 hand-written YAML can write freeform text,
insert modules via `/` on demand, bind plates/calculators visually, execute in
`ModeLab`, save, and reload without data loss.

**P7 100%-certain-only blocking and calm diagnostics (仅百分百确定错误允许阻断).**
`SeverityBlocking` is strictly limited to 100%-certain hard errors: syntax/parse
corruption, physical/mathematical impossibility (such as `target > stock` on
compatible units or negative/non-finite quantities), duplicate well or revision
write conflicts, and locked `plan_snapshot` write attempts. Heuristic,
wording, provenance, or unmodeled-context findings (e.g., prose mentioning
`"CLSM"`/`"玻底皿"` without a `dish` container, `"显著"`/`"协同"` phrasing,
non-standard group roles like `synergy`, unmapped draft `samples`, or
`stage: planned` containing reference tables) MUST NEVER emit `Blocking` and
MUST NOT inject an always-expanded diagnostic panel above the writing canvas;
when relevant to explicitly declared modules, they remain quiet, opt-in
`Advisory` or inspectable hints inside `关联与诊断`.

## 3. State vocabulary

One word per state, used identically in every surface:

| State | Meaning | Surface treatment |
|---|---|---|
| `设计中` | design missing objective/steps/modules/title | warning pill naming exact missing gap |
| `方案就绪` | `AsterCore` completeness rules pass | success pill; ready for execution |
| `实时保存` / `实时已保存` | Obsidian-style instant sync active & persisted | quiet metadata / success pill; no manual Save |
| `未保存` | offline/failed write with local draft preserved | warning pill + error cause + retry |
| `校验中` | `AsterCore` assessment running | keep content readable while checking |
| `进行中` / `已完成` / `未开始` / `阻塞` | experiment or step execution status | step row, home/calendar agenda & header pill |
| `未解析` | a required binding is missing | warning; never silently substituted |
| `已冻结` / `方案快照已锁定` | immutable `plan_snapshot` pinned | lock affordance in `ModeLab` / `ModeReview` |
| `记录已锁定` | signed/sealed final experiment archive | opens read-only; edit modes locked |

`组织节点` (organizational step) is a node type, not a task state: it renders
without a status dot and without counts.

## 4. Layout contract

Breakpoints: **≥1360 wide**, **1100–1359 medium**, **<1100 narrow** (covers
900×600). Layout must be correct at 1360×880 and 900×600; other sizes are
derived.

- **Obsidian Shell (`internal/shell/`):** 40px Ribbon + Vault File Tree (`file_tree.go`), peer `PaneNode` split tree with per-pane tab bars & 4-way edge drag-to-split overlays (`LiquidSplitTransition`), Back/Forward chrome + `Ctrl+O/K` palette + `Ctrl+Shift+F` Vault Global Search, 24px bottom Desktop Status Bar, and slim 3-tab Right Companion Drawer (`步骤大纲`, `速算与计时`, `关联与诊断`).
- **Home (`TabHome`, `internal/shell/home.go`):** global pinned non-closable entry using pane content width `contentW` + `IsMobileLayout(c)` across 3 tiers (`contentW >= 820dp` 60/40 asymmetric two-column, `< 820dp` single-column, mobile single-column): 7-day week strip + `AgendaForDate` + priority resume strip + fixed top-right `+ 新建实验` + workbench quick tools + single-line `HomePins` (`.asterlab/local.json`) + recent experiments.
- **Experiment Calendar (`TabCalendar`, `internal/shell/calendar.go`):** closable global singleton opened via Home `完整日历 ↗` or Ribbon; minimal top bar (`YYYY 年 MM 月`, `‹ 今天 ›`, `月 | 周`, search, `＋ 新建实验`), seamless month cells or `08:00–20:00` Week time grid, circular Today pill, drag-to-schedule/reschedule drop targets, double-click cell create dialog (project folder + template + date), and day Popover.
- **UnifiedLive Experiment Canvas (`TabFile`, `experiment_page.go`):** 1-row breadcrumb header (`项目 / 标题` + `编辑 | 实验 | 回顾 | 源码` modes + `Ctrl+F` in-page find + copy + `⋯`), unframed `# Title` + property pills (`日期` / `项目` / `状态`), Live-Preview step stream with collapsible step headers, hover `⋮⋮` drag handles, `+` insert gaps, `/` slash menu, and collapsible bottom `读数自动汇总` / `AsterCore` projection card; `checklist`, `subflow` & `timer` remain interactive in both `编辑` and `实验` modes, persisting directly to `.asterml` alongside File Recovery snapshots (`.asterlab/snapshots/` and pinned `.asterlab/plan-snapshots/`).
- **Unified Workbench & Pantry (`TabWorkbench` / `TabPantry`, `tools.Workspace`):** global singleton hosting Pantry reagent shelf, Cryo/PCR boxes, Vivarium, Plate Studio, Dilution Calc, and reference SOP examples with draft persistence and explicit `ToolWritebackTarget` routing.

Primary-action budget: one accent-filled control per surface. Everything else is
secondary or icon-with-tooltip, and every icon-only control has a text tooltip.

## 5. Required input for any UI task

A UI task is not actionable until all five are present:

1. Real-window screenshot of the current surface at 1360×880 and 900×600.
2. The surface's job, quoted from §1.
3. The user scenario ("who is doing what, coming from where, going where").
4. The component and layout constraints from §2 and §4.
5. Acceptance checks from §6.

An agent must propose 2–3 layout options with tradeoffs and a recommendation
before writing production code. Direct audit→code is not allowed.

## 6. Definition of done for a page

A page change is done only when all hold:

- [ ] Primary action visible without scrolling at 900×600 (P1).
- [ ] No raw identifier in the default view (P2).
- [ ] No literal colour/size outside the theme (P3).
- [ ] Main region matches content shape (P4).
- [ ] Every state uses §3 vocabulary; failure has cause + retry (P5).
- [ ] Draft survives navigation away and back.
- [ ] 1360×880 and 900×600 screenshots attached to the change.
- [ ] Existing page-level tests still pass; new behaviour has one focused test.

## 7. Rule ids

Cite as `UX-IA-<n>`, `UX-P<1-5>`, `UX-STATE`, `UX-LAYOUT`, `UX-DONE`. Example:
"Run recording moved above procedure — UX-P1, UX-LAYOUT".

## 8. Design system

`docs/product/design-system.md` is the enforceable visual contract behind P3: the
single token source, the 4-multiple spacing scale, the three radii, the
requirement→component table (Do/Don't) and the copy rules. A UI task must read it
before writing code.

Binding on every UI task:

- Generic colors, radii, and control heights come from `Tokens`; typography
  uses text tokens or theme-scaled `t.Rem`, and spacing uses spacing tokens or
  `t.Space`. Scientific semantic colors may only use named palettes registered
  in `docs/product/design-system.md` §1; call sites must not contain literals.
  Violations fail P3.
- Pick the component from the table first; restyle later, never the reverse.
- A new component is allowed only when neither `oneo-me/onevra/source/components`
  nor an existing package has an equivalent, and it must be registered in the
  table with a reason.
- The PR carries a `## 设计一致性` section: tokens used, components reused, new
  components (if any) and why. `UX-DESIGN` is the rule id for these items.

## 9. Obsidian Settings, Context Menus & Mobile Adaptive Layout

- **Settings (`Ctrl+,` / gear icon, `internal/shell/settings.go`)**: Built on `onevra/components.Settings` with real-time search across 6 categories (`实验库与文件`、`外观与主题`、`文档与实验默认`、`快捷键`、`移动端与触控适配`、`关于实验库与数据`), persisting theme preset (`obsidian` default / `zinc` / `warm`), `LiquidGlass` toggle, mobile pull-down action, auto-hide dock, and edit toolbar preferences to `<Vault>/.asterlab/config.json`.
- **Context-Menu-First Ergonomics (`UX-CLEAN-UI`)**: Secondary operations (file tree rename/move/duplicate/template/delete, pane split/close/pin, calendar quick-create, step block cut/copy/paste/reorder, plate invert/edge-select/outlier-mark/export CSV&PNG) live in native `components.ContextMenu` popups rather than cluttering rows with permanent buttons.
- **Obsidian iOS 26 Mobile Shell & Dual-Mode Liquid Glass (`internal/shell/mobile.go`, `internal/theme/theme.go`)**: Below `680dp` viewport width or on `android`/`ios` (or `ForceMobilePreview`), collapses to single-pane focus with open top center (`ScrollEdgeSoft` top feather, `40dp` circular drawer orb on left, twin-icon mode/`⋯` glass pill on right), borderless `Tok.Elevated` cards (`实验属性`, compact `实验分组`, day agenda), centered icon-only Liquid Glass bottom capsule (`<` · `>` · `🔍` · `+` · `[N]` · `≡`) that auto-hides on downward scroll and morphs into an icon-only Edit Toolbar in `ModeEdit`, 2-column Tab Switcher card grid, pull-down Quick Action, and left/right edge-swipe `Dragged()`/`DragVelocity()` drawers with Obsidian's 3-tier bottom control island. Light glass uses milky `glass.Regular` (76%); Dark glass prevents Glass-on-Glass washout and uses smoked `glass.Clear` (84%) + `rgba(255,255,255,0.14)` specular rim.
