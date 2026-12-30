# [XC-2026-013] 最小完备 Agent Schema 与后端自动接管统一协议（`AsterCore/asterdoc` + `AsterNous`）

- **状态**：`Implemented · L1 Verified`（已按拍板落地 Layer 1 `AsterCore/asterdoc@3d40268` + Layer 2 `AsterNous@a6b873a` + `AsterLab` `GenericModuleEditor` 聚焦收口并合入 `main`，全 3 仓 `-race` 全绿）
- **模板类型**：横切架构与 Agent 契约协议（`XC-RFC` · 遵循 `home/standards/AGENT-ERGONOMICS-CORE.md` `AGT-001`–`AGT-005`）
- **归属模块**：
  - `AsterCore/asterdoc/{spec.go, readiness.go, mastermix.go, wave6_calculators.go, aliquot_transfer.go, calc_eval.go}`（Layer 1：极简声明式 YAML 归一、默认样板注入、单真源冲突仲裁与 `stock_unit` 往返修复）
  - `AsterNous/pkg/runtime/{tools_unified.go, help_cards.go}` + `AsterNous/pkg/aci/unified_bridge.go`（Layer 2：`compute` 强类型极简工具扩展与 `help_cards` 极简模板对齐）
  - `AsterLab/prototypes/mygo-run/internal/{asterdoc, nousadapter}`（宿主适配与契约回归测试同步）
