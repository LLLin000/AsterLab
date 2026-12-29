# [XC-2026-001] 外部表面写回纯 `.md` 最小字节补丁（Surgical Range Patch）与编辑器光标 / IME / Undo 仲裁契约

- **状态**：`Audited · Ready for Review`（横切交叉机制 RFC · 依据 `WORKFLOW_AND_RELEASE.md` §1.5 交叉拆分规则独立建档）
- **模板类型**：横切架构与交互仲裁协议（`XC-RFC`）
- **归属模块**：
  - `AsterCore/asterdoc/{steps.go, frontmatter.go}`（新增 `SourceBytePatch` 精确字节区间计算）
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, view.go, inline_blocks.go}`
  - `AsterLab/prototypes/mygo-run/vault_host.go`（`commitDocumentEdit` / `editDocAtomic` / `syncLiveEditorsForFile`）
- **双向关联 RFC**：
  - [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学组件表单回写防丢焦）
  - [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（三级主日历直操写回与单步撤销）
  - [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧边栏实时日程拖拽改 `duration`/`at`、拖选插步反向同步）
  - [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（Run 同步 frontmatter `stage` / 采纳临时步骤 / 写入复盘结论）
  - [`FE-2026-010`](FE-2026-010-floating-prep-pad.md)（备料速记本一键转存 `> [!obs]`）
  - [`FS-2026-012`](FS-2026-012-filetree-tabs-splitpane.md)（左右分屏同文件双向同步） · [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md)（AsterNous Agent `edit()` 写回）
  - 其余消费方（均经本协议仲裁写回 `.md`）：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md) / [`005B`](FS-2026-005B-sciblocks-spatial-grid.md) / [`005C`](FS-2026-005C-sciblocks-design-matrix.md) / [`005D`](FS-2026-005D-sciblocks-curves-data.md) / [`005E`](FS-2026-005E-sciblocks-workflow-instruments.md) / [`005F`](FS-2026-005F-plate-designer-96well.md) · [`FS-2026-011`](FS-2026-011-home-dashboard.md) · [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) · [`FS-2026-019`](FS-2026-019-tags-outline-backlinks.md) · [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) · [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面写回单一真源闭环** | `[~]` 待审 | 终结 `commitDocumentEdit` → `st.Buffer.Reset` 暴力全量重置架构 | 2026-12-29 |
| **中环 · 仲裁协议与六轴组合矩阵** | `8/8` 已深审 | 明确 `SourceBytePatch`、IME 暂存队列、`Δbytes` 光标重算、自回声屏蔽、统一 Undo 栈 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 多表面并发写回 + IME 组合态 + 分屏双缓冲 + `Ctrl+Z` 连续撤销对抗测试（`-race`） | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 实机双栏（左编辑 + 右侧实时日程/分屏）连续敲字+拖拽零跳屏零闪烁录屏/截图核验 | — |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 跨表面写回控制权冲突根因审计（精确源码证据）

目前全仓所有非编辑器表面（右侧实时日程、主日历、Run 状态同步、快捷按钮、Agent `edit`、分屏另一侧）修改纯 `.md` 都经过同一条粗暴链路：
1. `vault_host.go:3656` `editDocAtomic` / `vault_host.go:1701` `commitDocumentEdit(relPath, nextSource, takeEditSnapshot)`：全量替换整份 `ld.Source` 并写盘；
2. `vault_host.go:1753` `syncLiveEditorsForFile` → `live_markdown.go:3377-3389` 检测到 `norm != entry.syncedText && !isSelfCommit`，直接执行 **`st.Buffer.Reset(norm)`**！

该全量重置模式引发 **4 大跨表面系统级缺陷**：
- **缺陷 1（砸毁编辑器原生 Undo 栈）**：`st.Buffer.Reset(norm)` 直接清空 MyGo `editor.Buffer` 的字符级撤销历史；且 `editDocAtomic`（`vault_host.go:3682`）还传了 `takeEditSnapshot=false`，导致用户拖拽改日程后按 `Ctrl+Z` 既撤不回日程修改、又丢了刚才打的文字撤销记录。
- **缺陷 2（光标/选区漂移与抢焦）**：`live_markdown.go:3380` 仅做了 `if cur > len(norm) { st.Select(len(norm), len(norm)) }`，**未按补丁前后的字节差 `Δbytes` 重算光标位置**。修改光标上方任何 `<step>` 属性或 frontmatter（如 `stage: planned` → `in_progress` 增加 4 字节），正文光标会立刻向左漂移 4 字节甚至插进汉字中间或触发邻近组件展开源码！
- **缺陷 3（中文 IME 组合态静默分叉）**：`live_markdown.go:3377` 在 `st.Composing()==true` 时跳过了 `Buffer.Reset`，但**没有暂存待合入队列**。一旦用户落字，编辑器把旧文本覆盖写回磁盘，外部表面（日历/Run）刚做的修改**被静默吃掉**！
- **缺陷 4（自回声引发全量科学组件子树重建）**：`view.go:1231` 检测到 `v.Doc.Source` 哈希变化递增全局 `inlineBlocksRevSig`，导致页面内所有科学计算器/孔板表单瞬间重建丢焦（与 `FS-2026-005` 缺陷 2 同根同源）。

### 1.2 待拍板设计决策（需用户确认）

1. **【决策 D1】Undo 栈仲裁：外部表面补丁是否合并进活跃编辑器的同一条 `Ctrl+Z` 时间线？**
   - **推荐方案（强烈建议：统一事务 Undo 时间线）**：当目标 `.md` 正在活跃编辑器打开时，侧栏/日历/速记本产生的 `SourceBytePatch` 以单步独立 Undo 边界（`ReplaceRangeAsUndoGroup`）进入该编辑器 Undo 栈——用户在编辑器里连续按 `Ctrl+Z` 可以自然地先撤回侧栏时长调整，再撤回之前敲入的句子，体验与 Obsidian / VS Code 插件生态完全一致。对于未打开在任何编辑器中的后台 `.md` 文件，走 `LiveDocument.UndoStack` 配合右上角轻提示「撤销」按钮。
   - **备选方案**：编辑器与日历/侧栏各维护独立 Undo 栈（缺点：用户在不同表面切换按 `Ctrl+Z` 容易迷糊到底撤销了哪边）。
2. **【决策 D2】当 `BaseSHA256` 校验不匹配（例如用户刚在 IME 落字且刚好改到同一行 `<step>`）时如何仲裁？**
   - **推荐方案（先重算再降级提示，绝不静默丢弃或硬覆写）**：若待合入补丁针对结构化语义（如 `StepTagAttrPatch{StepID, Duration}`），在 `CompositionEnd` 后基于**最新文档文本重新计算一次 `ComputeStepTagAttrPatch`**；若目标 `StepID` 仍存在则无损合入；若已被用户刚删除，放弃该过期补丁并推 1 条轻提示「步骤已变动，外部调整已跳过」。

---

## 2. 外环：统一外部写回仲裁流程（6 步闭环）

1. **提交请求**：任何外部表面（日历、侧栏、Run、备料速记本、分屏、AsterNous）严禁自行拼字符串调用 `Buffer.Reset`，必须向 `DocumentPatchCoordinator` 提交结构化写回意图（`PatchIntent` + `OriginSurface` + `BaseSHA256`）。
2. **前置门禁**：统一校验 ① 非模板只读目录 ② 非 21 CFR Part 11 已封存（Sealed）③ 非物理删除文件（`os.Stat`）。
3. **最小字节补丁计算**：由 `AsterCore/asterdoc` 计算最小 UTF-8 字节区间 `{ByteStart, ByteEnd, Replacement}`（若为整文档外部文件 `fsnotify` 替换，则计算最小公共前后缀 Diff 区间）。
4. **活跃编辑器原位合入（Zero-Reset Path）**：
   - 若该文件正挂载于 ≥1 个活文档 `editor.State`（含左右分屏）：
     - 若任一主编辑窗处于 `st.Composing()==true`：补丁入 `pendingPatches` 队列，待 `CompositionEnd` 立刻按最新文本重算/合入；
     - 否则对所有挂载该文件的 `editor.State` 执行原子 `ReplaceRange`，按 `Δbytes` 精确平移各窗格的 `Cursor`/`Selection`（绝不抢焦点！），同步刷新 `entry.syncedText` 与 `entry.lastOwnedSource`，**彻底绕开 `Buffer.Reset`**。
5. **原子落盘与自回声屏蔽**：写入磁盘并更新 `VaultWatcher.SyncSnapshot()`，按模块级哈希仅通知真正变动的 `inlineModuleHostState`（不影响其他未改动的科学组件焦点）。
6. **跨表面广播**：刷新 `VaultIndex`、`LiveDocSchedule`、主日历、主页今日议程与分屏另一侧，并经 `Shell.PushToast` 给出带「撤销」的克制单行轻提示。

---

## 3. 中环 · 内核 Go 接口与光标/选区数学不变量

```go
// AsterCore/asterdoc/surgical_patch.go
type SourceBytePatch struct {
    ByteStart   int    // 严格对齐 UTF-8 rune 边界
    ByteEnd     int    // ByteStart <= ByteEnd <= len(base)
    Replacement string
    BaseSHA256  string
    Origin      string // "live_calendar" | "calendar" | "run" | "prep_pad" | "split_pane" | "agent"
    UndoLabel   string // 面向用户的中文简短描述，如 "调整步骤时长"
}

