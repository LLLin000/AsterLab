# [XC-2026-008] 全库科研资产路径规范、自定义 `data/` 目录语义、内容哈希归档与引用重写统一协议

- **状态**：`Partially Implemented (W3 Archive Path & Content Store L1 Verified) · M2 Pending`（Wave 3 已落地 `internal/assets/archive.go`：`NormalizeVaultAssetRelPath`、自定义 `data/` 嵌套子目录、流式 SHA-256 `ArchiveToContentStore` 去重与 `VerifyArchivedBlob`；`RewriteAllVaultReferences` 全量重写与 D-XC08-1..3 待续）
- **模板类型**：横切交叉机制（`XC-RFC` · 全库唯一权威资产协议，**严禁在任何关联业务 RFC 中重复定义**）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/assets/archive.go`（Wave 3 权威归一化与内容寻址归档模块）
  - `AsterLab/prototypes/mygo-run/internal/vault/{vault.go, attachments.go, events.go}`
  - `AsterLab/prototypes/mygo-run/internal/scicamera/gallery_store.go`
  - `AsterLab/prototypes/mygo-run/internal/asterdoc/{attachment_store.go, wave3_run_lifecycle.go}`
  - `AsterLab/prototypes/mygo-run/{vault_host.go, experiment_page.go}`

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "路径归一化、安全拦截与内容寻址存储已过 L1；待 M2 完成全库资产写入统一收敛与孤儿墓碑。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "D-XC08-2"
    question: "三类科研资产落盘策略分工（零重复复制）？"
    options:
      - "推荐：data/ 原位引用 + 外部拖入走内容哈希归档 + 相机存 captures/"
      - "所有图片统一拷贝进 assets/"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 资产路径与单真源边界** | `[~]` W3 部分落地 | **已做（Wave 3）**：`NormalizeVaultAssetRelPath`（拦截 `..`/绝对/UNC/盘符/NUL/`.asterphoto.json` sidecar，支持自定义 `data/` 与嵌套 Unicode `Fig1/`/`Fig2/`）、`ParseCustomDataSubpath`、`ContentAddressedBlobRelPath`、流式 SHA-256 `ArchiveToContentStore` 去重原子提交与 `VerifyArchivedBlob`。**待做（M2）**：`RewriteAllVaultReferences` 块路径全量重写与 D-XC08-1..3 拍板 | 2026-12-30 |
| **中环 · 协议与接口契约** | `8/8` 已深审 | 盘清 6 项跨仓真实源码断链（重命名漏改 ```` ```asterlab ```` 块路径、漏迁 `ProjectDataDirs`、图库漏扫非 `data/` 与根 `data/` 图且渲染幽灵元数据、`gallery_meta.json` 跨课题同文件名 stem 碰撞） | 2026-12-29 |
| **内环 · L1 跨表面对抗验收** | `[x]` W3 核心已通过 | `internal/assets/asset_archive_w3_test.go`（`TestNormalizeVaultAssetRelPath_ValidAndUnicode` / `TestNormalizeVaultAssetRelPath_RejectsTraversalAbsoluteAndSidecar` / `TestParseCustomDataSubpath` / `TestArchiveToContentStore_DedupAndTamperDetection`）`-race` 全绿；*待 M2 补 `TestXC08_*` 重命名/幽灵元数据用例* | 2026-12-30 |

---

## 1. 拆分触发依据、现有代码缺口审计 & 待拍板设计决策

### 1.1 为何必须自动拆分为独立 `XC-2026-008`
满足 `WORKFLOW_AND_RELEASE.md` §1.5.5 **条件 1（跨 ≥ 2 个产品域的共享机制）**：
- 文件树（`FS-2026-012`）、全局图库（`FE-2026-013`）、CSV 预览（`FS-2026-014`）、内嵌科学组件 `data_table`/`image_compare`（`FS-2026-005D`）、纯 `.md` 图片与双链（`FS-2026-006`）、全局检索（`FS-2026-018`）、同步引擎（`FS-2026-022`）与 AsterNous（`FS-2026-023`）**共同依赖同一套路径解析、自定义 `data/` 归属、内容哈希归档与重命名重写协议**。若分散在各表面文档中定义，必然产生“文件树认得、图库扫不到、重命名漏改块内路径”的结构性撕裂。

