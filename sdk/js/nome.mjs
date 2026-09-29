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

export async function load(wasmPath) {
  const bytes = await (await import("node:fs/promises")).readFile(wasmPath);
  const { instance } = await WebAssembly.instantiate(bytes, {});
  return new Nome(instance);
}

// The module, wrapped. One instance holds many engines and many documents, which is
// what the handle tables on the other side are for.
export class Nome {
  #x;
  constructor(instance) {
    this.#x = instance.exports;
  }

  // A string into the module's memory, as a pointer it then owns reading.
  #send(s) {
    const b = UTF8.encode(s);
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

  _send(s) { return this.#send(s); }
  _said(n) { return this.#said(n); }
  _saidInts(n) { return this.#saidInts(n); }
  _free(p, n) { this.#x.nome_dealloc(p, n); }
}

// WHAT THIS CARRIES IS WHAT NEEDS NO CALLBACK: an extra sheet and the base URL. A
// resource resolver, an element expander and a value provider are callbacks, and a
// callback into JavaScript is an IMPORT the module has to declare -- P7.4's second
// slice, and stated here rather than silently missing.
export class Config {
  constructor(nome, x, id) {
    this._nome = nome;
    this._x = x;
    this._id = id;
  }

  // An extra sheet at an origin: 0 user-agent, 1 user, 2 author. The origins SPEC
  // §3.1 numbers, which is the number the other hosts take too.
  sheet(css, origin) {
    const [p, n] = this._nome._send(css);
    this._x.nome_config_sheet(this._id, p, n, origin);
    this._nome._free(p, n);
    return this;
  }

  baseURL(url) {
    const [p, n] = this._nome._send(url);
    this._x.nome_config_base(this._id, p, n);
    this._nome._free(p, n);
    return this;
  }

  // AND THE ENGINE READS THE CONFIG ONCE: a later `sheet()` on this config does not
  // reach an engine already built.
  build() {
    const id = this._x.nome_engine_from(this._id);
    if (id < 0) throw new Error("nome: no such config");
    return new Engine(this._nome, this._x, id);
  }
}

export class Engine {
  constructor(nome, x, id) {
    this._nome = nome;
    this._x = x;
    this._id = id;
  }

  expand(source) {
    const [p, n] = this._nome._send(source);
    const h = this._x.nome_expand(this._id, p, n);
    this._nome._free(p, n);
    if (h < 0) throw new Error("nome: the engine refused the document");
    return new Document(this._nome, this._x, h);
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

  shadowText(el) {
    return this._nome._said(this._x.nome_shadow_text(this._h, el));
  }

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
