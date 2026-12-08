// nome-driver, the C# arm: `--stage=rows` AND NOTHING ELSE.
//
// WHY THIS ARM EXISTS AND WHY IT IS SHORTER THAN THE OTHER TWO. A row corpus
// needs only the `Port` -- `Cells`, `SinkI32`, and the generated modules on
// top of them -- and all four targets have one. The DOCUMENT stages need the
// embedder API (SPEC §8), which is hand-written per host and exists for Rust
// and Go alone (P7). So Stage 2 of `docs/testing-architecture.md` is where
// four-arm coverage arrives FIRST, and this file is what arriving looks like:
// the stream walking is `nome.Bundle`, the answers are the generated modules,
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

    // The bundle's text back into the arena `nome.Bundle` reads. The bundle's
    // own header says this is the host's: splitting on whitespace is trivial
    // in every target and knowing what the integers MEAN is not.
    static nome.Port.Cells CellsOf(string text) {
        var c = nome.Port.NewCells();
        foreach (var f in text.Split((char[])null,
                                     StringSplitOptions.RemoveEmptyEntries)) {
            int n;
            if (!int.TryParse(f, out n)) {
                Die("the bundle held something that is not an integer: " + f);
            }
            nome.Port.CellsPush(c, n);
        }
        return c;
    }

    // The `nth` field of a case section as its cells: `nfields` then
    // `len cells…` per field. CELLS AND NOT BYTES -- a URL row's are UTF-8
    // bytes and a grapheme row's are CODE POINTS.
    static List<int> CaseCells(nome.Port.Cells c, int nth) {
        int n = nome.Port.CellsAt(c, 0);
        var outv = new List<int>();
        if (nth >= n) return outv;
        int i = 1;
        for (int f = 0; f < n; f++) {
            int span = nome.Port.CellsAt(c, i);
            if (f == nth) {
                for (int j = 0; j < span; j++) {
                    outv.Add(nome.Port.CellsAt(c, i + 1 + j));
                }
                return outv;
            }
            i += 1 + span;
        }
        return outv;
    }

    static string CaseField(nome.Port.Cells c, int nth) {
        var cells = CaseCells(c, nth);
        var b = new byte[cells.Count];
        for (int i = 0; i < cells.Count; i++) b[i] = (byte)cells[i];
        return Encoding.UTF8.GetString(b);
    }

    // A registry arena from the fixture encoding D606 settled: one
    // `name<TAB>token` per line, an EMPTY token meaning none. The Go half's
    // comment is the argument -- shared because two kinds decode it.
    static void BuildRegistry(nome.Port.Cells reg, nome.Port.Cells text,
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
            nome.Registry.Register(reg, text, tb, 0, nb.Length, tat, tlen);
        }
    }

    // `test/annot`'s `registries` section. The Go half's comment is the
    // argument.
    static void AnnotRegistryRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string spec = CaseField(c, 0);
        nome.Port.Cells text = nome.Port.NewCells();
        nome.Port.Cells reg = nome.Port.NewCells();
        BuildRegistry(reg, text, spec);
        nome.Port.Cells w = nome.Port.NewCells();
        nome.Annot.WriteRegistry(w, reg, text);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(w, 0, nome.Port.CellsLen(w)));
    }

    // `test/annot`'s `readBack` section. The Go half's comment is the
    // argument.
    static void AnnotReadBackRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string comment = CaseField(c, 0);
        nome.Port.Cells text = nome.Port.NewCells();
        nome.Port.Cells reg = nome.Port.NewCells();
        nome.Port.Cells tmp = nome.Port.NewCells();
        int at = nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in comment.EnumerateRunes()) {
            nome.Port.CellsPush(text, r.Value);
        }
        int span = nome.Port.CellsLen(text) - at;
        nome.Annot.ReadRegistry(reg, tmp, text,
            nome.Annot.PayloadAt(text, at, span), nome.Annot.PayloadLen(span));
        nome.Port.Cells w = nome.Port.NewCells();
        nome.Annot.WriteRegistry(w, reg, text);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(w, 0, nome.Port.CellsLen(w)));
    }

    // An element by its `id`. THREE OTHER SITES IN THIS FILE STILL DO IT
    // INLINE and should move here; that is a refactor with its own proof
    // and not a rider on this one -- see the parking lot.
    static int ByIdIn(nome.Port.Cells nodes, nome.Port.Cells attrs,
                      nome.Port.Cells text, string want) {
        int n = nome.Port.CellsLen(nodes) / nome.Dom.NodeStride();
        for (int el = 0; el < n; el++) {
            if (nome.Dom.NodeAt(nodes, el, nome.Dom.NfKind())
                != nome.Dom.NkElement()) continue;
            for (int a = nome.Dom.NodeAt(nodes, el, nome.Dom.NfAttrs()); a >= 0;
                 a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext())) {
                if (RuneText(text, nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()),
                        nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan())) != "id")
                    continue;
                if (RuneText(text, nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()),
                        nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan())) == want)
                    return el;
            }
        }
        return -1;
    }

    // SPEC 2.0.1's four cases by their own names. The Go half's comment is
    // the argument: the host spells the keyword and kin owns the code.
    static string DecisionName(int v) {
        if (v == nome.Annot.XdUntouched()) return "untouched";
        if (v == nome.Annot.XdRun()) return "run";
        if (v == nome.Annot.XdStale()) return "stale";
        if (v == nome.Annot.XdSkip()) return "skip";
        return "?";
    }

    // Everything `decisions` and `walks` need before their own question:
    // the tree, the registry the fixture DECLARES and the one the document
    // REMEMBERS. The Go half's comment is the argument.
    class AnnotWorld {
        public nome.Port.Cells Nodes, Attrs, Text, Reg, Was;
        public int Root;
    }

    static AnnotWorld AnnotSetup(string html, string spec) {
        AnnotWorld w = new AnnotWorld();
        w.Nodes = nome.Port.NewCells();
        w.Attrs = nome.Port.NewCells();
        w.Text = nome.Port.NewCells();
        w.Root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), w.Nodes, w.Attrs,
            w.Text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        w.Reg = nome.Port.NewCells();
        BuildRegistry(w.Reg, w.Text, spec);
        w.Was = nome.Port.NewCells();
        int rc = nome.Annot.FirstRegistry(w.Nodes, w.Text, w.Root);
        if (rc >= 0) {
            int at = nome.Annot.CommentAt(w.Nodes, rc);
            int span = nome.Annot.CommentLen(w.Nodes, rc);
            nome.Annot.ReadRegistry(w.Was, nome.Port.NewCells(), w.Text,
                nome.Annot.PayloadAt(w.Text, at, span),
                nome.Annot.PayloadLen(span));
        }
        return w;
    }

    // How a fixture NAMES an element: by its `id`, and "" for one that has
    // none or for no element at all.
    static string AnnotIdOf(AnnotWorld w, int el) {
        if (el < 0) return "";
        for (int a = nome.Dom.NodeAt(w.Nodes, el, nome.Dom.NfAttrs()); a >= 0;
             a = nome.Dom.AttrAt(w.Attrs, a, nome.Dom.AfNext())) {
            if (RuneText(w.Text, nome.Dom.AttrAt(w.Attrs, a, nome.Dom.AfName()),
                    nome.Dom.AttrAt(w.Attrs, a, nome.Dom.AfNameSpan())) != "id")
                continue;
            return RuneText(w.Text,
                nome.Dom.AttrAt(w.Attrs, a, nome.Dom.AfValue()),
                nome.Dom.AttrAt(w.Attrs, a, nome.Dom.AfValueSpan()));
        }
        return "";
    }

    // `test/annot`'s `walks`, the rows that answer ONE ELEMENT. The Go half's
    // comment is the argument: two questions, one report, one kind.
    static void AnnotPendingRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string from = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        if (from == "") {
            nome.Port.CellsPush(outv, 1);
            nome.Port.CellsPush(outv, 1);
            PushText(outv, AnnotIdOf(w, nome.Expand.NextPending(
                w.Reg, w.Was, w.Nodes, w.Text, w.Root)));
            return;
        }
        int pel = ByIdIn(w.Nodes, w.Attrs, w.Text, from);
        if (pel < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 1);
            PushText(outv, "");
            return;
        }
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, AnnotIdOf(w, nome.Expand.OutermostPending(
            w.Reg, w.Was, w.Nodes, w.Text, pel)));
    }

    // `test/annot`'s `walks`, the rows that answer A LIST.
    static void AnnotBatchRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        AnnotWorld w = AnnotSetup(html, spec);
        nome.Port.Cells batch = nome.Port.NewCells();
        nome.Expand.XdBatch(batch, w.Reg, w.Was, w.Nodes, w.Text, w.Root);
        int bn = nome.Port.CellsLen(batch);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, bn);
        for (int i = 0; i < bn; i++)
            PushText(outv, AnnotIdOf(w, nome.Port.CellsAt(batch, i)));
    }

    // `test/annot`'s `decisions` section. The Go half's comment is the
    // argument.
    static void AnnotDecideRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string id = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        int el = ByIdIn(w.Nodes, w.Attrs, w.Text, id);
        if (el < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 1);
            PushText(outv, "");
            return;
        }
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, DecisionName(
            nome.Annot.Decide(w.Reg, w.Was, w.Nodes, w.Text, el)));
    }

    // `test/annot`'s `payloads` section. The Go half's comment is the
    // argument: three answers and not one, and the read is given the arena
    // run the write went into rather than a fresh arena.
    static void AnnotPayloadRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string input = CaseField(c, 0);
        nome.Port.Cells text = nome.Port.NewCells();
        int at = nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in input.EnumerateRunes()) {
            nome.Port.CellsPush(text, r.Value);
        }
        int span = nome.Port.CellsLen(text) - at;
        nome.Port.Cells w = nome.Port.NewCells();
        int enc = nome.Annot.WritePayload(w, text, at, span, 0);
        string written = RuneText(w, 0, nome.Port.CellsLen(w));

        int wat = nome.Port.CellsLen(text);
        foreach (System.Text.Rune r in written.EnumerateRunes()) {
            nome.Port.CellsPush(text, r.Value);
        }
        int wspan = nome.Port.CellsLen(text) - wat;
        nome.Port.Cells back = nome.Port.NewCells();
        int ok = nome.Annot.ReadPayload(back, text, wat, wspan);

        nome.Port.CellsPush(outv, enc);
        nome.Port.CellsPush(outv, ok);
        // The count of texts, then the texts -- see the Go half.
        nome.Port.CellsPush(outv, 2);
        PushText(outv, written);
        PushText(outv, ok == 1
            ? RuneText(back, 0, nome.Port.CellsLen(back)) : "");
    }

    // An arena run as text -- CODE POINTS. `Rune` and not `char`, because a
    // C# char is a UTF-16 unit and a code point past the BMP is two of them.
    static string RuneText(nome.Port.Cells c, int at, int span) {
        var sb = new System.Text.StringBuilder();
        for (int i = at; i < at + span; i++) {
            sb.Append(new System.Text.Rune(nome.Port.CellsAt(c, i)).ToString());
        }
        return sb.ToString();
    }

    static void PushText(nome.Port.Cells c, string s) {
        var b = Encoding.UTF8.GetBytes(s);
        nome.Port.CellsPush(c, b.Length);
        foreach (var by in b) nome.Port.CellsPush(c, by);
    }

    // ------------------------------------------------------------- the rows

    delegate int Between(nome.Port.Cells text, int at);
    delegate int Count(nome.Port.Cells text);

    // One line of a Unicode break-test file. `driver.go` documents the layout:
    //
    //     count nbounds b0 b1 … b(n)
    //
    // with `count` -1 for a corpus that asks no count question.
    static void BoundaryRow(nome.Port.Cells outv, nome.Port.Cells c,
                            Between between, Count count) {
        var cps = CaseCells(c, 0);
        var text = nome.Port.NewCells();
        foreach (var cp in cps) nome.Port.CellsPush(text, cp);
        nome.Port.CellsPush(outv, count == null ? -1 : count(text));
        nome.Port.CellsPush(outv, cps.Count + 1);
        for (int i = -1; i < cps.Count; i++) {
            nome.Port.CellsPush(outv, between(text, i));
        }
    }

    // One line of `NormalizationTest.txt`: the five columns in, all four
    // normal forms of each out, column-major.
    static void NormalizeRow(nome.Port.Cells outv, nome.Port.Cells c) {
        var inp = nome.Port.NewCells();
        var buf = nome.Port.NewCells();
        var tmp = nome.Port.NewCells();
        nome.Port.CellsPush(outv, 20);
        for (int col = 0; col < 5; col++) {
            var cps = CaseCells(c, col);
            for (int form = 0; form < 4; form++) {
                nome.Port.CellsDrop(inp, 0);
                foreach (var cp in cps) nome.Port.CellsPush(inp, cp);
                if (form == 0) nome.Normalize.NzNfc(inp, buf, tmp);
                else if (form == 1) nome.Normalize.NzNfd(inp, buf, tmp);
                else if (form == 2) nome.Normalize.NzNfkc(inp, buf, tmp);
                else nome.Normalize.NzNfkd(inp, buf, tmp);
                int n = nome.Port.CellsLen(buf);
                nome.Port.CellsPush(outv, n);
                for (int i = 0; i < n; i++) {
                    nome.Port.CellsPush(outv, nome.Port.CellsAt(buf, i));
                }
            }
        }
    }

    // One row of WPT's `urltestdata.json`. `driver.go` documents the layout:
    //
    //     valid idna port n (len bytes…)×n
    //
    // with `valid` -1 for a base that did not parse.
    static void UrlRow(nome.Port.Cells outv, nome.Port.Cells c) {
        var o = nome.Port.NewCells();
        var recs = nome.Port.NewCells();
        var tmp = nome.Port.NewCells();
        var inp = nome.Port.NewCells();
        var i1 = nome.Port.NewCells();
        var i2 = nome.Port.NewCells();
        var i3 = nome.Port.NewCells();
        var i4 = nome.Port.NewCells();
        var i5 = nome.Port.NewCells();
        Func<string, int, int> parse = (src, bas) => {
            int at = nome.Port.CellsLen(inp);
            var b = Encoding.UTF8.GetBytes(src);
            int k = nome.Url.Clean(inp, b, 0, b.Length);
            return nome.Url.Parse(o, recs, tmp, inp, at, at + k, bas,
                                  i1, i2, i3, i4, i5);
        };
        Func<int, int, int, string> text = (r, atF, spanF) => {
            int at = nome.Url.Field(recs, r, atF);
            int span = nome.Url.Field(recs, r, spanF);
            if (span <= 0) return "";
            var b = new byte[span];
            for (int i = 0; i < span; i++) b[i] = (byte)nome.Port.CellsAt(o, at + i);
            return Encoding.UTF8.GetString(b);
        };

        string input = CaseField(c, 0);
        int bas2 = -1;
        int nf = nome.Port.CellsAt(c, 0);
        if (nf > 1) {
            bas2 = parse(CaseField(c, 1), -1);
            if (nome.Url.Field(recs, bas2, nome.Url.UfValid()) == 0) {
                nome.Port.CellsPush(outv, -1);
                nome.Port.CellsPush(outv, 0);
                nome.Port.CellsPush(outv, -1);
                nome.Port.CellsPush(outv, 0);
                return;
            }
        }
        int got = parse(input, bas2);
        if (nome.Url.Field(recs, got, nome.Url.UfValid()) != 1) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv,
                nome.Url.Field(recs, got, nome.Url.UfReason()) == nome.Url.RsIdna() ? 1 : 0);
            nome.Port.CellsPush(outv, -1);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        var sink = nome.Port.NewCells();
        nome.Url.Serialize(sink, o, recs, got);
        var hb = new byte[nome.Port.CellsLen(sink)];
        for (int i = 0; i < hb.Length; i++) hb[i] = (byte)nome.Port.CellsAt(sink, i);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 0);
        nome.Port.CellsPush(outv, nome.Url.Field(recs, got, nome.Url.UfPort()));
        nome.Port.CellsPush(outv, 8);
        PushText(outv, text(got, nome.Url.UfSchemeAt(), nome.Url.UfSchemeSpan()));
        PushText(outv, text(got, nome.Url.UfUserAt(), nome.Url.UfUserSpan()));
        PushText(outv, text(got, nome.Url.UfPassAt(), nome.Url.UfPassSpan()));
        PushText(outv, text(got, nome.Url.UfHostAt(), nome.Url.UfHostSpan()));
        PushText(outv, text(got, nome.Url.UfPathAt(), nome.Url.UfPathSpan()));
        PushText(outv, text(got, nome.Url.UfQueryAt(), nome.Url.UfQuerySpan()));
        PushText(outv, text(got, nome.Url.UfFragAt(), nome.Url.UfFragSpan()));
        PushText(outv, Encoding.UTF8.GetString(hb));
    }

    // THE HOST SPELLS THE NAME AND KIN OWNS THE CODE -- D518's division.
    static int BidiClass(string name) {
        switch (name) {
            case "L": return nome.Bidi.BcL();
            case "R": return nome.Bidi.BcR();
            case "AL": return nome.Bidi.BcAl();
            case "EN": return nome.Bidi.BcEn();
            case "ES": return nome.Bidi.BcEs();
            case "ET": return nome.Bidi.BcEt();
            case "AN": return nome.Bidi.BcAn();
            case "CS": return nome.Bidi.BcCs();
            case "NSM": return nome.Bidi.BcNsm();
            case "BN": return nome.Bidi.BcBn();
            case "B": return nome.Bidi.BcB();
            case "S": return nome.Bidi.BcS();
            case "WS": return nome.Bidi.BcWs();
            case "ON": return nome.Bidi.BcOn();
            case "LRE": return nome.Bidi.BcLre();
            case "LRO": return nome.Bidi.BcLro();
            case "RLE": return nome.Bidi.BcRle();
            case "RLO": return nome.Bidi.BcRlo();
            case "PDF": return nome.Bidi.BcPdf();
            case "LRI": return nome.Bidi.BcLri();
            case "RLI": return nome.Bidi.BcRli();
            case "FSI": return nome.Bidi.BcFsi();
            case "PDI": return nome.Bidi.BcPdi();
        }
        Die("unknown bidi class " + name);
        return -1;
    }

    // One case of UAX #9's two conformance files. `driver.go` documents the
    // layout: the case is `text level` with -1 for "derive it", the answer is
    // `para nlevels l… nord o…` with a level of -1 for a character X9 removed.
    static void BidiRow(nome.Port.Cells outv, nome.Port.Cells c, bool chars) {
        var classes = new List<int>();
        var cps = nome.Port.NewCells();
        if (chars) {
            foreach (var cp in CaseCells(c, 0)) {
                nome.Port.CellsPush(cps, cp);
                classes.Add(nome.Bidi.BcClass(cp));
            }
        } else {
            foreach (var w in CaseField(c, 0).Split((char[])null,
                                 StringSplitOptions.RemoveEmptyEntries)) {
                classes.Add(BidiClass(w));
            }
        }
        int n = classes.Count;
        var types = nome.Port.NewCells();
        foreach (var t in classes) nome.Port.CellsPush(types, t);
        int para = CaseCells(c, 1)[0];
        if (para < 0) para = nome.Bidi.BdParagraphLevel(types, 0, n);
        var levels = nome.Port.NewCells();
        for (int i = 0; i < n; i++) nome.Port.CellsPush(levels, para);
        nome.Bidi.BdResolve(types, levels, nome.Port.NewCells(), nome.Port.NewCells(),
                            nome.Port.NewCells(), nome.Port.NewCells(),
                            nome.Port.NewCells(), cps, para);
        var vis = new List<int>();
        var subLevels = nome.Port.NewCells();
        nome.Port.CellsPush(outv, para);
        nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            if (nome.Bidi.BcRemovedByX9(classes[i]) == 1) {
                nome.Port.CellsPush(outv, -1);
                continue;
            }
            int v = nome.Port.CellsAt(levels, i);
            nome.Port.CellsPush(outv, v);
            nome.Port.CellsPush(subLevels, v);
            vis.Add(i);
        }
        var order = nome.Port.NewCells();
        int cnt = nome.Bidi.BdReorder(subLevels, order, 0, vis.Count);
        nome.Port.CellsPush(outv, cnt);
        for (int i = 0; i < cnt; i++) {
            nome.Port.CellsPush(outv, vis[nome.Port.CellsAt(order, i)]);
        }
    }

    // CSS Writing Modes 4's own spellings, as kin's codes. The host spells the
    // name and kin owns the code -- D518, fourth instance.
    static int WmTerm(string name) {
        switch (name) {
            case "block-size": return nome.Wm.LgBlockSize();
            case "inline-size": return nome.Wm.LgInlineSize();
            case "block-start": return nome.Wm.LgBlockStart();
            case "block-end": return nome.Wm.LgBlockEnd();
            case "inline-start": return nome.Wm.LgInlineStart();
            case "inline-end": return nome.Wm.LgInlineEnd();
            case "over": return nome.Wm.LgOver();
            case "under": return nome.Wm.LgUnder();
            case "line-left": return nome.Wm.LgLineLeft();
            case "line-right": return nome.Wm.LgLineRight();
        }
        Die("unknown writing-mode term " + name);
        return -1;
    }

    static int WmMode(string name) {
        switch (name) {
            case "horizontal-tb": return nome.Wm.WmHorizontalTb();
            case "vertical-rl": return nome.Wm.WmVerticalRl();
            case "sideways-rl": return nome.Wm.WmSidewaysRl();
            case "vertical-lr": return nome.Wm.WmVerticalLr();
            case "sideways-lr": return nome.Wm.WmSidewaysLr();
        }
        Die("unknown writing mode " + name);
        return -1;
    }

    static int WmDir(string name) {
        return name == "rtl" ? nome.Wm.WmRtl() : nome.Wm.WmLtr();
    }

    // One cell of CSS Writing Modes 4 6.4's table. `driver.go` documents the
    // layout: the case is `term mode dir` and the answer is
    // `code roundtrip vertical`, with `roundtrip` -1 for a `*-size` term.
    static void WmRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string term = CaseField(c, 0);
        string mode = CaseField(c, 1);
        string dir = CaseField(c, 2);
        int t = WmTerm(term), m = WmMode(mode), d = WmDir(dir);
        int code = nome.Wm.WmPhysical(t, m, d);
        nome.Port.CellsPush(outv, code);
        if (t < nome.Wm.LgBlockStart()) {
            nome.Port.CellsPush(outv, -1);
        } else {
            int lines = t >= nome.Wm.LgOver() ? 1 : 0;
            int back = nome.Wm.WmLogical(code, m, d, lines);
            nome.Port.CellsPush(outv, back == t ? 1 : 0);
        }
        nome.Port.CellsPush(outv, nome.Wm.WmVertical(m));
    }

    // One of CSS Logical Properties 1's worked cases. `driver.go` documents
    // the layout: the case is `prop mode dir` and the answer is
    // `found n (len bytes...)`, the one string being the physical name.
    static void LogicalRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string prop = CaseField(c, 0);
        string mode = CaseField(c, 1);
        string dir = CaseField(c, 2);
        byte[] pb = Encoding.UTF8.GetBytes(prop);
        int row = nome.Logical.LgFind(pb, 0, pb.Length);
        if (row < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        int m = WmMode(mode), d = WmDir(dir);
        int at = nome.Logical.LgPhysicalName(row, m, d);
        int n = nome.Logical.LgPhysicalLen(row, m, d);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            nome.Port.CellsPush(outv, nome.Logical.LgNameByte(at + i));
        }
    }

    // One row of `test/docurl`: what a document's BASE URL is, given its HTML
    // and the URL the config supplied. `driver.go` documents the layout and
    // why this is a ROW and not a document -- it needs `tree/build`,
    // `url/parse` and `docurl/document-base`, all kin on top of the `Port`,
    // and nothing from SPEC 8's `Engine`. Which is why this arm can answer it
    // and cannot answer a cascade case.
    static void DocurlRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string cfg = CaseField(c, 1);
        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        int root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        var o = nome.Port.NewCells();
        var recs = nome.Port.NewCells();
        var tmp = nome.Port.NewCells();
        var inp = nome.Port.NewCells();
        var i1 = nome.Port.NewCells();
        var i2 = nome.Port.NewCells();
        var i3 = nome.Port.NewCells();
        var i4 = nome.Port.NewCells();
        var i5 = nome.Port.NewCells();
        byte[] cb = Encoding.UTF8.GetBytes(cfg);
        int n = nome.Url.Clean(inp, cb, 0, cb.Length);
        int config = nome.Url.Parse(o, recs, tmp, inp, 0, n, -1,
                                    i1, i2, i3, i4, i5);
        if (nome.Url.Field(recs, config, nome.Url.UfValid()) != 1) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        int r = nome.Docurl.DocumentBase(o, recs, tmp, inp, nodes, attrs, text,
                                         root, config, i1, i2, i3, i4, i5);
        var sink = nome.Port.NewCells();
        nome.Url.Serialize(sink, o, recs, r);
        var b = new byte[nome.Port.CellsLen(sink)];
        for (int i = 0; i < b.Length; i++) b[i] = (byte)nome.Port.CellsAt(sink, i);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, Encoding.UTF8.GetString(b));
    }

    // ------------------------------------------------------ the tree walk
    //
    // `test/treeconf` is a ROW corpus by D599's test, and `driver.go`
    // documents the record layout and why the classes are this stage's
    // contract rather than `dom`'s enum. This is the same walk in C#.

    sealed class TWalk {
        public nome.Port.Cells Nodes = nome.Port.NewCells();
        public nome.Port.Cells Attrs = nome.Port.NewCells();
        public nome.Port.Cells Text = nome.Port.NewCells();
        public nome.Port.Cells Slotof = nome.Port.NewCells();
        public nome.Port.Cells Out = nome.Port.NewCells();
        public int N;

        public int Field(int n, int f) { return nome.Dom.NodeAt(Nodes, n, f); }

        public string Str(int at, int span) {
            if (span <= 0) return "";
            var sb = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(Text, i)));
            }
            return sb.ToString();
        }

        public void Marker(int depth) {
            nome.Port.CellsPush(Out, depth);
            nome.Port.CellsPush(Out, 7);
            for (int i = 0; i < 4; i++) nome.Port.CellsPush(Out, 0);
            for (int i = 0; i < 4; i++) PushText(Out, "");
            nome.Port.CellsPush(Out, -1);
            nome.Port.CellsPush(Out, -1);
            N++;
        }

        public void Self(int n, int depth) {
            int kind = Field(n, nome.Dom.NfKind());
            if (kind == nome.Dom.NkDocument()) return;
            int cls = TreeClass(kind);
            if (cls < 0) return;
            var As = new List<(int, string, string)>();
            if (cls == 0) {
                for (int a = Field(n, nome.Dom.NfAttrs()); a >= 0;
                     a = nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNext())) {
                    int ans = TreeAttrNs(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNs()));
                    string nm = Str(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfName()),
                                    nome.Dom.AttrAt(Attrs, a, nome.Dom.AfNameSpan()));
                    string vv = Str(nome.Dom.AttrAt(Attrs, a, nome.Dom.AfValue()),
                                    nome.Dom.AttrAt(Attrs, a, nome.Dom.AfValueSpan()));
                    As.Add((ans, nm, vv));
                }
            }
            int mode = 0, flags = 0;
            if (cls == 6) {
                if (Field(n, nome.Dom.NfShadowMode()) == nome.Dom.SrClosed()) mode = 1;
                int raw = Field(n, nome.Dom.NfShadowFlags());
                int[] bits = { nome.Dom.SrDelegatesFocus(), nome.Dom.SrSerializable(),
                               nome.Dom.SrClonable(), nome.Dom.SrManualSlots(),
                               nome.Dom.SrScopedRegistry() };
                for (int i = 0; i < bits.Length; i++) {
                    if ((raw & bits[i]) != 0) flags |= 1 << i;
                }
            }
            // THE DOCTYPE AND PI FIELDS ARE READ ONLY WHERE THEY EXIST --
            // `driver.go`'s comment is the argument.
            string pub = "", sys = "", data = "";
            int pubSpan = -1, sysSpan = -1;
            if (cls == 3) {
                pubSpan = Field(n, nome.Dom.NfPublicSpan());
                sysSpan = Field(n, nome.Dom.NfSystemSpan());
                pub = Str(Field(n, nome.Dom.NfPublic()), pubSpan);
                sys = Str(Field(n, nome.Dom.NfSystem()), sysSpan);
            }
            if (cls == 4) {
                data = Str(Field(n, nome.Dom.NfData()), Field(n, nome.Dom.NfDataSpan()));
            }
            nome.Port.CellsPush(Out, depth);
            nome.Port.CellsPush(Out, cls);
            nome.Port.CellsPush(Out, TreeNs(Field(n, nome.Dom.NfNs())));
            nome.Port.CellsPush(Out, As.Count);
            nome.Port.CellsPush(Out, mode);
            nome.Port.CellsPush(Out, flags);
            PushText(Out, Str(Field(n, nome.Dom.NfStart()), Field(n, nome.Dom.NfSpan())));
            PushText(Out, pub);
            PushText(Out, sys);
            PushText(Out, data);
            nome.Port.CellsPush(Out, pubSpan);
            nome.Port.CellsPush(Out, sysSpan);
            foreach (var a in As) {
                nome.Port.CellsPush(Out, a.Item1);
                PushText(Out, a.Item2);
                PushText(Out, a.Item3);
            }
            N++;
        }

        public List<int> AssignedTo(int slot) {
            var outv = new List<int>();
            if (nome.Slots.SlotOf(Slotof, slot) != -1) return outv;
            int root = slot;
            while (root >= 0 && Field(root, nome.Dom.NfKind()) != nome.Dom.NkShadow()) {
                root = Field(root, nome.Dom.NfParent());
            }
            if (root < 0) return outv;
            int host = Field(root, nome.Dom.NfParent());
            if (host < 0) return outv;
            for (int c = nome.Dom.FirstChild(Nodes, host); c >= 0;
                 c = Field(c, nome.Dom.NfNext())) {
                if (nome.Slots.SlotOf(Slotof, c) == slot) outv.Add(c);
            }
            return outv;
        }

        public void Walk(int n, int depth) {
            Self(n, depth);
            if (Field(n, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                var kids = AssignedTo(n);
                if (kids.Count > 0) {
                    Marker(depth + 1);
                    foreach (var k in kids) Walk(k, depth + 2);
                }
            }
            int next = depth;
            if (Field(n, nome.Dom.NfKind()) != nome.Dom.NkDocument()) next++;
            int sh = Field(n, nome.Dom.NfShadow());
            if (sh >= 0) Walk(sh, next);
            for (int c = nome.Dom.FirstChild(Nodes, n); c >= 0;
                 c = Field(c, nome.Dom.NfNext())) {
                Walk(c, next);
            }
        }

        public void FlatWalk(int n, int depth) {
            if (Field(n, nome.Dom.NfKind()) != nome.Dom.NkDocument()) {
                Self(n, depth);
                depth++;
            }
            var kids = nome.Port.NewCells();
            var stack = nome.Port.NewCells();
            int got = nome.Flat.FlatChildren(kids, stack, Nodes, Slotof, n);
            for (int i = 0; i < got; i++) {
                FlatWalk(nome.Port.CellsAt(kids, i), depth);
            }
        }
    }

    static int TreeNs(int ns) {
        if (ns == nome.Dom.NsMathml()) return 1;
        if (ns == nome.Dom.NsSvg()) return 2;
        return 0;
    }

    static int TreeAttrNs(int ns) {
        if (ns == nome.Dom.AnXlink()) return 1;
        if (ns == nome.Dom.AnXml()) return 2;
        if (ns == nome.Dom.AnXmlns()) return 3;
        return 0;
    }

    static int TreeClass(int kind) {
        if (kind == nome.Dom.NkElement()) return 0;
        if (kind == nome.Dom.NkText()) return 1;
        if (kind == nome.Dom.NkComment()) return 2;
        if (kind == nome.Dom.NkDoctype()) return 3;
        if (kind == nome.Dom.NkPi()) return 4;
        if (kind == nome.Dom.NkFragment()) return 5;
        if (kind == nome.Dom.NkShadow()) return 6;
        return -1;
    }

    static (int, int) TreeContext(string spec) {
        int space = nome.Dom.NsHtml();
        string name = spec;
        int i = spec.IndexOf(' ');
        if (i >= 0) {
            string a = spec.Substring(0, i);
            name = spec.Substring(i + 1);
            if (a == "svg") space = nome.Dom.NsSvg();
            else if (a == "math") space = nome.Dom.NsMathml();
        }
        byte[] nb = Encoding.UTF8.GetBytes(name);
        return (nome.Tags.TagIdBlob(nb, 0, nb.Length), space);
    }

    static int TreeMode(int tag, int space) {
        if (space != nome.Dom.NsHtml()) return 0;
        if (tag == nome.Tags.TagTitle() || tag == nome.Tags.TagTextarea()) return 1;
        if (tag == nome.Tags.TagStyle() || tag == nome.Tags.TagXmp()
            || tag == nome.Tags.TagIframe() || tag == nome.Tags.TagNoembed()
            || tag == nome.Tags.TagNoframes()) return 2;
        if (tag == nome.Tags.TagScript()) return 3;
        if (tag == nome.Tags.TagPlaintext()) return 4;
        return 0;
    }

    // `test/annot`'s `documents`. `driver.go`'s comment is the argument: no
    // registry is built, and `present` and `ok` are answers of their own
    // rather than a state text that happens to be empty.
    static void AnnotDocBlank(nome.Port.Cells outv, int found) {
        nome.Port.CellsPush(outv, found);
        nome.Port.CellsPush(outv, 0);
        nome.Port.CellsPush(outv, 0);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, "");
    }

    static void AnnotDocRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string on = CaseField(c, 1);
        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        int root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        nome.Port.CellsPush(outv, nome.Annot.CountRegistry(nodes, text, root));
        if (on.Length == 0) { AnnotDocBlank(outv, 1); return; }
        int del = ByIdIn(nodes, attrs, text, on);
        if (del < 0) { AnnotDocBlank(outv, 0); return; }
        int ann = nome.Annot.ExpandedAt(nodes, text, del);
        if (ann < 0) { AnnotDocBlank(outv, 1); return; }
        int at = nome.Annot.CommentAt(nodes, ann);
        int span = nome.Annot.CommentLen(nodes, ann);
        var dw = nome.Port.NewCells();
        int ok = nome.Annot.ReadPayload(dw, text,
            nome.Annot.PayloadAt(text, at, span),
            nome.Annot.PayloadLen(span));
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, ok);
        nome.Port.CellsPush(outv, 1);
        PushText(outv, RuneText(dw, 0, nome.Port.CellsLen(dw)));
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

    static Answer ExpanderAnswer(nome.Port.Cells nodes, nome.Port.Cells attrs,
                                 nome.Port.Cells text, int el) {
        Answer an = new Answer();
        for (int a = nome.Dom.NodeAt(nodes, el, nome.Dom.NfAttrs()); a >= 0;
             a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext())) {
            string nm = RuneText(text,
                nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()),
                nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan()));
            byte[] v = Encoding.UTF8.GetBytes(RuneText(text,
                nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()),
                nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan())));
            if (nm == "data-shadow") {
                an.Flags |= nome.Expand.XaShadow();
                an.Shadow = v;
            } else if (nm == "data-children") {
                an.Flags |= nome.Expand.XaChildren();
                an.Kids = v;
            } else if (nm == "data-state") {
                an.Flags |= nome.Expand.XaState();
                an.State = v;
            }
        }
        return an;
    }

    // The document element: the document node has no name to print.
    static int DocElement(nome.Port.Cells nodes, int root) {
        for (int c = nome.Dom.FirstChild(nodes, root); c >= 0;
             c = nome.Dom.NodeAt(nodes, c, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(nodes, c, nome.Dom.NfKind())
                == nome.Dom.NkElement()) return c;
        }
        return root;
    }

    // `test/annot`'s `runs`, the rows that drive the whole fixpoint.
    // `driver.go`'s comment is the argument: two answers, and the loop is
    // bounded so a driver that never settles FAILS rather than hangs.
    static void AnnotRunRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        AnnotWorld w = AnnotSetup(html, spec);
        var state = nome.Port.NewCells();
        nome.Expand.XdInit(state, w.Root);
        var stack = nome.Port.NewCells();
        var st = nome.Port.NewCells();
        var afe = nome.Port.NewCells();
        var toks = nome.Port.NewCells();
        int runs = 0;
        while (runs < 64) {
            int el = nome.Expand.XdNext(state, w.Reg, w.Was, w.Nodes, w.Text);
            if (el < 0) break;
            runs++;
            Answer an = ExpanderAnswer(w.Nodes, w.Attrs, w.Text, el);
            nome.Expand.XdApply(state, w.Nodes, w.Attrs, w.Text, stack, st,
                afe, toks, nome.Port.NewCells(), el, an.Flags, an.Shadow,
                an.Kids, an.State);
        }
        var tw = new TWalk();
        tw.Nodes = w.Nodes;
        tw.Attrs = w.Attrs;
        tw.Text = w.Text;
        tw.Out = nome.Port.NewCells();
        tw.N = 0;
        tw.Walk(DocElement(w.Nodes, w.Root), 0);
        var rbody = tw.Out;
        nome.Port.CellsPush(outv, runs);
        nome.Port.CellsPush(outv, tw.N);
        for (int i = 0; i < nome.Port.CellsLen(rbody); i++) {
            nome.Port.CellsPush(outv, nome.Port.CellsAt(rbody, i));
        }
    }

    // The one row in `runs` that asks whether a CYCLE is refused.
    // `driver.go`'s comment is the argument: a kind with one row, because a
    // kind is a REPORT and this one answers a path.
    static void AnnotCycleRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string spec = CaseField(c, 1);
        string force = CaseField(c, 2);
        AnnotWorld w = AnnotSetup(html, spec);
        int cel = ByIdIn(w.Nodes, w.Attrs, w.Text, force);
        if (cel < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        var state = nome.Port.NewCells();
        nome.Expand.XdInit(state, w.Root);
        nome.Expand.XdNext(state, w.Reg, w.Was, w.Nodes, w.Text);
        int got = nome.Expand.XdForce(state, w.Reg, w.Was, w.Nodes, w.Text, cel);
        int cn = nome.Expand.XdDepth(state);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, got == nome.Expand.XdCycle() ? 1 : 0);
        nome.Port.CellsPush(outv, cn);
        for (int i = 0; i < cn; i++) {
            PushText(outv, AnnotIdOf(w, nome.Expand.XdAt(state, i)));
        }
    }

    // `test/annot`'s `applies`. `driver.go`'s comment is the argument: the
    // driver hands over the tree and the script writes the notation, the slot
    // assignment is NOT run, and the part flags are the script's numbering.
    static void AnnotApplyRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string on = CaseField(c, 1);
        int parts = CaseCells(c, 2)[0];
        string shadow = CaseField(c, 3);
        string kids = CaseField(c, 4);
        string state = CaseField(c, 5);

        var w = new TWalk();
        var stack = nome.Port.NewCells();
        var st = nome.Port.NewCells();
        var afe = nome.Port.NewCells();
        var toks = nome.Port.NewCells();
        nome.Tree.Build(Encoding.UTF8.GetBytes(html), w.Nodes, w.Attrs, w.Text,
                        stack, st, afe, toks);
        int ael = ByIdIn(w.Nodes, w.Attrs, w.Text, on);
        if (ael < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        int flags = 0;
        byte[] sh = new byte[0], kd = new byte[0], stt = new byte[0];
        if ((parts & 1) != 0) {
            flags |= nome.Expand.XaShadow();
            sh = Encoding.UTF8.GetBytes(shadow);
        }
        if ((parts & 2) != 0) {
            flags |= nome.Expand.XaChildren();
            kd = Encoding.UTF8.GetBytes(kids);
        }
        if ((parts & 4) != 0) {
            flags |= nome.Expand.XaState();
            stt = Encoding.UTF8.GetBytes(state);
        }
        nome.Expand.ApplyAnswer(w.Nodes, w.Attrs, w.Text, nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), ael, flags, sh, kd, stt);

        w.Out = nome.Port.NewCells();
        w.N = 0;
        w.Walk(ael, 0);
        var abody = w.Out;
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, w.N);
        for (int i = 0; i < nome.Port.CellsLen(abody); i++) {
            nome.Port.CellsPush(outv, nome.Port.CellsAt(abody, i));
        }
    }

    static void TreeRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string ctx = CaseField(c, 1);
        var w = new TWalk();
        byte[] b = Encoding.UTF8.GetBytes(html);
        var stack = nome.Port.NewCells();
        var st = nome.Port.NewCells();
        var afe = nome.Port.NewCells();
        var toks = nome.Port.NewCells();
        int root;
        if (ctx.Length == 0) {
            root = nome.Tree.Build(b, w.Nodes, w.Attrs, w.Text, stack, st, afe, toks);
        } else {
            var (tag, space) = TreeContext(ctx);
            root = nome.Tree.BuildFragment(b, w.Nodes, w.Attrs, w.Text, stack, st,
                                           afe, toks, tag, space,
                                           TreeMode(tag, space), 0);
        }
        nome.Slots.Assign(w.Slotof, w.Nodes, w.Attrs, w.Text);

        w.Out = nome.Port.NewCells();
        w.N = 0;
        if (ctx.Length == 0) {
            w.Walk(root, 0);
        } else {
            for (int k = nome.Dom.FirstChild(w.Nodes, root); k >= 0;
                 k = w.Field(k, nome.Dom.NfNext())) {
                w.Walk(k, 0);
            }
        }
        int ntree = w.N;
        var body = w.Out;
        w.Out = nome.Port.NewCells();
        w.N = 0;
        w.FlatWalk(root, 0);
        int nflat = w.N;
        var flatBody = w.Out;

        nome.Port.CellsPush(outv, ntree);
        for (int i = 0; i < nome.Port.CellsLen(body); i++) {
            nome.Port.CellsPush(outv, nome.Port.CellsAt(body, i));
        }
        nome.Port.CellsPush(outv, nflat);
        for (int i = 0; i < nome.Port.CellsLen(flatBody); i++) {
            nome.Port.CellsPush(outv, nome.Port.CellsAt(flatBody, i));
        }
    }

    // One html5lib TOKENIZER case: the raw token stream as `kind start span`
    // triples. `driver.go` documents why this is the smallest kind in the
    // file -- the reconstruction belongs to whoever builds the strings.
    static void TokenRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string src = CaseField(c, 0);
        int mode = CaseCells(c, 1)[0];
        string tag = CaseField(c, 2);
        var s = nome.Port.NewCells();
        nome.Tokens.TokenizeIn(s, Encoding.UTF8.GetBytes(src), mode,
                               Encoding.UTF8.GetBytes(tag));
        int n = nome.Port.CellsLen(s);
        nome.Port.CellsPush(outv, n);
        for (int i = 0; i < n; i++) {
            nome.Port.CellsPush(outv, nome.Port.CellsAt(s, i));
        }
    }

    // One row of WPT's `dom/nodes/selectors.js`. `driver.go` documents the
    // layout and why this is a ROW and not a document.
    static void SelectorRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string sel = CaseField(c, 1);
        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        var slotof = nome.Port.NewCells();
        int root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        nome.Slots.Assign(slotof, nodes, attrs, text);

        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, sb);
        var prog = nome.Port.NewCells();
        if (nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            for (int a = nome.Dom.NodeAt(nodes, n, nome.Dom.NfAttrs()); a >= 0;
                 a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext())) {
                if (str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()),
                        nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan())) == "id") {
                    return str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()),
                               nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        // THE DOCUMENT ELEMENT IS THE ROOT FOR `:root`, and it is the LAST
        // element child rather than the first -- `driver.go` says why.
        int docEl = -1;
        for (int k = nome.Dom.FirstChild(nodes, root); k >= 0;
             k = nome.Dom.NodeAt(nodes, k, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(nodes, k, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var bounds = nome.Port.NewCells();
        var reg = nome.Port.NewCells();
        var ids = new List<string>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (nome.Dom.NodeAt(nodes, n, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                if (nome.Selectors.Matches(nodes, attrs, text, sb, toks, prog,
                                           bounds, n, docEl, slotof, reg, -1) == 1) {
                    string id = idOf(n);
                    if (id.Length > 0) ids.Add(id);
                }
            }
            var kids = new List<int>();
            for (int ch = nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = nome.Dom.NodeAt(nodes, ch, nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
        }
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, ids.Count);
        foreach (var id in ids) PushText(outv, id);
    }

    // One of CSS Selectors 4 17's worked examples. The packing is undone here
    // and not in the script -- `driver.go` says why.
    static void SpecRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string sel = CaseField(c, 0);
        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, sb);
        var prog = nome.Port.NewCells();
        if (nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            for (int i = 0; i < 4; i++) nome.Port.CellsPush(outv, 0);
            return;
        }
        int sp = nome.Selectors.Specificity(prog, 0);
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, sp / 1048576);
        nome.Port.CellsPush(outv, (sp / 1024) % 1024);
        nome.Port.CellsPush(outv, sp % 1024);
    }

    // One row of nome's OWN selector fixtures. `driver.go` documents the case
    // layout and why the walk descends into shadow roots.
    static void ScopedRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string sel = CaseField(c, 1);
        string scopeId = CaseField(c, 2);
        string regSpec = CaseField(c, 3);
        string detachId = CaseField(c, 4);

        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        var slotof = nome.Port.NewCells();
        int root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        nome.Slots.Assign(slotof, nodes, attrs, text);

        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            for (int a = nome.Dom.NodeAt(nodes, n, nome.Dom.NfAttrs()); a >= 0;
                 a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext())) {
                if (str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()),
                        nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan())) == "id") {
                    return str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()),
                               nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        var all = new List<int>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (nome.Dom.NodeAt(nodes, n, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                all.Add(n);
            }
            var kids = new List<int>();
            for (int ch = nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = nome.Dom.NodeAt(nodes, ch, nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
            int sh = nome.Dom.NodeAt(nodes, n, nome.Dom.NfShadow());
            if (sh >= 0) stack.Add(sh);
        }
        System.Func<string, int> byId = (want) => {
            foreach (var n in all) if (idOf(n) == want) return n;
            return -1;
        };

        var reg = nome.Port.NewCells();
        BuildRegistry(reg, text, regSpec);
        if (detachId.Length > 0) {
            int n = byId(detachId);
            if (n >= 0) nome.Dom.Detach(nodes, n);
        }

        byte[] sb = Encoding.UTF8.GetBytes(sel);
        var toks = nome.Port.NewCells();
        nome.Csstokens.CssTokenize(toks, sb);
        var prog = nome.Port.NewCells();
        if (nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        int scope = -1;
        if (scopeId.Length > 0) {
            int host = byId(scopeId);
            if (host >= 0) scope = nome.Dom.NodeAt(nodes, host, nome.Dom.NfShadow());
        }
        int docEl = -1;
        for (int k = nome.Dom.FirstChild(nodes, root); k >= 0;
             k = nome.Dom.NodeAt(nodes, k, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(nodes, k, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var bounds = nome.Port.NewCells();
        var ids = new List<string>();
        foreach (var n in all) {
            if (nome.Selectors.Matches(nodes, attrs, text, sb, toks, prog,
                                       bounds, n, docEl, slotof, reg, scope) == 1) {
                string id = idOf(n);
                if (id.Length > 0) ids.Add(id);
            }
        }
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, ids.Count);
        foreach (var id in ids) PushText(outv, id);
    }

    // One row of `test/selectors/expand.json`: what the EXPANSION CONTEXT
    // (SPEC 2.0.2) answers about the document. `driver.go` documents the case
    // layout, why a root is NAMED, and why the id map is built before the
    // detach.
    static void ExpandRow(nome.Port.Cells outv, nome.Port.Cells c) {
        string html = CaseField(c, 0);
        string kind = CaseField(c, 1);
        string fromId = CaseField(c, 2);
        string sel = CaseField(c, 3);
        string detachId = CaseField(c, 4);

        var nodes = nome.Port.NewCells();
        var attrs = nome.Port.NewCells();
        var text = nome.Port.NewCells();
        var slotof = nome.Port.NewCells();
        int root = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs,
            text, nome.Port.NewCells(), nome.Port.NewCells(),
            nome.Port.NewCells(), nome.Port.NewCells());
        nome.Slots.Assign(slotof, nodes, attrs, text);

        System.Func<int, int, string> str = (at, span) => {
            if (span <= 0) return "";
            var b = new StringBuilder();
            for (int i = at; i < at + span; i++) {
                b.Append(char.ConvertFromUtf32(nome.Port.CellsAt(text, i)));
            }
            return b.ToString();
        };
        System.Func<int, string> idOf = (n) => {
            if (n < 0) return "";
            for (int a = nome.Dom.NodeAt(nodes, n, nome.Dom.NfAttrs()); a >= 0;
                 a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext())) {
                if (str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()),
                        nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan())) == "id") {
                    return str(nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()),
                               nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan()));
                }
            }
            return "";
        };
        var byId = new Dictionary<string, int>();
        var stack = new List<int> { root };
        while (stack.Count > 0) {
            int n = stack[stack.Count - 1];
            stack.RemoveAt(stack.Count - 1);
            if (nome.Dom.NodeAt(nodes, n, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                string id = idOf(n);
                if (id.Length > 0 && !byId.ContainsKey(id)) byId[id] = n;
            }
            var kids = new List<int>();
            for (int ch = nome.Dom.FirstChild(nodes, n); ch >= 0;
                 ch = nome.Dom.NodeAt(nodes, ch, nome.Dom.NfNext())) {
                kids.Add(ch);
            }
            for (int i = kids.Count - 1; i >= 0; i--) stack.Add(kids[i]);
            int sh = nome.Dom.NodeAt(nodes, n, nome.Dom.NfShadow());
            if (sh >= 0) stack.Add(sh);
        }
        System.Func<string, int> find = (want) =>
            byId.ContainsKey(want) ? byId[want] : -1;

        if (detachId.Length > 0) {
            int n = find(detachId);
            if (n >= 0) nome.Dom.Detach(nodes, n);
        }
        int el = find(fromId);
        if (el < 0) {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        int docEl = -1;
        for (int k = nome.Dom.FirstChild(nodes, root); k >= 0;
             k = nome.Dom.NodeAt(nodes, k, nome.Dom.NfNext())) {
            if (nome.Dom.NodeAt(nodes, k, nome.Dom.NfKind()) == nome.Dom.NkElement()) {
                docEl = k;
            }
        }
        var reg = nome.Port.NewCells();
        var list = nome.Port.NewCells();
        List<string> named = null;
        if (kind == "children") {
            nome.Expand.Children(list, nodes, el);
        } else if (kind == "ancestors") {
            nome.Expand.Ancestors(list, nodes, el);
        } else if (kind == "root") {
            int n = nome.Expand.RootOf(nodes, el);
            int k = nome.Dom.NodeAt(nodes, n, nome.Dom.NfKind());
            if (k == nome.Dom.NkDocument()) {
                named = new List<string> { "document" };
            } else if (k == nome.Dom.NkShadow()) {
                named = new List<string> {
                    "shadow:" + idOf(nome.Dom.NodeAt(nodes, n, nome.Dom.NfParent())) };
            } else {
                string id = idOf(n);
                named = id.Length > 0 ? new List<string> { id } : new List<string>();
            }
        } else if (kind == "live") {
            named = nome.Expand.Live(nodes, el, root) == 1
                ? new List<string> { fromId } : new List<string>();
        } else if (kind == "closest" || kind == "query") {
            byte[] sb = Encoding.UTF8.GetBytes(sel);
            var toks = nome.Port.NewCells();
            nome.Csstokens.CssTokenize(toks, sb);
            var prog = nome.Port.NewCells();
            if (nome.Selectors.ParseSelector(prog, sb, toks) < 0) {
                nome.Port.CellsPush(outv, 0);
                nome.Port.CellsPush(outv, 0);
                return;
            }
            var bounds = nome.Port.NewCells();
            if (kind == "closest") {
                int n = nome.Expand.Closest(nodes, attrs, text, sb, toks, prog,
                                            bounds, el, docEl, slotof, reg, -1);
                string id = idOf(n);
                named = (n < 0 || id.Length == 0)
                    ? new List<string>() : new List<string> { id };
            } else {
                nome.Expand.Query(list, nodes, attrs, text, sb, toks, prog,
                                  bounds, el, docEl, slotof, reg, -1);
            }
        } else {
            nome.Port.CellsPush(outv, 0);
            nome.Port.CellsPush(outv, 0);
            return;
        }
        var ids = named;
        if (ids == null) {
            ids = new List<string>();
            for (int i = 0; i < nome.Port.CellsLen(list); i++) {
                string id = idOf(nome.Port.CellsAt(list, i));
                if (id.Length > 0) ids.Add(id);
            }
        }
        nome.Port.CellsPush(outv, 1);
        nome.Port.CellsPush(outv, ids.Count);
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

    static nome.Packs PackSet;
    static readonly System.Collections.Generic.List<string> PackLog = new();

    // D1462's knobs (see the Go driver), or null.
    static nome.Packs PacksFromEnv() {
        var m = System.Environment.GetEnvironmentVariable("NOME_PACK_MODE");
        int mode = m == "never" ? nome.Packs.Never : m == "cache" ? nome.Packs.Cache : m == "auto" ? nome.Packs.Auto : 0;
        if (mode == 0) return null;
        var cache = System.Environment.GetEnvironmentVariable("NOME_PACK_CACHE");
        var p = new nome.Packs().Mode(mode).Fetcher(nome.Packs.HttpFetcher()).CacheDir(string.IsNullOrEmpty(cache) ? null : cache)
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
                if (hook == "fetch") return nome.Packs.PackDecision.Fetch();
                if (hook == "decline") return nome.Packs.PackDecision.Decline();
                if (hook.StartsWith("provide:")) {
                    var f = System.IO.Path.Combine(hook.Substring(8), r.Sha256);
                    return nome.Packs.PackDecision.Provide(System.IO.File.Exists(f) ? System.IO.File.ReadAllBytes(f) : new byte[0]);
                }
                if (hook.StartsWith("source:")) {
                    // D1488: the same file as a Stream (seekable: its Length is checked first).
                    var f = System.IO.Path.Combine(hook.Substring(7), r.Sha256);
                    return nome.Packs.PackDecision.Provide(System.IO.File.Exists(f) ? (System.IO.Stream) System.IO.File.OpenRead(f) : new System.IO.MemoryStream());
                }
                return nome.Packs.PackDecision.Defer();
            });
        }
        p.OnPackStatus(st => PackLog.Add("status " + st.Pack + " " + nome.Packs.StateName(st.State) + " " + st.Source));
        p.OnPackEvent(e => {
            if (e.Kind != nome.Packs.Progress) PackLog.Add("event " + e.Kind + " " + e.Pack + " " + e.Mirror);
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
        var medium = new nome.Medium(40800, 52800, 52800, nome.Wm.WmHorizontalTb(), nome.Wm.WmLtr());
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

    static nome.Engine Make(string baseUrl, string root, int stressThreads = -1, string stressUp = null) {
        var cfg = nome.Engine.NewConfig();
        cfg.BaseURL = baseUrl;
        if (stressUp != null) cfg.Setting("imposition", "cut").Setting("n-up", stressUp);
        // NOME_THREADS=N (PP0, D1472): see the Go driver.
        int threads = stressThreads;
        if (threads < 0 && !int.TryParse(System.Environment.GetEnvironmentVariable("NOME_THREADS"), out threads)) threads = 0;
        if (threads > 1)
            cfg.Executor(nome.Executors.Workers(threads));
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
        int colon = baseUrl.IndexOf(':');
        string scheme = colon < 0 ? "" : baseUrl.Substring(0, colon);
        cfg.Resolver(scheme, u => {
            if (!u.StartsWith(baseUrl)) return nome.Resources.Outcome.Absent();
            string rel = u.Substring(baseUrl.Length);
            if (rel == "" || rel.Contains("..")) return nome.Resources.Outcome.Absent();
            if (System.Environment.GetEnvironmentVariable("NOME_SVG_HTTP")=="1") {
                using var reply=new System.Diagnostics.Process();
                reply.StartInfo=new System.Diagnostics.ProcessStartInfo("curl") {UseShellExecute=false,RedirectStandardOutput=true,RedirectStandardError=true};
                foreach (string arg in new[]{"--silent","--fail","--max-time","10","--",u}) reply.StartInfo.ArgumentList.Add(arg);
                reply.Start(); using var body=new System.IO.MemoryStream(); reply.StandardOutput.BaseStream.CopyTo(body); reply.WaitForExit();
                return reply.ExitCode==0?nome.Resources.Outcome.Found(body.ToArray()):nome.Resources.Outcome.Absent();
            }
            string path = System.IO.Path.Combine(root, rel.Replace('/', System.IO.Path.DirectorySeparatorChar));
            if (!System.IO.File.Exists(path)) return nome.Resources.Outcome.Absent();
            return nome.Resources.Outcome.Found(System.IO.File.ReadAllBytes(path));
        });
        return new nome.Engine(cfg);
    }

    static int Render(string file, string baseUrl, string root) {
        var eng = Make(baseUrl, root);
        string html=Source(file);
        var medium=new nome.Medium(40800,52800,52800,nome.Wm.WmHorizontalTb(),nome.Wm.WmLtr());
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

    static int Main(string[] argv) {
        System.Globalization.CultureInfo.CurrentCulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Globalization.CultureInfo.CurrentUICulture = System.Globalization.CultureInfo.InvariantCulture;
        System.Console.InputEncoding = new System.Text.UTF8Encoding(false);
        System.Console.OutputEncoding = new System.Text.UTF8Encoding(false);
        string stage = "", kind = "", baseUrl = "", root = "", file = "";
        foreach (var a in argv) {
            if (a.StartsWith("--stage=")) stage = a.Substring(8);
            else if (a.StartsWith("--kind=")) kind = a.Substring(7);
            else if (a.StartsWith("--base=")) baseUrl = a.Substring(7);
            else if (a.StartsWith("--root=")) root = a.Substring(7);
            else if (!a.StartsWith("--")) file = a;
            else Die("unknown argument " + a);
        }
        if (stage == "vector") {
            var output = nome.Port.NewCells();
            if (nome.Vectorref.VrPdf(System.IO.File.ReadAllBytes(file), output) != 1) Die("vector fixture refused");
            Console.Write(nome.Port.CellsLen(output));
            for (int i=0; i<nome.Port.CellsLen(output); i++) Console.Write(" " + nome.Port.CellsAt(output,i));
            return 0;
        }
        if (stage == "render") {
            try { return Render(file, baseUrl, root); }
            catch (nome.NomeException ex) {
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
            Die("this arm has only --stage=rows, --stage=render and --stage=bundle");
        }
        var inCells = CellsOf(Console.In.ReadToEnd());
        int rows = nome.Bundle.BnCount(inCells, nome.Bundle.ScCase());
        if (rows < 0) Die("stdin is not a bundle");
        var sb = new StringBuilder();
        nome.Bundle.BnBegin(sb, rows);
        var c2 = nome.Port.NewCells();
        // A CURSOR AND NOT AN ORDINAL -- D584. `driver.go` has the argument
        // and the measurement.
        for (int at = nome.Bundle.BnCursor(inCells); at >= 0;
             at = nome.Bundle.BnStep(inCells, at)) {
            if (nome.Bundle.BnKindAt(inCells, at) != nome.Bundle.ScCase()) continue;
            nome.Bundle.BnLoadAt(c2, inCells, at);
            var outv = nome.Port.NewCells();
            switch (kind) {
                case "urls": UrlRow(outv, c2); break;
                case "graphemes":
                    BoundaryRow(outv, c2, nome.Graphemes.GrBreakBetween,
                                nome.Graphemes.GrCount); break;
                case "words":
                    BoundaryRow(outv, c2, nome.Words.WbBreakBetween,
                                nome.Words.WbCount); break;
                case "linebreak":
                    BoundaryRow(outv, c2, nome.Linebreak.LbBreakBetween, null); break;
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
            nome.Bundle.BnSection(sb, nome.Bundle.ScAnswer(), outv);
        }
        Console.Out.Write(sb.ToString());
        Console.Out.Flush();
        return 0;
    }

    // A THIRD-PARTY FRONT END (D1467): driver.go's `replayTree` has the rest.
    static nome.TreeBuilder ReplayTree(string html) {
        var nodes = nome.Port.NewCells(); var attrs = nome.Port.NewCells(); var text = nome.Port.NewCells();
        int doc = nome.Tree.Build(Encoding.UTF8.GetBytes(html), nodes, attrs, text,
                                  nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells(), nome.Port.NewCells());
        var t = new nome.TreeBuilder(false);
        ReplayWalk(nodes, attrs, text, t, doc, t.Document);
        return t;
    }

    static string Str(nome.Port.Cells text, int at, int n) {
        var sb = new StringBuilder();
        for (int i = 0; i < n; i++) sb.Append(char.ConvertFromUtf32(nome.Port.CellsAt(text, at + i)));
        return sb.ToString();
    }

    static readonly string[] ElNs = {nome.TreeBuilder.NamespaceHtml, nome.TreeBuilder.NamespaceMathMl, nome.TreeBuilder.NamespaceSvg, ""};
    static readonly string[] AttrNs = {"", nome.TreeBuilder.NamespaceXLink, nome.TreeBuilder.NamespaceXml, nome.TreeBuilder.NamespaceXmlns};

    static void ReplayWalk(nome.Port.Cells nodes, nome.Port.Cells attrs, nome.Port.Cells text, nome.TreeBuilder t, int from, int to) {
        for (int c = nome.Dom.FirstChild(nodes, from); c >= 0; c = nome.Dom.NodeAt(nodes, c, nome.Dom.NfNext())) {
            int at = nome.Dom.NodeAt(nodes, c, nome.Dom.NfStart()), n = nome.Dom.NodeAt(nodes, c, nome.Dom.NfSpan());
            int kind = nome.Dom.NodeAt(nodes, c, nome.Dom.NfKind());
            int made = -1;
            if (kind == nome.Dom.NkElement()) {
                made = t.Element(ElNs[nome.Dom.NodeAt(nodes, c, nome.Dom.NfNs())], Str(text, at, n));
                for (int a = nome.Dom.NodeAt(nodes, c, nome.Dom.NfAttrs()); a >= 0; a = nome.Dom.AttrAt(attrs, a, nome.Dom.AfNext()))
                    t.Attr(made, AttrNs[nome.Dom.AttrAt(attrs, a, nome.Dom.AfNs())],
                           Str(text, nome.Dom.AttrAt(attrs, a, nome.Dom.AfName()), nome.Dom.AttrAt(attrs, a, nome.Dom.AfNameSpan())),
                           Str(text, nome.Dom.AttrAt(attrs, a, nome.Dom.AfValue()), nome.Dom.AttrAt(attrs, a, nome.Dom.AfValueSpan())));
            } else if (kind == nome.Dom.NkText()) {
                made = t.Text(Str(text, at, n));
            } else if (kind == nome.Dom.NkComment()) {
                made = t.Comment(Str(text, at, n));
            } else if (kind == nome.Dom.NkPi()) {
                made = t.ProcessingInstruction(Str(text, at, n),
                    Str(text, nome.Dom.NodeAt(nodes, c, nome.Dom.NfData()), nome.Dom.NodeAt(nodes, c, nome.Dom.NfDataSpan())));
            } else if (kind == nome.Dom.NkDoctype()) {
                int ps = nome.Dom.NodeAt(nodes, c, nome.Dom.NfPublicSpan()), ss = nome.Dom.NodeAt(nodes, c, nome.Dom.NfSystemSpan());
                made = t.Doctype(Str(text, at, n),
                    ps > 0 ? Str(text, nome.Dom.NodeAt(nodes, c, nome.Dom.NfPublic()), ps) : "",
                    ss > 0 ? Str(text, nome.Dom.NodeAt(nodes, c, nome.Dom.NfSystem()), ss) : "");
            }
            if (made < 0) continue;
            t.Append(to, made);
            if (kind == nome.Dom.NkElement()) {
                int frag = nome.Dom.NodeAt(nodes, c, nome.Dom.NfShadow());
                if (frag >= 0 && nome.Dom.NodeAt(nodes, frag, nome.Dom.NfKind()) == nome.Dom.NkFragment())
                    ReplayWalk(nodes, attrs, text, t, frag, made);
                ReplayWalk(nodes, attrs, text, t, c, made);
            }
        }
    }
}
