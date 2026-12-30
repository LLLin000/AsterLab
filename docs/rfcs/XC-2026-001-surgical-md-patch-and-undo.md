# [XC-2026-001] 外部表面写回纯 `.md` 最小字节补丁（Surgical Range Patch）与编辑器光标 / IME / Undo 仲裁契约

- **状态**：`Implemented · L1 Verified (Pending L2)`（Wave 0 已落地 `feat/wave0-wave1-p0`：`AsterCore@723b603` + `AsterLab@f260fca`；待 L2 实机像素审验）
- **模板类型**：横切架构与交互仲裁协议（`XC-RFC`）
- **审计基线**：`AsterLab@697063d` · `AsterCore@466f28f` · `mygo@v1.0.0-beta.17-asterlab.2`
- **归属模块**：
  - `AsterCore/asterdoc/{step_tag.go, steps.go, envelope.go}`（现有 `UpdateStepTagAttrsInSource` / `PatchFrontmatterSchedule` → 新增 `SourceBytePatch` 精确字节区间计算）
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, view.go, inline_blocks.go, docengine_bridge.go}`
  - `AsterLab/prototypes/mygo-run/vault_host.go`（`commitDocumentEdit` / `editDocAtomic` / `syncLiveEditorsForFile` / `syncOpenLiveViewsForFile`）
  - `mygo/ui/editor/buffer.go`（真实依赖原语：`Buffer.Edit` / `Buffer.EditRemote` / `Buffer.Transact` / `Buffer.NameStep` / `Buffer.EndGroup` / `Buffer.Snapshot` / `Buffer.MarkSavedAt`）
- **双向关联 RFC**：
  - [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学组件表单回写防丢焦）
  - [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（三级主日历直操写回与单步撤销）
  - [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧边栏实时日程拖拽改 `duration`/`at`、拖选插步反向同步）
  - [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（Run 同步 frontmatter `stage` / 采纳临时步骤 / 写入复盘结论）
  - [`FE-2026-010`](FE-2026-010-floating-prep-pad.md)（备料速记本一键转存 `> [!obs]`）
  - [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md)（左右分屏同文件双向同步） · [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md)（AsterNous Agent `edit()` 写回）
  - 其余消费方（均经本协议仲裁写回 `.md`）：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) / [`005B`](FS-2026-005B-sciblocks-spatial-grid.md) / [`005C`](FS-2026-005C-sciblocks-design-matrix.md) / [`005D`](FS-2026-005D-sciblocks-curves-data.md) / [`005E`](FS-2026-005E-sciblocks-workflow-instruments.md) / [`005F`](FS-2026-005F-plate-designer-96well.md) · [`FS-2026-011`](FS-2026-011-home-dashboard.md) · [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) · [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) · [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) · [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "最小字节补丁通道、统一 Undo 事务与 IME 仲裁已在 Wave 0 落地并通过 L1，待真机签收。"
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
| **外环 · 跨表面写回单一真源闭环** | `[x]` Wave 0 已落地 | `SourceBytePatch` 最小字节补丁、`EndGroup+Transact+NameStep+Edit`/`EditRemote` 与 IME 队列已接入 `live_markdown.go` / `widget_ops.go`（D1/D2 已按推荐落地） | 2026-12-30 |
| **中环 · 仲裁协议与六轴组合矩阵** | `8/8` 已就绪 | 锁定 `DocumentPatchCoordinator` Go 契约、IME `pendingPatches` 队列状态机、多窗格共享/双视图同步时序、UTF-8 边界对齐与兄弟调用点清扫 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` Wave 0 已通过 | `AsterCore/asterdoc/surgical_patch_test.go`（`TestSurgicalPatchSnapRangeToRuneBounds` / `TestRebaseOffset` / `TestMinimalDiffPatch` / `TestMinimalDiffPatchProperty`）+ `internal/asterdoc/surgical_patch_test.go`（`TestXC001_UpstreamPatchPreservesCaret` / `TestXC001_IMEQueueMergeZeroDataLoss` / `TestXC001_UnifiedUndoRedoInterleaved` / `TestXC001_UTF8RuneSafety`）`-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 实机双栏（左编辑 + 右侧实时日程/分屏）连续敲字+拖拽零跳屏零闪烁 `@2x` 截图核验 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 真实源码核查与跨表面写回控制权冲突根因（`AsterLab@697063d`）

全仓检索确认：**当前 `AsterLab` 尚未调用过任何 `Buffer.Transact` / `Buffer.EditRemote` / `Buffer.NameStep` / `Buffer.EndGroup` / `Buffer.EditJoined`**。非编辑器表面修改纯 `.md` 走的是以下链路：

1. `vault_host.go:3656` `editDocAtomic` 调 `a.commitDocumentEdit(relPath, next, false)`（`vault_host.go:3682`）；
2. `vault_host.go:1701` `commitDocumentEdit` 全量替换 `ld.Source` 并写盘，随后调用 `a.syncLiveEditorsForFile(relPath, ld.Source)`（`vault_host.go:1753`）与 `a.syncOpenLiveViewsForFile(relPath, ld)`（`vault_host.go:1754`）；
3. `vault_host.go:2560-2578` `syncLiveEditorsForFile` **比 `Reset` 更糟**：发现内容不同直接执行 **`ed.Buffer = editor.NewBuffer(normSrc)`** 并重建 `ed.DiffBase`，彻底丢弃原 `Buffer` 实例及其 Undo/Redo 栈与 watcher 订阅；
4. `internal/asterdoc/live_markdown.go:4091-4100` 检测到外部文本变动时执行 **`st.Buffer.Reset(norm)`**（另在 `:4198`、`:4620`、`:5197`、`:6216` 仍有 4 处 `st.Buffer.Reset`）；
5. `internal/asterdoc/view.go:6817-6889` `quietSyncUnifiedBufferFromDoc` 已经验证了「最小公共前后缀 Diff + `st.Buffer.Edit(editor.Edit{Start: prefix, End: oldEnd, Text: want[prefix:newEnd]})`」可无损保留 `editor.Block` 与输入焦点，但存在 **1 个隐藏 UTF-8 Bug**：`:6848-6855` 直接按字节对比 `cur[prefix] == want[prefix]`，两个汉字或 Emoji 共享前导 UTF-8 字节时可能切入字符中间（需先对齐 UTF-8 rune 边界）。

该现状引发 **4 大跨表面系统级缺陷**：
- **缺陷 1（砸毁编辑器原生 Undo 栈）**：`mygo/ui/editor/buffer.go:362, 370` 的 `Buffer.Reset` 直接清空 `b.undo, b.redo, b.openTx = nil, nil, nil`；`syncLiveEditorsForFile`（`vault_host.go:2571`）甚至直接换掉整个 `Buffer` 对象；`editDocAtomic`（`vault_host.go:3682`）传 `takeEditSnapshot=false`，导致改完日程按 `Ctrl+Z` 既撤不回日程、又丢了文字撤销历史。
- **缺陷 2（光标/选区漂移与抢焦）**：`live_markdown.go:4094-4096` 仅做了 `if cur := ui.Untrack(st.Cursor); cur > len(norm) { st.Select(len(norm), len(norm)) }`，未利用 `Buffer.Edit` 原生偏移重映射语义处理同窗格/分屏双视图，改写光标上方 `<step>` 或 frontmatter 时容易导致偏移错位。
- **缺陷 3（中文 IME 组合态静默分叉）**：`live_markdown.go:4076, 4091` 在 `isComposing := ui.Untrack(st.Composing)` 为 `true` 时直接跳过同步，**没有暂存 `pendingPatches` 队列**；用户一旦落字，编辑器把旧文本写回磁盘，外部表面（日历/Run）刚做的修改被静默覆盖。
- **缺陷 4（模块级局部哈希已存在但缺外部补丁联动）**：当前 `HEAD` 已通过 `view.go:6895` `afterInlineModuleMutation` + `inline_blocks.go:79` `fastModuleHash` 实现单模块 `RevSig` 增量刷新（取代旧版全局重建），但该路径**仅覆盖内嵌块自身回调**；来自外部表面的 `commitDocumentEdit` 仍走全量 `v.Invalidate()`（`vault_host.go:2593`），且未通知 `pendingPatches` / `LocalEditGuard`（`inline_blocks.go:20`）。

### 1.2 真实 `mygo/ui/editor/buffer.go` API 对照表（零伪造接口）

核查 `mygo@v1.0.0-beta.17-asterlab.2/ui/editor/buffer.go` 后，本 RFC 严格只使用以下真实 API（废除旧稿中的伪造名称 `ReplaceRangeAsUndoGroup`）：

| 真实方法（源码行号） | 语义与 Undo 行为 | `XC-2026-001` 指定用途 |
|---|---|---|
| `Buffer.EndGroup()`（`:946`） | 清空 `b.lastEdit` 并 `settle()` 上一步，强制下一笔编辑开新 Undo 步 | 在外部补丁写入活跃 `Buffer` **之前**调用，防止与用户刚打完的文字/输入法步骤黏连 |
| `Buffer.Transact(fn func())`（`:461`） | 通过 `b.open` 计数将 `fn` 内所有 `Edit` / `EditWithLineEndings` 合并为 **1 条** Undo 步 | 包裹一次语义操作（单处或多处非重叠 `editor.Edit`），确保「1 次 `Ctrl+Z` 完整撤销」 |
| `Buffer.NameStep(name string)`（`:487`） | 为当前 `Transact` 或最近一步设置 Undo/Redo 标签（`UndoName()` / `RedoName()`） | 传入中文短动词，如 `"调整步骤时长"`、`"切换实验阶段"`、`"转存观察记录"` |
| `Buffer.Edit(edits ...Edit)`（`:403`） | `editOther` 语义原子替换 UTF-8 字节区间，内部调用 `snapRuneStart`/`snapRuneEnd`（`:757, :773`）防拆多字节字符，自动重映射所有挂载视图的 Caret/Selection/Fold | 本地来源可撤销补丁（日历、侧栏、备料速记本、Run 显式采纳） |
| `Buffer.EditRemote(edits ...Edit)`（`:654`） | **不进入本地 Undo 栈**；调用 `rebase()`（`:1227`，于 `:666-667` 调用）将未重叠的既有 Undo/Redo 步骤自动平移过外部补丁（仅丢弃与补丁区间直接重叠的步骤） | 外部 `fsnotify` 磁盘变更、后台同步合并（见 [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) `EditorReloadHandshake`）、非用户主动撤销源的被动刷新 |
| `Buffer.Snapshot()` / `Buffer.MarkSavedAt(s Snapshot)`（`:244, :350`） | 无锁读取不可变版本快照；异步落盘成功后精准标记该快照为已保存，绝不误清落盘期间新敲入的修改态 | 异步落盘闭环：避免 `Modified()` 假阴性或假阳性 |
| `Buffer.Reset(text string)`（`:362`） | **清空 `undo/redo/openTx`（`:370`）**，仅保留文档首次加载/切换文件/用户显式强制重载使用 | **严禁**出现在任何外部表面增量写回链路 |

### 1.3 待拍板设计决策（需用户确认）

1. **【决策 D1】Undo 栈仲裁：外部表面补丁是否合并进活跃编辑器的同一条 `Ctrl+Z` 时间线？**
   - **推荐方案（统一事务 Undo 时间线）**：当目标 `.md` 正挂载于活跃编辑器 `editor.Buffer` 时，用户发起的外部表面意图（日历拖拽、右侧实时日程改时长、备料速记本转存）通过 `EndGroup()` → `Transact(func() { NameStep(undoLabel); Edit(edits...) })` 进入同一条 Undo 栈——连续按 `Ctrl+Z` 自然回退「最后打的字 → 侧栏时长调整 → 之前打的字」。对于未在任何编辑器打开的后台 `.md`，走 `LiveDocument.UndoStack` 配合轻提示「撤销」按钮。对于外部 `fsnotify`/远端同步写入，则走 **`Buffer.EditRemote`**（变基保留未重叠的本地撤销步）。
   - **备选方案**：编辑器与日历/侧栏各自维护独立 Undo 栈（缺点：用户跨表面按 `Ctrl+Z` 难以预期回退目标）。
2. **【决策 D2】当 `BaseSHA256` 校验不匹配（例如用户在 IME 落字瞬间刚好改到同一行 `<step>`）时如何仲裁？**
   - **推荐方案（先语义重算，再降级提示，绝不静默丢弃或硬覆写）**：结构化意图（`StepTagAttrPatch`、`ScheduleFrontmatterPatch`）在 `CompositionEnd` 后基于最新文档文本重新调用 `AsterCore/asterdoc` 计算最小 `SourceBytePatch`；若目标 `StepID` 仍存在则无损合入，若已被用户刚删除，丢弃该过期补丁并推 1 条轻提示「步骤已变动，外部调整已跳过」。

---

## 2. 外环：统一外部写回仲裁流程（6 步闭环）

1. **提交意图**：所有非编辑器表面（日历、实时日程、Run、备料速记本、分屏、AsterNous、插件）禁止调用 `Buffer.Reset` 或替换 `ed.Buffer`，统一向 `DocumentPatchCoordinator.Apply(intent)` 提交 `PatchIntent`。
2. **前置门禁**：统一拦截 ① 只读模板目录（`guardEditableMarkdownNote`）② 21 CFR Part 11 电子签章封存文档（`isDocumentSealed`）③ 物理删除/移动文件（`os.Stat`）。
3. **最小字节补丁计算**：
   - 结构化修改：`StepTagAttrPatch` / `ScheduleFrontmatterPatch` 直接输出 rune 对齐的 `SourceBytePatch`；
   - 整文本 diff 兜底：`ComputeSurgicalDiffEdits(oldText, newText)` 执行公共前后缀扫描并**强制执行 UTF-8 rune 边界回退/前伸**（修正 `view.go:6848` 字节级切分风险）。
4. **活跃编辑器原位合入（Zero-Reset Path）**：
   - 若目标文件挂载于 ≥1 个活文档 `editor.State`：
     - 任一挂载窗格 `ui.Untrack(st.Composing) == true` → 入 `pendingPatches` 队列（按 FIFO 保序），待全部窗格 `CompositionEnd` 立即逐条重算并冲刷；
     - 否则按 `intent.UndoMode` 选择 `Transact + NameStep + Edit`（本地可撤销）或 `EditRemote`（外部被动变基），**彻底绕开 `Reset` 与 `NewBuffer`**。
5. **原子落盘与自回声屏蔽**：写入 `ld.Source` 后持 `snap := buf.Snapshot()` 异步落盘，完成时调用 `buf.MarkSavedAt(snap)` 并 `VaultWatcher.SyncSnapshot()`；仅更新哈希确实变化的 `inlineModStates` 的 `RevSig`（跳过未变更模块与 `LocalEditGuard == true` 模块）。
6. **跨表面广播**：更新 `VaultIndex`、实时日程、主日历、大纲/反链与分屏；对 `UndoModeLocal` 附带克制单行轻提示（含「撤销」按钮）。

---

## 3. 中环 · Go 接口契约、IME 队列状态机与多窗格同步时序

### 3.1 `AsterCore/asterdoc` 补丁原语与 `DocumentPatchCoordinator`

```go
// AsterCore/asterdoc/surgical_patch.go
package asterdoc

