#!/usr/bin/env python3
"""Prepare one optional Noto font package from the pinned upstream files."""

import argparse
from hashlib import sha256
import json
from pathlib import Path
import re
from tempfile import TemporaryDirectory
from urllib.request import urlopen


ROOT = Path(__file__).resolve().parents[2]


def read_asset(pin, cache, name):
    if cache is None:
        with urlopen(pin["url"], timeout=60) as source:
            data = source.read(pin["bytes"] + 1)
    else:
        data = (cache / name).read_bytes()
    if len(data) != pin["bytes"] or sha256(data).hexdigest() != pin["sha256"]:
        raise ValueError(f"{name} does not match its pinned length and SHA-256")
    return data


def write_json(path, data):
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


def prepare(pack, row, license_pin, output, cache):
    filename = row["file"]
    font = read_asset(row["source"], cache, filename)
    license_text = read_asset(license_pin, cache, row["license"] + "-LICENSE")
    version = re.fullmatch(r'\{:version "([^"]+)"\}\s*', (ROOT / "version.edn").read_text())[1]
    package = "@3sln/nome-fonts-" + pack
    destination = output / ("nome-fonts-" + pack)
    if destination.exists():
        raise FileExistsError(destination)
    output.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(dir=output, prefix=".nome-font-pack-") as scratch:
        stage = Path(scratch) / destination.name
        fonts = stage / "fonts"
        fonts.mkdir(parents=True)
        (fonts / filename).write_bytes(font)
        (stage / "OFL.txt").write_bytes(license_text)
        write_json(stage / "manifest.json", {"font": row, "license": license_pin})
        write_json(stage / "package.json", {
            "name": package,
            "version": version,
            "description": "Optional " + row["family"] + " face for nome",
            "license": "OFL-1.1",
            "keywords": ["nome", "fonts", "noto", "pdf"],
            "homepage": "https://github.com/3sln/nome",
            # D1533: npm provenance (Trusted Publishing) refuses a package whose
            # repository is not the workflow's.
            "repository": {"type": "git", "url": "https://github.com/3sln/nome.git"},
            "type": "module",
            "exports": {".": "./index.mjs", "./font.css": "./font.css"},
            "files": ["index.mjs", "font.css", "fonts", "manifest.json", "OFL.txt"],
        })
        family = json.dumps(row["family"])
        (stage / "font.css").write_text(
            "@font-face {\n"
            f"  font-family: {family};\n"
            f'  src: url("./fonts/{filename}");\n'
            "  font-weight: 400;\n"
            "  font-style: normal;\n"
            "}\n", encoding="utf-8")
        (stage / "index.mjs").write_text(
            f"export const family = {family};\n"
            f'export const fontURL = new URL("./fonts/{filename}", import.meta.url);\n',
            encoding="utf-8")
        stage.rename(destination)
    return destination


def main():
    manifest = json.loads((ROOT / "release/font-packs.json").read_text(encoding="utf-8"))
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pack", choices=manifest["packs"])
    parser.add_argument("output", type=Path)
    parser.add_argument("--cache", type=Path, help="Read pinned assets from a local directory")
    args = parser.parse_args()
    row = manifest["packs"][args.pack]
    print(prepare(args.pack, row, manifest["licenses"][row["license"]], args.output, args.cache))


if __name__ == "__main__":
    main()
