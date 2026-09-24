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

    static int Main(string[] argv) {
        string stage = "", kind = "";
        foreach (var a in argv) {
            if (a.StartsWith("--stage=")) stage = a.Substring(8);
            else if (a.StartsWith("--kind=")) kind = a.Substring(7);
            else Die("unknown argument " + a);
        }
        if (stage != "rows") {
            // A STAGE THIS ARM CANNOT ANSWER IS REFUSED, not answered empty.
            // The document stages want the embedder API and this target has
            // none; saying so is how the gate keeps knowing which arms it
            // actually compared.
            Die("this arm has only --stage=rows (no embedder API in C#)");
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
                case "logical": LogicalRow(outv, c2); break;
                default: Die("unknown --kind " + kind); break;
            }
            nome.Bundle.BnSection(sb, nome.Bundle.ScAnswer(), outv);
        }
        Console.Out.Write(sb.ToString());
        Console.Out.Flush();
        return 0;
    }
}
