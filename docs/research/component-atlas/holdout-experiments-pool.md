# 12-Experiment Holdout Pool（Wave 1D · 未见留出集结构化拆解）

> **用途**：在未查阅最终组件目录（Component Catalog）的前提下，对 12 项未见湿实验（H01–H12）进行盲态、逐维度拆解，用于后续检验组件图谱的**饱和度假设（Saturation Hypothesis）**与**边界覆盖能力**。
> **覆盖策略**：包含 10 项典型相邻湿实验方法（免疫功能、单细胞分选、能量代谢、表观染色质、屏障分化、生物材料/3D打印、体内药效、药物协同矩阵、共培养极化、缓释动力学）以及 2 项来自未覆盖领域的**刻意边界压力测试**（`H06` 膜片钳高频电生理、`H12` 10x 单细胞建库与片段质控）。

---

## H01 · ELISpot / 细胞因子分泌斑点检测（免疫功能检测）

### 1. 科学对象
- **细胞**：人源外周血单个核细胞（PBMC）或小鼠脾脏单细胞悬液（接种密度通常 $1\times 10^5\text{–}5\times 10^5\text{ cells/well}$）。
- **捕获/检测抗体**：包被单克隆抗细胞因子抗体（如抗 IFN-γ / IL-2 捕获抗体）与生物素化检测抗体、链霉亲和素-ALP/HRP 酶标复合物。
- **刺激物与试剂**：特异性抗原肽库（Peptide Pool，如 $1\text{–}2\ \mu\text{g/mL/peptide}$）、阳性对照刺激剂（PHA $5\ \mu\text{g/mL}$ 或 PMA/Ionomycin、anti-CD3/CD28）、无血清/低背景培养基（AIM-V 或 CTL-Test）、显色底物（BCIP/NBT 或 AEC）。
- **耗材与仪器**：96 孔 PVDF 膜底 ELISpot 板、ELISpot 酶联斑点自动阅读仪（如 CTL ImmunoSpot / AID）。

### 2. 实验分组及样本关系
- **受试样本维度**：供体/动物个体（Donor ID / Mouse ID）× 处理组（如疫苗免疫组 vs. 安慰剂对照组）。
- **孔内刺激条件（Matched Conditions）**：同一供体细胞同步设置 4 类平行条件：
  1. 阴性对照（Negative Control / DMSO 溶剂对照，用于背景扣减）；
  2. 实验刺激组（Target Antigen / Peptide Pool，可设浓度梯度）；
  3. 阳性对照（PHA / anti-CD3，验证细胞活性与试剂盒有效性）；
  4. 无细胞空白孔（Blank / Media-only，监控膜本底显色）。
- **技术重复**：每条件通常设 $2\text{–}3$ 个复孔（Technical Replicates）。

### 3. 容器及空间分配
- **主容器**：96 孔 PVDF 膜 ELISpot 板（$8\times 12$ 网格）。
- **空间拓扑**：常按“行 = 供体样本，列 = 刺激条件 × 复孔”排布（例如每行分配 1 个供体，A–H 共 8 个供体；列 1–3 为 DMSO、列 4–6 为抗原 A、列 7–9 为抗原 B、列 10–12 为 PHA），避免边缘效应时可外圈留空加 PBS。
- **配套容器**：细胞计数管、刺激物工作液配制板（96 孔 V 底或 U 底预混板）。

### 4. 科学计算
- **斑点标准化（SFU 换算）**：
  $$\text{SFU} / 10^6\text{ cells} = \frac{\text{Raw Spot Count}}{\text{Plated Cell Number per Well}} \times 10^6$$
- **背景扣减（Background Subtraction）**：
  $$\text{Net SFU} = \max\left(0,\ \overline{\text{SFU}}_{\text{Stimulated}} - \overline{\text{SFU}}_{\text{Negative Control}}\right)$$
- **阳性判定阈值（经验规则）**：常同时满足 $\text{Net SFU} \ge 50\text{ SFU}/10^6\text{ PBMC}$ 且 $\text{Stimulated}/\text{Negative} \ge 2\text{–}3$ 倍（或基于 DFR 统计检验）。

### 5. 操作流程
1. **包被（Day 0）**：70% 乙醇润湿 PVDF 膜（或免润湿预包被板）→ PBS 洗涤 → 加入捕获抗体 $4^\circ\text{C}$ 过夜孵育。
2. **封闭与铺板（Day 1）**：洗涤 → 含血清培养基室温封闭 $1\text{–}2\text{ h}$ → 复苏/分离 PBMC 并台盼蓝/荧光计数 → 配制 2× 刺激物工作液加入孔内 → 加入细胞悬液（终体积 $200\ \mu\text{L/well}$）。
3. **静置刺激培养（Day 1–2）**：$37^\circ\text{C}$、$5\%\ \text{CO}_2$ 静置孵育 $18\text{–}24\text{ h}$（**严禁晃动或堆叠过厚**，防止细胞滚动产生拖尾斑点）。
4. **洗板与二抗孵育（Day 2）**：弃去细胞，PBS-Tween 彻底洗板裂解残留细胞 → 加生物素化检测抗体室温 $2\text{ h}$ → 洗板 → 加链霉亲和素-酶标物室温 $1\text{ h}$。
5. **显色与读板（Day 2–3）**：加 BCIP/NBT 避光显色 $5\text{–}15\text{ min}$ → 自来水冲洗终止 → 揭去底托室温完全晾干过夜 → ELISpot 仪扫描计数。

### 6. 时间规划
- **总跨度**：3 天（D0 包被 → D1 铺板刺激 → D2 洗板显色 → D3 干燥读板）。
- **关键时间锁**：刺激窗口 $18\text{–}24\text{ h}$；显色窗口 $5\text{–}15\text{ min}$（需肉眼监控斑点清晰度与膜背景对比，超时导致背景过深）；显色后需充分干燥 $\ge 4\text{ h}$ 或过夜方可上机扫膜。

### 7. 数据记录
- **孔级元数据**：孔坐标（`A01`–`H12`）、Donor ID、细胞活力（%）、实际铺板细胞数、刺激物名称与终浓度。
- **原始读出**：每孔斑点数（Spot Count）、平均斑点面积（Mean Spot Size, $\mu\text{m}^2$）、斑点强度（Spot Intensity）、孔底图像文件（`.jpg`/`.tif`）。
- **质控记录**：阳性对照孔是否 $\ge$ 阈值（如 $>100$ 斑点）、阴性背景孔斑点数是否过高（如 $>20$ 需标记高背景）、膜破损/融合斑（Confluent）标记。

### 8. 分析与可视化
- **统计分析**：各组 Net SFU 配对/非配对非参数检验（Wilcoxon 或 Mann-Whitney U 检验）。
- **图表输出**：
  - 96 孔板孔图像拼图缩略图（Plate Montage，直观展示斑点密度）；
  - 分组散点柱状图/箱线图（纵轴为 $\text{SFU}/10^6\text{ PBMC}$，标注阳性阈值虚线）。

---

## H02 · FACS 单细胞流式分选至 96 孔板（分选门控 + 孔位索引映射）

### 1. 科学对象
- **细胞样本**：经表面/胞内荧光标记或表达荧光蛋白（如 GFP/mCherry）的单细胞悬液（浓度调整至 $5\times 10^6\text{–}1\times 10^7\text{ cells/mL}$）。
- **流式抗体与染料**：多色荧光偶联抗体组合（Panel）、死活染料（DAPI / 7-AAD / Zombie）、补偿微球（Compensation Beads）。
- **缓冲液与捕获介质**：含 $1\text{–}2\%\ \text{FBS}$ + $1\text{–}2\text{ mM EDTA}$ 的分选缓冲液；96 孔接收板内预装单细胞裂解液（如 SMART-Seq lysis buffer + RNase inhibitor）或单克隆培养培养基。
- **设备**：带 Index Sorting（索引分选）功能的分选型流式细胞仪（如 BD FACSAria III / Sony MA900），配备 $70\ \mu\text{m}$ 或 $100\ \mu\text{m}$ 喷嘴。

### 2. 实验分组及样本关系
- **样本与门控对照**：
  - 未染色对照（Unstained）；
  - 单染补偿对照（Single-Stain Controls，用于计算荧光溢出矩阵）；
  - FMO 对照（Fluorescence Minus One，确定设门边界）；
  - 目标分选样本（Sample A / Sample B）。
- **单细胞—孔位映射关系**：**1 个通过目标门控（Target Gate）的单一事件（Single Cell Event） $\leftrightarrow$ 接收板上的 1 个物理孔位（如 `Plate1_B04`）**，通过 **Index Sort 表**将每个孔坐标与该细胞被分选瞬间的全部 FSC/SSC 及多通道荧光强度（MFI）绑定。

### 3. 容器及空间分配
- **上样容器**：$5\text{ mL}$ 流式管（带 $35\text{–}40\ \mu\text{m}$ 细胞筛盖）。
- **接收容器**：96 孔 PCR 板（用于单细胞转录组/基因组）或 96 孔平底培养板（用于单克隆扩增）。
- **空间分配规则**：
  - 常规孔（如 A01–H10）分选单细胞（1 cell/well）；
  - 预留质控孔：如 H11 设为 **0-cell 空孔对照（No-Template / Negative Control）**，H12 设为 **10–50 cells 阳性多细胞对照（Bulk/Mini-bulk Control）**；
  - 可选不同亚群（如 Gate P4 亚群 vs. Gate P5 亚群）交叉排布（Cross-plate Interleaved Layout），避免后续建库/测序批次效应。

