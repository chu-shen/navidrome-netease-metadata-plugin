#!/usr/bin/env python3
"""Package manifest.json and plugin.wasm into the Navidrome .ndp archive."""

from __future__ import annotations

import json
import zipfile
from pathlib import Path


def main() -> None:
    root = Path(__file__).resolve().parent.parent
    manifest_path = root / "manifest.json"
    wasm_path = root / "plugin.wasm"
    output = root / "dist" / "netease.ndp"

    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    if not wasm_path.is_file():
        raise SystemExit(f"missing {wasm_path}; build plugin.wasm first")

    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        archive.write(manifest_path, "manifest.json")
        archive.write(wasm_path, "plugin.wasm")

    print(f"built {output} ({output.stat().st_size} bytes), version {manifest.get('version')}")


if __name__ == "__main__":
    main()
