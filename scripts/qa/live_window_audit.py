#!/usr/bin/env python3
"""Permanent Live Real-Window Automated Audit Gate for AsterLab (mygo-run-e2e.exe).

Drives the live Windows Direct3D executable through `mygo-automation` over loopback TCP,
runs end-to-end operational journeys, verifies pixel luminance for Dark/Light theme switching,
enforces hard red-line regression gates (FindBar height, Escape modal closure without zombie
resurrection, overlay mutual exclusion, zero Lab-mode floating bar ghosts, zero engineering
leaks, narrow-window auto-collapse), and emits screenshots + JSON/Markdown audit reports.
"""

from __future__ import annotations

import argparse
import ctypes
import json
import os
import re
import shutil
import struct
import subprocess
import sys
import time
import zlib
from ctypes import wintypes
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_EXE = REPO_ROOT / "dist" / "mygo-run-e2e.exe"
DEFAULT_OUT = REPO_ROOT / "tmp" / "live-window-audit"

FIXTURE_CCK8 = (
    REPO_ROOT
    / "prototypes"
    / "mygo-run"
    / "testdata"
    / "protocols"
    / "04_cck8_ic50_drug_screen.asterml"
)
FIXTURE_HUVEC = (
    REPO_ROOT
    / "prototypes"
    / "mygo-run"
    / "internal"
    / "asterdoc"
    / "testdata"
    / "huvec-tube.asterml"
)

LEAK_PATTERNS = [
    ("map[", re.compile(r"map\[")),
    ("asterml:", re.compile(r"asterml:")),
    ("TODO", re.compile(r"\bTODO\b")),
    ("blk-", re.compile(r"\bblk-")),
    ("SC-num", re.compile(r"\bSC-\d+")),
]

LINE_RE = re.compile(
    r"^(?P<indent>\s*)(?P<ref>@e\d+)\s+\[(?P<role>[^\]]+)\]"
    r"(?:\s+\"(?P<label>(?:[^\"\\]|\\.)*)\")?"
    r"(?P<rest>.*)$"
)
KEY_RE = re.compile(r'\bkey=(?:"((?:[^"\\]|\\.)*)"|([^\s]+))')
VAL_RE = re.compile(r'\bvalue="((?:[^"\\]|\\.)*)"')
BOUNDS_RE = re.compile(r"\bbounds=([-\d.,x]+)")


def parse_snapshot(text: str) -> list[dict[str, Any]]:
    elems: list[dict[str, Any]] = []
    stack: list[tuple[int, str]] = []
    for raw in text.splitlines():
        m = LINE_RE.match(raw)
        if not m:
            continue
        indent = len(m.group("indent"))
        role = m.group("role")
        label = (m.group("label") or "").replace('\\"', '"')
        rest = m.group("rest") or ""
        km = KEY_RE.search(rest)
        key = (km.group(1) or km.group(2)) if km else ""
        vm = VAL_RE.search(rest)
        value = vm.group(1).replace('\\"', '"') if vm else ""
        bm = BOUNDS_RE.search(rest)
        bounds = bm.group(1) if bm else ""
        flags = set(rest.split())

        while stack and stack[-1][0] >= indent:
            stack.pop()
        ancestors = [s[1] for s in stack]
        stack.append((indent, f"{role}:{label or key}"))

        elems.append(
            {
                "ref": m.group("ref"),
                "role": role,
                "label": label,
                "key": key,
                "value": value,
                "bounds": bounds,
                "rest": rest.strip(),
                "indent": indent,
                "ancestors": ancestors,
                "offscreen": "offscreen" in flags,
                "disabled": "disabled" in flags,
                "checked": "checked" in flags,
                "selected": "selected" in flags,
                "expanded": "expanded" in flags,
                "focused": "focused" in flags,
                "raw": raw.strip(),
            }
        )
    return elems


def parse_bounds(bounds: str) -> tuple[float, float, float, float] | None:
    m = re.match(r"([-\d.]+),([-\d.]+),([-\d.]+)x([-\d.]+)", bounds)
    if not m:
        return None
    return float(m.group(1)), float(m.group(2)), float(m.group(3)), float(m.group(4))


