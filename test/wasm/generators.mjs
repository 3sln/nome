// BG3b (D1706): generators through the JavaScript SDK, in the words `bb
// limits`, `bb capi` and `bb pod` use for the other hosts. The SDK owns the
// loop and the row source (an iterator or async iterator whose `next(want)`
// answers chunks); the module charges each chunk and answers `want`.
//
// The rows as a generator are the rows as a declarative shadow root, byte for
// byte (two renders, 300 rows in chunks of `want`: 16 pulls); an async
// generator function's rows are the same bytes; a failing next (chunk 2),
// open and close is `generator-failed` (kind refused) naming the tag and the
// place, the thrown error its `cause`, and close ran once (never for a source
// that failed to open); `generated-bytes` 2000 and `work` 1 refuse by name
// (a trap, as every limit in the module: a fresh instance each) with close run.
import {readFile} from "node:fs/promises";
import {pathToFileURL} from "node:url";

const [sdkPath, wasmPath] = process.argv.slice(2);
const sdk = await import(pathToFileURL(sdkPath));
const wasm = await readFile(wasmPath);
const medium = new sdk.Medium(19200, 12800, 16000);
const HEAD = "<style>table{border-collapse:collapse;width:100%}td{padding:1px 4px}td.n{text-align:right}tr:nth-child(even) td{background:#eee}</style><table><thead><tr><th>Account</th><th>FY</th></tr></thead><tbody>";
const TAIL = "</tbody></table>";
const row = (i) => `<tr><td>Account ${i}</td><td class="n">${i * 37 % 1000}</td></tr>`;
const doc = (body) => `<!doctype html><html lang="en"><head><title>Ledger</title></head><body><h1>Report</h1>${body}<p>End.</p></body></html>`;

let log;
const ledger = (plan) => () => {
  log.opens++;
  if (plan.failOpen) throw new Error("no connection");
  let at = 0, calls = 0;
  return {
    head: HEAD, tail: TAIL,
    rows: {
      next(want) {
        log.nexts++;
        if (calls++ === plan.failAt) throw new Error("cursor lost");
        if (plan.endless) return { value: "" };
        if (at >= plan.n) return { done: true };
        let s = "";
        for (let k = 0; k < want && at < plan.n; k++) s += row(at++);
        return { value: s };
      },
      close() { log.closes++; if (plan.failClose) throw new Error("close refused"); },
    },
  };
};
const engine = (nome, plan, limit) => {
  const c = nome.config().setting("pdf-ua", "no");
  if (limit) c.limit(limit[0], limit[1]);
  if (plan) c.generator("x-ledger", ledger(plan), { token: "ledger@1" });
  return c.build();
};
const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
const words = [];

const nome = await sdk.loadFrom(wasm);
const want = await engine(nome, null).render(doc(`<x-ledger><template shadowrootmode="open">${HEAD}${Array.from({ length: 300 }, (_, i) => row(i)).join("")}${TAIL}</template></x-ledger>`), medium);
log = { opens: 0, nexts: 0, closes: 0 };
const ge = engine(nome, { n: 300 });
const a = await ge.render(doc("<x-ledger></x-ledger>"), medium);
const b = await ge.render(doc("<x-ledger></x-ledger>"), medium);
words.push(same(want, a) && same(want, b) && log.closes === 2 ? `same(nexts=${log.nexts})` : "differs");

const word = async (label, place, cause, plan, wantCloses, limit) => {
  log = { opens: 0, nexts: 0, closes: 0 };
  const inst = limit ? await sdk.loadFrom(wasm) : nome;
  let w = label;
  try { await engine(inst, plan, limit).render(doc("<x-ledger></x-ledger>"), medium); w += ":no-error:"; }
  catch (e) {
    w += `:${e.kind}:${e.code}`;
    if (place && e.message.includes(place)) w += ":named";
    if (cause && e.cause?.message === cause) w += ":cause";
  }
  w += `:closes=${log.closes}`;
  if (log.closes !== wantCloses) w += "(wrong)";
  words.push(w);
};
await word("next", "the generator for <x-ledger> failed at chunk 2: cursor lost", "cursor lost", { n: 300, failAt: 2 }, 1);
await word("open", "the generator for <x-ledger> failed opening: no connection", "no connection", { n: 300, failOpen: true }, 0);
await word("close", "the generator for <x-ledger> failed closing: close refused", "close refused", { n: 300, failClose: true }, 1);
await word("bytes", null, null, { n: 300 }, 1, ["generated-bytes", 2000]);
await word("gas", null, null, { n: 0, endless: true }, 1, ["work", 1]);

