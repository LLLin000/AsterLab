"""Multi-task fine-tuning & INT8 ONNX bundle exporter for AsterLab NL-Router v2.0.

Fits ALL capabilities into the single existing 24 MB `BAAI/bge-small-zh-v1.5`
512-d WordPiece INT8 ONNX encoder (zero Go runtime changes, <= 25 MB budget):

  1. Pruned 6-core component routing + `none` (drops 4 dead/superseded targets:
     calculator.dilution, calculator.weighing, timer.stopwatch, attachment.grid).
  2. First-class messy SOP 7-role multi-label semantic understanding across 5 dirty genres
     (step_title, action_line, wait_timer, reagent_prep, day_marker, note, noise),
     calibrated so Zero-Shot cosine >= 0.56 works out of the box AND linear heads jump!
  3. Meta single-vs-multi action probe preserved on the exact same 512-d vector.
  4. Frozen-teacher bilingual distillation anchor to prevent catastrophic forgetting
     on unseen Zero-Shot schemas and ZH<->EN cross-lingual retrieval.

Writes candidate bundle ONLY to `prototypes/mygo-run/models/nl-router-v2-cand/`
(never overwrites production `models/nl-router/`).
"""
from __future__ import annotations

import argparse
import hashlib
import json
import math
import pathlib
import random
import shutil
import sys
import time
from typing import Dict, List, Tuple

import numpy as np
import onnx
import onnxruntime as ort
import torch
import torch.nn as nn
import torch.nn.functional as F
from onnxruntime.quantization import QuantType, quantize_dynamic
from transformers import AutoModel, AutoTokenizer

SCRIPT_DIR = pathlib.Path(__file__).resolve().parent
REPO_ROOT = SCRIPT_DIR.parents[1]
sys.path.insert(0, str(SCRIPT_DIR))

from export_bundle import build_descriptor, hash_desc, sha256_file  # noqa: E402
from sop_train_corpus import (  # noqa: E402
    KEPT_ROUTE_TARGETS,
    META_MULTI_DESC,
    META_SINGLE_DESC,
    PRUNED_ROUTE_TARGETS,
    SOP_CANONICAL_DESCRIPTORS,
    SOP_ROLE_DESCRIPTORS,
    SOP_ROLES,
    audit_zero_leakage,
    build_bilingual_anchor_pairs,
    build_meta_action_pairs,
    build_route_train_corpus,
    build_sop_train_corpus,
    load_heldout_messy_lines,
)

SPEC_PATH = (
    REPO_ROOT
    / "prototypes"
    / "mygo-run"
    / "internal"
    / "asterdoc"
    / "spec"
    / "nl_schemas.json"
)
DEFAULT_OUT = REPO_ROOT / "prototypes" / "mygo-run" / "models" / "nl-router-v2-cand"


def set_seed(seed: int) -> None:
    random.seed(seed)
    np.random.seed(seed)
    torch.manual_seed(seed)
    if torch.cuda.is_available():
        torch.cuda.manual_seed_all(seed)


class BGEEncoder(nn.Module):
    """Exact graph match for existing `internal/nlengine` runtime:
    inputs:  input_ids (int64 [B, L]), attention_mask (int64 [B, L])
    output:  embedding (float32 [B, 512], CLS pooled & L2-normalized)
    """

    def __init__(self, backbone_name: str):
        super().__init__()
        self.encoder = AutoModel.from_pretrained(backbone_name, attn_implementation="eager")

    def forward(self, input_ids: torch.Tensor, attention_mask: torch.Tensor) -> torch.Tensor:
        out = self.encoder(input_ids=input_ids, attention_mask=attention_mask)
        cls = out.last_hidden_state[:, 0, :]
        return F.normalize(cls, p=2, dim=-1)


def tokenize_batch(tok, texts: List[str], max_len: int, device: torch.device) -> Tuple[torch.Tensor, torch.Tensor]:
    enc = tok(
        texts,
        padding=True,
        truncation=True,
        max_length=max_len,
        return_tensors="pt",
        return_token_type_ids=False,
    )
    return enc["input_ids"].to(device), enc["attention_mask"].to(device)


@torch.no_grad()
def encode_texts_torch(model: nn.Module, tok, texts: List[str], max_len: int, device: torch.device, batch_size: int = 128) -> np.ndarray:
    model.eval()
    chunks = []
    for i in range(0, len(texts), batch_size):
        ids, mask = tokenize_batch(tok, texts[i : i + batch_size], max_len, device)
        emb = model(ids, mask).cpu().numpy()
        chunks.append(emb)
    return np.concatenate(chunks, axis=0)


