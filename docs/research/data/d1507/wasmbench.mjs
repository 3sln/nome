// node wasmbench.mjs <repo> <wasmdir> <docdir...-names> : serial vs threaded Wasm in Node, interleaved.
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
const [repo, wdir, S, rounds, ...names] = process.argv.slice(2);
const { load, loadFrom, Medium } = await import(`${repo}/sdk/js/nome.mjs`);
const serial = readFileSync(`${wdir}/wasm/nome.wasm`), threaded = readFileSync(`${wdir}/wasm/nome-threads.wasm`);
const M = new Medium(40800, 52800, 52800);
const digest = b => createHash("sha256").update(b).digest("hex").slice(0, 16);
const counts = [0, 2, 4, 8];
const med = a => { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; };
for (const name of names) {
  const html = readFileSync(`${S}/wl/${name}/doc0.html`, "utf8");
  const inst = {};
  for (const k of counts) {
    inst[k] = k === 0 ? await loadFrom(serial) : await loadFrom(serial, { threads: k, threadsModule: threaded });
    if (k && inst[k].threadsFallback) console.log(`FALLBACK ${k}: ${inst[k].threadsFallback}`);
  }
  const res = {}; const hashes = new Set();
  for (let r = -1; r < +rounds; r++) {
    for (const k of (r % 2 === 0 ? counts : [...counts].reverse())) {
      const t = performance.now();
      const pdf = await inst[k].engine().render(html, M);
      const w = (performance.now() - t) / 1000;
      hashes.add(digest(pdf));
      if (r >= 0) (res[k] ??= []).push(w);
    }
  }
  console.log(JSON.stringify({ name, hashes: hashes.size, wall: Object.fromEntries(counts.map(k => [k, { min: Math.min(...res[k]), med: med(res[k]), all: res[k].map(x => +x.toFixed(3)) }])) }));
  for (const k of counts) if (k) inst[k].terminate?.();
}
process.exit(0);
