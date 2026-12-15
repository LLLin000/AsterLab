# AsterLab 双轨并行研发规范（Track A · 科学产品 × Track B · Scientific ACI）

- **状态**：当前规范（Wave 2 定量科学基线之后启用）
- **基线提交（Wave 2 稳定点）**：
  - `AsterCore`：`f749fad6e5312d2fb9c4c0a9e764a3e726771013`（`main`）
  - `AsterLab`：`feat/asternous-integration`（自 `f6f9efc2` 起步，含本规范文档）
  - `AsterNous`：`b151de88a3d9e58bec22003167c9684cb8b017d7`（`main`）
  - `AsterUI`：`1876b44685bbf47e1c034531a216255c9fa47816`（`main`）

---

## 1. 为什么必须采用双轨并行 + 全套 4 仓隔离

Wave 1–2（10/34 组件）已建立足够稳定的科学内核、AsterML 持久化、`ScientificRun` 执行台账和原生组件体系。当前存在两个互不阻塞、也不应互相等待的核心问题：

| 维度 | Track A：科学产品主线 (`Scientific Product`) | Track B：AI 接口与评测主线 (`Scientific ACI`) |
|---|---|---|
| 核心问题 | 科研软件还需要哪些专业科学能力？（Wave 3–6） | 模型（含 Qwen 35B）怎样近原生、低摩擦地使用已有能力？ |
| 主要开发仓库 | `AsterCore`、`AsterCore/vizui`、`AsterLab` | `AsterNous`、`AsterLab/internal/nousadapter` |
| 起步科学基线 | Wave 2（进入 Wave 3 组织与成像） | Wave 2（10 项已实现科学组件，不等待 Wave 3） |
| 首次交付目标 | 完整组织切片 & 免疫荧光工作流（LLM-OFF） | B0 基线 + B1–B2 高层 ACI 接入 Wave 1–2 与 Qwen 35B 评测 |

### Go `replace` 隔离铁律

`AsterLab/prototypes/mygo-run/go.mod` 通过**相对路径**引用本地其他三仓：

```go
replace (
	github.com/LLLin000/AsterCore => ../../../AsterCore
	github.com/LLLin000/AsterCore/vizui => ../../../AsterCore/vizui
	github.com/LLLin000/AsterNous => ../../../AsterNous
	github.com/LLLin000/AsterNous/ui => ../../../AsterNous/ui
	github.com/LLLin000/AsterUI => ../../../AsterUI
)
```

若仅创建两个 `AsterLab` worktree 而共用同一个上层 `AsterCore` / `AsterNous` 目录，两个 Session 仍会彼此污染编译与测试结果。因此，**每个研发轨道必须拥有各自完整的四仓目录树**：

```text
D:/L/AI/AsterLab/                        ← 主仓库原检出与集成分支维护区（不直接并发改业务代码）
│   ├── AsterCore       [main]
│   ├── AsterLab        [feat/asternous-integration]
│   ├── AsterNous       [main]
│   └── AsterUI         [main]
│
D:/L/AI/AsterLab-Workspaces/
├── product/                             ← Track A 专用隔离工作区（Session A 唯一工作根目录）
│   ├── AsterCore       [feat/wave3-histology]
│   ├── AsterLab        [feat/wave3-histology]
│   ├── AsterNous       [detached @ b151de88，只读]
│   └── AsterUI         [detached @ 1876b446，只读]
│
├── aci/                                 ← Track B 专用隔离工作区（Session B 唯一工作根目录）
│   ├── AsterCore       [detached @ f749fad6，只读]
│   ├── AsterLab        [feat/scientific-aci]
│   ├── AsterNous       [feat/scientific-aci]
│   └── AsterUI         [detached @ 1876b446，只读]
│
└── integration/                         ← 集成验收与回归对比沙盒（默认 detached 对齐集成分支）
    ├── AsterCore       [detached @ main / 集成基线]
    ├── AsterLab        [detached @ feat/asternous-integration]
    ├── AsterNous       [detached @ main / 集成基线]
    └── AsterUI         [detached @ 1876b446]
```

> **强制规则**：
> 1. 每次开工前与提交报告前，必须在当前工作区运行 [`scripts/verify_workspace_isolation.ps1`](../../scripts/verify_workspace_isolation.ps1)（自动检查四仓分支/SHA 及 `go list -m -json all` 的所有本地 `Replace.Dir` 是否全部落在当前 Workspace 内）。
> 2. **禁止只在报告里写单一 `AsterLab` SHA**——必须同时记录实际参与编译的四仓 `HEAD` SHA。
> 3. **禁止在 `AsterCore` 创建长期双分支**：`AsterCore` 仅 Track A 持有 `feat/wave3-histology`，Track B 只读消费 `f749fad6`（若确需 Core 新公共接口，单独提交最小变更说明给 Track A 协调合入，绝不在 ACI 分支建设第二套科学模型）。

