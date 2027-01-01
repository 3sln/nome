// nome-driver, the C# arm: `--stage=rows` AND NOTHING ELSE.
//
// WHY THIS ARM EXISTS AND WHY IT IS SHORTER THAN THE OTHER TWO. A row corpus
// needs only the `Port` -- `Cells`, `SinkI32`, and the generated modules on
// top of them -- and all four targets have one. The DOCUMENT stages need the
// embedder API (SPEC §8), which is hand-written per host and exists for Rust
// and Go alone (P7). So Stage 2 of `docs/testing-architecture.md` is where
// four-arm coverage arrives FIRST, and this file is what arriving looks like:
// the stream walking is `Nome.Bundle`, the answers are the generated modules,
// and what is written by hand is argument parsing, reading stdin, and
// splitting a string of decimals.
//
// IT MUST STAY A SIBLING OF `driver.go` AND `driver.rs`, kind for kind. The
// gate compares the arms with `cmp`, so a kind this arm does not know is a
// kind that gets no third opinion -- and it says so by refusing rather than
// by answering nothing.

using System;
using System.Collections.Generic;
using System.Text;

static class Driver {
    static void Die(string msg) {
        Console.Error.WriteLine("driver: " + msg);
        Environment.Exit(2);
    }

    // The bundle's text back into the arena `Nome.Bundle` reads. The bundle's
    // own header says this is the host's: splitting on whitespace is trivial
    // in every target and knowing what the integers MEAN is not.
    static Nome.Port.Cells CellsOf(string text) {
        var c = Nome.Port.NewCells();
        foreach (var f in text.Split((char[])null,
                                     StringSplitOptions.RemoveEmptyEntries)) {
            int n;
            if (!int.TryParse(f, out n)) {
                Die("the bundle held something that is not an integer: " + f);
            }
            Nome.Port.CellsPush(c, n);
        }
        return c;
    }

    // The `nth` field of a case section as its cells: `nfields` then
    // `len cells…` per field. CELLS AND NOT BYTES -- a URL row's are UTF-8
    // bytes and a grapheme row's are CODE POINTS.
    static List<int> CaseCells(Nome.Port.Cells c, int nth) {
        int n = Nome.Port.CellsAt(c, 0);
        var outv = new List<int>();
        if (nth >= n) return outv;
        int i = 1;
        for (int f = 0; f < n; f++) {
            int span = Nome.Port.CellsAt(c, i);
            if (f == nth) {
                for (int j = 0; j < span; j++) {
                    outv.Add(Nome.Port.CellsAt(c, i + 1 + j));
                }
                return outv;
            }
            i += 1 + span;
        }
        return outv;
    }

    static string CaseField(Nome.Port.Cells c, int nth) {
        var cells = CaseCells(c, nth);
        var b = new byte[cells.Count];
        for (int i = 0; i < cells.Count; i++) b[i] = (byte)cells[i];
        return Encoding.UTF8.GetString(b);
    }

    // A registry arena from the fixture encoding D606 settled: one
    // `name<TAB>token` per line, an EMPTY token meaning none. The Go half's
    // comment is the argument -- shared because two kinds decode it.
    static void BuildRegistry(Nome.Port.Cells reg, Nome.Port.Cells text,
                              string spec) {
        foreach (var line in spec.Split('\n')) {
            if (line.Length == 0) continue;
            int t = line.IndexOf('\t');
            string name = t < 0 ? line : line.Substring(0, t);
            string token = t < 0 ? "" : line.Substring(t + 1);
            byte[] nb = Encoding.UTF8.GetBytes(name);
            byte[] tb = nb;
            int tat = 0, tlen = -1;
            if (token.Length > 0) {
                byte[] kb = Encoding.UTF8.GetBytes(token);
                tb = new byte[nb.Length + kb.Length];
                System.Array.Copy(nb, 0, tb, 0, nb.Length);
                System.Array.Copy(kb, 0, tb, nb.Length, kb.Length);
                tat = nb.Length; tlen = kb.Length;
            }
            Nome.Registry.Register(reg, text, tb, 0, nb.Length, tat, tlen);
        }
    }

