#!/usr/bin/env python3
"""Join TEST topology preflight and R2/multi-node evidence verification."""
from __future__ import annotations

import argparse
import base64
import hashlib
import json
import os
import stat
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lqc-infra-evidence"))
sys.path.insert(0, str(HERE))
from preflight import SCHEMA as PREFLIGHT_SCHEMA, run_preflight  # noqa: E402
from verify_bundle import SCHEMA as EVIDENCE_SCHEMA, verify_bundle  # noqa: E402
from strict_json import loads as strict_json_loads  # noqa: E402

SCHEMA = "LQC-UNIFIED-TESTNET-PQC-PREFLIGHT-V1"
MAX_INPUT = 2 * 1024 * 1024
SYNTHETIC_GENESIS_SCOPE = "LQC-SYNTHETIC-MULTIVALIDATOR-TEST-NOT-A-CHAIN"
POWER_REDUCTION = 10**18


def validate_genesis_binding(manifest: object, genesis_bytes: bytes) -> dict:
    """Join an offline synthetic Genesis to every planned TEST validator."""
    if len(genesis_bytes) > MAX_INPUT:
        return {"status": "GENESIS_TOO_LARGE"}
    try:
        doc = strict_json_loads(genesis_bytes)
    except (ValueError, UnicodeDecodeError):
        return {"status": "GENESIS_INVALID_JSON"}
    if not isinstance(manifest, dict) or not isinstance(doc, dict):
        return {"status": "GENESIS_BINDING_INVALID"}
    binding = manifest.get("genesis_binding")
    nodes = manifest.get("nodes")
    if not isinstance(binding, dict) or not isinstance(nodes, list):
        return {"status": "GENESIS_BINDING_REQUIRED"}
    digest = hashlib.sha256(genesis_bytes).hexdigest()
    if binding.get("sha256") != digest:
        return {"status": "GENESIS_HASH_MISMATCH", "observed_sha256": digest}
    profile = doc.get("lqc_profile")
    chain = profile.get("Chain") if isinstance(profile, dict) else None
    network = manifest.get("network", {})
    if not isinstance(chain, dict) or not isinstance(network, dict):
        return {"status": "GENESIS_NETWORK_MISMATCH", "observed_sha256": digest}
    if (doc.get("lqc_test_scope") != SYNTHETIC_GENESIS_SCOPE or
            doc.get("chain_id") != manifest.get("chain_id") or
            chain.get("CosmosChainID") != network.get("cosmos_chain_id") or
            chain.get("EVMChainID") != network.get("evm_chain_id") or
            chain.get("Bech32Prefix") != network.get("bech32_prefix") or
            chain.get("NativeDenom") != network.get("base_denom")):
        return {"status": "GENESIS_NETWORK_MISMATCH", "observed_sha256": digest}
    app_state = doc.get("app_state")
    staking = app_state.get("staking") if isinstance(app_state, dict) else None
    genutil = app_state.get("genutil") if isinstance(app_state, dict) else None
    validators = staking.get("validators") if isinstance(staking, dict) else None
    last_powers = staking.get("last_validator_powers") if isinstance(staking, dict) else None
    if (not isinstance(validators, list) or not isinstance(last_powers, list) or
            not isinstance(genutil, dict) or genutil.get("gen_txs") not in ([], None)):
        return {"status": "GENESIS_INITIAL_STATE_INVALID", "observed_sha256": digest}
    count = len(validators)
    if count < 2 or count > 16 or len(nodes) != count or binding.get("validator_count") != count or len(last_powers) != count:
        return {"status": "GENESIS_VALIDATOR_COUNT_MISMATCH", "observed_sha256": digest}
    genesis_validators = {}
    for index, validator in enumerate(validators):
        if not isinstance(validator, dict) or validator.get("status") != "BOND_STATUS_BONDED" or validator.get("jailed") is not False:
            return {"status": "GENESIS_INITIAL_STATE_INVALID", "observed_sha256": digest}
        key_doc = validator.get("consensus_pubkey", {})
        if not isinstance(key_doc, dict) or key_doc.get("@type") != "/cosmos.crypto.ed25519.PubKey":
            return {"status": "GENESIS_CONSENSUS_KEY_INVALID", "observed_sha256": digest}
        try:
            key = base64.b64decode(key_doc.get("key", ""), validate=True)
            tokens = validator.get("tokens", "")
            if not isinstance(tokens, str) or not tokens.isdecimal():
                raise ValueError("tokens must be an unsigned decimal string")
            power = int(tokens) // POWER_REDUCTION
        except (ValueError, TypeError):
            return {"status": "GENESIS_CONSENSUS_KEY_INVALID", "observed_sha256": digest}
        if len(key) != 32 or int(tokens) % POWER_REDUCTION:
            return {"status": "GENESIS_VOTING_POWER_INVALID", "observed_sha256": digest}
        operator = validator.get("operator_address")
        description = validator.get("description")
        if not isinstance(description, dict) or not isinstance(description.get("moniker"), str):
            return {"status": "GENESIS_VALIDATOR_ID_INVALID", "observed_sha256": digest}
        validator_id = description["moniker"]
        key_hash = hashlib.sha256(key).hexdigest()
        if not isinstance(operator, str) or operator in genesis_validators or key_hash in {v["consensus_public_key_sha256"] for v in genesis_validators.values()}:
            return {"status": "GENESIS_VALIDATOR_DUPLICATE", "observed_sha256": digest}
        genesis_validators[operator] = {"validator_index": index, "validator_id": validator_id,
                                        "consensus_public_key_sha256": key_hash, "voting_power": power}
    if any(not isinstance(node, dict) or type(node.get("validator_index")) is not int or not isinstance(node.get("validator_operator_address"), str) for node in nodes):
        return {"status": "TOPOLOGY_VALIDATOR_MISMATCH", "observed_sha256": digest}
    if len({node.get("validator_index") for node in nodes}) != count:
        return {"status": "TOPOLOGY_VALIDATOR_DUPLICATE", "observed_sha256": digest}
    if len({node.get("validator_operator_address") for node in nodes}) != count:
        return {"status": "TOPOLOGY_VALIDATOR_DUPLICATE", "observed_sha256": digest}
    if any(not isinstance(entry, dict) or not isinstance(entry.get("address"), str) or not isinstance(entry.get("power"), str) or not entry["power"].isdecimal() for entry in last_powers):
        return {"status": "GENESIS_LAST_POWER_INVALID", "observed_sha256": digest}
    last_by_operator = {entry["address"]: int(entry["power"]) for entry in last_powers}
    if len(last_by_operator) != count:
        return {"status": "GENESIS_LAST_POWER_INVALID", "observed_sha256": digest}
    for node in nodes:
        if not isinstance(node, dict):
            return {"status": "TOPOLOGY_VALIDATOR_MISMATCH", "observed_sha256": digest}
        expected = genesis_validators.get(node.get("validator_operator_address"))
        index = node.get("validator_index")
        if (expected is None or index != expected["validator_index"] or
                node.get("validator_id") != expected["validator_id"] or
                node.get("consensus_public_key_sha256") != expected["consensus_public_key_sha256"] or
                node.get("voting_power") != expected["voting_power"] or
                node.get("genesis_sha256") != digest or
                last_by_operator.get(node.get("validator_operator_address")) != expected["voting_power"]):
            return {"status": "TOPOLOGY_VALIDATOR_MISMATCH", "observed_sha256": digest}
    if staking.get("last_total_power") != str(sum(v["voting_power"] for v in genesis_validators.values())):
        return {"status": "GENESIS_LAST_POWER_INVALID", "observed_sha256": digest}
    return {"status": "PASS", "sha256": digest, "validator_count": count,
            "unique_consensus_keys": count, "initial_state": "BONDED_VALIDATORS_AND_LAST_POWER_MATCH",
            "p2p_node_ids_are_distinct_from_consensus_keys": True}


