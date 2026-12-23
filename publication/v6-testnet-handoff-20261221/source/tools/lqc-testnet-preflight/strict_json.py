"""Strict JSON decoding for security-sensitive TEST configuration inputs."""

from __future__ import annotations

import json
from typing import Any


def _unique_members(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    result: dict[str, Any] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON member: {key}")
        result[key] = value
    return result


def loads(data: str | bytes | bytearray) -> Any:
    """Decode JSON while rejecting duplicate object keys at every depth."""
    return json.loads(data, object_pairs_hook=_unique_members)