def encode_texts_ort(sess: ort.InferenceSession, tok, texts: List[str], max_len: int) -> np.ndarray:
    out = []
    for t in texts:
        enc = tok(
            t,
            padding=False,
            truncation=True,
            max_length=max_len,
            return_tensors="np",
            return_token_type_ids=False,
        )
        ids = enc["input_ids"].astype(np.int64)
        mask = enc["attention_mask"].astype(np.int64)
        vec = sess.run(["embedding"], {"input_ids": ids, "attention_mask": mask})[0][0]
        norm = float(np.linalg.norm(vec))
        if norm > 1e-12:
            vec = vec / norm
        out.append(vec.astype(np.float32))
    return np.stack(out, axis=0)


def stratified_split_sop(items: List[Tuple[str, List[str], str]], val_frac: float, seed: int):
    """Split SOP training corpus into internal train/val (never touches held-out bench!)."""
    rng = random.Random(seed)
    buckets: Dict[Tuple[str, str], List[Tuple[str, List[str], str]]] = {}
    for it in items:
        key = (it[2], it[1][0])
        buckets.setdefault(key, []).append(it)
    train, val = [], []
    for _, grp in sorted(buckets.items()):
        g = list(grp)
        rng.shuffle(g)
        n_val = max(1, int(round(len(g) * val_frac))) if len(g) >= 5 else 0
        val.extend(g[:n_val])
        train.extend(g[n_val:])
    rng.shuffle(train)
    rng.shuffle(val)
    return train, val


def eval_internal_val(
    model: BGEEncoder,
    tok,
    sop_val: List[Tuple[str, List[str], str]],
    route_items: List[Tuple[str, str]],
    route_descs: List[str],
    meta_items: List[Tuple[str, int]],
    bilingual_pairs: List[Tuple[str, str]],
    scale_val: float,
    noul_bias_val: float,
    device: torch.device,
    tau: float = 0.56,
) -> Dict[str, float]:
    # 1. SOP Zero-Shot Multi-Label F1 on internal val split using averaged role descriptors
    proto_embs = []
    for r in SOP_ROLES:
        pe = encode_texts_torch(model, tok, SOP_ROLE_DESCRIPTORS[r], 128, device)
        pm = pe.mean(axis=0)
        pm = pm / max(1e-12, np.linalg.norm(pm))
        proto_embs.append(pm)
    proto_mat = np.stack(proto_embs, axis=0)  # [7, 512]

    val_texts = [x[0] for x in sop_val]
    val_embs = encode_texts_torch(model, tok, val_texts, 96, device)
    sims = val_embs @ proto_mat.T  # [N, 7]

    tp = np.zeros(len(SOP_ROLES), dtype=np.int64)
    fp = np.zeros(len(SOP_ROLES), dtype=np.int64)
    fn = np.zeros(len(SOP_ROLES), dtype=np.int64)
    exact = 0
    for i, (_, roles, _) in enumerate(sop_val):
        gold = {SOP_ROLES.index(r) for r in roles}
        pred = {j for j in range(len(SOP_ROLES)) if sims[i, j] >= tau}
        if not pred:
            pred.add(int(np.argmax(sims[i])))
        if pred == gold:
            exact += 1
        for j in range(len(SOP_ROLES)):
            if j in gold and j in pred:
                tp[j] += 1
            elif j not in gold and j in pred:
                fp[j] += 1
            elif j in gold and j not in pred:
                fn[j] += 1
    micro_f1 = float(2 * tp.sum() / max(1, 2 * tp.sum() + fp.sum() + fn.sum()))
    per_f1 = [float(2 * tp[j] / max(1, 2 * tp[j] + fp[j] + fn[j])) for j in range(len(SOP_ROLES))]
    macro_f1 = float(np.mean(per_f1))
    exact_acc = float(exact / max(1, len(sop_val)))

    # 2. Route 6-core + none accuracy & hard-negative FP
    rd_emb = encode_texts_torch(model, tok, route_descs, 128, device)
    rt_emb = encode_texts_torch(model, tok, [x[0] for x in route_items], 96, device)
    r_logits = rt_emb @ rd_emb.T * scale_val
    r_logits[:, 0] += noul_bias_val
    r_ok = 0
    r_fp = 0
    r_neg = 0
    for i, (_, tid) in enumerate(route_items):
        g_idx = KEPT_ROUTE_TARGETS.index(tid)
        p_idx = int(np.argmax(r_logits[i]))
        if p_idx == g_idx:
            r_ok += 1
        if g_idx == 0:
            r_neg += 1
            if p_idx != 0:
                r_fp += 1
    route_acc = float(r_ok / max(1, len(route_items)))

    # 3. Meta single vs multi probe
    md_emb = encode_texts_torch(model, tok, [META_SINGLE_DESC, META_MULTI_DESC], 128, device)
    mt_emb = encode_texts_torch(model, tok, [x[0] for x in meta_items], 96, device)
    m_ok = sum(
        1
        for i, (_, y) in enumerate(meta_items)
        if int((mt_emb[i] @ md_emb[1]) >= (mt_emb[i] @ md_emb[0])) == y
    )
    meta_acc = float(m_ok / max(1, len(meta_items)))

    # 4. Bilingual retrieval cosine mean
    zh_e = encode_texts_torch(model, tok, [p[0] for p in bilingual_pairs], 96, device)
    en_e = encode_texts_torch(model, tok, [p[1] for p in bilingual_pairs], 96, device)
    bi_cos = float(np.mean(np.sum(zh_e * en_e, axis=1)))

    # Prototype max pairwise off-diagonal cosine
    p_gram = proto_mat @ proto_mat.T
    np.fill_diagonal(p_gram, -1.0)
    proto_max_cos = float(np.max(p_gram))

    return {
        "sop_micro_f1": micro_f1,
        "sop_macro_f1": macro_f1,
        "sop_exact": exact_acc,
        "route_acc": route_acc,
        "route_fp": float(r_fp),
        "route_neg": float(r_neg),
        "meta_acc": meta_acc,
        "bi_cos": bi_cos,
        "proto_max_cos": proto_max_cos,
        "per_role_f1": {SOP_ROLES[j]: round(per_f1[j], 3) for j in range(len(SOP_ROLES))},
    }