---

## 2. 分支、文件所有权与冲突预防

| 仓库 | 基线 / 集成分支 | Track A (`product/`) | Track B (`aci/`) |
|---|---|---|---|
| `AsterCore` | `main` (`f749fad6`) | `feat/wave3-histology` | **只读固定**（`detached`） |
| `AsterLab` | `feat/asternous-integration` | `feat/wave3-histology` | `feat/scientific-aci` |
| `AsterNous` | `main` (`b151de88`) | **只读固定**（`detached`） | `feat/scientific-aci` |
| `AsterUI` | `main` (`1876b446`) | **只读固定**（`detached`） | **只读固定**（`detached`） |

### 文件与包边界矩阵

| 区域 | Track A 职责 | Track B 职责 |
|---|---|---|
| `AsterCore/scimath`、`analysis`、`asterdoc`、`schedule`、`asterviz` | **主负责**（演进与维护） | **只读复用** |
| `AsterCore/vizui` | **主负责**（新科学组件渲染） | **复用**（B4 Chat 共享组件渲染） |
| `AsterLab/prototypes/mygo-run/internal/asterdoc`（及 UI/Run/Vault/Attachment） | **主负责** | **禁止建设平行科学/文档实现** |
| `AsterLab/prototypes/mygo-run/internal/astercmd` | **共同契约 · Track A 协调合并** | **可提出接口/命令字段需求** |
| `AsterLab/prototypes/mygo-run/internal/nousadapter` | **原则上不修改** | **主负责** |
| `AsterNous/pkg/...` & `AsterNous/ui/...` | **不修改** | **主负责** |
| `AsterLab/prototypes/mygo-run/internal/nlengine` | 保留现有行为 | 增加可选工具/对象/范例检索接口（禁硬路由） |
| 应用装配入口 / 注册表（如 `main.go`、`ui` 组装） | 最小必要接线 + 小提交 | 最小必要接线 + 小提交（合入前独立审阅） |

---

## 3. 最小能力注册契约（供 Track A 声明、Track B 发现）

不提前建设复杂代码生成框架或庞大跨库协议；Track A 每交付一项科学组件时，附带如下最小能力元数据，供 Track B 在 ACI 工具目录与可选语义检索中自动发现与引用：

```yaml
id: sample.assay_mapping
component: SC-09
version: 1
description: Allocate samples to assay targets.
operations:
  - inspect
  - create
  - update
schema_ref: allocation_matrix
supports:
  - design
  - reading
  - run
search_terms:
  - sample allocation
  - assay mapping
  - 样本分配
  - 检测矩阵
```

- `schema_ref` **必须指向真实存在的权威科学模块/命令契约**（不得写虚构 schema 名）；
- 支持范围 `supports` 真实反映当前已在 `design` / `reading` / `run` 闭环的能力，不预先承诺未落地阶段。

---

## 4. 双轨交付状态（Product Ready vs AI Ready）与合并节奏

| 阶段 | Track A (`product/`) | Track B (`aci/`) |
|---|---|---|
| Stage 1 | `SC-09` 样本-检测矩阵与样本关系审计 | `B0` 固定 Wave 2 基线、旧 Harness 遥测与 Qwen 35B 初测 |
| Stage 2 | `SC-04` 玻片编辑器与 `SC-11` 操作级配液联动 | `B1` 高层科学工具 Adapter（基于现有 `nousadapter`/`astercmd`） |
| Stage 3 | `SC-21` 比例区间时间线与 `Run` 实际时间记录 | `B2` Observation / Feedback 闭环与 12 项 Qwen ACI 对照测 |
| Stage 4 | `SC-32` 多条件图像对照与 `> 2 MiB` 附件哈希存储 | `B3` 可选 `NL-Router` Top-K 工具/对象检索与范例推荐 |
| Stage 5 | Wave 3 四组件主程序完整集成 | `B4` Chat 复用 `vizui` 科学组件（试算与正式文档隔离） |
| Stage 6 | 完整组织切片 IF 工作流 LLM-OFF 验收 | `B5` 4 组对照（12 项筛查 → 40 项多模型基准）与集成回归 |

- **合并顺序独立**：哪一条轨道先通过自身门禁并完成交付，即可先申请合入 `feat/asternous-integration`（同步合入对应的 `AsterCore` / `AsterNous` 主线提交），另一条随后基于集成分支更新基线并跑通 **Integration Gate（G4）**，双方不互相等待。

---

## 5. 两份独立任务书

- **Session A**：[`track-a-wave3-histology-brief.md`](./track-a-wave3-histology-brief.md)
- **Session B**：[`track-b-scientific-aci-brief.md`](./track-b-scientific-aci-brief.md)