### 4. 科学计算
- **荧光补偿矩阵（Spillover Matrix）**：基于单染对照计算并应用反向补偿校正各通道荧光信号。
- **液滴延迟（Drop Delay）与液流校准**：Accudrop 微球验证液滴偏移率 $>95\%$，确保单液滴精确落入孔中心。
- **分选纯度与效率**：
  $$\text{Sort Efficiency (\%)} = \frac{\text{Sorted Events}}{\text{Target Gate Events Processed}} \times 100\%$$
- **Index Sort 反溯统计**：按孔位关联上游表型坐标（如 $\text{CD45}^+\text{CD3}^+\text{PD-1}^{\text{high}}$ MFI 值），用于下游单细胞数据与表型特征联合分析。

### 5. 操作流程
1. **准备接收板**：提前分装 $4\ \mu\text{L}$ 裂解液或 $100\ \mu\text{L}$ 培养基至 96 孔板，封膜离心备置于 $4^\circ\text{C}$ 冰盒。
2. **仪器校准**：开机预热激光器 → 选装 $100\ \mu\text{m}$ 喷嘴（低剪切力保护脆弱细胞）→ CST 质控与 Accudrop 液滴延迟校准 → **96 孔板板位激光/液滴打点校准（Plate Alignment）**（用封口膜测试每个角孔 A1/A12/H1/H12 液滴是否正中落点）。
3. **设门与补偿**：上样单染管计算补偿 → 上样 FMO 与样本管建立层级门控：`FSC-A/SSC-A`（去碎片）→ `FSC-H/FSC-A`（去粘连体 Doublet）→ `DAPI-`（活细胞）→ 目标免疫表型门 → 开启 **Single-Cell Precision Mode** 与 **Index Sorting**。
4. **分选与瞬时冻存**：逐孔分选 1 cell/well → 分选完毕立即用铝箔封膜密封 → $2000\times g$ 瞬时离心使液滴沉底 → 干冰速冻并转移至 $-80^\circ\text{C}$（裂解板）或放回培养箱（克隆板）。

### 6. 时间规划
- **仪器准备与校准**：$45\text{–}60\text{ min}$（含液滴稳定与板位打点）。
- **上机分选**：每块 96 孔板单细胞分选约 $3\text{–}10\text{ min}$（取决于目标细胞占比，如稀有细胞 $<1\%$ 则需更久）；需控制细胞悬液在 $4^\circ\text{C}$ 低温下于 $2\text{ h}$ 内分选完毕以维持 RNA 质量与活性。

### 7. 数据记录
- **FCS 原始文件**：包含所有事件及门控层级定义的 `.fcs` 文件。
- **Index Sort 导出表（`.csv`）**：每行对应一个已分选孔位（`Plate_ID`, `Well_ID`, `Sort_Mode`, `Timestamp`, `FSC-A`, `SSC-A`, 各荧光通道补偿后信号值）。
- **实验日志**：喷嘴孔径、鞘液压力（psi）、分选模式（Single Cell）、板位打点偏移记录、分选后每板总耗时。

### 8. 分析与可视化
- **流式质控图**：层级设门散点图（Gating Hierarchy）与分选后回测纯度图（Post-sort Purity Check，若适用）。
- **板位索引热图（Plate Index Heatmap）**：以 $8\times 12$ 孔板拓扑展示每个已分选单细胞的特定荧光通道强度（如 CD38 MFI）或成功落孔状态（Success/Empty/Abort）。

---

## H03 · Seahorse XF 线粒体压力测试（Mito Stress Test）

### 1. 科学对象
- **细胞**：贴壁或预包被粘附的活细胞（如 $1\times 10^4\text{–}4\times 10^4\text{ cells/well}$，以融合度 $70\%\text{–}90\%$ 为宜）。
- **线粒体调节化合物（4 端口体系）**：
  - **Port A**：Oligomycin（ATP 合酶/复合体 V 抑制剂，终浓度 $1.0\text{–}2.0\ \mu\text{M}$）；
  - **Port B**：FCCP（线粒体解偶联剂，终浓度 $0.5\text{–}2.0\ \mu\text{M}$，需预先滴定优化）；
  - **Port C**：Rotenone + Antimycin A（复合体 I + 复合体 III 抑制剂，终浓度各 $0.5\ \mu\text{M}$）；
  - **Port D**（可选/扩展）：如 2-DG 或 Hoechst 33342（用于原位核染色归一化）。
- **培养基**：无碳酸氢盐缓冲的 Seahorse XF DMEM/RPMI 检测液（pH 7.4，添加 $10\text{ mM}$ 葡萄糖、$1\text{ mM}$ 丙酮酸钠、$2\text{ mM}$ L-谷氨酰胺）。
- **耗材与仪器**：Seahorse XFe96 细胞培养微孔板、XFe96 传感器探针板（Sensor Cartridge，含 A/B/C/D 四个加药端口）、XF Calibrant 水化液、Agilent Seahorse XFe96/XF Pro 分析仪。

### 2. 实验分组及样本关系
- **处理组设计**：对照组（Vehicle / WT）vs. 实验组（Drug Treatment / KO），或不同梯度药物预处理组。
- **空间对照**：每块 96 孔板**必须保留 4 个角孔（A1, A12, H1, H12）作为无细胞背景校正孔（Background Correction Wells）**，仅加检测液不铺细胞，仪器自动扣除温度/环境漂移。
- **技术重复**：每组通常设 $4\text{–}6$ 个复孔。

### 3. 容器及空间分配
- **细胞培养板（XFe96 Cell Plate）**：96 孔专用微孔板，孔底面积较普通 96 孔板小（约 $0.106\text{ cm}^2$），孔内检测液终体积为 **$180\ \mu\text{L/well}$**（注：A/B/C 端口加药体积通常为 $20\ \mu\text{L/port}$，配制为 **10× 工作液**）。
- **传感器探针板（Sensor Cartridge）**：与细胞板上下叠放对应，每孔上方有 4 个独立加药槽（Port A, B, C, D）：
  - Port A：加 $20\ \mu\text{L}$ 10× Oligomycin（注入后总体系 $200\ \mu\text{L}$）；
  - Port B：加 $22\ \mu\text{L}$ 10× FCCP（若总体积升至 $220\ \mu\text{L}$ 需按 10× 比例配制，或统一按标准体积表配制）；
  - Port C：加 $25\ \mu\text{L}$ 10× Rotenone/Antimycin A。

### 4. 科学计算
- **药液 10× 配制与体积递增换算**：由于每次端口注入使孔内总液量增加（$180 \to 200 \to 222 \to 247\ \mu\text{L}$），各端口加药体积与母液浓度需严格按累计体积计算。
- **核心呼吸参数（基于 OCR，单位 $\text{pmol/min}$ 或归一化后 $\text{pmol/min}/\mu\text{g protein}$）**：
  - **Non-mitochondrial Oxygen Consumption** = $\min(\text{OCR}_{\text{after Rot/AA}})$
  - **Basal Respiration** = $\text{OCR}_{\text{last before Oligo}} - \text{Non-mito OCR}$
  - **ATP-linked Respiration** = $\text{OCR}_{\text{last before Oligo}} - \min(\text{OCR}_{\text{after Oligo}})$
  - **Proton Leak** = $\min(\text{OCR}_{\text{after Oligo}}) - \text{Non-mito OCR}$
  - **Maximal Respiration** = $\max(\text{OCR}_{\text{after FCCP}}) - \text{Non-mito OCR}$
  - **Spare Respiratory Capacity** = $\text{Maximal Respiration} - \text{Basal Respiration}$
- **细胞数量/蛋白归一化**：测定后经 BCA 蛋白定量或 CyQUANT/Hoechst 荧光计数，将每孔原始 OCR/ECAR 除以对应孔的细胞数或蛋白量。

### 5. 操作流程
1. **Day 1（铺板与探针水化）**：XFe96 细胞板铺板贴壁过夜；同时将 Sensor Cartridge 浸泡于 $200\ \mu\text{L/well}$ XF Calibrant 水化液中，置于**无 $\text{CO}_2$ 的 $37^\circ\text{C}$ 培养箱**水化过夜。
2. **Day 2（换液与无 $\text{CO}_2$ 平衡）**：用预热 XF 检测液清洗细胞 $2\text{–}3$ 次，留 $180\ \mu\text{L/well}$，放入**无 $\text{CO}_2$ $37^\circ\text{C}$ 培养箱**平衡 $45\text{–}60\text{ min}$（脱气）。
3. **Day 2（探针板加药与校准）**：配制 10× Oligomycin / FCCP / Rot+AA，分别精准加入 Port A / B / C（所有孔包括背景孔均需加药，保证压力一致）→ 将探针板放入 XF 分析仪进行 $15\text{–}20\text{ min}$ 自动校准（Calibration）。
4. **Day 2（上机测定）**：校准完成后取出水化盘，放入细胞板，运行标准程序：
   - **Baseline**：3 个测量循环（每循环：Mix 3 min → Wait 0–2 min → Measure 3 min）；
   - **Inject Port A (Oligomycin)** → 3 个测量循环；
   - **Inject Port B (FCCP)** → 3 个测量循环；
   - **Inject Port C (Rotenone + Antimycin A)** → 3 个测量循环。
5. **Day 2（后处理归一化）**：吸弃检测液，裂解细胞测 BCA 蛋白浓度或原位 Hoechst 荧光扫描。

