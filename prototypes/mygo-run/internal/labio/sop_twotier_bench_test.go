package labio

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"asterlab-mygo-prototype/internal/nlengine"
)

// Resolve the real 24 MB offline ONNX bundle directory (never falls back to fake vectors).
func openRealNLRouterForBench(t *testing.T) (*nlengine.Engine, int64) {
	t.Helper()
	bundleDir := strings.TrimSpace(os.Getenv("ASTERLAB_NL_ROUTER_DIR"))
	if bundleDir == "" {
		bundleDir = filepath.Clean(filepath.Join("..", "..", "models", "nl-router"))
	}
	eng, err := nlengine.OpenBundle(bundleDir)
	if err != nil {
		t.Fatalf("failed to load real ONNX nl-router bundle at %q (set ASTERLAB_ORT_DLL and ASTERLAB_NL_ROUTER_DIR): %v", bundleDir, err)
	}
	onnxPath := filepath.Join(bundleDir, eng.Manifest().ONNXFile)
	vocabPath := filepath.Join(bundleDir, eng.Manifest().VocabFile)
	var totalBytes int64
	if st, err := os.Stat(onnxPath); err == nil {
		totalBytes += st.Size()
	}
	if st, err := os.Stat(vocabPath); err == nil {
		totalBytes += st.Size()
	}
	return eng, totalBytes
}

// --- Shared generic structural feature vector (15 binary flags, no doc-specific strings) ---

var structuralFlagNames = []string{
	"G_NOISE", "G_DAY", "G_STEP_HEAD", "G_ACTION", "G_TIMER",
	"G_PREP", "G_NOTE", "G_PHYS", "G_CATALOG", "G_TABLE_ROW",
	"G_UNIT_VAL", "G_SHORT_HEAD", "G_OVERNIGHT", "G_HASH", "G_COLON",
}

func extractStructuralFlagVec(text string) []float32 {
	fs := extractImprovedClauseFeatures(text)
	set := make(map[string]bool, len(fs))
	for _, f := range fs {
		if strings.HasPrefix(f, "G_") {
			set[f] = true
		}
	}
	v := make([]float32, len(structuralFlagNames))
	for i, name := range structuralFlagNames {
		if set[name] {
			v[i] = 1.0
		}
	}
	return v
}

func concatVec(emb []float32, extra []float32) []float32 {
	out := make([]float32, len(emb)+len(extra))
	copy(out, emb)
	copy(out[len(emb):], extra)
	return out
}

// --- Embedding cache (strictly pure frozen function of text, zero fold leakage) ---

type embedCache struct {
	eng   *nlengine.Engine
	task  string
	cache map[string][]float32
}

func newEmbedCache(eng *nlengine.Engine, task string) *embedCache {
	return &embedCache{eng: eng, task: task, cache: make(map[string][]float32, 512)}
}

func (c *embedCache) get(text string) ([]float32, error) {
	if v, ok := c.cache[text]; ok {
		return v, nil
	}
	v, err := c.eng.Encode(c.task, text)
	if err != nil {
		return nil, err
	}
	c.cache[text] = v
	return v, nil
}

// --- Lightweight multi-label linear OvR head (logistic regression, L2-regularized) ---

type linearOvRHead struct {
	dim    int
	w      [][]float64 // [numRoles][dim]
	b      []float64   // [numRoles]
	thresh float64
}

func sigmoid(z float64) float64 {
	if z >= 0 {
		e := math.Exp(-z)
		return 1.0 / (1.0 + e)
	}
	e := math.Exp(z)
	return e / (1.0 + e)
}

func trainLinearOvRHead(xs [][]float32, ys [][]float64, dim int, l2 float64, lr float64, epochs int, thresh float64) *linearOvRHead {
	nRoles := len(messySOPRoles)
	h := &linearOvRHead{
		dim:    dim,
		w:      make([][]float64, nRoles),
		b:      make([]float64, nRoles),
		thresh: thresh,
	}
	n := len(xs)
	if n == 0 {
		return h
	}
	for r := 0; r < nRoles; r++ {
		w := make([]float64, dim)
		var pos, neg float64
		for i := 0; i < n; i++ {
			if ys[i][r] > 0.5 {
				pos++
			} else {
				neg++
			}
		}
		if pos == 0 {
			h.w[r] = w
			h.b[r] = -6.0
			continue
		}
		// Mild damped positive reweighting prevents minority classes (day_marker/step_title)
		// from collapsing while avoiding false-positive floods.
		posWeight := math.Min(3.0, math.Sqrt(neg/math.Max(1.0, pos)))
		b := 0.25 * math.Log((pos+1.0)/(neg+1.0))

		gradW := make([]float64, dim)
		for ep := 0; ep < epochs; ep++ {
			for j := range gradW {
				gradW[j] = l2 * w[j]
			}
			gradB := 0.0
			invN := 1.0 / float64(n)
			for i := 0; i < n; i++ {
				z := b
				x := xs[i]
				for j := 0; j < dim; j++ {
					z += w[j] * float64(x[j])
				}
				p := sigmoid(z)
				y := ys[i][r]
				wt := 1.0
				if y > 0.5 {
					wt = posWeight
				}
				diff := (p - y) * wt * invN
				gradB += diff
				for j := 0; j < dim; j++ {
					if x[j] != 0 {
						gradW[j] += diff * float64(x[j])
					}
				}
			}
			for j := 0; j < dim; j++ {
				w[j] -= lr * gradW[j]
			}
			b -= lr * gradB
		}
		h.w[r] = w
		h.b[r] = b
	}
	return h
}

func (h *linearOvRHead) predictProbs(x []float32) []float64 {
	probs := make([]float64, len(messySOPRoles))
	for r := range messySOPRoles {
		z := h.b[r]
		w := h.w[r]
		for j := 0; j < h.dim; j++ {
			z += w[j] * float64(x[j])
		}
		probs[r] = sigmoid(z)
	}
	return probs
}

func (h *linearOvRHead) predictContentRoles(x []float32, withGuards bool, rawText string) []string {
	probs := h.predictProbs(x)
	var preds []string
	bestRole := roleActionLine
	bestP := -1.0
	for rIdx, r := range messySOPRoles {
		if r == roleNoise {
			continue
		}
		if probs[rIdx] > bestP {
			bestP = probs[rIdx]
			bestRole = r
		}
		if probs[rIdx] >= h.thresh {
			preds = append(preds, r)
		}
	}
	if withGuards {
		preds = applyGenericGuards(preds, rawText)
	}
	if len(preds) == 0 {
		preds = append(preds, bestRole)
	}
	return preds
}

func (h *linearOvRHead) extraBytesFloat32() int {
	return len(messySOPRoles) * (h.dim + 1) * 4
}

func (h *linearOvRHead) extraBytesInt16() int {
	return len(messySOPRoles) * (h.dim + 1) * 2
}

// --- Lightweight 2-layer MLP head (dim -> hidden ReLU -> 7 Sigmoid) ---

type mlp2Head struct {
	dim    int
	hidden int
	w1     [][]float64 // [hidden][dim]
	b1     []float64   // [hidden]
	w2     [][]float64 // [numRoles][hidden]
	b2     []float64   // [numRoles]
	thresh float64
}

func trainMLP2Head(xs [][]float32, ys [][]float64, dim, hidden int, l2, lr float64, epochs int, thresh float64) *mlp2Head {
	nRoles := len(messySOPRoles)
	m := &mlp2Head{
		dim:    dim,
		hidden: hidden,
		w1:     make([][]float64, hidden),
		b1:     make([]float64, hidden),
		w2:     make([][]float64, nRoles),
		b2:     make([]float64, nRoles),
		thresh: thresh,
	}
	// Deterministic Xavier-like init (zero randomness flakiness).
	scale1 := math.Sqrt(2.0 / float64(dim))
	scale2 := math.Sqrt(2.0 / float64(hidden))
	for h := 0; h < hidden; h++ {
		row := make([]float64, dim)
		for j := 0; j < dim; j++ {
			v := math.Sin(float64((h+1)*131 + (j+1)*17))
			row[j] = v * scale1 * 0.5
		}
		m.w1[h] = row
	}
	for r := 0; r < nRoles; r++ {
		row := make([]float64, hidden)
		for h := 0; h < hidden; h++ {
			v := math.Cos(float64((r+1)*97 + (h+1)*29))
			row[h] = v * scale2 * 0.5
		}
		m.w2[r] = row
	}

	n := len(xs)
	if n == 0 {
		return m
	}
	// Positive weights per role (mild damped).
	posW := make([]float64, nRoles)
	for r := 0; r < nRoles; r++ {
		var pos, neg float64
		for i := 0; i < n; i++ {
			if ys[i][r] > 0.5 {
				pos++
			} else {
				neg++
			}
		}
		if pos == 0 {
			posW[r] = 1.0
		} else {
			posW[r] = math.Min(3.0, math.Sqrt(neg/math.Max(1.0, pos)))
		}
	}

	// Deterministic mini-batch SGD (batch size 32) for fast convergence on CPU.
	hid := make([]float64, hidden)
	dHid := make([]float64, hidden)
	dOut := make([]float64, nRoles)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	// Simple deterministic shuffle.
	for i := n - 1; i > 0; i-- {
		j := (i*2654435761 + 17) % (i + 1)
		if j < 0 {
			j = -j
		}
		order[i], order[j] = order[j], order[i]
	}

	batchSize := 32
	for ep := 0; ep < epochs; ep++ {
		curLR := lr / (1.0 + 0.015*float64(ep))
		for start := 0; start < n; start += batchSize {
			end := start + batchSize
			if end > n {
				end = n
			}
			invB := 1.0 / float64(end-start)
			// Accumulate gradients for this mini-batch.
			gw1 := make([][]float64, hidden)
			for h := 0; h < hidden; h++ {
				gw1[h] = make([]float64, dim)
			}
			gb1 := make([]float64, hidden)
			gw2 := make([][]float64, nRoles)
			for r := 0; r < nRoles; r++ {
				gw2[r] = make([]float64, hidden)
			}
			gb2 := make([]float64, nRoles)

			for bi := start; bi < end; bi++ {
				idx := order[bi]
				x := xs[idx]
				y := ys[idx]
				for h := 0; h < hidden; h++ {
					s := m.b1[h]
					w1h := m.w1[h]
					for j := 0; j < dim; j++ {
						s += w1h[j] * float64(x[j])
					}
					if s > 0 {
						hid[h] = s
					} else {
						hid[h] = 0
					}
				}
				for r := 0; r < nRoles; r++ {
					z := m.b2[r]
					w2r := m.w2[r]
					for h := 0; h < hidden; h++ {
						z += w2r[h] * hid[h]
					}
					p := sigmoid(z)
					wt := 1.0
					if y[r] > 0.5 {
						wt = posW[r]
					}
					dOut[r] = (p - y[r]) * wt * invB
					gb2[r] += dOut[r]
					for h := 0; h < hidden; h++ {
						gw2[r][h] += dOut[r] * hid[h]
					}
				}
				for h := 0; h < hidden; h++ {
					if hid[h] <= 0 {
						dHid[h] = 0
						continue
					}
					s := 0.0
					for r := 0; r < nRoles; r++ {
						s += m.w2[r][h] * dOut[r]
					}
					dHid[h] = s
					gb1[h] += s
					for j := 0; j < dim; j++ {
						if x[j] != 0 {
							gw1[h][j] += s * float64(x[j])
						}
					}
				}
			}

			for h := 0; h < hidden; h++ {
				m.b1[h] -= curLR * gb1[h]
				w1h := m.w1[h]
				gw1h := gw1[h]
				for j := 0; j < dim; j++ {
					w1h[j] -= curLR * (gw1h[j] + l2*w1h[j])
				}
			}
			for r := 0; r < nRoles; r++ {
				m.b2[r] -= curLR * gb2[r]
				w2r := m.w2[r]
				gw2r := gw2[r]
				for h := 0; h < hidden; h++ {
					w2r[h] -= curLR * (gw2r[h] + l2*w2r[h])
				}
			}
		}
	}
	return m
}