### 1.2 真实源码审计缺口清单

| 缺陷域 | 精确源码位置 | 真实问题 | 严重度 |
|---|---|---|---|
| **重命名/移动漏重写 ```` ```asterlab ```` 块内资产路径** | `internal/vault/events.go:557-710` (`RewriteWikiAndRepeatLinks`) | 当前只重写 `[[双链]]`、Markdown `[...](...)`/`![...](...)`、`vault://` 与 frontmatter `repeat_of`；**完全未重写 ```` ```asterlab ```` YAML 块内的 `source_asset` / `image` / `preview_rel` / `raw_source_asset_path`**（见 `experiment_page.go:6413` 与 `wave3_run_lifecycle.go:455`）！一旦用户移动课题 `data/Fig1/wb.png` 或 `data/plate.csv`，文档里的 `image_compare` 和 `data_table` 溯源路径立刻断链。 | **P0** |
| **重命名/移动课题时漏迁移 `ProjectDataDirs` 与 `FolderTemplates`** | `internal/vault/vault.go:1488-1563` (`Rename` / `Move`) | 仅调用 `rewritePinnedNotes`、`rewriteHomePinsPrefix`、`RewriteRunDesignPaths`，**漏掉迁移 `v.Config.ProjectDataDirs` 与 `v.Config.FolderTemplates` 并 `SaveConfig()`**，重命名课题后自定义数据目录退化失效。 | **P0** |
| **图库扫描盲区与幽灵元数据卡片** | `internal/scicamera/gallery_store.go:633-751` (`ScanVaultGallery`) | ① 第 2 步 `if idx > 0` 要求至少两级路径，**漏扫 Vault 根级 `data/` 以及直接放在 `<project>/` 下（不在 `data/` 内）的科研图片**，与 `PRODUCT_AND_UX.md` §2「自动递归聚合整个 Vault 与各项目自定义 `data/`」不一致；② 第 4 步 `L716-751` 把磁盘文件已不存在的孤儿 `gallery_meta.json` 键仍拼成 `GalleryItem`（`PreviewAbs == ""`）塞进图库，形成无法打开的幽灵空白卡；③ `L506-515` `storeKeyByID` 按文件名 stem 反查，不同课题下的同名 `Fig1.png` 存在元数据串号风险。 | **P0** |
| **两套资产存储路径命名未收口** | `internal/vault/attachments.go:18-20` (`./assets/blobs/<sha[0:2]>/<sha><ext>`) vs `experiment_page.go` (`./assets/<name>`) vs `<project>/<dataDir>/**` | 仪器 CSV/XLSX 导入与大图片归档同时存在 `./assets/<orig>`、`./assets/blobs/<sha>` 与课题原位 `data/` 三种形态，缺少权威文档明确「何时原位引用（零复制）vs 何时入 `assets/blobs/` 不可变内容寻址归档」。 | **P1** |
| **跨平台路径归一化与大小写/分隔符** | `vault.go` / `gallery_store.go` / `tabs.go` | 多处各自手写 `strings.TrimPrefix(filepath.ToSlash(...), "./")`，未收敛到统一 `vault.NormalizeAssetRelPath`，Windows 反斜杠与 URL 空格编码（`%20`）在 Markdown 相对路径重写中易出错。 | **P1** |
| **孤儿 Blob 垃圾回收与完整性校验入口缺失** | `internal/vault/attachments.go:24-95` | 仅有 `StoreExternalAttachment` 与 `ReadAndVerifyExternalAttachment`，缺少被引计数/清理孤儿 Blob 策略（已封存文档引用的 Blob 永久受保护不可清理）。 | **P2** |

### 1.3 待拍板设计决策（需用户确认）