def mean_png_luminance(path: Path) -> float:
    """Compute average perceptual luminance (0..255) of a PNG screenshot.
    Uses Pillow when installed, falling back to a pure-stdlib PNG decoder.
    """
    try:
        from PIL import Image  # type: ignore

        with Image.open(path) as img:
            rgb = img.convert("RGB")
            # Downsample for instant sampling across the whole canvas.
            small = rgb.resize((160, 90))
            pixels = (
                list(small.get_flattened_data())
                if hasattr(small, "get_flattened_data")
                else list(small.getdata())
            )
            if not pixels:
                return -1.0
            total = sum(0.2126 * r + 0.7152 * g + 0.0722 * b for r, g, b in pixels)
            return round(total / len(pixels), 2)
    except Exception:
        pass

    data = path.read_bytes()
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        return -1.0
    pos = 8
    width = height = bit_depth = color_type = 0
    idat = bytearray()
    while pos < len(data):
        length = struct.unpack(">I", data[pos : pos + 4])[0]
        ctype = data[pos + 4 : pos + 8]
        chunk = data[pos + 8 : pos + 8 + length]
        pos += 12 + length
        if ctype == b"IHDR":
            width, height, bit_depth, color_type = struct.unpack(">IIBB", chunk[:10])
        elif ctype == b"IDAT":
            idat.extend(chunk)
        elif ctype == b"IEND":
            break
    if bit_depth != 8 or color_type not in (2, 6) or width == 0 or height == 0:
        return -1.0
    bpp = 3 if color_type == 2 else 4
    raw = zlib.decompress(bytes(idat))
    stride = width * bpp
    recon = bytearray(height * stride)
    for y in range(height):
        flt = raw[y * (stride + 1)]
        row_in = raw[y * (stride + 1) + 1 : (y + 1) * (stride + 1)]
        row_off = y * stride
        prev_off = (y - 1) * stride
        for i in range(stride):
            x = row_in[i]
            a = recon[row_off + i - bpp] if i >= bpp else 0
            b = recon[prev_off + i] if y > 0 else 0
            c = recon[prev_off + i - bpp] if (y > 0 and i >= bpp) else 0
            if flt == 0:
                v = x
            elif flt == 1:
                v = (x + a) & 0xFF
            elif flt == 2:
                v = (x + b) & 0xFF
            elif flt == 3:
                v = (x + ((a + b) >> 1)) & 0xFF
            else:
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                v = (x + pr) & 0xFF
            recon[row_off + i] = v
    step_y = max(1, height // 60)
    step_x = max(1, width // 80)
    total = 0.0
    count = 0
    for y in range(0, height, step_y):
        off = y * stride
        for x in range(0, width, step_x):
            idx = off + x * bpp
            r, g, b = recon[idx], recon[idx + 1], recon[idx + 2]
            total += 0.2126 * r + 0.7152 * g + 0.0722 * b
            count += 1
    return round(total / count, 2) if count else -1.0


class AutoClient:
    def __init__(self, session: str, socket: str, snap_dir: Path, out_dir: Path) -> None:
        self.session = session
        self.socket = socket
        self.snap_dir = snap_dir
        self.out_dir = out_dir

    def run(self, *args: str, timeout: float = 25.0) -> tuple[int, str, str]:
        cmd = ["mygo-automation", *args, "--session", self.session]
        try:
            res = subprocess.run(
                cmd,
                capture_output=True,
                text=True,
                encoding="utf-8",
                errors="replace",
                timeout=timeout,
            )
            return res.returncode, res.stdout.strip(), res.stderr.strip()
        except subprocess.TimeoutExpired:
            return -1, "", f"TIMEOUT after {timeout}s: {' '.join(cmd)}"

    def open(self, retries: int = 25) -> str:
        last_err = ""
        for _ in range(retries):
            rc, out, err = self.run("open", "--socket", self.socket, timeout=10.0)
            if rc == 0:
                return out
            last_err = err or out
            time.sleep(0.5)
        raise RuntimeError(f"Failed to open automation socket {self.socket}: {last_err}")

    def close(self) -> None:
        self.run("close", timeout=5.0)

    def windows(self) -> str:
        _, out, _ = self.run("windows", timeout=10.0)
        return out

    def snapshot(
        self, interactive: bool = False, full: bool = False, save_name: str | None = None
    ) -> tuple[str, list[dict[str, Any]]]:
        args = ["snapshot"]
        if interactive:
            args.append("-i")
        if full:
            args.append("--full")
        rc, out, err = self.run(*args, timeout=20.0)
        if rc != 0:
            print(f"  [WARN] snapshot failed: {err or out}")
        if save_name:
            (self.snap_dir / f"{save_name}.txt").write_text(
                out + ("\nSTDERR:\n" + err if err else ""), encoding="utf-8"
            )
        return out, parse_snapshot(out)

    def press(self, sel: str, settle: bool = True, timeout: str = "6s") -> tuple[int, str, str]:
        args = ["press", sel]
        if settle:
            args += ["--settle", "--timeout", timeout]
        return self.run(*args, timeout=20.0)

    def click(self, sel: str, settle: bool = True, timeout: str = "6s") -> tuple[int, str, str]:
        args = ["click", sel]
        if settle:
            args += ["--settle", "--timeout", timeout]
        return self.run(*args, timeout=20.0)

    def fill(
        self, sel: str, text: str, settle: bool = True, timeout: str = "6s"
    ) -> tuple[int, str, str]:
        args = ["fill", sel, text]
        if settle:
            args += ["--settle", "--timeout", timeout]
        return self.run(*args, timeout=20.0)

    def type_text(self, text: str, settle: bool = True, timeout: str = "6s") -> tuple[int, str, str]:
        args = ["type", text]
        if settle:
            args += ["--settle", "--timeout", timeout]
        return self.run(*args, timeout=20.0)

    def key(self, *keys: str, settle: bool = True, timeout: str = "6s") -> tuple[int, str, str]:
        args = ["key", *keys]
        if settle:
            args += ["--settle", "--timeout", timeout]
        return self.run(*args, timeout=20.0)

    def wheel(self, sel: str, dx: int, dy: int, settle: bool = True) -> tuple[int, str, str]:
        args = ["wheel", sel, str(dx), str(dy)]
        if settle:
            args += ["--settle", "--timeout", "4s"]
        return self.run(*args, timeout=15.0)

    def wait_settle(self, timeout: str = "5s") -> tuple[int, str, str]:
        return self.run("wait", "--timeout", timeout, timeout=15.0)

    def screenshot(self, name: str) -> str:
        path = self.out_dir / name
        rc, out, err = self.run("screenshot", str(path), timeout=20.0)
        if rc != 0:
            print(f"  [WARN] screenshot {name} failed: {err or out}")
            return ""
        print(f"  [SHOT] {name} -> {out}")
        return str(path)


def find_el(
    elems: list[dict[str, Any]],
    *,
    key: str | None = None,
    key_prefix: str | None = None,
    key_contains: str | None = None,
    label: str | None = None,
    label_contains: str | None = None,
    roles: set[str] | None = None,
    exclude_disabled: bool = False,
) -> dict[str, Any] | None:
    for e in elems:
        if roles and e["role"] not in roles:
            continue
        if exclude_disabled and e["disabled"]:
            continue
        if key is not None and e["key"] != key:
            continue
        if key_prefix is not None and not e["key"].startswith(key_prefix):
            continue
        if key_contains is not None and key_contains not in e["key"]:
            continue
        if label is not None and e["label"] != label:
            continue
        if label_contains is not None and label_contains not in e["label"]:
            continue
        return e
    return None


def find_all(
    elems: list[dict[str, Any]],
    *,
    key_prefix: str | None = None,
    key_contains: str | None = None,
    label_contains: str | None = None,
    roles: set[str] | None = None,
) -> list[dict[str, Any]]:
    out = []
    for e in elems:
        if roles and e["role"] not in roles:
            continue
        if key_prefix is not None and not e["key"].startswith(key_prefix):
            continue
        if key_contains is not None and key_contains not in e["key"]:
            continue
        if label_contains is not None and label_contains not in e["label"]:
            continue
        out.append(e)
    return out


def resize_window_by_pid(pid: int, width: int, height: int) -> dict[str, Any]:
    if sys.platform != "win32":
        return {"ok": False, "error": "Win32 SetWindowPos only supported on Windows"}
    user32 = ctypes.windll.user32
    SWP_NOMOVE = 0x0002
    SWP_NOZORDER = 0x0004
    SWP_FRAMECHANGED = 0x0020
    SW_RESTORE = 9
    found: list[int] = []
    WNDENUMPROC = ctypes.WINFUNCTYPE(ctypes.c_bool, wintypes.HWND, wintypes.LPARAM)

    def enum_cb(hwnd: int, _lparam: int) -> bool:
        if not user32.IsWindowVisible(hwnd):
            return True
        win_pid = wintypes.DWORD()
        user32.GetWindowThreadProcessId(hwnd, ctypes.byref(win_pid))
        if win_pid.value == pid:
            length = user32.GetWindowTextLengthW(hwnd)
            if length > 0:
                buf = ctypes.create_unicode_buffer(length + 1)
                user32.GetWindowTextW(hwnd, buf, length + 1)
                if "AsterLab" in buf.value:
                    found.append(hwnd)
        return True

    user32.EnumWindows(WNDENUMPROC(enum_cb), 0)
    if not found:
        return {"ok": False, "error": f"No visible AsterLab window found for pid={pid}"}
    hwnd = found[0]
    user32.ShowWindow(hwnd, SW_RESTORE)
    rect_before = wintypes.RECT()
    user32.GetWindowRect(hwnd, ctypes.byref(rect_before))
    ok = bool(
        user32.SetWindowPos(
            hwnd, 0, 0, 0, width, height, SWP_NOMOVE | SWP_NOZORDER | SWP_FRAMECHANGED
        )
    )
    time.sleep(0.6)
    rect_after = wintypes.RECT()
    user32.GetWindowRect(hwnd, ctypes.byref(rect_after))
    return {
        "ok": ok,
        "hwnd": hwnd,
        "before": [rect_before.right - rect_before.left, rect_before.bottom - rect_before.top],
        "after": [rect_after.right - rect_after.left, rect_after.bottom - rect_after.top],
    }


class LiveWindowAuditor:
    def __init__(self, exe_path: Path, out_dir: Path, port: int) -> None:
        self.exe_path = exe_path.resolve()
        self.out_dir = out_dir.resolve()
        self.runtime_dir = self.out_dir / "runtime"
        self.snap_dir = self.out_dir / "snapshots"
        self.socket = f"tcp:127.0.0.1:{port}"
        self.session = f"audit_{port}"
        self.client = AutoClient(self.session, self.socket, self.snap_dir, self.out_dir)

        self.results: list[dict[str, Any]] = []
        self.gates: list[dict[str, Any]] = []
        self.dead_buttons: list[dict[str, Any]] = []
        self.offscreen_elements: list[dict[str, Any]] = []
        self.engineering_leaks: list[dict[str, Any]] = []
        self.screenshots: list[str] = []
        self.seen_leaks: set[tuple[str, str]] = set()
        self.seen_offscreen: set[tuple[str, str, str]] = set()
        self.proc: subprocess.Popen[str] | None = None
        self.stdout_fh: Any = None
        self.stderr_fh: Any = None

    def record(
        self, step_id: str, name: str, status: str, detail: str, shot: str = "", diff: str = ""
    ) -> None:
        self.results.append(
            {
                "id": step_id,
                "name": name,
                "status": status,
                "detail": detail,
                "screenshot": shot,
                "diff_preview": diff[:500] if diff else "",
            }
        )
        print(f"[{status:7s}] {step_id} {name}: {detail}")

    def gate(self, gate_id: str, name: str, passed: bool, detail: str) -> None:
        self.gates.append(
            {"id": gate_id, "name": name, "passed": passed, "detail": detail}
        )
        tag = "GATE OK" if passed else "GATE !!FAIL!!"
        print(f"  [{tag}] {gate_id} {name}: {detail}")

    def shot(self, filename: str) -> str:
        p = self.client.screenshot(filename)
        if p:
            self.screenshots.append(p)
        return p

    def scan_anomalies(self, context: str, elems: list[dict[str, Any]]) -> None:
        for e in elems:
            text_blob = f"{e['label']} | {e['value']}"
            for pat_name, pat in LEAK_PATTERNS:
                if pat.search(text_blob):
                    sig = (pat_name, text_blob[:120])
                    if sig not in self.seen_leaks:
                        self.seen_leaks.add(sig)
                        self.engineering_leaks.append(
                            {
                                "context": context,
                                "pattern": pat_name,
                                "ref": e["ref"],
                                "role": e["role"],
                                "key": e["key"],
                                "text": text_blob[:200],
                            }
                        )
        interactive_roles = {
            "button",
            "textField",
            "comboBox",
            "popUpButton",
            "menuButton",
            "toggleButton",
            "checkBox",
            "radio",
            "switch",
            "tab",
            "menuItem",
            "link",
        }
        active_containers = ("dialog:", "alertDialog:", "toolbar:", "menu:", "popup:")
        for e in elems:
            if e["role"] not in interactive_roles or not e["offscreen"]:
                continue
            in_active = any(any(c in a for c in active_containers) for a in e["ancestors"])
            if in_active:
                sig = (context, e["role"], e["label"] or e["key"])
                if sig not in self.seen_offscreen:
                    self.seen_offscreen.add(sig)
                    self.offscreen_elements.append(
                        {
                            "context": context,
                            "ref": e["ref"],
                            "role": e["role"],
                            "label": e["label"],
                            "key": e["key"],
                            "bounds": e["bounds"],
                            "ancestors": e["ancestors"][-3:],
                        }
                    )

    def press_checked(
        self, context: str, sel: str, label_hint: str = "", allow_empty: bool = False
    ) -> tuple[bool, str, str]:
        rc, diff, err = self.client.press(sel, settle=True, timeout="6s")
        is_empty = rc == 0 and (diff.strip() == "" or "(no changes)" in diff)
        if is_empty and not allow_empty:
            self.dead_buttons.append(
                {
                    "context": context,
                    "selector": sel,
                    "label": label_hint,
                    "diff": diff,
                }
            )
            print(f"  [DEAD!] {context} -> press {sel} ({label_hint}) returned NO CHANGES!")
        if rc != 0:
            print(f"  [ERR] {context} -> press {sel} ({label_hint}) rc={rc} err={err}")
            return False, diff, err
        return not is_empty, diff, err

    def ensure_no_dialog(self, max_tries: int = 4) -> None:
        for _ in range(max_tries):
            _, elems = self.client.snapshot(full=True)
            if not find_el(elems, roles={"dialog", "alertDialog", "menu"}):
                return
            self.client.key("Escape", settle=True)
            time.sleep(0.25)
            _, elems2 = self.client.snapshot(full=True)
            if not find_el(elems2, roles={"dialog", "alertDialog", "menu"}):
                return
            cancel_btn = (
                find_el(elems2, label="取消", roles={"button"})
                or find_el(elems2, label="关闭", roles={"button"})
                or find_el(elems2, label="稍后", roles={"button"})
                or find_el(elems2, label="完成", roles={"button"})
            )
            if cancel_btn:
                self.client.press(cancel_btn["ref"], settle=True)
                time.sleep(0.25)

    def prepare_runtime(self) -> Path:
        if self.runtime_dir.exists():
            shutil.rmtree(self.runtime_dir, ignore_errors=True)
        data_dir = self.runtime_dir / "data"
        vault_dir = self.runtime_dir / "vault"
        data_dir.mkdir(parents=True, exist_ok=True)
        vault_dir.mkdir(parents=True, exist_ok=True)

        if FIXTURE_CCK8.exists():
            shutil.copy2(FIXTURE_CCK8, vault_dir / "HUVEC_CCK8_DrugScreen.asterml")
        else:
            fallback = REPO_ROOT / "prototypes" / "mygo-run" / "internal" / "asterdoc" / "testdata" / "cck8-experiment.asterml"
            if fallback.exists():
                shutil.copy2(fallback, vault_dir / "HUVEC_CCK8_DrugScreen.asterml")
        if FIXTURE_HUVEC.exists():
            shutil.copy2(FIXTURE_HUVEC, vault_dir / "HUVEC_Tube_GelMA.asterml")
        return vault_dir

    def launch_app(self) -> None:
        if not self.exe_path.exists():
            raise FileNotFoundError(f"Executable not found: {self.exe_path}")
        env = os.environ.copy()
        env["MYGO_AUTOMATION"] = self.socket
        env["LABWORKBENCH_DATA_DIR"] = str(self.runtime_dir / "data")
        env["ASTERLAB_VAULT_DIR"] = str(self.runtime_dir / "vault")
        self.stdout_fh = open(self.out_dir / "app_stdout.log", "w", encoding="utf-8")
        self.stderr_fh = open(self.out_dir / "app_stderr.log", "w", encoding="utf-8")
        creationflags = subprocess.CREATE_NEW_PROCESS_GROUP if sys.platform == "win32" else 0
        self.proc = subprocess.Popen(
            [str(self.exe_path)],
            env=env,
            stdout=self.stdout_fh,
            stderr=self.stderr_fh,
            stdin=subprocess.DEVNULL,
            creationflags=creationflags,
        )
        print(f"[LAUNCH] PID={self.proc.pid}, socket={self.socket}")
        time.sleep(2.5)
        wins = self.client.open(retries=25)
        print(f"[OPEN] {wins}")
        wlist = self.client.windows()
        print(f"[WINDOWS] {wlist}")
        self.client.wait_settle("8s")

    def kill_app(self) -> None:
        try:
            self.client.close()
        except Exception:
            pass
        if self.proc is not None:
            pid = self.proc.pid
            if sys.platform == "win32":
                try:
                    subprocess.run(
                        ["taskkill", "/F", "/T", "/PID", str(pid)],
                        capture_output=True,
                        timeout=10,
                    )
                except Exception:
                    pass
            try:
                self.proc.kill()
                self.proc.wait(timeout=5)
            except Exception:
                pass
            print(f"[KILL] Terminated PID={pid}")
        for fh in (self.stdout_fh, self.stderr_fh):
            try:
                if fh:
                    fh.close()
            except Exception:
                pass

    def open_settings(self) -> list[dict[str, Any]]:
        _, elems = self.client.snapshot(full=True)
        st_btn = find_el(elems, label="设置 (Ctrl+,)", roles={"button"})
        if st_btn:
            self.press_checked("open_settings_rail", st_btn["ref"], st_btn["label"])
        else:
            self.client.key("CmdOrCtrl+comma", settle=True)
        time.sleep(0.45)
        _, elems_st = self.client.snapshot(full=True)
        return elems_st

    def select_theme_option(self, target_label: str) -> bool:
        """Inside open Settings -> 外观, click the 外观模式 select and choose target_label ('深色'/'浅色')."""
        _, elems = self.client.snapshot(full=True)
        app_nav = find_el(elems, label="外观", roles={"button", "tab", "listItem", "radio"})
        if app_nav:
            self.client.press(app_nav["ref"], settle=True)
            time.sleep(0.3)
            _, elems = self.client.snapshot(full=True)

        # Look for theme dropdown (popUpButton / comboBox / menuButton) inside Settings dialog.
        dd = None
        for e in elems:
            if e["role"] in ("popUpButton", "comboBox", "menuButton") and any(
                k in (e["label"] + e["value"])
                for k in ("浅色", "深色", "跟随系统", "外观模式", "Light", "Dark", "System")
            ):
                dd = e
                break
        if dd is None:
            # Fallback: first popUpButton/comboBox inside dialog
            for e in elems:
                if e["role"] in ("popUpButton", "comboBox", "menuButton") and any(
                    "dialog:" in a for a in e["ancestors"]
                ):
                    dd = e
                    break
        if dd is not None:
            self.client.press(dd["ref"], settle=True)
            time.sleep(0.35)
            _, elems_pop = self.client.snapshot(full=True)
            opt = find_el(
                elems_pop,
                label_contains=target_label,
                roles={"menuItem", "listItem", "option", "button"},
            )
            if opt:
                self.client.press(opt["ref"], settle=True)
                time.sleep(0.5)
                return True
            self.client.key("Escape", settle=True)
            return False

        # Fallback: direct segmented button / radio for 深色 / 浅色
        direct = find_el(
            elems,
            label_contains=target_label,
            roles={"button", "radio", "toggleButton", "tab"},
        )
        if direct:
            self.client.press(direct["ref"], settle=True)
            time.sleep(0.5)
            return True
        return False

    def run_all(self) -> int:
        self.out_dir.mkdir(parents=True, exist_ok=True)
        self.snap_dir.mkdir(parents=True, exist_ok=True)
        vault_dir = self.prepare_runtime()

        try:
            self.launch_app()

            # === 01. Startup & Home Light ===
            _, elems = self.client.snapshot(full=True, save_name="01_home_light")
            welcome_later = find_el(elems, label="稍后", roles={"button"})
            if welcome_later:
                self.shot("00_welcome_modal.png")
                self.press_checked("welcome_dismiss", welcome_later["ref"], "稍后")
                time.sleep(0.4)
                _, elems = self.client.snapshot(full=True, save_name="01_home_light")
            self.scan_anomalies("home_light", elems)
            shot1 = self.shot("01_home_light.png")
            lum_light = mean_png_luminance(Path(shot1)) if shot1 else -1.0
            has_lib_hdr = bool(find_el(elems, label="实验库"))
            home_cta = find_el(elems, key="home-new-exp-cta-wrap")
            has_empty_pin_card = bool(find_el(elems, label_contains="暂无固定入口"))
            has_empty_agenda_filler = bool(find_el(elems, label_contains="点击周日期条切换日期"))
            self.gate(
                "G-HOME-RESTRAINT",
                "Home collapses empty Pinned card and removes verbose empty-agenda filler",
                not has_empty_pin_card and not has_empty_agenda_filler,
                f"empty_pin_card={has_empty_pin_card}, agenda_filler={has_empty_agenda_filler}",
            )
            tree_item = find_el(elems, key="tree-file:HUVEC_CCK8_DrugScreen.asterml") or find_el(
                elems, key_prefix="tree-file:"
            )
            tree_w = (parse_bounds(tree_item["bounds"]) or (0, 0, 0, 0))[2] if tree_item else 0.0
            self.gate(
                "G-TREE-WIDTH",
                "Left file tree leaf row width >= 210px (ribbon separated & date column removed)",
                tree_w >= 210.0,
                f"tree_row_w={round(tree_w, 1)}px",
            )
            self.record(
                "01",
                "Startup & Home light view",
                "PASS" if (has_lib_hdr and home_cta and lum_light > 200) else "PARTIAL",
                f"实验库={has_lib_hdr}, cta={bool(home_cta)}, lum_light={lum_light}",
                shot1,
            )

            # === 02. New Experiment Dialog + Escape Gate + Create Blank Doc ===
            _, elems = self.client.snapshot(full=True)
            sb_new = find_el(elems, label_contains="新建实验 (Ctrl+N)", roles={"button"})
            if sb_new:
                ok_sb, _, err_sb = self.press_checked("sidebar_new_exp", sb_new["ref"], sb_new["label"])
                if not ok_sb and "stale ref" in (err_sb or ""):
                    _, elems = self.client.snapshot(full=True)
                    sb_new = find_el(elems, label_contains="新建实验 (Ctrl+N)", roles={"button"})
                    if sb_new:
                        self.press_checked("sidebar_new_exp_retry", sb_new["ref"], sb_new["label"])
                time.sleep(0.4)
            _, elems_d = self.client.snapshot(full=True, save_name="02_new_exp_dialog")
            self.scan_anomalies("new_exp_dialog", elems_d)
            shot2 = self.shot("02_new_exp_dialog.png")
            dlg_open = bool(find_el(elems_d, roles={"dialog"}))

            # Gate: Escape closes New Experiment dialog
            self.client.key("Escape", settle=True)
            time.sleep(0.35)
            _, elems_after_esc = self.client.snapshot(full=True, save_name="02a_new_exp_after_esc")
            esc_closed_new_exp = dlg_open and not bool(find_el(elems_after_esc, roles={"dialog"}))
            self.gate(
                "G-ESC-NEWEXP",
                "Escape closes New Experiment dialog",
                esc_closed_new_exp,
                f"opened={dlg_open}, closed_on_esc={esc_closed_new_exp}",
            )

            # Re-open and create '实测空白实验'
            self.ensure_no_dialog()
            _, elems_re = self.client.snapshot(full=True)
            sb_new2 = find_el(elems_re, label_contains="新建实验 (Ctrl+N)", roles={"button"})
            if sb_new2:
                self.press_checked("sidebar_new_exp_reopen", sb_new2["ref"], sb_new2["label"])
                time.sleep(0.4)
            _, elems_d2 = self.client.snapshot(full=True)
            title_field = find_el(elems_d2, label_contains="CCK-8", roles={"textField"}) or find_el(
                elems_d2, roles={"textField"}
            )
            files_before = set(p.name for p in vault_dir.rglob("*.asterml"))
            if title_field:
                self.client.click(title_field["ref"], settle=False)
                self.client.type_text("实测空白实验", settle=True)
                time.sleep(0.3)
                _, elems_typed = self.client.snapshot(full=True)
                confirm = find_el(elems_typed, label="创建并打开", roles={"button"})
                if confirm:
                    self.press_checked("new_exp_confirm", confirm["ref"], "创建并打开")
                    time.sleep(0.7)
            files_after = set(p.name for p in vault_dir.rglob("*.asterml"))
            new_files = sorted(files_after - files_before)
            self.ensure_no_dialog()
            _, elems_b = self.client.snapshot(full=True, save_name="03_blank_doc_created")
            self.scan_anomalies("blank_doc_created", elems_b)
            shot3 = self.shot("03_blank_doc_created.png")
            self.record(
                "02",
                "Create blank experiment '实测空白实验'",
                "PASS" if new_files else "FAIL",
                f"new_files={new_files}",
                shot3,
            )

            # === 02b. Blank doc floating toolbar '+' Slash menu ===
            _, elems_b = self.client.snapshot(full=True)
            plus_btn = find_el(elems_b, key="ftb-insert") or find_el(
                elems_b, label_contains="插入科学组件"
            )
            if plus_btn:
                ok_p, diff_p, _ = self.press_checked("ftb_insert_slash", plus_btn["ref"], plus_btn["label"])
                time.sleep(0.4)
                _, elems_s = self.client.snapshot(full=True, save_name="04_slash_menu_open")
                self.scan_anomalies("slash_menu_open", elems_s)
                shot4 = self.shot("04_slash_menu_open.png")
                grp_opt = find_el(elems_s, label_contains="实验分组", roles={"button", "menuItem", "listItem"})
                has_gt = False
                if grp_opt:
                    self.press_checked("slash_insert_group", grp_opt["ref"], grp_opt["label"])
                    time.sleep(0.5)
                    _, elems_sg = self.client.snapshot(full=True, save_name="04b_after_insert_group")
                    has_gt = bool(find_el(elems_sg, label_contains="添加组"))
                self.record(
                    "02b",
                    "Floating toolbar '+' Slash menu & insert 实验分组",
                    "PASS" if has_gt else "PARTIAL",
                    f"menu_opened={ok_p}, group_table_present={has_gt}",
                    shot4,
                )
            else:
                self.record("02b", "Floating toolbar '+' Slash menu", "FAIL", "ftb-insert not found")
            self.ensure_no_dialog()

            # === 03. Rich Experiment (HUVEC_CCK8_DrugScreen.asterml) — ALL 4 Modes ===
            _, elems_t = self.client.snapshot(full=True)
            rich_item = find_el(elems_t, key="tree-file:HUVEC_CCK8_DrugScreen.asterml") or find_el(
                elems_t, label_contains="HUVEC_CCK8_DrugScreen"
            )
            if rich_item:
                self.press_checked("open_rich_huvec", rich_item["ref"], rich_item["label"])
                time.sleep(0.8)
            _, elems_r = self.client.snapshot(full=True, save_name="05_rich_edit")
            self.scan_anomalies("rich_edit", elems_r)
            has_ai_scope = bool(find_el(elems_r, key_prefix="doc-ai-scope:"))
            has_ov_strip = bool(find_el(elems_r, key="doc-overview-strip"))
            self.gate(
                "G-DOC-NO-OVERLAP-BARS",
                "Document header removes doc-ai-scope pill and body removes overlapping doc-overview-strip",
                not has_ai_scope and not has_ov_strip,
                f"has_ai_scope={has_ai_scope}, has_ov_strip={has_ov_strip}",
            )
            shot5 = self.shot("05_rich_edit.png")
            self.record(
                "03",
                "Open rich HUVEC CCK-8 doc (Edit mode)",
                "PASS" if rich_item else "FAIL",
                f"opened={bool(rich_item)}, elems={len(elems_r)}",
                shot5,
            )

            # 03a. Plate well click -> selection bar visible (not offscreen!)
            well_btn = None
            elems_pw = elems_r
            for _ in range(4):
                well_btn = (
                    find_el(elems_pw, key="A1", roles={"button", "cell", "toggleButton"})
                    or find_el(elems_pw, label="孔 A1", roles={"button", "cell", "toggleButton"})
                    or find_el(elems_pw, key="B1", roles={"button", "cell", "toggleButton"})
                    or find_el(elems_pw, label="孔 B1", roles={"button", "cell", "toggleButton"})
                )
                if well_btn and not well_btn["offscreen"]:
                    break
                scrolls = [e for e in elems_pw if e["role"] == "scroll"]
                if not scrolls:
                    break
                doc_scroll = max(scrolls, key=lambda s: (parse_bounds(s["bounds"]) or (0, 0, 0, 0))[2])
                self.client.wheel(doc_scroll["ref"], 0, 320)
                time.sleep(0.25)
                _, elems_pw = self.client.snapshot(full=True)
            plate_bar_visible = False
            if well_btn:
                ok_w, _, _ = self.press_checked("plate_well_click", well_btn["ref"], well_btn["label"] or well_btn["key"])
                time.sleep(0.35)
                _, elems_ps = self.client.snapshot(full=True, save_name="05c_plate_selected")
                self.scan_anomalies("plate_selected", elems_ps)
                sel_el = find_el(elems_ps, label_contains="统一填充") or find_el(elems_ps, label_contains="已选")
                plate_bar_visible = bool(sel_el and not sel_el["offscreen"])
                shot5c = self.shot("05c_plate_selected.png")
                self.record(
                    "03a",
                    "Plate well selection bar",
                    "PASS" if (ok_w and plate_bar_visible) else "PARTIAL",
                    f"well={well_btn['label'] or well_btn['key']}, bar_visible={plate_bar_visible}",
                    shot5c,
                )
            else:
                self.record("03a", "Plate well selection bar", "FAIL", "No plate well found")
            self.gate(
                "G-PLATE-SELBAR",
                "Plate selection bar visible above grid on well click",
                plate_bar_visible,
                f"plate_bar_visible={plate_bar_visible}",
            )

            # 03b. Ctrl+F FindBar Gate (even when focused inside prose editor!)
            prose_el = find_el(elems_r, label_contains="科学笔记正文", roles={"textField"}) or find_el(
                elems_pw, roles={"textField"}
            )
            if prose_el:
                self.client.click(prose_el["ref"], settle=False)
                time.sleep(0.2)
            self.client.key("CmdOrCtrl+f", settle=True)
            time.sleep(0.4)
            _, elems_fb = self.client.snapshot(full=True, save_name="05d_findbar_open")
            fb_in = find_el(elems_fb, label_contains="查找", roles={"textField"}) or find_el(
                elems_fb, key_contains="find", roles={"textField"}
            )
            fb_height = 0.0
            match_txt = "none"
            if fb_in:
                b = parse_bounds(fb_in["bounds"])
                fb_height = b[3] if b else 0.0
                self.client.fill(fb_in["ref"], "Doxorubicin", settle=True)
                time.sleep(0.4)
                _, elems_fb2 = self.client.snapshot(full=True, save_name="05d_findbar_searched")
                self.scan_anomalies("findbar", elems_fb2)
                match_txt = next(
                    (e["label"] for e in elems_fb2 if re.search(r"\d+\s*/\s*\d+", e["label"])),
                    "none",
                )
                shot5d = self.shot("05d_findbar.png")
                self.client.key("Escape", settle=True)
                time.sleep(0.3)
            else:
                shot5d = self.shot("05d_findbar.png")
            findbar_ok = bool(fb_in) and fb_height >= 24.0
            self.gate(
                "G-FINDBAR-HEIGHT",
                "Ctrl+F opens unsliced FindBar (height >= 24px)",
                findbar_ok,
                f"opened={bool(fb_in)}, input_height={fb_height}px, match='{match_txt}'",
            )
            self.record(
                "03b",
                "Ctrl+F FindBar search",
                "PASS" if findbar_ok else "FAIL",
                f"height={fb_height}px, match='{match_txt}'",
                shot5d,
            )

            # 03c. More Document Actions (...) compact submenu gate
            _, elems_dm = self.client.snapshot(full=True)
            doc_more = find_el(elems_dm, label="更多文档操作", roles={"button", "menuButton"})
            menu_items: list[dict[str, Any]] = []
            if doc_more:
                self.press_checked("doc_more_menu", doc_more["ref"], doc_more["label"])
                time.sleep(0.35)
                shot5e = self.shot("05e_doc_more_menu.png")
                _, elems_mo = self.client.snapshot(full=True, save_name="05e_doc_more_menu")
                self.scan_anomalies("doc_more_menu", elems_mo)
                menu_items = [e for e in elems_mo if e["role"] == "menuItem"]
                self.client.key("Escape", settle=True)
                time.sleep(0.3)
            else:
                shot5e = self.shot("05e_doc_more_menu.png")
            offscreen_menu_items = [e["label"] for e in menu_items if e["offscreen"]]
            menu_compact_ok = len(menu_items) > 0 and len(menu_items) <= 15 and not offscreen_menu_items
            self.gate(
                "G-DOC-MORE-MENU",
                "'...' menu compact (<= 15 top-level items, 0 offscreen)",
                menu_compact_ok,
                f"top_level_items={len(menu_items)}, offscreen={offscreen_menu_items}",
            )
            self.record(
                "03c",
                "More Document Actions (...) menu",
                "PASS" if menu_compact_ok else "PARTIAL",
                f"items={[e['label'] for e in menu_items[:10]]}",
                shot5e,
            )

            # 03d. Lab / Review / Manuscript modes -> ZERO floating toolbar ghosts!
            ghost_violations: list[str] = []
            for mode_id, mode_name, key_pfx, lbl_hint, shot_name in [
                ("03d", "Lab/Run mode", "doc-mode-lab:", "实验执行模式", "06_rich_lab_run.png"),
                ("03e", "Review mode", "doc-mode-rev:", "计划 vs 实际", "07_rich_review.png"),
                ("03f", "Manuscript mode", "doc-mode-ms:", "出版 / 手稿预览", "08_rich_manuscript.png"),
            ]:
                _, elems_m = self.client.snapshot(full=True)
                mtab = find_el(elems_m, key_prefix=key_pfx) or find_el(elems_m, label_contains=lbl_hint)
                if not mtab and mode_id == "03f":
                    more_btn = find_el(elems_m, label_contains="更多文档操作")
                    if more_btn:
                        self.press_checked("open_more_for_ms", more_btn["ref"], more_btn["label"])
                        time.sleep(0.35)
                        _, elems_menu = self.client.snapshot(full=True)
                        mtab = find_el(elems_menu, label_contains="出版 / 手稿预览")
                if mtab:
                    self.press_checked(f"switch_{mode_id}", mtab["ref"], mtab["label"])
                    time.sleep(0.55)
                _, elems_mode = self.client.snapshot(full=True, save_name=shot_name.replace(".png", ""))
                self.scan_anomalies(mode_name, elems_mode)
                ftb_ghosts = [e["key"] for e in elems_mode if e["key"].startswith("ftb-") or e["key"] == "doc-ftb-rail"]
                if ftb_ghosts:
                    ghost_violations.append(f"{mode_name}:{ftb_ghosts}")
                if mode_id == "03e":
                    plan_na_hits = [e["label"] for e in elems_mode if "原计划不可用" in e["label"]]
                    self.gate(
                        "G-REVIEW-NO-FALLBACK-SPAM",
                        "Review mode never repeats '原计划不可用'",
                        len(plan_na_hits) == 0,
                        f"occurrences={len(plan_na_hits)}",
                    )
                if mode_id == "03f":
                    ms_leaks = [
                        e["label"]
                        for e in elems_mode
                        if any(
                            tok in e["label"]
                            for tok in ("DESIGN ·", "CONTEXT LENS ·", "跨容器仅共享实验条件")
                        )
                    ]
                    self.gate(
                        "G-MANUSCRIPT-CLEAN",
                        "Manuscript has zero English eyebrow prefixes or engineering prose leaks",
                        len(ms_leaks) == 0,
                        f"leaks={ms_leaks}",
                    )
                sh = self.shot(shot_name)
                self.record(
                    mode_id,
                    mode_name,
                    "PASS" if (mtab and not ftb_ghosts) else "FAIL",
                    f"tab={bool(mtab)}, ftb_ghosts={ftb_ghosts}",
                    sh,
                )
            self.gate(
                "G-NO-FTB-GHOSTS",
                "Zero Edit Floating Toolbar ghosts in Lab/Review/Manuscript modes",
                len(ghost_violations) == 0,
                f"violations={ghost_violations}",
            )

            # Back to Edit mode
            _, elems_ms = self.client.snapshot(full=True)
            edit_tab = find_el(elems_ms, key_prefix="doc-mode-ed:") or find_el(elems_ms, label_contains="编辑设计模式")
            if edit_tab:
                self.press_checked("mode_back_edit", edit_tab["ref"], edit_tab["label"], allow_empty=True)
                time.sleep(0.4)

            # === 04. Right Drawer (Outline, Calc/Timer, Inspector, AsterNous) ===
            outline_count_ok = False
            calc_reset_ok = False
            nous_gear_ok = False
            for sid, shot_name, dname, rkey in [
                ("040", "09_drawer_outline.png", "Outline", "right-rail-0-0"),
                ("04a", "10_drawer_calc_timer.png", "Calc/Timer", "right-rail-0-1"),
                ("04b", "12_drawer_inspector.png", "Inspector", "right-rail-inspector"),
                ("04c", "13_drawer_asternous.png", "AsterNous", "right-rail-asternous"),
            ]:
                _, elems_dr = self.client.snapshot(full=True)
                btn = find_el(elems_dr, key=rkey)
                if btn:
                    self.press_checked(f"drawer_{dname}", btn["ref"], btn["label"] or rkey)
                    time.sleep(0.45)
                    _, elems_open = self.client.snapshot(full=True, save_name=shot_name.replace(".png", ""))
                    self.scan_anomalies(f"drawer_{dname}", elems_open)
                    extra = ""
                    if dname == "Outline":
                        ol_cnt = find_el(elems_open, key="rd-ol-count") or find_el(elems_open, label_contains=" 项")
                        ol_w = (parse_bounds(ol_cnt["bounds"]) or (0, 0, 0, 0))[2] if ol_cnt else 0.0
                        outline_count_ok = bool(ol_cnt and not ol_cnt["offscreen"] and ol_w >= 20.0)
                        rd_rail = find_el(elems_open, key="right-rail-0-0")
                        rd_cls = find_el(elems_open, key="right-drawer-close") or find_el(elems_open, label="收起抽屉", roles={"button"})
                        rb = parse_bounds(rd_rail["bounds"]) if rd_rail else None
                        cb = parse_bounds(rd_cls["bounds"]) if rd_cls else None
                        gap_r = round(rb[0] - (cb[0] + cb[2]), 1) if (rb and cb) else 999.0
                        drawer_x_flush_ok = bool(rb and cb and 0.0 <= gap_r <= 28.0)
                        self.gate(
                            "G-RIGHT-DRAWER-X-FLUSH",
                            "Right drawer close 'X' sits flush right against right rail (<= 28px gap, zero titlebar collision)",
                            drawer_x_flush_ok,
                            f"rail_left={round(rb[0],1) if rb else None}, x_right={round(cb[0]+cb[2],1) if cb else None}, gap_r={gap_r}px",
                        )
                        extra = f", count_w={round(ol_w, 1)}px, x_gap_r={gap_r}px"
                    elif dname == "Calc/Timer":
                        reset_btn = find_el(elems_open, label="重置", roles={"button"})
                        calc_reset_ok = bool(reset_btn and not reset_btn["offscreen"])
                        extra = f", reset_visible={calc_reset_ok}"
                    elif dname == "AsterNous":
                        gear_btn = None
                        for e in elems_open:
                            bx = (parse_bounds(e["bounds"]) or (0, 0, 0, 0))[0]
                            if e["role"] == "button" and bx > 650 and any(
                                t in (e["label"] + e["key"]) for t in ("设置", "配置", "settings", "gear")
                            ):
                                gear_btn = e
                                break
                        if gear_btn:
                            ok_g, _, _ = self.press_checked("asternous_gear", gear_btn["ref"], gear_btn["label"] or gear_btn["key"])
                            nous_gear_ok = ok_g
                            time.sleep(0.3)
                            self.shot("13b_drawer_asternous_settings.png")
                            # Toggle back
                            _, elems_back_g = self.client.snapshot(full=True)
                            back_btn = None
                            for e in elems_back_g:
                                bx = (parse_bounds(e["bounds"]) or (0, 0, 0, 0))[0]
                                if e["role"] == "button" and bx > 650 and any(
                                    t in (e["label"] + e["key"]) for t in ("返回", "设置", "配置", "settings", "gear")
                                ):
                                    back_btn = e
                                    break
                            if back_btn:
                                self.client.press(back_btn["ref"], settle=True)
                                time.sleep(0.25)
                            extra = f", gear_toggle={nous_gear_ok}"
                    sh = self.shot(shot_name)
                    self.record(sid, f"Right drawer: {dname}", "PASS", f"key={rkey}{extra}", sh)
                else:
                    self.record(sid, f"Right drawer: {dname}", "FAIL", f"key={rkey} not found")
            self.gate(
                "G-OUTLINE-COUNT-INTACT",
                "Outline drawer item count is not crushed/truncated (width >= 24px)",
                outline_count_ok,
                f"outline_count_ok={outline_count_ok}",
            )
            self.gate(
                "G-CALC-RESET-VISIBLE",
                "Calc/Timer right drawer '重置' button inside card (not offscreen)",
                calc_reset_ok,
                f"calc_reset_ok={calc_reset_ok}",
            )
            self.gate(
                "G-NOUS-GEAR-REACTIVE",
                "AsterNous settings gear toggles reactively (not dead)",
                nous_gear_ok,
                f"nous_gear_ok={nous_gear_ok}",
            )

            # === 05. Pantry & Vivarium ===
            _, elems_ws = self.client.snapshot(full=True)
            pan_btn = find_el(elems_ws, label="储藏室", roles={"button"})
            if pan_btn:
                self.press_checked("left_rail_pantry", pan_btn["ref"], pan_btn["label"])
                time.sleep(0.5)
                _, elems_p1 = self.client.snapshot(full=True, save_name="15_pantry_reagents")
                self.scan_anomalies("pantry_reagents", elems_p1)
                sh15 = self.shot("15_pantry_reagents.png")
                self.record("05a", "Pantry: 试剂", "PASS", f"elems={len(elems_p1)}", sh15)

                viv_tab = find_el(elems_p1, label_contains="动物房", roles={"tab", "button", "radio", "toggleButton"})
                if viv_tab:
                    self.press_checked("pantry_tab_vivarium", viv_tab["ref"], viv_tab["label"])
                    time.sleep(0.45)
                _, elems_v = self.client.snapshot(full=True, save_name="17_vivarium")
                self.scan_anomalies("vivarium", elems_v)
                sh17 = self.shot("17_vivarium.png")
                self.record("05b", "Pantry: 动物房", "PASS" if viv_tab else "FAIL", f"tab={bool(viv_tab)}", sh17)

                zero_filter_leaks = [
                    e["label"]
                    for e in (elems_p1 + elems_v)
                    if any(
                        tok in e["label"]
                        for tok in ("-80°C (0)", "SPF 屏障 (0)", "(可拖)", "(点切)", "(SidePeek)", "(ArrivedOn)")
                    )
                ]
                self.gate(
                    "G-TOOLS-EMPTY-CLEAN",
                    "Empty Pantry/Vivarium hides (0) filter strips and leaks zero implementation jargon",
                    len(zero_filter_leaks) == 0,
                    f"leaks={zero_filter_leaks}",
                )

            # Return to rich HUVEC doc
            _, elems_ws = self.client.snapshot(full=True)
            ft_btn = find_el(elems_ws, label="实验文件树", roles={"button"})
            if ft_btn:
                self.press_checked("left_rail_files", ft_btn["ref"], ft_btn["label"], allow_empty=True)
                time.sleep(0.4)
            _, elems_back = self.client.snapshot(full=True)
            rich_again = find_el(elems_back, key="tree-file:HUVEC_CCK8_DrugScreen.asterml") or find_el(
                elems_back, key_prefix="ptab-pane-root-file-"
            )
            if rich_again:
                self.press_checked("reopen_rich_huvec", rich_again["ref"], rich_again["label"], allow_empty=True)
                time.sleep(0.4)

            # === 06. Overlay Mutual Exclusion & Search Quality ===
            self.client.key("CmdOrCtrl+k", settle=True)
            time.sleep(0.4)
            _, elems_cp = self.client.snapshot(full=True, save_name="18_command_palette")
            self.scan_anomalies("command_palette", elems_cp)
            cp_in = find_el(elems_cp, roles={"comboBox", "textField"})
            cp_has_open_settings = False
            if cp_in:
                self.client.fill(cp_in["ref"], "设置", settle=True)
                time.sleep(0.35)
                _, elems_cp2 = self.client.snapshot(full=True, save_name="18b_command_palette_searched")
                cp_has_open_settings = bool(find_el(elems_cp2, label_contains="打开设置"))
            sh18 = self.shot("18_command_palette.png")
            cp_has_legend = bool(find_el(elems_cp, label="↑↓"))
            self.gate(
                "G-CP-NO-KEY-LEGEND",
                "Command Palette removes banned bottom '↑↓ · Enter · Esc' legend strip",
                not cp_has_legend,
                f"has_legend={cp_has_legend}",
            )
            self.gate(
                "G-CP-OPEN-SETTINGS",
                "Command Palette '设置' finds '打开设置'",
                cp_has_open_settings,
                f"found={cp_has_open_settings}",
            )

            # Press Ctrl+Shift+F directly while Command Palette is open -> mutual exclusion!
            self.client.key("CmdOrCtrl+Shift+f", settle=True)
            time.sleep(0.45)
            _, elems_gs = self.client.snapshot(full=True, save_name="19_global_search")
            self.scan_anomalies("global_search", elems_gs)
            open_dialogs = [e for e in elems_gs if e["role"] == "dialog"]
            is_global_search = any("全库搜索" in e["label"] for e in open_dialogs)
            mutual_excl_ok = len(open_dialogs) == 1 and is_global_search
            self.gate(
                "G-OVERLAY-MUTEX",
                "Ctrl+Shift+F switches from Command Palette to Global Search (only 1 dialog)",
                mutual_excl_ok,
                f"open_dialog_count={len(open_dialogs)}, dialogs={[e['label'] for e in open_dialogs]}",
            )

            gs_in = find_el(elems_gs, roles={"comboBox", "textField"})
            false_blank_match = False
            gs_hits = 0
            if gs_in:
                self.client.click(gs_in["ref"], settle=False)
                self.client.type_text("HUVEC", settle=True)
                time.sleep(0.5)
                _, elems_gs2 = self.client.snapshot(full=True, save_name="19b_global_search_results")
                items = [
                    e
                    for e in elems_gs2
                    if e["role"] in {"listItem", "option", "button"}
                    and any("dialog:全库搜索" in a for a in e["ancestors"])
                    and any(k in e["key"] for k in ("hit:", "hdr:"))
                ]
                if not items:
                    items = find_all(elems_gs2, roles={"listItem", "option"})
                gs_hits = len(items)
                false_blank_match = any("实测空白实验" in (i["label"] + i["raw"]) for i in items)
            sh19 = self.shot("19_global_search.png")
            self.gate(
                "G-SEARCH-PRECISION",
                "Global Search 'HUVEC' does not falsely match '实测空白实验'",
                gs_hits > 0 and not false_blank_match,
                f"hits={gs_hits}, false_blank_match={false_blank_match}",
            )
            self.record("06", "Command Palette & Global Search", "PASS" if (cp_has_open_settings and mutual_excl_ok and not false_blank_match) else "PARTIAL", f"cp_settings={cp_has_open_settings}, mutex={mutual_excl_ok}, gs_hits={gs_hits}", sh19)
            self.ensure_no_dialog()

            # === 07. Settings Escape + No Zombie Resurrection + Real Dark/Light 2x Switch ===
            elems_st = self.open_settings()
            self.scan_anomalies("settings_appearance", elems_st)
            sh20 = self.shot("20_settings_appearance.png")

            # Switch category -> press Escape -> verify closed -> click unrelated button -> verify stays closed!
            hk_nav = find_el(elems_st, label="快捷键", roles={"button", "tab", "listItem", "radio"})
            if hk_nav:
                self.client.press(hk_nav["ref"], settle=True)
                time.sleep(0.3)
            self.client.key("Escape", settle=True)
            time.sleep(0.35)
            _, elems_st_esc = self.client.snapshot(full=True)
            closed_after_esc = not bool(find_el(elems_st_esc, roles={"dialog"}))
            # Unrelated UI interaction: click right rail Outline
            outline_btn = find_el(elems_st_esc, key="right-rail-0-0")
            if outline_btn:
                self.client.press(outline_btn["ref"], settle=True)
                time.sleep(0.35)
            _, elems_st_post = self.client.snapshot(full=True)
            no_zombie = closed_after_esc and not bool(find_el(elems_st_post, roles={"dialog"}))
            self.gate(
                "G-SETTINGS-NO-ZOMBIE",
                "Settings closes on Escape and never resurrects on next click",
                no_zombie,
                f"closed_after_esc={closed_after_esc}, stayed_closed={no_zombie}",
            )

            # Switch #1: Light -> Dark
            self.open_settings()
            sw1 = self.select_theme_option("深色")
            self.client.key("Escape", settle=True)
            time.sleep(0.45)
            sh_dark1 = self.shot("23_dark_mode_rich_doc.png")
            lum_dark1 = mean_png_luminance(Path(sh_dark1)) if sh_dark1 else -1.0

            # Switch #2 (consecutive!): Dark -> Light
            self.open_settings()
            sw2 = self.select_theme_option("浅色")
            self.client.key("Escape", settle=True)
            time.sleep(0.45)
            sh_light2 = self.shot("23b_light_mode_restored.png")
            lum_light2 = mean_png_luminance(Path(sh_light2)) if sh_light2 else -1.0

            # Switch #3: Back to Dark for narrow-window visual check too (optional) or keep Dark!
            self.open_settings()
            sw3 = self.select_theme_option("深色")
            self.client.key("Escape", settle=True)
            time.sleep(0.45)

            dark_lum_ok = sw1 and lum_dark1 > 0 and lum_dark1 < 75.0 and (lum_light - lum_dark1) > 110.0
            two_x_switch_ok = sw1 and sw2 and lum_light2 > 200.0
            self.gate(
                "G-DARK-MODE-PIXELS",
                "Dark Mode genuinely darkens rendered canvas (lum < 75 & delta > 110)",
                dark_lum_ok,
                f"lum_light={lum_light}, lum_dark={lum_dark1}, delta={round(lum_light - lum_dark1, 2)}",
            )
            self.gate(
                "G-SETTINGS-2X-SWITCH",
                "2x consecutive settingsSelect switches (Light -> Dark -> Light) succeed",
                two_x_switch_ok,
                f"sw1={sw1}, sw2={sw2}, lum_light_restored={lum_light2}",
            )
            self.record(
                "07",
                "Settings Escape, Dark Mode Pixels & 2x Switch",
                "PASS" if (no_zombie and dark_lum_ok and two_x_switch_ok) else "FAIL",
                f"no_zombie={no_zombie}, lum_light={lum_light}, lum_dark={lum_dark1}, lum_restored={lum_light2}",
                sh_dark1,
            )

            # === 08. Narrow Desktop Window 960x700 Auto-Collapse ===
            # Switch back to light for crisp narrow check too
            self.open_settings()
            self.select_theme_option("浅色")
            self.client.key("Escape", settle=True)
            time.sleep(0.35)

            narrow_ok = False
            rz: dict[str, Any] = {}
            if self.proc is not None:
                rz = resize_window_by_pid(self.proc.pid, 960, 700)
                self.client.wait_settle("5s")
                time.sleep(0.6)
                _, elems_nw = self.client.snapshot(full=True, save_name="24_narrow_960x700_doc")
                self.scan_anomalies("narrow_960x700", elems_nw)
                sh24 = self.shot("24_narrow_960x700_doc.png")
                # Check that left file tree panel auto-collapsed (tree-file items no longer visible)
                tree_visible = bool(find_el(elems_nw, key="tree-file:HUVEC_CCK8_DrugScreen.asterml"))
                narrow_ok = bool(rz.get("ok")) and not tree_visible
                self.gate(
                    "G-NARROW-AUTOCOLLAPSE",
                    "960x700 narrow window auto-collapses left file tree sidebar",
                    narrow_ok,
                    f"resize={rz}, left_tree_visible={tree_visible}",
                )
                self.record(
                    "08",
                    "Narrow desktop window 960x700",
                    "PASS" if narrow_ok else "PARTIAL",
                    f"resize={rz}, left_tree_visible={tree_visible}",
                    sh24,
                )

            # === Global Zero-Leak Gate ===
            self.gate(
                "G-ZERO-LEAKS",
                "Zero raw engineering leaks (blk- / map[ / asterml: / SC-num / TODO)",
                len(self.engineering_leaks) == 0,
                f"leak_count={len(self.engineering_leaks)}",
            )
        finally:
            self.kill_app()
            self.export_reports()

        failed_gates = [g for g in self.gates if not g["passed"]]
        print(
            f"\n[SUMMARY] Gates: {len(self.gates) - len(failed_gates)}/{len(self.gates)} passed | "
            f"Leaks: {len(self.engineering_leaks)} | Dead buttons: {len(self.dead_buttons)}"
        )
        return 0 if not failed_gates else 1

    def export_reports(self) -> None:
        report = {
            "exe": str(self.exe_path),
            "out_dir": str(self.out_dir),
            "summary": {
                "gates_total": len(self.gates),
                "gates_passed": sum(1 for g in self.gates if g["passed"]),
                "gates_failed": sum(1 for g in self.gates if not g["passed"]),
                "journeys_total": len(self.results),
                "journeys_pass": sum(1 for r in self.results if r["status"] == "PASS"),
                "dead_buttons_count": len(self.dead_buttons),
                "offscreen_elements_count": len(self.offscreen_elements),
                "engineering_leaks_count": len(self.engineering_leaks),
                "screenshots_count": len(self.screenshots),
            },
            "gates": self.gates,
            "results": self.results,
            "dead_buttons": self.dead_buttons,
            "offscreen_elements": self.offscreen_elements,
            "engineering_leaks": self.engineering_leaks,
            "screenshots": self.screenshots,
        }
        (self.out_dir / "report.json").write_text(
            json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8"
        )

        lines = [
            "# AsterLab Live Real-Window Automated Audit Report",
            "",
            f"- Executable: `{self.exe_path}`",
            f"- Hard Gates: **{report['summary']['gates_passed']}/{report['summary']['gates_total']}** passed",
            f"- Journeys: **{report['summary']['journeys_pass']}/{report['summary']['journeys_total']}** PASS",
            f"- Dead Buttons: **{report['summary']['dead_buttons_count']}** | Offscreen Active: **{report['summary']['offscreen_elements_count']}** | Engineering Leaks: **{report['summary']['engineering_leaks_count']}**",
            "",
            "## Hard Red-Line Gates",
            "",
            "| Gate ID | Assertion | Result | Detail |",
            "|---|---|---|---|",
        ]
        for g in self.gates:
            res = "**PASS**" if g["passed"] else "**FAIL**"
            lines.append(f"| `{g['id']}` | {g['name']} | {res} | {g['detail'].replace('|', '/')} |")

        lines += [
            "",
            "## Journey Matrix",
            "",
            "| ID | Journey | Status | Detail | Screenshot |",
            "|---|---|---|---|---|",
        ]
        for r in self.results:
            shot_base = Path(r["screenshot"]).name if r["screenshot"] else ""
            lines.append(
                f"| {r['id']} | {r['name']} | **{r['status']}** | {r['detail'].replace('|', '/')} | `{shot_base}` |"
            )

        lines.append("\n## Raw Engineering Leaks\n")
        if self.engineering_leaks:
            for lk in self.engineering_leaks:
                lines.append(
                    f"- `{lk['context']}` [{lk['pattern']}] {lk['ref']} [{lk['role']}] key=`{lk['key']}`: `{lk['text']}`"
                )
        else:
            lines.append("- None")

        (self.out_dir / "report.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
        print(f"[REPORT] Wrote {self.out_dir / 'report.json'} and {self.out_dir / 'report.md'}")


def main() -> int:
    parser = argparse.ArgumentParser(description="AsterLab Live Real-Window Automated Audit Gate")
    parser.add_argument("--exe", type=Path, default=DEFAULT_EXE, help="Path to mygo-run-e2e.exe")
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT, help="Output directory for shots & reports")
    parser.add_argument("--port", type=int, default=19892, help="Loopback TCP port for MYGO_AUTOMATION")
    parser.add_argument("--non-strict", action="store_true", help="Exit 0 even if hard gates fail")
    args = parser.parse_args()

    auditor = LiveWindowAuditor(args.exe, args.out, args.port)
    rc = auditor.run_all()
    return 0 if args.non_strict else rc


if __name__ == "__main__":
    raise SystemExit(main())
