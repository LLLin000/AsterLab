# [FS-2026-020] 第三方插件宿主协议（`AsterPlugin v1`）

- **状态**：`Audited · Ready for Review`（插件缺失核心通用卡与设置页交互改造前须交付 Prototype）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：
  - 公开零内部依赖 SDK：`AsterLab/pluginsdk/{manifest.go, host.go, plugin.go, registry.go, rpc_protocol.go}`（`ProtocolVersion = "1.0"`）
  - 宿主接线与桥接：`AsterLab/prototypes/mygo-run/plugin_host.go` + `internal/plugins/{host_bridge.go, paperforge_adapter.go}`
  - 壳层扩展槽 UI：`AsterLab/prototypes/mygo-run/internal/shell/{plugins.go, right_drawer.go, command_palette.go}`
- **对标标杆**：VS Code Extension Host Manifest & Activation Events × Obsidian Community Plugins（声明式能力、默认休眠零开销、故障与权限严格隔离）
- **关联与横切互链**：
  - 消费扩展槽：[`FS-2026-018`](FS-2026-018-search-and-command-palette.md)（`Ctrl+O` 插件分区与 `AllModeLimit` 异步检索 / `Ctrl+P` 插件命令）、[`FE-2026-021`](FE-2026-021-settings-and-model-hub.md)（设置 → 插件 + 复用模型角色 `ResolveModelRole`）、[`FS-2026-023`](FS-2026-023-asternous-agent-surface.md)（`ResourceReader` 只读 AI 数据面与 `ReferenceProvider` `@` 引用槽位）
  - 横切协议：[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（外部插件弹窗/设置详情返回栈与 `Esc` 仲裁）、[`XC-2026-008`](XC-2026-008-asset-path-and-media-archive.md)（`CopyToWorkspaceData` 写入 `<课题>/data/` 规则）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成插件宿主协议深审（去硬编码与非阻塞健康检查）；待拍板进程外 UI 边界与权限确认。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: done
open_gaps: 7
ceo_decisions:
  - id: "D-020-1"
    question: "第三方进程外插件（stdio_rpc）的 UI 渲染边界？"
    options:
      - "推荐：优先无 UI 耦合槽位（检索/命令/URI/AI 只读），不暴露原生渲染树"
      - "开放自定义原生 UI 面板"
  - id: "D-020-2"
    question: "第三方外部插件首次启用时的权限确认交互？"
    options:
      - "推荐：内置插件一键开关，外部插件首次启用弹克制权限确认框"
      - "所有插件均无需确认"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 协议与五槽位扩展闭环** | `[~]` 已深审待批 | 公开 `pluginsdk` 零内部依赖 + 未启用 0 进程休眠 + 缺失核心通用诚实拦截 + 侧栏/设置/检索三核心槽位 + URI/AI 只读槽位 | 2026-12-29 |
| **中环 · 内核与前端八维契约** | `8/8` 已深审 | 消除 `PaperForge` 硬编码泄漏、消除 UI 线程阻塞健康检查与搜索、补齐 `stdio_rpc` 外部插件通用适配器与真实光标插入 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | `pluginsdk` `-race` 权限/冲突/Panic 隔离全套单测 + `stdio_rpc` 端到端 Mock Sidecar 测试 + 休眠 0 进程断言 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 设置 → 插件列表/详情/缺失核心卡、360px 插件侧栏、4 主题同步切换 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-020-1** | **P0 通用壳层硬编码特定插件** | `internal/shell/plugins.go:791-879` | `renderPluginMissingCoreCard` 直接硬编码 `binName := "paperforge-core"`、`installPathHint := "~/.paperforge/bin/paperforge-core"` 及环境变量 `"PAPERFORGE_CORE_BIN"`！任意第三方插件只要返回 `HealthMissingBinary`，宿主都会错误地提示用户去安装 `paperforge-core`！必须改为全部从 `HealthStatus`（扩展结构化安装指引字段）或 `Manifest.Sidecar` 动态渲染。 |
| **G-020-2** | **P0 UI 渲染线程阻塞调 `SafeHealth` / `SafeSearch`** | `internal/shell/plugins.go:487, 598, 1018-1028` | ① 插件列表/详情页在渲染函数内以 `context.Background()`（无超时！）同步调用 `SafeHealth`；② `buildPluginPaletteEntries` 在 `Ctrl+O` 渲染 `shownRowsMemo` 内以 `1500ms` 超时同步调用 `SafeSearch`。一旦外部 `stdio_rpc`/`asterlink` 进程响应慢或挂死，主窗口 UI 彻底冻结。 |
| **G-020-3** | **P0 进程外第三方插件发现与运行器未接线** | `prototypes/mygo-run/plugin_host.go:98-107` & `pluginsdk/rpc_protocol.go:108-142` | `pluginsdk.DiscoverManifests(~/.asterlab/plugins)` 与完整 JSON-RPC 2.0 协议已定义，但 `initPluginHost()` **仅硬编码注册了 `PaperForgePlugin`**，既未扫描 `~/.asterlab/plugins/*/plugin.json`，也缺少实现 `pluginsdk.Plugin` + `SearchProvider` + `CommandProvider` + `URIHandler` 的通用 `StdioRPCPlugin` / `AsterLinkPlugin` 宿主适配器。 |
| **G-020-4** | **P1 `InsertAtCursor` 实际追加到文末** | `prototypes/mygo-run/plugin_host.go:241, 265, 284-301` | `Host.InsertAtCursor(text)` 契约承诺在光标处插入（如插入文献引文 `[@smith2025]`），实际实现调用 `appendInlineOrLine` 把内容一律追加到整篇文档最后一行，严重不符合科研写作预期。 |
| **G-020-5** | **P1 `ActiveTheme` 跟随系统深色失真** | `prototypes/mygo-run/plugin_host.go:71` | `isDark := a.shell.ThemeSource == "dark" || a.shell.ThemePreset == theme.PresetDarkroom` 忽略了 `ThemeSource == "system"` 且 OS 处于深色模式的场景，导致插件初始化读取 `ActiveTheme().Dark` 为 `false`。 |
| **G-020-6** | **P2 启用态持久化与禁用清理契约不统一** | `internal/plugins/paperforge_adapter.go:263` & `pluginsdk/registry.go:215` | 目前插件启停态由 PaperForge 自己写入 `~/.paperforge` 维护，宿主缺乏统一的 `~/.asterlab/plugins_state.json`（记录已启用第三方插件 ID 与最后健康态），导致未来第三方 `stdio_rpc` 插件重启后启停态无处存放。 |
| **G-020-7** | **P2 `Manifest.MinHostVersion` 未校验** | `pluginsdk/manifest.go:244-246` & `pluginsdk/registry.go:128-131` | `ValidateManifest` 仅校验 `MinHostVersion` 格式是否符合 SemVer，**从未与 `host.HostVersion()` 做实际版本比对**，可能导致要求更高宿主协议能力的插件被静默加载后崩溃。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-020-1** | 第三方进程外插件（`stdio_rpc` / `asterlink`）的 UI 渲染边界 | **(Recommended)** 进程外插件优先支持无 UI 耦合槽位（`Ctrl+O` 检索分区、`Ctrl+P` 命令、自定义 URI、AI `ResourceReader`/`ReferenceProvider`、声明式 JSON 表单设置页）；复杂自绘 MyGo 侧栏（`SidebarProvider`）在 v1 仅限 `native_go` 编译接入，v1.1 按需开放声明式 Schema 侧栏卡片。 | 允许进程外插件渲染任意 WebView（违背 Pure-Go 无 WebView/Electron 架构铁律）。 |
| **D-020-2** | 第三方插件首次启用时的权限确认交互 | **(Recommended)** 对官方内置 `native_go` 插件保持一键开关（权限清单在详情页可展开透明审阅）；对来自 `~/.asterlab/plugins/` 的第三方外部插件，首次开启前弹出克制中性权限确认框（列出中文最小权限清单，明确是否含 `runtime:subprocess` / `editor:insert`）。 | 第三方插件无需确认直接运行子进程（安全风险高）。 |
| **D-020-3** | `HealthStatus` 缺失核心指引的结构化字段扩展 | **(Recommended)** 在 `pluginsdk.HealthStatus` 向后兼容新增可选字段 `MissingBinaryName`、`InstallHints []string`、`EnvVarHint string`、`DownloadURL string`，彻底消灭 `internal/shell/plugins.go:791` 的 PaperForge 硬编码。 | 让插件自己渲染整页缺失核心 UI（缺点：各插件视觉风格撕裂，无法保证诚实拦截一致）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **稳定零内部依赖公开契约（`github.com/LLLin000/AsterLab/pluginsdk`）**：
   - 保持 `ProtocolVersion = "1.0"` 向后兼容（仅允许增量可选接口与 `omitempty` 字段），零 `internal/` 导入，供官方可选工作台（如 `com.asterlab.paperforge`）与第三方插件（Go / Rust / Python / TypeScript）共用同一声明式 `Manifest` 与 JSON-RPC 2.0 协议。
2. **默认休眠 0 进程铁律（`DormantByDefault`）**：
   - 未安装核心或未启用时：**0 个后台子进程、0 个后台 goroutine、0 个右侧轨图标、0 个 `Ctrl+O` 分区标签、0 个 `Ctrl+P` 命令**；点击归属休眠插件的自定义 URI（如 `paper://`）仅弹出右上角半透明轻提示引导前往「设置 → 插件」，绝不静默拉起子进程。
3. **缺失核心诚实拦截（零假绿）**：
   - 5 态诚实健康模型：`dormant` / `ready` / `degraded` / `missing_binary` / `error`。
   - 处于 `missing_binary` 时：① 列表与详情页隐藏/禁用启用开关并展示通用缺失核心指引卡（严禁出现失效的“一键安装并启用”假按钮）；② 后端 `SetEnabled(true)` 同步硬拒绝；③ 点击「重新检测核心」后台非阻塞探针刷新，就绪后方可启用。
4. **三大核心 UI 槽位 + 两大路由/AI 扩展槽位规范与权限隔离**：
   - **侧栏槽位（`SidebarProvider`）**：右侧轨动态图标 + `360px` 有界裁切容器 + 同步继承主窗口 4 套主题与亮暗态；
   - **设置槽位（`SettingsProvider`）**：设置 → 插件二级钻取（列表 → 详情 + `← 返回插件列表`），有界滚动容器且自动紧凑堆叠；
   - **检索与命令槽位（`SearchProvider` / `CommandProvider`）**：`Ctrl+O`「全部」模式强制 `AllModeLimit`（默认 3）+ 溢出跳转行防淹没，专属标签全量检索；
   - **外部 Markdown 标签页（`TabExternalFile`）与自定义 URI / AI 只读面**：打开 Vault 外 `.md`（如 `~/.paperforge/notes/*.md`）零污染 Vault 文件树与索引；`ScopedHost` 严格校验 13 项最小权限，全部宿主回调包 `Safe*` Panic 隔离。

### 明确不做（Non-Goals）
- 不引入 WebView / Electron / JS 沙箱引擎运行前端插件。
- 不允许插件直接读写主 Vault 内部 `.asterlab/pantry.jsonl` 或绕过 `ScopedHost` 写入加密密钥。
- 不允许插件劫持 28 个宿主保留 URI 协议（`http`/`https`/`file`/`asterlab`/`vault`/`pantry`/`vivarium`/`calendar`/`doi`/`pmid` 等）或 9 个保留 `Ctrl+O` 标签键（`all`/`files`/`pantry`/`vivarium`/`commands`/`templates`/`export`/`theme`）。

---

## 2. 外环：面包板业务流（6 步回路）与 8 列标准协议契约表

### 2.1 六步业务回路
1. **入口触点**：设置 → 扩展 / 插件（管理启停与配置）、右侧轨插件图标（仅启用后出现）、`Ctrl+O` 插件专属标签（仅启用后出现）、自定义 URI 点击（编辑器/OS Deep Link/AsterNous 聊天）。
2. **前置防呆**：
   - 注册期 `ValidateManifest` 强制校验协议主版本、反域名 ID、SemVer、`MinHostVersion`、合法权限枚举、权限-贡献点匹配（如声明 `Search` 必须含 `search:contribute`）、保留协议与标签键黑名单，以及跨插件 ID/Scheme/TabKey 碰撞拦截；
   - 运行期 `missing_binary` 硬拦截启用，第三方插件首次启用弹权限确认。
3. **过程反馈**：
   - 健康检查与「重新检测核心」走带 `1.5s` 超时的后台探针（`> 300ms` 显示轻态检测中指示）；
   - 进程外 Sidecar 启动握手（`plugin.handshake`）超时 `5s` 自动终止子进程并回报 `HealthError`。
4. **终态收敛**：
   - 启用成功 → 持久化启用状态至 `~/.asterlab/plugins_state.json` → `Registry.Revision()++` → 同帧刷出右轨图标、`Ctrl+O` 标签与 `Ctrl+P` 命令；
   - 停用成功 → 发送 `plugin.disable` / `plugin.shutdown`（超时 `ShutdownTimeoutMS` 后强杀防孤儿进程）→ 立即收起该插件侧栏、若 `Ctrl+O` 停留在其标签自动退回「全部」、释放全部后台句柄。
5. **ERP 可恢复错误**：
   - 插件渲染 Panic / RPC 崩溃：被 `SafeRenderSidebar` / `SafeRenderSettings` / `SafeSearch` 完整隔离，槽位内渲染克制中性错误卡（「已自动隔离故障，不影响主工作区」+ 原因 + `停用插件` / `重试`），主文档与未保存编辑 100% 安全。
6. **跨表面同步**：
   - 主题切换广播 `NotifyThemeChanged(ThemeInfo)`（含解析后的真实 OS 深浅极性）；
   - Vault 切换广播 `NotifyWorkspaceChanged(workspaceKey)`；
   - 模型角色在设置 → AsterNous 修改后，插件通过 `ResolveModelRole("ocr"|"translate"|"fast")` 即时读到诚实结果（纯文本模型对 `ocr` 绝不假绿）。

### 2.2 八列标准 Manifest 与权限契约表（`AsterPlugin v1.0`）

| 序号 | 能力 / 槽位 | `plugin.json` 声明键 | 必需 `Permission` | 运行时隔离边界 | 休眠态约束 | 冲突/越权错误码 | 兼容性策略 |
|---|---|---|---|---|---|---|---|
| 1 | 工作区只读标识 | — | `workspace:read` | 仅返回当前 Vault Key，无权访问系统任意路径 | 未声明返回 `""` | 无报错静默返回 `""` | v1.0 稳定 |
| 2 | 编辑器光标插入 | — | `editor:insert` | 仅限设计态可编辑 `.md`（含 `TabExternalFile`），拒绝 Run/只读/封存/CSV | 未启用不可调 | `ErrPermissionDenied` / 只读错误 | 修复 `plugin_host.go` 改为真实光标偏移插入 |
| 3 | 外部 `.md` 标签页 | — | `tab:open_external_md` | 仅打开绝对 `.md` 路径，零写入 Vault 索引与文件树 | 零后台打开 | `ErrPermissionDenied` | v1.0 稳定 |
| 4 | 复制附件至课题 `data/` | — | `workspace:import_data` | `.md` 落当前课题目录，图表落 `<课题>/data/`（对齐 `XC-2026-008`） | 仅用户显式动作触发 | `ErrPermissionDenied` | v1.0 稳定 |
| 5 | 复用宿主模型角色 | — | `model:read_role` / `model:translate` | 仅透传角色标签与受限翻译调用，**绝对不暴露原始 API Key** | 零初始化 LiveController | `ErrPermissionDenied` | `ocr` 强制校验 `SupportsVision` |
| 6 | 侧栏槽位 | `contributions.sidebar` | （内置槽位） | `ScopedHost.OpenPluginSidebar` 仅允许打开**自身** `pluginID` 侧栏；`360px` `Overflow(Clip)` | 右轨 0 按钮 | `ErrPermissionDenied`（跨插件越权） | `SafeRenderSidebar` Panic 隔离 |
| 7 | `Ctrl+O` 检索 & `Ctrl+P` 命令 | `contributions.search` / `commands` | `search:contribute` / `command:palette` | 禁止 9 个保留 `tab_key`；「全部」强制 `AllModeLimit`（默认 3）+ 后台异步超时 `1.2s` | `Ctrl+O` 0 标签、`Ctrl+P` 0 命令 | `ErrSearchConflict` / `ErrInvalidManifest` | 对齐 `FS-2026-018` |
| 8 | 自定义 URI & AI 只读面 | `contributions.uri_schemes` | `uri:scheme` +（可选 `runtime:subprocess`） | 禁止 28 个保留协议；`ReadResource` 休眠态返回 `ErrPluginDisabled` 零启动 | 点击仅弹轻提示，0 进程 | `ErrSchemeConflict` / `ErrPluginDisabled` / `RPCErrPermissionDenied(-32001)` | 兼容 `stdio_rpc` & `asterlink` |

---

## 3. 中环内核设计（架构、Go 接口与性能/安全预算）

### 3.1 `HealthStatus` 通用化与异步探针缓存
```go
type HealthStatus struct {
    State             HealthState `json:"state"`
    Summary           string      `json:"summary"`
    Detail            string      `json:"detail,omitempty"`
    BinaryPath        string      `json:"binary_path,omitempty"`
    MissingBinaryName string      `json:"missing_binary_name,omitempty"` // 如 "paperforge-core"
    InstallHints      []string    `json:"install_hints,omitempty"`       // 平台适配的放置/安装步骤
    EnvVarHint        string      `json:"env_var_hint,omitempty"`        // 如 "PAPERFORGE_CORE_BIN"
    DownloadURL       string      `json:"download_url,omitempty"`
}
```
- **非阻塞健康缓存（`Registry.CachedHealth` / `RefreshHealthAsync`）**：
  - 打开「设置 → 插件」或点击「重新检测」时，后台 goroutine 带 `1.5s` 超时并发探测所有插件 `SafeHealth` 并写入缓存 + `notifyChanged()`；UI 渲染仅读缓存快照，**0 次同步阻塞**。

### 3.2 `stdio_rpc` 第三方进程外插件宿主适配器（补齐 `plugin_host.go` 缺口）
- 启动扫描 `~/.asterlab/plugins/*/plugin.json`（调用既有 `pluginsdk.DiscoverManifests`），格式错误的 manifest 捕获并展示于设置页底部「加载异常插件」折叠区（不拖垮其余正常插件）。
- 校验 `MinHostVersion <= host.HostVersion()`（SemVer 比对），不满足则标为 `HealthError`（提示升级 AsterLab）。
- 仅当用户显式 `SetEnabled(true)` 后才按需 `exec.Command(sidecar.Command, sidecar.Args...)` 并完成 `plugin.handshake` 校验 `ProtocolVersion` 主版本；支持单进程崩溃指数退避重启上限（3 次后转 `HealthError` 防崩溃风暴）与退出时 `plugin.shutdown` 干净回收。

### 3.3 安全与性能预算表
| 指标 | 预算 / 约束 | 验真方式 |
|---|---|---|
| 全部插件休眠时宿主额外开销 | `0` 子进程、`0` 常驻 goroutine、`0` 额外 UI 节点 | `TestPluginHost_DormantZeroProcessAndZeroChrome` |
| 单插件渲染/搜索 Panic 隔离 | `100%` 捕获，主工作区帧渲染与文档数据 0 损伤 | `TestRegistry_SafePanicIsolationAllSlots` |
| 权限越权拦截覆盖率 | 13/13 权限全部经 `ScopedHost` 单测覆盖（含跨插件开侧栏） | `TestScopedHost_EnforcesAll13Permissions` |
| 插件设置页打开延迟 | `< 8 ms`（健康检查全异步） | `TestPluginSettings_NonBlockingHealthRender` |

---

## 4. 中环前端八维完备契约

1. **① `5+N` 状态机**：`EmptyNoPlugins` / `ListView` / `DetailDormant` / `DetailMissingCore`（诚实拦截卡）/ `DetailReady`（含插件自绘/声明式设置体）/ `DetailError`（故障隔离卡 + 一键停用）/ `Probing`（重新检测中）。
2. **② 交互、焦点与 IME**：
   - 设置 → 插件支持键盘导航与 `← 返回插件列表`；在详情页按 `Esc` 优先返回插件列表（若在列表页按 `Esc` 则关闭设置面板，遵守 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)）。
   - 插件侧栏内文本输入完整透传中文 IME 与基础编辑快捷键，不与宿主全局快捷键冲突。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - 右侧插件抽屉固定有界容器（`360px` 宽 + `MinHeight(0)` + `Overflow(Clip)`），窄桌面 `< 1040px` 打开插件侧栏自动折叠左侧栏防挤压正文；
   - 插件设置详情页强制向插件传入 `RenderContext{IsMobile: true}` 或自适应宽度，保证窄设置右栏中多控件行不把中文标题挤成竖排单字；
   - 移动端（`402×874`）：插件设置正常展示，若插件不支持移动端原生二进制则诚实展示「当前平台不支持本地核心」而非假按钮。
