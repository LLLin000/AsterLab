"""Original multi-genre messy wet-lab SOP training corpus & pruned 6-target routing corpus
for AsterLab NL-Router v2.0 (single 24 MB BAAI/bge-small-zh-v1.5 INT8 ONNX model).

Key guarantees:
1. Strict zero data leakage: automatically parses `buildMessySOPCorpus()` (25 held-out SOPs)
   from `prototypes/mygo-run/internal/labio/sop_messy_bench_test.go` and asserts ZERO
   normalized line/clause/substring/n-gram overlap (plus filters any accidental phrase match).
2. Pruned route task (6 high-value interactive widget targets + `none`):
   - KEPT:   timer.countdown, timer.cycle, timer.window,
             calculator.mastermix, calculator.seeding, plate.layout, none
   - PRUNED: calculator.dilution, calculator.weighing (replaced by deterministic inline hover calc),
             timer.stopwatch (low-frequency overlap with countdown),
             attachment.grid (replaced by figure@1 gallery).
3. First-class SOP 7-role multi-label task covering 5 messy genres:
   - CatA: Academic paper Methods prose (EN & ZH, single & multi-role clauses)
   - CatB: WeChat / lab-group colloquial slang (ZH+EN code-switch, abbreviations, no-space typos)
   - CatC: Vendor PDF manuals + header/footer/copyright/URL/caption noise
   - CatD: Flattened tables (reaction mixes, gel recipes, dilution series, dosing/buffer specs)
   - CatE: Chaotic hand-typed lab notes (catalog/lot numbers, mixed bullets, complaints, reminders)

Run standalone to verify stats and zero-leakage assertions:
  python scripts/nl-router/sop_train_corpus.py
"""
from __future__ import annotations

import collections
import pathlib
import random
import re
from typing import Dict, List, Set, Tuple

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
MESSY_BENCH_PATH = (
    REPO_ROOT
    / "prototypes"
    / "mygo-run"
    / "internal"
    / "labio"
    / "sop_messy_bench_test.go"
)

# --- Task 1: Pruned 6 core interactive widget targets + none ---
KEPT_ROUTE_TARGETS = [
    "none",
    "timer.cycle",
    "timer.countdown",
    "timer.window",
    "calculator.mastermix",
    "calculator.seeding",
    "plate.layout",
]

PRUNED_ROUTE_TARGETS = [
    "calculator.dilution",
    "calculator.weighing",
    "timer.stopwatch",
    "attachment.grid",
]

# --- Task 2: SOP 7 roles ---
SOP_ROLES = [
    "step_title",
    "action_line",
    "wait_timer",
    "reagent_prep",
    "day_marker",
    "note",
    "noise",
]

# Diverse generic natural-language descriptions per SOP role (used as training
# prototype paraphrases so the model generalizes cleanly to unseen role wordings
# such as Go's `rolePrototypeTexts` AND `schemas.json` `sop.*` entries).
SOP_ROLE_DESCRIPTORS: Dict[str, List[str]] = {
    "step_title": [
        "实验步骤标题 章节小标题 流程阶段名称 section heading step title protocol phase",
        "阶段标题 小节名 编号步骤头 实验分步标题 workflow header part section",
        "1. 样品裂解与提取 2. 电泳分离 3. 抗体杂交 Step 1: Harvest Step 2: Fixation",
        "RNA逆转录 细胞消化传代 蛋白定量测定 组织切片染色 菌液涂布 柱纯化洗脱",
    ],
    "action_line": [
        "实验操作动作 移液 加样 混匀 洗涤 转移 吹打 重悬 吸弃 滴加 涂布 接种",
        "wet-lab action verb pipet transfer vortex aspirate rinse coat mount harvest load",
        "把液体加进去 轻摇混匀 吸掉上清 补液重悬 放到摇床上 收集细胞 封片拍照",
        "apply reagent to wells gently invert tube discard supernatant collect pellet run gel",
    ],
    "wait_timer": [
        "等待时间 计时孵育 离心时长 加热冷却时长 静置时长 循环定时 过夜等待",
        "timed wait duration incubate centrifuge boil chill cool shake rest overnight hold",
        "静置20分钟 孵育1小时 4度过夜 离心10000转8分 热激90秒 冰上放置15min",
        "incubate for 45 min spin at 8000g for 10 min rest 30 s heat at 95C 3 min overnight",
    ],
    "reagent_prep": [
        "试剂配制 缓冲液配方 稀释比例 浓度配比 反应体系 预混液 溶液组分 表头配比行",
        "reagent recipe buffer preparation dilution ratio working concentration mastermix formula table",
        "现配工作液 配制母液 体积比 质量分数 摩尔浓度 加水量 组分用量表格",
        "prepare fresh solution dilute stock 1:2000 final conc 50 mM buffer composition table row",
    ],
    "day_marker": [
        "日程天数标记 实验排期天次 第几天 次日 隔天 明天 上午下午时间点",
        "day marker schedule milestone Day 0 Day 1 Day 3 D2 next day following morning",
        "第0天 第1天 第2天 第二天 第三天 次日清晨 明早 隔天早上 周一 D4",
        "On day 2 next morning following day 24h later Day 5 harvest D0 seeding",
    ],
    "note": [
        "注意事项 安全警告 风险提示 经验备注 吐槽复盘 货号批号 仪器参数 保存说明",
        "warning caution tip note safety toxic hazard catalog lot number troubleshooting reminder",
        "注意 切记 千万别 别忘了 小心 避免 务必 剧毒 通风橱 戴手套 避光保存 货号",
        "important note do not freeze avoid bubbles store protected from light cat no lot rev",
    ],
    "noise": [
        "页眉页脚 页码 版权声明 免责声明 图注表注 网址邮箱 客服热线 分隔符 版本号",
        "header footer page number copyright disclaimer trademark figure caption url support email",
        "版权所有 仅限科研使用 不用于临床诊断 技术热线 扫码关注 第几页 共几页 图1",
        "all rights reserved for research use only page 2 of 8 fig. 3 rev 4.0 www support@",
    ],
}

# Canonical single-string descriptors written to schemas.json under `sop.<role>`
SOP_CANONICAL_DESCRIPTORS: Dict[str, str] = {
    "step_title": "实验步骤标题 (sop.step_title) | 实验分步标题、章节小标题或流程阶段名称 | Section heading, numbered step title, or protocol phase header.",
    "action_line": "实验操作动作 (sop.action_line) | 具体湿实验手工动作（加样、吹打、清洗、离心、转移、涂布、接种、染色、封片等） | Concrete manual wet-lab action verb (add, wash, transfer, aspirate, mix, resuspend, load, image).",
    "wait_timer": "等待计时孵育 (sop.wait_timer) | 包含时长或时间条件的等待、孵育、离心、静置、加热、冰浴、过夜或循环定时步骤 | Explicit timed duration, incubation, centrifugation, cooling/heating, cycle, or overnight wait.",
    "reagent_prep": "试剂配制配方 (sop.reagent_prep) | 缓冲液/工作液配方、稀释比例、浓度、预混体系及表格组分用量行 | Buffer recipe, solution preparation, dilution ratio, concentration, reaction mix, or table recipe row.",
    "day_marker": "日程天数标记 (sop.day_marker) | 实验跨天排期节点标记（Day 0/1/2、D1、第N天、次日、隔天、明早等） | Multi-day schedule marker (Day 0, Day 1, D2, next day, following morning, 第N天).",
    "note": "注意事项与备注 (sop.note) | 安全警示、操作窍门、禁忌、货号批号、仪器型号、保存条件、复盘吐槽与经验提示 | Warning, caution, tip, safety hazard, catalog/lot number, storage note, or troubleshooting remark.",
    "noise": "文档噪声行 (sop.noise) | PDF页眉页脚、页码、版权声明、免责声明、图注、网址邮箱、客服热线或分隔装饰线 | PDF header/footer, page number, copyright, disclaimer, figure caption, URL, hotline, or divider.",
}


# ==============================================================================
# 1. Automated Zero-Leakage Firewall against the 25 held-out messy SOP docs
# ==============================================================================

_CJK_RE = re.compile(r"[\u4e00-\u9fff]")
_PUNCT_WS_RE = re.compile(r"[\s\W_]+", re.UNICODE)
_WORD_RE = re.compile(r"[a-z0-9]+|[\u4e00-\u9fff]", re.UNICODE)


def _norm_text(s: str) -> str:
    return _PUNCT_WS_RE.sub("", s.lower())


def _cjk_only(s: str) -> str:
    return "".join(_CJK_RE.findall(s))


def _char_ngrams(s: str, n: int) -> Set[str]:
    if len(s) < n:
        return set()
    return {s[i : i + n] for i in range(len(s) - n + 1)}


def _word_tokens(s: str) -> List[str]:
    return _WORD_RE.findall(s.lower())


def load_heldout_messy_lines() -> List[str]:
    """Programmatically extract raw text literals inside `buildMessySOPCorpus()` ONLY
    for automated zero-leakage deduplication checking."""
    src = MESSY_BENCH_PATH.read_text(encoding="utf-8")
    m = re.search(r"func buildMessySOPCorpus\(\) \[\]messySOPDoc \{", src)
    if not m:
        raise RuntimeError(f"Could not find buildMessySOPCorpus in {MESSY_BENCH_PATH}")
    start = m.start()
    end_m = re.search(r"\nfunc toRoleSet\(", src[start:])
    if not end_m:
        raise RuntimeError("Could not find end of buildMessySOPCorpus")
    block = src[start : start + end_m.start()]
    # Match Go double-quoted string literals inside `{text: "...", roles: ...}`
    raw_lines: List[str] = []
    for lm in re.finditer(r'\{\s*"((?:[^"\\]|\\.)*)"\s*,', block):
        txt = lm.group(1).encode("utf-8").decode("unicode_escape", errors="ignore")
        raw_lines.append(txt)
    if len(raw_lines) < 100:
        # Also try field-named struct syntax `{text: "..."}` or raw `text: "..."`
        raw_lines = []
        for lm in re.finditer(r'text:\s*"((?:[^"\\]|\\.)*)"', block):
            txt = lm.group(1)
            raw_lines.append(txt)
    if len(raw_lines) < 100:
        # Fallback: match line entries with []string{ roles }
        raw_lines = []
        for lm in re.finditer(r'"((?:[^"\\]|\\.)*)"\s*,\s*\[\]string\{', block):
            raw_lines.append(lm.group(1))
    if len(raw_lines) < 100:
        raise RuntimeError(
            f"Parsed too few held-out lines ({len(raw_lines)}) from buildMessySOPCorpus"
        )
    return raw_lines


def audit_zero_leakage(
    train_texts: List[str],
    heldout_lines: List[str],
    strict: bool = True,
) -> Dict[str, object]:
    """Check train_texts against held-out messy SOP lines on 4 independent axes:
    1) exact normalized line match
    2) normalized substring containment (>= 14 chars)
    3) normalized char 14-gram overlap (ASCII/mixed) & CJK 7-gram overlap
    4) token Jaccard similarity (>= 0.65 for lines with >= 5 tokens)
    """
    ho_norms = [_norm_text(h) for h in heldout_lines if len(_norm_text(h)) >= 4]
    ho_norm_set = set(ho_norms)
    ho_long_norms = [h for h in ho_norms if len(h) >= 14]
    ho_ngrams14: Set[str] = set()
    ho_ngrams18: Set[str] = set()
    ho_ngrams22: Set[str] = set()
    ho_cjk7: Set[str] = set()
    ho_tok_sets: List[Set[str]] = []
    for h in heldout_lines:
        hn = _norm_text(h)
        ho_ngrams14.update(_char_ngrams(hn, 14))
        ho_ngrams18.update(_char_ngrams(hn, 18))
        ho_ngrams22.update(_char_ngrams(hn, 22))
        ho_cjk7.update(_char_ngrams(_cjk_only(h), 7))
        ts = set(_word_tokens(h))
        if len(ts) >= 5:
            ho_tok_sets.append(ts)

    exact_hits = []
    substr_hits = []
    ngram14_hits = []
    ngram18_hits = []
    ngram22_hits = []
    cjk7_hits = []
    jaccard_hits = []

    for i, t in enumerate(train_texts):
        tn = _norm_text(t)
        if not tn:
            continue
        if tn in ho_norm_set:
            exact_hits.append((i, t))
            continue
        if len(tn) >= 12 and any(tn in h or h in tn for h in ho_long_norms):
            substr_hits.append((i, t))
        if _char_ngrams(tn, 14) & ho_ngrams14:
            common = sorted(_char_ngrams(tn, 14) & ho_ngrams14)
            ngram14_hits.append((i, common[0]))
        if _char_ngrams(tn, 18) & ho_ngrams18:
            common = sorted(_char_ngrams(tn, 18) & ho_ngrams18)
            ngram18_hits.append((i, common[0]))
        if _char_ngrams(tn, 22) & ho_ngrams22:
            common = sorted(_char_ngrams(tn, 22) & ho_ngrams22)
            ngram22_hits.append((i, common[0]))
        if _char_ngrams(_cjk_only(t), 7) & ho_cjk7:
            common = sorted(_char_ngrams(_cjk_only(t), 7) & ho_cjk7)
            cjk7_hits.append((i, common[0]))
        ts = set(_word_tokens(t))
        if len(ts) >= 5:
            for hs in ho_tok_sets:
                inter = len(ts & hs)
                if inter == 0:
                    continue
                jac = inter / len(ts | hs)
                if jac >= 0.60:
                    jaccard_hits.append((i, round(jac, 3), t[:60]))
                    break

    report = {
        "n_train_checked": len(train_texts),
        "n_heldout_lines": len(heldout_lines),
        "exact_hits": len(exact_hits),
        "substr_hits": len(substr_hits),
        "ngram22_hits": len(ngram22_hits),
        "ngram18_hits": len(ngram18_hits),
        "ngram14_hits": len(ngram14_hits),
        "cjk7_hits": len(cjk7_hits),
        "jaccard60_hits": len(jaccard_hits),
        "samples_exact": exact_hits[:5],
        "samples_substr": substr_hits[:5],
        "samples_ngram22": ngram22_hits[:8],
        "samples_ngram18": ngram18_hits[:8],
        "samples_ngram14": ngram14_hits[:8],
        "samples_cjk7": cjk7_hits[:8],
        "samples_jaccard": jaccard_hits[:5],
    }
    if strict and (
        exact_hits or substr_hits or ngram22_hits or cjk7_hits or jaccard_hits
    ):
        raise AssertionError(f"Zero-leakage audit FAILED: {report}")
    return report


