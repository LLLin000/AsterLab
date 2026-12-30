# [FE-2026-013] 全局科研图库（Gallery）跨课题聚合筛选与灯箱（Lightbox）物理操控契约

- **状态**：`Partially Implemented (W3 Lightbox 8x Pointer Zoom & LayerStack L1 Verified) · M2 Pending`（Wave 3 已落地灯箱 `0.5x–8.0x` 指针中心滚轮/捏合缩放、`D-013-2`、6px 拖点防抖、`LayerStack` 单一 `Esc` 退栈与右键关闭叠加层移交 AsterNous；异步缩略图管线与 `D-013-1/3/4` 待续）
- **模板类型**：纯前端 UI / 交互需求（`FE-RFC` · 须附可交互 Prototype）
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/sci_camera_view.go`（`renderLabGalleryContent` / `renderLabGalleryLightbox` / `labGalleryState` / 缩略图与反色缓存）
  - `AsterLab/prototypes/mygo-run/internal/uikit/kit/darkroom_lightbox.go`（`DarkroomLightbox` / 缩放 / 平移 / 拖拽关闭状态机）
  - `AsterLab/prototypes/mygo-run/internal/scicamera/gallery_store.go`（`ScanVaultGallery` / `.asterlab/gallery_meta.json` 集中元数据）
  - `AsterLab/prototypes/mygo-run/internal/uikit/kit/contact_sheet.go`
- **关联活 RFC 与横切协议（双向互链，禁止两头重复定义）**：
  - **资产路径规范、自定义 `data/` 扫描边界、`.asterlab/gallery_meta.json` 与重命名迁移**：底层存储与扫描契约唯一收敛于 [XC-2026-008 全库科研资产路径与引用重写统一协议](XC-2026-008-asset-path-and-media-archive.md)
  - **图库卡片/灯箱右键「发给 AsterNous 分析」**：底层移交契约唯一收敛于 [XC-2026-009 全表面右键「发给 AsterNous 分析」移交契约](XC-2026-009-send-to-nous-asset-handoff.md)
  - **关联表面**：[FS-2026-012 文件树与自定义 `data/`](FS-2026-012-filetree-tabs-splitpane.md)、[FS-2026-005D 图像对比组件 `image_compare`](FS-2026-005D-sciblocks-curves-data.md)
- **对标标杆**：Apple Photos / Eagle（原生主题纸面画廊、多维瞬时筛选、极速异步缩略图）+ macOS Preview / Capture One Lightbox（1x 精准居中、指针中心滚轮平滑缩放与惯性、>1x 丝滑二维平移、1x 向下拖拽阻尼关闭与左右切图零手势打架）

```yaml rfc-status
module: "工作区与资产归档"
ceo_summary: "灯箱 8× 指针中心缩放、防抖与发给 Nous 已过 L1；待 M2 补齐图库筛选条与异步缩略图缓存。"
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
  - id: "D-013-1"
    question: "图库顶栏视图分组是否增加「全部」默认入口？"
    options:
      - "推荐：升格为「全部 | 暗房（科研原片）| 随手拍」"
      - "保持「暗房 | 随手拍」两分"
  - id: "D-013-4"
    question: "全屏灯箱背景幕布策略？"
    options:
      - "推荐：默认无彩色暗室幕布，支持一键切暗底/亮底"
      - "始终跟随全局纸面主题"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务流闭环** | `[~]` W3 灯箱核心已落地 | **已做（Wave 3）**：灯箱 `0.5x–8.0x` 指针中心滚轮/捏合缩放（`ComputeLightboxPointerZoom`/`ClampLightboxPan`，`D-013-2`）、6px 拖点防抖、右键「发给 AsterNous 分析」先收叠加层再开抽屉（`XC-2026-009`）与 `RegisterLightboxLayer` 单一 `TierLightbox` `Esc` 退栈（消除 `lab-gallery-lb-esc-guard` 竞态）。**待做（M2）**：图库子目录/时间筛选与异步缩略图（`D-013-1/3/4`） | 2026-12-30 |
| **中环 · 八维完备契约（含六轴矩阵）** | `8/8` 已深审 | 盘清 10 项真代码缺口（灯箱滚轮/指针中心缩放、8x 上限与 `Esc` 竞态已修；图库子目录/时间/文件名筛选与异步缩略图管线待续） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 灯箱已通过 | `internal/shell/csv_lightbox_w3_test.go`（`TestLightbox_PointerCenteredZoom8xAndLayerStackEsc`）+ `internal/uikit/kit` + `TestLabGallery|TestScientificCameraLabGallery` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题 × 图库纸面网格 & 灯箱 1x/2.5x/A-B 对比 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 1. 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 1.1 现状已实现 vs 开环缺口逐项审计（基于真实源码）