    // `test/annot`'s `registries` section. The Go half's comment is the
    // argument.
    static void AnnotRegistryRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string spec = CaseField(c, 0);
        Nome.Port.Cells text = Nome.Port.NewCells();
        Nome.Port.Cells reg = Nome.Port.NewCells();
        BuildRegistry(reg, text, spec);
        Nome.Port.Cells w = Nome.Port.NewCells();
        Nome.Annot.WriteRegistry(w, reg, text);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(w, 0, Nome.Port.CellsLen(w)));
    }

    // `test/annot`'s `readBack` section. The Go half's comment is the
    // argument.
    static void AnnotReadBackRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string comment = CaseField(c, 0);
        Nome.Port.Cells text = Nome.Port.NewCells();
        Nome.Port.Cells reg = Nome.Port.NewCells();
        Nome.Port.Cells tmp = Nome.Port.NewCells();
        int at = Nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in comment.EnumerateRunes()) {
            Nome.Port.CellsPush(text, r.Value);
        }
        int span = Nome.Port.CellsLen(text) - at;
        Nome.Annot.ReadRegistry(reg, tmp, text,
            Nome.Annot.PayloadAt(text, at, span), Nome.Annot.PayloadLen(span));
        Nome.Port.Cells w = Nome.Port.NewCells();
        Nome.Annot.WriteRegistry(w, reg, text);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(w, 0, Nome.Port.CellsLen(w)));
    }

    // An element by its `id`. THREE OTHER SITES IN THIS FILE STILL DO IT
    // INLINE and should move here; that is a refactor with its own proof
    // and not a rider on this one -- see the parking lot.
    static int ByIdIn(Nome.Port.Cells nodes, Nome.Port.Cells attrs,
                      Nome.Port.Cells text, string want) {
        int n = Nome.Port.CellsLen(nodes) / Nome.Dom.NodeStride();
        for (int el = 0; el < n; el++) {
            if (Nome.Dom.NodeAt(nodes, el, Nome.Dom.NfKind())
                != Nome.Dom.NkElement()) continue;
            for (int a = Nome.Dom.NodeAt(nodes, el, Nome.Dom.NfAttrs()); a >= 0;
                 a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext())) {
                if (RuneText(text, Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()),
                        Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan())) != "id")
                    continue;
                if (RuneText(text, Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()),
                        Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan())) == want)
                    return el;
            }
        }
        return -1;
    }

    // SPEC 2.0.1's four cases by their own names. The Go half's comment is
    // the argument: the host spells the keyword and kin owns the code.
    static string DecisionName(int v) {
        if (v == Nome.Annot.XdUntouched()) return "untouched";
        if (v == Nome.Annot.XdRun()) return "run";
        if (v == Nome.Annot.XdStale()) return "stale";
        if (v == Nome.Annot.XdSkip()) return "skip";
        return "?";
    }

    // Everything `decisions` and `walks` need before their own question:
    // the tree, the registry the fixture DECLARES and the one the document
    // REMEMBERS. The Go half's comment is the argument.
    class AnnotWorld {
        public Nome.Port.Cells Nodes, Attrs, Text, Reg, Was;
        public int Root;
    }

    static AnnotWorld AnnotSetup(string html, string spec) {
        AnnotWorld w = new AnnotWorld();
        w.Nodes = Nome.Port.NewCells();
        w.Attrs = Nome.Port.NewCells();
        w.Text = Nome.Port.NewCells();
        w.Root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), w.Nodes, w.Attrs,
            w.Text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        w.Reg = Nome.Port.NewCells();
        BuildRegistry(w.Reg, w.Text, spec);
        w.Was = Nome.Port.NewCells();
        int rc = Nome.Annot.FirstRegistry(w.Nodes, w.Text, w.Root);
        if (rc >= 0) {
            int at = Nome.Annot.CommentAt(w.Nodes, rc);
            int span = Nome.Annot.CommentLen(w.Nodes, rc);
            Nome.Annot.ReadRegistry(w.Was, Nome.Port.NewCells(), w.Text,
                Nome.Annot.PayloadAt(w.Text, at, span),
                Nome.Annot.PayloadLen(span));
        }
        return w;
    }

    // How a fixture NAMES an element: by its `id`, and "" for one that has
    // none or for no element at all.
    static string AnnotIdOf(AnnotWorld w, int el) {
        if (el < 0) return "";
        for (int a = Nome.Dom.NodeAt(w.Nodes, el, Nome.Dom.NfAttrs()); a >= 0;
             a = Nome.Dom.AttrAt(w.Attrs, a, Nome.Dom.AfNext())) {
            if (RuneText(w.Text, Nome.Dom.AttrAt(w.Attrs, a, Nome.Dom.AfName()),
                    Nome.Dom.AttrAt(w.Attrs, a, Nome.Dom.AfNameSpan())) != "id")
                continue;
            return RuneText(w.Text,
                Nome.Dom.AttrAt(w.Attrs, a, Nome.Dom.AfValue()),
                Nome.Dom.AttrAt(w.Attrs, a, Nome.Dom.AfValueSpan()));
        }
        return "";
    }

    // `test/annot`'s `walks`, the rows that answer ONE ELEMENT. The Go half's
    // comment is the argument: two questions, one report, one kind.
    static void AnnotPendingRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string from = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        if (from == "") {
            Nome.Port.CellsPush(outv, 1);
            Nome.Port.CellsPush(outv, 1);
            PushText(outv, AnnotIdOf(w, Nome.Expand.NextPending(
                w.Reg, w.Was, w.Nodes, w.Text, w.Root)));
            return;
        }
        int pel = ByIdIn(w.Nodes, w.Attrs, w.Text, from);
        if (pel < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 1);
            PushText(outv, "");
            return;
        }
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, AnnotIdOf(w, Nome.Expand.OutermostPending(
            w.Reg, w.Was, w.Nodes, w.Text, pel)));
    }

    // `test/annot`'s `walks`, the rows that answer A LIST.
    static void AnnotBatchRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        AnnotWorld w = AnnotSetup(html, spec);
        Nome.Port.Cells batch = Nome.Port.NewCells();
        Nome.Expand.XdBatch(batch, w.Reg, w.Was, w.Nodes, w.Text, w.Root);
        int bn = Nome.Port.CellsLen(batch);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, bn);
        for (int i = 0; i < bn; i++)
            PushText(outv, AnnotIdOf(w, Nome.Port.CellsAt(batch, i)));
    }

    // `test/annot`'s `decisions` section. The Go half's comment is the
    // argument.
    static void AnnotDecideRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string id = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        int el = ByIdIn(w.Nodes, w.Attrs, w.Text, id);
        if (el < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 1);
            PushText(outv, "");
            return;
        }
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, DecisionName(
            Nome.Annot.Decide(w.Reg, w.Was, w.Nodes, w.Text, el)));
    }

    // `test/annot`'s `payloads` section. The Go half's comment is the
    // argument: three answers and not one, and the read is given the arena
    // run the write went into rather than a fresh arena.
    static void AnnotPayloadRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string input = CaseField(c, 0);
        Nome.Port.Cells text = Nome.Port.NewCells();
        int at = Nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in input.EnumerateRunes()) {
            Nome.Port.CellsPush(text, r.Value);
        }
        int span = Nome.Port.CellsLen(text) - at;
        Nome.Port.Cells w = Nome.Port.NewCells();
        int enc = Nome.Annot.WritePayload(w, text, at, span, 0);
        string written = RuneText(w, 0, Nome.Port.CellsLen(w));

        int wat = Nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in written.EnumerateRunes()) {
            Nome.Port.CellsPush(text, r.Value);
        }
        int wspan = Nome.Port.CellsLen(text) - wat;
        Nome.Port.Cells back = Nome.Port.NewCells();
        int ok = Nome.Annot.ReadPayload(back, text, wat, wspan);

        Nome.Port.CellsPush(outv, enc);
        Nome.Port.CellsPush(outv, ok);
        // The count of texts, then the texts -- see the Go half.
        Nome.Port.CellsPush(outv, 2);
        PushText(outv, written);
        PushText(outv, ok == 1
            ? RuneText(back, 0, Nome.Port.CellsLen(back)) : "");
    }

    // An arena run as text -- CODE POINTS. `Rune` and not `char`, because a
    // C# char is a UTF-16 unit and a code point past the BMP is two of them.
    static string RuneText(Nome.Port.Cells c, int at, int span) {
        var sb = new System.Text.StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.Append(new System.Text.Rune(Nome.Port.CellsAt(c, i)).ToString());
        }
        return sb.ToString();
    }

    static void PushText(Nome.Port.Cells c, string s) {
        var b = Encoding.UTF8.GetBytes(s);
        Nome.Port.CellsPush(c, b.Length);
        foreach (var by in b) Nome.Port.CellsPush(c, by);
    }

    // ------------------------------------------------------------- the rows

    delegate int Between(Nome.Port.Cells text, int at);
    delegate int Count(Nome.Port.Cells text);

    // One line of a Unicode break-test file. `driver.go` documents the layout:
    //
    //     count nbounds b0 b1 … b(n)
    //
    // with `count` -1 for a corpus that asks no count question.
    static void BoundaryRow(Nome.Port.Cells outv, Nome.Port.Cells c,
                            Between between, Count count) {
        var cps = CaseCells(c, 0);
        var text = Nome.Port.NewCells();
        foreach (var cp in cps) Nome.Port.CellsPush(text, cp);
        Nome.Port.CellsPush(outv, count == null ? -1 : count(text));
        Nome.Port.CellsPush(outv, cps.Count + 1);
        for (int i = -1; i < cps.Count; i++) {
            Nome.Port.CellsPush(outv, between(text, i));
        }
    }

    // One line of `NormalizationTest.txt`: the five columns in, all four
    // normal forms of each out, column-major.
    static void NormalizeRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        var inp = Nome.Port.NewCells();
        var buf = Nome.Port.NewCells();
        var tmp = Nome.Port.NewCells();
        Nome.Port.CellsPush(outv, 20);
        for (int col = 0; col < 5; col++) {
            var cps = CaseCells(c, col);
            for (int form = 0; form < 4; form++) {
                Nome.Port.CellsDrop(inp, 0);
                foreach (var cp in cps) Nome.Port.CellsPush(inp, cp);
                if (form == 0) Nome.Normalize.NzNfc(inp, buf, tmp);
                else if (form == 1) Nome.Normalize.NzNfd(inp, buf, tmp);
                else if (form == 2) Nome.Normalize.NzNfkc(inp, buf, tmp);
                else Nome.Normalize.NzNfkd(inp, buf, tmp);
                int n = Nome.Port.CellsLen(buf);
                Nome.Port.CellsPush(outv, n);
                for (int i = 0; i < n; i++) {
                    Nome.Port.CellsPush(outv, Nome.Port.CellsAt(buf, i));
                }
            }
        }
    }

    // One row of WPT's `urltestdata.json`. `driver.go` documents the layout:
    //
    //     valid idna port n (len bytes…)×n
    //
    // with `valid` -1 for a base that did not parse.
    static void UrlRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        var o = Nome.Port.NewCells();
        var recs = Nome.Port.NewCells();
        var tmp = Nome.Port.NewCells();
        var inp = Nome.Port.NewCells();
        var i1 = Nome.Port.NewCells();
        var i2 = Nome.Port.NewCells();
        var i3 = Nome.Port.NewCells();
        var i4 = Nome.Port.NewCells();
        var i5 = Nome.Port.NewCells();
        Func<string, int, int> parse = (src, bas) => {
            int at = Nome.Port.CellsLen(inp);
            var b = Encoding.UTF8.GetBytes(src);
            int k = Nome.Url.Clean(inp, b, 0, b.Length);
            return Nome.Url.Parse(o, recs, tmp, inp, at, at + k, bas,
                                  i1, i2, i3, i4, i5);
        };
        Func<int, int, int, string> text = (r, atF, spanF) => {
            int at = Nome.Url.Field(recs, r, atF);
            int span = Nome.Url.Field(recs, r, spanF);
            if (span <= 0) return "";
            var b = new byte[span];
            for (int i = 0; i < span; i++) b[i] = (byte)Nome.Port.CellsAt(o, at + i);
            return Encoding.UTF8.GetString(b);
        };

        string input = CaseField(c, 0);
        int bas2 = -1;
        int nf = Nome.Port.CellsAt(c, 0);
        if (nf > 1) {
            bas2 = parse(CaseField(c, 1), -1);
            if (Nome.Url.Field(recs, bas2, Nome.Url.UfValid()) == 0) {
                Nome.Port.CellsPush(outv, -1);
                Nome.Port.CellsPush(outv, 0);
                Nome.Port.CellsPush(outv, -1);
                Nome.Port.CellsPush(outv, 0);
                return;
            }
        }
        int got = parse(input, bas2);
        if (Nome.Url.Field(recs, got, Nome.Url.UfValid()) != 1) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv,
                Nome.Url.Field(recs, got, Nome.Url.UfReason()) == Nome.Url.RsIdna() ? 1 : 0);
            Nome.Port.CellsPush(outv, -1);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        var sink = Nome.Port.NewCells();
        Nome.Url.Serialize(sink, o, recs, got);
        var hb = new byte[Nome.Port.CellsLen(sink)];
        for (int i = 0; i < hb.Length; i++) hb[i] = (byte)Nome.Port.CellsAt(sink, i);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 0);
        Nome.Port.CellsPush(outv, Nome.Url.Field(recs, got, Nome.Url.UfPort()));
        Nome.Port.CellsPush(outv, 8);
        PushText(outv, text(got, Nome.Url.UfSchemeAt(), Nome.Url.UfSchemeSpan()));
        PushText(outv, text(got, Nome.Url.UfUserAt(), Nome.Url.UfUserSpan()));
        PushText(outv, text(got, Nome.Url.UfPassAt(), Nome.Url.UfPassSpan()));
        PushText(outv, text(got, Nome.Url.UfHostAt(), Nome.Url.UfHostSpan()));
        PushText(outv, text(got, Nome.Url.UfPathAt(), Nome.Url.UfPathSpan()));
        PushText(outv, text(got, Nome.Url.UfQueryAt(), Nome.Url.UfQuerySpan()));
        PushText(outv, text(got, Nome.Url.UfFragAt(), Nome.Url.UfFragSpan()));
        PushText(outv, Encoding.UTF8.GetString(hb));
    }

    // THE HOST SPELLS THE NAME AND KIN OWNS THE CODE -- D518's division.
    static int BidiClass(string name) {
        switch (name) {
            case "L": return Nome.Bidi.BcL();
            case "R": return Nome.Bidi.BcR();
            case "AL": return Nome.Bidi.BcAl();
            case "EN": return Nome.Bidi.BcEn();
            case "ES": return Nome.Bidi.BcEs();
            case "ET": return Nome.Bidi.BcEt();
            case "AN": return Nome.Bidi.BcAn();
            case "CS": return Nome.Bidi.BcCs();
            case "NSM": return Nome.Bidi.BcNsm();
            case "BN": return Nome.Bidi.BcBn();
            case "B": return Nome.Bidi.BcB();
            case "S": return Nome.Bidi.BcS();
            case "WS": return Nome.Bidi.BcWs();
            case "ON": return Nome.Bidi.BcOn();
            case "LRE": return Nome.Bidi.BcLre();
            case "LRO": return Nome.Bidi.BcLro();
            case "RLE": return Nome.Bidi.BcRle();
            case "RLO": return Nome.Bidi.BcRlo();
            case "PDF": return Nome.Bidi.BcPdf();
            case "LRI": return Nome.Bidi.BcLri();
            case "RLI": return Nome.Bidi.BcRli();
            case "FSI": return Nome.Bidi.BcFsi();
            case "PDI": return Nome.Bidi.BcPdi();
        }
        Die("unknown bidi class " + name);
        return -1;
    }

    // One case of UAX #9's two conformance files. `driver.go` documents the
    // layout: the case is `text level` with -1 for "derive it", the answer is
    // `para nlevels l… nord o…` with a level of -1 for a character X9 removed.
    static void BidiRow(Nome.Port.Cells outv, Nome.Port.Cells c, bool chars) {
        var classes = new List<int>();
        var cps = Nome.Port.NewCells();
        if (chars) {
            foreach (var cp in CaseCells(c, 0)) {
                Nome.Port.CellsPush(cps, cp);
                classes.Add(Nome.Bidi.BcClass(cp));
            }
        } else {
            foreach (var w in CaseField(c, 0).Split((char[])null,
                                 StringSplitOptions.RemoveEmptyEntries)) {
                classes.Add(BidiClass(w));
            }
        }
        int n = classes.Count;
        var types = Nome.Port.NewCells();
        foreach (var t in classes) Nome.Port.CellsPush(types, t);
        int para = CaseCells(c, 1)[0];
        if (para < 0) para = Nome.Bidi.BdParagraphLevel(types, 0, n);
        var levels = Nome.Port.NewCells();
        for (int i = 0; i < n; i++) Nome.Port.CellsPush(levels, para);
        Nome.Bidi.BdResolve(types, levels, Nome.Port.NewCells(), Nome.Port.NewCells(),
                            Nome.Port.NewCells(), Nome.Port.NewCells(),
                            Nome.Port.NewCells(), cps, para);
        var vis = new List<int>();
        var subLevels = Nome.Port.NewCells();
        Nome.Port.CellsPush(outv, para);
        Nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            if (Nome.Bidi.BcRemovedByX9(classes[i]) == 1) {
                Nome.Port.CellsPush(outv, -1);
                continue;
            }
            int v = Nome.Port.CellsAt(levels, i);
            Nome.Port.CellsPush(outv, v);
            Nome.Port.CellsPush(subLevels, v);
            vis.Add(i);
        }
        var order = Nome.Port.NewCells();
        int cnt = Nome.Bidi.BdReorder(subLevels, order, 0, vis.Count);
        Nome.Port.CellsPush(outv, cnt);
        for (int i = 0; i < cnt; i++) {
            Nome.Port.CellsPush(outv, vis[Nome.Port.CellsAt(order, i)]);
        }
    }

    // CSS Writing Modes 4's own spellings, as kin's codes. The host spells the
    // name and kin owns the code -- D518, fourth instance.
    static int WmTerm(string name) {
        switch (name) {
            case "block-size": return Nome.Wm.LgBlockSize();
            case "inline-size": return Nome.Wm.LgInlineSize();
            case "block-start": return Nome.Wm.LgBlockStart();
            case "block-end": return Nome.Wm.LgBlockEnd();
            case "inline-start": return Nome.Wm.LgInlineStart();
            case "inline-end": return Nome.Wm.LgInlineEnd();
            case "over": return Nome.Wm.LgOver();
            case "under": return Nome.Wm.LgUnder();
            case "line-left": return Nome.Wm.LgLineLeft();
            case "line-right": return Nome.Wm.LgLineRight();
        }
        Die("unknown writing-mode term " + name);
        return -1;
    }

    static int WmMode(string name) {
        switch (name) {
            case "horizontal-tb": return Nome.Wm.WmHorizontalTb();
            case "vertical-rl": return Nome.Wm.WmVerticalRl();
            case "sideways-rl": return Nome.Wm.WmSidewaysRl();
            case "vertical-lr": return Nome.Wm.WmVerticalLr();
            case "sideways-lr": return Nome.Wm.WmSidewaysLr();
        }
        Die("unknown writing mode " + name);
        return -1;
    }

    static int WmDir(string name) {
        return name == "rtl" ? Nome.Wm.WmRtl() : Nome.Wm.WmLtr();
    }

    // One cell of CSS Writing Modes 4 6.4's table. `driver.go` documents the
    // layout: the case is `term mode dir` and the answer is
    // `code roundtrip vertical`, with `roundtrip` -1 for a `*-size` term.
    static void WmRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string term = CaseField(c, 0);
        string mode = CaseField(c, 1);
        string dir = CaseField(c, 2);
        int t = WmTerm(term), m = WmMode(mode), d = WmDir(dir);
        int code = Nome.Wm.WmPhysical(t, m, d);
        Nome.Port.CellsPush(outv, code);
        if (t < Nome.Wm.LgBlockStart()) {
            Nome.Port.CellsPush(outv, -1);
        } else {
            int lines = t >= Nome.Wm.LgOver() ? 1 : 0;
            int back = Nome.Wm.WmLogical(code, m, d, lines);
            Nome.Port.CellsPush(outv, back == t ? 1 : 0);
        }
        Nome.Port.CellsPush(outv, Nome.Wm.WmVertical(m));
    }

    // One of CSS Logical Properties 1's worked cases. `driver.go` documents
    // the layout: the case is `prop mode dir` and the answer is
    // `found n (len bytes...)`, the one string being the physical name.
    static void LogicalRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string prop = CaseField(c, 0);
        string mode = CaseField(c, 1);
        string dir = CaseField(c, 2);
        byte[] pb = Encoding.UTF8.GetBytes(prop);
        int row = Nome.Logical.LgFind(pb, 0, pb.Length);
        if (row < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        int m = WmMode(mode), d = WmDir(dir);
        int at = Nome.Logical.LgPhysicalName(row, m, d);
        int n = Nome.Logical.LgPhysicalLen(row, m, d);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            Nome.Port.CellsPush(outv, Nome.Logical.LgNameByte(at + i));
        }
    }

    // One row of `test/docurl`: what a document's BASE URL is, given its HTML
    // and the URL the config supplied. `driver.go` documents the layout and
    // why this is a ROW and not a document -- it needs `tree/build`,
    // `url/parse` and `docurl/document-base`, all kin on top of the `Port`,
    // and nothing from SPEC 8's `Engine`. Which is why this arm can answer it
    // and cannot answer a cascade case.
    static void DocurlRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string cfg = CaseField(c, 1);
        var nodes = Nome.Port.NewCells();
        var attrs = Nome.Port.NewCells();
        var text = Nome.Port.NewCells();
        int root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        var o = Nome.Port.NewCells();
        var recs = Nome.Port.NewCells();
        var tmp = Nome.Port.NewCells();
        var inp = Nome.Port.NewCells();
        var i1 = Nome.Port.NewCells();
        var i2 = Nome.Port.NewCells();
        var i3 = Nome.Port.NewCells();
        var i4 = Nome.Port.NewCells();
        var i5 = Nome.Port.NewCells();
        byte[] cb = Encoding.UTF8.GetBytes(cfg);
        int n = Nome.Url.Clean(inp, cb, 0, cb.Length);
        int config = Nome.Url.Parse(o, recs, tmp, inp, 0, n, -1,
                                    i1, i2, i3, i4, i5);
        if (Nome.Url.Field(recs, config, Nome.Url.UfValid()) != 1) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        int r = Nome.Docurl.DocumentBase(o, recs, tmp, inp, nodes, attrs, text,
                                         root, config, i1, i2, i3, i4, i5);
        var sink = Nome.Port.NewCells();
        Nome.Url.Serialize(sink, o, recs, r);
        var b = new byte[Nome.Port.CellsLen(sink)];
        for (int i = 0; i < b.Length; i++) b[i] = (byte)Nome.Port.CellsAt(sink, i);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, Encoding.UTF8.GetString(b));
    }

    // ------------------------------------------------------ the tree walk
    //
    // `test/treeconf` is a ROW corpus by D599's test, and `driver.go`
    // documents the record layout and why the classes are this stage's
    // contract rather than `dom`'s enum. This is the same walk in C#.

    sealed class TWalk {
        public Nome.Port.Cells Nodes = Nome.Port.NewCells();
        public Nome.Port.Cells Attrs = Nome.Port.NewCells();
        public Nome.Port.Cells Text = Nome.Port.NewCells();
        public Nome.Port.Cells Slotof = Nome.Port.NewCells();
        public Nome.Port.Cells Out = Nome.Port.NewCells();
        public int N;

        public int Field(int n, int f) { return Nome.Dom.NodeAt(Nodes, n, f); }

        public string Str(int at, int span) {
            if (span <= 0) return "";
            var sb = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                sb.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(Text, i)));
            }
            return sb.ToString();
        }

        public void Marker(int depth) {
            Nome.Port.CellsPush(Out, depth);
            Nome.Port.CellsPush(Out, 7);
            for (int i = 0; i < 4; i++) Nome.Port.CellsPush(Out, 0);
            for (int i = 0; i < 4; i++) PushText(Out, "");
            Nome.Port.CellsPush(Out, -1);
            Nome.Port.CellsPush(Out, -1);
            N++;
        }

        public void Self(int n, int depth) {
            int kind = Field(n, Nome.Dom.NfKind());
            if (kind == Nome.Dom.NkDocument()) return;
            int cls = TreeClass(kind);
            if (cls < 0) return;
            var As = new List<(int, string, string)>();
            if (cls == 0) {
                for (int a = Field(n, Nome.Dom.NfAttrs()); a >= 0;
                     a = Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfNext())) {
                    int ans = TreeAttrNs(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfNs()));
                    string nm = Str(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfName()),
                                    Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfNameSpan()));
                    string vv = Str(Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfValue()),
                                    Nome.Dom.AttrAt(Attrs, a, Nome.Dom.AfValueSpan()));
                    As.Add((ans, nm, vv));
                }
            }
            int mode = 0, flags = 0;
            if (cls == 6) {
                if (Field(n, Nome.Dom.NfShadowMode()) == Nome.Dom.SrClosed()) mode = 1;
                int raw = Field(n, Nome.Dom.NfShadowFlags());
                int[] bits = { Nome.Dom.SrDelegatesFocus(), Nome.Dom.SrSerializable(),
                               Nome.Dom.SrClonable(), Nome.Dom.SrManualSlots(),
                               Nome.Dom.SrScopedRegistry() };
                for (int i = 0; i < bits.Length; i++) {
                    if ((raw & bits[i]) != 0) flags |= 1 << i;
                }
            }
            // THE DOCTYPE AND PI FIELDS ARE READ ONLY WHERE THEY EXIST --
            // `driver.go`'s comment is the argument.
            string pub = "", sys = "", data = "";
            int pubSpan = -1, sysSpan = -1;
            if (cls == 3) {
                pubSpan = Field(n, Nome.Dom.NfPublicSpan());
                sysSpan = Field(n, Nome.Dom.NfSystemSpan());
                pub = Str(Field(n, Nome.Dom.NfPublic()), pubSpan);
                sys = Str(Field(n, Nome.Dom.NfSystem()), sysSpan);
            }
            if (cls == 4) {
                data = Str(Field(n, Nome.Dom.NfData()), Field(n, Nome.Dom.NfDataSpan()));
            }
            Nome.Port.CellsPush(Out, depth);
            Nome.Port.CellsPush(Out, cls);
            Nome.Port.CellsPush(Out, TreeNs(Field(n, Nome.Dom.NfNs())));
            Nome.Port.CellsPush(Out, As.Count);
            Nome.Port.CellsPush(Out, mode);
            Nome.Port.CellsPush(Out, flags);
            PushText(Out, Str(Field(n, Nome.Dom.NfStart()), Field(n, Nome.Dom.NfSpan())));
            PushText(Out, pub);
            PushText(Out, sys);
            PushText(Out, data);
            Nome.Port.CellsPush(Out, pubSpan);
            Nome.Port.CellsPush(Out, sysSpan);
            foreach (var a in As) {
                Nome.Port.CellsPush(Out, a.Item1);
                PushText(Out, a.Item2);
                PushText(Out, a.Item3);
            }
            N++;
        }

        public List<int> AssignedTo(int slot) {
            var outv = new List<int>();
            if (Nome.Slots.SlotOf(Slotof, slot) != -1) return outv;
            int root = slot;
            while (root >= 0 && Field(root, Nome.Dom.NfKind()) != Nome.Dom.NkShadow()) {
                root = Field(root, Nome.Dom.NfParent());
            }
            if (root < 0) return outv;
            int host = Field(root, Nome.Dom.NfParent());
            if (host < 0) return outv;
            for (int c = Nome.Dom.FirstChild(Nodes, host); c >= 0;
                 c = Field(c, Nome.Dom.NfNext())) {
                if (Nome.Slots.SlotOf(Slotof, c) == slot) outv.Add(c);
            }
            return outv;
        }

        public void Walk(int n, int depth) {
            Self(n, depth);
            if (Field(n, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                var kids = AssignedTo(n);
                if (kids.Count > 0) {
                    Marker(depth + 1);
                    foreach (var k in kids) Walk(k, depth + 2);
                }
            }
            int next = depth;
            if (Field(n, Nome.Dom.NfKind()) != Nome.Dom.NkDocument()) next++;
            int sh = Field(n, Nome.Dom.NfShadow());
            if (sh >= 0) Walk(sh, next);
            for (int c = Nome.Dom.FirstChild(Nodes, n); c >= 0;
                 c = Field(c, Nome.Dom.NfNext())) {
                Walk(c, next);
            }
        }

        public void FlatWalk(int n, int depth) {
            if (Field(n, Nome.Dom.NfKind()) != Nome.Dom.NkDocument()) {
                Self(n, depth);
                depth++;
            }
            var kids = Nome.Port.NewCells();
            var stack = Nome.Port.NewCells();
            int got = Nome.Flat.FlatChildren(kids, stack, Nodes, Slotof, n);
            for (int i = 0; i < got; i++) {
                FlatWalk(Nome.Port.CellsAt(kids, i), depth);
            }
        }
    }

    static int TreeNs(int ns) {
        if (ns == Nome.Dom.NsMathml()) return 1;
        if (ns == Nome.Dom.NsSvg()) return 2;
        return 0;
    }

    static int TreeAttrNs(int ns) {
        if (ns == Nome.Dom.AnXlink()) return 1;
        if (ns == Nome.Dom.AnXml()) return 2;
        if (ns == Nome.Dom.AnXmlns()) return 3;
        return 0;
    }

    static int TreeClass(int kind) {
        if (kind == Nome.Dom.NkElement()) return 0;
        if (kind == Nome.Dom.NkText()) return 1;
        if (kind == Nome.Dom.NkComment()) return 2;
        if (kind == Nome.Dom.NkDoctype()) return 3;
        if (kind == Nome.Dom.NkPi()) return 4;
        if (kind == Nome.Dom.NkFragment()) return 5;
        if (kind == Nome.Dom.NkShadow()) return 6;
        return -1;
    }

    static (int, int) TreeContext(string spec) {
        int space = Nome.Dom.NsHtml();
        string name = spec;
        int i = spec.IndexOf(' ');
        if (i >= 0) {
            string a = spec.Substring(0, i);
            name = spec.Substring(i + 1);
            if (a == "svg") space = Nome.Dom.NsSvg();
            else if (a == "math") space = Nome.Dom.NsMathml();
        }
        byte[] nb = Encoding.UTF8.GetBytes(name);
        return (Nome.Tags.TagIdBlob(nb, 0, nb.Length), space);
    }

    static int TreeMode(int tag, int space) {
        if (space != Nome.Dom.NsHtml()) return 0;
        if (tag == Nome.Tags.TagTitle() || tag == Nome.Tags.TagTextarea()) return 1;
        if (tag == Nome.Tags.TagStyle() || tag == Nome.Tags.TagXmp()
            || tag == Nome.Tags.TagIframe() || tag == Nome.Tags.TagNoembed()
            || tag == Nome.Tags.TagNoframes()) return 2;
        if (tag == Nome.Tags.TagScript()) return 3;
        if (tag == Nome.Tags.TagPlaintext()) return 4;
        return 0;
    }

    // `test/annot`'s `documents`. `driver.go`'s comment is the argument: no
    // registry is built, and `present` and `ok` are answers of their own
    // rather than a state text that happens to be empty.
    static void AnnotDocBlank(Nome.Port.Cells outv, int found) {
        Nome.Port.CellsPush(outv, found);
        Nome.Port.CellsPush(outv, 0);
        Nome.Port.CellsPush(outv, 0);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, "");
    }

    static void AnnotDocRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string on = CaseField(c, 1);
        var nodes = Nome.Port.NewCells();
        var attrs = Nome.Port.NewCells();
        var text = Nome.Port.NewCells();
        int root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        Nome.Port.CellsPush(outv, Nome.Annot.CountRegistry(nodes, text, root));
        if (on.Length == 0) { AnnotDocBlank(outv, 1); return; }
        int del = ByIdIn(nodes, attrs, text, on);
        if (del < 0) { AnnotDocBlank(outv, 0); return; }
        int ann = Nome.Annot.ExpandedAt(nodes, text, del);
        if (ann < 0) { AnnotDocBlank(outv, 1); return; }
        int at = Nome.Annot.CommentAt(nodes, ann);
        int span = Nome.Annot.CommentLen(nodes, ann);
        var dw = Nome.Port.NewCells();
        int ok = Nome.Annot.ReadPayload(dw, text,
            Nome.Annot.PayloadAt(text, at, span),
            Nome.Annot.PayloadLen(span));
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, ok);
        Nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(dw, 0, Nome.Port.CellsLen(dw)));
    }

    // Plays the EMBEDDER for `test/annot`'s `runs`. `driver.go`'s comment is
    // the argument: the fixture writes the expander's answer onto the
    // element, and an element carrying none of the three DECLINED.
    class Answer {
        public int Flags;
        public byte[] Shadow = new byte[0];
        public byte[] Kids = new byte[0];
        public byte[] State = new byte[0];
    }

    static Answer ExpanderAnswer(Nome.Port.Cells nodes, Nome.Port.Cells attrs,
                                 Nome.Port.Cells text, int el) {
        Answer an = new Answer();
        for (int a = Nome.Dom.NodeAt(nodes, el, Nome.Dom.NfAttrs()); a >= 0;
             a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext())) {
            string nm = RuneText(text,
                Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()),
                Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan()));
            byte[] v = Encoding.UTF8.GetBytes(RuneText(text,
                Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()),
                Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan())));
            if (nm == "data-shadow") {
                an.Flags |= Nome.Expand.XaShadow();
                an.Shadow = v;
            } else if (nm == "data-children") {
                an.Flags |= Nome.Expand.XaChildren();
                an.Kids = v;
            } else if (nm == "data-state") {
                an.Flags |= Nome.Expand.XaState();
                an.State = v;
            }
        }
        return an;
    }

    // The document element: the document node has no name to print.
    static int DocElement(Nome.Port.Cells nodes, int root) {
        for (int c = Nome.Dom.FirstChild(nodes, root); c >= 0;
             c = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfNext())) {
            if (Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfKind())
                == Nome.Dom.NkElement()) return c;
        }
        return root;
    }

    // `test/annot`'s `runs`, the rows that drive the whole fixpoint.
    // `driver.go`'s comment is the argument: two answers, and the loop is
    // bounded so a driver that never settles FAILS rather than hangs.
    static void AnnotRunRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        AnnotWorld w = AnnotSetup(html, spec);
        var state = Nome.Port.NewCells();
        Nome.Expand.XdInit(state, w.Root);
        var stack = Nome.Port.NewCells();
        var st = Nome.Port.NewCells();
        var afe = Nome.Port.NewCells();
        var toks = Nome.Port.NewCells();
        int runs = 0;
        while (runs < 64) {
            int el = Nome.Expand.XdNext(state, w.Reg, w.Was, w.Nodes, w.Text);
            if (el < 0) break;
            runs++;
            Answer an = ExpanderAnswer(w.Nodes, w.Attrs, w.Text, el);
            Nome.Expand.XdApply(state, w.Nodes, w.Attrs, w.Text, stack, st,
                afe, toks, Nome.Port.NewCells(), el, an.Flags, an.Shadow,
                an.Kids, an.State);
        }
        var tw = new TWalk();
        tw.Nodes = w.Nodes;
        tw.Attrs = w.Attrs;
        tw.Text = w.Text;
        tw.Out = Nome.Port.NewCells();
        tw.N = 0;
        tw.Walk(DocElement(w.Nodes, w.Root), 0);
        var rbody = tw.Out;
        Nome.Port.CellsPush(outv, runs);
        Nome.Port.CellsPush(outv, tw.N);
        for (int i = 0; i < Nome.Port.CellsLen(rbody); i++) {
            Nome.Port.CellsPush(outv, Nome.Port.CellsAt(rbody, i));
        }
    }

    // The one row in `runs` that asks whether a CYCLE is refused.
    // `driver.go`'s comment is the argument: a kind with one row, because a
    // kind is a REPORT and this one answers a path.
    static void AnnotCycleRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string force = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        int cel = ByIdIn(w.Nodes, w.Attrs, w.Text, force);
        if (cel < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        var state = Nome.Port.NewCells();
        Nome.Expand.XdInit(state, w.Root);
        Nome.Expand.XdNext(state, w.Reg, w.Was, w.Nodes, w.Text);
        int got = Nome.Expand.XdForce(state, w.Reg, w.Was, w.Nodes, w.Text, cel);
        int cn = Nome.Expand.XdDepth(state);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, got == Nome.Expand.XdCycle() ? 1 : 0);
        Nome.Port.CellsPush(outv, cn);
        for (int i = 0; i < cn; i++) {
            PushText(outv, AnnotIdOf(w, Nome.Expand.XdAt(state, i)));
        }
    }

    // `test/annot`'s `applies`. `driver.go`'s comment is the argument: the
    // driver hands over the tree and the script writes the notation, the slot
    // assignment is NOT run, and the part flags are the script's numbering.
    static void AnnotApplyRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string on = CaseField(c, 1);
        int parts = CaseCells(c, 2)[0];
        string shadow = CaseField(c, 3);
        string kids = CaseField(c, 4);
        string state = CaseField(c, 5);

        var w = new TWalk();
        var stack = Nome.Port.NewCells();
        var st = Nome.Port.NewCells();
        var afe = Nome.Port.NewCells();
        var toks = Nome.Port.NewCells();
        Nome.Tree.Build(Encoding.UTF8.GetBytes(html), w.Nodes, w.Attrs, w.Text,
                        stack, st, afe, toks);
        int ael = ByIdIn(w.Nodes, w.Attrs, w.Text, on);
        if (ael < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        int flags = 0;
        byte[] sh = new byte[0], kd = new byte[0], stt = new byte[0];
        if ((parts & 1) != 0) {
            flags |= Nome.Expand.XaShadow();
            sh = Encoding.UTF8.GetBytes(shadow);
        }
        if ((parts & 2) != 0) {
            flags |= Nome.Expand.XaChildren();
            kd = Encoding.UTF8.GetBytes(kids);
        }
        if ((parts & 4) != 0) {
            flags |= Nome.Expand.XaState();
            stt = Encoding.UTF8.GetBytes(state);
        }
        Nome.Expand.ApplyAnswer(w.Nodes, w.Attrs, w.Text, Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), ael, flags, sh, kd, stt);

        w.Out = Nome.Port.NewCells();
        w.N = 0;
        w.Walk(ael, 0);
        var abody = w.Out;
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, w.N);
        for (int i = 0; i < Nome.Port.CellsLen(abody); i++) {
            Nome.Port.CellsPush(outv, Nome.Port.CellsAt(abody, i));
        }
    }

    static void TreeRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string ctx = CaseField(c, 1);
        var w = new TWalk();
        byte[] b = Encoding.UTF8.GetBytes(html);
        var stack = Nome.Port.NewCells();
        var st = Nome.Port.NewCells();
        var afe = Nome.Port.NewCells();
        var toks = Nome.Port.NewCells();
        int root;
        if (ctx.Length == 0) {
            root = Nome.Tree.Build(b, w.Nodes, w.Attrs, w.Text, stack, st, afe, toks);
        } else {
            var (tag, space) = TreeContext(ctx);
            root = Nome.Tree.BuildFragment(b, w.Nodes, w.Attrs, w.Text, stack, st,
                                           afe, toks, tag, space,
                                           TreeMode(tag, space), 0);
        }
        Nome.Slots.Assign(w.Slotof, w.Nodes, w.Attrs, w.Text);

        w.Out = Nome.Port.NewCells();
        w.N = 0;
        if (ctx.Length == 0) {
            w.Walk(root, 0);
        } else {
            for (int k = Nome.Dom.FirstChild(w.Nodes, root); k >= 0;
                 k = w.Field(k, Nome.Dom.NfNext())) {
                w.Walk(k, 0);
            }
        }
        int ntree = w.N;
        var body = w.Out;
        w.Out = Nome.Port.NewCells();
        w.N = 0;
        w.FlatWalk(root, 0);
        int nflat = w.N;
        var flatBody = w.Out;

        Nome.Port.CellsPush(outv, ntree);
        for (int i = 0; i < Nome.Port.CellsLen(body); i++) {
            Nome.Port.CellsPush(outv, Nome.Port.CellsAt(body, i));
        }
        Nome.Port.CellsPush(outv, nflat);
        for (int i = 0; i < Nome.Port.CellsLen(flatBody); i++) {
            Nome.Port.CellsPush(outv, Nome.Port.CellsAt(flatBody, i));
        }
    }

    // One html5lib TOKENIZER case: the raw token stream as `kind start span`
    // triples. `driver.go` documents why this is the smallest kind in the
    // file -- the reconstruction belongs to whoever builds the strings.
    static void TokenRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string src = CaseField(c, 0);
        int mode = CaseCells(c, 1)[0];
        string tag = CaseField(c, 2);
        var s = Nome.Port.NewCells();
        Nome.Tokens.TokenizeIn(s, Encoding.UTF8.GetBytes(src), mode,
                               Encoding.UTF8.GetBytes(tag));
        int n = Nome.Port.CellsLen(s);
        Nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            Nome.Port.CellsPush(outv, Nome.Port.CellsAt(s, i));
        }
    }

    // One row of WPT's `dom/nodes/selectors.js`. `driver.go` documents the
    // layout and why this is a ROW and not a document.
    static void SelectorRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string sel = CaseField(c, 1);
        var nodes = Nome.Port.NewCells();
        var attrs = Nome.Port.NewCells();
        var text = Nome.Port.NewCells();
        var slotof = Nome.Port.NewCells();
        int root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        Nome.Slots.Assign(slotof, nodes, attrs, text);

        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = Nome.Port.NewCells();
        Nome.Csstokens.CssTokenize(toks, sb);
        var prog = Nome.Port.NewCells();
        if (Nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            for (int a = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfAttrs()); a >= 0;
                 a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext())) {
                if (str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()),
                        Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan())) == "id") {
                    return str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()),
                               Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        // THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
        // element child rather than the first -- `driver.go` says why.
        int docEl = -1;
        for (int k = Nome.Dom.FirstChild(nodes, root); k >= 0;
             k = Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfNext())) {
            if (Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var bounds = Nome.Port.NewCells();
        var reg = Nome.Port.NewCells();
        var ids = new List<string>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                if (Nome.Selectors.Matches(nodes, attrs, text, sb, toks, prog,
                                           bounds, n, docEl, slotof, reg, -1) == 1) {
                    string id = idOf(n);
                    if (id.Length > 0) ids.Add(id);
                }
            }
            var kids = new List<int>();
            for (int ch = Nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = Nome.Dom.NodeAt(nodes, ch, Nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
        }
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, ids.Count);
        foreach (var id in ids) PushText(outv, id);
    }

    // One of CSS Selectors 4 17's worked examples. The packing is undone here
    // and not in the script -- `driver.go` says why.
    static void SpecRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string sel = CaseField(c, 0);
        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = Nome.Port.NewCells();
        Nome.Csstokens.CssTokenize(toks, sb);
        var prog = Nome.Port.NewCells();
        if (Nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            for (int i = 0; i < 4; i++) Nome.Port.CellsPush(outv, 0);
            return;
        }
        int sp = Nome.Selectors.Specificity(prog, 0);
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, sp / 1048576);
        Nome.Port.CellsPush(outv, (sp / 1024) % 1024);
        Nome.Port.CellsPush(outv, sp % 1024);
    }

    // One row of nome's OWN selector fixtures. `driver.go` documents the case
    // layout and why the walk descends into shadow roots.
    static void ScopedRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string sel = CaseField(c, 1);
        string scopeId = CaseField(c, 2);
        string regSpec = CaseField(c, 3);
        string detachId = CaseField(c, 4);

        var nodes = Nome.Port.NewCells();
        var attrs = Nome.Port.NewCells();
        var text = Nome.Port.NewCells();
        var slotof = Nome.Port.NewCells();
        int root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        Nome.Slots.Assign(slotof, nodes, attrs, text);

        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            for (int a = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfAttrs()); a >= 0;
                 a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext())) {
                if (str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()),
                        Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan())) == "id") {
                    return str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()),
                               Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        var all = new List<int>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                all.Add(n);
            }
            var kids = new List<int>();
            for (int ch = Nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = Nome.Dom.NodeAt(nodes, ch, Nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
            int sh = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfShadow());
            if (sh >= 0) stack.Add(sh);
        }
        System.Func<string, int> byId = (want) => {
            foreach (var n in all) if (idOf(n) == want) return n;
            return -1;
        };

        var reg = Nome.Port.NewCells();
        BuildRegistry(reg, text, regSpec);
        if (detachId.Length > 0) {
            int n = byId(detachId);
            if (n >= 0) Nome.Dom.Detach(nodes, n);
        }

        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = Nome.Port.NewCells();
        Nome.Csstokens.CssTokenize(toks, sb);
        var prog = Nome.Port.NewCells();
        if (Nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        int scope = -1;
        if (scopeId.Length > 0) {
            int host = byId(scopeId);
            if (host >= 0) scope = Nome.Dom.NodeAt(nodes, host, Nome.Dom.NfShadow());
        }
        int docEl = -1;
        for (int k = Nome.Dom.FirstChild(nodes, root); k >= 0;
             k = Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfNext())) {
            if (Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var bounds = Nome.Port.NewCells();
        var ids = new List<string>();
        foreach (var n in all) {
            if (Nome.Selectors.Matches(nodes, attrs, text, sb, toks, prog,
                                       bounds, n, docEl, slotof, reg, scope) == 1) {
                string id = idOf(n);
                if (id.Length > 0) ids.Add(id);
            }
        }
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, ids.Count);
        foreach (var id in ids) PushText(outv, id);
    }

    // One row of `test/selectors/expand.json`: what the EXPANSION CONTEXT
    // (SPEC 2.0.2) answers about the document. `driver.go` documents the case
    // layout, why a root is NAMED, and why the id map is built before the
    // detach.
    static void ExpandRow(Nome.Port.Cells outv, Nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string kind = CaseField(c, 1);
        string fromId = CaseField(c, 2);
        string sel = CaseField(c, 3);
        string detachId = CaseField(c, 4);

        var nodes = Nome.Port.NewCells();
        var attrs = Nome.Port.NewCells();
        var text = Nome.Port.NewCells();
        var slotof = Nome.Port.NewCells();
        int root = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, Nome.Port.NewCells(), Nome.Port.NewCells(),
            Nome.Port.NewCells(), Nome.Port.NewCells());
        Nome.Slots.Assign(slotof, nodes, attrs, text);

        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            if (n < 0) return "";
            for (int a = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfAttrs()); a >= 0;
                 a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext())) {
                if (str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()),
                        Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan())) == "id") {
                    return str(Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()),
                               Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        var byId = new Dictionary<string, int>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                string id = idOf(n);
                if (id.Length > 0 && !byId.ContainsKey(id)) byId[id] = n;
            }
            var kids = new List<int>();
            for (int ch = Nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = Nome.Dom.NodeAt(nodes, ch, Nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
            int sh = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfShadow());
            if (sh >= 0) stack.Add(sh);
        }
        System.Func<string, int> find = (want) =>
            byId.ContainsKey(want) ? byId[want] : -1;

        if (detachId.Length > 0) {
            int n = find(detachId);
            if (n >= 0) Nome.Dom.Detach(nodes, n);
        }
        int el = find(fromId);
        if (el < 0) {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        int docEl = -1;
        for (int k = Nome.Dom.FirstChild(nodes, root); k >= 0;
             k = Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfNext())) {
            if (Nome.Dom.NodeAt(nodes, k, Nome.Dom.NfKind()) == Nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var reg = Nome.Port.NewCells();
        var list = Nome.Port.NewCells();
        List<string> named = null;
        if (kind == "children") {
            Nome.Expand.Children(list, nodes, el);
        } else if (kind == "ancestors") {
            Nome.Expand.Ancestors(list, nodes, el);
        } else if (kind == "root") {
            int n = Nome.Expand.RootOf(nodes, el);
            int k = Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfKind());
            if (k == Nome.Dom.NkDocument()) {
                named = new List<string> { "document" };
            } else if (k == Nome.Dom.NkShadow()) {
                named = new List<string> {
                    "shadow:" + idOf(Nome.Dom.NodeAt(nodes, n, Nome.Dom.NfParent())) };
            } else {
                string id = idOf(n);
                named = id.Length > 0 ? new List<string> { id } : new List<string>();
            }
        } else if (kind == "live") {
            named = Nome.Expand.Live(nodes, el, root) == 1
                ? new List<string> { fromId } : new List<string>();
        } else if (kind == "closest" || kind == "query") {
            byte[] sb = Encoding.UTF8.GetBytes(sel);
            var toks = Nome.Port.NewCells();
            Nome.Csstokens.CssTokenize(toks, sb);
            var prog = Nome.Port.NewCells();
            if (Nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
                Nome.Port.CellsPush(outv, 0);
                Nome.Port.CellsPush(outv, 0);
                return;
            }
            var bounds = Nome.Port.NewCells();
            if (kind == "closest") {
                int n = Nome.Expand.Closest(nodes, attrs, text, sb, toks, prog,
                                            bounds, el, docEl, slotof, reg, -1);
                string id = idOf(n);
                named = (n < 0 || id.Length == 0)
                    ? new List<string>() : new List<string> { id };
            } else {
                Nome.Expand.Query(list, nodes, attrs, text, sb, toks, prog,
                                  bounds, el, docEl, slotof, reg, -1);
            }
        } else {
            Nome.Port.CellsPush(outv, 0);
            Nome.Port.CellsPush(outv, 0);
            return;
        }
        var ids = named;
        if (ids == null) {
            ids = new List<string>();
            for (int i = 0; i < Nome.Port.CellsLen(list); i++) {
                string id = idOf(Nome.Port.CellsAt(list, i));
                if (id.Length > 0) ids.Add(id);
            }
        }
        Nome.Port.CellsPush(outv, 1);
        Nome.Port.CellsPush(outv, ids.Count);
        foreach (var id in ids) PushText(outv, id);
    }

    // THE WHOLE PIPELINE (D953): `--stage=render`, the same question the Go
    // and Rust arms answer -- the document expanded, resolved through a
    // filesystem root, projected on one fixed medium and emitted, printed as
    // the PDF's length and bytes. The C# host has had its embedder API since
    // P7; this is the stage that compares it end to end.
    // AND THE BUNDLE (D954): the resolved `Document` marshalled, which is
    // `driver.go`'s `--stage=bundle` -- P2.24's identity question, asked of
    // the C# host.
    // A FILE'S BYTES AS UTF-8, A LEADING BYTE ORDER MARK KEPT (B22), as the
    // Go, Rust and Java drivers read it: `File.ReadAllText` drops a UTF-8 mark
    // and decodes a UTF-16 one, so a marked input was a different document
    // here. Kin's `bom-skip` reads the mark; an invalid byte is U+FFFD.
    static string Source(string file) {
        return new System.Text.UTF8Encoding(false).GetString(System.IO.File.ReadAllBytes(file));
    }

    static int Bundle(string file, string baseUrl, string root) {
        var eng = Make(baseUrl, root);
        var d = System.Environment.GetEnvironmentVariable("NOME_DRIVER_TREE")=="1" ? eng.ExpandTree(ReplayTree(Source(file))) : eng.Expand(Source(file));
        if (root != "") d.Resolve(eng);
        Console.Out.Write(d.Marshal());
        return 0;
    }

    static Nome.Packs PackSet;
    static readonly System.Collections.Generic.List<string> PackLog = new();

    // D1462's knobs (see the Go driver), or null.
    static Nome.Packs PacksFromEnv() {
        var m = System.Environment.GetEnvironmentVariable("NOME_PACK_MODE");
        int mode = m == "never" ? Nome.Packs.Never : m == "cache" ? Nome.Packs.Cache : m == "auto" ? Nome.Packs.Auto : 0;
        if (mode == 0) return null;
        var cache = System.Environment.GetEnvironmentVariable("NOME_PACK_CACHE");
        var p = new Nome.Packs().Mode(mode).Fetcher(Nome.Packs.HttpFetcher()).CacheDir(string.IsNullOrEmpty(cache) ? null : cache)
            .Required(System.Environment.GetEnvironmentVariable("NOME_PACK_REQUIRED") == "1");
        var limit = System.Environment.GetEnvironmentVariable("NOME_PACK_CACHE_LIMIT");
        if (!string.IsNullOrEmpty(limit)) p.CacheLimit(long.Parse(limit, System.Globalization.CultureInfo.InvariantCulture));
        var mirrors = System.Environment.GetEnvironmentVariable("NOME_PACK_MIRRORS");
        if (!string.IsNullOrEmpty(mirrors)) p.Mirrors(mirrors.Split(','), true);
        var cat = System.Environment.GetEnvironmentVariable("NOME_PACK_CATALOGUE");
        if (!string.IsNullOrEmpty(cat)) p.Catalogue(System.IO.File.ReadAllBytes(cat));
        var hook = System.Environment.GetEnvironmentVariable("NOME_PACK_HOOK") ?? "";
        if (hook != "" && hook != "none") {
            p.OnPackNeeded(r => {
                PackLog.Add("hook " + r.Pack + " " + r.Kind + " " + r.Tag + " " + r.Want + " " + r.Bytes + " " + r.Licence + " " + (r.Redistributable ? "true" : "false") + " " + r.Urls.Count);
                if (hook == "fetch") return Nome.Packs.PackDecision.Fetch();
                if (hook == "decline") return Nome.Packs.PackDecision.Decline();
                if (hook.StartsWith("provide:")) {
                    var f = System.IO.Path.Combine(hook.Substring(8), r.Sha256);
                    return Nome.Packs.PackDecision.Provide(System.IO.File.Exists(f) ? System.IO.File.ReadAllBytes(f) : new byte[0]);
                }
                if (hook.StartsWith("source:")) {
                    // D1488: the same file as a Stream (seekable: its Length is checked first).
                    var f = System.IO.Path.Combine(hook.Substring(7), r.Sha256);
                    return Nome.Packs.PackDecision.Provide(System.IO.File.Exists(f) ? (System.IO.Stream) System.IO.File.OpenRead(f) : new System.IO.MemoryStream());
                }
                return Nome.Packs.PackDecision.Defer();
            });
        }
        p.OnPackStatus(st => PackLog.Add("status " + st.Pack + " " + Nome.Packs.StateName(st.State) + " " + st.Source));
        p.OnPackEvent(e => {
            if (e.Kind != Nome.Packs.Progress) PackLog.Add("event " + e.Kind + " " + e.Pack + " " + e.Mirror);
            return false;
        });
        return p;
    }

    // THE EXECUTOR UNDER STRESS (PP0, D1472): `--stage=stress` renders the
    // document twelve times AT ONCE, each on an engine of its own with one of four
    // executors (serial, the stock pool at 2, 3 and 8 workers) and one of two n-up
    // settings, twice each, and every PDF must be its settings' serial bytes. The
    // two references must differ, or a crossed setting would not show.
    static int Stress(string file, string baseUrl, string root) {
        string html = Source(file);
        var medium = new Nome.Medium(40800, 52800, 52800, Nome.Wm.WmHorizontalTb(), Nome.Wm.WmLtr());
        byte[] one = Make(baseUrl, root, 0, "1").Render(html, medium);
        byte[] two = Make(baseUrl, root, 0, "2").Render(html, medium);
        if (System.Linq.Enumerable.SequenceEqual(one, two)) Die("stress: n-up 1 and 2 print the same bytes, so a crossed setting would not show");
        const int renders = 12;
        var fails = new string[renders];
        var ts = new System.Threading.Thread[renders];
        for (int j = 0; j < renders; j++) {
            int k = j;
            ts[j] = new System.Threading.Thread(() => {
                int threads = new[] { 0, 2, 3, 8 }[k % 4];
                string up = new[] { "1", "2" }[k / 4 % 2];
                try {
                    var e = Make(baseUrl, root, threads, up);
                    for (int r = 0; r < 2; r++)
                        if (!System.Linq.Enumerable.SequenceEqual(e.Render(html, medium), up == "1" ? one : two)) {
                            fails[k] = "render " + k + " (threads " + threads + ", n-up " + up + ") changed bytes";
                            return;
                        }
                } catch (Exception err) {
                    fails[k] = "render " + k + " (threads " + threads + ", n-up " + up + "): " + err.Message;
                }
            });
            ts[j].Start();
        }
        foreach (var t in ts) t.Join();
        foreach (var f in fails) if (f != null) Die("stress: " + f);
        Console.WriteLine("stress ok: " + renders + " renders at once, serial and 2/3/8 workers, n-up 1 and 2, each its settings' serial bytes");
        return 0;
    }

    // VT6: `--decoder=test` installs the test-pattern MediaDecoder.
    static string decoderName = "";

    static Nome.Engine Make(string baseUrl, string root, int stressThreads = -1, string stressUp = null) {
        var cfg = Nome.Engine.NewConfig();
        if (decoderName == "test") cfg.MediaDecoder(new TestDecoder());
        else if (decoderName != "") Die("--decoder takes test");
        cfg.BaseURL = baseUrl;
        if (stressUp != null) cfg.Setting("imposition", "cut").Setting("n-up", stressUp);
        // NOME_THREADS=N (PP0, D1472): see the Go driver.
        int threads = stressThreads;
        if (threads < 0 && !int.TryParse(System.Environment.GetEnvironmentVariable("NOME_THREADS"), out threads)) threads = 0;
        if (threads > 1)
            cfg.Executor(Nome.Executors.Workers(threads));
        // NOME_FIXED_ENTROPY=seed (D1415): see the Go driver.
        string fixedSeed = System.Environment.GetEnvironmentVariable("NOME_FIXED_ENTROPY");
        if (fixedSeed != null) cfg.FixedEntropy(long.Parse(fixedSeed, System.Globalization.CultureInfo.InvariantCulture));
        // NOME_JOB_SETTINGS=name=value;... and NOME_OUTPUT_INTENT=path (D1377).
        foreach (var spec in (System.Environment.GetEnvironmentVariable("NOME_JOB_SETTINGS") ?? "").Split(';')) {
            int eq = spec.IndexOf('=');
            if (eq > 0) cfg.Setting(spec.Substring(0, eq), spec.Substring(eq + 1));
        }
        var intentPath = System.Environment.GetEnvironmentVariable("NOME_OUTPUT_INTENT");
        if (!string.IsNullOrEmpty(intentPath)) cfg.OutputIntent(System.IO.File.ReadAllBytes(intentPath));
        // NOME_FONT_PACKS=name=path;name=path registers optional font packs (B9).
        foreach (var spec in (System.Environment.GetEnvironmentVariable("NOME_FONT_PACKS") ?? "").Split(';')) {
            int eq = spec.IndexOf('=');
            if (eq > 0) cfg.FontPack(spec.Substring(0, eq), System.IO.File.ReadAllBytes(spec.Substring(eq + 1)));
        }
        // NOME_PACKS=path;... registers resource packs (B15).
        foreach (var path in (System.Environment.GetEnvironmentVariable("NOME_PACKS") ?? "").Split(';')) {
            if (path != "") cfg.Pack(System.IO.File.ReadAllBytes(path));
        }
        // NOME_HYPHENATION=tag=format:path;... registers hyphenation dictionaries (B15).
        foreach (var spec in (System.Environment.GetEnvironmentVariable("NOME_HYPHENATION") ?? "").Split(';')) {
            int heq = spec.IndexOf('='), hcolon = spec.IndexOf(':');
            if (heq > 0 && hcolon > heq) cfg.Hyphenation(spec.Substring(0, heq), spec.Substring(heq + 1, hcolon - heq - 1),
                System.IO.File.ReadAllBytes(spec.Substring(hcolon + 1)));
        }
        // NOME_PACK_* (D1462): pack requests, the Go driver's knobs.
        PackSet = PacksFromEnv();
        if (PackSet != null) cfg.Packs(PackSet);
        // NOME_EXPANDERS (BG2b, D1660): see the Go driver.
        var expanderPath = System.Environment.GetEnvironmentVariable("NOME_EXPANDERS");
        if (!string.IsNullOrEmpty(expanderPath)) WithExpanders(cfg, expanderPath);
        int colon = baseUrl.IndexOf(':');
        string scheme = colon < 0 ? "" : baseUrl.Substring(0, colon);
        cfg.Resolver(scheme, u => {
            if (!u.StartsWith(baseUrl)) return Nome.Resources.Outcome.Absent();
            string rel = u.Substring(baseUrl.Length);
            if (rel == "" || rel.Contains("..")) return Nome.Resources.Outcome.Absent();
            if (System.Environment.GetEnvironmentVariable("NOME_SVG_HTTP")=="1") {
                using var reply=new System.Diagnostics.Process();
                reply.StartInfo=new System.Diagnostics.ProcessStartInfo("curl") {UseShellExecute=false,RedirectStandardOutput=true,RedirectStandardError=true};
                foreach (string arg in new[]{"--silent","--fail","--max-time","10","--",u}) reply.StartInfo.ArgumentList.Add(arg);
                reply.Start(); using var body=new System.IO.MemoryStream(); reply.StandardOutput.BaseStream.CopyTo(body); reply.WaitForExit();
                return reply.ExitCode==0?Nome.Resources.Outcome.Found(body.ToArray()):Nome.Resources.Outcome.Absent();
            }
            string path = System.IO.Path.Combine(root, rel.Replace('/', System.IO.Path.DirectorySeparatorChar));
            if (!System.IO.File.Exists(path)) return Nome.Resources.Outcome.Absent();
            return Nome.Resources.Outcome.Found(System.IO.File.ReadAllBytes(path));
        });
        return new Nome.Engine(cfg);
    }

    // NOME_EXPANDERS' lines registered (BG2b, D1660), the Go driver's
    // withExpanders: per tag, in the order the file first names it, a shadow
    // root, a children replacement, or an ask (ctx.expand of the first element
    // with a tag).
    static void WithExpanders(Nome.Engine.Config cfg, string path) {
        var order = new System.Collections.Generic.List<string>();
        var parts = new System.Collections.Generic.Dictionary<string, System.Collections.Generic.List<string[]>>();
        foreach (var line in System.IO.File.ReadAllText(path).Split('\n')) {
            var f = line.Trim().Split(' ', 3);
            if (f.Length < 2) continue;
            if (!parts.ContainsKey(f[0])) { order.Add(f[0]); parts[f[0]] = new System.Collections.Generic.List<string[]>(); }
            parts[f[0]].Add(new[] { f[1], f.Length > 2 ? f[2] : "" });
        }
        foreach (var tag in order) {
            var ps = parts[tag];
            cfg.Expander(tag, (Nome.Context ctx) => {
                var a = new Nome.Answer();
                foreach (var p in ps) {
                    if (p[0] == "shadow") a = a.WithShadow(p[1]);
                    else if (p[0] == "children") a = a.WithChildren(p[1]);
                    else if (p[0] == "ask") {
                        var d = ctx.Document();
                        foreach (int el in d.Elements()) {
                            if (d.TagName(el) == p[1]) { ctx.Expand(el); break; }
                        }
                    }
                }
                return a;
            });
        }
    }

    static int Render(string file, string baseUrl, string root) {
        var eng = Make(baseUrl, root);
        string html=Source(file);
        var medium=new Nome.Medium(40800,52800,52800,Nome.Wm.WmHorizontalTb(),Nome.Wm.WmLtr());
        byte[] pdf;
        // NOME_DRIVER_HISTORY=<file> (D1506): that document rendered first on
        // this engine and the input resolved twice; driver.go has the rest.
        var history = System.Environment.GetEnvironmentVariable("NOME_DRIVER_HISTORY");
        if (!string.IsNullOrEmpty(history)) {
            eng.Render(Source(history), medium);
            var hd = eng.Expand(html);
            hd.Resolve(eng);
            hd.Resolve(eng);
            pdf = eng.Emit(eng.Project(hd, medium), hd);
        } else if (!string.IsNullOrEmpty(System.Environment.GetEnvironmentVariable("NOME_EXPANDERS"))
                   && System.Environment.GetEnvironmentVariable("NOME_RENDER_LAZY") != "1") {
            // BG2b (D1660): with expanders and without NOME_RENDER_LAZY, the
            // staged render, the eager form; this arm's render is Engine.Render.
            var sd = eng.Expand(html);
            sd.Resolve(eng);
            pdf = eng.Emit(eng.Project(sd, medium), sd);
        } else if (System.Environment.GetEnvironmentVariable("NOME_DRIVER_TREE")=="1") {
            var td = eng.ExpandTree(ReplayTree(html));
            td.Resolve(eng);
            pdf = eng.Emit(eng.Project(td, medium), td);
        } else {
            try {
                pdf=eng.Render(html,medium);
            } catch (System.Exception) {
                // D1488: a refused render still leaves its pack log.
                if (PackSet != null) {
                    foreach (var n in PackSet.TakeNotes()) PackLog.Add("note " + n);
                    PackLog.Add("summary " + PackSet.Summary());
                    PackLog.Add("json " + PackSet.StatusJson());
                    var failedLog = System.Environment.GetEnvironmentVariable("NOME_PACK_LOG");
                    if (!string.IsNullOrEmpty(failedLog)) System.IO.File.WriteAllText(failedLog, string.Join("\n", PackLog) + "\n");
                }
                throw;
            }
        }
        if (PackSet != null) {
            foreach (var n in PackSet.TakeNotes()) PackLog.Add("note " + n);
            // D1483: what the render's requests came to (`bb packs` reads these two).
            PackLog.Add("summary " + PackSet.Summary());
            PackLog.Add("json " + PackSet.StatusJson());
            var logPath = System.Environment.GetEnvironmentVariable("NOME_PACK_LOG");
            if (!string.IsNullOrEmpty(logPath)) System.IO.File.WriteAllText(logPath, string.Join("\n", PackLog) + "\n");
        }
        if (System.Environment.GetEnvironmentVariable("NOME_SVG_CACHE_TEST")=="1") {
            if (!System.Linq.Enumerable.SequenceEqual(pdf,eng.Render(html,medium))) throw new ArgumentException("warm SVG cache changed PDF");
            eng.Render(html+"<svg width='8' height='8'><rect width='8' height='8' fill='red'/></svg>",medium);
            if (!System.Linq.Enumerable.SequenceEqual(pdf,eng.Render(html,medium))) throw new ArgumentException("reordered SVG documents changed PDF");
        }
        // STREAMED (D1230), as render.java says: no StringBuilder of the
        // whole decimal text, its string, or the console's encoding of it.
        Console.Out.Flush();
        using (var o = new System.IO.BufferedStream(Console.OpenStandardOutput(), 1 << 16)) {
            byte[] head = System.Text.Encoding.ASCII.GetBytes(pdf.Length.ToString(System.Globalization.CultureInfo.InvariantCulture));
            o.Write(head, 0, head.Length);
            foreach (byte c in pdf) {
                int v = c;
                o.WriteByte((byte)' ');
                if (v >= 100) o.WriteByte((byte)('0' + v / 100));
                if (v >= 10) o.WriteByte((byte)('0' + v / 10 % 10));
                o.WriteByte((byte)('0' + v % 10));
            }
        }
        return 0;
    }

    // FNV-1a over b: the frame fingerprint `bb vt` compares, the same four
    // lines in every driver.
    static string Fnv64(byte[] b) {
        ulong h = 14695981039346656037UL;
        foreach (byte c in b) { h ^= c; unchecked { h *= 1099511628211UL; } }
        return h.ToString("x16");
    }

    // VT1's `--stage=scene` (`bb vt`): see driver.go's sceneStage.
    static int SceneStage(string file, string baseUrl, string root, string timeline, string at,
                          System.Collections.Generic.List<string[]> frame, string sequence, string audio) {
        var eng = Make(baseUrl, root);
        string tl = null;
        if (timeline != "") {
            try { tl = new System.Text.UTF8Encoding(false).GetString(System.IO.File.ReadAllBytes(timeline)); }
            catch (System.IO.IOException ex) { Die(ex.Message); }
        }
        Nome.Scene sc;
        try { sc = eng.Scene(Source(file), tl); }
        catch (Nome.NomeException ex) { Console.Error.WriteLine(ex.Message); return 1; }
        int said = 0;
        void Diags() {
            var ds = sc.Diagnostics();
            for (int k = said; k < ds.Count; k++) {
                var d = ds[k];
                Console.Out.Write("diag " + d.Severity + " " + d.Name + " " + d.Cue + " " + d.Pointer + " " + d.Line + " " + d.Col + " " + d.Message + "\n");
            }
            said = ds.Count;
        }
        Diags();
        try {
            string c = sc.Canonical();
            Console.Out.Write("canonical " + System.Text.Encoding.UTF8.GetByteCount(c) + " " + Fnv64(System.Text.Encoding.UTF8.GetBytes(c)) + "\n");
        } catch (Nome.NomeException ex) {
            Console.Out.Write("refused " + ex.Message + "\n");
            return 0;
        }
        var set = new System.Collections.Generic.Dictionary<string, string>();
        foreach (var kv in frame) set[kv[0]] = kv[1];
        var times = new System.Collections.Generic.List<Nome.Time>();
        foreach (var a in at.Split(',')) {
            if (a == "") continue;
            try { times.Add(Nome.Time.Parse(a)); }
            catch (Nome.NomeException ex) { Console.Error.WriteLine(ex.Message); return 1; }
        }
        var frames = new byte[times.Count][];
        try { sc.RenderFrames(times, set, (i, f) => { frames[i] = f; return false; }); }
        catch (Nome.NomeException ex) { Console.Out.Write("refused " + ex.Message + "\n"); return 0; }
        for (int i = 0; i < times.Count; i++) {
            var one = sc.RenderFrame(times[i], set);
            if (!System.Linq.Enumerable.SequenceEqual(one, frames[i]))
                Die("the batch's frame at " + times[i] + " is not render_frame's");
            Console.Out.Write("frame " + times[i] + " " + one.Length + " " + Fnv64(one) + "\n");
        }
        if (audio != "") AudioStage(sc, audio);
        if (sequence != "") SequenceStage(sc, set, sequence);
        // AND THE ONES A FRAME ADDS (`vt-frame-overflow`), after the frames.
        Diags();
        return 0;
    }

    // VT7's part of `--stage=scene`: see driver.go's audioStage.
    static void AudioStage(Nome.Scene sc, string spec) {
        int at = spec.IndexOf('@');
        var seq = new Nome.Sequence(at < 0 ? spec : spec.Substring(0, at), at < 0 ? "" : spec.Substring(at + 1));
        Nome.AudioPlan plan;
        try { plan = sc.Audio(seq); }
        catch (Nome.NomeException ex) { Console.Out.Write("refused " + ex.Message + "\n"); return; }
        string json = plan.Json.EndsWith("\n") ? plan.Json.Substring(0, plan.Json.Length - 1) : plan.Json;
        foreach (var l in json.Split('\n')) Console.Out.Write("audio " + l + "\n");
        for (int i = 0; i < plan.Sources.Count; i++) {
            var blob = plan.Sources[i].Blob ?? System.Array.Empty<byte>();
            Console.Out.Write("audio-source " + i + " " + blob.Length + " " + Fnv64(blob) + "\n");
        }
        var rec = new AudioRecorder();
        try { sc.Encode(seq, null, rec, System.IO.Stream.Null); }
        catch (Nome.NomeException ex) { Die("the audio recorder's encode failed: " + ex.Message); }
        if (rec.Json != plan.Json || rec.Sources != plan.Sources.Count)
            Die("the encoder was opened with another audio plan than Scene.Audio's");
    }

    // An encoder that takes audio and keeps the plan it is opened with.
    sealed class AudioRecorder : Nome.IEncoder, Nome.IEncoderSession {
        public string Json = ""; public int Sources;
        public string Name => "audio-recorder";
        public Nome.EncoderCapabilities Capabilities => new(new[] { "rgba8" }, true, true);
        public Nome.IEncoderSession Open(Nome.StreamInfo info, System.IO.Stream output) {
            Json = info.Audio.Json; Sources = 0;
            foreach (var s in info.Audio.Sources) if (s.Blob != null) Sources++;
            return this;
        }
        public void Frame(Nome.Picture p) { }
        public long Finish() => 0;
    }

    // VT5's part of `--stage=scene`: see driver.go's sequenceStage.
    static void SequenceStage(Nome.Scene sc, System.Collections.Generic.Dictionary<string, string> set, string sequence) {
        int at = sequence.IndexOf('@');
        var seq = new Nome.Sequence(at < 0 ? sequence : sequence.Substring(0, at), at < 0 ? "" : sequence.Substring(at + 1));
        var lines = new System.Collections.Generic.List<string>();
        try { sc.Frames(seq, set, p => lines.Add("picture " + p.Index + " " + p.Span + " " + p.Time + " " + Fnv64(p.Pixels))); }
        catch (Nome.NomeException ex) { Console.Out.Write("refused " + ex.Message + "\n"); return; }
        foreach (var l in lines) Console.Out.Write(l + "\n");
        foreach (var kind in new[] { "gif", "apng", "png" }) {
            var ms = new System.IO.MemoryStream();
            long n;
            try { n = sc.Encode(seq, set, Nome.Encoders.Builtin(kind), ms); }
            catch (Nome.NomeException ex) { Console.Out.Write("refused " + ex.Message + "\n"); return; }
            var b = ms.ToArray();
            if (n != b.Length) Die("the " + kind + " encoder says it wrote " + n + " bytes, the writer got " + b.Length);
            Console.Out.Write("encode " + kind + " " + b.Length + " " + Fnv64(b) + "\n");
        }
    }

    static int Main(string[] argv) {
        System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
        string stage = "", kind = "", baseUrl = "", root = "", file = "", timeline = "", atTimes = "", sequence = "", audio = "";
        var frameSet = new System.Collections.Generic.List<string[]>();
        foreach (var a in argv) {
            if (a.StartsWith("--timeline=")) timeline = a.Substring(11);
            else if (a.StartsWith("--at=")) atTimes = a.Substring(5);
            else if (a.StartsWith("--sequence=")) sequence = a.Substring(11);
            else if (a.StartsWith("--audio=")) audio = a.Substring(8);
            else if (a.StartsWith("--decoder=")) decoderName = a.Substring(10);
            else if (a.StartsWith("--frame-setting=")) {
                string rest = a.Substring(16);
                int i = rest.IndexOf('=');
                if (i < 0) Die("--frame-setting wants <name>=<value>");
                frameSet.Add(new[] { rest.Substring(0, i), rest.Substring(i + 1) });
            }
            else if (a.StartsWith("--stage=")) stage = a.Substring(8);
            else if (a.StartsWith("--kind=")) kind = a.Substring(7);
            else if (a.StartsWith("--base=")) baseUrl = a.Substring(7);
            else if (a.StartsWith("--root=")) root = a.Substring(7);
            else if (!a.StartsWith("--")) file = a;
            else Die("unknown argument " + a);
        }
        if (stage == "vector") {
            var output = Nome.Port.NewCells();
            if (Nome.Vectorref.VrPdf(System.IO.File.ReadAllBytes(file), output) != 1) Die("vector fixture refused");
            Console.Write(Nome.Port.CellsLen(output));
            for (int i=0; i<Nome.Port.CellsLen(output); i++) Console.Write(" " + Nome.Port.CellsAt(output,i));
            return 0;
        }
        if (stage == "scene") {
            return SceneStage(file, baseUrl, root, timeline, atTimes, frameSet, sequence, audio);
        }
        if (stage == "render") {
            try { return Render(file, baseUrl, root); }
            catch (Nome.NomeException ex) {
                Console.Error.WriteLine(ex.Message);
                return 1;
            }
        }
        if (stage == "bundle") {
            return Bundle(file, baseUrl, root);
        }
        if (stage == "stress") {
            return Stress(file, baseUrl, root);
        }
        if (stage != "rows") {
            // A STAGE THIS ARM CANNOT ANSWER IS REFUSED, not answered empty.
            // The document stages want the embedder API and this target has
            // none; saying so is how the gate keeps knowing which arms it
            // actually compared.
            Die("this arm has only --stage=rows, --stage=render, --stage=bundle and --stage=scene");
        }
        var inCells = CellsOf(Console.In.ReadToEnd());
        int rows = Nome.Bundle.BnCount(inCells, Nome.Bundle.ScCase());
        if (rows < 0) Die("stdin is not a bundle");
        var sb = new StringBuilder();
        Nome.Bundle.BnBegin(sb, rows);
        var c2 = Nome.Port.NewCells();
        // A CURSOR AND NOT AN ORDINAL -- D584. `driver.go` has the argument
        // and the measurement.
        for (int at = Nome.Bundle.BnCursor(inCells); at >= 0;
             at = Nome.Bundle.BnStep(inCells, at)) {
            if (Nome.Bundle.BnKindAt(inCells, at) != Nome.Bundle.ScCase()) continue;
            Nome.Bundle.BnLoadAt(c2, inCells, at);
            var outv = Nome.Port.NewCells();
            switch (kind) {
                case "urls": UrlRow(outv, c2); break;
                case "graphemes":
                    BoundaryRow(outv, c2, Nome.Graphemes.GrBreakBetween,
                                Nome.Graphemes.GrCount); break;
                case "words":
                    BoundaryRow(outv, c2, Nome.Words.WbBreakBetween,
                                Nome.Words.WbCount); break;
                case "linebreak":
                    BoundaryRow(outv, c2, Nome.Linebreak.LbBreakBetween, null); break;
                case "normalize": NormalizeRow(outv, c2); break;
                case "bidiclasses": BidiRow(outv, c2, false); break;
                case "bidichars": BidiRow(outv, c2, true); break;
                case "wm": WmRow(outv, c2); break;
                case "docurl": DocurlRow(outv, c2); break;
                case "treeconf": TreeRow(outv, c2); break;
                case "conformance": TokenRow(outv, c2); break;
                case "selectors": SelectorRow(outv, c2); break;
                case "selscoped": ScopedRow(outv, c2); break;
                case "specificity": SpecRow(outv, c2); break;
                case "selexpand": ExpandRow(outv, c2); break;
                case "annotpayload": AnnotPayloadRow(outv, c2); break;
                case "annotregistry": AnnotRegistryRow(outv, c2); break;
                case "annotreadback": AnnotReadBackRow(outv, c2); break;
                case "annotdecide": AnnotDecideRow(outv, c2); break;
                case "annotpending": AnnotPendingRow(outv, c2); break;
                case "annotbatch": AnnotBatchRow(outv, c2); break;
                case "annotapply": AnnotApplyRow(outv, c2); break;
                case "annotrun": AnnotRunRow(outv, c2); break;
                case "annotcycle": AnnotCycleRow(outv, c2); break;
                case "annotdoc": AnnotDocRow(outv, c2); break;
                case "logical": LogicalRow(outv, c2); break;
                default: Die("unknown --kind " + kind); break;
            }
            Nome.Bundle.BnSection(sb, Nome.Bundle.ScAnswer(), outv);
        }
        Console.Out.Write(sb.ToString());
        Console.Out.Flush();
        return 0;
    }

    // A THIRD-PARTY FRONT END (D1467): driver.go's `replayTree` has the rest.
    static Nome.TreeBuilder ReplayTree(string html) {
        var nodes = Nome.Port.NewCells(); var attrs = Nome.Port.NewCells(); var text = Nome.Port.NewCells();
        int doc = Nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs, text,
                                  Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells(), Nome.Port.NewCells());
        var t = new Nome.TreeBuilder(false);
        ReplayWalk(nodes, attrs, text, t, doc, t.Document);
        return t;
    }

    static string Str(Nome.Port.Cells text, int at, int n) {
        var sb = new StringBuilder();
        for (int i = 0; i < n; i++) sb.Append(char.ConvertFromUtf32(Nome.Port.CellsAt(text, at + i)));
        return sb.ToString();
    }

    static readonly string[] ElNs = {Nome.TreeBuilder.NamespaceHtml, Nome.TreeBuilder.NamespaceMathMl, Nome.TreeBuilder.NamespaceSvg, ""};
    static readonly string[] AttrNs = {"", Nome.TreeBuilder.NamespaceXLink, Nome.TreeBuilder.NamespaceXml, Nome.TreeBuilder.NamespaceXmlns};

    static void ReplayWalk(Nome.Port.Cells nodes, Nome.Port.Cells attrs, Nome.Port.Cells text, Nome.TreeBuilder t, int from, int to) {
        for (int c = Nome.Dom.FirstChild(nodes, from); c >= 0; c = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfNext())) {
            int at = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfStart()), n = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfSpan());
            int kind = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfKind());
            int made = -1;
            if (kind == Nome.Dom.NkElement()) {
                made = t.Element(ElNs[Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfNs())], Str(text, at, n));
                for (int a = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfAttrs()); a >= 0; a = Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNext()))
                    t.Attr(made, AttrNs[Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNs())],
                           Str(text, Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfName()), Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfNameSpan())),
                           Str(text, Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValue()), Nome.Dom.AttrAt(attrs, a, Nome.Dom.AfValueSpan())));
            } else if (kind == Nome.Dom.NkText()) {
                made = t.Text(Str(text, at, n));
            } else if (kind == Nome.Dom.NkComment()) {
                made = t.Comment(Str(text, at, n));
            } else if (kind == Nome.Dom.NkPi()) {
                made = t.ProcessingInstruction(Str(text, at, n),
                    Str(text, Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfData()), Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfDataSpan())));
            } else if (kind == Nome.Dom.NkDoctype()) {
                int ps = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfPublicSpan()), ss = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfSystemSpan());
                made = t.Doctype(Str(text, at, n),
                    ps > 0 ? Str(text, Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfPublic()), ps) : "",
                    ss > 0 ? Str(text, Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfSystem()), ss) : "");
            }
            if (made < 0) continue;
            t.Append(to, made);
            if (kind == Nome.Dom.NkElement()) {
                int frag = Nome.Dom.NodeAt(nodes, c, Nome.Dom.NfShadow());
                if (frag >= 0 && Nome.Dom.NodeAt(nodes, frag, Nome.Dom.NfKind()) == Nome.Dom.NkFragment())
                    ReplayWalk(nodes, attrs, text, t, frag, made);
                ReplayWalk(nodes, attrs, text, t, c, made);
            }
        }
    }
}