4. **④ 错误恢复与原子 Undo**：插件调用 `InsertAtCursor` 经编辑器标准原子写入事务，用户 `Ctrl+Z` 一步完整撤回插件插入内容；`CopyToWorkspaceData` 使用唯一文件名防覆盖原附件。
5. **⑤ 文案与权威词汇红线**：全部 13 项权限经 `pluginPermissionLabel` 中文化展示，协议徽章统一 `AsterPlugin v1.0`，禁止出现 `.asterml`、裸 Go 错误栈或英文枚举态（`missing_binary` 一律译为中文状态）。
6. **⑥ 单真源与生命周期**：`PluginRegistry` 为全局唯一插件生命周期管理者；App 退出（`closePluginHost`）强制串行关闭所有已启用插件子进程防残留僵尸进程；`Registry.OnChange` 取消订阅避免内存泄漏。
7. **⑦ 横向兄弟清扫清单**：
   | 兄弟扩展机制 | 源码位置 | 对齐核查点 |
   |---|---|---|
   | AsterNous MCP / Skills | `AsterNous/ui/extensions_overlay.go` | 明确分工：MCP/Skills 扩展 AI 工具与领域知识，AsterPlugin v1 扩展宿主工作台 UI/检索/URI |
   | 外部 Markdown 标签页 | `prototypes/mygo-run/plugin_host.go:401+` | 复核 `TabExternalFile` 编辑、保存、关闭与 Vault 树零污染不变量 |
   | `Ctrl+O` 插件分区 | `internal/shell/plugins.go:1003` | 对齐 `FS-2026-018` 异步检索与 3 条限流配额 |
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 明确不变量 | 覆盖回归测试 |
   |---|---|---|
   | **× 插入/编辑路径** | `InsertAtCursor` 精准插在当前光标偏移处；在 Run 保护态、封存文档或 CSV 预览页诚实拒绝并给中文原因 | `TestPluginHost_InsertAtCursorExactOffsetAndGuards` |
   | **× 主题热切与 0 残留** | 切换 5 套预设/亮暗极性（含 `system` 深色）同帧推送准确 `ThemeInfo` 至已启用插件，无残留旧色 | `TestPluginHost_ThemePropagationIncludesSystemDark` |
   | **× 插件侧栏 × 外部 `.md` 标签** | 从插件侧栏打开 `~/.paperforge/notes/a.md`，编辑保存写回原路径，Vault 树与 `VaultIndex` 零新增条目 | `TestPluginHost_ExternalMarkdownZeroVaultPollution` |
   | **× 缺失核心 × 第三方插件** | 非 PaperForge 第三方插件返回 `HealthMissingBinary` 时，缺失核心卡 100% 展示其自身 `MissingBinaryName`/`InstallHints` | `TestPluginSettings_GenericMissingCoreCardNoHardcode` |
   | **× 停用/崩溃 × 多表面同步** | 运行中停用插件立即清除右轨图标、`Ctrl+O` 标签（若正位于其标签自动退回全部）并终止子进程 | `TestPluginHost_DisableCleansAllSlotsAndSubprocess` |
   | **× 4 视口极端宽度** | `3.2K` / `1440` / `960` / `402` 下插件列表卡、缺失核心卡与 360px 侧栏零溢出、零标题竖排挤碎 | `TestPluginHost_Responsive4Viewports` |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：插件宿主协议本身**不承担**物理计算；但任何声明扩展科学组件或插入实验数据的第三方插件均须遵循本边界。
