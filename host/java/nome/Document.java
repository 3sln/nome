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
    final nome.Port.Cells limitCounters=nome.Port.newCells();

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
    /// The Prince names the bridge reported (B26, `prince-compat`):
    /// `nome.prince`'s record numbers, once each, in the order first met.
    final nome.Port.Cells pcseen = nome.Port.newCells();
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
    /** D1299: the DERIVED faces kin's {@code tfDerivePlan} asked for and
     * {@code viDerive} made, after {@code faces} in the face table; not
     * bundled. See the Go host's {@code deriveFaces}. */
    final java.util.List<nome.Face> derived = new java.util.ArrayList<>();
    /// The computed-text table `nome.usedtext` reads (D1034): interned texts,
    /// a start, a length and a writer per (node, slot), and the intern map;
    /// and `nome.usedlen`'s font sizes and lengths over it (D1038). Dropped
    /// when the cascade runs again.
    private final nome.Port.Bytes utb = nome.Port.newBytes();
    private byte[] utText = new byte[0];
    private final nome.Port.Cells utRows = nome.Port.newCells();
    private final nome.Port.Cells utSeen = nome.Port.newCells();
    /// D1405: the `@color-profile` table (`nome.colorprofile`), filled by
    /// `resolve` and read by the computed-text table and the PDF writer.
    private final nome.Port.Cells profiles = nome.Port.newCells();
    /** The document's {@code @color-profile} table (D1405), for the SVG painter (D1432). */
    nome.Port.Cells profileTable() { return profiles; }
    /// Every declaration's text, kept as each sheet is handed in
    /// (`cw-sheet-texts`, D1106) -- what `nome.substitute` reads.
    private final nome.Port.Bytes cdt = nome.Port.newBytes();
    private final nome.Port.Cells utSizes = nome.Port.newCells();
    // Kin's viewport arena (`nome.cssvalues`' `vp-set`, D1226).
    final nome.Port.Cells vp = nome.Port.newCells();
    private final nome.Port.Cells utLens = nome.Port.newCells();
    /// `nome.styleshare`'s four arenas over the table (D1091), then
    /// `su-fill`'s footer key (D1500).
    private final nome.Port.Cells[] utShare = {nome.Port.newCells(),
        nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
        nome.Port.newCells()};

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
        layerArenas(s.origin); nome.Port.Bytes out=nome.Port.newBytes();
        nome.Resolvesheet.rbBuild(s.src,out,s.rules,s.decls,s.sels,s.toks,s.owner,s.applies,cnames,ctext,lys.get(s.origin),lyText.get(s.origin),cfg.viewportWidth,cfg.viewportHeight,cfg.devicePixelRatio,cfg.rootFontSize,s.layer,utf8(s.media),pcseen);
        s.src=nome.Port.bytesBlob(out);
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
    public nome.StyleSheet addSheet(nome.Engine e, String src, int origin) { try (var scope = e.scope()) {
        nome.StyleSheet s = addSheetAt(
            src.getBytes(java.nio.charset.StandardCharsets.UTF_8), origin, 0);
        cascade(e);
        return s;
    }}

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

    // Native bindings for kin's suspended resolve program (SPEC 5.6).
    public int resolve(nome.Engine e) { return NomeException.guard(() -> { try (var scope = e.scope()) { return resolveTimed(e); } }); }
    private int resolveTimed(nome.Engine e) { nome.Executor was=nome.Port.installExecutor(e.executor); try { long started=System.nanoTime(); int result=resolveStage(e);nome.Limits.lkStage(System.nanoTime()-started); return result; } finally { nome.Port.installExecutor(was); } }
    private int resolveStage(nome.Engine e) {
        nome.Resources res = expandResources();
        res.chargeFrom(resBytes);
        nome.Port.Cells st=nome.Port.newCells(), cache=nome.Port.newCells(), rows=nome.Port.newCells(), pending=nome.Port.newCells(), svgSources=nome.Port.newCells();
        nome.Port.Bytes cached=nome.Port.newBytes(), names=nome.Port.newBytes(), url=nome.Port.newBytes();
        byte[] base=utf8(baseURL());
        java.util.List<byte[]> raw=new java.util.ArrayList<>();
        nome.Image im=null; nome.Face face=null; nome.Resources.Outcome fetched=null;
        nome.Resolveloop.rsBegin(st); deferredCount=0; nome.Port.cellsDrop(profiles,0);
        // D1506: every round appends the whole face table again (phase 10 walks every
        // face row from the first), so the table starts empty each round, as the
        // profiles do; a second round (wasm's deferred faces, an embedder's second
        // Resolve) otherwise appended a face twice and moved `/Nome<i>` and `/F<i>`.
        faces.clear(); derived.clear();
        try {
        while (true) {
            int cmd=nome.Resolveloop.rsNext(st,sheets.size(),rows,names,pending,url);
            if (cmd==nome.Resolveloop.rsDone()) break;
            int i=nome.Resolveloop.rsAt(st), result=0, handle=0;
            String u=rsString(url,0,nome.Port.bytesLen(url));
            if (cmd==nome.Resolveloop.rsSheet()) {
                nome.StyleSheet sh=sheets.get(i);
                nome.Resolveloop.rsPseudos(st,sh.rules,sh.sels);
                nome.Resolveloop.rsSheetInput(st,cache,cached,base,utf8(sh.href),utf8(sh.base),sh.loaded?1:0,sh.scanned?1:0,sh.layer,url);
                continue;
            } else if (cmd==nome.Resolveloop.rsFetchSheet() || cmd==nome.Resolveloop.rsFetchImage() || cmd==nome.Resolveloop.rsFetchObject() || cmd==nome.Resolveloop.rsFetchFace() || cmd==nome.Resolveloop.rsFetchProfile()) {
                fetched=res.get(u); result=fetched.kind; nome.Resolveloop.rsResourceBudget(cmd,result,fetched.bytes,limitCounters); handle=raw.size(); raw.add(fetched.bytes);
            } else if (cmd==nome.Resolveloop.rsBuildSheet()) {
                nome.StyleSheet sh=sheets.get(i); sh.src=fetched.bytes; sh.url=u;
                buildSheet(sh); sh.loaded=true; nome.Resolveloop.rsCacheSheet(st,cache,cached,nome.Port.bytesBlob(url));
            } else if (cmd==nome.Resolveloop.rsCloneSheet()) {
                nome.StyleSheet sh=new nome.StyleSheet(sheets.get(nome.Resolveloop.rsResult(st)));
                sh.chain.addAll(sheets.get(i).chain); sh.scanned=false; sh.url=u; sheets.set(i,sh);
            } else if (cmd==nome.Resolveloop.rsMarkSheet()) {
                sheets.get(i).loaded=true; sheets.get(i).scanned=true;
            } else if (cmd==nome.Resolveloop.rsImports()) {
                nome.StyleSheet sh=sheets.get(i); sh.scanned=true; layerArenas(sh.origin);
                nome.Port.Cells ir=nome.Port.newCells(); nome.Port.Bytes it=nome.Port.newBytes();
                byte[][] chain=new byte[sh.chain.size()][];
                for (int j=0;j<chain.length;j++) chain[j]=utf8(sh.chain.get(j));

                int n=nome.Resolveplan.rpImports(sh.src,sh.toks,sh.rules,utf8(sh.url),base,chain,sh.layer,lys.get(sh.origin),lyText.get(sh.origin),ir,it);
                java.util.List<nome.StyleSheet> made=new java.util.ArrayList<>();
                for(int j=0;j<n;j++) {
                    int b=j*nome.Resolveplan.rpImportStride(); nome.StyleSheet c=new nome.StyleSheet(new byte[0],sh.origin,sh.ctx,false);
                    c.tree=sh.tree; c.href=rsField(it,ir,b); c.base=rsField(it,ir,b+2); c.layer=nome.Port.cellsAt(ir,b+4); c.media=rsField(it,ir,b+5);
                    c.chain.addAll(sh.chain); if(nome.Port.cellsAt(ir,b+9)==1) c.chain.add(rsField(it,ir,b+7)); made.add(c);
                }
                sheets.addAll(i,made); nome.Resolveloop.rsImported(st,cache,n); continue;
            } else if (cmd==nome.Resolveloop.rsCascade()) {
                cascade(e);
            } else if (cmd==nome.Resolveloop.rsPlanImages()) {
                nome.Resolveloop.rsImagePlan(nodes,attrs,text,rsElements(),cfg.viewportWidth,cfg.viewportHeight,cfg.devicePixelRatio,cfg.rootFontSize,base,rows,names);
            } else if (cmd==nome.Resolveloop.rsLookupImage()) {
                im=imgByURL.get(u); result=im==null?0:1;
            } else if (cmd==nome.Resolveloop.rsLookupCss()) {
                int b=i*nome.Resolveloop.rsWantStride(); String k=key(nome.Port.cellsAt(rows,b),nome.Port.cellsAt(rows,b+1),nome.Port.cellsAt(rows,b+2),nome.Port.cellsAt(rows,b+3));
                result=cssImages.get(k)==im?1:0; handle=cssDensity.getOrDefault(k,-1);
            } else if (cmd==nome.Resolveloop.rsBatchImages()) {
                int n=nome.Port.cellsLen(pending)/nome.Resolveloop.rsTaskStride();
                java.util.List<Object> decoded=nome.Port.taskRun(n,j->decodeImage(e,raw.get(nome.Port.cellsAt(pending,j*nome.Resolveloop.rsTaskStride()+2)),utf8(rsField(names,pending,j*nome.Resolveloop.rsTaskStride())),nome.Resolveloop.rsStaticMode()));
                for(int j=0;j<n;j++) { int b=j*nome.Resolveloop.rsTaskStride(); nome.Image picture=(nome.Image)decoded.get(j); picture.bytes=raw.get(nome.Port.cellsAt(pending,b+2)); imgByURL.put(rsField(names,pending,b),picture); }
            } else if (cmd==nome.Resolveloop.rsDecodeImage()) {
                im=decodeImage(e,fetched.bytes,nome.Port.bytesBlob(url),nome.Resolveloop.rsDecodeMode(rows,i)); im.bytes=fetched.bytes; imgByURL.put(u,im);
            } else if (cmd==nome.Resolveloop.rsDiscoverImage()) {
                result=nome.Resolveloop.rsDiscoverAsset(im.info,im.bytes,nome.Port.bytesBlob(url),rows,names,i,svgSources);
            } else if (cmd==nome.Resolveloop.rsBuildInline()) {
                nome.Port.Cells info=nome.Port.newCells(); nome.Port.Bytes kind=nome.Port.newBytes();
                nome.Resolveloop.rsInlineAsset(nodes,attrs,text,rows,i,base,style,styleIndex,cnames,ctext,cdt,cw[3],cw[4],info,kind); im=bindImage(info,kind); imgByURL.put(u,im);
            } else if (cmd==nome.Resolveloop.rsLinkImages()) {
                for (nome.Image picture : imgByURL.values()) if (picture!=null) nome.Resolveloop.rsLinkAsset(picture.info,svgSources);
            } else if (cmd==nome.Resolveloop.rsAttachImage()) {
                int b=i*nome.Resolveloop.rsWantStride(); images.put(nome.Port.cellsAt(rows,b),im); imgDensity.put(nome.Port.cellsAt(rows,b),nome.Port.cellsAt(rows,b+4));
            } else if (cmd==nome.Resolveloop.rsAttachCss() || cmd==nome.Resolveloop.rsAttachCssDensity()) {
                int b=i*nome.Resolveloop.rsWantStride(); String k=key(nome.Port.cellsAt(rows,b),nome.Port.cellsAt(rows,b+1),nome.Port.cellsAt(rows,b+2),nome.Port.cellsAt(rows,b+3));
                cssImages.put(k,im); if(cmd==nome.Resolveloop.rsAttachCssDensity()) cssDensity.put(k,nome.Port.cellsAt(rows,b+4));
            } else if (cmd==nome.Resolveloop.rsPlanCss()) {
                byte[][] bases=new byte[sheets.size()][]; for(int j=0;j<bases.length;j++) bases[j]=utf8(sheets.get(j).url);
                int code=nome.Resolveloop.rsCode(st); nome.Port.Cells arena=code==0?style:pseudoStyleCode(e,code);
                nome.Resolveloop.rsCssPlan(st,style,styleIndex,nodes,rsElements(),cnames,ctext,cdt,cw[3],cw[4],arena,bases,base,cfg.devicePixelRatio,cfg.rootFontSize,cfg.viewportWidth,cfg.viewportHeight,rows,names,cw[8]==null?nome.Port.newCells():cw[8]);
            } else if (cmd==nome.Resolveloop.rsPlanObjects()) {
                nome.Resolveloop.rsObjectPlan(nodes,attrs,text,rsElements(),base,rows,names);
            } else if (cmd==nome.Resolveloop.rsLookupObject()) {
                Boolean v=objects.get(nome.Port.cellsAt(rows,i*nome.Resolveloop.rsWantStride())); result=v==null?-1:(v?1:0);
            } else if (cmd==nome.Resolveloop.rsStoreObject()) {
                objects.put(nome.Port.cellsAt(rows,i*nome.Resolveloop.rsWantStride()),nome.Resolveloop.rsResult(st)==1);
            } else if (cmd==nome.Resolveloop.rsPlanFonts()) {
                nome.StyleSheet sh=sheets.get(i); nome.Resolveloop.rsFontPlan(st,sh.loaded?1:0,sh.src==null?new byte[0]:sh.src,sh.toks,sh.rules,sh.decls,utf8(sh.url),base,rows,names);
            } else if (cmd==nome.Resolveloop.rsLookupFace()) {
                face=faceByURL.get(u); result=face==null?-1:(face.kind.isEmpty()?0:1);
            } else if (cmd==nome.Resolveloop.rsDecodeFace()) {
                nome.Port.Bytes sfnt=nome.Port.newBytes(), kind=nome.Port.newBytes(); result=nome.Resolveplan.rpFont(fetched.bytes,sfnt,kind);
                face=new nome.Face(); face.sfnt=result==nome.Resolveplan.rpFontRaw()?fetched.bytes:nome.Port.bytesBlob(sfnt); face.kind=rsString(kind,0,nome.Port.bytesLen(kind)); face.unitsPerEm=nome.Resolveplan.rpEm(face.sfnt,result); faceByURL.put(u,face);
            } else if (cmd==nome.Resolveloop.rsAppendFace()) {
                int b=i*nome.Resolveloop.rsFaceStride(); nome.Face f=new nome.Face(); f.sfnt=face.sfnt; f.kind=face.kind; f.unitsPerEm=face.unitsPerEm;
                f.family=rsField(names,rows,b+1); f.descr=rsField(names,rows,b+3); faces.add(f);
            } else if (cmd==nome.Resolveloop.rsPlanProfiles()) {
                nome.StyleSheet sh=sheets.get(i); nome.Resolveloop.rsProfilePlan(st,sh.src==null?new byte[0]:sh.src,sh.toks,sh.rules,sh.decls,utf8(sh.url),base,cdt,nodes,attrs,text,rows,names);
            } else if (cmd==nome.Resolveloop.rsStoreProfile()) {
                nome.Colorprofile.cpAdd(profiles,rows,names,i,fetched.bytes,0);
                nome.Port.bytesDrop(utb, 0); utText = new byte[0]; nome.Port.cellsDrop(utRows, 0);
                nome.Port.cellsDrop(utSeen, 0); nome.Port.cellsDrop(utSizes, 0); nome.Port.cellsDrop(utLens, 0);
            } else if (cmd==nome.Resolveloop.rsPendingFace()) {
                int b=i*nome.Resolveloop.rsFaceStride(); nome.Face f=new nome.Face();
                f.family=rsField(names,rows,b+1); f.descr=rsField(names,rows,b+3); f.url=u; f.pending=true; faces.add(f);
            }
            nome.Resolveloop.rsApply(st,rows,names,pending,result,handle); deferredCount=nome.Resolveloop.rsDeferred(st);
        }
        deferredCount=nome.Resolveloop.rsDeferred(st); disp=null; boxBuilt=false; resolved=true;
        return nome.Resolveloop.rsLoaded(st);
        } finally { resBytes=res.charged(); }
    }

    private nome.Port.Cells rsElements() {
        nome.Port.Cells out=nome.Port.newCells(); for(int el:elements()) nome.Port.cellsPush(out,el); return out;
    }
    private static byte[] utf8(String s) { return s.getBytes(java.nio.charset.StandardCharsets.UTF_8); }
    private static String rsString(nome.Port.Bytes text,int at,int n) { return new String(nome.Port.bytesBlob(text),at,n,java.nio.charset.StandardCharsets.UTF_8); }
    private static String rsField(nome.Port.Bytes text,nome.Port.Cells rows,int k) { return rsString(text,nome.Port.cellsAt(rows,k),nome.Port.cellsAt(rows,k+1)); }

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
    public int boxTree(nome.Engine e) { try (var scope = e.scope()) {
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
        // A multicol container's own text moves into an anonymous block (D1016).
        used();
        nome.Layoutfill.loWrapMulticol(boxes, boxKids, utText, utRows, utSizes, utLens,
            cfg.rootFontSize, nome.Port.newCells());
        boxBuilt = true;
        return boxRoot;
    }}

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
    /** Kin fills layout facts from DOM, styles and images. */
    public int layoutFacts(nome.Engine e, nome.Port.Cells facts,
                           nome.Port.Cells model) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Layoutfill.loLayoutFacts(boxes, boxKids, nodes, text, utText, utRows, utSizes, utLens,
            imageTable(), wmTable(), gridNames, gridText, nome.Port.newCells(), boxRoot,
            cfg.rootFontSize, facts, model);
    }}

    public int textPass(nome.Engine e, nome.Port.Cells facts,
            nome.Port.Cells model, nome.Port.Cells lines, nome.Port.Cells heights,
            nome.Port.Cells texts, nome.Port.Cells runs, nome.Port.Cells uni,
            nome.Port.Cells atomics, nome.Port.Cells intr, int inline, int dir) { try (var scope = e.scope()) {
        // R1: a pass that asked for a pending face runs again once filled;
        // its outputs are the caller's arenas, so they are emptied first.
        if (pendingFaces() == 0) return textPassOnce(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir);
        nome.Port.Cells[] outs = {facts, model, lines, heights, texts, runs, uni, atomics, intr};
        int[] marks = new int[outs.length];
        for (int k = 0; k < outs.length; k++) marks[k] = nome.Port.cellsLen(outs[k]);
        while (true) {
            long before = nome.Port.faceWants();
            int n = textPassOnce(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir);
            if (nome.Port.faceWants() == before || !refillFaces(before)) return n;
            for (int k = 0; k < outs.length; k++) nome.Port.cellsDrop(outs[k], marks[k]);
        }
    }}

    private int textPassOnce(nome.Engine e, nome.Port.Cells facts,
            nome.Port.Cells model, nome.Port.Cells lines, nome.Port.Cells heights,
            nome.Port.Cells texts, nome.Port.Cells runs, nome.Port.Cells uni,
            nome.Port.Cells atomics, nome.Port.Cells intr, int inline, int dir) {
        boxTree(e);
        if (autoBlock == null) {
            autoBlock = nome.Port.newCells();
        }
        used();
        deriveFaces();
        nome.Port.Cells fspan = nome.Port.newCells();
        byte[] fdesc = faceTable(fspan);
        return nome.Textpass.tpTextPass(boxes, boxKids, nodes, attrs, text, utText, utRows,
            utSizes, utLens, wmTable(), imageTable(), faceBlobs(), fdesc, fspan,
            facts, model, lines, heights, texts, runs, uni, atomics, intr,
            nome.Port.newCells(), autoBlock, linkRows, boxRoot, inline, dir,
            cfg.rootFontSize);
    }

    /** SPEC 5.6's face table (D1054): every face's descriptor text
     * concatenated, with a start and a length a face into it. */
    byte[] faceTable(nome.Port.Cells fspan) {
        java.io.ByteArrayOutputStream fdesc = new java.io.ByteArrayOutputStream();
        java.util.List<nome.Face> all = new java.util.ArrayList<>(faces);
        all.addAll(derived);
        for (nome.Face f : all) {
            byte[] d = f.descr.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.cellsPush(fspan, fdesc.size());
            nome.Port.cellsPush(fspan, d.length);
            fdesc.write(d, 0, d.length);
        }
        return fdesc.toByteArray();
    }

    /** The missing-glyph warning in words (D1299, {@code pj-missing-text}). */
    String missingText(nome.Port.Cells info) {
        nome.Port.Bytes msg = nome.Port.newBytes();
        nome.Projloop.pjMissingText(info, utText, utRows, msg);
        return new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** The missing characters as a pack request reads them (D1473, {@code pj-missing-wants}). */
    String missingWants(nome.Port.Cells info) {
        nome.Port.Bytes msg = nome.Port.newBytes();
        nome.Projloop.pjMissingWants(info, nodes, attrs, text, msg);
        return new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** The missing-dictionary warning (B15, {@code hr-missing}). */
    String missingHyphenation() {
        nome.Port.Bytes msg = nome.Port.newBytes();
        nome.Hyphenreg.hrMissing(nodes, attrs, text, utText, utRows, 0, msg);
        return new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** The Prince compatibility warning (B26, {@code pc-text}). */
    String princeCompat() {
        if (nome.Port.cellsLen(pcseen) == 0) return "";
        nome.Port.Bytes msg = nome.Port.newBytes();
        nome.Prince.pcText(pcseen, msg);
        return new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** The missing-word-list warning (B14/B15, {@code sr-missing}). */
    String missingSegmentation() {
        nome.Port.Bytes msg = nome.Port.newBytes();
        nome.Segreg.srMissing(nodes, text, msg);
        return new String(nome.Port.bytesBlob(msg), java.nio.charset.StandardCharsets.UTF_8);
    }

    /** And every face's sfnt, in the order they were declared. */
    byte[][] faceBlobs() {
        byte[][] fb = new byte[faces.size() + derived.size()][];
        for (int i = 0; i < faces.size(); i++) {
            fb[i] = faces.get(i).sfnt;
        }
        for (int i = 0; i < derived.size(); i++) {
            fb[faces.size() + i] = derived.get(i).sfnt;
        }
        return fb;
    }

    /** D1299: the derived faces the text asks for and the face table lacks,
     * planned and made by kin; the host appends. A plan that needs a pending
     * face fills them first. See the Go host's {@code deriveFaces}. */
    void deriveFaces() {
        for (int round = 0; round < 2; round++) {
            nome.Port.Cells fspan = nome.Port.newCells();
            byte[] fdesc = faceTable(fspan);
            nome.Port.Cells wants = nome.Port.newCells();
            int n = nome.Textfaces.tfDerivePlan(nodes, attrs, text, utText, utRows, utSizes,
                cfg.rootFontSize, faceBlobs(), fdesc, fspan, wants);
            if (n < 0) { fillFaces(); continue; }
            for (int at = 0; at < nome.Port.cellsLen(wants); ) {
                int base = nome.Port.cellsAt(wants, at), k = nome.Port.cellsAt(wants, at + 1);
                nome.Port.Cells key = nome.Port.newCells();
                for (int i = 0; i < k; i++) nome.Port.cellsPush(key, nome.Port.cellsAt(wants, at + 2 + i));
                at += 2 + k;
                nome.Face b = faces.get(base);
                nome.Port.Bytes out = nome.Port.newBytes();
                if (nome.Faceinstance.viDerive(b.sfnt, base, key, out) == 1) {
                    nome.Face f = new nome.Face();
                    f.family = b.family; f.descr = b.descr; f.kind = b.kind;
                    byte[] prefix = nome.Port.bytesBlob(out);
                    // The prefix kin wrote, then the base's own bytes.
                    f.sfnt = java.util.Arrays.copyOf(prefix, prefix.length + b.sfnt.length);
                    System.arraycopy(b.sfnt, 0, f.sfnt, prefix.length, b.sfnt.length);
                    f.unitsPerEm = b.unitsPerEm;
                    derived.add(f);
                }
            }
            return;
        }
    }

    /** SPEC 2.2's loop, {@code pjProject} (HK.4), over this document's tables:
     * the text, the rounds, the settle check and every placement. The Go
     * host's {@code Project} has the rest. */
    int projectLoop(nome.Port.Cells facts, nome.Port.Cells model,
            nome.Port.Cells brk, nome.Port.Cells frags,
            nome.Port.Cells placed, nome.Port.Cells windows, nome.Port.Cells texts,
            nome.Port.Cells runs, nome.Port.Cells uni, nome.Port.Cells out,
            nome.Port.Cells info, nome.Port.Cells geo, nome.Medium m) {
        if (autoBlock == null) {
            autoBlock = nome.Port.newCells();
        }
        used();
        deriveFaces();
        nome.Port.Cells fspan = nome.Port.newCells();
        byte[] fdesc = faceTable(fspan);
        nome.Port.Cells imgs=imageTable();
        nome.Port.Cells shapeKeys=nome.Port.newCells();
        nome.Projloop.pjProject(boxes, boxKids, nodes, attrs, text, utText, utRows,
            utSizes, utLens, wmTable(), imgs, faceBlobs(), fdesc, fspan, facts,
            model, brk, gridNames, gridText, autoBlock, linkRows, frags, placed,
            windows, texts, runs, uni, out, info, cw[8], cdt, cw[3], cw[4], pgen, pimg, gcx, style, styleIndex, cnames, ctext, geo, boxRoot, m.inline, m.firstRoom,
            m.nextRoom, m.mode, m.dir, cfg.rootFontSize, utShare[1], cfg.viewportWidth,
            cfg.viewportHeight, vp, cssImageTable(), shapeKeys, shapePictures(shapeKeys));
        return nome.Emitfile.efSvgRequest(imgs,cssImageTable());
    }

    /** {@code nome.layoutfill}'s {@code wmd} arena (SPEC 5.6): each node's
     * writing mode and direction as the cascade folded with them (D561). */
    private nome.Port.Cells wmTable() {
        nome.Cascadeloop.cwWmGrow(cw[6], nodes);
        return cw[6];
    }

    // The document's line-name arenas (D991); the Go host's `gridIdents`.
    private final nome.Port.Cells gridNames = nome.Port.newCells();
    private final nome.Port.Cells gridText = nome.Port.newCells();

    /** The box arena, for `Engine.project` -- package-private on purpose. */
    nome.Port.Cells boxesArena() { return boxes; }

    /** And the kid arena beside it. */
    nome.Port.Cells boxKidsArena() { return boxKids; }

    /** {@code nome.paintfill}'s {@code imgs} arena (SPEC 5.6): each node's
     * {@code imageOf}, -1 and -1 for none. */
    private nome.Port.Cells imageTable() {
        nome.Port.Cells imgs=nome.Port.newCells();
        used();
        nome.Resolveplan.rpNaturalBegin(imgs,nome.Dom.nodeCount(nodes));
        for (java.util.Map.Entry<Integer,nome.Image> entry:images.entrySet()) {
            int el=entry.getKey(); nome.Image im=entry.getValue(); if (im==null) continue;
            nome.Resolveplan.rpNatural(im.info,im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8),imgDensity.getOrDefault(el,0),el,utText,utRows,imgs);
        }
        return imgs;
    }

    /** {@code nome.paintfill}'s {@code bgx}, {@code bgl} and {@code bgn}
     * arenas (SPEC 5.6), which {@code pfLayerTables} builds from the table and
     * {@code cssImageTable}. */
    private nome.Port.Cells[] layerTables() {
        used();
        nome.Port.Cells bgx = nome.Port.newCells();
        nome.Port.Cells bgl = nome.Port.newCells();
        nome.Port.Cells bgn = nome.Port.newCells();
        nome.Paintfill.pfLayerTables(nodes, utText, utRows, cssImageTable(), bgx, bgl, bgn);
        return new nome.Port.Cells[] {bgx, bgl, bgn};
    }

    /** {@code nome.paintfill}'s {@code cimg} arena (SPEC 5.6): every picture
     * the resolve phase fetched for a computed value, by its key, with its
     * natural size after its density (-1 and -1 for bytes no codec reads). */
    private nome.Port.Cells cssImageTable() {
        nome.Port.Cells out=nome.Port.newCells();
        used();
        for (java.util.Map.Entry<String,nome.Image> en:cssImages.entrySet()) {
            String[] k=en.getKey().split(":"); nome.Image im=en.getValue(); Integer density=cssDensity.get(en.getKey());
            nome.Resolveplan.rpCssNatural(im==null?nome.Port.newCells():im.info,
                im==null?new byte[0]:im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8),
                Integer.parseInt(k[0]),Integer.parseInt(k[1]),Integer.parseInt(k[2]),Integer.parseInt(k[3]),density==null?0:density,utText,utRows,out);
        }
        return out;
    }

    /** {@code pjFloatShapes}' {@code skeys} and {@code spics} (D1413): each
     * element's fetched {@code shape-outside} picture as emission binds
     * pictures -- its kind, bytes and vector source -- in element order.
     * Kin decodes it. */
    private byte[][] shapePictures(nome.Port.Cells keys) {
        int prop=nome.Projloop.pjShapeProp();
        java.util.TreeMap<Integer,nome.Image> found=new java.util.TreeMap<>();
        for (java.util.Map.Entry<String,nome.Image> en:cssImages.entrySet()) {
            String[] k=en.getKey().split(":");
            if (en.getValue()!=null && Integer.parseInt(k[1])==prop && Integer.parseInt(k[2])==0 && Integer.parseInt(k[3])==0)
                found.put(Integer.parseInt(k[0]),en.getValue());
        }
        byte[][] out=new byte[found.size()*3][];
        int i=0;
        for (java.util.Map.Entry<Integer,nome.Image> en:found.entrySet()) {
            nome.Image im=en.getValue();
            nome.Port.cellsPush(keys,en.getKey());
            nome.Port.Bytes vector=nome.Port.newBytes();
            nome.Resolveplan.rpVector(im.info,vector);
            out[i*3]=im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            out[i*3+1]=im.bytes;
            out[i*3+2]=nome.Port.bytesBlob(vector);
            i++;
        }
        return out;
    }

    /** D1494's rule for the staged API: {@code resolve} is what prepares a document's
     *  pictures, so a document never resolved emits none of its img, inline svg or
     *  object pictures (under PDF/UA, a Figure refusal that says the svg has no
     *  alternative when it has one). {@code Engine.render} always resolves; a caller
     *  that skipped it is told, by name. A document with no such element emits
     *  unresolved as before. */
    void requireResolved() {
        if (resolved) return;
        // D1565: kin's count (`rs-picture-elements`), an embed, a video poster
        // and an image input among them.
        int n = nome.Resolveloop.rsPictureElements(nodes, attrs, text);
        if (n > 0) throw new IllegalStateException("resolve-required: this document was never resolved, so its " + n + " picture elements (img, svg, and an object, embed, video poster or image input naming one) are not prepared and the PDF would leave them out: call Resolve on the document before Project and Emit");
    }

    byte[][] emissionPictures(nome.Engine e, nome.Port.Cells keys, nome.Port.Cells geo) {
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        nome.Emitfile.efPictureKeys(boxes, nodes, utText, utRows, imageTable(), pgen, lt[0], lt[2], geo, keys);
        byte[][] out = new byte[nome.Port.cellsLen(keys) / 3 * 3][];
        for (int i = 0; i < out.length / 3; i++) {
            int el = nome.Port.cellsAt(keys, i * 3), prop = nome.Port.cellsAt(keys, i * 3 + 1), n = nome.Port.cellsAt(keys, i * 3 + 2);
            nome.Image im = prop < 0 ? images.get(el) : cssImages.get(key(el, prop, n, 0));
            out[i * 3] = im == null ? new byte[0] : im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            out[i * 3 + 1] = im == null ? new byte[0] : im.bytes;
            nome.Port.Bytes vector=nome.Port.newBytes();
            if (im!=null) nome.Resolveplan.rpVector(im.info,vector);
            out[i * 3 + 2]=nome.Port.bytesBlob(vector);
        }
        return out;
    }

    void emitFile(nome.Projection p, nome.Projection.PaintInputs paint, byte[][] pictures, int bgBase, nome.Port.Cells out, nome.Port.Cells job) {
        if (nome.Port.cellsLen(profiles) > 0) {
            // D1405: the document's profiles ride in its own copy of the job.
            nome.Port.Cells own = nome.Port.newCells();
            nome.Pdfjob.jbWithProfiles(job, profiles, own);
            job = own;
        }
        p.emitFile(paint, pictures, bgBase, faceBlobs(), boxes, nodes, attrs, text, utText, utRows,
            baseURL().getBytes(java.nio.charset.StandardCharsets.UTF_8), linkRows, out, limitCounters, cw[8], job,
            boxKids, pgen, gcx);
    }

    /** The paint inputs every page reads, {@code epPaintInputs} (HK.4): the
     * order with its opacity groups and the paint arenas, over this
     * document's tables and a projection's placements and text rows. */
    /** ... and answers how many background pictures the document's boxes
     * have ({@code pfBgPictures}), which the page images' ids follow (B23). */
    int paintInputs(nome.Engine e, nome.Port.Cells frags, nome.Port.Cells placed, nome.Port.Cells texts,
            nome.Port.Cells steps, nome.Port.Cells colours, nome.Port.Cells borders,
            nome.Port.Cells radii, nome.Port.Cells images, nome.Port.Cells lattice,
            nome.Port.Cells index, nome.Port.Cells tags, nome.Port.Cells geo, int mode, nome.Medium m) {
        media(e, m);
        nome.Projloop.pjUseViewport(vp, geo, mode);
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        nome.Port.Cells fspan = nome.Port.newCells();
        nome.Emitloop.epTablePaintInputs(boxes, boxKids, nodes, utText, utRows, utSizes,
            utLens, imageTable(), lt[0], lt[1], placed, texts, steps, colours,
            borders, radii, images, lattice, index, cfg.rootFontSize,
            cfg.viewportWidth, cfg.viewportHeight, vp, attrs, text, tags, frags,
            faceBlobs(), faceTable(fspan), fspan, filterAssets());
        return nome.Paintfill.pfBgPictures(boxes, lt[0], lt[2], nome.Port.newCells());
    }

    /** The inline SVGs' assets an HTML element's url() filter may draw a
     * fetched feImage raster from (D1432), only when some feImage names one;
     * in element order. */
    byte[][] filterAssets() {
        if (nome.Htmlfilter.hlWantsAssets(nodes, attrs, text) == 0) return new byte[0][];
        java.util.List<Integer> els = new java.util.ArrayList<>();
        for (java.util.Map.Entry<Integer, nome.Image> en : images.entrySet()) {
            if (en.getValue() != null && "svg".equals(en.getValue().kind)) els.add(en.getKey());
        }
        java.util.Collections.sort(els);
        java.util.List<byte[]> out = new java.util.ArrayList<>();
        for (int el : els) {
            nome.Port.Bytes v = nome.Port.newBytes();
            nome.Resolveplan.rpVector(images.get(el).info, v);
            byte[] b = nome.Port.bytesBlob(v);
            if (b.length > 0) out.add(b);
        }
        return out.toArray(new byte[0][]);
    }

    /** {@code nome.paint}'s box arena: {@code pfPaintBoxes} (HK.2). */
    public int paintBoxes(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Paintfill.pfPaintBoxes(boxes, boxKids, nodes, utText, utRows,
            utLens, imageTable(), out);
    }}

    /** {@code nome.dlbuild}'s colour arena: {@code pfBackgrounds} (HK.2). */
    public int backgrounds(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Paintfill.pfBackgrounds(boxes, nodes, utText, utRows, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), out);
    }}

    /** {@code nome.dlbuild}'s image arena: {@code pfImages} (HK.2). */
    public int images(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Paintfill.pfImages(boxes, nodes, utText, utRows, utSizes, utLens,
            imageTable(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), cfg.rootFontSize, nome.Cssvalues.vpWidth(vp, cfg.viewportWidth), nome.Cssvalues.vpHeight(vp, cfg.viewportHeight), out);
    }}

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

    /** {@code nome.dlbuild}'s background-image arena: {@code pfLattices}
     * (HK.2). */
    public int lattices(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        return nome.Paintfill.pfLattices(boxes, utText, utRows, utSizes, utLens, lt[0], lt[1],
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), cfg.rootFontSize,
            nome.Cssvalues.vpWidth(vp, cfg.viewportWidth), nome.Cssvalues.vpHeight(vp, cfg.viewportHeight), out);
    }}

    /** {@code nome.dlbuild}'s radii arena: {@code pfRadii} (HK.2). */
    public int radii(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Paintfill.pfRadii(boxes, nodes, utText, utRows, utSizes, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            cfg.rootFontSize, nome.Cssvalues.vpWidth(vp, cfg.viewportWidth), nome.Cssvalues.vpHeight(vp, cfg.viewportHeight), out);
    }}

    /** {@code nome.dlbuild}'s border arena: {@code pfBorders} (HK.2). */
    public int borders(nome.Engine e, nome.Port.Cells out) { try (var scope = e.scope()) {
        boxTree(e);
        used();
        return nome.Paintfill.pfBorders(boxes, nodes, utText, utRows, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), out);
    }}

    /** How many boxes the tree has. */
    public int boxCount(nome.Engine e) { try (var scope = e.scope()) {
        boxTree(e);
        return nome.Boxtree.bxCount(boxes);
    }}

    /** One field of one box -- `Boxtree.bf*` names them. */
    public int boxAt(nome.Engine e, int box, int field) { try (var scope = e.scope()) {
        boxTree(e);
        return nome.Boxtree.bxAt(boxes, box, field);
    }}

    /** The `i`th child of a box, by its position in that contiguous run. */
    public int boxKid(nome.Engine e, int box, int i) { try (var scope = e.scope()) {
        boxTree(e);
        return nome.Port.cellsAt(boxKids,
            nome.Boxtree.bxAt(boxes, box, nome.Boxtree.bfFirst()) + i);
    }}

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
        fillFaces();
        nome.Face f = faces.get(i);
        return new String[] {f.family, Integer.toString(f.unitsPerEm), f.kind};
    }

    /// The sfnt of the ith face, which is what stage 2 shapes with.
    public byte[] faceBytes(int i) {
        if (i < 0 || i >= faces.size()) {
            return new byte[0];
        }
        fillFaces();
        return faces.get(i).sfnt;
    }

    /// How many faces resolve left pending (R1, D1286) and nothing has filled.
    public int pendingFaces() {
        int n = 0;
        for (nome.Face f : faces) if (f.pending) n++;
        return n;
    }

    /// Every pending face fetched, in order, through the resolve stage's own
    /// registry and charge, and unwrapped as `rs-decode-face` does. Indices
    /// do not move. Unit lengths read faces, so they are measured again.
    void fillFaces() { fillWanted(-1); }

    /// After a stage asked for pending faces (the want count moved past
    /// `before`): the faces it asked for (B21), or every pending face when
    /// the wants name none still pending. Whether anything was filled.
    boolean refillFaces(long before) { return fillWanted(before) || fillWanted(-1); }

    /// The pending faces asked for after the want count was `since` (-1:
    /// every one). A face never asked for stays pending: no answer of the
    /// stage read it, so its answer is the one every face filled gives.
    boolean fillWanted(long since) {
        if (pendingFaces() == 0) return false;
        boolean filled = false;
        nome.Resources res = expandResources();
        res.chargeFrom(resBytes);
        try {
            for (int i = 0; i < faces.size(); i++) {
                nome.Face f = faces.get(i);
                // A bundled face is filled asked or not; an optional pack's only when asked.
                if (!f.pending || (since >= 0 && !nome.Port.faceWantedSince(i, since)
                        && nome.Bundledfonts.bfId(f.url.getBytes(java.nio.charset.StandardCharsets.UTF_8)) >= nome.Bundledfonts.bfCount())) continue;
                filled = true;
                f.pending = false;
                nome.Resources.Outcome fetched = res.get(f.url);
                if (fetched.kind != 0) continue;
                nome.Port.Bytes sfnt = nome.Port.newBytes(), kind = nome.Port.newBytes();
                int result = nome.Resolveplan.rpFont(fetched.bytes, sfnt, kind);
                f.sfnt = result == nome.Resolveplan.rpFontRaw() ? fetched.bytes : nome.Port.bytesBlob(sfnt);
                f.kind = rsString(kind, 0, nome.Port.bytesLen(kind));
                f.unitsPerEm = nome.Resolveplan.rpEm(f.sfnt, result);
            }
        } finally { resBytes = res.charged(); }
        if (filled) { nome.Port.cellsDrop(utSizes, 0); nome.Port.cellsDrop(utLens, 0); }
        return filled;
    }

    // --- THE ELEMENT'S OWN IMAGE (P7.1 slice 3, third half) ----------------

    /// Every `<img>`'s picture, fetched -- HTML's `select an image source` for
    /// the reference and this phase for the bytes.

    private static nome.Image bindImage(nome.Port.Cells info,nome.Port.Bytes kind) {
        nome.Image im=new nome.Image(); im.info=info; im.width=nome.Port.cellsAt(info,0); im.height=nome.Port.cellsAt(info,1); im.kind=rsString(kind,0,nome.Port.bytesLen(kind)); return im;
    }
    private static nome.Image decodeImage(nome.Engine e,byte[] b,byte[] identity,int mode) {
        nome.Port.Cells info=nome.Port.newCells(); nome.Port.Bytes kind=nome.Port.newBytes();
        synchronized(e.svgCache) {nome.Resolveplan.rpImageCached(b,identity,identity,mode,e.svgCache,info,kind);}
        return bindImage(info,kind);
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

    /// The image store's key, which is four numbers because the question has
    /// four dimensions: the element, the property, WHICH image of that value,
    /// and which PSEUDO-ELEMENT (D778) -- 0 being the element's own.
    private static String key(int el, int prop, int n, int code) {
        return el + ":" + prop + ":" + n + ":" + code;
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
    public nome.Port.Cells generated(nome.Engine e) { try (var scope = e.scope()) {
        if (pgen != null) {
            return pgen;
        }
        used();
        nome.Port.Cells out = nome.Port.newCells();
        nome.Generated.gnGenerate(style, styleIndex, nodes, cnames, ctext, cdt,
            cw[3], cw[4], cw[0], cw[1], cw[2], cw[5], cw[7], cw[6], utText, utRows,
            attrs, cssImageTable(), text, out, pimg, gcx, cw[8]==null?nome.Port.newCells():cw[8]);
        nome.Port.Cells keys = nome.Port.newCells();
        for (int i=0,n=nome.Generated.gnImageKeys(nodes,text,pimg,keys); i<n; i++) {
            int a=i*nome.Generated.gnImageKeyStride(), node=nome.Port.cellsAt(keys,a);
            String k=key(nome.Port.cellsAt(keys,a+1),nome.Port.cellsAt(keys,a+2),nome.Port.cellsAt(keys,a+3),nome.Port.cellsAt(keys,a+4));
            images.put(node,cssImages.get(k)); imgDensity.put(node,cssDensity.getOrDefault(k,0));
        }
        pgen = out;
        return out;
    }}

    /** {@code nome.display}'s arena: {@code loDisplay} (HK.2), over the resolve
     * phase's {@code res} table (SPEC 5.6) and the content pass's image nodes. */
    public nome.Port.Cells display(nome.Engine e) { try (var scope = e.scope()) {
        if (disp != null) {
            return disp;
        }
        generated(e);
        used();
        nome.Port.Cells res = nome.Port.newCells();
        for (int el = 0; el < nome.Dom.nodeCount(nodes); el++) {
            int v = images.containsKey(el) ? 1 : 0;
            Boolean got = objects.get(el);
            if (got != null) {
                v += got ? 2 : 4;
            }
            nome.Port.cellsPush(res, v);
        }
        nome.Port.Cells out = nome.Port.newCells();
        nome.Layoutfill.loDisplay(nodes, attrs, text, utText, utRows, res, resolved ? 1 : 0,
            root, pimg, nome.Port.newCells(), nome.Port.newCells(), out);
        disp = out;
        return disp;
    }}

    /// The nodes an image `content` item made (`gn-generate`'s), so `display`
    /// can say they are replaced.
    private final nome.Port.Cells pimg = nome.Port.newCells();
    private final nome.Port.Cells gcx = nome.Port.newCells();

    private static int atDensity(int px,int den) { return nome.Resolveplan.rpDensity(px,den); }

    /** Marks every sheet again against {@code m}'s page box ({@code rbMark},
     * D1227) and cascades again when an answer moved; see the Go host. */
    void media(nome.Engine e, nome.Medium m) {
        int moved = 0;
        for (nome.StyleSheet s : sheets) {
            moved |= nome.Resolvesheet.rbMark(s.applies, s.rules, s.src, s.toks, utf8(s.media), m.inline, m.firstRoom, m.mode, cfg.devicePixelRatio, cfg.rootFontSize);
        }
        if (moved == 1) { cascade(e); disp = null; pgen = null; boxBuilt = false; }
    }

    /// THE CASCADE: `nome.cascadeloop` (HK.6) over each sheet, then each
    /// `style` attribute -- and what the last cascade made dropped, the
    /// pseudo-elements' arenas with it (D778). The Go half has why.
    void cascade(nome.Engine e) {
        cascadeOnce(e);
        // B24 (D1400): a `style()` container query reads the last cascade's
        // computed values (`nome.cqstyle`); the Go half has why.
        for (int round = 0; round < nome.Cq.cqRounds(); round++) {
            nome.Port.Cells want = nome.Port.newCells();
            for (nome.StyleSheet s : sheets)
                if (nome.Cq.cqAny(s.applies) == 1)
                    nome.Cq.cqStyleWant(want, s.rules, s.src, s.toks, cnames, ctext);
            if (nome.Port.cellsLen(want) == 0 || nome.Cqstyle.csStyleMeasure(cq, want,
                    style, styleIndex, nodes, cnames, ctext, cdt, cw[3], cw[4]) == 0)
                return;
            cascadeOnce(e);
        }
    }

    void cascadeOnce(nome.Engine e) {
        pstyle.clear();
        nome.Port.bytesDrop(utb, 0);
        utText = new byte[0];
        nome.Port.cellsDrop(utRows, 0);
        nome.Port.cellsDrop(utSeen, 0);
        nome.Port.cellsDrop(utSizes, 0);
        nome.Port.cellsDrop(utLens, 0);
        inline.clear();
        for (java.util.Map.Entry<Integer, nome.Port.Cells> en : lys.entrySet()) {
            nome.Layers.lyOrder(en.getValue(), ords.get(en.getKey()));
        }
        // THE `style` ATTRIBUTES, each a sheet of its own, built by kin's
        // `rb-style-attr` (HK.6; D577, D608, D564, D175).
        java.util.List<Integer> inlineEl = new java.util.ArrayList<>();
        for (int el : elements()) {
            String v = attr(el, "style");
            if (v.isEmpty()) {
                continue;
            }
            nome.StyleSheet is = new nome.StyleSheet(new byte[0],
                nome.Cascade.orAuthor(), 0, true);
            nome.Port.Bytes out = nome.Port.newBytes();
            is.at = nome.Resolvesheet.rbStyleAttr(
                v.getBytes(java.nio.charset.StandardCharsets.UTF_8), out,
                is.rules, is.decls, is.sels, is.toks, cnames, ctext, pcseen);
            if (is.at < 0) {
                continue;
            }
            is.src = nome.Port.bytesBlob(out);
            inline.add(is);
            inlineEl.add(el);
        }
        // `:defined` READS THIS, and an EMPTY arena would make every custom
        // element answer undefined however it was registered.
        nome.Port.Cells reg = definedRegistry(e);
        // `nome.cascadeloop` (HK.6): each sheet in the cascade's order, then
        // each attribute, then the loop. The Go half has why.
        nome.Port.Cells[] c = cw;
        int n = nome.Cascadeloop.cwBegin(c[0], c[1], c[2], c[3], c[4], c[5],
            c[6], c[7], cdt, c[8], c[9], c[10], nodes, attrs, text, root);
        for (nome.StyleSheet sh : sheets) {
            layerArenas(sh.origin);
            nome.Cascadeloop.cwSheet(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                c[8], c[9], c[10], sh.rules, sh.decls, sh.sels, sh.src, sh.toks,
                sh.owner, ords.get(sh.origin), sh.applies, nodes, attrs, text,
                slotOf, reg, cq, sh.tree, sh.origin, sh.ctx, 0, n);
        }
        for (int k = 0; k < inline.size(); k++) {
            nome.StyleSheet is = inline.get(k);
            nome.Cascadeloop.cwInline(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                is.rules, is.decls, is.src, is.toks, is.at, inlineEl.get(k));
        }
        nome.Cascadeloop.cwCascade(c[0], c[1], c[2], c[3], c[4], c[5], c[7],
            c[6], nodes, style, styleIndex);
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

    private static boolean blank(byte c) {
        return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
               || c == 0x0b;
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

    /// `nome.cascadeloop`'s arenas (HK.6), kept between the element cascade
    /// and the pseudo-elements' passes that read its matches; the Go half
    /// names them; a cascade has filled them when the first is not empty.
    private final nome.Port.Cells[] cw = {nome.Port.newCells(),
        nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
        nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
        nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
        nome.Port.newCells()};
    // The link rectangles the text pass found (D956); the Go host has the rest.
    nome.Port.Cells linkRows = nome.Port.newCells();
    // WHICH PARAGRAPHS' BLOCK SIZE WAS `auto` before the text pass first
    // wrote one; the float bands a pass breaks against are `pjProject`'s.
    nome.Port.Cells autoBlock;
    /// THE QUERY CONTAINERS THE LAST LAYOUT MEASURED (D1323), `nome.cq`'s
    /// table: what a rule under `@container` is asked against.
    final nome.Port.Cells cq = nome.Port.newCells();

    /// Does any sheet hold a rule under `@container` (D1323)?
    boolean containerRules() {
        for (nome.StyleSheet s : sheets) if (nome.Cq.cqAny(s.applies) == 1) return true;
        // B24: a `cq*` length also reads the containers' sizes.
        return nome.Cq.cqUnitsIn(utText) == 1;
    }

    /// The containers a projection's fragments measured into `cq`, 1 when the
    /// table moved -- and then the cascade again (D1323; the Go host's
    /// `projectStage` has the loop).
    int measureContainers(nome.Engine e, nome.Port.Cells frags, nome.Medium m) {
        used();
        if (nome.Cq.cqMeasure(cq, nodes, boxes, frags, utText, utRows, utSizes, utLens, cfg.rootFontSize,
                m.inline, m.firstRoom, vp) == 0) return 0;
        cascade(e); disp = null; pgen = null; boxBuilt = false;
        return 1;
    }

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
            throw new IllegalStateException("registry-comments: this document carries "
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
        res.budgetFrom(limitCounters);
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

    /// The code `nome.selectors` gives a pseudo-element's name, and -1 for a
    /// name that is not one of the five it has.
    ///
    /// THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's
    /// division for a medium and D561's for a writing mode: a number typed here
    /// would drift the moment the table was reordered, and a name does not.
    private static int pseudoCode(String name) {
        return nome.Selectors.pseudoName(utf8(name.trim().toLowerCase(java.util.Locale.ROOT)));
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
    private nome.Port.Cells pseudoStyle(nome.Engine e, String pseudo) { return pseudoStyleCode(e,pseudoCode(pseudo)); }

    private nome.Port.Cells pseudoStyleCode(nome.Engine e,int code) {
        if (code < 0) {
            return null;
        }
        nome.Port.Cells kept = pstyle.get(code);
        if (kept != null) {
            return kept;
        }
        nome.Port.Cells made = nome.Port.newCells();
        if (nome.Port.cellsLen(cw[0]) > 0) {
            nome.Cascadeloop.cwPseudo(cw[0], cw[1], cw[2], cw[3], cw[4], cw[5],
                cw[7], cw[6], made, code);
        }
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
                               String property) { try (var scope = e.scope()) {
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
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Substitute.suDeclText(cdt, cw[3], cw[4],
            nome.Computed.svAt(st, r, nome.Computed.vfSheet()),
            nome.Computed.svAt(st, r, nome.Computed.vfDecl()), out);
        return new String(nome.Port.bytesBlob(out),
            java.nio.charset.StandardCharsets.UTF_8);
    }}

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
                              String property) { try (var scope = e.scope()) {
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
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Substitute.suPseudoValue(style, styleIndex, nodes, cnames, ctext,
            cdt, cw[3], cw[4], pseudoStyle(e, pseudo), pseudoCode(pseudo), el,
            row, out);
        return new String(nome.Port.bytesBlob(out),
            java.nio.charset.StandardCharsets.UTF_8);
    }}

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
        return valueRow(el, row);
    }

    /// The computed-text table `nome.usedtext` reads (D1034), filled by
    /// `su-fill` (D1106) and extended to every node made since it was last
    /// asked; see the Go host's `used`.
    private void used() {
        if (nome.Usedtext.utNodeCount(utRows)
                < nome.Dom.nodeCount(nodes)) {
            nome.Substitute.suFill(style, styleIndex, nodes, cnames, ctext, cdt,
                cw[3], cw[4], utb, utRows, utSeen, utShare[0], utShare[1],
                utShare[2], utShare[3], profiles, utShare[4]);
            utText = nome.Port.bytesBlob(utb);
        }
        if (nome.Unitfaces.ufSettleWanted(utText, utRows, utSizes, nodes, vp) != 1) {
            return;
        }
        // R1: lengths measured against a pending face are measured again.
        while (true) {
            long before = nome.Port.faceWants();
            ufFill();
            if (nome.Port.faceWants() == before || !refillFaces(before)) break;
        }
    }

    private void ufFill() {
        nome.Port.Cells fspan = nome.Port.newCells();
        byte[] fdesc = faceTable(fspan);
        // D1451: and the rows whose registered lengths carry their writers
        // made one writer's text, which grows the table.
        nome.Unitfaces.ufViewportSettle(faceBlobs(), fdesc, fspan, utb, utRows,
            nodes, utSizes, utLens, utShare[1], cfg.rootFontSize,
            cfg.viewportWidth, cfg.viewportHeight, vp);
        if (nome.Port.bytesLen(utb) != utText.length) utText = nome.Port.bytesBlob(utb);
    }

    /** B25: the medium a projection uses -- the root's writing mode unless
     * the embedder named one ({@code pj-page-medium}); see the Go host. */
    nome.Medium pageMedium(nome.Medium m) {
        nome.Port.Cells used = nome.Port.newCells();
        nome.Projloop.pjPageMedium(wmTable(), nodes, m.inline, m.firstRoom,
            m.nextRoom, m.mode, m.dir, used);
        return new nome.Medium(nome.Port.cellsAt(used, 0), nome.Port.cellsAt(used, 1),
            nome.Port.cellsAt(used, 2), nome.Port.cellsAt(used, 3), nome.Port.cellsAt(used, 4));
    }

    /** Kin's viewport guess for a projection onto {@code m} (D1225, D1226). */
    void viewportGuess(nome.Medium m) {
        nome.Projloop.pjViewportGuess(cw[8], cdt, cw[3], cw[4], m.inline,
            m.firstRoom, m.nextRoom, m.mode, m.dir, cfg.rootFontSize, vp);
    }

    /// `value` for a property already looked up: `su-text` (D1106).
    private String valueRow(int el, int row) {
        nome.Port.Bytes out = nome.Port.newBytes();
        byte[] text;
        if (nome.Substitute.suValueMarked(style, styleIndex, nodes, cnames, ctext, cdt,
                cw[3], cw[4], el, row, out) == 0) {
            text = nome.Port.bytesBlob(out);
        } else {
            // D1451: a registered length made absolute at its writer, against
            // the used lengths; the text before the suffix should that fail.
            byte[] marked = nome.Port.bytesBlob(out);
            int plain = 0;
            while (plain < marked.length && marked[plain] != (byte) 255) plain++;
            used();
            nome.Port.Cells fspan = nome.Port.newCells();
            byte[] fdesc = faceTable(fspan);
            nome.Port.Bytes res = nome.Port.newBytes();
            if (nome.Unitfaces.ufValueText(faceBlobs(), fdesc, fspan, utText, utRows,
                    nodes, utSizes, utLens, vp, cfg.rootFontSize, cfg.viewportWidth,
                    cfg.viewportHeight, el, marked, res) == 1) {
                text = nome.Port.bytesBlob(res);
            } else {
                text = java.util.Arrays.copyOf(marked, plain);
            }
        }
        return new String(text, java.nio.charset.StandardCharsets.UTF_8);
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
        // A bundle is self-contained (SPEC 9.1): pending faces travel filled.
        fillFaces();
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
        nome.Port.Cells c=nome.Port.newCells(); nome.Resolveplan.rpImageHead(im.info,utf8(im.kind),c); return c;
    }
    private static nome.Image imageFromHead(nome.Port.Cells c) {
        nome.Port.Cells info=nome.Port.newCells(); nome.Port.Bytes kind=nome.Port.newBytes();
        if (nome.Resolveplan.rpImageUnhead(c,info,kind)==0) return null;
        return bindImage(info,kind);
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
        // AND EVERY DECLARATION'S TEXT, which `nome.substitute` reads for a
        // computed value: a bundle is not cascaded again (D1106).
        nome.Cascadeloop.cwTextsBegin(d.cdt, d.cw[3], d.cw[4]);
        for (nome.StyleSheet s : d.sheets) {
            nome.Cascadeloop.cwSheetTexts(d.cdt, d.cw[3], d.cw[4], s.decls,
                s.src, s.toks);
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
