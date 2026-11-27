// B15: hyphenation dictionaries registered through the JavaScript SDK.
//
// Swedish, Hungarian and Turkish registered from the vendored sources print
// the PDF the built-in dictionaries print -- the built-in ones from the
// optional pattern pack, the registered ones with NO pack at all (the
// module never fetches); a different dictionary for `en` overrides the
// built-in one; Polish, which has none, hyphenates once registered; and a
// malformed dictionary is refused with the reason as an ordinary, non-fatal
// error.
import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";

const [sdk, wasmPath, patternPath, sdkWithoutPack, repo] = process.argv.slice(2);
const wasm = await readFile(wasmPath);
const patterns = await readFile(patternPath);
let requests = 0;
globalThis.fetch = async () => { requests++; return new Response(new Uint8Array(patterns)); };
const withPack = await import(pathToFileURL(sdk));
const withoutPack = await import(pathToFileURL(sdkWithoutPack));
const medium = new withPack.Medium(50816, 71872, 71872);
const html = (await readFile(`${repo}/test/hyphen/registered.html`, "utf8"));
const source = async (path) => new Uint8Array(await readFile(`${repo}/test/hyphen/${path}`));

const builtin = await (await withPack.loadFrom(wasm)).engine().render(html, medium);
assert.equal(requests, 1, "the built-in render loads the pattern pack");

const nome = await withoutPack.loadFrom(wasm);
const plain = await nome.engine().render(html, medium);
assert.notDeepEqual(plain, builtin, "without the pack the three languages are not hyphenated");
const registered = await nome.config()
  .hyphenation("sv", "tex", await source("tex/hyph-sv.tex"))
  .hyphenation("hu", "dic", await source("libreoffice/hyph_hu_HU.dic"))
  .hyphenation("tr", "tex", await source("tex/hyph-tr.tex"))
  .build().render(html, medium);
assert.deepEqual(registered, builtin, "registered from their sources, the built-in PDF");
assert.equal(requests, 1, "a registered dictionary fetches nothing");

const doc = (lang, word) =>
  `<p lang="${lang}" style="font:16px monospace;width:40px;hyphens:auto">${word}</p>`;
const vowels = "a1 e1 i1 o1 u1 y1";
const english = await nome.engine().render(doc("en", "bababa"), medium);
const overridden = await nome.config().hyphenation("en", "pat", vowels).build().render(doc("en", "bababa"), medium);
assert.notDeepEqual(overridden, english, "a registered `en` overrides the built-in dictionary");
const polishPlain = await nome.engine().render(doc("pl", "bababa"), medium);
const polish = await nome.config().hyphenation("pl", "pat", vowels).build().render(doc("pl", "bababa"), medium);
assert.notDeepEqual(polish, polishPlain, "Polish hyphenates once registered");

const config = nome.config();
assert.throws(() => config.hyphenation("pl", "pat", "a12b"),
              (e) => e.fatal !== true && /two digits in a row/.test(e.message));
assert.throws(() => config.hyphenation("pl_PL", "pat", vowels), /BCP 47/);
assert.equal(nome.dead, false, "a refusal leaves the module alive");
assert.deepEqual(await config.hyphenation("pl", "pat", vowels).build().render(doc("pl", "bababa"), medium), polish);
console.log("registered dictionaries match the built-in ones without the pack, override, add a language, refuse");