| 能力域 | 现状已实现（精确源码位置） | 真实缺口 / 半截开环清单 | 严重度 |
|---|---|---|---|
| **灯箱滚轮缩放与指针中心锚定** | `darkroom_lightbox.go:270-322` 已实现 `+/-`/`0` 快捷键、顶栏 `- / 100% / +` 胶囊与双击 `1.0x ↔ 2.0x` | ① **完全缺失鼠标滚轮缩放与触控板捏合缩放！**全文件 705 行无任何 `OnScroll` / Wheel 监听，科研用户在桌面看 WB 条带或荧光图时习惯滚轮放大，目前滚轮完全无反应；② **双击与按钮放大永远只绕图片几何中心缩放**，无法以鼠标指针位置为光学中心放大局部条带；③ **最大缩放上限硬编码 `lightboxMaxZoom = 3.0`**（`L20`），对 4K/12MP 显微镜原图远远不够看清细胞核细节（需支持至少 `8.0x` 或 `1:1` 原始像素）。 | **P0** |
| **灯箱 1x 居中、平移、拖拽关闭与手势冲突** | `darkroom_lightbox.go:365-424` 在 `stage`（`ui.ButtonBase`）上同时挂了 `Draggable`、`OnPointer`（双击）与 `OnClick`（显隐 HUD） | ① **1x 缩放态拖拽轴向未锁定（严重手势冲突）**：`stage.Draggable` 允许在 `1.0x` 时沿 X/Y 任意斜向拖飞整张画布——水平拖拽既不切上一张/下一张，反而把图片拉偏后生硬弹回；② **拖拽结束后极易误触发 `OnClick` 隐藏 HUD**：`stage` 本身是 `ButtonBase`，轻拖未达关闭阈值松手后易同时触发 `OnClick` 把顶栏/底栏闪没；③ **双指/拖动惯性缺失**：`>1.0x` 平移松手时虽有 `MotionLightbox` 弹簧回弹，但缺少触控/鼠标快速甩动（fling）后在边界平滑减速停住的物理惯性；④ **`lb-topbar` 与 `lb-botbar` 遮挡 1x 居中视觉区**：`computeLightboxFittedSize`（`L108`）按 `vh * 0.72` 算高度但居中在全屏 `stage`（未扣除顶栏/底栏不对称高度，且紧凑屏底栏两行展开时会压住图片下缘）。 | **P0** |
| **灯箱 `Esc` 退栈双层注册竞争** | `darkroom_lightbox.go:318` 注册 `ui.Shortcut(0, ui.KeyEscape, closeLightbox)`；同时 `sci_camera_view.go:3961-3985` 又套了一层 `ui.Overlay` 注册 `OverlayShortcut(0, ui.KeyEscape, ...)` | **两处 `Esc` 抢跑竞态**：当底栏「标签抽屉」或「A/B 对比」打开时，`sci_camera_view.go` 试图按 Esc 先收起子抽屉，但 `darkroom_lightbox.go:318` 内部的 `ui.Shortcut(KeyEscape)` 也会触发直接关闭整个灯箱！必须收敛为单一权威 `Esc` 退栈回调。 | **P0** |
| **跨课题聚合与多维筛选** | `sci_camera_view.go:2711-2733, 3002-3063` 已实现原生主题纸面画廊（浅色纸面绝不强加黑背景）、`暗房 | 随手拍` 双桶、一级课题目录横向胶囊筛选、`gallery_store.go:457` 递归扫描 `<Vault>/assets/**` 与 `<project>/<dataDir>/**` | ① **筛选维度严重残缺**：对照 `PRODUCT_AND_UX.md` §2 要求的「按项目 / 子目录 / 时间筛选」，目前**只有一级课题胶囊**，完全缺失**子目录筛选**（如 `Fig1/`、`Fig2/`、`WB/`）、**时间范围筛选**（今日 / 近 7 天 / 本月 / 全部）、**关键词/文件名快筛**与**用途筛选**（样本/标尺/灰卡/平场）；② **漏扫非 `data/` 课题子目录图片与幽灵元数据卡**：`gallery_store.go:643-673` 漏扫直接放在 `<project>/` 或 Vault 根 `data/` 下的图片，且 `L716-751` 把磁盘已删除的孤儿 `gallery_meta.json` 键渲染为空白坏图卡片（具体扫描规范收敛于 `XC-2026-008`）；③ **A/B 对比与单图切图丢失项目筛选上下文**：`sci_camera_view.go:3504` `findStackForPhoto` 扫全量 `g.items`，未限定当前 `projectFilter`；④ **暗房默认屏蔽未分类项目图？**未写入 `gallery_meta.json` 的普通项目 `data/` 图默认进入 `BucketDarkroom`，但无「全部图片」汇总视图导致用户在「暗房」和「随手拍」间切来切去才能找全图片。 | **P0** |
| **大图缩略图解码与反色性能** | `sci_camera_view.go:308-433` 实现内存 LRU 64 张 `imgCache` 与 24 张 `imgInvertCache` | ① **全在 UI 主线程同步解码全尺寸原图！**`cachedThumb`（`L333-338`）在渲染循环内直接 `os.ReadFile` + `ui.DecodeImage` 解码 10MB 4K PNG/TIFF 当缩略图，滚动包含 40 张电镜/荧光图的图库直接卡死掉帧；② `cachedInvertedThumb`（`L392-404`）在 UI 主线程双循环逐像素计算灰度反色并 `png.Encode` 再 `ui.DecodeImage`，对 4000×3000 原图单帧卡顿 `>800ms`；③ `refreshLabGallery`（`L621-628`）在 UI 主线程同步为每张新图算 `ComputeFileDHash`（全图解码）。 | **P0** |
| **图库灯箱右键与跨表面协同** | `sci_camera_view.go:2587` 网格卡片已右键支持「发给 AsterNous 分析」/「定位到文件」/「复制相对路径」/「导出原片」 | ① **灯箱内无右键菜单且无「发给 AsterNous 分析」入口**（看清细节后想直接发给 AI 分析必须先关灯箱回到网格再右键）；② 「叠影参考」按钮在纯桌面无硬件相机设备上仍恒定占据底栏主操作位（点击后打不开相机或进空壳相机页）；③ 网格列数仅硬编码 `4` 列（桌面）或 `3` 列（移动端）（`L2698-2701`），在 `3.2K` 宽屏下 4 张巨大方图浪费视口，在 `960px` 窄分屏下 4 列又偏挤。 | **P1** |

