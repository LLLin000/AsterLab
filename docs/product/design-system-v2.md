# AsterLab Design System v2 — Quiet Studio Craft Specification

> **Status**: Authoritative pixel-level design specification for `feat/megaswarm-unified-v1` (supersedes wireframe border/pill conventions in [`design-system.md`](design-system.md)).
> **Aesthetic Benchmark**: **Craft Docs** (floating alabaster paper & warm framing) × **Things 3** (inset-grouped calm lists & borderless hierarchy) × **Linear / Arc** (tonal luminance ladder & floating workspace canvas) × **Apple iOS 26 / Raycast** (concentric soft geometry, recessed wells, fluid physical springs) × **Claude Artifacts** (single-surface compact scientific draft cards).
> **First Principle**: Depth comes from **luminance, subtle diffuse shadows, and typography** — never heavy borders, pill walls, or XP-era outlined toggles.

---

## §1 Color Architecture & 6-Tier Luminance Ladder (`PresetPaper` v3)

### Light Mode — Luminous Porcelain Studio (Cool Porcelain, Zero Beige)
| Semantic Role | Token | Exact Value | Notes |
|---|---|---|---|
| Window Chrome / Left Icon Rail | `RailBackground` | `#F2F4F7` | Cool porcelain chrome backdrop |
| Sidebar / Tree / Pane Surround | `SidebarBackground` | `#F5F7FA` | Floating pane surround |
| Primary Paper Canvas | `Canvas` | `#F9FAFC` | Luminous porcelain paper |
| Lifted Card / Sheet / Active Pill | `Surface` | `#FFFFFF` | Crisp lifted plane above `Canvas` |
| Subtle Hover / Chip / Secondary Fill | `Elevated` | `#F1F4F8` | Quiet tonal contrast without borders |
| Recessed Track / Search / Segmented Track | `RecessedWell` | `#EAEFF5` | Borderless sunken container fill |
| Selected Tree / Table / Active Tint | `SelectedRow` / `AccentSoftBg` | `#E5EBF3` | Crisp tonal selection |
| Primary Ink / CJK Copy | `Text` | `#11141B` | Deep ink-navy (zero harsh `#000` glare) |
| Secondary / Metadata / Units | `TextMuted` | `#636B7A` | Readable cool slate |
| Primary Monochromatic Accent | `Accent` / `AccentHover` / `AccentText` | `#141821` / `#252B3B` / `#FFFFFF` | Single primary action per surface |
| Hairlines & Borders | `Border` / `BorderSubtle` / `BorderStrong` / `HairlineDivider` | `rgba(15,23,42,0.075)` / `rgba(15,23,42,0.05)` / `rgba(15,23,42,0.14)` / `rgba(15,23,42,0.055)` | Whisper structural containment only |
| Diffuse Shadows | `ShadowAmbient` / `ShadowColor` | `rgba(15,23,42,0.05)` / `rgba(15,23,42,0.12)` | Soft atmospheric lift |
| Semantic Signals | `Success` / `Warning` / `Danger` | `#0F8A5F` / `#B45309` / `#DC2626` | Pill badges use **10%–13% alpha fill + `0px` border** |
| Info (Instrument Cobalt) | `InfoText` / `InfoBg` | `#2563EB` / `rgba(37,99,235,0.09)` | Precision-instrument info signal; preserved by `populateAliases` |

