package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

type sepBundleSpec struct {
	DirName      string
	RelPath      string
	DensityClick string // optional button text to toggle density/operate in density+operate capture
	OperateClick string // optional button text ("调参" or "编辑孔板") to open Operate overlay
	AdjustClick  string // optional button text inside Operate overlay ("2× 倍增")
	RawAsterML   func(assets map[string]string) string
}

func makeSyntheticBioImage(w, h int, mode string, seed int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{18, 20, 26, 255}
	if mode == "brightfield" {
		bg = color.RGBA{236, 239, 244, 255}
	}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	switch mode {
	case "wb":
		// Crisp protein gel lanes: target p-AKT (60 kDa) upper + GAPDH (37 kDa) lower
		bandAlpha := uint8(230 - seed*38)
		if seed == 1 {
			bandAlpha = 245
		}
		for y := h/3 - 5; y <= h/3+5; y++ {
			for x := w / 6; x < w*5/6; x++ {
				img.SetRGBA(x, y, color.RGBA{bandAlpha, bandAlpha, bandAlpha, 255})
			}
		}
		for y := h*2/3 - 4; y <= h*2/3+4; y++ {
			for x := w / 6; x < w*5/6; x++ {
				img.SetRGBA(x, y, color.RGBA{215, 220, 228, 255})
			}
		}
	case "clsm":
		// Live (green) vs dead (red) biofilm micro-clusters
		liveCount := 22 - seed*4
		deadCount := 4 + seed*4
		for i := 0; i < liveCount; i++ {
			cx := 12 + ((i*37 + seed*19) % (w - 24))
			cy := 12 + ((i*53 + seed*29) % (h - 24))
			drawDisc(img, cx, cy, 4, color.RGBA{46, 204, 113, 255})
		}
		for i := 0; i < deadCount; i++ {
			cx := 10 + ((i*43 + seed*31) % (w - 20))
			cy := 10 + ((i*61 + seed*17) % (h - 20))
			drawDisc(img, cx, cy, 3, color.RGBA{231, 76, 60, 255})
		}
	default: // brightfield / phase contrast cells
		col := color.RGBA{92, 108, 128, 255}
		count := 10 + seed*7
		for i := 0; i < count; i++ {
			cx := 14 + ((i*41 + seed*23) % (w - 28))
			cy := 14 + ((i*31 + seed*13) % (h - 28))
			drawDisc(img, cx, cy, 5, col)
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func drawDisc(img *image.RGBA, cx, cy, r int, col color.RGBA) {
	b := img.Bounds()
	for y := cy - r; y <= cy+r; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := cx - r; x <= cx+r; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			dx := x - cx
			dy := y - cy
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("nil image for %s", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

// captureFullScrollPNG captures a true full-document stitched screenshot of the active scroll viewport
// by scrolling incrementally and detecting exact pixel overlap at the bottom edge of each frame.
func captureFullScrollPNG(t *testing.T, tt *ui.Tester, viewW, viewH float32, outPath string) {
	t.Helper()
	// Reset to top first by scrolling up generously
	pt := ui.Point{X: viewW * 0.5, Y: viewH * 0.5}
	for i := 0; i < 20; i++ {
		tt.Scroll(pt, 0, -400)
		tt.Frame()
	}

	var frames []*image.RGBA
	captureRGBA := func() *image.RGBA {
		src := tt.Image()
		b := src.Bounds()
		cp := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(cp, cp.Bounds(), src, b.Min, draw.Src)
		return cp
	}

	first := captureRGBA()
	frames = append(frames, first)

	// Header height (~90px top shell chrome) & footer status bar (~30px) stay fixed around scrollable content.
	const chromeTop = 92
	const chromeBottom = 30
	const scrollStep = 420
	for step := 0; step < 18; step++ {
		prev := frames[len(frames)-1]
		tt.Scroll(pt, 0, scrollStep)
		tt.Frame()
		for k := 0; k < 2 && tt.FrameRequested(); k++ {
			tt.Frame()
		}
		cur := captureRGBA()
		if imagesEqualRGBA(prev, cur) {
			break
		}
		frames = append(frames, cur)
	}

	if len(frames) == 1 {
		savePNG(t, outPath, frames[0])
		return
	}

	// Stitch frames cleanly by matching a bottom content band of prev inside cur,
	// so even short 1.1x documents stitch with exact pixel offset and zero repeated footers.
	w := frames[0].Bounds().Dx()
	h := frames[0].Bounds().Dy()
	contentBottom := h - chromeBottom
	if contentBottom <= chromeTop+80 {
		contentBottom = h
	}
	type slicePart struct {
		img *image.RGBA
		y0  int
		y1  int
	}
	parts := []slicePart{{img: frames[0], y0: 0, y1: contentBottom}}
	totalH := contentBottom

	const matchStripH = 48
	for i := 1; i < len(frames); i++ {
		prev := frames[i-1]
		cur := frames[i]
		// Pick a non-uniform content strip in prev (prefer lower half, fallback higher if bottom is mostly white).
		prevBandTop := contentBottom - 110
		if !stripHasInk(prev, 340, w-80, prevBandTop, matchStripH) {
			prevBandTop = chromeTop + 140
		}
		matchY := findBestOverlapY(prev, cur, prevBandTop, matchStripH, chromeTop, contentBottom-matchStripH)
		var appendFrom int
		if matchY >= chromeTop {
			dy := prevBandTop - matchY
			if dy <= 0 {
				continue
			}
			appendFrom = contentBottom - dy
		} else {
			appendFrom = contentBottom - 160
		}
		if appendFrom < chromeTop {
			appendFrom = chromeTop
		}
		yEnd := contentBottom
		if i == len(frames)-1 {
			yEnd = h
		}
		if appendFrom >= yEnd {
			if i == len(frames)-1 {
				appendFrom = contentBottom
			} else {
				continue
			}
		}
		parts = append(parts, slicePart{img: cur, y0: appendFrom, y1: yEnd})
		totalH += (yEnd - appendFrom)
	}

	stitched := image.NewRGBA(image.Rect(0, 0, w, totalH))
	dstY := 0
	for _, p := range parts {
		srcRect := image.Rect(0, p.y0, w, p.y1)
		dstRect := image.Rect(0, dstY, w, dstY+(p.y1-p.y0))
		draw.Draw(stitched, dstRect, p.img, srcRect.Min, draw.Src)
		dstY += (p.y1 - p.y0)
	}
	savePNG(t, outPath, stitched)

	// Scroll back to top cleanly before subsequent steps.
	for i := 0; i < 20; i++ {
		tt.Scroll(pt, 0, -400)
		tt.Frame()
	}
}

func imagesEqualRGBA(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	return bytes.Equal(a.Pix, b.Pix)
}

func stripHasInk(img *image.RGBA, xStart, xEnd, yStart, h int) bool {
	if yStart+h > img.Bounds().Dy() {
		return false
	}
	var nonWhite int
	for y := yStart; y < yStart+h; y += 2 {
		off := y * img.Stride
		for x := xStart; x < xEnd; x += 6 {
			i := off + x*4
			if img.Pix[i] < 245 || img.Pix[i+1] < 245 || img.Pix[i+2] < 245 {
				nonWhite++
			}
		}
	}
	return nonWhite >= 12
}

func findBestOverlapY(prev, cur *image.RGBA, prevBandStart, bandH, searchMinY, searchMaxY int) int {
	w := cur.Bounds().Dx()
	if prevBandStart+bandH >= prev.Bounds().Dy() {
		return -1
	}
	// Sample only the scrolling paper column (excluding the fixed 270px left sidebar and far right gutter)
	xStart := 320
	xEnd := w - 80
	if xEnd <= xStart {
		xStart = 40
		xEnd = w - 40
	}
	bestY := -1
	bestDiff := int64(1 << 60)
	xStep := 6
	for y := searchMinY; y <= searchMaxY; y += 2 {
		var diff int64
		for dy := 0; dy < bandH; dy += 2 {
			py := prevBandStart + dy
			cy := y + dy
			pOff := py * prev.Stride
			cOff := cy * cur.Stride
			for x := xStart; x < xEnd; x += xStep {
				idxP := pOff + x*4
				idxC := cOff + x*4
				dr := int64(prev.Pix[idxP]) - int64(cur.Pix[idxC])
				dg := int64(prev.Pix[idxP+1]) - int64(cur.Pix[idxC+1])
				db := int64(prev.Pix[idxP+2]) - int64(cur.Pix[idxC+2])
				if dr < 0 {
					dr = -dr
				}
				if dg < 0 {
					dg = -dg
				}
				if db < 0 {
					db = -db
				}
				diff += dr + dg + db
			}
			if diff > bestDiff {
				break
			}
		}
		if diff < bestDiff {
			bestDiff = diff
			bestY = y
		}
	}
	// Require near-exact pixel match per sampled pixel.
	samples := ((xEnd - xStart) / xStep) * (bandH / 2)
	if samples > 0 && bestDiff > int64(samples)*8 {
		return -1
	}
	return bestY
}

func sepDeliverableSpecs() []sepBundleSpec {
	return []sepBundleSpec{
		{
			DirName:      "01_pbs_linear_sop",
			RelPath:      "01-pbs-linear-sop.asterml",
			OperateClick: "调参",
			AdjustClick:  "2× 倍增",
			RawAsterML: func(_ map[string]string) string {
				return `---
id: sop-pbs-01
project: buffer-prep
title: 1× PBS 缓冲液配制与无菌分装 SOP
subtitle: 常规线性缓冲液配制方案 —— 顶层目的说明、检查清单、工作液计算器与安全旁注完整投影
scheduled_date: 2026-12-08
stage: planned
---

# 1× PBS 缓冲液配制与无菌分装 SOP

## 实验目的与试剂准备

配制 500 mL 1× 磷酸盐缓冲液（PBS，pH 7.35–7.45，25 °C），用于后续细胞传代洗涤与无菌冲洗；超纯水须提前经 Milli-Q 系统现取现用。

` + "```asterlab" + `
kind: checklist
id: chk-pbs-prep
schema: 1
title: 试剂与器具核查
items:
  - id: chk-1
    label: 10× PBS 母液（无菌、无沉淀）
    done: true
  - id: chk-2
    label: 500 mL 蓝盖玻璃瓶及磁力搅拌转子
    done: true
  - id: chk-3
    label: pH 计两点/三点校准（pH 4.00 / 7.00 / 10.01）
    done: false
` + "```" + `

#@ 母液量取与定容稀释 {#dilute}
- [ ] 向洁净 500 mL 蓝盖瓶加入超纯水约 400 mL
- [ ] 精确量取 10× PBS 母液 50.0 mL 加入瓶中，定容至 500 mL 并搅拌 ⏱ 5 min

> 混匀提示：定容前确保液面平静无气泡，避免凹液面读数偏低。

` + "```asterlab" + `
kind: calculator
id: calc-pbs-500
schema: 1
title: 1× PBS 工作液配液配方
mode: formula
rows:
  - key: vol_stock
    label: 10× PBS 储备液
    value: 50.0
    unit: mL
  - key: vol_water
    label: 超纯水定容体积
    value: 450.0
    unit: mL
  - key: vol_total
    label: 目标工作总体积
    value: 500.0
    unit: mL
` + "```" + `

#@ pH 校核与湿热灭菌 {#sterilize}
- [ ] 使用校准后 pH 计复测工作液，确认 pH 落在 7.35–7.45 范围
- [ ] 旋松蓝盖半圈并贴高压指示胶带，121 °C 湿热灭菌 ⏱ 20 min

> 安全红线：高压灭菌前严禁将蓝盖完全拧死，冷却至室温后再拧紧存放。

## 结论

冷却分装至 50 mL 离心管并于 4 °C 避尘保存；若用于原代敏感细胞，建议补做 0.22 µm 无菌滤过验证。
`
			},
		},
		{
			DirName:      "02_bca_protein_assay",
			RelPath:      "02-bca-protein-assay.asterml",
			OperateClick: "调参",
			AdjustClick:  "2× 倍增",
			RawAsterML: func(_ map[string]string) string {
				return `---
id: exp-bca-02
project: proteomics
title: BCA 蛋白定量与标准曲线测定
subtitle: RIPA 裂解上清定量方案（BSA 九点倍比稀释 + 96 孔板显色工作液配制）
scheduled_date: 2026-12-08
stage: planned
---

# BCA 蛋白定量与标准曲线测定

## 总体说明与标准品梯度设置

本实验采用增强型 BCA 法测定 4 组细胞裂解样本总蛋白浓度；所有待测样本与 BSA 标准品均设 3 孔技术复孔，空白孔扣除本底 OD562。

` + "```asterlab" + `
kind: group_table
id: grp-bca
schema: 1
title: BCA 实验分组
rows:
  - id: std
    name: BSA 标准品
    role: control
    condition: 标准曲线 0–2000 µg/mL
    independent_n: 3
  - id: smp_a
    name: 样本 A
    role: treatment
    condition: RIPA 裂解 1:5
    independent_n: 3
  - id: smp_b
    name: 样本 B
    role: treatment
    condition: RIPA 裂解 1:5
    independent_n: 3
` + "```" + `

#@ 标准品与 96 孔板排布 {#bca-layout}
- [ ] 配制 BSA 梯度标准品（0 – 2000 µg/mL），每孔加样 20 µL
- [ ] 待测裂解液按 1:5 预稀释后每孔加样 20 µL

> 计算原则：单孔工作液 200 µL，含 24 孔（8 梯度×3 复孔）+ 12 样品孔 = 36 孔，额外按 15% 配液余量备液。

` + "```asterlab" + `
kind: plate
id: plate-bca
schema: 1
title: A · BCA 96 孔板布局（A1–C8 标准品，D1–E6 样本）
format: 96
topology: plate
rows: 8
columns: 12
groups:
  std: [A1, A2, A3, B1, B2, B3, C1, C2, C3]
  smp_a: [D1, D2, D3, D4, D5, D6]
  smp_b: [E1, E2, E3, E4, E5, E6]
roles:
  H1: blank
  H2: blank
  H3: blank
` + "```" + `

#@ BCA 显色工作液配制与温育显色 {#bca-reagent}
- [ ] 按 Reagent A : Reagent B = 50 : 1 现用现配 BCA 工作液
- 每孔加入 200 µL BCA 工作液后 37 °C 避光孵育 ⏱ 30 min，于 562 nm 测定吸光度

` + "```asterlab" + `
kind: calculator
id: calc-bca-wr
schema: 1
title: BCA 工作液 A/B 配比计算（含 15% 余量）
mode: formula
rows:
  - key: vol_a
    label: BCA Reagent A 溶液
    value: 4.80
    unit: mL
  - key: vol_b
    label: BCA Reagent B 硫酸铜母液
    value: 96.0
    unit: µL
  - key: vol_total
    label: 工作液总配体积
    value: 4.90
    unit: mL
` + "```" + `

` + "```asterlab" + `
kind: param_table
id: pm-bca-read
schema: 1
title: 酶标仪检测参数
rows:
  - label: 测定波长
    value: 562
    unit: nm
  - label: 上样体积
    value: 20
    unit: uL
  - label: 温育时间
    value: 30
    unit: min
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-bca-od
schema: 1
title: B · 样本 OD562 与换算蛋白浓度
columns:
  - key: group
    label: 组别
    value_kind: text
  - key: value
    label: 蛋白浓度
    value_kind: number
    unit: mg/mL
rows:
  - group: std
    value: 1.000
    unit: mg/mL
  - group: smp_a
    value: 1.840
    unit: mg/mL
  - group: smp_b
    value: 2.310
    unit: mg/mL
` + "```" + `
`
			},
		},
		{
			DirName:      "03_cck8_timecourse",
			RelPath:      "03-cck8-timecourse.asterml",
			OperateClick: "编辑孔板",
			RawAsterML: func(assets map[string]string) string {
				return fmt.Sprintf(`---
id: exp-cck8-03
project: viability-kinetics
title: CCK-8 细胞增殖时间序列评价
subtitle: L929 成纤维细胞跨 24 h / 48 h / 72 h 增殖活性（OD450）与相差形态追踪
scheduled_date: 2026-12-08
stage: planned
---

# CCK-8 细胞增殖时间序列评价

## 实验设计摘要

评估支架浸提液在不同培养时点（24 h、48 h、72 h）对 L929 细胞增殖的影响；按 4 个独立培养板对应检测时点平行培养，避免反复进出孵箱污染。

`+"```asterlab"+`
kind: group_table
id: grp-cck8
schema: 1
title: L929 处理分组
rows:
  - id: ctrl
    name: 空白培养基
    role: control
    condition: DMEM 完全对照
    independent_n: 4
  - id: extract_50
    name: 50%% 浸提液
    role: treatment
    condition: 1:1 稀释浸提
    independent_n: 4
  - id: extract_100
    name: 100%% 浸提液
    role: treatment
    condition: 原液浸提
    independent_n: 4
`+"```"+`

`+"```asterlab"+`
kind: plate
id: plate-cck8
schema: 1
title: A · L929 增殖测定 96 孔板
format: 96
topology: plate
rows: 8
columns: 12
groups:
  ctrl: [B2, B3, B4, B5]
  extract_50: [C2, C3, C4, C5]
  extract_100: [D2, D3, D4, D5]
`+"```"+`

#@ 细胞接种与分时点加药 {#cck8-seed}
- [ ] 每孔接种 100 µL L929 细胞悬液（2×10³ cells/well），过夜贴壁
- [ ] 分别于 24 h、48 h、72 h 前加入 10 µL CCK-8 试剂，37 °C 显色 ⏱ 2 h

> 注意事项：加样时枪头斜贴孔壁缓慢注入，禁止产生气泡干扰 OD450 光程读数。

#@ 450 nm 酶标定量与相差显微记录 {#cck8-read}
- 测定 450 nm 吸光度并拍摄对应时间点 10× 明场汇合度图像

`+"```asterlab"+`
kind: data_table
id: dt-cck8
schema: 1
title: B · 跨时点 OD450 增殖曲线读数
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: value
    label: OD450
    value_kind: number
    unit: AU
rows:
  - timepoint: 72 h
    value: 1.418
    unit: AU
  - timepoint: 24 h
    value: 0.435
    unit: AU
  - timepoint: 48 h
    value: 0.892
    unit: AU
`+"```"+`

![[%s]]{t="24 h" aspect=square live=1 note="35%% 汇合"}
![[%s]]{t="48 h" aspect=square live=3 note="68%% 汇合"}
![[%s]]{t="72 h" aspect=square live=4 note="94%% 汇合"}

## 结论

L929 细胞在 24 h → 48 h → 72 h 呈稳定对数增殖（OD450 由 0.435 升至 1.418 AU），与相差显微汇合度变化一致。
`, assets["cck8_24h.png"], assets["cck8_48h.png"], assets["cck8_72h.png"])
			},
		},
		{
			DirName:      "04_western_blot",
			RelPath:      "04-western-blot.asterml",
			OperateClick: "调参",
			AdjustClick:  "2× 倍增",
			RawAsterML: func(assets map[string]string) string {
				return fmt.Sprintf(`---
id: exp-wb-04
project: signaling-pathway
title: Western Blot · p-AKT / GAPDH 磷酸化信号通路评价
subtitle: 巨噬细胞炎症刺激及抑制剂处理后的四泳道蛋白定性与归一化定量分析
scheduled_date: 2026-12-08
stage: planned
---

# Western Blot · p-AKT / GAPDH 磷酸化信号通路评价

## 泳道样本准备与内参策略

依据 BCA 定量结果将 4 组总蛋白配平至 2.0 µg/µL，每泳道等量上样 20 µg（10.0 µL）；同一 PVDF 膜同时孵育 p-AKT (60 kDa) 与内参 GAPDH (37 kDa)。

#@ 电泳转膜与一抗孵育 {#wb-run}
- [ ] 配制 10%% 分离胶与 5%% 浓缩胶，每泳道上样 10.0 µL
- [ ] 120 V 恒压 SDS-PAGE 电泳 ⏱ 75 min，随后 250 mA 湿转 90 min
- 5%% 脱脂奶粉室温封闭 60 min 后，4 °C 一抗摇床孵育过夜

> 曝光红线：同膜同时显影目的条带与内参，严禁跨膜不同曝光时间直接做比值对比。

`+"```asterlab"+`
kind: group
id: g-wb
schema: 1
name: WB Lanes
`+"```"+`

`+"```asterlab"+`
kind: sample
id: smp-wb-1
schema: 1
sample_id: Lane 1 · Ctrl
group_ref: g-wb
amount: {value: 10.0, unit: uL}
`+"```"+`

`+"```asterlab"+`
kind: sample
id: smp-wb-2
schema: 1
sample_id: Lane 2 · LPS
group_ref: g-wb
amount: {value: 10.0, unit: uL}
`+"```"+`

`+"```asterlab"+`
kind: sample
id: smp-wb-3
schema: 1
sample_id: Lane 3 · +InhA
group_ref: g-wb
amount: {value: 10.0, unit: uL}
`+"```"+`

`+"```asterlab"+`
kind: sample
id: smp-wb-4
schema: 1
sample_id: Lane 4 · +InhB
group_ref: g-wb
amount: {value: 10.0, unit: uL}
`+"```"+`

#@ 化学发光成像与灰度归一化 {#wb-quant}
- [ ] ECL 发光液避光反应 2 min 后采集条带灰度图像并导出定量比值

`+"```asterlab"+`
kind: data_table
id: dt-wb
schema: 1
title: B · p-AKT / GAPDH 归一化灰度比值
columns:
  - key: sample
    label: 泳道样本
    value_kind: text
  - key: value
    label: 归一化比值
    value_kind: number
rows:
  - sample: Lane 1 · Ctrl
    value: 0.240
  - sample: Lane 2 · LPS
    value: 0.940
  - sample: Lane 3 · +InhA
    value: 0.620
  - sample: Lane 4 · +InhB
    value: 0.360
`+"```"+`

![[%s]]{sample="Lane 1 · Ctrl" aspect=wide band=1 note="60 / 37 kDa"}
![[%s]]{sample="Lane 2 · LPS" aspect=wide band=4 note="60 / 37 kDa"}
![[%s]]{sample="Lane 3 · +InhA" aspect=wide band=3 note="60 / 37 kDa"}
![[%s]]{sample="Lane 4 · +InhB" aspect=wide band=2 note="60 / 37 kDa"}

## 结论

LPS 显著上调 p-AKT/GAPDH（0.240 → 0.940）；InhB 抑制效应强于 InhA（回落至 0.360）。
`, assets["wb_ctrl.png"], assets["wb_lps.png"], assets["wb_inha.png"], assets["wb_inhb.png"])
			},
		},
		{
			DirName:      "05_biofilm_dual_branch",
			RelPath:      "05-biofilm-dual-branch.asterml",
			OperateClick: "调参",
			AdjustClick:  "2× 倍增",
			RawAsterML: func(assets map[string]string) string {
				return fmt.Sprintf(`---
id: exp-biofilm-05
project: anti-biofilm
title: Biofilm assay · 材料抗生物膜双支路评价
subtitle: 金黄色葡萄球菌生物膜（96 孔板 CV 定量 + 共聚焦 CLSM 活/死菌成像）联合方案
scheduled_date: 2026-12-08
stage: planned
---

# Biofilm assay · 材料抗生物膜双支路评价

## 研究背景与实验分组设计

按四组独立生物学重复（n = 3）设计材料浸提液对成熟金黄色葡萄球菌生物膜的影响；结晶紫（CV）定量支路与共聚焦 CLSM 成像支路共享实验处理条件，但使用独立物理容器。

`+"```asterlab"+`
kind: group_table
id: grp-biofilm
schema: 1
title: 实验分组
rows:
  - id: hama
    name: HAMA
    role: control
    condition: 载体对照
    independent_n: 3
    technical_repeats: 3
  - id: van
    name: Van
    role: treatment
    condition: 单药处理
    independent_n: 3
    technical_repeats: 3
  - id: lys
    name: Lys
    role: treatment
    condition: 单药处理
    independent_n: 3
    technical_repeats: 3
  - id: vl
    name: Van + Lys
    role: synergy
    condition: 联合处理组
    independent_n: 3
    technical_repeats: 3
`+"```"+`

#@ 样本接种与独立容器分配 {#biofilm-prep}
- [ ] 制备金黄色葡萄球菌悬液（OD600 = 0.1 AU），按每孔 100 µL 接种 96 孔板并同步接种共聚焦皿
- 于 37 °C 静置成膜 ⏱ 48 h，建立成熟生物膜底座

> 样本单位红线：n = 3 独立生物重复；每组 4 孔技术复孔与 3 皿浸提用量共同汇总总配液体积，不混淆独立样本量。

`+"```asterlab"+`
kind: plate
id: plate-cv
schema: 1
title: A · CV 定量 96 孔板（B2–E5）
format: 96
topology: plate
rows: 8
columns: 12
groups:
  hama: [B2, B3, B4, B5]
  van: [C2, C3, C4, C5]
  lys: [D2, D3, D4, D5]
  vl: [E2, E3, E4, E5]
`+"```"+`

#@ 各组工作液精密配制与处理 {#biofilm-treat}
- 按每组（3 皿 × 1.0 mL + 6 孔 × 0.1 mL）× 1.20 余量精准配制 **4.32 mL** 工作液，避光作用 ⏱ 8 h

> 质量守恒核对：Van 21.6 µL 与 Lys 43.2 µL 为母液加样等分量，不与 4.32 mL 净总配体积做异构叠加。

`+"```asterlab"+`
kind: calculator
id: calc-biofilm
schema: 1
title: 各组工作液配方（含 20%% 余量）
mode: formula
rows:
  - key: vol_total
    label: 每组工作液目标总体积
    value: 4.32
    unit: mL
  - key: vol_van
    label: Van 20 µg/mL 母液加样
    value: 21.6
    unit: µL
  - key: vol_lys
    label: Lys 50 µg/mL 母液加样
    value: 43.2
    unit: µL
`+"```"+`

#@ 双支路检测与结果汇总 {#biofilm-readout}
- [ ] CV 支路：PBS 轻洗 3 次、甲醇固定、0.1%% 结晶紫染色并乙醇脱色测定 OD590
- [ ] CLSM 支路：SYTO-9 / PI 活死双染 15 min 后采集三维生物膜 Z-stack 图像

`+"```asterlab"+`
kind: data_table
id: dt-cv
schema: 1
title: B · 结晶紫定量 OD590
columns:
  - key: group
    label: 实验分组
    value_kind: text
  - key: value
    label: OD590
    value_kind: number
    unit: AU
rows:
  - group: hama
    value: 0.858
    unit: AU
  - group: van
    value: 0.422
    unit: AU
  - group: lys
    value: 0.577
    unit: AU
  - group: vl
    value: 0.203
    unit: AU
`+"```"+`

![[%s]]{group=hama aspect=square live=4 dead=1 note="18.4 µm"}
![[%s]]{group=van aspect=wide live=2 dead=2 note="10.2 µm"}
![[%s]]{group=lys aspect=square live=3 dead=2 note="13.1 µm"}
![[%s]]{group=vl aspect=tall live=1 dead=4 note="4.6 µm"}

## 结论

联合处理组（Van + Lys）在 CV 定量（0.203 AU）与 CLSM 膜厚度（4.6 µm）均低于各单药及 HAMA 对照组（是否协同需另行 CI 统计检验）。
`, assets["clsm_hama.png"], assets["clsm_van.png"], assets["clsm_lys.png"], assets["clsm_vl.png"])
			},
		},
	}
}

func TestExportSEPFinalDeliverableBundles(t *testing.T) {
	outRoot := os.Getenv("ASTERLAB_SEP_EXPORT_DIR")
	if outRoot == "" {
		t.Skip("set ASTERLAB_SEP_EXPORT_DIR=<dir> to generate full 5-protocol deliverables")
	}
	if err := os.MkdirAll(outRoot, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outRoot, err)
	}

	for _, spec := range sepDeliverableSpecs() {
		spec := spec
		t.Run(spec.DirName, func(t *testing.T) {
			bundleDir := filepath.Join(outRoot, spec.DirName)
			framesDir := filepath.Join(bundleDir, "frames")
			if err := os.MkdirAll(framesDir, 0o755); err != nil {
				t.Fatal(err)
			}

			vaultRoot := filepath.Join(t.TempDir(), "Vault_"+spec.DirName)
			v, err := vault.Open(vaultRoot)
			if err != nil {
				t.Fatalf("vault.Open: %v", err)
			}
			_ = v.SeedTemplates(defaultTemplateSeeds())

			// Import realistic synthetic biological assets into the production Vault.
			assetPaths := map[string]string{}
			assetInputs := []struct {
				name string
				mode string
				seed int
			}{
				{"cck8_24h.png", "brightfield", 0},
				{"cck8_48h.png", "brightfield", 1},
				{"cck8_72h.png", "brightfield", 2},
				{"wb_ctrl.png", "wb", 0},
				{"wb_lps.png", "wb", 1},
				{"wb_inha.png", "wb", 2},
				{"wb_inhb.png", "wb", 3},
				{"clsm_hama.png", "clsm", 0},
				{"clsm_van.png", "clsm", 1},
				{"clsm_lys.png", "clsm", 2},
				{"clsm_vl.png", "clsm", 3},
			}
			for _, ai := range assetInputs {
				rel, impErr := v.ImportAssetBytes(makeSyntheticBioImage(180, 120, ai.mode, ai.seed), ai.name)
				if impErr != nil {
					t.Fatalf("ImportAssetBytes(%s): %v", ai.name, impErr)
				}
				assetPaths[ai.name] = rel
			}

			src := spec.RawAsterML(assetPaths)
			if _, parseErr := asterdoc.Parse(src); parseErr != nil {
				t.Fatalf("%s failed asterdoc.Parse: %v", spec.RelPath, parseErr)
			}
			if err := asterdoc.WriteFileAtomic(filepath.Join(vaultRoot, spec.RelPath), []byte(src)); err != nil {
				t.Fatalf("WriteFileAtomic: %v", err)
			}
			if err := asterdoc.WriteFileAtomic(filepath.Join(bundleDir, "protocol.asterml"), []byte(src)); err != nil {
				t.Fatalf("write protocol.asterml: %v", err)
			}

			sh := &shell.Shell{TodayDate: "2026-12-08", SelectedDate: "2026-12-08"}
			a := &app{shell: sh}
			if err := a.initVaultWorkspace(vaultRoot); err != nil {
				t.Fatalf("initVaultWorkspace: %v", err)
			}
			sh.RenderTabContent = a.renderVaultTabContent
			sh.EnsureTabs()
			sh.OpenFileInPane(sh.ActivePaneID, spec.RelPath, spec.DirName, shell.ModeEdit, true)

			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				sh.RenderSplitView()
			}, 1360, 900)

			frameSeq := 0
			snapFrame := func(repeat int) {
				tt.Frame()
				for k := 0; k < 2 && tt.FrameRequested(); k++ {
					tt.Frame()
				}
				img := tt.Image()
				if img == nil {
					return
				}
				for r := 0; r < repeat; r++ {
					frameSeq++
					savePNG(t, filepath.Join(framesDir, fmt.Sprintf("f_%03d.png", frameSeq)), img)
				}
			}

			// 1. Edit mode (initial production AsterML Live editor)
			snapFrame(4)
			savePNG(t, filepath.Join(bundleDir, "edit_mode_desktop_1360x900.png"), tt.Image())
			if ld0, err0 := a.docStore.Open(spec.RelPath); err0 == nil {
				for _, line := range strings.Split(ld0.Source, "\n") {
					if strings.ContainsRune(line, '\ufffd') {
						t.Fatalf("BEFORE edit keystrokes found FFFD: %q", line)
					}
				}
			}

			// Interactive keystrokes in Edit mode (records genuine caret typing + undo)
			if _, ok := tt.Find("科学笔记正文"); ok {
				if err := tt.Click("科学笔记正文"); err == nil {
					snapFrame(2)
					tt.Type("#")
					snapFrame(1)
					tt.Key(ui.Cmd, ui.KeyZ)
					snapFrame(2)
				}
			}
			if ld1, err1 := a.docStore.Open(spec.RelPath); err1 == nil {
				for _, line := range strings.Split(ld1.Source, "\n") {
					if strings.ContainsRune(line, '\ufffd') {
						t.Fatalf("AFTER edit Type('#')+Ctrl+Z found FFFD in ld.Source: %q", line)
					}
				}
			}

			// 2. Manuscript mode + Full Stitched Long Screenshot
			if err := tt.Click("更多文档操作"); err != nil {
				t.Fatalf("%s open more menu for manuscript: %v", spec.DirName, err)
			}
			snapFrame(2)
			if err := tt.Click("出版 / 手稿预览"); err != nil {
				t.Fatalf("%s click 出版 / 手稿预览: %v", spec.DirName, err)
			}
			snapFrame(5)
			for _, txt := range tt.Texts() {
				if strings.ContainsRune(txt, '\ufffd') {
					t.Fatalf("found U+FFFD in rendered text: %q", txt)
				}
			}
			captureFullScrollPNG(t, tt, 1360, 900, filepath.Join(bundleDir, "manuscript_full_desktop_1360.png"))

			// Record smooth scroll motion frames for the interactive video
			ptScroll := ui.Point{X: 680, Y: 450}
			for s := 0; s < 3; s++ {
				tt.Scroll(ptScroll, 0, 260)
				snapFrame(2)
			}
			for s := 0; s < 3; s++ {
				tt.Scroll(ptScroll, 0, -260)
				snapFrame(2)
			}

			// 3. Density toggling & Operate overlay screenshot (via real UI buttons)
			if _, ok := tt.Find("微缩"); ok {
				_ = tt.Click("微缩")
				snapFrame(3)
				if _, okExp := tt.Find("展开"); okExp {
					_ = tt.Click("展开")
					snapFrame(2)
				}
				if _, okCmp := tt.Find("紧凑"); okCmp {
					_ = tt.Click("紧凑")
					snapFrame(3)
				}
			}
			if spec.OperateClick != "" {
				// Find target trigger inside viewport (scrolling down if needed)
				if _, okOp := tt.Find(spec.OperateClick); !okOp {
					for s := 0; s < 6; s++ {
						tt.Scroll(ptScroll, 0, 280)
						tt.Frame()
						if _, okOp = tt.Find(spec.OperateClick); okOp {
							break
						}
					}
				}
				if err := tt.Click(spec.OperateClick); err == nil {
					snapFrame(3)
					if spec.AdjustClick != "" {
						if _, hasAdj := tt.Find(spec.AdjustClick); hasAdj {
							_ = tt.Click(spec.AdjustClick)
							snapFrame(3)
						}
					}
					savePNG(t, filepath.Join(bundleDir, "manuscript_density_operate_1360x900.png"), tt.Image())
					if _, hasDone := tt.Find("完成"); hasDone {
						_ = tt.Click("完成")
						snapFrame(2)
					}
				}
			}
			if _, statErr := os.Stat(filepath.Join(bundleDir, "manuscript_density_operate_1360x900.png")); statErr != nil {
				savePNG(t, filepath.Join(bundleDir, "manuscript_density_operate_1360x900.png"), tt.Image())
			}

			// 4. Run / Execution mode (`实验`) + live observation entry
			if err := tt.Click("实验"); err != nil {
				t.Fatalf("%s click 实验: %v", spec.DirName, err)
			}
			snapFrame(4)
			if _, hasTail := tt.Find("实验空白补记区"); hasTail {
				if err := tt.Click("实验空白补记区"); err == nil {
					snapFrame(2)
					tt.Type("Verified buffer / instrument setup prior to start.")
					snapFrame(2)
					if _, hasBtn := tt.Find("写入实验记录"); hasBtn {
						_ = tt.Click("写入实验记录")
						snapFrame(3)
					}
				}
			}
			savePNG(t, filepath.Join(bundleDir, "run_mode_desktop_1360x900.png"), tt.Image())

			// Persist updated disk snapshot cleanly after Run observation too if mutated, keeping protocol.asterml as initial baseline
			diskAfter, _ := os.ReadFile(v.AbsPath(spec.RelPath))
			if strings.TrimSpace(string(diskAfter)) == "" {
				t.Fatalf("%s disk .asterml became empty", spec.DirName)
			}

			// 5. Mobile viewport (`402x874`) in Manuscript mode via real production renderVaultTabContent
			shMob := &shell.Shell{TodayDate: "2026-12-08", SelectedDate: "2026-12-08"}
			aMob := &app{shell: shMob}
			if err := aMob.initVaultWorkspace(vaultRoot); err != nil {
				t.Fatalf("mobile initVaultWorkspace: %v", err)
			}
			shMob.RenderTabContent = aMob.renderVaultTabContent
			shMob.EnsureTabs()
			shMob.OpenFileInPane(shMob.ActivePaneID, spec.RelPath, spec.DirName, shell.ModeManuscript, true)
			ttMob := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(theme.LightTheme())
				shMob.RenderSplitView()
			}, 402, 874)
			ttMob.Frame()
			for k := 0; k < 4 && ttMob.FrameRequested(); k++ {
				ttMob.Frame()
			}
			savePNG(t, filepath.Join(bundleDir, "mobile_402x874.png"), ttMob.Image())

			t.Logf("EXPORTED %s: bundle=%s frames=%d", spec.DirName, bundleDir, frameSeq)
		})
	}
}