1. **【决策 D-XC08-1】全局图库扫描范围：严格「全 Vault 非隐藏目录全部图片」，还是仅限 `assets/**` + `<project>/<dataDir>/**`？**
   - **推荐方案（全 Vault 递归聚合全部非隐藏图片 + 智能标注归属课题与子目录）**：
     - 递归扫描整个 Vault（跳过 `.asterlab/`、`.git/`、`templates/`、隐藏点目录与 `.sync-conflict-*`）内的全部支持图片格式；
     - 若位于 `<project>/<dataDir>/<sub...>/` → `Project = <project>`、`SubFolder = <sub...>`；若直接位于 `<project>/<sub...>/` → `Project = <project>`、`SubFolder = <sub...>`；若位于 `assets/**` → `Project = ""`（归类为「公共附件」）；
     - 彻底杜绝“文件树里明明能看到这张图，图库里却找不到”的割裂感，同时完全兼容用户自定义的 `data/` 与 `Fig1/` 任意嵌套。
   - **备选方案**：仅扫 `assets/**` + `<project>/<dataDir>/**` + Vault 根 `data/**`，放在普通目录的图片不进图库。
2. **【决策 D-XC08-2】三种资产落盘策略的明确分工（零重复复制原则）**
   - **推荐方案（原位优先 + 内容寻址不可变归档）**：
     1. **用户主动放在 `<project>/<dataDir>/**` 的数据与图片**：保持原位不挪动、不复制；笔记与图库直接以规范相对路径引用（移动/改名由本协议全库重写）；
     2. **从外部拖入编辑器 / 粘贴剪贴板截图 / 仪器导入 `data_table` 原始字节留证（> 0B 需防篡改存证）**：统一走 `StoreExternalAttachment` 写入不可变内容寻址池 `./assets/blobs/<sha256[0:2]>/<sha256><ext>`，并在 YAML 记录 `source_sha256`、`orig_name`、`imported_at`（相同内容自动去重 0 冗余存储）；
     3. **科研相机拍摄原片**：保存于当前课题 `<project>/<dataDir>/captures/`（若无活跃课题则落 `./assets/captures/`），元数据**唯一集中**写入 `.asterlab/gallery_meta.json`，严禁在用户目录写入 `.asterphoto.json` sidecar。
   - **备选方案**：粘贴截图与相机拍摄统一继续写入 `./assets/` 平铺目录，仅 `>2MiB` 附件进 `./assets/blobs/`。
3. **【决策 D-XC08-3】磁盘已删除文件的孤儿 `gallery_meta.json` 条目如何处理？**
   - **推荐方案（扫描时静默跳过不渲染幽灵卡，保留 30 天墓碑供从回收站还原后自动恢复标注，超期自动惰性清理）**：绝不在图库里展示无图空白卡片，且用户误删后从 `.asterlab/trash/` 还原图片时标注/用途/连拍关系 100% 完好恢复。
   - **备选方案**：扫描发现磁盘文件不存在即刻从 `gallery_meta.json` 物理删除。

---

## 2. 边界划分与关联域双向互链矩阵

| 关联 RFC | 域 | 消费本协议的能力边界 | 该 RFC 独有职责（本协议不管） |
|---|---|---|---|
| [FS-2026-012](FS-2026-012-filetree-tabs-splitpane.md) | 域 C · 工作区 | 消费 `NormalizeAssetRelPath`、`ProjectDataDirs` 配置读写与重命名迁移、`RewriteAllVaultReferences` | 文件树 UI 渲染、快筛、标签页与分屏状态管理 |
| [FE-2026-013](FE-2026-013-gallery-and-lightbox.md) | 域 C · 图库 | 消费统一图片递归发现规则、`Project/SubFolder` 归属算法与 `.asterlab/gallery_meta.json` 原子读写 | 图库网格 UI、多维筛选、缩略图异步管线与灯箱手势 |
| [FS-2026-014](FS-2026-014-csv-preview-and-nous-handoff.md) | 域 C · 数据预览 | 消费文件分类 `ClassifyFileKind`、规范相对路径与重命名缓存失效事件 | CSV/XLSX 流式解析、列对齐与只读表格渲染 |
| [FS-2026-005D](FS-2026-005D-sciblocks-curves-data.md) | 域 B · 科学组件 | 消费 `StoreExternalAttachment`（`./assets/blobs/`）与 `source_sha256` 校验及重命名 YAML 重写 | `data_table`/`image_compare` 内部视图与科学计算 |
| [FS-2026-006](FS-2026-006-markdown-syntax-and-latex.md) | 域 B · Markdown | 消费 `[[双链]]` 与 `![alt](rel)` 路径规范及 `%20` 编解码规则 | Markdown 语法解析与渲染 |
| [XC-2026-009](XC-2026-009-send-to-nous-asset-handoff.md) | 横切 · AI 移交 | 消费 `vault://<normRelPath>` 规范键，并在重命名后同步刷新草稿芯片 | 右键菜单入口、幂等芯片与只读回写守卫 |
| `FS-2026-018` / `FS-2026-022` / `FS-2026-023` | 域 E · 平台 | 检索索引、局域网同步（增量传输 `assets/blobs/` 免重复传大文件）与 Agent 路径安全沙箱 | 检索打分、同步冲突模态框与 Agent 会话 UI |

