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

namespace Nome;

public sealed class Document {
    // The arenas, public because every accessor here is a convenience over them
    // and an embedder with a box tree to build needs the arenas themselves. The
    // other three hosts expose the same four.
    internal readonly Nome.Port.Cells Nodes;
    internal readonly Nome.Port.Cells Attrs;
    internal readonly Nome.Port.Cells Text;
    internal readonly Nome.Port.Cells SlotOf;
    public readonly int Root;
    /// <summary>The expansion record (BG2a, D1642): each answer this engine
    /// applied and each shadow tree another expansion reached into, which
    /// `LzReport` reads. The one fact the tree cannot keep.</summary>
    internal readonly Nome.Port.Cells Xr = Nome.Port.NewCells();
    /// <summary>The lazy render's node mark (BG2b, D1660): `LzMark` numbered
    /// every candidate host's shadow tree after every other node, in Render and
    /// RenderTo alone. Three cells a host it moved (the host, its tree's first
    /// node, one past its last); LazyMark is the first moved node, -1 untaken.</summary>
    internal int LazyMark = -1;
    internal readonly Nome.Port.Cells LazyMarks = Nome.Port.NewCells();
    /// <summary>The lazy render's box mark (BG2b-3, D1678): `LzBoxTree` built
    /// every held host's boxes above it, `BtMarkStride` cells a host.</summary>
    internal readonly Nome.Port.Cells BoxMarks = Nome.Port.NewCells();
    /// <summary>The lazy render's host summaries (BG2c, D1683) and block
    /// marks (BG2b-4a, D1694): `LzBlockOrder` put each held host's nodes and
    /// style rows in one block after every outer one, five cells a unit;
    /// blockOrdered says it ran for this generation's records.</summary>
    internal readonly Nome.Port.Cells HostSums = Nome.Port.NewCells();
    internal readonly Nome.Port.Cells BlockMarks = Nome.Port.NewCells();
    private bool blockOrdered;
    /// <summary>The document is Render's own (D1702): the cascade's working
    /// arenas go once the box tree is built; see the Go host's
    /// renderOwned.</summary>
    internal bool RenderOwned;
    /// <summary>The lazy render's memo (D1694): `LzMemoPut`'s store.</summary>
    internal readonly Nome.Port.Cells Memo = Nome.Port.NewCells();

    private readonly bool quirks;

    // The config this document was expanded under. The medium an `@media`
    // condition is asked against comes out of it, which is why a document keeps
    // it: a condition is marked at parse time and the medium is fixed for a
    // render (D216).
    internal readonly Nome.Engine.Config Cfg;

    // The stylesheets, in the order the cascade reads them: the config's first,
    // then the document's own.
    internal System.Collections.Generic.List<Nome.StyleSheet> Sheets =
        new System.Collections.Generic.List<Nome.StyleSheet>();
    // One per element carrying a `style` attribute, indexed PAST the end of
    // `Sheets`. Rebuilt every cascade, because the cascade can run twice and an
    // attribute that stopped applying must stop existing.
    internal System.Collections.Generic.List<Nome.StyleSheet> Inline =
        new System.Collections.Generic.List<Nome.StyleSheet>();
    // The cascade's answer per (element, property, origin). ONE ARENA FOR THE
    // WHOLE DOCUMENT, because `computed/cv-specified` reads across elements.
    internal readonly Nome.Port.Cells Style = Nome.Port.NewCells();
    // A chain per (element, property) over `Style`, built once the arena is
    // finished.
    internal readonly Nome.Port.Cells StyleIndex = Nome.Port.NewCells();
    internal Nome.Port.Cells Cnames = Nome.Port.NewCells();
    internal Nome.Port.Cells Ctext = Nome.Port.NewCells();
    // The Prince names the bridge reported (B26, `prince-compat`):
    // `nome.prince`'s record numbers, once each, in the order first met.
    internal Nome.Port.Cells Pcseen = Nome.Port.NewCells();
    // The layer rows, their names and their order, PER ORIGIN -- `@layer a` in
    // two sheets of one origin is ONE layer (D199), so a fresh arena per sheet
    // would make them two.
    internal System.Collections.Generic.Dictionary<int,
        Nome.Port.Cells> Lys =
        new System.Collections.Generic.Dictionary<int, Nome.Port.Cells>();
    internal System.Collections.Generic.Dictionary<int,
        Nome.Port.Cells> LyText =
        new System.Collections.Generic.Dictionary<int, Nome.Port.Cells>();
    internal System.Collections.Generic.Dictionary<int,
        Nome.Port.Cells> Ords =
        new System.Collections.Generic.Dictionary<int, Nome.Port.Cells>();
    // A PSEUDO-ELEMENT'S CASCADE IS ITS OWN ARENA, one per code, built on demand
    // and kept (D773).
    private readonly System.Collections.Generic.Dictionary<int, Nome.Port.Cells>
        pstyle =
        new System.Collections.Generic.Dictionary<int, Nome.Port.Cells>();
    // `nome.cascadeloop`'s arenas (HK.6), kept between the element cascade and
    // the pseudo-elements' passes that read its matches; the Go half names
    // them; a cascade has filled them when the first is not empty.
    private readonly Nome.Port.Cells[] cw = {Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells()};
    // The batched cascade's (EW10, D1912; kin's `cw-batch`): the `style`
    // attributes' matches in position order, a batch's matches and their
    // order, the packing's three tables, the batch state, and the registry
    // the batches matched with (D1913's `PseudoRematch`).
    private Nome.Port.Cells[] cwb = {Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells()};
    // The link rectangles the text pass found (D956); the Go host has the rest.
    internal Nome.Port.Cells LinkRows = Nome.Port.NewCells();
    // WHICH PARAGRAPHS' BLOCK SIZE WAS `auto` before the text pass first
    // wrote one; the float bands a pass breaks against are `PjProject`'s.
    internal Nome.Port.Cells AutoBlock = Nome.Port.NewCells();
    // THE QUERY CONTAINERS THE LAST LAYOUT MEASURED (D1323), `nome.cq`'s
    // table: what a rule under `@container` is asked against.
    private readonly Nome.Port.Cells cq = Nome.Port.NewCells();

    // Does any sheet hold a rule under `@container` (D1323)?
    /// <summary>D1702: the cascade's working arenas given back once the box
    /// tree is built (kin's cw-release-working); see the Go host.</summary>
    internal void ReleaseCascade() {
        Nome.Cascadeloop.CwReleaseWorking(cw[0], cw[1], cw[7], cw[10], ContainerRules() ? 1 : 0);
    }

    internal bool ContainerRules() {
        foreach (var s in Sheets) if (Nome.Cq.CqAny(s.Applies) == 1) return true;
        // B24: a `cq*` length also reads the containers' sizes.
        return Nome.Cq.CqUnitsIn(utText) == 1;
    }

    // The containers a projection's fragments measured into `cq`, 1 when the
    // table moved -- and then the cascade again (D1323; the Go host's
    // `projectStage` has the loop).
    internal int MeasureContainers(Nome.Engine e, Nome.Port.Cells frags, Nome.Medium m) {
        Used();
        if (Nome.Cq.CqMeasure(cq, Nodes, boxes, frags, utText, utRows, utSizes, utLens, Cfg.RootFontSize,
                m.Inline, m.FirstRoom, vp) == 0) return 0;
        Cascade(e); disp = null; pgen = null; boxBuilt = false;
        return 1;
    }

