#!/usr/bin/env python3
"""Exercise collector and evaluator against disposable loopback HTTP fixtures."""

import copy
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from threading import Thread

ROOT = Path(__file__).resolve().parent


@contextmanager
def endpoint(redirect=None):
    requests = []

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            requests.append(self.path)
            if redirect:
                self.send_response(302)
                self.send_header("Location", redirect)
                self.end_headers()
                return
            self.reply({"node_info": {"id": "fixture-v1", "network": "lqc-test"},
                        "sync_info": {"latest_block_height": "6", "catching_up": False}})

        def do_POST(self):
            method = json.loads(self.rfile.read(int(self.headers["Content-Length"])))["method"]
            requests.append(method)
            self.reply({"eth_chainId": "0x2", "eth_blockNumber": "0x6"}[method])

        def reply(self, result):
            self.send_response(200)
            self.end_headers()
            self.wfile.write(json.dumps({"result": result}).encode())

    with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
        thread = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05})
        thread.start()
        try:
            yield server.server_port, requests
        finally:
            server.shutdown()
            thread.join()


def run(script, *args):
    return subprocess.run([sys.executable, str(ROOT / script), *map(str, args)],
                          capture_output=True, text=True, check=False)


def collect(comet, evm, code=0):
    p = run("collect-local-rpc.py", "--comet-port", comet, "--evm-port", evm)
    assert p.returncode == code, p
    return json.loads(p.stdout)


def evaluate(sample, *ports):
    with tempfile.TemporaryDirectory() as directory:
        file = Path(directory) / "capture.json"
        file.write_text(json.dumps(sample))
        return run("evaluate-observation.py", "--chain-id", "lqc-test", "--evm-chain-id", 2,
                   "--stall-seconds", 6, *ports, file)


with endpoint() as (comet, _), endpoint() as (evm, _), endpoint() as (other, other_requests):
    ports = ("--expected-comet-port", comet, "--expected-evm-port", evm)
    accepted = collect(comet, evm)
    assert len(accepted["checks"]) == 4
    good = evaluate(accepted, *ports)
    assert good.returncode == 0 and json.loads(good.stdout)["rpc_request_urls_verified"] is True, good
    print("PASS approved pair: all four request URLs match")

    wrong = evaluate(collect(comet, other), *ports)
    assert wrong.returncode == 2 and "evm_chain_id request URL missing or mismatched" in wrong.stderr, wrong
    assert not wrong.stdout
    print("PASS other same-chain EVM port rejected before health classification")

    one_wrong = copy.deepcopy(accepted)
    one_wrong["checks"]["evm_block_number"]["request_url"] = f"http://127.0.0.1:{other}/"
    refused = evaluate(one_wrong, *ports)
    assert refused.returncode == 2 and "evm_block_number request URL missing or mismatched" in refused.stderr
    print("PASS mixed EVM methods rejected")

    legacy = copy.deepcopy(accepted)
    for result in legacy["checks"].values():
        del result["request_url"]
    assert evaluate(legacy, *ports).returncode == 2
    historical = evaluate(legacy)
    assert historical.returncode == 0 and json.loads(historical.stdout)["rpc_request_urls_verified"] is False
    print("PASS old snapshots remain replayable and strict verification rejects missing URLs")

    assert evaluate(accepted, *ports[:2]).returncode == 2
    assert evaluate(accepted, *ports[:3], 65536).returncode == 2
    print("PASS incomplete and invalid expected ports rejected")

    before = list(other_requests)
    with endpoint(redirect=f"http://127.0.0.1:{other}/unexpected") as (redirect, _):
        blocked = collect(redirect, evm, code=1)
        assert blocked["checks"]["comet_status"]["status"] == "http_error"
        assert blocked["checks"]["comet_status"]["http_status"] == 302
        assert other_requests == before
    print("PASS redirect refused without contacting its target")
