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
  const bytes = await (await import("node:fs/promises")).readFile(wasmPath);
  return loadFrom(bytes, options);
}

// The module from bytes already in hand -- a browser fetches its own.
//
// `options.fixedEntropy` FIXES THE RANDOM SOURCE for tests (B22), as a
// native config's fixed entropy does (D1415): an encrypted PDF is then a pure function
// of the document and the seed, byte-identical to the native hosts'. Never in
// production.
export async function loadFrom(bytes, options) {
  const { instance } = await WebAssembly.instantiate(bytes, {});
  return new Nome(instance, options);
}

// The module, wrapped. One instance holds many engines and many documents, which is
// what the handle tables on the other side are for.
export class Nome {
  #x;
  constructor(instance, options = {}) {
    this.#x = instance.exports;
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
    this._dead = false;
  }

  // Whether this module has trapped. A trapped instance cannot be called again, so an
  // embedder that wants to carry on loads another -- which is the truth rather than a
  // limitation the SDK could paper over.
  get dead() { return this._dead; }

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
      const mem = this.#x.memory.buffer;
      const n = new Int32Array(mem, this._panicLenAt, 1)[0];
      const said = n > 0
        ? FROM.decode(new Uint8Array(mem, this._panicAt, n))
        : "the module trapped and said nothing";
      const err = new Error(said);
      // FATAL AND SAID TO BE: the instance is finished, and an embedder that treated
      // this like an ordinary exception would call into a dead module.
      err.fatal = true;
      err.cause = e;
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
    return FROM.decode(new Uint8Array(this.#x.memory.buffer, p, n));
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

  _guardCall(f) { return this._guard(f); }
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
    this._resolvers = new Map();
    this._fontPacks = new Map();
    this._provider = null;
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
      throw new Error("nome: `" + pack + "` is not a font pack nome has: arabic, hebrew, devanagari, bengali, thai, cjk-jp, cjk-kr, cjk-sc, cjk-tc.");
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
    if (n > 0) throw new Error(this._nome._said(n));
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
    if (n > 0) throw new Error(this._nome._said(n));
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
    if (n < 0) throw new Error(this._nome._said(-n));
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
    if (id < 0) throw new Error("nome: no such config");
    const e = new Engine(this._nome, this._x, id);
    for (const [tag, f] of this._expanders) e._expanders.set(tag, f);
    for (const [scheme, f] of this._resolvers) e._resolvers.set(scheme, f);
    for (const [id, pack] of this._fontPacks) e._fontPacks.set(id, pack);
    e._provider = this._provider;
    return e;
  }
}

export class Engine {
  constructor(nome, x, id) {
    this._nome = nome;
    this._x = x;
    this._id = id;
    this._expanders = new Map();
    this._resolvers = new Map();
    this._fontPacks = new Map();
    this._provider = null;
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
    this._nome._guardCall(()=>this._x.nome_stage_check(elapsed));
  }

