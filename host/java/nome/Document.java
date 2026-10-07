package nome;

/// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
/// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
/// nothing and reads nothing.
///
/// THIS IS P7.1's FIRST SLICE AND IT SAYS SO. SPEC §8.1 lists what a Document
/// answers and the Go half answers all of it; what is here is THE TREE, AS AN
/// EMBEDDER SEES IT -- the first group in that list -- and nothing else. The
/// rest arrives with the cascade, the resolve phase and the bundle.
///
/// AND WHAT IS ABSENT IS ABSENT RATHER THAN EMPTY, which is the one design
/// decision in a translation. SPEC §8.1 says `a name nothing declared answers
/// the empty string`, so a `value` method that always answered `""` would be
/// indistinguishable from a working one on a document with no stylesheets --
/// it would claim the cascade had run and found nothing. `bb embedders` lists
/// which of SPEC §8.1's names this class has, and requires that list to grow
/// and never shrink; a method that lies would make the list meaningless.
public final class Document {
    /// The arenas, public because every accessor here is a convenience over
    /// them and an embedder with a box tree to build needs the arenas
    /// themselves. The Go half exposes the same four.
    public final nome.Port.Cells nodes;
    public final nome.Port.Cells attrs;
    public final nome.Port.Cells text;
    public final nome.Port.Cells slotOf;
    public final int root;

    private final boolean quirks;
    /** See `deferred`. Per RESOLVE call and not per document. */
    private int deferredCount = 0;
    /**
     * THE DOCUMENT'S running total of resource bytes (SPEC 5.5).
     *
     * ON THE DOCUMENT AND NOT ON THE REGISTRY: a registry is built per `resolve`
     * call and the resolve phase may run in ROUNDS, so a total living on the
     * registry would hand the document a fresh budget every round.
     */
    private long resBytes = 0;

    /// The config this document was expanded under. The medium an `@media`
    /// condition is asked against comes out of it, which is why a document
    /// keeps it: a condition is marked at parse time and the medium is fixed
    /// for a render (D216).
    final nome.Engine.Config cfg;

    /// The stylesheets, in the order the cascade reads them: the config's
    /// first, then the document's own.
    final java.util.List<nome.StyleSheet> sheets =
        new java.util.ArrayList<>();
    /// One per element carrying a `style` attribute, indexed PAST the end of
    /// `sheets`. Rebuilt every cascade, because the cascade can run twice and
    /// an attribute that stopped applying must stop existing.
    final java.util.List<nome.StyleSheet> inline = new java.util.ArrayList<>();
    /// The cascade's answer per (element, property, origin). ONE ARENA FOR THE
    /// WHOLE DOCUMENT, because `computed/cv-specified` reads across elements.
    final nome.Port.Cells style = nome.Port.newCells();
    /// A chain per (element, property) over `style`, built once the arena is
    /// finished.
    final nome.Port.Cells styleIndex = nome.Port.newCells();
    final nome.Port.Cells cnames = nome.Port.newCells();
    final nome.Port.Cells ctext = nome.Port.newCells();
    /// The layer rows, their names and their order, PER ORIGIN -- `@layer a` in
    /// two sheets of one origin is ONE layer (D199), so a fresh arena per sheet
    /// would make them two.
    final java.util.Map<Integer, nome.Port.Cells> lys =
        new java.util.HashMap<>();
    final java.util.Map<Integer, nome.Port.Cells> lyText =
        new java.util.HashMap<>();
    final java.util.Map<Integer, nome.Port.Cells> ords =
        new java.util.HashMap<>();
    /// Every `<img>` the resolve phase reached, by element, and how dense the
    /// picture it ended up with is. EMPTY UNTIL SLICE 3 -- the phase that fills
    /// them is the resolve phase; what fills them here is a BUNDLE, which is
    /// why the stores arrive with slice 4 and the phase does not.
    final java.util.Map<Integer, nome.Image> images = new java.util.HashMap<>();
    final java.util.Map<Integer, Integer> imgDensity =
        new java.util.HashMap<>();
    /// The same answers for an image a VALUE names rather than an element,
    /// keyed by the element, the property row, WHICH image -- because
    /// `background-image` takes a list and each layer is its own -- and WHICH
    /// PSEUDO-ELEMENT, 0 being the element's own value and a `Selectors.ps*`
    /// code one of its pseudo-elements (D778). The key is those four numbers
    /// with colons between them, because a Java map wants one.
    final java.util.Map<String, nome.Image> cssImages =
        new java.util.LinkedHashMap<>();
    final java.util.Map<String, Integer> cssDensity =
        new java.util.LinkedHashMap<>();
    /// Every `@font-face` this document reached, by resolved URL -- SPEC §5.3
    /// rule 7 for a parsed font: one file unwrapped once, however many rules
    /// name it.
    final java.util.Map<String, nome.Face> faceByURL =
        new java.util.HashMap<>();
    /// The same answers BY RESOLVED URL -- SPEC §5.3 rule 7: a document that
    /// names one picture in forty places holds it once, and two places that
    /// name it hold the SAME `Image` rather than two with equal numbers.
    final java.util.Map<String, nome.Image> imgByURL =
        new java.util.HashMap<>();
    /// Every `@font-face` the resolve phase filled, in the order the document
    /// declared them.
    final java.util.List<nome.Face> faces = new java.util.ArrayList<>();
    /// Each element's computed `font-size` (D901), dropped when the cascade
    /// runs again (D902).
    private final java.util.HashMap<Integer, Integer> fsizes = new java.util.HashMap<>();

    Document(nome.Port.Cells nodes, nome.Port.Cells attrs,
             nome.Port.Cells text, nome.Port.Cells slotOf, int root,
             boolean quirks, nome.Engine.Config cfg) {
        this.nodes = nodes;
        this.attrs = attrs;
        this.text = text;
        this.slotOf = slotOf;
        this.root = root;
        this.quirks = quirks;
        this.cfg = cfg;
    }

    /// A run of the text arena, as text. Every accessor below is this plus an
    /// index, which is the whole reason they exist: an arena index is not a
    /// usable answer on its own.
    private String textAt(int at, int span) {
        StringBuilder sb = new StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.appendCodePoint(nome.Port.cellsAt(text, i));
        }
        return sb.toString();
    }

    /// The root ELEMENT -- `<html>` -- as distinct from the document node,
    /// which is what `root` is. A box tree starts here, because a document
    /// node is not an element and has no `display`.
    public int documentElement() {
        for (int c = nome.Dom.firstChild(nodes, root); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind())
                    == nome.Dom.nkElement()) {
                return c;
            }
        }
        return root;
    }

    /// Every element in the document, shadow trees included, in document
    /// order -- which is the order a cascade walks them in.
    public java.util.List<Integer> elements() {
        java.util.List<Integer> out = new java.util.ArrayList<>();
        walkElements(root, out);
        return out;
    }

    private void walkElements(int n, java.util.List<Integer> out) {
        if (nome.Dom.nodeAt(nodes, n, nome.Dom.nfKind())
                == nome.Dom.nkElement()) {
            out.add(n);
        }
        int sh = nome.Dom.nodeAt(nodes, n, nome.Dom.nfShadow());
        if (sh >= 0) {
            for (int c = nome.Dom.firstChild(nodes, sh); c >= 0;
                 c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
                walkElements(c, out);
            }
        }
        for (int c = nome.Dom.firstChild(nodes, n); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            walkElements(c, out);
        }
    }

    /// An element's name, lowercased as the parser interned it.
    public String tagName(int el) {
        return textAt(nome.Dom.nodeAt(nodes, el, nome.Dom.nfStart()),
                      nome.Dom.nodeAt(nodes, el, nome.Dom.nfSpan()));
    }

    /// An attribute of an element, or "".
    /**
     * Whether the element carries the attribute AT ALL, which is a different
     * question from what its value is.
     *
     * HTML'S BOOLEAN ATTRIBUTES ARE WHY THIS IS NOT `!attr(el, n).isEmpty()`.
     * `<audio controls>` has a `controls` whose value is the empty string, and
     * `attr` cannot tell that from an `<audio>` carrying no `controls` at all --
     * so HTML 15.4.1's "when it is exposing a user interface" was a question NO
     * HOST COULD ANSWER, and the roadmap recorded the gap as `alt` not being
     * exposed when what was missing was presence.
     */
    public boolean hasAttr(int el, String name) {
        for (int a = nome.Dom.nodeAt(nodes, el, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
            if (textAt(nome.Dom.attrAt(attrs, a, nome.Dom.afName()),
                       nome.Dom.attrAt(attrs, a, nome.Dom.afNameSpan()))
                    .equals(name)) {
                return true;
            }
        }
        return false;
    }

    /**
     * What the element REPRESENTS, in HTML 15.4's own vocabulary -- the third
     * argument `tags/un-effective` and `tags/un-forces-none` take.
     *
     * 15.4 SAYS EIGHT ELEMENTS *CAN BE* REPLACED, and for four of them whether
     * one IS depends on what it represents, which is a question about a
     * RESOURCE. kin holds the rule; this is the host answering the question,
     * which is what `rp-unsaid` was the placeholder for.
     */
    private int represents(int el, int cn) {
        if (cn == nome.Tags.cnInterface()) {
            // 15.4.1: `WHEN IT IS EXPOSING A USER INTERFACE`. A `controls`
            // attribute is what asks for one, and PRESENCE is the test -- the
            // value of a boolean attribute says nothing.
            if (hasAttr(el, "controls")) {
                return nome.Tags.rpResource();
            }
            return nome.Tags.rpNothing();
        }
        if (cn == nome.Tags.cnText()) {
            // 15.4.2's five branches, IN ORDER, which is what makes this a
            // chain and not a table.
            //
            // AN `input` IS NEVER THE TEXT BRANCH: the fifth branch is an image
            // button, and a button that cannot show its image is still a
            // replaced box. Only an `img` reaches the third.
            if (images.containsKey(el)) {
                return nome.Tags.rpResource();
            }
            // AND AN UNATTEMPTED FETCH IS NOT A FAILED ONE, which is the whole
            // of 15.4.2's second branch: `an img element that is a key part of
            // the content but ... the image is not available` is still a
            // REPLACED element.
            if (!resolved) {
                return nome.Tags.rpUnsaid();
            }
            if (tagName(el).equals("img") && !attr(el, "alt").isEmpty()) {
                // THE THIRD BRANCH: `an img element that represents some text
                // and the user agent does not expect this to change` is `a
                // NON-REPLACED phrasing element whose content is the text`.
                return nome.Tags.rpText();
            }
            // THE FOURTH BRANCH, and it is still replaced: `a replaced element
            // whose natural dimensions are 0`.
            return nome.Tags.rpNothing();
        }
        if (cn == nome.Tags.cnResource()) {
            // THREE STATES: arrived is its resource, settled-as-nothing renders
            // the fallback, and no answer yet leaves the element what it was.
            Boolean got = objects.get(el);
            if (got == null) {
                return nome.Tags.rpUnsaid();
            }
            return got ? nome.Tags.rpResource() : nome.Tags.rpNothing();
        }
        return nome.Tags.rpUnsaid();
    }

    public String attr(int el, String name) {
        for (int a = nome.Dom.nodeAt(nodes, el, nome.Dom.nfAttrs()); a >= 0;
             a = nome.Dom.attrAt(attrs, a, nome.Dom.afNext())) {
            String have = textAt(nome.Dom.attrAt(attrs, a, nome.Dom.afName()),
                                 nome.Dom.attrAt(attrs, a,
                                                 nome.Dom.afNameSpan()));
            if (have.equals(name)) {
                return textAt(nome.Dom.attrAt(attrs, a, nome.Dom.afValue()),
                              nome.Dom.attrAt(attrs, a,
                                              nome.Dom.afValueSpan()));
            }
        }
        return "";
    }

    /// The text of an element's light children, flattened.
    public String childText(int el) {
        return textUnder(el);
    }

    /** An outline item's title (D965): the element's `bookmark-label`, whose
     * strings are themselves and whose `content(text)` is its collapsed text.
     * The Go host's comment has the rest. */
    String bookmarkLabel(int el) {
        String text = String.join(" ", childText(el).trim().split("\\s+"));
        String v = value(el, "bookmark-label").trim();
        if (v.isEmpty()) {
            return text;
        }
        byte[] tb = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, tb);
        int n = nome.Port.cellsLen(toks);
        nome.Port.Cells items = nome.Port.newCells();
        nome.Contentlist.clRead(tb, toks, 0, n, items);
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < nome.Contentlist.clCount(items); i++) {
            int t = nome.Contentlist.clToken(items, i);
            int kind = nome.Contentlist.clKind(items, i);
            if (kind == nome.Contentlist.ciString()) {
                out.append(refText(tb, nome.Sheet.refAt(tb, toks, t), nome.Sheet.refSpan(tb, toks, t)));
            } else if (kind == nome.Contentlist.ciContentFn()) {
                if (nome.Stringset.ssWhich(tb, toks, t, n) == nome.Stringset.ssText()) {
                    out.append(text);
                }
            }
        }
        return out.toString();
    }

    /// The text of an element's shadow root, flattened, or "" for an element
    /// with no shadow root.
    /**
     * The element's shadow root node, or -1 for an element with none.
     *
     * WORTH EXPOSING BECAUSE "NO SHADOW ROOT" AND "AN EMPTY ONE" ARE DIFFERENT
     * DOCUMENTS and shadowText cannot tell them apart: both answer "". SPEC
     * 2.0.1 makes the difference visible -- an expander that DECLINES a shadow
     * root lets the element's light children render, and one that answers an
     * empty shadow root replaces them with nothing. D801.
     */
    public int shadowRoot(int el) {
        return nome.Dom.nodeAt(nodes, el, nome.Dom.nfShadow());
    }

    public String shadowText(int el) {
        int sh = nome.Dom.nodeAt(nodes, el, nome.Dom.nfShadow());
        if (sh < 0) return "";
        return textUnder(sh);
    }

    /// A node's own text, for a text node. Exposed because a box tree's leaves
    /// are text nodes and an arena index is not a usable answer.
    public String childTextOf(int n) {
        return textAt(nome.Dom.nodeAt(nodes, n, nome.Dom.nfStart()),
                      nome.Dom.nodeAt(nodes, n, nome.Dom.nfSpan()));
    }

    private String textUnder(int n) {
        StringBuilder sb = new StringBuilder();
        for (int c = nome.Dom.firstChild(nodes, n); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            textInto(c, sb);
        }
        return sb.toString();
    }

    private void textInto(int x, StringBuilder sb) {
        if (nome.Dom.nodeAt(nodes, x, nome.Dom.nfKind())
                == nome.Dom.nkText()) {
            sb.append(textAt(nome.Dom.nodeAt(nodes, x, nome.Dom.nfStart()),
                             nome.Dom.nodeAt(nodes, x, nome.Dom.nfSpan())));
        }
        for (int c = nome.Dom.firstChild(nodes, x); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            textInto(c, sb);
        }
    }

    /// Whether the parser put the document in quirks mode. KEPT FROM THE
    /// PARSER STATE and not re-derived: `nome.tree` decides it while parsing
    /// and writes it into `st-doc-quirks`, and a host that handed `build` a
    /// fresh state arena and dropped it would have nothing to ask.
    public boolean quirks() {
        return quirks;
    }

    // ------------------------------------------------------------------
    // P7.1's SLICE 2: the stylesheet walk and the cascade.
    //
    // THE WALK IS THE HOST'S AND NOT kin's (D208): a document's sheets are
    // found by walking it for `<style>`, and a collection of per-sheet arenas
    // is the one thing kin cannot hold. Everything below is
    // `host/go/nome/document.go`'s, in Java's spelling and in the same order,
    // because two hosts that decide anything differently are two answers to a
    // question SPEC §7 says has one.
    // ------------------------------------------------------------------

    /// One sheet's bytes through every pass, in the order they have to run.
    ///
    /// SPLIT OUT FROM `addSheet` because the resolve phase does it to a
    /// placeholder that is ALREADY in the list -- appending it there would put
    /// a linked sheet after every inline one and lose the order the document
    /// wrote. That phase is slice 3; the split is here so the order is right
    /// when it arrives.
    void buildSheet(nome.StyleSheet s) {
        nome.Csstokens.cssTokenize(s.toks, s.src);
        // THE LEXICON, AND IT GOES ON AFTER TOKENIZING. `nome.shorthand` needs
        // bytes for text a shorthand's longhands require and the sheet may not
        // contain -- `flex: 1` wants `flex-basis: 0%` -- and it gets them by
        // having the BLOB carry them. Appending cannot move what is already
        // there, so every offset the tokenizer just wrote is still the byte it
        // was, and nothing tokenizes the bytes that arrive afterwards.
        if (nome.Shorthand.synBase(s.src) < 0) {
            byte[] grown = new byte[s.src.length + nome.Shorthand.SYN_TEXT.length];
            System.arraycopy(s.src, 0, grown, 0, s.src.length);
            for (int i = 0; i < nome.Shorthand.SYN_TEXT.length; i++) {
                grown[s.src.length + i] = (byte) nome.Shorthand.SYN_TEXT[i];
            }
            s.src = grown;
        }
        nome.Sheet.build(s.rules, s.decls, s.sels, nome.Port.newCells(),
                         nome.Port.newCells(), nome.Port.newCells(),
                         s.src, s.toks);
        // `@property` FIRST, BEFORE THE PRUNE, which is the one of these five
        // that does not want to come after it: a descriptor is not a property,
        // so the prune drops `syntax`, `initial-value` and `inherits` as
        // unknown properties -- right for a style rule, and it would leave
        // nothing to register.
        nome.Custom.cpRegister(cnames, ctext, s.rules, s.decls, s.src, s.toks);
        // THE ORDER OF THESE FOUR IS LOAD-BEARING and each one says why in its
        // own file: prune first so a dropped declaration never gets a custom
        // key (D214) nor gets spread over four longhands (D175), then key the
        // custom properties, then expand the shorthands, then mark the
        // conditions.
        nome.Values.checkSheet(nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), s.rules, s.decls, s.src, s.toks);
        nome.Custom.cpScan(cnames, ctext, s.decls, s.rules, s.src, s.toks);
        nome.Shorthand.shExpand(s.rules, s.decls, nome.Port.newCells(), s.toks,
            s.src, nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells());
        // THE MEDIUM AND THE LENGTH CONTEXT SIT IN THE MIDDLE of the arena
        // list -- `mctx` and `vctx` -- which is the one place in this file
        // where an argument's POSITION carries meaning a reader cannot see
        // from the call. Four scratch arenas before them, eleven after.
        nome.Conds.cdMark(s.applies, s.rules, s.src, s.toks,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(),
            medium(), lengthContext(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        layerArenas(s.origin);
        nome.Layers.lyScan(lys.get(s.origin), lyText.get(s.origin), s.owner,
                           s.rules, s.src, s.toks, s.layer);
        // AN `@import`'s MEDIA LIST IS A MARK AND NOT A PRUNE, which is D216's
        // rule one level up: the medium is not a property of a SHEET either, so
        // a sheet whose list does not match is still parsed, still in the list
        // and still in the cascade's order -- it simply applies nothing. The
        // same parsed stylesheet asked about a page and a screen is the case
        // this protects.
        if (!s.media.isEmpty() && !mediaMatches(s.media)) {
            for (int i = 0; i < nome.Port.cellsLen(s.applies); i++) {
                nome.Port.cellsSet(s.applies, i, 0);
            }
        }
    }

    /// Whether a media query LIST matches this document's medium, which is what
    /// an `@import`'s list is asked.
    private boolean mediaMatches(String list) {
        byte[] mb = list.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, mb);
        nome.Port.Cells prog = nome.Port.newCells();
        nome.Media.parseMedia(prog, nome.Port.newCells(), nome.Port.newCells(),
                              mb, toks, 0, nome.Port.cellsLen(toks));
        return nome.Media.matches(nome.Port.newCells(), prog, medium(),
                                  lengthContext()) == 1;
    }

    /// One sheet's bytes, parsed and kept at an origin.
    nome.StyleSheet addSheetAt(byte[] src, int origin, int ctx) {
        nome.StyleSheet s = new nome.StyleSheet(src, origin, ctx, false);
        // AND IT IS LOADED THE MOMENT IT EXISTS, because the document already
        // had its bytes: `loaded` is what the resolve phase's walk asks, and a
        // sheet nobody has to fetch is one it must not try to (P7.1 slice 3).
        s.loaded = true;
        buildSheet(s);
        sheets.add(s);
        return s;
    }

    /// One sheet into a FINISHED document -- an edit rather than a stage.
    ///
    /// AND IT RE-CASCADES, which is the opposite of what the resolve phase
    /// does and is right for the same reason: a STAGE ends with the document
    /// consistent, and a lone sheet handed to a finished document does not.
    /// Resolving is a stage; adding a sheet is an edit.
    public nome.StyleSheet addSheet(nome.Engine e, String src, int origin) {
        nome.StyleSheet s = addSheetAt(
            src.getBytes(java.nio.charset.StandardCharsets.UTF_8), origin, 0);
        cascade(e);
        return s;
    }

    /// The layer arenas for an origin, made on first use.
    private void layerArenas(int origin) {
        if (!lys.containsKey(origin)) {
            lys.put(origin, nome.Port.newCells());
            lyText.put(origin, nome.Port.newCells());
            ords.put(origin, nome.Port.newCells());
        }
    }

    /// The document's `<style>` and `<link rel=stylesheet>` elements, in
    /// document order.
    ///
    /// AT ITS OWN ENCAPSULATION CONTEXT: `elements()` walks into shadow trees,
    /// so a `<style>` inside one arrives here exactly like a document `<style>`
    /// -- and the depth is the one thing that makes a shadow sheet a shadow
    /// sheet.
    ///
    /// A `<link>` IS A PLACEHOLDER AND STILL A SHEET, which is what keeps the
    /// cascade's order right: a `<link>` before a `<style>` has to come first,
    /// and once expansion is over there is nothing left that says where it
    /// would have gone. Its arenas stay empty until the resolve phase (slice 3)
    /// fills them, which is also the right answer when a fetch fails.
    void collectSheets(nome.Engine e) {
        for (int el : elements()) {
            String tag = tagName(el);
            if (tag.equals("style")) {
                StringBuilder sb = new StringBuilder();
                for (int c = nome.Dom.firstChild(nodes, el); c >= 0;
                     c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
                    if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind())
                            == nome.Dom.nkText()) {
                        sb.append(childTextOf(c));
                    }
                }
                addSheetAt(sb.toString().getBytes(
                               java.nio.charset.StandardCharsets.UTF_8),
                           nome.Cascade.orAuthor(),
                           nome.Dom.shadowDepth(nodes, el)).tree =
                    nome.Selectors.treeOf(nodes, el);
            } else if (tag.equals("link")) {
                // `rel` IS A LIST AND IT IS CASE-INSENSITIVE, which HTML says
                // of every link type -- `rel="Stylesheet alternate"` names two.
                if (!hasToken(attr(el, "rel"), "stylesheet")) {
                    continue;
                }
                if (attr(el, "href").trim().isEmpty()) {
                    continue;
                }
                // AND ITS REFERENCE IS KEPT, which is the whole point of the
                // placeholder: the resolve phase fetches it and fills these
                // arenas IN PLACE, so the sheet keeps the position the document
                // gave it (P7.1 slice 3).
                nome.StyleSheet s = new nome.StyleSheet(new byte[0],
                    nome.Cascade.orAuthor(), 0, false);
                s.href = attr(el, "href");
                sheets.add(s);
            }
        }
    }

    /// HTML's "is this in the space-separated list", ASCII-folded.
    private static boolean hasToken(String list, String want) {
        for (String t : list.trim().split("\\s+")) {
            if (t.equalsIgnoreCase(want)) {
                return true;
            }
        }
        return false;
    }

    // --- THE RESOLVE PHASE (P7.1 slice 3) -----------------------------------

    /// SPEC §2.1's stage between expansion and layout: every URL the document
    /// references is fetched, and what comes back is parsed. `expand`
    /// deliberately does none of it -- stage 1 opens nothing and reads nothing
    /// -- so this is where a `<link rel=stylesheet>` becomes a stylesheet.
    ///
    /// AND THE CASCADE RUNS AGAIN AT THE END, which is the opposite of what
    /// `addSheet` does and is right for the same reason `addSheet` is: a STAGE
    /// ends with the document consistent, and a lone sheet handed to a finished
    /// document does not. Resolving is a stage; adding a sheet is an edit.
    ///
    /// IT ANSWERS HOW MANY SHEETS IT LOADED, so that a caller can tell "nothing
    /// to do" from "nothing worked" -- a fetch that fails leaves the
    /// placeholder empty and the document renders without it, which is the safe
    /// direction for a print engine and is not something to discover silently.
    ///
    /// WHAT IS NOT HERE YET is the images and the faces, which are the other
    /// half of the phase: `host/java-deferred.txt` names them with the slice
    /// that brings them. The sheets come first because everything else the
    /// phase fetches is named by a value the CASCADE decided, and the cascade
    /// is not final until the sheets are in.
    public int resolve(nome.Engine e) {
        // PER CALL AND NOT PER DOCUMENT: the point of the count is to tell a
        // caller whether to come back.
        deferredCount = 0;
        nome.Resources res = new nome.Resources(baseURL());
        // THE TOTAL THIS DOCUMENT HAS ALREADY SPENT, carried in -- SPEC 5.5.
        // Every registry a document builds charges against one budget.
        res.chargeFrom(resBytes);
        for (int i = 0; i < cfg.resolverScheme.size(); i++) {
            res.resolver(cfg.resolverScheme.get(i), cfg.resolverFn.get(i));
        }
        // THE PARSED FORM, KEYED BY THE RESOLVED URL -- SPEC §5.3 rule 7. A
        // component vocabulary links its stylesheet from every instance, so a
        // document with four hundred `<x-card>`s reaches the same sheet four
        // hundred times; caching only the BYTES would make that four hundred
        // parses of identical bytes producing four hundred identical arenas.
        java.util.Map<String, nome.StyleSheet> parsed =
            new java.util.HashMap<>();
        int loaded = 0;
        // A BOUNDED WALK RATHER THAN A RECURSION, because an imported sheet may
        // import: ONE PASS AND NO ROUNDS, because an import is spliced in FRONT
        // of the sheet that named it, so the walk has not reached those
        // positions yet and meets them next.
        for (int i = 0; i < sheets.size(); i++) {
            nome.StyleSheet s = sheets.get(i);
            if (!s.href.isEmpty() && !s.loaded) {
                String[] pair = res.resolveAgainst(hrefBase(s), s.href);
                if (pair == null) {
                    s.loaded = true;
                    s.scanned = true;
                    continue;
                }
                String u = pair[0];
                nome.StyleSheet hit = parsed.get(u);
                if (hit != null) {
                    nome.StyleSheet again = new nome.StyleSheet(hit);
                    again.chain.addAll(s.chain);
                    again.scanned = false;
                    again.url = u;
                    sheets.set(i, again);
                    s = again;
                    loaded++;
                } else if (s.layer == -2) {
                    // A MALFORMED `@import` IS DROPPED, not imported
                    // unlayered: `layer()` with no name is not a layer, and CSS
                    // drops the rule rather than guessing at it.
                    s.loaded = true;
                    s.scanned = true;
                    continue;
                } else {
                    nome.Resources.Outcome out = res.get(u);
                    if (out.kind == nome.Resources.FOUND) {
                        s.src = out.bytes;
                        s.url = u;
                        buildSheet(s);
                        s.loaded = true;
                        parsed.put(u, s);
                        loaded++;
                    } else if (out.kind == nome.Resources.DEFERRED) {
                        // NOT YET, so the position is LEFT ALONE -- not loaded,
                        // not scanned, and counted so the caller knows to come
                        // back. SPEC 5.3 rule 8: every other outcome is final,
                        // and this one is a fact about the host.
                        //
                        // UNREACHABLE FROM A RESOLVER THIS HOST WOULD WRITE,
                        // because Java can block. It is here because an embedder
                        // MAY answer it and the four halves must agree about
                        // what happens if one does.
                        deferredCount++;
                        continue;
                    } else {
                        // MARKED LOADED EVEN THOUGH IT IS NOT, so that a fetch
                        // that failed is not tried again. The placeholder stays
                        // empty and contributes nothing.
                        s.loaded = true;
                        s.scanned = true;
                        continue;
                    }
                }
            }
            if (s.loaded && !s.scanned) {
                s.scanned = true;
                // AND WHAT IT IMPORTS GOES BEFORE IT. CSS says an `@import`'s
                // rules act as though written where the `@import` is, so the
                // imported sheet's rules come before every rule of the sheet
                // that named it -- which in this model is a position in the
                // list. AND THE WALK STAYS WHERE IT IS, because what was just
                // put in front of `i` is what it should look at next.
                if (spliceImports(res, i, s) > 0) {
                    i--;
                }
            }
        }
        // AND THE CASCADE BEFORE THE IMAGES, not after. A stage ends with the
        // document consistent, which is why it runs at all -- but a CSS image
        // is named by a COMPUTED VALUE, so the walk that finds one needs the
        // cascade to have already taken the sheets this phase fetched into
        // account. An image changes no computed value, so nothing has to run
        // again behind it.
        if (loaded > 0) {
            cascade(e);
        }
        loaded += resolveImages(res);
        loaded += resolveCSSImages(e, res);
        loaded += resolveObjects(res);
        loaded += resolveFonts(res);
        // AND THE DISPLAY ARENA IS DROPPED, because what an element REPRESENTS is
        // now part of it and this phase is what settles that. Nothing cleared this
        // cache before and nothing needed to: `rp-unsaid` was the only answer, so
        // the arena did not depend on the phase. It does now, and a cache that
        // outlived the fact it was computed from would make `display()` before
        // `resolve()` permanent.
        disp = null;
        // AND THE BOX TREE WITH IT: it is built FROM `disp`, and an `<object>`
        // whose data did not arrive becomes an ORDINARY element here -- whose
        // children ARE visited, where a replaced element's are not.
        boxBuilt = false;
        resolved = true;
        // AND WRITTEN BACK, so a later round starts where this one stopped.
        resBytes = res.charged();
        return loaded;
    }

    /// What `href` resolves against, and what a reference written INSIDE the
    /// sheet resolves against. They are different questions -- `css/a.css`
    /// names `b.css`, so the import's href resolves against `css/a.css` while a
    /// `url()` in the fetched `css/b.css` resolves against `css/b.css` -- and
    /// both fall back to the document's base.
    private String hrefBase(nome.StyleSheet s) {
        if (s == null || s.base.isEmpty()) {
            return baseURL();
        }
        return s.base;
    }

    String innerBase(nome.StyleSheet s) {
        if (s == null || s.url.isEmpty()) {
            return baseURL();
        }
        return s.url;
    }

    /// The document's base URL: `<base href>` against the config's, which is
    /// `nome.docurl`'s answer and not a string join.
    String baseURL() {
        String cfgBase = cfg.baseURL == null ? "" : cfg.baseURL;
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells recs = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        nome.Port.Cells in = nome.Port.newCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
        // allocate for itself.
        nome.Port.Cells i1 = nome.Port.newCells();
        nome.Port.Cells i2 = nome.Port.newCells();
        nome.Port.Cells i3 = nome.Port.newCells();
        nome.Port.Cells i4 = nome.Port.newCells();
        nome.Port.Cells i5 = nome.Port.newCells();
        int cfgRec = -1;
        if (!cfgBase.isEmpty()) {
            byte[] b = cfgBase.getBytes(
                java.nio.charset.StandardCharsets.UTF_8);
            for (int i = 0; i < b.length; i++) {
                nome.Port.cellsPush(in, b[i] & 0xff);
            }
            cfgRec = nome.Url.parse(out, recs, tmp, in, 0,
                                    nome.Port.cellsLen(in), -1,
                                    i1, i2, i3, i4, i5);
            if (nome.Port.cellsAt(recs, cfgRec + nome.Url.ufValid()) != 1) {
                cfgRec = -1;
            }
        }
        int r = nome.Docurl.documentBase(out, recs, tmp, in, nodes, attrs, text,
                                        root, cfgRec, i1, i2, i3, i4, i5);
        if (r < 0 || nome.Port.cellsAt(recs, r + nome.Url.ufValid()) != 1) {
            return cfgBase;
        }
        nome.Port.Cells sink = nome.Port.newCells();
        nome.Url.serialize(sink, out, recs, r);
        byte[] bs = new byte[nome.Port.cellsLen(sink)];
        for (int i = 0; i < bs.length; i++) {
            bs[i] = (byte) nome.Port.cellsAt(sink, i);
        }
        return new String(bs, java.nio.charset.StandardCharsets.UTF_8);
    }

    /// Puts a placeholder in front of `at` for every `@import` the sheet there
    /// names, in the order it named them. Answers how many.
    private int spliceImports(nome.Resources res, int at, nome.StyleSheet s) {
        java.util.List<nome.StyleSheet> made = new java.util.ArrayList<>();
        int rules = nome.Sheet.ruleCount(s.rules);
        for (int r = 0; r < rules; r++) {
            if (nome.Sheet.ruleAt(s.rules, r, nome.Sheet.rfKind())
                    != nome.Sheet.rkAt()) {
                continue;
            }
            if (nome.Sheet.atIsImport(s.src, s.toks,
                    nome.Sheet.ruleAt(s.rules, r, nome.Sheet.rfName())) != 1) {
                continue;
            }
            int t = nome.Sheet.importRef(s.src, s.toks, s.rules, r);
            if (t < 0) {
                continue;
            }
            int span = nome.Sheet.refSpan(s.src, s.toks, t);
            if (span <= 0) {
                continue;
            }
            // `supports()` IS STATIC, so a false one means the import is never
            // PERFORMED -- there is nothing to fetch and nothing to keep. A
            // condition that does not parse invalidates the whole rule, which
            // is the same action for a different reason.
            int sat = nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                           nome.Sheet.ipSupportsAt());
            if (sat >= 0) {
                int send = nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                                nome.Sheet.ipSupportsEnd());
                if (supportsOK(s.src, s.toks, sat, send) != 1) {
                    continue;
                }
            }
            String ref = refText(s.src, nome.Sheet.refAt(s.src, s.toks, t),
                                 span);
            // A CYCLE IS IGNORED AND NOT FOLLOWED, which is CSS's own rule: an
            // `@import` naming a sheet already in the chain this one was
            // reached through is not performed. `a.css` importing itself is
            // legal CSS to WRITE.
            String base = innerBase(s);
            String[] pair = res.resolveAgainst(base, ref);
            if (pair != null && s.chain.contains(pair[0])) {
                continue;
            }
            nome.StyleSheet made1 = new nome.StyleSheet(new byte[0], s.origin,
                                                        s.ctx, false);
            made1.tree = s.tree;
            made1.href = ref;
            made1.base = base;
            made1.layer = importLayer(s, r);
            made1.media = tokenText(s.src, s.toks,
                nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                      nome.Sheet.ipMediaAt()),
                nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                      nome.Sheet.ipMediaEnd()));
            made1.chain.addAll(s.chain);
            if (pair != null) {
                made1.chain.add(pair[0]);
            }
            made.add(made1);
        }
        if (made.isEmpty()) {
            return 0;
        }
        sheets.addAll(at, made);
        return made.size();
    }

    /// The layer an `@import` brings its sheet into: -1 for none, a fresh
    /// anonymous one for `layer`, and the named path for `layer(a.b)`.
    ///
    /// DECLARED IN THE IMPORTING SHEET'S ORIGIN, under the layer the `@import`
    /// itself is in -- which for a top-level `@import` is the sheet's own, and a
    /// sheet that is nobody's import has none.
    private int importLayer(nome.StyleSheet s, int r) {
        int kind = nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                         nome.Sheet.ipLayerKind());
        if (kind == 0) {
            return -1;
        }
        layerArenas(s.origin);
        int parent = s.layer;
        if (kind == 1) {
            return nome.Layers.lyAnon(lys.get(s.origin), lyText.get(s.origin),
                                      s.src, parent);
        }
        int from = nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                         nome.Sheet.ipLayerAt());
        int to = nome.Sheet.importPart(s.src, s.toks, s.rules, r,
                                       nome.Sheet.ipLayerEnd());
        if (from < 0 || to <= from) {
            // `layer()` WITH NOTHING IN IT IS NOT A LAYER. The grammar wants a
            // name, so this is a malformed `@import` -- and CSS drops one of
            // those entirely rather than importing it unlayered.
            return -2;
        }
        return nome.Layers.lyPath(lys.get(s.origin), lyText.get(s.origin),
                                  s.src, s.toks, from, to, parent);
    }

    /// An `@import`'s `supports()`: 1, 0, or -1 for one that does not parse.
    ///
    /// TWO GRAMMARS AND NOT ONE. css-cascade writes it
    /// `supports( [ <supports-condition> | <declaration> ] )`, so
    /// `supports(display: flex)` is a BARE declaration where
    /// `@supports (display: flex)` is a parenthesised condition -- and the
    /// condition parser refuses the bare form, correctly.
    private static int supportsOK(byte[] src, nome.Port.Cells toks, int from,
                                  int to) {
        int got = nome.Supports.supportsCondition(nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), src, toks, from, to);
        if (got >= 0) {
            return got;
        }
        return nome.Supports.declValue(nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            src, toks, from, to);
    }

    /// The source a token range covers, or "".
    private static String tokenText(byte[] src, nome.Port.Cells toks, int from,
                                    int to) {
        if (from < 0 || to <= from) {
            return "";
        }
        int start = nome.Port.cellsAt(toks, from + 1);
        int end = start;
        for (int i = from; i < to; i += 3) {
            int e = nome.Port.cellsAt(toks, i + 1)
                  + nome.Port.cellsAt(toks, i + 2);
            if (e > end) {
                end = e;
            }
        }
        return new String(src, start, end - start,
                          java.nio.charset.StandardCharsets.UTF_8).trim();
    }

    // --- THE FACES (P7.1 slice 3, the last half) ---------------------------

    /// Every `@font-face` the document declares, fetched and unwrapped, in the
    /// order it declared them.
    /** Fetches every `<object data>` and keeps only WHETHER it arrived. */
    /**
     * Builds the box tree and answers its ROOT box, or -1 for a document that
     * makes none. FIRST CALLER OUTSIDE A GATE: `bt-build` has been right since
     * D235 and its only callers were two gates, which is why the projection loop
     * had nowhere to start (D824).
     *
     * AND THE CACHE IS A COST GUARD AND NOT A CORRECTNESS ONE -- rebuilding gives
     * the same tree. The correctness half is the INVALIDATION, in `resolve`.
     */
    public int boxTree(nome.Engine e) {
        if (boxBuilt) {
            return boxRoot;
        }
        nome.Port.Cells d = display(e);
        nome.Port.Cells g = generated(e);
        boxes = nome.Port.newCells();
        boxKids = nome.Port.newCells();
        boxRoot = nome.Boxtree.btBuild(boxes, boxKids, nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nodes, slotOf, text,
            d, g, documentElement());
        // A MULTI-COLUMN CONTAINER HOLDS NO LINES OF ITS OWN (D1016): text
        // directly in one is moved into an anonymous block child, which the
        // column walk breaks across the columns like any paragraph child.
        nome.Port.Cells probe = nome.Port.newCells();
        nome.Blocklayout.bmPush(probe, 0, 0, 0, 0, 0, 0, 0, 0, nome.Sizing.szAuto(),
            nome.Sizing.szAuto());
        int nb = nome.Boxtree.bxCount(boxes);
        for (int b = 0; b < nb; b++) {
            int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
            if (el >= 0 && multicolCells(el, nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfInner()),
                    nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfOuter()), 0, probe)) {
                nome.Boxtree.btWrapInline(boxes, boxKids, b);
            }
        }
        boxBuilt = true;
        return boxRoot;
    }

    /**
     * Fills the two arenas `rd-run` reads -- `nome.adjoin`'s facts and
     * `nome.blocklayout`'s box model -- one row per box in box order. Answers how
     * many rows it wrote. THE SECOND OF THE PROJECTION DRIVER'S THREE
     * PREREQUISITES (D824).
     *
     * AND THE LOGICAL-TO-PHYSICAL MAPPING IS ASKED, NOT COPIED: `wm-physical`
     * turns a logical term plus a mode into a side, because writing §6.4's table
     * out here would be a fifth copy of a table kin owns.
     */
    /** `nome.exclusion`'s `shapes` arena (D1032); see the Go host's `floatShapes`. */
    nome.Port.Cells floatShapes(nome.Engine e, nome.Port.Cells model) {
        nome.Port.Cells out = nome.Port.newCells();
        int n = boxCount(e);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el < 0 || nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmFloat()) == 0) continue;
            String v = value(el, "shape-outside").trim();
            if (v.isEmpty() || v.equals("none")) continue;
            String mv = value(el, "shape-margin").trim();
            int margin;
            if (mv.contains("%")) {
                int[] sp = lengthSplit(el, "shape-margin", mv);
                margin = sp == null ? 0 : sp[1];
            } else {
                margin = lengthIn(el, "shape-margin", mv);
            }
            byte[] src = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, src);
            nome.Port.Cells ctx = nome.Port.newCells();
            nome.Cssvalues.ctxFill(ctx, fontSizeOf(writerOf(el, "shape-outside")), cfg.rootFontSize,
                0, 0, 0, 0, cfg.viewportWidth, cfg.viewportHeight, 0);
            nome.Exclusion.exParseOutside(out, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), ctx, src, toks, b, margin);
        }
        return out;
    }

    public int layoutFacts(nome.Engine e, nome.Port.Cells facts,
                           nome.Port.Cells model) {
        boxTree(e);
        int n = boxCount(e);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            int root = (b == boxRoot) ? 1 : 0;
            if (el < 0) {
                nome.Blocklayout.bmPush(model, 0, 0, 0, 0, 0, 0, 0, 0,
                    nome.Sizing.szAuto(), nome.Sizing.szAuto());
                nome.Adjoin.afPush(facts, 1, 1, 0, 0, 0, 1, 0, 1, 0, 0, root, 0);
                continue;
            }
            int mode = wmOfEl.containsKey(el) ? wmOfEl.get(el) : 0;
            int dir = dirOfEl.containsKey(el) ? dirOfEl.get(el) : 0;
            int used = nome.Wm.wmUsedDir(mode, dir, nome.Wm.wmMixed());
            int mbs = edgeLu(el, "margin", nome.Wm.lgBlockStart(), mode, used);
            int mbe = edgeLu(el, "margin", nome.Wm.lgBlockEnd(), mode, used);
            int mis = edgeLu(el, "margin", nome.Wm.lgInlineStart(), mode, used);
            int mie = edgeLu(el, "margin", nome.Wm.lgInlineEnd(), mode, used);
            int ebs = edgeLu(el, "border", nome.Wm.lgBlockStart(), mode, used)
                + edgeLu(el, "padding", nome.Wm.lgBlockStart(), mode, used);
            int ebe = edgeLu(el, "border", nome.Wm.lgBlockEnd(), mode, used)
                + edgeLu(el, "padding", nome.Wm.lgBlockEnd(), mode, used);
            int eis = edgeLu(el, "border", nome.Wm.lgInlineStart(), mode, used)
                + edgeLu(el, "padding", nome.Wm.lgInlineStart(), mode, used);
            int eie = edgeLu(el, "border", nome.Wm.lgInlineEnd(), mode, used)
                + edgeLu(el, "padding", nome.Wm.lgInlineEnd(), mode, used);
            int wv = sizeLu(el, "width");
            int hv = sizeLu(el, "height");
            // AND A REPLACED ELEMENT BY §10.3.2 AND §10.6.2 (D926).
            int[] rs = replacedSize(el, wv, hv);
            wv = rs[0];
            hv = rs[1];
            int bsize = nome.Geom.gmBlockSize(wv, hv, mode);
            int isize = nome.Geom.gmInlineSize(wv, hv, mode);
            // AND HOW MUCH OF EACH EDGE WAS BORDER (D942).
            int row = nome.Blocklayout.bmPushBordered(model, mbs, mbe, mis, mie, ebs,
                ebe, eis, eie, bsize, isize,
                edgeLu(el, "border", nome.Wm.lgBlockStart(), mode, used),
                edgeLu(el, "border", nome.Wm.lgBlockEnd(), mode, used),
                edgeLu(el, "border", nome.Wm.lgInlineStart(), mode, used),
                edgeLu(el, "border", nome.Wm.lgInlineEnd(), mode, used));
            // AND A PERCENTAGE INLINE SIZE (D877), resolved in layout.
            String pctProp = nome.Wm.wmVertical(mode) == 1 ? "height" : "width";
            String pv = value(el, pctProp).trim();
            int p = nome.Sizing.szPctOf(pv.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (p != nome.Sizing.szAuto()) {
                nome.Blocklayout.bmSetPct(model, row, p);
            } else if (pv.contains("%")) {
                // AND A `calc()` WITH A PERCENTAGE IN IT (D906).
                int[] split = lengthSplit(el, pctProp, pv);
                if (split != null) {
                    nome.Blocklayout.bmSetPct(model, row, split[0]);
                    nome.Blocklayout.bmSetPctAdd(model, row, split[1]);
                }
            }
            // AND PERCENTAGE MARGINS AND PADDINGS (D881).
            int[] terms = {nome.Wm.lgBlockStart(), nome.Wm.lgBlockEnd(),
                nome.Wm.lgInlineStart(), nome.Wm.lgInlineEnd()};
            for (int k = 0; k < 4; k++) {
                String side = sideName(nome.Wm.wmPhysical(terms[k], mode, used));
                // AND A `calc()` WITH ONE IN IT (D907).
                int[] pm = pctOrSplit(el, "margin-" + side);
                if (pm != null) nome.Blocklayout.bmSetEdgePct(model, row, k, pm[0]);
                int[] pp = pctOrSplit(el, "padding-" + side);
                if (pp != null) nome.Blocklayout.bmSetEdgePct(model, row, k + 4, pp[0]);
            }
            // AND §10.4's CLAMPS (D882), which no host passed even as lengths.
            boolean vert = nome.Wm.wmVertical(mode) == 1;
            String minv = value(el, vert ? "min-height" : "min-width").trim();
            String maxv = value(el, vert ? "max-height" : "max-width").trim();
            int lo = 0, hi = nome.Sizing.szNoMax();
            int[] pmin = pctOrSplit(el, vert ? "min-height" : "min-width");
            if (pmin != null) {
                nome.Blocklayout.bmSetBoundPct(model, row, 0, pmin[0]);
                lo = pmin[1];
            } else if (!minv.isEmpty() && !minv.equals("auto")) {
                lo = lengthIn(el, vert ? "min-height" : "min-width", minv);
            }
            int[] pmax = pctOrSplit(el, vert ? "max-height" : "max-width");
            if (pmax != null) {
                nome.Blocklayout.bmSetBoundPct(model, row, 1, pmax[0]);
                // A BARE PERCENTAGE KEEPS `none` UNTIL IT IS RESOLVED (D907).
                if (pmax[1] != 0) hi = pmax[1];
            } else if (!maxv.isEmpty() && !maxv.equals("none")) {
                hi = lengthIn(el, vert ? "max-height" : "max-width", maxv);
            }
            nome.Blocklayout.bmSetBounds(model, row, lo, hi);
            // AND A PERCENTAGE BLOCK SIZE (D883).
            // AND A `calc()` WITH ONE IN IT (D908).
            int[] pb = pctOrSplit(el, vert ? "width" : "height");
            if (pb != null) {
                nome.Blocklayout.bmSetBlockPct(model, row, pb[0]);
                nome.Blocklayout.bmSetBlockPctAdd(model, row, pb[1]);
            }
            // AND §10.7's BLOCK-AXIS CLAMPS (D884).
            String bminv = value(el, vert ? "min-width" : "min-height").trim();
            String bmaxv = value(el, vert ? "max-width" : "max-height").trim();
            int blo = 0, bhi = nome.Sizing.szNoMax();
            int[] pbmin = pctOrSplit(el, vert ? "min-width" : "min-height");
            if (pbmin != null) {
                nome.Blocklayout.bmSetBlockBoundPct(model, row, 0, pbmin[0]);
                blo = pbmin[1];
            } else if (!bminv.isEmpty() && !bminv.equals("auto")) {
                blo = lengthIn(el, vert ? "min-width" : "min-height", bminv);
            }
            int[] pbmax = pctOrSplit(el, vert ? "max-width" : "max-height");
            if (pbmax != null) {
                nome.Blocklayout.bmSetBlockBoundPct(model, row, 1, pbmax[0]);
                if (pbmax[1] != 0) bhi = pbmax[1];
            } else if (!bmaxv.isEmpty() && !bmaxv.equals("none")) {
                bhi = lengthIn(el, vert ? "max-width" : "max-height", bmaxv);
            }
            nome.Blocklayout.bmSetBlockBounds(model, row, blo, bhi);
            // AND THE FLEX CELLS (D946); the Go host's comment has the rest.
            flexCells(el, row, model);
            // AND THE MULTICOL CELLS (D1005, P4.8 S3); the Go host's comment
            // has the rest.
            boolean multicol = multicolCells(el, boxAt(e, b, nome.Boxtree.bfInner()),
                boxAt(e, b, nome.Boxtree.bfOuter()), row, model);
            // AND ITS GRID LINES (D951); the Go host's comment has the rest.
            nome.Blocklayout.bmSetGridLines(model, row, gridLine(el, "grid-column-start"),
                gridLine(el, "grid-column-end"), gridLine(el, "grid-row-start"),
                gridLine(el, "grid-row-end"));
            // AND `justify-self` (D963); the Go host's comment has the rest.
            String js = value(el, "justify-self").trim();
            if (js.isEmpty() || js.equals("auto")) {
                js = "";
                int jp = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
                if (jp >= 0 && nome.Dom.nodeAt(nodes, jp, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                    js = value(jp, "justify-items").trim();
                }
            }
            int ja;
            switch (js) {
                case "start": case "flex-start": case "self-start": case "left": ja = nome.Flexcross.caFlexStart(); break;
                case "end": case "flex-end": case "self-end": case "right": ja = nome.Flexcross.caFlexEnd(); break;
                case "center": ja = nome.Flexcross.caCenter(); break;
                default: ja = nome.Flexcross.caStretch();
            }
            nome.Blocklayout.bmSetJustifySelf(model, row, ja);
            // AND `grid-auto-flow` (D969); the Go host's comment has the rest.
            int gflow = 0;
            for (String w : value(el, "grid-auto-flow").trim().split("\\s+")) {
                if (w.equals("dense")) {
                    gflow |= 1;
                } else if (w.equals("column")) {
                    gflow |= 2;
                }
            }
            nome.Blocklayout.bmSetGridFlow(model, row, gflow);
            // AND `box-sizing` (D885).
            if (value(el, "box-sizing").trim().equals("border-box")) {
                nome.Blocklayout.bmSetBorderBox(model, row);
            }
            int block = boxAt(e, b, nome.Boxtree.bfOuter())
                == nome.Display.otBlock() ? 1 : 0;
            int heightAuto = (bsize == nome.Sizing.szAuto()) ? 1 : 0;
            int heightZero = (bsize == 0) ? 1 : 0;
            String pos = value(el, "position").trim();
            int flow = (pos.equals("absolute") || pos.equals("fixed")) ? 0 : 1;
            // `af-top-edge` AGREES WITH `bm-edges-block-start` BY CONSTRUCTION,
            // which `nome.blocklayout`'s comment asks for: keeping the two
            // consistent is the host's job.
            int topEdge = (ebs > 0) ? 1 : 0;
            int bottomEdge = (ebe > 0) ? 1 : 0;
            // AND WHETHER IT ESTABLISHES A BLOCK FORMATTING CONTEXT (D858),
            // which no host set until then: §9.4.1's list, in `aj-new-bfc`.
            int plain = boxAt(e, b, nome.Boxtree.bfInner())
                == nome.Display.itFlow() ? 1 : 0;
            String fl = value(el, "float").trim();
            int floated = (!fl.isEmpty() && !fl.equals("none")) ? 1 : 0;
            // AND WHICH SIDE IT FLOATS TO (D976, P3.13 S1); the Go host's
            // comment has the rest. Not for a flex item, a grid item or an
            // out-of-flow box, on which `float` has no effect.
            int fside = 0;
            if (!pos.equals("absolute") && !pos.equals("fixed")) {
                boolean parentFlexOrGrid = false;
                int fp = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
                if (fp >= 0 && nome.Dom.nodeAt(nodes, fp, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                    switch (value(fp, "display").trim()) {
                        case "flex": case "inline-flex": case "grid": case "inline-grid":
                            parentFlexOrGrid = true;
                    }
                }
                if (!parentFlexOrGrid) {
                    // A FLOAT'S SIDE IS PHYSICAL (CSS 2.1 §9.5.1 / css-writing-modes-4
                    // §7.5: the keywords always refer to the left/right side of the
                    // line, relative to the writing mode of the CONTAINING BLOCK, once
                    // `inline-start`/`inline-end` have already computed to the keyword
                    // by the box's OWN direction, D751). `bl-flush`'s mirror (D1007)
                    // undoes `bm-float`'s start/end by the CONTAINER's `af-dir`, so the
                    // side must be chosen by the containing block's used direction too
                    // -- a float whose own `direction` differs from its container's got
                    // the wrong physical side before this, mapped by its own.
                    int cbUsed = used;
                    if (fp >= 0) {
                        int pmode = wmOfEl.containsKey(fp) ? wmOfEl.get(fp) : 0;
                        int pdir = dirOfEl.containsKey(fp) ? dirOfEl.get(fp) : 0;
                        cbUsed = nome.Wm.wmUsedDir(pmode, pdir, nome.Wm.wmMixed());
                    }
                    switch (fl) {
                        case "left": fside = (cbUsed == nome.Wm.wmRtl()) ? 2 : 1; break;
                        case "right": fside = (cbUsed == nome.Wm.wmRtl()) ? 1 : 2; break;
                    }
                }
            }
            nome.Blocklayout.bmSetFloat(model, row, fside);
            // AND A FLOAT LEAVES THE FLOW (P3.13 S4), which is the switch S1-S3
            // waited behind: `bl-layout` places a child as a float only when
            // `af-flow` is 0 AND `bm-float` is not. A float inside inline content
            // too (P3.13 inline floats S3): `display` made it an outer-inline
            // atomic, `paGather` keeps its placeholder, `textPass` writes its
            // anchor and the paragraph's own `bl-inline-floats` places it.
            if (fside != 0) {
                flow = 0;
            }
            int scrolls = 0;
            for (String axis : new String[] {"overflow-x", "overflow-y"}) {
                String o = value(el, axis).trim();
                if (!o.isEmpty() && !o.equals("visible") && !o.equals("clip")) {
                    scrolls = 1;
                }
            }
            int bfc = nome.Adjoin.ajNewBfc(plain, floated, scrolls, 1 - flow);
            // AND A MULTICOL CONTAINER ESTABLISHES ONE (css-multicol-1 §2); the
            // Go host's comment has the rest.
            if (multicol) {
                bfc = 1;
            }
            // AND `clear` (P3.13 S4), which no host set: `af-clear` was always
            // nought, which nobody could see while no float left the flow. Start
            // and end by the used direction, as `float` is above.
            int clear = 0;
            switch (value(el, "clear").trim()) {
                case "left":
                    clear = 1;
                    if (used == nome.Wm.wmRtl()) { clear = 2; }
                    break;
                case "right":
                    clear = 2;
                    if (used == nome.Wm.wmRtl()) { clear = 1; }
                    break;
                case "inline-start": clear = 1; break;
                case "inline-end": clear = 2; break;
                case "both": clear = 3; break;
            }
            int frow = nome.Adjoin.afPush(facts, flow, block, bfc, topEdge, bottomEdge,
                heightAuto, heightZero, 1, 0, 0, root, clear);
            // AND THE BOX'S OWN `direction` (P3.16 RTL), which `rd-statics`
            // reads off a box's PARENT when it fills `rd-fx-dir` -- the
            // static-position containing block's own, not the page's.
            nome.Adjoin.afSet(facts, frow, nome.Adjoin.afDir(), dir);
        }
        return n;
    }

    /** The OpenType LANGUAGE tag every run is shaped with, `dflt`. The SCRIPT
     * tag is each run's own (script S2): `scOtTag` of the script
     * `paScriptRuns` gave it. */
    private static final int DFLT_TAG =
        ('d' << 24) | ('f' << 16) | ('l' << 8) | 't';

    /**
     * SPEC 2.2's TEXT stage: every inline formatting context broken into lines,
     * written where `rd-run` reads them. Answers how many paragraphs it measured.
     *
     * THE FIFTH OF THE FIVE STAGES, and the one that is not kin's: shaping needs a
     * font and the pass is a loop over paragraphs (D208, D682).
     *
     * IT IS A PASS OF ITS OWN: `pa-context` asks the FACTS arena whether a box
     * establishes an inline formatting context, so the facts must be complete.
     *
     * THE OUTPUT IS TWO ARENAS: `lines` is two cells per box -- how many line boxes
     * and where its heights begin -- and `heights` holds one height per line.
     * `blLineHeightAt` answers NOUGHT past the end, so a paragraph nobody measured
     * behaves as a paragraph of no height.
     */
    // An inline-block laid out once everything inside it has its lines, and its
    // margin box and baseline written into its metrics row (D944); the Go host's
    // `inlineBlockMetrics` has the rest.
    private void inlineBlockMetrics(int b, nome.Port.Cells facts, nome.Port.Cells model,
            nome.Port.Cells lines, nome.Port.Cells heights, nome.Port.Cells intr,
            nome.Port.Cells lmetrics, nome.Port.Cells lastBase) {
        if (nome.Round.rdIsInlineBlock(boxes, model, b) != 1) {
            return;
        }
        // AND NOT A FLOAT (P3.13 inline floats S3): it is laid out by its
        // paragraph's `bl-inline-floats`, beside the line and not on it, so
        // its height is no line's business and its row keeps its font's.
        if (nome.Para.paFloatBox(facts, model, b) == 1) {
            return;
        }
        int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
        int mode = nome.Wm.wmHorizontalTb(), dir = nome.Wm.wmLtr();
        if (el >= 0) {
            mode = wmOfEl.containsKey(el) ? wmOfEl.get(el) : 0;
            dir = dirOfEl.containsKey(el) ? dirOfEl.get(el) : 0;
        }
        nome.Port.Cells frags = nome.Port.newCells();
        nome.Port.Cells links = nome.Port.newCells();
        int f = nome.Round.rdIbLayout(frags, links, nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), boxes, boxKids,
            facts, model, nome.Port.newCells(), nome.Port.newCells(), lines, intr, heights, b, mode, dir);
        if (f < 0) {
            return;
        }
        int mt = nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmMarginBlockStart());
        int hgt = nome.Fragment.frAt(frags, f, nome.Fragment.ffBlockSize()) + mt
            + nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmMarginBlockEnd());
        int bse = nome.Round.rdLastBaseline(frags, links, model, lastBase, f);
        int has = 1;
        if (bse < 0) {
            bse = 0;
            has = 0;
        } else {
            bse += mt;
        }
        int visible = 1;
        if (el >= 0) {
            for (String axis : new String[] {"overflow-x", "overflow-y"}) {
                String o = value(el, axis).trim();
                if (!(o.isEmpty()) && !o.equals("visible")) {
                    visible = 0;
                }
            }
        }
        int at = b * nome.Linebox.lbStride();
        nome.Port.cellsSet(lmetrics, at, nome.Linebox.lbAtomicAscent(hgt, bse, has, visible));
        nome.Port.cellsSet(lmetrics, at + 1, nome.Linebox.lbAtomicDescent(hgt, bse, has, visible));
        nome.Port.cellsSet(lmetrics, at + 2, hgt);
    }

    public int textPass(nome.Engine e, nome.Port.Cells facts,
                        nome.Port.Cells model, nome.Port.Cells lines,
                        nome.Port.Cells heights, nome.Port.Cells texts,
                        nome.Port.Cells runs, nome.Port.Cells uni,
                        nome.Port.Cells atomics, nome.Port.Cells intr,
                        int inline, int dir) {
        boxTree(e);
        int n = boxCount(e);
        linkRows = nome.Port.newCells();
        // AND EVERY BOX'S INTRINSIC SIZES (D938); the Go host's comment has the rest.
        nome.Port.cellsDrop(intr, 0);
        for (int b = 0; b < n; b++) {
            nome.Port.cellsPush(intr, 0);
            nome.Port.cellsPush(intr, 0);
        }
        // EVERY BOX'S USED CONTENT WIDTH (D865), which a paragraph breaks to:
        // the box model holds the COMPUTED width, `auto` for most paragraphs.
        nome.Port.Cells widths = nome.Port.newCells();
        for (int b = 0; b < n; b++) {
            nome.Port.cellsPush(widths, 0);
        }
        if (boxRoot >= 0) {
            nome.Blocklayout.blContentInline(model, boxes, boxKids, boxRoot,
                inline, dir, widths);
        }
        // THE TEXT INDEX IS FILLED FOR EVERY BOX BEFORE THE LOOP, which is forced
        // by which box a row belongs to: a paragraph's row is filed under its TEXT
        // box, and a text box comes AFTER its paragraph in box order.
        for (int b = 0; b < n; b++) {
            nome.Port.cellsPush(texts, -1);
            nome.Port.cellsPush(texts, 0);
            nome.Port.cellsPush(texts, -1);
            nome.Port.cellsPush(texts, 0);
            nome.Port.cellsPush(texts, nome.Dlbuild.bgNone());
            nome.Port.cellsPush(texts, 0);
            nome.Port.cellsPush(texts, -1);
            // AND NO DECORATION STROKES (D904).
            nome.Port.cellsPush(texts, -1);
            nome.Port.cellsPush(texts, 0);
            nome.Port.cellsPush(texts, 0);
        }
        int measured = 0;
        // THE LINE-BOX METRICS, one `nome.linebox` row per box (D896); the Go
        // host's `lineMetrics` has the rest.
        FaceSet fset = faceSet();
        nome.Port.Cells lmetrics = lineMetrics(e, n, fset, model);
        nome.Port.Cells lbs = nome.Port.newCells();
        // THE ARENA IS WIDENED FOR EVERY BOX FIRST, and FROM THE LAST BOX TO THE
        // FIRST (D944); the Go host's comments have the rest.
        nome.Port.Cells lastBase = nome.Port.newCells();
        for (int b = 0; b < n; b++) {
            nome.Port.cellsPush(lines, 0);
            nome.Port.cellsPush(lines, 0);
            nome.Port.cellsPush(lastBase, -1);
        }
        // A BOX WITH NO ELEMENT IS ANONYMOUS (CSS 2.1 §9.2.1.1): the nearest
        // ancestor box's element is what every inherited property below is
        // asked of instead; `parent` is the same walk `paintBoxes` makes.
        int[] parent = boxParents(e);
        // AND EVERY INLINE'S `unicode-bidi` AND `direction` (bidi S4), two
        // cells a box, with every box's parent; see the Go host's `TextPass`.
        nome.Port.Cells bparents = nome.Port.newCells(), ubidi = nome.Port.newCells();
        nome.Para.paMetricParents(boxes, boxKids, nodes, bparents);
        for (int ub = 0; ub < n; ub++) {
            int kind = nome.Para.paUbNormal(), rtl = 0;
            int uel = nome.Boxtree.bxAt(boxes, ub, nome.Boxtree.bfEl());
            if (uel >= 0 && nome.Boxtree.bxAt(boxes, ub, nome.Boxtree.bfOuter()) == nome.Display.otInline()
                    && nome.Dom.nodeAt(nodes, uel, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                switch (value(uel, "unicode-bidi").trim()) {
                    case "embed": kind = nome.Para.paUbEmbed(); break;
                    case "isolate": kind = nome.Para.paUbIsolate(); break;
                    case "bidi-override": kind = nome.Para.paUbBidiOverride(); break;
                    case "isolate-override": kind = nome.Para.paUbIsolateOverride(); break;
                    case "plaintext": kind = nome.Para.paUbPlaintext(); break;
                    default: break;
                }
                if (value(uel, "direction").trim().equals("rtl")) {
                    rtl = 1;
                }
            }
            nome.Port.cellsPush(ubidi, kind);
            nome.Port.cellsPush(ubidi, rtl);
        }
        for (int b = n - 1; b >= -1; b--) {
            if (b + 1 < n) {
                inlineBlockMetrics(b + 1, facts, model, lines, heights, intr, lmetrics,
                    lastBase);
            }
            if (b < 0) {
                break;
            }
            if (nome.Para.paContext(boxes, boxKids, facts, b) != 1) {
                continue;
            }
            // AND IT NEEDS A FONT: nome has no system font source (P2.23).
            if (faceCount() == 0) {
                continue;
            }
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el < 0) {
                // THE BOX ITSELF HAS NO STYLE TO ASK, BUT IT STILL HAS TEXT
                // (found in D1005): every read below is an INHERITED
                // property, so the enclosing box's element is the right one
                // to ask; a NON-inherited one (background, padding, border)
                // is never reached through `el` and stays at its initial
                // value.
                el = ancestorEl(e, parent, b);
                if (el < 0) {
                    continue;
                }
            }
            int lh = lineHeightOf(el);
            if (lh <= 0) {
                // `normal` IS NOT A LENGTH -- CSS 10.8.1 makes it a factor of the
                // font's metrics, which wants the metrics arena this does not build.
                continue;
            }
            nome.Port.Cells cps = nome.Port.newCells();
            nome.Port.Cells owner = nome.Port.newCells();
            // AN EMPTY GATHER IS NOT SKIPPED HERE (D1019): `pa-settle` below
            // still has to say its lines do not count.
            nome.Para.paGatherFloats(boxes, boxKids, facts, model, nodes, text, b, cps,
                    owner);
            // AND ITS WHITE SPACE IS COLLAPSED (D863), css-text-3 §4.1.1, EACH
            // CHARACTER BY ITS OWN INLINE'S `white-space` (D868).
            nome.Port.Cells modes = nome.Port.newCells();
            for (int i = 0, last = -1, mode = 0; i < nome.Port.cellsLen(owner); i++) {
                int bx = nome.Port.cellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.paOwnerEl(boxes, nodes, bx);
                    mode = whiteSpace(oe >= 0 ? oe : el);
                }
                nome.Port.cellsPush(modes, mode);
            }
            nome.Para.paWhiteSpace(modes, cps, owner, nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells());
            // AND §9.4.2 DECIDES WHETHER ITS LINES COUNT (D1019).
            if (nome.Para.paSettle(boxes, boxKids, facts, model, nodes, cps, owner, b) == 0) {
                continue;
            }
            // AND `text-transform` (D890), each character by its own inline's.
            nome.Port.Cells tts = nome.Port.newCells();
            for (int i = 0, last = -1, mode = 0; i < nome.Port.cellsLen(owner); i++) {
                int bx = nome.Port.cellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.paOwnerEl(boxes, nodes, bx);
                    mode = textTransform(oe >= 0 ? oe : el);
                }
                nome.Port.cellsPush(tts, mode);
            }
            nome.Port.Cells tcps = nome.Port.newCells();
            nome.Port.Cells towner = nome.Port.newCells();
            nome.Casemap.cmTransform(tts, cps, owner, tcps, towner);
            cps = tcps;
            owner = towner;
            // AND EACH CHARACTER'S EMBEDDING LEVEL (bidi S3), UAX #9 over the
            // gathered text before it is shaped or broken: lines break in
            // logical order and each is reordered when drawn. The higher-level
            // protocol is CSS's -- the paragraph's level is its `direction`,
            // and its own `unicode-bidi` asks for P2/P3 (`plaintext`) or forces
            // every character to that direction (`bidi-override`, or
            // `isolate-override`, which on a block container is the same).
            // A paragraph whose every level is nought keeps EMPTY levels, which
            // every walk below reads as the identity -- the order it always had.
            nome.Port.Cells levels = nome.Port.newCells();
            {
                int plevel = textAlign(el)[1];
                int plain = 0, forced = 0;
                switch (value(el, "unicode-bidi").trim()) {
                    case "plaintext": plain = 1; break;
                    case "bidi-override":
                    case "isolate-override": forced = 1; break;
                    default: break;
                }
                // AND EACH INLINE'S OWN `unicode-bidi` (bidi S4), as virtual
                // explicit controls mapped back to the text.
                nome.Para.paBidiLevelsInline(cps, owner, boxes, nodes, bparents, ubidi,
                    b, plevel, plain, forced, levels,
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells());
                boolean flat = true;
                for (int fi = 0; fi < nome.Port.cellsLen(levels) && flat; fi++) {
                    flat = nome.Port.cellsAt(levels, fi) == 0;
                }
                if (flat) {
                    nome.Port.cellsDrop(levels, 0);
                }
            }
            // AND EACH CHARACTER'S SCRIPT (script S2), Blink's itemizer over the
            // transformed text: `scripts` holds (end, ICU script) pairs, and a
            // shaping run ends at a script boundary as well as at a face or a
            // level one, so each run is shaped with ITS script's OpenType tag
            // -- Arabic as `arab`, which is what joins it.
            nome.Port.Cells scripts = nome.Port.newCells();
            nome.Para.paScriptRuns(cps, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), scripts);
            // EACH CHARACTER IN ITS OWN INLINE'S FACE (D898); the Go host's
            // comment has the rest.
            int pface = faceOf(fset, el);
            nome.Port.Cells chface = nome.Port.newCells();
            java.util.HashMap<Integer, Integer> boxFace = new java.util.HashMap<>();
            for (int i = 0, last = -1, f = pface, fel = el; i < nome.Port.cellsLen(owner); i++) {
                int bx = nome.Port.cellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    f = pface;
                    fel = el;
                    int oe = nome.Para.paOwnerEl(boxes, nodes, bx);
                    if (oe >= 0) {
                        f = faceOf(fset, oe);
                        fel = oe;
                    }
                    boxFace.put(bx, f);
                }
                // AND A CHARACTER ITS FACE CANNOT DRAW FALLS BACK (D915).
                int cf = f;
                int ccp = nome.Port.cellsAt(cps, i);
                if (ccp > 32 && !covers(fset, f, ccp)) {
                    int g = faceDrawing(fset, fel, ccp);
                    if (g >= 0) cf = g;
                }
                nome.Port.cellsPush(chface, cf);
            }
            int fsize = fontSizeOf(el);
            // EACH CHARACTER AT ITS OWN INLINE'S `font-size` (D895).
            nome.Port.Cells sizes = nome.Port.newCells();
            for (int i = 0, last = -1, sz = fsize; i < nome.Port.cellsLen(owner); i++) {
                int bx = nome.Port.cellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    sz = fsize;
                    int oe = nome.Para.paOwnerEl(boxes, nodes, bx);
                    if (oe >= 0) {
                        int v = fontSizeOf(oe);
                        if (v > 0) sz = v;
                    }
                }
                nome.Port.cellsPush(sizes, sz);
            }
            // THE SHAPER, once per run of one face (D898), each run joined by
            // `shAppend` and scaled by its own face's em square into LAYOUT
            // UNITS; a face with no em square is not scaled.
            nome.Port.Cells buf = nome.Port.newCells();
            nome.Port.Cells norm = nome.Port.newCells();
            nome.Port.Cells work = nome.Port.newCells();
            nome.Port.Cells plan = nome.Port.newCells();
            nome.Port.Cells want = nome.Port.newCells();
            nome.Shape.shDefaultFeatures(want);
            nome.Port.Cells part = nome.Port.newCells();
            nome.Port.Cells sub = nome.Port.newCells();
            int totalCps = nome.Port.cellsLen(cps);
            for (int start = 0; start < totalCps; ) {
                int f = nome.Port.cellsAt(chface, start);
                int end = start;
                nome.Port.cellsDrop(sub, 0);
                while (end < totalCps && nome.Port.cellsAt(chface, end) == f) {
                    end++;
                }
                // AND OF ONE DIRECTION (bidi S3): a run at an odd level is
                // shaped right to left, which its GSUB and GPOS expect, and
                // kept in logical order (`shShapeLogical`), its paired
                // brackets mirrored first (L4) -- HarfBuzz's own order.
                end = nome.Para.paLevelRunEnd(levels, start, end);
                // AND OF ONE SCRIPT (script S2), shaped with that script's tag;
                // joining sees only its own run (cross-run context is parked).
                end = nome.Para.paScriptRunEnd(scripts, start, end);
                int tag = nome.Script.scTagDflt();
                for (int k = 0; k + 1 < nome.Port.cellsLen(scripts); k += 2) {
                    if (nome.Port.cellsAt(scripts, k) > start) {
                        tag = nome.Script.scOtTag(nome.Port.cellsAt(scripts, k + 1));
                        break;
                    }
                }
                int rtlRun = 0;
                if (nome.Port.cellsLen(levels) > 0 && nome.Port.cellsAt(levels, start) % 2 == 1) {
                    rtlRun = 1;
                    nome.Bidi.bdMirrorBrackets(cps, levels, start, end, sub);
                } else {
                    for (int k = start; k < end; k++) {
                        nome.Port.cellsPush(sub, nome.Port.cellsAt(cps, k));
                    }
                }
                nome.Shape.shShapeLogical(faceBytes(f), sub, tag, DFLT_TAG, want,
                    part, norm, work, plan, rtlRun);
                int den = fsize > 0 ? Integer.parseInt(faceAt(f)[1]) : 0;
                // AND EACH GLYPH CARRIES ITS FACE (D914).
                nome.Shape.shAppend(buf, part, start, sizes, den, f);
                start = end;
            }
            int upem = Integer.parseInt(faceAt(pface)[1]);
            // AND EACH ATOMIC INLINE'S OBJECT AS WIDE AS ITS MARGIN BOX (D927).
            nome.Port.Cells owidths = nome.Port.newCells();
            for (int ob = 0; ob < n; ob++) {
                nome.Port.cellsPush(owidths, nome.Para.paOuterInline(model, ob));
            }
            nome.Para.paObjectWidths(cps, buf, owner, owidths);
            // AND AN INLINE FLOAT'S PLACEHOLDER NO ADVANCE AT ALL (P3.13
            // inline floats S3): it marks the float's anchor and takes no
            // room on the line -- the line is banded round the float instead.
            nome.Para.paFloatObjects(cps, buf, owner, facts, model);
            // AND AN ABSPOS BOX'S PLACEHOLDER NO ADVANCE EITHER (P3.16): the
            // same shape as a float's -- its position is its STATIC-POSITION
            // anchor and not a glyph with room on the line.
            nome.Para.paAbsObjects(cps, buf, owner, facts, model);
            // AND `letter-spacing` AND `word-spacing` (D891), into the advances.
            nome.Port.Cells letters = nome.Port.newCells();
            nome.Port.Cells words = nome.Port.newCells();
            for (int i = 0, last = -1, ls = 0, ws = 0; i < nome.Port.cellsLen(owner); i++) {
                int bx = nome.Port.cellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.paOwnerEl(boxes, nodes, bx);
                    int at = oe >= 0 ? oe : el;
                    ls = lengthIn(at, "letter-spacing", value(at, "letter-spacing"));
                    ws = lengthIn(at, "word-spacing", value(at, "word-spacing"));
                }
                nome.Port.cellsPush(letters, ls);
                nome.Port.cellsPush(words, ws);
            }
            nome.Para.paSpacing(cps, buf, letters, words);
            int avail = nome.Port.cellsAt(widths, b);
            nome.Port.Cells out = nome.Port.newCells();
            // AND `text-indent` (D888): a length, or a percentage of the width.
            String tv = value(el, "text-indent").trim();
            int tp = nome.Sizing.szPctOf(tv.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            int indent = tv.isEmpty() ? 0 : tp != nome.Sizing.szAuto()
                ? nome.Lu.luScale(avail, tp, 6400) : lengthIn(el, "text-indent", tv);
            // AND `tab-size` (D905); the Go host has the rest.
            int space = nome.Para.paSpaceAdvance(faceBytes(pface), fsize, upem);
            int tabw = 0, half = 0;
            if (space > 0) {
                tabw = tabWidth(el, space);
                half = space / 2;
                nome.Para.paTabs(cps, buf, tabw, half, indent);
            }
            // THE PARAGRAPH'S MIN- AND MAX-CONTENT WIDTHS (D938).
            {
                nome.Port.Cells imeas = nome.Port.newCells();
                nome.Port.cellsSet(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMin(),
                    nome.Intrinsic.inParaMin(cps, buf, imeas));
                nome.Port.cellsSet(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMax(),
                    nome.Intrinsic.inParaMax(cps, buf, imeas));
                // AND ITS INLINE FLOATS (P3.13 inline floats S3), whose
                // placeholders measured nothing: the paragraph is at least as
                // wide as its widest float, and its widest line is its text
                // with every float beside it.
                int pmin = nome.Port.cellsAt(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMin());
                int pmax = nome.Port.cellsAt(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMax());
                for (int i = 0; i < nome.Port.cellsLen(cps); i++) {
                    int fb = nome.Port.cellsAt(owner, i);
                    if (nome.Port.cellsAt(cps, i) != nome.Para.paObject()
                            || nome.Para.paFloatBox(facts, model, fb) != 1) {
                        continue;
                    }
                    int fmin = nome.Intrinsic.inInner(boxes, boxKids, facts, model, intr, fb,
                        nome.Intrinsic.inMin());
                    int fmax = nome.Intrinsic.inInner(boxes, boxKids, facts, model, intr, fb,
                        nome.Intrinsic.inMax());
                    int omin = nome.Intrinsic.inOuter(model, fb, fmin);
                    if (omin > pmin) {
                        pmin = omin;
                    }
                    pmax += nome.Intrinsic.inOuter(model, fb, fmax);
                }
                nome.Port.cellsSet(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMin(), pmin);
                nome.Port.cellsSet(intr, b * nome.Intrinsic.inStride() + nome.Intrinsic.inMax(), pmax);
            }
            int count = nome.Para.paLinesIndent(cps, buf, avail, out, indent);
            // AND BESIDE A FLOAT (P3.13 S4): the previous round's bands for this
            // paragraph, in its content box, and where there are any the lines
            // are broken against them -- each line its own room and its own
            // start (`paLinesBand`), a line that fits beside no float moved
            // down past it. `lh` is the height each line is ASSUMED to be when
            // its band is asked, the paragraph's own `line-height`. Hyphenation
            // and the tab re-measure are the un-banded breaker's and are not
            // asked of a banded paragraph.
            nome.Port.Cells flts = nome.Port.newCells();
            nome.Port.Cells spots = nome.Port.newCells();
            boolean banded = bands != null
                && nome.Round.rdParaFlts(bands, b, textAlign(el)[1], avail, flts) > 0;
            if (banded) {
                // THE BANDS ARE PHYSICAL; `rdParaFlts` mirrors them, side and
                // extents, by the paragraph's own direction (D1018).
                count = nome.Para.paLinesBand(cps, buf, avail, out, indent, flts, spots, 0, lh);
            }
            // AND `hyphens` (D894); the Go host's comment has the rest.
            nome.Port.Cells hflags = nome.Port.newCells();
            int hglyph = -1, hyw = 0;
            int hmode = hyphensMode(el);
            if (hmode != nome.Lines.lnHyManual() && !banded) {
                nome.Port.Cells hyps = nome.Port.newCells();
                if (hmode == nome.Lines.lnHyAuto() && englishAt(el)) {
                    nome.Lines.lnHyphens(cps, nome.Port.newCells(), nome.Port.newCells(),
                        nome.Port.newCells(), hyps, 2, 3, hmode);
                    byte[] hface = faceBytes(pface);
                    hglyph = nome.Para.paHyphenGlyph(hface);
                    int hs = fontSizeOf(el);
                    if (hs > 0) hyw = nome.Para.paHyphenAdvance(hface, hglyph, hs, upem);
                }
                count = nome.Para.paLinesHyphenated(cps, buf, avail, hyps, hyw, hmode,
                    nome.Port.newCells(), out, hflags, indent);
            }
            // AND A TAB ON A WRAPPED LINE (D936); see the Go host.
            if (tabw > 0 && !banded && nome.Para.paRetab(cps, buf, out, tabw, half, indent) > 0
                    && hmode == nome.Lines.lnHyManual()) {
                count = nome.Para.paLinesIndent(cps, buf, avail, out, indent);
                nome.Para.paRetab(cps, buf, out, tabw, half, indent);
            }
            if (count <= 0) {
                continue;
            }
            // EACH BANDED LINE'S DROP, its spot's top less where the line before
            // it ended: nought for a line that fit where it was, the distance
            // past a float for one that did not. It is added to that line's
            // height, so layout makes room for it, and to every baseline from
            // that line on. And each line's own room and start, which
            // `text-align` and `justify` measure against instead of `avail`.
            int[] drop = new int[count];
            int[] cum = new int[count];
            int[] bandAvail = new int[count];
            int[] bandStart = new int[count];
            int prtl = textAlign(el)[1];
            {
                int prev = 0, acc = 0;
                for (int i = 0; i < count; i++) {
                    bandAvail[i] = avail;
                    if (!banded) {
                        continue;
                    }
                    int top = nome.Lines.lnSpotTop(spots, i);
                    drop[i] = top - prev;
                    acc += drop[i];
                    cum[i] = acc;
                    prev = top + lh;
                    bandAvail[i] = nome.Para.paBandAvail(flts, spots, i, lh, avail);
                    bandStart[i] = nome.Lines.lnSpotInline(spots, i);
                    if (prtl == 1) {
                        bandStart[i] = avail - bandStart[i] - bandAvail[i];
                    }
                }
            }
            // AND NO LETTER SPACING AT A LINE'S END (D909).
            nome.Para.paTrimSpacing(cps, buf, letters, out);
            // AND WHERE EACH INLINE FLOAT IS ANCHORED (P3.13 inline floats
            // S3), AND EACH ABSPOS BOX (P3.16): the line its placeholder
            // fell on, paragraph-wide as `lines` and `heights` count them,
            // and the advance before it there -- the first line's
            // `text-indent` included, which `paAnchorBefore` leaves to its
            // caller. REWRITTEN EVERY PASS, as `autoBlock` is: a banded pass
            // moves the placeholder, and the float or abspos box follows it
            // next round.
            for (int i = 0; i < nome.Port.cellsLen(cps); i++) {
                int fb = nome.Port.cellsAt(owner, i);
                if (nome.Port.cellsAt(cps, i) != nome.Para.paObject()
                        || (nome.Para.paFloatBox(facts, model, fb) != 1
                            && nome.Para.paAbsBox(facts, model, fb) != 1)) {
                    continue;
                }
                int aline = nome.Para.paAnchorLine(out, i);
                int before = nome.Para.paAnchorBefore(buf, out, i);
                if (aline == 0) {
                    before += indent;
                }
                nome.Blocklayout.bmSetAnchor(model, fb, aline, before);
            }
            // AND WHERE EACH ATOMIC INLINE LANDED ON ITS LINE (D927). BESIDE A
            // FLOAT (P3.13), in the line's own band, exactly as the glyphs are.
            {
                int[] ata = textAlign(el);
                nome.Port.Cells bsCells = nome.Port.newCells();
                nome.Port.Cells baCells = nome.Port.newCells();
                nome.Port.Cells cumCells = nome.Port.newCells();
                for (int i = 0; i < count; i++) {
                    nome.Port.cellsPush(bsCells, bandStart[i]);
                    nome.Port.cellsPush(baCells, bandAvail[i]);
                    nome.Port.cellsPush(cumCells, cum[i]);
                }
                // IN VISUAL ORDER (bidi S3), so a box lands where `paRunOfV`
                // leaves room for it.
                nome.Para.paPlaceAtomicsV(cps, buf, out, owner, lmetrics, boxes, model, b,
                    nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmEdgesInlineStart()),
                    nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmEdgesBlockStart()),
                    ata[0], ata[1], avail, indent, bsCells, baCells, cumCells, levels,
                    nome.Port.newCells(), nome.Port.newCells(), lbs,
                    nome.Port.newCells(), atomics);
            }
            nome.Port.cellsSet(lines, b * nome.Blocklayout.blLinesStride(), count);
            nome.Port.cellsSet(lines, b * nome.Blocklayout.blLinesStride() + 1,
                nome.Port.cellsLen(heights));
            // EACH LINE'S OWN HEIGHT (D896).
            int total = 0;
            for (int i = 0; i < count; i++) {
                int hi = nome.Para.paCountedHeight(out, owner, lmetrics, b, i, lbs, facts) + drop[i];
                nome.Port.cellsPush(heights, hi);
                total += hi;
            }
            // AND WHERE ITS LAST LINE'S BASELINE IS (D944).
            if (count > 0) {
                nome.Port.cellsSet(lastBase, b, nome.Para.paLineTopOf(out, owner, lmetrics, b, lbs, count - 1)
                    + nome.Para.paBoxBaselineOf(out, owner, lmetrics, b, count - 1, b, lbs) + cum[count - 1]);
                // AND BOTH INTO THE MODEL (D968).
                nome.Blocklayout.bmSetBaselines(model, b,
                    nome.Para.paLineTopOf(out, owner, lmetrics, b, lbs, 0)
                        + nome.Para.paBoxBaselineOf(out, owner, lmetrics, b, 0, b, lbs) + cum[0],
                    nome.Port.cellsAt(lastBase, b));
            }
            // AND THE PARAGRAPH'S FULL HEIGHT GOES INTO THE BOX MODEL, which is
            // what `blParaSize` says the caller must do. WITHOUT IT A PARAGRAPH
            // CANNOT BREAK: a child is laid out with NO room first and the parent
            // re-lays it with the room LEFT only when `blTaller` says it does not
            // fit, so a paragraph measuring nought always fits.
            //
            // ONLY WHEN THE HEIGHT IS AUTO (CSS 10.6.3). Fragmentation cannot tell
            // -- every fragment is as tall as the lines it took -- but an
            // intrinsic-sizing reader could.
            // AND AGAIN ON A LATER PASS (P3.13 S4) for a paragraph whose height
            // was `auto` before the first one wrote it: a banded paragraph has
            // more lines than it had, and the first pass's answer is not the
            // author's.
            if (nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmBlockSize())
                    == nome.Sizing.szAuto()
                    || (autoBlock != null && autoBlock.getOrDefault(b, false))) {
                if (autoBlock == null) {
                    autoBlock = new java.util.HashMap<>();
                }
                autoBlock.put(b, true);
                nome.Port.cellsSet(model, b * nome.Blocklayout.bmStride()
                    + nome.Blocklayout.bmBlockSize(), total);
            }
            // AND THE GLYPH RUNS, one per line -- the last thing the TEXT stage
            // owes a backend. The positions are relative to the BOX and not the
            // page, because this stage runs once and a box may land on any page.
            // AND WHAT EACH GLYPH STANDS FOR -- 9.10.3's ToUnicode.
            nome.Para.paUnicodeFaced(cps, buf, uni);
            long gotColour = colourOf(el, "color");
            if (gotColour != NO_COLOUR) {
                byte[] face = faceBytes(pface);
                int[] ta = textAlign(el);
                int ascent = nome.Lu.luScale(nome.Metrics.hheaAscender(face),
                    fsize, upem);
                int descent = nome.Lu.luScale(-nome.Metrics.hheaDescender(face),
                    fsize, upem);
                int x0 = nome.Blocklayout.bmAt(model, b,
                    nome.Blocklayout.bmEdgesInlineStart());
                int y0 = nome.Blocklayout.bmAt(model, b,
                    nome.Blocklayout.bmEdgesBlockStart());
                int above = nome.Linebox.lbAbove(lh, ascent, descent);
                // ONE ROW PER TEXT BOX (D893): each holds, per line, only the
                // glyphs its characters own, in its own colour; a hidden text
                // box files none (D889). The Go host's comment has the rest.
                nome.Port.Cells run = nome.Port.newCells();
                // EACH LINE'S GLYPHS IN VISUAL ORDER (bidi S3), L2 over the
                // line's drawn slice -- once a line, and read by every text box.
                nome.Port.Cells[] vis = new nome.Port.Cells[count];
                nome.Port.Cells glevels = nome.Port.newCells();
                for (int i = 0; i < count; i++) {
                    vis[i] = nome.Port.newCells();
                    nome.Para.paVisualGlyphs(buf, cps, out, i, levels, glevels, vis[i]);
                }
                java.util.Set<Integer> seen = new java.util.HashSet<>();
                for (int k = 0; k < nome.Port.cellsLen(owner); k++) {
                    int tb = nome.Port.cellsAt(owner, k);
                    if (!seen.add(tb)) continue;
                    int tel = boxAt(e, tb, nome.Boxtree.bfEl());
                    if (tel < 0 || nome.Dom.nodeAt(nodes, tel, nome.Dom.nfKind()) != nome.Dom.nkText()
                            || hidden(tel)) continue;
                    long tcolour = gotColour;
                    int pe = nome.Dom.nodeAt(nodes, tel, nome.Dom.nfParent());
                    if (pe >= 0) {
                        long c = colourOf(pe, "color");
                        if (c != NO_COLOUR) tcolour = c;
                    }
                    int tsize = fsize;
                    if (pe >= 0) {
                        int v = fontSizeOf(pe);
                        if (v > 0) tsize = v;
                    }
                    // AND ITS DECORATIONS (D904); the Go host has the rest.
                    java.util.List<int[]> decs = decorationsOf(tel);
                    int dfi = boxFace.getOrDefault(tb, 0);
                    byte[] dface = faceBytes(dfi);
                    int dupem = Integer.parseInt(faceAt(dfi)[1]);
                    nome.Port.Cells strokes = nome.Port.newCells();
                    nome.Port.Cells ext = nome.Port.newCells();
                    nome.Port.Cells lext = nome.Port.newCells();
                    int at = nome.Port.cellsLen(runs);
                    for (int i = 0; i < count; i++) {
                        // AND WHERE ON ITS LINE IT STARTS, `text-align` (D866).
                        // BESIDE A FLOAT (S4), in the line's own band.
                        int lx = x0 + bandStart[i]
                            + nome.Para.paLineOffset(cps, out, i, ta[0], ta[1], bandAvail[i], indent);
                        // EACH LINE'S OWN TOP AND BASELINE (D896).
                        int ly = y0 + nome.Para.paLineTopOf(out, owner, lmetrics, b, lbs, i)
                            // AND THE TEXT BOX'S OWN BASELINE ON IT (D900).
                            + nome.Para.paBoxBaselineOf(out, owner, lmetrics, b, i, tb, lbs)
                            + cum[i];
                        int stretch = nome.Para.paLineStretch(cps, out, i, ta[0], bandAvail[i], indent);
                        int ng = nome.Para.paRunOfV(cps, buf, out, owner, tb, i, lx, ly, stretch,
                            vis[i], run);
                        // AND WHERE A LINK'S TEXT IS (D956); the Go host has the
                        // rest. ONE RECTANGLE A VISUAL PIECE (bidi S5), not one
                        // across whatever a reorder put between two of its own.
                        int link = linkOf(tel, el);
                        if (link >= 0) {
                            int np = nome.Para.paRunPiecesV(cps, buf, out, owner, tb, i, lx,
                                stretch, vis[i], lext);
                            int asc = nome.Para.paMetricAt(lmetrics, tb, 0);
                            int desc = nome.Para.paMetricAt(lmetrics, tb, 1);
                            for (int pi = 0; pi < np; pi++) {
                                int lo = nome.Port.cellsAt(lext, pi * 2),
                                    hi = nome.Port.cellsAt(lext, pi * 2 + 1);
                                for (int v : new int[] {link, b, lo, ly - asc, hi - lo, asc + desc}) {
                                    nome.Port.cellsPush(linkRows, v);
                                }
                            }
                        }
                        // AND A DECORATION'S STROKE, the same reason.
                        if (!decs.isEmpty()) {
                            int np = nome.Para.paRunPiecesV(cps, buf, out, owner, tb, i, lx,
                                stretch, vis[i], ext);
                            for (int pi = 0; pi < np; pi++) {
                                int lo = nome.Port.cellsAt(ext, pi * 2),
                                    hi = nome.Port.cellsAt(ext, pi * 2 + 1);
                                for (int[] dec : decs) {
                                    pushStrokes(strokes, dec, dface, dupem, tsize, lo, hi, ly);
                                }
                            }
                        }
                        // THE HYPHEN IS THE LAST CHARACTER'S BOX'S (D894).
                        if (i < nome.Port.cellsLen(hflags) && nome.Port.cellsAt(hflags, i) == 1
                                && hglyph >= 0) {
                            int end = nome.Lines.lnLineEnd(out, i);
                            if (end > 0 && nome.Port.cellsAt(owner, end - 1) == tb) {
                                // IN THE FACE IT WAS FOUND IN (D914).
                                nome.Port.cellsPush(run, hglyph + (pface + 1) * nome.Shape.shFaceUnit());
                                nome.Port.cellsPush(run, lx + nome.Lines.lnLineWidth(out, i) - hyw);
                                nome.Port.cellsPush(run, ly);
                                ng++;
                            }
                        }
                        nome.Port.cellsPush(runs, ng);
                        for (int c = 0; c < nome.Port.cellsLen(run); c++) {
                            nome.Port.cellsPush(runs, nome.Port.cellsAt(run, c));
                        }
                    }
                    int row = tb * nome.Dlbuild.txStride();
                    nome.Port.cellsSet(texts, row, at);
                    nome.Port.cellsSet(texts, row + 1, count);
                    // AND ITS OWN FACE (D898), the `/Fn` its glyphs are drawn in.
                    nome.Port.cellsSet(texts, row + 2, boxFace.getOrDefault(tb, 0));
                    nome.Port.cellsSet(texts, row + 3, tsize);
                    nome.Port.cellsSet(texts, row + 4, nome.Displaylist.dlSrgb());
                    nome.Port.cellsSet(texts, row + 5, (int) tcolour);
                    nome.Port.cellsSet(texts, row + 6, b);
                    // AND ITS STROKES AFTER ITS RUNS (D904).
                    nome.Port.cellsSet(texts, row + 7, -1);
                    nome.Port.cellsSet(texts, row + 8, 0);
                    int sk = nome.Port.cellsLen(strokes);
                    if (sk > 0) {
                        nome.Port.cellsSet(texts, row + 7, nome.Port.cellsLen(runs));
                        nome.Port.cellsSet(texts, row + 8, sk / nome.Dlbuild.dkStride());
                        nome.Port.cellsSet(texts, row + 9, 0);
                        for (int c = 0; c < sk; c++) {
                            nome.Port.cellsPush(runs, nome.Port.cellsAt(strokes, c));
                        }
                    }
                }
            }
            measured++;
        }
        return measured;
    }

    /** The distance between tab stops (D905); see the Go host's `tabWidth`. */
    private int tabWidth(int el, int space) {
        String v = value(el, "tab-size").trim();
        int per = space + lengthIn(el, "letter-spacing", value(el, "letter-spacing"))
            + lengthIn(el, "word-spacing", value(el, "word-spacing"));
        try {
            double n = Double.parseDouble(v);
            return (int) Math.floor(n * per + 0.5);
        } catch (NumberFormatException ex) {
            return lengthIn(el, "tab-size", v);
        }
    }

    /** The three `text-decoration-line` values that draw, as bits (D904). */
    private static final int DECO_UNDER = 1, DECO_OVER = 2, DECO_THROUGH = 4;

    /**
     * Every decorating box a text node is inside, innermost first, as
     * {lines, colour, thickness or -1, double} (D904, D917); see the Go host's
     * `decorationsOf`.
     */
    private java.util.List<int[]> decorationsOf(int text) {
        java.util.List<int[]> out = new java.util.ArrayList<>();
        for (int el = nome.Dom.nodeAt(nodes, text, nome.Dom.nfParent()); el >= 0;
             el = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent())) {
            if (nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) continue;
            int lines = 0;
            String lv = value(el, "text-decoration-line").trim();
            if (!lv.isEmpty()) {
                for (String w : lv.split("\\s+")) {
                    if (w.equals("underline")) lines |= DECO_UNDER;
                    if (w.equals("overline")) lines |= DECO_OVER;
                    if (w.equals("line-through")) lines |= DECO_THROUGH;
                }
            }
            if (lines == 0) continue;
            int colour = 0;
            long c = colourOf(el, "text-decoration-color");
            if (c == NO_COLOUR) c = colourOf(el, "color");
            if (c != NO_COLOUR) colour = (int) c;
            int thick = -1;
            String t = value(el, "text-decoration-thickness").trim();
            if (!t.isEmpty() && !t.equals("auto") && !t.equals("from-font")) {
                int v = lengthIn(el, "text-decoration-thickness", t);
                if (v > 0) thick = v;
            }
            // AND THE STYLE (D933); see the Go host.
            String st = value(el, "text-decoration-style").trim();
            int dbl = st.equals("double") ? 1 : 0;
            int style = 0;
            if (st.equals("dotted")) style = nome.Dlbuild.dkDotted();
            if (st.equals("dashed")) style = nome.Dlbuild.dkDashed();
            if (st.equals("wavy")) style = nome.Dlbuild.dkWavy();
            out.add(new int[] {lines, colour, thick, dbl, style});
        }
        return out;
    }

    /** One decorator's strokes on one line (D904, D917); see the Go host's `pushStrokes`. */
    private static void pushStrokes(nome.Port.Cells strokes, int[] dec, byte[] face, int upem,
                                    int size, int lo, int hi, int y) {
        if (upem <= 0 || hi <= lo) return;
        int th = dec[2];
        if (th <= 0) th = nome.Lu.luScale(nome.Metrics.underlineThickness(face), size, upem);
        if (th <= 0) th = size / 16;
        if (th <= 0) th = 1;
        int xh = size / 2;
        int x = nome.Metrics.xHeight(face);
        if (x > 0) xh = nome.Lu.luScale(x, size, upem);
        boolean dbl = dec[3] == 1;
        if ((dec[0] & DECO_UNDER) != 0) {
            int top = y + nome.Lu.luScale(-nome.Metrics.underlinePosition(face), size, upem);
            pushStroke(strokes, nome.Dlbuild.dkBeneath(), lo, hi, th, top, dec[1], dec[4]);
            if (dbl) pushStroke(strokes, nome.Dlbuild.dkBeneath(), lo, hi, th, top + 2 * th, dec[1], dec[4]);
        }
        if ((dec[0] & DECO_OVER) != 0) {
            int top = y - nome.Lu.luScale(nome.Metrics.hheaAscender(face), size, upem);
            pushStroke(strokes, nome.Dlbuild.dkBeneath(), lo, hi, th, top, dec[1], dec[4]);
            if (dbl) pushStroke(strokes, nome.Dlbuild.dkBeneath(), lo, hi, th, top - 2 * th, dec[1], dec[4]);
        }
        if ((dec[0] & DECO_THROUGH) != 0) {
            // THE FONT'S OWN STRIKEOUT (D933), where it has one.
            int sth = th;
            int top = y - xh / 2 - th / 2;
            int sp = nome.Metrics.strikeoutPosition(face);
            if (sp > 0) {
                if (dec[2] <= 0) {
                    int sz = nome.Lu.luScale(nome.Metrics.strikeoutSize(face), size, upem);
                    if (sz > 0) sth = sz;
                }
                top = y - nome.Lu.luScale(sp, size, upem);
            }
            if (dbl) {
                pushStroke(strokes, nome.Dlbuild.dkThrough(), lo, hi, sth, top - sth, dec[1], dec[4]);
                pushStroke(strokes, nome.Dlbuild.dkThrough(), lo, hi, sth, top + sth, dec[1], dec[4]);
            } else {
                pushStroke(strokes, nome.Dlbuild.dkThrough(), lo, hi, sth, top, dec[1], dec[4]);
            }
        }
    }

    private static void pushStroke(nome.Port.Cells strokes, int kind, int lo, int hi, int th,
                                   int top, int colour, int style) {
        for (int v : new int[] {kind, lo, top, hi - lo, th, colour, style}) nome.Port.cellsPush(strokes, v);
    }

    /**
     * The one text box among a box's descendants, or -1 for none or more than one.
     *
     * A DESCENDANT AND NOT A CHILD, because an inline box is transparent to a
     * line. AND MORE THAN ONE IS -1 RATHER THAN THE FIRST: the runs cover the
     * whole paragraph, so filing them under one of several text boxes would draw
     * the paragraph once per box.
     */
    private int firstTextBox(int box) {
        // `pa-first-text` (D861): the paragraph's runs go under its FIRST text
        // box, so a paragraph of several draws once rather than not at all.
        return nome.Para.paFirstText(boxes, boxKids, nodes, box);
    }

    // `Round`'s out-of-flow rows (P3.16), one per fixed and per absolute box, and
    // `posn`; the Go host's `positionedRows` has the rest.
    // One inset as `Round` wants it: `poAuto` for `auto` and for a percentage.
    private int inset(int el, String prop) {
        String v = value(el, prop).trim();
        if (v.isEmpty() || v.equals("auto") || v.contains("%")) {
            return nome.Positioned.poAuto();
        }
        return lengthIn(el, prop, v);
    }

    void positionedRows(nome.Port.Cells fixed, nome.Port.Cells abs,
                        nome.Port.Cells posn, nome.Port.Cells rel,
                        nome.Port.Cells relpct) {
        int n = nome.Boxtree.bxCount(boxes);
        nome.Port.cellsDrop(fixed, 0);
        nome.Port.cellsDrop(abs, 0);
        nome.Port.cellsDrop(posn, 0);
        nome.Port.cellsDrop(rel, 0);
        nome.Port.cellsDrop(relpct, 0);
        for (int b = 0; b < n; b++) {
            int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
            String pos = el >= 0 ? value(el, "position").trim() : "";
            boolean positioned = pos.equals("relative") || pos.equals("absolute")
                || pos.equals("fixed") || pos.equals("sticky");
            nome.Port.cellsPush(posn, positioned ? 1 : 0);
            // AND THE §9.4.3 SHIFT (D940); the Go host's comment has the rest.
            int dx = 0, dy = 0, stops = 0;
            if (pos.equals("relative")) {
                int flip = (dirOfEl.containsKey(el) ? dirOfEl.get(el) : 0) == nome.Wm.wmRtl() ? 1 : 0;
                dx = nome.Round.rdRelOffset(inset(el, "left"), inset(el, "right"), flip);
                dy = nome.Round.rdRelOffset(inset(el, "top"), inset(el, "bottom"), 0);
                // AND THE PERCENTAGES (D966); the Go host's comment has the rest.
                nome.Port.cellsPush(relpct, flip);
                for (String side : new String[] {"left", "right", "top", "bottom"}) {
                    nome.Port.cellsPush(relpct, inset(el, side));
                }
                for (String side : new String[] {"left", "right", "top", "bottom"}) {
                    String v = value(el, side).trim();
                    nome.Port.cellsPush(relpct, v.contains("%")
                        ? nome.Sizing.szPctOf(v.getBytes(java.nio.charset.StandardCharsets.UTF_8))
                        : nome.Sizing.szAuto());
                }
            } else {
                nome.Port.cellsPush(relpct, 0);
                for (int k = 0; k < 4; k++) {
                    nome.Port.cellsPush(relpct, nome.Positioned.poAuto());
                }
                for (int k = 0; k < 4; k++) {
                    nome.Port.cellsPush(relpct, nome.Sizing.szAuto());
                }
            }
            if (pos.equals("fixed")) {
                stops = 1;
            }
            nome.Port.cellsPush(rel, dx);
            nome.Port.cellsPush(rel, dy);
            nome.Port.cellsPush(rel, stops);
            if (!pos.equals("absolute") && !pos.equals("fixed")) {
                continue;
            }
            nome.Port.Cells into = pos.equals("absolute") ? abs : fixed;
            int mode = wmOfEl.containsKey(el) ? wmOfEl.get(el) : 0;
            // PHYSICAL, NOT THE BOX'S OWN DIRECTION (found at D1009):
            // `left`/`right`/`top`/`bottom` are physical CSS properties, and
            // `rd-fx-one`'s ladder expects these four cells physical always
            // -- only the over-constrained/auto resolution is direction-
            // aware, and that reads the CONTAINING BLOCK's direction
            // (`rd-fx-dir`, D997), not this box's own. `wmLtr()` here picks
            // the direction-invariant column of the physical table; the
            // block-start/-end pair never varies by direction in that
            // table, so this is a no-op for them.
            nome.Port.cellsPush(into, b);
            java.util.List<String> props = new java.util.ArrayList<>();
            for (int term : new int[] {nome.Wm.lgInlineStart(), nome.Wm.lgInlineEnd(),
                    nome.Wm.lgBlockStart(), nome.Wm.lgBlockEnd()}) {
                String prop = sideName(nome.Wm.wmPhysical(term, mode, nome.Wm.wmLtr()));
                props.add(prop);
                nome.Port.cellsPush(into, inset(el, prop));
            }
            nome.Port.cellsPush(into, 0);
            nome.Port.cellsPush(into, 0);
            // AND EACH INSET'S PERCENTAGE (D943).
            for (String prop : props) {
                nome.Port.cellsPush(into, nome.Sizing.szPctOf(
                    value(el, prop).trim().getBytes(java.nio.charset.StandardCharsets.UTF_8)));
            }
            // AND `rd-fx-dir` (P3.16 RTL): a default `rdStatics` overwrites
            // from the box's own parent once there is a fragment to read.
            nome.Port.cellsPush(into, nome.Wm.wmLtr());
        }
    }

    // Where a `#name` link lands (D957); the Go host's `placementOfID`.
    int placementOfId(nome.Port.Cells placed, String name) {
        if (name.isEmpty()) {
            return -1;
        }
        int n = nome.Boxtree.bxCount(boxes);
        int target = -1;
        for (int b = 0; b < n && target < 0; b++) {
            int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
            if (el >= 0 && nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) == nome.Dom.nkElement()
                    && attr(el, "id").equals(name)) {
                target = el;
            }
        }
        for (int el = target; el >= 0; el = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent())) {
            for (int b = 0; b < n; b++) {
                if (nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl()) == el) {
                    int q = nome.Round.rdFirstPlacement(placed, b);
                    if (q >= 0) {
                        return q;
                    }
                }
            }
        }
        return -1;
    }

    // The `<a href>` a text node is inside (D956); the Go host's `linkOf`.
    private int linkOf(int tel, int stop) {
        for (int el = nome.Dom.nodeAt(nodes, tel, nome.Dom.nfParent()); el >= 0;
                el = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent())) {
            if (nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) {
                return -1;
            }
            String href = attr(el, "href").trim();
            if (tagName(el).equals("a") && !(href.isEmpty())) {
                return el;
            }
            if (el == stop) {
                return -1;
            }
        }
        return -1;
    }

    // One `grid-*-start`/`-end` value as `tgLine` reads it (D951).
    private int gridLine(int el, String prop) {
        String v = value(el, prop).trim();
        if (v.isEmpty()) {
            return 0;
        }
        byte[] b = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        return nome.Gridtemplate.tgLine(b, toks, 0, nome.Port.cellsLen(toks) / 3,
            gridNames, gridText, prop.endsWith("-end") ? 1 : 0);
    }

    // The document's line-name arenas (D991); the Go host's `gridIdents`.
    private final nome.Port.Cells gridNames = nome.Port.newCells();
    private final nome.Port.Cells gridText = nome.Port.newCells();

    // Every grid container's column tracks (D951); the Go host's `gridColumns`.
    nome.Port.Cells gridColumns() {
        nome.Port.Cells outc = nome.Port.newCells();
        int n = nome.Boxtree.bxCount(boxes);
        for (int b = 0; b < n; b++) {
            if (nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfInner()) != nome.Display.itGrid()) {
                continue;
            }
            int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
            if (el < 0) {
                continue;
            }
            // THE ROWS TOO (D973), under the key `-1 - b`; the Go host's
            // comment has the rest.
            for (int which = 0; which < 4; which++) {
            String prop = which == 0 ? "grid-template-columns" : which == 1 ? "grid-template-rows"
                : which == 2 ? "grid-auto-rows" : "grid-auto-columns";
            int key = which == 0 ? b : which == 1 ? -1 - b : which == 2 ? -1000000 - b : -2000000 - b;
            String v = value(el, prop).trim();
            if (v.isEmpty() || v.equals("none")) {
                continue;
            }
            byte[] bs = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, bs);
            nome.Port.Cells ctx = nome.Port.newCells();
            nome.Cssvalues.ctxFill(ctx, fontSizeOf(writerOf(el, prop)),
                cfg.rootFontSize, 0, 0, 0, 0, cfg.viewportWidth, cfg.viewportHeight, 0);
            nome.Gridtemplate.tgEmit(bs, toks, 0, nome.Port.cellsLen(toks) / 3, ctx, key,
                gridNames, gridText, outc, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells());
            }
            // AND `grid-template-areas` (D992); the Go host's comment.
            String av = value(el, "grid-template-areas").trim();
            if (!av.isEmpty() && !av.equals("none")) {
                byte[] abs = av.getBytes(java.nio.charset.StandardCharsets.UTF_8);
                nome.Port.Cells atoks = nome.Port.newCells();
                nome.Csstokens.cssTokenize(atoks, abs);
                nome.Gridtemplate.tgAreas(abs, atoks, 0, nome.Port.cellsLen(atoks) / 3, b,
                    gridNames, gridText, outc, nome.Port.newCells(), nome.Port.newCells());
            }
        }
        return outc;
    }

    // One box's flex cells (D946); the Go host's `flexCells` has the rest.
    private int flexNum(int el, String prop, int def) {
        String v = value(el, prop).trim();
        if (v.isEmpty()) {
            return def;
        }
        byte[] b = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        return nome.Cssvalues.numberValue(b, 0, b.length) / 1000;
    }

    private void flexCells(int el, int row, nome.Port.Cells model) {
        int basis = nome.Sizing.szAuto();
        String v = value(el, "flex-basis").trim();
        if (v.isEmpty() || v.equals("auto") || v.equals("content")) {
        } else if (v.contains("%")) {
            // A PERCENTAGE IS THE CONTAINER'S (D962), so layout resolves it.
            nome.Blocklayout.bmSetBasisPct(model, row,
                nome.Sizing.szPctOf(v.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        } else {
            basis = lengthIn(el, "flex-basis", v);
        }
        String align = value(el, "align-self").trim();
        if (align.isEmpty() || align.equals("auto")) {
            align = "stretch";
            int p = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
            if (p >= 0 && nome.Dom.nodeAt(nodes, p, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                align = value(p, "align-items").trim();
            }
        }
        int a = nome.Flexcross.caStretch();
        if (align.equals("flex-start") || align.equals("start") || align.equals("self-start")) {
            a = nome.Flexcross.caFlexStart();
        } else if (align.equals("flex-end") || align.equals("end") || align.equals("self-end")) {
            a = nome.Flexcross.caFlexEnd();
        } else if (align.equals("center")) {
            a = nome.Flexcross.caCenter();
        } else if (align.equals("baseline") || align.equals("first baseline") || align.equals("last baseline")) {
            a = nome.Flexcross.caBaseline();
        }
        nome.Blocklayout.bmSetFlexItem(model, row, flexNum(el, "flex-grow", 0),
            flexNum(el, "flex-shrink", 1000), basis, a);
        String fd = value(el, "flex-direction").trim();
        int dir = 0;
        if (fd.equals("row-reverse")) {
            dir = 1;
        } else if (fd.equals("column")) {
            dir = 2;
        } else if (fd.equals("column-reverse")) {
            dir = 3;
        }
        String jc = value(el, "justify-content").trim();
        int justify = nome.Flexmain.mnFlexStart();
        if (jc.equals("flex-end") || jc.equals("end") || jc.equals("right")) {
            justify = nome.Flexmain.mnFlexEnd();
        } else if (jc.equals("center")) {
            justify = nome.Flexmain.mnCenter();
        } else if (jc.equals("space-between")) {
            justify = nome.Flexmain.mnSpaceBetween();
        } else if (jc.equals("space-around")) {
            justify = nome.Flexmain.mnSpaceAround();
        } else if (jc.equals("space-evenly")) {
            justify = nome.Flexmain.mnSpaceEvenly();
        }
        // THE MAIN AXIS'S GAP (D948); the Go host's comment has the rest.
        String gapProp = dir >= 2 ? "row-gap" : "column-gap";
        int gap = 0;
        String g = value(el, gapProp).trim();
        if (!(g.isEmpty()) && !(g.equals("normal")) && !(g.contains("%"))) {
            gap = lengthIn(el, gapProp, g);
        }
        nome.Blocklayout.bmSetFlexBox(model, row, dir, justify, gap);
        // AND `flex-wrap` (D949); the Go host's comment has the rest.
        String fw = value(el, "flex-wrap").trim();
        int wrap = fw.equals("wrap") ? 1 : (fw.equals("wrap-reverse") ? 2 : 0);
        String crossProp = dir >= 2 ? "column-gap" : "row-gap";
        int cgap = 0;
        String cg = value(el, crossProp).trim();
        if (!(cg.isEmpty()) && !(cg.equals("normal")) && !(cg.contains("%"))) {
            cgap = lengthIn(el, crossProp, cg);
        }
        nome.Blocklayout.bmSetFlexWrap(model, row, wrap, cgap);
        // AND `align-content` (D960); the Go host's comment has the rest.
        int ac;
        switch (value(el, "align-content").trim()) {
            case "flex-start": case "start": ac = nome.Flexcross.caFlexStart(); break;
            case "flex-end": case "end": ac = nome.Flexcross.caFlexEnd(); break;
            case "center": ac = nome.Flexcross.caCenter(); break;
            case "space-between": ac = nome.Flexcross.caSpaceBetween(); break;
            case "space-around": ac = nome.Flexcross.caSpaceAround(); break;
            case "space-evenly": ac = nome.Flexcross.caSpaceEvenly(); break;
            default: ac = nome.Flexcross.caStretch();
        }
        nome.Blocklayout.bmSetAlignContent(model, row, ac);
    }

    // multicolCells writes one box's multicol cells (D1005, P4.8 S3) and
    // answers whether it is a multicol container; the Go host's
    // `multicolCells` has the rest.
    private boolean multicolCells(int el, int inner, int outer, int row, nome.Port.Cells model) {
        if (inner != nome.Display.itFlow() && inner != nome.Display.itFlowRoot()) {
            return false;
        }
        if (inner == nome.Display.itFlow() && outer == nome.Display.otInline()) {
            return false;
        }
        int width = nome.Multicol.muAuto();
        String v = value(el, "column-width").trim();
        if (!v.isEmpty() && !v.equals("auto") && !v.contains("%")) {
            int w = lengthIn(el, "column-width", v);
            if (w >= 0) {
                width = w;
            }
        }
        int count = nome.Multicol.muAuto();
        v = value(el, "column-count").trim();
        if (!v.isEmpty() && !v.equals("auto")) {
            try {
                int c = Integer.parseInt(v);
                if (c >= 1) {
                    count = c;
                }
            } catch (NumberFormatException ex) {
            }
        }
        if (nome.Multicol.muIsMulticol(width, count) == 0) {
            return false;
        }
        int gap = lengthIn(el, "column-gap", "1em");
        v = value(el, "column-gap").trim();
        if (!v.isEmpty() && !v.equals("normal")) {
            gap = 0;
            if (!v.contains("%")) {
                gap = lengthIn(el, "column-gap", v);
            }
        }
        int fill = nome.Pagecol.pcBalanceLast();
        switch (value(el, "column-fill").trim()) {
            case "auto": fill = nome.Pagecol.pcAuto(); break;
            case "balance-all": fill = nome.Pagecol.pcBalanceAll(); break;
        }
        nome.Blocklayout.bmSetMulticol(model, row, width, count, gap, fill);
        return true;
    }

    private static String sideName(int px) {
        if (px == nome.Wm.pxTop()) return "top";
        if (px == nome.Wm.pxRight()) return "right";
        if (px == nome.Wm.pxBottom()) return "bottom";
        return "left";
    }

    /**
     * One side of `margin`, `border` or `padding` in LayoutUnits. `border` is
     * `border-<side>-width`, the one whose longhand is not the property plus the
     * side -- reading `border-<side>` would read a shorthand that is not a length.
     */
    private int edgeLu(int el, String which, int term, int mode, int used) {
        String side = sideName(nome.Wm.wmPhysical(term, mode, used));
        if (which.equals("border")) {
            return borderWidth(el, side);
        }
        String prop = which + "-" + side;
        // AN `auto` MARGIN IS `sz-auto` AND NOT NOUGHT (D886).
        if (which.equals("margin") && value(el, prop).trim().equals("auto")) {
            return nome.Sizing.szAuto();
        }
        // A PERCENTAGE IS LAYOUT'S, and a `calc()` holding one is its length
        // here (D907); the Go host has the rest.
        String ev = value(el, prop);
        if (ev.contains("%")) {
            int[] split = lengthSplit(el, prop, ev);
            return split == null ? 0 : split[1];
        }
        return lengthIn(el, prop, ev);
    }

    /** A property's percentage and what a `calc()` adds to it (D907); see the Go host's `pctOrSplit`. */
    private int[] pctOrSplit(int el, String prop) {
        String v = value(el, prop).trim();
        int p = nome.Sizing.szPctOf(v.getBytes(java.nio.charset.StandardCharsets.UTF_8));
        if (p != nome.Sizing.szAuto()) return new int[] {p, 0};
        if (!v.contains("%")) return null;
        return lengthSplit(el, prop, v);
    }

    /**
     * `width` or `height` in LayoutUnits, or `sz-auto`. AND A PERCENTAGE IS
     * `sz-auto` HERE: it resolves against the containing block's size, which is
     * layout's to know, so the caller hands it to `bm-set-pct` (D877).
     */
    private int sizeLu(int el, String prop) {
        String v = value(el, prop).trim();
        // ANY PERCENTAGE, bare or inside a `calc()` (D906).
        if (v.isEmpty() || v.equals("auto") || v.contains("%")) {
            return nome.Sizing.szAuto();
        }
        return lengthIn(el, prop, v);
    }

    private int lengthLu(String text) {
        return lengthWith(lengthContext(), text);
    }

    /** `lengthLu` in a context the caller built (D902). */
    private int lengthWith(nome.Port.Cells ctx, String text) {
        String t = text.trim();
        if (t.isEmpty()) {
            return 0;
        }
        byte[] b = t.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        nome.Port.Cells prog = nome.Port.newCells();
        nome.Port.Cells ops = nome.Port.newCells();
        nome.Port.Cells stack = nome.Port.newCells();
        if (nome.Cssvalues.absLength(prog, ops, stack, ctx, b, toks,
                0, nome.Port.cellsLen(toks)) != nome.Cssvalues.evLength()) {
            return 0;
        }
        return nome.Cssvalues.mathValue(stack);
    }

    /** The box arena, for `Engine.project` -- package-private on purpose. */
    nome.Port.Cells boxesArena() { return boxes; }

    /** `nome.blocklayout`'s `brk` arena, six cells a box (D887); see the Go host. */
    void breakValues(nome.Port.Cells out) {
        nome.Port.cellsDrop(out, 0);
        int n = nome.Boxtree.bxCount(boxes);
        // THE LEGACY `page-break-*` ARE EXPANDED INTO THESE (D937).
        String[] props = {"break-before", "break-after", "break-inside"};
        int[] parent = new int[Math.max(n, 0)];
        java.util.Arrays.fill(parent, -1);
        for (int p = 0; p < n; p++) {
            int pc = nome.Boxtree.bxAt(boxes, p, nome.Boxtree.bfCount());
            for (int k = 0; k < pc; k++) {
                int kid = nome.Boxtree.bxKid(boxes, boxKids, p, k);
                if (kid >= 0 && kid < n) {
                    parent[kid] = p;
                }
            }
        }
        for (int b = 0; b < n; b++) {
            int el = nome.Boxtree.bxAt(boxes, b, nome.Boxtree.bfEl());
            if (el < 0 || nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) {
                // BUT `orphans` AND `widows` ARE INHERITED (D1016): an
                // anonymous block's are its nearest styled ancestor's.
                int[] ow = {2, 2};
                if (el < 0) {
                    int a = b;
                    while (a >= 0 && nome.Boxtree.bxAt(boxes, a, nome.Boxtree.bfEl()) < 0) {
                        a = parent[a];
                    }
                    if (a >= 0) {
                        int ae = nome.Boxtree.bxAt(boxes, a, nome.Boxtree.bfEl());
                        if (nome.Dom.nodeAt(nodes, ae, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                            String[] ip = {"orphans", "widows"};
                            for (int i = 0; i < 2; i++) {
                                int k = 2;
                                try { k = Integer.parseInt(value(ae, ip[i]).trim()); } catch (NumberFormatException x) { k = 2; }
                                ow[i] = k < 1 ? 2 : k;
                            }
                        }
                    }
                }
                int[] row = {nome.Breaks.bkAuto(), nome.Breaks.bkAuto(), nome.Breaks.bkAuto(),
                    ow[0], ow[1], nome.Breaks.bkSlice()};
                for (int v : row) nome.Port.cellsPush(out, v);
                continue;
            }
            for (String p : props) {
                int v = nome.Breaks.bkValueOf(value(el, p).getBytes(
                    java.nio.charset.StandardCharsets.UTF_8));
                nome.Port.cellsPush(out, v);
            }
            for (String prop : new String[] {"orphans", "widows"}) {
                int k = 2;
                try { k = Integer.parseInt(value(el, prop).trim()); } catch (NumberFormatException x) { k = 2; }
                nome.Port.cellsPush(out, k < 1 ? 2 : k);
            }
            nome.Port.cellsPush(out, value(el, "box-decoration-break").trim().equals("clone")
                ? nome.Breaks.bkClone() : nome.Breaks.bkSlice());
        }
    }

    /** And the kid arena beside it. */
    nome.Port.Cells boxKidsArena() { return boxKids; }

    /**
     * `nome.paint`'s box arena from the box tree -- six cells a box, in tree
     * order. Answers how many boxes it wrote.
     *
     * THE INDEX IS THE BOX TREE'S, and that is why this is one method rather
     * than three: `paOrder` answers steps naming a PAINT-ARENA index, and
     * `dbPage` looks that index up in the placement record and in the colour
     * arena, both indexed by BOX. The three agree only because one row goes in
     * per box, in box order, and nothing here may skip one.
     *
     * AND THE PARENT IS DERIVED RATHER THAN READ, because the box tree carries
     * none: `bfFirst` and `bfCount` address a contiguous run of children, so one
     * walk over the runs finds every parent. The root's is -1.
     */
    private int[] boxParents(nome.Engine e) {
        int n = boxCount(e);
        int[] parent = new int[Math.max(n, 0)];
        java.util.Arrays.fill(parent, -1);
        for (int b = 0; b < n; b++) {
            int kids = boxAt(e, b, nome.Boxtree.bfCount());
            for (int k = 0; k < kids; k++) {
                int kid = boxKid(e, b, k);
                if (kid >= 0 && kid < n) {
                    parent[kid] = b;
                }
            }
        }
        return parent;
    }

    /**
     * The element of the nearest ancestor box that has one -- CSS 2.1
     * §9.2.1.1: an anonymous box (`bfEl` -1) is not itself styled, so every
     * INHERITED property it is asked for reads as the enclosing non-anonymous
     * box's computed value, which this walk finds. A box that already has an
     * element answers it unchanged.
     */
    private int ancestorEl(nome.Engine e, int[] parent, int b) {
        while (b >= 0) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el >= 0) {
                return el;
            }
            b = parent[b];
        }
        return -1;
    }

    public int paintBoxes(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        int[] parent = boxParents(e);
        nome.Port.cellsDrop(out, 0);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            int kind = nome.Paint.paBlock();
            // AN INLINE FLOAT PAINTS AS THE BLOCK §9.7 MAKES IT (P3.13 inline
            // floats S3): the box tree keeps it outer-inline only to anchor
            // it, and `paInline` would paint its background in its
            // paragraph's line boxes as well as at step 5, and its text in
            // its parent's lines.
            if (boxAt(e, b, nome.Boxtree.bfOuter()) == nome.Display.otInline()
                    && !floats(el)) {
                kind = nome.Paint.paInline();
            }
            // AND A REPLACED ELEMENT IS `paReplaced`, WHICH IS THE OTHER HALF OF
            // WHAT MAKES A CONTENT STEP EXIST: Appendix E's step 6 has two
            // branches and the kind chooses between them.
            if (el >= 0 && imageOf(el)[2] == 1) {
                kind = kind == nome.Paint.paInline()
                    ? nome.Paint.paInlineReplaced() : nome.Paint.paReplaced();
            }
            // AND A TEXT BOX IS `paText`, WHICH IS WHAT MAKES A CONTENT STEP
            // EXIST: Appendix E's step 6 emits `paContent` for each TEXT box in a
            // block's line boxes. `bfEl` holds the NODE for a text box.
            if (el >= 0 && nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind())
                    == nome.Dom.nkText()) {
                kind = nome.Paint.paText();
            }
            // AN ANONYMOUS BOX HAS NO STYLE TO ASK, so it is an in-flow block
            // that makes no stacking context -- which is what it IS rather than
            // a default: a box the document did not ask for was not positioned.
            int posed = 0, zauto = 1, z = 0, floats = 0;
            if (el >= 0) {
                String pos = value(el, "position").trim();
                if (pos.equals("relative") || pos.equals("absolute")
                        || pos.equals("fixed") || pos.equals("sticky")) {
                    posed = 1;
                }
                String f = value(el, "float").trim();
                if (f.equals("left") || f.equals("right")) {
                    floats = 1;
                }
                // `z-index: auto` IS THE INITIAL VALUE and an integer is the
                // only other thing it can be, so anything that does not parse
                // as one is `auto`.
                String zi = value(el, "z-index").trim();
                if (!zi.isEmpty() && !zi.equals("auto")) {
                    try {
                        z = Integer.parseInt(zi);
                        zauto = 0;
                    } catch (NumberFormatException ex) {
                        // `auto`, which is what it already is.
                    }
                }
                // AND `opacity` BELOW ONE MAKES A STACKING CONTEXT (D918).
                if (opacityOf(el) < 255) {
                    int bits = nome.Paint.paTrOpacity();
                    posed = nome.Paint.paAsPositioned(posed, bits);
                    z = nome.Paint.paAsZ(z, zauto, bits);
                    zauto = nome.Paint.paAsZAuto(zauto, bits);
                }
            }
            nome.Port.cellsPush(out, parent[b]);
            nome.Port.cellsPush(out, kind);
            nome.Port.cellsPush(out, posed);
            nome.Port.cellsPush(out, zauto);
            nome.Port.cellsPush(out, z);
            nome.Port.cellsPush(out, floats);
        }
        return n;
    }

    /**
     * `nome.dlbuild`'s colour arena -- two cells a box, the colour space and the
     * word -- from the cascade. Answers how many boxes it wrote.
     *
     * THE HOST READS THE DECLARATIONS AND kin DOES THE ARITHMETIC (D208): no kin
     * module can ask the cascade, so the producer takes an arena and this fills
     * it -- the same division the box model and the adjoining facts use.
     *
     * A BOX WITH NO BACKGROUND IS `bgNone` AND NOT A TRANSPARENT ONE. The
     * initial value of `background-color` IS `transparent`, so a cascade that
     * answered it is a box that declared nothing, and an alpha of nought becomes
     * `bgNone`: a fill nobody can see is a command nobody needs. AND A COLOUR
     * THAT IS NOT sRGB IS `bgNone` too, which is `ckSpace` doing its job --
     * `lab(50 -20 0)` has no r, g and b until P5.7's conversions land.
     */
    /** Whether an element's box paints nothing -- `visibility: hidden` or
     *  `collapse` (D889). Inherited, so a text node answers for its parent. */
    private boolean hidden(int el) {
        if (el < 0) return false;
        int at = el;
        if (nome.Dom.nodeAt(nodes, at, nome.Dom.nfKind()) == nome.Dom.nkText()) {
            at = nome.Dom.nodeAt(nodes, at, nome.Dom.nfParent());
            if (at < 0) return false;
        }
        String v = value(at, "visibility").trim();
        return v.equals("hidden") || v.equals("collapse");
    }

    public int backgrounds(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        nome.Port.cellsDrop(out, 0);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            int space = nome.Dlbuild.bgNone();
            int word = 0;
            if (el >= 0 && !hidden(el)) {
                long got = colourOf(el, "background-color");
                if (got != NO_COLOUR) {
                    space = nome.Displaylist.dlSrgb();
                    word = (int) got;
                }
            }
            nome.Port.cellsPush(out, space);
            nome.Port.cellsPush(out, word);
            // AND THE BOX'S `opacity` AS AN ALPHA (D918).
            nome.Port.cellsPush(out, el >= 0 ? opacityOf(el) : 255);
            // AND `background-clip` AND THE FOUR PADDINGS (D925); see the Go
            // host's `Backgrounds`.
            int clipBox = nome.Clip.cpBorder();
            int[] pads = new int[4];
            if (el >= 0 && !hidden(el)
                    && nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
                clipBox = boxCode(value(el, "background-clip"), nome.Clip.cpBorder());
                String[] sides = {"top", "right", "bottom", "left"};
                for (int i = 0; i < 4; i++) {
                    pads[i] = paddingOf(el, sides[i]);
                }
            }
            nome.Port.cellsPush(out, clipBox);
            for (int p : pads) {
                nome.Port.cellsPush(out, p);
            }
        }
        return n;
    }

    /** One `<visual-box>` keyword as `nome.clip`'s code (D925); see the Go host's `boxCode`. */
    static int boxCode(String text, int absent) {
        String[] parts = text.split(",", -1);
        switch (parts[parts.length - 1].trim()) {
            case "border-box": return nome.Clip.cpBorder();
            case "padding-box": return nome.Clip.cpPadding();
            case "content-box": return nome.Clip.cpContent();
            default: return absent;
        }
    }

    /** One side's padding, a percentage's length part only (D925); see the Go host's `paddingOf`. */
    private int paddingOf(int el, String side) {
        String prop = "padding-" + side;
        String v = value(el, prop);
        if (v.contains("%")) {
            int[] split = lengthSplit(el, prop, v);
            return split == null ? 0 : split[1];
        }
        return lengthIn(el, prop, v);
    }

    /** An element's `opacity` as an alpha from 0 to 255 (D918); see the Go host's `opacityOf`. */
    int opacityOf(int el) {
        if (el < 0 || nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) return 255;
        String v = value(el, "opacity").trim();
        double scale = 1.0;
        if (v.endsWith("%")) {
            v = v.substring(0, v.length() - 1).trim();
            scale = 0.01;
        }
        double f;
        try {
            f = Double.parseDouble(v) * scale;
        } catch (NumberFormatException ex) {
            return 255;
        }
        f = Math.max(0.0, Math.min(1.0, f));
        return (int) Math.floor(f * 255 + 0.5);
    }

    /**
     * `NO_COLOUR` is outside the range of a 32-bit word, which is how `colourOf`
     * says `none` without a second return value -- every `0xAARRGGBB` fits in an
     * int and this does not.
     */
    private static final long NO_COLOUR = 1L << 40;

    /**
     * `nome.dlbuild`'s image arena -- sixteen cells a box -- from the resolved
     * images and the cascade. Answers how many boxes it wrote.
     *
     * A REPLACED ELEMENT'S CONTENT AND NOT A BACKGROUND IMAGE: `paBgImage` is a
     * LATTICE, and whether a tape carries one command per tile or gains a tiling
     * command of its own is a decision nothing has forced yet.
     *
     * THE ID IS ONE PER ELEMENT WITH AN IMAGE, IN BOX ORDER, and two elements
     * given one file get two ids -- a stated boundary. A writer embeds one stream
     * per id, so folding them is worth doing, and `sameImage` is the question to
     * ask; the fold belongs with the writer, which has the stream table.
     */
    public int images(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        int next = 0;
        nome.Port.cellsDrop(out, 0);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            int[] nat = el >= 0 ? imageOf(el) : new int[] {0, 0, 0};
            // A HIDDEN IMAGE KEEPS ITS ID and draws nothing (D889).
            if (nat[2] != 0 && hidden(el)) {
                next++;
                nat = new int[] {0, 0, 0};
            }
            if (nat[2] == 0) {
                nome.Port.cellsPush(out, -1);
                for (int c = 1; c < nome.Dlbuild.imStride(); c++) {
                    nome.Port.cellsPush(out, 0);
                }
                continue;
            }
            int id = next;
            next++;
            // THE NATURAL SIZE IS IN CSS PIXELS AND THE ARENA IS IN LAYOUT UNITS.
            int nwLu = nome.Lu.luFromPx(nat[0]);
            int nhLu = nome.Lu.luFromPx(nat[1]);
            int fit = objectFit(value(el, "object-fit"));
            int[] hx = positionHalf(el, "object-position", 0);
            int[] hy = positionHalf(el, "object-position", 1);
            nome.Port.cellsPush(out, id);
            nome.Port.cellsPush(out, nwLu);
            nome.Port.cellsPush(out, nhLu);
            nome.Port.cellsPush(out, nwLu);
            nome.Port.cellsPush(out, nhLu);
            nome.Port.cellsPush(out, fit);
            nome.Port.cellsPush(out, hx[0]);
            nome.Port.cellsPush(out, hx[1]);
            nome.Port.cellsPush(out, hx[2]);
            nome.Port.cellsPush(out, hy[0]);
            nome.Port.cellsPush(out, hy[1]);
            nome.Port.cellsPush(out, hy[2]);
        }
        return n;
    }

    /**
     * Every element a box shows a picture for, in box order -- the order
     * `images` assigns ids in, so the nth entry is image id n. ONE LIST FOR BOTH
     * CALLERS: the display list names a picture by id and the file writes its
     * bytes by id.
     */
    java.util.List<Integer> imageElements(nome.Engine e) {
        int n = boxCount(e);
        java.util.List<Integer> out = new java.util.ArrayList<>();
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el >= 0 && imageOf(el)[2] == 1) {
                out.add(el);
            }
        }
        return out;
    }

    /** An element's replaced picture, or null. */
    nome.Image pictureOf(int el) {
        nome.Image im = images.get(el);
        return im == null || im.kind.isEmpty() ? null : im;
    }

    /** An element's first `background-image` picture, or null -- the key `imageIn`
     * reads. */
    /** One image layer of `background-image` (D930); see the Go host's `bgLayer`. */
    static final class BgLayer {
        final int layer;
        final nome.Image image;
        final int nw, nh;
        BgLayer(int layer, nome.Image image, int nw, int nh) {
            this.layer = layer; this.image = image; this.nw = nw; this.nh = nh;
        }
    }

    /** Every layer of `background-image` with a picture, top first (D930). */
    java.util.List<BgLayer> bgLayers(int el) {
        java.util.List<BgLayer> out = new java.util.ArrayList<>();
        int row = propRow("background-image");
        if (row == NO_ROW) {
            return out;
        }
        java.util.List<String> items = listItems(value(el, "background-image"));
        int m = 0;
        for (int k = 0; k < items.size(); k++) {
            String item = items.get(k);
            if (!item.contains("url(") && !item.contains("image-set(")) {
                continue;
            }
            int[] nat = imageIn(el, "background-image", m);
            nome.Image im = cssImages.get(key(el, row, m, 0));
            if (nat[2] != 0 && im != null) {
                out.add(new BgLayer(k, im, nat[0], nat[1]));
            }
            m++;
        }
        return out;
    }

    /** A comma-separated value's items at the TOP LEVEL (D930); see the Go host's `listItems`. */
    static java.util.List<String> listItems(String text) {
        java.util.List<String> out = new java.util.ArrayList<>();
        int depth = 0, start = 0;
        char quote = 0;
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (quote != 0) {
                if (c == quote) quote = 0;
            } else if (c == '"' || c == '\'') {
                quote = c;
            } else if (c == '(') {
                depth++;
            } else if (c == ')') {
                if (depth > 0) depth--;
            } else if (c == ',' && depth == 0) {
                out.add(text.substring(start, i).trim());
                start = i + 1;
            }
        }
        out.add(text.substring(start).trim());
        return out;
    }

    /** A list's item for layer `k`, a short list repeated (D930). */
    static String layerItem(java.util.List<String> items, int k) {
        return items.isEmpty() ? "" : items.get(k % items.size());
    }

    /** Every element a box paints a background image for, in box order -- the
     * order `lattices` assigns tile ids in. */
    java.util.List<Integer> bgImageElements(nome.Engine e) {
        int n = boxCount(e);
        java.util.List<Integer> out = new java.util.ArrayList<>();
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el >= 0 && !bgLayers(el).isEmpty()) {
                out.add(el);
            }
        }
        return out;
    }

    /** An element's image as a PNG's bytes, or null for one that is not one. */
    byte[] pngOf(int el) {
        nome.Image im = images.get(el);
        if (im == null || !"png".equals(im.kind)) {
            return null;
        }
        return im.bytes;
    }

    /** An element's image as a JPEG's bytes, or null for one that is not one. */
    byte[] jpegOf(int el) {
        nome.Image im = images.get(el);
        if (im == null || !"jpeg".equals(im.kind)) {
            return null;
        }
        return im.bytes;
    }

    /**
     * One `object-fit` keyword as `nome.objectfit`'s code. ANYTHING UNRECOGNISED
     * IS `fill`, the initial value.
     */
    private static int objectFit(String text) {
        switch (text.trim()) {
            case "contain": return nome.Objectfit.ofContain();
            case "cover": return nome.Objectfit.ofCover();
            case "none": return nome.Objectfit.ofNone();
            case "scale-down": return nome.Objectfit.ofScaleDown();
            default: return nome.Objectfit.ofFill();
        }
    }

    /**
     * One axis of an `object-position` as `bgOffset`'s triple: from the far edge,
     * a length, and a percentage in `bgWhole` units.
     *
     * `50% 50%` IS THE INITIAL VALUE, which is why an unreadable one is a HALF and
     * not a nought: a picture nobody positioned is centred. Only the two-value
     * form is read -- the three- and four-value forms are what the `far` cell
     * exists for and a stated gap.
     */
    private int[] positionHalf(int el, String property, int axis) {
        return positionAxes(el, property)[axis];
    }

    private static boolean posHoriz(String t) { return t.equals("left") || t.equals("right"); }
    private static boolean posVert(String t) { return t.equals("top") || t.equals("bottom"); }
    private static boolean posKw(String t) { return posHoriz(t) || posVert(t) || t.equals("center"); }

    private int[] posOff(int el, String property, String t) {
        if (t.endsWith("%")) {
            try { return new int[] {0, (int) (Double.parseDouble(t.substring(0, t.length() - 1)) * nome.Background.bgWhole() / 100)}; } catch (NumberFormatException ex) { return new int[] {0, 0}; }
        }
        return new int[] {lengthIn(el, property, t), 0};
    }

    private int[] posAxis(int el, String property, String k, String o) {
        int half = nome.Background.bgWhole() / 2;
        if (k.equals("center")) return new int[] {0, 0, half};
        if (posHoriz(k) || posVert(k)) {
            int far = k.equals("right") || k.equals("bottom") ? 1 : 0;
            if (o.isEmpty()) return new int[] {far, 0, 0};
            int[] lp = posOff(el, property, o);
            return new int[] {far, lp[0], lp[1]};
        }
        int[] lp = posOff(el, property, k);
        return new int[] {0, lp[0], lp[1]};
    }

    /** css-backgrounds-3 §2.6's `<bg-position>`, both axes (D928); see the Go host's `positionAxes`. */
    private int[][] positionAxes(int el, String property) {
        return positionAxesOf(el, property, layerItem(listItems(value(el, property)), 0));
    }

    /** `positionAxes` over one layer's item of the list (D930). */
    private int[][] positionAxesOf(int el, String property, String text) {
        int half = nome.Background.bgWhole() / 2;
        String[] parts = text.trim().isEmpty() ? new String[0] : text.trim().split("\\s+");
        int[][] centre = {{0, 0, half}, {0, 0, half}};
        if (parts.length == 0) return centre;
        if (parts.length == 1) {
            if (posVert(parts[0])) return new int[][] {{0, 0, half}, posAxis(el, property, parts[0], "")};
            return new int[][] {posAxis(el, property, parts[0], ""), {0, 0, half}};
        }
        if (parts.length == 2) {
            String a = parts[0], b = parts[1];
            if (posKw(a) && posKw(b) && (posVert(a) || posHoriz(b))) {
                String t = a; a = b; b = t;
            }
            return new int[][] {posAxis(el, property, a, ""), posAxis(el, property, b, "")};
        }
        // THREE OR FOUR: each keyword takes the offset after it, if one follows.
        String xk = "", xo = "", yk = "", yo = "";
        java.util.List<String> centres = new java.util.ArrayList<>();
        for (int i = 0; i < parts.length; i++) {
            String kk = parts[i], o = "";
            if (i + 1 < parts.length && !posKw(parts[i + 1])) {
                o = parts[i + 1];
                i++;
            }
            if (posHoriz(kk)) { xk = kk; xo = o; }
            else if (posVert(kk)) { yk = kk; yo = o; }
            else centres.add(kk);
        }
        for (String c : centres) {
            if (xk.isEmpty()) xk = c;
            else if (yk.isEmpty()) yk = c;
        }
        if (xk.isEmpty() || yk.isEmpty()) return centre;
        return new int[][] {posAxis(el, property, xk, xo), posAxis(el, property, yk, yo)};
    }

    /**
     * `nome.dlbuild`'s background-image arena -- eleven cells a box -- by calling
     * `bgLayer` once per box. Answers how many boxes it wrote.
     *
     * THE ARITHMETIC IS `bgLayer`'s AND THE CALL IS THIS ONE'S: it takes eighteen
     * numbers out of the cascade, so a producer that took all of them would be
     * asking the cascade through an arena.
     *
     * ONE LAYER AND NOT §2.1's LIST, which is a stated leaf.
     */
    public int lattices(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        int next = 0;
        nome.Port.cellsDrop(out, 0);
        // THE LAYERS UNDER EACH BOX'S TOP ONE (D930); see the Go host.
        java.util.List<int[]> under = new java.util.ArrayList<>();
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            java.util.List<BgLayer> layers = el >= 0 ? bgLayers(el)
                : new java.util.ArrayList<>();
            if (layers.isEmpty()) {
                nome.Port.cellsPush(out, -1);
                for (int c = 1; c < nome.Dlbuild.biStride(); c++) {
                    nome.Port.cellsPush(out, 0);
                }
                continue;
            }
            java.util.List<String> sizes = listItems(value(el, "background-size"));
            java.util.List<String> repeats = listItems(value(el, "background-repeat"));
            java.util.List<String> positions = listItems(value(el, "background-position"));
            java.util.List<String> origins = listItems(value(el, "background-origin"));
            java.util.List<String> clips = listItems(value(el, "background-clip"));
            for (int j = 0; j < layers.size(); j++) {
                BgLayer ly = layers.get(j);
                int id = next;
                next++;
                int k = ly.layer;
                int nwLu = nome.Lu.luFromPx(ly.nw);
                int nhLu = nome.Lu.luFromPx(ly.nh);
                int[] sx2 = bgSizeHalf(el, layerItem(sizes, k), 0);
                int[] sy2 = bgSizeHalf(el, layerItem(sizes, k), 1);
                String repeat = layerItem(repeats, k);
                int rx = bgRepeatHalf(repeat, 0);
                int ry = bgRepeatHalf(repeat, 1);
                int[][] pos = positionAxesOf(el, "background-position", layerItem(positions, k));
                int link = 0;
                if (j + 1 < layers.size()) {
                    link = n + under.size() + 1;
                    if (j > 0) link++;
                }
                int[] row = {id, nwLu, nhLu, nwLu, nhLu, sx2[0], sx2[1], sy2[0],
                    sy2[1], rx, ry, pos[0][0], pos[0][1], pos[0][2], pos[1][0],
                    pos[1][1], pos[1][2],
                    boxCode(layerItem(origins, k), nome.Clip.cpPadding()),
                    boxCode(layerItem(clips, k), nome.Clip.cpBorder()), link};
                if (j == 0) {
                    for (int v : row) nome.Port.cellsPush(out, v);
                } else {
                    under.add(row);
                }
            }
        }
        for (int[] row : under) {
            for (int v : row) nome.Port.cellsPush(out, v);
        }
        return n;
    }

    /**
     * One axis of `background-size` as `bgLayer`'s kind and value. `auto auto` is
     * the initial value, and `cover`/`contain` answer for BOTH axes.
     */
    private int[] bgSizeHalf(int el, String text, int axis) {
        String t = text.trim();
        if (t.equals("cover")) {
            return new int[] {nome.Background.bgCover(), 0};
        }
        if (t.equals("contain")) {
            return new int[] {nome.Background.bgContain(), 0};
        }
        String[] parts = t.isEmpty() ? new String[0] : t.split("\\s+");
        if (parts.length == 0) {
            return new int[] {nome.Background.bgAuto(), 0};
        }
        // ONE VALUE SIZES THE FIRST AXIS AND LEAVES THE SECOND `auto` (§2.9).
        if (parts.length == 1 && axis == 1) {
            return new int[] {nome.Background.bgAuto(), 0};
        }
        int at = parts.length == 1 ? 0 : axis;
        if (at >= parts.length) {
            return new int[] {nome.Background.bgAuto(), 0};
        }
        String p = parts[at];
        if (p.equals("auto")) {
            return new int[] {nome.Background.bgAuto(), 0};
        }
        if (p.endsWith("%")) {
            try {
                double v = Double.parseDouble(p.substring(0, p.length() - 1));
                return new int[] {nome.Background.bgPercent(),
                    (int) (v * nome.Background.bgWhole() / 100)};
            } catch (NumberFormatException ex) {
                return new int[] {nome.Background.bgAuto(), 0};
            }
        }
        return new int[] {nome.Background.bgLength(), lengthIn(el, "background-size", p)};
    }

    /**
     * One axis of `background-repeat`. `repeat` is the initial value, and
     * `repeat-x`/`repeat-y` are the two-value form written as one word.
     */
    private static int bgRepeatHalf(String text, int axis) {
        String t = text.trim();
        if (t.equals("repeat-x")) {
            return axis == 0 ? nome.Background.bgRepeat()
                             : nome.Background.bgNoRepeat();
        }
        if (t.equals("repeat-y")) {
            return axis == 0 ? nome.Background.bgNoRepeat()
                             : nome.Background.bgRepeat();
        }
        String[] parts = t.isEmpty() ? new String[0] : t.split("\\s+");
        if (parts.length == 0) {
            return nome.Background.bgRepeat();
        }
        int at = parts.length == 1 ? 0 : axis;
        if (at >= parts.length) {
            return nome.Background.bgRepeat();
        }
        switch (parts[at]) {
            case "no-repeat": return nome.Background.bgNoRepeat();
            case "space": return nome.Background.bgSpace();
            case "round": return nome.Background.bgRound();
            default: return nome.Background.bgRepeat();
        }
    }

    /**
     * `nome.dlbuild`'s border arena -- four sides a box and four cells a side,
     * the width, the style, the colour space and the word -- from the cascade.
     * Answers how many boxes it wrote.
     *
     * THE SIDES ARE PHYSICAL AND NOT LOGICAL, which is the opposite of what
     * `layoutFacts` asks for and is the one thing to get right here: block
     * layout wants `border-block-start`, because it ADDS an edge along an axis,
     * and a painter wants `border-top`, because `bdSide`'s trapezium is a shape
     * on the page whose corners are cut by the sides that touch them.
     *
     * AND A STYLE OF `none` OR `hidden` ZEROES THE WIDTH. css-backgrounds-3
     * §3.2 says the used width of such a side is nought, and that reaches beyond
     * the band itself: `bdSide` cuts the TOP band's ends by the left and right
     * widths, so a `none` side that kept its width would mitre the top against a
     * band that is not there.
     */
    /** `nome.dlbuild`'s radii arena (D924); see the Go host's `Radii`. */
    public int radii(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        String[] corners = new String[] {"top-left", "top-right", "bottom-right", "bottom-left"};
        nome.Port.cellsDrop(out, 0);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            for (String c : corners) {
                String prop = "border-" + c + "-radius";
                String[] vals = new String[0];
                if (el >= 0 && !hidden(el)) {
                    String t = value(el, prop).trim();
                    if (!t.isEmpty()) vals = t.split("\\s+");
                }
                if (vals.length == 1) vals = new String[] {vals[0], vals[0]};
                for (int k = 0; k < 2; k++) {
                    int kind = nome.Radius.rdLength();
                    int val = 0;
                    if (vals.length == 2) {
                        if (vals[k].endsWith("%")) {
                            try {
                                double f = Double.parseDouble(vals[k].substring(0, vals[k].length() - 1));
                                if (f > 0) {
                                    kind = nome.Radius.rdPercent();
                                    val = (int) Math.round(f * 100);
                                }
                            } catch (NumberFormatException ex) {
                                // not a percentage: no radius
                            }
                        } else {
                            int v = lengthIn(el, prop, vals[k]);
                            if (v > 0) val = v;
                        }
                    }
                    nome.Port.cellsPush(out, kind);
                    nome.Port.cellsPush(out, val);
                }
            }
        }
        return n;
    }

    public int borders(nome.Engine e, nome.Port.Cells out) {
        int n = boxCount(e);
        // AND A FIFTH SIDE, the COLUMN RULE (D1012).
        String[] sides = new String[] {"border-top", "border-right",
            "border-bottom", "border-left", "column-rule"};
        nome.Port.cellsDrop(out, 0);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            for (String side : sides) {
                int width = 0;
                int style = nome.Border.bdNone();
                int space = nome.Dlbuild.bgNone();
                int word = 0;
                if (el >= 0 && !hidden(el)) {
                    style = borderStyle(value(el, side + "-style"));
                    width = lineWidth(el, side);
                    long got = colourOf(el, side + "-color");
                    if (got != NO_COLOUR) {
                        space = nome.Displaylist.dlSrgb();
                        word = (int) got;
                    }
                }
                nome.Port.cellsPush(out, width);
                nome.Port.cellsPush(out, style);
                nome.Port.cellsPush(out, space);
                nome.Port.cellsPush(out, word);
            }
        }
        return n;
    }

    /**
     * One `border-*-style` keyword as `nome.border`'s code. ANYTHING
     * UNRECOGNISED IS `none`, which is the initial value and the safe direction:
     * a keyword this does not know must not paint.
     */
    /** The computed `border-<side>-width` (D920); see the Go host's `borderWidth`. */
    private int borderWidth(int el, String side) {
        return lineWidth(el, "border-" + side);
    }

    /** `<prefix>-width` against `<prefix>-style`, a side's or a column rule's (D1012). */
    private int lineWidth(int el, String prefix) {
        String prop = prefix + "-width";
        String v = value(el, prop).trim();
        if (v.equals("thin")) v = "1px";
        else if (v.equals("medium")) v = "3px";
        else if (v.equals("thick")) v = "5px";
        return nome.Border.bdComputedWidth(
            borderStyle(value(el, prefix + "-style")),
            lengthIn(el, prop, v));
    }

    private static int borderStyle(String text) {
        switch (text.trim()) {
            case "hidden": return nome.Border.bdHidden();
            case "dotted": return nome.Border.bdDotted();
            case "dashed": return nome.Border.bdDashed();
            case "solid": return nome.Border.bdSolid();
            case "double": return nome.Border.bdDouble();
            case "groove": return nome.Border.bdGroove();
            case "ridge": return nome.Border.bdRidge();
            case "inset": return nome.Border.bdInset();
            case "outset": return nome.Border.bdOutset();
            default: return nome.Border.bdNone();
        }
    }

    /**
     * One computed colour as `0xAARRGGBB`, or `NO_COLOUR`.
     *
     * `currentcolor` IS RESOLVED, and it has to be: it is the INITIAL value of
     * `border-*-color`, so a border that reported no colour for it would be a
     * border that almost never painted. The lookup is the element's own `color`,
     * ONCE -- a `color` that computed to `currentcolor` again would be a cascade
     * that had not resolved it.
     */
    private long colourOf(int el, String property) {
        if (!value(el, property).trim().isEmpty()
                && colourKind(el, property) == nome.Cssvalues.ckCurrent()) {
            return colourWord(el, "color");
        }
        return colourWord(el, property);
    }

    /** What `parseColor` makes of one property's value, and nothing more. */
    private int colourKind(int el, String property) {
        String t = value(el, property).trim();
        if (t.isEmpty()) {
            return nome.Cssvalues.ckNone();
        }
        byte[] b = t.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        return nome.Cssvalues.parseColor(nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), b, toks);
    }

    /** One property's value as a word, with no `currentcolor` step. */
    private long colourWord(int el, String property) {
        String t = value(el, property).trim();
        if (t.isEmpty()) {
            return NO_COLOUR;
        }
        byte[] b = t.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells prog = nome.Port.newCells();
        nome.Port.Cells ops = nome.Port.newCells();
        nome.Port.Cells stack = nome.Port.newCells();
        nome.Port.Cells ctx = nome.Port.newCells();
        if (nome.Cssvalues.parseColor(out, prog, ops, stack, ctx, b, toks)
                != nome.Cssvalues.ckRgba()) {
            return NO_COLOUR;
        }
        if (nome.Port.cellsLen(out) < 4) {
            return NO_COLOUR;
        }
        int r = nome.Port.cellsAt(out, 0);
        int g = nome.Port.cellsAt(out, 1);
        int bl = nome.Port.cellsAt(out, 2);
        // ALPHA ARRIVES AT `alphaOne` AND LEAVES AS A BYTE, which is a narrowing
        // that has to happen somewhere: the word is four bytes and the parser's
        // alpha is a fixed-point fraction, so the scale is named rather than
        // assumed equal.
        int a = nome.Port.cellsAt(out, 3) * 255 / nome.Cssvalues.alphaOne();
        if (a <= 0) {
            return NO_COLOUR;
        }
        if (a > 255) {
            a = 255;
        }
        return a << 24 | r << 16 | g << 8 | bl;
    }

    /** How many boxes the tree has. */
    public int boxCount(nome.Engine e) {
        boxTree(e);
        return nome.Boxtree.bxCount(boxes);
    }

    /** One field of one box -- `Boxtree.bf*` names them. */
    public int boxAt(nome.Engine e, int box, int field) {
        boxTree(e);
        return nome.Boxtree.bxAt(boxes, box, field);
    }

    /** The `i`th child of a box, by its position in that contiguous run. */
    public int boxKid(nome.Engine e, int box, int i) {
        boxTree(e);
        return nome.Port.cellsAt(boxKids,
            nome.Boxtree.bxAt(boxes, box, nome.Boxtree.bfFirst()) + i);
    }

    private int resolveObjects(nome.Resources res) {
        String base = baseURL();
        int got = 0;
        java.util.List<Integer> els = new java.util.ArrayList<>();
        java.util.List<String> urls = new java.util.ArrayList<>();
        for (int el : elements()) {
            if (!tagName(el).equals("object")) {
                continue;
            }
            String data = attr(el, "data");
            if (data.isEmpty()) {
                // AN `<object>` NAMING NOTHING REPRESENTS NOTHING, and that is
                // SETTLED rather than unanswered: there is no fetch to wait for.
                if (!objects.containsKey(el)) {
                    objects.put(el, Boolean.FALSE);
                }
                continue;
            }
            String[] pair = res.resolveAgainst(base, data);
            if (pair == null) {
                if (!objects.containsKey(el)) {
                    objects.put(el, Boolean.FALSE);
                }
                continue;
            }
            els.add(el);
            urls.add(pair[0]);
        }
        for (int i = 0; i < els.size(); i++) {
            int el = els.get(i);
            nome.Resources.Outcome out = res.get(urls.get(i));
            if (out.kind == nome.Resources.DEFERRED) {
                // NOT YET (SPEC 5.3 rule 8): nothing is recorded either way.
                deferredCount++;
                continue;
            }
            if (out.kind != nome.Resources.FOUND) {
                if (!objects.containsKey(el)) {
                    objects.put(el, Boolean.FALSE);
                }
                continue;
            }
            if (!Boolean.TRUE.equals(objects.get(el))) {
                objects.put(el, Boolean.TRUE);
                got++;
            }
        }
        return got;
    }

    private int resolveFonts(nome.Resources res) {
        int got = 0;
        for (nome.StyleSheet sh : sheets) {
            // AND AN UNFETCHED PLACEHOLDER IS SKIPPED, which is a FAST PATH and
            // not a rule: its arenas are empty, so the walk below finds no rules
            // and no `@font-face` in it either way. A mutation that drops this
            // line survives for exactly that reason, and the line stays because
            // the Go half's does -- there `Src` is nil rather than empty, and a
            // reader that walked it would be reading a sheet that was never
            // parsed.
            if (!sh.loaded || sh.src == null) {
                continue;
            }
            String base = innerBase(sh);
            int n = nome.Sheet.ruleCount(sh.rules);
            for (int r = 0; r < n; r++) {
                if (nome.Sheet.ruleAt(sh.rules, r, nome.Sheet.rfKind())
                        != nome.Sheet.rkAt()) {
                    continue;
                }
                int name = nome.Sheet.ruleAt(sh.rules, r, nome.Sheet.rfName());
                if (name < 0
                        || nome.Sheet.atIsFontFace(sh.src, sh.toks, name) != 1) {
                    continue;
                }
                nome.Face f = faceFrom(res, sh, r, base);
                if (f != null) {
                    faces.add(f);
                    got++;
                }
            }
        }
        return got;
    }

    /// One `@font-face` rule's face, or null -- the FIRST `src` entry this build
    /// can fetch and read, which is what the list is for.
    private nome.Face faceFrom(nome.Resources res, nome.StyleSheet sh, int r,
                               String base) {
        int sd = descriptorOf(sh, r, nome.Sheet.dsSrc());
        if (sd < 0) {
            return null;
        }
        String family = "";
        int fd = descriptorOf(sh, r, nome.Sheet.dsFamily());
        if (fd >= 0) {
            family = new String(declText(sheetIndexOf(sh), fd),
                                java.nio.charset.StandardCharsets.UTF_8);
        }
        StringBuilder descr = new StringBuilder(family);
        // AND `unicode-range` AS A FIFTH PART (D916).
        for (int which : new int[] {nome.Sheet.dsWeight(), nome.Sheet.dsStyle(),
                                    nome.Sheet.dsStretch(), nome.Sheet.dsUnicodeRange()}) {
            descr.append(';');
            int dd = descriptorOf(sh, r, which);
            if (dd >= 0) {
                descr.append(new String(declText(sheetIndexOf(sh), dd),
                                        java.nio.charset.StandardCharsets.UTF_8));
            }
        }
        nome.Port.Cells list = nome.Port.newCells();
        int count = nome.Fontface.ffSrc(list, sh.src, sh.toks,
            nome.Sheet.declAt(sh.decls, sd, nome.Sheet.dfValue()),
            nome.Sheet.declAt(sh.decls, sd, nome.Sheet.dfValueEnd()));
        for (int i = 0; i < count; i++) {
            if (nome.Fontface.srcAt(list, i, nome.Fontface.sfOk()) != 1) {
                continue;
            }
            // A `local()` IS NOT A FETCH AND IS NOT DONE, and skipping it is the
            // honest answer rather than the convenient one: it names a face the
            // SYSTEM has, and nome has no system font source yet (P2.23). A page
            // that writes `local(X), url(y)` gets `y`, which is the fallback it
            // wrote.
            if (nome.Fontface.srcAt(list, i, nome.Fontface.sfKind())
                    != nome.Fontface.skUrl()) {
                continue;
            }
            if (!decodes(nome.Fontface.srcAt(list, i,
                                             nome.Fontface.sfFormat()))) {
                continue;
            }
            int t = nome.Fontface.srcAt(list, i, nome.Fontface.sfAt());
            if (t < 0) {
                continue;
            }
            int at = nome.Fontface.textAt(sh.toks, t);
            int span = nome.Fontface.textSpan(sh.toks, t);
            if (span <= 0) {
                continue;
            }
            String[] pair = res.resolveAgainst(base, refText(sh.src, at, span));
            if (pair == null) {
                continue;
            }
            String u = pair[0];
            nome.Face hit = faceByURL.get(u);
            if (hit != null) {
                if (hit.kind.isEmpty()) {
                    continue;
                }
                // THE FAMILY IS THIS RULE'S AND THE FONT IS SHARED, which is
                // SPEC §5.3 rule 7 with one exception: two `@font-face` rules
                // may name one file under two families, so the bytes are shared
                // and the descriptor is not.
                nome.Face again = new nome.Face();
                again.family = family;
                again.sfnt = hit.sfnt;
                again.kind = hit.kind;
                again.unitsPerEm = hit.unitsPerEm;
                again.descr = descr.toString();
                return again;
            }
            nome.Resources.Outcome out = res.get(u);
            // NOT YET (SPEC 5.3 rule 8): nothing goes in faceByURL, so a later
            // round asks again.
            if (out.kind == nome.Resources.DEFERRED) {
                deferredCount++;
                continue;
            }
            if (out.kind != nome.Resources.FOUND) {
                continue;
            }
            nome.Face f = new nome.Face();
            f.family = family;
            f.descr = descr.toString();
            byte[][] sk = sfntOf(out.bytes);
            f.sfnt = sk[0];
            f.kind = new String(sk[1], java.nio.charset.StandardCharsets.UTF_8);
            if (!f.kind.isEmpty()) {
                f.unitsPerEm = nome.Metrics.unitsPerEm(f.sfnt);
            }
            faceByURL.put(u, f);
            if (f.kind.isEmpty()) {
                continue;
            }
            return f;
        }
        return null;
    }

    /// Which of a rule's declarations is one particular DESCRIPTOR, by name.
    private int descriptorOf(nome.StyleSheet sh, int rule, int which) {
        for (int d = nome.Sheet.ruleAt(sh.rules, rule,
                                       nome.Sheet.rfFirstDecl());
             d >= 0;
             d = nome.Sheet.declAt(sh.decls, d, nome.Sheet.dfNext())) {
            int t = nome.Sheet.declAt(sh.decls, d, nome.Sheet.dfName());
            if (t < 0) {
                continue;
            }
            int at = nome.Port.cellsAt(sh.toks, t + 1);
            int end = at + nome.Port.cellsAt(sh.toks, t + 2);
            if (nome.Sheet.spanWord(sh.src, at, end, nome.Sheet.dsSize(which),
                                    which) == 1) {
                return d;
            }
        }
        return -1;
    }

    /// Which index a sheet sits at, because `declText` takes one -- and a face's
    /// family descriptor is read through the same door every declaration is.
    private int sheetIndexOf(nome.StyleSheet sh) {
        for (int i = 0; i < sheets.size(); i++) {
            if (sheets.get(i) == sh) {
                return i;
            }
        }
        for (int i = 0; i < inline.size(); i++) {
            if (inline.get(i) == sh) {
                return sheets.size() + i;
            }
        }
        return -1;
    }

    /// Whether this build can turn a `format()` code into an sfnt.
    ///
    /// AND AN UNRECOGNISED FORMAT IS SKIPPED RATHER THAN TRIED, which is CSS
    /// Fonts' own rule: a `format()` naming something the engine does not know
    /// makes that source invalid. woff2, collection, embedded and svg land here.
    private static boolean decodes(int code) {
        return code == nome.Fontface.fmtNone()
            || code == nome.Fontface.fmtTruetype()
            || code == nome.Fontface.fmtOpentype()
            || code == nome.Fontface.fmtWoff();
    }

    /// The sfnt inside whatever container these bytes are, as `{sfnt, kind}` --
    /// and an empty kind for bytes that are not a font this build reads.
    ///
    /// AN sfnt IS ITS VERSION TAG: `\0\1\0\0` for TrueType outlines, `OTTO`
    /// for CFF ones, `true` for the old Apple spelling. Anything else is not
    /// one, which is the same answer `pngread` gives for bytes that are not a
    /// PNG.
    private static byte[][] sfntOf(byte[] b) {
        byte[] none = new byte[0];
        if (b.length >= 4 && b[0] == 'w' && b[1] == 'O' && b[2] == 'F'
                && b[3] == 'F') {
            nome.Port.Cells src = nome.Port.newCells();
            for (int i = 0; i < b.length; i++) {
                nome.Port.cellsPush(src, b[i] & 0xff);
            }
            nome.Port.Cells out = nome.Port.newCells();
            if (nome.Woff.woUnwrap(src, out, nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells()) != nome.Woff.woOk()) {
                return new byte[][] { none, none };
            }
            int n = nome.Port.cellsLen(out);
            byte[] sfnt = new byte[n];
            for (int i = 0; i < n; i++) {
                sfnt[i] = (byte) nome.Port.cellsAt(out, i);
            }
            return new byte[][] { sfnt, "woff".getBytes(
                java.nio.charset.StandardCharsets.UTF_8) };
        }
        if (b.length >= 4) {
            boolean tt = b[0] == 0 && b[1] == 1 && b[2] == 0 && b[3] == 0;
            boolean otto = b[0] == 'O' && b[1] == 'T' && b[2] == 'T'
                        && b[3] == 'O';
            boolean apple = b[0] == 't' && b[1] == 'r' && b[2] == 'u'
                         && b[3] == 'e';
            if (tt || otto || apple) {
                return new byte[][] { b, "sfnt".getBytes(
                    java.nio.charset.StandardCharsets.UTF_8) };
            }
        }
        return new byte[][] { none, none };
    }

    /// How many `@font-face` faces the resolve phase filled.
    public int faceCount() {
        return faces.size();
    }

    /// One of them, in the order the document declared them, as
    /// `{family, unitsPerEm, kind}`.
    public String[] faceAt(int i) {
        if (i < 0 || i >= faces.size()) {
            return new String[] {"", "0", ""};
        }
        nome.Face f = faces.get(i);
        return new String[] {f.family, Integer.toString(f.unitsPerEm), f.kind};
    }

    /// The sfnt of the ith face, which is what stage 2 shapes with.
    public byte[] faceBytes(int i) {
        if (i < 0 || i >= faces.size()) {
            return new byte[0];
        }
        return faces.get(i).sfnt;
    }

    // --- THE ELEMENT'S OWN IMAGE (P7.1 slice 3, third half) ----------------

    /// Every `<img>`'s picture, fetched -- HTML's `select an image source` for
    /// the reference and this phase for the bytes.
    /**
     * Fetches every `<img src>` and reads its header.
     *
     * THE FIRST CALLER OF THE `Task` PORT, and it is three steps because SPEC 6's
     * first rule demands it: a task is a pure function of IMMUTABLE INPUTS to owned
     * output. So the phase splits into what can be a task and what cannot.
     *
     * <ol>
     * <li>FETCH, SERIALLY. A resolver is the EMBEDDER'S code and nome does not know
     * whether it may be called from two threads -- the WASM and pod bindings'
     * resolvers read per-thread tables, and a C one takes a `void *user` nobody
     * promised was shared. So fetching stays on one thread. This is the honest
     * boundary: the parallelisable part of image resolution is the DECODE, not the
     * fetch.
     * <li>DECODE, THROUGH THE PORT. `decodeImage` is a pure function of bytes, which
     * is what rule 1 asks for and what makes it safe to hand to four memory models.
     * <li>PAIR EACH RESULT WITH ITS OWN SUBMISSION, which is rule 3 -- and the
     * pairing is the WHOLE of rule 3 here. I first wrote that the intern INDEX was
     * what made the order matter, because rule 7 hands the index out. A mutation said
     * otherwise: fetching in REVERSE mention order renumbers every image and changes
     * nothing, because the bundle's rows renumber again by first reference in element
     * order, on purpose. WHAT IS OBSERVABLE IS WHICH BYTES A DECODED HEADER BELONGS
     * TO.
     * </ol>
     *
     * AND THE ORDER OF EVERY ANSWER IS UNCHANGED FROM THE SERIAL VERSION, which is
     * the point: `bb repeat`'s fifth pass runs the corpus under both runners and
     * requires one hash.     *
     * AND IT STAYS A CALLER THOUGH THE BENCHMARK SAYS PARALLEL LOSES.
     * `bb bench-tasks` makes the parallel runner twice as slow over 4,096 images,
     * because `pr_find` reaches IHDR on the first chunk and the work per unit is
     * O(1) -- SPEC 6 has image decoding struck off its candidate list now. What this
     * caller is FOR is the gate: serial is the default, so `taskRun` here is a plain
     * map and costs nothing, and it is the only thing that makes `bb repeat`'s fifth
     * pass ask about real documents.
     */
    private int resolveImages(nome.Resources res) {
        String base = baseURL();
        // STEP 1a: which elements name what, in document order.
        java.util.List<int[]> plan = new java.util.ArrayList<>();
        java.util.List<String> urls = new java.util.ArrayList<>();
        for (int el : elements()) {
            if (!tagName(el).equals("img")) {
                continue;
            }
            String[] pick = pickSource(el);
            if (pick[0].isEmpty()) {
                continue;
            }
            // AN `<img src>` IS WRITTEN IN THE DOCUMENT, so it resolves against
            // the document's base and not against any stylesheet.
            String[] pair = res.resolveAgainst(base, pick[0]);
            if (pair == null) {
                continue;
            }
            plan.add(new int[] { el, Integer.parseInt(pick[1]) });
            urls.add(pair[0]);
        }
        // STEP 1b: FETCH, serially, the URLs not already interned -- in FIRST-MENTION
        // order, which is the order the serial version interned them in.
        java.util.List<String> fetched = new java.util.ArrayList<>();
        java.util.List<byte[]> bytes = new java.util.ArrayList<>();
        for (String u : urls) {
            // AND THE SAME URL TWICE IS FETCHED ONCE -- `fetched.contains`. A COST
            // GUARD AND NOT A CORRECTNESS ONE, and a mutation proved which: without
            // it the bytes are interned twice, the second `put` wins, and both
            // elements still share one image. What it costs is a second copy of a
            // possibly large image and a second decode task, which no gate sees.
            if (imgByURL.containsKey(u) || fetched.contains(u)) {
                continue;
            }
            nome.Resources.Outcome out = res.get(u);
            // NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
            // counted. Interning an absent image would be indistinguishable from an
            // image that was fetched and is not one, which is a real answer this
            // document does not have yet.
            if (out.kind == nome.Resources.DEFERRED) {
                deferredCount++;
                continue;
            }
            if (out.kind != nome.Resources.FOUND) {
                continue;
            }
            fetched.add(u);
            bytes.add(out.bytes);
        }
        // STEP 2: DECODE, through the port.
        java.util.List<Object> decoded =
            nome.Port.taskRun(bytes.size(), i -> decodeImage(bytes.get(i)));
        // STEP 3: INTERN IN SUBMISSION ORDER.
        for (int i = 0; i < fetched.size(); i++) {
            nome.Image im = (nome.Image) decoded.get(i);
            im.bytes = bytes.get(i);
            imgByURL.put(fetched.get(i), im);
        }
        int got = 0;
        for (int i = 0; i < plan.size(); i++) {
            nome.Image im = imgByURL.get(urls.get(i));
            if (im != null) {
                images.put(plan.get(i)[0], im);
                imgDensity.put(plan.get(i)[0], plan.get(i)[1]);
                got++;
            }
        }
        return got;
    }

    /**
     * What an image's HEADER says: its kind, its width and its height.
     *
     * A STATIC METHOD AND A PURE ONE, which is what lets it be a task (SPEC 6
     * rule 1): bytes in, owned answer out, nothing captured and nothing shared. Both
     * the serial `imageAt` and the parallel step in `resolveImages` call it, so the
     * two cannot disagree about what a header says.
     *
     * AND BYTES THAT ARE NOT AN IMAGE ANSWER AN EMPTY KIND rather than null, because
     * "fetched and not an image" is a different fact from "not fetched" -- the caller
     * interns the first and counts the second as absent.
     *
     * IT DOES NOT SET `bytes`, and that is the rule 1 discipline showing through: the
     * task's output is OWNED, and handing it the array to keep would make two owners
     * of one array. The caller attaches the bytes when it interns.
     */
    private static nome.Image decodeImage(byte[] b) {
        nome.Image im = new nome.Image();
        if (nome.Pngread.prSignature(b) == 1) {
            im.kind = "png";
            im.width = nome.Pngread.prWidth(b);
            im.height = nome.Pngread.prHeight(b);
        } else if (nome.Jpeg.jgStart(b) >= 0) {
            im.kind = "jpeg";
            im.width = nome.Jpeg.jgWidth(b);
            im.height = nome.Jpeg.jgHeight(b);
        }
        return im;
    }

    /// HTML's "select an image source" for one `<img>`: which reference to
    /// fetch, and how dense the picture it names is, as `{ref, density}`.
    private String[] pickSource(int el) {
        String one = Integer.toString(nome.Srcset.ssOne());
        String[] set = sourceSetFor(el);
        String text = set[0];
        String sizes = set[1];
        boolean fromSource = set[2].equals("1");
        String src = attr(el, "src").trim();
        if (text.trim().isEmpty()) {
            return new String[] { fromSource ? "" : src, one };
        }
        int size = sourceSize();
        int v = sizesValue(sizes);
        if (v > 0) {
            size = v;
        }
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells work = nome.Port.newCells();
        byte[] b = text.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int n = nome.Srcset.ssParse(out, work, b, 0, b.length);
        // AND THE `src` IS A CANDIDATE TOO, at one times -- but only when the
        // set has no width descriptor and nothing already at one times, which is
        // HTML's own rule and is what stops `srcset="a 2x"` quietly preferring
        // `src` on a one-times device. It is APPENDED AS TEXT because that is
        // the one spelling `ss-parse` will read it back from, and a `src` with a
        // space in it has no such spelling -- so one is left out rather than cut
        // in half.
        if (!fromSource && !src.isEmpty() && src.split("\\s+").length == 1
                && !hasOneTimes(out, n)) {
            b = (text + ", " + src).getBytes(
                java.nio.charset.StandardCharsets.UTF_8);
            n = nome.Srcset.ssParse(out, work, b, 0, b.length);
        }
        if (n == 0) {
            return new String[] { fromSource ? "" : src, one };
        }
        int i = nome.Srcset.ssPick(out, cfg.devicePixelRatio, size);
        if (i < 0) {
            return new String[] { "", one };
        }
        int at = nome.Srcset.ssAt(out, i, nome.Srcset.sfUrlAt());
        int span = nome.Srcset.ssAt(out, i, nome.Srcset.sfUrlSpan());
        return new String[] {
            new String(b, at, span, java.nio.charset.StandardCharsets.UTF_8),
            Integer.toString(nome.Srcset.ssDensityOf(out, i, size)) };
    }

    /// Whether a parsed source set already offers a one-times candidate, or a
    /// WIDTH descriptor -- either of which means HTML does not add `src`.
    private static boolean hasOneTimes(nome.Port.Cells out, int n) {
        for (int i = 0; i < n; i++) {
            if (nome.Srcset.ssAt(out, i, nome.Srcset.sfKind())
                    == nome.Srcset.ssWidth()) {
                return true;
            }
            if (nome.Srcset.ssAt(out, i, nome.Srcset.sfValue())
                    == nome.Srcset.ssOne()) {
                return true;
            }
        }
        return false;
    }

    /// The source set that applies to this `<img>`, as `{srcset, sizes,
    /// fromSource}` -- its own, or the first `<source>` of a `<picture>` that
    /// offers one and whose `type` and `media` both accept.
    ///
    /// AND THE `sizes` COMES WITH IT. It belongs to whichever element provided
    /// the source set, because the two are one statement: a `<source>` that
    /// offers different pictures offers them at a different width too.
    private String[] sourceSetFor(int el) {
        int p = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
        if (p < 0 || !tagName(p).equals("picture")) {
            return new String[] { attr(el, "srcset"), attr(el, "sizes"), "0" };
        }
        for (int c = nome.Dom.nodeAt(nodes, p, nome.Dom.nfFirst());
             c >= 0 && c != el;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind())
                    != nome.Dom.nkElement()) {
                continue;
            }
            if (!tagName(c).equals("source")) {
                continue;
            }
            String ss = attr(c, "srcset");
            if (ss.trim().isEmpty()) {
                continue;
            }
            String t = attr(c, "type");
            if (!t.trim().isEmpty() && !readsType(t)) {
                continue;
            }
            String m = attr(c, "media");
            if (!m.trim().isEmpty() && !mediaMatches(m)) {
                continue;
            }
            return new String[] { ss, attr(c, "sizes"), "1" };
        }
        return new String[] { attr(el, "srcset"), attr(el, "sizes"), "0" };
    }

    /// The default source size, which is the viewport's width in CSS pixels --
    /// `100vw`, which is what HTML says a missing `sizes` means.
    private int sourceSize() {
        int px = cfg.viewportWidth / 64;
        return px <= 0 ? 1 : px;
    }

    /// The first entry of a `sizes` attribute whose condition matches, as a
    /// length in CSS pixels, and -1 for none.
    private int sizesValue(String text) {
        if (text.trim().isEmpty()) {
            return -1;
        }
        byte[] b = text.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        int n = nome.Port.cellsLen(toks);
        nome.Port.Cells ctx = lengthContext();
        nome.Port.Cells prog = nome.Port.newCells();
        nome.Port.Cells ops = nome.Port.newCells();
        nome.Port.Cells stack = nome.Port.newCells();
        int from = 0;
        int depth = 0;
        for (int i = 0; i <= n; i += 3) {
            if (i < n) {
                int k = nome.Port.cellsAt(toks, i);
                if (k == nome.Csstokens.ctFunction()
                        || k == nome.Csstokens.ctLparen()) {
                    depth++;
                    continue;
                }
                if (k == nome.Csstokens.ctRparen()) {
                    if (depth > 0) {
                        depth--;
                    }
                    continue;
                }
                if (k != nome.Csstokens.ctComma() || depth > 0) {
                    continue;
                }
            }
            // THE SPLIT IS AT A TOP-LEVEL COMMA, and the depth is why: a
            // `clamp(1px, 2vw, 3px)` holds two commas that separate nothing.
            int at = sizeStart(toks, from, i);
            if (at >= 0 && conditionMatches(b, toks, from, at)) {
                if (nome.Cssvalues.absLength(prog, ops, stack, ctx, b, toks, at,
                                             i) == nome.Cssvalues.evLength()) {
                    int v = nome.Cssvalues.mathValue(stack) / 64;
                    if (v > 0) {
                        return v;
                    }
                }
            }
            from = i + 3;
        }
        return -1;
    }

    /// Where the SIZE starts in one `sizes` entry, or -1 when the entry ends in
    /// something that cannot be one.
    ///
    /// KIND 25 AND UP IS NOT A COMPONENT VALUE but a note the tokenizer left
    /// about the one in FRONT of it -- a dimension's unit, a number's integer
    /// flag, a hash's id flag -- so `400px` is three tokens and only the first
    /// of them is the value.
    private static int sizeStart(nome.Port.Cells toks, int from, int to) {
        int i = to - 3;
        while (i >= from) {
            int k = nome.Port.cellsAt(toks, i);
            if (k != nome.Csstokens.ctWhitespace()
                    && k != nome.Csstokens.ctComment() && k < 25) {
                break;
            }
            i -= 3;
        }
        if (i < from) {
            return -1;
        }
        int k = nome.Port.cellsAt(toks, i);
        if (k == nome.Csstokens.ctDimension()
                || k == nome.Csstokens.ctPercentage()) {
            return i;
        }
        if (k == nome.Csstokens.ctRparen()) {
            // A `)` IS EITHER A FUNCTION OR A CONDITION, and they are opposite
            // answers: `calc(…)` is the size and `(max-width: 600px)` is the
            // condition with no size after it.
            int depth = 0;
            for (int j = i; j >= from; j -= 3) {
                int kj = nome.Port.cellsAt(toks, j);
                if (kj == nome.Csstokens.ctRparen()) {
                    depth++;
                } else if (kj == nome.Csstokens.ctLparen()) {
                    depth--;
                    if (depth == 0) {
                        return -1;
                    }
                } else if (kj == nome.Csstokens.ctFunction()) {
                    depth--;
                    if (depth == 0) {
                        return j;
                    }
                }
            }
            return -1;
        }
        if (k == nome.Csstokens.ctNumber()) {
            // A BARE NUMBER IS NOT A LENGTH, and `sizes="0"` is the one place
            // CSS would let it be -- `abs-length` answers `ev-number` for it and
            // the caller refuses it there, so nothing is decided here.
            return i;
        }
        return -1;
    }

    /// Whether the media condition in front of a `sizes` entry's length
    /// matches. An entry with no condition matches.
    private boolean conditionMatches(byte[] b, nome.Port.Cells toks, int from,
                                     int to) {
        int start = -1;
        int end = -1;
        for (int i = from; i < to; i += 3) {
            int k = nome.Port.cellsAt(toks, i);
            if (k == nome.Csstokens.ctWhitespace()
                    || k == nome.Csstokens.ctComment()) {
                continue;
            }
            if (start < 0) {
                start = nome.Port.cellsAt(toks, i + 1);
            }
            int e = nome.Port.cellsAt(toks, i + 1)
                  + nome.Port.cellsAt(toks, i + 2);
            if (e > end) {
                end = e;
            }
        }
        if (start < 0) {
            return true;
        }
        return mediaMatches(new String(b, start, end - start,
                                       java.nio.charset.StandardCharsets.UTF_8));
    }

    /// An element's intrinsic image size, as `{width, height, 1}` -- and
    /// `{0, 0, 0}` when the element is not an `<img>`, or its `src` did not
    /// resolve, or what came back was not an image this build reads.
    ///
    /// AND DIVIDED BY ITS DENSITY, which is what a `2x` descriptor MEANS: a
    /// two-hundred pixel picture offered at `2x` is a hundred CSS pixels across,
    /// and a caller that sized a box from the header alone would draw every
    /// high-density image at twice the size the page asked for.
    /**
     * Whether `float` takes effect on an element (P3.13 inline floats S3):
     * `left` or `right`, and not on an out-of-flow box (CSS 2.1 §9.7) or a
     * flex or grid item (css-flexbox-1 §4, css-grid-1 §5.2) -- the same
     * three exclusions `layoutFacts` makes for `bm-float`. Asked where no
     * box model is to hand: the display arena and the paint arena.
     */
    boolean floats(int el) {
        if (el < 0 || nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) {
            return false;
        }
        switch (value(el, "float").trim()) {
            case "left": case "right": break;
            default: return false;
        }
        switch (value(el, "position").trim()) {
            case "absolute": case "fixed": return false;
        }
        int p = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
        if (p >= 0 && nome.Dom.nodeAt(nodes, p, nome.Dom.nfKind()) == nome.Dom.nkElement()) {
            switch (value(p, "display").trim()) {
                case "flex": case "inline-flex": case "grid": case "inline-grid":
                    return false;
            }
        }
        return true;
    }

    /** A replaced element's used width and height (D926); see the Go host's `replacedSize`. */
    int[] replacedSize(int el, int wv, int hv) {
        int[] nat = imageOf(el);
        if (nat[2] == 0 || value(el, "width").contains("%")
                || value(el, "height").contains("%")) {
            return new int[] {wv, hv};
        }
        int nwLu = nome.Lu.luFromPx(nat[0]);
        int nhLu = nome.Lu.luFromPx(nat[1]);
        int w = nome.Sizing.szReplaced(wv, hv, nwLu, nhLu, nwLu, nhLu, 1);
        return new int[] {w, nome.Sizing.szReplacedHeight(hv, wv, w, nhLu, nwLu, nhLu)};
    }

    public int[] imageOf(int el) {
        nome.Image im = images.get(el);
        if (im == null || im.kind.isEmpty()) {
            return new int[] {0, 0, 0};
        }
        Integer den = imgDensity.get(el);
        int d = den == null || den <= 0 ? nome.Srcset.ssOne() : den;
        return new int[] {atDensity(im.width, d), atDensity(im.height, d), 1};
    }

    /// An element's image as it was fetched, ENCODED -- an empty array when the
    /// element has none. SPEC §9.1 carries these so that painting a bundled
    /// document needs no fetch.
    public byte[] imageBytes(int el) {
        nome.Image im = images.get(el);
        return im == null ? new byte[0] : im.bytes;
    }

    /// Whether two elements were given ONE image, which is SPEC §5.3 rule 7's
    /// answer and not a comparison of sizes: two separate fetches of one file
    /// hold the same numbers, so numbers cannot tell the two apart. It exists so
    /// a round trip can be asked whether the sharing survived.
    public boolean sameImage(int a, int b) {
        nome.Image ia = images.get(a);
        return ia != null && ia == images.get(b);
    }

    // --- THE IMAGES A VALUE NAMES (P7.1 slice 3, second half) --------------

    /// Every image a computed VALUE names, fetched.
    ///
    /// TWO PASSES AND NOT ONE, and the reason is INHERITANCE: a declaration
    /// whose text holds no `url(` and no `var()` can name no image, whoever
    /// inherits it. So the first pass reads the DECLARATIONS and collects the
    /// properties, and the second asks the resolver for those properties on
    /// every element -- which is what makes an inherited `list-style-image` an
    /// answer and not a gap.
    ///
    /// NOT RESTRICTED TO THE PROPERTIES THAT TAKE `<image>`, which would be a
    /// second hand-kept table of what the grammar already says: the phase's job
    /// is every REFERENCED URL, so `url()` anywhere is fetched and the header
    /// decides what it is.
    ///
    /// AND THE PSEUDO-ELEMENTS THAT GENERATE ARE THE OTHER HALF (D778).
    /// `p::before { content: url(pic.png) }` names an image no element declares
    /// and no element inherits, so a walk over the element arena alone fetched
    /// nothing and the box tree had a `content` list with an image item it had
    /// to drop.
    private int resolveCSSImages(nome.Engine e, nome.Resources res) {
        int got = 0;
        nome.Resolver r = resolver();
        for (int prop : urlProperties()) {
            for (int el : elements()) {
                nome.Resolver.Resolved v = r.value(el, prop, 0);
                if (v.initial || v.text.length == 0) {
                    continue;
                }
                // WHICH SHEET IT WAS WRITTEN IN is what the reference resolves
                // against (css-values §4.2), and the winning row is what says.
                String base = baseURL();
                if (v.row >= 0) {
                    base = innerBase(sheetAt(nome.Computed.svAt(style, v.row,
                                                 nome.Computed.vfSheet())));
                }
                got += fetchValueImages(res, el, prop, 0, v.text, base);
            }
        }
        // THE THREE THAT CAN HOLD ONE, and the list is not arbitrary: an image
        // reaches a box through `content` on a `::before` or an `::after`, or
        // through a `::marker`'s content, and `::first-line` and
        // `::first-letter` are restricted to properties that take no `<image>`.
        // A fourth arena cascaded to fetch nothing is three cascades this phase
        // would pay for every document.
        for (String name : new String[] {"before", "after", "marker"}) {
            int code = pseudoCode(name);
            if (!declaresPseudo(code)) {
                continue;
            }
            nome.Port.Cells st = pseudoStyle(e, name);
            if (st == null) {
                continue;
            }
            for (int prop : urlPropertiesOf(st)) {
                for (int el : elements()) {
                    String[] own = pseudoOwn(e, el, name, prop);
                    if (own == null) {
                        continue;
                    }
                    got += fetchValueImages(res, el, prop, code,
                        own[0].getBytes(
                            java.nio.charset.StandardCharsets.UTF_8),
                        own[1]);
                }
            }
        }
        return got;
    }

    /// Whether any stylesheet has a rule about one particular generated
    /// pseudo-element.
    ///
    /// ASKED BEFORE THE ARENA IS BUILT, because building one is a cascade: a
    /// document with no `::before` rule anywhere would otherwise pay for three
    /// cascades to fetch nothing.
    ///
    /// A `style` ATTRIBUTE CANNOT NAME ONE, which is why this reads `sheets` and
    /// not `sheetAt`: an attribute has no selector.
    ///
    /// AND ONLY ONE OF ITS TWO ANSWERS IS A RULE. Saying NO when a rule names
    /// one loses an image. Saying YES when none does costs a cascade over an
    /// arena that ends up empty and changes no answer -- `urlPropertiesOf` names
    /// no property in it and the walk fetches nothing. So a mutation that makes
    /// this over-eager SURVIVES, and that is the equivalence argument rather
    /// than a gap: it guards against work, and the work is invisible from
    /// outside.
    private boolean declaresPseudo(int code) {
        nome.Port.Cells bounds = nome.Port.newCells();
        for (nome.StyleSheet sh : sheets) {
            if (sh == null || sh.rules == null) {
                continue;
            }
            for (int r = 0; r < nome.Sheet.ruleCount(sh.rules); r++) {
                int base = nome.Sheet.ruleAt(sh.rules, r, nome.Sheet.rfSel());
                int span = nome.Sheet.ruleAt(sh.rules, r,
                                             nome.Sheet.rfSelLen());
                if (base < 0 || span <= 0) {
                    continue;
                }
                int stop = base + span;
                int n = nome.Selectors.selectorCount(sh.sels, base);
                for (int k = 0; k < n; k++) {
                    int at = nome.Selectors.selectorAt(sh.sels, base, k);
                    if (at < 0) {
                        continue;
                    }
                    if (nome.Cascade.ccMemberPseudo(sh.sels, bounds, at, stop)
                            == code) {
                        return true;
                    }
                }
            }
        }
        return false;
    }

    /// What a PSEUDO-ELEMENT declared FOR ITSELF: the winning declaration's
    /// text with every `var()` gone, and the sheet a reference in it resolves
    /// against -- or null.
    ///
    /// ITS OWN AND NOT THE INHERITED ONE, which is the bound that keeps the
    /// image store from holding the same picture four times over: a
    /// pseudo-element inherits from its originating element (D776), so
    /// `ul { list-style-image: url(x) }` is already fetched under the element's
    /// key and `imageOfRow` falls back to it.
    private String[] pseudoOwn(nome.Engine e, int el, String pseudo, int prop) {
        nome.Port.Cells st = pseudoStyle(e, pseudo);
        if (st == null) {
            return null;
        }
        int own = nome.Computed.svFind(st, nome.Port.newCells(), el, prop, 0, 1);
        if (own < 0) {
            return null;
        }
        String[] t = pseudoText(e, el, pseudo, st, own, 0);
        if (t == null || t[0].isEmpty()) {
            return null;
        }
        return new String[] { t[0], innerBase(sheetAt(
            nome.Computed.svAt(st, own, nome.Computed.vfSheet()))) };
    }

    /// Every non-custom property some declaration in the document gives a value
    /// that could name a URL -- a `url()` outright, or a `var()` that might
    /// substitute one.
    ///
    /// A CUSTOM PROPERTY IS NOT ONE OF THEM. `--bg: url(cat.png)` is a URL
    /// nothing has referenced yet; whatever reads it through `var()` is what
    /// references it, and the resolver puts the text there.
    private java.util.List<Integer> urlProperties() {
        return urlPropertiesOf(style);
    }

    /// That over ONE arena, because a PSEUDO-ELEMENT's cascade is an arena of
    /// its own (D773) and a property no element declares may still be declared
    /// on one: `p::before { background-image: url(x) }` puts nothing in the
    /// element arena at all, so a walk that only read `style` would never name
    /// the property and never fetch the image. D778.
    private java.util.List<Integer> urlPropertiesOf(nome.Port.Cells style) {
        java.util.LinkedHashSet<Integer> seen =
            new java.util.LinkedHashSet<>();
        int rows = nome.Computed.svCount(style);
        for (int r = 0; r < rows; r++) {
            if (nome.Computed.svAt(style, r, nome.Computed.vfOverall()) != 1) {
                continue;
            }
            int prop = nome.Computed.svAt(style, r, nome.Computed.vfProp());
            if (seen.contains(prop) || nome.Custom.cpIsCustom(prop) == 1) {
                continue;
            }
            byte[] raw = declText(
                nome.Computed.svAt(style, r, nome.Computed.vfSheet()),
                nome.Computed.svAt(style, r, nome.Computed.vfDecl()));
            if (raw.length == 0) {
                continue;
            }
            if (!hasVar(new String(raw,
                    java.nio.charset.StandardCharsets.UTF_8))) {
                nome.Port.Cells toks = nome.Port.newCells();
                nome.Csstokens.cssTokenize(toks, raw);
                int n = nome.Port.cellsLen(toks);
                // AND AN `image-set()` COUNTS EVEN WITH NO `url()` IN IT,
                // because its options may be bare strings -- which is the one
                // spelling of an image that holds no url token anywhere.
                if (nome.Sheet.urlRef(raw, toks, 0, n) < 0
                        && nome.Imageset.isFind(raw, toks, 0, n) < 0) {
                    continue;
                }
            }
            seen.add(prop);
        }
        return new java.util.ArrayList<>(seen);
    }

    /// Every image ONE computed value names, fetched and filed under
    /// (element, property, index, pseudo-element).
    private int fetchValueImages(nome.Resources res, int el, int prop, int code,
                                 byte[] src, String base) {
        int got = 0;
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, src);
        int end = nome.Port.cellsLen(toks);
        int n = 0;
        int i = 0;
        while (i < end) {
            // AN `image-set()` IS ONE IMAGE AND CHOOSES ITSELF, which is the
            // whole reason it exists: the walk steps OVER the whole function
            // rather than into it, so the urls it did not choose are never
            // fetched. A page that wrote them as plain urls would have every
            // one.
            if (nome.Imageset.isAt(src, toks, i) == 1) {
                int j = nome.Imageset.isEnd(toks, i, end);
                String[] pick = pickImageSet(src, toks, i, end);
                if (pick != null) {
                    nome.Image im = imageAt(res, base, pick[0]);
                    if (im != null) {
                        String k = key(el, prop, n, code);
                        cssImages.put(k, im);
                        cssDensity.put(k, Integer.parseInt(pick[1]));
                        got++;
                    }
                }
                n++;
                i = j;
                continue;
            }
            int t = nome.Sheet.urlHere(src, toks, i, end);
            if (t < 0) {
                i += 3;
                continue;
            }
            int at = nome.Sheet.refAt(src, toks, t);
            int span = nome.Sheet.refSpan(src, toks, t);
            if (span > 0) {
                nome.Image im = imageAt(res, base, refText(src, at, span));
                if (im != null) {
                    cssImages.put(key(el, prop, n, code), im);
                    got++;
                }
            }
            n++;
            i = t + 3;
        }
        return got;
    }

    /// The image store's key, which is four numbers because the question has
    /// four dimensions: the element, the property, WHICH image of that value,
    /// and which PSEUDO-ELEMENT (D778) -- 0 being the element's own.
    private static String key(int el, int prop, int n, int code) {
        return el + ":" + prop + ":" + n + ":" + code;
    }

    /// Which option of an `image-set()` this build takes, and how dense it is:
    /// `{url, density}` or null.
    ///
    /// THE `type()` FILTER IS THE HOST'S, because which MIME types can be read
    /// is a property of this BUILD -- its decoders -- and kin has none. What
    /// cannot be read is dropped BEFORE choosing, so a page that offers an AVIF
    /// first and a PNG second gets the PNG rather than nothing.
    private String[] pickImageSet(byte[] src, nome.Port.Cells toks, int at,
                                  int end) {
        nome.Port.Cells out = nome.Port.newCells();
        nome.Port.Cells types = nome.Port.newCells();
        int n = nome.Imageset.isParse(out, types, src, toks, at, end);
        if (n == 0) {
            return null;
        }
        java.util.List<Integer> keep = new java.util.ArrayList<>();
        nome.Port.Cells filtered = nome.Port.newCells();
        for (int k = 0; k < n; k++) {
            int ta = nome.Port.cellsAt(types,
                k * nome.Imageset.isStride() + nome.Imageset.ifTypeAt());
            if (ta >= 0) {
                int ts = nome.Port.cellsAt(types,
                    k * nome.Imageset.isStride() + nome.Imageset.ifTypeSpan());
                if (!readsType(refText(src, ta, ts))) {
                    continue;
                }
            }
            for (int f = 0; f < nome.Srcset.ssStride(); f++) {
                nome.Port.cellsPush(filtered, nome.Srcset.ssAt(out, k, f));
            }
            keep.add(k);
        }
        if (keep.isEmpty()) {
            return null;
        }
        // THE SOURCE SIZE MEANS NOTHING HERE: an `image-set()` has no width
        // descriptors, so no option needs one.
        int i = nome.Srcset.ssPick(filtered, cfg.devicePixelRatio, 0);
        if (i < 0) {
            return null;
        }
        int k = keep.get(i);
        int u = nome.Srcset.ssAt(out, k, nome.Srcset.sfUrlAt());
        int span = nome.Srcset.ssAt(out, k, nome.Srcset.sfUrlSpan());
        if (span <= 0) {
            return null;
        }
        return new String[] { refText(src, u, span),
            Integer.toString(nome.Srcset.ssAt(out, k,
                                              nome.Srcset.sfValue())) };
    }

    /// Whether this build reads a MIME type, which is what an `image-set()`'s
    /// `type()` is asked.
    private static boolean readsType(String t) {
        String v = t.trim().toLowerCase();
        int i = v.indexOf(';');
        if (i >= 0) {
            v = v.substring(0, i).trim();
        }
        return v.equals("image/png") || v.equals("image/jpeg");
    }

    /// One reference fetched and read, or null -- and the SAME `Image` for the
    /// same resolved URL, which is SPEC §5.3 rule 7: a document that names one
    /// picture in forty places holds it once.
    ///
    /// AND THE SHARING IS NOT VISIBLE IN AN ANSWER IN THIS ARM, which is worth
    /// saying rather than leaving to be rediscovered: `Resources` already caches
    /// by URL, so a second lookup reads the same bytes and the header read is
    /// deterministic -- two `Image`s made from them hold equal numbers, and
    /// nothing `image_in` answers can tell them apart. What tells them apart is
    /// `same_image`, which is rule 7 asked DIRECTLY and is deferred with the
    /// element's image. So a mutation that drops this cache survives here, and
    /// the line stays because the Go half's does and a bundle writer that
    /// serialized one picture twice would grow.
    ///
    /// NOTHING HERE DECODES. The header is read for the intrinsic size and the
    /// bytes are kept as they came, because a decoded surface is a host port's
    /// (SPEC §5.2) and a bundle carries the ENCODED bytes.
    private nome.Image imageAt(nome.Resources res, String base, String ref) {
        String[] pair = res.resolveAgainst(base, ref);
        if (pair == null) {
            return null;
        }
        String u = pair[0];
        nome.Image hit = imgByURL.get(u);
        if (hit != null) {
            return hit;
        }
        nome.Resources.Outcome out = res.get(u);
        // NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
        // counted. Interning an absent image would be indistinguishable from an
        // image that was fetched and is not one, which is a real answer this
        // document does not have yet.
        if (out.kind == nome.Resources.DEFERRED) {
            deferredCount++;
            return null;
        }
        if (out.kind != nome.Resources.FOUND) {
            return null;
        }
        // THE SAME PURE FUNCTION THE TASK PATH USES, so the two cannot disagree
        // about what a header says -- which is the only reason one of them being
        // parallel is safe.
        nome.Image im = decodeImage(out.bytes);
        im.bytes = out.bytes;
        imgByURL.put(u, im);
        return im;
    }

    /// The intrinsic size of the nth image a computed value names --
    /// `background-image: url(cat.png)` is n = 0 -- and false when there is no
    /// nth image, or its URL did not resolve, or what came back was not an
    /// image this build reads. The answer is `{width, height, 1}` or
    /// `{0, 0, 0}`.
    ///
    /// AN INHERITED ONE COUNTS. `list-style-image` inherits, so a child that
    /// declares nothing still has the image its parent's declaration named; the
    /// walk asks the resolver, and the resolver is what already knows that.
    public int[] imageIn(int el, String property, int n) {
        int row = propRow(property);
        if (row == NO_ROW) {
            return new int[] {0, 0, 0};
        }
        String k = key(el, row, n, 0);
        nome.Image im = cssImages.get(k);
        if (im == null || im.kind.isEmpty()) {
            return new int[] {0, 0, 0};
        }
        Integer den = cssDensity.get(k);
        int d = den == null || den <= 0 ? nome.Srcset.ssOne() : den;
        return new int[] {atDensity(im.width, d), atDensity(im.height, d), 1};
    }

    /// THE `disp` AND `pgen` ARENAS, made on demand and kept.
    private nome.Port.Cells disp;
    /**
     * The box tree, made on demand and kept, like `disp` and `pgen`.
     *
     * IT IS A `Document`'s AND NOT A `Projection`'s, which SPEC 2.2.1 decides:
     * the box tree is built from the Document and the computed display values,
     * neither of which a page number can move -- and SPEC 8 says a `Document`
     * answers nothing that needs a medium. A box tree needs none.
     */
    private nome.Port.Cells boxes;
    private nome.Port.Cells boxKids;
    private int boxRoot = -1;
    private boolean boxBuilt = false;
    /**
     * Whether the resolve phase has RUN on this document, which is a different
     * fact from whether it found anything.
     *
     * HTML 15.4.2's SECOND AND THIRD BRANCHES ARE TOLD APART BY EXACTLY THIS.
     * `an img element that is a key part of the content but ... the image is
     * not available` and `an img element that represents some text` are
     * different answers about the same markup, and what separates them is
     * whether the fetch was ATTEMPTED and failed or has not happened yet.
     */
    private boolean resolved = false;
    /**
     * The `<object>` elements whose `data` the resolve phase fetched.
     *
     * HTML 15.4: an object that represents its resource is replaced, and any
     * other object is an ordinary element showing its FALLBACK CONTENT. So the
     * question is whether the resource ARRIVED, not what it turned out to be.
     *
     * THREE STATES AND NOT TWO: TRUE is arrived, FALSE is SETTLED as nothing,
     * and ABSENT is "no answer yet". A deferred fetch has to be the third --
     * SPEC 5.3 rule 8 says NOT YET may be asked again, so settling it would make
     * the fallback permanent on a fetch still in flight.
     */
    private final java.util.Map<Integer, Boolean> objects =
        new java.util.HashMap<>();
    private nome.Port.Cells pgen;

    /// The `pgen` arena the box tree takes: what the cascade decided is in each
    /// element's `::before` and `::after`, and the text nodes that content is in.
    ///
    /// WHO FILLS `pgen` OUTSIDE A GATE, which is what this is: `bb boxtree`'s
    /// corpus states the resolved content in fields of its own because that
    /// harness has no cascade, and every other caller had nothing. `bt-build`
    /// takes the arena and a module cannot make one (D208: the walk over elements
    /// is the host's), so the host is where the content value becomes a box.
    /// D774.
    ///
    /// THREE PIECES AND EACH ALREADY EXISTED. `pseudoWinner` (D773) is the
    /// pseudo-element's own cascade, `cl-read` (D730) says which of §1's eleven
    /// alternatives each item is, and `new-node` (D735) makes the text node a
    /// generated box's characters live in. What was missing was the loop.
    ///
    /// ON DEMAND AND KEPT, like the pseudo arenas it reads: a document that is
    /// never asked for a box tree resolves no content, and the nodes it would
    /// have made are not in its text arena -- which is what keeps `marshal` the
    /// same bytes for a document nobody asked.
    ///
    /// AND KEPT ACROSS A RE-CASCADE, where the pseudo arenas are DROPPED, which
    /// is a difference worth stating rather than leaving to be noticed: this is
    /// asked AFTER the resolve phase because a box tree is stage 2 and resolving
    /// is stage 1 (SPEC §2.1, §2.2), so there is no second cascade behind it.
    /// Dropping it instead would not be free -- the nodes the first pass made
    /// stay in the text arena whatever happens to the arena that names them, so
    /// a drop would leak them rather than undo them. The staging is the answer
    /// and the Go and Rust halves rely on it silently.
    public nome.Port.Cells generated(nome.Engine e) {
        if (pgen != null) {
            return pgen;
        }
        nome.Port.Cells out = nome.Port.newCells();
        java.util.List<Integer> els = elements();
        int max = 0;
        for (int el : els) {
            if (el > max) {
                max = el;
            }
        }
        // ONE ROW PER NODE UP TO THE LAST ELEMENT, and `ot-none` in every cell
        // -- which is what a node past the end reads, so a row nobody filled is
        // a node with no generated content rather than one with an empty box.
        for (int i = 0; i <= max; i++) {
            for (int f = 0; f < nome.Boxtree.pgStride(); f++) {
                nome.Port.cellsPush(out, nome.Display.otNone());
            }
        }
        for (int el : els) {
            // THE ELEMENT'S OWN CONTENT FIRST, although its slot is the third
            // (D780): `contents` may be used once per element and the order the
            // section gives is element, `::before`, `::after`, so whether a
            // pseudo-element MAY claim the descendants is an answer both of them
            // need before either is asked. The slots are written in whatever
            // order the answers arrive; only the ASKING is ordered.
            boolean free = !generateSelf(e, out, el);
            if (generate(e, out, el, nome.Boxtree.pgBefore(), "before", free)) {
                free = false;
            }
            generate(e, out, el, nome.Boxtree.pgAfter(), "after", free);
            // AND THE MARKER, whose content is the FIRST of §3.2's four ordered
            // conditions. The other three want a marker image and a counter
            // style, which the driver answers from `list-style-type`.
            generateMarker(e, out, el);
        }
        pgen = out;
        return out;
    }

    /// An element's own `content`, which is one of three answers: its
    /// descendants, nothing at all, or the characters it names. AND IT ANSWERS
    /// WHETHER THE ELEMENT KEPT ITS DESCENDANTS, which is what a pseudo-element
    /// has to know before it may claim them (D780).
    private boolean generateSelf(nome.Engine e, nome.Port.Cells pg, int el) {
        // AND NOTHING DECLARED IS `normal` AND NOT THE EMPTY STRING, which is
        // why there is no guard for one: `value` answers the INITIAL value when
        // nothing declared the property, and `content`'s initial value is
        // `normal` -- so a branch for "" was a branch no document could reach,
        // and a mutation turning its answer around left every gate green (D780).
        byte[] tb = value(el, "content").trim().getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, tb);
        int n = nome.Port.cellsLen(toks);
        int base = el * nome.Boxtree.pgStride()
                 + nome.Boxtree.pgSelf() * nome.Boxtree.pgSize();
        int kind = nome.Contentlist.clValue(tb, toks, 0, n);
        if (kind == nome.Contentlist.clNone()) {
            nome.Port.cellsSet(pg, base, nome.Boxtree.pgEmpty());
            return false;
        }
        if (kind == nome.Contentlist.clList()) {
            // AND `contents` IS THE DESCENDANTS, which is `pg-keeps` and not a
            // text box with no characters in it: css-content-3 gives an
            // element's own `content` three answers and `contents` is the one
            // that means `what it already had`.
            if (holdsContents(tb, toks, n)) {
                return true;
            }
            // AND THE PSEUDO IS 0, BECAUSE THIS IS THE ELEMENT'S OWN `content`
            // (D736): the third slot is the element itself, so the image it
            // names is filed under the element's key like every other value of
            // its own.
            int node = contentNode(tb, toks, n, el, contentRow(), 0);
            nome.Port.cellsSet(pg, base, nome.Boxtree.pgText());
            nome.Port.cellsSet(pg, base + 2, node + 1);
            return false;
        }
        // `normal` ON AN ELEMENT IS `contents`, which is the default and is
        // zero: nothing to write, and a caller that wrote it anyway would be
        // saying the same thing twice.
        return true;
    }

    /// One pseudo-element of one element: its content value read, its characters
    /// put in a node, and its row written.
    ///
    /// NOTHING DECLARED IS NO BOX, and so is `normal` -- css-content-3 §2 says
    /// `normal` computes to `none` on the `::before` and `::after`
    /// pseudo-elements, which is the whole reason an element with no rule for one
    /// has no box for it. A declaration of `none` is the same answer said out
    /// loud.
    private boolean generate(nome.Engine e, nome.Port.Cells pg, int el, int slot,
                             String name, boolean free) {
        String txt = pseudoWinner(e, el, name, "content");
        if (txt.trim().isEmpty()) {
            return false;
        }
        byte[] tb = txt.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, tb);
        int n = nome.Port.cellsLen(toks);
        if (nome.Contentlist.clValue(tb, toks, 0, n)
                != nome.Contentlist.clList()) {
            return false;
        }
        // THE ITEMS THIS BUILD CAN RESOLVE ARE STRINGS, and the rest are other
        // modules' answers: a counter is `nome.counters`', a quote is
        // `nome.quotes`', an `attr()` is the DOM's, a `leader()` is
        // `nome.leader`'s, and an image is a resource the resolve phase fetches.
        // An item this does not resolve CONTRIBUTES NOTHING rather than stopping
        // the box, which is what a browser does with a counter it cannot number.
        int node = contentNode(tb, toks, n, el, contentRow(), pseudoCode(name));
        // AND THE DISPLAY IS THE PSEUDO-ELEMENT'S OWN, with `inline` where
        // nothing said -- which is `display`'s initial value and what every case
        // in `test/boxtree` states for a generated box.
        int outer = nome.Display.otInline();
        int inner = nome.Display.itFlow();
        String dv = pseudoWinner(e, el, name, "display").trim();
        if (!dv.isEmpty()) {
            byte[] vb = dv.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells dtoks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(dtoks, vb);
            nome.Port.Cells parsed = nome.Port.newCells();
            if (nome.Display.dpParse(parsed, vb, dtoks, 0,
                    nome.Port.cellsLen(dtoks)) == 1) {
                outer = nome.Port.cellsAt(parsed, 0);
                inner = nome.Port.cellsAt(parsed, 1);
            }
        }
        int base = el * nome.Boxtree.pgStride() + slot * nome.Boxtree.pgSize();
        nome.Port.cellsSet(pg, base, outer);
        nome.Port.cellsSet(pg, base + 1, inner);
        // AND `contents` IS THE ELEMENT'S DESCENDANTS, WHICH IS -1 (D780) -- AND
        // ONLY IF THEY ARE STILL FREE, which is the section's `once per
        // element`: the order is element, `::before`, `::after`, so a
        // pseudo-element that may not have them treats the item the way it
        // treats a counter.
        if (free && holdsContents(tb, toks, n)) {
            nome.Port.cellsSet(pg, base + 2, -1);
            return true;
        }
        // PLUS ONE, because 0 is a real node and an empty arena has to read as
        // nothing -- `pg-text-node`'s own arithmetic.
        nome.Port.cellsSet(pg, base + 2, node + 1);
        return false;
    }

    /// The `::marker`'s own `content`, which is §3.2's first condition -- and the
    /// only one of the four a cascade can settle on its own.
    private void generateMarker(nome.Engine e, nome.Port.Cells pg, int el) {
        int base = el * nome.Boxtree.pgStride()
                 + nome.Boxtree.pgMarker() * nome.Boxtree.pgSize();
        String txt = pseudoWinner(e, el, "marker", "content").trim();
        byte[] tb = txt.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, tb);
        int n = nome.Port.cellsLen(toks);
        int kind = nome.Contentlist.clNormal();
        if (!txt.isEmpty()) {
            kind = nome.Contentlist.clValue(tb, toks, 0, n);
        }
        if (kind == nome.Contentlist.clList()) {
            int node = contentNode(tb, toks, n, el, contentRow(),
                                   nome.Selectors.psMarker());
            // PLUS ONE, and `mk-content` is zero -- so an empty arena reads as
            // `mk-unsaid` and a caller that says this says something.
            nome.Port.cellsSet(pg, base, nome.Marker.mkContent() + 1);
            nome.Port.cellsSet(pg, base + 2, node + 1);
            return;
        }
        // AND §3.2'S SECOND CONDITION IS THE MARKER IMAGE (D778), reached only
        // when the first is false. `none` IS NOT `normal` AND STOPS HERE:
        // `content: none` on a ::marker is still condition ONE and means a marker
        // box with no contents, so nothing is written, the fill stays
        // `mk-unsaid`, and falling through to the image would settle P3.19's leaf
        // wrongly and silently.
        if (kind != nome.Contentlist.clNormal()) {
            return;
        }
        // THE ::marker'S OWN `list-style-image`, WHICH IS THE ELEMENT'S. §3.3
        // asks about `the element` and the ::marker INHERITS the property
        // (D776), so the two are the same value unless the ::marker declared one
        // -- and `imageOfRow` falls back to the element's key, which is where the
        // resolve phase filed an inherited value.
        int node = imageNode(el, nome.Propname.rowListStyleImage(),
                             nome.Selectors.psMarker(), 0);
        if (node < 0) {
            // AND §3.2'S THIRD CONDITION IS THE MARKER STRING (D862).
            markerString(pg, el, base);
            return;
        }
        nome.Port.cellsSet(pg, base, nome.Marker.mkImage() + 1);
        nome.Port.cellsSet(pg, base + 2, node + 1);
        // AND THE SPACE IS A SECOND NODE (D749), which is §3.2's own `followed
        // by a text run consisting of a single space (U+0020 SPACE)` -- the part
        // most implementations forget until a test notices the image and the text
        // touching. `mk-space-cp` is the code point, so the character is kin's.
        // AND IT IS CHAINED TO THE IMAGE (D779), which is the same list every
        // other slot holds.
        int at = nome.Port.cellsLen(text);
        nome.Port.cellsPush(text, nome.Marker.mkSpaceCp());
        int space = nome.Dom.newNode(nodes, nome.Dom.nkText(), at,
                                     nome.Port.cellsLen(text) - at);
        nome.Dom.nodePut(nodes, node, nome.Dom.nfNext(), space);
    }

    /// The `disp` arena the box tree takes: `dp-size` cells per NODE, holding the
    /// outer and inner display type, the list-item flag, and which kind of
    /// unusual element it is.
    ///
    /// WHO FILLS `disp` OUTSIDE A GATE, which was the same question `pgen`'s leaf
    /// asked (D774) and had the same answer: a computed value is TEXT until
    /// something parses it, and kin cannot hold a collection of stylesheets
    /// (D208) -- so the display arena is the host's. It had been written three
    /// times instead: in the driver's boxtree stage, in `bb boxtree`'s harness,
    /// and in `bb driverboxtree`'s comparison of the two. D777.
    ///
    /// ONE ROW PER NODE AND NOT PER ELEMENT, because `generated` makes nodes -- a
    /// text node for a `::before`'s characters and an ELEMENT node for an image
    /// (D737) -- and an image node's row is what says it is replaced.
    ///
    /// AND `block flow` IS THE DEFAULT ROW rather than `display`'s initial
    /// `inline`: every element in a document has a computed `display`, so a row
    /// nobody filled belongs to a node that is NOT an element, and the box tree
    /// reads such a node as a text box without asking its row.
    public nome.Port.Cells display(nome.Engine e) {
        if (disp != null) {
            return disp;
        }
        // THE GENERATED CONTENT FIRST, because it makes the nodes this has to
        // cover -- and it is resolved on demand, so asking for it here is what
        // makes a box tree one question and not two.
        generated(e);
        nome.Port.Cells out = nome.Port.newCells();
        int count = nome.Port.cellsLen(nodes) / nome.Dom.nodeStride();
        for (int i = 0; i < count; i++) {
            nome.Port.cellsPush(out, nome.Display.otBlock());
            nome.Port.cellsPush(out, nome.Display.itFlow());
            nome.Port.cellsPush(out, 0);
            nome.Port.cellsPush(out, nome.Tags.unNone());
            // AND `list-style-position`, whose INITIAL VALUE is `outside` -- so
            // a node the walk below never reaches reads the right answer.
            nome.Port.cellsPush(out, nome.Display.lpOutside());
            // AND `dp-skips`, 0: `content-visibility`'s initial skips nothing.
            nome.Port.cellsPush(out, 0);
            // AND `dp-caption-side`, `top`, the initial value (D875).
            nome.Port.cellsPush(out, nome.Display.cpTop());
        }
        nome.Port.Cells parsed = nome.Port.newCells();
        for (int el : elements()) {
            String v = value(el, "display");
            if (v.isEmpty()) {
                continue;
            }
            byte[] vb = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, vb);
            if (nome.Display.dpParse(parsed, vb, toks, 0,
                    nome.Port.cellsLen(toks)) != 1) {
                continue;
            }
            for (int f = 0; f < nome.Display.dpSize(); f++) {
                nome.Port.cellsSet(out, el * nome.Display.dpSize() + f,
                                   nome.Port.cellsAt(parsed, f));
            }
            // WHICH KIND OF UNUSUAL ELEMENT, which is the host's to say because
            // it is about the ELEMENT and `dp-parse` is handed a token range.
            //
            // AND THE NAME IS NOT THE WHOLE ANSWER (D745): HTML §15.4 says eight
            // elements CAN BE replaced and four of them only when they represent
            // their resource. THIS SAYS `rp-unsaid` AND DOES NOT ASK THE RESOLVE
            // PHASE, which is a bound rather than an oversight: that phase
            // answers for an `<img>` and nothing else, so asking it would settle
            // one of the four and leave `<object>`, `<embed>` and `<iframe>`
            // where they are -- and it would make a box tree depend on whether a
            // fetch succeeded.
            byte[] nb = tagName(el).getBytes(
                java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells nt = nome.Port.newCells();
            for (byte c : nb) {
                nome.Port.cellsPush(nt, c & 0xff);
            }
            int cn = nome.Tags.unusualCond(nt, 0, nb.length);
            int rep = represents(el, cn);
            nome.Port.cellsSet(out,
                el * nome.Display.dpSize() + nome.Display.dpReplaced(),
                nome.Tags.unEffective(
                    nome.Tags.unusualOf(nt, 0, nb.length), cn, rep));
            // 15.4.1'S ONE PROSE OVERRIDE, which no stylesheet can express:
            // `the user agent is expected to force its display property to
            // compute to none, IRRESPECTIVE OF CSS RULES`. So it is written
            // AFTER the cascade's answer was copied in, because overriding it
            // is the whole point -- and it is the only place this arena
            // contradicts a computed value.
            if (nome.Tags.unForcesNone(cn, rep) == 1) {
                nome.Port.cellsSet(out,
                    el * nome.Display.dpSize() + nome.Display.dpOuter(),
                    nome.Display.otNone());
            }
            // WHERE THIS ELEMENT'S MARKER SITS -- css-lists-3 3.5, a question
            // about `list-style-position`, and NOTHING READ IT UNTIL NOW. HTML's
            // quirks-mode sheet says `li { list-style-position: inside }` and
            // that sheet has worked since D519, so a quirks-mode list item has
            // computed `inside` all along and got an outside marker anyway.
            int lp = nome.Display.lpOutside();
            if (value(el, "list-style-position").trim().equals("inside")) {
                lp = nome.Display.lpInside();
            }
            nome.Port.cellsSet(out,
                el * nome.Display.dpSize() + nome.Display.dpPosition(), lp);
            // AND WHETHER IT SKIPS ITS CONTENTS (D858): `content-visibility:
            // hidden`. `auto` does not (SPEC §2.2).
            if (value(el, "content-visibility").trim().equals("hidden")) {
                nome.Port.cellsSet(out,
                    el * nome.Display.dpSize() + nome.Display.dpSkips(), 1);
            }
            // AND WHICH END OF ITS TABLE A CAPTION GOES AT (D875).
            if (value(el, "caption-side").trim().equals("bottom")) {
                nome.Port.cellsSet(out, el * nome.Display.dpSize()
                    + nome.Display.dpCaptionSide(), nome.Display.cpBottom());
            }
            // AND A FLOAT INSIDE INLINE CONTENT IS AN ATOMIC (P3.13 inline
            // floats S3): CSS 2.1 §9.7 blockifies a float, and the box tree
            // keeps it OUTER-INLINE where it is -- its placeholder in the
            // text is its anchor, and §9.2.1's all-block-or-all-inline
            // invariant is kept -- so only the INNER half is blockified,
            // `flow` to `flow-root`, the inline-block shape `paAtomicBox`
            // already treats as one box.
            if (nome.Port.cellsAt(out, el * nome.Display.dpSize()) == nome.Display.otInline()
                    && nome.Port.cellsAt(out, el * nome.Display.dpSize() + 1) == nome.Display.itFlow()
                    && floats(el)) {
                nome.Port.cellsSet(out, el * nome.Display.dpSize() + 1,
                    nome.Display.itFlowRoot());
            }
        }
        // AND AN IMAGE NODE THE CONTENT PASS MADE IS AN ATOMIC INLINE, which is
        // D738's law: `inline flow-root` makes one U+FFFC in the paragraph and no
        // descent into it, where a text row would put no object in the run at
        // all.
        for (int node : pimg) {
            nome.Port.cellsSet(out, node * nome.Display.dpSize(),
                               nome.Display.otInline());
            nome.Port.cellsSet(out, node * nome.Display.dpSize() + 1,
                               nome.Display.itFlowRoot());
            // AND IT IS REPLACED WITHOUT ASKING A NAME, which is the one place
            // this arena does not go through `unusual-of`: the node is not in the
            // document and its name is a label this pass chose, so the answer is
            // `un-replaced` directly -- and the condition is `cn-resource` with
            // the resource RESOLVED, which it is, because an image that did not
            // resolve never became a node.
            nome.Port.cellsSet(out,
                node * nome.Display.dpSize() + nome.Display.dpReplaced(),
                nome.Tags.unEffective(nome.Tags.unReplaced(),
                    nome.Tags.cnResource(), nome.Tags.rpResource()));
        }
        disp = out;
        return out;
    }

    /// `imageIn` by property ROW rather than by name, which is what the
    /// generated-content pass has in hand -- and for one of the element's
    /// PSEUDO-ELEMENTS where `pseudo` is one of `selectors`' codes.
    ///
    /// THE PSEUDO-ELEMENT'S OWN ANSWER, THEN THE ELEMENT'S, which is D776's
    /// hand-over said in the image store: a pseudo-element inherits from its
    /// originating element, so `ul { list-style-image: url(x) }` is fetched once
    /// -- under the element's key -- and every `::marker` that inherits it finds
    /// it there. The resolve phase files a pseudo key only for a declaration the
    /// pseudo-element MADE (`pseudoOwn`), which is why this is two lookups and
    /// not four copies of one picture. D778.
    ///
    /// AND THE SECOND LOOKUP IS `inherits`' AND NOT EVERY PROPERTY'S, which is
    /// the same test `inheritedInto` makes and has to be: `content` DOES NOT
    /// INHERIT, so `div { content: url(pic.png) }` with
    /// `div::after { content: url(gone.png) }` must leave the `::after` with no
    /// image at all.
    private boolean imageOfRow(int el, int prop, int nth, int pseudo) {
        nome.Image im = cssImages.get(key(el, prop, nth, pseudo));
        if ((im == null || im.kind.isEmpty()) && pseudo != 0
                && nome.Propname.inherits(prop) == 1) {
            im = cssImages.get(key(el, prop, nth, 0));
        }
        return im != null && !im.kind.isEmpty();
    }

    /// `content`'s own property row, asked for by name once rather than spelled
    /// anywhere.
    private static int contentRow() {
        byte[] nb = "content".getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        return nome.Propname.propertyRow(nb, 0, nb.length);
    }

    /// Whether a content list names `contents` at all.
    ///
    /// THE ITEM AND NOT THE WHOLE VALUE, because `contents` is one alternative
    /// of a `<content-list>` and may be written beside others -- and
    /// css-content-3 marks what that means as an open question. nome's answer is
    /// D736's: the DESCENDANTS WIN and the rest of the list is dropped, because
    /// the descendants are a subtree and the other items are characters.
    private static boolean holdsContents(byte[] tb, nome.Port.Cells toks,
                                         int n) {
        nome.Port.Cells items = nome.Port.newCells();
        nome.Contentlist.clRead(tb, toks, 0, n, items);
        for (int i = 0; i < nome.Contentlist.clCount(items); i++) {
            if (nome.Contentlist.clKind(items, i)
                    == nome.Contentlist.ciContents()) {
                return true;
            }
        }
        return false;
    }

    /// Whether an `<image>` written at this token NAMES A URL, which is the one
    /// question that decides whether the resolve phase gave it an index. A
    /// gradient does not -- so it is an image item the store has nothing for,
    /// and it must not consume a key some other item owns.
    private static boolean urlBearing(byte[] tb, nome.Port.Cells toks, int t,
                                      int end) {
        if (nome.Imageset.isAt(tb, toks, t) == 1) {
            return true;
        }
        return nome.Sheet.urlHere(tb, toks, t, end) >= 0;
    }

    /// The nodes an image `content` item made, so `display` can say they are
    /// replaced.
    private final java.util.Set<Integer> pimg = new java.util.HashSet<>();

    /// An `<img>` ELEMENT node for an image a `content` value named, or -1 where
    /// the resolve phase did not reach one.
    ///
    /// AN ELEMENT NODE AND NOT A TEXT ONE, which is D737's answer: a replaced
    /// box takes its own `display` from `disp`, and `display` gives this node the
    /// row that says `inline flow-root` and replaced -- so the box tree has one
    /// branch and learns nothing about images.
    ///
    /// AND IT IS NAMED `img`, because the notation shows a box's NODE and a
    /// reader of `before[img[]]` should see what it is. Nothing appends it to the
    /// tree, so no selector can match it and no walk reaches it.
    // THE `list-item` COUNTER'S VALUES AND THE PREDEFINED SYMBOLS, made the
    // first time a marker asks (D862).
    private java.util.HashMap<Integer, Integer> liValues;
    private final nome.Port.Cells csSymbols = nome.Port.newCells();

    /// `text-align` as `pa-line-offset`'s logical code and whether the
    /// direction is right to left, `left` and `right` resolved (D866).
    private int[] textAlign(int el) {
        int rtl = value(el, "direction").trim().equals("rtl") ? 1 : 0;
        String t = value(el, "text-align").trim();
        int a = nome.Lines.lnStart();
        if (t.equals("end")) a = nome.Lines.lnEnd();
        if (t.equals("center")) a = nome.Lines.lnCenter();
        if (t.equals("justify")) a = nome.Lines.lnJustify();
        if (t.equals("left") && rtl == 1) a = nome.Lines.lnEnd();
        if (t.equals("right") && rtl == 0) a = nome.Lines.lnEnd();
        return new int[] {a, rtl};
    }

    /// `white-space` as `pa-white-space`'s mode, read from its two longhands:
    /// the cascade expands the shorthand into them (D869).
    /** `vertical-align` as `nome.linebox`'s keyword and shift (D900); see the Go host. */
    private int[] verticalAlign(int el, int size, int lh) {
        String v = value(el, "vertical-align").trim();
        switch (v) {
            case "": case "baseline": return new int[] {nome.Linebox.lbBaseline(), 0};
            case "sub": return new int[] {nome.Linebox.lbSub(),
                nome.Linebox.lbScriptShift(nome.Linebox.lbSub(), size)};
            case "super": return new int[] {nome.Linebox.lbSuper(),
                nome.Linebox.lbScriptShift(nome.Linebox.lbSuper(), size)};
            case "text-top": return new int[] {nome.Linebox.lbTextTop(), 0};
            case "text-bottom": return new int[] {nome.Linebox.lbTextBottom(), 0};
            case "middle": return new int[] {nome.Linebox.lbMiddle(), 0};
            case "top": return new int[] {nome.Linebox.lbTop(), 0};
            case "bottom": return new int[] {nome.Linebox.lbBottom(), 0};
            default: break;
        }
        if (v.endsWith("%")) {
            try {
                double p = Double.parseDouble(v.substring(0, v.length() - 1).trim());
                return new int[] {nome.Linebox.lbLength(), (int) (lh * p / 100)};
            } catch (NumberFormatException ex) {
                return new int[] {nome.Linebox.lbBaseline(), 0};
            }
        }
        return new int[] {nome.Linebox.lbLength(), lengthIn(el, "vertical-align", v)};
    }

    /** The document's faces as `nome.fontpick` reads them (D898); see the Go host. */
    private static final class FaceSet {
        final nome.Port.Cells faces = nome.Port.newCells();
        final nome.Port.Cells names = nome.Port.newCells();
        final nome.Port.Cells text = nome.Port.newCells();
        final java.util.HashMap<Integer, Integer> memo = new java.util.HashMap<>();
        final java.util.HashMap<Integer, Integer> weights = new java.util.HashMap<>();
        final java.util.HashMap<Long, Integer> drawing = new java.util.HashMap<>();
        /// Each face's `unicode-range` (D916), empty for every character.
        final java.util.List<nome.Port.Cells> ranges = new java.util.ArrayList<>();
    }

    private FaceSet faceSet() {
        FaceSet fs = new FaceSet();
        for (int i = 0; i < faceCount(); i++) {
            byte[] b = faces.get(i).descr.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, b);
            nome.Fontpick.fpDescribe(b, toks, fs.faces, fs.names, fs.text,
                nome.Port.newCells(), nome.Port.newCells());
            nome.Port.Cells r = nome.Port.newCells();
            nome.Fontpick.fpRangeOf(b, toks, r);
            fs.ranges.add(r);
        }
        return fs;
    }

    /** The face an element's text is drawn in (D898); see the Go host's `faceOf`. */
    private int faceOf(FaceSet fs, int el) {
        Integer hit = fs.memo.get(el);
        if (hit != null) return hit;
        byte[] b = (value(el, "font-family") + ";" + value(el, "font-weight") + ";"
            + value(el, "font-style") + ";" + value(el, "font-stretch"))
            .getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        int inherited = weightOf(fs, nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent()));
        int f = nome.Fontpick.fpChoose(b, toks, fs.faces, fs.names, fs.text,
            nome.Port.newCells(), nome.Port.newCells(), 0, inherited,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells());
        if (f < 0) f = 0;
        fs.memo.put(el, f);
        return f;
    }

    /** An element's COMPUTED `font-size` in LayoutUnits (D901); see the Go host's `fontSizeOf`. */
    private int fontSizeOf(int el) {
        int root = cfg.rootFontSize;
        if (el < 0 || nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) {
            return root;
        }
        Integer hit = fsizes.get(el);
        if (hit != null) return hit;
        int size = root;
        int row = propRow("font-size");
        if (row != NO_ROW) {
            nome.Resolver.Resolved r = resolver().value(el, row, 0);
            if (!r.initial) {
                if (r.at >= 0 && r.at != el) {
                    size = fontSizeOf(r.at);
                } else {
                    int base = fontSizeOf(nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent()));
                    size = base;
                    byte[] b = new String(r.text, java.nio.charset.StandardCharsets.UTF_8)
                        .trim().getBytes(java.nio.charset.StandardCharsets.UTF_8);
                    nome.Port.Cells toks = nome.Port.newCells();
                    nome.Csstokens.cssTokenize(toks, b);
                    int n = nome.Port.cellsLen(toks);
                    int px = nome.Cssvalues.absFontSize(b, toks, 0, n, base, root);
                    if (px >= 0) {
                        size = px;
                    } else {
                        nome.Port.Cells ctx = nome.Port.newCells();
                        nome.Cssvalues.ctxFill(ctx, base, root, 0, 0, 0, 0,
                            cfg.viewportWidth, cfg.viewportHeight, 0);
                        nome.Port.cellsSet(ctx, nome.Cssvalues.cxBasis(), base);
                        nome.Port.cellsSet(ctx, nome.Cssvalues.cxBasisOk(), 1);
                        nome.Port.Cells stack = nome.Port.newCells();
                        if (nome.Cssvalues.absLength(nome.Port.newCells(), nome.Port.newCells(),
                                stack, ctx, b, toks, 0, n) == nome.Cssvalues.evLength()) {
                            size = nome.Cssvalues.mathValue(stack);
                        }
                    }
                }
            }
        }
        fsizes.put(el, size);
        return size;
    }

    /** The element a property's winning declaration was written on (D902); see the Go host's `writerOf`. */
    private int writerOf(int el, String prop) {
        if (el < 0) return el;
        int row = propRow(prop);
        if (row == NO_ROW) return el;
        nome.Resolver.Resolved r = resolver().value(el, row, 0);
        if (!r.initial && r.at >= 0) return r.at;
        return el;
    }

    /** One of an element's lengths with `em` its writer's font size (D902); see the Go host's `lengthIn`. */
    private int lengthIn(int el, String prop, String text) {
        if (text.trim().isEmpty()) return 0;
        nome.Port.Cells ctx = nome.Port.newCells();
        nome.Cssvalues.ctxFill(ctx, fontSizeOf(writerOf(el, prop)), cfg.rootFontSize,
            0, 0, 0, 0, cfg.viewportWidth, cfg.viewportHeight, 0);
        return lengthWith(ctx, text);
    }

    /** A length with a percentage in it, split for layout (D906); see the Go host's `lengthSplit`. */
    private int[] lengthSplit(int el, String prop, String text) {
        byte[] b = text.trim().getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        nome.Port.Cells ctx = nome.Port.newCells();
        nome.Cssvalues.ctxFill(ctx, fontSizeOf(writerOf(el, prop)), cfg.rootFontSize,
            0, 0, 0, 0, cfg.viewportWidth, cfg.viewportHeight, 0);
        nome.Port.Cells out = nome.Port.newCells();
        if (nome.Cssvalues.absLengthSplit(nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), ctx, b, toks, 0, nome.Port.cellsLen(toks), out) != 1) {
            return null;
        }
        return new int[] {nome.Port.cellsAt(out, 0), nome.Port.cellsAt(out, 1)};
    }

    /** An element's used `line-height`, or nought for `normal` (D902); see the Go host's `lineHeightOf`. */
    private int lineHeightOf(int el) {
        String t = value(el, "line-height").trim();
        if (t.isEmpty() || t.equals("normal")) return 0;
        try {
            double v = Double.parseDouble(t);
            return (int) Math.floor(v * fontSizeOf(el) + 0.5);
        } catch (NumberFormatException ex) {
            // not a number
        }
        if (t.endsWith("%")) {
            try {
                double v = Double.parseDouble(t.substring(0, t.length() - 1).trim());
                return (int) Math.floor(v * fontSizeOf(writerOf(el, "line-height")) / 100 + 0.5);
            } catch (NumberFormatException ex) {
                return 0;
            }
        }
        return lengthIn(el, "line-height", t);
    }

    /** Whether face `j` can draw `cp` (D916); see the Go host's `covers`. */
    private boolean covers(FaceSet fs, int j, int cp) {
        if (j < 0 || j >= fs.ranges.size()) return false;
        if (nome.Cmap.glyphFor(faceBytes(j), cp) <= 0) return false;
        nome.Port.Cells r = fs.ranges.get(j);
        return nome.Urange.urCount(r) == 0 || nome.Urange.urCovers(r, cp) == 1;
    }

    /** The face that draws `cp` for `el` when its own cannot (D915); see the Go host's `faceDrawing`. */
    private int faceDrawing(FaceSet fs, int el, int cp) {
        long key = ((long) el << 32) | (cp & 0xffffffffL);
        Integer hit = fs.drawing.get(key);
        if (hit != null) return hit;
        nome.Port.Cells has = nome.Port.newCells();
        for (int j = 0; j < faceCount(); j++) {
            nome.Port.cellsPush(has, covers(fs, j, cp) ? 1 : 0);
        }
        byte[] b = (value(el, "font-family") + ";" + value(el, "font-weight") + ";"
            + value(el, "font-style") + ";" + value(el, "font-stretch"))
            .getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        int inherited = weightOf(fs, nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent()));
        int f = nome.Fontpick.fpChooseDrawing(b, toks, fs.faces, fs.names, fs.text, has, cp,
            inherited, nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells());
        fs.drawing.put(key, f);
        return f;
    }

    /** An element's computed `font-weight` as a number (D898); see the Go host. */
    private int weightOf(FaceSet fs, int el) {
        if (el < 0 || nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) != nome.Dom.nkElement()) {
            return 400 * nome.Fontmatch.fmOne();
        }
        Integer hit = fs.weights.get(el);
        if (hit != null) return hit;
        byte[] b = value(el, "font-weight").getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, b);
        int inherited = weightOf(fs, nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent()));
        int w = nome.Fontpick.fpComputedWeight(b, toks, 0, nome.Port.cellsLen(toks),
            inherited, nome.Port.newCells(), nome.Port.newCells());
        fs.weights.put(el, w);
        return w;
    }

    /** `nome.linebox`'s arena, one row per box (D896); see the Go host. */
    private nome.Port.Cells lineMetrics(nome.Engine e, int n, FaceSet fset,
            nome.Port.Cells model) {
        nome.Port.Cells out = nome.Port.newCells();
        // EACH BOX'S CHAIN PARENT (D935); see the Go host.
        nome.Port.Cells parents = nome.Port.newCells();
        nome.Para.paMetricParents(boxes, boxKids, nodes, parents);
        boolean have = faceCount() > 0;
        // AND EACH BOX'S ANCESTOR ELEMENT, for a box with none of its own
        // (found in D1005): `paLineBoxes` reads row `box` as the STRUT --
        // "the paragraph box's own metrics", §10.8 -- so an anonymous
        // block's row must take the enclosing element's, not nought
        // throughout.
        int[] boxParent = boxParents(e);
        for (int b = 0; b < n; b++) {
            int el = boxAt(e, b, nome.Boxtree.bfEl());
            if (el < 0) {
                el = ancestorEl(e, boxParent, b);
            }
            if (el >= 0 && nome.Dom.nodeAt(nodes, el, nome.Dom.nfKind()) == nome.Dom.nkText()) {
                el = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
            }
            // THE BOX'S OWN FACE (D898).
            byte[] face = have && el >= 0 ? faceBytes(faceOf(fset, el)) : null;
            int upem = face != null ? nome.Metrics.unitsPerEm(face) : 0;
            int asc = 0, desc = 0, lh = 0, xh = 0;
            int[] va = {nome.Linebox.lbBaseline(), 0};
            if (el >= 0 && have && upem > 0) {
                int size = fontSizeOf(el);
                if (size > 0) {
                    asc = nome.Lu.luScale(nome.Metrics.hheaAscender(face), size, upem);
                    desc = nome.Lu.luScale(-nome.Metrics.hheaDescender(face), size, upem);
                    // THE X-HEIGHT `middle` centres on (D900), or half an em.
                    xh = size / 2;
                    int x = nome.Metrics.xHeight(face);
                    if (x > 0) xh = nome.Lu.luScale(x, size, upem);
                }
                lh = lineHeightOf(el);
                if (lh <= 0) lh = asc + desc;
                va = verticalAlign(el, size, lh);
                // AND THE FONT'S OWN SCRIPT OFFSETS (D934).
                if (va[0] == nome.Linebox.lbSub()) {
                    va[1] = nome.Linebox.lbScriptShiftFont(va[0], size,
                        nome.Metrics.subscriptYOffset(face), upem);
                } else if (va[0] == nome.Linebox.lbSuper()) {
                    va[1] = nome.Linebox.lbScriptShiftFont(va[0], size,
                        nome.Metrics.superscriptYOffset(face), upem);
                }
            }
            // AN ATOMIC INLINE WITH A SIZE IS ITS MARGIN BOX (D927); see the Go
            // host's `lineMetrics`. NOT A FLOAT'S (P3.13 inline floats S3):
            // its placeholder sits on the line with no advance and must not
            // make it a picture's height tall, so its row keeps its font's --
            // the strut of its own lines.
            if (el >= 0 && nome.Para.paAtomicBox(boxes, b) == 1
                    && nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmFloat()) == 0
                    && imageOf(el)[2] != 0) {
                int bs = nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmBlockSize());
                if (nome.Sizing.szIsAuto(bs) == 0) {
                    int hgt = bs
                        + nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmEdgesBlockStart())
                        + nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmEdgesBlockEnd())
                        + nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmMarginBlockStart())
                        + nome.Blocklayout.bmAt(model, b, nome.Blocklayout.bmMarginBlockEnd());
                    asc = nome.Linebox.lbAtomicAscent(hgt, 0, 0, 1);
                    desc = nome.Linebox.lbAtomicDescent(hgt, 0, 0, 1);
                    lh = hgt;
                }
            }
            // THE PARENT IS THE STRUT; the Go host's comment has the rest.
            for (int v : new int[] {asc, desc, lh, va[0], va[1],
                    nome.Para.paMetricParent(parents, b), xh}) {
                nome.Port.cellsPush(out, v);
            }
        }
        return out;
    }

    /** `hyphens` as `nome.lines`' mode; `manual` is the initial value (D894). */
    private int hyphensMode(int el) {
        String h = value(el, "hyphens").trim();
        if (h.equals("none")) return nome.Lines.lnHyNone();
        if (h.equals("auto")) return nome.Lines.lnHyAuto();
        return nome.Lines.lnHyManual();
    }

    /** Whether an element's language -- its nearest `lang` -- is English (D894). */
    private boolean englishAt(int el) {
        for (int e = el; e >= 0; e = nome.Dom.nodeAt(nodes, e, nome.Dom.nfParent())) {
            if (nome.Dom.nodeAt(nodes, e, nome.Dom.nfKind()) == nome.Dom.nkElement()
                    && hasAttr(e, "lang")) {
                String l = attr(e, "lang").trim().toLowerCase(java.util.Locale.ROOT);
                return l.equals("en") || l.startsWith("en-");
            }
        }
        return false;
    }

    /** `text-transform` as `nome.casemap`'s mode (D890). */
    private int textTransform(int el) {
        // AND `full-width` AND `full-size-kana`, bits above the case (D910).
        int mode = nome.Casemap.ttNone();
        String t = value(el, "text-transform").trim();
        if (t.isEmpty()) return mode;
        for (String w : t.split("\\s+")) {
            if (w.equals("uppercase")) mode += nome.Casemap.ttUppercase();
            if (w.equals("lowercase")) mode += nome.Casemap.ttLowercase();
            if (w.equals("capitalize")) mode += nome.Casemap.ttCapitalize();
            if (w.equals("full-width")) mode += nome.Casemap.ttFullWidth();
            if (w.equals("full-size-kana")) mode += nome.Casemap.ttFullSizeKana();
        }
        // AND THE LANGUAGE (D911); see the Go host.
        if (mode % 4 != 0) {
            String l = langOf(el);
            if (l.equals("tr") || l.equals("az")) mode += nome.Casemap.ttLangTr();
            if (l.equals("lt")) mode += nome.Casemap.ttLangLt();
        }
        return mode;
    }

    /** The primary subtag of an element's nearest `lang`, lowercased (D911). */
    private String langOf(int el) {
        for (int e = el; e >= 0; e = nome.Dom.nodeAt(nodes, e, nome.Dom.nfParent())) {
            if (nome.Dom.nodeAt(nodes, e, nome.Dom.nfKind()) == nome.Dom.nkElement()
                    && hasAttr(e, "lang")) {
                String l = attr(e, "lang").trim().toLowerCase(java.util.Locale.ROOT);
                int dash = l.indexOf('-');
                return dash >= 0 ? l.substring(0, dash) : l;
            }
        }
        return "";
    }

    private int whiteSpace(int el) {
        String c = value(el, "white-space-collapse").trim();
        int collapse = c.equals("preserve") ? 1 : c.equals("preserve-breaks") ? 2
            : c.equals("break-spaces") ? 3 : 0;
        int wrap = value(el, "text-wrap-mode").trim().equals("nowrap") ? 1 : 0;
        return nome.Para.paWsMode(collapse, wrap);
    }

    /// css-lists-3 §3.2's third condition (D862): `list-style-type` as the
    /// marker's text -- a `<string>` as itself, a counter style through
    /// `cs-marker` at this item's `list-item` value, an unknown one as
    /// `decimal`. The Go half's comment has the rest.
    private void markerString(nome.Port.Cells pg, int el, int b) {
        String t = value(el, "list-style-type").trim();
        if (t.isEmpty() || t.equals("none")) {
            return;
        }
        byte[] tb = t.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, tb);
        int n = nome.Port.cellsLen(toks);
        if (n > 0 && nome.Port.cellsAt(toks, 0) == nome.Csstokens.ctString()) {
            int sn = contentNode(tb, toks, n, el, contentRow(),
                                 nome.Selectors.psMarker());
            if (sn < 0) {
                return;
            }
            nome.Port.cellsSet(pg, b, nome.Marker.mkString() + 1);
            nome.Port.cellsSet(pg, b + 2, sn + 1);
            return;
        }
        nome.Port.Cells name = nome.Port.newCells();
        for (int ci = 0; ci < t.length(); ci++) { nome.Port.cellsPush(name, (int) t.charAt(ci)); }
        int row = nome.Counterstyle.csPredefined(name, 0, nome.Port.cellsLen(name));
        if (row < 0) {
            row = 0;
        }
        int rtl = value(el, "direction").trim().equals("rtl") ? 1 : 0;
        nome.Port.Cells outc = nome.Port.newCells();
        // AND ITS WRITING MODE, which a disclosure triangle points by (D873).
        int mode = wmCode(value(el, "writing-mode"));
        nome.Counterstyle.csMarker(row, listItemValue(el), mode, rtl, outc,
            csSymbols, nome.Port.newCells(), nome.Port.newCells());
        int start = nome.Port.cellsLen(text);
        for (int i = 0; i < nome.Port.cellsLen(outc); i++) {
            nome.Port.cellsPush(text, nome.Port.cellsAt(outc, i));
        }
        int node = nome.Dom.newNode(nodes, nome.Dom.nkText(), start,
                                    nome.Port.cellsLen(text) - start);
        nome.Port.cellsSet(pg, b, nome.Marker.mkString() + 1);
        nome.Port.cellsSet(pg, b + 2, node + 1);
    }

    /// An element's `list-item` counter value, css-lists-3 §4, resolved once
    /// over every element in tree order by `ct-resolve` (D862).
    private int listItemValue(int el) {
        if (liValues == null) {
            liValues = new java.util.HashMap<Integer, Integer>();
            java.util.List<Integer> els = elements();
            java.util.HashMap<Integer, Integer> row = new java.util.HashMap<Integer, Integer>();
            for (int i = 0; i < els.size(); i++) {
                row.put(els.get(i), i);
            }
            nome.Port.Cells tree = nome.Port.newCells();
            for (int i = 0; i < els.size(); i++) {
                int e = els.get(i);
                int parent = -1;
                for (int p = nome.Dom.nodeAt(nodes, e, nome.Dom.nfParent()); p >= 0;
                     p = nome.Dom.nodeAt(nodes, p, nome.Dom.nfParent())) {
                    if (row.containsKey(p)) {
                        parent = row.get(p);
                        break;
                    }
                }
                int prev = -1;
                for (int s = nome.Dom.nodeAt(nodes, e, nome.Dom.nfPrev()); s >= 0;
                     s = nome.Dom.nodeAt(nodes, s, nome.Dom.nfPrev())) {
                    if (row.containsKey(s)) {
                        prev = row.get(s);
                        break;
                    }
                }
                String disp = value(e, "display").trim();
                int boxed = disp.equals("none") ? 0 : 1;
                int li = disp.contains("list-item") ? 1 : 0;
                int[] r = counterRead(e, "counter-reset", 0);
                int[] inc = counterRead(e, "counter-increment", 1);
                int[] cs = counterRead(e, "counter-set", 0);
                nome.Counters.ctPushRow(tree, parent, prev, boxed, r[0], r[1],
                    inc[0], inc[1], cs[0], cs[1], li);
            }
            nome.Port.Cells sets = nome.Port.newCells();
            nome.Port.Cells index = nome.Port.newCells();
            nome.Counters.ctResolve(tree, nome.Counters.ctImplicit(), sets, index);
            for (int i = 0; i < els.size(); i++) {
                liValues.put(els.get(i), nome.Counters.ctValue(index, sets, i));
            }
        }
        return liValues.getOrDefault(el, 0);
    }

    /// What one counter property says about `list-item`: whether it names it,
    /// and the amount, `dflt` for a bare name.
    private int[] counterRead(int e, String prop, int dflt) {
        String v = value(e, prop).trim();
        if (v.isEmpty() || v.equals("none")) {
            return new int[] {0, dflt};
        }
        byte[] vb = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.Cells toks = nome.Port.newCells();
        nome.Csstokens.cssTokenize(toks, vb);
        // `counter-reset` ANSWERS ITS KIND, which also says whether the counter
        // is reversed (D871).
        int has = prop.equals("counter-reset") ? nome.Counters.ctResetKind(vb, toks)
            : nome.Counters.ctNamesListItem(vb, toks);
        return new int[] {has, nome.Counters.ctListItemAmount(vb, toks, dflt)};
    }

    private int imageNode(int el, int prop, int pseudo, int nth) {
        if (!imageOfRow(el, prop, nth, pseudo)) {
            return -1;
        }
        int at = nome.Port.cellsLen(text);
        for (char c : "img".toCharArray()) {
            nome.Port.cellsPush(text, c);
        }
        int node = nome.Dom.newElement(nodes, at,
            nome.Port.cellsLen(text) - at, 0, 0);
        pimg.add(node);
        return node;
    }

    /// A content list resolved into NODES, answering the FIRST of them -- the
    /// rest follow it by `nf-next`, which is the chain `pgen`'s cell names
    /// (D779).
    ///
    /// ONE NODE PER RUN OF STRINGS AND ONE PER IMAGE. css-content-3 puts
    /// `content: "a" "b"` in one text run, so consecutive strings are
    /// concatenated into one text node -- and an item that is not a string
    /// BREAKS the run, which is what makes `content: "a" url(x) "b"` three nodes
    /// and three boxes.
    ///
    /// AND AN ITEM THIS BUILD CANNOT RESOLVE CONTRIBUTES NOTHING AND BREAKS
    /// NOTHING: a counter is `nome.counters`', a quote is `nome.quotes`', an
    /// `attr()` is the DOM's -- and an image the resolve phase did not reach is
    /// not an image item at all. It does not close the run either, so
    /// `content: "a" url(gone.png) "b"` is ONE text node holding `ab`.
    ///
    /// AND THE IMAGE INDEX IS THE RESOLVE PHASE'S, not the item's: the store is
    /// keyed by WHICH IMAGE the value names and the walk that filled it counted
    /// url-bearing images, so a gradient item is an image item with no key and
    /// counting items here would put the second picture of
    /// `content: url(a.png) url(b.png)` under the wrong one.
    private int contentNode(byte[] tb, nome.Port.Cells toks, int n, int el,
                            int prop, int pseudo) {
        int end = n;
        int alt = nome.Contentlist.clAltAt(tb, toks, 0, n);
        if (alt >= 0) {
            end = alt;
        }
        nome.Port.Cells items = nome.Port.newCells();
        nome.Contentlist.clRead(tb, toks, 0, end, items);
        int[] chain = new int[] {-1, -1};
        // THE TEXT NODE UNDER CONSTRUCTION, as a start in the text arena and -1
        // for none -- and ITS END IS REMEMBERED AND NOT MEASURED AT THE CLOSE,
        // because an image node puts its own characters (`img`) on the same
        // arena, so a span taken as `len - start` read the run as `aimg`. The
        // arena is shared by design (D735); what is not shared is where each
        // node's characters end.
        int open = -1;
        int openEnd = 0;
        int nth = 0;
        for (int i = 0; i < nome.Contentlist.clCount(items); i++) {
            int t = nome.Contentlist.clToken(items, i);
            int kind = nome.Contentlist.clKind(items, i);
            if (kind == nome.Contentlist.ciString()) {
                if (open < 0) {
                    open = nome.Port.cellsLen(text);
                }
                String str = refText(tb, nome.Sheet.refAt(tb, toks, t),
                                     nome.Sheet.refSpan(tb, toks, t));
                str.codePoints().forEach(cp -> nome.Port.cellsPush(text, cp));
                openEnd = nome.Port.cellsLen(text);
            } else if (kind == nome.Contentlist.ciImage()) {
                if (!urlBearing(tb, toks, t, end)) {
                    continue;
                }
                int node = imageNode(el, prop, pseudo, nth);
                if (node >= 0) {
                    open = flush(chain, open, openEnd);
                    link(chain, node);
                }
                nth++;
            }
        }
        flush(chain, open, openEnd);
        return chain[0];
    }

    /// The open text run closed, if there is one -- and -1 for the new state of
    /// `open`, so the caller reads as prose the way the Go half's closure does.
    private int flush(int[] chain, int open, int openEnd) {
        if (open < 0) {
            return -1;
        }
        link(chain, nome.Dom.newNode(nodes, nome.Dom.nkText(), open,
                                     openEnd - open));
        return -1;
    }

    /// One node onto the chain: the first is remembered and every later one is
    /// the previous one's `nf-next`.
    private void link(int[] chain, int node) {
        if (chain[0] < 0) {
            chain[0] = node;
        } else {
            nome.Dom.nodePut(nodes, chain[1], nome.Dom.nfNext(), node);
        }
        chain[1] = node;
    }

    /// A length in image pixels as a length in CSS pixels, rounded to nearest.
    /// In sixty-four bits, because a picture's width times a million leaves an
    /// i32 at three thousand pixels across.
    private static int atDensity(int px, int den) {
        if (den <= 0) {
            return px;
        }
        long one = nome.Srcset.ssOne();
        return (int) (((long) px * one + den / 2) / den);
    }

    /// What a `url()` or a string REFERS TO -- its CSS escapes decoded --
    /// rather than the bytes as written. CSS Syntax decodes an escape when it
    /// tokenises, so `url(a\.css)` refers to `a.css`; slicing the source hands
    /// the backslash to the URL parser, which then percent-encodes it (D556).
    private static String refText(byte[] src, int from, int span) {
        if (span <= 0) {
            return "";
        }
        nome.Port.Cells out = nome.Port.newCells();
        int n = nome.Csstokens.textDecode(src, from, from + span, out);
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < n; i++) {
            sb.appendCodePoint(nome.Port.cellsAt(out, i));
        }
        return sb.toString();
    }

    /// What an `@media` condition is asked against.
    ///
    /// EVERY SLOT STARTS ABSENT, AND ABSENT IS -1. `media/feature-truth` says
    /// so in as many words -- "a medium with no value for a feature answers -1,
    /// and every test against it is false rather than unknown". Zero is a
    /// different answer for every kind and wrong in each: a keyword feature
    /// would answer the spec's FIRST alternative, a boolean would answer false,
    /// and a length would answer a zero-width device.
    nome.Port.Cells medium() {
        nome.Port.Cells c = nome.Port.newCells();
        for (int i = 0; i < nome.Media.mediaSize(); i++) {
            nome.Port.cellsPush(c, -1);
        }
        int w = cfg.viewportWidth;
        int h = cfg.viewportHeight;
        mediumSet(c, "width", w);
        mediumSet(c, "height", h);
        mediumSet(c, "device-width", w);
        mediumSet(c, "device-height", h);
        // DERIVED FROM THE TWO ABOVE, because they are the same fact asked a
        // different way -- an engine that answered `portrait` for an 800x600
        // page while answering 800 for its width would be disagreeing with
        // itself.
        mediumRatio(c, "aspect-ratio", w, h);
        mediumRatio(c, "device-aspect-ratio", w, h);
        if (w > h) {
            mediumKey(c, "orientation", "landscape");
        } else {
            mediumKey(c, "orientation", "portrait");
        }
        // THE RESOLUTION IS THE CONFIG'S DEVICE PIXEL RATIO, and THE TWO COUNT
        // IT DIFFERENTLY: `srcset` holds a density at a MILLIONTH and
        // `media/res-dppx` reads one in 1024ths of a dot per pixel, so the
        // number has to be converted rather than passed.
        int dpr = cfg.devicePixelRatio;
        if (dpr <= 0) {
            dpr = nome.Srcset.ssOne();
        }
        mediumSet(c, "resolution",
                  (int) ((long) dpr * 1024L / (long) nome.Srcset.ssOne()));
        // WHAT NOME IS: a colour engine that paints pages and runs no script.
        // Each of these is a fact about the engine rather than a default, and
        // every one of them is wrong as zero.
        mediumSet(c, "color", 8);
        mediumSet(c, "color-index", 0);
        mediumSet(c, "monochrome", 0);
        mediumSet(c, "grid", 0);
        mediumSet(c, "horizontal-viewport-segments", 1);
        mediumSet(c, "vertical-viewport-segments", 1);
        mediumKey(c, "update", "none");
        mediumKey(c, "overflow-block", "paged");
        mediumKey(c, "overflow-inline", "none");
        mediumKey(c, "scripting", "none");
        mediumKey(c, "hover", "none");
        mediumKey(c, "any-hover", "none");
        mediumKey(c, "pointer", "none");
        mediumKey(c, "any-pointer", "none");
        mediumKey(c, "color-gamut", "srgb");
        mediumKey(c, "video-color-gamut", "srgb");
        mediumKey(c, "dynamic-range", "standard");
        mediumKey(c, "video-dynamic-range", "standard");
        mediumKey(c, "forced-colors", "none");
        mediumKey(c, "inverted-colors", "none");
        mediumKey(c, "environment-blending", "opaque");
        mediumKey(c, "nav-controls", "none");
        mediumKey(c, "prefers-color-scheme", "light");
        mediumKey(c, "ua-color-scheme", "light");
        mediumKey(c, "prefers-contrast", "no-preference");
        mediumKey(c, "prefers-reduced-data", "no-preference");
        mediumKey(c, "prefers-reduced-motion", "no-preference");
        mediumKey(c, "prefers-reduced-transparency", "no-preference");
        // AND `scan` AND `display-mode` ARE LEFT ABSENT, deliberately: `scan`
        // applies to tv and nome is not one, `display-mode` is a web app
        // manifest's answer. Every test against them is false.
        nome.Port.cellsSet(c, nome.Media.mediaTypeSlot(),
                           nome.Media.mcPrint());
        return c;
    }

    private static void mediumSet(nome.Port.Cells c, String name, int v) {
        byte[] nb = name.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int r = nome.Media.featureRow(nb, 0, nb.length);
        if (r >= 0) {
            nome.Port.cellsSet(c, r * nome.Media.mcStride(), v);
        }
    }

    /// A KEYWORD IS NAMED, NOT NUMBERED. A medium supplies a keyword by its
    /// POSITION in the spec's own list, which is what keeps the word from being
    /// spelled on both sides -- but a position typed here would drift the
    /// moment webref reordered an alternative, silently.
    private static void mediumKey(nome.Port.Cells c, String name,
                                  String word) {
        byte[] nb = name.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int r = nome.Media.featureRow(nb, 0, nb.length);
        if (r < 0) {
            return;
        }
        byte[] wb = word.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int k = nome.Media.keywordCode(wb, 0, wb.length, r);
        if (k < 0) {
            return;
        }
        nome.Port.cellsSet(c, r * nome.Media.mcStride(), k);
    }

    /// A RATIO IS A QUOTIENT AND NOT A PAIR, at a millionth, for the reason
    /// `ratio-at` gives: cross-multiplying two ratios at any useful scale does
    /// not fit an i32.
    private static void mediumRatio(nome.Port.Cells c, String name, int w,
                                    int h) {
        if (h <= 0) {
            return;
        }
        byte[] nb = name.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int r = nome.Media.featureRow(nb, 0, nb.length);
        if (r >= 0) {
            long q = (long) w * 1000000L / (long) h;
            nome.Port.cellsSet(c, r * nome.Media.mcStride(), (int) q);
        }
    }

    /// What a relative length in a CONDITION resolves against.
    nome.Port.Cells lengthContext() {
        nome.Port.Cells c = nome.Port.newCells();
        nome.Cssvalues.ctxFill(c, cfg.rootFontSize, cfg.rootFontSize,
                               0, 0, 0, 0, cfg.viewportWidth,
                               cfg.viewportHeight, 0);
        return c;
    }

    /// The page box and page area `@page` makes of a medium (D959): three rows
    /// of `pcx-geo-stride` into `geo` -- the first page, a left page and a right
    /// page. THE MEDIUM IS THE DEFAULT SHEET, so a document with no `@page` gets
    /// the page it always had; a vertical medium keeps it (parked). The Go
    /// half's comment is the argument.
    void pageGeometry(nome.Medium m, nome.Port.Cells geo) {
        int prog = nome.Round.rdProgression(m.mode, m.dir);
        for (int k = 0; k < 3; k++) {
            int dh = m.nextRoom, first = 0, left = 0, right = 0;
            if (k == 0) {
                dh = m.firstRoom;
                first = 1;
                right = nome.Round.rdPageRight(0, prog);
                left = 1 - right;
            } else if (k == 1) {
                left = 1;
            } else {
                right = 1;
            }
            if (nome.Wm.wmVertical(m.mode) == 1) {
                for (int v : new int[] {m.inline, dh, 0, 0, m.inline, dh}) {
                    nome.Port.cellsPush(geo, v);
                }
                continue;
            }
            nome.Port.Cells cand = nome.Port.newCells();
            for (int i = 0; i < sheets.size(); i++) {
                nome.StyleSheet sh = sheets.get(i);
                layerArenas(sh.origin);
                int from = nome.Cascade.candCount(cand);
                nome.Pagectx.pcxCollect(cand, sh.rules, sh.decls, nome.Port.newCells(),
                    sh.owner, ords.get(sh.origin), sh.applies, sh.src, sh.toks,
                    new byte[0], 0, 0, first, 0, left, right, i, sh.origin);
                nome.Pagectx.pcxOnlySize(cand, sh.decls, sh.src, sh.toks, from);
            }
            nome.Port.Cells size = nome.Port.newCells();
            int kind = nome.Pagectx.pcxSizeInvalid();
            int w = nome.Cascade.ccWinner(cand, -1);
            if (w >= 0) {
                nome.StyleSheet sh = sheets.get(nome.Cascade.candAt(cand, w, nome.Cascade.cfSheet()));
                int decl = nome.Cascade.candAt(cand, w, nome.Cascade.cfDecl());
                kind = nome.Pagectx.pcxSize(size, nome.Port.newCells(), nome.Port.newCells(),
                    nome.Port.newCells(), lengthContext(), sh.src, sh.toks,
                    nome.Sheet.declAt(sh.decls, decl, nome.Sheet.dfValue()),
                    nome.Sheet.declAt(sh.decls, decl, nome.Sheet.dfValueEnd()));
            }
            nome.Port.Cells row = nome.Port.newCells();
            nome.Pagectx.pcxPageBox(row, kind, size, m.inline, dh);
            int bw = nome.Port.cellsAt(row, 0), bh = nome.Port.cellsAt(row, 1);
            // A MARGIN'S PERCENTAGE IS OF ITS OWN AXIS (§3).
            nome.Pagectx.pcxPageArea(row, pageMargin(cand, "margin-top", bh),
                pageMargin(cand, "margin-right", bw), pageMargin(cand, "margin-bottom", bh),
                pageMargin(cand, "margin-left", bw));
            for (int i = 0; i < nome.Pagectx.pcxGeoStride(); i++) {
                nome.Port.cellsPush(geo, nome.Port.cellsAt(row, i));
            }
        }
    }

    /// One page margin's used value, against `basis` for its percentage.
    private int pageMargin(nome.Port.Cells cand, String name, int basis) {
        byte[] nb = name.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        int w = nome.Cascade.ccWinner(cand, nome.Propname.propertyRow(nb, 0, nb.length));
        if (w < 0) {
            return 0;
        }
        nome.StyleSheet sh = sheets.get(nome.Cascade.candAt(cand, w, nome.Cascade.cfSheet()));
        int decl = nome.Cascade.candAt(cand, w, nome.Cascade.cfDecl());
        nome.Port.Cells ctx = lengthContext();
        nome.Port.cellsSet(ctx, nome.Cssvalues.cxBasis(), basis);
        nome.Port.cellsSet(ctx, nome.Cssvalues.cxBasisOk(), 1);
        return nome.Pagectx.pcxUsed(nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), ctx, sh.src, sh.toks,
            nome.Sheet.declAt(sh.decls, decl, nome.Sheet.dfValue()),
            nome.Sheet.declAt(sh.decls, decl, nome.Sheet.dfValueEnd()), 0);
    }

    /// THE CASCADE: the style arena filled for every element and every property
    /// any sheet declares.
    ///
    /// EVERY ELEMENT, because inheritance reads across them, and every custom
    /// property, because a `var()` in any declaration may read one.
    /// Fills the style arena for every element and every property any sheet
    /// declares -- AND DROPS THE PSEUDO-ELEMENTS' ARENAS, which is what keeps a
    /// cascaded answer from outliving the cascade that made it. `pseudoStyle`
    /// KEEPS what it built (D773) and the resolve phase runs the cascade AGAIN
    /// when a `<link>` brought sheets, so a `::before` asked about before that
    /// would be answered from the arena the first cascade made -- the staleness
    /// nothing would notice. The element arena is rebuilt in place by
    /// `cascadeAs`; these are the ones that have to be forgotten.
    void cascade(nome.Engine e) {
        pstyle.clear();
        cascadeAs(e, -1, null);
    }

    /// That, for an ELEMENT or for one of its PSEUDO-ELEMENTS.
    ///
    /// `want` IS -1 FOR THE ELEMENT and a pseudo-element code otherwise, which
    /// is `cc-collect-as`'s own parameter and the only thing that changes about
    /// the collect. css-cascade says the cascade runs per element AND per
    /// pseudo-element (D773).
    ///
    /// THREE THINGS DIFFER AND EACH SAYS WHY. A `style` ATTRIBUTE IS THE
    /// ELEMENT'S, so a pseudo pass collects no inline declarations:
    /// `style="color: red"` on a `<p>` says nothing about that `<p>`'s
    /// `::before`. THE WRITING MODE IS THE ELEMENT'S TOO -- a pseudo-element
    /// inherits it, and the logical fold needs a mode before any winner is asked
    /// for, so a pseudo pass reads what the element pass recorded rather than
    /// resolving one of its own. And the rows go to the arena the caller names,
    /// because a pseudo-element's cascade is its own: a candidate arena holding
    /// both would have no way to say which was which.
    void cascadeAs(nome.Engine e, int want, nome.Port.Cells into) {
        nome.Port.Cells target = want >= 0 ? into : style;
        if (want >= 0) {
            nome.Port.cellsDrop(target, 0);
        }
        // THE ARENA IS EMPTIED FIRST, because the cascade can RUN TWICE: the
        // resolve phase brings sheets the expansion did not have and ends by
        // cascading again. Appending to what was there left every earlier
        // winner in place, and `sv-find` answers the FIRST row it matches -- so
        // a linked sheet could add a property nothing had declared (and be
        // seen) while losing every property the old run had already decided
        // (and be invisible). That is the worst shape a staleness bug has: it
        // half works.
        //
        // AND A PSEUDO PASS CLEARS NEITHER, because it is not a re-cascade: it
        // reads the element pass's inline store by index (a candidate's `which`
        // may name one) and writes into an arena of its own.
        if (want < 0) {
            nome.Port.cellsDrop(style, 0);
            nome.Port.cellsDrop(styleIndex, 0);
            // AND THE FONT SIZES THE OLD ARENA ANSWERED (D902).
            fsizes.clear();
            // AND THE INLINE STORE WITH THEM, for the same reason: the indices
            // in the style arena point into it.
            inline.clear();
        }
        for (java.util.Map.Entry<Integer, nome.Port.Cells> en : lys.entrySet()) {
            nome.Layers.lyOrder(en.getValue(), ords.get(en.getKey()));
        }
        int docEl = root;
        for (int c = nome.Dom.firstChild(nodes, root); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Dom.nodeAt(nodes, c, nome.Dom.nfKind())
                    == nome.Dom.nkElement()) {
                docEl = c;
                break;
            }
        }
        // THE `style` ATTRIBUTES ARE BUILT BEFORE THE PROPERTY LIST IS ASKED
        // FOR, and that ordering is the whole of D577: the walk only asks about
        // properties something DECLARES, and an attribute declares.
        java.util.Map<Integer, Integer> inlineOf = new java.util.HashMap<>();
        for (int el : want >= 0
                     ? java.util.List.<Integer>of() : elements()) {
            // A PSEUDO PASS COLLECTS NO INLINE DECLARATIONS, so it builds none:
            // building the sheets again would append a second copy to the store
            // the element pass filled.
            String v = attr(el, "style");
            if (v.trim().isEmpty()) {
                continue;
            }
            byte[] ab = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.StyleSheet is = new nome.StyleSheet(ab,
                nome.Cascade.orAuthor(), 0, true);
            nome.Csstokens.cssTokenize(is.toks, is.src);
            // THE LEXICON, exactly as `buildSheet` gives it to a sheet's bytes
            // (D608): an attribute is a sheet for this purpose too, and a
            // shorthand expanded below reads text the attribute may not
            // contain -- `style="flex: 1"` wants `0%`.
            if (nome.Shorthand.synBase(is.src) < 0) {
                byte[] grown =
                    new byte[is.src.length + nome.Shorthand.SYN_TEXT.length];
                System.arraycopy(is.src, 0, grown, 0, is.src.length);
                for (int i = 0; i < nome.Shorthand.SYN_TEXT.length; i++) {
                    grown[is.src.length + i] =
                        (byte) nome.Shorthand.SYN_TEXT[i];
                }
                is.src = grown;
            }
            is.at = nome.Sheet.buildStyle(is.rules, is.decls, is.sels,
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), is.src, is.toks);
            // THE SAME VALIDITY PASS EVERY SHEET GETS. An attribute is not a
            // place where an invalid declaration becomes valid, and skipping it
            // would let `style="width: 1s"` reach the cascade where
            // `p { width: 1s }` cannot (D564).
            nome.Values.checkSheet(nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), is.rules, is.decls, is.src, is.toks);
            // AND THE SHORTHANDS: an attribute is not a place where
            // `margin: 1px 2px` means something different from what it means in
            // a rule. AFTER the prune, for the reason `buildSheet`'s own order
            // is in that order (D175).
            nome.Shorthand.shExpand(is.rules, is.decls, nome.Port.newCells(),
                is.toks, is.src, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), nome.Port.newCells());
            inlineOf.put(el, inline.size());
            inline.add(is);
        }
        java.util.List<Integer> props = declaredProperties();
        // `:defined` READS THIS, and an EMPTY arena would make every custom
        // element answer undefined however it was registered.
        nome.Port.Cells reg = definedRegistry(e);
        // THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH.
        // Both properties INHERIT, so this is a walk in document order with the
        // parent's answer standing when the element declares nothing.
        byte[] wmName = "writing-mode".getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        byte[] dirName = "direction".getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        int wmRow = nome.Propname.propertyRow(wmName, 0, wmName.length);
        int dirRow = nome.Propname.propertyRow(dirName, 0, dirName.length);
        java.util.Map<Integer, Integer> wmOf = new java.util.HashMap<>();
        java.util.Map<Integer, Integer> dirOf = new java.util.HashMap<>();
        if (want >= 0) {
            // THE ELEMENT PASS'S ANSWERS, because a pseudo-element inherits the
            // two and the fold needs them before any winner is asked for.
            wmOf = wmOfEl;
            dirOf = dirOfEl;
        }
        for (int el : elements()) {
            nome.Port.Cells cand = nome.Port.newCells();
            for (int i = 0; i < sheets.size(); i++) {
                nome.StyleSheet sh = sheets.get(i);
                layerArenas(sh.origin);
                nome.Cascade.ccCollectAs(cand, sh.rules, sh.decls, sh.sels,
                    nodes, attrs, text, sh.src, sh.toks, nome.Port.newCells(),
                    sh.owner, ords.get(sh.origin), sh.applies, el, docEl,
                    slotOf, reg, sh.tree, i, sh.origin, sh.ctx, want);
            }
            // THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing and
            // says something: an inline declaration wins its tier on the style
            // BIT rather than on the row index, so putting it where the index
            // most favours it is the arrangement that would hide a missing bit.
            Integer k = inlineOf.get(el);
            if (k != null) {
                nome.StyleSheet is = inline.get(k);
                nome.Cascade.ccInline(cand, is.rules, is.decls, is.at,
                                      sheets.size() + k, 0);
            }
            if (want >= 0) {
                // THE MODE AND THE DIRECTION ARE THE ELEMENT'S, and the fold
                // below is the only thing that reads them here.
                nome.Cascade.ccFoldLogical(cand,
                    wmOf.containsKey(el) ? wmOf.get(el) : 0,
                    dirOf.containsKey(el) ? dirOf.get(el) : 0);
                for (int row : props) {
                    int win = nome.Cascade.ccWinner(cand, row);
                    if (win >= 0) {
                        addTo(target, el, row, nome.Cascade.candAt(cand, win,
                            nome.Cascade.cfOrigin()), 1, win, cand);
                    }
                }
                continue;
            }
            // A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY WINNER
            // IS ASKED FOR, which is what lets `cc-beats` compare the two by
            // declaration order -- CSS Logical 4.1's rule, got for nothing. It
            // cannot run inside the cascade that produces `writing-mode`, so it
            // runs between the collect and the winners. D561.
            int parent = nome.Dom.nodeAt(nodes, el, nome.Dom.nfParent());
            int mode = wmOf.containsKey(parent) ? wmOf.get(parent) : 0;
            int dir = dirOf.containsKey(parent) ? dirOf.get(parent) : 0;
            int w = nome.Cascade.ccWinner(cand, wmRow);
            if (w >= 0) {
                mode = wmCode(candText(cand, w));
            }
            w = nome.Cascade.ccWinner(cand, dirRow);
            if (w >= 0) {
                dir = dirCode(candText(cand, w));
            }
            wmOf.put(el, mode);
            dirOf.put(el, dir);
            wmOfEl = wmOf;
            dirOfEl = dirOf;
            nome.Cascade.ccFoldLogical(cand, mode, dir);
            for (int row : props) {
                int win = nome.Cascade.ccWinner(cand, row);
                if (win >= 0) {
                    add(el, row, nome.Cascade.candAt(cand, win,
                        nome.Cascade.cfOrigin()), 1, win, cand);
                }
                for (int o = 0; o <= nome.Cascade.orAuthor(); o++) {
                    int wo = nome.Cascade.ccWinnerIn(cand, row, o);
                    if (wo >= 0) {
                        add(el, row, o, 0, wo, cand);
                    }
                }
                // AND EACH LAYER'S OWN WINNER, which is `revert-layer`'s the
                // way the origin's own winner is `revert`'s. A layer is a RANK,
                // so one row per layer is one row per distinct rank.
                for (int i = 0; i < nome.Cascade.candCount(cand); i++) {
                    if (nome.Cascade.candAt(cand, i, nome.Cascade.cfProp())
                            != row) {
                        continue;
                    }
                    int rank = nome.Cascade.candAt(cand, i,
                                                   nome.Cascade.cfRank());
                    if (nome.Cascade.ccWinnerAt(cand, row, rank) != i) {
                        continue;
                    }
                    add(el, row, nome.Cascade.candAt(cand, i,
                        nome.Cascade.cfOrigin()), 2, i, cand);
                }
            }
        }
        // A PSEUDO ARENA GETS NO INDEX, because nothing walks it: the index is
        // a chain for `cv-specified`'s inheritance walk, and what reads this
        // arena is `sv-find` with an empty index -- the scan, which is the same
        // answer by `sv-agree`'s own law.
        //
        // AND THE GUARD IS A COST GUARD AND NOT A CORRECTNESS ONE, which a
        // mutation said and is worth writing down: the line names the ELEMENT
        // arena and not `target`, so running it after a pseudo pass would
        // re-index the same rows and answer the same. What the guard saves is
        // the walk.
        if (want < 0) {
            nome.Computed.svIndex(style, styleIndex);
        }
    }

    /// A candidate's declaration text, which is what the two logical keywords
    /// are read from.
    private String candText(nome.Port.Cells cand, int w) {
        int which = nome.Cascade.candAt(cand, w, nome.Cascade.cfSheet());
        int decl = nome.Cascade.candAt(cand, w, nome.Cascade.cfDecl());
        return new String(declText(which, decl),
                          java.nio.charset.StandardCharsets.UTF_8);
    }

    /// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is the division
    /// D518 settled for a medium: a position typed by hand drifts when a table
    /// is reordered, a CSS keyword does not.
    private static int wmCode(String v) {
        String t = v.trim();
        if (t.equals("vertical-rl")) {
            return nome.Wm.wmVerticalRl();
        }
        if (t.equals("vertical-lr")) {
            return nome.Wm.wmVerticalLr();
        }
        if (t.equals("sideways-rl")) {
            return nome.Wm.wmSidewaysRl();
        }
        if (t.equals("sideways-lr")) {
            return nome.Wm.wmSidewaysLr();
        }
        return nome.Wm.wmHorizontalTb();
    }

    private static int dirCode(String v) {
        if (v.trim().equals("rtl")) {
            return nome.Wm.wmRtl();
        }
        return nome.Wm.wmLtr();
    }

    /// Every property key any sheet mentions, AND the `style` attributes --
    /// which is why they are built before this is asked (D577).
    ///
    /// Collecting only what is declared keeps the style arena the size of the
    /// stylesheets rather than the size of the property table times the
    /// document.
    private java.util.List<Integer> declaredProperties() {
        java.util.Set<Integer> seen = new java.util.HashSet<>();
        java.util.List<Integer> out = new java.util.ArrayList<>();
        java.util.List<nome.StyleSheet> all = new java.util.ArrayList<>();
        all.addAll(sheets);
        all.addAll(inline);
        for (nome.StyleSheet s : all) {
            int n = nome.Sheet.declCount(s.decls);
            for (int i = 0; i < n; i++) {
                int p = nome.Sheet.declAt(s.decls, i, nome.Sheet.dfProp());
                if (p == -1 || seen.contains(p)) {
                    continue;
                }
                seen.add(p);
                out.add(p);
            }
        }
        // AND EVERY PHYSICAL PROPERTY A DECLARED LOGICAL ONE CAN BECOME.
        //
        // `cc-fold-logical` rewrites a logical candidate onto its PHYSICAL row
        // before any winner is asked for, so `#c { margin-block-start: 5px }`
        // produces a candidate for `margin-top` -- and this list is what the
        // walk asks for. A sheet that declared only the logical name therefore
        // declared `margin-top` nowhere and the walk never asked. D598.
        //
        // ALL TEN COMBINATIONS AND NOT THE ELEMENT'S OWN, because this list is
        // built once for the whole document and the mode and direction are per
        // ELEMENT.
        for (int p : new java.util.ArrayList<>(out)) {
            int lg = nome.Logical.lgOfRow(p);
            if (lg < 0) {
                continue;
            }
            for (int mode = 0; mode < 5; mode++) {
                for (int dir = 0; dir < 2; dir++) {
                    int q = nome.Logical.lgPhysicalRow(lg, mode, dir);
                    if (q < 0 || seen.contains(q)) {
                        continue;
                    }
                    seen.add(q);
                    out.add(q);
                }
            }
        }
        return out;
    }

    private void add(int el, int row, int origin, int overall, int w,
                     nome.Port.Cells cand) {
        addTo(style, el, row, origin, overall, w, cand);
    }

    /// That, into the arena a caller names -- the document's own for the element
    /// cascade and a pseudo-element's for one of those.
    private void addTo(nome.Port.Cells into, int el, int row, int origin,
                       int overall, int w, nome.Port.Cells cand) {
        int which = nome.Cascade.candAt(cand, w, nome.Cascade.cfSheet());
        int decl = nome.Cascade.candAt(cand, w, nome.Cascade.cfDecl());
        nome.Computed.svAdd(into, el, row, origin, overall, which, decl,
                            wideOf(which, decl),
                            nome.Cascade.candAt(cand, w,
                                                nome.Cascade.cfRank()));
    }

    /// The sheet a candidate names, WHICH MAY BE A `style` ATTRIBUTE rather
    /// than a stylesheet: the candidates carry an index PAST THE END of the
    /// sheet list and this answers from the inline store. One number space, two
    /// kinds of thing, and one place that knows. D569.
    private nome.StyleSheet sheetAt(int which) {
        if (which < sheets.size()) {
            return sheets.get(which);
        }
        return inline.get(which - sheets.size());
    }

    private int wideOf(int which, int decl) {
        nome.StyleSheet s = sheetAt(which);
        return nome.Values.declWide(s.src, s.toks,
            nome.Sheet.declAt(s.decls, decl, nome.Sheet.dfValue()),
            nome.Sheet.declAt(s.decls, decl, nome.Sheet.dfValueEnd()),
            nome.Sheet.declAt(s.decls, decl, nome.Sheet.dfProp()));
    }

    /// One declaration's text, in BYTES -- which is what the substitution
    /// needs, since every offset kin gives back is a byte offset.
    byte[] declText(int which, int decl) {
        nome.StyleSheet s = sheetAt(which);
        int from = nome.Sheet.declAt(s.decls, decl, nome.Sheet.dfValue());
        int to = nome.Sheet.declAt(s.decls, decl, nome.Sheet.dfValueEnd());
        if (from >= to) {
            return new byte[0];
        }
        // EACH TOKEN'S OWN TEXT, joined by a space where two are not adjacent
        // (D924); see the Go host's `declText`.
        java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
        int prev = -1;
        for (int i = from; i < to; i += 3) {
            if (nome.Port.cellsAt(s.toks, i) >= 25) {
                continue;
            }
            int st = nome.Port.cellsAt(s.toks, i + 1);
            int en = st + nome.Port.cellsAt(s.toks, i + 2);
            if (prev >= 0 && st != prev) {
                out.write(' ');
            }
            out.write(s.src, st, en - st);
            prev = en;
        }
        byte[] all = out.toByteArray();
        return nome.Resolver.trim(nome.Resolver.slice(all, 0, all.length));
    }

    /// What `:defined` is asked against: what this engine has registered,
    /// UNIONED with what the document records (SPEC §2.0.1).
    ///
    /// BOTH HALVES ARE SPEC §2.0.1's, AND ONLY ONE OF THEM IS REACHABLE IN ONE
    /// PASS -- which a surviving mutation said and is worth writing down.
    /// Without the DOCUMENT's half, a tag some earlier pass defined stops being
    /// defined when a second engine that has no expander for it reads the
    /// document, and absence is meaningful (`x-card:not(:defined)`), so that is
    /// a visible change in rendering and not a detail: red.
    ///
    /// The ENGINE's half is a different matter. `:defined` is a selector on an
    /// ELEMENT, so a registered tag the document does not contain is never
    /// tested at all; and every element of a registered tag that the cascade CAN
    /// test has either been expanded by this run -- which RECORDS it, putting it
    /// in the document's half -- or was skipped because the document already
    /// recorded it, which puts it there too. Even an element inside a shadow root
    /// another expansion wrote is reached, because the fixpoint walks in. So
    /// dropping this half changes no answer in one pass, and the Go half's own
    /// comment (`without the engine's, a tag it registered and expanded still
    /// reads undefined`) is what recording made false.
    ///
    /// IT STAYS BECAUSE THE UNION IS THE SPECIFICATION'S and because the same
    /// `registryFor` drives the FIXPOINT, where it is very much reachable -- a
    /// registry interned into an arena of its own matches nothing there, which is
    /// red.
    private nome.Port.Cells definedRegistry(nome.Engine e) {
        nome.Port.Cells reg = e.registryFor(this);
        nome.Registry.regUnion(reg, text, recordedRegistry());
        return reg;
    }

    /// THE RUN THIS DOCUMENT IS BEING EXPANDED BY, or null outside one --
    /// which `ctx.expand` needs, because forcing an element means pushing it
    /// onto the SAME path the fixpoint is walking.
    nome.Engine.Run run;

    /// One outstanding thing, in the order it was acquired.
    private static final class Acquisition {
        final Object thing;
        boolean released;

        Acquisition(Object thing) {
            this.thing = thing;
        }
    }

    private final java.util.List<Acquisition> acquired =
        new java.util.ArrayList<>();

    /// A PSEUDO-ELEMENT'S CASCADE IS ITS OWN ARENA, one per code, built on
    /// demand and kept (D773).
    private final java.util.Map<Integer, nome.Port.Cells> pstyle =
        new java.util.HashMap<>();

    /// The writing mode and the direction the ELEMENT pass resolved, which a
    /// pseudo pass reads rather than resolving its own: a pseudo-element
    /// inherits both, and the logical fold needs them before any winner.
    private java.util.Map<Integer, Integer> wmOfEl = new java.util.HashMap<>();
    // The link rectangles the text pass found (D956); the Go host has the rest.
    nome.Port.Cells linkRows = nome.Port.newCells();
    private java.util.Map<Integer, Integer> dirOfEl =
        new java.util.HashMap<>();
    // THE FLOAT BANDS THE TEXT PASS BREAKS AGAINST (P3.13 S4): the previous
    // round's `rd-para-bands` rows, null before the first round has any. And
    // which paragraphs' block size was `auto` before the text pass first
    // wrote one, so a later pass -- banded lines are more lines -- can write
    // it again rather than mistake its own answer for the author's.
    nome.Port.Cells bands;
    java.util.Map<Integer, Boolean> autoBlock;

    /// Where `ctx.resource` fetches, made on first use.
    private nome.Resources expandRes;

    /// WHAT THE DOCUMENT ARRIVED WITH, taken once and then replaced (P7.1
    /// slice 5). Everything the staleness rule does depends on this being the
    /// comment the DOCUMENT carried and not the one the engine just prepended --
    /// and re-reading later would answer with the engine's own registry, which
    /// is the bug this exists to have fixed.
    private nome.Port.Cells was;

    /// Reads the document's own record and, when the engine prepended one,
    /// DETACHES it -- so the document carries exactly one registry comment and
    /// it is the one this run wrote.
    ///
    /// AND TWO OF THEM IS AN ERROR, which SPEC §2.0.1 says in as many words:
    /// two are two engines disagreeing about what the document was expanded
    /// under, and nome refuses rather than taking whichever was written first.
    void takeRecord(boolean prepended) {
        java.util.List<Integer> own = registryComments();
        if (prepended && !own.isEmpty()) {
            own = own.subList(1, own.size());
        }
        if (own.size() > 1) {
            StringBuilder found = new StringBuilder();
            for (int c : own) {
                if (found.length() > 0) {
                    found.append(" and ");
                }
                found.append("<!--")
                     .append(textAt(nome.Annot.commentAt(nodes, c),
                                    nome.Annot.commentLen(nodes, c)))
                     .append("-->");
            }
            throw new IllegalStateException("this document carries "
                + own.size() + " registry comments and a document may carry"
                + " one: " + found + ". Two of them is two engines disagreeing"
                + " about what the document was expanded under, and nome"
                + " refuses rather than taking whichever was written first.");
        }
        was = nome.Port.newCells();
        if (own.isEmpty()) {
            return;
        }
        int c = own.get(0);
        int at = nome.Annot.commentAt(nodes, c);
        int span = nome.Annot.commentLen(nodes, c);
        nome.Annot.readRegistry(was, nome.Port.newCells(), text,
            nome.Annot.payloadAt(text, at, span),
            nome.Annot.payloadLen(span));
        if (prepended) {
            nome.Dom.detach(nodes, c);
        }
    }

    /// Every `nome:registry` comment UNDER THE ROOT, in document order -- which
    /// is where the engine prepends one and where a document carries its own.
    private java.util.List<Integer> registryComments() {
        java.util.List<Integer> out = new java.util.ArrayList<>();
        for (int c = nome.Dom.firstChild(nodes, root); c >= 0;
             c = nome.Dom.nodeAt(nodes, c, nome.Dom.nfNext())) {
            if (nome.Annot.registryComment(nodes, text, c) == 1) {
                out.add(c);
            }
        }
        return out;
    }

    /// Whether a node is still in the tree -- which an expansion may change,
    /// because replacing a subtree orphans everything under it.
    boolean isLive(int n) {
        return nome.Expand.live(nodes, n, root) == 1;
    }

    /// Something from the provider. Null when none is registered.
    Object acquire(String key, Object options) {
        if (cfg.provider == null) {
            return null;
        }
        Object thing = cfg.provider.acquire(key, options);
        acquired.add(new Acquisition(thing));
        return thing;
    }

    /// One given back early, and a second release is a NO-OP.
    ///
    /// THE LAST MATCHING ACQUISITION, not the first: acquiring one key twice and
    /// releasing once should give back the later one, so that what is left
    /// outstanding is the one that was held longest.
    ///
    /// AND `same` IS IDENTITY AND NOT `equals`, because a thing is OPAQUE: two
    /// handles an embedder considers equal are still two acquisitions, and
    /// releasing one must not give back the other. Identity is the only answer
    /// that cannot be wrong here.
    void release(Object thing) {
        for (int i = acquired.size() - 1; i >= 0; i--) {
            Acquisition a = acquired.get(i);
            if (a.released || a.thing != thing) {
                continue;
            }
            a.released = true;
            cfg.provider.release(thing);
            return;
        }
    }

    /** How many acquisitions are still outstanding.
     * 
     * WORTH EXPOSING because the lifecycle is otherwise invisible from outside:
     * "every acquisition released by the time the run has ended" (SPEC 2.0.2) is
     * a claim a gate can only check by asking.
     */
    public int outstanding() {
        int n = 0;
        for (Acquisition a : acquired) {
            if (!a.released) {
                n++;
            }
        }
        return n;
    }

    /// Everything still outstanding, given back IN REVERSE ORDER -- SPEC
    /// §2.0.2, so an expander that forgets does not leak. Reverse because an
    /// acquisition made while another was held may depend on it, exactly as a
    /// stack of `finally`s does.
    void releaseAll() {
        for (int i = acquired.size() - 1; i >= 0; i--) {
            Acquisition a = acquired.get(i);
            if (a.released) {
                continue;
            }
            a.released = true;
            if (cfg.provider != null) {
                cfg.provider.release(a.thing);
            }
        }
        acquired.clear();
    }

    /// What an expander recorded on an element, out of the `nome:expanded`
    /// annotation where `apply-answer` put it -- as `{state, "1"}` or
    /// `{"", "0"}`.
    ///
    /// ABSENT IS NOT EMPTY, and the LENGTH cannot say which: a payload of length
    /// zero is exactly what an expander that recorded the empty string wrote.
    /// The span is where the difference lives.
    String[] recordedState(int el) {
        String[] none = new String[] {"", "0"};
        int n = nome.Annot.expandedAt(nodes, text, el);
        if (n < 0) {
            return none;
        }
        int at = nome.Annot.commentAt(nodes, n);
        int span = nome.Annot.commentLen(nodes, n);
        if (nome.Annot.hasPayload(span) != 1) {
            return none;
        }
        nome.Port.Cells out = nome.Port.newCells();
        if (nome.Annot.readPayload(out, text,
                nome.Annot.payloadAt(text, at, span),
                nome.Annot.payloadLen(span)) != 1) {
            return none;
        }
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < nome.Port.cellsLen(out); i++) {
            sb.appendCodePoint(nome.Port.cellsAt(out, i));
        }
        return new String[] { sb.toString(), "1" };
    }

    /// Where `ctx.resource` fetches: the config's resolvers over the document's
    /// base, made once.
    nome.Resources expandResources() {
        if (expandRes != null) {
            return expandRes;
        }
        nome.Resources res = new nome.Resources(baseURL());
        for (int i = 0; i < cfg.resolverScheme.size(); i++) {
            res.resolver(cfg.resolverScheme.get(i), cfg.resolverFn.get(i));
        }
        expandRes = res;
        return res;
    }

    /// How many registry comments the document carries. One is the only right
    /// answer for a document nome produced; SPEC §2.0.1 makes two an error.
    /// Exposed so a caller can check rather than trust.
    public int registryCount() {
        return nome.Annot.countRegistry(nodes, text, root);
    }

    /// PACKAGE-VISIBLE BECAUSE THE FIXPOINT IS THE ENGINE'S. `xd-next` is given
    /// what the document RECORDS as well as what the engine registers, and the
    /// loop that calls it lives in `Engine` -- which is the same split the Go
    /// half has, where the method is unexported and the package is one.
    nome.Port.Cells recordedRegistry() {
        if (was != null) {
            return was;
        }
        nome.Port.Cells was = nome.Port.newCells();
        nome.Port.Cells tmp = nome.Port.newCells();
        int rc = nome.Annot.firstRegistry(nodes, text, root);
        if (rc < 0) {
            return was;
        }
        int at = nome.Annot.commentAt(nodes, rc);
        int span = nome.Annot.commentLen(nodes, rc);
        nome.Annot.readRegistry(was, tmp, text,
            nome.Annot.payloadAt(text, at, span),
            nome.Annot.payloadLen(span));
        return was;
    }

    /// The substitution bound to this document's arenas.
    ///
    /// BUILT PER CALL rather than kept, because it closes over the style arena
    /// and the arena is rebuilt whenever the cascade runs. A kept one would
    /// answer against a document that no longer exists, which is the kind of
    /// staleness nothing would notice.
    private nome.Resolver resolver() {
        return resolverFor(style, styleIndex, nodes, cnames, ctext,
                           (which, decl) -> declText(which, decl), null);
    }

    /// A resolver over arenas a caller already has -- what a harness with its
    /// own stylesheet pipeline hands the cascade, and the reason the
    /// substitution takes its declaration reader as a callback.
    public static nome.Resolver resolverFor(nome.Port.Cells style,
                                            nome.Port.Cells styleIndex,
                                            nome.Port.Cells nodes,
                                            nome.Port.Cells cnames,
                                            nome.Port.Cells ctext,
                                            nome.Resolver.Text text,
                                            nome.Resolver.Coerce coerce) {
        return new nome.Resolver(style, styleIndex, nodes, cnames, ctext, text,
                                 coerce);
    }

    /// Whether a declaration's text contains a `var()` at all.
    public static boolean hasVar(String src) {
        return nome.Resolver.hasVar(
            src.getBytes(java.nio.charset.StandardCharsets.UTF_8));
    }

    /// The code `nome.selectors` gives a pseudo-element's name, and -1 for a
    /// name that is not one of the five it has.
    ///
    /// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's
    /// division for a medium and D561's for a writing mode: a number typed here
    /// would drift the moment the table was reordered, and a name does not.
    private static int pseudoCode(String name) {
        switch (name.trim().toLowerCase(java.util.Locale.ROOT)) {
            case "before": return nome.Selectors.psBefore();
            case "after": return nome.Selectors.psAfter();
            case "first-line": return nome.Selectors.psFirstLine();
            case "first-letter": return nome.Selectors.psFirstLetter();
            case "marker": return nome.Selectors.psMarker();
            default: return -1;
        }
    }

    /// The cascade's answer for one of an element's pseudo-elements, cascaded ON
    /// DEMAND and kept.
    ///
    /// NOT PUBLIC, because the arena is not the API: what an embedder asks is
    /// `pseudoWinner`, which is the one name the Go and Rust halves expose too.
    ///
    /// ON DEMAND, because which pseudo-elements a document has is not a question
    /// anything asks until something asks for one: a pass per code per document
    /// would be five cascades for the documents that use none.
    private nome.Port.Cells pseudoStyle(nome.Engine e, String pseudo) {
        int code = pseudoCode(pseudo);
        if (code < 0) {
            return null;
        }
        nome.Port.Cells kept = pstyle.get(code);
        if (kept != null) {
            return kept;
        }
        nome.Port.Cells made = nome.Port.newCells();
        cascadeAs(e, code, made);
        pstyle.put(code, made);
        return made;
    }

    /// WHAT THE CASCADE DECIDED for a property on one of an element's
    /// pseudo-elements: the winning declaration's own text, and "" when nothing
    /// declared it.
    ///
    /// THE CASCADE AND NOT THE VALUE, which is the difference `pseudoValue`
    /// carries one sentence of CSS further -- so `p { color: red }` contributes
    /// NOTHING here for that `p`'s `::before`. D776.
    public String pseudoWinner(nome.Engine e, int el, String pseudo,
                               String property) {
        nome.Port.Cells st = pseudoStyle(e, pseudo);
        if (st == null) {
            return "";
        }
        int row = propRow(property);
        if (row == NO_ROW) {
            return "";
        }
        int r = nome.Computed.svFind(st, nome.Port.newCells(), el, row, 0, 1);
        if (r < 0) {
            return "";
        }
        return new String(declText(
            nome.Computed.svAt(st, r, nome.Computed.vfSheet()),
            nome.Computed.svAt(st, r, nome.Computed.vfDecl())),
            java.nio.charset.StandardCharsets.UTF_8);
    }

    /// The COMPUTED value of a property on one of an element's pseudo-elements
    /// -- what the box that pseudo-element generates renders with.
    ///
    /// WHERE `pseudoWinner` ANSWERS THE CASCADE, THIS ANSWERS THE VALUE, and the
    /// difference is one sentence of CSS: a pseudo-element INHERITS FROM ITS
    /// ORIGINATING ELEMENT. So `p { color: red }` contributes nothing to that
    /// `p`'s `::before` cascade and the `::before` box still renders in red,
    /// because inheritance is the computed-value stage's and not the cascade's.
    /// D776.
    ///
    /// THE INHERITANCE IS ONE HOP INTO ANOTHER ARENA, which is the whole shape
    /// of this: what it inherits is not the parent's pseudo-element but the
    /// ELEMENT's own computed value. So the walk is not `cv-specified`'s -- that
    /// one walks `nodes` and would read an ANCESTOR's `::before` where this must
    /// read the element -- it is the pseudo's own row and then a hand-over.
    public String pseudoValue(nome.Engine e, int el, String pseudo,
                              String property) {
        int row = propRow(property);
        if (row == NO_ROW) {
            return "";
        }
        // A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE HAS NO VALUE TO ANSWER,
        // which is SPEC's rule for a name that is not a property applied to a
        // name that is not a pseudo-element: the answer for "there is no value"
        // is no text, and a sentinel would be a value. Without it `pseudoCode`
        // maps an unknown name to -1, which already means THE ELEMENT ITSELF,
        // and `::placeholder`'s `content` answered `normal`.
        if (pseudoCode(pseudo) < 0) {
            return "";
        }
        String[] r = pseudoResolve(e, el, pseudo, row, 0);
        if (r != null) {
            return r[0];
        }
        // THE GUARANTEED-INVALID VALUE IS EMPTY FOR A CUSTOM PROPERTY and the
        // initial value for every other, which is `value`'s own rule.
        if (nome.Custom.cpIsCustom(row) == 1) {
            return "";
        }
        return initialText(row);
    }

    /// That as the substitution sees it: the text, or null for no answer.
    ///
    /// FIVE ANSWERS AND EACH IS A SENTENCE. A pseudo-element's own winning
    /// declaration is its value; `initial` is the initial value; `inherit` is
    /// the ELEMENT's computed value; `unset` is one or the other by whether the
    /// property inherits; and `revert` rolls back within the pseudo-element's
    /// own arena, which `cv-specified` does -- with the answer FILTERED to rows
    /// of this element, because a row belonging to an ancestor is that
    /// ancestor's pseudo-element and not an origin below this one.
    ///
    /// AND NOTHING DECLARED IS THE SIXTH, which is the common case and the
    /// reason this exists: the property inherits or it does not.
    private String[] pseudoResolve(nome.Engine e, int el, String pseudo,
                                   int row, int depth) {
        if (depth > 32) {
            return null;
        }
        nome.Port.Cells st = pseudoStyle(e, pseudo);
        if (st == null) {
            return null;
        }
        int own = nome.Computed.svFind(st, nome.Port.newCells(), el, row, 0, 1);
        if (own < 0) {
            return inheritedInto(el, row, depth);
        }
        int wide = nome.Computed.svAt(st, own, nome.Computed.vfWide());
        if (wide == nome.Values.wkInitial()) {
            return initialInto(row);
        }
        if (wide == nome.Values.wkInherit()) {
            return outerValue(el, row, depth);
        }
        if (wide == nome.Values.wkUnset()) {
            return inheritedInto(el, row, depth);
        }
        if (wide == nome.Values.wkRevert()
                || wide == nome.Values.wkRevertLayer()) {
            // ROLLED BACK IN THE PSEUDO-ELEMENT'S OWN ARENA, and `cv-specified`
            // is that loop -- the origins, the layers and the order they fall
            // in.
            int r = nome.Computed.cvSpecified(st, nome.Port.newCells(), cnames,
                                              nodes, el, row);
            if (r >= 0 && nome.Computed.svAt(st, r, nome.Computed.vfEl()) == el
                    && r != own) {
                return pseudoText(e, el, pseudo, st, r, depth);
            }
            return inheritedInto(el, row, depth);
        }
        return pseudoText(e, el, pseudo, st, own, depth);
    }

    /// One row of a pseudo-element's arena as text, with every `var()` replaced.
    ///
    /// AND THE SUBSTITUTION READS THE PSEUDO-ELEMENT'S OWN CUSTOM PROPERTIES,
    /// which inherit from the element's: `--x` declared on the `::before` wins
    /// there, and one declared only on the element reaches it by the same
    /// hand-over every other inherited property takes. That is why the resolver
    /// this hands the substituter recurses HERE and not into `value`.
    private String[] pseudoText(nome.Engine e, int el, String pseudo,
                                nome.Port.Cells st, int r, int depth) {
        int prop = nome.Computed.svAt(st, r, nome.Computed.vfProp());
        byte[] raw = declText(nome.Computed.svAt(st, r, nome.Computed.vfSheet()),
                              nome.Computed.svAt(st, r, nome.Computed.vfDecl()));
        if (!nome.Resolver.hasVar(raw)) {
            return new String[] { new String(raw,
                java.nio.charset.StandardCharsets.UTF_8) };
        }
        nome.Resolver sub = resolverFor(st, nome.Port.newCells(), nodes, cnames,
            ctext, (which, decl) -> declText(which, decl), null);
        byte[] out = sub.substituteFor(el, raw, depth, (rw, dp) -> {
            String[] v = pseudoResolve(e, el, pseudo, rw, dp);
            return v == null ? null
                : v[0].getBytes(java.nio.charset.StandardCharsets.UTF_8);
        });
        if (out == null) {
            // AN INVALID SUBSTITUTION IS `unset`, which CSS Variables says in so
            // many words -- and `unset` on a pseudo-element is the HAND-OVER,
            // not the initial value: `p { color: red }` with
            // `p::before { color: var(--nope) }` renders the `::before` in RED.
            return inheritedInto(el, prop, depth);
        }
        // A SUBSTITUTED VALUE IS RE-CHECKED against its property's grammar,
        // which CSS Variables asks for in so many words -- and an invalid one is
        // `unset`, which for a pseudo-element is the hand-over.
        if (nome.Custom.cpIsCustom(prop) != 1
                && nome.Resolver.checkText(prop, out)
                   == nome.Values.vrInvalid()) {
            return inheritedInto(el, prop, depth);
        }
        return new String[] { new String(out,
            java.nio.charset.StandardCharsets.UTF_8) };
    }

    /// The hand-over: the ELEMENT's computed value where the property inherits,
    /// and the initial value where it does not.
    private String[] inheritedInto(int el, int prop, int depth) {
        if (nome.Custom.cpIsCustom(prop) == 1
                || nome.Propname.inherits(prop) == 1) {
            return outerValue(el, prop, depth);
        }
        return initialInto(prop);
    }

    /// The originating element's own computed value, which is what a
    /// pseudo-element inherits.
    private String[] outerValue(int el, int prop, int depth) {
        nome.Resolver.Resolved v = resolver().value(el, prop, depth);
        if (v.initial) {
            return initialInto(prop);
        }
        return new String[] { new String(v.text,
            java.nio.charset.StandardCharsets.UTF_8) };
    }

    /// A property's initial value, and the guaranteed-invalid one for a custom
    /// property nothing registered.
    private String[] initialInto(int prop) {
        if (nome.Custom.cpIsCustom(prop) == 1) {
            byte[] t = resolver().registeredInitial(prop);
            if (t == null) {
                return null;
            }
            return new String[] { new String(t,
                java.nio.charset.StandardCharsets.UTF_8) };
        }
        return new String[] { initialText(prop) };
    }

    /// The property table's own initial value, as text.
    private static String initialText(int prop) {
        int at = nome.Propname.initialAt(prop);
        int span = nome.Propname.initialLen(prop);
        byte[] b = new byte[span];
        for (int i = 0; i < span; i++) {
            b[i] = (byte) nome.Propname.initialChar(at + i);
        }
        return new String(b, java.nio.charset.StandardCharsets.UTF_8);
    }

    /// The computed value of a property on an element, as CSS text -- or the
    /// property's initial value when nothing declared it.
    ///
    /// A STRING, because a computed value is not one thing: a length is a
    /// number, a colour is four, a keyword is itself. Answering it as text is
    /// what every stage before layout actually wants.
    ///
    /// WITH `var()` GONE, which is what makes it a COMPUTED value rather than a
    /// declared one -- and no length coercion, for the reason `bb computed`
    /// gives: a registered `<length>` computes to an ABSOLUTE length, which
    /// wants a font-size chain this layer does not build.
    public String value(int el, String property) {
        int row = propRow(property);
        if (row == NO_ROW) {
            return "";
        }
        nome.Resolver.Resolved v = resolver().value(el, row, 0);
        if (!v.initial) {
            return new String(v.text,
                              java.nio.charset.StandardCharsets.UTF_8);
        }
        if (nome.Custom.cpIsCustom(row) == 1) {
            return "";
        }
        int at = nome.Propname.initialAt(row);
        int span = nome.Propname.initialLen(row);
        byte[] b = new byte[span];
        for (int i = 0; i < span; i++) {
            b[i] = (byte) nome.Propname.initialChar(at + i);
        }
        return new String(b, java.nio.charset.StandardCharsets.UTF_8);
    }

    /// What `propRow` answers for a name nothing knows.
    private static final int NO_ROW = -1 << 31;

    private int propRow(String property) {
        byte[] nb = property.getBytes(
            java.nio.charset.StandardCharsets.UTF_8);
        if (property.startsWith("--")) {
            int i = nome.Custom.cnFind(cnames, ctext, nb, 0, nb.length);
            if (i < 0) {
                return NO_ROW;
            }
            return nome.Custom.cpKey(i);
        }
        int r = nome.Propname.propertyRow(nb, 0, nb.length);
        if (r >= 0) {
            return r;
        }
        return NO_ROW;
    }

    // ------------------------------------------------------------------
    // P7.1's SLICE 4: SPEC §9.1's bundle.
    //
    // ONE SELF-CONTAINED VALUE that four targets can be handed and compared on,
    // which is what makes `one source, four languages` a claim rather than a
    // hope -- `bb identity` compares a whole serialized document, where
    // `bb check` compares a hash of many small probes. A probe agrees because
    // the function agrees; a document agrees only if every stage agreed in the
    // same order.
    // ------------------------------------------------------------------

    /// The document as SPEC §9.1's bundle.
    public String marshal() {
        StringBuilder sb = new StringBuilder();
        // THE ROWS ARE BUILT BEFORE THE HEADER, because the header states how
        // many sections follow and the images are not countable until they have
        // been deduplicated.
        java.util.List<nome.Image> imgs = new java.util.ArrayList<>();
        nome.Port.Cells imgAt = imageRows(imgs);
        int sections = 4 + 5 * (sheets.size() + inline.size())
                       + 2 * faces.size() + 2 * imgs.size() + 1;
        nome.Bundle.bnBegin(sb, sections);
        nome.Bundle.bnSection(sb, nome.Bundle.scNodes(), nodes);
        nome.Bundle.bnSection(sb, nome.Bundle.scAttrs(), attrs);
        nome.Bundle.bnSection(sb, nome.Bundle.scText(), text);
        nome.Bundle.bnSection(sb, nome.Bundle.scStyle(), style);
        // EACH SHEET'S SECTIONS TOGETHER AND IN THIS ORDER, because they are
        // told apart by order and nothing else -- and THE INLINE SHEETS AFTER
        // THEM, in the order `sheetAt` reads them, so that a style row's
        // `vf-sheet` indexes the bundle the way it indexes the engine. An
        // attribute is not a stylesheet, but the bundle is not the API: it is a
        // self-contained value, and a `which` that indexes nothing is a bundle
        // a reader cannot resolve. D576.
        java.util.List<nome.StyleSheet> all = new java.util.ArrayList<>();
        all.addAll(sheets);
        all.addAll(inline);
        for (nome.StyleSheet s : all) {
            nome.Port.Cells src = nome.Port.newCells();
            for (int i = 0; i < s.src.length; i++) {
                nome.Port.cellsPush(src, s.src[i] & 0xff);
            }
            nome.Bundle.bnSection(sb, nome.Bundle.scSource(), src);
            nome.Bundle.bnSection(sb, nome.Bundle.scToks(), s.toks);
            nome.Bundle.bnSection(sb, nome.Bundle.scRules(), s.rules);
            nome.Bundle.bnSection(sb, nome.Bundle.scDecls(), s.decls);
            nome.Bundle.bnSection(sb, nome.Bundle.scSels(), s.sels);
        }
        // AND EACH FACE'S TWO, together and in order for the same reason. What
        // the RULE said travels beside the bytes because neither half is in the
        // other: a font names itself in `name` and a page may declare it under
        // any family it likes.
        for (nome.Face f : faces) {
            nome.Bundle.bnSection(sb, nome.Bundle.scFace(), faceHead(f));
            nome.Port.Cells fb = nome.Port.newCells();
            for (int i = 0; i < f.sfnt.length; i++) {
                nome.Port.cellsPush(fb, f.sfnt[i] & 0xff);
            }
            nome.Bundle.bnSection(sb, nome.Bundle.scFont(), fb);
        }
        // THE IMAGES ONCE EACH AND THE PLACES POINTING AT THEM, because SPEC
        // §5.3 rule 7 makes two elements at one URL ONE image -- a bundle that
        // inlined an image per place would quietly undo the rule the resolve
        // phase exists to keep.
        for (nome.Image im : imgs) {
            nome.Bundle.bnSection(sb, nome.Bundle.scImage(), imageHead(im));
            nome.Port.Cells ib = nome.Port.newCells();
            for (int i = 0; i < im.bytes.length; i++) {
                nome.Port.cellsPush(ib, im.bytes[i] & 0xff);
            }
            nome.Bundle.bnSection(sb, nome.Bundle.scImagebytes(), ib);
        }
        nome.Bundle.bnSection(sb, nome.Bundle.scImageat(), imgAt);
        return sb.toString();
    }

    /// Every distinct image the resolve phase reached, and the places that name
    /// them as rows of six cells: which kind of place, the element, the property
    /// and index for a value, the image, the density.
    ///
    /// DISTINCT BY IDENTITY AND NOT BY URL, because identity is what rule 7
    /// actually made equal -- two places share an image or they do not, and the
    /// URL that produced it is not kept on the image to be compared.
    private nome.Port.Cells imageRows(java.util.List<nome.Image> imgs) {
        java.util.Map<nome.Image, Integer> idx =
            new java.util.IdentityHashMap<>();
        nome.Port.Cells at = nome.Port.newCells();
        java.util.List<Integer> els = new java.util.ArrayList<>(images.keySet());
        java.util.Collections.sort(els);
        for (int el : els) {
            nome.Image im = images.get(el);
            int ix = -1;
            if (im != null) {
                Integer seen = idx.get(im);
                if (seen == null) {
                    seen = imgs.size();
                    imgs.add(im);
                    idx.put(im, seen);
                }
                ix = seen;
            }
            nome.Port.cellsPush(at, 0);
            nome.Port.cellsPush(at, el);
            nome.Port.cellsPush(at, 0);
            nome.Port.cellsPush(at, 0);
            nome.Port.cellsPush(at, ix);
            Integer dens = imgDensity.get(el);
            nome.Port.cellsPush(at, dens == null ? 0 : dens);
        }
        // AND THE VALUE ROWS ARE SORTED BY (element, property, index,
        // pseudo-element), which the Go half does and this did not until
        // `bb identity` compared all four arms over a RESOLVED document (P7.3):
        // iterating the store gave MAP ORDER, so two hosts wrote the same six rows
        // in two orders and the bundles differed. D786's lesson one layer down --
        // a bundle is bytes that must be identical across four languages, and an
        // insertion order is not an order.
        java.util.List<String> ckeys =
            new java.util.ArrayList<>(cssImages.keySet());
        ckeys.sort((x, y) -> {
            String[] a = x.split(":");
            String[] b = y.split(":");
            for (int f = 0; f < 4; f++) {
                int c = Integer.compare(Integer.parseInt(a[f]),
                                        Integer.parseInt(b[f]));
                if (c != 0) {
                    return c;
                }
            }
            return 0;
        });
        for (String ckey : ckeys) {
            java.util.Map.Entry<String, nome.Image> en =
                new java.util.AbstractMap.SimpleEntry<>(ckey,
                    cssImages.get(ckey));
            String[] k = en.getKey().split(":");
            nome.Image im = en.getValue();
            int ix = -1;
            if (im != null) {
                Integer seen = idx.get(im);
                if (seen == null) {
                    seen = imgs.size();
                    imgs.add(im);
                    idx.put(im, seen);
                }
                ix = seen;
            }
            // 0 IS AN `<img>` ELEMENT, 1 IS A VALUE OF THE ELEMENT'S OWN, AND
            // `2 + code` IS ONE OF ITS PSEUDO-ELEMENTS' (D778): the kind cell
            // is where the fourth number travels, so a bundle carries an image
            // a `::before` named without the section growing a column.
            int pseudo = Integer.parseInt(k[3]);
            nome.Port.cellsPush(at, pseudo == 0 ? 1 : 2 + pseudo);
            nome.Port.cellsPush(at, Integer.parseInt(k[0]));
            nome.Port.cellsPush(at, Integer.parseInt(k[1]));
            nome.Port.cellsPush(at, Integer.parseInt(k[2]));
            nome.Port.cellsPush(at, ix);
            Integer dens = cssDensity.get(en.getKey());
            nome.Port.cellsPush(at, dens == null ? 0 : dens);
        }
        return at;
    }

    /// A face's family and container as one arena: each string a length and
    /// then its bytes, so the section describes itself.
    private static nome.Port.Cells faceHead(nome.Face f) {
        nome.Port.Cells c = nome.Port.newCells();
        for (String s : new String[] {f.family, f.kind}) {
            byte[] b = s.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.cellsPush(c, b.length);
            for (int i = 0; i < b.length; i++) {
                nome.Port.cellsPush(c, b[i] & 0xff);
            }
        }
        nome.Port.cellsPush(c, f.unitsPerEm);
        // AND ITS DESCRIPTORS AFTER (D898), last so an older bundle still reads.
        byte[] db = f.descr.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.cellsPush(c, db.length);
        for (int i = 0; i < db.length; i++) {
            nome.Port.cellsPush(c, db[i] & 0xff);
        }
        return c;
    }

    private static nome.Face faceFromHead(nome.Port.Cells c) {
        String[] out = new String[2];
        int at = 0;
        for (int k = 0; k < 2; k++) {
            if (at >= nome.Port.cellsLen(c)) {
                return null;
            }
            int n = nome.Port.cellsAt(c, at);
            at++;
            if (n < 0 || at + n > nome.Port.cellsLen(c)) {
                return null;
            }
            byte[] b = new byte[n];
            for (int i = 0; i < n; i++) {
                b[i] = (byte) nome.Port.cellsAt(c, at + i);
            }
            at += n;
            out[k] = new String(b, java.nio.charset.StandardCharsets.UTF_8);
        }
        if (at >= nome.Port.cellsLen(c)) {
            return null;
        }
        nome.Face f = new nome.Face();
        f.family = out[0];
        f.kind = out[1];
        f.unitsPerEm = nome.Port.cellsAt(c, at);
        f.descr = out[0];
        at++;
        if (at < nome.Port.cellsLen(c)) {
            int n = nome.Port.cellsAt(c, at);
            at++;
            if (n < 0 || at + n > nome.Port.cellsLen(c)) {
                return null;
            }
            byte[] b = new byte[n];
            for (int i = 0; i < n; i++) {
                b[i] = (byte) nome.Port.cellsAt(c, at + i);
            }
            f.descr = new String(b, java.nio.charset.StandardCharsets.UTF_8);
        }
        return f;
    }

    private static nome.Port.Cells imageHead(nome.Image im) {
        nome.Port.Cells c = nome.Port.newCells();
        nome.Port.cellsPush(c, im.width);
        nome.Port.cellsPush(c, im.height);
        byte[] b = im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8);
        nome.Port.cellsPush(c, b.length);
        for (int i = 0; i < b.length; i++) {
            nome.Port.cellsPush(c, b[i] & 0xff);
        }
        return c;
    }

    private static nome.Image imageFromHead(nome.Port.Cells c) {
        if (nome.Port.cellsLen(c) < 3) {
            return null;
        }
        int n = nome.Port.cellsAt(c, 2);
        if (n < 0 || 3 + n > nome.Port.cellsLen(c)) {
            return null;
        }
        byte[] b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) nome.Port.cellsAt(c, 3 + i);
        }
        nome.Image im = new nome.Image();
        im.width = nome.Port.cellsAt(c, 0);
        im.height = nome.Port.cellsAt(c, 1);
        im.kind = new String(b, java.nio.charset.StandardCharsets.UTF_8);
        return im;
    }

    /// A bundle read back, or null when the text is not one.
    ///
    /// THE ARENAS ARE RESTORED EXACTLY; what a host port owns is re-derived,
    /// which is SPEC §5's line -- and the only thing re-derived here is the
    /// style INDEX, which is a chain over the style arena and not a fact about
    /// the document.
    ///
    /// NULL AND NOT AN EXCEPTION, because a bundle that is not one is an
    /// ANSWER: the Go half returns an error value for the same reason, and a
    /// caller that wants to know asks.
    public static Document unmarshal(String text) {
        nome.Port.Cells in = nome.Port.newCells();
        for (String f : text.trim().split("\\s+")) {
            if (f.isEmpty()) {
                continue;
            }
            try {
                nome.Port.cellsPush(in, Integer.parseInt(f));
            } catch (NumberFormatException e) {
                return null;
            }
        }
        if (nome.Bundle.bnOk(in) != 1) {
            return null;
        }
        Document d = new Document(nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), 0, false,
            nome.Engine.newConfig());
        nome.Bundle.bnLoad(d.nodes, in, nome.Bundle.scNodes(), 0);
        nome.Bundle.bnLoad(d.attrs, in, nome.Bundle.scAttrs(), 0);
        nome.Bundle.bnLoad(d.text, in, nome.Bundle.scText(), 0);
        nome.Bundle.bnLoad(d.style, in, nome.Bundle.scStyle(), 0);
        nome.Computed.svIndex(d.style, d.styleIndex);
        for (int n = 0; n < nome.Bundle.bnCount(in, nome.Bundle.scSource());
             n++) {
            nome.Port.Cells src = nome.Port.newCells();
            nome.Bundle.bnLoad(src, in, nome.Bundle.scSource(), n);
            byte[] bytes = new byte[nome.Port.cellsLen(src)];
            for (int i = 0; i < bytes.length; i++) {
                bytes[i] = (byte) nome.Port.cellsAt(src, i);
            }
            nome.StyleSheet s = new nome.StyleSheet(bytes, 0, 0, false);
            nome.Bundle.bnLoad(s.toks, in, nome.Bundle.scToks(), n);
            nome.Bundle.bnLoad(s.rules, in, nome.Bundle.scRules(), n);
            nome.Bundle.bnLoad(s.decls, in, nome.Bundle.scDecls(), n);
            nome.Bundle.bnLoad(s.sels, in, nome.Bundle.scSels(), n);
            d.sheets.add(s);
        }
        // THE FACES ARE RESTORED RATHER THAN RE-DERIVED, which is SPEC §5's
        // line read the other way: re-deriving one would mean FETCHING its
        // `src` again, and the whole point of carrying the bytes is that the
        // machine reading the bundle may not be able to.
        for (int n = 0; n < nome.Bundle.bnCount(in, nome.Bundle.scFace());
             n++) {
            nome.Port.Cells head = nome.Port.newCells();
            nome.Bundle.bnLoad(head, in, nome.Bundle.scFace(), n);
            nome.Face f = faceFromHead(head);
            if (f == null) {
                return null;
            }
            nome.Port.Cells fb = nome.Port.newCells();
            nome.Bundle.bnLoad(fb, in, nome.Bundle.scFont(), n);
            f.sfnt = new byte[nome.Port.cellsLen(fb)];
            for (int i = 0; i < f.sfnt.length; i++) {
                f.sfnt[i] = (byte) nome.Port.cellsAt(fb, i);
            }
            d.faces.add(f);
        }
        // AND THE IMAGES, SHARING RESTORED: every place that pointed at one
        // image before the round trip points at ONE image after it, which is
        // SPEC §5.3 rule 7 surviving the bundle rather than being re-derived by
        // a second fetch a self-contained document cannot make.
        java.util.List<nome.Image> imgs = new java.util.ArrayList<>();
        for (int n = 0; n < nome.Bundle.bnCount(in, nome.Bundle.scImage());
             n++) {
            nome.Port.Cells head = nome.Port.newCells();
            nome.Bundle.bnLoad(head, in, nome.Bundle.scImage(), n);
            nome.Image im = imageFromHead(head);
            if (im == null) {
                return null;
            }
            nome.Port.Cells ib = nome.Port.newCells();
            nome.Bundle.bnLoad(ib, in, nome.Bundle.scImagebytes(), n);
            im.bytes = new byte[nome.Port.cellsLen(ib)];
            for (int i = 0; i < im.bytes.length; i++) {
                im.bytes[i] = (byte) nome.Port.cellsAt(ib, i);
            }
            imgs.add(im);
        }
        nome.Port.Cells at = nome.Port.newCells();
        nome.Bundle.bnLoad(at, in, nome.Bundle.scImageat(), 0);
        if (nome.Port.cellsLen(at) % 6 != 0) {
            return null;
        }
        for (int i = 0; i < nome.Port.cellsLen(at); i += 6) {
            int which = nome.Port.cellsAt(at, i);
            int el = nome.Port.cellsAt(at, i + 1);
            int prop = nome.Port.cellsAt(at, i + 2);
            int n = nome.Port.cellsAt(at, i + 3);
            int ix = nome.Port.cellsAt(at, i + 4);
            int dens = nome.Port.cellsAt(at, i + 5);
            nome.Image im = null;
            if (ix >= 0) {
                if (ix >= imgs.size()) {
                    return null;
                }
                im = imgs.get(ix);
            }
            if (which == 0) {
                d.images.put(el, im);
                d.imgDensity.put(el, dens);
                continue;
            }
            // AND `2 + code` IS A PSEUDO-ELEMENT'S VALUE (D778). A reader
            // that took every non-zero kind for the element's own would file it
            // under the element and hand the `::before` nothing.
            int pseudo = which >= 2 ? which - 2 : 0;
            String k = el + ":" + prop + ":" + n + ":" + pseudo;
            d.cssImages.put(k, im);
            d.cssDensity.put(k, dens);
        }
        return d;
    }

    /// What the document records about the registry it was expanded under, or
    /// "" for one that records nothing -- SPEC §2.0.1's staleness rule from
    /// the embedder's side.
/**
     * What the document records about THIS element's expansion: 0 for no
     * annotation, 1 for annotated with no payload, 2 for annotated with one.
     *
     * THREE AND NOT TWO: SPEC 2.0.1 makes an expander that recorded NOTHING
     * and one that recorded the EMPTY STRING different facts, and a length
     * cannot carry the difference because both are nought characters long.
     * `Annot.hasPayload` reads it off the SPAN, where the separating space
     * lives.
     *
     * ADDED FOR P7.4's DRIVER ARM. The record is a COMMENT node and the
     * element's first child, not an attribute, so the payload an expander
     * writes was invisible to every embedder in every host until an arm asked.
     */
    public int expanded(int el) {
        int a = nome.Annot.expandedAt(nodes, text, el);
        if (a < 0) return 0;
        if (nome.Annot.hasPayload(nome.Annot.commentLen(nodes, a)) == 0) return 1;
        return 2;
    }

    /**
     * The payload the element's `nome:expanded` annotation carries, or "" for
     * an element with no annotation OR one whose annotation has no payload.
     * `expanded` tells those apart.
     */
    public String expandedState(int el) {
        int a = nome.Annot.expandedAt(nodes, text, el);
        if (a < 0) return "";
        int at = nome.Annot.commentAt(nodes, a);
        int span = nome.Annot.commentLen(nodes, a);
        return textAt(nome.Annot.payloadAt(text, at, span),
                      nome.Annot.payloadLen(span));
    }

    /**
     * How many resource bytes this document has charged against SPEC 5.5's total.
     * 
     * WORTH EXPOSING for two reasons. An embedder reporting progress or accounting for
     * a budget wants it, and it is the only way a gate can SEE that the total is the
     * document's: a bound is enforced by a panic, so a test that the total is carried
     * between registries otherwise has to provoke a breach -- and the WASM arm cannot,
     * because that build has no environment to lower a limit through. A number that can
     * be printed is a claim that can be compared.
     */
    public long resourceBytes() {
        return resBytes;
    }

    /**
     * How many positions the last `resolve` left unfilled because a resolver
     * answered "not yet" (SPEC 5.3 rule 8). A caller that sees more than nought
     * supplies what was wanted and calls `resolve` again.
     *
     * ALWAYS NOUGHT FOR A RESOLVER THIS HOST WOULD WRITE, because Java can block
     * -- which is why `expand` does not look at it.
     */
    public int deferred() {
        return deferredCount;
    }

    public String registryComment() {
        int rc = nome.Annot.firstRegistry(nodes, text, root);
        if (rc < 0) return "";
        return textAt(nome.Annot.commentAt(nodes, rc),
                      nome.Annot.commentLen(nodes, rc));
    }
}