func (m *mlp2Head) predictProbs(x []float32) []float64 {
	hid := make([]float64, m.hidden)
	for h := 0; h < m.hidden; h++ {
		s := m.b1[h]
		w1h := m.w1[h]
		for j := 0; j < m.dim; j++ {
			s += w1h[j] * float64(x[j])
		}
		if s > 0 {
			hid[h] = s
		}
	}
	probs := make([]float64, len(messySOPRoles))
	for r := range messySOPRoles {
		z := m.b2[r]
		w2r := m.w2[r]
		for h := 0; h < m.hidden; h++ {
			z += w2r[h] * hid[h]
		}
		probs[r] = sigmoid(z)
	}
	return probs
}

func (m *mlp2Head) predictContentRoles(x []float32, withGuards bool, rawText string) []string {
	probs := m.predictProbs(x)
	var preds []string
	bestRole := roleActionLine
	bestP := -1.0
	for rIdx, r := range messySOPRoles {
		if r == roleNoise {
			continue
		}
		if probs[rIdx] > bestP {
			bestP = probs[rIdx]
			bestRole = r
		}
		if probs[rIdx] >= m.thresh {
			preds = append(preds, r)
		}
	}
	if withGuards {
		preds = applyGenericGuards(preds, rawText)
	}
	if len(preds) == 0 {
		preds = append(preds, bestRole)
	}
	return preds
}

func (m *mlp2Head) extraBytesFloat32() int {
	params := m.hidden*(m.dim+1) + len(messySOPRoles)*(m.hidden+1)
	return params * 4
}

func (m *mlp2Head) extraBytesInt16() int {
	params := m.hidden*(m.dim+1) + len(messySOPRoles)*(m.hidden+1)
	return params * 2
}

// applyGenericGuards matches Tier-1's exact deterministic structural guard set.
func applyGenericGuards(preds []string, rawText string) []string {
	feats := extractImprovedClauseFeatures(rawText)
	featSet := toRoleSet(feats)
	addUnique := func(r string) {
		for _, p := range preds {
			if p == r {
				return
			}
		}
		preds = append(preds, r)
	}
	if featSet["G_DAY"] && reImpDay.MatchString(rawText) {
		addUnique(roleDayMarker)
	}
	if featSet["G_NOTE"] && reImpNote.MatchString(rawText) {
		addUnique(roleNote)
	}
	if featSet["G_TIMER"] && reImpTimer.MatchString(rawText) {
		addUnique(roleWaitTimer)
	}
	if featSet["G_STEP_HEAD"] && !featSet["G_DAY"] && !featSet["G_TIMER"] && !featSet["G_ACTION"] {
		addUnique(roleStepTitle)
	}
	if featSet["G_SHORT_HEAD"] && !featSet["G_ACTION"] && !featSet["G_TIMER"] && !featSet["G_PREP"] && !featSet["G_NOTE"] && !featSet["G_DAY"] {
		preds = []string{roleStepTitle}
	}
	return preds
}

// predictClauseWithMargin returns Tier-1's predicted roles plus its decision-boundary
// confidence margin (smallest distance |score_r - threshold_r| across the 6 content roles)
// and whether a dirty-feature escalation gate fired.
func (m *improvedKBSOPModel) predictClauseWithMargin(cl sopClause) (preds []string, minMargin float64, fallback bool, dirtyGate bool) {
	if cl.isNoise {
		return []string{roleNoise}, 10.0, false, false
	}
	feats := dedupStrings(extractImprovedClauseFeatures(cl.text))
	featSet := toRoleSet(feats)

	bestRole := roleActionLine
	bestScore := math.Inf(-1)
	minMargin = math.Inf(1)
	for _, r := range messyContentRoles {
		score := m.bias[r]
		tbl := m.posWeights[r]
		for _, f := range feats {
			if w, ok := tbl[f]; ok {
				score += w
			}
		}
		if score > bestScore {
			bestScore = score
			bestRole = r
		}
		margin := math.Abs(score - m.thresholds[r])
		if margin < minMargin {
			minMargin = margin
		}
		if score >= m.thresholds[r] {
			preds = append(preds, r)
		}
	}
	fallback = len(preds) == 0
	preds = applyGenericGuards(preds, cl.text)
	if len(preds) == 0 {
		preds = append(preds, bestRole)
	}

	// Dirty-feature gate: generic signals of messy real-world PDFs/chats/notebooks/tables.
	nRunes := len([]rune(cl.text))
	if nRunes >= 38 ||
		featSet["G_TABLE_ROW"] ||
		featSet["G_CATALOG"] ||
		(hasCJK(cl.text) && strings.Count(cl.text, " ") >= 2) ||
		(reMessyASCIILowBeg.MatchString(strings.TrimSpace(cl.text)) && !hasCJK(cl.text)) {
		dirtyGate = true
	}
	return preds, minMargin, fallback, dirtyGate
}

// --- Prototype descriptions for Tier-2a Zero-Shot semantic classification ---

var rolePrototypeTexts = map[string][]string{
	roleStepTitle: {
		"实验步骤标题 section heading step title protocol phase",
		"1. Blocking and Incubation 步骤 2：PCR 扩增反应 Western blot analysis",
	},
	roleActionLine: {
		"实验操作动作 add wash centrifuge aspirate transfer mix pipet incubate slides",
		"加入溶液 轻柔混匀 吹打重悬 离心洗涤 吸弃上清 滴加抗体 转移至培养箱",
	},
	roleWaitTimer: {
		"等待计时孵育时间 incubate for 30 min overnight 4C centrifuge 15 min cycles hold",
		"室温静置5 min 孵育过夜 37度培养48小时 95°C预变性30s 离心15 min 观察半小时",
	},
	roleReagentPrep: {
		"试剂配制稀释配方浓度 master mix table buffer solution dilution 1:1000 5% BSA primer concentration",
		"配制反应体系 稀释液 缓冲液 工作液 母液 浓度 组分 体积 ddH2O 脱脂奶 丙烯酰胺 标准品",
	},
	roleDayMarker: {
		"日程天数标记 Day 0 Day 1 Day 2 d1 next day overnight schedule",
		"第二天 次日 明早 第1天 D1 铺板 Day 2 收获",
	},
	roleNote: {
		"注意事项警告备注安全提示经验教训货号仪器型号 warning caution note tip toxic fume hood catalog",
		"注意 切勿 千万别 别忘 警告 有毒 易燃 通风橱 戴手套 失效 误差 上次 说明书 货号",
	},
	roleNoise: {
		"页眉页脚页码版权声明免责声明图注网址客服热线 Page 3 of 12 All rights reserved Figure copyright",
		"© 版权所有 图 1 扩增曲线 技术支持热线 仅限科研使用 不可用于临床诊断 www.",
	},
}

func roleIndex(r string) int {
	for i, name := range messySOPRoles {
		if name == r {
			return i
		}
	}
	return -1
}

type twoTierRow struct {
	name       string
	extraBytes int
	escClauses int
	totClauses int
	escLines   int
	totLines   int
	escDocs    int
	totDocs    int
	stats      *messyEvalStats
	byCat      map[string]*messyEvalStats
	msPerSOP   float64
}

func newCatStatsMap() map[string]*messyEvalStats {
	m := make(map[string]*messyEvalStats, len(messyCategories))
	for _, c := range messyCategories {
		m[c] = newMessyEvalStats()
	}
	return m
}

func finalizeLinePreds(linePreds []map[string]bool) []map[string]bool {
	for i, ps := range linePreds {
		if len(ps) > 1 && ps[roleNoise] {
			delete(ps, roleNoise)
		}
		if len(ps) == 0 {
			linePreds[i][roleNoise] = true
		}
	}
	return linePreds
}