### Dark Mode — Obsidian Quartz Glass (Zero Black Smear, Zero White Haze)
| Semantic Role | Token | Exact Value | Notes |
|---|---|---|---|
| Window Chrome / Left Icon Rail | `RailBackground` | `#0A0C11` | Deep studio rail |
| Sidebar / Tree / Pane Surround | `SidebarBackground` | `#0E1117` | Receding surround |
| Primary Paper Canvas | `Canvas` | `#11151D` | Quartz-blue graphite canvas |
| Lifted Card / Sheet / Active Pill | `Surface` | `#171C27` | Lifted card surface + top rim |
| Subtle Hover / Chip / Secondary Fill | `Elevated` | `#1F2634` | Subtle elevation |
| Recessed Track / Search / Segmented Track | `RecessedWell` | `#0C0F15` | Borderless sunken track |
| Selected Row / Active Pill | `SelectedRow` / `AccentSoftBg` | `#263042` | Clean active row contrast |
| Primary / Secondary Ink | `Text` / `TextMuted` | `#F1F4F9` / `#8B95A8` | Comfortable cool off-white |
| Primary Accent | `Accent` / `AccentHover` / `AccentText` | `#F1F4F9` / `#FFFFFF` / `#10131A` | Clean monochrome primary CTA |
| Optical Rim & Hairlines | `Border` / `BorderSubtle` / `BorderStrong` / `HairlineDivider` / `SpecularRimTop` | `rgba(255,255,255,0.075)` / `rgba(255,255,255,0.045)` / `rgba(255,255,255,0.14)` / `rgba(255,255,255,0.055)` / `rgba(255,255,255,0.10)` | Top-lit studio lighting |
| Diffuse Shadows | `ShadowAmbient` / `ShadowColor` | `rgba(0,0,0,0.34)` / `rgba(0,0,0,0.52)` | Pure black backdrop occlusion |
| Info (Instrument Cobalt) | `InfoText` / `InfoBg` | `#60A5FA` / `rgba(96,165,250,0.13)` | Precision-instrument info signal |

---

## §2 Elevation & Shadow Mathematics (Exact Pixel Values)

Every elevated container MUST preserve the host element's layout direction (`el.Style(...)` in `craft.ApplyElevation` — NEVER `el.BaseStyle(...)` which wipes out `ui.Row()` horizontal layout!).

| Elevation Tier | Surface & Radius | Border | Light Shadow (`X / Y / Blur / Color`) | Dark Shadow & Optical Rim |
|---|---|---|---|---|
| `LevelCanvas` | `tok.Canvas`, `0` | None | None | None |
| `LevelSurface` (Floating workspace pane, lifted tab pill) | `tok.Surface` or `tok.Canvas`, `PanelRadius (14)` | `1px tok.BorderSubtle` | `0 / 1 / 3 / tok.ShadowAmbient` | `TopLitBorder(1px)` |
| `LevelCard` (Home agenda group, Chat artifact, 3-layer review card) | `tok.Surface`, `PanelRadius (14)` | `1px tok.BorderSubtle` | `0 / 2 / 8 / tok.ShadowAmbient` | `TopLitBorder(1px)` + `0 / 2 / 10 / tok.ShadowAmbient` |
| `LevelFloating` (Composer, Popover, Menu, Bottom Dock) | `tok.Surface`, `16–18px` (`DialogRadius`) | `1px tok.Border` | `0 / 8 / 26 / tok.ShadowAmbient` + `0 / 2 / 6 / tok.ShadowAmbient` | `TopLitBorder(1px)` + `0 / 10 / 30 / tok.ShadowColor` |
| `LevelModal` (Command Palette, Settings, Dialog) | `tok.Surface`, `DialogRadius (18)` | `1px tok.BorderStrong` | `0 / 16 / 44 / tok.ShadowColor` | `TopLitBorder(1px)` + `0 / 18 / 48 / tok.ShadowColor` + pure black `tok.Scrim` |
| `RecessedWell` (Segmented tracks, Search input, Metric wells) | `tok.RecessedWell`, `ControlRadius (8)` or concentric inner | **`0px` outer border** | `InsetShadow(0, 1, 2, 0)` | `InsetShadow(0, 1, 2, 0)` |

---

## §3 Soft Precision Geometry & Strict 4px Concentric Grid

- **Corner Radii (4 Tiers Only)**:
  - `ControlRadius`: **`8px`** (buttons, inputs, segmented pills, tree rows)
  - `PanelRadius`: **`14px`** (floating workspace sheets, cards, grouped lists, `DraftWidgetCard`, Run panels)
  - `DialogRadius`: **`18px`** (floating Chat Composer, Command Palette, Modal Dialogs, Settings sheets)
  - `PillRadius`: **`999px`** (badges, status dots, monochrome send/stop button, floating glass dock)
- **Concentric Inner Radii Formula**: `R_inner = max(2, R_outer - pad)` via `tokens.ConcentricRadius` / `tok.InnerPanelRadius(pad)`.
  - Inside `14px` track with `4px` padding -> inner active pill is `10px`.
  - Inside `14px` card with `12px` padding -> nested well uses `tok.InnerPanelRadius(tok.Spacing4)` (`10px`) or `ControlRadius` (`8px`), NEVER sharper than container or equal outer radius.