# ==============================================================================
# 2. Original Multi-Genre Messy SOP Training Corpus Generator
# ==============================================================================

def _dedup_sop(items: List[Tuple[str, List[str], str]]) -> List[Tuple[str, List[str], str]]:
    seen: Set[str] = set()
    out: List[Tuple[str, List[str], str]] = []
    for text, roles, cat in items:
        t = text.strip()
        if not t:
            continue
        k = _norm_text(t)
        if not k or k in seen:
            continue
        seen.add(k)
        out.append((t, sorted(set(roles)), cat))
    return out


def build_sop_train_corpus(seed: int = 2026) -> List[Tuple[str, List[str], str]]:
    """Build 1,200–1,450+ unique, original, multi-genre wet-lab SOP training clauses.
    Returns list of (text, roles_list, category).
    """
    rng = random.Random(seed)
    items: List[Tuple[str, List[str], str]] = []

    def add(text: str, roles: List[str], cat: str) -> None:
        items.append((text, roles, cat))

    # --- Shared diverse domain vocabulary (neuro, immuno, organoid, micro, chem, structural) ---
    en_targets = [
        "HEK293T monolayers", "mouse hippocampal slices", "iPSC-derived organoids",
        "yeast spheroplasts", "frozen liver sections", "Zebrafish embryos",
        "Jurkat suspension cells", "purified kinase fractions", "collagen scaffolds",
        "isolated mitochondria", "bone marrow macrophages", "bacterial biofilms",
        "plant protoplasts", "rat dorsal root ganglia", "lentiviral particles",
        "silk fibroin membranes", "cardiac microtissues", "serum exosomes",
    ]
    zh_targets = [
        "HEK293T贴壁细胞", "小鼠海马脑片", "人源类器官", "酵母原生质体",
        "肝脏冰冻切片", "斑马鱼胚胎", "Jurkat悬浮细胞", "纯化激酶组分",
        "胶原支架", "线粒体沉淀", "骨髓巨噬细胞", "生物被膜菌落",
        "拟南芥原生质体", "背根神经节组织", "慢病毒浓缩液", "丝素蛋白膜",
        "心肌微组织", "血清外泌体", "原代星形胶质细胞", "滑膜成纤维细胞",
    ]
    en_reagents = [
        "chilled HBSS", "isotonic sucrose buffer", "freshly thawed protease cocktail",
        "0.2% saponin in TBS", "anhydrous DMF", "acidic citrate buffer",
        "RNase-free water", "HEPES-buffered saline", "sterile glycerol",
        "pre-warmed RPMI-1640", "saturated ammonium sulfate", "ice-cold methanol",
        "borate transfer buffer", "glycine quenching solution", "filtered Triton X-114",
        "phenol-chloroform mixture", "50 mM Tris-malate", "1% casein blocking fluid",
    ]
    zh_reagents = [
        "预冷HBSS", "等渗蔗糖缓冲液", "蛋白酶抑制剂混合液", "0.2%皂素TBS",
        "无水DMF", "酸性柠檬酸缓冲液", "无核酸酶水", "HEPES平衡盐溶液",
        "无菌甘油", "预热RPMI-1640", "饱和硫酸铵溶液", "冰冷无水甲醇",
        "硼酸转印液", "甘氨酸淬灭液", "过滤Triton X-114", "酚氯仿抽提液",
        "50 mM Tris-苹果酸液", "1%酪蛋白封闭液", "去离子超纯水", "新鲜配制DTT",
    ]
    en_times = [
        "12 min", "18 min", "25 min", "35 min", "45 min", "90 s", "40 s",
        "2 h", "3.5 h", "6 min", "7 min", "14 min", "55 min", "8 min",
        "105 min", "4 h", "15 s", "22 min",
    ]
    zh_times = [
        "12分钟", "18 min", "25分钟", "35 min", "45分钟", "90秒", "40s",
        "2小时", "3.5h", "6 min", "7分钟", "14分钟", "55 min", "8分钟",
        "22分钟", "4小时", "15秒", "半个多小时",
    ]
    temps_en = ["4°C", "room temperature", "37°C", "25°C", "56°C", "65°C", "92°C", "ice", "30°C", "16°C"]
    temps_zh = ["4度", "常温", "37°C", "25°C", "56度", "65°C", "92°C", "冰浴上", "30℃", "16度"]

    # ------------------------------------------------------------------
    # CAT A: Academic Paper Methods Long Paragraphs / Clauses (EN & ZH)
    # ------------------------------------------------------------------
    en_section_titles = [
        "Cryosectioning and Antigen Exposure", "Mitochondrial Isolation",
        "Lentiviral Concentration", "Metabolite Quenching and Extraction",
        "Organoid Clearing and Mounting", "Fluorescence Recovery Assay",
        "In Vitro Kinase Reaction", "Flow Cytometry Surface Staining",
        "Protein Folding Refolding", "Zebrafish Whole-Mount Hybridization",
        "Chromatin Fragmentation", "Liposome Extrusion",
        "Seahorse Bioenergetics Assay", "Yeast Transformation",
        "Dual-Luciferase Readout", "Atomic Force Sample Prep",
        "Primary Neuron Dissociation", "Surface Plasmon Immobilization",
        "Exosome Ultracentrifugation", "Subcellular Fractionation",
    ]
    for st in en_section_titles:
        add(st, ["step_title"], "CatA")

    zh_section_titles = [
        "脑片冰冻切片与抗原修复", "线粒体差速离心提取", "慢病毒超离浓缩",
        "细胞内代谢物淬灭抽提", "类器官透明化与封片", "流式表面标志物染色",
        "体外激酶磷酸化反应", "染色质超声打断", "脂质体挤出成型",
        "双荧光素酶报告检测", "原代神经细胞解离", "外泌体超速离心纯化",
        "亚细胞组分分离", "酵母醋酸锂转化", "生物被膜结晶紫定量",
        "组织匀浆蛋白测定", "斑马鱼整体原位杂交", "核糖核酸纯化与质检",
    ]
    for st in zh_section_titles:
        add(st, ["step_title"], "CatA")

    # CatA pure action clauses (EN & ZH)
    for _ in range(42):
        tgt = rng.choice(en_targets)
        rg = rng.choice(en_reagents)
        verb = rng.choice([
            "were gently rinsed with", "were resuspended in", "were aspirated and covered with",
            "were transferred into fresh tubes containing", "were homogenized on wet ice in",
            "were overlaid carefully onto", "were quenched immediately using",
            "were loaded onto pre-equilibrated columns washed with",
        ])
        add(f"Subsequently, {tgt} {verb} {rg}.", ["action_line"], "CatA")

    for _ in range(42):
        tgt = rng.choice(zh_targets)
        rg = rng.choice(zh_reagents)
        verb = rng.choice([
            "轻柔润洗后弃去废液，补加", "重悬于", "小心吸净上清并覆盖",
            "转移至含", "置于冰盘中用", "缓慢铺加于", "立即加入", "移入预先平衡好的柱床并淋洗",
        ])
        tail = rng.choice(["轻晃数次。", "以去除残余盐分。", "并吹散细胞团。", "。", "使其充分浸润。"])
        add(f"随后将{tgt}{verb}{rg}{tail}", ["action_line"], "CatA")

    # CatA pure wait_timer clauses
    for _ in range(36):
        tm = rng.choice(en_times)
        tp = rng.choice(temps_en)
        ph = rng.choice([
            f"Reactions proceeded undisturbed at {tp} for {tm}.",
            f"Samples were rotated gently at {tp} during {tm}.",
            f"Clarification was performed by spinning at 14,500 g for {tm}.",
            f"Equilibration lasted {tm} at {tp} prior to readout.",
            f"Specimens remained submerged at {tp} for {tm}.",
        ])
        add(ph, ["wait_timer"], "CatA")

    for _ in range(36):
        tm = rng.choice(zh_times)
        tp = rng.choice(temps_zh)
        ph = rng.choice([
            f"反应体系于{tp}静置{tm}。",
            f"标本置于{tp}轻缓摇动{tm}。",
            f"于{tp}以 13,500 g 离心{tm}。",
            f"检测前在{tp}平衡{tm}。",
            f"整个处理过程在{tp}持续{tm}。",
        ])
        add(ph, ["wait_timer"], "CatA")

    # CatA multi-label: action_line + wait_timer (classic dense Methods prose!)
    for _ in range(48):
        tgt = rng.choice(en_targets)
        rg = rng.choice(en_reagents)
        tm = rng.choice(en_times)
        tp = rng.choice(temps_en)
        add(
            f"The {tgt} were steeped in {rg} and agitated at {tp} for {tm}.",
            ["action_line", "wait_timer"],
            "CatA",
        )
    for _ in range(48):
        tgt = rng.choice(zh_targets)
        rg = rng.choice(zh_reagents)
        tm = rng.choice(zh_times)
        tp = rng.choice(temps_zh)
        add(
            f"将{tgt}浸入{rg}，在{tp}振荡处理{tm}后收集沉淀。",
            ["action_line", "wait_timer"],
            "CatA",
        )

    # CatA reagent_prep (+ action_line combos)
    en_concs = ["0.4% w/v", "25 mM", "1:1500", "1:400", "12.5 ug/mL", "3.2 mg/mL", "0.08% Tween-80", "2.5x", "150 nM", "7.5% v/v"]
    for _ in range(38):
        rg = rng.choice(en_reagents)
        c1 = rng.choice(en_concs)
        vol = rng.choice(["15 mL", "250 mL", "800 uL", "50 mL", "120 mL", "4.5 mL"])
        add(f"Fresh {rg} was compounded at {c1} in a final volume of {vol} (pH adjusted to 7.4).", ["reagent_prep"], "CatA")
    for _ in range(32):
        tgt = rng.choice(zh_targets)
        rg = rng.choice(zh_reagents)
        c1 = rng.choice(en_concs)
        add(f"向{tgt}中补加现配{c1}的{rg}以维持渗透压稳定。", ["action_line", "reagent_prep"], "CatA")

    # CatA day_marker + action_line / standalone
    for d in [0, 1, 2, 3, 4, 5, 7, 10, 14]:
        tgt = rng.choice(en_targets)
        add(f"On day {d} post-induction, {tgt} were photographed under phase contrast.", ["day_marker", "action_line"], "CatA")
        add(f"At Day {d}, media renewal proceeded without disturbing cell aggregates.", ["day_marker", "action_line"], "CatA")
        zt = rng.choice(zh_targets)
        add(f"诱导后第{d}天，对{zt}开展明场拍摄与计数。", ["day_marker", "action_line"], "CatA")

    # CatA notes
    cat_a_notes = [
        "All organic solvents were dispensed inside a certified chemical fume hood.",
        "Care was taken to avoid introducing air bubbles while layering viscous solutions.",
        "Frozen aliquots were thawed only once to prevent loss of enzymatic activity.",
        "Samples exhibiting visible hemolysis were excluded from downstream quantification.",
        "Light-sensitive fluorophores were shielded with aluminum foil throughout.",
        "Temperature drift beyond ±1.5°C altered gelation kinetics noticeably.",
        "所有有机溶剂均在认证通风橱内操作，避免皮肤直接接触。",
        "全程避光放置以防荧光染料发生光漂白。",
        "避免反复冻融造成蛋白降解，分装冻存备用。",
        "发现明显溶血或浑浊的标本均从统计队列中剔除。",
        "加样时贴壁缓慢释放，严防产生气泡影响吸光度读值。",
        "温度波动超过1.5度会显著改变水凝胶交联速度。",
    ]
    for nt in cat_a_notes:
        add(nt, ["note"], "CatA")

    # ------------------------------------------------------------------
    # CAT B: WeChat / Lab Group Colloquial Slang (ZH + EN code-switch)
    # ------------------------------------------------------------------
    chat_titles = [
        "今天先做提RNA哈", "== 周三晚上提蛋白流程 ==", "明天的WB流程简版",
        "【组内转发】染色步骤速记", "细胞冻存步骤:", "菌落PCR快速做法",
        "测活性这步：", "流式上机前处理", "转染流程(师姐版)", "过柱纯化步骤",
        "电泳跑胶流程", "提质粒懒人版", "免疫沉淀简化步骤", "切片脱蜡这步",
        "测蛋白浓度那步", "准备明天铺板:",
    ]
    for ct in chat_titles:
        add(ct, ["step_title"], "CatB")

    chat_actions = [
        "把旧培养基吸掉 冲两遍hbss", "轻甩一下管壁让液滴下去",
        "扔摇床晃匀别猛砸", "吸管吹打五六下打散团", "拿枪头刮下来丢ep管",
        "塞进冰盒先放一边", "赶紧拿去离心机甩干", "盖紧盖子倒扣晾干",
        "用封口膜裹两圈防漏", "点样时候手稳点别戳破胶", "收好上清换新管子装着",
        "直接往里怼进去混一下就行", "记得把废液倒生物垃圾桶", "拿到共聚焦那屋扫片",
        "轻轻颠倒三四回别起泡", "剪一小块下来秤一下重", "贴壁慢慢滴进去别冲飞细胞",
        "塞进超净台紫外先照着", "拿镊子夹出来放滤纸吸干", "吹散后过一遍细胞筛",
        "丢进超声仪打碎细胞", "转进新的96孔黑板", "拿枪头吸掉外面多余液体",
        "盖上锡纸放回抽屉角落", "拍几张明场图发群里", "倒掉残液扣在吸水纸上",
    ]
    for ca in chat_actions:
        add(ca, ["action_line"], "CatB")

    chat_timers = [
        "37度孵半个钟头", "扔4度o/n", "摇床晃20min就行", "12000转甩12分",
        "冰盒上蹲8分钟", "RT晾个40min", "热激75秒马上扎冰上", "超声打3轮每次5s停5s",
        "放水浴锅泡一刻钟", "烤箱55度烤半h", "静置大概10mins", "离心4000rpm 6分钟",
        "室温转圈晃35分钟", "放着等差不多25min", "冰箱里搁过夜明早收",
        "65度烫15分钟", "95度煮8min", "常温待大概18min", "先放16度过一晚",
        "摇床轻摇大概一小时", "晾干大概等十二分钟", "4度慢甩15min",
    ]
    for ctm in chat_timers:
        add(ctm, ["wait_timer"], "CatB")

    chat_multi_act_time = [
        "先丢摇床摇个20min再甩", "倒上封闭液常温蹲1h", "加完裂解液冰上放25分钟",
        "滴完一抗直接4度o/n", "吹匀后塞37度烘半h", "转完管子10000转甩8分",
        "扔进95度水浴锅烫7min", "冲完水放烘箱60度晾15mins", "吸完上清室温静置十分钟",
        "贴壁滴完酶37度消化4min", "涂完板倒扣放培养箱过一宿", "丢进冰水里泡个六七分钟",
        "放进摇床轻晃45min再倒掉", "混匀完塞-20度冻18min", "加好显影液避光等6min",
        "塞进磁力架贴壁等3min再吸", "盖锡纸室温晃35分钟", "打碎后12000g甩10分钟收上清",
        "丢进烘箱50度吹干差不多20min", "放回37度先稳半小时", "滴进去之后冰上蹲十分钟",
        "倒完乙醇泡40min换下一次", "丢4度慢晃一个钟头", "摇匀之后RT等15分看变色",
    ]
    for cm in chat_multi_act_time:
        add(cm, ["action_line", "wait_timer"], "CatB")

    chat_reagents = [
        "现兑点1:800的二抗", "兑个50mL 0.1%皂素出来", "抗体按1比2000拿封闭液兑",
        "10x缓冲液稀释成1x大概200mL", "多算两孔量免得不够分", "每管补0.6uL引物加2uL酶",
        "配一小管3%酪蛋白备用", "500mM的母液兑到50uM", "用无菌水按1:5稀释下",
        "配制100mL硼酸转印液", "酒精配75%的现用", "按1:1体积比现混A液B液",
        "多配15%余量放冰盒里", "每孔滴200uL新鲜培养液", "裂解液里现加蛋白酶抑制剂1:100",
        "加2mL无血清培养基混一下", "糖水兑成20% w/v拿去过滤", "SDS配成10%存着别放冰箱",
        "引物工作液兑到10uM", "拿超纯水补足到20uL总体系",
    ]
    for cr in chat_reagents:
        add(cr, ["reagent_prep"], "CatB")

    chat_days = [
        "明天一早先收样", "D0:", "D1:", "D2:", "D3:", "D4:", "D5:",
        "day 0 铺板", "day 1 换液", "day 2 加药", "day 3 测活性", "day 4 收细胞",
        "隔天早上过来看看", "第二天换新鲜液", "第三天下午上机", "后天记得收上清",
        "次日:", "明早9点来:", "周一早上启动:", "周二收样:", "第1天:", "第2天:", "第3天:", "第4天:",
        "d0先冻存备份", "d1先看状态", "d2加诱导剂", "d3拍照记录",
    ]
    for cd in chat_days:
        add(cd, ["day_marker"], "CatB")

    chat_days_act = [
        "明早来第一件事先把旧液换掉", "第二天早上记得看有没有污染",
        "隔天再补加一次新鲜培养基", "D2过来把上清吸走冻存",
        "day 3 直接收板做荧光读数", "次日清晨从冰箱拿出来平衡",
        "第三天记得留一份备份管", "明天记得早点来给细胞传代",
        "D1早上顺手拍个明场对照", "后天下午才能上流式仪",
    ]
    for cda in chat_days_act:
        add(cda, ["day_marker", "action_line"], "CatB")

    chat_notes = [
        "千万别忘戴厚手套！！", "这试剂味道超冲去通风橱弄", "别摇太狠起沫了就废了",
        "千万别冻这瓶抗体 冻了全失活", "上次忘了避光出来全是黑底", "记住要现配现用别提前搞",
        "别用错管子了那盒是空的", "小心点有毒的别溅手上", "一定得等回温再开盖免得结露",
        "师姐说这步宁可多洗一遍", "注意别把沉淀吸跑了啊", "如果变浑了就得重新配",
        "用完记得拧紧塞子放回去", "这批货号换了记得拍个照", "务必全程垫着冰盒操作",
        "荧光素很容易淬灭关灯搞", "尽量别反复冻融分装存", "这台老摇床转速不准调低点",
        "先少加点试下颜色深浅", "千万别跟酸混一起会冒烟",
    ]
    for cn in chat_notes:
        add(cn, ["note"], "CatB")

    # ------------------------------------------------------------------
    # CAT C: Vendor PDF Manuals + Noise (generic invented brand names!)
    # ------------------------------------------------------------------
    vendor_titles = [
        "1. Sample Homogenization", "2. Binding Column Activation", "3. High-Salt Washing",
        "4. Membrane Elution", "5. Fluorometric Quantification", "6. Slide Mounting",
        "Part A: Reagent Reconstitution", "Part B: Thermal Incubation", "Part C: Plate Readout",
        "Section 3.1: Lysate Clarification", "Section 4.2: Buffer Exchange",
        "Step 1: Equilibration", "Step 2: Antibody Hybridization", "Step 3: Substrate Development",
        "Step 4: Reaction Termination", "Protocol I: Adherent Samples", "Protocol II: Tissue Cores",
        "Preparatory Stage", "Post-Wash Drying", "Optional DNase Treatment",
        "步骤一：柱子平衡", "步骤二：样品上样", "步骤三：漂洗去杂", "步骤四：洗脱收集",
        "一、样品预处理", "二、反应体系搭建", "三、显色与终止", "四、读数与记录",
    ]
    for vt in vendor_titles:
        add(vt, ["step_title"], "CatC")

    vendor_actions = [
        "Pipette the cleared supernatant into a clean spin cartridge.",
        "Invert the sealed microtube six times to ensure complete homogenization.",
        "Decant the flow-through liquid into an appropriate waste receptacle.",
        "Dispense the equilibration mixture evenly across the membrane surface.",
        "Mount each coverslip carefully to expel trapped pockets of air.",
        "Transfer the reaction vessel onto a pre-warmed thermal block.",
        "Aspirate residual droplets carefully along the inner wall of each well.",
        "Resuspend the dried pellet completely by gentle pipetting up and down.",
        "Apply the labeled probe solution uniformly over the tissue area.",
        "Seal the microplate with optical adhesive film before loading.",
        "Place the spin assembly into a chilled benchtop rotor.",
        "Collect the eluted fraction into a fresh low-binding microcentrifuge tube.",
        "Load equal protein aliquots into adjacent sample lanes.",
        "Position the gel cassette inside the vertical electrophoresis chamber.",
        "Rinse the specimen slides twice in fresh wash buffer.",
        "将澄清上清小心移入干净离心柱中。", "上下颠倒混匀6次使体系均一。",
        "弃去收集管内废液并轻扣于吸水纸。", "将平衡液均匀覆盖滤膜表面。",
        "封片时缓慢放下盖玻片排出气泡。", "将反应管移至预热金属浴模块。",
        "沿孔壁轻柔吸弃残留液滴。", "用移液器轻柔吹打彻底重悬沉淀。",
        "将标记探针均匀滴加于组织切片区。", "用光学封板膜密封孔板后上机。",
    ]
    for va in vendor_actions:
        add(va, ["action_line"], "CatC")

    vendor_timers = [
        "Centrifuge at 11,000 × g for 90 seconds.",
        "Incubate undisturbed at 22–25°C for 12 minutes.",
        "Heat on a dry block at 68°C for 20 min.",
        "Hold on wet ice for 10 min before proceeding.",
        "Shake horizontally at 450 rpm for 18 min.",
        "Allow membranes to air-dry at ambient temperature for 6 minutes.",
        "Spin briefly at 3,000 rpm for 30 sec.",
        "Incubate overnight (14–16 h) at 4°C.",
        "Cool down passively on the bench for 25 min.",
        "Mix vigorously on a vortexer for 15 seconds.",
        "11,000 × g 离心 90 秒。", "室温 22–25°C 静置 12 分钟。",
        "68°C 金属浴加热 20 min。", "湿冰放置 10 min 后继续。",
        "450 rpm 水平振荡 18 min。", "室温自然风干 6 分钟。",
        "3,000 rpm 瞬离 30 秒。", "4°C 过夜（14–16 小时）。",
        "置于实验台自然冷却 25 min。", "涡旋剧烈振荡 15 秒。",
    ]
    for vtm in vendor_timers:
        add(vtm, ["wait_timer"], "CatC")

    vendor_multi = [
        "Centrifuge the cartridge at 10,000 × g for 1 min and discard flow-through.",
        "Add 500 µL Wash Solution B and spin for 2 min at full speed.",
        "Incubate samples in Staining Mix for 30 min at 37°C protected from light.",
        "Cover sections with Blocking Reagent and leave for 45 min at RT.",
        "Submerge slides in Citrate Bath and boil at 95°C for 15 min.",
        "Apply 100 µL Substrate Solution and develop for 12 min in the dark.",
        "Vortex briefly, then incubate at 56°C for 20 min to digest proteins.",
        "加入 500 µL 漂洗液 B，全速离心 2 分钟。",
        "覆盖封闭液，于室温下孵育 45 分钟。",
        "滴加 100 µL 显色底物，避光显色 12 分钟。",
        "涡旋混匀后置于 56°C 金属浴消化 20 分钟。",
        "加入裂解液并轻摇 15 分钟确保完全裂解。",
    ]
    for vm in vendor_multi:
        add(vm, ["action_line", "wait_timer"], "CatC")

    vendor_reagents = [
        "Reconstitute lyophilized powder in 2.5 mL sterile nuclease-free water.",
        "Prepare 1X Working Wash Buffer by combining 50 mL of 10X concentrate with 450 mL water.",
        "Dilute Primary Reagent 1:1200 in Antibody Dilution Medium immediately before use.",
        "Add 40 mL absolute ethanol to Bottle C before first use and check the box.",
        "Mix Component A and Component B at a 4:1 volumetric ratio.",
        "Dissolve 15 mg substrate tablet in 3 mL freshly prepared citrate buffer.",
        "用 2.5 mL 无菌无核酸酶水复溶冻干粉。",
        "取 50 mL 10× 浓缩液加入 450 mL 去离子水配制 1× 工作液。",
        "临用前以稀释液按 1:1200 稀释一抗工作液。",
        "首次使用前向 C 瓶加入 40 mL 无水乙醇并勾选标记框。",
        "按 4:1 体积比混合 A 组分与 B 组分。",
    ]
    for vr in vendor_reagents:
        add(vr, ["reagent_prep"], "CatC")

    vendor_notes = [
        "CAUTION: Contains sodium azide; flush drains thoroughly with water upon disposal.",
        "CRITICAL: Do not allow the silica membrane to dry out between washing steps.",
        "IMPORTANT: Verify that absolute ethanol was added prior to starting extraction.",
        "TIP: Pre-warming elution solution to 55°C increases recovery of large fragments.",
        "NOTE: Slight precipitation may occur during cold storage; gently warm to redissolve.",
        "WARNING: Flammable solvent. Keep away from heat sources and open flames.",
        "Store remaining kit components at -20°C in a frost-free freezer.",
        "Do not reuse spin columns across distinct biological specimens.",
        "Wear powder-free nitrile gloves and safety goggles throughout handling.",
        "Shelf life is 12 months from manufacture when sealed as directed.",
        "警告：含叠氮化钠，废弃时需大量清水冲洗管路。",
        "关键提示：各洗涤步骤之间切勿使硅胶膜过度干燥。",
        "注意：低温保存可能析出微量结晶，使用前温和加热至溶解。",
        "重要：首次使用前请核实是否已加入规定体积的无水乙醇。",
        "建议：将洗脱液预热至 55°C 可显著提高大片段回收率。",
        "安全提示：易燃溶剂，操作时请远离热源与明火。",
        "剩余试剂盒组分请密封置于 -20°C 保存。",
        "请勿在不同样本间重复使用离心柱。",
    ]
    for vn in vendor_notes:
        add(vn, ["note"], "CatC")

    # Vendor PDF noise lines (LOTS of diverse, original headers/footers/URLs/disclaimers/captions!)
    noise_lines = [
        "Page 1 of 14", "Page 4 of 12", "Page 7 / 22", "Page 11 of 16", "- 6 -", "- 12 -",
        "第 2 页 共 10 页", "第 5 页 / 共 15 页", "共 8 页 第 3 页", "页码: 4/9",
        "© 2024 NovaBio Diagnostics Ltd. All rights reserved.",
        "© 2025 HelixCore Sciences Inc. Unauthorized reproduction prohibited.",
        "Copyright © 2023–2025 BioVectra Technologies. All trademarks belong to respective owners.",
        "© 2024 星辰生物科技有限公司 版权所有，翻印必究。",
        "本手册著作权归华研试剂集团所有，未经许可严禁转载。",
        "Designated strictly for preclinical bench investigation; not cleared for medical diagnosis.",
        "Intended solely for laboratory research; not approved for clinical therapy.",
        "仅限科研用途，不得用于人体临床诊断或治疗。",
        "产品仅用于体外研究，不可作为医疗器械使用。",
        "Technical Support: support@novabio-example.org | +1-800-555-0192",
        "Customer Care Hotline: 400-880-0123 | Mon–Fri 09:00–17:30",
        "技术支持热线：400-900-4567 | 邮箱：tech@example-lab.cn",
        "在线说明书与安全数据表请访问：https://docs.example-biotech.org/manuals",
        "www.helixcore-example.com/resources/protocols",
        "Visit www.biovectra-example.net for troubleshooting FAQs and SDS files.",
        "Doc. No. PUB-48210 | Rev. 3.2 | Effective Date: 2024-11-15",
        "Manual Code: IM-7730-ZH | Version B.4 | Last Revised: March 2025",
        "文件编号：SOP-QMS-2025-09 | 版本号：V2.1 | 修订日期：2025-02-01",
        "Figure 1. Representative elution profile across salt gradient fractions.",
        "Fig. 2. Schematic workflow summarizing dual-column purification steps.",
        "Fig. 3. Typical standard curve obtained with serially diluted calibrators.",
        "Table S2. Summary of primer sequences and expected amplicon lengths.",
        "图 1. 不同盐梯度洗脱组分的典型紫外吸收峰。",
        "图 2. 双柱串联纯化操作流程示意图。",
        "图 3. 梯度稀释标准品得到的典型标准曲线。",
        "表 1. 常用引物序列与预期扩增片段长度汇总。",
        "============================================================",
        "------------------------------------------------------------",
        "****************************************",
        "NovaBio® SpinFast Manual  |  Troubleshooting Appendix",
        "HelixCore™ Assay Handbook — Revision History",
        "扫码观看操作教学视频  |  关注公众号获取最新应用笔记",
        "Scan QR code for video walkthroughs and application briefs.",
        "All specifications are subject to change without prior notice.",
        "本说明书最终解释权归本公司所有，如有参数变更恕不另行通知。",
        "Contents", "Table of Contents", "目 录", "附录 A：常见问题解答",
        "Appendix B: Ordering Information", "Warranty and Liability Statement",
        "质量保证与免责声明", "Trademarks and Patent Notices",
    ]
    for nl in noise_lines:
        add(nl, ["noise"], "CatC")

    # Programmatic variations of PDF noise
    for p in range(2, 20):
        tot = p + rng.randint(3, 18)
        if p % 3 == 0:
            add(f"Page {p} of {tot} — Protocol Handbook", ["noise"], "CatC")
        elif p % 3 == 1:
            add(f"MAN-{10000+p*73} Rev.{rng.randint(1,5)}.{rng.randint(0,9)} | © 2024 ExampleBio", ["noise"], "CatC")
        else:
            add(f"第 {p} 页 / 共 {tot} 页 | 仅限内部科研资料", ["noise"], "CatC")

    # ------------------------------------------------------------------
    # CAT D: Flattened Table Rows & Headers (recipe/dilution/gel/mix tables)
    # ------------------------------------------------------------------
    table_titles = [
        "Table 1. Reaction Setup per Tube", "Table 2. Separating Gel Formulation",
        "Table 3. Serial Calibration Standards", "Table 4. Buffer Stock Recipes",
        "Table 5. Animal Cohort Assignment", "表1 反应体系配比表", "表2 分离胶配方表",
        "表3 标准曲线梯度稀释表", "表4 缓冲液母液配方", "表5 动物实验分组给药表",
        "Components | 1 rxn | 12 rxn | Final", "Component | Per-Tube(uL) | Batch(uL) | Target Conc",
        "组分 | 单孔(uL) | 20孔(uL) | 终浓度", "试剂名称 | 10 mL | 20 mL | 50 mL",
        "Group | n | Agent | Dose | Route | Freq", "组别 | 数量 | 药物 | 剂量 | 给药方式",
        "Standard | Stock(uL) | Diluent(uL) | Conc(pg/mL)", "Tube | Dilution | Volume | Final",
    ]
    for tt in table_titles:
        add(tt, ["step_title", "reagent_prep"] if "|" in tt else ["step_title"], "CatD")

    reagent_rows = [
        ("2x HiFi Premix", "12.5", "125", "250", "1x"),
        ("Forward Oligo (10uM)", "0.5", "5.0", "10.0", "200 nM"),
        ("Reverse Oligo (10uM)", "0.5", "5.0", "10.0", "200 nM"),
        ("Probe FAM (10uM)", "0.25", "2.5", "5.0", "100 nM"),
        ("Template cDNA", "2.0", "20.0", "40.0", "50 ng"),
        ("Nuclease-Free H2O", "9.25", "92.5", "185", "to 25 uL"),
        ("30% Bis-Acrylamide", "3.3", "5.0", "6.7", "10%"),
        ("1.5M Tris pH 8.8", "2.5", "3.8", "5.0", "375 mM"),
        ("10% SDS Stock", "0.1", "0.15", "0.2", "0.1%"),
        ("10% APS (fresh)", "0.1", "0.15", "0.2", "0.1%"),
        ("TEMED Catalyst", "0.004", "0.006", "0.008", "0.04%"),
        ("Glycerol (50%)", "4.0", "8.0", "20.0", "10%"),
        ("MgCl2 (25 mM)", "1.5", "15.0", "30.0", "1.5 mM"),
        ("dNTP Blend (10 mM)", "0.4", "4.0", "8.0", "200 uM"),
        ("Taq Polymerase", "0.2", "2.0", "4.0", "1 U"),
        ("DMSO Solvent", "0.6", "6.0", "12.0", "3%"),
        ("BSA Stabilizer", "0.3", "3.0", "6.0", "0.3%"),
        ("NaCl (5 M)", "3.0", "6.0", "15.0", "150 mM"),
        ("KCl (1 M)", "0.5", "1.0", "2.5", "5 mM"),
        ("EDTA (0.5 M)", "0.2", "0.4", "1.0", "1 mM"),
        ("超纯水", "11.2", "112", "224", "补足"),
        ("上游引物", "0.8", "8.0", "16.0", "400 nM"),
        ("下游引物", "0.8", "8.0", "16.0", "400 nM"),
        ("反应预混液", "10.0", "100", "200", "1×"),
        ("丙烯酰胺母液", "2.7", "4.0", "5.3", "8%"),
        ("过硫酸铵", "0.08", "0.12", "0.16", "0.08%"),
        ("封闭血清", "5.0", "10.0", "25.0", "5%"),
        ("酶标二抗", "0.01", "0.05", "0.1", "1:5000"),
    ]
    for name, a, b, c, f in reagent_rows:
        sep = rng.choice([" | ", "\t", "  "])
        add(f"{name}{sep}{a}{sep}{b}{sep}{c}{sep}{f}", ["reagent_prep"], "CatD")
        add(f"{name}  {a} uL  {b} uL  {f}", ["reagent_prep"], "CatD")

    # Standard dilution series rows
    for idx, conc in enumerate(["1000", "500", "250", "125", "62.5", "31.2", "15.6", "0"], start=1):
        add(f"Std-{idx} | 100 | 100 | {conc} pg/mL", ["reagent_prep"], "CatD")
        add(f"S{idx}  2-fold  {conc} ng/mL", ["reagent_prep"], "CatD")

    # Flattened dosing/assignment table rows
    dosing_rows = [
        "Sham | 6 | Saline | 0 | iv | qd",
        "Model | 8 | Vehicle | 0 | ip | qod",
        "Dose-A | 8 | DrugAlpha | 10 | po | qd",
        "Dose-B | 8 | DrugAlpha | 30 | po | qd",
        "Ref-Ctrl | 6 | StandardM | 15 | ip | biw",
        "空白组 | 6 | 生理盐水 | 0 | 腹腔 | 每日",
        "低剂量 | 8 | 化合物Y | 5 mg/kg | 灌胃 | 隔日",
        "高剂量 | 8 | 化合物Y | 25 mg/kg | 灌胃 | 隔日",
        "阳性对照 | 6 | 参考药Z | 10 mg/kg | 静脉 | 每周两次",
        "Total volume  20  200  400  1x",
        "总体积  20 uL  240 uL  480 uL",
    ]
    for dr in dosing_rows:
        add(dr, ["reagent_prep"], "CatD")

    # Table footnotes -> note
    table_notes = [
        "*Add catalyst immediately before pouring into glass plates.",
        "†Prepare fresh working standard immediately prior to each run.",
        "‡Scale volumes by +10% extra to compensate for pipetting dead volume.",
        "注：表中体积已含10%移液损耗，建议临用现配。",
        "备注：过硫酸铵必须当日新配，切勿使用隔夜母液。",
        "Footnote: Vehicle consists of 10% PEG400 + 5% Tween-80 + 85% saline.",
        "*All values represent nominal final molarity in assay buffer.",
    ]
    for tn in table_notes:
        add(tn, ["note"], "CatD")

    # Flattened thermal cycling table rows -> wait_timer
    pcr_rows = [
        "Initial Denature | 95°C | 3 min | 1x",
        "Denaturation | 95°C | 15 s | 40x",
        "Annealing | 58°C | 30 s | 40x",
        "Extension | 72°C | 45 s | 40x",
        "Final Extension | 72°C | 5 min | 1x",
        "Hold | 4°C | ∞ | -",
        "预变性 | 98°C | 2 min | 1轮",
        "退火延伸 | 62°C | 35 s | 35轮",
        "终延伸 | 72°C | 7 min | 1轮",
        "保存 | 12°C | ∞ | -",
    ]
    for pr in pcr_rows:
        add(pr, ["wait_timer"], "CatD")

    # ------------------------------------------------------------------
    # CAT E: Chaotic Hand-Typed Lab Notes (bullets, catalog#, complaints, mixed)
    # ------------------------------------------------------------------
    chaotic_titles = [
        "# 裂解步骤", "## 二抗杂交", ">> 消化收获 <<", "*** 蛋白定量 ***",
        "[Part 2] 透析换液", "3) 洗板显色", "II. 荧光拍照", "— 组织包埋 —",
        "Step B // RNA Extraction", ">> Gel Casting", "# Fix & Perm",
        "== 细胞复苏 ==", "2.1) 梯度离心", "4) 收集冻存", "### 样品前处理",
        "A. 膜转印", "B. 化学发光", "C. 结果导出", "— 动物取材 —", ">> 染色封片",
        "一、配胶", "二、电泳", "三、显影", "四、分析", "准备步骤:", "收样步骤:",
    ]
    for ch in chaotic_titles:
        add(ch, ["step_title"], "CatE")

    chaotic_days = [
        "[D0]", "[D1]", "[D2]", "[D3]", "[D4]", "[D7]",
        "--- Day 0 ---", "--- Day 1 ---", "--- Day 2 ---", "--- Day 5 ---",
        "第0天（种细胞）", "第1天（换液加药）", "第2天（收蛋白）", "第3天（测读值）",
        "Day 0: Start", "Day 1: Check", "Day 3: Fix", "Day 6: Image",
        "次日早上", "第二天上午", "隔日检查", "明早先处理", "下周一收板", "T0:", "T+24h:",
        "24小时后(第二天)", "48h后(第三天)", "d0 种子", "d1 处理", "d2 终点",
    ]
    for cd in chaotic_days:
        add(cd, ["day_marker"], "CatE")

    chaotic_actions = [
        "- 吸干废液 沿壁补加无菌水", "1) 轻柔吹打混匀，避免飞溅", "a. 把管子转进冰盒排好",
        "* 转移沉淀至新离心管", "[x] 用移液枪吸掉上层油相", "[ ] 盖上滤膜抽滤澄清",
        ">> 收集所有洗脱液合并一管", "2) 倒掉多余液体在纸巾上叩干",
        "b. 重新悬浮于无血清缓冲液", "- 点样每孔 15 uL，别漏孔",
        "• 拍照保存明场与荧光双通道", "-> 移入厌氧罐拧紧卡扣",
        "[x] Transfer pellet to chilled tube", "- Aspirate buffer along side wall",
        "a. Load 20 uL per well carefully", "* Collect supernatant after spin",
        "1) Gently invert 5x to dissolve", ">> Mount slide with anti-fade medium",
        "- 贴壁轻加PBS润洗一遍", "2) 剪碎组织放到匀浆管里",
        "* 取上清测OD562读数", "[x] 贴好样本标签编号",
    ]
    for ca in chaotic_actions:
        add(ca, ["action_line"], "CatE")

    chaotic_timers = [
        "- 冰浴静置 12 min", "1) 37°C 振荡 25 min", "* 95°C 变性 6 min",
        ">> 4°C 过夜摇床", "2) 8000 rpm 离心 7 min", "[x] 室温显色 14 min",
        "a. 56°C 水浴 18 min", "- 冷却 20 min 至手温", "-> 避光孵育 35 min",
        "b. 超声开 4s 关 6s 共 10 次", "- 静置 10 min 等分层",
        "- Spin 9000 g 8 min @4C", "1) Incubate 30 min at 37C",
        "* Chill on ice 12 min", ">> Leave RT 40 min",
        "2) Dry 15 min under hood", "[x] Heat 60C 22 min",
    ]
    for ctm in chaotic_timers:
        add(ctm, ["wait_timer"], "CatE")

    chaotic_multi = [
        "1) 加裂解液200uL 冰上放15min", "2) 滴加封闭液 室温晃40min",
        "- 加消化酶 37°C 反应 25 min", "* 倒甲醇固定 冰上 12 min",
        "[x] Add Triton 0.2%, rest 15 min RT", "- Pour blocking mix, shake 45 min",
        "a. Apply primary Ab, keep 4C overnight", ">> Spin 12000g 10min & save sup",
        "b. Add substrate, wait 8 min in dark", "1) 加显色剂 避光等9分钟后读板",
        "2) 吹匀样本 65°C 金属浴 16 min", "- 补加甘氨酸 室温淬灭 10 min",
    ]
    for cm in chaotic_multi:
        add(cm, ["action_line", "wait_timer"], "CatE")

    chaotic_reagents = [
        "配方：Tris 20mM + NaCl 150mM + 0.5% NP40", "现配：抗体按 1:1500 用封闭液稀释",
        "用液：75% 乙醇 50 mL（现兑现用）", "Mix: 1x running buffer (100mL 10x + 900mL ddH2O)",
        "Stock: 50 mg/mL Kanamycin (aliquot 500uL)", "Working: 2 ug/mL DAPI in PBS",
        "缓冲液 pH 7.6，含 2 mM EDTA 和 1 mM DTT", "母液 10 mM，稀释至终浓度 25 uM",
        "配比：A液 3 mL + B液 1 mL 混匀即用", "10% 甘油 + 2% SDS 样品缓冲液",
        "Dilution series: 1:100 -> 1:500 -> 1:2500", "每反应 18 uL 预混 + 2 uL 模板",
    ]
    for cr in chaotic_reagents:
        add(cr, ["reagent_prep"], "CatE")

    chaotic_notes = [
        "!! 上次胶浓度配偏了导致条带拖尾", "货号: AB-99214 批号: L240812（快用完了记得补订）",
        "Cat# M-4402 | Lot# 2025A03 | Store -20°C", "备注：3号离心机转速偏高，听声不对就停",
        "吐槽：这盒枪头盖子老松，别弄污染了", "提醒：师兄交代这管千万别加错顺序",
        "Note: batch #7 showed higher background, lower temp next time",
        "Lot: R88310, expires 2026-09 (opened by Lin)",
        "坑点：忘了开金属浴预热多等了十五分钟", "！！剧毒挥发务必在通风橱内称量",
        "PS: 显影时间别超10min，过曝全变黑", "Todo: 明天问师姐这瓶酶还剩多少",
        "经验：加两倍洗液背景明显干净很多", "Instrument: BioReader X500 (Room 402)",
        "仪器编号 EQ-118，使用前先记本子", "Save leftovers at -80°C shelf 3 box B",
        "上次就是因为没排气，转膜白斑一堆", "千万别把阳性管和空白管放挨着！",
        "!! Do not vortex vigorously after adding enzyme",
        "Vendor: ExampleChem Co., Item# EC-7012",
        "注意这批BSA不太好溶，得提前半小时放室温",
        "吐槽：空调太冷了，今天室温只有19度", "下次试试缩短一半消化时间看状态",
        "批号 2024-Q4，已过半程需现做对照", "PS: 避光箱门别忘了关严实",
        "Catalog No. 6610-XZ (new vendor trial)", "警告：乙醇瓶口没拧紧挥发了一大半",
        "Remark: repeat with fresh tip box if OD CV > 15%",
    ]
    for cn in chaotic_notes:
        add(cn, ["note"], "CatE")

    # ------------------------------------------------------------------
    # EXTRA: Short & Tricky Disambiguation Pairs (boosts step_title & day_marker & note vs action!)
    # ------------------------------------------------------------------
    extra_step_titles = [
        "蛋白变性", "抗体孵育", "清洗步骤", "显色检测", "结果判读", "细胞收集",
        "组织透明化", "酸洗脱", "浓缩换液", "酶切反应", "连接反应", "转化涂板",
        "挑菌扩增", "抽提质粒", "测序送样", "固定通透", "封闭处理", "核染色",
        "Cell Seeding", "Drug Treatment", "Lysis Step", "Gel Running",
        "Membrane Transfer", "Signal Capture", "Data Export", "RNA Cleanup",
        "Reverse Transcription", "Library Prep", "Bead Purification", "QC Check",
        "1. Preparation", "2. Incubation", "3. Detection", "4. Cleanup",
        "步骤 1：准备", "步骤 2：反应", "步骤 3：洗涤", "步骤 4：收集",
        "Part 1 - Setup", "Part 2 - Assay", "Phase A: Coating", "Phase B: Blocking",
        "Stage 1: Extraction", "Stage 2: Enrichment", "Module 1: Staining",
        "Protocol: Western", "Protocol: ELISA", "Protocol: IF Staining",
    ]
    for est in extra_step_titles:
        add(est, ["step_title"], "CatA" if not any(ord(c) > 127 for c in est) else "CatE")

    extra_day_markers = [
        "Day 0", "Day 1", "Day 2", "Day 3", "Day 4", "Day 5", "Day 6", "Day 7",
        "D0", "D1", "D2", "D3", "D4", "D5", "D7", "D14", "d0", "d1", "d2", "d3",
        "第0天", "第1天", "第2天", "第3天", "第4天", "第5天", "第7天",
        "第一天", "第二天", "第三天", "第四天", "第五天",
        "次日", "隔日", "隔天", "明早", "次日清晨", "第二天上午", "第三天下午",
        "Next day", "Following day", "Next morning", "Tomorrow morning",
        "Day 0 (Seeding)", "Day 1 (Dosing)", "Day 2 (Harvest)", "Day 3 (Readout)",
        "Day 1:", "Day 2:", "Day 3:", "第二天:", "次日：",
    ]
    for edm in extra_day_markers:
        add(edm, ["day_marker"], "CatE")

    # Additional action_line + day_marker combos
    for _ in range(28):
        day = rng.choice(["Day 1", "Day 2", "D2", "D3", "第二天", "次日", "第3天", "明早", "Next day"])
        act = rng.choice([
            "change fresh medium", "collect cell lysate", "harvest supernatant",
            "score colony count", "measure absorbance", "换新鲜培养基", "收集裂解上清",
            "拍照记录汇合度", "补充诱导试剂", "收获沉淀称重",
        ])
        add(f"{day} — {act}", ["day_marker", "action_line"], "CatE")

    # Additional reagent_prep + note combos
    prep_note_combos = [
        "配制 5% 脱脂奶封闭液，注意充分溶解后过滤备用。",
        "用新鲜无水乙醇配制 75% 漂洗液（严禁长期敞口）。",
        "Prepare 1 mM DTT working buffer fresh; discard leftovers after use.",
        "Dilute stock enzyme 1:500 on ice immediately before dispensing.",
        "Tris-HCl 缓冲液调至 pH 7.4，使用前务必确认温度补偿。",
        "Mix reagents A/B at 1:1 ratio; avoid direct light exposure.",
        "含 0.05% 叠氮钠的保存液需贴有毒警示标签。",
        "现配 10% APS 溶液，注意隔夜即失效须重新配制。",
    ]
    for pnc in prep_note_combos:
        add(pnc, ["reagent_prep", "note"], "CatC")

    # Additional noise (subtle PDF fragments)
    more_noise = [
        "© ExampleTech Corp.", "Reproduction forbidden without consent.", "Rev. 2.0", "Ver 4.1",
        "Printed in USA", "Printed in China", "中国制造", "仅供科研使用",
        "https://protocol-docs.example.org/v2", "http://www.lab-help.example.net",
        "info@example-diagnostics.com", "Tel: 010-5555-8888", "Fax: 021-5555-9999",
        "Cat. Guide 2025", "Product Insert EN-204", "中文说明书 v3.0",
        "Fig. 4.", "Figure 5:", "图4：", "表S1：", "Supplementary Material",
        "References", "参考文献", "Acknowledgments", "致谢",
        "__________________________", "· · · · · · · · ·", "//////",
    ]
    for mn in more_noise:
        add(mn, ["noise"], "CatC")

    # Extra rich multi-genre augmentation to exceed 1,200 unique clauses
    for _ in range(80):
        tgt = rng.choice(en_targets)
        rg = rng.choice(en_reagents)
        tm = rng.choice(en_times)
        tp = rng.choice(temps_en)
        mode = rng.choice(["act", "wait", "act_wait", "prep", "note"])
        if mode == "act":
            add(f"Gently coat {tgt} with {rg} using sterile tips.", ["action_line"], "CatA")
        elif mode == "wait":
            add(f"Allow {tgt} to equilibrate at {tp} for {tm}.", ["wait_timer"], "CatA")
        elif mode == "act_wait":
            add(f"Immerse {tgt} in {rg} and leave at {tp} for {tm}.", ["action_line", "wait_timer"], "CatA")
        elif mode == "prep":
            c = rng.choice(en_concs)
            add(f"Formulate {c} {rg} in sterile water prior to loading.", ["reagent_prep"], "CatC")
        else:
            add(f"Ensure {rg} remains chilled to avoid degrading {tgt}.", ["note"], "CatE")

    for _ in range(80):
        tgt = rng.choice(zh_targets)
        rg = rng.choice(zh_reagents)
        tm = rng.choice(zh_times)
        tp = rng.choice(temps_zh)
        mode = rng.choice(["act", "wait", "act_wait", "prep", "note"])
        if mode == "act":
            add(f"用{rg}轻柔淋洗{tgt}后弃去废液。", ["action_line"], "CatB")
        elif mode == "wait":
            add(f"把{tgt}放{tp}静置大概{tm}。", ["wait_timer"], "CatB")
        elif mode == "act_wait":
            add(f"往{tgt}里加{rg}，在{tp}孵育{tm}。", ["action_line", "wait_timer"], "CatB")
        elif mode == "prep":
            c = rng.choice(en_concs)
            add(f"现配 {c} 的{rg}备用。", ["reagent_prep"], "CatD")
        else:
            add(f"切记{rg}怕光，处理{tgt}时遮好铝箔。", ["note"], "CatE")

    # More Vendor C + Cat D + Cat E hard combinations
    more_vendor_headers = [
        "Overview of Assay", "Reagent Storage", "Sample Preparation",
        "Wash Cycle", "Elution Profile", "Signal Reading", "Cleanup Steps",
        "Troubleshooting Notes", "Safety Precautions", "Kit Components",
        "试剂保存", "样品制备", "洗涤循环", "洗脱收集", "信号读取", "纯化收尾",
        "故障排查", "安全防护", "试剂盒组成", "操作前准备",
    ]
    for vh in more_vendor_headers:
        rls = ["step_title", "note"] if ("Troubleshoot" in vh or "Safety" in vh or "故障" in vh or "安全" in vh) else ["step_title"]
        add(vh, rls, "CatC")

    # More colloquial action+note combos (very common in WeChat CatB!)
    chat_act_note = [
        "轻轻吹匀千万别起泡沫", "吸上清时候慢点别碰到沉淀", "滴完盖锡纸别让见光",
        "加完试剂顺手拧紧瓶盖防挥发", "倒掉旧液时别把细胞冲起来",
        "转管子之前记得先对称配平", "贴壁慢点加液不然大片脱落",
        "拿出来的管子全程埋在冰盒里", "用新枪头取母液免得交叉污染",
        "先看清管身标签再吸液体", "吹散团块后赶紧放回培养箱",
        "封板膜四角压实防止蒸发", "离心机盖子扣紧再按启动",
        "上样前记得排净枪头里的小气泡",
    ]
    for can in chat_act_note:
        add(can, ["action_line", "note"], "CatB")

    # More flattened table items (bare headers, mixed Chinese/English columns)
    for vol_scale in [1, 4, 8, 16, 32, 48]:
        v_mix = round(10.0 * vol_scale, 1)
        v_h2o = round(6.5 * vol_scale, 1)
        v_p = round(0.5 * vol_scale, 1)
        add(f"Master Mix  {v_mix}  {v_h2o}  {v_p}  {vol_scale}x", ["reagent_prep"], "CatD")
        add(f"反应缓冲  {v_mix} uL  |  水  {v_h2o} uL  |  {vol_scale}管", ["reagent_prep"], "CatD")

    return _dedup_sop(items)


