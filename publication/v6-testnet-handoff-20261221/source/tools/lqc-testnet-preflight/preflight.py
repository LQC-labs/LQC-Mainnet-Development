#!/usr/bin/env python3
"""Read-only local TEST topology and R2 mount preflight; never starts nodes."""

from __future__ import annotations

import argparse
import json
import os
import re
import stat
import sys
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit

from strict_json import loads as strict_json_loads

SCHEMA = "LQC-LOCAL-TESTNET-PREFLIGHT-V1"
MAX_INPUT = 1024 * 1024
NODE_ID_RE = re.compile(r"^[0-9a-f]{40}$")
MONIKER_RE = re.compile(r"^[A-Za-z0-9._-]{1,64}$")
CHAIN_RE = re.compile(r"^[a-z][a-z0-9-]{0,47}$")


def _unescape_mountinfo(value: str) -> str:
    return value.replace("\\040", " ").replace("\\011", "\t").replace("\\012", "\n").replace("\\134", "\\")


def mounted_filesystems(mountinfo: str) -> list[dict[str, str]]:
    result = []
    for line in mountinfo.splitlines():
        before, sep, after = line.partition(" - ")
        left, right = before.split(), after.split()
        if not sep or len(left) < 6 or len(right) < 2:
            continue
        result.append({
            "root": _unescape_mountinfo(left[3]),
            "mount_point": _unescape_mountinfo(left[4]),
            "options": left[5],
            "filesystem": right[0],
            "source": _unescape_mountinfo(right[1]),
            "super_options": right[2] if len(right) > 2 else "",
        })
    return result


def _relative_path(value: object, label: str, errors: list[str]) -> str:
    if not isinstance(value, str) or not value or "\\" in value:
        errors.append(f"{label}: expected nonempty POSIX-relative path")
        return ""
    path = PurePosixPath(value)
    if path.is_absolute() or any(part in ("", ".", "..") for part in path.parts):
        errors.append(f"{label}: absolute, dot, and parent paths are forbidden")
        return ""
    return path.as_posix()


def _endpoint(value: object, label: str, errors: list[str]) -> tuple[int | None, str | None]:
    if not isinstance(value, str):
        errors.append(f"{label}: endpoint must be a string")
        return None, None
    try:
        parsed = urlsplit(value)
        port = parsed.port
        hostname = parsed.hostname
    except ValueError:
        errors.append(f"{label}: only tcp://127.0.0.1:1024-65535 is allowed")
        return None, None
    if parsed.scheme != "tcp" or hostname != "127.0.0.1" or port is None or not 1024 <= port <= 65535 or parsed.username or parsed.password or parsed.path or parsed.query or parsed.fragment:
        errors.append(f"{label}: only tcp://127.0.0.1:1024-65535 is allowed")
        return None, None
    return port, f"127.0.0.1:{port}"


