#!/usr/bin/env python3
"""CI MyGo Static Reactivity & Threading Gate for AsterLab.

Builds the exact pinned `github.com/egoist/mygo` CLI from go.mod (cached per
version in RUNNER_TEMP / system temp dir) and runs `mygo vet -json` against
`prototypes/mygo-run`.

Policy:
  - Go vet issues (`go`): 0 tolerance (hard fail).
  - Critical MyGo nativeUI bugs (`nativeUI` excluding legacy `c.Theme()` view
    body reads) — i.e., writing signals in view bodies, reading signals outside
    reactive bindings or inside Draw, creating elements outside views, or
    calling ui.Current() off the UI thread: 0 tolerance (hard fail).
  - Legacy `c.Theme()` reads in view bodies: ratcheted (may only stay equal or
    decrease over time, never increase).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import pathlib
import platform
import subprocess
import sys
import tempfile

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")

ROOT = pathlib.Path(__file__).resolve().parents[2]
PROTO = ROOT / "prototypes" / "mygo-run"

# Legacy c.Theme() view-body debt ratchet: count may only stay equal or decrease.
LEGACY_THEME_VIEW_MAX = 102


def resolve_mygo_module() -> tuple[str, pathlib.Path]:
    cmd = ["go", "list", "-m", "-f", "{{.Version}}|{{.Dir}}", "github.com/egoist/mygo"]
    res = subprocess.run(cmd, cwd=PROTO, capture_output=True, text=True, encoding="utf-8", errors="replace")
    if res.returncode != 0 or "|" not in res.stdout:
        raise RuntimeError(f"failed to resolve github.com/egoist/mygo: {res.stderr.strip()}")
    version, mod_dir = res.stdout.strip().split("|", 1)
    if not mod_dir or not pathlib.Path(mod_dir).is_dir():
        dl = subprocess.run(
            ["go", "mod", "download", "github.com/egoist/mygo"],
            cwd=PROTO,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
        )
        if dl.returncode != 0:
            raise RuntimeError(f"go mod download github.com/egoist/mygo failed: {dl.stderr.strip()}")
        res = subprocess.run(cmd, cwd=PROTO, capture_output=True, text=True, encoding="utf-8", errors="replace")
        version, mod_dir = res.stdout.strip().split("|", 1)
    mod_path = pathlib.Path(mod_dir)
    if not mod_path.is_dir():
        raise RuntimeError(f"mygo module directory missing after download: {mod_dir}")
    return version.strip(), mod_path


def ensure_mygo_cli(explicit_bin: str | None) -> tuple[str, pathlib.Path]:
    version, mod_path = resolve_mygo_module()
    if explicit_bin:
        p = pathlib.Path(explicit_bin)
        if not p.is_file():
            raise RuntimeError(f"--mygo-bin does not exist: {explicit_bin}")
        return version, p

    cache_root = pathlib.Path(os.environ.get("RUNNER_TEMP") or tempfile.gettempdir()) / "asterlab-mygo-cli"
    cache_root.mkdir(parents=True, exist_ok=True)
    key = hashlib.sha256(f"{version}|{platform.system()}|{platform.machine()}".encode()).hexdigest()[:12]
    suffix = ".exe" if os.name == "nt" else ""
    bin_path = cache_root / f"mygo-{version}-{key}{suffix}"
    if bin_path.is_file():
        return version, bin_path

    tmp_bin = cache_root / f".tmp-mygo-{os.getpid()}{suffix}"
    print(f"Building pinned mygo CLI ({version}) from {mod_path} ...", flush=True)
    build = subprocess.run(
        ["go", "build", "-o", str(tmp_bin), "./cmd/mygo"],
        cwd=mod_path,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if build.returncode != 0:
        tmp_bin.unlink(missing_ok=True)
        raise RuntimeError(f"failed to build mygo CLI:\n{build.stdout}\n{build.stderr}")
    tmp_bin.replace(bin_path)
    return version, bin_path


def relpath_display(raw_file: str) -> str:
    try:
        return pathlib.Path(raw_file).resolve().relative_to(ROOT).as_posix()
    except Exception:
        return raw_file


def main() -> int:
    ap = argparse.ArgumentParser(description="Run MyGo static reactivity & threading vet gate.")
    ap.add_argument("--mygo-bin", default=None, help="Path to prebuilt pinned mygo CLI binary.")
    ap.add_argument("--print-theme-debt", action="store_true", help="List legacy c.Theme() diagnostics.")
    args = ap.parse_args()

    try:
        version, mygo_bin = ensure_mygo_cli(args.mygo_bin)
    except Exception as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    proc = subprocess.run(
        [str(mygo_bin), "vet", "-json", "."],
        cwd=PROTO,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    raw = proc.stdout.strip() or proc.stderr.strip()
    if not raw:
        print(f"ERROR: mygo vet produced no output (exit={proc.returncode})", file=sys.stderr)
        return 2

    try:
        report = json.loads(raw)
    except json.JSONDecodeError as exc:
        print(f"ERROR: failed to parse mygo vet JSON ({exc}):\n{raw[:1000]}", file=sys.stderr)
        return 2

    go_diags = report.get("go") or []
    native_diags = report.get("nativeUI") or []

    theme_debt = [
        d for d in native_diags
        if ".Theme() reads a value of the window" in (d.get("message") or "")
    ]
    critical = [
        d for d in native_diags
        if ".Theme() reads a value of the window" not in (d.get("message") or "")
    ]

    failed = False
    if go_diags:
        failed = True
        print(f"\nFAIL: {len(go_diags)} Go vet diagnostic(s) found:", file=sys.stderr)
        for d in go_diags:
            print(f"  {relpath_display(d.get('file',''))}:{d.get('line',0)}:{d.get('column',0)}: {d.get('message','')}", file=sys.stderr)

    if critical:
        failed = True
        print(f"\nFAIL: {len(critical)} critical MyGo reactivity/threading violation(s) found:", file=sys.stderr)
        for d in critical:
            print(f"  {relpath_display(d.get('file',''))}:{d.get('line',0)}:{d.get('column',0)}: {d.get('message','')}", file=sys.stderr)

    if len(theme_debt) > LEGACY_THEME_VIEW_MAX:
        failed = True
        print(
            f"\nFAIL: legacy c.Theme() view-body reads increased: {len(theme_debt)} > baseline {LEGACY_THEME_VIEW_MAX}",
            file=sys.stderr,
        )

    if args.print_theme_debt and theme_debt:
        print(f"Legacy c.Theme() view-body reads ({len(theme_debt)}):")
        for d in theme_debt:
            print(f"  {relpath_display(d.get('file',''))}:{d.get('line',0)}: {d.get('package','')}")

    if failed:
        return 1

    print(
        f"mygo vet PASS ({version}): go=0, nativeUI_critical=0, "
        f"legacy_theme_ratchet={len(theme_debt)}/{LEGACY_THEME_VIEW_MAX}"
    )
    if len(theme_debt) < LEGACY_THEME_VIEW_MAX:
        print(
            f"TIP: legacy c.Theme() view-body reads dropped to {len(theme_debt)} "
            f"(lower LEGACY_THEME_VIEW_MAX in scripts/ci/check_mygo_vet.py to lock in progress)."
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
