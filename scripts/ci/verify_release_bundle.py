#!/usr/bin/env python3
"""Release Artifact Integrity Verifier for AsterLab five-platform builds.

Validates packaged release outputs BEFORE `publish-release` uploads to GitHub
Releases or Cloudflare R2:
  - Expected files exist and meet realistic minimum sizes.
  - SHA256SUMS / sums-<platform>.txt hashes match actual files on disk.
  - Archives extract cleanly and contain required binaries, manifests, and
    architecture headers (PE/MZ, ELF x86-64/AArch64, Mach-O universal/arm64,
    Android 64-bit native .so).
"""

from __future__ import annotations

import argparse
import hashlib
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile


def sha256_upper(path: pathlib.Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest().upper()


def verify_sums_file(sums_path: pathlib.Path, release_dir: pathlib.Path, required_names: list[str]) -> None:
    if not sums_path.is_file():
        raise AssertionError(f"missing checksum file: {sums_path}")
    text = sums_path.read_text(encoding="utf-8-sig", errors="strict")
    parsed: dict[str, str] = {}
    for raw in text.splitlines():
        line = raw.strip()
        if not line:
            continue
        m = re.match(r"^([0-9A-Fa-f]{64})\s+([^\s(]+)", line)
        if not m:
            raise AssertionError(f"unparseable checksum line in {sums_path.name}: {line!r}")
        parsed[m.group(2)] = m.group(1).upper()
    for name in required_names:
        if name not in parsed:
            raise AssertionError(f"{sums_path.name} missing entry for {name}")
        target = release_dir / name
        if not target.is_file():
            raise AssertionError(f"missing release asset referenced in {sums_path.name}: {target}")
        actual = sha256_upper(target)
        if actual != parsed[name]:
            raise AssertionError(
                f"SHA256 mismatch for {name}: expected {parsed[name]}, got {actual}"
            )


def assert_min_size(path: pathlib.Path, min_bytes: int) -> None:
    if not path.is_file():
        raise AssertionError(f"missing artifact: {path}")
    sz = path.stat().st_size
    if sz < min_bytes:
        raise AssertionError(f"artifact {path.name} suspiciously small: {sz} < {min_bytes} bytes")


def verify_windows(release_dir: pathlib.Path, version: str, require_nl_model: bool) -> None:
    setup = release_dir / f"AsterLab-MyGo-{version}-win-x64-setup.exe"
    zpath = release_dir / f"AsterLab-MyGo-{version}-win-x64.zip"
    info = release_dir / "BUILD_INFO.txt"
    sums = release_dir / "SHA256SUMS.txt"

    assert_min_size(setup, 1_000_000)
    assert_min_size(zpath, 1_000_000)
    assert_min_size(info, 20)
    with setup.open("rb") as f:
        if f.read(2) != b"MZ":
            raise AssertionError(f"{setup.name} does not start with PE/MZ header")

    with zipfile.ZipFile(zpath) as zf:
        names = [n.replace("\\", "/") for n in zf.namelist()]
        def has_suffix(suf: str) -> str | None:
            for n in names:
                if n.endswith("/" + suf) or n == suf:
                    return n
            return None

        for req in ("mygo-run.exe", "asterlab.exe", "BUILD_INFO.txt"):
            entry = has_suffix(req)
            if not entry:
                raise AssertionError(f"{zpath.name} missing required entry {req}")
            if req.endswith(".exe"):
                with zf.open(entry) as ef:
                    if ef.read(2) != b"MZ":
                        raise AssertionError(f"{zpath.name}:{entry} invalid PE header")

        if require_nl_model:
            for req in ("onnxruntime.dll", "models/nl-router/router.int8.onnx"):
                if not has_suffix(req):
                    raise AssertionError(f"{zpath.name} missing required NL model file {req}")

    verify_sums_file(sums, release_dir, [setup.name, zpath.name])
    print(f"verify_release_bundle PASS [windows]: {setup.name}, {zpath.name}")


def verify_elf_arch(data: bytes, expected_machine: int, label: str) -> None:
    if len(data) < 20 or data[:4] != b"\x7fELF":
        raise AssertionError(f"{label} is not a valid ELF binary")
    # Little-endian e_machine at bytes 18..20 (62 = x86_64, 183 = AArch64)
    machine = int.from_bytes(data[18:20], "little")
    if machine != expected_machine:
        raise AssertionError(f"{label} ELF e_machine={machine}, expected {expected_machine}")


def verify_linux(release_dir: pathlib.Path, version: str) -> None:
    tx64 = release_dir / f"AsterLab-MyGo-{version}-linux-x64.tar.gz"
    tarm = release_dir / f"AsterLab-MyGo-{version}-linux-arm64.tar.gz"
    deb = release_dir / f"AsterLab-MyGo-{version}-linux-amd64.deb"
    sums = release_dir / "sums-linux.txt"

    for p in (tx64, tarm, deb):
        assert_min_size(p, 1_000_000)

    for tarball, expected_machine in ((tx64, 62), (tarm, 183)):
        with tarfile.open(tarball, "r:gz") as tf:
            members = {m.name: m for m in tf.getmembers()}
            def find_suffix(suf: str):
                for name, m in members.items():
                    if name.endswith("/" + suf) or name == suf:
                        return m
                return None

            for req in ("mygo-run", "asterlab", "install.sh", "asterlab.desktop"):
                m = find_suffix(req)
                if m is None:
                    raise AssertionError(f"{tarball.name} missing {req}")
                if req in ("mygo-run", "asterlab"):
                    f = tf.extractfile(m)
                    assert f is not None
                    verify_elf_arch(f.read(64), expected_machine, f"{tarball.name}:{req}")

    if shutil.which("dpkg-deb"):
        out = subprocess.check_output(["dpkg-deb", "-c", str(deb)], text=True)
        for req in ("/opt/asterlab/mygo-run", "/opt/asterlab/asterlab", "/usr/share/applications/asterlab.desktop"):
            if req not in out:
                raise AssertionError(f"{deb.name} missing {req}")

    verify_sums_file(sums, release_dir, [tx64.name, tarm.name, deb.name])
    print(f"verify_release_bundle PASS [linux]: {tx64.name}, {tarm.name}, {deb.name}")


def verify_macos(release_dir: pathlib.Path, version: str) -> None:
    dmg = release_dir / f"AsterLab-MyGo-{version}-macOS-universal.dmg"
    zpath = release_dir / f"AsterLab-MyGo-{version}-macOS-universal.zip"
    sums = release_dir / "sums-macos.txt"

    assert_min_size(dmg, 1_000_000)
    assert_min_size(zpath, 1_000_000)

    with zipfile.ZipFile(zpath) as zf:
        names = set(zf.namelist())
        for req in (
            "AsterLab.app/Contents/Info.plist",
            "AsterLab.app/Contents/MacOS/mygo-run",
            "AsterLab.app/Contents/MacOS/asterlab",
        ):
            if req not in names:
                raise AssertionError(f"{zpath.name} missing {req}")
            if "/MacOS/" in req:
                with zf.open(req) as ef:
                    magic = ef.read(4)
                    # Mach-O Universal fat binary magic: CA FE BA BE / BE BA FE CA
                    if magic not in (b"\xca\xfe\xba\xbe", b"\xbe\xba\xfe\xca", b"\xca\xfe\xba\xbf", b"\xbf\xba\xfe\xca"):
                        raise AssertionError(f"{zpath.name}:{req} is not a Mach-O universal fat binary (magic={magic.hex()})")

    verify_sums_file(sums, release_dir, [dmg.name, zpath.name])
    print(f"verify_release_bundle PASS [macos]: {dmg.name}, {zpath.name}")


def verify_android(release_dir: pathlib.Path, version: str) -> None:
    apk = release_dir / f"AsterLab-MyGo-{version}-android-universal.apk"
    aab = release_dir / f"AsterLab-MyGo-{version}-android-universal.aab"
    sums = release_dir / "sums-android.txt"

    assert_min_size(apk, 1_000_000)
    assert_min_size(aab, 1_000_000)

    with zipfile.ZipFile(apk) as zf:
        names = zf.namelist()
        if "AndroidManifest.xml" not in names:
            raise AssertionError(f"{apk.name} missing AndroidManifest.xml")
        if not any(n.startswith("classes") and n.endswith(".dex") for n in names):
            raise AssertionError(f"{apk.name} missing classes*.dex")
        if not any(n.startswith("lib/arm64-v8a/") and n.endswith(".so") for n in names):
            raise AssertionError(f"{apk.name} missing 64-bit native library under lib/arm64-v8a/")

    with zipfile.ZipFile(aab) as zf:
        names = zf.namelist()
        if not any(n.startswith("base/lib/arm64-v8a/") and n.endswith(".so") for n in names):
            raise AssertionError(f"{aab.name} missing base/lib/arm64-v8a/*.so")

    verify_sums_file(sums, release_dir, [apk.name, aab.name])
    print(f"verify_release_bundle PASS [android]: {apk.name}, {aab.name}")


def verify_ios(release_dir: pathlib.Path, version: str) -> None:
    ipa = release_dir / f"AsterLab-MyGo-{version}-ios-arm64.ipa"
    sums = release_dir / "sums-ios.txt"

    assert_min_size(ipa, 1_000_000)
    with zipfile.ZipFile(ipa) as zf:
        names = zf.namelist()
        plist = [n for n in names if re.match(r"^Payload/[^/]+\.app/Info\.plist$", n)]
        if not plist:
            raise AssertionError(f"{ipa.name} missing Payload/*.app/Info.plist")
        app_prefix = plist[0].rsplit("Info.plist", 1)[0]
        bins = [n for n in names if n == app_prefix + "AsterLab"]
        if not bins:
            raise AssertionError(f"{ipa.name} missing {app_prefix}AsterLab binary")
        with zf.open(bins[0]) as bf:
            magic = bf.read(4)
            # 64-bit Mach-O little-endian: CF FA ED FE
            if magic not in (b"\xcf\xfa\xed\xfe", b"\xfe\xed\xfa\xcf"):
                raise AssertionError(f"{ipa.name}:{bins[0]} invalid 64-bit Mach-O header ({magic.hex()})")

    verify_sums_file(sums, release_dir, [ipa.name])
    print(f"verify_release_bundle PASS [ios]: {ipa.name}")


def main() -> int:
    ap = argparse.ArgumentParser(description="Verify AsterLab release bundles before publish.")
    ap.add_argument("--platform", required=True, choices=["windows", "linux", "macos", "android", "ios"])
    ap.add_argument("--release-dir", default="release")
    ap.add_argument("--version", required=True)
    ap.add_argument("--require-nl-model", action="store_true")
    args = ap.parse_args()

    release_dir = pathlib.Path(args.release_dir).resolve()
    try:
        if args.platform == "windows":
            verify_windows(release_dir, args.version, args.require_nl_model)
        elif args.platform == "linux":
            verify_linux(release_dir, args.version)
        elif args.platform == "macos":
            verify_macos(release_dir, args.version)
        elif args.platform == "android":
            verify_android(release_dir, args.version)
        elif args.platform == "ios":
            verify_ios(release_dir, args.version)
    except Exception as exc:
        print(f"verify_release_bundle FAIL [{args.platform}]: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