### 1.2 待拍板设计决策（需用户确认）

> 以下 4 项涉及图库心智与灯箱物理手势细节，已给出推荐方案，请用户在评审时拍板：

1. **【决策 D-013-1】图库顶栏的「视图分组」心智：保留「暗房 | 随手拍」，还是升格为「全部 | 暗房（科研原片）| 随手拍」？**
   - **推荐方案（增加「全部」默认入口 + 轻量二行筛选条）**：
     - 顶栏分段切换为 **`全部 | 暗房 | 随手拍`**（默认 `全部` 一眼看到全库所有课题图片，不丢图；需要严谨科研选优/RAW 管理切 `暗房`，日常随手记录切 `随手拍`）；
     - 顶栏下方单行克制筛选条支持：**课题胶囊 →（选中某课题后自动展开）子目录胶囊（如 `Fig1` / `Fig2`）** + 右侧紧凑 **时间筛选下拉**（全部时间 / 今日 / 近 7 天 / 本月）与 **文件名快筛图标**。
   - **备选方案**：维持 `暗房 | 随手拍` 两段，仅补齐课题下的子目录与时间筛选。
2. **【决策 D-013-2】`[x]` 已按推荐落地（W3）· 桌面端灯箱滚轮默认行为：直接滚轮缩放**
   - **已落地**：`internal/uikit/kit/darkroom_lightbox.go` 接通 `stage.OnScroll` / `stage.OnPinch` 与 `ComputeLightboxPointerZoom` / `ClampLightboxPan`（缩放范围 `0.5x–8.0x`，`+0.5/-0.5` 步进、`0`/`1` 复位 `1.0x`），6px 拖拽守卫防 HUD 闪烁（见 `TestLightbox_PointerCenteredZoom8xAndLayerStackEsc`）。
     - 灯箱是独立全屏看图模态（本身无上下文档滚动流），直接滚轮上下滚动即以**鼠标指针所在像素为锚点**平滑指数缩放（`1.0x → 8.0x`，支持触控板捏合与滚轮惯性衰减）；
     - 在 `1.0x` 缩放态下，横向双指滑动（或水平拖拽超过阈值）顺滑切换上一张/下一张图片，绝不与缩放打架。
   - **备选方案**：普通滚轮切上/下一张，`Ctrl/Cmd + 滚轮` 缩放。
