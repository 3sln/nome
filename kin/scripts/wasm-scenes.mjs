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
// VT6: THE TEST-PATTERN DECODER, the comment above `type testDecoder` in
// kin/scripts/driver.go to the byte (integer math only), and ASYNC at every
// call, so the module's "wants media" retry is what every media fixture runs
// through. `opened` and `closed` count sessions for the surface checks.
const fields = (l) => l.trim().split(/\s+/).filter((w) => w !== "");
const int = (v) => /^[+-]?\d+$/.test(v ?? "") ? Number(v) : 0; // Go's ParseInt, its error as 0
const div = (a, b) => Math.trunc(a / b);
const tick = () => new Promise((r) => setTimeout(r, 0));
const counts = { opened: 0, closed: 0 };
const testDecoder = {
  name: "test",
  capabilities: ["video"],
  async open(blob, url) {
    await tick();
    const lines = new TextDecoder().decode(blob).split("\n");
    if (lines[0].trim() !== "nome-test-media 1") throw new Error(`${url} is not test media`);
    const m = { w: 0, h: 0, fpsN: 10, fpsD: 1, frames: 0, audio: false, failFrame: -1 };
    for (const l of lines.slice(1)) {
      const f = fields(l);
      if (f.length < 2) continue;
      if (f[0] === "size") { const x = f[1].indexOf("x"); m.w = int(x < 0 ? f[1] : f[1].slice(0, x)); m.h = int(x < 0 ? "" : f[1].slice(x + 1)); }
      else if (f[0] === "fps") { const k = f[1].indexOf("/"); m.fpsN = int(k < 0 ? f[1] : f[1].slice(0, k)); m.fpsD = k < 0 ? 1 : int(f[1].slice(k + 1)); }
      else if (f[0] === "frames") m.frames = int(f[1]);
      else if (f[0] === "audio") m.audio = f[1] === "1";
      else if (f[0] === "fail") {
        if (f[1] === "open") throw new Error("the test media says it cannot be opened");
        if (f[1] === "frame" && f.length > 2) m.failFrame = int(f[2]);
      }
    }
    if (m.w <= 0 || m.h <= 0 || m.fpsN <= 0 || m.fpsD <= 0 || m.frames <= 0) throw new Error(`${url} lacks a size, fps or frames`);
    counts.opened++;
    return {
      async info() {
        await tick();
        return { duration: nome.time(`${m.frames * m.fpsD}/${m.fpsN}s`), width: m.w, height: m.h, fps: `${m.fpsN}/${m.fpsD}`, hasAudio: m.audio };
      },
      async frame(req) {
        await tick();
        let t = String(req.time);
        if (t.endsWith("s")) t = t.slice(0, -1);
        let tn, td;
        const k = t.indexOf("/");
        if (k >= 0) { tn = int(t.slice(0, k)); td = int(t.slice(k + 1)); }
        else { const d = t.indexOf("."); const frac = d < 0 ? "" : t.slice(d + 1); td = 10 ** frac.length; tn = int((d < 0 ? t : t.slice(0, d)) + frac); }
        let n = div(tn * m.fpsN, td * m.fpsD);
        if (n < 0) n = 0;
        if (n >= m.frames) n = m.frames - 1;
        if (m.failFrame >= 0 && n >= m.failFrame) throw new Error(`the test media says frame ${n} cannot be decoded`);
        let w = req.width, h = req.height;
        if (w <= 0 || h <= 0) { w = m.w; h = m.h; }
        const px = new Uint8Array(w * h * 4);
        const bar = div(n * m.w, m.frames);
        for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
          const X = div(x * m.w, w), Y = div(y * m.h, h), i = (y * w + x) * 4;
          let r = n * 37 % 256, g = div(X * 255, Math.max(m.w - 1, 1)), b = div(Y * 255, Math.max(m.h - 1, 1));
          if (X >= bar && X < bar + Math.max(div(m.w, 16), 1)) r = g = b = 255;
          px[i] = r; px[i + 1] = g; px[i + 2] = b; px[i + 3] = 255;
        }
        return { time: nome.time(`${n * m.fpsD}/${m.fpsN}s`), width: w, height: h, format: "rgba8", pixels: px };
      },
      async close() { await tick(); counts.closed++; },
    };
  },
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
  if (opt.decoder !== undefined) {
    if (opt.decoder !== "test") throw new Error(`${name}: --decoder=${opt.decoder} is not a decoder this harness has`);
    cfg.mediaDecoder(testDecoder);
  }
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
    // VT7: the sequence's audio plan and each source's bytes, as the
    // drivers' audioStage prints them; an encoder that takes audio must be
    // opened with the plan `scene.audio` answered.
    if (opt.audio) {
      const at = opt.audio.indexOf("@");
      const seq = at < 0 ? { range: opt.audio, fps: "" } : { range: opt.audio.slice(0, at), fps: opt.audio.slice(at + 1) };
      try {
        const plan = await sc.audio(seq);
        for (const l of plan.json.replace(/\n$/, "").split("\n")) out += `audio ${l}\n`;
        plan.sources.forEach((s, i) => { out += `audio-source ${i} ${s.blob.length} ${fnv64(s.blob)}\n`; });
        let rec = null;
        const recorder = { name: "audio-recorder", capabilities: { formats: ["rgba8"], alpha: true, audio: true },
          open(info) { rec = info.audio; return { frame() {}, finish() { return 0; } }; } };
        await sc.encode(seq, opt.frame, recorder, () => {});
        if (rec === null || rec.json !== plan.json || rec.sources.length !== plan.sources.length || rec.sources.some((s) => !(s.blob instanceof Uint8Array)))
          throw new Error("the encoder was opened with another audio plan than Scene.audio's");
      } catch (e) { if (e.fatal || /another audio plan/.test(e.message)) throw e; out += `refused ${e.message}\n`; }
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

// VT6: the media decoder through the SDK. A decoder that fails is
// `media-decoder-failed` (refused, the instance alive, the scene usable); a
// size that does not match its pixels is refused by the module in the Rust
// host's words; `close` closes every session and the scene opens them again.
{
  const play = join(dir, "media-play");
  const html = readFileSync(join(play, "base.html"), "utf8"), tl = readFileSync(join(play, "timeline.json"), "utf8");
  const clip = readFileSync(join(play, "clip.tpm"), "utf8");
  const media = (text, decoder = testDecoder) => nome.config().baseURL("https://vt.test/m/").mediaDecoder(decoder)
    .resolver("https", (u) => u.endsWith("clip.tpm") ? new TextEncoder().encode(text) : null).build();
  const code = async (f) => { try { await f(); return "ok"; } catch (e) { if (e.fatal) throw e; return `${e.code}:${e.kind}`; } };
  const failOpen = await media(clip + "fail open\n").scene(html, tl);
  const a = await code(() => failOpen.renderFrame("1.5s"));
  const b = await code(() => failOpen.renderFrame("1.5s"));
  const failAt = await media(clip + "fail frame 7\n").scene(html, tl);
  const c = [await code(() => failAt.renderFrame("1.5s")), await code(() => failAt.renderFrame("1.8s")), await code(() => failAt.renderFrame("1s"))];
  const badSize = { ...testDecoder, async open(blob, url) { const s = await testDecoder.open(blob, url); return { ...s, async frame(r) { const f = await s.frame(r); return { ...f, width: f.width + 1 }; } }; } };
  const bad = await media(clip, badSize).scene(html, tl);
  let said = "";
  try { await bad.renderFrame("1.5s"); } catch (e) { if (e.fatal) throw e; said = e.message; }
  const good = await media(clip).scene(html, tl);
  const before = { ...counts };
  const f0 = await good.renderFrame("1.5s");
  await good.close();
  const f1 = await good.renderFrame("1.5s");
  await good.close();
  const shut = `${counts.opened - before.opened} ${counts.closed - before.closed}`;
  const same = f0.length === f1.length && f0.every((v, i) => v === f1[i]);
  for (const s of [failOpen, failAt, bad, good]) s.drop();
  lines.push(`media ${a} ${b} ${c.join(" ")} ${said.startsWith("media-decoder-failed: the `test` decoder answered https://vt.test/m/clip.tpm at ") && said.includes(" bytes for 65x48 pixels")} ${shut} ${same} ${nome.dead}`);
}

// VT7: the audio plan at the encoder port, the words of `bb limits`' encoder
// scenario: an encoder that takes audio is opened with scene.audio's plan and
// each source's bytes (`audio`); the GIF encoder gets `vt-audio-dropped` once a
// scene (`dropped-once`); a source that does not load is left out of the plan,
// says `vt-media-load` and fails nothing (`unloaded`).
{
  const adoc = (src) => `<html><head><script type="application/nome-timeline+json">{"nome-timeline":1,"size":"16x16","fps":10,"duration":"1s","cues":[
 {"id":"p","at":"0.5s","op":"pause","target":"#a"}]}</script></head><body><audio id="a" src="${src}" autoplay></audio></body></html>`;
  const count = (sc, n) => sc.diagnostics().filter((d) => d.name === n).length;
  const words = [];
  const sc = await nome.engine().scene(adoc("data:,tone"));
  const want = await sc.audio({});
  const p = { name: "audio-probe", capabilities: { formats: ["rgba8"], alpha: true, audio: true }, plan: null,
    open(info) { p.plan = info.audio; return { frame() {}, finish() { return 0; } }; } };
  await sc.encode({}, undefined, p, () => {});
  const g = p.plan;
  words.push(g.segments.length === 1 && g.sources.length === 1 && new TextDecoder().decode(g.sources[0].blob) === "tone" && g.json === want.json
    && g.samples === 48000 && g.segments[0].length === 24000 && !g.segments[0].muted && want.sources[0].blob.length === 4 ? "audio" : `not-audio(${g.segments.length} ${g.sources.length} ${g.samples})`);
  const quiet = await nome.engine().scene(adoc("data:,tone"));
  await quiet.encode({}, undefined, nome.builtinEncoder("gif"), () => {});
  await quiet.encode({}, undefined, nome.builtinEncoder("gif"), () => {});
  words.push(count(quiet, "vt-audio-dropped") === 1 && count(sc, "vt-audio-dropped") === 0 ? "dropped-once" : `not-dropped-once(${count(quiet, "vt-audio-dropped")} ${count(sc, "vt-audio-dropped")})`);
  const gone = await nome.engine().scene(adoc("https://nowhere.test/a.wav"));
  const q = { name: "audio-probe", capabilities: { formats: ["rgba8"], alpha: true, audio: true }, plan: null,
    open(info) { q.plan = info.audio; return { frame() {}, finish() { return 0; } }; } };
  await gone.encode({}, undefined, q, () => {});
  words.push(q.plan.segments.length === 0 && q.plan.sources.length === 0 && count(gone, "vt-media-load") === 1 && q.plan.samples === 48000 ? "unloaded"
    : `not-unloaded(${q.plan.segments.length} ${q.plan.sources.length} ${count(gone, "vt-media-load")})`);
  // A resolver that fails or answers nothing is the same: the source is left out and `vt-media-load` said once.
  const res = await nome.config().baseURL("https://a.test/").resolver("https", async () => { throw new Error("offline"); }).build().scene(adoc("https://a.test/x.wav"));
  const r = { name: "audio-probe", capabilities: { formats: ["rgba8"], alpha: true, audio: true }, plan: null,
    open(info) { r.plan = info.audio; return { frame() {}, finish() { return 0; } }; } };
  await res.encode({}, undefined, r, () => {});
  words.push(r.plan.sources.length === 0 && count(res, "vt-media-load") === 1 ? "failed-fetch" : `not-failed-fetch(${r.plan.sources.length} ${count(res, "vt-media-load")})`);
  for (const s of [sc, quiet, gone, res]) s.drop();
  lines.push(`audio ${words.join(" ")}`);
}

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
loads https://x.test/tl.json https://x.test/parts.html 0 true
media media-decoder-failed:refused media-decoder-failed:refused ok media-decoder-failed:refused ok true 2 2 true false
audio audio dropped-once unloaded failed-fetch`;
if (lines.join("\n") === WANT) console.log("  ok   the JavaScript Scene -- errors are answers, batches share and cancel, loads go through resolvers");
else { fails++; console.log("  FAIL the JavaScript Scene answered:\n" + diff(WANT, lines.join("\n"))); }
process.exit(fails === 0 ? 0 : 1);