    internal Document(Nome.Port.Cells nodes, Nome.Port.Cells attrs,
                      Nome.Port.Cells text, Nome.Port.Cells slotOf, int root,
                      bool quirks, Nome.Engine.Config cfg) {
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
            sb.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(Text, i)));
        }
        return sb.ToString();
    }

    // The root ELEMENT -- `<html>` -- as distinct from the document node, which
    // is what `Root` is. A box tree starts here, because a document node is not
    // an element and has no `display`.
    public int DocumentElement() {
        for (int c = Nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
            if (Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfKind())
                    == Nome.Dom.NkElement()) {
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
        if (Nome.Dom.NodeAt(Nodes, n, Nome.Dom.NfKind())
                == Nome.Dom.NkElement()) {
            outp.Add(n);
        }
        // THE SHADOW ROOT'S CHILDREN AND NOT THE ROOT, which is the other
        // three hosts' spelling and is EQUIVALENT to walking the root itself --
        // a mutation says so. A shadow root is not an element, so walking it
        // would add nothing, and it has no shadow root of its own, so the walk
        // would reach the same children by the same loop one level down. The
        // explicit loop stays because four hosts spelling one walk four ways is
        // how a difference hides.
        int sh = Nome.Dom.NodeAt(Nodes, n, Nome.Dom.NfShadow());
        if (sh >= 0) {
            for (int c = Nome.Dom.FirstChild(Nodes, sh); c >= 0;
                 c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
                WalkElements(c, outp);
            }
        }
        for (int c = Nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
            WalkElements(c, outp);
        }
    }

    // An element's name, lowercased as the parser interned it.
    public string TagName(int el) {
        return TextAt(Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfStart()),
                      Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfSpan()));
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
        for (int a = Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfAttrs()); a >= 0;
             a = Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfNext())) {
            if (TextAt(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfName()),
                       Nome.Dom.AttrAt(Attrs, a,
                                       Nome.Dom.AfNameSpan())) == name) {
                return true;
            }
        }
        return false;
    }

    public string Attr(int el, string name) {
        for (int a = Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfAttrs()); a >= 0;
             a = Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfNext())) {
            string have = TextAt(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfName()),
                                 Nome.Dom.AttrAt(Attrs, a,
                                                 Nome.Dom.AfNameSpan()));
            if (have == name) {
                return TextAt(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfValue()),
                              Nome.Dom.AttrAt(Attrs, a,
                                              Nome.Dom.AfValueSpan()));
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
        return Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfShadow());
    }

    public string ShadowText(int el) {
        int sh = Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfShadow());
        if (sh < 0) {
            return "";
        }
        return TextUnder(sh);
    }

    // A node's own text, for a text node. Exposed because a box tree's leaves
    // are text nodes and an arena index is not a usable answer.
    public string ChildTextOf(int n) {
        return TextAt(Nome.Dom.NodeAt(Nodes, n, Nome.Dom.NfStart()),
                      Nome.Dom.NodeAt(Nodes, n, Nome.Dom.NfSpan()));
    }

    private string TextUnder(int n) {
        var sb = new System.Text.StringBuilder();
        for (int c = Nome.Dom.FirstChild(Nodes, n); c >= 0;
             c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
        return sb.ToString();
    }

    private void TextInto(int x, System.Text.StringBuilder sb) {
        if (Nome.Dom.NodeAt(Nodes, x, Nome.Dom.NfKind())
                == Nome.Dom.NkText()) {
            sb.Append(TextAt(Nome.Dom.NodeAt(Nodes, x, Nome.Dom.NfStart()),
                             Nome.Dom.NodeAt(Nodes, x, Nome.Dom.NfSpan())));
        }
        for (int c = Nome.Dom.FirstChild(Nodes, x); c >= 0;
             c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
            TextInto(c, sb);
        }
    }

    internal void BuildSheet(Nome.StyleSheet s) {
        LayerArenas(s.Origin); var outb=Nome.Port.NewBytes();
        Nome.Resolvesheet.RbBuild(s.Src,outb,s.Rules,s.Decls,s.Sels,s.Toks,s.Owner,s.Applies,Cnames,Ctext,Lys[s.Origin],LyText[s.Origin],Cfg.ViewportWidth,Cfg.ViewportHeight,Cfg.DevicePixelRatio,Cfg.RootFontSize,s.Layer,Utf8(s.Media),Pcseen);
        s.Src=Nome.Port.BytesBlob(outb);
    }

    // One sheet's bytes, parsed and kept at an origin.
    internal Nome.StyleSheet AddSheetAt(byte[] src, int origin, int ctx) {
        var s = new Nome.StyleSheet(src, origin, ctx, false);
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
    public Nome.StyleSheet AddSheet(Nome.Engine e, string src, int origin) { using var scope = e.Scope();
        Nome.StyleSheet s = AddSheetAt(
            System.Text.Encoding.UTF8.GetBytes(src), origin, 0);
        Cascade(e);
        return s;
    }

    // The layer arenas for an origin, made on first use.
    private void LayerArenas(int origin) {
        if (!Lys.ContainsKey(origin)) {
            Lys[origin] = Nome.Port.NewCells();
            LyText[origin] = Nome.Port.NewCells();
            Ords[origin] = Nome.Port.NewCells();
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
    internal void CollectSheets(Nome.Engine e) {
        foreach (int el in Elements()) {
            string tag = TagName(el);
            if (tag == "style") {
                var sb = new System.Text.StringBuilder();
                for (int c = Nome.Dom.FirstChild(Nodes, el); c >= 0;
                     c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
                    if (Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfKind())
                            == Nome.Dom.NkText()) {
                        sb.Append(ChildTextOf(c));
                    }
                }
                AddSheetAt(System.Text.Encoding.UTF8.GetBytes(sb.ToString()),
                           Nome.Cascade.OrAuthor(),
                           Nome.Dom.ShadowDepth(Nodes, el)).Tree =
                    Nome.Selectors.TreeOf(Nodes, el);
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
                var s = new Nome.StyleSheet(new byte[0],
                    Nome.Cascade.OrAuthor(), 0, false);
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
    internal Nome.Port.Cells LimitCounters=Nome.Port.NewCells();

    // Native bindings for kin's suspended Resolve program (SPEC 5.6).
    public int Resolve(Nome.Engine e) => NomeException.Guard(() => { using var scope = e.Scope(); return ResolveTimed(e); });
    private int ResolveTimed(Nome.Engine e) { var was=Nome.Port.InstallExecutor(e.Executor); try { long started=System.Diagnostics.Stopwatch.GetTimestamp(); int result=ResolveStage(e);Nome.Limits.LkStage(System.Diagnostics.Stopwatch.GetElapsedTime(started).Ticks*100); return result; } finally { Nome.Port.InstallExecutor(was); } }
    private int ResolveStage(Nome.Engine e) {
        Nome.Resources res = ExpandResources();
        res.ChargeFrom(resBytes);
        Nome.Port.Cells st=Nome.Port.NewCells(), cache=Nome.Port.NewCells(), rows=Nome.Port.NewCells(), pending=Nome.Port.NewCells(), pendingIndex=Nome.Port.NewCells(), svgSources=Nome.Port.NewCells(), svgMemo=Nome.Port.NewCells();
        Nome.Port.Bytes cached=Nome.Port.NewBytes(), names=Nome.Port.NewBytes(), url=Nome.Port.NewBytes();
        byte[] baseData=Utf8(BaseURL());
        System.Collections.Generic.List<byte[]> raw=new System.Collections.Generic.List<byte[]>();
        Nome.Image im=null; Nome.Face face=null; Nome.Resources.Outcome fetched=null;
        Nome.Resolveloop.RsBegin(st); deferredCount=0; Nome.Port.CellsDrop(profiles,0);
        // D1506: every round appends the whole face table again (phase 10 walks every
        // face row from the first), so the table starts empty each round, as the
        // profiles do; a second round (wasm's deferred faces, an embedder's second
        // Resolve) otherwise appended a face twice and moved `/Nome<i>` and `/F<i>`.
        faces.Clear(); derived.Clear();
        try {
        while (true) {
            int cmd=Nome.Resolveloop.RsNext(st,Sheets.Count,rows,names,pending,url);
            if (cmd==Nome.Resolveloop.RsDone()) break;
            int i=Nome.Resolveloop.RsAt(st), result=0, handle=0;
            string u=RsString(url,0,Nome.Port.BytesLen(url));
            if (cmd==Nome.Resolveloop.RsSheet()) {
                Nome.StyleSheet sh=Sheets[i];
                Nome.Resolveloop.RsPseudos(st,sh.Rules,sh.Sels);
                Nome.Resolveloop.RsSheetInput(st,cache,cached,baseData,Utf8(sh.Href),Utf8(sh.Base),sh.Loaded?1:0,sh.Scanned?1:0,sh.Layer,url);
                continue;
            } else if (cmd==Nome.Resolveloop.RsFetchSheet() || cmd==Nome.Resolveloop.RsFetchImage() || cmd==Nome.Resolveloop.RsFetchObject() || cmd==Nome.Resolveloop.RsFetchFace() || cmd==Nome.Resolveloop.RsFetchProfile()) {
                fetched=res.Get(u); result=fetched.Kind; Nome.Resolveloop.RsResourceBudget(cmd,result,fetched.Bytes,LimitCounters); handle=raw.Count; raw.Add(fetched.Bytes);
            } else if (cmd==Nome.Resolveloop.RsBuildSheet()) {
                Nome.StyleSheet sh=Sheets[i]; sh.Src=fetched.Bytes; sh.Url=u;
                BuildSheet(sh); sh.Loaded=true; Nome.Resolveloop.RsCacheSheet(st,cache,cached,Nome.Port.BytesBlob(url));
            } else if (cmd==Nome.Resolveloop.RsCloneSheet()) {
                Nome.StyleSheet sh=new Nome.StyleSheet(Sheets[Nome.Resolveloop.RsResult(st)]);
                sh.Chain.AddRange(Sheets[i].Chain); sh.Scanned=false; sh.Url=u; Sheets[i]=sh;
            } else if (cmd==Nome.Resolveloop.RsMarkSheet()) {
                Sheets[i].Loaded=true; Sheets[i].Scanned=true;
            } else if (cmd==Nome.Resolveloop.RsImports()) {
                Nome.StyleSheet sh=Sheets[i]; sh.Scanned=true; LayerArenas(sh.Origin);
                Nome.Port.Cells ir=Nome.Port.NewCells(); Nome.Port.Bytes it=Nome.Port.NewBytes();
                byte[][] chain=new byte[sh.Chain.Count][];
                for (int j=0;j<chain.Length;j++) chain[j]=Utf8(sh.Chain[j]);

                int n=Nome.Resolveplan.RpImports(sh.Src,sh.Toks,sh.Rules,Utf8(sh.Url),baseData,chain,sh.Layer,Lys[sh.Origin],LyText[sh.Origin],ir,it);
                System.Collections.Generic.List<Nome.StyleSheet> made=new System.Collections.Generic.List<Nome.StyleSheet>();
                for(int j=0;j<n;j++) {
                    int b=j*Nome.Resolveplan.RpImportStride(); Nome.StyleSheet c=new Nome.StyleSheet(new byte[0],sh.Origin,sh.Ctx,false);
                    c.Tree=sh.Tree; c.Href=RsField(it,ir,b); c.Base=RsField(it,ir,b+2); c.Layer=Nome.Port.CellsAt(ir,b+4); c.Media=RsField(it,ir,b+5);
                    c.Chain.AddRange(sh.Chain); if(Nome.Port.CellsAt(ir,b+9)==1) c.Chain.Add(RsField(it,ir,b+7)); made.Add(c);
                }
                Sheets.InsertRange(i,made); Nome.Resolveloop.RsImported(st,cache,n); continue;
            } else if (cmd==Nome.Resolveloop.RsCascade()) {
                Cascade(e);
            } else if (cmd==Nome.Resolveloop.RsPlanImages()) {
                Nome.Resolveloop.RsImagePlan(Nodes,Attrs,Text,RsElements(),Cfg.ViewportWidth,Cfg.ViewportHeight,Cfg.DevicePixelRatio,Cfg.RootFontSize,baseData,rows,names);
            } else if (cmd==Nome.Resolveloop.RsLookupImage()) {
                imgByURL.TryGetValue(u,out im); result=im==null?0:1;
            } else if (cmd==Nome.Resolveloop.RsLookupCss()) {
                int b=i*Nome.Resolveloop.RsWantStride(); string k=Key(Nome.Port.CellsAt(rows,b),Nome.Port.CellsAt(rows,b+1),Nome.Port.CellsAt(rows,b+2),Nome.Port.CellsAt(rows,b+3));
                Nome.Image prior; result=cssImages.TryGetValue(k,out prior) && object.ReferenceEquals(prior,im)?1:0;
                int density; handle=cssDensity.TryGetValue(k,out density)?density:-1;
            } else if (cmd==Nome.Resolveloop.RsBatchImages()) {
                int n=Nome.Port.CellsLen(pending)/Nome.Resolveloop.RsTaskStride();
                System.Collections.Generic.IList<object> decoded=Nome.Port.TaskRun(n,j=>DecodeImage(e,raw[Nome.Port.CellsAt(pending,j*Nome.Resolveloop.RsTaskStride()+2)],Utf8(RsField(names,pending,j*Nome.Resolveloop.RsTaskStride())),Nome.Resolveloop.RsStaticMode()));
                for(int j=0;j<n;j++) { int b=j*Nome.Resolveloop.RsTaskStride(); Nome.Image picture=(Nome.Image)decoded[j]; picture.Bytes=raw[Nome.Port.CellsAt(pending,b+2)]; imgByURL[RsField(names,pending,b)]=picture; }
            } else if (cmd==Nome.Resolveloop.RsDecodeImage()) {
                im=DecodeImage(e,fetched.Bytes,Nome.Port.BytesBlob(url),Nome.Resolveloop.RsDecodeMode(rows,i)); im.Bytes=fetched.Bytes; imgByURL[u]=im;
            } else if (cmd==Nome.Resolveloop.RsDiscoverImage()) {
                result=Nome.Resolveloop.RsDiscoverAsset(im.Info,im.Bytes,Nome.Port.BytesBlob(url),rows,names,i,svgSources);
            } else if (cmd==Nome.Resolveloop.RsBuildInline()) {
                Nome.Port.Cells info=Nome.Port.NewCells(); Nome.Port.Bytes kind=Nome.Port.NewBytes();
                Nome.Resolveloop.RsInlineAsset(Nodes,Attrs,Text,rows,i,baseData,Style,StyleIndex,Cnames,Ctext,cdt,cw[3],cw[4],svgMemo,info,kind); im=BindImage(info,kind); imgByURL[u]=im;
            } else if (cmd==Nome.Resolveloop.RsLinkImages()) {
                foreach (Nome.Image picture in imgByURL.Values) if (picture!=null) Nome.Resolveloop.RsLinkAsset(picture.Info,svgSources);
            } else if (cmd==Nome.Resolveloop.RsAttachImage()) {
                int b=i*Nome.Resolveloop.RsWantStride(); images[Nome.Port.CellsAt(rows,b)]=im; imgDensity[Nome.Port.CellsAt(rows,b)]=Nome.Port.CellsAt(rows,b+4);
            } else if (cmd==Nome.Resolveloop.RsAttachCss() || cmd==Nome.Resolveloop.RsAttachCssDensity()) {
                int b=i*Nome.Resolveloop.RsWantStride(); string k=Key(Nome.Port.CellsAt(rows,b),Nome.Port.CellsAt(rows,b+1),Nome.Port.CellsAt(rows,b+2),Nome.Port.CellsAt(rows,b+3));
                cssImages[k]=im; if(cmd==Nome.Resolveloop.RsAttachCssDensity()) cssDensity[k]=Nome.Port.CellsAt(rows,b+4);
            } else if (cmd==Nome.Resolveloop.RsPlanCss()) {
                byte[][] baseDatas=new byte[Sheets.Count][]; for(int j=0;j<baseDatas.Length;j++) baseDatas[j]=Utf8(Sheets[j].Url);
                int code=Nome.Resolveloop.RsCode(st); Nome.Port.Cells arena=code==0?Style:PseudoStyleCode(e,code);
                Nome.Resolveloop.RsCssPlan(st,Style,StyleIndex,Nodes,RsElements(),Cnames,Ctext,cdt,cw[3],cw[4],arena,baseDatas,baseData,Cfg.DevicePixelRatio,Cfg.RootFontSize,Cfg.ViewportWidth,Cfg.ViewportHeight,rows,names,cw[8]??Nome.Port.NewCells());
            } else if (cmd==Nome.Resolveloop.RsPlanObjects()) {
                Nome.Resolveloop.RsObjectPlan(Nodes,Attrs,Text,RsElements(),baseData,rows,names);
            } else if (cmd==Nome.Resolveloop.RsLookupObject()) {
                bool v; result=objects.TryGetValue(Nome.Port.CellsAt(rows,i*Nome.Resolveloop.RsWantStride()),out v)?(v?1:0):-1;
            } else if (cmd==Nome.Resolveloop.RsStoreObject()) {
                objects[Nome.Port.CellsAt(rows,i*Nome.Resolveloop.RsWantStride())]=Nome.Resolveloop.RsResult(st)==1;
            } else if (cmd==Nome.Resolveloop.RsPlanFonts()) {
                Nome.StyleSheet sh=Sheets[i]; Nome.Resolveloop.RsFontPlan(st,sh.Loaded?1:0,sh.Src==null?new byte[0]:sh.Src,sh.Toks,sh.Rules,sh.Decls,Utf8(sh.Url),baseData,rows,names);
            } else if (cmd==Nome.Resolveloop.RsLookupFace()) {
                faceByURL.TryGetValue(u,out face); result=face==null?-1:(face.Kind.Length==0?0:1);
            } else if (cmd==Nome.Resolveloop.RsDecodeFace()) {
                Nome.Port.Bytes sfnt=Nome.Port.NewBytes(), kind=Nome.Port.NewBytes(); result=Nome.Resolveplan.RpFont(fetched.Bytes,sfnt,kind);
                face=new Nome.Face(); face.Sfnt=result==Nome.Resolveplan.RpFontRaw()?fetched.Bytes:Nome.Port.BytesBlob(sfnt); face.Kind=RsString(kind,0,Nome.Port.BytesLen(kind)); face.UnitsPerEm=Nome.Resolveplan.RpEm(face.Sfnt,result); faceByURL[u]=face;
            } else if (cmd==Nome.Resolveloop.RsAppendFace()) {
                int b=i*Nome.Resolveloop.RsFaceStride(); Nome.Face f=new Nome.Face(); f.Sfnt=face.Sfnt; f.Kind=face.Kind; f.UnitsPerEm=face.UnitsPerEm;
                f.Family=RsField(names,rows,b+1); f.Descr=RsField(names,rows,b+3); faces.Add(f);
            } else if (cmd==Nome.Resolveloop.RsPlanProfiles()) {
                Nome.StyleSheet sh=Sheets[i]; Nome.Resolveloop.RsProfilePlan(st,sh.Src==null?new byte[0]:sh.Src,sh.Toks,sh.Rules,sh.Decls,Utf8(sh.Url),baseData,cdt,Nodes,Attrs,Text,rows,names);
            } else if (cmd==Nome.Resolveloop.RsStoreProfile()) {
                Nome.Colorprofile.CpAdd(profiles,rows,names,i,fetched.Bytes,0);
                Nome.Port.BytesDrop(utb, 0); utText = new byte[0]; Nome.Port.CellsDrop(utRows, 0);
                Nome.Port.CellsDrop(utSeen, 0); Nome.Port.CellsDrop(utSizes, 0); Nome.Port.CellsDrop(utLens, 0);
            } else if (cmd==Nome.Resolveloop.RsPendingFace()) {
                int b=i*Nome.Resolveloop.RsFaceStride(); Nome.Face f=new Nome.Face();
                f.Family=RsField(names,rows,b+1); f.Descr=RsField(names,rows,b+3); f.Url=u; f.Pending=true; faces.Add(f);
            }
            Nome.Resolveloop.RsApply(st,rows,names,pending,pendingIndex,result,handle); deferredCount=Nome.Resolveloop.RsDeferred(st);
        }
        deferredCount=Nome.Resolveloop.RsDeferred(st); disp=null; boxBuilt=false; resolved=true;
        return Nome.Resolveloop.RsLoaded(st);
        } finally { resBytes=res.Charged(); }
    }

    private Nome.Port.Cells RsElements() {
        Nome.Port.Cells arena=Nome.Port.NewCells(); foreach(int el in Elements()) Nome.Port.CellsPush(arena,el); return arena;
    }
    private static string RsString(Nome.Port.Bytes Text,int at,int n) { return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(Text),at,n); }
    private static string RsField(Nome.Port.Bytes Text,Nome.Port.Cells rows,int k) { return RsString(Text,Nome.Port.CellsAt(rows,k),Nome.Port.CellsAt(rows,k+1)); }

    private static byte[] Utf8(string s) { return System.Text.Encoding.UTF8.GetBytes(s); }

    // --- THE IMAGES (P7.2 slice 3c) -----------------------------------------

    // Every `<img>` the resolve phase reached, by element, and how dense the
    // picture it ended up with is.
    private readonly System.Collections.Generic.Dictionary<int, Nome.Image>
        images = new System.Collections.Generic.Dictionary<int, Nome.Image>();
    private readonly System.Collections.Generic.Dictionary<int, int>
        imgDensity = new System.Collections.Generic.Dictionary<int, int>();
    // VT6: a `<video>`'s picture (`Scene.AttachMedia`): the element's image, and
    // the one it is set to.
    internal Nome.Image MediaImageOf(int el) => images.TryGetValue(el, out var im) ? im : null;
    internal void SetImage(int el, Nome.Image im, int density) { images[el] = im; imgDensity[el] = density; }
    // The same answers for an image a VALUE names, keyed by the element, the
    // property row, WHICH image -- because `background-image` takes a list -- and
    // WHICH PSEUDO-ELEMENT, 0 being the element's own value (D778).
    private readonly System.Collections.Generic.Dictionary<string, Nome.Image>
        cssImages =
        new System.Collections.Generic.Dictionary<string, Nome.Image>();
    private readonly System.Collections.Generic.Dictionary<string, int>
        cssDensity = new System.Collections.Generic.Dictionary<string, int>();
    // The same answers BY RESOLVED URL -- SPEC §5.3 rule 7: a document that names
    // one picture in forty places holds it once, and two places that name it hold
    // the SAME `Image` rather than two with equal numbers.
    private System.Collections.Generic.Dictionary<string, Nome.Image>
        imgByURL =
        new System.Collections.Generic.Dictionary<string, Nome.Image>();

    private static string Key(int el, int prop, int n, int code) {
        return System.FormattableString.Invariant($"{el}:{prop}:{n}:{code}");
    }

    private static Nome.Image BindImage(Nome.Port.Cells info,Nome.Port.Bytes kind) {
        return new Nome.Image { Info=info, Width=Nome.Port.CellsAt(info,0), Height=Nome.Port.CellsAt(info,1), Kind=RsString(kind,0,Nome.Port.BytesLen(kind)) };
    }
    private static Nome.Image DecodeImage(Nome.Engine e,byte[] b,byte[] identity,int mode) {
        var info=Nome.Port.NewCells(); var kind=Nome.Port.NewBytes();
        lock(e.SvgCache) {Nome.Resolveplan.RpImageCached(b,identity,identity,mode,e.SvgCache,info,kind);}
        return BindImage(info,kind);
    }

    public int[] ImageOf(int el) {
        if (!images.ContainsKey(el)) {
            return new int[] {0, 0, 0};
        }
        Nome.Image im = images[el];
        if (im.Kind.Length == 0) {
            return new int[] {0, 0, 0};
        }
        int d = imgDensity.ContainsKey(el) && imgDensity[el] > 0
            ? imgDensity[el] : Nome.Srcset.SsOne();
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

    private static int AtDensity(int px,int den) { return Nome.Resolveplan.RpDensity(px,den); }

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
        Nome.Image im = cssImages[k];
        if (im.Kind.Length == 0) {
            return new int[] {0, 0, 0};
        }
        int d = cssDensity.ContainsKey(k) && cssDensity[k] > 0
            ? cssDensity[k] : Nome.Srcset.SsOne();
        return new int[] { AtDensity(im.Width, d), AtDensity(im.Height, d), 1 };
    }

        // --- THE FACES (P7.2 slice 3b) ------------------------------------------

    // Every `@font-face` this document reached, by resolved URL -- SPEC §5.3
    // rule 7 for a parsed font: one file unwrapped once, however many rules name
    // it.
    private System.Collections.Generic.Dictionary<string, Nome.Face>
        faceByURL =
        new System.Collections.Generic.Dictionary<string, Nome.Face>();
    // Every `@font-face` the resolve phase filled, in the order the document
    // declared them.
    private System.Collections.Generic.List<Nome.Face> faces =
        new System.Collections.Generic.List<Nome.Face>();
    // D1299: the DERIVED faces kin's `TfDerivePlan` asked for and `ViDerive`
    // made, after `faces` in the face table; not bundled. See the Go host's
    // `deriveFaces`.
    private readonly System.Collections.Generic.List<Nome.Face> derived =
        new System.Collections.Generic.List<Nome.Face>();
    // The computed-text table `nome.usedtext` reads (D1034): interned texts, a
    // start, a length and a writer per (node, slot), and the intern map; and
    // `nome.usedlen`'s font sizes and lengths over it (D1038). Dropped when the
    // cascade runs again.
    private readonly Nome.Port.Bytes utb = Nome.Port.NewBytes();
    private byte[] utText = new byte[0];
    private readonly Nome.Port.Cells utRows = Nome.Port.NewCells();
    private readonly Nome.Port.Cells utSeen = Nome.Port.NewCells();
    /// D1405: the `@color-profile` table (`nome.colorprofile`), filled by
    /// `Resolve` and read by the computed-text table and the PDF writer.
    private Nome.Port.Cells profiles = Nome.Port.NewCells();
    /// <summary>The document's `@color-profile` table (D1405), for the SVG painter (D1432).</summary>
    internal Nome.Port.Cells ProfileTable() { return profiles; }
    // Every declaration's text, kept as each sheet is handed in
    // (`cw-sheet-texts`, D1106) -- what `nome.substitute` reads.
    private Nome.Port.Bytes cdt = Nome.Port.NewBytes();
    private readonly Nome.Port.Cells utSizes = Nome.Port.NewCells();
    // Kin's viewport arena (`nome.cssvalues`' `vp-set`, D1226).
    private readonly Nome.Port.Cells vp = Nome.Port.NewCells();
    // The render's generator answers (BG3a): handed from pass to pass of one
    // render, so a memoised generator is read once; and this document's
    // generator account (`gr-init`).
    internal Nome.Engine.GenMemo Gens = new Nome.Engine.GenMemo();
    private Nome.Port.Cells genSt;
    internal Nome.Port.Cells GenAcct() {
        if (genSt == null) { genSt = Nome.Port.NewCells(); Nome.Bulkgen.GrInit(genSt); }
        return genSt;
    }
    private readonly Nome.Port.Cells utLens = Nome.Port.NewCells();
    // `nome.styleshare`'s four arenas over the table (D1091), then
    // `su-fill`'s footer key (D1500).
    private readonly Nome.Port.Cells[] utShare = {Nome.Port.NewCells(),
        Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
        Nome.Port.NewCells()};

    // Every `@font-face` the document declares, fetched and unwrapped, in the
    // order it declared them.
    /// <summary>Fetches every `&lt;object data&gt;` and keeps only WHETHER it
    /// arrived.</summary>
    /// <summary>Builds the box tree and answers its ROOT box, or -1.</summary>
    ///
    /// FIRST CALLER OUTSIDE A GATE (D824). And the cache is a COST guard and not
    /// a correctness one -- rebuilding gives the same tree; the correctness half
    /// is the invalidation, in `Resolve`.
    internal int BoxTree(Nome.Engine e) { using var scope = e.Scope();
        if (boxBuilt) {
            return boxRoot;
        }
        Nome.Port.Cells d = Display(e);
        Nome.Port.Cells g = Generated(e);
        if (LazyMark >= 0 && Nome.Port.CellsLen(Xr) > 0) {
            BlockOrder();
        }
        boxes = Nome.Port.NewCells();
        boxKids = Nome.Port.NewCells();
        if (LazyMark >= 0 && Nome.Port.CellsLen(Xr) > 0) {
            // THE LAZY RENDER'S PLACEHOLDERS (BG2b-3, D1678): every held
            // host's boxes built after every other box, by kin's host loop.
            Used();
            boxRoot = Nome.Lazy.LzBoxTree(boxes, boxKids, Nodes, SlotOf, Text, d, g,
                DocumentElement(), Xr, Attrs, utText, utRows, BoxMarks);
        } else {
            boxRoot = Nome.Boxtree.BtBuild(boxes, boxKids, Nome.Port.NewCells(),
                Nome.Port.NewCells(), Nome.Port.NewCells(), Nodes, SlotOf, Text,
                d, g, DocumentElement());
        }
        // A multicol container's own text moves into an anonymous block (D1016).
        Used();
        Nome.Layoutfill.LoWrapMulticol(boxes, boxKids, utText, utRows, utSizes, utLens,
            Cfg.RootFontSize, Nome.Port.NewCells());
        if (LazyMark >= 0 && Nome.Port.CellsLen(BoxMarks) > 0) {
            // D1694: the fix-ups' boxes put back in their owners' blocks.
            boxRoot = Nome.Lazyorder.LzBoxBlockOrder(boxes, boxKids, BoxMarks, boxRoot);
        }
        // D1702: pgen packed, one cell a node; see the Go host.
        Nome.Boxtree.PgPack(g);
        // D1882: disp kept only for the lazy render's cut; see the Go host.
        if (!(LazyMark >= 0 && Nome.Port.CellsLen(Xr) > 0)) {
            disp = null;
        }
        boxBuilt = true;
        return boxRoot;
    }

    /// <summary>BG2b-4a (D1694): each held host's records one block after
    /// every outer one (`LzBlockOrder`): the node arena, the style arena and
    /// every table naming a node. The maps this host keeps by node are moved
    /// by kin's permutation; the computed-text table and the pseudo-elements'
    /// arenas are dropped and refilled in the new order.</summary>
    private void BlockOrder() {
        if (blockOrdered || Nome.Port.CellsLen(HostSums) == 0) {
            return;
        }
        blockOrdered = true;
        Used();
        int mark = LazyMark;
        var newid = Nome.Port.NewCells();
        int next = Nome.Lazyorder.LzBlockOrder(Nodes, Xr, LazyMarks, BlockMarks, SlotOf,
            Style, StyleIndex, cw[0], cw[6], pgen, pimg, gcx, disp, Attrs, Text,
            utText, utRows, HostSums, cq, mark, newid);
        if (next < 0) {
            return;
        }
        LazyMark = next;
        int n = Nome.Port.CellsLen(newid);
        System.Func<int, int> moved = el => el < mark || el >= n ? el : Nome.Port.CellsAt(newid, el);
        Remap(images, moved);
        Remap(imgDensity, moved);
        Remap(objects, moved);
        RemapKeyed(cssImages, moved);
        RemapKeyed(cssDensity, moved);
        pstyle.Clear();
        Nome.Port.BytesDrop(utb, 0);
        utText = new byte[0];
        Nome.Port.CellsDrop(utRows, 0);
        Nome.Port.CellsDrop(utSeen, 0);
        Nome.Port.CellsDrop(utSizes, 0);
        Nome.Port.CellsDrop(utLens, 0);
        foreach (var c in utShare) {
            Nome.Port.CellsDrop(c, 0);
        }
    }

    private static void Remap<V>(System.Collections.Generic.Dictionary<int, V> m, System.Func<int, int> moved) {
        var back = new System.Collections.Generic.List<System.Collections.Generic.KeyValuePair<int, V>>();
        foreach (var kv in new System.Collections.Generic.List<System.Collections.Generic.KeyValuePair<int, V>>(m)) {
            int to = moved(kv.Key);
            if (to != kv.Key) {
                m.Remove(kv.Key);
                back.Add(new System.Collections.Generic.KeyValuePair<int, V>(to, kv.Value));
            }
        }
        foreach (var kv in back) {
            m[kv.Key] = kv.Value;
        }
    }

    private static void RemapKeyed<V>(System.Collections.Generic.Dictionary<string, V> m, System.Func<int, int> moved) {
        var back = new System.Collections.Generic.List<System.Collections.Generic.KeyValuePair<string, V>>();
        foreach (var kv in new System.Collections.Generic.List<System.Collections.Generic.KeyValuePair<string, V>>(m)) {
            string[] f = kv.Key.Split(':');
            int el = int.Parse(f[0], System.Globalization.CultureInfo.InvariantCulture);
            int to = moved(el);
            if (to != el) {
                m.Remove(kv.Key);
                back.Add(new System.Collections.Generic.KeyValuePair<string, V>(Key(to,
                    int.Parse(f[1], System.Globalization.CultureInfo.InvariantCulture),
                    int.Parse(f[2], System.Globalization.CultureInfo.InvariantCulture),
                    int.Parse(f[3], System.Globalization.CultureInfo.InvariantCulture)), kv.Value));
            }
        }
        foreach (var kv in back) {
            m[kv.Key] = kv.Value;
        }
    }

    /// <summary>Fills the two arenas `rd-run` reads -- `nome.adjoin`'s facts and
    /// `nome.blocklayout`'s box model -- one row per box in box order.</summary>
    ///
    /// THE SECOND OF THE PROJECTION DRIVER'S THREE PREREQUISITES (D824). And the
    /// logical-to-physical mapping is ASKED, not copied: `wm-physical` turns a
    /// logical term plus a mode into a side, because writing 6.4's table out here
    /// would be a fifth copy of a table kin owns.
    /// <summary>Kin fills layout facts.</summary>
    internal int LayoutFacts(Nome.Engine e, Nome.Port.Cells facts,
                           Nome.Port.Cells model) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Layoutfill.LoLayoutFacts(boxes, boxKids, Nodes, Text, utText, utRows, utSizes, utLens,
            ImageTable(), WmTable(), gridNames, gridText, Nome.Port.NewCells(), boxRoot,
            Cfg.RootFontSize, facts, model);
    }

    internal int TextPass(Nome.Engine e, Nome.Port.Cells facts,
        Nome.Port.Cells model, Nome.Port.Cells lines, Nome.Port.Cells heights,
        Nome.Port.Cells texts, Nome.Port.Cells runs, Nome.Port.Cells uni,
        Nome.Port.Cells atomics, Nome.Port.Cells intr, int inline, int dir) { using var scope = e.Scope();
        // R1: a pass that asked for a pending face runs again once filled;
        // its outputs are the caller's arenas, so they are emptied first.
        if (PendingFaces() == 0) return TextPassOnce(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir);
        var outs = new[] { facts, model, lines, heights, texts, runs, uni, atomics, intr };
        var marks = new int[outs.Length];
        for (int k = 0; k < outs.Length; k++) marks[k] = Nome.Port.CellsLen(outs[k]);
        while (true) {
            long before = Nome.Port.FaceWants();
            int n = TextPassOnce(e, facts, model, lines, heights, texts, runs, uni, atomics, intr, inline, dir);
            if (Nome.Port.FaceWants() == before || !RefillFaces(before)) return n;
            for (int k = 0; k < outs.Length; k++) Nome.Port.CellsDrop(outs[k], marks[k]);
        }
    }

    private int TextPassOnce(Nome.Engine e, Nome.Port.Cells facts,
        Nome.Port.Cells model, Nome.Port.Cells lines, Nome.Port.Cells heights,
        Nome.Port.Cells texts, Nome.Port.Cells runs, Nome.Port.Cells uni,
        Nome.Port.Cells atomics, Nome.Port.Cells intr, int inline, int dir) {
        BoxTree(e);
        Used();
        DeriveFaces();
        var fspan = Nome.Port.NewCells();
        byte[] fdesc = FaceTable(fspan);
        return Nome.Textpass.TpTextPass(boxes, boxKids, Nodes, Attrs, Text, utText, utRows,
            utSizes, utLens, WmTable(), ImageTable(), FaceBlobs(), fdesc, fspan, facts,
            model, lines, heights, texts, runs, uni, atomics, intr, Nome.Port.NewCells(),
            AutoBlock, LinkRows, boxRoot, inline, dir, Cfg.RootFontSize);
    }

    /// <summary>SPEC 5.6's face table (D1054): every face's descriptor text
    /// concatenated, with a start and a length a face into it.</summary>
    internal byte[] FaceTable(Nome.Port.Cells fspan) {
        var fdesc = new System.Collections.Generic.List<byte>();
        var all = new System.Collections.Generic.List<Nome.Face>(faces);
        all.AddRange(derived);
        foreach (var f in all) {
            byte[] d = System.Text.Encoding.UTF8.GetBytes(f.Descr);
            Nome.Port.CellsPush(fspan, fdesc.Count);
            Nome.Port.CellsPush(fspan, d.Length);
            fdesc.AddRange(d);
        }
        return fdesc.ToArray();
    }

    /// <summary>The missing-glyph warning in words (D1299, `pj-missing-text`).</summary>
    internal string MissingText(Nome.Port.Cells info) {
        var msg = Nome.Port.NewBytes();
        Nome.Projloop.PjMissingText(info, utText, utRows, msg);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    }

    /// <summary>The missing characters as a pack request reads them (D1473, `pj-missing-wants`).</summary>
    internal string MissingWants(Nome.Port.Cells info) {
        var msg = Nome.Port.NewBytes();
        Nome.Projloop.PjMissingWants(info, Nodes, Attrs, Text, msg);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    }

    /// <summary>The missing-dictionary warning (B15, `hr-missing`).</summary>
    internal string MissingHyphenation() {
        var msg = Nome.Port.NewBytes();
        Nome.Hyphenreg.HrMissing(Nodes, Attrs, Text, utText, utRows, 0, msg);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    }

    /// <summary>The Prince compatibility warning (B26, `pc-text`).</summary>
    internal string PrinceCompat() {
        if (Nome.Port.CellsLen(Pcseen) == 0) return "";
        var msg = Nome.Port.NewBytes();
        Nome.Prince.PcText(Pcseen, msg);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    }

    /// <summary>The missing-word-list warning (B14/B15, `sr-missing`).</summary>
    internal string MissingSegmentation() {
        var msg = Nome.Port.NewBytes();
        Nome.Segreg.SrMissing(Nodes, Text, msg);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    }

    /// <summary>And every face's sfnt, in the order they were declared.</summary>
    internal byte[][] FaceBlobs() {
        var fb = new byte[faces.Count + derived.Count][];
        for (int i = 0; i < faces.Count; i++) {
            fb[i] = faces[i].Sfnt;
        }
        for (int i = 0; i < derived.Count; i++) {
            fb[faces.Count + i] = derived[i].Sfnt;
        }
        return fb;
    }

    /// <summary>D1299: the derived faces the text asks for and the face table
    /// lacks, planned and made by kin; the host appends. A plan that needs a
    /// pending face fills them first. See the Go host's `deriveFaces`.</summary>
    internal void DeriveFaces() {
        for (int round = 0; round < 2; round++) {
            var fspan = Nome.Port.NewCells();
            byte[] fdesc = FaceTable(fspan);
            var wants = Nome.Port.NewCells();
            int n = Nome.Textfaces.TfDerivePlan(Nodes, Attrs, Text, utText, utRows, utSizes,
                Cfg.RootFontSize, FaceBlobs(), fdesc, fspan, wants);
            if (n < 0) { FillFaces(); continue; }
            for (int at = 0; at < Nome.Port.CellsLen(wants); ) {
                int b = Nome.Port.CellsAt(wants, at), k = Nome.Port.CellsAt(wants, at + 1);
                var key = Nome.Port.NewCells();
                for (int i = 0; i < k; i++) Nome.Port.CellsPush(key, Nome.Port.CellsAt(wants, at + 2 + i));
                at += 2 + k;
                Nome.Face basef = faces[b];
                var outp = Nome.Port.NewBytes();
                if (Nome.Faceinstance.ViDerive(basef.Sfnt, b, key, outp) == 1) {
                    var f = new Nome.Face();
                    f.Family = basef.Family; f.Descr = basef.Descr; f.Kind = basef.Kind;
                    byte[] prefix = Nome.Port.BytesBlob(outp);
                    // The prefix kin wrote, then the base's own bytes.
                    f.Sfnt = new byte[prefix.Length + basef.Sfnt.Length];
                    System.Array.Copy(prefix, f.Sfnt, prefix.Length);
                    System.Array.Copy(basef.Sfnt, 0, f.Sfnt, prefix.Length, basef.Sfnt.Length);
                    f.UnitsPerEm = basef.UnitsPerEm;
                    derived.Add(f);
                }
            }
            return;
        }
    }

    /// <summary>SPEC 2.2's loop, `PjProject` (HK.4), over this document's
    /// tables: the text, the rounds, the settle check and every placement.
    /// The Go host's `Project` has the rest.</summary>
    internal int ProjectLoop(Nome.Port.Cells facts, Nome.Port.Cells model,
        Nome.Port.Cells brk, Nome.Port.Cells frags,
        Nome.Port.Cells placed, Nome.Port.Cells windows, Nome.Port.Cells texts,
        Nome.Port.Cells runs, Nome.Port.Cells uni, Nome.Port.Cells outp,
        Nome.Port.Cells info, Nome.Port.Cells geo, Nome.Medium m) {
        Used();
        DeriveFaces();
        var fspan = Nome.Port.NewCells();
        byte[] fdesc = FaceTable(fspan);
        var imgs=ImageTable();
        var shapeKeys=Nome.Port.NewCells();
        var win = Gens.window;
        Nome.Projloop.PjStep(boxes, boxKids, Nodes, Attrs, Text, utText, utRows,
            utSizes, utLens, WmTable(), imgs, FaceBlobs(), fdesc, fspan, facts,
            model, brk, gridNames, gridText, AutoBlock, LinkRows, frags, placed,
            windows, texts, runs, uni, outp, info, cw[8], cdt, cw[3], cw[4], pgen, pimg, gcx, Style, StyleIndex, Cnames, Ctext, geo, boxRoot, m.Inline, m.FirstRoom,
            m.NextRoom, m.Mode, m.Dir, Cfg.RootFontSize, utShare[1], Cfg.ViewportWidth,
            Cfg.ViewportHeight, vp, CssImageTable(), shapeKeys, ShapePictures(shapeKeys), RenderOwned ? 1 : 0,
            win == null ? Nome.Port.NewCells() : win.st, win == null ? Nome.Port.NewCells() : win.summary,
            win == null ? Nome.Port.NewCells() : win.carry, win == null ? Nome.Port.NewCells() : win.plain,
            win == null ? Nome.Port.NewCells() : win.fwd, win == null ? Nome.Port.NewCells() : win.fids);
        if (win != null) win.uni = uni;
        return Nome.Emitfile.EfSvgRequest(imgs,CssImageTable());
    }

    /// <summary>`nome.layoutfill`'s `wmd` arena (SPEC 5.6): each node's
    /// writing mode and direction as the cascade folded with them
    /// (D561).</summary>
    private Nome.Port.Cells WmTable() {
        Nome.Cascadeloop.CwWmGrow(cw[6], Nodes);
        return cw[6];
    }

    // The document's line-name arenas (D991); the Go host's `gridIdents`.
    private readonly Nome.Port.Cells gridNames = Nome.Port.NewCells();
    private readonly Nome.Port.Cells gridText = Nome.Port.NewCells();

    /// <summary>The box arena, for `Engine.Project`.</summary>
    internal Nome.Port.Cells BoxesArena() { return boxes; }

    /// <summary>And the kid arena beside it.</summary>
    internal Nome.Port.Cells BoxKidsArena() { return boxKids; }

    /// <summary>`nome.paintfill`'s `imgs` arena (SPEC 5.6): each node's
    /// `ImageOf`, -1 and -1 for none.</summary>
    private Nome.Port.Cells ImageTable() {
        var imgs=Nome.Port.NewCells(); Used(); Nome.Resolveplan.RpNaturalBegin(imgs,Nome.Dom.NodeCount(Nodes));
        foreach (var entry in images) {
            int el=entry.Key; var im=entry.Value; if (im==null) continue;
            Nome.Resolveplan.RpNatural(im.Info,System.Text.Encoding.UTF8.GetBytes(im.Kind),(imgDensity.ContainsKey(el)?imgDensity[el]:0),el,utText,utRows,imgs);
        }
        // D1671: the vector rows in element order, for `pf-natural` to halve.
        Nome.Resolveplan.RpNaturalEnd(imgs);
        return imgs;
    }

    /// <summary>`nome.paintfill`'s `bgx`, `bgl` and `bgn` arenas (SPEC 5.6),
    /// which `PfLayerTables` builds from the table and `CssImageTable`.</summary>
    private Nome.Port.Cells[] LayerTables() {
        Used();
        Nome.Port.Cells bgx = Nome.Port.NewCells();
        Nome.Port.Cells bgl = Nome.Port.NewCells();
        Nome.Port.Cells bgn = Nome.Port.NewCells();
        Nome.Paintfill.PfLayerTables(Nodes, utText, utRows, CssImageTable(), bgx, bgl, bgn);
        return new Nome.Port.Cells[] {bgx, bgl, bgn};
    }

    /// <summary>`PjFloatShapes`' `skeys` and `spics` (D1413): each element's
    /// fetched `shape-outside` picture as emission binds pictures -- its kind,
    /// bytes and vector source -- in element order. Kin decodes it.</summary>
    private byte[][] ShapePictures(Nome.Port.Cells keys) {
        int prop=Nome.Projloop.PjShapeProp();
        var found=new System.Collections.Generic.SortedDictionary<int, Nome.Image>();
        foreach (var en in cssImages) {
            string[] k=en.Key.Split(':');
            if (en.Value!=null && int.Parse(k[1], System.Globalization.CultureInfo.InvariantCulture)==prop
                && int.Parse(k[2], System.Globalization.CultureInfo.InvariantCulture)==0
                && int.Parse(k[3], System.Globalization.CultureInfo.InvariantCulture)==0)
                found[int.Parse(k[0], System.Globalization.CultureInfo.InvariantCulture)]=en.Value;
        }
        var output=new byte[found.Count*3][];
        int i=0;
        foreach (var en in found) {
            Nome.Image im=en.Value;
            Nome.Port.CellsPush(keys,en.Key);
            var vector=Nome.Port.NewBytes();
            Nome.Resolveplan.RpVector(im.Info,vector);
            output[i*3]=System.Text.Encoding.UTF8.GetBytes(im.Kind);
            output[i*3+1]=im.Bytes;
            output[i*3+2]=Nome.Port.BytesBlob(vector);
            i++;
        }
        return output;
    }

    /// <summary>`nome.paintfill`'s `cimg` arena (SPEC 5.6): every picture the
    /// resolve phase fetched for a computed value, by its key, with its natural
    /// size after its density (-1 and -1 for bytes no codec reads).</summary>
    private Nome.Port.Cells CssImageTable() {
        var output=Nome.Port.NewCells();
        Used();
        foreach (var en in cssImages) {
            string[] k=en.Key.Split(':'); Nome.Image im=en.Value; cssDensity.TryGetValue(en.Key,out int density);
            Nome.Resolveplan.RpCssNatural(im==null?Nome.Port.NewCells():im.Info,
                im==null?new byte[0]:System.Text.Encoding.UTF8.GetBytes(im.Kind),
                int.Parse(k[0], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[1], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[2], System.Globalization.CultureInfo.InvariantCulture),int.Parse(k[3], System.Globalization.CultureInfo.InvariantCulture),density,utText,utRows,output);
        }
        return output;
    }

    // D1494's rule for the staged API: Resolve is what prepares a document's
    // pictures, so a document never resolved emits none of its img, inline svg or
    // object pictures (under PDF/UA, a Figure refusal that says the svg has no
    // alternative when it has one). Engine.Render always resolves; a caller that
    // skipped it is told, by name. A document with no such element emits
    // unresolved as before.
    internal void RequireResolved() {
        if (resolved) return;
        // D1565: kin's count (`rs-picture-elements`), an embed, a video poster
        // and an image input among them.
        int n = Nome.Resolveloop.RsPictureElements(Nodes, Attrs, Text);
        if (n > 0) throw new System.InvalidOperationException("resolve-required: this document was never resolved, so its " + n + " picture elements (img, svg, and an object, embed, video poster or image input naming one) are not prepared and the PDF would leave them out: call Resolve on the document before Project and Emit");
    }

    internal byte[][] EmissionPictures(Nome.Engine e, Nome.Port.Cells keys, Nome.Port.Cells geo) {
        BoxTree(e);
        Used();
        Nome.Port.Cells[] lt = LayerTables();
        Nome.Emitfile.EfPictureKeys(boxes, Nodes, utText, utRows, ImageTable(), pgen, lt[0], lt[2], geo, keys);
        byte[][] output = new byte[Nome.Port.CellsLen(keys) / 3 * 3][];
        for (int i = 0; i < output.Length / 3; i++) {
            int el = Nome.Port.CellsAt(keys, i * 3), prop = Nome.Port.CellsAt(keys, i * 3 + 1), n = Nome.Port.CellsAt(keys, i * 3 + 2);
            Nome.Image im = prop < 0 ? (images.ContainsKey(el) ? images[el] : null) : (cssImages.ContainsKey(Key(el, prop, n, 0)) ? cssImages[Key(el, prop, n, 0)] : null);
            output[i * 3] = im == null ? new byte[0] : System.Text.Encoding.UTF8.GetBytes(im.Kind);
            output[i * 3 + 1] = im == null ? new byte[0] : im.Bytes;
            var vector=Nome.Port.NewBytes(); if (im!=null) Nome.Resolveplan.RpVector(im.Info,vector);
            output[i * 3 + 2]=Nome.Port.BytesBlob(vector);
        }
        return output;
    }

    internal int EmitFile(Nome.Projection p, Nome.Projection.PaintInputs paint, byte[][] pictures, int bgBase, Nome.Port.Cells output, Nome.Port.Cells job) {
        if (Nome.Port.CellsLen(profiles) > 0) {
            // D1405: the document's profiles ride in its own copy of the job.
            Nome.Port.Cells own = Nome.Port.NewCells();
            Nome.Pdfjob.JbWithProfiles(job, profiles, own);
            job = own;
        }
        if (LazyMark >= 0 && Nome.Port.CellsLen(BlockMarks) > 0 && (PendingFaces() == 0
                || Nome.Emitfile.EfSvgRequest(ImageTable(), CssImageTable()) == 0)) {
            // THE CUT (BG2b-4a, D1695): every held host's records given back
            // from the arenas emission does not read. Only when this attempt
            // is the last: no face is pending, or nothing emission draws can
            // ask for one (an SVG picture's text).
            Nome.Lazyorder.LzCutDead(BlockMarks, Style, StyleIndex, disp ?? Nome.Port.NewCells(),
                cw[6], SlotOf, Nome.Port.CellsLen(paint.Plan) > 0 ? Nome.Port.NewCells() : utSizes);
        }
        return p.EmitFile(paint, pictures, bgBase, FaceBlobs(), boxes, Nodes, Attrs, Text, utText, utRows,
            System.Text.Encoding.UTF8.GetBytes(BaseURL()), LinkRows, output, LimitCounters, cw[8], job,
            boxKids, pgen, gcx, utSizes, utLens, Gens.window);
    }

    /// <summary>The paint inputs every page reads, `EpPaintInputs` (HK.4):
    /// the order with its opacity groups and the paint arenas, over this
    /// document's tables and a projection's placements and text rows.</summary>
    /// <summary>... and answers how many background pictures the document's
    /// boxes have (`PfBgPictures`), which the page images' ids follow (B23).</summary>
    internal int PaintInputs(Nome.Engine e, Nome.Port.Cells frags, Nome.Port.Cells placed,
            Nome.Port.Cells texts, Nome.Port.Cells steps, Nome.Port.Cells colours,
            Nome.Port.Cells borders, Nome.Port.Cells radii, Nome.Port.Cells images,
            Nome.Port.Cells lattice, Nome.Port.Cells index, Nome.Port.Cells tags,
            Nome.Port.Cells geo, int mode, Nome.Medium m, int filePages, Nome.Port.Cells plan) {
        Media(e, m);
        Nome.Projloop.PjUseViewport(vp, geo, mode);
        BoxTree(e);
        Used();
        Nome.Port.Cells[] lt = LayerTables();
        Nome.Port.Cells fspan = Nome.Port.NewCells();
        byte[] fdesc = FaceTable(fspan);
        Nome.Emitloop.EpTablePaintInputs(boxes, boxKids, Nodes, utText, utRows, utSizes,
            utLens, ImageTable(), lt[0], lt[1], placed, texts, steps, colours,
            borders, radii, images, lattice, index, Cfg.RootFontSize,
            Cfg.ViewportWidth, Cfg.ViewportHeight, vp, Attrs, Text, tags, frags,
            FaceBlobs(), fdesc, fspan, FilterAssets(), filePages, plan);
        return Nome.Paintfill.PfBgPictures(boxes, lt[0], lt[2], Nome.Port.NewCells());
    }

    /// <summary>The inline SVGs' assets an HTML element's url() filter may draw a
    /// fetched feImage raster from (D1432), only when some feImage names one;
    /// in element order.</summary>
    internal byte[][] FilterAssets() {
        if (Nome.Htmlfilter.HlWantsAssets(Nodes, Attrs, Text) == 0) return new byte[0][];
        var els = new System.Collections.Generic.List<int>();
        foreach (var en in this.images) {
            if (en.Value != null && en.Value.Kind == "svg") els.Add(en.Key);
        }
        els.Sort();
        var output = new System.Collections.Generic.List<byte[]>();
        foreach (int el in els) {
            var v = Nome.Port.NewBytes();
            Nome.Resolveplan.RpVector(this.images[el].Info, v);
            byte[] b = Nome.Port.BytesBlob(v);
            if (b.Length > 0) output.Add(b);
        }
        return output.ToArray();
    }

    /// <summary>`nome.paint`'s box arena: `PfPaintBoxes` (HK.2).</summary>
    internal int PaintBoxes(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Paintfill.PfPaintBoxes(boxes, boxKids, Nodes, utText, utRows,
            utLens, ImageTable(), outp);
    }

    /// <summary>`nome.dlbuild`'s colour arena: `PfBackgrounds`
    /// (HK.2).</summary>
    internal int Backgrounds(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Paintfill.PfBackgrounds(boxes, Nodes, utText, utRows, utLens,
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), outp);
    }

    /// <summary>`nome.dlbuild`'s image arena: `PfImages` (HK.2).</summary>
    internal int Images(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Paintfill.PfImages(boxes, Nodes, utText, utRows, utSizes, utLens,
            ImageTable(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Cfg.RootFontSize, Nome.Cssvalues.VpWidth(vp, Cfg.ViewportWidth), Nome.Cssvalues.VpHeight(vp, Cfg.ViewportHeight), outp);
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
    internal int Lattices(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        Nome.Port.Cells[] lt = LayerTables();
        return Nome.Paintfill.PfLattices(boxes, utText, utRows, utSizes, utLens, lt[0], lt[1],
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Cfg.RootFontSize,
            Nome.Cssvalues.VpWidth(vp, Cfg.ViewportWidth), Nome.Cssvalues.VpHeight(vp, Cfg.ViewportHeight), outp);
    }

    /// <summary>`nome.dlbuild`'s radii arena: `PfRadii` (HK.2).</summary>
    internal int Radii(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Paintfill.PfRadii(boxes, Nodes, utText, utRows, utSizes, utLens,
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Cfg.RootFontSize, Nome.Cssvalues.VpWidth(vp, Cfg.ViewportWidth), Nome.Cssvalues.VpHeight(vp, Cfg.ViewportHeight), outp);
    }

    /// <summary>`nome.dlbuild`'s border arena: `PfBorders` (HK.2).</summary>
    internal int Borders(Nome.Engine e, Nome.Port.Cells outp) { using var scope = e.Scope();
        BoxTree(e);
        Used();
        return Nome.Paintfill.PfBorders(boxes, Nodes, utText, utRows, utLens,
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(), outp);
    }

    /// <summary>How many boxes the tree has.</summary>
    internal int BoxCount(Nome.Engine e) { using var scope = e.Scope();
        BoxTree(e);
        return Nome.Boxtree.BxCount(boxes);
    }

    /// <summary>One field of one box -- `Boxtree.Bf*` names them.</summary>
    internal int BoxAt(Nome.Engine e, int box, int field) { using var scope = e.Scope();
        BoxTree(e);
        return Nome.Boxtree.BxAt(boxes, box, field);
    }

    /// <summary>The `i`th child of a box, by its place in that run.</summary>
    internal int BoxKid(Nome.Engine e, int box, int i) { using var scope = e.Scope();
        BoxTree(e);
        return Nome.Port.CellsAt(boxKids,
            Nome.Boxtree.BxAt(boxes, box, Nome.Boxtree.BfFirst()) + i);
    }

    // Which index a sheet sits at, because `DeclText` takes one -- and a face's
    // family descriptor is read through the same door every declaration is.
    private int SheetIndexOf(Nome.StyleSheet sh) {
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
        FillFaces();
        Nome.Face f = faces[i];
        return new string[] { f.Family, f.UnitsPerEm.ToString(System.Globalization.CultureInfo.InvariantCulture), f.Kind };
    }

    // The sfnt of the ith face, which is what stage 2 shapes with.
    public byte[] FaceBytes(int i) {
        if (i < 0 || i >= faces.Count) {
            return new byte[0];
        }
        FillFaces();
        return faces[i].Sfnt;
    }

    // How many faces resolve left pending (R1, D1286) and nothing has filled.
    public int PendingFaces() {
        int n = 0;
        foreach (var f in faces) if (f.Pending) n++;
        return n;
    }

    // Every pending face fetched, in order, through the resolve stage's own
    // registry and charge, and unwrapped as `rs-decode-face` does. Indices do
    // not move. Unit lengths read faces, so they are measured again.
    internal void FillFaces() { FillWanted(-1); }

    // After a stage asked for pending faces (the want count moved past
    // `before`): the faces it asked for (B21), or every pending face when the
    // wants name none still pending. Whether anything was filled.
    internal bool RefillFaces(long before) { return FillWanted(before) || FillWanted(-1); }

    // The pending faces asked for after the want count was `since` (-1: every
    // one). A face never asked for stays pending: no answer of the stage read
    // it, so its answer is the one every face filled gives.
    internal bool FillWanted(long since) {
        if (PendingFaces() == 0) return false;
        bool filled = false;
        Nome.Resources res = ExpandResources();
        res.ChargeFrom(resBytes);
        try {
            for (int i = 0; i < faces.Count; i++) {
                var f = faces[i];
                // A bundled face is filled asked or not; an optional pack's only when asked.
                if (!f.Pending || (since >= 0 && !Nome.Port.FaceWantedSince(i, since)
                        && Nome.Bundledfonts.BfId(System.Text.Encoding.UTF8.GetBytes(f.Url)) >= Nome.Bundledfonts.BfCount())) continue;
                filled = true;
                f.Pending = false;
                var fetched = res.Get(f.Url);
                if (fetched.Kind != 0) continue;
                Nome.Port.Bytes sfnt = Nome.Port.NewBytes(), kind = Nome.Port.NewBytes();
                int result = Nome.Resolveplan.RpFont(fetched.Bytes, sfnt, kind);
                f.Sfnt = result == Nome.Resolveplan.RpFontRaw() ? fetched.Bytes : Nome.Port.BytesBlob(sfnt);
                f.Kind = RsString(kind, 0, Nome.Port.BytesLen(kind));
                f.UnitsPerEm = Nome.Resolveplan.RpEm(f.Sfnt, result);
            }
        } finally { resBytes = res.Charged(); }
        if (filled) { Nome.Port.CellsDrop(utSizes, 0); Nome.Port.CellsDrop(utLens, 0); }
        return filled;
    }

    // The document's own base, which is `<base href>` resolved against the
    // config's -- `nome.docurl`'s answer, because which `<base>` counts and what
    // happens to an invalid one are HTML's rules and not a host's.
    internal string BaseURL() {
        string cfgBase = Cfg.BaseURL == null ? "" : Cfg.BaseURL;
        var outc = Nome.Port.NewCells();
        var recs = Nome.Port.NewCells();
        var tmp = Nome.Port.NewCells();
        var inb = Nome.Port.NewCells();
        // AND FIVE FOR UTS #46, which `domain to ASCII` needs and kin cannot
        // allocate for itself.
        var i1 = Nome.Port.NewCells();
        var i2 = Nome.Port.NewCells();
        var i3 = Nome.Port.NewCells();
        var i4 = Nome.Port.NewCells();
        var i5 = Nome.Port.NewCells();
        int cfgRec = -1;
        if (cfgBase.Length > 0) {
            byte[] b = System.Text.Encoding.UTF8.GetBytes(cfgBase);
            for (int i = 0; i < b.Length; i++) {
                Nome.Port.CellsPush(inb, b[i] & 0xff);
            }
            cfgRec = Nome.Url.Parse(outc, recs, tmp, inb, 0,
                                    Nome.Port.CellsLen(inb), -1,
                                    i1, i2, i3, i4, i5);
            if (Nome.Port.CellsAt(recs, cfgRec + Nome.Url.UfValid()) != 1) {
                cfgRec = -1;
            }
        }
        int r = Nome.Docurl.DocumentBase(outc, recs, tmp, inb, Nodes, Attrs,
                                         Text, Root, cfgRec, i1, i2, i3, i4,
                                         i5);
        if (r < 0 || Nome.Port.CellsAt(recs, r + Nome.Url.UfValid()) != 1) {
            return cfgBase;
        }
        var sink = Nome.Port.NewCells();
        Nome.Url.Serialize(sink, outc, recs, r);
        var bs = new byte[Nome.Port.CellsLen(sink)];
        for (int i = 0; i < bs.Length; i++) {
            bs[i] = (byte) Nome.Port.CellsAt(sink, i);
        }
        return System.Text.Encoding.UTF8.GetString(bs);
    }

    // THE CASCADE: `nome.cascadeloop` (HK.6) over each sheet, then each `style`
    // attribute -- and what the last cascade made dropped, the pseudo-elements'
    // arenas with it (D778). The Go half has why.
    /// <summary>Marks every sheet again against `m`'s page box (`RbMark`,
    /// D1227) and cascades again when an answer moved; see the Go host.</summary>
    internal void Media(Nome.Engine e, Nome.Medium m) {
        int moved = 0;
        foreach (var s in Sheets) {
            moved |= Nome.Resolvesheet.RbMark(s.Applies, s.Rules, s.Src, s.Toks, Utf8(s.Media), m.Inline, m.FirstRoom, m.Mode, Cfg.DevicePixelRatio, Cfg.RootFontSize);
        }
        if (moved == 1) { Cascade(e); disp = null; pgen = null; boxBuilt = false; }
    }

    internal void Cascade(Nome.Engine e) {
        CascadeOnce(e);
        // B24 (D1400): a `style()` container query reads the last cascade's
        // computed values (`nome.cqstyle`); the Go half has why.
        for (int round = 0; round < Nome.Cq.CqRounds(); round++) {
            Nome.Port.Cells want = Nome.Port.NewCells();
            foreach (var s in Sheets)
                if (Nome.Cq.CqAny(s.Applies) == 1)
                    Nome.Cq.CqStyleWant(want, s.Rules, s.Src, s.Toks, Cnames, Ctext);
            if (Nome.Port.CellsLen(want) == 0 || Nome.Cqstyle.CsStyleMeasure(cq, want,
                    Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4]) == 0)
                return;
            CascadeOnce(e);
        }
    }

    // The render time's animations and transitions (VT3, VT4), null for a
    // print render; and the blocks the second cascade pass hands in.
    internal AnimRun Anim;
    // One box's declaration block at the animation or transition origin
    // (`cw-animated`): the element, the pseudo-element (-1 none) and the rank.
    sealed record AnimBlock(Nome.StyleSheet S, int El, int Want, int Rank);
    System.Collections.Generic.List<AnimBlock> ablocks = new();

    internal void CascadeOnce(Nome.Engine e) {
        ablocks.Clear();
        CascadePass(e);
        // VT3 (VT-127): A DOCUMENT AT A RENDER TIME cascades again with each
        // animated box's values at the animation origin and each
        // transitioning one's at the transition origin (VT4); the Go half
        // has why.
        if (Anim != null) {
            var blocks = AnimBlocks(e);
            if (blocks.Count > 0) {
                ablocks = blocks;
                CascadePass(e);
            }
        }
    }

    // The `::before`, `::after` and `::marker` cascades the animation doors read.
    Nome.Port.Cells[] PseudoArenas(Nome.Engine e) => new[] {
        PseudoStyleCode(e, Nome.Selectors.PsBefore()), PseudoStyleCode(e, Nome.Selectors.PsAfter()),
        PseudoStyleCode(e, Nome.Selectors.PsMarker())};

    // Can the document's parsed sheets animate or transition (VT-139)? The
    // style attributes are sheets too.
    bool Animates(Nome.Port.Cells kt) {
        if (Nome.Keyframes.KfRules(kt) > 0) return true;
        foreach (Nome.StyleSheet sh in Sheets)
            if (Nome.Transit.TrSheetAny(sh.Rules, sh.Decls) == 1 || Nome.Conds.CdAnyStarting(sh.Applies) == 1) return true;
        foreach (Nome.StyleSheet sh in Inline)
            if (Nome.Transit.TrSheetAny(sh.Rules, sh.Decls) == 1) return true;
        return false;
    }

    // Has any sheet a `@starting-style` rule?
    bool StartingAny() {
        foreach (Nome.StyleSheet sh in Sheets) if (Nome.Conds.CdAnyStarting(sh.Applies) == 1) return true;
        return false;
    }

    // The animation step between the two cascades (VT-127, VT-133); the Go
    // half's `animBlocks` has why.
    System.Collections.Generic.List<AnimBlock> AnimBlocks(Nome.Engine e) {
        var blocks = new System.Collections.Generic.List<AnimBlock>();
        var kt = Nome.Port.NewCells();
        var kf = Nome.Port.NewCells();
        var kd = Nome.Port.NewCells();
        var kb = Nome.Port.NewBytes();
        foreach (Nome.StyleSheet sh in Sheets) {
            LayerArenas(sh.Origin);
            Nome.Keyframes.KfSheet(kt, kf, kd, kb, sh.Rules, sh.Toks, sh.Src, sh.Applies, sh.Owner,
                Ords[sh.Origin], sh.Origin, Cnames, Ctext, Pcseen);
        }
        var r = Anim;
        if (!Animates(kt) && (r.use == null || Nome.Transit.TrCount(r.use.tx) == 0)
                && (r.prev == null || (Nome.Transit.TrCount(r.prev.tx) == 0 && Nome.Animate.AmCount(r.prev.cells) == 0)) && !r.want)
            return blocks;
        Nome.Keyframes.KfFinish(kt, kb);
        var keys = Nome.Port.NewCells();
        Nome.Animate.AmKeys(Nodes, Anim.fixedNodes, keys);
        var ps = PseudoArenas(e);
        var l = r.use;
        if (l == null) {
            if (r.want) {
                r.missing = true;
                return blocks;
            }
            var old = r.prev ?? new AnimRun.Ledger();
            var facts = Nome.Port.NewCells();
            var fb = Nome.Port.NewBytes();
            Nome.Animate.AmFacts(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
                ps[0], ps[1], ps[2], cw[0], keys, facts, fb);
            var f = new AnimRun.Ledger();
            Nome.Animate.AmFold(old.cells, old.b, facts, fb, r.gn, r.gd, f.cells, f.b);
            r.cuts = Nome.Transit.TrCuts(old.cells, old.tx, cw[0], keys, r.gn, r.gd);
            if (!Transitions(e, kt, kf, kd, kb, keys, old, f)) return blocks;
            r.folded = f;
            if (r.facts) return blocks;
            ps = PseudoArenas(e);
            l = f;
        }
        var tv = Nome.Port.NewCells();
        var used = Nome.Port.NewCells();
        var idx = Nome.Port.NewCells();
        var vals = Nome.Port.NewCells();
        var tvb = Nome.Port.NewBytes();
        var outb = Nome.Port.NewBytes();
        Nome.Transit.TrValues(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], l.tx, l.txb, r.tn, r.td, tv, tvb);
        Nome.Animate.AmBlocks(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], kt, kf, kd, kb, l.cells, l.b, r.tn, r.td, tv, tvb, used, outb, idx, vals);
        Nome.Transit.TrBlocks(Cnames, Ctext, tv, tvb, used, outb, idx);
        byte[] all = Nome.Port.BytesBlob(outb);
        int n = Nome.Port.CellsLen(idx) / 5;
        for (int i = 0; i < n; i++) {
            int at = Nome.Port.CellsAt(idx, i * 5 + 2), size = Nome.Port.CellsAt(idx, i * 5 + 3);
            var istyle = new Nome.StyleSheet(new byte[0], Nome.Cascade.OrAuthor(), 0, true);
            var src = Nome.Port.NewBytes();
            var block = new byte[size];
            System.Array.Copy(all, at, block, 0, size);
            istyle.At = Nome.Resolvesheet.RbStyleAttr(block, src, istyle.Rules, istyle.Decls, istyle.Sels,
                istyle.Toks, Cnames, Ctext, Pcseen);
            if (istyle.At < 0) continue;
            istyle.Src = Nome.Port.BytesBlob(src);
            int rank = Nome.Port.CellsAt(idx, i * 5 + 4) == 1 ? Nome.Cascade.CcTransitionRank() : Nome.Cascade.CcAnimationRank();
            blocks.Add(new AnimBlock(istyle, Nome.Port.CellsAt(idx, i * 5), Nome.Port.CellsAt(idx, i * 5 + 1), rank));
        }
        return blocks;
    }

    // Folds the document's transitions into `f` (VT4, `nome.transit`); the
    // Go half's `transitions` has why. False when the run must be retried
    // with a snapshot.
    bool Transitions(Nome.Engine e, Nome.Port.Cells kt, Nome.Port.Cells kf, Nome.Port.Cells kd, Nome.Port.Bytes kb,
                     Nome.Port.Cells keys, AnimRun.Ledger old, AnimRun.Ledger f) {
        var r = Anim;
        var ps = PseudoArenas(e);
        var facts = Nome.Port.NewCells();
        var fb = Nome.Port.NewBytes();
        Nome.Transit.TrFacts(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], cw[0], keys, old.tx, facts, fb);
        if (Nome.Transit.TrFactsCount(facts) == 0) return true;
        var snap = Nome.Port.NewCells();
        var sb = Nome.Port.NewBytes();
        if (r.snap != null) {
            var s = r.snap;
            var skeys = Nome.Port.NewCells();
            Nome.Animate.AmKeys(s.Nodes, s.Anim.fixedNodes, skeys);
            var sp = s.PseudoArenas(e);
            Nome.Transit.TrSnap(s.Style, s.StyleIndex, s.Nodes, s.Cnames, s.Ctext, s.cdt, s.cw[3], s.cw[4],
                sp[0], sp[1], sp[2], s.cw[0], skeys, facts, snap, sb);
        } else if (r.prev != null) {
            r.needSnap = true;
            r.missing = true;
            return false;
        }
        // THE AFTER-CHANGE STYLE has the animations the before-change style
        // had, at the group's time (css-transitions-1 3: the before-change
        // style's animation-* values), not the ones this group starts.
        var tv = Nome.Port.NewCells();
        var used = Nome.Port.NewCells();
        var aidx = Nome.Port.NewCells();
        var avals = Nome.Port.NewCells();
        var tvb = Nome.Port.NewBytes();
        var aout = Nome.Port.NewBytes();
        Nome.Animate.AmBlocks(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], kt, kf, kd, kb, old.cells, old.b, r.gn, r.gd, tv, tvb, used, aout, aidx, avals);
        var after = Nome.Port.NewCells();
        var ab = Nome.Port.NewBytes();
        Nome.Transit.TrAfter(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], facts, avals, aout, after, ab);
        var st = Nome.Port.NewCells();
        var stb = Nome.Port.NewBytes();
        if (Nome.Transit.TrWantsStart(facts, snap) == 1 && StartingAny()) {
            var saved = new System.Collections.Generic.List<Nome.Port.Cells>();
            foreach (Nome.StyleSheet sh in Sheets) {
                var keep = Nome.Port.NewCells();
                var a = Nome.Port.NewCells();
                Nome.Morph.VtCopy(sh.Applies, keep);
                Nome.Conds.CdStarting(sh.Applies, a);
                Nome.Morph.VtCopy(a, sh.Applies);
                saved.Add(keep);
            }
            var held = ablocks;
            ablocks = new();
            CascadePass(e);
            var sp = PseudoArenas(e);
            Nome.Transit.TrStart(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
                sp[0], sp[1], sp[2], facts, snap, st, stb);
            for (int i = 0; i < Sheets.Count; i++) Nome.Morph.VtCopy(saved[i], Sheets[i].Applies);
            CascadePass(e);
            ablocks = held;
            ps = PseudoArenas(e);
        }
        Nome.Transit.TrFold(Style, StyleIndex, Nodes, Cnames, Ctext, cdt, cw[3], cw[4],
            ps[0], ps[1], ps[2], old.tx, old.txb, facts, fb, snap, sb, after, ab, st, stb, r.gn, r.gd, f.tx, f.txb);
        return true;
    }

    void CascadePass(Nome.Engine e) {
        pstyle.Clear();
        Nome.Port.BytesDrop(utb, 0);
        utText = new byte[0];
        Nome.Port.CellsDrop(utRows, 0);
        Nome.Port.CellsDrop(utSeen, 0);
        Nome.Port.CellsDrop(utSizes, 0);
        Nome.Port.CellsDrop(utLens, 0);
        Inline.Clear();
        foreach (var kv in Lys) {
            Nome.Layers.LyOrder(kv.Value, Ords[kv.Key]);
        }
        // THE `style` ATTRIBUTES, each a sheet of its own, built by kin's
        // `rb-style-attr` (HK.6; D577, D608, D564, D175).
        var inlineEl = new System.Collections.Generic.List<int>();
        foreach (int el in Elements()) {
            string v = Attr(el, "style");
            if (v.Length == 0) {
                continue;
            }
            var istyle = new Nome.StyleSheet(new byte[0], Nome.Cascade.OrAuthor(), 0,
                                             true);
            var outb = Nome.Port.NewBytes();
            istyle.At = Nome.Resolvesheet.RbStyleAttr(
                System.Text.Encoding.UTF8.GetBytes(v), outb, istyle.Rules,
                istyle.Decls, istyle.Sels, istyle.Toks, Cnames, Ctext, Pcseen);
            if (istyle.At < 0) {
                continue;
            }
            istyle.Src = Nome.Port.BytesBlob(outb);
            Inline.Add(istyle);
            inlineEl.Add(el);
        }
        // `:defined` READS THIS, and an EMPTY arena would make every custom
        // element answer undefined however it was registered.
        Nome.Port.Cells reg = DefinedRegistry(e);
        // `nome.cascadeloop` (HK.6): each sheet in the cascade's order, then
        // each attribute, then the loop. The Go half has why.
        Nome.Port.Cells[] c = cw;
        // THE NODE MARK (D1679): the lazy render lists each candidate host's
        // flat descendants after every other element.
        int mark = LazyMark >= 0 ? LazyMark : Nome.Dom.NodeCount(Nodes);
        int n = Nome.Cascadeloop.CwBeginAt(c[0], c[1], c[2], c[3], c[4], c[5],
            c[6], c[7], cdt, c[8], c[9], c[10], Nodes, Attrs, Text, Root, mark);
        // EW10 (D1912): a list longer than one batch, a batch at a time; the
        // Go half has why.
        int batch = Nome.Cascadeloop.CwBatchSize(Nome.Port.CascadeBatch());
        if (Nome.Cascadeloop.CwBatched(c[0], cwb[6], batch) == 1) {
            Nome.Port.Cells[] b = cwb;
            Nome.Cascadeloop.CwBatchBegin(b[6], b[0], c[9], Nodes, batch);
            foreach (Nome.StyleSheet sh in Sheets) {
                LayerArenas(sh.Origin);
                Nome.Cascadeloop.CwSheetFacts(c[2], c[3], c[4], c[5], cdt, c[8],
                    b[6], sh.Rules, sh.Decls, sh.Src, sh.Toks, sh.Owner,
                    Ords[sh.Origin], sh.Applies, sh.Tree, sh.Origin, sh.Ctx);
            }
            for (int k = 0; k < Inline.Count; k++) {
                Nome.StyleSheet istyle = Inline[k];
                Nome.Cascadeloop.CwInline(c[0], b[0], c[2], c[3], c[4], c[5], cdt,
                    istyle.Rules, istyle.Decls, istyle.Src, istyle.Toks, istyle.At,
                    inlineEl[k]);
            }
            foreach (var k in ablocks) {
                Nome.StyleSheet a = k.S;
                Nome.Cascadeloop.CwAnimated(c[0], b[0], c[2], c[3], c[4], c[5], cdt,
                    a.Rules, a.Decls, a.Src, a.Toks, a.At, k.El, k.Want, k.Rank);
            }
            int n2 = Nome.Cascadeloop.CwBatchesBegin(c[0], c[5], b[0], b[3], Style);
            int lo = 0;
            while (lo < n2) {
                int hi = Nome.Cascadeloop.CwBatchEnd(c[0], Nodes, b[6], lo);
                for (int w = 0; w < Sheets.Count; w++) {
                    Nome.StyleSheet sh = Sheets[w];
                    Nome.Cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], sh.Rules,
                        sh.Decls, sh.Sels, sh.Src, sh.Toks, sh.Applies, Nodes, Attrs,
                        Text, SlotOf, reg, cq, sh.Tree, sh.Origin, w, lo, hi);
                }
                lo = Nome.Cascadeloop.CwBatch(c[0], c[1], c[2], c[3], c[4], c[5],
                    c[6], Nodes, b[1], b[2], b[0], b[6], b[3], b[4], b[5], Style,
                    lo, hi);
            }
            Nome.Cascadeloop.CwBatchesEnd(c[0], c[1], c[7], c[6], Nodes, b[6],
                b[0], b[1], b[2], b[3], b[4], b[5], Style, StyleIndex);
            cwb[7] = reg;
            return;
        }
        foreach (Nome.StyleSheet sh in Sheets) {
            LayerArenas(sh.Origin);
            Nome.Cascadeloop.CwSheet(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                c[8], c[9], c[10], sh.Rules, sh.Decls, sh.Sels, sh.Src, sh.Toks,
                sh.Owner, Ords[sh.Origin], sh.Applies, Nodes, Attrs, Text,
                SlotOf, reg, cq, sh.Tree, sh.Origin, sh.Ctx, 0, n);
        }
        for (int k = 0; k < Inline.Count; k++) {
            Nome.StyleSheet istyle = Inline[k];
            Nome.Cascadeloop.CwInline(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                istyle.Rules, istyle.Decls, istyle.Src, istyle.Toks, istyle.At,
                inlineEl[k]);
        }
        foreach (var k in ablocks) {
            Nome.StyleSheet a = k.S;
            Nome.Cascadeloop.CwAnimated(c[0], c[1], c[2], c[3], c[4], c[5], cdt,
                a.Rules, a.Decls, a.Src, a.Toks, a.At, k.El, k.Want, k.Rank);
        }
        Nome.Cascadeloop.CwCascade(c[0], c[1], c[2], c[3], c[4], c[5], c[7],
            c[6], Nodes, Style, StyleIndex);
    }

    // The sheet a candidate names, WHICH MAY BE A `style` ATTRIBUTE rather than a
    // stylesheet: the candidates carry an index PAST THE END of the sheet list and
    // this answers from the inline store. One number space, two kinds of thing,
    // and one place that knows. D569.
    private Nome.StyleSheet SheetAt(int which) {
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
            int i = Nome.Custom.CnFind(Cnames, Ctext, nb, 0, nb.Length);
            if (i < 0) {
                return NO_ROW;
            }
            return Nome.Custom.CpKey(i);
        }
        int r = Nome.Propname.PropertyRow(nb, 0, nb.Length);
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
        return Nome.Selectors.PseudoName(System.Text.Encoding.UTF8.GetBytes(name.Trim().ToLowerInvariant()));
    }

    // The cascade's answer for one of an element's pseudo-elements, cascaded ON
    // DEMAND and kept.
    //
    // ON DEMAND, because which pseudo-elements a document has is not a question
    // anything asks until something asks for one: a pass per code per document
    // would be five cascades for the documents that use none.
    private Nome.Port.Cells PseudoStyle(Nome.Engine e, string pseudo) { return PseudoStyleCode(e,PseudoCode(pseudo)); }

    private Nome.Port.Cells PseudoStyleCode(Nome.Engine e,int code) {
        if (code < 0) {
            return null;
        }
        if (pstyle.ContainsKey(code)) {
            return pstyle[code];
        }
        var made = Nome.Port.NewCells();
        if (Nome.Port.CellsLen(cw[0]) > 0) {
            if (Nome.Cascadeloop.CwPseudoDropped(cwb[6], code) == 1) {
                made = PseudoRematch(code);
            } else {
                Nome.Cascadeloop.CwPseudo(cw[0], cw[1], cw[2], cw[3], cw[4], cw[5],
                    cw[7], cw[6], made, code);
            }
        }
        pstyle[code] = made;
        return made;
    }

    // A footnote pseudo-element's whole arena on a document whose batched
    // cascade kept its matches only where a footnote can be (D1913); see the
    // Go host's `pseudoRematch`.
    private Nome.Port.Cells PseudoRematch(int code) {
        var outc = Nome.Port.NewCells();
        Nome.Port.Cells[] c = cw, b = cwb;
        int n = Nome.Cascadeloop.CwElCount(c[0]);
        int lo = 0;
        while (lo < n) {
            int hi = Nome.Cascadeloop.CwBatchEnd(c[0], Nodes, b[6], lo);
            for (int w = 0; w < Sheets.Count; w++) {
                Nome.StyleSheet sh = Sheets[w];
                Nome.Cascadeloop.CwSheetRange(c[0], b[1], c[2], b[6], sh.Rules,
                    sh.Decls, sh.Sels, sh.Src, sh.Toks, sh.Applies, Nodes, Attrs, Text,
                    SlotOf, b[7], cq, sh.Tree, sh.Origin, w, lo, hi);
            }
            lo = Nome.Cascadeloop.CwPseudoBatch(c[0], b[1], b[2], c[2], c[3], c[4],
                c[5], c[6], outc, code, lo, hi);
        }
        return outc;
    }

    // WHAT THE CASCADE DECIDED for a property on one of an element's
    // pseudo-elements: the winning declaration's own text, and "" when nothing
    // declared it.
    //
    // THE CASCADE AND NOT THE VALUE, which is the difference `PseudoValue` carries
    // one sentence of CSS further -- so `p { color: red }` contributes NOTHING
    // here for that `p`'s `::before`. D776.
    public string PseudoWinner(Nome.Engine e, int el, string pseudo,
                               string property) { using var scope = e.Scope();
        Nome.Port.Cells st = PseudoStyle(e, pseudo);
        if (st == null) {
            return "";
        }
        int row = PropRow(property);
        if (row == NO_ROW) {
            return "";
        }
        int r = Nome.Computed.SvFind(st, Nome.Port.NewCells(), el, row, 0, 1);
        if (r < 0) {
            return "";
        }
        var outv = Nome.Port.NewBytes();
        Nome.Substitute.SuDeclText(cdt, cw[3], cw[4],
            Nome.Computed.SvAt(st, r, Nome.Computed.VfSheet()),
            Nome.Computed.SvAt(st, r, Nome.Computed.VfDecl()), outv);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(outv));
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
    public string PseudoValue(Nome.Engine e, int el, string pseudo,
                              string property) {
        return System.Text.Encoding.UTF8.GetString(PseudoValueBytes(e, el, pseudo, property));
    }

    /// `PseudoValue`'s bytes, as kin wrote them (the census reads them so).
    internal byte[] PseudoValueBytes(Nome.Engine e, int el, string pseudo,
                              string property) { using var scope = e.Scope();
        int row = PropRow(property);
        if (row == NO_ROW) {
            return new byte[0];
        }
        // A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE HAS NO VALUE TO ANSWER,
        // which is SPEC's rule for a name that is not a property applied to a
        // name that is not a pseudo-element: the answer for "there is no value"
        // is no text, and a sentinel would be a value. Without it `PseudoCode`
        // maps an unknown name to -1, which already means THE ELEMENT ITSELF,
        // and `::placeholder`'s `content` answered `normal`.
        if (PseudoCode(pseudo) < 0) {
            return new byte[0];
        }
        var outv = Nome.Port.NewBytes();
        Nome.Substitute.SuPseudoValue(Style, StyleIndex, Nodes, Cnames, Ctext,
            cdt, cw[3], cw[4], PseudoStyle(e, pseudo), PseudoCode(pseudo), el,
            row, outv);
        return Nome.Port.BytesBlob(outv);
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
        if (Nome.Usedtext.UtNodeCount(utRows)
                < Nome.Dom.NodeCount(Nodes)) {
            Nome.Substitute.SuFill(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
                cw[3], cw[4], utb, utRows, utSeen, utShare[0], utShare[1],
                utShare[2], utShare[3], profiles, utShare[4]);
            utText = Nome.Port.BytesBlob(utb);
        }
        if (Nome.Unitfaces.UfSettleWanted(utText, utRows, utSizes, Nodes, vp) != 1) {
            return;
        }
        // R1: lengths measured against a pending face are measured again.
        while (true) {
            long before = Nome.Port.FaceWants();
            UfFill();
            if (Nome.Port.FaceWants() == before || !RefillFaces(before)) break;
        }
    }

    private void UfFill() {
        var ufspan = Nome.Port.NewCells();
        byte[] ufdesc = FaceTable(ufspan);
        // D1451: and the rows whose registered lengths carry their writers
        // made one writer's text, which grows the table.
        Nome.Unitfaces.UfViewportSettle(FaceBlobs(), ufdesc, ufspan, utb, utRows,
            Nodes, utSizes, utLens, utShare[1], Cfg.RootFontSize,
            Cfg.ViewportWidth, Cfg.ViewportHeight, vp);
        if (Nome.Port.BytesLen(utb) != utText.Length) utText = Nome.Port.BytesBlob(utb);
    }

    /// <summary>B25: the medium a projection uses -- the root's writing mode
    /// unless the embedder named one (`pj-page-medium`); see the Go host.</summary>
    internal Nome.Medium PageMedium(Nome.Medium m) {
        Nome.Port.Cells used = Nome.Port.NewCells();
        Nome.Projloop.PjPageMedium(WmTable(), Nodes, m.Inline, m.FirstRoom,
            m.NextRoom, m.Mode, m.Dir, used);
        return new Nome.Medium(Nome.Port.CellsAt(used, 0), Nome.Port.CellsAt(used, 1),
            Nome.Port.CellsAt(used, 2), Nome.Port.CellsAt(used, 3), Nome.Port.CellsAt(used, 4));
    }

    /// <summary>Kin's viewport guess for a projection onto `m` (D1225,
    /// D1226).</summary>
    internal void ViewportGuess(Nome.Medium m) {
        Nome.Projloop.PjViewportGuess(cw[8], cdt, cw[3], cw[4], m.Inline,
            m.FirstRoom, m.NextRoom, m.Mode, m.Dir, Cfg.RootFontSize, vp);
    }

    /// `Value` for a property already looked up: `su-text` (D1106).
    private string ValueRow(int el, int row) {
        return System.Text.Encoding.UTF8.GetString(ValueRowBytes(el, row));
    }

    /// `ValueRow`'s bytes, as kin wrote them (the census reads them so).
    private byte[] ValueRowBytes(int el, int row) {
        var outv = Nome.Port.NewBytes();
        if (Nome.Substitute.SuValueMarked(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
                cw[3], cw[4], el, row, outv) == 0) {
            return Nome.Port.BytesBlob(outv);
        }
        // D1451: a registered length made absolute at its writer, against the
        // used lengths; the text before the suffix should that fail.
        byte[] marked = Nome.Port.BytesBlob(outv);
        int plain = System.Array.IndexOf(marked, (byte) 255);
        if (plain < 0) plain = marked.Length;
        Used();
        var ufspan = Nome.Port.NewCells();
        byte[] ufdesc = FaceTable(ufspan);
        var res = Nome.Port.NewBytes();
        if (Nome.Unitfaces.UfValueText(FaceBlobs(), ufdesc, ufspan, utText, utRows,
                Nodes, utSizes, utLens, vp, Cfg.RootFontSize, Cfg.ViewportWidth,
                Cfg.ViewportHeight, el, marked, res) == 1) {
            return Nome.Port.BytesBlob(res);
        }
        return marked[..plain];
    }

        // Whether the parser put the document in quirks mode. KEPT FROM THE PARSER
    // STATE and not re-derived: `nome.tree` decides it while parsing and writes
    // it into `st-doc-quirks`, and a host that handed `build` a fresh state arena
    // and dropped it would have nothing to ask.
    public bool Quirks() {
        return quirks;
    }

    // --- THE TWO ARENAS THE BOX TREE TAKES (P7.2 slice 7) -------------------

    private Nome.Port.Cells disp;
    /// <summary>The box tree, made on demand and kept.</summary>
    ///
    /// IT IS A `Document`'s AND NOT A `Projection`'s, which SPEC 2.2.1 decides:
    /// the box tree is built from the Document and the computed display values,
    /// neither of which a page number can move -- and SPEC 8 says a `Document`
    /// answers nothing that needs a medium.
    private Nome.Port.Cells boxes;
    private Nome.Port.Cells boxKids;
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
    private Nome.Port.Cells pgen;
    // The nodes an image `content` item made (`gn-generate`'s), so `display`
    // can say they are replaced.
    private readonly Nome.Port.Cells pimg = Nome.Port.NewCells(), gcx = Nome.Port.NewCells();

    // The `pgen` arena the box tree takes: what the cascade decided is in each
    // element's `::before`, `::after` and `::marker` and its own `content`, and
    // the nodes that content is in -- `gn-generate` (HK.5). ON DEMAND AND KEPT.
    internal Nome.Port.Cells Generated(Nome.Engine e) { using var scope = e.Scope();
        if (pgen != null) {
            return pgen;
        }
        Used();
        var outp = Nome.Port.NewCells();
        // THE LAZY RENDER'S HOST BLOCKS (BG2c, D1683): with the node mark,
        // every candidate host's generated content after the outer elements'.
        int mark = LazyMark >= 0 ? LazyMark : Nome.Dom.NodeCount(Nodes);
        Nome.Generated.GnGenerateAt(Style, StyleIndex, Nodes, Cnames, Ctext, cdt,
            cw[3], cw[4], cw[0], cw[1], cw[2], cw[5], cw[7], cw[6], utText, utRows,
            Attrs, CssImageTable(), Text, outp, pimg, gcx, cw[8] ?? Nome.Port.NewCells(),
            mark, 0, HostSums);
        blockOrdered = false;
        var keys = Nome.Port.NewCells();
        for (int i=0,n=Nome.Generated.GnImageKeys(Nodes,Text,pimg,keys); i<n; i++) {
            int a=i*Nome.Generated.GnImageKeyStride(), node=Nome.Port.CellsAt(keys,a);
            string k=Key(Nome.Port.CellsAt(keys,a+1),Nome.Port.CellsAt(keys,a+2),Nome.Port.CellsAt(keys,a+3),Nome.Port.CellsAt(keys,a+4));
            images[node]=cssImages[k]; imgDensity[node]=cssDensity.ContainsKey(k)?cssDensity[k]:0;
        }
        pgen = outp;
        return outp;
    }

    /// <summary>`nome.display`'s arena: `LoDisplay` (HK.2), over the resolve
    /// phase's `res` table (SPEC 5.6) and the content pass's image
    /// nodes.</summary>
    internal Nome.Port.Cells Display(Nome.Engine e) { using var scope = e.Scope();
        if (disp != null) {
            return disp;
        }
        Generated(e);
        Used();
        Nome.Port.Cells res = Nome.Port.NewCells();
        for (int el = 0; el < Nome.Dom.NodeCount(Nodes); el++) {
            int v = images.ContainsKey(el) ? 1 : 0;
            if (objects.TryGetValue(el, out bool got)) {
                v += got ? 2 : 4;
            }
            Nome.Port.CellsPush(res, v);
        }
        var outp = Nome.Port.NewCells();
        Nome.Layoutfill.LoDisplay(Nodes, Attrs, Text, utText, utRows, res, resolved ? 1 : 0,
            Root, pimg, Nome.Port.NewCells(), Nome.Port.NewCells(), outp);
        disp = outp;
        return disp;
    }

        // --- STAGE 0 (P7.2 slice 6) ---------------------------------------------

    // THE RUN THIS DOCUMENT IS BEING EXPANDED BY, or null outside one -- which
    // `ctx.expand` needs, because forcing an element means pushing it onto the SAME
    // path the fixpoint is walking.
    internal Nome.Engine.Run Run;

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
    private Nome.Resources expandRes;

    // WHAT THE DOCUMENT ARRIVED WITH, taken once and then replaced. Everything the
    // staleness rule does depends on this being the comment the DOCUMENT carried
    // and not the one the engine just prepended -- and re-reading later would
    // answer with the engine's own registry, which is the bug this exists to have
    // fixed.
    private Nome.Port.Cells was;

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
                     .Append(TextAt(Nome.Annot.CommentAt(Nodes, c),
                                    Nome.Annot.CommentLen(Nodes, c)))
                     .Append("-->");
            }
            throw new System.InvalidOperationException("registry-comments: this document carries "
                + own.Count + " registry comments and a document may carry"
                + " one: " + found + ". Two of them is two engines disagreeing"
                + " about what the document was expanded under, and nome"
                + " refuses rather than taking whichever was written first.");
        }
        was = Nome.Port.NewCells();
        if (own.Count == 0) {
            return;
        }
        int rc = own[0];
        int at = Nome.Annot.CommentAt(Nodes, rc);
        int span = Nome.Annot.CommentLen(Nodes, rc);
        Nome.Annot.ReadRegistry(was, Nome.Port.NewCells(), Text,
            Nome.Annot.PayloadAt(Text, at, span),
            Nome.Annot.PayloadLen(span));
        if (prepended) {
            Nome.Dom.Detach(Nodes, rc);
        }
    }

    // Every `nome:registry` comment UNDER THE ROOT, in document order -- which is
    // where the engine prepends one and where a document carries its own.
    private System.Collections.Generic.List<int> RegistryComments() {
        var outp = new System.Collections.Generic.List<int>();
        for (int c = Nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = Nome.Dom.NodeAt(Nodes, c, Nome.Dom.NfNext())) {
            if (Nome.Annot.RegistryComment(Nodes, Text, c) == 1) {
                outp.Add(c);
            }
        }
        return outp;
    }

    // PACKAGE-VISIBLE BECAUSE THE FIXPOINT IS THE ENGINE'S. `xd-next` is given what
    // the document RECORDS as well as what the engine registers.
    internal Nome.Port.Cells RecordedRegistry() {
        if (was == null) {
            was = Nome.Port.NewCells();
        }
        return was;
    }

    // Whether a node is still in the tree -- which an expansion may change, because
    // replacing a subtree orphans everything under it.
    internal bool IsLive(int n) {
        return Nome.Expand.Live(Nodes, n, Root) == 1;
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
        int n = Nome.Annot.ExpandedAt(Nodes, Text, el);
        if (n < 0) {
            return none;
        }
        int at = Nome.Annot.CommentAt(Nodes, n);
        int span = Nome.Annot.CommentLen(Nodes, n);
        if (Nome.Annot.HasPayload(span) != 1) {
            return none;
        }
        var outc = Nome.Port.NewCells();
        if (Nome.Annot.ReadPayload(outc, Text,
                Nome.Annot.PayloadAt(Text, at, span),
                Nome.Annot.PayloadLen(span)) != 1) {
            return none;
        }
        var sb = new System.Text.StringBuilder();
        for (int i = 0; i < Nome.Port.CellsLen(outc); i++) {
            sb.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(outc, i)));
        }
        return new string[] { sb.ToString(), "1" };
    }

    // Where `ctx.resource` fetches: the config's resolvers over the document's
    // base, made once.
    internal Nome.Resources ExpandResources() {
        if (expandRes != null) {
            return expandRes;
        }
        var res = new Nome.Resources(BaseURL());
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
        return Nome.Annot.CountRegistry(Nodes, Text, Root);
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
    private Nome.Port.Cells DefinedRegistry(Nome.Engine e) {
        Nome.Port.Cells reg = e.RegistryFor(this);
        Nome.Registry.RegUnion(reg, Text, RecordedRegistry());
        return reg;
    }

        // --- THE BUNDLE (P7.2 slice 5) ------------------------------------------
    //
    // SPEC §9.1: a serialized `Document` carries PARSED RESOURCES and not just
    // markup, which is what makes the cross-target identity gate a comparison of
    // bytes rather than four resolvers agreeing.

    // The document as bundle text.
    internal string Marshal() {
        // A bundle is self-contained (SPEC 9.1): pending faces travel filled.
        FillFaces();
        var sb = new System.Text.StringBuilder();
        // THE ROWS ARE BUILT BEFORE THE HEADER, because the header states how many
        // sections follow and the images are not countable until they have been
        // deduplicated.
        var imgs = new System.Collections.Generic.List<Nome.Image>();
        Nome.Port.Cells imgAt = ImageRows(imgs);
        int sections = 4 + 5 * (Sheets.Count + Inline.Count)
                       + 2 * faces.Count + 2 * imgs.Count + 1;
        Nome.Bundle.BnBegin(sb, sections);
        Nome.Bundle.BnSection(sb, Nome.Bundle.ScNodes(), Nodes);
        Nome.Bundle.BnSection(sb, Nome.Bundle.ScAttrs(), Attrs);
        Nome.Bundle.BnSection(sb, Nome.Bundle.ScText(), Text);
        Nome.Bundle.BnSection(sb, Nome.Bundle.ScStyle(), Style);
        // EACH SHEET'S SECTIONS TOGETHER AND IN THIS ORDER, because they are told
        // apart by order and nothing else -- and THE INLINE SHEETS AFTER THEM, in
        // the order `SheetAt` reads them, so that a style row's `vf-sheet` indexes
        // the bundle the way it indexes the engine. An attribute is not a
        // stylesheet, but the bundle is not the API: it is a self-contained value,
        // and a `which` that indexes nothing is a bundle a reader cannot resolve.
        // D576.
        var all = new System.Collections.Generic.List<Nome.StyleSheet>();
        all.AddRange(Sheets);
        all.AddRange(Inline);
        foreach (Nome.StyleSheet sh in all) {
            var src = Nome.Port.NewCells();
            for (int i = 0; i < sh.Src.Length; i++) {
                Nome.Port.CellsPush(src, sh.Src[i] & 0xff);
            }
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScSource(), src);
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScToks(), sh.Toks);
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScRules(), sh.Rules);
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScDecls(), sh.Decls);
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScSels(), sh.Sels);
        }
        // AND EACH FACE'S TWO, together and in order for the same reason. What the
        // RULE said travels beside the bytes because neither half is in the other:
        // a font names itself in `name` and a page may declare it under any family
        // it likes.
        foreach (Nome.Face f in faces) {
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScFace(), FaceHead(f));
            var fb = Nome.Port.NewCells();
            for (int i = 0; i < f.Sfnt.Length; i++) {
                Nome.Port.CellsPush(fb, f.Sfnt[i] & 0xff);
            }
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScFont(), fb);
        }
        // THE IMAGES ONCE EACH AND THE PLACES POINTING AT THEM, because SPEC §5.3
        // rule 7 makes two elements at one URL ONE image -- a bundle that inlined
        // an image per place would quietly undo the rule the resolve phase exists
        // to keep.
        foreach (Nome.Image im in imgs) {
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScImage(), ImageHead(im));
            var ib = Nome.Port.NewCells();
            for (int i = 0; i < im.Bytes.Length; i++) {
                Nome.Port.CellsPush(ib, im.Bytes[i] & 0xff);
            }
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScImagebytes(), ib);
        }
        Nome.Bundle.BnSection(sb, Nome.Bundle.ScImageat(), imgAt);
        return sb.ToString();
    }

    // Every distinct image the resolve phase reached, and the places that name
    // them as rows of six cells: which kind of place, the element, the property
    // and index for a value, the image, the density.
    //
    // DISTINCT BY IDENTITY AND NOT BY URL, because identity is what rule 7
    // actually made equal -- two places share an image or they do not, and the URL
    // that produced it is not kept on the image to be compared.
    private Nome.Port.Cells ImageRows(
            System.Collections.Generic.List<Nome.Image> imgs) {
        var idx = new System.Collections.Generic.Dictionary<Nome.Image, int>(
            System.Collections.Generic.ReferenceEqualityComparer.Instance
                as System.Collections.Generic.IEqualityComparer<Nome.Image>);
        var at = Nome.Port.NewCells();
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
            Nome.Image im = images[el];
            int ix = -1;
            if (im != null) {
                if (!idx.ContainsKey(im)) {
                    idx[im] = imgs.Count;
                    imgs.Add(im);
                }
                ix = idx[im];
            }
            Nome.Port.CellsPush(at, 0);
            Nome.Port.CellsPush(at, el);
            Nome.Port.CellsPush(at, 0);
            Nome.Port.CellsPush(at, 0);
            Nome.Port.CellsPush(at, ix);
            Nome.Port.CellsPush(at,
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
                Nome.Image>(ckey, cssImages[ckey]);
            string[] k = en.Key.Split(':');
            Nome.Image im = en.Value;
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
            Nome.Port.CellsPush(at, pseudo == 0 ? 1 : 2 + pseudo);
            Nome.Port.CellsPush(at, int.Parse(k[0], System.Globalization.CultureInfo.InvariantCulture));
            Nome.Port.CellsPush(at, int.Parse(k[1], System.Globalization.CultureInfo.InvariantCulture));
            Nome.Port.CellsPush(at, int.Parse(k[2], System.Globalization.CultureInfo.InvariantCulture));
            Nome.Port.CellsPush(at, ix);
            Nome.Port.CellsPush(at,
                cssDensity.ContainsKey(en.Key) ? cssDensity[en.Key] : 0);
        }
        return at;
    }

    // A face's family and container as one arena: each string a length and then
    // its bytes, so the section describes itself.
    private static Nome.Port.Cells FaceHead(Nome.Face f) {
        var c = Nome.Port.NewCells();
        foreach (string str in new[] { f.Family, f.Kind }) {
            byte[] b = System.Text.Encoding.UTF8.GetBytes(str);
            Nome.Port.CellsPush(c, b.Length);
            for (int i = 0; i < b.Length; i++) {
                Nome.Port.CellsPush(c, b[i] & 0xff);
            }
        }
        Nome.Port.CellsPush(c, f.UnitsPerEm);
        // AND ITS DESCRIPTORS AFTER (D898), last so an older bundle still reads.
        byte[] db = System.Text.Encoding.UTF8.GetBytes(f.Descr);
        Nome.Port.CellsPush(c, db.Length);
        for (int j = 0; j < db.Length; j++) {
            Nome.Port.CellsPush(c, db[j] & 0xff);
        }
        return c;
    }

    private static Nome.Face FaceFromHead(Nome.Port.Cells c) {
        var outs = new string[2];
        int at = 0;
        for (int k = 0; k < 2; k++) {
            if (at >= Nome.Port.CellsLen(c)) {
                return null;
            }
            int n = Nome.Port.CellsAt(c, at);
            at++;
            if (n < 0 || at + n > Nome.Port.CellsLen(c)) {
                return null;
            }
            var b = new byte[n];
            for (int i = 0; i < n; i++) {
                b[i] = (byte) Nome.Port.CellsAt(c, at + i);
            }
            at += n;
            outs[k] = System.Text.Encoding.UTF8.GetString(b);
        }
        if (at >= Nome.Port.CellsLen(c)) {
            return null;
        }
        var f = new Nome.Face();
        f.Family = outs[0];
        f.Kind = outs[1];
        f.UnitsPerEm = Nome.Port.CellsAt(c, at);
        f.Descr = outs[0];
        at++;
        if (at < Nome.Port.CellsLen(c)) {
            int dn = Nome.Port.CellsAt(c, at);
            at++;
            if (dn < 0 || at + dn > Nome.Port.CellsLen(c)) {
                return null;
            }
            var db = new byte[dn];
            for (int j = 0; j < dn; j++) {
                db[j] = (byte) Nome.Port.CellsAt(c, at + j);
            }
            f.Descr = System.Text.Encoding.UTF8.GetString(db);
        }
        return f;
    }

    private static Nome.Port.Cells ImageHead(Nome.Image im) {
        var c=Nome.Port.NewCells(); Nome.Resolveplan.RpImageHead(im.Info,Utf8(im.Kind),c); return c;
    }
    private static Nome.Image ImageFromHead(Nome.Port.Cells c) {
        var info=Nome.Port.NewCells(); var kind=Nome.Port.NewBytes();
        if (Nome.Resolveplan.RpImageUnhead(c,info,kind)==0) return null;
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
    internal static Document Unmarshal(string text) {
        var inb = Nome.Port.NewCells();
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
            Nome.Port.CellsPush(inb, v);
        }
        if (Nome.Bundle.BnOk(inb) != 1) {
            return null;
        }
        var d = new Document(Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), 0, false,
            Nome.Engine.NewConfig());
        Nome.Bundle.BnLoad(d.Nodes, inb, Nome.Bundle.ScNodes(), 0);
        Nome.Bundle.BnLoad(d.Attrs, inb, Nome.Bundle.ScAttrs(), 0);
        Nome.Bundle.BnLoad(d.Text, inb, Nome.Bundle.ScText(), 0);
        Nome.Bundle.BnLoad(d.Style, inb, Nome.Bundle.ScStyle(), 0);
        // AND THE INDEX IS RE-DERIVED AND NOT CARRIED, which is SPEC §5's line:
        // it is a chain OVER the style arena rather than a fact about the
        // document. A mutation that drops it survives, and the reason is a GAP IN
        // THE GATE and not an equivalence -- nothing in `bb identity` asks a
        // COMPUTED VALUE after a round trip, so a document whose index is missing
        // serializes identically and answers `Value` wrongly. Parked in the
        // roadmap with the three refusals below.
        Nome.Computed.SvIndex(d.Style, d.StyleIndex);
        for (int n = 0; n < Nome.Bundle.BnCount(inb, Nome.Bundle.ScSource());
             n++) {
            var src = Nome.Port.NewCells();
            Nome.Bundle.BnLoad(src, inb, Nome.Bundle.ScSource(), n);
            var bytes = new byte[Nome.Port.CellsLen(src)];
            for (int i = 0; i < bytes.Length; i++) {
                bytes[i] = (byte) Nome.Port.CellsAt(src, i);
            }
            var sh = new Nome.StyleSheet(bytes, 0, 0, false);
            Nome.Bundle.BnLoad(sh.Toks, inb, Nome.Bundle.ScToks(), n);
            Nome.Bundle.BnLoad(sh.Rules, inb, Nome.Bundle.ScRules(), n);
            Nome.Bundle.BnLoad(sh.Decls, inb, Nome.Bundle.ScDecls(), n);
            Nome.Bundle.BnLoad(sh.Sels, inb, Nome.Bundle.ScSels(), n);
            d.Sheets.Add(sh);
        }
        // AND EVERY DECLARATION'S TEXT, which `nome.substitute` reads for a
        // computed value: a bundle is not cascaded again (D1106).
        Nome.Cascadeloop.CwTextsBegin(d.cdt, d.cw[3], d.cw[4]);
        foreach (Nome.StyleSheet sh in d.Sheets) {
            Nome.Cascadeloop.CwSheetTexts(d.cdt, d.cw[3], d.cw[4], sh.Decls,
                sh.Src, sh.Toks);
        }
        // THE FACES ARE RESTORED RATHER THAN RE-DERIVED, which is SPEC §5's line
        // read the other way: re-deriving one would mean FETCHING its `src` again,
        // and the whole point of carrying the bytes is that the machine reading the
        // bundle may not be able to.
        for (int n = 0; n < Nome.Bundle.BnCount(inb, Nome.Bundle.ScFace()); n++) {
            var head = Nome.Port.NewCells();
            Nome.Bundle.BnLoad(head, inb, Nome.Bundle.ScFace(), n);
            Nome.Face f = FaceFromHead(head);
            if (f == null) {
                return null;
            }
            var fb = Nome.Port.NewCells();
            Nome.Bundle.BnLoad(fb, inb, Nome.Bundle.ScFont(), n);
            f.Sfnt = new byte[Nome.Port.CellsLen(fb)];
            for (int i = 0; i < f.Sfnt.Length; i++) {
                f.Sfnt[i] = (byte) Nome.Port.CellsAt(fb, i);
            }
            d.faces.Add(f);
        }
        // AND THE IMAGES, SHARING RESTORED: every place that pointed at one image
        // before the round trip points at ONE image after it, which is SPEC §5.3
        // rule 7 surviving the bundle rather than being re-derived by a second
        // fetch a self-contained document cannot make.
        var imgs = new System.Collections.Generic.List<Nome.Image>();
        for (int n = 0; n < Nome.Bundle.BnCount(inb, Nome.Bundle.ScImage()); n++) {
            var head = Nome.Port.NewCells();
            Nome.Bundle.BnLoad(head, inb, Nome.Bundle.ScImage(), n);
            Nome.Image im = ImageFromHead(head);
            if (im == null) {
                return null;
            }
            var ib = Nome.Port.NewCells();
            Nome.Bundle.BnLoad(ib, inb, Nome.Bundle.ScImagebytes(), n);
            im.Bytes = new byte[Nome.Port.CellsLen(ib)];
            for (int i = 0; i < im.Bytes.Length; i++) {
                im.Bytes[i] = (byte) Nome.Port.CellsAt(ib, i);
            }
            imgs.Add(im);
        }
        var at2 = Nome.Port.NewCells();
        Nome.Bundle.BnLoad(at2, inb, Nome.Bundle.ScImageat(), 0);
        if (Nome.Port.CellsLen(at2) % 6 != 0) {
            return null;
        }
        for (int i = 0; i < Nome.Port.CellsLen(at2); i += 6) {
            int which = Nome.Port.CellsAt(at2, i);
            int el = Nome.Port.CellsAt(at2, i + 1);
            int prop = Nome.Port.CellsAt(at2, i + 2);
            int n = Nome.Port.CellsAt(at2, i + 3);
            int ix = Nome.Port.CellsAt(at2, i + 4);
            int dens = Nome.Port.CellsAt(at2, i + 5);
            Nome.Image im = null;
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
        int a = Nome.Annot.ExpandedAt(Nodes, Text, el);
        if (a < 0) {
            return 0;
        }
        if (Nome.Annot.HasPayload(Nome.Annot.CommentLen(Nodes, a)) == 0) {
            return 1;
        }
        return 2;
    }

    /// The payload the element's `nome:expanded` annotation carries, or "" for an
    /// element with no annotation OR one whose annotation has no payload.
    /// `Expanded` tells those apart.
    public string ExpandedState(int el) {
        int a = Nome.Annot.ExpandedAt(Nodes, Text, el);
        if (a < 0) {
            return "";
        }
        int at = Nome.Annot.CommentAt(Nodes, a);
        int span = Nome.Annot.CommentLen(Nodes, a);
        return TextAt(Nome.Annot.PayloadAt(Text, at, span),
                      Nome.Annot.PayloadLen(span));
    }

    /// <summary>The lazy-expansion diagnostic (BG2a, D1642; SPEC 2.0.4): a
    /// line per shadow host this engine expanded, in the order it expanded
    /// them -- its tag name, its node number and `lazy`, or `eager` and the
    /// first reason it could not be laid out as it is reached
    /// (`replaces-children`, `queried`, `not-block-level`,
    /// `not-block-container`, `out-of-flow`, `parent-not-in-order`,
    /// `intrinsic-ancestor`, `undeclared-resources`). "" when none. Asked
    /// after `Resolve`; every render is still eager.</summary>
    public string LazyEligibility(Nome.Engine e) => NomeException.Guard(() => { using var scope = e.Scope();
        if (Nome.Port.CellsLen(Xr) == 0) {
            return "";
        }
        var dispArena = Display(e);
        Used();
        var msg = Nome.Port.NewBytes();
        Nome.Lazy.LzReport(msg, Xr, Nodes, Attrs, Text, utText, utRows, dispArena);
        return System.Text.Encoding.UTF8.GetString(Nome.Port.BytesBlob(msg));
    });

    /// <summary>A `ctx.expand`/`ctx.state` from `requester` naming `target`
    /// (BG2a, D1642): every host whose shadow tree holds the target and not
    /// the requester was reached into.</summary>
    internal void NoteReach(int requester, int target) {
        Nome.Lazy.LzReach(Xr, Nodes, requester, target);
    }

    public string RegistryComment() {
        int rc = Nome.Annot.FirstRegistry(Nodes, Text, Root);
        if (rc < 0) {
            return "";
        }
        return TextAt(Nome.Annot.CommentAt(Nodes, rc),
                      Nome.Annot.CommentLen(Nodes, rc));
    }
    // ------------------------------------------------- EW4/EW5's window documents
    //
    // BG2b-4b EW4 and EW5 (D1890, D1897; D1970 here): see the Go host's
    // eagerwin.go. Kin's `nome.ewslice` decides which nodes a window keeps and
    // copies the node records, the per-node tables and the style rows by
    // class; kin's `nome.eagerwin` is the census. What is here is what kin
    // cannot hold: the Document value a window is (the resident's arenas
    // shared, the per-node ones its own), the image and object tables keyed by
    // element, and the feature bits read from the computed values.

    // The builder takes the document: no lazy host's marks, no measured
    // container-query table, no box tree yet.
    internal bool EwCuttable() {
        return !(Nome.Port.CellsLen(LazyMarks) > 0 || Nome.Port.CellsLen(cq) > 0 || boxBuilt || pgen == null);
    }

    // EW6's finding (D1905): a document with a picture is not windowed (see
    // the Go host's `ewPictures`).
    internal bool EwPictures() {
        return images.Count > 0 || cssImages.Count > 0;
    }

    // The resident's nodes grouped by owner (`ews-owners`, `ews-index`) over
    // the census's units.
    internal Nome.Port.Cells EwGroups(Nome.Port.Cells ids, Nome.Port.Cells units) {
        Nome.Port.Cells own = Nome.Port.NewCells(), idx = Nome.Port.NewCells();
        Nome.Ewslice.EwsOwners(Nodes, pgen, ids, units, own);
        Nome.Ewslice.EwsIndex(own, Nome.Port.CellsLen(units) / Nome.Eagerwin.EwUnitStride(), idx);
        return idx;
    }

    // The window document over units [a, b) and, in `kept`, the resident
    // node each of its nodes is (see the Go host's `ewWindow`).
    internal Document EwWindow(Nome.Port.Cells idx, int a, int b, Nome.Port.Cells kept) {
        Nome.Ewslice.EwsKept(idx, a, b, kept, Nome.Port.NewCells());
        var wn = Nome.Port.NewCells();
        Nome.Ewslice.EwsNodes(Nodes, kept, wn);
        var ws = Nome.Port.NewCells();
        if (Nome.Port.CellsLen(SlotOf) > 0) Nome.Ewslice.EwsPerNode(SlotOf, kept, 1, 1, ws);
        var w = new Document(wn, Attrs, Text, ws, Nome.Ewslice.EwsNew(kept, Root), quirks, Cfg);
        Nome.Ewslice.EwsStyle(Style, kept, w.Style);
        Nome.Computed.SvIndex(w.Style, w.StyleIndex);
        // The element cascade's working arenas are by element; a window has
        // no cascade to run, so they are empty. The declaration rows, texts
        // and property order (2-5) and the `@page` rules (8) are the
        // document's.
        foreach (int i in new[] {2, 3, 4, 5, 8}) w.cw[i] = cw[i];
        Nome.Ewslice.EwsPerNode(WmTable(), kept, 2, 0, w.cw[6]);
        w.cwb = cwb;
        w.pgen = Nome.Port.NewCells();
        Nome.Ewslice.EwsPgen(pgen, kept, w.pgen);
        Nome.Ewslice.EwsPimg(pimg, kept, w.pimg);
        Nome.Ewslice.EwsGcx(gcx, kept, w.gcx);
        Nome.Port.CellsAppend(w.vp, vp, 0, Nome.Port.CellsLen(vp));
        foreach (var en in images) { int to = Nome.Ewslice.EwsNew(kept, en.Key); if (to >= 0) w.images[to] = en.Value; }
        foreach (var en in imgDensity) { int to = Nome.Ewslice.EwsNew(kept, en.Key); if (to >= 0) w.imgDensity[to] = en.Value; }
        foreach (var en in objects) { int to = Nome.Ewslice.EwsNew(kept, en.Key); if (to >= 0) w.objects[to] = en.Value; }
        foreach (var en in cssImages) {
            int colon = en.Key.IndexOf(':');
            int to = Nome.Ewslice.EwsNew(kept, int.Parse(en.Key.Substring(0, colon)));
            if (to >= 0) w.cssImages[to + en.Key.Substring(colon)] = en.Value;
        }
        foreach (var en in cssDensity) {
            int colon = en.Key.IndexOf(':');
            int to = Nome.Ewslice.EwsNew(kept, int.Parse(en.Key.Substring(0, colon)));
            if (to >= 0) w.cssDensity[to + en.Key.Substring(colon)] = en.Value;
        }
        w.Sheets = Sheets;
        w.Inline = Inline;
        w.cdt = cdt;
        w.Cnames = Cnames;
        w.Ctext = Ctext;
        w.Pcseen = Pcseen;
        w.Lys = Lys;
        w.LyText = LyText;
        w.Ords = Ords;
        w.imgByURL = imgByURL;
        w.faces = faces;
        w.faceByURL = faceByURL;
        w.profiles = profiles;
        w.was = was;
        w.expandRes = expandRes;
        w.derived.AddRange(derived);
        w.LimitCounters = LimitCounters;
        w.resBytes = resBytes;
        w.resolved = resolved;
        w.RenderOwned = true;
        return w;
    }

    private static readonly string[] EwProps = {"position", "transform", "float", "float-reference",
        "content", "container-type", "page", "break-before", "break-after", "column-count", "column-width",
        "max-lines", "continue", "margin-top", "overflow-x", "overflow-y", "float-defer"};

    private static byte[] EwPlain(byte[] b) {
        if (System.Array.IndexOf(b, (byte) '\\') < 0) return b;
        var outv = Nome.Port.NewBytes();
        Nome.Eagerwin.EwUnescape(b, outv);
        return Nome.Port.BytesBlob(outv);
    }

    private static byte[] EwJoin(params byte[][] parts) {
        var outv = new System.IO.MemoryStream();
        for (int i = 0; i < parts.Length; i++) {
            if (i > 0) outv.WriteByte((byte) ' ');
            outv.Write(parts[i], 0, parts[i].Length);
        }
        return outv.ToArray();
    }

    // Whether any author or user sheet, or a style attribute, could name a
    // forward reference (`ew-sheet-forward`; see the Go host's
    // `ewForwardText`).
    private bool EwForwardText() {
        foreach (var sh in Sheets) if (sh != null && sh.Src != null && Nome.Eagerwin.EwSheetForward(sh.Src) == 1) return true;
        foreach (var css in Cfg.SheetSrc) if (Nome.Eagerwin.EwSheetForward(css) == 1) return true;
        foreach (int el in Elements()) {
            string v = Attr(el, "style");
            if (v.Length > 0 && Nome.Eagerwin.EwSheetForward(Utf8(v)) == 1) return true;
        }
        return false;
    }

    // The census's `eb-*` bits a DOM node (0 for a non-element), read from
    // the computed values (see the Go host's `EwFeatures`).
    internal Nome.Port.Cells EwFeatures(Nome.Engine e) {
        var feats = Nome.Port.NewCells();
        int n = Nome.Port.CellsLen(Nodes) / Nome.Dom.NodeStride();
        for (int i = 0; i < n; i++) Nome.Port.CellsPush(feats, 0);
        bool forward = EwForwardText();
        var rows = new System.Collections.Generic.Dictionary<string, int>();
        foreach (var p in EwProps) rows[p] = PropRow(p);
        rows["bookmark-label"] = PropRow("bookmark-label");
        int de = DocumentElement();
        foreach (int el in Elements()) {
            if (el < n) Nome.Port.CellsSet(feats, el, EwBits(e, el, el == de ? 1 : 0, forward, rows));
        }
        return feats;
    }

    private int EwBits(Nome.Engine e, int el, int root, bool forward, System.Collections.Generic.Dictionary<string, int> rows) {
        int b = 0;
        foreach (var p in EwProps) {
            if (p == "content" || (p == "margin-top" && root == 0)) continue;
            int r = rows[p];
            if (r != NO_ROW) {
                byte[] v = ValueRowBytes(el, r);
                b |= Nome.Eagerwin.EwValueBits(r, v, 0, v.Length, root);
            }
        }
        // EW7 (D1899, D1900): `string-set` and bookmarks cross a cut; a
        // running element still is a reason (see the Go host's `ewBits`).
        if (forward) {
            int cr = rows["content"];
            byte[] content = EwPlain(EwJoin(cr == NO_ROW ? new byte[0] : ValueRowBytes(el, cr),
                PseudoValueBytes(e, el, "before", "content"), PseudoValueBytes(e, el, "after", "content"),
                PseudoValueBytes(e, el, "marker", "content")));
            b |= Nome.Eagerwin.EwValueBits(cr, content, 0, content.Length, root);
            // D1948: a footnote's call or marker naming a page reference.
            if ((b & Nome.Eagerwin.EbFootnote()) != 0) {
                byte[] note = EwPlain(EwJoin(PseudoValueBytes(e, el, "footnote-call", "content"),
                    PseudoValueBytes(e, el, "footnote-marker", "content")));
                b |= Nome.Eagerwin.EwNoteContentBits(note, 0, note.Length);
            }
            // EW8 (D1946): and the element's bookmark label.
            int lr = rows["bookmark-label"];
            if (lr != NO_ROW) {
                byte[] lb = EwPlain(ValueRowBytes(el, lr));
                b |= Nome.Eagerwin.EwValueBits(lr, lb, 0, lb.Length, root);
            }
        }
        // EW9 (D1906) and the form and flow elements (`ew-element-bits`).
        b |= Nome.Eagerwin.EwElementBits(Utf8(TagName(el)), Nome.Dom.NodeAt(Nodes, el, Nome.Dom.NfNs()),
            Utf8(Attr(el, "href")), Utf8(Attr(el, "xlink:href")));
        return b;
    }

    // The census's document flags from the author sheets (`ed-page-sides`,
    // `ed-page-lr`).
    internal int EwDocFlags() {
        int flags = 0;
        foreach (var sh in Sheets) {
            if (sh == null || sh.Src == null) continue;
            var lower = Nome.Port.NewBytes();
            Nome.Pull.PlLower(sh.Src, lower);
            byte[] l = Nome.Port.BytesBlob(lower);
            if (Nome.Eagerwin.EwPageSides(l) == 1) flags |= Nome.Eagerwin.EdPageSides();
            if (Nome.Eagerwin.EwPageLr(l) == 1) flags |= Nome.Eagerwin.EdPageLr();
        }
        return flags;
    }

    // The census of a prepared document (`nome.eagerwin`).
    internal sealed class EwCensusOf {
        internal readonly Nome.Port.Cells Tree = Nome.Port.NewCells(), Ids = Nome.Port.NewCells(), Sums = Nome.Port.NewCells(),
            Units = Nome.Port.NewCells(), Skel = Nome.Port.NewCells(), Res = Nome.Port.NewCells();
        internal int Spine, N;
        // An element's content names a page reference or `counter(pages)`
        // (`eb-forward`), which the window loop's count passes carry as
        // rounds (EW8, D1932).
        internal bool Forward;
    }

    internal EwCensusOf EwCensus(Nome.Engine e) {
        var c = new EwCensusOf();
        var feats = EwFeatures(e);
        for (int i = 0; i < Nome.Port.CellsLen(feats); i++) {
            if ((Nome.Port.CellsAt(feats, i) & Nome.Eagerwin.EbForward()) != 0) { c.Forward = true; break; }
        }
        Nome.Eagerwin.EwTreeIds(Nodes, SlotOf, Display(e), feats, DocumentElement(), c.Tree, c.Ids);
        Nome.Eagerwin.EwSums(c.Tree, c.Sums);
        c.Spine = Nome.Eagerwin.EwSpine(c.Tree, c.Sums);
        c.N = Nome.Eagerwin.EwUnits(c.Tree, c.Sums, c.Spine, c.Units, c.Skel);
        Nome.Eagerwin.EwReasons(c.Tree, c.Sums, c.Spine, c.Units, c.Skel, EwDocFlags(),
            Nome.Eagerwin.EwWindowWeight(), 2, c.Res);
        return c;
    }
}
