#!/usr/bin/env python3
"""Compare three local files with SHA-256 digests recorded separately."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import sys

ROLES = ("binary", "config", "genesis")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for role in ROLES:
        parser.add_argument(f"--{role}", required=True, type=Path)
        parser.add_argument(f"--{role}-sha256", required=True)
    args = parser.parse_args()

    expected = {role: getattr(args, f"{role}_sha256") for role in ROLES}
    invalid = [role for role, digest in expected.items()
               if re.fullmatch(r"[0-9a-fA-F]{64}", digest) is None]
    if invalid:
        print(json.dumps({"status": "INVALID_EXPECTED_DIGEST", "roles": invalid}))
        return 2

    files = {}
    for role in ROLES:
        wanted = expected[role].lower()
        try:
            with getattr(args, role).open("rb") as artifact:
                actual = hashlib.file_digest(artifact, "sha256").hexdigest()
        except OSError as error:
            files[role] = {"status": "UNREADABLE", "expected": wanted,
                           "error": error.strerror}
            continue
        files[role] = {"status": "MATCH" if wanted == actual else "MISMATCH",
                       "expected": wanted, "actual": actual}

    if any(entry["status"] == "UNREADABLE" for entry in files.values()):
        status, code = "UNREADABLE", 2
    elif any(entry["status"] == "MISMATCH" for entry in files.values()):
        status, code = "MISMATCH", 1
    else:
        status, code = "HASHES_MATCH", 0
    print(json.dumps({"scope": "file_sha256_only", "status": status, "files": files},
                     indent=2))
    return code


if __name__ == "__main__":
    sys.exit(main())
