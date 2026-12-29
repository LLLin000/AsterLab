#!/usr/bin/env python3
"""CI UI & Design-System Hygiene Gate for AsterLab Pure-Go desktop & mobile."""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKSPACE_ROOT = ROOT.parent
PROTO = ROOT / "prototypes" / "mygo-run"

TARGET_DIRS = [
    PROTO / "internal" / "shell",
    PROTO / "internal" / "asterdoc",
    PROTO / "internal" / "tools",
    PROTO / "internal" / "uikit" / "kit",
    PROTO / "internal" / "storybook",
    PROTO / "cmd" / "storybook",
    # Sibling clean UI packages (present in multi-repo integration workspace)
    WORKSPACE_ROOT / "AsterUI" / "agent",
    WORKSPACE_ROOT / "AsterUI" / "components",
    WORKSPACE_ROOT / "AsterUI" / "craft",
    WORKSPACE_ROOT / "AsterUI" / "gallery",
    WORKSPACE_ROOT / "AsterUI" / "motion",
    WORKSPACE_ROOT / "AsterUI" / "cmd",
    WORKSPACE_ROOT / "AsterCore" / "vizui",
    WORKSPACE_ROOT / "AsterCore" / "vizui" / "labsticker",
    WORKSPACE_ROOT / "AsterNous" / "ui",
    WORKSPACE_ROOT / "AsterNous" / "ui" / "cmd",
]
TARGET_FILES = [
    PROTO / "experiment_page.go",
    PROTO / "vault_host.go",
    PROTO / "update_host.go",
]

LEGACY_DIRS = [
    PROTO / "internal" / "protocol",
    PROTO / "internal" / "runworkspace",
    PROTO / "internal" / "runui",
    PROTO / "internal" / "resultgrid",
    PROTO / "internal" / "designer",
    PROTO / "internal" / "blockui",
    PROTO / "internal" / "blocks",
    PROTO / "internal" / "uikit" / "plate",
]
LEGACY_FILES = [
    PROTO / "main.go",
    PROTO / "design_page.go",
    PROTO / "design_canvas.go",
    PROTO / "notebook_page.go",
]

# Legacy debt ratchet: counts may only stay equal or decrease over time.
LEGACY_MAX_BASELINE = {
    "FontSize": 64,
    "Padding": 70,
    "Radius": 64,
}

# Active package phase-out ratchets: counts may only stay equal or decrease over time.
# Raw ui.SelectBase is hard-banned (0 tolerance) in experiment_page.go, internal/shell/,
# and all other active packages outside internal/asterdoc/ (inputs.go and AsterUI/components/ excluded).
ACTIVE_MAX_BASELINE = {
    "Gradient": 10,
    "SelectBaseAsterdoc": 26,
    "UnnamedNousCallback": 0,
    "SpacingArithmetic": 43,
}

LITERAL_COLOR_RE = re.compile(r"\b(?:ui|s|style)\.(Hex|RGBA)\(")
TINY_REM_RE = re.compile(r"\bt\.Rem\(\s*0?\.(?:[0-7]\d*|8[0-4])\s*\)")
RAW_CTX_MENU_RE = re.compile(r"\bcomponents\.ContextMenu\(")
LITERAL_FONT_RE = re.compile(r"\bFontSize\(\s*[0-9]")
LITERAL_RADIUS_RE = re.compile(r"\bRadius\(\s*(?!0(?:\.0+)?\s*\))[0-9]")
PADDING_CALL_RE = re.compile(r"\b(?:ui|s|style)\.Padding\(([^)]+)\)")
NUMERIC_ARG_RE = re.compile(r"^[0-9]+(?:\.[0-9]+)?$")
GRADIENT_RE = re.compile(r"\bui\.(?:GradientFill\(|LinearGradient\b)")
RAW_SELECT_BASE_RE = re.compile(r"\bui\.SelectBase\(")
UNNAMED_NOUS_CALLBACK_RE = re.compile(
    r"\bnousui\.RenderSettings\(.*func\(\s*(?:_\s+)?nousui\.SettingsState\s*\)"
)
SPACING_ARITH_RE = re.compile(r"Spacing[0-9]+\)\s*[+-]\s*[0-9]")
BANNED_WAIT_TERM_RE = re.compile(r'"[^"]*(?:等待孵育|孵育空档|孵育等待)[^"]*"')


def iter_go_files(dirs: list[pathlib.Path], files: list[pathlib.Path], *, recursive: bool = True):
    seen: set[pathlib.Path] = set()
    for d in dirs:
        if d.is_dir():
            candidates = sorted(d.rglob("*.go")) if recursive else sorted(d.glob("*.go"))
            for p in candidates:
                rp = p.resolve()
                if not p.name.endswith("_test.go") and rp not in seen:
                    seen.add(rp)
                    yield p
    for p in files:
        if p.is_file():
            rp = p.resolve()
            if rp not in seen:
                seen.add(rp)
                yield p


def has_nonzero_literal_padding(line: str) -> str | None:
    for m in PADDING_CALL_RE.finditer(line):
        args = [a.strip() for a in m.group(1).split(",")]
        if any(NUMERIC_ARG_RE.match(a) and float(a) != 0 for a in args):
            return m.group(0)
    return None


