// A Document is stage 1's value: the DOM, the stylesheets, and the cascade's
// answers. SPEC §2.1 -- self-contained and offline, so that `project` opens
// nothing and reads nothing.
//
// THIS IS P7.2's FIRST SLICE AND IT SAYS SO. SPEC §8.1 lists what a Document
// answers; the Go half answers all of it and the Java half caught up over six
// slices (D789). What is here is THE TREE, AS AN EMBEDDER SEES IT -- the first
// group in that list -- and nothing else.
//
// AND WHAT IS ABSENT IS ABSENT RATHER THAN EMPTY, which is the one design
// decision in a translation and the reason `host/csharp-deferred.txt` exists.
// SPEC §8.1 says `a name nothing declared answers the empty string`, so a
// `Value` that always answered `""` would be indistinguishable from a working
// one on a document with no stylesheets -- it would claim the cascade had run
// and found nothing. `bb embedders` requires that list to get shorter and never
// longer without a sentence.
//
// AND IT IS THE JAVA HALF'S ORDER AND ITS SENTENCES, not a second design: two
// hosts that decide anything differently are two answers to a question SPEC §7
// says has one. Where a sentence is already written in `host/java/nome`, this
// carries the short form and leaves the argument there.

namespace nome;

public sealed class Document {
    // The arenas, public because every accessor here is a convenience over them
    // and an embedder with a box tree to build needs the arenas themselves. The
    // other three hosts expose the same four.
    public readonly nome.Port.Cells Nodes;
    public readonly nome.Port.Cells Attrs;
    public readonly nome.Port.Cells Text;
    public readonly nome.Port.Cells SlotOf;
    public readonly int Root;

    private readonly bool quirks;

    // The config this document was expanded under. The medium an `@media`
    // condition is asked against comes out of it, which is why a document keeps
    // it: a condition is marked at parse time and the medium is fixed for a
    // render (D216).
    internal readonly nome.Engine.Config Cfg;

    // The stylesheets, in the order the cascade reads them: the config's first,
    // then the document's own.
    internal readonly System.Collections.Generic.List<nome.StyleSheet> Sheets =
        new System.Collections.Generic.List<nome.StyleSheet>();
    // One per element carrying a `style` attribute, indexed PAST the end of
    // `Sheets`. Rebuilt every cascade, because the cascade can run twice and an
    // attribute that stopped applying must stop existing.
    internal readonly System.Collections.Generic.List<nome.StyleSheet> Inline =
        new System.Collections.Generic.List<nome.StyleSheet>();
    // The cascade's answer per (element, property, origin). ONE ARENA FOR THE
    // WHOLE DOCUMENT, because `computed/cv-specified` reads across elements.
    internal readonly nome.Port.Cells Style = nome.Port.NewCells();
    // A chain per (element, property) over `Style`, built once the arena is
    // finished.
    internal readonly nome.Port.Cells StyleIndex = nome.Port.NewCells();
    internal readonly nome.Port.Cells Cnames = nome.Port.NewCells();
    internal readonly nome.Port.Cells Ctext = nome.Port.NewCells();
    // The layer rows, their names and their order, PER ORIGIN -- `@layer a` in
    // two sheets of one origin is ONE layer (D199), so a fresh arena per sheet
    // would make them two.
    internal readonly System.Collections.Generic.Dictionary<int,
        nome.Port.Cells> Lys =
        new System.Collections.Generic.Dictionary<int, nome.Port.Cells>();
    internal readonly System.Collections.Generic.Dictionary<int,
        nome.Port.Cells> LyText =
        new System.Collections.Generic.Dictionary<int, nome.Port.Cells>();
    internal readonly System.Collections.Generic.Dictionary<int,
        nome.Port.Cells> Ords =
        new System.Collections.Generic.Dictionary<int, nome.Port.Cells>();
    // A PSEUDO-ELEMENT'S CASCADE IS ITS OWN ARENA, one per code, built on demand
    // and kept (D773).
    private readonly System.Collections.Generic.Dictionary<int, nome.Port.Cells>
        pstyle =
        new System.Collections.Generic.Dictionary<int, nome.Port.Cells>();
    // `nome.cascadeloop`'s arenas (HK.6), kept between the element cascade and
    // the pseudo-elements' passes that read its matches; the Go half names
    // them; a cascade has filled them when the first is not empty.
    private readonly nome.Port.Cells[] cw = {nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
        nome.Port.NewCells()};
    // The link rectangles the text pass found (D956); the Go host has the rest.
    internal nome.Port.Cells LinkRows = nome.Port.NewCells();
    // WHICH PARAGRAPHS' BLOCK SIZE WAS `auto` before the text pass first
    // wrote one; the float bands a pass breaks against are `PjProject`'s.
    internal nome.Port.Cells AutoBlock = nome.Port.NewCells();

    internal Document(nome.Port.Cells nodes, nome.Port.Cells attrs,
                      nome.Port.Cells text, nome.Port.Cells slotOf, int root,
                      bool quirks, nome.Engine.Config cfg) {
        Nodes = nodes;
        Attrs = attrs;
        Text = text;
        SlotOf = slotOf;
        Root = root;
        this.quirks = quirks;
        Cfg = cfg;
    }