- **4px Grid Spacing**: `Spacing4 (4)`, `Spacing8 (8)`, `Spacing12 (12)`, `Spacing16 (16)`, `Spacing20 (20)`, `Spacing24 (24)`, `Spacing32 (32)`, `Spacing48 (48)`.

---

## §4 Typography Scale, Weight Discipline & CJK Rules

> Heavy `Bold` (`700`) everywhere makes CJK interfaces look clunky and dated. Restrict `Bold` exclusively to rare focal highlights; use **`Semibold` (`600`)** for headings and **`Medium` (`500`)** for interactive controls, settings items, and list rows.

| Role | Size | Weight | Color / Features |
|---|---|---|---|
| `PageTitle` (`今天`, `设置`, Doc H1) | `24px` (`TextPage` / `22–24`) | `Semibold` | `tok.Text`, tight heading rhythm |
| `SectionTitle` / Doc H2 / Card Hdr | `16px` (`TextSection`) | `Semibold` | `tok.Text` |
| `CardTitle` / Mobile Nav Bar | `14.5–15px` | `Semibold` | `tok.Text` |
| `Body` Prose (Markdown CJK) | `14–15px` (`TextBody`) | `Regular` | `tok.Text`, `LineHeight 1.72` |
| `Control` / List Item / Settings Row | `13.5–14px` (`TextData`) | **`Medium` (NEVER `Bold`)** | `tok.Text` |
| `HeroMetric` Value | `18–20px` | `Semibold` | `tok.Text` + `FontFeatures("tnum")` |
| `HeroMetric` Unit (split beside value!) | `12px` | `Regular` | `tok.TextMuted` (`13.2` + `µL`, NOT bold giant unit!) |
| `Meta` / Caption / Badge / Table Header | `12–13px` (`TextMeta`) | `Regular` or `Medium` | `tok.TextMuted` + `tnum` |

---

## §5 Pixel-Exact Anatomy Across ALL 14 Components & Surfaces

1. **`craft.ApplyElevation` & Layout Fix**: Must apply `el.Style(ElevationStyle(...))` — NEVER `el.BaseStyle(...)` — so elevated `ui.Row()` components (`home-resume-row`, banners, split rows) always lay out horizontally.
2. **`Button`**:
   - `Primary`: `tok.Accent`, `tok.AccentText`, `Radius(8px)`, `Padding(4, 16)`, `Height(32–36)`, subtle `BoxShadow{Y:1, Blur:3, ShadowAmbient}`, `0.97` tactile press.
   - `Secondary`: `tok.Surface` (Light) / `tok.Elevated` (Dark), `1px tok.Border`, `0/1/2` shadow, `Radius(8px)`.
   - `Ghost`: transparent resting, `tok.GhostHover` on hover, `Radius(8px)`.
3. **`Badge` & `wave1StatusBadge` (Zero Badgeitis!)**:
   - **Always `BorderWidth(0)`** borderless soft tonal fill (`Success/Warning/Danger` at `10%–13%` alpha; `Neutral` at `tok.Elevated`), `MinHeight(22px)`, `Padding(0, 8px)`, `Radius(999px)`, `FontWeight(Medium)`, `AlignSelf(Center)`.
   - NEVER render >2 badges in a block header; collapse technical metadata (`对数 kDa 标尺 · 2刀裁切 → 3条带 · 来源凝胶 · 规划校准`) into a single `·`-separated muted metadata line!
4. **`TabsSegmented` (Replacing Walls of Bordered Buttons)**:
   - Borderless `tok.RecessedWell` track (`BorderWidth(0)`, `Padding(3–4px)`, `Radius(ControlRadius or PanelRadius)`).
   - Active tab rendered as lifted `tok.Surface` pill with concentric inner radius and crisp `0 / 1 / 3` shadow.
   - Any selector with 2–6 mutually exclusive options (e.g. `CCK-8 / BCA`, `按 Blank / 仪器已扣 / 不扣`, `Control / Drug A / Drug B`, Run ops) MUST use a compact segmented track, NEVER separate bordered buttons.
