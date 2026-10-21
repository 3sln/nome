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
    /// The computed-text table `nome.usedtext` reads (D1034): interned texts,
    /// a start, a length and a writer per (node, slot), and the intern map;
    /// and `nome.usedlen`'s font sizes and lengths over it (D1038). Dropped
    /// when the cascade runs again.
    private final nome.Port.Bytes utb = nome.Port.newBytes();
    private byte[] utText = new byte[0];
    private final nome.Port.Cells utRows = nome.Port.newCells();
    private final nome.Port.Cells utSeen = nome.Port.newCells();
    /// Every declaration's text, kept as each sheet is handed in
    /// (`cw-sheet-texts`, D1106) -- what `nome.substitute` reads.
    private final nome.Port.Bytes cdt = nome.Port.newBytes();
    private final nome.Port.Cells utSizes = nome.Port.newCells();
    private final nome.Port.Cells utLens = nome.Port.newCells();
    /// `nome.styleshare`'s four arenas over the table (D1091).
    private final nome.Port.Cells[] utShare = {nome.Port.newCells(),
        nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells()};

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
        nome.Resolvesheet.rbBuild(s.src,out,s.rules,s.decls,s.sels,s.toks,s.owner,s.applies,cnames,ctext,lys.get(s.origin),lyText.get(s.origin),medium(),lengthContext(),s.layer,utf8(s.media));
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

    // Native bindings for kin's suspended resolve program (SPEC 5.6).
    public int resolve(nome.Engine e) {
        nome.Resources res = new nome.Resources(baseURL());
        res.chargeFrom(resBytes);
        for (int j=0;j<cfg.resolverScheme.size();j++) res.resolver(cfg.resolverScheme.get(j),cfg.resolverFn.get(j));
        nome.Port.Cells st=nome.Port.newCells(), cache=nome.Port.newCells(), rows=nome.Port.newCells(), pending=nome.Port.newCells();
        nome.Port.Bytes cached=nome.Port.newBytes(), names=nome.Port.newBytes(), url=nome.Port.newBytes();
        byte[] base=utf8(baseURL());
        java.util.List<byte[]> raw=new java.util.ArrayList<>();
        nome.Image im=null; nome.Face face=null; nome.Resources.Outcome fetched=null;
        nome.Resolveloop.rsBegin(st); deferredCount=0;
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
            } else if (cmd==nome.Resolveloop.rsFetchSheet() || cmd==nome.Resolveloop.rsFetchImage() || cmd==nome.Resolveloop.rsFetchObject() || cmd==nome.Resolveloop.rsFetchFace()) {
                fetched=res.get(u); result=fetched.kind; handle=raw.size(); raw.add(fetched.bytes);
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
                nome.Resolveloop.rsImagePlan(nodes,attrs,text,rsElements(),medium(),lengthContext(),cfg.viewportWidth,cfg.devicePixelRatio,base,rows,names);
            } else if (cmd==nome.Resolveloop.rsLookupImage()) {
                im=imgByURL.get(u); result=im==null?0:1;
            } else if (cmd==nome.Resolveloop.rsBatchImages()) {
                int n=nome.Port.cellsLen(pending)/nome.Resolveloop.rsTaskStride();
                java.util.List<Object> decoded=nome.Port.taskRun(n,j->decodeImage(raw.get(nome.Port.cellsAt(pending,j*nome.Resolveloop.rsTaskStride()+2))));
                for(int j=0;j<n;j++) { int b=j*nome.Resolveloop.rsTaskStride(); nome.Image picture=(nome.Image)decoded.get(j); picture.bytes=raw.get(nome.Port.cellsAt(pending,b+2)); imgByURL.put(rsField(names,pending,b),picture); }
            } else if (cmd==nome.Resolveloop.rsDecodeImage()) {
                im=decodeImage(fetched.bytes); im.bytes=fetched.bytes; imgByURL.put(u,im);
            } else if (cmd==nome.Resolveloop.rsAttachImage()) {
                int b=i*nome.Resolveloop.rsWantStride(); images.put(nome.Port.cellsAt(rows,b),im); imgDensity.put(nome.Port.cellsAt(rows,b),nome.Port.cellsAt(rows,b+4));
            } else if (cmd==nome.Resolveloop.rsAttachCss() || cmd==nome.Resolveloop.rsAttachCssDensity()) {
                int b=i*nome.Resolveloop.rsWantStride(); String k=key(nome.Port.cellsAt(rows,b),nome.Port.cellsAt(rows,b+1),nome.Port.cellsAt(rows,b+2),nome.Port.cellsAt(rows,b+3));
                cssImages.put(k,im); if(cmd==nome.Resolveloop.rsAttachCssDensity()) cssDensity.put(k,nome.Port.cellsAt(rows,b+4));
            } else if (cmd==nome.Resolveloop.rsPlanCss()) {
                byte[][] bases=new byte[sheets.size()][]; for(int j=0;j<bases.length;j++) bases[j]=utf8(sheets.get(j).url);
                int code=nome.Resolveloop.rsCode(st); nome.Port.Cells arena=code==0?style:pseudoStyleCode(e,code);
                nome.Resolveloop.rsCssPlan(st,style,styleIndex,nodes,rsElements(),cnames,ctext,cdt,cw[3],cw[4],arena,bases,base,cfg.devicePixelRatio,rows,names);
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
        // A multicol container's own text moves into an anonymous block (D1016).
        used();
        nome.Layoutfill.loWrapMulticol(boxes, boxKids, utText, utRows, utSizes, utLens,
            cfg.rootFontSize, nome.Port.newCells());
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
            used();
            int margin;
            if (mv.contains("%")) {
                margin = nome.Usedlen.ulPctAdd(utText, utRows, utLens, el,
                    nome.Usedlen.ulShapeMargin());
            } else {
                margin = nome.Usedlen.ulLength(utLens, el, nome.Usedlen.ulShapeMargin());
            }
            byte[] src = v.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.Cells toks = nome.Port.newCells();
            nome.Csstokens.cssTokenize(toks, src);
            nome.Port.Cells ctx = nome.Port.newCells();
            int writer = nome.Usedtext.utWriter(utRows, el, nome.Usedtext.usShapeOutside());
            nome.Cssvalues.ctxFill(ctx, nome.Usedlen.ulFontSize(utSizes, writer, cfg.rootFontSize),
                cfg.rootFontSize, 0, 0, 0, 0, cfg.viewportWidth, cfg.viewportHeight, 0);
            nome.Exclusion.exParseOutside(out, nome.Port.newCells(), nome.Port.newCells(),
                nome.Port.newCells(), ctx, src, toks, b, margin);
        }
        return out;
    }

    /** {@code nome.adjoin}'s facts and {@code nome.blocklayout}'s box model, one
     * row each a box: {@code loLayoutFacts} (HK.2). */
    public int layoutFacts(nome.Engine e, nome.Port.Cells facts,
                           nome.Port.Cells model) {
        boxTree(e);
        used();
        return nome.Layoutfill.loLayoutFacts(boxes, nodes, utText, utRows, utSizes, utLens,
            imageTable(), wmTable(), gridNames, gridText, nome.Port.newCells(), boxRoot,
            cfg.rootFontSize, facts, model);
    }

    public int textPass(nome.Engine e, nome.Port.Cells facts,
            nome.Port.Cells model, nome.Port.Cells lines, nome.Port.Cells heights,
            nome.Port.Cells texts, nome.Port.Cells runs, nome.Port.Cells uni,
            nome.Port.Cells atomics, nome.Port.Cells intr, int inline, int dir) {
        boxTree(e);
        if (autoBlock == null) {
            autoBlock = nome.Port.newCells();
        }
        nome.Port.Cells fspan = nome.Port.newCells();
        byte[] fdesc = faceTable(fspan);
        used();
        return nome.Textpass.tpTextPass(boxes, boxKids, nodes, attrs, text, utText, utRows,
            utSizes, utLens, wmTable(), imageTable(), faceBlobs(), fdesc, fspan,
            facts, model, lines, heights, texts, runs, uni, atomics, intr,
            nome.Port.newCells(), autoBlock, linkRows, boxRoot, inline, dir,
            cfg.rootFontSize);
    }

    /** SPEC 5.6's face table (D1054): every face's descriptor text
     * concatenated, with a start and a length a face into it. */
    private byte[] faceTable(nome.Port.Cells fspan) {
        java.io.ByteArrayOutputStream fdesc = new java.io.ByteArrayOutputStream();
        for (nome.Face f : faces) {
            byte[] d = f.descr.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            nome.Port.cellsPush(fspan, fdesc.size());
            nome.Port.cellsPush(fspan, d.length);
            fdesc.write(d, 0, d.length);
        }
        return fdesc.toByteArray();
    }

    /** And every face's sfnt, in the order they were declared. */
    byte[][] faceBlobs() {
        byte[][] fb = new byte[faces.size()][];
        for (int i = 0; i < fb.length; i++) {
            fb[i] = faces.get(i).sfnt;
        }
        return fb;
    }

    /** SPEC 2.2's loop, {@code pjProject} (HK.4), over this document's tables:
     * the text, the rounds, the settle check and every placement. The Go
     * host's {@code Project} has the rest. */
    void projectLoop(nome.Port.Cells facts, nome.Port.Cells model,
            nome.Port.Cells brk, nome.Port.Cells shapes, nome.Port.Cells frags,
            nome.Port.Cells placed, nome.Port.Cells windows, nome.Port.Cells texts,
            nome.Port.Cells runs, nome.Port.Cells uni, nome.Port.Cells out,
            nome.Port.Cells info, nome.Port.Cells geo, nome.Medium m) {
        if (autoBlock == null) {
            autoBlock = nome.Port.newCells();
        }
        nome.Port.Cells fspan = nome.Port.newCells();
        byte[] fdesc = faceTable(fspan);
        used();
        nome.Projloop.pjProject(boxes, boxKids, nodes, attrs, text, utText, utRows,
            utSizes, utLens, wmTable(), imageTable(), faceBlobs(), fdesc, fspan, facts,
            model, brk, shapes, gridNames, gridText, autoBlock, linkRows, frags, placed,
            windows, texts, runs, uni, out, info, cw[8], cdt, cw[3], cw[4], pgen, pimg, gcx, geo, boxRoot, m.inline, m.firstRoom,
            m.nextRoom, m.mode, m.dir, cfg.rootFontSize, cfg.viewportWidth,
            cfg.viewportHeight);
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

    /** `nome.blocklayout`'s `brk` arena, six cells a box (D887); see the Go host. */
    void breakValues(nome.Port.Cells out) {
        nome.Port.cellsDrop(out, 0);
        used();
        int n = nome.Boxtree.bxCount(boxes);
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
                            int[] ip = {nome.Usedtext.usOrphans(), nome.Usedtext.usWidows()};
                            for (int i = 0; i < 2; i++) {
                                ow[i] = countAt(ae, ip[i]);
                            }
                        }
                    }
                }
                int[] row = {nome.Breaks.bkAuto(), nome.Breaks.bkAuto(), nome.Breaks.bkAuto(),
                    ow[0], ow[1], nome.Breaks.bkSlice()};
                for (int v : row) nome.Port.cellsPush(out, v);
                continue;
            }
            // THE LEGACY `page-break-*` ARE EXPANDED INTO THESE (D937).
            int[] slots = {nome.Usedtext.usBreakBefore(), nome.Usedtext.usBreakAfter(),
                nome.Usedtext.usBreakInside()};
            for (int slot : slots) {
                int v = nome.Breaks.bkValueOf(utTextAt(el, slot));
                nome.Port.cellsPush(out, v);
            }
            nome.Port.cellsPush(out, countAt(el, nome.Usedtext.usOrphans()));
            nome.Port.cellsPush(out, countAt(el, nome.Usedtext.usWidows()));
            nome.Port.cellsPush(out,
                nome.Usedtext.utBoxDecorationBreak(utText, utRows, el));
        }
    }

    /** The slice of the computed-text table one (node, slot) answer is. */
    private byte[] utTextAt(int el, int slot) {
        int i = nome.Usedtext.utAt(utRows, el, slot);
        if (i < 0) {
            return new byte[0];
        }
        int at = nome.Port.cellsAt(utRows, i);
        int len = nome.Port.cellsAt(utRows, i + 1);
        return java.util.Arrays.copyOfRange(utText, at, at + len);
    }

    /** `orphans`/`widows` from the table: a positive integer, or 2. */
    private int countAt(int el, int slot) {
        int k = 2;
        try {
            k = Integer.parseInt(new String(utTextAt(el, slot),
                java.nio.charset.StandardCharsets.UTF_8).trim());
        } catch (NumberFormatException x) {
            k = 2;
        }
        return k < 1 ? 2 : k;
    }

    /** And the kid arena beside it. */
    nome.Port.Cells boxKidsArena() { return boxKids; }

    /** {@code nome.paintfill}'s {@code imgs} arena (SPEC 5.6): each node's
     * {@code imageOf}, -1 and -1 for none. */
    private nome.Port.Cells imageTable() {
        nome.Port.Cells imgs = nome.Port.newCells();
        for (int el = 0; el < nome.Dom.nodeCount(nodes); el++) {
            int[] im = imageOf(el);
            nome.Port.cellsPush(imgs, im[2] == 1 ? im[0] : -1);
            nome.Port.cellsPush(imgs, im[2] == 1 ? im[1] : -1);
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
        nome.Port.Cells out = nome.Port.newCells();
        for (java.util.Map.Entry<String, nome.Image> en : cssImages.entrySet()) {
            String[] k = en.getKey().split(":");
            nome.Image im = en.getValue();
            int nw = -1, nh = -1;
            if (im != null && !im.kind.isEmpty()) {
                Integer den = cssDensity.get(en.getKey());
                int d = den == null || den <= 0 ? nome.Srcset.ssOne() : den;
                nw = atDensity(im.width, d);
                nh = atDensity(im.height, d);
            }
            for (String c : k) {
                nome.Port.cellsPush(out, Integer.parseInt(c));
            }
            nome.Port.cellsPush(out, nw);
            nome.Port.cellsPush(out, nh);
        }
        return out;
    }

    byte[][] emissionPictures(nome.Engine e, nome.Port.Cells keys) {
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        nome.Emitfile.efPictureKeys(boxes, nodes, utText, utRows, imageTable(), pgen, lt[0], lt[2], keys);
        byte[][] out = new byte[nome.Port.cellsLen(keys) / 3 * 2][];
        for (int i = 0; i < out.length / 2; i++) {
            int el = nome.Port.cellsAt(keys, i * 3), prop = nome.Port.cellsAt(keys, i * 3 + 1), n = nome.Port.cellsAt(keys, i * 3 + 2);
            nome.Image im = prop < 0 ? images.get(el) : cssImages.get(key(el, prop, n, 0));
            out[i * 2] = im == null ? new byte[0] : im.kind.getBytes(java.nio.charset.StandardCharsets.UTF_8);
            out[i * 2 + 1] = im == null ? new byte[0] : im.bytes;
        }
        return out;
    }

    void emitFile(nome.Projection p, nome.Projection.PaintInputs paint, byte[][] pictures, int bgBase, nome.Port.Cells out) {
        p.emitFile(paint, pictures, bgBase, faceBlobs(), boxes, nodes, attrs, text, utText, utRows,
            baseURL().getBytes(java.nio.charset.StandardCharsets.UTF_8), linkRows, out);
    }

    /** The paint inputs every page reads, {@code epPaintInputs} (HK.4): the
     * order with its opacity groups and the paint arenas, over this
     * document's tables and a projection's placements and text rows. */
    void paintInputs(nome.Engine e, nome.Port.Cells frags, nome.Port.Cells placed, nome.Port.Cells texts,
            nome.Port.Cells steps, nome.Port.Cells colours, nome.Port.Cells borders,
            nome.Port.Cells radii, nome.Port.Cells images, nome.Port.Cells lattice,
            nome.Port.Cells index, nome.Port.Cells tags) {
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        nome.Emitloop.epTablePaintInputs(boxes, boxKids, nodes, utText, utRows, utSizes,
            utLens, imageTable(), lt[0], lt[1], placed, texts, steps, colours,
            borders, radii, images, lattice, index, cfg.rootFontSize,
            cfg.viewportWidth, cfg.viewportHeight, attrs, text, tags, frags);
    }

    /** {@code nome.paint}'s box arena: {@code pfPaintBoxes} (HK.2). */
    public int paintBoxes(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        return nome.Paintfill.pfPaintBoxes(boxes, boxKids, nodes, utText, utRows,
            utLens, imageTable(), out);
    }

    /** {@code nome.dlbuild}'s colour arena: {@code pfBackgrounds} (HK.2). */
    public int backgrounds(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        return nome.Paintfill.pfBackgrounds(boxes, nodes, utText, utRows, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), out);
    }

    /** {@code nome.dlbuild}'s image arena: {@code pfImages} (HK.2). */
    public int images(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        return nome.Paintfill.pfImages(boxes, nodes, utText, utRows, utSizes,
            imageTable(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), cfg.rootFontSize, cfg.viewportWidth,
            cfg.viewportHeight, out);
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

    /** {@code nome.dlbuild}'s background-image arena: {@code pfLattices}
     * (HK.2). */
    public int lattices(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        nome.Port.Cells[] lt = layerTables();
        return nome.Paintfill.pfLattices(boxes, utText, utRows, utSizes, lt[0], lt[1],
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), cfg.rootFontSize,
            cfg.viewportWidth, cfg.viewportHeight, out);
    }

    /** {@code nome.dlbuild}'s radii arena: {@code pfRadii} (HK.2). */
    public int radii(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        return nome.Paintfill.pfRadii(boxes, nodes, utText, utRows, utSizes,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            cfg.rootFontSize, cfg.viewportWidth, cfg.viewportHeight, out);
    }

    /** {@code nome.dlbuild}'s border arena: {@code pfBorders} (HK.2). */
    public int borders(nome.Engine e, nome.Port.Cells out) {
        boxTree(e);
        used();
        return nome.Paintfill.pfBorders(boxes, nodes, utText, utRows, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(), out);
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

    private static nome.Image decodeImage(byte[] b) {
        nome.Port.Cells info=nome.Port.newCells(); nome.Port.Bytes kind=nome.Port.newBytes();
        nome.Resolveplan.rpImage(b,info,kind); nome.Image im=new nome.Image();
        im.width=nome.Port.cellsAt(info,0); im.height=nome.Port.cellsAt(info,1); im.kind=rsString(kind,0,nome.Port.bytesLen(kind)); return im;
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
    public nome.Port.Cells generated(nome.Engine e) {
        if (pgen != null) {
            return pgen;
        }
        used();
        nome.Port.Cells out = nome.Port.newCells();
        nome.Generated.gnGenerate(style, styleIndex, nodes, cnames, ctext, cdt,
            cw[3], cw[4], cw[0], pseudoStyle(e, "before"),
            pseudoStyle(e, "after"), pseudoStyle(e, "marker"), utText, utRows,
            attrs, cssImageTable(), text, out, pimg, gcx);
        nome.Port.Cells keys = nome.Port.newCells();
        for (int i=0,n=nome.Generated.gnImageKeys(nodes,text,pimg,keys); i<n; i++) {
            int a=i*nome.Generated.gnImageKeyStride(), node=nome.Port.cellsAt(keys,a);
            String k=key(nome.Port.cellsAt(keys,a+1),nome.Port.cellsAt(keys,a+2),nome.Port.cellsAt(keys,a+3),nome.Port.cellsAt(keys,a+4));
            images.put(node,cssImages.get(k)); imgDensity.put(node,cssDensity.getOrDefault(k,0));
        }
        pgen = out;
        return out;
    }

    /** {@code nome.display}'s arena: {@code loDisplay} (HK.2), over the resolve
     * phase's {@code res} table (SPEC 5.6) and the content pass's image nodes. */
    public nome.Port.Cells display(nome.Engine e) {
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
    }

    /// The nodes an image `content` item made (`gn-generate`'s), so `display`
    /// can say they are replaced.
    private final nome.Port.Cells pimg = nome.Port.newCells();
    private final nome.Port.Cells gcx = nome.Port.newCells();

    private static int atDensity(int px,int den) { return nome.Resolveplan.rpDensity(px,den); }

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

    /// THE CASCADE: `nome.cascadeloop` (HK.6) over each sheet, then each
    /// `style` attribute -- and what the last cascade made dropped, the
    /// pseudo-elements' arenas with it (D778). The Go half has why.
    void cascade(nome.Engine e) {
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
        // THE `style` ATTRIBUTES, each a sheet of its own -- the Go half's
        // `cascade` is the argument for every step (D577, D608, D564, D175).
        java.util.List<Integer> inlineEl = new java.util.ArrayList<>();
        for (int el : elements()) {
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
                slotOf, reg, sh.tree, sh.origin, sh.ctx, 0, n);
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
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Substitute.suDeclText(cdt, cw[3], cw[4],
            nome.Computed.svAt(st, r, nome.Computed.vfSheet()),
            nome.Computed.svAt(st, r, nome.Computed.vfDecl()), out);
        return new String(nome.Port.bytesBlob(out),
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
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Substitute.suPseudoValue(style, styleIndex, nodes, cnames, ctext,
            cdt, cw[3], cw[4], pseudoStyle(e, pseudo), pseudoCode(pseudo), el,
            row, out);
        return new String(nome.Port.bytesBlob(out),
            java.nio.charset.StandardCharsets.UTF_8);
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
        return valueRow(el, row);
    }

    /// The computed-text table `nome.usedtext` reads (D1034), filled by
    /// `su-fill` (D1106) and extended to every node made since it was last
    /// asked; see the Go host's `used`.
    private void used() {
        int slots = nome.Usedtext.utSlotCount();
        if (nome.Port.cellsLen(utRows) / (slots * nome.Usedtext.utStride())
                >= nome.Dom.nodeCount(nodes)) {
            return;
        }
        nome.Substitute.suFill(style, styleIndex, nodes, cnames, ctext, cdt,
            cw[3], cw[4], utb, utRows, utSeen, utShare[0], utShare[1],
            utShare[2], utShare[3]);
        utText = nome.Port.bytesBlob(utb);
        nome.Usedlen.ulFill(utText, utRows, nodes, utSizes, utLens,
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            nome.Port.newCells(), nome.Port.newCells(), nome.Port.newCells(),
            utShare[1], cfg.rootFontSize,
            cfg.viewportWidth, cfg.viewportHeight);
    }

    /// `value` for a property already looked up: `su-text` (D1106).
    private String valueRow(int el, int row) {
        nome.Port.Bytes out = nome.Port.newBytes();
        nome.Substitute.suText(style, styleIndex, nodes, cnames, ctext, cdt,
            cw[3], cw[4], el, row, out);
        return new String(nome.Port.bytesBlob(out),
                          java.nio.charset.StandardCharsets.UTF_8);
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
