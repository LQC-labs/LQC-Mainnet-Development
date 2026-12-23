#!/usr/bin/env python3
"""Verify collected TEST R2/restart/restore/sync evidence without operating infrastructure."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import stat
import sys
from pathlib import Path, PurePosixPath

SCHEMA = "LQC-INFRA-TEST-EVIDENCE-V1"
SCOPE = "TEST_ONLY_NO_AUTHORITY_NO_MAINNET"
MAX_BUNDLE = 2 * 1024 * 1024
MAX_EVIDENCE_FILES = 128


def _fail(errors: list[str], condition: bool, message: str) -> None:
    if not condition:
        errors.append(message)


def _snapshot(value: object, label: str, errors: list[str]) -> tuple[int | None, str | None, str | None]:
    if not isinstance(value, dict):
        errors.append(f"{label}: snapshot object required")
        return None, None, None
    height, app_hash, commit_hash = value.get("height"), value.get("app_hash"), value.get("commit_hash")
    if type(height) is not int or height < 1:
        errors.append(f"{label}.height: positive integer required")
    for key, item in (("app_hash", app_hash), ("commit_hash", commit_hash)):
        if not isinstance(item, str) or len(item) != 64 or any(c not in "0123456789abcdef" for c in item):
            errors.append(f"{label}.{key}: lowercase SHA-256 hex required")
    return height if type(height) is int else None, app_hash if isinstance(app_hash, str) else None, commit_hash if isinstance(commit_hash, str) else None


def _open_relative_regular(root: Path, parts: tuple[str, ...]) -> int:
    """Open a bundle file without following symlinks in any path component."""
    directory_fd = os.open(root, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0))
    try:
        for component in parts[:-1]:
            next_fd = os.open(component, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | getattr(os, "O_NOFOLLOW", 0), dir_fd=directory_fd)
            os.close(directory_fd)
            directory_fd = next_fd
        return os.open(parts[-1], os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0), dir_fd=directory_fd)
    finally:
        os.close(directory_fd)


def verify_bundle(bundle: object, bundle_dir: Path) -> dict:
    errors: list[str] = []
    if not isinstance(bundle, dict):
        return {"schema": SCHEMA, "status": "REJECTED", "errors": ["bundle: JSON object required"], "can_claim_infrastructure_pass": False}
    _fail(errors, bundle.get("schema") == SCHEMA, "schema: unsupported bundle schema")
    _fail(errors, bundle.get("scope") == SCOPE, "scope: TEST-only scope required")
    chain_id = bundle.get("chain_id")
    _fail(errors, isinstance(chain_id, str) and chain_id.startswith("lqc-") and ("test" in chain_id.lower() or "devnet" in chain_id.lower()) and "mainnet" not in chain_id.lower(), "chain_id: explicit non-mainnet TEST chain required")
    _fail(errors, isinstance(bundle.get("run_id"), str) and bool(bundle["run_id"].strip()), "run_id: unique TEST run identifier required")
    _fail(errors, isinstance(bundle.get("observer"), str) and bool(bundle["observer"].strip()), "observer: accountable TEST operator label required")
    _fail(errors, bundle.get("test_run_complete") is True, "test_run_complete: actual completed TEST run evidence required")
    network = bundle.get("network_binding")
    if not isinstance(network, dict):
        errors.append("network_binding: Cosmos/EVM TEST config binding required")
    else:
        _fail(errors, network.get("cosmos_chain_id") == chain_id, "network_binding.cosmos_chain_id: must match bundle chain_id")
        _fail(errors, type(network.get("evm_chain_id")) is int and 1 <= network["evm_chain_id"] <= 0xFFFFFFFF and network["evm_chain_id"] != 768167, "network_binding.evm_chain_id: positive bounded non-mainnet TEST EVM chain ID required")
        for key in ("bech32_prefix", "base_denom"):
            value = network.get(key)
            _fail(errors, isinstance(value, str) and re.fullmatch(r"[a-z][a-z0-9]{1,19}", value) is not None, f"network_binding.{key}: lowercase TEST identifier required")
            if isinstance(value, str):
                _fail(errors, not ((key == "bech32_prefix" and value == "lqc") or (key == "base_denom" and value == "alqc")), f"network_binding.{key}: known Mainnet value is forbidden in TEST config")

    pqc = bundle.get("pqc_compatibility")
    if not isinstance(pqc, dict):
        errors.append("pqc_compatibility: compatibility record required")
    else:
        fields = ("core_profile", "sdk_profile", "client_profile")
        values = [pqc.get(key) for key in fields]
        _fail(errors, all(isinstance(value, str) and value for value in values), "pqc_compatibility: all three explicit profile identifiers required")
        if all(isinstance(value, str) and value for value in values):
            _fail(errors, len(set(values)) == 1, "pqc_compatibility: Core, SDK, and client profiles differ")
        _fail(errors, pqc.get("config_check_passed") is True, "pqc_compatibility: TEST config compatibility check not recorded as passed")
        _fail(errors, pqc.get("mainnet_authority") is False, "pqc_compatibility: mainnet authority must be explicitly false")

    storage = bundle.get("storage_trial")
    if not isinstance(storage, dict):
        errors.append("storage_trial: R2 evidence required")
    else:
        primary, recovery = storage.get("primary_device_id"), storage.get("recovery_device_id")
        _fail(errors, isinstance(primary, str) and bool(primary), "storage_trial.primary_device_id: observed identity required")
        _fail(errors, isinstance(recovery, str) and bool(recovery), "storage_trial.recovery_device_id: observed identity required")
        _fail(errors, primary != recovery, "storage_trial: primary and recovery must be distinct devices")
        hashes = [storage.get(key) for key in ("written_sha256", "readback_sha256", "restored_sha256")]
        _fail(errors, all(isinstance(x, str) and len(x) == 64 and all(c in "0123456789abcdef" for c in x) for x in hashes), "storage_trial: three valid SHA-256 observations required")
        if all(isinstance(x, str) for x in hashes):
            _fail(errors, len(set(hashes)) == 1, "storage_trial: write/readback/restore hash mismatch")
        _fail(errors, storage.get("backup_completed") is True, "storage_trial: backup completion evidence missing")
        _fail(errors, storage.get("restore_completed") is True, "storage_trial: restore completion evidence missing")

    nodes = bundle.get("nodes")
    if not isinstance(nodes, list) or not 2 <= len(nodes) <= 16:
        errors.append("nodes: 2-16 observed TEST nodes required")
        nodes = []
    names: set[str] = set()
    common: tuple[int | None, str | None, str | None] | None = None
    for index, node in enumerate(nodes):
        label = f"nodes[{index}]"
        if not isinstance(node, dict):
            errors.append(f"{label}: object required")
            continue
        name = node.get("node_id")
        _fail(errors, isinstance(name, str) and bool(name) and name not in names, f"{label}.node_id: missing or duplicate")
        if isinstance(name, str):
            names.add(name)
        _fail(errors, node.get("restart_tested") is True, f"{label}: restart test not recorded")
        _fail(errors, node.get("sync_tested") is True, f"{label}: synchronization test not recorded")
        _fail(errors, node.get("restore_tested") is True, f"{label}: restore test not recorded")
        before = _snapshot(node.get("checkpoint_before_restart"), f"{label}.checkpoint_before_restart", errors)
        after = _snapshot(node.get("checkpoint_after_restart"), f"{label}.checkpoint_after_restart", errors)
        restored = _snapshot(node.get("checkpoint_after_restore"), f"{label}.checkpoint_after_restore", errors)
        _fail(errors, before == after, f"{label}: checkpoint changed across restart")
        _fail(errors, before == restored, f"{label}: restored checkpoint mismatch")
        if common is None:
            common = before
        else:
            _fail(errors, before == common, f"{label}: synchronized checkpoint differs across nodes")

    files = bundle.get("evidence_files")
    if not isinstance(files, list) or not files:
        errors.append("evidence_files: at least one hash-verified observation file required")
        files = []
    if len(files) > MAX_EVIDENCE_FILES:
        errors.append(f"evidence_files: maximum {MAX_EVIDENCE_FILES} observations allowed")
        files = files[:MAX_EVIDENCE_FILES]
    seen_evidence_paths: set[str] = set()
    for index, entry in enumerate(files):
        label = f"evidence_files[{index}]"
        if not isinstance(entry, dict):
            errors.append(f"{label}: object required")
            continue
        relative, expected = entry.get("path"), entry.get("sha256")
        if not isinstance(relative, str) or not isinstance(expected, str) or len(expected) != 64 or any(c not in "0123456789abcdef" for c in expected):
            errors.append(f"{label}: relative path and lowercase SHA-256 required")
            continue
        path = PurePosixPath(relative)
        if not path.parts or path.is_absolute() or any(part in ("", ".", "..") for part in path.parts):
            errors.append(f"{label}: unsafe relative path")
            continue
        normalized_relative = path.as_posix()
        if normalized_relative in seen_evidence_paths:
            errors.append(f"{label}: duplicate evidence path")
            continue
        seen_evidence_paths.add(normalized_relative)
        try:
            descriptor = _open_relative_regular(bundle_dir, path.parts)
            try:
                info = os.fstat(descriptor)
                if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_BUNDLE:
                    errors.append(f"{label}: evidence must be regular and <=2 MiB")
                    continue
                digest = hashlib.sha256()
                while True:
                    block = os.read(descriptor, 65536)
                    if not block:
                        break
                    digest.update(block)
            finally:
                os.close(descriptor)
            _fail(errors, digest.hexdigest() == expected, f"{label}: SHA-256 mismatch")
        except OSError:
            errors.append(f"{label}: file missing, inaccessible, or symlink")

    return {
        "schema": SCHEMA,
        "scope": SCOPE,
        "status": "PASS" if not errors else "REJECTED",
        "chain_id": chain_id,
        "network_binding": network if isinstance(network, dict) else None,
        "node_count": len(nodes),
        "checks": ["pqc_profile_parity", "distinct_storage_devices", "write_readback_restore_hash_parity", "restart_checkpoint_continuity", "restore_checkpoint_continuity", "cross_node_sync_checkpoint_parity", "evidence_file_hashes"],
        "errors": errors,
        "can_claim_infrastructure_pass": not errors,
        "mainnet_authority": False,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify TEST R2 and multi-node evidence bundle; does not run infrastructure.")
    parser.add_argument("bundle")
    args = parser.parse_args(argv)
    path = Path(args.bundle)
    try:
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
        try:
            info = os.fstat(fd)
            if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_BUNDLE:
                raise ValueError("bundle must be a regular JSON file <=2 MiB")
            content = bytearray()
            while len(content) <= MAX_BUNDLE:
                chunk = os.read(fd, min(65536, MAX_BUNDLE + 1 - len(content)))
                if not chunk:
                    break
                content.extend(chunk)
        finally:
            os.close(fd)
        if len(content) > MAX_BUNDLE:
            raise ValueError("bundle exceeds 2 MiB")
        bundle = json.loads(content)
        report = verify_bundle(bundle, path.parent.resolve())
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(json.dumps({"schema": SCHEMA, "status": "INPUT_ERROR", "errors": [str(exc)], "can_claim_infrastructure_pass": False}, sort_keys=True))
        return 2
    print(json.dumps(report, sort_keys=True, separators=(",", ":")))
    return 0 if report["status"] == "PASS" else 1


if __name__ == "__main__":
    sys.exit(main())