### 6. 时间规划
- **总跨度**：2 天（D1 铺板+水化 $\ge 12\text{ h}$；D2 换液平衡 $1\text{ h}$ + 校准与上机约 $1.5\text{ h}$ + 归一化测定 $0.5\text{ h}$）。
- **关键时间锁**：无 $\text{CO}_2$ 平衡需严格控制在 $45\text{–}60\text{ min}$，过长导致细胞饥饿状态异常；探针水化不可使用含 $\text{CO}_2$ 培养箱（否则 pH 漂移）。

### 7. 数据记录
- **仪器导出文件（`.asyr` / `.xlsx`）**：每个时间点（$t_1\text{–}t_{12}$）每孔的 OCR（$\text{pmol/min}$）、ECAR（$\text{mpH/min}$）、环境 $\text{O}_2$ 与 pH 原始读数。
- **加药端口映射表**：Port A/B/C/D 对应的化合物名称、母液浓度、注入体积、终浓度。
- **归一化映射表**：每孔对应的蛋白浓度（$\mu\text{g/well}$）或细胞核计数。

### 8. 分析与可视化
- **动态呼吸曲线（Kinetic Trace）**：横轴为时间（分钟），纵轴为归一化 OCR（及可选 ECAR），用垂直虚线标注 Port A / B / C 加药时刻，显示各组均值 $\pm$ SEM 折线。
- **生物能量学柱状图**：Basal、ATP-linked、Maximal、Spare Capacity 分组对比柱状图（含单孔散点与显著性标注）。

---

## H04 · ChIP-qPCR 染色质免疫共沉淀定量

### 1. 科学对象
- **生物样本**：培养细胞（通常 $1\times 10^6\text{–}1\times 10^7\text{ cells/IP}$）或组织匀浆。
- **交联与裂解试剂**：$1\%$ 甲醛（Formaldehyde，蛋白-DNA 交联）、$125\text{ mM}$ 甘氨酸（Glycine，终止交联）、SDS/Triton 细胞核裂解缓冲液、蛋白酶抑制剂。
- **抗体与磁珠**：靶蛋白特异性 ChIP 级抗体（如 Anti-H3K27ac、Anti-RNA Pol II、转录因子抗体）、同型阴性对照抗体（Normal IgG）、Protein A/G 磁珠。
- **纯化与定量试剂**：蛋白酶 K（解交联）、RNase A、DNA 纯化柱或酚氯仿试剂、SYBR Green qPCR 预混液、靶基因启动子区及阴性位点引物对。

### 2. 实验分组及样本关系
- **样本分层关系（单份染色质裂解液衍生多份组分）**：
  - 同一处理条件（如 Control vs. Treated）的超声染色质裂解液，分装为：
    1. **Input 组**：取出总染色质体积的 **$1\%$ 或 $2\%$**（如 $10\ \mu\text{L}$ out of $500\ \mu\text{L}$），不经过抗体富集，直接解交联纯化作为总染色质基准；
    2. **Target IP 组**：加入靶蛋白特异性抗体；
    3. **IgG Negative Control 组**：加入等量同型 IgG，评估非特异性背景结合。
- **qPCR 引物位点维度**：同一批 DNA 需同步检测 **阳性靶位点引物（Target Locus）** 与 **阴性基因沙漠/无关位点引物（Negative Locus）**。

### 3. 容器及空间分配
- **超声容器**：超声专用微管（如 Covaris microTUBE 或 $1.5\text{ mL}$ TPX 管）。
- **富集容器**：$1.5\text{ mL}$ 低吸附离心管（Low-binding tubes）置于磁力架。
- **定量容器**：96 孔或 384 孔 qPCR 光学反应板，按“样本（Input / IP / IgG）× 引物位点 × 3 技术复孔”排布。

### 4. 科学计算
- **Input 稀释因子（Dilution Factor, DF）校正**：
  $$\text{DF} = \frac{100}{\text{Input 占比 (\%)}}$$
  例如取 $1\%$ 作为 Input 时 $\text{DF}=100$，取 $2\%$ 时 $\text{DF}=50$；由于 qPCR 为指数扩增（底数为 2），需对 Input Ct 进行对数校正：
  $$\text{Adjusted\_Ct}_{\text{Input}} = \text{Raw\_Ct}_{\text{Input}} - \log_2(\text{DF})$$
  （$1\%$ Input 减去 $\log_2(100)\approx 6.644$；$2\%$ Input 减去 $\log_2(50)\approx 5.644$）。
- **%Input 富集率计算**：
  $$\%\text{Input} = 100 \times 2^{\left(\text{Adjusted\_Ct}_{\text{Input}} - \text{Ct}_{\text{IP}}\right)}$$
- **相对富集倍数（Fold Enrichment over IgG）**：
  $$\text{Fold Enrichment} = 2^{\left(\text{Ct}_{\text{IgG}} - \text{Ct}_{\text{IP}}\right)} = \frac{\%\text{Input}_{\text{Target IP}}}{\%\text{Input}_{\text{IgG}}}$$

### 5. 操作流程
1. **交联与终止**：$1\%$ 甲醛室温交联 $10\text{ min}$ → 加 $125\text{ mM}$ 甘氨酸室温淬灭 $5\text{ min}$ → 预冷 PBS 洗涤收集细胞。
2. **细胞核提取与超声打断**：裂解胞膜收集细胞核 → 超声打断染色质至 **$200\text{–}500\text{ bp}$** 片段。
3. **打断效率 QC（关键检查点）**：取少量裂解液解交联纯化后跑 $1.5\%\text{–}2\%$ 琼脂糖凝胶电泳或 Bioanalyzer，确认主条带集中于 $200\text{–}500\text{ bp}$ 后再进行下游 IP。
4. **预留 Input 与免疫共沉淀**：吸取 $1\%$ 或 $2\%$ 上清作为 Input 保存于 $-20^\circ\text{C}$；其余上清分别加入靶抗体或 IgG，$4^\circ\text{C}$ 旋转孵育过夜 → 加入 Protein A/G 磁珠孵育 $2\text{ h}$。
5. **梯度洗涤与洗脱**：依次用低盐、高盐、LiCl 及 TE 缓冲液洗涤磁珠 → 洗脱缓冲液洗脱蛋白-DNA 复合物。
6. **解交联与 DNA 纯化**：Input 与 IP 样品同步加入 NaCl 与蛋白酶 K，$65^\circ\text{C}$ 解交联过夜（或 $\ge 4\text{ h}$）→ 纯化回收 DNA。
7. **qPCR 定量**：稀释至统一工作体积，按引物对上机进行 40 循环 SYBR Green qPCR 及熔解曲线分析。

### 6. 时间规划
- **总跨度**：3 天（D1 交联、超声打断、打断 QC、抗体过夜孵育；D2 磁珠捕获、洗涤、洗脱、$65^\circ\text{C}$ 解交联过夜；D3 DNA 纯化与 qPCR 定量）。
- **关键时间锁**：甲醛交联必须严格控制在 $10\text{ min}$ 左右（过长导致抗原表位掩蔽及超声困难，过短导致结合丢失）；超声需冰浴间隙进行防蛋白变性。

### 7. 数据记录
- **超声打断参数与胶图**：超声功率/循环数/总时间、琼脂糖凝胶片段分布图（确认 $200\text{–}500\text{ bp}$）。
- **ChIP 记录表**：每管投入细胞数、抗体货号及用量（$\mu\text{g}$）、Input 提取比例（$1\%$ 或 $2\%$）、洗脱终体积。
- **qPCR 原始数据**：各样本×引物孔的 Ct 值、熔解曲线峰值（$T_m$，验证单峰特异性）。

### 8. 分析与可视化
- **富集柱状图**：以 `%Input` 或 `Fold Enrichment over IgG` 为纵轴，比较 Control 与 Treated 组在靶启动子位点及阴性对照位点上的结合差异（标注均值 $\pm$ SD/SEM 及 $p$ 值）。
- **质控验证**：IgG 组 `%Input` 应远低于 Target IP（通常 $<0.1\%$），且靶位点富集显著高于阴性基因沙漠位点。

---

## H05 · 气液界面（ALI）呼吸道上皮分化 + TEER 跨上皮电阻监测

### 1. 科学对象
- **细胞**：人原代支气管上皮细胞（HBE / NHBE）或肺泡上皮细胞系（如 Calu-3），P1–P3 低代次。
- **培养基体系**：
  - 扩增期（Submerged Phase）：气道上皮扩增培养基（如 PneumaCult-Ex Plus）；
  - 分化期（ALI Phase）：气液界面专用分化培养基（如 PneumaCult-ALI，不含视黄酸前体缺失，仅加于下室）。
- **检测设备与耗材**：Transwell 聚酯/聚碳酸酯微孔膜小室（$0.4\ \mu\text{m}$ 孔径，如 24 孔规格，有效膜面积 $0.33\text{ cm}^2$）、跨上皮电阻仪（EVOM2 / EVOM3 + STX2/STX4 筷子电极）。

### 2. 实验分组及样本关系
- **样本与处理分组**：不同供体来源（Donor A/B/C，或健康 vs. COPD/哮喘患者来源）× 暴露/药物处理组（如香烟烟雾提取物、IL-13 刺激或药物干预）。
- **对照小室**：必须包含 **无细胞空白 Transwell 小室（Blank Insert）**（相同孔径与包被处理），用于测定培养基与聚酯膜本身的基础电阻 $R_{\text{blank}}$。
- **纵向追踪关系**：同一批 Transwell 小室在分化第 0 天至第 28 天（D0–D28）内进行**非破坏性重复测量**，每个小室拥有唯一 `Insert_ID` 与连续时间序列读数。

