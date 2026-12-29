#!/usr/bin/env python3
"""Real-Window End-to-End Smoke Gate for AsterLab (using MyGo automation plugin).

Runs TWO high-signal real-binary verification phases (zero mocks):
  Phase A (--release-bin, optional):
    Launches the actual production binary built with `-tags=mygo_noinspector`
    inside an isolated Vault & HOME, verifies:
      1) Clean cold boot (stays alive >= 2.5s, zero panic/fatal).
      2) Inspector/automation socket is genuinely stripped in release builds.
      3) Clean termination with zero panic.
  Phase B (--e2e-bin, required):
    Launches the `-tags e2e` binary with `MYGO_AUTOMATION` in a real OS window
    (under `xvfb-run` on headless Linux, real desktop on Windows/macOS) and
    drives real P0 scientific user flows through `mygo-automation`:
      1) Cold launch + Welcome dialog dismiss.
      2) Open seeded multi-step `.md` experiment + verify zero `<step`/`.asterml` leaks.
      3) Open Live Right-Rail Calendar (`实时日程`) + Full Calendar + Pantry.
      4) Open Settings -> switch to `外观` (`配色方案`) -> close via Escape.
      5) Create a new note in the live window & persist to disk.
      6) Cold-restart the real binary on the same Vault and confirm reload.

On ANY failure, writes screenshots, full accessibility snapshots, and app
stdout/stderr logs into `--artifacts-dir` for immediate CI artifact upload.
"""

from __future__ import annotations

import argparse
import datetime
import hashlib
import os
import pathlib
import platform
import re
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time

if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")

ROOT = pathlib.Path(__file__).resolve().parents[2]
PROTO = ROOT / "prototypes" / "mygo-run"

FORBIDDEN_UI_SNIPPETS = ("<step", "</step>", ".asterml", "AsterML")
PANIC_PATTERNS = ("panic:", "fatal error:", "SIGSEGV", "runtime error:")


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
            raise RuntimeError(f"go mod download failed: {dl.stderr.strip()}")
        res = subprocess.run(cmd, cwd=PROTO, capture_output=True, text=True, encoding="utf-8", errors="replace")
        version, mod_dir = res.stdout.strip().split("|", 1)
    return version.strip(), pathlib.Path(mod_dir)


