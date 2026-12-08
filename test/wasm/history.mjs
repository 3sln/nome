// D1506: a render is a function of its document and config, never of what the
// instance rendered before (SPEC §7). Each document is rendered by a FRESH
// instance, then every one of them again on ONE instance, in order and then
// reversed; each must print its fresh bytes. The serial module caches the
// bundled faces an instance has been given, so a later document's resolve found
// some faces at once and deferred the rest, a second round appended the found
// ones again, and the face table -- `/Nome<i>`, `/F<i>` -- moved: the invoice
// after `threads-doc` was another PDF.
//
// argv: the SDK, the serial module, then the documents.
import { readFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { pathToFileURL } from "node:url";

const [sdk, wasmPath, ...paths] = process.argv.slice(2);
const { loadFrom, Medium } = await import(pathToFileURL(sdk));
const wasm = await readFile(wasmPath);
const A4 = new Medium(50816, 71872, 71872);
const digest = b => createHash("sha256").update(b).digest("hex").slice(0, 16);
const docs = await Promise.all(paths.map(async p => [p.split("/").slice(-2).join("/"), await readFile(p, "utf8")]));

const fresh = new Map();
for (const [name, html] of docs) fresh.set(name, digest(await (await loadFrom(wasm)).engine().render(html, A4)));
const moved = [];
let renders = 0;
for (const order of [docs, [...docs].reverse()]) {
  const one = await loadFrom(wasm);
  for (const [name, html] of order) {
    const got = digest(await one.engine().render(html, A4));
    renders++;
    if (got !== fresh.get(name)) moved.push(`${name} ${fresh.get(name)} -> ${got}`);
  }
}
if (moved.length === 0) {
  console.log(`ok   a document rendered after others on one instance prints a fresh instance's bytes -- ${docs.length} documents, ${renders} renders in two orders`);
} else {
  console.log(`FAIL a document's bytes moved with what its instance rendered before: ${moved.join("; ")}`);
  process.exit(1);
}