def main() -> int:
    violations: list[str] = []
    active_ratchet_hits: dict[str, list[str]] = {k: [] for k in ACTIVE_MAX_BASELINE}

    for path in iter_go_files(TARGET_DIRS, TARGET_FILES, recursive=True):
        try:
            rel = path.relative_to(ROOT).as_posix()
        except ValueError:
            rel = path.relative_to(WORKSPACE_ROOT).as_posix()
        is_select_base_exempt = rel.startswith("AsterUI/components/") or path.name == "inputs.go"
        is_asterdoc_pkg = rel.startswith("prototypes/mygo-run/internal/asterdoc/")

        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            stripped = line.strip()
            if stripped.startswith("//"):
                continue
            if m := LITERAL_COLOR_RE.search(line):
                violations.append(f"{rel}:{lineno}: literal color {m.group(0)} outside internal/theme")
            if m := TINY_REM_RE.search(line):
                violations.append(f"{rel}:{lineno}: sub-12px {m.group(0)}; use theme Tokens Text* instead")
            if RAW_CTX_MENU_RE.search(line):
                violations.append(f"{rel}:{lineno}: raw components.ContextMenu(...) banned; use internal/uikit/kit.ContextMenu")
            if LITERAL_FONT_RE.search(line):
                violations.append(f"{rel}:{lineno}: literal FontSize(...) banned; use theme Tokens Text* or t.Rem(...)")
            if pad := has_nonzero_literal_padding(line):
                violations.append(f"{rel}:{lineno}: literal {pad} banned; use tok.Spacing* or t.Space(...)")
            if LITERAL_RADIUS_RE.search(line):
                violations.append(f"{rel}:{lineno}: literal Radius(...) banned; use tok.ControlRadius/PanelRadius/DialogRadius/PillRadius")
            if m := BANNED_WAIT_TERM_RE.search(line):
                violations.append(f"{rel}:{lineno}: banned ActionWait UI term {m.group(0)}; use 等待 per FS-2026-006")
            if m := GRADIENT_RE.search(line):
                active_ratchet_hits["Gradient"].append(
                    f"{rel}:{lineno}: {m.group(0)} banned in active UI; use solid theme Tokens surfaces"
                )
            if RAW_SELECT_BASE_RE.search(line) and not is_select_base_exempt:
                if is_asterdoc_pkg:
                    active_ratchet_hits["SelectBaseAsterdoc"].append(
                        f"{rel}:{lineno}: raw ui.SelectBase(...) banned; use components.Select/SelectString"
                    )
                else:
                    violations.append(
                        f"{rel}:{lineno}: raw ui.SelectBase(...) banned; use components.Select/SelectString"
                    )
            if UNNAMED_NOUS_CALLBACK_RE.search(line):
                active_ratchet_hits["UnnamedNousCallback"].append(
                    f"{rel}:{lineno}: unnamed/ignored nousui.RenderSettings callback parameter drops saved settings"
                )
            if m := SPACING_ARITH_RE.search(line):
                active_ratchet_hits["SpacingArithmetic"].append(
                    f"{rel}:{lineno}: token-offset arithmetic evasion '{m.group(0)}' banned; use 4px grid tokens directly"
                )

    for kind, hits in active_ratchet_hits.items():
        cap = ACTIVE_MAX_BASELINE[kind]
        if len(hits) > cap:
            violations.append(
                f"active ratchet exceeded for {kind}: got {len(hits)} > baseline {cap} (do not add new violations)"
            )
            violations.extend(hits)

    legacy_counts = {"FontSize": 0, "Padding": 0, "Radius": 0}
    for path in iter_go_files(LEGACY_DIRS, LEGACY_FILES, recursive=False):
        for line in path.read_text(encoding="utf-8").splitlines():
            if line.strip().startswith("//"):
                continue
            if LITERAL_FONT_RE.search(line):
                legacy_counts["FontSize"] += 1
            if has_nonzero_literal_padding(line):
                legacy_counts["Padding"] += 1
            if LITERAL_RADIUS_RE.search(line):
                legacy_counts["Radius"] += 1

    for kind, count in legacy_counts.items():
        cap = LEGACY_MAX_BASELINE[kind]
        if count > cap:
            violations.append(
                f"legacy ratchet exceeded for {kind}: got {count} > baseline {cap} (do not add new literals to legacy packages)"
            )

    if violations:
        print("UI hygiene check failed:", file=sys.stderr)
        for v in violations:
            print("  " + v, file=sys.stderr)
        return 1

    active_summary = ", ".join(
        f"{k}={len(active_ratchet_hits[k])}/{ACTIVE_MAX_BASELINE[k]}"
        for k in ACTIVE_MAX_BASELINE
    )
    print(
        "ui hygiene check: ok (0 violations in active UI packages; "
        f"active ratchet {active_summary}; "
        f"legacy ratchet FontSize={legacy_counts['FontSize']}/{LEGACY_MAX_BASELINE['FontSize']}, "
        f"Padding={legacy_counts['Padding']}/{LEGACY_MAX_BASELINE['Padding']}, "
        f"Radius={legacy_counts['Radius']}/{LEGACY_MAX_BASELINE['Radius']})"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