### 3. 容器及空间分配
- **主容器**：24 孔 Transwell 培养板（含上室 Apical Chamber 与下室 Basal Chamber）。
- **双室液体分配**：
  - **浸没扩增期（Day -4 至 Day 0）**：上室加 $200\ \mu\text{L}$，下室加 $500\ \mu\text{L}$ 扩增培养基；
  - **气液界面分化期（Day 0 起，Air-lift）**：吸弃上室全部液体使其直接暴露于空气，**仅在下室加入 $500\ \mu\text{L}$ 分化培养基**；
  - **TEER 测量瞬间**：临时向干燥的上室轻柔加入 $200\ \mu\text{L}$ 预温 PBS 或基础培养基形成电导通路，测完立即吸除恢复气液界面。

### 4. 科学计算
- **跨上皮电阻（TEER，单位 $\Omega\cdot\text{cm}^2$）计算**：
  $$\text{TEER} = \left(R_{\text{total}} - R_{\text{blank}}\right) \times A_{\text{membrane}}$$
  其中 $R_{\text{total}}$ 为实测含细胞小室电阻（$\Omega$），$R_{\text{blank}}$ 为同批次无细胞空白小室电阻（通常约 $100\text{–}150\ \Omega$），$A_{\text{membrane}}$ 为小室有效膜面积（24 孔 Transwell 为 $0.33\text{ cm}^2$，12 孔为 $1.12\text{ cm}^2$）。
- **屏障形成判定标准**：分化成熟且紧密连接完整的呼吸道上皮 TEER 通常达到 $300\text{–}1000\ \Omega\cdot\text{cm}^2$ 以上。

### 5. 操作流程
1. **小室包被与铺板（Day -4）**：胶原蛋白（Collagen IV/I）包被 Transwell 上室膜 → 接种上皮细胞（约 $1\times 10^5\text{ cells/insert}$），上下室均加扩增培养基。
2. **建立气液界面（Day 0，Air-lift）**：细胞达到 $100\%$ 融合且初始 TEER 达标后，吸净上室液体，下室更换为 ALI 分化培养基。
3. **长期维持与黏液清洗（Day 1–Day 28）**：每 2–3 天更换下室新鲜培养基；自第 7–14 天起，分泌的黏液增多，每周 1–2 次用温 PBS 轻柔润洗上室去除过多黏液后吸干。
4. **周期性 TEER 测定**：70% 乙醇消毒电极后用无菌 PBS 平衡 → 上室临时加 $200\ \mu\text{L}$ 预温检测液，室温平衡 $10\text{ min}$ → 将 STX 筷子电极长臂插入下室、短臂悬于上室液面中（**不触碰膜面**）读取 $R_{\text{total}}$ → 吸干上室恢复 ALI 状态。
5. **终点验证（Day 28）**：免疫荧光染色（纤毛标志物 Acetyl-$\alpha$-tubulin、杯状细胞 MUC5AC、紧密连接 ZO-1）及组织切片 H&E/PAS 染色。

### 6. 时间规划
- **总跨度**：约 32 天（浸没扩增 $3\text{–}5$ 天 + ALI 分化 $21\text{–}28$ 天）。
- **高频节律**：每 $2\text{–}3$ 天下室换液一次；TEER 监测通常在 D0、D3、D7、D14、D21、D28（或给药前后特定小时点）执行；测 TEER 前需确保温度一致（温度显著影响电阻值）。

### 7. 数据记录
- **静态主档**：`Insert_ID`、膜面积（$\text{cm}^2$）、供体编号、细胞代次、包被类型、实验分组。
- **纵向时间序列表**：测量日期/分化天数（Day）、测量前温度/平衡时间、$R_{\text{blank}}$（$\Omega$）、$R_{\text{total}}$（$\Omega$）、计算所得 $\text{TEER}$（$\Omega\cdot\text{cm}^2$）、上室黏液或漏液（Leaking）异常备注。

### 8. 分析与可视化
- **多周 TEER 动力学曲线**：横轴为分化天数（Day 0–28），纵轴为 $\text{TEER}\ (\Omega\cdot\text{cm}^2)$，不同处理组折线带误差棒（Mean $\pm$ SEM），采用重复测量双因素方差分析（Two-way Repeated Measures ANOVA）或混合效应模型。
- **多模态终末图**：TEER 曲线与 D28 纤毛/ZO-1 共聚焦荧光图并排展示。

---

## H06 · 膜片钳（Patch-Clamp）全细胞电生理记录【边界压力测试 A】

> **[边界压力测试标注]**：本实验依赖专用的高采样率电生理放大器、微操纵器、防震气浮台与实时波形采集硬件（如 Axon Digidata + Clampex），产生连续/触发式高频电压-电流时间序列波形文件（`.abf`），**不属于常规微孔板/试管类通用湿实验流水线**，用于测试组件图谱对专用精密仪器与高频时序波形数据对象的边界覆盖极限。

### 1. 科学对象
- **电生理标本**：急性分离/培养的神经元、心肌细胞或稳定表达特定离子通道（如 Nav1.5 / hERG / NMDA 受体）的 HEK293/CHO 细胞（贴壁于玻璃盖玻片，低密度单细胞分散）。
- **电极与内外液**：
  - 硼硅酸盐玻璃微电极（尖端电阻 $2\text{–}5\ \text{M}\Omega$，由微电极拉制仪拉制，内部灌注模拟胞内液，如含 K-Gluconate / CsCl、EGTA、ATP/GTP，渗透压 $\sim 290\text{ mOsm/kg}$，pH $7.2\text{–}7.3$）；
  - 细胞外灌流液（Tyrode 液或人工脑脊液 ACSF，渗透压 $\sim 300\text{ mOsm/kg}$，pH $7.4$，含或不含通道阻断剂如 TTX、TEA）。
- **专用设备**：倒置显微镜、防震气浮台、法拉第屏蔽笼、三维微操纵器（Micromanipulator）、膜片钳放大器（如 MultiClamp 700B）、数模转换器（Digidata 1550B）与重力/快速给药灌流系统。

### 2. 实验分组及样本关系
- **分组设计**：野生型 vs. 突变型通道细胞，或对照组 vs. 不同浓度候选化合物灌流组。
- **单细胞配对灌流（Within-cell Before/After）**：单个成功封接的细胞（Cell ID）通常依次经历 **Baseline（外液）→ Drug Perfusion（给药）→ Washout（洗脱）** 连续记录，同一细胞内进行自身配对比较。

### 3. 容器及空间分配
- **记录容器**：安装在显微镜载物台上的开放式**电生理记录浴槽（Recording Chamber）**，内置直径 $12\text{ mm}$ 玻璃盖玻片（铺有细胞），持续以 $1\text{–}2\text{ mL/min}$ 流速灌流外液并由负压吸管维持液面高度。
- **无多孔板拓扑**：每次仅针对浴槽视野中**1 个单细胞**进行微电极接近与封接，不涉及 96/384 孔板空间矩阵。

### 4. 科学计算
- **电学质控参数**：
  - 封接电阻（Seal Resistance, $R_{\text{seal}}$）：必须达到千兆欧封接（**Gigaseal $\ge 1\text{ G}\Omega$**）；
  - 串联电阻（Series Resistance, $R_s$）：通常要求 $<15\text{–}20\ \text{M}\Omega$，并在记录中保持稳定（变化 $<20\%$），常开启 $70\%\text{–}80\%$ 串联电阻补偿；
  - 膜电容（Cell Capacitance, $C_m$，pF）：用于将绝对电流归一化为**电流密度（Current Density, $\text{pA/pF}$）**以消除细胞大小差异。
- **通道动力学拟合**：
  - **I-V 曲线**：各钳制电压下的峰值电流密度；
  - **稳态激活/失活曲线（Boltzmann 拟合）**：计算半数激活电压 $V_{1/2}$ 与斜率因子 $k$；
  - **药物抑制 $\text{IC}_{50}$**：Hill 方程拟合不同浓度下的电流抑制率。

### 5. 操作流程
1. **拉制与准备**：拉制玻璃微电极并抛光 → 灌注过滤后的电极内液 → 排尽气泡并安装至电极夹持器（Holder），接入放大器探头（Headstage）。
2. **入水与液接电位归零**：微电极入浴槽外液，在 Voltage-Clamp 模式下给 $5\text{ mV}$ 测试脉冲，检查电极电阻（$2\text{–}5\ \text{M}\Omega$）并将液接电位（Pipette Offset）归零。
3. **贴近与千兆欧封接（Gigaseal）**：微操纵器控制电极接近目标细胞表面至电阻略微上升（出现小凹陷）→ 轻施负压抽吸并钳制电位至 $-70\text{ mV}$，形成 $\ge 1\text{ G}\Omega$ 高阻封接 → 补偿电极快电容（$C_{\text{fast}}$）。
4. **破膜进入全细胞模式（Whole-cell）**：给予短促负压脉冲（或电击）吸破细胞膜，观察到显著全细胞电容瞬变电流 → 补偿慢电容（$C_{\text{slow}}$）与串联电阻（$R_s$）。
5. **刺激方案执行与给药**：运行预设电压阶跃（Voltage-Step）或电流注入（Current-Clamp 动作电位）协议采集基线波形 → 切换灌流管路给药至稳态 → 洗脱记录。

