// `bb wasm`'s scene arm (VT2): the JavaScript SDK's `Scene` over the module.
//
//   node kin/scripts/wasm-scenes.mjs <sdk/js/nome.mjs> <nome.wasm> <test/vt>
//
// TWO CHECKS. Every `bb vt` fixture is run the way the drivers' scene stage
// runs it -- diagnostics, canonical form or refusal, the batch, each frame
// again on its own, the diagnostics a frame added -- and the text must be the
// fixture's expect.txt to the byte, which makes the Wasm arm the fifth host
// `bb vt` holds identical. Then the SDK's own surface: errors are answers
// (a bad time, a refused timeline: `code` set, the instance alive), the
// iterator's shared frames and cancellation (leaving the loop, a callback
// answering true, an aborted signal), frame settings, `drop`, and the loads
// fetched through the engine's resolvers in rounds.
import { readFileSync, existsSync, readdirSync } from "node:fs";
import { join } from "node:path";
const [, , sdk, wasm, dir] = process.argv;
const { load, Time } = await import(sdk);
const nome = await load(wasm);
const diff = (a, b) => {
  const x = a.split("\n"), y = b.split("\n");
  const out = [];
  for (let i = 0; i < Math.max(x.length, y.length) && out.length < 8; i++)
    if (x[i] !== y[i]) out.push(`    want: ${x[i] ?? ""}\n    got:  ${y[i] ?? ""}`);
  return out.join("\n");
};
let passed = 0;
const fnv64 = (b) => { let h = 14695981039346656037n; for (const c of b) { h ^= BigInt(c); h = (h * 1099511628211n) & 0xffffffffffffffffn; } return h.toString(16).padStart(16, "0"); };
let fails = 0;
for (const name of readdirSync(dir).sort()) {
  const f = join(dir, name);
  if (!existsSync(join(f, "expect.txt"))) continue;
  const args = readFileSync(join(f, "args"), "utf8").trim().split(/\s+/);
  const opt = { at: "", base: "", root: "", frame: {} };
  for (const a of args) {
    const [k, ...v] = a.slice(2).split("="); const val = v.join("=");
    if (k === "frame-setting") { const [n, ...w] = val.split("="); opt.frame[n] = w.join("="); } else opt[k] = val;
  }
  const cfg = nome.config();
  if (existsSync(join(f, "settings"))) for (const s of readFileSync(join(f, "settings"), "utf8").trim().split(";")) { const [n, ...v] = s.split("="); cfg.setting(n, v.join("=")); }
  if (opt.base) cfg.baseURL(opt.base);
  if (opt.root) cfg.resolver(opt.base.slice(0, opt.base.indexOf(":")), (u) => {
    const rel = u.startsWith(opt.base) ? u.slice(opt.base.length) : "";
    if (rel === "" || rel.includes("..")) return null;
    try { return new Uint8Array(readFileSync(join(opt.root, rel))); } catch { return null; }
  });
  const eng = cfg.build();
  const tlPath = join(f, "timeline.json");
  const tl = existsSync(tlPath) ? readFileSync(tlPath, "utf8") : undefined;
  let out = "";
  const sc = await eng.scene(readFileSync(join(f, "base.html"), "utf8"), tl);
  let said = 0;
  const diags = () => { const ds = sc.diagnostics(); for (const d of ds.slice(said)) out += `diag ${d.severity} ${d.name} ${d.cue} ${d.pointer} ${d.line} ${d.col} ${d.message}\n`; said = ds.length; };
  diags();
  run: {
    try { const c = sc.canonical(); const b = new TextEncoder().encode(c); out += `canonical ${b.length} ${fnv64(b)}\n`; }
    catch (e) { if (e.fatal) throw e; out += `refused ${e.message}\n`; break run; }
    const times = opt.at.split(",").filter((t) => t !== "").map((t) => nome.time(t));
    const frames = [];
    try { await sc.renderFrames(times, opt.frame, (i, fr) => { frames[i] = fr; }); }
    catch (e) { if (e.fatal) throw e; out += `refused ${e.message}\n`; break run; }
    for (let i = 0; i < times.length; i++) {
      const one = await sc.renderFrame(times[i], opt.frame);
      if (fnv64(one) !== fnv64(frames[i])) throw new Error(`the batch's frame at ${times[i]} is not renderFrame's`);
      out += `frame ${times[i]} ${one.length} ${fnv64(one)}\n`;
    }
    // VT5: the sequence's pictures and each built-in encoder's file, as the
    // drivers' sequence stage prints them.
    if (opt.sequence) {
      const at = opt.sequence.indexOf("@");
      const seq = at < 0 ? { range: opt.sequence, fps: "" } : { range: opt.sequence.slice(0, at), fps: opt.sequence.slice(at + 1) };
      seqrun: {
        const pics = [];
        try { for await (const p of sc.sequence(seq, opt.frame)) pics.push(`picture ${p.index} ${p.span} ${p.time} ${fnv64(p.pixels)}\n`); }
        catch (e) { if (e.fatal) throw e; out += `refused ${e.message}\n`; break seqrun; }
        out += pics.join("");
        for (const kind of ["gif", "apng", "png"]) {
          const chunks = [];
          let n;
          try { n = await sc.encode(seq, opt.frame, nome.builtinEncoder(kind), (b) => { chunks.push(b); }); }
          catch (e) { if (e.fatal) throw e; out += `refused ${e.message}\n`; break seqrun; }
          const all = new Uint8Array(chunks.reduce((k, c) => k + c.length, 0));
          let o = 0; for (const c of chunks) { all.set(c, o); o += c.length; }
          if (n !== all.length) throw new Error(`the ${kind} encoder says it wrote ${n} bytes, the writer got ${all.length}`);
          out += `encode ${kind} ${all.length} ${fnv64(all)}\n`;
        }
      }
    }
    diags();
  }
  sc.drop();
  const want = readFileSync(join(f, "expect.txt"), "utf8");
  if (out !== want) { fails++; console.log(`  FAIL the JavaScript scene answers ${name} differently from expect.txt:\n` + diff(want, out)); }
  else passed++;
}
if (fails === 0) console.log(`  ok   every bb vt fixture through the JavaScript SDK -- ${passed} scenes, expect.txt to the byte`);