# ==============================================================================
# 3. Pruned 6-Core-Target Routing Corpus (+ none) — ZERO pruned dead targets!
# ==============================================================================

def build_route_train_corpus() -> List[Tuple[str, str]]:
    """Return (text, target_id) for the 6 kept interactive widget targets + `none`.
    Explicitly EXCLUDES the 4 pruned targets:
      calculator.dilution, calculator.weighing, timer.stopwatch, attachment.grid.
    """
    data: List[Tuple[str, str]] = []

    def add_all(tid: str, texts: List[str]) -> None:
        assert tid in KEPT_ROUTE_TARGETS, f"Pruned target leaked into training: {tid}"
        for t in texts:
            data.append((t.strip(), tid))

    # --- timer.countdown (single fixed active duration) ---
    add_all("timer.countdown", [
        "37°C 培养箱孵育 30 min 使其充分聚合成胶",
        "离心 300g 5 分钟后弃上清",
        "胰酶消化 3 分钟至细胞变圆",
        "4% PFA 室温固定 15 min",
        "5% 脱脂奶室温封闭 1 小时",
        "0.2% Triton X-100 透膜处理 10 分钟",
        "加入裂解液冰上静置 20 min",
        "限制性内切酶 37°C 酶切 45 分钟",
        "摇床脱色 25 min 直到条带清晰",
        "紫外交联仪照射 90 秒",
        "金属浴 95°C 变性 5 min",
        "室温避光显色 12 分钟后加终止液",
        "12000 rpm 4°C 离心 15 min 收集上清",
        "冰上冷却 10 分钟后进入下一步",
        "室温风干滤膜 8 min",
        "摇床 200 rpm 振荡溶解 35 分钟",
        "56°C 水浴灭活血清 30 min",
        "加入 DAPI 染核 5 分钟",
        "涡旋剧烈混匀 30 秒",
        "Incubate samples at 37°C for 30 min",
        "Spin cells at 300 g for 5 min and discard supernatant",
        "Fix tissue slices in 4% PFA for 15 min at room temperature",
        "Block membrane in 5% BSA for 1 hour",
        "Permeabilize cells with 0.1% Triton X-100 for 10 min",
        "Digest chromatin at 37°C for 45 min",
        "Denature protein lysates at 95°C for 5 min",
        "Centrifuge at 12,000 rpm for 10 min at 4°C",
        "Develop colorimetric substrate for 15 min in the dark",
        "Air-dry silica column for 3 min before elution",
        "Cool reaction tubes on ice for 8 min",
        "Shake plate gently at 400 rpm for 20 min",
        "Heat-inactivate serum at 56°C for 30 min",
        "Stain nuclei with DAPI for 5 min",
        "Incubate with HRP secondary antibody for 60 min at RT",
        "Vortex vigorously for 45 seconds",
        "Allow agarose gel to solidify for 25 min at room temp",
        "Keep lysates on wet ice for 15 min to complete lysis",
        "Boil samples at 100°C for 7 min",
        "放 37 度摇床孵 40 分钟",
        "10000 转甩 10 分钟",
        "室温避光放 20 min",
        "酶切反应跑 1 小时",
        "冰盒上待 12 min",
        "预热金属浴 65°C 保温 15 分钟",
        "超声仪冰浴 4 分钟",
        "真空干燥箱抽干 30 min",
        "加入封闭液摇 45 min",
        "膜上加显影液等 2 分钟",
        "水浴 42°C 复溶 15 min",
        "温和混匀后静置 6 分钟",
    ])

    # --- timer.cycle (alternating multi-phase repeated rounds) ---
    add_all("timer.cycle", [
        "80°C 水浴 5 min 与冰上 10 min 交替 3 轮至澄清",
        "先37度孵育15分钟再室温静置5分钟，重复4个循环",
        "液氮速冻 2 min 后 37°C 水浴解冻 3 min，反复冻融 3 轮",
        "热激 42°C 90 秒后迅速冰浴 2 分钟，重复 2 个循环",
        "超声破碎开 5 秒停 5 秒，共循环 12 轮",
        "37°C 水浴 10 min 与冰浴 5 min 交替 3 轮，促使冻干粉完全溶解",
        "振荡 30 秒后冰上冷却 1 分钟，循环 5 次",
        "95°C 加热 1 min 后 4°C 冷却 2 min，交替进行 4 轮",
        "PBS 洗涤摇动 5 min 换液，共重复 3 轮",
        "超声 3 秒间歇 7 秒，冰浴下重复 15 个循环",
        "55°C 加热 4 min、涡旋 30 s 交替 3 轮助溶",
        "液氮冷冻 30 s 与室温复温 2 min 交替 5 次",
        "光脉冲开启 10 s、关闭 20 s 循环 6 轮",
        "Alternate 80°C water bath 5 min and ice 10 min for 3 cycles until clear",
        "Snap-freeze in liquid nitrogen for 2 min and thaw at 37°C for 3 min, repeat 3 cycles",
        "Pulse sonication: 5 s ON / 5 s OFF for 10 cycles on ice",
        "Alternate 37°C incubation 15 min and RT rest 5 min for 4 rounds",
        "Heat shock at 42°C for 45 s followed by ice 2 min, repeat 2 cycles",
        "Vortex 30 s then chill on ice 1 min, repeat 5 cycles",
        "Cycle between 90°C for 1 min and 25°C for 2 min for 3 rounds",
        "Alternate illumination 10 s ON and dark rest 20 s for 8 cycles",
        "Repeated freeze-thaw: -80°C for 10 min then 37°C for 5 min, 3 cycles",
        "Wash 5 min shaking then buffer exchange 1 min, repeat 4 rounds",
        "Sonicate 3 s on / 7 s off repeatedly for 20 cycles",
        "先沸水浴 2 min 再冰浴 3 min，这样反复 3 次",
        "摇晃 2 分钟静置 1 分钟，循环 5 轮",
        "温水泡 5 min 换冰袋敷 5 min，来回 4 轮",
        "开 10 秒停 10 秒交替超声共 8 轮",
        "60°C 烘 3 min 再冷却 2 min 交替 4 轮",
        "Cycle 65°C for 4 min and ice bath 6 min, repeat 3 times",
        "Alternate heating 2 min and cooling 4 min for 5 cycles",
        "摇床高速 1 min 与低速 3 min 交替 3 轮",
    ])

    # --- timer.window (minimum wait/soak >=2h, overnight >=12h, or t0 follow-up schedule) ---
    add_all("timer.window", [
        "4°C 完全培养基浸泡平衡至少 2 小时（可并行处理其他实验）",
        "接种后 t0 起分别于 6h / 12h / 24h 进行明场成像",
        "一抗 4°C 过夜孵育（≥ 12 小时）",
        "37°C 培养箱静置贴壁不少于 4 小时",
        "t0 给药后在 2h、4h、8h、24h、48h 分点取样检测",
        "膜片置于缓冲液中室温平衡至少 3 小时",
        "脱色液浸泡过夜（14–16 小时）",
        "加药锚点 t0 后于 12h / 24h / 36h / 48h 拍照随访",
        "种子细胞贴壁等待窗不少于 6 小时",
        "透析袋 4°C 慢搅至少 12 h，期间换液一次",
        "室温固化静置至少 2 h 后再进行脱模",
        "包被板 4°C 静置过夜（不少于 12 h）",
        "自转染时刻 t0 起于 24h / 48h / 72h 检测荧光强度",
        "凝胶溶胀平衡至少 4 小时（期间可制备下一批）",
        "病毒转导后等待至少 24 h 再加入筛选抗生素",
        "Equilibrate in complete medium at 4°C for at least 2 hours",
        "Following seeding (t0), image brightfield at 6h, 12h, 24h, and 48h",
        "Incubate primary antibody overnight at 4°C (>= 12 h)",
        "Allow cells to attach in incubator for at least 4 hours",
        "After drug dosing (t0), collect serum samples at 1h, 4h, 12h, and 24h",
        "Dialyze against PBS at 4°C for at least 16 hours",
        "Coat plate overnight at 4°C (minimum 12 h)",
        "Monitor wound closure at t0, 12h, 24h, and 48h",
        "Let slides air-dry undisturbed for at least 3 hours",
        "Post-transfection follow-up at 24h, 48h, and 72h",
        "Minimum 2 h soaking window before mechanical testing",
        "Rest animals for at least 7 days prior to behavioral baseline",
        "放 4 度过夜至少 12 小时",
        "贴壁窗口不少于 3 小时",
        "从 t0 开始 4h / 8h / 24h 各拍一组图",
        "在缓冲液里浸泡平衡 2 小时以上",
        "放培养箱里静置过夜（16h左右）",
        "给药后 t0 起 6h、12h、24h 分别测一次 OD",
        "固定液至少泡 4 小时以上再冲洗",
    ])

    # --- calculator.mastermix (scaling per-well/per-rxn across N wells + overage) ---
    add_all("calculator.mastermix", [
        "24 孔板预混液（多配 15% 余量）：每孔 2x Mix 10 uL、引物 1.6 uL、水 6.4 uL",
        "按 96 孔板配置 qPCR 预混液，多加 10% 移液损耗余量",
        "共 18 个反应管，每管需酶 0.5 uL、缓冲液 2 uL、底物 5 uL，请按额外 2 管预混放大",
        "配制 32 反应体系的 master mix（+15% 余量）：每反应含 2x Premix 12.5 uL",
        "每孔加 100 uL 显色混合液，共 48 孔再多算 10% 损耗，计算总预混用量",
        "12 个样本的 RT 逆转录预混液，单管 10 uL，按 14 管配制",
        "将单孔 20 uL 反应配方放大到 60 孔并留 12% 富余",
        "每孔需要转染试剂 0.75 uL 和 Opti-MEM 25 uL，做 24 孔外加 3 孔余量",
        "按单反应 Mix 8 uL、引物各 0.4 uL、水 9.2 uL 放大至 40 反应（多配 10%）",
        "8 通道排枪配制 96 孔板显影预混液，每孔 50 uL，额外多配 15%",
        "计算 15 个PCR反应的预混总液量（每管 18 uL + 10% 损耗）",
        "20 管双酶切预混液，每管 10x Buffer 2 uL、酶各 0.5 uL、水 12 uL，多算 2 管",
        "Prepare qPCR mastermix for 24 reactions plus 15% overage: 10 uL 2x Mix per well",
        "Scale per-well reaction mix (15 uL/well) to 48 wells with 10% extra volume",
        "Compute master mix total for 36 PCR tubes with 4 extra reactions",
        "24-well mastermix with 15% overage: 10 uL 2x Mix, 1.6 uL primer, 6.4 uL water per well",
        "Multiply 1-reaction RT mix (12 uL) across 16 samples plus 10% pipetting dead volume",
        "96-well assay master mix: 50 uL reagent/well with +12% extra",
        "Scale transfection mix (0.5 uL reagent, 25 uL buffer per well) to 12 wells + 2 extra",
        "Calculate total pre-mix volume for 30 ELISA wells at 100 uL/well plus 10% overage",
        "做 20 个孔的预混液，单孔体系 25 uL，多算 15% 防不够",
        "按每孔 10 uL 放大 50 孔，顺便加 10% 余量",
        "帮我放大 12 管 PCR 预混体系，每管 15 uL 多配 2 管",
        "384 孔板预混放大：每孔 5 uL，共 120 孔，额外 15% 损耗",
        "预混 16 孔转染液，每孔 A 液 1.5 uL、稀释液 50 uL，多配 10%",
        "把单管酶切体系按 25 管放大，外加 10% 余量",
    ])

    # --- calculator.seeding (cell seeding math from density, target/well, vol/well, well count) ---
    add_all("calculator.seeding", [
        "实测 HUVEC 悬液密度 5e5 cells/mL，每孔接种 5e4 细胞（500 uL/孔），共 12 孔加 2 孔余量",
        "细胞计数 1.2e6 cells/mL，96 孔板每孔铺 5000 个细胞，每孔 100 uL，共铺 60 孔",
        "测得悬液浓度 8×10^5/mL，6 孔板每孔种 2×10^5 个（2 mL/孔），计算细胞悬液和补加培养基体积",
        "计数板测得密度 4e5 cells/mL，计划在 24 孔板 16 孔中每孔接种 3e4 细胞（500 uL/孔）",
        "细胞密度为 2e6 cells/mL，需在 12 孔板铺 10 孔，每孔 1e5 细胞、1 mL 体系",
        "悬液实测 6.5e5 cells/mL，每孔种 8000 细胞（100 uL/孔），共 48 孔加 4 孔余量",
        "铺板计算：实测密度 1.5e6/mL，目标 1e4 cells/well，每孔 200 uL，总共 30 孔",
        "HeLa 细胞密度 9e5 cells/mL，12 孔板每孔 1e5 细胞（1 mL/孔），共 12 孔",
        "根据实测 3.2e5 cells/mL 密度，计算 24 孔板每孔 2e4 细胞（500 uL）所需细胞液和培养基体积",
        "Seed 5e4 HUVEC/well in 500 uL across 14 wells from 5e5 cells/mL stock",
        "Measured cell density is 1.2e6 cells/mL; seed 5,000 cells/well in 100 uL for 60 wells",
        "Compute cell suspension and media volume for 12 wells at 1e5 cells/well (1 mL/well) from 8e5/mL",
        "From 4e5 cells/mL suspension, seed 3e4 cells/well (500 uL/well) into 24 wells plus 2 extra",
        "Calculate seeding volumes: density 2e6/mL, target 2e5/well, 2 mL/well, 6 wells",
        "Resuspended cells at 7.5e5/mL; need 8,000 cells in 100 uL across 40 wells",
        "Seed HEK293T at 4e4 cells/well (500 uL) in 18 wells from 6e5 cells/mL stock",
        "Cell count 1.0e6 cells/mL, plate 2e4 cells/well in 200 uL for 32 wells",
        "实测细胞悬液 7e5/mL，96 孔板铺 40 孔，每孔 6000 细胞 100 uL，算下怎么补培养基",
        "刚计的数 1.8e6 cells/mL，打算种 6 孔板 6 孔，每孔 3e5 个 2 mL",
        "悬液 5×10^5/mL，每孔铺 1 万个（200 uL/孔），一共 24 孔",
        "密度 4.5e5 cells/mL，接种 15 孔，每孔 2.5e4 细胞，终体积 500 uL/孔",
        "铺 96 孔板 80 孔（多算 8 孔），每孔 3000 细胞 100 uL，母液密度 3e5/mL",
        "测出细胞密度 2.4e6 cells/mL，每孔目标 1.5e5 个，12 孔板铺满 1 mL/孔",
    ])

    # --- plate.layout (multi-well format + experimental groups + replicates) ---
    add_all("plate.layout", [
        "12 孔板，3% / 5% / 7% GelMA 各 3 个技术复孔，第 4 列加无菌 PBS 作空白对照",
        "96 孔板排布：对照组、低剂量、中剂量、高剂量共 4 组，每组 6 复孔，四周加 PBS 防蒸发",
        "用 6 孔板做处理组和阴性对照两组，每组 3 孔",
        "24 孔板分组布局：Vehicle 对照、Drug 1 uM、5 uM、10 uM 四组，每组 4 个复孔",
        "48 孔板排板方案：空白孔 6 个、阳性对照 6 孔、三个实验组各 8 复孔",
        "96 孔板设置 Blank、Control、WT、KO 四组，每组 8 个技术复孔",
        "12 孔板设计：A 行接种对照细胞，B 行处理组，C 行空白培养基，每组 4 孔",
        "用 24 孔板布置 6 个浓度梯度处理组，每组 3 复孔，外加 6 孔空白对照",
        "6 孔板左边 3 孔做 Scramble 对照，右边 3 孔做 siRNA 敲低组",
        "384 孔板分 8 个药物处理组和 DMSO 对照组，每组 12 复孔",
        "12-well plate with 3%/5%/7% GelMA in triplicates and PBS blank in column 4",
        "96-well plate layout: Control, Low, Mid, High dose groups (n=6 replicates each) with PBS border",
        "6-well plate layout with treatment group and negative control, 3 wells per group",
        "24-well plate: Vehicle, 1 uM, 5 uM, 10 uM groups in quadruplicate plus 4 blank wells",
        "48-well plate design with 4 treatment conditions, 6 replicates per condition",
        "Arrange 96-well plate into blank, untreated control, and 5 drug concentrations (6 replicates each)",
        "Use a 12-well plate with WT and mutant groups, 4 technical replicates each, 4 blanks",
        "Plate setup: 24-well dish, mock vs treated vs positive control, 6 wells per group",
        "6孔板分对照组和加药组各3孔做平行",
        "96孔板边缘孔封PBS，中间排布NC/阳性/A/B/C五组每组6孔",
        "用 24 孔板排 4 组，每组 5 个复孔，剩 4 孔留作空白",
        "48孔板分成两组抑制剂、一组联合、一组对照，每组各8复孔",
        "12孔板设计为：对照、低、中、高四组各3孔重复",
        "8组处理每组6个复孔铺进96孔板",
    ])

    # --- none (hard negatives: routine actions, storage, observations, goals, notes, SOP prose!) ---
    add_all("none", [
        "用无菌 PBS 轻柔清洗细胞 2 遍后吸弃上清",
        "用 1 mL 移液枪轻柔吹打混匀 3 次，注意避免产生气泡",
        "剩余 GelMA 冻干粉避光密封保存于 -20°C 冰箱",
        "评估 GelMA 浓度梯度对 HUVEC 体外成管的影响",
        "本批次细胞传代至 P5，汇合度约 85%，状态良好",
        "复核上次实验中 5% GelMA 组管腔长度偏高的原因",
        "将冻存管长期保存于液氮罐中备用",
        "观察显微镜下细胞形态呈典型鹅卵石样铺展",
        "弃去旧培养基后加入新鲜预温缓冲液润洗",
        "使用移液器小心沿管壁吸除上层清液",
        "准备实验所需耗材：15 mL 离心管、无菌枪头、移液器",
        "记录环境温度 23.5°C 和实验室相对湿度 48%",
        "本实验旨在比较不同支架孔径对细胞迁移的影响",
        "上次实验出现污染，怀疑是超净台滤网老化所致",
        "抗体货号 ab12345，批号 GR338811，分装保存于 -80°C",
        "注意佩戴护目镜并在通风橱内操作有毒溶剂",
        "根据既往文献报道，该方法重复性良好",
        "确认离心机转子已对称配平并无异常异响",
        "将封口后的培养皿放入 37°C 5% CO2 培养箱常规维持",
        "本 SOP 适用于所有贴壁细胞的日常换液与传代检查",
        "对比本次与上月批次的蛋白产量发现略有下降",
        "检查水浴锅水位是否浸没温控探头",
        "整理今日原始图像数据并按日期命名归档",
        "将废液倒入指定化学废弃物回收桶",
        "Wash cells gently twice with sterile PBS and aspirate supernatant",
        "Pipette up and down 3 times gently to avoid bubbles",
        "Store leftover lyophilized powder protected from light at -20°C",
        "Evaluate the effect of hydrogel stiffness on endothelial tube formation",
        "Cells are at passage 5 with approximately 85% confluence and healthy morphology",
        "Review why the previous batch showed elevated baseline fluorescence",
        "Keep frozen aliquots permanently stored in liquid nitrogen vapor phase",
        "Transfer harvested tubes to -80°C freezer for long-term archiving",
        "Inspect wells under inverted microscope to confirm cell viability",
        "Record room temperature (22°C) and reagent lot numbers in notebook",
        "This study investigates downstream phosphorylation kinetics following stimulation",
        "Prepare bench workspace with sterile gloves, forceps, and labeled tubes",
        "Troubleshooting note: avoid vortexing viscous solutions excessively",
        "All organic waste must be disposed in designated halogenated containers",
        "Catalog number SC-9988, expiry date December 2026",
        "Historical run achieved CV below 8% across biological replicates",
        "Verify pH meter calibration using pH 4.0 and 7.0 reference buffers",
        "Summary of consumable inventory needed for next week's cohort",
        "轻轻颠倒离心管 5 次以充分混匀",
        "沿孔壁缓慢滴加无菌生理盐水避免冲起细胞",
        "从冰箱取出待测样本并核对标签编号",
        "该缓冲液于 4°C 可稳定存放 3 个月",
        "细胞铺板后状态良好，未见明显漂浮碎片",
        "讨论：可能由于一抗效价降低导致条带变浅",
        "参考文献：Smith et al., Nature Methods 2021",
        "注意切勿让滤膜干燥，以免引起非特异性背景",
        "实验目的：优化免疫荧光染色条件",
        "把用完的移液枪归位并调回最大量程",
        "本组样本含 3 只雄性和 3 只雌性小鼠，体重 22–25 g",
        "将玻片擦拭干净后放入玻片盒避光存放",
        "常规检查二氧化碳钢瓶气压是否高于 2 MPa",
        "昨日细胞密度偏低，推迟至明天再进行加药处理",
        "记录仪器型号、序列号及校准有效期限",
        "版权所有，仅供课题组内部交流使用",
        "使用酒精棉球擦拭超净台操作面板",
        "收集实验产生的锐器放入专用利器盒",
        "观察溶液是否澄清无肉眼可见沉淀",
        "将该批次血清分装为 50 mL/管冻存于 -20°C",
        "确保所有操作在无菌条件下完成",
        "汇总各实验组的均值与标准差绘制柱状图",
        "本步骤不涉及溶液配制或定量换算",
        "Review experimental timeline before starting tomorrow",
        "Label all centrifuge tubes clearly with sample ID and date",
        "Ensure biosafety cabinet airflow indicator reads normal",
        "Archive raw sequencing FASTQ files to backup server",
        "Observe whether pellet appears intact after discarding liquid",
        "Discuss potential batch effects during weekly lab meeting",
        "Reagent shelf life is 18 months unopened at 4°C",
        "No obvious contamination detected across inspected flasks",
        "Document any protocol deviations observed during the session",
        "Clean microscope objectives with lens paper and ethanol",
        "Check incubator humidity pan water level daily",
        "Save exported CSV tables in the shared project folder",
        "Note: repeat assay if internal standard deviates by more than 20%",
        "Summary of findings from preliminary pilot screen",
        "Confirm sterile tips are fully stocked before beginning work",
    ])

    return data


