# Bring your own parser: the built DOM

nome's document input is a **built DOM** (D1467). A front end, which nome
calls a *compiler*, turns a document's bytes into that DOM, and the engine
expands it:

    bytes --compiler--> TreeBuilder --ExpandTree--> Document --Project/Emit--> PDF

- nome's WHATWG HTML parser is one compiler. `Expand(html)` is that compiler
  followed by `ExpandTree`, and it gives the same bytes as before D1467.
- nome's XHTML compiler is another (D1468). Each host can leave it out at
  build time; see [the XHTML compiler](#the-xhtml-compiler).
- A parser you bring is a third. It builds the same tree through the same
  `TreeBuilder` calls. Nothing needs registering.

## The tree

`TreeBuilder` builds one document's DOM:

- Nodes are integer ids. Each node is created detached and attached once with
  `Append(parent, child)`.
- Namespaces are given as URIs, and `""` means no namespace. nome has codes
  for XHTML, SVG, MathML, XLink, XML and XMLNS. Any other URI is kept apart
  from "no namespace", so an `epub:type` attribute does not match `[type]`,
  while `[*|type]` matches it.

| call | makes |
|---|---|
| `NewTreeBuilder(xml)` | a document; `xml` makes it an **XML document** |
| `Element(namespace, name)` | an element. The name is taken exactly as given: nome's HTML compiler lowercases HTML names before this call, and an XML parser does not. |
| `Attr(el, namespace, name, value)` | an attribute. A second attribute with the same name in the same namespace is refused. |
| `Text(data)`, `Comment(data)` | a text node or a comment. Adjacent text nodes are merged into one. |
| `ProcessingInstruction(target, data)`, `Doctype(name, public, system)` | a processing instruction or a doctype |
| `Append(parent, child)` | attaches `child` as the last child of `parent` |

`Append` refuses the following:
- a node that is already attached;
- a parent that cannot hold the child (text on the document, a second root
  element, anything under a text node);
- a node under itself.

The `nodes` and `tree-depth` limits bind a built tree in the same way as a
parsed one (SPEC 5.5). Children of a `<template>` become its inert contents,
as the HTML parser makes them. Declarative shadow roots are an HTML-parser
feature and cannot be built.

**XML or HTML.** The document kind changes two things:
- In an XML document, type selectors and attribute names in selectors are
  compared case-sensitively (`DIV` does not match `<div>`; selectors-4 6.1).
  In an HTML document, the names of HTML elements are case-folded, as they
  are for a parsed document.
- An XML document is never in quirks mode. A built HTML document is not in
  quirks mode either, because quirks mode is decided by the HTML parser.

In both kinds, `xml:lang` takes precedence over `lang`, for `:lang()`, for
hyphenation and for shaping (HTML 3.2.6.2).

Expanders still answer with HTML fragments.

## Go

```go unverified: the D1467 engine rows and bb driver's tree stage run these calls
t := nome.NewTreeBuilder(true) // an XHTML document
el := func(parent int32, ns, name string) int32 {
    n, err := t.Element(ns, name)
    if err != nil { panic(err) }
    if err := t.Append(parent, n); err != nil { panic(err) }
    return n
}
html := el(t.Document(), nome.NamespaceHTML, "html")
t.Attr(html, nome.NamespaceXML, "lang", "en")
style := el(el(html, nome.NamespaceHTML, "head"), nome.NamespaceHTML, "style")
t.Append(style, t.Text("p { font: 12pt serif }"))
body := el(html, nome.NamespaceHTML, "body")
p := el(body, nome.NamespaceHTML, "p")
t.Append(p, t.Text("A circle and x²:"))
svg := el(body, nome.NamespaceSVG, "svg")
t.Attr(svg, "", "width", "20")
t.Attr(svg, "", "height", "20")
c := el(svg, nome.NamespaceSVG, "circle")
for _, a := range [][2]string{{"cx", "10"}, {"cy", "10"}, {"r", "8"}, {"fill", "teal"}} {
    t.Attr(c, "", a[0], a[1])
}
msup := el(el(body, nome.NamespaceMathML, "math"), nome.NamespaceMathML, "msup")
t.Append(el(msup, nome.NamespaceMathML, "mi"), t.Text("x"))
t.Append(el(msup, nome.NamespaceMathML, "mn"), t.Text("2"))

engine, err := nome.New(nome.NewConfig())
if err != nil { return err }
doc, err := engine.ExpandTree(t) // every stage returns its error (D1484)
if err != nil { return err }
if _, err := doc.Resolve(engine); err != nil { return err }
proj, err := engine.Project(doc, medium)
if err != nil { return err }
pdf, err := engine.Emit(proj, doc)
```

`nome.CompilerFor("text/html")` returns `nome.HTMLCompiler{}`; its
`Compile(bytes)` returns the parsed tree. A `Compiler` of your own is any
type that has `Compile([]byte) (*TreeBuilder, error)`.

## Rust

```rust unverified: the D1467 engine rows and bb driver's tree stage run these calls
use nome::{Engine, Config, TreeBuilder, NAMESPACE_HTML as H, NAMESPACE_SVG as S, NAMESPACE_MATHML as M, NAMESPACE_XML};

let mut t = TreeBuilder::new(true); // an XHTML document
let el = |t: &mut TreeBuilder, parent: i32, ns: &str, name: &str| -> i32 {
    let n = t.element(ns, name).unwrap();
    t.append(parent, n).unwrap();
    n
};
let doc_node = t.document();
let html = el(&mut t, doc_node, H, "html");
t.attr(html, NAMESPACE_XML, "lang", "en").unwrap();
let body = el(&mut t, html, H, "body");
let p = el(&mut t, body, H, "p");
let words = t.text("A circle and x²:");
t.append(p, words).unwrap();
let svg = el(&mut t, body, S, "svg");
t.attr(svg, "", "width", "20").unwrap();
t.attr(svg, "", "height", "20").unwrap();
let c = el(&mut t, svg, S, "circle");
for (k, v) in [("cx", "10"), ("cy", "10"), ("r", "8"), ("fill", "teal")] { t.attr(c, "", k, v).unwrap(); }
let math = el(&mut t, body, M, "math");
let mi = el(&mut t, math, M, "mi");
let x = t.text("x");
t.append(mi, x).unwrap();

let engine = Engine::new(&Config::new());
let mut doc = engine.expand_tree(t)?; // every stage returns Result<_, nome::Error> (D1484)
doc.resolve(&engine)?;
```

`nome::compiler_for("text/html")` returns the HTML compiler. The
`Compiler` trait has one method, `compile(&self, &[u8]) -> Result<TreeBuilder,
nome::Error>` (a `TreeError` converts with `?` or `Error::tree`). `Engine::parse_tree` is `parse` for a built tree, for a host that
runs the expansion loop itself.

## The XHTML compiler

`CompilerFor("application/xhtml+xml")` answers nome's XHTML compiler. It
reads XML 1.0 with Namespaces into an XML document's tree, with the same
reader nome uses for SVG images:

- **Input.** The input is UTF-8 or BOM-marked UTF-16. The XML declaration is
  checked.
- **Kept in the tree.** Namespaces are bound as XML binds them, with
  prefixes. Comments and processing instructions become nodes. CDATA is
  read as text. `<template>` contents are inert.
- **Entities.** The predefined entities, character references and internal
  general entities work. HTML's named entities such as `&nbsp;` do not,
  as in any XML parser.
- **Security.** No DTD is loaded. An external entity is refused and never
  fetched. Entity expansion is bounded: one document's entity replacement
  may read at most the `entities` limit's code points (1,048,576 by
  default, `NOME_LIMIT_ENTITIES`; see [limits](../limits.md)), nested at
  most 16 deep, from at most 256 declarations. A billion-laughs document
  breaches the limit, a named error like every limit's (a panic in Go and
  Rust, an exception in Java and C#). The `nodes` and `tree-depth` limits
  apply as they do to HTML. A compiler runs before any engine, so it reads
  these from the environment, or from what an engine has installed on the
  calling thread (the CLI compiles under its `--limit` values).