// VT6: THE TEST-PATTERN DECODER, a MediaDecoder with no codec, so `bb vt`
// checks media pictures byte for byte on every host. The format and the
// pattern are specified above driver.go's `testDecoder`; every number is an
// integer, so every host draws the same bytes.
sealed class TestDecoder : Nome.IMediaDecoder {
    public string Name => "test";
    public IReadOnlyList<string> Capabilities => new[] { "video" };

    public Nome.IMediaSession Open(byte[] blob, string url) {
        var lines = Encoding.UTF8.GetString(blob).Split('\n');
        if (lines.Length == 0 || lines[0].Trim() != "nome-test-media 1")
            throw new System.IO.IOException(url + " is not test media");
        var m = new TestMedia { fpsN = 10, fpsD = 1, failFrame = -1 };
        for (int i = 1; i < lines.Length; i++) {
            var f = lines[i].Split((char[])null, StringSplitOptions.RemoveEmptyEntries);
            if (f.Length < 2) continue;
            switch (f[0]) {
            case "size": {
                int x = f[1].IndexOf('x');
                string w = x < 0 ? f[1] : f[1].Substring(0, x), h = x < 0 ? "" : f[1].Substring(x + 1);
                m.w = TestMedia.Int(w); m.h = TestMedia.Int(h);
                break;
            }
            case "fps": {
                int x = f[1].IndexOf('/');
                m.fpsN = TestMedia.Int(x < 0 ? f[1] : f[1].Substring(0, x));
                m.fpsD = x < 0 ? 1 : TestMedia.Int(f[1].Substring(x + 1));
                break;
            }
            case "frames": m.frames = TestMedia.Int(f[1]); break;
            case "audio": m.audio = f[1] == "1"; break;
            case "fail":
                if (f[1] == "open") throw new System.IO.IOException("the test media says it cannot be opened");
                if (f[1] == "frame" && f.Length > 2) m.failFrame = TestMedia.Int(f[2]);
                break;
            }
        }
        if (m.w <= 0 || m.h <= 0 || m.fpsN <= 0 || m.fpsD <= 0 || m.frames <= 0)
            throw new System.IO.IOException(url + " lacks a size, fps or frames");
        return m;
    }
}