import "unicode/utf8"

// SourceBytePatch 描述严格对齐 UTF-8 rune 边界的最小字节替换区间。
type SourceBytePatch struct {
    ByteStart   int    // 满足 utf8.RuneStart(base[ByteStart]) 或 == len(base)
    ByteEnd     int    // ByteStart <= ByteEnd <= len(base)，同样对齐 rune 边界
    Replacement string
    BaseSHA256  string
    Origin      string // "live_calendar" | "calendar" | "run" | "prep_pad" | "split_pane" | "agent" | "fsnotify"
    UndoLabel   string // 传给 Buffer.NameStep，例如 "调整步骤时长"
}

// SnapPatchRangeToRuneBounds 对齐公共前后缀切点，防止多字节汉字/Emoji 被拆出 U+FFFD。
func SnapPatchRangeToRuneBounds(base string, start, end int) (int, int) {
    if start < 0 {
        start = 0
    }
    if end > len(base) {
        end = len(base)
    }
    for start > 0 && start < len(base) && !utf8.RuneStart(base[start]) {
        start--
    }
    for end < len(base) && !utf8.RuneStart(base[end]) {
        end++
    }
    if end < start {
        end = start
    }
    return start, end
}

// RebaseOffset 在无原生 Buffer 的纯字符串上下文（如分屏缓存/书签）重算字节偏移。
func RebaseOffset(pos, patchStart, patchEnd, replLen int) int {
    delta := replLen - (patchEnd - patchStart)
    switch {
    case pos <= patchStart:
        return pos
    case pos >= patchEnd:
        return pos + delta
    default:
        return patchStart + replLen
    }
}
```

```go
// AsterLab/prototypes/mygo-run/internal/asterdoc/patch_coordinator.go
package asterdoc