def validate_manifest(document: object) -> tuple[dict, list[str]]:
    errors: list[str] = []
    if not isinstance(document, dict):
        return {}, ["manifest: expected JSON object"]
    if document.get("schema") != SCHEMA or document.get("scope") != "LOCAL_TEST_NO_NODE_START_NO_STORAGE_WRITE":
        errors.append("manifest: schema/scope must be the local no-start, no-write TEST profile")
    chain_id = document.get("chain_id")
    if not isinstance(chain_id, str) or not CHAIN_RE.fullmatch(chain_id) or ("test" not in chain_id.lower() and "devnet" not in chain_id.lower()) or "mainnet" in chain_id.lower():
        errors.append("chain_id: use an explicit non-mainnet TEST identifier")
    network = document.get("network")
    if not isinstance(network, dict):
        errors.append("network: explicit TEST network binding required")
        network = {}
    if network.get("cosmos_chain_id") != chain_id:
        errors.append("network.cosmos_chain_id: must equal chain_id")
    if type(network.get("evm_chain_id")) is not int or not 1 <= network["evm_chain_id"] <= 0xFFFFFFFF or network.get("evm_chain_id") == 768167:
        errors.append("network.evm_chain_id: positive bounded non-mainnet TEST EVM chain ID required")
    for key in ("bech32_prefix", "base_denom"):
        value = network.get(key)
        if not isinstance(value, str) or not re.fullmatch(r"[a-z][a-z0-9]{1,19}", value):
            errors.append(f"network.{key}: lowercase TEST identifier required")
        elif (key == "bech32_prefix" and value == "lqc") or (key == "base_denom" and value == "alqc"):
            errors.append(f"network.{key}: known Mainnet value is forbidden in TEST config")

    storage = document.get("storage")
    primary = storage.get("primary") if isinstance(storage, dict) else None
    recovery = storage.get("recovery") if isinstance(storage, dict) else None
    storage_targets = []
    for role, target, relkey in (("primary", primary, "data_root"), ("recovery", recovery, "backup_root")):
        if not isinstance(target, dict):
            errors.append(f"storage.{role}: target object required")
            continue
        mount_point = target.get("mount_point")
        expected_source = target.get("expected_source")
        minimum = target.get("min_free_bytes")
        relative = _relative_path(target.get(relkey), f"storage.{role}.{relkey}", errors)
        if not isinstance(mount_point, str) or not mount_point.startswith("/"):
            errors.append(f"storage.{role}.mount_point: absolute mount point required")
        if expected_source is not None and (not isinstance(expected_source, str) or not expected_source.strip()):
            errors.append(f"storage.{role}.expected_source: use null until device identity is recorded")
        if type(minimum) is not int or minimum < 1:
            errors.append(f"storage.{role}.min_free_bytes: positive integer required")
        storage_targets.append({"role": role, "mount_point": mount_point, "expected_source": expected_source,
                                "min_free_bytes": minimum, relkey: relative})
    if len(storage_targets) == 2:
        if storage_targets[0]["mount_point"] == storage_targets[1]["mount_point"]:
            errors.append("storage: primary and recovery mount points must differ")
        if storage_targets[0]["expected_source"] is not None and storage_targets[0]["expected_source"] == storage_targets[1]["expected_source"]:
            errors.append("storage: primary and recovery expected device sources must differ")
        data_root = storage_targets[0].get("data_root", "")
        backup_root = storage_targets[1].get("backup_root", "")
        if data_root and backup_root and storage_targets[0]["mount_point"] == storage_targets[1]["mount_point"]:
            errors.append("recovery: backup must be on an independently mounted target")

    nodes = document.get("nodes")
    if not isinstance(nodes, list) or not 2 <= len(nodes) <= 16:
        errors.append("nodes: 2-16 TEST validator records required")
        nodes = []
    names, ids, ports, paths = set(), set(), set(), set()
    normalized_nodes = []
    for index, node in enumerate(nodes):
        label = f"nodes[{index}]"
        if not isinstance(node, dict):
            errors.append(f"{label}: expected object")
            continue
        moniker, node_id = node.get("moniker"), node.get("node_id")
        if not isinstance(moniker, str) or not MONIKER_RE.fullmatch(moniker) or moniker in names:
            errors.append(f"{label}.moniker: invalid or duplicate")
        else:
            names.add(moniker)
        if not isinstance(node_id, str) or not NODE_ID_RE.fullmatch(node_id) or node_id in ids:
            errors.append(f"{label}.node_id: expected unique lowercase 40-hex TEST identity")
        else:
            ids.add(node_id)
        p2p_port, _ = _endpoint(node.get("p2p_listen"), f"{label}.p2p_listen", errors)
        rpc_port, _ = _endpoint(node.get("rpc_listen"), f"{label}.rpc_listen", errors)
        for endpoint_name, port in (("p2p", p2p_port), ("rpc", rpc_port)):
            if port is not None:
                if port in ports:
                    errors.append(f"{label}.{endpoint_name}_listen: duplicate local port {port}")
                ports.add(port)
        data_relpath = _relative_path(node.get("data_relpath"), f"{label}.data_relpath", errors)
        if data_relpath and data_relpath in paths:
            errors.append(f"{label}.data_relpath: duplicate TEST data directory")
        paths.add(data_relpath)
        peers = node.get("persistent_peers")
        if not isinstance(peers, list) or any(not isinstance(peer, str) for peer in peers):
            errors.append(f"{label}.persistent_peers: string list required")
            peers = []
        normalized_nodes.append({"moniker": moniker, "node_id": node_id, "p2p_port": p2p_port,
                                 "rpc_port": rpc_port, "data_relpath": data_relpath, "persistent_peers": peers})

    if len(normalized_nodes) == len(nodes) and len(nodes) >= 2:
        for i, node in enumerate(normalized_nodes):
            expected = {
                f"{other['node_id']}@127.0.0.1:{other['p2p_port']}"
                for j, other in enumerate(normalized_nodes) if j != i and other["p2p_port"] is not None
            }
            actual = set(node["persistent_peers"])
            if len(actual) != len(node["persistent_peers"]) or actual != expected:
                errors.append(f"nodes[{i}].persistent_peers: must be the complete unique loopback mesh")
    return {"chain_id": chain_id, "network": network, "storage_targets": storage_targets, "nodes": normalized_nodes}, errors


