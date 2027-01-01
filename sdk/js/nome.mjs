// nome's JavaScript SDK -- P7.4's first slice, over the WebAssembly build.
//
// THE SHAPE IS THE OTHER FOUR HOSTS' SHAPE, which is what makes this an arm of the
// same engine rather than a second design: an `Engine` is configured once and
// `expand` answers a `Document` that answers questions about elements. SPEC §8.1's
// names, in JavaScript's spelling.
//
// AND IT IS HAND-WRITTEN GLUE OVER A C ABI, not a generated binding. What crosses
// the boundary is i32s and the module's linear memory, so this file owns the two
// things a generator would have hidden: WHO ALLOCATES (this side allocates what it
// passes in; the module owns what it hands back) and WHEN A RESULT IS VALID (until
// the next call, because the module answers into one scratch buffer). Both are
// stated here rather than assumed, which is the whole reason the seam is readable.

const UTF8 = new TextEncoder();
const FROM = new TextDecoder();
const SHARED = typeof SharedArrayBuffer !== "undefined";

// The package's version, `version.edn`'s as the package was stamped (D1536).
export const version = "0.0.0-dev";

// D1535: AN ERROR AS EVERY SDK GIVES ONE (D1484, D1533): `kind` is one of the
// six words (`limit`, `refused`, `tree`, `config`, `executor`, `internal`) and
// `code` the diagnostic's name ("" for none). A check this side makes before
// the module is called -- an argument, a handle -- is `config`, as the native
// SDKs' setters' are; what the module answered without trapping is classified
// by kin (`Nome._error`).
function kinded(message, kind, code = "", Kind = Error) {
  const err = new Kind(message);
  err.kind = kind;
  err.code = code;
  return err;
}

// Descriptors bind to the engine's policy module when registered. No stock
// resolver is installed by load(), config() or engine().
const FILE_ROOTS=new WeakMap();
export function files(root, { extensions = [] } = {}) {
  return Object.freeze({ stock: "files", root, extensions: Object.freeze([...extensions]) });
}
export function http(options = {}) { return Object.freeze({ ...options, stock: "http", allowHosts: Object.freeze([...(options.allowHosts??[])]) }); }

// DNS marshalling only; address admission is in kin. Node supplies IP literals.
function packedIP(address) {
  if (address.includes("%")) throw new Error("scoped DNS address");
  if (!address.includes(":")) return Uint8Array.from([0,0,0,0,0,0,0,0,0,0,255,255,...address.split(".").map(Number)]);
  if (address.includes(".")) {
    const at=address.lastIndexOf(":"); const v=address.slice(at+1).split(".").map(Number);
    address=address.slice(0,at+1)+((v[0]<<8)|v[1]).toString(16)+":"+((v[2]<<8)|v[3]).toString(16);
  }
  const halves=address.split("::"), left=halves[0]?halves[0].split(":"):[], right=halves[1]?halves[1].split(":"):[];
  const words=halves.length===2?[...left,...Array(8-left.length-right.length).fill("0"),...right]:left;
  if (words.length!==8) throw new Error("invalid DNS address");
  return Uint8Array.from(words.flatMap(v=>{const n=parseInt(v,16);return [n>>8,n&255];}));
}
function addressOf(bytes) {
  if (bytes.slice(0,10).every(v=>v===0) && bytes[10]===255 && bytes[11]===255) return Array.from(bytes.slice(12,16)).join(".");
  return Array.from({length:8},(_,i)=>((bytes[i*2]<<8)|bytes[i*2+1]).toString(16)).join(":");
}
async function canonicalCandidate(path, depth=0) {
  if (depth>64) throw new Error("too many filesystem links");
  const fs=await import("node:fs/promises"),paths=await import("node:path");
  try {return await fs.realpath(path);} catch (error) {
    if (error.code!=="ENOENT") throw error;
    let target;
    try {target=await fs.readlink(path);} catch (linkError) {if (linkError.code!=="ENOENT" && linkError.code!=="EINVAL") throw linkError;}
    if (target!==undefined) return canonicalCandidate(paths.isAbsolute(target)?target:paths.resolve(paths.dirname(path),target),depth+1);
    const parent=paths.dirname(path);if(parent===path)throw error;
    return paths.join(await canonicalCandidate(parent,depth+1),paths.basename(path));
  }
}
async function boundedBody(stream, max) {
  if (stream===null) return {status:0,body:new Uint8Array(),size:0};
  const chunks=[];let size=0;
  for await (const chunk of stream) {
    size+=chunk.length;
    if (size>max) {stream.destroy?.();return {status:8,size};}
    chunks.push(chunk);
  }
  const body=new Uint8Array(size);let at=0;for (const chunk of chunks) {body.set(chunk,at);at+=chunk.length;}
  return {status:0,body,size};
}
async function stockResolve(engine, options, url) {
  const nome=engine._nome,x=engine._x;
  const buffers=[url,options.root??"",(options.allowHosts??[]).join("\n")||((options.allowHosts??[]).length?"\n":""),(options.extensions??[]).join("\n")||((options.extensions??[]).length?"\n":"")].map(v=>nome._send(v));
  const max=options.maxBytes??x.nome_stock_default(0),timeout=options.timeout??x.nome_stock_default(1);
  const h=x.nome_stock_init(...buffers.flat(),max,timeout,options.maxRedirects??x.nome_stock_default(2),options.denyPrivateAddrs===false?0:1,options.stock==="files"?1:0);
  for (const [p,n] of buffers) nome._free(p,n);
  const started=Date.now(),controller=new AbortController(); const timer=setTimeout(()=>controller.abort(),timeout);
  const cell=i=>x.nome_stock_cell(h,i);
  const raw=i=>{const n=x.nome_stock_text(h,i);return new Uint8Array(x.memory.buffer,x.nome_result_ptr(),n).slice();};
  const text=i=>FROM.decode(raw(i));
  const apply=(status,reply=new Uint8Array(),size=0,isHTTP=0)=>{
    if (typeof reply==="string") reply=UTF8.encode(reply);
    const p=x.nome_alloc(reply.length);new Uint8Array(x.memory.buffer,p,reply.length).set(reply);
    try {const expired=Date.now()-started>=timeout;x.nome_stock_apply(h,expired?7:status,p,reply.length,size,expired?0:isHTTP);} finally {nome._free(p,reply.length);}
  };
  const node=typeof process!=="undefined" && !!process.versions?.node;
  let body=new Uint8Array();
  try {
    while (cell(0)!==0) {
      const action=cell(0);body=new Uint8Array();
      try {
        controller.signal.throwIfAborted();
        if (action===1 || action===2) {
          if (!node) {apply(2);continue;}
          const fs=await import("node:fs/promises");
          if(action===1){if(!FILE_ROOTS.has(options))FILE_ROOTS.set(options,fs.realpath(options.root));apply(0,await FILE_ROOTS.get(options));}
          else apply(0,await canonicalCandidate(text(24)));
        } else if (action===3) {
          if (!node) {apply(2);continue;}
          const fs=await import("node:fs");const got=await boundedBody(fs.createReadStream(text(24),{signal:controller.signal}),max);
          body=got.body??body;apply(got.status,undefined,got.size);
        } else if (action===4) {
          // Browser fetch cannot expose DNS or pin a peer. Refuse by default;
          // callers may explicitly disable address protection for browser I/O.
          if (!node) {apply(options.denyPrivateAddrs===false?0:10,options.denyPrivateAddrs===false?packedIP("0.0.0.0"):undefined);continue;}
          const dns=await import("node:dns/promises");
          const addresses=await Promise.race([dns.lookup(text(20).replace(/^\[|\]$/g,""),{all:true}),new Promise((_,reject)=>{if(controller.signal.aborted)reject(new Error("timeout"));else controller.signal.addEventListener("abort",()=>reject(new Error("timeout")),{once:true});})]);
          const packed=new Uint8Array(addresses.length*16);addresses.forEach((ip,i)=>packed.set(packedIP(ip.address),i*16));apply(0,packed);
        } else if (action===5) {
          if (!node) {
            const response=await fetch(text(10),{redirect:"manual",signal:controller.signal,credentials:"omit"});
            const got=await boundedBody(response.body,max);body=got.body??body;
            if (got.status!==0) apply(got.status);else apply(response.status,response.headers.get("location")??"",got.size,1);
          } else {
            const target=new URL(text(10)),ip=addressOf(raw(26).slice(0,16));
            const transport=await import(target.protocol==="https:"?"node:https":"node:http");
            const response=await new Promise((resolve,reject)=>{
              const request=transport.get(target,{signal:controller.signal,agent:false,autoSelectFamily:false,lookup:(_host,_opts,done)=>done(null,ip,ip.includes(":")?6:4)},resolve);
              request.on("error",reject);
            });
            const got=await boundedBody(response,max);body=got.body??body;
            if (got.status!==0) apply(got.status);else apply(response.statusCode,response.headers.location??"",got.size,1);
          }
        }
      } catch (error) {
        apply(controller.signal.aborted?7:error.code==="ENOENT"?1:error.code==="EACCES"||error.code==="EPERM"?2:3);
      }
    }
    return {kind:cell(1),message:nome._said(x.nome_stock_message(h)),bytes:cell(1)===0?body:undefined};
  } finally {clearTimeout(timer);x.nome_stock_drop(h);}
}

export async function load(wasmPath, options) {
  const fs = await import("node:fs/promises");
  const bytes = await fs.readFile(wasmPath);
  if ((options?.threads ?? 0) > 1 && options?.threadsModule === undefined) {
    // THE THREADED MODULE SITS BESIDE THE SERIAL ONE (D1498): `nome.wasm`'s
    // sibling `nome-threads.wasm`, as the npm package ships them.
    const sibling = String(wasmPath).replace(/(\.wasm)?$/, m => "-threads" + (m || ".wasm"));
    let threadsModule;
    try { threadsModule = await fs.readFile(sibling); } catch (e) { threadsModule = `no threaded module at ${sibling}`; }
    return loadFrom(bytes, { ...options, threadsModule });
  }
  return loadFrom(bytes, options);
}

// The module from bytes already in hand -- a browser fetches its own.
//
// `options.fixedEntropy` FIXES THE RANDOM SOURCE for tests (B22), as a
// native config's fixed entropy does (D1415): an encrypted PDF is then a pure function
// of the document and the seed, byte-identical to the native hosts'. Never in
// production.
//
// `options.threads` (PP0 D1472, D1498) is how many threads a render's
// independent units run on, the calling thread among them. Above 1 it asks
// for THE THREADED MODULE (`options.threadsModule`: its bytes or a compiled
// `WebAssembly.Module`; `load` reads `nome-threads.wasm` beside `nome.wasm`):
// one shared memory, a Worker a thread, started once here and parked between
// renders. Where that cannot run -- no SharedArrayBuffer, a page that is not
// cross-origin isolated, a thread that may not block (a browser's main
// thread), no threaded module -- this loads the serial module and says why in
// `nome.threadsFallback`. The bytes are the same either way.
const RASTER_BAD = -1;

// The raster port's five imports (module `nome_raster`, docs/raster-backend.md):
// sessions are numbered here, the unit and resource headers arrive as JSON text
// (64-bit ids as decimal strings, handed on as BigInt), bytes as memory ranges.
// Each of open, define and draw answers 0, or nonzero: the reason's byte count
// in `error`, or -1 without one.
function rasterBridge() {
  let memory;
  let active;
  let next = 1;
  const sessions = new Map();
  const json = (ptr, len) => JSON.parse(new TextDecoder().decode(new Uint8Array(memory.buffer, ptr, len)));
  const failure = (e, error, capacity) => {
    try {
      const output = new Uint8Array(memory.buffer, error, capacity);
      return new TextEncoder().encodeInto(String(e?.message ?? e), output).written || RASTER_BAD;
    } catch (_) { return RASTER_BAD; }
  };
  const sync = what => {
    if (typeof what?.then === "function") {
      Promise.resolve(what).catch(() => {});
      throw new TypeError("a raster backend's calls are synchronous");
    }
  };
  return {
    bind(instance) { memory = instance.exports.memory; },
    emit(backend, call) {
      const previous = active;
      active = backend;
      try { return call(); } finally {
        // A render that trapped leaves its session open: close it here.
        for (const [id, session] of sessions) { try { session.close?.(); } catch (_) { /* gone */ } sessions.delete(id); }
        active = previous;
      }
    },
    imports: {
      open(out, error, capacity) {
        try {
          if (!active) return RASTER_BAD;
          const session = active.open();
          sync(session);
          if (!session || typeof session.define !== "function" || typeof session.render !== "function") {
            throw new TypeError("a raster backend's open() must return a session with define and render");
          }
          const id = next++;
          sessions.set(id, session);
          new Int32Array(memory.buffer, out, 1)[0] = id;
          return 0;
        } catch (e) { return failure(e, error, capacity); }
      },
      define(id, head, headLength, data, dataLength, error, capacity) {
        try {
          const r = json(head, headLength);
          sync(sessions.get(id).define({
            id: BigInt(r.id), kind: r.kind, width: r.width, height: r.height, flags: r.flags,
            data: new Uint8Array(memory.buffer, data, dataLength).slice(),
          }));
          return 0;
        } catch (e) { return failure(e, error, capacity); }
      },
      draw(id, head, headLength, tape, tapeLength, dst, dstLength, error, capacity) {
        try {
          const u = json(head, headLength);
          const unit = {
            kind: u.kind, index: u.index, width: u.width, height: u.height, dpi: u.dpi,
            format: u.format, surface: BigInt(u.surface), frame: BigInt(u.frame),
            damage: u.damage && {
              previous: BigInt(u.damage.previous),
              regions: u.damage.regions.map(([x0, y0, x1, y1]) => ({ x0, y0, x1, y1 })),
            },
            tape: new Uint8Array(memory.buffer, tape, tapeLength).slice(),
          };
          sync(sessions.get(id).render(unit, new Uint8Array(memory.buffer, dst, dstLength)));
          return 0;
        } catch (e) { return failure(e, error, capacity); }
      },
      notice(id, text, length) {
        try {
          const session = sessions.get(id);
          if (session?.notice) session.notice(new TextDecoder().decode(new Uint8Array(memory.buffer, text, length).slice()));
        } catch (_) { /* notices are observational */ }
      },
      close(id) {
        const session = sessions.get(id);
        sessions.delete(id);
        try { session?.close?.(); } catch (_) { /* nothing is called on it after */ }
      },
    },
  };
}

export async function loadFrom(bytes, options) {
  const threads = options?.threads ?? 0;
  if (!Number.isInteger(threads) || threads < 0) throw kinded(`threads: ${threads} is not a worker count (0 or more)`, "config", "", TypeError);
  let fallback = null;
  const raster = rasterBridge();
  if (threads > 1) {
    const got = await threadedInstance(options.threadsModule, threads, raster);
    if (typeof got === "string") fallback = got;
    else {
      raster.bind(got.instance);
      return new Nome(got.instance, options, { ...got, raster });
    }
  }
  const { instance } = await WebAssembly.instantiate(bytes, { nome_raster: raster.imports });
  raster.bind(instance);
  return new Nome(instance, options, { fallback, raster });
}

// --- the threaded module (D1498) ----------------------------------------------
//
// `wasm32-wasip1-threads`: the Rust host with std's threads, so the engine's
// executor is a pool of Wasm threads (host/wasm/src/threads.rs). It imports
// one shared memory, `wasi:thread-spawn`, and the WASI calls std links. THIS
// SHIM IS ALL OF WASI IT GETS, AND IT IS AUDITED (`bb wasm` checks the import
// list against it): random bytes, an empty environment, the clocks, stderr
// for a panic's last words, yield -- and every file and directory call
// answers EBADF, so the module has no filesystem and no network. Its source is
// also the Workers' (stringified into WORKER_SOURCE), so it closes over
// nothing.
function wasiImports(memory, spawn) {
  const EBADF = 8;
  const view = () => new DataView(memory.buffer);
  const refuse = () => EBADF;
  let line = "";
  return {
    wasi: { "thread-spawn": spawn },
    wasi_snapshot_preview1: {
      // crypto.getRandomValues refuses a shared view, so a copy goes in.
      random_get(p, n) {
        const b = new Uint8Array(n);
        for (let at = 0; at < n; at += 65536) globalThis.crypto.getRandomValues(b.subarray(at, Math.min(n, at + 65536)));
        new Uint8Array(memory.buffer, p, n).set(b);
        return 0;
      },
      environ_sizes_get(count, size) { view().setUint32(count, 0, true); view().setUint32(size, 0, true); return 0; },
      environ_get() { return 0; },
      clock_time_get(id, _precision, out) {
        const ms = id === 0 ? Date.now() : performance.now();
        view().setBigUint64(out, BigInt(Math.round(ms * 1e6)), true);
        return 0;
      },
      // Only stderr and stdout, and only for a report std writes itself.
      fd_write(fd, iovs, count, written) {
        if (fd !== 1 && fd !== 2) return EBADF;
        const v = view();
        let total = 0;
        for (let k = 0; k < count; k++) {
          const p = v.getUint32(iovs + k * 8, true), n = v.getUint32(iovs + k * 8 + 4, true);
          line += new TextDecoder().decode(new Uint8Array(memory.buffer, p, n).slice());
          total += n;
        }
        const end = line.lastIndexOf("\n");
        if (end >= 0) { console.error(line.slice(0, end)); line = line.slice(end + 1); }
        v.setUint32(written, total, true);
        return 0;
      },
      fd_close: refuse, fd_fdstat_get: refuse, fd_filestat_get: refuse, fd_prestat_get: refuse,
      fd_prestat_dir_name: refuse, fd_read: refuse, fd_readdir: refuse, path_create_directory: refuse,
      path_filestat_get: refuse, path_open: refuse, path_rename: refuse, path_unlink_file: refuse,
      proc_exit(code) { throw new WebAssembly.RuntimeError(`nome: the threaded module exited (${code})`); },
      sched_yield() { return 0; },
    },
  };
}