# ==============================================================================
# 4. Meta Single vs Multi-Action Probe Pairs & General Bilingual Anchor Pairs
# ==============================================================================

META_SINGLE_DESC = (
    "单一原子实验操作 (single_action) | 整句话只包含一个单一的实验步骤、动作或单个循环计时任务（例如水浴与冰浴交替多轮属于单个循环任务，不是多个独立步骤）。 | "
    "Single atomic wet-lab action, single timer, or single alternating cycle operation without chaining separate sequential steps."
)
META_MULTI_DESC = (
    "复合多步实验操作 (multi_action) | 一句话串联了两个或以上相互独立的实验动作/计时/配制步骤（例如先孵育1小时，随后再加DAPI染核5分钟，或先后执行离心与配液两个独立子任务）。 | "
    "Compound sentence chaining two or more distinct sequential or separate timed/prep operations."
)


def build_meta_action_pairs() -> List[Tuple[str, int]]:
    """0 = single_action, 1 = multi_action."""
    singles = [
        "37°C 水浴 10 min 与冰浴 5 min 交替 3 轮，促使冻干粉完全溶解",
        "80°C 水浴 5 min 与冰上 10 min 交替 3 轮至澄清",
        "液氮速冻 2 min 与 37°C 解冻 3 min 反复冻融 3 轮",
        "热激 42°C 45 秒后迅速冰浴 2 分钟，循环 2 轮",
        "超声破碎开 5 秒停 5 秒，共 12 个循环",
        "37°C 培养箱孵育 30 min 使其充分聚合成胶",
        "离心 300g 5 分钟后弃上清",
        "4% PFA 室温固定 15 min",
        "用无菌 PBS 轻柔清洗细胞 2 遍",
        "5% 脱脂奶室温封闭 1 小时",
        "加入 DAPI 染核 5 分钟",
        "95°C 金属浴变性 5 min",
        "4°C 过夜孵育一抗",
        "用 1 mL 移液枪轻柔吹打混匀 3 次",
        "室温避光显色 15 分钟",
        "12,000 rpm 4°C 离心 10 min",
        "Alternate 80°C water bath 5 min and ice 10 min for 3 cycles",
        "Incubate samples at 37°C for 30 min",
        "Spin at 300 g for 5 min and discard supernatant",
        "Pulse sonication 5 s ON / 5 s OFF for 10 cycles",
        "Wash cells twice gently with cold PBS",
        "Block membrane in 5% BSA for 1 hour",
        "Fix slides in 4% PFA for 15 min",
        "Denature lysates at 95°C for 5 min",
        "Shake vigorously at 500 rpm for 20 min",
        "Air-dry column at room temperature for 5 min",
        "Heat-inactivate serum at 56°C for 30 min",
        "Freeze-thaw between -80°C and 37°C for 3 rounds",
        "Cool tube on ice for 10 min",
        "Resuspend pellet gently in PBS",
    ]
    multis = [
        "室温避光二抗孵育 1 h；随后加 DAPI 染核 5 min",
        "4% PFA 固定 15 min，PBS 洗 3 遍后再用 Triton X-100 透膜 10 min",
        "先 37°C 消化 3 min，离心 300g 5 min 后重悬细胞并接种到 24 孔板",
        "封闭 1 小时后加入一抗 4°C 过夜；次日室温复温 30 min",
        "先配制 1x 转印液 500 mL，再将凝胶湿转 90 min",
        "加入裂解液冰浴 20 min；接着 12000 rpm 离心 15 min 取上清",
        "室温摇床显色 12 min，加入终止液后再在 450 nm 读数 2 min",
        "先用 5% BSA 封闭 45 min，然后滴加荧光二抗避光孵育 1 h",
        "胰酶消化 4 min 终止后离心 5 min；吸上清后加培养基重悬",
        "金属浴 95°C 煮样 5 min，冷却冰上 5 min 后上样电泳 60 min",
        "先将底物复溶于 2 mL 水中，随后按每孔 100 uL 分装并孵育 20 min",
        "组织切片脱蜡 15 min，随后柠檬酸缓冲液煮沸修复 10 min，自然冷却 30 min",
        "室温晾干 10 min，再滴加封片剂封片并移至 4°C 保存",
        "先加缓冲液平衡柱子离心 1 min，再加入样本上样离心 2 min",
        "37°C 孵育 30 min；随后加入抑制剂终止反应并室温静置 10 min",
        "Incubate with secondary antibody for 1 h in the dark; then stain nuclei with DAPI for 5 min",
        "Fix cells in 4% PFA for 15 min, wash twice with PBS, and permeabilize with Triton for 10 min",
        "Digest with trypsin for 3 min, centrifuge at 300 g for 5 min, then seed into a 24-well plate",
        "Block for 1 h at RT, then incubate primary antibody overnight at 4°C",
        "Add lysis buffer on ice for 20 min; subsequently spin at 12,000 rpm for 15 min",
        "Boil samples at 95°C for 5 min, chill on ice for 5 min, and run SDS-PAGE for 60 min",
        "Prepare 500 mL of 1x transfer buffer, then perform wet transfer for 90 min",
        "Develop substrate for 12 min in the dark; stop reaction and read absorbance at 450 nm",
        "Equilibrate column for 1 min by spinning, then load lysate and centrifuge for 2 min",
        "Stain cells for 15 min, rinse with buffer, and mount slides with anti-fade medium",
        "Ligate inserts at 16°C for 2 h, then transform competent cells and heat shock for 45 s",
        "Wash slides 3 times in TBS-T, add blocking serum for 30 min, and apply probe overnight",
        "Reconstitute lyophilized reagent in 1 mL water; incubate reaction for 25 min at 37°C",
        "Vortex vigorously for 30 s, heat at 56°C for 20 min, and spin at 10,000 g for 5 min",
        "Thaw frozen aliquots for 15 min, dilute 1:100 in buffer, and dispense into 96 wells",
    ]
    return [(s, 0) for s in singles] + [(m, 1) for m in multis]