// An async generator function's rows: the same bytes (its first `next`
// starts it, so `want` reaches it from the second chunk on, through `yield`).
const asyncRows = nome.config().setting("pdf-ua", "no").generator("x-ledger", async () => ({
  head: HEAD, tail: TAIL,
  rows: (async function* () {
    let at = 0, want = 48;
    while (at < 300) {
      let s = "";
      for (let k = 0; k < want && at < 300; k++) s += row(at++);
      want = (yield s) ?? want;
    }
  })(),
})).build();
words.push(same(want, await asyncRows.render(doc("<x-ledger></x-ledger>"), medium)) ? "async-same" : "async-differs");

const got = words.join(" ");
const expect = "same(nexts=16) next:refused:generator-failed:named:cause:closes=1 open:refused:generator-failed:named:cause:closes=0 close:refused:generator-failed:named:cause:closes=1 bytes:limit:generated-bytes:closes=1 gas:limit:work:closes=1 async-same";
if (got !== expect) { console.log(`FAIL generators through the SDK\n    got:  ${got}\n    want: ${expect}`); process.exit(1); }
console.log("generators through the SDK: its rows as DSD (sync and async iterators); failures with their cause, limits by name, close once");

// Cross a real window boundary with a deferred, replayable source.
const sheet = "<!doctype html><style>@page{size:440px 450px;margin:30px;@bottom-right{content:counter(page) '/' counter(pages)}}body{page:ledger;margin:0}x-ledger{display:block}</style>";
const frame = HEAD.replace("text-align:right", "text-align: right").replace("<tbody>", "<tfoot><tr><td>Total</td><td>All</td></tr></tfoot><tbody>");
const source = sheet + "<x-ledger></x-ledger>";
const paper = new sdk.Medium(440*64, 450*64, 450*64);
let opens = 0, closes = 0;
const hints = new Set();
const fresh = await sdk.loadFrom(wasm);
const asyncLedger = fresh.config().generator("x-ledger", async () => {
  opens++;
  let at = 0;
  return { head: frame, tail: TAIL, rows: {
    async next(want) {
      hints.add(want);
      if (at === 2300) return { done: true };
      let value = "";
      for (let i = 0; i < want && at < 2300; i++) value += row(at++);
      return { value };
    },
    async close() { closes++; }
  } };
}, { replayable: true }).build();
const pulled = await asyncLedger.render(source, paper);
const allRows = Array.from({ length: 2300 }, (_, i) => row(i)).join("");
const reference = await fresh.config().build().render(source.replace("</x-ledger>",
  `<template shadowrootmode="open">${frame}${allRows}${TAIL}</template></x-ledger>`), paper);
if (opens !== closes || hints.size < 2 || !same(reference, pulled))
  throw Error(`windowed async ledger: ${opens} opens, ${closes} closes, hints ${[...hints]}, bytes ${pulled.length}/${reference.length}`);

// D1827 (B37): the same source answering other rows on its third open (the
// write pass). The module holds the windowed file until the SDK takes it, so
// the change it detects at the end of the stream declines and the SDK drains
// a fourth open: the literal rows' bytes, through render and renderTo alike,
// never the changed rows mixed into the counted pages.
for (const entry of ["render", "renderTo"]) {
  let changedOpens = 0, changedCloses = 0;
  const changing = (await sdk.loadFrom(wasm)).config().generator("x-ledger", async () => {
    const open = ++changedOpens;
    let at = 0;
    return { head: frame, tail: TAIL, rows: {
      async next(want) {
        if (at === 2300) return { done: true };
        let value = "";
        for (let i = 0; i < want && at < 2300; i++, at++)
          value += open === 3 && at === 2200 ? row(at).replace("Account", "Changed") : row(at);
        return { value };
      },
      async close() { changedCloses++; }
    } };
  }, { replayable: true }).build();
  let got;
  if (entry === "render") got = await changing.render(source, paper);
  else {
    const parts = [];
    await changing.renderTo(source, paper, (b) => { parts.push(b.slice()); });
    got = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let o = 0;
    for (const p of parts) { got.set(p, o); o += p.length; }
  }
  if (changedOpens !== 4 || changedCloses !== 4 || !same(reference, got))
    throw Error(`changed-on-replay ${entry}: ${changedOpens} opens, ${changedCloses} closes, bytes ${got.length}/${reference.length}`);
}
console.log("a replayable source that changes on its write pass falls back to its rows (render and renderTo), never a mixed file");