  async expand(source) {
    if (this._expanders.size === 0) return this.expandSync(source);
    const started=performance.now();
    const [p, n] = this._nome._send(source);
    const h = this._nome._guardCall(() => this._x.nome_parse(this._id, p, n));
    this._nome._free(p, n);
    if (h < 0) throw new Error("nome: the engine refused the document");
    const doc = new Document(this._nome, this._x, h);
    const dr = this._x.nome_driver(this._id, h);
    if (dr < 0) throw new Error("nome: the document has no driver");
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
          throw new Error("nome: the expansion does not terminate");
        }
        if (el < 0) break;
        await this._step(doc, dr, el);
      }
    } finally {
      this._x.nome_driver_drop(dr);
      // EVERY ACQUISITION RELEASED WHEN THE RUN ENDS, INCLUDING WHEN IT ENDS IN AN
      // ERROR -- SPEC §2.0.2. In a `finally` for exactly that reason: an expander
      // that throws, a cycle that is refused, anything at all, and the provider
      // still gets its things back. The module decides the ORDER (newest first) and
      // this runs the embedder's code for each.
      this._x.nome_release_all(h);
      this._giveBack();
    }
    this._nome._guardCall(() => this._x.nome_settle(this._id, h));
    this._checkStage(started);
    return doc;
  }

  // SPEC §8's stage 2: the positions a `<link>` or an `@import` reserved, filled.
  // AWAITED, in rounds -- see `resolveRounds`. Answers how many were filled, which
  // is the same number the four blocking hosts' `Resolve` answers.
  async render(source, medium) {
    const doc = await this.expand(source);
    try {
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
          if(projection<0)throw new Error("nome: cannot project document");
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
          started=performance.now();
          this._nome._entropy();
          const n=this._nome._guardCall(()=>this._x.nome_emit_projected(this._id,doc._h,projection));
          if (n < 0) throw new Error("nome: cannot emit document");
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
  async _step(doc, dr, el) {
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
    if (h < 0) throw new Error("nome: the engine refused the document");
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

// An optional pack's face (B9): the caller's source, or the pack's own package.
async function packFont(entry) {
  let source = entry.source;
  if (typeof source === "function") source = await source();
  if (source === undefined) {
    let pack;
    try {
      pack = await import("@3sln/nome-fonts-" + entry.pack);
    } catch (error) {
      if (error.code !== "ERR_MODULE_NOT_FOUND" && !(error instanceof TypeError)) throw error;
      return null;
    }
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
  if (!response.ok) throw new Error(diagnostic + ": " + response.status);
  return new Uint8Array(await response.arrayBuffer());
}

// The module asks for the optional pattern pack only during layout of a
// word that uses it. Concurrent documents share one acquisition.
async function supplyHyphenation(engine) {
  const owner = engine._nome;
  const x = engine._x;
  owner._hyphenation ??= (async () => {
    let pack;
    try {
      pack = await import("@3sln/nome-hyphenation");
    } catch (error) {
      if (error.code !== "ERR_MODULE_NOT_FOUND" && !(error instanceof TypeError)) throw error;
      owner._guardCall(() => x.nome_hyphenation_absent());
      return false;
    }
    const data = await readPackedAsset(pack.hyphenationURL, "hyphenation-pack-fetch");
    return owner._guardCall(() => {
      const at = x.nome_alloc(data.length);
      try {
        new Uint8Array(x.memory.buffer, at, data.length).set(data);
        if (x.nome_hyphenation_supply(at, data.length) !== 1) {
          throw new Error("nome: hyphenation-pack-integrity");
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

async function supplyWanted(engine, doc) {
  const said = engine._nome._said(engine._x.nome_wanted(doc._h));
  const urls = said === "" ? [] : said.split("\n");
  if (urls.length === 0) return 0;
  // ALL OF THEM AT ONCE, which is SPEC §2.0.3's rule for expansion applied here:
  // "several things needed at once are requested as a set ... so a slow data source
  // is not serialised behind a slow file".
  const got = await Promise.all(urls.map(async (u) => {
    const scheme = u.slice(0, u.indexOf(":"));
    let f = scheme === "nome-font" ? bundledFont : engine._resolvers.get(scheme);
    if (scheme === "nome-font") {
      const [fp, fn] = engine._nome._send(u);
      const face = engine._x.nome_font_id(fp, fn);
      engine._nome._free(fp, fn);
      const entry = engine._fontPacks.get(face);
      if (entry) f = () => packFont(entry);
    }
    if (!f) return [u, null];
    try {
      return [u, typeof f === "function" ? await f(u) : await stockResolve(engine,f,u)];
    } catch (error) {
      return [u, {kind:3,message:error?.message??String(error)}];
    }
  }));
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
      throw new Error(
        "nome: the resolve phase deferred " +
        engine._x.nome_deferred(doc._h) +
        " positions and wanted nothing, which cannot both be true");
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
        throw new Error(
          "nome: `" + this._doc.tagName(node) + "` is already being expanded -- " +
          chain.join(" -> ") + " -> " + this._doc.tagName(node));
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