    // A run of the text arena, as text. Every accessor below is this plus an
    // index, which is the whole reason they exist: an arena index is not a
    // usable answer on its own.
    private string TextAt(int at, int span) {
        var sb = new System.Text.StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(Text, i)));
        }
        return sb.ToString();
    }

    // The root ELEMENT -- `<html>` -- as distinct from the document node, which
    // is what `Root` is. A box tree starts here, because a document node is not
    // an element and has no `display`.
    public int DocumentElement() {
        for (int c = nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(Nodes, c, nome.Dom.NfKind())
                    == nome.Dom.NkElement()) {
                return c;
            }
        }
        return Root;
    }

    // Every element in the document, shadow trees included, in document order --
    // which is the order a cascade walks them in.
    public System.Collections.Generic.List<int> Elements() {
        var outp = new System.Collections.Generic.List<int>();
        WalkElements(Root, outp);
        return outp;
    }

    private void WalkElements(int n,
                              System.Collections.Generic.List<int> outp) {
        if (nome.Dom.NodeAt(Nodes, n, nome.Dom.NfKind())
                == nome.Dom.NkElement()) {
            outp.Add(n);
        }
        // THE SHADOW ROOT'S CHILDREN AND NOT THE ROOT, which is the other
        // three hosts' spelling and is EQUIVALENT to walking the root itself --
        // a mutation says so. A shadow root is not an element, so walking it
        // would add nothing, and it has no shadow root of its own, so the walk
        // would reach the same children by the same loop one level down. The
        // explicit loop stays because four hosts spelling one walk four ways is
        // how a difference hides.
        int sh = nome.Dom.NodeAt(Nodes, n, nome.Dom.NfShadow());
        if (sh >= 0) {
            for (int c = nome.Dom.FirstChild(Nodes, sh); c >= 0;
                 c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
                WalkElements(c, outp);
            }
        }
        for (int c = nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            WalkElements(c, outp);
        }
    }

    // An element's name, lowercased as the parser interned it.
    public string TagName(int el) {
        return TextAt(nome.Dom.NodeAt(Nodes, el, nome.Dom.NfStart()),
                      nome.Dom.NodeAt(Nodes, el, nome.Dom.NfSpan()));
    }

    // An attribute of an element, or "".
    /// <summary>Whether the element carries the attribute AT ALL, which is a
    /// different question from what its value is.</summary>
    ///
    /// HTML'S BOOLEAN ATTRIBUTES ARE WHY THIS IS NOT `Attr(el, n).Length != 0`.
    /// `&lt;audio controls&gt;` has a `controls` whose value is the empty string,
    /// and `Attr` cannot tell that from an `&lt;audio&gt;` carrying no `controls`
    /// at all -- so HTML 15.4.1's "when it is exposing a user interface" was a
    /// question NO HOST COULD ANSWER, and the roadmap recorded the gap as `alt` not
    /// being exposed when what was missing was presence.
    public bool HasAttr(int el, string name) {
        for (int a = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfAttrs()); a >= 0;
             a = nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNext())) {
            if (TextAt(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfName()),
                       nome.Dom.AttrAt(Attrs, a,
                                       nome.Dom.AfNameSpan())) == name) {
                return true;
            }
        }
        return false;
    }

    public string Attr(int el, string name) {
        for (int a = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfAttrs()); a >= 0;
             a = nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNext())) {
            string have = TextAt(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfName()),
                                 nome.Dom.AttrAt(Attrs, a,
                                                 nome.Dom.AfNameSpan()));
            if (have == name) {
                return TextAt(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfValue()),
                              nome.Dom.AttrAt(Attrs, a,
                                              nome.Dom.AfValueSpan()));
            }
        }
        return "";
    }

    // The text of an element's light children, flattened.
    public string ChildText(int el) {
        return TextUnder(el);
    }

    // The text of an element's shadow root, flattened, or "" for an element with
    // no shadow root.
    /// The element's shadow root node, or -1 for an element with none.
    ///
    /// WORTH EXPOSING BECAUSE "NO SHADOW ROOT" AND "AN EMPTY ONE" ARE DIFFERENT
    /// DOCUMENTS and ShadowText cannot tell them apart: both answer "". SPEC 2.0.1
    /// makes the difference visible -- an expander that DECLINES a shadow root lets
    /// the element's light children render, and one that answers an empty shadow
    /// root replaces them with nothing. D801.
    public int ShadowRoot(int el) {
        return nome.Dom.NodeAt(Nodes, el, nome.Dom.NfShadow());
    }

    public string ShadowText(int el) {
        int sh = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfShadow());
        if (sh < 0) {
            return "";
        }
        return TextUnder(sh);
    }

    // A node's own text, for a text node. Exposed because a box tree's leaves
    // are text nodes and an arena index is not a usable answer.
    public string ChildTextOf(int n) {
        return TextAt(nome.Dom.NodeAt(Nodes, n, nome.Dom.NfStart()),
                      nome.Dom.NodeAt(Nodes, n, nome.Dom.NfSpan()));
    }

    private string TextUnder(int n) {
        var sb = new System.Text.StringBuilder();
        for (int c = nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
        return sb.ToString();
    }

    private void TextInto(int x, System.Text.StringBuilder sb) {
        if (nome.Dom.NodeAt(Nodes, x, nome.Dom.NfKind())
                == nome.Dom.NkText()) {
            sb.Append(TextAt(nome.Dom.NodeAt(Nodes, x, nome.Dom.NfStart()),
                             nome.Dom.NodeAt(Nodes, x, nome.Dom.NfSpan())));
        }
        for (int c = nome.Dom.FirstChild(Nodes, x); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
    }

    internal void BuildSheet(nome.StyleSheet s) {
        LayerArenas(s.Origin); var outb=nome.Port.NewBytes();
        nome.Resolvesheet.RbBuild(s.Src,outb,s.Rules,s.Decls,s.Sels,s.Toks,s.Owner,s.Applies,Cnames,Ctext,Lys[s.Origin],LyText[s.Origin],Medium(),LengthContext(),s.Layer,Utf8(s.Media));
        s.Src=nome.Port.BytesBlob(outb);
    }

    // One sheet's bytes, parsed and kept at an origin.
    internal nome.StyleSheet AddSheetAt(byte[] src, int origin, int ctx) {
        var s = new nome.StyleSheet(src, origin, ctx, false);
        // AND IT IS LOADED THE MOMENT IT EXISTS, because the document already had
        // its bytes: `Loaded` is what the resolve phase's walk asks, and a sheet
        // nobody has to fetch is one it must not try to.
        s.Loaded = true;
        BuildSheet(s);
        Sheets.Add(s);
        return s;
    }

    // One sheet into a FINISHED document -- an edit rather than a stage.
    //
    // AND IT RE-CASCADES, which is the opposite of what the resolve phase does
    // and is right for the same reason: a STAGE ends with the document
    // consistent, and a lone sheet handed to a finished document does not.
    public nome.StyleSheet AddSheet(nome.Engine e, string src, int origin) {
        nome.StyleSheet s = AddSheetAt(
            System.Text.Encoding.UTF8.GetBytes(src), origin, 0);
        Cascade(e);
        return s;
    }

    // The layer arenas for an origin, made on first use.
    private void LayerArenas(int origin) {
        if (!Lys.ContainsKey(origin)) {
            Lys[origin] = nome.Port.NewCells();
            LyText[origin] = nome.Port.NewCells();
            Ords[origin] = nome.Port.NewCells();
        }
    }

    // The document's `<style>` and `<link rel=stylesheet>` elements, in document
    // order.
    //
    // AT ITS OWN ENCAPSULATION CONTEXT: `Elements` walks into shadow trees, so a
    // `<style>` inside one arrives here exactly like a document `<style>` -- and
    // the depth is the one thing that makes a shadow sheet a shadow sheet.
    //
    // A `<link>` IS A PLACEHOLDER AND STILL A SHEET, which is what keeps the
    // cascade's order right: a `<link>` before a `<style>` has to come first, and
    // once expansion is over there is nothing left that says where it would have
    // gone. Its arenas stay empty until the resolve phase fills them, which is
    // also the right answer when a fetch fails.
    internal void CollectSheets(nome.Engine e) {
        foreach (int el in Elements()) {
            string tag = TagName(el);
            if (tag == "style") {
                var sb = new System.Text.StringBuilder();
                for (int c = nome.Dom.FirstChild(Nodes, el); c >= 0;
                     c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
                    if (nome.Dom.NodeAt(Nodes, c, nome.Dom.NfKind())
                            == nome.Dom.NkText()) {
                        sb.Append(ChildTextOf(c));
                    }
                }
                AddSheetAt(System.Text.Encoding.UTF8.GetBytes(sb.ToString()),
                           nome.Cascade.OrAuthor(),
                           nome.Dom.ShadowDepth(Nodes, el)).Tree =
                    nome.Selectors.TreeOf(Nodes, el);
            } else if (tag == "link") {
                // AND THE TWO CLAIMS BELOW WAIT FOR SLICE 3 rather than being
                // untested: a placeholder's POSITION and the `rel` list are only
                // observable once something FETCHES the sheet, and every corpus
                // case with a `resource` line is one this arm leaves out. Both
                // mutations survive today and go red when the resolve phase
                // lands.
                // `rel` IS A LIST AND IT IS CASE-INSENSITIVE, which HTML says of
                // every link type -- `rel="Stylesheet alternate"` names two.
                if (!HasToken(Attr(el, "rel"), "stylesheet")) {
                    continue;
                }
                if (Attr(el, "href").Trim().Length == 0) {
                    continue;
                }
                var s = new nome.StyleSheet(new byte[0],
                    nome.Cascade.OrAuthor(), 0, false);
                s.Href = Attr(el, "href");
                Sheets.Add(s);
            }
        }
    }

    // HTML's "is this in the space-separated list", ASCII-folded.
    private static bool HasToken(string list, string want) {
        foreach (string t in list.Trim().Split((char[]) null,
                     System.StringSplitOptions.RemoveEmptyEntries)) {
            if (string.Equals(t, want,
                    System.StringComparison.OrdinalIgnoreCase)) {
                return true;
            }
        }
        return false;
    }

        // The medium an `@media` condition is asked about -- SPEC §2.2's, which is
    // fixed for a render (D216).
    internal nome.Port.Cells Medium() {
        var c = nome.Port.NewCells();
        for (int i = 0; i < nome.Media.MediaSize(); i++) {
            nome.Port.CellsPush(c, -1);
        }
        int w = Cfg.ViewportWidth;
        int h = Cfg.ViewportHeight;
        MediumSet(c, "width", w);
        MediumSet(c, "height", h);
        MediumSet(c, "device-width", w);
        MediumSet(c, "device-height", h);
        // DERIVED FROM THE TWO ABOVE, because they are the same fact asked a
        // different way -- an engine that answered `portrait` for an 800x600 page
        // while answering 800 for its width would be disagreeing with itself.
        MediumRatio(c, "aspect-ratio", w, h);
        MediumRatio(c, "device-aspect-ratio", w, h);
        if (w > h) {
            MediumKey(c, "orientation", "landscape");
        } else {
            MediumKey(c, "orientation", "portrait");
        }
        // THE RESOLUTION IS THE CONFIG'S DEVICE PIXEL RATIO, and THE TWO COUNT IT
        // DIFFERENTLY: `srcset` holds a density at a MILLIONTH and `media/res-dppx`
        // reads one in 1024ths of a dot per pixel.
        int dpr = Cfg.DevicePixelRatio;
        if (dpr <= 0) {
            dpr = nome.Srcset.SsOne();
        }
        MediumSet(c, "resolution",
                  (int) ((long) dpr * 1024L / (long) nome.Srcset.SsOne()));
        // WHAT NOME IS: a colour engine that paints pages and runs no script.
        // Each of these is a fact about the engine rather than a default, and
        // every one of them is wrong as zero.
        MediumSet(c, "color", 8);
        MediumSet(c, "color-index", 0);
        MediumSet(c, "monochrome", 0);
        MediumSet(c, "grid", 0);
        MediumSet(c, "horizontal-viewport-segments", 1);
        MediumSet(c, "vertical-viewport-segments", 1);
        MediumKey(c, "update", "none");
        MediumKey(c, "overflow-block", "paged");
        MediumKey(c, "overflow-inline", "none");
        MediumKey(c, "scripting", "none");
        MediumKey(c, "hover", "none");
        MediumKey(c, "any-hover", "none");
        MediumKey(c, "pointer", "none");
        MediumKey(c, "any-pointer", "none");
        MediumKey(c, "color-gamut", "srgb");
        MediumKey(c, "video-color-gamut", "srgb");
        MediumKey(c, "dynamic-range", "standard");
        MediumKey(c, "video-dynamic-range", "standard");
        MediumKey(c, "forced-colors", "none");
        MediumKey(c, "inverted-colors", "none");
        MediumKey(c, "environment-blending", "opaque");
        MediumKey(c, "nav-controls", "none");
        MediumKey(c, "prefers-color-scheme", "light");
        MediumKey(c, "ua-color-scheme", "light");
        MediumKey(c, "prefers-contrast", "no-preference");
        MediumKey(c, "prefers-reduced-data", "no-preference");
        MediumKey(c, "prefers-reduced-motion", "no-preference");
        MediumKey(c, "prefers-reduced-transparency", "no-preference");
        // AND `scan` AND `display-mode` ARE LEFT ABSENT, deliberately: `scan`
        // applies to tv and nome is not one, `display-mode` is a web app
        // manifest's answer. Every test against them is false.
        nome.Port.CellsSet(c, nome.Media.MediaTypeSlot(),
                           nome.Media.McPrint());
        return c;
    }

    private static void MediumSet(nome.Port.Cells c, string name, int v) {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(name);
        int r = nome.Media.FeatureRow(nb, 0, nb.Length);
        if (r >= 0) {
            nome.Port.CellsSet(c, r * nome.Media.McStride(), v);
        }
    }

    // A KEYWORD IS NAMED, NOT NUMBERED. A medium supplies a keyword by its
    // POSITION in the spec's own list, which is what keeps the word from being
    // spelled on both sides -- but a position typed here would drift the moment
    // webref reordered an alternative, silently.
    private static void MediumKey(nome.Port.Cells c, string name, string word) {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(name);
        int r = nome.Media.FeatureRow(nb, 0, nb.Length);
        if (r < 0) {
            return;
        }
        byte[] wb = System.Text.Encoding.UTF8.GetBytes(word);
        int k = nome.Media.KeywordCode(wb, 0, wb.Length, r);
        if (k < 0) {
            return;
        }
        nome.Port.CellsSet(c, r * nome.Media.McStride(), k);
    }

    // A RATIO IS A QUOTIENT AND NOT A PAIR, at a millionth, for the reason
    // `ratio-at` gives: cross-multiplying two ratios at any useful scale does not
    // fit an i32.
    private static void MediumRatio(nome.Port.Cells c, string name, int w,
                                    int h) {
        if (h <= 0) {
            return;
        }
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(name);
        int r = nome.Media.FeatureRow(nb, 0, nb.Length);
        if (r >= 0) {
            long q = (long) w * 1000000L / (long) h;
            nome.Port.CellsSet(c, r * nome.Media.McStride(), (int) q);
        }
    }

    // What a relative length in a CONDITION resolves against.
    internal nome.Port.Cells LengthContext() {
        var c = nome.Port.NewCells();
        nome.Cssvalues.CtxFill(c, Cfg.RootFontSize, Cfg.RootFontSize,
                               0, 0, 0, 0, Cfg.ViewportWidth,
                               Cfg.ViewportHeight, 0);
        return c;
    }

    // --- THE RESOLVE PHASE (P7.2 slice 3) -----------------------------------
    //
    // SPEC §2.1's stage between expansion and layout: what a document REFERS to,
    // fetched and parsed. The sheet walk is the half everything else waits for,
    // which is why it lands first (D782's order).

    // Resolves what the document refers to, and answers how many resources it
    // loaded.
    //
    // A STAGE AND NOT AN EDIT, which is why it ends with the cascade: the sheets
    // this brings in are sheets the expansion did not have.
    /// How many resource bytes this document has charged against SPEC 5.5's total.
    ///
    /// WORTH EXPOSING for two reasons. An embedder reporting progress or accounting for
    /// a budget wants it, and it is the only way a gate can SEE that the total is the
    /// document's: a bound is enforced by a panic, so a test that the total is carried
    /// between registries otherwise has to provoke a breach -- and the WASM arm cannot,
    /// because that build has no environment to lower a limit through. A number that can
    /// be printed is a claim that can be compared.
    public long ResourceBytes() {
        return resBytes;
    }

    /// How many positions the last Resolve left unfilled because a resolver
    /// answered "not yet" (SPEC 5.3 rule 8). A caller that sees more than nought
    /// supplies what was wanted and calls Resolve again.
    ///
    /// ALWAYS NOUGHT FOR A RESOLVER THIS HOST WOULD WRITE, because C# can block --
    /// which is why Expand does not look at it.
    public int Deferred() {
        return deferredCount;
    }

    /// See Deferred. Per RESOLVE call and not per document.
    private int deferredCount = 0;

    /// THE DOCUMENT'S running total of resource bytes (SPEC 5.5).
    ///
    /// ON THE DOCUMENT AND NOT ON THE REGISTRY: a registry is built per Resolve call
    /// and the resolve phase may run in ROUNDS, so a total living on the registry
    /// would hand the document a fresh budget every round.
    private long resBytes = 0;
    internal readonly nome.Port.Cells LimitCounters=nome.Port.NewCells();

    // Native bindings for kin's suspended Resolve program (SPEC 5.6).
    public int Resolve(nome.Engine e) { long started=System.Diagnostics.Stopwatch.GetTimestamp(); int result=ResolveStage(e);nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks*100); return result; }
    private int ResolveStage(nome.Engine e) {
        nome.Resources res = ExpandResources();
        res.ChargeFrom(resBytes);
        nome.Port.Cells st=nome.Port.NewCells(), cache=nome.Port.NewCells(), rows=nome.Port.NewCells(), pending=nome.Port.NewCells(), svgSources=nome.Port.NewCells();
        nome.Port.Bytes cached=nome.Port.NewBytes(), names=nome.Port.NewBytes(), url=nome.Port.NewBytes();
        byte[] baseData=Utf8(BaseURL());
        System.Collections.Generic.List<byte[]> raw=new System.Collections.Generic.List<byte[]>();
        nome.Image im=null; nome.Face face=null; nome.Resources.Outcome fetched=null;
        nome.Resolveloop.RsBegin(st); deferredCount=0;
        try {
        while (true) {
            int cmd=nome.Resolveloop.RsNext(st,Sheets.Count,rows,names,pending,url);
            if (cmd==nome.Resolveloop.RsDone()) break;
            int i=nome.Resolveloop.RsAt(st), result=0, handle=0;
            string u=RsString(url,0,nome.Port.BytesLen(url));
            if (cmd==nome.Resolveloop.RsSheet()) {
                nome.StyleSheet sh=Sheets[i];
                nome.Resolveloop.RsPseudos(st,sh.Rules,sh.Sels);
                nome.Resolveloop.RsSheetInput(st,cache,cached,baseData,Utf8(sh.Href),Utf8(sh.Base),sh.Loaded?1:0,sh.Scanned?1:0,sh.Layer,url);
                continue;
            } else if (cmd==nome.Resolveloop.RsFetchSheet() || cmd==nome.Resolveloop.RsFetchImage() || cmd==nome.Resolveloop.RsFetchObject() || cmd==nome.Resolveloop.RsFetchFace()) {
                fetched=res.Get(u); result=fetched.Kind; nome.Resolveloop.RsResourceBudget(cmd,result,fetched.Bytes,LimitCounters); handle=raw.Count; raw.Add(fetched.Bytes);
            } else if (cmd==nome.Resolveloop.RsBuildSheet()) {
                nome.StyleSheet sh=Sheets[i]; sh.Src=fetched.Bytes; sh.Url=u;
                BuildSheet(sh); sh.Loaded=true; nome.Resolveloop.RsCacheSheet(st,cache,cached,nome.Port.BytesBlob(url));
            } else if (cmd==nome.Resolveloop.RsCloneSheet()) {
                nome.StyleSheet sh=new nome.StyleSheet(Sheets[nome.Resolveloop.RsResult(st)]);
                sh.Chain.AddRange(Sheets[i].Chain); sh.Scanned=false; sh.Url=u; Sheets[i]=sh;
            } else if (cmd==nome.Resolveloop.RsMarkSheet()) {
                Sheets[i].Loaded=true; Sheets[i].Scanned=true;
            } else if (cmd==nome.Resolveloop.RsImports()) {
                nome.StyleSheet sh=Sheets[i]; sh.Scanned=true; LayerArenas(sh.Origin);
                nome.Port.Cells ir=nome.Port.NewCells(); nome.Port.Bytes it=nome.Port.NewBytes();
                byte[][] chain=new byte[sh.Chain.Count][];
                for (int j=0;j<chain.Length;j++) chain[j]=Utf8(sh.Chain[j]);

                int n=nome.Resolveplan.RpImports(sh.Src,sh.Toks,sh.Rules,Utf8(sh.Url),baseData,chain,sh.Layer,Lys[sh.Origin],LyText[sh.Origin],ir,it);
                System.Collections.Generic.List<nome.StyleSheet> made=new System.Collections.Generic.List<nome.StyleSheet>();
                for(int j=0;j<n;j++) {
                    int b=j*nome.Resolveplan.RpImportStride(); nome.StyleSheet c=new nome.StyleSheet(new byte[0],sh.Origin,sh.Ctx,false);
                    c.Tree=sh.Tree; c.Href=RsField(it,ir,b); c.Base=RsField(it,ir,b+2); c.Layer=nome.Port.CellsAt(ir,b+4); c.Media=RsField(it,ir,b+5);
                    c.Chain.AddRange(sh.Chain); if(nome.Port.CellsAt(ir,b+9)==1) c.Chain.Add(RsField(it,ir,b+7)); made.Add(c);
                }
                Sheets.InsertRange(i,made); nome.Resolveloop.RsImported(st,cache,n); continue;
            } else if (cmd==nome.Resolveloop.RsCascade()) {
                Cascade(e);
            } else if (cmd==nome.Resolveloop.RsPlanImages()) {
                nome.Resolveloop.RsImagePlan(Nodes,Attrs,Text,RsElements(),Medium(),LengthContext(),Cfg.ViewportWidth,Cfg.DevicePixelRatio,baseData,rows,names);
            } else if (cmd==nome.Resolveloop.RsLookupImage()) {
                imgByURL.TryGetValue(u,out im); result=im==null?0:1;
            } else if (cmd==nome.Resolveloop.RsLookupCss()) {
                int b=i*nome.Resolveloop.RsWantStride(); string k=Key(nome.Port.CellsAt(rows,b),nome.Port.CellsAt(rows,b+1),nome.Port.CellsAt(rows,b+2),nome.Port.CellsAt(rows,b+3));
                nome.Image prior; result=cssImages.TryGetValue(k,out prior) && object.ReferenceEquals(prior,im)?1:0;
                int density; handle=cssDensity.TryGetValue(k,out density)?density:-1;
            } else if (cmd==nome.Resolveloop.RsBatchImages()) {
                int n=nome.Port.CellsLen(pending)/nome.Resolveloop.RsTaskStride();
                System.Collections.Generic.IList<object> decoded=nome.Port.TaskRun(n,j=>DecodeImage(e,raw[nome.Port.CellsAt(pending,j*nome.Resolveloop.RsTaskStride()+2)],Utf8(RsField(names,pending,j*nome.Resolveloop.RsTaskStride())),nome.Resolveloop.RsStaticMode()));
                for(int j=0;j<n;j++) { int b=j*nome.Resolveloop.RsTaskStride(); nome.Image picture=(nome.Image)decoded[j]; picture.Bytes=raw[nome.Port.CellsAt(pending,b+2)]; imgByURL[RsField(names,pending,b)]=picture; }
            } else if (cmd==nome.Resolveloop.RsDecodeImage()) {
                im=DecodeImage(e,fetched.Bytes,nome.Port.BytesBlob(url),nome.Resolveloop.RsDecodeMode(rows,i)); im.Bytes=fetched.Bytes; imgByURL[u]=im;
            } else if (cmd==nome.Resolveloop.RsDiscoverImage()) {
                result=nome.Resolveloop.RsDiscoverAsset(im.Info,im.Bytes,nome.Port.BytesBlob(url),rows,names,i,svgSources);
            } else if (cmd==nome.Resolveloop.RsBuildInline()) {
                nome.Port.Cells info=nome.Port.NewCells(); nome.Port.Bytes kind=nome.Port.NewBytes();
                nome.Resolveloop.RsInlineAsset(Nodes,Attrs,Text,rows,i,baseData,Style,StyleIndex,Cnames,Ctext,cdt,cw[3],cw[4],info,kind); im=BindImage(info,kind); imgByURL[u]=im;
            } else if (cmd==nome.Resolveloop.RsLinkImages()) {
                foreach (nome.Image picture in imgByURL.Values) if (picture!=null) nome.Resolveloop.RsLinkAsset(picture.Info,svgSources);
            } else if (cmd==nome.Resolveloop.RsAttachImage()) {
                int b=i*nome.Resolveloop.RsWantStride(); images[nome.Port.CellsAt(rows,b)]=im; imgDensity[nome.Port.CellsAt(rows,b)]=nome.Port.CellsAt(rows,b+4);
            } else if (cmd==nome.Resolveloop.RsAttachCss() || cmd==nome.Resolveloop.RsAttachCssDensity()) {
                int b=i*nome.Resolveloop.RsWantStride(); string k=Key(nome.Port.CellsAt(rows,b),nome.Port.CellsAt(rows,b+1),nome.Port.CellsAt(rows,b+2),nome.Port.CellsAt(rows,b+3));
                cssImages[k]=im; if(cmd==nome.Resolveloop.RsAttachCssDensity()) cssDensity[k]=nome.Port.CellsAt(rows,b+4);
            } else if (cmd==nome.Resolveloop.RsPlanCss()) {
                byte[][] baseDatas=new byte[Sheets.Count][]; for(int j=0;j<baseDatas.Length;j++) baseDatas[j]=Utf8(Sheets[j].Url);
                int code=nome.Resolveloop.RsCode(st); nome.Port.Cells arena=code==0?Style:PseudoStyleCode(e,code);
                nome.Resolveloop.RsCssPlan(st,Style,StyleIndex,Nodes,RsElements(),Cnames,Ctext,cdt,cw[3],cw[4],arena,baseDatas,baseData,Cfg.DevicePixelRatio,Cfg.RootFontSize,Cfg.ViewportWidth,Cfg.ViewportHeight,rows,names);
            } else if (cmd==nome.Resolveloop.RsPlanObjects()) {
                nome.Resolveloop.RsObjectPlan(Nodes,Attrs,Text,RsElements(),baseData,rows,names);
            } else if (cmd==nome.Resolveloop.RsLookupObject()) {
                bool v; result=objects.TryGetValue(nome.Port.CellsAt(rows,i*nome.Resolveloop.RsWantStride()),out v)?(v?1:0):-1;
            } else if (cmd==nome.Resolveloop.RsStoreObject()) {
                objects[nome.Port.CellsAt(rows,i*nome.Resolveloop.RsWantStride())]=nome.Resolveloop.RsResult(st)==1;
            } else if (cmd==nome.Resolveloop.RsPlanFonts()) {
                nome.StyleSheet sh=Sheets[i]; nome.Resolveloop.RsFontPlan(st,sh.Loaded?1:0,sh.Src==null?new byte[0]:sh.Src,sh.Toks,sh.Rules,sh.Decls,Utf8(sh.Url),baseData,rows,names);
            } else if (cmd==nome.Resolveloop.RsLookupFace()) {
                faceByURL.TryGetValue(u,out face); result=face==null?-1:(face.Kind.Length==0?0:1);
            } else if (cmd==nome.Resolveloop.RsDecodeFace()) {
                nome.Port.Bytes sfnt=nome.Port.NewBytes(), kind=nome.Port.NewBytes(); result=nome.Resolveplan.RpFont(fetched.Bytes,sfnt,kind);
                face=new nome.Face(); face.Sfnt=result==nome.Resolveplan.RpFontRaw()?fetched.Bytes:nome.Port.BytesBlob(sfnt); face.Kind=RsString(kind,0,nome.Port.BytesLen(kind)); face.UnitsPerEm=nome.Resolveplan.RpEm(face.Sfnt,result); faceByURL[u]=face;
            } else if (cmd==nome.Resolveloop.RsAppendFace()) {
                int b=i*nome.Resolveloop.RsFaceStride(); nome.Face f=new nome.Face(); f.Sfnt=face.Sfnt; f.Kind=face.Kind; f.UnitsPerEm=face.UnitsPerEm;
                f.Family=RsField(names,rows,b+1); f.Descr=RsField(names,rows,b+3); faces.Add(f);
            }
            nome.Resolveloop.RsApply(st,rows,names,pending,result,handle); deferredCount=nome.Resolveloop.RsDeferred(st);
        }
        deferredCount=nome.Resolveloop.RsDeferred(st); disp=null; boxBuilt=false; resolved=true;
        return nome.Resolveloop.RsLoaded(st);
        } finally { resBytes=res.Charged(); }
    }

    private nome.Port.Cells RsElements() {
        nome.Port.Cells arena=nome.Port.NewCells(); foreach(int el in Elements()) nome.Port.CellsPush(arena,el); return arena;
    }
    private static string RsString(nome.Port.Bytes Text,int at,int n) { return System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(Text),at,n); }
    private static string RsField(nome.Port.Bytes Text,nome.Port.Cells rows,int k) { return RsString(Text,nome.Port.CellsAt(rows,k),nome.Port.CellsAt(rows,k+1)); }

    private static byte[] Utf8(string s) { return System.Text.Encoding.UTF8.GetBytes(s); }

    // --- THE IMAGES (P7.2 slice 3c) -----------------------------------------

    // Every `<img>` the resolve phase reached, by element, and how dense the
    // picture it ended up with is.
    private readonly System.Collections.Generic.Dictionary<int, nome.Image>
        images = new System.Collections.Generic.Dictionary<int, nome.Image>();
    private readonly System.Collections.Generic.Dictionary<int, int>
        imgDensity = new System.Collections.Generic.Dictionary<int, int>();
    // The same answers for an image a VALUE names, keyed by the element, the
    // property row, WHICH image -- because `background-image` takes a list -- and
    // WHICH PSEUDO-ELEMENT, 0 being the element's own value (D778).
    private readonly System.Collections.Generic.Dictionary<string, nome.Image>
        cssImages =
        new System.Collections.Generic.Dictionary<string, nome.Image>();
    private readonly System.Collections.Generic.Dictionary<string, int>
        cssDensity = new System.Collections.Generic.Dictionary<string, int>();
    // The same answers BY RESOLVED URL -- SPEC §5.3 rule 7: a document that names
    // one picture in forty places holds it once, and two places that name it hold
    // the SAME `Image` rather than two with equal numbers.
    private readonly System.Collections.Generic.Dictionary<string, nome.Image>
        imgByURL =
        new System.Collections.Generic.Dictionary<string, nome.Image>();

    private static string Key(int el, int prop, int n, int code) {
        return System.FormattableString.Invariant($"{el}:{prop}:{n}:{code}");
    }

    private static nome.Image BindImage(nome.Port.Cells info,nome.Port.Bytes kind) {
        return new nome.Image { Info=info, Width=nome.Port.CellsAt(info,0), Height=nome.Port.CellsAt(info,1), Kind=RsString(kind,0,nome.Port.BytesLen(kind)) };
    }
    private static nome.Image DecodeImage(nome.Engine e,byte[] b,byte[] identity,int mode) {
        var info=nome.Port.NewCells(); var kind=nome.Port.NewBytes();
        lock(e.SvgCache) {nome.Resolveplan.RpImageCached(b,identity,identity,mode,e.SvgCache,info,kind);}
        return BindImage(info,kind);
    }

    public int[] ImageOf(int el) {
        if (!images.ContainsKey(el)) {
            return new int[] {0, 0, 0};
        }
        nome.Image im = images[el];
        if (im.Kind.Length == 0) {
            return new int[] {0, 0, 0};
        }
        int d = imgDensity.ContainsKey(el) && imgDensity[el] > 0
            ? imgDensity[el] : nome.Srcset.SsOne();
        return new int[] { AtDensity(im.Width, d), AtDensity(im.Height, d), 1 };
    }

    // An element's image as it was fetched, ENCODED -- an empty array when the
    // element has none. SPEC §9.1 carries these so that painting a bundled
    // document needs no fetch.
    public byte[] ImageBytes(int el) {
        return images.ContainsKey(el) ? images[el].Bytes : new byte[0];
    }

    // Whether two elements were given ONE image, which is SPEC §5.3 rule 7's
    // answer and not a comparison of sizes: two separate fetches of one file hold
    // the same numbers, so numbers cannot tell the two apart.
    public bool SameImage(int a, int b) {
        if (!images.ContainsKey(a) || !images.ContainsKey(b)) {
            return false;
        }
        return object.ReferenceEquals(images[a], images[b]);
    }

    private static int AtDensity(int px,int den) { return nome.Resolveplan.RpDensity(px,den); }

    // The intrinsic size of the nth image a computed value names --
    // `background-image: url(cat.png)` is n = 0 -- and false when there is no nth
    // image, or its URL did not resolve, or what came back was not an image this
    // build reads.
    //
    // AN INHERITED ONE COUNTS. `list-style-image` inherits, so a child that
    // declares nothing still has the image its parent's declaration named; the
    // walk asks the resolver, and the resolver is what already knows that.
    public int[] ImageIn(int el, string property, int n) {
        int row = PropRow(property);
        if (row == NO_ROW) {
            return new int[] {0, 0, 0};
        }
        string k = Key(el, row, n, 0);
        if (!cssImages.ContainsKey(k)) {
            return new int[] {0, 0, 0};
        }
        nome.Image im = cssImages[k];
        if (im.Kind.Length == 0) {
            return new int[] {0, 0, 0};
        }
        int d = cssDensity.ContainsKey(k) && cssDensity[k] > 0
            ? cssDensity[k] : nome.Srcset.SsOne();
        return new int[] { AtDensity(im.Width, d), AtDensity(im.Height, d), 1 };
    }

        // --- THE FACES (P7.2 slice 3b) ------------------------------------------

    // Every `@font-face` this document reached, by resolved URL -- SPEC §5.3
    // rule 7 for a parsed font: one file unwrapped once, however many rules name
    // it.
    private readonly System.Collections.Generic.Dictionary<string, nome.Face>
        faceByURL =
        new System.Collections.Generic.Dictionary<string, nome.Face>();
    // Every `@font-face` the resolve phase filled, in the order the document
    // declared them.
    private readonly System.Collections.Generic.List<nome.Face> faces =
        new System.Collections.Generic.List<nome.Face>();
    // The computed-text table `nome.usedtext` reads (D1034): interned texts, a
    // start, a length and a writer per (node, slot), and the intern map; and
    // `nome.usedlen`'s font sizes and lengths over it (D1038). Dropped when the
    // cascade runs again.
    private readonly nome.Port.Bytes utb = nome.Port.NewBytes();
    private byte[] utText = new byte[0];
    private readonly nome.Port.Cells utRows = nome.Port.NewCells();
    private readonly nome.Port.Cells utSeen = nome.Port.NewCells();
    // Every declaration's text, kept as each sheet is handed in
    // (`cw-sheet-texts`, D1106) -- what `nome.substitute` reads.
    private readonly nome.Port.Bytes cdt = nome.Port.NewBytes();
    private readonly nome.Port.Cells utSizes = nome.Port.NewCells();
    // The viewport the used lengths are filled against (D1225): the config's
    // until a projection makes its first page's page area current.
    private bool vpSet;
    private int vpW, vpH;
    private readonly nome.Port.Cells utLens = nome.Port.NewCells();
    // `nome.styleshare`'s four arenas over the table (D1091).
    private readonly nome.Port.Cells[] utShare = {nome.Port.NewCells(),
        nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells()};

    // Every `@font-face` the document declares, fetched and unwrapped, in the
    // order it declared them.
    /// <summary>Fetches every `&lt;object data&gt;` and keeps only WHETHER it
    /// arrived.</summary>
    /// <summary>Builds the box tree and answers its ROOT box, or -1.</summary>
    ///
    /// FIRST CALLER OUTSIDE A GATE (D824). And the cache is a COST guard and not
    /// a correctness one -- rebuilding gives the same tree; the correctness half
    /// is the invalidation, in `Resolve`.
    public int BoxTree(nome.Engine e) {
        if (boxBuilt) {
            return boxRoot;
        }
        nome.Port.Cells d = Display(e);
        nome.Port.Cells g = Generated(e);
        boxes = nome.Port.NewCells();
        boxKids = nome.Port.NewCells();
        boxRoot = nome.Boxtree.BtBuild(boxes, boxKids, nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), Nodes, SlotOf, Text,
            d, g, DocumentElement());
        // A multicol container's own text moves into an anonymous block (D1016).
        Used();
        nome.Layoutfill.LoWrapMulticol(boxes, boxKids, utText, utRows, utSizes, utLens,
            Cfg.RootFontSize, nome.Port.NewCells());
        boxBuilt = true;
        return boxRoot;
    }

    /// <summary>`nome.exclusion`'s `shapes` arena (D1032); see the Go host's
    /// `floatShapes`.</summary>
    internal nome.Port.Cells FloatShapes(nome.Engine e, nome.Port.Cells model) {
        var outs = nome.Port.NewCells();
        int n = BoxCount(e);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el < 0 || nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmFloat()) == 0) continue;
            string v = Value(el, "shape-outside").Trim();
            if (v.Length == 0 || v == "none") continue;
            string mv = Value(el, "shape-margin").Trim();
            Used();
            int margin;
            if (mv.Contains("%")) {
                margin = nome.Usedlen.UlPctAdd(utText, utRows, utLens, el,
                    nome.Usedlen.UlShapeMargin());
            } else {
                margin = nome.Usedlen.UlLength(utLens, el, nome.Usedlen.UlShapeMargin());
            }
            byte[] src = System.Text.Encoding.UTF8.GetBytes(v);
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, src);
            var ctx = nome.Port.NewCells();
            int writer = nome.Usedtext.UtWriter(utRows, el, nome.Usedtext.UsShapeOutside());
            nome.Cssvalues.CtxFill(ctx, nome.Usedlen.UlFontSize(utSizes, writer, Cfg.RootFontSize),
                Cfg.RootFontSize, 0, 0, 0, 0, Vw(), Vh(), 0);
            nome.Exclusion.ExParseOutside(outs, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), ctx, src, toks, b, margin);
        }
        return outs;
    }

    /// <summary>Fills the two arenas `rd-run` reads -- `nome.adjoin`'s facts and
    /// `nome.blocklayout`'s box model -- one row per box in box order.</summary>
    ///
    /// THE SECOND OF THE PROJECTION DRIVER'S THREE PREREQUISITES (D824). And the
    /// logical-to-physical mapping is ASKED, not copied: `wm-physical` turns a
    /// logical term plus a mode into a side, because writing 6.4's table out here
    /// would be a fifth copy of a table kin owns.
    /// <summary>Kin fills layout facts.</summary>
    public int LayoutFacts(nome.Engine e, nome.Port.Cells facts,
                           nome.Port.Cells model) {
        BoxTree(e);
        Used();
        return nome.Layoutfill.LoLayoutFacts(boxes, boxKids, Nodes, Text, utText, utRows, utSizes, utLens,
            ImageTable(), WmTable(), gridNames, gridText, nome.Port.NewCells(), boxRoot,
            Cfg.RootFontSize, facts, model);
    }

    public int TextPass(nome.Engine e, nome.Port.Cells facts,
        nome.Port.Cells model, nome.Port.Cells lines, nome.Port.Cells heights,
        nome.Port.Cells texts, nome.Port.Cells runs, nome.Port.Cells uni,
        nome.Port.Cells atomics, nome.Port.Cells intr, int inline, int dir) {
        BoxTree(e);
        var fspan = nome.Port.NewCells();
        byte[] fdesc = FaceTable(fspan);
        Used();
        return nome.Textpass.TpTextPass(boxes, boxKids, Nodes, Attrs, Text, utText, utRows,
            utSizes, utLens, WmTable(), ImageTable(), FaceBlobs(), fdesc, fspan, facts,
            model, lines, heights, texts, runs, uni, atomics, intr, nome.Port.NewCells(),
            AutoBlock, LinkRows, boxRoot, inline, dir, Cfg.RootFontSize);
    }

    /// <summary>SPEC 5.6's face table (D1054): every face's descriptor text
    /// concatenated, with a start and a length a face into it.</summary>
    internal byte[] FaceTable(nome.Port.Cells fspan) {
        var fdesc = new System.Collections.Generic.List<byte>();
        foreach (var f in faces) {
            byte[] d = System.Text.Encoding.UTF8.GetBytes(f.Descr);
            nome.Port.CellsPush(fspan, fdesc.Count);
            nome.Port.CellsPush(fspan, d.Length);
            fdesc.AddRange(d);
        }
        return fdesc.ToArray();
    }

    /// <summary>And every face's sfnt, in the order they were declared.</summary>
    internal byte[][] FaceBlobs() {
        var fb = new byte[faces.Count][];
        for (int i = 0; i < fb.Length; i++) {
            fb[i] = faces[i].Sfnt;
        }
        return fb;
    }

    /// <summary>SPEC 2.2's loop, `PjProject` (HK.4), over this document's
    /// tables: the text, the rounds, the settle check and every placement.
    /// The Go host's `Project` has the rest.</summary>
    internal int ProjectLoop(nome.Port.Cells facts, nome.Port.Cells model,
        nome.Port.Cells brk, nome.Port.Cells shapes, nome.Port.Cells frags,
        nome.Port.Cells placed, nome.Port.Cells windows, nome.Port.Cells texts,
        nome.Port.Cells runs, nome.Port.Cells uni, nome.Port.Cells outp,
        nome.Port.Cells info, nome.Port.Cells geo, nome.Medium m) {
        var fspan = nome.Port.NewCells();
        byte[] fdesc = FaceTable(fspan);
        Used();
        var imgs=ImageTable();
        nome.Projloop.PjProject(boxes, boxKids, Nodes, Attrs, Text, utText, utRows,
            utSizes, utLens, WmTable(), imgs, FaceBlobs(), fdesc, fspan, facts,
            model, brk, shapes, gridNames, gridText, AutoBlock, LinkRows, frags, placed,
            windows, texts, runs, uni, outp, info, cw[8], cdt, cw[3], cw[4], pgen, pimg, gcx, Style, StyleIndex, Cnames, Ctext, geo, boxRoot, m.Inline, m.FirstRoom,
            m.NextRoom, m.Mode, m.Dir, Cfg.RootFontSize, Vw(), Vh());
        return nome.Emitfile.EfSvgRequest(imgs,CssImageTable());
    }

    /// <summary>`nome.layoutfill`'s `wmd` arena (SPEC 5.6): each node's
    /// writing mode and direction as the cascade folded with them
    /// (D561).</summary>
    private nome.Port.Cells WmTable() {
        nome.Cascadeloop.CwWmGrow(cw[6], Nodes);
        return cw[6];
    }

    // The document's line-name arenas (D991); the Go host's `gridIdents`.
    private readonly nome.Port.Cells gridNames = nome.Port.NewCells();
    private readonly nome.Port.Cells gridText = nome.Port.NewCells();

    /// <summary>The box arena, for `Engine.Project`.</summary>
    internal nome.Port.Cells BoxesArena() { return boxes; }

    /// <summary>And the kid arena beside it.</summary>
    internal nome.Port.Cells BoxKidsArena() { return boxKids; }

    /// <summary>`nome.paintfill`'s `imgs` arena (SPEC 5.6): each node's
    /// `ImageOf`, -1 and -1 for none.</summary>
    private nome.Port.Cells ImageTable() {
        var imgs=nome.Port.NewCells(); nome.Resolveplan.RpNaturalBegin(imgs,nome.Dom.NodeCount(Nodes));
        foreach (var entry in images) {
            int el=entry.Key; var im=entry.Value; if (im==null) continue;
            nome.Resolveplan.RpNatural(im.Info,System.Text.Encoding.UTF8.GetBytes(im.Kind),(imgDensity.ContainsKey(el)?imgDensity[el]:0),el,imgs);
        }
        return imgs;
    }

    /// <summary>`nome.paintfill`'s `bgx`, `bgl` and `bgn` arenas (SPEC 5.6),
    /// which `PfLayerTables` builds from the table and `CssImageTable`.</summary>
    private nome.Port.Cells[] LayerTables() {
        Used();
        nome.Port.Cells bgx = nome.Port.NewCells();
        nome.Port.Cells bgl = nome.Port.NewCells();
        nome.Port.Cells bgn = nome.Port.NewCells();
        nome.Paintfill.PfLayerTables(Nodes, utText, utRows, CssImageTable(), bgx, bgl, bgn);
        return new nome.Port.Cells[] {bgx, bgl, bgn};
    }

    /// <summary>`nome.paintfill`'s `cimg` arena (SPEC 5.6): every picture the
    /// resolve phase fetched for a computed value, by its key, with its natural
    /// size after its density (-1 and -1 for bytes no codec reads).</summary>
    private nome.Port.Cells CssImageTable() {
        var output=nome.Port.NewCells();
        foreach (var en in cssImages) {
            string[] k=en.Key.Split(':'); nome.Image im=en.Value; cssDensity.TryGetValue(en.Key,out int density);
            nome.Resolveplan.RpCssNatural(im==null?nome.Port.NewCells():im.Info,
                im==null?new byte[0]:System.Text.Encoding.UTF8.GetBytes(im.Kind),
                int.Parse(k[0], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[1], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[2], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[3], System.Globalization.CultureInfo.InvariantCulture),density,output);
        }
        return output;
    }

    internal byte[][] EmissionPictures(nome.Engine e, nome.Port.Cells keys) {
        BoxTree(e);
        Used();
        nome.Port.Cells[] lt = LayerTables();
        nome.Emitfile.EfPictureKeys(boxes, Nodes, utText, utRows, ImageTable(), pgen, lt[0], lt[2], keys);
        byte[][] output = new byte[nome.Port.CellsLen(keys) / 3 * 3][];
        for (int i = 0; i < output.Length / 3; i++) {
            int el = nome.Port.CellsAt(keys, i * 3), prop = nome.Port.CellsAt(keys, i * 3 + 1), n = nome.Port.CellsAt(keys, i * 3 + 2);
            nome.Image im = prop < 0 ? (images.ContainsKey(el) ? images[el] : null) : (cssImages.ContainsKey(Key(el, prop, n, 0)) ? cssImages[Key(el, prop, n, 0)] : null);
            output[i * 3] = im == null ? new byte[0] : System.Text.Encoding.UTF8.GetBytes(im.Kind);
            output[i * 3 + 1] = im == null ? new byte[0] : im.Bytes;
            var vector=nome.Port.NewBytes(); if (im!=null) nome.Resolveplan.RpVector(im.Info,vector);
            output[i * 3 + 2]=nome.Port.BytesBlob(vector);
        }
        return output;
    }

    internal void EmitFile(nome.Projection p, nome.Projection.PaintInputs paint, byte[][] pictures, int bgBase, nome.Port.Cells output) {
        p.EmitFile(paint, pictures, bgBase, FaceBlobs(), boxes, Nodes, Attrs, Text, utText, utRows,
            System.Text.Encoding.UTF8.GetBytes(BaseURL()), LinkRows, output, LimitCounters, cw[8]);
    }

    /// <summary>The paint inputs every page reads, `EpPaintInputs` (HK.4):
    /// the order with its opacity groups and the paint arenas, over this
    /// document's tables and a projection's placements and text rows.</summary>
    internal void PaintInputs(nome.Engine e, nome.Port.Cells frags, nome.Port.Cells placed,
            nome.Port.Cells texts, nome.Port.Cells steps, nome.Port.Cells colours,
            nome.Port.Cells borders, nome.Port.Cells radii, nome.Port.Cells images,
            nome.Port.Cells lattice, nome.Port.Cells index, nome.Port.Cells tags,
            int pvw, int pvh) {
        UseViewport(pvw, pvh);
        BoxTree(e);
        Used();
        nome.Port.Cells[] lt = LayerTables();
        nome.Emitloop.EpTablePaintInputs(boxes, boxKids, Nodes, utText, utRows, utSizes,
            utLens, ImageTable(), lt[0], lt[1], placed, texts, steps, colours,
            borders, radii, images, lattice, index, Cfg.RootFontSize,
            pvw, pvh, Attrs, Text, tags, frags);
    }

    /// <summary>`nome.paint`'s box arena: `PfPaintBoxes` (HK.2).</summary>
    public int PaintBoxes(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        return nome.Paintfill.PfPaintBoxes(boxes, boxKids, Nodes, utText, utRows,
            utLens, ImageTable(), outp);
    }

    /// <summary>`nome.dlbuild`'s colour arena: `PfBackgrounds`
    /// (HK.2).</summary>
    public int Backgrounds(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        return nome.Paintfill.PfBackgrounds(boxes, Nodes, utText, utRows, utLens,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), outp);
    }

    /// <summary>`nome.dlbuild`'s image arena: `PfImages` (HK.2).</summary>
    public int Images(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        return nome.Paintfill.PfImages(boxes, Nodes, utText, utRows, utSizes,
            ImageTable(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), Cfg.RootFontSize, Vw(), Vh(), outp);
    }

    /// <summary>An element's image as a PNG's bytes, or null for one that is
    /// not one.</summary>
    internal byte[] PngOf(int el) {
        if (!images.ContainsKey(el) || images[el].Kind != "png") {
            return null;
        }
        return images[el].Bytes;
    }

    /// <summary>An element's image as a JPEG's bytes, or null for one that is
    /// not one.</summary>
    internal byte[] JpegOf(int el) {
        if (!images.ContainsKey(el) || images[el].Kind != "jpeg") {
            return null;
        }
        return images[el].Bytes;
    }

    /// <summary>`nome.dlbuild`'s background-image arena: `PfLattices`
    /// (HK.2).</summary>
    public int Lattices(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        nome.Port.Cells[] lt = LayerTables();
        return nome.Paintfill.PfLattices(boxes, utText, utRows, utSizes, lt[0], lt[1],
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), Cfg.RootFontSize,
            Vw(), Vh(), outp);
    }

    /// <summary>`nome.dlbuild`'s radii arena: `PfRadii` (HK.2).</summary>
    public int Radii(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        return nome.Paintfill.PfRadii(boxes, Nodes, utText, utRows, utSizes,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            Cfg.RootFontSize, Vw(), Vh(), outp);
    }

    /// <summary>`nome.dlbuild`'s border arena: `PfBorders` (HK.2).</summary>
    public int Borders(nome.Engine e, nome.Port.Cells outp) {
        BoxTree(e);
        Used();
        return nome.Paintfill.PfBorders(boxes, Nodes, utText, utRows, utLens,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), outp);
    }

    /// <summary>How many boxes the tree has.</summary>
    public int BoxCount(nome.Engine e) {
        BoxTree(e);
        return nome.Boxtree.BxCount(boxes);
    }

    /// <summary>One field of one box -- `Boxtree.Bf*` names them.</summary>
    public int BoxAt(nome.Engine e, int box, int field) {
        BoxTree(e);
        return nome.Boxtree.BxAt(boxes, box, field);
    }

    /// <summary>The `i`th child of a box, by its place in that run.</summary>
    public int BoxKid(nome.Engine e, int box, int i) {
        BoxTree(e);
        return nome.Port.CellsAt(boxKids,
            nome.Boxtree.BxAt(boxes, box, nome.Boxtree.BfFirst()) + i);
    }

    // Which index a sheet sits at, because `DeclText` takes one -- and a face's
    // family descriptor is read through the same door every declaration is.
    private int SheetIndexOf(nome.StyleSheet sh) {
        for (int i = 0; i < Sheets.Count; i++) {
            if (object.ReferenceEquals(Sheets[i], sh)) {
                return i;
            }
        }
        for (int i = 0; i < Inline.Count; i++) {
            if (object.ReferenceEquals(Inline[i], sh)) {
                return Sheets.Count + i;
            }
        }
        return -1;
    }

    // How many `@font-face` faces the resolve phase filled.
    public int FaceCount() {
        return faces.Count;
    }

    // One of them, in the order the document declared them, as
    // `{family, unitsPerEm, kind}`.
    public string[] FaceAt(int i) {
        if (i < 0 || i >= faces.Count) {
            return new string[] {"", "0", ""};
        }
        nome.Face f = faces[i];
        return new string[] { f.Family, f.UnitsPerEm.ToString(System.Globalization.CultureInfo.InvariantCulture), f.Kind };
    }

    // The sfnt of the ith face, which is what stage 2 shapes with.
    public byte[] FaceBytes(int i) {
        if (i < 0 || i >= faces.Count) {
            return new byte[0];
        }
        return faces[i].Sfnt;
    }

    // The document's own base, which is `<base href>` resolved against the
    // config's -- `nome.docurl`'s answer, because which `<base>` counts and what
    // happens to an invalid one are HTML's rules and not a host's.
    internal string BaseURL() {
        string cfgBase = Cfg.BaseURL == null ? "" : Cfg.BaseURL;
        var outc = nome.Port.NewCells();
        var recs = nome.Port.NewCells();
        var tmp = nome.Port.NewCells();
        var inb = nome.Port.NewCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
        // allocate for itself.
        var i1 = nome.Port.NewCells();
        var i2 = nome.Port.NewCells();
        var i3 = nome.Port.NewCells();
        var i4 = nome.Port.NewCells();
        var i5 = nome.Port.NewCells();
        int cfgRec = -1;
        if (cfgBase.Length > 0) {
            byte[] b = System.Text.Encoding.UTF8.GetBytes(cfgBase);
            for (int i = 0; i < b.Length; i++) {
                nome.Port.CellsPush(inb, b[i] & 0xff);
            }
            cfgRec = nome.Url.Parse(outc, recs, tmp, inb, 0,
                                    nome.Port.CellsLen(inb), -1,
                                    i1, i2, i3, i4, i5);
            if (nome.Port.CellsAt(recs, cfgRec + nome.Url.UfValid()) != 1) {
                cfgRec = -1;
            }
        }
        int r = nome.Docurl.DocumentBase(outc, recs, tmp, inb, Nodes, Attrs,
                                         Text, Root, cfgRec, i1, i2, i3, i4,
                                         i5);
        if (r < 0 || nome.Port.CellsAt(recs, r + nome.Url.UfValid()) != 1) {
            return cfgBase;
        }
        var sink = nome.Port.NewCells();
        nome.Url.Serialize(sink, outc, recs, r);
        var bs = new byte[nome.Port.CellsLen(sink)];
        for (int i = 0; i < bs.Length; i++) {
            bs[i] = (byte) nome.Port.CellsAt(sink, i);
        }
        return System.Text.Encoding.UTF8.GetString(bs);
    }

    // THE CASCADE: `nome.cascadeloop` (HK.6) over each sheet, then each `style`
    // attribute -- and what the last cascade made dropped, the pseudo-elements'
    // arenas with it (D778). The Go half has why.
    internal void Cascade(nome.Engine e) {
        pstyle.Clear();
        nome.Port.BytesDrop(utb, 0);
        utText = new byte[0];
        nome.Port.CellsDrop(utRows, 0);
        nome.Port.CellsDrop(utSeen, 0);
        nome.Port.CellsDrop(utSizes, 0);
        nome.Port.CellsDrop(utLens, 0);
        Inline.Clear();
        foreach (var kv in Lys) {
            nome.Layers.LyOrder(kv.Value, Ords[kv.Key]);
        }
        // THE `style` ATTRIBUTES, each a sheet of its own -- the Go half's
        // `cascade` is the argument for every step (D577, D608, D564, D175).
        var inlineEl = new System.Collections.Generic.List<int>();
        foreach (int el in Elements()) {
            string v = Attr(el, "style");
            if (v.Trim().Length == 0) {
                continue;
            }
            byte[] ab = System.Text.Encoding.UTF8.GetBytes(v);
            var istyle = new nome.StyleSheet(ab, nome.Cascade.OrAuthor(), 0,
                                             true);
            nome.Csstokens.CssTokenize(istyle.Toks, ab);
            // THE LEXICON, exactly as `BuildSheet` gives it to a sheet's bytes
            // (D608): an attribute is a sheet for this purpose too, and a
            // shorthand expanded below reads text the attribute may not contain.
            if (nome.Shorthand.SynBase(ab) < 0) {
                var grown = new byte[ab.Length
                                     + nome.Shorthand.SynText.Length];
                System.Array.Copy(ab, 0, grown, 0, ab.Length);
                for (int i = 0; i < nome.Shorthand.SynText.Length; i++) {
                    grown[ab.Length + i] = (byte) nome.Shorthand.SynText[i];
                }
                ab = grown;
                istyle.Src = ab;
            }
            istyle.At = nome.Sheet.BuildStyle(istyle.Rules, istyle.Decls,
                istyle.Sels, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), ab, istyle.Toks);
            // THE SAME VALIDITY PASS EVERY SHEET GETS. An attribute is not a
            // place where an invalid declaration becomes valid, and skipping it
            // would let `style="width: 1s"` reach the cascade where
            // `p { width: 1s }` cannot (D564).
            nome.Values.CheckSheet(nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), istyle.Rules, istyle.Decls, ab,
                istyle.Toks);
            // AND THE SHORTHANDS, AFTER the prune, for the reason `BuildSheet`'s
            // own order is in that order: a declaration whose value its property
            // cannot take is dropped before it can be spread over four longhands
            // (D175).
            nome.Shorthand.ShExpand(istyle.Rules, istyle.Decls,
                nome.Port.NewCells(), istyle.Toks, ab, nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells());
            Inline.Add(istyle);
            inlineEl.Add(el);
        }
        // `:defined` READS THIS, and an EMPTY arena would make every custom
        // element answer undefined however it was registered.
        nome.Port.Cells reg = DefinedRegistry(e);
        // `nome.cascadeloop` (HK.6): each sheet in the cascade's order, then
        // each attribute, then the loop. The Go half has why.
        nome.Port.Cells[] c = cw;
        int n = nome.Cascadeloop.CwBegin(c[0], c[1], c[2], c[3], c[4], c[5],
            c[6], c[7], cdt, c[8], c[9], c[10], Nodes, Attrs, Text, Root);
        foreach (nome.StyleSheet sh in Sheets) {
            LayerArenas(sh.Origin);
            nome.Cascadeloop.CwSheet(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                c[8], c[9], c[10], sh.Rules, sh.Decls, sh.Sels, sh.Src, sh.Toks,
                sh.Owner, Ords[sh.Origin], sh.Applies, Nodes, Attrs, Text,
                SlotOf, reg, sh.Tree, sh.Origin, sh.Ctx, 0, n);
        }
        for (int k = 0; k < Inline.Count; k++) {
            nome.StyleSheet istyle = Inline[k];
            nome.Cascadeloop.CwInline(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                istyle.Rules, istyle.Decls, istyle.Src, istyle.Toks, istyle.At,
                inlineEl[k]);
        }
        nome.Cascadeloop.CwCascade(c[0], c[1], c[2], c[3], c[4], c[5], c[7],
            c[6], Nodes, Style, StyleIndex);
    }

    // The sheet a candidate names, WHICH MAY BE A `style` ATTRIBUTE rather than a
    // stylesheet: the candidates carry an index PAST THE END of the sheet list and
    // this answers from the inline store. One number space, two kinds of thing,
    // and one place that knows. D569.
    private nome.StyleSheet SheetAt(int which) {
        if (which < Sheets.Count) {
            return Sheets[which];
        }
        return Inline[which - Sheets.Count];
    }

    private static bool Blank(byte c) {
        return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
               || c == 0x0b;
    }

    // What `PropRow` answers for a name nothing knows. AND IT CANNOT BE -1: a
    // CUSTOM property's row is itself negative -- `custom/cp-key` packs the index
    // into the sign -- so `row < 0` is true for every one of them.
    private const int NO_ROW = -1 << 31;

    private int PropRow(string property) {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(property);
        if (property.StartsWith("--", System.StringComparison.Ordinal)) {
            int i = nome.Custom.CnFind(Cnames, Ctext, nb, 0, nb.Length);
            if (i < 0) {
                return NO_ROW;
            }
            return nome.Custom.CpKey(i);
        }
        int r = nome.Propname.PropertyRow(nb, 0, nb.Length);
        if (r >= 0) {
            return r;
        }
        return NO_ROW;
    }

    // --- A PSEUDO-ELEMENT'S CASCADE (P7.2 slice 4) --------------------------

    // The code `nome.selectors` gives a pseudo-element's name, and -1 for a name
    // that is not one of the five it has.
    //
    // THE HOST SPELLS THE KEYWORD AND kin OWNS THE CODE, which is D518's division
    // for a medium and D561's for a writing mode: a number typed here would drift
    // the moment the table was reordered, and a name does not.
    private static int PseudoCode(string name) {
        return nome.Selectors.PseudoName(System.Text.Encoding.UTF8.GetBytes(name.Trim().ToLowerInvariant()));
    }

    // The cascade's answer for one of an element's pseudo-elements, cascaded ON
    // DEMAND and kept.
    //
    // ON DEMAND, because which pseudo-elements a document has is not a question
    // anything asks until something asks for one: a pass per code per document
    // would be five cascades for the documents that use none.
    private nome.Port.Cells PseudoStyle(nome.Engine e, string pseudo) { return PseudoStyleCode(e,PseudoCode(pseudo)); }

    private nome.Port.Cells PseudoStyleCode(nome.Engine e,int code) {
        if (code < 0) {
            return null;
        }
        if (pstyle.ContainsKey(code)) {
            return pstyle[code];
        }
        var made = nome.Port.NewCells();
        if (nome.Port.CellsLen(cw[0]) > 0) {
            nome.Cascadeloop.CwPseudo(cw[0], cw[1], cw[2], cw[3], cw[4], cw[5],
                cw[7], cw[6], made, code);
        }
        pstyle[code] = made;
        return made;
    }

    // WHAT THE CASCADE DECIDED for a property on one of an element's
    // pseudo-elements: the winning declaration's own text, and "" when nothing
    // declared it.
    //
    // THE CASCADE AND NOT THE VALUE, which is the difference `PseudoValue` carries
    // one sentence of CSS further -- so `p { color: red }` contributes NOTHING
    // here for that `p`'s `::before`. D776.
    public string PseudoWinner(nome.Engine e, int el, string pseudo,
                               string property) {
        nome.Port.Cells st = PseudoStyle(e, pseudo);
        if (st == null) {
            return "";
        }
        int row = PropRow(property);
        if (row == NO_ROW) {
            return "";
        }
        int r = nome.Computed.SvFind(st, nome.Port.NewCells(), el, row, 0, 1);
        if (r < 0) {
            return "";
        }
        var outv = nome.Port.NewBytes();
        nome.Substitute.SuDeclText(cdt, cw[3], cw[4],
            nome.Computed.SvAt(st, r, nome.Computed.VfSheet()),
            nome.Computed.SvAt(st, r, nome.Computed.VfDecl()), outv);
        return System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(outv));
    }

    // The COMPUTED value of a property on one of an element's pseudo-elements --
    // what the box that pseudo-element generates renders with.
    //
    // WHERE `PseudoWinner` ANSWERS THE CASCADE, THIS ANSWERS THE VALUE, and the
    // difference is one sentence of CSS: a pseudo-element INHERITS FROM ITS
    // ORIGINATING ELEMENT. So `p { color: red }` contributes nothing to that `p`'s
    // `::before` cascade and the `::before` box still renders in red, because
    // inheritance is the computed-value stage's and not the cascade's. D776.
    //
    // THE INHERITANCE IS ONE HOP INTO ANOTHER ARENA: what it inherits is not the
    // parent's pseudo-element but the ELEMENT's own computed value, so the walk is
    // not `cv-specified`'s -- that one walks `nodes` and would read an ANCESTOR's
    // `::before`.
    public string PseudoValue(nome.Engine e, int el, string pseudo,
                              string property) {
        int row = PropRow(property);
        if (row == NO_ROW) {
            return "";
        }
        // A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE HAS NO VALUE TO ANSWER,
        // which is SPEC's rule for a name that is not a property applied to a
        // name that is not a pseudo-element: the answer for "there is no value"
        // is no text, and a sentinel would be a value. Without it `PseudoCode`
        // maps an unknown name to -1, which already means THE ELEMENT ITSELF,
        // and `::placeholder`'s `content` answered `normal`.
        if (PseudoCode(pseudo) < 0) {
            return "";
        }
        var outv = nome.Port.NewBytes();
        nome.Substitute.SuPseudoValue(Style, StyleIndex, Nodes, Cnames, Ctext,
            cdt, cw[3], cw[4], PseudoStyle(e, pseudo), PseudoCode(pseudo), el,
            row, outv);
        return System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(outv));
    }

        // The computed value of a property on an element, as CSS text -- or the
    // property's initial value when nothing declared it.
    //
    // A STRING, because a computed value is not one thing: a length is a number,
    // a colour is four, a keyword is itself. Answering it as text is what every
    // stage before layout actually wants.
    //
    // WITH `var()` GONE, which is what makes it a COMPUTED value rather than a
    // declared one -- and no length coercion, for the reason `bb computed` gives.
    public string Value(int el, string property) {
        int row = PropRow(property);
        if (row == NO_ROW) {
            return "";
        }
        return ValueRow(el, row);
    }

    /// The computed-text table `nome.usedtext` reads (D1034), filled by
    /// `su-fill` (D1106) and extended to every node made since it was last
    /// asked; see the Go host's `used`.
    private void Used() {
        if (nome.Usedtext.UtNodeCount(utRows)
                < nome.Dom.NodeCount(Nodes)) {
            nome.Substitute.SuFill(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
                cw[3], cw[4], utb, utRows, utSeen, utShare[0], utShare[1],
                utShare[2], utShare[3]);
            utText = nome.Port.BytesBlob(utb);
        }
        if (nome.Port.CellsLen(utSizes) >= nome.Dom.NodeCount(Nodes)) {
            return;
        }
        var ufspan = nome.Port.NewCells();
        byte[] ufdesc = FaceTable(ufspan);
        nome.Unitfaces.UfUsedFill(FaceBlobs(), ufdesc, ufspan, utText, utRows,
            Nodes, utSizes, utLens,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            utShare[1], Cfg.RootFontSize, Vw(), Vh());
    }

    /// <summary>The viewport viewport units resolve against (D1225): the
    /// config's until a projection makes its first page's page area
    /// current.</summary>
    internal int Vw() { return vpSet ? vpW : Cfg.ViewportWidth; }
    internal int Vh() { return vpSet ? vpH : Cfg.ViewportHeight; }

    /// <summary>Makes `w` by `h` the viewport and drops the used lengths
    /// filled against another one; `Used` refills them.</summary>
    internal void UseViewport(int w, int h) {
        bool moved = Vw() != w || Vh() != h;
        vpSet = true; vpW = w; vpH = h;
        if (moved) {
            nome.Port.CellsDrop(utSizes, 0);
            nome.Port.CellsDrop(utLens, 0);
        }
    }

    /// <summary>Kin's viewport for a projection onto `m` (D1225): the guess
    /// before the used lengths are filled.</summary>
    internal void ViewportGuess(nome.Medium m, nome.Port.Cells vp) {
        nome.Projloop.PjViewportGuess(cw[8], cdt, cw[3], cw[4], m.Inline,
            m.FirstRoom, m.NextRoom, m.Mode, m.Dir, Cfg.RootFontSize, vp);
        UseViewport(nome.Port.CellsAt(vp, 0), nome.Port.CellsAt(vp, 1));
    }

    /// <summary>And exactly, once the facts exist: true when it moved from
    /// the guess and the used lengths (so the facts) were dropped.</summary>
    internal bool ViewportExact(nome.Engine e, nome.Port.Cells facts, nome.Port.Cells model,
            nome.Medium m, nome.Port.Cells vp) {
        BoxTree(e);
        Used();
        if (nome.Projloop.PjViewport(boxes, boxKids, Nodes, Text, utText, utRows,
                facts, model, pgen, cw[8], cdt, cw[3], cw[4], Style, StyleIndex,
                Cnames, Ctext, boxRoot, m.Inline, m.FirstRoom, m.NextRoom, m.Mode,
                m.Dir, Cfg.RootFontSize, vp) != 1) {
            return false;
        }
        UseViewport(nome.Port.CellsAt(vp, 0), nome.Port.CellsAt(vp, 1));
        return true;
    }

    /// `Value` for a property already looked up: `su-text` (D1106).
    private string ValueRow(int el, int row) {
        var outv = nome.Port.NewBytes();
        nome.Substitute.SuText(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
            cw[3], cw[4], el, row, outv);
        return System.Text.Encoding.UTF8.GetString(nome.Port.BytesBlob(outv));
    }

        // Whether the parser put the document in quirks mode. KEPT FROM THE PARSER
    // STATE and not re-derived: `nome.tree` decides it while parsing and writes
    // it into `st-doc-quirks`, and a host that handed `build` a fresh state arena
    // and dropped it would have nothing to ask.
    public bool Quirks() {
        return quirks;
    }

    // --- THE TWO ARENAS THE BOX TREE TAKES (P7.2 slice 7) -------------------

    private nome.Port.Cells disp;
    /// <summary>The box tree, made on demand and kept.</summary>
    ///
    /// IT IS A `Document`'s AND NOT A `Projection`'s, which SPEC 2.2.1 decides:
    /// the box tree is built from the Document and the computed display values,
    /// neither of which a page number can move -- and SPEC 8 says a `Document`
    /// answers nothing that needs a medium.
    private nome.Port.Cells boxes;
    private nome.Port.Cells boxKids;
    private int boxRoot = -1;
    private bool boxBuilt = false;
    /// Whether the resolve phase has RUN on this document, which is a different
    /// fact from whether it found anything.
    ///
    /// HTML 15.4.2's SECOND AND THIRD BRANCHES ARE TOLD APART BY EXACTLY THIS.
    /// `an img element that is a key part of the content but ... the image is not
    /// available` and `an img element that represents some text` are different
    /// answers about the same markup, and what separates them is whether the fetch
    /// was ATTEMPTED and failed or has not happened yet.
    private bool resolved = false;
    /// <summary>The `&lt;object&gt;` elements whose `data` the resolve phase
    /// fetched.</summary>
    ///
    /// HTML 15.4: an object that represents its resource is replaced, and any
    /// other object is an ordinary element showing its FALLBACK CONTENT.
    ///
    /// THREE STATES AND NOT TWO: true is arrived, false is SETTLED as nothing,
    /// and ABSENT is "no answer yet" -- a deferred fetch has to be the third,
    /// because SPEC 5.3 rule 8 says NOT YET may be asked again.
    private readonly System.Collections.Generic.Dictionary<int, bool> objects
        = new System.Collections.Generic.Dictionary<int, bool>();
    private nome.Port.Cells pgen;
    // The nodes an image `content` item made (`gn-generate`'s), so `display`
    // can say they are replaced.
    private readonly nome.Port.Cells pimg = nome.Port.NewCells(), gcx = nome.Port.NewCells();

    // The `pgen` arena the box tree takes: what the cascade decided is in each
    // element's `::before`, `::after` and `::marker` and its own `content`, and
    // the nodes that content is in -- `gn-generate` (HK.5). ON DEMAND AND KEPT.
    public nome.Port.Cells Generated(nome.Engine e) {
        if (pgen != null) {
            return pgen;
        }
        Used();
        var outp = nome.Port.NewCells();
        nome.Generated.GnGenerate(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
            cw[3], cw[4], cw[0], cw[1], cw[2], cw[5], cw[7], cw[6], utText, utRows,
            Attrs, CssImageTable(), Text, outp, pimg, gcx);
        var keys = nome.Port.NewCells();
        for (int i=0,n=nome.Generated.GnImageKeys(Nodes,Text,pimg,keys); i<n; i++) {
            int a=i*nome.Generated.GnImageKeyStride(), node=nome.Port.CellsAt(keys,a);
            string k=Key(nome.Port.CellsAt(keys,a+1),nome.Port.CellsAt(keys,a+2),nome.Port.CellsAt(keys,a+3),nome.Port.CellsAt(keys,a+4));
            images[node]=cssImages[k]; imgDensity[node]=cssDensity.ContainsKey(k)?cssDensity[k]:0;
        }
        pgen = outp;
        return outp;
    }

    /// <summary>`nome.display`'s arena: `LoDisplay` (HK.2), over the resolve
    /// phase's `res` table (SPEC 5.6) and the content pass's image
    /// nodes.</summary>
    public nome.Port.Cells Display(nome.Engine e) {
        if (disp != null) {
            return disp;
        }
        Generated(e);
        Used();
        nome.Port.Cells res = nome.Port.NewCells();
        for (int el = 0; el < nome.Dom.NodeCount(Nodes); el++) {
            int v = images.ContainsKey(el) ? 1 : 0;
            if (objects.TryGetValue(el, out bool got)) {
                v += got ? 2 : 4;
            }
            nome.Port.CellsPush(res, v);
        }
        var outp = nome.Port.NewCells();
        nome.Layoutfill.LoDisplay(Nodes, Attrs, Text, utText, utRows, res, resolved ? 1 : 0,
            Root, pimg, nome.Port.NewCells(), nome.Port.NewCells(), outp);
        disp = outp;
        return disp;
    }

        // --- STAGE 0 (P7.2 slice 6) ---------------------------------------------

    // THE RUN THIS DOCUMENT IS BEING EXPANDED BY, or null outside one -- which
    // `ctx.expand` needs, because forcing an element means pushing it onto the SAME
    // path the fixpoint is walking.
    internal nome.Engine.Run Run;

    // One outstanding thing, in the order it was acquired.
    private sealed class Acquisition {
        internal readonly object Thing;
        internal bool Released;

        internal Acquisition(object thing) {
            Thing = thing;
        }
    }

    private readonly System.Collections.Generic.List<Acquisition> acquired =
        new System.Collections.Generic.List<Acquisition>();

    // Where `ctx.resource` fetches, made on first use.
    private nome.Resources expandRes;

    // WHAT THE DOCUMENT ARRIVED WITH, taken once and then replaced. Everything the
    // staleness rule does depends on this being the comment the DOCUMENT carried
    // and not the one the engine just prepended -- and re-reading later would
    // answer with the engine's own registry, which is the bug this exists to have
    // fixed.
    private nome.Port.Cells was;

    // Reads the document's own record and, when the engine prepended one, DETACHES
    // it -- so the document carries exactly one registry comment and it is the one
    // this run wrote.
    //
    // AND TWO OF THEM IS AN ERROR, which SPEC §2.0.1 says in as many words: two are
    // two engines disagreeing about what the document was expanded under, and nome
    // refuses rather than taking whichever was written first.
    internal void TakeRecord(bool prepended) {
        var own = RegistryComments();
        if (prepended && own.Count > 0) {
            own.RemoveAt(0);
        }
        if (own.Count > 1) {
            var found = new System.Text.StringBuilder();
            foreach (int c in own) {
                if (found.Length > 0) {
                    found.Append(" and ");
                }
                found.Append("<!--")
                     .Append(TextAt(nome.Annot.CommentAt(Nodes, c),
                                    nome.Annot.CommentLen(Nodes, c)))
                     .Append("-->");
            }
            throw new System.InvalidOperationException("this document carries "
                + own.Count + " registry comments and a document may carry"
                + " one: " + found + ". Two of them is two engines disagreeing"
                + " about what the document was expanded under, and nome"
                + " refuses rather than taking whichever was written first.");
        }
        was = nome.Port.NewCells();
        if (own.Count == 0) {
            return;
        }
        int rc = own[0];
        int at = nome.Annot.CommentAt(Nodes, rc);
        int span = nome.Annot.CommentLen(Nodes, rc);
        nome.Annot.ReadRegistry(was, nome.Port.NewCells(), Text,
            nome.Annot.PayloadAt(Text, at, span),
            nome.Annot.PayloadLen(span));
        if (prepended) {
            nome.Dom.Detach(Nodes, rc);
        }
    }

    // Every `nome:registry` comment UNDER THE ROOT, in document order -- which is
    // where the engine prepends one and where a document carries its own.
    private System.Collections.Generic.List<int> RegistryComments() {
        var outp = new System.Collections.Generic.List<int>();
        for (int c = nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            if (nome.Annot.RegistryComment(Nodes, Text, c) == 1) {
                outp.Add(c);
            }
        }
        return outp;
    }

    // PACKAGE-VISIBLE BECAUSE THE FIXPOINT IS THE ENGINE'S. `xd-next` is given what
    // the document RECORDS as well as what the engine registers.
    internal nome.Port.Cells RecordedRegistry() {
        if (was == null) {
            was = nome.Port.NewCells();
        }
        return was;
    }

    // Whether a node is still in the tree -- which an expansion may change, because
    // replacing a subtree orphans everything under it.
    internal bool IsLive(int n) {
        return nome.Expand.Live(Nodes, n, Root) == 1;
    }

    // Something from the provider. Null when none is registered.
    internal object Acquire(string key, object options) {
        if (Cfg.TheProvider == null) {
            return null;
        }
        object thing = Cfg.TheProvider.Acquire(key, options);
        acquired.Add(new Acquisition(thing));
        return thing;
    }

    // One given back early, and a second release is a NO-OP.
    //
    // THE LAST MATCHING ACQUISITION, not the first: acquiring one key twice and
    // releasing once should give back the later one, so that what is left
    // outstanding is the one that was held longest.
    //
    // AND `same` IS IDENTITY AND NOT `Equals`, because a thing is OPAQUE: two
    // handles an embedder considers equal are still two acquisitions, and releasing
    // one must not give back the other. Identity is the only answer that cannot be
    // wrong here -- and it is as precise as C# can be, which is the same rule the
    // Go half states from the other side, where a string cannot be told from an
    // equal one at all.
    internal void Release(object thing) {
        for (int i = acquired.Count - 1; i >= 0; i--) {
            Acquisition a = acquired[i];
            if (a.Released || !object.ReferenceEquals(a.Thing, thing)) {
                continue;
            }
            a.Released = true;
            Cfg.TheProvider.Release(thing);
            return;
        }
    }

    // Everything still outstanding, given back IN REVERSE ORDER -- SPEC §2.0.2, so
    // an expander that forgets does not leak. Reverse because an acquisition made
    // while another was held may depend on it, exactly as a stack of `finally`s
    // does.
    /// How many acquisitions are still outstanding.
    ///
    /// WORTH EXPOSING because the lifecycle is otherwise invisible from outside:
    /// "every acquisition released by the time the run has ended" (SPEC 2.0.2) is
    /// a claim a gate can only check by asking.
    public int Outstanding() {
        int n = 0;
        foreach (var a in acquired) {
            if (!a.Released) {
                n++;
            }
        }
        return n;
    }

    internal void ReleaseAll() {
        for (int i = acquired.Count - 1; i >= 0; i--) {
            Acquisition a = acquired[i];
            if (a.Released) {
                continue;
            }
            a.Released = true;
            if (Cfg.TheProvider != null) {
                Cfg.TheProvider.Release(a.Thing);
            }
        }
        acquired.Clear();
    }

    // What an expander recorded on an element, out of the `nome:expanded`
    // annotation where `apply-answer` put it -- as `{state, "1"}` or `{"", "0"}`.
    //
    // ABSENT IS NOT EMPTY, and the LENGTH cannot say which: a payload of length zero
    // is exactly what an expander that recorded the empty string wrote. The span is
    // where the difference lives.
    internal string[] RecordedState(int el) {
        var none = new string[] {"", "0"};
        int n = nome.Annot.ExpandedAt(Nodes, Text, el);
        if (n < 0) {
            return none;
        }
        int at = nome.Annot.CommentAt(Nodes, n);
        int span = nome.Annot.CommentLen(Nodes, n);
        if (nome.Annot.HasPayload(span) != 1) {
            return none;
        }
        var outc = nome.Port.NewCells();
        if (nome.Annot.ReadPayload(outc, Text,
                nome.Annot.PayloadAt(Text, at, span),
                nome.Annot.PayloadLen(span)) != 1) {
            return none;
        }
        var sb = new System.Text.StringBuilder();
        for (int i = 0; i < nome.Port.CellsLen(outc); i++) {
            sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(outc, i)));
        }
        return new string[] { sb.ToString(), "1" };
    }

    // Where `ctx.resource` fetches: the config's resolvers over the document's
    // base, made once.
    internal nome.Resources ExpandResources() {
        if (expandRes != null) {
            return expandRes;
        }
        var res = new nome.Resources(BaseURL());
        res.BudgetFrom(LimitCounters);
        for (int i = 0; i < Cfg.ResolverScheme.Count; i++) {
            res.Resolver(Cfg.ResolverScheme[i], Cfg.ResolverFn[i]);
        }
        expandRes = res;
        return res;
    }

    // How many registry comments the document carries. One is the only right answer
    // for a document nome produced; SPEC §2.0.1 makes two an error. Exposed so a
    // caller can check rather than trust.
    public int RegistryCount() {
        return nome.Annot.CountRegistry(Nodes, Text, Root);
    }

    // `:defined` READS THE ENGINE'S REGISTRY UNIONED WITH THE DOCUMENT'S RECORD,
    // which is both halves of SPEC §2.0.1: a tag this engine registers is defined,
    // and so is one the document says it was expanded under.
    // AND THE ENGINE'S HALF IS UNREACHABLE IN ONE PASS, which D786 established and
    // a mutation says again: `:defined` is a selector on an ELEMENT, so a
    // registered tag the document does not contain is never tested -- and every
    // element the cascade CAN test was either expanded by this run (which RECORDS
    // it) or skipped because the document already recorded it. The half stays
    // because the union is SPEC §2.0.1's and because the same `RegistryFor` drives
    // the FIXPOINT, where it is red.
    private nome.Port.Cells DefinedRegistry(nome.Engine e) {
        nome.Port.Cells reg = e.RegistryFor(this);
        nome.Registry.RegUnion(reg, Text, RecordedRegistry());
        return reg;
    }

        // --- THE BUNDLE (P7.2 slice 5) ------------------------------------------
    //
    // SPEC §9.1: a serialized `Document` carries PARSED RESOURCES and not just
    // markup, which is what makes the cross-target identity gate a comparison of
    // bytes rather than four resolvers agreeing.

    // The document as bundle text.
    public string Marshal() {
        var sb = new System.Text.StringBuilder();
        // THE ROWS ARE BUILT BEFORE THE HEADER, because the header states how many
        // sections follow and the images are not countable until they have been
        // deduplicated.
        var imgs = new System.Collections.Generic.List<nome.Image>();
        nome.Port.Cells imgAt = ImageRows(imgs);
        int sections = 4 + 5 * (Sheets.Count + Inline.Count)
                       + 2 * faces.Count + 2 * imgs.Count + 1;
        nome.Bundle.BnBegin(sb, sections);
        nome.Bundle.BnSection(sb, nome.Bundle.ScNodes(), Nodes);
        nome.Bundle.BnSection(sb, nome.Bundle.ScAttrs(), Attrs);
        nome.Bundle.BnSection(sb, nome.Bundle.ScText(), Text);
        nome.Bundle.BnSection(sb, nome.Bundle.ScStyle(), Style);
        // EACH SHEET'S SECTIONS TOGETHER AND IN THIS ORDER, because they are told
        // apart by order and nothing else -- and THE INLINE SHEETS AFTER THEM, in
        // the order `SheetAt` reads them, so that a style row's `vf-sheet` indexes
        // the bundle the way it indexes the engine. An attribute is not a
        // stylesheet, but the bundle is not the API: it is a self-contained value,
        // and a `which` that indexes nothing is a bundle a reader cannot resolve.
        // D576.
        var all = new System.Collections.Generic.List<nome.StyleSheet>();
        all.AddRange(Sheets);
        all.AddRange(Inline);
        foreach (nome.StyleSheet sh in all) {
            var src = nome.Port.NewCells();
            for (int i = 0; i < sh.Src.Length; i++) {
                nome.Port.CellsPush(src, sh.Src[i] & 0xff);
            }
            nome.Bundle.BnSection(sb, nome.Bundle.ScSource(), src);
            nome.Bundle.BnSection(sb, nome.Bundle.ScToks(), sh.Toks);
            nome.Bundle.BnSection(sb, nome.Bundle.ScRules(), sh.Rules);
            nome.Bundle.BnSection(sb, nome.Bundle.ScDecls(), sh.Decls);
            nome.Bundle.BnSection(sb, nome.Bundle.ScSels(), sh.Sels);
        }
        // AND EACH FACE'S TWO, together and in order for the same reason. What the
        // RULE said travels beside the bytes because neither half is in the other:
        // a font names itself in `name` and a page may declare it under any family
        // it likes.
        foreach (nome.Face f in faces) {
            nome.Bundle.BnSection(sb, nome.Bundle.ScFace(), FaceHead(f));
            var fb = nome.Port.NewCells();
            for (int i = 0; i < f.Sfnt.Length; i++) {
                nome.Port.CellsPush(fb, f.Sfnt[i] & 0xff);
            }
            nome.Bundle.BnSection(sb, nome.Bundle.ScFont(), fb);
        }
        // THE IMAGES ONCE EACH AND THE PLACES POINTING AT THEM, because SPEC §5.3
        // rule 7 makes two elements at one URL ONE image -- a bundle that inlined
        // an image per place would quietly undo the rule the resolve phase exists
        // to keep.
        foreach (nome.Image im in imgs) {
            nome.Bundle.BnSection(sb, nome.Bundle.ScImage(), ImageHead(im));
            var ib = nome.Port.NewCells();
            for (int i = 0; i < im.Bytes.Length; i++) {
                nome.Port.CellsPush(ib, im.Bytes[i] & 0xff);
            }
            nome.Bundle.BnSection(sb, nome.Bundle.ScImagebytes(), ib);
        }
        nome.Bundle.BnSection(sb, nome.Bundle.ScImageat(), imgAt);
        return sb.ToString();
    }

    // Every distinct image the resolve phase reached, and the places that name
    // them as rows of six cells: which kind of place, the element, the property
    // and index for a value, the image, the density.
    //
    // DISTINCT BY IDENTITY AND NOT BY URL, because identity is what rule 7
    // actually made equal -- two places share an image or they do not, and the URL
    // that produced it is not kept on the image to be compared.
    private nome.Port.Cells ImageRows(
            System.Collections.Generic.List<nome.Image> imgs) {
        var idx = new System.Collections.Generic.Dictionary<nome.Image, int>(
            System.Collections.Generic.ReferenceEqualityComparer.Instance
                as System.Collections.Generic.IEqualityComparer<nome.Image>);
        var at = nome.Port.NewCells();
        var els = new System.Collections.Generic.List<int>(images.Keys);
        // SORTED BECAUSE A DICTIONARY'S ORDER IS UNSPECIFIED, which is the one
        // reason that matters even though a mutation dropping it survives: the
        // keys happen to be inserted in `Elements()` order, which is already
        // ascending, so this corpus cannot tell the two apart. D786 is the
        // precedent for why that is not good enough -- both harnesses registered
        // expanders from a MAP, the two arms disagreed about a document's own
        // record, and the Go arm would have disagreed with ITSELF run to run. A
        // bundle is bytes that must be identical across four languages; an
        // unspecified enumeration order has no place in one.
        els.Sort();
        foreach (int el in els) {
            nome.Image im = images[el];
            int ix = -1;
            if (im != null) {
                if (!idx.ContainsKey(im)) {
                    idx[im] = imgs.Count;
                    imgs.Add(im);
                }
                ix = idx[im];
            }
            nome.Port.CellsPush(at, 0);
            nome.Port.CellsPush(at, el);
            nome.Port.CellsPush(at, 0);
            nome.Port.CellsPush(at, 0);
            nome.Port.CellsPush(at, ix);
            nome.Port.CellsPush(at,
                imgDensity.ContainsKey(el) ? imgDensity[el] : 0);
        }
        // AND THE VALUE ROWS ARE SORTED BY (element, property, index,
        // pseudo-element), which the Go half does and this did not until
        // `bb identity` compared all four arms over a RESOLVED document (P7.3):
        // iterating the store gave DICTIONARY ORDER, so two hosts wrote the same
        // rows in two orders. D786's lesson one layer down.
        var ckeys = new System.Collections.Generic.List<string>(cssImages.Keys);
        ckeys.Sort((x, y) => {
            string[] a = x.Split(':');
            string[] b = y.Split(':');
            for (int f = 0; f < 4; f++) {
                int c = int.Parse(a[f], System.Globalization.CultureInfo.InvariantCulture).CompareTo(int.Parse(b[f], System.Globalization.CultureInfo.InvariantCulture));
                if (c != 0) {
                    return c;
                }
            }
            return 0;
        });
        foreach (string ckey in ckeys) {
            var en = new System.Collections.Generic.KeyValuePair<string,
                nome.Image>(ckey, cssImages[ckey]);
            string[] k = en.Key.Split(':');
            nome.Image im = en.Value;
            int ix = -1;
            if (im != null) {
                if (!idx.ContainsKey(im)) {
                    idx[im] = imgs.Count;
                    imgs.Add(im);
                }
                ix = idx[im];
            }
            // 0 IS AN `<img>` ELEMENT, 1 IS A VALUE OF THE ELEMENT'S OWN, AND
            // `2 + code` IS ONE OF ITS PSEUDO-ELEMENTS' (D778): the kind cell is
            // where the fourth number travels, so a bundle carries an image a
            // `::before` named without the section growing a column.
            int pseudo = int.Parse(k[3], System.Globalization.CultureInfo.InvariantCulture);
            nome.Port.CellsPush(at, pseudo == 0 ? 1 : 2 + pseudo);
            nome.Port.CellsPush(at, int.Parse(k[0], System.Globalization.CultureInfo.InvariantCulture));
            nome.Port.CellsPush(at, int.Parse(k[1], System.Globalization.CultureInfo.InvariantCulture));
            nome.Port.CellsPush(at, int.Parse(k[2], System.Globalization.CultureInfo.InvariantCulture));
            nome.Port.CellsPush(at, ix);
            nome.Port.CellsPush(at,
                cssDensity.ContainsKey(en.Key) ? cssDensity[en.Key] : 0);
        }
        return at;
    }

    // A face's family and container as one arena: each string a length and then
    // its bytes, so the section describes itself.
    private static nome.Port.Cells FaceHead(nome.Face f) {
        var c = nome.Port.NewCells();
        foreach (string str in new[] { f.Family, f.Kind }) {
            byte[] b = System.Text.Encoding.UTF8.GetBytes(str);
            nome.Port.CellsPush(c, b.Length);
            for (int i = 0; i < b.Length; i++) {
                nome.Port.CellsPush(c, b[i] & 0xff);
            }
        }
        nome.Port.CellsPush(c, f.UnitsPerEm);
        // AND ITS DESCRIPTORS AFTER (D898), last so an older bundle still reads.
        byte[] db = System.Text.Encoding.UTF8.GetBytes(f.Descr);
        nome.Port.CellsPush(c, db.Length);
        for (int j = 0; j < db.Length; j++) {
            nome.Port.CellsPush(c, db[j] & 0xff);
        }
        return c;
    }

    private static nome.Face FaceFromHead(nome.Port.Cells c) {
        var outs = new string[2];
        int at = 0;
        for (int k = 0; k < 2; k++) {
            if (at >= nome.Port.CellsLen(c)) {
                return null;
            }
            int n = nome.Port.CellsAt(c, at);
            at++;
            if (n < 0 || at + n > nome.Port.CellsLen(c)) {
                return null;
            }
            var b = new byte[n];
            for (int i = 0; i < n; i++) {
                b[i] = (byte) nome.Port.CellsAt(c, at + i);
            }
            at += n;
            outs[k] = System.Text.Encoding.UTF8.GetString(b);
        }
        if (at >= nome.Port.CellsLen(c)) {
            return null;
        }
        var f = new nome.Face();
        f.Family = outs[0];
        f.Kind = outs[1];
        f.UnitsPerEm = nome.Port.CellsAt(c, at);
        f.Descr = outs[0];
        at++;
        if (at < nome.Port.CellsLen(c)) {
            int dn = nome.Port.CellsAt(c, at);
            at++;
            if (dn < 0 || at + dn > nome.Port.CellsLen(c)) {
                return null;
            }
            var db = new byte[dn];
            for (int j = 0; j < dn; j++) {
                db[j] = (byte) nome.Port.CellsAt(c, at + j);
            }
            f.Descr = System.Text.Encoding.UTF8.GetString(db);
        }
        return f;
    }

    private static nome.Port.Cells ImageHead(nome.Image im) {
        var c=nome.Port.NewCells(); nome.Resolveplan.RpImageHead(im.Info,Utf8(im.Kind),c); return c;
    }
    private static nome.Image ImageFromHead(nome.Port.Cells c) {
        var info=nome.Port.NewCells(); var kind=nome.Port.NewBytes();
        if (nome.Resolveplan.RpImageUnhead(c,info,kind)==0) return null;
        return BindImage(info,kind);
    }

    // A bundle read back, or null when the text is not one.
    //
    // THE ARENAS ARE RESTORED EXACTLY; what a host port owns is re-derived, which
    // is SPEC §5's line -- and the only thing re-derived here is the style INDEX,
    // which is a chain over the style arena and not a fact about the document.
    //
    // NULL AND NOT AN EXCEPTION, because a bundle that is not one is an ANSWER:
    // the other halves answer the same way, and a caller that wants to know asks.
    public static Document Unmarshal(string text) {
        var inb = nome.Port.NewCells();
        foreach (string f in text.Trim().Split((char[]) null,
                     System.StringSplitOptions.RemoveEmptyEntries)) {
            int v;
            // AND A FIELD THAT IS NOT AN INTEGER REFUSES THE BUNDLE. A mutation
            // that made it a zero instead survives, because `bn-ok` then refuses
            // the arena anyway for every input this gate hands it -- the guard is
            // not redundant in principle (a crafted stream of zeros that passed
            // the door would reach the walks) but it is redundant against the four
            // inputs the gate tries.
            if (!int.TryParse(f, System.Globalization.NumberStyles.Integer, System.Globalization.CultureInfo.InvariantCulture, out v)) {
                return null;
            }
            nome.Port.CellsPush(inb, v);
        }
        if (nome.Bundle.BnOk(inb) != 1) {
            return null;
        }
        var d = new Document(nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), 0, false,
            nome.Engine.NewConfig());
        nome.Bundle.BnLoad(d.Nodes, inb, nome.Bundle.ScNodes(), 0);
        nome.Bundle.BnLoad(d.Attrs, inb, nome.Bundle.ScAttrs(), 0);
        nome.Bundle.BnLoad(d.Text, inb, nome.Bundle.ScText(), 0);
        nome.Bundle.BnLoad(d.Style, inb, nome.Bundle.ScStyle(), 0);
        // AND THE INDEX IS RE-DERIVED AND NOT CARRIED, which is SPEC §5's line:
        // it is a chain OVER the style arena rather than a fact about the
        // document. A mutation that drops it survives, and the reason is a GAP IN
        // THE GATE and not an equivalence -- nothing in `bb identity` asks a
        // COMPUTED VALUE after a round trip, so a document whose index is missing
        // serializes identically and answers `Value` wrongly. Parked in the
        // roadmap with the three refusals below.
        nome.Computed.SvIndex(d.Style, d.StyleIndex);
        for (int n = 0; n < nome.Bundle.BnCount(inb, nome.Bundle.ScSource());
             n++) {
            var src = nome.Port.NewCells();
            nome.Bundle.BnLoad(src, inb, nome.Bundle.ScSource(), n);
            var bytes = new byte[nome.Port.CellsLen(src)];
            for (int i = 0; i < bytes.Length; i++) {
                bytes[i] = (byte) nome.Port.CellsAt(src, i);
            }
            var sh = new nome.StyleSheet(bytes, 0, 0, false);
            nome.Bundle.BnLoad(sh.Toks, inb, nome.Bundle.ScToks(), n);
            nome.Bundle.BnLoad(sh.Rules, inb, nome.Bundle.ScRules(), n);
            nome.Bundle.BnLoad(sh.Decls, inb, nome.Bundle.ScDecls(), n);
            nome.Bundle.BnLoad(sh.Sels, inb, nome.Bundle.ScSels(), n);
            d.Sheets.Add(sh);
        }
        // AND EVERY DECLARATION'S TEXT, which `nome.substitute` reads for a
        // computed value: a bundle is not cascaded again (D1106).
        nome.Cascadeloop.CwTextsBegin(d.cdt, d.cw[3], d.cw[4]);
        foreach (nome.StyleSheet sh in d.Sheets) {
            nome.Cascadeloop.CwSheetTexts(d.cdt, d.cw[3], d.cw[4], sh.Decls,
                sh.Src, sh.Toks);
        }
        // THE FACES ARE RESTORED RATHER THAN RE-DERIVED, which is SPEC §5's line
        // read the other way: re-deriving one would mean FETCHING its `src` again,
        // and the whole point of carrying the bytes is that the machine reading the
        // bundle may not be able to.
        for (int n = 0; n < nome.Bundle.BnCount(inb, nome.Bundle.ScFace()); n++) {
            var head = nome.Port.NewCells();
            nome.Bundle.BnLoad(head, inb, nome.Bundle.ScFace(), n);
            nome.Face f = FaceFromHead(head);
            if (f == null) {
                return null;
            }
            var fb = nome.Port.NewCells();
            nome.Bundle.BnLoad(fb, inb, nome.Bundle.ScFont(), n);
            f.Sfnt = new byte[nome.Port.CellsLen(fb)];
            for (int i = 0; i < f.Sfnt.Length; i++) {
                f.Sfnt[i] = (byte) nome.Port.CellsAt(fb, i);
            }
            d.faces.Add(f);
        }
        // AND THE IMAGES, SHARING RESTORED: every place that pointed at one image
        // before the round trip points at ONE image after it, which is SPEC §5.3
        // rule 7 surviving the bundle rather than being re-derived by a second
        // fetch a self-contained document cannot make.
        var imgs = new System.Collections.Generic.List<nome.Image>();
        for (int n = 0; n < nome.Bundle.BnCount(inb, nome.Bundle.ScImage()); n++) {
            var head = nome.Port.NewCells();
            nome.Bundle.BnLoad(head, inb, nome.Bundle.ScImage(), n);
            nome.Image im = ImageFromHead(head);
            if (im == null) {
                return null;
            }
            var ib = nome.Port.NewCells();
            nome.Bundle.BnLoad(ib, inb, nome.Bundle.ScImagebytes(), n);
            im.Bytes = new byte[nome.Port.CellsLen(ib)];
            for (int i = 0; i < im.Bytes.Length; i++) {
                im.Bytes[i] = (byte) nome.Port.CellsAt(ib, i);
            }
            imgs.Add(im);
        }
        var at2 = nome.Port.NewCells();
        nome.Bundle.BnLoad(at2, inb, nome.Bundle.ScImageat(), 0);
        if (nome.Port.CellsLen(at2) % 6 != 0) {
            return null;
        }
        for (int i = 0; i < nome.Port.CellsLen(at2); i += 6) {
            int which = nome.Port.CellsAt(at2, i);
            int el = nome.Port.CellsAt(at2, i + 1);
            int prop = nome.Port.CellsAt(at2, i + 2);
            int n = nome.Port.CellsAt(at2, i + 3);
            int ix = nome.Port.CellsAt(at2, i + 4);
            int dens = nome.Port.CellsAt(at2, i + 5);
            nome.Image im = null;
            if (ix >= 0) {
                if (ix >= imgs.Count) {
                    return null;
                }
                im = imgs[ix];
            }
            if (which == 0) {
                d.images[el] = im;
                d.imgDensity[el] = dens;
                continue;
            }
            // AND `2 + code` IS A PSEUDO-ELEMENT'S VALUE (D778). A reader that took
            // every non-zero kind for the element's own would file it under the
            // element and hand the `::before` nothing.
            int pseudo = which >= 2 ? which - 2 : 0;
            string k = Key(el, prop, n, pseudo);
            d.cssImages[k] = im;
            d.cssDensity[k] = dens;
        }
        return d;
    }

        // The `nome:registry` comment the document carries, without its markers, or
    // "" -- which is what SPEC §2.0.1 says a document expanded by nome records.