- **Errors.** The first well-formedness or namespace error is fatal, as XML
  1.0 2.8 requires, and it is reported with its line and column, counted in
  characters. There is no recovery and no fallback to the HTML parser. Every
  host says the same sentence, worded by kin, after the `nome: tree: ` all
  tree refusals start with: `nome: tree: not well-formed XML at line 3,
  column 6: not well-formed or not namespace-well-formed`.

```go unverified: bb xhtml runs this compile in all four hosts
compiler := nome.CompilerFor("application/xhtml+xml") // nil when built with -tags nome_noxhtml
tree, err := engine.Compile(compiler, source) // under the engine's limits (D1499); *nome.XMLError{Line, Column, Reason} when malformed; errors.Is(err, nome.ErrTree)
if err != nil { return err }
doc, err := engine.ExpandTree(tree)
```

| host | the compiler | leave it out at build time |
|---|---|---|
| Go | `nome.XHTMLCompiler`, errors `*nome.XMLError` | `go build -tags nome_noxhtml` |
| Rust | `nome::XhtmlCompiler`, errors `TreeError` | the `noxhtml` Cargo feature (`--cfg feature="noxhtml"` for rustc) |
| Java | `com._3sln.nome.XhtmlCompiler`, throws `IllegalArgumentException` | Maven profile `-Pnoxhtml` (leaves `XhtmlCompiler.java` out) |
| C# | `Nome.XhtmlCompiler`, throws `ArgumentException` | `dotnet build -p:NoXhtml=true` (defines `NOME_NOXHTML`) |
| C / C++ | `nome_compile_xhtml(engine, bytes, len)` → `nome_tree*`; `engine.compile_xhtml(bytes)` | a library built with the `noxhtml` feature; define `NOME_NO_XHTML` for the header |
| Wasm / JS | `engine.compileXhtml(bytesOrText)` | `--cfg feature="noxhtml"`; `compileXhtml` then throws |
| CLI | `.xhtml` / `.xht` inputs, or `--input-format xhtml` | `cargo build --features noxhtml`; such input is then an error naming the feature |