def export_and_quantize(
    model: BGEEncoder,
    fp32_path: pathlib.Path,
    int8_path: pathlib.Path,
    max_seq: int = 96,
) -> None:
    model_cpu = model.to("cpu").eval()
    dummy_ids = torch.tensor([[101, 2000, 2001, 102]], dtype=torch.long)
    dummy_mask = torch.ones_like(dummy_ids)

    torch.onnx.export(
        model_cpu,
        (dummy_ids, dummy_mask),
        str(fp32_path),
        input_names=["input_ids", "attention_mask"],
        output_names=["embedding"],
        dynamic_axes={
            "input_ids": {0: "batch", 1: "seq"},
            "attention_mask": {0: "batch", 1: "seq"},
            "embedding": {0: "batch"},
        },
        opset_version=14,
        do_constant_folding=True,
        dynamo=False,
    )

    quantize_dynamic(
        model_input=str(fp32_path),
        model_output=str(int8_path),
        op_types_to_quantize=["MatMul", "Gather"],
        weight_type=QuantType.QUInt8,
        per_channel=False,
        reduce_range=False,
    )

    # Validate ONNX graph integrity
    m = onnx.load(str(int8_path))
    onnx.checker.check_model(m)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--backbone", default="BAAI/bge-small-zh-v1.5")
    ap.add_argument("--version", default="2.0.0")
    ap.add_argument("--epochs", type=int, default=14)
    ap.add_argument("--batch-size", type=int, default=48)
    ap.add_argument("--lr", type=float, default=3.5e-5)
    ap.add_argument("--seed", type=int, default=2026)
    ap.add_argument("--out", default=str(DEFAULT_OUT))
    args = ap.parse_args()

    set_seed(args.seed)
    device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
    print(f"=== AsterLab NL-Router v{args.version} Multi-Task Training ===")
    print(f"Device: {device} ({torch.cuda.get_device_name(0) if device.type == 'cuda' else 'CPU'})")
    print(f"Backbone: {args.backbone}")

    # 1. Load corpora + MANDATORY zero-leakage check against 25 held-out messy SOPs
    heldout = load_heldout_messy_lines()
    sop_all = build_sop_train_corpus(seed=args.seed)
    route_all = build_route_train_corpus()
    meta_all = build_meta_action_pairs()
    bi_pairs = build_bilingual_anchor_pairs()

    all_texts = [x[0] for x in sop_all] + [x[0] for x in route_all] + [x[0] for x in meta_all]
    leak_report = audit_zero_leakage(all_texts, heldout, strict=True)
    print(
        f"Zero-leakage audit PASS: checked={leak_report['n_train_checked']} vs "
        f"{leak_report['n_heldout_lines']} held-out lines | exact={leak_report['exact_hits']} "
        f"substr={leak_report['substr_hits']} ngram22={leak_report['ngram22_hits']} "
        f"cjk7={leak_report['cjk7_hits']} jaccard60={leak_report['jaccard60_hits']}"
    )

    sop_train, sop_val = stratified_split_sop(sop_all, val_frac=0.15, seed=args.seed)
    print(
        f"SOP train/val: {len(sop_train)} / {len(sop_val)} | "
        f"Route (6 kept + none): {len(route_all)} (pruned: {PRUNED_ROUTE_TARGETS}) | "
        f"Meta: {len(meta_all)} | Bilingual anchors: {len(bi_pairs)}"
    )

    # 2. Load canonical descriptors for kept 6 targets + none
    reg = json.loads(SPEC_PATH.read_text(encoding="utf-8"))
    route_descs = [build_descriptor(reg, tid) for tid in KEPT_ROUTE_TARGETS]

    # 3. Load tokenizer, student model, and frozen teacher model
    tok = AutoTokenizer.from_pretrained(args.backbone)
    model = BGEEncoder(args.backbone).to(device)
    teacher = BGEEncoder(args.backbone).to(device)
    teacher.eval()
    for p in teacher.parameters():
        p.requires_grad_(False)

    # Learnable calibration scalars (compatible with manifest.json scale / noul_bias)
    log_scale = nn.Parameter(torch.tensor(math.log(18.0), device=device))
    noul_bias = nn.Parameter(torch.tensor(0.10, device=device))
    # SOP cosine calibration: logit = sop_scale * (cos - sop_margin)
    sop_scale = nn.Parameter(torch.tensor(14.0, device=device))
    sop_margin = nn.Parameter(torch.tensor(0.50, device=device))

    # Precompute SOP multi-label targets + damped positive weights
    def make_sop_y(items):
        y = np.zeros((len(items), len(SOP_ROLES)), dtype=np.float32)
        for i, (_, roles, _) in enumerate(items):
            for r in roles:
                y[i, SOP_ROLES.index(r)] = 1.0
        return y

    y_sop_tr = make_sop_y(sop_train)
    pos_counts = y_sop_tr.sum(axis=0)
    neg_counts = len(sop_train) - pos_counts
    pos_weight = np.minimum(3.0, np.sqrt(neg_counts / np.maximum(1.0, pos_counts)))
    pos_weight_t = torch.tensor(pos_weight, dtype=torch.float32, device=device)
    print(f"SOP role pos_weight: { {SOP_ROLES[i]: round(float(pos_weight[i]), 2) for i in range(len(SOP_ROLES))} }")

    # Precompute teacher embeddings for anchor distillation (prevents overfitting & keeps Zero-Shot sharp)
    anchor_texts = (
        [p[0] for p in bi_pairs]
        + [p[1] for p in bi_pairs]
        + [t for t, _ in route_all]
        + [t for t, _, _ in sop_train[:300]]
        + route_descs
    )
    anchor_teacher_embs = torch.tensor(
        encode_texts_torch(teacher, tok, anchor_texts, 96, device),
        dtype=torch.float32,
        device=device,
    )
    del teacher
    if device.type == "cuda":
        torch.cuda.empty_cache()

    # Check epoch-0 base metrics (before fine-tuning)
    base_metrics = eval_internal_val(
        model, tok, sop_val, route_all, route_descs, meta_all, bi_pairs,
        float(log_scale.exp().item()), float(noul_bias.item()), device,
    )
    print(
        f"[Epoch 00 Base] SOP ZS Micro={base_metrics['sop_micro_f1']:.3f} Macro={base_metrics['sop_macro_f1']:.3f} "
        f"Exact={base_metrics['sop_exact']:.3f} | Route={base_metrics['route_acc']:.3f} (FP={int(base_metrics['route_fp'])}) | "
        f"Meta={base_metrics['meta_acc']:.3f} | BiCos={base_metrics['bi_cos']:.3f}"
    )

    # 4. Optimizer & Cosine Scheduler
    optimizer = torch.optim.AdamW(
        [
            {"params": model.parameters(), "lr": args.lr, "weight_decay": 0.01},
            {"params": [log_scale, noul_bias, sop_scale, sop_margin], "lr": 1e-2, "weight_decay": 0.0},
        ]
    )
    steps_per_epoch = max(1, (len(sop_train) + args.batch_size - 1) // args.batch_size)
    total_steps = args.epochs * steps_per_epoch
    warmup_steps = max(1, int(0.10 * total_steps))

    def lr_lambda(step: int) -> float:
        if step < warmup_steps:
            return float(step + 1) / float(warmup_steps)
        prog = float(step - warmup_steps) / float(max(1, total_steps - warmup_steps))
        return 0.5 * (1.0 + math.cos(math.pi * prog))

    scheduler = torch.optim.lr_scheduler.LambdaLR(optimizer, lr_lambda)

    # 5. Multi-Task Training Loop on RTX 5060 GPU
    t_start = time.time()
    best_score = -1.0
    best_state = None
    best_meta = None
    best_epoch = 0

    route_indices = list(range(len(route_all)))
    meta_indices = list(range(len(meta_all)))
    bi_indices = list(range(len(bi_pairs)))
    anchor_indices = list(range(len(anchor_texts)))
    sop_indices = list(range(len(sop_train)))

    rng = random.Random(args.seed)
    step = 0
    for ep in range(1, args.epochs + 1):
        model.train()
        rng.shuffle(sop_indices)
        rng.shuffle(route_indices)
        ep_loss_sop = 0.0
        ep_loss_route = 0.0
        ep_loss_meta = 0.0
        ep_loss_anc = 0.0
        n_batches = 0

        for b_start in range(0, len(sop_indices), args.batch_size):
            b_idx = sop_indices[b_start : b_start + args.batch_size]
            b_texts = [sop_train[i][0] for i in b_idx]
            b_y = torch.tensor(y_sop_tr[b_idx], dtype=torch.float32, device=device)

            # Sample 1 descriptor paraphrase per role each step (prevents wording overfitting!)
            role_proto_texts = [rng.choice(SOP_ROLE_DESCRIPTORS[r]) for r in SOP_ROLES]
            # Also blend with 2 random paraphrases averaged on alternating steps for stability
            if step % 2 == 0:
                role_proto_texts_2 = [rng.choice(SOP_ROLE_DESCRIPTORS[r]) for r in SOP_ROLES]
            else:
                role_proto_texts_2 = None

            optimizer.zero_grad(set_to_none=True)

            # --- Task 1: SOP 7-role multi-label cosine BCE + prototype separation + soft metric ---
            s_ids, s_mask = tokenize_batch(tok, b_texts, 96, device)
            p_ids, p_mask = tokenize_batch(tok, role_proto_texts, 128, device)
            z_s = model(s_ids, s_mask)  # [B, 512]
            z_p = model(p_ids, p_mask)  # [7, 512]
            if role_proto_texts_2 is not None:
                p2_ids, p2_mask = tokenize_batch(tok, role_proto_texts_2, 128, device)
                z_p = F.normalize(0.5 * (z_p + model(p2_ids, p2_mask)), p=2, dim=-1)

            cos_sp = z_s @ z_p.T  # [B, 7]
            eff_sop_s = torch.clamp(sop_scale, 8.0, 22.0)
            eff_sop_m = torch.clamp(sop_margin, 0.44, 0.56)
            logits_sop = eff_sop_s * (cos_sp - eff_sop_m)
            # Slight label smoothing on SOP multi-label targets to reduce over-confidence
            b_y_smooth = b_y * 0.94 + 0.03
            loss_sop_bce = F.binary_cross_entropy_with_logits(
                logits_sop, b_y_smooth, pos_weight=pos_weight_t
            )

            # Prototype separation: keep distinct role prototypes lightly separated (cos <= 0.14)
            p_gram = z_p @ z_p.T
            off_diag = p_gram[~torch.eye(len(SOP_ROLES), dtype=torch.bool, device=device)]
            loss_proto = F.relu(off_diag - 0.14).pow(2).mean()

            # Soft multi-label in-batch pairwise cosine alignment (sharpens 512d linear separability!)
            inter = b_y @ b_y.T
            union = b_y.sum(dim=1, keepdim=True) + b_y.sum(dim=1, keepdim=True).T - inter
            jaccard = inter / torch.clamp(union, min=1.0)
            sim_ss = z_s @ z_s.T
            eye = torch.eye(len(b_idx), dtype=torch.bool, device=device)
            pos_mask = (jaccard >= 0.5) & (~eye)
            neg_mask = (jaccard == 0.0) & (~eye)
            loss_metric = torch.tensor(0.0, device=device)
            if pos_mask.any():
                loss_metric = loss_metric + F.relu(0.60 - sim_ss[pos_mask]).mean()
            if neg_mask.any():
                loss_metric = loss_metric + F.relu(sim_ss[neg_mask] - 0.20).mean()

            loss_sop = loss_sop_bce + 0.50 * loss_proto + 0.30 * loss_metric

            # --- Task 2: Pruned 6-core component routing + none boundary ---
            r_sample = rng.sample(route_indices, k=min(28, len(route_indices)))
            r_texts = [route_all[i][0] for i in r_sample]
            r_targets = torch.tensor(
                [KEPT_ROUTE_TARGETS.index(route_all[i][1]) for i in r_sample],
                dtype=torch.long,
                device=device,
            )
            rt_ids, rt_mask = tokenize_batch(tok, r_texts, 96, device)
            rd_ids, rd_mask = tokenize_batch(tok, route_descs, 128, device)
            z_rt = model(rt_ids, rt_mask)
            z_rd = model(rd_ids, rd_mask)

            scale = torch.clamp(log_scale.exp(), 10.0, 19.0)
            bias = torch.clamp(noul_bias, -0.4, 0.7)
            logits_r = (z_rt @ z_rd.T) * scale
            bias_vec = torch.zeros(len(KEPT_ROUTE_TARGETS), device=device)
            bias_vec[0] = bias
            logits_r = logits_r + bias_vec

            loss_route_ce = F.cross_entropy(logits_r, r_targets, label_smoothing=0.03)
            # Binary none-vs-widget calibration for 0 hard-negative FP
            p_none = torch.softmax(logits_r, dim=-1)[:, 0]
            p_pos = torch.clamp(1.0 - p_none, 1e-6, 1.0 - 1e-6)
            y_pos = (r_targets != 0).float()
            loss_route_gate = F.binary_cross_entropy(p_pos, y_pos)
            loss_route = loss_route_ce + 0.35 * loss_route_gate

            # --- Task 3: Meta Single vs Multi action probe ---
            m_sample = rng.sample(meta_indices, k=min(16, len(meta_indices)))
            m_texts = [meta_all[i][0] for i in m_sample]
            m_y = torch.tensor([meta_all[i][1] for i in m_sample], dtype=torch.float32, device=device)
            mt_ids, mt_mask = tokenize_batch(tok, m_texts, 96, device)
            md_ids, md_mask = tokenize_batch(tok, [META_SINGLE_DESC, META_MULTI_DESC], 128, device)
            z_mt = model(mt_ids, mt_mask)
            z_md = model(md_ids, md_mask)
            m_diff = ((z_mt @ z_md[1]) - (z_mt @ z_md[0])) * scale
            loss_meta = F.binary_cross_entropy_with_logits(m_diff, m_y)

            # --- Task 4: Frozen-teacher anchor & bilingual alignment (anti-forgetting) ---
            # Keep route targets from swallowing unseen Zero-Shot schemas via stronger teacher anchor
            a_sample = rng.sample(anchor_indices, k=min(32, len(anchor_indices)))
            a_texts = [anchor_texts[i] for i in a_sample]
            a_t = anchor_teacher_embs[a_sample]
            at_ids, at_mask = tokenize_batch(tok, a_texts, 96, device)
            z_a = model(at_ids, at_mask)
            loss_distill = (1.0 - (z_a * a_t).sum(dim=-1)).mean()

            bi_sample = rng.sample(bi_indices, k=min(8, len(bi_indices)))
            bz_ids, bz_mask = tokenize_batch(tok, [bi_pairs[i][0] for i in bi_sample], 96, device)
            be_ids, be_mask = tokenize_batch(tok, [bi_pairs[i][1] for i in bi_sample], 96, device)
            z_bz = model(bz_ids, bz_mask)
            z_be = model(be_ids, be_mask)
            bi_logits = (z_bz @ z_be.T) * 14.0
            bi_lbl = torch.arange(len(bi_sample), device=device)
            loss_bi = 0.5 * (F.cross_entropy(bi_logits, bi_lbl) + F.cross_entropy(bi_logits.T, bi_lbl))

            loss_anc = loss_distill + 0.30 * loss_bi

            total_loss = 1.50 * loss_sop + 1.00 * loss_route + 0.35 * loss_meta + 0.85 * loss_anc
            total_loss.backward()
            torch.nn.utils.clip_grad_norm_(model.parameters(), 1.0)
            optimizer.step()
            scheduler.step()

            ep_loss_sop += float(loss_sop.item())
            ep_loss_route += float(loss_route.item())
            ep_loss_meta += float(loss_meta.item())
            ep_loss_anc += float(loss_anc.item())
            n_batches += 1
            step += 1

        # Evaluate on internal validation split (NEVER touches 25 held-out messy SOPs!)
        cur_scale = float(torch.clamp(log_scale.exp(), 10.0, 19.0).item())
        cur_bias = float(torch.clamp(noul_bias, -0.4, 0.7).item())
        metrics = eval_internal_val(
            model, tok, sop_val, route_all, route_descs, meta_all, bi_pairs,
            cur_scale, cur_bias, device,
        )
        # Composite internal selection score: SOP Macro/Micro + Route - FP penalty + Meta + Bilingual
        sel_score = (
            0.40 * metrics["sop_macro_f1"]
            + 0.25 * metrics["sop_micro_f1"]
            + 0.25 * metrics["route_acc"]
            - 0.05 * metrics["route_fp"]
            + 0.05 * metrics["meta_acc"]
            + 0.05 * metrics["bi_cos"]
        )
        if sel_score > best_score:
            best_score = sel_score
            best_epoch = ep
            best_state = {k: v.detach().cpu().clone() for k, v in model.state_dict().items()}
            best_meta = {
                "scale": cur_scale,
                "noul_bias": cur_bias,
                "sop_scale": float(sop_scale.item()),
                "sop_margin": float(sop_margin.item()),
                "metrics": metrics,
            }

        print(
            f"[Epoch {ep:02d}/{args.epochs}] loss(sop={ep_loss_sop/n_batches:.3f} rt={ep_loss_route/n_batches:.3f} "
            f"mt={ep_loss_meta/n_batches:.3f} anc={ep_loss_anc/n_batches:.3f}) | "
            f"VAL SOP Micro={metrics['sop_micro_f1']:.3f} Macro={metrics['sop_macro_f1']:.3f} Ex={metrics['sop_exact']:.3f} | "
            f"Rt={metrics['route_acc']:.3f}(FP={int(metrics['route_fp'])}) Mt={metrics['meta_acc']:.3f} Bi={metrics['bi_cos']:.3f} "
            f"pMax={metrics['proto_max_cos']:.2f}{' *BEST*' if ep == best_epoch else ''}"
        )

    train_secs = time.time() - t_start
    print(f"\nTraining finished in {train_secs:.2f}s | Best epoch: {best_epoch}")
    print(f"Best internal VAL per-role F1: {best_meta['metrics']['per_role_f1']}")

    # Restore best checkpoint
    model.load_state_dict(best_state)
    model.eval()

    # 6. Export FP32 ONNX -> Dynamic INT8 Quantization
    out_dir = pathlib.Path(args.out)
    out_dir.mkdir(parents=True, exist_ok=True)
    fp32_onnx = out_dir / "_tmp_router_fp32.onnx"
    int8_onnx = out_dir / "router.int8.onnx"

    print(f"\nExporting & dynamically quantizing ONNX -> {int8_onnx} ...")
    val_sample_texts = [x[0] for x in sop_val[:64]] + [x[0] for x in route_all[:32]]
    fp32_embs = encode_texts_torch(model, tok, val_sample_texts, 96, device)
    export_and_quantize(model, fp32_onnx, int8_onnx)

    # Verify FP32 vs INT8 cosine fidelity on CPU ORT
    sess = ort.InferenceSession(str(int8_onnx), providers=["CPUExecutionProvider"])
    int8_embs = encode_texts_ort(sess, tok, val_sample_texts, 96)
    fidelities = np.sum(fp32_embs * int8_embs, axis=1)
    print(
        f"INT8 vs FP32 cosine fidelity: mean={fidelities.mean():.5f} "
        f"min={fidelities.min():.5f} p05={np.percentile(fidelities, 5):.5f}"
    )

    # Clean up temporary FP32 file
    if fp32_onnx.exists():
        fp32_onnx.unlink()

    int8_size_mb = int8_onnx.stat().st_size / (1024 * 1024)
    int8_dec_mb = int8_onnx.stat().st_size / 1_000_000
    assert int8_dec_mb <= 25.0, f"INT8 model exceeded 25 MB budget: {int8_dec_mb:.2f} MB!"

    # 7. Save vocab.txt
    saved = tok.save_vocabulary(str(out_dir))
    vocab_src = pathlib.Path(saved[0])
    vocab_dst = out_dir / "vocab.txt"
    if vocab_src.resolve() != vocab_dst.resolve():
        shutil.move(str(vocab_src), str(vocab_dst))

    # 8. Build portable schemas.json using ACTUAL INT8 ONNX vectors!
    # Entries:
    #   - 7 kept route targets (none + 6 core widgets)
    #   - 2 meta probes (meta.single_action, meta.multi_action)
    #   - 7 SOP role prototypes (sop.step_title .. sop.noise)
    entries = []
    # Route kept targets
    route_desc_vecs = encode_texts_ort(sess, tok, route_descs, 128)
    for tid, desc, vec in zip(KEPT_ROUTE_TARGETS, route_descs, route_desc_vecs):
        entries.append(
            {
                "id": tid,
                "desc_hash": hash_desc(desc),
                "embedding": [round(float(x), 6) for x in vec.tolist()],
            }
        )
    # Meta probes
    meta_vecs = encode_texts_ort(sess, tok, [META_SINGLE_DESC, META_MULTI_DESC], 128)
    for mid, mdesc, mvec in [
        ("meta.single_action", META_SINGLE_DESC, meta_vecs[0]),
        ("meta.multi_action", META_MULTI_DESC, meta_vecs[1]),
    ]:
        entries.append(
            {
                "id": mid,
                "desc_hash": hash_desc(mdesc),
                "embedding": [round(float(x), 6) for x in mvec.tolist()],
            }
        )
    # SOP 7-role trained prototype vectors (averaged across descriptors & canonical text)
    for r in SOP_ROLES:
        texts_r = [SOP_CANONICAL_DESCRIPTORS[r]] + SOP_ROLE_DESCRIPTORS[r]
        vecs_r = encode_texts_ort(sess, tok, texts_r, 128)
        proto = vecs_r.mean(axis=0)
        proto = proto / max(1e-12, float(np.linalg.norm(proto)))
        entries.append(
            {
                "id": f"sop.{r}",
                "desc_hash": hash_desc(SOP_CANONICAL_DESCRIPTORS[r]),
                "embedding": [round(float(x), 6) for x in proto.tolist()],
            }
        )

    (out_dir / "schemas.json").write_text(
        json.dumps(
            {
                "model_version": args.version,
                "embed_dim": int(route_desc_vecs.shape[1]),
                "entries": entries,
            },
            ensure_ascii=False,
            indent=2,
        ),
        encoding="utf-8",
    )

    # 9. Write manifest.json (100% compatible with internal/nlengine v1 schema)
    onnx_sha = sha256_file(int8_onnx)
    manifest = {
        "schema_version": 1,
        "model_version": args.version,
        "backbone": args.backbone,
        "onnx_file": "router.int8.onnx",
        "onnx_sha256": onnx_sha,
        "vocab_file": "vocab.txt",
        "schemas_file": "schemas.json",
        "tokenizer_type": "wordpiece_bert",
        "do_lower_case": True,
        "max_text_len": 96,
        "max_desc_len": 128,
        "embed_dim": int(route_desc_vecs.shape[1]),
        "input_names": ["input_ids", "attention_mask"],
        "output_name": "embedding",
        "scale": round(best_meta["scale"], 6),
        "noul_bias": round(best_meta["noul_bias"], 6),
        "pos_gate": 0.50,
        "task_prefixes": {
            "route": "",
            "route_desc": "",
            "retrieve": "",
            "sop": "",
        },
    }
    (out_dir / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8"
    )

    # 10. Save concise training summary alongside? No — keep bundle dir clean; print to stdout!
    print(f"\n=== EXPORTED CANDIDATE BUNDLE v{args.version} -> {out_dir} ===")
    print(f"  router.int8.onnx : {int8_dec_mb:.2f} MB decimal / {int8_size_mb:.2f} MiB ({int8_onnx.stat().st_size} bytes)")
    print(f"  onnx_sha256      : {onnx_sha}")
    print(f"  vocab.txt        : {vocab_dst.stat().st_size / 1024:.1f} KB")
    print(f"  schemas.json     : {len(entries)} entries (7 route + 2 meta + 7 sop)")
    print(f"  scale / noul_bias: {best_meta['scale']:.4f} / {best_meta['noul_bias']:.4f}")
    print(f"  sop_scale/margin : {best_meta['sop_scale']:.4f} / {best_meta['sop_margin']:.4f}")
    print(f"  train wall time  : {train_secs:.2f}s (best epoch {best_epoch}/{args.epochs})")


if __name__ == "__main__":
    main()