### 6. 时间规划
- **单细胞记录周期**：找到细胞至破膜约 $3\text{–}10\text{ min}$；稳定全细胞记录窗口通常仅 **$10\text{–}30\text{ min/cell}$**（随时间推移易发生电流衰减 Run-down 或串联电阻升高）。
- **采样时间尺度**：毫秒至微秒级（采样频率常为 **$10\text{–}50\text{ kHz}$**，低通滤波 $2\text{–}10\text{ kHz}$）。

### 7. 数据记录
- **高频波形文件（`.abf` / `.dat`）**：每个 Sweep 对应一次刺激脉冲的完整电压/电流时间序列。
- **细胞与协议元数据**：Cell ID、细胞状态、$R_{\text{pipette}}$、$R_{\text{seal}}$、$C_m$（pF）、$R_s$（$\text{M}\Omega$，给药前后）、钳制电位、刺激协议名称、灌流药物浓度与时间节点。

### 8. 分析与可视化
- **原始电流/动作电位轨迹叠加图（Representative Traces）**：展示不同电压阶跃或给药前后的毫秒级电流/电位波形。
- **I-V 关系曲线与 Boltzmann 拟合图**：电压（mV）vs. 电流密度（$\text{pA/pF}$）及归一化电导（$G/G_{\max}$）。

---

## H07 · 3D 生物打印墨水配制 + UV 光交联 + 打印适性/存活率评估

### 1. 科学对象
- **生物墨水组分**：光敏水凝胶基质（如 GelMA 甲基丙烯酰化明胶 $5\%\text{–}10\%\text{ w/v}$ + 海藻酸钠 Sodium Alginate $1\%\text{–}2\%\text{ w/v}$）、光引发剂（LAP $0.05\%\text{–}0.25\%\text{ w/v}$ 或 Irgacure 2959）、溶剂（DPBS 或无血清培养基）。
- **负载细胞**：原代成纤维细胞、BMSCs 或肿瘤细胞（终密度 $1\times 10^6\text{–}5\times 10^6\text{ cells/mL}$）。
- **打印与交联设备**：挤出式 3D 生物打印机（带温控喷头/打印床，如 $22\text{–}28^\circ\text{C}$）、$405\text{ nm}$ 或 $365\text{ nm}$ 紫外/蓝光固化光源（配光强计校准 $\text{mW/cm}^2$）。
- **评价试剂**：Calcein-AM（活细胞，绿色荧光）与 EthD-1/PI（死细胞，红色荧光）LIVE/DEAD 试剂盒。

### 2. 实验分组及样本关系
- **配方与工艺参数矩阵**：不同墨水浓度配比（如 $5\%\text{ vs }7.5\%\text{ vs }10\%\text{ GelMA}$）× 打印工艺参数（气压 $\text{kPa}$、打印速度 $\text{mm/s}$、喷嘴内径 $25\text{G}/27\text{G}$）× UV 光交联时间（$15\text{ s}$ vs. $30\text{ s}$ vs. $60\text{ s}$）。
- **对照设置**：未打印直接浇铸光固化的细胞水凝胶（Cast Control），用于剥离“挤出剪切力”与“光固化毒性”各自对细胞存活率的贡献。

### 3. 容器及空间分配
- **配制与装载**：避光离心管混匀（防提前光交联）→ 转入 $3\text{ mL}/5\text{ mL}$ 避光打印料筒（Cartridge），离心脱泡。
- **打印承接容器**：6 孔板、12 孔板或 $35\text{ mm}$ 玻璃底培养皿（按预设 G-code 路径在每孔中心打印网格支架，如 $10\text{ mm}\times 10\text{ mm}\times 4\text{ layers}$）。

### 4. 科学计算
- **打印适性指数（Printability Index, $P_r$）**：基于显微图像测量网格内部正方形孔隙的周长 $L$ 与面积 $A$：
  $$P_r = \frac{L^2}{16A}$$
  （理想正方形孔隙 $P_r = 1.0$；$P_r < 1$ 表示过度铺展成圆形，$P_r > 1$ 表示凝胶化过度产生不规则锯齿）。
- **线条保真度/膨胀率（Filament Spreading Ratio）**：$\text{实测线宽} / \text{喷嘴理论内径}$。
- **细胞存活率（Cell Viability %）**：
  $$\text{Viability (\%)} = \frac{N_{\text{Calcein-AM}^+}}{N_{\text{Calcein-AM}^+} + N_{\text{PI}^+}} \times 100\%$$

### 5. 操作流程
1. **墨水配制与脱泡**：避光称量 GelMA 与 LAP，于 $37\text{–}50^\circ\text{C}$ 溶解过滤除菌 → $37^\circ\text{C}$ 混入细胞悬液轻柔吹匀（避免产生气泡）→ 装入料筒 $200\times g$ 离心脱泡，置于打印温控筒中平衡至设定温度（如 $24^\circ\text{C}$）。
2. **打印参数校准与挤出打印**：导入网格 STL/G-code 文件 → 调节气压（如 $40\text{–}80\text{ kPa}$）与移动速度（如 $5\text{–}10\text{ mm/s}$）使挤出丝连续均匀 → 逐孔打印多层网格支架。
3. **光交联固化**：用 $405\text{ nm}$ 光源在固定照射距离下照射预设时间（如 $10\text{ mW/cm}^2$ 照射 $30\text{ s}$）。
4. **培养与评估**：PBS 轻洗后加入完全培养基培养；分别于 Day 0（打印后 $2\text{ h}$）、Day 1、Day 3、Day 7 进行体视显微镜拍照（测 $P_r$ 与线宽）及 LIVE/DEAD 荧光共聚焦 Z-stack 成像。

### 6. 时间规划
- **配制与打印**：墨水溶解 $1\text{–}2\text{ h}$ → 细胞混合与温控平衡 $20\text{ min}$ → 单批打印与光固化需在 **$30\text{–}45\text{ min}$ 内**完成，防止细胞沉降导致浓度不均或长时间无营养环境损伤。
- **培养评估周期**：通常追踪 D0、D1、D3、D7（共 1 周）。

### 7. 数据记录
- **配方与工艺参数表**：GelMA/Alginate/LAP 浓度、细胞终密度、料筒温度、喷嘴规格（G/内径 $\mu\text{m}$）、气压（kPa）、打印速度（mm/s）、UV 波长、光强（$\text{mW/cm}^2$）与照射时长（s）。
- **形态学测量值**：显微测量实测线宽（$\mu\text{m}$）、孔隙面积 $A$ 与周长 $L$、$P_r$ 值。
- **荧光计数数据**：每组随机视野 Z-stack 投影中的活/死细胞计数及存活率。

### 8. 分析与可视化
- **工艺参数适性热图（Printability Phase Diagram）**：以 GelMA 浓度为横轴、气压/温度为纵轴，色阶映射 $P_r$ 值（标注 $0.9\le P_r \le 1.1$ 最优工艺窗口）。
- **LIVE/DEAD 荧光叠加图 + 存活率时间折线图**：比较不同配方/交联时间在 D0–D7 的细胞存活率变化。

---

## H08 · 小鼠皮下移植瘤（Xenograft）给药 + 双周游标卡尺测体积 + 终点取材

### 1. 科学对象
- **动物模型**：免疫缺陷小鼠（如 BALB/c Nude 或 NSG 雌性小鼠，6–8 周龄，耳标/尾标唯一编号 `Mouse_ID`）。
- **肿瘤细胞**：人源肿瘤细胞系（如 $5\times 10^6\text{ cells}$ 重悬于 PBS:Matrigel = 1:1 混合液 $100\ \mu\text{L}$）接种于右侧腋下皮下。
- **受试药物**：小分子抑制剂或抗体药物（含溶媒对照 Vehicle、低/中/高剂量组、阳性对照药）。
- **测量与取材工具**：数显游标卡尺（精度 $0.01\text{ mm}$）、电子天平（精度 $0.01\text{ g}$）、4% 多聚甲醛（PFA）、液氮、冻存管。

### 2. 实验分组及样本关系
- **随机分层分组（Randomization by Tumor Volume）**：待平均瘤体积长至 **$80\text{–}150\text{ mm}^3$** 时，剔除过小/过大异常个体，按瘤体积均值一致原则随机分入 $4\text{–}5$ 组（每组 $n=6\text{–}8$ 只）。
- **一对多取材关系（1 Mouse $\to$ N Tissues）**：终点处死时，每只小鼠同时产出多个子样本（瘤块、血液/血清、肝、脾、肾、肺等），每份组织再按用途分流（如瘤块一分为二：一半 $4\%$ PFA 固定做 IHC，一半液氮速冻做 WB/RNA-seq）。

### 3. 容器及空间分配
- **饲养空间**：SPF 级 IVC 鼠笼（每笼 $3\text{–}5$ 只，按分组分笼，明确笼卡号 `Cage_ID` 与耳标号映射）。
- **终点取材容器**：
  - $1.5\text{ mL}$ 促凝采血管（分离血清）；
  - 预装 $4\%$ PFA 的 $15\text{ mL}$ 离心管/包埋盒（病理固定）；
  - 耐低温冻存管（液氮速冻后转 $-80^\circ\text{C}$）。

### 4. 科学计算
- **肿瘤体积计算公式（椭球体近似）**：
  $$V\ (\text{mm}^3) = \frac{L \times W^2}{2}$$
  其中 $L$ 为肿瘤最长径（mm），$W$ 为与之垂直的最短径（mm）。