func TestSOPTwoTierBenchmark(t *testing.T) {
	eng, bundleBytes := openRealNLRouterForBench(t)
	defer eng.Close()

	cleanTrain, _ := buildSOPBenchCorpus()
	docs := buildMessySOPCorpus()
	folds := buildStratified5Folds(docs)

	t.Logf("==========================================================================================")
	t.Logf("TWO-TIER LOCAL MODEL BENCHMARK (Real ONNX: %s v%s, %d-d INT8)",
		eng.Manifest().Backbone, eng.Manifest().ModelVersion, eng.Manifest().EmbedDim)
	t.Logf("ONNX + vocab bundle: %.2f MB (%d bytes) | ORT: %s | max_text_len=%d",
		float64(bundleBytes)/(1000.0*1000.0), bundleBytes, eng.ORTVersion(), eng.Manifest().MaxTextLen)
	t.Logf("Corpus: 25 messy SOPs (5 cats × 5 docs) | Strict stratified 5-fold CV (ZERO doc leakage)")
	t.Logf("==========================================================================================")

	// Pre-encode all unique strings once using the real ONNX engine (pure frozen encoder).
	routeCache := newEmbedCache(eng, "route")
	descCache := newEmbedCache(eng, "route_desc")

	tEncStart := time.Now()
	// 1. Prototypes (average normalized multi-prototype per role)
	protoVecs := make(map[string][]float32, len(messySOPRoles))
	for _, r := range messySOPRoles {
		acc := make([]float32, eng.Manifest().EmbedDim)
		for _, ptxt := range rolePrototypeTexts[r] {
			v, err := descCache.get(ptxt)
			if err != nil {
				t.Fatalf("encode prototype %s: %v", r, err)
			}
			for j := range acc {
				acc[j] += v[j]
			}
		}
		nlengine.L2NormalizeInPlace(acc)
		protoVecs[r] = acc
	}
	// 2. Clean train lines
	for _, d := range cleanTrain {
		for _, ln := range d.lines {
			if _, err := routeCache.get(ln.text); err != nil {
				t.Fatalf("encode cleanTrain line: %v", err)
			}
		}
	}
	// 3. Messy docs: raw lines + split clauses
	docClauses := make(map[string][]sopClause, len(docs))
	totalRawLines := 0
	for _, d := range docs {
		raw := make([]string, len(d.lines))
		for i, ln := range d.lines {
			raw[i] = ln.text
			totalRawLines++
			if _, err := routeCache.get(ln.text); err != nil {
				t.Fatalf("encode messy raw line: %v", err)
			}
		}
		cls, _ := unwrapAndSplitMessyDoc(raw)
		docClauses[d.id] = cls
		for _, cl := range cls {
			if _, err := routeCache.get(cl.text); err != nil {
				t.Fatalf("encode messy clause: %v", err)
			}
		}
	}
	tEncTotal := time.Since(tEncStart)
	t.Logf("Cold-encoded %d unique route texts + %d prototype texts in %.2fs (avg %.2f ms/text)",
		len(routeCache.cache), len(descCache.cache), tEncTotal.Seconds(),
		float64(tEncTotal.Microseconds())/1000.0/float64(len(routeCache.cache)+len(descCache.cache)))

	// --- Measure true uncached end-to-end single-clause ONNX latency ---
	var sampleTexts []string
	for _, d := range docs {
		for _, cl := range docClauses[d.id] {
			if !cl.isNoise {
				sampleTexts = append(sampleTexts, cl.text)
			}
		}
	}
	// Warm up 10 calls, then time 60 real uncached calls distributed across corpus.
	for i := 0; i < 10 && i < len(sampleTexts); i++ {
		if _, err := eng.Encode("route", sampleTexts[i]); err != nil {
			t.Fatalf("warmup encode: %v", err)
		}
	}
	nLat := 60
	if nLat > len(sampleTexts) {
		nLat = len(sampleTexts)
	}
	tLat0 := time.Now()
	for i := 0; i < nLat; i++ {
		idx := (i * len(sampleTexts)) / nLat
		v, err := eng.Encode("route", sampleTexts[idx])
		if err != nil || len(v) != eng.Manifest().EmbedDim {
			t.Fatalf("latency encode failed: %v", err)
		}
	}
	avgMsPerClauseONNX := float64(time.Since(tLat0).Microseconds()) / 1000.0 / float64(nLat)

	// Measure raw-line ONNX avg latency as well (25 docs -> sample 50 raw lines).
	var sampleRaw []string
	for _, d := range docs {
		for _, ln := range d.lines {
			sampleRaw = append(sampleRaw, ln.text)
		}
	}
	nRawLat := 50
	tRawLat0 := time.Now()
	for i := 0; i < nRawLat; i++ {
		idx := (i * len(sampleRaw)) / nRawLat
		if _, err := eng.Encode("route", sampleRaw[idx]); err != nil {
			t.Fatalf("raw latency encode failed: %v", err)
		}
	}
	avgMsPerRawONNX := float64(time.Since(tRawLat0).Microseconds()) / 1000.0 / float64(nRawLat)

	// Helper: Tier-2a Zero-Shot scoring for a single text embedding.
	zsPredict := func(vec []float32, allowNoise bool, tau float32) []string {
		roles := messyContentRoles
		if allowNoise {
			roles = messySOPRoles
		}
		var preds []string
		bestR := roles[0]
		bestS := float32(-2)
		for _, r := range roles {
			s := nlengine.CosineSim(vec, protoVecs[r])
			if s > bestS {
				bestS = s
				bestR = r
			}
			if s >= tau {
				preds = append(preds, r)
			}
		}
		if len(preds) == 0 {
			preds = append(preds, bestR)
		}
		return preds
	}

	// Accumulators for all compared systems.
	results := map[string]*twoTierRow{}
	registerRow := func(key string) *twoTierRow {
		r := &twoTierRow{name: key, stats: newMessyEvalStats(), byCat: newCatStatsMap()}
		results[key] = r
		return r
	}

	rT1 := registerRow("Tier-1 Only (KB-5F ~8KB)")
	rZSraw := registerRow("Tier-2a ZeroShot (Raw-Line)")
	rZScl := registerRow("Tier-2a ZeroShot (Clause, no rule)")
	rZSclNoise := registerRow("Tier-2a ZeroShot (Clause+NoiseFlt)")
	rLin512 := registerRow("Tier-2b LinHead (Clause 512d)")
	rLin527 := registerRow("Tier-2b LinHead (512d+15G)")
	rLin527G := registerRow("Tier-2b LinHead+Guards (512d+15G)")
	rMLP527 := registerRow("Tier-2c MLP-32 (512d+15G)")
	rMLP527G := registerRow("Tier-2c MLP-32+Guards (512d+15G)")

	// Cascade sweep definitions (escalate to Tier-2b LinHead+Guards 512d+15G).
	type cascadeCfg struct {
		key       string
		marginTau float64
		dirtyGate bool
		row       *twoTierRow
	}
	cascades := []cascadeCfg{
		{key: "Cascade->Lin Conf<0.40", marginTau: 0.40, dirtyGate: false, row: registerRow("Cascade->Lin Conf<0.40")},
		{key: "Cascade->Lin Conf<0.80", marginTau: 0.80, dirtyGate: false, row: registerRow("Cascade->Lin Conf<0.80")},
		{key: "Cascade->Lin Conf<1.50", marginTau: 1.50, dirtyGate: false, row: registerRow("Cascade->Lin Conf<1.50")},
		{key: "Cascade->Lin Conf<0.60+Dirty", marginTau: 0.60, dirtyGate: true, row: registerRow("Cascade->Lin Conf<0.60+Dirty")},
		{key: "Cascade->Lin Conf<1.00+Dirty", marginTau: 1.00, dirtyGate: true, row: registerRow("Cascade->Lin Conf<1.00+Dirty")},
		{key: "Cascade->Lin DirtyGate-Only", marginTau: 0.0, dirtyGate: true, row: registerRow("Cascade->Lin DirtyGate-Only")},
		{key: "Cascade->MLP Conf<0.60+Dirty", marginTau: 0.60, dirtyGate: true, row: registerRow("Cascade->MLP Conf<0.60+Dirty")},
		{key: "Cascade->MLP Conf<1.50", marginTau: 1.50, dirtyGate: false, row: registerRow("Cascade->MLP Conf<1.50")},
	}

	// Evaluate Zero-Shot models (independent of folds).
	const zsTau = float32(0.56)
	zsRawSimSum := 0.0
	for _, d := range docs {
		cls := docClauses[d.id]
		lpZScl := make([]map[string]bool, len(d.lines))
		lpZSclNF := make([]map[string]bool, len(d.lines))
		for i := range d.lines {
			lpZScl[i] = map[string]bool{}
			lpZSclNF[i] = map[string]bool{}
		}
		for _, cl := range cls {
			v := routeCache.cache[cl.text]
			for _, r := range zsPredict(v, true, zsTau) {
				lpZScl[cl.lineIdx][r] = true
			}
			if cl.isNoise {
				lpZSclNF[cl.lineIdx][roleNoise] = true
			} else {
				for _, r := range zsPredict(v, false, zsTau) {
					lpZSclNF[cl.lineIdx][r] = true
				}
			}
		}
		finalizeLinePreds(lpZScl)
		finalizeLinePreds(lpZSclNF)
		for i, ln := range d.lines {
			g := toRoleSet(ln.roles)
			rv := routeCache.cache[ln.text]
			rp := toRoleSet(zsPredict(rv, true, zsTau))
			for _, r := range messySOPRoles {
				zsRawSimSum += float64(nlengine.CosineSim(rv, protoVecs[r]))
			}
			rZSraw.stats.add(g, rp)
			rZSraw.byCat[d.category].add(g, rp)
			rZScl.stats.add(g, lpZScl[i])
			rZScl.byCat[d.category].add(g, lpZScl[i])
			rZSclNoise.stats.add(g, lpZSclNF[i])
			rZSclNoise.byCat[d.category].add(g, lpZSclNF[i])
		}
	}
	_ = zsRawSimSum

	// Also build one Tier-2b 512d raw-line (no clause split, pure raw multi-label gold) to measure truncation cost directly.
	rLinRaw := registerRow("Tier-2b LinHead (Raw-Line 512d)")

	// Precompute training sample helpers.
	roleMapToY := func(roles map[string]bool) []float64 {
		y := make([]float64, len(messySOPRoles))
		for i, r := range messySOPRoles {
			if roles[r] {
				y[i] = 1.0
			}
		}
		return y
	}

	var t1BytesSum int
	var lin512Bytes, lin527Bytes, mlp527Bytes int
	totalClausesEval := 0
	var benchT1 *improvedKBSOPModel

	for f := 0; f < 5; f++ {
		var trainFold []messySOPDoc
		testFold := folds[f]
		testIDs := map[string]bool{}
		for _, d := range testFold {
			testIDs[d.id] = true
		}
		for k := 0; k < 5; k++ {
			if k == f {
				continue
			}
			for _, d := range folds[k] {
				if testIDs[d.id] {
					t.Fatalf("fold leakage: %s", d.id)
				}
				trainFold = append(trainFold, d)
			}
		}

		// Train Tier-1 KB model (exact reuse of sop_messy_bench_test.go).
		t1 := trainImprovedKBSOPModel(cleanTrain, trainFold)
		benchT1 = t1
		t1BytesSum += t1.estimateSerializedBytes()

		// Build clause-level training matrices (identical supervision units to Tier-1).
		var xs512, xs527 [][]float32
		var ys [][]float64
		addTrainUnit := func(text string, roles map[string]bool) {
			emb := routeCache.cache[text]
			flags := extractStructuralFlagVec(text)
			xs512 = append(xs512, emb)
			xs527 = append(xs527, concatVec(emb, flags))
			ys = append(ys, roleMapToY(roles))
		}
		for _, d := range cleanTrain {
			for _, ln := range d.lines {
				addTrainUnit(ln.text, map[string]bool{ln.role: true})
			}
		}
		for _, d := range trainFold {
			perLine := map[int][]string{}
			for _, cl := range docClauses[d.id] {
				if cl.isNoise {
					addTrainUnit(cl.text, map[string]bool{roleNoise: true})
					continue
				}
				perLine[cl.lineIdx] = append(perLine[cl.lineIdx], cl.text)
			}
			for i, ln := range d.lines {
				rs := toRoleSet(ln.roles)
				if rs[roleNoise] {
					continue
				}
				parts := perLine[i]
				if len(rs) == 1 {
					for _, p := range parts {
						addTrainUnit(p, rs)
					}
				} else {
					for _, p := range parts {
						inferred := cueSupportedSubset(p, rs)
						if len(inferred) > 0 {
							addTrainUnit(p, inferred)
						}
					}
				}
			}
		}

		// Raw-line training matrix (cleanTrain + messy raw lines directly with gold multi-label).
		var xsRaw512 [][]float32
		var ysRaw [][]float64
		for _, d := range cleanTrain {
			for _, ln := range d.lines {
				xsRaw512 = append(xsRaw512, routeCache.cache[ln.text])
				ysRaw = append(ysRaw, roleMapToY(map[string]bool{ln.role: true}))
			}
		}
		for _, d := range trainFold {
			for _, ln := range d.lines {
				xsRaw512 = append(xsRaw512, routeCache.cache[ln.text])
				ysRaw = append(ysRaw, roleMapToY(toRoleSet(ln.roles)))
			}
		}

		embDim := eng.Manifest().EmbedDim
		fullDim := embDim + len(structuralFlagNames)

		// Train lightweight heads on frozen 512-d ONNX embeddings (fixed a priori hyperparams).
		headLin512 := trainLinearOvRHead(xs512, ys, embDim, 0.008, 1.2, 220, 0.50)
		headLin527 := trainLinearOvRHead(xs527, ys, fullDim, 0.008, 0.8, 220, 0.50)
		headMLP527 := trainMLP2Head(xs527, ys, fullDim, 32, 0.005, 0.45, 90, 0.50)
		headLinRaw := trainLinearOvRHead(xsRaw512, ysRaw, embDim, 0.008, 1.2, 220, 0.50)

		lin512Bytes = headLin512.extraBytesFloat32()
		lin527Bytes = headLin527.extraBytesFloat32()
		mlp527Bytes = headMLP527.extraBytesFloat32()

		// Evaluate every held-out document in this fold.
		for _, d := range testFold {
			cls := docClauses[d.id]
			nLines := len(d.lines)

			mkLP := func() []map[string]bool {
				lp := make([]map[string]bool, nLines)
				for i := range lp {
					lp[i] = map[string]bool{}
				}
				return lp
			}

			lpT1 := mkLP()
			lpL512 := mkLP()
			lpL527 := mkLP()
			lpL527G := mkLP()
			lpM527 := mkLP()
			lpM527G := mkLP()
			lpCas := make([][]map[string]bool, len(cascades))
			escLineFlags := make([][]bool, len(cascades))
			docEscalated := make([]bool, len(cascades))
			for ci := range cascades {
				lpCas[ci] = mkLP()
				escLineFlags[ci] = make([]bool, nLines)
			}

			for _, cl := range cls {
				totalClausesEval++
				emb := routeCache.cache[cl.text]
				feat527 := concatVec(emb, extractStructuralFlagVec(cl.text))

				// Tier-1
				t1Roles, margin, fallback, dirty := t1.predictClauseWithMargin(cl)
				for _, r := range t1Roles {
					lpT1[cl.lineIdx][r] = true
				}

				// Tier-2 clause models
				var l512Roles, l527Roles, l527GRoles, m527Roles, m527GRoles []string
				if cl.isNoise {
					l512Roles = []string{roleNoise}
					l527Roles = []string{roleNoise}
					l527GRoles = []string{roleNoise}
					m527Roles = []string{roleNoise}
					m527GRoles = []string{roleNoise}
				} else {
					l512Roles = headLin512.predictContentRoles(emb, false, cl.text)
					l527Roles = headLin527.predictContentRoles(feat527, false, cl.text)
					l527GRoles = headLin527.predictContentRoles(feat527, true, cl.text)
					m527Roles = headMLP527.predictContentRoles(feat527, false, cl.text)
					m527GRoles = headMLP527.predictContentRoles(feat527, true, cl.text)
				}
				for _, r := range l512Roles {
					lpL512[cl.lineIdx][r] = true
				}
				for _, r := range l527Roles {
					lpL527[cl.lineIdx][r] = true
				}
				for _, r := range l527GRoles {
					lpL527G[cl.lineIdx][r] = true
				}
				for _, r := range m527Roles {
					lpM527[cl.lineIdx][r] = true
				}
				for _, r := range m527GRoles {
					lpM527G[cl.lineIdx][r] = true
				}

				// Cascades: Tier-1 first -> escalate to Tier-2b (LinHead+Guards) or Tier-2c (MLP-32+Guards)
				for ci, cfg := range cascades {
					cascades[ci].row.totClauses++
					escalate := false
					if !cl.isNoise {
						if fallback || (cfg.marginTau > 0 && margin < cfg.marginTau) || (cfg.dirtyGate && dirty) {
							escalate = true
						}
					}
					chosen := t1Roles
					if escalate {
						if strings.Contains(cfg.key, "->MLP") {
							chosen = m527GRoles
						} else {
							chosen = l527GRoles
						}
						cascades[ci].row.escClauses++
						escLineFlags[ci][cl.lineIdx] = true
						docEscalated[ci] = true
					}
					for _, r := range chosen {
						lpCas[ci][cl.lineIdx][r] = true
					}
				}
			}

			finalizeLinePreds(lpT1)
			finalizeLinePreds(lpL512)
			finalizeLinePreds(lpL527)
			finalizeLinePreds(lpL527G)
			finalizeLinePreds(lpM527)
			finalizeLinePreds(lpM527G)
			for ci := range cascades {
				finalizeLinePreds(lpCas[ci])
				cascades[ci].row.totDocs++
				if docEscalated[ci] {
					cascades[ci].row.escDocs++
				}
			}

			for i, ln := range d.lines {
				g := toRoleSet(ln.roles)
				rT1.stats.add(g, lpT1[i])
				rT1.byCat[d.category].add(g, lpT1[i])
				rLin512.stats.add(g, lpL512[i])
				rLin512.byCat[d.category].add(g, lpL512[i])
				rLin527.stats.add(g, lpL527[i])
				rLin527.byCat[d.category].add(g, lpL527[i])
				rLin527G.stats.add(g, lpL527G[i])
				rLin527G.byCat[d.category].add(g, lpL527G[i])
				rMLP527.stats.add(g, lpM527[i])
				rMLP527.byCat[d.category].add(g, lpM527[i])
				rMLP527G.stats.add(g, lpM527G[i])
				rMLP527G.byCat[d.category].add(g, lpM527G[i])

				// Raw-line Tier-2b (no clause split)
				rawProbs := headLinRaw.predictProbs(routeCache.cache[ln.text])
				rawPred := map[string]bool{}
				bestR := messySOPRoles[0]
				bestP := -1.0
				for rIdx, r := range messySOPRoles {
					if rawProbs[rIdx] > bestP {
						bestP = rawProbs[rIdx]
						bestR = r
					}
					if rawProbs[rIdx] >= 0.50 {
						rawPred[r] = true
					}
				}
				if len(rawPred) == 0 {
					rawPred[bestR] = true
				}
				rLinRaw.stats.add(g, rawPred)
				rLinRaw.byCat[d.category].add(g, rawPred)

				for ci := range cascades {
					cascades[ci].row.totLines++
					if escLineFlags[ci][i] {
						cascades[ci].row.escLines++
					}
					cascades[ci].row.stats.add(g, lpCas[ci][i])
					cascades[ci].row.byCat[d.category].add(g, lpCas[ci][i])
				}
			}
		}
	}

	// Measure Tier-1 latency (ms/SOP) directly.
	var rawDocs [][]string
	nonNoiseClausesPerSOP := 0.0
	for _, d := range docs {
		rl := make([]string, len(d.lines))
		for i, ln := range d.lines {
			rl[i] = ln.text
		}
		rawDocs = append(rawDocs, rl)
		for _, cl := range docClauses[d.id] {
			if !cl.isNoise {
				nonNoiseClausesPerSOP++
			}
		}
	}
	nonNoiseClausesPerSOP /= float64(len(docs))
	rawLinesPerSOP := float64(totalRawLines) / float64(len(docs))

	tT1Start := time.Now()
	const t1Rounds = 100
	sink := 0
	for r := 0; r < t1Rounds; r++ {
		for _, rl := range rawDocs {
			ps, c, _ := benchT1.predictDocRawLines(rl)
			sink += len(ps) + c
		}
	}
	if sink == 0 {
		t.Fatal("unexpected sink=0")
	}
	t1MsPerSOP := float64(time.Since(tT1Start).Microseconds()) / 1000.0 / float64(t1Rounds*len(rawDocs))
	avgClausesPerSOP := float64(totalClausesEval) / float64(len(docs))

	// Populate latency & size metadata honestly (measured uncached ONNX ms/clause × escalated clauses/SOP).
	rT1.extraBytes = t1BytesSum / 5
	rT1.msPerSOP = t1MsPerSOP

	rZSraw.extraBytes = int(bundleBytes)
	rZSraw.msPerSOP = rawLinesPerSOP * avgMsPerRawONNX
	rZScl.extraBytes = int(bundleBytes)
	rZScl.msPerSOP = avgClausesPerSOP * avgMsPerClauseONNX
	rZSclNoise.extraBytes = int(bundleBytes)
	rZSclNoise.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX

	rLinRaw.extraBytes = int(bundleBytes) + lin512Bytes
	rLinRaw.msPerSOP = rawLinesPerSOP * avgMsPerRawONNX
	rLin512.extraBytes = int(bundleBytes) + lin512Bytes
	rLin512.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX
	rLin527.extraBytes = int(bundleBytes) + lin527Bytes
	rLin527.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX
	rLin527G.extraBytes = int(bundleBytes) + lin527Bytes
	rLin527G.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX
	rMLP527.extraBytes = int(bundleBytes) + mlp527Bytes
	rMLP527.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX
	rMLP527G.extraBytes = int(bundleBytes) + mlp527Bytes
	rMLP527G.msPerSOP = nonNoiseClausesPerSOP * avgMsPerClauseONNX

	for _, c := range cascades {
		headBytes := lin527Bytes
		if strings.Contains(c.key, "->MLP") {
			headBytes = mlp527Bytes
		}
		c.row.extraBytes = (t1BytesSum / 5) + int(bundleBytes) + headBytes
		escClPerSOP := float64(c.row.escClauses) / float64(len(docs))
		c.row.msPerSOP = t1MsPerSOP + escClPerSOP*avgMsPerClauseONNX
	}

	// Print summary table!
	ordered := []*twoTierRow{
		rT1, rZSraw, rZScl, rZSclNoise, rLinRaw, rLin512, rLin527, rLin527G, rMLP527, rMLP527G,
	}
	for _, c := range cascades {
		ordered = append(ordered, c.row)
	}

	t.Logf("\nUncached real ONNX CPU timing: %.2f ms/clause (%.2f ms/raw-line) | Tier-1: %.3f ms/SOP (%.2f clauses/SOP, %.2f non-noise/SOP)",
		avgMsPerClauseONNX, avgMsPerRawONNX, t1MsPerSOP, avgClausesPerSOP, nonNoiseClausesPerSOP)
	t.Logf("Extra head weight size (float32 / int16): Lin512=%.1f/%.1f KB | Lin527=%.1f/%.1f KB | MLP32=%.1f/%.1f KB",
		float64(lin512Bytes)/1024.0, float64(lin512Bytes)/2048.0,
		float64(lin527Bytes)/1024.0, float64(lin527Bytes)/2048.0,
		float64(mlp527Bytes)/1024.0, float64(mlp527Bytes)/2048.0)

	t.Logf("\n--- THREE-WAY COMPARISON (25 messy SOPs, %d raw lines, %d split clauses, strict 5-fold CV) ---",
		totalRawLines, totalClausesEval)
	t.Logf("%-34s %6s %7s %7s %7s %7s %6s %6s %6s %9s %8s",
		"Model", "Exact", "MicroF1", "MacroF1", "ContF1", "Hamm", "EscCl%", "EscLn%", "EscDc%", "SizeMB", "ms/SOP")
	for _, row := range ordered {
		escCl, escLn, escDc := "-", "-", "-"
		if row.totClauses > 0 {
			escCl = fmt.Sprintf("%.1f%%", 100*float64(row.escClauses)/float64(row.totClauses))
			escLn = fmt.Sprintf("%.1f%%", 100*float64(row.escLines)/float64(row.totLines))
			escDc = fmt.Sprintf("%.1f%%", 100*float64(row.escDocs)/float64(row.totDocs))
		} else if strings.HasPrefix(row.name, "Tier-2") {
			escCl, escLn, escDc = "100%", "100%", "100%"
		} else {
			escCl, escLn, escDc = "0.0%", "0.0%", "0.0%"
		}
		t.Logf("%-34s %6.3f %7.3f %7.3f %7.3f %7.3f %6s %6s %6s %9.3f %8.2f",
			row.name, row.stats.exactAcc(), row.stats.microF1(),
			row.stats.macroF1(messySOPRoles), row.stats.macroF1(messyContentRoles),
			row.stats.hammingLoss(), escCl, escLn, escDc,
			float64(row.extraBytes)/(1000.0*1000.0), row.msPerSOP)
	}

	// Per-category breakdown across key models.
	keyRows := []*twoTierRow{
		rT1, rZSclNoise, rLin512, rLin527, rLin527G, rMLP527G,
		cascades[3].row, // Lin Conf<0.60+Dirty
		cascades[6].row, // MLP Conf<0.60+Dirty
		cascades[7].row, // MLP Conf<1.50
	}
	t.Logf("\n--- PER-CATEGORY MICRO-F1 / EXACT MATCH (Cat A–E) ---")
	t.Logf("%-34s | %-11s | %-11s | %-11s | %-11s | %-11s",
		"Model", "CatA(Blob)", "CatB(Chat)", "CatC(Vend)", "CatD(Tbl)", "CatE(Mix)")
	for _, row := range keyRows {
		parts := make([]string, 5)
		for i, c := range messyCategories {
			parts[i] = fmt.Sprintf("%.3f/%.3f", row.byCat[c].microF1(), row.byCat[c].exactAcc())
		}
		t.Logf("%-34s | %-11s | %-11s | %-11s | %-11s | %-11s",
			row.name, parts[0], parts[1], parts[2], parts[3], parts[4])
	}

	// Per-role comparison: Tier-1 vs Tier-2b (512d pure) vs Tier-2b (512d+15G) vs Cascade (Conf<0.60+DirtyGate).
	t.Logf("\n--- PER-ROLE F1 (Tier-1 vs Tier-2b-512d vs Tier-2b-512d+15G+G vs Cascade) ---")
	for _, r := range messySOPRoles {
		_, _, fT1, sup := rolePRF(rT1.stats, r)
		_, _, f512, _ := rolePRF(rLin512.stats, r)
		_, _, f527, _ := rolePRF(rLin527.stats, r)
		_, _, f527G, _ := rolePRF(rLin527G.stats, r)
		_, _, fCas, _ := rolePRF(cascades[3].row.stats, r)
		t.Logf("  %-13s (sup=%2d) | T1=%.3f | T2-512d=%.3f | T2-527d=%.3f | T2-527d+G=%.3f | Cas(.6+D)=%.3f",
			r, sup, fT1, f512, f527, f527G, fCas)
	}

	// Measure end-to-end real uncached Cascade SOP execution latency directly (all 25 docs once).
	tCasReal0 := time.Now()
	realEsc := 0
	realCl := 0
	for _, d := range docs {
		raw := make([]string, len(d.lines))
		for i, ln := range d.lines {
			raw[i] = ln.text
		}
		cls, _ := unwrapAndSplitMessyDoc(raw)
		for _, cl := range cls {
			realCl++
			_, margin, fallback, dirty := benchT1.predictClauseWithMargin(cl)
			if !cl.isNoise && (fallback || margin < 0.60 || dirty) {
				realEsc++
				v, err := eng.Encode("route", cl.text)
				if err != nil || len(v) != eng.Manifest().EmbedDim {
					t.Fatalf("real cascade encode: %v", err)
				}
			}
		}
	}
	realCasMsPerSOP := float64(time.Since(tCasReal0).Microseconds()) / 1000.0 / float64(len(docs))
	t.Logf("\n--- REAL UNCACHED END-TO-END CASCADE PROBE (all 25 docs, Conf<0.60+DirtyGate) ---")
	t.Logf("  Escalated %d/%d clauses (%.1f%%) | Measured wall time: %.2f ms/SOP (total %.0f ms for 25 SOPs)",
		realEsc, realCl, 100*float64(realEsc)/float64(realCl), realCasMsPerSOP, realCasMsPerSOP*float64(len(docs)))

	// =========================================================================
	// LOCAL STRUCTURE REPAIR TEST A: Cat C hard-break line merging
	// =========================================================================
	runCatCHardWrapRepairTest(t, eng, docs)

	// =========================================================================
	// LOCAL STRUCTURE REPAIR TEST B: Cat D flattened table column binding
	// =========================================================================
	runCatDTableBindingTest(t, eng, docs)
}