3. **【决策 D-013-3】桌面端无物理科研相机时，灯箱底栏「叠影参考」按钮的去留**
   - **推荐方案（能力感知显隐）**：仅在支持原生科研相机（iOS / Android）或检测到可用拍摄会话时显示「叠影参考」；桌面端替换为更有高频价值的静默工具或保持精简（保留「插入当前实验 / 定位到文件 / 导出原片 / 胶图反色 / 标签」，「发给 AsterNous 分析」收进灯箱右键菜单与 `⋯` 菜单，符合铁律 5）。
   - **备选方案**：桌面端保留「叠影参考」但禁用态提示「需移动端相机」。
4. **【决策 D-013-4】灯箱背景色是否跟随全局主题？**
   - **推荐方案（图库网格 100% 跟随全局主题纸面；全屏灯箱默认采用中性无彩色暗室幕布 `tok.DarkroomCanvas`，提供灯箱内一键切换「暗底 / 亮底」以兼容透明背景 PNG 与浅色线条图）**：
     - 严格遵守 `DESIGN_SYSTEM.md` §2（`TabGallery` 纸面网格永不强加黑背景）；
     - 全屏灯箱看荧光/WB 默认深灰中性无彩色幕布（无刺眼纯白眩光），但对于科研论文常用的透明底 PNG 矢量曲线/化学式（黑字透明底在黑幕上看不见），灯箱顶栏提供极轻图标切换「暗幕 / 白纸底」。
   - **备选方案**：灯箱恒定 `tok.DarkroomCanvas` 不提供白纸底切换。

---

## 2. 背景、核心目标与 Non-Goals

### 核心目标
1. **原生纸面跨课题画廊**：自动递归聚合全库资产与各项目自定义 `data/`（含 `Fig1/`、`Fig2/` 等任意嵌套目录，扫描与存储规则见 [XC-2026-008](XC-2026-008-asset-path-and-media-archive.md)），100% 继承当前主题原生纸面质感，支持课题 + 子目录 + 时间 + 文件名多维瞬筛与自适应响应式网格列数。
2. **异步非阻塞图像管线**：缩略图下采样（最大边 `360px` 磁盘/内存二级缓存）、`dHash` 近重复检测与 WB 胶图反色全部移至后台 Worker 协程完成并经 `c.Post` 刷新，**图库含 1,000 张 4K 原图滚动恒定 60fps**。
3. **光学仪器级灯箱交互**：精准 `1.0x` 居中、鼠标指针中心滚轮平滑缩放（`1.0x..8.0x` + 惯性）、`>1.0x` 二维自由平移与边界柔和回弹、`1.0x` 方向锁手势仲裁（垂直下拉阻尼关闭 vs 水平滑切上/下一张，零误触单击 HUD）、无损 A/B 连拍对比与 `Esc` 单链退栈。

### 明确不做（Non-Goals）
- 不做破坏性图像裁剪/滤镜修改原文件（一切反色/对比度预览均严格非破坏性，绝不改写磁盘原图字节，守卫科研图像诚信）。
- 不在用户目录散落 `.asterphoto.json` sidecar（全部元数据集中存 `.asterlab/gallery_meta.json`，见 `XC-2026-008`）。
- 不在图库网格或灯箱明面顶栏堆砌 AI 按钮墙（「发给 AsterNous 分析」统一收敛于右键上下文菜单，见 `XC-2026-009`）。

---

## 3. 外环：面包板业务流（6 步闭环）