---

## 3. 统一协议、路径规范与 Go 权威接口

### 3.1 路径规范唯一真源（Canonical Vault Relative Path）
- **标准形式**：`filepath.ToSlash` 正斜杠、无前导 `./` 或 `/`、无 `..` 越权段（拒绝路径穿越 Vault Root）、保留原始大小写（查重在大小写不敏感文件系统上按 `EqualFold` 守卫）。
- **目录保留语义**：
  - `.asterlab/**`：系统隐藏元数据（`config.json`、`local_state.json`、`workspace.json`、`gallery_meta.json`、`pantry.jsonl`、`plan-snapshots/`、`trash/`），**永不在用户文件树、图库或检索结果中裸露**；
  - `assets/blobs/<sha[0:2]>/<sha><ext>`：不可变内容寻址池（写入即只读，SHA-256 去重与读前校验）；
  - `<project>/<dataDir>/**`（默认 `data/`，支持全局 `config.dataDirName` 与课题级 `config.projectDataDirs` 覆写，任意嵌套如 `Fig1/`、`WB/`）：用户原位科研数据资产区。

### 3.2 统一引用重写引擎（`RewriteAllVaultReferences`）
取代分散的局部重写，文件/目录重命名或移动后由单一入口原子执行：
```go
type VaultRefRewriteReport struct {
    UpdatedNotes        int
    UpdatedWikiLinks    int
    UpdatedMarkdownRefs int
    UpdatedSciBlockRefs int // ```asterlab 块内的 source_asset / image / preview_rel
    MigratedConfigs     bool // ProjectDataDirs / FolderTemplates / PinnedNotes / HomePins
    MigratedGalleryMeta bool // .asterlab/gallery_meta.json
    MigratedRunPaths    bool // .asterlab/runs/
}