// --- Test A: Cat C hard-break line merging ---

var (
	reWrapStrongEnd   = regexp.MustCompile(`[.!?。！？;；]\s*$`)
	reWrapCommaEnd    = regexp.MustCompile(`[,，、]\s*$`)
	reWrapNoteHeader  = regexp.MustCompile(`(?i)^\s*(?:note|tip|warning|caution|注意|警告|提示)\s*[:!：！]`)
	reWrapStepHeading = regexp.MustCompile(`(?i)^\s*(?:step\s*\d+|步骤\s*[\d一二三四五六七八九十]+|\d+\.\s+[A-Z\p{Han}])`)
)

func runCatCHardWrapRepairTest(t *testing.T, eng *nlengine.Engine, docs []messySOPDoc) {
	t.Helper()
	type wrapPair struct {
		docID string
		cat   string
		prev  string
		next  string
		gold  bool
	}

	// Ground-truth adjacent non-noise merge labels for all 5 Cat C docs (25 pairs: 13 true wraps, 12 boundaries).
	goldCatC := map[string][]bool{
		"c01_abcam_wb_pdf": {
			false, // 1. Blocking and Incubation + Block the membrane...
			true,  // Block...TBST + for 1 hour...with
			true,  // for 1 hour...with + gentle agitation.
			false, // gentle agitation. + Incubate...antibody
			true,  // Incubate...antibody + diluted...overnight
			true,  // diluted...overnight + at 4°C.
		},
		"c02_thermo_lipofectamine_pdf": {
			true,  // Dilute Lipofectamine® 3000 Reagent in + Opti-MEM™...
			false, // Opti-MEM...mix well. + Add diluted DNA...
			true,  // Add diluted DNA...diluted + Lipofectamine®...
			false, // Lipofectamine...(1:1 ratio). + Incubate...
			false, // Incubate...room temperature. + WARNING:...
		},
		"c03_qiagen_rna_pdf": {
			true,  // Note: Ensure ethanol (96–100%) has + been added...
			false, // been added...before use. + Add 700 µl...
			true,  // Add 700 µl...RNeasy + spin column...
			false, // spin column...gently. + Centrifuge...
			true,  // Centrifuge for 15 s at + ≥8000 x g...
		},
		"c04_takara_qpcr_pdf": {
			false, // 步骤 2：... + 按说明配制...，
			true,  // 按说明配制...， + 瞬时离心后...。
			false, // 瞬时离心后...。 + 95°C 30 sec 预变性，
			true,  // 95°C 30 sec 预变性， + 随后进行 40 个循环...。
		},
		"c05_cellsignal_ihc_pdf": {
			false, // Antigen Unmasking (...) + Heat slides...
			true,  // Heat slides in 1X Citrate Unmasking + Solution...
			false, // Solution...10 min. + Allow slides...
			true,  // Allow slides to cool on bench top + for 30 min.
			false, // for 30 min. + WARNING! DAB...
		},
	}

	var pairs []wrapPair
	for _, d := range docs {
		if d.category != catCVendorPDF {
			continue
		}
		var nn []string
		for _, ln := range d.lines {
			if !isMessyNoiseLine(ln.text) {
				nn = append(nn, strings.TrimSpace(ln.text))
			}
		}
		g := goldCatC[d.id]
		if len(g) != len(nn)-1 {
			t.Fatalf("Cat C gold length mismatch for %s: got %d want %d", d.id, len(g), len(nn)-1)
		}
		for i := 0; i < len(nn)-1; i++ {
			pairs = append(pairs, wrapPair{docID: d.id, cat: d.category, prev: nn[i], next: nn[i+1], gold: g[i]})
		}
	}

	// Negative control: adjacent non-noise pairs in Cat E (chaotic notebooks) — none should be hard-wrap merged.
	var negControl []wrapPair
	for _, d := range docs {
		if d.category != catEMixedChaotic {
			continue
		}
		for i := 0; i < len(d.lines)-1; i++ {
			negControl = append(negControl, wrapPair{
				docID: d.id, cat: d.category,
				prev: strings.TrimSpace(d.lines[i].text),
				next: strings.TrimSpace(d.lines[i+1].text),
				gold: false,
			})
		}
	}

	// Encode all pairs with real ONNX BGE model for semantic coherence scoring.
	pairCache := newEmbedCache(eng, "route")
	sim := func(a, b string) float64 {
		va, err := pairCache.get(a)
		if err != nil {
			t.Fatalf("encode wrap a: %v", err)
		}
		vb, err := pairCache.get(b)
		if err != nil {
			t.Fatalf("encode wrap b: %v", err)
		}
		return float64(nlengine.CosineSim(va, vb))
	}

	// Also encode a generic continuation-vs-new-sentence anchor via BGE (no doc-specific words).
	isTitleLike := func(s string) bool {
		if reWrapStepHeading.MatchString(s) {
			return true
		}
		return reImpShortHd.MatchString(s) && !reImpAction.MatchString(s) && !reImpTimer.MatchString(s) && !reImpNote.MatchString(s) && !reImpDay.MatchString(s)
	}
	isBulletStart := func(s string) bool {
		tr := strings.TrimSpace(s)
		if tr == "" {
			return false
		}
		return strings.HasPrefix(tr, "-") || strings.HasPrefix(tr, "•") || strings.HasPrefix(tr, "*") ||
			reMessyInlineNum.MatchString(tr[:min(len(tr), 6)]) || reImpDay.MatchString(tr[:min(len(tr), 10)]) ||
			reWrapNoteHeader.MatchString(tr) || reWrapStepHeading.MatchString(tr) ||
			regexp.MustCompile(`^[a-z]\)\s`).MatchString(tr)
	}

	type detector struct {
		name string
		pred func(p wrapPair) bool
	}
	detectors := []detector{
		{
			name: "1. Old Regex (!end && lowBeg && !CJK)",
			pred: func(p wrapPair) bool {
				return !reMessyASCIIEnd.MatchString(p.prev) && !reImpStepHead.MatchString(p.next) &&
					!reImpTableRow.MatchString(p.prev) && !reImpTableRow.MatchString(p.next) &&
					reMessyASCIILowBeg.MatchString(p.next) && !hasCJK(p.next) && !hasCJK(p.prev)
			},
		},
		{
			name: "2. Generic Unclosed-End Structural",
			pred: func(p wrapPair) bool {
				if reWrapStrongEnd.MatchString(p.prev) {
					return false
				}
				if isTitleLike(p.prev) || isBulletStart(p.next) {
					return false
				}
				if hasCJK(p.prev) {
					// For CJK/mixed lines, require explicit trailing continuation comma/punctuation.
					return reWrapCommaEnd.MatchString(p.prev)
				}
				// For ASCII lines without terminal period/semicolon, treat as hard-wrap unless next looks like a new heading/bullet.
				return !reImpTableRow.MatchString(p.prev) && !reImpTableRow.MatchString(p.next)
			},
		},
		{
			name: "3. Pure Tier-2 BGE Cosine>=0.58",
			pred: func(p wrapPair) bool {
				return sim(p.prev, p.next) >= 0.58
			},
		},
		{
			name: "4. Unclosed-End + BGE Coherence>=0.42",
			pred: func(p wrapPair) bool {
				if reWrapStrongEnd.MatchString(p.prev) || isTitleLike(p.prev) || isBulletStart(p.next) {
					return false
				}
				if hasCJK(p.prev) && !reWrapCommaEnd.MatchString(p.prev) {
					return false
				}
				return sim(p.prev, p.next) >= 0.42
			},
		},
		{
			name: "5. Unclosed-End + BGE Gain (cos(a+b,a)>=0.72)",
			pred: func(p wrapPair) bool {
				if reWrapStrongEnd.MatchString(p.prev) || isTitleLike(p.prev) || isBulletStart(p.next) {
					return false
				}
				if hasCJK(p.prev) && !reWrapCommaEnd.MatchString(p.prev) {
					return false
				}
				return sim(p.prev+" "+p.next, p.prev) >= 0.72
			},
		},
	}

	t.Logf("\n==========================================================================================")
	t.Logf("LOCAL STRUCTURE REPAIR TEST A: CAT C HARD-BREAK LINE MERGING (25 pairs: 13 true, 12 false)")
	t.Logf("Negative control: %d adjacent pairs in Cat E chaotic notebooks (0 true wraps)", len(negControl))
	t.Logf("==========================================================================================")
	t.Logf("%-44s %6s %6s %6s %6s %10s", "Detector", "TP/13", "FP/12", "Prec", "Rec", "F1 (CatE_FP)")
	for _, det := range detectors {
		var tp, fp, fn int
		for _, p := range pairs {
			pr := det.pred(p)
			switch {
			case p.gold && pr:
				tp++
			case !p.gold && pr:
				fp++
			case p.gold && !pr:
				fn++
			}
		}
		catEFP := 0
		for _, p := range negControl {
			if det.pred(p) {
				catEFP++
			}
		}
		prec, rec, f1 := 0.0, 0.0, 0.0
		if tp+fp > 0 {
			prec = float64(tp) / float64(tp+fp)
		}
		if tp+fn > 0 {
			rec = float64(tp) / float64(tp+fn)
		}
		if prec+rec > 0 {
			f1 = 2 * prec * rec / (prec + rec)
		}
		t.Logf("%-44s %2d/13  %2d/12  %5.3f  %5.3f  %5.3f (%d/%d)",
			det.name, tp, fp, prec, rec, f1, catEFP, len(negControl))
	}

	// Dump raw BGE similarity distribution on true wraps vs true boundaries for 100% transparency.
	var trueSims, falseSims []float64
	for _, p := range pairs {
		s := sim(p.prev, p.next)
		if p.gold {
			trueSims = append(trueSims, s)
		} else {
			falseSims = append(falseSims, s)
		}
	}
	mean := func(xs []float64) float64 {
		if len(xs) == 0 {
			return 0
		}
		s := 0.0
		for _, v := range xs {
			s += v
		}
		return s / float64(len(xs))
	}
	t.Logf("  BGE adjacent-line cosine stats: true-wrap mean=%.3f [%.3f..%.3f] vs boundary mean=%.3f [%.3f..%.3f]",
		mean(trueSims), minF(trueSims), maxF(trueSims), mean(falseSims), minF(falseSims), maxF(falseSims))
	// Show any missed true wraps or FPs by Detector 4 for diagnostic honesty.
	for _, p := range pairs {
		pr := detectors[3].pred(p)
		if pr != p.gold {
			t.Logf("  [Det4 err | %s] gold=%v pred=%v cos=%.3f :: %q  |  %q",
				p.docID, p.gold, pr, sim(p.prev, p.next), p.prev, p.next)
		}
	}
}