- **相对肿瘤体积（RTV）与抑瘤率（TGI, Tumor Growth Inhibition）**：
  $$\text{RTV} = \frac{V_t}{V_0}$$
  $$\text{TGI (\%)} = \left(1 - \frac{T_t - T_0}{C_t - C_0}\right) \times 100\%$$
  （其中 $T_t, T_0$ 为给药组终点和起点平均瘤体积，$C_t, C_0$ 为对照组终点和起点平均瘤体积）。
- **动物伦理人道终点（Humane Endpoint）监控**：单只瘤体积超过 $1500\text{–}2000\text{ mm}^3$、瘤体溃烂或体重下降 $>20\%$ 时须强制安乐死。

### 5. 操作流程
1. **皮下接种（Day -10 至 -14）**：小鼠右侧剃毛消毒 → 注射 $100\ \mu\text{L}$ 细胞/Matrigel 悬液 → 观察成瘤。
2. **分组与启动给药（Day 0）**：测量所有小鼠瘤长径 $L$、短径 $W$ 及体重 → 随机分组 → 按预设给药方案（如灌胃 PO、腹腔 IP 或尾静脉 IV，QD 或 Q2D）给药。
3. **双周纵向监测（Day 0 至 Endpoint）**：**每周 2 次（如每周一、周四）**用游标卡尺测量 $L$、$W$ 并称重，记录异常体征（腹泻、弓背、瘤体破溃）。
4. **终点取材（Day 21–28）**：末次给药后设定时间点麻醉采血 → 安乐死 → 完整剥离皮下肿瘤称重（**瘤重 Tumor Weight**）并拍照（带标尺）→ 剖取心肝脾肺肾称重并按“固定/冻存”分装。

### 6. 时间规划
- **总跨度**：约 4–6 周（成瘤期 $10\text{–}14$ 天 + 给药观察期 $21\text{–}28$ 天）。
- **固定节律**：每周 2 次卡尺测体积与体重；每日固定时间窗口给药；终点按伦理上限或预设天数统一取材。

### 7. 数据记录
- **动物主档**：`Mouse_ID`、耳标、分组、初始体重、初始瘤体积 $V_0$。
- **纵向监测表（Wide/Long 表）**：日期/给药天数、$L\ (\text{mm})$、$W\ (\text{mm})$、自动计算的 $V\ (\text{mm}^3)$、体重 $(\text{g})$、体重变化率 $(\%)$、给药事件与健康备注。
- **终点取材清单**：最终瘤重 $(\text{g})$、各脏器重量、衍生病理样本编号（`Mouse_ID_Tumor_FFPE`、`Mouse_ID_Tumor_Frozen` 等）及存储位置。

### 8. 分析与可视化
- **肿瘤生长曲线**：横轴为给药天数，纵轴为瘤体积（Mean $\pm$ SEM），含组间显著性（Two-way ANOVA / 混合效应模型）。
- **体重变化曲线（安全性评估）**：监控药物毒性引起的体重波动。
- **终点瘤重散点柱状图 + 离体肿瘤实物排列图（带厘米标尺）**。

---

## H09 · 药物协同棋盘法实验（8×8 Checkerboard Assay）

### 1. 科学对象
- **细胞/微生物**：贴壁或悬浮肿瘤细胞（如每孔 $3\times 10^3\text{–}5\times 10^3\text{ cells}$）或细菌悬液。
- **受试药物**：两种待测化合物 **Drug A**（如靶向激酶抑制剂）与 **Drug B**（如化疗药或第二靶点抑制剂），配制为 DMSO 母液。
- **活力检测试剂**：CellTiter-Glo（发光法 ATP 定量）或 CCK-8 / AlamarBlue 荧光/吸光度试剂。

### 2. 实验分组及样本关系
- **双向正交浓度梯度矩阵（Orthogonal Dose-Response Matrix）**：
  - Drug A 沿行方向（Row B–G 或 A–H）做 $2$ 倍或 $3$ 倍系列稀释（含 $0$ 浓度行）；
  - Drug B 沿列方向（Col 2–9 或 1–12）做 $2$ 倍或 $3$ 倍系列稀释（含 $0$ 浓度列）；
  - 矩阵第一行/第一列即为 **Drug A 单药梯度**与 **Drug B 单药梯度**，交叉点 $(0,0)$ 为 **DMSO 溶剂对照（100% 活力基准）**，另有无细胞培养基空白孔（0% 活力背景）。
- **生物学重复**：每块板可设 1 组 $8\times 8$ 矩阵（留出边缘与对照孔），或跨 3 块 96 孔板做 3 次独立重复（或使用 384 孔板同板放 3 个重复矩阵）。

### 3. 容器及空间分配
- **主容器**：96 孔白壁透明底板（CellTiter-Glo）或透明平底板（CCK-8）。
- **典型 $8\times 8$ 棋盘排布示例（96 孔板内核心区域）**：
  - **外圈或第 11/12 列**：预留 PBS 防蒸发边缘孔 + Media-only 空白对照孔（Blank）；
  - **Row A–H（共 8 个浓度）**：Drug A 浓度从高到低依次递减至 Row H = $0\ \mu\text{M}$；
  - **Col 1–8（共 8 个浓度）**：Drug B 浓度从高到低依次递减至 Col 8 = $0\ \mu\text{M}$；
  - 所有孔内 **DMSO 终浓度必须统一归一化**（如均补齐至 $\le 0.1\%$ 或 $0.5\%$）。

### 4. 科学计算
- **细胞抑制率/效应分数（Fractional Effect, $E \in [0, 1]$）**：
  $$E_{i,j} = 1 - \frac{\text{Signal}_{i,j} - \overline{\text{Signal}}_{\text{Blank}}}{\overline{\text{Signal}}_{\text{DMSO}} - \overline{\text{Signal}}_{\text{Blank}}}$$
- **Bliss 独立性模型（Bliss Independence）**：
  $$E_{\text{exp}}(A_i, B_j) = E(A_i, 0) + E(0, B_j) - E(A_i, 0)\cdot E(0, B_j)$$
  $$\Delta\text{Bliss}_{i,j} = E_{\text{obs}}(A_i, B_j) - E_{\text{exp}}(A_i, B_j)$$
  （$\Delta\text{Bliss} > 0$ 为协同，$= 0$ 为独立相加，$< 0$ 为拮抗）。
- **Loewe 加和性模型（Loewe Additivity）与 FIC 指数**：
  $$\text{FIC Index} = \frac{[A]}{\text{IC}_{50,A}} + \frac{[B]}{\text{IC}_{50,B}} \quad (\text{或抗菌 }\text{MIC})$$
  （常规阈值：$\le 0.5$ 为显著协同，$>0.5\text{–}4.0$ 为无关/相加，$>4.0$ 为拮抗；或通过 SynergyFinder 计算 ZIP / Loewe / Bliss 综合协同评分）。

### 5. 操作流程
1. **铺板贴壁（Day 0）**：细胞计数铺入 96 孔板，外圈补加 PBS，培养过夜贴壁。
2. **母液稀释与棋盘加药（Day 1）**：在两块辅助稀释板中分别完成 Drug A（纵向）与 Drug B（横向）的系列梯度稀释，统一补齐 DMSO 终浓度 → 依次转移至细胞板形成 $8\times 8$ 交叉浓度矩阵（建议采用自动化液体工作站或连续排枪）。
3. **共孵育（Day 1–Day 4）**：$37^\circ\text{C}$ 孵育 $72\text{ h}$。
4. **终点显色/发光读数（Day 4）**：室温平衡 $30\text{ min}$ → 加入等体积 CellTiter-Glo（或 CCK-8 孵育 $2\text{ h}$）→ 酶标仪全板读取发光值（RLU）或吸光度（$\text{OD}_{450}$）。

### 6. 时间规划
- **总跨度**：4 天（D0 铺板 → D1 配药加药 → D4 72 h 终点读板）。
- **关键控制**：加药时需保证每个孔总体积与 DMSO 终浓度完全一致，避免溶剂效应掩盖低浓度协同信号。

### 7. 数据记录
- **二维矩阵定义**：每个孔 $(r, c)$ 精确映射 $([\text{Drug A}]_r,\ [\text{Drug B}]_c,\ \text{DMSO\%})$。
- **原始读板矩阵**：$8\times 12$ 原始 RLU 或 $\text{OD}_{450}$ 数值矩阵。
- **计算输出**：单药 $\text{IC}_{50}$ 与 Hill 斜率、每孔抑制率矩阵、Bliss/Loewe 协同得分矩阵及平均协同分数（Mean Synergy Score）。

### 8. 分析与可视化
- **双向剂量-效应热图（Dose-Response Matrix Heatmap）**：$8\times 8$ 矩阵展示实测细胞抑制率（% Inhibition）。
- **协同分布 2D/3D 等高线热图（Synergy Surface Plot）**：红色表示协同（$\Delta > 0$）、绿色/蓝色表示拮抗（$\Delta < 0$），直观定位最佳协同浓度组合区。

---

## H10 · Transwell 共培养 + 条件培养基巨噬细胞极化（M1/M2）

