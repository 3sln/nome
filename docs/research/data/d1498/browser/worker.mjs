import { loadFrom, Medium } from "./nome.mjs";
const hex = async b => Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", b))).slice(0, 8).map(x => x.toString(16).padStart(2, "0")).join("");
try {
  const serial = new Uint8Array(await (await fetch("nome.wasm")).arrayBuffer());
  const threaded = new Uint8Array(await (await fetch("nome-threads.wasm")).arrayBuffer());
  const html = await (await fetch("invoice.html")).text();
  const m = new Medium(50816, 71872, 71872);
  const t = await loadFrom(serial, { threads: 4, threadsModule: threaded });
  const t0 = performance.now();
  const a = await t.engine().render(html, m);
  const ms = Math.round(performance.now() - t0);
  const check = t.threads > 1 ? t._threadsCheck(64, -1, -1, 3) : 0;
  const s = await loadFrom(serial);
  const b = await s.engine().render(html, m);
  const ha = await hex(a), hb = await hex(b);
  postMessage(`threads=${t.threads} fallback="${t.threadsFallback}" spread=${check} threaded=${ha} serial=${hb} same=${ha === hb} ms=${ms}`);
} catch (e) { postMessage(`error ${e.stack}`); }