| 闭环阶段 | 触点 / 界面位置（Places & Affordances） | 契约行为与连接（Connections） |
|---|---|---|
| **1. 入口触点与互斥** | ① 左轨「科研图库」→ 独立单例 `TabGallery`；② 文件树点击任意图片直接打开灯箱；③ 文档 `figure@1` / `image_compare` 点「+ 图片」→ 模态选图模式（`pickerMode`）；④ 移动端科研相机缩略图入口 | 打开灯箱时锁定下层图库滚动与快捷键；打开右键菜单时暂停灯箱画布拖拽；`TabGallery` 始终保持全局单例不重复开 Tab |
| **2. 前置防呆** | 损坏/空字节图片或权限受限文件展示中性占位图标 + 清晰中文原因，不崩溃；连拍清理废片仅删已标记 `rejected` 帧且永不删除当前最佳封面；批量导出前校验目标文件存在 | 严禁把外部已删的孤儿元数据渲染成空卡片；选图模式隐藏无关的批量导出与删除入口 |
| **3. 过程反馈** | 缩略图加载期展示中性骨架（`tok.Elevated`）平滑淡入；`>300ms` 批量原片导出走 `MorphActionButton`（`导出中…` → `已导出`）；胶图反色在后台计算时显示轻柔徽标提示不冻帧 | 灯箱 1x 下拉过程随位移连续降低遮罩透明度（`1.0 → 0.30`）与图片微缩（`1.0 → 0.88`），过阈值自动完成退场动画 |
| **4. 终态收敛** | ① 选图模式点选 → 回写相对路径至当前 `.md` 组件并登记 `RefDoc`；② 标注用途（样本/灰卡/平场/标尺）或升入暗房/排除废片 → 原子写入 `.asterlab/gallery_meta.json`；③ 灯箱关闭 → 彻底归零 `Zoom/PanOffset/DragOffset/ChromeHidden` | 任何灯箱退出方式（点 `×` / 按 `Esc` / 1x 下拉关闭）均确保下次打开以干净 `1.0x` 居中态呈现，零残留偏移 |
| **5. ERP 可恢复错误** | 原图解码失败（如损坏 TIFF / 不支持格式）/ 导出磁盘满 / 元数据写入失败 | 灯箱内显示单行说明 +「用系统软件打开」/「在资源管理器中显示」兜底按钮；元数据保存失败右上角单行轻提示并自动回滚内存态 |
| **6. 跨表面同步** | 图库 ↔ 文件树 (`FS-2026-012`) ↔ 文档内嵌图 (`FS-2026-005D`) ↔ AsterNous (`XC-2026-009`) | 外部向 `<project>/data/Fig2/` 拷入新显微镜图 → `VaultWatcher` 触发 `g.dirty = true` 后台增量刷新；文件树重命名/移动图片 → `MoveGalleryMeta` 无损保住标注与连拍选优记录 |

---

## 4. 中环：前端八维完备契约与灯箱物理状态机

### 4.1 灯箱手势仲裁与物理状态机（根治拖拽/点击/缩放/切图冲突）

```text
                        ┌────────────────────────────────────┐
                        │           Idle (Zoom = 1.0x)       │
                        │   图片在安全可视区精确光学居中      │
                        └─────────┬──────────────┬───────────┘
                                  │              │
             指针位移 < 6px 且     │              │ 指针位移 ≥ 6px（首向锁定 LockAxis）
             无双击 (220ms 窗口)   │              ├──────────────────────┐
                  │               │              │                      │
                  ▼               │   |dy| > |dx| 且 dy > 0     |dx| >= |dy| 且有上/下张
          ToggleHUDChrome         │              ▼                      ▼
                                  │     DismissDragging          SwipeNavigating
             双击 / 滚轮 / +/-    │   仅随 Y 下拉+缩比+淡幕    仅沿 X 随指带入相邻帧
                  │               │   松手 >= 阈值 → Close     松手 >= 22%vw 或速甩 → 切帧
                  ▼               │   否则弹簧归位 (0,0)        否则弹簧归位 (0,0)
        ┌─────────────────────────┴──────────────────────────────┐
        │                 Zoomed (1.0x < Zoom <= 8.0x)           │
        │  • 滚轮/捏合：以指针坐标 (px,py) 为光学中心指数缩放     │
        │  • 单指/左键拖：2D 自由平移 + 松手速度惯性 + 边缘钳制   │
        │  • 双击 / 按 0：平滑动画回 1.0x 居中并归零 PanOffset    │
        │  • 严禁触发下拉关闭或左右滑切图                         │
        └────────────────────────────────────────────────────────┘
```

#### 核心数学不变量（强制实现与单测断言）
1. **1x 安全可视区光学居中**：
   - 令可用舞台高 `stageAvailH = vh - topBarH - botBarH - safeTop - safeBottom`（当 HUD 隐藏时扩展至 `vh - safeTop - safeBottom`），`fitW, fitH` 按 `Contain` 适配 `(vw - padH*2, stageAvailH)`，图片中心严格对齐可视区中心，绝不被顶/底栏压住！