5. **`Input` / `SearchBar` / `Select`**:
   - Borderless resting fill `tok.RecessedWell` (`BorderWidth(1)` subtle transparent or `tok.BorderSubtle`), `Radius(ControlRadius 8px)`, `MinHeight(34px)`, transitioning cleanly to `tok.Surface` + `tok.BorderFocused` ring on focus.
6. **`InsetGroupedList` (Things 3 / Apple Settings List Pattern)**:
   - NEVER draw a separate outer border card around every single list item!
   - Wrap a group's rows in ONE `tok.Surface` card (`Radius(14px)`, `1px tok.BorderSubtle`, `LevelCard` shadow) with `1px` `tok.HairlineDivider` (indented or full width) between rows, `MinHeight(46px)`, `Padding(10, 14)`.
7. **`FloatingCanvasShell` & `PaneTabBar` (Beyond Obsidian!)**:
   - Desktop workspace rests on `tok.SidebarBackground`; each active leaf pane is framed as a **floating paper sheet** (`Padding(0, 8, 8, 0)` around `tok.Canvas`, `Radius(14px)`, `1px tok.BorderSubtle`, `LevelSurface`).
   - Pane tab bar drops heavy full-width horizontal seams; active tab is a borderless lifted `tok.Surface` pill (`Radius(8px)`, subtle shadow), pinned `主页` tab is ultra-compact.
   - File tree empty state is cleanly left-aligned with a subtle ghost/secondary `+ 新建实验` button; status bar blends quietly into `tok.SidebarBackground` (`Height(26px)`).
8. **`TabHome` (`home.go`)**:
   - **Priority Focus Banner (`home-resume-row`)**: Horizontal asymmetrical bar (`LevelCard`, `Padding(14, 16)`) — Left: `3px` vertical rounded amber/accent bar + `36×36` circular tinted icon well + left-aligned `Semibold` title + muted metadata (`结晶紫染色 · 已逾期`); Right: clean `继续 →` button.
   - **Week Date Strip**: Borderless `tok.RecessedWell` (`Padding(4px)`, `Radius(14px)`); active day is a **lifted `tok.Surface` white/graphite pill with subtle shadow and crisp dark/light ink** (replacing stark black block!).
   - **Agenda / Pins / Recent**: All lists use `InsetGroupedList` (`tok.Surface` group + hairline row dividers). Bench tool tiles use `tok.Surface` + `36×36` soft tonal icon wells + `Medium` labels.
9. **`CommandPalette` & `Settings`**:
   - Command Palette (`DialogRadius 18px`): recessed borderless search row where placeholder fits with plenty of margin (never mid-word truncated), left-aligned section headers (`快捷命令`, `11.5px Medium TextMuted`), and **distinct semantic Lucide icon per action** (no identical `⌘` icon repeated on every row!).
   - Settings: `Medium` row labels, recessed search input, single clean `设置` header without redundant gear icon beside it.
10. **`UnifiedLive` Editor & Matrix Blocks (`experiment_page.go`, `vizui`)**:
    - Generous centered canvas padding (`Spacing24`–`Spacing32`), clean borderless property pills, `1.72` CJK line height, `Semibold` H1/H2/H3.
    - Eliminate harsh `#18181b` black-outlined XP toggles (like `COL1 对照:开` / `同步生成玻片`): use soft borderless tinted chips or clean secondary pills (`BorderColor(tok.Border)`).
    - Matrix `• 已分配` cells use soft translucent tonal fills (`12%–16% alpha`, `BorderWidth(0)` or whisper hairline), NEVER chunky outlined capsules.
11. **`ModeLab` Run Console & 3-Layer `ModeReview` (`run_lifecycle_ui.go`, `vizui`)**:
    - Operation selector = single borderless `tok.RecessedWell` horizontal bar with lifted active pill.
    - `分析方法绑定` = **3 inline borderless segmented pickers** inside a single calm bar + right `运行分析` button (zero wall of 9 bordered boxes!).
    - `CCK-8` summary = **borderless aligned 4-column tabular mini-table** (`组别 | 独立单位 | 均值 ± SD | 相对活力` + `4px` horizontal vitality bar), replacing 5 giant gray prose pills while preserving all scientific stats text cleanly!
    - Wave 4 WB / Thermocycler: quiet `·`-separated metadata line + clean single tonal card with hairline strip dividers; zero raw `blk-plate-gel` / `0 孔` leaks in human views.
