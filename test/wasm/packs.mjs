// B15: resource packs through the JavaScript SDK.
//
// WebAssembly is a slim build: the ten bundled dictionaries arrive either as
// the optional pattern pack (fetched when a projection first meets one of
// their languages) or as resource packs registered with `config.pack`, and
// the two print the same PDF, the second fetching nothing. A pack's fonts
// draw as `fontPack`'s do. A language no dictionary answers is named by
// `engine.missingHyphenation`. A malformed pack is refused, non-fatally.
import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";

const [sdk, wasmPath, patternPath, sdkWithoutPack, repo, packs] = process.argv.slice(2);
const wasm = await readFile(wasmPath);
const patterns = await readFile(patternPath);
let requests = 0;
globalThis.fetch = async () => { requests++; return new Response(new Uint8Array(patterns)); };
const withPack = await import(pathToFileURL(sdk));
const withoutPack = await import(pathToFileURL(sdkWithoutPack));
const medium = new withPack.Medium(50816, 71872, 71872);
const html = await readFile(`${repo}/test/hyphen/bundled.html`, "utf8");
const pack = async (name) => new Uint8Array(await readFile(`${packs}/nome-pack-${name}.nomepack`));

const fetched = await (await withPack.loadFrom(wasm)).engine().render(html, medium);
assert.equal(requests, 1, "the bundled languages load the pattern pack");

const nome = await withoutPack.loadFrom(wasm);
const bare = nome.engine();
const plain = await bare.render(html, medium);
assert.notDeepEqual(plain, fetched, "without either, the ten languages do not hyphenate");
assert.equal(bare.missingHyphenation, "de, de-ch, fr, es, it, nl, pt, da, sv, hu, tr",
             "and the engine names them");
const bundled = await nome.config().pack(await pack("hyphenation-bundled")).build().render(html, medium);
assert.deepEqual(bundled, fetched, "the bundled pack prints the pattern pack's PDF");
let config = nome.config();
for (const lang of ["da", "de", "es", "fr", "hu", "it", "nl", "pt", "sv", "tr"]) {
  config = config.pack(await pack("hyphenation-" + lang));
}
const engine = config.build();
assert.deepEqual(await engine.render(html, medium), fetched, "and so do the ten one-language packs");
assert.equal(engine.missingHyphenation, "", "with nothing missing");
assert.equal(requests, 1, "a registered pack fetches nothing");

const polish = nome.engine();
await polish.render(`<p lang="pl" style="hyphens:auto">konstantynopolitańczykowianeczka</p>`, medium);
assert.equal(polish.missingHyphenation, "pl", "Polish has no dictionary and is named");

// A pack of the Devanagari and Bengali faces draws as `fontPack` does.
const enc = new TextEncoder();
const entry = (kind, key, data) => {
  const k = enc.encode(key);
  const out = new Uint8Array(2 + k.length + 1 + 4 + data.length);
  out[0] = kind; out[1] = k.length; out.set(k, 2);
  const n = data.length, at = 3 + k.length;
  out[at] = n >>> 24; out[at + 1] = (n >>> 16) & 255; out[at + 2] = (n >>> 8) & 255; out[at + 3] = n & 255;
  out.set(data, at + 4);
  return out;
};
const fonts = [["devanagari", "NotoSansDevanagari-Regular.ttf"], ["bengali", "NotoSansBengali-Regular.ttf"]];
const parts = [enc.encode("NOMEPACK"), Uint8Array.of(1, 4), enc.encode("test"), Uint8Array.of(0, 2)];
for (const [name, file] of fonts) {
  parts.push(entry(2, name, new Uint8Array(await readFile(`${repo}/test/fonts/${file}`))));
}
const fontPack = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
parts.reduce((at, p) => { fontPack.set(p, at); return at + p.length; }, 0);
const page = await readFile(`${repo}/test/fonts/packs.html`, "utf8");
// Each in a module of its own: a face loads once per module.
let viaFontPack = (await withoutPack.loadFrom(wasm)).config();
for (const [name, file] of fonts) viaFontPack = viaFontPack.fontPack(name, new Uint8Array(await readFile(`${repo}/test/fonts/${file}`)));
const expected = await viaFontPack.build().render(page, medium);
assert.deepEqual(await (await withoutPack.loadFrom(wasm)).config().pack(fontPack).build().render(page, medium), expected,
                 "a resource pack's faces draw as font packs do");

const refused = nome.config();
assert.throws(() => refused.pack(fontPack.slice(0, -1)), (e) => e.fatal !== true && /resource pack/.test(e.message));
const flipped = fontPack.slice();
flipped[flipped.length >> 1] ^= 1;
assert.throws(() => refused.pack(flipped), /pinned face/);
assert.equal(nome.dead, false, "a refusal leaves the module alive");
// B14/B15: a Lao word list, registered or from its pack, breaks a Lao run;
// without one the engine names the script's language.
const laoPage = `<style>p{width:1px}</style><p lang="lo">ເຈົ້າເວົ້າພາສາອັງກິດໄດ້ບໍ່</p>`;
const laoWords = new Uint8Array(await readFile(`${repo}/test/segment/laodict.txt`));
const unsegmented = nome.engine();
const laoPlain = await unsegmented.render(laoPage, medium);
assert.equal(unsegmented.missingSegmentation, "lo", "an unsegmented Lao run is named");
const segmented = nome.config().segmentation("lo", "icu", laoWords).build();
const laoBroken = await segmented.render(laoPage, medium);
assert.notDeepEqual(laoBroken, laoPlain, "a registered word list breaks the run");
assert.equal(segmented.missingSegmentation, "", "and nothing is missing");
assert.deepEqual(await nome.config().pack(await pack("segmentation-lo")).build().render(laoPage, medium), laoBroken,
                 "the segmentation-lo pack breaks it the same way");
assert.throws(() => nome.config().segmentation("lo", "dic", laoWords), (e) => e.fatal !== true && /segmentation dictionary `lo`/.test(e.message));
console.log("resource packs: bundled and one-language packs print the pattern pack's PDF, fonts, missing languages, refusals, word lists");