2. **指针中心滚轮缩放公式（Anchor-Preserving Zoom）**：
   - 设窗口中心为 $C=(v_w/2, v_h/2)$，鼠标点相对中心偏移 $p = (x-C_x, y-C_y)$，当前缩放 $z_0$ 与平移 $P_0$，新缩放 $z_1 = \text{clamp}(z_0 \cdot e^{\Delta_{\text{wheel}} \cdot k}, 1.0, 8.0)$：
     $$P_1 = \text{clampPan}\!\left(p - \frac{z_1}{z_0}(p - P_0),\; z_1\right)$$
   - 保证滚轮放大/缩小时鼠标尖端指向的细胞或 WB 条带在屏幕上**像素级纹丝不动**。
3. **滚轮与平移惯性（Inertia）**：
   - 鼠标滚轮离散步进（每格约 `×1.18`）采用 `85ms` 无过冲 `EaseOut` 平滑插值；触控板连续微滚轮直接低通滤波跟手；
   - `>1.0x` 拖拽松手采集最近 `60ms` 瞬时速度 $(v_x, v_y)$，若 $\|v\| > 120\text{ px/s}$ 施加指数阻尼滑行（摩擦系数 $\tau \approx 180\text{ms}$）并在边界平滑钳制。
4. **零误触点击仲裁**：
   - 只要该次指针按下后累计位移 `>= 6px`（进入 `DismissDragging` / `SwipeNavigating` / `Panning`），`PointerRelease` 时**强制置位 `suppressNextClick = true`**，绝对禁止拖完松手误触发 `OnClick` 闪烁隐藏 HUD！
5. **单一权威 `Esc` 退栈链**：
   - `DarkroomLightboxProps` 新增 `OnEscape func() bool`（返回 `true` 表示宿主已消费，如先收起标签抽屉或退出 A/B 对比；返回 `false` 才由灯箱执行 `closeLightbox()`），彻底删除 `sci_camera_view.go:3961-3985` 的重复 `OverlayShortcut` 竞争层。

### 4.2 异步缩略图与元数据管线接口契约

```go
type ThumbRequest struct {
    AbsPath   string
    ModTimeNS int64
    SizeBytes int64
    MaxEdge   int  // 网格缩略图 = 360px；灯箱原图 = 0（原尺寸，同样后台解码）
    InvertLUT bool // 胶图反色在后台 Worker 协程生成，禁止主线程逐像素循环
}

// GalleryImagePipeline 管理有界并发 Worker（min(4, NumCPU)）与带版本号取消机制：
// 切课题/快滚离开视口时取消未开始的旧解码任务，完成后经 c.Post 局部刷新单卡片。
type GalleryImagePipeline interface {
    RequestThumb(req ThumbRequest, onReady func(ui.ImageSource)) (cached ui.ImageSource, hit bool)
    RequestDimensions(absPath string, onReady func(w, h int)) (w, h int, hit bool)
    InvalidatePath(absPath string)
    Close()
}
```

### 4.3 八维剩余维度核查

- **① `5+N` 有限状态机**：`Ideal(网格)` / `EmptyVault(暂无图片+导入)` / `EmptyFilter(当前筛选无图+一键清除筛选)` / `Loading(骨架网格)` / `ImageDecodeError(占位图标+系统打开)` / `PickerMode(选图态)` / `Lightbox(1x/Zoomed/ABCompare/RoleDrawer)`。
- **② 键盘与焦点**：灯箱支持 `←/→` 切图、`Space` 连拍设为最佳、`+`/`=`/`-`/`0` 缩放与复位、`I` 切换胶图反色、`B` 切换暗/亮幕布、`Esc` 逐层退栈；退出灯箱后焦点归位至原图库卡片。
- **③ 防御式 4 视口 × 4 主题布局**：
  - 网格列数改为基于真实容器宽 `bw` 动态计算：`cols = clamp(floor((bw + gap) / 210), 2, 7)`（`3.2K` 约 6–7 列、`1440` 4–5 列、`960` 3–4 列、`402` 3 列紧致网格）；
  - 4 套主题下 `TabGallery` 主画布严格用 `tok.Canvas`/`tok.Surface`/`tok.BorderSubtle`（绝不强加黑背景）；仅在全屏灯箱默认启用无彩色 `tok.DarkroomCanvas`（并可选切白纸底）；
  - 移动端灯箱顶部/底部安全区单次读取 `c.SafeArea()`，底栏工具与操作自动折行不裁切，支持双指捏合缩放 + 1x 下拉关闭 + 左右滑切图。
