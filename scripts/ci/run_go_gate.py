#!/usr/bin/env python3
"""Unified cross-platform Go build, test & MYGO_CHECK_DAMAGE CI gate for AsterLab.

Used identically by `.github/workflows/linux-tests.yml`,
`.github/workflows/windows-build.yml`, `.github/workflows/release.yml`, and local runs
so skip lists and damage-check gates never drift across platforms.
"""

from __future__ import annotations

import argparse
import os
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
PROTO = ROOT / "prototypes" / "mygo-run"

# Single authoritative list of retired legacy pre-v2 / Rust-FFI root tests that
# still live alongside shared test helpers (e.g., renderVisualPNGSteps,
# settleIPhoneFrames). Never copy-paste this list into workflow YAML files.
LEGACY_ROOT_SKIPS = (
    "TestDesignHierarchyWithoutRunFixture",
    "TestDesignHierarchyUsesNativeCore",
    "TestNativeWorkflowTreeDesignAndRunContract",
    "TestNativeWorkflowTreeHiddenModeRejectsMismatch",
    "TestInspectTreeRejectsRunDesignMismatch",
    "TestInspectTreeRunUsesFrozenRevisionNotLatest",
    "TestInspectTreeRejectsWrongRevisionForRun",
    "TestInspectTreeRunUsesFrozenRevision",
    "TestClose04RecordFetchDecodesRNAFixture",
    "TestClose04LegacyDeriveEvidenceAndAsterDocRefusal",
    "TestPathBoundRunTreeProjection",
    "TestPathBoundRunWorkspaceUsesNativeCore",
    "TestFSM_AllSurfacesDialogsAndVaultSwitch",
    "TestFSM_StatefulActionSequenceFuzzer",
    "TestQA1_ChaosFS_CorruptTruncatedFilesNeverPanicOrLoseData",
    "TestScenario_AllFourModernSOPWorkflowsEndToEnd",
    "TestV2WorkbenchVisualGate",
    "TestM123MobileToolbarActionDispatchAndCameraPhoto",
    "TestM3_MobileAndHighDPIVisualMatrix",
    "TestIPhonePantryTopClearanceAndAddReagent402x874",
    "TestIPhoneDrawerSwipeOpenCloseAndRightPanelNoOverlap402x874",
    "TestIPhoneUIGalleryMobileSection402x874",
    "TestVisualArchiveSettingsMobileAndContextMenus",
    "TestSciGraphDirectionA5DisciplineProtocolSuite",
    "TestSciGraphDirectionAVisualEvidence",
    "TestUnifiedLivePreviewLabModeAndInlineRelations",
    "TestAsterDesignPageRendersThreeTabWorkbench",
    "TestBrokenAsterMLSwitchesToSourceTabForRepair",
    "TestFSM_CorruptWorkspaceRecoveryAndMultiDocOpening",
    "TestM123UserGuideSeedSOP",
    "TestIPhoneMobileSheetsWidthAndLabels402x874",
    "TestMobileNativeGesturesScrimAndFootnoteUX402x874",
    "TestMobileTouchPocketBenchWheelAndSheetDismiss402x874",
    "TestMobileTouchGroupTableWrapAndTapToEdit402x874",
    "TestStandalonePantrySingleClickOpensDetailAndBoxDialogs",
    "TestSEPUnassistedAuthoring_InteractiveDensityAndOperateRoundTrip",
    "TestP05MobileRunDeviationPersistenceAndFeedback",
    "TestFloatingToolbarSlashSingleEscAndInlineEmbedTyping",
    "TestRealAltHoverSweepAndNonOcclusion",
    "TestWave1_Step3_FullRunLifecycleUIOnlyE2E",
    "TestWave2_QuantitativeAssay_LLMOffE2E",
    "TestWave6_BlankComponentInsertion_NoFakeDataE2E",
)

# High-signal interactive UI suites run with MYGO_CHECK_DAMAGE=1 so MyGo
# verifies incremental damage-rect repaint parity & GPU command replay on every frame.
DAMAGE_GATE_REGEX = "^(TestCI_|TestUXPolish_|TestPhase2_)"


def run_step(title: str, cmd: list[str], *, cwd: pathlib.Path, env: dict[str, str] | None = None) -> None:
    print(f"\n=== {title} ===", flush=True)
    print(f"$ {' '.join(cmd)}", flush=True)
    res = subprocess.run(cmd, cwd=cwd, env=env)
    if res.returncode != 0:
        raise SystemExit(res.returncode)


def main() -> int:
    ap = argparse.ArgumentParser(description="Run unified AsterLab Go build, test, and MYGO_CHECK_DAMAGE gate.")
    ap.add_argument(
        "--failure-dir",
        default=os.environ.get("ASTERLAB_CI_FAILURE_DIR", ""),
        help="Directory to dump failure PNG screenshots and element-tree text dumps.",
    )
    ap.add_argument(
        "--skip-build",
        action="store_true",
        help="Skip `go build ./...` (useful when caller already built binaries).",
    )
    ap.add_argument(
        "--damage-only",
        action="store_true",
        help="Run only the MYGO_CHECK_DAMAGE=1 UI invariant gate.",
    )
    args = ap.parse_args()

    base_env = os.environ.copy()
    base_env["PAPERFORGE_CORE_BIN"] = "none"
    if args.failure_dir:
        pathlib.Path(args.failure_dir).mkdir(parents=True, exist_ok=True)
        base_env["ASTERLAB_CI_FAILURE_DIR"] = str(pathlib.Path(args.failure_dir).resolve())

    if not args.damage_only:
        run_step("go vet ./...", ["go", "vet", "./..."], cwd=PROTO, env=base_env)
        if not args.skip_build:
            run_step("go build ./...", ["go", "build", "./..."], cwd=PROTO, env=base_env)

        pkg_cmd = ["go", "test", "-count=1"]
        if os.name == "nt":
            # TestRootsResolveAndRejectTraversal compares EvalSymlinks against raw t.TempDir()
            # (8.3 short-path mismatch on windows-2022 hosted runner; covered by linux-tests).
            pkg_cmd.extend(["-skip", "^TestRootsResolveAndRejectTraversal$"])
        pkg_cmd.extend(["./internal/...", "./cmd/...", "./e2e"])
        run_step("Go package tests (internal / cmd / e2e)", pkg_cmd, cwd=PROTO, env=base_env)

        skip_regex = "^(" + "|".join(LEGACY_ROOT_SKIPS) + ")$"
        run_step(
            "Go root integration tests",
            ["go", "test", "-count=1", "-skip", skip_regex, "."],
            cwd=PROTO,
            env=base_env,
        )

    damage_env = base_env.copy()
    damage_env["MYGO_CHECK_DAMAGE"] = "1"
    run_step(
        "MYGO_CHECK_DAMAGE=1 UI invariant & anti-flicker gate",
        ["go", "test", "-v", "-count=1", "-run", DAMAGE_GATE_REGEX, "."],
        cwd=PROTO,
        env=damage_env,
    )
    print("\nrun_go_gate PASS", flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