/// What the document records about THIS element's expansion: 0 for no
    /// annotation, 1 for annotated with no payload, 2 for annotated with one.
    ///
    /// THREE AND NOT TWO: SPEC 2.0.1 makes an expander that recorded NOTHING and
    /// one that recorded the EMPTY STRING different facts, and a length cannot
    /// carry the difference because both are nought characters long.
    /// `Annot.HasPayload` reads it off the SPAN, where the separating space lives.
    ///
    /// ADDED FOR P7.4's DRIVER ARM. The record is a COMMENT node and the element's
    /// first child, not an attribute, so the payload an expander writes was
    /// invisible to every embedder in every host until an arm asked.
    public int Expanded(int el) {
        int a = nome.Annot.ExpandedAt(Nodes, Text, el);
        if (a < 0) {
            return 0;
        }
        if (nome.Annot.HasPayload(nome.Annot.CommentLen(Nodes, a)) == 0) {
            return 1;
        }
        return 2;
    }

    /// The payload the element's `nome:expanded` annotation carries, or "" for an
    /// element with no annotation OR one whose annotation has no payload.
    /// `Expanded` tells those apart.
    public string ExpandedState(int el) {
        int a = nome.Annot.ExpandedAt(Nodes, Text, el);
        if (a < 0) {
            return "";
        }
        int at = nome.Annot.CommentAt(Nodes, a);
        int span = nome.Annot.CommentLen(Nodes, a);
        return TextAt(nome.Annot.PayloadAt(Text, at, span),
                      nome.Annot.PayloadLen(span));
    }

    public string RegistryComment() {
        int rc = nome.Annot.FirstRegistry(Nodes, Text, Root);
        if (rc < 0) {
            return "";
        }
        return TextAt(nome.Annot.CommentAt(Nodes, rc),
                      nome.Annot.CommentLen(Nodes, rc));
    }
}