### 1. 科学对象
- **双室共培养细胞**：
  - 上室（Donor/Effector）：肿瘤细胞、MSC 或上皮损伤细胞（接种于 $0.4\ \mu\text{m}$ 孔径聚碳酸酯膜小室，允许可溶性因子自由通透而**阻止细胞迁移穿过**）；
  - 下室（Responder）：静息态 M0 巨噬细胞（THP-1 经 PMA $100\text{ ng/mL}$ 诱导 $24\text{–}48\text{ h}$ 贴壁，或小鼠骨髓来源巨噬细胞 BMDM）。
- **极化阳性对照刺激物**：
  - M1 经典激活对照：LPS ($100\text{ ng/mL}$) + IFN-$\gamma$ ($20\text{ ng/mL}$)；
  - M2 替代激活对照：IL-4 ($20\text{ ng/mL}$) + IL-13 ($20\text{ ng/mL}$)。
- **联合验证试剂**：TRIzol/RNA 提取与 RT-qPCR 试剂（检测 *iNOS/TNF-α/IL-1β* [M1] 与 *Arg1/CD206/IL-10* [M2]）、流式抗体（F4/80 或 CD68 圈门，CD86/CD80 [M1] 与 CD206/CD163 [M2]）。

### 2. 实验分组及样本关系
- **完整对照体系（单室刺激 + 共培养 + 条件培养基对照）**：
  1. M0 未处理基线组（下室 M0 + 上室无细胞培养基）；
  2. M1 阳性对照组（下室 M0 + LPS/IFN-$\gamma$）；
  3. M2 阳性对照组（下室 M0 + IL-4/IL-13）；
  4. **共培养实验组 A/B**：下室 M0 + 上室不同处理（如野生型 vs. 基因敲除肿瘤细胞）；
  5. **条件培养基（CM）平行验证组**（可选）：收集上室细胞单独培养 $48\text{ h}$ 后的上清（离心去除碎片后按 $1:1$ 与新鲜培养基混合）直接作用于 M0，对比非接触持续分泌 vs. 瞬时上清效应。
- **跨模态配对样本**：同一孔下室收集的巨噬细胞分别走 **RT-qPCR** 与 **流式细胞术（FACS）**（或平行孔分别收样）做双重正交验证。

### 3. 容器及空间分配
- **主容器**：6 孔或 12 孔 Transwell 板（$0.4\ \mu\text{m}$ 孔径，非侵袭型）。
- **空间分配**：
  - 6 孔规格：下室接种 M0 巨噬细胞（体系 $2.0\text{ mL}$），上室接种肿瘤/MSC 细胞（体系 $1.0\text{ mL}$）；
  - 预留平行孔专门用于提取 RNA（避免刮取或胰酶消化损伤细胞表面 CD206 抗原）。

### 4. 科学计算
- **RT-qPCR 相对表达量（$2^{-\Delta\Delta C_t}$ 法）**：
  $$\Delta C_t = C_{t,\text{Target}} - C_{t,\text{Housekeeping (GAPDH/ACTB)}}$$
  $$\Delta\Delta C_t = \Delta C_{t,\text{Sample}} - \overline{\Delta C}_{t,\text{M0 Control}}$$
  $$\text{Fold Change} = 2^{-\Delta\Delta C_t}$$
- **流式极化比例与 M1/M2 比值**：
  $$\text{M1\%} = \frac{\text{CD86}^+}{\text{CD68}^+\text{ (or F4/80}^+\text{)}},\quad \text{M2\%} = \frac{\text{CD206}^+}{\text{CD68}^+\text{ (or F4/80}^+\text{)}},\quad \text{Polarization Ratio} = \frac{\text{M2\%}}{\text{M1\%}}$$

### 5. 操作流程
1. **下室 M0 巨噬细胞准备（Day 0–2）**：6 孔板下室接种 THP-1（加 PMA 诱导 $48\text{ h}$ 贴壁，换无 PMA 培养基静息 $24\text{ h}$）或分化第 7 天 BMDM。
2. **上室细胞单独预铺（Day 2）**：在独立悬置的 Transwell 小室（置于备用板内）接种肿瘤/MSC 细胞贴壁过夜（或预先在独立培养皿中收集条件培养基 CM）。
3. **组装共培养体系（Day 3）**：将长好细胞的上室小室转移至含 M0 巨噬细胞的下室板中，同步设置 M1/M2 阳性对照孔，共培养 **$24\text{–}48\text{ h}$**。
4. **下室样本分流收获（Day 5）**：移去上室小室 → 收集下室上清（备用测细胞因子 ELISA）→ RNA 组直接加 TRIzol 裂解提 RNA 做 RT-qPCR；流式组用 Accutase 或温和刮取收集细胞，先染死活染料与 Fc 封闭，再染 CD68/CD86 及破膜染胞内 CD206 上机检测。

### 6. 时间规划
- **总跨度**：5–7 天（THP-1 诱导 M0 约 3 天 + 组装共培养 $48\text{ h}$ + 终点 RT-qPCR 与流式检测 $1\text{–}2$ 天）。

### 7. 数据记录
- **共培养参数**：小室孔径（$0.4\ \mu\text{m}$）、上下室接种密度比（如 1:1 或 1:2）、共培养时长、CM 稀释比例。
- **qPCR 数据**：各基因（*iNOS, TNF-α, CD86, Arg1, CD206, IL-10, GAPDH*）原始 $C_t$ 值与 $2^{-\Delta\Delta C_t}$。
- **流式数据**：`.fcs` 文件、CD86+ 细胞百分比及 MFI、CD206+ 细胞百分比及 MFI。

### 8. 分析与可视化
- **多指标柱状图/热图**：M1 与 M2 标志基因在各组中的相对表达倍数（Fold Change）。
- **流式双色散点图（CD86 vs. CD206）+ 极化比例统计图**：展示细胞群从 M0 向 M1 或 M2 象限的迁移。

---

## H11 · 水凝胶溶胀/降解失重动力学与药物缓释曲线

### 1. 科学对象
- **材料与药物**：交联成型水凝胶块体（圆柱形铸模，如直径 $8\text{ mm}\times$ 高 $4\text{ mm}$），负载模型药物（如 BSA-FITC、阿霉素 DOX 或小分子化合物，载药量 $W_{\text{drug},0}$）。
- **释放介质**：pH $7.4$ PBS（含 $0.05\%\text{ NaN}_3$ 防腐，或含特定降解酶如胶原酶/透明质酸酶用于加速降解模型）。
- **仪器**：万分之一分析天平（精度 $0.1\text{ mg}$）、恒温摇床（$37^\circ\text{C}$，$80\text{–}100\text{ rpm}$）、紫外-可见分光光度计或荧光酶标仪。

### 2. 实验分组及样本关系
- **配方与环境分组**：不同交联度/聚合物浓度水凝胶（如 Gel-Low / Gel-Med / Gel-High）× 释放介质条件（如 pH $7.4$ 正常生理环境 vs. pH $5.5$ 肿瘤微酸环境 vs. 含酶介质）。
- **并行破坏性/非破坏性样本**：
  - **溶胀/降解样本（$n=3\text{–}4$ 块/组）**：独立称量记录干重 $W_0$、各时间点湿重 $W_t$（溶胀）或冻干后残余干重 $W_{d,t}$（降解）；
  - **药物缓释样本（$n=3\text{–}4$ 块/组）**：置于固定体积释放介质中，在系列时间点**等量取样并等量补液**。

### 3. 容器及空间分配
- **溶胀/降解容器**：预先编号并称空重的 $15\text{ mL}$ 离心管或密封玻璃西林瓶（避免表面水分擦拭不均导致误差）。
- **检测容器**：96 孔透明/黑色酶标板（装载各时间点采集的释放上清液及标准曲线梯度）。

### 4. 科学计算
- **溶胀率（Swelling Ratio, %）**：
  $$\text{Swelling Ratio (\%)} = \frac{W_t - W_0}{W_0} \times 100\%$$
  （$W_0$ 为初始干重，$W_t$ 为吸干表面游离水分后的溶胀湿重）。
- **降解失重率 / 质量残留率（Mass Remaining, %）**：
  $$\text{Mass Remaining (\%)} = \frac{W_{d,t}}{W_0} \times 100\%$$
- **累计药物释放率（Cumulative Drug Release, %，含取样补液质量修正）**：
  在时间点 $t_n$ 每次取出体积 $V_s$（如 $1\text{ mL}$）并补加等体积新鲜介质（总释放介质体积 $V_0$，如 $10\text{ mL}$），先前取出的药物质量必须累加：
  $$M_n = C_n \cdot V_0 + \sum_{i=1}^{n-1} C_i \cdot V_s$$
  $$\text{Cumulative Release (\%)} = \frac{M_n}{W_{\text{drug},0}} \times 100\%$$
  （$C_n$ 为由标准曲线换算的第 $n$ 次取样实测药物浓度）。

### 5. 操作流程
1. **成型与基准称重**：制备均一尺寸载药与空白水凝胶块 → 冻干测初始干重 $W_0$（溶胀降解组），或直接取湿态成型凝胶投入释放瓶。
2. **溶胀曲线测定**：浸泡于 $37^\circ\text{C}$ PBS 中，于 $0.5, 1, 2, 4, 8, 12, 24, 48\text{ h}$ 取出，用滤纸轻拭表面游离水后迅速称湿重 $W_t$，直至达到溶胀平衡。
3. **降解失重测定**：在 Day 1, 3, 7, 14, 21, 28 分别取出对应批次凝胶，去离子水漂洗盐分后冻干，称剩余干重 $W_{d,t}$。
4. **药物缓释采样**：置于 $37^\circ\text{C}$ 恒温摇床（$100\text{ rpm}$），在预设时间点（$0.5, 1, 2, 4, 8, 12, 24, 48, 72, 120, 168\text{ h}\dots$）精准吸取 $1\text{ mL}$ 上清冻存待测，同时**立即补入 $1\text{ mL}$ 预热新鲜释放介质**维持漏槽条件（Sink Condition）。
5. **标准曲线与浓度测定**：配制已知浓度梯度药物标准品，酶标仪同步测定所有时间点样品吸光度/荧光强度。

