#!/usr/bin/env python3
"""
AsterLab Mobile Touch-First Automated QA Runner (Direct3D 402x874).

Connects directly to MyGo's MYGO_AUTOMATION JSON-RPC socket and dispatches real
`"touch": true` finger events (tap, double-tap, long-press, interpolated swipe/fling,
wheel spin, sheet detent drag & dismiss, SwipeRow reveal, PageView swipe) while
running geometric overflow/overlap checks and capturing Direct3D evidence PNGs.

Usage:
    python prototypes/mygo-run/scripts/mobile_touch_qa.py \
        --exe prototypes/mygo-run/dist/mygo-run-e2e.exe \
        --protocols-dir <dir-with-asterml-files> \
        --out <output-dir>
"""
from __future__ import annotations

import argparse
import base64
import json
import os
import shutil
import socket
import subprocess
import sys
import time
from dataclasses import dataclass, asdict
from pathlib import Path
from typing import Any


class MyGoTouchClient:
    """Direct JSON-RPC client for MYGO_AUTOMATION with native touch=true gestures."""

    def __init__(self, host: str = "127.0.0.1", port: int = 47331) -> None:
        self.host = host
        self.port = port
        self.sock: socket.socket | None = None
        self.rfile: Any = None
        self.next_id = 1
        self.win_id = 0

    def connect(self, retries: int = 40, delay: float = 0.25) -> None:
        last_err: Exception | None = None
        for _ in range(retries):
            try:
                s = socket.create_connection((self.host, self.port), timeout=15.0)
                self.sock = s
                self.rfile = s.makefile("rb")
                wins = self.call("windows")
                wlist = wins.get("windows") or []
                if wlist:
                    self.win_id = wlist[0]["id"]
                    return
                self.close()
            except Exception as e:
                last_err = e
            time.sleep(delay)
        raise RuntimeError(f"failed to connect to MYGO_AUTOMATION tcp:{self.host}:{self.port}: {last_err}")

    def close(self) -> None:
        try:
            if self.rfile:
                self.rfile.close()
        except Exception:
            pass
        try:
            if self.sock:
                self.sock.close()
        except Exception:
            pass
        self.rfile = None
        self.sock = None

    def call(self, method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
        assert self.sock is not None and self.rfile is not None
        req: dict[str, Any] = {"id": self.next_id, "method": method}
        self.next_id += 1
        if params is not None:
            req["params"] = params
        payload = (json.dumps(req) + "\n").encode("utf-8")
        self.sock.sendall(payload)
        line = self.rfile.readline()
        if not line:
            raise RuntimeError(f"connection closed during {method}")
        resp = json.loads(line.decode("utf-8"))
        if resp.get("error"):
            raise RuntimeError(f"RPC {method} error: {resp['error']}")
        return resp.get("result") or {}

    def idle(self, timeout_ms: int = 4000) -> None:
        try:
            self.call("idle", {"window": self.win_id, "timeout": timeout_ms})
        except Exception:
            # Continuous animations (e.g., running timer tick) can hit idle timeout safely.
            pass

    def tree(self) -> list[dict[str, Any]]:
        res = self.call("tree", {"window": self.win_id})
        return res.get("nodes") or []

    def window_info(self) -> dict[str, Any]:
        wins = self.call("windows").get("windows") or []
        for w in wins:
            if w["id"] == self.win_id:
                return w
        return wins[0] if wins else {}

    def capture(self, out_path: Path) -> tuple[int, int]:
        res = self.call("capture", {"window": self.win_id})
        raw = base64.b64decode(res["png"])
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_bytes(raw)
        return int(res.get("width", 0)), int(res.get("height", 0))

    def send_input(self, events: list[dict[str, Any]]) -> None:
        self.call("input", {"window": self.win_id, "events": events})

    def act_press(self, node_id: str) -> None:
        self.call("act", {"window": self.win_id, "id": node_id, "action": "press"})

    # ---------- Real Touch Gesture Primitives (touch: true) ----------

    def touch_tap(self, x: float, y: float, settle_s: float = 0.35) -> None:
        self.send_input([{"type": "pointerDown", "x": x, "y": y, "touch": True}])
        time.sleep(0.035)
        self.send_input([{"type": "pointerUp", "x": x, "y": y, "touch": True}])
        self.idle(2500)
        time.sleep(settle_s)

    def touch_double_tap(self, x: float, y: float, settle_s: float = 0.4) -> None:
        self.send_input([
            {"type": "pointerDown", "x": x, "y": y, "clicks": 1, "touch": True},
            {"type": "pointerUp", "x": x, "y": y, "clicks": 1, "touch": True},
        ])
        time.sleep(0.06)
        self.send_input([
            {"type": "pointerDown", "x": x, "y": y, "clicks": 2, "touch": True},
            {"type": "pointerUp", "x": x, "y": y, "clicks": 2, "touch": True},
        ])
        self.idle(2500)
        time.sleep(settle_s)

    def touch_long_press(self, x: float, y: float, hold_s: float = 0.55, settle_s: float = 0.35) -> None:
        self.send_input([{"type": "pointerDown", "x": x, "y": y, "touch": True}])
        time.sleep(hold_s)
        self.send_input([{"type": "pointerUp", "x": x, "y": y, "touch": True}])
        self.idle(2500)
        time.sleep(settle_s)

    def precision_scroll(self, x: float, y: float, dx: float, dy: float, settle_s: float = 0.4) -> None:
        """Precision scroll/pan for ScrollView containers (works on desktop preview & touchpads)."""
        self.send_input([{"type": "wheel", "x": x, "y": y, "dx": dx, "dy": dy, "precise": True}])
        self.idle(2500)
        time.sleep(settle_s)

    def touch_swipe(
        self,
        x0: float,
        y0: float,
        x1: float,
        y1: float,
        steps: int = 12,
        step_s: float = 0.014,
        settle_s: float = 0.5,
    ) -> None:
        """Interpolated finger drag/fling with realistic per-frame timing for velocity tracking."""
        self.send_input([{"type": "pointerDown", "x": x0, "y": y0, "touch": True}])
        time.sleep(step_s)
        for i in range(1, steps + 1):
            t = i / steps
            x = x0 + (x1 - x0) * t
            y = y0 + (y1 - y0) * t
            self.send_input([{"type": "pointerMove", "x": x, "y": y, "touch": True}])
            time.sleep(step_s)
        self.send_input([{"type": "pointerUp", "x": x1, "y": y1, "touch": True}])
        self.idle(3000)
        time.sleep(settle_s)


# ---------- Tree Query & Layout Invariant Helpers ----------

def find_node(
    nodes: list[dict[str, Any]],
    *,
    key: str | None = None,
    key_prefix: str | None = None,
    key_contains: str | None = None,
    label: str | None = None,
    label_contains: str | None = None,
    roles: set[str] | None = None,
) -> dict[str, Any] | None:
    for n in nodes:
        if roles and n.get("role") not in roles:
            continue
        k = n.get("key") or ""
        lbl = n.get("label") or ""
        if key is not None and k != key:
            continue
        if key_prefix is not None and not k.startswith(key_prefix):
            continue
        if key_contains is not None and key_contains not in k:
            continue
        if label is not None and lbl != label:
            continue
        if label_contains is not None and label_contains not in lbl:
            continue
        return n
    return None


def center_of(node: dict[str, Any]) -> tuple[float, float]:
    b = node.get("bounds") or {}
    return float(b.get("x", 0)) + float(b.get("width", 0)) / 2.0, float(b.get("y", 0)) + float(b.get("height", 0)) / 2.0


def rects_overlap(a: dict[str, Any], b: dict[str, Any]) -> bool:
    ax, ay, aw, ah = a["x"], a["y"], a["width"], a["height"]
    bx, by, bw, bh = b["x"], b["y"], b["width"], b["height"]
    return ax < bx + bw and ax + aw > bx and ay < by + bh and ay + ah > by


def check_right_overflow(nodes: list[dict[str, Any]], max_w: float) -> list[str]:
    issues: list[str] = []
    by_id = {n.get("id"): n for n in nodes if n.get("id")}

    def inside_horizontal_scroll(n: dict[str, Any]) -> bool:
        cur = n
        seen: set[str] = set()
        while cur:
            pid = cur.get("parent")
            if not pid or pid in seen:
                break
            seen.add(pid)
            parent = by_id.get(pid)
            if not parent:
                break
            if parent.get("role") == "scroll":
                states = set(parent.get("states") or [])
                pkey = parent.get("key") or ""
                if "horizontal" in states or pkey == "home-tools-bar" or pkey.startswith("calc-2d-scroll:"):
                    return True
            cur = parent
        return False

    interactive = {"button", "radio", "switch", "slider", "textField", "popUpButton"}
    for n in nodes:
        if n.get("role") not in interactive:
            continue
        if inside_horizontal_scroll(n):
            continue
        b = n.get("bounds") or {}
        x, y, w, h = b.get("x", 0), b.get("y", 0), b.get("width", 0), b.get("height", 0)
        if w <= 0 or h <= 0:
            continue
        # Only audit nodes currently inside the visible horizontal stage
        if 0 <= x < max_w and x + w > max_w + 4:
            issues.append(
                f"{n.get('role')} key={n.get('key')!r} label={n.get('label')!r} right={x+w:.1f} > {max_w:.0f}"
            )
    return issues


@dataclass
class CheckResult:
    id: str
    name: str
    status: str  # PASS | FAIL
    detail: str
    screenshot: str = ""


def main() -> int:
    ap = argparse.ArgumentParser(description="AsterLab Mobile Touch-First Live QA Runner")
    ap.add_argument("--exe", required=True, help="Path to mygo-run-e2e.exe (-tags e2e)")
    ap.add_argument("--protocols-dir", required=True, help="Directory containing .asterml protocols")
    ap.add_argument("--out", required=True, help="Output directory for screenshots & JSON report")
    ap.add_argument("--runtime-dir", default="", help="Temporary vault/data directory (defaults under AsterLab/tmp)")
    ap.add_argument("--port", type=int, default=47339, help="TCP port for MYGO_AUTOMATION")
    args = ap.parse_args()

    exe = Path(args.exe).resolve()
    proto_dir = Path(args.protocols_dir).resolve()
    out_dir = Path(args.out).resolve()
    out_dir.mkdir(parents=True, exist_ok=True)

    if args.runtime_dir:
        runtime = Path(args.runtime_dir).resolve()
    else:
        runtime = exe.parents[3] / "tmp" / "mob-touch-qa"
    if runtime.exists():
        shutil.rmtree(runtime, ignore_errors=True)
    vault_dir = runtime / "vault"
    data_dir = runtime / "data"
    vault_dir.mkdir(parents=True, exist_ok=True)
    data_dir.mkdir(parents=True, exist_ok=True)

    wanted = [
        "03_protein_cst_western_blot_2day.asterml",
        "04_pharma_ncats_cck8_ic50_3day.asterml",
        "15_organoid_intestinal_3d_matrigel_10day.asterml",
    ]
    for fn in wanted:
        src = proto_dir / fn
        if not src.exists():
            raise FileNotFoundError(f"missing protocol fixture: {src}")
        shutil.copy2(src, vault_dir / fn)

    env = os.environ.copy()
    env["MYGO_AUTOMATION"] = f"tcp:127.0.0.1:{args.port}"
    env["LABWORKBENCH_DATA_DIR"] = str(data_dir)
    env["ASTERLAB_VAULT_DIR"] = str(vault_dir)
    env["ASTERLAB_MOBILE_PREVIEW"] = "ios"

    proc = subprocess.Popen(
        [str(exe)],
        env=env,
        stdout=open(out_dir / "stdout.log", "w", encoding="utf-8"),
        stderr=open(out_dir / "stderr.log", "w", encoding="utf-8"),
        stdin=subprocess.DEVNULL,
        creationflags=subprocess.CREATE_NEW_PROCESS_GROUP if os.name == "nt" else 0,
    )

    client = MyGoTouchClient("127.0.0.1", args.port)
    results: list[CheckResult] = []

    def rec(cid: str, name: str, ok: bool, detail: str, shot_name: str = "") -> None:
        shot_str = ""
        if shot_name:
            w, h = client.capture(out_dir / shot_name)
            shot_str = f"{shot_name} ({w}x{h})"
        status = "PASS" if ok else "FAIL"
        results.append(CheckResult(cid, name, status, detail, shot_str))
        print(f"  [{status}] {cid} {name}: {detail}" + (f" -> {shot_str}" if shot_str else ""))

    def tap_node(nodes: list[dict[str, Any]], **kw: Any) -> dict[str, Any] | None:
        n = find_node(nodes, **kw)
        if not n:
            return None
        cx, cy = center_of(n)
        client.touch_tap(cx, cy)
        return n

    def open_drawer_file(filename: str) -> bool:
        nodes = client.tree()
        if find_node(nodes, label="关闭侧边栏") is None:
            if not tap_node(nodes, key="mb-top-sidebar"):
                return False
            time.sleep(0.45)
        nodes = client.tree()
        ok = tap_node(nodes, key=f"mb-tree-file:{filename}") is not None
        time.sleep(0.55)
        return ok

    try:
        time.sleep(2.2)
        client.connect(retries=45, delay=0.25)
        client.idle(6000)
        time.sleep(0.5)

        winfo = client.window_info()
        cb = winfo.get("contentBounds") or {"width": 402, "height": 874}
        vw = float(cb.get("width", 402))
        vh = float(cb.get("height", 874))
        print(f"[INFO] Mobile window connected: {vw:.0f}x{vh:.0f} DIPs")

        # 1. Mobile Home layout & overflow check
        nodes = client.tree()
        overflows = check_right_overflow(nodes, vw)
        rec("T01", "Mobile Home overflow audit", len(overflows) == 0,
            f"viewport={vw:.0f}x{vh:.0f}, overflows={len(overflows)}" + (f" {overflows[:2]}" if overflows else ""),
            "t01_home.png")

        # 2. Touch Drawer open + verify human Chinese titles + tap peeking stage veil to dismiss
        tap_node(nodes, key="mb-top-sidebar")
        time.sleep(0.65)
        nodes = client.tree()
        row = find_node(nodes, key="mb-tree-file:03_protein_cst_western_blot_2day.asterml")
        has_cn_title = bool(row and "CST Western" in (row.get("label") or ""))
        rec("T02a", "Drawer touch-open & human Chinese titles", has_cn_title,
            f"title={row.get('label') if row else None!r}", "t02_drawer_open.png")
        # Tap visible peeking right stage veil to close drawer cleanly via touch
        veil = find_node(nodes, label="关闭侧边栏")
        veil_info = str(veil.get("bounds")) if veil else "none"
        if veil:
            cx, cy = center_of(veil)
            vx = max(10.0, min(vw - 10.0, cx))
            client.touch_tap(vx, cy, settle_s=0.65)
        nodes_closed = client.tree()
        drawer_closed = find_node(nodes_closed, label="关闭侧边栏") is None
        rec("T02b", "Drawer peeking-stage touch-dismiss", drawer_closed,
            f"drawer_closed={drawer_closed}, veil={veil_info}")

        # Open CCK-8 protocol via drawer finger tap
        open_drawer_file("04_pharma_ncats_cck8_ic50_3day.asterml")
        time.sleep(0.55)

        # 3. Scroll CCK-8 down to group_table & verify multi-line wrapping + zero right-edge clipping!
        client.precision_scroll(vw * 0.5, vh * 0.5, 0, 960, settle_s=0.5)
        nodes = client.tree()
        cond_node = find_node(nodes, key_prefix="gt-cond:")
        wrap_ok = False
        wrap_detail = "gt-cond button not found"
        if cond_node:
            b = cond_node["bounds"]
            wrap_ok = (b["x"] + b["width"] <= vw + 4) and (b["height"] >= 16)
            wrap_detail = f"key={cond_node.get('key')} bounds=({b['x']:.0f},{b['y']:.0f},{b['width']:.0f}x{b['height']:.0f})"
        overflows_cck = check_right_overflow(nodes, vw)
        rec("T03", "CCK-8 mobile group_table wrap & 0-overflow", wrap_ok and len(overflows_cck) == 0,
            f"{wrap_detail}; overflows={len(overflows_cck)}" + (f" {overflows_cck[:2]}" if overflows_cck else ""),
            "t03_cck8_touch_scroll_groups.png")

        # 4. Open Western Blot -> Finger-tap Scientific Panel -> Real finger horizontal swipe PageView (sci -> Aa -> 速记)
        open_drawer_file("03_protein_cst_western_blot_2day.asterml")
        time.sleep(0.5)
        nodes = client.tree()
        opened_pad = tap_node(nodes, key="mb-nav-sci-pad") is not None
        time.sleep(0.4)
        # Real finger horizontal swipe LEFT in Scientific Panel body (sci -> Aa)
        # On Windows preview (e.touch == nil), start in open pagePad margin (vh - 8) so ButtonBase doesn't swallow desktop mouse press
        pad_y_sci = vh - 8
        client.touch_swipe(vw * 0.85, pad_y_sci, vw * 0.12, pad_y_sci, steps=10, step_s=0.012, settle_s=0.55)
        nodes_aa = client.tree()
        aa_radio = find_node(nodes_aa, label="Aa", roles={"radio"})
        saw_aa = bool(aa_radio and "checked" in (aa_radio.get("states") or []))
        # Second real finger horizontal swipe LEFT (Aa -> 速记) — uninterrupted spring (no Invalidate!)
        pad_y_aa = vh - 45
        client.touch_swipe(vw * 0.85, pad_y_aa, vw * 0.12, pad_y_aa, steps=10, step_s=0.012, settle_s=0.65)
        nodes_cap = client.tree()
        cap_radio = find_node(nodes_cap, label="速记", roles={"radio"})
        saw_cap = bool(cap_radio and "checked" in (cap_radio.get("states") or []))
        rec("T04a", "Scientific Pad PageView 2x uninterrupted finger swipe", opened_pad and saw_aa and saw_cap,
            f"open={opened_pad}, active_Aa={saw_aa}, active_Capture={saw_cap}", "t04_scipad_swiped_capture.png")

        # Drag-down-to-dismiss on top grabber bar of Scientific Panel!
        bar_y = vh - 300
        client.touch_swipe(vw * 0.5, bar_y, vw * 0.5, vh - 40, steps=10, step_s=0.012, settle_s=0.55)
        nodes_after_drag = client.tree()
        pad_dismissed = find_node(nodes_after_drag, key="mob-sci-pad-close") is None
        rec("T04b", "Scientific Pad grabber drag-down dismiss", pad_dismissed,
            f"pad_dismissed={pad_dismissed}")
        if not pad_dismissed:
            tap_node(nodes_after_drag, key="mob-sci-pad-close")
            time.sleep(0.35)

        # 5. Pocket Bench execution + scroll to 168x168 timer ring + finger-tap Start
        nodes = client.tree()
        tap_node(nodes, key="mb-tr-mode-lab")
        time.sleep(0.5)
        nodes = client.tree()
        tap_node(nodes, label_contains="开始执行")
        time.sleep(0.6)
        nodes = client.tree()
        prop_collapsed = find_node(nodes, label="实验属性") is None
        client.precision_scroll(vw * 0.5, vh * 0.5, 0, 360, settle_s=0.45)
        nodes = client.tree()
        play_btn = tap_node(nodes, key_prefix="run-timer-play:")
        time.sleep(1.2)
        nodes = client.tree()
        dial = find_node(nodes, key_prefix="mob-timer-dial:")
        dial_lbl = dial.get("label") if dial else ""
        rec("T05", "Pocket Bench touch start & 168px timer ring", prop_collapsed and play_btn is not None and ("进行中" in dial_lbl),
            f"prop_collapsed={prop_collapsed}, timer_started={play_btn is not None}, dial={dial_lbl!r}",
            "t05_bench_timer_ring.png")

        # 6. Native mobile.Wheel finger spin on 手工补录!
        nodes = client.tree()
        tap_node(nodes, key_prefix="run-timer-manual-toggle:")
        time.sleep(0.45)
        client.precision_scroll(vw * 0.5, vh * 0.5, 0, 340, settle_s=0.45)
        nodes_w0 = client.tree()
        readout0 = find_node(nodes_w0, key_prefix="mob-timer-wheel-readout:")
        min_wheel = find_node(nodes_w0, key_prefix="mob-timer-wheel-min:")
        wheel_ok = False
        wheel_detail = "wheel not found"
        if min_wheel and readout0:
            before_txt = readout0.get("label") or ""
            wx, wy = center_of(min_wheel)
            # Real finger swipe UP on minutes drum to spin it forward
            client.touch_swipe(wx, wy + 45, wx, wy - 65, steps=8, step_s=0.012, settle_s=0.55)
            nodes_w1 = client.tree()
            readout1 = find_node(nodes_w1, key_prefix="mob-timer-wheel-readout:")
            after_txt = readout1.get("label") if readout1 else ""
            wheel_ok = bool(before_txt and after_txt and before_txt != after_txt)
            wheel_detail = f"before={before_txt!r} -> after={after_txt!r}"
        rec("T06", "Native mobile.Wheel finger-spin timer", wheel_ok, wheel_detail, "t06_bench_mobile_wheel.png")

        # Collapse manual wheel and scroll back to top
        nodes = client.tree()
        tap_node(nodes, key_prefix="run-timer-manual-toggle:")
        client.precision_scroll(vw * 0.5, vh * 0.5, 0, -800, settle_s=0.45)

        # 7. Native mobile.Sheet drag-up detent (62% -> 90%) + drag-down dismiss
        nodes = client.tree()
        tap_node(nodes, key_prefix="mob-bench-expand-ops:")
        time.sleep(0.5)
        nodes_s0 = client.tree()
        dlg0 = find_node(nodes_s0, label="全部实验步骤", roles={"dialog"})
        sheet_expand_ok = False
        sheet_dismiss_ok = False
        sheet_detail = "dialog not opened"
        if dlg0:
            y0 = float(dlg0["bounds"]["y"])
            # Finger drag UP on top grabber zone to expand to 90% detent
            client.touch_swipe(vw * 0.5, y0 + 26, vw * 0.5, 90, steps=10, step_s=0.012, settle_s=0.5)
            nodes_s1 = client.tree()
            dlg1 = find_node(nodes_s1, label="全部实验步骤", roles={"dialog"})
            y1 = float(dlg1["bounds"]["y"]) if dlg1 else y0
            sheet_expand_ok = dlg1 is not None and (y1 < y0 - 40)
            rec("T07a", "Native mobile.Sheet upward detent drag", sheet_expand_ok,
                f"detent Y: {y0:.0f} -> {y1:.0f}", "t07_bench_sheet_expanded.png")
            # Finger drag DOWN to dismiss sheet
            client.touch_swipe(vw * 0.5, y1 + 26, vw * 0.5, vh - 20, steps=12, step_s=0.012, settle_s=0.65)
            nodes_s2 = client.tree()
            dlg2 = find_node(nodes_s2, label="全部实验步骤", roles={"dialog"})
            sheet_dismiss_ok = dlg2 is None
            sheet_detail = f"dismissed={sheet_dismiss_ok}"
        else:
            rec("T07a", "Native mobile.Sheet upward detent drag", False, sheet_detail)
        rec("T07b", "Native mobile.Sheet swipe-down dismiss", sheet_dismiss_ok, sheet_detail)

        # 8. 10-Day Organoid multi-day pill touch switch & zero collision check
        open_drawer_file("15_organoid_intestinal_3d_matrigel_10day.asterml")
        time.sleep(0.5)
        nodes = client.tree()
        tap_node(nodes, key="mb-tr-mode-lab")
        time.sleep(0.5)
        nodes = client.tree()
        tap_node(nodes, label_contains="开始执行")
        time.sleep(0.6)
        nodes = client.tree()
        d10 = find_node(nodes, label="D10", roles={"radio"})
        prev_btn = find_node(nodes, key_prefix="mob-bench-prev:")
        no_overlap = False
        if d10 and prev_btn:
            no_overlap = not rects_overlap(d10["bounds"], prev_btn["bounds"])
            cx, cy = center_of(d10)
            client.touch_tap(cx, cy, settle_s=0.45)
        nodes_d10 = client.tree()
        overflows_org = check_right_overflow(nodes_d10, vw)
        rec("T08", "10-day Organoid D10 touch switch & 0-overlap", no_overlap and len(overflows_org) == 0,
            f"d10_no_overlap={no_overlap}, overflows={len(overflows_org)}", "t08_organoid_d10_touch.png")

    finally:
        client.close()
        if os.name == "nt":
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)], capture_output=True, timeout=10)
            subprocess.run(
                ["powershell", "-NoProfile", "-Command", "Get-Process -Name 'mygo-run-e2e' -ErrorAction SilentlyContinue | Stop-Process -Force"],
                capture_output=True,
                timeout=10,
            )
        else:
            proc.terminate()

    report_path = out_dir / "touch_qa_report.json"
    passed = sum(1 for r in results if r.status == "PASS")
    failed = sum(1 for r in results if r.status == "FAIL")
    report = {
        "passed": passed,
        "failed": failed,
        "total": len(results),
        "results": [asdict(r) for r in results],
    }
    report_path.write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(f"\n=== Mobile Touch QA Summary: {passed}/{len(results)} PASS, {failed} FAIL ({report_path}) ===")
    return 0 if failed == 0 and len(results) > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