- **治理边界约束**：① 第三方科学插件必须满足 `SCI-001`–`SCI-005`（显式单位、仪器修约、零静默篡改用户输入）；② `InsertAtCursor` 在 Run 态、封存文档（`SCI-005.3`）及只读 CSV 预览页（`SCI-004.1`）必须硬阻断并给出中文原因；③ 插件错误与缺失核心提示遵守 `SCI-005.2` 克制表达。

---

## 5. 端到端同步与原子 Undo
- 插件配置变更 → `onChanged()` → `Registry.notifyChanged()` → `Shell.syncPluginRegistryChange()` 经 `postNousUI` 切回主线程更新 `pluginRevSig` 与 `DataRevision`，安全驱动全壳层刷新。
- 插件插入文本至活文档走编辑器事务（对齐 `XC-2026-001`），与人工编辑共用 100 步 Undo/Redo 环。

---

## 6. 分阶段里程碑
- **M1（消除硬编码与阻塞）**：扩展 `HealthStatus` 安装指引字段并彻底通用化 `renderPluginMissingCoreCard`；将健康检查与插件检索全面异步化；修复 `ActiveTheme` 系统深色判定与 `MinHostVersion` SemVer 校验。
- **M2（真实光标插入与持久化状态）**：修复 `InsertAtCursor` 为真实编辑器选区偏移插入；落地 `~/.asterlab/plugins_state.json` 统一保存插件启停态。
- **M3（进程外 `stdio_rpc` 通用运行器）**：对接 `DiscoverManifests(~/.asterlab/plugins)`，落地通用 `StdioRPCPlugin` 适配器与第三方首次启用权限确认弹窗。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`cd pluginsdk && go test -race -count=1 ./...` + `go test -race ./internal/plugins/... ./internal/shell/...` + `plugin_host_e2e_test.go` 全绿。
- [ ] **L1 静态门禁**：`python scripts/sdk/check.py` + `check_ui_hygiene.py` + `check_mygo_vet.py` 全绿（0 违规、0 `internal/` 泄漏）。
- [ ] **L2 实机像素审验**：4 视口 × 4 主题下插件休眠态（0 额外图标）、缺失核心通用拦截卡、启用后 360px 插件侧栏与故障隔离卡 `@2x` 截图审验。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① 缺失核心卡硬编码 `paperforge-core`；② 渲染路径同步调 `SafeHealth`/`SafeSearch`；③ 未接线 `DiscoverManifests` 与 `stdio_rpc` 运行器；④ `InsertAtCursor` 实为文末追加；⑤ `ActiveTheme` 漏判系统深色 | `shell/plugins.go:791,487,1018`、`plugin_host.go:71,98,241` | 核查 `TabExternalFile`、`Ctrl+O` 插件区与 AsterNous `ResourceReader` 休眠守卫 | 待落 `TestPluginSettings_GenericMissingCoreCardNoHardcode`、`TestPluginHost_InsertAtCursorExactOffsetAndGuards` | 本 RFC 立项并双向互链 `FS-2026-018` / `FE-2026-021` / `FS-2026-023` |