func (v *Vault) RewriteAllVaultReferences(oldRel, newRel string, isDir bool) (VaultRefRewriteReport, error)
```
- **严格防误伤**：重命名文件 `a.png` 时，YAML 块内只解析并替换精确匹配的白名单路径键（`source_asset`、`raw_source_asset_path`、`image`、`preview_rel`、`asset_path`、`file`），绝不做全文盲目字符串替换；
- **URL 空格兼容**：Markdown 链接内含空格路径（如 `![WB](data/Fig%201/band.png)` 与 `<data/Fig 1/band.png>`）先解码匹配，写回时保持合法 Markdown 编码格式；
- **已封存（Sealed）笔记硬保护**：遇到 21 CFR Part 11 已封存 `.md` 笔记**严禁自动改写其正文内容**（防破坏电子签章哈希），仅在 `VaultRefRewriteReport` 中记录提示并在移动受封存引用资产时弹出前置警告！

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

| 约束维度 | 引用公理 | 协议契约 |
|---|---|---|
| 内容哈希与原件不可变 | `SCI-004.1`, `SCI-005.3` | 原始实验图像与数据按 SHA-256 归档校验，保留真实文件后缀识别 MIME（禁伪装 PNG）与原始像素字节 |
| 路径规范与零断链 | `SCI-002.5` | 支持自定义可嵌套 `data/` 与 Unicode/空格/括号路径；重命名/移动原子重写全部 `.md`/块引用与 `gallery_meta.json`，严禁留孤儿元数据或静默覆盖同名数据 |

---

## 4. 跨表面不变量与六轴组合防冲突矩阵

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 跨课题同名文件防碰撞** | `ProjA/data/Fig1.png` 与 `ProjB/data/Fig1.png` 在 `gallery_meta.json` 严格按完整规范相对路径建键，绝不按 stem 串号覆写 | `TestXC08_SameStemAcrossProjectsNoMetaCollision` |
| **× 重命名含嵌套 `data/` 的课题** | 重命名课题 `ProjA → ProjA_v2` 一次性更新 `ProjectDataDirs`、`FolderTemplates`、`[[双链]]`、Markdown 相对图、```` ```asterlab ```` 块路径、`gallery_meta.json`、`HomePins` 与 Run 路径 | `TestXC08_RenameProjectFullRefRewriteClosure` |
| **× 已封存文档只读守卫** | 被已封存 `.md` 引用的资产移动/改名时，绝不静默篡改已封存 `.md` 破坏签章，必须前置提示用户 | `TestXC08_SealedNoteNeverRewrittenOnAssetMove` |
| **× 内容寻址去重与篡改检测** | 同一原始 CSV/TIFF 两次导入仅存 1 份 `assets/blobs/<sha>`；若磁盘字节被外部篡改，`ReadAndVerifyExternalAttachment` 硬阻断并报 SHA-256 校验失败 | `TestXC08_BlobDedupAndTamperDetection` |
| **× 删除与回收站还原闭环** | 软删图片进 `.asterlab/trash/` → 图库不显幽灵卡；从回收站还原 → `gallery_meta.json` 标注自动重连 | `TestXC08_TrashHideAndRestoreMetaRebind` |
| **× 路径穿越与跨平台分隔符** | `../secret`、`C:\...`、Windows `\` 与含中文空格路径全部安全归一化或拒绝越权 | `TestXC08_PathTraversalAndUnicodeSpaceSafe` |

---

## 5. 内环：跨表面验收门禁

- [ ] **L1**：`go test -race ./internal/vault ./internal/scicamera ./internal/asterdoc -run TestXC08_` 全绿 + Fuzz 路径归一化测试通过。
- [ ] **L1**：`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规；零 `.asterphoto.json` sidecar 写入断言通过。

---

## 6. PDCA 进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 域 C 交叉审计 | 资产路径、自定义 `data/`、`assets/blobs/`、`gallery_meta.json` 与重命名重写横跨 4 域，且存在块引用漏改、配置漏迁、图库漏扫与幽灵卡 4 类断链 | `events.go:557`、`vault.go:1488`、`gallery_store.go:643,716` | 全量收敛 7 份关联 RFC 的资产路径事实源至本文件 | 待落 `TestXC08_*` 6 项对抗用例 | 依据 §1.5.5 拆出 `XC-2026-008` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 路径归一化与内容寻址归档落地**：新增 `internal/assets/archive.go` 实现 `NormalizeVaultAssetRelPath`、`ParseCustomDataSubpath`、`ContentAddressedBlobRelPath`、`ArchiveToContentStore`（流式 SHA-256 去重+原子提交）与 `VerifyArchivedBlob`，严格拒收越权路径与 `.asterphoto.json` sidecar | — | `internal/assets/archive.go`（与 `XC-2026-009`/`internal/labio/bundle.go` 协同） | `TestNormalizeVaultAssetRelPath_ValidAndUnicode`、`TestNormalizeVaultAssetRelPath_RejectsTraversalAbsoluteAndSidecar`、`TestParseCustomDataSubpath`、`TestArchiveToContentStore_DedupAndTamperDetection` | 标为 `Partially Implemented (W3 Archive Path & Content Store L1 Verified) · M2 Pending` |
