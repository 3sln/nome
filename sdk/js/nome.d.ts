// nome's TypeScript surface -- P7.4.
//
// A DECLARATION FILE AND NOT A SECOND IMPLEMENTATION, which is the only way to have
// a typed SDK here without a build step: `sdk/js/nome.mjs` is the module a browser
// and node both load unchanged, and this says what its shapes are. A `.ts` source
// compiled to `.js` would make the shipped artifact a BUILD OUTPUT, and every other
// arm in this repository ships the file a human wrote.
//
// AND THE NAMES ARE SPEC §8.1's, in TypeScript's spelling -- the same correspondence
// the Java and C# ports made, one language further out.

/** Load the module and answer a handle to it. */
export function load(wasmPath: string): Promise<Nome>;

/** An instantiated module. One instance holds many configs, engines and documents. */
export declare class Nome {
  /** An engine with the defaults, including the user-agent sheet. */
  engine(): Engine;
  /** A config to configure, then `build()`. */
  config(): Config;
}

/**
 * What an engine is built with.
 *
 * WHAT IT CARRIES IS WHAT NEEDS NO CALLBACK. A resource resolver, an element
 * expander and a value provider are continuation-passing across this boundary
 * (SPEC §2.0.3) and are P7.4's second slice; they are absent here rather than
 * present and ignored.
 */
export declare class Config {
  /** An extra sheet at an origin: 0 user-agent, 1 user, 2 author (SPEC §3.1). */
  sheet(css: string, origin: number): this;
  /** What a relative URL in a sheet resolves against. */
  baseURL(url: string): this;
  /** An engine reads the config ONCE; a later change does not reach it. */
  build(): Engine;
}

export declare class Engine {
  /** Parse and cascade a document. */
  expand(source: string): Document;
}

/**
 * A cascaded document.
 *
 * EVERY ELEMENT IS AN `i32` and not an object, because that is what the core
 * numbers them as and what crosses the boundary. The handles are stable for the
 * document's life.
 */
export declare class Document {
  /** Every element in document order, shadow trees included. */
  elements(): number[];
  /** The root element -- the first element child of the document node. */
  documentElement(): number;
  /** Whether the parser put the document in quirks mode. */
  quirks(): boolean;
  /** An element's tag name, lowercased as the parser wrote it. */
  tagName(el: number): string;
  /** The text under an element's light children, flattened. */
  childText(el: number): string;
  /** The text under an element's shadow root, or "" when it has none. */
  shadowText(el: number): string;
  /** What the document records it was expanded under (SPEC §2.0.1). */
  registryComment(): string;
  /** An attribute's value, matched by its whole name, or "" when absent. */
  attr(el: number, name: string): string;
  /** A property's computed value as CSS text, or its initial value. */
  value(el: number, property: string): string;
  /**
   * Release the document.
   *
   * EXPLICIT, because a wasm module has no finalizer a JavaScript object can reach:
   * the handle table on the other side keeps the document alive until this says
   * otherwise.
   */
  drop(): void;
}