// A pool Worker: its own instance of the module against the shared memory,
// running the thread std asked for (`wasi_thread_start`) -- the pool's loop,
// which never returns. A trap outside a unit's panic says so through
// `nome_threads_stopped`, which wakes the leader.
function workerMain() {
  const start = ({ module, memory, tid, arg, report }, post) => {
    let instance;
    try {
      instance = new WebAssembly.Instance(module, { env: { memory }, ...wasiImports(memory, () => -6), nome_raster: { open: () => -1, define: () => -1, draw: () => -1, notice: () => {}, close: () => {} } });
    } catch (e) { post({ failed: String(e) }); return; }
    post({ ready: tid });
    try { instance.exports.wasi_thread_start(tid, arg); }
    catch (e) {
      // WHAT THE TRAP WAS (D1773), into the pool's report block before the
      // leader is woken: the first Worker to stop claims it, and the leader's
      // `threads-stopped` error carries it (`workerTrap`) -- a Worker's own
      // message would reach the leader's event loop only after the render.
      try {
        const claim = new Int32Array(report, 0, 2);
        if (Atomics.compareExchange(claim, 1, 0, 1) === 0) {
          const text = `${String(e && e.stack || e)}\n(a pool Worker, thread ${tid}; linear memory ${memory.buffer.byteLength} bytes)`;
          const b = new TextEncoder().encode(text).subarray(0, report.byteLength - 8);
          new Uint8Array(report, 8, b.length).set(b);
          Atomics.store(claim, 0, b.length);
        }
      } catch (_) { /* the stop itself is what matters */ }
      try { instance.exports.nome_threads_stopped(); } catch (_) { /* nothing more to say */ }
    }
  };
  if (typeof process !== "undefined" && process.versions?.node) {
    const { parentPort, workerData } = require("node:worker_threads");
    start(workerData, m => parentPort.postMessage(m));
  } else {
    self.onmessage = e => start(e.data, m => self.postMessage(m));
  }
}
const WORKER_SOURCE = `"use strict";\nconst wasiImports = ${wasiImports.toString()};\n(${workerMain.toString()})();\n`;

// The memory import's limits, read from the module's import section: a shared
// memory is made by this side and must be what the module declares.
function memoryLimits(source) {
  const b = ArrayBuffer.isView(source) ? new Uint8Array(source.buffer, source.byteOffset, source.byteLength) : new Uint8Array(source);
  let at = 8;
  const u = () => { let v = 0, shift = 0, x; do { x = b[at++]; v += (x & 127) * 2 ** shift; shift += 7; } while (x & 128); return v; };
  const skipName = () => { const n = u(); at += n; };
  while (at < b.length) {
    const id = b[at++], size = u(), end = at + size;
    if (id === 2) {
      for (let k = u(); k > 0; k--) {
        skipName(); skipName();
        const kind = b[at++];
        if (kind === 0) u();
        else if (kind === 1) { at++; const f = b[at++]; u(); if (f & 1) u(); }
        else if (kind === 2) { const f = b[at++]; const min = u(); const max = f & 1 ? u() : undefined; return { min, max, shared: !!(f & 2) }; }
        else if (kind === 3) at += 2;
        else if (kind === 4) { at++; u(); }
      }
    }
    at = end;
  }
  return null;
}

// Why the threaded module cannot run here, or null.
function threadsBlocked() {
  const node = typeof process !== "undefined" && !!process.versions?.node;
  if (!node && globalThis.crossOriginIsolated !== true) return "the page is not cross-origin isolated (serve it with Cross-Origin-Opener-Policy: same-origin and Cross-Origin-Embedder-Policy: require-corp)";
  if (typeof SharedArrayBuffer === "undefined") return "SharedArrayBuffer is unavailable here";
  if (!node && typeof Worker === "undefined") return "this context cannot start Workers";
  try { Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 1, 0); }
  catch (e) { return "this thread may not block (a browser's main thread); load nome from a Worker"; }
  return null;
}

// The leader instance and its started pool, or the reason there is none.
async function threadedInstance(source, threads, raster) {
  const blocked = threadsBlocked();
  if (blocked) return blocked;
  if (source === undefined || source === null) return "no threaded module was given (options.threadsModule)";
  if (typeof source === "string") return source;
  let module, limits;
  try {
    module = source instanceof WebAssembly.Module ? source : await WebAssembly.compile(source);
    limits = source instanceof WebAssembly.Module ? { min: 1024, max: 65536, shared: true } : memoryLimits(source);
  } catch (e) { return `the threaded module does not compile: ${e.message}`; }
  if (!limits?.shared) return "the threaded module imports no shared memory";
  let memory;
  try { memory = new WebAssembly.Memory({ initial: limits.min, maximum: limits.max, shared: true }); }
  catch (e) { return `a shared memory of ${limits.max} pages cannot be reserved: ${e.message}`; }
  const node = typeof process !== "undefined" && !!process.versions?.node;
  const NodeWorker = node ? (await import("node:worker_threads")).Worker : null;
  const url = node ? null : URL.createObjectURL(new Blob([WORKER_SOURCE], { type: "text/javascript" }));
  const workers = [], ready = [];
  // The pool's report block (D1773): a stopped Worker's trap, read by `_guard`.
  const report = new SharedArrayBuffer(8 + 4096);
  let tid = 0;
  // `wasi:thread-spawn`, called by the leader inside `nome_threads_start`
  // only: a Worker for the thread, its start posted with it. A Worker begins
  // on its own; the leader does not wait for it here.
  const spawn = arg => {
    const id = ++tid, data = { module, memory, tid: id, arg, report };
    try {
      const w = node ? new NodeWorker(WORKER_SOURCE, { eval: true, workerData: data }) : new Worker(url);
      if (!node) w.postMessage(data);
      ready.push(new Promise((resolve, reject) => {
        const on = m => {
          const d = node ? m : m.data;
          if (d.failed) { reject(new Error(d.failed)); return; }
          // Ready, and silent from here: a Node pool Worker with no listener,
          // unref'd, never holds the process open.
          if (node) { w.off("message", on); w.off("error", reject); w.unref(); }
          else { w.onmessage = null; w.onerror = null; }
          resolve();
        };
        if (node) { w.on("message", on); w.on("error", reject); }
        else { w.onmessage = on; w.onerror = e => reject(new Error(e.message ?? "a Worker failed")); }
      }));
      workers.push(w);
      return id;
    } catch (e) { return -6; }
  };
  let instance;
  try {
    instance = new WebAssembly.Instance(module, { env: { memory }, ...wasiImports(memory, spawn), nome_raster: raster.imports });
    instance.exports._initialize();
  } catch (e) { return `the threaded module does not instantiate: ${e.message}`; }
  const started = instance.exports.nome_threads_start(threads - 1);
  try {
    if (started < 1) throw new Error("no thread could be started");
    await Promise.all(ready);
  } catch (e) {
    for (const w of workers) w.terminate();
    return `the pool did not start: ${e.message}`;
  } finally { if (url) URL.revokeObjectURL(url); }
  return { instance, workers, report, threads: started + 1 };
}

// The module, wrapped. One instance holds many engines and many documents, which is
// what the handle tables on the other side are for.
export class Nome {
  #x;
  #pool;
  #report;
  constructor(instance, options = {}, threaded = {}) {
    this.#x = instance.exports;
    // THE THREADS IN FORCE (D1498): the pool's Workers, the count, and why a
    // request for threads fell back to the serial module.
    this.#pool = threaded.workers ?? [];
    this.#report = threaded.report ?? null;
    this._threads = threaded.threads ?? 1;
    this._raster = threaded.raster ?? rasterBridge();
    this._threadsFallback = threaded.fallback ?? null;
    // THE RANDOM SOURCE wasm32-unknown-unknown lacks (B22): a fixed seed for a
    // test, else `_entropy` hands the module the platform's CSPRNG bytes
    // before each emission.
    this._fixedEntropy = options?.fixedEntropy !== undefined;
    if (this._fixedEntropy) {
      const seed = BigInt.asIntN(64, BigInt(options.fixedEntropy));
      this.#x.nome_entropy_fixed(Number(BigInt.asIntN(32, seed)), Number(BigInt.asIntN(32, seed >> 32n)), 1);
    }
    // THE PANIC CHANNEL, READ WHILE THE MODULE IS STILL HEALTHY. nome reports a
    // breached limit and a refused document by name (SPEC §5.5, §2.0.1), which in
    // this build is a `panic!` -- and a panic in wasm is an ABORT, so the trap takes
    // the message with it unless it has been written into memory first. The hook does
    // that; these two addresses are where. Asked for NOW because after the trap
    // nothing can be called.
    this.#x.nome_install_panic_hook();
    this._panicAt = this.#x.nome_panic_ptr();
    this._panicLenAt = this.#x.nome_panic_len_ptr();
    this._infoAt = this.#x.nome_panic_info_ptr();
    this._infoLenAt = this.#x.nome_panic_info_len_ptr();
    this._dead = false;
  }

  // Whether this module has trapped. A trapped instance cannot be called again, so an
  // embedder that wants to carry on loads another -- which is the truth rather than a
  // limitation the SDK could paper over.
  get dead() { return this._dead; }

