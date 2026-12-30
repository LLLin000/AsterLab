# [FE-2026-004] `[[双链]]` `Ctrl/Cmd+Hover` 悬浮页面预览卡片

- **状态**：`Merged on main · L1 Verified`（合入基线 `AsterLab@697063d`；`wikilink_preview.go` + `view.go` / `live_markdown.go` 单缓冲接线完成，全绿通过 `-race` 与 `mygo vet`）
- **模板类型**：纯前端 UI / 交互需求（`FE-RFC`）
- **影响表面**：`internal/asterdoc/{wikilink_preview.go, live_markdown.go, view.go}` + `internal/shell`（可选覆写预览回调，默认内置防越界 `BaseDir` 读取）
- **对标标杆**：Obsidian Core **Page Preview**（`Ctrl/Cmd+Hover` 悬浮卡片、锚点章节精准滚入、移入卡片内部可滚动、不打断当前光标与写作流）
- **关联横切协议**：[`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md)（统一 `@试剂/@cage` 与 `[[双链]]` 220ms 驻留/260ms 移入宽限悬浮卡契约）、[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（`Esc` 退栈关闭预览卡且零抢焦）

```yaml rfc-status
module: "编辑器内核"
ceo_summary: "[[双链]] 悬浮页卡、锚点高亮、断链一键创建与 LRU 缓存已合入主干并通过 L1，待真机签收。"
rings:
  outer: done
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: na
open_gaps: 0
ceo_decisions: []
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务流闭环** | `[x]` 已落地 | 6 步流、正常/标题锚点/断链一键创建/空笔记/错误刷新 5 态完整闭环 | 2026-12-29 |
| **中环 · 七维完备契约** | `7/7` 已落地 | 220ms 驻留 + 260ms 移入宽限 + 80ms 骨架 + 64 篇 LRU 4KB 摘录缓存 + `KeepFocus()` 零抢焦 + `BaseDir` 路径逃逸拦截 + 递归防套娃 + 移动端 Sheet | 2026-12-29 |
| **内环 · L1 机器下限** | `[x]` 通过 | `TestWikiLinkHoverPreview_*` + `TestFE001_FE004_UnifiedHostWiring`（`-race -count=1` 全绿）、`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规 | 2026-12-29 |
| **内环 · L2 像素上限** | `[~]` 待实机签收 | 4 主题正常态 + 锚点高亮 + 断链态 `@2x` 真机（含本地 Windows 3.2K）审验 | 2026-12-30 |

---

## 1. 问题定义、核心目标与 Non-Goals

### 当前现状与痛点（立项基线；已于 `AsterLab@697063d` 修复）
立项前 `internal/asterdoc/live_markdown.go` 的 `renderLinkOrCageCueWhisperBar`（现 `live_markdown.go:6446, 8415`）在 `Ctrl+Hover` 命中 `inlineCueWikiLink`（`live_markdown.go:581, 6435, 8307`）时只弹出干瘪的单行提示，用户不点进去根本看不到目标实验的参数、结论或 SOP 步骤。现已由 `wikilink_preview.go`（`WikiPreviewDwellDelay=220ms` `L28`、`WikiPreviewGraceDelay=260ms` `L29`、`WikiPreviewMaxBytes=4096` `L32`、`WikiPreviewController` `L404`）替代。

### 核心目标（In-Scope）
1. **桌面 `Ctrl/Cmd + Hover` 零跳出预览**：按住 `Ctrl`（macOS `Cmd`）悬停于 `[[note]]`、`[[note|alias]]` 或 `[[note#heading]]`，在链接旁弹出克制的纸面预览浮卡。
2. **可移入滚动查阅**：鼠标从链接移入卡片内部时不关闭，可在卡片内滚轮浏览目标笔记内容，且**绝不抢走当前编辑器的光标位置**。
3. **锚点直达与断链闭环**：支持 `[[note#heading]]` 自动定位到目标标题章节；目标笔记尚未创建时诚实展示「笔记尚未创建」并提供一键「创建并打开」。
4. **极速零卡顿**：经 Vault 轻量预览缓存（LRU 64 篇、限首 4 KB 摘录），热命中 `< 0.1 ms`，冷读在后台协程完成并 `c.Post` 刷新，**绝不阻塞 UI 主线程**。

### 明确不做（Non-Goals）
- 不做预览卡片内直接编辑（保持纯只读轻量，避免双编辑器嵌套冲突与意外误改）。
- 不做多层套娃递归预览（在预览卡片内部再次 `Ctrl+Hover` 双链不再弹出第 2 层卡片，防视口爆炸）。
- 不在未按 `Ctrl/Cmd` 的普通鼠标划过时弹出（严格遵守铁律 9，保持白纸写作零打扰）。

---

## 2. 外环：面包板业务流（Places → Affordances → Connections）

1. **入口触点**：
   - 桌面端：`Ctrl/Cmd + Hover` 于编辑器正文（设计态/运行态均可）的 `[[note]]` / `[[note|alias]]` / `[[note#heading]]`；
   - 移动端（无 `Ctrl` 键）：长按 `[[双链]]` 弹出的 Action Sheet 顶部自带「预览内容」入口，点击展开底部半屏预览 Sheet。
2. **前置防呆**：目标笔记不存在 → 展示断链空态 +「创建并打开」按钮；目标为空文件 → 展示「空白笔记」；指向自身（自引用 `[[当前笔记]]`）→ 依然可预览（用于快速看文首参数），若带 `#heading` 直接定位到对应章节。
3. **过程反馈**：驻留 `220ms` 后弹出（防止快速划过闪烁）；若冷读超 `80ms` 显示极轻单行骨架，加载完成无跳动替换。
4. **终态收敛**：
   - 点击卡片右上角 `打开`（或直接 `Ctrl+Click` 链接）→ 在当前标签页打开并关卡片；
   - 点击卡片右上角 `分屏打开`（或 `Ctrl+Shift+Click`）→ 右侧分屏并排对照并关卡片；
   - 松开 `Ctrl` 且鼠标不在卡片内 / 鼠标移出卡片超过 `260ms` / 按 `Esc` / 编辑器开始打字 → 立即无痕关闭卡片，光标停在原处。
5. **ERP 恢复**：目标文件被外部删除或读盘无权限 → 卡片内诚实展示单行错误说明 +「刷新索引」按钮，绝不崩溃。
6. **跨表面同步**：目标笔记被修改保存或重命名后，通过文件 `mtime`/hash 自动失效该篇预览缓存。

---

## 3. 中环：七维完备契约与接口设计

### 3.1 视觉解剖与 100% Token 绑定
```text
┌─────────────────────────────────────────────┐  <- 宽 360px, 最大高 320px, PanelRadius (12px)
│ 📄 HUVEC 培养 SOP               [分屏] [打开] │  <- 顶栏 36px: 标题 + 两个 24px 透明图标按钮
│ 血管内皮课题 · 2026-12-20 · 已归档           │  <- 元信息行: TextMeta(12px) tok.TextMuted
├─────────────────────────────────────────────┤  <- 1px tok.HairlineDivider
│ ### 关键参数                                 │  <- 正文滚动区 (ScrollY, 最大高 240px):
│ • 培养基：ECM + 5% FBS + 1% ECGS            │     精简只读 Markdown 渲染（标题/列表/粗体/
│ • 传代比例：1:3，汇合度 85% 消化             │     行内公式/步骤摘要），若含 #heading 自动
│                                             │     滚至该标题并微亮左竖条 2s
└─────────────────────────────────────────────┘
```
- 容器样式：`tok.Surface`（带 `ApplyPanelGlass` 磨砂）+ `1px tok.Line2` + `tok.ShadowColor` + `MotionMicro`（90ms 淡入）。
- 四边翻转：默认锚在链接正下方 `6px`；若下方空间 `< 340px` 自动翻至链接正上方，靠右缘自动左移对齐，绝不裁切出窗口。

### 3.2 Go 回调接口契约
```go
type WikiPreviewData struct {
    Exists       bool
    Title        string
    RelPath      string
    Date         string
    Status       string
    MarkdownBody string // 限前 4096 字节摘录（或锚点 #heading 所在章节上下文）
    AnchorOffset int    // 目标 #heading 在摘录中的行号，-1 表示文首
    ErrText      string
}

// View 上新增只读查询回调（由 shell 接入 Vault 缓存，零阻塞）
OnLoadWikiPreview func(target string, heading string) (WikiPreviewData, bool)
OnOpenVaultLinkSplit func(target string) // 分屏打开双链
```

### 3.3 时序状态机（消灭闪烁与关不掉）
- `Idle` →（`Ctrl` 按下且指针落入 `inlineCueWikiLink`）→ `Dwelling (220ms)` → `Open`；
- `Open` →（指针移出链接区域）→ `Grace (260ms)`：
  - 若 `260ms` 内指针进入卡片矩形（`hoveringCard = true`）→ 回到 `Open`（此时松开 `Ctrl` **不关闭**，方便用户单手滚动阅读！）；
  - 否则 `260ms` 到期 → `Idle`；
- 任意状态下按 `Esc`、在编辑器内输入文字、或滚轮滚动主画布 → 立刻 `Idle`。

### 3.4 横向兄弟悬浮预览清扫清单
| 兄弟悬浮提示 / 文件 | 共用交互模式 | 对齐核查点 |
|---|---|---|
| `@试剂` 悬浮卡 & 配液计算卡（`live_markdown.go` `openDilutionPopoverKey` `L458`） | `Ctrl+Hover` 驻留、移入宽限、`Esc` 关闭、零抢焦 | 与 [`XC-2026-004`](XC-2026-004-inline-entity-refs-traceability.md) 统一 `220ms/260ms` 与 `PanelRadius` 磨砂浮层 |
| `@动物笼号` 悬浮卡（`live_markdown.go` `renderLinkOrCageCueWhisperBar` `L8415`） | `Ctrl+Hover` 预览笼位品系/只数 | 对齐卡片样式与关闭时机 |
| 批注 `[^1]` 预览卡（`live_markdown.go:2681`） | 悬停预览批注正文 | 核查移入滚动与 `Esc` 退栈一致 |
| `paper://` 文献锚点提示（`live_markdown.go:6435-6455`） | `Ctrl+Hover` 显示文献标题与页码 | 后续可复用同一张卡片框架展示文献摘录 |

---

### 3.5 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算、配液算法、统计拟合或单位修约（本组件为只读双链导航预览卡片）。
- **治理边界约束**：① 严格只读（`SCI-004.1`），悬停与卡内滚动 0 字节改写目标笔记且不抢焦；② 卡片遵循 `SCI-005.2` 冷静纸面克制视觉，断链提示使用中性操作按钮，不展示内部路径越界细节（仅受限于 `BaseDir`）。

---

## 4. 内环：双层验收门禁（L1 + L2）
- [x] **L1**：`TestWikiLinkHoverPreview_TimingAndNoStealFocus`（验证普通划过不弹、`Ctrl+Hover` 220ms 弹出、移入卡片后松开 `Ctrl` 保持打开、打字/`Esc` 立刻关闭且编辑器光标零偏移）。
- [x] **L1**：`TestWikiLinkHoverPreview_States` + `TestWikiLinkHoverPreview_LRUCacheAndInvalidation` + `TestWikiLinkHoverPreview_FourEdgeFlipAndMobileSheet`（覆盖正常笔记、`#heading` 锚点定位、断链一键创建、空白笔记、超大文件 4KB 截断、LRU 失效与移动端 Sheet）。
- [x] **L1**：`TestFE001_FE004_UnifiedHostWiring` + `check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。
- [ ] **L2**：4 主题（默认浅色 / 暖纸 / 默认深色 / OLED 纯黑）下正常卡片 + 锚点高亮 + 断链卡片 `@2x` 真机（含本地 Windows 3.2K）截图人工审验。

---

## 5. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 需求审阅 | `[[双链]]` `Ctrl+Hover` 只有 1 行干文本提示，缺少 Obsidian 级悬浮页面预览 | `live_markdown.go:7204` 仅实现 `renderLinkOrCageCueWhisperBar` | 统一对齐 `@试剂` / `@笼号` / `[^1]` 悬浮卡时序与样式 | 待落 `TestWikiLinkHoverPreview_*` | 本 RFC 立项 |