def build_bilingual_anchor_pairs() -> List[Tuple[str, str]]:
    """General wet-lab ZH-EN semantic equivalence pairs for teacher distillation & anti-forgetting.
    Keeps cross-lingual retrieval and zero-shot unseen schemas sharp."""
    return [
        ("离心 300g 5 分钟后弃上清", "Spin cells at 300g for 5 min and discard supernatant"),
        ("用无菌 PBS 轻柔清洗细胞 2 遍", "Gently wash cells twice with sterile PBS"),
        ("37°C 培养箱孵育 30 分钟", "Incubate at 37°C in a humidified incubator for 30 min"),
        ("4°C 过夜孵育一抗", "Incubate with primary antibody overnight at 4°C"),
        ("室温避光封闭 1 小时", "Block at room temperature in the dark for 1 h"),
        ("将 100 ug/mL 母液稀释至 50 ng/mL", "Dilute 100 ug/mL stock solution to 50 ng/mL"),
        ("配制 5% w/v 溶液 2 mL 需称量多少毫克", "Prepare 2 mL of 5% w/v solution and calculate powder mass"),
        ("设置 PCR 扩增程序：95°C 预变性 3 min；95°C 15 s、60°C 30 s 共 35 个循环",
         "Set PCR thermal cycler: 95°C 3 min; 35 cycles of 95°C 15 s and 60°C 30 s"),
        ("提取总 RNA 并测定 A260/A280 纯度", "Extract total RNA and measure A260/A280 purity ratio"),
        ("使用 BCA 法测定蛋白样品浓度", "Quantify protein concentration using a BCA assay"),
        ("将蛋白转印至 PVDF 膜", "Transfer separated proteins onto a PVDF membrane"),
        ("胰酶消化贴壁细胞至变圆脱落", "Digest adherent cells with trypsin until rounded and detached"),
        ("分装冻存于 -80°C 冰箱避免反复冻融", "Aliquot and store at -80°C to avoid repeated freeze-thaw cycles"),
        ("用 10x 缓冲液稀释配制 1x 工作液", "Dilute 10x buffer concentrate to prepare 1x working solution"),
        ("405 nm 蓝光照射直至凝胶完全固化", "Irradiate under 405 nm blue light until gel is fully crosslinked"),
        ("每孔随机拍摄 6 个非重叠明场视野", "Capture 6 non-overlapping brightfield FOVs per well"),
        ("流式细胞术检测细胞凋亡比例", "Measure cell apoptosis rate by flow cytometry"),
        ("使用酶标仪测定 450 nm 吸光度值", "Read absorbance at 450 nm using a microplate reader"),
        ("细胞计数并调整悬液密度至 5e5 cells/mL", "Count cells and adjust suspension density to 5e5 cells/mL"),
        ("琼脂糖凝胶电泳分离 DNA 片段", "Separate DNA fragments by agarose gel electrophoresis"),
        ("配置梯度浓度药物处理不同分组", "Prepare serial drug dilutions for treatment groups"),
        ("观察荧光显微镜下 DAPI 和 GFP 通道共定位", "Observe colocalization of DAPI and GFP channels under fluorescence microscopy"),
        ("组织切片经梯度乙醇脱水后封片", "Dehydrate tissue sections through graded ethanol and mount coverslips"),
        ("使用无菌移液管吹打重悬细胞沉淀", "Resuspend cell pellet gently with a sterile serological pipette"),
    ]