import (
    "github.com/egoist/mygo/ui/editor"
    coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

type PatchUndoMode uint8

const (
    // PatchUndoLocal 走 EndGroup + Transact + NameStep + Edit（进入统一 Ctrl+Z 时间线）
    PatchUndoLocal PatchUndoMode = iota
    // PatchUndoRemote 走 EditRemote（fsnotify / 远端同步变基，保留未重叠本地撤销步）
    PatchUndoRemote
)

type PatchIntent struct {
    RelPath     string
    BaseSHA256  string
    Origin      string
    UndoLabel   string
    UndoMode    PatchUndoMode
    // Compute 根据最新文档全文重算最小补丁；返回 nil 表示语义无变化，
    // 返回 ErrPatchTargetGone 表示目标步骤/块已被删除（安全跳过并提示）。
    Compute func(latestSource string) ([]coreasterdoc.SourceBytePatch, error)
}

type PatchResult struct {
    Applied       bool
    QueuedForIME  bool
    SkippedReason string // "" | "no_change" | "target_gone" | "sealed" | "readonly"
    NewVersion    uint64
    DeltaBytes    int
}

type PendingPatchItem struct {
    Intent     PatchIntent
    EnqueuedAt int64 // unix nano，用于 FIFO 保序与过期诊断
}

type DocumentPatchCoordinator interface {
    Apply(intent PatchIntent) (PatchResult, error)
    FlushPendingForFile(relPath string) ([]PatchResult, error)
    PendingCount(relPath string) int
    BindBuffer(relPath string, buf *editor.Buffer, docOffset int) (unbind func())
}

// applyToEditorBuffer 是唯一允许向活跃 editor.Buffer 注入外部修改的入口。
func applyToEditorBuffer(buf *editor.Buffer, mode PatchUndoMode, undoLabel string, edits []editor.Edit) {
    if buf == nil || len(edits) == 0 {
        return
    }
    if mode == PatchUndoRemote {
        buf.EditRemote(edits...)
        return
    }
    buf.EndGroup()
    buf.Transact(func() {
        if undoLabel != "" {
            buf.NameStep(undoLabel)
        }
        buf.Edit(edits...)
    })
}
```

### 3.2 IME 组合态 `pendingPatches` 队列状态机

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Composing : CompositionStart (任一挂载窗格 st.Composing()==true)
    Idle --> Applying : Apply(intent)
    Applying --> Idle : EndGroup+Transact+NameStep+Edit 或 EditRemote 完成
    Composing --> ComposingQueued : Apply(intent) → 追加至 pendingPatches FIFO（0 触碰 Buffer）
    ComposingQueued --> ComposingQueued : 继续收到 Apply(intent)（保序入队）
    ComposingQueued --> Flushing : 全部窗格 CompositionEnd / Cancel
    Composing --> Idle : CompositionEnd / Cancel（队列为空）
    Flushing --> Idle : 逐条基于最新 Buffer.String() 调 intent.Compute() → 合入 / target_gone 轻提示
    Flushing --> ComposingQueued : 冲刷途中用户再次触发 CompositionStart（剩余项留队）
```

**不变量**：
1. 处于 `Composing` / `ComposingQueued` 时，严禁调用 `Buffer.Edit`、`Buffer.EditRemote`、`Buffer.Reset` 或 `Invalidate()`；
2. 冲刷时严格逐条以**上一条合入后的最新文本**重新执行 `intent.Compute(latest)`；若 `target_gone` 则仅跳过该条并推送轻提示，后续不相关补丁继续合入；
3. 若单文件队列超过安全阈值（如 64 条），对同 `(Origin, TargetKey)` 的连续滑杆/时长调整意图仅保留最新一条（Coalescing），避免堆积重算。

### 3.3 多窗格（左右分屏 / 源码态 + 实时编辑态）同步时序

```mermaid
sequenceDiagram
    participant Cal as 右侧实时日程 / 主日历
    participant Coord as DocumentPatchCoordinator
    participant Buf as 共享 editor.Buffer
    participant P1 as 左分屏 View A (Focused)
    participant P2 as 右分屏 View B (Idle)
    participant Disk as Vault 磁盘 & Index

    Cal->>Coord: Apply(PatchIntent{Origin:"live_calendar", UndoLabel:"调整步骤时长"})
    Coord->>Coord: 门禁校验（非模板/非封存/文件存在）
    alt 任一窗格 Composing()==true
        Coord-->>Cal: PatchResult{QueuedForIME:true}（入队等待 CompositionEnd）
    else 非组合态
        Coord->>Buf: EndGroup() + Transact(NameStep + Edit(rune-aligned))
        Buf-->>P1: 内部 watcher 通知版本递增（保留 Focus、Caret 随变化偏移重映射、不滚屏）
        Buf-->>P2: 内部 watcher 通知版本递增（不抢 Focus、独立 ScrollY 纹丝不动）
        Coord->>Disk: snap := Buf.Snapshot() → 异步写盘 → Buf.MarkSavedAt(snap)
        Coord->>P1: 仅递增变更模块的 inlineModStates[id].RevSig（跳过 LocalEditGuard）
        Coord->>P2: 同上，同步 VaultIndex / 日历 / 大纲
        Coord-->>Cal: PatchResult{Applied:true, NewVersion:v}
    end
```

> **分屏架构红线**：同一 `.md` 在左右分屏打开时，两个窗格的 `editor.State` 必须挂载**同一个 `*editor.Buffer` 指针**（利用 `mygo` 原生多视图共享 Buffer 能力，`buffer.go:18-24`）；`vault_host.go:2571` 严禁再用 `editor.NewBuffer(normSrc)` 替换 `ed.Buffer`。

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 零静默覆写正文与实验草稿 | `SCI-002.5` | 所有外部表面（日历/侧栏/AI/标签）回写 `.md` 必须经 `SourceBytePatch` + `BaseSHA256` 校验；IME 组合态暂存队列，严禁 `Buffer.Reset` 吞字或砸毁撤销栈 |
| 历史实测值不可变 | `SCI-004.1` | 级联日期/参数补丁只允许改动计划属性字段，绝不修改已落盘的历史实测记录与 `actual_at` 时间戳 |

---

## 4. 兄弟调用点清扫与六轴组合交叉矩阵

### 4.1 水平兄弟清扫表（消除全部 `Buffer.Reset` / `NewBuffer` 误用）

| 源码位置 | 现状 | 改造动作 |
|---|---|---|
| `vault_host.go:2571` (`syncLiveEditorsForFile`) | 重建 `ed.Buffer = editor.NewBuffer(normSrc)` | 改为经 `DocumentPatchCoordinator.Apply` 注入 `PatchUndoRemote` 或复用同 `Buffer` |
| `vault_host.go:3656, 3682` (`editDocAtomic`) | 绕过 `Buffer` 整篇替换且 `takeEditSnapshot=false` | 改为构造 `PatchIntent{UndoMode: PatchUndoLocal}` 进统一仲裁器 |
| `internal/asterdoc/live_markdown.go:4093` | 外部变化调 `st.Buffer.Reset(norm)` + 仅 clamp 长度 | 替换为协调器原位 `Edit` / `EditRemote`，IME 态进 `pendingPatches` |
| `internal/asterdoc/live_markdown.go:4198, 4620, 5197, 6216` | 内部斜杠命令 / 清洗 / 快捷操作调 `st.Buffer.Reset` | 改为 `st.Buffer.Transact` + `st.Buffer.Edit` 保留撤销历史 |
| `internal/asterdoc/view.go:6848-6858` (`quietSyncUnifiedBufferFromDoc`) | 字节级公共前后缀扫描 + 裸 `st.Buffer.Edit` | 补齐 `SnapPatchRangeToRuneBounds` 并接入 `EndGroup` / `NameStep` |

### 4.2 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 侧栏/日历改上游 `<step>` × 下游正文编辑** | 光标停在第 80 行打字，侧栏改第 5 行 `<step duration>`：光标精确随 `Δbytes` 平移、0 丢焦、0 跳滚、0 展开非光标区组件 | `TestXC001_UpstreamPatchPreservesCaret` |
| **× 编辑器中文 IME 组合态 × 外部写回** | 拼音组合未落字时收到侧栏/Run frontmatter 更新：候选窗不断开、`pendingPatches` 保序暂存；落字后同帧重算合入，双方修改 100% 均不丢失 | `TestXC001_IMEQueueMergeZeroDataLoss` |
| **× 左右分屏同文件 × 交替编辑与外部补丁** | 左屏打字、右屏浏览、同时侧栏改时长：双屏共享 `*editor.Buffer`，字节一致、非操作侧不抢焦点、各自 `ScrollY` 纹丝不动 | `TestXC001_SplitPaneDualSyncNoFocusSteal` |
| **× 内嵌科学组件填表 × 外部写回其他区域** | 光标在 `cell_seeding` 输入框打 `"75"` 时外部改了 frontmatter `stage`：组件输入框零丢焦、`fastModuleHash` 未变模块零重建 | `TestXC001_ExternalPatchDoesNotRebuildUnchangedSciBlock` |
| **× 连续 `Ctrl+Z` / `Ctrl+Y` 混合撤销** | 正文敲字 A → 侧栏改时长 B（`NameStep="调整步骤时长"`）→ 正文敲字 C → 连按 3 次 `Ctrl+Z` 精准回退 C → B → A，`Ctrl+Y` 精确重做；另测 `EditRemote` 不入撤销栈且不破坏非重叠撤销步 | `TestXC001_UnifiedUndoRedoInterleaved` |
| **× 已封存文档 / 只读 / UTF-8 边界 / 过期补丁** | 封存文档硬拦截（0 字节改写）；随机 CJK/Emoji 公共前导字节补丁不产生 `U+FFFD`；目标步骤已删时返回 `target_gone` 并推轻提示 | `TestXC001_SealedAndStalePatchSafety` |

---

## 5. 内环验收与 PDCA 台账

- [x] **L1（Wave 0 核心已落地）**：`AsterCore/asterdoc/surgical_patch.go` + `AsterCore/asterdoc/surgical_patch_test.go`（4 项属性/边界单测）及 `internal/asterdoc/surgical_patch_test.go`（`TestXC001_UpstreamPatchPreservesCaret`、`TestXC001_IMEQueueMergeZeroDataLoss`、`TestXC001_UnifiedUndoRedoInterleaved`、`TestXC001_UTF8RuneSafety`）在 `go test -race` 全绿；`vault_host.go` 并发竞态（`syncVaultWatcherAfterSelfWrite`）同步修复并通过。*待后续补齐 `TestXC001_SplitPaneDualSyncNoFocusSteal` 与 `FuzzXC001_SurgicalUTF8Patch` 深化覆盖。*
- [ ] **L2**：待 L2 实机像素审验（双栏实机联测：左文档输入中文 + 右侧实时日程连续拖拽改时长 + 左右分屏同步）。

| 日期 / 版本 | 审计发现 | 根因 | 受益兄弟模块 | 新增回归用例 |
|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | 侧栏改时长砸毁编辑器 Undo 栈、IME 组合期外部写回易丢更新、光标偏移漂移 | `commitDocumentEdit` → `st.Buffer.Reset(norm)` | `005` / `007` / `008` / `009` / `010` / `012` / `023` | `TestXC001_*` |
| 2026-12-30 / `697063d` | ① 旧稿使用了伪 API `ReplaceRangeAsUndoGroup`；② `syncLiveEditorsForFile`（`vault_host.go:2571`）甚至重建 `ed.Buffer = editor.NewBuffer`；③ `quietSyncUnifiedBufferFromDoc`（`view.go:6848`）按字节找公共前后缀未对齐 UTF-8 rune 边界；④ 全仓零调用 `Transact`/`NameStep`/`EndGroup`/`EditRemote` | 未对接 `mygo/ui/editor/buffer.go` 真实事务与变基原语；`view.go` 旧引 `:1231` 已演进为 `:6895` 单模块哈希 | `live_markdown.go` 全部 5 处 `Buffer.Reset` + `vault_host.go` + `view.go` | `TestXC001_UnifiedUndoRedoInterleaved`、`FuzzXC001_SurgicalUTF8Patch` |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 0 落地**：新增 `AsterCore/asterdoc/surgical_patch.go`，接入 `live_markdown.go` / `widget_ops.go` / `view.go`（`EndGroup+Transact+NameStep+Edit`、UTF-8 rune 对齐、IME 排队与统一 Undo），并修复 `vault_host.go` `lastVaultSig` 数据竞态 | — | `005A–F` / `007` / `008` / `009` / `010` / `012` / `XC-011` | `TestSurgicalPatchSnapRangeToRuneBounds`、`TestRebaseOffset`、`TestMinimalDiffPatch`、`TestMinimalDiffPatchProperty`、`TestXC001_UpstreamPatchPreservesCaret`、`TestXC001_IMEQueueMergeZeroDataLoss`、`TestXC001_UnifiedUndoRedoInterleaved`、`TestXC001_UTF8RuneSafety` |