- **④ 错误恢复与 Undo**：标注用途、升入暗房/退回随手拍、排除废片均支持 5s 右上角轻提示 `[撤销]` 无损还原 `.asterlab/gallery_meta.json`。
- **⑤ 文案与权威词汇红线**：零工程枚举（`darkroom`/`booth`/`wb_ref` 统一译为「暗房 / 随手拍 / 灰卡」），文件名过长用 `kit.MiddleTruncate` 保留后缀，像素尺寸与倍率统一 `tnum`。
- **⑥ 单真源与生命周期**：关闭 `TabGallery` 或切库时清理缩略图队列并释放大于配额的 GPU 纹理（内存上限 128 张缩略图 + 4 张全尺寸原图 LRU）。
- **⑦ 横向兄弟组件清扫**：

| 兄弟表面 / 文件 | 共用模式 | 清扫对齐点 |
|---|---|---|
| `internal/shell/asternous.go` (`OpenNousMediaLightbox`) | 点击文件树/对话图片弹出的媒体灯箱 | 必须与图库共用同一套升级后的 `kit.DarkroomLightbox`（滚轮缩放/1x 方向锁/不误触），消灭两套不一致看图体验 |
| `internal/asterdoc/embed_card.go` + `widget_figure.go` | 正文点击图片放大预览 | 点击正文图片直达同一 `DarkroomLightbox` 实例 |
| `internal/uikit/kit/contact_sheet.go` | 缩略图卡片比例与圆角 | 统一使用 `tok.ControlRadius` + `1px tok.BorderSubtle` + 原生纸面底色 |

- **⑧ 六轴组合交叉矩阵**：

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 导入/外部新增路径** | 通过图库「+ 导入」、拖拽或外部工具拷入 `<project>/data/Fig2/`，后台增量生成缩略图并即时显示于对应课题与子目录筛选下 | `TestGallery_ExternalAddNestedDataHotAppears` |
| **× 1x 拖拽方向锁 vs 点击 vs 双击** | `1.0x` 下垂直下拉仅触发关闭阻尼、水平滑仅切相邻图、拖完松手 0 次误触发隐藏 HUD、双击精准 `1x ↔ 2x` 且无多余单击闪烁 | `TestLightbox_1xAxisLockAndNoClickLeak` |
| **× 滚轮缩放锚点 × >1x 平移惯性** | 在图片右上象限滚轮放大 `1x → 4x`，该点屏幕坐标误差 `< 1px`；放大后拖拽平移不误触下拉关闭，松手惯性平滑停在边界内 | `TestLightbox_WheelAnchorZoomAndPanInertia` |
| **× `Esc` 退栈与子抽屉嵌套** | 打开灯箱 → 开标签抽屉 → 按第 1 次 `Esc` 仅关抽屉、第 2 次 `Esc` 才关灯箱，0 次双响直退 | `TestLightbox_SingleEscStackOrder` |
| **× 主题切换与透明底 PNG** | 4 套主题下 `TabGallery` 始终保持原生纸面；灯箱切换暗幕/白纸底即时生效无残留 | `TestGallery_ThemePaperConsistencyAndBackdropToggle` |
| **× 4 视口极端宽度与千图压力** | `3.2K / 1440 / 960 / 402` 动态 3–7 列无挤爆；500 张 4K 图加载主线程单帧耗时 `< 12ms` | `TestGallery_AsyncThumbPerfAnd4Viewports` |

---

### 4.4 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

1. **引用公理清单**：`SCI-001.1` / `SCI-001.2`（显式倍率 `1.0x–8.0x`、像素尺寸与标尺 `px/µm` 精确映射）、`SCI-004.1`（原图像素绝对非破坏性、反色/对比度仅为只读预览层）、`SCI-005.2`（纸面画廊冷静克制、零内部元数据泄漏）、`SCI-005.3`（受封存引用的原片禁静默删除）。
2. **内核 ↔ UI 字段映射矩阵**：

