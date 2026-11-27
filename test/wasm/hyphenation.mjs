import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";

const [sdk, wasmPath, patternPath, sdkWithoutPack] = process.argv.slice(2);
const {loadFrom, Medium} = await import(pathToFileURL(sdk));
const wasm = await readFile(wasmPath);
const patterns = await readFile(patternPath);
const open = async () => (await loadFrom(wasm)).engine();
const engine = await open();
const medium = new Medium(50816, 71872, 71872);
let requests = 0;
let corrupt = false;
globalThis.fetch = async (source) => {
  assert.equal(String(source), "https://patterns.invalid/patterns.bin");
  requests++;
  const data = new Uint8Array(patterns);
  if (corrupt) data[100] ^= 1;
  return new Response(data);
};

function document(language, word, mode) {
  return `<p lang="${language}" style="font:16px monospace;width:80px;hyphens:${mode}">${word}</p>`;
}

const english = document("en", "hyphenation", "auto");
const french = document("fr", "internationalisation", "auto");
const frenchManual = document("fr", "internationalisation", "manual");
await engine.render(english, medium);
const manual = await engine.render(frenchManual, medium);
assert.equal(requests, 0, "English and manual hyphenation need no extra patterns");

const [first, second] = await Promise.all([
  engine.render(french, medium),
  engine.render(french, medium),
]);
assert.notDeepEqual(first, manual, "French patterns change line breaks");
assert.deepEqual(second, first, "concurrent projections use the same patterns");
assert.equal(requests, 1, "concurrent French renders share one fetch");

const languages = [
  ["da", "arbejdsplads"],
  ["de-DE", "DONAUDAMPFSCHIFFFAHRT"],
  ["es", "extraordinario"],
  ["it", "organizzazione"],
  ["nl", "waterleiding"],
  ["pt-BR", "extraordinário"],
  ["sv", "järnvägsstation"],
  ["hu", "asszonyokkal"],
  ["tr", "GELİŞTİRİLEMEDİ"],
];
for (const [language, word] of languages) {
  assert.notDeepEqual(await engine.render(document(language, word, "auto"), medium),
                      await engine.render(document(language, word, "manual"), medium), language);
}
assert.equal(requests, 1, "the loaded pack serves all ten languages");

const retry = await open();
corrupt = true;
await assert.rejects(retry.render(french, medium), /hyphenation-pack-integrity/);
corrupt = false;
assert.deepEqual(await retry.render(french, medium), first);
assert.equal(requests, 3, "replacement bytes reload after a rejected fetch");
const fallback = await import(pathToFileURL(sdkWithoutPack));
const withoutPack = (await fallback.loadFrom(wasm)).engine();
assert.deepEqual(await withoutPack.render(french, medium), manual);
assert.equal(requests, 3, "an unavailable pack requests no bytes");
console.log("optional pattern data loads once, supports ten languages and rejects corrupted bytes");