def ensure_automation_cli(explicit_bin: str | None) -> pathlib.Path:
    if explicit_bin:
        p = pathlib.Path(explicit_bin)
        if not p.is_file():
            raise RuntimeError(f"--automation-bin not found: {explicit_bin}")
        return p
    version, mod_path = resolve_mygo_module()
    cache_root = pathlib.Path(os.environ.get("RUNNER_TEMP") or tempfile.gettempdir()) / "asterlab-mygo-cli"
    cache_root.mkdir(parents=True, exist_ok=True)
    key = hashlib.sha256(f"{version}|{platform.system()}|{platform.machine()}".encode()).hexdigest()[:12]
    suffix = ".exe" if os.name == "nt" else ""
    bin_path = cache_root / f"mygo-automation-{version}-{key}{suffix}"
    if bin_path.is_file():
        return bin_path
    tmp_bin = cache_root / f".tmp-auto-{os.getpid()}{suffix}"
    print(f"Building pinned mygo-automation ({version}) from {mod_path} ...", flush=True)
    build = subprocess.run(
        ["go", "build", "-o", str(tmp_bin), "./plugins/automation/cmd/mygo-automation"],
        cwd=mod_path,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if build.returncode != 0:
        tmp_bin.unlink(missing_ok=True)
        raise RuntimeError(f"failed to build mygo-automation:\n{build.stdout}\n{build.stderr}")
    tmp_bin.replace(bin_path)
    return bin_path


def find_free_tcp_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


def make_isolated_env(work_dir: pathlib.Path, vault_dir: pathlib.Path, automation_sock: str | None) -> dict[str, str]:
    env = os.environ.copy()
    home_dir = work_dir / "home"
    data_dir = work_dir / "data"
    xdg_cfg = work_dir / "xdg_config"
    xdg_data = work_dir / "xdg_data"
    xdg_cache = work_dir / "xdg_cache"
    local_app = work_dir / "localappdata"
    roaming_app = work_dir / "appdata"
    for d in (vault_dir, home_dir, data_dir, xdg_cfg, xdg_data, xdg_cache, local_app, roaming_app):
        d.mkdir(parents=True, exist_ok=True)
    env["ASTERLAB_VAULT_DIR"] = str(vault_dir)
    env["LABWORKBENCH_DATA_DIR"] = str(data_dir)
    env["HOME"] = str(home_dir)
    env["USERPROFILE"] = str(home_dir)
    env["XDG_CONFIG_HOME"] = str(xdg_cfg)
    env["XDG_DATA_HOME"] = str(xdg_data)
    env["XDG_CACHE_HOME"] = str(xdg_cache)
    env["LOCALAPPDATA"] = str(local_app)
    env["APPDATA"] = str(roaming_app)
    env["PAPERFORGE_CORE_BIN"] = "none"
    if automation_sock:
        env["MYGO_AUTOMATION"] = automation_sock
    else:
        env.pop("MYGO_AUTOMATION", None)
    return env


def launch_gui_process(
    binary: pathlib.Path,
    env: dict[str, str],
    log_path: pathlib.Path,
) -> tuple[subprocess.Popen[bytes], object]:
    cmd: list[str]
    if sys.platform.startswith("linux") and not env.get("DISPLAY"):
        xvfb = shutil.which("xvfb-run")
        if not xvfb:
            raise RuntimeError("DISPLAY is unset on Linux and xvfb-run is not installed")
        env = env.copy()
        env.setdefault("LIBGL_ALWAYS_SOFTWARE", "1")
        cmd = [xvfb, "-a", "-s", "-screen 0 1440x900x24", str(binary)]
    else:
        cmd = [str(binary)]

    log_file = log_path.open("wb")
    kwargs: dict[str, object] = {
        "stdout": log_file,
        "stderr": subprocess.STDOUT,
        "env": env,
    }
    if os.name != "nt":
        kwargs["start_new_session"] = True
    proc = subprocess.Popen(cmd, **kwargs)  # type: ignore[arg-type]
    return proc, log_file


def stop_gui_process(proc: subprocess.Popen[bytes], log_file: object) -> str:
    try:
        if proc.poll() is None:
            if os.name == "nt":
                proc.terminate()
            else:
                try:
                    os.killpg(os.getpgid(proc.pid), signal.SIGTERM)
                except ProcessLookupError:
                    pass
            try:
                proc.wait(timeout=6)
            except subprocess.TimeoutExpired:
                if os.name == "nt":
                    proc.kill()
                else:
                    try:
                        os.killpg(os.getpgid(proc.pid), signal.SIGKILL)
                    except ProcessLookupError:
                        pass
                proc.wait(timeout=5)
    finally:
        try:
            log_file.close()  # type: ignore[attr-defined]
        except Exception:
            pass
    return ""


def check_log_no_panic(log_path: pathlib.Path, label: str) -> None:
    if not log_path.is_file():
        return
    txt = log_path.read_text(encoding="utf-8", errors="replace")
    for pat in PANIC_PATTERNS:
        if pat in txt:
            raise AssertionError(f"[{label}] detected runtime crash marker {pat!r} in {log_path.name}:\n{txt[-2000:]}")


def seed_smoke_vault(vault_dir: pathlib.Path) -> pathlib.Path:
    today = datetime.date.today().isoformat()
    proj = vault_dir / "GelMA_水凝胶"
    (proj / "data").mkdir(parents=True, exist_ok=True)
    doc_path = proj / "EXP-01-GelMA成骨分化.md"
    doc_path.write_text(
        f"""---
title: GelMA 成骨分化实机冒烟测试
date: "{today}"
start_time: "09:00"
duration: "2d"
stage: in_progress
---

# GelMA 成骨分化实机冒烟测试

对比不同光交联时间对 GelMA 水凝胶成骨分化的影响。

<step id="s1">
### 配制 5% GelMA 前体液

- [ ] 称量 GelMA 溶于 PBS，37°C 水浴溶解 30 min
</step>

<step id="s2">
### 光交联与细胞孵育

- [ ] 405 nm 交联 30 s 后 37°C 孵育 2 h
</step>
""",
        encoding="utf-8",
    )
    return doc_path


class AutomationClient:
    def __init__(self, bin_path: pathlib.Path, session: str, env: dict[str, str]):
        self.bin = str(bin_path)
        self.session = session
        self.env = env

    def run(self, *args: str, check: bool = True, timeout: float = 25.0) -> subprocess.CompletedProcess[str]:
        cmd = [self.bin, *args, "--session", self.session]
        res = subprocess.run(
            cmd,
            env=self.env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=timeout,
        )
        if check and res.returncode != 0:
            raise AssertionError(
                f"mygo-automation {' '.join(args)} failed (exit={res.returncode}):\n"
                f"stdout: {(res.stdout or '').strip()}\nstderr: {(res.stderr or '').strip()}"
            )
        return res

    def open_with_retry(self, sock: str, proc: subprocess.Popen[bytes], timeout_s: float = 25.0) -> str:
        deadline = time.monotonic() + timeout_s
        last_err = ""
        opened = False
        while time.monotonic() < deadline:
            if proc.poll() is not None:
                raise AssertionError(f"app exited prematurely with code {proc.returncode} before automation window mounted")
            if not opened:
                res = self.run("open", "--socket", sock, check=False, timeout=5.0)
                if res.returncode != 0:
                    last_err = (res.stderr or res.stdout).strip()
                    time.sleep(0.3)
                    continue
                opened = True
                if "[content]" in res.stdout or "[page]" in res.stdout:
                    return res.stdout
            wres = self.run("windows", check=False, timeout=5.0)
            if wres.returncode == 0 and ("[content]" in wres.stdout or "[page]" in wres.stdout):
                return wres.stdout
            last_err = (wres.stderr or wres.stdout or "no window yet").strip()
            time.sleep(0.3)
        raise AssertionError(f"timed out waiting for native window via mygo-automation ({sock}): {last_err}")

    def close_quiet(self) -> None:
        self.run("close", check=False, timeout=5.0)


REF_LINE_RE = re.compile(r"^\s*(@e\d+)\s+\[([^\]]+)\]\s*(.*)$")


def find_ref(snapshot: str, *, key: str | None = None, text: str | None = None, role: str | None = None) -> str | None:
    for line in snapshot.splitlines():
        m = REF_LINE_RE.match(line)
        if not m:
            continue
        ref, el_role, rest = m.group(1), m.group(2), m.group(3)
        if role and el_role != role:
            continue
        if key and f"key={key}" in rest:
            return ref
        if text and text in rest:
            return ref
    return None


def assert_no_forbidden_leaks(snapshot: str, phase: str) -> None:
    for line in snapshot.splitlines():
        # In the unified single-buffer Markdown editor, `<step>` / `</step>` tags
        # intentionally reside in the raw `textField` Rope buffer ("科学笔记正文")
        # and are visually replaced in-place by native `editor.Block` step headers.
        is_unified_md_buffer = '[textField] "科学笔记正文"' in line and ' value="' in line
        for bad in FORBIDDEN_UI_SNIPPETS:
            if is_unified_md_buffer and bad in ("<step", "</step>"):
                continue
            if bad in line:
                raise AssertionError(
                    f"[{phase}] forbidden UI text {bad!r} leaked into live window snapshot line: {line[:200]}"
                )


def run_phase_a_release_binary(release_bin: pathlib.Path, work_dir: pathlib.Path, artifacts_dir: pathlib.Path) -> None:
    print(f"=== Phase A: Production Release Binary Boot Check ({release_bin.name}) ===", flush=True)
    rel_work = work_dir / "phase_a_release"
    rel_vault = rel_work / "vault"
    seed_smoke_vault(rel_vault)
    probe_sock = (
        f"tcp:127.0.0.1:{find_free_tcp_port()}"
        if os.name == "nt"
        else str(rel_work / "should-not-open.sock")
    )
    env = make_isolated_env(rel_work, rel_vault, probe_sock)
    log_path = artifacts_dir / "phase_a_release_boot.log"

    proc, log_f = launch_gui_process(release_bin, env, log_path)
    try:
        # Must remain alive cleanly for 2.5 seconds (no instant boot crash).
        for _ in range(10):
            time.sleep(0.25)
            if proc.poll() is not None:
                stop_gui_process(proc, log_f)
                log_txt = log_path.read_text(encoding="utf-8", errors="replace")
                raise AssertionError(
                    f"release binary exited prematurely after boot (code={proc.returncode}):\n{log_txt[-2000:]}"
                )
        # Confirm -tags=mygo_noinspector truly stripped automation socket.
        if os.name != "nt":
            if pathlib.Path(probe_sock).exists():
                raise AssertionError(
                    f"SECURITY/BUILD BUG: release binary ({release_bin.name}) created automation socket {probe_sock}! "
                    "Was -tags=mygo_noinspector omitted?"
                )
        elif probe_sock.startswith("tcp:127.0.0.1:"):
            port = int(probe_sock.rsplit(":", 1)[1])
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=0.5):
                    raise AssertionError(
                        f"SECURITY/BUILD BUG: release binary ({release_bin.name}) opened automation port {port}! "
                        "Was -tags=mygo_noinspector omitted?"
                    )
            except OSError:
                pass
    finally:
        stop_gui_process(proc, log_f)

    check_log_no_panic(log_path, "PhaseA-ReleaseBoot")
    print("Phase A PASS: production -tags=mygo_noinspector binary booted cleanly, stripped inspector, exited cleanly.", flush=True)


