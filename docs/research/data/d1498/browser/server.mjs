// D1498's browser check of the threaded module (macOS Chrome; not a gate):
//   node server.mjs <repo> <dir holding nome.wasm and nome-threads.wasm> [port]
// serves the SDK, both modules and index.html with COOP/COEP (PLAIN=1: the
// same page without them, on port+1), opens it in headless Chrome and prints
// what the page reports: the main thread's fallback, and a Worker's threaded
// render against the serial one.
import http from "node:http";
import fs from "node:fs";
import { spawn } from "node:child_process";
const [repo, wasmDir, port] = [process.argv[2], process.argv[3], Number(process.argv[4] ?? 8931)];
const here = new URL(".", import.meta.url).pathname;
const files = {
  "/nome.mjs": [`${repo}/sdk/js/nome.mjs`, "text/javascript"],
  "/nome.wasm": [`${wasmDir}/nome.wasm`, "application/wasm"],
  "/nome-threads.wasm": [`${wasmDir}/nome-threads.wasm`, "application/wasm"],
  "/invoice.html": [`${repo}/examples/invoice/index.html`, "text/plain"],
  "/": [`${here}/index.html`, "text/html"],
  "/worker.mjs": [`${here}/worker.mjs`, "text/javascript"],
};
const results = [];
let chrome;
const done = () => { console.log(results.join("\n")); chrome?.kill("SIGKILL"); fs.rmSync(profile, { recursive: true, force: true }); process.exit(0); };
const make = isolated => http.createServer((req, res) => {
  if (req.method === "POST") {
    let body = ""; req.on("data", c => body += c); req.on("end", () => {
      results.push(`${isolated ? "isolated" : "plain"}: ${body}`); res.end("ok");
      done();
    });
    return;
  }
  const f = files[req.url.split("?")[0]];
  if (!f) { res.writeHead(404); res.end(); return; }
  const h = { "Content-Type": f[1] };
  if (isolated) { h["Cross-Origin-Opener-Policy"] = "same-origin"; h["Cross-Origin-Embedder-Policy"] = "require-corp"; }
  res.writeHead(200, h); res.end(fs.readFileSync(f[0]));
});
make(true).listen(port, "127.0.0.1");
make(false).listen(port + 1, "127.0.0.1");
const bin = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const profile = fs.mkdtempSync(`${(await import("node:os")).tmpdir()}/nome-d1498-chrome-`);
chrome = spawn(bin, ["--headless=new", `--user-data-dir=${profile}`, "--no-first-run", "--disable-gpu",
  `--enable-logging=stderr`, `--v=0`, `http://127.0.0.1:${port + (process.env.PLAIN ? 1 : 0)}/`], { stdio: ["ignore", "ignore", "pipe"] });
chrome.stderr.on("data", d => { const s = String(d); if (/CONSOLE|Uncaught|rror/.test(s)) process.stderr.write(s); });
setTimeout(() => { results.push("TIMEOUT"); done(); }, 90000);