  // D1535: an error for a sentence the module answered without trapping, or
  // one this side words: its kind and name by kin's `nome.diag` (the module's
  // `nome_diag`), as the native SDKs classify an error. `kind` overrides kin's,
  // as a native setter's refusal is `config` whatever its name.
  _error(message, kind) {
    let info = "";
    if (!this._dead && typeof this.#x.nome_diag === "function") {
      const [p, n] = this.#send(message);
      try { info = this.#said(this.#x.nome_diag(p, n)); } finally { this._free(p, n); }
    }
    const gap = info.indexOf(" ");
    return kinded(message, kind ?? (gap < 0 ? "internal" : info.slice(0, gap)), gap < 0 ? "" : info.slice(gap + 1));
  }

  // How many threads a render's units run on (1: the serial module), and
  // why a request for more fell back (null when it did not).
  get threads() { return this._threads; }
  get threadsFallback() { return this._threadsFallback; }

  // Ends the pool's Workers. A threaded instance cannot be called afterwards;
  // the serial module has no pool and this does nothing there.
  terminate() {
    for (const w of this.#pool) w.terminate();
    this.#pool = [];
    if (this._threads > 1) this._dead = true;
  }

  // Runs `f`, and turns a trap into an error carrying NOME'S OWN WORDING. The message
  // is read out of linear memory, which a trap does not invalidate.
  _guard(f) {
    try {
      return f();
    } catch (e) {
      // A TRAP AND NOT ANY OTHER THROW. DEFENSIVE AND UNREACHABLE, which is worth
      // saying: `_guard` wraps calls into the module and nothing else, and a wasm
      // export can only fail by trapping -- so no gate can distinguish this from
      // treating every exception as a trap, and a mutation that removes the check
      // survives. It is here because the guard is easy to wrap around something
      // else later, and reading a panic buffer that was never written would report
      // a stale message as this error's own.
      if (!(e instanceof WebAssembly.RuntimeError)) throw e;
      this._dead = true;
      // A trapped leader's pool has nothing left to run.
      for (const w of this.#pool) w.terminate();
      this.#pool = [];
      const mem = this.#x.memory.buffer;
      const n = new Int32Array(mem, this._panicLenAt, 1)[0];
      const said = n > 0
        ? FROM.decode(new Uint8Array(mem, this._panicAt, n).slice())
        : "the module trapped and said nothing";
      const err = new Error(said);
      // D1533: the kind and diagnostic name every SDK gives an error (D1484), which the
      // module's panic hook wrote beside the message; `internal` when it wrote none.
      const m = new Int32Array(mem, this._infoLenAt, 1)[0];
      const info = m > 0 ? FROM.decode(new Uint8Array(mem, this._infoAt, m).slice()) : "internal ";
      const gap = info.indexOf(" ");
      err.kind = gap < 0 ? info : info.slice(0, gap);
      // The diagnostic's name is `code` (Node's idiom): `name` is JavaScript's own
      // constructor name, which a stack trace prints in front of the message.
      err.code = gap < 0 ? "" : info.slice(gap + 1);
      // FATAL AND SAID TO BE: the instance is finished, and an embedder that treated
      // this like an ordinary exception would call into a dead module.
      err.fatal = true;
      err.cause = e;
      // A pool Worker that trapped outside a unit (D1773) said what it was.
      const trap = this.#report ? new Int32Array(this.#report, 0, 1)[0] : 0;
      if (trap > 0) {
        err.workerTrap = FROM.decode(new Uint8Array(this.#report, 8, trap).slice());
        err.message += ` (the Worker: ${err.workerTrap.split("\n")[0]})`;
      }
      throw err;
    }
  }

  // A string into the module's memory, as a pointer it then owns reading.
  #send(s) {
    const b = typeof s === "string" ? UTF8.encode(s) : s;
    const p = this.#x.nome_alloc(b.length);
    new Uint8Array(this.#x.memory.buffer, p, b.length).set(b);
    return [p, b.length];
  }

  // AND THE RESULT IS COPIED BEFORE ANYTHING ELSE IS CALLED, which is the contract
  // the scratch buffer sets: the module answers a LENGTH and keeps the bytes until
  // its next answer, so reading them late would read the next question's answer.
  //
  // `decode` IS THAT COPY, which a `.slice()` here used to say a second time. A
  // mutation that removed the slice survived `bb wasm` and was RIGHT to: a
  // `TextDecoder` reads the view and builds a string before it returns, so the view
  // never outlives the call and the copy was already made. The one in `#saidInts`
  // below is NOT redundant and the comment there says why.
  #said(n) {
    if (n <= 0) return "";
    const p = this.#x.nome_result_ptr();
    const mem = this.#x.memory.buffer;
    // A TextDecoder refuses a view of the threaded module's shared memory, so
    // there the bytes are copied out first.
    return FROM.decode(SHARED && mem instanceof SharedArrayBuffer
      ? new Uint8Array(mem, p, n).slice() : new Uint8Array(mem, p, n));
  }

  // AND THIS `.slice()` IS LOAD-BEARING, for a reason the string path does not have:
  // an `Int32Array` over a view's `.buffer` is an array over THE WHOLE OF LINEAR
  // MEMORY, and offset 0 of that is address 0 of the module -- not the result. The
  // copy is what makes offset 0 mean the result's first byte.
  #saidInts(n) {
    if (n <= 0) return [];
    const b = new Uint8Array(this.#x.memory.buffer,
                            this.#x.nome_result_ptr(), n * 4).slice();
    return Array.from(new Int32Array(b.buffer, 0, n));
  }

  // An engine with the defaults, which includes the user-agent sheet for the reason
  // every other host gives: `display`'s initial value is `inline`, so a document
  // cascaded without one has no blocks in it.
  engine() {
    return new Engine(this, this.#x, this.#x.nome_engine());
  }

  // A config to configure, then `build()` for the engine. The other four hosts
  // spell this as a chain on a value; here the value lives on the other side of the
  // boundary and this holds its handle.
  config() {
    return new Config(this, this.#x, this.#x.nome_config());
  }

  // A document's DOM to build node by node (D1467) -- what a parser you bring
  // (a `DOMParser`, an XML library) hands the engine; `engine.expandTree(tree)`
  // expands it. `xml` true makes an XML document.
  tree(xml = false) {
    return new TreeBuilder(this, this.#x, this.#x.nome_tree_new(xml ? 1 : 0), xml);
  }

  // An exact scene time from its text (`2.5s`, `1001/24000s`, `00:01:02.5`),
  // the native SDKs' `Time.parse`; and frame `index`'s start at the rate
  // `fps` says (`30`, `30000/1001`), their `Time.frames`.
  time(text) {
    const [p, n] = this.#send(String(text));
    try { return new Time(this.#saidScene(this.#x.nome_time_parse(p, n))); } finally { this._free(p, n); }
  }

  frameTime(index, fps) {
    const [p, n] = this.#send(String(fps));
    try { return new Time(this.#saidScene(this.#x.nome_time_frames(index, p, n))); } finally { this._free(p, n); }
  }

  // VT5: one of nome's kin encoders -- `gif`, `apng` or `png` (a PNG
  // datastream a sequence frame) -- as an Encoder `scene.encode` takes; the
  // bytes are every host's.
  builtinEncoder(name) { return builtinEncoder(this, this.#x, String(name)); }

  #saidScene(n) {
    if (n === -2) throw sceneError(this, this.#x);
    return this.#said(n);
  }

  _guardCall(f) { return this._guard(f); }
  // `bb wasm`'s check of the threaded module's pool (D1498): `n` units,
  // two failing (-1: none) and one running a nested loop; answers how many
  // threads ran a unit. Absent from the serial module.
  _threadsCheck(n, failA, failB, nested) {
    if (typeof this.#x.nome_threads_check !== "function") return 0;
    return this._guard(() => this.#x.nome_threads_check(n, failA, failB, nested));
  }
  // Units the pool's workers have run so far (0 on the serial module).
  _threadsUnits() {
    return typeof this.#x.nome_threads_units === "function" ? this.#x.nome_threads_units() : 0;
  }
  // `bb wasm`'s race probe (D1685): the pool's threads spin `k` steps at the
  // timings of a worker taking a finished job; answers whether the module has it.
  _threadsProbe(k) {
    if (typeof this.#x.nome_threads_probe !== "function") return false;
    this.#x.nome_threads_probe(k);
    return true;
  }
  // `runs` loops of `n` units, `work` steps each, back to back through the
  // pool; answers the units its workers ran (0 on the serial module).
  // `bb wasm`'s growth probe (D1773): `runs` loops of `n` units allocating
  // and copying while the shared memory grows; answers the pages it grew by.
  _threadsGrowth(runs, n, kib) {
    if (typeof this.#x.nome_threads_growth !== "function") return 0;
    return this._guard(() => this.#x.nome_threads_growth(runs, n, kib));
  }
  _threadsChurn(runs, n, work) {
    if (typeof this.#x.nome_threads_churn !== "function") return 0;
    return this._guard(() => this.#x.nome_threads_churn(runs, n, work));
  }
  _send(s) { return this.#send(s); }
  _said(n) { return this.#said(n); }
  _saidInts(n) { return this.#saidInts(n); }
  _free(p, n) { this.#x.nome_dealloc(p, n); }
  // `crypto.getRandomValues` bytes for the module's random source, eight a
  // seed: an encrypted file's key, salts and IVs (SPEC 7.2). Without a Web
  // Crypto random source the module gets none and encryption refuses
  // `entropy-unavailable` by name.
  _entropy() {
    if (this._fixedEntropy) return;
    const random = globalThis.crypto?.getRandomValues;
    if (typeof random !== "function") return;
    const [p, n] = this.#send(globalThis.crypto.getRandomValues(new Uint8Array(64)));
    try { this.#x.nome_entropy(p, n); } finally { this._free(p, n); }
  }
}

/** Page-area geometry in LayoutUnits (1/64 CSS px). */
export class Medium {
  get inline() { return this._inline; }
  get firstRoom() { return this._firstRoom; }
  get nextRoom() { return this._nextRoom; }
  get mode() { return this._mode; }
  get dir() { return this._dir; }
  constructor(inline, firstRoom, nextRoom, mode = 0, dir = 0) {
    this._inline = inline;
    this._firstRoom = firstRoom;
    this._nextRoom = nextRoom;
    this._mode = mode;
    this._dir = dir;
  }
}

// Config values live in the module; callback functions stay in the SDK.
export class Config {
  constructor(nome, x, id) {
    this._nome = nome;
    this._x = x;
    this._id = id;
    this._expanders = new Map();
    this._generators = new Map();
    this._resolvers = new Map();
    this._fontPacks = new Map();
    this._provider = null;
    this._packs = null;
    this._rasterBackend = null;
    this._decoder = null;
  }

  // Who answers this config's pack requests (D1462): a `Packs`, or null (the
  // default), which asks nothing.
  packs(p) {
    this._packs = p ?? null;
    // D1483: the Packs reads kin's status table through this config's module.
    if (p) p._kin = { nome: this._nome, x: this._x };
    return this;
  }

  // D1488: a press profile pack's bytes as the output intent, with its
  // registered condition and the profile's description (`jb-intent-pack`).
  _intentPack(profile, condition, info) {
    const parts = [profile, condition, info].map((v) => this._nome._send(v));
    try { this._x.nome_config_intent_pack(this._id, ...parts.flat()); }
    finally { for (const [p, n] of parts) this._nome._free(p, n); }
    return this;
  }

  // A copy of this config whose registrations may grow without touching it.
  _copy() {
    const id = this._x.nome_config_clone(this._id);
    if (id < 0) throw kinded("nome: no such config", "config");
    const c = new Config(this._nome, this._x, id);
    for (const [k, v] of this._expanders) c._expanders.set(k, v);
    for (const [k, v] of this._generators) c._generators.set(k, v);
    for (const [k, v] of this._resolvers) c._resolvers.set(k, v);
    for (const [k, v] of this._fontPacks) c._fontPacks.set(k, v);
    c._provider = this._provider;
    c._rasterBackend = this._rasterBackend;
    c._decoder = this._decoder;
    return c;
  }

  // An expander for a tag, in ONE CALL like the other four hosts' -- even though the
  // two halves land in different places: the TAG goes into the module, because the
  // core decides what is pending from the registry and writes the document's own
  // record from it (SPEC §2.0.1), and the FUNCTION stays here, because it is the
  // thing that may await.
  //
  // THE TOKEN IS OPTIONAL AND ITS ABSENCE IS NOT AN EMPTY ONE: SPEC §2.0.1 says no
  // token is itself a token value, so `expander(tag, f)` and `expander(tag, f, "")`
  // are different registrations and a document recorded under one is stale under the
  // other.
  expander(tag, f, token) {
    const [np, nn] = this._nome._send(tag);
    const [tp, tn] = this._nome._send(token === undefined ? "" : token);
    this._x.nome_config_expander(this._id, np, nn, tp, tn,
                                 token === undefined ? 0 : 1);
    this._nome._free(np, nn);
    this._nome._free(tp, tn);
    this._expanders.set(tag, f);
    this._generators.delete(tag);
    return this;
  }

  // A GENERATOR for a tag (BG3b, SPEC §2.0.5): a data-driven expander.
  // `open(ctx)` (may be async) answers `{ head, tail, state?, rows }`: the
  // markup before and after the rows in the element's shadow root, and the
  // rows -- an iterator or async iterator (a generator function's result, a
  // database cursor's `for await` source) whose `next(want)` answers a chunk
  // of complete rows as `{ value }` and `{ done: true }` at the end; `want` is
  // a hint, about one and a half pages of rows. Its `close()`, or else its
  // `return()`, is called exactly once, after the end, an error or a refusal
  // alike. An error from `open`, `next` or close fails the render with
  // `generator-failed` (kind refused) naming the tag and the place, the error
  // as its `cause`. Chunks are read once a render (memoised: the render a
  // `Packs` answer runs again replays them) unless `{ replayable: true }`.
  // `{ token }` is the version token, as an expander's.
  generator(tag, open, options = {}) {
    if (typeof open !== "function") throw kinded("nome: a generator needs an open function", "config", "", TypeError);
    this.expander(tag, null, options.token);
    this._expanders.delete(tag);
    this._generators.set(tag, { open, replayable: !!options.replayable });
    return this;
  }

  /**
   * VT6: the MediaDecoder a scene's `<video>` and `<audio>` elements are
   * opened with: `{ name, capabilities, open(blob, url) }`, `open` answering
   * a session `{ info, frame(request), close?() }` (`info` an object or a
   * method). Any of them may be async. null, the default, is none: posters
   * only, and media with no duration. An error from the decoder fails the
   * render that needed it with `media-decoder-failed` (kind refused); the
   * scene stays usable.
   */
  mediaDecoder(decoder) {
    if (decoder !== null && (typeof decoder?.open !== "function" || typeof decoder.name !== "string" ||
        !Array.isArray(decoder.capabilities) || !decoder.capabilities.every((w) => typeof w === "string"))) {
      throw kinded("nome: a media decoder needs a name, capability words and an open function", "config", "", TypeError);
    }
    const parts = [decoder?.name ?? "", decoder?.capabilities.join(" ") ?? ""].map((v) => this._nome._send(v));
    try {
      if (this._x.nome_config_media_decoder(this._id, decoder ? 1 : 0, ...parts.flat()) !== 0)
        throw kinded("nome: no such config", "config");
      this._decoder = decoder;
    } finally {
      for (const [p, n] of parts) this._nome._free(p, n);
    }
    return this;
  }

  // A backend's functions run on the leader, synchronously during emission.
  // `{name, capabilities, concurrency?, open()}`; `open()` returns the session
  // `{define(resource), render(unit, dst), notice?, close?}`. Every call is on
  // the one thread, so `concurrency` ("concurrent" or "serial") only has to be
  // a valid word.
  rasterBackend(backend) {
    if (backend !== null && (typeof backend?.open !== "function" ||
        typeof backend.name !== "string" || !Array.isArray(backend.capabilities) ||
        !backend.capabilities.every(word => typeof word === "string") ||
        (backend.concurrency !== undefined && backend.concurrency !== "serial" && backend.concurrency !== "concurrent"))) {
      throw kinded("nome: a raster backend needs a name, capability words and an open function", "config", "", TypeError);
    }
    if (!this._nome._raster || typeof this._x.nome_config_raster_backend !== "function") {
      throw kinded("nome: this module does not support raster callbacks", "config");
    }
    const callbacks = backend === null ? null : { open: backend.open.bind(backend) };
    const parts = [backend?.name ?? "", backend?.capabilities.join(" ") ?? ""].map(s => this._nome._send(s));
    try {
      if (this._x.nome_config_raster_backend(this._id, callbacks ? 0 : -1, ...parts.flat()) !== 0) {
        throw kinded("nome: no such config", "config");
      }
      this._rasterBackend = callbacks;
    } finally {
      for (const [p, n] of parts) this._nome._free(p, n);
    }
    return this;
  }

  // An extra sheet at an origin: 0 user-agent, 1 user, 2 author. The origins SPEC
  // §3.1 numbers, which is the number the other hosts take too.
  sheet(css, origin) {
    const [p, n] = this._nome._send(css);
    this._x.nome_config_sheet(this._id, p, n, origin);
    this._nome._free(p, n);
    return this;
  }

  setting(name, value) {
    const [np, nn] = this._nome._send(name);
    const [vp, vn] = this._nome._send(value);
    try {
      this._nome._guardCall(() => this._x.nome_config_setting(this._id, np, nn, vp, vn));
    } finally {
      if (!this._nome.dead) { this._nome._free(np, nn); this._nome._free(vp, vn); }
    }
    return this;
  }

  // The press's ICC profile (B13), a Uint8Array: PDF/X's output intent and
  // the CMYK that sRGB converts to, with setting("pdf-x", ...) or
  // setting("color-conversion", "cmyk"). nome ships no press profile.
  outputIntent(profile) {
    const part = this._nome._send(profile);
    try {
      this._nome._guardCall(() => this._x.nome_config_output_intent(this._id, ...part));
    } finally {
      if (!this._nome.dead) this._nome._free(part[0], part[1]);
    }
    return this;
  }

  // A file the PDF carries (D1300): `data` a Uint8Array or a string; `mime`,
  // `relationship`, `description` and `modified` optional strings.
  attach(name, data, { mime = "", relationship = "", description = "", modified = "" } = {}) {
    const parts = [name, data, mime, relationship, description, modified].map((v) => this._nome._send(v));
    try {
      this._nome._guardCall(() => this._x.nome_config_attach(this._id, ...parts.flat()));
    } finally {
      if (!this._nome.dead) for (const [p, n] of parts) this._nome._free(p, n);
    }
    return this;
  }

  limit(name, value) {
    const [p, n] = this._nome._send(name);
    try {
      this._nome._guardCall(() => this._x.nome_config_limit(this._id, p, n, value));
    } finally {
      if (!this._nome.dead) this._nome._free(p, n);
    }
    return this;
  }

  baseURL(url) {
    const [p, n] = this._nome._send(url);
    this._x.nome_config_base(this._id, p, n);
    this._nome._free(p, n);
    return this;
  }

  // A resolver for a scheme -- SPEC §5.3's `config.resolver("org", ...)`. THE
  // FUNCTION MAY BE `async`, and here that is not a convenience: a resolver is called
  // synchronously from inside the resolve phase, so this binding cannot have one at
  // all in the ordinary sense. What the module gets instead is a resolver that
  // answers out of what this side has already fetched and says NOT YET otherwise
  // (SPEC §5.3 rule 8); `resolve` below is the loop that fetches between rounds.
  //
  // It is handed a resolved absolute URL and answers a `Uint8Array`, or `null` for
  // "there is nothing there" -- which is final, where "not yet" is not.
  resolver(scheme, f) {
    const [p, n] = this._nome._send(scheme);
    this._x.nome_config_resolver(this._id, p, n);
    this._nome._free(p, n);
    this._resolvers.set(scheme, typeof f === "function" ? f : u => stockResolve(this,f,u));
    return this;
  }

  // The expansion provider -- SPEC §2.0.2, where an expander gets something it does
  // not own. `{ acquire(key, options), release(thing) }`, and `acquire` MAY BE
  // `async`.
  //
  // ONE PER CONFIG: a second call replaces the first, because "where does a component
  // get its data" is a question with one answer per embedder and a list would make the
  // order matter.
  //
  // WHAT NOME KEEPS IS THE LIFECYCLE AND NOT THE THINGS. §2.0.2 makes the engine
  // release every acquisition when the run ends, newest first, including when the run
  // ends in an error -- so the list and its order live in the module, and the things
  // themselves stay here, because they are JavaScript values.
  provider(p) {
    this._x.nome_config_provider(this._id);
    this._provider = p;
    return this;
  }

  // An optional font pack (B9; SPEC 5.3): `arabic`, `hebrew`, `devanagari`,
  // `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc` or `cjk-tc`. Its family joins
  // the `nome-font:` catalogue now; its bytes are fetched, once per process,
  // when a document's `font-family` list first reaches it -- from `source`
  // (a Uint8Array, a URL, or a function answering either, possibly a promise),
  // or by default from the `@3sln/nome-fonts-<pack>` package. A pack nothing
  // provides is absent, and text falls back as it does without the call. The
  // module refuses bytes that are not the pinned face.
  fontPack(pack, source) {
    const [p, n] = this._nome._send(pack);
    let id;
    try {
      id = this._x.nome_config_font_pack(this._id, p, n);
    } finally {
      this._nome._free(p, n);
    }
    if (id < 0) {
      throw this._nome._error("nome: `" + pack + "` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.", "config");
    }
    this._fontPacks.set(id, { pack, source });
    return this;
  }

  // A hyphenation dictionary for a BCP 47 language tag (B15; SPEC 5.3), from its
  // bytes (a Uint8Array or a string) in an open format: `tex` (hyph-utf8's
  // `hyph-xx.tex`), `pat` (hyph-utf8's `hyph-xx.pat.txt`; words without digits
  // are exceptions) or `dic` (LibreOffice/Hunspell's `hyph_xx_YY.dic`). It
  // answers for its tag and every tag it is a prefix of, the longest registered
  // match winning, and outranks the built-in dictionary. The module parses it
  // here and throws, with the reason, for what nome's trie cannot hold; the
  // config is then unchanged. Nothing is fetched.
  hyphenation(tag, format, dictionary) {
    const parts = [tag, format, dictionary].map((v) => this._nome._send(v));
    let n;
    try {
      n = this._nome._guardCall(() => this._x.nome_config_hyphenation(this._id, ...parts.flat()));
    } finally {
      if (!this._nome.dead) for (const [p, len] of parts) this._nome._free(p, len);
    }
    if (n > 0) throw this._nome._error(this._nome._said(n), "config");
    return this;
  }

  // A segmentation dictionary for a BCP 47 language tag (B14/B15; SPEC 5.3):
  // the word list a run of Thai, Lao, Khmer or Myanmar is split by, in ICU's
  // open format `icu` (`laodict.txt`, `khmerdict.txt`, `burmesedict.txt`,
  // `thaidict.txt`: one word a line, `#` comments), as a Uint8Array or a
  // string. The last one registered for a script answers its runs, a Thai one
  // before the built-in one. The module packs it here and throws, with the
  // reason, for what it cannot hold; the config is then unchanged. Nothing is
  // fetched.
  segmentation(tag, format, words) {
    const parts = [tag, format, words].map((v) => this._nome._send(v));
    let n;
    try {
      n = this._nome._guardCall(() => this._x.nome_config_segmentation(this._id, ...parts.flat()));
    } finally {
      if (!this._nome.dead) for (const [p, len] of parts) this._nome._free(p, len);
    }
    if (n > 0) throw this._nome._error(this._nome._said(n), "config");
    return this;
  }

  // A resource pack (B15; SPEC 5.3 "Resource packs"): one `.nomepack` file's
  // bytes carrying a language's or a region's hyphenation dictionaries, its
  // pack fonts and their notices. The module checks the whole pack and
  // registers its dictionaries as `hyphenation` would, all or nothing, and
  // throws with the reason for a pack it refuses; its fonts are kept as
  // `fontPack(name, bytes)` keeps them. Nothing is fetched.
  pack(bytes) {
    const [p, len] = this._nome._send(bytes);
    let n;
    try {
      n = this._nome._guardCall(() => this._x.nome_config_pack(this._id, p, len));
    } finally {
      if (!this._nome.dead) this._nome._free(p, len);
    }
    if (n < 0) throw this._nome._error(this._nome._said(-n), "config");
    const fonts = this._nome._said(n);
    const data = bytes instanceof Uint8Array ? bytes : new TextEncoder().encode(bytes);
    for (const line of fonts.split("\n")) {
      if (line === "") continue;
      const [name, from, to] = line.split(" ");
      this.fontPack(name, data.slice(Number(from), Number(to)));
    }
    return this;
  }

  // AND THE ENGINE READS THE CONFIG ONCE: a later `sheet()` on this config does not
  // reach an engine already built.
  build() {
    const id = this._x.nome_engine_from(this._id);
    if (id < 0) throw kinded("nome: no such config", "config");
    const e = new Engine(this._nome, this._x, id);
    for (const [tag, f] of this._expanders) e._expanders.set(tag, f);
    for (const [tag, g] of this._generators) e._generators.set(tag, g);
    for (const [scheme, f] of this._resolvers) e._resolvers.set(scheme, f);
    for (const [id, pack] of this._fontPacks) e._fontPacks.set(id, pack);
    e._provider = this._provider;
    e._config = this;
    e._packs = this._packs;
    e._rasterBackend = this._rasterBackend;
    e._decoder = this._decoder;
    return e;
  }
}

export class Engine {
  constructor(nome, x, id) {
    this._nome = nome;
    this._x = x;
    this._id = id;
    this._expanders = new Map();
    this._generators = new Map();
    this._resolvers = new Map();
    this._fontPacks = new Map();
    this._provider = null;
    this._rasterBackend = null;
    // HANDLE -> THING. The module knows acquisitions by handle and decides the ORDER
    // they are given back in; the values are ours.
    this._things = new Map();
    this._nextThing = 1;
  }

  // A document, expanded to the fixpoint. `await`ED AND NOT BLOCKING, and the two
  // are not interchangeable: the loop belongs to this side (SPEC §2.0.3), so the
  // module is stepped -- named an element, awaited, given the answer -- and kin is
  // not on the stack while the await is outstanding.
  //
  // AND WITH NO EXPANDERS IT IS THE ONE-CALL PATH, which is not an optimisation but
  // the same answer by the route the other four hosts take: `nome_expand` runs all
  // of stage 0 and stage 1, and a document with nothing to expand reaches the same
  // fixpoint in nought steps.
  _checkStage(started) {
    const elapsed=BigInt(Math.max(1,Math.floor((performance.now()-started)*1000000)));
    this._nome._guardCall(()=>this._x.nome_stage_check(this._id,elapsed));
  }

  /**
   * A scene: `source` and its timeline -- `timeline`'s JSON text, or the
   * document's own `<script type="application/nome-timeline+json">` when
   * omitted. What the timeline loads (its script's `src`, the documents its
   * `template: "url#id"` cues name) is fetched through this engine's
   * resolvers in rounds, as `resolve` fetches a document's resources.
   */
  async scene(source, timeline) {
    const x = this._x, nome = this._nome;
    const load = x.nome_scene_load();
    const [sp, sn] = nome._send(source);
    const [tp, tn] = nome._send(timeline ?? "");
    try {
      for (;;) {
        const h = nome._guardCall(() => x.nome_scene(this._id, sp, sn, tp, tn, timeline == null ? 0 : 1, load));
        if (h === -2) throw sceneError(nome, x);
        if (h < 0) throw kinded("nome: no such engine", "internal");
        // WHAT THIS ROUND WANTED IS SUPPLIED AND THE SCENE MADE AGAIN, until a
        // round wants nothing: every wanted URL is answered (found or absent),
        // so each round loads at least one more and the loop ends.
        if (await supplyWanted(this, { _h: load }) === 0) return new Scene(this, h, load);
        x.nome_scene_drop(h);
      }
    } finally {
      nome._free(sp, sn);
      nome._free(tp, tn);
      // WHAT THE ROUNDS SUPPLIED IS FORGOTTEN: the scene has parsed it. The
      // key stays the scene's, which fetches its frames' resources under it.
      if (!nome.dead) x.nome_scene_load_drop(load);
    }
  }

  async expand(source) { return this._expandWith(source, null); }

  // `expand` with a render's generator memo (BG3b): the render a `Packs`
  // answer runs again shares it, so a memoised generator is read once.
  async _expandWith(source, memo) {
    if (this._expanders.size === 0 && this._generators.size === 0) return this.expandSync(source);
    const started=performance.now();
    const [p, n] = this._nome._send(source);
    const h = this._nome._guardCall(() => this._x.nome_parse(this._id, p, n));
    this._nome._free(p, n);
    if (memo) memo.at = 0;
    return this._fixpoint(h, started, memo);
  }

  // nome's XHTML compiler (D1468) for THIS engine (D1534; the native SDKs'
  // `Engine.compile`): a document's bytes (or its text) into an XML tree for
  // `expandTree`, under this engine's limits -- its config's `entities` among
  // them. Throws kind `tree` with the line, column and reason when it is not
  // well-formed XML, kind `limit` past a limit (a trap: the module is then
  // dead, as for any breach), and kind `config` when the module was built
  // without the compiler.
  compileXhtml(source) {
    if (typeof this._x.nome_compile_xhtml !== "function") {
      throw kinded("nome: this module was built without the XHTML compiler (noxhtml)", "config");
    }
    const [p, n] = this._nome._send(source);
    let h;
    try {
      h = this._nome._guardCall(() => this._x.nome_compile_xhtml(this._id, p, n));
    } finally {
      if (!this._nome.dead) this._nome._free(p, n);
    }
    if (h < 0) throw this._nome._error(this._nome._said(this._x.nome_tree_error()), "tree");
    return new TreeBuilder(this._nome, this._x, h, true);
  }

  // A BUILT TREE, expanded (D1467): the document input every front end feeds --
  // `expand(source)` is nome's HTML compiler and this. The tree is used up.
  async expandTree(tree) {
    const started=performance.now();
    const h = this._nome._guardCall(() => this._x.nome_parse_tree(this._id, tree._take()));
    return this._fixpoint(h, started);
  }

  async _fixpoint(h, started, memo = null) {
    if (h < 0) throw kinded("nome: the engine refused the document", "internal");
    const doc = new Document(this._nome, this._x, h);
    const dr = this._x.nome_driver(this._id, h);
    if (dr < 0) throw kinded("nome: the document has no driver", "internal");
    try {
      for (;;) {
        const el = this._nome._guardCall(
          () => this._x.nome_driver_next(dr, h));
        // A CYCLE IS A REFUSAL AND A FIXPOINT IS A SUCCESS (SPEC §2.0.1), and an SDK
        // that answered a document for both would hide the one error expansion has.
        //
        // UNREACHABLE FROM HERE AND KEPT ANYWAY. The base walk's path is empty every
        // time it is asked -- `xd-apply` pops it -- so only `ctx.expand`, which
        // GROWS the path, can reach a cycle. `_step` below is where that happens and
        // where the message names the chain.
        if (el === -2) {
          throw kinded("expansion-cycle: the expansion does not terminate", "refused", "expansion-cycle");
        }
        if (el < 0) break;
        await this._step(doc, dr, el, memo);
        if (memo?.file) break;
      }
    } finally {
      // A TRAPPED MODULE IS NOT CALLED AGAIN (D1706): its tables may still be
      // borrowed by the call that trapped, so a cleanup call would trap anew and
      // throw over the named error (a generator's `generated-bytes` breach).
      if (!this._nome.dead) {
        this._x.nome_driver_drop(dr);
        // EVERY ACQUISITION RELEASED WHEN THE RUN ENDS, INCLUDING WHEN IT ENDS IN AN
        // ERROR -- SPEC §2.0.2. In a `finally` for exactly that reason: an expander
        // that throws, a cycle that is refused, anything at all, and the provider
        // still gets its things back. The module decides the ORDER (newest first) and
        // this runs the embedder's code for each.
        this._x.nome_release_all(h);
        this._giveBack();
      }
    }
    if (!memo?.file) this._nome._guardCall(() => this._x.nome_settle(this._id, h));
    this._checkStage(started);
    return doc;
  }

  // BG1a (D1623): `render`, the file handed to `sink` in order, 64 KiB at a
  // time -- a function of a chunk (awaited when it answers a promise) or a
  // WritableStream (each write awaited, so its backpressure holds; the stream
  // is not closed). The module holds the file as bytes and this hands them
  // over once emission ends. A sink that throws or rejects is the
  // error `sink-failed` (kind refused), after which it may hold a prefix.
  async renderTo(source, medium, sink) {
    const isStream = sink && typeof sink.getWriter === "function";
    if (!isStream && typeof sink !== "function")
      throw kinded("renderTo: the sink is neither a function nor a WritableStream", "config", "", TypeError);
    const file = await this.render(source, medium);
    const CHUNK = 65536;
    const writer = isStream ? sink.getWriter() : null;
    let sent = 0;
    try {
      for (let at = 0; at < file.length; at += CHUNK) {
        const chunk = file.slice(at, Math.min(at + CHUNK, file.length));
        if (writer) { await writer.ready; await writer.write(chunk); }
        else await sink(chunk);
        sent += chunk.length;
      }
    } catch (e) {
      throw kinded(`sink-failed: the output writer refused the file's bytes after ${sent} of them: ${e?.message ?? e}`, "refused", "sink-failed");
    } finally {
      if (writer) writer.releaseLock();
    }
  }

  // SPEC §8's stage 2: the positions a `<link>` or an `@import` reserved, filled.
  // AWAITED, in rounds -- see `resolveRounds`. Answers how many were filled, which
  // is the same number the four blocking hosts' `Resolve` answers.
  async render(source, medium) { return this._render(source, medium, { takes: [], at: 0 }); }

  async _render(source, medium, memo) {
    if (!this._packs && this._generators.size === 1 && typeof this._x.nome_window_open === "function") {
      memo.trial = { source, medium };
    }
    const doc = await this._expandWith(source, memo);
    try {
      if (memo.file) {
        this.missingHyphenation = this.missingSegmentation = this.princeCompat = "";
        return memo.file;
      }
      await this.resolve(doc);
      const m = this._x.nome_medium(medium.inline, medium.firstRoom,
                                    medium.nextRoom, medium.mode, medium.dir);
      let projection=-1;
      try {
        // A BUNDLED FACE NO USED FAMILY LIST REACHED is fetched only when layout
        // asks for it (R1): the module then wants it, this side supplies it as
        // in a resolve round, and the projection is made again.
        for (;;) {
          let started=performance.now();
          projection=this._nome._guardCall(()=>this._x.nome_project(this._id,doc._h,m));
          if(projection<0)throw kinded("nome: cannot project document","internal");
          this._checkStage(started);
          // B15's warning, as the native hosts' projections carry it.
          this.missingHyphenation=this._nome._said(this._x.nome_projection_missing_hyphenation(projection));
          this.missingSegmentation=this._nome._said(this._x.nome_projection_missing_segmentation(projection));
          // B26's warning: the Prince names nome does not map, with prince-compat on.
          this.princeCompat=this._nome._said(this._x.nome_projection_prince_compat(projection));
          if (await supplyRenderAssets(this, doc) > 0) {
            this._x.nome_projection_drop(projection);
            projection = -1;
            continue;
          }
          // D1462: what the config's `Packs` obtained for this render's
          // warnings, registered on a copy of the config and rendered again;
          // with none, or nothing missing, this is the render it always was.
          const next = this._packs ? await this._packs._answer(this, projection) : null;
          if (next) {
            const again = next.build();
            const out = await again._render(source, medium, memo);
            this.missingHyphenation = again.missingHyphenation;
            this.missingSegmentation = again.missingSegmentation;
            this.princeCompat = again.princeCompat;
            return out;
          }
          started=performance.now();
          this._nome._entropy();
          const n = this._nome._raster.emit(this._rasterBackend,
            () => this._nome._guardCall(() => this._x.nome_emit_projected(this._id, doc._h, projection)));
          if (n < -1) {
            throw kinded(this._nome._said(-2 - n), "refused", "raster-backend-failed");
          }
          if (n < 0) throw kinded("nome: cannot emit document", "internal");
          this._checkStage(started);
          // Copied before asking what was wanted: that answer reuses the result buffer.
          const out = new Uint8Array(this._x.memory.buffer, this._x.nome_result_ptr(), n).slice();
          if (await supplyRenderAssets(this, doc) > 0) {
            this._x.nome_projection_drop(projection);
            projection = -1;
            continue;
          }
          return out;
        }
      } finally {
        if (!this._nome.dead) {this._x.nome_projection_drop(projection);this._x.nome_medium_drop(m);}
      }
    } finally {
      if (!this._nome.dead) doc.drop();
    }
  }

  async resolve(doc) {
    const started=performance.now();const result=await resolveRounds(this, doc);
    this._checkStage(started);return result;
  }

  // The lazy-expansion diagnostic (BG2a, D1642; SPEC 2.0.4): a line per shadow host
  // this engine expanded in `doc`, in the order it expanded them -- its tag name, its
  // node number and `lazy`, or `eager` and the first reason it could not be laid out
  // as it is reached. "" when none. Asked after `resolve`; every render is still
  // eager (BG2b acts on it).
  lazyEligibility(doc) {
    return this._nome._said(this._x.nome_lazy_eligibility(this._id, doc._h));
  }

  // WHATEVER THE MODULE HAS DECIDED TO GIVE BACK, given back. Reading the list
  // clears it, so nothing is released twice -- which is SPEC §2.0.2's "a second
  // release is a no-op" enforced at the boundary rather than trusted.
  _giveBack() {
    const handles = this._nome._saidInts(this._x.nome_released());
    for (const k of handles) {
      const thing = this._things.get(k);
      this._things.delete(k);
      if (this._provider && thing !== undefined) {
        try {
          this._provider.release(thing);
        } catch {
          // A PROVIDER THAT THROWS ON RELEASE DOES NOT STOP THE SWEEP, because the
          // rest of the acquisitions are still outstanding and SPEC §2.0.2 says they
          // come back.
        }
      }
    }
  }

  // ONE ELEMENT RUN AND ITS ANSWER APPLIED -- the body the fixpoint loop and
  // `ctx.expand` SHARE, so that neither can expand out of turn, skip the cycle check
  // or forget to count. The Go half factored this out for the same reason (D190) and
  // the reason is the same here: two copies of "run an expander" is two chances to
  // disagree about what running one means.
  async _step(doc, dr, el, memo = null) {
    const g = this._generators.get(doc.tagName(el));
    if (g) return this._generate(doc, dr, el, g, memo);
    const f = this._expanders.get(doc.tagName(el));
    // AN UNREGISTERED TAG IS NOT PENDING, so this is unreachable -- and an empty
    // answer rather than a throw keeps it that way if it ever is.
    const a = f ? await f(new ExpandContext(this, doc, dr, el)) : {};
    // AND AN ANSWER FROM A DISCONNECTED EXPANDER IS DISCARDED, IN FULL (SPEC
    // §2.0.2): the element it describes is no longer in the document, so applying it
    // would write into a tree nothing can reach -- and keeping it silently would make
    // the output depend on the traversal order that orphaned it. The element is still
    // applied with NO parts, because that is what pops it off the path and counts it.
    const live = this._x.nome_is_live(doc._h, el) === 1;
    const parts = (live ? [a && a.shadow, a && a.children, a && a.state] : ["", "", ""])
      .map((t) => this._nome._send(t || ""));
    // GUARDED because this is where the EXPANSION BUDGET breaches (SPEC §5.5): the
    // count grows where an answer is applied.
    this._nome._guardCall(() =>
      this._x.nome_driver_apply(dr, doc._h, el, parts[0][0], parts[0][1],
                                parts[1][0], parts[1][1],
                                parts[2][0], parts[2][1]));
    for (const [q, m] of parts) this._nome._free(q, m);
  }

  // A GENERATOR ELEMENT RUN (BG3b, SPEC §2.0.5): open (or the render's memo),
  // every chunk handed to the module in order -- which charges it and answers
  // the next `want` -- the source closed once on every path, the answer
  // applied. The JS form drains at expansion, as every host does today; the
  // module holds the rows, not this side. `memo` is the render's, else none.
  async _generate(doc, dr, el, g, memo) {
    const tag = doc.tagName(el), h = doc._h;
    const at = memo ? memo.at++ : -1;
    const keep = memo !== null && !g.replayable;
    const kept = keep ? memo.takes[at] : undefined;
    const failed = (where, e) => {
      const why = e instanceof Error ? e.message : String(e);
      const [p, n] = this._nome._send(why);
      let message;
      try { message = this._nome._said(this._x.nome_gen_failed(h, el, where, p, n)); } finally { this._nome._free(p, n); }
      const err = kinded(message, "refused", "generator-failed");
      err.cause = e;
      return err;
    };
    let frame, rows = null, take = null;
    if (kept && kept.tag === tag && kept.done) {
      frame = kept.frame;
    } else {
      let got;
      try { got = await g.open(new ExpandContext(this, doc, dr, el)); } catch (e) { throw failed(-1, e); }
      frame = { head: String(got?.head ?? ""), tail: String(got?.tail ?? ""), state: String(got?.state ?? "") };
      rows = got?.rows ?? null;
      if (!rows || typeof rows.next !== "function") throw failed(-1, new TypeError("open answered no rows (an iterator)"));
      if (keep) { take = { tag, frame, chunks: [], done: false }; memo.takes[at] = take; }
    }
    const close = () => {
      const c = typeof rows.close === "function" ? rows.close : rows.return;
      return typeof c === "function" ? c.call(rows) : undefined;
    };
    const send = (f, ...texts) => {
      const parts = texts.map((t) => this._nome._send(t));
      try { return this._nome._guardCall(() => f(...parts.flat())); }
      finally { if (!this._nome.dead) for (const [q, m] of parts) this._nome._free(q, m); }
    };
    if (memo?.trial && g.replayable && at === 0) {
      const { source, medium } = memo.trial;
      memo.trial = null;
      const m = this._x.nome_medium(medium.inline, medium.firstRoom, medium.nextRoom, medium.mode, medium.dir);
      try {
        passes: for (;;) {
          let want;
          try {
            want = send((...a) => this._x.nome_window_open(this._id, h, el, m, ...a),
              source, frame.head, frame.tail, frame.state);
            if (want === -1) break passes; // use this still-unread iterator below
            for (let k = 0; want > 0; k++) {
              let r;
              try { r = await rows.next(want); } catch (e) { throw failed(k, e); }
              const feed = (...a) => this._x.nome_window_feed(this._id, h, ...a);
              want = !r || r.done ? this._nome._guardCall(() => feed(0, -1)) : send(feed, String(r.value ?? ""));
              for (let round = 0; want === -3 && round < 16; round++) {
                if (!(await supplyRenderAssets(this, doc))) { want = -1; break; }
                want = this._nome._guardCall(() => feed(0, -2));
              }
              // -4: the rows differ from an earlier pass's (B38). An error,
              // the module's `generator-failed` sentence, never a drain.
              if (want === -4) {
                throw kinded(this._nome._said(this._x.nome_window_failed(h)), "refused", "generator-failed");
              }
            }
          } catch (e) {
            try { await close(); } catch { /* keep the first failure */ }
            throw e;
          }
          try { await close(); } catch (e) { throw failed(-2, e); }
          if (want === -2) {
            const n = this._x.nome_window_take(h);
            memo.file = new Uint8Array(this._x.memory.buffer, this._x.nome_result_ptr(), n).slice();
            return;
          }
          if (want !== 0) return this._generate(doc, dr, el, g, memo);
          try {
            const next = await g.open(new ExpandContext(this, doc, dr, el));
            rows = next?.rows;
            if (!rows || typeof rows.next !== "function") throw new TypeError("open answered no rows");
            frame = { head: String(next.head ?? ""), tail: String(next.tail ?? ""), state: String(next.state ?? "") };
          } catch (e) { throw failed(-1, e); }
        }
      } finally { if (!this._nome.dead) this._x.nome_medium_drop(m); }
    }
    try {
      let want = send((...a) => this._x.nome_gen_open(this._id, h, el, ...a), frame.head, frame.tail, frame.state);
      if (rows === null) {
        for (const c of kept.chunks) want = send((...a) => this._x.nome_gen_chunk(this._id, h, el, ...a), c);
      } else {
        for (let k = 0; ; k++) {
          let r;
          try { r = await rows.next(want); } catch (e) { throw failed(k, e); }
          if (!r || r.done) break;
          const c = String(r.value ?? "");
          if (take) take.chunks.push(c);
          want = send((...a) => this._x.nome_gen_chunk(this._id, h, el, ...a), c);
        }
        if (take) take.done = true;
      }
    } catch (e) {
      // CLOSE ALWAYS RUNS; its own error is dropped while another is in flight.
      if (rows) { try { await close(); } catch { /* dropped */ } }
      throw e;
    }
    if (rows) { try { await close(); } catch (e) { throw failed(-2, e); } }
    this._nome._guardCall(() => this._x.nome_gen_apply(dr, h, el));
  }

  // The one-call path, for an engine with no expanders: the whole of stage 0 and
  // stage 1 inside the module, which is what the four blocking hosts do.
  expandSync(source) {
    const started=performance.now();
    const [p, n] = this._nome._send(source);
    // GUARDED, because this is where nome's named errors come from: a document
    // carrying two registry comments is REFUSED (SPEC §2.0.1) and a breached limit is
    // reported by name (SPEC §5.5), and both are a trap in this build.
    const h = this._nome._guardCall(() => this._x.nome_expand(this._id, p, n));
    this._nome._free(p, n);
    if (h < 0) throw kinded("nome: the engine refused the document", "internal");
    this._checkStage(started);
    return new Document(this._nome, this._x, h);
  }
}

// SPEC §8's STAGE 2, as a loop this side owns -- the resolve phase's half of SPEC
// §2.0.3, and the exact shape `expand` has for stage 1.
//
// EACH ROUND RESOLVES AS FAR AS IT CAN, then says what it wanted and could not have.
// This side fetches those (awaiting), supplies them, and goes round again. It
// terminates because a round either fills a position or learns it cannot, and an
// `@import` can only name URLs in the round it arrived in.
//
// AND A FETCH THAT FAILS IS SUPPLIED AS ABSENT rather than left unanswered. Absence
// is FINAL (SPEC §5.3) where "not yet" is not, so a URL nothing can provide has to be
// said to be missing -- otherwise the next round wants it again and the loop does not
// end.
// WHAT THE MODULE WANTED AND DID NOT HAVE, FETCHED AND SUPPLIED -- one round's worth.
// Shared by the resolve phase's loop and by `ctx.resource`, because "fetch what it
// asked for" is one operation and two copies of it would be two chances to disagree
// about which cache the answer lands in.
// Font bytes load only when kin requests a nome-font URL. Keep them out of wasm.
async function bundledFont(url) {
  const pack = await import("@3sln/nome-fonts").catch(() => import("../fonts/index.mjs"));
  return readPackedAsset(pack.fontURL(url.slice(10)), "bundled-font-fetch");
}

// An optional package, by its own name or, where a bare name cannot resolve (a Worker: an import
// map does not reach one), by the relative path the same package has beside `nome.mjs` -- the
// layout `fonts/index.mjs` already has (D1601: sdk/fonts-<pack>/, sdk/hyphenation/, which is what
// the playground serves). Not found either way is an absent pack: `null`; any other failure throws.
async function optionalPack(bare, relative) {
  const absent = (error) => error.code === "ERR_MODULE_NOT_FOUND" || error instanceof TypeError;
  try {
    return await import(bare);
  } catch (error) {
    if (!absent(error)) throw error;
  }
  try {
    return await import(relative);
  } catch (error) {
    if (!absent(error)) throw error;
    return null;
  }
}

// An optional pack's face (B9): the caller's source, or the pack's own package.
async function packFont(entry) {
  let source = entry.source;
  if (typeof source === "function") source = await source();
  if (source === undefined) {
    const pack = await optionalPack("@3sln/nome-fonts-" + entry.pack, "../fonts-" + entry.pack + "/index.mjs");
    if (pack === null) return null;
    source = pack.fontURL;
  }
  if (source instanceof Uint8Array) return source;
  return readPackedAsset(source instanceof URL ? source : new URL(source), "font-pack-fetch");
}

async function readPackedAsset(source, diagnostic) {
  if (source.protocol === "file:") {
    const fs = await import("node:fs/promises");
    return new Uint8Array(await fs.readFile(source));
  }
  const response = await fetch(source);
  if (!response.ok) throw kinded(diagnostic + ": " + response.status, "refused", diagnostic);
  return new Uint8Array(await response.arrayBuffer());
}

// The module asks for the optional pattern pack only during layout of a
// word that uses it. Concurrent documents share one acquisition.
async function supplyHyphenation(engine) {
  const owner = engine._nome;
  const x = engine._x;
  owner._hyphenation ??= (async () => {
    const pack = await optionalPack("@3sln/nome-hyphenation", "../hyphenation/index.mjs");
    if (pack === null) {
      owner._guardCall(() => x.nome_hyphenation_absent());
      return false;
    }
    const data = await readPackedAsset(pack.hyphenationURL, "hyphenation-pack-fetch");
    return owner._guardCall(() => {
      const at = x.nome_alloc(data.length);
      try {
        new Uint8Array(x.memory.buffer, at, data.length).set(data);
        if (x.nome_hyphenation_supply(at, data.length) !== 1) {
          throw kinded("nome: hyphenation-pack-integrity", "config", "hyphenation-pack-integrity");
        }
        return true;
      } finally {
        owner._free(at, data.length);
      }
    });
  })().catch((error) => {
    owner._hyphenation = undefined;
    throw error;
  });
  return owner._hyphenation;
}

function supplyRenderAssets(engine, doc) {
  if (!engine._x.nome_hyphenation_wanted?.()) return supplyWanted(engine, doc);
  return Promise.all([supplyHyphenation(engine), supplyWanted(engine, doc)])
    .then(([dictionary, resources]) => resources + Number(dictionary));
}

// One URL through the engine's resolvers: bytes, null (nothing answers it),
// or `{ kind, message }` (2 denied, 3 failed; a resolver that threw failed).
async function fetchThrough(engine, u) {
  const scheme = u.slice(0, u.indexOf(":"));
  let f = scheme === "nome-font" ? bundledFont : engine._resolvers.get(scheme);
  if (scheme === "nome-font") {
    const [fp, fn] = engine._nome._send(u);
    const face = engine._x.nome_font_id(fp, fn);
    engine._nome._free(fp, fn);
    const entry = engine._fontPacks.get(face);
    if (entry) f = () => packFont(entry);
  }
  if (!f) return null;
  try {
    return typeof f === "function" ? await f(u) : await stockResolve(engine, f, u);
  } catch (error) {
    return { kind: 3, message: error?.message ?? String(error) };
  }
}

async function supplyWanted(engine, doc) {
  const said = engine._nome._said(engine._x.nome_wanted(doc._h));
  const urls = said === "" ? [] : said.split("\n");
  if (urls.length === 0) return 0;
  // ALL OF THEM AT ONCE, which is SPEC §2.0.3's rule for expansion applied here:
  // "several things needed at once are requested as a set ... so a slow data source
  // is not serialised behind a slow file".
  const got = await Promise.all(urls.map(async (u) => [u, await fetchThrough(engine, u)]));
  for (const [u, b] of got) {
    const [up, un] = engine._nome._send(u);
    // AND A FETCH THAT FAILED IS SUPPLIED AS ABSENT rather than left unanswered.
    // Absence is FINAL (SPEC §5.3) where "not yet" is not, so a URL nothing can
    // provide has to be SAID to be missing -- otherwise the next round wants it
    // again and the loop does not end.
    if (b && !(b instanceof Uint8Array) && (b.kind===2 || b.kind===3)) {
      const [mp,mn]=engine._nome._send(b.message??"");
      engine._x.nome_supply_outcome(doc._h,up,un,b.kind,mp,mn);engine._nome._free(mp,mn);
    } else if (b === null || b === undefined || b.kind===1) {
      engine._x.nome_supply_absent(doc._h, up, un);
    } else {
      const bytes=b instanceof Uint8Array?b:b.bytes;
      const bp = engine._x.nome_alloc(bytes.length);
      new Uint8Array(engine._x.memory.buffer, bp, bytes.length).set(bytes);
      engine._x.nome_supply(doc._h, up, un, bp, bytes.length);
      engine._x.nome_dealloc(bp, bytes.length);
    }
    engine._nome._free(up, un);
  }
  return urls.length;
}

async function resolveRounds(engine, doc) {
  let filled = 0;
  for (;;) {
    // GUARDED because this is where the RESOURCE BYTE limits breach (SPEC §5.5).
    filled += engine._nome._guardCall(
      () => engine._x.nome_resolve(engine._id, doc._h));
    // ONE TERMINATION CONDITION AND NOT TWO, which is a correction: this loop
    // used to stop either when nothing was deferred OR when nothing was wanted,
    // and the second was redundant in a way that HID A BUG -- a mutation that
    // stopped the deferral count from being reset per call survived the gate,
    // because the empty want-list exited the loop anyway.
    //
    // THE TWO ARE THE SAME FACT. The module increments the count in exactly the
    // places its resolver answers "not yet", and its resolver records the URL in
    // exactly those places too -- so a positive count with an empty want-list is
    // not a case to handle, it is a contradiction. Throwing says so; exiting
    // quietly would answer a half-resolved document as though it were finished.
    if (engine._x.nome_deferred(doc._h) === 0) return filled;
    if (await supplyWanted(engine, doc) === 0) {
      throw kinded(
        "nome: the resolve phase deferred " +
        engine._x.nome_deferred(doc._h) +
        " positions and wanted nothing, which cannot both be true", "internal");
    }
  }
}

// WHAT AN EXPANDER MAY ASK, and no more: SPEC §7 needs expansion to be a pure
// function of what it was given, and a context that could reach anything could depend
// on anything. The element, its tag and its attributes -- read out of the document
// mid-expansion, which is exactly where the other four hosts read them.
//
// AND `resource` AND `acquire` ARE NOT HERE, which is P7.4's remaining leaf. The
// nearby fact is that an expander in THIS binding is JavaScript and can therefore
// fetch and await on its own, with the module not involved -- but that is the problem
// rather than the answer: SPEC §2.0.2 says resources go through the context "so that
// caching and determinism hold", and an expander reaching for `fetch` is outside the
// cache, outside the deterministic replay and outside the acquisition lifecycle the
// engine owns. The document-side half is the RESOLVE PHASE and not stage 1 -- SPEC
// §2.1 says stage 1 opens nothing, so a `<link>` is a reserved place until
// `Document::resolve` fetches it through the config's resolver closures. That is the
// call this SDK does not expose at all yet, and exposing it means turning it into a
// machine the way the fixpoint became one.
export class ExpandContext {
  constructor(engine, doc, dr, el) {
    this._eng = engine;
    this._doc = doc;
    this._dr = dr;
    this._el = el;
  }

  // The document being expanded. AVAILABLE MID-EXPANSION AND THAT IS THE POINT:
  // `expand` has not returned yet, so an expander has no other way to reach the tree
  // it is part of -- and `ctx.expand(node)` takes a node, which has to come from
  // somewhere.
  document() { return this._doc; }

  element() { return this._el; }
  tagName() { return this._doc.tagName(this._el); }
  attr(name) { return this._doc.attr(this._el, name); }

  // Whether the CALLER is still in the tree. False means stop: anything computed now
  // is discarded, and that is a rule rather than a courtesy (SPEC §2.0.2).
  live() { return this._eng._x.nome_is_live(this._doc._h, this._el) === 1; }

  // Another element's recorded state. ABSENT IS NOT EMPTY, which the annotation is
  // careful about and so is this: `has` is the first question and the string alone
  // cannot say.
  state(node) {
    // A NODE INSIDE ANOTHER HOST'S SHADOW TREE, asked from outside it, is that
    // host reached into (BG2a, D1642).
    this._eng._x.nome_note_reach(this._doc._h, this._el, node);
    const k = this._eng._x.nome_expanded(this._doc._h, node);
    return { has: k === 2, state: this._doc.expandedState(node) };
  }

  // `ctx.resource(ref)` -- SPEC §2.0.2's fourth point. The reference is resolved
  // against the DOCUMENT'S BASE by the registry (SPEC §5.3 rule 3), so an expander
  // writes the same relative reference the markup around it would.
  //
  // AWAITED, AND THROUGH THE SAME CACHE THE RESOLVE PHASE USES. This is the rule and
  // not an optimisation: a JavaScript expander could call `fetch` itself, and one that
  // did would be outside the cache, outside the deterministic replay, and outside the
  // acquisition lifecycle the engine owns. Answers the bytes, or null.
  async resource(ref) {
    const x = this._eng._x;
    const h = this._doc._h;
    const [p, n] = this._eng._nome._send(ref);
    let r = x.nome_ctx_resource(this._eng._id, h, p, n);
    if (r === -2) {
      // NOT YET: the module has recorded what it wants, so fetch that and ask once
      // more. Once is enough -- a supply turns "not yet" into a final answer.
      await supplyWanted(this._eng, this._doc);
      r = x.nome_ctx_resource(this._eng._id, h, p, n);
    }
    this._eng._nome._free(p, n);
    if (r < 0) return null;
    const at = x.nome_result_ptr();
    return new Uint8Array(x.memory.buffer, at, r).slice();
  }

  // `ctx.acquire(key, options)` -- SPEC §2.0.2. AWAITED, which is why §2.0.3 makes it
  // continuation-passing in the first place: a data source is asynchronous in every
  // language an embedder is likely to use.
  //
  // THE THING IS RECORDED WITH THE MODULE BEFORE IT IS HANDED BACK, so that an
  // expander which forgets to release does not leak: the end-of-run sweep knows about
  // it either way. `undefined` when no provider is registered, which is a component
  // asking for something this embedder does not supply and is not an error.
  async acquire(key, options) {
    const eng = this._eng;
    if (!eng._provider) return undefined;
    const thing = await eng._provider.acquire(key, options);
    const handle = eng._nextThing++;
    eng._things.set(handle, thing);
    const [p, n] = eng._nome._send(key);
    const took = eng._x.nome_acquire(this._doc._h, handle, p, n);
    eng._nome._free(p, n);
    if (took !== 1) {
      eng._things.delete(handle);
      return undefined;
    }
    return thing;
  }

  // `ctx.release(thing)` -- give one back early. A SECOND RELEASE IS A NO-OP (SPEC
  // §2.0.2): the module decides whether this acquisition was still outstanding, and
  // the embedder's `release` runs only if it was.
  release(thing) {
    const eng = this._eng;
    for (const [k, v] of eng._things) {
      if (v === thing) {
        eng._x.nome_release(this._doc._h, k);
        eng._giveBack();
        return;
      }
    }
  }

  // `ctx.expand(node)` -- SPEC §2.0.2: ANOTHER ELEMENT EXPANDED TO COMPLETION BEFORE
  // THIS ONE RESUMES, so that what this expander then reads is finished rather than
  // half-built.
  //
  // AWAITED, AND RE-ENTRANT. `xd-force` names ONE element -- the OUTERMOST still
  // waiting -- so this loops, and each element it names runs through the same `_step`
  // the fixpoint loop uses, which may itself await and may itself call back in here.
  // That nesting is the whole reason the loop belongs to this side: the module is not
  // on the stack while any of it happens.
  async expand(node) {
    const x = this._eng._x;
    const h = this._doc._h;
    const r = { outcome: "expanded", state: "", has: false,
                live: this.live() };
    x.nome_note_reach(h, this._el, node);
    if (x.nome_is_custom(h, node) !== 1) {
      r.outcome = "not-custom";
      return r;
    }
    if (x.nome_driver_has_expander(this._dr, h, node) !== 1) {
      r.outcome = "no-expander";
      const st = this.state(node);
      r.state = st.state;
      r.has = st.has;
      return r;
    }
    if (x.nome_driver_pending(this._dr, h, node) !== 1) {
      r.outcome = "already-expanded";
      const st = this.state(node);
      r.state = st.state;
      r.has = st.has;
      return r;
    }
    while (x.nome_driver_pending(this._dr, h, node) === 1) {
      const want = x.nome_driver_force(this._dr, h, node);
      // A CYCLE IS REFUSED AND NOT BROKEN (SPEC §2.0.2). Breaking one arbitrarily,
      // or answering "absent", would make the output depend on which element the
      // traversal reached first -- which is what §7 cannot allow. The PATH is still
      // there to name, so the refusal says which chain reached it.
      if (want === -2) {
        const chain = this._eng._nome._saidInts(x.nome_driver_path(this._dr))
          .map((n) => this._doc.tagName(n));
        throw kinded(
          "expansion-cycle: `" + this._doc.tagName(node) + "` is already being expanded -- " +
          chain.join(" -> ") + " -> " + this._doc.tagName(node), "refused", "expansion-cycle");
      }
      if (want < 0) break;
      await this._eng._step(this._doc, this._dr, want);
    }
    r.live = this.live();
    const st = this.state(node);
    r.state = st.state;
    r.has = st.has;
    return r;
  }
}

// One document's DOM, built node by node (D1467). Nodes are numbers; a node is made
// detached and attached once with `append`. Namespaces are URIs ("" is none). A
// refusal throws, with the builder's sentence.
export class TreeBuilder {
  static HTML = "http://www.w3.org/1999/xhtml";
  static SVG = "http://www.w3.org/2000/svg";
  static MATHML = "http://www.w3.org/1998/Math/MathML";
  static XLINK = "http://www.w3.org/1999/xlink";
  static XML = "http://www.w3.org/XML/1998/namespace";
  static XMLNS = "http://www.w3.org/2000/xmlns/";

  constructor(nome, x, h, xml) {
    this._nome = nome;
    this._x = x;
    this._h = h;
    this._xml = xml;
  }

  get xml() { return this._xml; }

  _strs(strs, f) {
    const sent = strs.map((s) => this._nome._send(s));
    try {
      return this._checked(this._nome._guardCall(() => f(...sent.flat())));
    } finally {
      for (const [p, n] of sent) this._nome._free(p, n);
    }
  }

  // A REFUSAL IS -1 AND A SENTENCE, not a trap: the module stays usable.
  _checked(r) {
    if (r < 0) throw this._nome._error(this._nome._said(this._x.nome_tree_error()), "tree");
    return r;
  }

  _live() {
    if (this._h < 0) throw kinded("nome: tree: this tree has been expanded; build another", "tree");
    return this._h;
  }

  _take() {
    const h = this._live();
    this._h = -1;
    return h;
  }

  get document() { return this._checked(this._x.nome_tree_document(this._live())); }
  element(namespace, name) {
    const t = this._live();
    return this._strs([namespace, name], (a, b, c, d) => this._x.nome_tree_element(t, a, b, c, d));
  }
  attr(el, namespace, name, value) {
    const t = this._live();
    this._strs([namespace, name, value], (a, b, c, d, e, f) => this._x.nome_tree_attr(t, el, a, b, c, d, e, f));
  }
  text(data) {
    const t = this._live();
    return this._strs([data], (a, b) => this._x.nome_tree_text(t, a, b));
  }
  comment(data) {
    const t = this._live();
    return this._strs([data], (a, b) => this._x.nome_tree_comment(t, a, b));
  }
  processingInstruction(target, data) {
    const t = this._live();
    return this._strs([target, data], (a, b, c, d) => this._x.nome_tree_pi(t, a, b, c, d));
  }
  doctype(name, publicId = "", systemId = "") {
    const t = this._live();
    return this._strs([name, publicId, systemId], (a, b, c, d, e, f) => this._x.nome_tree_doctype(t, a, b, c, d, e, f));
  }
  append(parent, child) {
    const t = this._live();
    this._checked(this._x.nome_tree_append(t, parent, child));
  }
}

export class Document {
  constructor(nome, x, handle) {
    this._nome = nome;
    this._x = x;
    this._h = handle;
  }

  // Every element in document order, shadow trees included.
  elements() {
    return this._nome._saidInts(this._x.nome_elements(this._h));
  }

  documentElement() { return this._x.nome_document_element(this._h); }
  quirks() { return this._x.nome_quirks(this._h) === 1; }

  tagName(el) {
    return this._nome._said(this._x.nome_tag_name(this._h, el));
  }

  childText(el) {
    return this._nome._said(this._x.nome_child_text(this._h, el));
  }

  // The element's shadow root node, or -1 for an element with none. NOT THE SAME
  // QUESTION AS `shadowText`, which answers "" for both an absent shadow root and an
  // empty one -- and SPEC §2.0.1 makes those different documents.
  shadowRoot(el) { return this._x.nome_shadow_root(this._h, el); }

  shadowText(el) {
    return this._nome._said(this._x.nome_shadow_text(this._h, el));
  }

  // What the document records about this element's expansion: 0 no annotation, 1
  // annotated with no payload, 2 annotated with one. THREE AND NOT TWO, because SPEC
  // §2.0.1 makes recording nothing and recording the empty string different facts.
  expanded(el) { return this._x.nome_expanded(this._h, el); }

  // The payload the annotation carries, or "" for an element with none -- and for one
  // whose annotation has no payload, which `expanded` is how you tell apart.
  expandedState(el) {
    return this._nome._said(this._x.nome_expanded_state(this._h, el));
  }

  // How many resource bytes this document has charged against SPEC §5.5's total --
  // which is the DOCUMENT'S and not any one registry's, because the resolve phase runs
  // in rounds and `ctx.resource` has a registry of its own.
  resourceBytes() { return this._x.nome_resource_bytes(this._h); }

  // How many acquisitions are still outstanding -- SPEC §2.0.2's lifecycle, which is
  // otherwise invisible from outside: "every acquisition released by the time the run
  // has ended" is a claim only asking can check.
  outstanding() { return this._x.nome_outstanding(this._h); }

  registryComment() {
    return this._nome._said(this._x.nome_registry_comment(this._h));
  }

  attr(el, name) {
    const [p, n] = this._nome._send(name);
    const r = this._nome._said(this._x.nome_attr(this._h, el, p, n));
    this._nome._free(p, n);
    return r;
  }

  // The computed value of a property, as CSS text -- or the property's initial
  // value when nothing declared it.
  value(el, property) {
    const [p, n] = this._nome._send(property);
    const r = this._nome._said(this._x.nome_value(this._h, el, p, n));
    this._nome._free(p, n);
    return r;
  }

  // AND A DOCUMENT IS DROPPED EXPLICITLY, because a wasm module has no finalizer a
  // JavaScript object can reach: the handle table on the other side keeps it alive
  // until this says otherwise.
  drop() { this._x.nome_drop(this._h); }
}

// --- SCENES: A DOCUMENT AND ITS TIMELINE (VT1, VT2; SPEC-VT) -----------------
//
// The native SDKs' `Scene` over the module's `nome_scene*` handles. A scene's
// errors come back as ANSWERS (-2 and `nome_scene_error`), never as traps, so
// a bad time, a refused timeline or a wrong frame setting throws an ordinary
// error with `kind` and `code` and the instance carries on.

// The module's last scene error, thrown as every SDK error is (D1535).
function sceneError(nome, x) {
  const said = nome._said(x.nome_scene_error());
  const [kind, code, ...rest] = said.split("\t");
  return kinded(rest.join("\t"), kind || "internal", code ?? "");
}

// A string in, the module's answer (a length) checked, the result read.
function sceneCall(nome, x, f) {
  const n = nome._guardCall(f);
  if (n === -2) throw sceneError(nome, x);
  if (n === -1) throw kinded("nome: the scene has been dropped", "refused", "vt-dropped");
  return n;
}

/**
 * An exact scene time (VT-21): a rational number of seconds, kept as its
 * canonical text (`2.5s`, `1001/24000s`). Made by `nome.time(text)` or
 * `nome.frameTime(index, fps)`; the scene calls also take the text itself.
 */
export class Time {
  #text;
  constructor(text) { this.#text = text; Object.freeze(this); }
  get text() { return this.#text; }
  toString() { return this.text; }
  toJSON() { return this.text; }
}

function timeText(nome, t) {
  if (t instanceof Time) return t.text;
  if (typeof t === "string" && t !== "" && !t.includes("\n")) return t;
  throw nome._error("vt-time: a time is a Time or its text, such as `2.5s`");
}

function settingLines(nome, settings) {
  let out = "";
  for (const [k, v] of Object.entries(settings ?? {})) {
    const value = String(v);
    if (k.includes("=") || k.includes("\n") || value.includes("\n"))
      throw nome._error(`setting-unknown: the frame setting \`${k}\` cannot carry \`=\` in its name or a line break`, "config");
    out += `${k}=${value}\n`;
  }
  return out;
}

export class Scene {
  constructor(engine, h, load) {
    this._engine = engine;
    this._nome = engine._nome;
    this._x = engine._x;
    this._h = h;
    this._load = load;
    this._busy = false;
    // VT6: the decoder's open sessions by source URL, and the URLs answered
    // since the last close (a second ask for one is the module's mistake).
    this._sessions = new Map();
    this._answered = new Set();
  }

  // VT6: a plan (`nome_scene_batch`, `nome_scene_sequence`) that answered -4
  // wanted its media opened: opened through the decoder and planned again.
  async _plan(call) {
    for (;;) {
      const n = sceneCall(this._nome, this._x, call);
      if (n !== -4) return n;
      if (await supplyMedia(this) === 0) throw kinded("nome: a plan wanted media and named none", "internal");
    }
  }

  // A step's -4: what the frame wanted, resources and media both, supplied.
  async _supplyStep() {
    const [r, m] = [await supplyWanted(this._engine, { _h: this._load }), await supplyMedia(this)];
    if (r + m === 0) throw kinded("nome: a frame wanted resources and named none", "internal");
  }

  _handle() {
    if (this._h < 0) throw kinded("nome: the scene has been dropped", "refused", "vt-dropped");
    return this._h;
  }

  // Every timeline diagnostic, errors first in file order, and after the
  // first frame whose content ran past its page, `vt-frame-overflow`.
  diagnostics() {
    const h = this._handle();
    return JSON.parse(this._nome._said(sceneCall(this._nome, this._x, () => this._x.nome_scene_diagnostics(h))) || "[]");
  }

  // The authored size in CSS px: the timeline's `size`, the `frame-size`
  // setting, or 1920x1080.
  size() {
    const h = this._handle();
    const [width, height] = this._nome._saidInts(sceneCall(this._nome, this._x, () => this._x.nome_scene_size(h)));
    return { width, height };
  }

  // The timeline in canonical form, which `nome timeline fmt` writes; it
  // refuses a timeline with errors.
  canonical() {
    const h = this._handle();
    return this._nome._said(sceneCall(this._nome, this._x, () => this._x.nome_scene_canonical(h)));
  }

  /**
   * The frames at `times` (Times or their text; any order, repeats allowed)
   * under one settings record (`output-format`, `output-scale`, `raster-dpi`,
   * ...), as an async iterator of `{ frame, indices }`: each distinct frame
   * once, with the indices in `times` it answers. The first time comes first,
   * then the rest in time order, walking the scene forward once; the scene
   * keeps its live state for the next batch (VT-27). Leaving the loop, or
   * `signal` aborting, cancels what was not yet rendered.
   */
  frames(times, settings = {}, options = {}) { return this._frames(times, settings, options); }

  async *_frames(times, settings, { signal } = {}) {
    const h = this._handle();
    if (this._busy) throw kinded("vt-busy: a scene renders one batch at a time; finish or leave the other loop first", "refused", "vt-busy");
    const [tp, tn] = this._nome._send(Array.from(times, (t) => timeText(this._nome, t)).join("\n"));
    const [sp, sn] = this._nome._send(settingLines(this._nome, settings));
    let batch = -1;
    this._busy = true;
    try {
      try {
        batch = await this._plan(() => this._x.nome_scene_batch(h, tp, tn, sp, sn));
      } finally {
        this._nome._free(tp, tn);
        this._nome._free(sp, sn);
      }
      for (;;) {
        signal?.throwIfAborted();
        const n = this._nome._guardCall(() => this._x.nome_scene_batch_next(batch));
        if (n === -3) return;
        // THE FRAME WANTED SOMETHING (a bundled face, an image, a decoded
        // picture): supplied through the engine's resolvers and the media
        // decoder, and the same frame made again.
        if (n === -4) { await this._supplyStep(); continue; }
        if (n === -2) throw sceneError(this._nome, this._x);
        if (n < 0) throw kinded("nome: the batch has been dropped", "internal");
        const frame = new Uint8Array(this._x.memory.buffer, this._x.nome_result_ptr(), n).slice();
        const indices = this._nome._saidInts(this._x.nome_scene_batch_indices(batch));
        yield { frame, indices };
      }
    } finally {
      this._busy = false;
      if (batch >= 0 && !this._nome.dead) this._x.nome_scene_batch_drop(batch);
    }
  }

  /**
   * `frames` with a callback, the native SDKs' `renderFrames`: `each(index,
   * frame)` for every time requested, a shared frame once per index; answering
   * true cancels the rest. Resolves when the batch ends or is cancelled.
   */
  async renderFrames(times, settings, each, options = {}) {
    for await (const { frame, indices } of this.frames(times, settings, options)) {
      for (const i of indices) if (await each(i, frame)) return;
    }
  }

  // Frame `at`: page 1 of the state at `at` on the frame medium.
  async renderFrame(at, settings = {}) {
    for await (const { frame } of this.frames([at], settings)) return frame;
    throw kinded("nome: the batch answered no frame", "internal");
  }

  /**
   * VT5: the frame sequence `seq` (`{ range: "A..B", fps: "24000/1001" }`,
   * either may be empty) as an async iterator of pictures `{ index, span,
   * time, width, height, pixels, damage }` (premultiplied RGBA8), each drawn
   * as the next frame of one chain, so only what changed is redrawn. `info`
   * (the stream information) is the iterator's first value when `withInfo`.
   */
  sequence(seq = {}, settings = {}, options = {}) { return this._sequence(seq, settings, options); }

  async *_sequence(seq, settings, { signal, formats = ["rgba8"], withInfo = false, audio = 0 } = {}) {
    const h = this._handle();
    if (this._busy) throw kinded("vt-busy: a scene renders one batch at a time; finish or leave the other loop first", "refused", "vt-busy");
    const nome = this._nome, x = this._x;
    const parts = [String(seq.range ?? ""), String(seq.fps ?? ""), settingLines(nome, settings), formats.join("\n")].map((v) => nome._send(v));
    let plan = -1;
    this._busy = true;
    try {
      let info;
      try {
        // VT7: `audio` 0 is no encoder, 1 an encoder that takes audio (its
        // plan's sources fetched below), 2 one that does not (`vt-audio-dropped`).
        const planIt = async () => {
          plan = await this._plan(() => x.nome_scene_sequence(h, ...parts.flat(), audio));
          const got = JSON.parse(nome._said(x.nome_scene_sequence_info(plan)));
          // The plan arrives as its canonical text: parsed, it keeps the text
          // as `json` (not enumerable), the bytes every host agrees on.
          const text = got.audio;
          got.audio = text ? JSON.parse(text) : null;
          if (got.audio) Object.defineProperty(got.audio, "json", { value: text, enumerable: false });
          return got;
        };
        info = await planIt();
        if (audio === 1 && info.audio) {
          // THE SOURCES' BYTES come through the engine's resolvers, as a media
          // source's do. One that does not load is told to the module, which
          // plans again without it and says `vt-media-load`.
          const got = new Map(), told = new Set();
          for (;;) {
            const lost = await loadAudioSources(this._engine, h, info.audio, got, told);
            if (lost === 0) break;
            x.nome_scene_sequence_drop(plan);
            plan = -1;
            info = await planIt();
          }
        }
      } finally {
        for (const [p, n] of parts) nome._free(p, n);
      }
      info.start = new Time(info.start);
      info.duration = new Time(info.duration);
      if (withInfo) yield info;
      for (;;) {
        signal?.throwIfAborted();
        const n = nome._guardCall(() => x.nome_scene_sequence_next(plan));
        if (n === -3) return;
        if (n === -4) { await this._supplyStep(); continue; }
        if (n === -2) throw sceneError(nome, x);
        if (n < 0) throw kinded("nome: the sequence has been dropped", "internal");
        const pixels = new Uint8Array(x.memory.buffer, x.nome_result_ptr(), n).slice();
        const meta = JSON.parse(nome._said(x.nome_scene_sequence_picture(plan)));
        yield { index: meta.index, span: meta.span, time: new Time(meta.time), width: info.width, height: info.height,
                pixels, damage: meta.damage };
      }
    } finally {
      this._busy = false;
      if (plan >= 0 && !nome.dead) x.nome_scene_sequence_drop(plan);
    }
  }

  /**
   * VT7: the audio plan of `seq` with every source's bytes -- what an
   * encoder that takes audio is opened with; nome mixes nothing. `{ rate,
   * channels, layout, start, duration, samples, sources: [{ source, url,
   * file, blob }], segments: [...] }`: the plan's canonical JSON, parsed, each
   * `blob` a Uint8Array fetched through the engine's resolvers. A source that
   * does not load is left out of the plan, and `vt-media-load` says so. It
   * renders no frame.
   */
  async audio(seq = {}, settings = {}) {
    for await (const v of this._sequence(seq, settings, { withInfo: true, audio: 1 })) return v.audio;
    throw kinded("nome: the sequence answered no plan", "internal");
  }

  /**
   * VT5: renders `seq` through `encoder` (`nome.builtinEncoder("gif")`, or
   * your own) and hands its bytes to `write`; resolves to the bytes the
   * encoder says it wrote. An encoder's error is `encoder-failed`.
   */
  async encode(seq, settings, encoder, write, options = {}) {
    if (!encoder) throw kinded("vt-encoder-required: a sequence needs an encoder; a library never picks one (nome.builtinEncoder names nome's)", "refused", "vt-encoder-required");
    const nome = this._nome, x = this._x;
    const caps = encoder.capabilities ?? { formats: ["rgba8"], alpha: true, audio: false };
    const failed = (e) => kinded(`encoder-failed: the \`${encoder.name}\` encoder failed: ${e?.message ?? e}`, "refused", "encoder-failed");
    let session = null, straight = false;
    for await (const v of this.sequence(seq, settings, { ...options, formats: caps.formats, withInfo: true, audio: caps.audio ? 1 : 2 })) {
      if (session === null) {
        straight = v.format.name === "rgba8-straight";
        try { session = await encoder.open(v, write); } catch (e) { throw failed(e); }
        if (!session) throw failed("open answered no session");
        try { await session.notice?.(`${v.width}x${v.height} at ${v.fps} fps, ${v.frames} frames in ${v.pictures} pictures`); } catch (e) { throw failed(e); }
        continue;
      }
      if (!caps.alpha) {
        const [p, n] = nome._send(v.pixels);
        try { x.nome_scene_alpha_dropped(this._handle(), p, n); } finally { nome._free(p, n); }
      }
      if (straight) {
        const [p, n] = nome._send(v.pixels);
        try { v.pixels = new Uint8Array(x.memory.buffer, x.nome_result_ptr(), nome._guardCall(() => x.nome_unpremultiply(p, n))).slice(); }
        finally { nome._free(p, n); }
      }
      try { await session.frame(v); } catch (e) { throw failed(e); }
    }
    try { return await session.finish(); } catch (e) { throw failed(e); }
  }

  /**
   * VT6: closes the scene's media sessions (a scene made with a media
   * decoder holds one a source). The scene renders again after it, opening
   * them anew. A session's `close` that fails is `media-decoder-failed`,
   * after every session was asked.
   */
  async close() {
    const h = this._handle();
    if (this._busy) throw kinded("vt-busy: a scene renders one batch at a time; finish or leave the other loop first", "refused", "vt-busy");
    const sessions = [...this._sessions.values()];
    this._sessions.clear();
    this._answered.clear();
    this._nome._guardCall(() => this._x.nome_scene_close(h));
    const errs = [];
    for (const sess of sessions) {
      try { await sess.close?.(); } catch (e) { errs.push(e?.message ?? String(e)); }
    }
    if (errs.length) throw kinded(`media-decoder-failed: closing: ${errs.join("; ")}`, "refused", "media-decoder-failed");
  }

  // A scene is dropped explicitly, as a document is; its media sessions are
  // closed, their errors unheard.
  drop() {
    if (this._h >= 0 && !this._nome.dead) {
      this._x.nome_scene_drop(this._h);
      this._x.nome_scene_load_drop(this._load);
    }
    this._h = -1;
    for (const sess of this._sessions.values()) closeQuietly(sess);
    this._sessions.clear();
    this._answered.clear();
  }
}

function closeQuietly(sess) {
  try { Promise.resolve(sess.close?.()).catch(() => {}); } catch { /* unheard */ }
}

// --- MEDIA DECODERS (VT6; SPEC-VT 4) -------------------------------------------
//
// A MediaDecoder is a JavaScript object: `{ name, capabilities, open(blob, url)
// -> { info, frame(request), close?() } }`, any of whose methods may be async.
// The module's config holds a shim that answers out of what this side supplied
// (host/wasm: "VT6: the MediaDecoder port"); a plan or a frame that needed an
// open or a picture it did not have answers -4, and this reads what it wanted
// (`nome_media_wanted`), asks the decoder, supplies the answers and lets the
// caller ask again. The source's bytes come through the engine's resolvers, as
// every other load does, and never enter the module.

const FRAME_FORMATS = ["", "rgba8", "rgba8-straight"];

async function supplyMedia(scene) {
  const nome = scene._nome, x = scene._x, engine = scene._engine, dec = engine._decoder;
  const said = nome._said(x.nome_media_wanted(scene._handle()));
  if (said === "") return 0;
  const wants = said.split("\n").map((l) => l.split("\t"));
  if (!dec) throw kinded("nome: the module asked for media and the engine has no decoder", "internal");
  const name = dec.name;
  const reason = (e) => e?.message ?? String(e);
  const failed = (m) => kinded(`media-decoder-failed: the \`${name}\` decoder ${m}`, "refused", "media-decoder-failed");
  const call = (f, ...vals) => {
    const parts = vals.map((v) => typeof v === "number" ? null : nome._send(v));
    try {
      return nome._guardCall(() => f(scene._handle(), ...vals.flatMap((v, i) => parts[i] ?? [v])));
    } finally {
      for (const p of parts) if (p) nome._free(p[0], p[1]);
    }
  };
  // EVERY OPEN AT ONCE, as a round's loads are fetched.
  await Promise.all(wants.filter((w) => w[0] === "open").map(async ([, url]) => {
    if (scene._answered.has(url)) throw kinded(`nome: the module asked again for the media ${url}`, "internal");
    scene._answered.add(url);
    const b = await fetchThrough(engine, url);
    const blob = b instanceof Uint8Array ? b : b?.bytes instanceof Uint8Array ? b.bytes : null;
    if (blob === null) {
      const kind = b && (b.kind === 2 || b.kind === 3) ? b.kind : 1;
      call(x.nome_media_failed, url, kind, kind === 1 ? "" : String(b.message ?? ""));
      return;
    }
    let sess, info;
    try {
      sess = await dec.open(blob, url);
      if (!sess) throw new Error("open answered no session");
      info = typeof sess.info === "function" ? await sess.info() : sess.info;
    } catch (e) {
      if (sess) closeQuietly(sess);
      scene._answered.delete(url);
      throw failed(`could not open ${url}: ${reason(e)}`);
    }
    if (scene._h < 0) { closeQuietly(sess); return; }
    scene._sessions.set(url, sess);
    const i = info ?? {};
    const text = [i.duration == null ? "" : String(i.duration), (i.width ?? 0) | 0, (i.height ?? 0) | 0,
      String(i.fps ?? ""), i.hasAudio ? 1 : 0, String(i.primaries ?? ""), String(i.transfer ?? "")].join("\t");
    if (call(x.nome_media_opened, name, url, text) === -2) throw sceneError(nome, x);
  }));
  // THE FRAMES ONE AT A TIME: nome serialises a session's calls.
  for (const [kind, url, t, w, h] of wants) {
    if (kind !== "frame") continue;
    const sess = scene._sessions.get(url);
    if (!sess) throw kinded(`nome: the module asked for a frame of ${url}, which is not open`, "internal");
    let f;
    try { f = await sess.frame({ time: new Time(t), width: Number(w), height: Number(h), format: "rgba8" }); }
    catch (e) { throw failed(`failed on ${url} at ${t}: ${reason(e)}`); }
    if (scene._h < 0) return 0;
    const px = f?.pixels == null ? null
      : f.pixels instanceof Uint8Array ? f.pixels
      : ArrayBuffer.isView(f.pixels) ? new Uint8Array(f.pixels.buffer, f.pixels.byteOffset, f.pixels.byteLength)
      : new Uint8Array(f.pixels);
    const format = String(f?.format ?? "");
    if (px && !FRAME_FORMATS.includes(format))
      throw failed(`answered ${url} at ${t} in \`${format}\`; nome takes rgba8 and rgba8-straight`);
    const r = call(x.nome_media_frame, name, url, t, Number(w), Number(h), px ? 1 : 0,
      f?.time == null ? "" : String(f.time), (f?.width ?? 0) | 0, (f?.height ?? 0) | 0, format, px ?? new Uint8Array(0));
    if (r === -2) throw sceneError(nome, x);
  }
  return wants.length;
}

// VT7: fetches each source of an audio plan (`plan.sources`, `{ source, url,
// file }`) through the engine's resolvers and sets its `blob`. One that does
// not load is told to the module (`nome_media_failed`) and counted: the plan
// is made again without it. `got` keeps what was fetched between plans.
async function loadAudioSources(engine, h, plan, got, told) {
  const nome = engine._nome, x = engine._x;
  let lost = 0;
  await Promise.all(plan.sources.map(async (src) => {
    if (!got.has(src.url) && /^data:/i.test(src.url)) {
      // A `data:` source is decoded by the module, as it decodes one itself.
      const [up, un] = nome._send(src.url);
      try {
        const n = x.nome_data_url(up, un);
        got.set(src.url, n < 0 ? { kind: 3, message: "not a readable data: URL" } : new Uint8Array(x.memory.buffer, x.nome_result_ptr(), n).slice());
      } finally { nome._free(up, un); }
    }
    if (!got.has(src.url)) {
      const b = await fetchThrough(engine, src.url);
      const blob = b instanceof Uint8Array ? b : b?.bytes instanceof Uint8Array ? b.bytes : null;
      got.set(src.url, blob ?? { kind: b && (b.kind === 2 || b.kind === 3) ? b.kind : 1, message: String(b?.message ?? "") });
    }
    const g = got.get(src.url);
    if (g instanceof Uint8Array) { src.blob = g; return; }
    // A source already told and still planned is one the module cannot drop
    // (it decodes it itself): it goes on without bytes.
    if (told.has(src.url)) return;
    told.add(src.url);
    const [up, un] = nome._send(src.url), [mp, mn] = nome._send(g.kind === 1 ? "" : g.message);
    try { nome._guardCall(() => x.nome_media_failed(h, up, un, g.kind, mp, mn)); }
    finally { nome._free(up, un); nome._free(mp, mn); }
    lost++;
  }));
  return lost;
}

// --- SEQUENCES AND ENCODERS (VT5; SPEC-VT 5) ----------------------------------
//
// An Encoder is a JavaScript object: `{ name, capabilities: { formats, alpha, audio },
// open(info, write) -> { frame(picture), finish(), notice?(sentence) } }`, any
// of whose methods may be async; `write(bytes)` is the caller's sink. A
// sequence is stepped through the module (`nome_scene_sequence*`), so the
// encoder is called from here, one picture at a time and awaited, which is
// the backpressure: nothing is drawn ahead of what the encoder took.

function builtinEncoder(nome, x, name) {
  const [np, nn] = nome._send(name);
  const kind = (() => { try { return x.nome_encoder_open(np, nn, 1, 1, 1, 1, 1, 0); } finally { nome._free(np, nn); } })();
  if (kind === -2) throw sceneError(nome, x);
  x.nome_encoder_drop(kind);
  const bytesOf = (n) => {
    if (n === -2) throw sceneError(nome, x);
    if (n < 0) throw kinded("nome: the encoder has been dropped", "internal");
    return new Uint8Array(x.memory.buffer, x.nome_result_ptr(), n).slice();
  };
  return {
    name,
    capabilities: { formats: ["rgba8"], alpha: name !== "gif", audio: false },
    async open(info, write) {
      const [fn, fd] = String(info.fps).split("/").map(Number);
      const [p, n] = nome._send(name);
      let h;
      try { h = nome._guardCall(() => x.nome_encoder_open(p, n, info.width, info.height, fn, fd ?? 1, info.pictures, info.dpi)); }
      finally { nome._free(p, n); }
      if (h === -2) throw sceneError(nome, x);
      let written = 0;
      const put = async (b) => { written += b.length; if (b.length) await write(b); };
      await put(bytesOf(x.nome_result_len()));
      return {
        async frame(pic) {
          const d = pic.damage == null ? [-1] : [pic.damage.length, ...pic.damage.flat()];
          const words = new Uint8Array(new Int32Array(d).buffer);
          const [pp, pn] = nome._send(pic.pixels);
          const [dp, dn] = nome._send(words);
          let r;
          try { r = nome._guardCall(() => x.nome_encoder_frame(h, pic.index, pic.span, pp, pn, dp, dn)); }
          finally { nome._free(pp, pn); nome._free(dp, dn); }
          await put(bytesOf(r));
        },
        async finish() {
          await put(bytesOf(nome._guardCall(() => x.nome_encoder_finish(h))));
          return written;
        },
      };
    },
  };
}

// --- PACK REQUESTS (B15, D1462) ------------------------------------------------
//
// emon's pack SDK, mirrored; the Go host's `packs.go` has the whole account. A
// render whose warnings name a missing dictionary, word list or font asks the
// config's `Packs`: the module (kin's `nome.packreq`) writes the requests from
// nome's catalogue -- id, kind, tag, format, size, SHA-256, licence, whether
// nome may redistribute it, URLs best first, the fallback -- and this side
// answers them: from memory, from the cache (Cache Storage, IndexedDB, a node
// directory in the `nome` command's layout, or the embedder's own), from the
// hook (which may be `async`) or through the fetcher, every byte checked by
// the module before it is cached or registered. What is answered is registered
// on a copy of the config and the document rendered again; what is not falls
// back, with a note. A config without `packs`, or a `Packs` in mode `never`
// (`new Packs()`'s), asks nothing and renders as it always did.

const PACK_STATES = ["missing", "queued", "downloading", "verifying", "ready", "failed", "declined"];
const PACK_MODES = { never: 1, cache: 2, auto: 3 };
const PACK_ANSWERS = { defer: 0, fetch: 1, provide: 2, decline: 3 };

export class PackCancelled extends Error {
  constructor() { super("cancelled"); this.name = "PackCancelled"; }
}

// The default fetcher: a GET of a URL the module allows (HTTPS, or HTTP to a
// loopback host), no redirect followed, read as it arrives, refused past `max`
// bytes; `progress(done)` answering true cancels. `Packs.httpFetcher()`
// (D1534: Java's and C#'s name; Rust's `packs::http_fetcher`).
function httpFetcher() {
  return async (url, max, progress) => {
    const response = await fetch(url, { redirect: "manual" });
    if (response.status !== 200) throw new Error("HTTP " + response.status);
    const reader = response.body.getReader();
    const parts = [];
    let done = 0;
    for (;;) {
      const { value, done: end } = await reader.read();
      if (end) break;
      parts.push(value);
      done += value.length;
      if (done > max) { await reader.cancel(); throw new Error("more than the " + max + " bytes pinned"); }
      if (progress && progress(done)) { await reader.cancel(); throw new PackCancelled(); }
    }
    const out = new Uint8Array(done);
    let at = 0;
    for (const p of parts) { out.set(p, at); at += p.length; }
    return out;
  };
}

// A node directory in the `nome` command's layout: ROOT/resources/sha256/HEX,
// written through a temporary file renamed into place, each file's memo at
// ROOT/resources/memo/HEX (D1478: `stat`, `memo`, `setMemo` and `list` are
// what lets `Packs` skip hashing an unchanged file and keep a size cap).
export function nodePackCache(root) {
  let n = 0;
  const parts = async () => [await import("node:fs/promises"), await import("node:path")];
  const stamp = async (fs, p) => {
    try { const s = await fs.stat(p, { bigint: true }); return s.isFile() ? { size: Number(s.size), mtime: s.mtimeNs / 1000n } : null; }
    catch { return null; }
  };
  return {
    async get(sha) {
      const [fs, path] = await parts();
      try { return new Uint8Array(await fs.readFile(path.join(root, "resources", "sha256", sha))); } catch { return null; }
    },
    // The file's size and modification time (microseconds, a BigInt), or null.
    async stat(sha) { const [fs, path] = await parts(); return stamp(fs, path.join(root, "resources", "sha256", sha)); },
    async memo(sha) {
      const [fs, path] = await parts();
      try { return new Uint8Array(await fs.readFile(path.join(root, "resources", "memo", sha))); } catch { return null; }
    },
    async setMemo(sha, bytes) {
      const [fs, path] = await parts();
      await fs.mkdir(path.join(root, "resources", "memo"), { recursive: true });
      await fs.writeFile(path.join(root, "resources", "memo", sha), bytes);
    },
    // Every cached file: its digest, size and last use (its memo's time, else its own).
    async list() {
      const [fs, path] = await parts();
      let names = [];
      try { names = await fs.readdir(path.join(root, "resources", "sha256")); } catch { return []; }
      const out = [];
      for (const sha of names) {
        if (sha.length !== 64) continue;
        const s = await stamp(fs, path.join(root, "resources", "sha256", sha));
        if (!s) continue;
        const m = await stamp(fs, path.join(root, "resources", "memo", sha));
        out.push({ sha, size: s.size, used: m ? m.mtime : s.mtime });
      }
      return out;
    },
    async put(sha, bytes) {
      const [fs, path] = await parts();
      const tmp = path.join(root, "resources", "tmp");
      const part = path.join(tmp, `${process.pid}-${Date.now()}-${++n}.part`);
      await fs.mkdir(tmp, { recursive: true });
      await fs.mkdir(path.join(root, "resources", "sha256"), { recursive: true });
      await fs.writeFile(part, bytes);
      await fs.rename(part, path.join(root, "resources", "sha256", sha)).catch(() => fs.rm(part, { force: true }));
    },
    async delete(sha) {
      const [fs, path] = await parts();
      await fs.rm(path.join(root, "resources", "sha256", sha), { force: true });
      await fs.rm(path.join(root, "resources", "memo", sha), { force: true });
    },
  };
}

// The `nome` command's cache root, as the native hosts name it.
export async function defaultNodePackCacheDir() {
  const env = process.env, path = await import("node:path"), os = await import("node:os");
  if (env.NOME_CACHE_DIR) return env.NOME_CACHE_DIR;
  if (env.XDG_CACHE_HOME && path.isAbsolute(env.XDG_CACHE_HOME)) return path.join(env.XDG_CACHE_HOME, "nome");
  if (process.platform === "win32") return env.LOCALAPPDATA ? path.join(env.LOCALAPPDATA, "nome", "cache") : null;
  const home = os.homedir();
  if (!home) return null;
  return process.platform === "darwin" ? path.join(home, "Library", "Caches", "nome") : path.join(home, ".cache", "nome");
}

// The browser's Cache Storage, under a synthetic URL per digest.
export function cacheStoragePackCache(name = "nome-packs") {
  const key = (sha) => "https://nome-packs.invalid/sha256/" + sha;
  return {
    async get(sha) {
      const r = await (await caches.open(name)).match(key(sha));
      return r ? new Uint8Array(await r.arrayBuffer()) : null;
    },
    async put(sha, bytes) { await (await caches.open(name)).put(key(sha), new Response(bytes)); },
    async delete(sha) { await (await caches.open(name)).delete(key(sha)); },
  };
}

// IndexedDB: database `nome-packs`, store `files`, keyed by digest.
export function indexedDBPackCache(name = "nome-packs") {
  const open = () => new Promise((ok, no) => {
    const r = indexedDB.open(name, 1);
    r.onupgradeneeded = () => r.result.createObjectStore("files");
    r.onsuccess = () => ok(r.result);
    r.onerror = () => no(r.error);
  });
  const run = async (mode, f) => {
    const db = await open();
    return new Promise((ok, no) => {
      const t = db.transaction("files", mode);
      const r = f(t.objectStore("files"));
      t.oncomplete = () => { db.close(); ok(r.result); };
      t.onerror = () => { db.close(); no(t.error); };
    });
  };
  return {
    async get(sha) { const v = await run("readonly", (s) => s.get(sha)); return v ? new Uint8Array(v) : null; },
    async put(sha, bytes) { await run("readwrite", (s) => s.put(bytes, sha)); },
    async delete(sha) { await run("readwrite", (s) => s.delete(sha)); },
  };
}

// The first cache this platform has: Cache Storage, IndexedDB, a node
// directory (the `nome` command's), else none.
export async function detectPackCache() {
  if (typeof caches !== "undefined" && caches?.open) return cacheStoragePackCache();
  if (typeof indexedDB !== "undefined") return indexedDBPackCache();
  if (typeof process !== "undefined" && process.versions?.node) {
    const dir = await defaultNodePackCacheDir();
    if (dir) return nodePackCache(dir);
  }
  return null;
}

export class Packs {
  static NEVER = 1;
  static CACHE = 2;
  static AUTO = 3;

  // Mode `never`, the platform's cache (`detectPackCache`), no fetcher.
  constructor() {
    this._mode = 1;
    this._hook = null;
    this._fetcher = null;
    this._cache = undefined;
    this._mirrors = "";
    this._replace = false;
    this._catalogue = null;
    this._events = new Set();
    this._statuses = new Set();
    this._notes = [];
    this._memory = new Map();
    this._turn = Promise.resolve();
    this._required = false;
    this._cacheLimit = 0;
    this._table = "";
    this._kin = null;
  }

  // The turnkey set: `auto`, `Packs.httpFetcher()` and the platform's cache.
  static defaults() { return new Packs().mode("auto").fetcher(httpFetcher()); }
  // The default fetcher (D1534: one name, `httpFetcher`, on `Packs` as in
  // Java and C#).
  static httpFetcher() { return httpFetcher(); }

  static stateName(state) { return PACK_STATES[state]; }

  // `never` asks no hook and fetches nothing; `cache` asks the hook and uses
  // what is present, never the network; `auto` fetches.
  mode(m) { this._mode = typeof m === "string" ? PACK_MODES[m] : m; return this; }
  // The hook, asked for every request that is not present (unless `never`);
  // answers `{action: "fetch" | "provide" | "decline" | "defer", data?}`, or a
  // promise of one. One that throws declines.
  onPackNeeded(f) { this._hook = f; return this; }
  // D1473: a request that ends without its bytes fails the render (it
  // rejects with `pack-required: NOTE | NOTE`) instead of falling back. Off
  // by default. In mode `never` a required Packs asks nothing and fails any
  // render that needs a pack.
  required(on = true) { this._required = !!on; return this; }
  fetcher(f) { this._fetcher = f; return this; }
  // `{get(sha), put(sha, bytes), delete?(sha)}`, or null for none; with
  // `stat`, `memo` and `setMemo` (D1478, `nodePackCache`'s) an unchanged
  // file its memo vouches for is not hashed again, and with `list` a cache
  // limit can evict.
  cache(c) { this._cache = c; return this; }
  // D1478: caps a cache that can `list` at `bytes`; after a file is written
  // the least recently used others are deleted until it fits. 0 is no cap.
  cacheLimit(bytes) { this._cacheLimit = Number(bytes) || 0; return this; }
  // The app's mirrors, after the catalogue's URLs or (replace) instead of
  // them: a base (BASE/sha256/HEX) or a template with {sha}, {id}, {name}.
  mirrors(list, replace = false) { this._mirrors = list.join("\n"); this._replace = replace; return this; }
  // A replacement catalogue in release/resources.tsv's format.
  catalogue(tsv) { this._catalogue = tsv; return this; }
  // `f(event)` per download event; answering true cancels. Answers an unsubscribe.
  onPackEvent(f) { this._events.add(f); return () => this._events.delete(f); }
  onPackStatus(f) { this._statuses.add(f); return () => this._statuses.delete(f); }
  // Drains the diagnostics: `pack-WHAT:ID[: DETAIL]; fallback: ...`.
  takeNotes() { const n = this._notes; this._notes = []; return n; }

  // D1483: one line over every pack this Packs has answered, by its last
  // status: `packs: 3 requested, 2 served (1 cached), 0 declined, 1 failed, 0
  // unanswered` (kin's `pq-status-report`). Empty before `config.packs(this)`.
  summary() { return this._report(0); }
  // D1483: the same table as a JSON text: the counts and, in order of first
  // sight, each pack's state name, source, bytes done and total, mirror and
  // reason. Empty before `config.packs(this)`.
  statusJson() { return this._report(1); }
  _report(json) {
    if (!this._kin) return "";
    const { nome, x } = this._kin, [p, n] = nome._send(this._table);
    try { return nome._said(x.nome_pack_report(p, n, json)); } finally { nome._free(p, n); }
  }
  _record(r, state, done, mirror, reason, source) {
    if (!this._kin) return;
    const { nome, x } = this._kin;
    const parts = [this._table, r.pack, mirror, reason, source].map((v) => nome._send(v));
    try {
      const [soFar, total] = [done, r.bytes].map((v) => BigInt(Math.floor(v)));
      this._table = nome._said(x.nome_pack_status_record(parts[0][0], parts[0][1], parts[1][0], parts[1][1], state,
        soFar, total, parts[2][0], parts[2][1], parts[3][0], parts[3][1], parts[4][0], parts[4][1]));
    } finally { for (const [p, n] of parts) nome._free(p, n); }
  }

  _status(r, state, done, mirror, reason, source) {
    this._record(r, state, done, mirror, reason, source);
    for (const f of this._statuses) f({ pack: r.pack, state, done, total: r.bytes, mirror, reason, source });
  }
  _event(r, kind, done, mirror, message) {
    let stop = false;
    for (const f of this._events) stop = f({ kind, pack: r.pack, done, total: r.bytes, mirror, message }) === true || stop;
    return stop;
  }
  _note(nome, x, what, r, detail) {
    const parts = [r.pack, detail, r.fallback].map((v) => nome._send(v));
    try { this._notes.push(nome._said(x.nome_pack_note(what, ...parts.flat()))); }
    finally { for (const [p, n] of parts) nome._free(p, n); }
  }
  _verify(nome, x, data, r) {
    const parts = [data, r.sha256].map((v) => nome._send(v));
    let v;
    try { v = nome._guardCall(() => x.nome_pack_verify(parts[0][0], parts[0][1], r.bytes, parts[1][0], parts[1][1])); }
    finally { for (const [p, n] of parts) nome._free(p, n); }
    if (v === 0) return null;
    return v === 1 ? `size mismatch: expected ${r.bytes} bytes, got ${data.length}` : "SHA-256 mismatch";
  }
  _urlOk(nome, x, url) {
    const [p, n] = nome._send(url);
    try { return x.nome_pack_url_ok(p, n) === 1; } finally { nome._free(p, n); }
  }
  // D1488: what a fetcher or hook gave, as the pack's bytes -- the file
  // itself, or the entry of a ZIP holding it (the module's `pq-unpack`) --
  // every byte checked against the pins: [bytes, null] or [null, why].
  _unpack(nome, x, data, r, url) {
    const parts = [data, this._catalogue ?? "", r.pack, url, r.sha256].map((v) => nome._send(v));
    let n;
    try { n = nome._guardCall(() => x.nome_pack_unpack(...parts.slice(0, 4).flat(), r.bytes, ...parts[4])); }
    finally { for (const [p, k] of parts) nome._free(p, k); }
    if (n === 0) return [data, null];
    if (n > 0) return [new Uint8Array(x.memory.buffer, x.nome_result_ptr(), n).slice(), null];
    if (n === -1) return [null, `size mismatch: expected ${r.bytes} bytes, got ${data.length}`];
    if (n === -2) return [null, "SHA-256 mismatch"];
    return [null, nome._said(x.nome_pack_unpack_why(-n, 0))];
  }
  _max(nome, x, r, url) {
    const parts = [this._catalogue ?? "", r.pack, url ?? ""].map((v) => nome._send(v));
    try {
      return url == null ? x.nome_pack_source_max(...parts.slice(0, 2).flat(), r.bytes)
                         : x.nome_pack_url_max(...parts.flat(), r.bytes);
    } finally { for (const [p, k] of parts) nome._free(p, k); }
  }
  // D1488: what a hook provided, as bytes: a Uint8Array or an ArrayBuffer as
  // it is; a Blob (a size, then its bytes) refused before it is read when
  // larger than the module's `pq-source-max`; a ReadableStream read to one
  // byte past it.
  async _source(nome, x, r, d) {
    if (d instanceof Uint8Array) return [d, null];
    if (d instanceof ArrayBuffer) return [new Uint8Array(d), null];
    const max = this._max(nome, x, r, null);
    const tooLarge = () => [null, nome._said(x.nome_pack_unpack_why(-1, max))];
    if (typeof Blob !== "undefined" && d instanceof Blob) {
      if (d.size > max) return tooLarge();
      return [new Uint8Array(await d.arrayBuffer()), null];
    }
    if (d && typeof d.getReader === "function") {
      const reader = d.getReader(), parts = [];
      let done = 0;
      for (;;) {
        const { value, done: end } = await reader.read();
        if (end) break;
        parts.push(value); done += value.length;
        if (done > max) { await reader.cancel(); return tooLarge(); }
      }
      const out = new Uint8Array(done);
      let at = 0;
      for (const p of parts) { out.set(p, at); at += p.length; }
      return [out, null];
    }
    return [new Uint8Array(0), null];
  }

  // What a projection needs that `engine`'s config has not registered.
  _requests(engine, projection) {
    const nome = engine._nome, x = engine._x;
    const have = [...engine._fontPacks.values()].map((e) => "font/" + e.pack + "\n").join("");
    const parts = [have, this._catalogue ?? "", this._mirrors].map((v) => nome._send(v));
    let text;
    try {
      text = nome._said(nome._guardCall(() => x.nome_pack_requests(projection, ...parts.flat(), this._replace ? 1 : 0)));
      // D1488: and the press profile a job that converts to CMYK needs when
      // the config has no output intent.
      text += nome._said(nome._guardCall(() => x.nome_pack_press_requests(engine._config._id, ...parts.slice(1).flat(), this._replace ? 1 : 0)));
    } finally { for (const [p, n] of parts) nome._free(p, n); }
    return text.split("\n").map((l) => l.split("\t")).filter((f) => f.length === 13).map((f) => ({
      reason: f[0], want: f[1], kind: f[2], pack: f[3], tag: f[4], format: f[5], bytes: Number(f[6]),
      sha256: f[7].toLowerCase(), licence: f[8], redistributable: f[9] === "ship", version: f[10],
      urls: f[11].split(" ").filter((u) => u), fallback: f[12],
    }));
  }

  // What `projection` needs, obtained and registered on a copy of the
  // engine's config; answers the copy, or null when nothing was registered.
  // One render's requests at a time, as emon serialises its fetches.
  async _answer(engine, projection) {
    if (this._mode === 1 && !this._required) return null;
    const reqs = this._requests(engine, projection);
    if (reqs.length === 0) return null;
    const turn = this._turn.then(async () => {
      if (this._cache === undefined && this._mode !== 1) this._cache = await detectPackCache();
      let next = null;
      const before = this._notes.length;
      for (const r of reqs) {
        if (this._mode === 1) { this._note(engine._nome, engine._x, 2, r, "the mode is never"); continue; }
        const data = await this._obtain(engine, r);
        if (!data) continue;
        const copy = next ?? engine._config._copy();
        try {
          if (r.kind === "hyphenation") copy.hyphenation(r.tag, r.format, data);
          else if (r.kind === "segmentation") copy.segmentation(r.tag, r.format, data);
          else if (r.kind === "font") copy.fontPack(r.tag, data);
          else if (r.kind === "icc") copy._intentPack(data, r.tag, r.version);
          else throw new Error("a " + r.kind + " cannot be registered");
          next = copy;
        } catch (error) {
          this._status(r, 5, 0, "", error.message, "");
          this._note(engine._nome, engine._x, 6, r, error.message);
        }
      }
      if (this._required && this._notes.length > before) {
        const nome = engine._nome, [p, n] = nome._send(this._notes.slice(before).join("\n"));
        let message;
        try { message = nome._said(engine._x.nome_pack_required(p, n)); } finally { nome._free(p, n); }
        throw engine._nome._error(message);
      }
      return next;
    });
    this._turn = turn.catch(() => {});
    return turn;
  }

  async _keep(engine, r, data, source) {
    this._memory.set(r.sha256, data);
    try {
      if (this._cache) {
        await this._cache.put(r.sha256, data);
        await this._remember(engine, r.sha256);
        await this._evict(engine, r.sha256);
      }
    } catch {}
    this._status(r, 4, r.bytes, "", "", source);
    return data;
  }
  // D1478: the memo (the module's `pq-memo`) of a cached file just hashed,
  // written, or used.
  async _remember(engine, sha) {
    const c = this._cache;
    if (!c?.stat || !c.setMemo) return;
    const st = await c.stat(sha);
    if (!st) return;
    const nome = engine._nome, x = engine._x;
    const n = x.nome_pack_memo(BigInt(st.size), BigInt(st.mtime));
    await c.setMemo(sha, new TextEncoder().encode(nome._said(n)));
  }
  async _trusted(engine, r) {
    const c = this._cache;
    if (!c?.stat || !c.memo) return false;
    const st = await c.stat(r.sha256), memo = st && await c.memo(r.sha256);
    if (!memo) return false;
    const nome = engine._nome, x = engine._x;
    const [p, n] = nome._send(memo);
    try { return x.nome_pack_memo_trusted(p, n, BigInt(st.size), BigInt(st.mtime), r.bytes) === 1; }
    finally { nome._free(p, n); }
  }
  async _evict(engine, keep) {
    const c = this._cache;
    if (!(this._cacheLimit > 0) || !c?.list) return;
    const listing = (await c.list()).map((e) => `${e.used} ${e.size} ${e.sha}\n`).join("");
    const nome = engine._nome, x = engine._x;
    const parts = [listing, keep].map((v) => nome._send(v));
    let gone;
    try { gone = nome._said(x.nome_pack_evict(parts[0][0], parts[0][1], BigInt(Math.floor(this._cacheLimit)), parts[1][0], parts[1][1])); }
    finally { for (const [p, n] of parts) nome._free(p, n); }
    for (const sha of gone.split("\n")) if (sha) await c.delete?.(sha);
  }

  async _obtain(engine, r) {
    const nome = engine._nome, x = engine._x;
    const m = this._memory.get(r.sha256);
    if (m) { this._status(r, 4, r.bytes, "", "", "memory"); return m; }
    let c = null, trusted = false;
    try { trusted = await this._trusted(engine, r); } catch {}
    try { c = await this._cache?.get(r.sha256); } catch {}
    if (c && trusted && c.length === r.bytes) {
      // D1478: the memo vouches for it; not hashed again.
      try { await this._remember(engine, r.sha256); } catch {}
      this._memory.set(r.sha256, c);
      this._status(r, 4, r.bytes, "", "", "cache");
      return c;
    }
    if (c) {
      this._status(r, 3, c.length, "", "", "cache");
      if (!this._verify(nome, x, c, r)) {
        try { await this._remember(engine, r.sha256); } catch {}
        this._memory.set(r.sha256, c);
        this._status(r, 4, r.bytes, "", "", "cache");
        return c;
      }
      try { await this._cache.delete?.(r.sha256); } catch {}
    }
    let answer = 0, hooked = 0, provided = null;
    if (this._mode !== 1 && this._hook) {
      hooked = 1;
      try {
        const d = await this._hook(r);
        answer = PACK_ANSWERS[d?.action] ?? 0;
        provided = d?.data ?? null;
      } catch { answer = 3; }
    }
    const go = x.nome_pack_action(0, this._mode, hooked, answer, this._fetcher ? 1 : 0);
    if (go === 4) {
      this._status(r, 6, 0, "", "", "");
      this._note(nome, x, 1, r, "");
    } else if (go === 5) {
      const why = this._mode !== 3 ? "the network is not used in this mode" : "no fetcher";
      this._status(r, 5, 0, "", why, "");
      this._note(nome, x, 2, r, why);
    } else if (go === 3) {
      this._status(r, 3, 0, "", "", "");
      let [p, why] = await this._source(nome, x, r, provided).catch((e) => [null, "the source: " + (e?.message ?? String(e))]);
      if (!why) [p, why] = this._unpack(nome, x, p, r, "");
      if (why) {
        this._status(r, 5, 0, "", why, "");
        this._note(nome, x, 5, r, why);
        return null;
      }
      return this._keep(engine, r, p.slice(), "provided");
    } else if (go === 2) {
      return this._download(engine, r);
    } else {
      this._status(r, 0, 0, "", "", "");
      this._note(nome, x, 0, r, "");
    }
    return null;
  }

  async _download(engine, r) {
    const nome = engine._nome, x = engine._x;
    this._status(r, 1, 0, "", "", "");
    let what = 3, why = "no URL a fetcher may use";
    for (const url of r.urls) {
      if (!this._urlOk(nome, x, url)) continue;
      this._status(r, 2, 0, url, "", "");
      if (this._event(r, 1, 0, url, "")) return this._cancelled(engine, r, url);
      let data;
      try {
        data = await this._fetcher(url, this._max(nome, x, r, url), (done) => this._event(r, 2, done, url, ""));
      } catch (error) {
        if (error instanceof PackCancelled) return this._cancelled(engine, r, url);
        what = 3; why = url + ": " + (error?.message ?? String(error));
        this._event(r, 4, 0, url, why);
        continue;
      }
      this._status(r, 3, data.length, url, "", "");
      const [unpacked, v] = this._unpack(nome, x, data, r, url);
      data = unpacked;
      if (v) {
        what = 4; why = url + ": " + v;
        this._event(r, 4, 0, url, why);
        continue;
      }
      this._event(r, 3, r.bytes, url, "");
      return this._keep(engine, r, data, "download");
    }
    this._status(r, 5, 0, "", why, "");
    this._note(nome, x, what, r, why);
    return null;
  }

  _cancelled(engine, r, url) {
    this._event(r, 5, 0, url, "");
    this._status(r, 5, 0, url, "cancelled", "");
    this._note(engine._nome, engine._x, 7, r, "");
    return null;
  }
}