12. **`AsterNous` Chat `DraftWidgetCard`, `Composer` & Docked Drawer (`AsterNous/ui`, `shell`)**:
    - **Single Drawer Header**: Merge `[⚙]` and `[×]` into ONE clean `40px` header (`AsterNous` + `[⚙]` + `[×]`) — eliminate the double `AsterNous` stacked header!
    - **No Eyebrow Pill**: Remove `试算草案` floating above title; place borderless status badge (`试算草案` / `✓ 已写入文档` + `Rev N`) cleanly on the RIGHT of the `Semibold` title row.
    - **Balanced 3-Column Recessed Metric Well**: Full-width `tok.RecessedWell` (`BorderWidth(0)`, `InnerPanelRadius(4)`, `Padding(12, 16)`) with 3 equal columns splitting large `19px Semibold tnum` number from quiet `12px TextMuted` unit and sublabel, paired with a `6px` borderless liquid bar (`renderCompactProportionalBar`).
    - **Card Footer**: Whisper `tok.HairlineDivider`, `ButtonGhost` `调整参数 ▾` + `复制结果` left, primary `确认写入文档` right (quiet `✓ 已写入` text after commit).
    - **Floating Composer**: `DialogRadius (18px)` floating capsule with `LevelFloating` shadow, smooth focus ring, borderless Effort/Model selector chips, and **calm monochrome circular Send/Stop icon button** (NEVER a glaring salmon/red stop square!). Chat scroll view MUST include generous bottom padding so the lowest card is NEVER clipped behind the floating composer!
13. **Mobile `402×874` (`internal/shell/mobile.go`)**:
    - Crisp `17px Semibold` nav header, `15px Semibold` card titles, iOS 26 borderless inset-grouped cards on `tok.Canvas`, generous scroll bottom padding (`>= 104dp`) + `ApplyEdgeFadeY` feather above `mb-dock-static` so the last agenda row is NEVER occluded behind the floating dock; Light `glass.Regular` (76%) / Dark `glass.Clear` (84% smoked + `SpecularRimTop`).

---

## §6 Motion & Micro-Interaction Physics

Reuse `internal/theme/motion.go` + `AsterUI/motion` exclusively (`Oklab: true`, `ReduceMotion`-safe):
- `MotionMicro` (`100ms EaseOut`): hover fills, `:active` `0.97` tactile scale, grip handles.
- `MotionSnappy` (`160ms` critically damped spring): active segmented/tab/date pill slides (`SharedPillTransition`), toggle knobs, send/stop morph.
- `MotionFluid` (`220ms, Bounce 0.04`): Chat `调整参数 ▾` drawer expand/collapse, Tufte annotations, `NumericRoll` timers/results.
- `MotionQuickPalette` (`95ms EaseOut`, `Scale 0.98, Y -4`): instant `Ctrl+K` / `Ctrl+O` entrance.
- `MotionDrawer` (`300ms`) / `MotionSheet` (`340ms`): 1:1 mobile edge-drag with velocity inheritance and `0.94` background depth recede.

---

## §7 Zero-Tolerance Hard Bans (QA Design Director Rejection Criteria)

1. **NO `BaseStyle` overwrite in decorators** (`craft.ApplyElevation` MUST NOT break `ui.Row()` horizontal layout).
2. **NO bordered status/metadata pills or per-row border-box soup** (badges have `0px` border; repeated rows use `InsetGroupedList` + hairlines).
3. **NO stark black XP-era outlines on active toggles/cells** (`COL1 对照:开` etc. use soft tinted pills, never `#18181b` heavy borders).
4. **NO eyebrow pills or stacked duplicate headers** (`DraftWidgetCard` status pill sits inline right; right drawer renders ONE header).
5. **NO heavy `Bold` on normal CJK list rows, navigation labels, or settings items** (use `Medium` / `Semibold`).
6. **NO >3 loose bordered option buttons in a row** (convert into borderless `TabsSegmented` recessed tracks).
7. **NO `tok.Text.Alpha(...)` washes** (causes Dark Mode white haze) and **NO sub-`11px` hardcoded sizes/literals**.
8. **NO content occlusion behind floating Composer or Mobile Dock**, and **NO leaked `blk-*`/`SC-*`/`SHA`/`0 孔` strings** in default views.
