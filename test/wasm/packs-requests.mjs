// D1462: the WebAssembly SDK's `Packs`, driven by the native drivers' knobs
// (NOME_PACK_MODE, NOME_PACK_HOOK, NOME_PACK_MIRRORS, NOME_PACK_CACHE,
// NOME_PACK_CATALOGUE, NOME_PACK_LOG, NOME_HYPHENATION, NOME_FONT_PACKS) so
// `bb packs` compares its PDF and its hook calls, statuses, events and notes
// with the four native hosts'. The PDF goes to standard output as bytes.
//
// argv: the SDK module, the WebAssembly module, the fixture.
import {readFile, writeFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";
import {join} from "node:path";

const [sdkPath, wasmPath, htmlPath] = process.argv.slice(2);
const sdk = await import(pathToFileURL(sdkPath));
const env = process.env;
const nome = await sdk.loadFrom(await readFile(wasmPath));
const config = nome.config();
config.baseURL("https://packs.test/");
for (const spec of (env.NOME_HYPHENATION ?? "").split(";")) {
  const eq = spec.indexOf("="), colon = spec.indexOf(":");
  if (eq > 0 && colon > eq) config.hyphenation(spec.slice(0, eq), spec.slice(eq + 1, colon), await readFile(spec.slice(colon + 1)));
}
for (const spec of (env.NOME_FONT_PACKS ?? "").split(";")) {
  const eq = spec.indexOf("=");
  if (eq > 0) config.fontPack(spec.slice(0, eq), new Uint8Array(await readFile(spec.slice(eq + 1))));
}
// D1488: the job settings and the embedder's own intent, as the drivers read them.
for (const spec of (env.NOME_JOB_SETTINGS ?? "").split(";")) {
  const eq = spec.indexOf("=");
  if (eq > 0) config.setting(spec.slice(0, eq), spec.slice(eq + 1));
}
if (env.NOME_OUTPUT_INTENT) config.outputIntent(new Uint8Array(await readFile(env.NOME_OUTPUT_INTENT)));
const log = [];
const mode = {never: sdk.Packs.NEVER, cache: sdk.Packs.CACHE, auto: sdk.Packs.AUTO}[env.NOME_PACK_MODE];
let packs = null;
if (mode) {
  packs = new sdk.Packs().mode(mode).fetcher(sdk.Packs.httpFetcher())
    .cache(env.NOME_PACK_CACHE ? sdk.nodePackCache(env.NOME_PACK_CACHE) : null)
    .required(env.NOME_PACK_REQUIRED === "1")
    .cacheLimit(Number(env.NOME_PACK_CACHE_LIMIT || 0));
  if (env.NOME_PACK_MIRRORS) packs.mirrors(env.NOME_PACK_MIRRORS.split(","), true);
  if (env.NOME_PACK_CATALOGUE) packs.catalogue(new Uint8Array(await readFile(env.NOME_PACK_CATALOGUE)));
  const hook = env.NOME_PACK_HOOK ?? "";
  if (hook !== "" && hook !== "none") {
    packs.onPackNeeded(async (r) => {
      log.push(`hook ${r.pack} ${r.kind} ${r.tag} ${r.want} ${r.bytes} ${r.licence} ${r.redistributable} ${r.urls.length}`);
      if (hook === "fetch") return {action: "fetch"};
      if (hook === "decline") return {action: "decline"};
      if (hook.startsWith("provide:")) {
        const data = await readFile(join(hook.slice(8), r.sha256)).catch(() => new Uint8Array(0));
        return {action: "provide", data: new Uint8Array(data)};
      }
      if (hook.startsWith("source:")) {
        // D1488: the same file as a Blob: a size, then its bytes.
        const data = await readFile(join(hook.slice(7), r.sha256)).catch(() => new Uint8Array(0));
        return {action: "provide", data: new Blob([data])};
      }
      return {action: "defer"};
    });
  }
  packs.onPackStatus((s) => log.push(`status ${s.pack} ${sdk.Packs.stateName(s.state)} ${s.source}`));
  packs.onPackEvent((e) => { if (e.kind !== 2) log.push(`event ${e.kind} ${e.pack} ${e.mirror}`); return false; });
  config.packs(packs);
}
let pdf;
try {
  pdf = await config.build().render(await readFile(htmlPath, "utf8"), new sdk.Medium(40800, 52800, 52800));
} finally {
  // D1488: a refused render still leaves its pack log.
  if (packs) for (const n of packs.takeNotes()) log.push("note " + n);
  // D1483: what the render's requests came to (`bb packs` reads these two).
  if (packs) log.push("summary " + packs.summary(), "json " + packs.statusJson());
  if (env.NOME_PACK_LOG) await writeFile(env.NOME_PACK_LOG, log.join("\n") + "\n");
}
process.stdout.write(pdf);