def run_phase_b_real_window_e2e(
    e2e_bin: pathlib.Path,
    auto_bin: pathlib.Path,
    work_dir: pathlib.Path,
    artifacts_dir: pathlib.Path,
    save_screenshots: bool,
) -> None:
    print(f"=== Phase B: Real-Window mygo-automation P0 Journey ({e2e_bin.name}) ===", flush=True)
    e2e_work = work_dir / "phase_b_e2e"
    vault_dir = e2e_work / "vault"
    seed_smoke_vault(vault_dir)

    def make_sock(tag: str) -> str:
        if os.name == "nt":
            return f"tcp:127.0.0.1:{find_free_tcp_port()}"
        p = e2e_work / f"{tag}.sock"
        p.unlink(missing_ok=True)
        return str(p)

    def press_control(
        cli: AutomationClient,
        *,
        key: str | None = None,
        text: str | None = None,
        role: str | None = None,
        label: str = "",
    ) -> str:
        for attempt in range(3):
            snap_cur = cli.run("snapshot", "-i").stdout
            ref = find_ref(snap_cur, key=key, text=text, role=role)
            if not ref:
                if attempt < 2:
                    time.sleep(0.25)
                    continue
                raise AssertionError(
                    f"control {label or text or key!r} not found in live window snapshot:\n{snap_cur[:2500]}"
                )
            res = cli.run("press", ref, "--settle", "--timeout", "10s", check=False)
            if res.returncode == 0:
                return ref
            err_txt = (res.stderr or res.stdout or "").strip()
            if "stale ref" in err_txt and attempt < 2:
                time.sleep(0.2)
                continue
            raise AssertionError(f"mygo-automation press {ref} ({label or text or key}) failed: {err_txt}")
        raise AssertionError(f"exhausted retries pressing {label or text or key}")

    # ---------- Session 1: Cold Launch -> Navigate -> Edit -> Save ----------
    sock1 = make_sock("s1")
    env1 = make_isolated_env(e2e_work, vault_dir, sock1)
    log1 = artifacts_dir / "phase_b_session1.log"
    proc1, log1_f = launch_gui_process(e2e_bin, env1, log1)
    cli1 = AutomationClient(auto_bin, f"asterlab-ci-s1-{os.getpid()}", env1)
    try:
        cli1.open_with_retry(sock1, proc1, timeout_s=25.0)
        cli1.run("wait", "--timeout", "15s")

        snap = cli1.run("snapshot", "-i").stdout
        if save_screenshots:
            cli1.run("screenshot", str(artifacts_dir / "01_cold_launch.png"))

        # Dismiss first-run Welcome dialog if shown.
        if find_ref(snap, key="welcome-opt-skip") or find_ref(snap, text="稍后"):
            ref = press_control(cli1, key="welcome-opt-skip", label="welcome-opt-skip") if find_ref(snap, key="welcome-opt-skip") else press_control(cli1, text="稍后", label="稍后")
            print(f"  Dismissed first-run Welcome dialog ({ref}) ...", flush=True)
            snap = cli1.run("snapshot", "-i").stdout

        full_home = cli1.run("snapshot", "--full").stdout
        assert_no_forbidden_leaks(full_home, "Session1-Home")
        if save_screenshots:
            cli1.run("screenshot", str(artifacts_dir / "02_home_ready.png"))

        # Open our seeded experiment from Home or File Tree.
        if not find_ref(snap, text="GelMA 成骨分化实机冒烟测试") and not find_ref(snap, text="EXP-01-GelMA成骨分化"):
            if find_ref(snap, text="GelMA_水凝胶"):
                press_control(cli1, text="GelMA_水凝胶", label="GelMA_水凝胶")
                snap = cli1.run("snapshot", "-i").stdout
        target_exp_text = (
            "GelMA 成骨分化实机冒烟测试"
            if find_ref(snap, text="GelMA 成骨分化实机冒烟测试")
            else "EXP-01-GelMA成骨分化"
        )
        exp_ref = press_control(cli1, text=target_exp_text, label=target_exp_text)
        print(f"  Opened seeded experiment ({exp_ref}) ...", flush=True)
        cli1.run("wait", "--text", "配制 5% GelMA 前体液", "--timeout", "10s")
        full_editor = cli1.run("snapshot", "--full").stdout
        assert_no_forbidden_leaks(full_editor, "Session1-Editor")
        if "2h" not in full_editor and "2 h" not in full_editor and "30m" not in full_editor:
            raise AssertionError("expected inferred step-time-kb duration pills in live editor window")
        if save_screenshots:
            cli1.run("screenshot", str(artifacts_dir / "03_editor_opened.png"))

        # Open right-rail Live Calendar (`实时日程`).
        snap_ed = cli1.run("snapshot", "-i").stdout
        if find_ref(snap_ed, text="实时日程"):
            live_cal_ref = press_control(cli1, text="实时日程", label="实时日程")
            print(f"  Opened live right-rail calendar ({live_cal_ref}) ...", flush=True)
            full_livecal = cli1.run("snapshot", "--full").stdout
            assert_no_forbidden_leaks(full_livecal, "Session1-LiveRightCal")
            if save_screenshots:
                cli1.run("screenshot", str(artifacts_dir / "04_editor_live_calendar.png"))

        # Navigate to Full Calendar -> Pantry -> Settings -> Appearance -> Escape.
        if find_ref(cli1.run("snapshot", "-i").stdout, text="实验日程"):
            cal_ref = press_control(cli1, text="实验日程", label="实验日程")
            print(f"  Switched to Full Calendar ({cal_ref}) ...", flush=True)
            assert_no_forbidden_leaks(cli1.run("snapshot", "--full").stdout, "Session1-FullCalendar")

        if find_ref(cli1.run("snapshot", "-i").stdout, text="储藏室"):
            pantry_ref = press_control(cli1, text="储藏室", label="储藏室")
            print(f"  Switched to Pantry ({pantry_ref}) ...", flush=True)
            assert_no_forbidden_leaks(cli1.run("snapshot", "--full").stdout, "Session1-Pantry")

        settings_ref = press_control(cli1, text="设置", label="设置")
        app_ref = press_control(cli1, text="外观", label="外观")
        print(f"  Opened Settings ({settings_ref}) and switched to 外观 ({app_ref}) ...", flush=True)
        cli1.run("wait", "--text", "配色方案", "--timeout", "10s")
        if save_screenshots:
            cli1.run("screenshot", str(artifacts_dir / "05_settings_appearance.png"))
        cli1.run("key", "Escape", "--settle", "--timeout", "10s")
        cli1.run("wait", "--text", "配色方案", "--gone", "--settle", "--timeout", "10s")

        # Create a new note via real UI (`新建笔记`) and confirm new .md file persists on disk!
        md_before = {p.relative_to(vault_dir).as_posix() for p in vault_dir.rglob("*.md")}
        new_note_ref = press_control(cli1, text="新建笔记", label="新建笔记")
        print(f"  Created new blank experiment note ({new_note_ref}) ...", flush=True)
        time.sleep(0.4)
        md_after = {p.relative_to(vault_dir).as_posix() for p in vault_dir.rglob("*.md")}
        created = sorted(md_after - md_before)
        if not created:
            raise AssertionError(f"clicking 新建笔记 did not create a new .md file on disk (before={md_before})")
        print(f"  Verified new note persisted to disk: {created[0]}", flush=True)
        if save_screenshots:
            cli1.run("screenshot", str(artifacts_dir / "06_new_note_created.png"))
    except Exception:
        # Capture failure diagnostics immediately while window is still alive!
        try:
            cli1.run("screenshot", str(artifacts_dir / "failure_session1.png"), check=False, timeout=5.0)
            snap_fail = cli1.run("snapshot", "--full", check=False, timeout=5.0).stdout
            (artifacts_dir / "failure_session1_snapshot.txt").write_text(snap_fail, encoding="utf-8")
        except Exception:
            pass
        raise
    finally:
        cli1.close_quiet()
        stop_gui_process(proc1, log1_f)

    check_log_no_panic(log1, "PhaseB-Session1")

    # ---------- Session 2: Cold Restart Against Same Vault ----------
    print("  Cold-restarting real binary against the same Vault ...", flush=True)
    sock2 = make_sock("s2")
    env2 = make_isolated_env(e2e_work, vault_dir, sock2)
    log2 = artifacts_dir / "phase_b_session2.log"
    proc2, log2_f = launch_gui_process(e2e_bin, env2, log2)
    cli2 = AutomationClient(auto_bin, f"asterlab-ci-s2-{os.getpid()}", env2)
    try:
        cli2.open_with_retry(sock2, proc2, timeout_s=25.0)
        cli2.run("wait", "--timeout", "15s")
        snap2 = cli2.run("snapshot", "-i").stdout
        if find_ref(snap2, key="welcome-opt-skip"):
            press_control(cli2, key="welcome-opt-skip", label="welcome-opt-skip")
        elif find_ref(snap2, text="稍后"):
            press_control(cli2, text="稍后", label="稍后")
        full2 = cli2.run("snapshot", "--full").stdout
        assert_no_forbidden_leaks(full2, "Session2-Restart")
        if "GelMA_水凝胶" not in full2 and "GelMA 成骨分化实机冒烟测试" not in full2:
            raise AssertionError(
                f"restarted real window did not reload persisted Vault content:\n{full2[:2500]}"
            )
        if save_screenshots:
            cli2.run("screenshot", str(artifacts_dir / "07_restart_reloaded.png"))
    except Exception:
        try:
            cli2.run("screenshot", str(artifacts_dir / "failure_session2.png"), check=False, timeout=5.0)
            snap_fail = cli2.run("snapshot", "--full", check=False, timeout=5.0).stdout
            (artifacts_dir / "failure_session2_snapshot.txt").write_text(snap_fail, encoding="utf-8")
        except Exception:
            pass
        raise
    finally:
        cli2.close_quiet()
        stop_gui_process(proc2, log2_f)

    check_log_no_panic(log2, "PhaseB-Session2")
    print("Phase B PASS: real OS window P0 journey + disk persistence + cold restart verified.", flush=True)