// --- the SDK's surface --------------------------------------------------------
const lines = [];
const html = `<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"320x180","cues":[
 {"id":"a","at":"1s","dur":"2s","op":"class","target":"#b","add":"on"},
 {"id":"t","at":"2s","op":"text","target":"#b","text":"two"}]}</script>
 <style>body{margin:0}.on{color:red}</style></head><body><p id="b">one</p></body></html>`;
const sc = await nome.engine().scene(html);
const { width, height } = sc.size();
lines.push(`size ${width}x${height}`);
lines.push(`time ${nome.time("1500ms")} ${nome.frameTime(3, "30000/1001")} ${nome.time("2s") instanceof Time}`);
// An error is an answer: a bad time throws with its code, and the instance carries on.
for (const bad of [() => nome.time("soon"), () => sc.frames(["later"]).next()]) {
  try { await bad(); lines.push("bad accepted"); } catch (e) { lines.push(`bad ${e.code} ${e.fatal === true} ${nome.dead}`); }
}
// The iterator: each distinct frame once, with every index it answers.
const seen = [];
for await (const { frame, indices } of sc.frames(["0s", "2.5s", "0.5s", "1s", "2.5s"])) seen.push(`${indices.join("+")}:${frame.length > 0}`);
lines.push(`frames ${seen.join(" ")}`);
// Leaving the loop cancels the rest, and the scene renders the next batch.
let n = 0;
for await (const _ of sc.frames(["0s", "1s", "2s", "3s"])) { if (++n === 2) break; }
const again = await sc.renderFrame("1.5s");
const fresh = await nome.engine().scene(html);
const once = await fresh.renderFrame(nome.time("1.5s"));
fresh.drop();
lines.push(`break ${n} ${again.length === once.length && again.every((b, i) => b === once[i])}`);
// A callback answering true cancels; an aborted signal throws its reason.
let calls = 0;
await sc.renderFrames(["0s", "1s", "2s"], {}, () => ++calls === 1);
const ac = new AbortController(); ac.abort(new Error("stop"));
let aborted = "no";
try { for await (const _ of sc.frames(["0s"], {}, { signal: ac.signal })) {} } catch (e) { aborted = e.message; }
lines.push(`cancel ${calls} ${aborted}`);
// Frame settings reach the frame: an SVG frame starts with `<svg`.
const svg = new TextDecoder().decode(await sc.renderFrame("0s", { "output-format": "svg" }));
lines.push(`svg ${svg.includes("<svg")}`);
lines.push(`canonical ${sc.canonical().includes('"dur": "2s"')}`);
sc.drop();
let dropped = "usable";
try { sc.size(); } catch (e) { dropped = e.code; }
// A refused timeline: diagnostics name it, a render throws it, nothing traps.
const bad = await nome.engine().scene("<p>x</p>", '{"nome-timeline":1,"cues":[{"id":"r","at":"1s","dur":"1s","op":"remove","target":"p"}]}');
let refused = "rendered";
try { await bad.renderFrame("0s"); } catch (e) { refused = `${e.code} ${e.fatal === true}`; }
lines.push(`dropped ${dropped} refused ${bad.diagnostics()[0].name} ${refused} ${nome.dead}`);
// Loads go through the engine's resolvers, in rounds: the script's src, then a template it names.
const files = { "https://x.test/tl.json": '{"nome-timeline":1,"cues":[{"id":"i","at":"1s","op":"insert","target":"body","template":"parts.html#card"}]}',
  "https://x.test/parts.html": '<template id="card"><p>card</p></template>' };
const asked = [];
const eng = nome.config().baseURL("https://x.test/").resolver("https", async (u) => { asked.push(u); return files[u] ? new TextEncoder().encode(files[u]) : null; }).build();
const loaded = await eng.scene('<body><script type="application/nome-timeline+json" src="tl.json"></script></body>');
const ds = loaded.diagnostics();
const [f0, f1] = [await loaded.renderFrame("0s"), await loaded.renderFrame("1s")];
lines.push(`loads ${asked.join(" ")} ${ds.length} ${f0.length !== f1.length || f0.some((b, i) => b !== f1[i])}`);


const WANT = `size 320x180
time 1.5s 0.1001s true
bad vt-time false false
bad vt-time false false
frames 0+2:true 3:true 1+4:true
break 2 true
cancel 1 stop
svg true
canonical true
dropped vt-dropped refused vt-span-op vt-span-op false false
loads https://x.test/tl.json https://x.test/parts.html 0 true`;
if (lines.join("\n") === WANT) console.log("  ok   the JavaScript Scene -- errors are answers, batches share and cancel, loads go through resolvers");
else { fails++; console.log("  FAIL the JavaScript Scene answered:\n" + diff(WANT, lines.join("\n"))); }
process.exit(fails === 0 ? 0 : 1);
