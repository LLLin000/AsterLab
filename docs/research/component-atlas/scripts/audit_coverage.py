#!/usr/bin/env python3
"""Deterministic coverage & frequency audit for 04-experiment-component-coverage-matrix.md.

Parses E01–E40 table rows from 04-experiment-component-coverage-matrix.md and computes:
1. Per-experiment core / aux / optional component sets
2. Batch-by-batch cumulative saturation curves (Core, Core+Aux, All)
3. Per-component (SC-01..SC-34) exact frequency counts across Core, Aux, Core+Aux, Optional, All
4. Verifies every SC-01..SC-34 appearance (including flagging any 0-occurrence component)
"""

from __future__ import annotations

import pathlib
import re
import sys

ATLAS_DIR = pathlib.Path(__file__).resolve().parent.parent
MATRIX_PATH = ATLAS_DIR / "04-experiment-component-coverage-matrix.md"

BATCHES = [
    ("Batch 1 (E01–E06)", range(1, 7)),
    ("Batch 2 (E07–E14)", range(7, 15)),
    ("Batch 3 (E15–E24)", range(15, 25)),
    ("Batch 4 (E25–E32)", range(25, 33)),
    ("Batch 5 (E33–E40)", range(33, 41)),
]

ROW_RE = re.compile(r"^\|\s*\*\*E(\d{2})\*\*\s+([^|]+)\|([^|]*)\|([^|]*)\|([^|]*)\|")
SC_RE = re.compile(r"SC-(\d{2})")


def extract_scs(cell: str) -> list[str]:
    return [f"SC-{m}" for m in SC_RE.findall(cell)]


def main() -> int:
    text = MATRIX_PATH.read_text(encoding="utf-8")
    experiments: dict[int, dict[str, set[str]]] = {}

    for line in text.splitlines():
        m = ROW_RE.match(line)
        if not m:
            continue
        exp_num = int(m.group(1))
        core = set(extract_scs(m.group(3)))
        aux = set(extract_scs(m.group(4)))
        opt = set(extract_scs(m.group(5)))
        experiments[exp_num] = {
            "core": core,
            "aux": aux,
            "core_aux": core | aux,
            "opt": opt,
            "all": core | aux | opt,
        }

    if len(experiments) != 40:
        print(f"ERROR: expected 40 experiments E01..E40, found {len(experiments)}", file=sys.stderr)
        return 1

    print("=== Saturation Curves (E01–E40) ===")
    cum_core: set[str] = set()
    cum_core_aux: set[str] = set()
    cum_all: set[str] = set()

    for label, idx_range in BATCHES:
        prev_core, prev_ca, prev_all = set(cum_core), set(cum_core_aux), set(cum_all)
        for i in idx_range:
            cum_core |= experiments[i]["core"]
            cum_core_aux |= experiments[i]["core_aux"]
            cum_all |= experiments[i]["all"]
        print(
            f"{label:18s} | Core: {len(cum_core):2d} (+{len(cum_core - prev_core):2d}) "
            f"| Core+Aux: {len(cum_core_aux):2d} (+{len(cum_core_aux - prev_ca):2d}) "
            f"| All: {len(cum_all):2d} (+{len(cum_all - prev_all):2d})"
        )

    print("\n=== Component Frequency Table (SC-01..SC-34) ===")
    print("ID    | Core | Aux | Core+Aux | Opt | Total(Any)")
    missing_core_aux: list[str] = []
    missing_all: list[str] = []
    for n in range(1, 35):
        sc = f"SC-{n:02d}"
        c_cnt = sum(1 for e in experiments.values() if sc in e["core"])
        a_cnt = sum(1 for e in experiments.values() if sc in e["aux"])
        ca_cnt = sum(1 for e in experiments.values() if sc in e["core_aux"])
        o_cnt = sum(1 for e in experiments.values() if sc in e["opt"])
        all_cnt = sum(1 for e in experiments.values() if sc in e["all"])
        if ca_cnt == 0:
            missing_core_aux.append(sc)
        if all_cnt == 0:
            missing_all.append(sc)
        print(f"{sc} |  {c_cnt:2d}  | {a_cnt:2d}  |    {ca_cnt:2d}    | {o_cnt:2d}  |    {all_cnt:2d}")

    print(f"\nComponents with 0 Core+Aux hits in E01–E40: {missing_core_aux}")
    print(f"Components with 0 Any hits in E01–E40: {missing_all}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
