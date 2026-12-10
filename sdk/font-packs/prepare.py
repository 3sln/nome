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


AUTHOR = "raystubbs (https://github.com/raystubbs)"


def readme(package, pack, row):
    """The package's own README (D1595; emon's sidecar npm packages each have one)."""
    return (
        f"# {package}\n\n"
        f"{row['family']} (`{row['file']}`), unmodified, for [nome](https://github.com/3sln/nome)'s\n"
        "WebAssembly build, `@3sln/nome`:\n\n"
        f"    npm install @3sln/nome {package}\n\n"
        f"`config.fontPack(\"{pack}\")` registers the family; nome reads the face from this package when a\n"
        "document first needs it (\"Optional Noto font packages\" in the repository's docs/fonts.md).\n\n"
        "Without nome, `index.mjs` exports `family` and `fontURL` (the face's URL), and `font.css` is an\n"
        "`@font-face` rule for it.\n\n"
        "| File | |\n|---|---|\n"
        f"| `fonts/{row['file']}` | the face, byte for byte the pinned upstream file (`manifest.json`: URL, length, SHA-256) |\n"
        "| `index.mjs`, `font.css` | nome's, MIT (`LICENSE`) |\n"
        "| `OFL.txt` | the face's licence, the SIL Open Font License 1.1 |\n\n"
        "The package's version is nome's version, not the font's; `manifest.json` names the upstream file it holds.\n")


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
        # D1595: index.mjs and font.css are nome's (MIT); the face is the OFL's.
        (stage / "LICENSE").write_bytes((ROOT / "LICENSE").read_bytes())
        (stage / "README.md").write_text(readme(package, pack, row), encoding="utf-8")
        write_json(stage / "manifest.json", {"font": row, "license": license_pin})
        # D1595: the fields follow emon's npm manifests (its
        # release/pkg/pdfium-wasm/package.json: an SPDX expression of what the
        # package holds, author, homepage, repository with directory, bugs,
        # public access).
        write_json(stage / "package.json", {
            "name": package,
            "version": version,
            "description": "Optional " + row["family"] + " face for nome",
            "license": "MIT AND OFL-1.1",
            "keywords": ["nome", "fonts", "noto", "pdf"],
            "author": AUTHOR,
            "homepage": "https://github.com/3sln/nome#readme",
            # D1533: npm provenance (Trusted Publishing) refuses a package whose
            # repository is not the workflow's.
            "repository": {"type": "git", "url": "git+https://github.com/3sln/nome.git", "directory": "sdk/font-packs"},
            "bugs": {"url": "https://github.com/3sln/nome/issues"},
            "type": "module",
            "exports": {".": "./index.mjs", "./font.css": "./font.css"},
            "files": ["index.mjs", "font.css", "fonts", "manifest.json", "OFL.txt", "LICENSE", "README.md"],
            "publishConfig": {"access": "public"},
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
