import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";

// argv: the staged SDK (with `@3sln/nome-fonts-devanagari` beside it), the module,
// the fixture, the PDF a native host rendered from it with both packs, the two
// pack faces, a staged SDK with no pack packages at all, and the script-fallback
// fixture with the PDF a native host rendered from it with both packs.
const [sdk, wasmPath, htmlPath, nativePath, devanagariPath, bengaliPath, sdkWithoutPacks,
       fallbackPath, nativeFallbackPath] = process.argv.slice(2);
const {loadFrom, Medium} = await import(pathToFileURL(sdk));
const wasm = await readFile(wasmPath);
const html = await readFile(htmlPath, "utf8");
const native = new Uint8Array(await readFile(nativePath));
const devanagari = new Uint8Array(await readFile(devanagariPath));
const bengali = new Uint8Array(await readFile(bengaliPath));
const medium = new Medium(40800, 52800, 52800);
const open = async (module, configure) => {
  const config = (await module.loadFrom(wasm)).config();
  return configure(config).build();
};
const sdkModule = await import(pathToFileURL(sdk));

// Registered packs agree with the native hosts byte for byte; the Devanagari
// pack comes from its package and the Bengali one from the caller's bytes.
let requests = 0;
const withPacks = await open(sdkModule, (config) => config
  .fontPack("devanagari")
  .fontPack("bengali", () => { requests++; return bengali; }));
const first = await withPacks.render(html, medium);
assert.deepEqual(new Uint8Array(first), native, "Wasm and the native hosts print the same PDF");
assert.equal(requests, 1, "the Bengali bytes were requested once");
await withPacks.render(html, medium);
assert.equal(requests, 1, "a loaded pack is not requested again by later renders");

// D1360: text no listed family covers is drawn by the registered pack for its
// script, fetched lazily as a named family's is, and agrees with the native hosts.
let fallbackRequests = 0;
const fallbackEngine = await open(sdkModule, (config) => config
  .fontPack("devanagari")
  .fontPack("bengali", () => { fallbackRequests++; return bengali; }));
assert.deepEqual(new Uint8Array(await fallbackEngine.render(await readFile(fallbackPath, "utf8"), medium)),
                 new Uint8Array(await readFile(nativeFallbackPath)),
                 "script-driven fallback: Wasm and the native hosts print the same PDF");
assert.equal(fallbackRequests, 1, "the unnamed Bengali pack was fetched once, when its script needed it");

// Without registration nothing is requested and the catalogue is unchanged.
const plain = await (await sdkModule.loadFrom(wasm)).engine().render(html, medium);
assert.notDeepEqual(plain, first, "registered packs change the PDF");
let spied = 0;
const unused = await open(sdkModule, (config) => config.fontPack("bengali", () => { spied++; return bengali; }));
assert.deepEqual(await unused.render("<p>Latin only.</p>", medium),
                 await (await sdkModule.loadFrom(wasm)).engine().render("<p>Latin only.</p>", medium),
                 "a pack no family list reaches changes no bytes");
assert.equal(spied, 0, "a pack no family list reaches is never fetched");

// A pack nothing provides is absent: text falls back as it does without the call.
const missing = await open(sdkModule, (config) => config.fontPack("bengali", () => null).fontPack("devanagari", () => null));
assert.deepEqual(await missing.render(html, medium), plain, "an unavailable pack falls back");
const absent = await open(await import(pathToFileURL(sdkWithoutPacks)), (config) => config.fontPack("devanagari"));
assert.deepEqual(await absent.render(html, medium), plain, "an uninstalled pack package falls back");

// Bytes that are not the pinned face are refused, and the face is not kept.
const corrupt = new Uint8Array(bengali);
corrupt[corrupt.length >> 1] ^= 1;
const refused = await open(sdkModule, (config) => config.fontPack("bengali", () => corrupt));
await assert.rejects(refused.render(html, medium), /bundled-font-integrity/);
const short = await open(sdkModule, (config) => config.fontPack("bengali", () => bengali.slice(0, -1)));
await assert.rejects(short.render(html, medium), /bundled-font-integrity/);

// Only the pack names the catalogue has.
const config = (await sdkModule.loadFrom(wasm)).config();
assert.throws(() => config.fontPack("klingon"), /not a font pack/);
console.log("optional font packs match the native PDF, draw their scripts unnamed, load on demand once, and refuse corrupt, short and unknown packs");