def _read_json(path: Path) -> object:
    return strict_json_loads(_read_bytes(path))


def _read_bytes(path: Path) -> bytes:
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_INPUT:
            raise ValueError("input must be a regular file no larger than 2 MiB")
        data = bytearray()
        while len(data) <= MAX_INPUT:
            chunk = os.read(fd, min(65536, MAX_INPUT + 1 - len(data)))
            if not chunk:
                break
            data.extend(chunk)
        if len(data) > MAX_INPUT:
            raise ValueError("input exceeds 2 MiB")
        return bytes(data)
    finally:
        os.close(fd)


def run_integrated(manifest: object, evidence: object | None = None, evidence_dir: Path | None = None, mountinfo: str = "", genesis_bytes: bytes | None = None) -> dict:
    preflight = run_preflight(manifest, mountinfo)
    report = {
        "schema": SCHEMA,
        "scope": "TEST_ONLY_NO_NODE_START_NO_STORAGE_WRITE",
        "preflight_schema": PREFLIGHT_SCHEMA,
        "evidence_schema": EVIDENCE_SCHEMA,
        "testnet_preflight": preflight,
        "evidence_status": "NOT_SUPPLIED",
        "pqc_compatibility": "NOT_ESTABLISHED",
        "status": "INVALID_TESTNET_PROFILE" if preflight["status"] != "STATIC_TOPOLOGY_VALID" else "TESTNET_STATIC_PREFLIGHT_ONLY",
        "can_start_nodes": False,
        "can_write_storage": False,
        "can_claim_public_testnet_pass": False,
    }
    if preflight["status"] != "STATIC_TOPOLOGY_VALID":
        return report
    if genesis_bytes is not None and (not isinstance(manifest, dict) or not manifest.get("genesis_binding")):
        report["status"] = "GENESIS_BINDING_REQUIRED"
        return report
    if isinstance(manifest, dict) and manifest.get("genesis_binding"):
        if genesis_bytes is None:
            report["status"] = "GENESIS_REQUIRED"
            return report
        report["genesis_binding"] = validate_genesis_binding(manifest, genesis_bytes)
        if report["genesis_binding"]["status"] != "PASS":
            report["status"] = report["genesis_binding"]["status"]
            return report
        report["pqc_compatibility"] = "TEST_PROFILE_STATICALLY_BOUND"
        report["status"] = "TESTNET_GENESIS_BOUND_STATIC"
    if evidence is None:
        return report
    if evidence_dir is None:
        report["status"] = "EVIDENCE_ROOT_REQUIRED"
        return report
    verified = verify_bundle(evidence, evidence_dir)
    report["evidence"] = verified
    report["evidence_status"] = verified["status"]
    report["pqc_compatibility"] = "CONSISTENT_REPORTED_TEST_PROFILES" if verified["status"] == "PASS" else "REJECTED_OR_INCOMPLETE"
    if verified["status"] != "PASS":
        report["status"] = "EVIDENCE_REJECTED"
        return report
    evidence_nodes = evidence.get("nodes") if isinstance(evidence, dict) else None
    expected_node_ids = {node["node_id"] for node in preflight["node_plan"]}
    observed_node_ids = {node.get("node_id") for node in evidence_nodes if isinstance(node, dict)} if isinstance(evidence_nodes, list) else set()
    if len(observed_node_ids) != len(expected_node_ids) or observed_node_ids != expected_node_ids:
        report["status"] = "EVIDENCE_NODE_SET_MISMATCH"
        report["pqc_compatibility"] = "REJECTED_NODE_BINDING"
        return report
    manifest_chain = preflight.get("chain_id")
    if manifest_chain != verified.get("chain_id"):
        report["status"] = "CHAIN_ID_MISMATCH"
        report["pqc_compatibility"] = "REJECTED_CHAIN_BINDING"
        return report
    manifest_network = preflight.get("network", {})
    evidence_network = verified.get("network_binding", {})
    if any(manifest_network.get(key) != evidence_network.get(key) for key in ("cosmos_chain_id", "evm_chain_id", "bech32_prefix", "base_denom")):
        report["status"] = "NETWORK_CONFIG_MISMATCH"
        report["pqc_compatibility"] = "REJECTED_NETWORK_BINDING"
        return report
    report["status"] = "TEST_EVIDENCE_CONSISTENT"
    report["note"] = "Bundle and TEST chain binding are internally consistent; this is not independent infrastructure or public Testnet acceptance."
    return report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Join static TEST preflight with collected TEST evidence; never starts nodes or writes storage.")
    parser.add_argument("manifest", help="LQC-LOCAL-TESTNET-PREFLIGHT-V1 JSON")
    parser.add_argument("--evidence", help="optional LQC-INFRA-TEST-EVIDENCE-V1 JSON")
    parser.add_argument("--genesis", help="synthetic multi-validator TEST Genesis JSON to bind to every node")
    args = parser.parse_args(argv)
    try:
        manifest = _read_json(Path(args.manifest))
        evidence_path = Path(args.evidence) if args.evidence else None
        evidence = _read_json(evidence_path) if evidence_path else None
        genesis_bytes = _read_bytes(Path(args.genesis)) if args.genesis else None
        report = run_integrated(manifest, evidence, evidence_path.parent.resolve() if evidence_path else None, Path("/proc/self/mountinfo").read_text(), genesis_bytes)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(json.dumps({"schema": SCHEMA, "status": "INPUT_ERROR", "error": str(exc), "can_start_nodes": False, "can_write_storage": False}, sort_keys=True))
        return 2
    print(json.dumps(report, sort_keys=True, separators=(",", ":")))
    return 0 if report["status"] in {"TESTNET_STATIC_PREFLIGHT_ONLY", "TESTNET_GENESIS_BOUND_STATIC", "TEST_EVIDENCE_CONSISTENT"} else 1


if __name__ == "__main__":
    sys.exit(main())