sealed class TestMedia : Nome.IMediaSession {
    internal long w, h, fpsN, fpsD, frames, failFrame;
    internal bool audio;

    internal static long Int(string s) =>
        long.TryParse(s, System.Globalization.NumberStyles.AllowLeadingSign, System.Globalization.CultureInfo.InvariantCulture, out var v) ? v : 0;

    public Nome.MediaInfo Info() =>
        new(Nome.Time.Parse((frames * fpsD) + "/" + fpsN + "s"), (int)w, (int)h, fpsN + "/" + fpsD, audio);

    // An exact `N/Ds` or decimal `2.5s` time as num/den.
    static (long, long) Ratio(string t) {
        if (t.EndsWith("s")) t = t.Substring(0, t.Length - 1);
        int sl = t.IndexOf('/');
        if (sl >= 0) return (Int(t.Substring(0, sl)), Int(t.Substring(sl + 1)));
        int dot = t.IndexOf('.');
        string whole = dot < 0 ? t : t.Substring(0, dot), frac = dot < 0 ? "" : t.Substring(dot + 1);
        long den = 1;
        foreach (var _ in frac) den *= 10;
        return (Int(whole + frac), den);
    }

    public Nome.MediaFrame Frame(Nome.MediaRequest req) {
        var (tn, td) = Ratio(req.Time.ToString());
        long n = tn * fpsN / (td * fpsD);
        if (n < 0) n = 0;
        if (n >= frames) n = frames - 1;
        if (failFrame >= 0 && n >= failFrame)
            throw new System.IO.IOException("the test media says frame " + n + " cannot be decoded");
        long fw = req.Width, fh = req.Height;
        if (fw <= 0 || fh <= 0) { fw = w; fh = h; }
        var px = new byte[fw * fh * 4];
        long bar = n * w / frames;
        for (long y = 0; y < fh; y++) {
            for (long x = 0; x < fw; x++) {
                long X = x * w / fw, Y = y * h / fh;
                long i = (y * fw + x) * 4;
                byte r = (byte)(n * 37 % 256), g = (byte)(X * 255 / System.Math.Max(w - 1, 1)), b = (byte)(Y * 255 / System.Math.Max(h - 1, 1));
                if (X >= bar && X < bar + System.Math.Max(w / 16, 1)) { r = 255; g = 255; b = 255; }
                px[i] = r; px[i + 1] = g; px[i + 2] = b; px[i + 3] = 255;
            }
        }
        var pts = Nome.Time.Parse((n * fpsD) + "/" + fpsN + "s");
        return new Nome.MediaFrame(pts, (int)fw, (int)fh, "rgba8", px);
    }

    public void Close() { }
}