| 内核字段 / 结构 | 来源 | UI 状态 | 约束 |
|---|---|---|---|
| `AbsPath` / `PixelW × PixelH` / `SizeBytes` | `gallery_store.go` | 主面板露出（`tnum`） | 异步后台解码，严禁主线程同步解 4K 原图 |
| `Zoom`（`0.5x–8.0x`）/ `PanOffset` | `DarkroomLightbox` | 主面板露出（顶栏百分比） | 指针中心锚定误差 `< 1px`；退框即归零 |
| `InvertLUT`（WB 胶图反色） | `GalleryImagePipeline` | 主面板露出（按需切换） | 严格非破坏预览，**0 字节改写磁盘原图** |
| `Role`（样本 / 灰卡 / 平场 / 标尺） | `gallery_meta.json` | 折叠进阶（标签抽屉） | 汉化展示，不暴露 `wb_ref` / `booth` 枚举词 |
| `dHash` / 内部 sidecar 键 | `scicamera` | **明确不暴露** | 仅用于内部近重复叠栈归组 |

3. **默认模式与台面心智声明**：图库主画布默认跟随当前主题原生纸面（`全部 | 暗房 | 随手拍`），绝不强加黑底；灯箱默认采用中性无彩色暗幕以利荧光/WB 观察，并提供一键切白纸底以兼容透明底 PNG 矢量曲线。
4. **单位、仪器修约精度与零静默覆写表**：

| 字段 | 单位 / 控件 | 显示修约规则 | 输入 `0` / 空值 / 极值行为 |
|---|---|---|---|
| 缩放倍率 | `%` 或 `×`（`tnum`） | `100%`–`800%`（整数百分比） | 夹紧 `[0.5x, 8.0x]`；`0` 键复位 `1.0x` 居中 |
| 图像尺寸 | `px`（`tnum`） | 原像素整数（如 `4096 × 3072 px`） | 解码失败显示中性占位 + 系统打开兜底 |
| 标尺 / 反色 | 布尔开关 | 按真实 `Contain` 矩形叠加 | 原文件字节 100% 只读不变 |

5. **真实湿实验台面演练（Bench Walkthrough）**：打开 4K WB 胶图 → 鼠标悬停目标条带处滚轮放大至 `400%`（条带像素停留在指针下误差 `< 1px`）→ 按 `I` 切换反色检查弱带（磁盘原图 SHA-256 不变）→ 右键「发给 AsterNous 分析」自动先收起灯箱再交接 `vault://` 芯片。

---

## 5. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 单测与竞态**：`go test -race ./internal/uikit/kit ./internal/scicamera . -run "TestLightbox_|TestGallery_|TestDarkroom"` 全绿。
- [ ] **L1 静态与性能**：`check_ui_hygiene.py`（0 违规）、`check_mygo_vet.py`（0 违规）、`MYGO_CHECK_DAMAGE=1` 全绿、500 图滚动压测 0 主线程解码阻塞。
- [ ] **L2 实机像素审验**：4 视口 × 4 主题下图库纸面网格（含子目录胶囊）+ 灯箱 `1.0x` 居中 / `3.5x` 局部细节 / 透明底白幕切换 / A-B 对比 `@2x` 审验。

---

## 6. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | ① 灯箱完全无滚轮/指针中心缩放且上限仅 3x；② 1x 拖拽无轴向锁且易误触单击藏 HUD；③ `Esc` 双处注册抢跑；④ 图库缺子目录/时间/文件名筛选；⑤ 主线程同步解码全尺寸图与反色卡帧 | `darkroom_lightbox.go:20,318,373`、`sci_camera_view.go:308,392,2698,3966`、`gallery_store.go:643,716` | 统一对齐 `OpenNousMediaLightbox` 与正文图片灯箱；资产扫描收敛至 `XC-2026-008` | 待落 `TestLightbox_*` / `TestGallery_*` | 立项本活 RFC `FE-2026-013` |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 Lightbox 8.0x 指针缩放与 `LayerStack` `Esc` 落地**：`internal/uikit/kit/darkroom_lightbox.go` 升至 `0.5x–8.0x`、`ComputeLightboxPointerZoom`/`ClampLightboxPan`、`OnScroll`/`OnPinch`、6px 拖点防抖与 `OnContextMenu` 发给 AsterNous；`internal/shell/lightbox_layer.go` 注册 `TierLightbox` 取代 `lab-gallery-lb-esc-guard` | — | `darkroom_lightbox.go` / `lightbox_layer.go` / `sci_camera_view.go` | `TestLightbox_PointerCenteredZoom8xAndLayerStackEsc`、`TestLabGallery`/`TestScientificCameraLabGallery` | `D-013-2` 标 `[x]`；状态升为 `Partially Implemented (W3 Lightbox 8x Pointer Zoom & LayerStack L1 Verified) · M2 Pending` |
