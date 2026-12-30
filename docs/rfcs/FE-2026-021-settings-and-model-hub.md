# [FE-2026-021] 设置中心与 Tern 风格模型 / 角色管理中心

- **状态**：`Audited · Prototype Ready`（前端设置页标签零闪烁、快捷键录制与外观同步改造前须交付 Prototype）
- **模板类型**：纯前端 UI / 交互与配置持久化需求（`FE-RFC`）
- **归属模块**：
  - 宿主设置与外观：`AsterLab/prototypes/mygo-run/internal/shell/{settings.go, shell.go, hotkeys.go, command_palette.go}` + `internal/theme/theme.go` + `vault_host.go` + `internal/vault/{vault.go, local_state.go}`
  - Tern 风格模型与角色中心：`AsterNous/ui/{settings_view.go, model_overlay.go, model_roles.go, login_overlay.go, store_settings.go}` + `AsterNous/pkg/{auth, model}`
- **对标标杆**：Obsidian Settings（极速左导航 + 全局模糊过滤）× Tern Model Hub（6 语义角色映射 `@default/@fast/@deep/@research/@translate/@ocr` + 凭据写保护 + 零假绿）
- **关联与横切互链**：
  - 横切协议：[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（设置弹窗 `Esc` 退栈、快捷键录制冲突与焦点归位）、[`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md)（设置 → 同步分类内的局域网配对与云同步 Beta）
  - 消费表面：[`FS-2026-020`](FS-2026-020-plugin-host-protocol.md)（设置 → 插件 + 角色复用）、[`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md)（密度/缩放即时生效与 3.2K/移动端响应）、[`FS-2026-023`](FS-2026-023-asternous-agent-surface.md)（AsterNous 模型与安全确认模式实时生效）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成设置中心与 Tern 模型角色深审（6 处缺口）；待拍板偏好分层存储与二级模态栈后落地。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: na
open_gaps: 6
ceo_decisions:
  - id: "D-021-1"
    question: "设置内点 /login 或 /model 时是否保留设置弹窗在底层？"
    options:
      - "推荐：接入 XC-010 分层模态栈，Esc 仅退顶层平滑回到设置页"
      - "先关闭设置页再打开二级弹窗"
  - id: "D-021-2"
    question: "个人偏好（主题/缩放/快捷键/模型密钥）的持久化层级？"
    options:
      - "推荐：App 级全局默认 + Vault 级覆写双层合并"
      - "全部跟随单个 Vault 存储"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务流闭环** | `[~]` 已深审待批 | 桌面左导航 + 移动端两级推入 + 实时搜索 + 外观即时无残留 + Tern 6 角色配置 + 升级无损迁移 | 2026-12-29 |
| **中环 · 八维完备契约** | `8/8` 已深审 | 消灭标签切换 1 帧闪烁、消灭 `OwnedWrites`、收敛三处重复主题切换逻辑、补齐 `Ctrl+\` 录制与配置 Schema 版本化迁移 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 标签切换零闪烁/零 `OwnedWrites` 单测、5 预设×亮暗切换 0 残留断言、旧版 `config.json` 升级迁移测试 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 4 视口 × 5 预设（默认/暖纸/柔暖/冷灰/纯黑）+ 模型角色配置页 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-021-1** | **P0 渲染期写 Signal（`OwnedWrites`）与状态闪烁** | `internal/shell/settings.go:2340-2342`, `125-130` | ① 快捷键设置渲染体内直接执行 `ksSig.Set(curKS)`，触发 MyGo `OwnedWrites` 告警并在切回快捷键分类时引发重绘抖动；② `settingsSelect` 在 `existing.Peek() != cur` 时销毁重建 Signal 并依赖 `ui.Watch` 跳过首帧，切分类时偶发下拉框瞬闪默认项。 |
| **G-021-2** | **P1 外观主题切换逻辑三处分叉、易留残色** | `internal/shell/settings.go:1292-1330`, `1901-1924` & `command_palette.go:2897-2953` | 切换亮/暗/跟随系统/5 预设存在三套近乎相同但细节不一的实现（`applyThemeChoice`、预设卡片 `OnClick`、`applyQuickTheme`）：① 在 `ThemeSource="system"` 下选 `PresetDarkroom` 与浅色 OS 交汇时各分支行为略有差异；② 部分子视图（如自定义 `Darkroom` 边框或缓存画刷、插件 `ActiveTheme`）依赖 `c.Theme()` 而非统一 `SyncThemeLook()` 入口，偶发切主题后局部表面残留旧极性色。 |
| **G-021-3** | **P1 `Ctrl+\` 等标点快捷键无法重新录制** | `internal/shell/settings.go:2385` vs `hotkeys.go:120-128` | `hotkeys.go` 专门实现了 `formatKeyShortcutAccelerator(ks)` 补全 MyGo `Accelerator()` 遗漏的 `Ctrl+\` 等键，但 `settings.go:2385` 仍直接调用 `next.Accelerator()`（对 `Ctrl+\` 返回 `""` 并静默丢弃），导致用户一旦解绑「向右分屏」就再也录不回 `Ctrl+\`！ |
| **G-021-4** | **P1 配置升级与未知字段丢失风险** | `internal/vault/vault.go:117-145, 736-770` & `vault_host.go:468-601` | ① `.asterlab/config.json` 与 `.asterlab/local.json` 无 `schemaVersion` 字段，也不保留未知 JSON 扩展字段（降级或跨版本同步写回时会直接把新版本写入的配置键抹丢）；② `vault.go:125` 注释仍遗留旧名 `aurora`；③ `AsterNous` 的 `RoleModels` 与 `ApprovalMode` 存在独立于 Vault `config.json` 的存储路径，需明确跨设备/升级不丢边界。 |
| **G-021-5** | **P1 设置内打开 `/login` 或 `/model` 弹窗后返回链路断裂** | `AsterNous/ui/settings_view.go:55-67` | 在「设置 → AsterNous AI」点击 `管理登录 /login` 或 `选择模型 /model` 时，代码主动调用 `store.OnRequestCloseHostSettings()` 直接关掉宿主设置弹窗再开根层 Overlay；用户配完模型按 `Esc` 关闭 `/model` 后直接回到主文档，丢失了原本在设置页的上下文，体验割裂。 |
| **G-021-6** | **P2 语义词汇残留「阅读态」** | `internal/shell/settings.go:2194` & `settings.go:510` | 「默认打开视图」与快捷键 `doc.toggle_mode` 仍写作 `"编辑态 | 阅读态"` / `"切换编辑 / 阅读"`，与 `PRODUCT_AND_UX.md` 及铁律 5 统一的 **`设计 ↔ 执行`** 词表不一致。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-021-1** | 在设置 → AsterNous AI 内点 `/login` 或 `/model` 时是否保留设置弹窗在底层 | **(Recommended)** 接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 分层模态栈：`/login`、`/model` 作为第 2 层叠加在设置弹窗之上，完成后或按 `Esc` 仅退回顶层，平滑回到设置 → AsterNous AI 实时看到“已连接 N 个”与新模型。 | 维持现状关闭设置再开 Overlay（缺点：来回配置多个模型/角色时需反复重开设置）。 |
| **D-021-2** | 全局个人偏好（外观主题/密度/缩放/快捷键/模型密钥）的持久化层级 | **(Recommended)** **App 级全局配置（`~/.asterlab/app_prefs.json`）+ Vault 级覆写（`<Vault>/.asterlab/config.json`）双层合并**：个人外观、密度、快捷键与加密密钥（`mygo.Secrets`）跟人走、切换/新建 Vault 或升级版本永不丢失；项目默认目录、模板文件夹、自定义 `data/` 名等跟 Vault 走并可安全同步。 | 全部存在单个 Vault 的 `.asterlab/config.json`（缺点：新建第 2 个实验库时主题、快捷键、缩放全部打回默认）。 |
| **D-021-3** | 模型角色配置是否在设置 → AsterNous AI 中直接内联摘要展示 | **(Recommended)** 在「设置 → AsterNous AI」的「模型账号」卡下方增加紧凑 6 角色状态只读摘要条（`@default / @fast / @deep / @research / @translate / @ocr` 当前命中模型 + 诚实绿/灰点，点击直达 `/model` 角色配置页），让用户一眼看清各角色归属且不重复造两套表单。 | 仅保留单一“选择模型 `/model`”按钮（缺点：用户配完 PaperForge OCR 后找不到 `@ocr` 角色配置入口）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **零闪烁多分类设置中心（桌面双栏 + 移动端原生两级推入）**：
   - 分类清晰分组：工作区（`文件与库`、`外观`、`编辑器`、`快捷键`、`同步`）、扩展与智能（`AsterNous AI`、`插件`）、系统（`关于与更新`）。
   - 切换分类通过单一 `settingsBodyKey{cat, q}` 同步变更，**0 帧旧分类闪现、0 帧白屏、0 `OwnedWrites`**；全局拼音模糊搜索即时跨分类高亮过滤。
2. **外观与主题即时生效零残留**：
   - 5 套朴素中文名预设：`默认`（`paper`）、`暖纸`（`warm`）、`柔暖`（`amber`）、`冷灰`（`zinc`）、`纯黑`（`darkroom`，仅深色可用，切浅色自动回落至上次浅色预设）；严禁出现 `630nm 暗室红`、`aurora`、`obsidian` 等废弃或非主流命名。
   - 收敛单一 `Shell.ApplyAppearance(source, preset, density, textScale, liquidGlass, reduceMotion)` 写入口，确保主画布、三栏悬浮岛、底栏、弹窗、Markdown 编辑器、图表与已启用插件同帧无残留同步切换。
3. **Tern 风格模型与 6 语义角色管理中心**：
   - 统一登录/凭据管理（`/login`：API Key 仅写不读加密存 `mygo.Secrets`、掩码展示、环境变量回退透明标注）与模型/角色双标签页（`/model`：`模型列表` 认证源优先分组 + `角色配置` 6 角色表）。
   - **零假绿铁律**：`@ocr` 角色严格校验 `SupportsVision`，纯文本模型显式标为「不兼容视觉」并拒绝绿灯；未登录服务商折叠至单一「未登录」过滤胶囊，不铺满 14 个灰锁按钮墙。
4. **配置持久化与跨版本升级零丢失**：
   - 全部配置文件采用 `WriteFileAtomic` 原子写盘 + 保留未知字段（`Extra map[string]json.RawMessage`）+ `schemaVersion` 显式向前迁移，任何升级、降级或异常断电绝不清空用户配置或模型凭据。

### 明确不做（Non-Goals）
- 不在设置页与 `/login` `/model` `/skills` `/mcp` 之间复制两套重复表单（保持单真源路由）。
- 不允许将明文 API Key / Token / OAuth Refresh Token 写入 `.asterlab/config.json` 或任何可同步文件（硬红线）。
- 不做非主流霓虹皮肤、自定义任意 CSS 注入或花哨拟物开关。

---

## 2. 外环：面包板业务流（6 步回路）

1. **入口触点**：左下角设置齿轮、`Ctrl/Cmd+,`、`Ctrl+P` → `打开设置` / `切换外观主题…`、插件或 AsterNous 跳转 `OpenSettingsCategory(catID)`、移动端右上角菜单 → 设置。
2. **前置防呆**：
   - 浅色模式下选择「纯黑」预设置灰并附克制提示「切换到深色模式后可使用纯黑配色」；
   - 快捷键录制实时查重，冲突时就地展示冲突命令名并提供「替换绑定 / 取消」防覆盖误操作；
   - 模型角色绑定 `@ocr` 自动过滤仅展示具备视觉能力的模型。
3. **过程反馈**：
   - 外观/主题/密度/缩放切换即时同帧生效（`< 16ms`）；
   - 模型连通性探测、云同步测试连接与更新检查 `> 300ms` 展示行内加载态并可取消，过期回调按 `seq` 丢弃。
4. **终态收敛**：
   - 每次有效设置变更即时原子落盘（防抖 `150ms` 合并连续滑块/输入），API Key 保存后立即清空草稿输入框并切为 `已配置` 状态点；关闭设置弹窗焦点精准归位（[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)）。
5. **ERP 可恢复错误**：
   - 磁盘无权限/密钥链不可用时弹出右上角轻提示说明具体原因与恢复办法，并回滚界面控件到上次成功态，绝不静默假装已保存。
6. **跨表面同步**：
   - 主题/密度/缩放变更同帧同步全部标签页、分屏、右抽屉、悬浮备料速记本与已启用插件；
   - AsterNous 模型/安全模式保存后调用 `nousMgr.ApplySettingsAll` 同步所有并行聊天会话。

---

## 3. 中环：八维完备契约与接口设计

### 3.1 视觉解剖与 100% Token 绑定
```text
┌───────────────────┬───────────────────────────────────────────────┐  <- DialogRadius(18), 真实磨砂玻璃
│ 设置              │ 外观                                     [×]  │  <- 40px 顶栏 + HairlineDivider
│ [🔍 搜索设置…   ] │ ───────────────────────────────────────────── │
│                   │  主题模式        [ 跟随系统 | 浅色 | 深色 ]   │  <- 200px 左栏 SidebarBg.Alpha(0.86)
│ 工作区            │  配色方案   [■ 默认] [■ 暖纸]                 │     右栏 Canvas.Alpha(0.92)
│  ● 文件与库       │             [■ 柔暖] [■ 冷灰]                 │     100% tok.* Token
│  ● 外观      ◄选中│             [■ 纯黑（深色可用）]              │     12px TextData + 12px TextMeta
│  ● 编辑器         │  界面密度   [ 紧凑 ] [● 标准 ] [ 舒适 ]       │
│  ● 快捷键         │  界面缩放   [ 跟随系统 ▾ ]  Ctrl+= / - / 0    │
│  ● 同步           │  液态玻璃   [ ◉ ]    减弱动效   [ ○ ]         │
│ 扩展              │                                               │
│  ● AsterNous AI   │  (各分组走 components.SettingsGroup 发丝线卡) │
│  ● 插件           │                                               │
└───────────────────┴───────────────────────────────────────────────┘
```

### 3.2 `5+N` 状态机（零闪烁保证）
- `Closed` ↔ `CategoryView(catID)` ↔ `SearchView(query)` ↔ `NestedOverlay(/login | /model | /skills | /mcp)` ↔ `PluginDetailView(pluginID)`；
- **零闪烁铁律**：点击左侧导航分类时，使用批处理事务（或单 Struct Signal `settingsNavSig{Category, Query}`）在同一原子更新内完成 `Category = next` 且 `Query = ""`，禁止分两次独立 `.Set()` 触发中间帧闪现旧分类。
- **零 `OwnedWrites` 铁律**：严禁在渲染闭包内调 `sig.Set(...)`（立即修复 `settings.go:2341`）；所有外部值→Signal 同步统一在事件回调或 `ui.Watch` apply 阶段执行。

### 3.3 命中、键盘与中文 IME
- 设置搜索框配备双层 IME 守卫（`OnKey` + `Composing()`）；
- 快捷键录制器使用 `formatKeyShortcutAccelerator(next)` 完整支持 `Ctrl+\`、功能键与方向键，支持「清除解绑（`"none"`）」与「恢复默认」；
- `Esc` 退栈遵守 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)：录制中 `Esc` 取消录制 → 嵌套 `/model`/`/login` `Esc` 退回设置 → 插件详情 `Esc` 退回插件列表 → 设置根层 `Esc` 关闭设置并归位焦点。

### 3.4 四档视口 × 四套主题防御布局
- `3.2K` / `1440`：居中 `840×620` 磨砂模态窗（`3.2K` 舒适密度按 `EffectiveScale()` 矢量等比放大，不缩成邮票）；
- `960`：自适应缩宽至 `min(840, winW-48)`，控件行 `Wrap(true)` 防挤压截断；
- `402×874`（移动端）：原生全屏两级推入导航（Level 1 分组列表 → Level 2 带左滑返回手势详情页 + 单次 `SafeArea` + `≥ 44dp` 触控目标）。

### 3.5 文案与权威词汇红线
- 主题预设名唯一允许：`默认`、`暖纸`、`柔暖`、`冷灰`、`纯黑`；
- 默认打开视图统一为：`设计态` / `执行态`（替换旧词「编辑态 / 阅读态」）；
- 模型认证状态诚实用语：`已就绪 N 个来源` / `尚未登录云端服务商` / `不兼容视觉（需多模态模型）`。

### 3.6 配置持久化 Schema 与升级不丢契约
```go
// AppPrefs 持久化于 ~/.asterlab/app_prefs.json（跨 Vault 跟随用户，升级保留未知字段）
type AppPrefs struct {
    SchemaVersion int                        `json:"schemaVersion"` // 当前 = 2
    ThemeSource   string                     `json:"themeSource,omitempty"`
    ThemePreset   string                     `json:"themePreset,omitempty"` // paper|warm|amber|zinc|darkroom
    LiquidGlass   *bool                      `json:"liquidGlass,omitempty"`
    TextScale     float32                    `json:"textScale,omitempty"`
    Density       string                     `json:"density,omitempty"`     // compact|default|comfortable
    ReduceMotion  bool                       `json:"reduceMotion,omitempty"`
    Hotkeys       map[string]string          `json:"hotkeys,omitempty"`
    Extra         map[string]json.RawMessage `json:"-"` // 保留高版本未知字段，写回不抹除
}
```
- **升级迁移不变量**：
  - 旧 `aurora` / `obsidian` 预设静默迁移为 `paper`；旧 `"read"` 打开模式迁移为 `"run"`（兼容旧字段读取）；
  - 首次升级检测到无 `app_prefs.json` 时自动从上次打开的 Vault `config.json` 迁入个人外观/快捷键，用户无感知且 0 设置丢失；
  - 敏感凭据（API Key / Exa Key / OAuth / LAN Bearer）永不进入 JSON 文件，统一存 OS 密钥链（`mygo.Secrets`）。

### 3.7 横向兄弟清扫清单
| 兄弟入口 | 源码位置 | 对齐核查点 |
|---|---|---|
| `Ctrl+P` 切换外观主题子视图 | `internal/shell/command_palette.go:2897-2953` | 统一调用 `Shell.ApplyAppearance`，消除与 `settings.go` 三套分叉逻辑 |
| AsterNous 抽屉内嵌设置 | `internal/shell/asternous.go:1759` | 共用 `nousui.RenderSettings`，关闭返回抽屉聊天态不丢草稿 |
| 状态栏/快捷键缩放 `Ctrl+=/Ctrl+-/Ctrl+0` | `internal/shell/shell.go:1531-1576` | 与设置页「界面缩放」双向同步落盘 |
| 移动端设置两级推入页 | `internal/shell/settings.go:880-1278` | 与桌面分类、搜索词、插件/AsterNous 嵌入保持 1:1 能力一致 |

### 3.8 六轴组合交叉矩阵
| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 快速切换分类 × 搜索清空** | 搜索中点击任意左侧分类 1 帧直达目标分类，0 帧闪现旧分类、0 `OwnedWrites` | `TestSettings_TabSwitchZeroFlickerZeroOwnedWrites` |
| **× 主题/预设/密度连切 × 零残留** | 连续切换 `默认浅 → 暖纸 → 深色 → 纯黑 → 跟随系统浅` 后，主画布/编辑器/右抽屉/弹窗/插件 100% 为目标极性 Token | `TestSettings_ThemeSwitchZeroResidueAllSurfaces` |
| **× 快捷键录制 × 标点/冲突/IME** | 解绑并重新录制 `Ctrl+\` 成功落盘生效；录制冲突键拦截提示；中文输入法不干扰录制 | `TestSettings_HotkeyRecordBackslashAndConflict` |
| **× 嵌套 `/login` `/model` 栈** | 在设置页点 `/model` 切换 `@ocr` 后按 `Esc`，仅关闭 `/model` 并保留设置页及时刷新角色状态 | `TestSettings_NestedModelHubEscReturnsToSettings` |
| **× 升级迁移 × 未知字段保真** | 含旧 `aurora` 预设及高版本未知 JSON 键的配置文件加载再保存后，旧值平滑迁移且未知键 100% 保留 | `TestConfigPersistence_UpgradeAndUnknownFieldPreservation` |
| **× 4 视口极端宽度** | `3.2K / 1440 / 960 / 402` 下 5 预设卡、3 密度按钮、模型角色表与密钥输入框零溢出、零裁切 | `TestSettings_Responsive4Viewports` |

---

### 3.9 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算、配液算法或统计拟合（本组件为系统设置与模型/角色管理中心）。
- **治理边界约束**：① 纯文本模型绑定 `@ocr` 等视觉角色时必须返回 `Incompatible=true` 并诚实拦截（防止虚构图像识别结果，`SCI-004.1`）；② 全局外观/密度预设与默认缩放/单位偏好统一通过 `theme.GetTokens` 服务于 `SCI-005.2` 正文工作区冷静克制视觉；③ 配置迁移必须保留未知高版本字段（零静默丢失，`SCI-002.5`）。

---

## 4. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：运行上述 6 项组合矩阵单测 + `AsterNous/ui` 模型角色视觉门禁单测（验证纯文本模型绑定 `@ocr` 必返回 `Incompatible=true`）。
- [ ] **L1 静态与渲染门禁**：`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` 0 违规、`MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] **L2 实机像素审验**：`3.2K / 1440 / 960 / 402` × 5 套外观预设下设置首页、外观页、快捷键页、AsterNous 模型与角色中心 `@2x` 截图逐张核验零闪烁残色。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① 快捷键页渲染期写 Signal；② 主题切换逻辑 3 处分叉；③ `Ctrl+\` 录不回；④ 缺 `schemaVersion` 与未知字段保真；⑤ 设置开 `/model` 强关设置页；⑥ 残留「阅读态」旧词 | `settings.go:2341,2385,2194`、`command_palette.go:2897`、`vault/vault.go:117`、`AsterNous/ui/settings_view.go:60` | 同步收敛 `Ctrl+P` 主题切换、快捷键缩放、AsterNous 内嵌设置与移动端两级设置 | 待落 `TestSettings_*` & `TestConfigPersistence_*` | 本 RFC 立项并双向互链 `XC-2026-010` / `XC-2026-011` / `FS-2026-020` |
