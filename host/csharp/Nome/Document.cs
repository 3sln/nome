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
    // The writing mode and the direction the ELEMENT pass resolved, which a
    // pseudo pass reads rather than resolving its own.
    private System.Collections.Generic.Dictionary<int, int> wmOfEl =
        new System.Collections.Generic.Dictionary<int, int>();
    // The link rectangles the text pass found (D956); the Go host has the rest.
    internal nome.Port.Cells LinkRows = nome.Port.NewCells();
    private System.Collections.Generic.Dictionary<int, int> dirOfEl =
        new System.Collections.Generic.Dictionary<int, int>();
    // THE FLOAT BANDS THE TEXT PASS BREAKS AGAINST (P3.13 S4): the previous
    // round's `rd-para-bands` rows, null before the first round has any. And
    // which paragraphs' block size was `auto` before the text pass first
    // wrote one, so a later pass -- banded lines are more lines -- can write
    // it again rather than mistake its own answer for the author's.
    internal nome.Port.Cells Bands;
    internal System.Collections.Generic.HashSet<int> AutoBlock =
        new System.Collections.Generic.HashSet<int>();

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

    /// <summary>What the element REPRESENTS, in HTML 15.4's own vocabulary -- the
    /// third argument `tags/un-effective` and `tags/un-forces-none` take.</summary>
    ///
    /// 15.4 SAYS EIGHT ELEMENTS *CAN BE* REPLACED, and for four of them whether one
    /// IS depends on what it represents, which is a question about a RESOURCE. kin
    /// holds the rule; this is the host answering the question, which is what
    /// `rp-unsaid` was the placeholder for.
    private int Represents(int el, int cn) {
        if (cn == nome.Tags.CnInterface()) {
            // 15.4.1: `WHEN IT IS EXPOSING A USER INTERFACE`. A `controls`
            // attribute is what asks for one, and PRESENCE is the test -- the value
            // of a boolean attribute says nothing.
            if (HasAttr(el, "controls")) {
                return nome.Tags.RpResource();
            }
            return nome.Tags.RpNothing();
        }
        if (cn == nome.Tags.CnText()) {
            // 15.4.2's five branches, IN ORDER, which is what makes this a chain
            // and not a table.
            //
            // AN `input` IS NEVER THE TEXT BRANCH: the fifth branch is an image
            // button, and a button that cannot show its image is still a replaced
            // box. Only an `img` reaches the third.
            if (images.ContainsKey(el)) {
                return nome.Tags.RpResource();
            }
            // AND AN UNATTEMPTED FETCH IS NOT A FAILED ONE, which is the whole of
            // 15.4.2's second branch: `an img element that is a key part of the
            // content but ... the image is not available` is still REPLACED.
            if (!resolved) {
                return nome.Tags.RpUnsaid();
            }
            if (TagName(el) == "img" && Attr(el, "alt").Length != 0) {
                // THE THIRD BRANCH: `an img element that represents some text and
                // the user agent does not expect this to change` is `a NON-REPLACED
                // phrasing element whose content is the text`.
                return nome.Tags.RpText();
            }
            // THE FOURTH BRANCH, and it is still replaced: `a replaced element
            // whose natural dimensions are 0`.
            return nome.Tags.RpNothing();
        }
        if (cn == nome.Tags.CnResource()) {
            // THREE STATES: arrived is its resource, settled-as-nothing renders
            // the fallback, and no answer yet leaves the element what it was.
            if (!objects.ContainsKey(el)) {
                return nome.Tags.RpUnsaid();
            }
            return objects[el] ? nome.Tags.RpResource() : nome.Tags.RpNothing();
        }
        return nome.Tags.RpUnsaid();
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

    /// <summary>An outline item's title (D965): the element's
    /// `bookmark-label`, whose strings are themselves and whose
    /// `content(text)` is its collapsed text. The Go host's comment has the
    /// rest.</summary>
    internal string BookmarkLabel(int el) {
        string text = string.Join(" ", ChildText(el).Split((char[])null, System.StringSplitOptions.RemoveEmptyEntries));
        string v = Value(el, "bookmark-label").Trim();
        if (v == "") {
            return text;
        }
        byte[] tb = System.Text.Encoding.UTF8.GetBytes(v);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, tb);
        int n = nome.Port.CellsLen(toks);
        var items = nome.Port.NewCells();
        nome.Contentlist.ClRead(tb, toks, 0, n, items);
        var sb = new System.Text.StringBuilder();
        for (int i = 0; i < nome.Contentlist.ClCount(items); i++) {
            int t = nome.Contentlist.ClToken(items, i);
            int kind = nome.Contentlist.ClKind(items, i);
            if (kind == nome.Contentlist.CiString()) {
                sb.Append(RefText(tb, nome.Sheet.RefAt(tb, toks, t), nome.Sheet.RefSpan(tb, toks, t)));
            } else if (kind == nome.Contentlist.CiContentFn()) {
                if (nome.Stringset.SsWhich(tb, toks, t, n) == nome.Stringset.SsText()) {
                    sb.Append(text);
                }
            }
        }
        return sb.ToString();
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

    // ------------------------------------------------------------------
    // P7.2's SLICE 2: the stylesheet walk and the cascade.
    //
    // THE WALK IS THE HOST'S AND NOT kin's (D208): a document's sheets are found
    // by walking it for `<style>`, and a collection of per-sheet arenas is the
    // one thing kin cannot hold. Everything below is
    // `host/go/nome/document.go`'s, in C#'s spelling and in the same order.
    // ------------------------------------------------------------------

    // One sheet's bytes through every pass, in the order they have to run.
    //
    // SPLIT OUT FROM `AddSheet` because the resolve phase does it to a
    // placeholder that is ALREADY in the list -- appending it there would put a
    // linked sheet after every inline one and lose the order the document wrote.
    internal void BuildSheet(nome.StyleSheet s) {
        nome.Csstokens.CssTokenize(s.Toks, s.Src);
        // THE LEXICON, AND IT GOES ON AFTER TOKENIZING. `nome.shorthand` needs
        // bytes for text a shorthand's longhands require and the sheet may not
        // contain -- `flex: 1` wants `flex-basis: 0%`. Appending cannot move what
        // is already there, so every offset the tokenizer just wrote is still the
        // byte it was, and nothing tokenizes the bytes that arrive afterwards.
        if (nome.Shorthand.SynBase(s.Src) < 0) {
            var grown = new byte[s.Src.Length + nome.Shorthand.SynText.Length];
            System.Array.Copy(s.Src, 0, grown, 0, s.Src.Length);
            for (int i = 0; i < nome.Shorthand.SynText.Length; i++) {
                grown[s.Src.Length + i] = (byte) nome.Shorthand.SynText[i];
            }
            s.Src = grown;
        }
        nome.Sheet.Build(s.Rules, s.Decls, s.Sels, nome.Port.NewCells(),
                         nome.Port.NewCells(), nome.Port.NewCells(),
                         s.Src, s.Toks);
        // `@property` FIRST, BEFORE THE PRUNE, which is the one of these five
        // that does not want to come after it: a descriptor is not a property, so
        // the prune drops `syntax`, `initial-value` and `inherits` as unknown
        // properties -- right for a style rule, and it would leave nothing to
        // register.
        nome.Custom.CpRegister(Cnames, Ctext, s.Rules, s.Decls, s.Src, s.Toks);
        // THE ORDER OF THESE FOUR IS LOAD-BEARING and each one says why in its
        // own file: prune first so a dropped declaration never gets a custom key
        // (D214) nor gets spread over four longhands (D175), then key the custom
        // properties, then expand the shorthands, then mark the conditions.
        nome.Values.CheckSheet(nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), s.Rules, s.Decls, s.Src, s.Toks);
        nome.Custom.CpScan(Cnames, Ctext, s.Decls, s.Rules, s.Src, s.Toks);
        nome.Shorthand.ShExpand(s.Rules, s.Decls, nome.Port.NewCells(), s.Toks,
            s.Src, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells());
        // THE MEDIUM AND THE LENGTH CONTEXT SIT IN THE MIDDLE of the arena list
        // -- `mctx` and `vctx` -- which is the one place in this file where an
        // argument's POSITION carries meaning a reader cannot see from the call.
        // Four scratch arenas before them, eleven after.
        nome.Conds.CdMark(s.Applies, s.Rules, s.Src, s.Toks,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(),
            Medium(), LengthContext(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        LayerArenas(s.Origin);
        nome.Layers.LyScan(Lys[s.Origin], LyText[s.Origin], s.Owner,
                           s.Rules, s.Src, s.Toks, s.Layer);
        // AN `@import`'s MEDIA LIST IS A MARK AND NOT A PRUNE, which is D216's
        // rule one level up: the medium is not a property of a SHEET either, so a
        // sheet whose list does not match is still parsed, still in the list and
        // still in the cascade's order -- it simply applies nothing.
        if (s.Media.Length > 0 && !MediaMatches(s.Media)) {
            for (int i = 0; i < nome.Port.CellsLen(s.Applies); i++) {
                nome.Port.CellsSet(s.Applies, i, 0);
            }
        }
    }

    // Whether a media query LIST matches this document's medium, which is what
    // an `@import`'s list is asked.
    private bool MediaMatches(string list) {
        byte[] mb = System.Text.Encoding.UTF8.GetBytes(list);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, mb);
        var prog = nome.Port.NewCells();
        nome.Media.ParseMedia(prog, nome.Port.NewCells(), nome.Port.NewCells(),
                              mb, toks, 0, nome.Port.CellsLen(toks));
        return nome.Media.Matches(nome.Port.NewCells(), prog, Medium(),
                                  LengthContext()) == 1;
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

    // The page box and page area `@page` makes of a medium (D959): three rows
    // of `pcx-geo-stride` into `geo` -- the first page, a left page and a right
    // page. THE MEDIUM IS THE DEFAULT SHEET, so a document with no `@page` gets
    // the page it always had; a vertical medium keeps it (parked). The Go
    // half's comment is the argument.
    internal void PageGeometry(nome.Medium m, nome.Port.Cells geo) {
        int prog = nome.Round.RdProgression(m.Mode, m.Dir);
        for (int k = 0; k < 3; k++) {
            int dh = m.NextRoom, first = 0, left = 0, right = 0;
            if (k == 0) {
                dh = m.FirstRoom;
                first = 1;
                right = nome.Round.RdPageRight(0, prog);
                left = 1 - right;
            } else if (k == 1) {
                left = 1;
            } else {
                right = 1;
            }
            if (nome.Wm.WmVertical(m.Mode) == 1) {
                foreach (int v in new[] {m.Inline, dh, 0, 0, m.Inline, dh}) {
                    nome.Port.CellsPush(geo, v);
                }
                continue;
            }
            var cand = nome.Port.NewCells();
            for (int i = 0; i < Sheets.Count; i++) {
                nome.StyleSheet sh = Sheets[i];
                LayerArenas(sh.Origin);
                int from = nome.Cascade.CandCount(cand);
                nome.Pagectx.PcxCollect(cand, sh.Rules, sh.Decls, nome.Port.NewCells(),
                    sh.Owner, Ords[sh.Origin], sh.Applies, sh.Src, sh.Toks,
                    new byte[0], 0, 0, first, 0, left, right, i, sh.Origin);
                nome.Pagectx.PcxOnlySize(cand, sh.Decls, sh.Src, sh.Toks, from);
            }
            var size = nome.Port.NewCells();
            int kind = nome.Pagectx.PcxSizeInvalid();
            int win = nome.Cascade.CcWinner(cand, -1);
            if (win >= 0) {
                nome.StyleSheet ws = Sheets[nome.Cascade.CandAt(cand, win, nome.Cascade.CfSheet())];
                int decl = nome.Cascade.CandAt(cand, win, nome.Cascade.CfDecl());
                kind = nome.Pagectx.PcxSize(size, nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), LengthContext(), ws.Src, ws.Toks,
                    nome.Sheet.DeclAt(ws.Decls, decl, nome.Sheet.DfValue()),
                    nome.Sheet.DeclAt(ws.Decls, decl, nome.Sheet.DfValueEnd()));
            }
            var row = nome.Port.NewCells();
            nome.Pagectx.PcxPageBox(row, kind, size, m.Inline, dh);
            int bw = nome.Port.CellsAt(row, 0), bh = nome.Port.CellsAt(row, 1);
            // A MARGIN'S PERCENTAGE IS OF ITS OWN AXIS (§3).
            nome.Pagectx.PcxPageArea(row, PageMargin(cand, "margin-top", bh),
                PageMargin(cand, "margin-right", bw), PageMargin(cand, "margin-bottom", bh),
                PageMargin(cand, "margin-left", bw));
            for (int j = 0; j < nome.Pagectx.PcxGeoStride(); j++) {
                nome.Port.CellsPush(geo, nome.Port.CellsAt(row, j));
            }
        }
    }

    // One page margin's used value, against `basis` for its percentage.
    private int PageMargin(nome.Port.Cells cand, string name, int basis) {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(name);
        int w = nome.Cascade.CcWinner(cand, nome.Propname.PropertyRow(nb, 0, nb.Length));
        if (w < 0) {
            return 0;
        }
        nome.StyleSheet sh = Sheets[nome.Cascade.CandAt(cand, w, nome.Cascade.CfSheet())];
        int decl = nome.Cascade.CandAt(cand, w, nome.Cascade.CfDecl());
        var ctx = LengthContext();
        nome.Port.CellsSet(ctx, nome.Cssvalues.CxBasis(), basis);
        nome.Port.CellsSet(ctx, nome.Cssvalues.CxBasisOk(), 1);
        return nome.Pagectx.PcxUsed(nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), ctx, sh.Src, sh.Toks,
            nome.Sheet.DeclAt(sh.Decls, decl, nome.Sheet.DfValue()),
            nome.Sheet.DeclAt(sh.Decls, decl, nome.Sheet.DfValueEnd()), 0);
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

    public int Resolve(nome.Engine e) {
        // PER CALL AND NOT PER DOCUMENT: the point of the count is to tell a
        // caller whether to come back.
        deferredCount = 0;
        var res = new nome.Resources(BaseURL());
        // THE TOTAL THIS DOCUMENT HAS ALREADY SPENT, carried in -- SPEC 5.5. Every
        // registry a document builds charges against one budget.
        res.ChargeFrom(resBytes);
        for (int i = 0; i < Cfg.ResolverScheme.Count; i++) {
            res.Resolver(Cfg.ResolverScheme[i], Cfg.ResolverFn[i]);
        }
        // THE PARSED FORM, KEYED BY THE RESOLVED URL -- SPEC §5.3 rule 7. A
        // component vocabulary links its stylesheet from every instance, so a
        // document with four hundred `<x-card>`s reaches the same sheet four
        // hundred times; caching only the BYTES would make that four hundred
        // parses of identical bytes producing four hundred identical arenas.
        var parsed =
            new System.Collections.Generic.Dictionary<string, nome.StyleSheet>();
        int loaded = 0;
        // A BOUNDED WALK RATHER THAN A RECURSION, because an imported sheet may
        // import: ONE PASS AND NO ROUNDS, because an import is spliced in FRONT
        // of the sheet that named it, so the walk has not reached those positions
        // yet and meets them next.
        for (int i = 0; i < Sheets.Count; i++) {
            nome.StyleSheet s = Sheets[i];
            if (s.Href.Length > 0 && !s.Loaded) {
                string[] pair = res.ResolveAgainst(HrefBase(s), s.Href);
                if (pair == null) {
                    s.Loaded = true;
                    s.Scanned = true;
                    continue;
                }
                string u = pair[0];
                // AND THE PARSED CACHE IS A COST GUARD TOO, for a reason the
                // count makes precise rather than hides: `resolve` counts
                // POSITIONS FILLED and not fetches performed, so a cache hit
                // increments it exactly as a fresh parse does. What the cache buys
                // is one parse instead of four hundred for a component vocabulary
                // that links its sheet from every instance -- SPEC §5.3 rule 7 --
                // and nothing an answer can show.
                if (parsed.ContainsKey(u)) {
                    var again = new nome.StyleSheet(parsed[u]);
                    again.Chain.AddRange(s.Chain);
                    again.Scanned = false;
                    again.Url = u;
                    Sheets[i] = again;
                    s = again;
                    loaded++;
                } else if (s.Layer == -2) {
                    // A MALFORMED `@import` IS DROPPED, not imported unlayered:
                    // `layer()` with no name is not a layer, and CSS drops the
                    // rule rather than guessing at it.
                    s.Loaded = true;
                    s.Scanned = true;
                    continue;
                } else {
                    nome.Resources.Outcome outc = res.Get(u);
                    if (outc.Kind == nome.Resources.FOUND) {
                        s.Src = outc.Bytes;
                        s.Url = u;
                        BuildSheet(s);
                        s.Loaded = true;
                        parsed[u] = s;
                        loaded++;
                    } else if (outc.Kind == nome.Resources.DEFERRED) {
                        // NOT YET, so the position is LEFT ALONE -- not loaded,
                        // not scanned, and counted so the caller knows to come
                        // back. SPEC 5.3 rule 8: every other outcome is final, and
                        // this one is a fact about the host.
                        //
                        // UNREACHABLE FROM A RESOLVER THIS HOST WOULD WRITE,
                        // because C# can block. It is here because an embedder MAY
                        // answer it and the four halves must agree about what
                        // happens if one does.
                        deferredCount++;
                        continue;
                    } else {
                        // MARKED LOADED EVEN THOUGH IT IS NOT, so that a fetch
                        // that failed is not tried again. The placeholder stays
                        // empty and contributes nothing.
                        //
                        // AND A MUTATION THAT DROPS THESE TWO LINES SURVIVES EVEN
                        // WITH THE COUNT COMPARED, which was worth finding out:
                        // the walk visits each position ONCE, so the retry they
                        // prevent cannot happen inside one call -- and a failed
                        // fetch increments nothing either way. What they protect
                        // is a SECOND `Resolve`, which nothing in the corpus makes
                        // and which could only differ if a resolver changed its
                        // mind. A cost guard, argued rather than demonstrated.
                        s.Loaded = true;
                        s.Scanned = true;
                        continue;
                    }
                }
            }
            if (s.Loaded && !s.Scanned) {
                s.Scanned = true;
                // AND WHAT IT IMPORTS GOES BEFORE IT. CSS says an `@import`'s
                // rules act as though written where the `@import` is, so the
                // imported sheet's rules come before every rule of the sheet that
                // named it -- which in this model is a position in the list. AND
                // THE WALK STAYS WHERE IT IS, because what was just put in front
                // of `i` is what it should look at next.
                if (SpliceImports(res, i, s) > 0) {
                    i--;
                }
            }
        }
        // AND THE CASCADE AT THE END, because a stage ends with the document
        // consistent. The images and the faces are the slices after this one.
        if (loaded > 0) {
            Cascade(e);
        }
        loaded += ResolveImages(res);
        loaded += ResolveCSSImages(e, res);
        loaded += ResolveObjects(res);
        loaded += ResolveFonts(res);
        // AND THE DISPLAY ARENA IS DROPPED, because what an element REPRESENTS is
        // now part of it and this phase is what settles that. Nothing cleared this
        // cache before and nothing needed to: `rp-unsaid` was the only answer, so
        // the arena did not depend on the phase. It does now, and a cache that
        // outlived the fact it was computed from would make `Display()` before
        // `Resolve()` permanent.
        disp = null;
        // AND THE BOX TREE WITH IT: an `<object>` whose data did not arrive
        // becomes an ORDINARY element here, whose children ARE visited.
        boxBuilt = false;
        resolved = true;
        // AND WRITTEN BACK, so a later round starts where this one stopped.
        resBytes = res.Charged();
        return loaded;
    }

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
        return el + ":" + prop + ":" + n + ":" + code;
    }

    // Every `<img>`'s picture, fetched -- HTML's `select an image source` for the
    // reference and this phase for the bytes.
    /// <summary>Fetches every `&lt;img src&gt;` and reads its header.</summary>
    ///
    /// THE FIRST CALLER OF THE `Task` PORT, and it is three steps because SPEC 6's
    /// first rule demands it: a task is a pure function of IMMUTABLE INPUTS to owned
    /// output. So the phase splits into what can be a task and what cannot.
    ///
    /// 1. FETCH, SERIALLY. A resolver is the EMBEDDER'S code and nome does not know
    ///    whether it may be called from two threads -- the WASM and pod bindings'
    ///    resolvers read per-thread tables, and a C one takes a `void *user` nobody
    ///    promised was shared. So fetching stays on one thread. This is the honest
    ///    boundary: the parallelisable part of image resolution is the DECODE, not
    ///    the fetch.
    /// 2. DECODE, THROUGH THE PORT. `DecodeImage` is a pure function of bytes, which
    ///    is what rule 1 asks for and what makes it safe to hand to four memory
    ///    models.
    /// 3. PAIR EACH RESULT WITH ITS OWN SUBMISSION, which is rule 3 -- and the
    ///    pairing is the WHOLE of rule 3 here. I first wrote that the intern INDEX
    ///    was what made the order matter, because rule 7 hands the index out. A
    ///    mutation said otherwise: fetching in REVERSE mention order renumbers every
    ///    image and changes nothing, because the bundle's rows renumber again by
    ///    first reference in element order, on purpose. WHAT IS OBSERVABLE IS WHICH
    ///    BYTES A DECODED HEADER BELONGS TO.
    ///
    /// AND THE ORDER OF EVERY ANSWER IS UNCHANGED FROM THE SERIAL VERSION, which is
    /// the point: `bb repeat`'s fifth pass runs the corpus under both runners and
    /// wants one hash.    ///
    /// AND IT STAYS A CALLER THOUGH THE BENCHMARK SAYS PARALLEL LOSES.
    /// `bb bench-tasks` makes the parallel runner twice as slow over 4,096 images,
    /// because `pr_find` reaches IHDR on the first chunk and the work per unit is
    /// O(1) -- SPEC 6 has image decoding struck off its candidate list now. What this
    /// caller is FOR is the gate: serial is the default, so `TaskRun` here is a plain
    /// map and costs nothing, and it is the only thing that makes `bb repeat`'s fifth
    /// pass ask about real documents.
    private int ResolveImages(nome.Resources res) {
        string baseUrl = BaseURL();
        // STEP 1a: which elements name what, in document order.
        var plan = new System.Collections.Generic.List<(int El, int Den, string Url)>();
        foreach (int el in Elements()) {
            if (TagName(el) != "img") {
                continue;
            }
            string[] pick = PickSource(el);
            if (pick[0].Length == 0) {
                continue;
            }
            // AN `<img src>` IS WRITTEN IN THE DOCUMENT, so it resolves against
            // the document's base and not against any stylesheet.
            string[] pair = res.ResolveAgainst(baseUrl, pick[0]);
            if (pair == null) {
                continue;
            }
            plan.Add((el, int.Parse(pick[1]), pair[0]));
        }
        // STEP 1b: FETCH, serially, the URLs not already interned -- in FIRST-MENTION
        // order, which is the order the serial version interned them in.
        var fetched = new System.Collections.Generic.List<string>();
        var bytes = new System.Collections.Generic.List<byte[]>();
        foreach (var w in plan) {
            // AND THE SAME URL TWICE IS FETCHED ONCE -- `fetched.Contains`. A COST
            // GUARD AND NOT A CORRECTNESS ONE, and a mutation proved which: without
            // it the bytes are interned twice, the second write wins, and both
            // elements still share one image. What it costs is a second copy of a
            // possibly large image and a second decode task, which no gate sees.
            if (imgByURL.ContainsKey(w.Url) || fetched.Contains(w.Url)) {
                continue;
            }
            nome.Resources.Outcome outc = res.Get(w.Url);
            // NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
            // counted. Interning an absent image would be indistinguishable from an
            // image that was fetched and is not one, which is a real answer this
            // document does not have yet.
            if (outc.Kind == nome.Resources.DEFERRED) {
                deferredCount++;
                continue;
            }
            if (outc.Kind != nome.Resources.FOUND) {
                continue;
            }
            fetched.Add(w.Url);
            bytes.Add(outc.Bytes);
        }
        // STEP 2: DECODE, through the port.
        var decoded = nome.Port.TaskRun(bytes.Count, i => (object) DecodeImage(bytes[i]));
        // STEP 3: INTERN IN SUBMISSION ORDER.
        for (int i = 0; i < fetched.Count; i++) {
            var im = (nome.Image) decoded[i];
            im.Bytes = bytes[i];
            imgByURL[fetched[i]] = im;
        }
        int got = 0;
        foreach (var w in plan) {
            if (imgByURL.ContainsKey(w.Url)) {
                images[w.El] = imgByURL[w.Url];
                imgDensity[w.El] = w.Den;
                got++;
            }
        }
        return got;
    }

    /// <summary>What an image's HEADER says: its kind, its width and its
    /// height.</summary>
    ///
    /// A STATIC METHOD AND A PURE ONE, which is what lets it be a task (SPEC 6
    /// rule 1): bytes in, owned answer out, nothing captured and nothing shared. Both
    /// the serial `ImageAt` and the parallel step in `ResolveImages` call it, so the
    /// two cannot disagree about what a header says.
    ///
    /// AND BYTES THAT ARE NOT AN IMAGE ANSWER AN EMPTY KIND rather than null, because
    /// "fetched and not an image" is a different fact from "not fetched" -- the caller
    /// interns the first and counts the second as absent.
    ///
    /// IT DOES NOT SET `Bytes`, and that is the rule 1 discipline showing through: the
    /// task's output is OWNED, and handing it the array to keep would make two owners
    /// of one array. The caller attaches the bytes when it interns.
    private static nome.Image DecodeImage(byte[] b) {
        var im = new nome.Image();
        if (nome.Pngread.PrSignature(b) == 1) {
            im.Kind = "png";
            im.Width = nome.Pngread.PrWidth(b);
            im.Height = nome.Pngread.PrHeight(b);
        } else if (nome.Jpeg.JgStart(b) >= 0) {
            im.Kind = "jpeg";
            im.Width = nome.Jpeg.JgWidth(b);
            im.Height = nome.Jpeg.JgHeight(b);
        }
        return im;
    }

    // HTML's "select an image source" for one `<img>`: which reference to fetch,
    // and how dense the picture it names is, as `{ref, density}`.
    private string[] PickSource(int el) {
        string one = nome.Srcset.SsOne().ToString();
        string[] set = SourceSetFor(el);
        string text = set[0];
        string sizes = set[1];
        bool fromSource = set[2] == "1";
        string src = Attr(el, "src").Trim();
        if (text.Trim().Length == 0) {
            // AND `fromSource` CANNOT BE TRUE HERE, which a mutation says: a
            // `<source>` with an empty `srcset` is SKIPPED by the walk above, so a
            // set that came from one is never empty. The ternary stays because
            // the branch below -- a set that is non-empty and parses to NOTHING --
            // is reachable with a source in play, and the two lines should read
            // the same.
            return new string[] { fromSource ? "" : src, one };
        }
        int size = SourceSize();
        int v = SizesValue(sizes);
        if (v > 0) {
            size = v;
        }
        var outc = nome.Port.NewCells();
        var work = nome.Port.NewCells();
        byte[] b = System.Text.Encoding.UTF8.GetBytes(text);
        int n = nome.Srcset.SsParse(outc, work, b, 0, b.Length);
        // AND THE `src` IS A CANDIDATE TOO, at one times -- but only when the set
        // has no width descriptor and nothing already at one times, which is
        // HTML's own rule and is what stops `srcset="a 2x"` quietly preferring
        // `src` on a one-times device. It is APPENDED AS TEXT because that is the
        // one spelling `ss-parse` will read it back from, and a `src` with a space
        // in it has no such spelling -- so one is left out rather than cut in half.
        if (!fromSource && src.Length > 0
                && src.Split((char[]) null,
                       System.StringSplitOptions.RemoveEmptyEntries).Length == 1
                && !HasOneTimes(outc, n)) {
            b = System.Text.Encoding.UTF8.GetBytes(text + ", " + src);
            n = nome.Srcset.SsParse(outc, work, b, 0, b.Length);
        }
        if (n == 0) {
            return new string[] { fromSource ? "" : src, one };
        }
        int i = nome.Srcset.SsPick(outc, Cfg.DevicePixelRatio, size);
        if (i < 0) {
            return new string[] { "", one };
        }
        int at = nome.Srcset.SsAt(outc, i, nome.Srcset.SfUrlAt());
        int span = nome.Srcset.SsAt(outc, i, nome.Srcset.SfUrlSpan());
        return new string[] {
            System.Text.Encoding.UTF8.GetString(b, at, span),
            nome.Srcset.SsDensityOf(outc, i, size).ToString() };
    }

    // Whether a parsed source set already offers a one-times candidate, or a
    // WIDTH descriptor -- either of which means HTML does not add `src`.
    private static bool HasOneTimes(nome.Port.Cells outc, int n) {
        for (int i = 0; i < n; i++) {
            if (nome.Srcset.SsAt(outc, i, nome.Srcset.SfKind())
                    == nome.Srcset.SsWidth()) {
                return true;
            }
            if (nome.Srcset.SsAt(outc, i, nome.Srcset.SfValue())
                    == nome.Srcset.SsOne()) {
                return true;
            }
        }
        return false;
    }

    // The source set that applies to this `<img>`, as `{srcset, sizes,
    // fromSource}` -- its own, or the first `<source>` of a `<picture>` that
    // offers one and whose `type` and `media` both accept.
    //
    // AND THE `sizes` COMES WITH IT. It belongs to whichever element provided the
    // source set, because the two are one statement: a `<source>` that offers
    // different pictures offers them at a different width too.
    private string[] SourceSetFor(int el) {
        int p = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
        if (p < 0 || TagName(p) != "picture") {
            return new string[] { Attr(el, "srcset"), Attr(el, "sizes"), "0" };
        }
        for (int c = nome.Dom.NodeAt(Nodes, p, nome.Dom.NfFirst());
             c >= 0 && c != el;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(Nodes, c, nome.Dom.NfKind())
                    != nome.Dom.NkElement()) {
                continue;
            }
            if (TagName(c) != "source") {
                continue;
            }
            string ss = Attr(c, "srcset");
            if (ss.Trim().Length == 0) {
                continue;
            }
            string t = Attr(c, "type");
            if (t.Trim().Length > 0 && !ReadsType(t)) {
                continue;
            }
            string m = Attr(c, "media");
            if (m.Trim().Length > 0 && !MediaMatches(m)) {
                continue;
            }
            return new string[] { ss, Attr(c, "sizes"), "1" };
        }
        return new string[] { Attr(el, "srcset"), Attr(el, "sizes"), "0" };
    }

    // The default source size, which is the viewport's width in CSS pixels --
    // `100vw`, which is what HTML says a missing `sizes` means.
    private int SourceSize() {
        int px = Cfg.ViewportWidth / 64;
        return px <= 0 ? 1 : px;
    }

    // The first entry of a `sizes` attribute whose condition matches, as a length
    // in CSS pixels, and -1 for none.
    private int SizesValue(string text) {
        if (text.Trim().Length == 0) {
            return -1;
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(text);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        int n = nome.Port.CellsLen(toks);
        var ctx = LengthContext();
        var prog = nome.Port.NewCells();
        var ops = nome.Port.NewCells();
        var stack = nome.Port.NewCells();
        int from = 0;
        int depth = 0;
        for (int i = 0; i <= n; i += 3) {
            if (i < n) {
                int k = nome.Port.CellsAt(toks, i);
                if (k == nome.Csstokens.CtFunction()
                        || k == nome.Csstokens.CtLparen()) {
                    depth++;
                    continue;
                }
                if (k == nome.Csstokens.CtRparen()) {
                    if (depth > 0) {
                        depth--;
                    }
                    continue;
                }
                if (k != nome.Csstokens.CtComma() || depth > 0) {
                    continue;
                }
            }
            // THE SPLIT IS AT A TOP-LEVEL COMMA, and the depth is why: a
            // `clamp(1px, 2vw, 3px)` holds two commas that separate nothing.
            int at = SizeStart(toks, from, i);
            if (at >= 0 && ConditionMatches(b, toks, from, at)) {
                if (nome.Cssvalues.AbsLength(prog, ops, stack, ctx, b, toks, at,
                                             i) == nome.Cssvalues.EvLength()) {
                    int v = nome.Cssvalues.MathValue(stack) / 64;
                    if (v > 0) {
                        return v;
                    }
                }
            }
            from = i + 3;
        }
        return -1;
    }

    // Where the SIZE starts in one `sizes` entry, or -1 when the entry ends in
    // something that cannot be one.
    //
    // KIND 25 AND UP IS NOT A COMPONENT VALUE but a note the tokenizer left about
    // the one in FRONT of it -- a dimension's unit, a number's integer flag, a
    // hash's id flag -- so `400px` is three tokens and only the first is the
    // value.
    private static int SizeStart(nome.Port.Cells toks, int from, int to) {
        int i = to - 3;
        while (i >= from) {
            int k = nome.Port.CellsAt(toks, i);
            if (k != nome.Csstokens.CtWhitespace()
                    && k != nome.Csstokens.CtComment() && k < 25) {
                break;
            }
            i -= 3;
        }
        if (i < from) {
            return -1;
        }
        int kk = nome.Port.CellsAt(toks, i);
        if (kk == nome.Csstokens.CtDimension()
                || kk == nome.Csstokens.CtPercentage()) {
            return i;
        }
        if (kk == nome.Csstokens.CtRparen()) {
            // A `)` IS EITHER A FUNCTION OR A CONDITION, and they are opposite
            // answers: `calc(…)` is the size and `(max-width: 600px)` is the
            // condition with no size after it.
            int depth = 0;
            for (int j = i; j >= from; j -= 3) {
                int kj = nome.Port.CellsAt(toks, j);
                if (kj == nome.Csstokens.CtRparen()) {
                    depth++;
                } else if (kj == nome.Csstokens.CtLparen()) {
                    depth--;
                    if (depth == 0) {
                        return -1;
                    }
                } else if (kj == nome.Csstokens.CtFunction()) {
                    depth--;
                    if (depth == 0) {
                        return j;
                    }
                }
            }
            return -1;
        }
        if (kk == nome.Csstokens.CtNumber()) {
            // A BARE NUMBER IS NOT A LENGTH, and `sizes="0"` is the one place CSS
            // would let it be -- `abs-length` answers `ev-number` for it and the
            // caller refuses it there, so nothing is decided here.
            //
            // AND THAT IS WHY A MUTATION DROPPING THIS BRANCH SURVIVES: answering
            // -1 skips the entry and answering the number has it refused one line
            // later, and both end with no size. The branch stays because the two
            // reach that answer for different reasons and only one of them is
            // about this function.
            return i;
        }
        return -1;
    }

    // Whether the media condition in front of a `sizes` entry's length matches.
    // An entry with no condition matches.
    private bool ConditionMatches(byte[] b, nome.Port.Cells toks, int from,
                                 int to) {
        int start = -1;
        int end = -1;
        for (int i = from; i < to; i += 3) {
            int k = nome.Port.CellsAt(toks, i);
            if (k == nome.Csstokens.CtWhitespace()
                    || k == nome.Csstokens.CtComment()) {
                continue;
            }
            if (start < 0) {
                start = nome.Port.CellsAt(toks, i + 1);
            }
            int e = nome.Port.CellsAt(toks, i + 1)
                  + nome.Port.CellsAt(toks, i + 2);
            if (e > end) {
                end = e;
            }
        }
        if (start < 0) {
            return true;
        }
        return MediaMatches(
            System.Text.Encoding.UTF8.GetString(b, start, end - start));
    }

    // An element's intrinsic image size, as `{width, height, 1}` -- and
    // `{0, 0, 0}` when the element is not an `<img>`, or its `src` did not
    // resolve, or what came back was not an image this build reads.
    //
    // AND DIVIDED BY ITS DENSITY, which is what a `2x` descriptor MEANS: a
    // two-hundred pixel picture offered at `2x` is a hundred CSS pixels across,
    // and a caller that sized a box from the header alone would draw every
    // high-density image at twice the size the page asked for.
    /// <summary>Whether `float` takes effect on an element (P3.13 inline
    /// floats S3): `left` or `right`, and not on an out-of-flow box (CSS 2.1
    /// §9.7) or a flex or grid item (css-flexbox-1 §4, css-grid-1 §5.2) --
    /// the same three exclusions `LayoutFacts` makes for `bm-float`. Asked
    /// where no box model is to hand: the display arena and the paint
    /// arena.</summary>
    internal bool Floats(int el) {
        if (el < 0 || nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) {
            return false;
        }
        switch (Value(el, "float").Trim()) {
            case "left": case "right": break;
            default: return false;
        }
        switch (Value(el, "position").Trim()) {
            case "absolute": case "fixed": return false;
        }
        int p = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
        if (p >= 0 && nome.Dom.NodeAt(Nodes, p, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
            switch (Value(p, "display").Trim()) {
                case "flex": case "inline-flex": case "grid": case "inline-grid":
                    return false;
            }
        }
        return true;
    }

    /// <summary>A replaced element's used width and height (D926); see the Go
    /// host's `replacedSize`.</summary>
    internal int[] ReplacedSize(int el, int wv, int hv) {
        int[] nat = ImageOf(el);
        if (nat[2] == 0 || Value(el, "width").Contains("%")
                || Value(el, "height").Contains("%")) {
            return new int[] {wv, hv};
        }
        int nwLu = nome.Lu.LuFromPx(nat[0]);
        int nhLu = nome.Lu.LuFromPx(nat[1]);
        int w = nome.Sizing.SzReplaced(wv, hv, nwLu, nhLu, nwLu, nhLu, 1);
        return new int[] {w, nome.Sizing.SzReplacedHeight(hv, wv, w, nhLu, nwLu, nhLu)};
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

    // A length in image pixels as a length in CSS pixels, rounded to nearest. In
    // sixty-four bits, because a picture's width times a million leaves an i32 at
    // three thousand pixels across.
    private static int AtDensity(int px, int den) {
        if (den <= 0) {
            return px;
        }
        long one = nome.Srcset.SsOne();
        return (int) (((long) px * one + den / 2) / den);
    }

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

    // Every image a computed VALUE names, fetched.
    //
    // TWO PASSES AND NOT ONE, and the reason is INHERITANCE: a declaration whose
    // text holds no `url(` and no `var()` can name no image, whoever inherits it.
    // So the first pass reads the DECLARATIONS and collects the properties, and
    // the second asks the resolver for those properties on every element -- which
    // is what makes an inherited `list-style-image` an answer and not a gap.
    private int ResolveCSSImages(nome.Engine e, nome.Resources res) {
        int got = 0;
        nome.Resolver r = Resolver_();
        foreach (int prop in UrlProperties()) {
            foreach (int el in Elements()) {
                nome.Resolver.Resolved v = r.Value(el, prop, 0);
                if (v.Initial || v.Text.Length == 0) {
                    continue;
                }
                // WHICH SHEET IT WAS WRITTEN IN is what the reference resolves
                // against (css-values §4.2), and the winning row is what says.
                string b = BaseURL();
                if (v.Row >= 0) {
                    b = InnerBase(SheetAt(nome.Computed.SvAt(Style, v.Row,
                                              nome.Computed.VfSheet())));
                }
                got += FetchValueImages(res, el, prop, 0, v.Text, b);
            }
        }
        // AND THE PSEUDO-ELEMENTS THAT GENERATE, which is the other half of the
        // same phase (D778). `p::before { content: url(pic.png) }` names an image
        // no element declares and no element inherits, so a walk over the element
        // arena alone fetched nothing.
        //
        // THE THREE THAT CAN HOLD ONE, and the list is not arbitrary: an image
        // reaches a box through `content` on a `::before` or an `::after`, or
        // through a `::marker`'s content, and `::first-line` and `::first-letter`
        // are restricted to properties that take no `<image>`.
        foreach (string name in new[] {"before", "after", "marker"}) {
            int code = PseudoCode(name);
            if (!DeclaresPseudo(code)) {
                continue;
            }
            nome.Port.Cells st = PseudoStyle(e, name);
            if (st == null) {
                continue;
            }
            foreach (int prop in UrlPropertiesOf(st)) {
                foreach (int el in Elements()) {
                    string[] own = PseudoOwn(e, el, name, prop);
                    if (own == null) {
                        continue;
                    }
                    got += FetchValueImages(res, el, prop, code,
                        System.Text.Encoding.UTF8.GetBytes(own[0]), own[1]);
                }
            }
        }
        return got;
    }

    // Every non-custom property some declaration in the document gives a value
    // that could name a URL -- a `url()` outright, or a `var()` that might
    // substitute one.
    //
    // A CUSTOM PROPERTY IS NOT ONE OF THEM. `--bg: url(cat.png)` is a URL nothing
    // has referenced yet; whatever reads it through `var()` is what references it.
    private System.Collections.Generic.List<int> UrlProperties() {
        var seen = new System.Collections.Generic.List<int>();
        int rows = nome.Computed.SvCount(Style);
        for (int r = 0; r < rows; r++) {
            if (nome.Computed.SvAt(Style, r, nome.Computed.VfOverall()) != 1) {
                continue;
            }
            int prop = nome.Computed.SvAt(Style, r, nome.Computed.VfProp());
            // AND A CUSTOM PROPERTY IS EXCLUDED, which is invisible until
            // `resolve`'s COUNT is compared: `--bg: url(cat.png)` is a URL nothing
            // has REFERENCED yet, and whatever reads it through `var()` is what
            // references it. Fetching it anyway files a picture under a key
            // `image_in` never asks about, so only the count of what the phase
            // loaded can tell the two apart.
            if (seen.Contains(prop) || nome.Custom.CpIsCustom(prop) == 1) {
                continue;
            }
            byte[] raw = DeclText(
                nome.Computed.SvAt(Style, r, nome.Computed.VfSheet()),
                nome.Computed.SvAt(Style, r, nome.Computed.VfDecl()));
            if (raw.Length == 0) {
                continue;
            }
            if (!nome.Resolver.HasVar(raw)) {
                var toks = nome.Port.NewCells();
                nome.Csstokens.CssTokenize(toks, raw);
                int n = nome.Port.CellsLen(toks);
                // AND AN `image-set()` COUNTS EVEN WITH NO `url()` IN IT, because
                // its options may be bare strings -- which is the one spelling of
                // an image that holds no url token anywhere.
                // AND THIS IS A COST GUARD, which is why a mutation dropping it
                // survives: a property whose declarations hold no `url(` and no
                // `image-set()` names no image, so asking the resolver for it on
                // every element finds exactly the same pictures and takes longer.
                // What the guard buys is a phase the size of the STYLESHEETS
                // rather than the property table times the document.
                if (nome.Sheet.UrlRef(raw, toks, 0, n) < 0
                        && nome.Imageset.IsFind(raw, toks, 0, n) < 0) {
                    continue;
                }
            }
            seen.Add(prop);
        }
        return seen;
    }

    // Every image ONE computed value names, fetched and filed under
    // (element, property, index, pseudo-element).
    private int FetchValueImages(nome.Resources res, int el, int prop, int code,
                                byte[] src, string b) {
        int got = 0;
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, src);
        int end = nome.Port.CellsLen(toks);
        int n = 0;
        int i = 0;
        while (i < end) {
            // AN `image-set()` IS ONE IMAGE AND CHOOSES ITSELF, which is the whole
            // reason it exists: the walk steps OVER the whole function rather than
            // into it, so the urls it did not choose are never fetched.
            if (nome.Imageset.IsAt(src, toks, i) == 1) {
                int j = nome.Imageset.IsEnd(toks, i, end);
                string[] pick = PickImageSet(src, toks, i, end);
                if (pick != null) {
                    nome.Image im = ImageAt(res, b, pick[0]);
                    if (im != null) {
                        string k = Key(el, prop, n, code);
                        cssImages[k] = im;
                        cssDensity[k] = int.Parse(pick[1]);
                        got++;
                    }
                }
                n++;
                i = j;
                continue;
            }
            int t = nome.Sheet.UrlHere(src, toks, i, end);
            if (t < 0) {
                i += 3;
                continue;
            }
            int at = nome.Sheet.RefAt(src, toks, t);
            int span = nome.Sheet.RefSpan(src, toks, t);
            if (span > 0) {
                nome.Image im = ImageAt(res, b, RefText(src, at, span));
                if (im != null) {
                    cssImages[Key(el, prop, n, code)] = im;
                    got++;
                }
            }
            n++;
            i = t + 3;
        }
        return got;
    }

    // Which option an `image-set()` chooses, as `{ref, density}`, or null.
    //
    // THE `type()` FILTER IS APPLIED BEFORE THE CHOICE, which is what makes it a
    // filter: an option this build cannot read is not an option.
    private string[] PickImageSet(byte[] src, nome.Port.Cells toks, int at,
                                 int end) {
        var outc = nome.Port.NewCells();
        var types = nome.Port.NewCells();
        int n = nome.Imageset.IsParse(outc, types, src, toks, at, end);
        if (n == 0) {
            return null;
        }
        var keep = new System.Collections.Generic.List<int>();
        var filtered = nome.Port.NewCells();
        for (int k = 0; k < n; k++) {
            int ta = nome.Port.CellsAt(types,
                k * nome.Imageset.IsStride() + nome.Imageset.IfTypeAt());
            if (ta >= 0) {
                int ts = nome.Port.CellsAt(types,
                    k * nome.Imageset.IsStride() + nome.Imageset.IfTypeSpan());
                if (!ReadsType(RefText(src, ta, ts))) {
                    continue;
                }
            }
            for (int f = 0; f < nome.Srcset.SsStride(); f++) {
                nome.Port.CellsPush(filtered, nome.Srcset.SsAt(outc, k, f));
            }
            keep.Add(k);
        }
        if (keep.Count == 0) {
            return null;
        }
        // THE SOURCE SIZE MEANS NOTHING HERE: an `image-set()` has no width
        // descriptors, so no option needs one.
        int idx = nome.Srcset.SsPick(filtered, Cfg.DevicePixelRatio, 0);
        if (idx < 0) {
            return null;
        }
        int kk = keep[idx];
        int u = nome.Srcset.SsAt(outc, kk, nome.Srcset.SfUrlAt());
        int span = nome.Srcset.SsAt(outc, kk, nome.Srcset.SfUrlSpan());
        if (span <= 0) {
            return null;
        }
        return new string[] { RefText(src, u, span),
            nome.Srcset.SsAt(outc, kk, nome.Srcset.SfValue()).ToString() };
    }

    // Whether this build reads a MIME type an `image-set()` or a `<source>`
    // names.
    private static bool ReadsType(string t) {
        string v = t.Trim().ToLower(System.Globalization.CultureInfo
                                        .InvariantCulture);
        int i = v.IndexOf(';');
        if (i >= 0) {
            v = v.Substring(0, i).Trim();
        }
        return v == "image/png" || v == "image/jpeg";
    }

    // One reference fetched and read, or null -- and the SAME `Image` for the
    // same resolved URL, which is SPEC §5.3 rule 7: a document that names one
    // picture in forty places holds it once.
    private nome.Image ImageAt(nome.Resources res, string b, string reference) {
        string[] pair = res.ResolveAgainst(b, reference);
        if (pair == null) {
            return null;
        }
        string u = pair[0];
        // AND THE BY-URL CACHE IS A COST GUARD IN THIS ARM, like the sheet cache
        // one slice up: `Resources` already caches the bytes, and reading the same
        // header twice answers the same numbers -- so two `Image`s made from them
        // are indistinguishable through `image_in`. What tells them apart is
        // `same_image`, which is SPEC §5.3 rule 7 asked DIRECTLY, and that is why
        // the element images have a case for it and the value images do not.
        if (imgByURL.ContainsKey(u)) {
            return imgByURL[u];
        }
        nome.Resources.Outcome outc = res.Get(u);
        // NOT YET (SPEC 5.3 rule 8), so NOTHING IS INTERNED and the deferral is
        // counted. Interning an absent image would be indistinguishable from an image
        // that was fetched and is not one, which is a real answer this document does
        // not have yet.
        if (outc.Kind == nome.Resources.DEFERRED) {
            deferredCount++;
            return null;
        }
        if (outc.Kind != nome.Resources.FOUND) {
            return null;
        }
        // THE SAME PURE FUNCTION THE TASK PATH USES, so the two cannot disagree
        // about what a header says -- which is the only reason one of them being
        // parallel is safe.
        nome.Image im = DecodeImage(outc.Bytes);
        im.Bytes = outc.Bytes;
        // AND BYTES THAT ARE NOT AN IMAGE ARE STILL AN ENTRY, which is a
        // different answer from one that was never fetched -- and one more thing
        // only the COUNT can see, because an entry with an empty kind answers
        // `image_in` exactly as no entry does.
        imgByURL[u] = im;
        return im;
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
    // Each element's computed `font-size` (D901), dropped when the cascade runs
    // again (D902).
    private readonly System.Collections.Generic.Dictionary<int, int> fsizes = new();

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
        // A MULTI-COLUMN CONTAINER HOLDS NO LINES OF ITS OWN (D1016): text
        // directly in one is moved into an anonymous block child, which the
        // column walk breaks across the columns like any paragraph child.
        nome.Port.Cells probe = nome.Port.NewCells();
        nome.Blocklayout.BmPush(probe, 0, 0, 0, 0, 0, 0, 0, 0, nome.Sizing.SzAuto(),
            nome.Sizing.SzAuto());
        int nb = nome.Boxtree.BxCount(boxes);
        for (int b = 0; b < nb; b++) {
            int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
            if (el >= 0 && MulticolCells(el, nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfInner()),
                    nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfOuter()), 0, probe)) {
                nome.Boxtree.BtWrapInline(boxes, boxKids, b);
            }
        }
        boxBuilt = true;
        return boxRoot;
    }

    /// <summary>Fills the two arenas `rd-run` reads -- `nome.adjoin`'s facts and
    /// `nome.blocklayout`'s box model -- one row per box in box order.</summary>
    ///
    /// THE SECOND OF THE PROJECTION DRIVER'S THREE PREREQUISITES (D824). And the
    /// logical-to-physical mapping is ASKED, not copied: `wm-physical` turns a
    /// logical term plus a mode into a side, because writing 6.4's table out here
    /// would be a fifth copy of a table kin owns.
    /// <summary>`nome.exclusion`'s `shapes` arena (D1032); see the Go host's
    /// `floatShapes`.</summary>
    public nome.Port.Cells FloatShapes(nome.Engine e, nome.Port.Cells model) {
        var outs = nome.Port.NewCells();
        int n = BoxCount(e);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el < 0 || nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmFloat()) == 0) continue;
            string v = Value(el, "shape-outside").Trim();
            if (v.Length == 0 || v == "none") continue;
            string mv = Value(el, "shape-margin").Trim();
            int margin;
            if (mv.Contains("%")) {
                int[] sp = LengthSplit(el, "shape-margin", mv);
                margin = sp == null ? 0 : sp[1];
            } else {
                margin = LengthIn(el, "shape-margin", mv);
            }
            byte[] src = System.Text.Encoding.UTF8.GetBytes(v);
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, src);
            var ctx = nome.Port.NewCells();
            nome.Cssvalues.CtxFill(ctx, FontSizeOf(WriterOf(el, "shape-outside")), Cfg.RootFontSize,
                0, 0, 0, 0, Cfg.ViewportWidth, Cfg.ViewportHeight, 0);
            nome.Exclusion.ExParseOutside(outs, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), ctx, src, toks, b, margin);
        }
        return outs;
    }

    public int LayoutFacts(nome.Engine e, nome.Port.Cells facts,
                           nome.Port.Cells model) {
        BoxTree(e);
        int n = BoxCount(e);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            int root = (b == boxRoot) ? 1 : 0;
            if (el < 0) {
                nome.Blocklayout.BmPush(model, 0, 0, 0, 0, 0, 0, 0, 0,
                    nome.Sizing.SzAuto(), nome.Sizing.SzAuto());
                nome.Adjoin.AfPush(facts, 1, 1, 0, 0, 0, 1, 0, 1, 0, 0, root, 0);
                continue;
            }
            int mode = wmOfEl.ContainsKey(el) ? wmOfEl[el] : 0;
            int dir = dirOfEl.ContainsKey(el) ? dirOfEl[el] : 0;
            int used = nome.Wm.WmUsedDir(mode, dir, nome.Wm.WmMixed());
            int mbs = EdgeLu(el, "margin", nome.Wm.LgBlockStart(), mode, used);
            int mbe = EdgeLu(el, "margin", nome.Wm.LgBlockEnd(), mode, used);
            int mis = EdgeLu(el, "margin", nome.Wm.LgInlineStart(), mode, used);
            int mie = EdgeLu(el, "margin", nome.Wm.LgInlineEnd(), mode, used);
            int ebs = EdgeLu(el, "border", nome.Wm.LgBlockStart(), mode, used)
                + EdgeLu(el, "padding", nome.Wm.LgBlockStart(), mode, used);
            int ebe = EdgeLu(el, "border", nome.Wm.LgBlockEnd(), mode, used)
                + EdgeLu(el, "padding", nome.Wm.LgBlockEnd(), mode, used);
            int eis = EdgeLu(el, "border", nome.Wm.LgInlineStart(), mode, used)
                + EdgeLu(el, "padding", nome.Wm.LgInlineStart(), mode, used);
            int eie = EdgeLu(el, "border", nome.Wm.LgInlineEnd(), mode, used)
                + EdgeLu(el, "padding", nome.Wm.LgInlineEnd(), mode, used);
            int wv = SizeLu(el, "width");
            int hv = SizeLu(el, "height");
            // AND A REPLACED ELEMENT BY §10.3.2 AND §10.6.2 (D926).
            int[] rs = ReplacedSize(el, wv, hv);
            wv = rs[0];
            hv = rs[1];
            int bsize = nome.Geom.GmBlockSize(wv, hv, mode);
            int isize = nome.Geom.GmInlineSize(wv, hv, mode);
            // AND HOW MUCH OF EACH EDGE WAS BORDER (D942).
            int row = nome.Blocklayout.BmPushBordered(model, mbs, mbe, mis, mie, ebs,
                ebe, eis, eie, bsize, isize,
                EdgeLu(el, "border", nome.Wm.LgBlockStart(), mode, used),
                EdgeLu(el, "border", nome.Wm.LgBlockEnd(), mode, used),
                EdgeLu(el, "border", nome.Wm.LgInlineStart(), mode, used),
                EdgeLu(el, "border", nome.Wm.LgInlineEnd(), mode, used));
            // AND A PERCENTAGE INLINE SIZE (D877), resolved in layout.
            string pctProp = nome.Wm.WmVertical(mode) == 1 ? "height" : "width";
            string pv = Value(el, pctProp).Trim();
            int p = nome.Sizing.SzPctOf(System.Text.Encoding.UTF8.GetBytes(pv));
            if (p != nome.Sizing.SzAuto()) {
                nome.Blocklayout.BmSetPct(model, row, p);
            } else if (pv.Contains("%")) {
                // AND A `calc()` WITH A PERCENTAGE IN IT (D906).
                var split = LengthSplit(el, pctProp, pv);
                if (split != null) {
                    nome.Blocklayout.BmSetPct(model, row, split[0]);
                    nome.Blocklayout.BmSetPctAdd(model, row, split[1]);
                }
            }
            // AND PERCENTAGE MARGINS AND PADDINGS (D881).
            int[] terms = {nome.Wm.LgBlockStart(), nome.Wm.LgBlockEnd(),
                nome.Wm.LgInlineStart(), nome.Wm.LgInlineEnd()};
            for (int k = 0; k < 4; k++) {
                string side = SideName(nome.Wm.WmPhysical(terms[k], mode, used));
                // AND A `calc()` WITH ONE IN IT (D907).
                int[] pm = PctOrSplit(el, "margin-" + side);
                if (pm != null) nome.Blocklayout.BmSetEdgePct(model, row, k, pm[0]);
                int[] pp = PctOrSplit(el, "padding-" + side);
                if (pp != null) nome.Blocklayout.BmSetEdgePct(model, row, k + 4, pp[0]);
            }
            // AND §10.4's CLAMPS (D882), which no host passed even as lengths.
            bool vert = nome.Wm.WmVertical(mode) == 1;
            string minv = Value(el, vert ? "min-height" : "min-width").Trim();
            string maxv = Value(el, vert ? "max-height" : "max-width").Trim();
            int lo = 0, hi = nome.Sizing.SzNoMax();
            int[] pmin = PctOrSplit(el, vert ? "min-height" : "min-width");
            if (pmin != null) {
                nome.Blocklayout.BmSetBoundPct(model, row, 0, pmin[0]);
                lo = pmin[1];
            } else if (minv.Length > 0 && minv != "auto") {
                lo = LengthIn(el, vert ? "min-height" : "min-width", minv);
            }
            int[] pmax = PctOrSplit(el, vert ? "max-height" : "max-width");
            if (pmax != null) {
                nome.Blocklayout.BmSetBoundPct(model, row, 1, pmax[0]);
                // A BARE PERCENTAGE KEEPS `none` UNTIL IT IS RESOLVED (D907).
                if (pmax[1] != 0) hi = pmax[1];
            } else if (maxv.Length > 0 && maxv != "none") {
                hi = LengthIn(el, vert ? "max-height" : "max-width", maxv);
            }
            nome.Blocklayout.BmSetBounds(model, row, lo, hi);
            // AND A PERCENTAGE BLOCK SIZE (D883).
            // AND A `calc()` WITH ONE IN IT (D908).
            int[] pb = PctOrSplit(el, vert ? "width" : "height");
            if (pb != null) {
                nome.Blocklayout.BmSetBlockPct(model, row, pb[0]);
                nome.Blocklayout.BmSetBlockPctAdd(model, row, pb[1]);
            }
            // AND §10.7's BLOCK-AXIS CLAMPS (D884).
            string bminv = Value(el, vert ? "min-width" : "min-height").Trim();
            string bmaxv = Value(el, vert ? "max-width" : "max-height").Trim();
            int blo = 0, bhi = nome.Sizing.SzNoMax();
            int[] pbmin = PctOrSplit(el, vert ? "min-width" : "min-height");
            if (pbmin != null) {
                nome.Blocklayout.BmSetBlockBoundPct(model, row, 0, pbmin[0]);
                blo = pbmin[1];
            } else if (bminv.Length > 0 && bminv != "auto") {
                blo = LengthIn(el, vert ? "min-width" : "min-height", bminv);
            }
            int[] pbmax = PctOrSplit(el, vert ? "max-width" : "max-height");
            if (pbmax != null) {
                nome.Blocklayout.BmSetBlockBoundPct(model, row, 1, pbmax[0]);
                if (pbmax[1] != 0) bhi = pbmax[1];
            } else if (bmaxv.Length > 0 && bmaxv != "none") {
                bhi = LengthIn(el, vert ? "max-width" : "max-height", bmaxv);
            }
            nome.Blocklayout.BmSetBlockBounds(model, row, blo, bhi);
            // AND THE FLEX CELLS (D946); the Go host's comment has the rest.
            FlexCells(el, row, model);
            // AND THE MULTICOL CELLS (D1005, P4.8 S3); the Go host's comment
            // has the rest.
            bool multicol = MulticolCells(el, BoxAt(e, b, nome.Boxtree.BfInner()),
                BoxAt(e, b, nome.Boxtree.BfOuter()), row, model);
            // AND ITS GRID LINES (D951); the Go host's comment has the rest.
            nome.Blocklayout.BmSetGridLines(model, row, GridLine(el, "grid-column-start"),
                GridLine(el, "grid-column-end"), GridLine(el, "grid-row-start"),
                GridLine(el, "grid-row-end"));
            // AND `justify-self` (D963); the Go host's comment has the rest.
            string js = Value(el, "justify-self").Trim();
            if (js == "" || js == "auto") {
                js = "";
                int jp = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
                if (jp >= 0 && nome.Dom.NodeAt(Nodes, jp, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                    js = Value(jp, "justify-items").Trim();
                }
            }
            int ja;
            switch (js) {
                case "start": case "flex-start": case "self-start": case "left": ja = nome.Flexcross.CaFlexStart(); break;
                case "end": case "flex-end": case "self-end": case "right": ja = nome.Flexcross.CaFlexEnd(); break;
                case "center": ja = nome.Flexcross.CaCenter(); break;
                default: ja = nome.Flexcross.CaStretch(); break;
            }
            nome.Blocklayout.BmSetJustifySelf(model, row, ja);
            // AND `grid-auto-flow` (D969); the Go host's comment has the rest.
            int gflow = 0;
            foreach (string w in Value(el, "grid-auto-flow").Split((char[])null, System.StringSplitOptions.RemoveEmptyEntries)) {
                if (w == "dense") {
                    gflow |= 1;
                } else if (w == "column") {
                    gflow |= 2;
                }
            }
            nome.Blocklayout.BmSetGridFlow(model, row, gflow);
            // AND `box-sizing` (D885).
            if (Value(el, "box-sizing").Trim() == "border-box") {
                nome.Blocklayout.BmSetBorderBox(model, row);
            }
            int block = BoxAt(e, b, nome.Boxtree.BfOuter())
                == nome.Display.OtBlock() ? 1 : 0;
            int heightAuto = (bsize == nome.Sizing.SzAuto()) ? 1 : 0;
            int heightZero = (bsize == 0) ? 1 : 0;
            string pos = Value(el, "position").Trim();
            int flow = (pos == "absolute" || pos == "fixed") ? 0 : 1;
            // `af-top-edge` AGREES WITH `bm-edges-block-start` BY CONSTRUCTION.
            int topEdge = (ebs > 0) ? 1 : 0;
            int bottomEdge = (ebe > 0) ? 1 : 0;
            // AND WHETHER IT ESTABLISHES A BLOCK FORMATTING CONTEXT (D858),
            // which no host set until then: §9.4.1's list, in `aj-new-bfc`.
            int plain = BoxAt(e, b, nome.Boxtree.BfInner())
                == nome.Display.ItFlow() ? 1 : 0;
            string fl = Value(el, "float").Trim();
            int floated = (fl != "" && fl != "none") ? 1 : 0;
            // AND WHICH SIDE IT FLOATS TO (D976, P3.13 S1); the Go host's
            // comment has the rest. Not for a flex item, a grid item or an
            // out-of-flow box, on which `float` has no effect.
            int fside = 0;
            if (pos != "absolute" && pos != "fixed") {
                bool parentFlexOrGrid = false;
                int fp = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
                if (fp >= 0 && nome.Dom.NodeAt(Nodes, fp, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                    switch (Value(fp, "display").Trim()) {
                        case "flex": case "inline-flex": case "grid": case "inline-grid":
                            parentFlexOrGrid = true; break;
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
                        int pmode = wmOfEl.ContainsKey(fp) ? wmOfEl[fp] : 0;
                        int pdir = dirOfEl.ContainsKey(fp) ? dirOfEl[fp] : 0;
                        cbUsed = nome.Wm.WmUsedDir(pmode, pdir, nome.Wm.WmMixed());
                    }
                    switch (fl) {
                        case "left": fside = (cbUsed == nome.Wm.WmRtl()) ? 2 : 1; break;
                        case "right": fside = (cbUsed == nome.Wm.WmRtl()) ? 1 : 2; break;
                    }
                }
            }
            nome.Blocklayout.BmSetFloat(model, row, fside);
            // AND A FLOAT LEAVES THE FLOW (P3.13 S4), which is the switch S1-S3
            // waited behind: `bl-layout` places a child as a float only when
            // `af-flow` is 0 AND `bm-float` is not. A float inside inline content
            // too (P3.13 inline floats S3): `Display` made it an outer-inline
            // atomic, `PaGather` keeps its placeholder, `TextPass` writes its
            // anchor and the paragraph's own `bl-inline-floats` places it.
            if (fside != 0) {
                flow = 0;
            }
            int scrolls = 0;
            foreach (string axis in new[] {"overflow-x", "overflow-y"}) {
                string o = Value(el, axis).Trim();
                if (o != "" && o != "visible" && o != "clip") {
                    scrolls = 1;
                }
            }
            int bfc = nome.Adjoin.AjNewBfc(plain, floated, scrolls, 1 - flow);
            // AND A MULTICOL CONTAINER ESTABLISHES ONE (css-multicol-1 §2); the
            // Go host's comment has the rest.
            if (multicol) {
                bfc = 1;
            }
            // AND `clear` (P3.13 S4), which no host set: `af-clear` was always
            // nought, which nobody could see while no float left the flow. Start
            // and end by the used direction, as `float` is above.
            int afClear = 0;
            switch (Value(el, "clear").Trim()) {
                case "left":
                    afClear = 1;
                    if (used == nome.Wm.WmRtl()) { afClear = 2; }
                    break;
                case "right":
                    afClear = 2;
                    if (used == nome.Wm.WmRtl()) { afClear = 1; }
                    break;
                case "inline-start": afClear = 1; break;
                case "inline-end": afClear = 2; break;
                case "both": afClear = 3; break;
            }
            int frow = nome.Adjoin.AfPush(facts, flow, block, bfc, topEdge, bottomEdge,
                heightAuto, heightZero, 1, 0, 0, root, afClear);
            // AND THE BOX'S OWN `direction` (P3.16 RTL), which `rd-statics`
            // reads off a box's PARENT when it fills `rd-fx-dir` -- the
            // static-position containing block's own, not the page's.
            nome.Adjoin.AfSet(facts, frow, nome.Adjoin.AfDir(), dir);
        }
        return n;
    }

    /// The OpenType LANGUAGE tag every run is shaped with, `dflt`. The SCRIPT
    /// tag is each run's own (script S2): `ScOtTag` of the script
    /// `PaScriptRuns` gave it.
    private const int DfltTag = ('d' << 24) | ('f' << 16) | ('l' << 8) | 't';

    /// <summary>SPEC 2.2's TEXT stage: every inline formatting context broken into
    /// lines, written where `rd-run` reads them.</summary>
    ///
    /// THE FIFTH OF THE FIVE STAGES, and the one that is not kin's: shaping needs a
    /// font and the pass is a loop over paragraphs (D208, D682). IT IS A PASS OF ITS
    /// OWN because `pa-context` asks the FACTS arena, so the facts must be complete.
    ///
    /// THE OUTPUT IS TWO ARENAS: `lines` is two cells per box and `heights` holds
    /// one height per line. `BlLineHeightAt` answers NOUGHT past the end, so a
    /// paragraph nobody measured behaves as a paragraph of no height.
    // An inline-block laid out once everything inside it has its lines, and its
    // margin box and baseline written into its metrics row (D944); the Go host's
    // `inlineBlockMetrics` has the rest.
    private void InlineBlockMetrics(int b, nome.Port.Cells facts, nome.Port.Cells model,
            nome.Port.Cells lines, nome.Port.Cells heights, nome.Port.Cells intr,
            nome.Port.Cells lmetrics, nome.Port.Cells lastBase) {
        if (nome.Round.RdIsInlineBlock(boxes, model, b) != 1) {
            return;
        }
        // AND NOT A FLOAT (P3.13 inline floats S3): it is laid out by its
        // paragraph's `bl-inline-floats`, beside the line and not on it, so
        // its height is no line's business and its row keeps its font's.
        if (nome.Para.PaFloatBox(facts, model, b) == 1) {
            return;
        }
        int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
        int mode = nome.Wm.WmHorizontalTb(), dir = nome.Wm.WmLtr();
        if (el >= 0) {
            mode = wmOfEl.ContainsKey(el) ? wmOfEl[el] : 0;
            dir = dirOfEl.ContainsKey(el) ? dirOfEl[el] : 0;
        }
        nome.Port.Cells frags = nome.Port.NewCells();
        nome.Port.Cells links = nome.Port.NewCells();
        int f = nome.Round.RdIbLayout(frags, links, nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), boxes, boxKids,
            facts, model, nome.Port.NewCells(), nome.Port.NewCells(), lines, intr, heights, b, mode, dir);
        if (f < 0) {
            return;
        }
        int mt = nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmMarginBlockStart());
        int hgt = nome.Fragment.FrAt(frags, f, nome.Fragment.FfBlockSize()) + mt
            + nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmMarginBlockEnd());
        int bse = nome.Round.RdLastBaseline(frags, links, model, lastBase, f);
        int has = 1;
        if (bse < 0) {
            bse = 0;
            has = 0;
        } else {
            bse += mt;
        }
        int visible = 1;
        if (el >= 0) {
            foreach (string axis in new string[] {"overflow-x", "overflow-y"}) {
                string o = Value(el, axis).Trim();
                if (!(o == "") && o != "visible") {
                    visible = 0;
                }
            }
        }
        int at = b * nome.Linebox.LbStride();
        nome.Port.CellsSet(lmetrics, at, nome.Linebox.LbAtomicAscent(hgt, bse, has, visible));
        nome.Port.CellsSet(lmetrics, at + 1, nome.Linebox.LbAtomicDescent(hgt, bse, has, visible));
        nome.Port.CellsSet(lmetrics, at + 2, hgt);
    }

    public int TextPass(nome.Engine e, nome.Port.Cells facts,
                        nome.Port.Cells model, nome.Port.Cells lines,
                        nome.Port.Cells heights, nome.Port.Cells texts,
                        nome.Port.Cells runs, nome.Port.Cells uni, nome.Port.Cells atomics,
                        nome.Port.Cells intr, int inline, int dir) {
        BoxTree(e);
        int n = BoxCount(e);
        LinkRows = nome.Port.NewCells();
        // AND EVERY BOX'S INTRINSIC SIZES (D938); the Go host's comment has the rest.
        nome.Port.CellsDrop(intr, 0);
        for (int b = 0; b < n; b++) {
            nome.Port.CellsPush(intr, 0);
            nome.Port.CellsPush(intr, 0);
        }
        // EVERY BOX'S USED CONTENT WIDTH (D865), which a paragraph breaks to:
        // the box model holds the COMPUTED width, `auto` for most paragraphs.
        nome.Port.Cells widths = nome.Port.NewCells();
        for (int b = 0; b < n; b++) {
            nome.Port.CellsPush(widths, 0);
        }
        if (boxRoot >= 0) {
            nome.Blocklayout.BlContentInline(model, boxes, boxKids, boxRoot,
                inline, dir, widths);
        }
        // THE TEXT INDEX IS FILLED FOR EVERY BOX BEFORE THE LOOP, which is forced
        // by which box a row belongs to: a paragraph's row is filed under its TEXT
        // box, and a text box comes AFTER its paragraph in box order.
        for (int b = 0; b < n; b++) {
            nome.Port.CellsPush(texts, -1);
            nome.Port.CellsPush(texts, 0);
            nome.Port.CellsPush(texts, -1);
            nome.Port.CellsPush(texts, 0);
            nome.Port.CellsPush(texts, nome.Dlbuild.BgNone());
            nome.Port.CellsPush(texts, 0);
            nome.Port.CellsPush(texts, -1);
            // AND NO DECORATION STROKES (D904).
            nome.Port.CellsPush(texts, -1);
            nome.Port.CellsPush(texts, 0);
            nome.Port.CellsPush(texts, 0);
        }
        int measured = 0;
        // THE LINE-BOX METRICS, one `nome.linebox` row per box (D896); the Go
        // host's `lineMetrics` has the rest.
        FaceSet fset = MakeFaceSet();
        nome.Port.Cells lmetrics = LineMetrics(e, n, fset, model);
        nome.Port.Cells lbs = nome.Port.NewCells();
        // THE ARENA IS WIDENED FOR EVERY BOX FIRST, and FROM THE LAST BOX TO THE
        // FIRST (D944); the Go host's comments have the rest.
        nome.Port.Cells lastBase = nome.Port.NewCells();
        for (int b = 0; b < n; b++) {
            nome.Port.CellsPush(lines, 0);
            nome.Port.CellsPush(lines, 0);
            nome.Port.CellsPush(lastBase, -1);
        }
        // A BOX WITH NO ELEMENT IS ANONYMOUS (CSS 2.1 §9.2.1.1): the nearest
        // ancestor box's element is what every inherited property below is
        // asked of instead; `parent` is the same walk `PaintBoxes` makes.
        int[] parent = BoxParents(e);
        // AND EVERY INLINE'S `unicode-bidi` AND `direction` (bidi S4), two
        // cells a box, with every box's parent; see the Go host's `TextPass`.
        nome.Port.Cells bparents = nome.Port.NewCells(), ubidi = nome.Port.NewCells();
        nome.Para.PaMetricParents(boxes, boxKids, Nodes, bparents);
        for (int ub = 0; ub < n; ub++) {
            int kind = nome.Para.PaUbNormal(), rtl = 0;
            int uel = nome.Boxtree.BxAt(boxes, ub, nome.Boxtree.BfEl());
            if (uel >= 0 && nome.Boxtree.BxAt(boxes, ub, nome.Boxtree.BfOuter()) == nome.Display.OtInline()
                    && nome.Dom.NodeAt(Nodes, uel, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                switch (Value(uel, "unicode-bidi").Trim()) {
                    case "embed": kind = nome.Para.PaUbEmbed(); break;
                    case "isolate": kind = nome.Para.PaUbIsolate(); break;
                    case "bidi-override": kind = nome.Para.PaUbBidiOverride(); break;
                    case "isolate-override": kind = nome.Para.PaUbIsolateOverride(); break;
                    case "plaintext": kind = nome.Para.PaUbPlaintext(); break;
                    default: break;
                }
                if (Value(uel, "direction").Trim() == "rtl") {
                    rtl = 1;
                }
            }
            nome.Port.CellsPush(ubidi, kind);
            nome.Port.CellsPush(ubidi, rtl);
        }
        for (int b = n - 1; b >= -1; b--) {
            if (b + 1 < n) {
                InlineBlockMetrics(b + 1, facts, model, lines, heights, intr, lmetrics,
                    lastBase);
            }
            if (b < 0) {
                break;
            }
            if (nome.Para.PaContext(boxes, boxKids, facts, b) != 1) {
                continue;
            }
            // AND IT NEEDS A FONT: nome has no system font source (P2.23).
            if (FaceCount() == 0) {
                continue;
            }
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el < 0) {
                // THE BOX ITSELF HAS NO STYLE TO ASK, BUT IT STILL HAS TEXT
                // (found in D1005): every read below is an INHERITED
                // property, so the enclosing box's element is the right one
                // to ask; a NON-inherited one (background, padding, border)
                // is never reached through `el` and stays at its initial
                // value.
                el = AncestorEl(e, parent, b);
                if (el < 0) {
                    continue;
                }
            }
            int lh = LineHeightOf(el);
            if (lh <= 0) {
                // `normal` IS NOT A LENGTH -- CSS 10.8.1 makes it a factor of the
                // font's metrics, which wants the metrics arena this does not build.
                continue;
            }
            nome.Port.Cells cps = nome.Port.NewCells();
            nome.Port.Cells owner = nome.Port.NewCells();
            // AN EMPTY GATHER IS NOT SKIPPED HERE (D1019): `pa-settle` below
            // still has to say its lines do not count.
            nome.Para.PaGatherFloats(boxes, boxKids, facts, model, Nodes, Text, b, cps,
                    owner);
            // AND ITS WHITE SPACE IS COLLAPSED (D863), css-text-3 §4.1.1, EACH
            // CHARACTER BY ITS OWN INLINE'S `white-space` (D868).
            var modes = nome.Port.NewCells();
            for (int i = 0, last = -1, mode = 0; i < nome.Port.CellsLen(owner); i++) {
                int bx = nome.Port.CellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.PaOwnerEl(boxes, Nodes, bx);
                    mode = WhiteSpace(oe >= 0 ? oe : el);
                }
                nome.Port.CellsPush(modes, mode);
            }
            nome.Para.PaWhiteSpace(modes, cps, owner, nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells());
            // AND §9.4.2 DECIDES WHETHER ITS LINES COUNT (D1019).
            if (nome.Para.PaSettle(boxes, boxKids, facts, model, Nodes, cps, owner, b) == 0) {
                continue;
            }
            // AND `text-transform` (D890), each character by its own inline's.
            var tts = nome.Port.NewCells();
            for (int i = 0, last = -1, mode = 0; i < nome.Port.CellsLen(owner); i++) {
                int bx = nome.Port.CellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.PaOwnerEl(boxes, Nodes, bx);
                    mode = TextTransform(oe >= 0 ? oe : el);
                }
                nome.Port.CellsPush(tts, mode);
            }
            var tcps = nome.Port.NewCells();
            var towner = nome.Port.NewCells();
            nome.Casemap.CmTransform(tts, cps, owner, tcps, towner);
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
            nome.Port.Cells levels = nome.Port.NewCells();
            {
                int plevel = TextAlign(el)[1];
                int plain = 0, forced = 0;
                switch (Value(el, "unicode-bidi").Trim()) {
                    case "plaintext": plain = 1; break;
                    case "bidi-override":
                    case "isolate-override": forced = 1; break;
                    default: break;
                }
                // AND EACH INLINE'S OWN `unicode-bidi` (bidi S4), as virtual
                // explicit controls mapped back to the text.
                nome.Para.PaBidiLevelsInline(cps, owner, boxes, Nodes, bparents, ubidi,
                    b, plevel, plain, forced, levels,
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells());
                bool flat = true;
                for (int fi = 0; fi < nome.Port.CellsLen(levels) && flat; fi++) {
                    flat = nome.Port.CellsAt(levels, fi) == 0;
                }
                if (flat) {
                    nome.Port.CellsDrop(levels, 0);
                }
            }
            // AND EACH CHARACTER'S SCRIPT (script S2), Blink's itemizer over the
            // transformed text: `scripts` holds (end, ICU script) pairs, and a
            // shaping run ends at a script boundary as well as at a face or a
            // level one, so each run is shaped with ITS script's OpenType tag
            // -- Arabic as `arab`, which is what joins it.
            var scripts = nome.Port.NewCells();
            nome.Para.PaScriptRuns(cps, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), scripts);
            // EACH CHARACTER IN ITS OWN INLINE'S FACE (D898); the Go host's
            // comment has the rest.
            int pface = FaceOf(fset, el);
            var chface = nome.Port.NewCells();
            var boxFace = new System.Collections.Generic.Dictionary<int, int>();
            for (int i = 0, last = -1, cf = pface, fel = el; i < nome.Port.CellsLen(owner); i++) {
                int bx = nome.Port.CellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    cf = pface;
                    fel = el;
                    int oe = nome.Para.PaOwnerEl(boxes, Nodes, bx);
                    if (oe >= 0) {
                        cf = FaceOf(fset, oe);
                        fel = oe;
                    }
                    boxFace[bx] = cf;
                }
                // AND A CHARACTER ITS FACE CANNOT DRAW FALLS BACK (D915).
                int charFace = cf;
                int ccp = nome.Port.CellsAt(cps, i);
                if (ccp > 32 && !Covers(fset, cf, ccp)) {
                    int g = FaceDrawing(fset, fel, ccp);
                    if (g >= 0) charFace = g;
                }
                nome.Port.CellsPush(chface, charFace);
            }
            int fsize = FontSizeOf(el);
            // EACH CHARACTER AT ITS OWN INLINE'S `font-size` (D895).
            var sizes = nome.Port.NewCells();
            for (int i = 0, last = -1, sz = fsize; i < nome.Port.CellsLen(owner); i++) {
                int bx = nome.Port.CellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    sz = fsize;
                    int oe = nome.Para.PaOwnerEl(boxes, Nodes, bx);
                    if (oe >= 0) {
                        int v = FontSizeOf(oe);
                        if (v > 0) sz = v;
                    }
                }
                nome.Port.CellsPush(sizes, sz);
            }
            // THE SHAPER, once per run of one face (D898), each run joined by
            // `ShAppend` and scaled by its own face's em square into LAYOUT
            // UNITS; a face with no em square is not scaled.
            nome.Port.Cells buf = nome.Port.NewCells();
            nome.Port.Cells norm = nome.Port.NewCells();
            nome.Port.Cells work = nome.Port.NewCells();
            nome.Port.Cells plan = nome.Port.NewCells();
            nome.Port.Cells want = nome.Port.NewCells();
            nome.Shape.ShDefaultFeatures(want);
            var runPart = nome.Port.NewCells();
            var runCps = nome.Port.NewCells();
            int totalCps = nome.Port.CellsLen(cps);
            for (int rs = 0; rs < totalCps; ) {
                int rf = nome.Port.CellsAt(chface, rs);
                int re = rs;
                nome.Port.CellsDrop(runCps, 0);
                while (re < totalCps && nome.Port.CellsAt(chface, re) == rf) {
                    re++;
                }
                // AND OF ONE DIRECTION (bidi S3): a run at an odd level is
                // shaped right to left, which its GSUB and GPOS expect, and
                // kept in logical order (`ShShapeLogical`), its paired
                // brackets mirrored first (L4) -- HarfBuzz's own order.
                re = nome.Para.PaLevelRunEnd(levels, rs, re);
                // AND OF ONE SCRIPT (script S2), shaped with that script's tag;
                // joining sees only its own run (cross-run context is parked).
                re = nome.Para.PaScriptRunEnd(scripts, rs, re);
                int tag = nome.Script.ScTagDflt();
                for (int rk = 0; rk + 1 < nome.Port.CellsLen(scripts); rk += 2) {
                    if (nome.Port.CellsAt(scripts, rk) > rs) {
                        tag = nome.Script.ScOtTag(nome.Port.CellsAt(scripts, rk + 1));
                        break;
                    }
                }
                int rtlRun = 0;
                if (nome.Port.CellsLen(levels) > 0 && nome.Port.CellsAt(levels, rs) % 2 == 1) {
                    rtlRun = 1;
                    nome.Bidi.BdMirrorBrackets(cps, levels, rs, re, runCps);
                } else {
                    for (int rk = rs; rk < re; rk++) {
                        nome.Port.CellsPush(runCps, nome.Port.CellsAt(cps, rk));
                    }
                }
                nome.Shape.ShShapeLogical(FaceBytes(rf), runCps, tag, DfltTag, want,
                    runPart, norm, work, plan, rtlRun);
                int runDen = fsize > 0 ? int.Parse(FaceAt(rf)[1]) : 0;
                // AND EACH GLYPH CARRIES ITS FACE (D914).
                nome.Shape.ShAppend(buf, runPart, rs, sizes, runDen, rf);
                rs = re;
            }
            int upem = int.Parse(FaceAt(pface)[1]);
            // AND EACH ATOMIC INLINE'S OBJECT AS WIDE AS ITS MARGIN BOX (D927).
            nome.Port.Cells owidths = nome.Port.NewCells();
            for (int ob = 0; ob < n; ob++) {
                nome.Port.CellsPush(owidths, nome.Para.PaOuterInline(model, ob));
            }
            nome.Para.PaObjectWidths(cps, buf, owner, owidths);
            // AND AN INLINE FLOAT'S PLACEHOLDER NO ADVANCE AT ALL (P3.13
            // inline floats S3): it marks the float's anchor and takes no
            // room on the line -- the line is banded round the float instead.
            nome.Para.PaFloatObjects(cps, buf, owner, facts, model);
            // AND AN ABSPOS BOX'S PLACEHOLDER NO ADVANCE EITHER (P3.16): the
            // same shape as a float's -- its position is its STATIC-POSITION
            // anchor and not a glyph with room on the line.
            nome.Para.PaAbsObjects(cps, buf, owner, facts, model);
            // AND `letter-spacing` AND `word-spacing` (D891), into the advances.
            var letters = nome.Port.NewCells();
            var words = nome.Port.NewCells();
            for (int i = 0, last = -1, ls = 0, ws = 0; i < nome.Port.CellsLen(owner); i++) {
                int bx = nome.Port.CellsAt(owner, i);
                if (bx != last) {
                    last = bx;
                    int oe = nome.Para.PaOwnerEl(boxes, Nodes, bx);
                    int at = oe >= 0 ? oe : el;
                    ls = LengthIn(at, "letter-spacing", Value(at, "letter-spacing"));
                    ws = LengthIn(at, "word-spacing", Value(at, "word-spacing"));
                }
                nome.Port.CellsPush(letters, ls);
                nome.Port.CellsPush(words, ws);
            }
            nome.Para.PaSpacing(cps, buf, letters, words);
            int avail = nome.Port.CellsAt(widths, b);
            nome.Port.Cells outp = nome.Port.NewCells();
            // AND `text-indent` (D888): a length, or a percentage of the width.
            string tv = Value(el, "text-indent").Trim();
            int tp = nome.Sizing.SzPctOf(System.Text.Encoding.UTF8.GetBytes(tv));
            int indent = tv.Length == 0 ? 0 : tp != nome.Sizing.SzAuto()
                ? nome.Lu.LuScale(avail, tp, 6400) : LengthIn(el, "text-indent", tv);
            // AND `tab-size` (D905); the Go host has the rest.
            int tspace = nome.Para.PaSpaceAdvance(FaceBytes(pface), fsize, upem);
            int tabw = 0, half = 0;
            if (tspace > 0) {
                tabw = TabWidth(el, tspace);
                half = tspace / 2;
                nome.Para.PaTabs(cps, buf, tabw, half, indent);
            }
            // THE PARAGRAPH'S MIN- AND MAX-CONTENT WIDTHS (D938).
            {
                nome.Port.Cells imeas = nome.Port.NewCells();
                nome.Port.CellsSet(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMin(),
                    nome.Intrinsic.InParaMin(cps, buf, imeas));
                nome.Port.CellsSet(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMax(),
                    nome.Intrinsic.InParaMax(cps, buf, imeas));
                // AND ITS INLINE FLOATS (P3.13 inline floats S3), whose
                // placeholders measured nothing: the paragraph is at least as
                // wide as its widest float, and its widest line is its text
                // with every float beside it.
                int pmin = nome.Port.CellsAt(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMin());
                int pmax = nome.Port.CellsAt(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMax());
                for (int i = 0; i < nome.Port.CellsLen(cps); i++) {
                    int fb = nome.Port.CellsAt(owner, i);
                    if (nome.Port.CellsAt(cps, i) != nome.Para.PaObject()
                            || nome.Para.PaFloatBox(facts, model, fb) != 1) {
                        continue;
                    }
                    int fmin = nome.Intrinsic.InInner(boxes, boxKids, facts, model, intr, fb,
                        nome.Intrinsic.InMin());
                    int fmax = nome.Intrinsic.InInner(boxes, boxKids, facts, model, intr, fb,
                        nome.Intrinsic.InMax());
                    int omin = nome.Intrinsic.InOuter(model, fb, fmin);
                    if (omin > pmin) {
                        pmin = omin;
                    }
                    pmax += nome.Intrinsic.InOuter(model, fb, fmax);
                }
                nome.Port.CellsSet(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMin(), pmin);
                nome.Port.CellsSet(intr, b * nome.Intrinsic.InStride() + nome.Intrinsic.InMax(), pmax);
            }
            int count = nome.Para.PaLinesIndent(cps, buf, avail, outp, indent);
            // AND BESIDE A FLOAT (P3.13 S4): the previous round's bands for this
            // paragraph, in its content box, and where there are any the lines
            // are broken against them -- each line its own room and its own
            // start (`PaLinesBand`), a line that fits beside no float moved
            // down past it. `lh` is the height each line is ASSUMED to be when
            // its band is asked, the paragraph's own `line-height`. Hyphenation
            // and the tab re-measure are the un-banded breaker's and are not
            // asked of a banded paragraph.
            var flts = nome.Port.NewCells();
            var spots = nome.Port.NewCells();
            bool banded = Bands != null
                && nome.Round.RdParaFlts(Bands, b, TextAlign(el)[1], avail, flts) > 0;
            if (banded) {
                // THE BANDS ARE PHYSICAL; `RdParaFlts` mirrors them, side and
                // extents, by the paragraph's own direction (D1018).
                count = nome.Para.PaLinesBand(cps, buf, avail, outp, indent, flts, spots, 0, lh);
            }
            // AND `hyphens` (D894); the Go host's comment has the rest.
            var hflags = nome.Port.NewCells();
            int hglyph = -1, hyw = 0;
            int hmode = HyphensMode(el);
            if (hmode != nome.Lines.LnHyManual() && !banded) {
                var hyps = nome.Port.NewCells();
                if (hmode == nome.Lines.LnHyAuto() && EnglishAt(el)) {
                    nome.Lines.LnHyphens(cps, nome.Port.NewCells(), nome.Port.NewCells(),
                        nome.Port.NewCells(), hyps, 2, 3, hmode);
                    byte[] hface = FaceBytes(pface);
                    hglyph = nome.Para.PaHyphenGlyph(hface);
                    int hs = FontSizeOf(el);
                    if (hs > 0) hyw = nome.Para.PaHyphenAdvance(hface, hglyph, hs, upem);
                }
                count = nome.Para.PaLinesHyphenated(cps, buf, avail, hyps, hyw, hmode,
                    nome.Port.NewCells(), outp, hflags, indent);
            }
            // AND A TAB ON A WRAPPED LINE (D936); see the Go host.
            if (tabw > 0 && !banded && nome.Para.PaRetab(cps, buf, outp, tabw, half, indent) > 0
                    && hmode == nome.Lines.LnHyManual()) {
                count = nome.Para.PaLinesIndent(cps, buf, avail, outp, indent);
                nome.Para.PaRetab(cps, buf, outp, tabw, half, indent);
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
            int prtl = TextAlign(el)[1];
            {
                int prev = 0, acc = 0;
                for (int i = 0; i < count; i++) {
                    bandAvail[i] = avail;
                    if (!banded) {
                        continue;
                    }
                    int top0 = nome.Lines.LnSpotTop(spots, i);
                    drop[i] = top0 - prev;
                    acc += drop[i];
                    cum[i] = acc;
                    prev = top0 + lh;
                    bandAvail[i] = nome.Para.PaBandAvail(flts, spots, i, lh, avail);
                    bandStart[i] = nome.Lines.LnSpotInline(spots, i);
                    if (prtl == 1) {
                        bandStart[i] = avail - bandStart[i] - bandAvail[i];
                    }
                }
            }
            // AND NO LETTER SPACING AT A LINE'S END (D909).
            nome.Para.PaTrimSpacing(cps, buf, letters, outp);
            // AND WHERE EACH INLINE FLOAT IS ANCHORED (P3.13 inline floats
            // S3), AND EACH ABSPOS BOX (P3.16): the line its placeholder
            // fell on, paragraph-wide as `lines` and `heights` count them,
            // and the advance before it there -- the first line's
            // `text-indent` included, which `PaAnchorBefore` leaves to its
            // caller. REWRITTEN EVERY PASS, as `autoBlock` is: a banded pass
            // moves the placeholder, and the float or abspos box follows it
            // next round.
            for (int i = 0; i < nome.Port.CellsLen(cps); i++) {
                int fb = nome.Port.CellsAt(owner, i);
                if (nome.Port.CellsAt(cps, i) != nome.Para.PaObject()
                        || (nome.Para.PaFloatBox(facts, model, fb) != 1
                            && nome.Para.PaAbsBox(facts, model, fb) != 1)) {
                    continue;
                }
                int aline = nome.Para.PaAnchorLine(outp, i);
                int before = nome.Para.PaAnchorBefore(buf, outp, i);
                if (aline == 0) {
                    before += indent;
                }
                nome.Blocklayout.BmSetAnchor(model, fb, aline, before);
            }
            // AND WHERE EACH ATOMIC INLINE LANDED ON ITS LINE (D927). BESIDE A
            // FLOAT (P3.13), in the line's own band, exactly as the glyphs are.
            {
                int[] ata = TextAlign(el);
                nome.Port.Cells bsCells = nome.Port.NewCells();
                nome.Port.Cells baCells = nome.Port.NewCells();
                nome.Port.Cells cumCells = nome.Port.NewCells();
                for (int i = 0; i < count; i++) {
                    nome.Port.CellsPush(bsCells, bandStart[i]);
                    nome.Port.CellsPush(baCells, bandAvail[i]);
                    nome.Port.CellsPush(cumCells, cum[i]);
                }
                // IN VISUAL ORDER (bidi S3), so a box lands where `PaRunOfV`
                // leaves room for it.
                nome.Para.PaPlaceAtomicsV(cps, buf, outp, owner, lmetrics, boxes, model, b,
                    nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmEdgesInlineStart()),
                    nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmEdgesBlockStart()),
                    ata[0], ata[1], avail, indent, bsCells, baCells, cumCells, levels,
                    nome.Port.NewCells(), nome.Port.NewCells(), lbs,
                    nome.Port.NewCells(), atomics);
            }
            nome.Port.CellsSet(lines, b * nome.Blocklayout.BlLinesStride(), count);
            nome.Port.CellsSet(lines, b * nome.Blocklayout.BlLinesStride() + 1,
                nome.Port.CellsLen(heights));
            // EACH LINE'S OWN HEIGHT (D896).
            int total = 0;
            for (int i = 0; i < count; i++) {
                int hi = nome.Para.PaCountedHeight(outp, owner, lmetrics, b, i, lbs, facts) + drop[i];
                nome.Port.CellsPush(heights, hi);
                total += hi;
            }
            // AND WHERE ITS LAST LINE'S BASELINE IS (D944).
            if (count > 0) {
                nome.Port.CellsSet(lastBase, b, nome.Para.PaLineTopOf(outp, owner, lmetrics, b, lbs, count - 1)
                    + nome.Para.PaBoxBaselineOf(outp, owner, lmetrics, b, count - 1, b, lbs) + cum[count - 1]);
                // AND BOTH INTO THE MODEL (D968).
                nome.Blocklayout.BmSetBaselines(model, b,
                    nome.Para.PaLineTopOf(outp, owner, lmetrics, b, lbs, 0)
                        + nome.Para.PaBoxBaselineOf(outp, owner, lmetrics, b, 0, b, lbs) + cum[0],
                    nome.Port.CellsAt(lastBase, b));
            }
            // AND THE PARAGRAPH'S FULL HEIGHT GOES INTO THE BOX MODEL, which is
            // what `BlParaSize` says the caller must do. WITHOUT IT A PARAGRAPH
            // CANNOT BREAK: a child is laid out with NO room first and the parent
            // re-lays it with the room LEFT only when `BlTaller` says it does not
            // fit, so a paragraph measuring nought always fits.
            //
            // ONLY WHEN THE HEIGHT IS AUTO (CSS 10.6.3).
            // AND AGAIN ON A LATER PASS (P3.13 S4) for a paragraph whose height
            // was `auto` before the first one wrote it: a banded paragraph has
            // more lines than it had, and the first pass's answer is not the
            // author's.
            if (nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmBlockSize())
                    == nome.Sizing.SzAuto() || AutoBlock.Contains(b)) {
                AutoBlock.Add(b);
                nome.Port.CellsSet(model, b * nome.Blocklayout.BmStride()
                    + nome.Blocklayout.BmBlockSize(), total);
            }
            // AND THE GLYPH RUNS, one per line -- the last thing the TEXT stage
            // owes a backend. The positions are relative to the BOX and not the
            // page, because this stage runs once and a box may land on any page.
            // AND WHAT EACH GLYPH STANDS FOR -- 9.10.3's ToUnicode.
            nome.Para.PaUnicodeFaced(cps, buf, uni);
            long gotColour = ColourOf(el, "color");
            if (gotColour != NoColour) {
                byte[] face = FaceBytes(pface);
                int[] ta = TextAlign(el);
                int ascent = nome.Lu.LuScale(nome.Metrics.HheaAscender(face),
                    fsize, upem);
                int descent = nome.Lu.LuScale(-nome.Metrics.HheaDescender(face),
                    fsize, upem);
                int x0 = nome.Blocklayout.BmAt(model, b,
                    nome.Blocklayout.BmEdgesInlineStart());
                int y0 = nome.Blocklayout.BmAt(model, b,
                    nome.Blocklayout.BmEdgesBlockStart());
                int above = nome.Linebox.LbAbove(lh, ascent, descent);
                // ONE ROW PER TEXT BOX (D893): each holds, per line, only the
                // glyphs its characters own, in its own colour; a hidden text
                // box files none (D889). The Go host's comment has the rest.
                nome.Port.Cells run = nome.Port.NewCells();
                // EACH LINE'S GLYPHS IN VISUAL ORDER (bidi S3), L2 over the
                // line's drawn slice -- once a line, and read by every text box.
                var vis = new nome.Port.Cells[count];
                var glevels = nome.Port.NewCells();
                for (int i = 0; i < count; i++) {
                    vis[i] = nome.Port.NewCells();
                    nome.Para.PaVisualGlyphs(buf, cps, outp, i, levels, glevels, vis[i]);
                }
                var seen = new System.Collections.Generic.HashSet<int>();
                for (int k = 0; k < nome.Port.CellsLen(owner); k++) {
                    int tb = nome.Port.CellsAt(owner, k);
                    if (!seen.Add(tb)) continue;
                    int tel = BoxAt(e, tb, nome.Boxtree.BfEl());
                    if (tel < 0 || nome.Dom.NodeAt(Nodes, tel, nome.Dom.NfKind()) != nome.Dom.NkText()
                            || Hidden(tel)) continue;
                    long tcolour = gotColour;
                    int pe = nome.Dom.NodeAt(Nodes, tel, nome.Dom.NfParent());
                    if (pe >= 0) {
                        long cc = ColourOf(pe, "color");
                        if (cc != NoColour) tcolour = cc;
                    }
                    int tsize = fsize;
                    if (pe >= 0) {
                        int v = FontSizeOf(pe);
                        if (v > 0) tsize = v;
                    }
                    // AND ITS DECORATIONS (D904); the Go host has the rest.
                    var decs = DecorationsOf(tel);
                    int dfi = boxFace.TryGetValue(tb, out int dface0) ? dface0 : 0;
                    byte[] dface = FaceBytes(dfi);
                    int dupem = int.Parse(FaceAt(dfi)[1]);
                    var strokes = nome.Port.NewCells();
                    var dext = nome.Port.NewCells();
                    nome.Port.Cells lext = nome.Port.NewCells();
                    int at = nome.Port.CellsLen(runs);
                    for (int i = 0; i < count; i++) {
                        // AND WHERE ON ITS LINE IT STARTS, `text-align` (D866).
                        // BESIDE A FLOAT (S4), in the line's own band.
                        int lx = x0 + bandStart[i]
                            + nome.Para.PaLineOffset(cps, outp, i, ta[0], ta[1], bandAvail[i], indent);
                        // EACH LINE'S OWN TOP AND BASELINE (D896).
                        int ly = y0 + nome.Para.PaLineTopOf(outp, owner, lmetrics, b, lbs, i)
                            // AND THE TEXT BOX'S OWN BASELINE ON IT (D900).
                            + nome.Para.PaBoxBaselineOf(outp, owner, lmetrics, b, i, tb, lbs)
                            + cum[i];
                        int lstretch = nome.Para.PaLineStretch(cps, outp, i, ta[0], bandAvail[i], indent);
                        int ng = nome.Para.PaRunOfV(cps, buf, outp, owner, tb, i, lx, ly, lstretch,
                            vis[i], run);
                        // AND WHERE A LINK'S TEXT IS (D956); the Go host has the
                        // rest. ONE RECTANGLE A VISUAL PIECE (bidi S5), not one
                        // across whatever a reorder put between two of its own.
                        int link = LinkOf(tel, el);
                        if (link >= 0) {
                            int np = nome.Para.PaRunPiecesV(cps, buf, outp, owner, tb, i, lx,
                                lstretch, vis[i], lext);
                            int asc = nome.Para.PaMetricAt(lmetrics, tb, 0);
                            int desc = nome.Para.PaMetricAt(lmetrics, tb, 1);
                            for (int pi = 0; pi < np; pi++) {
                                int lo = nome.Port.CellsAt(lext, pi * 2),
                                    hi = nome.Port.CellsAt(lext, pi * 2 + 1);
                                foreach (int v in new int[] {link, b, lo, ly - asc, hi - lo, asc + desc}) {
                                    nome.Port.CellsPush(LinkRows, v);
                                }
                            }
                        }
                        // AND A DECORATION'S STROKE, the same reason.
                        if (decs.Count > 0) {
                            int np = nome.Para.PaRunPiecesV(cps, buf, outp, owner, tb, i, lx,
                                lstretch, vis[i], dext);
                            for (int pi = 0; pi < np; pi++) {
                                int lo = nome.Port.CellsAt(dext, pi * 2),
                                    hi = nome.Port.CellsAt(dext, pi * 2 + 1);
                                foreach (int[] dec in decs) {
                                    PushStrokes(strokes, dec, dface, dupem, tsize, lo, hi, ly);
                                }
                            }
                        }
                        // THE HYPHEN IS THE LAST CHARACTER'S BOX'S (D894).
                        if (i < nome.Port.CellsLen(hflags) && nome.Port.CellsAt(hflags, i) == 1
                                && hglyph >= 0) {
                            int end = nome.Lines.LnLineEnd(outp, i);
                            if (end > 0 && nome.Port.CellsAt(owner, end - 1) == tb) {
                                // IN THE FACE IT WAS FOUND IN (D914).
                                nome.Port.CellsPush(run, hglyph + (pface + 1) * nome.Shape.ShFaceUnit());
                                nome.Port.CellsPush(run, lx + nome.Lines.LnLineWidth(outp, i) - hyw);
                                nome.Port.CellsPush(run, ly);
                                ng++;
                            }
                        }
                        nome.Port.CellsPush(runs, ng);
                        for (int c = 0; c < nome.Port.CellsLen(run); c++) {
                            nome.Port.CellsPush(runs, nome.Port.CellsAt(run, c));
                        }
                    }
                    int row = tb * nome.Dlbuild.TxStride();
                    nome.Port.CellsSet(texts, row, at);
                    nome.Port.CellsSet(texts, row + 1, count);
                    // AND ITS OWN FACE (D898), the `/Fn` its glyphs are drawn in.
                    nome.Port.CellsSet(texts, row + 2,
                        boxFace.TryGetValue(tb, out int tface) ? tface : 0);
                    nome.Port.CellsSet(texts, row + 3, tsize);
                    nome.Port.CellsSet(texts, row + 4, nome.Displaylist.DlSrgb());
                    nome.Port.CellsSet(texts, row + 5, (int) tcolour);
                    nome.Port.CellsSet(texts, row + 6, b);
                    // AND ITS STROKES AFTER ITS RUNS (D904).
                    nome.Port.CellsSet(texts, row + 7, -1);
                    nome.Port.CellsSet(texts, row + 8, 0);
                    int sk = nome.Port.CellsLen(strokes);
                    if (sk > 0) {
                        nome.Port.CellsSet(texts, row + 7, nome.Port.CellsLen(runs));
                        nome.Port.CellsSet(texts, row + 8, sk / nome.Dlbuild.DkStride());
                        nome.Port.CellsSet(texts, row + 9, 0);
                        for (int c = 0; c < sk; c++) {
                            nome.Port.CellsPush(runs, nome.Port.CellsAt(strokes, c));
                        }
                    }
                }
            }
            measured++;
        }
        return measured;
    }

    /// <summary>The distance between tab stops (D905); see the Go host's
    /// `tabWidth`.</summary>
    private int TabWidth(int el, int space) {
        string v = Value(el, "tab-size").Trim();
        int per = space + LengthIn(el, "letter-spacing", Value(el, "letter-spacing"))
            + LengthIn(el, "word-spacing", Value(el, "word-spacing"));
        if (double.TryParse(v, System.Globalization.NumberStyles.Float,
                System.Globalization.CultureInfo.InvariantCulture, out double n)) {
            return (int) System.Math.Floor(n * per + 0.5);
        }
        return LengthIn(el, "tab-size", v);
    }

    // The three `text-decoration-line` values that draw, as bits (D904).
    private const int DecoUnder = 1, DecoOver = 2, DecoThrough = 4;

    /// <summary>Every decorating box a text node is inside, innermost first, as
    /// {lines, colour, thickness or -1, double} (D904, D917); see the Go
    /// host's `decorationsOf`.</summary>
    private System.Collections.Generic.List<int[]> DecorationsOf(int text) {
        var outs = new System.Collections.Generic.List<int[]>();
        for (int el = nome.Dom.NodeAt(Nodes, text, nome.Dom.NfParent()); el >= 0;
             el = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent())) {
            if (nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) continue;
            int lines = 0;
            foreach (string w in Value(el, "text-decoration-line").Split(
                         (char[]) null, System.StringSplitOptions.RemoveEmptyEntries)) {
                if (w == "underline") lines |= DecoUnder;
                if (w == "overline") lines |= DecoOver;
                if (w == "line-through") lines |= DecoThrough;
            }
            if (lines == 0) continue;
            int colour = 0;
            long c = ColourOf(el, "text-decoration-color");
            if (c == NoColour) c = ColourOf(el, "color");
            if (c != NoColour) colour = (int) c;
            int thick = -1;
            string t = Value(el, "text-decoration-thickness").Trim();
            if (t.Length > 0 && t != "auto" && t != "from-font") {
                int v = LengthIn(el, "text-decoration-thickness", t);
                if (v > 0) thick = v;
            }
            // AND THE STYLE (D933); see the Go host.
            string st = Value(el, "text-decoration-style").Trim();
            int dbl = st == "double" ? 1 : 0;
            int style = 0;
            if (st == "dotted") style = nome.Dlbuild.DkDotted();
            if (st == "dashed") style = nome.Dlbuild.DkDashed();
            if (st == "wavy") style = nome.Dlbuild.DkWavy();
            outs.Add(new int[] {lines, colour, thick, dbl, style});
        }
        return outs;
    }

    /// <summary>One decorator's strokes on one line (D904, D917); see the Go
    /// host's `pushStrokes`.</summary>
    private static void PushStrokes(nome.Port.Cells strokes, int[] dec, byte[] face, int upem,
                                    int size, int lo, int hi, int y) {
        if (upem <= 0 || hi <= lo) return;
        int th = dec[2];
        if (th <= 0) th = nome.Lu.LuScale(nome.Metrics.UnderlineThickness(face), size, upem);
        if (th <= 0) th = size / 16;
        if (th <= 0) th = 1;
        int xh = size / 2;
        int x = nome.Metrics.XHeight(face);
        if (x > 0) xh = nome.Lu.LuScale(x, size, upem);
        bool dbl = dec[3] == 1;
        if ((dec[0] & DecoUnder) != 0) {
            int top = y + nome.Lu.LuScale(-nome.Metrics.UnderlinePosition(face), size, upem);
            PushStroke(strokes, nome.Dlbuild.DkBeneath(), lo, hi, th, top, dec[1], dec[4]);
            if (dbl) PushStroke(strokes, nome.Dlbuild.DkBeneath(), lo, hi, th, top + 2 * th, dec[1], dec[4]);
        }
        if ((dec[0] & DecoOver) != 0) {
            int top = y - nome.Lu.LuScale(nome.Metrics.HheaAscender(face), size, upem);
            PushStroke(strokes, nome.Dlbuild.DkBeneath(), lo, hi, th, top, dec[1], dec[4]);
            if (dbl) PushStroke(strokes, nome.Dlbuild.DkBeneath(), lo, hi, th, top - 2 * th, dec[1], dec[4]);
        }
        if ((dec[0] & DecoThrough) != 0) {
            // THE FONT'S OWN STRIKEOUT (D933), where it has one.
            int sth = th;
            int top = y - xh / 2 - th / 2;
            int sp = nome.Metrics.StrikeoutPosition(face);
            if (sp > 0) {
                if (dec[2] <= 0) {
                    int sz = nome.Lu.LuScale(nome.Metrics.StrikeoutSize(face), size, upem);
                    if (sz > 0) sth = sz;
                }
                top = y - nome.Lu.LuScale(sp, size, upem);
            }
            if (dbl) {
                PushStroke(strokes, nome.Dlbuild.DkThrough(), lo, hi, sth, top - sth, dec[1], dec[4]);
                PushStroke(strokes, nome.Dlbuild.DkThrough(), lo, hi, sth, top + sth, dec[1], dec[4]);
            } else {
                PushStroke(strokes, nome.Dlbuild.DkThrough(), lo, hi, sth, top, dec[1], dec[4]);
            }
        }
    }

    private static void PushStroke(nome.Port.Cells strokes, int kind, int lo, int hi, int th,
                                   int top, int colour, int style) {
        foreach (int v in new int[] {kind, lo, top, hi - lo, th, colour, style}) nome.Port.CellsPush(strokes, v);
    }

    /// <summary>The one text box among a box's descendants, or -1 for none or
    /// more than one.</summary>
    ///
    /// A DESCENDANT AND NOT A CHILD, because an inline box is transparent to a
    /// line. AND MORE THAN ONE IS -1 RATHER THAN THE FIRST: the runs cover the
    /// whole paragraph, so filing them under one of several text boxes would draw
    /// the paragraph once per box.
    private int FirstTextBox(int box) {
        // `pa-first-text` (D861): the paragraph's runs go under its FIRST text
        // box, so a paragraph of several draws once rather than not at all.
        return nome.Para.PaFirstText(boxes, boxKids, Nodes, box);
    }

    // `Round`'s out-of-flow rows (P3.16), one per fixed and per absolute box, and
    // `posn`; the Go host's `positionedRows` has the rest.
    // One inset as `Round` wants it: `PoAuto` for `auto` and for a percentage.
    private int Inset(int el, string prop) {
        string v = Value(el, prop).Trim();
        if (v == "" || v == "auto" || v.Contains("%")) {
            return nome.Positioned.PoAuto();
        }
        return LengthIn(el, prop, v);
    }

    internal void PositionedRows(nome.Port.Cells fixedRows, nome.Port.Cells absRows,
                                 nome.Port.Cells posn, nome.Port.Cells rel,
                                 nome.Port.Cells relpct) {
        int n = nome.Boxtree.BxCount(boxes);
        nome.Port.CellsDrop(fixedRows, 0);
        nome.Port.CellsDrop(absRows, 0);
        nome.Port.CellsDrop(posn, 0);
        nome.Port.CellsDrop(rel, 0);
        nome.Port.CellsDrop(relpct, 0);
        for (int b = 0; b < n; b++) {
            int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
            string pos = el >= 0 ? Value(el, "position").Trim() : "";
            bool positioned = pos == "relative" || pos == "absolute" || pos == "fixed"
                || pos == "sticky";
            nome.Port.CellsPush(posn, positioned ? 1 : 0);
            // AND THE §9.4.3 SHIFT (D940); the Go host's comment has the rest.
            int dx = 0, dy = 0, stops = 0;
            if (pos == "relative") {
                int flip = (dirOfEl.ContainsKey(el) ? dirOfEl[el] : 0) == nome.Wm.WmRtl() ? 1 : 0;
                dx = nome.Round.RdRelOffset(Inset(el, "left"), Inset(el, "right"), flip);
                dy = nome.Round.RdRelOffset(Inset(el, "top"), Inset(el, "bottom"), 0);
                // AND THE PERCENTAGES (D966); the Go host's comment has the rest.
                nome.Port.CellsPush(relpct, flip);
                foreach (string side in new[] {"left", "right", "top", "bottom"}) {
                    nome.Port.CellsPush(relpct, Inset(el, side));
                }
                foreach (string side in new[] {"left", "right", "top", "bottom"}) {
                    string pv = Value(el, side).Trim();
                    nome.Port.CellsPush(relpct, pv.Contains("%")
                        ? nome.Sizing.SzPctOf(System.Text.Encoding.UTF8.GetBytes(pv))
                        : nome.Sizing.SzAuto());
                }
            } else {
                nome.Port.CellsPush(relpct, 0);
                for (int k = 0; k < 4; k++) {
                    nome.Port.CellsPush(relpct, nome.Positioned.PoAuto());
                }
                for (int k = 0; k < 4; k++) {
                    nome.Port.CellsPush(relpct, nome.Sizing.SzAuto());
                }
            }
            if (pos == "fixed") {
                stops = 1;
            }
            nome.Port.CellsPush(rel, dx);
            nome.Port.CellsPush(rel, dy);
            nome.Port.CellsPush(rel, stops);
            if (pos != "absolute" && pos != "fixed") {
                continue;
            }
            nome.Port.Cells into = pos == "absolute" ? absRows : fixedRows;
            int mode = wmOfEl.ContainsKey(el) ? wmOfEl[el] : 0;
            // PHYSICAL, NOT THE BOX'S OWN DIRECTION (found at D1009):
            // `left`/`right`/`top`/`bottom` are physical CSS properties, and
            // `rd-fx-one`'s ladder expects these four cells physical always
            // -- only the over-constrained/auto resolution is direction-
            // aware, and that reads the CONTAINING BLOCK's direction
            // (`rd-fx-dir`, D997), not this box's own. `WmLtr()` here picks
            // the direction-invariant column of the physical table; the
            // block-start/-end pair never varies by direction in that
            // table, so this is a no-op for them.
            nome.Port.CellsPush(into, b);
            var props = new System.Collections.Generic.List<string>();
            foreach (int term in new int[] {nome.Wm.LgInlineStart(), nome.Wm.LgInlineEnd(),
                    nome.Wm.LgBlockStart(), nome.Wm.LgBlockEnd()}) {
                string prop = SideName(nome.Wm.WmPhysical(term, mode, nome.Wm.WmLtr()));
                props.Add(prop);
                nome.Port.CellsPush(into, Inset(el, prop));
            }
            nome.Port.CellsPush(into, 0);
            nome.Port.CellsPush(into, 0);
            // AND EACH INSET'S PERCENTAGE (D943).
            foreach (string prop in props) {
                nome.Port.CellsPush(into, nome.Sizing.SzPctOf(
                    System.Text.Encoding.UTF8.GetBytes(Value(el, prop).Trim())));
            }
            // AND `rd-fx-dir` (P3.16 RTL): a default `RdStatics` overwrites
            // from the box's own parent once there is a fragment to read.
            nome.Port.CellsPush(into, nome.Wm.WmLtr());
        }
    }

    // Where a `#name` link lands (D957); the Go host's `placementOfID`.
    internal int PlacementOfId(nome.Port.Cells placed, string name) {
        if (name == "") {
            return -1;
        }
        int n = nome.Boxtree.BxCount(boxes);
        int target = -1;
        for (int b = 0; b < n && target < 0; b++) {
            int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
            if (el >= 0 && nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) == nome.Dom.NkElement()
                    && Attr(el, "id") == name) {
                target = el;
            }
        }
        for (int el = target; el >= 0; el = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent())) {
            for (int b = 0; b < n; b++) {
                if (nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl()) == el) {
                    int q = nome.Round.RdFirstPlacement(placed, b);
                    if (q >= 0) {
                        return q;
                    }
                }
            }
        }
        return -1;
    }

    // The `<a href>` a text node is inside (D956); the Go host's `linkOf`.
    private int LinkOf(int tel, int stop) {
        for (int el = nome.Dom.NodeAt(Nodes, tel, nome.Dom.NfParent()); el >= 0;
                el = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent())) {
            if (nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) {
                return -1;
            }
            string href = Attr(el, "href").Trim();
            if (TagName(el) == "a" && !(href == "")) {
                return el;
            }
            if (el == stop) {
                return -1;
            }
        }
        return -1;
    }

    // One `grid-*-start`/`-end` value as `tgLine` reads it (D951).
    private int GridLine(int el, string prop) {
        string v = Value(el, prop).Trim();
        if (v == "") {
            return 0;
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(v);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        return nome.Gridtemplate.TgLine(b, toks, 0, nome.Port.CellsLen(toks) / 3,
            gridNames, gridText, prop.EndsWith("-end") ? 1 : 0);
    }

    // The document's line-name arenas (D991); the Go host's `gridIdents`.
    private readonly nome.Port.Cells gridNames = nome.Port.NewCells();
    private readonly nome.Port.Cells gridText = nome.Port.NewCells();

    // Every grid container's column tracks (D951); the Go host's `gridColumns`.
    internal nome.Port.Cells GridColumns() {
        nome.Port.Cells outc = nome.Port.NewCells();
        int n = nome.Boxtree.BxCount(boxes);
        for (int b = 0; b < n; b++) {
            if (nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfInner()) != nome.Display.ItGrid()) {
                continue;
            }
            int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
            if (el < 0) {
                continue;
            }
            // THE ROWS TOO (D973), under the key `-1 - b`; the Go host's
            // comment has the rest.
            for (int which = 0; which < 4; which++) {
            string prop = which == 0 ? "grid-template-columns" : which == 1 ? "grid-template-rows"
                : which == 2 ? "grid-auto-rows" : "grid-auto-columns";
            int key = which == 0 ? b : which == 1 ? -1 - b : which == 2 ? -1000000 - b : -2000000 - b;
            string v = Value(el, prop).Trim();
            if (v == "" || v == "none") {
                continue;
            }
            byte[] bs = System.Text.Encoding.UTF8.GetBytes(v);
            nome.Port.Cells toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, bs);
            nome.Port.Cells ctx = nome.Port.NewCells();
            nome.Cssvalues.CtxFill(ctx, FontSizeOf(WriterOf(el, prop)),
                Cfg.RootFontSize, 0, 0, 0, 0, Cfg.ViewportWidth, Cfg.ViewportHeight, 0);
            nome.Gridtemplate.TgEmit(bs, toks, 0, nome.Port.CellsLen(toks) / 3, ctx, key,
                gridNames, gridText, outc, nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells());
            }
            // AND `grid-template-areas` (D992); the Go host's comment.
            string av = Value(el, "grid-template-areas").Trim();
            if (av != "" && av != "none") {
                byte[] abs = System.Text.Encoding.UTF8.GetBytes(av);
                nome.Port.Cells atoks = nome.Port.NewCells();
                nome.Csstokens.CssTokenize(atoks, abs);
                nome.Gridtemplate.TgAreas(abs, atoks, 0, nome.Port.CellsLen(atoks) / 3, b,
                    gridNames, gridText, outc, nome.Port.NewCells(), nome.Port.NewCells());
            }
        }
        return outc;
    }

    // One box's flex cells (D946); the Go host's `flexCells` has the rest.
    private int flexNum(int el, string prop, int def) {
        string v = Value(el, prop).Trim();
        if (v == "") {
            return def;
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(v);
        return nome.Cssvalues.NumberValue(b, 0, b.Length) / 1000;
    }

    private void FlexCells(int el, int row, nome.Port.Cells model) {
        int basis = nome.Sizing.SzAuto();
        string v = Value(el, "flex-basis").Trim();
        if (v == "" || v == "auto" || v == "content") {
        } else if (v.Contains("%")) {
            // A PERCENTAGE IS THE CONTAINER'S (D962), so layout resolves it.
            nome.Blocklayout.BmSetBasisPct(model, row,
                nome.Sizing.SzPctOf(System.Text.Encoding.UTF8.GetBytes(v)));
        } else {
            basis = LengthIn(el, "flex-basis", v);
        }
        string align = Value(el, "align-self").Trim();
        if (align == "" || align == "auto") {
            align = "stretch";
            int p = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
            if (p >= 0 && nome.Dom.NodeAt(Nodes, p, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                align = Value(p, "align-items").Trim();
            }
        }
        int a = nome.Flexcross.CaStretch();
        if (align == "flex-start" || align == "start" || align == "self-start") {
            a = nome.Flexcross.CaFlexStart();
        } else if (align == "flex-end" || align == "end" || align == "self-end") {
            a = nome.Flexcross.CaFlexEnd();
        } else if (align == "center") {
            a = nome.Flexcross.CaCenter();
        } else if (align == "baseline" || align == "first baseline" || align == "last baseline") {
            a = nome.Flexcross.CaBaseline();
        }
        nome.Blocklayout.BmSetFlexItem(model, row, flexNum(el, "flex-grow", 0),
            flexNum(el, "flex-shrink", 1000), basis, a);
        string fd = Value(el, "flex-direction").Trim();
        int dir = 0;
        if (fd == "row-reverse") {
            dir = 1;
        } else if (fd == "column") {
            dir = 2;
        } else if (fd == "column-reverse") {
            dir = 3;
        }
        string jc = Value(el, "justify-content").Trim();
        int justify = nome.Flexmain.MnFlexStart();
        if (jc == "flex-end" || jc == "end" || jc == "right") {
            justify = nome.Flexmain.MnFlexEnd();
        } else if (jc == "center") {
            justify = nome.Flexmain.MnCenter();
        } else if (jc == "space-between") {
            justify = nome.Flexmain.MnSpaceBetween();
        } else if (jc == "space-around") {
            justify = nome.Flexmain.MnSpaceAround();
        } else if (jc == "space-evenly") {
            justify = nome.Flexmain.MnSpaceEvenly();
        }
        // THE MAIN AXIS'S GAP (D948); the Go host's comment has the rest.
        string gapProp = dir >= 2 ? "row-gap" : "column-gap";
        int gap = 0;
        string g = Value(el, gapProp).Trim();
        if (!(g == "") && !(g == "normal") && !(g.Contains("%"))) {
            gap = LengthIn(el, gapProp, g);
        }
        nome.Blocklayout.BmSetFlexBox(model, row, dir, justify, gap);
        // AND `flex-wrap` (D949); the Go host's comment has the rest.
        string fw = Value(el, "flex-wrap").Trim();
        int wrap = fw == "wrap" ? 1 : (fw == "wrap-reverse" ? 2 : 0);
        string crossProp = dir >= 2 ? "column-gap" : "row-gap";
        int cgap = 0;
        string cg = Value(el, crossProp).Trim();
        if (!(cg == "") && !(cg == "normal") && !(cg.Contains("%"))) {
            cgap = LengthIn(el, crossProp, cg);
        }
        nome.Blocklayout.BmSetFlexWrap(model, row, wrap, cgap);
        // AND `align-content` (D960); the Go host's comment has the rest.
        int ac;
        switch (Value(el, "align-content").Trim()) {
            case "flex-start": case "start": ac = nome.Flexcross.CaFlexStart(); break;
            case "flex-end": case "end": ac = nome.Flexcross.CaFlexEnd(); break;
            case "center": ac = nome.Flexcross.CaCenter(); break;
            case "space-between": ac = nome.Flexcross.CaSpaceBetween(); break;
            case "space-around": ac = nome.Flexcross.CaSpaceAround(); break;
            case "space-evenly": ac = nome.Flexcross.CaSpaceEvenly(); break;
            default: ac = nome.Flexcross.CaStretch(); break;
        }
        nome.Blocklayout.BmSetAlignContent(model, row, ac);
    }

    // MulticolCells writes one box's multicol cells (D1005, P4.8 S3) and
    // answers whether it is a multicol container; the Go host's
    // `multicolCells` has the rest.
    private bool MulticolCells(int el, int inner, int outer, int row, nome.Port.Cells model) {
        if (inner != nome.Display.ItFlow() && inner != nome.Display.ItFlowRoot()) {
            return false;
        }
        if (inner == nome.Display.ItFlow() && outer == nome.Display.OtInline()) {
            return false;
        }
        int width = nome.Multicol.MuAuto();
        string v = Value(el, "column-width").Trim();
        if (v != "" && v != "auto" && !v.Contains("%")) {
            int w = LengthIn(el, "column-width", v);
            if (w >= 0) {
                width = w;
            }
        }
        int count = nome.Multicol.MuAuto();
        v = Value(el, "column-count").Trim();
        if (v != "" && v != "auto") {
            if (int.TryParse(v, out int c) && c >= 1) {
                count = c;
            }
        }
        if (nome.Multicol.MuIsMulticol(width, count) == 0) {
            return false;
        }
        int gap = LengthIn(el, "column-gap", "1em");
        v = Value(el, "column-gap").Trim();
        if (v != "" && v != "normal") {
            gap = 0;
            if (!v.Contains("%")) {
                gap = LengthIn(el, "column-gap", v);
            }
        }
        int fill = nome.Pagecol.PcBalanceLast();
        switch (Value(el, "column-fill").Trim()) {
            case "auto": fill = nome.Pagecol.PcAuto(); break;
            case "balance-all": fill = nome.Pagecol.PcBalanceAll(); break;
        }
        nome.Blocklayout.BmSetMulticol(model, row, width, count, gap, fill);
        return true;
    }

    private static string SideName(int px) {
        if (px == nome.Wm.PxTop()) return "top";
        if (px == nome.Wm.PxRight()) return "right";
        if (px == nome.Wm.PxBottom()) return "bottom";
        return "left";
    }

    /// <summary>One side of margin, border or padding in LayoutUnits. `border` is
    /// `border-&lt;side&gt;-width`, the one whose longhand is not the property plus
    /// the side.</summary>
    private int EdgeLu(int el, string which, int term, int mode, int used) {
        string side = SideName(nome.Wm.WmPhysical(term, mode, used));
        if (which == "border") {
            return BorderWidth(el, side);
        }
        string prop = which + "-" + side;
        // AN `auto` MARGIN IS `sz-auto` AND NOT NOUGHT (D886).
        if (which == "margin" && Value(el, prop).Trim() == "auto") {
            return nome.Sizing.SzAuto();
        }
        // A PERCENTAGE IS LAYOUT'S, and a `calc()` holding one is its length
        // here (D907); the Go host has the rest.
        string ev = Value(el, prop);
        if (ev.Contains("%")) {
            var split = LengthSplit(el, prop, ev);
            return split == null ? 0 : split[1];
        }
        return LengthIn(el, prop, ev);
    }

    /// <summary>A property's percentage and what a `calc()` adds to it
    /// (D907); see the Go host's `pctOrSplit`.</summary>
    private int[] PctOrSplit(int el, string prop) {
        string v = Value(el, prop).Trim();
        int p = nome.Sizing.SzPctOf(System.Text.Encoding.UTF8.GetBytes(v));
        if (p != nome.Sizing.SzAuto()) return new int[] {p, 0};
        if (!v.Contains("%")) return null;
        return LengthSplit(el, prop, v);
    }

    /// <summary>`width` or `height` in LayoutUnits, or `sz-auto`. A PERCENTAGE IS
    /// `sz-auto` HERE: it resolves against the containing block's size, which is
    /// layout's to know, so the caller hands it to `bm-set-pct` (D877).</summary>
    private int SizeLu(int el, string prop) {
        string v = Value(el, prop).Trim();
        // ANY PERCENTAGE, bare or inside a `calc()` (D906).
        if (v.Length == 0 || v == "auto" || v.Contains("%")) {
            return nome.Sizing.SzAuto();
        }
        return LengthIn(el, prop, v);
    }

    private int LengthLu(string text) {
        return LengthWith(LengthContext(), text);
    }

    // `LengthLu` in a context the caller built (D902).
    private int LengthWith(nome.Port.Cells ctx, string text) {
        string t = text.Trim();
        if (t.Length == 0) {
            return 0;
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(t);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        nome.Port.Cells prog = nome.Port.NewCells();
        nome.Port.Cells ops = nome.Port.NewCells();
        nome.Port.Cells stack = nome.Port.NewCells();
        if (nome.Cssvalues.AbsLength(prog, ops, stack, ctx, b, toks,
                0, nome.Port.CellsLen(toks)) != nome.Cssvalues.EvLength()) {
            return 0;
        }
        return nome.Cssvalues.MathValue(stack);
    }

    /// <summary>The box arena, for `Engine.Project`.</summary>
    internal nome.Port.Cells BoxesArena() { return boxes; }

    /// <summary>`nome.blocklayout`'s `brk` arena, six cells a box (D887); see the
    /// Go host.</summary>
    internal void BreakValues(nome.Port.Cells outc) {
        nome.Port.CellsDrop(outc, 0);
        int n = nome.Boxtree.BxCount(boxes);
        // THE LEGACY `page-break-*` ARE EXPANDED INTO THESE (D937).
        string[] props = {"break-before", "break-after", "break-inside"};
        int[] parent = new int[System.Math.Max(n, 0)];
        for (int p = 0; p < parent.Length; p++) parent[p] = -1;
        for (int p = 0; p < n; p++) {
            int pc = nome.Boxtree.BxAt(boxes, p, nome.Boxtree.BfCount());
            for (int k = 0; k < pc; k++) {
                int kid = nome.Boxtree.BxKid(boxes, boxKids, p, k);
                if (kid >= 0 && kid < n) {
                    parent[kid] = p;
                }
            }
        }
        for (int b = 0; b < n; b++) {
            int el = nome.Boxtree.BxAt(boxes, b, nome.Boxtree.BfEl());
            if (el < 0 || nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) {
                // BUT `orphans` AND `widows` ARE INHERITED (D1016): an
                // anonymous block's are its nearest styled ancestor's.
                int[] ow = {2, 2};
                if (el < 0) {
                    int a = b;
                    while (a >= 0 && nome.Boxtree.BxAt(boxes, a, nome.Boxtree.BfEl()) < 0) {
                        a = parent[a];
                    }
                    if (a >= 0) {
                        int ae = nome.Boxtree.BxAt(boxes, a, nome.Boxtree.BfEl());
                        if (nome.Dom.NodeAt(Nodes, ae, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                            string[] ip = {"orphans", "widows"};
                            for (int i = 0; i < 2; i++) {
                                int ik;
                                if (!int.TryParse(Value(ae, ip[i]).Trim(), out ik) || ik < 1) ik = 2;
                                ow[i] = ik;
                            }
                        }
                    }
                }
                int[] row = {nome.Breaks.BkAuto(), nome.Breaks.BkAuto(), nome.Breaks.BkAuto(),
                    ow[0], ow[1], nome.Breaks.BkSlice()};
                foreach (int v in row) nome.Port.CellsPush(outc, v);
                continue;
            }
            foreach (string p in props) {
                int v = nome.Breaks.BkValueOf(System.Text.Encoding.UTF8.GetBytes(Value(el, p)));
                nome.Port.CellsPush(outc, v);
            }
            foreach (string prop in new[] {"orphans", "widows"}) {
                int k;
                if (!int.TryParse(Value(el, prop).Trim(), out k) || k < 1) k = 2;
                nome.Port.CellsPush(outc, k);
            }
            nome.Port.CellsPush(outc, Value(el, "box-decoration-break").Trim() == "clone"
                ? nome.Breaks.BkClone() : nome.Breaks.BkSlice());
        }
    }

    /// <summary>And the kid arena beside it.</summary>
    internal nome.Port.Cells BoxKidsArena() { return boxKids; }

    /// <summary>`nome.paint`'s box arena from the box tree -- six cells a box,
    /// in tree order. Answers how many boxes it wrote.</summary>
    ///
    /// THE INDEX IS THE BOX TREE'S, and that is why this is one method rather
    /// than three: `PaOrder` answers steps naming a PAINT-ARENA index, and
    /// `DbPage` looks that index up in the placement record and in the colour
    /// arena, both indexed by BOX. The three agree only because one row goes in
    /// per box, in box order, and nothing here may skip one.
    ///
    /// AND THE PARENT IS DERIVED RATHER THAN READ, because the box tree carries
    /// none: `BfFirst` and `BfCount` address a contiguous run of children, so one
    /// walk over the runs finds every parent. The root's is -1.
    private int[] BoxParents(nome.Engine e) {
        int n = BoxCount(e);
        int[] parent = new int[n > 0 ? n : 0];
        for (int i = 0; i < parent.Length; i++) {
            parent[i] = -1;
        }
        for (int b = 0; b < n; b++) {
            int kids = BoxAt(e, b, nome.Boxtree.BfCount());
            for (int k = 0; k < kids; k++) {
                int kid = BoxKid(e, b, k);
                if (kid >= 0 && kid < n) {
                    parent[kid] = b;
                }
            }
        }
        return parent;
    }

    /// <summary>The element of the nearest ancestor box that has one -- CSS
    /// 2.1 §9.2.1.1: an anonymous box (`BfEl` -1) is not itself styled, so
    /// every INHERITED property it is asked for reads as the enclosing
    /// non-anonymous box's computed value, which this walk finds. A box that
    /// already has an element answers it unchanged.</summary>
    private int AncestorEl(nome.Engine e, int[] parent, int b) {
        while (b >= 0) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el >= 0) {
                return el;
            }
            b = parent[b];
        }
        return -1;
    }

    public int PaintBoxes(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        int[] parent = BoxParents(e);
        nome.Port.CellsDrop(outp, 0);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            int kind = nome.Paint.PaBlock();
            // AN INLINE FLOAT PAINTS AS THE BLOCK §9.7 MAKES IT (P3.13 inline
            // floats S3): the box tree keeps it outer-inline only to anchor
            // it, and `PaInline` would paint its background in its
            // paragraph's line boxes as well as at step 5, and its text in
            // its parent's lines.
            if (BoxAt(e, b, nome.Boxtree.BfOuter()) == nome.Display.OtInline()
                    && !Floats(el)) {
                kind = nome.Paint.PaInline();
            }
            // AND A REPLACED ELEMENT IS `PaReplaced`, WHICH IS THE OTHER HALF OF
            // WHAT MAKES A CONTENT STEP EXIST: Appendix E's step 6 has two
            // branches and the kind chooses between them.
            if (el >= 0 && ImageOf(el)[2] == 1) {
                kind = kind == nome.Paint.PaInline()
                    ? nome.Paint.PaInlineReplaced() : nome.Paint.PaReplaced();
            }
            // AND A TEXT BOX IS `PaText`, WHICH IS WHAT MAKES A CONTENT STEP
            // EXIST: Appendix E's step 6 emits `PaContent` for each TEXT box in a
            // block's line boxes. `BfEl` holds the NODE for a text box.
            if (el >= 0 && nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind())
                    == nome.Dom.NkText()) {
                kind = nome.Paint.PaText();
            }
            // AN ANONYMOUS BOX HAS NO STYLE TO ASK, so it is an in-flow block
            // that makes no stacking context -- which is what it IS rather than a
            // default: a box the document did not ask for was not positioned.
            int posed = 0, zauto = 1, z = 0, floats = 0;
            if (el >= 0) {
                string pos = Value(el, "position").Trim();
                if (pos == "relative" || pos == "absolute" || pos == "fixed"
                        || pos == "sticky") {
                    posed = 1;
                }
                string f = Value(el, "float").Trim();
                if (f == "left" || f == "right") {
                    floats = 1;
                }
                // `z-index: auto` IS THE INITIAL VALUE and an integer is the only
                // other thing it can be, so anything that does not parse as one
                // is `auto`.
                string zi = Value(el, "z-index").Trim();
                int parsed;
                if (zi.Length > 0 && zi != "auto"
                        && int.TryParse(zi, out parsed)) {
                    z = parsed;
                    zauto = 0;
                }
                // AND `opacity` BELOW ONE MAKES A STACKING CONTEXT (D918).
                if (OpacityOf(el) < 255) {
                    int bits = nome.Paint.PaTrOpacity();
                    posed = nome.Paint.PaAsPositioned(posed, bits);
                    z = nome.Paint.PaAsZ(z, zauto, bits);
                    zauto = nome.Paint.PaAsZAuto(zauto, bits);
                }
            }
            nome.Port.CellsPush(outp, parent[b]);
            nome.Port.CellsPush(outp, kind);
            nome.Port.CellsPush(outp, posed);
            nome.Port.CellsPush(outp, zauto);
            nome.Port.CellsPush(outp, z);
            nome.Port.CellsPush(outp, floats);
        }
        return n;
    }

    /// <summary>`nome.dlbuild`'s colour arena -- two cells a box, the colour
    /// space and the word -- from the cascade. Answers how many boxes it
    /// wrote.</summary>
    ///
    /// THE HOST READS THE DECLARATIONS AND kin DOES THE ARITHMETIC (D208): no kin
    /// module can ask the cascade, so the producer takes an arena and this fills
    /// it -- the same division the box model and the adjoining facts use.
    ///
    /// A BOX WITH NO BACKGROUND IS `BgNone` AND NOT A TRANSPARENT ONE. The
    /// initial value of `background-color` IS `transparent`, so a cascade that
    /// answered it is a box that declared nothing, and an alpha of nought becomes
    /// `BgNone`: a fill nobody can see is a command nobody needs. AND A COLOUR
    /// THAT IS NOT sRGB IS `BgNone` too, which is `CkSpace` doing its job --
    /// `lab(50 -20 0)` has no r, g and b until P5.7's conversions land.
    /// <summary>Whether an element's box paints nothing -- `visibility: hidden`
    /// or `collapse` (D889). Inherited, so a text node answers for its
    /// parent.</summary>
    private bool Hidden(int el) {
        if (el < 0) return false;
        int at = el;
        if (nome.Dom.NodeAt(Nodes, at, nome.Dom.NfKind()) == nome.Dom.NkText()) {
            at = nome.Dom.NodeAt(Nodes, at, nome.Dom.NfParent());
            if (at < 0) return false;
        }
        string v = Value(at, "visibility").Trim();
        return v == "hidden" || v == "collapse";
    }

    public int Backgrounds(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        nome.Port.CellsDrop(outp, 0);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            int space = nome.Dlbuild.BgNone();
            int word = 0;
            if (el >= 0 && !Hidden(el)) {
                long got = ColourOf(el, "background-color");
                if (got != NoColour) {
                    space = nome.Displaylist.DlSrgb();
                    word = (int) got;
                }
            }
            nome.Port.CellsPush(outp, space);
            nome.Port.CellsPush(outp, word);
            // AND THE BOX'S `opacity` AS AN ALPHA (D918).
            nome.Port.CellsPush(outp, el >= 0 ? OpacityOf(el) : 255);
            // AND `background-clip` AND THE FOUR PADDINGS (D925); see the Go
            // host's `Backgrounds`.
            int clipBox = nome.Clip.CpBorder();
            int[] pads = new int[4];
            if (el >= 0 && !Hidden(el)
                    && nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                clipBox = BoxCode(Value(el, "background-clip"), nome.Clip.CpBorder());
                string[] sides = {"top", "right", "bottom", "left"};
                for (int i = 0; i < 4; i++) {
                    pads[i] = PaddingOf(el, sides[i]);
                }
            }
            nome.Port.CellsPush(outp, clipBox);
            foreach (int p in pads) {
                nome.Port.CellsPush(outp, p);
            }
        }
        return n;
    }

    /// <summary>One `&lt;visual-box&gt;` keyword as `nome.clip`'s code (D925);
    /// see the Go host's `boxCode`.</summary>
    internal static int BoxCode(string text, int absent) {
        string[] parts = text.Split(',');
        switch (parts[parts.Length - 1].Trim()) {
            case "border-box": return nome.Clip.CpBorder();
            case "padding-box": return nome.Clip.CpPadding();
            case "content-box": return nome.Clip.CpContent();
            default: return absent;
        }
    }

    /// <summary>One side's padding, a percentage's length part only (D925);
    /// see the Go host's `paddingOf`.</summary>
    private int PaddingOf(int el, string side) {
        string prop = "padding-" + side;
        string v = Value(el, prop);
        if (v.Contains("%")) {
            int[] split = LengthSplit(el, prop, v);
            return split == null ? 0 : split[1];
        }
        return LengthIn(el, prop, v);
    }

    /// <summary>An element's `opacity` as an alpha from 0 to 255 (D918); see
    /// the Go host's `opacityOf`.</summary>
    internal int OpacityOf(int el) {
        if (el < 0 || nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) return 255;
        string v = Value(el, "opacity").Trim();
        double scale = 1.0;
        if (v.EndsWith("%")) {
            v = v.Substring(0, v.Length - 1).Trim();
            scale = 0.01;
        }
        if (!double.TryParse(v, System.Globalization.NumberStyles.Float,
                System.Globalization.CultureInfo.InvariantCulture, out double f)) {
            return 255;
        }
        f = System.Math.Max(0.0, System.Math.Min(1.0, f * scale));
        return (int) System.Math.Floor(f * 255 + 0.5);
    }

    /// <summary>`NoColour` is outside the range of a 32-bit word, which is how
    /// `ColourOf` says `none` without a second return value.</summary>
    private const long NoColour = 1L << 40;

    /// <summary>`nome.dlbuild`'s image arena -- sixteen cells a box -- from the
    /// resolved images and the cascade. Answers how many boxes it wrote.</summary>
    ///
    /// A REPLACED ELEMENT'S CONTENT AND NOT A BACKGROUND IMAGE: `PaBgImage` is a
    /// LATTICE, and whether a tape carries one command per tile or gains a tiling
    /// command of its own is a decision nothing has forced yet.
    ///
    /// THE ID IS ONE PER ELEMENT WITH AN IMAGE, IN BOX ORDER, and two elements
    /// given one file get two ids -- a stated boundary. A writer embeds one stream
    /// per id, so folding them is worth doing, and `SameImage` is the question to
    /// ask; the fold belongs with the writer, which has the stream table.
    public int Images(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        int next = 0;
        nome.Port.CellsDrop(outp, 0);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            int[] nat = el >= 0 ? ImageOf(el) : new int[] {0, 0, 0};
            // A HIDDEN IMAGE KEEPS ITS ID and draws nothing (D889).
            if (nat[2] != 0 && Hidden(el)) {
                next++;
                nat = new int[] {0, 0, 0};
            }
            if (nat[2] == 0) {
                nome.Port.CellsPush(outp, -1);
                for (int c = 1; c < nome.Dlbuild.ImStride(); c++) {
                    nome.Port.CellsPush(outp, 0);
                }
                continue;
            }
            int id = next;
            next++;
            // THE NATURAL SIZE IS IN CSS PIXELS AND THE ARENA IS IN LAYOUT UNITS.
            int nwLu = nome.Lu.LuFromPx(nat[0]);
            int nhLu = nome.Lu.LuFromPx(nat[1]);
            int fit = ObjectFit(Value(el, "object-fit"));
            int[] hx = PositionHalf(el, "object-position", 0);
            int[] hy = PositionHalf(el, "object-position", 1);
            nome.Port.CellsPush(outp, id);
            nome.Port.CellsPush(outp, nwLu);
            nome.Port.CellsPush(outp, nhLu);
            nome.Port.CellsPush(outp, nwLu);
            nome.Port.CellsPush(outp, nhLu);
            nome.Port.CellsPush(outp, fit);
            nome.Port.CellsPush(outp, hx[0]);
            nome.Port.CellsPush(outp, hx[1]);
            nome.Port.CellsPush(outp, hx[2]);
            nome.Port.CellsPush(outp, hy[0]);
            nome.Port.CellsPush(outp, hy[1]);
            nome.Port.CellsPush(outp, hy[2]);
        }
        return n;
    }

    /// <summary>Every element a box shows a picture for, in box order -- the
    /// order `Images` assigns ids in, so the nth entry is image id n.</summary>
    ///
    /// ONE LIST FOR BOTH CALLERS: the display list names a picture by id and the
    /// file writes its bytes by id.
    internal System.Collections.Generic.List<int> ImageElements(nome.Engine e) {
        int n = BoxCount(e);
        var outl = new System.Collections.Generic.List<int>();
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el >= 0 && ImageOf(el)[2] == 1) {
                outl.Add(el);
            }
        }
        return outl;
    }

    /// <summary>An element's replaced picture, or null.</summary>
    internal nome.Image PictureOf(int el) {
        if (!images.ContainsKey(el) || images[el].Kind.Length == 0) {
            return null;
        }
        return images[el];
    }

    /// <summary>An element's first `background-image` picture, or null -- the
    /// key `ImageIn` reads.</summary>
    /// <summary>One image layer of `background-image` (D930); see the Go
    /// host's `bgLayer`.</summary>
    internal sealed class BgLayer {
        internal int Layer;
        internal nome.Image Image;
        internal int Nw, Nh;
    }

    /// <summary>Every layer of `background-image` with a picture, top first
    /// (D930).</summary>
    internal System.Collections.Generic.List<BgLayer> BgLayers(int el) {
        var outl = new System.Collections.Generic.List<BgLayer>();
        int row = PropRow("background-image");
        if (row == NO_ROW) {
            return outl;
        }
        var items = ListItems(Value(el, "background-image"));
        int m = 0;
        for (int k = 0; k < items.Count; k++) {
            string item = items[k];
            if (!item.Contains("url(") && !item.Contains("image-set(")) {
                continue;
            }
            int[] nat = ImageIn(el, "background-image", m);
            string key = Key(el, row, m, 0);
            if (nat[2] != 0 && cssImages.ContainsKey(key)) {
                outl.Add(new BgLayer { Layer = k, Image = cssImages[key], Nw = nat[0], Nh = nat[1] });
            }
            m++;
        }
        return outl;
    }

    /// <summary>A comma-separated value's items at the TOP LEVEL (D930); see
    /// the Go host's `listItems`.</summary>
    internal static System.Collections.Generic.List<string> ListItems(string text) {
        var outl = new System.Collections.Generic.List<string>();
        int depth = 0, start = 0;
        char quote = '\0';
        for (int i = 0; i < text.Length; i++) {
            char c = text[i];
            if (quote != '\0') {
                if (c == quote) quote = '\0';
            } else if (c == '"' || c == '\'') {
                quote = c;
            } else if (c == '(') {
                depth++;
            } else if (c == ')') {
                if (depth > 0) depth--;
            } else if (c == ',' && depth == 0) {
                outl.Add(text.Substring(start, i - start).Trim());
                start = i + 1;
            }
        }
        outl.Add(text.Substring(start).Trim());
        return outl;
    }

    /// <summary>A list's item for layer `k`, a short list repeated (D930).</summary>
    internal static string LayerItem(System.Collections.Generic.List<string> items, int k) {
        return items.Count == 0 ? "" : items[k % items.Count];
    }

    /// <summary>Every element a box paints a background image for, in box
    /// order -- the order `Lattices` assigns tile ids in.</summary>
    internal System.Collections.Generic.List<int> BgImageElements(nome.Engine e) {
        int n = BoxCount(e);
        var outl = new System.Collections.Generic.List<int>();
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el >= 0 && BgLayers(el).Count > 0) {
                outl.Add(el);
            }
        }
        return outl;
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

    /// <summary>One `object-fit` keyword as `nome.objectfit`'s code. ANYTHING
    /// UNRECOGNISED IS `fill`, the initial value.</summary>
    private static int ObjectFit(string text) {
        switch (text.Trim()) {
            case "contain": return nome.Objectfit.OfContain();
            case "cover": return nome.Objectfit.OfCover();
            case "none": return nome.Objectfit.OfNone();
            case "scale-down": return nome.Objectfit.OfScaleDown();
            default: return nome.Objectfit.OfFill();
        }
    }

    /// <summary>One axis of an `object-position` as `BgOffset`'s triple: from the
    /// far edge, a length, and a percentage in `BgWhole` units.</summary>
    ///
    /// `50% 50%` IS THE INITIAL VALUE, which is why an unreadable one is a HALF
    /// and not a nought: a picture nobody positioned is centred. Only the
    /// two-value form is read -- the three- and four-value forms are what the
    /// `far` cell exists for and a stated gap.
    private int[] PositionHalf(int el, string property, int axis) {
        return PositionAxes(el, property)[axis];
    }

    private static bool PosHoriz(string t) { return t == "left" || t == "right"; }
    private static bool PosVert(string t) { return t == "top" || t == "bottom"; }
    private static bool PosKw(string t) { return PosHoriz(t) || PosVert(t) || t == "center"; }

    private int[] PosOff(int el, string property, string t) {
        if (t.EndsWith("%")) {
            double v; if (double.TryParse(t.Substring(0, t.Length - 1), System.Globalization.NumberStyles.Float, System.Globalization.CultureInfo.InvariantCulture, out v)) return new int[] {0, (int) (v * nome.Background.BgWhole() / 100)}; return new int[] {0, 0};
        }
        return new int[] {LengthIn(el, property, t), 0};
    }

    private int[] PosAxis(int el, string property, string k, string o) {
        int half = nome.Background.BgWhole() / 2;
        if (k == "center") return new int[] {0, 0, half};
        if (PosHoriz(k) || PosVert(k)) {
            int far = k == "right" || k == "bottom" ? 1 : 0;
            if (o.Length == 0) return new int[] {far, 0, 0};
            int[] lp = PosOff(el, property, o);
            return new int[] {far, lp[0], lp[1]};
        }
        int[] lq = PosOff(el, property, k);
        return new int[] {0, lq[0], lq[1]};
    }

    /** css-backgrounds-3 §2.6's `<bg-position>`, both axes (D928); see the Go host's `positionAxes`. */
    private int[][] PositionAxes(int el, string property) {
        return PositionAxesOf(el, property, LayerItem(ListItems(Value(el, property)), 0));
    }

    /// <summary>`PositionAxes` over one layer's item of the list (D930).</summary>
    private int[][] PositionAxesOf(int el, string property, string text) {
        int half = nome.Background.BgWhole() / 2;
        string[] parts = text.Split((char[]) null, System.StringSplitOptions.RemoveEmptyEntries);
        int[][] centre = new int[][] {new int[] {0, 0, half}, new int[] {0, 0, half}};
        if (parts.Length == 0) return centre;
        if (parts.Length == 1) {
            if (PosVert(parts[0])) return new int[][] {new int[] {0, 0, half}, PosAxis(el, property, parts[0], "")};
            return new int[][] {PosAxis(el, property, parts[0], ""), new int[] {0, 0, half}};
        }
        if (parts.Length == 2) {
            string a = parts[0], b = parts[1];
            if (PosKw(a) && PosKw(b) && (PosVert(a) || PosHoriz(b))) {
                string t = a; a = b; b = t;
            }
            return new int[][] {PosAxis(el, property, a, ""), PosAxis(el, property, b, "")};
        }
        // THREE OR FOUR: each keyword takes the offset after it, if one follows.
        string xk = "", xo = "", yk = "", yo = "";
        var centres = new System.Collections.Generic.List<string>();
        for (int i = 0; i < parts.Length; i++) {
            string kk = parts[i], o = "";
            if (i + 1 < parts.Length && !PosKw(parts[i + 1])) {
                o = parts[i + 1];
                i++;
            }
            if (PosHoriz(kk)) { xk = kk; xo = o; }
            else if (PosVert(kk)) { yk = kk; yo = o; }
            else centres.Add(kk);
        }
        foreach (string c in centres) {
            if (xk.Length == 0) xk = c;
            else if (yk.Length == 0) yk = c;
        }
        if (xk.Length == 0 || yk.Length == 0) return centre;
        return new int[][] {PosAxis(el, property, xk, xo), PosAxis(el, property, yk, yo)};
    }

    /// <summary>`nome.dlbuild`'s background-image arena -- eleven cells a box --
    /// by calling `BgLayer` once per box. Answers how many boxes it
    /// wrote.</summary>
    ///
    /// THE ARITHMETIC IS `BgLayer`'s AND THE CALL IS THIS ONE'S: it takes eighteen
    /// numbers out of the cascade, so a producer that took all of them would be
    /// asking the cascade through an arena.
    ///
    /// ONE LAYER AND NOT §2.1's LIST, which is a stated leaf.
    public int Lattices(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        int next = 0;
        nome.Port.CellsDrop(outp, 0);
        // THE LAYERS UNDER EACH BOX'S TOP ONE (D930); see the Go host.
        var under = new System.Collections.Generic.List<int[]>();
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            var layers = el >= 0 ? BgLayers(el) : new System.Collections.Generic.List<BgLayer>();
            if (layers.Count == 0) {
                nome.Port.CellsPush(outp, -1);
                for (int c = 1; c < nome.Dlbuild.BiStride(); c++) {
                    nome.Port.CellsPush(outp, 0);
                }
                continue;
            }
            var sizes = ListItems(Value(el, "background-size"));
            var repeats = ListItems(Value(el, "background-repeat"));
            var positions = ListItems(Value(el, "background-position"));
            var origins = ListItems(Value(el, "background-origin"));
            var clips = ListItems(Value(el, "background-clip"));
            for (int j = 0; j < layers.Count; j++) {
                BgLayer ly = layers[j];
                int id = next;
                next++;
                int k = ly.Layer;
                int nwLu = nome.Lu.LuFromPx(ly.Nw);
                int nhLu = nome.Lu.LuFromPx(ly.Nh);
                int[] sz0 = BgSizeHalf(el, LayerItem(sizes, k), 0);
                int[] sz1 = BgSizeHalf(el, LayerItem(sizes, k), 1);
                string repeat = LayerItem(repeats, k);
                int rx = BgRepeatHalf(repeat, 0);
                int ry = BgRepeatHalf(repeat, 1);
                int[][] pos = PositionAxesOf(el, "background-position", LayerItem(positions, k));
                int link = 0;
                if (j + 1 < layers.Count) {
                    link = n + under.Count + 1;
                    if (j > 0) link++;
                }
                int[] row = {id, nwLu, nhLu, nwLu, nhLu, sz0[0], sz0[1], sz1[0],
                    sz1[1], rx, ry, pos[0][0], pos[0][1], pos[0][2], pos[1][0],
                    pos[1][1], pos[1][2],
                    BoxCode(LayerItem(origins, k), nome.Clip.CpPadding()),
                    BoxCode(LayerItem(clips, k), nome.Clip.CpBorder()), link};
                if (j == 0) {
                    foreach (int v in row) nome.Port.CellsPush(outp, v);
                } else {
                    under.Add(row);
                }
            }
        }
        foreach (int[] row in under) {
            foreach (int v in row) nome.Port.CellsPush(outp, v);
        }
        return n;
    }

    /// <summary>One axis of `background-size` as `BgLayer`'s kind and value.
    /// `auto auto` is the initial value, and `cover`/`contain` answer for BOTH
    /// axes.</summary>
    private int[] BgSizeHalf(int el, string text, int axis) {
        string t = text.Trim();
        if (t == "cover") {
            return new int[] {nome.Background.BgCover(), 0};
        }
        if (t == "contain") {
            return new int[] {nome.Background.BgContain(), 0};
        }
        string[] parts = t.Split((char[]) null,
            System.StringSplitOptions.RemoveEmptyEntries);
        if (parts.Length == 0) {
            return new int[] {nome.Background.BgAuto(), 0};
        }
        // ONE VALUE SIZES THE FIRST AXIS AND LEAVES THE SECOND `auto` (2.9).
        if (parts.Length == 1 && axis == 1) {
            return new int[] {nome.Background.BgAuto(), 0};
        }
        int at = parts.Length == 1 ? 0 : axis;
        if (at >= parts.Length) {
            return new int[] {nome.Background.BgAuto(), 0};
        }
        string p = parts[at];
        if (p == "auto") {
            return new int[] {nome.Background.BgAuto(), 0};
        }
        if (p.EndsWith("%")) {
            double v;
            if (double.TryParse(p.Substring(0, p.Length - 1),
                    System.Globalization.NumberStyles.Float,
                    System.Globalization.CultureInfo.InvariantCulture, out v)) {
                return new int[] {nome.Background.BgPercent(),
                    (int) (v * nome.Background.BgWhole() / 100)};
            }
            return new int[] {nome.Background.BgAuto(), 0};
        }
        return new int[] {nome.Background.BgLength(), LengthIn(el, "background-size", p)};
    }

    /// <summary>One axis of `background-repeat`. `repeat` is the initial value,
    /// and `repeat-x`/`repeat-y` are the two-value form written as one
    /// word.</summary>
    private static int BgRepeatHalf(string text, int axis) {
        string t = text.Trim();
        if (t == "repeat-x") {
            return axis == 0 ? nome.Background.BgRepeat()
                             : nome.Background.BgNoRepeat();
        }
        if (t == "repeat-y") {
            return axis == 0 ? nome.Background.BgNoRepeat()
                             : nome.Background.BgRepeat();
        }
        string[] parts = t.Split((char[]) null,
            System.StringSplitOptions.RemoveEmptyEntries);
        if (parts.Length == 0) {
            return nome.Background.BgRepeat();
        }
        int at = parts.Length == 1 ? 0 : axis;
        if (at >= parts.Length) {
            return nome.Background.BgRepeat();
        }
        switch (parts[at]) {
            case "no-repeat": return nome.Background.BgNoRepeat();
            case "space": return nome.Background.BgSpace();
            case "round": return nome.Background.BgRound();
            default: return nome.Background.BgRepeat();
        }
    }

    /// <summary>`nome.dlbuild`'s border arena -- four sides a box and four cells
    /// a side, the width, the style, the colour space and the word -- from the
    /// cascade. Answers how many boxes it wrote.</summary>
    ///
    /// THE SIDES ARE PHYSICAL AND NOT LOGICAL, which is the opposite of what
    /// `LayoutFacts` asks for and is the one thing to get right here: block
    /// layout wants `border-block-start`, because it ADDS an edge along an axis,
    /// and a painter wants `border-top`, because `BdSide`'s trapezium is a shape
    /// on the page whose corners are cut by the sides that touch them.
    ///
    /// AND A STYLE OF `none` OR `hidden` ZEROES THE WIDTH. css-backgrounds-3
    /// §3.2 says the used width of such a side is nought, and that reaches
    /// beyond the band itself: `BdSide` cuts the TOP band's ends by the left and
    /// right widths, so a `none` side that kept its width would mitre the top
    /// against a band that is not there.
    /// <summary>`nome.dlbuild`'s radii arena (D924); see the Go host's
    /// `Radii`.</summary>
    public int Radii(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        string[] corners = new string[] {"top-left", "top-right", "bottom-right", "bottom-left"};
        nome.Port.CellsDrop(outp, 0);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            foreach (string c in corners) {
                string prop = "border-" + c + "-radius";
                string[] vals = new string[0];
                if (el >= 0 && !Hidden(el)) {
                    vals = Value(el, prop).Split((char[]) null,
                        System.StringSplitOptions.RemoveEmptyEntries);
                }
                if (vals.Length == 1) vals = new string[] {vals[0], vals[0]};
                for (int k = 0; k < 2; k++) {
                    int kind = nome.Radius.RdLength();
                    int val = 0;
                    if (vals.Length == 2) {
                        if (vals[k].EndsWith("%")) {
                            if (double.TryParse(vals[k].Substring(0, vals[k].Length - 1),
                                    System.Globalization.NumberStyles.Float,
                                    System.Globalization.CultureInfo.InvariantCulture,
                                    out double f) && f > 0) {
                                kind = nome.Radius.RdPercent();
                                val = (int) System.Math.Round(f * 100);
                            }
                        } else {
                            int v = LengthIn(el, prop, vals[k]);
                            if (v > 0) val = v;
                        }
                    }
                    nome.Port.CellsPush(outp, kind);
                    nome.Port.CellsPush(outp, val);
                }
            }
        }
        return n;
    }

    public int Borders(nome.Engine e, nome.Port.Cells outp) {
        int n = BoxCount(e);
        // AND A FIFTH SIDE, the COLUMN RULE (D1012).
        string[] sides = new string[] {"border-top", "border-right",
            "border-bottom", "border-left", "column-rule"};
        nome.Port.CellsDrop(outp, 0);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            foreach (string side in sides) {
                int width = 0;
                int style = nome.Border.BdNone();
                int space = nome.Dlbuild.BgNone();
                int word = 0;
                if (el >= 0 && !Hidden(el)) {
                    style = BorderStyle(Value(el, side + "-style"));
                    width = LineWidth(el, side);
                    long got = ColourOf(el, side + "-color");
                    if (got != NoColour) {
                        space = nome.Displaylist.DlSrgb();
                        word = (int) got;
                    }
                }
                nome.Port.CellsPush(outp, width);
                nome.Port.CellsPush(outp, style);
                nome.Port.CellsPush(outp, space);
                nome.Port.CellsPush(outp, word);
            }
        }
        return n;
    }

    /// <summary>One `border-*-style` keyword as `nome.border`'s code. ANYTHING
    /// UNRECOGNISED IS `none`, which is the initial value and the safe
    /// direction: a keyword this does not know must not paint.</summary>
    /// <summary>The computed `border-&lt;side&gt;-width` (D920); see the Go
    /// host's `borderWidth`.</summary>
    private int BorderWidth(int el, string side) {
        return LineWidth(el, "border-" + side);
    }

    /// <summary>`&lt;prefix&gt;-width` against `&lt;prefix&gt;-style`, a
    /// side's or a column rule's (D1012).</summary>
    private int LineWidth(int el, string prefix) {
        string prop = prefix + "-width";
        string v = Value(el, prop).Trim();
        if (v == "thin") v = "1px";
        else if (v == "medium") v = "3px";
        else if (v == "thick") v = "5px";
        return nome.Border.BdComputedWidth(
            BorderStyle(Value(el, prefix + "-style")),
            LengthIn(el, prop, v));
    }

    private static int BorderStyle(string text) {
        switch (text.Trim()) {
            case "hidden": return nome.Border.BdHidden();
            case "dotted": return nome.Border.BdDotted();
            case "dashed": return nome.Border.BdDashed();
            case "solid": return nome.Border.BdSolid();
            case "double": return nome.Border.BdDouble();
            case "groove": return nome.Border.BdGroove();
            case "ridge": return nome.Border.BdRidge();
            case "inset": return nome.Border.BdInset();
            case "outset": return nome.Border.BdOutset();
            default: return nome.Border.BdNone();
        }
    }

    /// <summary>One computed colour as `0xAARRGGBB`, or `NoColour`.</summary>
    ///
    /// `currentcolor` IS RESOLVED, and it has to be: it is the INITIAL value of
    /// `border-*-color`, so a border that reported no colour for it would be a
    /// border that almost never painted. The lookup is the element's own
    /// `color`, ONCE -- a `color` that computed to `currentcolor` again would be
    /// a cascade that had not resolved it.
    private long ColourOf(int el, string property) {
        if (Value(el, property).Trim().Length > 0
                && ColourKind(el, property) == nome.Cssvalues.CkCurrent()) {
            return ColourWord(el, "color");
        }
        return ColourWord(el, property);
    }

    /// <summary>What `ParseColor` makes of one property's value, and nothing
    /// more.</summary>
    private int ColourKind(int el, string property) {
        string t = Value(el, property).Trim();
        if (t.Length == 0) {
            return nome.Cssvalues.CkNone();
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(t);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        return nome.Cssvalues.ParseColor(nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), b, toks);
    }

    /// <summary>One property's value as a word, with no `currentcolor`
    /// step.</summary>
    private long ColourWord(int el, string property) {
        string t = Value(el, property).Trim();
        if (t.Length == 0) {
            return NoColour;
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(t);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        nome.Port.Cells outc = nome.Port.NewCells();
        nome.Port.Cells prog = nome.Port.NewCells();
        nome.Port.Cells ops = nome.Port.NewCells();
        nome.Port.Cells stack = nome.Port.NewCells();
        nome.Port.Cells ctx = nome.Port.NewCells();
        if (nome.Cssvalues.ParseColor(outc, prog, ops, stack, ctx, b, toks)
                != nome.Cssvalues.CkRgba()) {
            return NoColour;
        }
        if (nome.Port.CellsLen(outc) < 4) {
            return NoColour;
        }
        int r = nome.Port.CellsAt(outc, 0);
        int g = nome.Port.CellsAt(outc, 1);
        int bl = nome.Port.CellsAt(outc, 2);
        // ALPHA ARRIVES AT `AlphaOne` AND LEAVES AS A BYTE, which is a narrowing
        // that has to happen somewhere: the word is four bytes and the parser's
        // alpha is a fixed-point fraction, so the scale is named rather than
        // assumed equal.
        int a = nome.Port.CellsAt(outc, 3) * 255 / nome.Cssvalues.AlphaOne();
        if (a <= 0) {
            return NoColour;
        }
        if (a > 255) {
            a = 255;
        }
        return a << 24 | r << 16 | g << 8 | bl;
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

    private int ResolveObjects(nome.Resources res) {
        string baseUrl = BaseURL();
        int got = 0;
        var els = new System.Collections.Generic.List<int>();
        var urls = new System.Collections.Generic.List<string>();
        foreach (int el in Elements()) {
            if (TagName(el) != "object") {
                continue;
            }
            string data = Attr(el, "data");
            if (data.Length == 0) {
                // AN `<object>` NAMING NOTHING REPRESENTS NOTHING, and that is
                // SETTLED rather than unanswered: there is no fetch to wait for.
                if (!objects.ContainsKey(el)) {
                    objects[el] = false;
                }
                continue;
            }
            string[] pair = res.ResolveAgainst(baseUrl, data);
            if (pair == null) {
                if (!objects.ContainsKey(el)) {
                    objects[el] = false;
                }
                continue;
            }
            els.Add(el);
            urls.Add(pair[0]);
        }
        for (int i = 0; i < els.Count; i++) {
            int el = els[i];
            nome.Resources.Outcome outc = res.Get(urls[i]);
            if (outc.Kind == nome.Resources.DEFERRED) {
                // NOT YET (SPEC 5.3 rule 8): nothing is recorded either way.
                deferredCount++;
                continue;
            }
            if (outc.Kind != nome.Resources.FOUND) {
                if (!objects.ContainsKey(el)) {
                    objects[el] = false;
                }
                continue;
            }
            if (!(objects.ContainsKey(el) && objects[el])) {
                objects[el] = true;
                got++;
            }
        }
        return got;
    }

    private int ResolveFonts(nome.Resources res) {
        int got = 0;
        foreach (nome.StyleSheet sh in Sheets) {
            // AND AN UNFETCHED PLACEHOLDER IS SKIPPED, which is a FAST PATH and
            // not a rule: its arenas are empty, so the walk below finds no rules
            // and no `@font-face` in it either way.
            if (!sh.Loaded || sh.Src == null) {
                continue;
            }
            string b = InnerBase(sh);
            int n = nome.Sheet.RuleCount(sh.Rules);
            for (int r = 0; r < n; r++) {
                // AND THE AT-RULE TEST IS A FAST PATH, which a mutation says: the
                // font-face test below reads the rule's NAME, and only an at-rule
                // has one -- so `name < 0` already rejects a style rule. The line
                // stays because the other hosts have it and because reading a
                // style rule's name at all is a question with no meaning.
                if (nome.Sheet.RuleAt(sh.Rules, r, nome.Sheet.RfKind())
                        != nome.Sheet.RkAt()) {
                    continue;
                }
                int name = nome.Sheet.RuleAt(sh.Rules, r, nome.Sheet.RfName());
                if (name < 0
                        || nome.Sheet.AtIsFontFace(sh.Src, sh.Toks, name) != 1) {
                    continue;
                }
                nome.Face f = FaceFrom(res, sh, r, b);
                if (f != null) {
                    faces.Add(f);
                    got++;
                }
            }
        }
        return got;
    }

    // One `@font-face` rule's face, or null -- the FIRST `src` entry this build
    // can fetch and read, which is what the list is for.
    private nome.Face FaceFrom(nome.Resources res, nome.StyleSheet sh, int r,
                               string b) {
        int sd = DescriptorOf(sh, r, nome.Sheet.DsSrc());
        if (sd < 0) {
            return null;
        }
        string family = "";
        int fd = DescriptorOf(sh, r, nome.Sheet.DsFamily());
        if (fd >= 0) {
            family = System.Text.Encoding.UTF8.GetString(
                DeclText(SheetIndexOf(sh), fd));
        }
        var descr = new System.Text.StringBuilder(family);
        // AND `unicode-range` AS A FIFTH PART (D916).
        foreach (int which in new[] { nome.Sheet.DsWeight(), nome.Sheet.DsStyle(),
                                      nome.Sheet.DsStretch(), nome.Sheet.DsUnicodeRange() }) {
            descr.Append(';');
            int dd = DescriptorOf(sh, r, which);
            if (dd >= 0) {
                descr.Append(System.Text.Encoding.UTF8.GetString(
                    DeclText(SheetIndexOf(sh), dd)));
            }
        }
        var list = nome.Port.NewCells();
        int count = nome.Fontface.FfSrc(list, sh.Src, sh.Toks,
            nome.Sheet.DeclAt(sh.Decls, sd, nome.Sheet.DfValue()),
            nome.Sheet.DeclAt(sh.Decls, sd, nome.Sheet.DfValueEnd()));
        for (int i = 0; i < count; i++) {
            // AND THE `ok` TEST OVERLAPS THE KIND TEST, which is why a mutation
            // that drops it survives: an entry that did not parse has no KIND
            // either, so the `url()` test two lines down rejects it as well. Both
            // stay because `ff-src` answers both questions and a reader should see
            // the one it is asking.
            if (nome.Fontface.SrcAt(list, i, nome.Fontface.SfOk()) != 1) {
                continue;
            }
            // A `local()` IS NOT A FETCH AND IS NOT DONE, and skipping it is the
            // honest answer rather than the convenient one: it names a face the
            // SYSTEM has, and nome has no system font source yet (P2.23). A page
            // that writes `local(X), url(y)` gets `y`, which is the fallback it
            // wrote.
            if (nome.Fontface.SrcAt(list, i, nome.Fontface.SfKind())
                    != nome.Fontface.SkUrl()) {
                continue;
            }
            if (!Decodes(nome.Fontface.SrcAt(list, i,
                                             nome.Fontface.SfFormat()))) {
                continue;
            }
            int t = nome.Fontface.SrcAt(list, i, nome.Fontface.SfAt());
            if (t < 0) {
                continue;
            }
            int at = nome.Fontface.TextAt(sh.Toks, t);
            int span = nome.Fontface.TextSpan(sh.Toks, t);
            if (span <= 0) {
                continue;
            }
            string[] pair = res.ResolveAgainst(b, RefText(sh.Src, at, span));
            if (pair == null) {
                continue;
            }
            string u = pair[0];
            // AND THE SHARED-FILE CACHE IS INVISIBLE THROUGH THE CORPUS, which
            // is an equivalence and not a gap: unwrapping the same bytes twice
            // answers the same family, units per em, container and length, so two
            // faces made separately print identically. What would tell them apart
            // is IDENTITY -- `same_image` asks that of images and nothing asks it
            // of faces -- or the count of resources the phase loaded, which this
            // arm does not compare yet. The cache stays because SPEC §5.3 rule 7
            // is about one file parsed once and not about equal answers.
            if (faceByURL.ContainsKey(u)) {
                nome.Face hit = faceByURL[u];
                if (hit.Kind.Length == 0) {
                    continue;
                }
                // THE FAMILY IS THIS RULE'S AND THE FONT IS SHARED, which is
                // SPEC §5.3 rule 7 with one exception: two `@font-face` rules may
                // name one file under two families, so the bytes are shared and
                // the descriptor is not.
                var again = new nome.Face();
                again.Family = family;
                again.Sfnt = hit.Sfnt;
                again.Kind = hit.Kind;
                again.UnitsPerEm = hit.UnitsPerEm;
                again.Descr = descr.ToString();
                return again;
            }
            nome.Resources.Outcome outc = res.Get(u);
            // NOT YET (SPEC 5.3 rule 8): nothing goes in imgByURL's font twin, so a
            // later round asks again.
            if (outc.Kind == nome.Resources.DEFERRED) {
                deferredCount++;
                continue;
            }
            if (outc.Kind != nome.Resources.FOUND) {
                continue;
            }
            var f = new nome.Face();
            f.Family = family;
            f.Descr = descr.ToString();
            byte[][] sk = SfntOf(outc.Bytes);
            f.Sfnt = sk[0];
            f.Kind = System.Text.Encoding.UTF8.GetString(sk[1]);
            if (f.Kind.Length > 0) {
                f.UnitsPerEm = nome.Metrics.UnitsPerEm(f.Sfnt);
            }
            faceByURL[u] = f;
            if (f.Kind.Length == 0) {
                continue;
            }
            return f;
        }
        return null;
    }

    // Which of a rule's declarations is one particular DESCRIPTOR, by name.
    private int DescriptorOf(nome.StyleSheet sh, int rule, int which) {
        for (int d = nome.Sheet.RuleAt(sh.Rules, rule,
                                       nome.Sheet.RfFirstDecl());
             d >= 0;
             d = nome.Sheet.DeclAt(sh.Decls, d, nome.Sheet.DfNext())) {
            int t = nome.Sheet.DeclAt(sh.Decls, d, nome.Sheet.DfName());
            if (t < 0) {
                continue;
            }
            int at = nome.Port.CellsAt(sh.Toks, t + 1);
            int end = at + nome.Port.CellsAt(sh.Toks, t + 2);
            if (nome.Sheet.SpanWord(sh.Src, at, end, nome.Sheet.DsSize(which),
                                    which) == 1) {
                return d;
            }
        }
        return -1;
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

    // Whether this build can turn a `format()` code into an sfnt.
    //
    // AND AN UNRECOGNISED FORMAT IS SKIPPED RATHER THAN TRIED, which is CSS
    // Fonts' own rule: a `format()` naming something the engine does not know
    // makes that source invalid. woff2, collection, embedded and svg land here.
    private static bool Decodes(int code) {
        return code == nome.Fontface.FmtNone()
            || code == nome.Fontface.FmtTruetype()
            || code == nome.Fontface.FmtOpentype()
            || code == nome.Fontface.FmtWoff();
    }

    // The sfnt inside whatever container these bytes are, as `{sfnt, kind}` --
    // and an empty kind for bytes that are not a font this build reads.
    //
    // AN sfnt IS ITS VERSION TAG: `\0\1\0\0` for TrueType outlines, `OTTO` for
    // CFF ones, `true` for the old Apple spelling. Anything else is not one,
    // which is the same answer `pngread` gives for bytes that are not a PNG.
    private static byte[][] SfntOf(byte[] b) {
        var none = new byte[0];
        if (b.Length >= 4 && b[0] == 'w' && b[1] == 'O' && b[2] == 'F'
                && b[3] == 'F') {
            var src = nome.Port.NewCells();
            for (int i = 0; i < b.Length; i++) {
                nome.Port.CellsPush(src, b[i] & 0xff);
            }
            var outc = nome.Port.NewCells();
            if (nome.Woff.WoUnwrap(src, outc, nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells(), nome.Port.NewCells(),
                    nome.Port.NewCells()) != nome.Woff.WoOk()) {
                return new byte[][] { none, none };
            }
            int n = nome.Port.CellsLen(outc);
            var sfnt = new byte[n];
            for (int i = 0; i < n; i++) {
                sfnt[i] = (byte) nome.Port.CellsAt(outc, i);
            }
            return new byte[][] { sfnt,
                System.Text.Encoding.UTF8.GetBytes("woff") };
        }
        if (b.Length >= 4) {
            bool tt = b[0] == 0 && b[1] == 1 && b[2] == 0 && b[3] == 0;
            bool otto = b[0] == 'O' && b[1] == 'T' && b[2] == 'T'
                     && b[3] == 'O';
            bool apple = b[0] == 't' && b[1] == 'r' && b[2] == 'u'
                      && b[3] == 'e';
            if (tt || otto || apple) {
                return new byte[][] { b,
                    System.Text.Encoding.UTF8.GetBytes("sfnt") };
            }
        }
        return new byte[][] { none, none };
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
        return new string[] { f.Family, f.UnitsPerEm.ToString(), f.Kind };
    }

    // The sfnt of the ith face, which is what stage 2 shapes with.
    public byte[] FaceBytes(int i) {
        if (i < 0 || i >= faces.Count) {
            return new byte[0];
        }
        return faces[i].Sfnt;
    }

        // What `Href` resolves against, and what a reference written INSIDE the sheet
    // resolves against. They are different questions -- `css/a.css` names
    // `b.css`, so the import's href resolves against `css/a.css` while a `url()`
    // in the fetched `css/b.css` resolves against `css/b.css` -- and both fall
    // back to the document's base.
    private string HrefBase(nome.StyleSheet s) {
        if (s == null || s.Base.Length == 0) {
            return BaseURL();
        }
        return s.Base;
    }

    internal string InnerBase(nome.StyleSheet s) {
        if (s == null || s.Url.Length == 0) {
            return BaseURL();
        }
        return s.Url;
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

    // Every `@import` in a sheet, as PLACEHOLDERS put in front of it.
    private int SpliceImports(nome.Resources res, int at, nome.StyleSheet s) {
        var made = new System.Collections.Generic.List<nome.StyleSheet>();
        int rules = nome.Sheet.RuleCount(s.Rules);
        for (int r = 0; r < rules; r++) {
            if (nome.Sheet.RuleAt(s.Rules, r, nome.Sheet.RfKind())
                    != nome.Sheet.RkAt()) {
                continue;
            }
            if (nome.Sheet.AtIsImport(s.Src, s.Toks,
                    nome.Sheet.RuleAt(s.Rules, r, nome.Sheet.RfName())) != 1) {
                continue;
            }
            int t = nome.Sheet.ImportRef(s.Src, s.Toks, s.Rules, r);
            if (t < 0) {
                continue;
            }
            int span = nome.Sheet.RefSpan(s.Src, s.Toks, t);
            if (span <= 0) {
                continue;
            }
            // `supports()` IS STATIC, so a false one means the import is never
            // PERFORMED -- there is nothing to fetch and nothing to keep. A
            // condition that does not parse invalidates the whole rule, which is
            // the same action for a different reason.
            int sat = nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                            nome.Sheet.IpSupportsAt());
            if (sat >= 0) {
                int send = nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                                 nome.Sheet.IpSupportsEnd());
                if (SupportsOK(s.Src, s.Toks, sat, send) != 1) {
                    continue;
                }
            }
            string reference = RefText(s.Src,
                nome.Sheet.RefAt(s.Src, s.Toks, t), span);
            // A CYCLE IS IGNORED AND NOT FOLLOWED, which is CSS's own rule: an
            // `@import` naming a sheet already in the chain this one was reached
            // through is not performed. `a.css` importing itself is legal CSS to
            // WRITE.
            string b = InnerBase(s);
            string[] pair = res.ResolveAgainst(b, reference);
            if (pair != null && s.Chain.Contains(pair[0])) {
                continue;
            }
            var made1 = new nome.StyleSheet(new byte[0], s.Origin, s.Ctx,
                                            false);
            made1.Tree = s.Tree;
            made1.Href = reference;
            made1.Base = b;
            made1.Layer = ImportLayer(s, r);
            made1.Media = TokenText(s.Src, s.Toks,
                nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                      nome.Sheet.IpMediaAt()),
                nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                      nome.Sheet.IpMediaEnd()));
            made1.Chain.AddRange(s.Chain);
            if (pair != null) {
                made1.Chain.Add(pair[0]);
            }
            made.Add(made1);
        }
        if (made.Count == 0) {
            return 0;
        }
        Sheets.InsertRange(at, made);
        return made.Count;
    }

    // The layer an `@import` brings its sheet into: -1 for none, a fresh
    // anonymous one for `layer`, and the named path for `layer(a.b)`.
    //
    // DECLARED IN THE IMPORTING SHEET'S ORIGIN, under the layer the `@import`
    // itself is in -- which for a top-level `@import` is the sheet's own, and a
    // sheet that is nobody's import has none.
    private int ImportLayer(nome.StyleSheet s, int r) {
        int kind = nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                         nome.Sheet.IpLayerKind());
        if (kind == 0) {
            return -1;
        }
        LayerArenas(s.Origin);
        int parent = s.Layer;
        if (kind == 1) {
            return nome.Layers.LyAnon(Lys[s.Origin], LyText[s.Origin], s.Src,
                                      parent);
        }
        int from = nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                        nome.Sheet.IpLayerAt());
        int to = nome.Sheet.ImportPart(s.Src, s.Toks, s.Rules, r,
                                       nome.Sheet.IpLayerEnd());
        if (from < 0 || to <= from) {
            // `layer()` WITH NOTHING IN IT IS NOT A LAYER. The grammar wants a
            // name, so this is a malformed `@import` -- and CSS drops one of
            // those entirely rather than importing it unlayered.
            return -2;
        }
        return nome.Layers.LyPath(Lys[s.Origin], LyText[s.Origin], s.Src,
                                  s.Toks, from, to, parent);
    }

    // An `@import`'s `supports()`: 1, 0, or -1 for one that does not parse.
    //
    // TWO GRAMMARS AND NOT ONE. css-cascade writes it
    // `supports( [ <supports-condition> | <declaration> ] )`, so
    // `supports(display: flex)` is a BARE declaration where
    // `@supports (display: flex)` is a parenthesised condition.
    private static int SupportsOK(byte[] src, nome.Port.Cells toks, int from,
                                  int to) {
        int got = nome.Supports.SupportsCondition(nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), src, toks, from, to);
        if (got >= 0) {
            return got;
        }
        return nome.Supports.DeclValue(nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            src, toks, from, to);
    }

    // The source a token range covers, or "".
    private static string TokenText(byte[] src, nome.Port.Cells toks, int from,
                                    int to) {
        if (from < 0 || to <= from) {
            return "";
        }
        int start = nome.Port.CellsAt(toks, from + 1);
        int end = start;
        for (int i = from; i < to; i += 3) {
            int e = nome.Port.CellsAt(toks, i + 1)
                  + nome.Port.CellsAt(toks, i + 2);
            if (e > end) {
                end = e;
            }
        }
        return System.Text.Encoding.UTF8.GetString(src, start, end - start)
                   .Trim();
    }

    // What a `url()` or a string REFERS TO -- its CSS escapes decoded -- rather
    // than the bytes as written. CSS Syntax decodes an escape when it tokenises,
    // so `url(a\.css)` refers to `a.css`.
    private static string RefText(byte[] src, int from, int span) {
        if (span <= 0) {
            return "";
        }
        var outc = nome.Port.NewCells();
        int n = nome.Csstokens.TextDecode(src, from, from + span, outc);
        var sb = new System.Text.StringBuilder();
        for (int i = 0; i < n; i++) {
            sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(outc, i)));
        }
        return sb.ToString();
    }

        // THE CASCADE: the style arena filled for every element and every property
    // any sheet declares.
    //
    // EVERY ELEMENT, because inheritance reads across them, and every custom
    // property, because a `var()` in any declaration may read one.
    internal void Cascade(nome.Engine e) {
        // AND IT DROPS THE PSEUDO-ELEMENTS' ARENAS, which is what keeps a
        // cascaded answer from outliving the cascade that made it: `PseudoStyle`
        // KEEPS what it built (D773) and the resolve phase cascades AGAIN when a
        // `<link>` brought sheets, so a `::before` asked about before that would
        // be answered from the arena the first cascade made. The element arena is
        // rebuilt in place by `CascadeAs`; these are the ones that must be
        // forgotten.
        pstyle.Clear();
        CascadeAs(e, -1, null);
    }

    // That, for an ELEMENT or for one of its PSEUDO-ELEMENTS.
    //
    // `want` IS -1 FOR THE ELEMENT and a pseudo-element code otherwise, which is
    // `cc-collect-as`'s own parameter and the only thing that changes about the
    // collect. css-cascade says the cascade runs per element AND per
    // pseudo-element (D773).
    //
    // THREE THINGS DIFFER FROM THE ELEMENT PASS. A `style` ATTRIBUTE IS THE
    // ELEMENT'S, so a pseudo pass collects no inline declarations. THE WRITING
    // MODE IS THE ELEMENT'S TOO -- a pseudo-element inherits it, and the logical
    // fold needs a mode before any winner is asked for. And the rows go to the
    // arena the caller names, because a candidate arena holding both would have
    // no way to say which was which.
    internal void CascadeAs(nome.Engine e, int want, nome.Port.Cells into) {
        nome.Port.Cells target = want >= 0 ? into : Style;
        if (want >= 0) {
            nome.Port.CellsDrop(target, 0);
        }
        // THE ARENA IS EMPTIED FIRST, because the cascade can RUN TWICE: the
        // resolve phase brings sheets the expansion did not have and ends by
        // cascading again. Appending to what was there left every earlier winner
        // in place, and `sv-find` answers the FIRST row it matches -- so a linked
        // sheet could add a property nothing had declared (and be seen) while
        // losing every property the old run had already decided (and be
        // invisible). That is the worst shape a staleness bug has: it half works.
        //
        // AND A PSEUDO PASS CLEARS NEITHER, because it is not a re-cascade: it
        // reads the element pass's inline store by index and writes into an arena
        // of its own.
        if (want < 0) {
            nome.Port.CellsDrop(Style, 0);
            nome.Port.CellsDrop(StyleIndex, 0);
            // AND THE FONT SIZES THE OLD ARENA ANSWERED (D902).
            fsizes.Clear();
            // AND THE INLINE STORE WITH THEM, for the same reason: the indices in
            // the style arena point into it.
            Inline.Clear();
        }
        foreach (var kv in Lys) {
            nome.Layers.LyOrder(kv.Value, Ords[kv.Key]);
        }
        int docEl = Root;
        for (int c = nome.Dom.FirstChild(Nodes, Root); c >= 0;
             c = nome.Dom.NodeAt(Nodes, c, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(Nodes, c, nome.Dom.NfKind())
                    == nome.Dom.NkElement()) {
                docEl = c;
                break;
            }
        }
        // THE `style` ATTRIBUTES ARE BUILT BEFORE THE PROPERTY LIST IS ASKED FOR,
        // and that ordering is the whole of D577: the walk only asks about
        // properties something DECLARES, and an attribute declares.
        var inlineOf = new System.Collections.Generic.Dictionary<int, int>();
        foreach (int el in want >= 0
                     ? new System.Collections.Generic.List<int>()
                     : Elements()) {
            // A PSEUDO PASS COLLECTS NO INLINE DECLARATIONS, so it builds none:
            // building the sheets again would append a second copy to the store
            // the element pass filled.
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
            inlineOf[el] = Inline.Count;
            Inline.Add(istyle);
        }
        System.Collections.Generic.List<int> props = DeclaredProperties();
        // `:defined` READS THIS, and it used to read an EMPTY arena -- so every
        // custom element answered undefined however it was registered, and
        // `x-card:not(:defined)` matched a card the engine had just expanded.
        nome.Port.Cells reg = DefinedRegistry(e);
        // THE WRITING MODE EACH ELEMENT RESOLVES ITS LOGICAL NAMES THROUGH. Both
        // properties INHERIT, so this is a walk in document order with the
        // parent's answer standing when the element declares nothing.
        byte[] wmName = System.Text.Encoding.UTF8.GetBytes("writing-mode");
        byte[] dirName = System.Text.Encoding.UTF8.GetBytes("direction");
        int wmRow = nome.Propname.PropertyRow(wmName, 0, wmName.Length);
        int dirRow = nome.Propname.PropertyRow(dirName, 0, dirName.Length);
        var wmOf = new System.Collections.Generic.Dictionary<int, int>();
        var dirOf = new System.Collections.Generic.Dictionary<int, int>();
        if (want >= 0) {
            // THE ELEMENT PASS'S ANSWERS, because a pseudo-element inherits the
            // two and the fold needs them before any winner is asked for.
            wmOf = wmOfEl;
            dirOf = dirOfEl;
        }
        foreach (int el in Elements()) {
            var cand = nome.Port.NewCells();
            for (int i = 0; i < Sheets.Count; i++) {
                nome.StyleSheet sh = Sheets[i];
                LayerArenas(sh.Origin);
                nome.Cascade.CcCollectAs(cand, sh.Rules, sh.Decls, sh.Sels,
                    Nodes, Attrs, Text, sh.Src, sh.Toks, nome.Port.NewCells(),
                    sh.Owner, Ords[sh.Origin], sh.Applies, el, docEl,
                    SlotOf, reg, sh.Tree, i, sh.Origin, sh.Ctx,
                    want);
            }
            // THE `style` ATTRIBUTE IS COLLECTED LAST, which costs nothing and
            // says something: an inline declaration wins its tier on the style
            // BIT rather than on the row index, so putting it where the index
            // most favours it is the arrangement that would hide a missing bit.
            // D569.
            if (inlineOf.ContainsKey(el)) {
                int k = inlineOf[el];
                nome.StyleSheet istyle = Inline[k];
                nome.Cascade.CcInline(cand, istyle.Rules, istyle.Decls,
                                      istyle.At, Sheets.Count + k, 0);
            }
            if (want >= 0) {
                // THE MODE AND THE DIRECTION ARE THE ELEMENT'S, and the fold
                // below is the only thing that reads them here.
                nome.Cascade.CcFoldLogical(cand,
                    wmOf.ContainsKey(el) ? wmOf[el] : 0,
                    dirOf.ContainsKey(el) ? dirOf[el] : 0);
                foreach (int row in props) {
                    int win = nome.Cascade.CcWinner(cand, row);
                    if (win >= 0) {
                        AddTo(target, el, row, nome.Cascade.CandAt(cand, win,
                            nome.Cascade.CfOrigin()), 1, win, cand);
                    }
                }
                continue;
            }
            // A LOGICAL NAME IS FOLDED ONTO ITS PHYSICAL ONE BEFORE ANY WINNER IS
            // ASKED FOR, which is what lets `cc-beats` compare the two by
            // declaration order -- CSS Logical 4.1's rule, got for nothing. It
            // cannot run inside the cascade that produces `writing-mode`, so it
            // runs between the collect and the winners. D561.
            int parent = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
            int mode = wmOf.ContainsKey(parent) ? wmOf[parent] : 0;
            int dir = dirOf.ContainsKey(parent) ? dirOf[parent] : 0;
            int w = nome.Cascade.CcWinner(cand, wmRow);
            if (w >= 0) {
                mode = WmCode(CandText(cand, w));
            }
            w = nome.Cascade.CcWinner(cand, dirRow);
            if (w >= 0) {
                dir = DirCode(CandText(cand, w));
            }
            wmOf[el] = mode;
            dirOf[el] = dir;
            wmOfEl = wmOf;
            dirOfEl = dirOf;
            nome.Cascade.CcFoldLogical(cand, mode, dir);
            foreach (int row in props) {
                int win = nome.Cascade.CcWinner(cand, row);
                if (win >= 0) {
                    Add(el, row, nome.Cascade.CandAt(cand, win,
                        nome.Cascade.CfOrigin()), 1, win, cand);
                }
                for (int o = 0; o <= nome.Cascade.OrAuthor(); o++) {
                    int wo = nome.Cascade.CcWinnerIn(cand, row, o);
                    if (wo >= 0) {
                        Add(el, row, o, 0, wo, cand);
                    }
                }
                // AND EACH LAYER'S OWN WINNER, which is `revert-layer`'s the way
                // the origin's own winner is `revert`'s. A layer is a RANK, so one
                // row per layer is one row per distinct rank.
                for (int i = 0; i < nome.Cascade.CandCount(cand); i++) {
                    if (nome.Cascade.CandAt(cand, i, nome.Cascade.CfProp())
                            != row) {
                        continue;
                    }
                    int rank = nome.Cascade.CandAt(cand, i,
                                                   nome.Cascade.CfRank());
                    if (nome.Cascade.CcWinnerAt(cand, row, rank) != i) {
                        continue;
                    }
                    Add(el, row, nome.Cascade.CandAt(cand, i,
                        nome.Cascade.CfOrigin()), 2, i, cand);
                }
            }
        }
        // A PSEUDO ARENA GETS NO INDEX, because nothing walks it: the index is a
        // chain for `cv-specified`'s inheritance walk, and what reads this arena
        // is `sv-find` with an empty index -- the scan, which is the same answer
        // by `sv-agree`'s own law. AND THE GUARD IS A COST GUARD: the line names
        // the ELEMENT arena, so running it after a pseudo pass would re-index the
        // same rows.
        if (want < 0) {
            nome.Computed.SvIndex(Style, StyleIndex);
        }
    }

    // A candidate's declaration text, which is what the two logical keywords are
    // read from.
    private string CandText(nome.Port.Cells cand, int w) {
        int which = nome.Cascade.CandAt(cand, w, nome.Cascade.CfSheet());
        int decl = nome.Cascade.CandAt(cand, w, nome.Cascade.CfDecl());
        return System.Text.Encoding.UTF8.GetString(DeclText(which, decl));
    }

    private static int WmCode(string v) {
        string t = v.Trim();
        if (t == "vertical-rl") {
            return nome.Wm.WmVerticalRl();
        }
        if (t == "vertical-lr") {
            return nome.Wm.WmVerticalLr();
        }
        if (t == "sideways-rl") {
            return nome.Wm.WmSidewaysRl();
        }
        if (t == "sideways-lr") {
            return nome.Wm.WmSidewaysLr();
        }
        return nome.Wm.WmHorizontalTb();
    }

    private static int DirCode(string v) {
        if (v.Trim() == "rtl") {
            return nome.Wm.WmRtl();
        }
        return nome.Wm.WmLtr();
    }

    // Every property key any sheet mentions, AND the `style` attributes -- which
    // is why they are built before this is asked (D577). Collecting only what is
    // declared keeps the style arena the size of the stylesheets rather than the
    // size of the property table times the document.
    private System.Collections.Generic.List<int> DeclaredProperties() {
        var seen = new System.Collections.Generic.HashSet<int>();
        var outp = new System.Collections.Generic.List<int>();
        var all = new System.Collections.Generic.List<nome.StyleSheet>();
        all.AddRange(Sheets);
        all.AddRange(Inline);
        foreach (nome.StyleSheet s in all) {
            int n = nome.Sheet.DeclCount(s.Decls);
            for (int i = 0; i < n; i++) {
                int p = nome.Sheet.DeclAt(s.Decls, i, nome.Sheet.DfProp());
                if (p == -1 || seen.Contains(p)) {
                    continue;
                }
                seen.Add(p);
                outp.Add(p);
            }
        }
        // AND EVERY PHYSICAL PROPERTY A DECLARED LOGICAL ONE CAN BECOME.
        //
        // `cc-fold-logical` rewrites a logical candidate onto its PHYSICAL row
        // before any winner is asked for, so `#c { margin-block-start: 5px }`
        // produces a candidate for `margin-top` -- and this list is what the walk
        // asks for. A sheet that declared only the logical name therefore declared
        // `margin-top` nowhere and the walk never asked. D598.
        //
        // ALL TEN COMBINATIONS AND NOT THE ELEMENT'S OWN, because this list is
        // built once for the whole document and the mode and direction are per
        // ELEMENT.
        //
        // AND A MUTATION THAT DROPS THIS LOOP SURVIVES THE CORPUS, which is an
        // equivalence with evidence rather than a gap: three logical spellings
        // were tried -- `margin-block-start`, `padding-block-start` and
        // `inset-inline-start` -- and in every one the PHYSICAL row is already in
        // the decl arena, because the expansion that runs while the sheet is
        // built writes it there. What this loop is for is D598's narrower case, a
        // logical name that reaches the cascade UNEXPANDED, and
        // `test/engine/cascade.txt` cannot write one with the properties nome
        // knows. It stays because the Go half has it and because the case it
        // guards is real even where the corpus cannot state it.
        foreach (int p in new System.Collections.Generic.List<int>(outp)) {
            int lg = nome.Logical.LgOfRow(p);
            if (lg < 0) {
                continue;
            }
            for (int mode = 0; mode < 5; mode++) {
                for (int dir = 0; dir < 2; dir++) {
                    int q = nome.Logical.LgPhysicalRow(lg, mode, dir);
                    if (q < 0 || seen.Contains(q)) {
                        continue;
                    }
                    seen.Add(q);
                    outp.Add(q);
                }
            }
        }
        return outp;
    }

    private void Add(int el, int row, int origin, int overall, int w,
                     nome.Port.Cells cand) {
        AddTo(Style, el, row, origin, overall, w, cand);
    }

    // That, into the arena a caller names -- the document's own for the element
    // cascade and a pseudo-element's for one of those.
    private void AddTo(nome.Port.Cells into, int el, int row, int origin,
                       int overall, int w, nome.Port.Cells cand) {
        int which = nome.Cascade.CandAt(cand, w, nome.Cascade.CfSheet());
        int decl = nome.Cascade.CandAt(cand, w, nome.Cascade.CfDecl());
        nome.Computed.SvAdd(into, el, row, origin, overall, which, decl,
                            WideOf(which, decl),
                            nome.Cascade.CandAt(cand, w,
                                                nome.Cascade.CfRank()));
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

    private int WideOf(int which, int decl) {
        nome.StyleSheet s = SheetAt(which);
        return nome.Values.DeclWide(s.Src, s.Toks,
            nome.Sheet.DeclAt(s.Decls, decl, nome.Sheet.DfValue()),
            nome.Sheet.DeclAt(s.Decls, decl, nome.Sheet.DfValueEnd()),
            nome.Sheet.DeclAt(s.Decls, decl, nome.Sheet.DfProp()));
    }

    // One declaration's text, in BYTES -- which is what the substitution needs,
    // since every offset kin gives back is a byte offset.
    //
    // AND `df-value` IS A TOKEN INDEX AND NOT A BYTE OFFSET, which is the whole
    // of this function and cost a debugging session to rediscover: the field
    // names the first and last TOKEN of the value, so the byte span is the first
    // token's start to the furthest token's end -- and a synthesized declaration
    // (a shorthand's longhand, whose value lives in the appended lexicon) has
    // token indices that look like byte offsets PAST THE END of the blob.
    // Slicing the source with them read off the end of the array, which is
    // exactly what the other three hosts do not do.
    //
    // AND A TOKEN KIND OF 25 OR MORE IS SKIPPED, because those are the kinds
    // that carry no source span of their own -- `ct-hash-id`, `ct-integer` and
    // `ct-unit`, which are FLAGS riding after the token they describe. A mutation
    // that stops skipping them survives, and the argument is the numbering
    // itself: a flag's span is either nothing or a sub-range of the token before
    // it (`px` of `10px`), so it can never push the furthest end past where the
    // real tokens already put it. The skip stays because the other three hosts
    // have it and a walk spelled four ways is how a difference hides.
    internal byte[] DeclText(int which, int decl) {
        nome.StyleSheet s = SheetAt(which);
        int from = nome.Sheet.DeclAt(s.Decls, decl, nome.Sheet.DfValue());
        int to = nome.Sheet.DeclAt(s.Decls, decl, nome.Sheet.DfValueEnd());
        if (from >= to) {
            return new byte[0];
        }
        // EACH TOKEN'S OWN TEXT, joined by a space where two are not adjacent
        // (D924); see the Go host's `declText`.
        var outb = new System.Collections.Generic.List<byte>();
        int prev = -1;
        for (int i = from; i < to; i += 3) {
            if (nome.Port.CellsAt(s.Toks, i) >= 25) {
                continue;
            }
            int st = nome.Port.CellsAt(s.Toks, i + 1);
            int en = st + nome.Port.CellsAt(s.Toks, i + 2);
            if (prev >= 0 && st != prev) {
                outb.Add((byte) ' ');
            }
            for (int k = st; k < en; k++) {
                outb.Add(s.Src[k]);
            }
            prev = en;
        }
        byte[] all = outb.ToArray();
        return nome.Resolver.Trim(nome.Resolver.Slice(all, 0, all.Length));
    }

    // The substitution bound to this document's arenas.
    //
    // BUILT PER CALL rather than kept, because it closes over the style arena and
    // the arena is rebuilt whenever the cascade runs. A kept one would answer
    // against a document that no longer exists.
    private nome.Resolver Resolver_() {
        return new nome.Resolver(Style, StyleIndex, Nodes, Cnames, Ctext,
                                 DeclText, null);
    }

    // A resolver over arenas a caller already has -- what a harness with its own
    // stylesheet pipeline hands the cascade.
    public static nome.Resolver ResolverFor(nome.Port.Cells style,
                                            nome.Port.Cells styleIndex,
                                            nome.Port.Cells nodes,
                                            nome.Port.Cells cnames,
                                            nome.Port.Cells ctext,
                                            nome.Resolver.TextOf text,
                                            nome.Resolver.CoerceOf coerce) {
        return new nome.Resolver(style, styleIndex, nodes, cnames, ctext, text,
                                 coerce);
    }

    // Whether a declaration's text contains a `var()` at all.
    public static bool HasVar(string src) {
        return nome.Resolver.HasVar(System.Text.Encoding.UTF8.GetBytes(src));
    }

    // What `PropRow` answers for a name nothing knows. AND IT CANNOT BE -1: a
    // CUSTOM property's row is itself negative -- `custom/cp-key` packs the index
    // into the sign -- so `row < 0` is true for every one of them.
    private const int NO_ROW = -1 << 31;

    private int PropRow(string property) {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes(property);
        if (property.StartsWith("--")) {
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
        switch (name.Trim().ToLower(
                    System.Globalization.CultureInfo.InvariantCulture)) {
            case "before": return nome.Selectors.PsBefore();
            case "after": return nome.Selectors.PsAfter();
            case "first-line": return nome.Selectors.PsFirstLine();
            case "first-letter": return nome.Selectors.PsFirstLetter();
            case "marker": return nome.Selectors.PsMarker();
            default: return -1;
        }
    }

    // The cascade's answer for one of an element's pseudo-elements, cascaded ON
    // DEMAND and kept.
    //
    // ON DEMAND, because which pseudo-elements a document has is not a question
    // anything asks until something asks for one: a pass per code per document
    // would be five cascades for the documents that use none.
    private nome.Port.Cells PseudoStyle(nome.Engine e, string pseudo) {
        int code = PseudoCode(pseudo);
        if (code < 0) {
            return null;
        }
        if (pstyle.ContainsKey(code)) {
            return pstyle[code];
        }
        var made = nome.Port.NewCells();
        CascadeAs(e, code, made);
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
        return System.Text.Encoding.UTF8.GetString(DeclText(
            nome.Computed.SvAt(st, r, nome.Computed.VfSheet()),
            nome.Computed.SvAt(st, r, nome.Computed.VfDecl())));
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
        string[] r = PseudoResolve(e, el, pseudo, row, 0);
        if (r != null) {
            return r[0];
        }
        // THE GUARANTEED-INVALID VALUE IS EMPTY FOR A CUSTOM PROPERTY and the
        // initial value for every other, which is `Value`'s own rule.
        if (nome.Custom.CpIsCustom(row) == 1) {
            return "";
        }
        return InitialText(row);
    }

    // That as the substitution sees it: the text, or null for no answer.
    //
    // FIVE ANSWERS AND EACH IS A SENTENCE. A pseudo-element's own winning
    // declaration is its value; `initial` is the initial value; `inherit` is the
    // ELEMENT's computed value; `unset` is one or the other by whether the
    // property inherits; and `revert` rolls back within the pseudo-element's own
    // arena -- with the answer FILTERED to rows of this element, because a row
    // belonging to an ancestor is that ancestor's pseudo-element.
    //
    // AND NOTHING DECLARED IS THE SIXTH, which is the common case and the reason
    // this exists: the property inherits or it does not.
    private string[] PseudoResolve(nome.Engine e, int el, string pseudo, int row,
                                   int depth) {
        if (depth > 32) {
            return null;
        }
        nome.Port.Cells st = PseudoStyle(e, pseudo);
        if (st == null) {
            return null;
        }
        int own = nome.Computed.SvFind(st, nome.Port.NewCells(), el, row, 0, 1);
        if (own < 0) {
            return InheritedInto(el, row, depth);
        }
        int wide = nome.Computed.SvAt(st, own, nome.Computed.VfWide());
        if (wide == nome.Values.WkInitial()) {
            return InitialInto(row);
        }
        if (wide == nome.Values.WkInherit()) {
            return OuterValue(el, row, depth);
        }
        if (wide == nome.Values.WkUnset()) {
            return InheritedInto(el, row, depth);
        }
        if (wide == nome.Values.WkRevert()
                || wide == nome.Values.WkRevertLayer()) {
            // ROLLED BACK IN THE PSEUDO-ELEMENT'S OWN ARENA, and `cv-specified` is
            // that loop -- the origins, the layers and the order they fall in.
            int r = nome.Computed.CvSpecified(st, nome.Port.NewCells(), Cnames,
                                              Nodes, el, row);
            if (r >= 0 && nome.Computed.SvAt(st, r, nome.Computed.VfEl()) == el
                    && r != own) {
                return PseudoText(e, el, pseudo, st, r, depth);
            }
            return InheritedInto(el, row, depth);
        }
        return PseudoText(e, el, pseudo, st, own, depth);
    }

    // One row of a pseudo-element's arena as text, with every `var()` replaced.
    //
    // AND THE SUBSTITUTION READS THE PSEUDO-ELEMENT'S OWN CUSTOM PROPERTIES,
    // which inherit from the element's: `--x` declared on the `::before` wins
    // there, and one declared only on the element reaches it by the same hand-over
    // every other inherited property takes.
    private string[] PseudoText(nome.Engine e, int el, string pseudo,
                                nome.Port.Cells st, int r, int depth) {
        int prop = nome.Computed.SvAt(st, r, nome.Computed.VfProp());
        byte[] raw = DeclText(nome.Computed.SvAt(st, r, nome.Computed.VfSheet()),
                              nome.Computed.SvAt(st, r, nome.Computed.VfDecl()));
        if (!nome.Resolver.HasVar(raw)) {
            return new string[] { System.Text.Encoding.UTF8.GetString(raw) };
        }
        var sub = new nome.Resolver(st, nome.Port.NewCells(), Nodes, Cnames,
                                    Ctext, DeclText, null);
        byte[] outv = sub.SubstituteFor(el, raw, depth, (rw, dp) => {
            string[] v = PseudoResolve(e, el, pseudo, rw, dp);
            return v == null ? null
                : System.Text.Encoding.UTF8.GetBytes(v[0]);
        });
        if (outv == null) {
            // AN INVALID SUBSTITUTION IS `unset`, which CSS Variables says in so
            // many words -- and `unset` on a pseudo-element is the HAND-OVER, not
            // the initial value.
            return InheritedInto(el, prop, depth);
        }
        // A SUBSTITUTED VALUE IS RE-CHECKED against its property's grammar, which
        // CSS Variables asks for in so many words -- and an invalid one is
        // `unset`, which for a pseudo-element is the hand-over.
        if (nome.Custom.CpIsCustom(prop) != 1
                && nome.Resolver.CheckText(prop, outv)
                   == nome.Values.VrInvalid()) {
            return InheritedInto(el, prop, depth);
        }
        return new string[] { System.Text.Encoding.UTF8.GetString(outv) };
    }

    // The hand-over: the ELEMENT's computed value where the property inherits, and
    // the initial value where it does not.
    private string[] InheritedInto(int el, int prop, int depth) {
        if (nome.Custom.CpIsCustom(prop) == 1
                || nome.Propname.Inherits(prop) == 1) {
            return OuterValue(el, prop, depth);
        }
        return InitialInto(prop);
    }

    // The originating element's own computed value, which is what a
    // pseudo-element inherits.
    private string[] OuterValue(int el, int prop, int depth) {
        nome.Resolver.Resolved v = Resolver_().Value(el, prop, depth);
        if (v.Initial) {
            return InitialInto(prop);
        }
        return new string[] { System.Text.Encoding.UTF8.GetString(v.Text) };
    }

    // A property's initial value, and the guaranteed-invalid one for a custom
    // property nothing registered.
    private string[] InitialInto(int prop) {
        if (nome.Custom.CpIsCustom(prop) == 1) {
            byte[] t = Resolver_().RegisteredInitial(prop);
            if (t == null) {
                return null;
            }
            return new string[] { System.Text.Encoding.UTF8.GetString(t) };
        }
        return new string[] { InitialText(prop) };
    }

    // The property table's own initial value, as text.
    private static string InitialText(int prop) {
        int at = nome.Propname.InitialAt(prop);
        int span = nome.Propname.InitialLen(prop);
        var b = new byte[span];
        for (int i = 0; i < span; i++) {
            b[i] = (byte) nome.Propname.InitialChar(at + i);
        }
        return System.Text.Encoding.UTF8.GetString(b);
    }

    // Whether any stylesheet has a rule about one particular generated
    // pseudo-element.
    //
    // ASKED BEFORE THE ARENA IS BUILT, because building one is a cascade: a
    // document with no `::before` rule anywhere would otherwise pay for three
    // cascades to fetch nothing.
    //
    // A `style` ATTRIBUTE CANNOT NAME ONE, which is why this reads `Sheets` and
    // not `SheetAt`: an attribute has no selector.
    //
    // AND ONLY ONE OF ITS TWO ANSWERS IS A RULE. Saying NO when a rule names one
    // loses an image. Saying YES when none does costs a cascade over an arena that
    // ends up empty and changes no answer, so a mutation that makes this
    // over-eager SURVIVES -- it guards against work, and the work is invisible.
    private bool DeclaresPseudo(int code) {
        var bounds = nome.Port.NewCells();
        foreach (nome.StyleSheet sh in Sheets) {
            if (sh == null || sh.Rules == null) {
                continue;
            }
            for (int r = 0; r < nome.Sheet.RuleCount(sh.Rules); r++) {
                int b = nome.Sheet.RuleAt(sh.Rules, r, nome.Sheet.RfSel());
                int span = nome.Sheet.RuleAt(sh.Rules, r,
                                             nome.Sheet.RfSelLen());
                if (b < 0 || span <= 0) {
                    continue;
                }
                int stop = b + span;
                int n = nome.Selectors.SelectorCount(sh.Sels, b);
                for (int k = 0; k < n; k++) {
                    int at = nome.Selectors.SelectorAt(sh.Sels, b, k);
                    if (at < 0) {
                        continue;
                    }
                    if (nome.Cascade.CcMemberPseudo(sh.Sels, bounds, at, stop)
                            == code) {
                        return true;
                    }
                }
            }
        }
        return false;
    }

    // What a PSEUDO-ELEMENT declared FOR ITSELF: the winning declaration's text
    // with every `var()` gone, and the sheet a reference in it resolves against --
    // or null.
    //
    // ITS OWN AND NOT THE INHERITED ONE, which is the bound that keeps the image
    // store from holding the same picture four times over: a pseudo-element
    // inherits from its originating element (D776), so
    // `ul { list-style-image: url(x) }` is already fetched under the element's key.
    private string[] PseudoOwn(nome.Engine e, int el, string pseudo, int prop) {
        nome.Port.Cells st = PseudoStyle(e, pseudo);
        if (st == null) {
            return null;
        }
        int own = nome.Computed.SvFind(st, nome.Port.NewCells(), el, prop, 0, 1);
        if (own < 0) {
            return null;
        }
        string[] t = PseudoText(e, el, pseudo, st, own, 0);
        if (t == null || t[0].Length == 0) {
            return null;
        }
        return new string[] { t[0], InnerBase(SheetAt(
            nome.Computed.SvAt(st, own, nome.Computed.VfSheet()))) };
    }

    // That over ONE arena, because a PSEUDO-ELEMENT's cascade is an arena of its
    // own (D773) and a property no element declares may still be declared on one:
    // `p::before { background-image: url(x) }` puts nothing in the element arena
    // at all. D778.
    private System.Collections.Generic.List<int> UrlPropertiesOf(
            nome.Port.Cells style) {
        var seen = new System.Collections.Generic.List<int>();
        int rows = nome.Computed.SvCount(style);
        for (int r = 0; r < rows; r++) {
            if (nome.Computed.SvAt(style, r, nome.Computed.VfOverall()) != 1) {
                continue;
            }
            int prop = nome.Computed.SvAt(style, r, nome.Computed.VfProp());
            if (seen.Contains(prop) || nome.Custom.CpIsCustom(prop) == 1) {
                continue;
            }
            byte[] raw = DeclText(
                nome.Computed.SvAt(style, r, nome.Computed.VfSheet()),
                nome.Computed.SvAt(style, r, nome.Computed.VfDecl()));
            if (raw.Length == 0) {
                continue;
            }
            if (!nome.Resolver.HasVar(raw)) {
                var toks = nome.Port.NewCells();
                nome.Csstokens.CssTokenize(toks, raw);
                int n = nome.Port.CellsLen(toks);
                if (nome.Sheet.UrlRef(raw, toks, 0, n) < 0
                        && nome.Imageset.IsFind(raw, toks, 0, n) < 0) {
                    continue;
                }
            }
            seen.Add(prop);
        }
        return seen;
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
        nome.Resolver.Resolved v = Resolver_().Value(el, row, 0);
        if (!v.Initial) {
            return System.Text.Encoding.UTF8.GetString(v.Text);
        }
        if (nome.Custom.CpIsCustom(row) == 1) {
            return "";
        }
        int at = nome.Propname.InitialAt(row);
        int span = nome.Propname.InitialLen(row);
        var b = new byte[span];
        for (int i = 0; i < span; i++) {
            b[i] = (byte) nome.Propname.InitialChar(at + i);
        }
        return System.Text.Encoding.UTF8.GetString(b);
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
    // The nodes an image `content` item made, so `display` can say they are
    // replaced.
    private readonly System.Collections.Generic.HashSet<int> pimg =
        new System.Collections.Generic.HashSet<int>();

    // The `pgen` arena the box tree takes: what the cascade decided is in each
    // element's `::before` and `::after`, and the text nodes that content is in.
    //
    // WHO FILLS `pgen` OUTSIDE A GATE (D774): `bt-build` takes the arena and a
    // module cannot make one (D208 -- the walk over elements is the host's), so the
    // host is where the content value becomes a box.
    //
    // ON DEMAND AND KEPT: a document never asked for a box tree resolves no content
    // and the nodes it would have made are not in its text arena, which is what
    // keeps `Marshal` the same bytes for a document nobody asked. AND KEPT ACROSS A
    // RE-CASCADE, where the pseudo arenas are dropped: this is asked AFTER the
    // resolve phase because a box tree is stage 2 and resolving is stage 1 (SPEC
    // §2.1, §2.2), and dropping instead would LEAK the nodes the first pass made
    // rather than undo them.
    public nome.Port.Cells Generated(nome.Engine e) {
        if (pgen != null) {
            return pgen;
        }
        var outp = nome.Port.NewCells();
        System.Collections.Generic.List<int> els = Elements();
        int max = 0;
        foreach (int el in els) {
            if (el > max) {
                max = el;
            }
        }
        // ONE ROW PER NODE UP TO THE LAST ELEMENT, and `ot-none` in every cell --
        // which is what a node past the end reads, so a row nobody filled is a node
        // with no generated content rather than one with an empty box.
        for (int i = 0; i <= max; i++) {
            for (int f = 0; f < nome.Boxtree.PgStride(); f++) {
                nome.Port.CellsPush(outp, nome.Display.OtNone());
            }
        }
        foreach (int el in els) {
            // THE ELEMENT'S OWN CONTENT FIRST, although its slot is the third
            // (D780): `contents` may be used once per element and the order the
            // section gives is element, `::before`, `::after`, so whether a
            // pseudo-element MAY claim the descendants is an answer both of them
            // need before either is asked.
            bool free = !GenerateSelf(e, outp, el);
            if (Generate(e, outp, el, nome.Boxtree.PgBefore(), "before", free)) {
                free = false;
            }
            Generate(e, outp, el, nome.Boxtree.PgAfter(), "after", free);
            // AND THE MARKER, whose content is the FIRST of §3.2's four ordered
            // conditions.
            GenerateMarker(e, outp, el);
        }
        pgen = outp;
        return outp;
    }

    // An element's own `content`: its descendants, nothing at all, or the
    // characters it names. AND IT ANSWERS WHETHER THE ELEMENT KEPT ITS DESCENDANTS,
    // which is what a pseudo-element has to know before it may claim them (D780).
    private bool GenerateSelf(nome.Engine e, nome.Port.Cells pg, int el) {
        // AND NOTHING DECLARED IS `normal` AND NOT THE EMPTY STRING: `Value`
        // answers the INITIAL value when nothing declared the property, and
        // `content`'s initial value is `normal` -- so a branch for "" was a branch
        // no document could reach, and a mutation turning its answer around left
        // every gate green (D780).
        byte[] tb = System.Text.Encoding.UTF8.GetBytes(Value(el, "content").Trim());
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, tb);
        int n = nome.Port.CellsLen(toks);
        int b = el * nome.Boxtree.PgStride()
              + nome.Boxtree.PgSelf() * nome.Boxtree.PgSize();
        int kind = nome.Contentlist.ClValue(tb, toks, 0, n);
        if (kind == nome.Contentlist.ClNone()) {
            nome.Port.CellsSet(pg, b, nome.Boxtree.PgEmpty());
            return false;
        }
        if (kind == nome.Contentlist.ClList()) {
            // AND `contents` IS THE DESCENDANTS, which is `pg-keeps` and not a text
            // box with no characters in it.
            if (HoldsContents(tb, toks, n)) {
                return true;
            }
            // AND THE PSEUDO IS 0, BECAUSE THIS IS THE ELEMENT'S OWN `content`
            // (D736): the third slot is the element itself.
            int node = ContentNode(tb, toks, n, el, ContentRow(), 0);
            nome.Port.CellsSet(pg, b, nome.Boxtree.PgText());
            nome.Port.CellsSet(pg, b + 2, node + 1);
            return false;
        }
        // `normal` ON AN ELEMENT IS `contents`, which is the default and is zero.
        return true;
    }

    // One pseudo-element of one element: its content value read, its characters put
    // in a node, and its row written.
    //
    // NOTHING DECLARED IS NO BOX, and so is `normal` -- css-content-3 §2 says
    // `normal` computes to `none` on the `::before` and `::after` pseudo-elements.
    private bool Generate(nome.Engine e, nome.Port.Cells pg, int el, int slot,
                          string name, bool free) {
        string txt = PseudoWinner(e, el, name, "content");
        if (txt.Trim().Length == 0) {
            return false;
        }
        byte[] tb = System.Text.Encoding.UTF8.GetBytes(txt);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, tb);
        int n = nome.Port.CellsLen(toks);
        if (nome.Contentlist.ClValue(tb, toks, 0, n)
                != nome.Contentlist.ClList()) {
            return false;
        }
        // THE ITEMS THIS BUILD CAN RESOLVE ARE STRINGS, and the rest are other
        // modules' answers: a counter is `nome.counters`', a quote is
        // `nome.quotes`', an `attr()` is the DOM's. An item this does not resolve
        // CONTRIBUTES NOTHING rather than stopping the box.
        int node = ContentNode(tb, toks, n, el, ContentRow(), PseudoCode(name));
        // AND THE DISPLAY IS THE PSEUDO-ELEMENT'S OWN, with `inline` where nothing
        // said -- which is `display`'s initial value.
        int outer = nome.Display.OtInline();
        int inner = nome.Display.ItFlow();
        string dv = PseudoWinner(e, el, name, "display").Trim();
        if (dv.Length > 0) {
            byte[] vb = System.Text.Encoding.UTF8.GetBytes(dv);
            var dtoks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(dtoks, vb);
            var parsed = nome.Port.NewCells();
            if (nome.Display.DpParse(parsed, vb, dtoks, 0,
                    nome.Port.CellsLen(dtoks)) == 1) {
                outer = nome.Port.CellsAt(parsed, 0);
                inner = nome.Port.CellsAt(parsed, 1);
            }
        }
        int b = el * nome.Boxtree.PgStride() + slot * nome.Boxtree.PgSize();
        nome.Port.CellsSet(pg, b, outer);
        nome.Port.CellsSet(pg, b + 1, inner);
        // AND `contents` IS THE ELEMENT'S DESCENDANTS, WHICH IS -1 (D780) -- AND
        // ONLY IF THEY ARE STILL FREE, which is the section's `once per element`.
        if (free && HoldsContents(tb, toks, n)) {
            nome.Port.CellsSet(pg, b + 2, -1);
            return true;
        }
        // PLUS ONE, because 0 is a real node and an empty arena has to read as
        // nothing -- `pg-text-node`'s own arithmetic.
        nome.Port.CellsSet(pg, b + 2, node + 1);
        return false;
    }

    // The `::marker`'s own `content`, which is §3.2's first condition -- and the
    // only one of the four a cascade can settle on its own.
    private void GenerateMarker(nome.Engine e, nome.Port.Cells pg, int el) {
        int b = el * nome.Boxtree.PgStride()
              + nome.Boxtree.PgMarker() * nome.Boxtree.PgSize();
        string txt = PseudoWinner(e, el, "marker", "content").Trim();
        byte[] tb = System.Text.Encoding.UTF8.GetBytes(txt);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, tb);
        int n = nome.Port.CellsLen(toks);
        int kind = nome.Contentlist.ClNormal();
        if (txt.Length > 0) {
            kind = nome.Contentlist.ClValue(tb, toks, 0, n);
        }
        if (kind == nome.Contentlist.ClList()) {
            int node = ContentNode(tb, toks, n, el, ContentRow(),
                                   nome.Selectors.PsMarker());
            // PLUS ONE, and `mk-content` is zero -- so an empty arena reads as
            // `mk-unsaid` and a caller that says this says something.
            nome.Port.CellsSet(pg, b, nome.Marker.MkContent() + 1);
            nome.Port.CellsSet(pg, b + 2, node + 1);
            return;
        }
        // AND §3.2'S SECOND CONDITION IS THE MARKER IMAGE (D778), reached only when
        // the first is false. `none` IS NOT `normal` AND STOPS HERE: `content: none`
        // on a ::marker is still condition ONE and means a marker box with no
        // contents, so falling through to the image would settle P3.19's leaf
        // wrongly and silently.
        if (kind != nome.Contentlist.ClNormal()) {
            return;
        }
        // THE ::marker'S OWN `list-style-image`, WHICH IS THE ELEMENT'S. §3.3 asks
        // about `the element` and the ::marker INHERITS the property (D776), and
        // `ImageOfRow` falls back to the element's key.
        int inode = ImageNode(el, nome.Propname.RowListStyleImage(),
                              nome.Selectors.PsMarker(), 0);
        if (inode < 0) {
            // AND §3.2'S THIRD CONDITION IS THE MARKER STRING (D862).
            MarkerString(pg, el, b);
            return;
        }
        nome.Port.CellsSet(pg, b, nome.Marker.MkImage() + 1);
        nome.Port.CellsSet(pg, b + 2, inode + 1);
        // AND THE SPACE IS A SECOND NODE (D749), which is §3.2's own `followed by a
        // text run consisting of a single space` -- the part most implementations
        // forget until a test notices the image and the text touching. AND IT IS
        // CHAINED TO THE IMAGE (D779).
        int at = nome.Port.CellsLen(Text);
        nome.Port.CellsPush(Text, nome.Marker.MkSpaceCp());
        int space = nome.Dom.NewNode(Nodes, nome.Dom.NkText(), at,
                                     nome.Port.CellsLen(Text) - at);
        nome.Dom.NodePut(Nodes, inode, nome.Dom.NfNext(), space);
    }

    // The `disp` arena the box tree takes: `dp-size` cells per NODE, holding the
    // outer and inner display type, the list-item flag, and which kind of unusual
    // element it is.
    //
    // WHO FILLS `disp` OUTSIDE A GATE (D777), which had the same answer as `pgen`'s
    // leaf: a computed value is TEXT until something parses it, and kin cannot hold
    // a collection of stylesheets (D208). It had been written three times instead --
    // in the driver's boxtree stage, in `bb boxtree`'s harness, and in
    // `bb driverboxtree`'s comparison of the two.
    //
    // ONE ROW PER NODE AND NOT PER ELEMENT, because `Generated` makes nodes -- a
    // text node for a `::before`'s characters and an ELEMENT node for an image
    // (D737) -- and an image node's row is what says it is replaced.
    //
    // AND `block flow` IS THE DEFAULT ROW rather than `display`'s initial `inline`:
    // every element in a document has a computed `display`, so a row nobody filled
    // belongs to a node that is NOT an element, and the box tree reads such a node
    // as a text box without asking its row.
    public nome.Port.Cells Display(nome.Engine e) {
        if (disp != null) {
            return disp;
        }
        // THE GENERATED CONTENT FIRST, because it makes the nodes this has to cover
        // -- and it is resolved on demand, so asking for it here is what makes a box
        // tree one question and not two.
        Generated(e);
        var outp = nome.Port.NewCells();
        int count = nome.Port.CellsLen(Nodes) / nome.Dom.NodeStride();
        for (int i = 0; i < count; i++) {
            nome.Port.CellsPush(outp, nome.Display.OtBlock());
            nome.Port.CellsPush(outp, nome.Display.ItFlow());
            nome.Port.CellsPush(outp, 0);
            nome.Port.CellsPush(outp, nome.Tags.UnNone());
            // AND `list-style-position`, whose INITIAL VALUE is `outside` -- so
            // a node the walk below never reaches reads the right answer.
            nome.Port.CellsPush(outp, nome.Display.LpOutside());
            // AND `dp-skips`, 0: `content-visibility`'s initial skips nothing.
            nome.Port.CellsPush(outp, 0);
            // AND `dp-caption-side`, `top`, the initial value (D875).
            nome.Port.CellsPush(outp, nome.Display.CpTop());
        }
        var parsed2 = nome.Port.NewCells();
        foreach (int el in Elements()) {
            string v = Value(el, "display");
            if (v.Length == 0) {
                continue;
            }
            byte[] vb = System.Text.Encoding.UTF8.GetBytes(v);
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, vb);
            if (nome.Display.DpParse(parsed2, vb, toks, 0,
                    nome.Port.CellsLen(toks)) != 1) {
                continue;
            }
            for (int f = 0; f < nome.Display.DpSize(); f++) {
                nome.Port.CellsSet(outp, el * nome.Display.DpSize() + f,
                                   nome.Port.CellsAt(parsed2, f));
            }
            // WHICH KIND OF UNUSUAL ELEMENT, which is the host's to say because it
            // is about the ELEMENT and `dp-parse` is handed a token range.
            //
            // AND THE NAME IS NOT THE WHOLE ANSWER (D745): HTML §15.4 says eight
            // elements CAN BE replaced and four of them only when they represent
            // their resource. THIS SAYS `rp-unsaid` AND DOES NOT ASK THE RESOLVE
            // PHASE, which is a bound and not an oversight: that phase answers for
            // an `<img>` and nothing else, so asking would settle one of the four
            // and leave `<object>`, `<embed>` and `<iframe>` where they are -- and
            // it would make a box tree depend on whether a fetch succeeded.
            byte[] nb = System.Text.Encoding.UTF8.GetBytes(TagName(el));
            var nt = nome.Port.NewCells();
            foreach (byte c in nb) {
                nome.Port.CellsPush(nt, c & 0xff);
            }
            int cn = nome.Tags.UnusualCond(nt, 0, nb.Length);
            int rep = Represents(el, cn);
            nome.Port.CellsSet(outp,
                el * nome.Display.DpSize() + nome.Display.DpReplaced(),
                nome.Tags.UnEffective(
                    nome.Tags.UnusualOf(nt, 0, nb.Length), cn, rep));
            // 15.4.1'S ONE PROSE OVERRIDE, which no stylesheet can express: `the
            // user agent is expected to force its display property to compute to
            // none, IRRESPECTIVE OF CSS RULES`. So it is written AFTER the
            // cascade's answer was copied in, because overriding it is the whole
            // point -- and it is the only place this arena contradicts a computed
            // value.
            if (nome.Tags.UnForcesNone(cn, rep) == 1) {
                nome.Port.CellsSet(outp,
                    el * nome.Display.DpSize() + nome.Display.DpOuter(),
                    nome.Display.OtNone());
            }
            // WHERE THIS ELEMENT'S MARKER SITS -- css-lists-3 3.5, a question
            // about `list-style-position`, and NOTHING READ IT UNTIL NOW. HTML's
            // quirks-mode sheet says `li { list-style-position: inside }` and
            // that sheet has worked since D519, so a quirks-mode list item has
            // computed `inside` all along and got an outside marker anyway.
            int lp = nome.Display.LpOutside();
            if (Value(el, "list-style-position").Trim() == "inside") {
                lp = nome.Display.LpInside();
            }
            nome.Port.CellsSet(outp,
                el * nome.Display.DpSize() + nome.Display.DpPosition(), lp);
            // AND WHETHER IT SKIPS ITS CONTENTS (D858): `content-visibility:
            // hidden`. `auto` does not (SPEC §2.2).
            if (Value(el, "content-visibility").Trim() == "hidden") {
                nome.Port.CellsSet(outp,
                    el * nome.Display.DpSize() + nome.Display.DpSkips(), 1);
            }
            // AND WHICH END OF ITS TABLE A CAPTION GOES AT (D875).
            if (Value(el, "caption-side").Trim() == "bottom") {
                nome.Port.CellsSet(outp, el * nome.Display.DpSize()
                    + nome.Display.DpCaptionSide(), nome.Display.CpBottom());
            }
            // AND A FLOAT INSIDE INLINE CONTENT IS AN ATOMIC (P3.13 inline
            // floats S3): CSS 2.1 §9.7 blockifies a float, and the box tree
            // keeps it OUTER-INLINE where it is -- its placeholder in the
            // text is its anchor, and §9.2.1's all-block-or-all-inline
            // invariant is kept -- so only the INNER half is blockified,
            // `flow` to `flow-root`, the inline-block shape `PaAtomicBox`
            // already treats as one box.
            if (nome.Port.CellsAt(outp, el * nome.Display.DpSize()) == nome.Display.OtInline()
                    && nome.Port.CellsAt(outp, el * nome.Display.DpSize() + 1) == nome.Display.ItFlow()
                    && Floats(el)) {
                nome.Port.CellsSet(outp, el * nome.Display.DpSize() + 1,
                    nome.Display.ItFlowRoot());
            }
        }
        // AND AN IMAGE NODE THE CONTENT PASS MADE IS AN ATOMIC INLINE, which is
        // D738's law: `inline flow-root` makes one U+FFFC in the paragraph and no
        // descent into it, where a text row would put no object in the run at all.
        foreach (int node in pimg) {
            nome.Port.CellsSet(outp, node * nome.Display.DpSize(),
                               nome.Display.OtInline());
            nome.Port.CellsSet(outp, node * nome.Display.DpSize() + 1,
                               nome.Display.ItFlowRoot());
            // AND IT IS REPLACED WITHOUT ASKING A NAME, which is the one place this
            // arena does not go through `unusual-of`: the node is not in the
            // document and its name is a label this pass chose, so the answer is
            // `un-replaced` directly -- and the condition is `cn-resource` with the
            // resource RESOLVED, which it is, because an image that did not resolve
            // never became a node.
            nome.Port.CellsSet(outp,
                node * nome.Display.DpSize() + nome.Display.DpReplaced(),
                nome.Tags.UnEffective(nome.Tags.UnReplaced(),
                    nome.Tags.CnResource(), nome.Tags.RpResource()));
        }
        disp = outp;
        return outp;
    }

    // `content`'s own property row, asked for by name once rather than spelled
    // anywhere.
    private static int ContentRow() {
        byte[] nb = System.Text.Encoding.UTF8.GetBytes("content");
        return nome.Propname.PropertyRow(nb, 0, nb.Length);
    }

    // Whether a content list names `contents` at all.
    //
    // THE ITEM AND NOT THE WHOLE VALUE, because `contents` is one alternative of a
    // `<content-list>` and may be written beside others -- and css-content-3 marks
    // what that means as an open question. nome's answer is D736's: the DESCENDANTS
    // WIN and the rest of the list is dropped.
    private static bool HoldsContents(byte[] tb, nome.Port.Cells toks, int n) {
        var items = nome.Port.NewCells();
        nome.Contentlist.ClRead(tb, toks, 0, n, items);
        for (int i = 0; i < nome.Contentlist.ClCount(items); i++) {
            if (nome.Contentlist.ClKind(items, i)
                    == nome.Contentlist.CiContents()) {
                return true;
            }
        }
        return false;
    }

    // Whether an `<image>` written at this token NAMES A URL, which is the one
    // question that decides whether the resolve phase gave it an index. A gradient
    // does not -- so it is an image item the store has nothing for, and it must not
    // consume a key some other item owns.
    private static bool UrlBearing(byte[] tb, nome.Port.Cells toks, int t,
                                   int end) {
        if (nome.Imageset.IsAt(tb, toks, t) == 1) {
            return true;
        }
        return nome.Sheet.UrlHere(tb, toks, t, end) >= 0;
    }

    // An `<img>` ELEMENT node for an image a `content` value named, or -1 where the
    // resolve phase did not reach one.
    //
    // AN ELEMENT NODE AND NOT A TEXT ONE (D737): a replaced box takes its own
    // `display` from `disp`, and `Display` gives this node the row that says
    // `inline flow-root` and replaced -- so the box tree has one branch and learns
    // nothing about images.
    //
    // AND IT IS NAMED `img`, because the notation shows a box's NODE and a reader of
    // `before[img[]]` should see what it is. Nothing appends it to the tree, so no
    // selector can match it and no walk reaches it.
    // THE `list-item` COUNTER'S VALUES AND THE PREDEFINED SYMBOLS, made the
    // first time a marker asks (D862).
    private System.Collections.Generic.Dictionary<int, int> liValues;
    private readonly nome.Port.Cells csSymbols = nome.Port.NewCells();

    /// `text-align` as `pa-line-offset`'s logical code and whether the
    /// direction is right to left, `left` and `right` resolved (D866).
    private int[] TextAlign(int el) {
        int rtl = Value(el, "direction").Trim() == "rtl" ? 1 : 0;
        string t = Value(el, "text-align").Trim();
        int a = nome.Lines.LnStart();
        if (t == "end") a = nome.Lines.LnEnd();
        if (t == "center") a = nome.Lines.LnCenter();
        if (t == "justify") a = nome.Lines.LnJustify();
        if (t == "left" && rtl == 1) a = nome.Lines.LnEnd();
        if (t == "right" && rtl == 0) a = nome.Lines.LnEnd();
        return new int[] {a, rtl};
    }

    /// `white-space` as `pa-white-space`'s mode, read from its two longhands:
    /// the cascade expands the shorthand into them (D869).
    /// <summary>`vertical-align` as `nome.linebox`'s keyword and shift (D900);
    /// see the Go host.</summary>
    private (int, int) VerticalAlign(int el, int size, int lh) {
        string v = Value(el, "vertical-align").Trim();
        switch (v) {
            case "": case "baseline": return (nome.Linebox.LbBaseline(), 0);
            case "sub": return (nome.Linebox.LbSub(),
                nome.Linebox.LbScriptShift(nome.Linebox.LbSub(), size));
            case "super": return (nome.Linebox.LbSuper(),
                nome.Linebox.LbScriptShift(nome.Linebox.LbSuper(), size));
            case "text-top": return (nome.Linebox.LbTextTop(), 0);
            case "text-bottom": return (nome.Linebox.LbTextBottom(), 0);
            case "middle": return (nome.Linebox.LbMiddle(), 0);
            case "top": return (nome.Linebox.LbTop(), 0);
            case "bottom": return (nome.Linebox.LbBottom(), 0);
        }
        if (v.EndsWith("%")) {
            if (double.TryParse(v.Substring(0, v.Length - 1).Trim(),
                    System.Globalization.NumberStyles.Float,
                    System.Globalization.CultureInfo.InvariantCulture, out double p)) {
                return (nome.Linebox.LbLength(), (int) (lh * p / 100));
            }
            return (nome.Linebox.LbBaseline(), 0);
        }
        return (nome.Linebox.LbLength(), LengthIn(el, "vertical-align", v));
    }

    /// <summary>The document's faces as `nome.fontpick` reads them (D898); see
    /// the Go host.</summary>
    private sealed class FaceSet {
        public readonly nome.Port.Cells Faces = nome.Port.NewCells();
        public readonly nome.Port.Cells Names = nome.Port.NewCells();
        public readonly nome.Port.Cells Text = nome.Port.NewCells();
        public readonly System.Collections.Generic.Dictionary<int, int> Memo = new();
        public readonly System.Collections.Generic.Dictionary<int, int> Weights = new();
        public readonly System.Collections.Generic.Dictionary<(int, int), int> Drawing = new();
        // Each face's `unicode-range` (D916), empty for every character.
        public readonly System.Collections.Generic.List<nome.Port.Cells> Ranges = new();
    }

    private FaceSet MakeFaceSet() {
        var fs = new FaceSet();
        for (int i = 0; i < FaceCount(); i++) {
            byte[] b = System.Text.Encoding.UTF8.GetBytes(faces[i].Descr);
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, b);
            nome.Fontpick.FpDescribe(b, toks, fs.Faces, fs.Names, fs.Text,
                nome.Port.NewCells(), nome.Port.NewCells());
            var r = nome.Port.NewCells();
            nome.Fontpick.FpRangeOf(b, toks, r);
            fs.Ranges.Add(r);
        }
        return fs;
    }

    /// <summary>The face an element's text is drawn in (D898); see the Go
    /// host's `faceOf`.</summary>
    private int FaceOf(FaceSet fs, int el) {
        if (fs.Memo.TryGetValue(el, out int hit)) return hit;
        byte[] b = System.Text.Encoding.UTF8.GetBytes(Value(el, "font-family") + ";"
            + Value(el, "font-weight") + ";" + Value(el, "font-style") + ";"
            + Value(el, "font-stretch"));
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        int inherited = WeightOf(fs, nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent()));
        int f = nome.Fontpick.FpChoose(b, toks, fs.Faces, fs.Names, fs.Text,
            nome.Port.NewCells(), nome.Port.NewCells(), 0, inherited,
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        if (f < 0) f = 0;
        fs.Memo[el] = f;
        return f;
    }

    /// <summary>An element's COMPUTED `font-size` in LayoutUnits (D901); see
    /// the Go host's `fontSizeOf`.</summary>
    private int FontSizeOf(int el) {
        int root = Cfg.RootFontSize;
        if (el < 0 || nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) {
            return root;
        }
        if (fsizes.TryGetValue(el, out int hit)) return hit;
        int size = root;
        int row = PropRow("font-size");
        if (row != NO_ROW) {
            nome.Resolver.Resolved r = Resolver_().Value(el, row, 0);
            if (!r.Initial) {
                if (r.At >= 0 && r.At != el) {
                    size = FontSizeOf(r.At);
                } else {
                    int fbase = FontSizeOf(nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent()));
                    size = fbase;
                    byte[] b = System.Text.Encoding.UTF8.GetBytes(
                        System.Text.Encoding.UTF8.GetString(r.Text).Trim());
                    var toks = nome.Port.NewCells();
                    nome.Csstokens.CssTokenize(toks, b);
                    int n = nome.Port.CellsLen(toks);
                    int px = nome.Cssvalues.AbsFontSize(b, toks, 0, n, fbase, root);
                    if (px >= 0) {
                        size = px;
                    } else {
                        var ctx = nome.Port.NewCells();
                        nome.Cssvalues.CtxFill(ctx, fbase, root, 0, 0, 0, 0,
                            Cfg.ViewportWidth, Cfg.ViewportHeight, 0);
                        nome.Port.CellsSet(ctx, nome.Cssvalues.CxBasis(), fbase);
                        nome.Port.CellsSet(ctx, nome.Cssvalues.CxBasisOk(), 1);
                        var stack = nome.Port.NewCells();
                        if (nome.Cssvalues.AbsLength(nome.Port.NewCells(), nome.Port.NewCells(),
                                stack, ctx, b, toks, 0, n) == nome.Cssvalues.EvLength()) {
                            size = nome.Cssvalues.MathValue(stack);
                        }
                    }
                }
            }
        }
        fsizes[el] = size;
        return size;
    }

    /// <summary>The element a property's winning declaration was written on
    /// (D902); see the Go host's `writerOf`.</summary>
    private int WriterOf(int el, string prop) {
        if (el < 0) return el;
        int row = PropRow(prop);
        if (row == NO_ROW) return el;
        nome.Resolver.Resolved r = Resolver_().Value(el, row, 0);
        if (!r.Initial && r.At >= 0) return r.At;
        return el;
    }

    /// <summary>One of an element's lengths with `em` its writer's font size
    /// (D902); see the Go host's `lengthIn`.</summary>
    private int LengthIn(int el, string prop, string text) {
        if (text.Trim().Length == 0) return 0;
        var ctx = nome.Port.NewCells();
        nome.Cssvalues.CtxFill(ctx, FontSizeOf(WriterOf(el, prop)), Cfg.RootFontSize,
            0, 0, 0, 0, Cfg.ViewportWidth, Cfg.ViewportHeight, 0);
        return LengthWith(ctx, text);
    }

    /// <summary>A length with a percentage in it, split for layout (D906); see
    /// the Go host's `lengthSplit`.</summary>
    private int[] LengthSplit(int el, string prop, string text) {
        byte[] b = System.Text.Encoding.UTF8.GetBytes(text.Trim());
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        var ctx = nome.Port.NewCells();
        nome.Cssvalues.CtxFill(ctx, FontSizeOf(WriterOf(el, prop)), Cfg.RootFontSize,
            0, 0, 0, 0, Cfg.ViewportWidth, Cfg.ViewportHeight, 0);
        var outs = nome.Port.NewCells();
        if (nome.Cssvalues.AbsLengthSplit(nome.Port.NewCells(), nome.Port.NewCells(),
                nome.Port.NewCells(), ctx, b, toks, 0, nome.Port.CellsLen(toks), outs) != 1) {
            return null;
        }
        return new int[] {nome.Port.CellsAt(outs, 0), nome.Port.CellsAt(outs, 1)};
    }

    /// <summary>An element's used `line-height`, or nought for `normal` (D902);
    /// see the Go host's `lineHeightOf`.</summary>
    private int LineHeightOf(int el) {
        string t = Value(el, "line-height").Trim();
        if (t.Length == 0 || t == "normal") return 0;
        var inv = System.Globalization.CultureInfo.InvariantCulture;
        var fl = System.Globalization.NumberStyles.Float;
        if (double.TryParse(t, fl, inv, out double lv)) {
            return (int) System.Math.Floor(lv * FontSizeOf(el) + 0.5);
        }
        if (t.EndsWith("%")) {
            if (double.TryParse(t.Substring(0, t.Length - 1).Trim(), fl, inv, out double pv)) {
                return (int) System.Math.Floor(pv * FontSizeOf(WriterOf(el, "line-height")) / 100 + 0.5);
            }
            return 0;
        }
        return LengthIn(el, "line-height", t);
    }

    /// <summary>Whether face `j` can draw `cp` (D916); see the Go host's
    /// `covers`.</summary>
    private bool Covers(FaceSet fs, int j, int cp) {
        if (j < 0 || j >= fs.Ranges.Count) return false;
        if (nome.Cmap.GlyphFor(FaceBytes(j), cp) <= 0) return false;
        var r = fs.Ranges[j];
        return nome.Urange.UrCount(r) == 0 || nome.Urange.UrCovers(r, cp) == 1;
    }

    /// <summary>The face that draws `cp` for `el` when its own cannot (D915);
    /// see the Go host's `faceDrawing`.</summary>
    private int FaceDrawing(FaceSet fs, int el, int cp) {
        if (fs.Drawing.TryGetValue((el, cp), out int hit)) return hit;
        var has = nome.Port.NewCells();
        for (int j = 0; j < FaceCount(); j++) {
            nome.Port.CellsPush(has, Covers(fs, j, cp) ? 1 : 0);
        }
        byte[] b = System.Text.Encoding.UTF8.GetBytes(Value(el, "font-family") + ";"
            + Value(el, "font-weight") + ";" + Value(el, "font-style") + ";"
            + Value(el, "font-stretch"));
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        int inherited = WeightOf(fs, nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent()));
        int f = nome.Fontpick.FpChooseDrawing(b, toks, fs.Faces, fs.Names, fs.Text, has, cp,
            inherited, nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells());
        fs.Drawing[(el, cp)] = f;
        return f;
    }

    /// <summary>An element's computed `font-weight` as a number (D898); see
    /// the Go host.</summary>
    private int WeightOf(FaceSet fs, int el) {
        if (el < 0 || nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) != nome.Dom.NkElement()) {
            return 400 * nome.Fontmatch.FmOne();
        }
        if (fs.Weights.TryGetValue(el, out int hit)) return hit;
        byte[] b = System.Text.Encoding.UTF8.GetBytes(Value(el, "font-weight"));
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, b);
        int inherited = WeightOf(fs, nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent()));
        int w = nome.Fontpick.FpComputedWeight(b, toks, 0, nome.Port.CellsLen(toks),
            inherited, nome.Port.NewCells(), nome.Port.NewCells());
        fs.Weights[el] = w;
        return w;
    }

    /// <summary>`nome.linebox`'s arena, one row per box (D896); see the Go
    /// host.</summary>
    private nome.Port.Cells LineMetrics(nome.Engine e, int n, FaceSet fset,
            nome.Port.Cells model) {
        var outm = nome.Port.NewCells();
        bool have = FaceCount() > 0;
        // EACH BOX'S CHAIN PARENT (D935); see the Go host.
        var parents = nome.Port.NewCells();
        nome.Para.PaMetricParents(boxes, boxKids, Nodes, parents);
        // AND EACH BOX'S ANCESTOR ELEMENT, for a box with none of its own
        // (found in D1005): `PaLineBoxes` reads row `box` as the STRUT --
        // "the paragraph box's own metrics", §10.8 -- so an anonymous
        // block's row must take the enclosing element's, not nought
        // throughout.
        int[] boxParent = BoxParents(e);
        for (int b = 0; b < n; b++) {
            int el = BoxAt(e, b, nome.Boxtree.BfEl());
            if (el < 0) {
                el = AncestorEl(e, boxParent, b);
            }
            if (el >= 0 && nome.Dom.NodeAt(Nodes, el, nome.Dom.NfKind()) == nome.Dom.NkText()) {
                el = nome.Dom.NodeAt(Nodes, el, nome.Dom.NfParent());
            }
            // THE BOX'S OWN FACE (D898).
            byte[] face = have && el >= 0 ? FaceBytes(FaceOf(fset, el)) : null;
            int upem = face != null ? nome.Metrics.UnitsPerEm(face) : 0;
            int asc = 0, desc = 0, lh = 0, xh = 0;
            int vaAlign = nome.Linebox.LbBaseline(), vaShift = 0;
            if (el >= 0 && have && upem > 0) {
                int size = FontSizeOf(el);
                if (size > 0) {
                    asc = nome.Lu.LuScale(nome.Metrics.HheaAscender(face), size, upem);
                    desc = nome.Lu.LuScale(-nome.Metrics.HheaDescender(face), size, upem);
                    // THE X-HEIGHT `middle` centres on (D900), or half an em.
                    xh = size / 2;
                    int xhf = nome.Metrics.XHeight(face);
                    if (xhf > 0) xh = nome.Lu.LuScale(xhf, size, upem);
                }
                lh = LineHeightOf(el);
                if (lh <= 0) lh = asc + desc;
                (vaAlign, vaShift) = VerticalAlign(el, size, lh);
                // AND THE FONT'S OWN SCRIPT OFFSETS (D934).
                if (vaAlign == nome.Linebox.LbSub()) {
                    vaShift = nome.Linebox.LbScriptShiftFont(vaAlign, size,
                        nome.Metrics.SubscriptYOffset(face), upem);
                } else if (vaAlign == nome.Linebox.LbSuper()) {
                    vaShift = nome.Linebox.LbScriptShiftFont(vaAlign, size,
                        nome.Metrics.SuperscriptYOffset(face), upem);
                }
            }
            // AN ATOMIC INLINE WITH A SIZE IS ITS MARGIN BOX (D927); see the Go
            // host's `lineMetrics`. NOT A FLOAT'S (P3.13 inline floats S3):
            // its placeholder sits on the line with no advance and must not
            // make it a picture's height tall, so its row keeps its font's --
            // the strut of its own lines.
            if (el >= 0 && nome.Para.PaAtomicBox(boxes, b) == 1
                    && nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmFloat()) == 0
                    && ImageOf(el)[2] != 0) {
                int bs = nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmBlockSize());
                if (nome.Sizing.SzIsAuto(bs) == 0) {
                    int hgt = bs
                        + nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmEdgesBlockStart())
                        + nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmEdgesBlockEnd())
                        + nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmMarginBlockStart())
                        + nome.Blocklayout.BmAt(model, b, nome.Blocklayout.BmMarginBlockEnd());
                    asc = nome.Linebox.LbAtomicAscent(hgt, 0, 0, 1);
                    desc = nome.Linebox.LbAtomicDescent(hgt, 0, 0, 1);
                    lh = hgt;
                }
            }
            // THE PARENT IS THE STRUT; the Go host's comment has the rest.
            foreach (int v in new int[] {asc, desc, lh, vaAlign, vaShift,
                    nome.Para.PaMetricParent(parents, b), xh}) {
                nome.Port.CellsPush(outm, v);
            }
        }
        return outm;
    }

    /// <summary>`hyphens` as `nome.lines`' mode; `manual` is the initial value
    /// (D894).</summary>
    private int HyphensMode(int el) {
        string h = Value(el, "hyphens").Trim();
        if (h == "none") return nome.Lines.LnHyNone();
        if (h == "auto") return nome.Lines.LnHyAuto();
        return nome.Lines.LnHyManual();
    }

    /// <summary>Whether an element's language -- its nearest `lang` -- is
    /// English (D894).</summary>
    private bool EnglishAt(int el) {
        for (int e = el; e >= 0; e = nome.Dom.NodeAt(Nodes, e, nome.Dom.NfParent())) {
            if (nome.Dom.NodeAt(Nodes, e, nome.Dom.NfKind()) == nome.Dom.NkElement()
                    && HasAttr(e, "lang")) {
                string l = Attr(e, "lang").Trim().ToLowerInvariant();
                return l == "en" || l.StartsWith("en-");
            }
        }
        return false;
    }

    /// <summary>`text-transform` as `nome.casemap`'s mode (D890).</summary>
    private int TextTransform(int el) {
        // AND `full-width` AND `full-size-kana`, bits above the case (D910).
        int mode = nome.Casemap.TtNone();
        foreach (string w in Value(el, "text-transform").Split(
                     (char[]) null, System.StringSplitOptions.RemoveEmptyEntries)) {
            if (w == "uppercase") mode += nome.Casemap.TtUppercase();
            if (w == "lowercase") mode += nome.Casemap.TtLowercase();
            if (w == "capitalize") mode += nome.Casemap.TtCapitalize();
            if (w == "full-width") mode += nome.Casemap.TtFullWidth();
            if (w == "full-size-kana") mode += nome.Casemap.TtFullSizeKana();
        }
        // AND THE LANGUAGE (D911); see the Go host.
        if (mode % 4 != 0) {
            string l = LangOf(el);
            if (l == "tr" || l == "az") mode += nome.Casemap.TtLangTr();
            if (l == "lt") mode += nome.Casemap.TtLangLt();
        }
        return mode;
    }

    /// <summary>The primary subtag of an element's nearest `lang`, lowercased
    /// (D911).</summary>
    private string LangOf(int el) {
        for (int e = el; e >= 0; e = nome.Dom.NodeAt(Nodes, e, nome.Dom.NfParent())) {
            if (nome.Dom.NodeAt(Nodes, e, nome.Dom.NfKind()) == nome.Dom.NkElement()
                    && HasAttr(e, "lang")) {
                string l = Attr(e, "lang").Trim().ToLowerInvariant();
                int dash = l.IndexOf('-');
                return dash >= 0 ? l.Substring(0, dash) : l;
            }
        }
        return "";
    }

    private int WhiteSpace(int el) {
        string c = Value(el, "white-space-collapse").Trim();
        int collapse = c == "preserve" ? 1 : c == "preserve-breaks" ? 2
            : c == "break-spaces" ? 3 : 0;
        int wrap = Value(el, "text-wrap-mode").Trim() == "nowrap" ? 1 : 0;
        return nome.Para.PaWsMode(collapse, wrap);
    }

    /// css-lists-3 §3.2's third condition (D862): `list-style-type` as the
    /// marker's text -- a `<string>` as itself, a counter style through
    /// `cs-marker` at this item's `list-item` value, an unknown one as
    /// `decimal`. The Go half's comment has the rest.
    private void MarkerString(nome.Port.Cells pg, int el, int b) {
        string t = Value(el, "list-style-type").Trim();
        if (t == "" || t == "none") {
            return;
        }
        byte[] tb = System.Text.Encoding.UTF8.GetBytes(t);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, tb);
        int n = nome.Port.CellsLen(toks);
        if (n > 0 && nome.Port.CellsAt(toks, 0) == nome.Csstokens.CtString()) {
            int sn = ContentNode(tb, toks, n, el, ContentRow(),
                                 nome.Selectors.PsMarker());
            if (sn < 0) {
                return;
            }
            nome.Port.CellsSet(pg, b, nome.Marker.MkString() + 1);
            nome.Port.CellsSet(pg, b + 2, sn + 1);
            return;
        }
        nome.Port.Cells name = nome.Port.NewCells();
        foreach (char ch in t) { nome.Port.CellsPush(name, (int) ch); }
        int row = nome.Counterstyle.CsPredefined(name, 0, nome.Port.CellsLen(name));
        if (row < 0) {
            row = 0;
        }
        int rtl = Value(el, "direction").Trim() == "rtl" ? 1 : 0;
        nome.Port.Cells outc = nome.Port.NewCells();
        // AND ITS WRITING MODE, which a disclosure triangle points by (D873).
        int mode = WmCode(Value(el, "writing-mode"));
        nome.Counterstyle.CsMarker(row, ListItemValue(el), mode, rtl, outc,
            csSymbols, nome.Port.NewCells(), nome.Port.NewCells());
        int start = nome.Port.CellsLen(Text);
        for (int i = 0; i < nome.Port.CellsLen(outc); i++) {
            nome.Port.CellsPush(Text, nome.Port.CellsAt(outc, i));
        }
        int node = nome.Dom.NewNode(Nodes, nome.Dom.NkText(), start,
                                    nome.Port.CellsLen(Text) - start);
        nome.Port.CellsSet(pg, b, nome.Marker.MkString() + 1);
        nome.Port.CellsSet(pg, b + 2, node + 1);
    }

    /// An element's `list-item` counter value, css-lists-3 §4, resolved once
    /// over every element in tree order by `ct-resolve` (D862).
    private int ListItemValue(int el) {
        if (liValues == null) {
            liValues = new System.Collections.Generic.Dictionary<int, int>();
            System.Collections.Generic.List<int> els = Elements();
            System.Collections.Generic.Dictionary<int, int> row = new System.Collections.Generic.Dictionary<int, int>();
            for (int i = 0; i < els.Count; i++) {
                row[els[i]] = i;
            }
            nome.Port.Cells tree = nome.Port.NewCells();
            for (int i = 0; i < els.Count; i++) {
                int e = els[i];
                int parent = -1;
                for (int p = nome.Dom.NodeAt(Nodes, e, nome.Dom.NfParent()); p >= 0;
                     p = nome.Dom.NodeAt(Nodes, p, nome.Dom.NfParent())) {
                    if (row.ContainsKey(p)) {
                        parent = row[p];
                        break;
                    }
                }
                int prev = -1;
                for (int s = nome.Dom.NodeAt(Nodes, e, nome.Dom.NfPrev()); s >= 0;
                     s = nome.Dom.NodeAt(Nodes, s, nome.Dom.NfPrev())) {
                    if (row.ContainsKey(s)) {
                        prev = row[s];
                        break;
                    }
                }
                string disp = Value(e, "display").Trim();
                int boxed = disp == "none" ? 0 : 1;
                int li = disp.Contains("list-item") ? 1 : 0;
                int[] r = CounterRead(e, "counter-reset", 0);
                int[] inc = CounterRead(e, "counter-increment", 1);
                int[] cs = CounterRead(e, "counter-set", 0);
                nome.Counters.CtPushRow(tree, parent, prev, boxed, r[0], r[1],
                    inc[0], inc[1], cs[0], cs[1], li);
            }
            nome.Port.Cells sets = nome.Port.NewCells();
            nome.Port.Cells index = nome.Port.NewCells();
            nome.Counters.CtResolve(tree, nome.Counters.CtImplicit(), sets, index);
            for (int i = 0; i < els.Count; i++) {
                liValues[els[i]] = nome.Counters.CtValue(index, sets, i);
            }
        }
        return (liValues.TryGetValue(el, out int lv) ? lv : 0);
    }

    /// What one counter property says about `list-item`: whether it names it,
    /// and the amount, `dflt` for a bare name.
    private int[] CounterRead(int e, string prop, int dflt) {
        string v = Value(e, prop).Trim();
        if (v == "" || v == "none") {
            return new int[] {0, dflt};
        }
        byte[] vb = System.Text.Encoding.UTF8.GetBytes(v);
        nome.Port.Cells toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, vb);
        // `counter-reset` ANSWERS ITS KIND, which also says whether the counter
        // is reversed (D871).
        int has = prop == "counter-reset" ? nome.Counters.CtResetKind(vb, toks)
            : nome.Counters.CtNamesListItem(vb, toks);
        return new int[] {has, nome.Counters.CtListItemAmount(vb, toks, dflt)};
    }

    private int ImageNode(int el, int prop, int pseudo, int nth) {
        if (!ImageOfRow(el, prop, nth, pseudo)) {
            return -1;
        }
        int at = nome.Port.CellsLen(Text);
        foreach (char c in "img") {
            nome.Port.CellsPush(Text, c);
        }
        int node = nome.Dom.NewElement(Nodes, at,
            nome.Port.CellsLen(Text) - at, 0, 0);
        pimg.Add(node);
        return node;
    }

    // A content list resolved into NODES, answering the FIRST of them -- the rest
    // follow it by `nf-next`, which is the chain `pgen`'s cell names (D779).
    //
    // ONE NODE PER RUN OF STRINGS AND ONE PER IMAGE: css-content-3 puts
    // `content: "a" "b"` in one text run, so consecutive strings are concatenated
    // into one text node -- and an item that is not a string BREAKS the run, which
    // is what makes `content: "a" url(x) "b"` three nodes and three boxes.
    //
    // AND AN ITEM THIS BUILD CANNOT RESOLVE CONTRIBUTES NOTHING AND BREAKS NOTHING:
    // an image the resolve phase did not reach is not an image item at all, and it
    // does not close the run either, so `content: "a" url(gone.png) "b"` is ONE text
    // node holding `ab`.
    //
    // AND THE IMAGE INDEX IS THE RESOLVE PHASE'S, not the item's: the store is
    // keyed by WHICH IMAGE the value names and the walk that filled it counted
    // url-bearing images, so a gradient item is an image item with no key.
    private int ContentNode(byte[] tb, nome.Port.Cells toks, int n, int el,
                            int prop, int pseudo) {
        int end = n;
        int alt = nome.Contentlist.ClAltAt(tb, toks, 0, n);
        if (alt >= 0) {
            end = alt;
        }
        var items = nome.Port.NewCells();
        nome.Contentlist.ClRead(tb, toks, 0, end, items);
        var chain = new int[] {-1, -1};
        // THE TEXT NODE UNDER CONSTRUCTION, as a start in the text arena and -1 for
        // none -- and ITS END IS REMEMBERED AND NOT MEASURED AT THE CLOSE, because
        // an image node puts its own characters (`img`) on the same arena, so a span
        // taken as `len - start` read the run as `aimg`. The arena is shared by
        // design (D735); what is not shared is where each node's characters end.
        int open = -1;
        int openEnd = 0;
        int nth = 0;
        for (int i = 0; i < nome.Contentlist.ClCount(items); i++) {
            int t = nome.Contentlist.ClToken(items, i);
            int kind = nome.Contentlist.ClKind(items, i);
            if (kind == nome.Contentlist.CiString()) {
                if (open < 0) {
                    open = nome.Port.CellsLen(Text);
                }
                string str = RefText(tb, nome.Sheet.RefAt(tb, toks, t),
                                     nome.Sheet.RefSpan(tb, toks, t));
                var e2 = System.Globalization.StringInfo
                    .GetTextElementEnumerator(str);
                for (int ci = 0; ci < str.Length; ci++) {
                    if (char.IsHighSurrogate(str[ci]) && ci + 1 < str.Length) {
                        nome.Port.CellsPush(Text,
                            char.ConvertToUtf32(str[ci], str[ci + 1]));
                        ci++;
                        continue;
                    }
                    nome.Port.CellsPush(Text, str[ci]);
                }
                openEnd = nome.Port.CellsLen(Text);
            } else if (kind == nome.Contentlist.CiImage()) {
                if (!UrlBearing(tb, toks, t, end)) {
                    continue;
                }
                int node = ImageNode(el, prop, pseudo, nth);
                if (node >= 0) {
                    open = Flush(chain, open, openEnd);
                    Link(chain, node);
                }
                nth++;
            }
        }
        Flush(chain, open, openEnd);
        return chain[0];
    }

    // The open text run closed, if there is one -- and -1 for the new state of
    // `open`, so the caller reads as prose the way the Go half's closure does.
    private int Flush(int[] chain, int open, int openEnd) {
        if (open < 0) {
            return -1;
        }
        Link(chain, nome.Dom.NewNode(Nodes, nome.Dom.NkText(), open,
                                     openEnd - open));
        return -1;
    }

    // One node onto the chain: the first is remembered and every later one is the
    // previous one's `nf-next`.
    private void Link(int[] chain, int node) {
        if (chain[0] < 0) {
            chain[0] = node;
        } else {
            nome.Dom.NodePut(Nodes, chain[1], nome.Dom.NfNext(), node);
        }
        chain[1] = node;
    }

    // `ImageIn` by property ROW rather than by name, which is what the
    // generated-content pass has in hand -- and for one of the element's
    // PSEUDO-ELEMENTS where `pseudo` is one of `selectors`' codes.
    //
    // THE PSEUDO-ELEMENT'S OWN ANSWER, THEN THE ELEMENT'S, which is D776's hand-over
    // said in the image store -- and the second lookup is `Inherits`' and not every
    // property's, because `content` DOES NOT INHERIT, so
    // `div { content: url(pic.png) }` with `div::after { content: url(gone.png) }`
    // must leave the `::after` with no image at all. D778.
    private bool ImageOfRow(int el, int prop, int nth, int pseudo) {
        string k = Key(el, prop, nth, pseudo);
        nome.Image im = cssImages.ContainsKey(k) ? cssImages[k] : null;
        if ((im == null || im.Kind.Length == 0) && pseudo != 0
                && nome.Propname.Inherits(prop) == 1) {
            string k0 = Key(el, prop, nth, 0);
            im = cssImages.ContainsKey(k0) ? cssImages[k0] : null;
        }
        return im != null && im.Kind.Length > 0;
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
                int c = int.Parse(a[f]).CompareTo(int.Parse(b[f]));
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
            int pseudo = int.Parse(k[3]);
            nome.Port.CellsPush(at, pseudo == 0 ? 1 : 2 + pseudo);
            nome.Port.CellsPush(at, int.Parse(k[0]));
            nome.Port.CellsPush(at, int.Parse(k[1]));
            nome.Port.CellsPush(at, int.Parse(k[2]));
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
        var c = nome.Port.NewCells();
        nome.Port.CellsPush(c, im.Width);
        nome.Port.CellsPush(c, im.Height);
        byte[] b = System.Text.Encoding.UTF8.GetBytes(im.Kind);
        nome.Port.CellsPush(c, b.Length);
        for (int i = 0; i < b.Length; i++) {
            nome.Port.CellsPush(c, b[i] & 0xff);
        }
        return c;
    }

    private static nome.Image ImageFromHead(nome.Port.Cells c) {
        if (nome.Port.CellsLen(c) < 3) {
            return null;
        }
        int n = nome.Port.CellsAt(c, 2);
        if (n < 0 || 3 + n > nome.Port.CellsLen(c)) {
            return null;
        }
        var b = new byte[n];
        for (int i = 0; i < n; i++) {
            b[i] = (byte) nome.Port.CellsAt(c, 3 + i);
        }
        var im = new nome.Image();
        im.Width = nome.Port.CellsAt(c, 0);
        im.Height = nome.Port.CellsAt(c, 1);
        im.Kind = System.Text.Encoding.UTF8.GetString(b);
        return im;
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
            if (!int.TryParse(f, out v)) {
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
            string k = el + ":" + prop + ":" + n + ":" + pseudo;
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