// RebaseOffset 根据补丁区间与字节增量，无损重算编辑器光标/选区位置
func RebaseOffset(pos, patchStart, patchEnd, replLen int) int {
    delta := replLen - (patchEnd - patchStart)
    switch {
    case pos <= patchStart:
        return pos // 补丁在光标之后：纹丝不动
    case pos >= patchEnd:
        return pos + delta // 补丁在光标之前：精确平移，绝不漂移
    default:
        return patchStart + replLen // 光标恰好落在被改属性内：安全夹紧至替换尾
    }
}
```

### 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 侧栏/日历改上游 `<step>` × 下游正文编辑** | 光标停在第 80 行打字，侧栏改第 5 行 `<step duration>`：光标仍精确停在原字后，0 丢焦、0 跳滚、0 展开非光标区组件 | `TestXC001_UpstreamPatchPreservesCaret` |
| **× 编辑器中文 IME 组合态 × 外部写回** | 拼音组合未落字时收到侧栏/Run frontmatter 更新：候选窗不断开；落字后同帧重算合入补丁，双方修改 100% 均不丢失 | `TestXC001_IMEQueueMergeZeroDataLoss` |
| **× 左右分屏同文件 × 交替编辑与外部补丁** | 左屏打字、右屏只读/编辑、同时侧栏改时长：双屏字节一致，非操作侧不抢焦点、各自滚动位置纹丝不动 | `TestXC001_SplitPaneDualSyncNoFocusSteal` |
| **× 内嵌科学组件填表 × 外部写回其他区域** | 光标在 `cell_seeding` 输入框打 `"75"` 时，外部同步改了 frontmatter `stage`：组件输入框零丢焦、局部哈希不变不重建子树 | `TestXC001_ExternalPatchDoesNotRebuildUnchangedSciBlock` |
| **× 连续 `Ctrl+Z` / `Ctrl+Y` 混合撤销** | 正文敲字 A → 侧栏改时长 B → 正文敲字 C → 连按 3 次 `Ctrl+Z` 依次精准回退 C → B → A，连按 `Ctrl+Y` 精确重做 | `TestXC001_UnifiedUndoRedoInterleaved` |
| **× 已封存文档 / 磁盘只读 / 并发过期补丁** | 封存文档硬拦截（0 字节改写）；目标步骤已被删时丢弃过期补丁并推轻提示，绝不越界写坏 UTF-8 字符 | `TestXC001_SealedAndStalePatchSafety` |

---

## 4. 内环验收与 PDCA 台账

- [ ] **L1**：`TestXC001_*` 6 项组合矩阵 + Fuzz 测试（随机 UTF-8 中文/Emoji 偏移 + 并发补丁）在 `go test -race` 全绿；全局 grep 确认除文档切换/首次加载/整文件强制重载外，外部写回路径 `st.Buffer.Reset` 调用次数归零。
- [ ] **L2**：双栏实机联测（左文档输入中文 + 右侧实时日程连续拖拽改时长 + 分屏同步）零闪屏、零光标漂移。

| 日期 / 版本 | 审计发现 | 根因 | 受益兄弟模块 | 新增回归用例 |
|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | 侧栏改时长砸毁编辑器 Undo 栈、IME 组合期外部写回易丢更新、光标偏移漂移 | `commitDocumentEdit` 统一走全量 `st.Buffer.Reset(norm)` | `005` / `007` / `008` / `009` / `010` / `012` / `023` | `TestXC001_*` |