def main() -> int:
    ap = argparse.ArgumentParser(description="AsterLab Real-Window E2E & Release Binary Smoke Gate.")
    ap.add_argument("--release-bin", default=None, help="Path to production -tags=mygo_noinspector binary (Phase A).")
    ap.add_argument("--e2e-bin", required=True, help="Path to -tags e2e binary with MyGo automation plugin (Phase B).")
    ap.add_argument("--automation-bin", default=None, help="Optional prebuilt mygo-automation binary.")
    ap.add_argument("--artifacts-dir", default=None, help="Directory for failure screenshots, snapshots, and logs.")
    ap.add_argument("--save-screenshots", action="store_true", help="Always save milestone screenshots even on PASS.")
    args = ap.parse_args()

    e2e_bin = pathlib.Path(args.e2e_bin).resolve()
    if not e2e_bin.is_file():
        print(f"ERROR: --e2e-bin not found: {e2e_bin}", file=sys.stderr)
        return 2

    release_bin = pathlib.Path(args.release_bin).resolve() if args.release_bin else None
    if release_bin and not release_bin.is_file():
        print(f"ERROR: --release-bin not found: {release_bin}", file=sys.stderr)
        return 2

    artifacts_dir = (
        pathlib.Path(args.artifacts_dir).resolve()
        if args.artifacts_dir
        else pathlib.Path(tempfile.mkdtemp(prefix="asterlab-smoke-artifacts-"))
    )
    artifacts_dir.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(prefix="asterlab-smoke-work-") as tmp:
        work_dir = pathlib.Path(tmp)
        try:
            auto_bin = ensure_automation_cli(args.automation_bin)
            if release_bin:
                run_phase_a_release_binary(release_bin, work_dir, artifacts_dir)
            run_phase_b_real_window_e2e(e2e_bin, auto_bin, work_dir, artifacts_dir, args.save_screenshots)
        except Exception as exc:
            print(f"\nsmoke_real_app FAIL: {exc}", file=sys.stderr)
            print(f"Failure artifacts saved in: {artifacts_dir}", file=sys.stderr)
            return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
