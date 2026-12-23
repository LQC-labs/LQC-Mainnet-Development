#!/usr/bin/env python3
"""Offline Testnet handoff checks and reproducible Core build preparation.

This tool verifies source/config inputs and may build two TEST binaries. It
never starts a node, opens a listener, writes a data directory, or changes the
network policy. Build outputs and isolated Go caches live in temporary dirs.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path, PurePosixPath

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lqc-infra-evidence"))
sys.path.insert(0, str(HERE))
from preflight import run_preflight  # noqa: E402
from strict_json import loads as strict_json_loads  # noqa: E402
from unified_runner import validate_genesis_binding  # noqa: E402
from verify_bundle import verify_bundle  # noqa: E402

SCHEMA = "LQC-TESTNET-HANDOFF-READINESS-V1"
MAX_FILE = 2 * 1024 * 1024
GO_VERSION = "go1.25.9"
NODE_VERSION = "v22.16.0"


def _read_regular(path: Path, limit: int = MAX_FILE) -> bytes:
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    try:
        info = os.fstat(fd)
        if not __import__("stat").S_ISREG(info.st_mode) or info.st_size > limit:
            raise ValueError(f"{path}: expected regular file no larger than {limit} bytes")
        data = bytearray()
        while len(data) <= limit:
            chunk = os.read(fd, min(65536, limit + 1 - len(data)))
            if not chunk:
                break
            data.extend(chunk)
        if len(data) > limit:
            raise ValueError(f"{path}: input exceeds {limit} bytes")
        return bytes(data)
    finally:
        os.close(fd)


def _read_beneath(root: Path, relative: PurePosixPath, limit: int) -> bytes:
    if relative.is_absolute() or not relative.parts or any(part in ("", ".", "..") for part in relative.parts):
        raise ValueError("unsafe relative path")
    directory_fd = os.open(root, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0))
    try:
        for component in relative.parts[:-1]:
            next_fd = os.open(component, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0), dir_fd=directory_fd)
            os.close(directory_fd)
            directory_fd = next_fd
        fd = os.open(relative.parts[-1], os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0), dir_fd=directory_fd)
        try:
            info = os.fstat(fd)
            if not __import__("stat").S_ISREG(info.st_mode) or info.st_size > limit:
                raise ValueError("source path is not a regular file within size limit")
            data = bytearray()
            while len(data) <= limit:
                chunk = os.read(fd, min(65536, limit + 1 - len(data)))
                if not chunk:
                    break
                data.extend(chunk)
            if len(data) > limit:
                raise ValueError("source path exceeds size limit")
            return bytes(data)
        finally:
            os.close(fd)
    finally:
        os.close(directory_fd)


def verify_source_manifest(root: Path, manifest_path: Path) -> dict:
    """Verify a sha256sum-style manifest without following source symlinks."""
    raw = _read_regular(manifest_path, 4 * 1024 * 1024)
    checked = 0
    seen: set[str] = set()
    errors: list[str] = []
    for line_no, line in enumerate(raw.decode("utf-8").splitlines(), 1):
        match = re.fullmatch(r"([0-9a-f]{64})  (.+)", line)
        if not match:
            errors.append(f"line {line_no}: malformed checksum row")
            continue
        expected, name = match.groups()
        relative = PurePosixPath(name.removeprefix("./"))
        if relative.is_absolute() or not relative.parts or any(p in ("", ".", "..") for p in relative.parts) or name in seen:
            errors.append(f"line {line_no}: unsafe or duplicate path")
            continue
        seen.add(name)
        try:
            digest = hashlib.sha256(_read_beneath(root, relative, 1024 * 1024 * 1024)).hexdigest()
        except (OSError, ValueError) as exc:
            errors.append(f"line {line_no}: {exc}")
            continue
        checked += 1
        if digest != expected:
            errors.append(f"line {line_no}: SHA-256 mismatch for {name}")
    if checked == 0:
        errors.append("manifest: no source files verified")
    return {"status": "PASS" if not errors else "REJECTED", "checked_files": checked, "errors": errors}


def _version(executable: str, args: list[str]) -> tuple[str | None, str | None]:
    try:
        result = subprocess.run([executable, *args], capture_output=True, text=True, timeout=15, check=False)
    except (OSError, subprocess.TimeoutExpired) as exc:
        return None, str(exc)
    output = (result.stdout + result.stderr).strip().splitlines()
    return (output[0] if output else None), None if result.returncode == 0 else f"exit={result.returncode}"


def _run_build(go: str, source: Path, cache: Path, output: Path, env_base: dict[str, str]) -> tuple[int, str]:
    env = env_base.copy()
    env.update({"GOCACHE": str(cache), "GOTOOLCHAIN": "local", "GOPROXY": "off", "GOSUMDB": "off",
                "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "1", "GOFLAGS": ""})
    command = [go, "build", "-trimpath", "-buildvcs=false", "-o", str(output), "./cmd/lqcd"]
    try:
        result = subprocess.run(command, cwd=source, env=env, capture_output=True, text=True, timeout=1200, check=False)
    except subprocess.TimeoutExpired as exc:
        return 124, (exc.stdout or "") + "\nreproducible build timed out"
    return result.returncode, (result.stdout or "") + (result.stderr or "")


def reproducible_build(root: Path, source_manifest: Path, go: str) -> dict:
    verified = verify_source_manifest(root, source_manifest)
    if verified["status"] != "PASS":
        return {"status": "SOURCE_INTEGRITY_REJECTED", "source_integrity": verified}
    go_version, error = _version(go, ["version"])
    if error or not go_version or not go_version.startswith("go version " + GO_VERSION + " "):
        return {"status": "GO_TOOLCHAIN_MISMATCH", "go_version": go_version, "error": error, "expected": GO_VERSION}
    compiler_version, compiler_error = _version("cc", ["--version"])
    if compiler_error or not compiler_version:
        return {"status": "C_COMPILER_UNAVAILABLE", "error": compiler_error}
    source = root / "source"
    env_base = os.environ.copy()
    env_base.pop("GOFLAGS", None)
    runs = []
    with tempfile.TemporaryDirectory(prefix="lqc-repro-build-") as temp_name:
        temp = Path(temp_name)
        for label in ("build_a", "build_b"):
            cache = temp / label / "cache"
            output = temp / label / "lqcd"
            cache.mkdir(parents=True)
            rc, log = _run_build(go, source, cache, output, env_base)
            runs.append({"run": label, "exit_code": rc, "log": log[-12000:]})
            if rc != 0 or not output.is_file():
                return {"status": "BUILD_FAILED", "go_version": go_version, "source_integrity": verified, "runs": runs}
        first = hashlib.sha256((temp / "build_a" / "lqcd").read_bytes()).hexdigest()
        second = hashlib.sha256((temp / "build_b" / "lqcd").read_bytes()).hexdigest()
    return {"status": "REPRODUCIBLE" if first == second else "NON_REPRODUCIBLE",
            "go_version": go_version, "c_compiler": compiler_version, "source_integrity": verified, "build_profile": {"goos": "linux", "goarch": "amd64", "cgo_enabled": True,
            "go_flags": ["-trimpath", "-buildvcs=false"], "network": "disabled (GOPROXY=off, GOSUMDB=off)", "independent_gocache": True},
            "build_a_sha256": first, "build_b_sha256": second, "runs": runs,
            "binary_retained": False, "node_started": False, "storage_written": False}


def inspect_handoff(root: Path, manifest_path: Path, genesis_path: Path, sums_path: Path,
                    go: str, node: str, evidence_path: Path | None = None) -> dict:
    source_check = verify_source_manifest(root, sums_path)
    try:
        manifest = strict_json_loads(_read_regular(manifest_path))
        genesis_bytes = _read_regular(genesis_path)
        static = run_preflight(manifest, "")
        genesis = validate_genesis_binding(manifest, genesis_bytes)
    except (OSError, ValueError) as exc:
        return {"schema": SCHEMA, "status": "INPUT_REJECTED", "error": str(exc), "can_start_nodes": False, "can_write_storage": False}
    go_version, go_error = _version(go, ["version"])
    node_version, node_error = _version(node, ["--version"])
    python_ok = sys.version_info >= (3, 10)
    toolchain_ok = not go_error and go_version is not None and go_version.startswith("go version " + GO_VERSION + " ") and not node_error and node_version == NODE_VERSION and python_ok
    report = {"schema": SCHEMA, "scope": "TEST_ONLY_STATIC_HANDOFF_NO_NODE_START_NO_STORAGE_WRITE",
              "source_integrity": source_check, "toolchain": {"go": go_version, "node": node_version,
              "python": sys.version.split()[0], "python_minimum": "3.10", "python_ok": python_ok,
              "expected_go": GO_VERSION, "expected_node": NODE_VERSION, "status": "PASS" if toolchain_ok else "MISMATCH"},
              "topology_preflight": static, "genesis_binding": genesis,
              "status": "READY_FOR_APPROVED_SERVER_VALIDATION" if source_check["status"] == "PASS" and toolchain_ok and static["status"] == "STATIC_TOPOLOGY_VALID" and genesis["status"] == "PASS" else "BLOCKED_OR_INVALID",
              "reproducible_build": "NOT_RUN", "recovery_evidence": "NOT_SUPPLIED",
              "can_start_nodes": False, "can_write_storage": False, "can_claim_public_testnet_pass": False,
              "next_gates": ["record separately mounted primary/recovery device identities and free-space observations", "run two isolated offline builds and retain hashes", "after environment approval, perform TEST-only restart/restore/sync trial and verify evidence bundle"]}
    if evidence_path:
        try:
            evidence = strict_json_loads(_read_regular(evidence_path))
            report["recovery_bundle"] = verify_bundle(evidence, evidence_path.parent.resolve())
            report["recovery_evidence"] = report["recovery_bundle"]["status"]
        except (OSError, ValueError) as exc:
            report["recovery_evidence"] = "INPUT_REJECTED"
            report["recovery_error"] = str(exc)
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Prepare and verify an offline Testnet handoff; never starts nodes or writes storage.")
    parser.add_argument("--root", type=Path, required=True, help="candidate root containing source/ and SOURCE-SHA256SUMS")
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument("--genesis", type=Path, required=True, help="synthetic TEST Genesis used for static binding")
    parser.add_argument("--source-sums", type=Path, required=True)
    parser.add_argument("--go", default="go")
    parser.add_argument("--node", default="node")
    parser.add_argument("--evidence", type=Path, help="optional collected TEST recovery evidence bundle")
    parser.add_argument("--reproducible-build", action="store_true", help="run two offline builds with separate Go caches")
    args = parser.parse_args(argv)
    report = inspect_handoff(args.root.resolve(), args.manifest, args.genesis, args.source_sums, args.go, args.node, args.evidence)
    if args.reproducible_build:
        report["reproducible_build"] = reproducible_build(args.root.resolve(), args.source_sums, args.go)
        if report["reproducible_build"]["status"] != "REPRODUCIBLE":
            report["status"] = "BLOCKED_OR_INVALID"
    print(json.dumps(report, sort_keys=True, separators=(",", ":")))
    return 0 if report["status"] == "READY_FOR_APPROVED_SERVER_VALIDATION" and (not args.reproducible_build or report["reproducible_build"]["status"] == "REPRODUCIBLE") else 1


if __name__ == "__main__":
    sys.exit(main())
