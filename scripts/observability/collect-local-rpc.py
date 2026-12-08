#!/usr/bin/env python3
"""Collect public status observations from a local LQC node."""

import argparse
from datetime import datetime, timezone
import json
import time
from urllib.error import HTTPError, URLError
from urllib.request import HTTPRedirectHandler, ProxyHandler, Request, build_opener

RPC_LIMIT = 4 * 1024 * 1024


class RejectRedirects(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def read_rpc(opener, request):
    started = time.perf_counter()
    try:
        with opener.open(request, timeout=2) as response:
            raw = response.read(RPC_LIMIT + 1)
        if len(raw) > RPC_LIMIT:
            raise ValueError("response too large")
        reply = json.loads(raw)
        if not isinstance(reply, dict) or "result" not in reply or reply.get("error"):
            raise ValueError("invalid JSON-RPC response")
        result = {"status": "ok", "response": reply}
    except HTTPError as exc:
        result = {"status": "http_error", "http_status": exc.code}
    except (URLError, TimeoutError, ConnectionError):
        result = {"status": "unreachable"}
    except ValueError as exc:
        result = {"status": "invalid", "error": str(exc)}
    result["latency_ms"] = round((time.perf_counter() - started) * 1000, 2)
    return result


def port(value):
    number = int(value)
    if not 1 <= number <= 65535:
        raise argparse.ArgumentTypeError("expected a TCP port")
    return number


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--comet-port", default=26657, type=port)
    parser.add_argument("--evm-port", default=8545, type=port)
    args = parser.parse_args()
    opener = build_opener(ProxyHandler({}), RejectRedirects())
    comet_url = f"http://127.0.0.1:{args.comet_port}/"
    evm_url = f"http://127.0.0.1:{args.evm_port}/"
    stamp = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
    calls = {
        "comet_status": Request(comet_url + "status"),
        "comet_net_info": Request(comet_url + "net_info"),
    }
    for name, method in (("evm_chain_id", "eth_chainId"), ("evm_block_number", "eth_blockNumber")):
        payload = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": []}).encode()
        calls[name] = Request(evm_url, data=payload, headers={"Content-Type": "application/json"})
    reads = {name: read_rpc(opener, request) for name, request in calls.items()}
    observation = {"stage": "15/15", "captured_at_utc": stamp,
                   "endpoint_scope": "IPv4 loopback", "checks": {}}
    for name, result in reads.items():
        if result["status"] == "ok":
            observation[name] = result.pop("response")
        result["request_url"] = calls[name].full_url
        observation["checks"][name] = result
    print(json.dumps(observation, indent=2))
    return 0 if all(result["status"] == "ok" for result in reads.values()) else 1


if __name__ == "__main__":
    raise SystemExit(main())