### 6. 时间规划
- **高频前期（突释期 Burst Release）**：$0\text{–}12\text{ h}$ 内密集采样（$0.5, 1, 2, 4, 8, 12\text{ h}$）。
- **低频后期（平台/缓释期）**：每日或每 2–3 天采样一次，持续 $7\text{–}28$ 天。

### 7. 数据记录
- **天平称重台账**：`Gel_ID`、初始干重 $W_0$、时间点 $t$、湿重 $W_t$ 或冻干重 $W_{d,t}$、空管皮重。
- **缓释采样台账**：总介质体积 $V_0$、每次取样补液体积 $V_s$、实际理论载药总量 $W_{\text{drug},0}$、标准曲线线性回归方程（$R^2 \ge 0.99$）、各时间点测得浓度 $C_i$。

### 8. 分析与可视化
- **双曲线动力学图**：
  - 溶胀率 / 质量残留率随时间变化曲线（Mean $\pm$ SD）；
  - 累计药物释放率曲线（Cumulative Release % vs. Time，可叠加 Korsmeyer-Peppas 释放动力学模型拟合以判别 Fickian 扩散或骨架溶蚀机制）。

---

## H12 · 10x Chromium 单细胞转录组湿实验建库 + Bioanalyzer QC【组学边界压力测试 B】

> **[边界压力测试标注]**：本实验涉及微流控油包水单细胞液滴捕获（GEM 生成）、分子条形码（10x Barcode + UMI）反转录、双轮 SPRI 磁珠片段筛选与毛细管电泳片段分布质控，**产出的核心对象是高维测序文库（双端 Indexed Library）与电泳片段分布峰图（Electropherogram）**，属于典型组学分子建库流程，用于检验组件图谱在“微流控物理捕获 + 核酸片段长度分布 QC + 测序文库定量”边界上的表达能力。

### 1. 科学对象
- **单细胞悬液**：高活性单细胞悬液（**活率 $\ge 85\%\text{–}90\%$**，碎片与粘连体 $<5\%$，终浓度调节至 $700\text{–}1200\text{ cells/}\mu\text{L}$，推荐目标捕获数 $5,000\text{–}10,000\text{ cells/sample}$）。
- **微流控与建库试剂**：10x Genomics Chromium Next GEM Chip（如 Chip G/K）、Gel Beads（含 Poly(dT) + 10x Barcode + UMI + Read 1 引物）、Partitioning Oil、Master Mix、Dual Index TT Set A 样本标签引物。
- **纯化与定量耗材/设备**：SPRIselect 磁珠（0.6×/0.8× 双侧片段筛选）、热循环仪（PCR 仪）、Qubit 4.0 荧光计（dsDNA HS）、Agilent 2100 Bioanalyzer（High Sensitivity DNA Chip）或 TapeStation。

### 2. 实验分组及样本关系
- **样本与通道映射**：Chip 上每个独立反应通道（Channel 1–8）对应 1 个生物样本（`Sample_ID`）。
- **多层级文库标识符映射**：
  $$\text{Sample\_ID} \longrightarrow \text{Chip\_Well} \longrightarrow \text{Dual Index (i7 + i5 序列)} \longrightarrow \text{Sequencing Library ID}$$
  **严禁**同批上机测序的不同样本共用相同的 Dual Index 组合。

### 3. 容器及空间分配
- **微流控芯片（Chromium Chip）**：专用 3 排上样孔（Row 1: Master Mix + 细胞悬液；Row 2: Gel Beads；Row 3: Partitioning Oil），**未使用的空通道必须加注 50% Glycerol 平衡液**以防微流控压力失衡。
- **反应管**：8 联排 PCR 管（用于 GEM-RT 反应、cDNA 扩增、片段化/末端修复与文库索引 PCR），全程需使用低吸附兼容热盖 PCR 仪的管材。

### 4. 科学计算
- **细胞上样体积精准配比**：根据实测细胞浓度（$\text{cells/}\mu\text{L}$）与目标回收细胞数（如 $10,000\text{ cells}$，捕获率约 $65\%$，需投入 $\sim 16,500\text{ cells}$），查表计算细胞悬液与无核酸酶水的精确混合体积（总上样体系通常 $43.2\ \mu\text{L}$）。
- **cDNA 与文库扩增循环数查表**：依据目标捕获细胞数动态确定 cDNA PCR 循环数（如 $5,000\text{–}10,000$ 细胞常用 $11\text{–}12$ cycles）；文库 Sample Index PCR 循环数依据投入 cDNA 总量（ng）确定（通常 $10\text{–}16$ cycles）。
- **文库摩尔浓度换算（用于上机稀释 Pooling）**：
  $$\text{Molarity (nM)} = \frac{\text{Qubit Concentration (ng/}\mu\text{L)}}{660 \times \text{Average Fragment Size (bp)}} \times 10^6$$
  （其中 Average Fragment Size 取自 Bioanalyzer 在 **$200\text{–}2,000\text{ bp}$** 区域内的平均片段长度，典型峰值位于 **$350\text{–}450\text{ bp}$**）。

### 5. 操作流程
1. **细胞悬液质控与上样（Day 1）**：台盼蓝/AO-PI 双荧光计数确认活率 $\ge 85\%$ 及无团聚 → 按预设序列向 Chromium Chip 依次加入细胞混合液、涡旋重悬的 Gel Beads 及 Partitioning Oil → 盖上垫片放入 **Chromium Controller/X** 运行约 $18\text{ min}$ 生成乳浊液 GEMs。
2. **GEM 检验与反转录（Day 1）**：吸取 GEMs（外观应呈均一乳白色，若出现分层/清亮则提示微流控堵塞失败 Wetting Failure）→ 上 PCR 仪进行 $53^\circ\text{C}\ 45\text{ min}$ 反转录，合成带 Barcode/UMI 的全长 cDNA。
3. **破乳、cDNA 扩增与纯化（Day 1–2）**：加入 Recovery Agent 破乳弃油相 → Dynabeads 磁珠纯化一链 cDNA → PCR 扩增全长 cDNA → **0.6× SPRIselect 磁珠纯化**。
4. **cDNA 质控（关键检查点 1）**：Bioanalyzer 检测扩增后 cDNA 片段分布，**合格标准：主峰分布于 $400\text{–}9,000\text{ bp}$（中心约 $1,000\text{–}2,000\text{ bp}$），无明显低分子降解峰**。
5. **文库构建（Day 2）**：取定量 cDNA（如 $1/4$ 产物）进行酶切片段化、末端修复与加 A 尾 → 0.6×/0.8× 双侧 SPRI 片段筛选 → 连接 Read 2 接头 → 0.8× 纯化 → Dual Index PCR 加样本标签 → 0.6×/0.8× 双侧筛选得最终文库。
6. **最终文库 QC（关键检查点 2）**：Qubit 定量浓度 + Bioanalyzer 2100 检测（区域设 **$200\text{–}2,000\text{ bp}$**），确认主峰呈平滑钟形曲线位于 **$300\text{–}500\text{ bp}$**（均值约 $350\text{–}400\text{ bp}$），且 **$<200\text{ bp}$ 处无显著接头二聚体（Adaptor Dimer）尖峰**。

### 6. 时间规划
- **总跨度**：2 天（D1 细胞计数、GEM 生成与反转录、可选 cDNA 扩增后 $-20^\circ\text{C}$ 暂停；D2 cDNA QC、片段化建库与最终文库 QC）。
- **关键时间锁**：细胞悬液制备至上机 GEM 生成须在 **$30\text{–}60\text{ min}$ 内**完成以维持细胞活率并防止 RNA 降解；Chip 加样后需立即上机不可久置。

### 7. 数据记录
- **上游样本台账**：`Sample_ID`、细胞活率（%）、细胞浓度（$\text{cells/}\mu\text{L}$）、目标捕获数、实测上样体积、GEM 乳浊液外观状态（Normal / Clogged）。
- **扩增与索引台账**：cDNA PCR 循环数、cDNA 总产量（ng）、文库投入 cDNA 量（ng）、Sample Index PCR 循环数、Dual Index 编号（如 `SI-TT-A1`）。
- **Bioanalyzer QC 文件（`.xad` / `.pdf`）**：cDNA 与最终文库的电泳峰图、$200\text{–}2,000\text{ bp}$ 区域平均长度（bp）、Qubit 浓度（$\text{ng/}\mu\text{L}$）及换算摩尔浓度（nM）。

### 8. 分析与可视化
- **Bioanalyzer 毛细管电泳峰图（Electropherogram）**：横轴为片段大小（bp，对数刻度）或迁移时间（s），纵轴为荧光强度（FU），标注 Lower Marker（$35\text{ bp}$）、Upper Marker（$10,380\text{ bp}$）及文库主峰范围（$250\text{–}1,000\text{ bp}$）。
- **多样本建库 QC 汇总表**：整合所有样本的活率、cDNA 产量、文库主峰大小、接头二聚体占比与最终 nM 浓度，作为上机测序 Pooling 依据。
