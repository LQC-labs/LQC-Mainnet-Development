#!/usr/bin/env python3
"""Evaluate chronological RPC snapshots of one node."""
import argparse
from datetime import datetime, timezone
import json
from pathlib import Path

CHECKS = {"comet_status", "comet_net_info", "evm_chain_id", "evm_block_number"}


def evaluate(rows, chain, evm_chain, stall_seconds):
    previous_time = None
    expected_node_id = None
    previous_sample_heights = None
    progress_heights = None
    last_progress = None
    incident = None
    recovery_samples = 0
    timeline = []
    for name, sample in rows:
        timestamp = datetime.fromisoformat(sample["captured_at_utc"])
        if timestamp.tzinfo is None or (previous_time is not None and timestamp <= previous_time):
            raise ValueError(f"{name}: observations must have strictly increasing timestamps with offsets")
        previous_time = timestamp
        checks = sample["checks"]
        if set(checks) != CHECKS:
            raise ValueError(f"{name}: incomplete check inventory")
        failed = {key: result["status"] for key, result in checks.items() if result["status"] != "ok"}
        node_id = None
        if "comet_status" not in failed:
            node_info = sample["comet_status"]["result"]["node_info"]
            if node_info["network"] == chain:
                node_id = node_info.get("id")
                if not isinstance(node_id, str) or not node_id.strip():
                    raise ValueError(f"{name}: missing Comet node ID")
                if expected_node_id is not None and node_id != expected_node_id:
                    raise ValueError(f"{name}: node identity changed from {expected_node_id} to {node_id}")
                if expected_node_id is None and "evm_chain_id" not in failed:
                    if int(sample["evm_chain_id"]["result"], 16) == evm_chain:
                        expected_node_id = node_id

        outcome = {"sample": name, "time": timestamp.isoformat()}
        issue = None
        progressed = False
        if failed:
            all_unreachable = len(failed) == len(checks) and all(
                value == "unreachable" for value in failed.values()
            )
            issue = "RPC_UNREACHABLE" if all_unreachable else "RPC_ERROR"
            outcome["failed_checks"] = failed
        else:
            status = sample["comet_status"]["result"]
            sync = status["sync_info"]
            heights = (
                int(sync["latest_block_height"]),
                int(sample["evm_block_number"]["result"], 16),
            )
            if min(heights) < 1 or type(sync["catching_up"]) is not bool:
                raise ValueError(f"{name}: invalid block height or sync state")
            outcome["heights"] = heights
            if status["node_info"]["network"] != chain or int(sample["evm_chain_id"]["result"], 16) != evm_chain:
                issue = "CHAIN_MISMATCH"
            elif sync["catching_up"]:
                issue = "CATCHING_UP"
            elif abs(heights[0] - heights[1]) > 2:
                issue = "HEIGHT_DIVERGENCE"
            elif previous_sample_heights is not None and any(a < b for a, b in zip(heights, previous_sample_heights)):
                issue = "HEIGHT_REGRESSION"
            else:
                previous_sample_heights = heights
                progressed = progress_heights is not None and all(a > b for a, b in zip(heights, progress_heights))
                if last_progress is None or progressed:
                    last_progress = timestamp
                if not progressed and (timestamp - last_progress).total_seconds() >= stall_seconds:
                    issue = "NO_PROGRESS"
                # Keep both last progress heights as the baseline during staggered RPC reads.
                if progress_heights is None or progressed:
                    progress_heights = heights
        if issue is not None:
            if issue != "NO_PROGRESS":
                last_progress = None
            recovery_samples = 0
            if incident != issue:
                outcome["event"] = "OPEN" if incident is None else "UPDATE"
            incident = issue
            outcome["status"] = issue
        elif incident is not None:
            recovery_samples = recovery_samples + 1 if progressed else 0
            outcome["status"] = "RECOVERING"
            outcome["recovery_samples"] = recovery_samples
            if recovery_samples == 2:
                outcome.update(status="HEALTHY", event="RECOVERED", resolved=incident)
                incident = None
        else:
            outcome["status"] = "HEALTHY" if progressed else "OBSERVING"
        timeline.append(outcome)
    if not timeline:
        raise ValueError("at least one observation is required")
    return {"stall_seconds": stall_seconds, "recovery_progress_samples": 2,
            "active_incident": incident, "observations": timeline}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--chain-id", required=True)
    parser.add_argument("--evm-chain-id", type=int, required=True)
    parser.add_argument("--stall-seconds", type=int, required=True)
    parser.add_argument("--max-sample-age-seconds", type=int)
    parser.add_argument("--expected-comet-port", type=int)
    parser.add_argument("--expected-evm-port", type=int)
    parser.add_argument("samples", type=Path, nargs="+")
    args = parser.parse_args()
    if args.stall_seconds < 1:
        parser.error("--stall-seconds must be positive")
    if args.max_sample_age_seconds is not None and args.max_sample_age_seconds < 1:
        parser.error("--max-sample-age-seconds must be positive")
    ports = (args.expected_comet_port, args.expected_evm_port)
    expected_urls = None
    if any(port is not None for port in ports):
        if not all(port is not None and 1 <= port <= 65535 for port in ports):
            parser.error("provide both expected RPC ports in the range 1–65535")
        comet_url = f"http://127.0.0.1:{args.expected_comet_port}/"
        evm_url = f"http://127.0.0.1:{args.expected_evm_port}/"
        expected_urls = {
            "comet_status": comet_url + "status",
            "comet_net_info": comet_url + "net_info",
            "evm_chain_id": evm_url,
            "evm_block_number": evm_url,
        }
    try:
        rows = [(path.stem, json.loads(path.read_text())) for path in args.samples]
        if args.max_sample_age_seconds is not None:
            latest = datetime.fromisoformat(rows[-1][1]["captured_at_utc"])
            if latest.tzinfo is None:
                raise ValueError("latest observation timestamp requires a UTC offset")
            age = (datetime.now(timezone.utc) - latest).total_seconds()
            if age < 0:
                raise ValueError("latest observation is in the future")
            if age > args.max_sample_age_seconds:
                raise ValueError("latest observation is stale")
        if expected_urls is not None:
            for name, sample in rows:
                for check, expected in expected_urls.items():
                    if sample["checks"][check].get("request_url") != expected:
                        raise ValueError(f"{name}: {check} request URL missing or mismatched")
        result = evaluate(rows, args.chain_id, args.evm_chain_id, args.stall_seconds)
    except (KeyError, OSError, TypeError, ValueError) as error:
        parser.exit(2, f"invalid observation: {error}\n")
    result["latest_capture_age_checked"] = args.max_sample_age_seconds is not None
    result["rpc_request_urls_verified"] = expected_urls is not None
    print(json.dumps(result, indent=2))
    return 1 if result["active_incident"] is not None else 0


if __name__ == "__main__":
    raise SystemExit(main())