When the compiler is left out, `CompilerFor` returns nil (or its
equivalent). The XML reader itself stays in the build, because SVG images
need it.

## The other SDKs

| SDK | builder | expand |
|---|---|---|
| Java | `new com._3sln.nome.TreeBuilder(xml)`, same methods; refusals throw `IllegalArgumentException` | `engine.expandTree(t)`; `com._3sln.nome.Compiler.HTML`, `Engine.compilerFor(type)` |
| C# | `new Nome.TreeBuilder(xml)`, same methods; refusals throw `ArgumentException` | `engine.ExpandTree(t)`; `Nome.Compilers.Html`, `Engine.CompilerFor(type)` |
| C | `nome_tree_new(xml)`, `nome_tree_element`, `nome_tree_attr`, `nome_tree_text`, `nome_tree_comment`, `nome_tree_pi`, `nome_tree_doctype`, `nome_tree_append`; -1 and `nome_last_error` on a refusal | `nome_expand_tree(eng, t)`, which consumes the tree |
| C++ | `nome::TreeBuilder t(xml)`; refusals throw `nome::Error` | `engine.expand_tree(t)` |
| JavaScript | `nome.tree(xml)`, the same methods (`processingInstruction`), and `TreeBuilder.HTML` etc. for the URIs | `await engine.expandTree(tree)`; a `DOMParser` result can be walked straight into it |

A tree is expanded once. Using it after that is refused.