- **关联横切与业务 RFC**：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（8 类计算与配液科学组件族，前端已完成 `SCI-005.4`/`SCI-005.5` 极简化并过 Windows 实机验收） · [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md)（AsterNous 科学智能体界面与工具面集成）
- **引用跨项目宪法**：[`home/standards/AGENT-ERGONOMICS-CORE.md`](file:///D:/L/AI/home/standards/AGENT-ERGONOMICS-CORE.md)（`AGT-001`–`AGT-005`） · [`home/standards/SCIENTIFIC-RIGOR-CORE.md`](file:///D:/L/AI/home/standards/SCIENTIFIC-RIGOR-CORE.md)（`SCI-001`–`SCI-005`）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "7 类内置 data_table schema_id 已全覆盖（AsterCore@f0fe86e 新增 allocation/factorial/randomization/group_compare/multilayer_stack + fail-closed 校验），协同 AsterNous@a6b873a 通过全量 -race 验证。"
rings:
  outer: done
  middle: done
  l1: done
  l2: na
rigor:
  six_dim: done
  domain: done
open_gaps: 0
ceo_decisions: []
verified_commit: "f0fe86e"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 极简 Agent 契约与向后兼容** | `[x]` 已落地 | Layer 1（`AsterCore/asterdoc@3d40268`）与 Layer 2（`AsterNous@a6b873a`）全部实现并合入 `main`；`D-XC13-1/2/3` 按推荐拍板并落地 | 2026-12-30 |
| **中环 · 真源码审计与 6 维/AGT 审查** | `[x]` 已完备 | `G-XC13-1..5` 全清零；额外拦截 `SCI-002.5` 隐式 `rotor_name` 猜半径安全隐患与 `GenericModuleEditor` 无关字段膨胀 | 2026-12-30 |
| **内环 · L1 自动化测试与回归矩阵** | `[x]` 全绿 | `AsterCore`: `asterdoc` / `scimath` / `vizui` `-race` PASS；`AsterNous`: `pkg/aci` / `pkg/runtime` `-race` PASS（L0 ≤ 1600B/450t，`help://cards` ≤ 3500B）；`AsterLab`: `internal/asterdoc`（31.1s）+ `internal/nousadapter`（15.0s）`-race` PASS + `check_ui_hygiene.py` 0 violations | 2026-12-30 |
| **内环 · L2 物理上限** | `N/A`（纯契约与解析） | `vizui` 渲染层零变动；`GenericModuleEditor` 聚焦回归已由 `TestGenericEditorRendersCalculatorFieldsAndSave` 锁定 | 2026-12-30 |

---

## 1. 拆分触发依据、真源码缺口审计 & 待拍板决策

### 1.1 拆分触发依据（符合 `WORKFLOW-CORE.md` §3）
1. **跨 ≥2 个产品域/仓库共享机制**：同一套声明式块契约同时被 `AsterCore/asterdoc`（校验/解析/求值）、`AsterLab`（编辑器与 `nousadapter`）和 `AsterNous`（`compute` 工具与 `help_cards`）共同消费。
2. **明确新立跨项目永久原则**：落实 [`AGENT-ERGONOMICS-CORE.md`](file:///D:/L/AI/home/standards/AGENT-ERGONOMICS-CORE.md)「凡后端代码能接管的，绝不让 Agent 手填」。
3. **存在静默数据覆盖与往返丢字段风险**：现有双轨字段优先级与 `stock_unit` 漏序列化已超出单组件 UI 范围，需独立仲裁契约统一收口。

### 1.2 现状真源码缺口审计（精确到 `file.go:line`）

| 编号 | 严重度 | 源码位置 | 现状与真实风险 | 违背公理 |
|---|---|---|---|---|
| **G-XC13-1** | **P0** | `AsterCore/asterdoc/mastermix.go:90-115, 255-266` · `spec.go:499-520` | **Master Mix 双轨字段打架 + 组分样板过重**：顶层 `sample_count`/`volume_per_unit`/`excess_ratio` 与 `inputs.reaction_count`/`reaction_vol_ul`/`overage_pct` 并存；解析时 `inputs.*` 静默覆盖顶层，Agent 若只改顶层 `sample_count` 会被静默吞掉。单组分需填 10+ 字段（`id`/`step_order`/`comp_mode`/`stock_unit`/`final_unit`/`conc_unit` 等）。 | `AGT-001` / `AGT-002` / `AGT-003` |
| **G-XC13-2** | **P0** | `AsterCore/asterdoc/wave6_calculators.go:45-78, 142-186` · `spec.go:609-625` | **离心 & 摩尔配液套壳 `mode: formula` + 混存推算输出**：离心被迫默写 `mode: formula`、`formula: "0.00001118 * (r_mm / 10) * rpm * rpm"`、`result_unit: "1"` 与 `inputs.calc_preset: centrifuge`，并在 `inputs` 内混存 `rpm`+`rcf`；摩尔配液同样套壳 `formula` 并混存 `conc_mm`/`mass_mg`/`percent_wv`/`conc_mg_ml`，Agent 改一个输入易与残留推导值自相矛盾。 | `AGT-001` / `AGT-002` |
| **G-XC13-3** | **P0** | `AsterCore/asterdoc/spec.go:426-430` · `readiness.go:164` · `wave6_calculators.go:298-334` · `aliquot_transfer.go:263-310` | **固定 `columns:` 样板强制手写 + 分装三处重复**：`reagent_budget` 与 `aliquot_transfer` 若漏写 6–9 行固定 `columns:` 立即报错并触发 `待语法闭合`（本轮 Windows 实机验收脚本亦实际踩坑）；且 `aliquot_transfer` 每行重复落盘 `dest_ids`、`dest_count`、`dest_ids_text`。 | `AGT-001` / `AGT-003` |
| **G-XC13-4** | **P1** | `AsterCore/asterdoc/wave6_calculators.go:277, 315, 336` | **`ReagentBudget` 漏持久化 `stock_unit`**：`EvaluateReagentBudget` 已实现跨单位换算读取 `it.StockUnit`，但 `ToBlockMap` 与 `ParseReagentBudget` 均未读写 `stock_unit`，导致跨单位库存（如需求 `mL` / 库存 `L`）在保存重载后丢失单位。 | `SCI-001.3` / `AGT-004` |
| **G-XC13-5** | **P1** | `AsterNous/pkg/runtime/tools_unified.go:235-330` · `help_cards.go:35-125` · `AsterNous/pkg/aci/unified_bridge.go` | **`AsterNous` `compute` 与 `help_cards` 覆盖不全**：`compute` 目前仅原生覆盖 `serial_dilution`、`calculate_seeding`、`prepare_solution`（及 `plate`/`standard_curve`/`analyze_readout`），`centrifuge`/`group_mastermix`/`reagent_budget`/`aliquot_transfer` 仍缺强类型极简入参入口与极简 `help_cards` 模板。 | `AGT-005` |

---

## 2. 外环 · 业务闭环（Layer 1 `AsterCore/asterdoc` + Layer 2 `AsterNous`）

### 2.1 八类计算与配液块的「最小完备 Agent Schema」对照

| 块类型 | 极简 YAML 范例（Agent 只需写这些） | 后端自动接管与补齐 |
|---|---|---|
| **离心 `centrifuge`** | `mode: centrifuge`, `rcf: 12000`, `rotor: f45`（或 `r_mm: 85`）, 可选 `temp_c`/`duration_min` | 免写 `formula` / `result_unit` / `calc_preset`；由填 `rcf` 还是 `rpm` 自动推断 `conv_mode`；按预设键补 `r_mm`、`max_rotor_rpm`、`max_rotor_rcf`；另侧物理量动态计算 |
| **摩尔配液 `molarity`** | `mode: molarity`, `solute: NaCl`（或 `mw: 58.44`）, `vol_ml: 500`, `conc_mm: 150`（四选一） | 免写 `formula` / `result_unit` / `calc_preset`；按预设补 `mw`/默认密度；按所填非空字段自动推断 `conv_mode`；其余 3 种浓度/质量量动态计算 |
| **Master Mix `group_mastermix`** | `reaction_count: 24`, `reaction_vol_ul: 20`, `overage_pct: 10`, `components: [{name, stock, target, unit}]` | 单一真源（不再顶层与 `inputs.*` 双轨打架）；缺 `id`/`step_order` 按数组顺序补；缺 `comp_mode` 按单位自动推断（`µL`→直加、`%`→百分、`balance`/`water`→补水、其余→浓度）；等价单位归一（`uM`→`µM`） |
| **试剂预算 `reagent_budget`** | `kind: data_table`, `schema_id: reagent_budget`, `rows: [{name, required_qty, available_stock, unit, stock_unit?}]` | 校验/解析与 `readiness.go` 自动注入内置默认 `columns`；缺 `item_id` 按行生成；完整读写 `stock_unit` 支持跨量纲换算 |
| **分装映射 `aliquot_transfer`** | `kind: data_table`, `schema_id: aliquot_transfer`, `rows: [{source_id, stock_vol_ul, dead_vol_ul, aliquot_vol_ul, dest_ids: [...]}]` | 自动注入内置默认 `columns`；缺 `row_id` 按行生成；`dest_count` 与 `dest_ids_text` 由 `dest_ids` 纯动态派生，禁止强迫三处同步 |
| **系列稀释 `serial_dilution`** | `mode: serial_dilution`, `top_conc: 100`, `conc_unit: µM`, `dilution_factor: 2`, `steps_count: 6`, `step_volume_ul: 200` | 沿用现有极简 `inputs`（同时容许平铺于顶层且零静默冲突）；`uM`/`ug/mL` 自动归一；`stock_conc`/`dead_volume_ul` 保持显式不静默篡改 `0` |
| **细胞接种 `seeding`** | `mode: seeding`, `target_well_count: 12`, `target_cells_per_well: 5000`, `volume_per_well_ul: 100` +（`square_counts` 与 `actual_stock_cells_per_ml` 二选一） | 互斥来源清晰；仅校验所填那一路；缺失 `overage_pct` 显式默认 `10` 并标注 |
| **比例配液 `ratio_dilution`** | `mode: ratio_dilution`, `target_well_count: 12`, `ratio_denom: 10`, `volume_per_target_ul: 100` | 无需冗余 `source_mode`（有 `plate_ref` 即 `bound`，否则 `manual`）；默认 `overage_pct: 10` |

### 2.2 六步业务回路
1. **入口触点**：Agent 走 `AsterNous` `compute` 工具或直接向 `.md` 写入/编辑极简 ```` ```asterlab ```` 块；人工或插件走同一解析入口。
2. **前置防呆**：`asterdoc` 在 `specValidatorFor` 前执行幂等归一（别名、等价单位、内置 `columns` 补齐、`mode` 推断），再执行严格物理/量纲/双轨冲突校验。
3. **过程反馈**：工具调用与编辑器校验均在微秒级纯内存完成，无额外磁盘 I/O。
4. **终态收敛**：解析结果映射到既有 Go 强类型模型（`MasterMixBlockModel`、`CentrifugeModel`、`MolarityModel`、`ReagentBudgetModel`、`AliquotTransferModel`），前端 `vizui` 零感知零改动。
5. **可恢复错误**：非法输入或双轨冲突返回结构化错误（指明字段名、两处冲突值及修正示例），编辑器不毁坏用户原文。
6. **跨表面同步**：`EvalCalculator`、`readiness.go`、`SciGraph` 与 `AsterNous` `help_cards` 共享同一套内置 Schema 注册与归一规则。

### 2.3 In-Scope 与 Non-Goals
- **In-Scope**：Layer 1 `AsterCore/asterdoc` 极简解析/校验/默认 `columns` 自动注入/`stock_unit` 往返修复；Layer 2 `AsterNous` `compute` 工具极简 action 扩展与 `help_cards.go` 对齐；对应 L1 黄金单测与旧版全量兼容测试。
- **Non-Goals**：不改动任何物理/化学计算公式（`AsterCore/scimath` 数学语义不变）；不改动 `AsterCore/vizui` 现有已验真 UI；不批量重写用户磁盘上已有的历史 `.md` 笔记；不破坏 6 最小原语架构或突破 L0 冷前缀 token 预算。

---

## 3. 中环 · 内核架构设计、6 维盲区审查 & `AGT-001`–`AGT-005` 3 表门禁

### 3.1 拟变更源码清单（拍板后开工）
- **`AsterCore/asterdoc`**：
  - `spec.go`：`data_table-fields` 对已知内置 `schema_id`（`reagent_budget` / `aliquot_transfer`）自动调用默认 `columns` 注入函数；`calculator-fields` 新增一等 `mode: centrifuge` 与 `mode: molarity` 分支（同时保留 `mode: formula` + `inputs.calc_preset` 旧入口），放宽 `group_mastermix` 顶层极简写法并检测双轨冲突。
  - `readiness.go`：`:164` 检查 `len(mapSlice(dt["columns"])) == 0` 前复用同一默认 `columns` 判定，避免误报「表格模块字段待完善」。
  - `mastermix.go`：新增组件 `comp_mode` 自动推断与单位归一，增加顶层 vs `inputs.*` 双轨冲突检测（按 `D-XC13-3`）；默认顺序取数组下标。
  - `wave6_calculators.go`：支持 `mode: centrifuge` / `mode: molarity` 直接识别；输入字段唯一决定 `conv_mode`；补齐 `ReagentBudgetModel` `stock_unit` 的 `ToBlockMap` 与 `ParseReagentBudget` 往返。
  - `aliquot_transfer.go`：`ParseAliquotTransfer` 从 `dest_ids` 派生 `dest_count` 与 `dest_ids_text`（旧文档若已有则仅在无矛盾时接受，矛盾即报错）。
- **`AsterNous/pkg/{runtime, aci}`**（若 `D-XC13-2` 采用推荐方案）：
  - `tools_unified.go` & `unified_bridge.go`：扩展 `compute` action 路由支持极简 `centrifuge`、`group_mastermix`、`reagent_budget`、`aliquot_transfer`（严格控制参数说明字数以守住 L0 token 预算）。
  - `help_cards.go`：补充/更新对应极简 YAML 模板与 `required_fields` 说明。
- **`AsterLab/prototypes/mygo-run/internal/{asterdoc, nousadapter}`**：同步契约测试与极简 `nousadapter` 转发断言。

### 3.2 6 维边缘场景与盲区审查
1. **并发 / 竞态 / 重入**：归一函数纯无状态、幂等（`normalize(normalize(x)) == normalize(x)`），无全局可变缓存，可安全在 `-race` 下并发调用。
2. **错误 / 损坏数据恢复**：双轨字段矛盾、未知转子预设且缺 `r_mm`、同时填写两个互斥 `molarity` 目标值且数值矛盾、非法单位均显式报错且指明字段路径；绝不静默吞错或回退默认值。
3. **Windows 平台风险**：不引入路径或文件 I/O 变更；YAML 键与值维持 UTF-8 + LF/CRLF 无关解析。
4. **规模 / 内存 / 性能**：内置 `columns` 模板为只读切片拷贝/按需构造，禁止共享可变 map；解析热路径零额外分配风暴、零磁盘访问。
5. **UX / CJK / IME / 单位字符**：统一归一 ASCII `uM`/`ug/mL`/`U/uL`/`uL` 与希腊字母 `µ`/`μ`，报错消息面向科研人员清晰可读。
6. **安全 / 用户主权边界**：严格遵守 `SCI-002.5`「零静默篡改用户输入」——`0`（如 `dead_volume_ul: 0`）绝不被覆盖为默认值；历史文档只读解析不原地强改写；不接受未在 UCUM/白名单内的任意表达式注入。

### 3.3 `AGT-001`–`AGT-005` 3 表契约签收门禁

#### 表 1 · 独立自变量 vs 后端自动接管字段表

| 模块 | Agent 必选 / 可选独立自变量 | 后端自动接管（禁要求手填） |
|---|---|---|
| `centrifuge` | `rcf` **或** `rpm`；`rotor`（预设键）**或** `r_mm`；可选 `temp_c` / `duration_min` / `max_rotor_rpm` / `max_rotor_rcf` | `formula`、`result_unit`、`calc_preset`、`conv_mode`、预设对应的 `r_mm`/`max_rpm`/`max_rcf`、另侧换算值 |
| `molarity` | `solute`（预设）**或** `mw`；`vol_ml`；目标值四选一（`conc_mm` / `mass_mg` / `percent_wv` / `conc_mg_ml`）；可选 `purity_pct` / `salt_factor` / `density_g_ml` | `formula`、`result_unit`、`calc_preset`、`conv_mode`、预设 `mw`/密度、其余 3 项换算结果 |
| `group_mastermix` | `reaction_count`、`reaction_vol_ul`、`overage_pct`（默认 10）；`components[]`（`name` + 数值 + `unit`，可选 `exclude_from_mastermix`） | `id`、`step_order`、`comp_mode`、镜像字段 `sample_count`/`volume_per_unit`/`excess_ratio`、等价单位归一、补水量与单孔/总管量 |
| `reagent_budget` | `schema_id: reagent_budget`、`rows[]`（`name`、`required_qty`、`available_stock`、`unit`，可选 `stock_unit`/`critical`） | 默认 `columns:`、`item_id`、缺口/状态与跨单位换算结果 |
| `aliquot_transfer` | `schema_id: aliquot_transfer`、`rows[]`（`source_id`、`stock_vol_ul`、`dead_vol_ul`、`aliquot_vol_ul`、`dest_ids`） | 默认 `columns:`、`row_id`、`dest_count`、`dest_ids_text`、余量与体积守恒判定 |

#### 表 2 · 双轨 / 历史兼容与冲突消解表

| 模块 | 历史旧键 / 别名 | 规范键（Canonical） | 仅旧键存在 | 新旧并存且一致 | 新旧并存且矛盾 |
|---|---|---|---|---|---|
| `group_mastermix` | `sample_count` / `volume_per_unit` / `excess_ratio` | `reaction_count` / `reaction_vol_ul` / `overage_pct` | 接受并归并 | 接受（幂等） | 报错指明两键与值（随 `D-XC13-3` 拍板） |
| `centrifuge` | `mode: formula` + `inputs.calc_preset: centrifuge` | `mode: centrifuge` | 接受并按旧结构解析 | 接受 | 报错指出 `rpm` / `rcf` 与 `conv_mode` 冲突 |
| `molarity` | `mode: formula` + `inputs.calc_preset: molarity` | `mode: molarity` | 接受并按旧结构解析 | 接受 | 报错指出冲突目标字段 |
| `aliquot_transfer` | `dest_count`、`dest_ids_text`、`columns` | `dest_ids`（`columns` 内置自动注入） | 缺 `columns` 自动补；仅 `dest_ids` 派生计数与文本 | 接受 | 报错指出 `dest_ids` 与 `dest_count` 不一致 |
| `reagent_budget` | 缺 `columns` / `stock_unit` 缺失 | 内置默认 `columns` + 保留 `stock_unit` | 自动补 `columns`；缺 `stock_unit` 默认同 `unit` | 接受 | 量纲不兼容时显式阻断 |

#### 表 3 · 极简 YAML 黄金演练（Agent Walkthrough，直接作为 L1 夹具）

```yaml
# 1) 离心换算：只需 3 行核心自变量（零 formula / 零冗余输出）
id: cent-min-1
kind: calculator
schema: 1
mode: centrifuge
rotor: f45
rcf: 12000
temp_c: 4
duration_min: 15

# 2) 摩尔配液：只需 4 行核心自变量
id: mol-min-1
kind: calculator
schema: 1
mode: molarity
solute: NaCl
vol_ml: 500
conc_mm: 150

# 3) 预算校验：零 columns 样板 + 支持 stock_unit 跨单位
id: bud-min-1
kind: data_table
schema: 1
schema_id: reagent_budget
rows:
  - {name: PBS 缓冲液, required_qty: 50, unit: mL, available_stock: 0.25, stock_unit: L}
  - {name: 胰蛋白酶-EDTA, required_qty: 20, unit: mL, available_stock: 8, critical: true}

# 4) 分装映射：零 columns 样板 + 只填 dest_ids
id: aliq-min-1
kind: data_table
schema: 1
schema_id: aliquot_transfer
rows:
  - {source_id: Lysate-WT-1, stock_vol_ul: 300, dead_vol_ul: 15, aliquot_vol_ul: 80, dest_ids: [WT-A, WT-B, WT-C]}
```

---

## 4. 内环 · L1 自动化测试与回归矩阵（开工后补齐）

- `AsterCore/asterdoc`：
  - `TestMinimalAgentSchema_CentrifugeAndMolarity`（无 `formula`/`result_unit`/`calc_preset` 一次过检并精确算出 `11,237 RPM` / `4.383 g`）
  - `TestMinimalAgentSchema_MasterMixInferModeAndConflict`（仅填单位自动推 `comp_mode`、等价单位归一、双轨矛盾显式报错）
  - `TestMinimalAgentSchema_DefaultColumnsBudgetAndAliquot`（无 `columns:` 过 `specValidatorFor` 与 `readiness.go`、`dest_count` 派生与矛盾阻断）
  - `TestReagentBudget_StockUnitRoundTrip`（`stock_unit: L` vs `unit: mL` 往返不丢且正确换算）
  - `TestLegacyRoundTrip_AllEightCalcBlocks`（既有全部历史夹具 100% 兼容零回归）
- `AsterNous/pkg/runtime` & `AsterNous/pkg/aci`（按 `D-XC13-2`）：
  - `TestComputeMinimalActionsAndL0TokenBudget`（新 action 极简入参直达内核且冷前缀预算不超限）
  - `TestHelpCardsMinimalTemplatesParseClean`（每张 `help_cards` 模板经 `AsterCore/asterdoc` 解析校验零报错）

---

## 5. 已拍板设计决策（`D-XC13-1/2/3` 已全部按推荐落地）

1. **`D-XC13-1` · 新写回格式（✅ 已落地）**：新保存/新建块统一写回极简规范 YAML 格式（零 `formula`/`result_unit`/`calc_preset`/`columns` 样板、零双轨镜像、零 `dest_count` 冗余），解析层 100% 兼容历史老格式。
2. **`D-XC13-2` · `AsterNous` `compute` 扩展（✅ 已落地）**：在现有 `compute` 原语内按 `action` 扩展 `centrifuge` / `group_mastermix` / `reagent_budget` / `aliquot_transfer`，严守 6 最小原语与 L0 冷前缀预算，5 份极简模板挂入 `builtinMinimalBlockSpecs`（`help://cards/<kind>` 可查且不撑爆 `help://cards` 3500B 索引）。
3. **`D-XC13-3` · 历史双轨冲突处理（✅ 已落地）**：新旧两处同时出现且数值矛盾时明确报错阻断并指出两处键名与值；并额外收紧预设展开边界——仅显式 `rotor` / `solute` 键允许补全参数，绝不从自由文本 `rotor_name` / `solute_name` 静默覆盖 `r_mm=0` / `mw=0` 安全预检硬阻断。