def inspect_target(target: dict, mountinfo: str, statvfs_fn=os.statvfs) -> dict:
    wanted = os.path.normpath(target["mount_point"])
    mounts = mounted_filesystems(mountinfo)
    exact = next((mount for mount in mounts if os.path.normpath(mount["mount_point"]) == wanted), None)
    report = {"role": target["role"], "mount_point": wanted, "expected_source": target["expected_source"],
              "observed_source": exact["source"] if exact else None, "filesystem": exact["filesystem"] if exact else None,
              "required_free_bytes": target["min_free_bytes"], "free_bytes": None}
    if exact is None:
        report["status"] = "MOUNT_NOT_PRESENT"
        return report
    if not Path(wanted).exists():
        report["status"] = "MOUNT_PATH_NOT_ACCESSIBLE"
        return report
    if os.path.realpath(wanted) != wanted:
        report["status"] = "MOUNT_PATH_NOT_CANONICAL"
        return report
    if target["expected_source"] is None:
        report["status"] = "DEVICE_ID_REQUIRED"
        return report
    if exact["source"] != target["expected_source"]:
        report["status"] = "SOURCE_MISMATCH"
        return report
    options = set(exact["options"].split(",")) | set(exact["super_options"].split(","))
    if "ro" in options:
        report["status"] = "READ_ONLY_MOUNT"
        return report
    usage = statvfs_fn(wanted)
    report["free_bytes"] = usage.f_bavail * usage.f_frsize
    report["status"] = "INSUFFICIENT_FREE" if report["free_bytes"] < target["min_free_bytes"] else "READ_ONLY_PROBE_PASS"
    return report


def run_preflight(document: object, mountinfo: str, statvfs_fn=os.statvfs) -> dict:
    normalized, errors = validate_manifest(document)
    if errors:
        return {"schema": SCHEMA, "scope": "LOCAL_TEST_NO_NODE_START_NO_STORAGE_WRITE", "status": "INVALID_CONFIG",
                "config_errors": errors, "node_count": len(normalized.get("nodes", [])), "can_start_nodes": False,
                "can_write_storage": False}
    targets = [inspect_target(target, mountinfo, statvfs_fn) for target in normalized["storage_targets"]]
    config_status = "STATIC_TOPOLOGY_VALID"
    storage_verified = all(item["status"] == "READ_ONLY_PROBE_PASS" for item in targets)
    return {
        "schema": SCHEMA,
        "scope": "LOCAL_TEST_NO_NODE_START_NO_STORAGE_WRITE",
        "status": config_status,
        "chain_id": normalized["chain_id"],
        "network": normalized["network"],
        "node_count": len(normalized["nodes"]),
        "node_plan": normalized["nodes"],
        "storage_targets": targets,
        "recovery_plan_status": "SEPARATE_TARGET_REQUIRED" if len(targets) == 2 and targets[0]["mount_point"] != targets[1]["mount_point"] else "NOT_VALIDATED",
        "storage_probe": "PASS" if storage_verified else "BLOCKED_OR_UNVERIFIED",
        "can_start_nodes": False,
        "can_write_storage": False,
        "operational_status": "NOT_TESTED",
        "required_before_multinode_or_r2_test": [
            "operator-recorded R2 device identities and separate recovery target",
            "authorized R2 write/read-back and restore trial",
            "network-enabled isolated multi-node runner approval",
            "node/key/startup and consensus tests in the approved environment",
        ],
    }


def read_manifest(path: str) -> object:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    descriptor = os.open(path, flags)
    try:
        info = os.fstat(descriptor)
        if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_INPUT:
            raise ValueError("manifest must be a regular file no larger than 1 MiB")
        raw = os.read(descriptor, MAX_INPUT + 1)
        if len(raw) > MAX_INPUT:
            raise ValueError("manifest exceeds 1 MiB")
    finally:
        os.close(descriptor)
        return strict_json_loads(raw)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description="Read-only static TEST topology and storage preflight; no node starts or storage writes.")
    parser.add_argument("manifest")
    args = parser.parse_args(argv)
    try:
        document = read_manifest(args.manifest)
        mountinfo = Path("/proc/self/mountinfo").read_text(encoding="utf-8")
        report = run_preflight(document, mountinfo)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(json.dumps({"schema": SCHEMA, "status": "INPUT_ERROR", "error": str(exc)}, sort_keys=True))
        return 1
    print(json.dumps(report, sort_keys=True, separators=(",", ":")))
    return 0 if report["status"] == "STATIC_TOPOLOGY_VALID" else 1


if __name__ == "__main__":
    sys.exit(main())