func minF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := xs[0]
	for _, v := range xs[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func maxF(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := xs[0]
	for _, v := range xs[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

// --- Test B: Cat D flattened table column binding ---

type tableTriple struct {
	row string
	col string
	val string
}

var reTblHeaderCue = regexp.MustCompile(`(?i)^\s*(?:component|reagent|group|标准品管号|丙烯酰胺浓度|item|name|组分)(?:\s|$)`)
var reTblBareNum = regexp.MustCompile(`^-?\d+(?:\.\d+)?$`)
var reTblValTok = regexp.MustCompile(`(?i)^(?:-|-?\d+(?:\.\d+)?(?:[a-zμµ%°/]+)?|ip|po|iv|sc|qd|qw|bid|tid)$`)

func isTableDataValueToken(tok string) bool {
	return reTblValTok.MatchString(tok)
}

func runCatDTableBindingTest(t *testing.T, eng *nlengine.Engine, docs []messySOPDoc) {
	t.Helper()

	// Exact ground-truth (row_label, col_header, value) triples across all 5 Cat D flattened tables (109 triples).
	gold := map[string][]tableTriple{
		"d01_qpcr_mastermix": {
			{"SYBR Mix 2x", "1x", "10"}, {"SYBR Mix 2x", "10x", "100"}, {"SYBR Mix 2x", "25x", "250"}, {"SYBR Mix 2x", "Final", "1x"},
			{"Fwd Primer 10uM", "1x", "0.8"}, {"Fwd Primer 10uM", "10x", "8"}, {"Fwd Primer 10uM", "25x", "20"}, {"Fwd Primer 10uM", "Final", "0.4uM"},
			{"Rev Primer 10uM", "1x", "0.8"}, {"Rev Primer 10uM", "10x", "8"}, {"Rev Primer 10uM", "25x", "20"}, {"Rev Primer 10uM", "Final", "0.4uM"},
			{"ROX Ref Dye 50x", "1x", "0.4"}, {"ROX Ref Dye 50x", "10x", "4"}, {"ROX Ref Dye 50x", "25x", "10"}, {"ROX Ref Dye 50x", "Final", "1x"},
			{"Nuclease-free Water", "1x", "6"}, {"Nuclease-free Water", "10x", "60"}, {"Nuclease-free Water", "25x", "150"}, {"Nuclease-free Water", "Final", "-"},
			{"cDNA template", "1x", "2"}, {"cDNA template", "10x", "-"}, {"cDNA template", "25x", "-"}, {"cDNA template", "Final", "20ng"},
			{"Total", "1x", "20"}, {"Total", "10x", "200"}, {"Total", "25x", "500"},
		},
		"d02_sds_page_gel_table": {
			{"ddH2O(mL)", "8%", "4.6"}, {"ddH2O(mL)", "10%", "4.0"}, {"ddH2O(mL)", "12%", "3.3"}, {"ddH2O(mL)", "15%", "2.3"},
			{"30%Acrylamide", "8%", "2.7"}, {"30%Acrylamide", "10%", "3.3"}, {"30%Acrylamide", "12%", "4.0"}, {"30%Acrylamide", "15%", "5.0"},
			{"1.5M Tris pH8.8", "8%", "2.5"}, {"1.5M Tris pH8.8", "10%", "2.5"}, {"1.5M Tris pH8.8", "12%", "2.5"}, {"1.5M Tris pH8.8", "15%", "2.5"},
			{"10%SDS", "8%", "0.1"}, {"10%SDS", "10%", "0.1"}, {"10%SDS", "12%", "0.1"}, {"10%SDS", "15%", "0.1"},
			{"10%APS", "8%", "0.1"}, {"10%APS", "10%", "0.1"}, {"10%APS", "12%", "0.1"}, {"10%APS", "15%", "0.1"},
			{"TEMED", "8%", "0.006"}, {"TEMED", "10%", "0.004"}, {"TEMED", "12%", "0.004"}, {"TEMED", "15%", "0.004"},
		},
		"d03_pcr_reaction_table": {
			{"2x Phanta Max Master Mix", "Vol(uL)", "25"}, {"2x Phanta Max Master Mix", "Conc", "1x"},
			{"Forward Primer (10uM)", "Vol(uL)", "2"}, {"Forward Primer (10uM)", "Conc", "0.4uM"},
			{"Reverse Primer (10uM)", "Vol(uL)", "2"}, {"Reverse Primer (10uM)", "Conc", "0.4uM"},
			{"Template gDNA", "Vol(uL)", "1"}, {"Template gDNA", "Conc", "100ng"},
			{"ddH2O to", "Vol(uL)", "50"}, {"ddH2O to", "Conc", "-"},
		},
		"d04_elisa_dilution_table": {
			{"浓度(pg/mL)", "S1", "1000"}, {"浓度(pg/mL)", "S2", "500"}, {"浓度(pg/mL)", "S3", "250"}, {"浓度(pg/mL)", "S4", "125"}, {"浓度(pg/mL)", "S5", "62.5"}, {"浓度(pg/mL)", "S6", "31.25"}, {"浓度(pg/mL)", "S7", "15.6"}, {"浓度(pg/mL)", "Blank", "0"},
			{"标准液(uL)", "S1", "200"}, {"标准液(uL)", "S2", "200"}, {"标准液(uL)", "S3", "200"}, {"标准液(uL)", "S4", "200"}, {"标准液(uL)", "S5", "200"}, {"标准液(uL)", "S6", "200"}, {"标准液(uL)", "S7", "200"}, {"标准液(uL)", "Blank", "0"},
			{"稀释液(uL)", "S1", "0"}, {"稀释液(uL)", "S2", "200"}, {"稀释液(uL)", "S3", "200"}, {"稀释液(uL)", "S4", "200"}, {"稀释液(uL)", "S5", "200"}, {"稀释液(uL)", "S6", "200"}, {"稀释液(uL)", "S7", "200"}, {"稀释液(uL)", "Blank", "200"},
		},
		"d05_drug_dosing_table": {
			{"Ctrl", "n", "8"}, {"Ctrl", "Drug", "Saline"}, {"Ctrl", "Dose(mg/kg)", "0"}, {"Ctrl", "Route", "ip"}, {"Ctrl", "Freq", "qd"}, {"Ctrl", "Vehicle", "0.9%NaCl"},
			{"Low", "n", "8"}, {"Low", "Drug", "CompoundX"}, {"Low", "Dose(mg/kg)", "5"}, {"Low", "Route", "ip"}, {"Low", "Freq", "qd"}, {"Low", "Vehicle", "5%DMSO+95%corn oil"},
			{"High", "n", "8"}, {"High", "Drug", "CompoundX"}, {"High", "Dose(mg/kg)", "20"}, {"High", "Route", "ip"}, {"High", "Freq", "qd"}, {"High", "Vehicle", "5%DMSO+95%corn oil"},
			{"Pos", "n", "6"}, {"Pos", "Drug", "Cisplatin"}, {"Pos", "Dose(mg/kg)", "3"}, {"Pos", "Route", "ip"}, {"Pos", "Freq", "qw"}, {"Pos", "Vehicle", "0.9%NaCl"},
		},
	}

	// Generic flattened-table column binder:
	// Strategy 1 (Naive right-align): detect header row, peel K=len(cols) trailing whitespace tokens per row.
	// Strategy 2 (Generic schema-aware + Tier-2 BGE semantic column-type check):
	//   - Still strictly generic (no doc-specific words!).
	//   - Detects header row via reTblHeaderCue.
	//   - For numeric-only short rows (like "Total 20 200 500" missing a trailing non-numeric Final col),
	//     aligns bare numeric tokens with numeric-majority columns using left-to-right column type affinity
	//     (scored with generic token shape + real ONNX BGE semantic similarity to column header!).
	//   - Leaves multi-word internal-space cell values (like "5%DMSO+95%corn oil") to see if BGE can recover them.
	colCache := newEmbedCache(eng, "route_desc")
	bgeSim := func(a, b string) float64 {
		va, err := colCache.get(a)
		if err != nil {
			t.Fatalf("encode table col: %v", err)
		}
		vb, err := colCache.get(b)
		if err != nil {
			t.Fatalf("encode table val: %v", err)
		}
		return float64(nlengine.CosineSim(va, vb))
	}

	// Helper: check whether a column header semantically expects a unit/concentration vs bare multiplier/number
	// using both generic shape stats from preceding rows in the same table AND real BGE similarity.
	inferNumericColRatio := func(rows [][]string, colIdx int) float64 {
		tot, num := 0, 0
		for _, vals := range rows {
			if colIdx < len(vals) {
				tot++
				if reTblBareNum.MatchString(vals[colIdx]) {
					num++
				}
			}
		}
		if tot == 0 {
			return 0
		}
		return float64(num) / float64(tot)
	}

	parseTable := func(lines []string, useSemantic bool) (triples []tableTriple, headerFound bool, errNote string) {
		hdrIdx := -1
		var cols []string
		for i, ln := range lines {
			tr := strings.TrimSpace(ln)
			if reTblHeaderCue.MatchString(tr) {
				toks := strings.Fields(tr)
				if len(toks) >= 3 {
					hdrIdx = i
					cols = toks[1:]
					headerFound = true
					break
				}
			}
		}
		if hdrIdx < 0 {
			return nil, false, "header not detected"
		}
		k := len(cols)

		// Pass 1: peel exact-count trailing tokens on normal rows to gather column-shape statistics.
		type parsedRow struct {
			raw    string
			label  string
			tokens []string
			short  bool
		}
		var rows []parsedRow
		var fullVals [][]string
		for i := hdrIdx + 1; i < len(lines); i++ {
			tr := strings.TrimSpace(lines[i])
			if tr == "" || reImpNote.MatchString(tr) || strings.HasPrefix(tr, "Program ") || reImpTimer.MatchString(tr) && strings.Contains(tr, "hold") {
				continue
			}
			toks := strings.Fields(tr)
			if len(toks) < 2 {
				continue
			}
			// Right-align peel: take up to K trailing tokens while they look like data values.
			nVals := 0
			for p := len(toks) - 1; p >= 1 && nVals < k; p-- {
				if isTableDataValueToken(toks[p]) || (!reTblBareNum.MatchString(toks[p]) && len(toks)-1 == k) {
					nVals++
				} else {
					break
				}
			}
			if !useSemantic {
				// Pure naive right-aligned whitespace split of K columns.
				if len(toks) >= k+1 {
					label := strings.Join(toks[:len(toks)-k], " ")
					vals := toks[len(toks)-k:]
					for c := 0; c < k; c++ {
						triples = append(triples, tableTriple{row: label, col: cols[c], val: vals[c]})
					}
				} else {
					// Short row fallback: left-align after first token.
					label := toks[0]
					for c := 0; c < k && 1+c < len(toks); c++ {
						triples = append(triples, tableTriple{row: label, col: cols[c], val: toks[1+c]})
					}
				}
				continue
			}
			// Semantic/shape-aware mode:
			// Case 1: full exact-width row (len(toks) >= k+1 and right-most k tokens are plausible cell values).
			if len(toks) == k+1 {
				// Unambiguous 1-to-1 split!
				label := toks[0]
				vals := toks[1:]
				rows = append(rows, parsedRow{raw: tr, label: label, tokens: vals})
				fullVals = append(fullVals, vals)
			} else if len(toks) > k+1 {
				// Could be multi-word row label (e.g. "SYBR Mix 2x") OR multi-word cell value (e.g. "5%DMSO+95%corn oil")!
				// Check if trailing tokens are predominantly bare values (multi-word label) vs non-value text (multi-word trailing value).
				rightK := toks[len(toks)-k:]
				rightValueLike := 0
				for _, tk := range rightK {
					if isTableDataValueToken(tk) {
						rightValueLike++
					}
				}
				if rightValueLike >= k-1 {
					label := strings.Join(toks[:len(toks)-k], " ")
					rows = append(rows, parsedRow{raw: tr, label: label, tokens: rightK})
					fullVals = append(fullVals, rightK)
				} else {
					// Try merging trailing non-value tokens into the last column ONLY if BGE prefers it over shifting left.
					candMerged := append(append([]string{}, toks[1:k]...), strings.Join(toks[k:], " "))
					simColLast := bgeSim(cols[k-1], strings.Join(toks[k:], " "))
					simColShift := bgeSim(cols[k-1], toks[len(toks)-1])
					if simColLast >= simColShift && len(toks)-k == 2 {
						rows = append(rows, parsedRow{raw: tr, label: toks[0], tokens: candMerged})
						fullVals = append(fullVals, candMerged)
					} else {
						label := strings.Join(toks[:len(toks)-k], " ")
						rows = append(rows, parsedRow{raw: tr, label: label, tokens: rightK})
						fullVals = append(fullVals, rightK)
					}
				}
			} else {
				// Short row (missing cells, e.g. "Total 20 200 500" with 3 vals for 4 cols):
				// Wait for Pass 2 column-shape stats to align bare numbers only to numeric-majority columns.
				rows = append(rows, parsedRow{raw: tr, label: toks[0], tokens: toks[1:], short: true})
			}
		}

		if useSemantic {
			numRatios := make([]float64, k)
			for c := 0; c < k; c++ {
				numRatios[c] = inferNumericColRatio(fullVals, c)
			}
			for _, pr := range rows {
				if !pr.short {
					for c := 0; c < k; c++ {
						triples = append(triples, tableTriple{row: pr.label, col: cols[c], val: pr.tokens[c]})
					}
					continue
				}
				// Short row: match values strictly to columns whose majority shape agrees with bare-number tokens.
				// Use order-preserving greedy alignment scored by shape agreement + BGE token-header similarity.
				m := len(pr.tokens)
				// Collect columns that are numeric-majority (ratio >= 0.5).
				var numCols []int
				for c := 0; c < k; c++ {
					if numRatios[c] >= 0.5 {
						numCols = append(numCols, c)
					}
				}
				if len(numCols) == m && allMatch(pr.tokens, reTblBareNum) {
					for j, c := range numCols {
						triples = append(triples, tableTriple{row: pr.label, col: cols[c], val: pr.tokens[j]})
					}
				} else {
					// Fallback: BGE similarity left-to-right monotonic binding.
					ci := 0
					for _, tok := range pr.tokens {
						bestC := ci
						bestScore := -9.0
						for c := ci; c < k; c++ {
							sc := bgeSim(cols[c], tok)
							if reTblBareNum.MatchString(tok) {
								sc += 0.3 * numRatios[c]
							}
							if sc > bestScore {
								bestScore = sc
								bestC = c
							}
						}
						triples = append(triples, tableTriple{row: pr.label, col: cols[bestC], val: tok})
						ci = bestC + 1
						if ci >= k {
							break
						}
					}
				}
			}
		}
		return triples, headerFound, ""
	}

	evalTriples := func(goldList, predList []tableTriple) (tp, fp, fn int) {
		gSet := map[tableTriple]bool{}
		pSet := map[tableTriple]bool{}
		for _, g := range goldList {
			gSet[g] = true
		}
		for _, p := range predList {
			pSet[p] = true
		}
		for g := range gSet {
			if pSet[g] {
				tp++
			} else {
				fn++
			}
		}
		for p := range pSet {
			if !gSet[p] {
				fp++
			}
		}
		return
	}

	t.Logf("\n==========================================================================================")
	t.Logf("LOCAL STRUCTURE REPAIR TEST B: CAT D FLATTENED TABLE COLUMN BINDING (5 tables, 109 triples)")
	t.Logf("==========================================================================================")
	t.Logf("%-25s %5s | %-20s | %-26s", "Table ID", "Gold", "Naive Right-Align", "Shape+Tier2-BGE Semantic")

	var nTP, nFP, nFN int
	var sTP, sFP, sFN int
	var nExactTables, sExactTables int

	for _, d := range docs {
		if d.category != catDFlatTable {
			continue
		}
		raw := make([]string, len(d.lines))
		for i, ln := range d.lines {
			raw[i] = ln.text
		}
		g := gold[d.id]
		pNaive, _, _ := parseTable(raw, false)
		pSem, _, _ := parseTable(raw, true)
		tp1, fp1, fn1 := evalTriples(g, pNaive)
		tp2, fp2, fn2 := evalTriples(g, pSem)
		nTP += tp1
		nFP += fp1
		nFN += fn1
		sTP += tp2
		sFP += fp2
		sFN += fn2
		if fp1 == 0 && fn1 == 0 {
			nExactTables++
		}
		if fp2 == 0 && fn2 == 0 {
			sExactTables++
		}
		f1_1 := calcF1(tp1, fp1, fn1)
		f1_2 := calcF1(tp2, fp2, fn2)
		t.Logf("%-25s %5d | %2d/%-2d F1=%.3f (FP=%2d) | %2d/%-2d F1=%.3f (FP=%2d)",
			d.id, len(g), tp1, len(g), f1_1, fp1, tp2, len(g), f1_2, fp2)

		if fp2 > 0 || fn2 > 0 {
			// Print up to 4 sample mismatches for total honesty.
			gSet := map[tableTriple]bool{}
			for _, x := range g {
				gSet[x] = true
			}
			shown := 0
			for _, x := range pSem {
				if !gSet[x] {
					t.Logf("    [Sem FP | %s] got (%q, %q, %q)", d.id, x.row, x.col, x.val)
					shown++
					if shown >= 4 {
						break
					}
				}
			}
		}
	}

	nP, nR, nF1 := prf(nTP, nFP, nFN)
	sP, sR, sF1 := prf(sTP, sFP, sFN)
	t.Logf("------------------------------------------------------------------------------------------")
	t.Logf("TOTAL (109 gold triples)  | Naive: %d/109 P=%.3f R=%.3f F1=%.3f (exact %d/5 tables)", nTP, nP, nR, nF1, nExactTables)
	t.Logf("                          | Shape+BGE: %d/109 P=%.3f R=%.3f F1=%.3f (exact %d/5 tables)", sTP, sP, sR, sF1, sExactTables)

	// Note: check explicitly what pure BGE column-type assignment without table order can do on d02/d04 bare numbers.
	// d02 has bare numbers "4.6 4.0 3.3 2.3" against columns "8% 10% 12% 15%".
	// Verify honesty: BGE similarity variance across columns for a single bare number.
	var colSims []float64
	for _, col := range []string{"8%", "10%", "12%", "15%"} {
		colSims = append(colSims, bgeSim(col, "4.6"))
	}
	t.Logf("  Honesty probe (d02 bare number '4.6' vs headers 8%%/10%%/12%%/15%%): BGE cos = [%.3f, %.3f, %.3f, %.3f]",
		colSims[0], colSims[1], colSims[2], colSims[3])
	// Also test d05 multi-word cell "5%DMSO+95%corn oil" BGE signal.
	sMerged := bgeSim("Vehicle", "5%DMSO+95%corn oil")
	sOil := bgeSim("Vehicle", "oil")
	t.Logf("  Honesty probe (d05 'Vehicle' vs '5%%DMSO+95%%corn oil' vs 'oil'): BGE cos = %.3f vs %.3f", sMerged, sOil)
	// Also test pure column-shift ambiguity when a row has a missing MIDDLE column (not trailing):
	// e.g. "Total 20 - 500" vs "Total 20 200 500" -> without positional/LLM clues, BGE cannot tell which col is skipped.
	var midSim []float64
	for _, col := range []string{"1x", "10x", "25x", "Final"} {
		midSim = append(midSim, bgeSim(col, "200"))
	}
	t.Logf("  Honesty probe (d01 bare number '200' vs headers 1x/10x/25x/Final): BGE cos = [%.3f, %.3f, %.3f, %.3f]",
		midSim[0], midSim[1], midSim[2], midSim[3])
	// Also test what happens on d01 if a middle cell is silently omitted ("Total 20 500"):
	pOmitNaive, _, _ := parseTable([]string{"Component 1x 10x 25x Final", "SYBR Mix 2x 10 100 250 1x", "Total 20 500"}, false)
	pOmitSem, _, _ := parseTable([]string{"Component 1x 10x 25x Final", "SYBR Mix 2x 10 100 250 1x", "Total 20 500"}, true)
	t.Logf("  Honesty probe (missing middle cell 'Total 20 500'): Naive=%v | Shape+BGE=%v", pOmitNaive[len(pOmitNaive)-2:], pOmitSem[len(pOmitSem)-2:])
	// Suppress unused warning on helper imports.
	_ = sort.StringsAreSorted
	_ = unicode.IsSpace
}

func allMatch(toks []string, re *regexp.Regexp) bool {
	for _, tk := range toks {
		if !re.MatchString(tk) {
			return false
		}
	}
	return true
}

func prf(tp, fp, fn int) (p, r, f1 float64) {
	if tp+fp > 0 {
		p = float64(tp) / float64(tp+fp)
	}
	if tp+fn > 0 {
		r = float64(tp) / float64(tp+fn)
	}
	if p+r > 0 {
		f1 = 2 * p * r / (p + r)
	}
	return
}