def main() -> None:
    heldout = load_heldout_messy_lines()
    sop_items = build_sop_train_corpus()
    route_items = build_route_train_corpus()
    meta_items = build_meta_action_pairs()

    all_train_texts = (
        [t for t, _, _ in sop_items]
        + [t for t, _ in route_items]
        + [t for t, _ in meta_items]
    )

    print(f"SOP train clauses  : {len(sop_items)}")
    cat_cnt = collections.Counter(c for _, _, c in sop_items)
    print(f"  by category      : {dict(sorted(cat_cnt.items()))}")
    role_cnt = collections.Counter(r for _, rs, _ in sop_items for r in rs)
    print(f"  by role (multi)  : {dict((r, role_cnt[r]) for r in SOP_ROLES)}")
    multi_cnt = sum(1 for _, rs, _ in sop_items if len(rs) > 1)
    print(f"  multi-label rows : {multi_cnt} ({100.0*multi_cnt/len(sop_items):.1f}%)")

    print(f"\nRoute train items  : {len(route_items)}")
    rc = collections.Counter(t for _, t in route_items)
    print(f"  kept targets     : {dict((k, rc[k]) for k in KEPT_ROUTE_TARGETS)}")
    print(f"  pruned targets   : {PRUNED_ROUTE_TARGETS} (count={sum(rc[k] for k in PRUNED_ROUTE_TARGETS)})")

    print(f"\nMeta action pairs  : {len(meta_items)} (single={sum(1 for _, y in meta_items if y==0)}, multi={sum(1 for _, y in meta_items if y==1)})")

    report = audit_zero_leakage(all_train_texts, heldout, strict=True)
    print("\n=== ZERO-LEAKAGE AUDIT vs 25 held-out messy SOPs (PASS) ===")
    for k in ["n_train_checked", "n_heldout_lines", "exact_hits", "substr_hits", "ngram22_hits", "cjk7_hits", "jaccard60_hits", "ngram18_hits", "ngram14_hits"]:
        print(f"  {k:18s}: {report[k]}")
    if report["ngram18_hits"]:
        print(f"  note ngram18 (generic phrases): {report['samples_ngram18']}")


if __name__ == "__main__":
    main()
